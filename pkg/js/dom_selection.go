package js

import (
	"slices"
	"strings"
	"unicode/utf16"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// dom_selection.go implements the minimal DOM Selection/Range surface
// (document.createRange, window.getSelection, Range#selectNode,
// Range#selectNodeContents, Range#setStart/setEnd, Selection#addRange/removeAllRanges,
// document.activeElement) needed to drive ::selection highlight painting
// (LOU-344). No single Blink analog — Range/Selection are auto-generated
// from .idl in Blink; this file mirrors louis14's OWN existing goja-closure
// registration pattern (see dom_mutation.go) rather than any one Blink source
// file. The underlying state model (Range as a pair of
// boundary points) mirrors Blink's core/dom/range.h; the persisted
// current-selection mirrors FrameSelection
// (third_party/blink/renderer/core/editing/frame_selection.h @ blob
// 5011f9bab79cae12d0d7757103eac204e4aaf1b2), simplified to a single Range
// (see html.Document.Selection's doc comment in pkg/html/dom.go).

// rangeAccessor implements goja.DynamicObject for a DOM Range. It wraps a
// *html.Range directly so Selection#addRange can read back the same
// instance script code mutated via setStart/setEnd/selectNodeContents.
type rangeAccessor struct {
	ctx *domContext
	r   *html.Range
}

// newRangeProxy creates a Range JS proxy and registers it in
// ctx.ranges so addRange can later resolve the proxy back to its
// *html.Range. Shared by document.createRange and the `new Range()`
// constructor.
func newRangeProxy(ctx *domContext) *goja.Object {
	r := &html.Range{}
	proxy := ctx.vm.NewDynamicObject(&rangeAccessor{ctx: ctx, r: r})
	ctx.ranges = append(ctx.ranges, rangeEntry{proxy: proxy, r: r})
	// Register for live-range boundary adjustment on DOM mutations
	// (Document.LiveRanges — the Blink Document::AttachRange analog).
	ctx.doc.LiveRanges = append(ctx.doc.LiveRanges, r)
	return proxy
}

// resolveRange looks up the *html.Range backing a Range JS proxy.
func (ctx *domContext) resolveRange(val goja.Value) *html.Range {
	if val == nil || goja.IsNull(val) || goja.IsUndefined(val) {
		return nil
	}
	for _, entry := range ctx.ranges {
		if entry.proxy.SameAs(val) {
			return entry.r
		}
	}
	return nil
}

func (ra *rangeAccessor) Get(key string) goja.Value {
	vm := ra.ctx.vm
	switch key {
	case "startContainer":
		return ra.ctx.nodeOrDocumentValue(ra.r.StartContainer)
	case "startOffset":
		return vm.ToValue(ra.r.StartOffset)
	case "endContainer":
		return ra.ctx.nodeOrDocumentValue(ra.r.EndContainer)
	case "endOffset":
		return vm.ToValue(ra.r.EndOffset)
	case "collapsed":
		return vm.ToValue(ra.collapsed())

	case "selectNodeContents":
		// Range#selectNodeContents(node): set both boundary points to span
		// all of node's children. Mirrors Blink's
		// Range::selectNodeContents (core/dom/range.cc): start = (node, 0),
		// end = (node, node.childNodes.length).
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			node := ra.nodeArgument("selectNodeContents", call.Arguments, 1)
			ra.setStart(node, 0)
			ra.setEnd(node, lengthOfContents(node))
			return goja.Undefined()
		})
	case "selectNode":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			ra.selectNode(ra.nodeArgument("selectNode", call.Arguments, 1))
			return goja.Undefined()
		})
	case "setStart":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			node := ra.nodeArgument("setStart", call.Arguments, 2)
			ra.setStart(node, int(call.Arguments[1].ToInteger()))
			return goja.Undefined()
		})
	case "setEnd":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			node := ra.nodeArgument("setEnd", call.Arguments, 2)
			ra.setEnd(node, int(call.Arguments[1].ToInteger()))
			return goja.Undefined()
		})
	case "surroundContents":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			ra.surroundContents(ra.nodeArgument("surroundContents", call.Arguments, 1))
			return goja.Undefined()
		})
	}
	return goja.Undefined()
}

