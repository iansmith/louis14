package html

import (
	"errors"
	"math"
	"sort"
	"time"
)

// Animation timing state owned by the document and its elements: the
// document's AnimationClock (read by document.timeline and by CSS animation
// sampling) and each element's running CSS animations.

// ApproximateFrameTime is the time one animation frame advances the
// document's AnimationClock. Mirrors Blink kApproximateFrameTime =
// base::Seconds(1 / 60.0) (core/animation/animation_clock.cc:40 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
const ApproximateFrameTime = time.Second / 60

// AnimationClock is the document's animation time source. Mirrors Blink
// AnimationClock (core/animation/animation_clock.h:46-102 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with time measured from the
// timeline's zero (document load) instead of as base::TimeTicks. The zero
// value reads time 0.
//
// The script engine sets the clock from the frame time in every animation
// frame (UpdateTime). Between frames it lets the clock follow its tick clock,
// the engine's time, one task at a time (SetAllowedToDynamicallyUpdateTime,
// NotifyTaskStart).
type AnimationClock struct {
	time time.Duration

	// canDynamicallyUpdateTime and clock: see
	// SetAllowedToDynamicallyUpdateTime (can_dynamically_update_time_,
	// clock_).
	canDynamicallyUpdateTime bool
	clock                    func() time.Duration

	// currentlyRunningTask and taskForWhichTimeWasCalculated: see
	// NotifyTaskStart (currently_running_task_, a static in Blink, and
	// task_for_which_time_was_calculated_).
	currentlyRunningTask          uint
	taskForWhichTimeWasCalculated uint
}

// UpdateTime moves the clock to t. A t earlier than the current time is
// ignored, so the clock is monotonic. Mirrors Blink AnimationClock::UpdateTime
// (core/animation/animation_clock.cc:45-53 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *AnimationClock) UpdateTime(t time.Duration) {
	c.taskForWhichTimeWasCalculated = c.currentlyRunningTask
	if t < c.time {
		return
	}
	c.time = t
}

// CurrentTime returns the clock's time since the timeline's zero. Mirrors
// Blink AnimationClock::CurrentTime (core/animation/animation_clock.cc:55-88
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): within a rendering lifecycle
// the time does not change; outside one the clock advances itself, once per
// task, to the time the most recent frame would have had.
func (c *AnimationClock) CurrentTime() time.Duration {
	if !c.canDynamicallyUpdateTime || c.clock == nil {
		return c.time
	}
	// Time never moves forward inside a single task, or one long-running
	// script could see several times from document.timeline.currentTime.
	if c.taskForWhichTimeWasCalculated == c.currentlyRunningTask {
		return c.time
	}
	currentTime := c.clock()
	newTime := c.time
	if c.time < currentTime {
		// Predict what the most recent frame timestamp would have been.
		frameShift := (currentTime - c.time) % ApproximateFrameTime
		newTime = currentTime - frameShift
	}
	c.UpdateTime(newTime)
	return c.time
}

// SetAllowedToDynamicallyUpdateTime says whether the clock may advance
// itself from its tick clock: false inside a rendering lifecycle, whose
// frame time is the clock's time throughout, true outside one, where "we
// allow the AnimationClock to dynamically adjust its time to look like it is
// being updated by the rendering lifecycles that never happened". Mirrors
// AnimationClock::SetAllowedToDynamicallyUpdateTime
// (core/animation/animation_clock.h:62-79 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *AnimationClock) SetAllowedToDynamicallyUpdateTime(canDynamicallyUpdateTime bool) {
	c.canDynamicallyUpdateTime = canDynamicallyUpdateTime
}

// NotifyTaskStart tells the clock a new task begins: the first read of the
// time in it may advance the clock. Mirrors AnimationClock::NotifyTaskStart
// (core/animation/animation_clock.h:81-86 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *AnimationClock) NotifyTaskStart() {
	c.currentlyRunningTask++
}

// SetTickClock gives the clock the time source it advances itself from,
// which reads the time since the timeline's zero. Mirrors
// AnimationClock::clock_, a base::TickClock (the default one in Blink; the
// script engine's virtual time here).
func (c *AnimationClock) SetTickClock(clock func() time.Duration) {
	c.clock = clock
}

// ElementAnimations is an element's animation state. Mirrors Blink
// ElementAnimations, whose CssAnimations() holds the element's CSS
// animations (core/animation/element_animations.h:95 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
type ElementAnimations struct {
	// CSSAnimations is the element's running CSS animations, in
	// animation-name order. Mirrors Blink CSSAnimations::running_animations_
	// (core/animation/css/css_animations.h:278 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520).
	CSSAnimations []RunningAnimation

	// Transitions is the element's running CSS transitions by property name.
	// Mirrors Blink CSSAnimations::transitions_, a TransitionMap keyed by
	// PropertyHandle (core/animation/css/css_animations.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	Transitions map[string]*RunningTransition
}

// RunningTransition is one CSS transition that style resolution has started
// on an element. Mirrors Blink CSSAnimations::RunningTransition
// (core/animation/css/css_animations.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink keeps from, to and
// reversing_adjusted_start_value as ComputedStyle pointers and reads only the
// transition's property from them; louis14 keeps that property's computed
// value.
type RunningTransition struct {
	// Animation mirrors RunningTransition::animation.
	Animation *CSSTransition
	// From and To are the property's computed value in the before-change and
	// after-change styles the transition started between.
	From, To string
	// ReversingAdjustedStartValue and ReversingShorteningFactor mirror the
	// fields of the same names
	// (https://drafts.csswg.org/css-transitions-1/#reversing).
	ReversingAdjustedStartValue string
	ReversingShorteningFactor   float64
}

// Cancel cancels the element's CSS animations and transitions and forgets
// them, so a later style recalc starts new ones. Mirrors Blink
// CSSAnimations::Cancel (core/animation/css/css_animations.cc:3311-3331 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), reached as
// element_animations->CssAnimations().Cancel().
func (e *ElementAnimations) Cancel() {
	for i := range e.CSSAnimations {
		animation := e.CSSAnimations[i].Animation
		animation.Cancel()
		animation.Update(TimingUpdateOnDemand)
	}
	e.CSSAnimations = nil
	e.CancelTransitions()
}

