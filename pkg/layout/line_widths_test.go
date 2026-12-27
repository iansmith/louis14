package layout

import (
	"math"
	"testing"
)

// The widths of the lines beside leading floats are told in advance if one
// opportunity follows them and the lines are of one height. The cases are those
// of Blink's LineWidthsTest (core/layout/inline/line_widths_test.cc:56-181 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), in a block 100px wide.
func TestLineWidths(t *testing.T) {
	// beside are the opportunities beside floats and below them.
	type float struct{ width, height float64 }
	beside := func(floats ...float) (opportunities []lineOpportunity) {
		var top float64
		for _, f := range floats {
			opportunities = append(opportunities, lineOpportunity{blockStart: top, blockEnd: math.MaxFloat64, inlineStart: f.width, inlineEnd: 100})
			top = f.height
		}
		return append(opportunities, lineOpportunity{blockStart: top, blockEnd: math.MaxFloat64, inlineEnd: 100})
	}
	left := leftFloat(30, 10)
	for _, tt := range []struct {
		style, markup string
		opportunities []lineOpportunity
		want          []float64 // None where they can not be told.
	}{
		{"", "0123 5678", beside(), []float64{100, 100}},
		{"", "0123 <b>5</b>678", beside(), []float64{100, 100}},
		{"", left + "0123 5678", beside(float{30, 10}), []float64{70, 100}},
		{"", "0123 5678" + left, beside(), nil},
		// A float higher than the font but not than the line.
		{"line-height:15px", left + "0123 5678", beside(float{30, 11}), []float64{70, 100}},
		{"", left + "0123 5678", beside(float{30, 11}), []float64{70, 70, 100}},
		{"line-height:15px", left + "0123 5678", beside(float{30, 16}), []float64{70, 70, 100}},
		// "`46.25 / 23` needs more precision than `LayoutUnit`."
		{"line-height:23px", left + "0123 5678", beside(float{30, 46.25}), []float64{70, 70, 70, 100}},
		{"", left + left + "0123 5678", beside(float{60, 10}), []float64{40, 100}},
		{"", left + left + "0123 5678", beside(float{60, 10}, float{30, 20}), nil},
		// Only the ascent or the descent is greater than the line's.
		{"", left + `0123 5678 <span style="font-size:16px;line-height:10px">0123</span> 5678`, beside(float{30, 10}), nil},
		{"", left + `0123 5678 <span style="font-size:4px;line-height:10px">0123</span> 5678`, beside(float{30, 10}), nil},
		// The fallback font of a character is higher than the span's own, which
		// counts under line-height: normal.
		{"font-family:Liberation Sans;line-height:normal", left + `0123 5678 <span>あ</span> 5678`, beside(float{30, 10}), nil},
		{"font-family:Liberation Sans", left + `0123 5678 <span>あ</span> 5678`, beside(float{30, 10}), []float64{70, 100}},
		{"", left + `0123 5678 <span style="vertical-align:top">0</span>123 5678`, beside(float{30, 10}), nil},
		{"line-height:normal", left + `0123 5678 <span style="font-size:smaller">0123</span> 5678`, beside(float{30, 10}), []float64{70, 100}},
		{"line-height:normal", left + `0123 5678 <span style="font-size:larger">0123</span> 5678`, beside(float{30, 10}), nil},
		{"", `0123 <span style="display:inline-block"></span> 5678`, beside(), []float64{100, 100}},
		{"", left + `0123 <span style="display:inline-block"></span> 5678`, beside(float{30, 10}), nil},
		// No opportunity, and lines of no height.
		{"", "0123 5678", nil, nil},
		{"line-height:0", left + "0123 5678", beside(float{30, 10}), nil},
	} {
		lb := canBreakAfterCase{100, tt.style, tt.markup, ""}.lineBreaker(t, LineBreakerContent, false)
		widths, ok := newLineWidths(lb, tt.opportunities, false)
		if ok != (tt.want != nil) {
			t.Errorf("%q, %s: the widths can be told = %v, want %v", tt.markup, tt.style, ok, !ok)
			continue
		}
		for i, want := range tt.want {
			if got := widths.at(i).Float64(); got != want {
				t.Errorf("%q, %s: line %d is %v wide, want %v", tt.markup, tt.style, i, got, want)
			}
		}
	}
}