func (ra *rangeAccessor) collapsed() bool {
	return ra.r.StartContainer == ra.r.EndContainer && ra.r.StartOffset == ra.r.EndOffset
}

// surroundContents extracts the range's contents, empties newParent, inserts
// it at the range start, appends the contents to it and selects it. Each step
// is a DOM mutation, which moves the live range. Mirrors
// Range::surroundContents (core/dom/range.cc:1301-1368 @
// feb46ee808abee961e9321277b70b55697d3f8ad; from :1321 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// extractContents supports only both boundary points in one container that is
// not a text node. Text splitting and partial clones are not modeled: other
// boundaries that pass steps 1 and 2, and offsets that do not fit the
// container, leave the tree and the range alone, and so does a range that
// Blink could not hold (see inOrder).
func (ra *rangeAccessor) surroundContents(newParent *html.Node) {
	r := ra.r
	// [CEReactions] (core/dom/range.idl:48 @
	// feb46ee808abee961e9321277b70b55697d3f8ad and
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a constructor that the
	// insertions below upgrade runs when the method is done.
	defer ra.ctx.customElements.openCEReactionsScope().close()
	// 1. A node that is not a text node may not be partially contained.
	nonText := func(node *html.Node) *html.Node {
		if node != nil && node.Type == html.TextNode {
			return node.Parent
		}
		return node
	}
	if nonText(r.StartContainer) != nonText(r.EndContainer) && inOrder(r) {
		ra.ctx.throwNamedError("InvalidStateError", "The Range has partially selected a non-Text node.")
	}
	// 2. newParent is not a document or a document fragment.
	if ra.ctx.documentValue(newParent) != nil {
		ra.throwNodeType("#document")
	}
	if newParent.IsDocumentFragment() {
		ra.throwNodeType("#document-fragment")
	}
	container := r.StartContainer
	if container == nil || container != r.EndContainer || container.Type == html.TextNode ||
		r.StartOffset < 0 || r.StartOffset > r.EndOffset || r.EndOffset > len(container.Children) {
		return // unsupported, so before any mutation
	}
	// Blink attaches every Range to its document (Range::Range,
	// core/dom/range.cc:141-146 @ feb46ee808abee961e9321277b70b55697d3f8ad;
	// :137-142 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); one from
	// Selection#getRangeAt is otherwise live only while it is the selection.
	if !slices.Contains(ra.ctx.doc.LiveRanges, r) {
		ra.ctx.doc.LiveRanges = append(ra.ctx.doc.LiveRanges, r)
	}

	// 3. Extract.
	fragment := ra.extractContents()
	// 4. Empty newParent.
	ra.ctx.doc.RemoveChildren(newParent)
	// 5. Insert newParent at the range start.
	ra.insertNode(newParent)
	// 6. Append the fragment to newParent, which only a container node takes
	// (Node::appendChild, core/dom/node.cc:840-850 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :821-830 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if newParent.Type == html.TextNode {
		ra.ctx.throwNamedError("HierarchyRequestError", "This node type does not support this method.")
	}
	ra.ctx.ensurePreInsertionValidity(newParent, fragment)
	ra.ctx.insertNodesBefore(newParent, ra.ctx.collectChildrenAndRemoveFromOldParent(fragment), nil)
	// 7. Select newParent.
	ra.selectNode(newParent)
}

// inOrder reports whether r has both its boundary points, in one tree, start
// first. Every Range of Blink's does (Range::CollapseIfNeeded,
// core/dom/range.cc:291 @ feb46ee808abee961e9321277b70b55697d3f8ad; :287 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); setStart and setEnd here do not
// collapse a range that would not.
func inOrder(r *html.Range) bool {
	if r.StartContainer == nil || r.EndContainer == nil {
		return false
	}
	startRoot, start := boundaryPath(r.StartContainer, r.StartOffset)
	endRoot, end := boundaryPath(r.EndContainer, r.EndOffset)
	return startRoot == endRoot && slices.Compare(start, end) <= 0
}

