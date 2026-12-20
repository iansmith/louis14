package render_test

import (
	"image"
	"testing"

	"louis14/pkg/render"
)

// LOU-797: an SVG <image> is a LayoutSVGImage leaf.

// renderSVGImagePage renders a 120×120 page with an <svg> holding body and
// two filters: #flood floods red over a userSpaceOnUse region (0,0)-(100,100),
// #obb floods green over the default objectBoundingBox region.
func renderSVGImagePage(t *testing.T, body string) *image.RGBA {
	t.Helper()
	return renderSVGImageContent(t, `<defs>
<filter id="flood" filterUnits="userSpaceOnUse" x="0" y="0" width="100" height="100"><feFlood flood-color="red"/></filter>
<filter id="obb"><feFlood flood-color="green"/></filter></defs>`+body)
}

// An <image> with no image (no href) paints nothing, its filter included:
// SVGImagePainter::Paint returns first when the image resource has no image
// (svg_image_painter.cc:41-44 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// LayoutImageResource::HasImage, layout_image_resource.h:55), as for
// svg-empty-element-with-filter-001's <image height="0">.
func TestSVGImageElement_NoImagePaintsNothing(t *testing.T) {
	for _, el := range []string{
		`<image x="10" y="10" width="10" height="0" filter="url(#flood)"/>`,
		`<image x="10" y="10" width="40" height="40" filter="url(#flood)"/>`,
	} {
		img := renderSVGImagePage(t, el)
		wantPixel(t, img, 5, 5, canvasWhite, el+": no image, no flood")
		wantPixel(t, img, 90, 90, canvasWhite, el+": no image, no flood")
	}
}

// An <image> with an image (an href, here one that does not load: the
// resource exists with an error) runs its filter even when its viewport is
// empty: the paint state and its filter are set up before PaintForeground's
// empty-viewport return (svg_image_painter.cc:47-86, 95-98 @ a9f50e52).
func TestSVGImageElement_ImageRunsItsFilter(t *testing.T) {
	img := renderSVGImagePage(t, `<image href="missing.png" x="10" y="10" width="10" height="0" filter="url(#flood)"/>`)
	wantPixel(t, img, 5, 5, canvasRed, "the userSpaceOnUse flood")
	wantPixel(t, img, 90, 90, canvasRed, "the userSpaceOnUse flood")
}

// An <image>'s box is its x, y, width and height (LayoutSVGImage::
// UpdateBoundingBox, layout_svg_image.cc:140-153 @ a9f50e52), which a
// parent's bounding box unites (HasValidBoundingBoxForContainer,
// svg_content_container.cc:102-104): a <g> under an objectBoundingBox
// filter floods around its image. They are the computed CSS properties the
// attributes map to (SVGImageElement's x_/y_/width_/height_ are bound to
// CSSPropertyID::kX/kY/kWidth/kHeight, svg_image_element.cc:41-64), so CSS
// sets them too.
func TestSVGImageElement_BoxPropagatesToGroup(t *testing.T) {
	// CSS lengths resolve with CSS units and math: 0.2in is 19.2px, and
	// calc() works.
	for _, size := range []string{`width="40" height="20"`, `style="width:40px;height:20px"`,
		`style="width:calc(10px + 30px);height:0.2in"`} {
		img := renderSVGImagePage(t, `<g filter="url(#obb)"><image x="10" y="10" `+size+`/></g>`)
		wantPixel(t, img, 30, 20, canvasGreen, size+": the group's flood over the image's box")
		wantPixel(t, img, 5, 5, canvasWhite, size+": outside the group's region")
		wantPixel(t, img, 90, 90, canvasWhite, size+": outside the group's region")
	}
}

// A filtered element's output is clipped and masked after the filter: the
// clip and mask recorders nest outside the filter's in ScopedSVGPaintState
// (core/paint/scoped_svg_paint_state.cc @ a9f50e52), for an <image> and a
// <g> as for a shape. #c and #m keep only (0,0)-(40,40).
func TestSVGImageElement_FilteredOutputClippedAndMasked(t *testing.T) {
	const clipMaskDefs = `<defs><clipPath id="c"><rect width="40" height="40"/></clipPath>
<mask id="m" maskUnits="userSpaceOnUse" x="0" y="0" width="100" height="100"><rect width="40" height="40" fill="white"/></mask></defs>`
	for _, el := range []string{
		`<image href="missing.png" width="10" height="10" filter="url(#flood)" clip-path="url(#c)"/>`,
		`<image href="missing.png" width="10" height="10" filter="url(#flood)" mask="url(#m)"/>`,
		`<g filter="url(#flood)" clip-path="url(#c)"><rect width="10" height="10" fill="blue"/></g>`,
	} {
		img := renderSVGImagePage(t, clipMaskDefs+el)
		wantPixel(t, img, 20, 20, canvasRed, el+": the flood inside the clip or mask")
		wantPixel(t, img, 50, 50, canvasWhite, el+": the flood clipped or masked away")
	}
}

