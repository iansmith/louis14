package render_test

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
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

// A clip-path whose reference does not resolve to a <clipPath> clips
// nothing, for a <text> and for a shape: ClipPathClipper::
// LocalClipPathBoundingBox has no box then, so no clip is made
// (core/paint/clip_path_clipper.cc:432-441 @ a9f50e52).
func TestSVG_UnresolvedClipPathClipsNothing(t *testing.T) {
	for _, ref := range []string{"missing", "g"} {
		forEachSVGTextContent(t, svgTextHalvesGradient, `fill="green" clip-path="url(#`+ref+`)"`, func(t *testing.T, img *image.RGBA) {
			wantPixel(t, img, 40, 40, canvasGreen, "the text, clip-path: url(#"+ref+")")
		})
		img := renderSVGImageContent(t, svgTextHalvesGradient+`<rect x="10" y="10" width="60" height="60" fill="green" clip-path="url(#`+ref+`)"/>`)
		wantPixel(t, img, 40, 40, canvasGreen, "the rect, clip-path: url(#"+ref+")")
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

// A text painted as a group, for its opacity or its mask, is painted in the
// fonts it was laid out in: the page's @font-face faces. Ahem's "X" fills
// the corner of its em square; a fallback face's does not.
func TestSVGText_GroupInPageFontFace(t *testing.T) {
	const defs = `<style>@font-face { font-family: PageFace; src: url(Ahem.ttf) }</style>
<mask id="m"><rect width="120" height="120" fill="white"/></mask>`
	for _, effect := range []string{`opacity="0.5"`, `fill-opacity="0.5"`, `fill-opacity="0.5" mask="url(#m)"`} {
		for _, c := range svgTextContents {
			t.Run(effect+" "+c.name, func(t *testing.T) {
				img := renderSVGImageContent(t, defs+
					`<text x="10" y="58" style="font:60px PageFace" fill="green" `+effect+`>`+c.content+`</text>`)
				wantPixelWithinOne(t, img, 12, 12, svgTextHalfGreen, "the em square's first corner")
				wantPixelWithinOne(t, img, 68, 68, svgTextHalfGreen, "the em square's last corner")
			})
		}
	}
}

// A text wider than an effect buffer may be (maxEffectBufferDimension, 4000
// device pixels) is painted whole: 84 glyphs of 50, 4200 wide.
func TestSVGText_WiderThanAnEffectBuffer(t *testing.T) {
	glyphs := strings.Repeat("X", 84)
	for _, effect := range []string{`fill-opacity="0.5"`, `opacity="0.5"`, `fill-opacity="0.5" mask="url(#m)"`} {
		t.Run(effect, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}</style>
<svg width="4200" height="60"><mask id="m" maskUnits="userSpaceOnUse" x="0" y="0" width="4200" height="60"><rect width="4200" height="60" fill="white"/></mask>
<text x="0" y="45" style="font:50px Ahem" fill="green" `+effect+`>`+glyphs+`</text></svg>`, 4200, 60)
			wantPixelWithinOne(t, img, 25, 25, svgTextHalfGreen, "the first glyph")
			wantPixelWithinOne(t, img, 3999, 25, svgTextHalfGreen, "the last pixel of a buffer")
			wantPixelWithinOne(t, img, 4000, 25, svgTextHalfGreen, "the first pixel past a buffer")
			wantPixelWithinOne(t, img, 4175, 25, svgTextHalfGreen, "the last glyph")
		})
	}
}

// A shadow is its offset away from the glyphs as they are painted, whose
// baseline is on a whole pixel, and not from where the baseline was: here
// 0.3px down, which moves no pixel, so all of the shadow is under the text.
func TestSVGText_ShadowIsPlacedFromTheGlyphs(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}</style>
<svg width="60" height="60"><text x="20" y="36.4" style="font:20px Ahem;text-shadow:0 0.3px blue" fill="green">X</text></svg>`, 60, 60)
	wantPixel(t, img, 30, 30, canvasGreen, "the text")
	if blue := pixelBounds(img, func(c color.RGBA) bool { return c.B > c.G }); !blue.Empty() {
		t.Errorf("the shadow shows at %v, want it under the text", blue)
	}
}

// TestSVGText_ShadowIsPlacedFromTheGlyphs for upright text: the glyphs of a
// shape result, with letter-spacing and without, and text painted as strings,
// as font-variant-alternates makes it, with small caps and without.
func TestUprightText_ShadowIsPlacedFromTheGlyphs(t *testing.T) {
	for _, style := range []string{
		"", "letter-spacing: 5px", "font-variant-caps: small-caps",
		"font-variant-alternates: historical-forms", "font-variant-alternates: historical-forms; font-variant-caps: small-caps",
	} {
		t.Run(style, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>
@font-face { font-family: a; src: url(Ahem.ttf) }
body { margin: 0 }
div { position: absolute; left: 20px; top: 20.4px; font: 20px/20px a; color: green; writing-mode: vertical-rl; text-orientation: upright; text-shadow: 0 0.3px blue; `+style+` }
</style><div>X</div>`, 60, 60)
			wantPixel(t, img, 30, 30, canvasGreen, "the text")
			if blue := pixelBounds(img, func(c color.RGBA) bool { return c.B > c.G }); !blue.Empty() {
				t.Errorf("the shadow shows at %v, want it under the text", blue)
			}
		})
	}
}

// renderGreenBoxClippedBy renders a green 120×120 box with clip-path:
// url(#c), the <clipPath id="c"> being in svgContent.
func renderGreenBoxClippedBy(t *testing.T, svgContent string) *image.RGBA {
	t.Helper()
	return render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}</style>
<div style="width:120px;height:120px;background:green;clip-path:url(#c)"></div>
<svg width="0" height="0">`+svgContent+`</svg>`, 120, 120)
}

// Shapes in a <clipPath> clip with their geometry, whatever their fill:
// SVGShapePainter::PaintShape fills clip-path content in opaque black and
// does not stroke it (core/paint/svg_shape_painter.cc:103-109 @ a9f50e52).
// Two shapes, so that the clip is painted, not taken as one path.
func TestSVG_ClipPathContentShapesIgnorePaint(t *testing.T) {
	for _, paint := range []string{`fill-opacity="0"`, `fill="none"`, `fill="none" stroke="green" stroke-width="20"`} {
		t.Run(paint, func(t *testing.T) {
			img := renderGreenBoxClippedBy(t, `<g `+paint+`><clipPath id="c"><rect x="20" y="20" width="10" height="60"/><rect x="40" y="20" width="10" height="60"/></clipPath></g>`)
			wantPixel(t, img, 25, 40, canvasGreen, "inside the first shape")
			wantPixel(t, img, 45, 40, canvasGreen, "inside the second shape")
			wantPixel(t, img, 15, 40, canvasWhite, "left of the shapes")
			wantPixel(t, img, 55, 40, canvasWhite, "right of the shapes")
		})
	}
}

// svgTextHalfBlue is gutterTestBlue at alpha 0.5 over white.
var svgTextHalfBlue = color.RGBA{128, 128, 255, 255}

// A text painted as a group keeps its ::selection paint, and the group holds
// the ::selection text shadows: the 20px "X" at (10,10) is selected, and its
// shadow is 60 to its right.
func TestSVGText_OpacitySelected(t *testing.T) {
	for _, c := range svgTextContents {
		t.Run(c.name, func(t *testing.T) {
			doc := render.ParsePage(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}
text::selection, tspan::selection { fill: blue; text-shadow: 60px 0 blue }</style>
<svg width="120" height="120"><text id="t" x="10" y="26" style="font:20px Ahem" fill="green" opacity="0.5">`+c.content+`</text></svg>`)
			node := doc.Root.ElementByID("t").Children[0]
			for node.Type != html.TextNode {
				node = node.Children[0]
			}
			doc.Selection = &html.Range{StartContainer: node, StartOffset: 0, EndContainer: node, EndOffset: 1}
			img, _ := render.RenderDocument(t, doc, 120, 120, render.WithEditingState())
			wantPixelWithinOne(t, img, 20, 20, svgTextHalfBlue, "the selected glyph")
			wantPixelWithinOne(t, img, 80, 20, svgTextHalfBlue, "the selection's text shadow")
			wantPixel(t, img, 50, 20, canvasWhite, "between the glyph and its shadow")
		})
	}
}

// Text in a <clipPath> clips with its glyphs alone, whatever its fill:
// PrepareSvgPaints fills clip-path content in opaque black and does not
// stroke it (core/paint/text_painter.cc:239-244 @ a9f50e52).
func TestSVGText_ClipPathContentIgnoresPaint(t *testing.T) {
	for _, paint := range []string{`fill-opacity="0"`, `fill="none"`, `fill="url(#missing)"`, `fill="green" stroke="green" stroke-width="20"`} {
		for _, c := range svgTextContents {
			t.Run(paint+" "+c.name, func(t *testing.T) {
				img := renderGreenBoxClippedBy(t, `<clipPath id="c"><text x="10" y="58" style="font:60px Ahem" `+paint+`>`+c.content+`</text></clipPath>`)
				wantPixel(t, img, 40, 40, canvasGreen, "inside the glyph")
				wantPixel(t, img, 5, 40, canvasWhite, "left of the glyph")
				wantPixel(t, img, 80, 40, canvasWhite, "right of the glyph")
			})
		}
	}
}

// A stroked character that is an invalid byte of UTF-8 is one byte long, though
// it decodes to a character of three: the text before it is stroked.
func TestSVGText_StrokesInvalidUTF8(t *testing.T) {
	img := render.RenderPage(t, "<!DOCTYPE html><style>body { margin: 0 } text { font: 20px Ahem; fill: none; stroke: red; stroke-width: 2px }</style><svg width='100' height='60'><text x='10' y='40'>a\xff</text></svg>", 100, 60)
	if got := colorSpans(img, canvasRed, false, 0, 60); len(got) == 0 {
		t.Error("nothing is stroked")
	}
}
