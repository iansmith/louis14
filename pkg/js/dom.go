package js

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"louis14/pkg/cc/input"
	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/layout"
	urlpkg "louis14/pkg/url"

	"github.com/dop251/goja"
	"github.com/iansmith/catherine/jsbinding"
)

// domContext holds shared state for DOM bindings within a single execution.
// It maintains a node-to-proxy cache so the same JS object is returned for
// the same underlying *html.Node (needed for === identity checks).
type domContext struct {
	vm     *goja.Runtime
	doc    *html.Document
	cache  map[*html.Node]goja.Value
	engine *Engine // back-reference to register onload callbacks; may be nil
	// bindings makes the objects of the generated interfaces
	// (registerBindings).
	bindings *jsbinding.Ctx

	// window is the Window as an event target: the key of the window's
	// listeners in eventListeners. It is a node of no tree; Blink's
	// LocalDOMWindow is an EventTarget that is not a Node, and it follows
	// the document in an event's path (newEventPath).
	window *html.Node

	// documentProxies / windowProxies cache nested-document and
	// content-window proxies so repeated contentDocument / contentWindow
	// reads are ===.
	documentProxies map[*html.Document]goja.Value
	windowProxies   map[*html.Document]goja.Value

	// Layout snapshot for backing getComputedStyle: the engine's, as of the
	// last updateLayout. May be nil if the caller did not populate layout
	// state (e.g. pure DOM-manipulation tests).
	layoutStyles map[*html.Node]*css.Style
	layoutBoxes  map[*html.Node]*layout.Box
	// updateLayout is Engine.updateLayout, after which it takes the
	// engine's layout snapshot again; may be nil.
	updateLayout func() map[*html.Node]*layout.Box

	// customElements is window.customElements (custom_element_registry.go).
	customElements *customElementRegistry

	// fonts is document.fonts (font_face_set.go).
	fonts *fontFaceSet

	// animationWrappers keeps the JS wrapper of each Animation of another
	// document that script read (animationWrapper).
	animationWrappers map[*html.Animation]goja.Value

	// eventListeners holds each node's addEventListener registrations by
	// event type (Blink's EventTargetData listener map); the document's
	// are keyed by the Document node and the window's by window. Only the
	// events the engine dispatches ever fire.
	eventListeners map[*html.Node]map[string][]*registeredEventListener

	// sheetWrappers / ruleWrappers keep one CSSOM wrapper per sheet and per
	// rule ([SameObject]); see dom_cssom.go.
	sheetWrappers map[*css.StyleSheetContents]goja.Value
	ruleWrappers  map[*css.CSSOMRule]goja.Value
	// listenerTargets lists the nodes of eventListeners in the order of
	// their first registration.
	listenerTargets []*html.Node

	// canvasContexts holds each <canvas>'s 2D context
	// (canvas_rendering_context_2d.go).
	canvasContexts map[*html.Node]*canvasRenderingContext2D

	// urlType is the URL interface (url.go), blobType Blob (blob.go),
	// responseType Response (response.go), domMatrixReadOnlyType and
	// domMatrixType DOMMatrixReadOnly and DOMMatrix (dom_matrix_read_only.go,
	// dom_matrix.go), canvasPatternType CanvasPattern (canvas_pattern.go),
	// stylePropertyMapReadOnlyType StylePropertyMapReadOnly
	// (style_property_map_read_only.go), cssStyleValueType and
	// cssImageValueType CSSStyleValue and CSSImageValue (css_style_value.go)
	// and cssKeywordValueType CSSKeywordValue (css_keyword_value.go).
	urlType               *wrapperTypeInfo[domURL]
	blobType              *wrapperTypeInfo[blob]
	responseType          *wrapperTypeInfo[response]
	domMatrixReadOnlyType *wrapperTypeInfo[domMatrix]
	domMatrixType         *wrapperTypeInfo[domMatrix]
	canvasPatternType     *wrapperTypeInfo[canvasPattern]

	stylePropertyMapReadOnlyType *wrapperTypeInfo[computedStylePropertyMap]
	cssStyleValueType            *wrapperTypeInfo[cssStyleValue]
	cssImageValueType            *wrapperTypeInfo[cssStyleValue]
	cssKeywordValueType          *wrapperTypeInfo[cssStyleValue]

	// computedStyleMapFunction is Element's computedStyleMap
	// and computedStyleMaps the map of each element script has asked for one
	// (computed_style_property_map.go).
	computedStyleMapFunction *goja.Object
	computedStyleMaps        map[*html.Node]*goja.Object

	// popoverOperations are HTMLElement's methods of the Popover API, by
	// name (html_element_popover.go).
	popoverOperations map[string]*goja.Object

	// ranges maps each JS Range proxy (from document.createRange() or `new
	// Range()`) back to its Go-side *html.Range, the same
	// proxy-identity-to-Go-state pattern the node cache above uses (and
	// removeEventListener's raw.StrictEquals matching). Looked up by
	// Selection#addRange so it can read the boundary points
	// selectNodeContents/setStart/setEnd already wrote.
	ranges []rangeEntry

	// highlights maps each `new Highlight(...)` JS object (LOU-354,
	// dom_highlight.go) back to its Go-side []*html.Range + priority, the
	// same proxy-identity-to-Go-state pattern ranges above uses for Range
	// proxies. Looked up by CSS.highlights.set so it can read the ranges
	// the Highlight constructor recorded.
	highlights []highlightEntry

	// documentURLs has the URL of each document that was asked for its own
	// (documentURL): the page's one map (eventLoop.documentURLs) in a context
	// with an Engine.
	documentURLs map[*html.Document]urlpkg.KURL

	// locationType is the Location interface, and locations the Location of
	// the window of each document that script has asked for (locationOf).
	locationType *wrapperTypeInfo[location]
	locations    map[*html.Document]*scriptWrappable[location]
}

// rangeEntry pairs a Range JS proxy with its backing *html.Range.
type rangeEntry struct {
	proxy goja.Value
	r     *html.Range
}

// highlightEntry pairs a `new Highlight(...)` JS object with its backing
// []*html.Range and priority (LOU-354). priority is stored but never
// consulted by the paint side — no LOU-354 target test sets it (see
// dom_highlight.go's file doc comment) — kept for future-proofing per the
// ticket's checkpoint 1 spec.
type highlightEntry struct {
	obj      goja.Value
	ranges   []*html.Range
	priority int
}

func newDOMContext(vm *goja.Runtime, doc *html.Document) *domContext {
	return &domContext{
		vm:    vm,
		doc:   doc,
		cache: make(map[*html.Node]goja.Value),

		computedStyleMaps: make(map[*html.Node]*goja.Object),

		popoverOperations: make(map[string]*goja.Object),

		documentURLs: make(map[*html.Document]urlpkg.KURL),
		locations:    make(map[*html.Document]*scriptWrappable[location]),
		window:       &html.Node{TagName: "#window"},

		documentProxies: make(map[*html.Document]goja.Value),
		windowProxies:   make(map[*html.Document]goja.Value),
	}
}

// documentURL returns the URL of doc, Blink's Document::url_: the one a
// fragment navigation gave it, or the one it starts with (initialDocumentURL).
func (ctx *domContext) documentURL(doc *html.Document) urlpkg.KURL {
	if url, ok := ctx.documentURLs[doc]; ok {
		return url
	}
	url := ctx.initialDocumentURL(doc)
	ctx.documentURLs[doc] = url
	return url
}

// initialDocumentURL returns the URL doc starts with: the URL it was loaded
// from (completeAgainstPage), and about:blank for a document that has none,
// such as one made from a string (Document::SetURL, core/dom/document.cc:5068 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :4946 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; a document Blink makes with no
// URL has the blank URL).
func (ctx *domContext) initialDocumentURL(doc *html.Document) urlpkg.KURL {
	if doc != nil {
		if url := ctx.completeAgainstPage(doc.Source.URL); url.IsValid() {
			return url
		}
	}
	return urlpkg.BlankURL()
}

// completeAgainstPage returns url, one that a document of the page was loaded
// from or completed against its base URL, as an absolute URL. The result is
// invalid when url is empty, or is relative and the page has no URL. No Blink
// analog: a document there has no relative URL. Here a frame's has one when the
// page has a URL but no base URL (html.Document.BaseDir): a fetcher completes
// that, against the directory of the page.
func (ctx *domContext) completeAgainstPage(url string) urlpkg.KURL {
	if url == "" {
		return urlpkg.KURL{}
	}
	var page urlpkg.KURL
	if ctx.engine != nil && ctx.engine.page.doc != nil {
		page = urlpkg.NewKURL(ctx.engine.page.doc.Source.URL)
	}
	return urlpkg.NewKURLWithBase(page, url)
}

// baseURL mirrors Document::BaseURL (core/dom/document.cc:5210 @ feb46ee8,
// :5088 @ a9f50e52): the URL a relative URL of script is completed against.
// html.Document.BaseDir holds it when the document was loaded from a URL or
// has a <base>, relative to the page's directory for a frame in a page that
// has none (completeAgainstPage); a document loaded from a directory of the
// file system has none there, and then the document's URL is the fallback base
// URL (Document::FallbackBaseURL, :5157, :5035). For an about: document in a
// frame, which has the base URL of the document that asked for it, that is the
// page's URL.
func (ctx *domContext) baseURL() urlpkg.KURL { return ctx.documentBaseURL(ctx.doc) }

// documentBaseURL is baseURL for doc, another document the script reaches
// (a frame's) or, when nil, the script's own.
func (ctx *domContext) documentBaseURL(doc *html.Document) urlpkg.KURL {
	if doc == nil {
		doc = ctx.doc
	}
	if doc != nil {
		base := doc.BaseDir
		if base != "" && !urlpkg.IsAbsoluteURL(base) {
			// A directory, kept without its slash (urlpkg.ResolveBaseDir).
			base = urlpkg.CompleteURL(".", base)
		}
		if url := ctx.completeAgainstPage(base); url.IsValid() {
			return url
		}
		if urlpkg.ProtocolIs(doc.Source.URL, "about") && ctx.engine != nil {
			return ctx.documentURL(ctx.engine.page.doc)
		}
	}
	return ctx.documentURL(doc)
}

// htmlSpaces are the HTML space characters (IsHTMLSpace,
// core/html/parser/html_parser_idioms.h:91 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const htmlSpaces = " \t\n\f\r"

// urlAttribute mirrors Element::GetURLAttribute (core/dom/element.cc:12001 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :11480 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), what a `[Reflect, URL]`
// attribute reads: the content attribute without its leading and trailing
// HTML spaces, completed against the base URL of the element's document, or
// as it is when that is no valid URL. An absent attribute is a null string,
// which Document::CompleteURLWithOverride completes to the null URL
// (core/dom/document.cc:7792 @ feb46ee8, :7564 @ a9f50e52), so it reads "".
func (e *elementAccessor) urlAttribute(name string) string {
	value, ok := e.node.GetAttribute(name)
	if !ok {
		return ""
	}
	stripped := strings.Trim(value, htmlSpaces)
	if url := urlpkg.NewKURLWithBase(e.ctx.documentBaseURL(e.node.GetDocument()), stripped); url.IsValid() {
		return url.GetString()
	}
	return stripped
}

// registerDocument sets up the global `document` object on the goja runtime.
func registerDocument(vm *goja.Runtime, doc *html.Document, bindings *jsbinding.Ctx) *domContext {
	ctx := newDOMContext(vm, doc)
	ctx.bindings = bindings
	bindings.Environment().(*bindingsEnv).ctx = ctx
	ctx.registerPopoverOperations()

	docObj := vm.NewObject()
	registerDocumentNodeMethods(ctx, docObj, doc)

	// EventTarget's operations as globals on the window, which is the global
	// object. louis14 renders once, with no user interaction: the events that
	// fire are the engine's own and script's.
	for _, op := range eventTargetOperations {
		vm.Set(op.name, op.function(ctx, ctx.window))
	}

	// document.readyState (setReadyState).
	docObj.Set("readyState", readyStateLoading)

	// Phase 2: querySelector/querySelectorAll on document
	registerQuerySelectors(ctx, docObj, doc.Root)

	// Phase 4: document.body, document.head, document.documentElement
	registerDocumentProperties(ctx, docObj, doc)

	// document.timeline (LOU-432).
	registerDocumentTimeline(vm, docObj, doc)
	// document.getAnimations() (dom_animation.go).
	registerDocumentGetAnimations(ctx, docObj, doc)
	registerDocumentFonts(ctx, docObj)

	// document.createRange / new Range() / getSelection() / activeElement /
	// execCommand("selectAll") (LOU-344, LOU-354). bodyNode is recomputed
	// via findBodyNode since registerDocumentProperties doesn't expose its
	// own lookup result.
	bodyNode := findBodyNode(doc.Root)
	registerSelectionAPI(ctx, docObj, bodyNode)

	// window.location / document.location (LOU-349).
	registerLocationAPI(ctx, docObj)

	// window.CSS.highlights / new Highlight() (LOU-354).
	registerHighlightAPI(ctx)

	// document.styleSheets CSSOM rule mutation (LOU-351).
	registerStyleSheetsAPI(ctx, docObj)

	vm.Set("document", docObj)
	// So that a Node argument can be the document (unwrapNodeOrDocument).
	ctx.documentProxies[doc] = docObj
	registerCustomElements(ctx)

	// HTML5 named access: elements with an id attribute are exposed as
	// globals on the window object (e.g., <div id="flex"> → window.flex).
	registerNamedElements(ctx, doc.Root)

	// getComputedStyle returns a live CSSStyleDeclaration proxy backed by
	// the layout snapshot (node→computed style + node→principal Box). For
	// layout-dependent properties (width, height, margin-*, padding-*,
	// border-*-width), the used value is read from the Box and formatted
	// as "Npx". Everything else falls back to the cascade Properties map.
	vm.Set("getComputedStyle", func(call goja.FunctionCall) goja.Value {
		var node *html.Node
		if len(call.Arguments) > 0 {
			node = ctx.unwrapNode(call.Arguments[0])
		}
		return vm.NewDynamicObject(&computedStyleAccessor{vm: vm, ctx: ctx, node: node})
	})

	// forceLayout: WPT tests call this as a layout-flush idiom. No-op for us.
	vm.Set("forceLayout", func(call goja.FunctionCall) goja.Value {
		return goja.Undefined()
	})

	return ctx
}

