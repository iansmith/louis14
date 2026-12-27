package css

import (
	"maps"
	"math"
	"slices"
	"sort"
	"strings"

	"louis14/pkg/html"
)

// CSS Transitions Level 1 and 2. All Blink citations are @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// A CSS transition is a CSSTransition object on the document timeline
// (html.CSSTransition) whose effect is a TransitionEffect. Each style recalc
// compares an element's old style with its new one and starts, keeps, cancels
// or finishes the element's transitions (calculateTransitionUpdate, a port of
// CSSAnimations::CalculateTransitionUpdate); each running transition's value
// at its current time is in the new style.
//
// Where the port sits. As in Blink, the update is part of the element's style
// resolution: styleResolver.resolveStyle resolves the element's base style,
// calculates and applies the update, and then applies the element's
// declarations again with the transitions' values above all others, before
// its font is built (StyleResolver::ResolveStyle and ApplyAnimatedStyle,
// core/css/resolver/style_resolver.cc:1367-1494 and :2565-2671). A var()
// reads a transitioned custom property, and a font-relative length, a child
// and a pseudo-element see the transitioned value, like any other. The CSS
// animations are applied there too, below the transitions
// (activeInterpolations), so the base style has none of them. An
// after-change style must not inherit the value an ancestor's transition or
// animation has reached; it is resolved separately when it would
// (transitionUpdateState.calculateAfterChangeStyle).
//
// A pseudo-element's transitions are updated when the layout tree is built,
// where its style is computed (ApplyPseudoElementTransitions).
//
// Differences from Blink, all recorded in the PR that introduced this file:
//
//   - A name in transition-property matches a computed-style key: a physical
//     longhand or `all`. Blink expands a shorthand to its longhands and maps a
//     logical longhand to its physical one
//     (CalculateTransitionUpdateForStandardProperty, :2847-2892).
//   - A property absent from either style does not transition; Blink compares
//     the initial value.
//   - Computed values are compared as text (ComputedTransitionValuesEqual
//     compares typed values).
//   - `transition: all` covers the longhands either style sets, not Blink's
//     PropertiesForTransitionAll list, and no custom property.
//   - Of transition-behavior: allow-discrete, only a transition of a property
//     that Blink does not interpolate (isInterpolable) and whose values are
//     lengths, numbers or colors is ported. Any other pair that does not
//     interpolate, as two keywords, never transitions. The value is read from
//     the longhand only, not from the `transition` shorthand, and the longhand
//     applies also when the shorthand comes after it.
//   - There are no registered custom properties (@property), and a custom
//     property transitions when its two values interpolate as a length, a
//     number or a color, as if it were registered with that syntax. Blink
//     starts no transition for an unregistered custom property unless
//     transition-behavior allows a discrete one (:2578-2580, :2651-2657).
//   - The cascade stores the `transition` shorthand unexpanded (as it did
//     before this port), so the transition list is read from the longhands
//     when transition-property is set and from the shorthand otherwise; a
//     longhand does not override part of a shorthand.
//   - A transition that finished leaves the element's transitions and no
//     longer applies, as in Blink, but script that seeks it back does not
//     bring its value back: only the element's transitions are sampled, not
//     an effect stack.

// resolvedTransition is one entry of a style's transition list: a property
// name (a longhand, `all` or `none`) with its timing and whether its
// transition-behavior is allow-discrete. Mirrors one index of
// Blink CSSTransitionData (core/animation/css/css_transition_data.h).
type resolvedTransition struct {
	property      string
	timing        Timing
	allowDiscrete bool
}

// resolveTransitions reads the transition-* longhands (falling back to the
// raw `transition` shorthand, which the cascade stores unexpanded) and
// builds the style's transition list, nil when the style has none.
// List-valued longhands repeat to the length of transition-property,
// mirroring Blink CSSTimingData::GetRepeated; the timing is
// CSSTransitionData::ConvertToTiming, whose fill mode is backwards so that a
// delay shows the start value (core/animation/css/css_transition_data.cc:24-30).
func resolveTransitions(style *Style) []resolvedTransition {
	props, durations, timingFns, delays := transitionLonghands(style)
	if len(props) == 0 {
		return nil
	}
	repeated := func(list []string, i int, def string) string {
		if len(list) == 0 {
			return def
		}
		return strings.TrimSpace(list[i%len(list)])
	}
	behaviors := SplitTopLevelCommas(getOr(style, "transition-behavior", "normal"))
	var out []resolvedTransition
	for i, p := range props {
		// The value keeps an alias ident; the transition is its target's
		// (ConsumeTransitionProperty, css_parsing_utils.cc:9612-9636).
		p = ResolveCSSPropertyID(strings.ToLower(strings.TrimSpace(p)))
		if p == "" {
			continue
		}
		out = append(out, resolvedTransition{
			property: p,
			timing: Timing{
				StartDelay:        parseTimeSeconds(repeated(delays, i, "0s"), 0),
				IterationDuration: parseTimeSeconds(repeated(durations, i, "0s"), 0),
				IterationCount:    1,
				Fill:              FillBackwards,
				TimingFunction:    parseTimingFunction(repeated(timingFns, i, "ease")),
			},
			allowDiscrete: strings.EqualFold(repeated(behaviors, i, "normal"), "allow-discrete"),
		})
	}
	return out
}

// transitionLonghands returns the four transition-* longhand lists. When the
// style carries only the unexpanded `transition` shorthand, it is parsed here
// with the CSS Transitions §2.5 <single-transition> grammar (`[ none |
// <single-transition-property> ] || <time> || <easing-function> || <time>` —
// first <time> is the duration, second the delay), the same token
// classification expandAnimationShorthand uses for the animation shorthand.
func transitionLonghands(style *Style) (props, durations, timingFns, delays []string) {
	if v, ok := style.Get("transition-property"); ok {
		props = SplitTopLevelCommas(v)
		durations = SplitTopLevelCommas(getOr(style, "transition-duration", "0s"))
		timingFns = SplitTopLevelCommas(getOr(style, "transition-timing-function", "ease"))
		delays = SplitTopLevelCommas(getOr(style, "transition-delay", "0s"))
		return props, durations, timingFns, delays
	}
	shorthand, ok := style.Get("transition")
	if !ok || strings.TrimSpace(shorthand) == "" {
		return nil, nil, nil, nil
	}
	for _, item := range SplitTopLevelCommas(shorthand) {
		prop := "all" // <single-transition-property> defaults to all
		duration := "0s"
		timingFn := "ease"
		delay := "0s"
		sawDuration := false
		sawTiming := false
		for _, tok := range splitTopLevelFields(strings.TrimSpace(item)) {
			switch {
			case isTimeToken(tok):
				if !sawDuration {
					duration = tok
					sawDuration = true
				} else {
					delay = tok
				}
			case isAnimationTimingFunctionToken(tok):
				if !sawTiming {
					timingFn = tok
					sawTiming = true
				}
			default:
				prop = tok
			}
		}
		props = append(props, prop)
		durations = append(durations, duration)
		timingFns = append(timingFns, timingFn)
		delays = append(delays, delay)
	}
	return props, durations, timingFns, delays
}

