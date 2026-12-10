package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// TestScrollbar_FramesetPaintsNone pins WPT css-overflow/
// overflow-no-frameset-propagation: `<frameset style="overflow:scroll">`
// is a blank page. A frameset has no scrollbars (PaintLayerScrollableArea::
// ComputeScrollbarExistence, core/paint/paint_layer_scrollable_area.cc:
// 1738-1747 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and its overflow
// does not reach the viewport. The scrollbars would be red.
func TestScrollbar_FramesetPaintsNone(t *testing.T) {
	img := render.RenderPage(t, `<!doctype html><frameset style="overflow:scroll;scrollbar-color:red red"></frameset>`, 200, 100)
	white := color.RGBA{255, 255, 255, 255}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r, g, bl, _ := img.At(x, y).RGBA(); r>>8 != 255 || g>>8 != 255 || bl>>8 != 255 {
				assertPixel(t, img, x, y, white, "the page is blank")
				return
			}
		}
	}
}