// registerDocumentNodeMethods installs the Document lookup and node
// factory methods shared by the top-level document and nested
// (contentDocument) documents: getElementById / getElementsByTagName /
// getElementsByClassName and createElement / createElementNS /
// createTextNode / createDocumentFragment / createEvent (core/dom/document.idl @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the operations of
// EventTarget.
func registerDocumentNodeMethods(ctx *domContext, docObj *goja.Object, doc *html.Document) {
	vm := ctx.vm
	for _, op := range eventTargetOperations {
		docObj.Set(op.name, op.function(ctx, doc.Root))
	}
	docObj.Set("getElementById", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return goja.Null()
		}
		id := call.Arguments[0].String()
		node := doc.TreeScope().GetElementByID(id)
		if node == nil {
			return goja.Null()
		}
		return ctx.elementProxy(node)
	})
	docObj.Set("getElementsByTagName", func(call goja.FunctionCall) goja.Value {
		return ctx.getElementsByTagName(call, doc.Root)
	})
	docObj.Set("getElementsByClassName", func(call goja.FunctionCall) goja.Value {
		return ctx.getElementsByClassName(call, doc.Root)
	})

	docObj.Set("createEvent", newFunction(vm, "createEvent", 1, ctx.createEvent))

	// nodeProxy is what a factory method returns for node, which it has made.
	nodeProxy := func(node *html.Node) goja.Value {
		node.SetNodeDocument(doc.Root)
		return ctx.elementProxy(node)
	}
	newElement := func(tag string) goja.Value {
		tag = strings.ToLower(tag)
		if doc == ctx.doc {
			if element := ctx.customElements.createElement(tag); element != nil {
				return element
			}
		}
		return nodeProxy(newElementNode(tag))
	}
	docObj.Set("createElement", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			panic(vm.NewTypeError("Failed to execute 'createElement' on 'Document': 1 argument required"))
		}
		return newElement(call.Arguments[0].String())
	})
	// createElementNS(namespaceURI, qualifiedName): the element takes the
	// namespace (Document::createElementNS, core/dom/document.cc @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a script-built SVG
	// element is styled as a parsed one is. A qualified name "p:l" gives the
	// prefix p and local name l, and the namespace must suit them
	// (Document::CreateQualifiedName, document.cc:1462 @ a9f50e52, :1556 @
	// feb46ee8). The local name is
	// lowercased, element identity in the renderer being by lowercase tag
	// name (matching the tokenizer); the prefix keeps its case, which the
	// reserved prefixes are told apart by.
	docObj.Set("createElementNS", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("Failed to execute 'createElementNS' on 'Document': 2 arguments required"))
		}
		ns := nullableString(call.Arguments[0])
		qname := call.Arguments[1].String()
		prefix, local := html.SplitQualifiedName(qname)
		if !html.HasValidNamespaceForElements(prefix, local, ns) {
			ctx.throwNamedError("NamespaceError", "Failed to execute 'createElementNS' on 'Document': The namespace URI provided ('"+ns+"') is not valid for the qualified name provided ('"+qname+"').")
		}
		local = strings.ToLower(local)
		if ns == html.XHTMLNamespaceURI {
			element := newElement(local)
			if prefix != "" {
				ctx.unwrapNode(element).SetPrefix(prefix)
			}
			return element
		}
		el := newElementNode(local)
		el.SetNamespaceURI(ns)
		el.SetPrefix(prefix)
		return nodeProxy(el)
	})
	docObj.Set("createTextNode", func(call goja.FunctionCall) goja.Value {
		text := ""
		if len(call.Arguments) > 0 {
			text = call.Arguments[0].String()
		}
		return nodeProxy(&html.Node{Type: html.TextNode, Text: text})
	})
	// Document::createDocumentFragment (core/dom/document.cc:1571 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	docObj.Set("createDocumentFragment", func(call goja.FunctionCall) goja.Value {
		return nodeProxy(&html.Node{Type: html.DocumentFragmentNode})
	})
	// Document::importNode (core/dom/document.cc:1678-1718 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a clone, every node being of
	// this document here. The overload with an ImportNodeOptions, behind the
	// ScopedCustomElementRegistry flag, is not ported.
	docObj.Set("importNode", func(call goja.FunctionCall) goja.Value {
		node := ctx.unwrapNode(call.Argument(0))
		if node == nil {
			panic(vm.NewTypeError("Failed to execute 'importNode' on 'Document': parameter 1 is not of type 'Node'."))
		}
		return ctx.cloneNode(node, doc.Root, call.Argument(1).ToBoolean(),
			"The node provided is a shadow root, which may not be imported.")
	})
}

// cloneNode is what cloneNode and importNode return for node, a shadow root
// throwing a NotSupportedError with shadowRootMessage. The clone is of the
// document with the root node document.
func (ctx *domContext) cloneNode(node, document *html.Node, deep bool, shadowRootMessage string) goja.Value {
	if node.IsShadowRoot() {
		ctx.throwNamedError("NotSupportedError", shadowRootMessage)
	}
	clone := node.CloneNode(deep)
	clone.SetNodeDocument(document)
	ctx.parseEventHandlerAttributes(clone)
	if ctx.engine != nil {
		ctx.engine.updateImagesFromElements(ctx, clone)
	}
	ctx.customElements.upgradeClone(clone)
	return ctx.elementProxy(clone)
}

// registerNamedElements walks the DOM tree and registers elements with id
// attributes as global variables, implementing HTML5 named access on Window.
func registerNamedElements(ctx *domContext, root *html.Node) {
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if id, ok := n.Attributes["id"]; ok && id != "" {
				// Only set if not already defined (don't shadow builtins like "document")
				if existing := ctx.vm.Get(id); existing == nil || goja.IsUndefined(existing) {
					ctx.vm.Set(id, ctx.elementProxy(n))
				}
			}
		}
		for _, child := range n.Children {
			walk(child)
		}
	}
	walk(root)
}

// getElementsByTagName is the elements below root with the qualified name that
// is the call's first argument, in any case.
func (ctx *domContext) getElementsByTagName(call goja.FunctionCall, root *html.Node) goja.Value {
	if len(call.Arguments) == 0 {
		return ctx.elementArray(nil)
	}
	name := call.Arguments[0].String()
	return ctx.descendantsArray(root, func(node *html.Node) bool {
		return strings.EqualFold(node.QualifiedName(), name)
	})
}

// getElementsByClassName is ContainerNode::getElementsByClassName
// (core/dom/container_node.cc:1806 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the elements below root that have
// every class named in the call's first argument, and none where it names none
// (ClassCollection, core/dom/class_collection.cc:42, ElementMatches,
// class_collection.h:66 @ that SHA). Where root's document is in quirks mode
// ASCII case does not count.
func (ctx *domContext) getElementsByClassName(call goja.FunctionCall, root *html.Node) goja.Value {
	if len(call.Arguments) == 0 {
		return ctx.elementArray(nil)
	}
	quirks := root.GetDocument().InQuirksMode()
	split := func(names string) []string {
		if quirks {
			names = asciiLower(names)
		}
		return html.SpaceSplitString(names)
	}
	wanted := split(call.Arguments[0].String())
	if len(wanted) == 0 {
		return ctx.elementArray(nil)
	}
	return ctx.descendantsArray(root, func(node *html.Node) bool {
		has := split(node.Attributes["class"])
		return !slices.ContainsFunc(wanted, func(name string) bool { return !slices.Contains(has, name) })
	})
}

// descendantsArray creates a JS array of the elements below root that match.
func (ctx *domContext) descendantsArray(root *html.Node, match func(*html.Node) bool) goja.Value {
	var nodes []*html.Node
	walkTree(root, func(node *html.Node) bool {
		if node != root && match(node) {
			nodes = append(nodes, node)
		}
		return false
	})
	return ctx.elementArray(nodes)
}

// elementArray creates a JS array of Element proxies.
func (ctx *domContext) elementArray(nodes []*html.Node) goja.Value {
	arr := ctx.vm.NewArray()
	for i, n := range nodes {
		arr.Set(strconv.Itoa(i), ctx.elementProxy(n))
	}
	arr.Set("length", len(nodes))
	return arr
}

// elementProxy creates (or retrieves from cache) a JS DynamicObject wrapping an html.Node.
func (ctx *domContext) elementProxy(node *html.Node) goja.Value {
	if v, ok := ctx.cache[node]; ok {
		return v
	}
	v := ctx.vm.NewDynamicObject(&elementAccessor{ctx: ctx, node: node})
	ctx.cache[node] = v
	return v
}

// documentProxy builds a document-like JS object for the given *html.Document.
// It shares the same cache and vm as the outer domContext, so nodes created
// through this proxy (e.g. createTextNode) are discoverable by unwrapNode in
// the outer context — enabling cross-document DOM operations like appendChild.
func (ctx *domContext) documentProxy(doc *html.Document) goja.Value {
	// [SameObject]-style identity: contentDocument and
	// contentWindow.document return the same object for one document.
	if v, ok := ctx.documentProxies[doc]; ok {
		return v
	}
	vm := ctx.vm
	docObj := vm.NewObject()
	registerDocumentNodeMethods(ctx, docObj, doc)
	// querySelector/querySelectorAll on the nested document root
	registerQuerySelectors(ctx, docObj, doc.Root)
	// body, head, documentElement properties
	registerDocumentProperties(ctx, docObj, doc)
	registerDocumentLocation(ctx, docObj, doc)
	ctx.documentProxies[doc] = docObj
	return docObj
}

// windowProxy returns the window of doc: the global object for the document
// script runs in, and for any other of the page (a frame's contentWindow,
// parent, top) a window-like object (registerWindowProxy). That is an object
// of this script context over the other document: the globals of the other
// document's own scripts (eventLoop.loadChildFrame) are not on it. A frame has
// one window, whichever document it shows: that of a document another has
// replaced is the window of the other.
func (ctx *domContext) windowProxy(doc *html.Document) goja.Value {
	if ctx.engine != nil {
		doc = ctx.engine.currentDocument(doc)
	}
	if doc == ctx.doc {
		return ctx.vm.GlobalObject()
	}
	if v, ok := ctx.windowProxies[doc]; ok {
		return v
	}
	win := ctx.vm.NewObject()
	registerWindowProxy(ctx, win, doc)
	return win
}

// unwrapNode extracts the *html.Node from a goja value that wraps an
// elementAccessor. A document is not one: see unwrapNodeOrDocument.
func (ctx *domContext) unwrapNode(val goja.Value) *html.Node {
	if val == nil || goja.IsNull(val) || goja.IsUndefined(val) {
		return nil
	}
	// Look through the cache for a match
	obj := val.ToObject(ctx.vm)
	for node, cached := range ctx.cache {
		if cached.SameAs(obj) {
			if isEventTargetStandIn(node) {
				return nil
			}
			return node
		}
	}
	return nil
}

// elementAccessor implements goja.DynamicObject to intercept property access
// on DOM element proxies.
type elementAccessor struct {
	ctx  *domContext
	node *html.Node
	// dataset is the element's blink::DatasetDOMStringMap once script has
	// asked for it (datasetMap; blink::NodeRareData::Dataset).
	dataset goja.Value
	// transform is the element's SVGAnimatedTransformList once script has
	// asked for it (transformList).
	transform goja.Value
	// classList is the element's blink::DOMTokenList once script has asked
	// for it (classListWrapper).
	classList *domTokenList
	// expandos are the properties script has added to the wrapper.
	expandos map[string]goja.Value
	// expandoKeys are the keys of expandos in the order they were added.
	expandoKeys []string
}

func (e *elementAccessor) Get(key string) goja.Value {
	if v, ok := e.expandos[key]; ok {
		return v
	}
	if e.classHasMember(key) {
		return nil // the lookup goes on to the prototype
	}
	return e.builtInMember(key)
}

