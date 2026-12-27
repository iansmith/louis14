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