// CancelTransitions cancels the element's CSS transitions and forgets them:
// the transition part of CSSAnimations::Cancel
// (core/animation/css/css_animations.cc:3311-3331 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *ElementAnimations) CancelTransitions() {
	for _, property := range e.TransitionProperties() {
		animation := e.Transitions[property].Animation
		animation.Cancel()
		animation.Update(TimingUpdateOnDemand)
	}
	e.Transitions = nil
}

// TransitionProperties returns the property names of the element's running
// transitions in name order. No Blink analog: Blink iterates transitions_
// directly; a Go map has no stable order, and the order shows in the order of
// the events and the style writes a loop over the transitions makes.
func (e *ElementAnimations) TransitionProperties() []string {
	properties := make([]string, 0, len(e.Transitions))
	for property := range e.Transitions {
		properties = append(properties, property)
	}
	sort.Strings(properties)
	return properties
}

// removedFrom runs when n is removed from its parent, for n and each of its
// descendants: the element's stored style is dropped, its CSS animations and
// transitions are cancelled and its pseudo-elements go the same way. Mirrors
// the parts of Blink Element::RemovedFrom louis14 has state for —
// SetComputedStyle(nullptr), element_animations->CssAnimations().Cancel() and
// the pseudo-elements' disposal (core/dom/element.cc:4420-4428, :4515-4521 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; PseudoElement::Dispose,
// core/dom/pseudo_element.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) —
// which ContainerNode::NotifyNodeRemoved calls on every node of the removed
// subtree, each host's shadow tree included (core/dom/container_node.cc:
// 1408-1424 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) removedFrom() {
	n.HasDisplayedStyle = false
	n.ComputedStyle = nil
	if n.ElementAnimations != nil {
		n.ElementAnimations.Cancel()
	}
	n.ClearPseudoElements()
	n.ForEachShadowIncludingChild((*Node).removedFrom)
}

// ForgetComputedStyles drops the style every element and pseudo-element of
// the document stored at its latest style recalc (Node.ComputedStyle), so
// that the next recalc treats each as styled for the first time and starts
// no transition. For a caller that skipped a style recalc script made
// necessary: the stored styles no longer describe the previous frame. No
// Blink analog: Blink never skips one.
func (d *Document) ForgetComputedStyles() {
	var forget func(n *Node)
	forget = func(n *Node) {
		n.ComputedStyle = nil
		for _, pseudo := range n.pseudoElements {
			pseudo.ComputedStyle = nil
		}
		n.ForEachShadowIncludingChild(forget)
	}
	if d.Root != nil {
		forget(d.Root)
	}
}

// RunningAnimation is one CSS animation that style resolution has started on
// an element. Mirrors Blink CSSAnimations::RunningAnimation
// (core/animation/css/css_animations.h:164 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
type RunningAnimation struct {
	// Name is the animation-name.
	Name string
	// NameIndex is n where this is the nth occurrence of Name in the
	// animation-name list, as Blink computes name_index
	// (core/animation/css/css_animations.cc:1877-1883 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520). Name and NameIndex together
	// identify the animation across style recalcs.
	NameIndex int
	// Animation is the CSS animation's Animation object: its play state and
	// current time. Mirrors RunningAnimation::animation.
	Animation *CSSAnimation
	// Paused is the animation-play-state the style last gave this animation
	// (true for paused). Mirrors the entry of
	// RunningAnimation::play_state_list that CalculateAnimationUpdate reads as
	// was_paused (css_animations.cc:1923-1925 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	Paused bool
}

// AnimationTimeDelta is a time or a duration on an animation timeline, in
// seconds. Mirrors Blink AnimationTimeDelta
// (core/animation/animation_time_delta.h:36 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), a double of seconds, so that an
// effect's end time can be infinite.
type AnimationTimeDelta float64

// AnimationTimeDeltaFromMilliseconds mirrors Blink
// ANIMATION_TIME_DELTA_FROM_MILLISECONDS
// (core/animation/animation_time_delta.h:48 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func AnimationTimeDeltaFromMilliseconds(ms float64) AnimationTimeDelta {
	return AnimationTimeDelta(ms / 1000)
}

// InSecondsF mirrors AnimationTimeDelta::InSecondsF
// (core/animation/animation_time_delta.h:54 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d AnimationTimeDelta) InSecondsF() float64 { return float64(d) }

// InMillisecondsF mirrors AnimationTimeDelta::InMillisecondsF
// (core/animation/animation_time_delta.h:55 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d AnimationTimeDelta) InMillisecondsF() float64 { return float64(d) * 1000 }

// IsInf mirrors AnimationTimeDelta::is_inf
// (core/animation/animation_time_delta.h:62 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d AnimationTimeDelta) IsInf() bool { return math.IsInf(float64(d), 0) }

// timeTolerance mirrors Blink TimingCalculations::TimeTolerance: one
// microsecond (core/animation/timing_calculations.cc:27-29 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const timeTolerance AnimationTimeDelta = 0.000001

// greaterThanOrEqualToWithinTimeTolerance mirrors Blink
// TimingCalculations::GreaterThanOrEqualToWithinTimeTolerance
// (core/animation/timing_calculations.cc:58-62 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func greaterThanOrEqualToWithinTimeTolerance(a, b AnimationTimeDelta) bool {
	return a >= b-timeTolerance
}

// optionalAnimationTime is Blink's std::optional<AnimationTimeDelta>, the type
// of Animation::start_time_ and Animation::hold_time_
// (core/animation/animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an animation time that may be
// unresolved.
type optionalAnimationTime struct {
	value    AnimationTimeDelta
	resolved bool
}

// resolvedAnimationTime returns the resolved optionalAnimationTime t. No Blink
// analog: std::optional converts implicitly.
func resolvedAnimationTime(t AnimationTimeDelta) optionalAnimationTime {
	return optionalAnimationTime{value: t, resolved: true}
}

