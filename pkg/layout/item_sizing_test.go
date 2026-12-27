package layout

import (
	"fmt"
	"testing"
)

type itemSizingCase struct {
	container, style string
	text             string // the item's content, instead of a 30x10 block
	// The item's border box and its container's size, both in Chrome 159.
	want, wantContainer string
}

func runItemSizingCases(t *testing.T, cases []itemSizingCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.container+"/"+tc.style, func(t *testing.T) {
			content := tc.text
			if content == "" {
				content = `<b style="display:block;width:30px;height:10px"></b>`
			}
			fl := layoutFallbackHTML(t, `<!DOCTYPE html><style>
				body { margin: 0; font: 16px/20px Ahem }
				section { position: relative; width: 600px; display: flow-root }
			</style><section><div id=c style="`+tc.container+`"><div id=b style="`+tc.style+`">`+content+`</div></div></section>`, nil)
			container := findBox(fl.root, byID("c"))
			if container == nil {
				t.Fatal("no container box")
			}
			if got := boxRect(findBox(container, byID("b"))); got != tc.want {
				t.Errorf("the item is at %s, Chrome 159 has %s", got, tc.want)
			}
			if got := fmt.Sprintf("%gx%g", container.Width, container.Height); got != tc.wantContainer {
				t.Errorf("the container is %s, Chrome 159 has %s", got, tc.wantContainer)
			}
		})
	}
}

// A grid item fills or shrinks to its grid area less its margins, in the layout
// that sizes the rows too. The area is the item's available size
// (GridLayoutAlgorithm::CreateConstraintSpace, core/layout/grid/
// grid_layout_algorithm.cc:1358-1408), and the item's length takes the margins
// off (ResolveInlineLengthInternal, core/layout/length_utils.cc:46-64 and
// :143-146). Both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestGridItemInlineSizeLessMargins(t *testing.T) {
	runItemSizingCases(t, []itemSizingCase{
		{container: "display:grid;width:200px", style: "margin:2px 5px 3px 7px", want: "7,2 188x10", wantContainer: "200x15"},
		{container: "display:grid;width:200px", style: "margin:5%", want: "10,10 180x10", wantContainer: "200x30"},
		{container: "display:grid;width:200px", style: "margin:0 -10px", want: "-10,0 220x10", wantContainer: "200x10"},
		{container: "display:grid;width:200px", style: "margin:0 auto", want: "85,0 30x10", wantContainer: "200x10"},
		{container: "display:grid;width:200px", style: "margin:0 150px", want: "150,0 30x10", wantContainer: "200x10"},
		{container: "display:grid;width:200px", style: "margin:4px;display:flex", want: "4,4 192x10", wantContainer: "200x18"},
		{container: "display:grid;width:200px", style: "margin:4px 6px;writing-mode:vertical-rl", want: "6,4 188x10", wantContainer: "200x18"},
		{container: "display:grid;width:200px", style: "margin:4px;display:table", want: "4,4 192x10", wantContainer: "200x18"},
		{container: "display:grid;width:200px", style: "margin:4px;aspect-ratio:2", want: "4,4 192x96", wantContainer: "200x104"},
		{container: "display:grid;width:200px", style: "margin:4px;max-width:50%", want: "4,4 100x10", wantContainer: "200x18"},
		{container: "display:grid;width:200px", style: "margin:4px;width:50%", want: "4,4 100x10", wantContainer: "200x18"},
		{container: "display:grid;width:200px;grid-template-columns:80px 60px", style: "margin:2px 5px 3px 7px", want: "7,2 68x10", wantContainer: "200x15"},
		{container: "display:grid;width:200px;grid-template-columns:80px 60px", style: "margin:4px", text: "aa bb cc dd", want: "4,4 72x80", wantContainer: "200x88"},
		{container: "display:grid;width:200px;grid-template-columns:80px 60px", style: "margin:4px;width:fit-content", text: "aa bb cc dd", want: "4,4 72x80", wantContainer: "200x88"},
		{container: "display:inline-grid;grid-template-columns:min-content", style: "margin:2px 5px 3px 7px", want: "7,5 30x10", wantContainer: "42x15"},
		{container: "display:inline-grid;grid-template-columns:min-content", style: "margin:5%", want: "1.5,5 27x10", wantContainer: "30x13"},
		{container: "display:inline-grid;grid-template-columns:min-content", style: "margin:4px", text: "aa bb cc dd", want: "4,4 32x80", wantContainer: "40x88"},
		{container: "display:grid;width:200px;justify-items:start", style: "margin:2px 5px 3px 7px", want: "7,2 30x10", wantContainer: "200x15"},
		{container: "display:grid;width:200px;justify-items:start", style: "margin:4px", text: "aa bb cc dd", want: "4,4 176x20", wantContainer: "200x28"},
		{container: "display:grid;width:200px;justify-items:end", style: "margin:2px 5px 3px 7px", want: "165,2 30x10", wantContainer: "200x15"},
		{container: "display:grid;width:200px;direction:rtl", style: "margin:2px 5px 3px 7px", want: "7,2 188x10", wantContainer: "200x15"},
		{container: "display:grid;width:200px;direction:rtl", style: "margin:0 150px", want: "20,0 30x10", wantContainer: "200x10"},
		{container: "display:grid;writing-mode:vertical-lr;width:100px;height:90px", style: "margin:2px 5px 3px 7px", want: "7,2 88x85", wantContainer: "100x90"},
		{container: "display:grid;writing-mode:vertical-lr;width:100px;height:90px", style: "margin:4px", text: "aa bb cc dd", want: "4,4 92x82", wantContainer: "100x90"},
		{container: "display:grid;width:200px;height:60px", style: "margin:2px 5px 3px 7px", want: "7,2 188x55", wantContainer: "200x60"},
	})
}

