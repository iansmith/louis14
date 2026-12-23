package css

import (
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"louis14/pkg/html"
)

// CSS Animations: keyframe resolution and application to computed style.
//
// Mirrors Blink core/animation/css/css_animations.cc:
//   - CalculateAnimationUpdate: reads animation-* longhands, resolves
//     animation-name -> @keyframes, builds a keyframe effect model.
//   - ProcessKeyframesRule / CreateKeyframeEffectModel: turns @keyframes stops
//     into normalized keyframes, merges equal offsets, synthesizes missing
//     from/to keyframes.
//   - IdleTriggerAllowsVisualEffect: the fill-mode visibility gate (handled by
//     Timing.Resolve().InEffect).
//
// In a style recalc an animation's local time is the current time of its
// CSSAnimation on the document timeline (calculateAnimationUpdate): 0 while
// its play is pending, then the time since the frame that made it ready. A
// probe with no timeline samples at 0. With local time 0 the effective state
// is derived purely from animation-delay. This file applies the in-effect keyframe declarations to
// computed style; the cascade ordering (animation origin sits below author
// !important) is enforced by the caller via the importantProps map.

// Keyframe is a single normalized keyframe: an offset in [0,1] plus the CSS
// declarations that apply at that offset, with the segment's easing.
type Keyframe struct {
	Offset       float64
	Declarations map[string]string
	Easing       TimingFunction // per-keyframe animation-timing-function (default: nil = animation's)
}

// KeyframeEffect is the normalized, ordered keyframe model for one animation
// name. Mirrors Blink's StringKeyframeEffectModel.
type KeyframeEffect struct {
	Keyframes []Keyframe // sorted by offset ascending
	// Properties is the set of every property mentioned anywhere in the
	// keyframes (used to know which properties this animation contributes).
	Properties map[string]bool
	// currentAnimations is the currentAnimationFlags the effect sets on a
	// style while it is current or in effect.
	currentAnimations currentAnimationFlags
	// treeScope is the tree scope of the @keyframes rule, from which the
	// names in its keyframes' values are looked up: the tree_scope each
	// StringKeyframe is made with (ProcessKeyframesRule, core/animation/css/
	// css_animations.cc:418, :574 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). nil is the document's.
	treeScope *html.TreeScope
}

// ResolvedAnimation pairs a parsed Timing with the keyframe effect for one
// entry of the animation-name list.
type ResolvedAnimation struct {
	Name   string
	Timing Timing
	Effect *KeyframeEffect
	// Paused is true when animation-play-state is paused. Mirrors Blink's
	// is_paused (core/animation/css/css_animations.cc:1885 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520).
	Paused bool

	// effectState is what the effect keeps while its animation lives. Each
	// style recalc resolves the animation anew, and the new
	// ResolvedAnimation takes over the old one's state
	// (calculateAnimationUpdate): Blink updates the model and timing of the
	// one KeyframeEffect instead (CSSAnimations::MaybeApplyPendingUpdate,
	// core/animation/css/css_animations.cc:2333-2360 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	*effectState
}

// effectState is the state of a CSS animation's KeyframeEffect that is not
// its model or specified timing.
type effectState struct {
	// owner mirrors AnimationEffect::owner_, the effect's animation.
	owner *html.Animation
	// eventDelegate mirrors AnimationEffect::event_delegate_.
	eventDelegate *animationEventDelegate
	// calculatedPhase and calculatedIteration mirror the phase and
	// current_iteration of AnimationEffect::calculated_, as of the last
	// UpdateInheritedTime; hasCalculatedIteration is false for an
	// unresolved current iteration.
	calculatedPhase        AnimationPhase
	calculatedIteration    float64
	hasCalculatedIteration bool
	// cancelTime mirrors AnimationEffect::cancel_time_.
	cancelTime float64
}

// EndTime, IsCurrent and IsInEffect make a ResolvedAnimation the content of
// its CSSAnimation (html.AnimationEffect): the model and specified timing
// Blink keeps in the animation's KeyframeEffect
// (core/animation/keyframe_effect.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; louis14's KeyframeEffect type
// names the model). Blink reads the calculated timing cached by
// AnimationEffect::UpdateInheritedTime; here it is calculated at
// inheritedTime.
func (a *ResolvedAnimation) EndTime() html.AnimationTimeDelta {
	return html.AnimationTimeDelta(a.Timing.EndTime())
}

// Attach mirrors AnimationEffect::Attach
// (core/animation/animation_effect.h:136-139 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *ResolvedAnimation) Attach(owner *html.Animation) {
	if a.effectState == nil {
		a.effectState = newEffectState(nil)
	}
	a.owner = owner
}

// newEffectState is the state of a new effect with the given event delegate,
// nil for none. Its calculated phase is the idle one, as
// Timing::CalculatedTiming's is (`Phase phase = Phase::kPhaseNone`,
// core/animation/timing.h:193-195 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): AnimationPhase keeps the order
// of Timing::Phase, whose zero value is kPhaseBefore, so the idle phase is
// set here, the one place an effectState is made.
func newEffectState(eventDelegate *animationEventDelegate) *effectState {
	return &effectState{eventDelegate: eventDelegate, calculatedPhase: PhaseNone}
}

// newAnimationEventDelegate mirrors the AnimationEventDelegate constructor
// (core/animation/css/css_animations.h:501-509 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): previous_phase defaults to
// Timing::kPhaseNone and previous_iteration to none.
func newAnimationEventDelegate(animationTarget *html.Node, name string, document *html.Document) *animationEventDelegate {
	return &animationEventDelegate{
		animationTarget: animationTarget,
		name:            name,
		previousPhase:   PhaseNone,
		document:        document,
	}
}

// SetCancelTime mirrors AnimationEffect::SetCancelTime
// (core/animation/animation_effect.h:131-133 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *ResolvedAnimation) SetCancelTime(cancelTime html.AnimationTimeDelta) {
	if a.effectState != nil {
		a.cancelTime = cancelTime.InSecondsF()
	}
}

// UpdateInheritedTime mirrors AnimationEffect::UpdateInheritedTime
// (core/animation/animation_effect.cc:321-380 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the effect's phase and current
// iteration are calculated at inheritedTime, and the event delegate hears of
// them when the effect was cancelled and in every animation frame the
// animation may dispatch events in.
func (a *ResolvedAnimation) UpdateInheritedTime(inheritedTime html.AnimationTimeDelta, isIdle bool, reason html.TimingUpdateReason) {
	if a.effectState == nil {
		return
	}
	phase := PhaseNone
	var iteration float64
	var hasIteration bool
	if !isIdle {
		resolved := a.Timing.Resolve(inheritedTime.InSecondsF())
		phase = resolved.Phase
		// The current iteration is unresolved with the active time, which
		// is when the effect is not in effect.
		iteration, hasIteration = resolved.CurrentIteration, resolved.InEffect
	}
	// If the animation was canceled, we need to fire the event condition
	// before updating the calculated timing so that the cancellation time
	// can be determined.
	wasCanceled := phase != a.calculatedPhase && phase == PhaseNone
	if wasCanceled && a.eventDelegate != nil {
		a.eventDelegate.onEventCondition(a, phase, iteration, hasIteration)
	}
	a.calculatedPhase, a.calculatedIteration, a.hasCalculatedIteration = phase, iteration, hasIteration
	// Test for events even if timing didn't need an update as the animation
	// may have gained a start time.
	if reason == html.TimingUpdateForAnimationFrame && (a.owner == nil || a.owner.IsEventDispatchAllowed()) {
		if a.eventDelegate != nil {
			a.eventDelegate.onEventCondition(a, phase, iteration, hasIteration)
		}
	}
}

// The types of the events a CSS animation dispatches
// (event_type_names::kAnimationstart and its siblings).
const (
	eventTypeAnimationStart     = "animationstart"
	eventTypeAnimationIteration = "animationiteration"
	eventTypeAnimationEnd       = "animationend"
	eventTypeAnimationCancel    = "animationcancel"
)

// animationEventDelegate queues a CSS animation's events as its effect
// changes phase and iteration. Mirrors CSSAnimations::AnimationEventDelegate
// (core/animation/css/css_animations.h,
// core/animation/css/css_animations.cc:3475-3583 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type animationEventDelegate struct {
	// animationTarget is the animation's owning element, a pseudo-element
	// node for a pseudo-element's animation (animation_target_).
	animationTarget *html.Node
	// name is the animation-name (name_).
	name                 string
	previousPhase        AnimationPhase
	previousIteration    float64
	hasPreviousIteration bool
	document             *html.Document
}

// intervalStart mirrors IntervalStart
// (core/animation/css/css_animations.cc:729-738 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the elapsed time at the start of
// the active interval, which a negative delay moves into it.
func intervalStart(timing Timing) float64 {
	startDelay := timing.StartDelay
	// This fixes a problem where start_delay could be -0.
	if startDelay != 0 {
		startDelay = -startDelay
	}
	return math.Max(math.Min(startDelay, timing.activeDuration()), 0)
}

// intervalEnd mirrors IntervalEnd
// (core/animation/css/css_animations.cc:740-749 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the elapsed time at the end of
// the active interval. A CSS animation has no end delay.
func intervalEnd(timing Timing) float64 {
	activeDuration := timing.activeDuration()
	targetEffectEnd := math.Max(timing.StartDelay+activeDuration, 0)
	return math.Max(math.Min(targetEffectEnd-timing.StartDelay, activeDuration), 0)
}

// iterationElapsedTime mirrors IterationElapsedTime
// (core/animation/css/css_animations.cc:751-761 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the elapsed time at the
// iteration boundary between previousIteration and currentIteration. A CSS
// animation's iteration start is 0.
func iterationElapsedTime(timing Timing, previousIteration, currentIteration float64) float64 {
	iterationBoundary := currentIteration
	if previousIteration > currentIteration {
		iterationBoundary = currentIteration + 1
	}
	return timing.IterationDuration * iterationBoundary
}

// maybeDispatch mirrors CSSAnimations::AnimationEventDelegate::MaybeDispatch
// (core/animation/css/css_animations.cc:3479-3503 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the event is queued for the next
// animation frame when the document has a listener for it. It targets the
// animation target's originating element
// (EventPath::EventTargetRespectingTargetRules) and names the pseudo-element.
func (d *animationEventDelegate) maybeDispatch(eventType string, elapsedTime float64) {
	if d.document == nil || d.document.HasListenerType == nil || !d.document.HasListenerType(eventType) {
		return
	}
	target := d.animationTarget.OriginatingElement()
	if target == nil {
		// Only a disposed pseudo-element has no event target: there is no
		// originating element to listen to the event.
		return
	}
	d.document.EnqueueAnimationFrameEvent(&html.AnimationEvent{
		Type:          eventType,
		Target:        target,
		AnimationName: d.name,
		ElapsedTime:   html.AnimationTimeDelta(elapsedTime),
		PseudoElement: d.animationTarget.PseudoElementNameForEvents(),
	})
}

