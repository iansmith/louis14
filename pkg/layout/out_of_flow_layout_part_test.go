package layout

import (
	"strings"
	"testing"
)

// chrome152 labels expected values probed with getClientRects in Chrome 152
// (the Claude desktop app's browser pane, Chrome/152.0.7977.167).
const chrome152 = "Chrome 152 getClientRects"

// TestFixedContainerFlexGridTable pins flex, grid and table containers as
// containing blocks of their fixed-position descendants when they are fixed
// containers (here: a transform). Blink derives IsFixedContainer from style
// for every box kind (LayoutObject::ComputeIsFixedContainer,
// layout_object.cc:1849-1900 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// and the OutOfFlowLayoutPart every container runs reads it
// (out_of_flow_layout_part.cc:542-545; IsContainingBlockForCandidate,
// :2746-2791 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). `f`
// (top:10px; left:5px) is placed against the container's padding box at
// (30,20), so at (35,30); against the viewport it would be at (5,10).
func TestFixedContainerFlexGridTable(t *testing.T) {
	for _, display := range []string{"flex", "grid", "table"} {
		t.Run(display, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0"><div style="height:20px"></div>`+
				`<div style="display:`+display+`;width:100px;height:100px;margin-left:30px;transform:translateX(0)">`+
				`<div id=f style="position:fixed;top:10px;left:5px;width:10px;height:10px"></div></div>`)
			checkRectsFrom(t, got, map[string][]fragRect{
				"f": {{35, 30, 10, 10}},
			}, chrome152)
		})
	}
}

// TestOOFStaticPositionCarriesChildRelativeOffset pins the static position of
// a fixed-position box that escapes a position:relative flex item, grid
// item, table cell and inline-block: the containers propagate their
// children's out-of-flow descendants as they add them, shifting the static
// position by the child's offset, border+padding and relative offset
// (FragmentBuilder::PropagateFromFragment → PropagateOOFPositionedInfo,
// fragment_builder.cc:357-405, :762 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The relpos child (top:10px;
// left:7px; padding:3px) sits at the origin, so `f` is at (10,13); in the
// table cell (vertical-align:middle, 50px tall, no in-flow content) the
// content box is moved down by 25px (BoxFragmentBuilder::
// MoveChildrenInDirection moves the candidates, box_fragment_builder.cc:
// 450-457), so `f` is at (10,38).
func TestOOFStaticPositionCarriesChildRelativeOffset(t *testing.T) {
	const rel = `position:relative;top:10px;left:7px;width:50px;height:50px;padding:3px`
	const f = `<div id=f style="position:fixed;width:5px;height:5px"></div>`
	for _, tc := range []struct {
		name, body string
		want       fragRect
	}{
		{"flex", `<div style="display:flex"><div style="` + rel + `">` + f + `</div></div>`, fragRect{10, 13, 5, 5}},
		{"grid", `<div style="display:grid"><div style="` + rel + `">` + f + `</div></div>`, fragRect{10, 13, 5, 5}},
		{"table-cell", `<table style="border-spacing:0"><tr><td style="` + rel + `">` + f + `</td></tr></table>`, fragRect{10, 38, 5, 5}},
		{"inline-block", `<div><span style="display:inline-block;` + rel + `">` + f + `</span></div>`, fragRect{10, 13, 5, 5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0;font-size:0">`+tc.body)
			checkRectsFrom(t, got, map[string][]fragRect{"f": {tc.want}}, chrome152)
		})
	}
}

// TestPositionedFlexInMulticolDefersAbspos pins a position:relative flex
// container inside a multicol as the containing block of its abspos, which
// it defers to the multicol (should_add_outer_fragmentainer_children_,
// out_of_flow_layout_part.cc:546-548, :1190-1203 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) through its fragment's
// fragmentainer descendants: top:120px in 100px columns puts `a` 20px into
// column 2, at (100,20). Guard for the flex FragmentedOofData path (LOU-519).
func TestPositionedFlexInMulticolDefersAbspos(t *testing.T) {
	got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0"><div style="`+oofProbeMulticol+`width:200px;height:100px">`+
		`<div style="display:flex;position:relative;height:150px">`+
		`<div id=a style="position:absolute;top:120px;left:0;width:10px;height:10px"></div></div></div>`)
	checkRectsFrom(t, got, map[string][]fragRect{"a": {{100, 20, 10, 10}}}, chrome152)
}

// fixedContainerInMulticolProbe is a multicol (2 x 100px columns at (30,20))
// holding a transformed block `t`, a fixed container that breaks into both
// columns. inner is placed in t after a 120px block, so in t's second
// fragment.
func fixedContainerInMulticolProbe(inner string) string {
	return `<!DOCTYPE html><body style="margin:0;font-size:0"><div style="height:20px"></div>` +
		`<div style="` + oofProbeMulticol + `width:200px;height:100px;margin-left:30px">` +
		`<div id=t style="transform:translateX(0);padding-top:4px"><div style="height:120px"></div>` + inner + `</div></div>`
}

// fixedInAbs is an abspos holding a fixed box with insets (`fx`, top:110px
// against t's stitched padding box: 10px into column 2) and one at its
// static position (`fs`).
const fixedInAbs = `<div id=abs style="position:absolute;width:20px;height:20px">` +
	`<div id=fx style="position:fixed;top:110px;left:5px;width:10px;height:10px"></div>` +
	`<div id=fs style="position:fixed;width:10px;height:10px"></div></div>`

// TestFixedContainerInsideFragmentationContext pins the fixedpos containing
// block of a fixed box inside a fragmentainer descendant: the fixed
// container `t` inside the multicol, found while the abspos's fragmentainer
// descendant data propagates out of it (FragmentBuilder::
// AdjustFixedposContainerInfo, fragment_builder.cc:1108-1143; the fixedpos
// branch of PropagateOOFPositionedInfo, :783-816; LayoutOOFsInFragmentainer
// passing it on, out_of_flow_layout_part.cc:3057-3087 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). `fx` is laid out against t's
// stitched padding box, in column 2; louis14 put it against the viewport.
func TestFixedContainerInsideFragmentationContext(t *testing.T) {
	got := oofPageRects(t, fixedContainerInMulticolProbe(
		`<div id=rel style="position:relative;height:40px"><div style="height:30px"></div>`+
			`<div style="position:absolute;top:10px;width:20px;height:20px">`+
			`<div id=fx style="position:fixed;top:110px;left:5px;width:10px;height:10px"></div>`+
			`<div id=fs style="position:fixed;width:10px;height:10px"></div></div></div>`))
	checkRectsFrom(t, got, map[string][]fragRect{
		"fx": {{135, 30, 10, 10}},
		"fs": {{130, 54, 10, 10}},
	}, chrome152)
}

