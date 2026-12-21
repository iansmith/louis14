package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// Paint reads the parent of a node from the flat tree, as the layout tree
// does: the slot a shadow host's child is assigned to, and the host for a
// shadow root's child (LayoutTreeBuilderTraversal::Parent, core/dom/
// layout_tree_builder_traversal.cc:53-63 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In Blink these painters read
// the LayoutObject parent, which is built from it.

// firstTextChild returns n's first text node child.
func firstTextChild(t *testing.T, n *html.Node) *html.Node {
	t.Helper()
	for _, c := range n.Children {
		if c.Type == html.TextNode {
			return c
		}
	}
	t.Fatalf("<%s> has no text child", n.TagName)
	return nil
}

// A selection from a slotted text to a text of the shadow tree after its
// slot: the slotted text is found under the slot it paints in, it takes
// ::selection from its flat tree ancestors (StyleHighlightData is inherited
// along the style recalc parent), and the line break after it is selected
// because the next text in flat tree order is (LayoutSelection works on the
// flat tree: CalcSelectionInFlatTree, core/editing/layout_selection.cc:
// 138-157 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlatTree_SelectionAcrossASlot(t *testing.T) {
	doc := render.ParsePage(t, `<!DOCTYPE html><style>
	body { margin: 0; font: 20px/20px Ahem; color: transparent }
	body::selection { background: lime; color: transparent }
</style><div id="host"><template shadowrootmode="open"><div><slot></slot></div><div id="after">ZZZ</div></template>XXX</div>`)
	host := doc.Root.ElementByID("host")
	after := host.GetShadowRoot().GetElementByID("after")
	doc.Selection = &html.Range{StartContainer: firstTextChild(t, host), StartOffset: 0,
		EndContainer: firstTextChild(t, after), EndOffset: 1}
	img, _ := render.RenderDocument(t, doc, 200, 60, render.WithEditingState())
	wantPixel(t, img, 30, 10, inlineLayerLime, "the slotted text is selected, with body's ::selection")
	wantPixel(t, img, 70, 10, inlineLayerLime, "its line break is selected: the next text in the flat tree is")
	wantPixel(t, img, 85, 10, canvasWhite, "the line break is one space wide")
	wantPixel(t, img, 10, 30, inlineLayerLime, "the shadow tree's text takes body's ::selection through the host")
	wantPixel(t, img, 30, 30, canvasWhite, "the selection ends after one glyph")
}

// A slotted absolutely positioned element paints in the stacking context of
// its flat tree ancestors: the z-index: 0 box around its slot, under that
// box's z-index: 1 sibling, and not in the stacking context around the host.
func TestFlatTree_SlottedAbsoluteStackingContext(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>body { margin: 0 }</style>
<div style="position: relative; z-index: 0"><div id="host"><template shadowrootmode="open"><div
 style="position: relative; z-index: 0; width: 100px; height: 100px"><slot></slot></div><div
 style="position: absolute; z-index: 1; left: 0; top: 0; width: 100px; height: 100px; background: green"></div></template><div
 style="position: absolute; z-index: 2; left: 0; top: 0; width: 50px; height: 50px; background: red"></div></div></div>`, 120, 120)
	wantPixel(t, img, 25, 25, canvasGreen, "the slotted z-index: 2 box is inside the z-index: 0 box around its slot")
}

// perspective applies to the boxes whose layout parent has it: a slotted
// element takes the one of the box around its slot (through the slot, which
// is display: contents) and not the host's
// (FragmentPaintPropertyTreeBuilder::UpdatePerspective,
// core/paint/paint_property_tree_builder.cc:3153-3216 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlatTree_PerspectiveOfTheLayoutParent(t *testing.T) {
	const perspective = "perspective: 100px; perspective-origin: 0 0"
	const slotted = `<div style="width: 20px; height: 20px; background: green; transform-origin: 0 0; transform: translateZ(50px)"></div>`
	for _, c := range []struct {
		name, host, around, light string
		want                      color.RGBA
	}{
		{"of the box around the slot", "", perspective, slotted, canvasGreen},
		{"not of the host", perspective, "", slotted, canvasWhite},
		// The slot has no box, and the text slotted beside the element is
		// not the element's layout parent.
		{"with text in the same slot", "", perspective, slotted + "x", canvasGreen},
		// The span, not the box around the slot, is the element's layout
		// parent, so the perspective does not reach it
		// (css-transforms/perspective-children-only-inline.html).
		{"not through an inline parent", "", perspective, `<span>` + slotted + `</span>`, canvasWhite},
	} {
		t.Run(c.name, func(t *testing.T) {
			// The text of one case is not to be seen.
			img := render.RenderPage(t, `<!DOCTYPE html><style>body { margin: 0; color: transparent }</style>
<div id="host" style="`+c.host+`"><template shadowrootmode="open"><div style="width: 100px; height: 100px; `+c.around+`"><slot></slot></div></template>`+c.light+`</div>`, 120, 120)
			wantPixel(t, img, 10, 10, canvasGreen, "the slotted box")
			wantPixel(t, img, 30, 30, c.want, "where the box is when twice as large, under perspective: 100px at z = 50px")
		})
	}
}

// The focus ring of an inline in a shadow tree goes around what is slotted
// into it: the slotted inline-block, moved 80px out of the inline's own box
// to (100,20)-(140,60), is a descendant of the inline in the flat tree
// (AddOutlineRectsForCursor, core/layout/physical_box_fragment.cc:1419-1477
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, walks the inline's fragment
// items).
func TestFlatTree_FocusRingAroundSlottedInlineBlock(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>body { margin: 0; background: black; font: 20px/20px Ahem }</style>
<div id="host" style="margin: 20px"><template shadowrootmode="open"><span style="outline: auto 1px blue"><slot></slot></span></template><b
 style="display: inline-block; position: relative; left: 80px; width: 40px; height: 40px; background: lime"></b></div>`, 200, 100)
	blue := color.RGBA{0, 0, 255, 255}
	wantPixel(t, img, 120, 40, inlineLayerLime, "the slotted inline-block")
	wantPixel(t, img, 120, 19, blue, "the ring's inner stroke above the inline-block")
	wantPixel(t, img, 140, 40, blue, "the ring's inner stroke right of the inline-block")
}

// A slotted absolutely positioned element whose containing block is a box of
// the shadow tree paints at its place in the flat tree: before the
// positioned box that follows its slot's parent, which covers it.
func TestFlatTree_SlottedAbsolutePaintOrder(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>body { margin: 0 }</style>
<div id="host"><template shadowrootmode="open"><div style="position: relative; width: 100px; height: 100px"><div><slot></slot></div><div
 style="position: relative; width: 100px; height: 100px; background: green"></div></div></template><div
 style="position: absolute; left: 0; top: 0; width: 50px; height: 50px; background: red"></div></div>`, 120, 120)
	wantPixel(t, img, 25, 25, canvasGreen, "the positioned box after the slot's parent paints over the slotted one")
}

// The same when the slot itself, which has no box, is the child of the
// containing block, and the absolutely positioned box is inside a slotted
// element.
func TestFlatTree_AbsoluteInsideSlottedPaintOrder(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>body { margin: 0 }</style>
<div id="host"><template shadowrootmode="open"><div style="position: relative; width: 100px; height: 100px"><slot></slot><div
 style="position: relative; width: 100px; height: 100px; background: green"></div></div></template><div><div
 style="position: absolute; left: 0; top: 0; width: 50px; height: 50px; background: red"></div></div></div>`, 120, 120)
	wantPixel(t, img, 25, 25, canvasGreen, "the positioned box after the slot paints over the box inside the slotted one")
}