// builtInMember returns the member key of the node's interfaces, nil when
// they have none of that name: the lookup goes on to the prototype.
func (e *elementAccessor) builtInMember(key string) goja.Value {
	vm := e.ctx.vm

	if e.lacksMember(key) {
		return nil
	}

	if e.node.IsHTMLCanvasElement() {
		if v, ok := e.canvasGet(key); ok {
			return v
		}
	}
	if e.isHTMLElement("img") {
		if v, ok := e.imageGet(key); ok {
			return v
		}
	}
	if v, ok := e.shadowGet(key); ok {
		return v
	}

	switch key {
	case "__node__":
		// Internal: used by unwrapNode as a fallback identifier
		return vm.ToValue(true)
	case "sheet":
		// LinkStyle.sheet (HTMLStyleElement, HTMLLinkElement).
		if e.node.TagName == "style" || e.node.TagName == "link" {
			return e.ctx.ownedStyleSheet(e.node)
		}
	case "media":
		// HTMLStyleElement.media / HTMLLinkElement.media /
		// HTMLSourceElement.media reflect the media content attribute
		// (`[CEReactions, Reflect] attribute DOMString media`,
		// core/html/html_style_element.idl, html_link_element.idl,
		// html_source_element.idl @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if e.reflectsMedia() {
			media, _ := e.node.GetAttribute("media")
			return vm.ToValue(media)
		}
	case "addEventListener", "removeEventListener", "dispatchEvent":
		for _, op := range eventTargetOperations {
			if op.name == key {
				return op.function(e.ctx, e.node)
			}
		}
	case "nodeType":
		switch e.node.Type {
		case html.TextNode:
			return vm.ToValue(3) // Node.TEXT_NODE
		case html.DocumentFragmentNode, html.ShadowRootNode:
			return vm.ToValue(11) // Node.DOCUMENT_FRAGMENT_NODE
		}
		return vm.ToValue(1) // Node.ELEMENT_NODE
	case "nodeName":
		switch e.node.Type {
		case html.TextNode:
			return vm.ToValue("#text")
		case html.DocumentFragmentNode, html.ShadowRootNode:
			return vm.ToValue("#document-fragment")
		}
		return vm.ToValue(elementNodeName(e.node))
	case "nodeValue":
		if e.node.Type == html.TextNode {
			return vm.ToValue(e.node.Text)
		}
		return goja.Null()
	case "tagName":
		if e.node.Type != html.ElementNode {
			return goja.Undefined()
		}
		return vm.ToValue(elementNodeName(e.node))
	case "localName":
		if e.node.Type != html.ElementNode {
			return goja.Undefined()
		}
		return vm.ToValue(e.node.AdjustedLocalName())
	case "id":
		id, _ := e.node.GetAttribute("id")
		return vm.ToValue(id)
	case "className":
		cls, _ := e.node.GetAttribute("class")
		return vm.ToValue(cls)
	case "textContent":
		return vm.ToValue(getTextContent(e.node))
	case "innerText":
		// HTML Standard innerText (https://html.spec.whatwg.org/#the-innertext-idl-attribute)
		// is CSS-aware (collapses whitespace per CSS rendering, skips
		// display:none subtrees, etc.). For the assignment side that WPT
		// reftests rely on the simple form ("td.innerText = 'X'"),
		// behaving like textContent is observably correct: both replace
		// children with a single text node. The read side falls back to
		// the textContent serialization, which is close enough for the
		// reftests we currently care about; a CSS-aware implementation
		// can land later when a test demands it.
		return vm.ToValue(getTextContent(e.node))
	case "src":
		return vm.ToValue(e.urlAttribute("src"))
	case "poster":
		// HTMLVideoElement.poster reflects the poster content attribute
		// ([Reflect, URL] in core/html/media/html_video_element.idl @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); like src here, the
		// value is returned uncompleted.
		if e.node.TagName != "video" {
			return goja.Undefined()
		}
		poster, _ := e.node.GetAttribute("poster")
		return vm.ToValue(poster)
	case "type":
		// HTMLInputElement.type / HTMLButtonElement.type IDL attribute
		// reflects the `type` content attribute. For <input>, an invalid or
		// missing keyword is normalized to "text" per HTML "the input element"
		// spec (html.InputTypeName); for <button> the missing default is
		// "submit".
		switch e.node.TagName {
		case "input":
			return vm.ToValue(html.InputTypeName(e.node))
		case "button":
			typeAttr, _ := e.node.GetAttribute("type")
			switch typeAttr = strings.ToLower(strings.TrimSpace(typeAttr)); typeAttr {
			case "submit", "reset", "button", "menu":
				return vm.ToValue(typeAttr)
			}
			return vm.ToValue("submit")
		case "source":
			return vm.ToValue(e.node.Attributes["type"])
		}
		return vm.ToValue("")
	case "tabIndex":
		if e.hasInterfaceMember(key) {
			return vm.ToValue(html.TabIndex(e.node))
		}
	case "contentEditable":
		if e.hasInterfaceMember(key) {
			return vm.ToValue(html.ContentEditable(e.node))
		}
	case "hidden":
		if e.hasInterfaceMember(key) {
			return e.hidden()
		}
	case "controls", "disabled", "inert", "open":
		// Reflected boolean attributes of the interfaces that have them
		// (interfaceMember).
		if e.hasInterfaceMember(key) {
			_, has := e.node.GetAttribute(key)
			return vm.ToValue(has)
		}
	case "checked", "defaultChecked", "indeterminate":
		// HTMLInputElement's (core/html/forms/html_input_element.idl:36-37,
		// :52 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if !e.isHTMLElement("input") {
			return nil
		}
		switch key {
		case "checked":
			return vm.ToValue(e.node.Checked())
		case "defaultChecked":
			_, has := e.node.GetAttribute("checked")
			return vm.ToValue(has)
		}
		return vm.ToValue(e.node.Indeterminate())
	case "value":
		// HTMLInputElement.value / HTMLTextAreaElement.value IDL attribute.
		// For <input>, returns the `value` content attribute (default ""
		// before user interaction). For <textarea>, returns the current
		// text content (which is the default value before any user input).
		// Mirrors Blink core/html/forms/html_input_element.cc::value @
		// 4883d11fef4a.
		switch e.node.TagName {
		case "input":
			v, _ := e.node.GetAttribute("value")
			return vm.ToValue(v)
		case "textarea":
			return vm.ToValue(getTextContent(e.node))
		}
		return vm.ToValue("")
	case "dir":
		// HTMLElement.dir IDL attribute (HTML §3.2.6) reflects the
		// "dir" content attribute, restricted to the canonical keyword
		// set {ltr, rtl, auto} — any other authored value is exposed
		// as the empty string. Mirrors Blink's HTMLElement::dir()
		// (third_party/blink/renderer/core/html/html_element.cc @
		// 4883d11fef4a).
		dirAttr, _ := e.node.GetAttribute("dir")
		switch strings.ToLower(strings.TrimSpace(dirAttr)) {
		case "ltr", "rtl", "auto":
			return vm.ToValue(strings.ToLower(strings.TrimSpace(dirAttr)))
		default:
			return vm.ToValue("")
		}
	case "data":
		// CharacterData.data: returns the text content of a Text node.
		if e.node.Type == html.TextNode {
			return vm.ToValue(e.node.Text)
		}
		return goja.Undefined()
	case "length":
		// CharacterData.length, in UTF-16 code units.
		if e.node.Type == html.TextNode {
			return vm.ToValue(lengthOfContents(e.node))
		}
	case "splitText", "substringData", "appendData", "insertData", "deleteData", "replaceData":
		if e.node.Type == html.TextNode {
			return e.ctx.characterDataMethod(e.node, key)
		}
	case "getAttribute":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				return goja.Null()
			}
			val, ok := e.node.GetAttribute(call.Arguments[0].String())
			if !ok {
				return goja.Null()
			}
			return vm.ToValue(val)
		})
	case "setAttribute":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) < 2 {
				return goja.Undefined()
			}
			e.setAttribute(call.Arguments[0].String(), call.Arguments[1].String())
			return goja.Undefined()
		})
	case "hasAttribute":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				return vm.ToValue(false)
			}
			_, ok := e.node.GetAttribute(call.Arguments[0].String())
			return vm.ToValue(ok)
		})
	case "removeAttribute":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				return goja.Undefined()
			}
			e.removeAttribute(call.Arguments[0].String())
			return goja.Undefined()
		})
	case "getAttributeNS", "setAttributeNS", "hasAttributeNS", "removeAttributeNS":
		return vm.ToValue(e.attributeNSMethod(key))
	case "children":
		var elChildren []*html.Node
		for _, child := range e.node.Children {
			if child.Type == html.ElementNode {
				elChildren = append(elChildren, child)
			}
		}
		return e.ctx.elementArray(elChildren)
	case "childNodes":
		return e.ctx.elementArray(e.node.Children)
	case "parentElement":
		if e.node.Parent != nil && e.node.Parent.Type == html.ElementNode &&
			e.node.Parent.TagName != "document" {
			return e.ctx.elementProxy(e.node.Parent)
		}
		return goja.Null()
	case "parentNode":
		if e.node.Parent != nil {
			if e.node.Parent.TagName == "document" {
				// Return the document object itself? For simplicity, return null
				return goja.Null()
			}
			return e.ctx.elementProxy(e.node.Parent)
		}
		return goja.Null()
	case "style":
		return newStyleProxy(vm, e.node)
	case "dataset":
		if e.node.Type != html.ElementNode {
			return goja.Undefined()
		}
		return e.datasetMap()
	case "computedStyleMap":
		if e.node.Type != html.ElementNode {
			return goja.Undefined()
		}
		return e.ctx.computedStyleMapFunction
	case "transform":
		if !hasSVGTransformAttribute(e.node) {
			return goja.Undefined()
		}
		return e.transformList()

	// Mutation methods (Phase 1)
	case "appendChild":
		return vm.ToValue(e.appendChildFn())
	case "removeChild":
		return vm.ToValue(e.removeChildFn())
	case "insertBefore":
		return vm.ToValue(e.insertBeforeFn())
	case "currentSrc":
		if e.isHTMLElement("img") && e.ctx.engine != nil {
			return vm.ToValue(e.ctx.engine.currentSrc(e.ctx, e.node))
		}
	case "crossOrigin":
		if e.hasInterfaceMember(key) {
			return crossOriginIDLValue(vm, e.node.CrossOriginAttribute())
		}
	case "popover":
		if e.hasInterfaceMember(key) {
			if state := popoverTypeFromAttribute(e.node); state != html.PopoverNone {
				return vm.ToValue(string(state))
			}
			return goja.Null()
		}
	case "onload", "onerror", "onbeforetoggle", "ontoggle":
		if e.hasInterfaceMember(key) {
			return e.ctx.eventHandler(e.node, key)
		}
	case "showPopover", "hidePopover", "togglePopover":
		if e.hasInterfaceMember(key) {
			return e.ctx.popoverOperations[key]
		}
	case "name", "content", "srcset", "sizes", "href", "width", "height", "align", "frameBorder", "srcdoc":
		// HTMLTemplateElement::content (html_template_element.idl).
		if key == "content" && e.isHTMLElement("template") {
			return e.ctx.elementProxy(e.node.TemplateContent())
		}
		if key == "href" && e.isHTMLElement("base") {
			// A <base> in no document is in a tree a custom element's
			// constructor made, in the script's document
			// (V8HTMLConstructor::HtmlConstructor, bindings/core/v8/
			// v8_html_constructor.cc:129 @
			// feb46ee808abee961e9321277b70b55697d3f8ad, :134 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			return vm.ToValue(e.node.BaseHref(e.ctx.documentOf(e.node)))
		}
		// Reflected attributes of the interfaces that have them
		// (interfaceMember).
		if e.hasInterfaceMember(key) {
			return vm.ToValue(e.node.Attributes[asciiLower(key)])
		}
	case "innerHTML":
		return vm.ToValue(e.node.Serialize())
	case "outerHTML":
		return vm.ToValue(e.node.SerializeOuter())

	// Traversal (Phase 4)
	case "firstChild":
		return e.firstChild()
	case "lastChild":
		return e.lastChild()
	case "firstElementChild":
		return e.firstElementChild()
	case "lastElementChild":
		return e.lastElementChild()
	case "nextSibling":
		return e.nextSibling()
	case "previousSibling":
		return e.previousSibling()
	case "nextElementSibling":
		return e.nextElementSibling()
	case "previousElementSibling":
		return e.previousElementSibling()
	case "childElementCount":
		count := 0
		for _, c := range e.node.Children {
			if c.Type == html.ElementNode {
				count++
			}
		}
		return vm.ToValue(count)

	// Selectors (Phase 2)
	case "querySelector":
		return vm.ToValue(querySelectorFn(e.ctx, e.node))
	case "querySelectorAll":
		return vm.ToValue(querySelectorAllFn(e.ctx, e.node))
	case "matches":
		return vm.ToValue(matchesFn(e.ctx, e.node))
	case "closest":
		return vm.ToValue(closestFn(e.ctx, e.node))

	// classList (Phase 3)
	case "classList":
		return e.classListWrapper()

	// Convenience methods (Phase 3)
	case "remove":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			e.ctx.removeNode(e.node)
			return goja.Undefined()
		})
	case "append":
		return vm.ToValue(e.appendFn())
	case "prepend":
		return vm.ToValue(e.prependFn())
	case "before":
		return vm.ToValue(e.beforeFn())
	case "after":
		return vm.ToValue(e.afterFn())
	case "replaceChild":
		return vm.ToValue(e.replaceChildFn())
	case "replaceWith":
		return vm.ToValue(e.replaceWithFn())
	case "replaceChildren":
		return vm.ToValue(e.replaceChildrenFn())

	// Phase 4
	case "cloneNode":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			// Node::cloneNode (core/dom/node.cc:1355-1358 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			return e.ctx.cloneNode(e.node, e.node.NodeDocument(), call.Argument(0).ToBoolean(), "ShadowRoot nodes are not clonable.")
		})
	case "contains":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			// `boolean contains(Node? other)` (core/dom/node.idl:71 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			other := e.ctx.nodeArgument("contains", call.Arguments, 0, true)
			return vm.ToValue(other != nil && e.node.Contains(other))
		})
	case "hasChildNodes":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			return vm.ToValue(len(e.node.Children) > 0)
		})

	case "getElementsByTagName":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			return e.ctx.getElementsByTagName(call, e.node)
		})
	case "getElementsByClassName":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			return e.ctx.getElementsByClassName(call, e.node)
		})

	case "contentDocument":
		// HTMLIFrameElement/HTMLObjectElement.contentDocument: return a
		// document-like proxy for the nested document if one was retained
		// during layout. This allows cross-document DOM access (e.g.
		// bidi-dynamic-iframe-001 pattern).
		if doc := e.contentFrameDocument(); doc != nil {
			return e.ctx.documentProxy(doc)
		}
		return goja.Null()
	case "contentWindow":
		// HTMLFrameOwnerElement::contentWindow (core/html/
		// html_frame_owner_element.cc:402 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; html_iframe_element.idl:37,
		// html_object_element.idl:41): the content frame's window, or null
		// without a content frame. louis14 models the window only as the
		// holder of its document.
		if doc := e.contentFrameDocument(); doc != nil {
			return e.ctx.windowProxy(doc)
		}
		return goja.Null()
	case "getBoundingClientRect":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			// Returns a DOMRect-like object. We don't have layout info here,
			// so return zeros. Tests that call this to force layout (e.g. to
			// flush style changes before reading dimensions) still work correctly
			// because the two-pass render re-runs layout after JS mutations.
			return newDOMRect(vm, 0, 0, 0, 0)
		})
	case "getClientRects":
		return vm.ToValue(e.getClientRectsFn())

	case "scrollLeft", "scrollTop":
		// Element.scrollLeft / scrollTop getters (Element::scrollLeft,
		// dom/element.cc:2724-2760 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
		// the offset as clamped by an up-to-date layout — the viewport's
		// (window.scrollX / scrollY) for the scrolling element. With no
		// layout updater the requested offset reads back as stored.
		var offset html.ScrollOffset
		if document := e.scrollingElementDocument(); document != nil {
			offset = e.ctx.viewportScrollOffset(document)
		} else {
			offset = e.ctx.scrollOffset(e.node)
		}
		if key == "scrollLeft" {
			return vm.ToValue(offset.X)
		}
		return vm.ToValue(offset.Y)

	case "scrollWidth", "scrollHeight":
		// Element.scrollWidth / scrollHeight for the scrolling element: the
		// layout viewport's contents size (Element::scrollWidth,
		// dom/element.cc:2926-2972 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, ScrollableArea::
		// ContentsSize: the pixel-snapped overflow rect). Other elements'
		// (LayoutBox::ScrollWidth) are not modelled and read as undefined.
		document := e.scrollingElementDocument()
		if document == nil {
			return goja.Undefined()
		}
		box, ok := e.ctx.layoutBoxForScrolling(document)
		if !ok {
			return vm.ToValue(0)
		}
		if key == "scrollWidth" {
			return vm.ToValue(math.Round(box.ScrollSize.Width))
		}
		return vm.ToValue(math.Round(box.ScrollSize.Height))

	case "scroll", "scrollTo", "scrollBy":
		// Element.scrollTo(x, y) and scrollTo(options) (Element::scrollTo,
		// dom/element.cc:3011-3046 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the two-number
		// overload is scrollTo({left: x, top: y}); an option left out
		// keeps that axis. scroll is the same method, and scrollBy takes
		// the distance to scroll (core/dom/element.idl:156-161, same SHA).
		// Blink returns a promise; louis14 scrolls synchronously and
		// returns undefined.
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			left, top := scrollToOptionsArguments(vm, "Element", key, call)
			if key == "scrollBy" {
				e.scrollLayoutBoxBy(left, top)
			} else {
				e.scrollLayoutBoxTo(left, top)
			}
			return goja.Undefined()
		})

	case "scrollIntoView":
		// Returns undefined where Blink returns a promise, as scrollTo.
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			e.scrollIntoView(scrollIntoViewArgument(vm, call.Argument(0)))
			return goja.Undefined()
		})

	case "scrollIntoViewIfNeeded":
		// scrollIntoViewIfNeeded(optional boolean centerIfNeeded = true)
		// (core/dom/element.idl:173 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			center := call.Argument(0)
			e.scrollIntoViewIfNeeded(goja.IsUndefined(center) || center.ToBoolean())
			return goja.Undefined()
		})

	case "offsetParent", "offsetTop", "offsetLeft", "offsetWidth", "offsetHeight":
		// HTMLElement attributes (html_element.idl): undefined on SVG and
		// MathML elements.
		if e.node.NamespaceURI() != html.XHTMLNamespaceURI {
			return goja.Undefined()
		}
		if key != "offsetParent" {
			return vm.ToValue(e.offsetInt(key))
		}
		if p := e.offsetParentNode(); p != nil {
			return e.ctx.elementProxy(p)
		}
		return goja.Null()

	case "clientLeft", "clientTop", "clientWidth", "clientHeight":
		if e.node.Type != html.ElementNode {
			return goja.Undefined()
		}
		return vm.ToValue(e.clientInt(key))

	case "focus":
		// HTMLElement.focus(): make this element the document's focused
		// element. Mirrors Blink's Element::Focus → Document::SetFocusedElement
		// (third_party/blink/renderer/core/dom/element.cc Focus(), then
		// document.cc SetFocusedElement). Selectors 4 §9.4: focus on a
		// descendant flips :focus-within true on all ancestors via the bit
		// chain SetFocusedElement maintains. focusElement refuses an element
		// that is not focusable, as Blink does.
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if e.ctx.doc != nil {
				// FocusOptions.focusVisible (core/dom/focus_options.idl @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
				suppressFocusVisible, preventScroll := false, false
				if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
					options := arg.ToObject(vm)
					if v := options.Get("focusVisible"); v != nil && !goja.IsUndefined(v) && !v.ToBoolean() {
						suppressFocusVisible = true
					}
					v := options.Get("preventScroll")
					preventScroll = v != nil && v.ToBoolean()
				}
				e.ctx.focusElement(e.node, suppressFocusVisible, preventScroll)
			}
			return goja.Undefined()
		})
	case "select":
		// HTMLInputElement.select() and HTMLTextAreaElement.select()
		// (html_input_element.idl:88, html_text_area_element.idl:57 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), both
		// TextControlElement::select.
		if !hasSelectMethod(e.node) {
			return goja.Undefined()
		}
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if e.ctx.doc != nil {
				e.ctx.doc.SelectTextControl(e.node)
			}
			return goja.Undefined()
		})
	case "blur":
		// HTMLElement.blur(): clear focus if this element is currently focused.
		// Mirrors Blink's Element::blur → Document::SetFocusedElement(nullptr).
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if e.ctx.doc != nil && e.ctx.doc.FocusedElement == e.node {
				e.ctx.doc.SetFocusedElement(nil)
			}
			return goja.Undefined()
		})

	case "getAnimations":
		// Element.getAnimations(): update style, then the animations
		// targeting the element in composite order. Mirrors Blink
		// Element::getAnimations (core/dom/element.cc:774-813 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return vm.ToValue(func(goja.FunctionCall) goja.Value {
			e.ctx.updateStyleAndLayoutTree()
			return e.ctx.animationArray(e.node.GetAnimations())
		})

	case "animate":
		// Element.animate(keyframes, options) — Web Animations API
		// (https://drafts.csswg.org/web-animations-1/#dom-animatable-animate).
		// Mirrors Blink ElementAnimation::animate (ElementAnimation::animate in
		// third_party/blink/renderer/core/animation/element_animation.cc) at
		// SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		//
		// These animations are not attached to document.timeline: the
		// returned Animation object is used exclusively via .pause() + .currentTime
		// assignment to "freeze" the element at a specific progress. When
		// currentTime is set, we compute the interpolated keyframe values at that
		// offset and write them directly into the element's inline style attribute,
		// so the second layout pass in helpers.go picks up the mutation.
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			var kfDecls []map[string]string
			var propIndexed map[string][]string
			if len(call.Arguments) > 0 {
				kfDecls, propIndexed = parseKeyframesArgument(vm, call.Arguments[0])
			}

			// Parse options: number → duration in ms; object → {duration,
			// pseudoElement}.
			var durationMs float64 = 0
			pseudoElement := ""
			if len(call.Arguments) > 1 {
				opt := call.Arguments[1]
				if opt.ExportType().Kind().String() == "float64" || !goja.IsUndefined(opt) {
					if obj := opt.ToObject(vm); obj != nil {
						if d := obj.Get("duration"); d != nil && !goja.IsUndefined(d) {
							durationMs = d.ToFloat()
						} else {
							durationMs = opt.ToFloat()
						}
						if p := obj.Get("pseudoElement"); p != nil && !goja.IsUndefined(p) && !goja.IsNull(p) {
							pseudoElement = p.String()
						}
					}
				}
			}

			// Build css.KeyframeRule list from the parsed keyframe objects.
			// Offsets are evenly distributed when not specified by the author.
			node := e.node
			makeRules := func(decls []map[string]string) []css.KeyframeRule {
				n := len(decls)
				if n == 0 {
					return nil
				}
				rules := make([]css.KeyframeRule, n)
				for i, d := range decls {
					offset := evenKeyframeOffset(i, n)
					// Explicit "offset" key overrides the implicit even distribution.
					if ov, ok := d["offset"]; ok {
						if f, err := strconv.ParseFloat(strings.TrimSpace(ov), 64); err == nil {
							offset = f
						}
					}
					declarations := make(map[string]string, len(d))
					for k, v := range d {
						if k == "offset" || k == "easing" {
							continue
						}
						prop := camelToKebab(k)
						declarations[prop] = v
					}
					rules[i] = css.KeyframeRule{Stop: keyframeStop(offset), Declarations: declarations}
				}
				return rules
			}

			kfRules := append(makeRules(kfDecls), propertyIndexedKeyframeRules(propIndexed)...)
			effect := css.BuildKeyframeEffect(kfRules, nil)

			// Return an Animation object backed by animationAccessor.
			anim := &animationAccessor{
				vm:            vm,
				node:          node,
				effect:        effect,
				durationMs:    durationMs,
				pseudoElement: pseudoElement,
				currentTime:   -1, // not yet set
			}
			// A new animation starts playing immediately; the static harness
			// renders at t≈0, so sample the effect there. Scoped to
			// pseudo-element animations: they have no inline-style channel, so
			// without this initial sample tests that never assign currentTime
			// (e.g. css-pseudo/marker-animate-002.html, duration: Infinity)
			// would see no effect at all. Element-level animations keep the
			// existing contract (applied only on explicit currentTime writes).
			if pseudoElement != "" {
				anim.applyAtTime(0)
			}
			return vm.NewDynamicObject(anim)
		})
	}
	return nil // not a member: the lookup goes on to the prototype
}