// TestFixedContainerBetweenNestedMulticols pins the fixedpos containing
// block of a fixed box inside an inner multicol's pending OOF when the fixed
// container `t` is inside the outer multicol but outside the inner one: the
// pending multicol entry records t as its fixedpos containing block as it
// propagates out of t, with the multicol offset kept relative to t and made
// stitched by AdjustFixedposContainingBlockForInnerMulticols
// (fragment_builder.cc:842-917, :1108-1143; box_fragment_builder.cc:823-845),
// and TransferOutOfFlowCandidates makes the fixed a fragmentainer descendant
// contained by t (fragment_builder.cc:682-710 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFixedContainerBetweenNestedMulticols(t *testing.T) {
	got := oofPageRects(t, fixedContainerInMulticolProbe(
		`<div style="`+oofProbeMulticol+`width:100px;height:60px">`+
			`<div id=rel style="position:relative"><div style="height:30px"></div>`+fixedInAbs+`</div></div>`))
	checkRectsFrom(t, got, map[string][]fragRect{
		"abs": {{130, 74, 20, 20}},
		"fx":  {{135, 30, 10, 10}},
		"fs":  {{130, 74, 10, 10}},
	}, chrome152)
}

// TestContainedOOFContainingBlockIsPaddingBox pins the padding box as the
// containing block of the out-of-flow boxes a positioned multicol and table
// contain (Blink's default_containing_block_, out_of_flow_layout_part.cc:
// 562-596 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): top:0;left:0 lands
// inside the 5px border, not inside the 10px padding.
func TestContainedOOFContainingBlockIsPaddingBox(t *testing.T) {
	const box = `position:relative;padding:10px;border:5px solid;width:100px;height:50px;`
	const oofs = `<div id=s style="position:absolute;top:0;left:0;width:6px;height:6px"></div>` +
		`<div id=e style="position:absolute;bottom:0;right:0;width:6px;height:6px"></div>`
	for _, tc := range []struct {
		name, body string
		want       map[string][]fragRect
	}{
		{"multicol", `<div style="columns:2;column-fill:auto;` + box + `">` + oofs + `</div>`,
			map[string][]fragRect{"s": {{5, 5, 6, 6}}, "e": {{119, 69, 6, 6}}}},
		{"table", `<table style="border-spacing:0;` + box + `"><tr><td>` + oofs + `</td></tr></table>`,
			map[string][]fragRect{"s": {{5, 5, 6, 6}}, "e": {{89, 39, 6, 6}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0;font-size:0">`+tc.body)
			checkRectsFrom(t, got, tc.want, chrome152)
		})
	}
}

// TestGridAreaContainingBlock pins a positioned grid's out-of-flow
// children: one placed within a grid area is contained by the area, the
// padding edge standing in for an auto line (GetContainingBlockInfo,
// out_of_flow_layout_part.cc:798-834, :902-906;
// GridLayoutAlgorithm::ComputeOutOfFlowItemContainingRect,
// grid/grid_layout_algorithm.cc:2742-2791), and the static position is the
// area's start, the padding box's when not placed (PlaceOutOfFlowItems,
// :2602-2681, all @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The grid is
// at (0,0) with a 5px border and 10px padding; columns 30px 40px, rows 20px
// 50px.
func TestGridAreaContainingBlock(t *testing.T) {
	got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0;font-size:0">`+
		`<div style="display:grid;position:relative;padding:10px;border:5px solid;width:100px;height:100px;grid-template-columns:30px 40px;grid-template-rows:20px 50px">`+
		`<div id=a style="position:absolute;width:6px;height:6px"></div>`+
		`<div id=b style="position:absolute;grid-column:2;grid-row:2;top:0;left:0;width:100%;height:4px"></div>`+
		`<div id=c style="position:absolute;grid-column:2/3;right:0;width:10px;height:10px"></div>`+
		`<div id=d style="position:absolute;top:0;left:0;width:7px;height:7px"></div>`+
		`<div id=e style="position:absolute;grid-column:2;grid-row:2;width:8px;height:8px"></div>`+
		`<div id=f style="position:absolute;grid-row:1/3;bottom:0;left:0;width:5px;height:50%"></div>`+
		`</div>`)
	checkRectsFrom(t, got, map[string][]fragRect{
		"a": {{5, 5, 6, 6}},
		"b": {{45, 35, 80, 4}},
		"c": {{75, 5, 10, 10}},
		"d": {{5, 5, 7, 7}},
		"e": {{45, 35, 8, 8}},
		"f": {{5, 50, 5, 35}},
	}, chrome152)
}

// TestRootOutOfFlowLayoutPartContentSize pins the content size the root's
// OutOfFlowLayoutPart finds inline containing blocks' line boxes in: the
// root's own content box, not the viewport its containing block is.
func TestRootOutOfFlowLayoutPartContentSize(t *testing.T) {
	ctx := &LayoutContext{ViewportWidth: 800, ViewportHeight: 600}
	wdm := WritingDirectionMode{WM: WritingModeHorizontalTB, Dir: DirectionLTR}
	space := ConstraintSpace{WritingDirection: wdm, IsRootElement: true}
	padding := LogicalEdges{InlineStart: 5, InlineEnd: 5, BlockStart: 2, BlockEnd: 2}
	p := NewOutOfFlowLayoutPart(ctx, NewBoxFragmentBuilder(wdm), space, LogicalSize{InlineSize: 310, BlockSize: 204}, padding, 0)
	if want := (LogicalSize{InlineSize: 300, BlockSize: 200}); p.contentSize != want {
		t.Errorf("content size = %v, want %v (the root's content box)", p.contentSize, want)
	}
	if want := (LogicalSize{InlineSize: 800, BlockSize: 600}); p.containingBlockSize != want {
		t.Errorf("containing block size = %v, want the viewport %v", p.containingBlockSize, want)
	}
}

// TestOOFStaticPositionWithPercentagePadding pins the border+padding a
// propagated static position moves past to the laid-out child's, so
// percentage padding counts: Blink's static positions are relative to the
// border box and PropagateOOFPositionedInfo adds the child's offset
// (fragment_builder.cc:762 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and
// louis14's content-box static positions add the fragment's own border and
// padding. A flex item with padding:10% of 200px puts `f` at (20,20); a
// block with padding 5% 0 0 10% of 300px, after the 90px flex container,
// puts `g` at (30,105).
func TestOOFStaticPositionWithPercentagePadding(t *testing.T) {
	got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0;font-size:0">`+
		`<div style="display:flex;width:200px"><div style="padding:10%;width:50px;height:50px">`+
		`<div id=f style="position:fixed;width:5px;height:5px"></div></div></div>`+
		`<div style="width:300px"><div style="padding:5% 0 0 10%;height:20px">`+
		`<div id=g style="position:fixed;width:5px;height:5px"></div></div></div>`)
	checkRectsFrom(t, got, map[string][]fragRect{
		"f": {{20, 20, 5, 5}},
		"g": {{30, 105, 5, 5}},
	}, chrome152)
}

