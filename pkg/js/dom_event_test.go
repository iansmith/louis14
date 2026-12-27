package js

import "testing"

// Every Blink reference in this file is at
// feb46ee808abee961e9321277b70b55697d3f8ad.

// The interfaces Event, CustomEvent and MessageEvent (core/dom/events/
// event.idl, custom_event.idl, core/events/message_event.idl), and
// document.createEvent (Document::createEvent, core/dom/document.cc).
func TestEventInterface(t *testing.T) { runChrome159Scenario(t, "event_interface") }

// EventTarget::dispatchEventForBindings (core/dom/events/event_target.cc:858)
// and the dispatch of EventDispatcher (core/dom/events/event_dispatcher.cc)
// of an event of script's.
func TestDispatchEvent(t *testing.T) { runChrome159Scenario(t, "dispatch_event") }

// The path of an event through shadow trees and slots, its target for the
// listeners of each tree, and what composedPath() tells them (EventPath,
// core/dom/events/event_path.cc; TreeScopeEventContext, core/dom/events/
// tree_scope_event_context.cc).
func TestDispatchEventInShadowTree(t *testing.T) { runChrome159Scenario(t, "dispatch_event_shadow") }
