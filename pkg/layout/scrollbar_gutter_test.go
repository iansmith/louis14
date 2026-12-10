package layout

import (
	"testing"

	"louis14/pkg/css"
)

// TestScrollbarGutter_ReservesGutters pins scrollbar-gutter: a box whose
// block-direction scrollbar's overflow is auto, scroll or hidden reserves
// that scrollbar's gutter whether or not the scrollbar exists, on the
// scrollbar's side and, with both-edges, on the opposite side too
// (LayoutBox::HasScrollbarGutters / ComputeScrollbarsInternal,
// core/layout/layout_box.cc:1551-1575, :1577-1630 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The gutter is for the
// vertical scrollbar in a horizontal writing mode and for the horizontal
// one in a vertical writing mode; the other scrollbar is reserved only
// while it exists. The value is `auto | stable && both-edges?`
// (ScrollbarGutter::ParseSingleValue, core/css/properties/longhands/
// longhands_custom.cc:8938-8977, same SHA).
func TestScrollbarGutter_ReservesGutters(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	tests := []struct {
		name  string
		style string
		want  css.BoxEdge
	}{
		{"stable, hidden", "overflow-y: hidden; scrollbar-gutter: stable", css.BoxEdge{Right: sb}},
		{"stable, auto fitting", "overflow-y: auto; scrollbar-gutter: stable", css.BoxEdge{Right: sb}},
		{"stable, auto overflowing", "overflow-y: auto; height: 20px; scrollbar-gutter: stable", css.BoxEdge{Right: sb}},
		{"stable, scroll", "overflow-y: scroll; scrollbar-gutter: stable", css.BoxEdge{Right: sb}},
		{"both edges, hidden", "overflow-y: hidden; scrollbar-gutter: stable both-edges", css.BoxEdge{Left: sb, Right: sb}},
		{"both edges, either order", "overflow-y: hidden; scrollbar-gutter: both-edges stable", css.BoxEdge{Left: sb, Right: sb}},
		{"both edges, auto overflowing", "overflow-y: auto; height: 20px; scrollbar-gutter: stable both-edges", css.BoxEdge{Left: sb, Right: sb}},
		{"rtl stable", "overflow-y: hidden; direction: rtl; scrollbar-gutter: stable", css.BoxEdge{Left: sb}},
		{"rtl both edges", "overflow-y: scroll; direction: rtl; scrollbar-gutter: stable both-edges", css.BoxEdge{Left: sb, Right: sb}},
		{"gutter auto reserves nothing", "overflow-y: hidden; scrollbar-gutter: auto", css.BoxEdge{}},
		{"both-edges alone is invalid", "overflow-y: hidden; scrollbar-gutter: both-edges", css.BoxEdge{}},
		{"visible overflow has no gutter", "scrollbar-gutter: stable", css.BoxEdge{}},
		{"clip has no gutter", "overflow: clip; scrollbar-gutter: stable both-edges", css.BoxEdge{}},
		{"scrollbar-width none", "overflow-y: hidden; scrollbar-width: none; scrollbar-gutter: stable", css.BoxEdge{}},
		{"scrollbar-width thin", "overflow-y: hidden; scrollbar-width: thin; scrollbar-gutter: stable", css.BoxEdge{Right: 10}},
		{"horizontal scrollbar gets no gutter in a horizontal writing mode",
			"overflow-x: scroll; scrollbar-gutter: stable both-edges", css.BoxEdge{Left: sb, Right: sb, Bottom: sb}},
		{"vertical-lr stable", "writing-mode: vertical-lr; overflow-x: hidden; scrollbar-gutter: stable", css.BoxEdge{Bottom: sb}},
		{"vertical-lr both edges", "writing-mode: vertical-lr; overflow-x: hidden; scrollbar-gutter: stable both-edges", css.BoxEdge{Top: sb, Bottom: sb}},
		{"vertical-rl both edges", "writing-mode: vertical-rl; overflow-x: scroll; scrollbar-gutter: stable both-edges", css.BoxEdge{Top: sb, Bottom: sb}},
		{"vertical scrollbar gets no gutter in a vertical writing mode",
			"writing-mode: vertical-rl; overflow-y: scroll; scrollbar-gutter: stable both-edges", css.BoxEdge{Top: sb, Bottom: sb, Right: sb}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body { margin: 0 }</style>
<div id="s" style="width: 100px; height: 100px; `+tt.style+`"><div id="c" style="width: 100%; height: 50px"></div></div>`)
			s, c := findBoxByID(root, "s"), findBoxByID(root, "c")
			if s == nil || c == nil {
				t.Fatal("missing #s or #c")
			}
			if s.Scrollbar != tt.want {
				t.Errorf("#s scrollbar = %+v, want %+v", s.Scrollbar, tt.want)
			}
			if s.Width != 100 {
				t.Errorf("#s width = %v, want 100 (the gutter is inside the box)", s.Width)
			}
			if want := 100 - tt.want.Left - tt.want.Right; c.Width != want {
				t.Errorf("#c width = %v, want %v (the gutters narrow the content box)", c.Width, want)
			}
			if want := s.X + tt.want.Left; c.X != want {
				t.Errorf("#c x = %v, want %v (after the left gutter)", c.X, want)
			}
			if want := s.Y + tt.want.Top; c.Y != want {
				t.Errorf("#c y = %v, want %v (below the top gutter)", c.Y, want)
			}
		})
	}
}

// TestScrollbarGutter_ViewportDefiningElementHasNone pins that the element
// whose overflow propagates to the viewport reserves no gutter of its own
// (GetNode() != GetDocument().ViewportDefiningElement() in LayoutBox::
// HasScrollbarGutters, core/layout/layout_box.cc:1562-1573;
// Document::ViewportDefiningElement, core/dom/document.cc:4147-4180 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the first <body> under a root
// with visible overflow, else the root. A <body> that does not define the
// viewport is an ordinary box.
func TestScrollbarGutter_ViewportDefiningElementHasNone(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	tests := []struct {
		name               string
		htmlStyle, bodyCSS string
		wantRoot, wantBody css.BoxEdge
	}{
		{"body defines the viewport", "", "overflow-y: hidden; scrollbar-gutter: stable", css.BoxEdge{}, css.BoxEdge{}},
		{"root defines the viewport", "overflow-y: hidden; scrollbar-gutter: stable",
			"overflow-y: hidden; scrollbar-gutter: stable", css.BoxEdge{}, css.BoxEdge{Right: sb}},
		{"a contained body does not define the viewport", "",
			"contain: paint; overflow-y: hidden; scrollbar-gutter: stable both-edges", css.BoxEdge{}, css.BoxEdge{Left: sb, Right: sb}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><html style="`+tt.htmlStyle+`"><body id="b" style="margin: 0; `+tt.bodyCSS+`"><div style="height: 10px"></div></body></html>`)
			body := findBoxByID(root, "b")
			if body == nil {
				t.Fatal("missing body")
			}
			if root.Scrollbar != tt.wantRoot {
				t.Errorf("root scrollbar = %+v, want %+v", root.Scrollbar, tt.wantRoot)
			}
			if body.Scrollbar != tt.wantBody {
				t.Errorf("body scrollbar = %+v, want %+v", body.Scrollbar, tt.wantBody)
			}
		})
	}
}