// chrome157 labels expected values probed with getBoundingClientRect in
// headless Chrome 157 (157.0.8103.52).
const chrome157 = "Chrome 157 getBoundingClientRect"

// TestOOFStaticPositionAlignment pins a block-level out-of-flow box with
// auto insets at its static position, aligned by its justify-self (auto: the
// parent's justify-items; normal: start) within a zero-thickness line
// across the parent's content box, and by its align-self (align-items does
// not apply in block layout) against a zero-height line, so end puts the
// whole box above its static block position. Blink sets the static
// position's edges from them (InlineStaticPositionEdge /
// BlockStaticPositionEdge, block_layout_algorithm_utils.cc:236-326, in
// BlockLayoutAlgorithm::HandleOutOfFlowPositioned,
// block_layout_algorithm.cc:1688-1716 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). `a` (20x20) is the only child
// of a 75x50 block with a 5px border at the top-left of the 1px-bordered
// positioned container, so its static point is (6,6).
func TestOOFStaticPositionAlignment(t *testing.T) {
	for _, tc := range []struct {
		name, abs, parent string
		want              fragRect
	}{
		{"start", "justify-self:start", "", fragRect{6, 6, 20, 20}},
		{"center", "justify-self:center", "", fragRect{33.5, 6, 20, 20}},
		{"end", "justify-self:end", "", fragRect{61, 6, 20, 20}},
		{"auto, justify-items:end", "", "justify-items:end", fragRect{61, 6, 20, 20}},
		{"auto, justify-items:center", "", "justify-items:center", fragRect{33.5, 6, 20, 20}},
		{"align-self:end", "align-self:end", "", fragRect{6, -14, 20, 20}},
		{"align-self:center", "align-self:center", "", fragRect{6, -4, 20, 20}},
		{"self-end, vertical-rl", "justify-self:self-end;writing-mode:vertical-rl", "", fragRect{6, 6, 20, 20}},
		{"self-end, rtl", "justify-self:self-end;direction:rtl", "", fragRect{6, 6, 20, 20}},
		{"left", "justify-self:left", "", fragRect{6, 6, 20, 20}},
		{"right, rtl parent", "justify-self:right", "direction:rtl", fragRect{6, 6, 20, 20}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
				`<div style="position:relative;width:100px;height:100px;border:1px solid">`+
				`<div style="width:75px;height:50px;border:5px solid;`+tc.parent+`">`+
				`<div id=a style="position:absolute;width:20px;height:20px;`+tc.abs+`"></div></div></div>`)
			checkRectsFrom(t, got, map[string][]fragRect{"a": {tc.want}}, chrome157)
		})
	}
}

// TestOOFInsetAlignment pins an out-of-flow box whose insets are both set
// in an axis: it is aligned within its inset-modified containing block by
// justify-self (the containing block's inline axis, even for an orthogonal
// box) and align-self. Self-start / self-end take the box's own edges,
// left / right the containing block's direction, and an overflowing box
// (end, safe end or center) is shifted back to the containing block's
// start. Mirrors GetAlignmentInsetBias (absolute_utils.cc:51-104) and
// ComputeAlignment (:495-542), as ComputeUnclampedIMCB (:196) and
// ComputeInsets (:326) use them @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
// `a` (20x20, inset:0) is in a 100x100 positioned container with a 1px
// border.
func TestOOFInsetAlignment(t *testing.T) {
	for _, tc := range []struct {
		name, abs, container string
		want                 fragRect
	}{
		{"start", "justify-self:start", "", fragRect{1, 1, 20, 20}},
		{"center", "justify-self:center", "", fragRect{41, 1, 20, 20}},
		{"end", "justify-self:end", "", fragRect{81, 1, 20, 20}},
		{"align-self:center", "align-self:center", "", fragRect{1, 41, 20, 20}},
		{"align-self:end", "align-self:end", "", fragRect{1, 81, 20, 20}},
		{"end, vertical-rl box", "justify-self:end;writing-mode:vertical-rl", "", fragRect{81, 1, 20, 20}},
		{"align-self:end, vertical-rl box", "align-self:end;writing-mode:vertical-rl", "", fragRect{1, 81, 20, 20}},
		{"self-end, rtl box", "justify-self:self-end;direction:rtl", "", fragRect{1, 1, 20, 20}},
		{"self-end, vertical-rl box", "justify-self:self-end;writing-mode:vertical-rl", "", fragRect{1, 1, 20, 20}},
		{"left", "justify-self:left", "", fragRect{1, 1, 20, 20}},
		{"right, rtl container", "justify-self:right", "direction:rtl", fragRect{81, 1, 20, 20}},
		{"end, overflowing", "justify-self:end;width:150px", "", fragRect{1, 1, 150, 20}},
		{"safe end, overflowing", "justify-self:safe end;width:150px", "", fragRect{1, 1, 150, 20}},
		{"center, overflowing", "justify-self:center;width:150px", "", fragRect{1, 1, 150, 20}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
				`<div style="position:relative;width:100px;height:100px;border:1px solid;`+tc.container+`">`+
				`<div id=a style="position:absolute;inset:0;width:20px;height:20px;`+tc.abs+`"></div></div>`)
			checkRectsFrom(t, got, map[string][]fragRect{"a": {tc.want}}, chrome157)
		})
	}
}

