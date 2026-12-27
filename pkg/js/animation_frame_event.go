package js

import (
	"fmt"
	"reflect"

	"louis14/pkg/html"
	"louis14/pkg/js/bindings"

	"github.com/dop251/goja"
)

// animationFrameEvent is what blink::TransitionEvent and AnimationEvent
// (core/events/transition_event.h, animation_event.h @
// feb46ee808abee961e9321277b70b55697d3f8ad) have in common. name is the
// property's or the animation's, and elapsedTime is in seconds.
type animationFrameEvent struct {
	domEvent
	name          string
	elapsedTime   float64
	pseudoElement string
	// animation is that of an event of the engine's. animationObject is what
	// script made its event with, or was given for animation when it first
	// read it, nil for neither.
	animation       *html.Animation
	animationObject goja.Value
}

// transitionEvent and animationEvent are reached through the generated
// bindings of bindings.TransitionEvent and bindings.AnimationEvent.
type (
	transitionEvent struct{ animationFrameEvent }
	animationEvent  struct{ animationFrameEvent }
)

var (
	_ bindings.TransitionEvent = (*transitionEvent)(nil)
	_ bindings.AnimationEvent  = (*animationEvent)(nil)
)

// InterfaceName makes each a jsbinding.ScriptWrappable.
func (ev *transitionEvent) InterfaceName() string { return "TransitionEvent" }
func (ev *animationEvent) InterfaceName() string  { return "AnimationEvent" }

func (ev *transitionEvent) PropertyNameAttr() string { return ev.name }
func (ev *animationEvent) AnimationNameAttr() string { return ev.name }

func (ev *animationFrameEvent) ElapsedTimeAttr() float64  { return ev.elapsedTime }
func (ev *animationFrameEvent) PseudoElementAttr() string { return ev.pseudoElement }

// PseudoTargetAttr is null: Chrome 159 gives neither event a pseudo-element
// (Event::pseudoTarget, core/dom/events/event.cc:437-466 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ev *animationFrameEvent) PseudoTargetAttr() bindings.CSSPseudoElement { return nil }

func (ev *animationFrameEvent) AnimationAttr() bindings.Animation {
	if ev.animationObject == nil {
		if ev.animation == nil {
			return nil
		}
		ev.animationObject = ev.ctx.animationWrapper(ev.animation)
	}
	return ev.animationObject
}

// isAnimation reports whether object is an Animation: one getAnimations()
// gives, or one animate() returned.
func isAnimation(object *goja.Object) bool {
	switch object.ExportType() {
	case reflect.TypeFor[*animationWrapper](), reflect.TypeFor[*animationAccessor]():
		return true
	}
	return false
}

// makeAnimationFrameEvent is the part of a constructor of script's that the
// two have in common (core/events/transition_event.cc:48-55,
// animation_event.cc:36-43 @ feb46ee808abee961e9321277b70b55697d3f8ad). The
// binding has converted the members of the dictionary, but for the animation,
// for whose type it has no interface.
func (ctx *domContext) makeAnimationFrameEvent(iface, typ string, init bindings.EventInit, name string, elapsedTime float64, pseudoElement string, animation bindings.Animation) animationFrameEvent {
	ev := animationFrameEvent{domEvent: ctx.makeDOMEventOf(typ, init), name: name, elapsedTime: elapsedTime, pseudoElement: pseudoElement}
	if object, ok := animation.(*goja.Object); ok {
		if !isAnimation(object) {
			ctx.throwInitMemberNotConverted(iface, "animation", "Animation")
		}
		ev.animationObject = object
	}
	return ev
}

// newAnimationFrameEvent is the event for the listeners of ctx's scripts of
// one the engine queued. Both kinds bubble and can be canceled
// (core/events/transition_event.cc:42, animation_event.cc:50 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) newAnimationFrameEvent(queued html.AnimationFrameEvent) event {
	base := ctx.makeDOMEvent(queued.EventType(), true, true, false)
	switch queued := queued.(type) {
	case *html.TransitionEvent:
		return &transitionEvent{animationFrameEvent{base, queued.PropertyName, queued.ElapsedTime.InSecondsF(), queued.PseudoElement, queued.Animation, nil}}
	case *html.AnimationEvent:
		return &animationEvent{animationFrameEvent{base, queued.AnimationName, queued.ElapsedTime.InSecondsF(), queued.PseudoElement, queued.Animation, nil}}
	}
	panic(fmt.Sprintf("js: no event interface for a %T", queued))
}
