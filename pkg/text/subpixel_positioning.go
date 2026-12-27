package text

import (
	"math"
	"sync/atomic"

	"mazarin/textshape"
)

// noSubpixelPositioning is FontDescription's use_subpixel_text_positioning_,
// negated: the zero value has it on.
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
// of a document and its paint, nor while a text is shaped.
func SetSubpixelPositioning(on bool) {
	noSubpixelPositioning.Store(!on)
	measureCache.Clear()
	hanKerningDataByFont.Clear()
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
