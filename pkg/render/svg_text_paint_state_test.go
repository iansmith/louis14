package render_test

import (
	"image"
	"image/color"
	"testing"
)

// LOU-1277: an SVG <text> paints with its fill-opacity and stroke-opacity,
// its paint servers, and its own opacity, clip-path and mask, whether its
// characters are its own or a <tspan>'s.

// svgTextContents are the two ways the tests' one Ahem "X" (a 60×60 square
// at font-size 60) is a <text>'s content.
var svgTextContents = []struct{ name, content string }{
	{"text", `X`},
	{"tspan", `<tspan>X</tspan>`},
}

// renderSVGTextPaintState renders a 120×120 <svg> holding defs and a <text>
// with attrs whose "X" is the square (10,10)-(70,70).
func renderSVGTextPaintState(t *testing.T, defs, attrs, content string) *image.RGBA {
	t.Helper()
	return renderSVGImageContent(t, defs+
		`<text x="10" y="58" style="font:60px Ahem" `+attrs+`>`+content+`</text>`)
}

// forEachSVGTextContent runs check on the rendering of each of
// svgTextContents.
func forEachSVGTextContent(t *testing.T, defs, attrs string, check func(t *testing.T, img *image.RGBA)) {
	t.Helper()
	for _, c := range svgTextContents {
		t.Run(c.name, func(t *testing.T) {
			check(t, renderSVGTextPaintState(t, defs, attrs, c.content))
		})
	}
}

// svgTextHalfGreen is canvasGreen at alpha 0.5 over white.
var svgTextHalfGreen = color.RGBA{128, 192, 128, 255}

// fill-opacity multiplies into the fill colour's alpha
// (SVGObjectPainter::PreparePaint, core/paint/svg_object_painter.cc:136-140,
// :180 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which TextPainter's
// PrepareSvgPaints calls for a text fragment, core/paint/text_painter.cc:
// 300-303).
func TestSVGText_FillOpacity(t *testing.T) {
	forEachSVGTextContent(t, ``, `fill="green" fill-opacity="0.5"`, func(t *testing.T, img *image.RGBA) {
		wantPixelWithinOne(t, img, 40, 40, svgTextHalfGreen, "the glyph's middle")
		wantPixel(t, img, 80, 40, canvasWhite, "right of the glyph")
	})
}

// A translucent fill is as translucent when the glyphs are scaled: mazarin
// then fills their outlines instead of compositing their masks.
func TestSVGText_FillOpacityTransformed(t *testing.T) {
	for _, c := range svgTextContents {
		t.Run(c.name, func(t *testing.T) {
			img := renderSVGImageContent(t, `<text x="5" y="29" transform="scale(2)" style="font:30px Ahem" fill="green" fill-opacity="0.5">`+c.content+`</text>`)
			wantPixelWithinOne(t, img, 40, 40, svgTextHalfGreen, "the glyph's middle")
			wantPixel(t, img, 80, 40, canvasWhite, "right of the glyph")
		})
	}
}

// stroke-opacity multiplies into the stroke colour's alpha
// (svg_object_painter.cc:136-140, :180 @ a9f50e52; text_painter.cc:309-313).
// The 10-wide stroke of the Ahem square is the ring from 5 to 15 around it.
func TestSVGText_StrokeOpacity(t *testing.T) {
	forEachSVGTextContent(t, ``, `fill="none" stroke="green" stroke-width="10" stroke-opacity="0.5"`, func(t *testing.T, img *image.RGBA) {
		wantPixelWithinOne(t, img, 10, 40, svgTextHalfGreen, "the stroke's left side")
		wantPixelWithinOne(t, img, 40, 70, svgTextHalfGreen, "the stroke's bottom side")
		wantPixel(t, img, 40, 40, canvasWhite, "inside the stroke")
	})
}

// svgTextHalvesGradient is green over the left half of its reference box and
// blue over the right half.
const svgTextHalvesGradient = `<linearGradient id="g">
<stop offset="0" stop-color="green"/><stop offset="0.5" stop-color="green"/>
<stop offset="0.5" stop-color="blue"/><stop offset="1" stop-color="blue"/>
</linearGradient>`

