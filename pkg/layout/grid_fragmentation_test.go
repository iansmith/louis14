package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// Grid block fragmentation (LOU-1163). The expected geometry in this file is
// worked by hand from GridLayoutAlgorithm::PlaceGridItemsForFragmentation
// (core/layout/grid/grid_layout_algorithm.cc:1728-2351 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159; :1967-2600 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It was not read off a running
// Chrome. Line numbers in the comments below are in that file at the Chrome
// 159 commit, feb46ee808abee961e9321277b70b55697d3f8ad.

// inColumns wraps inner in a multicol of n 100px-wide, 120px-high columns
// with no gap that fills its columns one after the other.
func inColumns(n int, inner string) string {
	return fmt.Sprintf(`<div style="columns:%d; column-gap:0; column-fill:auto; width:%dpx; height:120px">%s</div>`,
		n, n*100, inner)
}

// inLogicalColumns is inColumns in any writing mode: three 40px columns of
// 30px, sized by logical properties.
func inLogicalColumns(writingMode, inner string) string {
	return logicalColumns(writingMode, "block-size:30px;column-fill:auto", inner)
}

// inBalancedLogicalColumns is inLogicalColumns with balanced columns that have
// room to stretch.
func inBalancedLogicalColumns(writingMode, inner string) string {
	return logicalColumns(writingMode, "block-size:300px;column-fill:balance", inner)
}

func logicalColumns(writingMode, style, inner string) string {
	return `<div style="writing-mode:` + writingMode + `;inline-size:120px;columns:3;column-gap:0;` + style + `">` +
		inner + `</div>`
}

// gridPage is a page with src in a body without margins or font size.
func gridPage(src string) string {
	return `<!DOCTYPE html><body style="margin:0; font-size:0">` + src + `</body>`
}

// expectFragments lays src out in a gridPage and compares the page rects of
// every fragment of each id in want.
func expectFragments(t *testing.T, src string, want map[string][]fragRect) {
	t.Helper()
	expectFragmentsFrom(t, src, want, "worked by hand from Blink")
}

// expectFragmentsFrom is expectFragments with the source of the expected
// values named in the failure message.
func expectFragmentsFrom(t *testing.T, src string, want map[string][]fragRect, source string) {
	t.Helper()
	checkRectsFrom(t, oofPageRects(t, gridPage(src)), want, source)
}

// Rows that all fit in the first column: one fragment, the unfragmented
// geometry.
func TestGridFragmentation_RowsAllFit(t *testing.T) {
	expectFragments(t, inColumns(2,
		`<div id=g style="display:grid; grid-template-rows:40px 40px">`+
			`<div id=a></div><div id=b></div></div>`),
		map[string][]fragRect{
			"g": {{0, 0, 100, 80}},
			"a": {{0, 0, 100, 40}},
			"b": {{0, 40, 100, 40}},
		})
}

// A grid outside any fragmentation context keeps its geometry.
func TestGridFragmentation_NotFragmentedOutsideAFragmentationContext(t *testing.T) {
	expectFragments(t,
		`<div id=g style="display:grid; width:100px; grid-template-rows:100px 100px 100px">`+
			`<div id=a></div><div id=b></div><div id=c></div></div>`,
		map[string][]fragRect{
			"g": {{0, 0, 100, 300}},
			"a": {{0, 0, 100, 100}},
			"b": {{0, 100, 100, 100}},
			"c": {{0, 200, 100, 100}},
		})
}

// The third row starts at the fragmentainer's end: it is content for the next
// fragment (has_subsequent_children, :1906-1919), and the grid breaks between
// the rows.
func TestGridFragmentation_BreakBetweenRows(t *testing.T) {
	expectFragments(t, inColumns(2,
		`<div id=g style="display:grid; grid-template-rows:60px 60px 60px">`+
			`<div id=a></div><div id=b></div><div id=c></div></div>`),
		map[string][]fragRect{
			"g": {{0, 0, 100, 120}, {100, 0, 100, 60}},
			"a": {{0, 0, 100, 60}},
			"b": {{0, 60, 100, 60}},
			"c": {{100, 0, 100, 60}},
		})
}

// An item taller than the fragmentainer breaks inside its row; the row after
// it follows the item's last fragment.
func TestGridFragmentation_TallItemBreaksInsideRow(t *testing.T) {
	expectFragments(t, inColumns(2,
		`<div id=g style="display:grid">`+
			`<div id=a style="height:200px"></div><div id=b style="height:30px"></div></div>`),
		map[string][]fragRect{
			"g": {{0, 0, 100, 120}, {100, 0, 100, 110}},
			"a": {{0, 0, 100, 120}, {100, 0, 100, 80}},
			"b": {{100, 80, 100, 30}},
		})
}

