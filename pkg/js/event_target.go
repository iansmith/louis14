package js

import (
	"slices"

	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
	"github.com/iansmith/catherine/jsbinding"

	"louis14/pkg/html"
	"louis14/pkg/js/bindings"
)

// registeredEventListener is one addEventListener registration on a node:
// its callback, and the capture, once and passive options. Mirrors Blink's
// RegisteredEventListener (core/dom/events/registered_event_listener.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); signal is not ported. raw is
// kept so removeEventListener can match by JS identity. attribute marks the
// entry of an event handler IDL attribute (onload), which Blink also keeps in
// the listener list. uncompiled is the handler of an event handler content
// attribute before its first use: body is its source, and fn is nil until
// compileContentAttributeHandler gives it a function
// (JSEventHandlerForContentAttribute).
type registeredEventListener struct {
	raw        goja.Value
	fn         goja.Callable
	capture    bool
	once       bool
	passive    bool
	removed    bool
	attribute  bool
	uncompiled bool
	body       string
}

// eventListenerOption reads an option of addEventListener /
// removeEventListener's third argument: an object is an options dictionary
// (a Boolean wrapper object too, as WebIDL converts any object in the union
// to the dictionary); anything else converts to the boolean `capture`
// (EventTarget::addEventListener overloads, core/dom/events/event_target.cc:
// 547-599 @ feb46ee808abee961e9321277b70b55697d3f8ad). A `passive` left out
// is false: the default that is true for the touch and wheel events of the
// window, the document and <body> (SetDefaultAddEventListenerOptions,
// :471-524 there) is not ported.
func eventListenerOption(options goja.Value, name string) bool {
	if dictionary, ok := options.(*goja.Object); ok {
		options = dictionary.Get(name)
	} else if name != "capture" {
		return false
	}
	return options != nil && options.ToBoolean()
}

// eventListenerArguments converts the first two arguments of a call of method,
// addEventListener or removeEventListener: the event type, and the listener,
// which is an object or null or undefined (core/dom/events/event_target.idl @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) eventListenerArguments(method string, call goja.FunctionCall) (typ string, listener goja.Value) {
	context := failedToExecute(method, "EventTarget")
	requireArgumentCount(ctx.vm, context, call.Arguments, 2)
	typ = jsbinding.ToDOMString[string](ctx.bindings, toDOMString(ctx.vm, context, call.Arguments[0]))
	listener = call.Arguments[1]
	if _, isObject := listener.(*goja.Object); !isObject && !goja.IsNull(listener) && !goja.IsUndefined(listener) {
		throwTypeError(ctx.vm, context+"parameter 2 is not of type 'Object'.")
	}
	return typ, listener
}

// addEventListener registers call's (type, callback, options) on target,
// ignoring a registration with the same callback and capture flag. A callback
// that is an object and no function, whose handleEvent Blink calls, is not
// ported, and is ignored as null is. Mirrors
// EventTarget::AddEventListenerInternal (event_target.cc:583-) over
// EventListenerMap::Add.
func (ctx *domContext) addEventListener(target *html.Node, call goja.FunctionCall) goja.Value {
	typ, raw := ctx.eventListenerArguments("addEventListener", call)
	fn, callable := goja.AssertFunction(raw)
	options := call.Argument(2)
	listener := &registeredEventListener{
		raw:     raw,
		fn:      fn,
		capture: eventListenerOption(options, "capture"),
		once:    eventListenerOption(options, "once"),
		passive: eventListenerOption(options, "passive"),
	}
	if !callable {
		return goja.Undefined()
	}
	for _, l := range ctx.eventListeners[target][typ] {
		if !l.attribute && l.capture == listener.capture && l.raw.StrictEquals(raw) {
			return goja.Undefined()
		}
	}
	ctx.appendListener(target, typ, listener)
	return goja.Undefined()
}

