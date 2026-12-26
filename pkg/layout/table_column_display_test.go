package layout

import (
	"strings"
	"testing"
)

// tableColumnCase is a page and the boxes Chrome 159 gives its elements,
// one "id=boxRect" each. html may use the words of tableColumnMarkup.
type tableColumnCase struct{ name, html, want string }

const tableColumnCSS = `<!DOCTYPE html><style>body { margin: 0; line-height: 20px }
.col { display: table-column } .grp { display: table-column-group }
.tbl { display: table } .row { display: table-row } .cell { display: table-cell } td { padding: 0 }
table { border-spacing: 0 } button { margin: 0; padding: 0; border: 0; vertical-align: top; width: 30px; height: 20px }
b { display: block; width: 16px; height: 20px }
i { display: inline-block; width: 9px; height: 7px; vertical-align: top }</style><body><div style="width: 400px">`

// tableColumnMarkup expands an image URL, the cells #a and #b (CELLS1 has #a
// only) of a <tr>, and a row of such cells made of <div>s.
var tableColumnMarkup = strings.NewReplacer(
	"PNG", fakeImageDataURL(1, 1),
	"CELLS1", `<td id="a"><b></b>`,
	"CELLS2", `<td id="a"><b></b><td id="b"><b></b>`,
	"ROW1", `<div class="row"><div class="cell" id="a"><b></b></div></div>`,
	"ROW2", `<div class="row"><div class="cell" id="a"><b></b></div><div class="cell" id="b"><b></b></div></div>`,
)

func checkTableColumnCases(t *testing.T, cases []tableColumnCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, tableColumnCSS+tableColumnMarkup.Replace(c.html))
			var got []string
			for want := range strings.SplitSeq(c.want, "; ") {
				id, _, _ := strings.Cut(want, "=")
				got = append(got, id+"="+boxRect(findBoxByID(root, id)))
			}
			if got := strings.Join(got, "; "); got != c.want {
				t.Errorf("boxes\n got %s\nwant %s", got, c.want)
			}
		})
	}
}

// checkPseudoTexts checks the texts of the page's pseudo-elements of one
// kind, in order.
func checkPseudoTexts(t *testing.T, src, pseudo, want string) {
	t.Helper()
	root := layoutRootTestHTML(t, tableColumnCSS+src)
	if got := strings.Join(pseudoTexts(root, pseudo), " "); got != want {
		t.Errorf("%s texts %q, want %q", pseudo, got, want)
	}
}