// boundaryPath is the root of container's tree and the path from it to the
// boundary point (container, offset): the child indices down to container,
// then offset. Boundary points of one tree are in the order of their paths.
func boundaryPath(container *html.Node, offset int) (*html.Node, []int) {
	path := []int{offset}
	for ; container.Parent != nil; container = container.Parent {
		path = append(path, container.IndexInParent())
	}
	slices.Reverse(path)
	return container, path
}

// extractContents moves the range's contents, whole children of one container,
// into a new fragment. Removing them collapses the live range to where they
// were (Range::ProcessContents and ProcessContentsBetweenOffsets,
// core/dom/range.cc:522, :659 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :528, :665 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ra *rangeAccessor) extractContents() *html.Node {
	r := ra.r
	container := r.StartContainer
	fragment := &html.Node{Type: html.DocumentFragmentNode}
	fragment.SetNodeDocument(container.NodeDocument())
	ra.ctx.insertNodesBefore(fragment, slices.Clone(container.Children[r.StartOffset:r.EndOffset]), nil)
	return fragment
}

// insertNode inserts node, which is not a document fragment, at the start of
// the range, whose container is not a text node, and makes a collapsed range
// end after it. Mirrors Range::insertNode (core/dom/range.cc:851-958 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :857-969 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ra *rangeAccessor) insertNode(node *html.Node) {
	r := ra.r
	parent := r.StartContainer
	throwHierarchy := func(message string) {
		ra.ctx.throwNamedError("HierarchyRequestError", message)
	}
	if node == parent {
		throwHierarchy("Unable to insert a node into a Range starting from the node itself.")
	}
	var ref *html.Node
	if r.StartOffset < len(parent.Children) {
		ref = parent.Children[r.StartOffset]
	}
	ra.ctx.ensurePreInsertionValidity(parent, node)
	// A document takes one element and no text (Document::CanAcceptChild,
	// core/dom/document.cc:5561 @ feb46ee808abee961e9321277b70b55697d3f8ad;
	// :5427 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if ra.ctx.documentValue(parent) != nil {
		if node.Type == html.TextNode {
			throwHierarchy("Nodes of type '#text' may not be inserted inside nodes of type '#document'.")
		}
		if documentElement(parent) != nil {
			throwHierarchy("Only one element on document allowed.")
		}
	}
	// insertBefore takes node out of its old parent, and moves ref on if it
	// is node itself.
	ra.ctx.insertBefore(parent, []*html.Node{node}, ref)
	if ra.collapsed() {
		ra.setEnd(parent, node.IndexInParent()+1)
	}
}

// lengthOfContents is node's length: the UTF-16 code units of a text node,
// else its child count (AbstractRange::LengthOfContents,
// core/dom/abstract_range.cc:21 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func lengthOfContents(node *html.Node) int {
	if node.Type != html.TextNode {
		return len(node.Children)
	}
	length := 0
	for _, r := range node.Text {
		length += utf16.RuneLen(r)
	}
	return length
}

// forEachBoundaryPoint moves both boundary points of the selection's range and
// of every script-created range to where move puts them. Selection#addRange
// keeps one *Range in both places, which is moved once.
func (ctx *domContext) forEachBoundaryPoint(move func(node *html.Node, offset int) (*html.Node, int)) {
	ranges := ctx.doc.LiveRanges
	if s := ctx.doc.Selection; s != nil && !slices.Contains(ranges, s) {
		ranges = append(slices.Clip(ranges), s)
	}
	for _, r := range ranges {
		r.StartContainer, r.StartOffset = move(r.StartContainer, r.StartOffset)
		r.EndContainer, r.EndOffset = move(r.EndContainer, r.EndOffset)
	}
}

