package render

import (
	"image/color"
	"testing"

	"louis14/pkg/html"
)

// The caret's DOM offset is mapped to the transformed text the text boxes
// hold (ComputeLocalCaretRectAtTextOffset works in text-content offsets,
// core/layout/inline/caret_rect.cc:180-290 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the offset mapping units of a
// text whose transform changes its length come from TextOffsetMap::
// CreateLengthMap, core/layout/inline/inline_items_builder.cc:625-640 @
// feb46ee808abee961e9321277b70b55697d3f8ad). uppercase makes "pﬀp" "PFFP":
// the caret after the ligature is after three glyphs, not four. A block
// caret covers the glyph after it, or 1ch at the end of the text.
func TestFrameCaret_OffsetMapsThroughTextTransform(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0;background:white}#t{font:50px/1 Ahem;color:transparent;width:300px;outline:none;text-transform:uppercase;caret-shape:block;caret-color:lime;caret-animation:manual}</style><div id=t contenteditable>pﬀp</div>`
	lime := color.RGBA{0, 255, 0, 255}
	white := color.RGBA{255, 255, 255, 255}
	for _, tc := range []struct {
		name   string
		offset int // UTF-16 offset in "pﬀp"
		glyph  int // the 50px cell of "PFFP" the caret covers
	}{
		{"at the start", 0, 0},
		{"before the ligature", 1, 1},
		{"after the ligature", 2, 3},
		{"at the end", 3, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWithCaret(t, page, true,
				func(target *html.Node) (*html.Node, int) { return target.Children[0], tc.offset })
			for cell := range 6 {
				want := white
				if cell == tc.glyph {
					want = lime
				}
				if got := img.RGBAAt(50*cell+25, 25); !approxColor(got, want, 2) {
					t.Errorf("pixel (%d,25) = %v, want %v", 50*cell+25, got, want)
				}
			}
		})
	}
}