// A gradient fills the glyphs, resolved against the text's object bounding
// box (ApplyPaintResource, svg_object_painter.cc:18-43 @ a9f50e52: the paint
// server's ApplyShader with SVGResources::ReferenceBoxForEffects).
func TestSVGText_LinearGradientFill(t *testing.T) {
	forEachSVGTextContent(t, svgTextHalvesGradient, `fill="url(#g)"`, func(t *testing.T, img *image.RGBA) {
		wantPixelWithinOne(t, img, 25, 40, canvasGreen, "the glyph's left half")
		wantPixelWithinOne(t, img, 55, 40, gutterTestBlue, "the glyph's right half")
		wantPixel(t, img, 80, 40, canvasWhite, "right of the glyph")
		wantPixel(t, img, 40, 80, canvasWhite, "below the glyph")
	})
}

// A gradient strokes the glyphs: the left side of the ring is in the
// gradient's green half, the right side in its blue half.
func TestSVGText_LinearGradientStroke(t *testing.T) {
	forEachSVGTextContent(t, svgTextHalvesGradient, `fill="none" stroke="url(#g)" stroke-width="10"`, func(t *testing.T, img *image.RGBA) {
		wantPixelWithinOne(t, img, 12, 40, canvasGreen, "the stroke's left side")
		wantPixelWithinOne(t, img, 68, 40, gutterTestBlue, "the stroke's right side")
		wantPixel(t, img, 40, 40, canvasWhite, "inside the stroke")
	})
}

// A <tspan>'s paint server resolves against the whole <text>'s object
// bounding box, not the <tspan>'s own (SVGResources::ReferenceBoxForEffects,
// core/layout/svg/svg_resources.cc:57-64 @ a9f50e52): the second "X" of two
// lies in the gradient's blue half.
func TestSVGText_TspanPaintServerUsesTextBoundingBox(t *testing.T) {
	img := renderSVGImageContent(t, svgTextHalvesGradient+
		`<text x="0" y="48" style="font:60px Ahem" fill="green">X<tspan fill="url(#g)">X</tspan></text>`)
	wantPixel(t, img, 30, 30, canvasGreen, "the first glyph")
	wantPixelWithinOne(t, img, 65, 30, gutterTestBlue, "the second glyph's left half")
	wantPixelWithinOne(t, img, 115, 30, gutterTestBlue, "the second glyph's right half")
}

// fill-opacity applies to a paint server's paint too (PreparePaint's
// flags.setAlphaf, svg_object_painter.cc:158-160 @ a9f50e52).
func TestSVGText_GradientFillOpacity(t *testing.T) {
	forEachSVGTextContent(t, svgTextHalvesGradient, `fill="url(#g)" fill-opacity="0.5"`, func(t *testing.T, img *image.RGBA) {
		wantPixelWithinOne(t, img, 25, 40, svgTextHalfGreen, "the glyph's left half")
	})
}

// A pattern fills the glyphs: its tile is green on the left and blue on the
// right, 20 wide from the user-space origin.
func TestSVGText_PatternFill(t *testing.T) {
	const pattern = `<pattern id="p" width="20" height="20" patternUnits="userSpaceOnUse">
<rect width="10" height="20" fill="green"/><rect x="10" width="10" height="20" fill="blue"/>
</pattern>`
	forEachSVGTextContent(t, pattern, `fill="url(#p)"`, func(t *testing.T, img *image.RGBA) {
		wantPixelWithinOne(t, img, 25, 40, canvasGreen, "a tile's green half")
		wantPixelWithinOne(t, img, 35, 40, gutterTestBlue, "a tile's blue half")
		wantPixelWithinOne(t, img, 45, 40, canvasGreen, "the next tile's green half")
		wantPixel(t, img, 5, 40, canvasWhite, "left of the glyph")
		wantPixel(t, img, 80, 40, canvasWhite, "right of the glyph")
	})
}

