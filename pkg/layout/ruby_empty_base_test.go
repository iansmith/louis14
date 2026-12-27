package layout

import "testing"

// TestRubyAlign_LineWithoutText: a ruby base or annotation line in which only
// inline boxes with nothing in them are is aligned in its column like one with
// text. The space goes to the left of the first such box and to the right of
// the last one, also if that is in the base of a ruby in the line, whose column
// then grows. An inline element has a box of its own only with a border or a
// background. The values are Chrome 159's
// (feb46ee808abee961e9321277b70b55697d3f8ad); see ApplyLeftAndRightExpansion,
// core/layout/inline/justification_utils.cc:329-345 @ the same commit.
func TestRubyAlign_LineWithoutText(t *testing.T) {
	const page = `<style>#c{font:20px/1 Ahem !important}b{border-left:2px solid}rt{font-size:10px}rt rt{font-size:5px}i,ruby{background:#eee}</style>`
	type span struct{ x, width float64 }
	for _, tc := range []struct {
		name, body string
		want       map[string]span
	}{
		{"base", `<ruby><b id="b"></b><rt>XXXX</rt></ruby>`, map[string]span{"b": {19, 2}}},
		{"base, two boxes", `<ruby><b id="b"></b><b id="d"></b><rt>XXXX</rt></ruby><i id="i">X</i>`,
			map[string]span{"b": {18, 2}, "d": {20, 2}, "i": {40, 20}}},
		{"base, nested boxes", `<ruby><i id="i"><b id="b"></b></i><rt>XXXX</rt></ruby>`, map[string]span{"i": {0, 40}, "b": {19, 2}}},
		{"base, nested box and box", `<ruby><i id="i"><b id="b"></b></i><b id="d"></b><rt>XXXX</rt></ruby>`,
			map[string]span{"i": {0, 20}, "b": {18, 2}, "d": {20, 2}}},
		{"base, box and nested box", `<ruby><b id="b"></b><i id="i"><b id="d"></b></i><rt>XXXX</rt></ruby>`,
			map[string]span{"b": {18, 2}, "i": {20, 20}, "d": {20, 2}}},
		{"base, ruby-align: start", `<ruby style="ruby-align:start"><b id="b"></b><rt>XXXX</rt></ruby><i id="i">X</i>`,
			map[string]span{"b": {0, 2}, "i": {35, 20}}},
		{"annotation", `<ruby>XX<rt><b id="b"></b></rt></ruby>`, map[string]span{"b": {19, 2}}},
		{"annotation, nested boxes", `<ruby>XX<rt><i id="i"><b id="b"></b></i></rt></ruby>`, map[string]span{"i": {0, 40}, "b": {19, 2}}},
		{"ruby in the base", `<ruby><ruby id="n"><b id="b"></b><rt id="s">X</rt></ruby><rt>XXXX</rt></ruby><i id="i">X</i>`,
			map[string]span{"n": {0, 40}, "b": {19, 2}, "s": {0, 10}, "i": {40, 20}}},
		{"box and ruby in the base", `<ruby><b id="b"></b><ruby id="n"><b id="d"></b><rt id="s">X</rt></ruby><rt>XXXX</rt></ruby><i id="i">X</i>`,
			map[string]span{"b": {14, 2}, "n": {16, 24}, "d": {20, 2}, "s": {16, 10}, "i": {40, 20}}},
		{"ruby and box in the base", `<ruby><ruby id="n"><b id="b"></b><rt id="s">X</rt></ruby><b id="d"></b><rt>XXXX</rt></ruby><i id="i">X</i>`,
			map[string]span{"n": {0, 24}, "b": {18, 2}, "s": {0, 10}, "d": {24, 2}, "i": {40, 20}}},
		{"ruby between boxes", `<ruby><i id="i"></i><ruby id="n"><b id="b"></b><rt id="s">X</rt></ruby><i></i><rt>XXXX</rt></ruby>`,
			map[string]span{"i": {15, 0}, "n": {15, 10}, "b": {19, 2}, "s": {15, 10}}},
		{"empty ruby and box in the base", `<ruby><ruby id="n"><rt>X</rt></ruby><b id="b"></b><rt>XXXX</rt></ruby>`,
			map[string]span{"n": {0, 10}, "b": {24, 2}}},
		{"box and empty ruby in the base", `<ruby><b id="b"></b><ruby id="n"><rt>X</rt></ruby><rt>XXXX</rt></ruby>`,
			map[string]span{"b": {14, 2}, "n": {30, 10}}},
		{"two rubies, the second one empty", `<ruby><ruby id="n"><b id="b"></b><rt>X</rt></ruby><ruby id="m"><rt>X</rt></ruby><rt>XXXX</rt></ruby>`,
			map[string]span{"n": {0, 30}, "b": {14, 2}, "m": {30, 10}}},
		{"empty ruby in a box", `<ruby><b id="b"><ruby id="n"><rt id="s">X</rt></ruby></b><rt>XXXX</rt></ruby><i id="i">X</i>`,
			map[string]span{"b": {14, 12}, "n": {16, 10}, "s": {16, 10}, "i": {40, 20}}},
		{"ruby in a box", `<ruby><b id="b"><ruby id="n"><b id="d"></b><rt id="s">X</rt></ruby></b><rt>XXXX</rt></ruby>`,
			map[string]span{"b": {0, 40}, "n": {2, 38}, "d": {20, 2}, "s": {2, 10}}},
		{"box and ruby in the annotation", `<ruby>XX<rt><b id="b"></b><ruby id="n"><b id="d"></b><rt id="s">X</rt></ruby></rt></ruby><i id="i">X</i>`,
			map[string]span{"b": {16.5, 2}, "n": {18.5, 21.5}, "d": {20, 2}, "s": {18.5, 5}, "i": {40, 20}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rects := rubyPageRects(t, page+tc.body)
			for id, want := range tc.want {
				if got := rects[id]; len(got) == 0 {
					t.Errorf("#%s: no box", id)
				} else if (span{got[0].x, got[0].w}) != want {
					t.Errorf("#%s: got x %v, width %v, want %+v", id, got[0].x, got[0].w, want)
				}
			}
		})
	}
}
