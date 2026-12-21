package render

import (
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/layout"
)

// The backdrop root enclosing a stacking context of a shadow tree may be
// outside it: the walk goes on from the shadow root to the host
// (LayoutTreeBuilderTraversal::Parent, core/dom/
// layout_tree_builder_traversal.cc:53-63 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; in Blink the effect node's
// ancestry says this).
func TestEnclosingBackdropRoot_ThroughTheShadowRoot(t *testing.T) {
	doc := ParsePage(t, `<!DOCTYPE html><div id="outer"><div id="host"><template shadowrootmode="open"><div id="sc"></div></template></div></div>`)
	outer := doc.Root.ElementByID("outer")
	inner := doc.Root.ElementByID("host").GetShadowRoot().GetElementByID("sc")
	sc := &PaintLayer{Box: &layout.Box{Node: inner}}
	root := &PaintLayer{Box: &layout.Box{Node: outer}, IsBackdropRoot: true}
	if got := enclosingBackdropRoot(sc, map[*html.Node]*PaintLayer{outer: root, inner: sc}); got != root {
		t.Errorf("enclosingBackdropRoot = %v, want the layer of #outer", got)
	}
}
