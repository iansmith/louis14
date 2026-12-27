package js

import (
	"strconv"

	"louis14/pkg/html"
	"louis14/pkg/weborigin"

	"github.com/dop251/goja"
)

// This file is the part of DOMWindow (core/frame/dom_window.cc) that places a
// window in the frame tree of its page: parent, top, frames, length,
// window[i], window[name], frameElement and closed; postMessage is in
// post_message.go. A script context has these on its global object, the
// window of its own document, and on the objects it reaches the windows of
// other documents through (windowProxy). Lines of dom_window.cc,
// local_dom_window.cc and window.idl are cited @
// feb46ee808abee961e9321277b70b55697d3f8ad, then, where they differ, @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// Not ported: the SecurityError the other members of a window throw for a
// script of another origin (BindingSecurity); those of its Location do
// (location.requireSameOrigin).

// registerGlobalWindow gives the global object the members of a window that
// it keeps from one document of the engine to the next (installFrameTree).
func (e *Engine) registerGlobalWindow() {
	installFrameTree(e.vm, e.vm.GlobalObject(), func() (*domContext, *html.Document) {
		if e.ctx == nil {
			return nil, nil
		}
		return e.ctx, e.ctx.doc
	})
}

// registerDOMWindow defines on window, the window of doc, its place in the
// frame tree and postMessage. window is the global object of ctx or one of
// its window proxies; what the members return are objects of ctx.
//
//   - parent, frames, length and origin (window.idl:67, :62, :63, :101; :66,
//     :61, :62, :100) are [Replaceable].
//   - parent (dom_window.cc:408-417) is the window itself for a top-level
//     document, and null, as top is, once the frame is gone.
//   - frameElement (local_dom_window.cc:1505, window.idl:68, :67) has
//     [CheckSecurity=ReturnValue]: it is null for a script of another origin
//     than the element's document.
//   - closed (dom_window.cc:305) tells that the frame is gone.
func registerDOMWindow(ctx *domContext, window *goja.Object, doc *html.Document) {
	vm := ctx.vm
	defineReplaceableAttribute(vm, window, "parent", func() goja.Value {
		if !ctx.engine.isAttached(doc) {
			return goja.Null()
		}
		if owner := ctx.engine.frameOwner(doc); owner != nil {
			return ctx.windowProxy(owner.GetDocument())
		}
		return window
	})
	defineReplaceableAttribute(vm, window, "frames", func() goja.Value { return window })
	defineReplaceableAttribute(vm, window, "length", func() goja.Value {
		return vm.ToValue(len(ctx.engine.scopedChildFrames(doc)))
	})
	defineReplaceableAttribute(vm, window, "origin", func() goja.Value {
		return vm.ToValue(serializedOrigin(ctx.engine.securityOrigin(doc)))
	})
	defineReadOnlyAttribute(vm, window, goja.FLAG_TRUE, "frameElement", func() goja.Value {
		if owner := ctx.engine.frameOwner(doc); owner != nil && ctx.engine.isAttached(doc) && ctx.engine.isSameOrigin(ctx.doc, owner.GetDocument()) {
			return ctx.elementProxy(owner)
		}
		return goja.Null()
	})
	defineReadOnlyAttribute(vm, window, goja.FLAG_TRUE, "closed", func() goja.Value { return vm.ToValue(!ctx.engine.isAttached(doc)) })
	defineDataProperty(window, "postMessage", newFunction(vm, "postMessage", 1, func(call goja.FunctionCall) goja.Value {
		ctx.postMessage(doc, call.Arguments)
		return goja.Undefined()
	}))
}

// registerWindowProxy makes window the object of ctx for the window of
// another document, doc: it has the members registerGlobalWindow gives the
// global object, and those of the document (initializeWindowProxy). In a
// runtime with no Engine, which has no page, it has no place in a frame tree.
//
// The window is the frame's, and outlives doc: "The outer global proxy is
// reused across navigations" (bindings/core/v8/window_proxy.h:75).
func registerWindowProxy(ctx *domContext, window *goja.Object, doc *html.Document) {
	current := func() *html.Document { return doc }
	if ctx.engine != nil {
		current = func() *html.Document { return ctx.engine.currentDocument(doc) }
		installFrameTree(ctx.vm, window, func() (*domContext, *html.Document) { return ctx, current() })
	}
	registerWindowLocation(ctx, window, current)
	initializeWindowProxy(ctx, window, doc)
}