// onEventCondition mirrors
// CSSAnimations::AnimationEventDelegate::OnEventCondition
// (core/animation/css/css_animations.cc:3510-3583 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); see
// http://drafts.csswg.org/css-animations-2/#event-dispatch. louis14 plays
// every animation forwards, but a seek can move one back, so the backward
// branches are ported too.
func (d *animationEventDelegate) onEventCondition(effect *ResolvedAnimation, currentPhase AnimationPhase, currentIteration float64, hasCurrentIteration bool) {
	timing := effect.Timing

	// When multiple events are dispatched for a single phase transition, the
	// animationstart event is to be dispatched before the animationend
	// event.

	// The following phase transitions trigger an animationstart event:
	//   idle or before --> active or after
	//   after --> active or before
	phaseChange := d.previousPhase != currentPhase
	wasIdleOrBefore := d.previousPhase == PhaseNone || d.previousPhase == PhaseBefore
	isActiveOrAfter := currentPhase == PhaseActive || currentPhase == PhaseAfter
	isActiveOrBefore := currentPhase == PhaseActive || currentPhase == PhaseBefore
	wasAfter := d.previousPhase == PhaseAfter
	if phaseChange && ((wasIdleOrBefore && isActiveOrAfter) || (wasAfter && isActiveOrBefore)) {
		elapsedTime := intervalStart(timing)
		if wasAfter {
			elapsedTime = intervalEnd(timing)
		}
		d.maybeDispatch(eventTypeAnimationStart, elapsedTime)
	}

	// The following phase transitions trigger an animationend event:
	//   idle, before or active--> after
	//   active or after--> before
	wasActiveOrAfter := d.previousPhase == PhaseActive || d.previousPhase == PhaseAfter
	isAfter := currentPhase == PhaseAfter
	isBefore := currentPhase == PhaseBefore
	if phaseChange && (isAfter || (wasActiveOrAfter && isBefore)) {
		elapsedTime := intervalStart(timing)
		if isAfter {
			elapsedTime = intervalEnd(timing)
		}
		d.maybeDispatch(eventTypeAnimationEnd, elapsedTime)
	}

	// The following phase transitions trigger an animationcancel event:
	//   not idle and not after --> idle
	if phaseChange && currentPhase == PhaseNone && d.previousPhase != PhaseAfter {
		d.maybeDispatch(eventTypeAnimationCancel, effect.cancelTime)
	}

	if !phaseChange && currentPhase == PhaseActive &&
		(d.hasPreviousIteration != hasCurrentIteration || d.previousIteration != currentIteration) {
		// We fire only a single event for all iterations that terminate
		// between a single pair of samples. See http://crbug.com/275263. For
		// compatibility with the existing implementation, this event uses
		// the elapsedTime for the first iteration in question.
		d.maybeDispatch(eventTypeAnimationIteration, iterationElapsedTime(timing, d.previousIteration, currentIteration))
	}

	d.previousIteration, d.hasPreviousIteration = currentIteration, hasCurrentIteration
	d.previousPhase = currentPhase
}

// IsCurrent mirrors AnimationEffect::IsCurrent
// (core/animation/animation_effect.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *ResolvedAnimation) IsCurrent(inheritedTime html.AnimationTimeDelta) bool {
	return a.Timing.Resolve(inheritedTime.InSecondsF()).IsCurrent()
}

// IsInEffect mirrors AnimationEffect::IsInEffect
// (core/animation/animation_effect.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *ResolvedAnimation) IsInEffect(inheritedTime html.AnimationTimeDelta) bool {
	return a.Timing.Resolve(inheritedTime.InSecondsF()).InEffect
}

// BuildKeyframeEffect normalizes a slice of raw KeyframeRule stops into a
// KeyframeEffect: parses offsets (from=0, to=1, N%=N/100, comma-separated
// selectors expand to multiple keyframes), merges equal-offset keyframes, and
// synthesizes missing from/to (offset 0 / offset 1) keyframes for any property
// not present at that boundary. Mirrors Blink CreateKeyframeEffectModel.
//
// defaultEasing is the animation's animation-timing-function, applied to any
// keyframe with no per-keyframe animation-timing-function declaration.
func BuildKeyframeEffect(frames []KeyframeRule, defaultEasing TimingFunction) *KeyframeEffect {
	eff := &KeyframeEffect{Properties: make(map[string]bool)}

	// 1. Expand comma-separated selectors and parse offsets.
	type rawKF struct {
		offset float64
		decls  map[string]string
		easing TimingFunction
	}
	var raws []rawKF
	for _, kr := range frames {
		for _, sel := range strings.Split(kr.Stop, ",") {
			sel = strings.TrimSpace(strings.ToLower(sel))
			off, ok := parseKeyframeOffset(sel)
			if !ok {
				continue
			}
			// Per-keyframe animation-timing-function.
			var easing TimingFunction
			decls := make(map[string]string, len(kr.Declarations))
			for p, v := range kr.Declarations {
				if p == "animation-timing-function" {
					easing = parseTimingFunction(v)
					continue
				}
				// A script's keyframes skip the declaration parser, which
				// resolves a stylesheet's aliases.
				decls[ResolveCSSPropertyID(p)] = v
			}
			raws = append(raws, rawKF{offset: off, decls: decls, easing: easing})
		}
	}

	// 2. Merge equal-offset keyframes. Later declarations for the same property
	//    at the same offset win (source order).
	byOffset := make(map[float64]*Keyframe)
	var offsets []float64
	for _, r := range raws {
		kf, exists := byOffset[r.offset]
		if !exists {
			kf = &Keyframe{Offset: r.offset, Declarations: make(map[string]string), Easing: r.easing}
			byOffset[r.offset] = kf
			offsets = append(offsets, r.offset)
		}
		if r.easing != nil {
			kf.Easing = r.easing
		}
		for p, v := range r.decls {
			kf.Declarations[p] = v
			eff.Properties[p] = true
			eff.currentAnimations |= currentAnimationFlagsByProperty[p]
		}
	}

	// 3. Apply the default easing to keyframes with no explicit one.
	for _, kf := range byOffset {
		if kf.Easing == nil {
			kf.Easing = defaultEasing
		}
	}

	// 4. Synthesize missing from (offset 0) and to (offset 1) keyframes.
	//    Per the spec these carry a "neutral" value: the underlying
	//    (un-animated) computed value. We mark them with a sentinel so
	//    ResolveKeyframeStyle / ApplyAnimations can substitute the base value.
	if _, ok := byOffset[0]; !ok {
		byOffset[0] = &Keyframe{Offset: 0, Declarations: map[string]string{}, Easing: defaultEasing}
		offsets = append(offsets, 0)
	}
	if _, ok := byOffset[1]; !ok {
		byOffset[1] = &Keyframe{Offset: 1, Declarations: map[string]string{}, Easing: defaultEasing}
		offsets = append(offsets, 1)
	}
	// A property the offset 0 or offset 1 keyframe does not declare is
	// neutral there (the underlying value): cssInterpolationEnvironment.
	// interpolate reads it from the base style. A keyframe at another offset
	// that does not declare the property is not a keyframe of the property.

	sort.Float64s(offsets)
	for _, off := range offsets {
		eff.Keyframes = append(eff.Keyframes, *byOffset[off])
	}
	return eff
}

// spreadKeyframeBorderRadius returns frames, the rules of a @keyframes, with a
// border-radius that a keyframe holds whole replaced by its corners, the
// properties that Blink animates.
// It exists only because a border-radius of one value is held whole instead of
// on the corners (expandBorderRadiusProperty). The follow-up of LOU-1330 that
// always expands border-radius to its corners, together with the fragment
// corners in paint_layer.go, removes it, with spreadBorderRadius,
// holdBorderRadiusWhole and the other special cases of "border-radius" in this
// file, cascade.go and style.go.
func spreadKeyframeBorderRadius(frames []KeyframeRule) []KeyframeRule {
	spread := frames
	for i, frame := range frames {
		radius, whole := frame.Declarations["border-radius"]
		if !whole {
			continue
		}
		if &spread[0] == &frames[0] {
			spread = slices.Clone(frames) // the sheet's own
		}
		declarations := maps.Clone(frame.Declarations)
		delete(declarations, "border-radius")
		for _, corner := range borderRadiusLonghands {
			// A whole value that is not the corner's own pending one was
			// declared after it.
			if own, set := declarations[corner]; !set || strings.HasPrefix(own, pendingSubstitutionPrefix) {
				declarations[corner] = radius
			}
		}
		spread[i].Declarations = declarations
	}
	return spread
}

// setLogicalPropertyResolutionContext maps the logical longhands in eff's
// keyframes onto their physical ones for the element's writing-mode and
// direction. In a keyframe that declares both, the logical one wins: a keyframe does not
// hold the order of its declarations, by which Blink decides. Mirrors
// ProcessKeyframesRule and
// KeyframeEffectModelBase::SetLogicalPropertyResolutionContext
// (core/animation/css/css_animations.cc:458-463,
// core/animation/keyframe_effect_model.cc:486-501 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (eff *KeyframeEffect) setLogicalPropertyResolutionContext(cascade *styleCascade) {
	for key := range eff.Properties {
		logical, ok := logicalLonghandStorageKeys[key]
		if !ok {
			continue
		}
		physical := cascade.resolveDirectionAwareProperty(logical)
		delete(eff.Properties, key)
		eff.Properties[physical] = true
		for _, keyframe := range eff.Keyframes {
			if value, ok := keyframe.Declarations[key]; ok {
				delete(keyframe.Declarations, key)
				keyframe.Declarations[physical] = value
			}
		}
	}
}

// parseKeyframeOffset parses a keyframe selector ("from", "to", "50%") into an
// offset in [0,1]. Returns false for unparseable selectors.
func parseKeyframeOffset(sel string) (float64, bool) {
	switch sel {
	case "from":
		return 0, true
	case "to":
		return 1, true
	}
	if strings.HasSuffix(sel, "%") {
		if f, err := strconv.ParseFloat(strings.TrimSpace(sel[:len(sel)-1]), 64); err == nil {
			return f / 100.0, true
		}
	}
	return 0, false
}

// nonAnimatableProps lists properties CSS does not permit animating; a
// @keyframes declaration for one of these is ignored when resolving keyframe
// values (Blink: these carry `is_animatable: false` in css_properties.json5).
// Most CSS properties ARE animatable — this is the small denylist of the
// clearly-non-animatable longhands that realistically appear in @keyframes.
var nonAnimatableProps = map[string]bool{
	"contain":              true,
	"content":              true,
	"direction":            true,
	"unicode-bidi":         true,
	"writing-mode":         true,
	"text-orientation":     true,
	"text-combine-upright": true,
	"will-change":          true,
	"all":                  true,
	"counter-reset":        true,
	"counter-increment":    true,
	"counter-set":          true,
	"quotes":               true,
}

