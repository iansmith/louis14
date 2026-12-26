package visualtest

import (
	"cmp"
	"image/color"
	"testing"
)

var (
	topLayerWhite = color.RGBA{255, 255, 255, 255}
	topLayerRed   = color.RGBA{255, 0, 0, 255}
	topLayerGreen = color.RGBA{0, 255, 0, 255}
	topLayerBlue  = color.RGBA{0, 0, 255, 255}
)

// topLayerPixel is the colour Chrome 159 (feb46ee808abee961e9321277b70b55697d3f8ad)
// paints at a point of an 800x600 page.
type topLayerPixel struct {
	x, y int
	want color.RGBA
}

// topLayerCase is a page with a popover #p, or with body instead, on which
// script runs: p.showPopover() if it is empty.
type topLayerCase struct {
	name, style, body, script string
	pixels                    []topLayerPixel
}

const topLayerPopover = `<div id="p" popover="manual"></div>`

func runTopLayerCases(t *testing.T, cases []topLayerCase) {
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			img := renderWithBase(t, "", 800, 600, `<!DOCTYPE html><style>
[popover] { width: 100px; height: 100px; border: 0; padding: 0; background: #f00 }
`+test.style+`</style><body>`+cmp.Or(test.body, topLayerPopover)+`<script>
var p = document.getElementById("p"), q = document.getElementById("q");
`+cmp.Or(test.script, "p.showPopover();")+`</script>`)
			for _, pixel := range test.pixels {
				assertPixel(t, img, pixel.x, pixel.y, pixel.want, test.name)
			}
		})
	}
}

// TestTopLayer_ChildrenOfLayoutView — a box in the top layer is a child of the
// LayoutView (LayoutTreeBuilderForElement::ParentLayoutObject,
// core/dom/layout_tree_builder.cc:85-88 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// so no style of <html> contains, clips, moves or groups it, whichever layout
// algorithm lays <html> out. Its static position is the view's start corner
// (OutOfFlowLayoutPart::Run, core/layout/out_of_flow_layout_part.cc:661 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTopLayer_ChildrenOfLayoutView(t *testing.T) {
	red, green, white := topLayerRed, topLayerGreen, topLayerWhite
	var cases []topLayerCase
	for _, test := range []struct {
		name, style string
		// atStart is the colour at (5,5), where q is unless the static
		// position is at the right; box and beside are those inside p and
		// next to it.
		atStart, box, beside color.RGBA
	}{
		{"no style", ``, red, red, green},
		{"margin and border", `html { margin: 30px; border: 20px solid #00f; padding: 7px }`, red, red, green},
		{"position: relative", `html { position: relative; top: 30px; left: 30px }`, red, red, green},
		{"position: absolute", `html { position: absolute; top: 30px; left: 30px; width: 200px }`, red, red, green},
		{"transform", `html { transform: translate(20px, 20px) }`, red, red, green},
		{"overflow of html", `html { overflow: hidden; height: 50px } body { overflow: hidden }`, red, red, green},
		{"contain", `html { contain: strict; width: 50px; height: 50px }`, red, red, green},
		{"clip-path", `html { clip-path: inset(0 0 590px 0) }`, red, red, green},
		{"opacity", `html { opacity: .5 }`, red, red, green},
		{"filter", `html { filter: invert(1) }`, red, red, green},
		{"flex", `html { display: flex; justify-content: center; align-items: center }`, red, red, green},
		{"grid", `html { display: grid; place-items: center }`, red, red, green},
		{"table", `html { display: table; margin: 40px }`, red, red, green},
		{"multicol", `html { columns: 3; margin: 40px }`, red, red, green},
		{"rtl", `html { direction: rtl; margin: 20px }`, green, red, green},
		{"vertical-rl", `html { writing-mode: vertical-rl; margin: 20px }`, green, red, green},
		{"display: none", `html { display: none }`, white, white, white},
		{"display: none on body", `body { display: none }`, white, white, white},
	} {
		cases = append(cases, topLayerCase{test.name, `[popover] { width: 50%; margin: 0 }
#p { inset: 200px auto auto 100px } #p::backdrop { background: #0f0 }
#q { position: absolute; inset: auto; width: 25% }
` + test.style, topLayerPopover + `<div id="q" popover="manual"></div>`,
			`p.showPopover(); q.showPopover();`,
			[]topLayerPixel{
				{5, 5, test.atStart}, {205, 5, test.beside},
				{105, 205, test.box}, {495, 295, test.box}, {505, 205, test.beside},
				{700, 590, test.beside},
			}})
	}
	runTopLayerCases(t, cases)
}