func (e *elementAccessor) Set(key string, val goja.Value) bool {
	if _, ok := e.expandos[key]; ok || e.lacksMember(key) || e.classHasMember(key) {
		return e.setExpando(key, val)
	}
	if e.node.IsHTMLCanvasElement() {
		if ok := e.canvasSet(key, val); ok {
			return true
		}
	}
	if e.isHTMLElement("img") && e.imageSet(key, val) {
		return true
	}
	if e.node.IsShadowRoot() && !e.Has(key) {
		// A member of Element, which a shadow root does not have.
		return false
	}
	switch key {
	case "slot":
		// A reflected attribute (core/dom/element.idl @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if !slices.Contains(shadowMembers(e.node), key) {
			return false
		}
		e.setAttribute(key, val.String())
		return true
	case "crossOrigin", "popover":
		// A `DOMString?`: null and undefined remove the attribute.
		if !e.hasInterfaceMember(key) {
			return e.setExpando(key, val) // script's own, on any other node
		}
		if name := asciiLower(key); goja.IsNull(val) || goja.IsUndefined(val) {
			e.removeAttribute(name)
		} else {
			e.setAttribute(name, val.String())
		}
		return true
	case "name", "content", "srcset", "sizes", "href", "width", "height", "align", "frameBorder", "srcdoc":
		// Reflected attributes of the interfaces that have them
		// (interfaceMember); HTMLTemplateElement's content is read only.
		if e.isHTMLElement("template") {
			return false
		}
		if !e.hasInterfaceMember(key) {
			return e.setExpando(key, val) // script's own, on any other node
		}
		e.setAttribute(asciiLower(key), val.String())
		return true
	case "textContent":
		// Node::setTextContent (core/dom/node.cc:2436 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): null is empty, and a
		// text node takes the string as its data.
		if text := nullableString(val); e.node.Type == html.TextNode {
			e.ctx.setData(e.node, text)
		} else {
			e.ctx.doc.SetTextContent(e.node, text)
		}
		return true
	case "innerText":
		// See the getter comment above. Assigning innerText replaces all
		// children with a single text node containing the assigned value,
		// matching the simple "td.innerText = 'X'" pattern that WPT
		// dynamic-DOM reftests use to populate cells.
		e.ctx.doc.SetTextContent(e.node, val.String())
		return true
	case "className":
		if e.node.Attributes == nil {
			e.node.Attributes = make(map[string]string)
		}
		e.node.Attributes["class"] = val.String()
		return true
	case "classList":
		// DOMTokenList is `[SameObject, PutForwards=value]` (DOM §7.1):
		// `element.classList = "x y"` forwards to
		// `element.classList.value = "x y"`.
		if err := e.classListWrapper().(*goja.Object).Set("value", val); err != nil {
			panic(err)
		}
		return true
	case "id":
		if e.node.Attributes == nil {
			e.node.Attributes = make(map[string]string)
		}
		e.node.Attributes["id"] = val.String()
		return true
	case "style":
		// CSSStyleDeclaration is `[SameObject, PutForwards=cssText]` on the
		// HTMLElement.style attribute (CSSOM §6.7.1): `element.style = "..."`
		// forwards to `element.style.cssText = "..."`, which replaces the whole
		// inline declaration block with the assigned string. We set the `style`
		// content attribute directly to the string form, matching the classList
		// PutForwards case above. Assigning "" clears the inline style.
		if e.node.Attributes == nil {
			e.node.Attributes = make(map[string]string)
		}
		e.node.Attributes["style"] = val.String()
		return true
	case "innerHTML":
		e.setInnerHTML(val.String())
		e.node.ChildrenChanged() // the parsed nodes are appended directly
		if engine := e.ctx.engine; engine != nil {
			// The fragment parser's image elements request their images.
			for _, child := range e.node.ContentContainer().Children {
				engine.updateImagesFromElements(e.ctx, child)
			}
		}
		return true
	case "nodeValue", "data":
		if e.node.Type == html.TextNode {
			// data is [LegacyNullToEmptyString], which takes null alone as
			// empty; nodeValue is `DOMString?`, so undefined is empty too
			// (CharacterData::setNodeValue, core/dom/character_data.cc:190-192
			// @ feb46ee808abee961e9321277b70b55697d3f8ad).
			data := ""
			if !goja.IsNull(val) && !(key == "nodeValue" && goja.IsUndefined(val)) {
				data = val.String()
			}
			e.ctx.setData(e.node, data)
		}
		return true
	case "src", "poster":
		if key == "poster" && e.node.TagName != "video" {
			return false
		}
		e.setAttribute(key, val.String())
		return true
	case "type":
		// HTMLInputElement.type / HTMLButtonElement.type / HTMLSelectElement.type
		// setter: reflects to the `type` content attribute. Per HTML spec, the
		// `<input>` getter normalizes invalid types to "text"; the setter
		// stores the raw value and lets selector matching consult it. Mirrors
		// Blink core/html/forms/html_input_element.cc::setType @
		// 4883d11fef4a — invalid types reflect verbatim so the getter is the
		// place that normalizes.
		switch e.node.TagName {
		case "input", "button", "select", "source":
			e.setAttribute("type", val.String())
			return true
		}
		return false
	case "tabIndex", "contentEditable", "controls", "disabled", "hidden", "inert", "open":
		if !e.hasInterfaceMember(key) {
			break // script's own, on any other node
		}
		switch key {
		case "tabIndex":
			e.setAttribute("tabindex", strconv.Itoa(int(toWebIDLLong(val))))
		case "contentEditable":
			e.setContentEditable(val.String())
		case "hidden":
			e.setHidden(val)
		default:
			e.setBooleanAttribute(key, val.ToBoolean())
		}
		return true
	case "checked", "defaultChecked", "indeterminate":
		if !e.isHTMLElement("input") {
			break // script's own, on any other node
		}
		switch on := val.ToBoolean(); key {
		case "checked":
			e.node.SetChecked(on)
		case "indeterminate":
			e.node.SetIndeterminate(on)
		case "defaultChecked":
			e.setBooleanAttribute("checked", on)
		}
		return true
	case "value":
		if e.isHTMLElement("progress") {
			// HTMLProgressElement::setValue (core/html/
			// html_progress_element.cc:117 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Having the
			// attribute ends :indeterminate.
			v := e.ctx.finiteDouble(val, "value", "HTMLProgressElement")
			e.setAttribute("value", e.ctx.vm.ToValue(max(v, 0)).String())
			return true
		}
		// HTMLInputElement.value / HTMLTextAreaElement.value setter: reflects
		// to the `value` content attribute for <input> (the DOM value and the
		// content attribute are kept in sync until the form is reset). For
		// <textarea> the IDL setter replaces the element's text content.
		// Mirrors Blink core/html/forms/html_input_element.cc::setValue and
		// html_text_area_element.cc::setValue @ 4883d11fef4a.
		switch e.node.TagName {
		case "input":
			if e.node.Attributes == nil {
				e.node.Attributes = make(map[string]string)
			}
			e.node.Attributes["value"] = val.String()
			return true
		case "textarea":
			e.ctx.doc.SetTextAreaValue(e.node, val.String())
			return true
		}
		return false
	case "media":
		// HTMLStyleElement.media / HTMLLinkElement.media /
		// HTMLSourceElement.media setter: reflects to the media content
		// attribute. A sheet takes the new list at the next
		// UpdateActiveStyleSheets.
		if e.reflectsMedia() {
			e.setAttribute("media", val.String())
			return true
		}
		return false
	case "dir":
		// HTMLElement.dir setter: reflects to the "dir" content
		// attribute verbatim (the IDL setter does not normalize —
		// invalid values are stored as-is; the getter is what filters
		// them). Mirrors Blink HTMLElement::setDir().
		if e.node.Attributes == nil {
			e.node.Attributes = make(map[string]string)
		}
		e.node.Attributes["dir"] = val.String()
		return true
	case "scrollLeft", "scrollTop":
		// Element.setScrollLeft / setScrollTop (dom/element.cc:2811-2925 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): replace one axis of
		// the scroll offset, keeping the other. The document's scrolling
		// element scrolls the viewport instead (window.scrollTo).
		v := val.ToFloat()
		if key == "scrollLeft" {
			e.setScrollOffset(&v, nil)
		} else {
			e.setScrollOffset(nil, &v)
		}
		return true
	case "onload", "onerror", "onbeforetoggle", "ontoggle":
		// Event handler IDL attributes: entries in the element's listener
		// list (setAttributeEventListener). The engine dispatches an
		// <img>'s load / error from its ImageLoader and other elements'
		// load after the window load event (Engine.Execute).
		if e.hasInterfaceMember(key) {
			e.ctx.setAttributeEventListener(e.node, key[len("on"):], val)
			return true
		}
	}
	if e.Has(key) {
		return false // read only, or not ported
	}
	return e.setExpando(key, val)
}

