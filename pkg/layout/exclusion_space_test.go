package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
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

		// Not FindLayoutOpportunity's rule but that of the new formatting
		// contexts louis14 places with the same search: the opportunity
		// must be tall enough too (LayoutNewFormattingContext,
		// block_layout_algorithm.cc:2197 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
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

// Floats and new formatting contexts in containers narrower than they are.
// The border boxes, relative to the container, are Chrome 158's.
func TestBlockLayout_BoxesWiderThanContainer(t *testing.T) {
	float := func(id, side, width, height string) marginSpec {
		return ms(id, props("float", side, "width", width, "height", height))
	}
	flowRoot := func(id, width, height string) marginSpec {
		return ms(id, props("display", "flow-root", "width", width, "height", height))
	}
	left := func(id string) marginSpec { return float(id, "left", "10px", "20px") }
	right := func(id string) marginSpec { return float(id, "right", "10px", "20px") }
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
		{"flow-root after a left float", "ltr", "0", []marginSpec{left("a"), flowRoot("b", "10px", "30px")},
			map[string][]fragRect{"a": {{0, 0, 10, 20}}, "b": {{0, 20, 10, 30}}}},
		{"flow-root after a right float", "ltr", "0", []marginSpec{right("a"), flowRoot("b", "10px", "30px")},
			map[string][]fragRect{"a": {{-10, 0, 10, 20}}, "b": {{0, 0, 10, 30}}}},
		{"zero-width flow-root after a left float", "ltr", "0", []marginSpec{left("a"), flowRoot("b", "0", "30px")},
			map[string][]fragRect{"a": {{0, 0, 10, 20}}, "b": {{10, 0, 0, 30}}}},
		{"zero-width flow-root after crossed floats", "ltr", "0", []marginSpec{right("a"), left("b"), flowRoot("c", "0", "30px")},
			map[string][]fragRect{"a": {{-10, 0, 10, 20}}, "b": {{0, 0, 10, 20}}, "c": {{0, 20, 0, 30}}}},
		{"left then right float", "ltr", "100px", []marginSpec{float("a", "left", "150px", "20px"), float("b", "right", "150px", "20px")},
			map[string][]fragRect{"a": {{0, 0, 150, 20}}, "b": {{-50, 20, 150, 20}}}},
		{"zero-width right float after a left float", "ltr", "100px", []marginSpec{float("a", "left", "150px", "20px"), float("b", "right", "0", "20px")},
			map[string][]fragRect{"a": {{0, 0, 150, 20}}, "b": {{150, 0, 0, 20}}}},
		{"float after a zero-width float", "ltr", "100px", []marginSpec{float("a", "left", "150px", "20px"), float("b", "left", "0", "50px"), float("c", "left", "80px", "30px")},
			map[string][]fragRect{"a": {{0, 0, 150, 20}}, "b": {{150, 0, 0, 50}}, "c": {{0, 20, 80, 30}}}},
		{"zero-width flow-root after a left float", "ltr", "100px", []marginSpec{float("a", "left", "150px", "20px"), flowRoot("b", "0", "30px")},
			map[string][]fragRect{"a": {{0, 0, 150, 20}}, "b": {{150, 0, 0, 30}}}},
	} {
		t.Run(tt.direction+" "+tt.width+" "+tt.name, func(t *testing.T) {
			fragment, ids := layoutInFlowRoot(t, ms("container",
				props("display", "flow-root", "direction", tt.direction, "width", tt.width), tt.boxes...))
			checkRectsFrom(t, borderBoxRectsByID(fragment, ids), tt.want, "Chrome 158")
		})
	}
}
