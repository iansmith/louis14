package layout

import "testing"

// wideAnnotationRuby is a ruby column 336 wide: #a, its 16px base, under an
// annotation that holds a 336px block.
const wideAnnotationRuby = `<ruby><span id="a">X</span><rt style="font-size:0"><div style="width:336px"></div></rt></ruby>`

// TestRubyColumn_NoBreakAfterOpeningPunctuation: a ruby column that does not
// fit does not start a new line when the character before it is opening
// punctuation (UAX#14 LB14). It stays on the bracket's line and overflows.
//
// Blink, third_party/blink/renderer/core/layout/inline/line_breaker.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b: HandleRuby adds a monolithic
// column to the line whether it fits or not (:3377-3405). HandleOverflow
// then walks back to the last result that can break after (:4090-4102),
// which the text before the column is not when it ends with an opening
// bracket: can_break_after comes from the break iterator over the whole
// text, base text included (ComputeCanBreakAfter, :270-274).
//
// The expectations are derived from that code. Chrome 159 passes
// css-ruby/ruby-line-breaking-002.html, which has this shape.
//
// Each case is in a `font: 16px/1 Ahem` block. The ruby column is 336 wide
// (its annotation holds a 336px block) in an 80px block, and #a, its
// 16px base, is centered in it. Its text has the insets with it
// (applyLeftAndRightExpansion), so its box starts where the column does.
func TestRubyColumn_NoBreakAfterOpeningPunctuation(t *testing.T) {
	const ruby = wideAnnotationRuby
	for _, tc := range []struct {
		name, body string
		wantX      float64 // of #a
	}{
		// "XX" / "(" and the column: the line breaks at the space, and the
		// column starts after the bracket.
		{"bracket before the ruby", `<div style="width:80px">XX (` + ruby + `)</div>`, 16},
		// No opportunity between a letter and the bracket either (LB30).
		{"bracket glued to a word", `<div style="width:80px">XX(` + ruby + `)</div>`, 48},
		// Nothing on the line can break: all of it overflows on one line.
		{"bracket glued to the line's text", `<div style="width:80px">(` + ruby + `</div>`, 16},
		// After a column with ruby-text, the text before the next column
		// is the first one's base, not its annotation: after a hyphen the
		// column starts a line (CanBreakAfterRubyColumn,
		// line_breaker.cc:3640-3665 @ a9f50e52).
		{"bracket ends the annotation before", `<div style="width:80px"><ruby>X-<rt>(</rt></ruby>` + ruby + `</div>`, 0},
		// Two bases that are letters have no opportunity between them, as
		// the letters of one word: the second column stays on the line.
		{"letters end the base before", `<div style="width:80px"><ruby>XX<rt>x</rt></ruby>` + ruby + `</div>`, 32},
		// A space before the ruby is an opportunity: the column starts a line.
		{"space before the ruby", `<div style="width:80px">XX ` + ruby + `</div>`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := rubyPageRects(t, tc.body)
			if len(r["a"]) != 1 {
				t.Fatalf("#a: got %d boxes, want 1", len(r["a"]))
			}
			if x := r["a"][0].x; x != tc.wantX {
				t.Errorf("#a: x %v, want %v", x, tc.wantX)
			}
		})
	}
}

// TestRubyColumn_NoBreakBeforeClosingPunctuation: the break after a column
// with ruby-text is asked of its base text and the text after the column
// (CanBreakAfterRubyColumn, line_breaker.cc:3640-3665 @ a9f50e52), so a
// closing bracket stays on the column's line, though the annotation ends
// with an atomic inline, after which a line may otherwise always break.
// This is the shape of css-ruby/ruby-line-breaking-002.html.
func TestRubyColumn_NoBreakBeforeClosingPunctuation(t *testing.T) {
	r := rubyPageRects(t, `<div style="width:80px">(`+wideAnnotationRuby+`<span id="b">)</span></div>`)
	a, b := r["a"], r["b"]
	if len(a) != 1 || len(b) != 1 {
		t.Fatalf("#a %v, #b %v: want one box each", a, b)
	}
	if b[0].y != a[0].y {
		t.Errorf("#b: y %v, want %v, on the line of the ruby", b[0].y, a[0].y)
	}
}