// didInsertText moves the boundary points in node after offset along by the
// inserted length (Range::DidInsertText, core/dom/range.cc:1510-1529 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) didInsertText(node *html.Node, offset, length int) {
	ctx.forEachBoundaryPoint(func(container *html.Node, at int) (*html.Node, int) {
		if container == node && at > offset {
			at += length
		}
		return container, at
	})
}

// didRemoveText moves the boundary points in node after offset back by the
// removed length, those in the removed text to offset
// (Range::DidRemoveText, core/dom/range.cc:1531-1554 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) didRemoveText(node *html.Node, offset, length int) {
	ctx.forEachBoundaryPoint(func(container *html.Node, at int) (*html.Node, int) {
		if container == node && at > offset {
			at = max(offset, at-length)
		}
		return container, at
	})
}

// didSplitTextNode moves the boundary points past the end of node, just split,
// into its new next sibling, and the one in the parent just after node past
// that sibling (Range::DidSplitTextNode, core/dom/range.cc:1590-1613 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) didSplitTextNode(node *html.Node) {
	parent, after, next := node.Parent, node.IndexInParent()+1, nextSibling(node)
	length := lengthOfContents(node)
	ctx.forEachBoundaryPoint(func(container *html.Node, at int) (*html.Node, int) {
		switch {
		case container == parent && at == after:
			return container, at + 1
		case container == node && at > length:
			return next, at - length
		}
		return container, at
	})
}

// nodeOrDocumentValue is what script sees for node: null for nil, the
// document for a document's root node, else the element proxy. It is the
// reverse of unwrapNodeOrDocument.
func (ctx *domContext) nodeOrDocumentValue(node *html.Node) goja.Value {
	if node == nil {
		return goja.Null()
	}
	if document := ctx.documentValue(node); document != nil {
		return document
	}
	return ctx.elementProxy(node)
}

// documentValue is the document object whose root node is node, nil when node
// is not a document.
func (ctx *domContext) documentValue(node *html.Node) goja.Value {
	if node.Parent == nil {
		for doc, proxy := range ctx.documentProxies {
			if doc.Root == node {
				return proxy
			}
		}
	}
	return nil
}

// nodeArgument is the Node that a call of method, a Range method with
// required arguments, gives first. A document is its root node. A missing
// argument or a value that is not a Node throws TypeError.
func (ra *rangeAccessor) nodeArgument(method string, args []goja.Value, required int) *html.Node {
	if len(args) < required {
		panic(ra.ctx.vm.NewTypeError("Failed to execute '%s' on 'Range': %d argument(s) required, but only %d present", method, required, len(args)))
	}
	node := ra.ctx.unwrapNodeOrDocument(args[0])
	if node == nil {
		panic(ra.ctx.vm.NewTypeError("Failed to execute '%s' on 'Range': parameter 1 is not a Node", method))
	}
	return node
}

// setStart and setEnd move one boundary point, as Range::setStart and
// Range::setEnd do (core/dom/range.cc:208, :239 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :204, :235 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without their offset check
// (CheckNodeWOffset) or their collapsing of a range whose start has passed
// its end (CollapseIfNeeded).
func (ra *rangeAccessor) setStart(node *html.Node, offset int) {
	ra.r.StartContainer, ra.r.StartOffset = node, offset
}

func (ra *rangeAccessor) setEnd(node *html.Node, offset int) {
	ra.r.EndContainer, ra.r.EndOffset = node, offset
}

// checkNodeBA throws InvalidNodeTypeError for a node that a boundary point
// cannot be put before or after. Mirrors Range::CheckNodeBA
// (core/dom/range.cc:1110-1159 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :1125-1181 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): no parent, or an
// attribute, document or document fragment node, of which louis14 has no
// attribute nodes and a document never has a parent. Its last check, on the
// type of the root of the node's tree, is not ported: it can fail only under
// a text-node parent, which louis14 does not yet rule out.
func (ra *rangeAccessor) checkNodeBA(refNode *html.Node) {
	if refNode.Parent == nil {
		ra.ctx.throwNamedError("InvalidNodeTypeError", "the given Node has no parent.")
	}
	if refNode.IsDocumentFragment() {
		ra.throwNodeType("#document-fragment")
	}
}