// appendListener adds l to target's typ listeners, recording target's
// first registration so element load events fire in that order.
func (ctx *domContext) appendListener(target *html.Node, typ string, l *registeredEventListener) {
	if ctx.eventListeners == nil {
		ctx.eventListeners = make(map[*html.Node]map[string][]*registeredEventListener)
	}
	if ctx.eventListeners[target] == nil {
		ctx.eventListeners[target] = make(map[string][]*registeredEventListener)
		ctx.listenerTargets = append(ctx.listenerTargets, target)
	}
	ctx.eventListeners[target][typ] = append(ctx.eventListeners[target][typ], l)
}

// setAttributeEventListener sets target's event handler IDL attribute for
// typ (element.onload = value). A function replaces the handler's entry in
// place, or is appended as a new entry; anything else removes it. Mirrors
// EventTarget::SetAttributeEventListener (core/dom/events/
// event_target.cc:813-827 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) setAttributeEventListener(target *html.Node, typ string, value goja.Value) {
	var handler *registeredEventListener
	if fn, ok := goja.AssertFunction(value); ok {
		handler = &registeredEventListener{raw: value, fn: fn, attribute: true}
	}
	ctx.setAttributeListener(target, typ, handler)
}

// setAttributeListener makes handler target's event handler for typ: it
// takes the place of the handler's entry in the listener list, or is
// appended as a new entry; nil removes the entry.
func (ctx *domContext) setAttributeListener(target *html.Node, typ string, handler *registeredEventListener) {
	for _, l := range ctx.eventListeners[target][typ] {
		if l.attribute {
			if handler != nil {
				*l = *handler
			} else {
				ctx.removeRegisteredListener(target, typ, func(r *registeredEventListener) bool { return r == l })
			}
			return
		}
	}
	if handler != nil {
		ctx.appendListener(target, typ, handler)
	}
}

// eventHandlerContentAttributes maps an event handler content attribute to
// its event type: HTMLElement::EventNameForAttributeName (core/html/
// html_element.cc:840-846 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// limited to the handlers louis14 has an IDL attribute for.
var eventHandlerContentAttributes = map[string]string{
	"onload":  eventTypeLoad,
	"onerror": eventTypeError,
}

// reflectsWindowEventHandlers reports an element whose onload / onerror
// content attributes are the window's handlers, not its own: <body> and
// <frameset> (HTML's Window-reflecting body element event handler set;
// HTMLBodyElement::ParseAttribute sets them on the document's window).
// Engine.Execute runs <body onload> with the window load event.
func reflectsWindowEventHandlers(node *html.Node) bool {
	return node.TagName == "body" || node.TagName == "frameset"
}

// dispatchesLoadEvent reports whether element is one a load event is
// dispatched at once what it loads has loaded, other than an <img>, whose
// ImageLoader dispatches its own. Blink @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func dispatchesLoadEvent(element *html.Node) bool {
	if element.NamespaceURI() == html.SVGNamespaceURI {
		switch element.TagName {
		// An <svg> or a structurally external element (SVGElement::
		// SendSVGLoadEventIfPossible, core/svg/svg_element.cc:680-687;
		// SVGScriptElement::DispatchLoadEvent, core/svg/
		// svg_script_element.cc:210-211).
		case "svg", "image", "use":
			return true
		case "script":
			return isExternalScript(element)
		}
		return false
	}
	switch element.TagName {
	// HTMLFrameOwnerElement::DispatchLoad (core/html/
	// html_frame_owner_element.cc:606-608).
	case "iframe", "frame", "object", "embed":
		return true
	// core/html/html_link_element.cc:393; HTMLStyleElement::
	// DispatchPendingEvent (core/html/html_style_element.cc:104-111).
	case "link", "style":
		return true
	// HTMLScriptElement::DispatchLoadEvent (core/html/
	// html_script_element.cc:442-444), which ScriptLoader calls for an
	// external script only.
	case "script":
		return isExternalScript(element)
	}
	// <body> and <frameset> stand for the window: their onload IDL
	// attribute is the window's handler, which louis14 keeps on the element.
	return reflectsWindowEventHandlers(element)
}

