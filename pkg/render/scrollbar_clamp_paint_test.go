package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// TestScrollbar_BoxSmallerThanItsScrollbarsPaintsNone pins what
// css-overflow/overflow-body-propagation-016 shows: a scroll container
// whose content box is 0x0 inside its borders stays the size of its
// borders and has no room for a scrollbar, so nothing of its (red)
// scrollbars is painted in or around it. Blink sizes the box from border
// and padding alone and clamps the scrollbar into the empty content box
// (CalculateInitialFragmentGeometry, core/layout/length_utils.cc:1695-1745
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The box is 40x40, all
// green border.
func TestScrollbar_BoxSmallerThanItsScrollbarsPaintsNone(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><html><head><style>body{margin:0}`+
		`#s{width:0;height:0;overflow:scroll;scrollbar-color:red red;border:solid green;border-width:0 40px 40px 0}`+
		`#c{width:40px;height:40px;background:red}`+
		`</style></head><body><div id="s"><div id="c"></div></div></body></html>`, 100, 100)
	green, white := color.RGBA{0, 128, 0, 255}, color.RGBA{255, 255, 255, 255}
	assertPixel(t, img, 8, 8, green, "no scrollbar at the box's start; its overflowing child is clipped")
	assertPixel(t, img, 20, 20, green, "the borders fill the box")
	assertPixel(t, img, 38, 38, green, "no scrollbar corner inside the box")
	assertPixel(t, img, 48, 20, white, "the box does not grow to the right by a scrollbar")
	assertPixel(t, img, 20, 48, white, "the box does not grow down by a scrollbar")
	assertPixel(t, img, 48, 48, white, "no scrollbar corner beyond the box")
}