// eventHandler returns the value of element's event handler IDL attribute
// name ("onload"), null when it has none. A content attribute's handler is
// compiled for it, and <body> has the window's for the events they share
// (EventTarget::GetAttributeEventListener, core/dom/events/
// event_target.cc:849-856; DEFINE_WINDOW_ATTRIBUTE_EVENT_LISTENER,
// core/dom/events/event_target.h:93, core/html/html_body_element.h:50-56 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) eventHandler(element *html.Node, name string) goja.Value {
	typ := name[len("on"):]
	for _, l := range ctx.eventListeners[element][typ] {
		if l.uncompiled {
			ctx.compileContentAttributeHandler(element, l)
		}
	}
	// A handler set on <body> is on the element here (dispatchesLoadEvent).
	handler := ctx.attributeEventListener(element, typ)
	ofWindow := name == "onload" || name == "onerror"
	if handler == goja.Null() && ofWindow && reflectsWindowEventHandlers(element) && element.GetDocument() == ctx.doc {
		handler = ctx.vm.Get(name)
	}
	if _, ok := goja.AssertFunction(handler); !ok {
		return goja.Null()
	}
	return handler
}

// setExpando sets a property of script's own on the wrapper.
func (e *elementAccessor) setExpando(key string, val goja.Value) bool {
	if e.expandos == nil {
		e.expandos = map[string]goja.Value{}
	}
	if _, ok := e.expandos[key]; !ok {
		e.expandoKeys = append(e.expandoKeys, key)
	}
	e.expandos[key] = val
	return true
}

func (e *elementAccessor) Has(key string) bool {
	if _, own := e.expandos[key]; !own && e.classHasMember(key) {
		// Not the element's own: a `set` runs the class's setter.
		return false
	}
	if slices.Contains(shadowMembers(e.node), key) {
		return true
	}
	if e.node.IsShadowRoot() {
		return slices.Contains(documentFragmentMembers, key)
	}
	if _, ok := e.expandos[key]; ok {
		return true
	}
	if known, has := e.interfaceMember(key); known {
		return has
	}
	switch key {
	case "tagName", "localName", "nodeName", "nodeType", "nodeValue", "id", "className",
		"textContent", "innerText", "innerHTML", "outerHTML", "dir",
		"getAttribute", "setAttribute", "hasAttribute", "removeAttribute",
		"getAttributeNS", "setAttributeNS", "hasAttributeNS", "removeAttributeNS",
		"children", "childNodes", "parentElement", "parentNode", "style",
		"appendChild", "removeChild", "insertBefore",
		"firstChild", "lastChild", "firstElementChild", "lastElementChild",
		"nextSibling", "previousSibling", "nextElementSibling", "previousElementSibling",
		"childElementCount",
		"querySelector", "querySelectorAll", "matches", "closest",
		"classList",
		"remove", "append", "prepend", "before", "after", "replaceChild", "replaceWith", "replaceChildren",
		"cloneNode", "contains", "hasChildNodes",
		"getElementsByTagName", "getElementsByClassName",
		"focus", "blur",
		"scrollLeft", "scrollTop", "scroll", "scrollTo", "scrollBy", "scrollIntoView", "scrollIntoViewIfNeeded", "scrollWidth", "scrollHeight",
		"getBoundingClientRect", "getClientRects",
		"animate", "getAnimations", "addEventListener", "removeEventListener", "dispatchEvent":
		return true
	}
	return false
}

// interfaceMember reports whether key is a member of some nodes' interfaces
// and not of every node's, and whether this node's is one of them.
func (e *elementAccessor) interfaceMember(key string) (known, has bool) {
	switch key {
	case "dataset", "computedStyleMap", "clientLeft", "clientTop", "clientWidth", "clientHeight":
		return true, e.node.Type == html.ElementNode
	case "onload", "onerror", "onbeforetoggle", "ontoggle":
		// The interfaces that include GlobalEventHandlers (core/html/
		// html_element.idl:93, core/svg/svg_element.idl:33, core/mathml/
		// mathml_element.idl:9 @ feb46ee808abee961e9321277b70b55697d3f8ad).
		return true, e.isHTMLElement() || e.node.IsSVGElement() ||
			e.node.Type == html.ElementNode && e.node.NamespaceURI() == html.MathMLNamespaceURI
	case "select":
		return true, hasSelectMethod(e.node)
	case "transform":
		return true, hasSVGTransformAttribute(e.node)
	// Members of one interface, not of every node: an event handler
	// content attribute's scope (compileContentAttributeHandler) and `in`
	// tell an element that has the member from one that does not.
	case "length", "splitText", "substringData", "appendData", "insertData", "deleteData", "replaceData":
		return true, e.node.Type == html.TextNode
	case "data":
		return true, e.node.Type == html.TextNode || e.isHTMLElement("object")
	case "sheet":
		return true, e.isHTMLElement("style", "link")
	case "poster":
		return true, e.isHTMLElement("video")
	case "src":
		return true, e.isHTMLElement("img", "script", "iframe", "frame", "embed", "source", "track", "video", "audio", "input")
	case "type":
		return true, e.isHTMLElement("a", "button", "embed", "fieldset", "input", "li", "link", "object", "ol", "output", "param",
			"script", "select", "source", "style", "textarea", "ul")
	case "value":
		return true, e.isHTMLElement("button", "data", "input", "li", "meter", "option", "output", "param", "progress", "select", "textarea")
	case "checked", "defaultChecked", "indeterminate":
		return true, e.isHTMLElement("input")
	case "content":
		// HTMLTemplateElement's fragment; HTMLMetaElement's is `[CEReactions,
		// Reflect] attribute DOMString content` (core/html/
		// html_meta_element.idl:27 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return true, e.isHTMLElement("template", "meta")
	case "contentDocument":
		return true, e.isHTMLElement("iframe", "frame", "object", "embed")
	case "contentWindow":
		return true, e.isHTMLElement("iframe", "frame", "object")
	case "media":
		return true, e.reflectsMedia() || e.isHTMLElement("meta")
	case "srcset", "sizes":
		return true, e.isHTMLElement("img", "source")
	// The members that decide whether an element takes focus (what
	// html.SupportsFocus reads, and open, whether the contents of a <dialog>
	// have boxes): Element's, HTMLElement's, HTMLMediaElement's,
	// HTMLHyperlinkElementUtils', the form controls', HTMLDetailsElement's and
	// HTMLDialogElement's (the .idl files under core/ @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). href of <link> and disabled
	// of <link> and <style> are not ported.
	case "tabIndex":
		return true, e.node.Type == html.ElementNode
	case "contentEditable", "hidden", "inert", "popover", "showPopover", "hidePopover", "togglePopover":
		return true, e.isHTMLElement()
	case "controls":
		return true, e.isHTMLElement("audio", "video")
	case "href":
		return true, e.isHTMLElement("a", "area", "base")
	case "disabled":
		return true, e.isHTMLElement("button", "fieldset", "input", "optgroup", "option", "select", "textarea")
	case "open":
		return true, e.isHTMLElement("details", "dialog")
	case "currentSrc", "crossOrigin", "naturalWidth", "naturalHeight", "complete":
		// HTMLScriptElement, HTMLLinkElement and HTMLMediaElement have a
		// crossOrigin too, not ported.
		return true, e.isHTMLElement("img")
	case "width", "height":
		// The other interfaces with a width and height (embed, input,
		// object, source, video and the table parts) are not ported.
		return true, e.isHTMLElement("img", "canvas", "iframe")
	case "align", "frameBorder", "srcdoc":
		// HTMLIFrameElement's (core/html/html_iframe_element.idl @
		// feb46ee808abee961e9321277b70b55697d3f8ad); the other interfaces
		// with an align are not ported.
		return true, e.isHTMLElement("iframe")
	case "name":
		// The interfaces with `[CEReactions, Reflect] attribute DOMString
		// name` (the .idl files under core/html/, forms/ included, @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return true, e.isHTMLElement("a", "button", "details", "embed", "fieldset", "form", "frame", "iframe", "img", "input", "map", "meta",
			"object", "output", "param", "select", "slot", "textarea")
	}
	return false, false
}

// classHasMember reports whether the class of this custom element has a
// member named key, which hides the built-in one
// (customElementRegistry.classHasMember).
func (e *elementAccessor) classHasMember(key string) bool {
	return e.ctx.customElements.classHasMember(e.node, key)
}

// hasInterfaceMember reports whether key is a member that interfaceMember
// knows and this node's interface has.
func (e *elementAccessor) hasInterfaceMember(key string) bool {
	_, has := e.interfaceMember(key)
	return has
}

// lacksMember reports whether key is a member of other HTML elements and not
// of this one: a property of that name is script's own.
func (e *elementAccessor) lacksMember(key string) bool {
	known, has := e.interfaceMember(key)
	return known && !has && e.isHTMLElement()
}

// isHTMLElement reports whether the node is an HTML element, with one of the
// tag names if there are any.
func (e *elementAccessor) isHTMLElement(tags ...string) bool {
	return e.node.IsHTMLElement() && (len(tags) == 0 || slices.Contains(tags, e.node.TagName))
}

// reflectsMedia reports whether the node's interface has a media member that
// reflects the content attribute: <style> (SVG's too), <link> and HTML's
// <source>.
func (e *elementAccessor) reflectsMedia() bool {
	return e.node.TagName == "style" || e.node.TagName == "link" || e.isHTMLElement("source")
}

// setAttribute sets a content attribute and reacts to the change
// (Element::setAttribute → AttributeChanged). An attribute it adds is in no
// namespace; one the element has keeps its own.
func (e *elementAccessor) setAttribute(name, value string) {
	if _, had := e.node.Attributes[name]; !had {
		e.node.SetAttributeNamespace(name, "")
	}
	e.setAttributeValue(name, value)
}

// setAttributeNS sets the attribute of that namespace and qualified name, ""
// for no namespace (Element::setAttributeNS, core/dom/element.cc:8461 @
// feb46ee808abee961e9321277b70b55697d3f8ad). An attribute the element has
// keeps its prefix (Element::SetAttributeInternal, core/dom/element.cc:14138 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A new one takes the place of an
// attribute of the same qualified name in another namespace, where Blink has
// both.
func (e *elementAccessor) setAttributeNS(namespace, qualifiedName, value string) {
	localName := e.ctx.parseAttributeName(namespace, qualifiedName)
	name, has := e.node.AttributeNameNS(namespace, localName)
	if !has {
		name = qualifiedName
		e.node.SetAttributeNamespace(name, namespace)
	}
	e.setAttributeValue(name, value)
}

// setAttributeValue is setAttribute and setAttributeNS once the attribute's
// name and namespace are settled.
func (e *elementAccessor) setAttributeValue(name, value string) {
	if e.node.Attributes == nil {
		e.node.Attributes = make(map[string]string)
	}
	_, had := e.node.Attributes[name]
	e.node.Attributes[name] = value
	if as, ok := e.reactionName(name); ok {
		e.attributeChanged(as, !had)
	}
}

// reactionName returns the name attributeChanged knows the element's attribute
// name by: its own name in no namespace, href for XLink's href whatever its
// prefix. It returns false for any other, whose changes do not concern it.
func (e *elementAccessor) reactionName(name string) (string, bool) {
	switch e.node.AttributeNamespace(name) {
	case "":
		return name, true
	case html.XLinkNamespaceURI:
		_, local := html.SplitQualifiedName(name)
		return local, local == "href"
	}
	return "", false
}