// transitionValuesInterpolable reports whether from and to interpolate as values
// of prop. The branches mirror interpolateValue's non-discrete paths. It does
// not say whether Blink interpolates prop at all: isInterpolable does. Both
// together are what InterpolationType::MaybeMergeSingles decides
// (core/animation/css/css_animations.cc:2623-2645 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func transitionValuesInterpolable(prop, from, to string, base *Style) bool {
	switch prop {
	case "filter", "backdrop-filter":
		_, ok := interpolateFilterValue(from, to, 0.5, base)
		return ok
	case "transform":
		_, ok := interpolateTransformList(from, to, 0.5, styleConversionData(base))
		return ok
	}
	if isColorProperty(prop) {
		_, ok1 := ParseColor(from)
		_, ok2 := ParseColor(to)
		if ok1 && ok2 {
			return true
		}
	}
	if _, ok := interpolateLengthPair(from, to, 0.5, base); ok {
		return true
	}
	if _, ok := interpolateBareNumber(from, to, 0.5); ok {
		return true
	}
	return false
}

// TransitionEffect is the effect of a CSS transition: one property, the two
// values it runs between and its timing. Mirrors the KeyframeEffect
// CSSAnimations::MaybeApplyPendingUpdate builds over a
// TransitionKeyframeEffectModel of two TransitionKeyframes
// (core/animation/css/css_animations.cc:2463-2476, :2771-2800); it implements
// html.AnimationEffect.
type TransitionEffect struct {
	// Property is the transitioned property.
	Property string
	// From and To are the start and end keyframes' values: the property's
	// before-change and after-change computed values.
	From, To string
	// Timing is the effect's specified timing (SpecifiedTiming()).
	Timing Timing

	// owner mirrors AnimationEffect::owner_, the effect's animation.
	owner *html.Animation
	// eventDelegate mirrors AnimationEffect::event_delegate_.
	eventDelegate *transitionEventDelegate
	// calculatedPhase and calculatedLocalTime mirror the phase and
	// local_time of AnimationEffect::calculated_, as of the last
	// UpdateInheritedTime.
	calculatedPhase     AnimationPhase
	calculatedLocalTime float64
}

// Attach mirrors AnimationEffect::Attach (core/animation/animation_effect.h).
func (e *TransitionEffect) Attach(owner *html.Animation) { e.owner = owner }

// UpdateInheritedTime mirrors AnimationEffect::UpdateInheritedTime
// (core/animation/animation_effect.cc:321-380): the effect's phase is
// calculated at inheritedTime, and the event delegate hears of it when the
// effect was cancelled and in every animation frame the animation may
// dispatch events in.
func (e *TransitionEffect) UpdateInheritedTime(inheritedTime html.AnimationTimeDelta, isIdle bool, reason html.TimingUpdateReason) {
	phase := PhaseNone
	if !isIdle {
		phase = e.Timing.ComputePhase(inheritedTime.InSecondsF())
	}
	// A cancelled effect fires the event condition before the calculated
	// timing is updated, so that the cancellation time can be determined.
	wasCanceled := phase != e.calculatedPhase && phase == PhaseNone
	if wasCanceled && e.eventDelegate != nil {
		e.eventDelegate.onEventCondition(e, phase)
	}
	e.calculatedPhase = phase
	if !isIdle {
		e.calculatedLocalTime = inheritedTime.InSecondsF()
	}
	if reason == html.TimingUpdateForAnimationFrame && (e.owner == nil || e.owner.IsEventDispatchAllowed()) {
		if e.eventDelegate != nil {
			e.eventDelegate.onEventCondition(e, phase)
		}
	}
}

// SetCancelTime completes html.AnimationEffect. A transition's cancel event
// takes its elapsed time from the effect's last calculated local time
// instead (transitionEventDelegate.onEventCondition).
func (e *TransitionEffect) SetCancelTime(html.AnimationTimeDelta) {}

// EndTime mirrors NormalizedTiming().end_time (html.AnimationEffect).
func (e *TransitionEffect) EndTime() html.AnimationTimeDelta {
	return html.AnimationTimeDelta(e.Timing.EndTime())
}

// IsCurrent mirrors AnimationEffect::IsCurrent
// (core/animation/animation_effect.h).
func (e *TransitionEffect) IsCurrent(inheritedTime html.AnimationTimeDelta) bool {
	return e.Timing.Resolve(inheritedTime.InSecondsF()).IsCurrent()
}

// IsInEffect mirrors AnimationEffect::IsInEffect
// (core/animation/animation_effect.h).
func (e *TransitionEffect) IsInEffect(inheritedTime html.AnimationTimeDelta) bool {
	return e.Timing.Resolve(inheritedTime.InSecondsF()).InEffect
}

// SpecifiedTiming returns the specified timing of effect, the content of an
// animation style created: a CSS animation's or a CSS transition's. Mirrors
// AnimationEffect::SpecifiedTiming() (core/animation/animation_effect.h); ok
// is false for any other effect.
func SpecifiedTiming(effect html.AnimationEffect) (timing Timing, ok bool) {
	switch effect := effect.(type) {
	case *ResolvedAnimation:
		return effect.Timing, true
	case *TransitionEffect:
		return effect.Timing, true
	}
	return Timing{}, false
}

// sample returns the transition's value at the animation's current time, and
// false when the effect is not in effect there: the animation is idle, or the
// transition is over (its fill is backwards only). base resolves the lengths
// the interpolation converts.
func (e *TransitionEffect) sample(base *Style) (string, bool) {
	progress, ok := e.progress()
	if !ok {
		return "", false
	}
	if !isInterpolable(e.Property) {
		// A discrete transition, of CSSDefaultInterpolationType.
		return flipAtMidpoint(e.From, e.To, progress), true
	}
	return interpolateValue(e.Property, e.From, e.To, progress, base), true
}