// The percentage block sizes of a grid item, its limits too, resolve against the
// whole grid area, its margins not taken off, whether it stretches or not
// (GridLayoutAlgorithm::CreateConstraintSpace,
// core/layout/grid/grid_layout_algorithm.cc:1395 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestGridItemPercentageBlockSizes(t *testing.T) {
	const grid = "display:grid;grid-template:60px / 60px"
	runItemSizingCases(t, []itemSizingCase{
		{container: grid, style: "margin:3px;height:50%", want: "3,3 54x30", wantContainer: "600x60"},
		{container: grid, style: "margin:3px;height:100%", want: "3,3 54x60", wantContainer: "600x60"},
		{container: grid, style: "margin:3px;height:calc(50% + 1px)", want: "3,3 54x31", wantContainer: "600x60"},
		{container: grid, style: "margin:10%;height:50%", want: "6,6 48x30", wantContainer: "600x60"},
		{container: grid, style: "margin:3px;height:50%;aspect-ratio:1", want: "3,3 30x30", wantContainer: "600x60"},
		{container: grid, style: "margin:3px;max-height:50%", want: "3,3 54x30", wantContainer: "600x60"},
		{container: grid, style: "margin:3px;min-height:100%", want: "3,3 54x60", wantContainer: "600x60"},
		{container: grid, style: "margin:3px;height:50%;writing-mode:vertical-lr", want: "3,3 54x30", wantContainer: "600x60"},
		{container: grid + ";writing-mode:vertical-lr", style: "margin:3px;width:50%", want: "3,3 30x54", wantContainer: "60x60"},
		{container: grid + ";align-items:end", style: "margin:3px 0 9px;height:50%", want: "0,21 60x30", wantContainer: "600x60"},
		{container: "display:grid;grid-template-columns:60px", style: "margin:3px;height:50%", want: "3,3 54x8", wantContainer: "600x16"},
		{container: "display:grid;grid-template-columns:60px;height:100px", style: "margin:3px;height:50%", want: "3,3 54x50", wantContainer: "600x100"},
		{container: grid + ";align-items:start", style: "max-height:10%", want: "0,0 60x6", wantContainer: "600x60"},
		{container: grid + ";align-items:start", style: "min-height:50%", want: "0,0 60x30", wantContainer: "600x60"},
		{container: grid + ";align-items:center", style: "margin:3px;min-height:50%", want: "3,15 54x30", wantContainer: "600x60"},
		{container: grid + ";align-items:start;height:200px", style: "min-height:50%", want: "0,0 60x30", wantContainer: "600x200"},
		{container: grid + ";align-items:start;justify-items:start", style: "min-height:50%;aspect-ratio:1", want: "0,0 30x30", wantContainer: "600x60"},
		{container: "display:grid;grid-template-columns:60px;align-items:start", style: "max-height:50%", want: "0,0 60x5", wantContainer: "600x10"},
	})
}

