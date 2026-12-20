package layout

import "testing"

// The document element's filter and backdrop-filter do not make it a fixed
// container, and neither do their will-change hints: Blink tests
// HasNonInitialFilter / HasNonInitialBackdropFilter, which include the hint
// (computed_style.h:2192-2201), behind !is_document_element
// (LayoutObject::ComputeIsFixedContainer, layout_object.cc:1854-1863 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). WPT
// css-will-change/will-change-fixedpos-cb-003 and -006.
func TestIsFixedContainer_DocumentElementWillChangeFilter(t *testing.T) {
	for _, prop := range []string{"filter", "backdrop-filter"} {
		root := layoutRootTestHTML(t, `<!DOCTYPE html><html style="will-change: `+prop+`"><body>`+
			`<div id="d" style="will-change: `+prop+`"></div></body></html>`)
		if root.LayoutNode.IsFixedContainer() {
			t.Errorf("will-change: %s: the document element is a fixed container", prop)
		}
		if root.LayoutNode.IsAbsoluteContainer() {
			t.Errorf("will-change: %s: the document element is an absolute container", prop)
		}
		d := findBoxByID(root, "d")
		if d == nil {
			t.Fatal("no box for #d")
		}
		if !d.LayoutNode.IsFixedContainer() {
			t.Errorf("will-change: %s: a div is not a fixed container", prop)
		}
	}
	// A transform hint is not excepted on the document element
	// (HasTransformRelatedProperty, layout_object.cc:1885-1891).
	root := layoutRootTestHTML(t, `<!DOCTYPE html><html style="will-change: transform"><body></body></html>`)
	if !root.LayoutNode.IsFixedContainer() {
		t.Error("will-change: transform: the document element is not a fixed container")
	}
}

// will-change: z-index creates a stacking context where z-index applies:
// on a positioned box, or on a child of a flex or grid container
// (LayoutParentStyleForcesZIndexToCreateStackingContext,
// style_adjuster.cc:392-398, sets AllowsZIndex at :1246-1251;
// HasPropertyThatCreatesStackingContext, computed_style.cc:1295-1333 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). WPT
// css-will-change/will-change-stacking-context-z-index-3.
func TestCreatesStackingContext_WillChangeZIndexOnGridItem(t *testing.T) {
	for _, c := range []struct {
		display string
		want    bool
	}{
		{"grid", true}, {"inline-grid", true}, {"flex", true}, {"inline-flex", true}, {"block", false},
	} {
		root := layoutRootTestHTML(t, `<!DOCTYPE html><html><body><div style="display: `+c.display+`">`+
			`<div id="item" style="will-change: z-index"></div></div></body></html>`)
		item := findBoxByID(root, "item")
		if item == nil {
			t.Fatalf("display: %s: no box for #item", c.display)
		}
		if got := item.CreatesStackingContext(); got != c.want {
			t.Errorf("child of display: %s with will-change: z-index: CreatesStackingContext() = %v, want %v",
				c.display, got, c.want)
		}
	}
}