// AnimationEffect is the content of an Animation, as far as the Animation
// reads it. Mirrors Blink AnimationEffect (core/animation/animation_effect.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The effect's timing and
// keyframes live in pkg/css, which implements this interface; Blink caches
// the calculated timing after UpdateInheritedTime, louis14 calculates it from
// the animation's current time on each call.
type AnimationEffect interface {
	// Attach mirrors AnimationEffect::Attach(AnimationEffectOwner*): the
	// effect becomes owner's content.
	Attach(owner *Animation)
	// UpdateInheritedTime mirrors AnimationEffect::UpdateInheritedTime
	// (core/animation/animation_effect.cc:321-380 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which Animation::Update
	// calls with the animation's current time: the effect notifies its event
	// delegate of its phase. inheritedTime is unresolved when isIdle.
	UpdateInheritedTime(inheritedTime AnimationTimeDelta, isIdle bool, reason TimingUpdateReason)
	// SetCancelTime mirrors AnimationEffect::SetCancelTime
	// (core/animation/animation_effect.h:131-133 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the animation's current
	// time when it was cancelled, the elapsed time of its cancel event.
	SetCancelTime(cancelTime AnimationTimeDelta)
	// EndTime is NormalizedTiming().end_time, which Animation::EffectEnd
	// returns (animation.cc:488-491).
	EndTime() AnimationTimeDelta
	// IsCurrent mirrors AnimationEffect::IsCurrent at the inherited time
	// inheritedTime.
	IsCurrent(inheritedTime AnimationTimeDelta) bool
	// IsInEffect mirrors AnimationEffect::IsInEffect at the inherited time
	// inheritedTime.
	IsInEffect(inheritedTime AnimationTimeDelta) bool
}

// AnimationPlayState is an Animation's play state. Mirrors Blink
// V8AnimationPlayState::Enum, generated from the AnimationPlayState enum of
// core/animation/animation.idl @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
type AnimationPlayState int

const (
	AnimationPlayStateIdle AnimationPlayState = iota
	AnimationPlayStateRunning
	AnimationPlayStatePaused
	AnimationPlayStateFinished
)

// String returns the AnimationPlayState IDL enum value, as Blink
// V8AnimationPlayState::AsString does (core/animation/animation.idl @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s AnimationPlayState) String() string {
	switch s {
	case AnimationPlayStateRunning:
		return "running"
	case AnimationPlayStatePaused:
		return "paused"
	case AnimationPlayStateFinished:
		return "finished"
	}
	return "idle"
}

// AnimationPromiseState is the state of an AnimationPromise. Mirrors Blink
// ScriptPromiseProperty::State
// (bindings/core/v8/script_promise_property.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type AnimationPromiseState int

const (
	AnimationPromisePending AnimationPromiseState = iota
	AnimationPromiseResolved
	AnimationPromiseRejected
)

// AnimationPromise is an Animation's ready or finished promise: a promise
// property that can be reset to a new pending promise. Mirrors Blink
// Animation::AnimationPromise, a ScriptPromiseProperty
// (core/animation/animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The
// script binding that hands the promise to JS observes it through Bind.
type AnimationPromise struct {
	executionContext             *ExecutionContext
	state                        AnimationPromiseState
	onResolve, onReject, onReset func()
}

// Bind sets the callbacks the script binding runs when the promise settles or
// is reset to a new pending promise. No Blink analog: ScriptPromiseProperty
// (bindings/core/v8/script_promise_property.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) owns the V8 promise
// itself; pkg/html cannot import the script engine, so pkg/js builds the JS
// promise and observes this one.
func (p *AnimationPromise) Bind(onResolve, onReject, onReset func()) {
	p.onResolve, p.onReject, p.onReset = onResolve, onReject, onReset
}

// GetState mirrors ScriptPromiseProperty::GetState
// (bindings/core/v8/script_promise_property.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *AnimationPromise) GetState() AnimationPromiseState { return p.state }

// IsContextDestroyed reports whether the execution context of the promise's
// animation has ended (Document.Shutdown): it settles no more, and script
// gets none. Mirrors ScriptPromiseProperty::GetExecutionContext, which
// is null then (bindings/core/v8/script_promise_property.h:154-159 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *AnimationPromise) IsContextDestroyed() bool { return p.executionContext.IsContextDestroyed() }

// Resolve mirrors ScriptPromiseProperty::Resolve
// (bindings/core/v8/script_promise_property.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A promise that is not
// pending is left alone.
func (p *AnimationPromise) Resolve() {
	if p.state != AnimationPromisePending || p.IsContextDestroyed() {
		return
	}
	p.state = AnimationPromiseResolved
	if p.onResolve != nil {
		p.onResolve()
	}
}

// Reject mirrors ScriptPromiseProperty::Reject
// (bindings/core/v8/script_promise_property.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with an AbortError,
// the only reason an Animation rejects with. A promise that is not pending is
// left alone.
func (p *AnimationPromise) Reject() {
	if p.state != AnimationPromisePending || p.IsContextDestroyed() {
		return
	}
	p.state = AnimationPromiseRejected
	if p.onReject != nil {
		p.onReject()
	}
}

// Reset mirrors ScriptPromiseProperty::Reset
// (bindings/core/v8/script_promise_property.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the property becomes a
// new pending promise.
func (p *AnimationPromise) Reset() {
	p.state = AnimationPromisePending
	if p.onReset != nil {
		p.onReset()
	}
}

// animationUpdateType mirrors Blink Animation::UpdateType: whether a
// finished-state update follows a seek (core/animation/animation.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type animationUpdateType int

const (
	updateTypeContinuous animationUpdateType = iota
	updateTypeDiscontinuous
)

// animationNotificationType mirrors Blink Animation::NotificationType
// (core/animation/animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type animationNotificationType int

const (
	notificationTypeAsync animationNotificationType = iota
	notificationTypeSync
)

// TimingUpdateReason mirrors Blink TimingUpdateReason
// (core/animation/animation_effect.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TimingUpdateReason int

const (
	TimingUpdateOnDemand TimingUpdateReason = iota
	TimingUpdateForAnimationFrame
)