// The used margins of a grid item, which getComputedStyle returns, are the ones
// the grid resolved against the grid area (GridLayoutAlgorithm::PlaceGridItems,
// core/layout/grid/grid_layout_algorithm.cc:1851-1877 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), not against the room left without
// them. The margins, top, right, bottom and left, are Chrome 159's.
func TestGridItemUsedPercentageMargins(t *testing.T) {
	const grid = "display:grid;width:200px"
	for _, tc := range []struct{ container, style, want string }{
		{grid, "margin:0 10%", "0 20 0 20"},
		{grid, "margin:0 10%;width:50px", "0 20 0 20"},
		{grid, "margin:0 auto;width:50px", "0 0 0 0"},
		{grid, "margin:5% 10%;display:flex", "10 20 10 20"},
		{grid, "margin:0 10%;display:grid", "0 20 0 20"},
		{grid, "margin:0 10%;display:grid;grid-template-columns:subgrid", "0 20 0 20"},
		{grid, "margin:0 10%;column-count:2", "0 20 0 20"},
		{grid, "margin:0 10%;writing-mode:vertical-rl", "0 20 0 20"},
		{grid + ";justify-items:center", "margin:0 10%;display:table", "0 20 0 20"},
		{grid + ";height:100px;writing-mode:vertical-lr", "margin:10%", "10 10 10 10"},
	} {
		t.Run(tc.container+"/"+tc.style, func(t *testing.T) {
			for _, columns := range []string{"", "columns:2;width:420px;column-gap:20px;height:50px"} {
				fl := layoutFallbackHTML(t, `<!DOCTYPE html><style>body { font: 16px/20px Ahem }</style>
					<section style="`+columns+`"><div style="`+tc.container+`"><div id=b style="`+tc.style+`">x</div></div></section>`, nil)
				item := findBox(fl.root, byID("b"))
				if item == nil {
					t.Fatal("no box for the item")
				}
				m := item.Margin
				if got := fmt.Sprintf("%g %g %g %g", m.Top, m.Right, m.Bottom, m.Left); got != tc.want {
					t.Errorf("section style %q: the used margins are %s, Chrome 159 has %s", columns, got, tc.want)
				}
			}
		})
	}
}

// A percentage max-width limits a box's final size and not its contributions,
// which have no percentage resolution inline-size, so its shrink-to-fit
// container is as wide as without it (MinMaxConstraintSpaceBuilder::
// SetPercentageResolutionBlockSize, core/layout/constraint_space_builder.h:
// 743-745 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestPercentageMaxWidthInShrinkToFitContainer(t *testing.T) {
	runItemSizingCases(t, []itemSizingCase{
		{container: "float:left", style: "display:block;max-width:50%", want: "0,0 15x10", wantContainer: "30x10"},
		{container: "float:left", style: "display:inline-block;max-width:50%", want: "0,5 15x10", wantContainer: "30x20"},
		{container: "float:left", style: "display:inline-block;max-width:50%;width:60px", want: "0,5 30x10", wantContainer: "60x20"},
		{container: "display:inline-block", style: "display:inline-flex;max-width:50%", want: "0,5 15x10", wantContainer: "30x20"},
		{container: "width:min-content", style: "display:inline-block;max-width:50%", want: "0,5 15x10", wantContainer: "30x20"},
		{container: "width:max-content", style: "display:inline-grid;max-width:50%", want: "0,5 15x10", wantContainer: "30x20"},
		{container: "position:absolute", style: "display:inline-table;max-width:50%;width:60px", want: "0,5 30x10", wantContainer: "60x20"},
		{container: "display:table-cell", style: "display:inline-block;max-width:50%", want: "0,5 15x10", wantContainer: "30x20"},
		{container: "display:inline-grid", style: "display:block;max-width:50%", want: "0,5 15x10", wantContainer: "30x10"},
		{container: "display:inline-grid", style: "display:block;max-width:50%;width:60px", want: "0,5 30x10", wantContainer: "60x10"},
		{container: "display:inline-flex", style: "display:block;max-width:50%", want: "0,5 15x10", wantContainer: "30x10"},
		{container: "display:inline-flex", style: "display:block;max-width:calc(50% + 5px)", want: "0,5 20x10", wantContainer: "30x10"},
		{container: "display:inline-flex", style: "display:flex;max-width:calc(50% + 5px)", want: "0,5 20x10", wantContainer: "30x10"},
		{container: "float:left", style: "display:inline-block;min-width:50%", want: "0,5 30x10", wantContainer: "30x20"},
	})
}