// TestOOFInlineStaticPositionAlignment pins an out-of-flow box in a line
// (here after "XX ", in a 25px-tall line of 10px Ahem) at its static
// position aligned by its justify-self within a zero-thickness line in the
// inline direction (a block-level box sits on the next line, at the line's
// start) and by its align-self within the line box's block extent: a center
// or end block edge moves its static point to the line box's middle or end.
// justify-items / align-items do not apply in inline layout. Self-start /
// self-end resolve against the box's line item's container direction: for
// a block-level box its block container's, for an inline-level box the
// direction of its own bidi level, not the `direction` of the inline
// element around it (span: an RTL <span> around an LTR box). Blink sets the
// edges in FragmentBuilder::AddOutOfFlowInlineChildCandidate
// (fragment_builder.cc:545-585) from LogicalLineBuilder's OOF container
// direction (logical_line_builder.cc:312-322 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). `a` (20x20) is in a 100x100
// positioned container with a 1px border.
func TestOOFInlineStaticPositionAlignment(t *testing.T) {
	const rtlSpan = "direction:rtl"
	for _, tc := range []struct {
		name, abs, span string
		want            fragRect
	}{
		{"start", "", "", fragRect{1, 26, 20, 20}},
		{"justify-self:end", "justify-self:end", "", fragRect{-19, 26, 20, 20}},
		{"justify-self:center", "justify-self:center", "", fragRect{-9, 26, 20, 20}},
		{"align-self:end", "align-self:end", "", fragRect{1, 31, 20, 20}},
		{"align-self:center", "align-self:center", "", fragRect{1, 28.5, 20, 20}},
		{"self-end, rtl box", "justify-self:self-end;direction:rtl", "", fragRect{1, 26, 20, 20}},
		{"self-start, ltr box in an rtl span", "justify-self:self-start;direction:ltr", rtlSpan, fragRect{1, 26, 20, 20}},
		{"self-end, ltr box in an rtl span", "justify-self:self-end;direction:ltr", rtlSpan, fragRect{-19, 26, 20, 20}},
		{"inline-level self-start, ltr box in an rtl span", "display:inline-block;justify-self:self-start;direction:ltr", rtlSpan, fragRect{21, 1, 20, 20}},
		{"inline-level self-end, ltr box in an rtl span", "display:inline-block;justify-self:self-end;direction:ltr", rtlSpan, fragRect{1, 1, 20, 20}},
		{"align-self:end, inline-level", "align-self:end;display:inline-block", "", fragRect{21, 6, 20, 20}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
				`<div style="position:relative;width:100px;height:100px;border:1px solid">`+
				`<span style="font:10px/25px Ahem;`+tc.span+`">XX <div id=a style="position:absolute;width:20px;height:20px;`+tc.abs+`"></div><br>XX</span></div>`)
			checkRectsFrom(t, got, map[string][]fragRect{"a": {tc.want}}, chrome157)
		})
	}
}

// TestOOFGridStaticPositionAlignment pins an out-of-flow child of a grid
// that is its containing block at its static position aligned within its
// grid area (the padding box when not placed) by justify-self / align-self,
// auto taking the grid's justify-items / align-items, auto margins not
// applying, in each axis with auto insets. Blink moves the static position
// to the area's middle or end (AlignmentOffsetForOutOfFlow,
// grid/grid_layout_utils.cc:466-503, in GridLayoutAlgorithm::
// PlaceOutOfFlowItems, grid/grid_layout_algorithm.cc:2602-2681 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). `a` (20x20) is in a
// 100x100 positioned grid with a 1px border.
func TestOOFGridStaticPositionAlignment(t *testing.T) {
	for _, tc := range []struct {
		name, grid, abs string
		want            fragRect
	}{
		{"items center", "justify-items:center;align-items:center", "", fragRect{41, 41, 20, 20}},
		{"self end", "", "justify-self:end;align-self:end", fragRect{81, 81, 20, 20}},
		{"inline insets set", "justify-items:center;align-items:center", "left:0;right:0", fragRect{1, 41, 20, 20}},
		{"block insets set", "justify-items:center;align-items:center", "top:0;bottom:0", fragRect{41, 1, 20, 20}},
		{"in an area", "grid-template-columns:40px 60px;grid-template-rows:30px 70px", "grid-column:2;grid-row:2;justify-self:center;align-self:end", fragRect{61, 81, 20, 20}},
		{"auto margins ignored", "justify-items:center", "margin-left:auto", fragRect{41, 1, 20, 20}},
		{"self-end, rtl box", "", "justify-self:self-end;direction:rtl", fragRect{1, 1, 20, 20}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
				`<div style="display:grid;position:relative;width:100px;height:100px;border:1px solid;`+tc.grid+`">`+
				`<div id=a style="position:absolute;width:20px;height:20px;`+tc.abs+`"></div></div>`)
			checkRectsFrom(t, got, map[string][]fragRect{"a": {tc.want}}, chrome157)
		})
	}
}

// TestOOFBlockLevelStaticPositionVisualOrder pins which line a block-level
// out-of-flow box in a line takes: the next one only when inline content
// precedes it in the line's visual order (after bidi reordering), walked
// from the line's start. In an RTL run inside an LTR line, a box after the
// run's text is visually before it, so it stays on the line. The box is
// resolved for bidi as a U+FFFC neutral, taking the run's level, and an
// undecorated inline box's open tag is not inline content
// (TestOOFBlockLevelAfterInlineBoxTags). Mirrors
// PlaceOutOfFlowObjects (inline/inline_layout_algorithm.cc:760-855),
// InlineNode::SegmentBidiRuns (inline/inline_node.cc:1361-1430) and
// LogicalLineItem::HasInFlowFragment (inline/logical_line_item.h:162-166 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). want is from Chrome headless.
func TestOOFBlockLevelStaticPositionVisualOrder(t *testing.T) {
	for _, tc := range []struct {
		name, span string
		want       fragRect
	}{
		{"rtl embedding", "direction:rtl;unicode-bidi:embed", fragRect{1, 1, 20, 20}},
		{"rtl isolate", "direction:rtl;unicode-bidi:isolate", fragRect{1, 1, 20, 20}},
		{"control: ltr", "", fragRect{1, 26, 20, 20}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0;font:10px/25px serif">`+
				`<div style="position:relative;width:200px;height:100px;border:1px solid">`+
				`<span style="`+tc.span+`">אבג <div id=a style="position:absolute;width:20px;height:20px"></div></span>X</div>`)
			checkRectsFrom(t, got, map[string][]fragRect{"a": {tc.want}}, chrome157)
		})
	}
}

// oofAhemPrefix starts a page whose .a boxes are 20x20 abspos, in Ahem.
const oofAhemPrefix = `<!DOCTYPE html><style>body{margin:0;font:10px/10px Ahem}` +
	`.a{position:absolute;width:20px;height:20px}</style>`

// An out-of-flow box alone in an RTL block's inline content is a U+FFFC
// neutral at the paragraph's base level, so its container direction is RTL
// and start aligns to the right even with no text (SegmentBidiRuns,
// inline_node.cc:1361-1430 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestOOFStaticPositionEmptyRTLParagraph(t *testing.T) {
	for _, tc := range []struct {
		name, box string
		x         float64
	}{
		{"inline-level start", `<span><span id=a class=a style="justify-self:start"></span></span>`, 180},
		{"inline-level LTR self-start", `<span><span id=a class=a style="justify-self:self-start;direction:ltr"></span></span>`, 180},
		{"block-level start", `<span><div id=a class=a style="justify-self:start"></div></span>`, 180},
		{"inline-level end", `<span><span id=a class=a style="justify-self:end"></span></span>`, 200},
		{"inline-level LTR self-end", `<span><span id=a class=a style="justify-self:self-end;direction:ltr"></span></span>`, 200},
		{"inline-level left", `<span><span id=a class=a style="justify-self:left"></span></span>`, 180},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, oofAhemPrefix+
				`<div dir=rtl style="position:relative;width:200px;height:50px">`+tc.box+`</div>`)
			checkRectsFrom(t, got, map[string][]fragRect{"a": {{tc.x, 0, 20, 20}}}, chrome157)
		})
	}
}

