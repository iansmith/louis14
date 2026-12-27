package text

import (
	"math"
	"strings"
	"sync/atomic"

	"mazarin/textshape"
)

// noSubpixelPositioning is FontDescription's use_subpixel_text_positioning_
// (platform/fonts/font_description.h:611 @
// feb46ee808abee961e9321277b70b55697d3f8ad), negated: the zero value has it on.
var noSubpixelPositioning atomic.Bool

// SetSubpixelPositioning sets whether the glyphs of a text are placed at
// fractions of a pixel, as they are unless this turns it off
// (FontDescription::SetSubpixelPositioning, platform/fonts/
// font_description.h:475, for the whole process as there). Without it the
// advances of glyphs, their kerning and their offsets are whole pixels. Chrome
// on Linux has none where the system asks for full hinting and not for subpixel
// positioning (WebFontRenderStyle::ApplyToSkFont, platform/fonts/
// web_font_render_style.cc:106-113, both @
// feb46ee808abee961e9321277b70b55697d3f8ad).
//
// Layout and paint read the one value. It must not change between the layout
// of a document and its paint, nor while a text is shaped. restore sets what was
// set before.
func SetSubpixelPositioning(on bool) (restore func()) {
	before := SubpixelPositioning()
	noSubpixelPositioning.Store(!on)
	measureCache.Clear()
	hanKerningDataByFont.Clear()
	return func() { SetSubpixelPositioning(before) }
}

// SubpixelPositioning reports what SetSubpixelPositioning set
// (FontDescription::SubpixelPositioning, platform/fonts/font_description.h:478
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func SubpixelPositioning() bool { return !noSubpixelPositioning.Load() }

// roundHarfBuzzPosition is value, the advance or an offset of a glyph as a shape
// result has it: a whole number of pixels without subpixel positioning, a half
// rounded away from zero (RoundHarfBuzzPosition, platform/fonts/shaping/
// harfbuzz_shaper.cc:290-297, for the fonts of :357-359 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func roundHarfBuzzPosition(value float64) float64 {
	if SubpixelPositioning() {
		return value
	}
	return math.Round(value)
}

// roundHarfBuzzBufferPositions rounds the advances and the offsets of glyphs
// (RoundHarfBuzzBufferPositions, platform/fonts/shaping/harfbuzz_shaper.cc:
// 299-310 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func roundHarfBuzzBufferPositions(glyphs []ShapeResultGlyph) {
	for i := range glyphs {
		g := &glyphs[i]
		g.Advance = roundHarfBuzzPosition(g.Advance)
		g.OffsetX, g.OffsetY = roundHarfBuzzPosition(g.OffsetX), roundHarfBuzzPosition(g.OffsetY)
	}
}

// isFallbackSpace reports whether c is a space character that HarfBuzz gives a
// width of its own where the font has no glyph for it
// (hb_unicode_funcs_t::space_fallback_type, src/hb-unicode.hh:218-242 @
// 316e8022228475d7cf35c2b08f6acd5ebf93da57, less U+0020 and U+00A0, which keep
// that of U+0020).
func isFallbackSpace(c rune) bool {
	return c >= '\u2000' && c <= '\u200a' || c == '\u202f' || c == '\u205f' || c == kIdeographicSpace
}