// An element of any name with display: table-column or table-column-group
// is a column or a column group: it sets the widths of the columns, and only
// a <col> or <colgroup> reads its span attribute, clamped to 1..1000
// (LayoutObject::CreateObject, core/layout/layout_object.cc:404-406;
// LayoutTableColumn::UpdateFromElement, core/layout/table/
// layout_table_column.cc:152-172; HTMLTableColElement::ParseAttribute,
// core/html/html_table_col_element.cc:62-74, all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTableColumnDisplaySetsColumnWidths(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"div cols fixed", `<div class="tbl" id="t" style="table-layout:fixed;width:300px;border-spacing:0"><div class="col"></div><div class="col" style="width:200px"></div><div class="col"></div><div class="row"><div class="cell" id="a"><b></b></div><div class="cell" id="b"><b></b></div><div class="cell" id="c"><b></b></div></div></div>`,
			"t=0,0 300x20; a=0,0 50x20; b=50,0 200x20; c=250,0 50x20"},
		{"div group span", `<div class="tbl" id="t"><div class="grp" span=2 style="width:70px"></div>ROW2</div>`,
			"t=0,0 86x20; a=0,0 70x20; b=70,0 16x20"},
		{"div col span", `<div class="tbl" id="t"><div class="col" span=2 style="width:70px"></div>ROW2</div>`,
			"t=0,0 86x20; a=0,0 70x20; b=70,0 16x20"},
		{"col span", `<table id="t"><col span=2 style="width:70px"><tr>CELLS2</table>`,
			"t=0,0 140x20; a=0,0 70x20; b=70,0 70x20"},
		{"colgroup span", `<table id="t"><colgroup span=2 style="width:70px"></colgroup><tr>CELLS2</table>`,
			"t=0,0 140x20; a=0,0 70x20; b=70,0 70x20"},
		{"span0", `<table id="t"><col span=0 style="width:70px"><col style="width:40px"><tr>CELLS2</table>`,
			"t=0,0 110x20; a=0,0 70x20; b=70,0 40x20"},
		{"span neg", `<table id="t"><col span=-2 style="width:70px"><col style="width:40px"><tr>CELLS2</table>`,
			"t=0,0 110x20; a=0,0 70x20; b=70,0 40x20"},
		{"span ws", `<table id="t"><col span=" +2" style="width:70px"><col style="width:40px"><tr><td id="a"><b></b><td id="b"><b></b><td id="c"><b></b></table>`,
			"t=0,0 180x20; a=0,0 70x20; b=70,0 70x20; c=140,0 40x20"},
		{"span junk", `<table id="t"><col span="x2" style="width:70px"><col style="width:40px"><tr><td id="a"><b></b><td id="b"><b></b><td id="c"><b></b></table>`,
			"t=0,0 126x20; a=0,0 70x20; b=70,0 40x20; c=110,0 16x20"},
		{"span over 32 bits", `<table id="t" style="table-layout:fixed;width:1000px"><col span="4294967296"><tr>CELLS2</table>`,
			"t=0,0 1000x20; a=0,0 1x20; b=1,0 1x20"},
		{"span over 32 bits, junk", `<table id="t" style="table-layout:fixed;width:1000px"><col span=" +99999999999999999999x"><tr>CELLS2</table>`,
			"t=0,0 1000x20; a=0,0 1x20; b=1,0 1x20"},
		{"span under -32 bits", `<table id="t" style="table-layout:fixed;width:1000px"><col span="-4294967296"><tr>CELLS2</table>`,
			"t=0,0 1000x20; a=0,0 500x20; b=500,0 500x20"},
		{"col display on colgroup element", `<table id="t"><colgroup span=2 style="display:table-column;width:50px"><col style="width:70px"></colgroup><tr>CELLS2</table>`,
			"t=0,0 100x20; a=0,0 50x20; b=50,0 50x20"},
		{"group display on col element", `<table id="t"><col span=2 style="display:table-column-group;width:50px"><tr>CELLS2</table>`,
			"t=0,0 32x20; a=0,0 16x20; b=16,0 16x20"},
		{"wm col", `<div class="tbl" id="t"><div class="col" style="writing-mode:vertical-rl;width:70px;height:30px"></div>ROW1</div>`,
			"t=0,0 70x20; a=0,0 70x20"},
		{"vertical table col height", `<table id="t" style="writing-mode:vertical-rl"><col style="width:90px;height:70px"><tr>CELLS1</table>`,
			"t=0,0 16x70; a=0,0 16x70"},
		{"col block", `<table id="t"><col id="x" style="display:block;width:70px;height:9px"><tr>CELLS2</table>`,
			"t=0,0 32x20; x=none; a=0,0 16x20; b=16,0 16x20"},
		{"col none", `<table id="t"><col style="display:none;width:70px"><col style="width:40px"><tr>CELLS2</table>`,
			"t=0,0 56x20; a=0,0 40x20; b=40,0 16x20"},
		{"colgroup none", `<table id="t"><colgroup style="display:none;width:70px"><col style="width:70px"></colgroup><col style="width:40px"><tr>CELLS2</table>`,
			"t=0,0 56x20; a=0,0 40x20; b=40,0 16x20"},
		{"colgroup contents", `<table id="t"><colgroup style="display:contents;width:90px"><col style="width:70px"></colgroup><col style="width:40px"><tr>CELLS2</table>`,
			"t=0,0 110x20; a=0,0 70x20; b=70,0 40x20"},
		{"before col", `<style>#t::before{content:"xx";display:table-column;width:70px}</style><div class="tbl" id="t">ROW1</div>`,
			"t=0,0 70x20; a=0,0 70x20"},
		{"collapse border", `<table id="t" style="border-collapse:collapse"><col style="border:10px solid"><col><tr>CELLS2</table>`,
			"t=0,0 52x40; a=5,5 26x30; b=31,5 21x30"},
		{"collapse border div", `<div class="tbl" id="t" style="border-collapse:collapse"><div class="col" style="border:10px solid"></div><div class="col"></div>ROW2</div>`,
			"t=0,0 52x40; a=5,5 26x30; b=31,5 21x30"},
		{"collapse border grp", `<div class="tbl" id="t" style="border-collapse:collapse"><div class="grp" style="border:10px solid"><div class="col"></div><div class="col"></div></div>ROW2</div>`,
			"t=0,0 52x40; a=5,5 21x30; b=26,5 21x30"},
	})
}

