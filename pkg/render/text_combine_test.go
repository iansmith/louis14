package render_test

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// textCombineRubyPage is the page of the css-ruby ruby-text-combine-upright
// tests with the ruby shown from the start: a vertical line of 52px Ahem.
func textCombineRubyPage(ruby string) string {
	return `<!DOCTYPE html><style>
body { margin: 8px }
.test { font: 52px Ahem; writing-mode: vertical-rl }
</style><div class="test">` + ruby + `</div>`
}

// inkBounds is the smallest rectangle holding every non-white pixel of img.
func inkBounds(img *image.RGBA) image.Rectangle {
	return pixelBounds(img, func(c color.RGBA) bool { return c.R != 255 || c.G != 255 || c.B != 255 })
}

// TestTextCombineUprightInRuby: text-combine-upright: all text in a ruby
// base or annotation is set as one upright character, so it paints exactly
// as a horizontal inline-block holding the same text does. These are the
// four css-ruby ruby-text-combine-upright tests and their two references.
func TestTextCombineUprightInRuby(t *testing.T) {
	const baseRef = `<ruby><rb><span style="writing-mode: horizontal-tb">X</span></rb><rt>XXXXXXXX</rt></ruby>`
	const annotationRef = `<ruby><rb>XXXX</rb><rt><span style="writing-mode: horizontal-tb">X</span></rt></ruby>`
	for _, tc := range []struct{ name, ruby, ref string }{
		{"base", `<ruby><rb style="text-combine-upright: all">X</rb><rt>XXXXXXXX</rt></ruby>`, baseRef},
		{"span in base", `<ruby><rb><span style="text-combine-upright: all">X</span></rb><rt>XXXXXXXX</rt></ruby>`, baseRef},
		{"annotation", `<ruby><rb>XXXX</rb><rt style="text-combine-upright: all">X</rt></ruby>`, annotationRef},
		{"span in annotation", `<ruby><rb>XXXX</rb><rt><span style="text-combine-upright: all">X</span></rt></ruby>`, annotationRef},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := render.RenderPage(t, textCombineRubyPage(tc.ruby), 400, 300)
			want := render.RenderPage(t, textCombineRubyPage(tc.ref), 400, 300)
			if inkBounds(want).Empty() {
				t.Fatal("the reference paints nothing")
			}
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("combined text paints in %v, its horizontal-box reference in %v; the two must be identical",
					inkBounds(got), inkBounds(want))
			}
		})
	}
}

// TestTextCombineUprightSetsTextHorizontally: the characters of combined
// text sit side by side in the space of one character of the vertical line,
// not one below the other as upright text is. In 20px serif the two digits
// are each about half an em wide, so together they fit the box without being
// compressed.
func TestTextCombineUprightSetsTextHorizontally(t *testing.T) {
	const fontSize = 20
	page := func(spanStyle string) string {
		return `<!DOCTYPE html><style>
body { margin: 8px }
div { font: 20px serif; writing-mode: vertical-rl; text-orientation: upright }
</style><div><span style="` + spanStyle + `">12</span></div>`
	}
	upright := inkBounds(render.RenderPage(t, page(""), 200, 200))
	if upright.Dy() <= fontSize {
		t.Fatalf("two upright digits paint %dpx high: the test expects them one below the other", upright.Dy())
	}
	combined := inkBounds(render.RenderPage(t, page("text-combine-upright: all"), 200, 200))
	if combined.Empty() || combined.Dy() > fontSize || combined.Dx() <= upright.Dx() {
		t.Errorf("combined digits paint in %v; want them side by side within one em of the line (upright digits: %v)",
			combined, upright)
	}
}

// TestTextCombineUprightBoxStaysOnTheBaseline: the box of combined text is
// not moved by the vertical-align: middle of its own style, so it sits on
// the line as the horizontal inline-block of the same size does
// (InlineLayoutStateStack::ApplyBaselineShift, core/layout/inline/
// inline_box_state.cc:1219-1225 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTextCombineUprightBoxStaysOnTheBaseline(t *testing.T) {
	got := render.RenderPage(t, textCombineRubyPage(`X<span style="text-combine-upright: all">X</span>p`), 400, 300)
	want := render.RenderPage(t, textCombineRubyPage(`X<span style="writing-mode: horizontal-tb">X</span>p`), 400, 300)
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Errorf("combined text paints in %v, its horizontal-box reference in %v; the two must be identical",
			inkBounds(got), inkBounds(want))
	}
}

// TestTextCombineUprightStaysOnOneLine: combined text is one line however
// wide it is: a space is not a break opportunity in it, a preserved newline
// and a <br> are set as spaces. Mirrors LineBreaker's disallow_auto_wrap_
// (core/layout/inline/line_breaker.cc:527-528) and InlineItemsBuilder
// (inline_items_builder.cc:389-391, :679-685, :834-836, :1102-1106 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Three 52px Ahem characters do
// not fit the 52px box; were they broken, the second line would paint below
// the box.
func TestTextCombineUprightStaysOnOneLine(t *testing.T) {
	page := func(combined string) string {
		return textCombineRubyPage(`<span style="text-combine-upright: all">` + combined + `</span>`)
	}
	want := render.RenderPage(t, page("X X"), 400, 300)
	if ink := inkBounds(want); ink.Dy() != 52 {
		t.Fatalf("combined \"X X\" paints %dpx high in %v, want the one 52px line", ink.Dy(), ink)
	}
	for _, tc := range []struct{ name, combined string }{
		{"preserved newline", "<span style=\"white-space: pre\">X\nX</span>"},
		{"br", "X<br>X"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := render.RenderPage(t, page(tc.combined), 400, 300)
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("paints in %v; want it to paint as \"X X\" does, in %v", inkBounds(got), inkBounds(want))
			}
		})
	}
}

// TestTextCombineUprightBoxStaysOnTheRubyBaseline: in a ruby base too, the
// box of combined text sits on the baseline, beside a larger character, as
// the horizontal inline-block does. With text-orientation: sideways the
// line's baseline is alphabetic, off the line's middle.
func TestTextCombineUprightBoxStaysOnTheRubyBaseline(t *testing.T) {
	for _, orientation := range []string{"mixed", "sideways"} {
		t.Run(orientation, func(t *testing.T) {
			ruby := func(spanStyle string) string {
				return textCombineRubyPage(`<div style="text-orientation: ` + orientation +
					`"><ruby><rb><span style="font-size: 2em">X</span><span style="` + spanStyle +
					`">X</span></rb><rt>X</rt></ruby></div>`)
			}
			got := render.RenderPage(t, ruby("text-combine-upright: all"), 400, 300)
			want := render.RenderPage(t, ruby("writing-mode: horizontal-tb"), 400, 300)
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("combined text paints in %v, its horizontal-box reference in %v; the two must be identical",
					inkBounds(got), inkBounds(want))
			}
		})
	}
}