// TestScrollbarGutter_ContributesToIntrinsicSize pins that the gutter is
// part of the box's intrinsic size, like a scrollbar
// (ComputeScrollbarsForNonAnonymous, core/layout/length_utils.cc:1543-1549
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the inline size of a
// horizontal box, the block-direction-scrollbar side of a vertical one.
// The css-overflow cases overflow-auto-scrollbar-gutter-intrinsic-001/002.
func TestScrollbarGutter_ContributesToIntrinsicSize(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	// Neither content overflows its box, so no auto scrollbar exists.
	const wide, tall = "width: 100px; height: 10px", "width: 10px; height: 100px"
	tests := []struct {
		name, style, content  string
		wantWidth, wantHeight float64
	}{
		{"horizontal-tb", "height: 50px", wide, 100 + sb, 50},
		{"horizontal-tb both edges", "height: 50px; scrollbar-gutter: stable both-edges", wide, 100 + 2*sb, 50},
		{"vertical-lr", "writing-mode: vertical-lr; width: 50px", tall, 50, 100 + sb},
		{"vertical-rl both edges", "writing-mode: vertical-rl; width: 50px; scrollbar-gutter: stable both-edges", tall, 50, 100 + 2*sb},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body { margin: 0 }</style>
<div id="f" style="float: left"><div id="s" style="overflow: auto; scrollbar-gutter: stable; `+tt.style+`"><div style="`+tt.content+`"></div></div></div>`)
			f, s := findBoxByID(root, "f"), findBoxByID(root, "s")
			if f == nil || s == nil {
				t.Fatal("missing #f or #s")
			}
			if s.Width != tt.wantWidth || s.Height != tt.wantHeight {
				t.Errorf("#s is %vx%v, want %vx%v", s.Width, s.Height, tt.wantWidth, tt.wantHeight)
			}
			if f.Width != tt.wantWidth {
				t.Errorf("#f width = %v, want %v (shrink-to-fit around the gutter)", f.Width, tt.wantWidth)
			}
		})
	}
}

// TestScrollbarGutter_OverflowIsJudgedAgainstTheGutter pins that an empty
// gutter counts as room when deciding the other axis's auto scrollbar:
// HasVerticalOverflow compares the scroll height with the box less its
// border and the existing horizontal scrollbar, not less the gutter
// (PaintLayerScrollableArea::HasHorizontalOverflow / HasVerticalOverflow,
// core/paint/paint_layer_scrollable_area.cc:1368-1389 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A vertical-lr box with a
// bottom gutter and content 90px tall in its 100px height gets no vertical
// scrollbar although the content is taller than the 83px left above the
// gutter; 110px of content does overflow.
func TestScrollbarGutter_OverflowIsJudgedAgainstTheGutter(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	for _, tc := range []struct {
		name          string
		contentHeight string
		want          css.BoxEdge
	}{
		{"content reaches into the gutter", "90px", css.BoxEdge{Bottom: sb}},
		{"content overflows the box", "110px", css.BoxEdge{Bottom: sb, Right: sb}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body { margin: 0 }</style>
<div id="s" style="writing-mode: vertical-lr; width: 100px; height: 100px; overflow: auto; scrollbar-gutter: stable"><div style="width: 10px; height: `+tc.contentHeight+`"></div></div>`)
			s := findBoxByID(root, "s")
			if s == nil {
				t.Fatal("missing #s")
			}
			if s.Scrollbar != tc.want {
				t.Errorf("#s scrollbar = %+v, want %+v", s.Scrollbar, tc.want)
			}
		})
	}
}