// initializeWindowProxy defines on window, one of ctx's window proxies, its
// document, doc, window and self referring back to itself, its place in the
// frame tree (registerDOMWindow) and the scrolling of its view
// (registerWindowScroll).
func initializeWindowProxy(ctx *domContext, window *goja.Object, doc *html.Document) {
	defineDataProperty(window, "document", ctx.documentProxy(doc))
	defineDataProperty(window, "window", window)
	defineDataProperty(window, "self", window)
	if ctx.engine != nil {
		registerDOMWindow(ctx, window, doc)
	}
	registerWindowScroll(ctx, window, doc)
	ctx.windowProxies[doc] = window
}

// navigateWindowProxies gives each window proxy of ctx whose frame a layout
// pass loaded another document into the members of that document's window.
// What it had of its own, script's properties included, goes: the global
// object behind the proxy is a new one. Mirrors LocalFrame::SetDOMWindow →
// WindowProxyManager::ClearForNavigation (core/frame/local_frame.cc:1171,
// :1121).
//
// Divergence: a property of script's that is not enumerable and has a symbol
// for its key stays. goja lists those through a call into the runtime only,
// which may be interrupted here (interruptScript).
func (ctx *domContext) navigateWindowProxies() {
	for doc, proxy := range ctx.windowProxies {
		current := ctx.engine.currentDocument(doc)
		if current == doc {
			continue
		}
		delete(ctx.windowProxies, doc)
		window := proxy.(*goja.Object)
		// An error is that of top or location, which stay.
		for _, name := range window.GetOwnPropertyNames() {
			_ = window.Delete(name)
		}
		for _, symbol := range window.Symbols() {
			_ = window.DeleteSymbol(symbol)
		}
		initializeWindowProxy(ctx, window, current)
	}
}

// registerNamedFrames takes the elements off the global object that a child
// frame of ctx's document hides by its name (windowProperties). It comes
// before registerDOMWindow, whose frameElement is an element too.
func registerNamedFrames(ctx *domContext) {
	global := ctx.vm.GlobalObject()
	for _, owner := range ctx.engine.scopedChildFrames(ctx.doc) {
		if name, _ := owner.GetAttribute("name"); name != "" && ctx.unwrapNode(global.Get(name)) != nil {
			_ = global.Delete(name)
		}
	}
}

// registerOnMessage defines window.onmessage, the event handler of the
// window for message events (WindowEventHandlers,
// core/frame/window_event_handlers.idl:38 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The content attribute of <body>
// is not ported.
func registerOnMessage(ctx *domContext) {
	defineAttribute(ctx.vm, ctx.vm.GlobalObject(), goja.FLAG_TRUE, "onmessage", func(goja.Value) *domContext { return ctx },
		func(ctx *domContext) goja.Value { return ctx.attributeEventListener(ctx.window, eventTypeMessage) },
		func(ctx *domContext, value goja.Value) {
			ctx.setAttributeEventListener(ctx.window, eventTypeMessage, value)
		})
}

// defineReadOnlyAttribute defines a read-only attribute of holder alone,
// whatever object it is read on.
func defineReadOnlyAttribute(vm *goja.Runtime, holder *goja.Object, configurable goja.Flag, name string, get func() goja.Value) {
	defineAttribute(vm, holder, configurable, name, func(goja.Value) *goja.Object { return holder },
		func(*goja.Object) goja.Value { return get() }, nil)
}

// defineReplaceableAttribute defines a [Replaceable] attribute of holder:
// assigning it replaces it with a data property of that value.
func defineReplaceableAttribute(vm *goja.Runtime, holder *goja.Object, name string, get func() goja.Value) {
	defineAttribute(vm, holder, goja.FLAG_TRUE, name, func(goja.Value) *goja.Object { return holder },
		func(*goja.Object) goja.Value { return get() },
		func(holder *goja.Object, value goja.Value) {
			defineDataProperty(holder, name, value)
		})
}