// isExternalScript reports whether a <script> element names an external
// script: an HTML one by src, an SVG one by href.
func isExternalScript(script *html.Node) bool {
	if script.NamespaceURI() == html.SVGNamespaceURI {
		_, href := script.Attributes["href"]
		_, xlinkHref := script.Attributes["xlink:href"]
		return href || xlinkHref
	}
	_, src := script.Attributes["src"]
	return src
}

// hasEventHandlerContentAttribute reports whether element has an event
// handler content attribute of its own.
func hasEventHandlerContentAttribute(element *html.Node) bool {
	if reflectsWindowEventHandlers(element) {
		return false
	}
	for name := range eventHandlerContentAttributes {
		if _, ok := element.Attributes[name]; ok {
			return true
		}
	}
	return false
}

// parseEventHandlerAttribute reacts to node's content attribute name being
// set or removed: an event handler content attribute sets the element's
// handler for its event to an uncompiled handler of the attribute's value,
// or removes it with the attribute. Mirrors HTMLElement::ParseAttribute and
// SVGElement::ParseAttribute → SetAttributeEventListener(event,
// JSEventHandlerForContentAttribute::Create(...)) (core/html/
// html_element.cc:908-926, core/svg/svg_element.cc:507-515 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) parseEventHandlerAttribute(node *html.Node, name string) {
	typ, ok := eventHandlerContentAttributes[name]
	if !ok || reflectsWindowEventHandlers(node) {
		return
	}
	var handler *registeredEventListener
	if body, has := node.Attributes[name]; has {
		handler = &registeredEventListener{attribute: true, uncompiled: true, body: body}
	}
	ctx.setAttributeListener(node, typ, handler)
}

// parseEventHandlerAttributes parses the event handler content attributes
// of the elements of root's subtree and of the shadow trees and template
// contents in it, in tree order: what the parser, a fragment parse or a
// clone does as it sets each element's attributes
// (Element::AttributeChangedFromParserOrByCloning → ParseAttribute).
func (ctx *domContext) parseEventHandlerAttributes(root *html.Node) {
	for name := range eventHandlerContentAttributes {
		if _, ok := root.Attributes[name]; ok {
			ctx.parseEventHandlerAttribute(root, name)
		}
	}
	root.ForEachShadowIncludingChild(ctx.parseEventHandlerAttributes)
	if root.IsHTMLTemplateElement() {
		root.TemplateContent().ForEachShadowIncludingChild(ctx.parseEventHandlerAttributes)
	}
}

// compileContentAttributeHandler compiles an uncompiled handler of node on
// its first use: a function of the attribute's value whose one parameter is
// `event` (`evt` for an SVG element) and whose scope chain is the element,
// then its document, then the global. A body that does not parse leaves the
// handler null. Mirrors JSEventHandlerForContentAttribute::
// GetCompiledHandler (bindings/core/v8/
// js_event_handler_for_content_attribute.cc:75-260 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The form owner's scope
// (Step 5) is not ported. Blink compiles the body alone
// (ScriptCompiler::CompileFunction with the scope objects); here it is
// parsed alone, then compiled as the body of a function nested in two
// `with` statements.
func (ctx *domContext) compileContentAttributeHandler(node *html.Node, l *registeredEventListener) {
	l.uncompiled = false
	param := "event"
	if node.NamespaceURI() == html.SVGNamespaceURI {
		param = "evt"
	}
	// The value must be a function body on its own: wrapped in a function
	// alone, the program is that one function expression and nothing else.
	function := "function(" + param + "){" + l.body + "\n}"
	program, err := parser.ParseFile(nil, "", "("+function+")", 0)
	if err != nil || len(program.Body) != 1 {
		return
	}
	statement, ok := program.Body[0].(*ast.ExpressionStatement)
	if !ok {
		return
	}
	if _, ok := statement.Expression.(*ast.FunctionLiteral); !ok {
		return
	}
	// The scope objects are read from `arguments` so that the wrapper adds
	// no name of its own to the handler's scope.
	factory, err := ctx.vm.RunString("(function(){with(arguments[0]){with(arguments[1]){return " + function + "}}})")
	if err != nil {
		return
	}
	makeHandler, ok := goja.AssertFunction(factory)
	if !ok {
		return
	}
	handler, err := makeHandler(goja.Undefined(), ctx.vm.Get("document"), ctx.elementProxy(node))
	if err != nil {
		return
	}
	if fn, ok := goja.AssertFunction(handler); ok {
		l.raw, l.fn = handler, fn
	}
}

