package js

import (
	"louis14/pkg/html"
	"louis14/pkg/js/bindings"

	"github.com/dop251/goja"
)

// eventTypeMessage mirrors event_type_names::kMessage.
const eventTypeMessage = "message"

// messageEvent is blink::MessageEvent (core/events/message_event.h @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), reached through the generated
// binding of bindings.MessageEvent.
//
// Not ported: message ports, of which an event has none, and userActivation,
// which is null.
type messageEvent struct {
	domEvent
	data                any
	origin, lastEventID string
	// source is the object of an event target, nil for none.
	source bindings.EventTarget
	// ports is the frozen array of the event's ports, made when it is first
	// read ([CachedAttribute]).
	ports goja.Value
}

// InterfaceName makes a messageEvent a jsbinding.ScriptWrappable.
func (ev *messageEvent) InterfaceName() string { return "MessageEvent" }

func (ev *messageEvent) DataAttr() any                               { return ev.data }
func (ev *messageEvent) OriginAttr() string                          { return ev.origin }
func (ev *messageEvent) LastEventIdAttr() string                     { return ev.lastEventID }
func (ev *messageEvent) SourceAttr() bindings.EventTarget            { return ev.source }
func (ev *messageEvent) UserActivationAttr() bindings.UserActivation { return nil }

func (ev *messageEvent) PortsAttr() any {
	if ev.ports == nil {
		ev.ports = ev.ctx.engine.cloneIntrinsics.call("frozenArray")
	}
	return ev.ports
}

// InitMessageEvent mirrors MessageEvent::initMessageEvent
// (message_event.cc:246-272 @ feb46ee8).
func (ev *messageEvent) InitMessageEvent(typ string, bubbles, cancelable bool, data any, origin, lastEventID string, source bindings.EventTarget, ports []bindings.MessagePort) {
	context := failedToExecute("initMessageEvent", "MessageEvent")
	if !ev.ctx.isEventTargetOrNil(source) {
		throwTypeError(ev.ctx.vm, context+"parameter 7 is not of type 'EventTarget'.")
	}
	if len(ports) > 0 {
		throwTypeError(ev.ctx.vm, context+"Failed to convert value to 'MessagePort'.")
	}
	if ev.isBeingDispatched() {
		return
	}
	ev.InitEvent(typ, bubbles, cancelable)
	ev.data, ev.origin, ev.lastEventID, ev.source, ev.ports = data, origin, lastEventID, source, nil
}

// constructMessageEvent is the constructor (message_event.cc:93 at both SHAs).
// The binding has converted the members of the dictionary, but for those of
// the types it has no interface for.
func (ctx *domContext) constructMessageEvent(typ string, init bindings.MessageEventInit) *messageEvent {
	vm, context := ctx.vm, failedToConstruct("MessageEvent")
	notConverted := func(member, iface string) {
		throwTypeError(vm, context+"Failed to read the '"+member+"' property from 'MessageEventInit': Failed to convert value to '"+iface+"'.")
	}
	if len(*init.Ports) > 0 {
		notConverted("ports", "MessagePort")
	}
	if !ctx.isEventTargetOrNil(*init.Source) {
		notConverted("source", "EventTarget")
	}
	if *init.UserActivation != nil {
		notConverted("userActivation", "UserActivation")
	}
	// Once every member is converted: MessageEvent::Create and IsValidSource
	// (message_event.cc:235-244 and :47-50 @
	// feb46ee808abee961e9321277b70b55697d3f8ad, :232-241 and :47-50 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 has no MessagePort and
	// no ServiceWorker.
	if source, ok := (*init.Source).(*goja.Object); ok && !ctx.isWindow(source) {
		throwTypeError(vm, context+"The optional 'source' property is neither a Window nor MessagePort.")
	}
	return &messageEvent{
		domEvent: ctx.makeDOMEventOf(typ, init.EventInit),
		data:     *init.Data, origin: *init.Origin, lastEventID: *init.LastEventId, source: *init.Source,
	}
}

// isEventTargetOrNil reports whether target is nil or the object of an
// EventTarget: a window, a document, or the wrapper of a node or of a
// FileReader, which stands in the cache as one (fileReader.target).
func (ctx *domContext) isEventTargetOrNil(target bindings.EventTarget) bool {
	if target == nil {
		return true
	}
	object, ok := target.(*goja.Object)
	return ok && (ctx.isWindow(object) || isProxyIn(ctx.documentProxies, object) || isProxyIn(ctx.cache, object))
}

// dispatchMessageEvent dispatches the event of a message at the window of
// ctx's document: data, from the window of the document source. Mirrors
// LocalDOMWindow::DispatchMessageEventWithOriginCheck
// (core/frame/local_dom_window.cc:1377 @ feb46ee8, :1376 @ a9f50e52), past
// the check of the origin, and MessageEvent::originForBindings
// (message_event.cc:412, :409), for which a local file's origin is "null".
func (ctx *domContext) dispatchMessageEvent(data goja.Value, source *html.Document) {
	ev := &messageEvent{
		domEvent: ctx.makeDOMEvent(eventTypeMessage, false, false, false),
		data:     data, origin: "null", source: ctx.windowProxy(source),
	}
	if origin := ctx.engine.securityOrigin(source); origin.Protocol() != "file" {
		ev.origin = serializedOrigin(origin)
	}
	ctx.dispatchDOMEvent(ctx.window, ev)
}
