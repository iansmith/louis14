package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

var (
	gutterTestBlue   = color.RGBA{0, 0, 255, 255}
	gutterTestYellow = color.RGBA{255, 255, 0, 255}
	gutterTestGreen  = color.RGBA{0, 128, 0, 255}
)

// TestScrollbarGutter_PaintsOnlyExistingScrollbars pins that a reserved
// scrollbar-gutter is empty unless its scrollbar exists: the scrollbar is
// painted on its own side only (PaintLayerScrollableArea::
// RectForVerticalScrollbar returns an empty rect without
// HasVerticalScrollbar, core/paint/paint_layer_scrollable_area.cc:1511-1527
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the box's background
// shows through an empty gutter. Each box is 50x50 with a 15px gutter
// (NativeThemeBase::GetVerticalScrollbarButtonSize,
// ui/native_theme/native_theme_base.cc:269-271 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the right one spans x in
// [35,50), a both-edges left one [0,15). The scrollbar is all blue, the
// box yellow.
func TestScrollbarGutter_PaintsOnlyExistingScrollbars(t *testing.T) {
	const tall = `<div style="height: 200px"></div>`
	tests := []struct {
		name, style, content string
		left, right          color.RGBA
	}{
		{"hidden has a gutter and no scrollbar", "overflow-y: hidden; scrollbar-gutter: stable", tall, gutterTestYellow, gutterTestYellow},
		{"auto without overflow has no scrollbar", "overflow-y: auto; scrollbar-gutter: stable", "", gutterTestYellow, gutterTestYellow},
		{"auto with overflow has its scrollbar", "overflow-y: auto; scrollbar-gutter: stable", tall, gutterTestYellow, gutterTestBlue},
		{"both edges: the scrollbar is on its own side only", "overflow-y: scroll; scrollbar-gutter: stable both-edges", tall, gutterTestYellow, gutterTestBlue},
		{"both edges in RTL: the scrollbar is on the left", "overflow-y: auto; direction: rtl; scrollbar-gutter: stable both-edges", tall, gutterTestBlue, gutterTestYellow},
		{"both edges, hidden: neither gutter has a scrollbar", "overflow-y: hidden; scrollbar-gutter: stable both-edges", tall, gutterTestYellow, gutterTestYellow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><html><head><style>body{margin:0}`+
				`#s{width:50px;height:50px;scrollbar-color:blue blue;background:yellow;`+tt.style+`}`+
				`</style></head><body><div id="s">`+tt.content+`</div></body></html>`, 200, 200)
			assertPixel(t, img, 5, 25, tt.left, "left edge")
			assertPixel(t, img, 44, 25, tt.right, "right edge")
		})
	}
}

// TestScrollbarGutter_DoesNotClipContents pins that an empty gutter does
// not clip the contents: the overflow clip rect excludes only the
// scrollbars that exist (ExcludeScrollbars with kExcludeScrollbarGutter in
// LayoutBox::OverflowClipRect, core/layout/layout_box.cc:2410-2416 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The 50px box has 15px gutters
// on both edges; its 50px-wide green child starts after the left gutter
// and shows through the right one.
func TestScrollbarGutter_DoesNotClipContents(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><html><head><style>body{margin:0}`+
		`#s{width:50px;height:50px;overflow:hidden;scrollbar-gutter:stable both-edges;background:yellow}`+
		`#c{width:50px;height:50px;background:green}`+
		`</style></head><body><div id="s"><div id="c"></div></div></body></html>`, 200, 200)
	assertPixel(t, img, 5, 25, gutterTestYellow, "the left gutter shows the box's background")
	assertPixel(t, img, 25, 25, gutterTestGreen, "the child starts after the left gutter")
	assertPixel(t, img, 44, 25, gutterTestGreen, "the child shows through the right gutter")
}