// hasEventListeners reports whether target has a typ listener or handler.
func (ctx *domContext) hasEventListeners(target *html.Node, typ string) bool {
	return len(ctx.eventListeners[target][typ]) > 0
}

// hasListenerType reports whether any target has a typ listener or handler:
// the document's html.Document.HasListenerType. Mirrors
// Document::HasListenerType (core/dom/document.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose flags
// Document::AddListenerTypeIfNeeded sets when a listener is added.
func (ctx *domContext) hasListenerType(typ string) bool {
	for _, target := range ctx.listenerTargets {
		if ctx.hasEventListeners(target, typ) {
			return true
		}
	}
	return false
}

// removeEventListener removes the registration of call's (type, callback)
// with the same capture flag. Mirrors EventTarget::removeEventListener
// (event_target.cc:728-770).
func (ctx *domContext) removeEventListener(target *html.Node, call goja.FunctionCall) goja.Value {
	typ, raw := ctx.eventListenerArguments("removeEventListener", call)
	capture := eventListenerOption(call.Argument(2), "capture")
	ctx.removeRegisteredListener(target, typ, func(l *registeredEventListener) bool {
		return !l.attribute && l.capture == capture && l.raw.StrictEquals(raw)
	})
	return goja.Undefined()
}

// removeRegisteredListener removes target's typ listeners that match,
// marking them removed so a dispatch in progress skips them.
func (ctx *domContext) removeRegisteredListener(target *html.Node, typ string, match func(*registeredEventListener) bool) {
	listeners := ctx.eventListeners[target][typ]
	kept := listeners[:0]
	for _, l := range listeners {
		if match(l) {
			l.removed = true
		} else {
			kept = append(kept, l)
		}
	}
	if len(listeners) > 0 {
		ctx.eventListeners[target][typ] = kept
	}
}

// eventTargetValue is the JS object for node: the global object for the
// window, a document's for its Document node, else node's proxy.
func (ctx *domContext) eventTargetValue(node *html.Node) goja.Value {
	if node == ctx.window {
		return ctx.vm.GlobalObject()
	}
	return ctx.nodeOrDocumentValue(node)
}

// dispatchEvent dispatches a typ event at target. No event louis14 dispatches
// this way can be canceled in Blink.
func (ctx *domContext) dispatchEvent(target *html.Node, typ string, bubbles bool) {
	ctx.dispatchDOMEvent(target, ctx.newDOMEvent(typ, bubbles, false))
}

// dispatchEventWithInit is dispatchEvent for an event of an interface with
// attributes of its own: init sets them on the event object before the
// dispatch. bubbles and cancelable are what the interface's constructor in
// Blink gives its events.
func (ctx *domContext) dispatchEventWithInit(target *html.Node, typ string, bubbles, cancelable bool, init func(event *goja.Object)) {
	ev := ctx.newDOMEvent(typ, bubbles, cancelable)
	init(ctx.eventObject(ev))
	ctx.dispatchDOMEvent(target, ev)
}