// A paint server that does not resolve falls back to the paint's colour, and
// with none paints nothing (PreparePaint, svg_object_painter.cc:152-185 @
// a9f50e52).
func TestSVGText_MissingPaintServer(t *testing.T) {
	forEachSVGTextContent(t, ``, `fill="url(#missing) green"`, func(t *testing.T, img *image.RGBA) {
		wantPixel(t, img, 40, 40, canvasGreen, "the fallback colour")
	})
	forEachSVGTextContent(t, ``, `fill="url(#missing)" stroke="green" stroke-width="10"`, func(t *testing.T, img *image.RGBA) {
		wantPixel(t, img, 40, 40, canvasWhite, "no fill")
		wantPixel(t, img, 7, 40, canvasGreen, "the stroke")
	})
}

// The <text>'s opacity applies to the text as a group (the effect node
// ScopedSVGPaintState::ApplyPaintPropertyState sets, core/paint/
// scoped_svg_paint_state.cc:126-138 @ a9f50e52): where the fill and the
// stroke overlap, from 10 to 15, the text is as transparent as elsewhere.
func TestSVGText_Opacity(t *testing.T) {
	forEachSVGTextContent(t, ``, `fill="green" stroke="green" stroke-width="10" opacity="0.5"`, func(t *testing.T, img *image.RGBA) {
		wantPixelWithinOne(t, img, 40, 40, svgTextHalfGreen, "the fill")
		wantPixelWithinOne(t, img, 7, 40, svgTextHalfGreen, "the stroke outside the fill")
		wantPixelWithinOne(t, img, 12, 40, svgTextHalfGreen, "the stroke over the fill")
		wantPixel(t, img, 80, 40, canvasWhite, "right of the text")
	})
}

// The <text>'s clip-path clips it (ScopedSVGPaintState::ApplyEffects,
// scoped_svg_paint_state.cc:102-125, :147-151 @ a9f50e52), in user space and
// in fractions of the text's object bounding box.
func TestSVGText_ClipPath(t *testing.T) {
	for _, clip := range []string{
		`<clipPath id="c"><rect x="10" y="10" width="30" height="60"/></clipPath>`,
		`<clipPath id="c" clipPathUnits="objectBoundingBox"><rect width="0.5" height="1"/></clipPath>`,
	} {
		forEachSVGTextContent(t, clip, `fill="green" clip-path="url(#c)"`, func(t *testing.T, img *image.RGBA) {
			wantPixel(t, img, 25, 40, canvasGreen, "inside the clip")
			wantPixel(t, img, 55, 40, canvasWhite, "outside the clip")
		})
	}
}

// The <text>'s mask masks it (ScopedSVGPaintState's SVGMaskPainter::Paint,
// scoped_svg_paint_state.cc:84-93 @ a9f50e52), in user space and in
// fractions of the text's object bounding box.
func TestSVGText_Mask(t *testing.T) {
	for _, mask := range []string{
		`<mask id="m" maskUnits="userSpaceOnUse" x="0" y="0" width="120" height="120"><rect x="10" y="10" width="30" height="60" fill="white"/></mask>`,
		`<mask id="m" maskContentUnits="objectBoundingBox"><rect width="0.5" height="1" fill="white"/></mask>`,
	} {
		forEachSVGTextContent(t, mask, `fill="green" mask="url(#m)"`, func(t *testing.T, img *image.RGBA) {
			wantPixel(t, img, 25, 40, canvasGreen, "inside the mask")
			wantPixel(t, img, 55, 40, canvasWhite, "outside the mask")
		})
	}
}

// Opacity, clip-path and mask compose: the clip and the mask each keep a
// part of the text and the opacity applies to what is left.
func TestSVGText_OpacityClipPathAndMask(t *testing.T) {
	const defs = `<clipPath id="c"><rect x="10" y="10" width="40" height="60"/></clipPath>
<mask id="m" maskUnits="userSpaceOnUse" x="0" y="0" width="120" height="120"><rect x="30" y="10" width="40" height="60" fill="white"/></mask>`
	forEachSVGTextContent(t, defs, `fill="green" opacity="0.5" clip-path="url(#c)" mask="url(#m)"`, func(t *testing.T, img *image.RGBA) {
		wantPixel(t, img, 20, 40, canvasWhite, "clipped in, masked out")
		wantPixelWithinOne(t, img, 40, 40, svgTextHalfGreen, "clipped in, masked in")
		wantPixel(t, img, 60, 40, canvasWhite, "clipped out, masked in")
	})
}