// Whether an inline box's tags count as content preceding a block-level
// out-of-flow box, which then takes its static position on the next line
// (PlaceOutOfFlowObjects' has_preceding_inline_level_content,
// inline_layout_algorithm.cc:760-855 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). From Chrome 157 headless.
func TestOOFBlockLevelAfterInlineBoxTags(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		y             float64
	}{
		{"inside an undecorated span", `<span><div id=a class=a></div></span>X`, 0},
		{"inside a span with start padding", `<span style="padding-left:5px"><div id=a class=a></div></span>X`, 10},
		{"inside a span with a start border", `<span style="border-left:1px solid"><div id=a class=a></div></span>X`, 10},
		{"inside a span with a start margin", `<span style="margin-left:5px"><div id=a class=a></div></span>X`, 10},
		{"inside a span with end padding", `<span style="padding-right:5px"><div id=a class=a></div></span>X`, 0},
		{"after an empty span", `<span></span><div id=a class=a></div>X`, 10},
		{"after a nested empty span", `<b><span></span></b><div id=a class=a></div>X`, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, oofAhemPrefix+
				`<div style="position:relative;width:200px;height:50px">`+tc.content+`</div>`)
			checkRectsFrom(t, got, map[string][]fragRect{"a": {{0, tc.y, 20, 20}}}, chrome157)
		})
	}
}

const chrome158 = "Chrome 158 getBoundingClientRect"