// contain-intrinsic-size gives a size-contained flex container its content block
// size (CalculateIntrinsicBlockSizeIgnoringChildren, core/layout/
// length_utils.cc:1939-1967 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlexContainerContainIntrinsicBlockSize(t *testing.T) {
	runItemSizingCases(t, []itemSizingCase{
		{style: "display:flex;contain:size;contain-intrinsic-size:40px 50px", want: "0,0 600x50", wantContainer: "600x50"},
		{style: "display:flex;contain:size;contain-intrinsic-height:50px;padding:3px", want: "0,0 600x56", wantContainer: "600x56"},
		{style: "display:flex;contain:size;contain-intrinsic-width:50px", want: "0,0 600x0", wantContainer: "600x0"},
		{style: "display:flex;contain:size;contain-intrinsic-size:40px 50px;max-height:20px", want: "0,0 600x20", wantContainer: "600x20"},
		{style: "display:flex;contain:size;contain-intrinsic-size:40px 50px;min-height:70px", want: "0,0 600x70", wantContainer: "600x70"},
		{style: "display:flex;contain:size;contain-intrinsic-size:40px 50px;height:25px", want: "0,0 600x25", wantContainer: "600x25"},
		{style: "display:inline-flex;contain:size;contain-intrinsic-size:40px 50px", want: "0,5 40x50", wantContainer: "600x55"},
		{style: "display:flex;flex-direction:column;contain:size;contain-intrinsic-size:40px 50px", want: "0,0 600x50", wantContainer: "600x50"},
		{style: "display:flex;writing-mode:vertical-rl;contain:size;contain-intrinsic-size:40px 50px", want: "0,0 40x50", wantContainer: "600x50"},
		{container: "display:flex", style: "display:flex;contain:size;contain-intrinsic-size:40px 50px", want: "0,0 40x50", wantContainer: "600x50"},
		{container: "display:grid;width:200px", style: "display:flex;contain:size;contain-intrinsic-size:40px 50px", want: "0,0 200x50", wantContainer: "200x50"},
	})
}

// A size-contained flex item has no automatic minimum size
// (FlexLayoutAlgorithm::ShouldApplyAutoMinSize, core/layout/flex/
// flex_layout_algorithm.cc:427-429 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so its ratio or the container can
// make it smaller than its contain-intrinsic-size.
func TestSizeContainedFlexItemAutoMinimumSize(t *testing.T) {
	const contained = "display:flex;contain:size;contain-intrinsic-size:8px 12px"
	const column = "display:flex;flex-direction:column"
	runItemSizingCases(t, []itemSizingCase{
		{container: column + ";align-items:start", style: contained + ";aspect-ratio:1", want: "0,0 8x8", wantContainer: "600x8"},
		{container: column + ";align-items:start", style: contained + ";aspect-ratio:1;width:10px", want: "0,0 10x10", wantContainer: "600x10"},
		{container: column + ";height:5px", style: contained, want: "0,0 600x5", wantContainer: "600x5"},
		{container: "display:flex;width:5px", style: contained, want: "0,0 5x12", wantContainer: "5x12"},
	})
}

// min-height: min-content on an item of a column is the block size of its
// content and not the automatic minimum size, which is for min-height: auto
// alone (FlexLayoutAlgorithm::ShouldApplyAutoMinSize, core/layout/flex/
// flex_layout_algorithm.cc:438-440 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlexItemMinHeightMinContent(t *testing.T) {
	const column = "display:flex;flex-direction:column;height:5px"
	runItemSizingCases(t, []itemSizingCase{
		{container: column, style: "min-height:min-content;overflow:hidden", want: "0,0 600x10", wantContainer: "600x5"},
		{container: column, style: "min-height:min-content;height:4px", want: "0,0 600x10", wantContainer: "600x5"},
		{container: column, style: "min-height:min-content;padding:3px;box-sizing:border-box;height:7px", want: "0,0 600x16", wantContainer: "600x5"},
		{container: column, style: "min-height:min-content;aspect-ratio:1;width:8px", want: "0,0 8x8", wantContainer: "600x5"},
		{container: column, style: "min-height:min-content;flex-basis:3px;max-height:6px", want: "0,0 600x10", wantContainer: "600x5"},
		{container: column, style: "min-height:min-content;display:flex;contain:size;contain-intrinsic-size:8px 12px", want: "0,0 600x12", wantContainer: "600x5"},
	})
}