// Animation is a Web Animations animation: the playback state of an effect on
// a timeline. Mirrors Blink Animation (core/animation/animation.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, core/animation/animation.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); every method names the Blink
// method it ports. louis14 has no compositor, scroll timelines, playback-rate
// changes or animation triggers, so the branches for those are left out: the
// timeline is always the document's (active and monotonically increasing) and
// the playback rate is always 1.
type Animation struct {
	timeline *DocumentTimeline
	content  AnimationEffect

	playbackRate        float64
	startTime           optionalAnimationTime
	holdTime            optionalAnimationTime
	previousCurrentTime optionalAnimationTime

	sequenceNumber uint

	finishedPromise *AnimationPromise
	readyPromise    *AnimationPromise

	pendingPause                bool
	pendingPlay                 bool
	pendingFinishNotification   bool
	hasQueuedMicrotask          bool
	outdated                    bool
	committedFinishNotification bool
	// inactive mirrors Animation::inactive_: the animation was idle or
	// finished at its last animation-frame update and needs no further
	// servicing until it is played or seeked again.
	inactive bool
	// attached is true while the animation is in its timeline's animations
	// (AnimationTimeline::animations_).
	attached bool

	// owningElement mirrors Animation::OwningElement(): the element whose
	// style created a CSS animation, nil once the animation is cancelled by
	// style or for an animation script created.
	owningElement *Node

	// cssAnimation is the CSSAnimation this Animation is the base of, nil
	// for any other kind (Blink DynamicTo<CSSAnimation>).
	cssAnimation *CSSAnimation
	// cssTransition is the CSSTransition this Animation is the base of, nil
	// for any other kind (Blink DynamicTo<CSSTransition>).
	cssTransition *CSSTransition

	// scriptObjects is ScriptObject's: nil until script reads the animation.
	scriptObjects map[any]any
}

// ScriptObject returns the object the scripts of context have for the
// animation, which newObject makes the first time. The animation keeps it, and
// so the two live as long as one of them is held, as an Animation and its
// wrapper do in Blink (ScriptWrappable,
// platform/bindings/script_wrappable.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); pkg/html cannot import the script
// engine.
func (a *Animation) ScriptObject(context any, newObject func() any) any {
	object, ok := a.scriptObjects[context]
	if !ok {
		object = newObject()
		if a.scriptObjects == nil {
			a.scriptObjects = make(map[any]any)
		}
		a.scriptObjects[context] = object
	}
	return object
}

// nextSequenceNumber mirrors Blink NextSequenceNumber (animation.cc:148).
var nextSequenceNumber uint

// initAnimation mirrors the Animation constructor
// (core/animation/animation.cc:411-475 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the animation takes the next
// sequence number and attaches to timeline.
func (a *Animation) initAnimation(timeline *DocumentTimeline, content AnimationEffect) {
	nextSequenceNumber++
	a.timeline = timeline
	a.content = content
	a.playbackRate = 1
	a.sequenceNumber = nextSequenceNumber
	a.inactive = true
	if content != nil {
		content.Attach(a)
	}
	if timeline != nil {
		timeline.AnimationAttached(a)
	}
}

// AsCSSAnimation mirrors Blink DynamicTo<CSSAnimation>(animation)
// (core/animation/css/css_animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) AsCSSAnimation() *CSSAnimation { return a.cssAnimation }

// AsCSSTransition mirrors Blink DynamicTo<CSSTransition>(animation)
// (core/animation/css/css_transition.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) AsCSSTransition() *CSSTransition { return a.cssTransition }

// Inactive mirrors Animation::Inactive() (core/animation/animation.h:214 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) Inactive() bool { return a.inactive }

// IsEventDispatchAllowed mirrors Animation::IsEventDispatchAllowed
// (core/animation/animation.cc:3316-3318 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) IsEventDispatchAllowed() bool {
	return a.Paused() || a.startTime.resolved
}

// Effect mirrors Animation::effect() (core/animation/animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) Effect() AnimationEffect { return a.content }

// SetEffect replaces the animation's content with an effect of the same
// animation, as CSSAnimations::MaybeApplyPendingUpdate updates a running
// animation's model and specified timing in place
// (core/animation/css/css_animations.cc:2344-2349 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and then runs Animation::Update.
func (a *Animation) SetEffect(content AnimationEffect) {
	a.content = content
	if content != nil {
		content.Attach(a)
	}
	a.SetOutdated()
}

// OwningElement mirrors Animation::OwningElement(), which CSSAnimation
// overrides (core/animation/animation.h, core/animation/css/css_animation.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) OwningElement() *Node { return a.owningElement }

// ClearOwningElement mirrors Animation::ClearOwningElement(), which
// CSSAnimation overrides (core/animation/animation.h:131,
// core/animation/css/css_animation.h:29 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) ClearOwningElement() { a.owningElement = nil }

// EffectEnd mirrors Animation::EffectEnd (core/animation/animation.cc:488-491
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) EffectEnd() AnimationTimeDelta {
	if a.content == nil {
		return 0
	}
	return a.content.EndTime()
}

// Limited mirrors Animation::Limited (core/animation/animation.cc:493-502 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) at the animation's current time,
// for the playback rate 1.
func (a *Animation) Limited() bool {
	currentTime, ok := a.CurrentTimeInternal()
	if !ok {
		return false
	}
	return greaterThanOrEqualToWithinTimeTolerance(currentTime, a.EffectEnd())
}

// SetCurrentTime mirrors Animation::setCurrentTime with a resolved time
// (core/animation/animation.cc:593-638 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) SetCurrentTime(newCurrentTime AnimationTimeDelta) {
	a.SetCurrentTimeInternal(newCurrentTime)

	// Synchronously resolve pending pause task.
	if a.pendingPause {
		a.holdTime = resolvedAnimationTime(newCurrentTime)
		a.startTime = optionalAnimationTime{}
		a.pendingPause = false
		if a.readyPromise != nil {
			a.readyPromise.Resolve()
		}
	}

	// Update the finished state.
	a.UpdateFinishedState(updateTypeDiscontinuous, notificationTypeAsync)
	a.addToPendingAnimations()
}

