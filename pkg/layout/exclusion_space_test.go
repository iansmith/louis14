package layout

import (
	"fmt"
	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
	"math"
	"strings"
	"testing"
)

func TestExclusionSpace_Empty(t *testing.T) {
	es := &ExclusionSpace{}
	if !es.IsEmpty() {
		t.Error("new ExclusionSpace should be empty")
	}

	start, end := es.FindAvailableInlineSize(0, 100, 800)
	if start != 0 || end != 0 {
		t.Errorf("empty space: got offsets (%v, %v), want (0, 0)", start, end)
	}
}

func TestExclusionSpace_NilSafe(t *testing.T) {
	var es *ExclusionSpace
	if !es.IsEmpty() {
		t.Error("nil ExclusionSpace should be empty")
	}

	start, end := es.FindAvailableInlineSize(0, 100, 800)
	if start != 0 || end != 0 {
		t.Errorf("nil space: got offsets (%v, %v), want (0, 0)", start, end)
	}

	ltrWDM := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	cleared := es.ClearanceOffset(css.ClearBoth, layoutunit.New(50), ltrWDM)
	if cleared.Float64() != 50 {
		t.Errorf("nil clearance: got %v, want 50", cleared.Float64())
	}
}

func TestExclusionSpace_SingleLeftFloat(t *testing.T) {
	es := &ExclusionSpace{}
	es = es.Add(Exclusion{
		InlineOffset: 0,
		BlockOffset:  0,
		InlineSize:   100,
		BlockSize:    200,
		Side:         ExclusionInlineStart,
	})

	if es.IsEmpty() {
		t.Error("should not be empty after adding exclusion")
	}

	// At block=50 (within float range), left float occupies 100px inline.
	start, end := es.FindAvailableInlineSize(50, 10, 800)
	if start != 100 || end != 0 {
		t.Errorf("at block=50: got (%v, %v), want (100, 0)", start, end)
	}

	// At block=250 (past float), no offsets.
	start, end = es.FindAvailableInlineSize(250, 10, 800)
	if start != 0 || end != 0 {
		t.Errorf("at block=250: got (%v, %v), want (0, 0)", start, end)
	}
}

func TestExclusionSpace_SingleRightFloat(t *testing.T) {
	es := &ExclusionSpace{}
	es = es.Add(Exclusion{
		InlineOffset: 500, // positioned at inline=500 in a 600px container
		BlockOffset:  0,
		InlineSize:   100,
		BlockSize:    150,
		Side:         ExclusionInlineEnd,
	})

	// containerInlineSize=600, float at offset 500 → consumed from end = 600-500 = 100
	start, end := es.FindAvailableInlineSize(50, 10, 600)
	if start != 0 || end != 100 {
		t.Errorf("got (%v, %v), want (0, 100)", start, end)
	}
}

func TestExclusionSpace_BothSides(t *testing.T) {
	es := &ExclusionSpace{}
	es = es.Add(Exclusion{
		InlineOffset: 0, BlockOffset: 0,
		InlineSize: 80, BlockSize: 200,
		Side: ExclusionInlineStart,
	})
	es = es.Add(Exclusion{
		InlineOffset: 500, BlockOffset: 0,
		InlineSize: 120, BlockSize: 150,
		Side: ExclusionInlineEnd,
	})

	// containerInlineSize=620, float at offset 500 → consumed from end = 620-500 = 120
	start, end := es.FindAvailableInlineSize(50, 10, 620)
	if start != 80 || end != 120 {
		t.Errorf("both sides: got (%v, %v), want (80, 120)", start, end)
	}

	// Past right float but still in left float range.
	start, end = es.FindAvailableInlineSize(160, 10, 620)
	if start != 80 || end != 0 {
		t.Errorf("past right: got (%v, %v), want (80, 0)", start, end)
	}
}

func TestExclusionSpace_Clearance(t *testing.T) {
	es := &ExclusionSpace{}
	es = es.Add(Exclusion{
		InlineOffset: 0, BlockOffset: 10,
		InlineSize: 100, BlockSize: 90,
		Side: ExclusionInlineStart,
	})
	es = es.Add(Exclusion{
		InlineOffset: 500, BlockOffset: 20,
		InlineSize: 100, BlockSize: 130,
		Side: ExclusionInlineEnd,
	})

	// Tests use HTB-LTR: clear:left matches inline-start, clear:right matches inline-end.
	ltrWDM := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}

	// Clear left: should clear past block=10+90=100.
	cleared := es.ClearanceOffset(css.ClearLeft, layoutunit.New(0), ltrWDM)
	if cleared.Float64() != 100 {
		t.Errorf("clear left: got %v, want 100", cleared.Float64())
	}

	// Clear right: should clear past block=20+130=150.
	cleared = es.ClearanceOffset(css.ClearRight, layoutunit.New(0), ltrWDM)
	if cleared.Float64() != 150 {
		t.Errorf("clear right: got %v, want 150", cleared.Float64())
	}

	// Clear both: max(100, 150) = 150.
	cleared = es.ClearanceOffset(css.ClearBoth, layoutunit.New(0), ltrWDM)
	if cleared.Float64() != 150 {
		t.Errorf("clear both: got %v, want 150", cleared.Float64())
	}

	// Clear left when already past: no change.
	cleared = es.ClearanceOffset(css.ClearLeft, layoutunit.New(200), ltrWDM)
	if cleared.Float64() != 200 {
		t.Errorf("clear left past: got %v, want 200", cleared.Float64())
	}
}

func TestExclusionSpace_FloatDrop(t *testing.T) {
	es := &ExclusionSpace{}
	// Left float occupying 400px of a 600px container, blocks 0-100.
	es = es.Add(Exclusion{
		InlineOffset: 0, BlockOffset: 0,
		InlineSize: 400, BlockSize: 100,
		Side: ExclusionInlineStart,
	})

	// A 300px float should fit beside the 400px float (600-400=200 < 300), so drops.
	pos := es.FindFloatPosition(css.FloatLeft, 300, 50, 600, 0)
	if pos != 100 {
		t.Errorf("float drop: got %v, want 100", pos)
	}

	// A 150px float should fit beside (200 >= 150), stays at 0.
	pos = es.FindFloatPosition(css.FloatLeft, 150, 50, 600, 0)
	if pos != 0 {
		t.Errorf("float fit: got %v, want 0", pos)
	}
}

func TestExclusionSpace_Immutable(t *testing.T) {
	es1 := &ExclusionSpace{}
	es2 := es1.Add(Exclusion{
		InlineOffset: 0, BlockOffset: 0,
		InlineSize: 100, BlockSize: 100,
		Side: ExclusionInlineStart,
	})

	// Original should be unchanged.
	if !es1.IsEmpty() {
		t.Error("original should still be empty")
	}
	if es2.IsEmpty() {
		t.Error("new space should not be empty")
	}
}

// TestBlockLayout_BFCChildAvoidsFloat verifies CSS 2.1 §9.5: a block-level
// child that establishes a new block formatting context (here via
// `display: flow-root`) is positioned beside a preceding left float, not
// underneath it. A plain in-flow block (no new BFC) would flow as if the
// float didn't exist; only line boxes inside it shorten. Mirrors Blink's
// BlockLayoutAlgorithm::LayoutNewFormattingContext path, where the new-FC
// child consults the parent's ExclusionSpace for an inline-offset shift.
func TestBlockLayout_BFCChildAvoidsFloat(t *testing.T) {
	floatChild := makeNode("div")
	blockChild := makeNode("div")
	parent := makeNode("div", floatChild, blockChild)

	styles := map[*html.Node]*css.Style{
		parent:     makeStyle("width", "600px", "display", "block"),
		floatChild: makeStyle("width", "200px", "height", "100px", "float", "left", "display", "block"),
		blockChild: makeStyle("height", "50px", "display", "flow-root"),
	}

	ctx := testContext()
	layoutRoot := buildTestTree(parent, styles)
	wdm := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	space := NewConstraintSpaceBuilder(wdm, wdm, true).
		SetAvailableSize(LogicalSize{InlineSize: 800, BlockSize: 600}).
		SetPercentageResolutionSize(LogicalSize{InlineSize: 800, BlockSize: 600}).
		Build()

	result := NewBlockLayoutAlgorithm(ctx, layoutRoot, space).Layout()

	if len(result.Fragment.Children) != 2 {
		t.Fatalf("children: got %d, want 2", len(result.Fragment.Children))
	}

	// Float should be at (0, 0) with size 200x100.
	floatFrag := result.Fragment.Children[0]
	if floatFrag.Fragment.Size.WidthF64() != 200 || floatFrag.Fragment.Size.HeightF64() != 100 {
		t.Errorf("float size: got %vx%v, want 200x100",
			floatFrag.Fragment.Size.WidthF64(), floatFrag.Fragment.Size.HeightF64())
	}
	if floatFrag.Offset.LeftF64() != 0 || floatFrag.Offset.TopF64() != 0 {
		t.Errorf("float offset: got (%v,%v), want (0,0)",
			floatFrag.Offset.LeftF64(), floatFrag.Offset.TopF64())
	}

	// BFC child should be shifted right by the float's width (inline offset = 200).
	blockFrag := result.Fragment.Children[1]
	if blockFrag.Offset.LeftF64() != 200 {
		t.Errorf("BFC child inline offset: got %v, want 200", blockFrag.Offset.LeftF64())
	}
	// BFC child should be at Y=0 (it fits alongside the float; no need to clear).
	if blockFrag.Offset.TopF64() != 0 {
		t.Errorf("BFC child Y: got %v, want 0", blockFrag.Offset.TopF64())
	}
}