// The items of a row are aligned in, and stretched to, the block size the
// container ends up with, which size containment, min-height and max-height
// decide: the total block size is computed before the items get their final
// positions (FlexLayoutAlgorithm::LayoutInternal, core/layout/flex/
// flex_layout_algorithm.cc:1267-1269, and GiveItemsFinalPositionAndSize,
// :1724-1752, both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlexRowItemsInFinalBlockSize(t *testing.T) {
	const contained = ";contain:size;contain-intrinsic-size:40px 50px"
	runItemSizingCases(t, []itemSizingCase{
		{container: "display:flex" + contained, want: "0,0 30x50", wantContainer: "600x50"},
		{container: "display:flex;align-items:center" + contained, want: "0,20 30x10", wantContainer: "600x50"},
		{container: "display:flex;align-items:center" + contained, style: "height:50%", want: "0,20 30x10", wantContainer: "600x50"},
		{container: "display:flex;align-items:end" + contained, want: "0,40 30x10", wantContainer: "600x50"},
		{container: "display:flex;align-items:center;padding:3px;border:2px solid" + contained, want: "5,25 30x10", wantContainer: "600x60"},
		{container: "display:flex;align-items:center;max-height:30px" + contained, want: "0,10 30x10", wantContainer: "600x30"},
		{container: "display:flex;align-items:center;min-height:70px" + contained, want: "0,30 30x10", wantContainer: "600x70"},
		{container: "display:flex;align-items:center;height:24px" + contained, want: "0,7 30x10", wantContainer: "600x24"},
		{container: "display:flex;align-items:center;contain:size", want: "0,-5 30x10", wantContainer: "600x0"},
		{container: "display:flex;align-items:center;writing-mode:vertical-rl" + contained, want: "5,0 30x10", wantContainer: "40x50"},
		{container: "display:flex;flex-direction:column;justify-content:center" + contained, want: "0,0 600x10", wantContainer: "600x50"},
		{container: "display:flex;flex-wrap:wrap" + contained, want: "0,0 30x50", wantContainer: "600x50"},
		{container: "display:flex;flex-wrap:wrap;align-items:center" + contained, want: "0,20 30x10", wantContainer: "600x50"},
		{container: "display:flex;flex-wrap:wrap;align-content:end" + contained, want: "0,40 30x10", wantContainer: "600x50"},
		{container: "display:flex;flex-wrap:wrap;align-items:center;contain:size", want: "0,0 30x10", wantContainer: "600x0"},
		{container: "display:flex;flex-wrap:wrap;min-height:70px", want: "0,0 30x70", wantContainer: "600x70"},
		{container: "display:flex;flex-wrap:wrap;align-items:center;min-height:70px", want: "0,30 30x10", wantContainer: "600x70"},
	})
}

// A percentage in a math function counts in the minimum main size of a flex
// item as a plain percentage does: against the container's content box
// (BuildSpaceForLayout, core/layout/flex/flex_layout_algorithm.cc:720 and
// :802 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlexItemPercentageMathMinMainSize(t *testing.T) {
	const row = "display:flex;width:200px"
	runItemSizingCases(t, []itemSizingCase{
		{container: row, style: "min-width:50%", want: "0,0 100x10", wantContainer: "200x10"},
		{container: row, style: "min-width:calc(50% + 3px)", want: "0,0 103x10", wantContainer: "200x10"},
		{container: row, style: "min-width:calc(50% + 3px);flex:none", want: "0,0 103x10", wantContainer: "200x10"},
		{container: row, style: "min-width:calc(50% + 3px);max-width:60px", want: "0,0 103x10", wantContainer: "200x10"},
		{container: row, style: "min-width:calc(50% + 3px);box-sizing:border-box;padding:0 4px", want: "0,0 103x10", wantContainer: "200x10"},
		{container: row, style: "min-width:max(50%, 20px)", want: "0,0 100x10", wantContainer: "200x10"},
		{container: "display:flex;writing-mode:vertical-lr;height:100px;width:80px", style: "min-height:calc(50% + 3px)", want: "0,0 80x53", wantContainer: "80x100"},
		{container: "display:flex;flex-direction:column;height:100px;width:80px", style: "min-height:calc(50% + 3px)", want: "0,0 80x53", wantContainer: "80x100"},
		{container: "display:flex;flex-direction:column;width:80px", style: "min-height:max(50%, 20px)", want: "0,0 80x20", wantContainer: "80x20"},
	})
}

// A sizing keyword in the min or max cross size of an item with an aspect ratio
// is the inline size the ratio transfers from the item's block size, held to
// its min and max block sizes (BlockNode::ComputeMinMaxSizes,
// core/layout/block_node.cc:1029-1043 and :1093-1108). While a column measures
// the item its block size is indefinite, and in its layout it is the flexed main
// size (FlexLayoutAlgorithm::BuildSpaceForLayout, core/layout/flex/
// flex_layout_algorithm.cc:778-788 and :748-764). All @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestFlexItemAspectRatioKeywordCrossLimits(t *testing.T) {
	const column = "display:flex;flex-direction:column;width:80px"
	const row = "display:flex;height:80px;width:200px"
	runItemSizingCases(t, []itemSizingCase{
		{container: column, style: "aspect-ratio:1;max-width:min-content;max-height:20px", want: "0,0 20x20", wantContainer: "80x20"},
		{container: column, style: "aspect-ratio:1;max-width:min-content;height:20px", want: "0,0 20x20", wantContainer: "80x20"},
		{container: column, style: "aspect-ratio:2;max-width:max-content;min-height:25px", want: "0,0 50x25", wantContainer: "80x25"},
		{container: column, style: "aspect-ratio:1;max-width:min-content;max-height:20px;min-height:min-content", want: "0,0 20x20", wantContainer: "80x20"},
		{container: column, style: "aspect-ratio:1;max-width:min-content;height:20px;min-height:min-content", want: "0,0 30x30", wantContainer: "80x30"},
		{container: column, style: "aspect-ratio:4;min-width:min-content;min-height:25px", want: "0,0 100x25", wantContainer: "80x25"},
		{container: column, style: "aspect-ratio:1;max-width:min-content;max-height:20px;padding:0 5px", want: "0,0 30x20", wantContainer: "80x20"},
		{container: column + ";align-items:start", style: "aspect-ratio:1;max-width:min-content;height:20px", want: "0,0 20x20", wantContainer: "80x20"},
		{container: column + ";height:50px", style: "aspect-ratio:1;max-width:min-content;flex-grow:1", want: "0,0 50x50", wantContainer: "80x50"},
		{container: column + ";height:50px", style: "aspect-ratio:1;max-width:min-content;flex-basis:40px", want: "0,0 40x40", wantContainer: "80x50"},
		{container: row, style: "writing-mode:vertical-lr;aspect-ratio:1;max-height:min-content;width:20px", want: "0,0 20x20", wantContainer: "200x80"},
		{container: row, style: "writing-mode:vertical-lr;aspect-ratio:1;max-height:min-content;flex-grow:1", want: "0,0 200x80", wantContainer: "200x80"},
	})
}

