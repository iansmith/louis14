package render_test

import (
	"image"
	"image/color"
	"testing"
)

// LOU-1278: textLength, lengthAdjust, letter-spacing and word-spacing on SVG
// text. Every Blink reference in this file is under core/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. The texts are in Ahem at 20px:
// every glyph but the space is a 20×20 square, 16 above the baseline.

const svgTextAhem20 = `y="16" fill="green" style="font:20px Ahem`

// wantGlyphColumns checks, on the row through the glyphs' middle, that the
// columns of green are green and those of white are white. It returns the
// rendering.
func wantGlyphColumns(t *testing.T, body string, green, white []int) *image.RGBA {
	t.Helper()
	img := renderSVGImageContent(t, body)
	for _, x := range green {
		wantPixel(t, img, x, 10, canvasGreen, body+": a glyph")
	}
	for _, x := range white {
		wantPixel(t, img, x, 10, canvasWhite, body+": a gap")
	}
	return img
}

// letter-spacing is added after each character of an SVG text as of any
// text (ShapeResultSpacing::ComputeSpacing, platform/fonts/shaping/
// shape_result_spacing.cc:103-136, on the line breaker's spacing_,
// layout/inline/line_breaker.cc:497), and the text after it goes on from
// the fragment's advance with it.
func TestSVGText_LetterSpacing(t *testing.T) {
	wantGlyphColumns(t, `<text `+svgTextAhem20+`;letter-spacing:20px">XX<tspan>X</tspan></text>`,
		[]int{2, 18, 42, 58, 82, 98}, []int{22, 38, 62, 78, 102})
}

// word-spacing is added after each space.
func TestSVGText_WordSpacing(t *testing.T) {
	wantGlyphColumns(t, `<text `+svgTextAhem20+`;word-spacing:20px">X X</text>`,
		[]int{2, 18, 62, 78}, []int{22, 38, 42, 58, 82})
}

// A letter-spaced character with an x of its own: the fragments before and
// after the cut keep their spacing.
func TestSVGText_LetterSpacingWithPositions(t *testing.T) {
	wantGlyphColumns(t, `<text x="0 60" `+svgTextAhem20+`;letter-spacing:10px">XXX</text>`,
		[]int{2, 18, 62, 78, 92, 108}, []int{22, 58, 82, 88, 112})
}

// textLength spreads the characters to the length
// (SvgTextLayoutAlgorithm::ResolveTextLength, layout/svg/
// svg_text_layout_algorithm.cc:261-423): 100 for three 20px glyphs is a gap
// of 20 between them.
func TestSVGText_TextLengthPainted(t *testing.T) {
	wantGlyphColumns(t, `<text textLength="100" `+svgTextAhem20+`">XXX</text>`,
		[]int{2, 18, 42, 58, 82, 98}, []int{22, 38, 62, 78, 102})
}

// lengthAdjust="spacingAndGlyphs" scales the glyphs along the line from the
// fragment's start (FragmentItem::BuildSvgTransformForLengthAdjust,
// layout/inline/fragment_item.cc:666-690): two 20px glyphs from 10 are 80
// wide for a textLength of 80, and their height stays.
func TestSVGText_LengthAdjustSpacingAndGlyphsPainted(t *testing.T) {
	body := `<text x="10" textLength="80" lengthAdjust="spacingAndGlyphs" ` + svgTextAhem20 + `">XX</text>`
	img := wantGlyphColumns(t, body, []int{12, 48, 52, 88}, []int{8, 92})
	wantPixel(t, img, 50, 18, canvasGreen, "the glyphs' last row")
	wantPixel(t, img, 50, 22, canvasWhite, "below the glyphs")
}

// The shadows of a letter-spaced text are spaced as its glyphs are, with a
// blur and without: a shadow paints the same glyphs at an offset
// (the shadows are a draw looper on the paint flags the text is drawn
// with, paint/text_painter.cc:221-227). The shadows here are 30px below
// glyphs that are not painted.
func TestSVGText_LetterSpacingShadow(t *testing.T) {
	for _, blur := range []string{"0", "2px"} {
		img := renderSVGImageContent(t, `<text y="16" fill="none" style="font:20px Ahem;letter-spacing:20px;text-shadow:0 30px `+blur+` green">XX</text>`)
		wantPixel(t, img, 10, 40, canvasGreen, "blur "+blur+": the first glyph's shadow")
		wantPixel(t, img, 50, 40, canvasGreen, "blur "+blur+": the second glyph's shadow")
		wantPixel(t, img, 30, 40, canvasWhite, "blur "+blur+": the gap between the shadows")
	}
}

// A negative letter-spacing pulls the glyphs over each other, and the last
// one is whole all the same, in the blurred shadow too: the two 20px glyphs
// with -10px are at 0 and 10, and the shadow ends at 30.
func TestSVGText_NegativeLetterSpacingBlurredShadow(t *testing.T) {
	img := renderSVGImageContent(t, `<text y="16" fill="none" style="font:20px Ahem;letter-spacing:-10px;text-shadow:0 30px 2px green">XX</text>`)
	wantPixel(t, img, 5, 40, canvasGreen, "the first glyph's shadow")
	wantPixel(t, img, 25, 40, canvasGreen, "the end of the last glyph's shadow")
	wantPixel(t, img, 36, 40, canvasWhite, "after the shadow")
}

// A paint server paints a lengthAdjust="spacingAndGlyphs" fragment in the
// text's user space, not in the fragment's stretched one: the fragment's
// transform goes on the canvas and its inverse on the shader
// (TextFragmentPainter::Paint, paint/text_fragment_painter.cc:665-672). The
// gradient turns from green to blue at x=60, and the two 20px glyphs
// stretched from 10 to 90 turn with it.
func TestSVGText_LengthAdjustSpacingAndGlyphsPaintServer(t *testing.T) {
	img := renderSVGImageContent(t, `<linearGradient id="g" gradientUnits="userSpaceOnUse" x1="0" x2="120" y1="0" y2="0">
<stop offset="0.5" stop-color="green"/><stop offset="0.5" stop-color="blue"/></linearGradient>
<text x="10" y="16" textLength="80" lengthAdjust="spacingAndGlyphs" fill="url(#g)" style="font:20px Ahem">XX</text>`)
	wantPixel(t, img, 40, 10, canvasGreen, "left of the gradient's turn")
	wantPixel(t, img, 80, 10, color.RGBA{B: 255, A: 255}, "right of the gradient's turn")
}

// A shadow is drawn under the fragment's lengthAdjust transform as the
// glyphs are (the draw looper's shadows respect transforms,
// paint/text_painter.cc:95-97), so its offset along the line is scaled, and
// the buffer of a transparent text covers it there: the 10px glyph is
// stretched to 30, and its shadow, 25px away, is at 75 to 105.
func TestSVGText_LengthAdjustSpacingAndGlyphsShadowInEffectBuffer(t *testing.T) {
	img := renderSVGImageContent(t, `<text opacity="0.5" y="16" textLength="30" lengthAdjust="spacingAndGlyphs" fill="none" style="font:10px Ahem;text-shadow:25px 0 green">X</text>`)
	wantPixel(t, img, 60, 12, canvasWhite, "before the shadow")
	assertNotWhite(t, img, 100, 12, "the shadow at half opacity")
}