func TestBlockLayout_FloatRight(t *testing.T) {
	floatChild := makeNode("div")
	parent := makeNode("div", floatChild)

	styles := map[*html.Node]*css.Style{
		parent:     makeStyle("width", "600px", "display", "block"),
		floatChild: makeStyle("width", "200px", "height", "100px", "float", "right", "display", "block"),
	}

	ctx := testContext()
	layoutRoot := buildTestTree(parent, styles)
	wdm := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	space := NewConstraintSpaceBuilder(wdm, wdm, true).
		SetAvailableSize(LogicalSize{InlineSize: 800, BlockSize: 600}).
		SetPercentageResolutionSize(LogicalSize{InlineSize: 800, BlockSize: 600}).
		Build()

	result := NewBlockLayoutAlgorithm(ctx, layoutRoot, space).Layout()

	// Right float should be at inline = 600 - 200 = 400.
	floatFrag := result.Fragment.Children[0]
	if floatFrag.Offset.LeftF64() != 400 {
		t.Errorf("right float X: got %v, want 400", floatFrag.Offset.LeftF64())
	}

	// Parent auto height should include float (clear:both at end).
	if result.Fragment.Size.HeightF64() != 100 {
		t.Errorf("parent height: got %v, want 100", result.Fragment.Size.HeightF64())
	}
}

func TestBlockLayout_ClearBoth(t *testing.T) {
	floatChild := makeNode("div")
	clearChild := makeNode("div")
	parent := makeNode("div", floatChild, clearChild)

	clearStyle := makeStyle("height", "50px", "display", "block", "clear", "both")

	styles := map[*html.Node]*css.Style{
		parent:     makeStyle("width", "600px", "display", "block"),
		floatChild: makeStyle("width", "200px", "height", "100px", "float", "left", "display", "block"),
		clearChild: clearStyle,
	}

	ctx := testContext()
	layoutRoot := buildTestTree(parent, styles)
	wdm := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	space := NewConstraintSpaceBuilder(wdm, wdm, true).
		SetAvailableSize(LogicalSize{InlineSize: 800, BlockSize: 600}).
		SetPercentageResolutionSize(LogicalSize{InlineSize: 800, BlockSize: 600}).
		Build()

	result := NewBlockLayoutAlgorithm(ctx, layoutRoot, space).Layout()

	// Clear child should be pushed below the float (Y=100).
	clearFrag := result.Fragment.Children[1]
	if clearFrag.Offset.TopF64() != 100 {
		t.Errorf("clear child Y: got %v, want 100", clearFrag.Offset.TopF64())
	}
}

// TestBlockLayout_FloatInPaddedNonBFC verifies that a float inside a padded
// non-BFC child produces a BFC-absolute exclusion InlineOffset. When the
// exclusion is local-relative instead of BFC-absolute, sibling flow-root
// blocks in the same BFC incorrectly overlap the float.
//
// Structure:
//
//	BFC root (width:200, overflow:hidden)
//	  ├── wrapper (padding-left:20, non-BFC) → bfcInlineOrigin = 20
//	  │     └── float:left (width:50, height:100)
//	  └── flow-root sibling (height:30)  → should start at BFC inline 70
func TestBlockLayout_FloatInPaddedNonBFC(t *testing.T) {
	floatChild := makeNode("div")
	wrapper := makeNode("div", floatChild)
	sibling := makeNode("div")
	root := makeNode("div", wrapper, sibling)

	styles := map[*html.Node]*css.Style{
		root:       makeStyle("width", "200px", "display", "flow-root"),
		wrapper:    makeStyle("padding-left", "20px", "display", "block"),
		floatChild: makeStyle("width", "50px", "height", "100px", "float", "left", "display", "block"),
		sibling:    makeStyle("height", "30px", "display", "flow-root"),
	}

	ctx := testContext()
	layoutRoot := buildTestTree(root, styles)
	wdm := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	space := NewConstraintSpaceBuilder(wdm, wdm, true).
		SetAvailableSize(LogicalSize{InlineSize: 800, BlockSize: 600}).
		SetPercentageResolutionSize(LogicalSize{InlineSize: 800, BlockSize: 600}).
		Build()

	result := NewBlockLayoutAlgorithm(ctx, layoutRoot, space).Layout()

	if len(result.Fragment.Children) != 2 {
		t.Fatalf("children: got %d, want 2", len(result.Fragment.Children))
	}

	// The flow-root sibling avoids the float. The float is at BFC inline
	// offset 20 (wrapper padding) with width 50, so the sibling must start
	// at BFC inline 70 — not 50 (which would be the wrong, local-relative
	// result).
	siblingFrag := result.Fragment.Children[1]
	if got := siblingFrag.Offset.LeftF64(); got != 70 {
		t.Errorf("flow-root sibling inline offset: got %v, want 70 (BFC-absolute float right edge)", got)
	}
}

// TestBlockLayout_RightFloatInPaddedNonBFC is the right-float counterpart
// of TestBlockLayout_FloatInPaddedNonBFC. A right float inside a padded
// non-BFC wrapper must produce a BFC-absolute exclusion so that sibling
// flow-root blocks leave the correct gap from the inline-end edge.
func TestBlockLayout_RightFloatInPaddedNonBFC(t *testing.T) {
	floatChild := makeNode("div")
	wrapper := makeNode("div", floatChild)
	sibling := makeNode("div")
	root := makeNode("div", wrapper, sibling)

	// BFC root: 200px wide.
	// wrapper: 20px padding on each side → contentInlineSize = 160, bfcInlineOrigin = 20.
	// right float: 50px wide, inside the wrapper's 160px content box.
	// Float's left edge in BFC = 200 - 20 (padding-right) - 50 (float width) = 130.
	// Sibling flow-root must have its inline-end clamped at BFC 130.
	styles := map[*html.Node]*css.Style{
		root:       makeStyle("width", "200px", "display", "flow-root"),
		wrapper:    makeStyle("padding-left", "20px", "padding-right", "20px", "display", "block"),
		floatChild: makeStyle("width", "50px", "height", "100px", "float", "right", "display", "block"),
		sibling:    makeStyle("height", "30px", "display", "flow-root"),
	}

	ctx := testContext()
	layoutRoot := buildTestTree(root, styles)
	wdm := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	space := NewConstraintSpaceBuilder(wdm, wdm, true).
		SetAvailableSize(LogicalSize{InlineSize: 800, BlockSize: 600}).
		SetPercentageResolutionSize(LogicalSize{InlineSize: 800, BlockSize: 600}).
		Build()

	result := NewBlockLayoutAlgorithm(ctx, layoutRoot, space).Layout()

	if len(result.Fragment.Children) != 2 {
		t.Fatalf("children: got %d, want 2", len(result.Fragment.Children))
	}

	// Sibling should have width = 130 (BFC 0..130, avoiding the right float).
	siblingFrag := result.Fragment.Children[1]
	if got := siblingFrag.Fragment.Size.WidthF64(); got != 130 {
		t.Errorf("flow-root sibling width: got %v, want 130", got)
	}
}

// floatExclusion is the exclusion of a float whose margin box is at
// (inlineOffset, blockOffset) and has the given size.
func floatExclusion(side ExclusionSide, inlineOffset, blockOffset, inlineSize, blockSize float64) Exclusion {
	return Exclusion{InlineOffset: inlineOffset, BlockOffset: blockOffset,
		InlineSize: inlineSize, BlockSize: blockSize, Side: side}
}

