package js

import (
	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// eventTypeMessage mirrors event_type_names::kMessage.
const eventTypeMessage = "message"

// messageEvent is a MessageEvent. Mirrors MessageEvent
// (core/events/message_event.h; message_event.idl:33-43 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Not ported: initMessageEvent, message ports and userActivation, which is
// null.
type messageEvent struct {
	*domEvent
	data        goja.Value
	origin      string
	lastEventID goja.Value
	source      goja.Value
	// ports is the frozen array of the event's ports, made when it is first
	// read ([CachedAttribute]).
	ports goja.Value
}

// registerMessageEvent defines the MessageEvent interface on the global
// object.
func registerMessageEvent(ctx *domContext) {
	const iface = "MessageEvent"
	vm := ctx.vm
	info := newWrapperTypeInfo(vm, iface, 1, func(arguments []goja.Value) *messageEvent {
		return ctx.constructMessageEvent(failedToConstruct(iface), arguments)
	})
	// The wrapper is one of Event too, whose members it inherits.
	_ = info.prototype.SetPrototype(ctx.eventType.prototype)
	info.wrapped = func(event *messageEvent, wrapper *goja.Object) {
		ctx.eventType.associate(wrapper, event.domEvent)
	}
	info.attribute("data", func(event *messageEvent) goja.Value { return event.data }, nil)
	info.attribute("origin", func(event *messageEvent) goja.Value { return vm.ToValue(event.origin) }, nil)
	info.attribute("lastEventId", func(event *messageEvent) goja.Value { return event.lastEventID }, nil)
	info.attribute("source", func(event *messageEvent) goja.Value { return event.source }, nil)
	info.attribute("ports", func(event *messageEvent) goja.Value {
		if event.ports == nil {
			event.ports = ctx.engine.cloneIntrinsics.call("frozenArray")
		}
		return event.ports
	}, nil)
	info.attribute("userActivation", func(*messageEvent) goja.Value { return goja.Null() }, nil)
	ctx.engine.messageEvents = info
}

// constructMessageEvent is the constructor (message_event.cc:93 at both
// SHAs), which reads the members of MessageEventInit after those of
// EventInit.
func (ctx *domContext) constructMessageEvent(context string, arguments []goja.Value) *messageEvent {
	const notConverted = "Failed to convert value to '"
	vm := ctx.vm
	requireArgumentCount(vm, context, arguments, 1)
	event := &messageEvent{
		domEvent: newUnwrappedEvent(toUSVString(vm, context, arguments[0]), false, false, goja.Null()),
		data:     goja.Null(), lastEventID: vm.ToValue(""), source: goja.Null(),
	}
	if len(arguments) < 2 {
		return event
	}
	init := toDictionary(vm, context, "MessageEventInit", arguments[1])
	base := init.inherited("EventInit")
	event.bubbles, _ = base.booleanMember("bubbles")
	event.cancelable, _ = base.booleanMember("cancelable")
	event.composed, _ = base.booleanMember("composed")

	if data := init.get("data"); !isUndefinedOrNull(data) {
		event.data = data
	}
	if id := init.get("lastEventId"); !isUndefined(id) {
		event.lastEventID = toDOMString(vm, init.memberContext("lastEventId"), id)
	}
	event.origin, _ = init.stringMember("origin")
	if ports := init.get("ports"); !isUndefined(ports) {
		forEachInSequence(vm, init.memberContext("ports"), ports, func(goja.Value) {
			init.throwForMember("ports", notConverted+"MessagePort'.")
		})
	}
	if source := init.get("source"); !isUndefinedOrNull(source) {
		if object, ok := source.(*goja.Object); !ok || !ctx.isEventTarget(object) {
			init.throwForMember("source", notConverted+"EventTarget'.")
		}
		event.source = source
	}
	if activation := init.get("userActivation"); !isUndefinedOrNull(activation) {
		init.throwForMember("userActivation", notConverted+"UserActivation'.")
	}
	// Once every member is converted: MessageEvent::Create and IsValidSource (message_event.cc:235-244 and
	// :47-50 @ feb46ee808abee961e9321277b70b55697d3f8ad, :232-241 and
	// :47-50 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 has no
	// MessagePort and no ServiceWorker.
	if source, ok := event.source.(*goja.Object); ok && !ctx.isWindow(source) {
		throwTypeError(vm, context+"The optional 'source' property is neither a Window nor MessagePort.")
	}
	return event
}

// isEventTarget reports whether object is an EventTarget: a window, a document, or
// the wrapper of a node or of a FileReader, which stands in the cache as one
// (fileReader.target).
func (ctx *domContext) isEventTarget(object *goja.Object) bool {
	return ctx.isWindow(object) || isProxyIn(ctx.documentProxies, object) || isProxyIn(ctx.cache, object)
}

// dispatchMessageEvent dispatches the event of a message at the window of
// ctx's document: data, from the window of the document source. Mirrors
// LocalDOMWindow::DispatchMessageEventWithOriginCheck
// (core/frame/local_dom_window.cc:1377 @ feb46ee8, :1376 @ a9f50e52), past
// the check of the origin, and MessageEvent::originForBindings
// (message_event.cc:412, :409), for which a local file's origin is "null".
func (ctx *domContext) dispatchMessageEvent(data goja.Value, source *html.Document) {
	event := &messageEvent{
		domEvent: newUnwrappedEvent(eventTypeMessage, false, false, ctx.vm.GlobalObject()),
		data:     data, origin: "null", lastEventID: ctx.vm.ToValue(""), source: ctx.windowProxy(source),
	}
	if origin := ctx.engine.securityOrigin(source); origin.Protocol() != "file" {
		event.origin = serializedOrigin(origin)
	}
	ctx.engine.messageEvents.wrap(event)
	ctx.dispatchDOMEvent(ctx.window, event.domEvent)
}
