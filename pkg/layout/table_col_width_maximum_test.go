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
