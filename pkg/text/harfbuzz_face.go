package text

import (
	"bytes"
	"math"
	"os"
	"strings"
	"sync"
	"unicode/utf8"

	"louis14/pkg/text/csstest"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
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
// glyphTop), 0 for a glyph without any, as Skia's empty rect. Not checked:
// what hinting does to Skia's bounds at Chrome's font settings.
func (h harfBuzzFace) glyphBoundsY(v openTypeVerticalData) func(Glyph) float64 {
	t := typefaceForPath(h.platformData.fontPath)
	return func(g Glyph) float64 { return math.Floor(-t.glyphTop(g) * v.sizePerUnit) }
}

// kUnmatchedVsGlyphId is the glyph of a character its font has, but not in
// the variation or the presentation asked for, so that another font of the
// list may have it. Mirrors kUnmatchedVSGlyphId (platform/fonts/shaping/
// harfbuzz_face.h:106-107 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// kUnmatchedVsGlyphId @ feb46ee808abee961e9321277b70b55697d3f8ad).
const kUnmatchedVsGlyphId uint32 = 0xFFFFFFFF

// harfBuzzFontData holds what harfBuzzGetGlyph reads of a font, the part of
// Blink's HarfBuzzFontData (platform/fonts/shaping/harfbuzz_font_data.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) that looks glyphs up. It keeps
// the parsed character map, not the font's bytes.
type harfBuzzFontData struct {
	cmap font.Cmap
	// variations is the map's format 14 subtable.
	variations font.UnicodeVariations
	// hasColorTable is
	// ColorTableLookup::TypefaceHasAnySupportedColorTable.
	hasColorTable bool
}

// harfBuzzFontDataByPath holds harfBuzzFontDataForPath's answers, nil for a
// font without a readable character map. The path of an @font-face font names
// its bytes (registeredFontFamily).
var harfBuzzFontDataByPath sync.Map

// harfBuzzFontDataForPath returns the data of the font at fontPath, nil when
// it cannot be read. registry holds the @font-face fonts. That there is no
// such font is not kept: another registry may have it. The character map is
// the same at every size and variation position.
func harfBuzzFontDataForPath(registry *FontRegistry, fontPath string) *harfBuzzFontData {
	fontPath = baseFontPath(fontPath)
	if data, ok := harfBuzzFontDataByPath.Load(fontPath); ok {
		return data.(*harfBuzzFontData)
	}
	var file opentype.Resource
	if data := registeredFontBytes(registry, fontPath); data != nil {
		if sfnt, err := decodeWebFont(data); err == nil {
			data = sfnt
		}
		file = bytes.NewReader(data)
	} else {
		f, err := os.Open(fontPath)
		if err != nil {
			return nil
		}
		defer f.Close()
		file = f
	}
	data := newHarfBuzzFontData(file)
	harfBuzzFontDataByPath.Store(fontPath, data)
	return data
}

// registeredFontBytes returns the bytes of the registered buffer openFont
// resolves fontPath to, nil when there is none and the path is a file's. The
// order is typefaceForPath's.
func registeredFontBytes(registry *FontRegistry, fontPath string) []byte {
	if registry != nil {
		registry.mu.Lock()
		defer registry.mu.Unlock()
		for i := range registry.entries {
			if e := &registry.entries[i]; e.path() == fontPath || e.unadjustedPath() == fontPath {
				return e.Data
			}
		}
	}
	family, variant := FontPathToFamilyVariant(fontPath)
	for i := range csstest.Entries {
		if e := &csstest.Entries[i]; e.Family == family && e.Variant == variant {
			return e.Data
		}
	}
	return nil
}

// newHarfBuzzFontData reads the tables it needs, no others, of a font file;
// nil when it has no character map.
func newHarfBuzzFontData(file opentype.Resource) *harfBuzzFontData {
	loaders, err := opentype.NewLoaders(file)
	if err != nil || len(loaders) == 0 {
		return nil
	}
	ld := loaders[0]
	cmapTable, _, err := tables.ParseCmap(copyOpenTypeTable(ld, tagCmap))
	if err != nil {
		return nil
	}
	// A font without OS/2 has the zero FontPage.
	os2, _, _ := tables.ParseOs2(copyOpenTypeTable(ld, tagOS2))
	cmap, variations, err := font.ProcessCmap(cmapTable, os2.FontPage())
	if err != nil {
		return nil
	}
	return &harfBuzzFontData{cmap: cmap, variations: variations, hasColorTable: hasAnySupportedColorTable(ld)}
}

const tagCmap = 0x636d6170

// hasAnySupportedColorTable reports whether the font has the tables of one
// of the colour glyph formats. Mirrors
// ColorTableLookup::TypefaceHasAnySupportedColorTable (platform/fonts/
// opentype/color_table_lookup.cc:19-65 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasAnySupportedColorTable(ld *opentype.Loader) bool {
	has := func(tag string) bool { return ld.HasTable(opentype.MustNewTag(tag)) }
	return has("sbix") || has("CPAL") && has("COLR") || has("CBDT") && has("CBLC")
}

