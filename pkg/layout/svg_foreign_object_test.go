package layout

import "testing"

// The box of a <foreignObject> is the one its x, y, width and height give in
// the user space of the <svg>, at the <svg>'s content box; its transform and
// those of the SVG content around it are not in it. Its content is laid out in
// it as in a block of that size, whatever its margin and its min and max sizes
// (LayoutSVGForeignObject::UpdateSVGLayout, core/layout/svg/
// layout_svg_foreign_object.cc:135-212 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSVGForeignObject_Boxes(t *testing.T) {
	for _, tt := range []struct {
		name, html      string
		wantFO, wantBox string
	}{
		{"viewBox",
			`<svg viewBox="0 0 100 100" width=200 height=200 style="margin:7px;border:3px solid;padding:4px"><foreignObject id=fo x=10.5 y=20.25 width="50%" height=40><div id=box style="margin-left:5px;width:50%;height:50%"></div></foreignObject></svg>`,
			"24.5,34.25 50x40", "29.5,34.25 25x20"},
		{"negative and missing sizes",
			`<svg width=200 height=200><foreignObject id=fo x=10 y=20 width=-5><div id=box style="width:30px;height:30px"></div></foreignObject></svg>`,
			"10,20 0x0", "10,20 30x30"},
		{"margin, min and max sizes",
			`<svg width=200 height=200><foreignObject id=fo x=10 y=20 width=50 height=50 style="margin:9px;padding:5px;min-width:80px;max-height:20px"><div id=box style="height:100%"></div></foreignObject></svg>`,
			"10,20 50x50", "15,25 40x40"},
		{"flex is laid out as a block",
			`<svg width=200 height=200><foreignObject id=fo width=50 height=50 style="display:flex;justify-content:flex-end"><div id=box style="width:20px;height:10px"></div></foreignObject></svg>`,
			"0,0 50x50", "0,0 20x10"},
		{"no box in a hidden container",
			`<svg width=200 height=200><defs><foreignObject id=fo width=50 height=50><div id=box>x</div></foreignObject></defs></svg>`,
			"none", "none"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}</style>`+tt.html)
			if got := boxRect(findBoxByID(root, "fo")); got != tt.wantFO {
				t.Errorf("box of the foreignObject is %s, want %s", got, tt.wantFO)
			}
			if got := boxRect(findBoxByID(root, "box")); got != tt.wantBox {
				t.Errorf("box in the foreignObject is %s, want %s", got, tt.wantBox)
			}
		})
	}
}