// Two items share a row and only one of them breaks: the other has one
// fragment and is not laid out again in the second fragment.
func TestGridFragmentation_OnlyOneItemOfTheRowBreaks(t *testing.T) {
	expectFragments(t, inColumns(2,
		`<div id=g style="display:grid; grid-template-columns:50px 50px">`+
			`<div id=a style="height:200px"></div><div id=b style="height:50px"></div></div>`),
		map[string][]fragRect{
			"g": {{0, 0, 100, 120}, {100, 0, 100, 80}},
			"a": {{0, 0, 50, 120}, {100, 0, 50, 80}},
			"b": {{50, 0, 50, 50}},
		})
}

// A monolithic item that does not fit pushes its whole row to the next
// fragmentainer (ShiftBreakpointIntoNextFragmentainer adds the distance to
// row_offset_adjustments, :2097-2134): the breakable item next to it moves
// too instead of breaking, and the grid grows by the space left behind.
func TestGridFragmentation_MonolithicItemPushesItsRow(t *testing.T) {
	expectFragments(t, inColumns(2,
		`<div id=g style="display:grid; grid-template-columns:50px 50px; grid-template-rows:80px 80px">`+
			`<div id=a></div><div id=a2></div>`+
			`<div id=b style="contain:size"></div><div id=c></div></div>`),
		map[string][]fragRect{
			"g":  {{0, 0, 100, 120}, {100, 0, 100, 80}},
			"a":  {{0, 0, 50, 80}},
			"a2": {{50, 0, 50, 80}},
			"b":  {{100, 0, 50, 80}},
			"c":  {{150, 0, 50, 80}},
		})
}

// A forced break value on an item breaks between its row and the neighbor
// (row_break_between: joined per row in PlaceGridItems, :1666-1678, read at
// :1955-1962), and the grid hands the values at its edges on to its parent
// (:229-232).
func TestGridFragmentation_ForcedBreakBetweenRows(t *testing.T) {
	want := map[string][]fragRect{
		"g": {{0, 0, 100, 120}, {100, 0, 100, 60}},
		"a": {{0, 0, 100, 30}},
		"b": {{100, 0, 100, 30}},
		"c": {{100, 30, 100, 30}},
	}
	t.Run("break-before on an item", func(t *testing.T) {
		expectFragments(t, inColumns(2,
			`<div id=g style="display:grid; grid-template-rows:30px 30px 30px">`+
				`<div id=a></div><div id=b style="break-before:column"></div><div id=c></div></div>`), want)
	})
	t.Run("break-after on an item", func(t *testing.T) {
		expectFragments(t, inColumns(2,
			`<div id=g style="display:grid; grid-template-rows:30px 30px 30px">`+
				`<div id=a style="break-after:column"></div><div id=b></div><div id=c></div></div>`), want)
	})
	t.Run("break-before on the first item moves the grid", func(t *testing.T) {
		expectFragments(t, inColumns(2,
			`<div id=p style="height:10px"></div>`+
				`<div id=g style="display:grid; grid-template-rows:30px 30px">`+
				`<div id=a style="break-before:column"></div><div id=b></div></div>`),
			map[string][]fragRect{
				"p": {{0, 0, 100, 10}},
				"g": {{100, 0, 100, 60}},
				"a": {{100, 0, 100, 30}},
				"b": {{100, 30, 100, 30}},
			})
	})
	t.Run("break-after on the last item moves what follows", func(t *testing.T) {
		expectFragments(t, inColumns(2,
			`<div id=g style="display:grid; grid-template-rows:30px 30px">`+
				`<div id=a></div><div id=b style="break-after:column"></div></div>`+
				`<div id=n style="height:10px"></div>`),
			map[string][]fragRect{
				"g": {{0, 0, 100, 60}},
				"n": {{100, 0, 100, 10}},
			})
	})
}

// An item with break-inside: avoid that would break moves, with its row, to
// the next fragmentainer: breaking before the row is more appealing.
func TestGridFragmentation_BreakInsideAvoidItem(t *testing.T) {
	t.Run("avoid", func(t *testing.T) {
		expectFragments(t, inColumns(2,
			`<div id=g style="display:grid">`+
				`<div id=a style="height:80px"></div>`+
				`<div id=b style="height:80px; break-inside:avoid"></div></div>`),
			map[string][]fragRect{
				"g": {{0, 0, 100, 120}, {100, 0, 100, 80}},
				"a": {{0, 0, 100, 80}},
				"b": {{100, 0, 100, 80}},
			})
	})
	t.Run("auto breaks inside", func(t *testing.T) {
		expectFragments(t, inColumns(2,
			`<div id=g style="display:grid">`+
				`<div id=a style="height:80px"></div>`+
				`<div id=b style="height:80px"></div></div>`),
			map[string][]fragRect{
				"g": {{0, 0, 100, 120}, {100, 0, 100, 40}},
				"a": {{0, 0, 100, 80}},
				"b": {{0, 80, 100, 40}, {100, 0, 100, 40}},
			})
	})
}