// throwNodeType throws the InvalidNodeTypeError for a node of a type a Range
// method does not take.
func (ra *rangeAccessor) throwNodeType(nodeName string) {
	ra.ctx.throwNamedError("InvalidNodeTypeError", "The node provided is of type '"+nodeName+"'.")
}

// setStartBefore mirrors Range::setStartBefore (core/dom/range.cc:1370-1376
// @ feb46ee808abee961e9321277b70b55697d3f8ad; :1395-1401 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ra *rangeAccessor) setStartBefore(refNode *html.Node) {
	ra.checkNodeBA(refNode)
	ra.setStart(refNode.Parent, refNode.IndexInParent())
}

// setEndAfter mirrors Range::setEndAfter (core/dom/range.cc:1183-1189 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1205-1211 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ra *rangeAccessor) setEndAfter(refNode *html.Node) {
	ra.checkNodeBA(refNode)
	ra.setEnd(refNode.Parent, refNode.IndexInParent()+1)
}

// selectNode mirrors Range::selectNode (core/dom/range.cc:1191-1233 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1213-1248 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The two checks Blink writes out
// there are CheckNodeBA's first two. Chrome 159 then sets the same two
// boundary points lazily, relative to the node (RangeBoundaryFastPath, a
// stable feature); louis14 keeps offsets, so it goes through setStartBefore
// and setEndAfter as Blink does with the feature off.
func (ra *rangeAccessor) selectNode(refNode *html.Node) {
	ra.checkNodeBA(refNode)
	ra.setStartBefore(refNode)
	ra.setEndAfter(refNode)
}

func (ra *rangeAccessor) Set(key string, val goja.Value) bool { return false }

func (ra *rangeAccessor) Has(key string) bool {
	switch key {
	case "startContainer", "startOffset", "endContainer", "endOffset",
		"collapsed", "selectNode", "selectNodeContents", "setStart", "setEnd",
		"surroundContents":
		return true
	}
	return false
}

func (ra *rangeAccessor) Delete(key string) bool { return false }

func (ra *rangeAccessor) Keys() []string {
	return []string{"startContainer", "startOffset", "endContainer", "endOffset",
		"collapsed", "selectNode", "selectNodeContents", "setStart", "setEnd", "surroundContents"}
}

// selectionAccessor implements goja.DynamicObject for window.getSelection().
// One conceptual Selection per document; addRange/removeAllRanges mutate
// ctx.doc.Selection directly (see html.Document.Selection's doc comment for
// why the state lives on *html.Document rather than here).
type selectionAccessor struct {
	ctx *domContext
}

// documentRange is the range the document's selection reports to script, or
// nil for none. A range in a text control's inner editor is reported at the
// control's shadow host in the document's scope, the control itself when it is
// in the document tree: both ends become (host's parent, host's index)
// (DomSelection::CreateRangeFromSelectionEditor with ShadowAdjustedNode and
// ShadowAdjustedOffset, core/editing/dom_selection.cc:684-703, 895-929 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A control that is not under the
// document has no range (DomSelection::rangeCount, :221-242). The range made
// for a text control is a copy: changing it does not reach the control.
func (sa *selectionAccessor) documentRange() *html.Range {
	selection := sa.ctx.doc.Selection
	if selection == nil || selection.TextControl == nil {
		return selection
	}
	host := sa.ctx.doc.TreeScope().AncestorInThisScope(selection.TextControl)
	if host == nil || host.Parent == nil {
		return nil
	}
	at := host.IndexInParent()
	return &html.Range{StartContainer: host.Parent, StartOffset: at, EndContainer: host.Parent, EndOffset: at}
}