// ResolveKeyframeStyle selects the keyframe value(s) for each animated property
// at the given transformed iteration progress, returning property -> value.
//
// Per CSS Animations, animation-timing-function applies *between* keyframes:
// the keyframe pair [k_i, k_{i+1}] bracketing the simple iteration progress is
// found, the segment's easing maps the within-segment fraction, and the value
// is selected/interpolated. Every in-scope test is either:
//   - from==to (constant): both endpoints carry the same value, so the result
//     is that value regardless of the segment fraction;
//   - frozen exactly on a keyframe offset: progress lands on k_i, value = k_i;
//   - a two-color from/to interpolation at a fractional progress
//     (animation-important-002): handled by interpolateValue for colors;
//   - a filter-list from/to interpolation at a fractional progress
//     (css-filters-animation-* / css-backdrop-filters-animation-*): handled
//     by interpolateValue for the filter / backdrop-filter properties.
//
// progress is the SIMPLE iteration progress (used for keyframe bracketing);
// segmentEasingProgress is the TRANSFORMED progress from the timing pipeline
// — but since CSS applies the timing function per-segment, we instead apply
// each segment's own easing here. For the in-scope tests the animation-level
// timing function is what is authored, so we treat it as the segment easing.
//
// base is the element's underlying computed style (used to fill neutral
// synthesized keyframes).
func ResolveKeyframeStyle(eff *KeyframeEffect, simpleProgress float64, base *Style) map[string]string {
	var cascade *styleCascade
	if base != nil {
		cascade = newStyleCascade(base, nil, nil)
	}
	env := newCSSInterpolationEnvironment(base, cascade)
	env.addInterpolations(eff, simpleProgress, nil)
	return env.resolveKeyframeStyle(eff, simpleProgress)
}

// cssInterpolationEnvironment is what a keyframe value is resolved against
// while an element's animations are sampled. Mirrors Blink
// CSSInterpolationEnvironment (core/animation/css_interpolation_environment.h
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type cssInterpolationEnvironment struct {
	// base is the underlying (un-animated) style a neutral keyframe and
	// `revert-layer` read; nil for an effect sampled with no element.
	base *Style
	// cascade computes the custom properties, the animated ones through
	// interpolateCustomProperty, and substitutes them in a keyframe's
	// value; nil when base is nil.
	cascade *styleCascade
	// interpolations maps an animated custom property to the sample that
	// animates it: the last one added, as a later effect in the effect
	// stack replaces an earlier one for the same property
	// (EffectStack::ActiveInterpolations).
	interpolations map[string]keyframeSample
	// underlying holds the properties to which the last resolveKeyframeStyle
	// gave the underlying value, of a neutral keyframe or `revert-layer`: its
	// names have the scope they have in base, not the one of the effect's
	// @keyframes rule. One that base does not hold has no value in the result.
	underlying map[string]bool
}

// keyframeSample is a keyframe effect at a simple iteration progress.
type keyframeSample struct {
	effect   *KeyframeEffect
	progress float64
}

// newCSSInterpolationEnvironment returns the environment of an element whose
// underlying style is base and whose custom properties are cascade's; both
// are nil for an effect sampled with no element.
func newCSSInterpolationEnvironment(base *Style, cascade *styleCascade) *cssInterpolationEnvironment {
	return &cssInterpolationEnvironment{base: base, cascade: cascade}
}

// addInterpolations enters the custom properties eff animates into the
// cascade, at simpleProgress. A property in importantProps is left out: an
// !important declaration outranks the animation origin, so var() reads it.
// Mirrors the custom-property entries StyleCascade::ApplyInterpolationMap
// gives the animation priority (core/css/resolver/style_cascade.cc:859-892 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (env *cssInterpolationEnvironment) addInterpolations(eff *KeyframeEffect, simpleProgress float64, importantProps map[string]bool) {
	if eff == nil || env.cascade == nil {
		return
	}
	for prop := range eff.Properties {
		if !isCustomProperty(prop) || nonAnimatableProps[prop] || importantProps[prop] {
			continue
		}
		if env.interpolations == nil {
			env.interpolations = make(map[string]keyframeSample)
		}
		env.interpolations[prop] = keyframeSample{effect: eff, progress: simpleProgress}
	}
	if env.interpolations != nil {
		env.cascade.setInterpolations(env.interpolateCustomProperty)
	}
}

// interpolateCustomProperty is styleCascade.interpolate for the custom
// properties in interpolations.
func (env *cssInterpolationEnvironment) interpolateCustomProperty(name string) (value string, ok bool) {
	sample, ok := env.interpolations[name]
	if !ok {
		return "", false
	}
	value, _, ok = env.interpolate(sample.effect, name, sample.progress)
	return value, ok
}

// resolve substitutes the references of prop's keyframe value v, `unset` when
// it is invalid at computed-value time. The value is resolved each time the
// effect is sampled, so a custom property that changes while the animation
// runs changes the animated value. Mirrors
// CSSInterpolationType::MaybeConvertSingleInternal passing an unparsed
// declaration through CSSInterpolationEnvironment::Resolve
// (core/animation/css_interpolation_type.cc:259-267,
// core/animation/css_interpolation_environment.cc:14-25 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) to StyleCascade::Resolve.
func (env *cssInterpolationEnvironment) resolve(prop, v string) string {
	if env.cascade == nil {
		return v
	}
	return env.cascade.resolve(prop, v)
}

// resolveKeyframeStyle is ResolveKeyframeStyle in this environment. The value
// of a custom property eff animates is returned only when eff's
// interpolation is the one in the cascade.
func (env *cssInterpolationEnvironment) resolveKeyframeStyle(eff *KeyframeEffect, simpleProgress float64) map[string]string {
	out := make(map[string]string)
	env.underlying = nil
	if eff == nil || len(eff.Keyframes) == 0 {
		return out
	}
	for prop := range eff.Properties {
		// CSS Animations §3 / Web Animations: a @keyframes declaration for a
		// non-animatable property (e.g. `contain`) is ignored.
		if nonAnimatableProps[prop] {
			continue
		}
		if sample, animated := env.interpolations[prop]; animated {
			if sample.effect == eff {
				// guaranteedInvalid when it has no value: the animation then
				// takes away the element's own.
				out[prop] = env.cascade.lookupAndApply(prop).value
			}
			continue
		}
		value, underlying, ok := env.interpolate(eff, prop, simpleProgress)
		if ok {
			out[prop] = value
		}
		if underlying {
			if env.underlying == nil {
				env.underlying = make(map[string]bool)
			}
			env.underlying[prop] = true
		}
	}
	return out
}

// propertySpecificKeyframe is a keyframe's value of one property. Mirrors
// Keyframe::PropertySpecificKeyframe (core/animation/keyframe.h:213 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type propertySpecificKeyframe struct {
	offset float64
	// declared is the text value was computed from: the keyframe's or, for the
	// underlying value of a custom property, the element's own declaration.
	declared, value string
	easing          TimingFunction
	// underlying is true for the underlying value. known is false when base
	// holds none and its text is not known here: the property is left as it is.
	underlying, known bool
}

// interpolate returns the value of prop in eff at simpleProgress, and whether
// it is the underlying value (of a neutral keyframe or `revert-layer`); ok is
// false when no keyframe yields a value, or that underlying value is not known.
func (env *cssInterpolationEnvironment) interpolate(eff *KeyframeEffect, prop string, simpleProgress float64) (value string, underlying, ok bool) {
	base := env.base
	// Clamp progress into [0,1].
	simpleProgress = math.Max(0, math.Min(simpleProgress, 1))

	// Build the per-property keyframe list: offset -> value.
	pick := func(kf propertySpecificKeyframe) (string, bool, bool) { return kf.value, kf.underlying, kf.known }
	var list []propertySpecificKeyframe
	for _, kf := range eff.Keyframes {
		v, known := kf.Declarations[prop]
		underlying := !known
		if underlying {
			// A property's keyframes are those that declare it, with a
			// neutral keyframe (the underlying value) only at offset 0 or
			// 1 when its first or last keyframe is not there. eff holds a
			// keyframe at both offsets. Mirrors
			// KeyframeEffectModelBase::EnsureKeyframeGroups and
			// PropertySpecificKeyframeGroup::AddSyntheticKeyframeIfRequired
			// (core/animation/keyframe_effect_model.cc:509-553, :846-865 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			if base == nil || kf.Offset != 0 && kf.Offset != 1 {
				continue
			}
			v, known = env.underlyingValue(prop)
		}
		declared := v
		v = env.resolve(prop, v)
		// `revert-layer` removes the animation origin: it is the value from
		// before the animations. Every other CSS-wide keyword stays, for the
		// passes that resolve a declared one.
		if isRevertLayer(v) && base != nil {
			underlying = true
			v, known = env.underlyingValue(prop)
		}
		if underlying && isCustomProperty(prop) && env.cascade != nil {
			declared = env.cascade.declared[prop]
		}
		list = append(list, propertySpecificKeyframe{offset: kf.offsetOrSelf(), declared: declared, value: v, easing: kf.Easing, underlying: underlying, known: known})
	}
	if len(list) == 0 {
		return "", false, false
	}
	sort.Slice(list, func(i, j int) bool { return list[i].offset < list[j].offset })

	// Below the first / above the last keyframe: clamp to the endpoint.
	if simpleProgress <= list[0].offset {
		return pick(list[0])
	}
	if simpleProgress >= list[len(list)-1].offset {
		return pick(list[len(list)-1])
	}
	// Find the bracketing pair [lo, hi] with lo.offset <= p <= hi.offset.
	for i := 0; i+1 < len(list); i++ {
		lo, hi := list[i], list[i+1]
		if simpleProgress < lo.offset || simpleProgress > hi.offset {
			continue
		}
		if hi.offset == lo.offset {
			return pick(hi)
		}
		// Exactly on a keyframe offset: take that keyframe's value.
		if simpleProgress == lo.offset {
			return pick(lo)
		}
		if simpleProgress == hi.offset {
			return pick(hi)
		}
		// Within the segment: easing maps the local fraction, then
		// interpolate. The segment easing is the keyframe k_i's easing
		// (CSS Animations §3: animation-timing-function on a keyframe
		// applies to the segment starting at that keyframe).
		localFraction := (simpleProgress - lo.offset) / (hi.offset - lo.offset)
		easing := lo.easing
		if easing == nil {
			easing = LinearTimingFunction{}
		}
		eased := easing.Evaluate(localFraction, limitRight)
		from, to := env.keywordValue(prop, lo.value), env.keywordValue(prop, hi.value)
		var v string
		if isCustomProperty(prop) && !env.interpolatesCustomProperty(prop, lo, hi) {
			// An unregistered one has no interpolation type but the discrete
			// default (InterpolationTypesMap::Get,
			// core/animation/interpolation_types_map.cc:110-114, :503-504 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			v = flipAtMidpoint(from, to, eased)
		} else {
			v = interpolateValue(prop, from, to, eased, base)
		}
		// The value of a property that does not interpolate is one of the
		// two, the first up to the midpoint (interpolateValue).
		switch {
		case v == from && (v != to || eased < 0.5):
			return pick(lo)
		case v == to:
			return pick(hi)
		}
		return v, false, true
	}
	return "", false, false
}

// interpolatesCustomProperty reports whether the custom property name, of which
// from and to are two keyframe values, is interpolated. Blink does so only for
// one registered with @property, which louis14 does not read. So it guesses:
// the property is interpolated, as a registered one, unless a value comes from
// an attr() or from the property itself, or is a CSS-wide keyword beside the
// underlying value. Those flip, as for one that is not registered.
func (env *cssInterpolationEnvironment) interpolatesCustomProperty(name string, from, to propertySpecificKeyframe) bool {
	_, fromWide := cssWideKeyword(from.value)
	_, toWide := cssWideKeyword(to.value)
	if fromWide && to.underlying || toWide && from.underlying {
		return false
	}
	seen := make(map[string]bool)
	return !env.dependsOnAttrOr(name, from.declared, seen) && !env.dependsOnAttrOr(name, to.declared, seen)
}