// variationGlyph is hb_font_get_variation_glyph: the glyph of the sequence
// in the format 14 subtable, which may be the character's own.
func (d *harfBuzzFontData) variationGlyph(c, variationSelector rune) (glyph uint32, ok bool) {
	variant, found := d.variations.GetGlyphVariant(c, variationSelector)
	switch found {
	case font.VariantFound:
		return uint32(variant), true
	case font.VariantUseDefault:
		return d.nominalGlyph(c)
	}
	return 0, false
}

// nominalGlyph is hb_font_get_nominal_glyph, for which a character mapped to
// glyph 0 has none.
func (d *harfBuzzFontData) nominalGlyph(c rune) (glyph uint32, ok bool) {
	nominal, ok := d.cmap.Lookup(c)
	return uint32(nominal), ok && nominal != 0
}

// harfBuzzGetGlyph returns the font's glyph for c, followed by
// variationSelector unless that is 0; false when it has none, and
// kUnmatchedVsGlyphId when it has c but not as the selector or, for an emoji
// without one, mode asks for. Mirrors HarfBuzzGetGlyph (platform/fonts/
// shaping/harfbuzz_face.cc:88-229 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and with selector 0
// HarfBuzzGetNominalGlyph. The caller checks the unicode-range (:97-100).
func (d *harfBuzzFontData) harfBuzzGetGlyph(c, variationSelector rune, mode variationSelectorMode) (glyph uint32, ok bool) {
	if c == '\u2028' || c == '\u2029' {
		c = kSpace
	}

	isSequence := !shouldIgnoreVariationSelector(mode) &&
		isUnicodeVariationSelector(variationSelector) && isVariationSequence(c, variationSelector)
	if !isSequence {
		if !useFontVariantEmojiVariationSelector(mode) || !isEmoji(c) {
			if variationSelector != 0 {
				return d.variationGlyph(c, variationSelector)
			}
			return d.nominalGlyph(c)
		}
		switch {
		case mode == kForceVariationSelector15, mode == kUseUnicodeDefaultPresentation && isEmojiTextDefault(c):
			variationSelector = variationSelector15
		case mode == kForceVariationSelector16, mode == kUseUnicodeDefaultPresentation && isEmojiEmojiDefault(c):
			variationSelector = variationSelector16
		}
	}

	if glyph, ok = d.variationGlyph(c, variationSelector); ok {
		return glyph, true
	}
	if glyph, ok = d.nominalGlyph(c); !ok {
		return 0, false
	}
	// The font has the character alone. An emoji is taken to be in colour
	// in a font with colour tables, and in text presentation in another.
	switch variationSelector {
	case variationSelector15:
		if !d.hasColorTable {
			return glyph, true
		}
	case variationSelector16:
		if d.hasColorTable {
			return glyph, true
		}
	}
	return kUnmatchedVsGlyphId, true
}

// unmatchedCharacters returns the byte offsets in text of the characters
// whose glyph is kUnmatchedVsGlyphId in the font at fontPath, in order. Of a
// character followed by a selector HarfBuzz asks for the sequence and, if
// that fails, for the character alone (hb-ot-shape-normalize.cc
// handle_variation_selector_cluster). The font is read only for a text with
// a character mode or a selector concerns.
//
// no Blink analog: Blink answers HarfBuzz while it shapes, which louis14
// cannot do in mazzy's shaper. So mazzy draws the font's own glyph where
// font-variant-emoji forces a selector for which the font has another glyph.
func unmatchedCharacters(registry *FontRegistry, fontPath, text string, mode variationSelectorMode) []int {
	useFontVariantEmoji := useFontVariantEmojiVariationSelector(mode)
	if shouldIgnoreVariationSelector(mode) ||
		!useFontVariantEmoji && !containsVariationSelector(text) {
		return nil
	}
	var unmatched []int
	next, nextSize := utf8.DecodeRuneInString(text)
	for i := 0; i < len(text); {
		at, c := i, next
		i += nextSize
		next, nextSize = utf8.DecodeRuneInString(text[i:])
		var variationSelector rune
		if isUnicodeVariationSelector(next) {
			variationSelector = next
		} else if !useFontVariantEmoji || !isEmoji(c) {
			continue
		}
		data := harfBuzzFontDataForPath(registry, fontPath)
		if data == nil {
			return nil
		}
		glyph, ok := data.harfBuzzGetGlyph(c, variationSelector, mode)
		if !ok && variationSelector != 0 {
			glyph, _ = data.harfBuzzGetGlyph(c, 0, mode)
		}
		if glyph == kUnmatchedVsGlyphId {
			unmatched = append(unmatched, at)
		}
	}
	return unmatched
}
