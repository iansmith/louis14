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
// unsized path and size.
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
//
// A host's layout may be on a provider of its own, of which openFontInstances
// knows nothing. An instance is opened there for each text, and the renderer
// closes it after its render, as it does with the other fonts
// (LayoutIsOnOtherProvider).
type FontInstances struct {
	layout          textshape.TextLayout
	opened          map[fontIDKey]*fontInstance
	isOtherProvider bool
}

// LayoutIsOnOtherProvider reports whether the font of the last Open is in a
// provider other than CurrentProvider, where the caller is to close it.
func (f *FontInstances) LayoutIsOnOtherProvider() bool { return f.isOtherProvider }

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
		*f = FontInstances{layout: tl}
	}
	instance, isOpen := openFontInstances.Get(key)
	if isOpen && f.opened[key] == instance {
		return instance.metrics, true
	}
	family, variant := FontPathToFamilyVariant(key.path)
	request := textshape.OpenFontRequest{
		Family: family, Variant: variant, Size: size, Variations: fontVariationsOfPath(key.path),
	}
	metrics, err := openInFreeSlot(tl.OpenTemporaryFont, request)
	if err != nil {
		return textshape.FontMetrics{}, false
	}
	if !f.isOtherProvider {
		if !isOpen {
			instance = openInCurrentProvider(key, request)
		}
		if instance == nil || instance.metrics.FontID != metrics.FontID {
			*f = FontInstances{layout: tl, isOtherProvider: true}
		}
	}
	if f.isOtherProvider {
		return metrics, true
	}
	if f.opened == nil || len(f.opened) >= 2*maxOpenFontInstances {
		// Most of them are closed. One that is not is opened again.
		f.opened = make(map[fontIDKey]*fontInstance)
	}
	f.opened[key] = instance
	return metrics, true
}

// openInCurrentProvider adds the instance of key to openFontInstances, in
// place of the oldest one when they are maxOpenFontInstances, and returns nil
// when it does not open. It takes no slot when a layout on the provider has
// just opened the font, as the provider gives an open font its ID again.
func openInCurrentProvider(key fontIDKey, request textshape.OpenFontRequest) *fontInstance {
	metrics, err := CurrentProvider().OpenTemporaryFont(request, nil)
	if err != nil {
		return nil
	}
	instance := &fontInstance{metrics: metrics}
	openFontInstances.Put(key, instance)
	if openFontInstances.Len() > maxOpenFontInstances {
		closeOldestFontInstance()
	}
	return instance
}

// OpenInFreeSlot opens the font of request, which is no instance of a variable
// font, with open, a method of a text layout. While every slot of
// CurrentProvider is taken, the oldest instance gives its own up.
func OpenInFreeSlot(open func(textshape.OpenFontRequest) (textshape.FontMetrics, error), request textshape.OpenFontRequest) (textshape.FontMetrics, error) {
	openFontInstancesMu.Lock()
	defer openFontInstancesMu.Unlock()
	return openInFreeSlot(open, request)
}

// openInFreeSlot is OpenInFreeSlot for a caller that holds
// openFontInstancesMu.
func openInFreeSlot(open func(textshape.OpenFontRequest) (textshape.FontMetrics, error), request textshape.OpenFontRequest) (textshape.FontMetrics, error) {
	metrics, err := open(request)
	if err != nil && isFontSlotsExhausted(err) && isCurrentProviderFull() && closeOldestFontInstance() {
		return open(request)
	}
	return metrics, err
}

// isCurrentProviderFull reports whether every slot of CurrentProvider is
// taken. If not, a layout that has no free slot is on another provider.
func isCurrentProviderFull() bool {
	provider := CurrentProvider()
	for fontID := range int32(textshape.MaxFonts) {
		if provider.Face(fontID) == nil {
			return false
		}
	}
	return true
}

// closeOldestFontInstance closes the instance that was not used for the
// longest time and frees its slot, false when none is open. Two paths may have
// one font ID, for values that an axis maps to the same place; the last of
// them closes it.
func closeOldestFontInstance() bool {
	for {
		oldest, ok := openFontInstances.RemoveOldest()
		if !ok {
			return false
		}
		if !hasOpenFontInstance(oldest.metrics.FontID) {
			_ = CurrentProvider().CloseTemporaryFont(oldest.metrics.FontID)
			return true
		}
	}
}

// hasOpenFontInstance reports whether an open instance has the font ID.
func hasOpenFontInstance(fontID int32) bool {
	for instance := range openFontInstances.Values() {
		if instance.metrics.FontID == fontID {
			return true
		}
	}
	return false
}
