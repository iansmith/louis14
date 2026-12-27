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