// A box goes to the first layout opportunity that is at least as wide as
// it, or that is the whole available width at the origin line offset, which
// "pretends that it fits" (Blink ExclusionSpaceInternal::DerivedGeometry::
// FindLayoutOpportunity, exclusions/exclusion_space.cc:646-676 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :628-658 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestExclusionSpace_FindFloatPositionLocal(t *testing.T) {
	const start, end = ExclusionInlineStart, ExclusionInlineEnd
	// 120 floats side by side, each 1px taller than the one before.
	var staircase []Exclusion
	for i := range 120 {
		staircase = append(staircase, floatExclusion(start, float64(10*i), 0, 10, float64(i+1)))
	}
	tests := []struct {
		name                          string
		exclusions                    []Exclusion
		inlineSize, blockSize         float64
		contentInlineSize, startBlock float64
		bfcInlineOrigin               float64
		want                          float64
	}{
		// A zero-width content box: inline-start floats leave no room at
		// the origin, inline-end ones lie outside the box.
		{name: "zero width, below an inline-start float",
			exclusions: []Exclusion{floatExclusion(start, 0, 0, 10, 20)},
			inlineSize: 10, blockSize: 20, want: 20},
		{name: "zero width, below two inline-start floats",
			exclusions: []Exclusion{floatExclusion(start, 0, 0, 10, 20), floatExclusion(start, 0, 20, 10, 20)},
			inlineSize: 10, blockSize: 20, want: 40},
		{name: "zero width, beside an inline-end float",
			exclusions: []Exclusion{floatExclusion(end, -10, 0, 10, 20)},
			inlineSize: 10, blockSize: 20, want: 0},
		{name: "zero width, zero-width box beside an inline-start float",
			exclusions: []Exclusion{floatExclusion(start, 0, 0, 10, 20)},
			inlineSize: 0, blockSize: 20, want: 0},
		{name: "zero width, zero-width box between crossed floats",
			exclusions: []Exclusion{floatExclusion(end, -10, 0, 10, 20), floatExclusion(start, 0, 0, 10, 20)},
			inlineSize: 0, blockSize: 30, want: 20},

		// A box wider than its non-zero content box.
		{name: "too wide, below an inline-start float",
			exclusions: []Exclusion{floatExclusion(start, 0, 0, 10, 20)},
			inlineSize: 150, blockSize: 20, contentInlineSize: 100, want: 20},
		{name: "too wide, below an inline-end float",
			exclusions: []Exclusion{floatExclusion(end, 90, 0, 10, 20)},
			inlineSize: 150, blockSize: 20, contentInlineSize: 100, want: 20},
		{name: "zero-width box beside a float wider than the content box",
			exclusions: []Exclusion{floatExclusion(start, 0, 0, 150, 20)},
			inlineSize: 0, blockSize: 20, contentInlineSize: 100, want: 0},

		// Exclusions that are not beside the box at its offset.
		{name: "too wide, inline-start float further down",
			exclusions: []Exclusion{floatExclusion(start, 0, 100, 10, 50)},
			inlineSize: 150, blockSize: 20, contentInlineSize: 100, want: 0},
		{name: "too wide, inline-end float further down",
			exclusions: []Exclusion{floatExclusion(end, 90, 100, 10, 50)},
			inlineSize: 150, blockSize: 20, contentInlineSize: 100, want: 0},
		{name: "zero width, inline-start float further down",
			exclusions: []Exclusion{floatExclusion(start, 0, 100, 10, 50)},
			inlineSize: 10, blockSize: 20, want: 0},
		{name: "too wide, inline-start float before the content box",
			exclusions: []Exclusion{floatExclusion(start, 0, 0, 40, 50)},
			inlineSize: 80, blockSize: 20, contentInlineSize: 40, bfcInlineOrigin: 60, want: 0},
		{name: "too wide, inline-end float past the content box",
			exclusions: []Exclusion{floatExclusion(end, 160, 0, 40, 50)},
			inlineSize: 80, blockSize: 20, contentInlineSize: 40, bfcInlineOrigin: 100, want: 0},

		// Not FindLayoutOpportunity's rule: given a block size, the
		// opportunity must be that tall too.
		{name: "too wide, and too tall to end above the float further down",
			exclusions: []Exclusion{floatExclusion(start, 0, 100, 10, 50)},
			inlineSize: 150, blockSize: 150, contentInlineSize: 100, want: 150},

		// An exclusion with no inline size affects no opportunity.
		{name: "float with no inline size",
			exclusions: []Exclusion{floatExclusion(start, 0, 0, 150, 20), floatExclusion(start, 150, 0, 0, 50)},
			inlineSize: 80, blockSize: 30, contentInlineSize: 100, want: 20},

		// The search ends only below every exclusion.
		{name: "very tall float",
			exclusions: []Exclusion{floatExclusion(start, 0, 0, 10, 12000)},
			inlineSize: 100, blockSize: 20, contentInlineSize: 100, want: 12000},
		{name: "many floats of different heights", exclusions: staircase,
			inlineSize: 2000, blockSize: 20, contentInlineSize: 2000, want: 120},

		// A negative available size counts as zero.
		{name: "negative width, below an inline-start float",
			exclusions: []Exclusion{floatExclusion(start, 0, 0, 10, 20)},
			inlineSize: 10, blockSize: 20, contentInlineSize: -5, want: 20},
		{name: "negative width, float further up",
			exclusions: []Exclusion{floatExclusion(start, 0, 0, 10, 20)},
			inlineSize: 10, blockSize: 20, contentInlineSize: -5, startBlock: 30, want: 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			es := &ExclusionSpace{exclusions: tt.exclusions}
			// Neither the side nor the BFC container's inline size takes
			// part in the search.
			got := es.FindFloatPositionLocal(css.FloatLeft, tt.inlineSize, tt.blockSize,
				tt.contentInlineSize, tt.startBlock, tt.bfcInlineOrigin, 0)
			if got != tt.want {
				t.Errorf("block offset: got %v, want %v", got, tt.want)
			}
		})
	}
}

// An opportunity that floats reduce to less than nothing collapses to its
// inline-start edge (Blink's CreateLayoutOpportunity for a shelf,
// exclusions/exclusion_space.cc:144-149 @
// feb46ee808abee961e9321277b70b55697d3f8ad, where the dominant side is the
// line-left one in LTR and the line-right one in RTL).
func TestExclusionSpace_FindLocalFloatOffsets_Collapsed(t *testing.T) {
	const start, end = ExclusionInlineStart, ExclusionInlineEnd
	tests := []struct {
		name               string
		exclusions         []Exclusion
		contentInlineSize  float64
		wantStart, wantEnd float64
	}{
		{"inline-end float before a zero-width box",
			[]Exclusion{floatExclusion(end, -10, 0, 10, 20)}, 0, 0, 0},
		{"inline-end float wider than the box",
			[]Exclusion{floatExclusion(end, -50, 0, 150, 20)}, 100, 0, 100},
		{"inline-start float past a zero-width box",
			[]Exclusion{floatExclusion(start, 0, 0, 10, 20)}, 0, 10, -10},
		{"inline-start float wider than the box",
			[]Exclusion{floatExclusion(start, 0, 0, 150, 20)}, 100, 150, -50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			es := &ExclusionSpace{exclusions: tt.exclusions}
			gotStart, gotEnd := es.FindLocalFloatOffsets(0, 20, 0, tt.contentInlineSize, 0)
			if gotStart != tt.wantStart || gotEnd != tt.wantEnd {
				t.Errorf("offsets: got (%v, %v), want (%v, %v)", gotStart, gotEnd, tt.wantStart, tt.wantEnd)
			}
		})
	}
}

// An initial-letter box does not hold later floats down (Blink's
// ExclusionSpaceInternal::Add returns before last_float_block_start_,
// exclusion_space.cc:286-333 @ feb46ee808ab, :268-315 @ a9f50e522efa).
func TestExclusionSpace_LastFloatBlockStart(t *testing.T) {
	var es *ExclusionSpace
	if got := es.LastFloatBlockStart(); !math.IsInf(got, -1) {
		t.Errorf("no floats: got %v, want -Inf", got)
	}
	es = es.Add(Exclusion{BlockOffset: 20, InlineSize: 10, BlockSize: 10})
	es = es.Add(Exclusion{BlockOffset: 10, InlineSize: 10, BlockSize: 10, Side: ExclusionInlineEnd})
	es = es.Add(Exclusion{BlockOffset: 30, InlineSize: 10, BlockSize: 10, IsInitialLetter: true})
	if got := es.LastFloatBlockStart(); got != 20 {
		t.Errorf("got %v, want 20", got)
	}
}

// nestedLayoutRuns returns how many layouts depth nested blocks take in a
// container with the given style. open is the markup from the start of one
// level up to and including its open <div>.
func nestedLayoutRuns(t *testing.T, container string, open func(level int) string, depth int) int64 {
	t.Helper()
	var src strings.Builder
	src.WriteString(`<!DOCTYPE html><body><div style="` + container + `">`)
	for level := range depth {
		src.WriteString(open(level))
	}
	src.WriteString(`<div style="height:100px"></div>` + strings.Repeat(`</div>`, depth+1))
	before := layoutAlgorithmRuns.Load()
	layoutRootTestHTML(t, src.String())
	return layoutAlgorithmRuns.Load() - before
}

