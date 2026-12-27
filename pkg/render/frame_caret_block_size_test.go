package render_test

import (
	"image"
	"testing"
)

// The caret in a text is as high as the text's font, whatever its line, its
// block or the box around the text is, and before the next text as high as that
// one's (cursor_block_size: ComputeNextCharacterLogicalRect and
// ComputeLogicalCaretRectAtTextOffset, core/layout/inline/caret_rect.cc:101,
// :134 and :189 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Every want is
// where Chrome 159 paints it.
func TestFrameCaret_BlockSizeIsTheTexts(t *testing.T) {
	const (
		// 100px Liberation Serif is 111px high, and its normal line 115px.
		normal     = "font:100px/normal L;"
		vertical   = normal + "width:120px;height:120px;"
		high       = "line-height:60px;"
		low        = "line-height:10px;padding-top:20px;"
		block      = "caret-shape:block;"
		background = `<span style="background:silver;padding:10px">ab</span>`
		border     = `<span style="border:10px solid transparent">ab</span>`
		larger     = `a<b style="font-size:40px;font-weight:400">b</b>`
	)
	for _, tc := range []struct {
		name   string
		page   caretCase
		offset int
		want   image.Rectangle
	}{
		{"bar, normal line height", caretCase{css: normal, body: "ab"}, 1, image.Rect(44, 2, 45, 113)},
		{"block, normal line height", caretCase{css: normal + block, body: "ab"}, 1, image.Rect(44, 2, 94, 113)},
		{"underscore, normal line height", caretCase{css: normal + "caret-shape:underscore", body: "ab"}, 1, image.Rect(44, 112, 94, 113)},
		{"vertical-rl", caretCase{css: vertical + block + "writing-mode:vertical-rl", body: "ab"}, 1, image.Rect(7, 44, 118, 94)},
		{"vertical-lr", caretCase{css: vertical + block + "writing-mode:vertical-lr", body: "ab"}, 1, image.Rect(2, 44, 113, 94)},
		{"in a higher line", caretCase{css: high + block, body: "ab"}, 1, image.Rect(20, 20, 40, 40)},
		{"in a lower line", caretCase{css: low + block, body: "ab"}, 1, image.Rect(20, 15, 40, 35)},
		{"bar in a box with a background", caretCase{css: high, body: background}, 1, image.Rect(30, 20, 31, 40)},
		{"block in a box with a border", caretCase{css: high + block, body: border}, 1, image.Rect(30, 20, 50, 40)},
		{"before the next text", caretCase{css: normal + block, body: "<span>a</span>b"}, 1, image.Rect(44, 2, 94, 113)},
		{"before a larger text", caretCase{css: high + block, body: larger}, 1, image.Rect(20, 10, 60, 50)},
		{"with no text after it", caretCase{css: normal + block, body: "ab"}, 2, image.Rect(94, 2, 144, 113)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := paintedCaret(t, tc.page, tc.offset); got != tc.want {
				t.Errorf("caret at %v, want %v", got, tc.want)
			}
		})
	}
}