func (sa *selectionAccessor) Get(key string) goja.Value {
	vm := sa.ctx.vm
	switch key {
	case "rangeCount":
		if sa.documentRange() == nil {
			return vm.ToValue(0)
		}
		return vm.ToValue(1)
	case "addRange":
		// Selection#addRange(range): louis14 supports a single active Range
		// (see html.Document.Selection's doc comment), so addRange replaces
		// rather than appends — sufficient for every LOU-344 target test,
		// none of which add more than one range.
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				panic(vm.NewTypeError("Failed to execute 'addRange' on 'Selection': 1 argument required"))
			}
			if r := sa.ctx.resolveRange(call.Arguments[0]); r != nil {
				sa.setSelection(r)
			}
			return goja.Undefined()
		})
	case "removeAllRanges":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			sa.ctx.doc.Selection = nil
			return goja.Undefined()
		})
	case "getRangeAt":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			// rangeCount is always 0 or 1 (single-Range model, see this
			// type's doc comment), so only index 0 is ever valid.
			if len(call.Arguments) != 0 && int(call.Arguments[0].ToInteger()) == 0 {
				if r := sa.documentRange(); r != nil {
					return vm.NewDynamicObject(&rangeAccessor{ctx: sa.ctx, r: r})
				}
			}
			panic(vm.NewTypeError("Failed to execute 'getRangeAt' on 'Selection': index is not in range"))
		})
	case "collapse":
		// Selection#collapse(node, offset) — Selection API §5.5; mirrors
		// Blink DOMSelection::collapse (core/editing/dom_selection.cc @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a null node removes
		// all ranges; otherwise the selection becomes the caret
		// (node, offset).
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 || goja.IsNull(call.Arguments[0]) {
				sa.ctx.doc.Selection = nil
				return goja.Undefined()
			}
			node := sa.ctx.unwrapNodeOrDocument(call.Arguments[0])
			if node == nil {
				panic(vm.NewTypeError("Failed to execute 'collapse' on 'Selection': parameter 1 is not of type 'Node'."))
			}
			offset := 0
			if len(call.Arguments) > 1 {
				offset = int(call.Arguments[1].ToInteger())
			}
			// Past the node's length the spec throws IndexSizeError; this
			// file's convention for invalid input is a no-op.
			if offset < 0 || offset > lengthOfContents(node) {
				return goja.Undefined()
			}
			sa.setSelection(&html.Range{
				StartContainer: node, StartOffset: offset,
				EndContainer: node, EndOffset: offset,
			})
			return goja.Undefined()
		})
	case "selectAllChildren":
		// Selection#selectAllChildren(node) — Selection API §5.5; mirrors
		// Blink DOMSelection::selectAllChildren
		// (core/editing/dom_selection.cc @ Chromium
		// 906a32d8634edf17db094507908f439bd9b52de5): the selection becomes
		// a range from (node, 0) to (node, number of children). Replaces
		// the single active Range like addRange does.
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				panic(vm.NewTypeError("Failed to execute 'selectAllChildren' on 'Selection': 1 argument required"))
			}
			node := sa.ctx.unwrapNodeOrDocument(call.Arguments[0])
			if node == nil {
				panic(vm.NewTypeError("Failed to execute 'selectAllChildren' on 'Selection': parameter 1 is not a Node"))
			}
			sa.setSelection(&html.Range{
				StartContainer: node,
				StartOffset:    0,
				EndContainer:   node,
				EndOffset:      len(node.Children),
			})
			return goja.Undefined()
		})
	}
	return goja.Undefined()
}

// setSelection makes r the document's selection and then focuses its root
// editable element, as DomSelection::UpdateFrameSelection does through
// FrameSelection::DidSetSelectionDeprecated, passing no DoNotSetFocus
// (core/editing/dom_selection.cc:76-95 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (sa *selectionAccessor) setSelection(r *html.Range) {
	sa.ctx.doc.Selection = r
	sa.ctx.doc.SetFocusedNodeIfNeeded()
}

func (sa *selectionAccessor) Set(key string, val goja.Value) bool { return false }

func (sa *selectionAccessor) Has(key string) bool {
	switch key {
	case "rangeCount", "addRange", "removeAllRanges", "getRangeAt",
		"collapse", "selectAllChildren":
		return true
	}
	return false
}

