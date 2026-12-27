package js

import (
	"fmt"

	"louis14/pkg/html"
	"louis14/pkg/js/bindings"

	"github.com/dop251/goja"
	"github.com/iansmith/catherine/jsbinding"
)

// Every Blink reference in this file is under
// third_party/blink/renderer/core/dom/ (one that starts with bindings/, under
// renderer/) @ feb46ee808abee961e9321277b70b55697d3f8ad.

// event is an object of Event or of an interface that inherits from it: a
// *domEvent or a struct that embeds one, such as *customEvent.
type event interface {
	bindings.Event
	jsbinding.ScriptWrappable
	// state is the blink::Event of the object.
	state() *domEvent
}

// domEvent is blink::Event (events/event.h). Script reaches it through the
// generated binding of bindings.Event. Its targets are the nodes that stand
// for them (eventTargetValue), nil for none.
type domEvent struct {
	jsbinding.WrapperCache
	ctx *domContext

	typ                           string
	bubbles, cancelable, composed bool
	timeStamp                     float64
	target, currentTarget         *html.Node
	eventPhase                    uint16
	// relatedTarget is the other node the event is about, for whose sake its
	// path may end early (shrinkForRelatedTarget): the source of a
	// ToggleEvent. nil for none.
	relatedTarget *html.Node
	// path is that of the last dispatch at a node.
	path                *eventPath
	stopped, stoppedNow bool
	defaultPrevented    bool
	// uninitialized is what document.createEvent returns before initEvent.
	uninitialized bool
	// isTrusted is whether the engine dispatched the event, not script.
	isTrusted bool
	// handlingPassive is whether a passive listener is running.
	handlingPassive bool
	// At a node that is its target an event runs the listeners that capture,
	// then the others. One of these is set for each of the two steps
	// (events/event.h:180-199).
	fireOnlyCaptureListenersAtTarget    bool
	fireOnlyNonCaptureListenersAtTarget bool
}

var (
	_ bindings.CustomEvent  = (*customEvent)(nil)
	_ bindings.MessageEvent = (*messageEvent)(nil)
)

// makeDOMEvent is the state of a new event, before anything dispatches it.
func (ctx *domContext) makeDOMEvent(typ string, bubbles, cancelable, composed bool) domEvent {
	return domEvent{ctx: ctx, typ: typ, bubbles: bubbles, cancelable: cancelable, composed: composed, timeStamp: ctx.now()}
}

// makeDOMEventOf is makeDOMEvent for a constructor of script's
// (Event::Event(type, initializer, time), events/event.cc:91-100).
func (ctx *domContext) makeDOMEventOf(typ string, init bindings.EventInit) domEvent {
	return ctx.makeDOMEvent(typ, *init.Bubbles, *init.Cancelable, *init.Composed)
}

// newDOMEvent creates an event of type typ for the engine to dispatch.
func (ctx *domContext) newDOMEvent(typ string, bubbles, cancelable bool) *domEvent {
	ev := ctx.makeDOMEvent(typ, bubbles, cancelable, false)
	return &ev
}

// now is what performance.now() returns.
func (ctx *domContext) now() float64 {
	if ctx.engine == nil {
		return 0
	}
	return frameTimeMs(ctx.engine.now)
}

// eventObject returns the object script has for ev.
func (ctx *domContext) eventObject(ev event) *goja.Object {
	return jsbinding.WrapAs[bindings.Event](ctx.bindings, ev).(*goja.Object)
}

func (ev *domEvent) state() *domEvent { return ev }

// InterfaceName makes a domEvent a jsbinding.ScriptWrappable.
func (ev *domEvent) InterfaceName() string { return "Event" }

func (ev *domEvent) TypeAttr() string                 { return ev.typ }
func (ev *domEvent) EventPhaseAttr() uint16           { return ev.eventPhase }
func (ev *domEvent) BubblesAttr() bool                { return ev.bubbles }
func (ev *domEvent) CancelableAttr() bool             { return ev.cancelable }
func (ev *domEvent) ComposedAttr() bool               { return ev.composed }
func (ev *domEvent) DefaultPreventedAttr() bool       { return ev.defaultPrevented }
func (ev *domEvent) IsTrustedAttr() bool              { return ev.isTrusted }
func (ev *domEvent) TimeStampAttr() float64           { return ev.timeStamp }
func (ev *domEvent) StopPropagation()                 { ev.stopped = true }
func (ev *domEvent) StopImmediatePropagation()        { ev.stopped, ev.stoppedNow = true, true }
func (ev *domEvent) TargetAttr() bindings.EventTarget { return ev.targetValue(ev.target) }
func (ev *domEvent) CurrentTargetAttr() bindings.EventTarget {
	return ev.targetValue(ev.currentTarget)
}
func (ev *domEvent) SrcElementAttr() bindings.EventTarget { return ev.TargetAttr() }