// A flex item is aligned in the final cross size of its line, which the
// container's limits and size containment have set: wrap-reverse swaps the edges
// of flex-start, not of an auto margin, a safe alignment stays inside the line,
// and auto margins share no negative space (FlexLayoutAlgorithm::
// ResolvedAlignSelf and ::GiveItemsFinalPositionAndSize, core/layout/flex/
// flex_layout_algorithm.cc:265-337 and :1888-1963 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlexItemsAlignedInFinalLine(t *testing.T) {
	const (
		wrapReverse = "display:flex;flex-wrap:wrap-reverse;width:200px;min-height:100px"
		contained   = "display:flex;width:200px;contain:size"
	)
	runItemSizingCases(t, []itemSizingCase{
		{container: wrapReverse, style: "height:20px;margin:3px 0 5px", want: "0,75 30x20", wantContainer: "200x100"},
		{container: wrapReverse, style: "height:20px;align-self:safe flex-start", want: "0,80 30x20", wantContainer: "200x100"},
		{container: wrapReverse, style: "height:20px;align-self:flex-start", want: "0,80 30x20", wantContainer: "200x100"},
		{container: wrapReverse, style: "height:20px;align-self:end", want: "0,80 30x20", wantContainer: "200x100"},
		{container: wrapReverse, style: "height:20px;margin-bottom:auto", want: "0,0 30x20", wantContainer: "200x100"},
		{container: wrapReverse + ";writing-mode:vertical-lr;height:200px;width:auto;min-width:100px;min-height:0", style: "width:20px;align-self:safe flex-start", want: "80,0 20x10", wantContainer: "100x200"},
		{container: contained, style: "height:20px;margin:auto 0", want: "0,0 30x20", wantContainer: "200x0"},
		{container: contained, style: "height:20px;margin-top:auto", want: "0,0 30x20", wantContainer: "200x0"},
		{container: contained, style: "height:20px;margin-bottom:auto", want: "0,0 30x20", wantContainer: "200x0"},
		{container: contained, style: "height:20px;align-self:center", want: "0,-10 30x20", wantContainer: "200x0"},
		{container: contained, style: "height:20px;align-self:safe center", want: "0,0 30x20", wantContainer: "200x0"},
		{container: contained + ";flex-wrap:wrap-reverse", style: "height:20px;align-self:safe flex-end", want: "0,-20 30x20", wantContainer: "200x0"},
	})
}

