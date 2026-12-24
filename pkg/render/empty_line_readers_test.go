package render

import (
	"image/color"
	"testing"
)

// An editable block whose only line is empty still shows its caret: neither
// the empty line, with the zero-size box fragment an inline may have on it,
// nor an out-of-flow box is content. Chrome 159 paints a caret one pixel wide
// at the block's inline start in each case, so the probe is in that column.
func TestCaretInBlockWithOnlyEmptyLines(t *testing.T) {
	lime := color.RGBA{0, 255, 0, 255}
	const page = `<!doctype html><style>body{margin:0;background:white}
		#t{font:100px/1 Ahem;width:100px;outline:none;caret-shape:block;caret-color:lime;caret-animation:manual}</style>`
	for _, tc := range []struct{ name, body string }{
		{"guard: empty block", `<div id=t contenteditable></div>`},
		{"guard: inline without a box fragment", `<div id=t contenteditable><span></span></div>`},
		{"relatively positioned inline", `<div id=t contenteditable><span style="position:relative"></span></div>`},
		{"outlined inline", `<div id=t contenteditable><span style="outline:2px solid red;outline-offset:5px"></span></div>`},
		{"out-of-flow child of an inline", `<div id=t contenteditable><span style="position:relative"><i style="position:absolute"></i></span></div>`},
		{"out-of-flow child of the block", `<div id=t contenteditable style="position:relative"><div style="position:absolute"></div></div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWithCaret(t, page+tc.body, true, nil)
			if got := img.RGBAAt(0, 50); got != lime {
				t.Errorf("pixel (0,50) = %v, want the caret %v", got, lime)
			}
		})
	}
}

// perspective applies to boxes only, not to a non-atomic inline
// (PaintPropertyTreeBuilder's NeedsPerspective needs object.IsBox(),
// core/paint/paint_property_tree_builder.cc:3471-3473 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :3149-3151 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whether the inline has a box
// fragment or not. Rotated without perspective the 100px box is 71px wide,
// from 14.6 to 85.4, and keeps its 60px height. Every color is what Chrome
// 159 paints.
func TestPerspectiveOfInlineIsNotApplied(t *testing.T) {
	black, green := color.RGBA{0, 0, 0, 255}, color.RGBA{0, 128, 0, 255}
	const div = `<div style="transform:rotateY(45deg);width:100px;height:60px;background:green"></div>`
	// probes checks the box at top, the top of the block the inline holds.
	probes := func(top int) []ringProbe {
		return []ringProbe{
			{18, top + 30, green, "the left end of the box"},
			{82, top + 30, green, "the right end of the box"},
			{30, top + 75, black, "below the box"},
		}
	}
	const text = `<span style="font:20px/20px Ahem;color:black;perspective:100px;`
	runRingCases(t, []ringCase{
		{"guard: inline without a box fragment", `<span style="perspective:100px">` + div + `</span>`, probes(0)},
		{"inline with a box fragment before the block", `<span style="position:relative;perspective:100px">` + div + `</span>`, probes(0)},
		{"inline with a box fragment and text before the block", text + `border-left:1px solid black">X` + div + `</span>`, probes(20)},
		{"inline without a box fragment, text before the block", text + `">X` + div + `</span>`, probes(20)},
	}, 160, 100)
}

// A cell whose only line is empty has a child, the line box, so empty-cells:
// hide does not hide it (FinalizeTableCellLayout hides a cell without
// children, core/layout/table/table_layout_utils.cc:1582-1592 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1579-1589 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 159 paints both cells
// with an inline.
func TestEmptyCellsHideKeepsCellWithEmptyLine(t *testing.T) {
	black, green := color.RGBA{0, 0, 0, 255}, color.RGBA{0, 128, 0, 255}
	const style = `<style>table{border-spacing:0}td{empty-cells:hide;background:green;width:50px;height:50px;padding:0}</style>`
	cell := func(want color.RGBA, why string) []ringProbe { return []ringProbe{{25, 25, want, why}} }
	runRingCases(t, []ringCase{
		{"guard: cell without children", style + `<table><tr><td></td></tr></table>`, cell(black, "the hidden cell")},
		{"guard: inline with a box fragment", style + `<table><tr><td><span style="position:relative"></span></td></tr></table>`, cell(green, "the cell")},
		{"inline without a box fragment", style + `<style>td::before{content:""}</style><table><tr><td></td></tr></table>`, cell(green, "the cell")},
	}, 160, 100)
}