// A group's columns are its children: the group's own span does not count,
// and its width is the default of the ones that have no width of their own,
// but in a fixed-layout table. A column's max-width does not cut it when its
// group has a width (VisitLayoutTableColumn, core/layout/table/
// layout_table_column_visitor.h:34-79; ColumnConstraintsBuilder, core/layout/
// table/table_layout_utils.cc:336-393; TableTypes::CreateColumn, core/layout/
// table/table_layout_algorithm_types.cc:86-115, all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTableColumnGroupWithColumns(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"colgroup width children", `<table id="t"><colgroup style="width:70px"><col><col></colgroup><tr>CELLS2</table>`,
			"t=0,0 140x20; a=0,0 70x20; b=70,0 70x20"},
		{"colgroup width child own", `<table id="t"><colgroup style="width:70px"><col style="width:30px"><col></colgroup><tr>CELLS2</table>`,
			"t=0,0 100x20; a=0,0 30x20; b=30,0 70x20"},
		{"colgroup width children fixed", `<table id="t" style="table-layout:fixed;width:300px"><colgroup style="width:70px"><col><col></colgroup><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 150x20; b=150,0 150x20"},
		{"colgroup pct children", `<table id="t" style="width:300px"><colgroup style="width:70%"><col><col></colgroup><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 150x20; b=150,0 150x20"},
		{"colgroup minw children", `<table id="t"><colgroup style="min-width:70px"><col><col></colgroup><tr>CELLS2</table>`,
			"t=0,0 32x20; a=0,0 16x20; b=16,0 16x20"},
		{"colgroup spanattr children", `<table id="t"><colgroup span=3 style="width:70px"><col></colgroup><col style="width:90px"><tr>CELLS2</table>`,
			"t=0,0 160x20; a=0,0 70x20; b=70,0 90x20"},
		{"group min raises default", `<table id="t"><colgroup style="width:20px;min-width:50px"><col></colgroup><tr>CELLS1</table>`,
			"t=0,0 50x20; a=0,0 50x20"},
		{"group width with own and later column", `<table id="t"><colgroup style="width:70px"><col><col style="width:30px"></colgroup><col><tr><td id="a"><b></b><td id="b"><b></b><td id="c"><b></b></table>`,
			"t=0,0 116x20; a=0,0 70x20; b=70,0 30x20; c=100,0 16x20"},
		{"group width, col max", `<table id="t"><colgroup style="width:100px"><col style="max-width:40px"></colgroup><tr>CELLS2</table>`,
			"t=0,0 116x20; a=0,0 100x20; b=100,0 16x20"},
		{"group width, col max, group min", `<table id="t"><colgroup style="width:30px;min-width:60px"><col style="max-width:40px"></colgroup><tr>CELLS1</table>`,
			"t=0,0 60x20; a=0,0 60x20"},
		{"group width, col own width over max", `<table id="t"><colgroup style="width:100px"><col style="width:90px;max-width:40px"></colgroup><tr>CELLS2</table>`,
			"t=0,0 106x20; a=0,0 90x20; b=90,0 16x20"},
		{"group width, col own width over max, fixed", `<table id="t" style="table-layout:fixed;width:300px"><colgroup style="width:100px"><col style="width:90px;max-width:40px"></colgroup><tr>CELLS2</table>`,
			"t=0,0 300x20; a=0,0 90x20; b=90,0 210x20"},
		{"vertical group height, col max", `<table id="t" style="writing-mode:vertical-lr"><colgroup style="height:100px"><col style="max-height:40px"></colgroup><tr>CELLS2</table>`,
			"t=0,0 16x120; a=0,0 16x100; b=0,100 16x20"},
		{"col in group block", `<table id="t"><colgroup style="width:50px"><col style="display:block;width:70px"></colgroup><col style="width:40px"><tr>CELLS2</table>`,
			"t=0,0 90x20; a=0,0 50x20; b=50,0 40x20"},
	})
}

