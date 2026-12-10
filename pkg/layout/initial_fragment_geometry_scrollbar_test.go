package layout

import (
	"testing"

	"louis14/pkg/css"
)

// TestCalculateInitialFragmentGeometry_ScrollbarDoesNotGrowTheBox pins that
// a box's own lengths size its border box against border and padding
// alone: a scroll container too small for its scrollbars stays the size
// its width and height give it, and the scrollbars are fitted into the
// content box instead. Blink resolves the inline and block sizes with
// border_padding and clamps the inline scrollbar into the content box,
// sharing it between two gutters (CalculateInitialFragmentGeometry,
// core/layout/length_utils.cc:1695-1745, the clamp :1715-1737 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; crbug.com/724255).
//
// The sizes are Chrome 157's for these styles. The block-axis scrollbar is
// not clamped: Blink resolves the block size against border_padding
// (ComputeBlockSizeForFragment, length_utils.cc:900-926, called with
// BorderPadding()) and leaves the scrollbar whole, so the border box can be
// shorter than border, scrollbar and padding.
func TestCalculateInitialFragmentGeometry_ScrollbarDoesNotGrowTheBox(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	tests := []struct {
		name, style           string
		wantWidth, wantHeight float64
		wantScrollbar         css.BoxEdge
	}{
		{"zero content box inside borders (css-overflow/overflow-body-propagation-016)",
			"width: 0; height: 0; overflow: scroll; border: solid; border-width: 0 400px 400px 0", 400, 400, css.BoxEdge{Bottom: sb}},
		{"both scrollbars larger than the box", "width: 5px; height: 5px; overflow: scroll", 5, 5, css.BoxEdge{Right: 5, Bottom: sb}},
		{"inline scrollbar", "width: 5px; height: 100px; overflow-y: scroll; overflow-x: hidden", 5, 100, css.BoxEdge{Right: 5}},
		{"block scrollbar", "width: 100px; height: 5px; overflow-x: scroll; overflow-y: hidden", 100, 5, css.BoxEdge{Bottom: sb}},
		{"border-box width keeps its padding",
			"width: 5px; height: 50px; overflow-y: scroll; overflow-x: hidden; box-sizing: border-box; padding: 1px", 5, 50, css.BoxEdge{Right: 3}},
		{"border-box height keeps its padding",
			"width: 50px; height: 10px; overflow-x: scroll; overflow-y: hidden; box-sizing: border-box; padding: 2px", 50, 10, css.BoxEdge{Bottom: sb}},
		{"two gutters share the content box",
			"width: 10px; height: 50px; overflow: hidden; scrollbar-gutter: stable both-edges", 10, 50, css.BoxEdge{Left: 5, Right: 5}},
		{"two gutters share an odd content box",
			"width: 5px; height: 50px; overflow: hidden; scrollbar-gutter: stable both-edges", 5, 50, css.BoxEdge{Left: 2.5, Right: 2.5}},
		{"left scrollbar", "width: 3px; height: 50px; overflow-y: scroll; overflow-x: hidden; direction: rtl", 3, 50, css.BoxEdge{Left: 3}},
		{"max-width", "max-width: 5px; height: 50px; overflow-y: scroll; overflow-x: hidden", 5, 50, css.BoxEdge{Right: 5}},
		{"min-width wins over width", "width: 0; min-width: 10px; height: 50px; overflow-y: scroll; overflow-x: hidden", 10, 50, css.BoxEdge{Right: 10}},
		{"vertical writing mode: the horizontal scrollbar is the inline one",
			"writing-mode: vertical-rl; width: 50px; height: 5px; overflow-x: scroll; overflow-y: hidden", 50, 5, css.BoxEdge{Bottom: 5}},
		{"max-height on an auto height", "width: 50px; max-height: 5px; overflow-x: scroll; overflow-y: hidden", 50, 5, css.BoxEdge{Bottom: sb}},
		{"border around a height smaller than the scrollbar",
			"width: 100px; height: 5px; overflow-x: scroll; overflow-y: hidden; border: 10px solid", 120, 25, css.BoxEdge{Bottom: sb}},
		{"vertical writing mode: the vertical scrollbar is the block one",
			"writing-mode: vertical-rl; width: 5px; height: 50px; overflow-y: scroll; overflow-x: hidden", 5, 50, css.BoxEdge{Right: sb}},
		{"min-height wins over max-height",
			"width: 50px; min-height: 20px; max-height: 5px; overflow-x: scroll; overflow-y: hidden", 50, 20, css.BoxEdge{Bottom: sb}},
		{"a box with room keeps its scrollbar", "width: 20px; height: 50px; overflow-y: scroll; overflow-x: hidden", 20, 50, css.BoxEdge{Right: sb}},
		{"an auto height grows by its scrollbar", "width: 50px; overflow-x: scroll; overflow-y: hidden", 50, 3 + sb, css.BoxEdge{Bottom: sb}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body { margin: 0 }</style>
<div id="s" style="`+tt.style+`"><div style="width: 3px; height: 3px"></div></div>`)
			s := findBoxByID(root, "s")
			if s == nil {
				t.Fatal("missing #s")
			}
			if s.Width != tt.wantWidth || s.Height != tt.wantHeight {
				t.Errorf("#s is %vx%v, want %vx%v", s.Width, s.Height, tt.wantWidth, tt.wantHeight)
			}
			if s.Scrollbar != tt.wantScrollbar {
				t.Errorf("#s scrollbar = %+v, want %+v", s.Scrollbar, tt.wantScrollbar)
			}
		})
	}
}

// TestCalculateInitialFragmentGeometry_ClampedScrollbarPlacesContent pins
// where the content box of a box narrower than its scrollbar sits: after
// the clamped scrollbar, not after a whole one. A 3px-wide rtl box has its
// vertical scrollbar on the left, clamped to 3px, so its empty content box
// is at the box's right edge and a 30px child ends there (Chrome 157: the
// child starts 27px left of the box).
func TestCalculateInitialFragmentGeometry_ClampedScrollbarPlacesContent(t *testing.T) {
	root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body { margin: 0 }</style>
<div style="margin-left: 100px"><div id="s" style="width: 3px; height: 50px; overflow-y: scroll; overflow-x: hidden; direction: rtl"><div id="c" style="width: 30px; height: 30px"></div></div></div>`)
	s, c := findBoxByID(root, "s"), findBoxByID(root, "c")
	if s == nil || c == nil {
		t.Fatal("missing #s or #c")
	}
	if got := c.X - s.X; got != -27 {
		t.Errorf("#c starts %v from #s's left edge, want -27", got)
	}
}

// TestComputeBlockSizeForFragment_BlockStartScrollbarStaysWhole pins where
// the content of a box thinner than its block-start scrollbar sits: past
// the whole scrollbar. A 5px-wide vertical-rl box has its vertical
// scrollbar on the right, its block-start edge; a 3px child ends where the
// scrollbar starts, outside the box (Chrome 157, 15px scrollbar: the child
// starts 13px left of the box).
func TestComputeBlockSizeForFragment_BlockStartScrollbarStaysWhole(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body { margin: 0 }</style>
<div style="margin-left: 100px"><div id="s" style="writing-mode: vertical-rl; width: 5px; height: 50px; overflow-y: scroll; overflow-x: hidden"><div id="c" style="width: 3px; height: 3px"></div></div></div>`)
	s, c := findBoxByID(root, "s"), findBoxByID(root, "c")
	if s == nil || c == nil {
		t.Fatal("missing #s or #c")
	}
	if got, want := c.X-s.X, 5-sb-3; got != want {
		t.Errorf("#c starts %v from #s's left edge, want %v", got, want)
	}
}

// TestComputeBlockSizeForFragment_ContentSizedBoxKeepsItsScrollbar pins
// boxes whose block size comes from their content although a smaller
// length is declared: the horizontal scrollbar is whole and the box is the
// content plus the scrollbar (Chrome 157, 15px scrollbar: 65px for 50px of
// content in each case).
//
//   - A table cell's height is a minimum; the row sizes the cell to its
//     content (ComputeBlockSizeForFragment returns the intrinsic size for a
//     table cell, length_utils.cc:918-919 @
//     a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//   - min-height: min-content is the intrinsic block size, scrollbar
//     included (ComputeMinMaxBlockSizes via ComputeBlockSizeForFragment-
//     Internal, length_utils.cc:884-895, same SHA).
//   - max-height: calc(100% - 20px) against an indefinite block size is
//     none.
func TestComputeBlockSizeForFragment_ContentSizedBoxKeepsItsScrollbar(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	const content = `<div style="width: 3px; height: 50px"></div>`
	tests := []struct{ name, body string }{
		{"table cell with a small height", `<table cellspacing="0" cellpadding="0"><tr>
<td id="s" style="height: 5px; padding: 0; overflow-x: scroll; overflow-y: hidden">` + content + `</td></tr></table>`},
		{"min-height: min-content over a small height",
			`<div id="s" style="width: 100px; height: 5px; min-height: min-content; overflow-x: scroll; overflow-y: hidden">` + content + `</div>`},
		{"unresolvable max-height on a flex item", `<div style="display: flex; width: 200px">
<div id="s" style="width: 100px; max-height: calc(100% - 20px); overflow-x: scroll; overflow-y: hidden">` + content + `</div></div>`},
		{"unresolvable max-height on a block", `<div style="width: 200px">
<div id="s" style="width: 100px; max-height: calc(100% - 20px); overflow-x: scroll; overflow-y: hidden">` + content + `</div></div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body { margin: 0 }</style>`+tt.body)
			s := findBoxByID(root, "s")
			if s == nil {
				t.Fatal("missing #s")
			}
			if s.Height != 50+sb {
				t.Errorf("#s is %v tall, want %v", s.Height, 50+sb)
			}
			if s.Scrollbar.Bottom != sb {
				t.Errorf("#s horizontal scrollbar is %v thick, want %v", s.Scrollbar.Bottom, sb)
			}
		})
	}
}

// TestUpdateScrollbarsAfterLayout_ScrollbarWiderThanTheBox pins Blink's
// auto scrollbars in a box narrower (or shorter) than a scrollbar: once
// one axis overflows and gets its scrollbar, the other axis's client size
// is the scrollport less the scrollbar's whole thickness, which is
// negative, so that axis gets a scrollbar too. HasHorizontalOverflow
// subtracts VerticalScrollbarWidth() from LayoutContentRect(
// kIncludeScrollbars).Width() without a floor (core/paint/
// paint_layer_scrollable_area.cc:1368-1383, HasVerticalOverflow :1385-1390
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 157: `width: 10px;
// height: 50px; overflow: auto` around a 3x200 child has clientWidth 0 and
// clientHeight 35 (50 less the horizontal scrollbar); the mirrored box has
// clientWidth 35 and clientHeight 0.
func TestUpdateScrollbarsAfterLayout_ScrollbarWiderThanTheBox(t *testing.T) {
	tests := []struct{ name, style, child string }{
		{"narrower than the vertical scrollbar", "width: 10px; height: 50px; overflow: auto", "width: 3px; height: 200px"},
		{"shorter than the horizontal scrollbar", "width: 50px; height: 10px; overflow: auto", "width: 200px; height: 3px"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body { margin: 0 }</style>
<div id="s" style="`+tt.style+`"><div style="`+tt.child+`"></div></div>`)
			s := findBoxByID(root, "s")
			if s == nil {
				t.Fatal("missing #s")
			}
			if !s.HasHorizontalScrollbar || !s.HasVerticalScrollbar {
				t.Errorf("#s scrollbars: horizontal %v, vertical %v; want both", s.HasHorizontalScrollbar, s.HasVerticalScrollbar)
			}
		})
	}
}
