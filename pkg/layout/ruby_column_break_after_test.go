package layout

import "testing"

// TestRubyColumn_SpaceBeforeColumnCloseIsNoBreakOpportunity: a U+0020 that
// ends the last text of a ruby column gives a letter after the ruby no break
// opportunity, so that text stays on the ruby's line and overflows.
//
// Blink, third_party/blink/renderer/core/layout/inline/line_breaker.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
//   - White space after the last `</rt>` is a column of its own with no
//     ruby-text. HandleRuby makes no column result for it (:3328-3331), so
//     the space is a text item of the line.
//   - CanBreakAfter asks whether the line may break after that item past the
//     bidi control the column close wrote (:1223-1228,
//     IgnorableBidiControlLength :1301-1323). The character before the query
//     is then the control, class CM, which after a space stands for an
//     alphabetic (UAX#14 LB10): no break before a letter.
//   - CanBreakAfterRubyColumn asks at the end of the base text of a column
//     with ruby-text (:3640-3665): an empty base has no character to break
//     after.
//   - A space after the `</ruby>` is outside the column, and the line may
//     break before it (HandleCloseTag, :4046-4059).
//
// The expectations are derived from that code, not measured in Chrome.
// Chrome 159 passes css-multicol/multicol-fill-balance-031.html, which needs
// each "FAIL" to stay on the line of its empty-base ruby.
//
// Each case is in a `font: 16px/1 Ahem` block, where a line is 16 tall, or
// 24 with an 8px annotation above it. Only the line #a is on is checked: it
// is on the first line when its y is under 12. Its x is not checked: where
// the space is inside the ruby, louis14 puts #a 16 short of Blink, because
// it still builds a column for a column without ruby-text and that drops
// the space (LOU-721).
func TestRubyColumn_SpaceBeforeColumnCloseIsNoBreakOpportunity(t *testing.T) {
	fail := `<span id="a">FAIL</span>`
	for _, tc := range []struct {
		name, body string
		wrapped    bool // #a is on the second line
	}{
		{"empty base, as in multicol-fill-balance-031", `<div style="width:60px">
<ruby>
<rt>x</rt>
</ruby>
` + fail + `
</div>`, false},
		{"empty base, space only inside the ruby", `<div style="width:60px"><ruby><rt>x</rt> </ruby>` + fail + `</div>`, false},
		{"base with text", `<div style="width:60px"><ruby>X<rt>x</rt> </ruby>` + fail + `</div>`, false},
		// The line still breaks at an opportunity before the ruby: the ruby
		// (#a is its annotation here), its space and the text go to the
		// second line together.
		{"an earlier opportunity is taken", `<div style="width:90px">XX <ruby><rt id="a">x</rt> </ruby>FAIL</div>`, true},
		// No text on the line has an opportunity: all of it overflows.
		{"glued text before the ruby too", `<div style="width:70px">AAA<ruby>X<rt>x</rt> </ruby>` + fail + `</div>`, false},
		// The break after a column with ruby-text is asked of its base text:
		// a space that ends the annotation is not asked at all, and one
		// that ends the base is an opportunity (CanBreakAfterRubyColumn).
		{"space ends the annotation", `<div style="width:60px"><ruby>X<rt>x </rt></ruby>` + fail + `</div>`, false},
		{"space ends an annotated base", `<div style="width:60px"><ruby>X <rt>x</rt></ruby>` + fail + `</div>`, true},
		{"space ends the base and the annotation", `<div style="width:60px"><ruby>X <rt>x </rt></ruby>` + fail + `</div>`, true},
		{"space ends the base of an empty annotation", `<div style="width:60px"><ruby>X <rt></rt></ruby>` + fail + `</div>`, true},
		// After the control's alphabetic, an ideograph still starts a line,
		// and so does what is not a letter or a digit, as before (not Ahem
		// glyphs: after the ruby the block has less than 1em left, too
		// narrow for any font's). #a has no opportunity inside, so that it
		// stays one box.
		{"ideograph after the ruby", `<div style="width:30px"><ruby>X<rt>x</rt> </ruby><span id="a">漢</span></div>`, true},
		{"East Asian bracket after the ruby", `<div style="width:40px"><ruby>X<rt>x</rt> </ruby><span id="a">「漢」</span></div>`, true},
		{"space after the ruby", `<div style="width:60px"><ruby><rt>x</rt></ruby> ` + fail + `</div>`, true},
		{"space after a ruby with a base", `<div style="width:60px"><ruby>X<rt>x</rt></ruby> ` + fail + `</div>`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := rubyPageRects(t, tc.body)
			if len(r["a"]) != 1 {
				t.Fatalf("#a: got %d boxes, want 1", len(r["a"]))
			}
			if y := r["a"][0].y; (y >= 12) != tc.wrapped {
				t.Errorf("#a: y %v, want wrapped %v", y, tc.wrapped)
			}
		})
	}
}
