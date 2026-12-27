package js

import (
	"math"
	"strings"

	"github.com/dop251/goja"

	"louis14/pkg/html"
	"louis14/pkg/layout"
)

// SetHitTest sets how document.elementFromPoint finds the element at a point
// of the viewport, given the document element's box: render.HitTest, which
// pkg/js cannot import. Without it documents have no elementFromPoint.
func (e *Engine) SetHitTest(hitTest func(root *layout.Box, x, y float64) *html.Node) {
	e.hitTest = hitTest
}

// registerElementFromPoint adds elementFromPoint to doc's document
// (TreeScope::ElementFromPoint, core/dom/tree_scope.cc:273 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A shadow root and a frame's
// document have none yet.
func registerElementFromPoint(ctx *domContext, doc *html.Document) {
	e := ctx.engine
	if e.hitTest == nil || e.isChildFrame || ctx.updateLayout == nil {
		return
	}
	defineDataProperty(ctx.documentProxies[doc].(*goja.Object), "elementFromPoint", newFunction(ctx.vm, "elementFromPoint", 2, func(call goja.FunctionCall) goja.Value {
		const method, iface = "elementFromPoint", "Document"
		ctx.requireArguments(call, method, iface, 2)
		x, y := ctx.finiteDouble(call.Arguments[0], method, iface), ctx.finiteDouble(call.Arguments[1], method, iface)
		root := documentElement(doc.Root)
		box := ctx.updateLayout()[root]
		if box == nil || !pointInFrameContentIfVisible(box, x, y) {
			return goja.Null()
		}
		element := elementForHitTest(e.hitTest(box, x, y))
		if element == nil {
			return goja.Null()
		}
		// TreeScope::Retarget, to the document's scope.
		return ctx.elementProxy(toggleEventSource(root, element))
	}))
}

// pointInFrameContentIfVisible reports whether the point (x, y), rounded, is in
// the viewport, less its scrollbars, of the document whose document element has
// the box root (PointInFrameContentIfVisible, core/dom/tree_scope.cc:227 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func pointInFrameContentIfVisible(root *layout.Box, x, y float64) bool {
	view, ok := root.ViewScrollport()
	if !ok {
		return true
	}
	x, y = math.Floor(x+0.5)-view.Offset.X, math.Floor(y+0.5)-view.Offset.Y
	return x >= 0 && y >= 0 && x < view.Size.Width && y < view.Size.Height
}

// elementForHitTest returns the element script sees for the node a hit test
// found (TreeScope::ElementForHitTest, core/dom/tree_scope.cc:289 @
// feb46ee808abee961e9321277b70b55697d3f8ad): for a pseudo-element the element
// it originates from. The node of a generated box is an element named after its
// pseudo-element ("::before"). The alternative text of a broken image is in its
// user agent shadow tree, whose nodes only layout has.
func elementForHitTest(node *html.Node) *html.Node {
	for node != nil && (node.IsPseudoElement() || strings.HasPrefix(node.TagName, "::")) {
		node = node.Parent
	}
	for n := node; n != nil; n = n.Parent {
		if n.LayoutDisposition == html.LayoutDispositionFallbackContent {
			return n
		}
	}
	return node
}