// TestScrollbarGutter_AutoScrollbarsDoNotDependOnLayoutPasses pins that a
// box's overflow:auto scrollbars come out the same however many times its
// container lays it out. The box's content (90x200) overflows its 100px
// height, so the vertical scrollbar appears, in the gutter already
// reserved for it: no scrollbar edge changes and nothing is laid out again
// (BlockNode::Layout compares scrollbars_before/after, core/layout/
// block_node.cc:552-644). With that scrollbar the content is wider than
// the 83px beside it, which HasHorizontalOverflow (core/paint/
// paint_layer_scrollable_area.cc:1368-1383) only sees on the box's next
// UpdateAfterLayout (:1021-1075 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a flex item or a table cell,
// laid out twice, got the horizontal scrollbar and a block, float, grid
// item or abspos box, laid out once, did not. Each must end where Blink's
// rule settles: both scrollbars.
func TestScrollbarGutter_AutoScrollbarsDoNotDependOnLayoutPasses(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	const box = `<div id="s" style="width: 100px; height: 100px; overflow: auto; scrollbar-gutter: stable"><div style="width: 90px; height: 200px"></div></div>`
	for _, tc := range []struct{ name, open, close string }{
		{"block", "", ""},
		{"float", `<div style="float: left">`, `</div>`},
		{"abspos", `<div style="position: absolute">`, `</div>`},
		{"grid item", `<div style="display: grid">`, `</div>`},
		{"flex item", `<div style="display: flex">`, `</div>`},
		{"table cell", `<table><tr><td>`, `</td></tr></table>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body { margin: 0 }</style>`+tc.open+box+tc.close)
			s := findBoxByID(root, "s")
			if s == nil {
				t.Fatal("missing #s")
			}
			if !s.HasHorizontalScrollbar || !s.HasVerticalScrollbar {
				t.Errorf("#s scrollbars: horizontal %v, vertical %v, want both", s.HasHorizontalScrollbar, s.HasVerticalScrollbar)
			}
			if want := (css.BoxEdge{Right: sb, Bottom: sb}); s.Scrollbar != want {
				t.Errorf("#s scrollbar = %+v, want %+v", s.Scrollbar, want)
			}
		})
	}
}

// TestScrollbarGutter_FragmentedContainingBlockAsksTheNode pins that the
// containing block an out-of-flow box gets in a fragmentation context
// (OutOfFlowLayoutPart::GetContainingBlockInfo, core/layout/
// out_of_flow_layout_part.cc:842-899 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) reserves the scrollbars its
// box was laid out with, not the ones its style alone suggests: a <body>
// that defines the viewport has `overflow-y: hidden; scrollbar-gutter:
// stable` in its style and no gutter (LayoutBox::HasScrollbarGutters,
// core/layout/layout_box.cc:1562-1573), so its padding box is its whole
// inline size.
func TestScrollbarGutter_FragmentedContainingBlockAsksTheNode(t *testing.T) {
	root := layoutRootTestHTML(t, `<!DOCTYPE html><body id="b" style="margin: 0; position: relative; overflow-y: hidden; scrollbar-gutter: stable"><div style="height: 10px"></div></body>`)
	body := findBoxByID(root, "b")
	if body == nil || body.LayoutNode == nil || len(body.LayoutNode.GetLayoutResults()) == 0 {
		t.Fatal("missing body or its layout result")
	}
	if body.Scrollbar != (css.BoxEdge{}) {
		t.Fatalf("body scrollbar = %+v, want none: it defines the viewport", body.Scrollbar)
	}
	p := &fragmentationContextOOFPart{}
	p.containingBlockWDM = NewWritingDirectionMode(body.Style)
	info, ok := p.GetContainingBlockInfo(LogicalOofNodeForFragmentation{
		ContainingBlock: LogicalOofContainingBlock{Fragment: body.LayoutNode.GetLayoutResults()[0].Fragment},
	})
	if !ok {
		t.Fatal("no containing block info for the body's fragment")
	}
	if info.size.InlineSize != body.Width {
		t.Errorf("containing block inline size = %v, want %v (the body reserves no gutter)", info.size.InlineSize, body.Width)
	}
}