// progress mirrors AnimationEffect::Progress() (core/animation/
// animation_effect.h): the transformed progress at the animation's current
// time, unresolved when the effect is not in effect.
func (e *TransitionEffect) progress() (float64, bool) {
	if e.owner == nil {
		return 0, false
	}
	inheritedTime, ok := e.owner.CurrentTimeInternal()
	if !ok {
		return 0, false
	}
	rt := e.Timing.Resolve(inheritedTime.InSecondsF())
	if !rt.InEffect {
		return 0, false
	}
	return rt.Progress, true
}

// Transition event types (https://drafts.csswg.org/css-transitions-2/#transition-events).
const (
	eventTypeTransitionRun    = "transitionrun"
	eventTypeTransitionStart  = "transitionstart"
	eventTypeTransitionEnd    = "transitionend"
	eventTypeTransitionCancel = "transitioncancel"
)

// transitionEventDelegate queues a transition's events as its effect changes
// phase. Mirrors CSSAnimations::TransitionEventDelegate
// (core/animation/css/css_animations.h,
// core/animation/css/css_animations.cc:3590-3688).
type transitionEventDelegate struct {
	// transitionTarget is the transition's owning element, a pseudo-element
	// node for a pseudo-element's transition (transition_target_).
	transitionTarget *html.Node
	property         string
	previousPhase    AnimationPhase
	document         *html.Document
}

// hasListenerType mirrors GetDocument().HasListenerType(...).
func (d *transitionEventDelegate) hasListenerType(eventType string) bool {
	return d.document != nil && d.document.HasListenerType != nil && d.document.HasListenerType(eventType)
}

// startTimeFromDelay mirrors StartTimeFromDelay
// (core/animation/css/css_animations.cc): the part of the active interval a
// negative delay has already skipped.
func startTimeFromDelay(startDelay float64) float64 {
	if startDelay < 0 {
		return -startDelay
	}
	return 0
}

// onEventCondition mirrors
// CSSAnimations::TransitionEventDelegate::OnEventCondition
// (core/animation/css/css_animations.cc:3594-3672). louis14 plays every
// animation forwards, but a seek can move a transition back, so the backward
// branches are ported too.
func (d *transitionEventDelegate) onEventCondition(effect *TransitionEffect, currentPhase AnimationPhase) {
	if currentPhase == d.previousPhase {
		return
	}
	timing := effect.Timing

	if d.hasListenerType(eventTypeTransitionRun) {
		if d.previousPhase == PhaseNone {
			d.enqueueEvent(eventTypeTransitionRun, startTimeFromDelay(timing.StartDelay), effect.owner)
		}
	}

	if d.hasListenerType(eventTypeTransitionStart) {
		if (currentPhase == PhaseActive || currentPhase == PhaseAfter) &&
			(d.previousPhase == PhaseNone || d.previousPhase == PhaseBefore) {
			d.enqueueEvent(eventTypeTransitionStart, startTimeFromDelay(timing.StartDelay), effect.owner)
		} else if (currentPhase == PhaseActive || currentPhase == PhaseBefore) &&
			d.previousPhase == PhaseAfter {
			// If the transition is progressing backwards it is considered to
			// have started at the end position.
			d.enqueueEvent(eventTypeTransitionStart, timing.IterationDuration, effect.owner)
		}
	}

	if d.hasListenerType(eventTypeTransitionEnd) {
		if currentPhase == PhaseAfter &&
			(d.previousPhase == PhaseActive || d.previousPhase == PhaseBefore || d.previousPhase == PhaseNone) {
			d.enqueueEvent(eventTypeTransitionEnd, timing.IterationDuration, effect.owner)
		} else if currentPhase == PhaseBefore &&
			(d.previousPhase == PhaseActive || d.previousPhase == PhaseAfter) {
			// If the transition is progressing backwards it is considered to
			// have ended at the start position.
			d.enqueueEvent(eventTypeTransitionEnd, startTimeFromDelay(timing.StartDelay), effect.owner)
		}
	}

	if d.hasListenerType(eventTypeTransitionCancel) {
		if currentPhase == PhaseNone && d.previousPhase != PhaseAfter {
			// Per the css-transitions-2 spec, transitioncancel is fired with
			// the "active time of the animation at the moment it was
			// cancelled, calculated using a fill mode of both".
			both := timing
			both.Fill = FillBoth
			cancelActiveTime, _ := both.computeActiveTime(effect.calculatedLocalTime, d.previousPhase)
			d.enqueueEvent(eventTypeTransitionCancel, cancelActiveTime, effect.owner)
		}
	}

	d.previousPhase = currentPhase
}

// enqueueEvent mirrors CSSAnimations::TransitionEventDelegate::EnqueueEvent
// (core/animation/css/css_animations.cc:3674-3688): the event targets the
// transition target's originating element (GetEventTarget →
// EventPath::EventTargetRespectingTargetRules) and names the pseudo-element.
func (d *transitionEventDelegate) enqueueEvent(eventType string, elapsedTime float64, animation *html.Animation) {
	target := d.transitionTarget.OriginatingElement()
	if target == nil {
		// The pseudo-element was disposed of: Blink's event target is then
		// the detached pseudo-element itself, which no listener can reach.
		return
	}
	d.document.EnqueueAnimationFrameEvent(&html.TransitionEvent{
		Type:          eventType,
		Target:        target,
		PropertyName:  d.property,
		ElapsedTime:   html.AnimationTimeDelta(elapsedTime),
		PseudoElement: d.transitionTarget.PseudoElementNameForEvents(),
		Animation:     animation,
	})
}

// newTransition is a transition a style recalc decided to start. Mirrors
// CSSAnimationUpdate::NewTransition
// (core/animation/css/css_animation_update.h).
type newTransition struct {
	property                    string
	from, to                    string
	reversingAdjustedStartValue string
	reversingShorteningFactor   float64
	timing                      Timing
}

// transitionUpdate is what one element's style recalc decided about its
// transitions. Mirrors the transition part of CSSAnimationUpdate
// (core/animation/css/css_animation_update.h): new_transitions_,
// cancelled_transitions_ and finished_transitions_.
type transitionUpdate struct {
	newTransitions       map[string]*newTransition
	cancelledTransitions map[string]bool
	finishedTransitions  map[string]bool
}