func (sa *selectionAccessor) Delete(key string) bool { return false }

func (sa *selectionAccessor) Keys() []string {
	return []string{"rangeCount", "addRange", "removeAllRanges", "getRangeAt", "collapse", "selectAllChildren"}
}

// registerSelectionAPI wires document.createRange, the Range constructor
// (`new Range()`, used by selection-text-decoration-currentcolor.html),
// window.getSelection/getSelection, the document.activeElement getter, and
// document.execCommand("selectAll") (LOU-354) onto the runtime. Called from
// registerDocument alongside the other document.* bindings. bodyNode is the
// document's <body> element (or nil), reusing findBodyNode's lookup
// (engine.go) rather than re-walking the tree a second time the way
// registerDocumentProperties does internally.
func registerSelectionAPI(ctx *domContext, docObj *goja.Object, bodyNode *html.Node) {
	vm := ctx.vm

	docObj.Set("createRange", func(call goja.FunctionCall) goja.Value {
		return newRangeProxy(ctx)
	})

	// `new Range()` — Range is a constructible IDL interface
	// (https://dom.spec.whatwg.org/#dom-range-range). goja invokes a plain
	// Go func via `new` as a ConstructorCall when set as a constructor; the
	// new object is the same proxy createRange builds, so reuse newRangeProxy.
	vm.Set("Range", func(call goja.ConstructorCall) *goja.Object {
		return newRangeProxy(ctx)
	})

	getSelectionFn := func(call goja.FunctionCall) goja.Value {
		return vm.NewDynamicObject(&selectionAccessor{ctx: ctx})
	}
	vm.Set("getSelection", getSelectionFn)
	docObj.Set("getSelection", getSelectionFn)

	// document.activeElement (HTML5 §6.5.1): defaults to <body> when no
	// element is focused, otherwise the most recently .focus()ed element,
	// or the host of the shadow tree it is in (TreeScope::activeElement,
	// core/dom/tree_scope.cc:745-750 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// Implemented as a live getter (DefineAccessorProperty, the same
	// mechanism document.dir uses in dom_traversal.go) rather than a
	// snapshot value, since scripts focus/blur elements after document.*
	// properties are first set up.
	activeElementGetter := vm.ToValue(func(call goja.FunctionCall) goja.Value {
		if focused := ctx.doc.TreeScope().AncestorInThisScope(ctx.doc.FocusedElement); focused != nil {
			return ctx.elementProxy(focused)
		}
		if bodyNode != nil {
			return ctx.elementProxy(bodyNode)
		}
		return goja.Null()
	})
	_ = docObj.DefineAccessorProperty("activeElement", activeElementGetter, nil, goja.FLAG_TRUE, goja.FLAG_TRUE)

	// document.execCommand("selectAll") (selection-over-highlight-001.html,
	// highlight-painting-005-crash.html — LOU-354): mirrors Blink's
	// SelectAll editing command (core/editing/commands/
	// select_all_command.cc), simplified to louis14's single-Range
	// Selection model (see html.Document.Selection's doc comment) — selects
	// the whole <body>'s contents, equivalent to
	// selectNodeContents(document.body). Other command names are silently
	// no-ops (no LOU-354 target test uses any other execCommand). Lives
	// here rather than in dom_highlight.go despite being a LOU-354 target
	// test dependency: it mutates ctx.doc.Selection, the same field every
	// other binding in this file owns, not any highlight-registry state.
	docObj.Set("execCommand", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || !strings.EqualFold(call.Arguments[0].String(), "selectall") {
			return vm.ToValue(false)
		}
		if bodyNode == nil {
			return vm.ToValue(false)
		}
		ctx.doc.Selection = &html.Range{
			StartContainer: bodyNode,
			StartOffset:    0,
			EndContainer:   bodyNode,
			EndOffset:      len(bodyNode.Children),
		}
		return vm.ToValue(true)
	})
}