// fallbackSpaces returns the function that gives what ownAdvance is for a glyph
// of text that stands for a fallback space: it is the glyph of U+0020 with the
// advance HarfBuzz puts in place of that one's (_hb_ot_shape_fallback_spaces,
// src/hb-ot-shape-fallback.cc:559-644 @
// 316e8022228475d7cf35c2b08f6acd5ebf93da57). own is not in whole pixels then: a
// part of the em is no width of a glyph, which Blink would round. ok is false for
// any other glyph.
func (d simpleFontData) fallbackSpaces(text string) func(g ShapeResultGlyph) (own, shaped float64, ok bool) {
	none := func(ShapeResultGlyph) (own, shaped float64, ok bool) { return 0, 0, false }
	if !strings.ContainsFunc(text, isFallbackSpace) || !d.platformData.GetHarfBuzzFace().VerticalData().IsOpenType() {
		return none
	}
	face := faceInCurrentProvider(d.platformData.fontPath, d.platformData.size)
	if face == nil {
		return none
	}
	space, ok := face.NominalGlyph(kSpace)
	if !ok {
		return none
	}
	characters := []rune(text)
	return func(g ShapeResultGlyph) (own, shaped float64, ok bool) {
		if g.Glyph != uint32(space) || g.CharacterIndex >= len(characters) {
			return 0, 0, false
		}
		c := characters[g.CharacterIndex]
		if _, hasGlyph := face.NominalGlyph(c); hasGlyph || !isFallbackSpace(c) {
			return 0, 0, false
		}
		own, shaped = d.fallbackSpaceAdvance(c, func(like string) Glyph {
			for _, l := range like {
				if glyph, ok := face.NominalGlyph(l); ok {
					return Glyph(glyph)
				}
			}
			return Glyph(space)
		})
		return own, shaped, true
	}
}

// fallbackSpaceAdvance is what fallbackSpaces' function returns for the fallback
// space c. first returns the glyph of the first of some characters that the font
// has, or that of U+0020.
func (d simpleFontData) fallbackSpaceAdvance(c rune, first func(characters string) Glyph) (own, shaped float64) {
	size := EffectiveFontSize(d.platformData.fontPath, d.platformData.size)
	openedEm := math.Round(size) * 64
	partOfEm := func(n float64) (own, shaped float64) {
		return size / n, math.Floor((openedEm+math.Floor(n/2))/n) / 64
	}
	switch c {
	case '\u2000', '\u2002':
		return partOfEm(2)
	case '\u2004':
		return partOfEm(3)
	case '\u2005':
		return partOfEm(4)
	case '\u2006':
		return partOfEm(6)
	case '\u2007':
		own, _ = d.ownAdvance(first("0123456789"))
		// mazarin's HarfBuzz takes the last digit instead (fallbackSpaces,
		// go-text/typesetting v0.3.4 harfbuzz/ot_shape_fallback.go).
		_, shaped = d.ownAdvance(first("9876543210"))
		return own, shaped
	case '\u2008':
		return d.ownAdvance(first(".,"))
	case '\u2009':
		return partOfEm(5)
	case '\u200a':
		return partOfEm(16)
	case '\u202f':
		own, shaped = d.ownAdvance(first(" "))
		return own / 2, math.Floor(shaped*64/2) / 64
	case '\u205f':
		return size * 4 / 18, math.Floor(openedEm*4/18) / 64
	default: // U+2001, U+2003 and U+3000
		return partOfEm(1)
	}
}

// ShapeWholePixels shapes a string that is painted in the one font at fontPath
// as the rasterizer shapes one, and places its glyphs as shape results have them
// without subpixel positioning. It returns the glyphs, their origins from the
// string's, and the string's advance; ok is false when the font cannot shape str.
// No Blink analog: Blink paints shape results alone.
func ShapeWholePixels(str, fontPath string, fontSize float64, features []textshape.FontFeature) (glyphs []uint32, origins []textshape.Point, advance float64, ok bool) {
	shaped, ok := horizontalGlyphShaper(fontSize, features).shapeRounded(fontPath, textshape.ShapingParams{Text: str, Script: textshape.ScriptLatin})
	glyphs, origins = make([]uint32, len(shaped)), make([]textshape.Point, len(shaped))
	for i := range shaped {
		g := &shaped[i]
		glyphs[i], origins[i] = uint32(g.Glyph), textshape.Point{X: advance + g.OffsetX, Y: g.OffsetY}
		advance += g.Advance
	}
	return glyphs, origins, advance, ok
}