// A column element past the last cell adds a column when it has a width or a
// percentage, or when the table has a fixed layout
// (ApplyCellConstraintsToColumnConstraints, core/layout/table/
// table_layout_utils.cc:90-118; ComputeMaximumNonMergeableColumnCount,
// :1428-1448, both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTableColumnsPastTheLastCell(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"width past cells", `<div class="tbl" id="t"><div class="col"></div><div class="col" style="width:30px"></div>ROW1</div>`,
			"t=0,0 46x20; a=0,0 16x20"},
		{"percent past cells", `<div class="tbl" id="t"><div class="col"></div><div class="col" style="width:50%"></div>ROW1</div>`,
			"t=0,0 32x20; a=0,0 16x20"},
		{"no width past cells", `<div class="tbl" id="t" style="border-spacing:5px"><div class="col"></div><div class="col"></div>ROW1</div>`,
			"t=0,0 26x30; a=5,5 16x20"},
		{"min-width only past cells", `<div class="tbl" id="t" style="border-spacing:5px"><div class="col"></div><div class="col" style="min-width:30px"></div>ROW1</div>`,
			"t=0,0 26x30; a=5,5 16x20"},
		{"zero width past cells", `<div class="tbl" id="t" style="border-spacing:5px"><div class="col"></div><div class="col" style="width:0"></div>ROW1</div>`,
			"t=0,0 26x30; a=5,5 16x20"},
		{"width past, spacing", `<div class="tbl" id="t" style="border-spacing:5px"><div class="col"></div><div class="col" style="width:30px"></div>ROW1</div>`,
			"t=0,0 61x30; a=5,5 16x20"},
		{"trailing after width", `<div class="tbl" id="t" style="border-spacing:5px"><div class="col"></div><div class="col" style="width:30px"></div><div class="col"></div>ROW1</div>`,
			"t=0,0 61x30; a=5,5 16x20"},
		{"fixed no width past", `<div class="tbl" id="t" style="table-layout:fixed;width:100px"><div class="col"></div><div class="col"></div>ROW1</div>`,
			"t=0,0 100x20; a=0,0 50x20"},
		{"fixed width past, spacing", `<div class="tbl" id="t" style="table-layout:fixed;width:100px;border-spacing:5px"><div class="col"></div><div class="col" style="width:30px"></div>ROW1</div>`,
			"t=0,0 100x30; a=5,5 55x20"},
		{"only col", `<div class="tbl" id="t"><div class="col" style="width:30px"></div></div>`,
			"t=0,0 30x0"},
		{"only col spacing", `<div class="tbl" id="t" style="border-spacing:5px"><div class="col" style="width:30px"></div></div>`,
			"t=0,0 40x0"},
		{"only col collapsed", `<div class="tbl" id="t" style="border-collapse:collapse"><div class="col" style="width:30px;border:4px solid"></div></div>`,
			"t=0,0 30x0"},
		{"group width past", `<div class="tbl" id="t"><div class="col"></div><div class="grp" style="width:30px"></div>ROW1</div>`,
			"t=0,0 46x20; a=0,0 16x20"},
		{"group child past", `<div class="tbl" id="t"><div class="col"></div><div class="grp" style="width:30px"><div class="col"></div><div class="col"></div></div>ROW1</div>`,
			"t=0,0 76x20; a=0,0 16x20"},
		{"collapsed past, col border", `<div class="tbl" id="t" style="border-collapse:collapse"><div class="col"></div><div class="col" style="width:30px;border:4px solid"></div>ROW1</div>`,
			"t=0,0 50x24; a=0,2 18x20"},
		{"vertical past", `<div class="tbl" id="t" style="writing-mode:vertical-lr"><div class="col"></div><div class="col" style="height:30px"></div>ROW1</div>`,
			"t=0,0 16x50; a=0,0 16x20"},
		{"vertical collapsed past", `<div class="tbl" id="t" style="writing-mode:vertical-lr;border-collapse:collapse"><div class="col"></div><div class="col" style="height:30px;border:4px solid"></div>ROW1</div>`,
			"t=0,0 20x54; a=2,0 16x22"},
		{"wide table", `<div class="tbl" id="t" style="width:100px"><div class="col"></div><div class="col" style="width:30px"></div>ROW1</div>`,
			"t=0,0 100x20; a=0,0 70x20"},
		{"real col span", `<table id="t" style="border-spacing:0"><col><col span="2" width="30"><tr><td id="a"><b></b></table>`,
			"t=0,0 76x20; a=0,0 16x20"},
	})
}

