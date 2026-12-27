package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// LOU-1555: the line an <hr> draws. Every expected pixel was read from a
// Chrome 159 screenshot of the same markup.

// Each case's hr is 40px wide at (10, 5) of a 100x20 page, so x=30 crosses
// its block borders.
func TestHRElement_Paint(t *testing.T) {
	gray := func(v uint8) color.RGBA { return color.RGBA{v, v, v, 255} }
	dark, light := gray(154), gray(238)
	type pixel struct {
		x, y int
		want color.RGBA
	}
	for _, tc := range []struct {
		name, hr string
		pixels   []pixel
	}{
		{"plain", `<hr>`, []pixel{{30, 4, canvasWhite}, {30, 5, dark}, {30, 6, light}, {30, 7, canvasWhite}, {10, 5, dark}, {51, 6, light}}},
		// currentcolor on an inset border paints the same greys.
		{"author color", `<hr style="color:blue">`, []pixel{{30, 5, dark}, {30, 6, light}}},
		{"size", `<hr size=6>`, []pixel{{30, 5, dark}, {10, 8, dark}, {30, 8, canvasWhite}, {51, 8, light}, {30, 10, light}, {30, 11, canvasWhite}}},
		{"noshade", `<hr noshade size=6>`, []pixel{{30, 5, gray(128)}, {30, 8, gray(128)}, {30, 10, gray(128)}, {30, 11, canvasWhite}}},
		{"color", `<hr color=red size=6>`, []pixel{{30, 5, canvasRed}, {30, 8, canvasRed}, {30, 10, canvasRed}, {30, 11, canvasWhite}}},
		{"size 1", `<hr size=1>`, []pixel{{30, 5, dark}, {30, 6, canvasWhite}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0;background:white}hr{margin:0;position:absolute;top:5px;left:10px;width:40px}</style><body>`+tc.hr, 100, 20)
			for _, p := range tc.pixels {
				wantPixel(t, img, p.x, p.y, p.want, tc.name)
			}
		})
	}
}
