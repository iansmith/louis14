package layout

import "testing"

// A table cell's min-height and max-height do not size its row. The cell
// is measured at its intrinsic block size, as ComputeBlockSizeForFragment
// ignores a table cell's block-size properties (length_utils.cc:918-919),
// and ComputeMinimumRowBlockSize reads only the cell's fixed height ("Ignore
// min/max-height for determining the |cell_css_block_size|", table/
// table_layout_utils.cc:265-292), both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. The cell is then laid out at
// its row's block size.
func TestTableCellMinMaxBlockSizeIgnoredByRow(t *testing.T) {
	cases := []struct {
		name, cellStyle string
		want            float64
	}{
		{"min-height", "min-height:100px", 5},
		{"max-height below height", "height:50px;max-height:20px", 50},
		{"height (control)", "height:50px", 50},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><table style="border-spacing:0"><tr id="r">`+
				`<td id="c" style="padding:0;`+c.cellStyle+`"><div style="width:10px;height:5px"></div></td></tr></table>`)
			row, cell := findBoxByID(root, "r"), findBoxByID(root, "c")
			if row == nil || cell == nil {
				t.Fatal("missing #r/#c")
			}
			if row.Height != c.want || cell.Height != c.want {
				t.Errorf("row/cell heights = %v/%v, want %v", row.Height, cell.Height, c.want)
			}
		})
	}
}

// A cell's fixed block size truncates to a LayoutUnit before it sizes the
// row, as every other resolved length does, so rows of a fractional height
// stack without drift (css-color/t422-rgba-values-meaning-b: 1.2em cells).
// 1.2em at 16px is 19.2px, 1228.8/64, which LayoutUnit(float) cuts to
// 1228/64 = 19.1875 (LayoutUnit size(cell_specified_block_length.Pixels()),
// table/table_layout_utils.cc:275 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so three rows are 57.5625.
func TestTableCellFractionalFixedBlockSize(t *testing.T) {
	row := `<tr><td style="padding:0;height:1.2em">&nbsp;</td></tr>`
	root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0;font-size:16px"><table style="border-spacing:0">`+
		row+row+row+`<tr id="r"><td style="padding:0;height:1.2em">&nbsp;</td></tr></table>`)
	last := findBoxByID(root, "r")
	if last == nil {
		t.Fatal("missing #r")
	}
	if want := 3 * 1228.0 / 64; last.Y != want {
		t.Errorf("fourth row y = %v, want %v", last.Y, want)
	}
}

// An orthogonal cell's block size is the column width, a fixed block size
// that its table-cell space does not mark as an override: it is laid out at
// that size, not its intrinsic one (ComputeBlockSizeForFragment checks
// IsFixedBlockSize before IsTableCell, length_utils.cc:909-919 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Its height sizes the row
// (css-writing-modes/ch-units-vrl-003).
func TestTableOrthogonalCellBlockSize(t *testing.T) {
	root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><table style="border-spacing:0"><col style="width:110px">`+
		`<tr id="r"><td id="c" style="padding:0;height:110px;writing-mode:vertical-rl">x</td></tr></table>`)
	row, cell := findBoxByID(root, "r"), findBoxByID(root, "c")
	if row == nil || cell == nil {
		t.Fatal("missing #r/#c")
	}
	if row.Height != 110 || cell.Width != 110 || cell.Height != 110 {
		t.Errorf("row height, cell width x height = %v, %v x %v; want 110, 110 x 110", row.Height, cell.Width, cell.Height)
	}
}

// A row height that calc() takes below zero is a fixed height of zero, so
// the row is constrained and the table's spare height goes to the other row
// (ComputeMinimumRowBlockSize's IsFixed() branch, table/
// table_layout_utils.cc:311-315 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). -1px is also Indefinite's value.
func TestTableRowNegativeCalcHeightConstrainsRow(t *testing.T) {
	cases := []struct {
		rowHeight, contentHeight string
		want                     float64 // the first row's height
	}{
		{"0px", "10px", 10},
		{"calc(-1px)", "10px", 10},
		{"calc(-1.01px)", "10px", 10},
		{"calc(-1px)", "10.14px", 648.0 / 64},
	}
	for _, c := range cases {
		t.Run(c.rowHeight+" "+c.contentHeight, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><table style="border-spacing:0;height:100px">`+
				`<tr id="a" style="height:`+c.rowHeight+`"><td style="padding:0"><div style="height:`+c.contentHeight+`"></div></td></tr>`+
				`<tr id="b"><td style="padding:0"><div style="height:10px"></div></td></tr></table>`)
			a, b := findBoxByID(root, "a"), findBoxByID(root, "b")
			if a == nil || b == nil {
				t.Fatal("missing #a/#b")
			}
			if a.Height != c.want || b.Height != 100-c.want {
				t.Errorf("row heights = %v, %v; want %v, %v", a.Height, b.Height, c.want, 100-c.want)
			}
		})
	}
}
