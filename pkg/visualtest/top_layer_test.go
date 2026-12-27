package visualtest

import (
	"cmp"
	"image/color"
	"testing"
)

var (
	topLayerWhite  = color.RGBA{255, 255, 255, 255}
	topLayerRed    = color.RGBA{255, 0, 0, 255}
	topLayerGreen  = color.RGBA{0, 255, 0, 255}
	topLayerBlue   = color.RGBA{0, 0, 255, 255}
	topLayerYellow = color.RGBA{255, 255, 0, 255}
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

// topLayerFrame is a frame of 400x300 at the start of the page, whose document
// has style on <html> and body in <body>.
func topLayerFrame(style, body string) string {
	return `<iframe style="border:0;position:absolute;left:0;top:0;width:400px;height:300px" srcdoc="<!DOCTYPE html><style>html{` + style + `;scrollbar-width:none}body{margin:0}</style>` + body + `"></iframe>`
}

const (
	// topLayerMovedHTML is a style of a topLayerFrame's <html>.
	topLayerMovedHTML = `position:relative;left:30px;top:40px`
	// topLayerScrolledFrame scrolls a topLayerFrame.
	topLayerScrolledFrame = `<div style='width:50px;height:2000px;background:#00f'></div><script>scrollTo(0,500)</script>`
)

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
				// Above louis14's scrollbar, which Chrome was measured without.
				{700, 580, test.beside},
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

// TestTopLayer_PropertyTrees — what clips, transforms and groups a box in the
// top layer, and the fixed-position ones inside it, is the LayoutView and not
// its parent in the DOM or <html>. The view of a frame is a group for blending;
// the main document's blends with the canvas.
func TestTopLayer_PropertyTrees(t *testing.T) {
	const (
		framePopover = `<style>[popover]{width:100px;height:100px;border:0;padding:0;margin:0;background:#f00}#p::backdrop{background:#0f0}</style><div id=p popover=manual></div><script>p.showPopover()</script>`
		scrolledPage = `body { height: 3000px; margin: 0 } #p { margin: 0 } #q { position: absolute; margin: 0; inset: 600px auto auto 200px; background: #00f }`
		twoPopovers  = topLayerPopover + `<div id="q" popover="manual"></div>`
		scrollPage   = `p.showPopover(); q.showPopover(); scrollTo(0, 500);`
	)
	var (
		inFrame      = []topLayerPixel{{5, 5, topLayerRed}, {95, 95, topLayerRed}, {105, 95, topLayerGreen}, {40, 105, topLayerGreen}, {395, 295, topLayerGreen}, {405, 295, topLayerWhite}}
		inScrollPage = []topLayerPixel{{50, 50, topLayerRed}, {250, 95, topLayerWhite}, {250, 105, topLayerBlue}, {250, 195, topLayerBlue}, {250, 205, topLayerWhite}}
	)
	const nested = `<div id="p" popover="manual"><div style="position:fixed;left:0;top:0;width:50px;height:50px;background:#00f"></div><div style="position:absolute;left:0;top:0;width:50px;height:50px;background:#00f"></div></div>`
	runTopLayerCases(t, []topLayerCase{
		{"a fixed box in a popover, transform on html",
			`html { transform: translate(20px, 20px) } #p { width: 300px; height: 300px; margin: 0; inset: 100px auto auto 100px } #p::backdrop { background: #0f0 }`,
			nested, ``,
			[]topLayerPixel{{10, 10, topLayerBlue}, {55, 55, topLayerGreen}, {110, 110, topLayerBlue}, {155, 155, topLayerRed}, {395, 395, topLayerRed}, {405, 405, topLayerGreen}}},
		{"fixed boxes in an absolute popover, position: relative on html",
			`html { position: relative; left: 40px; top: 30px } #p { position: absolute; width: 300px; height: 300px; margin: 0; inset: 100px auto auto 100px } #p::backdrop { background: #0f0 } #p div { position: fixed; width: 50px; height: 50px; background: #00f }`,
			`<div id="p" popover="manual"><div style="left:0;top:0"></div><p style="margin:0;height:60px"></p><div></div></div>`, ``,
			[]topLayerPixel{{5, 5, topLayerBlue}, {45, 45, topLayerBlue}, {55, 45, topLayerGreen}, {105, 105, topLayerRed}, {105, 155, topLayerRed}, {105, 165, topLayerBlue}, {145, 205, topLayerBlue}, {155, 205, topLayerRed}, {105, 215, topLayerRed}}},
		{"perspective on the parent",
			`#p { width: 200px; height: 200px; margin: 0; inset: 100px auto auto 100px; transform: rotateY(60deg) }`,
			`<div style="perspective:100px;width:300px;height:300px"><div id="p" popover="manual"></div></div>`, ``,
			[]topLayerPixel{{105, 150, topLayerWhite}, {140, 110, topLayerWhite}, {160, 150, topLayerRed}, {240, 110, topLayerRed}, {260, 150, topLayerWhite}}},
		{"display: table",
			`#p { display: table; width: 300px; height: 300px; margin: 0; inset: 100px auto auto 100px } #p::backdrop { background: #0f0 }`,
			`<div style="position:fixed;inset:0;z-index:99;background:#00f"></div>` + topLayerPopover, ``,
			[]topLayerPixel{{10, 10, topLayerGreen}, {390, 390, topLayerRed}}},
		{"blending with the canvas", `#p { margin: 0; background: #00f; mix-blend-mode: difference }`, ``, ``,
			[]topLayerPixel{{50, 50, topLayerYellow}, {300, 300, topLayerWhite}}},
		{"blending in a frame", ``,
			topLayerFrame(``, framePopover+`<style>#p{background:#00f;mix-blend-mode:difference}#p::backdrop{background:none}</style>`),
			`;`,
			[]topLayerPixel{{50, 50, topLayerBlue}, {150, 150, topLayerWhite}}},
		{"in a transformed frame with a group on html", ``,
			`<iframe style="border:0;position:absolute;left:0;top:0;margin:100px;width:400px;height:300px;padding:10px;transform:translate(10px,0)" srcdoc="<!DOCTYPE html><style>html{overflow:hidden;opacity:.5;background:#ff0}[popover]{width:100px;height:100px;border:0;padding:0;margin:0;inset:auto 0 0 auto;background:#00f}#p::backdrop{background:#0f0}</style><div id=p popover=manual></div><script>p.showPopover()</script>"></iframe>`,
			`;`,
			[]topLayerPixel{{100, 100, topLayerWhite}, {125, 115, topLayerGreen}, {410, 300, topLayerGreen}, {425, 315, topLayerBlue}, {515, 405, topLayerBlue}, {525, 405, topLayerWhite}, {515, 415, topLayerWhite}}},
		{"in a frame with position: relative on html", ``,
			topLayerFrame(topLayerMovedHTML, framePopover), `;`, inFrame},
		{"in a scrolled frame with position: relative on html", ``,
			topLayerFrame(topLayerMovedHTML, framePopover+topLayerScrolledFrame), `;`, inFrame},
		{"in a scrolled frame with transform on html", ``,
			topLayerFrame(`transform:translate(30px,40px)`, framePopover+topLayerScrolledFrame), `;`, inFrame},
		// Checked against the boxes Chrome 159 reports: its screenshot of a
		// scrolled page is blank.
		{"a scrolled page", scrolledPage, twoPopovers, scrollPage, inScrollPage},
		{"a scrolled page with transform on html", `html { transform: translate(20px, 20px) } ` + scrolledPage, twoPopovers, scrollPage, inScrollPage},
	})
}

// TestFixedBox_InFrameWithMovedHTML — a fixed box the LayoutView contains does
// not move with <html>, nor scroll, in a frame as in the page: the view is the
// container of the fixed positioned boxes of a document
// (LayoutObject::ContainerForFixedPosition, core/layout/layout_object.cc:1760 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFixedBox_InFrameWithMovedHTML(t *testing.T) {
	const fixed = `<div style='position:fixed;left:0;top:0;width:100px;height:100px;background:#f00'></div>`
	atStart := []topLayerPixel{{5, 5, topLayerRed}, {95, 95, topLayerRed}, {105, 95, topLayerWhite}, {40, 105, topLayerBlue}, {25, 150, topLayerWhite}}
	runTopLayerCases(t, []topLayerCase{
		{"not scrolled", ``, topLayerFrame(topLayerMovedHTML, fixed+`<div style='width:50px;height:150px;background:#00f'></div>`), `;`, atStart},
		{"scrolled", ``, topLayerFrame(topLayerMovedHTML, fixed+topLayerScrolledFrame), `;`, atStart},
	})
}

