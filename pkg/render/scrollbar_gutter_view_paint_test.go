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
// The page is 200x100 with a 17px gutter on each side: a lime box spans
// the whole content width and 20px beyond each end.
func TestScrollbarGutter_ViewportGutterShowsCanvasAndClipsContent(t *testing.T) {
	img := render.RenderPage(t, `<!doctype html><html style="margin:0;background:blue;scrollbar-gutter:stable both-edges"><body style="margin:0">`+
		`<div style="position:absolute;left:-20px;right:-20px;top:10px;height:20px;background:lime"></div>`+
		`<div style="position:fixed;left:-20px;right:-20px;top:50px;height:20px;background:lime"></div>`+
		`</body></html>`, 200, 100)
	blue, lime := color.RGBA{0, 0, 255, 255}, color.RGBA{0, 255, 0, 255}
	for _, y := range []int{20, 60} {
		assertPixel(t, img, 8, y, blue, "the left gutter shows the canvas, not the content")
		assertPixel(t, img, 16, y, blue, "the left gutter is 17px wide")
		assertPixel(t, img, 17, y, lime, "the content starts at the gutter's inner edge")
		assertPixel(t, img, 100, y, lime, "the content")
		assertPixel(t, img, 182, y, lime, "the content ends at the right gutter's inner edge")
		assertPixel(t, img, 183, y, blue, "the right gutter shows the canvas")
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
	assertPixel(t, img, 17, 20, lime, "the image starts at the root's border box, the gutter's inner edge")
	assertPixel(t, img, 66, 20, lime, "the image is 50px wide")
	assertPixel(t, img, 67, 20, blue, "the color shows beside the image")
	assertPixel(t, img, 190, 20, blue, "the right gutter shows the background color")
}
