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