// startTransition mirrors CSSAnimationUpdate::StartTransition.
func (u *transitionUpdate) startTransition(t *newTransition) {
	if u.newTransitions == nil {
		u.newTransitions = make(map[string]*newTransition)
	}
	u.newTransitions[t.property] = t
}

// unstartTransition mirrors CSSAnimationUpdate::UnstartTransition.
func (u *transitionUpdate) unstartTransition(property string) {
	delete(u.newTransitions, property)
}

// cancelTransition mirrors CSSAnimationUpdate::CancelTransition.
func (u *transitionUpdate) cancelTransition(property string) {
	if u.cancelledTransitions == nil {
		u.cancelledTransitions = make(map[string]bool)
	}
	u.cancelledTransitions[property] = true
}

// finishTransition mirrors CSSAnimationUpdate::FinishTransition.
func (u *transitionUpdate) finishTransition(property string) {
	if u.finishedTransitions == nil {
		u.finishedTransitions = make(map[string]bool)
	}
	u.finishedTransitions[property] = true
}

// sortedKeys returns m's keys in order. No Blink analog: it makes the order
// transitions are created and cancelled in independent of Go's map order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// transitionUpdateState is the state of one element's transition update.
// Mirrors CSSAnimations::TransitionUpdateState
// (core/animation/css/css_animations.h).
type transitionUpdateState struct {
	update           *transitionUpdate
	animatingElement *html.Node
	// resolver is the one of the style recalc that the update is part of.
	resolver *styleResolver
	// oldStyle is the element's computed style before this recalc.
	oldStyle *Style
	// baseStyle is the element's new style with none of its own animations
	// and transitions applied.
	baseStyle *Style
	// activeAnimations are the properties that the element's CSS animations
	// give a value now (CSSAnimationUpdate::ActiveInterpolationsForAnimations).
	activeAnimations map[string]bool
	// hasAnimatingAncestor is whether an element that animatingElement
	// inherits from has animations or transitions
	// (StyleRecalcContext::has_animating_ancestor).
	hasAnimatingAncestor bool
	// ensuredAfterChangeStyle is the after-change style once it had to be
	// resolved separately (Blink's after_change_style), nil until then.
	ensuredAfterChangeStyle *Style
	// ensuredAncestorStyles is what ensuredAfterChangeStyle inherits from.
	ensuredAncestorStyles map[*html.Node]*Style
	// activeTransitions is the element's CSSAnimations::transitions_.
	activeTransitions map[string]*html.RunningTransition
	// listedProperties collects the properties transition-property lists,
	// nil when it lists `all`.
	listedProperties map[string]bool
	// transitionData is the new style's transition list, nil for none
	// (which stands for `all 0s`).
	transitionData []resolvedTransition
}

// calculateTransitionUpdate decides which transitions of an element start, are
// cancelled and are finished by the change from its stored style to style, its
// new one before any of its transitions is applied. Mirrors
// CSSAnimations::CalculateTransitionUpdate
// (core/animation/css/css_animations.cc:2954-3064). louis14 has no
// animation-only style recalc, so animation_style_recalc is always false; an
// element styled for the first time, or not displayed by its previous recalc,
// has no old style and starts nothing.
func (r *styleResolver) calculateTransitionUpdate(animatingElement *html.Node, style *Style, activeAnimations map[string]bool) *transitionUpdate {
	update := &transitionUpdate{}
	oldStyle, _ := animatingElement.ComputedStyle.(*Style)
	var activeTransitions map[string]*html.RunningTransition
	if animatingElement.ElementAnimations != nil {
		activeTransitions = animatingElement.ElementAnimations.Transitions
	}
	transitionData := resolveTransitions(style)
	if transitionData == nil && len(activeTransitions) == 0 {
		return update
	}

	listedProperties := map[string]bool{}
	anyTransitionHadTransitionAll := false

	if oldStyle != nil {
		state := &transitionUpdateState{
			update:            update,
			animatingElement:  animatingElement,
			resolver:          r,
			oldStyle:          oldStyle,
			baseStyle:         style,
			activeAnimations:  activeAnimations,
			activeTransitions: activeTransitions,
			listedProperties:  listedProperties,
			transitionData:    transitionData,
		}
		for n := inheritanceParent(animatingElement); n != nil && !state.hasAnimatingAncestor; n = inheritanceParent(n) {
			state.hasAnimatingAncestor = hasRunningAnimations(styledElement(n))
		}
		if transitionData != nil {
			for transitionIndex, transition := range transitionData {
				if transition.property == "all" {
					anyTransitionHadTransitionAll = true
					// listed_properties is not needed (and is expensive to
					// build) for `all`.
					state.listedProperties = nil
				}
				calculateTransitionUpdateForProperty(state, transition.property, transitionIndex)
			}
		} else if len(activeTransitions) > 0 {
			// !transition_data implies transition: all 0s
			anyTransitionHadTransitionAll = true
			calculateTransitionUpdateForProperty(state, "all", 0)
		}
	}

	for _, property := range sortedKeys(activeTransitions) {
		if !anyTransitionHadTransitionAll && !listedProperties[property] {
			update.cancelTransition(property)
		} else if activeTransitions[property].Animation.Inactive() {
			update.finishTransition(property)
		}
	}
	return update
}

// calculateTransitionUpdateForProperty runs the update for one entry of
// transition-property. Mirrors CSSAnimations::CalculateTransitionUpdateForProperty
// → CalculateTransitionUpdateForStandardProperty / CalculateTransitionUpdateForAll
// (core/animation/css/css_animations.cc:2806-2952): `none` lists nothing,
// `all` runs every longhand either style sets (louis14's stand-in for
// PropertiesForTransitionAll), any other name runs that property.
func calculateTransitionUpdateForProperty(state *transitionUpdateState, property string, transitionIndex int) {
	switch property {
	case "none":
		return
	case "all":
		seen := make(map[string]bool, len(state.baseStyle.Properties))
		for prop := range state.baseStyle.Properties {
			seen[prop] = true
		}
		for prop := range state.oldStyle.baseComputedStyleOrThis().Properties {
			seen[prop] = true
		}
		for _, prop := range sortedKeys(seen) {
			if strings.HasPrefix(prop, "--") {
				continue
			}
			calculateTransitionUpdateForPropertyHandle(state, prop, transitionIndex)
		}
		return
	}
	calculateTransitionUpdateForPropertyHandle(state, property, transitionIndex)
}

