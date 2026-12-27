package render_test

import (
	"image"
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
		{"small caps", "font-variant:small-caps", "68px", "", ""},
		{"strings", "font-variant-alternates:historical-forms", "80px", "", ""},
		{"small caps, strings", "font-variant-caps:small-caps;font-variant-alternates:historical-forms", "68px", "", ""},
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
					style + ";" + c.style + `">` + text + `</div></body>`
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

// Text at a scale of zero or less is not painted.
func TestTextFitPaintsNothingWithoutSpace(t *testing.T) {
	black := func(c color.RGBA) bool { return c.R < 128 }
	for _, c := range []struct{ name, style, box string }{
		{"no space", "", "80px"},
		{"less than no space", "", "100px"},
		{"letter-spacing", "letter-spacing:1px", "76px"},
		{"letter-spacing, less than no space", "letter-spacing:1px", "100px"},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := render.RenderPage(t, `<body style="margin:0"><div style="position:absolute;left:20px;top:40px;width:80px;white-space:pre;
				font:10px/1 Ahem;text-fit:shrink per-line-all;`+c.style+`"><i style="display:inline-block;width:`+c.box+`;height:10px"></i>ABCD</div></body>`, 200, 100)
			if n := countPixels(img, black); n != 0 {
				t.Errorf("%d pixels are painted, want none", n)
			}
		})
	}
}

// A text that text-overflow truncates is painted without the scale, so that it
// ends where its ellipsis starts.
func TestTextFitPaintsTruncatedText(t *testing.T) {
	img := render.RenderPage(t, `<body style="margin:0"><div style="width:50px;white-space:pre;overflow:hidden;text-overflow:ellipsis;
		font:10px/1 Ahem;text-fit:shrink per-line-all 80%">ABCDEFGHIJ</div></body>`, 100, 40)
	for x := range 50 {
		assertPixel(t, img, x, 4, color.RGBA{0, 0, 0, 255}, "the text and the ellipsis")
	}
}

// Under a fixed spacing the hyphen keeps its size, on the baseline of the scaled
// text. Every hyphen is where Chrome 159 paints it.
func TestTextFitPaintsHyphenUnscaled(t *testing.T) {
	for _, c := range []struct {
		name, style string
		// x is the last column of the hyphen, past the other texts, and top
		// and bottom are its rows.
		x, top, bottom int
	}{
		{"grow", "text-fit:grow consistent;width:122px;letter-spacing:1px", 111, 24, 34},
		{"shrink", "text-fit:shrink consistent;width:59px;letter-spacing:2px", 48, 16, 26},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := render.RenderPage(t, `<body style="margin:0"><div style="position:absolute;left:0;top:20px;font:10px/1 Ahem;
				hyphenate-character:'X';`+c.style+`">ABCDEFG&shy;HIJKLMN</div></body>`, 200, 100)
			for y := range 100 {
				want := color.RGBA{255, 255, 255, 255}
				if y >= c.top && y < c.bottom {
					want = color.RGBA{0, 0, 0, 255}
				}
				assertPixel(t, img, c.x, y, want, "the last column of the hyphen")
			}
		})
	}
}

// Under the line-height quirk a <wbr> or a tag gives the box it is in the
// metrics of its font without the scale of the text after it, and the text is
// placed by those (blink::InlineBoxState::text_top, LogicalLineBuilder::
// HandleItemResults, core/layout/inline/logical_line_builder.cc:232-270 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The rectangles are of what
// Chrome 159 paints.
func TestTextFitPaintsTextAfterControl(t *testing.T) {
	const (
		grow   = "width:100px;text-fit:grow"
		shrink = "width:60px;font-size:40px;text-fit:shrink"
	)
	for _, c := range []struct {
		name, style, inner string
		quirks, noQuirks   image.Rectangle
	}{
		{"grow, <wbr>", grow, `<wbr>x`,
			image.Rect(20, 160, 120, 260), image.Rect(20, 120, 120, 220)},
		{"grow, <wbr> in a small box", grow, `<span style="font-size:10px;line-height:10px"><wbr>x</span>`,
			image.Rect(20, 150, 120, 250), image.Rect(20, 150, 120, 250)},
		{"grow, <wbr>, line-height of a number", grow, `<span style="line-height:3"><wbr>x</span>`,
			image.Rect(20, 170, 120, 270), image.Rect(20, 250, 120, 350)},
		{"grow, <wbr> after a <br>", grow, `<span style="font-size:10px;line-height:10px">x<br><wbr>y</span>`,
			image.Rect(20, 105, 120, 260), image.Rect(20, 150, 120, 305)},
		{"grow, <br>", grow, `<span style="font-size:10px;line-height:10px"><br>x</span>`,
			image.Rect(20, 115, 120, 215), image.Rect(20, 232, 120, 332)},
		{"grow, vertical-rl", "width:200px;height:100px;writing-mode:vertical-rl;text-fit:grow", `<span style="font-size:10px;line-height:10px"><wbr>x</span>`,
			image.Rect(120, 150, 220, 250), image.Rect(150, 150, 250, 250)},
		{"grow, sideways-lr", "height:100px;writing-mode:sideways-lr;text-fit:grow", `<span style="font-size:10px;line-height:10px"><wbr>x</span>`,
			image.Rect(20, 150, 120, 250), image.Rect(20, 150, 120, 250)},
		{"shrink, <wbr>", shrink, `<wbr>x<br>xxx`,
			image.Rect(20, 150, 80, 220), image.Rect(20, 160, 80, 220)},
		{"shrink, <wbr> after a <br>", shrink, `<span style="line-height:10px">xxx<br><wbr>x</span>`,
			image.Rect(20, 145, 80, 165), image.Rect(20, 160, 80, 220)},
		{"shrink, <br>", shrink, `<span style="line-height:10px"><br>xxx</span>`,
			image.Rect(20, 155, 80, 175), image.Rect(20, 200, 80, 220)},
	} {
		t.Run(c.name, func(t *testing.T) {
			page := `<body style="margin:0"><div style="position:absolute;left:20px;top:150px;font:20px/40px Ahem;` + c.style + `">` + c.inner + `</div></body>`
			for _, mode := range []struct {
				name, doctype string
				want          image.Rectangle
			}{{"quirks", "", c.quirks}, {"no-quirks", "<!DOCTYPE html>", c.noQuirks}} {
				if got := pixelBounds(render.RenderPage(t, mode.doctype+page, 300, 400), isBlack); got != mode.want {
					t.Errorf("%s: painted at %v, want %v", mode.name, got, mode.want)
				}
			}
		})
	}
}