// feImage reads its href as SVGAnimatedHref does: a specified href wins even
// when empty, so href="" with xlink:href="#src" has no image
// (svg_animated_href.cc:71-81 @ a9f50e52).
func TestFEImage_EmptyHrefWinsOverXlinkHref(t *testing.T) {
	img := renderSVGImagePage(t, `<defs><rect id="src" width="50" height="50" fill="green"/>
<filter id="fi" filterUnits="userSpaceOnUse" x="0" y="0" width="100" height="100"><feImage href="" xlink:href="#src"/></filter></defs>
<rect width="100" height="100" fill="blue" filter="url(#fi)"/>`)
	wantPixel(t, img, 20, 20, canvasWhite, "no image: href is specified and empty")
}

// A filtered element's clip-path and mask resolve against its own reference
// box, wherever it sits, as Blink resolves them for any element
// (SVGResources::ReferenceBoxForEffects): userSpaceOnUse in user space with
// percentages of the viewport (LayoutSVGResourceContainer::ResolveRectangle,
// layout_svg_resource_container.cc:124-137 @ a9f50e52; no content transform,
// MaskToContentTransform, svg_mask_painter.cc:34-47), objectBoundingBox as
// fractions of the box. Each <g> sits at (50,50)-(90,90) under the red flood
// over (0,0)-(100,100).
func TestSVGEffects_ClipMaskReferenceBoxAwayFromOrigin(t *testing.T) {
	const defs = `<defs>
<mask id="mu" maskUnits="userSpaceOnUse" x="0" y="0" width="40" height="40"><rect width="40" height="40" fill="white"/></mask>
<mask id="mo" maskContentUnits="objectBoundingBox"><rect width=".5" height=".5" fill="white"/></mask>
<clipPath id="co" clipPathUnits="objectBoundingBox"><rect width=".5" height=".5"/></clipPath></defs>`
	const boxContent = `<rect x="50" y="50" width="40" height="40" fill="blue"/></g>`
	img := renderSVGImagePage(t, defs+`<g filter="url(#flood)" mask="url(#mu)">`+boxContent)
	wantPixel(t, img, 20, 20, canvasRed, "userSpaceOnUse mask: the flood kept over (0,0)-(40,40) in user space")
	wantPixel(t, img, 60, 60, canvasWhite, "userSpaceOnUse mask: not offset to the group's box")
	for _, effect := range []string{`mask="url(#mo)"`, `clip-path="url(#co)"`} {
		img := renderSVGImagePage(t, defs+`<g filter="url(#flood)" `+effect+`>`+boxContent)
		wantPixel(t, img, 60, 60, canvasRed, effect+": kept over the box's top-left quarter (50..70)")
		wantPixel(t, img, 80, 80, canvasWhite, effect+": the rest of the box masked away")
		wantPixel(t, img, 20, 20, canvasWhite, effect+": outside the box")
	}
}

