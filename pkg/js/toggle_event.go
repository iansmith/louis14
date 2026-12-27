package js

import (
	"louis14/pkg/html"
	"louis14/pkg/js/bindings"

	"github.com/dop251/goja"
)

// Every Blink reference in this file is under third_party/blink/renderer/core/
// @ feb46ee808abee961e9321277b70b55697d3f8ad.

// toggleEvent is blink::ToggleEvent (events/toggle_event.h), reached through
// the generated binding of bindings.ToggleEvent. Its source is domEvent's
// relatedTarget too, which shapes its path (ToggleEvent::DispatchEvent,
// events/toggle_event.cc:82-89).
type toggleEvent struct {
	domEvent
	oldState, newState string
	source             *html.Node
}

var _ bindings.ToggleEvent = (*toggleEvent)(nil)

// InterfaceName makes a toggleEvent a jsbinding.ScriptWrappable.
func (ev *toggleEvent) InterfaceName() string { return "ToggleEvent" }

func (ev *toggleEvent) OldStateAttr() string { return ev.oldState }
func (ev *toggleEvent) NewStateAttr() string { return ev.newState }

// SourceAttr is the source for the listener that reads it, and for the
// document's where there is none (ToggleEvent::source, events/toggle_event.cc:
// 67-69, and Event::Retarget, dom/events/event.cc:296-307).
func (ev *toggleEvent) SourceAttr() bindings.Element {
	if ev.source == nil {
		return nil
	}
	ctx, current := ev.ctx, ev.currentTarget
	if current == nil || current == ctx.window {
		current = ctx.documentOf(ev.source).Root
	}
	return ctx.elementProxy(retarget(current.TreeScope(), ev.source))
}

// constructToggleEvent is the constructor (events/toggle_event.cc:36-49). The
// binding has converted the members of the dictionary, but for the source,
// for whose type it has no interface.
func (ctx *domContext) constructToggleEvent(typ string, init bindings.ToggleEventInit) *toggleEvent {
	ev := &toggleEvent{domEvent: ctx.makeDOMEventOf(typ, init.EventInit), oldState: *init.OldState, newState: *init.NewState}
	if source, ok := (*init.Source).(*goja.Object); ok {
		ev.source = ctx.unwrapNode(source)
		if ev.source == nil || ev.source.Type != html.ElementNode {
			throwTypeError(ctx.vm, failedToConstruct("ToggleEvent")+"Failed to read the 'source' property from 'ToggleEventInit': Failed to convert value to 'Element'.")
		}
		ev.relatedTarget = ev.source
	}
	return ev
}
