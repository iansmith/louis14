package render_test

import (
	"image"
	"testing"
)

// The caret in text that text-fit scales is between the scaled characters.
// Every want is where Chrome 159 paints it.
func TestFrameCaret_OffsetInTextFit(t *testing.T) {
	const (
		grow   = "line-height:1;white-space:pre;width:240px;text-fit:grow per-line-all"
		shrink = "line-height:1;white-space:pre;width:50px;text-fit:shrink per-line-all"
	)
	runCaretCases(t, []caretCase{
		{name: "grow", css: grow, body: "ABCD", offsets: []int{2}, want: image.Pt(120, 0)},
		{name: "grow, the end", css: grow, body: "ABCD", offsets: []int{4}, want: image.Pt(239, 0)},
		{name: "shrink", css: shrink, body: "ABC", offsets: []int{1}, want: image.Pt(16, 0)},
		{name: "letter-spacing", css: grow + ";letter-spacing:4px", body: "ABCD", offsets: []int{3}, want: image.Pt(180, 0)},
		{name: "right to left", css: grow + ";direction:rtl;unicode-bidi:bidi-override", body: "ABCD", offsets: []int{1}, want: image.Pt(180, 0)},
		{name: "small caps", css: grow + ";font-variant:small-caps", body: "ABCD", offsets: []int{1}, want: image.Pt(60, 0)},
	})
}

// A block caret is as wide as the next character with the spacing after it,
// neither of them scaled (ComputeCharacterWidthAtOffset, core/layout/inline/
// caret_rect.cc:77-87 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Every want is
// where Chrome 159 paints it.
func TestFrameCaret_BlockInTextFit(t *testing.T) {
	const css = "line-height:1;white-space:pre;width:240px;text-fit:grow per-line-all;caret-shape:block;"
	for _, tc := range []struct {
		name, css, body string
		offset          int
		want            image.Rectangle
	}{
		{"no spacing", "", "ABCD", 1, image.Rect(60, 0, 80, 60)},
		{"letter-spacing", "letter-spacing:8px", "ABCD", 1, image.Rect(60, 0, 88, 52)},
		{"before the next text", "letter-spacing:8px", "AB<i>CD</i>", 2, image.Rect(120, 0, 148, 52)},
		{"percentage", "letter-spacing:50%", "ABCD", 1, image.Rect(60, 0, 90, 40)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := paintedCaret(t, caretCase{css: css + tc.css, body: tc.body}, tc.offset); got != tc.want {
				t.Errorf("caret at %v, want %v", got, tc.want)
			}
		})
	}
}
