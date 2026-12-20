package render_test

import (
	"testing"

	"louis14/pkg/render"
)

// An inline list-item is an inline box (LayoutInlineListItem derives from
// LayoutInline, layout/list/layout_inline_list_item.h:13 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so its box fragments paint
// their borders in the foreground phase, line by line
// (BoxFragmentPainter::PaintBoxItem → InlineBoxFragmentPainter::Paint,
// paint/box_fragment_painter.cc:2180-2235 @ same SHA). The fragment holding
// "C" comes after the block child, so its top border, which overlaps the
// last pixel rows of that block, paints over the blue inline-block inside
// the block and not under it.
func TestInlineListItemBorderPaintsOverEarlierAtomicInline(t *testing.T) {
	src := `<!DOCTYPE html><html><body style="margin:0;font:16px/1 monospace">` +
		`A<span style="display:inline list-item;border:1px solid black">B` +
		`<x style="display:block"><b style="display:inline-block;background:blue">T</b></x>` +
		`C</span></body></html>`
	img := render.RenderPage(t, src, 100, 100)
	// The block is the 16px line at y=16..32; x=1 is inside the inline-block,
	// left of the stem of its T.
	sawBlue, sawBorder := false, false
	for y := 24; y < 32; y++ {
		c := img.RGBAAt(1, y)
		switch {
		case c.B > 200 && c.R < 60 && c.G < 60:
			sawBlue = true
		case c.R < 60 && c.G < 60 && c.B < 60:
			sawBorder = true
		}
	}
	if !sawBlue {
		t.Fatal("no blue at x=1, y in [24,32): the inline-block is not where the test expects it")
	}
	if !sawBorder {
		t.Error("no black at x=1, y in [24,32): the inline-block paints over the border of the fragment after it")
	}
}