// A keyword limit of a stretched flex item is the block size its content has in
// the stretched item: floats count, contained content does not, and a table
// ignores the limit (ComputeBlockSizeForFragment, core/layout/
// length_utils.cc:900-927, and TableLayoutAlgorithm::ComputeRows, core/layout/
// table/table_layout_algorithm.cc:786-808). A flexbox with such a limit takes
// its line from its content (FlexLayoutAlgorithm::PlaceFlexItems, core/layout/
// flex/flex_layout_algorithm.cc:1417-1449). All @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestStretchedFlexItemKeywordCrossLimits(t *testing.T) {
	const (
		wrap   = "display:flex;flex-wrap:wrap;width:200px;min-height:100px"
		nowrap = "display:flex;width:200px;min-height:100px"
	)
	runItemSizingCases(t, []itemSizingCase{
		{container: wrap, style: "max-height:min-content", want: "0,0 30x10", wantContainer: "200x100"},
		{container: wrap, style: "max-height:min-content;padding:3px 0 4px", want: "0,0 30x17", wantContainer: "200x100"},
		{container: wrap, style: "min-height:min-content;max-height:5px", want: "0,0 30x10", wantContainer: "200x100"},
		{container: nowrap, style: "max-height:fit-content", want: "0,0 30x10", wantContainer: "200x100"},
		{container: wrap, style: "max-height:max-content", text: `<b style="display:block;float:left;width:30px;height:10px"></b>`, want: "0,0 30x10", wantContainer: "200x100"},
		{container: nowrap, style: "max-height:min-content", text: `<b style="display:block;float:left;width:30px;height:10px"></b>`, want: "0,0 30x10", wantContainer: "200x100"},
		{container: wrap, style: "max-height:min-content;display:flex", want: "0,0 30x10", wantContainer: "200x100"},
		{container: nowrap, style: "max-height:min-content;display:flex", want: "0,0 30x10", wantContainer: "200x100"},
		{container: nowrap, style: "max-height:min-content;display:table", want: "0,0 30x100", wantContainer: "200x100"},
		{container: nowrap, style: "max-height:min-content;display:grid;contain:size", text: `<b style="display:block;width:30px;height:50%;min-height:4px"></b>`, want: "0,0 0x0", wantContainer: "200x100"},
		{container: nowrap + ";align-items:flex-start", style: "min-height:min-content;contain:size", want: "0,0 0x0", wantContainer: "200x100"},
		{container: nowrap, style: "min-height:max-content;max-height:5px;display:flex", text: `<b style="display:flex;width:30px"><i style="width:30px;height:10px"></i></b>`, want: "0,0 30x5", wantContainer: "200x100"},
	})
}

// The line of a flexbox without a definite block size is no percentage base,
// neither before nor after its min-height made it larger
// (FlexLayoutAlgorithm::BuildSpaceForLayout, core/layout/flex/
// flex_layout_algorithm.cc:720 and :802 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlexItemPercentageCrossSizesInAutoRow(t *testing.T) {
	const (
		wrap      = "display:flex;flex-wrap:wrap;width:200px;min-height:100px"
		nowrap    = "display:flex;width:200px;min-height:100px"
		contained = "display:flex;width:200px;contain:size"
	)
	runItemSizingCases(t, []itemSizingCase{
		{container: wrap, style: "min-height:50%;align-self:flex-start;height:10px", want: "0,0 30x10", wantContainer: "200x100"},
		{container: wrap, style: "min-height:50%;height:40px;margin:2px 0", want: "0,2 30x40", wantContainer: "200x100"},
		{container: wrap, style: "height:100%;margin:3px 0 5px", want: "0,3 30x10", wantContainer: "200x100"},
		{container: wrap, style: "max-height:50%", want: "0,0 30x100", wantContainer: "200x100"},
		{container: nowrap, style: "max-height:50%", want: "0,0 30x100", wantContainer: "200x100"},
		{container: nowrap, style: "max-height:50%;display:flex", want: "0,0 30x100", wantContainer: "200x100"},
		{container: contained, style: "max-height:50%;min-height:max-content;overflow:auto", want: "0,0 30x10", wantContainer: "200x0"},
		{container: contained, style: "height:100%;align-self:flex-start", want: "0,0 30x10", wantContainer: "200x0"},
	})
}

// A keyword limit names the contain-intrinsic size, 0 without one, where
// container-type or content-visibility contains the item, as where contain does (ComputedStyle::EffectiveContainment, core/style/
// computed_style.h:1674-1701 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestContainedItemKeywordBlockLimits(t *testing.T) {
	const (
		column = "display:flex;flex-direction:column;width:200px"
		grid   = "display:grid;grid-template-rows:minmax(0,1fr);width:200px;height:4px"
	)
	runItemSizingCases(t, []itemSizingCase{
		{container: column, style: "height:15px;min-height:min-content;max-height:5px;container-type:size;display:flex", want: "0,0 200x5", wantContainer: "200x5"},
		{container: column, style: "height:5px;min-height:max-content;content-visibility:hidden", want: "0,0 200x5", wantContainer: "200x5"},
		{container: column, style: "height:5px;min-height:fit-content;container-type:size;contain-intrinsic-size:20px 7px", want: "0,0 200x7", wantContainer: "200x7"},
		{container: column, style: "height:5px;min-height:min-content;container-type:inline-size;display:flex", want: "0,0 200x10", wantContainer: "200x10"},
		{container: grid, style: "min-height:min-content;container-type:size;display:flex", want: "0,0 200x4", wantContainer: "200x4"},
		{container: grid, style: "min-height:max-content;content-visibility:hidden;display:flex", want: "0,0 200x4", wantContainer: "200x4"},
		{container: grid, style: "min-height:min-content;container-type:size;contain-intrinsic-size:20px 7px;display:flex", want: "0,0 200x7", wantContainer: "200x4"},
	})
}

