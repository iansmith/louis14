package layout

import "testing"

// TestRubyColumn_SpaceBeforeColumnCloseIsNoBreakOpportunity: a collapsible
// space that ends a ruby column gives the text after the ruby no break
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
//   - CanBreakAfterRubyColumn asks at the end of the base text (:3640-3665):
//     an empty base has no character to break after.
//   - A space after the `</ruby>` is outside the column, and the line may
//     break before it (HandleCloseTag, :4046-4059).
//
// The expectations are derived from that code, not measured in Chrome.
// Chrome 159 passes css-multicol/multicol-fill-balance-031.html, which needs
// each "FAIL" to stay on the line of its empty-base ruby.
//
// Each case is in a `font: 16px/1 Ahem` block: a line is 16 tall, 24 with an
// 8px annotation above it. Only the line #a is on is checked, by its y and
// the block's height. Its x is not: where the space is inside the ruby,
// louis14 puts #a 16 short of Blink, because it still builds a column for a
// column without ruby-text and that drops the space (LOU-721).
func TestRubyColumn_SpaceBeforeColumnCloseIsNoBreakOpportunity(t *testing.T) {
	fail := `<span id="a">FAIL</span>`
	for _, tc := range []struct {
		name, body     string
		wantY, wantEnd float64 // #a's y; the block's height
	}{
		{"empty base, as in multicol-fill-balance-031", `<div style="width:60px">
<ruby>
<rt>x</rt>
</ruby>
` + fail + `
</div>`, 8, 24},
		{"empty base, space only inside the ruby", `<div style="width:60px"><ruby><rt>x</rt> </ruby>` + fail + `</div>`, 8, 24},
		{"base with text", `<div style="width:60px"><ruby>X<rt>x</rt> </ruby>` + fail + `</div>`, 8, 24},
		// The line still breaks at an opportunity before the ruby: the ruby
		// (#a is its annotation here), its space and the text go to the
		// second line together.
		{"an earlier opportunity is taken", `<div style="width:90px">XX <ruby><rt id="a">x</rt> </ruby>FAIL</div>`, 16, 40},
		{"space after the ruby", `<div style="width:60px"><ruby><rt>x</rt></ruby> ` + fail + `</div>`, 24, 40},
		{"space after a ruby with a base", `<div style="width:60px"><ruby>X<rt>x</rt></ruby> ` + fail + `</div>`, 24, 40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := rubyPageRects(t, tc.body)
			if len(r["a"]) != 1 {
				t.Fatalf("#a: got %d boxes, want 1", len(r["a"]))
			}
			if got := r["a"][0].y; got != tc.wantY {
				t.Errorf("#a: y %v, want %v", got, tc.wantY)
			}
			if got := r["c"][0].h; got != tc.wantEnd {
				t.Errorf("block height %v, want %v", got, tc.wantEnd)
			}
		})
	}
}
