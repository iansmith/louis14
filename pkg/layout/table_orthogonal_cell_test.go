package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// The size of an orthogonal cell is kept for each space it is measured in,
// until an auto scrollbar in it changes (orthogonalCellInlineSize). The spaces
// here differ in the size that the cell's percentage padding refers to.
func TestOrthogonalCellInlineSizeIsKeptPerSpace(t *testing.T) {
	scroller := makeNode("div")
	cellNode := makeNode("div", scroller)
	cell := buildTestTree(cellNode, map[*html.Node]*css.Style{
		cellNode: makeStyle("display", "block", "writing-mode", "vertical-rl", "padding-left", "10%"),
		scroller: makeStyle("display", "block", "writing-mode", "vertical-rl", "width", "50px", "overflow-y", "auto"),
	})
	ctx := testContext()
	tableWD := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	check := func(percentageSize, want float64, wantLayout bool) {
		t.Helper()
		space := NewConstraintSpaceBuilder(tableWD, NewWritingDirectionMode(cell.Style()), true).
			SetAvailableSize(LogicalSize{InlineSize: Indefinite, BlockSize: Indefinite}).
			SetPercentageResolutionInlineSize(percentageSize).
			Build()
		before := layoutAlgorithmRuns.Load()
		if got := orthogonalCellInlineSize(ctx, cell, tableWD, space); got != want {
			t.Errorf("percentages of %v: size %v, want %v", percentageSize, got, want)
		}
		if laidOut := layoutAlgorithmRuns.Load() != before; laidOut != wantLayout {
			t.Errorf("percentages of %v: laid out %v, want %v", percentageSize, laidOut, wantLayout)
		}
	}
	check(100, 60, true)
	check(300, 80, true)
	check(100, 60, false)
	check(300, 80, false)
	cell.Children()[0].hasVerticalScrollbar = true
	check(100, 60, true)
}