// dependsOnAttrOr reports whether value holds an attr() or names the custom
// property name, itself or in a custom property of the element that it names.
// seen are those looked at.
func (env *cssInterpolationEnvironment) dependsOnAttrOr(name, value string, seen map[string]bool) bool {
	references := scanSubstitutionFunctions(value)
	if references.attr || !references.varOrEnv {
		return references.attr
	}
	for tokenizer := NewCSSTokenizer(value); ; {
		token := tokenizer.TokenizeSingle()
		if token.IsEOF() {
			return false
		}
		if token.GetType() != IdentToken {
			continue
		}
		reference := token.Value()
		if reference == name {
			return true
		}
		if env.cascade != nil && !seen[reference] {
			seen[reference] = true
			if env.dependsOnAttrOr(name, env.cascade.declared[reference], seen) {
				return true
			}
		}
	}
}

// underlyingValue returns the underlying value of prop, which a neutral
// keyframe (one that does not declare prop) takes: the base style's value, or
// the property's initial value when the base style does not hold the property:
// the text absentPropertyInitialValues has for it. When that has none, or the
// property is inherited, it is `unset`, and known is false. Mirrors
// CSSInterpolationType::MaybeConvertSingleInternal returning
// MaybeConvertNeutral for a keyframe with no value, over the underlying value
// CSSInterpolationType::MaybeConvertUnderlyingValue reads from the base
// ComputedStyle, which holds every property
// (core/animation/css_interpolation_type.cc:251-252, :414-419 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (env *cssInterpolationEnvironment) underlyingValue(prop string) (value string, known bool) {
	if v, ok := env.baseValue(prop); ok {
		return v, true
	}
	if initial, ok := absentPropertyInitialValues[prop]; ok && !inheritableProperties[prop] {
		return initial, true
	}
	return "unset", false
}

// baseValue is the value of prop in base, which does not hold a custom
// property that the element inherits.
func (env *cssInterpolationEnvironment) baseValue(prop string) (string, bool) {
	if v, ok := env.base.Get(prop); ok || !isCustomProperty(prop) {
		return v, ok
	}
	inherited := env.cascade.inherited(prop)
	return inherited.value, inherited.set
}

// keywordValue is the value that value, prop's in a keyframe, interpolates
// as: what it stands for when it is a CSS-wide keyword, or the keyword itself
// when that is not known here. Mirrors
// CSSInterpolationType::MaybeConvertSingleInternal, which converts them
// all (core/animation/css_interpolation_type.cc:241-316 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (env *cssInterpolationEnvironment) keywordValue(prop, value string) string {
	keyword, wide := cssWideKeyword(value)
	if !wide || env.cascade == nil {
		return value
	}
	if keyword == "revert" {
		if origin, ok := env.cascade.revert.originValue(prop); ok {
			return origin
		}
		keyword = "unset"
	}
	if keyword == "inherit" || keyword == "unset" && (inheritableProperties[prop] || isCustomProperty(prop)) {
		if parent := env.cascade.parent; parent != nil {
			if inherited, ok := parent.Get(prop); ok {
				return inherited
			}
		}
	}
	if initial, ok := initialValueText(prop); ok {
		return initial
	}
	return value
}

// offsetOrSelf returns the keyframe's offset (helper to keep ResolveKeyframeStyle
// readable; Keyframe.Offset is the field).
func (k Keyframe) offsetOrSelf() float64 { return k.Offset }

// interpolateValue interpolates between two CSS values at progress t.
// The value types supported are those the in-scope reftests exercise:
//   - <color> (animation-important-002): interpolated in sRGB;
//   - <filter-value-list> for the filter / backdrop-filter properties
//     (css-filters-animation-* / css-backdrop-filters-animation-*):
//     interpolated component-wise per CSS Filter Effects §interpolation,
//     with a `none` endpoint promoted to the identity-filter list;
//   - <transform-list> for the transform property: blended per-operation
//     per css-transforms §interpolation-of-transforms;
//   - <length-percentage>: blended as a (pixels, percent) component pair,
//     or, when an endpoint is a math function with no such form, as an
//     expression of the two (interpolableLength.interpolate), with viewport-
//     and font-relative units resolved against base.
//
// base is the element's underlying computed style; it supplies the viewport
// dimensions and font metrics for resolving relative length units. It may be
// nil (the element.animate() path), in which case only px lengths,
// percentages and math functions that have a percentage and no relative unit
// interpolate.
//
// t may leave [0, 1], as a timing function does: a length extrapolates within
// the property's range, and every other type stops at the endpoint.
//
// display with exactly one `none` endpoint flips at the none side's edge
// (Blink CSSDisplayInterpolationType); see the branch below.
//
// For value types where interpolation is not implemented, the endpoint is
// returned discretely, flipping at the midpoint (t < 0.5 -> from, else to),
// as Blink's FlipPrimitiveInterpolation does for a non-interpolable pair.
func interpolateValue(prop, from, to string, t float64, base *Style) string {
	if from == to {
		return from
	}
	if t == 0 {
		return from
	}
	if t == 1 {
		return to
	}
	if t < 0 || t > 1 {
		// A timing function may leave [0, 1]. A length extrapolates (see
		// interpolableLength.interpolate); louis14 stops every other type at
		// the endpoint.
		if v, ok := interpolatePropertyLength(prop, lengthEndpoint(prop, from, base), lengthEndpoint(prop, to, base), t, base); ok {
			return v
		}
		if t < 0 {
			return from
		}
		return to
	}
	// display: no halfway flip when exactly one endpoint is none. Mirrors
	// Blink CSSDisplayNonInterpolableValue::Display
	// (core/animation/css_display_interpolation_type.cc:29-40 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520): none->X gives X for any
	// fraction > 0 and X->none keeps X until fraction >= 1 (both endpoints
	// are handled by the early returns above). Only the keywords
	// CSSDisplayInterpolationType::MaybeConvertValue accepts (:139-169) take
	// this path; any other pair falls to the midpoint flip below, as Blink's
	// CSSDefaultInterpolationType does (interpolation_types_map.cc:503-504).
	if prop == "display" {
		f := strings.ToLower(strings.TrimSpace(from))
		tv := strings.ToLower(strings.TrimSpace(to))
		if displayInterpolableKeywords[f] && displayInterpolableKeywords[tv] && (f == "none") != (tv == "none") {
			if f == "none" {
				return to
			}
			return from
		}
	}
	// Filter-list interpolation for the filter / backdrop-filter properties.
	// Per CSS Filter Effects, the two filter-value-lists interpolate
	// component-wise (a `none` endpoint becomes the identity-filter list
	// matching the other side). This routes filter-effects' animated-filter
	// reftests through the single canonical animation path.
	if prop == "filter" || prop == "backdrop-filter" {
		if interp, ok := interpolateFilterValue(from, to, t); ok {
			return interp
		}
	}
	// Transform-list interpolation. Mirrors Blink
	// CSSTransformInterpolationType::MaybeConvertValue
	// (core/animation/css_transform_interpolation_type.cc:90) feeding
	// TransformOperations::Blend
	// (platform/transforms/transform_operations.cc:179) at SHA
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. On !ok (mismatched function
	// lists), the discrete fallback below matches Blink's own
	// matrix-interpolation failure path (progress < 0.5 ? from : to).
	if prop == "transform" {
		if interp, ok := interpolateTransformList(from, to, t, styleConversionData(base)); ok {
			return interp
		}
	}
	// The scale property: three numbers (CSSScaleInterpolationType).
	if prop == "scale" {
		if interp, ok := interpolateScale(from, to, t, styleConversionData(base)); ok {
			return interp
		}
	}
	// Color interpolation (background-color, color, border colors, etc.).
	if isColorProperty(prop) {
		c1, ok1 := ParseColor(from)
		c2, ok2 := ParseColor(to)
		if ok1 && ok2 {
			return lerpColor(c1, c2, t)
		}
	}
	from, to = lengthEndpoint(prop, from, base), lengthEndpoint(prop, to, base)
	if v, ok := interpolatePropertyLength(prop, from, to, t, base); ok {
		return v
	}
	// <number> interpolation for unitless numeric properties (opacity,
	// z-index, flood-opacity, stop-opacity, etc.).
	// Mirrors Blink CSSNumberInterpolationType::MaybeConvertValue at
	// SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f
	// (third_party/blink/renderer/core/animation/css_number_interpolation_type.cc).
	if v, ok := interpolateBareNumber(from, to, t); ok {
		if prop == "order" || prop == "z-index" {
			// ClampNumber (core/animation/number_property_functions.cc:139-142
			// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			number, _ := parseBareNumber(v)
			return formatNum(roundHalfTowardsPositiveInfinity(number))
		}
		return v
	}
	// Discrete fallback for unsupported value types.
	return flipAtMidpoint(from, to, t)
}

// flipAtMidpoint mirrors Blink FlipPrimitiveInterpolation
// (core/animation/primitive_interpolation.h:142 @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f): fraction < 0.5 -> start, else
// end.
func flipAtMidpoint(from, to string, t float64) string {
	if t < 0.5 {
		return from
	}
	return to
}

// isSpacingProperty reports whether prop is letter-spacing or word-spacing.
func isSpacingProperty(prop string) bool {
	return prop == "letter-spacing" || prop == "word-spacing"
}

// spacingPixels returns value as it interpolates for prop: the `normal` of
// letter-spacing and word-spacing is zero pixels
// (LengthPropertyFunctions::GetPixelsForKeyword, core/animation/
// length_property_functions.cc:123-128 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Other values are returned as
// they are.
func spacingPixels(prop, value string) string {
	if isSpacingProperty(prop) && strings.EqualFold(value, "normal") {
		return "0px"
	}
	return value
}

// lengthEndpoint is value as the length interpolation takes it for prop.
func lengthEndpoint(prop, value string, base *Style) string {
	value = spacingPixels(prop, value)
	if isCustomProperty(prop) { // its calc() stays as written
		return value
	}
	if base != nil && takesNoMathFunction(prop) && IsMathFunctionWithPercent(value) {
		if px, ok := base.GetLengthForVal(value); ok {
			return formatPx(clampLength(px))
		}
	}
	return numberText(value, base)
}

// takesNoMathFunction reports whether louis14's reader of prop parses no math
// function, so that a comparison with a percentage has to reach it as the
// pixels GetLengthForVal makes of it, the percentage against the viewport.
// Only a comparison converts so: a calc() with a percentage, and a blended px +
// %, stay text these readers do not read. Blink keeps the expression: teaching
// the readers to evaluate it removes this.
func takesNoMathFunction(prop string) bool {
	switch prop {
	case "background-size", "stroke-dasharray", "stroke-dashoffset", "stroke-width":
		return true
	}
	return false
}

// clampLength makes NaN zero and saturates an infinity, mirroring
// CSSValueClampingUtils::ClampLength (core/css/css_value_clamping_utils.cc:
// 14-20 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func clampLength(v float64) float64 {
	return math.Max(-math.MaxFloat32, math.Min(math.MaxFloat32, clampDouble(v)))
}