// The block-start border and padding are in the first fragment only, the
// block-end ones in the last only (box-decoration-break: slice).
func TestGridFragmentation_BorderAndPadding(t *testing.T) {
	expectFragments(t, inColumns(2,
		`<div id=g style="display:grid; border:5px solid; padding:5px; grid-template-rows:60px 60px 60px">`+
			`<div id=a></div><div id=b></div><div id=c></div></div>`),
		map[string][]fragRect{
			// 10 + 60 + 60 + 60 + 10 = 200: 120 in the first column, 80 in
			// the second (b's last 10, c's 60, 10 of block-end decoration).
			"g": {{0, 0, 100, 120}, {100, 0, 100, 80}},
			"a": {{10, 10, 80, 60}},
			"b": {{10, 70, 80, 50}, {110, 0, 80, 10}},
			"c": {{110, 10, 80, 60}},
		})
}

// A row gap that ends up at a fragmentainer boundary is suppressed: the next
// row starts at the top of the next fragmentainer and the grid is shorter by
// the part of the gap that did not fit.
func TestGridFragmentation_RowGapAtBreak(t *testing.T) {
	for _, tc := range []struct {
		name     string
		gap, row int
		want     map[string][]fragRect
	}{
		{"gap starts at the fragmentainer end", 20, 50, map[string][]fragRect{
			"g": {{0, 0, 100, 120}, {100, 0, 100, 50}},
			"a": {{0, 0, 100, 50}},
			"b": {{0, 70, 100, 50}},
			"c": {{100, 0, 100, 50}},
		}},
		{"gap straddles the fragmentainer end", 20, 45, map[string][]fragRect{
			"g": {{0, 0, 100, 120}, {100, 0, 100, 45}},
			"a": {{0, 0, 100, 45}},
			"b": {{0, 65, 100, 45}},
			"c": {{100, 0, 100, 45}},
		}},
		{"gap inside a fragmentainer is kept", 30, 50, map[string][]fragRect{
			"g": {{0, 0, 100, 120}, {100, 0, 100, 90}},
			"a": {{0, 0, 100, 50}},
			"b": {{0, 80, 100, 40}, {100, 0, 100, 10}},
			"c": {{100, 40, 100, 50}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectFragments(t, inColumns(2, fmt.Sprintf(
				`<div id=g style="display:grid; row-gap:%dpx; grid-template-rows:repeat(3, %dpx)">`+
					`<div id=a></div><div id=b></div><div id=c></div></div>`, tc.gap, tc.row)), tc.want)
		})
	}
}

// Three fragments: the grid resumes twice, and the items that do not fit
// break inside (breaking inside an auto-height block is as appealing as
// breaking before its row).
func TestGridFragmentation_ThreeColumns(t *testing.T) {
	expectFragments(t, inColumns(3,
		`<div id=g style="display:grid; grid-template-rows:100px 100px 100px">`+
			`<div id=a></div><div id=b></div><div id=c></div></div>`),
		map[string][]fragRect{
			"g": {{0, 0, 100, 120}, {100, 0, 100, 120}, {200, 0, 100, 60}},
			"a": {{0, 0, 100, 100}},
			"b": {{0, 100, 100, 20}, {100, 0, 100, 80}},
			"c": {{100, 80, 100, 40}, {200, 0, 100, 60}},
		})
}

// gridFragmentRects lists the children of a grid fragment as border-box rects
// relative to the fragment's content box.
func gridFragmentRects(result *LayoutResult) []fragRect {
	var rects []fragRect
	for _, ch := range result.Fragment.Children {
		rects = append(rects, fragRect{ch.Offset.Left.Float64(), ch.Offset.Top.Float64(),
			ch.Fragment.Size.WidthF64(), ch.Fragment.Size.HeightF64()})
	}
	return rects
}

// gridForDirectLayout builds a grid of three 100px rows with one empty item
// in each, 100px wide.
func gridForDirectLayout() (*LayoutInputNode, *css.Style) {
	a, b, c := makeNode("div"), makeNode("div"), makeNode("div")
	grid := makeNode("div", a, b, c)
	gridStyle := makeStyle("display", "grid", "grid-template-columns", "100px", "grid-template-rows", "100px 100px 100px")
	styles := map[*html.Node]*css.Style{grid: gridStyle}
	for _, item := range []*html.Node{a, b, c} {
		styles[item] = makeStyle("display", "block")
	}
	return buildTestTree(grid, styles), gridStyle
}

// layoutGridDirect runs the grid algorithm on grid in a 100px-wide space of
// indefinite block size. With inColumn set the space is a 120px-high column
// the grid starts at the top of, resuming from token when it is not nil.
func layoutGridDirect(t *testing.T, grid *LayoutInputNode, inColumn bool, token *BlockBreakToken) *LayoutResult {
	t.Helper()
	wdm := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	b := NewConstraintSpaceBuilder(wdm, wdm, true).
		SetAvailableSize(LogicalSize{InlineSize: 100, BlockSize: Indefinite}).
		SetPercentageResolutionSize(LogicalSize{InlineSize: 100, BlockSize: Indefinite})
	if inColumn {
		b = b.SetHasBlockFragmentation(true).
			SetShouldPropagateChildBreakValues(true).
			SetFragmentainerBlockSize(120).
			SetFragmentainerOffset(0).
			SetIsAtFragmentainerStart(true).
			SetBlockFragmentationType(FragmentColumn).
			SetBreakToken(token)
	}
	result := NewGridLayoutAlgorithm(testContext(), grid, b.Build()).Layout()
	if result == nil || result.Fragment == nil {
		t.Fatal("grid layout returned no fragment")
	}
	return result
}

// noBreakToken is checkGridFragment's wantConsumed for a fragment that must
// carry no break token.
const noBreakToken = -1.0

// checkGridFragment compares a grid fragment's children, its block size and
// the block size its break token has consumed (noBreakToken: no token).
func checkGridFragment(t *testing.T, name string, result *LayoutResult, wantChildren []fragRect, wantBlockSize, wantConsumed float64) {
	t.Helper()
	if got := gridFragmentRects(result); !slices.Equal(got, wantChildren) {
		t.Errorf("%s children = %v, want %v", name, got, wantChildren)
	}
	if got := result.Fragment.Size.HeightF64(); got != wantBlockSize {
		t.Errorf("%s block size = %v, want %v", name, got, wantBlockSize)
	}
	switch {
	case wantConsumed == noBreakToken:
		if result.BreakToken != nil {
			t.Errorf("%s has a break token, want none", name)
		}
	case result.BreakToken == nil:
		t.Fatalf("%s has no break token: the grid did not break", name)
	default:
		if got := result.BreakToken.ConsumedBlockSize.Float64(); got != wantConsumed {
			t.Errorf("%s token consumed block size = %v, want %v", name, got, wantConsumed)
		}
	}
}

// A grid resumed from its break token takes its tracks and placement from the
// token: it sizes nothing again (GridLayoutAlgorithm::LayoutInternal,
// grid_layout_algorithm.cc:76-94 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// The test changes the row template after the first fragment; a resumed
// fragment that sized its rows again would follow the new template.
func TestGridFragmentation_ResumesFromTokenWithoutSizingTracksAgain(t *testing.T) {
	grid, gridStyle := gridForDirectLayout()

	first := layoutGridDirect(t, grid, true, nil)
	checkGridFragment(t, "first fragment", first, []fragRect{{0, 0, 100, 100}, {0, 100, 100, 20}}, 120, 120)

	gridStyle.Set("grid-template-rows", "10px 10px 10px")
	// The new template does reach a layout that sizes the rows.
	checkGridFragment(t, "grid laid out afresh with the new template", layoutGridDirect(t, grid, false, nil),
		[]fragRect{{0, 0, 100, 10}, {0, 10, 100, 10}, {0, 20, 100, 10}}, 30, noBreakToken)

	second := layoutGridDirect(t, grid, true, first.BreakToken)
	checkGridFragment(t, "second fragment", second, []fragRect{{0, 0, 100, 80}, {0, 80, 100, 40}}, 120, 240)

	third := layoutGridDirect(t, grid, true, second.BreakToken)
	checkGridFragment(t, "third fragment", third, []fragRect{{0, 0, 100, 60}}, 60, noBreakToken)
}

// Without block fragmentation the grid produces one fragment and no token.
func TestGridFragmentation_NoTokenOutsideFragmentation(t *testing.T) {
	grid, _ := gridForDirectLayout()
	checkGridFragment(t, "unfragmented grid", layoutGridDirect(t, grid, false, nil),
		[]fragRect{{0, 0, 100, 100}, {0, 100, 100, 100}, {0, 200, 100, 100}}, 300, noBreakToken)
}

// An item that spans two rows breaks where the fragmentainer ends, whatever
// happens to the rows it spans.
func TestGridFragmentation_SpanningItemAcrossBreak(t *testing.T) {
	t.Run("second row breaks inside", func(t *testing.T) {
		expectFragments(t, inColumns(2,
			`<div id=g style="display:grid; grid-template-columns:50px 50px; grid-template-rows:80px 80px">`+
				`<div id=s style="grid-row:1 / span 2"></div><div id=a></div><div id=b></div></div>`),
			map[string][]fragRect{
				"g": {{0, 0, 100, 120}, {100, 0, 100, 40}},
				"s": {{0, 0, 50, 120}, {100, 0, 50, 40}},
				"a": {{50, 0, 50, 80}},
				"b": {{50, 80, 50, 40}, {150, 0, 50, 40}},
			})
	})
	t.Run("second row is pushed", func(t *testing.T) {
		// The spanning item keeps the size of its area as the tracks were
		// sized; pushing the second row does not stretch it
		// (ShiftBreakpointIntoNextFragmentainer shifts the item offsets and
		// row_offset_adjustments, not the row sets, :2124-2133).
		expectFragments(t, inColumns(2,
			`<div id=g style="display:grid; grid-template-columns:50px 50px; grid-template-rows:80px 80px">`+
				`<div id=s style="grid-row:1 / span 2"></div><div id=a></div>`+
				`<div id=b style="contain:size"></div></div>`),
			map[string][]fragRect{
				"g": {{0, 0, 100, 120}, {100, 0, 100, 80}},
				"s": {{0, 0, 50, 120}, {100, 0, 50, 40}},
				"a": {{50, 0, 50, 80}},
				"b": {{150, 0, 50, 80}},
			})
	})
}

// A grid item that is itself a grid fragments like its parent.
func TestGridFragmentation_NestedGrid(t *testing.T) {
	expectFragments(t, inColumns(2,
		`<div id=g style="display:grid">`+
			`<div id=n style="display:grid; grid-template-rows:60px 60px 60px">`+
			`<div id=a></div><div id=b></div><div id=c></div></div></div>`),
		map[string][]fragRect{
			"g": {{0, 0, 100, 120}, {100, 0, 100, 60}},
			"n": {{0, 0, 100, 120}, {100, 0, 100, 60}},
			"a": {{0, 0, 100, 60}},
			"b": {{0, 60, 100, 60}},
			"c": {{100, 0, 100, 60}},
		})
}

// A column-span:all box inside a grid item does not span the columns: a grid
// item is a formatting context of its own, and only a box in the columns'
// formatting context spans them (css-multicol/multicol-span-all-004). Blink
// keeps IsInColumnBfc off the item's space: BlockLayoutAlgorithm sets it only
// for a child that does not establish a formatting context
// (block_layout_algorithm.cc:3635-3640 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and
// GridLayoutAlgorithm::CreateConstraintSpace never does.
func TestGridFragmentation_ColumnSpanAllInsideItemDoesNotSpan(t *testing.T) {
	expectFragments(t, inColumns(2,
		`<div id=before style="height:10px"></div>`+
			`<div id=g style="display:grid">`+
			`<div id=a><div id=s style="column-span:all; height:20px"></div></div></div>`+
			`<div id=after style="height:10px"></div>`),
		map[string][]fragRect{
			"before": {{0, 0, 100, 10}},
			"g":      {{0, 10, 100, 20}},
			"a":      {{0, 10, 100, 20}},
			"s":      {{0, 10, 100, 20}},
			"after":  {{0, 30, 100, 10}},
		})
}

// css-multicol/balance-grid-container reduced: the grid breaks between its
// rows so the multicol can balance. Half of the 140px of rows is 70px; the
// 80px monolithic item in the second row does not fit after the first row,
// and its space shortage (20 + 80 - 70 = 30) stretches the columns to 100px,
// where the first two rows fill the first column.
func TestGridFragmentation_BalancedMulticol(t *testing.T) {
	expectFragments(t,
		`<div id=mc style="columns:2; column-gap:0; width:200px">`+
			`<div id=g style="display:grid; grid-template-columns:50px 50px">`+
			`<div id=a style="height:20px"></div><div id=a2 style="height:20px"></div>`+
			`<div id=b style="height:20px"></div><div id=b2 style="height:80px; contain:size"></div>`+
			`<div id=c style="height:40px"></div><div id=c2 style="height:40px"></div>`+
			`</div></div>`,
		map[string][]fragRect{
			"mc": {{0, 0, 200, 100}},
			"g":  {{0, 0, 100, 100}, {100, 0, 100, 40}},
			"a":  {{0, 0, 50, 20}},
			"a2": {{50, 0, 50, 20}},
			"b":  {{0, 20, 50, 20}},
			"b2": {{50, 20, 50, 80}},
			"c":  {{100, 0, 50, 40}},
			"c2": {{150, 0, 50, 40}},
		})
}

// Baseline-aligned items in a row that meets the fragmentainer's end. An
// empty block's baseline is synthesized from its block-end edge, so the 20px
// item sits 30px below the 50px item's start.
func TestGridFragmentation_BaselineAlignedRow(t *testing.T) {
	const items = `<div id=a style="height:20px"></div><div id=b style="height:50px"></div>`
	t.Run("unfragmented", func(t *testing.T) {
		expectFragments(t,
			`<div id=g style="display:grid; width:100px; grid-template-columns:50px 50px; align-items:baseline">`+
				items+`</div>`,
			map[string][]fragRect{
				"g": {{0, 0, 100, 50}},
				"a": {{0, 30, 50, 20}},
				"b": {{50, 0, 50, 50}},
			})
	})
	t.Run("row moves to the next column", func(t *testing.T) {
		// The row starts at 100. Its 20px item, shifted 30px to the shared
		// baseline, starts at 130, past the fragmentainer's end at 120, so
		// there is no room for it: the break goes before the row, and both
		// items keep their alignment in the second column.
		expectFragments(t, inColumns(2,
			`<div id=g style="display:grid; grid-template-columns:50px 50px; align-items:baseline">`+
				`<div id=f style="grid-column:1 / span 2; height:100px"></div>`+items+`</div>`),
			map[string][]fragRect{
				"g": {{0, 0, 100, 120}, {100, 0, 100, 50}},
				"f": {{0, 0, 100, 100}},
				"a": {{100, 30, 50, 20}},
				"b": {{150, 0, 50, 50}},
			})
	})
}

// Whether a child of a grid item depends on the percentage block size is
// read from the child's block size in the child's own writing mode
// (PhysicalFragment::DependsOnPercentageBlockSize reads
// ComputedStyle::LogicalHeight, physical_fragment.cc:768-770 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the width of a vertical child
// in a horizontal item. The percentage insets of a relatively positioned
// child stay in the item's block axis (FragmentBuilder::
// PropagateFromLayoutResultAndFragment reads the builder's writing mode,
// fragment_builder.cc:421-433 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestGridItemHasDescendantThatDependsOnPercentageBlockSize_ChildWritingMode(t *testing.T) {
	for _, tc := range []struct {
		name  string
		child []string
		want  bool
	}{
		{"horizontal child, percentage height", []string{"height", "50%"}, true},
		{"horizontal child, percentage width", []string{"width", "50%"}, false},
		{"vertical child, percentage width", []string{"writing-mode", "vertical-rl", "width", "50%"}, true},
		{"vertical child, percentage height", []string{"writing-mode", "vertical-rl", "height", "50%"}, false},
		{"vertical relative child, percentage top", []string{"writing-mode", "vertical-rl", "position", "relative", "top", "50%"}, true},
		{"vertical relative child, percentage left", []string{"writing-mode", "vertical-rl", "position", "relative", "left", "50%"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkDescendantDependsOnPercentageBlockSize(t, "div", []string{"display", "block"}, tc.child, tc.want)
		})
	}
}

