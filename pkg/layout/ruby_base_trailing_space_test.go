package layout

import "testing"

// TestRubyBase_TrailingCollapsibleSpace: a collapsible space that ends a
// ruby base is kept when the line goes on after the ruby, and collapses
// when the ruby ends the line.
//
// Blink, third_party/blink/renderer/core/layout/inline/line_breaker.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
//   - HandleRuby builds the base line with
//     disable_trailing_whitespace_collapsing (:3350-3352), so the sub-line
//     breaker removes no trailing space from it (:920-927).
//   - The line that holds the column removes it at its own end:
//     ComputeTrailingCollapsibleSpaceHelper looks into the base line of a
//     trailing ruby column (:2674-2686), and RemoveTrailingCollapsibleSpace
//     then recomputes the base line's width and the column's inline size
//     (:2592-2610).
//
// The expectations are derived from that code. Chrome 159 passes
// css-ruby/collapse-trailing-whitespace.html, which needs both.
//
// Each case is in a `font: 16px/1 Ahem` block: a glyph is 16 wide.
func TestRubyBase_TrailingCollapsibleSpace(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		wantX      float64 // of #a
	}{
		// "go" and its space, then #a.
		{"kept inside the line", `<ruby>go <rt>go</rt></ruby><span id="a">X</span>`, 48},
		// The first line is "XX n" and the space: 80 wide, so it fits, and
		// "hon" wraps. Without the space the line is 64 wide and #a is at
		// 80-64+48.
		{"collapsed at the line end", `<div style="width:80px;text-align:right">XX <ruby><span id="a">n</span> <rt>n</rt></ruby><ruby>hon<rt>h</rt></ruby></div>`, 64},
		// The annotation is wider than the base: the column keeps its
		// size when the base loses its space, and the text of #a, centered in
		// it, has the insets with it (applyLeftAndRightExpansion). The
		// annotation overhangs "X " by 4px (blink::GetOverhang,
		// ruby_utils.cc:259-308 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
		// which the width of the line counts once the space is removed
		// (LineInfo::ComputeWidth, line_breaker.cc:2643-2645 @
		// feb46ee808abee961e9321277b70b55697d3f8ad): it is 80 wide, and the
		// column and #a are at 28, as in Chrome 159.
		{"collapsed under a wider annotation", `<div style="width:80px;text-align:right">X <ruby><span id="a">n</span> <rt>nnnnnn</rt></ruby><ruby>hon<rt>h</rt></ruby></div>`, 28},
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