// An absolutely positioned box with both insets set fills the
// inset-modified containing block only under `normal` or `stretch` self
// alignment in that axis; any other position sizes it to fit its content
// (the auto_size_behavior lambda, out_of_flow_layout_part.cc:2458 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2588 @
// feb46ee808abee961e9321277b70b55697d3f8ad). `normal` keeps a table's or
// replaced element's own size and yields to an aspect ratio; a form control
// is not replaced for this and still fills. `a` has inset:0 in a 200x100
// containing block; where it needs content, it holds a 30x20 block.
func TestOOFAutoSizeFollowsSelfAlignment(t *testing.T) {
	const content = `<i style="display:block;width:30px;height:20px"></i>`
	div := func(style, inner string) string {
		return `<div id=a style="position:absolute;inset:0;` + style + `">` + inner + `</div>`
	}
	box := func(style string) string { return div(style, content) }
	empty := func(style string) string { return div(style, "") }
	canvas := func(style string) string {
		return `<canvas id=a width=40 height=10 style="position:absolute;inset:0;` + style + `"></canvas>`
	}
	const vertical = "writing-mode:vertical-rl;"
	// Eight inline-blocks: 400px of content on one line in a horizontal
	// box (wide) or in a vertical one (tall).
	items := func(size string) string {
		return strings.Repeat(`<i style="display:inline-block;`+size+`"></i>`, 8)
	}
	wide := func(style string) string { return div("font-size:0;"+style, items("width:50px;height:10px")) }
	tall := func(style string) string {
		return div("font-size:0;"+vertical+style, items("width:10px;height:50px"))
	}
	control := func(typ, style string) string {
		return `<input type=` + typ + ` id=a style="position:absolute;inset:0;` + style + `">`
	}
	checkbox := func(style string) string { return control("checkbox", "margin:0;"+style) }
	checkbox10 := func(style string) string { return control("checkbox", "margin:10px;"+style) }
	radio := func(style string) string { return control("radio", "margin:3px;"+style) }
	textarea := func(style string) string {
		return `<textarea id=a style="position:absolute;inset:0;margin:10px;width:auto;height:auto;aspect-ratio:4/1;` +
			style + `"></textarea>`
	}
	for _, tc := range []struct {
		name, child string
		want        fragRect
	}{
		{"normal", box(""), fragRect{0, 0, 200, 100}},
		{"align-self stretch", box("align-self:stretch"), fragRect{0, 0, 200, 100}},
		{"justify-self stretch", box("justify-self:stretch"), fragRect{0, 0, 200, 100}},
		{"align-self start", box("align-self:start"), fragRect{0, 0, 200, 20}},
		{"align-self self-start", box("align-self:self-start"), fragRect{0, 0, 200, 20}},
		{"align-self center", box("align-self:center"), fragRect{0, 40, 200, 20}},
		{"align-self end", box("align-self:end"), fragRect{0, 80, 200, 20}},
		{"align-self baseline", box("align-self:baseline"), fragRect{0, 0, 200, 20}},
		{"justify-self start", box("justify-self:start"), fragRect{0, 0, 30, 100}},
		{"justify-self center", box("justify-self:center"), fragRect{85, 0, 30, 100}},
		{"justify-self end", box("justify-self:end"), fragRect{170, 0, 30, 100}},
		{"justify-self left", box("justify-self:left"), fragRect{0, 0, 30, 100}},
		{"place-self center", box("place-self:center"), fragRect{85, 40, 30, 20}},
		{"justify-self start, auto margins", box("justify-self:start;margin:auto"), fragRect{85, 0, 30, 100}},
		{"vertical child, align-self start", box("writing-mode:vertical-rl;align-self:start"), fragRect{0, 0, 200, 20}},
		{"vertical child, justify-self start", box("writing-mode:vertical-rl;justify-self:start"), fragRect{0, 0, 30, 100}},
		{"ratio with min-content height", box("aspect-ratio:4/1;height:min-content"), fragRect{0, 0, 200, 50}},
		// The ratio rules run in the box's own axes.
		{"vertical ratio normal", empty("writing-mode:vertical-rl;aspect-ratio:4/1"), fragRect{0, 0, 400, 100}},
		{"vertical ratio justify-self stretch", empty("writing-mode:vertical-rl;aspect-ratio:4/1;justify-self:stretch"), fragRect{0, 0, 200, 50}},
		{"vertical ratio align-self stretch", empty("writing-mode:vertical-rl;aspect-ratio:4/1;align-self:stretch"), fragRect{0, 0, 400, 100}},
		{"vertical table stretch", box("writing-mode:vertical-rl;display:table;place-self:stretch"), fragRect{0, 0, 200, 100}},
		{"vertical replaced justify-self stretch", canvas("writing-mode:vertical-rl;justify-self:stretch"), fragRect{0, 0, 200, 50}},
		{"table normal", box("display:table"), fragRect{0, 0, 30, 20}},
		{"table stretch", box("display:table;place-self:stretch"), fragRect{0, 0, 200, 100}},
		{"replaced normal", canvas(""), fragRect{0, 0, 40, 10}},
		{"replaced align-self stretch", canvas("align-self:stretch"), fragRect{0, 0, 400, 100}},
		{"replaced justify-self stretch", canvas("justify-self:stretch"), fragRect{0, 0, 200, 50}},
		{"replaced stretch, max-width", canvas("place-self:stretch;max-width:100px"), fragRect{0, 0, 100, 100}},
		{"replaced stretch, margins", canvas("place-self:stretch;margin:5px"), fragRect{5, 5, 190, 90}},
		{"ratio normal", empty("aspect-ratio:4/1"), fragRect{0, 0, 200, 50}},
		{"ratio align-self stretch", empty("aspect-ratio:4/1;align-self:stretch"), fragRect{0, 0, 400, 100}},
		{"ratio justify-self stretch", empty("aspect-ratio:4/1;justify-self:stretch"), fragRect{0, 0, 200, 50}},
		{"ratio both stretch", empty("aspect-ratio:4/1;place-self:stretch"), fragRect{0, 0, 200, 100}},
		{"ratio with height", empty("aspect-ratio:4/1;height:40px"), fragRect{0, 0, 160, 40}},
		{"ratio with width", empty("aspect-ratio:4/1;width:40px"), fragRect{0, 0, 40, 10}},
		{"ratio with width, align-self stretch", empty("aspect-ratio:4/1;width:40px;align-self:stretch"), fragRect{0, 0, 40, 100}},
		{"form control normal", `<button id=a style="position:absolute;inset:0;border:0;padding:0"></button>`, fragRect{0, 0, 200, 100}},
		// An intrinsic keyword is not an auto size, so nothing stretches it.
		{"min-content width", box("width:min-content"), fragRect{0, 0, 30, 100}},
		{"max-content width", box("width:max-content"), fragRect{0, 0, 30, 100}},
		{"min-content width, margins", box("width:min-content;margin:10px"), fragRect{10, 10, 30, 80}},
		{"table stretch, min-content width", box("display:table;place-self:stretch;width:min-content"), fragRect{0, 0, 30, 100}},
		{"vertical min-content height", box("writing-mode:vertical-rl;height:min-content"), fragRect{0, 0, 200, 20}},
		// A stretched size leaves out the margins, beside a ratio too.
		{"ratio, min-content height, margins", box("aspect-ratio:4/1;height:min-content;margin:10px"), fragRect{10, 10, 180, 45}},
		// A ratio box that fits its content in one axis takes that size from
		// the other axis, stretched, within that axis's min and max.
		{"ratio justify-self start", empty("aspect-ratio:4/1;justify-self:start"), fragRect{0, 0, 400, 100}},
		{"ratio justify-self center, margins", empty("aspect-ratio:4/1;justify-self:center;margin:10px"), fragRect{10, 10, 320, 80}},
		{"ratio justify-self start, max-height", empty("aspect-ratio:4/1;justify-self:start;max-height:40px"), fragRect{0, 0, 160, 40}},
		{"ratio justify-self start, percentage max-height", empty("aspect-ratio:4/1;justify-self:start;max-height:40%"), fragRect{0, 0, 160, 40}},
		{"ratio justify-self start, max-width", empty("aspect-ratio:4/1;justify-self:start;max-width:100px"), fragRect{0, 0, 100, 25}},
		{"ratio justify-self start, width", empty("aspect-ratio:4/1;justify-self:start;width:100px"), fragRect{0, 0, 100, 25}},
		{"ratio align-self stretch, max-height", empty("aspect-ratio:4/1;align-self:stretch;max-height:40px"), fragRect{0, 0, 160, 40}},
		{"ratio min-content width", box("aspect-ratio:4/1;width:min-content"), fragRect{0, 0, 400, 100}},
		{"ratio align-self stretch, min-content width", empty("aspect-ratio:4/1;align-self:stretch;width:min-content"), fragRect{0, 0, 400, 100}},
		{"ratio justify-self start, min-height", empty("aspect-ratio:4/1;justify-self:start;min-height:150px"), fragRect{0, 0, 600, 150}},
		{"ratio justify-self start, border and padding", empty("aspect-ratio:4/1;justify-self:start;box-sizing:border-box;border:5px solid;padding:10px"), fragRect{0, 0, 400, 100}},
		// Percentage padding resolves against the containing block's inline size.
		{"ratio justify-self start, percentage inline padding", empty("aspect-ratio:4/1;justify-self:start;padding:0 10%"), fragRect{0, 0, 440, 100}},
		{"ratio justify-self start, percentage block padding", empty("aspect-ratio:4/1;justify-self:start;padding:5% 0"), fragRect{0, 0, 320, 100}},
		{"fixed child of a percentage-padded box", `<div style="position:absolute;inset:0;padding:10%"><div id=a style="position:fixed;width:10px;height:10px"></div></div>`, fragRect{20, 20, 10, 10}},
		{"vertical ratio align-self start", empty("writing-mode:vertical-rl;aspect-ratio:4/1;align-self:start"), fragRect{0, 0, 200, 50}},
		{"vertical ratio align-self start, max-width", empty("writing-mode:vertical-rl;aspect-ratio:4/1;align-self:start;max-width:120px"), fragRect{0, 0, 120, 30}},

		// Fit-content takes the margins off the available size, auto ones
		// being zero (ResolveInlineLengthInternal's kFitContent,
		// length_utils.cc:117-147 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b
		// and @ feb46ee808abee961e9321277b70b55697d3f8ad).
		{"margins, justify-self start", wide("margin:0 20px;justify-self:start"), fragRect{20, 0, 160, 100}},
		{"margins, justify-self center", wide("margin:0 20px;justify-self:center"), fragRect{20, 0, 160, 100}},
		{"margins, fit-content width", wide("margin:0 20px;width:fit-content"), fragRect{20, 0, 160, 100}},
		{"percentage margins, justify-self start", wide("margin:0 10%;justify-self:start"), fragRect{20, 0, 160, 100}},
		{"auto margins, justify-self start, wide content", wide("margin:0 auto;justify-self:start"), fragRect{0, 0, 200, 100}},
		{"vertical margins, align-self start", tall("margin:20px 0;align-self:start"), fragRect{0, 20, 200, 60}},
		{"vertical margins, align-self center", tall("margin:20px 0;align-self:center"), fragRect{0, 20, 200, 60}},
		{"vertical margins, fit-content height", tall("margin:20px 0;height:fit-content"), fragRect{0, 20, 200, 60}},
		{"vertical margins, justify-self start", tall("margin:0 20px;justify-self:start"), fragRect{20, 0, 40, 100}},
		{"orthogonal margins, justify-self start", wide(vertical + "margin:0 20px;justify-self:start"), fragRect{20, 0, 50, 100}},

		// A checkbox or radio is a 13x13 box with no aspect ratio: Blink's
		// LayoutBox::DefaultIntrinsicContentInlineSize gives it the theme
		// part's size (layout_box.cc:1339-1385) and AdjustCheckboxStyle
		// removes its border and padding (layout_theme.cc:522-532), both @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; layout_box.cc:1248-1294 and
		// layout_theme.cc:527-537 @
		// feb46ee808abee961e9321277b70b55697d3f8ad.
		{"checkbox normal", checkbox(""), fragRect{0, 0, 200, 100}},
		{"checkbox align-self start", checkbox("align-self:start"), fragRect{0, 0, 200, 13}},
		{"checkbox align-self center", checkbox("align-self:center"), fragRect{0, 43.5, 200, 13}},
		{"checkbox justify-self start", checkbox("justify-self:start"), fragRect{0, 0, 13, 100}},
		{"checkbox justify-self center", checkbox("justify-self:center"), fragRect{93.5, 0, 13, 100}},
		{"checkbox place-self start", checkbox("place-self:start"), fragRect{0, 0, 13, 13}},
		{"vertical checkbox align-self start", checkbox(vertical + "align-self:start"), fragRect{0, 0, 200, 13}},
		{"vertical checkbox justify-self start", checkbox(vertical + "justify-self:start"), fragRect{0, 0, 13, 100}},
		{"radio margins, normal", radio(""), fragRect{3, 3, 194, 94}},
		{"radio margins, align-self start", radio("align-self:start"), fragRect{3, 3, 194, 13}},
		{"radio margins, justify-self start", radio("justify-self:start"), fragRect{3, 3, 13, 94}},
		{"vertical radio margins, normal", radio(vertical), fragRect{3, 3, 194, 94}},
		{"vertical radio margins, align-self start", radio(vertical + "align-self:start"), fragRect{3, 3, 194, 13}},
		{"vertical radio margins, justify-self start", radio(vertical + "justify-self:start"), fragRect{3, 3, 13, 94}},
		{"checkbox margins, normal", checkbox10(""), fragRect{10, 10, 180, 80}},
		{"checkbox margins, align-self start", checkbox10("align-self:start"), fragRect{10, 10, 180, 13}},
		{"checkbox margins, justify-self start", checkbox10("justify-self:start"), fragRect{10, 10, 13, 80}},
		{"vertical checkbox margins, normal", checkbox10(vertical), fragRect{10, 10, 180, 80}},
		{"vertical checkbox margins, align-self start", checkbox10(vertical + "align-self:start"), fragRect{10, 10, 180, 13}},
		{"vertical checkbox margins, justify-self start", checkbox10(vertical + "justify-self:start"), fragRect{10, 10, 13, 80}},
		// In a line shorter than the control, so that its position does not
		// depend on the default font.
		{"static checkbox", `<div style="font:10px/1 Ahem"><input type=checkbox id=a style="margin:0"></div>`, fragRect{0, 0, 13, 13}},
		{"static radio", `<div style="font:10px/1 Ahem"><input type=radio id=a style="margin:0"></div>`, fragRect{0, 0, 13, 13}},
		{"checkbox with width", `<input type=checkbox id=a style="position:absolute;margin:0;width:50px">`, fragRect{0, 0, 50, 13}},
		{"checkbox with aspect-ratio", control("checkbox", "margin:10px 20px;aspect-ratio:4/1"), fragRect{20, 10, 160, 40}},

		// An author's aspect-ratio works on a textarea as on any box: the
		// stretched axis it does not keep follows the ratio.
		{"textarea ratio normal", textarea(""), fragRect{10, 10, 180, 49.5}},
		{"textarea ratio align-self start", textarea("align-self:start"), fragRect{10, 10, 180, 49.5}},
		{"textarea ratio justify-self start", textarea("justify-self:start"), fragRect{10, 10, 302, 80}},
		{"textarea ratio justify-self stretch", textarea("justify-self:stretch"), fragRect{10, 10, 180, 49.5}},
		{"textarea ratio align-self stretch", textarea("align-self:stretch"), fragRect{10, 10, 302, 80}},
		{"vertical textarea ratio normal", textarea(vertical), fragRect{10, 10, 302, 80}},
		{"vertical textarea ratio align-self start", textarea(vertical + "align-self:start"), fragRect{10, 10, 180, 49.5}},
		{"vertical textarea ratio justify-self start", textarea(vertical + "justify-self:start"), fragRect{10, 10, 302, 80}},

		// A form control's stretched size stays within its min and max, which
		// ComputeOofInlineDimensions and ComputeOofBlockDimensions apply to
		// the auto size (absolute_utils.cc:619-753, :755-874 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :622-757,
		// :759-878 @ feb46ee808abee961e9321277b70b55697d3f8ad).
		{"checkbox max-width", checkbox("max-width:60px"), fragRect{0, 0, 60, 100}},
		{"checkbox percentage max-height", checkbox("max-height:40%"), fragRect{0, 0, 200, 40}},
		{"checkbox min-width", checkbox("min-width:250px"), fragRect{0, 0, 250, 100}},
		{"radio min-height", control("radio", "margin:0;min-height:150px"), fragRect{0, 0, 200, 150}},
		{"vertical checkbox max-width and max-height", checkbox(vertical + "max-width:60px;max-height:40px"), fragRect{0, 0, 60, 40}},
		{"checkbox min-content max-width", checkbox("max-width:min-content"), fragRect{0, 0, 13, 100}},
		{"checkbox min-content max-height", checkbox("max-height:min-content"), fragRect{0, 0, 200, 13}},
		// The content size of a box with an aspect-ratio comes from the ratio,
		// so its own size is no content-based limit.
		{"checkbox ratio min-content max-width", checkbox("place-self:stretch;aspect-ratio:4/1;max-width:min-content"), fragRect{0, 0, 200, 100}},
		{"textarea max-width and max-height", textarea("aspect-ratio:auto;border:0;padding:0;max-width:60px;max-height:40px"), fragRect{10, 10, 60, 40}},
		{"textarea ratio max-width", textarea("border:0;padding:0;max-width:100px"), fragRect{10, 10, 100, 25}},
		{"vertical textarea ratio min-height", textarea(vertical + "justify-self:stretch;border:0;padding:0;min-height:80px"), fragRect{10, 10, 180, 80}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
				`<div style="position:relative;width:200px;height:100px">`+tc.child+`</div>`)
			checkRectsFrom(t, got, map[string][]fragRect{"a": {tc.want}}, chrome158)
		})
	}
}