// targetValue is the object script has for target, nil for none.
func (ev *domEvent) targetValue(target *html.Node) bindings.EventTarget {
	if target == nil {
		return nil
	}
	return ev.ctx.eventTargetValue(target)
}

// PreventDefault cancels the event if it can be canceled and no passive
// listener is running (Event::preventDefault, events/event.cc:243-260).
func (ev *domEvent) PreventDefault() {
	if ev.cancelable && !ev.handlingPassive {
		ev.defaultPrevented = true
	}
}

// The legacy attributes returnValue and cancelBubble (events/event.cc:140-165,
// :412-415): neither undoes what it did.
func (ev *domEvent) ReturnValueAttr() bool { return !ev.defaultPrevented }
func (ev *domEvent) SetReturnValueAttr(value bool) {
	if !value {
		ev.PreventDefault()
	}
}
func (ev *domEvent) CancelBubbleAttr() bool { return ev.stopped }
func (ev *domEvent) SetCancelBubbleAttr(cancel bool) {
	if cancel {
		ev.stopped = true
	}
}

// isBeingDispatched mirrors Event::IsBeingDispatched (events/event.h:287).
func (ev *domEvent) isBeingDispatched() bool { return ev.eventPhase != bindings.EventNONE }

// InitEvent mirrors Event::initEvent (events/event.cc:121-138).
func (ev *domEvent) InitEvent(typ string, bubbles, cancelable bool) {
	if ev.isBeingDispatched() {
		return
	}
	ev.uninitialized = false
	ev.stopped, ev.stoppedNow = false, false
	ev.defaultPrevented = false
	ev.isTrusted = false
	ev.typ, ev.bubbles, ev.cancelable = typ, bubbles, cancelable
}

// ComposedPath mirrors Event::composedPath (events/event.cc:342-380). At the
// window it is the path of the last dispatch at a node, even when the event
// has been dispatched at the window since.
func (ev *domEvent) ComposedPath() []bindings.EventTarget {
	ctx, current := ev.ctx, ev.currentTarget
	var targets []*html.Node
	switch {
	case current == nil:
	case current == ctx.window && ev.path != nil:
		targets = ev.path.composedPath(ev.path.nodes[len(ev.path.nodes)-1].tree)
	case current == ctx.window, isEventTargetStandIn(current):
		targets = []*html.Node{current}
	default:
		for _, context := range ev.path.nodes {
			if context.node == current {
				targets = ev.path.composedPath(context.tree)
				break
			}
		}
	}
	path := make([]bindings.EventTarget, len(targets))
	for i, target := range targets {
		path[i] = ctx.eventTargetValue(target)
	}
	return path
}

// customEvent is blink::CustomEvent (events/custom_event.h).
type customEvent struct {
	domEvent
	detail any
}

// InterfaceName makes a customEvent a jsbinding.ScriptWrappable.
func (ev *customEvent) InterfaceName() string { return "CustomEvent" }

func (ev *customEvent) DetailAttr() any { return ev.detail }

// InitCustomEvent mirrors CustomEvent::initCustomEvent
// (events/custom_event.cc:66-74).
func (ev *customEvent) InitCustomEvent(typ string, bubbles, cancelable bool, detail any) {
	if ev.isBeingDispatched() {
		return
	}
	ev.InitEvent(typ, bubbles, cancelable)
	ev.detail = detail
}

// constructEvent is the constructor of an event interface, the one its second
// argument is the dictionary of, called with the arguments converted.
func (ctx *domContext) constructEvent(arguments []any) event {
	typ := arguments[0].(string)
	switch init := arguments[1].(type) {
	case bindings.EventInit:
		ev := ctx.makeDOMEventOf(typ, init)
		return &ev
	case bindings.CustomEventInit:
		return &customEvent{domEvent: ctx.makeDOMEventOf(typ, init.EventInit), detail: *init.Detail}
	case bindings.MessageEventInit:
		return ctx.constructMessageEvent(typ, init)
	case bindings.ToggleEventInit:
		return ctx.constructToggleEvent(typ, init)
	case bindings.ProgressEventInit:
		return &progressEvent{
			domEvent:         ctx.makeDOMEventOf(typ, init.EventInit),
			lengthComputable: *init.LengthComputable, loaded: *init.Loaded, total: *init.Total,
		}
	case bindings.TransitionEventInit:
		return &transitionEvent{ctx.makeAnimationFrameEvent("TransitionEvent", typ, init.EventInit, *init.PropertyName, *init.ElapsedTime, *init.PseudoElement, *init.Animation)}
	case bindings.AnimationEventInit:
		return &animationEvent{ctx.makeAnimationFrameEvent("AnimationEvent", typ, init.EventInit, *init.AnimationName, *init.ElapsedTime, *init.PseudoElement, *init.Animation)}
	}
	panic(fmt.Sprintf("js: no event interface is constructed with a %T", arguments[1]))
}

