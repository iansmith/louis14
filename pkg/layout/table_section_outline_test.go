package layout

import "testing"

// A row group with an outline gets a section fragment, the box its outline
// is painted around (BoxFragmentPainter::PaintObject paints a fragment's own
// outline, paint/box_fragment_painter.cc:949-953 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The section lies inside the
// table's border spacing, and a visibility:collapse row adds none to it
// (css-tables/visibility-collapse-border-spacing-001).
func TestTableSectionWithOutlineHasFragment(t *testing.T) {
	root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0">`+
		`<table style="width:100px;border-spacing:10px"><tbody id="tb" style="outline:solid green 10px">`+
		`<tr style="visibility:collapse"><td style="padding:0"></td></tr>`+
		`<tr><td style="padding:0"><div style="height:80px"></div></td></tr></tbody></table>`)
	tb := findBoxByID(root, "tb")
	if tb == nil {
		t.Fatal("the row group has no box")
	}
	if tb.X != 10 || tb.Y != 10 || tb.Width != 80 || tb.Height != 80 {
		t.Errorf("row group = (%v,%v) %vx%v, want (10,10) 80x80", tb.X, tb.Y, tb.Width, tb.Height)
	}
}