// TestTopLayer_PaintOrder — the top layer paints above every z-index of the
// document, in the order the elements were added, each on its ::backdrop
// (PaintLayerStackingNode::RebuildZOrderLists,
// core/paint/paint_layer_stacking_node.cc:311-323 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and escapes the clips and effects
// of its ancestors.
func TestTopLayer_PaintOrder(t *testing.T) {
	const covered = `<div style="position:fixed;inset:0;z-index:2147483647;background:#00f"></div>`
	runTopLayerCases(t, []topLayerCase{
		{"above the highest z-index", `#p { z-index: -1 }`,
			covered + topLayerPopover, ``,
			[]topLayerPixel{{400, 300, topLayerRed}, {50, 50, topLayerBlue}}},
		{"a backdrop above the highest z-index", `#p::backdrop { background: #0f0; z-index: -1 }`,
			covered + topLayerPopover, ``,
			[]topLayerPixel{{400, 300, topLayerRed}, {50, 50, topLayerGreen}}},
		{"out of an ancestor's clip and effects", ``,
			`<div style="opacity:.2;overflow:hidden;contain:paint;width:10px;height:10px;transform:translate(50px,0)"><div id="p" popover="manual"></div></div>`,
			``,
			[]topLayerPixel{{400, 300, topLayerRed}, {55, 5, topLayerWhite}}},
		{"the one shown last", `#q { background: #00f }`,
			`<div id="q" popover="manual"></div><div id="p" popover="manual"></div>`,
			`p.showPopover(); q.showPopover();`,
			[]topLayerPixel{{400, 300, topLayerBlue}}},
		{"one shown again", `#q { background: #00f; z-index: 5 }`,
			`<div id="p" popover="manual"></div><div id="q" popover="manual"></div>`,
			`p.showPopover(); q.showPopover(); p.hidePopover(); p.showPopover();`,
			[]topLayerPixel{{400, 300, topLayerRed}}},
		{"a backdrop above the popovers before it", `#q::backdrop { background: #0f0 } #q { background: #00f; margin: 0 }`,
			`<div id="q" popover="manual"></div><div id="p" popover="manual"></div>`,
			`p.showPopover(); q.showPopover();`,
			[]topLayerPixel{{50, 50, topLayerBlue}, {400, 300, topLayerGreen}}},
		{"a popover in a popover", `#q { background: #00f; width: 20px; height: 20px } #p { overflow: hidden; opacity: .5 }`,
			`<div id="p" popover="manual"><div id="q" popover="manual" style="margin:0"></div></div>`,
			`p.showPopover(); q.showPopover();`,
			[]topLayerPixel{{10, 10, topLayerBlue}}},
	})
}

// TestBackdrop — the box of ::backdrop: a block for every display but none
// (LayoutObject::CreateBlockFlowOrListItem, core/layout/layout_object.cc:446-459 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with no `content`, of a replaced
// element too, inheriting from its element.
func TestBackdrop(t *testing.T) {
	runTopLayerCases(t, []topLayerCase{
		{"content and border", `#p::backdrop { background: #0f0; border: 10px solid #00f; content: "X" }`,
			``, ``,
			[]topLayerPixel{{5, 5, topLayerBlue}, {25, 25, topLayerGreen}, {400, 300, topLayerRed}, {785, 585, topLayerGreen}}},
		{"transform", `#p::backdrop { background: #0f0; transform: translate(20px, 20px) }`,
			``, ``,
			[]topLayerPixel{{5, 5, topLayerWhite}, {25, 25, topLayerGreen}, {400, 300, topLayerRed}}},
		{"display: none", `#p::backdrop { background: #0f0; display: none }`,
			``, ``,
			[]topLayerPixel{{50, 50, topLayerWhite}, {400, 300, topLayerRed}}},
		{"display: list-item", `#p::backdrop { background: #0f0; display: list-item; list-style: inside disc }`,
			``, ``,
			[]topLayerPixel{{5, 5, topLayerGreen}, {400, 300, topLayerRed}}},
		{"display: contents", `#p::backdrop { background: #0f0; display: contents }`,
			``, ``,
			[]topLayerPixel{{5, 5, topLayerGreen}, {400, 300, topLayerRed}}},
		{"inherits visibility", `#p { color: #00f; visibility: hidden } #p::backdrop { background: currentcolor }`,
			``, ``,
			[]topLayerPixel{{50, 50, topLayerWhite}, {400, 300, topLayerWhite}}},
		{"inherits color", `#p { color: #00f; visibility: hidden } #p::backdrop { background: currentcolor; visibility: visible }`,
			``, ``,
			[]topLayerPixel{{50, 50, topLayerBlue}, {400, 300, topLayerBlue}}},
		{"hidden again", `#p::backdrop { background: #0f0 }`,
			``, `p.showPopover(); p.hidePopover();`,
			[]topLayerPixel{{50, 50, topLayerWhite}, {400, 300, topLayerWhite}}},
		{"of a replaced element, styled after it was shown",
			`object { visibility: hidden } object.green::backdrop { background: #0f0; visibility: visible }`,
			`<object id="p" popover="auto"></object>`, `p.showPopover(); p.className = "green";`,
			[]topLayerPixel{{5, 5, topLayerGreen}, {400, 300, topLayerGreen}, {790, 590, topLayerGreen}}},
	})
}