// parseAttributeName returns the local name of qualifiedName, the name
// setAttributeNS was given for an attribute in namespace, and throws for a
// name or a namespace an attribute cannot have (Element::ParseAttributeName,
// core/dom/element.cc:8437; Document::ParseQualifiedName,
// core/dom/document.cc:7643-7712; HasValidNamespaceForAttributes, :1906 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The name splits at its first
// colon.
func (ctx *domContext) parseAttributeName(namespace, qualifiedName string) string {
	fail := func(name, message string) {
		ctx.throwNamedError(name, failedToExecute("setAttributeNS", "Element")+message)
	}
	invalid := func(reason string) {
		fail("InvalidCharacterError", "The qualified name provided ('"+qualifiedName+"') "+reason+".")
	}
	// checkCharacters throws for the first character of part that no
	// attribute's name can have, those of allowed aside.
	checkCharacters := func(part, allowed string) {
		for _, r := range part {
			if !strings.ContainsRune(allowed, r) && !isValidAttributeLocalName(string(r)) {
				invalid("contains the invalid character '" + string(r) + "'")
			}
		}
	}
	if qualifiedName == "" {
		fail("InvalidCharacterError", "The qualified name provided is empty.")
	}
	prefix, localName, hasPrefix := strings.Cut(qualifiedName, ":")
	if !hasPrefix {
		prefix, localName = "", qualifiedName
	} else if prefix == "" {
		invalid("has an empty namespace prefix")
	}
	checkCharacters(prefix, "=") // a prefix can have "="
	if localName == "" {
		invalid("has an empty local name")
	}
	checkCharacters(localName, "")
	if !html.HasValidNamespaceForElements(prefix, localName, namespace) {
		fail("NamespaceError", "'"+namespace+"' is an invalid namespace for attributes.")
	}
	return localName
}

// attributeNSMethod returns getAttributeNS, setAttributeNS, hasAttributeNS or
// removeAttributeNS (core/dom/element.idl:62-72 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *elementAccessor) attributeNSMethod(method string) func(goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		vm := e.ctx.vm
		arity := 2
		if method == "setAttributeNS" {
			arity = 3
		}
		requireArgumentCount(vm, failedToExecute(method, "Element"), call.Arguments, arity)
		namespace := nullableString(call.Argument(0))
		name := call.Argument(1).String()
		if method == "setAttributeNS" {
			e.setAttributeNS(namespace, name, call.Argument(2).String())
			return goja.Undefined()
		}
		qualifiedName, has := e.node.AttributeNameNS(namespace, name)
		switch method {
		case "getAttributeNS":
			if !has {
				return goja.Null()
			}
			return vm.ToValue(e.node.Attributes[qualifiedName])
		case "hasAttributeNS":
			return vm.ToValue(has)
		}
		if has {
			e.removeAttribute(qualifiedName)
		}
		return goja.Undefined()
	}
}

// removeAttribute is blink::Element::removeAttribute
// (third_party/blink/renderer/core/dom/element.cc, RemoveAttributeHinted
// :13726 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *elementAccessor) removeAttribute(name string) {
	// Removing an attribute the element does not have changes nothing.
	if _, has := e.node.Attributes[name]; !has {
		return
	}
	as, reacts := e.reactionName(name)
	e.node.RemoveAttribute(name)
	if reacts {
		e.attributeChanged(as, false)
	}
}

// setBooleanAttribute is blink::Element::SetBooleanAttribute (core/dom/
// element.cc:1318 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *elementAccessor) setBooleanAttribute(name string, value bool) {
	if value {
		e.setAttribute(name, "")
	} else {
		e.removeAttribute(name)
	}
}

// setContentEditable is blink::HTMLElement::setContentEditable (core/html/
// html_element.cc:1182-1200 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *elementAccessor) setContentEditable(enabled string) {
	switch value := strings.ToLower(enabled); value {
	case "true", "false", "plaintext-only":
		e.setAttribute("contenteditable", value)
	case "inherit":
		e.removeAttribute("contenteditable")
	default:
		e.ctx.throwNamedError("SyntaxError", "Failed to set the 'contentEditable' property on 'HTMLElement': The value provided ('"+
			enabled+"') is not one of 'true', 'false', 'plaintext-only', or 'inherit'.")
	}
}

// attributeChanged reacts to a content attribute change, added saying that
// the element did not have the attribute: a <canvas>'s
// width / height resets it (canvasAttributeChanged); an <img>'s src, srcset
// or sizes selects its image again and starts a new request
// (HTMLImageElement::ParseAttribute, html_image_element.cc:337 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and so does a new state of its
// crossorigin (crossOriginAttributeChanged), as a <picture>'s <source>'s
// srcset, sizes, media or type does for the picture's images
// (HTMLSourceElement::ParseAttribute, html_source_element.cc:180 →
// HTMLPictureElement::SourceChanged, html_picture_element.cc:22); a <base>'s
// href changes the document base URL (HTMLBaseElement::ParseAttribute,
// core/html/html_base_element.cc:36-46 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (e *elementAccessor) attributeChanged(name string, added bool) {
	e.ctx.parseEventHandlerAttribute(e.node, name)
	if name == "popover" {
		e.ctx.updatePopoverAttribute(e.node)
	}
	switch e.node.TagName {
	case "img":
		if e.ctx.engine == nil {
			return
		}
		switch name {
		case "src", "srcset", "sizes":
			e.ctx.engine.updateImageFromElement(e.ctx, e.node)
		case "crossorigin":
			e.ctx.engine.crossOriginAttributeChanged(e.ctx, e.node)
		}
	case "image":
		// SVGImageElement::SvgAttributeChanged and ::ParseAttribute
		// (core/svg/svg_image_element.cc:121, :134 @ feb46ee8 and @
		// a9f50e52): a new request for another href (an SVGURIReference
		// attribute) or another crossorigin state.
		if e.ctx.engine == nil || !e.node.IsSVGElement() {
			return
		}
		switch name {
		case "href":
			e.ctx.engine.updateImageFromElement(e.ctx, e.node)
		case "crossorigin":
			e.ctx.engine.crossOriginAttributeChanged(e.ctx, e.node)
		}
	case "source":
		picture := e.node.Parent
		if (name == "srcset" || name == "sizes" || name == "media" || name == "type") &&
			picture.HasHTMLTagName("picture") && e.ctx.engine != nil {
			for _, child := range picture.Children {
				if child.HasHTMLTagName("img") {
					e.ctx.engine.updateImageFromElement(e.ctx, child)
				}
			}
		}
	case "canvas":
		e.canvasAttributeChanged(name)
	case "base":
		if name == "href" {
			e.node.BaseHrefChanged()
		}
	case "iframe", "object":
		if layout.FrameOwnerAttributeSet(e.node, name) && e.ctx.engine != nil {
			e.ctx.engine.frameOwnerLocationSet(e.node)
		}
	case "input":
		switch name {
		case "checked":
			if added {
				e.node.CheckedAttributeAdded()
			}
		case "form":
			e.node.FormAttributeChanged()
		case "name", "type": // another radio button group
			e.node.AddToRadioButtonGroup()
		}
	}
}

// elementNodeName is nodeName and tagName: the qualified name
// (Element::nodeName), upper-cased for an HTML element alone
// (HTMLElement::nodeName, core/html/html_element.cc:254 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :270 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Blink leaves an XML document's
// as written, which louis14 does not tell apart here.
func elementNodeName(n *html.Node) string {
	if n.NamespaceURI() == html.XHTMLNamespaceURI {
		return strings.ToUpper(n.QualifiedName())
	}
	return n.AdjustedQualifiedName()
}

// newElementNode returns a detached element not created by the parser, as
// Document::CreateElementForBinding and the named constructors make.
func newElementNode(tag string) *html.Node {
	return &html.Node{
		Type:       html.ElementNode,
		TagName:    tag,
		Attributes: make(map[string]string),
		Children:   make([]*html.Node, 0),
	}
}

func (e *elementAccessor) Delete(key string) bool {
	if _, ok := e.expandos[key]; ok {
		delete(e.expandos, key)
		e.expandoKeys = slices.DeleteFunc(e.expandoKeys, func(k string) bool { return k == key })
	}
	return !e.Has(key)
}

func (e *elementAccessor) Keys() []string {
	if e.node.IsShadowRoot() {
		return slices.Concat(shadowRootMembers, documentFragmentMembers)
	}
	keys := []string{
		"tagName", "localName", "nodeName", "nodeType", "nodeValue", "id", "className",
		"textContent", "innerText", "innerHTML", "outerHTML", "dir",
		"getAttribute", "setAttribute", "hasAttribute", "removeAttribute",
		"getAttributeNS", "setAttributeNS", "hasAttributeNS", "removeAttributeNS",
		"children", "childNodes", "parentElement", "parentNode", "style",
		"appendChild", "removeChild", "insertBefore",
		"firstChild", "lastChild", "firstElementChild", "lastElementChild",
		"nextSibling", "previousSibling", "nextElementSibling", "previousElementSibling",
		"childElementCount",
		"querySelector", "querySelectorAll", "matches", "closest",
		"classList",
		"remove", "append", "prepend", "before", "after", "replaceChild", "replaceWith", "replaceChildren",
		"cloneNode", "contains", "hasChildNodes",
		"getElementsByTagName", "getElementsByClassName",
		"focus", "blur",
		"getBoundingClientRect", "getClientRects",
		"animate", "getAnimations", "addEventListener", "removeEventListener", "dispatchEvent",
	}
	keys = append(keys, shadowMembers(e.node)...)
	// The members Has reports for one interface only.
	for _, key := range []string{"data", "src", "type", "value", "checked", "defaultChecked", "indeterminate", "length", "splitText", "substringData", "appendData", "insertData", "deleteData", "replaceData", "content", "contentDocument", "contentWindow", "name",
		"clientLeft", "clientTop", "clientWidth", "clientHeight",
		"onload", "onerror", "onbeforetoggle", "ontoggle", "tabIndex", "contentEditable", "hidden", "inert", "popover", "showPopover", "hidePopover", "togglePopover", "controls", "href", "disabled", "open",
		"currentSrc", "crossOrigin", "naturalWidth", "naturalHeight", "complete", "width", "height", "align", "frameBorder", "srcdoc"} {
		if e.hasInterfaceMember(key) {
			keys = append(keys, key)
		}
	}
	if e.node.Type == html.ElementNode {
		keys = append(keys, "dataset", "computedStyleMap")
	}
	if hasSVGTransformAttribute(e.node) {
		keys = append(keys, "transform")
	}
	if hasSelectMethod(e.node) {
		keys = append(keys, "select")
	}
	keys = slices.DeleteFunc(keys, e.classHasMember)
	return append(keys, e.expandoKeys...)
}

// hasSelectMethod reports whether node's interface has select(): the two
// TextControlElement interfaces, HTMLInputElement (whatever its type) and
// HTMLTextAreaElement.
func hasSelectMethod(node *html.Node) bool {
	return node.Type == html.ElementNode && (node.TagName == "input" || node.TagName == "textarea")
}

// nullableString converts v to an IDL `DOMString?` whose null the caller
// takes as the empty string: null and undefined give "".
func nullableString(v goja.Value) string {
	if goja.IsNull(v) || goja.IsUndefined(v) {
		return ""
	}
	return v.String()
}

// setTextData sets a CharacterData (text) node's data, keeping RawText
// coherent: after a script mutation the DOM data IS the original text —
// Blink has no separate parser-raw copy (CharacterData holds one data
// string, core/dom/character_data.h @ Chromium
// 906a32d8634edf17db094507908f439bd9b52de5). louis14's RawText exists only
// to recover parser-collapsed whitespace for unmutated nodes; a stale value
// here would make preserved-white-space consumers (inline_item.go, the
// ::first-letter scanner) render pre-mutation text.
func setTextData(n *html.Node, s string) {
	n.Text = s
	n.RawText = s
	n.DidModifyData()
}

// getTextContent returns the concatenated text content of a node and its descendants.
func getTextContent(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Text
	}
	var sb strings.Builder
	for _, child := range node.Children {
		sb.WriteString(getTextContent(child))
	}
	return sb.String()
}

// specifiedValue returns the text a CSSOM write of value to property stores,
// false if value does not parse. Blink's setters parse the value first and
// leave the declaration untouched on kParseError
// (AbstractPropertySetCSSStyleDeclaration::SetPropertyInternal,
// core/css/abstract_property_set_css_style_declaration.cc:254-282 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Only display, the scroll
// snap properties and the syntax of a value with an env() are validated here;
// other values are stored as written (LOU-684). A value carrying a priority
// annotation (`red !important`) is invalid: the priority comes only through
// setProperty's third argument.
func specifiedValue(property, value string) (string, bool) {
	property = css.ResolveCSSPropertyID(property)
	if css.IsScrollSnapProperty(property) || css.ContainsEnvFunction(value) {
		return css.SpecifiedValue(property, value)
	}
	// A comment is not syntax: `5px /* !important */` is 5px.
	stripped := css.StripComments(value)
	if _, important, ok := css.SplitPriority(stripped); !ok || important {
		return "", false
	}
	return value, property != "display" || css.IsValidDisplayValue(stripped)
}

// newStyleProxy creates a goja DynamicObject that maps JS camelCase
// property access to CSS kebab-case on the node's inline style attribute.
func newStyleProxy(vm *goja.Runtime, node *html.Node) goja.Value {
	return vm.NewDynamicObject(&styleAccessor{vm: vm, node: node})
}

type styleAccessor struct {
	vm   *goja.Runtime
	node *html.Node
}