// SetCurrentTimeInternal mirrors Animation::SetCurrentTimeInternal
// (core/animation/animation.cc:643-665 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), "silently setting the current
// time".
func (a *Animation) SetCurrentTimeInternal(newCurrentTime AnimationTimeDelta) {
	previousStartTime, previousHoldTime := a.startTime, a.holdTime

	// Update either the hold time or the start time.
	if a.holdTime.resolved || !a.startTime.resolved || a.timeline == nil || a.playbackRate == 0 {
		a.holdTime = resolvedAnimationTime(newCurrentTime)
	} else {
		a.startTime = a.CalculateStartTime(newCurrentTime)
	}

	// Preserve invariant that we can only set a start time or a hold time in
	// the absence of an active timeline.
	if a.timeline == nil {
		a.startTime = optionalAnimationTime{}
	}

	// Reset the previous current time.
	a.previousCurrentTime = optionalAnimationTime{}

	if previousStartTime != a.startTime || previousHoldTime != a.holdTime {
		a.SetOutdated()
	}
}

// StartTimeInternal mirrors Animation::StartTimeInternal()
// (core/animation/animation.h:293 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) StartTimeInternal() (AnimationTimeDelta, bool) {
	return a.startTime.value, a.startTime.resolved
}

// CurrentTimeInternal mirrors Animation::CurrentTimeInternal
// (core/animation/animation.cc:722-724 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) CurrentTimeInternal() (AnimationTimeDelta, bool) {
	if a.holdTime.resolved {
		return a.holdTime.value, true
	}
	t := a.CalculateCurrentTime()
	return t.value, t.resolved
}

// UnlimitedCurrentTime mirrors Animation::UnlimitedCurrentTime
// (core/animation/animation.cc:726-731 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) UnlimitedCurrentTime() (AnimationTimeDelta, bool) {
	if a.CalculateAnimationPlayState() == AnimationPlayStatePaused || !a.startTime.resolved {
		return a.CurrentTimeInternal()
	}
	t := a.CalculateCurrentTime()
	return t.value, t.resolved
}

// NotifyReady mirrors Animation::NotifyReady
// (core/animation/animation.cc:1088-1106 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) NotifyReady(readyTime AnimationTimeDelta) {
	if a.pendingPlay {
		a.CommitPendingPlay(readyTime)
	} else if a.pendingPause {
		a.CommitPendingPause(readyTime)
	}
}

// CommitPendingPlay mirrors Animation::CommitPendingPlay
// (core/animation/animation.cc:1111-1167 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the pending play task of
// https://www.w3.org/TR/web-animations-1/#playing-an-animation-section. Branch
// B (a pending playback rate) does not arise: louis14 never changes the
// playback rate.
func (a *Animation) CommitPendingPlay(readyTime AnimationTimeDelta) {
	a.pendingPlay = false

	// A: If animation's hold time is resolved, let new start time be
	// ready time - hold time / playback rate, and make the hold time
	// unresolved.
	if a.holdTime.resolved {
		if a.playbackRate == 0 {
			a.startTime = resolvedAnimationTime(readyTime)
		} else {
			a.startTime = resolvedAnimationTime(readyTime - a.holdTime.value/AnimationTimeDelta(a.playbackRate))
			a.holdTime = optionalAnimationTime{}
		}
	}

	// 8.4 Resolve animation's current ready promise with animation.
	if a.readyPromise != nil {
		a.readyPromise.Resolve()
	}

	// 8.5 Run the procedure to update an animation's finished state with
	// the did seek flag set to false, and the synchronously notify flag set
	// to false.
	a.UpdateFinishedState(updateTypeContinuous, notificationTypeAsync)
}

// CommitPendingPause mirrors Animation::CommitPendingPause
// (core/animation/animation.cc:1172-1200 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the pending pause task of
// https://www.w3.org/TR/web-animations-1/#pausing-an-animation-section.
func (a *Animation) CommitPendingPause(readyTime AnimationTimeDelta) {
	a.pendingPause = false

	// 2. If animation's start time is resolved and its hold time is not
	// resolved, let animation's hold time be
	// (ready time - start time) × playback rate.
	if a.startTime.resolved && !a.holdTime.resolved {
		a.holdTime = resolvedAnimationTime((readyTime - a.startTime.value) * AnimationTimeDelta(a.playbackRate))
	}

	// 4. Make animation's start time unresolved.
	a.startTime = optionalAnimationTime{}

	// 5. Resolve animation's current ready promise with animation.
	if a.readyPromise != nil {
		a.readyPromise.Resolve()
	}

	// 6. Update the finished state (continuous, asynchronous).
	a.UpdateFinishedState(updateTypeContinuous, notificationTypeAsync)
}

// CalculateStartTime mirrors Animation::CalculateStartTime
// (core/animation/animation.cc:1339-1350 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) CalculateStartTime(currentTime AnimationTimeDelta) optionalAnimationTime {
	if a.timeline == nil {
		return optionalAnimationTime{}
	}
	return resolvedAnimationTime(a.timeline.CurrentTime() - currentTime/AnimationTimeDelta(a.playbackRate))
}

// CalculateCurrentTime mirrors Animation::CalculateCurrentTime
// (core/animation/animation.cc:1352-1362 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) CalculateCurrentTime() optionalAnimationTime {
	if !a.startTime.resolved || a.timeline == nil {
		return optionalAnimationTime{}
	}
	return resolvedAnimationTime((a.timeline.CurrentTime() - a.startTime.value) * AnimationTimeDelta(a.playbackRate))
}

// CalculateAnimationPlayState mirrors Animation::CalculateAnimationPlayState
// (core/animation/animation.cc:1582-1611 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) CalculateAnimationPlayState() AnimationPlayState {
	// 1. The current time and the start time are unresolved and there is no
	//    pending task: idle.
	if _, ok := a.CurrentTimeInternal(); !ok && !a.startTime.resolved && !a.PendingInternal() {
		return AnimationPlayStateIdle
	}
	// 2. A pending pause task, or the start time is unresolved with no
	//    pending play task: paused.
	if a.pendingPause || (!a.startTime.resolved && !a.pendingPlay) {
		return AnimationPlayStatePaused
	}
	// 3. The current time is resolved and at or past the effect end:
	//    finished.
	if a.Limited() {
		return AnimationPlayStateFinished
	}
	// 4. Otherwise
	return AnimationPlayStateRunning
}