// isAnimationAffectingProperty mirrors
// CSSAnimations::IsAnimationAffectingProperty
// (core/animation/css/css_animations.cc:3707-3709): the animation, transition
// and timeline properties themselves never transition. Every property with one
// of these prefixes is marked `is_animation_affecting` in css_properties.json5
// (@ feb46ee808abee961e9321277b70b55697d3f8ad). direction, writing-mode and the
// like are too; their values do not interpolate here and so never transition
// either.
func isAnimationAffectingProperty(property string) bool {
	for _, prefix := range []string{"animation", "transition", "scroll-timeline", "timeline-", "view-timeline"} {
		if strings.HasPrefix(property, prefix) {
			return true
		}
	}
	return false
}

// canCalculateTransitionUpdateForProperty mirrors
// CSSAnimations::CanCalculateTransitionUpdateForProperty
// (core/animation/css/css_animations.cc:2523-2539): a property a CSS
// animation animates now, or animated at the previous recalc, does not
// transition.
func canCalculateTransitionUpdateForProperty(state *transitionUpdateState, property string) bool {
	return !state.activeAnimations[property] &&
		!state.oldStyle.activeInterpolationsForAnimations[property]
}

// calculateTransitionUpdateForPropertyHandle decides whether property starts
// a transition, and cancels its running one when the after-change value moved
// away from that transition's end value. Mirrors
// CSSAnimations::CalculateTransitionUpdateForPropertyHandle
// (core/animation/css/css_animations.cc:2541-2804).
func calculateTransitionUpdateForPropertyHandle(state *transitionUpdateState, property string, transitionIndex int) {
	if state.listedProperties != nil {
		state.listedProperties[property] = true
	}
	if !canCalculateTransitionUpdateForProperty(state, property) {
		return
	}
	if isAnimationAffectingProperty(property) {
		return
	}
	if state.transitionData == nil && state.activeTransitions == nil {
		return
	}

	afterChangeStyle, styles := state.calculateAfterChangeStyle(property)
	afterChangeValue := transitionValue(state.animatingElement, afterChangeStyle, styles, property)

	runningTransition := state.activeTransitions[property]
	if runningTransition != nil {
		if afterChangeValue == runningTransition.To {
			return
		}
		state.update.cancelTransition(property)
	}

	// In the default configuration (transition: all 0s) we continue and
	// cancel transitions but do not start them.
	if state.transitionData == nil {
		return
	}

	beforeChangeValue := calculateBeforeChangeValue(state, property)
	if beforeChangeValue == afterChangeValue {
		return
	}
	// A value absent from either style has no computed value here to
	// interpolate from or to (see the file comment).
	if beforeChangeValue == "" || afterChangeValue == "" {
		state.update.unstartTransition(property)
		return
	}

	// If no smooth interpolation exists between the old and new values and
	// transition-behavior didn't indicate that we should do a discrete
	// transition, then don't start a transition.
	transition := state.transitionData[transitionIndex]
	if !isInterpolable(property) && !transition.allowDiscrete ||
		!transitionValuesInterpolable(property, beforeChangeValue, afterChangeValue, afterChangeStyle) {
		state.update.unstartTransition(property)
		return
	}

	// If we have multiple transitions on the same property, we will use the
	// last one since we iterate over them in order.
	timing := transition.timing
	if timing.StartDelay+timing.IterationDuration <= 0 {
		// We may have started a transition in a prior CSSTransitionData
		// update, this CSSTransitionData update needs to override them.
		state.update.unstartTransition(property)
		return
	}

	reversingAdjustedStartValue := beforeChangeValue
	reversingShorteningFactor := 1.0
	if runningTransition != nil && afterChangeValue == runningTransition.ReversingAdjustedStartValue {
		// Interrupted transition.
		if effect, ok := runningTransitionEffect(runningTransition); ok {
			if interruptedProgress, ok := effect.progress(); ok {
				reversingAdjustedStartValue = runningTransition.To
				reversingShorteningFactor = math.Min(math.Max(
					interruptedProgress*runningTransition.ReversingShorteningFactor+
						(1-runningTransition.ReversingShorteningFactor), 0), 1)
				timing.IterationDuration *= reversingShorteningFactor
				if timing.StartDelay < 0 {
					timing.StartDelay *= reversingShorteningFactor
				}
			}
		}
	}

	state.update.startTransition(&newTransition{
		property:                    property,
		from:                        beforeChangeValue,
		to:                          afterChangeValue,
		reversingAdjustedStartValue: reversingAdjustedStartValue,
		reversingShorteningFactor:   reversingShorteningFactor,
		timing:                      timing,
	})
}

// calculateAfterChangeStyle returns the after-change style to read property
// from, and the styles of the element's ancestors that go with it: baseStyle,
// unless the value it has for property is one that an animation or a transition
// of an ancestor gave. Mirrors CSSAnimations::CalculateAfterChangeStyle
// (core/animation/css/css_animations.cc:3293-3309).
func (state *transitionUpdateState) calculateAfterChangeStyle(property string) (*Style, map[*html.Node]*Style) {
	if state.hasAnimatingAncestor && state.ensuredAfterChangeStyle == nil {
		state.ensuredAfterChangeStyle = state.ensureAfterChangeStyleIfNecessary(property)
	}
	if state.ensuredAfterChangeStyle != nil {
		return state.ensuredAfterChangeStyle, state.ensuredAncestorStyles
	}
	return state.baseStyle, state.resolver.styles
}

