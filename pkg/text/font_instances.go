package text

import (
	"sync"

	"mazarin/textshape"
)

// maxOpenFontInstances is how many of the font provider's textshape.MaxFonts
// slots the instances of variable fonts take at most. Animated settings make
// an instance for each frame, and without a limit they would fill the
// provider. Another font takes an instance's slot when it has no free one
// (OpenInFreeSlot).
//
// no Blink analog: Blink's font cache has no fixed number of slots.
const maxOpenFontInstances = textshape.MaxFonts / 4

// fontInstance is an open instance of a variable font at one size.
type fontInstance struct {
	metrics textshape.FontMetrics
}

// openFontInstances holds the instances open in CurrentProvider, by the
// unsized path and size. Only the provider has the buffers of the @font-face
// fonts, so every layout that can open one is on it.
var (
	openFontInstances   lruCache[fontIDKey, *fontInstance]
	openFontInstancesMu sync.Mutex
)

// FontInstances is what one user of a text layout has opened in it of the
// instances of variable fonts. They are shared by the process, and the one
// not used for the longest time is closed for a new one, so a font ID is to
// be asked for each time a text is measured or painted and not kept. A layout
// learns which font an ID stands for when it opens it itself; that is what
// is kept here. The zero value is ready for use.
type FontInstances struct {
	layout textshape.TextLayout
	opened map[fontIDKey]*fontInstance
}

// Open returns the metrics, with the font ID, of the font of a varied path at
// size in tl, opening it there if needed. It returns false for the path of
// any other font, and when the font cannot be opened at its position.
func (f *FontInstances) Open(tl textshape.TextLayout, fontPath string, size int32) (textshape.FontMetrics, bool) {
	if !isVariedFontPath(fontPath) {
		return textshape.FontMetrics{}, false
	}
	key := fontIDKey{path: UnsizedFontPath(fontPath), size: size}
	openFontInstancesMu.Lock()
	defer openFontInstancesMu.Unlock()
	if f.layout != tl {
		f.layout, f.opened = tl, nil
	}
	instance, isOpen := openFontInstances.Get(key)
	if isOpen && f.opened[key] == instance {
		return instance.metrics, true
	}
	if !isOpen && openFontInstances.Len() >= maxOpenFontInstances {
		closeOldestFontInstance(tl)
	}
	metrics, err := openFontInstance(tl, key)
	if err != nil {
		return textshape.FontMetrics{}, false
	}
	if !isOpen {
		instance = &fontInstance{metrics: metrics}
		openFontInstances.Put(key, instance)
	}
	if f.opened == nil || len(f.opened) >= 2*maxOpenFontInstances {
		// Most of them are closed. One that is not is opened again.
		f.opened = make(map[fontIDKey]*fontInstance)
	}
	f.opened[key] = instance
	return instance.metrics, true
}

// openFontInstance opens the font of key in tl.
func openFontInstance(tl textshape.TextLayout, key fontIDKey) (textshape.FontMetrics, error) {
	family, variant := FontPathToFamilyVariant(key.path)
	request := textshape.OpenFontRequest{
		Family: family, Variant: variant, Size: key.size, Variations: fontVariationsOfPath(key.path),
	}
	return openInFreeSlot(tl, tl.OpenTemporaryFont, request)
}

// OpenInFreeSlot opens the font of request, which is no instance of a variable
// font, with open, a method of tl. While every slot of the provider is taken,
// the oldest instance gives its own up.
func OpenInFreeSlot(tl textshape.TextLayout, open func(textshape.OpenFontRequest) (textshape.FontMetrics, error), request textshape.OpenFontRequest) (textshape.FontMetrics, error) {
	openFontInstancesMu.Lock()
	defer openFontInstancesMu.Unlock()
	return openInFreeSlot(tl, open, request)
}

// openInFreeSlot is OpenInFreeSlot for a caller that holds
// openFontInstancesMu.
func openInFreeSlot(tl textshape.TextLayout, open func(textshape.OpenFontRequest) (textshape.FontMetrics, error), request textshape.OpenFontRequest) (textshape.FontMetrics, error) {
	metrics, err := open(request)
	for err != nil && isFontSlotsExhausted(err) && closeOldestFontInstance(tl) {
		metrics, err = open(request)
	}
	return metrics, err
}

// closeOldestFontInstance closes the instance that was not used for the
// longest time, false when none is open. Two paths may have one font ID, for
// values that an axis maps to the same place; the last of them closes it.
func closeOldestFontInstance(tl textshape.TextLayout) bool {
	oldest, ok := openFontInstances.RemoveOldest()
	if !ok {
		return false
	}
	for instance := range openFontInstances.Values() {
		if instance.metrics.FontID == oldest.metrics.FontID {
			return true
		}
	}
	_ = tl.CloseTemporaryFont(oldest.metrics.FontID)
	return true
}