// PendingInternal mirrors Animation::PendingInternal
// (core/animation/animation.cc:1613-1615 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) PendingInternal() bool { return a.pendingPause || a.pendingPlay }

// Paused mirrors Animation::Paused() (core/animation/animation.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) Paused() bool {
	return a.CalculateAnimationPlayState() == AnimationPlayStatePaused
}

// ResetPendingTasks mirrors Animation::ResetPendingTasks
// (core/animation/animation.cc:1622-1643 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) ResetPendingTasks() {
	if !a.PendingInternal() {
		return
	}
	a.pendingPlay = false
	a.pendingPause = false
	// 5. Reject animation's current ready promise with an AbortError and
	//    reset it.
	if a.readyPromise != nil {
		a.rejectAndResetPromise(a.readyPromise)
	}
}

// Pause mirrors Animation::pause → PauseInternal
// (core/animation/animation.cc:1650-1740 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) Pause() {
	if a.pendingPause || a.CalculateAnimationPlayState() == AnimationPlayStatePaused {
		return
	}

	// An unresolved current time seeks to 0 (playback rate >= 0).
	if _, ok := a.CurrentTimeInternal(); !ok {
		a.holdTime = resolvedAnimationTime(0)
	}

	if a.pendingPlay {
		a.pendingPlay = false
	} else if a.readyPromise != nil {
		a.readyPromise.Reset()
	}

	a.pendingPause = true

	a.SetOutdated()
	a.addToPendingAnimations()

	a.UpdateFinishedState(updateTypeContinuous, notificationTypeAsync)
}

// Unpause mirrors Animation::Unpause (core/animation/animation.cc:1744-1754 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the document timeline is
// monotonic, so auto-rewind is disabled.
func (a *Animation) Unpause() {
	if a.CalculateAnimationPlayState() != AnimationPlayStatePaused {
		return
	}
	a.playInternal(false)
}

// Play mirrors Animation::play (core/animation/animation.cc:1759-1764 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): PlayInternal with auto-rewind
// enabled.
func (a *Animation) Play() { a.playInternal(true) }

// playInternal mirrors Animation::PlayInternal
// (core/animation/animation.cc:1769-1956 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// https://www.w3.org/TR/web-animations-1/#playing-an-animation-section, for a
// monotonic timeline and the playback rate 1. autoRewind is
// AutoRewind::kEnabled.
func (a *Animation) playInternal(autoRewind bool) {
	// 1-3.
	abortedPause := a.pendingPause
	hasPendingReadyPromise := false

	// 5. Perform the steps corresponding to the first matching condition.
	currentTime, currentTimeResolved := a.CurrentTimeInternal()
	if autoRewind && (!currentTimeResolved || currentTime < 0 || currentTime >= a.EffectEnd()) {
		a.holdTime = resolvedAnimationTime(0)
	}

	// 7. If animation's hold time is resolved, let its start time be
	//    unresolved.
	if a.holdTime.resolved {
		a.startTime = optionalAnimationTime{}
	}

	// 8. If animation has a pending play task or a pending pause task,
	//    cancel that task and set has pending ready promise to true.
	if a.pendingPlay || a.pendingPause {
		a.pendingPlay = false
		a.pendingPause = false
		hasPendingReadyPromise = true
	}

	// 9. If the hold time is unresolved and aborted pause is false, abort
	//    this procedure.
	if !a.holdTime.resolved && !abortedPause {
		return
	}

	// 10. If has pending ready promise is false, let animation's current
	//     ready promise be a new promise.
	if a.readyPromise != nil && !hasPendingReadyPromise {
		a.readyPromise.Reset()
	}

	// 11. Schedule a task to run as soon as animation is ready.
	a.pendingPlay = true

	a.inactive = false
	a.committedFinishNotification = false
	a.SetOutdated()
	a.addToPendingAnimations()

	// 12. Update the finished state (continuous, asynchronous).
	a.UpdateFinishedState(updateTypeContinuous, notificationTypeAsync)
}

// ErrFinishInfiniteEffect is Animation.Finish's InvalidStateError: "Cannot
// finish Animation with an infinite target effect end."
var ErrFinishInfiniteEffect = errors.New("Cannot finish Animation with an infinite target effect end.")

// Finish mirrors Animation::finish (core/animation/animation.cc:2005-2049 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// https://www.w3.org/TR/web-animations-1/#finishing-an-animation-section.
func (a *Animation) Finish() error {
	if a.EffectEnd().IsInf() {
		return ErrFinishInfiniteEffect
	}

	newCurrentTime := a.EffectEnd()
	a.SetCurrentTimeInternal(newCurrentTime)

	if !a.startTime.resolved && a.timeline != nil {
		a.startTime = a.CalculateStartTime(newCurrentTime)
	}

	if a.pendingPause && a.startTime.resolved {
		a.holdTime = optionalAnimationTime{}
		a.pendingPause = false
		if a.readyPromise != nil {
			a.readyPromise.Resolve()
		}
	}
	if a.pendingPlay && a.startTime.resolved {
		a.pendingPlay = false
		if a.readyPromise != nil {
			a.readyPromise.Resolve()
		}
	}

	a.SetOutdated()
	a.UpdateFinishedState(updateTypeDiscontinuous, notificationTypeSync)
	return nil
}

