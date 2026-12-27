package text

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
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
	// variantEmoji is FontDescription::VariantEmoji. It is on the Font and
	// not in the shaper's FontDescription because the fonts text is shaped
	// with depend on it, so it is part of cacheKeyID.
	variantEmoji css.FontVariantEmoji
	// variantCaps is FontDescription::VariantCaps (platform/fonts/
	// font_description.h:239 @ feb46ee808abee961e9321277b70b55697d3f8ad), which the
	// shaper applies font by font: with the font's features, or with capitals of a
	// smaller size where it has none. noSynthesisSmallCaps is
	// font-synthesis-small-caps: none (kNoneFontSynthesisSmallCaps, :117-119 of
	// that file), false where variantCaps is normal. They are on the Font, and in
	// cacheKeyID, for the reason variantEmoji is.
	variantCaps          FontVariantCaps
	noSynthesisSmallCaps bool
	// textSpacingTrim is FontDescription::text_spacing_trim_ (platform/fonts/
	// font_description.h:599 @ feb46ee808abee961e9321277b70b55697d3f8ad). It is
	// on the Font for the callers that shape with a Font alone (Shape,
	// ShapeUprightVertical). It is empty for the initial value, normal.
	textSpacingTrim css.TextSpacingTrim
	// languageOverride is FontDescription::FontLanguageOverride, "" for
	// normal. It selects glyphs, so it is part of cacheKeyID.
	languageOverride string
}

// NewFont returns the Font of a font-family value and the style's font
// selection properties, the arguments of FontPathForFamilyWithSynthesis: the
// bool before ahem is not read, as there (FontPathForFamily).
func (fc FontConfig) NewFont(family string, request fontselection.FontSelectionRequest, _, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue) *Font {
	return &Font{fontFallbackList: fc.newFontFallbackList(family, request, ahem, synthBold, synthStyle)}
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
func (f *Font) CreateFontFallbackIterator(fallbackPriority FontFallbackPriority) *FontFallbackIterator {
	return newFontFallbackIterator(f.fontFallbackList, fallbackPriority)
}

// WithVariantEmoji returns f with the font-variant-emoji value variantEmoji
// (FontDescription::SetVariantEmoji).
func (f *Font) WithVariantEmoji(variantEmoji css.FontVariantEmoji) *Font {
	if f.variantEmoji == variantEmoji {
		return f
	}
	with := *f
	with.variantEmoji, with.keyID = variantEmoji, 0
	return &with
}

// WithTextSpacingTrim returns f with the text-spacing-trim value trim
// (FontDescription::SetTextSpacingTrim, platform/fonts/font_description.h:405 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (f *Font) WithTextSpacingTrim(trim css.TextSpacingTrim) *Font {
	if trim == css.TextSpacingTrimNormal {
		trim = ""
	}
	if f.textSpacingTrim == trim {
		return f
	}
	with := *f
	with.textSpacingTrim, with.keyID = trim, 0
	return &with
}

// TextSpacingTrim is the text-spacing-trim value of f, the initial one,
// normal, if it is empty (FontDescription::GetTextSpacingTrim, platform/fonts/
// font_description.h:262 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (f *Font) TextSpacingTrim() css.TextSpacingTrim { return f.textSpacingTrim }

// WithLanguageOverride returns f with the font-language-override value
// override, an OpenType language system tag or "" for normal
// (FontDescription::SetFontLanguageOverride, platform/fonts/
// font_description.h:456 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (f *Font) WithLanguageOverride(override string) *Font {
	if f.languageOverride == override {
		return f
	}
	with := *f
	with.languageOverride, with.keyID = override, 0
	return &with
}

// withVariantCaps returns f with the font-variant-caps value caps, and
// noSynthesis for font-synthesis-small-caps: none
// (FontDescription::SetVariantCaps and SetFontSynthesisSmallCaps, platform/fonts/
// font_description.h:392 and :445 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (f *Font) withVariantCaps(caps FontVariantCaps, noSynthesis bool) *Font {
	if f.variantCaps == caps && f.noSynthesisSmallCaps == noSynthesis {
		return f
	}
	with := *f
	with.variantCaps, with.noSynthesisSmallCaps, with.keyID = caps, noSynthesis, 0
	return &with
}

// WithStyle returns f with what the FontDescription of style s has besides
// the arguments of NewFont: font-variant-emoji, text-spacing-trim,
// font-language-override, font-variant-caps and font-synthesis-small-caps.
// FontConfig.WithStyle is the same for what the fonts of the list are made with.
// A nil style leaves f as it is.
func (f *Font) WithStyle(s *css.Style) *Font {
	if s == nil {
		return f
	}
	caps := fontVariantCapsOf(s)
	return f.WithVariantEmoji(s.GetFontVariantEmoji()).
		WithTextSpacingTrim(s.GetTextSpacingTrim()).
		WithLanguageOverride(s.GetFontLanguageOverride()).
		withVariantCaps(caps, caps != FontVariantCapsNormal && !s.GetFontSynthesis().SmallCaps)
}

