package text

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/text/fontselection"

	"mazarin/textshape"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// Font is a font-family value resolved against a FontConfig, the thing text
// is shaped and measured with: Blink's Font, a FontDescription with its
// FontFallbackList (font.h). Each character is shaped with the first font
// of the list that has a glyph for it (HarfBuzzShaper).
//
// A Font belongs to one goroutine: its list is filled as it is asked for
// and its cache key is kept without a lock, as Blink's Font is used on one
// thread.
//
// Layout shapes and measures with it and keeps a text fragment's shape
// result; paint draws each run of that result in the run's font, so that a
// text is never measured in a font it is not drawn in.
type Font struct {
	fontFallbackList *FontFallbackList
	// keyID is cacheKeyID's result, 0 until asked for.
	keyID uint32
}

// NewFont returns the Font of a font-family value and the style's font
// selection properties, the arguments of FontPathForFamilyWithSynthesis.
func (fc FontConfig) NewFont(family string, request fontselection.FontSelectionRequest, mono, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue) *Font {
	return &Font{fontFallbackList: fc.newFontFallbackList(family, request, mono, ahem, synthBold, synthStyle)}
}

// NewFontForPath returns the Font whose list is the one font at fontPath,
// for text without a style. Fallback follows it as it follows any list.
func (fc FontConfig) NewFontForPath(fontPath string) *Font {
	return &Font{fontFallbackList: &FontFallbackList{
		fc: fc, request: fontselection.NormalRequest, synthBold: true,
		fontList: []*fontData{simpleFontDataOf(fontPath)}, familyIndex: kCAllFamiliesScanned,
	}}
}

// CreateFontFallbackIterator returns the iterator HarfBuzzShaper walks the
// font's list with (Font::CreateFontFallbackIterator).
func (f *Font) CreateFontFallbackIterator() *FontFallbackIterator {
	return newFontFallbackIterator(f.fontFallbackList)
}

// PrimaryFontPath is the path of the first font of the list, whatever
// characters it has: FontPathForFamilyWithSynthesis. The primary font line
// metrics and paint use is FontPathForCharacter(' ').
func (f *Font) PrimaryFontPath() string {
	return f.fontFallbackList.determinePrimarySimpleFontData(0)
}

// FontPathForCharacter is the path of the first font of the list that can
// serve c: FontPathForCovering.
func (f *Font) FontPathForCharacter(c rune) string {
	return f.fontFallbackList.determinePrimarySimpleFontData(c)
}

// fontListKeyIDs interns the keys of cacheKeyID.
var (
	fontListKeyIDs  sync.Map
	fontListKeyNext atomic.Uint32
)

// cacheKeyID stands for every font the shaper can reach from f, in caches
// of shaping results: the fonts of the whole list with their ranges, and
// what the fallback and last resort fonts after it depend on. Two Fonts
// with one id shape alike.
//
// no Blink analog: Blink caches a ShapeResult on the Font's FontFallbackList
// (ShapeCache), which louis14 makes anew for each Font.
func (f *Font) cacheKeyID() uint32 {
	if f.keyID != 0 {
		return f.keyID
	}
	l := f.fontFallbackList
	var b strings.Builder
	for i := 0; ; i++ {
		data := l.FontDataAt(i)
		if data == nil {
			break
		}
		b.WriteByte('\x01')
		for _, face := range data.faces {
			b.WriteString(face.fontPath)
			for _, r := range face.ranges {
				fmt.Fprintf(&b, "|%x-%x", r.From, r.To)
			}
			b.WriteByte('\x02')
		}
	}
	// The fallback and last resort fonts after the list depend on these
	// alone: resolveBuiltinFamily reads nothing of the FontConfig, and
	// system fallback reads only the content language's row.
	bold, italic := l.lastFontFace()
	fmt.Fprintf(&b, "%t%t%t", bold, italic, l.mono)
	if row := fallbackFontsForLocale(l.fc.locale); row != nil {
		b.WriteString(row.standard)
	}
	key := b.String()
	id, ok := fontListKeyIDs.Load(key)
	if !ok {
		id, _ = fontListKeyIDs.LoadOrStore(key, fontListKeyNext.Add(1))
	}
	f.keyID = id.(uint32)
	return f.keyID
}