// A column has no children and a column group only columns: anything else
// inside them makes no box (LayoutTableColumn::IsChildAllowed and
// CanHaveChildren, core/layout/table/layout_table_column.cc:118-129 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTableColumnHasNoOtherChildren(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"text in col", `<div class="tbl" id="t"><div class="col" style="width:70px">text<div id="x">block</div></div>ROW2</div>`,
			"t=0,0 86x20; x=none; a=0,0 70x20; b=70,0 16x20"},
		{"text in grp", `<div class="tbl" id="t"><div class="grp" style="width:70px">text<div id="x">block</div></div>ROW2</div>`,
			"t=0,0 86x20; x=none; a=0,0 70x20; b=70,0 16x20"},
		{"grp with row child", `<div class="tbl" id="t"><div class="grp" style="width:70px">text<div class="row" id="x"><div class="cell">zz</div></div><div class="col" style="width:33px"></div>more</div>ROW2</div>`,
			"t=0,0 49x20; x=none; a=0,0 33x20; b=33,0 16x20"},
		{"grp in grp", `<div class="tbl" id="t"><div class="grp"><div class="grp" style="width:70px"><div class="col" style="width:55px"></div></div></div>ROW2</div>`,
			"t=0,0 32x20; a=0,0 16x20; b=16,0 16x20"},
		{"grp contents col", `<div class="tbl" id="t"><div class="grp"><div style="display:contents;color:red">tt<div class="col" style="width:55px"></div></div></div>ROW2</div>`,
			"t=0,0 71x20; a=0,0 55x20; b=55,0 16x20"},
		{"img col in grp", `<div class="tbl" id="t"><div class="grp"><img id="x" src="PNG" style="display:table-column;width:30px;height:20px"></div>ROW1</div>`,
			"t=0,0 16x20; x=none; a=0,0 16x20"},
		{"before in grp", `<style>#g::before{content:"xx";display:table-column;width:70px}</style><div class="tbl" id="t"><div class="grp" id="g"></div>ROW2</div>`,
			"t=0,0 86x20; a=0,0 70x20; b=70,0 16x20"},
		{"before in col", `<style>#g::before{content:"xx"}</style><div class="tbl" id="t"><div class="col" id="g"></div>ROW2</div>`,
			"t=0,0 32x20; a=0,0 16x20; b=16,0 16x20"},
		{"content of a column pseudo-element", `<style>#t::before{content:"a" url(PNG) "b";display:table-column;width:70px}</style><div class="tbl" id="t">ROW2</div>`,
			"t=0,0 86x20; a=0,0 70x20; b=70,0 16x20"},
		{"content of a group pseudo-element", `<style>#t::after{content:"zz" url(PNG);display:table-column-group;width:70px}</style><div class="tbl" id="t">ROW2</div>`,
			"t=0,0 86x20; a=0,0 70x20; b=70,0 16x20"},
		{"abs in col", `<div id="p" style="position:relative"><div class="tbl"><div class="col"><div id="x" style="position:absolute;width:9px;height:9px"></div></div></div></div>`,
			"p=0,0 400x0; x=none"},
		{"col ws pre", `<div class="tbl" id="t" style="white-space:pre"><div class="grp"> <div class="col" style="width:70px"></div> </div>ROW1</div>`,
			"t=0,0 70x20; a=0,0 70x20"},
	})
}