// createEvent is Document.createEvent (Document::createEvent,
// document.cc:6856-6878): an event of the interface with that name, which may
// be a legacy one (EventFactory, bindings/core/v8/event_factory.cc, whose
// names are in events/event_type_names.json5 and event_aliases), that is not
// initialized. Of the interfaces louis14 has, only the four here have such a
// name, and no other name is valid.
func (ctx *domContext) createEvent(call goja.FunctionCall) goja.Value {
	context := failedToExecute("createEvent", "Document")
	requireArgumentCount(ctx.vm, context, call.Arguments, 1)
	name := jsbinding.ToDOMString[string](ctx.bindings, toDOMString(ctx.vm, context, call.Arguments[0]))
	base := ctx.makeDOMEvent("", false, false, false)
	base.uninitialized = true
	var ev event
	switch asciiLower(name) {
	case "event", "events", "htmlevents", "svgevents":
		ev = &base
	case "customevent":
		ev = &customEvent{domEvent: base}
	case "messageevent":
		ev = &messageEvent{domEvent: base}
	case "transitionevent":
		ev = &transitionEvent{animationFrameEvent{domEvent: base}}
	default:
		ctx.throwNamedError("NotSupportedError", context+"The provided event type ('"+name+"') is invalid.")
	}
	return ctx.eventObject(ev)
}

// throwInitMemberNotConverted throws the TypeError of a constructor of the
// event interface name, for a member of its dictionary that is no object of
// iface, an interface the binding has no conversion to.
func (ctx *domContext) throwInitMemberNotConverted(name, member, iface string) {
	throwTypeError(ctx.vm, failedToConstruct(name)+"Failed to read the '"+member+"' property from '"+name+"Init': Failed to convert value to '"+iface+"'.")
}

// dispatchEventForBindings is EventTarget.dispatchEvent of target
// (EventTarget::dispatchEventForBindings, events/event_target.cc:858-881).
func (ctx *domContext) dispatchEventForBindings(target *html.Node, call goja.FunctionCall) goja.Value {
	context := failedToExecute("dispatchEvent", "EventTarget")
	requireArgumentCount(ctx.vm, context, call.Arguments, 1)
	ev, ok := ctx.bindings.Unwrap(call.Arguments[0]).(event)
	if !ok {
		throwTypeError(ctx.vm, context+"parameter 1 is not of type 'Event'.")
	}
	state := ev.state()
	if state.uninitialized {
		ctx.throwNamedError("InvalidStateError", context+"The event provided is uninitialized.")
	}
	if state.isBeingDispatched() {
		ctx.throwNamedError("InvalidStateError", context+"The event is already being dispatched.")
	}
	state.isTrusted = false
	ctx.dispatchEventInternal(target, ev)
	return ctx.vm.ToValue(!state.defaultPrevented)
}

// eventTargetOperation is an operation of EventTarget, and how many arguments
// it requires.
type eventTargetOperation struct {
	name   string
	length int
	run    func(ctx *domContext, target *html.Node, call goja.FunctionCall) goja.Value
}

// eventTargetOperations is the operations of EventTarget
// (events/event_target.idl), which every event target has. It is filled in
// init, since the operations refer to it: a listener can be given a document
// that is made for it.
var eventTargetOperations []eventTargetOperation

func init() {
	eventTargetOperations = []eventTargetOperation{
		{"addEventListener", 2, (*domContext).addEventListener},
		{"removeEventListener", 2, (*domContext).removeEventListener},
		{"dispatchEvent", 1, (*domContext).dispatchEventForBindings},
	}
}

// function returns the function of the operation for target.
func (op eventTargetOperation) function(ctx *domContext, target *html.Node) *goja.Object {
	return newFunction(ctx.vm, op.name, op.length, func(call goja.FunctionCall) goja.Value {
		return op.run(ctx, target, call)
	})
}