// A percentage in an <image>'s CSS x, y, width or height, bare or inside
// calc(), is of the SVG viewport: width for x and width, height for y and
// height (SVGViewportResolver, as LayoutSVGImage::UpdateBoundingBox
// resolves them, layout_svg_image.cc:140-153 @ a9f50e52), not of the page.
// On an 800px page, a 200x100 <svg>'s calc(50%) is 100 wide and 50 high.
func TestSVGImageElement_CalcPercentOfSVGViewport(t *testing.T) {
	page := func(size string) *image.RGBA {
		return render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}</style>
<svg width="200" height="100"><defs><filter id="obb"><feFlood flood-color="green"/></filter></defs>
<g filter="url(#obb)"><image style="`+size+`"/></g></svg>`, 800, 120)
	}
	img := page("width:calc(50%);height:calc(50%)")
	wantPixel(t, img, 50, 25, canvasGreen, "calc(50%): a 100x50 box")
	wantPixel(t, img, 150, 25, canvasWhite, "calc(50%): 50% of 200, not of the 800px page")
	img = page("width:calc(10% + 5px);height:50px")
	wantPixel(t, img, 20, 25, canvasGreen, "calc(10% + 5px): a 25px-wide box")
	wantPixel(t, img, 50, 25, canvasWhite, "calc(10% + 5px): 10% of 200, not of the 800px page")
	img = page("x:calc(25%);y:calc(20%);width:20px;height:20px")
	wantPixel(t, img, 60, 30, canvasGreen, "x 25% of 200 and y 20% of 100: a box at (50,20)")
	wantPixel(t, img, 10, 10, canvasWhite, "the box is not at the origin")
}

// An <image> built by script keeps its geometry: createElementNS gives it
// the SVG namespace (Document::createElementNS, document.cc @ a9f50e52), so
// its x, y, width and height map to CSS as a parsed one's do.
func TestSVGImageElement_ScriptBuiltKeepsGeometry(t *testing.T) {
	img, _ := renderScripted(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}</style>
<svg width="120" height="120"><defs><filter id="obb"><feFlood flood-color="green"/></filter></defs><g id="g" filter="url(#obb)"></g></svg>
<script>
var im = document.createElementNS("http://www.w3.org/2000/svg", "image");
im.setAttribute("x", "20"); im.setAttribute("y", "20");
im.setAttribute("width", "50"); im.setAttribute("height", "50");
document.getElementById("g").appendChild(im);
</script>`, 120, 120)
	wantPixel(t, img, 45, 45, canvasGreen, "the group's flood over the script-built image's box")
	wantPixel(t, img, 5, 5, canvasWhite, "the box starts at (20,20), not (0,0)")
}

// LOU-668: an SVG <image> draws its image.

// renderSVGImageContent renders a 120×120 page whose <svg> holds body.
func renderSVGImageContent(t *testing.T, body string) *image.RGBA {
	t.Helper()
	return render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}</style>
<svg width="120" height="120">`+body+`</svg>`, 120, 120)
}

// The image is drawn into the object bounding box (SVGImagePainter::
// PaintForeground: dest_rect = ObjectBoundingBox, svg_image_painter.cc:
// 95-150 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), for href and for
// xlink:href.
func TestSVGImageElement_DrawnIntoObjectBoundingBox(t *testing.T) {
	uri := render.SplitPNGDataURI(t, 2, 3, inlineLayerLime, inlineLayerLime)
	for _, attr := range []string{"href", "xlink:href"} {
		img := renderSVGImageContent(t, `<image `+attr+`="`+uri+`" x="10" y="20" width="40" height="60"/>`)
		wantPixel(t, img, 10, 20, inlineLayerLime, attr+": the box's first pixel")
		wantPixel(t, img, 49, 79, inlineLayerLime, attr+": the box's last pixel")
		wantPixel(t, img, 9, 50, canvasWhite, attr+": left of the box")
		wantPixel(t, img, 50, 50, canvasWhite, attr+": right of the box")
		wantPixel(t, img, 30, 19, canvasWhite, attr+": above the box")
		wantPixel(t, img, 30, 80, canvasWhite, attr+": below the box")
	}
}

// The image is drawn inside its transform (ScopedSVGTransformState,
// svg_image_painter.cc:73 @ a9f50e52), whose fill-box reference box is the
// object bounding box, as in css-transforms/transform-box/
// fill-box-mutation-002.
func TestSVGImageElement_TransformedByFillBox(t *testing.T) {
	uri := render.SplitPNGDataURI(t, 1, 1, inlineLayerLime, inlineLayerLime)
	img := renderSVGImageContent(t, `<rect width="60" height="60" fill="red"/>