// layoutTwoFlexItems lays out a flex container with two items and returns where
// they are from its corner.
func layoutTwoFlexItems(t *testing.T, container, first, second string) (a, b PhysicalOffset) {
	t.Helper()
	fl := layoutFallbackHTML(t, `<!DOCTYPE html><div id=c style="display:flex;`+container+`"><div id=a style="`+first+
		`"></div><div id=b style="`+second+`"></div></div>`, nil)
	c := findBox(fl.root, byID("c"))
	offset := func(id string) PhysicalOffset {
		box := findBox(c, byID(id))
		return PhysicalOffset{X: box.X - c.X, Y: box.Y - c.Y}
	}
	return offset("a"), offset("b")
}

// Where the lines of a wrapping container start, with space left and without:
// two lines, of 10px and 14px (InitialContentPositionOffset, core/layout/flex/
// flex_layout_algorithm.cc:1610-1663 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlexAlignContentLineOffsets(t *testing.T) {
	const contained, short, tall = "contain:size", "height:16px", "height:60px"
	for _, tc := range []struct {
		alignContent, size, wrap, wrapReverse string // the tops of the items in Chrome 159
	}{
		{"flex-start", contained, "0 10", "-10 -24"},
		{"flex-start", short, "0 10", "6 -8"},
		{"flex-start", tall, "0 10", "50 36"},
		{"flex-end", contained, "-24 -14", "14 0"},
		{"flex-end", short, "-8 2", "14 0"},
		{"flex-end", tall, "36 46", "14 0"},
		{"start", contained, "0 10", "14 0"},
		{"end", contained, "-24 -14", "-10 -24"},
		{"center", contained, "-12 -2", "2 -12"},
		{"center", tall, "18 28", "32 18"},
		{"space-between", contained, "0 10", "-10 -24"},
		{"space-between", tall, "0 46", "50 0"},
		{"space-around", contained, "0 10", "14 0"},
		{"space-around", short, "0 10", "14 0"},
		{"space-around", tall, "9 37", "41 9"},
		{"space-evenly", contained, "0 10", "14 0"},
		{"space-evenly", short, "0 10", "14 0"},
		{"space-evenly", tall, "12 34", "38 12"},
		{"safe center", contained, "0 10", "14 0"},
		{"safe center", tall, "18 28", "32 18"},
		{"unsafe center", contained, "-12 -2", "2 -12"},
		{"unsafe center", short, "-4 6", "10 -4"},
		{"safe flex-end", short, "0 10", "14 0"},
		{"unsafe flex-end", short, "-8 2", "14 0"},
		{"safe end", short, "0 10", "14 0"},
	} {
		for wrap, want := range map[string]string{"wrap": tc.wrap, "wrap-reverse": tc.wrapReverse} {
			t.Run(tc.alignContent+"/"+tc.size+"/"+wrap, func(t *testing.T) {
				a, b := layoutTwoFlexItems(t, "width:40px;flex-wrap:"+wrap+";align-content:"+tc.alignContent+";"+tc.size,
					"width:30px;height:10px", "width:30px;height:14px")
				if got := fmt.Sprintf("%g %g", a.Y, b.Y); got != want {
					t.Errorf("the lines are at %s, Chrome 159 has %s", got, want)
				}
			})
		}
	}
}

// The main axis follows the same rules: the items of a reversed row that
// overflow start at the row's start edge under space-around and space-evenly
// ("safe center"), and leave it under space-between ("flex-start").
func TestFlexJustifyContentReversedOverflow(t *testing.T) {
	for _, tc := range []struct{ justifyContent, width, want string }{
		{"space-around", "16px", "14 0"},
		{"space-evenly", "16px", "14 0"},
		{"space-between", "16px", "6 -8"},
		{"center", "16px", "10 -4"},
		{"safe center", "16px", "14 0"},
		{"space-around", "60px", "41 9"},
		{"space-evenly", "60px", "38 12"},
	} {
		t.Run(tc.justifyContent+"/"+tc.width, func(t *testing.T) {
			a, b := layoutTwoFlexItems(t, "flex-direction:row-reverse;width:"+tc.width+";justify-content:"+tc.justifyContent,
				"flex:none;width:10px;height:10px", "flex:none;width:14px;height:14px")
			if got := fmt.Sprintf("%g %g", a.X, b.X); got != tc.want {
				t.Errorf("the items are at %s, Chrome 159 has %s", got, tc.want)
			}
		})
	}
}