// displayInterpolableKeywords is the set of display keywords Blink's
// CSSDisplayInterpolationType::MaybeConvertValue converts
// (core/animation/css_display_interpolation_type.cc:139-169 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
var displayInterpolableKeywords = map[string]bool{
	"block": true, "contents": true, "flex": true, "flow-root": true,
	"grid": true, "grid-lanes": true, "inline": true, "inline-block": true,
	"inline-flex": true, "inline-grid": true, "list-item": true, "none": true,
	"table": true, "table-row": true,
}

// numberText is value, computed when it is a math function of type <number>.
func numberText(value string, base *Style) string {
	if IsMathFunction(value) {
		if number, ok := parseNumberValue(value, ValueRangeAll, (*CSSMathFunctionValue).IsNumber, func() calcContext { return styleConversionData(base) }); ok {
			return formatNum(number)
		}
	}
	return value
}

// interpolateBareNumber linearly interpolates between two bare CSS <number>
// values (e.g. "0.8", "0.0"). Returns the result as a minimal decimal string,
// or false if either input is not a plain number (no unit, no function).
func interpolateBareNumber(from, to string, t float64) (string, bool) {
	a, aok := parseBareNumber(from)
	b, bok := parseBareNumber(to)
	if !aok || !bok {
		return "", false
	}
	v := a + (b-a)*t
	return strconv.FormatFloat(v, 'f', -1, 64), true
}

// parseBareNumber parses a CSS <number> token — a plain decimal (e.g. "0.8",
// "1", "-0.5") with no unit suffix or function syntax. Returns false if the
// input contains any non-numeric characters after optional leading sign.
func parseBareNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	// Reject strings with units or function syntax.
	if strings.ContainsAny(s, "%(") {
		return 0, false
	}
	if strings.HasSuffix(s, "px") || strings.HasSuffix(s, "em") ||
		strings.HasSuffix(s, "rem") || strings.HasSuffix(s, "deg") ||
		strings.HasSuffix(s, "%") {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// interpolableLength is a <length-percentage> endpoint or blend, mirroring
// InterpolableLength (core/animation/interpolable_length.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a length array of a pixel and a
// percentage component, or a math function that has no such form. Relative
// units are resolved to pixels on conversion, so the array has no other
// component; the percentage is resolved at layout.
//
// Divergence: Blink holds the expression as a CSSMathExpressionNode tree.
// louis14's computed values are text that layout evaluates, so the
// expression is held as that text.
type interpolableLength struct {
	px, pct float64
	// hasPct records a percentage in the length array, zero or not.
	hasPct bool
	// expression is the math function, or "" for a length array.
	expression string
}

// maybeConvertLength converts a <length-percentage> endpoint, mirroring
// InterpolableLength::MaybeConvertCSSValue (interpolable_length.cc:58) and
// MaybeConvertLength (:132) @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
// base supplies viewport dimensions and font metrics for relative units; with
// a nil base only px lengths, percentages and math functions that have a
// percentage and no relative unit convert.
func maybeConvertLength(s string, base *Style) (interpolableLength, bool) {
	s = strings.TrimSpace(s)
	if v, ok := ParsePercentage(s); ok {
		return interpolableLength{pct: v, hasPct: true}, true
	}
	if v, ok := parsePxOrZero(s); ok {
		return interpolableLength{px: v}, true
	}
	if IsMathFunctionWithPercent(s) {
		return maybeConvertMathLength(s, base)
	}
	if base != nil {
		if v, ok := base.GetLengthForVal(s); ok {
			return interpolableLength{px: clampLength(v)}, true
		}
	}
	return interpolableLength{}, false
}

// exponentNumber matches a number written with an exponent, unit excluded.
var exponentNumber = regexp.MustCompile(`(?:\d*\.)?\d+[eE][+-]?\d+`)

// maybeConvertMathLength converts a math function with a percentage. Its
// relative lengths are resolved against base, as they are in the computed
// value Blink converts.
func maybeConvertMathLength(s string, base *Style) (interpolableLength, bool) {
	// louis14's text evaluator does not read an exponent inside the calc() that
	// interpolate writes, so write such a number out.
	s = exponentNumber.ReplaceAllStringFunc(s, func(number string) string {
		v, _ := strconv.ParseFloat(number, 64) // out of range is ±Inf or 0
		return formatNum(clampLength(v))
	})
	if base != nil {
		s = computeMathLengthTerms(base, s)
	} else {
		for _, unit := range dimensionUnits(s) {
			if relativeLengthUnits[unit] {
				return interpolableLength{}, false
			}
		}
	}
	stream := NewCSSParserTokenStream(s)
	function, ok := ConsumeLengthOrPercent(stream, ValueRangeAll).(*CSSMathFunctionValue)
	if !ok || !stream.AtEnd() {
		return interpolableLength{}, false
	}
	var length interpolableLength
	if length.accumulateLengthArray(function.expression, 1) {
		length.px, length.pct = clampLength(length.px), clampLength(length.pct)
		return length, true
	}
	// Some math functions (pi, mod()) louis14's text evaluator cannot read at
	// all. Writing one out would lose the value, so it is not interpolable.
	// Blink keeps the parsed tree and has no such case.
	if _, ok := convertLength("calc("+s+" * 1)", initialConversionData()); !ok {
		return interpolableLength{}, false
	}
	return interpolableLength{expression: s}, true
}

// accumulateLengthArray adds node times multiplier to the length array, and
// reports false for an expression that has no px + % form, leaving the array
// partly summed. Mirrors CSSMathExpressionNode::AccumulateLengthArray
// (css_math_expression_node.cc:1480-1485, :3268-3320 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l *interpolableLength) accumulateLengthArray(node CSSMathExpressionNode, multiplier float64) bool {
	// An expression with no percentage is a number of pixels, comparison
	// functions included: InterpolableLength::CreateLength makes a fixed
	// length of a CalcLength expression (interpolable_length.cc:449 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if node.Category() == CalcLength {
		px, ok := node.GetValueIfKnown()
		l.px += px * multiplier
		return ok
	}
	switch node := node.(type) {
	case *CSSMathExpressionNumericLiteral:
		if node.Category() == CalcPercent {
			l.pct += node.DoubleValue() * multiplier
			l.hasPct = true
			return true
		}
	case *CSSMathExpressionOperation:
		switch node.operator {
		case CSSMathOperatorAdd:
			return l.accumulateLengthArray(node.operands[0], multiplier) &&
				l.accumulateLengthArray(node.operands[1], multiplier)
		case CSSMathOperatorSubtract:
			return l.accumulateLengthArray(node.operands[0], multiplier) &&
				l.accumulateLengthArray(node.operands[1], -multiplier)
		case CSSMathOperatorMultiply:
			for i, operand := range node.operands {
				if number, ok := operand.(*CSSMathExpressionNumericLiteral); ok && number.Category() == CalcNumber {
					return l.accumulateLengthArray(node.operands[1-i], multiplier*number.DoubleValue())
				}
			}
		}
	}
	return false
}

// interpolate blends the length toward to, mirroring
// InterpolableLength::MaybeMergeSingles and Interpolate
// (interpolable_length.cc:274, :651 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :267, :644 @ feb46ee808abee961e9321277b70b55697d3f8ad):
// two arrays blend per unit; otherwise the result is
// from * (1 - progress) + to * progress.
func (l interpolableLength) interpolate(to interpolableLength, progress float64) interpolableLength {
	if l.expression == "" && to.expression == "" {
		return interpolableLength{px: blendNumber(l.px, to.px, progress), pct: blendNumber(l.pct, to.pct, progress),
			hasPct: l.hasPct || to.hasPct}
	}
	return interpolableLength{expression: "calc(" + l.cssText() + " * " + formatNum(1-progress) +
		" + " + to.cssText() + " * " + formatNum(progress) + ")"}
}

// cssText is the length as a CSS value, which is also how it stands in an
// expression (InterpolableLength::AsExpression, interpolable_length.cc:540 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :533 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (l interpolableLength) cssText() string {
	if l.expression != "" {
		return l.expression
	}
	// With no pixels, a length that has a percentage is one even at zero
	// (InterpolableLength::CreateLength, interpolable_length.cc:500-501 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if l.hasPct && l.px == 0 && l.pct == 0 {
		return "0%"
	}
	return lengthCSSText(Length{Fixed: l.px, Percent: l.pct})
}

// createCSSValue is the length as a computed value, with valueRange applied
// as InterpolableLength::CreateLength applies it (interpolable_length.cc:449 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :442 @ feb46ee808abee961e9321277b70b55697d3f8ad). A px or percentage value
// is clamped here. A value with both, or an expression, is clamped where it
// is used (the range of Blink's CalculationValue), which louis14 writes as
// max(0px, ...) when the progress was extrapolated. Between 0 and 1 the
// value is a weighted mean of the endpoints, in range where they are, and is
// left bare.
func (l interpolableLength) createCSSValue(valueRange CSSPrimitiveValueRange, extrapolated bool) string {
	if valueRange == ValueRangeNonNegative {
		switch {
		case l.expression == "" && (l.px == 0 || l.pct == 0):
			l.px, l.pct = math.Max(l.px, 0), math.Max(l.pct, 0)
		case extrapolated && (l.expression != "" || l.px < 0 || l.pct < 0):
			return "max(0px, " + l.cssText() + ")"
		}
	}
	return l.cssText()
}

// lengthValueRange mirrors LengthPropertyFunctions::GetValueRange
// (core/animation/length_property_functions.cc:12-51 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with the ranges Blink keeps
// elsewhere for values louis14 blends as one length, @ the same commit:
// font-size (css_font_size_interpolation_type.cc:143), the corner radii, rule
// widths and stroke-dasharray (LengthListPropertyFunctions::GetValueRange,
// length_list_property_functions.cc:73-100), background-size
// (size_interpolation_functions.cc:184), border-image widths and outsets
// (css_border_image_length_box_interpolation_type.cc:403), font-stretch
// (css_font_stretch_interpolation_type.cc:98-106), border-image-slice
// (css_image_slice_interpolation_type.cc:300-302), the intrinsic sizes
// (css_intrinsic_length_interpolation_type.cc:219), the grid track lists
// (interpolable_grid_length.cc:79), the alpha values
// (isAlphaProperty) and the shorthands border-spacing and border-radius, which louis14 holds as
// one value and whose Blink longhands are non-negative. Blink interpolates
// grid-auto-* discretely; louis14 blends them.
func lengthValueRange(prop string) CSSPrimitiveValueRange {
	if isAlphaProperty(prop) {
		return ValueRangeNonNegative
	}
	switch prop {
	case "border-bottom-width", "border-left-width", "border-right-width", "border-top-width",
		"flex-basis", "flow-tolerance", "height", "line-height", "max-height", "max-width",
		"min-height", "min-width", "outline-width", "padding-bottom", "padding-left",
		"padding-right", "padding-top", "path-length", "perspective", "r", "rx", "ry",
		"shape-margin", "stroke-width", "-webkit-border-horizontal-spacing",
		"-webkit-border-vertical-spacing", "column-gap", "row-gap", "column-width",
		"column-height", "width", "tab-size",
		"font-size", "border-bottom-left-radius", "border-bottom-right-radius",
		"border-top-left-radius", "border-top-right-radius", "column-rule-width",
		"row-rule-width", "stroke-dasharray", "background-size",
		"border-image-width", "border-image-outset", "border-spacing",
		"border-radius", "border-image-slice", "font-stretch",
		"contain-intrinsic-width", "contain-intrinsic-height",
		"contain-intrinsic-inline-size", "contain-intrinsic-block-size",
		"grid-template-columns", "grid-template-rows", "grid-auto-columns",
		"grid-auto-rows":
		return ValueRangeNonNegative
	}
	return ValueRangeAll
}