// A column whose parent is not a table gets an anonymous one, like the
// other table parts, and shares it with the parts next to it
// (LayoutObject::RequiresAnonymousTableWrappers, core/layout/
// layout_object.cc:592-620 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// A floated, absolutely positioned, flex or grid item column is a block
// (EquivalentBlockDisplay, core/css/resolver/style_adjuster.cc:284-296 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTableColumnOutsideATable(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"col outside", `<div id="p" style="width:100px"><div class="col" style="width:70px">text</div></div>`,
			"p=0,0 100x0"},
		{"col then row outside", `<div id="p"><div class="col" style="width:70px"></div> ROW1</div>`,
			"p=0,0 400x20; a=0,0 70x20"},
		{"grp outside with col", `<div id="p"><div class="grp"><div class="col" style="width:70px"></div></div><div class="cell" id="a"><b></b></div></div>`,
			"p=0,0 400x20; a=0,0 70x20"},
		{"col in row", `<div class="tbl" id="t"><div class="row"><div class="cell" id="a"><b></b></div><div class="col" style="width:70px;height:50px"></div><div class="cell" id="b"><b></b></div></div></div>`,
			"t=0,0 102x20; a=0,0 16x20; b=86,0 16x20"},
		{"col in section", `<div class="tbl" id="t"><div style="display:table-row-group"><div class="col" style="width:70px;height:50px"></div>ROW1</div></div>`,
			"t=0,0 70x20; a=0,0 70x20"},
		{"grp in row", `<div class="tbl" id="t"><div class="row"><div class="cell" id="a"><b></b></div><div class="grp" style="width:70px;height:50px"></div><div class="cell" id="b"><b></b></div></div></div>`,
			"t=0,0 102x20; a=0,0 16x20; b=86,0 16x20"},
		{"two cols in row", `<div class="tbl" id="t"><div class="row"><div class="cell" id="a"><b></b></div><div class="col" style="width:70px"></div> <div class="col" style="width:70px"></div><div class="cell" id="b"><b></b></div></div></div>`,
			"t=0,0 172x20; a=0,0 16x20; b=156,0 16x20"},
		{"col between texts in row", `<div class="tbl" id="t"><div class="row"><i id="p"></i><div class="col" style="width:70px;height:50px"></div><i id="q"></i><div class="cell" id="b" style="vertical-align:top"><b></b></div></div></div>`,
			"t=0,0 86x40; p=0,0 9x7; q=0,20 9x7; b=70,0 16x40"},
		{"block in inline in row", `<div class="tbl" id="t"><div class="row"><span>x<div id="p" style="height:7px;width:30px"></div>y</span><div class="cell" id="b" style="vertical-align:top"><b></b></div></div></div>`,
			"t=0,0 46x47; p=0,20 30x7; b=30,0 16x47"},
		{"column pseudo-element of a row", `<style>.row::after{content:"zz";display:table-column}</style><div class="tbl" id="t">ROW2</div>`,
			"t=0,0 32x20; a=0,0 16x20; b=16,0 16x20"},
		{"inline parent", `<div id="p"><span><span class="col" style="width:70px"></span><span class="row"><span class="cell" id="a"><b></b></span></span></span></div>`,
			"a=0,0 70x20"},
		{"col float", `<div id="p"><div class="col" id="x" style="float:left;width:70px;height:20px">x</div></div>`,
			"p=0,0 400x0; x=0,0 70x20"},
		{"col abs", `<div id="p" style="position:relative"><div class="col" id="x" style="position:absolute;width:70px;height:20px">x</div></div>`,
			"p=0,0 400x0; x=0,0 70x20"},
		{"col abs in table", `<div class="tbl" id="t"><div class="col" id="x" style="position:absolute;width:70px;height:20px">x</div>ROW1</div>`,
			"t=0,0 16x20; x=0,0 70x20; a=0,0 16x20"},
		{"col flex item", `<div id="p" style="display:flex"><div class="col" id="x" style="width:70px;height:20px">x</div><div class="grp" id="y" style="width:30px">y</div></div>`,
			"p=0,0 400x20; x=0,0 70x20; y=70,0 30x20"},
		{"col grid item", `<div id="p" style="display:grid"><div class="col" id="x" style="height:20px">x</div></div>`,
			"p=0,0 400x20; x=0,0 400x20"},
	})
}