// TestOOFAspectRatioAutomaticMinimum pins the content-based automatic
// minimum of an abspos box whose aspect ratio may apply: it fits its content,
// or its block size is specified or stretched. Where its min inline-size is
// auto and its inline overflow visible, the box is no narrower than its
// min-content, up to its max inline-size, whatever its own inline-size
// (apply_automatic_min_size in ComputeOofInlineDimensions,
// absolute_utils.cc:619-753 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :622-757 @ feb46ee808abee961e9321277b70b55697d3f8ad, passing
// Length::MinIntrinsic() to ComputeMinMaxInlineSizes, length_utils.cc:758-800
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :760-802 @ feb46ee808abee961e9321277b70b55697d3f8ad). Each box has
// aspect-ratio 1/10 in a 200x100 containing block, so a stretched height
// transfers a 10px width.
func TestOOFAspectRatioAutomaticMinimum(t *testing.T) {
	box := func(style, content string) string {
		return `<div id=a style="position:absolute;aspect-ratio:1/10;` + style + `">` + content + `</div>`
	}
	const wide = `<i style="display:block;width:150px;height:10px"></i>`
	for _, tc := range []struct {
		name, child string
		want        fragRect
	}{
		{"justify-self start", box("inset:0;justify-self:start", wide), fragRect{0, 0, 150, 1500}},
		{"justify-self center", box("inset:0;justify-self:center", wide), fragRect{25, 0, 150, 1500}},
		{"specified height", box("inset:0;height:100px", wide), fragRect{0, 0, 150, 100}},
		{"specified height, no insets", box("height:100px", wide), fragRect{0, 0, 150, 100}},
		{"align-self stretch", box("inset:0;align-self:stretch", wide), fragRect{0, 0, 150, 100}},
		{"specified width below min-content", box("inset:0;justify-self:start;width:40px", wide), fragRect{0, 0, 150, 1500}},
		{"min-content width", box("inset:0;justify-self:start;width:min-content", wide), fragRect{0, 0, 150, 1500}},
		{"border and padding", box("inset:0;justify-self:start;border:5px solid;padding:0 3px", wide), fragRect{0, 0, 166, 1510}},
		{"max-width", box("inset:0;justify-self:start;max-width:50px", wide), fragRect{0, 0, 50, 500}},
		{"min-width", box("inset:0;justify-self:start;min-width:20px", wide), fragRect{0, 0, 20, 200}},
		{"overflow hidden", box("inset:0;justify-self:start;overflow:hidden", wide), fragRect{0, 0, 10, 100}},
		{"justify-self stretch", box("inset:0;place-self:stretch", wide), fragRect{0, 0, 200, 100}},
		{"normal", box("inset:0", wide), fragRect{0, 0, 200, 2000}},
		{"text", box("inset:0;justify-self:start;font:10px/1 Ahem", "<b style=display:block>xxxxxxxx</b>"), fragRect{0, 0, 80, 800}},
		// The ratio rules run in the box's own axes: a vertical box's inline
		// size is its height.
		{"vertical box, align-self start", box("inset:0;writing-mode:vertical-rl;aspect-ratio:10/1;align-self:start",
			`<i style="display:block;width:10px;height:150px"></i>`), fragRect{0, 0, 1500, 150}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
				`<div style="position:relative;width:200px;height:100px">`+tc.child+`</div>`)
			checkRectsFrom(t, got, map[string][]fragRect{"a": {tc.want}}, chrome158)
		})
	}
}