func (s *styleAccessor) Get(key string) goja.Value {
	// CSSOM §6.7.3 CSSStyleDeclaration methods (LOU-352: highlight-styling-
	// 005.html mutates a root custom property via style.setProperty, which
	// previously fell through to the attribute lookup below and returned a
	// string — a TypeError at the call site, silently killing the script).
	// Mirrors Blink's AbstractPropertySetCSSStyleDeclaration::setProperty/
	// removeProperty/getPropertyValue (core/css/abstract_property_set_css_
	// style_declaration.cc:76,135,159 @ Chromium main
	// 72259ecfb56eacf259e21783dd2b31608ac951a3). The property argument is
	// used VERBATIM (no camelToKebab): CSSOM method arguments are already
	// CSS-cased, and custom properties (--*) are case-sensitive.
	switch key {
	case "setProperty":
		return s.vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) < 2 {
				return goja.Undefined()
			}
			prop := call.Arguments[0].String()
			val := call.Arguments[1].String()
			// CSSOM §6.7.3 step 5: the priority is "important" (ASCII
			// case-insensitive) or empty; anything else ignores the call.
			important := false
			if len(call.Arguments) > 2 && !goja.IsUndefined(call.Arguments[2]) {
				switch prio := call.Arguments[2].String(); {
				case strings.EqualFold(prio, "important"):
					important = true
				case prio != "":
					return goja.Undefined()
				}
			}
			styles := parseDeclarationList(s.getStyleAttr())
			// CSSOM §6.7.3 step 4: an empty value means removeProperty.
			if strings.TrimSpace(val) == "" {
				styles = styles.remove(prop)
			} else if specified, ok := specifiedValue(prop, val); ok {
				styles = styles.set(prop, specified, important)
			} else {
				return goja.Undefined()
			}
			s.setStyleAttr(serializeInlineStyle(styles))
			return goja.Undefined()
		})
	case "removeProperty":
		return s.vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				return s.vm.ToValue("")
			}
			prop := call.Arguments[0].String()
			styles := parseDeclarationList(s.getStyleAttr())
			old := styles.get(prop).value
			s.setStyleAttr(serializeInlineStyle(styles.remove(prop)))
			return s.vm.ToValue(old)
		})
	case "getPropertyValue":
		return s.vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				return s.vm.ToValue("")
			}
			return s.vm.ToValue(parseDeclarationList(s.getStyleAttr()).get(call.Arguments[0].String()).value)
		})
	case "getPropertyPriority":
		// "important" for an !important declaration, else ""
		// (AbstractPropertySetCSSStyleDeclaration::getPropertyPriority @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return s.vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) > 0 && parseDeclarationList(s.getStyleAttr()).get(call.Arguments[0].String()).important {
				return s.vm.ToValue("important")
			}
			return s.vm.ToValue("")
		})
	case "cssText":
		// AbstractPropertySetCSSStyleDeclaration::cssText (core/css/
		// abstract_property_set_css_style_declaration.cc:50 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return s.vm.ToValue(cssTextForDeclarations(parseDeclarationList(s.getStyleAttr())))
	}
	return s.vm.ToValue(parseDeclarationList(s.getStyleAttr()).get(camelToKebab(key)).value)
}

func (s *styleAccessor) Set(key string, val goja.Value) bool {
	if key == "cssText" {
		// AbstractPropertySetCSSStyleDeclaration::setCSSText (core/css/
		// abstract_property_set_css_style_declaration.cc:54-70 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): re-parse the whole
		// declaration list, replacing every existing declaration.
		s.setStyleAttr(cssTextForDeclarations(parseDeclarationList(val.String())))
		return true
	}
	cssProp := camelToKebab(key)
	styles := parseDeclarationList(s.getStyleAttr())
	// CSSOM: assigning the empty string removes the declaration
	// (CSSStyleDeclaration attribute setter; `el.style.counterSet = ""`).
	if v := val.String(); strings.TrimSpace(v) == "" {
		styles = styles.remove(cssProp)
	} else if specified, ok := specifiedValue(cssProp, v); ok {
		styles = styles.set(cssProp, specified, false)
	} else {
		return true
	}
	s.setStyleAttr(serializeInlineStyle(styles))
	return true
}

func (s *styleAccessor) Has(key string) bool {
	return true
}

func (s *styleAccessor) Delete(key string) bool {
	s.setStyleAttr(serializeInlineStyle(parseDeclarationList(s.getStyleAttr()).remove(camelToKebab(key))))
	return true
}

func (s *styleAccessor) Keys() []string {
	styles := parseDeclarationList(s.getStyleAttr())
	keys := make([]string, 0, len(styles))
	for _, d := range styles {
		keys = append(keys, d.name)
	}
	return keys
}

func (s *styleAccessor) getStyleAttr() string {
	if s.node.Attributes == nil {
		return ""
	}
	return s.node.Attributes["style"]
}

func (s *styleAccessor) setStyleAttr(val string) {
	if s.node.Attributes == nil {
		s.node.Attributes = make(map[string]string)
	}
	s.node.Attributes["style"] = val
}

// cssDeclaration is one declaration of a declaration block: its name,
// value and priority.
type cssDeclaration struct {
	name, value string
	important   bool
}

// cssDeclarations is a declaration block in cascade order, one declaration
// per name.
type cssDeclarations []cssDeclaration

// parseDeclarationList splits a CSS declaration list into its
// declarations in source order, the priority split off each value
// (css.SplitPriority), comments stripped. A declaration without a colon,
// with a malformed priority or an invalid value (specifiedValue) is
// skipped; a later one replaces an earlier one of the same name, unless
// that one is important and it is not (as the cascade orders a block, CSS
// Cascade 4 §6.4).
func parseDeclarationList(s string) cssDeclarations {
	var decls cssDeclarations
	for _, decl := range css.SplitDeclarations(css.StripComments(s)) {
		idx := strings.IndexByte(decl, ':')
		if idx < 0 {
			continue
		}
		value, important, ok := css.SplitPriority(strings.TrimSpace(decl[idx+1:]))
		if !ok {
			continue
		}
		name := strings.TrimSpace(decl[:idx])
		if decls.get(name).important && !important {
			continue
		}
		if value, ok = specifiedValue(name, value); !ok {
			continue
		}
		decls = decls.set(name, value, important)
	}
	return decls
}

// get returns the declaration named name, the zero declaration when absent.
// Every cssDeclarations method resolves an alias name to its target, as
// Blink's CSSOM does (CssPropertyID, abstract_property_set_css_style_
// declaration.cc:76-191 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d cssDeclarations) get(name string) cssDeclaration {
	name = css.ResolveCSSPropertyID(name)
	for _, decl := range d {
		if decl.name == name {
			return decl
		}
	}
	return cssDeclaration{}
}

// set replaces the declaration named name in place, or appends it. Where a
// later declaration of the same priority would still decide a longhand of
// name's (css.DeclarationOrderMatters), the old entry is dropped and the new
// one appended, so that the set takes effect
// (MutableCSSPropertyValueSet::SetLonghandProperty,
// core/css/css_property_value_set.cc:588-625 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d cssDeclarations) set(name, value string, important bool) cssDeclarations {
	name = css.ResolveCSSPropertyID(name)
	decl := cssDeclaration{name, value, important}
	if i := slices.IndexFunc(d, func(old cssDeclaration) bool { return old.name == name }); i >= 0 {
		if !slices.ContainsFunc(d[i+1:], func(later cssDeclaration) bool {
			return later.important == important && css.DeclarationOrderMatters(name, later.name)
		}) {
			d[i] = decl
			return d
		}
		d = slices.Delete(d, i, i+1)
	}
	return append(d, decl)
}

// remove drops the declaration named name.
func (d cssDeclarations) remove(name string) cssDeclarations {
	name = css.ResolveCSSPropertyID(name)
	return slices.DeleteFunc(d, func(decl cssDeclaration) bool { return decl.name == name })
}

// text is a declaration's serialisation: "name: value", with " !important"
// for an important one (CSSPropertyValueSet::AsText,
// core/css/css_property_value_set.cc:699 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d cssDeclaration) text() string {
	if d.important {
		return d.name + ": " + d.value + " !important"
	}
	return d.name + ": " + d.value
}

// cssTextForDeclarations serialises a declaration block the way
// CSSPropertyValueSet::AsText does: "name: value;" per declaration,
// separated by a space.
func cssTextForDeclarations(decls cssDeclarations) string {
	parts := make([]string, len(decls))
	for i, d := range decls {
		parts[i] = d.text() + ";"
	}
	return strings.Join(parts, " ")
}

// serializeInlineStyle writes a declaration block back to a style
// attribute.
func serializeInlineStyle(decls cssDeclarations) string {
	parts := make([]string, len(decls))
	for i, d := range decls {
		parts[i] = d.text()
	}
	return strings.Join(parts, "; ")
}

// camelToKebab converts a JS camelCase property name to CSS kebab-case.
func camelToKebab(s string) string {
	if s == "cssFloat" {
		return "float"
	}
	var sb strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				sb.WriteByte('-')
			}
			sb.WriteRune(unicode.ToLower(r))
		} else {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// newElementProxy is a convenience for callers that don't have a domContext.
// Deprecated: use ctx.elementProxy instead within JS bindings.
func newElementProxy(vm *goja.Runtime, node *html.Node) goja.Value {
	ctx := newDOMContext(vm, nil)
	return ctx.elementProxy(node)
}

// newElementArray is a convenience for callers that don't have a domContext.
// Deprecated: use ctx.elementArray instead within JS bindings.
func newElementArray(vm *goja.Runtime, nodes []*html.Node) goja.Value {
	ctx := newDOMContext(vm, nil)
	return ctx.elementArray(nodes)
}

// mergeInlineStyle merges property values into an element's inline style
// attribute (the element-level animation channel — see animationAccessor).
func mergeInlineStyle(node *html.Node, values map[string]string) {
	if node.Attributes == nil {
		node.Attributes = make(map[string]string)
	}
	inline := parseDeclarationList(node.Attributes["style"])
	// set depends on the order of the calls: the property that wins goes last.
	for _, prop := range slices.SortedFunc(maps.Keys(values), css.CompareKeyframePriority) {
		// An inline !important declaration outranks the animation.
		if !inline.get(prop).important {
			inline = inline.set(prop, values[prop], false)
		}
	}
	node.Attributes["style"] = serializeInlineStyle(inline)
}

// parseKeyframesArgument parses Element.animate()'s keyframes argument. Two
// forms per Web Animations §5.2 (Blink EffectInput::ParseKeyframesArgument):
//
//	array form — [{property: value, ...}, ...], one object per keyframe,
//	offsets distributed evenly when omitted (returned as decls);
//	property-indexed form — {property: value-or-array, ...}, each property
//	carrying its own value list (returned as propIndexed, keyed by
//	kebab-case property name).
func parseKeyframesArgument(vm *goja.Runtime, arg goja.Value) (decls []map[string]string, propIndexed map[string][]string) {
	arr := arg.ToObject(vm)
	if arr == nil {
		return nil, nil
	}
	if lenVal := arr.Get("length"); lenVal != nil && !goja.IsUndefined(lenVal) {
		return parseArrayKeyframes(vm, arr, int(lenVal.ToInteger())), nil
	}
	return nil, parsePropertyIndexedKeyframes(vm, arr)
}

// parseArrayKeyframes parses the array keyframe form: one {property: value}
// object per keyframe.
func parseArrayKeyframes(vm *goja.Runtime, arr *goja.Object, n int) []map[string]string {
	var decls []map[string]string
	for i := 0; i < n; i++ {
		item := arr.Get(strconv.Itoa(i))
		if item == nil || goja.IsUndefined(item) || goja.IsNull(item) {
			continue
		}
		itemObj := item.ToObject(vm)
		decl := make(map[string]string)
		for _, k := range itemObj.Keys() {
			decl[k] = itemObj.Get(k).String()
		}
		decls = append(decls, decl)
	}
	return decls
}

// parsePropertyIndexedKeyframes parses the property-indexed keyframe form:
// {opacity: [0.1, 0.9], color: 'green', ...}. Each member value is a single
// value or a list of values for that property; keys are returned kebab-cased.
func parsePropertyIndexedKeyframes(vm *goja.Runtime, arr *goja.Object) map[string][]string {
	propIndexed := make(map[string][]string)
	for _, k := range arr.Keys() {
		if k == "offset" || k == "easing" || k == "composite" {
			continue
		}
		v := arr.Get(k)
		if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
			continue
		}
		// Only genuine arrays are value LISTS. A bare length check would
		// also match string objects (goja strings expose length), splitting
		// a scalar like {color: 'green'} into per-character keyframes; per
		// Web Animations §5.2 a DOMString is a single-value list (Blink
		// EffectInput::ParseKeyframesArgument's object branch).
		var vals []string
		if vObj := v.ToObject(vm); vObj != nil && vObj.ClassName() == "Array" {
			vn := int(vObj.Get("length").ToInteger())
			for i := 0; i < vn; i++ {
				vals = append(vals, vObj.Get(strconv.Itoa(i)).String())
			}
		} else {
			vals = []string{v.String()}
		}
		if len(vals) > 0 {
			propIndexed[camelToKebab(k)] = vals
		}
	}
	return propIndexed
}

// evenKeyframeOffset returns the offset for index i of n keyframes distributed
// evenly across [0,1]. A lone keyframe (n<=1) sits at offset 1 — a to-frame,
// with the from-frame synthesized by css.BuildKeyframeEffect.
func evenKeyframeOffset(i, n int) float64 {
	if n <= 1 {
		return 1
	}
	return float64(i) / float64(n-1)
}

// keyframeStop encodes a [0,1] offset as a css.KeyframeRule.Stop selector
// ("N%") — the string form that css.BuildKeyframeEffect's parseKeyframeOffset
// round-trips back to a float.
func keyframeStop(offset float64) string {
	return strconv.FormatFloat(offset*100, 'f', -1, 64) + "%"
}

// propertyIndexedKeyframeRules converts the property-indexed keyframe form
// into KeyframeRule stops: each property distributes its own value list
// evenly across [0,1]; a single value is a to-frame (offset 1, the from
// keyframe is synthesized by BuildKeyframeEffect).
func propertyIndexedKeyframeRules(propIndexed map[string][]string) []css.KeyframeRule {
	var rules []css.KeyframeRule
	for prop, vals := range propIndexed {
		for i, v := range vals {
			rules = append(rules, css.KeyframeRule{
				Stop:         keyframeStop(evenKeyframeOffset(i, len(vals))),
				Declarations: map[string]string{prop: v},
			})
		}
	}
	return rules
}

// animationAccessor implements goja.DynamicObject for Animation objects
// returned by Element.animate().
//
// The Web Animations API (https://drafts.csswg.org/web-animations-1/) defines
// Animation with a currentTime getter/setter and pause()/cancel()/finish()
// methods. louis14 does not attach these animations to document.timeline,
// so pause() is a no-op and the real work happens when JS
// assigns animation.currentTime: we sample the KeyframeEffect at the given
// time offset and write the interpolated values into the element's inline style
// attribute so the second layout pass in helpers.go captures the mutation.
//
// Mirrors Blink Animation::setCurrentTime + KeyframeEffect::ApplyEffectToTarget
// (third_party/blink/renderer/core/animation/animation.cc and
// third_party/blink/renderer/core/animation/keyframe_effect.cc)
// at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
type animationAccessor struct {
	vm         *goja.Runtime
	node       *html.Node
	effect     *css.KeyframeEffect
	durationMs float64 // from the options argument to animate()
	// pseudoElement is the options.pseudoElement target ("" = the element
	// itself). "::marker" routes sampled values to node.MarkerAnimatedStyle,
	// where the layout tree builder applies them through the ::marker
	// validity filter (Blink StyleResolver::ApplyAnimatedStyle +
	// kValidForMarker, style_resolver.cc:2626-2636 @ 43cee02d). Other pseudo
	// targets are not yet supported and sample to nothing.
	pseudoElement string
	currentTime   float64 // milliseconds; -1 = not yet set
}

