package layout

import (
	"testing"

	"louis14/pkg/html"
)

// A box in the top layer is a child of the LayoutView, but is found from its
// document element, and finds the element and the view, as any other box
// (Node::GetLayoutObject; LayoutObject::View, core/layout/layout_object.h:1693 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTopLayer_DocumentElement(t *testing.T) {
	doc, err := html.Parse(`<!DOCTYPE html><body popover="manual"><div id="p" popover="manual"><span style="display:block" id="child"></span></div></body>`)
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Root.ElementByID("p")
	body := p.Parent
	for _, popover := range []*html.Node{body, p} {
		popover.IsPopoverOpen = true
		doc.AddToTopLayer(popover, nil)
	}
	engine := NewLayoutEngine(800, 600)
	root := engine.Layout(doc)[0].LayoutNode
	if len(root.topLayerChildren) != 4 {
		t.Fatalf("%d boxes in the top layer, want those of two popovers and their backdrops", len(root.topLayerChildren))
	}
	if got := root.FirstBodyElement(); got == nil || got.DOMNode != body {
		t.Errorf("FirstBodyElement is %v, want the box of the <body> in the top layer", got)
	}
	check := func(name string, box *LayoutInputNode) {
		if got := box.DocumentElement(); got != root {
			t.Errorf("DocumentElement of %s is %v, want that of <html>", name, got)
		}
		if box.DocumentElement().LayoutView() == nil {
			t.Errorf("%s has no LayoutView", name)
		}
	}
	for _, box := range root.topLayerChildren {
		check(box.TagName(), box)
	}
	check("a child of a popover", engine.NodeBoxes()[doc.Root.ElementByID("child")].LayoutNode)
}
