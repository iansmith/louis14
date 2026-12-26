package js

import (
	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"

	"louis14/pkg/html"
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

// Event phases (Event.eventPhase), as in core/dom/events/event.h.
const (
	eventPhaseNone      = 0
	eventPhaseCapturing = 1
	eventPhaseAtTarget  = 2
	eventPhaseBubbling  = 3
)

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

// addEventListener registers call's (type, callback, options) on target,
// ignoring a registration with the same callback and capture flag. Mirrors
// EventTarget::AddEventListenerInternal (event_target.cc:583-) over
// EventListenerMap::Add.
func (ctx *domContext) addEventListener(target *html.Node, call goja.FunctionCall) {
	if len(call.Arguments) < 2 {
		return
	}
	raw := call.Arguments[1]
	fn, ok := goja.AssertFunction(raw)
	if !ok {
		return
	}
	typ := call.Arguments[0].String()
	options := call.Argument(2)
	listener := &registeredEventListener{
		raw:     raw,
		fn:      fn,
		capture: eventListenerOption(options, "capture"),
		once:    eventListenerOption(options, "once"),
		passive: eventListenerOption(options, "passive"),
	}
	for _, l := range ctx.eventListeners[target][typ] {
		if !l.attribute && l.capture == listener.capture && l.raw.StrictEquals(raw) {
			return
		}
	}
	ctx.appendListener(target, typ, listener)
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
func (ctx *domContext) removeEventListener(target *html.Node, call goja.FunctionCall) {
	if len(call.Arguments) < 2 {
		return
	}
	typ := call.Arguments[0].String()
	raw := call.Arguments[1]
	capture := eventListenerOption(call.Argument(2), "capture")
	ctx.removeRegisteredListener(target, typ, func(l *registeredEventListener) bool {
		return !l.attribute && l.capture == capture && l.raw.StrictEquals(raw)
	})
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
// window, the document object for the Document node, else node's proxy.
func (ctx *domContext) eventTargetValue(node *html.Node) goja.Value {
	switch node {
	case ctx.window:
		return ctx.vm.GlobalObject()
	case ctx.doc.Root:
		return ctx.vm.Get("document")
	}
	return ctx.elementProxy(node)
}

// domEvent is an event: its JS object, and the state Blink's Event has for it
// (core/dom/events/event.h:374-401 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type domEvent struct {
	obj                           *goja.Object
	typ                           string
	bubbles, cancelable, composed bool
	target, currentTarget         goja.Value
	eventPhase                    int
	stopped, stoppedNow           bool
	defaultPrevented              bool
	// isTrusted is whether the engine dispatches the event, not script.
	isTrusted bool
	// handlingPassive is whether a passive listener is running.
	handlingPassive bool
	// At a node that is its target an event runs the listeners that capture,
	// then the others. One of these is set for each of the two steps
	// (event.h:180-199, :179-198 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	fireOnlyCaptureListenersAtTarget    bool
	fireOnlyNonCaptureListenersAtTarget bool
}

// newEventTypeInfo makes the prototype of events, with the members of Event
// the engine has (core/dom/events/event.idl:27-54 @
// feb46ee808abee961e9321277b70b55697d3f8ad). There is no Event interface
// object: the events script can make are those of MessageEvent, whose
// prototype inherits from this one.
func newEventTypeInfo(vm *goja.Runtime) *wrapperTypeInfo[domEvent] {
	const name = "Event"
	info := &wrapperTypeInfo[domEvent]{vm: vm, name: name, slot: goja.NewSymbol(name), prototype: vm.NewObject()}
	// isTrusted is [LegacyUnforgeable], an accessor of each event itself, for
	// which all events have one getter (in Chrome those of one interface).
	isTrusted := info.operation("get isTrusted", 0, func(ev *domEvent, _ goja.FunctionCall) goja.Value { return vm.ToValue(ev.isTrusted) })
	info.wrapped = func(ev *domEvent, wrapper *goja.Object) {
		ev.obj = wrapper
		_ = wrapper.DefineAccessorProperty("isTrusted", isTrusted, nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	info.attribute("type", func(ev *domEvent) goja.Value { return vm.ToValue(ev.typ) }, nil)
	info.attribute("target", func(ev *domEvent) goja.Value { return ev.target }, nil)
	info.attribute("currentTarget", func(ev *domEvent) goja.Value { return ev.currentTarget }, nil)
	info.attribute("eventPhase", func(ev *domEvent) goja.Value { return vm.ToValue(ev.eventPhase) }, nil)
	info.attribute("bubbles", func(ev *domEvent) goja.Value { return vm.ToValue(ev.bubbles) }, nil)
	info.attribute("cancelable", func(ev *domEvent) goja.Value { return vm.ToValue(ev.cancelable) }, nil)
	info.attribute("defaultPrevented", func(ev *domEvent) goja.Value { return vm.ToValue(ev.defaultPrevented) }, nil)
	info.attribute("composed", func(ev *domEvent) goja.Value { return vm.ToValue(ev.composed) }, nil)
	info.attribute("srcElement", func(ev *domEvent) goja.Value { return ev.target }, nil)
	for _, method := range []struct {
		name string
		run  func(ev *domEvent)
	}{
		{"stopPropagation", func(ev *domEvent) { ev.stopped = true }},
		{"stopImmediatePropagation", func(ev *domEvent) { ev.stopped, ev.stoppedNow = true, true }},
		{"preventDefault", (*domEvent).preventDefault},
	} {
		info.method(method.name, 0, func(ev *domEvent, _ goja.FunctionCall) goja.Value {
			method.run(ev)
			return goja.Undefined()
		})
	}
	return info
}

// newUnwrappedEvent is the state of an event of type typ before its dispatch
// at target; the interface of the event makes its JS object.
func newUnwrappedEvent(typ string, bubbles, cancelable bool, target goja.Value) *domEvent {
	return &domEvent{typ: typ, bubbles: bubbles, cancelable: cancelable, target: target, currentTarget: goja.Null()}
}

// newDOMEvent creates an event of type typ to dispatch at target.
func (ctx *domContext) newDOMEvent(typ string, bubbles, cancelable bool, target goja.Value) *domEvent {
	ev := newUnwrappedEvent(typ, bubbles, cancelable, target)
	ctx.eventType.wrap(ev)
	return ev
}

// preventDefault cancels the event if it can be canceled and no passive
// listener is running. Mirrors Event::preventDefault
// (core/dom/events/event.cc:243-260 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ev *domEvent) preventDefault() {
	if ev.cancelable && !ev.handlingPassive {
		ev.defaultPrevented = true
	}
}

// dispatchEvent dispatches a typ event at target. No event louis14 dispatches
// this way can be canceled in Blink.
func (ctx *domContext) dispatchEvent(target *html.Node, typ string, bubbles bool) {
	ctx.dispatchDOMEvent(target, ctx.newDOMEvent(typ, bubbles, false, ctx.eventTargetValue(target)))
}

// dispatchEventWithInit is dispatchEvent for an event of an interface with
// attributes of its own: init sets them on the event object before the
// dispatch. bubbles and cancelable are what the interface's constructor in
// Blink gives its events.
func (ctx *domContext) dispatchEventWithInit(target *html.Node, typ string, bubbles, cancelable bool, init func(event *goja.Object)) {
	ev := ctx.newDOMEvent(typ, bubbles, cancelable, ctx.eventTargetValue(target))
	init(ev.obj)
	ctx.dispatchDOMEvent(target, ev)
}

// dispatchDOMEvent dispatches ev at target along its ancestor path to the
// document and the window: capture listeners from the top down to the target,
// the target's listeners, then, if the event bubbles, bubble listeners back
// up; stopPropagation ends the dispatch after the current step. Mirrors
// EventDispatcher::Dispatch / DispatchEventAtCapturing /
// DispatchEventAtBubbling (core/dom/events/event_dispatcher.cc:181-370 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Event handler attributes run
// as entries of their target's list.
//
// The window is the last step of the path of an event whose path reaches
// the document, unless the event is a load event (WindowEventContext's
// constructor, core/dom/events/window_event_context.cc:39-58 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): its capture listeners run
// first and its other listeners last (WindowEventContext::
// HandleLocalEvents, :60-73, called at event_dispatcher.cc:305-308 and
// :371-374). A target that is no node has no path (dispatchEventInternal).
func (ctx *domContext) dispatchDOMEvent(target *html.Node, ev *domEvent) {
	ev.isTrusted = true
	if target == ctx.window || isEventTargetStandIn(target) {
		ctx.dispatchEventInternal(target, ev)
		return
	}
	var path []*html.Node
	for n := target; n != nil; n = n.Parent {
		path = append(path, n)
	}
	throughWindow := ev.typ != eventTypeLoad && path[len(path)-1] == ctx.doc.Root
	// After dispatch the event has no current target and phase NONE, and its
	// target is the WindowEventContext's, which a load event has none of
	// (EventDispatcher::DispatchEventPostProcess, event_dispatcher.cc:393-404,
	// :582, WindowEventContext's constructor, window_event_context.cc:40-62 @
	// feb46ee808abee961e9321277b70b55697d3f8ad); nor has one that ends at a
	// shadow root, which keeps its target here.
	defer func() {
		ev.currentTarget, ev.eventPhase = goja.Null(), eventPhaseNone
		if ev.typ == eventTypeLoad {
			ev.target = goja.Null()
		}
	}()
	if throughWindow {
		ctx.fireEventListeners(ctx.window, ev, eventPhaseCapturing)
		if ev.stopped {
			return
		}
	}
	for i := len(path) - 1; i >= 0; i-- {
		phase := eventPhaseCapturing
		if path[i] == target {
			phase = eventPhaseAtTarget
			ev.fireOnlyCaptureListenersAtTarget = true
		}
		ctx.fireEventListeners(path[i], ev, phase)
		ev.fireOnlyCaptureListenersAtTarget = false
		if ev.stopped {
			return
		}
	}
	for i, node := range path {
		phase := eventPhaseBubbling
		if i == 0 {
			phase = eventPhaseAtTarget
			ev.fireOnlyNonCaptureListenersAtTarget = true
		} else if !ev.bubbles {
			return
		}
		ctx.fireEventListeners(node, ev, phase)
		ev.fireOnlyNonCaptureListenersAtTarget = false
		if ev.stopped {
			return
		}
	}
	if ev.bubbles && throughWindow {
		ctx.fireEventListeners(ctx.window, ev, eventPhaseBubbling)
	}
}

// dispatchEventInternal dispatches ev at target, an event target that is no
// node: there is no path, and its listeners run in the order they were added,
// whether they capture or not. Mirrors EventTarget::DispatchEventInternal
// (event_target.cc:890-901 @ feb46ee808abee961e9321277b70b55697d3f8ad, :870-881 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) dispatchEventInternal(target *html.Node, ev *domEvent) {
	ctx.fireEventListeners(target, ev, eventPhaseAtTarget)
	ev.currentTarget, ev.eventPhase = goja.Null(), eventPhaseNone
}

// shouldFire reports whether the listener is one for ev's phase. Mirrors
// RegisteredEventListener::ShouldFire (registered_event_listener.cc:84-98 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :85-99 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l *registeredEventListener) shouldFire(ev *domEvent) bool {
	switch {
	case ev.fireOnlyCaptureListenersAtTarget, ev.eventPhase == eventPhaseCapturing:
		return l.capture
	case ev.fireOnlyNonCaptureListenersAtTarget, ev.eventPhase == eventPhaseBubbling:
		return !l.capture
	}
	return true
}

// fireEventListeners calls node's listeners for ev in phase (shouldFire), in
// registration order, with node as `this` and currentTarget. A listener
// removed while the event is dispatched does not run; a once listener is
// removed before it runs; an exception in one listener is reported and does
// not stop the others; none runs once one has removed the document's frame
// (canEnterScript). Mirrors EventTarget::FireEventListeners
// (event_target.cc:977-1113 @ feb46ee808abee961e9321277b70b55697d3f8ad).
//
// An event handler, unlike a listener, cancels the event by returning false
// (JSEventHandler::InvokeInternal, bindings/core/v8/js_event_handler.cc:
// 54-209 @ feb46ee808abee961e9321277b70b55697d3f8ad). Its special cases are
// for events louis14 does not dispatch: true cancels an ErrorEvent at the
// window, and any string a beforeunload event.
func (ctx *domContext) fireEventListeners(node *html.Node, ev *domEvent, phase int) {
	listeners := ctx.eventListeners[node][ev.typ]
	// eventTargetValue reads the global document, for which script can define a
	// getter.
	if len(listeners) == 0 || !ctx.canEnterScript() {
		return
	}
	ev.currentTarget, ev.eventPhase = ctx.eventTargetValue(node), phase
	for _, l := range append([]*registeredEventListener(nil), listeners...) {
		if l.removed || !l.shouldFire(ev) {
			continue
		}
		if ev.stoppedNow || !ctx.canEnterScript() {
			break
		}
		if l.once {
			ctx.removeRegisteredListener(node, ev.typ, func(r *registeredEventListener) bool { return r == l })
		}
		if l.uncompiled {
			ctx.compileContentAttributeHandler(node, l)
		}
		if l.fn == nil {
			// A content attribute whose body did not compile.
			continue
		}
		ev.handlingPassive = l.passive
		result, err := l.fn(ev.currentTarget, ev.obj)
		// A native function, such as Reflect.get, can return no value.
		if err == nil && l.attribute && result != nil && result.StrictEquals(ctx.vm.ToValue(false)) {
			ev.preventDefault()
		}
		ev.handlingPassive = false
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
	ev := ctx.newDOMEvent(eventTypeLoad, false, false, ctx.eventTargetValue(ctx.doc.Root))
	ev.isTrusted = true
	ctx.fireEventListeners(ctx.window, ev, eventPhaseAtTarget)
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