func (a *animationAccessor) Get(key string) goja.Value {
	vm := a.vm
	switch key {
	case "currentTime":
		if a.currentTime < 0 {
			return goja.Null()
		}
		return vm.ToValue(a.currentTime)
	case "pause":
		// pause(): the animation is not attached to document.timeline, so
		// pause is a semantic no-op. The real "pause" is that the JS script
		// then sets currentTime explicitly.
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			return goja.Undefined()
		})
	case "cancel", "finish", "play", "reverse":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			return goja.Undefined()
		})
	case "playState":
		return vm.ToValue("paused")
	case "ready", "finished":
		// Return a resolved Promise-like. Tests may await these; in our
		// synchronous engine any .then() callback fires immediately.
		p, _ := vm.RunString("Promise.resolve()")
		return p
	}
	return goja.Undefined()
}

func (a *animationAccessor) Set(key string, val goja.Value) bool {
	switch key {
	case "currentTime":
		ms := val.ToFloat()
		a.currentTime = ms
		a.applyAtTime(ms)
		return true
	}
	return false
}

func (a *animationAccessor) Has(key string) bool {
	switch key {
	case "currentTime", "pause", "cancel", "finish", "play", "reverse", "playState", "ready", "finished":
		return true
	}
	return false
}

func (a *animationAccessor) Delete(key string) bool { return false }

func (a *animationAccessor) Keys() []string {
	return []string{"currentTime", "pause", "cancel", "finish", "play", "reverse", "playState"}
}

// applyAtTime samples the KeyframeEffect at time ms and writes the resulting
// property values into the element's inline style attribute. The duration
// provides the denominator for converting ms → [0,1] progress.
func (a *animationAccessor) applyAtTime(ms float64) {
	if a.effect == nil || a.node == nil {
		return
	}
	dur := a.durationMs
	if dur <= 0 {
		return
	}
	progress := ms / dur
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	// Sample keyframes with no base style (all values are explicit in the
	// keyframe list for the in-scope tests).
	values := css.ResolveKeyframeStyle(a.effect, progress, nil)
	if len(values) == 0 {
		return
	}
	switch a.pseudoElement {
	case "":
		mergeInlineStyle(a.node, values)
	case "::marker":
		// Store UNFILTERED — Blink filters to marker-valid properties at
		// style application, not at animation creation (see the
		// animationAccessor doc comment). The layout tree builder applies
		// these via css.ApplyMarkerAnimatedStyle on the next layout pass.
		if a.node.MarkerAnimatedStyle == nil {
			a.node.MarkerAnimatedStyle = make(map[string]string, len(values))
		}
		for prop, v := range values {
			a.node.MarkerAnimatedStyle[prop] = v
		}
	default:
		// Other pseudo-element targets (::before, ::after, highlight
		// pseudos) are not yet plumbed into style resolution.
	}
}

// normalizeNonFiniteScroll maps a non-finite scroll coordinate to 0.
// Mirrors ScrollableArea::NormalizeNonFiniteScroll (scroll/
// scrollable_area.h:114-116 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func normalizeNonFiniteScroll(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// scrollToOptionsArguments reads the arguments of a scrollTo / scrollBy
// method (`optional ScrollToOptions options = {}` or `unrestricted double
// x, unrestricted double y`, core/dom/element.idl:156-161 and
// core/frame/window.idl:138-143 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) as the options' left and top,
// nil for a member that is not present (undefined). Two or more arguments
// are {left: x, top: y}; one that is neither an object, null nor undefined
// converts to no dictionary, a TypeError.
func scrollToOptionsArguments(vm *goja.Runtime, iface, method string, call goja.FunctionCall) (left, top *float64) {
	if len(call.Arguments) >= 2 {
		x, y := call.Argument(0).ToFloat(), call.Argument(1).ToFloat()
		return &x, &y
	}
	arg := call.Argument(0)
	if goja.IsUndefined(arg) || goja.IsNull(arg) {
		return nil, nil
	}
	opts, ok := arg.(*goja.Object)
	if !ok {
		panic(vm.NewTypeError("Failed to execute '" + method + "' on '" + iface + "': The provided value is not of type 'ScrollToOptions'."))
	}
	member := func(name string) *float64 {
		v := opts.Get(name)
		if v == nil || goja.IsUndefined(v) {
			return nil
		}
		f := v.ToFloat()
		return &f
	}
	return member("left"), member("top")
}

// setScrollOffset sets the element's scroll offset on the axes given (nil
// keeps that axis), for Element::setScrollLeft / setScrollTop
// (dom/element.cc:2838-2951 @ feb46ee808abee961e9321277b70b55697d3f8ad): that
// of its own scrollable area, or ScrollFrameTo for the document's scrolling
// element.
func (e *elementAccessor) setScrollOffset(left, top *float64) {
	if document := e.scrollingElementDocument(); document != nil {
		e.ctx.scrollFrameTo(document, left, top)
		return
	}
	e.ctx.setProgrammaticScrollOffset(e.node, left, top)
}

// scrollLayoutBoxTo is setScrollOffset for Element::scrollTo, which rounds the
// offset before it is snapped, not only after (Element::ScrollLayoutBoxTo,
// dom/element.cc:3137-3202 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (e *elementAccessor) scrollLayoutBoxTo(left, top *float64) {
	e.setScrollOffset(roundedScroll(left), roundedScroll(top))
}

// scrollLayoutBoxBy scrolls the element by dx and dy, nil and non-finite
// distances being 0: Element::ScrollLayoutBoxBy, or ScrollFrameBy for the
// document's scrolling element (dom/element.cc:3096-3135, 3204-3241 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (e *elementAccessor) scrollLayoutBoxBy(dx, dy *float64) {
	var displacement geometry.Vector2dF
	if dx != nil {
		displacement.X = normalizeNonFiniteScroll(*dx)
	}
	if dy != nil {
		displacement.Y = normalizeNonFiniteScroll(*dy)
	}
	node := e.node
	if document := e.scrollingElementDocument(); document != nil {
		node = document
	}
	moved := func(offset html.ScrollOffset) html.ScrollOffset {
		offset.X += displacement.X
		offset.Y += displacement.Y
		return offset
	}
	e.ctx.scrollWithSnap(node, moved, func(box *layout.Box, _ html.ScrollOffset) input.SnapSelectionStrategy {
		return input.CreateForDisplacement(box.ScrollOffsetToPosition(box.ScrollOffset), displacement)
	})
}

// roundedScroll returns one axis of a scroll offset in whole pixels
// (html.ScrollOffset.Rounded), nil for nil.
func roundedScroll(v *float64) *float64 {
	if v == nil {
		return nil
	}
	offset := html.ScrollOffset{X: *v}
	rounded := offset.Rounded().X
	return &rounded
}

// scrollFrameTo sets the scroll offset of a document's layout viewport —
// the LayoutView's scrollable area, whose offset is on its Document node,
// document — on the axes given (nil keeps that axis), rounded to whole
// pixels. Mirrors
// Element::ScrollFrameTo and LocalDOMWindow::scrollTo, which do the same
// (dom/element.cc:3216-3254; frame/local_dom_window.cc:2000-2066 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) scrollFrameTo(document *html.Node, left, top *float64) {
	ctx.setProgrammaticScrollOffset(document, roundedScroll(left), roundedScroll(top))
}

// viewportScrollOffset is the scroll offset of the layout viewport of
// document, a Document node, as script reads it: the offset an up-to-date
// layout clamped, in whole pixels
// (ScrollableArea::GetWebExposedScrollOffset, core/scroll/
// scrollable_area.cc:1453-1461 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) viewportScrollOffset(document *html.Node) html.ScrollOffset {
	return ctx.scrollOffset(document).Rounded()
}

// setProgrammaticScrollOffset sets the scroll offset of node's scrollable
// area on the axes given (nil keeps that axis); node is an element, or the
// Document node for the layout viewport. Non-finite values scroll to 0.
// Mirrors what Element::setScrollLeft, Element::ScrollLayoutBoxTo,
// Element::ScrollFrameTo and LocalDOMWindow::scrollTo share: the new offset
// built from GetScrollOffset, snapped on the axes given
// (dom/element.cc:2873-2888, 3170-3202 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) setProgrammaticScrollOffset(node *html.Node, left, top *float64) {
	replaced := func(offset html.ScrollOffset) html.ScrollOffset {
		if left != nil {
			offset.X = normalizeNonFiniteScroll(*left)
		}
		if top != nil {
			offset.Y = normalizeNonFiniteScroll(*top)
		}
		return offset
	}
	ctx.scrollWithSnap(node, replaced, func(box *layout.Box, end html.ScrollOffset) input.SnapSelectionStrategy {
		return input.CreateForEndPosition(box.ScrollOffsetToPosition(end), left != nil, top != nil)
	})
}

// scrollWithSnap scrolls node's scrollable area from its current offset to
// the one target gives for it, or to where strategy, given the area's box
// and that offset, snaps. The offset is stored clamped to the area's range, in
// whole pixels (ScrollableArea::SetProgrammaticScrollOffset). A box-less node
// has no scrollable area and does not scroll. With no layout updater the
// requested offset is stored.
func (ctx *domContext) scrollWithSnap(node *html.Node, target func(html.ScrollOffset) html.ScrollOffset, strategy func(*layout.Box, html.ScrollOffset) input.SnapSelectionStrategy) {
	if ctx.updateLayout == nil {
		node = nodeForScrolling(node)
		node.ScrollOffset = target(node.ScrollOffset)
		return
	}
	box, ok := ctx.layoutBoxForScrolling(node)
	if !ok {
		return
	}
	offset := target(box.ScrollOffset)
	snapped, ok := box.SnapOffsetAndSetTarget(strategy(box, offset))
	if !ok {
		snapped = box.ClampAndRoundScrollOffset(offset)
	}
	nodeForScrolling(node).ScrollOffset = snapped
}

// scrollingElementDocument returns the Document node of the document the
// element is the scrolling element of — its own document, which is a
// frame's for an element reached through contentDocument — or nil for any
// other element. The scrolling element is the document element
// (Document::ScrollingElementNoLayout, dom/document.cc:2051-2066 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); not ported: quirks mode's, the
// body.
func (e *elementAccessor) scrollingElementDocument() *html.Node {
	if document := e.node.Parent; document != nil && document.TagName == "document" && documentElement(document) == e.node {
		return document
	}
	return nil
}

// nodeForScrolling returns the node whose box and offset are those of node's
// scrollable area: a text field's inner editor, or node itself
// (HTMLInputElement::GetLayoutBoxForScrolling,
// core/html/forms/html_input_element.cc:2600-2605 @
// feb46ee808abee961e9321277b70b55697d3f8ad; no other element overrides
// Element::GetLayoutBoxForScrolling).
func nodeForScrolling(node *html.Node) *html.Node {
	if editor := html.InnerEditor(node); editor != nil {
		return editor
	}
	return node
}

// layoutBoxForScrolling brings layout up to date and returns the box that
// scrolls for node, an element or the Document node (Element::
// GetLayoutBoxForScrolling after UpdateStyleAndLayoutForNode; the
// LayoutView's box for the Document node). ok is false with no layout
// updater or when there is no box.
func (ctx *domContext) layoutBoxForScrolling(node *html.Node) (*layout.Box, bool) {
	if ctx.updateLayout == nil {
		return nil, false
	}
	// Layout makes the inner editor of a new text field.
	boxes := ctx.updateLayout()
	box := boxes[nodeForScrolling(node)]
	return box, box != nil
}

// scrollOffset is the scroll offset of node's scrollable area as clamped
// by an up-to-date layout (ScrollableArea::GetScrollOffset after
// UpdateStyleAndLayout), zero for a node with no box. With no layout
// updater the requested offset reads back as stored.
func (ctx *domContext) scrollOffset(node *html.Node) html.ScrollOffset {
	if ctx.updateLayout == nil {
		return nodeForScrolling(node).ScrollOffset
	}
	if box, ok := ctx.layoutBoxForScrolling(node); ok {
		return box.ScrollOffset
	}
	return html.ScrollOffset{}
}

// contentFrameDocument returns the nested document of an <iframe> or
// <object> (HTMLFrameOwnerElement's content frame), or nil.
func (e *elementAccessor) contentFrameDocument() *html.Document {
	if e.node.TagName == "iframe" || e.node.TagName == "object" {
		return e.node.NestedDocument
	}
	return nil
}

// newDOMRect builds a DOMRect-like object (core/geometry/dom_rect.idl @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for a rect with non-negative
// width and height.
func newDOMRect(vm *goja.Runtime, x, y, width, height float64) *goja.Object {
	rect := vm.NewObject()
	for _, p := range []struct {
		name string
		v    float64
	}{
		{"x", x}, {"y", y}, {"width", width}, {"height", height},
		{"left", x}, {"top", y}, {"right", x + width}, {"bottom", y + height},
	} {
		_ = rect.Set(p.name, p.v)
	}
	return rect
}

// getClientRectsFn implements Element.getClientRects (Element::
// getClientRects → GetClientRectsNoAdjustment → ClientQuads,
// core/dom/element.cc:3419-3487 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// element.idl:147). Layout is brought up to date first (Blink
// EnsurePaintLocationDataValidForNode), so it doubles as the scripted
// layout flush tests rely on. The result is a DOMRectList
// (core/geometry/dom_rect_list.idl @ the same SHA): indexed, with length
// and item(). An element with a box reports its border box in page
// coordinates; one without (display:none / display:contents, or no layout
// updater) reports an empty list. louis14 indexes one box per node, so an
// inline split across lines reports only its principal box. Boxes are
// placed with the viewport's scroll offset already applied (the
// LayoutView's scroll translation), so page coordinates are client
// coordinates.
func (e *elementAccessor) getClientRectsFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		vm := e.ctx.vm
		var rects []goja.Value
		if e.ctx.updateLayout != nil && e.node.Type == html.ElementNode {
			if box := e.ctx.updateLayout()[e.node]; box != nil {
				rects = append(rects, newDOMRect(vm, box.X, box.Y, box.Width, box.Height))
			}
		}
		return newIndexedList(vm, rects)
	}
}
