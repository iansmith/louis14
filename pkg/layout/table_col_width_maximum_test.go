package layout

import "testing"

// A column's width is the most it takes, not the least: its minimum is its
// own min-width or its cells' minimum, so columns wider together than the
// table shrink to fit it (TableTypes::CreateColumn, core/layout/table/
// table_layout_algorithm_types.cc:84-116 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTableColumnWidthIsAMaximum(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"two 300px columns in 400px", `<table id="t"><col style="width:300px"><col style="width:300px"><tr>CELLS2</table>`,
			"t=0,0 400x20; a=0,0 200x20; b=200,0 200x20"},
		{"one 500px column in 400px", `<table id="t"><col style="width:500px"><tr>CELLS2</table>`,
			"t=0,0 400x20; a=0,0 384x20; b=384,0 16x20"},
		{"500px column in a 300px table", `<table id="t" style="width:300px"><col style="width:500px"><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 284x20; b=284,0 16x20"},
		{"two 300px columns in a 200px table", `<table id="t" style="width:200px"><col style="width:300px"><col style="width:300px"><tr>CELLS2</table>`,
			"t=0,0 200x20; a=0,0 100x20; b=100,0 100x20"},
		{"shrinks to the cells' minimum", `<table id="t" style="width:20px"><col style="width:300px"><col style="width:300px"><tr>CELLS2</table>`,
			"t=0,0 32x20; a=0,0 16x20; b=16,0 16x20"},
		{"group width", `<table id="t" style="width:182px"><colgroup style="width:216px"><col><col style="width:116px"></colgroup><tr>CELLS2</table>`,
			"t=0,0 182x20; a=0,0 116x20; b=116,0 66x20"},
		{"childless group", `<table id="t"><colgroup span="2" style="width:300px"></colgroup><tr>CELLS2</table>`,
			"t=0,0 400x20; a=0,0 200x20; b=200,0 200x20"},
		{"beside a percentage column", `<table id="t" style="width:300px"><col style="width:500px"><col style="width:20%"><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 240x20; b=240,0 60x20"},
		{"beside an auto column with wrapping text", `<table id="t" style="width:200px"><col style="width:150px"><tr><td id="a"><b></b><td id="b"><i style="width:60px"></i><i style="width:60px"></i></table>`,
			"t=0,0 200x40; a=0,0 140x40; b=140,0 60x40"},
		{"min-width limits the shrinking", `<table id="t" style="width:256px"><col style="width:300px;min-width:150px"><col style="width:316px"><tr>CELLS2</table>`,
			"t=0,0 256x20; a=0,0 180x20; b=180,0 76x20"},
		{"spanning cell", `<table id="t"><col style="width:300px"><col style="width:300px"><tr>CELLS2<tr><td id="c" colspan="2"><b></b></table>`,
			"t=0,0 400x40; a=0,0 200x20; b=200,0 200x20; c=0,20 400x20"},
		{"in a float", `<div style="width:100px"><table id="t" style="float:left"><col style="width:300px"><tr>CELLS2</table></div>`,
			"t=0,0 100x20; a=0,0 84x20; b=84,0 16x20"},
		{"wide container fits", `<table id="t"><col style="width:100px"><col style="width:200px"><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 100x20; b=100,0 200x20"},
		{"vertical", `<div style="writing-mode:vertical-lr;height:300px"><table id="t"><col style="height:200px"><col style="height:200px"><tr>CELLS2</table></div>`,
			"t=0,0 16x300; a=0,0 16x150; b=0,150 16x150"},
		{"orthogonal cell", `<table id="t"><col style="width:10px"><tr><td id="a" style="writing-mode:vertical-rl"><b style="width:30px"></b><td id="b"><b></b></table>`,
			"t=0,0 46x20; a=0,0 30x20; b=30,0 16x20"},
	})
}

// A width, on the column or on one of its cells, is the column's maximum: a
// cell without a width only raises it to its own minimum. In a fixed-layout
// table the cells change nothing in a column with a width
// (TableTypes::CellInlineConstraint::Encompass and
// TableTypes::Column::Encompass, core/layout/table/
// table_layout_algorithm_types.cc:236-296 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTableColumnEncompassesItsCells(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"cell without a width, wider content", `<table id="t"><col style="width:50px"><tr><td id="a"><i style="width:40px"></i><i style="width:40px"></i><td id="b"><b></b></table>`,
			"t=0,0 66x40; a=0,0 50x40; b=50,0 16x40"},
		{"cell with a larger width", `<table id="t"><col style="width:50px"><tr><td id="a" style="width:90px"><b></b><td id="b"><b></b></table>`,
			"t=0,0 106x20; a=0,0 90x20; b=90,0 16x20"},
		{"cell with a smaller width", `<table id="t"><col style="width:50px"><tr><td id="a" style="width:20px"><b></b><td id="b"><b></b></table>`,
			"t=0,0 66x20; a=0,0 50x20; b=50,0 16x20"},
		{"min-width column, wider content", `<table id="t"><col style="min-width:50px"><tr><td id="a"><i style="width:40px"></i><i style="width:40px"></i><td id="b"><b></b></table>`,
			"t=0,0 96x20; a=0,0 80x20; b=80,0 16x20"},
		{"one cell with a width, one without", `<table id="t"><tr><td id="a" style="width:50px"><i style="width:20px"></i><td id="b"><b></b><tr><td><i style="width:40px"></i><i style="width:40px"></i><td></table>`,
			"t=0,0 66x60; a=0,0 50x20; b=50,0 16x20"},
		{"one cell without a width, one with", `<table id="t"><tr><td id="a"><i style="width:40px"></i><i style="width:40px"></i><td id="b"><b></b><tr><td style="width:50px"><i style="width:20px"></i><td></table>`,
			"t=0,0 66x60; a=0,0 50x40; b=50,0 16x40"},
		{"fixed layout, cells after a col width", `<table id="t" style="table-layout:fixed;width:300px"><col style="width:50px"><tr><td id="a" style="width:90px"><b></b><td id="b"><b></b></table>`,
			"t=0,0 300x20; a=0,0 50x20; b=50,0 250x20"},
	})
}

// In a fixed-layout table a column element with no width, with only a
// min-width or with a percentage gives its column no maximum, so a spanning
// cell sets one (DistributeColspanCellToColumnsFixed, core/layout/table/
// table_layout_utils.cc:929-1008 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestFixedTableSpanningCellSetsColumnMaximum(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"percentage column, table 300px", `<table id="t" style="table-layout:fixed;width:300px"><col style="width:10%"><tr><td id="c" colspan="2" style="width:200px"><b></b><td id="d"><b></b><tr>CELLS2</table>`,
			"t=0,0 300x40; a=0,20 30x20; b=30,20 100x20; c=0,0 130x20; d=130,0 170x20"},
		{"percentage column, table content flex basis", `<div style="display:flex"><table id="t" style="table-layout:fixed;width:300px;flex:none;flex-basis:content"><col style="width:10%"><tr><td id="c" colspan="2" style="width:200px"><b></b><td id="d"><b></b><tr>CELLS2</table></div>`,
			"t=0,0 216x40; a=0,20 21.59375x20; b=21.59375,20 100x20; c=0,0 121.59375x20; d=121.59375,0 94.40625x20"},
		{"min-width column, table 300px", `<table id="t" style="table-layout:fixed;width:300px"><col style="min-width:50px"><tr><td id="c" colspan="2" style="width:200px"><b></b><td id="d"><b></b><tr>CELLS2</table>`,
			"t=0,0 300x40; a=0,20 100x20; b=100,20 100x20; c=0,0 200x20; d=200,0 100x20"},
		{"min-width column, table 1px", `<table id="t" style="table-layout:fixed;width:1px"><col style="min-width:50px"><tr><td id="c" colspan="2" style="width:200px"><b></b><td id="d"><b></b><tr>CELLS2</table>`,
			"t=0,0 200x40; a=0,20 100x20; b=100,20 100x20; c=0,0 200x20; d=200,0 0x20"},
		{"min-width column, table content flex basis", `<div style="display:flex"><table id="t" style="table-layout:fixed;width:300px;flex:none;flex-basis:content"><col style="min-width:50px"><tr><td id="c" colspan="2" style="width:200px"><b></b><td id="d"><b></b><tr>CELLS2</table></div>`,
			"t=0,0 216x40; a=0,20 100x20; b=100,20 100x20; c=0,0 200x20; d=200,0 16x20"},
		{"no width column, table content flex basis", `<div style="display:flex"><table id="t" style="table-layout:fixed;width:300px;flex:none;flex-basis:content"><col><tr><td id="c" colspan="2" style="width:200px"><b></b><td id="d"><b></b><tr>CELLS2</table></div>`,
			"t=0,0 216x40; a=0,20 100x20; b=100,20 100x20; c=0,0 200x20; d=200,0 16x20"},
		{"width column, table content flex basis", `<div style="display:flex"><table id="t" style="table-layout:fixed;width:300px;flex:none;flex-basis:content"><col style="width:30px"><tr><td id="c" colspan="2" style="width:200px"><b></b><td id="d"><b></b><tr>CELLS2</table></div>`,
			"t=0,0 146x40; a=0,20 30x20; b=30,20 100x20; c=0,0 130x20; d=130,0 16x20"},
	})
}

// A cell's max-width limits what its width and its content ask of the
// column, a min-width wins over both, and in a fixed-layout table the
// cell's minimum counts for nothing. A min-width or max-width that is not a
// length has no effect (InlineSizesFromStyle and
// TableTypes::CreateCellInlineConstraint, core/layout/table/
// table_layout_algorithm_types.cc:24-78 and :120-212 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The second row shows the
// columns.
func TestTableCellSizesLimitItsColumn(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"width over max-width", `<table id="t"><tr><td style="width:200px;max-width:50px"><b></b><tr>CELLS2</table>`,
			"t=0,0 66x40; a=0,20 50x20; b=50,20 16x20"},
		{"max-width below the content's minimum", `<table id="t"><tr><td style="max-width:20px"><i style="width:40px"></i><tr>CELLS2</table>`,
			"t=0,0 36x40; a=0,20 20x20; b=20,20 16x20"},
		{"min-width over width", `<table id="t"><tr><td style="width:20px;min-width:50px"><b></b><tr>CELLS2</table>`,
			"t=0,0 66x40; a=0,20 50x20; b=50,20 16x20"},
		{"min-width over max-width", `<table id="t"><tr><td style="min-width:80px;max-width:30px"><b></b><tr>CELLS2</table>`,
			"t=0,0 96x40; a=0,20 80x20; b=80,20 16x20"},
		{"max-width with padding", `<table id="t"><tr><td style="width:200px;max-width:50px;padding:0 7px"><b></b><tr>CELLS2</table>`,
			"t=0,0 80x40; a=0,20 64x20; b=64,20 16x20"},
		{"border-box width under its padding", `<table id="t"><tr><td style="box-sizing:border-box;width:10px;padding:0 20px"><b></b><tr>CELLS2</table>`,
			"t=0,0 72x40; a=0,20 56x20; b=56,20 16x20"},
		{"border-box min-width", `<table id="t"><tr><td style="box-sizing:border-box;min-width:60px;padding:0 20px"><b></b><tr>CELLS2</table>`,
			"t=0,0 76x40; a=0,20 60x20; b=60,20 16x20"},
		{"percentage max-width", `<table id="t"><tr><td style="max-width:30%"><b style="width:80px"></b><tr>CELLS2</table>`,
			"t=0,0 96x40; a=0,20 80x20; b=80,20 16x20"},
		{"percentage min-width", `<table id="t"><tr><td style="min-width:30%"><b style="width:80px"></b><tr>CELLS2</table>`,
			"t=0,0 96x40; a=0,20 80x20; b=80,20 16x20"},
		{"calc() max-width", `<table id="t"><tr><td style="max-width:calc(10px + 10%)"><b style="width:80px"></b><tr>CELLS2</table>`,
			"t=0,0 96x40; a=0,20 80x20; b=80,20 16x20"},
		{"calc() min-width", `<table id="t"><tr><td style="min-width:calc(90px + 10%)"><b style="width:80px"></b><tr>CELLS2</table>`,
			"t=0,0 96x40; a=0,20 80x20; b=80,20 16x20"},
		{"min-width in a fixed table", `<table id="t" style="table-layout:fixed;width:fit-content"><tr><td style="min-width:80px"><b></b><tr>CELLS2</table>`,
			"t=0,0 16x40; a=0,20 8x20; b=8,20 8x20"},
		{"width over max-width in a fixed table", `<table id="t" style="table-layout:fixed;width:300px"><tr><td style="width:200px;max-width:50px"><b></b><tr>CELLS2</table>`,
			"t=0,0 300x40; a=0,20 50x20; b=50,20 250x20"},
	})
}

// table-layout: fixed applies to a table of any width but auto and
// max-content (ComputedStyle::IsFixedTableLayout, core/style/
// computed_style.h:2110-2118 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestFixedTableLayoutNeedsAWidth(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"min-content", `<table id="t" style="table-layout:fixed;width:min-content"><col style="width:100px"><tr>CELLS2</table>`,
			"t=0,0 100x20; a=0,0 100x20; b=100,0 0x20"},
		{"fit-content", `<table id="t" style="table-layout:fixed;width:fit-content"><col style="width:100px"><tr><td id="a" style="width:150px"><b></b><td id="b"><b></b></table>`,
			"t=0,0 116x20; a=0,0 100x20; b=100,0 16x20"},
		{"-webkit-fit-content", `<table id="t" style="table-layout:fixed;width:-webkit-fit-content"><col style="width:100px"><tr><td id="a" style="width:150px"><b></b><td id="b"><b></b></table>`,
			"t=0,0 116x20; a=0,0 100x20; b=100,0 16x20"},
		{"max-content", `<table id="t" style="table-layout:fixed;width:max-content"><col style="width:100px"><tr><td id="a" style="width:150px"><b></b><td id="b"><b></b></table>`,
			"t=0,0 166x20; a=0,0 150x20; b=150,0 16x20"},
		{"auto", `<table id="t" style="table-layout:fixed;width:auto"><col style="width:100px"><tr><td id="a" style="width:150px"><b></b><td id="b"><b></b></table>`,
			"t=0,0 166x20; a=0,0 150x20; b=150,0 16x20"},
	})
}

// Each column's share of the table is a multiple of 1/64px, rounded down,
// and the last column that shares takes the rest
// (DistributeInlineSizeToComputedInlineSizeAuto and
// SynchronizeAssignableTableInlineSizeAndColumnsFixed, core/layout/table/
// table_layout_utils.cc:466-777 and :779-927 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestColumnSharesAreLayoutUnits(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"auto columns", `<table id="t" style="width:100px"><tr><td id="a"><b></b><td id="b"><b></b><td id="c"><b></b></table>`,
			"t=0,0 100x20; a=0,0 33.328125x20; b=33.328125,0 33.328125x20; c=66.65625,0 33.34375x20"},
		{"fixed columns", `<table id="t" style="width:400px"><col style="width:100px"><col style="width:70px"><col style="width:60px"><tr><td id="a"><b></b><td id="b"><b></b><td id="c"><b></b></table>`,
			"t=0,0 400x20; a=0,0 173.90625x20; b=173.90625,0 121.734375x20; c=295.640625,0 104.359375x20"},
		{"percentage column", `<table id="t" style="width:83px"><col style="width:30%"><tr>CELLS2</table>`,
			"t=0,0 83x20; a=0,0 24.890625x20; b=24.890625,0 58.109375x20"},
		{"percentage column, auto-width table", `<table id="t"><col style="width:30%"><col style="width:50px"><tr>CELLS2</table>`,
			"t=0,0 71.421875x20; a=0,0 21.421875x20; b=21.421875,0 50x20"},
		{"percentage column in a fixed table", `<table id="t" style="table-layout:fixed;width:301px"><col style="width:30%"><col style="width:70px"><tr>CELLS2</table>`,
			"t=0,0 301x20; a=0,0 90.296875x20; b=90.296875,0 210.703125x20"},
	})
}

// A cell in another writing mode than its table is laid out to measure it,
// but nested ones do not multiply the layouts at every level: 12 levels take
// at most 4 times those of 6 (quadratic in the depth). Blink's layout cache
// answers for the later ones.
func TestTableNestedOrthogonalCellsStayQuadratic(t *testing.T) {
	for _, tt := range []struct{ name, columns, size string }{
		{"no width", "", ""},
		{"cell width", "", ";width:40px;height:40px"},
		{"column width", `<div style="display:table-column;width:40px;height:40px"></div>`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			open := func(level int) string {
				mode := [...]string{"vertical-rl", "horizontal-tb"}[level%2]
				return `<div style="display:table">` + tt.columns + `<div style="display:table-cell;writing-mode:` + mode + tt.size + `">`
			}
			six := nestedLayoutRuns(t, "width:300px", open, 6)
			if twelve := nestedLayoutRuns(t, "width:300px", open, 12); twelve > 4*six {
				t.Errorf("12 levels take %d layouts, 6 take %d", twelve, six)
			}
		})
	}
}

// A cell's content is measured with no available size, and its percentages
// as 0, whatever the size of the table (TableTypes::CreateCellInlineConstraint,
// core/layout/table/table_layout_algorithm_types.cc:139-158 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTableOrthogonalCellPercentagePadding(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"shrink-to-fit container", `<div style="float:left"><table id="t"><tr><td id="a" style="writing-mode:vertical-rl;padding-left:10%"><b></b><td id="b"><b></b></table></div>`,
			"t=0,0 32x20; a=0,0 16x20; b=16,0 16x20"},
		{"flex item", `<div style="display:flex"><div><table id="t"><tr><td id="a" style="writing-mode:vertical-rl;padding-left:10%"><b></b><td id="b"><b></b></table></div></div>`,
			"t=0,0 32x20; a=0,0 16x20; b=16,0 16x20"},
	})
}

// A cell's scrollbar is inside its sizes: only its border and padding are
// added to them (the call of InlineSizesFromStyle in TableTypes::
// CreateCellInlineConstraint, core/layout/table/
// table_layout_algorithm_types.cc:171-173 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTableCellScrollbarIsInsideItsSizes(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"width", `<table id="t"><tr><td style="overflow-y:scroll;width:100px"><b></b><tr>CELLS2</table>`,
			"t=0,0 116x40; a=0,20 100x20; b=100,20 16x20"},
		{"min-width", `<table id="t"><tr><td style="overflow-y:scroll;min-width:100px"><b></b><tr>CELLS2</table>`,
			"t=0,0 116x40; a=0,20 100x20; b=100,20 16x20"},
		{"max-width", `<table id="t"><tr><td style="overflow-y:scroll;width:200px;max-width:60px"><b></b><tr>CELLS2</table>`,
			"t=0,0 76x40; a=0,20 60x20; b=60,20 16x20"},
		{"border-box width under the scrollbar", `<table id="t"><tr><td id="a" style="overflow-y:scroll;box-sizing:border-box;width:5px"></table>`,
			"t=0,0 15x0; a=0,0 15x0"},
		{"width with padding", `<table id="t"><tr><td style="overflow-y:scroll;width:100px;padding:0 7px"><b></b><tr>CELLS2</table>`,
			"t=0,0 130x40; a=0,20 114x20; b=114,20 16x20"},
		{"percentage in a fixed table", `<table id="t" style="table-layout:fixed;width:300px"><tr><td style="overflow-y:scroll;width:30%"><b></b><tr>CELLS2</table>`,
			"t=0,0 300x40; a=0,20 90x20; b=90,20 210x20"},
		{"width in a fixed table", `<table id="t" style="table-layout:fixed;width:300px"><tr><td style="overflow-y:scroll;width:100px"><b></b><tr>CELLS2</table>`,
			"t=0,0 300x40; a=0,20 100x20; b=100,20 200x20"},
	})
}

// A column of an auto-layout table is mergeable when no cell starts in it and
// no column element gives it a width or a percentage; a min-width does not
// count. It gets no share of the table or of a spanning cell, but the first
// column of each spanning cell always takes one, or the first that is not
// collapsed (EnsureDistributableColumnExists, core/layout/table/
// table_layout_utils.cc:33-83, and the is_mergeable skips of
// DistributeInlineSizeToComputedInlineSizeAuto, :466-777), and the columns
// after the last one a cell starts in do not exist (ComputeMaxColumn,
// table_layout_utils.h:155-163), all @
// feb46ee808abee961e9321277b70b55697d3f8ad.
func TestTableMergeableColumns(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"min-width columns under a colspan", `<table id="t"><col style="min-width:36px"><col><tr><td id="a" colspan="2"><b style="width:40px"></b></table>`,
			"t=0,0 40x20; a=0,0 40x20"},
		{"a third column of the span", `<table id="t"><col style="min-width:36px"><col><tr><td id="a" colspan="3"><b style="width:40px"></b></table>`,
			"t=0,0 40x20; a=0,0 40x20"},
		{"min-width on the second", `<table id="t"><col><col style="min-width:60px"><tr><td id="a" colspan="2"><b style="width:80px"></b></table>`,
			"t=0,0 80x20; a=0,0 80x20"},
		{"fixed layout without a width", `<table id="t" style="table-layout:fixed"><col style="min-width:36px"><col><tr><td id="a" colspan="2"><b style="width:40px"></b></table>`,
			"t=0,0 40x20; a=0,0 40x20"},
		{"every column is mergeable", `<table id="t"><col><col><col><tr><td id="a" colspan="3"><b style="width:40px"></b><tr><td id="b" colspan="3"><b style="width:16px"></b></table>`,
			"t=0,0 40x40; a=0,0 40x20; b=0,20 40x20"},
		{"several side by side", `<table id="t" style="width:300px"><col style="min-width:36px"><col span="3"><tr><td id="a" colspan="4"><b style="width:40px"></b><td id="b"><b style="width:20px"></b></table>`,
			"t=0,0 300x20; a=0,0 200x20; b=200,0 100x20"},
		{"min-widths side by side", `<table id="t"><col style="min-width:30px"><col style="min-width:50px"><col><tr><td id="a" colspan="3"><b style="width:40px"></b><td id="b"><b style="width:20px"></b></table>`,
			"t=0,0 110x20; a=0,0 73.328125x20; b=73.328125,0 36.671875x20"},
		{"between two real ones", `<table id="t" style="width:300px"><col><col style="min-width:36px"><col><col><tr><td id="a"><b style="width:16px"></b><td id="b" colspan="2"><b style="width:40px"></b><td id="c"><b style="width:20px"></b></table>`,
			"t=0,0 300x20; a=0,0 63.15625x20; b=63.15625,0 157.890625x20; c=221.046875,0 78.953125x20"},
		{"a cell starts in the second", `<table id="t" style="width:300px"><col style="min-width:36px"><col><tr><td id="a" colspan="2"><b style="width:40px"></b><tr><td id="b"><b style="width:16px"></b><td id="c"><b style="width:20px"></b></table>`,
			"t=0,0 300x40; a=0,0 300x20; b=0,20 192.84375x20; c=192.84375,20 107.15625x20"},
		{"staggered spans", `<table id="t" style="width:300px"><tr><td id="a" colspan="2"><b style="width:40px"></b><td id="b" colspan="2"><b style="width:40px"></b><tr><td><b style="width:16px"></b><td id="c" colspan="2"><b style="width:60px"></b><td><b style="width:16px"></b></table>`,
			"t=0,0 300x40; a=0,0 181.015625x20; b=181.015625,0 118.984375x20; c=103.4375,20 155.15625x20"},
		{"rowspan and colspan", `<table id="t" style="width:300px"><col style="min-width:36px"><tr><td id="a" colspan="3" rowspan="2"><b style="width:40px"></b><tr><td id="b" colspan="2"><b style="width:30px"></b><td id="c"><b style="width:20px"></b></table>`,
			"t=0,0 300x20; a=0,0 133.328125x20; b=133.328125,0 100x20; c=233.328125,0 66.671875x20"},
		{"max-width and zero width", `<table id="t" style="width:300px"><col style="max-width:30px"><col style="width:0"><col><tr><td id="a" colspan="3"><b style="width:40px"></b><td id="b"><b style="width:20px"></b></table>`,
			"t=0,0 300x20; a=0,0 200x20; b=200,0 100x20"},
		{"a percentage column in the span", `<table id="t" style="width:300px"><col style="min-width:36px"><col style="width:30%"><col><tr><td id="a" colspan="3"><b style="width:40px"></b><td id="b"><b style="width:20px"></b></table>`,
			"t=0,0 300x20; a=0,0 225x20; b=225,0 75x20"},
		{"a width in the span", `<table id="t" style="width:300px"><col style="min-width:36px"><col style="width:30px"><col><tr><td id="a" colspan="3"><b style="width:80px"></b><td id="b"><b style="width:20px"></b></table>`,
			"t=0,0 300x20; a=0,0 222.84375x20; b=222.84375,0 77.15625x20"},
		{"a collapsed column is not the first", `<table id="t"><col style="visibility:collapse"><col><tr><td id="a" colspan="2"><b style="width:40px"></b><td id="b"><b style="width:20px"></b></table>`,
			"t=0,0 60x20; a=0,0 40x20; b=40,0 20x20"},
		{"border spacing after the last cell", `<table id="t" style="border-spacing:5px"><tr><td id="a" colspan="3"><b style="width:40px"></b></table>`,
			"t=0,0 50x30; a=5,5 40x20"},
		{"collapsed borders", `<table id="t" style="border-collapse:collapse"><tr><td id="a" colspan="3" style="border:4px solid"><b style="width:40px"></b><tr><td id="b" style="border:4px solid"><b style="width:16px"></b></table>`,
			"t=0,0 48x52; a=2,2 44x24; b=2,26 44x24"},
	})
}

// A spanning cell's percentage goes to the columns it spans that are neither
// mergeable nor a percentage, as 32-bit floats
// (DistributeColspanCellToColumnsAuto, core/layout/table/
// table_layout_utils.cc:1010-1123 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTableColspanCellPercentage(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"50% of three columns", `<table id="t"><tr><td id="a" colspan="3" style="width:50%"><b style="width:40px"></b></table>`,
			"t=0,0 80x20; a=0,0 80x20"},
		{"10% beside a cell", `<table id="t"><tr><td id="a" colspan="3" style="width:10%"><b style="width:37px"></b><td id="b"><b style="width:20px"></b></table>`,
			"t=0,0 370x20; a=0,0 37x20; b=37,0 333x20"},
		{"over columns of its row", `<table id="t" style="width:300px"><tr><td id="a" colspan="3" style="width:50%"><b style="width:40px"></b><tr><td id="b"><b style="width:16px"></b><td id="c"><b style="width:20px"></b></table>`,
			"t=0,0 300x40; a=0,0 300x20; b=0,20 133.328125x20; c=133.328125,20 166.671875x20"},
		{"beside a percentage column", `<table id="t" style="width:300px"><col style="width:20%"><col style="min-width:36px"><tr><td id="a" colspan="3" style="width:50%"><b style="width:40px"></b><td id="b"><b style="width:20px"></b></table>`,
			"t=0,0 300x20; a=0,0 60x20; b=60,0 240x20"},
		{"every column a percentage", `<table id="t" style="width:301px"><tr><td id="a" colspan="2" style="width:30%"><b style="width:40px"></b><td id="b" style="width:20%"><b style="width:20px"></b><tr><td><b style="width:16px"></b><td id="c"><b style="width:16px"></b><td></table>`,
			"t=0,0 301x40; a=0,0 180.59375x20; b=180.59375,0 120.40625x20; c=90.296875,20 90.296875x20"},
		{"100% over three columns", `<div style="width:max-content"><table id="t"><tr><td id="a" colspan="3" style="width:100%"><b style="width:60px"></b><td id="b"><b style="width:20px"></b><tr><td><b style="width:16px"></b><td><b style="width:16px"></b><td><b style="width:16px"></b></table></div>`,
			"t=0,0 1e+06x40; a=0,0 999980x20; b=999980,0 20x20"},
		{"one percentage column", `<table id="t" style="width:11857px"><tr><td id="a" style="width:33%"><b style="width:16px"></b></table>`,
			"t=0,0 11856.984375x20; a=0,0 11856.984375x20"},
	})
}

// A table without cells has no mergeable columns, so their min-width gives it
// no inline size (ApplyCellConstraintsToColumnConstraints, core/layout/table/
// table_layout_utils.cc:88-119 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTableWithoutColumns(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"column with a min-width", `<table id="t"><col style="min-width:36px"></table>`,
			"t=0,0 0x0"},
		{"wider table", `<table id="t" style="width:200px"><col style="min-width:36px"></table>`,
			"t=0,0 200x0"},
		{"narrower table", `<table id="t" style="width:100px"><col style="min-width:136px"></table>`,
			"t=0,0 100x0"},
		{"caption", `<table id="t"><col style="min-width:80px"><caption id="a"><b style="width:50px"></b></caption></table>`,
			"t=0,0 50x20; a=0,0 50x20"},
		{"empty row", `<table id="t"><col style="min-width:36px"><col style="max-width:30px"><tr></table>`,
			"t=0,0 0x0"},
	})
}

// A calc() below 0 counts as 0 in a cell's and a column's sizes and
// percentages (CSSMathFunctionValue::ComputeLengthPx and ComputePercentage,
// core/css/css_math_function_value.cc:80-87, :116-124 @
// feb46ee808abee961e9321277b70b55697d3f8ad), but the percentage of a calc()
// with a length stays below 0.
func TestTableNegativeCalcSizes(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"max-width", `<table id="t"><tr><td id="a" style="padding:0 7px;max-width:calc(-10px)"><b></b><td id="b"><b></b></table>`,
			"t=0,0 30x20; a=0,0 14x20; b=14,0 16x20"},
		{"max-width of a spanning cell", `<table id="t"><tr><td id="a" colspan="2" style="padding:0 7px;max-width:calc(-10px)"><b></b><td id="b"><b></b><tr><td id="c"><td id="d"></table>`,
			"t=0,0 30x20; a=0,0 14x20; b=14,0 16x20; c=0,20 7x0; d=7,20 7x0"},
		{"width in a fixed table", `<table id="t" style="table-layout:fixed;width:300px"><tr><td id="a" style="padding:0 7px;width:calc(-10px)"><b></b><td id="b"><b></b></table>`,
			"t=0,0 300x20; a=0,0 14x20; b=14,0 286x20"},
		{"percentage max-width", `<table id="t" style="width:300px"><tr><td style="width:50%;max-width:calc(-10%)"><td><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 16x20; b=16,0 284x20"},
		{"percentage width in a fixed table", `<table id="t" style="table-layout:fixed;width:300px"><tr><td style="width:calc(-10%)"><td><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 0x20; b=0,0 300x20"},
		{"percentage and 0px in a fixed table", `<table id="t" style="table-layout:fixed;width:300px"><tr><td style="width:calc(-10% + 0px)"><td><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 0x20; b=0,0 300x20"},
		{"column percentage in a fixed table", `<table id="t" style="table-layout:fixed;width:300px"><col style="width:calc(-10%)"><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 150x20; b=150,0 150x20"},
		{"column percentage and 0px stays below 0", `<table id="t" style="width:300px"><col style="width:calc(-10% + 0px)"><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 16x20; b=16,0 284x20"},
		{"column percentage and 0px in a fixed table", `<table id="t" style="table-layout:fixed;width:300px"><col style="width:calc(-10% + 0px)"><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 0x20; b=0,0 300x20"},
		{"height", `<table id="t"><tr><td id="a" style="padding:7px 0;height:calc(-10px)"><td id="b"></table>`,
			"t=0,0 0x14; a=0,0 0x14; b=0,0 0x14"},
	})
}

// A math function of percentages alone is a percentage in max-width too. One
// with a length is a calculated Length: width reads a calc() whose pixels are
// 0, max-width does not (InlineSizesFromStyle,
// table/table_layout_algorithm_types.cc:62-78 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTableCellPercentageMath(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"calc() max-width", `<table id="t" style="width:300px"><tr><td style="width:50%;max-width:calc(20%)"><td><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 60x20; b=60,0 240x20"},
		{"min() max-width", `<table id="t" style="width:300px"><tr><td style="width:50%;max-width:min(20%,30%)"><td><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 60x20; b=60,0 240x20"},
		{"max-width with 0px", `<table id="t" style="width:300px"><tr><td style="width:50%;max-width:calc(20% + 0px)"><td><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 150x20; b=150,0 150x20"},
		{"width with 0px", `<table id="t" style="width:300px"><tr><td style="width:calc(20% + 0px)"><td><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 60x20; b=60,0 240x20"},
	})
}
