package render_test

import (
	"image"
	"testing"

	"louis14/pkg/render"
)

// A row group paints its background into each of its cells, positioned on
// the row group's own box (TableSectionPainter::PaintBoxDecorationBackground
// → TableRowPainter::PaintTablePartBackgroundIntoCells →
// TableCellPainter::PaintBackgroundForTablePart,
// paint/table_painters.cc:731-766, 812-830, 883-911 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

const sectionCell = `<td style="padding:0;width:20px;height:20px"></td>`

// The cells are red; the border-spacing between and around them is not.
func TestTableSectionBackgroundPaintsIntoCells(t *testing.T) {
	src := `<!DOCTYPE html><html><body style="margin:0">` +
		`<table style="border-spacing:10px"><tbody style="background:red">` +
		`<tr>` + sectionCell + sectionCell + `</tr><tr>` + sectionCell + sectionCell + `</tr>` +
		`</tbody></table></body></html>`
	img := render.RenderPage(t, src, 100, 100)
	for _, p := range []image.Point{{20, 20}, {50, 20}, {20, 50}, {50, 50}} {
		if !isRed(img.RGBAAt(p.X, p.Y)) {
			t.Errorf("no red at %v, inside a cell", p)
		}
	}
	for _, p := range []image.Point{{5, 20}, {35, 20}, {65, 20}, {20, 5}, {20, 35}, {20, 65}, {35, 35}} {
		if isRed(img.RGBAAt(p.X, p.Y)) {
			t.Errorf("red at %v, in the border-spacing", p)
		}
	}
}

// A row-spanning cell belongs to the row group of the row it starts in.
func TestTableSectionBackgroundPaintsIntoRowSpanningCell(t *testing.T) {
	src := `<!DOCTYPE html><html><body style="margin:0">` +
		`<table style="border-spacing:0"><tbody style="background:red">` +
		`<tr><td rowspan="2" style="padding:0;width:20px"></td>` + sectionCell + `</tr><tr>` + sectionCell + `</tr>` +
		`</tbody></table></body></html>`
	img := render.RenderPage(t, src, 100, 100)
	for _, p := range []image.Point{{10, 10}, {10, 30}, {30, 10}, {30, 30}} {
		if !isRed(img.RGBAAt(p.X, p.Y)) {
			t.Errorf("no red at %v", p)
		}
	}
}

// The background is positioned on the row group, not on each cell: a
// gradient that is red in its left half leaves the first cell red and the
// second not.
func TestTableSectionBackgroundIsPositionedOnTheSection(t *testing.T) {
	src := `<!DOCTYPE html><html><body style="margin:0">` +
		`<table style="border-spacing:0"><tbody style="background:linear-gradient(to right, red 50%, white 50%)">` +
		`<tr>` + sectionCell + sectionCell + `</tr></tbody></table></body></html>`
	img := render.RenderPage(t, src, 100, 100)
	for _, x := range []int{2, 10, 18} {
		if !isRed(img.RGBAAt(x, 10)) {
			t.Errorf("no red at (%d,10), in the first cell", x)
		}
	}
	for _, x := range []int{22, 30, 38} {
		if isRed(img.RGBAAt(x, 10)) {
			t.Errorf("red at (%d,10), in the second cell", x)
		}
	}
}

// A row group whose row and cell are anonymous still paints: here the text's
// anonymous cell, inside an anonymous table (css-lists/
// inline-list-with-table-child.html).
func TestTableSectionBackgroundPaintsIntoAnonymousCell(t *testing.T) {
	src := `<!DOCTYPE html><html><body style="margin:0">` +
		`<div style="display:table-row-group;background:red">` +
		`<span style="display:inline-block;width:20px;height:20px"></span></div></body></html>`
	img := render.RenderPage(t, src, 100, 100)
	if !isRed(img.RGBAAt(10, 10)) {
		t.Error("no red at (10,10), inside the row group's anonymous cell")
	}
}

// A hidden cell shows none of its row group's background
// (table_painters.cc:888-890, same SHA).
func TestTableSectionBackgroundSkipsHiddenCell(t *testing.T) {
	src := `<!DOCTYPE html><html><body style="margin:0">` +
		`<table style="border-spacing:0"><tbody style="background:red">` +
		`<tr><td style="padding:0;width:20px;height:20px;visibility:hidden"></td>` + sectionCell + `</tr>` +
		`</tbody></table></body></html>`
	img := render.RenderPage(t, src, 100, 100)
	if isRed(img.RGBAAt(10, 10)) {
		t.Error("red at (10,10), inside the hidden cell")
	}
	if !isRed(img.RGBAAt(30, 10)) {
		t.Error("no red at (30,10), inside the visible cell")
	}
}

// The cell's border box is the paint rect, so a cell moved out of its row
// group's box by a relative offset still gets the background
// (cell_paint_rect, table_painters.cc:902 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTableSectionBackgroundFollowsRelativeCell(t *testing.T) {
	src := `<!DOCTYPE html><html><body style="margin:0">` +
		`<table style="border-spacing:0"><tbody style="background:red">` +
		`<tr><td style="padding:0;width:20px;height:20px;position:relative;left:50px"></td></tr>` +
		`</tbody></table></body></html>`
	img := render.RenderPage(t, src, 100, 100)
	if !isRed(img.RGBAAt(60, 10)) {
		t.Error("no red at (60,10), inside the shifted cell")
	}
	if isRed(img.RGBAAt(10, 10)) {
		t.Error("red at (10,10), where the cell would be without its offset")
	}
}

// The row group's box starts after the table's inline-start border-spacing
// (section_inline_offset, layout/table/table_layout_algorithm.cc:1063-1064;
// section_available_inline_size, :997-1000, same SHA), so a gradient that is
// red in its first 10px is red in the first 10px of the first cell.
func TestTableSectionBackgroundStartsAfterBorderSpacing(t *testing.T) {
	src := `<!DOCTYPE html><html><body style="margin:0">` +
		`<table style="border-spacing:10px"><tbody style="background:linear-gradient(to right, red 10px, white 10px)">` +
		`<tr>` + sectionCell + sectionCell + `</tr></tbody></table></body></html>`
	img := render.RenderPage(t, src, 100, 100)
	for _, x := range []int{12, 18} {
		if !isRed(img.RGBAAt(x, 20)) {
			t.Errorf("no red at (%d,20), in the first 10px of the first cell", x)
		}
	}
	for _, x := range []int{22, 28, 45, 55} {
		if isRed(img.RGBAAt(x, 20)) {
			t.Errorf("red at (%d,20), past the gradient's first 10px", x)
		}
	}
}

// The fill runs through the cell's own painter, so background-clip clips to
// the cell's boxes, not the row group's (BoxFragmentPainter(fragment_).
// PaintFillLayers, table_painters.cc:907-909, same SHA).
func TestTableSectionBackgroundClipsToTheCellContentBox(t *testing.T) {
	src := `<!DOCTYPE html><html><body style="margin:0">` +
		`<table style="border-spacing:0"><tbody style="background:red;background-clip:content-box">` +
		`<tr><td style="padding:10px;width:20px;height:20px"></td></tr></tbody></table></body></html>`
	img := render.RenderPage(t, src, 100, 100)
	if !isRed(img.RGBAAt(20, 20)) {
		t.Error("no red at (20,20), inside the cell's content box")
	}
	for _, p := range []image.Point{{4, 20}, {36, 20}, {20, 4}, {20, 36}} {
		if isRed(img.RGBAAt(p.X, p.Y)) {
			t.Errorf("red at %v, in the cell's padding", p)
		}
	}
}