// UpdateFinishedState mirrors Animation::UpdateFinishedState
// (core/animation/animation.cc:2051-2155 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// https://www.w3.org/TR/web-animations-1/#updating-the-finished-state.
func (a *Animation) UpdateFinishedState(updateType animationUpdateType, notificationType animationNotificationType) {
	didSeek := updateType == updateTypeDiscontinuous
	// 1. Calculate the unconstrained current time.
	var unconstrainedCurrentTime optionalAnimationTime
	if didSeek {
		t, ok := a.CurrentTimeInternal()
		unconstrainedCurrentTime = optionalAnimationTime{value: t, resolved: ok}
	} else {
		unconstrainedCurrentTime = a.CalculateCurrentTime()
	}

	// 2. Conditionally update the hold time.
	if unconstrainedCurrentTime.resolved && a.startTime.resolved && !a.pendingPlay && !a.pendingPause {
		if a.playbackRate > 0 && greaterThanOrEqualToWithinTimeTolerance(unconstrainedCurrentTime.value, a.EffectEnd()) {
			switch {
			case didSeek:
				a.holdTime = unconstrainedCurrentTime
			case a.previousCurrentTime.resolved && a.previousCurrentTime.value > a.EffectEnd():
				a.holdTime = a.previousCurrentTime
			default:
				a.holdTime = resolvedAnimationTime(a.EffectEnd())
			}
		} else if a.playbackRate != 0 {
			// Update start time and reset hold time.
			if didSeek && a.holdTime.resolved {
				a.startTime = a.CalculateStartTime(a.holdTime.value)
			}
			a.holdTime = optionalAnimationTime{}
		}
	}

	// 3. Set the previous current time.
	t, ok := a.CurrentTimeInternal()
	a.previousCurrentTime = optionalAnimationTime{value: t, resolved: ok}

	// 4. Set the current finished state.
	if a.CalculateAnimationPlayState() == AnimationPlayStateFinished {
		if !a.committedFinishNotification {
			// 5. Setup finished notification.
			if notificationType == notificationTypeSync {
				a.CommitFinishNotification()
			} else {
				a.ScheduleAsyncFinish()
			}
		}
	} else {
		// 6. If not finished but the current finished promise is already
		//    resolved, create a new promise.
		a.inactive = false
		a.pendingFinishNotification = false
		a.committedFinishNotification = false
		if a.finishedPromise != nil && a.finishedPromise.GetState() == AnimationPromiseResolved {
			a.finishedPromise.Reset()
		}
	}
}

// ScheduleAsyncFinish mirrors Animation::ScheduleAsyncFinish
// (core/animation/animation.cc:2157-2171 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the finished promise resolves in
// a microtask, because an animation can be in the finished state only
// temporarily. Without a microtask queue (no script engine) the notification
// is committed directly: nothing can observe the difference.
func (a *Animation) ScheduleAsyncFinish() {
	a.pendingFinishNotification = true
	if a.hasQueuedMicrotask {
		return
	}
	enqueue := a.timeline.enqueueMicrotask()
	if enqueue == nil {
		a.AsyncFinishMicrotask()
		return
	}
	a.hasQueuedMicrotask = true
	enqueue(a.AsyncFinishMicrotask)
}

// AsyncFinishMicrotask mirrors Animation::AsyncFinishMicrotask
// (core/animation/animation.cc:2173-2188 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) AsyncFinishMicrotask() {
	// Resolve the finished promise only if the animation is still in a
	// pending finished state.
	if a.pendingFinishNotification {
		// A pending play or pause must resolve before the finish promise.
		if a.PendingInternal() && a.timeline != nil {
			a.NotifyReady(a.timeline.CurrentTime())
		}
		a.CommitFinishNotification()
	}
	a.hasQueuedMicrotask = false
}

// CommitFinishNotification mirrors Animation::CommitFinishNotification
// (core/animation/animation.cc:2190-2210 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the finished notification steps.
// louis14 does not dispatch the AnimationPlaybackEvent `finish` (step 3).
func (a *Animation) CommitFinishNotification() {
	if a.committedFinishNotification {
		return
	}
	a.pendingFinishNotification = false

	// 1. If animation's play state is not equal to finished, abort.
	if a.CalculateAnimationPlayState() != AnimationPlayStateFinished {
		return
	}

	// 2. Resolve animation's current finished promise object with animation.
	if a.finishedPromise != nil {
		a.finishedPromise.Resolve()
	}

	a.committedFinishNotification = true
}

// Finished mirrors Animation::finished (core/animation/animation.cc:2291-2308
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the finished promise, created
// on first use.
func (a *Animation) Finished() *AnimationPromise {
	if a.finishedPromise == nil {
		a.finishedPromise = &AnimationPromise{executionContext: a.GetExecutionContext()}
		// Defer resolving the finished promise if the finish notification
		// task is pending.
		if a.CalculateAnimationPlayState() == AnimationPlayStateFinished && !a.pendingFinishNotification {
			a.finishedPromise.Resolve()
		}
	}
	return a.finishedPromise
}

// Ready mirrors Animation::ready (core/animation/animation.cc:2310-2325 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the ready promise, created on
// first use.
func (a *Animation) Ready() *AnimationPromise {
	isPending := a.PendingInternal()
	if a.readyPromise == nil {
		a.readyPromise = &AnimationPromise{executionContext: a.GetExecutionContext()}
		if !isPending {
			a.readyPromise.Resolve()
		}
	}
	return a.readyPromise
}

// rejectAndResetPromise mirrors Animation::RejectAndResetPromise
// (core/animation/animation.cc:3639-3643 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *Animation) rejectAndResetPromise(p *AnimationPromise) {
	p.Reject()
	p.Reset()
}

// GetExecutionContext mirrors Animation::GetExecutionContext
// (core/animation/animation.cc:2331 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): nil for an animation with no
// timeline. Once it has ended the animation sends no event and settles no
// promise.
func (a *Animation) GetExecutionContext() *ExecutionContext {
	if a.timeline == nil {
		return nil
	}
	return a.timeline.executionContext
}

// SetOutdated mirrors Animation::SetOutdated
// (core/animation/animation.cc:2467-2473 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the animation joins the
// animations its timeline services.
func (a *Animation) SetOutdated() {
	if a.outdated {
		return
	}
	a.outdated = true
	if a.timeline != nil {
		a.timeline.SetOutdatedAnimation(a)
	}
}