// An element that makes its own layout object is no column whatever its
// display: a replaced element and a fieldset are block-level boxes there
// (HTMLImageElement::CreateLayoutObject, core/html/html_image_element.cc:517,
// and its siblings, which do not reach LayoutObject::CreateObject). A form
// control with an appearance computes to inline-block instead
// (LayoutTheme::AdjustStyle, core/layout/layout_theme.cc:296-309, all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTableColumnDisplayOfReplacedElements(t *testing.T) {
	checkTableColumnCases(t, []tableColumnCase{
		{"img col in table", `<div class="tbl" id="t"><img id="x" src="PNG" style="display:table-column;width:30px;height:20px">ROW1</div>`,
			"t=0,0 30x40; x=0,0 30x20; a=0,20 30x20"},
		{"canvas col", `<div id="p"><canvas id="x" style="display:table-column;width:30px;height:20px"></canvas></div>`,
			"p=0,0 400x20; x=0,0 30x20"},
		{"svg col", `<div id="p"><svg id="x" style="display:table-column;width:30px;height:20px"></svg></div>`,
			"p=0,0 400x20; x=0,0 30x20"},
		{"fieldset col", `<div id="p"><fieldset id="x" style="display:table-column;width:30px;height:20px;margin:0;border:1px solid;padding:0"></fieldset></div>`,
			"p=0,0 400x22; x=0,0 32x22"},
		{"button col", `<div id="p"><button class="col" id="x"></button><button class="col" id="y"></button></div>`,
			"p=0,0 400x20; x=0,0 30x20; y=30,0 30x20"},
		{"button without appearance", `<div id="p"><button class="col" id="x" style="appearance:none"></button><button class="col" id="y" style="appearance:none"></button></div>`,
			"p=0,0 400x40; x=0,0 30x20; y=0,20 30x20"},
	})
}

// The children of a column, and those of a group that are not columns, make
// no layout object, so they do not count; the column itself does
// (Element::AttachLayoutTree, core/dom/element.cc:4699-4725 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCountersInsideTableColumns(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"child of a column", `<div class="col"><i></i></div>`, "0"},
		{"child of a group", `<div class="grp"><i></i></div>`, "0"},
		{"through display: contents", `<div class="grp"><div style="display: contents"><i></i></div></div>`, "0"},
		{"pseudo-element of a column", `<div class="col p"></div>`, "0"},
		{"pseudo-element of a group", `<div class="grp p"></div>`, "0"},
		{"the column itself", `<div class="col" style="counter-increment: c 5"></div>`, "5"},
		{"a column of a group", `<div class="grp"><div class="col" style="counter-increment: c 5"></div></div>`, "5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkPseudoTexts(t, `<style>i, .p::before { counter-increment: c; content: "x" } .read::after { content: counter(c) }</style>`+
				`<div class="tbl" style="counter-reset: c">`+tc.src+`<div class="row"><div class="cell read"></div></div></div>`, "::after", tc.want)
		})
	}
}