// ensureAfterChangeStyleIfNecessary returns the element's after-change style,
// resolved separately, when an ancestor's animation or transition gives
// property the value that reached baseStyle, and nil otherwise. Mirrors
// CSSAnimations::EnsureAfterChangeStyleIfNecessary
// (core/animation/css/css_animations.cc:3235-3290).
func (state *transitionUpdateState) ensureAfterChangeStyleIfNecessary(property string) *Style {
	inherited := inheritableProperties[property] || isCustomProperty(property)
	if !inherited && len(state.baseStyle.explicitInheritance) == 0 {
		// The property value cannot possibly have been inherited.
		return nil
	}
	// The outermost ancestor with animations.
	var root *html.Node
	needsAfterChangeStyle := false
	styles := state.resolver.styles
	value := transitionValue(state.animatingElement, state.baseStyle, styles, property)
	for ancestor := inheritanceParent(state.animatingElement); ancestor != nil; ancestor = inheritanceParent(ancestor) {
		ancestorStyle := styles[ancestor]
		if ancestorStyle == nil {
			break
		}
		if !needsAfterChangeStyle && transitionValue(ancestor, ancestorStyle, styles, property) != value {
			// The property was overridden in the child, no need to look
			// further.
			break
		}
		if element := styledElement(ancestor); hasRunningAnimations(element) {
			root = ancestor
			if hasActiveInterpolation(element, styles[element], property) {
				needsAfterChangeStyle = true
			}
		}
		if !needsAfterChangeStyle && !inherited && len(ancestorStyle.explicitInheritance) == 0 {
			// The property value cannot possibly have been inherited as an
			// animated value.
			break
		}
	}
	if !needsAfterChangeStyle {
		return nil
	}
	return state.ensureAfterChangeStyle(root)
}

// ensureAfterChangeStyle resolves the element's style with no animation or
// transition on it and on its ancestors up to root, the outermost one that has
// any. Mirrors CSSAnimations::EnsureAfterChangeStyle and
// CollectAncestorsToEnsure
// (core/animation/css/css_animations.cc:3174-3233).
func (state *transitionUpdateState) ensureAfterChangeStyle(root *html.Node) *Style {
	r := state.resolver
	styles := r.ensureAncestorStyles(inheritanceParent(state.animatingElement), root)
	state.ensuredAncestorStyles = styles
	if state.animatingElement.IsPseudoElement() {
		return r.pseudoElementStyle(state.animatingElement, state.baseStyle, nil, styles[state.animatingElement.Parent]).baseComputedStyleOrThis()
	}
	return r.resolveBaseStyle(state.animatingElement, state.baseStyle.scopeFrame, styles)
}

// ensureAncestorStyles returns the styles that the after-change style of an
// element inherits from. parent is the element's inheritance parent, and root
// its outermost ancestor with an animation or a transition: the ancestors above
// root have their finished styles, those from root down to parent their
// after-change ones. These depend only on finished styles and on declarations,
// so they hold as long as the resolver, the transitions of pseudo-elements
// included. They must not be changed.
func (r *styleResolver) ensureAncestorStyles(parent, root *html.Node) map[*html.Node]*Style {
	styles := r.afterChangeStyles[root]
	if styles == nil {
		styles = make(map[*html.Node]*Style)
		for n := inheritanceParent(root); n != nil; n = inheritanceParent(n) {
			if style := r.styles[n]; style != nil {
				styles[n] = style
			}
		}
		if r.afterChangeStyles != nil {
			r.afterChangeStyles[root] = styles
		}
	}
	var ancestors []*html.Node
	// A fragment's document node may have no style: ask for its root element's.
	for n := parent; styles[styledElement(n)] == nil; n = inheritanceParent(n) {
		ancestors = append(ancestors, n)
		if n == root {
			break
		}
	}
	for _, n := range slices.Backward(ancestors) {
		element := styledElement(n)
		finished := r.styles[element]
		r.stats.ancestorsEnsured++
		afterChangeStyle := r.resolveBaseStyle(element, finished.scopeFrame, styles)
		// Root font units read the root element's finished style, not its
		// after-change one (ElementResolveContext's root_element_style_,
		// core/css/resolver/element_resolve_context.cc:111-115).
		afterChangeStyle.remFontSize, afterChangeStyle.rootFont = finished.remFontSize, finished.rootFont
		styles[element] = afterChangeStyle
		if element != n {
			if style := r.syntheticRootStyle(afterChangeStyle); style != nil {
				styles[n] = style
			}
		}
	}
	return styles
}

// pseudoElementStyle computes the style of the pseudo-element node pseudo as
// base, its base style, was, but with the values of transitions and against
// parentStyle, a style of its originating element.
func (r *styleResolver) pseudoElementStyle(pseudo *html.Node, base *Style, transitions map[string]string, parentStyle *Style) *Style {
	var active *activeInterpolations
	if transitions != nil {
		active = &activeInterpolations{base: base, transitions: transitions}
	}
	return computePseudoElementStyle(pseudo.Parent, strings.TrimPrefix(pseudo.TagName, "::"), r.stylesheets,
		nil, base.ViewportWidth, base.ViewportHeight, active, nil, parentStyle)
}

// styledElement returns the element whose style resolution gave n its style: n
// itself, or the root element for the document node of a fragment parse
// (syntheticRootStyle). No Blink analog, as there.
func styledElement(n *html.Node) *html.Node {
	if n.TagName == "document" && n.Parent == nil {
		return firstElementChild(n)
	}
	return n
}

// hasRunningAnimations reports whether element has CSS animations or
// transitions.
func hasRunningAnimations(element *html.Node) bool {
	animations := element.ElementAnimations
	return animations != nil && len(animations.CSSAnimations)+len(animations.Transitions) > 0
}

// hasActiveInterpolation reports whether an animation or a transition of
// element, whose style is style, gives property its value now
// (CSSAnimationUpdate::HasActiveInterpolationsForProperty,
// core/animation/css/css_animation_update.h:332-336).
func hasActiveInterpolation(element *html.Node, style *Style, property string) bool {
	if style.activeInterpolationsForAnimations[property] {
		return true
	}
	effect, ok := runningTransitionEffect(element.ElementAnimations.Transitions[property])
	if !ok {
		return false
	}
	_, ok = effect.progress()
	return ok
}

// calculateBeforeChangeValue returns property's value in the element's
// before-change style: the old style's base computed style with the element's
// running transitions sampled at their current time. Mirrors
// CSSAnimations::CalculateBeforeChangeStyle
// (core/animation/css/css_animations.cc:3066-3170), which builds the whole
// style lazily; louis14 reads the one property the caller compares.
func calculateBeforeChangeValue(state *transitionUpdateState, property string) string {
	// By calling GetBaseComputedStyleOrThis, we're using the style from the
	// previous frame if no base style is found.
	baseStyle := state.oldStyle.baseComputedStyleOrThis()
	if runningTransition := state.activeTransitions[property]; runningTransition != nil {
		if effect, ok := runningTransitionEffect(runningTransition); ok {
			if value, ok := effect.sample(baseStyle); ok {
				return value
			}
		}
	}
	// The style of a pseudo-element has no resolver.
	var styles map[*html.Node]*Style
	if baseStyle.resolver != nil {
		styles = baseStyle.resolver.styles
	}
	return transitionValue(state.animatingElement, baseStyle, styles, property)
}