// dispatchDOMEvent dispatches ev, an event of the engine's own, at target
// (EventTarget::DispatchEvent, core/dom/events/event_target.cc:883-888 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) dispatchDOMEvent(target *html.Node, ev event) {
	ev.state().isTrusted = true
	ctx.dispatchEventInternal(target, ev)
}

// dispatchEventInternal dispatches ev at target. A target that is no node has
// no path, and its listeners run in the order they were added, whether they
// capture or not. Mirrors EventTarget::DispatchEventInternal
// (event_target.cc:890-901 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :870-881 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and Node's, which is
// EventDispatcher::Dispatch (core/dom/events/event_dispatcher.cc:219-299 @
// feb46ee8), with what DispatchEventPostProcess (:393-404, :582) leaves the
// event with.
func (ctx *domContext) dispatchEventInternal(target *html.Node, ev event) {
	state := ev.state()
	if target == ctx.window || isEventTargetStandIn(target) {
		state.target, state.eventPhase = target, bindings.EventATTARGET
		ctx.fireEventListeners(target, ev)
	} else {
		state.path = ctx.newEventPath(target, state.typ, state.composed, state.relatedTarget)
		if !state.stopped {
			ctx.dispatchAlongPath(state.path, ev)
		}
		state.stopped, state.stoppedNow = false, false
		state.target = state.path.windowTarget
	}
	state.currentTarget, state.eventPhase = nil, bindings.EventNONE
}

// dispatchAlongPath runs the listeners of the targets of path: those that
// capture from the window down to the event's target, then the others from the
// target up, for an event that does not bubble only those of a node that is
// its target, as the host of a shadow tree the event comes from is for its own
// tree; stopPropagation ends the dispatch after the current step. Event
// handler attributes run as entries of their target's list. Mirrors
// EventDispatcher::DispatchEventAtCapturing and DispatchEventAtBubbling
// (core/dom/events/event_dispatcher.cc:317-391 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) dispatchAlongPath(path *eventPath, ev event) {
	state := ev.state()
	fireAtWindow := func(phase uint16) {
		if path.window != nil {
			state.target, state.eventPhase = path.windowTarget, phase
			ctx.fireEventListeners(path.window, ev)
		}
	}
	fireAtWindow(bindings.EventCAPTURINGPHASE)
	for _, context := range slices.Backward(path.nodes) {
		if state.stopped {
			return
		}
		state.target, state.eventPhase = context.tree.target, bindings.EventCAPTURINGPHASE
		if context.node == state.target {
			state.eventPhase = bindings.EventATTARGET
			state.fireOnlyCaptureListenersAtTarget = true
		}
		ctx.fireEventListeners(context.node, ev)
		state.fireOnlyCaptureListenersAtTarget = false
	}
	for _, context := range path.nodes {
		if state.stopped {
			return
		}
		atTarget := context.node == context.tree.target
		if !atTarget && !state.bubbles {
			continue
		}
		state.target, state.eventPhase = context.tree.target, bindings.EventBUBBLINGPHASE
		if atTarget {
			state.eventPhase = bindings.EventATTARGET
			state.fireOnlyNonCaptureListenersAtTarget = true
		}
		ctx.fireEventListeners(context.node, ev)
		state.fireOnlyNonCaptureListenersAtTarget = false
	}
	if state.bubbles && !state.stopped {
		fireAtWindow(bindings.EventBUBBLINGPHASE)
	}
}

// shouldFire reports whether the listener is one for ev's phase. Mirrors
// RegisteredEventListener::ShouldFire (registered_event_listener.cc:84-98 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :85-99 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l *registeredEventListener) shouldFire(ev *domEvent) bool {
	switch {
	case ev.fireOnlyCaptureListenersAtTarget, ev.eventPhase == bindings.EventCAPTURINGPHASE:
		return l.capture
	case ev.fireOnlyNonCaptureListenersAtTarget, ev.eventPhase == bindings.EventBUBBLINGPHASE:
		return !l.capture
	}
	return true
}