// A cleared block that the margins in it move is laid out again there, but the
// layouts do not double at every level of nested ones: 16 levels take at most
// 4 times those of 8 (quadratic in the depth). No Blink analog: Blink passes
// the clearance offset down.
func TestBlockLayout_NestedClearedBlocksStayQuadratic(t *testing.T) {
	for _, tt := range []struct{ name, open string }{
		{"margin before the next one", `<div style="clear:left"><div style="margin-top:-5px"></div>`},
		{"margin on each", `<div style="clear:left;margin-top:-5px">`},
		{"float in each", `<div style="clear:left;margin-top:-5px"><div style="float:left;width:5px;height:9px"></div>`},
		{"new formatting context in each", `<div style="clear:left"><div style="margin-top:-5px"></div><div style="display:flow-root"><div style="float:left;width:30px;height:20px"></div>`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			open := func(level int) string {
				if level > 0 {
					return tt.open
				}
				return `<div style="float:left;width:30px;height:20px"></div><div style="float:right;width:30px;height:90px"></div>` + tt.open
			}
			r8, r16 := nestedLayoutRuns(t, "", open, 8), nestedLayoutRuns(t, "", open, 16)
			if r16 > 4*r8 {
				t.Errorf("layout runs at depths 8, 16 = %d, %d; want at most 4 times as many", r8, r16)
			}
		})
	}
}

// Nested new formatting contexts whose inline size does not depend on the
// layout opportunity are laid out once each, not once per opportunity: that
// would multiply the work at every level. Nor are blocks laid out again because
// their margins move the floats in them. No Blink analog: Blink's layout cache
// saves the extra layouts.
func TestNewFC_NestedBesideFloatsStayLinear(t *testing.T) {
	belowFloat := func(int) string {
		return `<div style="float:left;width:50px;height:20px"></div><div style="overflow:hidden;width:100%">`
	}
	const floats = `<div style="float:left;width:10px;height:10px"></div>` +
		`<div style="float:left;clear:left;width:20px;height:10px"></div>` +
		`<div style="float:left;clear:left;width:30px;height:10px"></div>`
	besideFloats := func(level int) string {
		return floats + fmt.Sprintf(`<div style="overflow:hidden;width:%dpx">`, 700-40*level)
	}
	marginBesideFloats := func(int) string {
		return floats + `<div style="overflow:hidden;margin-left:40px">`
	}
	collapsingMargins := func(level int) string {
		return `<div style="float:left;width:10px;height:10px"></div>` + fmt.Sprintf(`<div style="margin-top:%dpx">`, level+1)
	}
	for _, tt := range []struct {
		name, container string
		open            func(level int) string
	}{
		{"too wide for the space beside a float", "", belowFloat},
		{"too wide for the space beside a float, in columns", "columns:2;height:1000px", belowFloat},
		{"taller than the space above the next floats", "", besideFloats},
		{"narrowed only within its margin", "", marginBesideFloats},
		{"taller than the space above the next floats, in columns", "columns:1;height:1000px", besideFloats},
		{"no new formatting context, margins that move the floats", "", collapsingMargins},
	} {
		t.Run(tt.name, func(t *testing.T) {
			runs := func(depth int) int64 { return nestedLayoutRuns(t, tt.container, tt.open, depth) }
			r4, r8, r12 := runs(4), runs(8), runs(12)
			if r12-r8 != r8-r4 {
				t.Errorf("layout runs at depths 4, 8, 12 = %d, %d, %d; want equal steps (linear in the depth)", r4, r8, r12)
			}
		})
	}
}

// floatSpec is a float of the given size, with more properties if any.
func floatSpec(id, side, width, height string, more ...string) marginSpec {
	return ms(id, append(props("float", side, "width", width, "height", height), more...))
}

// flowRootSpec is a flow-root of the given size, with more properties if any.
func flowRootSpec(id, width, height string, more ...string) marginSpec {
	return ms(id, append(props("display", "flow-root", "width", width, "height", height), more...))
}

// checkBoxesInContainer lays boxes out in a flow-root container and compares
// their border boxes, relative to the container, with Chrome 158's.
func checkBoxesInContainer(t *testing.T, direction, width string, boxes []marginSpec, want map[string][]fragRect) {
	t.Helper()
	fragment, ids := layoutInFlowRoot(t, ms("container",
		props("display", "flow-root", "direction", direction, "width", width), boxes...))
	checkRectsFrom(t, borderBoxRectsByID(fragment, ids), want, "Chrome 158")
}

// Floats and new formatting contexts in containers narrower than they are.
func TestBlockLayout_BoxesWiderThanContainer(t *testing.T) {
	left := func(id string) marginSpec { return floatSpec(id, "left", "10px", "20px") }
	right := func(id string) marginSpec { return floatSpec(id, "right", "10px", "20px") }
	for _, tt := range []struct {
		name, direction, width string
		boxes                  []marginSpec
		want                   map[string][]fragRect
	}{
		{"left floats", "ltr", "0", []marginSpec{left("a"), left("b"), left("c")},
			map[string][]fragRect{"a": {{0, 0, 10, 20}}, "b": {{0, 20, 10, 20}}, "c": {{0, 40, 10, 20}}}},
		{"right floats", "ltr", "0", []marginSpec{right("a"), right("b"), right("c")},
			map[string][]fragRect{"a": {{-10, 0, 10, 20}}, "b": {{-10, 0, 10, 20}}, "c": {{-10, 0, 10, 20}}}},
		{"left floats", "rtl", "0", []marginSpec{left("a"), left("b"), left("c")},
			map[string][]fragRect{"a": {{0, 0, 10, 20}}, "b": {{0, 0, 10, 20}}, "c": {{0, 0, 10, 20}}}},
		{"right floats", "rtl", "0", []marginSpec{right("a"), right("b"), right("c")},
			map[string][]fragRect{"a": {{-10, 0, 10, 20}}, "b": {{-10, 20, 10, 20}}, "c": {{-10, 40, 10, 20}}}},
		{"floats on both sides", "ltr", "0", []marginSpec{right("a"), left("b"), left("c"), right("d")},
			map[string][]fragRect{"a": {{-10, 0, 10, 20}}, "b": {{0, 0, 10, 20}}, "c": {{0, 20, 10, 20}}, "d": {{-10, 40, 10, 20}}}},
		{"flow-root after a left float", "ltr", "0", []marginSpec{left("a"), flowRootSpec("b", "10px", "30px")},
			map[string][]fragRect{"a": {{0, 0, 10, 20}}, "b": {{0, 20, 10, 30}}}},
		{"flow-root after a right float", "ltr", "0", []marginSpec{right("a"), flowRootSpec("b", "10px", "30px")},
			map[string][]fragRect{"a": {{-10, 0, 10, 20}}, "b": {{0, 0, 10, 30}}}},
		{"zero-width flow-root after a left float", "ltr", "0", []marginSpec{left("a"), flowRootSpec("b", "0", "30px")},
			map[string][]fragRect{"a": {{0, 0, 10, 20}}, "b": {{10, 0, 0, 30}}}},
		{"zero-width flow-root after crossed floats", "ltr", "0", []marginSpec{right("a"), left("b"), flowRootSpec("c", "0", "30px")},
			map[string][]fragRect{"a": {{-10, 0, 10, 20}}, "b": {{0, 0, 10, 20}}, "c": {{0, 20, 0, 30}}}},
		{"left then right float", "ltr", "100px", []marginSpec{floatSpec("a", "left", "150px", "20px"), floatSpec("b", "right", "150px", "20px")},
			map[string][]fragRect{"a": {{0, 0, 150, 20}}, "b": {{-50, 20, 150, 20}}}},
		{"zero-width right float after a left float", "ltr", "100px", []marginSpec{floatSpec("a", "left", "150px", "20px"), floatSpec("b", "right", "0", "20px")},
			map[string][]fragRect{"a": {{0, 0, 150, 20}}, "b": {{150, 0, 0, 20}}}},
		{"float after a zero-width float", "ltr", "100px", []marginSpec{floatSpec("a", "left", "150px", "20px"), floatSpec("b", "left", "0", "50px"), floatSpec("c", "left", "80px", "30px")},
			map[string][]fragRect{"a": {{0, 0, 150, 20}}, "b": {{150, 0, 0, 50}}, "c": {{0, 20, 80, 30}}}},
		{"zero-width flow-root after a left float", "ltr", "100px", []marginSpec{floatSpec("a", "left", "150px", "20px"), flowRootSpec("b", "0", "30px")},
			map[string][]fragRect{"a": {{0, 0, 150, 20}}, "b": {{150, 0, 0, 30}}}},
	} {
		t.Run(tt.direction+" "+tt.width+" "+tt.name, func(t *testing.T) {
			checkBoxesInContainer(t, tt.direction, tt.width, tt.boxes, tt.want)
		})
	}
}