// transitionValue is the value of property for a transition of node in style,
// its style in the recalc that gave its ancestors styles. For letter-spacing
// and word-spacing, `normal`, which a Style may also hold by holding nothing,
// is the zero pixels it is to a transition (spacingPixels); the computed value
// stays `normal`. Relative lengths, which a Style keeps as written, are px, as
// in a ComputedStyle: the styles of a frame before and after a new size differ
// in a `50vw`. They are px of the font of the element that declares the value,
// so that a new font size of node starts no transition of what node inherits.
// A custom property keeps its text.
//
// Divergence: a pseudo-element's style does not record what it declares
// (CascadedProps). So in its value of an inherited property the lengths that
// depend on its own font stay as written, and a new font size starts no
// transition of them; its value of another property counts as its own, though
// it may be an explicit `inherit`.
func transitionValue(node *html.Node, style *Style, styles map[*html.Node]*Style, property string) string {
	value := strings.TrimSpace(style.Properties[property])
	if isCustomProperty(property) {
		return value
	}
	if value == "" && isSpacingProperty(property) {
		value = absentPropertyInitialValues[property]
	}
	if mayHaveRelativeLength(value) {
		mayBeInherited := node.IsPseudoElement() && inheritableProperties[property]
		absolutizes := func(unit string) bool {
			// rem, rex, rch, ric, rlh and rcap are of the root element's font.
			ofOwnFont := isFontRelativeLength(unit) && unit[0] != 'r'
			return relativeLengthUnits[unit] && !(mayBeInherited && ofOwnFont)
		}
		absolute := absolutizeLengths(style, value, absolutizes)
		// Only a value that has a relative length needs its declaring element.
		if absolute != value {
			if declaring := declaringStyle(node, style, styles, property); declaring != style {
				absolute = absolutizeLengths(declaring, value, absolutizes)
			}
		}
		value = absolute
	}
	// The cascade computes the other line widths (computedLengthProperties)
	// and leaves this one as written.
	if property == "column-rule-width" {
		value, _ = computeLengthComponents(style, value, ClampLineWidth)
	}
	return spacingPixels(property, value)
}

// declaringStyle returns the style of the element whose declaration gave node,
// whose style is style, its value of property: node's own, or, for an inherited
// value, that of an ancestor in styles. No Blink analog: a ComputedStyle holds
// computed lengths, a Style inherits most of them as written.
func declaringStyle(node *html.Node, style *Style, styles map[*html.Node]*Style, property string) *Style {
	value, _ := style.Get(property)
	for style.explicitInheritance[property] || inheritableProperties[property] && !style.CascadedProps[property] {
		node = inheritanceParent(node)
		// An ancestor with another value is one that an animation gave it.
		parent := styles[node]
		if parent == nil {
			break
		}
		inherited, ok := parent.Get(property)
		if !ok && slices.Contains(borderRadiusLonghands, property) {
			inherited, _ = parent.Get("border-radius") // held whole (expandBorderRadiusProperty)
		}
		if inherited != value {
			break
		}
		style = parent
	}
	return style
}

// mayHaveRelativeLength reports whether value can hold a relative length: a
// digit with a unit other than `px` after it. It saves tokenizing the
// keywords, numbers and pixels that most values are. The unit may start with an
// escape.
func mayHaveRelativeLength(value string) bool {
	for i := 1; i < len(value); i++ {
		if isASCIIDigit(value[i-1]) && (isASCIILetter(value[i]) || value[i] == '\\') &&
			!strings.HasPrefix(value[i:], "px") {
			return true
		}
	}
	return false
}

// maybeApplyPendingTransitionUpdate applies update to animatingElement's
// transitions: cancelled and finished ones leave the element's map, new ones
// become CSSTransition objects on the document's timeline. Mirrors the
// transition part of CSSAnimations::MaybeApplyPendingUpdate
// (core/animation/css/css_animations.cc:2416-2497). louis14 has no
// compositor, so no transition is retargeted on it.
func maybeApplyPendingTransitionUpdate(animatingElement *html.Node, update *transitionUpdate, document *html.Document) {
	if len(update.newTransitions) == 0 && len(update.cancelledTransitions) == 0 && len(update.finishedTransitions) == 0 {
		return
	}
	if animatingElement.ElementAnimations == nil {
		animatingElement.ElementAnimations = &html.ElementAnimations{}
	}
	elementAnimations := animatingElement.ElementAnimations

	for _, property := range sortedKeys(update.cancelledTransitions) {
		animation := elementAnimations.Transitions[property].Animation
		delete(elementAnimations.Transitions, property)
		animation.ClearOwningElement()
		animation.Cancel()
		animation.Update(html.TimingUpdateOnDemand)
	}

	for property := range update.finishedTransitions {
		// This transition can also be cancelled and finished at the same
		// time.
		delete(elementAnimations.Transitions, property)
	}

	if len(update.newTransitions) > 0 {
		document.IncrementTransitionGeneration()
	}

	for _, property := range sortedKeys(update.newTransitions) {
		transition := update.newTransitions[property]
		effect := &TransitionEffect{
			Property: property,
			From:     transition.from,
			To:       transition.to,
			Timing:   transition.timing,
			eventDelegate: &transitionEventDelegate{
				transitionTarget: animatingElement,
				property:         property,
				previousPhase:    PhaseNone,
				document:         document,
			},
			calculatedPhase: PhaseNone,
		}
		animation := html.NewCSSTransition(document.Timeline(), effect, animatingElement, document.TransitionGeneration(), property)
		animation.Play()
		animation.Update(html.TimingUpdateOnDemand)

		if elementAnimations.Transitions == nil {
			elementAnimations.Transitions = make(map[string]*html.RunningTransition)
		}
		elementAnimations.Transitions[property] = &html.RunningTransition{
			Animation:                   animation,
			From:                        transition.from,
			To:                          transition.to,
			ReversingAdjustedStartValue: transition.reversingAdjustedStartValue,
			ReversingShorteningFactor:   transition.reversingShorteningFactor,
		}
	}
}

