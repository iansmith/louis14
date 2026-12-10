package layout

import (
	"strings"
	"testing"

	"louis14/pkg/css"
)

// TestScrollableOverflow_HangingSpacesDoNotScroll pins that the white space
// hanging at the end of a line is not scrollable overflow: a line box with
// hanging has its text clamped to the line's rect
// (ScrollableOverflowCalculator::AdjustOverflowForHanging, core/layout/
// scrollable_overflow_calculator.cc:196-212, called from AddItemsInternal,
// :158-161, :175-176 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the
// preserved spaces that end a wrapping line hang (LineInfo::
// ComputeTrailingSpaceWidth, inline/line_info.cc:287-407, same SHA).
//
// Chrome 157 (800x600): `white-space: pre-wrap` text ending in 300 spaces,
// with more text after them, right-aligned, inside an inline box, or
// tab-separated, or in an rtl body (where it hangs to the left, the side
// the view scrolls to) gets no horizontal scrollbar; `white-space: pre` (no
// wrapping, so no hanging) does, and so does an unbreakable word wider than
// the viewport followed by spaces — the word is not clamped.
func TestScrollableOverflow_HangingSpacesDoNotScroll(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	spaces := strings.Repeat(" ", 300)
	word := strings.Repeat("W", 100)
	tests := []struct {
		name, style, text string  // style is the text block's; "rtl body" rows also set the body's direction
		wantBottom        float64 // the viewport's horizontal scrollbar
	}{
		{"rtl body, pre-wrap, trailing spaces", "white-space: pre-wrap", "xx" + spaces, 0},
		{"rtl body, pre-wrap, a long word then spaces", "white-space: pre-wrap", word + "   ", sb},
		{"pre-wrap, trailing spaces", "white-space: pre-wrap", "xx" + spaces, 0},
		{"pre-wrap, spaces then a word", "white-space: pre-wrap", "xx" + spaces + "yy", 0},
		{"pre-wrap, right-aligned", "white-space: pre-wrap; text-align: right", "xx" + spaces, 0},
		{"pre-wrap, spaces in an inline box", "white-space: pre-wrap", "<span>xx" + spaces + "</span>", 0},
		{"pre-wrap, tabs", "white-space: pre-wrap", strings.Repeat("x\t", 200), 0},
		{"pre, trailing spaces", "white-space: pre", "xx" + spaces, sb},
		{"pre-wrap, a long word then spaces", "white-space: pre-wrap", word + "   ", sb},
		{"pre-wrap, a long word, spaces and a break", "white-space: pre-wrap", word + "   \nxx", sb},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rtl := ""
			if strings.HasPrefix(tt.name, "rtl body") {
				rtl = ` body { direction: rtl }`
			}
			root := layoutRootTestHTML(t, `<!doctype html><style>html, body { margin: 0 }`+rtl+`</style><div style="font: 20px/1 monospace; `+tt.style+`">`+tt.text+
				`</div><div id="f" style="position: fixed; right: 0; bottom: 0; width: 10px; height: 10px"></div>`)
			if f := findBoxByID(root, "f"); f.Y+f.Height != 600-tt.wantBottom {
				t.Errorf("fixed box ends at %v, want %v", f.Y+f.Height, 600-tt.wantBottom)
			}
		})
	}
	// The same in a scroll container: Chrome's 100px `overflow: auto` box
	// keeps its 100px client height.
	t.Run("overflow: auto box", func(t *testing.T) {
		root := layoutRootTestHTML(t, `<!doctype html><div id="s" style="overflow: auto; width: 100px; height: 100px; white-space: pre-wrap; font: 20px/1 monospace">xx`+spaces+`</div>`)
		if s := findBoxByID(root, "s"); s.HasHorizontalScrollbar {
			t.Errorf("the box has a horizontal scrollbar")
		}
	})
}