// An <ol reversed> starts at the number of its items that have a layout
// object, so not those in a column or column group
// (ListItemOrdinal::NextListItem, core/html/list_item_ordinal.cc:118-145 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestReversedListDoesNotCountItemsInTableColumns(t *testing.T) {
	cases := []struct{ name, list, src, want string }{
		{"column", "", `<div class="col"><li>a</li></div>`, "1."},
		{"column group", "", `<div class="grp"><li>a</li></div>`, "1."},
		{"through display: contents", "", `<div class="grp"><div style="display: contents"><li>a</li></div></div>`, "1."},
		{"display: contents list", "display: contents", `<div class="col"><li>a</li></div>`, "1."},
		{"button, which is never a column", "", `<button style="display: table-column"><li>a</li></button>`, "2. 1."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkPseudoTexts(t, `<ol reversed style="`+tc.list+`">`+tc.src+`<li>b</li></ol>`, "::marker", tc.want)
		})
	}
}

// The content of a column's pseudo-element makes no layout object, so its
// quotes do not nest the ones after it (PseudoElement::AttachLayoutTree,
// core/dom/pseudo_element.cc:652-684 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestQuotesInsideTableColumns(t *testing.T) {
	cases := []struct{ name, style, want string }{
		{"column pseudo-element", `.p::before { display: table-column }`, "A"},
		{"group pseudo-element", `.p::before { display: table-column-group }`, "A"},
		{"pseudo-element of a column", `.p { display: table-column }`, "A"},
		{"block pseudo-element", `.p::before { display: block }`, "C"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkPseudoTexts(t, `<style>.p::before, .read::after { content: open-quote }`+tc.style+`</style>`+
				`<div style='quotes: "A" "B" "C" "D"'><div class="tbl p"></div><div class="read"></div></div>`, "::after", tc.want)
		})
	}
}

// A reversed() counter starts from the increments that happen, so not from
// those of elements that make no layout object. Chrome does not ship
// reversed(); the values are those of CSS Lists 3, "Instantiating Counters".
func TestReversedCounterDoesNotCountInsideTableColumns(t *testing.T) {
	cases := []struct{ name, src string }{
		{"children of a column", `<div class="col"><u></u><u></u></div>`},
		{"children of a group", `<div class="grp"><u></u></div>`},
		{"through display: contents", `<div class="grp"><div style="display: contents"><u></u></div></div>`},
		{"pseudo-element of a column", `<div class="col p"></div>`},
		{"pseudo-element of a group", `<div class="grp p"></div>`},
		{"column pseudo-element of a group", `<style>.p::before { display: table-column }</style><div class="grp p"></div>`},
		{"floated column pseudo-element of a group, a block", `<style>.p::before { display: table-column; float: left }</style><div class="grp p"></div>`},
		{"the column itself", `<div class="col" style="counter-increment: c -1"></div>`},
		{"a button, which is never a column", `<button class="col"><u></u></button>`},
		{"a column of a group", `<div class="grp"><div class="col" style="counter-increment: c -1"></div></div>`},
		{"a column of a group through display: contents", `<div class="grp"><div style="display: contents"><div class="col" style="counter-increment: c -1"></div></div></div>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkPseudoTexts(t, `<style>u, .p::before, .read { counter-increment: c -1; content: "x" } .read::after { content: counter(c) }</style>`+
				`<div style="counter-reset: reversed(c)">`+tc.src+`<div class="read"></div><div class="read"></div></div>`, "::after", "2 1")
		})
	}
}
