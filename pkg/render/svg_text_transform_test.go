package render_test

import (
	"image"
	"testing"
)

// LOU-668: an SVG <text> paints inside its transform, in the font its
// presentation attributes name.

// renderSVGTextOverRed renders a 120×120 <svg> holding a red 60×60 square at
// the origin and text: an Ahem "X" (a 60×60 green square at font-size 60,
// 48 above the baseline and 12 below) with the attributes attrs.
func renderSVGTextOverRed(t *testing.T, attrs string) *image.RGBA {
	t.Helper()
	return renderSVGImageContent(t, `<rect width="60" height="60" fill="red"/>
<text fill="green" `+attrs+`>X</text>`)
}

// wantGreenSquareOverRed checks that the green 60×60 glyph covers the red
// square and nothing else.
func wantGreenSquareOverRed(t *testing.T, img *image.RGBA, why string) {
	t.Helper()
	wantPixel(t, img, 1, 1, canvasGreen, why+": the square's first corner")
	wantPixel(t, img, 58, 58, canvasGreen, why+": the square's last corner")
	wantPixel(t, img, 30, 30, canvasGreen, why+": the square's middle")
	wantPixel(t, img, 62, 30, canvasWhite, why+": right of the square")
	wantPixel(t, img, 30, 62, canvasWhite, why+": below the square")
}

// font-family and font-size are presentation attributes: they map to the
// CSS properties of the same name (CssPropertyIdForSVGAttributeName,
// core/svg/svg_element.cc:318-393 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), a unitless font-size being user
// units, and a CSS declaration wins over them.
func TestSVGText_FontPresentationAttributes(t *testing.T) {
	for _, attrs := range []string{
		`x="0" y="48" font-family="Ahem" font-size="60"`,
		`x="0" y="48" font-family="Ahem" font-size="60px"`,
		`x="0" y="48" font-family="serif" font-size="10" style="font-family:Ahem;font-size:60px"`,
	} {
		wantGreenSquareOverRed(t, renderSVGTextOverRed(t, attrs), attrs)
	}
}

// A <text> paints inside its local transform (LayoutSVGText::Paint's
// ScopedSVGTransformState, core/layout/svg/layout_svg_text.cc:182-204 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): its CSS transform, or its
// `transform` attribute (LayoutSVGBlock::UpdateTransformAfterLayout,
// layout_svg_block.cc:100-119), percentages resolving against the reference
// box transform-box names (TransformHelper::ComputeReferenceBox,
// transform_helper.cc:93-117): the 120×120 viewport for view-box, as in
// css-transforms/transform-box/view-box-mutation-002, or the text's object
// bounding box, here 60×60, for fill-box.
func TestSVGText_Transformed(t *testing.T) {
	const font = `style="font:60px Ahem;`
	for _, attrs := range []string{
		`x="30" y="48" ` + font + `transform:translate(-30px,0)"`,
		`x="30" y="48" ` + font + `" transform="translate(-30)"`,
		`x="30" y="48" ` + font + `transform-box:view-box;transform:translate(-25%,0)"`,
		`x="30" y="48" ` + font + `transform-box:fill-box;transform:translate(-50%,0)"`,
		`x="0" y="-12" ` + font + `transform-box:fill-box;transform:translate(0,100%)"`,
		// Rotating half a turn around the centre of the box leaves the
		// square where it is.
		`x="0" y="48" ` + font + `transform-box:fill-box;transform-origin:center;transform:rotate(180deg)"`,
		// The stroke box is the fill box outset by the stroke width
		// (SVGLayoutSupport::ExtendTextBBoxWithStroke,
		// svg_layout_support.cc:253-268): 80 wide.
		`x="20" y="48" stroke="transparent" stroke-width="10" ` + font + `transform-box:stroke-box;transform:translate(-25%,0)"`,
	} {
		wantGreenSquareOverRed(t, renderSVGTextOverRed(t, attrs), attrs)
	}
}

// A <text>'s transform composes with its ancestors'.
func TestSVGText_TransformComposesWithAncestors(t *testing.T) {
	img := renderSVGImageContent(t, `<rect width="60" height="60" fill="red"/>
<g transform="translate(-10)"><text x="30" y="48" fill="green" transform="translate(-20)" style="font:60px Ahem">X</text></g>`)
	wantGreenSquareOverRed(t, img, "group and text transforms")
}