// isAlphaProperty reports whether Blink holds prop as a number in [0, 1]
// (NumberPropertyFunctions::ClampNumber, core/animation/
// number_property_functions.cc:108-146 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 keeps a percentage of one as written, so it blends as a length.
func isAlphaProperty(prop string) bool {
	switch prop {
	case "fill-opacity", "flood-opacity", "opacity", "stop-opacity", "stroke-opacity":
		return true
	}
	return false
}

// interpolateLengthPair blends two <length-percentage> values; progress may
// leave [0, 1]. It reports false when either is not one.
func interpolateLengthPair(from, to string, progress float64, base *Style) (interpolableLength, bool) {
	a, ok := maybeConvertLength(from, base)
	if !ok {
		return interpolableLength{}, false
	}
	b, ok := maybeConvertLength(to, base)
	if !ok {
		return interpolableLength{}, false
	}
	return a.interpolate(b, progress), true
}

// interpolatePropertyLength is interpolateLengthPair as the computed value of
// prop, within the property's range.
func interpolatePropertyLength(prop, from, to string, progress float64, base *Style) (string, bool) {
	length, ok := interpolateLengthPair(from, to, progress, base)
	if !ok {
		return "", false
	}
	if isAlphaProperty(prop) {
		length.pct = math.Min(length.pct, 100) // the upper end of [0, 1]
	}
	return length.createCSSValue(lengthValueRange(prop), progress < 0 || progress > 1), true
}

// interpolateTransformList blends two <transform-list> values, mirroring
// TransformOperations::Blend (platform/transforms/transform_operations.cc:
// 179-215 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): matching operation
// pairs blend per operation, the shorter list padding with identity
// operations; a `none` endpoint is the empty list. It reports false where
// Blink would need matrix interpolation, which louis14 does not port; the
// caller's discrete fallback then matches Blink's failure path.
func interpolateTransformList(from, to string, t float64, ctx calcContext) (string, bool) {
	fromOps, fok := transformListOrNone(from, ctx)
	toOps, tok := transformListOrNone(to, ctx)
	if !fok || !tok {
		return "", false
	}
	blended, ok := toOps.Blend(fromOps, t)
	if !ok {
		return "", false
	}
	return blended.CSSText(), true
}

// interpolateScale blends two values of the scale property as three numbers.
// Mirrors CSSScaleInterpolationType
// (core/animation/css_scale_interpolation_type.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): MaybeConvertValue (:194-241)
// converts one to three factors to (x, y, z), a single factor being a 2D
// scale; `none` is the empty list (CreateInterpolationValue, :158-168), which
// MaybeMergeSingles (:259-276) replaces by the identity (1, 1, 1) when the
// other endpoint has a value; ApplyStandardPropertyValue (:319-336) sets a
// kScale3D operation, or none for the empty list. It reports false for an
// endpoint that is not a scale value.
func interpolateScale(from, to string, t float64, ctx calcContext) (string, bool) {
	start, startNone, ok := scaleInterpolationValue(from, ctx)
	if !ok {
		return "", false
	}
	end, endNone, ok := scaleInterpolationValue(to, ctx)
	if !ok {
		return "", false
	}
	if startNone && endNone {
		return "none", true
	}
	var parts [3]string
	for i := range start {
		parts[i] = formatNum(interpolateNumber(start[i], end[i], t))
	}
	return strings.Join(parts[:], " "), true
}

// interpolateNumber mirrors InterpolableNumber::Interpolate
// (core/animation/interpolable_value.cc:105-115 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Unlike blendNumber it cannot
// overflow between two finite numbers.
func interpolateNumber(from, to, progress float64) float64 {
	return from*(1-progress) + to*progress
}

// scaleInterpolationValue converts a value of the scale property to its three
// factors; isNone says the value is `none`, whose factors are the identity.
func scaleInterpolationValue(val string, ctx calcContext) (factors [3]float64, isNone, ok bool) {
	val = strings.TrimSpace(val)
	if val == "none" {
		return [3]float64{1, 1, 1}, true, true
	}
	op := convertScale(splitShorthandParts(val), ctx)
	if op == nil {
		return factors, false, false
	}
	return [3]float64{op.X, op.Y, op.Z}, false, true
}

// styleConversionData returns the element's length conversion data, or the
// initial style's for a nil base.
func styleConversionData(base *Style) calcContext {
	if base == nil {
		return initialConversionData()
	}
	return base.cssToLengthConversionData()
}

// transformListOrNone builds a keyframe's transform operations: `none` is
// the empty list (it blends as the matching identity list); text that
// yields no operation reports false.
func transformListOrNone(val string, ctx calcContext) (TransformOperations, bool) {
	val = strings.TrimSpace(val)
	if val == "none" {
		return TransformOperations{}, true
	}
	ops := CreateTransformOperations(val, ctx)
	return ops, !ops.IsEmpty()
}

// parsePxOrZero parses a CSS length expressed in px (e.g. "150px") or the
// unitless `0`. Returns the numeric value in px and true on success.
func parsePxOrZero(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "0" {
		return 0, true
	}
	if strings.HasSuffix(s, "px") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
		if err != nil {
			return 0, false
		}
		return v, true
	}
	return 0, false
}

// lerpColor linearly interpolates two colors in (non-premultiplied) sRGB and
// returns an rgb()/rgba() string. Mirrors the simple-sRGB path used by Blink's
// CSSColorInterpolationType for legacy color interpolation.
func lerpColor(a, b Color, t float64) string {
	lerp := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t))
	}
	r := lerp(a.R, b.R)
	g := lerp(a.G, b.G)
	bl := lerp(a.B, b.B)
	alpha := a.A + (b.A-a.A)*t
	if alpha >= 1.0 {
		return "rgb(" + strconv.Itoa(int(r)) + ", " + strconv.Itoa(int(g)) + ", " + strconv.Itoa(int(bl)) + ")"
	}
	return "rgba(" + strconv.Itoa(int(r)) + ", " + strconv.Itoa(int(g)) + ", " +
		strconv.Itoa(int(bl)) + ", " + strconv.FormatFloat(alpha, 'g', -1, 64) + ")"
}

// resolveAnimations reads the 8 animation-* longhands from cascade's style,
// looks up each animation-name in the supplied keyframes maps, and builds a
// ResolvedAnimation per name. keyframesMaps is searched in order.
func resolveAnimations(cascade *styleCascade, keyframesMaps []scopedKeyframes) []ResolvedAnimation {
	style := cascade.style
	nameStr, ok := style.Get("animation-name")
	if !ok || strings.TrimSpace(nameStr) == "" {
		return nil
	}
	names := SplitTopLevelCommas(nameStr)
	if len(names) == 0 {
		return nil
	}
	durations := SplitTopLevelCommas(getOr(style, "animation-duration", "0s"))
	timingFns := SplitTopLevelCommas(getOr(style, "animation-timing-function", "ease"))
	delays := SplitTopLevelCommas(getOr(style, "animation-delay", "0s"))
	iterCounts := SplitTopLevelCommas(getOr(style, "animation-iteration-count", "1"))
	directions := SplitTopLevelCommas(getOr(style, "animation-direction", "normal"))
	fillModes := SplitTopLevelCommas(getOr(style, "animation-fill-mode", "none"))
	playStates := SplitTopLevelCommas(getOr(style, "animation-play-state", "running"))

	// CSS Animations §4: when a longhand list is shorter than animation-name,
	// its values repeat (are "filled" by cycling).
	at := func(list []string, i int, def string) string {
		if len(list) == 0 {
			return def
		}
		return strings.TrimSpace(list[i%len(list)])
	}

	var resolved []ResolvedAnimation
	for i, rawName := range names {
		name := strings.TrimSpace(rawName)
		if name == "" || strings.EqualFold(name, "none") {
			continue
		}
		var frames []KeyframeRule
		var treeScope *html.TreeScope
		// CSS Animations §3: duplicate @keyframes names resolve to the LAST
		// declaration in document order. keyframesMaps is in stylesheet order,
		// so walk it in reverse and take the first (= last-declared) match.
		for j := len(keyframesMaps) - 1; j >= 0; j-- {
			if f, found := keyframesMaps[j].keyframes[name]; found {
				frames, treeScope = f, keyframesMaps[j].scope
				break
			}
		}
		if frames == nil {
			continue
		}
		easing := parseTimingFunction(at(timingFns, i, "ease"))
		tm := Timing{
			StartDelay:        parseAnimationDelay(at(delays, i, "0s")),
			IterationDuration: parseAnimationDuration(at(durations, i, "0s")),
			IterationCount:    parseIterationCount(at(iterCounts, i, "1")),
			Direction:         parseDirection(at(directions, i, "normal")),
			Fill:              parseFillMode(at(fillModes, i, "none")),
			TimingFunction:    easing,
		}
		eff := BuildKeyframeEffect(spreadKeyframeBorderRadius(frames), easing)
		eff.treeScope = treeScope
		eff.setLogicalPropertyResolutionContext(cascade)
		resolved = append(resolved, ResolvedAnimation{
			Name:   name,
			Timing: tm,
			Effect: eff,
			Paused: strings.EqualFold(at(playStates, i, "running"), "paused"),
		})
	}
	return resolved
}