// TestTopLayer_BodyPropagatesToViewport — a <body> in the top layer is still the
// one whose background and overflow are the viewport's (Document::
// FirstBodyElement, core/dom/document.cc:4061 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTopLayer_BodyPropagatesToViewport(t *testing.T) {
	const showBody = `document.body.popover = "manual"; document.body.showPopover();`
	runTopLayerCases(t, []topLayerCase{
		{"the background of the body", `body::backdrop { background: #0f0; bottom: 300px }`, `<div></div>`, showBody,
			[]topLayerPixel{{5, 5, topLayerGreen}, {400, 260, topLayerGreen}, {400, 305, topLayerRed}, {5, 305, topLayerRed}, {795, 595, topLayerRed}}},
		{"the overflow of the body", `body { overflow: hidden; margin: 0 }`, `<div style="width:300px;height:300px;background:#00f"></div>`, showBody,
			[]topLayerPixel{{5, 5, topLayerBlue}, {295, 295, topLayerBlue}, {305, 295, topLayerRed}, {295, 305, topLayerRed}}},
	})
}

// TestTopLayer_DocumentElement — a document element in the top layer has a
// ::backdrop as any other element there (Element::CanGeneratePseudoElement,
// core/dom/element.cc:11900-11917 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// which paints above it.
func TestTopLayer_DocumentElement(t *testing.T) {
	const (
		style   = `html::backdrop { background: #0f0; left: 100px } #p { margin: 0; left: 200px; top: 50px; background: #00f }`
		root    = `var html = document.documentElement; html.setAttribute('popover', 'manual'); `
		inFrame = `<style>` + style + `</style><div id='p' popover='manual' style='border:0;width:100px;height:100px'></div>` +
			`<script>` + root + `html.showPopover(); p.showPopover()</script>`
	)
	noBackdrop := []topLayerPixel{{50, 250, topLayerWhite}, {150, 250, topLayerWhite}}
	backdrop := []topLayerPixel{{50, 250, topLayerRed}, {150, 250, topLayerGreen}, {380, 280, topLayerGreen}}
	runTopLayerCases(t, []topLayerCase{
		{"below the popover shown after it", style, ``, root + `html.showPopover(); p.showPopover();`,
			append(backdrop, topLayerPixel{225, 75, topLayerBlue})},
		{"above the popover shown before it", style, ``, root + `p.showPopover(); html.showPopover();`,
			append(backdrop, topLayerPixel{225, 75, topLayerGreen})},
		{"hidden again", style, ``, root + `html.showPopover(); html.offsetWidth; html.hidePopover();`, noBackdrop},
		{"display: none", style + ` html { display: none }`, ``, root + `html.showPopover();`, noBackdrop},
		{"in a frame", ``, topLayerFrame(`background:#f00`, inFrame), `;`,
			append(backdrop, topLayerPixel{225, 75, topLayerBlue}, topLayerPixel{410, 250, topLayerWhite})},
	})
}