// TestOOFUsedMargins pins the margins an abspos box records, which
// getComputedStyle reports, on every fragment. They are the used values
// ComputeMargins resolved, not the ones a layout of the box derives from the
// space it was given (LayoutCandidates' AddResult passing
// node_dimensions.margins to SetMargins, out_of_flow_layout_part.cc:1239-1247
// and box_fragment_builder.cc:219-224 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; out_of_flow_layout_part.cc:
// 1301-1308 and box_fragment_builder.cc:232-236 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A box laid out again in a
// fragmentainer is added without them, so it records its style's margins
// resolved against its containing block, auto ones zero
// (BlockNode::UpdateMarginPaddingInfoIfNeeded over GenerateFragment's
// percentage resolution size, block_node.cc:1504-1520 and
// out_of_flow_layout_part.cc:2818 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// block_node.cc:1531-1547 and out_of_flow_layout_part.cc:3001 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestOOFUsedMargins(t *testing.T) {
	in := func(containerStyle, style string) string {
		return `<div style="` + containerStyle + `"><div style="position:relative;width:200px;height:100px">` +
			`<div id=a style="position:absolute;` + style + `"></div></div></div>`
	}
	box := func(style string) string { return in("", style) }
	// Two 200px columns, so the 150px box breaks once.
	const multicol = "column-count:2;column-gap:0;column-fill:auto;width:400px;height:100px"
	type margins struct{ top, right, bottom, left float64 }
	all := func(m float64) margins { return margins{m, m, m, m} }
	for _, tc := range []struct {
		name, body string
		fragments  int
		want       margins
	}{
		{"percentage, sized", box("inset:0;margin:10%;width:50px;height:20px"), 1, all(20)},
		{"percentage, stretched", box("inset:0;margin:10%"), 1, all(20)},
		{"percentage, fit-content", box("inset:0;margin:10%;place-self:start"), 1, all(20)},
		{"percentage, table", box("inset:0;margin:10%;display:table"), 1, all(20)},
		{"auto, centred", box("inset:0;margin:auto;width:50px;height:20px"), 1, margins{40, 75, 40, 75}},
		{"auto left", box("inset:0;margin-left:auto;width:50px;height:20px"), 1, margins{left: 150}},
		{"auto, no insets", box("margin:auto;width:50px;height:20px"), 1, margins{}},
		{"auto, wider than the containing block", box("inset:0;margin:auto;width:300px;height:20px"), 1, margins{top: 40, right: -100, bottom: 40}},
		{"overconstrained", box("inset:0;margin:5px 7px;width:50px;height:20px"), 1, margins{5, 7, 5, 7}},
		{"percentage, fragmented", in(multicol, "top:0;left:0;margin:10%;width:50px;height:150px"), 2, all(20)},
		{"auto, fragmented", in(multicol, "top:0;left:0;right:0;margin:0 auto;width:50px;height:150px"), 2, margins{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			boxes := oofPageBoxes(t, `<!DOCTYPE html><body style="margin:0">`+tc.body)["a"]
			if len(boxes) != tc.fragments {
				t.Fatalf("#a has %d boxes, want %d", len(boxes), tc.fragments)
			}
			for i, b := range boxes {
				got := margins{b.Margin.Top, b.Margin.Right, b.Margin.Bottom, b.Margin.Left}
				if got != tc.want {
					t.Errorf("fragment %d margins = %+v, want %+v (Chrome 158 getComputedStyle)", i, got, tc.want)
				}
			}
		})
	}
}