// defineDataProperty gives object an own property that script may write,
// list and delete. Unlike goja.Object.Set it does not look for the name in
// the prototype chain, where a window has its frames (windowProperties).
func defineDataProperty(object *goja.Object, name string, value goja.Value) {
	_ = object.DefineDataProperty(name, value, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
}

// topWindow returns the window of the top-level document of the page doc is
// shown in, null once its frame is gone (DOMWindow::top, dom_window.cc:419).
func (ctx *domContext) topWindow(doc *html.Document) goja.Value {
	if !ctx.engine.isAttached(doc) {
		return goja.Null()
	}
	return ctx.windowProxy(ctx.engine.page.doc)
}

// scopedChildFrames returns the owners of the child frames the window of doc
// shows: those in no shadow tree, and none once the frame of doc itself is
// gone. In a page with no frame it need not look for any, which a script that
// asks for a global that does not exist has it do. Mirrors
// FrameTree::ScopedChildCount and ScopedChild (core/page/frame_tree.cc:174,
// :146, :164, :136).
func (l *eventLoop) scopedChildFrames(doc *html.Document) []*html.Node {
	if len(l.frameOwners) == 0 || !l.isAttached(doc) {
		return nil
	}
	var owners []*html.Node
	doc.ForEachFrameOwner(func(owner *html.Node) {
		if !owner.IsInShadowTree() {
			owners = append(owners, owner)
		}
	})
	return owners
}

// windowProperties is the object in the prototype chain of a window that
// gives it its child frames, by index and by the name of their owners: a
// property the window has itself hides them. It stands in for the indexed
// getter (DOMWindow::AnonymousIndexedGetter, dom_window.cc:462), whose
// properties are the window's own in Blink, and for the named properties
// object's getter (WindowProperties::AnonymousNamedGetter,
// core/frame/window_properties.cc:22-62 at both SHAs), which finds a frame
// before an element. The elements with an id are properties of the global
// object itself (registerNamedElements), less those whose id is a frame's
// name (registerNamedFrames).
type windowProperties struct {
	// current returns the context the window is an object of, and the
	// window's document.
	current func() (*domContext, *html.Document)
}

// installFrameTree gives window the members that cannot be defined again for
// another document of its engine: top, which is [LegacyUnforgeable]
// (window.idl:64, :63), and a windowProperties object in its prototype
// chain. current is as in windowProperties; its context is nil before the
// engine has one.
func installFrameTree(vm *goja.Runtime, window *goja.Object, current func() (*domContext, *html.Document)) {
	defineReadOnlyAttribute(vm, window, goja.FLAG_FALSE, "top", func() goja.Value {
		ctx, doc := current()
		if ctx == nil {
			return window
		}
		return ctx.topWindow(doc)
	})
	properties := vm.NewDynamicObject(&windowProperties{current})
	_ = properties.SetPrototype(window.Prototype())
	_ = window.SetPrototype(properties)
}

// Get returns the window of the frame key names, or nil: ScopedChild finds
// the first with that name, and an empty name finds none.
func (p *windowProperties) Get(key string) goja.Value {
	ctx, doc := p.current()
	if ctx == nil || key == "" {
		return nil
	}
	owners := ctx.engine.scopedChildFrames(doc)
	if index, err := strconv.ParseUint(key, 10, 32); err == nil && strconv.FormatUint(index, 10) == key {
		if index < uint64(len(owners)) {
			return ctx.windowProxy(owners[index].NestedDocument)
		}
		return nil
	}
	for _, owner := range owners {
		if name, _ := owner.GetAttribute("name"); name == key {
			return ctx.windowProxy(owner.NestedDocument)
		}
	}
	return nil
}

func (p *windowProperties) Has(key string) bool { return p.Get(key) != nil }

// Set, Delete and Keys: the object has no properties of its own to change or
// list. Script does not reach it: an assignment to a window defines a
// property of the window.
func (p *windowProperties) Set(string, goja.Value) bool { return false }
func (p *windowProperties) Delete(string) bool          { return false }
func (p *windowProperties) Keys() []string              { return nil }

// isWindow reports whether object is a window: the global object, or the
// window of another document (windowProxy).
func (ctx *domContext) isWindow(object *goja.Object) bool {
	return object == ctx.vm.GlobalObject() || isProxyIn(ctx.windowProxies, object)
}

// isProxyIn reports whether object is one of proxies: the windowProxies,
// documentProxies or cache of a context.
func isProxyIn[K comparable](proxies map[K]goja.Value, object *goja.Object) bool {
	for _, proxy := range proxies {
		if proxy.SameAs(object) {
			return true
		}
	}
	return false
}

// securityOrigin returns the origin of doc, zero when it is not known: that
// of a page parsed from a string. A page that was loaded, not given its URL,
// has the origin its image fetcher requests with.
func (l *eventLoop) securityOrigin(doc *html.Document) weborigin.SecurityOrigin {
	origin := doc.SecurityOrigin()
	if origin.IsZero() && doc == l.page.doc {
		origin = imageRequest("", l.page.imageFetcher).RequestorOrigin
	}
	return origin
}

// isSameOrigin reports whether a and b are of one origin, as a page of an
// origin that is not known and its frames are.
func (l *eventLoop) isSameOrigin(a, b *html.Document) bool {
	originA, originB := l.securityOrigin(a), l.securityOrigin(b)
	return a == b || originA.IsSameOriginWith(originB) || originA.IsZero() && originB.IsZero()
}

// serializedOrigin is the string script sees of an origin: "null" for one
// that is not known, as for an opaque one.
func serializedOrigin(origin weborigin.SecurityOrigin) string {
	if origin.IsZero() {
		return "null"
	}
	return origin.ToString()
}