// checkDescendantDependsOnPercentageBlockSize asks
// gridItemHasDescendantThatDependsOnPercentageBlockSize about an item of the
// given tag and style with one child of style child, a block unless child
// gives it another display.
func checkDescendantDependsOnPercentageBlockSize(t *testing.T, tag string, item, child []string, want bool) {
	t.Helper()
	childNode := makeNode("div")
	itemNode := makeNode(tag, childNode)
	itemStyle := makeStyle(item...)
	tree := buildTestTree(itemNode, map[*html.Node]*css.Style{
		itemNode:  itemStyle,
		childNode: makeStyle(append([]string{"display", "block"}, child...)...),
	})
	if got := gridItemHasDescendantThatDependsOnPercentageBlockSize(tree, NewWritingDirectionMode(itemStyle)); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

// What stands for a LayoutInline or a LayoutText in Blink is read as one. A
// ruby and a ruby text are inline boxes (LayoutObject::CreateObject,
// layout_object.cc:504-509 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :431-436 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the line propagates
// from what is in them, annotations included (LineBoxFragmentBuilder::
// PropagateChildrenData, inline/line_box_fragment_builder.cc:47-61 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a block size does not apply
// to them. A <br> and a <wbr> are text (LayoutBR, layout_br.h:32;
// LayoutWordBreak, layout_word_break.h:36; both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): text has no box fragment, so
// nothing is propagated from it, whatever its style says.
func TestGridItemHasDescendantThatDependsOnPercentageBlockSize_InlineBoxesAndText(t *testing.T) {
	type el = func(tag string, style []string, children ...*html.Node) *html.Node
	block := []string{"display", "block"}
	ruby := []string{"display", "ruby"}
	relativeInline := []string{"display", "inline", "position", "relative", "top", "50%"}
	for _, tc := range []struct {
		name string
		item func(el el) *html.Node
		want bool
	}{
		{"inline box, relative inline box in it", func(el el) *html.Node {
			return el("div", block, el("span", []string{"display", "inline"}, el("span", relativeInline)))
		}, true},
		{"ruby, relative inline box in it", func(el el) *html.Node {
			return el("div", block, el("ruby", ruby, el("span", relativeInline)))
		}, true},
		{"ruby text, relative inline box in it", func(el el) *html.Node {
			return el("div", block, el("ruby", ruby, el("rt", []string{"display", "ruby-text"}, el("span", relativeInline))))
		}, true},
		{"ruby, atomic inline of a percentage height in it", func(el el) *html.Node {
			return el("div", block, el("ruby", ruby, el("span", []string{"display", "inline-block", "height", "50%"})))
		}, true},
		{"ruby of a percentage height", func(el el) *html.Node {
			return el("div", block, el("ruby", []string{"display", "ruby", "height", "50%"}))
		}, false},
		{"block ruby item, relative inline box in it", func(el el) *html.Node {
			return el("div", []string{"display", "block ruby"}, el("span", relativeInline))
		}, true},
		{"relatively positioned br", func(el el) *html.Node {
			return el("div", block, el("br", relativeInline))
		}, false},
		{"relatively positioned wbr", func(el el) *html.Node {
			return el("div", block, el("wbr", relativeInline))
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			styles := map[*html.Node]*css.Style{}
			itemNode := tc.item(func(tag string, style []string, children ...*html.Node) *html.Node {
				node := makeNode(tag, children...)
				styles[node] = makeStyle(style...)
				return node
			})
			tree := buildTestTree(itemNode, styles)
			if got := gridItemHasDescendantThatDependsOnPercentageBlockSize(tree, NewWritingDirectionMode(styles[itemNode])); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// threeAvoidBlocks is three 50px blocks that do not break inside: two fit a
// 120px column and the third moves to the next one, leaving 20px unused.
var threeAvoidBlocks = strings.Repeat(`<div style="height:50px; break-inside:avoid"></div>`, 3)

// expectItemGrowsIntoSecondColumn lays out, in two columns, a grid of item
// (id a, holding threeAvoidBlocks) and a 20px item b in the row after it.
// The 150px row ends 30px into the second column; the item's content ends
// 50px into it (120 consumed + 50 > 150), so the item ends there and its row
// grows by 20px (:2010-2045).
func expectItemGrowsIntoSecondColumn(t *testing.T, item string) {
	t.Helper()
	expectFragments(t, inColumns(2,
		`<div id=g style="display:grid">`+item+`<div id=b style="height:20px"></div></div>`),
		map[string][]fragRect{
			"g": {{0, 0, 100, 120}, {100, 0, 100, 70}},
			"a": {{0, 0, 100, 120}, {100, 0, 100, 50}},
			"b": {{100, 50, 100, 20}},
		})
}

// A stretched item, whose block size is its grid area's, grows past the
// area like one that is not stretched when a break pushes its content down,
// and expands its row: an item's min block size encompasses its intrinsic
// size as it fragments (GridLayoutAlgorithm::CreateConstraintSpace sets
// MinBlockSizeShouldEncompassIntrinsicSize on the item's space, :1446-1449;
// ComputeBlockSizeForFragmentInternal, length_utils.cc:892-895 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :890-893 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestGridFragmentation_ItemGrowsWithItsFragmentedContent(t *testing.T) {
	for _, align := range []string{"stretch", "start"} {
		t.Run(align+", content pushed by a break", func(t *testing.T) {
			expectItemGrowsIntoSecondColumn(t, `<div id=a style="align-self:`+align+`">`+threeAvoidBlocks+`</div>`)
		})
	}
	// The 230px row ends 110px into the second column, but the item's last
	// child breaks at that column's end: the item takes the rest of the
	// column (BlockLayoutAlgorithm::ConsumeRemainingFragmentainerSpace,
	// block_layout_algorithm.cc:3084-3095 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; 120 consumed + 120 > 230),
	// the row is expanded into the third one (:2026-2037), and ends where
	// the item does, 30px into it.
	t.Run("stretch, content breaks in the column where the grid area ends", func(t *testing.T) {
		expectFragments(t, inColumns(3,
			`<div id=g style="display:grid">`+
				`<div id=a><div style="height:80px; break-inside:avoid"></div>`+
				`<div style="height:80px; break-inside:avoid"></div><div style="height:70px"></div></div>`+
				`<div id=b style="height:20px"></div></div>`),
			map[string][]fragRect{
				"g": {{0, 0, 100, 120}, {100, 0, 100, 120}, {200, 0, 100, 50}},
				"a": {{0, 0, 100, 120}, {100, 0, 100, 120}, {200, 0, 100, 30}},
				"b": {{200, 30, 100, 20}},
			})
	})
}

// An item grows with its fragmented content only when no descendant depends
// on the percentage block size, and its fragment says one does only for
// what Blink's fragment builders propagate. A grid resets the flag on its
// own fragment (GridLayoutAlgorithm::Layout, :187 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :185 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and an anonymous box that is
// not a block, as the table an orphan table cell is wrapped in, does not
// pass the question on (BlockNode::UseParentPercentageResolutionBlockSize-
// ForChildren, block_node.cc:1253-1274 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestGridFragmentation_PercentageBlockSizeTheItemDoesNotDependOn(t *testing.T) {
	t.Run("in an item of a nested grid", func(t *testing.T) {
		expectItemGrowsIntoSecondColumn(t, `<div id=a style="display:grid; align-self:start">`+
			`<div style="align-self:start; min-height:10%">`+threeAvoidBlocks+`</div></div>`)
	})
	t.Run("on an orphan table cell", func(t *testing.T) {
		expectItemGrowsIntoSecondColumn(t, `<div id=a style="align-self:start">`+threeAvoidBlocks+
			`<div style="display:table-cell; height:10%"></div></div>`)
	})
}

// What the item's own layout does to the flag: a column flex container sets
// it for a percentage flex-basis of an item (FlexLayoutAlgorithm,
// flex_layout_algorithm.cc:947-950, :1339-1340 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), a fieldset for its own
// percentage block size, which its anonymous content box takes
// (FieldsetLayoutAlgorithm::Layout, forms/fieldset_layout_algorithm.cc:
// 150-157 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a grid resets it
// (see TestGridFragmentation_PercentageBlockSizeTheItemDoesNotDependOn).
//
// A relatively positioned inline box with a percentage inset in the block
// axis counts as a block with one does: it has a box fragment, and its line
// propagates from that as a block does from a child.
//   - LayoutInline::ComputeInitialShouldCreateBoxFragment, layout_inline.cc:
//     220-227 @ feb46ee808abee961e9321277b70b55697d3f8ad; :211-218 @
//     a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//   - LineBoxFragmentBuilder::PropagateChildrenDataFromLineItems,
//     inline/line_box_fragment_builder.cc:63-77 @
//     a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//   - FragmentBuilder::PropagateFromLayoutResultAndFragment,
//     fragment_builder.cc:421-433 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// The other rows are controls. Asked of the function, not of a layout: this
// file does not rely on how louis14 fragments a flex container or a
// fieldset.
func TestGridItemHasDescendantThatDependsOnPercentageBlockSize_ByItemLayout(t *testing.T) {
	column := []string{"display", "flex", "flex-direction", "column"}
	block := []string{"display", "block"}
	relativeInline := func(inset, value string) []string {
		return []string{"display", "inline", "position", "relative", inset, value}
	}
	for _, tc := range []struct {
		name        string
		tag         string
		item, child []string
		want        bool
	}{
		{"column flex, percentage flex-basis", "div", column, []string{"flex-basis", "50%"}, true},
		{"column flex, length flex-basis", "div", column, []string{"flex-basis", "50px"}, false},
		{"row flex, percentage flex-basis", "div", []string{"display", "flex"}, []string{"flex-basis", "50%"}, false},
		{"block, percentage flex-basis", "div", block, []string{"flex-basis", "50%"}, false},
		{"grid, percentage height", "div", []string{"display", "grid"}, []string{"height", "50%"}, false},
		{"fieldset, percentage min-height", "fieldset", []string{"display", "block", "min-height", "50%"}, nil, true},
		{"fieldset, auto height", "fieldset", block, nil, false},
		{"block, percentage min-height", "div", []string{"display", "block", "min-height", "50%"}, nil, false},
		{"block, relative inline box, percentage top", "div", block, relativeInline("top", "50%"), true},
		{"block, relative inline box, percentage bottom", "div", block, relativeInline("bottom", "50%"), true},
		{"block, relative inline box, length top", "div", block, relativeInline("top", "50px"), false},
		{"block, relative inline box, percentage left", "div", block, relativeInline("left", "50%"), false},
		{"vertical block, relative inline box, percentage left", "div", []string{"display", "block", "writing-mode", "vertical-rl"}, relativeInline("left", "50%"), true},
		{"block, static inline box, percentage top", "div", block, []string{"display", "inline", "top", "50%"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkDescendantDependsOnPercentageBlockSize(t, tc.tag, tc.item, tc.child, tc.want)
		})
	}
}
