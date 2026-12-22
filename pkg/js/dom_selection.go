package js

import (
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
// registration pattern (see dom_classlist.go, dom_mutation.go) rather than
// any one Blink source file. The underlying state model (Range as a pair of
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
	// Register for live-range boundary adjustment on node removal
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
		return vm.ToValue(ra.r.StartContainer == ra.r.EndContainer && ra.r.StartOffset == ra.r.EndOffset)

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
		// Range#surroundContents(newParent) — WHATWG DOM §4.10; mirrors
		// Blink Range::surroundContents (core/dom/range.cc @ Chromium
		// 906a32d8634edf17db094507908f439bd9b52de5): extract the range's
		// contents, empty newParent, insert newParent at the range start,
		// re-append the extracted contents into it, then select newParent.
		//
		// louis14 supports the whole-child-containment shape (both boundary
		// points in the SAME element container) — the form the DOM spec's
		// step-1 partial-containment check leaves for element content and
		// the one first-letter-of-html-root-refcrash.html exercises.
		// Partial text-node boundaries are not modeled (no extractContents
		// text splitting yet); those return undefined un-mutated.
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			newParent := ra.nodeArgument("surroundContents", call.Arguments, 1)
			// Step 2: a document or document fragment cannot be newParent
			// (Range::surroundContents, core/dom/range.cc:1322-1340 @
			// feb46ee808abee961e9321277b70b55697d3f8ad; :1347-1365 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			if ra.ctx.documentValue(newParent) != nil {
				ra.throwNodeType("#document")
			}
			if newParent.IsDocumentFragment() {
				ra.throwNodeType("#document-fragment")
			}
			r := ra.r
			container := r.StartContainer
			if container == nil || container != r.EndContainer || container.Type == html.TextNode {
				return goja.Undefined() // unsupported boundary shape
			}
			// Out-of-range boundary offsets are rejected un-mutated (the
			// DOM spec throws IndexSizeError; this accessor's convention
			// for unsupported/invalid input is a no-op) — clamping would
			// silently operate on a DIFFERENT range and mutate the tree.
			s, e := r.StartOffset, r.EndOffset
			if s < 0 || e < 0 || s > len(container.Children) ||
				e > len(container.Children) || s > e {
				return goja.Undefined()
			}

			// Step "extract": detach the contained children (newParent may
			// itself live inside this subtree — the refcrash flow wraps the
			// head into a style element the head contains).
			extracted := append([]*html.Node(nil), container.Children[s:e]...)
			container.Children = append(container.Children[:s:s], container.Children[e:]...)
			for _, c := range extracted {
				c.Parent = nil
				c.SetNodeDocument(container.NodeDocument())
			}

			// Step "empty newParent" (DOM "replace all": removed children
			// become parentless), then detach it from wherever it lives.
			ra.ctx.doc.RemoveChildren(newParent)
			// Range::insertNode's checks, on the tree as Blink has it then.
			ra.checkInsertNode(container, newParent)
			if newParent.Parent != nil {
				newParent.Parent.RemoveChild(newParent)
			}

			// Step "insert newParent" at the (collapsed) range start.
			if s > len(container.Children) {
				s = len(container.Children)
			}
			rest := append([]*html.Node{newParent}, container.Children[s:]...)
			container.Children = append(container.Children[:s:s], rest...)
			newParent.Parent = container

			// Step "append the fragment into newParent".
			for _, c := range extracted {
				if c == newParent {
					continue
				}
				c.Parent = newParent
				newParent.Children = append(newParent.Children, c)
			}

			// Step "select newParent".
			ra.setStart(container, s)
			ra.setEnd(container, s+1)
			return goja.Undefined()
		})
	}
	return goja.Undefined()
}

// checkInsertNode throws HierarchyRequestError where Range::insertNode cannot
// put node at a boundary point in container: node is the container or contains
// it, or container is a document that cannot take it (core/dom/range.cc:875-916
// @ feb46ee808abee961e9321277b70b55697d3f8ad; :886-927 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ra *rangeAccessor) checkInsertNode(container, node *html.Node) {
	throwHierarchy := func(message string) {
		ra.ctx.throwNamedError("HierarchyRequestError", message)
	}
	if node == container {
		throwHierarchy("Unable to insert a node into a Range starting from the node itself.")
	}
	ra.ctx.ensurePreInsertionValidity(container, node)
	if ra.ctx.documentValue(container) == nil {
		return
	}
	// A document takes one element and no text (Document::CanAcceptChild,
	// core/dom/document.cc:5561 @ feb46ee808abee961e9321277b70b55697d3f8ad;
	// :5427 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if node.Type == html.TextNode {
		throwHierarchy("Nodes of type '#text' may not be inserted inside nodes of type '#document'.")
	}
	if documentElement(container) != nil {
		throwHierarchy("Only one element on document allowed.")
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
// type of the root of the node's tree, cannot fail, since only container
// nodes have children.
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

func (sa *selectionAccessor) Get(key string) goja.Value {
	vm := sa.ctx.vm
	switch key {
	case "rangeCount":
		if sa.ctx.doc.Selection == nil {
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
			if len(call.Arguments) == 0 ||
				int(call.Arguments[0].ToInteger()) != 0 ||
				sa.ctx.doc.Selection == nil {
				panic(vm.NewTypeError("Failed to execute 'getRangeAt' on 'Selection': index is not in range"))
			}
			if host := sa.ctx.doc.Selection.TextControl; host != nil && host.Parent != nil {
				// A selection in a text control's inner editor is reported
				// at the host: both ends become (host's parent, host's
				// index) (DomSelection::CreateRangeFromSelectionEditor with
				// ShadowAdjustedNode / ShadowAdjustedOffset,
				// core/editing/dom_selection.cc:692-711, 906-934 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The range is a
				// copy: changing it does not reach the control.
				at := host.IndexInParent()
				return vm.NewDynamicObject(&rangeAccessor{ctx: sa.ctx, r: &html.Range{
					StartContainer: host.Parent, StartOffset: at, EndContainer: host.Parent, EndOffset: at,
				}})
			}
			return vm.NewDynamicObject(&rangeAccessor{ctx: sa.ctx, r: sa.ctx.doc.Selection})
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