// TestRootElementGroup_CanvasBackground — the canvas background is inside the
// document element's effect and covers the view, however short the element is
// (ViewPainter::PaintBoxDecorationBackground, core/paint/view_painter.cc:170-188
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a blended descendant, which
// makes the element an isolated group, does not cut it off.
func TestRootElementGroup_CanvasBackground(t *testing.T) {
	const (
		canvas  = `background:#ff0`
		style   = `html { ` + canvas + ` } body { margin: 0 } `
		blended = `<div style='height:100px;background:#fff;mix-blend-mode:difference'></div>`
		// covering lets the canvas show inside its border.
		covering  = `<div id='p' popover='manual' style='inset:0;box-sizing:border-box;width:auto;height:auto;margin:0;padding:0;border:10px solid #f00;background:none'></div>`
		showInDoc = `<script>p.showPopover()</script>`
	)
	page := []topLayerPixel{{50, 50, topLayerBlue}, {50, 150, topLayerYellow}, {700, 550, topLayerYellow}}
	frame := []topLayerPixel{{50, 50, topLayerBlue}, {50, 150, topLayerYellow}, {350, 250, topLayerYellow}, {450, 150, topLayerWhite}}
	runTopLayerCases(t, []topLayerCase{
		{"no popover", style, blended, `;`, page},
		{"below a popover that covers the viewport", style, blended + covering, ``,
			append(page, topLayerPixel{5, 300, topLayerRed})},
		{"no popover, in a frame", ``, topLayerFrame(canvas, blended), `;`, frame},
		{"below a popover that covers the viewport, in a frame", ``, topLayerFrame(canvas, blended+covering+showInDoc), `;`,
			append(frame, topLayerPixel{5, 150, topLayerRed})},
		{"transform on html", style + `html { transform: translate(30px, 40px) }`, blended, `;`,
			[]topLayerPixel{{50, 20, topLayerYellow}, {15, 90, topLayerYellow}, {50, 130, topLayerBlue}, {50, 160, topLayerYellow}, {700, 550, topLayerYellow}}},
		{"scrollbar gutters", style + `html { scrollbar-gutter: stable both-edges }`, blended, `;`,
			append(page, topLayerPixel{5, 300, topLayerYellow}, topLayerPixel{795, 300, topLayerYellow})},
		{"in a scrolled frame", ``, topLayerFrame(canvas+`;margin-bottom:2000px`, blended+`<script>scrollTo(0,60)</script>`), `;`,
			[]topLayerPixel{{50, 20, topLayerBlue}, {50, 60, topLayerYellow}, {350, 250, topLayerYellow}, {450, 150, topLayerWhite}}},
	})
}

// TestTopLayer_Focus — what is painted for the focus asks the view of the
// element in the top layer (LayoutObject::View, core/layout/
// layout_object.h:1693 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTopLayer_Focus(t *testing.T) {
	runTopLayerCases(t, []topLayerCase{
		{"an input in a popover", `input { appearance: none; border: 0; outline: 0; background: #00f; display: block; width: 50px; height: 50px; caret-color: transparent }`,
			`<div id="p" popover="manual"><input id="q"></div>`, `p.showPopover(); q.focus();`,
			[]topLayerPixel{{360, 260, topLayerBlue}, {440, 340, topLayerRed}, {5, 5, topLayerWhite}}},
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