// getOr returns style.Get(prop) or def if unset/empty.
func getOr(style *Style, prop, def string) string {
	if v, ok := style.Get(prop); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

// ApplyAnimations applies in-effect CSS animation keyframe values to a computed
// style, mirroring Blink CSSAnimations::CalculateAnimationUpdate +
// CalculateAnimationActiveInterpolations. It is called from ComputeStyle /
// ComputePseudoElementStyle *after* author-normal declarations and *before* the
// author-!important pass — the animation cascade origin sits between them
// (CSS Cascade §6.3). Properties already set with !important (in importantProps)
// are skipped.
//
// keyframesMaps is the ordered list of @keyframes maps to search for each
// animation-name (Phase 2: document scope only).
//
// Every animation is sampled at local time 0. The document cascade instead
// samples through calculateAnimationUpdate, which can give an animation the
// document timeline's time.
func ApplyAnimations(style *Style, keyframesMaps []map[string][]KeyframeRule, importantProps map[string]bool) {
	scoped := make([]scopedKeyframes, len(keyframesMaps))
	for i, m := range keyframesMaps {
		scoped[i].keyframes = m
	}
	cascade := newStyleCascade(style, nil, nil)
	applyCSSAnimations(style, cascade, resolveAnimations(cascade, scoped), importantProps, nil)
}

// applyCSSAnimations writes the in-effect keyframe values of anims into style.
// localTimes[i] is anims[i]'s local time in seconds; nil means 0 for every
// animation. cascade computes the element's custom properties, which a
// keyframe value's var() reads.
func applyCSSAnimations(style *Style, cascade *styleCascade, anims []ResolvedAnimation, importantProps map[string]bool, localTimes []float64) {
	if len(anims) == 0 {
		return
	}
	// The keyframes' properties are physical ones
	// (setLogicalPropertyResolutionContext).
	for key, logical := range logicalLonghandStorageKeys {
		if importantProps[key] {
			importantProps[cascade.resolveDirectionAwareProperty(logical)] = true
		}
	}
	if importantProps["border-radius"] {
		for _, corner := range borderRadiusLonghands {
			importantProps[corner] = true
		}
	}
	// Capture the underlying (un-animated) style so synthesized neutral
	// keyframes can read base values. style is mutated below, so clone first.
	base := underlyingAnimationStyle(style, cascade)
	if _, ok := base.Get("font-size"); !ok && cascade.parent != nil {
		// The keyframes' font-relative lengths read an inherited one too.
		if fontSize, ok := cascade.parent.Get("font-size"); ok {
			base.Set("font-size", fontSize)
		}
	}
	env := newCSSInterpolationEnvironment(base, cascade)
	// CSS Animations selects keyframes by the SIMPLE iteration progress and
	// applies each keyframe segment's own easing within the segment (the
	// animation-timing-function is the default per-keyframe easing), so a
	// sample is the effect at rt.SimpleProgress.
	var samples []keyframeSample
	animatesCorner := false
	for i, a := range anims {
		var localTime float64
		if localTimes != nil {
			localTime = localTimes[i]
		}
		rt := a.Timing.Resolve(localTime)
		// A current or in-effect animation flags the style
		// (UpdateAnimationFlagsForAnimation, css_animations.cc @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if rt.IsCurrent() || rt.InEffect {
			style.currentAnimations |= a.Effect.currentAnimations
		}
		if !rt.InEffect {
			continue
		}
		// Every in-effect animation's custom properties enter the cascade
		// before any value is sampled: a var() reads the animated value
		// whichever animation animates it.
		env.addInterpolations(a.Effect, rt.SimpleProgress, importantProps)
		samples = append(samples, keyframeSample{effect: a.Effect, progress: rt.SimpleProgress})
		animatesCorner = animatesCorner ||
			slices.ContainsFunc(borderRadiusLonghands, func(corner string) bool { return a.Effect.Properties[corner] })
	}
	if animatesCorner {
		style.spreadBorderRadius() // Style.Set does not, for a corner that is zero.
	}
	for _, sample := range samples {
		values := env.resolveKeyframeStyle(sample.effect, sample.progress)
		// In this order `overflow`, which is held whole too, comes before its
		// longhands, which win.
		for _, prop := range slices.Sorted(maps.Keys(values)) {
			val := values[prop]
			if importantProps[prop] {
				continue
			}
			// expandShorthand may expand `prop` into longhands; an animated
			// shorthand must not overwrite a longhand protected by !important.
			// Expand into a scratch style, then copy only the unprotected keys.
			tmp := NewStyle()
			expandShorthand(tmp, prop, val)
			for lp, lv := range tmp.Properties {
				if importantProps != nil && importantProps[lp] {
					continue
				}
				style.Set(lp, lv)
				style.setCascadePosition(lp, cascadeRankAnimation)
				if scope := style.counterStyleNameScope(lp); scope != nil {
					*scope = sample.effect.treeScope
					if env.underlying[prop] {
						*scope = *base.counterStyleNameScope(lp)
					}
				}
				style.setActiveInterpolation(lp, importantProps)
			}
		}
		for prop := range env.underlying {
			if _, held := values[prop]; held || importantProps[prop] {
				continue
			}
			// It stays without a value, also when an animated custom
			// property would give its declaration one
			// (resolveAnimatedSubstitutions).
			style.setActiveInterpolation(prop, importantProps)
		}
	}
	if animatesCorner && style.holdBorderRadiusWhole() &&
		!slices.ContainsFunc(borderRadiusLonghands, func(corner string) bool { return !style.activeInterpolationsForAnimations[corner] }) {
		style.setActiveInterpolation("border-radius", importantProps)
	}
}

// setActiveInterpolation adds property, a storage key that an animation gave
// its value, to activeInterpolationsForAnimations.
func (s *Style) setActiveInterpolation(property string, importantProps map[string]bool) {
	if s.activeInterpolationsForAnimations == nil {
		s.activeInterpolationsForAnimations = make(map[string]bool)
	}
	// A shorthand held whole gives its longhands their value too.
	for _, key := range declarationKeys(property) {
		if !importantProps[key] {
			s.activeInterpolationsForAnimations[key] = true
		}
	}
	s.activeInterpolationsForAnimations[property] = true
	if isCustomProperty(property) {
		s.setAnimationTainted(property, true)
	}
}

// underlyingAnimationStyle is the underlying style a neutral keyframe reads
// (ResolveKeyframeStyle's base): a clone of style with its logical
// longhands mapped onto their physical ones, as the keyframes' are
// (setLogicalPropertyResolutionContext), and border-radius onto its corners.
func underlyingAnimationStyle(style *Style, cascade *styleCascade) *Style {
	base := style.Clone()
	base.cascadePositions = style.cascadePositions
	for _, property := range []string{"writing-mode", "direction"} {
		if value := cascade.flowDirection(property); value != "" {
			base.Set(property, value)
		}
	}
	resolveDirectionAwareProperties(base)
	base.spreadBorderRadius()
	return base
}

// calculateAnimationUpdate reconciles node's running CSS animations with
// anims, the animations its new style names, and returns the animations to
// apply with each one's inherited time in seconds. Mirrors Blink
// CSSAnimations::CalculateAnimationUpdate
// (core/animation/css/css_animations.cc:1808-2066 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) together with the part of
// CSSAnimations::MaybeApplyPendingUpdate that applies its result (:2322-2420),
// all @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; Blink applies the update
// after the element's style is resolved, and nothing in between reads the
// animations, so louis14 does both here. An element whose style is resolved
// again for a transition (transitionedStyle) is updated again with it.
//
// Each name in the animation-name list is matched against the running
// animations by name and name_index (:1877-1883, :1907-1919):
//
//   - A matched animation keeps its CSSAnimation. A change of
//     animation-play-state pauses or unpauses it, unless script has taken
//     over its play state (:1921-1953, :2322-2337). Its content becomes the
//     new model and specified timing (:2344-2349). Its inherited time is
//     CSSAnimationProxy::CalculateInheritedTime (:204-327): unresolved for an
//     idle (cancelled) animation, which then has no effect, otherwise
//     Animation::UnlimitedCurrentTime.
//   - An unmatched name starts a new CSSAnimation on the document timeline:
//     play(), then pause() when animation-play-state is paused (:2382-2420).
//     Its inherited time is 0 (:325-327), and stays 0 while the play is
//     pending: the frame's PendingAnimations::Update gives the animation its
//     start time.
//
// Running animations no longer listed are cancelled (:2050-2053,
// :2362-2374).
//
// The animation-name list is walked only when baseDisplayNone (the new
// style's display before animations) is false or the element was displayed
// after its previous recalc (node.HasDisplayedStyle), as Blink's
// `style_builder.Display() != EDisplay::kNone || (old_style &&
// old_style->Display() != EDisplay::kNone)` (:1864-1866); otherwise every
// running animation is cancelled and none starts. An element inside a
// display:none subtree runs none either (CSS Animations 1 §2: display:none
// terminates the animations of the element and its descendants).
func calculateAnimationUpdate(node *html.Node, anims []ResolvedAnimation, timeline *html.DocumentTimeline, baseDisplayNone bool) ([]ResolvedAnimation, []float64) {
	var running []html.RunningAnimation
	if node.ElementAnimations != nil {
		running = node.ElementAnimations.CSSAnimations
	}
	if len(anims) == 0 || !parentHasDisplayedStyle(node) || (baseDisplayNone && !node.HasDisplayedStyle) {
		cancelRunningAnimations(running)
		setRunningAnimations(node, nil)
		return nil, nil
	}
	matched := make([]bool, len(running))
	applied := make([]ResolvedAnimation, 0, len(anims))
	localTimes := make([]float64, 0, len(anims))
	updated := make([]html.RunningAnimation, 0, len(anims))
	nameCounts := make(map[string]int)
	for i := range anims {
		a := &anims[i]
		nameIndex := nameCounts[a.Name]
		nameCounts[a.Name]++
		var existing *html.RunningAnimation
		for j := range running {
			if running[j].Name == a.Name && running[j].NameIndex == nameIndex {
				existing = &running[j]
				matched[j] = true
				break
			}
		}
		rec := html.RunningAnimation{Name: a.Name, NameIndex: nameIndex, Paused: a.Paused}
		if existing != nil {
			animation := existing.Animation
			animation.SetAnimationIndex(i)
			// Explicit calls to web-animation play controls override changes
			// to play state via the animation-play-state style: the pause
			// state is toggled only when the new animation-play-state
			// differs from the animation's play state and no sticky state
			// blocks the change (css_animations.cc:1939-1967). An idle
			// (cancelled) animation is never toggled.
			togglePauseState := false
			if a.Paused != existing.Paused && !animation.GetIgnoreCSSPlayState() {
				switch animation.CalculateAnimationPlayState() {
				case html.AnimationPlayStateIdle:
				case html.AnimationPlayStatePaused:
					togglePauseState = !a.Paused
				case html.AnimationPlayStateRunning, html.AnimationPlayStateFinished:
					togglePauseState = a.Paused
				}
			}
			if togglePauseState {
				// update.ToggleAnimationIndexPaused, applied as
				// MaybeApplyPendingUpdate does (:2316-2331).
				if animation.Paused() {
					animation.Unpause()
				} else {
					animation.Animation.Pause()
				}
				animation.ResetIgnoreCSSPlayState()
			}
			// The animation keeps its effect: only the model and the
			// specified timing are new.
			if previous, ok := animation.Effect().(*ResolvedAnimation); ok {
				a.effectState = previous.effectState
			}
			animation.SetEffect(a)
			animation.Update(html.TimingUpdateOnDemand)
			rec.Animation = animation
		} else {
			// The new animation's effect gets its event delegate
			// (css_animations.cc:2379-2385).
			a.effectState = newEffectState(newAnimationEventDelegate(node, a.Name, timeline.GetDocument()))
			animation := html.NewCSSAnimation(timeline, a, node, i, a.Name)
			animation.Animation.Play()
			if a.Paused {
				animation.Animation.Pause()
			}
			animation.ResetIgnoreCSSPlayState()
			animation.Update(html.TimingUpdateOnDemand)
			rec.Animation = animation
		}
		updated = append(updated, rec)
		if rec.Animation.CalculateAnimationPlayState() == html.AnimationPlayStateIdle {
			// A cancelled CSS animation does not become active again due to
			// an animation update.
			continue
		}
		inheritedTime, _ := rec.Animation.UnlimitedCurrentTime()
		applied = append(applied, *a)
		localTimes = append(localTimes, inheritedTime.InSecondsF())
	}
	for j := range running {
		if !matched[j] {
			cancelRunningAnimation(&running[j])
		}
	}
	setRunningAnimations(node, updated)
	return applied, localTimes
}

