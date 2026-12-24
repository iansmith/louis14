package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// TestScrollbarGutter_ViewportGutterShowsCanvasAndClipsContent pins what
// the viewport's scrollbar-gutter looks like: the canvas background fills
// it, and the document's content is clipped out of it. The LayoutView's
// overflow clip excludes its scrollbars and gutters (LayoutView::
// OverflowClipRectInternal → ExcludeScrollbars, core/layout/layout_view.cc:
// 613-639 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), unlike a box's
// (LayoutBox::OverflowClipRect keeps the gutters, layout_box.cc:2410-2416).
// Chrome 157 on css-overflow/scrollbar-gutter-root-both-edges: both 15px
// gutters are the root's blue, and the box at left: -20px starts at the
// left gutter's inner edge.
//
// The page is 200x100 with a 15px gutter on each side
// (NativeThemeBase::GetVerticalScrollbarButtonSize,
// ui/native_theme/native_theme_base.cc:269-271 @
// feb46ee808abee961e9321277b70b55697d3f8ad): a lime box spans the whole
// content width and 20px beyond each end.
func TestScrollbarGutter_ViewportGutterShowsCanvasAndClipsContent(t *testing.T) {
	img := render.RenderPage(t, `<!doctype html><html style="margin:0;background:blue;scrollbar-gutter:stable both-edges"><body style="margin:0">`+
		`<div style="position:absolute;left:-20px;right:-20px;top:10px;height:20px;background:lime"></div>`+
		`<div style="position:fixed;left:-20px;right:-20px;top:50px;height:20px;background:lime"></div>`+
		`</body></html>`, 200, 100)
	blue, lime := color.RGBA{0, 0, 255, 255}, color.RGBA{0, 255, 0, 255}
	for _, y := range []int{20, 60} {
		assertPixel(t, img, 8, y, blue, "the left gutter shows the canvas, not the content")
		assertPixel(t, img, 14, y, blue, "the left gutter is 15px wide")
		assertPixel(t, img, 15, y, lime, "the content starts at the gutter's inner edge")
		assertPixel(t, img, 100, y, lime, "the content")
		assertPixel(t, img, 184, y, lime, "the content ends at the right gutter's inner edge")
		assertPixel(t, img, 185, y, blue, "the right gutter shows the canvas")
		assertPixel(t, img, 195, y, blue, "the right gutter shows the canvas, not the content")
	}
	assertPixel(t, img, 8, 90, blue, "the canvas fills the gutter down the page")
}

// TestScrollbarGutter_ViewportGutterHasNoBackgroundImage pins that the
// canvas's background image stops at the gutter while its color fills it:
// the view paints its background in its overflow clip rect
// (ViewPainter::BackgroundRect, core/paint/view_painter.cc:454-459 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the gutter shows the
// document's background color. Chrome 157, `linear-gradient(lime, lime)
// blue` on a root with `scrollbar-gutter: stable both-edges`: lime from 15
// to 785, blue in both gutters; a 100px no-repeat image starts at 15.
func TestScrollbarGutter_ViewportGutterHasNoBackgroundImage(t *testing.T) {
	img := render.RenderPage(t, `<!doctype html><html style="margin:0;scrollbar-gutter:stable both-edges;`+
		`background:linear-gradient(lime,lime) no-repeat 0 0 / 50px 50px blue"><body style="margin:0"></body></html>`, 200, 100)
	blue, lime := color.RGBA{0, 0, 255, 255}, color.RGBA{0, 255, 0, 255}
	assertPixel(t, img, 8, 20, blue, "the left gutter shows the background color, not the image")
	assertPixel(t, img, 15, 20, lime, "the image starts at the root's border box, the gutter's inner edge")
	assertPixel(t, img, 64, 20, lime, "the image is 50px wide")
	assertPixel(t, img, 65, 20, blue, "the color shows beside the image")
	assertPixel(t, img, 190, 20, blue, "the right gutter shows the background color")
}

// TestViewportScrollbars_FixedBackgroundOfABox pins where a box's
// `background-attachment: fixed` image is positioned when the viewport
// reserves gutters (PR #602 review, finding 4): against the view's
// overflow clip rect, as the view's own fixed backgrounds are
// (BoxBackgroundPaintContext::FixedAttachmentPositioningArea,
// core/paint/box_background_paint_context.cc:366-389 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 157, 15px gutters: a
// 30px image at `0 0` shows from 15 to 44.
func TestViewportScrollbars_FixedBackgroundOfABox(t *testing.T) {
	img := render.RenderPage(t, `<!doctype html><html style="margin:0;scrollbar-gutter:stable both-edges"><body style="margin:0">`+
		`<div style="height:100px;background:linear-gradient(lime,lime) no-repeat fixed 0 0 / 30px 30px red"></div></body></html>`, 200, 100)
	red, lime := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}
	assertPixel(t, img, 15, 10, lime, "the fixed image starts at the gutter's inner edge")
	assertPixel(t, img, 44, 10, lime, "the fixed image is 30px wide")
	assertPixel(t, img, 45, 10, red, "the box's color shows beside the image")
}

// TestViewportScrollbars_StripsDoNotOverlap pins that the corner between
// the viewport's vertical and horizontal scrollbar strips is filled once
// (PR #602 review, finding 6): a translucent canvas color is as dark in
// the corner as in either strip. The scrollbars over the strips are
// transparent (scrollbar-color), so the strips themselves show.
func TestViewportScrollbars_StripsDoNotOverlap(t *testing.T) {
	img := render.RenderPage(t, `<!doctype html><html style="margin:0;overflow:scroll;scrollbar-color:transparent transparent;background:rgba(0,0,255,0.5)"><body style="margin:0"></body></html>`, 200, 100)
	right, bottom, corner := img.RGBAAt(190, 40), img.RGBAAt(100, 90), img.RGBAAt(190, 90)
	if right != bottom || corner != right {
		t.Errorf("right strip %v, bottom strip %v, corner %v; want all three the same", right, bottom, corner)
	}
}

// TestViewportScrollbars_SVGImageHasNone pins that an SVG image's view has
// no scrollbars whatever the root <svg>'s overflow (PR #602 review,
// finding 3): LayoutView::CalculateScrollbarModes leaves the mode auto for
// a root embedded through an SVG image and never reads its overflow
// (core/layout/layout_view.cc:741-746 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the image is not clipped
// by a reserved scrollbar.
func TestViewportScrollbars_SVGImageHasNone(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100" style="overflow:scroll"><rect width="100" height="100" fill="lime"/></svg>`
	img := render.RenderPage(t, `<!doctype html><body style="margin:0"><img src="i.svg" style="display:block">`, 200, 120,
		render.WithImageFetcher(func(string) ([]byte, error) { return []byte(svg), nil }))
	lime := color.RGBA{0, 255, 0, 255}
	assertPixel(t, img, 50, 50, lime, "the image")
	assertPixel(t, img, 95, 50, lime, "the image's right edge is not a scrollbar strip")
	assertPixel(t, img, 50, 95, lime, "the image's bottom edge is not a scrollbar strip")
}