// fireEventListeners calls node's listeners for ev in its phase (shouldFire), in
// registration order, with node as `this` and currentTarget. A listener
// removed while the event is dispatched does not run; a once listener is
// removed before it runs; an exception in one listener does not stop the
// others, and is dropped, where Blink reports it; none runs once one has
// removed the document's frame (canEnterScript). Mirrors EventTarget::FireEventListeners
// (event_target.cc:977-1113 @ feb46ee808abee961e9321277b70b55697d3f8ad).
//
// An event handler, unlike a listener, cancels the event by returning false
// (JSEventHandler::InvokeInternal, bindings/core/v8/js_event_handler.cc:
// 54-209 @ feb46ee808abee961e9321277b70b55697d3f8ad). Its special cases are
// for events louis14 does not dispatch: true cancels an ErrorEvent at the
// window, and any string a beforeunload event.
func (ctx *domContext) fireEventListeners(node *html.Node, ev event) {
	state := ev.state()
	state.currentTarget = node
	listeners := ctx.eventListeners[node][state.typ]
	shouldFire := func(l *registeredEventListener) bool { return l.shouldFire(state) }
	if !slices.ContainsFunc(listeners, shouldFire) || !ctx.canEnterScript() {
		return
	}
	currentTarget, object := ctx.eventTargetValue(node), ctx.eventObject(ev)
	for _, l := range slices.Clone(listeners) {
		if l.removed || !shouldFire(l) {
			continue
		}
		if state.stoppedNow || !ctx.canEnterScript() {
			break
		}
		if l.once {
			ctx.removeRegisteredListener(node, state.typ, func(r *registeredEventListener) bool { return r == l })
		}
		if l.uncompiled {
			ctx.compileContentAttributeHandler(node, l)
		}
		if l.fn == nil {
			// A content attribute whose body did not compile.
			continue
		}
		state.handlingPassive = l.passive
		result, err := l.fn(currentTarget, object)
		// A native function, such as Reflect.get, can return no value.
		if err == nil && l.attribute && result != nil && result.StrictEquals(ctx.vm.ToValue(false)) {
			state.PreventDefault()
		}
		state.handlingPassive = false
	}
}

// canEnterScript is Engine.canEnterScript for a context that may have no
// engine.
func (ctx *domContext) canEnterScript() bool {
	return ctx.engine == nil || ctx.engine.canEnterScript()
}

// eventTypeLoad and eventTypeError mirror event_type_names::kLoad and
// kError.
const (
	eventTypeLoad  = "load"
	eventTypeError = "error"
)

// dispatchWindowLoadEvent dispatches the load event at the window, with the
// document as its target. No document listener sees it. Mirrors
// LocalDOMWindow::DispatchLoadEvent (core/frame/local_dom_window.cc:
// 2308-2320 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose
// DispatchEvent(load_event, document()) leaves the event's current target and
// phase as they are.
func (ctx *domContext) dispatchWindowLoadEvent() {
	ev := ctx.newDOMEvent(eventTypeLoad, false, false)
	ev.isTrusted, ev.target, ev.eventPhase = true, ctx.doc.Root, bindings.EventATTARGET
	ctx.fireEventListeners(ctx.window, ev)
}

// The values of document.readyState (V8DocumentReadyState).
const (
	readyStateLoading     = "loading"
	readyStateInteractive = "interactive"
	readyStateComplete    = "complete"
)

// setReadyState sets document.readyState and, when it changes, dispatches
// readystatechange at the document. Mirrors Document::SetReadyState
// (core/dom/document.cc:1815-1854 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) setReadyState(state string) {
	document := ctx.vm.Get("document").ToObject(ctx.vm)
	if document.Get("readyState").String() == state {
		return
	}
	_ = document.Set("readyState", state)
	ctx.dispatchEvent(ctx.doc.Root, eventTypeReadystatechange, false)
}