// setRunningAnimations makes running node's CSS animations
// (CSSAnimations::running_animations_), leaving its transitions alone. An
// element with neither keeps no ElementAnimations.
func setRunningAnimations(node *html.Node, running []html.RunningAnimation) {
	if node.ElementAnimations == nil {
		if len(running) == 0 {
			return
		}
		node.ElementAnimations = &html.ElementAnimations{}
	}
	node.ElementAnimations.CSSAnimations = running
	if len(running) == 0 && len(node.ElementAnimations.Transitions) == 0 {
		node.ElementAnimations = nil
	}
}

// cancelRunningAnimations cancels every animation in running.
func cancelRunningAnimations(running []html.RunningAnimation) {
	for i := range running {
		cancelRunningAnimation(&running[i])
	}
}

// cancelRunningAnimation cancels a CSS animation its element's style no longer
// names, as CSSAnimations::MaybeApplyPendingUpdate does for
// update.CancelledAnimationIndices
// (core/animation/css/css_animations.cc:2362-2374 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the animation loses its owning
// element and is cancelled.
func cancelRunningAnimation(running *html.RunningAnimation) {
	animation := running.Animation
	animation.ClearOwningElement()
	animation.Cancel()
	animation.Update(html.TimingUpdateOnDemand)
}

// recordDisplayedStyle sets node.HasDisplayedStyle after a style recalc from
// the recalc's display before (baseDisplayNone) and after (displayNone)
// animations. An element left undisplayed whose base display is none has its
// CSS animations cancelled, as Blink Element::RecalcOwnStyle cancels them
// when no style is stored and the base style's display is none
// (core/dom/element.cc:5572-5583 @ d4ecdfed88f962439247c2ad36b8fe47805b1520);
// an animation that interpolates display away from none keeps running.
func recordDisplayedStyle(node *html.Node, baseDisplayNone, displayNone bool) {
	node.HasDisplayedStyle = !displayNone && parentHasDisplayedStyle(node)
	if !node.HasDisplayedStyle && baseDisplayNone && node.ElementAnimations != nil {
		node.ElementAnimations.Cancel()
		node.ElementAnimations = nil
	}
}

// parentHasDisplayedStyle reports whether node's flat tree parent was left
// displayed by the current recalc; style resolution is top-down, so the
// parent's HasDisplayedStyle is already this recalc's. A node whose parent
// is not a styled element (the synthetic document root) has a displayed
// parent.
func parentHasDisplayedStyle(node *html.Node) bool {
	p := styleParent(node)
	if p == nil || p.Type != html.ElementNode || p.TagName == "document" {
		return true
	}
	return p.HasDisplayedStyle
}

// DocumentMayAnimate reports whether a style recalc of doc can start, update
// or end an animation or a transition: the document timeline has an
// animation, or an author stylesheet or a style attribute declares an
// animation or transition property or holds @keyframes.
//
// No Blink analog: Blink recalculates the style its dirty bits mark at every
// frame (Document::NeedsLayoutTreeUpdate). louis14 has no dirty bits, so the
// script engine's frame lifecycle uses this to skip a style update no
// animation can observe.
//
// It reads every sheet of the document and its shadow trees, not only the
// active ones
// (ActiveDocumentStylesheets): the frame lifecycle that asks has no viewport
// to evaluate a sheet's media against, and the answer already counts
// declarations under an @media rule that does not match. A declaration in
// a sheet or rule that does not apply costs a style update that starts
// nothing; it never skips one that is needed.
func DocumentMayAnimate(doc *html.Document) bool {
	if len(doc.Timeline().GetAnimations()) > 0 {
		return true
	}
	for _, sheet := range slices.Concat(ParseDocumentStylesheets(doc), ShadowTreeStylesheets(doc)) {
		if len(sheet.Keyframes) > 0 {
			return true
		}
		for i := range sheet.Rules {
			if d := sheet.Rules[i].DeclarationResult; d != nil && declaresAnimationProperty(d.Declarations) {
				return true
			}
		}
	}
	return styleAttributeMayAnimate(doc.Root)
}

// isAnimationPropertyName reports whether name is an animation or transition
// property, a shorthand, a longhand or a prefixed alias of one.
func isAnimationPropertyName(name string) bool {
	return strings.Contains(name, "animation") || strings.Contains(name, "transition")
}

// declaresAnimationProperty reports whether a declaration block declares an
// animation or transition property.
func declaresAnimationProperty(declarations map[string]string) bool {
	for name := range declarations {
		if isAnimationPropertyName(name) {
			return true
		}
	}
	return false
}

// styleAttributeMayAnimate reports whether the style attribute of n or of one
// of its descendants, shadow trees included, names an animation or
// transition property.
func styleAttributeMayAnimate(n *html.Node) bool {
	if n == nil {
		return false
	}
	if style, ok := n.GetAttribute("style"); ok && isAnimationPropertyName(strings.ToLower(style)) {
		return true
	}
	mayAnimate := false
	n.ForEachShadowIncludingChild(func(c *html.Node) {
		mayAnimate = mayAnimate || styleAttributeMayAnimate(c)
	})
	return mayAnimate
}

// collectKeyframesMaps returns the @keyframes maps from a set of stylesheets,
// those of one tree scope, in document order.
func collectKeyframesMaps(maps []scopedKeyframes, stylesheets []*Stylesheet, scope *html.TreeScope) []scopedKeyframes {
	for _, ss := range stylesheets {
		if ss.Keyframes != nil {
			maps = append(maps, scopedKeyframes{ss.Keyframes, scope})
		}
	}
	return maps
}

// scopedKeyframes are the @keyframes rules of one sheet, by name, and the
// tree scope the sheet is in (FindKeyframesRuleResult's rule and tree_scope,
// core/css/resolver/style_resolver.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a nil scope is the document's.
type scopedKeyframes struct {
	keyframes map[string][]KeyframeRule
	scope     *html.TreeScope
}

// --- CSS Filter Effects: filter-list interpolation -------------------------
//
// The filter / backdrop-filter properties animate as a <filter-value-list>.
// Per CSS Filter Effects §interpolation (and Blink's FilterInterpolationType):
//   - two lists with the same filter functions in the same order interpolate
//     component-wise;
//   - if one endpoint is `none`, it is treated as the list of identity filter
//     functions matching the other endpoint (blur(0), brightness(1), ...), so
//     a `none` <-> list animation still interpolates smoothly.
// Mismatched-length / mismatched-function lists are not smoothly
// interpolable; interpolateFilterValue reports !ok and interpolateValue falls
// back to the discrete endpoint.

// interpolateFilterValue interpolates between two CSS filter-value-list
// strings at fraction frac. Returns (value, true) on success.
func interpolateFilterValue(from, to string, frac float64) (string, bool) {
	// Animation interpolation doesn't carry the owning document's BaseDir
	// — interp produces filter strings that already contain whatever URL
	// form was in the keyframe value, so no further base-relative
	// resolution is meaningful here.
	a := parseFilterList(normalizeFilterNone(from))
	b := parseFilterList(normalizeFilterNone(to))
	fromNone := strings.TrimSpace(strings.ToLower(from)) == "none"
	toNone := strings.TrimSpace(strings.ToLower(to)) == "none"

	// If one side is `none`, synthesize an identity list matching the other.
	if fromNone && !toNone {
		a = identityFilterList(b)
	}
	if toNone && !fromNone {
		b = identityFilterList(a)
	}
	if len(a) != len(b) || len(a) == 0 {
		return "", false
	}
	var out []string
	for i := range a {
		if a[i].Name != b[i].Name {
			return "", false
		}
		s, ok := interpolateFilterFunction(a[i], b[i], frac)
		if !ok {
			return "", false
		}
		out = append(out, s)
	}
	return strings.Join(out, " "), true
}

// normalizeFilterNone keeps `none` as-is; parseFilterList returns an empty
// list for it, which the caller replaces with an identity list.
func normalizeFilterNone(v string) string {
	if strings.TrimSpace(strings.ToLower(v)) == "none" {
		return ""
	}
	return v
}

// identityFilterList returns, for each function in ref, the identity
// FilterFunction of the same kind (the value `none` interpolates against).
func identityFilterList(ref []FilterFunction) []FilterFunction {
	out := make([]FilterFunction, len(ref))
	for i, f := range ref {
		id := FilterFunction{Name: f.Name}
		switch f.Name {
		case "blur":
			id.Value = 0
		case "hue-rotate":
			id.Value = 0
		case "drop-shadow":
			id.ShadowOffsetX = 0
			id.ShadowOffsetY = 0
			id.ShadowBlur = 0
			id.ShadowColor = Color{0, 0, 0, 0}
			id.ShadowUseCurrentColor = f.ShadowUseCurrentColor
		default:
			// The "no-op" value for each function: grayscale/sepia/invert
			// have identity 0; brightness/contrast/saturate/opacity have
			// identity 1. `none` interpolates against these.
			switch f.Name {
			case "brightness", "contrast", "saturate", "opacity":
				id.Value = 1
			default:
				id.Value = 0
			}
		}
		out[i] = id
	}
	return out
}

// interpolateFilterFunction interpolates one filter function between a and b.
func interpolateFilterFunction(a, b FilterFunction, t float64) (string, bool) {
	lerp := func(x, y float64) float64 { return x + (y-x)*t }
	switch a.Name {
	case "blur":
		return "blur(" + formatPx(lerp(a.Value, b.Value)) + ")", true
	case "hue-rotate":
		return "hue-rotate(" + formatNum(lerp(a.Value, b.Value)) + "deg)", true
	case "grayscale", "sepia", "invert", "opacity", "brightness", "contrast", "saturate":
		return a.Name + "(" + formatNum(lerp(a.Value, b.Value)) + ")", true
	case "drop-shadow":
		dx := lerp(a.ShadowOffsetX, b.ShadowOffsetX)
		dy := lerp(a.ShadowOffsetY, b.ShadowOffsetY)
		bl := lerp(a.ShadowBlur, b.ShadowBlur)
		cr := uint8(lerp(float64(a.ShadowColor.R), float64(b.ShadowColor.R)))
		cg := uint8(lerp(float64(a.ShadowColor.G), float64(b.ShadowColor.G)))
		cb := uint8(lerp(float64(a.ShadowColor.B), float64(b.ShadowColor.B)))
		ca := lerp(a.ShadowColor.A, b.ShadowColor.A)
		return "drop-shadow(" + formatPx(dx) + " " + formatPx(dy) + " " + formatPx(bl) +
			" rgba(" + formatNum(float64(cr)) + "," + formatNum(float64(cg)) + "," +
			formatNum(float64(cb)) + "," + formatNum(ca) + "))", true
	}
	return "", false
}

func formatPx(v float64) string  { return formatNum(v) + "px" }
func formatNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