<image href="`+uri+`" x="30" width="60" height="60" style="transform-box:fill-box;transform:translate(-50%,0)"/>`)
	wantPixel(t, img, 0, 0, inlineLayerLime, "translate(-50%) of the 60px box moves it to x=0")
	wantPixel(t, img, 59, 59, inlineLayerLime, "the image covers the red rect")
	wantPixel(t, img, 60, 30, canvasWhite, "and ends at x=60")
}

// preserveAspectRatio fits the image into the box (SVGPreserveAspectRatio::
// TransformRect, core/svg/svg_preserve_aspect_ratio.cc:201-301 @ a9f50e52):
// meet shrinks the destination and aligns it, slice crops the source, none
// stretches.
func TestSVGImageElement_PreserveAspectRatio(t *testing.T) {
	// A 40×20 image in a 40×40 box at (10,10).
	uri := render.SplitPNGDataURI(t, 40, 20, canvasRed, gutterTestBlue)
	page := func(par string) *image.RGBA {
		return renderSVGImageContent(t, `<image href="`+uri+`" x="10" y="10" width="40" height="40" `+par+`/>`)
	}
	img := page("")
	wantPixel(t, img, 15, 30, canvasRed, "xMidYMid meet: the left half, centred vertically")
	wantPixel(t, img, 45, 30, gutterTestBlue, "xMidYMid meet: the right half")
	wantPixel(t, img, 30, 15, canvasWhite, "xMidYMid meet: empty above the 40x20 image")
	wantPixel(t, img, 30, 45, canvasWhite, "xMidYMid meet: empty below it")

	img = page(`preserveAspectRatio="xMinYMax meet"`)
	wantPixel(t, img, 15, 45, canvasRed, "YMax meet: at the bottom of the box")
	wantPixel(t, img, 30, 25, canvasWhite, "YMax meet: empty above")

	// A tall image aligns in x: 20×40 in the same box.
	tall := renderSVGImageContent(t, `<image href="`+render.SplitPNGDataURI(t, 20, 40, canvasRed, gutterTestBlue)+
		`" x="10" y="10" width="40" height="40" preserveAspectRatio="xMaxYMid meet"/>`)
	wantPixel(t, tall, 35, 30, canvasRed, "xMax meet: the left half at the right of the box")
	wantPixel(t, tall, 45, 30, gutterTestBlue, "xMax meet: the right half")
	wantPixel(t, tall, 20, 30, canvasWhite, "xMax meet: empty on the left")

	img = page(`preserveAspectRatio="none"`)
	wantPixel(t, img, 15, 12, canvasRed, "none: stretched to the top")
	wantPixel(t, img, 45, 48, gutterTestBlue, "none: stretched to the bottom")

	// slice scales the image to 80×40 and shows its middle 40 columns: the
	// red/blue edge stays at the box's centre.
	img = page(`preserveAspectRatio="xMidYMid slice"`)
	wantPixel(t, img, 12, 12, canvasRed, "xMidYMid slice: red fills the left half")
	wantPixel(t, img, 48, 48, gutterTestBlue, "xMidYMid slice: blue fills the right half")
	wantPixel(t, img, 9, 30, canvasWhite, "slice does not paint outside the box")
	wantPixel(t, img, 50, 30, canvasWhite, "slice does not paint outside the box")

	img = page(`preserveAspectRatio="xMinYMid slice"`)
	wantPixel(t, img, 12, 30, canvasRed, "xMinYMid slice: the image's left 40 columns of 80")
	wantPixel(t, img, 48, 30, canvasRed, "xMinYMid slice: all red")
}

// An auto width or height comes from the image's natural size
// (LayoutSVGImage::CalculateObjectSize, core/layout/svg/layout_svg_image.cc:
// 95-138 @ a9f50e52): both auto is the natural size, one auto follows the
// natural ratio.
func TestSVGImageElement_AutoSizeFromNaturalSize(t *testing.T) {
	uri := render.SplitPNGDataURI(t, 40, 20, inlineLayerLime, inlineLayerLime)
	img := renderSVGImageContent(t, `<image href="`+uri+`" x="10" y="10"/>`)
	wantPixel(t, img, 49, 29, inlineLayerLime, "auto x auto: the natural 40x20")
	wantPixel(t, img, 50, 20, canvasWhite, "auto x auto: 40 wide")
	wantPixel(t, img, 30, 30, canvasWhite, "auto x auto: 20 high")

	img = renderSVGImageContent(t, `<image href="`+uri+`" x="10" y="10" width="80"/>`)
	wantPixel(t, img, 89, 49, inlineLayerLime, "auto height: 80 wide at ratio 2:1 is 40 high")
	wantPixel(t, img, 50, 50, canvasWhite, "auto height: 40 high")

	img = renderSVGImageContent(t, `<image href="`+uri+`" x="10" y="10" height="30"/>`)
	wantPixel(t, img, 69, 39, inlineLayerLime, "auto width: 30 high at ratio 2:1 is 60 wide")
	wantPixel(t, img, 70, 25, canvasWhite, "auto width: 60 wide")
}

// visibility: hidden paints no content (SVGImagePainter::Paint's paint
// behavior, svg_image_painter.cc:47-53 @ a9f50e52).
func TestSVGImageElement_HiddenPaintsNothing(t *testing.T) {
	uri := render.SplitPNGDataURI(t, 2, 1, canvasRed, gutterTestBlue)
	img := renderSVGImageContent(t, `<image href="`+uri+`" width="100" height="50" visibility="hidden"/>`)
	wantPixel(t, img, 25, 25, canvasWhite, "a hidden image paints nothing")
}

