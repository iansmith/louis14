package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// TestViewportDefiningElementScrolledPaint scrolls a view whose
// viewport-defining element has `overflow: hidden` and a box much shorter
// than its contents. The view scrolls and clips, not the element
// (LayoutBlock::RespectsCSSOverflow, core/layout/layout_block.cc:166-170 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :115-119 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so contents outside the
// element's box show; the canvas background moves with them, and what is
// fixed to the view stays.
func TestViewportDefiningElementScrolledPaint(t *testing.T) {
	yellow := color.RGBA{255, 255, 0, 255}
	red := color.RGBA{255, 0, 0, 255}
	blue := color.RGBA{0, 0, 255, 255}
	lime := color.RGBA{0, 255, 0, 255}
	const background = "background: yellow linear-gradient(red, red) 0 470px / 100% 20px no-repeat; "
	const contents = `<div style="height: 550px"></div>` +
		`<div style="height: 50px; width: 100px; background: blue"></div>` +
		`<div style="height: 1000px; width: 100px; background: linear-gradient(lime, lime) 0 170px / 100% 10px no-repeat fixed"></div>` +
		`<div style="position: fixed; right: 0; top: 0; width: 20px; height: 20px; background: blue"></div>`
	for _, tc := range []struct{ name, root, body string }{
		{"hidden root", "overflow: hidden; height: 100px; " + background, "margin: 0"},
		{"hidden body", background, "overflow: hidden; height: 100px; margin: 0"},
		{"hidden body with the canvas background", "", "overflow: hidden; height: 100px; margin: 0; " + background},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := render.ParsePage(t, `<!DOCTYPE html><html style="`+tc.root+`"><body style="`+tc.body+`">`+contents+`</body></html>`)
			doc.Root.ScrollOffset = html.ScrollOffset{Y: 450}
			img, _ := render.RenderDocument(t, doc, 200, 200)
			for _, p := range []struct {
				what string
				x, y int
				want color.RGBA
			}{
				{"canvas background color", 50, 5, yellow},
				{"canvas background image", 50, 30, red},
				{"contents", 50, 125, blue},
				{"above the fixed background image", 50, 160, yellow},
				{"fixed background image", 50, 175, lime},
				{"fixed box", 190, 10, blue},
			} {
				wantPixel(t, img, p.x, p.y, p.want, p.what)
			}
		})
	}
}