// Which layout opportunity a float or a new formatting context goes to, and
// where in it: the border box of "box". TestNewFC_DroppedBelowFloat has the
// cases for block margins and columns.
func TestBlockLayout_LayoutOpportunities(t *testing.T) {
	smallFloat := func(id string) marginSpec { return floatSpec(id, "left", "10px", "10px") }
	// margin is an empty block with a block-start margin.
	margin := func(size string) marginSpec { return ms("", props("margin-top", size)) }
	for _, tt := range []struct {
		name, direction, width string
		boxes                  []marginSpec
		want                   fragRect
	}{
		// A float goes no higher than any float before it, in whichever block
		// that one is (FindLayoutOpportunityForFloat and LastFloatBlockStart,
		// floats_utils.cc:31-61 @ feb46ee808ab, :31-60 @ a9f50e522efa).
		{"zero-width float not above one that dropped", "ltr", "40px", []marginSpec{floatSpec("", "right", "100px", "50px"), floatSpec("", "left", "30px", "50px"), floatSpec("box", "left", "0px", "10px")},
			fragRect{30, 50, 0, 10}},
		{"float with a negative margin not above an earlier one", "ltr", "100px", []marginSpec{floatSpec("", "left", "150px", "20px"), floatSpec("", "left", "30px", "20px"), floatSpec("box", "left", "10px", "10px", "margin-left", "-10px")},
			fragRect{20, 20, 10, 10}},
		{"nested float not above the floats before its block", "ltr", "100px", []marginSpec{floatSpec("", "left", "60px", "20px"), floatSpec("", "left", "150px", "50px"), floatSpec("", "right", "0px", "10px"), ms("", props("margin-left", "60px", "width", "40px"), floatSpec("box", "right", "150px", "10px"))},
			fragRect{-50, 70, 150, 10}},
		{"float not above one in an earlier block", "ltr", "100px", []marginSpec{ms("", nil, floatSpec("", "left", "60px", "20px"), floatSpec("", "left", "60px", "50px")), floatSpec("box", "left", "10px", "10px")},
			fragRect{60, 20, 10, 10}},
		{"float beside floats further down", "ltr", "100px", []marginSpec{floatSpec("", "left", "60px", "20px"), floatSpec("", "left", "80px", "50px"), floatSpec("box", "left", "0px", "60px")},
			fragRect{80, 20, 0, 60}},
		// A new formatting context's margins are measured from the content box,
		// not from the floats, and its border box stays between the floats
		// (BlockLayoutAlgorithm::LayoutNewFormattingContext,
		// block_layout_algorithm.cc:2152-2161 and :2260-2273 @ feb46ee808ab,
		// :2135-2144 and :2243-2256 @ a9f50e522efa).
		{"flow-root pulled in by a margin-right, below a left float", "ltr", "100px", []marginSpec{floatSpec("", "left", "150px", "20px"), flowRootSpec("box", "50px", "30px", "margin-right", "-50px")},
			fragRect{0, 20, 50, 30}},
		{"flow-root pulled in by a margin-left, below a left float", "ltr", "100px", []marginSpec{floatSpec("", "left", "150px", "20px"), flowRootSpec("box", "50px", "30px", "margin-left", "-60px")},
			fragRect{-60, 20, 50, 30}},
		{"flow-root pulled in by a margin-right, below a right float", "ltr", "100px", []marginSpec{floatSpec("", "right", "150px", "20px"), flowRootSpec("box", "50px", "30px", "margin-right", "-50px")},
			fragRect{0, 20, 50, 30}},
		{"flow-root pulled in by a margin-left, below a right float", "rtl", "100px", []marginSpec{floatSpec("", "right", "150px", "20px"), flowRootSpec("box", "50px", "30px", "margin-left", "-50px")},
			fragRect{50, 20, 50, 30}},
		{"auto-width flow-root widened by its margin, below a left float", "ltr", "100px", []marginSpec{floatSpec("", "left", "150px", "20px"), flowRootSpec("box", "auto", "30px", "margin-left", "-20px")},
			fragRect{-20, 20, 120, 30}},
		{"negative margin does not fit a flow-root beside a float that fills the container", "ltr", "100px", []marginSpec{floatSpec("", "left", "100px", "20px"), flowRootSpec("box", "50px", "30px", "margin-right", "-50px")},
			fragRect{0, 20, 50, 30}},
		{"negative margin does not fit a flow-root beside a float in a zero-width container", "ltr", "0px", []marginSpec{floatSpec("", "left", "10px", "20px"), flowRootSpec("box", "10px", "30px", "margin-right", "-10px")},
			fragRect{0, 20, 10, 30}},
		{"zero-width flow-root with a margin beside a float", "ltr", "100px", []marginSpec{floatSpec("", "left", "150px", "20px"), flowRootSpec("box", "0px", "30px", "margin-left", "5px")},
			fragRect{150, 0, 0, 30}},
		{"zero-width flow-root with a margin beside a float", "rtl", "100px", []marginSpec{floatSpec("", "right", "150px", "20px"), flowRootSpec("box", "0px", "30px", "margin-right", "5px")},
			fragRect{-50, 0, 0, 30}},
		{"margin reaches past a float", "ltr", "100px", []marginSpec{floatSpec("", "left", "20px", "50px"), flowRootSpec("box", "auto", "30px", "margin-left", "30px")},
			fragRect{30, 0, 70, 30}},
		{"negative margin does not reach into a float", "ltr", "100px", []marginSpec{floatSpec("", "left", "30px", "50px"), flowRootSpec("box", "auto", "30px", "margin-left", "-20px")},
			fragRect{30, 0, 70, 30}},
		// Its auto margins share the space it was laid out in (:2226-2258 @
		// feb46ee808ab, :2209-2241 @ a9f50e522efa).
		{"auto margins beside a float", "ltr", "100px", []marginSpec{floatSpec("", "left", "20px", "50px"), flowRootSpec("box", "40px", "30px", "margin-left", "auto", "margin-right", "auto")},
			fragRect{40, 0, 40, 30}},
		{"auto margins and a fixed one beside a float", "ltr", "100px", []marginSpec{floatSpec("", "right", "20px", "50px"), flowRootSpec("box", "40px", "30px", "margin-left", "auto", "margin-right", "10px")},
			fragRect{40, 0, 40, 30}},
		{"auto margins below a float", "ltr", "100px", []marginSpec{floatSpec("", "left", "80px", "20px"), flowRootSpec("box", "40px", "30px", "margin-left", "auto", "margin-right", "auto")},
			fragRect{30, 20, 40, 30}},
		// It goes to the first opportunity it fits, also in height (:2197 @
		// feb46ee808ab, :2180 @ a9f50e522efa).
		{"auto-width flow-root below crossed floats", "ltr", "40px", []marginSpec{floatSpec("", "left", "60px", "50px"), floatSpec("", "right", "30px", "50px"), flowRootSpec("box", "auto", "20px")},
			fragRect{0, 50, 10, 20}},
		{"auto-width flow-root below crossed floats, right one first", "ltr", "40px", []marginSpec{floatSpec("", "right", "60px", "50px"), floatSpec("", "left", "30px", "50px"), flowRootSpec("box", "auto", "20px")},
			fragRect{30, 50, 10, 20}},
		{"auto-width flow-root below crossed floats", "rtl", "40px", []marginSpec{floatSpec("", "right", "60px", "50px"), floatSpec("", "left", "30px", "50px"), flowRootSpec("box", "auto", "20px")},
			fragRect{30, 50, 10, 20}},
		{"zero-width flow-root beside floats further down", "ltr", "100px", []marginSpec{floatSpec("", "left", "60px", "20px"), floatSpec("", "left", "150px", "50px"), flowRootSpec("box", "0px", "60px")},
			fragRect{150, 0, 0, 60}},
		{"flow-root exactly filling the space beside floats further down", "ltr", "100px", []marginSpec{floatSpec("", "left", "60px", "20px"), floatSpec("", "left", "80px", "50px"), flowRootSpec("box", "20px", "60px")},
			fragRect{80, 0, 20, 60}},
		{"auto-width flow-root narrows beside a float further down", "ltr", "100px", []marginSpec{floatSpec("", "left", "20px", "20px"), floatSpec("", "left", "60px", "50px", "clear", "left"), flowRootSpec("box", "auto", "60px")},
			fragRect{60, 0, 40, 60}},
		// Each opportunity is tried in turn: in the next one the child may be
		// less tall, and fit above the floats further down.
		{"flow-root narrows only as far as it fits", "ltr", "100px", []marginSpec{floatSpec("", "left", "20px", "20px"), floatSpec("", "left", "60px", "40px", "clear", "left"), floatSpec("", "left", "80px", "50px", "clear", "left"), flowRootSpec("box", "auto", "auto", "aspect-ratio", "1")},
			fragRect{60, 0, 40, 40}},
		{"flow-root narrows only as far as it fits, floats on both sides", "ltr", "100px", []marginSpec{floatSpec("", "left", "10px", "20px"), floatSpec("", "right", "30px", "40px", "clear", "left"), floatSpec("", "left", "70px", "50px", "clear", "both"), flowRootSpec("box", "auto", "auto", "aspect-ratio", "1")},
			fragRect{10, 0, 60, 60}},
		// Blink's lengths are LayoutUnits: 3.3px is 3.296875px, and
		// percentages that cancel out do so exactly.
		{"auto-width flow-root with a fractional margin fills the space beside a float", "ltr", "100px", []marginSpec{floatSpec("", "right", "30.3px", "20px"), flowRootSpec("box", "auto", "10px", "margin-left", "3.3px")},
			fragRect{3.296875, 0, 66.40625, 10}},
		{"auto-width flow-root fills the space beside a float with a fractional margin", "ltr", "100px", []marginSpec{floatSpec("", "left", "60px", "20px", "margin-right", "3.3px"), flowRootSpec("box", "auto", "10px")},
			fragRect{63.296875, 0, 36.703125, 10}},
		{"auto-width flow-root fills the space beside a float in fractional padding", "ltr", "100px", []marginSpec{ms("", props("padding-right", "3.3px"), floatSpec("", "left", "30px", "20px"), flowRootSpec("box", "auto", "10px"))},
			fragRect{30, 0, 66.703125, 10}},
		{"flow-root below a float with a fractional block margin", "ltr", "100px", []marginSpec{floatSpec("", "left", "10px", "10px", "margin-top", "10.35px"), flowRootSpec("box", "auto", "50px", "margin-left", "7.77px", "clear", "left")},
			fragRect{7.765625, 20.34375, 92.234375, 50}},
		{"clear with no float to clear, after a fractional margin", "ltr", "100px", []marginSpec{floatSpec("", "left", "10px", "10px"), ms("", props("margin-top", "10.9px", "height", "20px")), ms("box", props("clear", "right", "margin-top", "-5.6px", "height", "10px"))},
			fragRect{0, 25.296875, 100, 10}},
		{"flow-root beside a float whose percentage margin takes its width", "ltr", "100px", []marginSpec{floatSpec("", "left", "57%", "30px", "margin-left", "-57%"), flowRootSpec("box", "20px", "10px", "margin-left", "-60px")},
			fragRect{-60, 0, 20, 10}},
		{"float in the space a percentage margin leaves", "ltr", "100px", []marginSpec{floatSpec("", "left", "100%", "10px", "margin-right", "-29%"), floatSpec("box", "left", "29%", "10px")},
			fragRect{71, 0, 29, 10}},
		{"float pulled back by its percentage width", "ltr", "100px", []marginSpec{floatSpec("", "left", "100%", "10px"), floatSpec("box", "left", "29%", "10px", "margin-left", "-29%")},
			fragRect{71, 0, 29, 10}},
		{"below the floats that fill a shrink-to-fit float, one with a fractional margin", "ltr", "200px", []marginSpec{ms("", props("float", "left"), floatSpec("", "left", "50px", "10px", "margin-right", "-3.7px"), floatSpec("", "left", "50px", "10px"), floatSpec("box", "left", "10px", "10px", "clear", "left"))},
			fragRect{0, 10, 10, 10}},
		{"below the floats that fill a block with a fractional margin in a shrink-to-fit float", "ltr", "200px", []marginSpec{ms("", props("float", "left"), ms("", props("margin-left", "-3.7px"), floatSpec("", "left", "50px", "10px"), floatSpec("", "left", "50px", "10px")), floatSpec("box", "left", "10px", "10px", "clear", "left"))},
			fragRect{0, 10, 10, 10}},
		// A margin box of negative height takes no space (CreateExclusionArea,
		// floats_utils.cc:161-166 @ feb46ee808ab, :155-160 @ a9f50e522efa).
		{"auto-width flow-root after a float with a negative-height margin box", "ltr", "100px", []marginSpec{floatSpec("", "left", "100px", "20px", "margin-right", "-30px"), floatSpec("", "right", "150px", "20px", "margin-bottom", "-30px"), flowRootSpec("box", "auto", "60px")},
			fragRect{0, 20, 100, 60}},
		// Floats that meet further down close off the space above them
		// (is_closed_off in DerivedGeometry::Add, exclusion_space.cc:569-589 @
		// feb46ee808ab, :551-571 @ a9f50e522efa).
		{"space closed off by a float past it", "ltr", "0px", []marginSpec{floatSpec("", "left", "20px", "50px"), floatSpec("", "right", "60px", "10px"), ms("", props("margin-left", "20px", "width", "40px"), flowRootSpec("box", "10px", "0px", "margin-left", "5px"))},
			fragRect{25, 60, 10, 0}},
		{"space closed off by a float past it", "rtl", "0px", []marginSpec{floatSpec("", "right", "20px", "50px"), floatSpec("", "left", "60px", "10px"), ms("", props("direction", "rtl", "margin-right", "20px", "width", "40px"), flowRootSpec("box", "10px", "0px", "margin-right", "5px"))},
			fragRect{-35, 60, 10, 0}},
		{"space beside floats further down closed off by a float past it", "ltr", "100px", []marginSpec{floatSpec("", "left", "40px", "30px"), ms("", props("margin-left", "20px", "width", "10px"), floatSpec("", "left", "30px", "60px"), floatSpec("", "right", "60px", "60px")), flowRootSpec("box", "20px", "50px")},
			fragRect{0, 150, 20, 50}},
		{"space kept above a float that overlaps it", "ltr", "100px", []marginSpec{floatSpec("", "right", "100px", "50px"), floatSpec("", "left", "10px", "50px"), floatSpec("", "left", "20px", "30px"), flowRootSpec("box", "auto", "0px")},
			fragRect{0, 0, 0, 0}},
		// Until the margins that collapse through its block-start are known,
		// a block's offset, and that of the floats in it, is an estimate. The
		// floats go where the block ends up (HandleFloat and
		// NeedsAbortOnBfcBlockOffsetChange, block_layout_algorithm.cc:1748-1754
		// and :3908-3916 @ feb46ee808ab, :1732-1738 and :3839-3847 @
		// a9f50e522efa).
		{"below a float in a block whose margin collapses with the one before", "ltr", "100px", []marginSpec{ms("", props("height", "40px", "margin-bottom", "20px")), ms("", props("height", "10px", "margin-top", "20px"), smallFloat("")), smallFloat("box")},
			fragRect{0, 70, 10, 10}},
		{"below a float in a block whose margin collapses with a larger one before", "ltr", "100px", []marginSpec{ms("", props("height", "40px", "margin-bottom", "20px")), ms("", props("height", "10px", "margin-top", "10px"), smallFloat("")), smallFloat("box")},
			fragRect{0, 70, 10, 10}},
		{"below a float in a block whose margin collapses with its parent's", "ltr", "100px", []marginSpec{ms("", props("height", "40px")), ms("", props("margin-top", "20px"), ms("", props("height", "10px", "margin-top", "20px"), smallFloat("")), smallFloat("box"))},
			fragRect{0, 70, 10, 10}},
		{"below a float in a block whose margin collapses with those of two ancestors", "ltr", "100px", []marginSpec{ms("", props("height", "40px")), ms("", props("margin-top", "20px"), ms("", props("margin-top", "30px"), ms("", props("height", "10px", "margin-top", "10px"), smallFloat("")))), smallFloat("box")},
			fragRect{0, 80, 10, 10}},
		{"beside a float that moves up with its block", "ltr", "100px", []marginSpec{ms("", props("height", "40px")), ms("", nil, smallFloat(""), ms("", props("margin-top", "-20px"), smallFloat("box"), ms("", props("height", "60px"))))},
			fragRect{10, 20, 10, 10}},
		{"flow-root beside floats that move up with their blocks", "ltr", "100px", []marginSpec{ms("", props("height", "40px")), ms("", nil, smallFloat(""), ms("", props("margin-top", "-20px"), smallFloat(""), flowRootSpec("box", "30px", "10px")))},
			fragRect{20, 20, 30, 10}},
		{"beside a float in a self-collapsing block", "ltr", "100px", []marginSpec{ms("", props("height", "40px")), ms("", nil, ms("", props("margin-top", "10px"), floatSpec("", "right", "10px", "10px"))), floatSpec("box", "right", "10px", "40px")},
			fragRect{80, 50, 10, 40}},
		{"beside a float in nested self-collapsing blocks", "ltr", "100px", []marginSpec{ms("", props("height", "40px")), ms("", props("margin-top", "5px"), ms("", props("margin-top", "10px"), ms("", props("margin-top", "3px"), floatSpec("", "right", "10px", "10px")))), floatSpec("box", "right", "10px", "40px")},
			fragRect{80, 50, 10, 40}},
		// Empty blocks are laid out where the margins collapsing through them
		// put them, and the floats in them fit there (ForcedBfcBlockOffset in
		// FinishInflow, :2561-2583 @ feb46ee808ab, :2535-2557 @ a9f50e522efa).
		{"float in nested empty blocks with a negative margin", "ltr", "100px", []marginSpec{ms("", props("height", "30px"), smallFloat("")), ms("", nil, ms("", props("margin-top", "-20px"), smallFloat("box")))},
			fragRect{0, 10, 10, 10}},
		{"right float in nested empty blocks with a negative margin", "ltr", "100px", []marginSpec{ms("", props("height", "30px"), smallFloat("")), ms("", nil, ms("", props("margin-top", "-20px"), floatSpec("box", "right", "10px", "20px")))},
			fragRect{90, 10, 10, 20}},
		{"float in nested empty blocks does not fit beside one before them", "ltr", "100px", []marginSpec{ms("", props("height", "30px")), floatSpec("", "right", "10px", "35px"), ms("", nil, ms("", props("margin-top", "20px"), floatSpec("box", "left", "95px", "10px")))},
			fragRect{0, 65, 95, 10}},
		{"float in nested empty blocks clears one before them", "ltr", "100px", []marginSpec{ms("", props("height", "30px")), floatSpec("", "right", "10px", "35px"), ms("", nil, ms("", props("margin-top", "20px"), floatSpec("box", "left", "9px", "10px", "clear", "right")))},
			fragRect{0, 65, 9, 10}},
		{"float in nested empty blocks after a pending margin", "ltr", "100px", []marginSpec{ms("", props("height", "30px", "margin-bottom", "10px")), floatSpec("", "left", "10px", "20px"), ms("", nil, ms("", props("margin-top", "20px"), smallFloat("box")))},
			fragRect{10, 50, 10, 10}},
		{"float in a cleared block in an empty one, below the float it clears", "ltr", "100px", []marginSpec{floatSpec("", "left", "10px", "5px"), ms("", props("height", "30px")), ms("", nil, ms("", props("clear", "left", "margin-top", "-20px"), smallFloat("box")))},
			fragRect{0, 10, 10, 10}},
		{"float in a cleared block in an empty one, held down by the float it clears", "ltr", "100px", []marginSpec{floatSpec("", "left", "10px", "15px"), ms("", props("height", "30px")), ms("", nil, ms("", props("clear", "left", "margin-top", "-20px"), smallFloat("box")))},
			fragRect{0, 15, 10, 10}},
		{"float after a block whose margin clears the float, moved back up by a later margin", "ltr", "100px", []marginSpec{floatSpec("", "left", "10px", "45px"), ms("", props("height", "30px")), ms("", nil, ms("", props("clear", "left", "margin-top", "20px")), ms("", props("margin-top", "-15px"), smallFloat("box")))},
			fragRect{10, 35, 10, 10}},
		{"float in a block whose child's margin clears the float, moved back up by its own", "ltr", "100px", []marginSpec{floatSpec("", "left", "60px", "45px"), ms("", props("height", "30px")), ms("", nil, ms("", props("clear", "both", "margin-top", "10px", "margin-bottom", "-10px"), ms("", props("margin-top", "20px"), smallFloat("box"))))},
			fragRect{60, 40, 10, 10}},
		{"float held down in a cleared empty block with a negative margin inside", "ltr", "100px", []marginSpec{floatSpec("", "right", "95px", "5px"), ms("", props("clear", "both"), ms("", props("margin-top", "-20px"), smallFloat("box")))},
			fragRect{0, 5, 10, 10}},
		{"float held down in an empty block whose margins cancel out", "ltr", "100px", []marginSpec{floatSpec("", "right", "95px", "5px"), ms("", props("margin-top", "20px"), ms("", props("margin-top", "-20px"), smallFloat("box")))},
			fragRect{0, 5, 10, 10}},
		// A new formatting context pushed down by floats does not collapse its
		// margin with its parent's (HandleNewFormattingContext,
		// block_layout_algorithm.cc:1943-2008 @ feb46ee808ab, :1926-1991 @
		// a9f50e522efa).
		{"flow-root pushed below a float, out of its parent's margin", "ltr", "100px", []marginSpec{ms("", props("height", "40px", "margin-bottom", "5px")), floatSpec("", "left", "50px", "20px"), ms("", props("margin-top", "3px"), flowRootSpec("box", "80px", "10px", "margin-top", "10px"))},
			fragRect{0, 65, 80, 10}},
		// 19.99px is 19.984375px, which does not clear the float.
		{"margin that ends just above the float to clear", "ltr", "100px", []marginSpec{floatSpec("", "left", "10px", "20px"), ms("box", props("clear", "left", "margin-top", "19.99px", "height", "5px"))},
			fragRect{0, 20, 100, 5}},
		// Clearance past a float that waits for its block's offset settles that
		// offset at the margins before the cleared child, whose own margin then
		// has no effect (HasClearancePastAdjoiningFloats in HandleInflow and
		// HandleNewFormattingContext, block_layout_algorithm.cc:2327-2356 and
		// :1891-1898 @ feb46ee808ab, :2310-2339 and :1874-1881 @ a9f50e522efa).
		{"clears a float after a margin", "ltr", "100px", []marginSpec{ms("", nil, margin("50px"), smallFloat(""), ms("box", props("clear", "left", "margin-top", "100px", "height", "5px")))},
			fragRect{0, 60, 100, 5}},
		{"block whose child clears a float after a margin", "ltr", "100px", []marginSpec{ms("box", nil, margin("50px"), smallFloat(""), ms("", props("clear", "left", "height", "5px")))},
			fragRect{0, 50, 100, 15}},
		{"flow-root that clears a float after a margin", "ltr", "100px", []marginSpec{ms("", nil, margin("50px"), smallFloat(""), flowRootSpec("box", "30px", "5px", "clear", "left"))},
			fragRect{0, 60, 30, 5}},
		{"block whose empty child clears a float after a margin", "ltr", "100px", []marginSpec{ms("box", nil, margin("50px"), smallFloat(""), ms("", props("clear", "left", "margin-top", "-5px", "margin-bottom", "25px")))},
			fragRect{0, 50, 100, 35}},
		{"below an empty child that clears a float in a block with a margin", "ltr", "100px", []marginSpec{ms("", nil, ms("", props("margin-top", "50px"), smallFloat("")), ms("", props("clear", "left"))), ms("box", props("height", "10px"))},
			fragRect{0, 60, 100, 10}},
		// So does clearance past a float outside the block, when the child's
		// margins do not reach past it (FinishInflow, :2475-2483 @ feb46ee808ab,
		// :2457-2465 @ a9f50e522efa). A `clear` that moves nothing leaves the
		// margins collapsing.
		{"block whose child clears a float before the block", "ltr", "100px", []marginSpec{floatSpec("", "left", "40px", "60px"), ms("box", nil, margin("20px"), ms("", props("clear", "left", "margin-top", "30px", "height", "5px")))},
			fragRect{0, 20, 100, 45}},
		{"float in a block whose child clears one before the block", "ltr", "100px", []marginSpec{floatSpec("", "left", "40px", "60px"), ms("", nil, margin("20px"), floatSpec("box", "right", "10px", "10px"), ms("", props("clear", "left", "height", "5px")))},
			fragRect{90, 20, 10, 10}},
		{"float in a block whose child has a margin past the float to clear", "ltr", "100px", []marginSpec{floatSpec("", "left", "40px", "20px"), ms("", nil, floatSpec("box", "right", "10px", "10px"), ms("", props("clear", "left", "margin-top", "30px", "height", "5px")))},
			fragRect{90, 30, 10, 10}},
		{"block whose empty child has a margin past the float to clear", "ltr", "100px", []marginSpec{floatSpec("", "left", "40px", "60px"), ms("box", nil, margin("20px"), ms("", props("clear", "left", "margin-top", "70px")))},
			fragRect{0, 70, 100, 0}},
		// A float that waits for its block's offset waits in the blocks nested
		// there too: their margins move it, and they have clearance past it
		// (SetAdjoiningObjectTypes in CreateConstraintSpaceForChild,
		// block_layout_algorithm.cc:3623-3626 @ feb46ee808ab, :3568-3571 @
		// a9f50e522efa).
		{"nested child clears its grandparent's float", "ltr", "100px", []marginSpec{ms("", nil, smallFloat(""), ms("", nil, ms("box", props("clear", "left", "margin-top", "30px", "height", "5px"))))},
			fragRect{0, 10, 100, 5}},
		{"nested child clears its great-grandparent's float", "ltr", "100px", []marginSpec{ms("", nil, smallFloat(""), ms("", nil, ms("", nil, ms("box", props("clear", "left", "margin-top", "30px", "height", "5px")))))},
			fragRect{0, 10, 100, 5}},
		{"nested empty child clears its grandparent's float", "ltr", "100px", []marginSpec{ms("", nil, smallFloat(""), ms("", nil, ms("box", props("clear", "left", "margin-top", "30px"))))},
			fragRect{0, 10, 100, 0}},
		{"nested flow-root clears its grandparent's float", "ltr", "100px", []marginSpec{ms("", nil, smallFloat(""), ms("", nil, flowRootSpec("box", "auto", "5px", "clear", "left", "margin-top", "30px")))},
			fragRect{0, 10, 100, 5}},
		{"nested child clears its grandparent's float after a margin", "ltr", "100px", []marginSpec{ms("", nil, floatSpec("", "left", "10px", "40px"), ms("", nil, margin("20px"), ms("box", props("clear", "left", "height", "5px"))))},
			fragRect{0, 60, 100, 5}},
		{"float whose block's nested child clears it after a margin", "ltr", "100px", []marginSpec{ms("", nil, floatSpec("box", "left", "10px", "40px"), ms("", nil, margin("20px"), ms("", props("clear", "left", "height", "5px"))))},
			fragRect{0, 20, 10, 40}},
		{"flow-root beside its grandparent's float, after a margin", "ltr", "100px", []marginSpec{ms("", nil, floatSpec("", "left", "40px", "60px"), ms("", nil, ms("", props("margin-top", "30px", "height", "10px")), flowRootSpec("box", "auto", "10px", "margin-top", "25px")))},
			fragRect{40, 65, 60, 10}},
		{"clears its grandparent's float after a block with a margin", "ltr", "100px", []marginSpec{ms("", nil, floatSpec("", "left", "40px", "40px"), ms("", nil, ms("", props("margin-top", "30px", "height", "10px")), ms("box", props("clear", "left", "height", "5px"))))},
			fragRect{0, 70, 100, 5}},
		// Clearance puts the block-start of the child's content at the end of
		// the floats, whatever margins collapse up through it.
		{"flow-root with a negative margin in a block that clears a float", "ltr", "100px", []marginSpec{ms("", props("padding-top", "1px"), floatSpec("", "left", "40px", "25px"), ms("", props("clear", "left"), flowRootSpec("box", "auto", "20px", "margin-top", "-10px")))},
			fragRect{0, 26, 100, 20}},
		{"float in a block with a negative margin in one that clears a float", "ltr", "100px", []marginSpec{ms("", props("padding-top", "1px"), floatSpec("", "left", "40px", "25px"), ms("", props("clear", "left"), ms("", props("margin-top", "-10px", "height", "20px"), smallFloat("box"))))},
			fragRect{0, 26, 10, 10}},
		{"float after a block with a negative margin in one that clears a float", "ltr", "100px", []marginSpec{ms("", props("padding-top", "1px"), floatSpec("", "left", "40px", "25px"), ms("", props("clear", "left"), ms("", props("margin-top", "-10px", "height", "5px")), floatSpec("box", "left", "70px", "10px")))},
			fragRect{0, 31, 70, 10}},
		{"flow-root after a margin in a block that clears one of two floats", "ltr", "100px", []marginSpec{ms("", props("padding-top", "1px"), floatSpec("", "left", "40px", "25px"), floatSpec("", "right", "40px", "40px"), ms("", props("clear", "left"), ms("", props("margin-top", "30px", "height", "1px")), flowRootSpec("box", "auto", "5px")))},
			fragRect{0, 32, 60, 5}},
		// The space keeps this block's own floats where they are, not where
		// the child knew them before its offset was settled.
		{"flow-root after a cleared child with a negative margin inside", "ltr", "100px", []marginSpec{ms("", props("padding-top", "1px"), floatSpec("", "left", "40px", "60px"), ms("", nil, margin("20px"), floatSpec("", "right", "10px", "10px"), ms("", props("clear", "left", "margin-top", "70px"), ms("", props("margin-top", "-50px", "height", "5px")))), flowRootSpec("box", "auto", "20px"))},
			fragRect{0, 66, 100, 20}},
		// An empty child has clearance if its margins, taken from the start of
		// its parent's border box, end above the float's end. They then stay
		// in the parent (FinishInflow, :2465-2483 @ feb46ee808ab, :2447-2465 @
		// a9f50e522efa).
		{"block whose last, empty child's margins end where the float to clear does", "ltr", "100px", []marginSpec{ms("box", nil, ms("", props("height", "5px")), floatSpec("", "left", "40px", "20px"), ms("", props("clear", "both"), margin("20px")))},
			fragRect{0, 0, 100, 25}},
		{"block with padding whose empty child's margin ends where the float to clear does", "ltr", "100px", []marginSpec{ms("box", props("padding-top", "1px"), floatSpec("", "left", "40px", "20px"), ms("", props("clear", "both", "margin-top", "20px")))},
			fragRect{0, 0, 100, 21}},
		{"block whose empty child's margin ends past the float to clear by less than its offset", "ltr", "100px", []marginSpec{ms("box", nil, ms("", props("height", "5px")), floatSpec("", "left", "40px", "20px"), ms("", props("clear", "both", "margin-top", "24px")))},
			fragRect{0, 0, 100, 29}},
		// The margins that collapse up through the child count as its own.
		{"clears a float with a margin inside", "ltr", "100px", []marginSpec{floatSpec("", "left", "40px", "30px"), ms("box", props("clear", "left"), ms("", props("margin-top", "5px", "height", "5px")))},
			fragRect{0, 30, 100, 5}},
		{"margin inside that reaches past the float to clear", "ltr", "100px", []marginSpec{floatSpec("", "left", "40px", "30px"), ms("box", props("clear", "left", "margin-top", "20px"), ms("", props("margin-top", "40px", "height", "5px")))},
			fragRect{0, 40, 100, 5}},
		// A block that has a size, but nothing in it to settle its offset, is
		// itself moved by the margins in it (FinishLayout, :1306-1318 and
		// :1430-1441 @ feb46ee808ab, :1307-1319 and :1409-1420 @
		// a9f50e522efa). They collapse through one without a size.
		{"block with a height, a margin and a float", "ltr", "100px", []marginSpec{ms("box", props("height", "100px"), margin("20px"), smallFloat(""))},
			fragRect{0, 20, 100, 100}},
		{"float in a block with a height and a margin", "ltr", "100px", []marginSpec{ms("", props("height", "100px"), margin("20px"), smallFloat("box"))},
			fragRect{0, 20, 10, 10}},
		{"float in a block with a min-height and a margin", "ltr", "100px", []marginSpec{ms("", props("min-height", "100px"), margin("20px"), smallFloat("box"))},
			fragRect{0, 20, 10, 10}},
		{"block with padding below a margin and a float", "ltr", "100px", []marginSpec{ms("box", props("padding-bottom", "10px"), margin("20px"), smallFloat(""))},
			fragRect{0, 20, 100, 10}},
		{"below a zero-height block with a margin and a float", "ltr", "100px", []marginSpec{ms("", props("height", "0px"), margin("20px"), smallFloat("")), ms("box", props("height", "10px"))},
			fragRect{0, 20, 100, 10}},
		// The static position of an out-of-flow box leaves out the margins that
		// move its block, and an inline-level one is beside the floats there
		// (HandleOutOfFlowPositioned, :1671-1703 @ feb46ee808ab, :1656-1688 @
		// a9f50e522efa).
		{"inline-level abspos after a margin and a float", "ltr", "100px", []marginSpec{ms("", props("position", "relative"), ms("", nil, margin("20px"), smallFloat(""), ms("box", props("position", "absolute", "display", "inline", "width", "5px", "height", "5px")), ms("", props("height", "10px"))))},
			fragRect{10, 20, 5, 5}},
		{"abspos after a margin", "ltr", "100px", []marginSpec{ms("", props("position", "relative"), ms("", nil, margin("20px"), ms("box", props("position", "absolute", "width", "5px", "height", "5px")), ms("", props("height", "10px"))))},
			fragRect{0, 20, 5, 5}},
	} {
		t.Run(tt.direction+" "+tt.width+" "+tt.name, func(t *testing.T) {
			checkBoxesInContainer(t, tt.direction, tt.width, tt.boxes, map[string][]fragRect{"box": {tt.want}})
		})
	}
}
