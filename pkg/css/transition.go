package css

import (
	"maps"
	"math"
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
// CSSAnimations::CalculateTransitionUpdate), then writes each running
// transition's value at its current time over the new style.
//
// Where the port sits. Blink runs CalculateTransitionUpdate inside the
// element's style resolution, so a child's cascade inherits the transitioned
// value. louis14's computed values are final only once the document cascade
// has run (inheritance, fonts and computed lengths follow the animation
// step), so the update is a pass over the finished styles, UpdateTransitions,
// in two walks: the first calculates every element's update against styles no
// transition has touched (the after-change styles, which Blink builds for an
// element with an animating ancestor in
// CSSAnimations::EnsureAfterChangeStyleIfNecessary,
// core/animation/css/css_animations.cc:3235-3290); the second applies the
// values, carrying each one down to the descendants that inherit it.
//
// A var() can read a custom property from any declaration of the element and
// its descendants, so the value of a custom property's transition is not
// written over the style: the element's style is resolved again with the
// value in its cascade, and then its descendants' are, from the parent's down
// (transitionedStyle). Blink too cascades an element's declarations again
// with the interpolations added (StyleResolver::ApplyAnimatedStyle,
// core/css/resolver/style_resolver.cc:2565-2671).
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
//   - transition-behavior is not ported: a pair that does not interpolate
//     never transitions.
//   - There are no registered custom properties (@property), and a custom
//     property transitions when its two values interpolate as a length, a
//     number or a color, as if it were registered with that syntax. Blink
//     starts no transition for an unregistered custom property unless
//     transition-behavior allows a discrete one (:2578-2580, :2651-2657).
//   - The cascade stores the `transition` shorthand unexpanded (as it did
//     before this port), so the transition list is read from the longhands
//     when transition-property is set and from the shorthand otherwise; a
//     longhand does not override part of a shorthand.
//   - The base computed style is the style before transitions, which has the
//     element's CSS animations applied. Blink's has neither; the properties
//     the animations set never transition, so only the values read for them
//     differ.
//   - A transition that finished leaves the element's transitions and no
//     longer applies, as in Blink, but script that seeks it back does not
//     bring its value back: only the element's transitions are sampled, not
//     an effect stack.
//   - Only the top-level document runs transitions: a nested document's
//     styles are computed without this pass.

// resolvedTransition is one entry of a style's transition list: a property
// name (a longhand, `all` or `none`) with its timing. Mirrors one index of
// Blink CSSTransitionData (core/animation/css/css_transition_data.h).
type resolvedTransition struct {
	property string
	timing   Timing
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

// transitionValuesInterpolable reports whether the from/to pair interpolates
// for prop — the standard-behavior gate: a discrete pair does not start a
// transition (Blink CanCalculateTransitionUpdateForProperty +
// InterpolationTypesMap; css_animations.cc:2523 @ 906a32d8). The branches
// mirror interpolateValue's non-discrete paths.
func transitionValuesInterpolable(prop, from, to string, base *Style) bool {
	switch prop {
	case "filter", "backdrop-filter":
		_, ok := interpolateFilterValue(from, to, 0.5)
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
			d.enqueueEvent(eventTypeTransitionRun, startTimeFromDelay(timing.StartDelay))
		}
	}

	if d.hasListenerType(eventTypeTransitionStart) {
		if (currentPhase == PhaseActive || currentPhase == PhaseAfter) &&
			(d.previousPhase == PhaseNone || d.previousPhase == PhaseBefore) {
			d.enqueueEvent(eventTypeTransitionStart, startTimeFromDelay(timing.StartDelay))
		} else if (currentPhase == PhaseActive || currentPhase == PhaseBefore) &&
			d.previousPhase == PhaseAfter {
			// If the transition is progressing backwards it is considered to
			// have started at the end position.
			d.enqueueEvent(eventTypeTransitionStart, timing.IterationDuration)
		}
	}

	if d.hasListenerType(eventTypeTransitionEnd) {
		if currentPhase == PhaseAfter &&
			(d.previousPhase == PhaseActive || d.previousPhase == PhaseBefore || d.previousPhase == PhaseNone) {
			d.enqueueEvent(eventTypeTransitionEnd, timing.IterationDuration)
		} else if currentPhase == PhaseBefore &&
			(d.previousPhase == PhaseActive || d.previousPhase == PhaseAfter) {
			// If the transition is progressing backwards it is considered to
			// have ended at the start position.
			d.enqueueEvent(eventTypeTransitionEnd, startTimeFromDelay(timing.StartDelay))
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
			d.enqueueEvent(eventTypeTransitionCancel, cancelActiveTime)
		}
	}

	d.previousPhase = currentPhase
}

// enqueueEvent mirrors CSSAnimations::TransitionEventDelegate::EnqueueEvent
// (core/animation/css/css_animations.cc:3674-3688): the event targets the
// transition target's originating element (GetEventTarget →
// EventPath::EventTargetRespectingTargetRules) and names the pseudo-element.
func (d *transitionEventDelegate) enqueueEvent(eventType string, elapsedTime float64) {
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
	// oldStyle is the element's computed style before this recalc.
	oldStyle *Style
	// baseStyle is the element's new style with none of its own transitions
	// applied.
	baseStyle *Style
	// afterChangeStyle is the element's after-change style: baseStyle
	// itself for an element, whose update is calculated before any
	// transition value is written (see the file comment), and for a
	// pseudo-element the style computed from its originating element's
	// after-change style (CSSAnimations::CalculateAfterChangeStyle,
	// core/animation/css/css_animations.cc:3292-3309).
	afterChangeStyle *Style
	// activeTransitions is the element's CSSAnimations::transitions_.
	activeTransitions map[string]*html.RunningTransition
	// listedProperties collects the properties transition-property lists,
	// nil when it lists `all`.
	listedProperties map[string]bool
	// transitionData is the new style's transition list, nil for none
	// (which stands for `all 0s`).
	transitionData []resolvedTransition
}

// calculateTransitionUpdate decides which transitions of animatingElement
// start, are cancelled and are finished by the change from oldStyle to style,
// the element's new style before any of its transitions is applied;
// afterChangeStyle is its after-change style (transitionUpdateState). Mirrors
// CSSAnimations::CalculateTransitionUpdate
// (core/animation/css/css_animations.cc:2954-3064). louis14 has no
// animation-only style recalc, so animation_style_recalc is always false; an
// element styled for the first time, or not displayed by its previous recalc,
// has no old style and starts nothing.
func calculateTransitionUpdate(animatingElement *html.Node, style, afterChangeStyle, oldStyle *Style) *transitionUpdate {
	update := &transitionUpdate{}
	var activeTransitions map[string]*html.RunningTransition
	if animatingElement.ElementAnimations != nil {
		activeTransitions = animatingElement.ElementAnimations.Transitions
	}
	transitionData := resolveTransitions(style)

	listedProperties := map[string]bool{}
	anyTransitionHadTransitionAll := false

	if oldStyle != nil {
		state := &transitionUpdateState{
			update:            update,
			animatingElement:  animatingElement,
			oldStyle:          oldStyle,
			baseStyle:         style,
			afterChangeStyle:  afterChangeStyle,
			activeTransitions: activeTransitions,
			listedProperties:  listedProperties,
			transitionData:    transitionData,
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
		seen := make(map[string]bool, len(state.afterChangeStyle.Properties))
		for prop := range state.afterChangeStyle.Properties {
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
// (core/animation/css/css_animations.cc:3707-3709): the animation and
// transition properties themselves never transition. Blink's generated
// kAnimationAffectingProperties also holds direction, writing-mode and the
// like, whose values do not interpolate here and so never transition either.
func isAnimationAffectingProperty(property string) bool {
	return strings.HasPrefix(property, "animation") || strings.HasPrefix(property, "transition")
}

// canCalculateTransitionUpdateForProperty mirrors
// CSSAnimations::CanCalculateTransitionUpdateForProperty
// (core/animation/css/css_animations.cc:2523-2539): a property a CSS
// animation animates now, or animated at the previous recalc, does not
// transition.
func canCalculateTransitionUpdateForProperty(state *transitionUpdateState, property string) bool {
	return !state.baseStyle.activeInterpolationsForAnimations[property] &&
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

	afterChangeValue := transitionValue(state.afterChangeStyle, property)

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

	// If no smooth interpolation exists between the old and new values, then
	// don't start a transition.
	if !transitionValuesInterpolable(property, beforeChangeValue, afterChangeValue, state.afterChangeStyle) {
		state.update.unstartTransition(property)
		return
	}

	// If we have multiple transitions on the same property, we will use the
	// last one since we iterate over them in order.
	timing := state.transitionData[transitionIndex].timing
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
	return transitionValue(baseStyle, property)
}

// transitionValue is style's value of property for a transition. For
// letter-spacing and word-spacing, `normal`, which a Style may also hold by
// holding nothing, is the zero pixels it is to a transition (spacingPixels);
// the computed value stays `normal`.
func transitionValue(style *Style, property string) string {
	value := strings.TrimSpace(style.Properties[property])
	if value == "" && isSpacingProperty(property) {
		value = absentPropertyInitialValues[property]
	}
	return spacingPixels(property, value)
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

// updateElementTransitions runs one element's transition update for a style
// recalc: calculate it from the element's stored old style, then apply it.
// style is the element's new style and afterChangeStyle its after-change
// style (transitionUpdateState). Blink does the two in StyleResolver
// (CalculateTransitionUpdate) and Element::RecalcOwnStyle
// (MaybeApplyPendingUpdate); nothing in between reads the transitions.
func updateElementTransitions(animatingElement *html.Node, style, afterChangeStyle *Style, document *html.Document) {
	oldStyle, _ := animatingElement.ComputedStyle.(*Style)
	update := calculateTransitionUpdate(animatingElement, style, afterChangeStyle, oldStyle)
	maybeApplyPendingTransitionUpdate(animatingElement, update, document)
}

// applyTransitionInterpolations writes the value of each of
// animatingElement's running transitions, at its current time, over style,
// and returns the properties it changed with the values they had (nil for
// none). The style keeps a copy of itself from before, its base computed
// style, for the next recalc's before-change style. Mirrors
// CSSAnimations::CalculateTransitionActiveInterpolations
// (core/animation/css/css_animations.cc:3436-3473) and the application of those
// interpolations in StyleCascade::ApplyInterpolations, which sit above every
// other declaration (CSS Cascade 5 §6.1: transitions override everything).
//
// A custom property's value is not written here: style has been resolved with
// it in its cascade (resolveWithTransitions).
//
// parentStyle is the style the element's font computes against: for a
// pseudo-element the one it inherits from, else fontParentStyle's, nil for the
// root element, as Blink's documentElement has no parent element
// (core/css/resolver/element_resolve_context.cc:106-113 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
// feb46ee808abee961e9321277b70b55697d3f8ad). The returned properties include
// the lengths recomputed for a transitioned font.
func applyTransitionInterpolations(animatingElement *html.Node, style, parentStyle *Style) map[string]string {
	elementAnimations := animatingElement.ElementAnimations
	if elementAnimations == nil || len(elementAnimations.Transitions) == 0 {
		return nil
	}
	var changed map[string]string
	for _, property := range elementAnimations.TransitionProperties() {
		if isCustomProperty(property) {
			continue
		}
		value, ok := activeTransitionValue(elementAnimations.Transitions[property], property, style)
		if !ok {
			continue
		}
		previous := style.Properties[property]
		if value == strings.TrimSpace(previous) {
			continue
		}
		if changed == nil {
			changed = make(map[string]string)
			if style.baseComputedStyle == nil {
				style.baseComputedStyle = style.Clone()
			}
			if style.afterChangeStyle == nil {
				// No ancestor's transition reached this style either.
				style.afterChangeStyle = style.baseComputedStyle
			}
		}
		changed[property] = previous
		style.Properties[property] = value
	}
	if changed != nil {
		// Done once for the element: the step is idempotent and the selector
		// caches fonts. A line-height already computed to px from the
		// after-change font stays as computed (LOU-418).
		maps.Copy(changed, rebuildTransitionedStyle(animatingElement, style, parentStyle))
	}
	return changed
}

// activeTransitionValue returns the value running, a transition of property,
// gives it now, style being the element's. ok is false when it gives none:
// it is not in effect, or an animation gives the property its value.
func activeTransitionValue(running *html.RunningTransition, property string, style *Style) (value string, ok bool) {
	if style.activeInterpolationsForAnimations[property] {
		return "", false
	}
	effect, ok := runningTransitionEffect(running)
	if !ok {
		return "", false
	}
	return effect.sample(style)
}

// customPropertyTransitions returns the values that animatingElement's running
// transitions of custom properties have now, nil for none. style is the
// element's.
func customPropertyTransitions(animatingElement *html.Node, style *Style) map[string]string {
	if animatingElement.ElementAnimations == nil {
		return nil
	}
	var values map[string]string
	for property, running := range animatingElement.ElementAnimations.Transitions {
		if !isCustomProperty(property) {
			continue
		}
		if value, ok := activeTransitionValue(running, property, style); ok {
			if values == nil {
				values = make(map[string]string)
			}
			values[property] = value
		}
	}
	return values
}

// resolveWithTransitions returns the style that resolve gives animatingElement
// when its cascade has the values of the element's running transitions of
// custom properties. style is the element's without them, the new one's base
// computed style, and is returned when there are none.
func resolveWithTransitions(animatingElement *html.Node, style *Style, resolve func(transitions map[string]string) *Style) *Style {
	transitions := customPropertyTransitions(animatingElement, style)
	if transitions == nil {
		return style
	}
	transitioned := resolve(transitions)
	transitioned.baseComputedStyle = style
	return transitioned
}

// transitionedStyle returns the style of n with the running transitions of
// custom properties in its cascade, or style, n's, when there are none that
// can change it. The style is resolved again when the parent's was
// (parentResolvedAgain), for what n inherits, and when n is displayed and has
// such a transition of its own.
func transitionedStyle(n *html.Node, style *Style, styles map[*html.Node]*Style, parentResolvedAgain, displayed bool) *Style {
	if style.resolver == nil {
		return style
	}
	resolve := func(transitions map[string]string) *Style {
		resolved := style.resolver.resolveStyle(n, styles, style.scopeFrame, transitions)
		resolved.BaseDir = style.BaseDir
		if style.UAShadowHostData != nil {
			AdjustHostStyle(n, resolved)
		}
		return resolved
	}
	transitioned := style
	if parentResolvedAgain {
		transitioned = resolve(nil)
	}
	if displayed {
		transitioned = resolveWithTransitions(n, transitioned, resolve)
	}
	if transitioned != style {
		transitioned.afterChangeStyle = style.afterChangeStyle
		if transitioned.afterChangeStyle == nil {
			transitioned.afterChangeStyle = style
		}
	}
	return transitioned
}

// rebuildTransitionedStyle re-builds what the cascade computed from the
// properties of node's style: louis14 writes transition values after the
// cascade, so a transitioned font or transform needs it. It returns the
// lengths recomputeLengths changed.
func rebuildTransitionedStyle(node *html.Node, style, parentStyle *Style) map[string]string {
	applyFontAndLineHeight(style, parentStyle)
	style.applyTransformConversions()
	return recomputeLengths(node, style)
}

// recomputeLengths computes again, against style's font as it now stands, the
// lengths that absolutizeComputedLengths computed from node's own values, and
// returns the properties it changed with the values they had (nil for none).
// A property that node's transitions set keeps that value. An animation's
// value is node's own here, as the cascade applies it before computing the
// lengths, so it is computed again with the rest.
//
// Blink needs no such step: a transition of a font property is applied with
// the other high priority properties, before the font is built, so every
// length applied after it computes against it (StyleCascade::Apply and
// LookupAndApplyValue, core/css/resolver/style_cascade.cc:297-323 and :959-969
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :294-320 and :993-1003 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func recomputeLengths(node *html.Node, style *Style) map[string]string {
	if len(style.declaredLengths) == 0 {
		return nil
	}
	var changed map[string]string
	for _, p := range computedLengthProperties {
		length, ok := style.declaredLengths[p.property]
		previous := style.Properties[p.property]
		// A value written since absolutizeComputedLengths is not computed
		// from the declared one.
		if !ok || previous != length.computed || hasTransitionValue(node, p.property) {
			continue
		}
		computed, _ := computeLengthComponents(style, length.declared, p.round)
		if computed == previous {
			continue
		}
		if changed == nil {
			changed = make(map[string]string)
		}
		changed[p.property] = previous
		style.Properties[p.property] = computed
		style.keepDeclaredLength(p.property, declaredLength{length.declared, computed})
	}
	return changed
}

// hasTransitionValue reports whether a running transition of node gives
// property a value at its current time.
func hasTransitionValue(node *html.Node, property string) bool {
	if node.ElementAnimations == nil {
		return false
	}
	effect, ok := runningTransitionEffect(node.ElementAnimations.Transitions[property])
	if !ok {
		return false
	}
	_, ok = effect.progress()
	return ok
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

// UpdateTransitions runs the CSS transitions of a document style recalc over
// styles, the styles the cascade just computed for doc: every displayed
// element's transitions are updated from its previous computed style, the
// running transitions' current values are written over the new styles, and
// each element's style is stored as the old style of the next recalc. It
// reports whether it changed any style. See the file comment for why this is
// a pass after the cascade, in two walks.
func UpdateTransitions(doc *html.Document, styles map[*html.Node]*Style) bool {
	if doc == nil || doc.Root == nil {
		return false
	}
	// First walk: each element's update, against styles no transition has
	// touched yet.
	forEachStyledElement(doc.Root, styles, true, func(n *html.Node, style *Style, displayed, parentDisplayed bool) {
		if !displayed {
			// An element that stores no style. Its transitions end unless
			// an animation of its own set the display: none, which must not
			// cancel anything: Element::RecalcOwnStyle cancels only when
			// the base style is display: none (core/dom/element.cc:5614-5626;
			// recordDisplayedStyle has done that during the cascade), and
			// an element under an undisplayed ancestor is detached
			// (Element::DetachLayoutTree, :4757-4761). The CSS animations
			// of both cases were decided by calculateAnimationUpdate.
			animationSetDisplayNone := parentDisplayed && style.activeInterpolationsForAnimations["display"]
			if !animationSetDisplayNone && n.ElementAnimations != nil {
				n.ElementAnimations.CancelTransitions()
			}
			n.ClearPseudoElements()
			return
		}
		updateElementTransitions(n, style, style, doc)
	})
	// Second walk, top-down: the transitions' values, inherited downwards,
	// and the stored style. resolvedAgain is the elements that
	// transitionedStyle gave another style.
	changedAny := false
	var resolvedAgain map[*html.Node]bool
	forEachStyledElement(doc.Root, styles, true, func(n *html.Node, style *Style, displayed, _ bool) {
		parentResolvedAgain := resolvedAgain != nil && resolvedAgain[styleParent(n)]
		if transitioned := transitionedStyle(n, style, styles, parentResolvedAgain, displayed); transitioned != style {
			style = transitioned
			styles[n] = style
			if resolvedAgain == nil {
				resolvedAgain = make(map[*html.Node]bool)
			}
			resolvedAgain[n] = true
			changedAny = true
		}
		if !displayed {
			n.ComputedStyle = nil
			return
		}
		if changed := applyTransitionInterpolations(n, style, fontParentStyle(n, styles)); changed != nil {
			changedAny = true
			if !resolvedAgain[n] { // or the descendants' styles are resolved from this one
				propagateTransitionedValues(n, style, changed, styles)
			}
		}
		n.ComputedStyle = style
	})
	return changedAny
}

// forEachStyledElement calls visit for n and its flat tree descendants that
// have a style, parents first. displayed is false for an element whose display is
// none or that has such an ancestor: Blink keeps no computed style for it
// (Element::ShouldStoreComputedStyle). parentDisplayed is displayed as of the
// element's parent.
func forEachStyledElement(n *html.Node, styles map[*html.Node]*Style, displayed bool, visit func(n *html.Node, style *Style, displayed, parentDisplayed bool)) {
	if n == nil {
		return
	}
	if style := styles[n]; style != nil && n.Type == html.ElementNode && n.TagName != "document" {
		parentDisplayed := displayed
		displayed = displayed && style.GetDisplay() != DisplayNone
		visit(n, style, displayed, parentDisplayed)
	}
	for _, c := range html.FlatTreeTraversalChildrenOf(n) {
		forEachStyledElement(c, styles, displayed, visit)
	}
}

// UpdatePseudoElementTransitions runs the CSS transitions of originating's
// pseudo-element pseudoID ("before", "after") for a style recalc that
// computed style for it, a generated box's style; parentStyle is the
// originating element's style. The pseudo-element's node carries its
// transitions and its old style across recalcs (html.Node.GetPseudoElement).
// Mirrors the same CalculateTransitionUpdate / MaybeApplyPendingUpdate path
// as an element's: Blink's animating element is the PseudoElement.
//
// A pseudo-element's style is computed after the originating element's
// transitions were written over parentStyle, so style inherits the values
// those transitions have reached. Its after-change style must not: when
// parentStyle has an after-change style of its own (Style.AfterChangeStyle),
// afterChangeStyle is the pseudo-element's style computed from that one, as
// CSSAnimations::EnsureAfterChangeStyleIfNecessary cascades an after-change
// style for an element with an animating ancestor
// (core/animation/css/css_animations.cc:3235-3290). Otherwise it is style.
func UpdatePseudoElementTransitions(doc *html.Document, originating *html.Node, pseudoID string, style, afterChangeStyle, parentStyle *Style) {
	pseudo := originating.EnsurePseudoElement(pseudoID)
	updateElementTransitions(pseudo, style, afterChangeStyle, doc)
	if resolver := parentStyle.resolver; resolver != nil {
		transitioned := resolveWithTransitions(pseudo, style, func(transitions map[string]string) *Style {
			return computePseudoElementStyle(originating, pseudoID, resolver.stylesheets, style.ViewportWidth, style.ViewportHeight, transitions, nil, parentStyle)
		})
		if transitioned != style {
			// style is the caller's, so the new one takes its place.
			base := *style
			if afterChangeStyle == style {
				afterChangeStyle = &base
			}
			*style = *transitioned
			style.baseComputedStyle, style.afterChangeStyle = &base, afterChangeStyle
		}
	}
	applyTransitionInterpolations(pseudo, style, parentStyle)
	pseudo.ComputedStyle = style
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

// propagateInheritedTransitionValue rewrites a property's inherited
// after-change value with the transitioned value on the descendants that
// inherit it and still carry the inherited after-change value. A descendant
// inherits prop when its cascaded value is an explicit `inherit`
// (Style.explicitInheritance) or, for a property that inherits by default,
// when it has no cascaded declaration for it (Style.CascadedProps). Any other
// descendant ends the walk for its subtree, exactly like real inheritance: a
// property that does not inherit by default goes no further than the chain
// of explicit `inherit`s, however equal a descendant's own value happens to
// be (CSSAnimations::EnsureAfterChangeStyleIfNecessary stops at the same
// place: `!is_inherited && !HasExplicitInheritance()`,
// core/animation/css/css_animations.cc:3240-3245, :3275-3280).
//
// An `inherit` given through a logical longhand counts for the physical
// longhand it maps to (resolveDirectionAwareProperties).
//
// A descendant whose font the value changes has its own lengths recomputed,
// and those are handed down in turn.
//
// No Blink analog for the walk: Blink's children inherit from the parent's
// animated style in their own cascade.
func propagateInheritedTransitionValue(n *html.Node, prop, newVal, val string, styles map[*html.Node]*Style) {
	if n == nil {
		return
	}
	if s := styles[n]; s != nil {
		if !s.explicitInheritance[prop] {
			if !inheritableProperties[prop] {
				return
			}
			// nil CascadedProps means the declaration record was not
			// captured (style built outside ComputeStyle, e.g. the synthetic
			// root style) — treated here as "declares nothing", so it
			// neither keeps the after-change value nor truncates the walk
			// below it.
			if s.CascadedProps != nil && s.CascadedProps[prop] {
				return
			}
		}
		if strings.TrimSpace(s.Properties[prop]) != newVal {
			return
		}
		if s.afterChangeStyle == nil {
			s.afterChangeStyle = s.Clone()
		}
		s.Properties[prop] = val
		propagateTransitionedValues(n, s, rebuildTransitionedStyle(n, s, fontParentStyle(n, styles)), styles)
	}
	for _, c := range html.FlatTreeTraversalChildrenOf(n) {
		propagateInheritedTransitionValue(c, prop, newVal, val, styles)
	}
}

// propagateTransitionedValues hands the values of changed, the properties of
// n's style that transitions changed with the values they had, to the
// descendants of n that inherit them.
func propagateTransitionedValues(n *html.Node, style *Style, changed map[string]string, styles map[*html.Node]*Style) {
	for property, previous := range changed {
		for _, c := range html.FlatTreeTraversalChildrenOf(n) {
			propagateInheritedTransitionValue(c, property, strings.TrimSpace(previous), style.Properties[property], styles)
		}
	}
}
