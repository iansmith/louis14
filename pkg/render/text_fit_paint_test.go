package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// A text that text-fit makes twice as large is painted as the same text in a
// font of twice the size, on each of the ways a text is painted.
func TestTextFitPaintsAsFontOfScaledSize(t *testing.T) {
	const text = "ApA\nApAp"
	for _, c := range []struct{ name, style, size, scaled, unscaled string }{
		// size is the width that the longer line has at the double size.
		{"horizontal", "", "80px", "", ""},
		{"small caps", "font-variant:small-caps", "80px", "", ""},
		// Chrome scales the canvas a shadow is drawn on with the text.
		{"shadow", "", "80px", "text-shadow:2px 1px red", "text-shadow:4px 2px red"},
		// A length does not scale with the text, and a percentage does.
		{"letter-spacing of a length", "letter-spacing:10px", "120px", "", ""},
		{"letter-spacing of a percentage", "letter-spacing:50%", "120px", "", ""},
		{"vertical-rl", "writing-mode:vertical-rl", "80px", "", ""},
		{"vertical-lr, upright", "writing-mode:vertical-lr;text-orientation:upright", "80px", "", ""},
		{"sideways-lr", "writing-mode:sideways-lr", "80px", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			page := func(style string) string {
				return `<body style="margin:0"><div style="position:absolute;left:20px;top:20px;white-space:pre;` +
					c.style + ";" + style + `">` + text + `</div></body>`
			}
			got := render.RenderPage(t, page("font:10px/1 Ahem;text-fit:grow consistent;inline-size:"+c.size+";"+c.scaled), 200, 200)
			want := render.RenderPage(t, page("font:20px/1 Ahem;inline-size:"+c.size+";"+c.unscaled), 200, 200)
			wantImagesWithin(t, got, want, 0, "the text at font-size 20px")
			if countPixels(got, func(c color.RGBA) bool { return c == color.RGBA{0, 0, 0, 255} }) == 0 {
				t.Error("no text is painted")
			}
		})
	}
}

// The baseline is the top of the text and the scaled whole-pixel ascent of the
// font, 2 * 5px here, rounded to a pixel; Ahem's own ascent is 4.8px. Chrome
// paints the text from y = 1.
func TestTextFitBaselineAtFractionalPosition(t *testing.T) {
	img := render.RenderPage(t, `<body style="margin:0"><div style="position:absolute;left:0;top:0.65625px;
		font:6px/1 Ahem;width:12px;text-fit:grow consistent">A</div></body>`, 40, 40)
	assertPixel(t, img, 6, 0, color.RGBA{255, 255, 255, 255}, "above the text")
	assertPixel(t, img, 6, 1, color.RGBA{0, 0, 0, 255}, "the first row of the text")
	assertPixel(t, img, 6, 12, color.RGBA{0, 0, 0, 255}, "the last row of the text")
	assertPixel(t, img, 6, 13, color.RGBA{255, 255, 255, 255}, "below the text")
}
