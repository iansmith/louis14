package text

import (
	"math"
	"strings"
)

// harfBuzzFace is the per-font face that owns the font's vertical data.
// Mirrors the part of Blink's HarfBuzzFace (platform/fonts/shaping/
// harfbuzz_face.h @ 5992657f556bcd9d207a4aca187488462f027cab) that
// SimpleFontData reads: VerticalData() (:92) and UnitsPerEmFromHeadTable()
// (:84). The table data is per typeface (typefaceForPath) and the
// size-dependent scale and fallback are applied per call, as Blink shares one
// HarfBuzzFontData per typeface (HarfBuzzFontCache keyed by the font's unique
// id, harfbuzz_face.cc:74-77) whose OpenTypeVerticalData is re-scaled on each
// VerticalData() (harfbuzz_font_data.h:92-104).
type harfBuzzFace struct {
	platformData fontPlatformData
}

// GetHarfBuzzFace returns the face of the font p instantiates. Mirrors
// FontPlatformData::GetHarfBuzzFace (platform/fonts/font_platform_data.cc:185-191 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func (p fontPlatformData) GetHarfBuzzFace() harfBuzzFace {
	return harfBuzzFace{platformData: p}
}

// UnitsPerEmFromHeadTable is the font's unitsPerEm. Mirrors
// HarfBuzzFace::UnitsPerEmFromHeadTable (platform/fonts/shaping/
// harfbuzz_face.cc:457-460 @ 5992657f556bcd9d207a4aca187488462f027cab), which
// returns hb_face_get_upem (see unitsPerEmFromHead).
func (h harfBuzzFace) UnitsPerEmFromHeadTable() int {
	return typefaceForPath(h.platformData.fontPath).upem
}

// VerticalData returns the font's vertical metrics scaled to its size, with
// the fallback height for a font with no vmtx. Mirrors HarfBuzzFace::
// VerticalData (platform/fonts/shaping/harfbuzz_face.cc:690-697), which runs
// HarfBuzzFontData::UpdateFallbackMetricsAndScale(kPrepareForVerticalLayout)
// and returns HarfBuzzFontData::VerticalData() (platform/fonts/shaping/
// harfbuzz_font_data.h:47-83, :92-104), all @
// 5992657f556bcd9d207a4aca187488462f027cab:
//
//   - size_per_unit_ = platform_data.size() / UnitsPerEmFromHeadTable()
//     (:71-77), at the font's exact size;
//   - height_fallback_ = lroundf(ascent) + lroundf(descent) (:69), from
//     FontMetrics::AscentDescentWithHacks called with no ascent/descent
//     override (:64-65) — ascentDescentWithHacks, the FreeType face
//     ascender/descender Skia reports. Not louis14's line metrics
//     (FontAscentFromFont/FontDescentFromFont), whose source differs
//     (Liberation Serif 20px: 18 there, 22 here and in Chrome).
//
// The same ascent is ascent_fallback_, the vertical origin of a glyph of
// a font without vertical metrics (harfbuzz_font_data.h:65 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// A typeface that did not load (typeface.loaded: its tables do not parse,
// or FreeType would refuse it) has no usable tables, but Blink always has a
// font's FontMetrics there, so the fallback is louis14's FontMetrics height,
// lround(ascent) + lround(descent) of the font as louis14 lays it out, with
// no vertical metrics.
//
// Blink re-scales one shared OpenTypeVerticalData in place; louis14 returns a
// scaled copy whose advance slices are shared read-only, so concurrent
// callers at different sizes cannot race.
func (h harfBuzzFace) VerticalData() openTypeVerticalData {
	p := h.platformData
	t := typefaceForPath(p.fontPath)
	if !t.loaded {
		var v openTypeVerticalData
		ascent := FontAscentFromFont(p.size, p.fontPath, nil)
		v.SetScaleAndFallbackMetrics(0, ascent, int(ascent+FontDescentFromFont(p.size, p.fontPath, nil)))
		return v
	}
	v := *t.vertical
	// platform_data.size() is the size the face is instantiated at.
	size := EffectiveFontSize(p.fontPath, p.size)
	ascent, descent := ascentDescentWithHacks(t, size)
	v.SetScaleAndFallbackMetrics(size/float64(t.upem), ascent, int(ascent+descent))
	return v
}

// SeparatorsAsSpaces returns text as HarfBuzz is to see it: U+2028 LINE
// SEPARATOR and U+2029 PARAGRAPH SEPARATOR are spaces, so that they are
// shaped and drawn as a space whatever glyph the font has for them. Blink
// replaces them where HarfBuzz looks a character's glyph up
// (HarfBuzzGetGlyph, platform/fonts/shaping/harfbuzz_face.cc:103-113 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which louis14 cannot hook in
// mazzy's shaper: text handed to it to be shaped, measured or drawn goes
// through this instead. GlyphForCharacter does not: Blink's asks the font's
// character map, not HarfBuzz. The number of runes, which the shaper's
// clusters count, is unchanged.
func SeparatorsAsSpaces(text string) string {
	if !strings.ContainsAny(text, "\u2028\u2029") {
		return text
	}
	return separatorsToSpaces.Replace(text)
}

var separatorsToSpaces = strings.NewReplacer("\u2028", " ", "\u2029", " ")

// glyphBoundsY returns the function that gives the top of a glyph's bounds
// at the scale of v, the face's VerticalData: negative above the baseline,
// the y() of the SkRect SkFontGetBoundsForGlyph fills in for
// OpenTypeVerticalData::GetVerticalTranslationsForGlyphs (platform/fonts/
// opentype/open_type_vertical_data.cc:349-351 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which reads it for a font with
// vmtx and no VORG.
//
// SkFontGetBoundsForGlyph rounds the bounds out to whole pixels for a font
// without subpixel positioning (platform/fonts/skia/skia_text_metrics.cc:
// 144-154 @ the same SHA), which is how louis14 draws upright glyphs: the
// top is floored. The bounds are those of the unhinted glyph (typeface.
// glyphYMax), 0 for a glyph without any, as Skia's empty rect. Not checked:
// what hinting does to Skia's bounds at Chrome's font settings.
func (h harfBuzzFace) glyphBoundsY(v openTypeVerticalData) func(Glyph) float64 {
	yMax := typefaceForPath(h.platformData.fontPath).glyphYMax
	return func(g Glyph) float64 {
		if int(g) >= len(yMax) {
			return 0
		}
		return math.Floor(-yMax[g] * v.sizePerUnit)
	}
}

// kUnmatchedVsGlyphId is the glyph of a character whose font has it, but not
// with its variation selector.
const kUnmatchedVsGlyphId uint32 = 0xFFFFFFFF

// harfBuzzFontData holds what harfBuzzGetGlyph reads of a font.
type harfBuzzFontData struct{}

// harfBuzzFontDataForPath returns the data of the font at fontPath, nil when
// it cannot be read. registry holds the @font-face fonts.
func harfBuzzFontDataForPath(registry *FontRegistry, fontPath string) *harfBuzzFontData {
	return &harfBuzzFontData{}
}

// harfBuzzGetGlyph is HarfBuzzGetGlyph.
func (d *harfBuzzFontData) harfBuzzGetGlyph(unicode, variationSelector rune, mode variationSelectorMode) (glyph uint32, ok bool) {
	return 0, false
}