// updateTransitions runs the transition update of animatingElement's style
// recalc and returns the values its running transitions have then, by
// property, nil for none. style is its new style with none of its animations
// and transitions applied, and activeAnimations are the properties that its CSS
// animations give a value now. Blink applies the update in
// Element::RecalcOwnStyle (MaybeApplyPendingUpdate), after the style
// resolution that calculated it and took the values from it
// (CSSAnimations::CalculateTransitionActiveInterpolations,
// core/animation/css/css_animations.cc:3436-3473); here it is applied first,
// and the values are read from the running transitions.
func (r *styleResolver) updateTransitions(animatingElement *html.Node, style *Style, activeAnimations map[string]bool) map[string]string {
	update := r.calculateTransitionUpdate(animatingElement, style, activeAnimations)
	maybeApplyPendingTransitionUpdate(animatingElement, update, r.timeline.GetDocument())
	if animatingElement.ElementAnimations == nil {
		return nil
	}
	var values map[string]string
	for property, running := range animatingElement.ElementAnimations.Transitions {
		// An animation of the property wins.
		if activeAnimations[property] {
			continue
		}
		if value, ok := activeTransitionValue(running, style); ok {
			if values == nil {
				values = make(map[string]string)
			}
			values[property] = value
		}
	}
	return values
}

// applyTransitionValues gives s the values its element's running transitions
// have now for the properties of phase, over every other declaration,
// !important ones included (CSS Cascade 5 §6.1). The custom properties among
// them are in the cascade already (styleCascade.resolveCustomProperty).
func (s *Style) applyTransitionValues(values map[string]string, phase interpolationPhase) {
	for _, property := range sortedKeys(values) {
		if isCustomProperty(property) || interpolationPhaseOf(property) != phase {
			continue
		}
		value := values[property]
		if property == "font-size" {
			cssFontSizeInterpolationType{}.applyStandardPropertyValue(s, value)
		} else {
			s.Properties[property] = value
		}
		s.setCascadePosition(property, cascadeRankTransition)
	}
}

// keepBaseComputedStyle makes s, the style of an element with the values of
// its animations and of transitions, keep base, its style without them: the
// next recalc's before-change style starts from base. A transition declares
// nothing, so what the element declares or inherits explicitly is what base
// says for the properties of transitions. An animation's value is of the
// cascade, and may be `inherit`.
func (s *Style) keepBaseComputedStyle(base *Style, transitions map[string]string) {
	s.baseComputedStyle = base
	s.CascadedProps = replaceEntries(s.CascadedProps, base.CascadedProps, transitions)
	s.explicitInheritance = replaceEntries(s.explicitInheritance, base.explicitInheritance, transitions)
}

// replaceEntries returns set with its entries for the keys of transitions
// replaced by those of other. It does not change set.
func replaceEntries(set, other map[string]bool, transitions map[string]string) map[string]bool {
	if len(transitions) == 0 {
		return set
	}
	set = maps.Clone(set)
	for property := range transitions {
		switch {
		case !other[property]:
			delete(set, property)
		case set == nil:
			set = map[string]bool{property: true}
		default:
			set[property] = true
		}
	}
	return set
}

// clearUndisplayedStyle ends what an element keeps between recalcs that is not
// displayed after this one. Its transitions end
// unless an animation of its own set the display: none, which must not cancel
// anything: Element::RecalcOwnStyle cancels only when the base style is
// display: none (core/dom/element.cc:5614-5626; recordDisplayedStyle has done
// that), and an element under an undisplayed ancestor is detached
// (Element::DetachLayoutTree, :4757-4761). The CSS animations of both cases
// were decided by calculateAnimationUpdate.
func clearUndisplayedStyle(node *html.Node) {
	if !parentHasDisplayedStyle(node) && node.ElementAnimations != nil {
		node.ElementAnimations.CancelTransitions()
	}
	node.ClearPseudoElements()
	node.ComputedStyle = nil
}

// activeTransitionValue returns the value that the transition running gives its
// property now, style being the element's base style. ok is false when it is
// not in effect.
func activeTransitionValue(running *html.RunningTransition, style *Style) (value string, ok bool) {
	effect, ok := runningTransitionEffect(running)
	if !ok {
		return "", false
	}
	return effect.sample(style)
}

// runningTransitionEffect returns the effect of running, and false when there
// is no running transition.
func runningTransitionEffect(running *html.RunningTransition) (*TransitionEffect, bool) {
	if running == nil {
		return nil, false
	}
	effect, ok := running.Animation.Effect().(*TransitionEffect)
	return effect, ok
}

// ApplyPseudoElementTransitions runs the CSS transitions of originating's
// pseudo-element pseudoID ("before", "after") for a style recalc that
// computed style for it, a generated box's style, and returns the style with
// the values they have now. parentStyle is the originating element's style.
// The pseudo-element's node carries its transitions and its old style across
// recalcs (html.Node.GetPseudoElement). Returns style when the document runs
// no transitions. It is resolveStyle's path for a pseudo-element: Blink's
// animating element is the PseudoElement.
func ApplyPseudoElementTransitions(originating *html.Node, pseudoID string, style, parentStyle *Style) *Style {
	r := parentStyle.resolver
	if r == nil || !r.runsTransitions {
		return style
	}
	pseudo, base := originating.EnsurePseudoElement(pseudoID), style.baseComputedStyleOrThis()
	if transitions := r.updateTransitions(pseudo, base, style.activeInterpolationsForAnimations); transitions != nil {
		style = r.pseudoElementStyle(pseudo, base, transitions, parentStyle)
	}
	pseudo.ComputedStyle = style
	return style
}

// setExplicitInheritance records whether prop's cascaded value on the
// element is an explicit `inherit` (Style.explicitInheritance; Blink
// ComputedStyle::HasExplicitInheritance, core/style/computed_style.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The set is shared with the
// style's clones, so a change replaces it.
func (s *Style) setExplicitInheritance(prop string, inherit bool) {
	if s.explicitInheritance[prop] == inherit {
		return
	}
	explicitInheritance := make(map[string]bool, len(s.explicitInheritance)+1)
	maps.Copy(explicitInheritance, s.explicitInheritance)
	if inherit {
		explicitInheritance[prop] = true
	} else {
		delete(explicitInheritance, prop)
	}
	s.explicitInheritance = explicitInheritance
}