// shape shapes text with f's fonts: each direction run of runs is a
// segment (HarfBuzzShaper::Shape, shaping/harfbuzz_shaper.cc:1143, whose
// segments RunSegmenter
// also cuts by script and orientation, which louis14 leaves to HarfBuzz).
// No runs is one left-to-right segment.
func (f *Font) shape(text string, runs []DirectionRun, shape glyphShaper) *ShapeResult {
	result := &ShapeResult{}
	if text == "" {
		return result
	}
	if len(runs) == 0 {
		runs = []DirectionRun{{Start: 0, End: len(text)}}
	}
	var spaceGlyph func(font FontDataForRangeSet) uint32
	if strings.ContainsRune(text, kIdeographicSpace) {
		spaceGlyphs := map[string]uint32{}
		spaceGlyph = func(font FontDataForRangeSet) uint32 {
			g, ok := spaceGlyphs[font.fontPath]
			if !ok {
				if glyphs, shaped := shape.shape(font.fontPath, " ", false); shaped && len(glyphs) > 0 {
					g = glyphs[0].Glyph
				}
				spaceGlyphs[font.fontPath] = g
			}
			return g
		}
	}
	for _, r := range runs {
		if r.Start < 0 || r.End > len(text) || r.Start >= r.End {
			continue
		}
		shaper := harfBuzzShaper{text: text, shapeRange: shapeRangeWith(text, r.RTL, shape), spaceGlyph: spaceGlyph}
		shaper.shapeSegment(r.Start, r.End, f.CreateFontFallbackIterator(), result)
	}
	return result
}

// Shape shapes text at fontSize with the style's OpenType features, each
// character in the first of f's fonts that has a glyph for it. runs are
// the text's direction runs, none meaning left-to-right.
func (f *Font) Shape(text string, runs []DirectionRun, fontSize float64, features []textshape.FontFeature) *ShapeResult {
	return f.shape(text, runs, horizontalGlyphShaper(fontSize, features))
}

// ShapeUprightVertical shapes upright text of a vertical writing mode, top
// to bottom with the style's OpenType features: the advances are the
// glyphs' vertical advances (UprightVerticalAdvances), in each run's own
// font.
func (f *Font) ShapeUprightVertical(text string, fontSize float64, features []textshape.FontFeature) *ShapeResult {
	return f.shape(text, nil, uprightVerticalGlyphShaper(fontSize, features))
}

// UprightVerticalAdvances returns the vertical advance of each rune of
// upright text in a vertical writing mode, each in its own font:
// UprightVerticalAdvances with font fallback. A cluster of
// ShapeUprightVertical's result, shaped with features, advances at its
// first rune, and its other runes do not advance: to place or paint the
// text, read the clusters themselves (ShapeUprightVertical's
// ShapeResult.Clusters).
func (f *Font) UprightVerticalAdvances(text string, fontSize float64, features []textshape.FontFeature) []float64 {
	advances := make([]float64, utf8.RuneCountInString(text))
	clusters := f.ShapeUprightVertical(text, fontSize, features).Clusters()
	n := 0
	for i := range text {
		if len(clusters) > 0 && clusters[0].Start == i {
			advances[n] = clusters[0].Advance
			clusters = clusters[1:]
		}
		n++
	}
	return advances
}

// cachedWidth returns the width measure computes for text, cached by
// everything that shapes it; orientation tells the horizontal and vertical
// widths of one text apart.
func (f *Font) cachedWidth(orientation, text string, fontSize float64, features []textshape.FontFeature, measure func() float64) float64 {
	// font-size: 0 — all text has zero advance.
	if fontSize == 0 {
		return 0
	}
	key := measureCacheKey(text, fontSize, orientation+strconv.FormatUint(uint64(f.cacheKeyID()), 10), features)
	if v, ok := measureCache.Load(key); ok {
		return v.(float64)
	}
	w := measure()
	measureCache.Store(key, w)
	return w
}

// MeasureText returns the advance width of text shaped with f at fontSize:
// ShapeResult::SnappedWidth of its shape result. It is MeasureText with
// font fallback: a character the primary font has no glyph for is measured
// in the font of f's list, or the system fallback font, that has one.
func (f *Font) MeasureText(text string, fontSize float64, features []textshape.FontFeature) layoutunit.LayoutUnit {
	return shapeWidthSnap(f.cachedWidth("h\x00", text, fontSize, features, func() float64 {
		return f.Shape(text, nil, fontSize, features).Width
	}))
}

// MeasureTextVertical returns the inline advance of upright text in a
// vertical writing mode, shaped with the style's OpenType features:
// MeasureTextVerticalFromFont with font fallback.
func (f *Font) MeasureTextVertical(text string, fontSize float64, features []textshape.FontFeature) layoutunit.LayoutUnit {
	return layoutunit.FromFloat64Ceil(f.cachedWidth("v\x00", text, fontSize, features, func() float64 {
		return f.ShapeUprightVertical(text, fontSize, features).Width
	}))
}

// ShapeAdvances shapes text, composed of the direction runs runs, and
// returns its per-byte cumulative advances by logical byte position:
// ShapeAdvancesMixed with font fallback.
func (f *Font) ShapeAdvances(text string, runs []DirectionRun, fontSize float64, features []textshape.FontFeature) ShapeCumulative {
	return shapeAdvancePairSnap(f.Shape(text, runs, fontSize, features).positionsForOffsets(len(text)))
}
