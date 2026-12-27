package js

import (
	"slices"
	"testing"
)

// Every Blink reference in this file is at
// feb46ee808abee961e9321277b70b55697d3f8ad.

// The interfaces Event, CustomEvent and MessageEvent (core/dom/events/
// event.idl, custom_event.idl, core/events/message_event.idl), and
// document.createEvent (Document::createEvent, core/dom/document.cc).
func TestEventInterface(t *testing.T) {
	runChrome159Scenario(t, "event_interface", slices.Concat([]string{
		"TypeError: Illegal invocation;undefined", "TypeError: the value is not an object of the interface CustomEvent;undefined",
	}, eventBindingMessages)...)
}

// The interfaces ToggleEvent and ProgressEvent (core/events/toggle_event.idl,
// progress_event.idl), the source of a ToggleEvent for each listener
// (ToggleEvent::source, core/events/toggle_event.cc:63-65), and that the
// events of popovers and FileReaders are objects of the two.
func TestToggleAndProgressEvent(t *testing.T) {
	runChrome159Scenario(t, "toggle_progress_event", eventBindingMessages...)
}

// The interfaces TransitionEvent and AnimationEvent (core/events/
// transition_event.idl, animation_event.idl), and that the events of the
// page's transitions and animations are objects of the two.
func TestTransitionAndAnimationEvent(t *testing.T) {
	if err := runChrome159Page(t, "transition_animation_event", eventBindingMessages...); err != nil {
		t.Error(err)
	}
}

// EventTarget::dispatchEventForBindings (core/dom/events/event_target.cc:858)
// and the dispatch of EventDispatcher (core/dom/events/event_dispatcher.cc)
// of an event of script's.
func TestDispatchEvent(t *testing.T) { runChrome159Scenario(t, "dispatch_event") }

// The path of an event through shadow trees and slots, its target for the
// listeners of each tree, and what composedPath() tells them (EventPath,
// core/dom/events/event_path.cc; TreeScopeEventContext, core/dom/events/
// tree_scope_event_context.cc).
func TestDispatchEventInShadowTree(t *testing.T) { runChrome159Scenario(t, "dispatch_event_shadow") }

// The strings of an event, its type and that of a listener for it among them,
// are UTF-16: a surrogate that is not half of a pair is kept (AtomicString),
// but in a USVString.
func TestEventStrings(t *testing.T) { runChrome159Scenario(t, "event_strings") }

// eventBindingMessages are the messages of the TypeErrors that Chrome's
// bindings of the event interfaces throw, each followed by catherine's: pairs
// of runChrome159Scenario's.
var eventBindingMessages = func() []string {
	const (
		notAnObject = "the value is not an object"
		notAString  = "cannot convert a Symbol to a string"
		noArgument  = "1 argument required, but only 0 present."
		noArgument2 = "1 argument(s) required, but only 0 present"
	)
	messages := []string{"Illegal invocation", notAnObject + " of the interface Event"}
	for _, iface := range []string{"Event", "CustomEvent", "MessageEvent"} {
		construct, execute := "Failed to construct '"+iface+"': ", "Failed to execute 'init"+iface+"' on '"+iface+"': "
		messages = append(messages,
			construct+noArgument, iface+" constructor: "+noArgument2,
			execute+noArgument, iface+".init"+iface+": "+noArgument2,
			construct+"Please use the 'new' operator, this DOM object constructor cannot be called as a function.", "Class constructor cannot be invoked without 'new'",
			construct+"The provided value is not of type '"+iface+"Init'.", notAnObject+": it cannot be the dictionary "+iface+"Init",
			construct+"Cannot convert a Symbol value to a string", notAString,
			"Cannot set property isTrusted of #<"+iface+"> which has only a getter", "Cannot assign to read only property 'isTrusted'",
		)
	}
	// The members of MessageEventInit. An object that is not of the member's
	// type gets Chrome's message, from the engine.
	memberOf := func(iface, name string) string {
		return "Failed to construct '" + iface + "': Failed to read the '" + name + "' property from '" + iface + "Init': "
	}
	member := func(name string) string { return memberOf("MessageEvent", name) }
	loaded, total := memberOf("ProgressEvent", "loaded"), memberOf("ProgressEvent", "total")
	const nonFinite, notFinite = "The provided double value is non-finite.", " is not a finite floating-point value"
	for _, iface := range []string{"TransitionEvent", "AnimationEvent"} {
		messages = append(messages,
			"0 TypeError: "+memberOf(iface, "elapsedTime")+nonFinite, "0 TypeError: NaN"+notFinite,
			"1 TypeError: "+memberOf(iface, "elapsedTime")+nonFinite, "1 TypeError: Infinity"+notFinite,
			"2 TypeError: "+memberOf(iface, "animation")+"Failed to convert value to 'Animation'.", "2 TypeError: "+notAnObject,
			memberOf(iface, "pseudoElement")+"Cannot convert a Symbol value to a string", notAString,
		)
	}
	return append(messages,
		"Failed to execute 'initMessageEvent' on 'MessageEvent': parameter 7 is not of type 'EventTarget'.", notAnObject,
		member("ports")+"The provided value cannot be converted to a sequence.", "the value is not a sequence: it is not an object that can be iterated",
		"1 TypeError: "+member("ports")+"Failed to convert value to 'MessagePort'.", "1 TypeError: "+notAnObject,
		"4 TypeError: "+member("userActivation")+"Failed to convert value to 'UserActivation'.", "4 TypeError: "+notAnObject,
		member("origin")+"Cannot convert a Symbol value to a string", notAString,
		member("lastEventId")+"Cannot convert a Symbol value to a string", notAString,
		"4 TypeError: "+memberOf("ToggleEvent", "source")+"Failed to convert value to 'Element'.", "4 TypeError: "+notAnObject,
		memberOf("ToggleEvent", "oldState")+"Cannot convert a Symbol value to a string", notAString,
		"0 TypeError: "+loaded+nonFinite, "0 TypeError: NaN"+notFinite,
		"1 TypeError: "+loaded+nonFinite, "1 TypeError: Infinity"+notFinite,
		"2 TypeError: "+total+nonFinite, "2 TypeError: NaN"+notFinite,
		"3 TypeError: "+total+nonFinite, "3 TypeError: -Infinity"+notFinite,
		loaded+"Cannot convert", "Cannot convert",
	)
}()