// image-rendering: pixelated samples without interpolation
// (ScopedImageRenderingSettings with the style's interpolation quality,
// svg_image_painter.cc:135-138 @ a9f50e52).
func TestSVGImageElement_ImageRenderingPixelated(t *testing.T) {
	uri := render.SplitPNGDataURI(t, 2, 1, canvasRed, gutterTestBlue)
	img := renderSVGImageContent(t, `<image href="`+uri+`" width="100" height="50" style="image-rendering:pixelated"/>`)
	wantPixel(t, img, 49, 25, canvasRed, "pixelated: the left source pixel up to the edge")
	wantPixel(t, img, 50, 25, gutterTestBlue, "pixelated: the right source pixel from the edge")
}

// The image is the filter's source and is clipped (SVGImagePainter::Paint
// paints the content inside the ScopedSVGPaintState, svg_image_painter.cc:
// 73-88 @ a9f50e52).
func TestSVGImageElement_FilteredAndClipped(t *testing.T) {
	uri := render.SplitPNGDataURI(t, 1, 1, inlineLayerLime, inlineLayerLime)
	img := renderSVGImageContent(t, `<defs>
<filter id="inv" x="0" y="0" width="1" height="1" color-interpolation-filters="sRGB"><feColorMatrix type="matrix" values="0 1 0 0 0  0 0 0 0 0  0 0 0 0 0  0 0 0 1 0"/></filter>
<clipPath id="c"><rect x="10" y="10" width="20" height="20"/></clipPath></defs>
<image href="`+uri+`" x="10" y="10" width="40" height="40" filter="url(#inv)"/>
<image href="`+uri+`" x="10" y="10" width="40" height="40" clip-path="url(#c)" transform="translate(0,50)"/>`)
	wantPixel(t, img, 30, 30, canvasRed, "the filter turns the lime image red")
	wantPixel(t, img, 55, 30, canvasWhite, "nothing outside the image")
	wantPixel(t, img, 20, 70, inlineLayerLime, "the clipped image, inside the clip")
	wantPixel(t, img, 40, 70, canvasWhite, "the clipped image, outside the clip")
}

// Resource content is laid out (LayoutSVGHiddenContainer::UpdateSVGLayout
// lays out its content, core/layout/svg/layout_svg_hidden_container.cc:
// 29-42 @ a9f50e52), so an <image> inside a <mask> or a <pattern> has its
// image: a mask of an opaque white image shows the masked shape, and a
// pattern of an image tiles it.
func TestSVGImageElement_InsideMaskAndPattern(t *testing.T) {
	white := render.SplitPNGDataURI(t, 1, 1, canvasWhite, canvasWhite)
	lime := render.SplitPNGDataURI(t, 10, 10, inlineLayerLime, inlineLayerLime)
	img := renderSVGImageContent(t, `<defs>
<mask id="m" maskUnits="userSpaceOnUse" x="0" y="0" width="120" height="120"><image href="`+white+`" x="10" y="10" width="20" height="20"/></mask>
<pattern id="p" patternUnits="userSpaceOnUse" width="10" height="10"><image href="`+lime+`"/></pattern></defs>
<rect width="50" height="50" fill="blue" mask="url(#m)"/>
<rect x="60" y="60" width="40" height="40" fill="url(#p)"/>`)
	wantPixel(t, img, 20, 20, gutterTestBlue, "the rect shows through the mask's image")
	wantPixel(t, img, 40, 40, canvasWhite, "and is masked out elsewhere")
	wantPixel(t, img, 65, 65, inlineLayerLime, "the pattern tiles its auto-sized image")
	wantPixel(t, img, 95, 95, inlineLayerLime, "over the whole rect")
}

// A computed width is never negative (the CSS width range), so a calc()
// below zero is 0, not auto: LayoutSVGImage::CalculateObjectSize's
// `style_size.x() < 0` (layout_svg_image.cc:103 @ a9f50e52) does not take
// it for auto, and the image paints nothing.
func TestSVGImageElement_NegativeCalcWidthIsZero(t *testing.T) {
	uri := render.SplitPNGDataURI(t, 40, 20, inlineLayerLime, inlineLayerLime)
	img := renderSVGImageContent(t, `<image href="`+uri+`" x="10" y="10" height="30" style="width:calc(10px - 20px)"/>`)
	wantPixel(t, img, 20, 20, canvasWhite, "a zero-width image paints nothing")
}