// PrimaryFontPath is the path of the first font of the list, whatever
// characters it has: FontPathForFamilyWithSynthesis. The primary font line
// metrics and paint use is FontPathForCharacter(' ').
func (f *Font) PrimaryFontPath() string {
	return f.fontFallbackList.determinePrimarySimpleFontData(0, false)
}

// FontPathForCharacter is the path of the first font of the list that can
// serve c: FontPathForCovering.
func (f *Font) FontPathForCharacter(c rune) string {
	return f.fontFallbackList.determinePrimarySimpleFontData(c, false)
}

// fontListKeyIDs interns the keys of cacheKeyID.
var (
	fontListKeyIDs  sync.Map
	fontListKeyNext atomic.Uint32
)

// cacheKeyID stands for every font the shaper can reach from f, in caches
// of shaping results: the fonts of the whole list with their ranges, and
// what the fallback and last resort fonts after it, the choice among them
// all (font-variant-emoji), the widths of full-width punctuation
// (text-spacing-trim) and the small capitals (font-variant-caps) depend on. Two
// Fonts with one id shape alike.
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
	// system fallback reads only the language's row. The language selects
	// glyphs of a font too.
	bold, italic := l.lastFontFace()
	fmt.Fprintf(&b, "%t%t%d|%d|%s|", bold, italic, l.genericFamily, f.variantEmoji, f.textSpacingTrim)
	b.WriteString(f.locale())
	b.WriteByte('\x03')
	b.WriteString(f.languageOverride)
	if f.variantCaps != FontVariantCapsNormal {
		fmt.Fprintf(&b, "\x03%d%t", f.variantCaps, f.noSynthesisSmallCaps)
	}
	key := b.String()
	id, ok := fontListKeyIDs.Load(key)
	if !ok {
		id, _ = fontListKeyIDs.LoadOrStore(key, fontListKeyNext.Add(1))
	}
	f.keyID = id.(uint32)
	return f.keyID
}

// locale is the language text is shaped in: FontDescription::LocaleOrDefault
// (font_description.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (f *Font) locale() string {
	if locale := f.fontFallbackList.fc.locale; locale != "" {
		return locale
	}
	return defaultLocale
}

// defaultLocale is LayoutLocale::GetDefault (platform/text/layout_locale.h:35
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the language of the browser.
const defaultLocale = "en"

// shape shapes text with f's fonts, each direction run of runs on its own
// (HarfBuzzShaper::Shape for each, shaping/harfbuzz_shaper.cc:1091 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A text without a
// right-to-left run takes the direction of its scripts: callers that do not
// know the direction give no runs, or left-to-right ones.
func (f *Font) shape(text string, runs []DirectionRun, description FontDescription) *ShapeResult {
	if text == "" {
		return &ShapeResult{}
	}
	if len(runs) == 0 {
		runs = []DirectionRun{{Start: 0, End: len(text)}}
	}
	direction := geometry.DirectionRTL
	if slices.ContainsFunc(runs, func(r DirectionRun) bool { return !r.RTL }) {
		direction = geometry.DirectionLTR
	}
	result := newShapeResult(0, len(text), direction)
	shaper := NewHarfBuzzShaper(text)
	segments := shaper.segments(description.Orientation, 0, len(text))
	rc := shaper.newRangeContext(f, description)
	rc.directionOfScript = !slices.ContainsFunc(runs, func(r DirectionRun) bool { return r.RTL })
	for _, r := range runs {
		if r.Start < 0 || r.End > len(text) || r.Start >= r.End {
			continue
		}
		rc.start, rc.end = r.Start, r.End
		rc.textDirection = geometry.DirectionLTR
		if r.RTL {
			rc.textDirection = geometry.DirectionRTL
		}
		shaper.shapeSegments(rc, segments, result)
	}
	return result
}

// Shape shapes text at fontSize with the style's OpenType features, each
// character in the first of f's fonts that has a glyph for it. runs are
// the text's direction runs; without a right-to-left one the text takes the
// direction of its scripts.
func (f *Font) Shape(text string, runs []DirectionRun, fontSize float64, features []textshape.FontFeature) *ShapeResult {
	return f.shape(text, runs, FontDescription{Size: fontSize, Features: features})
}

// ShapeUprightVertical shapes upright text of a vertical writing mode, top
// to bottom with the style's OpenType features: the advances are the
// glyphs' vertical advances (UprightVerticalAdvances), in each run's own
// font.
func (f *Font) ShapeUprightVertical(text string, fontSize float64, features []textshape.FontFeature) *ShapeResult {
	return f.shape(text, nil, FontDescription{Size: fontSize, Features: features, Orientation: css.FontOrientationVerticalUpright})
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