// Update mirrors Animation::Update (core/animation/animation.cc:3228-3287 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): bring the finished state up to
// date for an animation frame, and report whether the animation needs
// servicing in later frames. content_->UpdateInheritedTime lets the effect
// notify its event delegate; louis14 samples the effect's values from the
// animation's current time during style resolution instead of caching them
// there. An animation whose execution context has ended notifies nobody.
//
// Blink returns `!inactive_ || TimeToEffectChange()`. An inactive animation is
// idle or finished: an idle one has no start time and a finished one has a
// hold time, and Animation::TimeToEffectChange is unresolved for both
// (core/animation/animation.cc:3320-3324 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the result is !inactive.
func (a *Animation) Update(reason TimingUpdateReason) bool {
	a.outdated = false
	idle := a.CalculateAnimationPlayState() == AnimationPlayStateIdle
	if !idle && reason == TimingUpdateForAnimationFrame {
		a.UpdateFinishedState(updateTypeContinuous, notificationTypeAsync)
	}
	if a.content != nil && !a.GetExecutionContext().IsContextDestroyed() {
		var inheritedTime AnimationTimeDelta
		if !idle {
			inheritedTime, _ = a.CurrentTimeInternal()
		}
		a.content.UpdateInheritedTime(inheritedTime, idle, reason)
	}
	if idle || a.CalculateAnimationPlayState() == AnimationPlayStateFinished {
		// The document timeline is monotonically increasing: an idle or
		// finished animation stays so until script acts on it.
		if reason == TimingUpdateForAnimationFrame {
			a.inactive = true
		}
	}
	return !a.inactive
}

// Cancel mirrors Animation::cancel (core/animation/animation.cc:3346-3392 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// https://www.w3.org/TR/web-animations-1/#canceling-an-animation-section.
// louis14 does not dispatch the AnimationPlaybackEvent `cancel`.
func (a *Animation) Cancel() {
	currentTimeBeforeCancel, _ := a.CurrentTimeInternal()
	if a.CalculateAnimationPlayState() != AnimationPlayStateIdle {
		a.ResetPendingTasks()

		if a.finishedPromise != nil {
			if a.finishedPromise.GetState() == AnimationPromisePending {
				a.finishedPromise.Reject()
			}
			a.finishedPromise.Reset()
		}
	} else {
		// Quietly reset without rejecting promises.
		a.pendingPause = false
		a.pendingPlay = false
	}

	a.holdTime = optionalAnimationTime{}
	a.startTime = optionalAnimationTime{}

	a.SetOutdated()

	// Force dispatch of canceled event.
	if a.content != nil {
		a.content.SetCancelTime(currentTimeBeforeCancel)
	}
	a.Update(TimingUpdateOnDemand)
}

// addToPendingAnimations is the part of Animation::SetCompositorPending
// louis14 has: the animation joins the document's pending animations
// (document_->GetPendingAnimations().Add(this),
// core/animation/animation.cc:2805 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which make it ready at the next
// frame.
func (a *Animation) addToPendingAnimations() {
	if a.timeline != nil {
		a.timeline.pendingAnimations.Add(a)
	}
}

// CSSAnimation is the Animation of a CSS animation. Mirrors Blink CSSAnimation
// (core/animation/css/css_animation.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// core/animation/css/css_animation.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type CSSAnimation struct {
	Animation

	// animationIndex is the animation's position in the computed
	// animation-name list (animation_index_).
	animationIndex int
	animationName  string

	// ignoreCSSPlayState is true once script has called play() or pause():
	// animation-play-state then no longer drives the animation
	// (ignore_css_play_state_).
	ignoreCSSPlayState bool
}

// NewCSSAnimation mirrors the CSSAnimation constructor
// (core/animation/css/css_animation.cc:15-27 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the owning element is the
// effect's target.
func NewCSSAnimation(timeline *DocumentTimeline, content AnimationEffect, owningElement *Node, animationIndex int, animationName string) *CSSAnimation {
	c := &CSSAnimation{animationIndex: animationIndex, animationName: animationName}
	c.cssAnimation = c
	c.owningElement = owningElement
	c.initAnimation(timeline, content)
	return c
}

// AnimationName mirrors CSSAnimation::animationName()
// (core/animation/css/css_animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *CSSAnimation) AnimationName() string { return c.animationName }

// SetAnimationIndex mirrors CSSAnimation::SetAnimationIndex()
// (core/animation/css/css_animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *CSSAnimation) SetAnimationIndex(i int) { c.animationIndex = i }

// Pause mirrors CSSAnimation::pause (core/animation/css/css_animation.cc:45-50
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a script's pause() makes the
// animation ignore animation-play-state.
func (c *CSSAnimation) Pause() {
	c.Animation.Pause()
	c.ignoreCSSPlayState = true
}

// Play mirrors CSSAnimation::play (core/animation/css/css_animation.cc:52-57 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *CSSAnimation) Play() {
	c.Animation.Play()
	c.ignoreCSSPlayState = true
}

// GetIgnoreCSSPlayState mirrors CSSAnimation::GetIgnoreCSSPlayState()
// (core/animation/css/css_animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *CSSAnimation) GetIgnoreCSSPlayState() bool { return c.ignoreCSSPlayState }

// ResetIgnoreCSSPlayState mirrors CSSAnimation::ResetIgnoreCSSPlayState()
// (core/animation/css/css_animation.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *CSSAnimation) ResetIgnoreCSSPlayState() { c.ignoreCSSPlayState = false }

// CSSTransition is the Animation of a CSS transition. Mirrors Blink
// CSSTransition (core/animation/css/css_transition.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// core/animation/css/css_transition.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type CSSTransition struct {
	Animation

	// transitionProperty is the property the transition animates
	// (transition_property_).
	transitionProperty string
	// transitionGeneration is the document's transition generation when the
	// transition started (transition_generation_): transitions one style
	// change event starts share it.
	transitionGeneration uint64
}

// NewCSSTransition mirrors the CSSTransition constructor
// (core/animation/css/css_transition.cc:13-24 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the owning element is the
// effect's target, a pseudo-element node for a pseudo-element's transition.
func NewCSSTransition(timeline *DocumentTimeline, content AnimationEffect, owningElement *Node, transitionGeneration uint64, transitionProperty string) *CSSTransition {
	c := &CSSTransition{transitionProperty: transitionProperty, transitionGeneration: transitionGeneration}
	c.cssTransition = c
	c.owningElement = owningElement
	c.initAnimation(timeline, content)
	return c
}

// TransitionProperty mirrors CSSTransition::transitionProperty()
// (core/animation/css/css_transition.cc:26-28 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *CSSTransition) TransitionProperty() string { return c.transitionProperty }

// TransitionGeneration mirrors CSSTransition::TransitionGeneration()
// (core/animation/css/css_transition.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *CSSTransition) TransitionGeneration() uint64 { return c.transitionGeneration }
