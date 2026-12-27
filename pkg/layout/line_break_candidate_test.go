package layout

import (
	"fmt"
	"strings"
	"testing"
)

// describeCandidates breaks the markup of c into lines and returns the places
// they may end at, as "next item:offset,end item:offset pos_no_break/
// pos_if_break", with ~ after it for a hyphen. The offsets are in bytes: a soft
// hyphen takes two, the object replacement character of an inline-block three.
func (c canBreakAfterCase) describeCandidates(t *testing.T) string {
	t.Helper()
	var context *lineBreakCandidateContext
	c.breakIntoLines(t, LineBreakerContent, false, func(lb *LineBreaker, line *LineInfo) {
		if context == nil {
			context = newLineBreakCandidateContext(lb, line, 0)
		}
		if !context.appendLine(lb, line, lb.currentTextOffset) {
			t.Fatalf("%q: a line has no candidates", c.markup)
		}
	})
	var s []string
	for _, candidate := range context.candidates {
		hyphen := ""
		if candidate.hyphenated {
			hyphen = "~"
		}
		s = append(s, fmt.Sprintf("%d:%d,%d:%d %v/%v%s", candidate.offset.ItemIndex, candidate.offset.TextOffset,
			candidate.end.ItemIndex, candidate.end.TextOffset, candidate.posNoBreak, candidate.posIfBreak, hyphen))
	}
	return strings.Join(s, " | ")
}

// Where lines may end does not depend on where they were broken. The cases are
// those of Blink's LineBreakCandidateTest (core/layout/inline/
// line_break_candidate_test.cc:49-419 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). They differ from them where the
// items do, which changes the width of no line:
//   - A collapsed space has no item of its own.
//   - A line that ends before a collapsed space has one candidate there, not
//     two in the same position, of which Blink's test says one should not be.
//   - The collapsed space after a <br> stays in the text. It belongs to the
//     trailing spaces of the line before.
func TestLineBreakCandidates(t *testing.T) {
	const inlineBlock = `<b style="display:inline-block;width:1em"></b>`
	for _, tt := range []struct {
		widths              []float64
		style, markup, want string
	}{
		{[]float64{800, 50, 10}, "", "01 345", "0:0,0:0 0/0 | 0:3,0:2 30/20 | 0:6,0:6 60/60"},
		{[]float64{800, 70, 60, 50, 10}, "", "01&shy;345&shy;7890&shy;", "0:0,0:0 0/0 | 0:4,0:4 20/30~ | 0:9,0:9 50/60~ | 0:15,0:15 90/90"},
		{[]float64{800, 60, 10}, "hyphens:none", "01&shy;345&shy;7890", "0:0,0:0 0/0 | 0:13,0:13 90/90"},
		{[]float64{800, 60, 50, 10}, "", "01 <span>345</span> 7890", "0:0,0:0 0/0 | 0:3,0:2 30/20 | 4:7,2:6 70/60 | 4:11,4:11 110/110"},
		{[]float64{800, 80, 10}, "", "0<span>12</span>345 7890", "0:0,0:0 0/0 | 4:7,4:6 70/60 | 4:11,4:11 110/110"},
		{[]float64{800, 50, 10}, "", "01 <span>345 </span>7890", "0:0,0:0 0/0 | 0:3,0:2 30/20 | 4:7,2:6 70/60 | 4:11,4:11 110/110"},
		{[]float64{800}, "", `012 <span style="font-size:20px"> </span>456`, "0:0,0:0 0/0 | 0:4,0:3 40/30 | 3:7,3:7 70/70"},
		{[]float64{50, 10}, "", `012 <span style="font-size:20px"> </span>456`, "0:0,0:0 0/0 | 3:4,0:3 40/30 | 3:7,3:7 70/70"},
		{[]float64{800, 10}, "", inlineBlock + inlineBlock, "0:0,0:0 0/0 | 1:3,1:3 10/10 | 2:6,2:6 20/20"},
		{[]float64{800, 10}, "", inlineBlock + " <br>", "0:0,0:0 0/0 | 2:4,1:3 10/10"},
		{[]float64{800, 10}, "", "<span>" + inlineBlock + "</span> <span>23</span>", "0:0,0:0 0/0 | 3:4,2:3 20/10 | 7:6,5:6 40/40"},
		{[]float64{800, 40, 10}, "", "01 345<br> 01 3456 <br>", "0:0,0:0 0/0 | 0:3,0:2 30/20 | 2:8,0:6 70/60 | 2:11,2:10 100/90 | 3:16,2:15 140/140"},
		{[]float64{800, 40, 10}, "", `012 456 89 012 456 89 01 <span style="position:absolute"></span>`, "0:0,0:0 0/0 | 0:4,0:3 40/30 | 0:8,0:7 80/70 | 0:11,0:10 110/100 | 0:15,0:14 150/140 | 0:19,0:18 190/180 | 0:22,0:21 220/210 | 0:24,0:24 240/240"},
		// Not in Blink's test: the characters of a text are at whole LayoutUnits, whatever their advances.
		{[]float64{800, 10}, "letter-spacing:.01px", "a" + inlineBlock, "0:0,0:0 0/0 | 0:1,0:1 10.015625/10.015625 | 2:4,2:4 20.015625/20.015625"},
		// Nor is this: the end of a line is where its text ends if it is shaped alone.
		{[]float64{800, 1}, "font:100px Liberation Serif;line-break:anywhere", "AV", "0:0,0:0 0/0 | 0:1,0:1 59.328125/72.21875 | 0:2,0:2 131.54688/131.54688"},
	} {
		for _, width := range tt.widths {
			if got := (canBreakAfterCase{width, tt.style, tt.markup, ""}).describeCandidates(t); got != tt.want {
				t.Errorf("%q, %s, width %v:\n got %s\nwant %s", tt.markup, tt.style, width, got, tt.want)
			}
		}
	}
}
