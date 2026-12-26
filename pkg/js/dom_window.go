package js

import (
	"slices"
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
// script of another origin (BindingSecurity).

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
		if parent := ctx.engine.parentDocument(doc); parent != nil {
			return ctx.windowProxy(parent)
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
	_ = window.DefineDataProperty("postMessage", newFunction(vm, "postMessage", 1, func(call goja.FunctionCall) goja.Value {
		ctx.postMessage(doc, call.Arguments)
		return goja.Undefined()
	}), goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
}

// registerWindowProxy defines the same on window, the object of ctx for the
// window of another document, doc, with the members registerGlobalWindow
// gives the global object.
func registerWindowProxy(ctx *domContext, window *goja.Object, doc *html.Document) {
	registerDOMWindow(ctx, window, doc)
	installFrameTree(ctx.vm, window, func() (*domContext, *html.Document) { return ctx, doc })
}

// registerNamedFrames takes the elements off the global object that a child
// frame of ctx's document hides by its name (windowProperties).
func registerNamedFrames(ctx *domContext) {
	for _, frame := range ctx.engine.scopedChildFrames(ctx.doc) {
		if name, _ := frame.owner.GetAttribute("name"); name != "" && ctx.unwrapNode(ctx.vm.Get(name)) != nil {
			_ = ctx.vm.GlobalObject().Delete(name)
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
			_ = holder.DefineDataProperty(name, value, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
		})
}

// topWindow returns the window of the top-level document of the page doc is
// shown in, null once its frame is gone (DOMWindow::top, dom_window.cc:419).
func (ctx *domContext) topWindow(doc *html.Document) goja.Value {
	if !ctx.engine.isAttached(doc) {
		return goja.Null()
	}
	return ctx.windowProxy(ctx.engine.page.doc)
}

// scopedChildFrames returns the child frames of doc its window shows: those
// whose owner is in no shadow tree, and none once the frame of doc itself is
// gone. Mirrors FrameTree::ScopedChildCount and ScopedChild
// (core/page/frame_tree.cc:174, :146 @ feb46ee8, :164, :136 @ a9f50e52).
func (l *eventLoop) scopedChildFrames(doc *html.Document) []childFrame {
	if !l.hasFrames || !l.isAttached(doc) {
		return nil
	}
	return slices.DeleteFunc(childFrames(doc), func(frame childFrame) bool { return frame.owner.IsInShadowTree() })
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
	frames := ctx.engine.scopedChildFrames(doc)
	if index, err := strconv.ParseUint(key, 10, 32); err == nil && strconv.FormatUint(index, 10) == key {
		if index < uint64(len(frames)) {
			return ctx.windowProxy(frames[index].doc)
		}
		return nil
	}
	for _, frame := range frames {
		if name, _ := frame.owner.GetAttribute("name"); name == key {
			return ctx.windowProxy(frame.doc)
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
