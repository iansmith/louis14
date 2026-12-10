package html

import (
	"errors"
	"math"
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
// AnimationClock (core/animation/animation_clock.h:46 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520), with time measured from the
// timeline's zero (document load) instead of as base::TimeTicks. The zero
// value reads time 0.
//
// louis14 has no frame loop: the synchronous requestAnimationFrame shim in
// pkg/js advances the clock by ApproximateFrameTime per frame callback.
type AnimationClock struct {
	time time.Duration
}

// UpdateTime moves the clock to t. A t earlier than the current time is
// ignored, so the clock is monotonic. Mirrors Blink AnimationClock::UpdateTime
// (core/animation/animation_clock.cc:45-53 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
func (c *AnimationClock) UpdateTime(t time.Duration) {
	if t < c.time {
		return
	}
	c.time = t
}

// CurrentTime returns the clock's time since the timeline's zero. Mirrors
// Blink AnimationClock::CurrentTime (core/animation/animation_clock.h:60 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
func (c *AnimationClock) CurrentTime() time.Duration {
	return c.time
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
// ANIMATION_TIME_DELTA_FROM_MILLISECONDS (animation_time_delta.h:48).
func AnimationTimeDeltaFromMilliseconds(ms float64) AnimationTimeDelta {
	return AnimationTimeDelta(ms / 1000)
}

// InSecondsF mirrors AnimationTimeDelta::InSecondsF (animation_time_delta.h:54).
func (d AnimationTimeDelta) InSecondsF() float64 { return float64(d) }

// InMillisecondsF mirrors AnimationTimeDelta::InMillisecondsF
// (animation_time_delta.h:55).
func (d AnimationTimeDelta) InMillisecondsF() float64 { return float64(d) * 1000 }

// IsInf mirrors AnimationTimeDelta::is_inf (animation_time_delta.h:62).
func (d AnimationTimeDelta) IsInf() bool { return math.IsInf(float64(d), 0) }

// timeTolerance mirrors Blink TimingCalculations::TimeTolerance: one
// microsecond (core/animation/timing_calculations.cc:27-29 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const timeTolerance AnimationTimeDelta = 0.000001

// greaterThanOrEqualToWithinTimeTolerance mirrors Blink
// TimingCalculations::GreaterThanOrEqualToWithinTimeTolerance
// (timing_calculations.cc:58-62).
func greaterThanOrEqualToWithinTimeTolerance(a, b AnimationTimeDelta) bool {
	return a >= b-timeTolerance
}

// optionalAnimationTime is Blink's std::optional<AnimationTimeDelta>: an
// animation time that may be unresolved.
type optionalAnimationTime struct {
	value    AnimationTimeDelta
	resolved bool
}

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
// V8AnimationPlayState::Enum.
type AnimationPlayState int

const (
	AnimationPlayStateIdle AnimationPlayState = iota
	AnimationPlayStateRunning
	AnimationPlayStatePaused
	AnimationPlayStateFinished
)

// String returns the AnimationPlayState IDL enum value.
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
// Animation::AnimationPromise, a ScriptPromiseProperty (animation.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The script binding that hands
// the promise to JS observes it through Bind.
type AnimationPromise struct {
	state                        AnimationPromiseState
	onResolve, onReject, onReset func()
}

// Bind sets the callbacks the script binding runs when the promise settles
// or is reset to a new pending promise.
func (p *AnimationPromise) Bind(onResolve, onReject, onReset func()) {
	p.onResolve, p.onReject, p.onReset = onResolve, onReject, onReset
}

// GetState mirrors ScriptPromiseProperty::GetState.
func (p *AnimationPromise) GetState() AnimationPromiseState { return p.state }

// Resolve mirrors ScriptPromiseProperty::Resolve. A promise that is not
// pending is left alone.
func (p *AnimationPromise) Resolve() {
	if p.state != AnimationPromisePending {
		return
	}
	p.state = AnimationPromiseResolved
	if p.onResolve != nil {
		p.onResolve()
	}
}

// Reject mirrors ScriptPromiseProperty::Reject (with an AbortError, the only
// reason an Animation rejects with). A promise that is not pending is left
// alone.
func (p *AnimationPromise) Reject() {
	if p.state != AnimationPromisePending {
		return
	}
	p.state = AnimationPromiseRejected
	if p.onReject != nil {
		p.onReject()
	}
}

// Reset mirrors ScriptPromiseProperty::Reset: the property becomes a new
// pending promise.
func (p *AnimationPromise) Reset() {
	p.state = AnimationPromisePending
	if p.onReset != nil {
		p.onReset()
	}
}

// animationUpdateType mirrors Blink Animation::UpdateType: whether a
// finished-state update follows a seek (animation.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type animationUpdateType int

const (
	updateTypeContinuous animationUpdateType = iota
	updateTypeDiscontinuous
)

// animationNotificationType mirrors Blink Animation::NotificationType.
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

// Animation is a Web Animations animation: the playback state of an effect
// on a timeline. Mirrors Blink Animation (core/animation/animation.h,
// animation.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); every method
// names the Blink method it ports. louis14 has no compositor, scroll
// timelines, playback-rate changes or animation triggers, so the branches
// for those are left out: the timeline is always the document's (active and
// monotonically increasing) and the playback rate is always 1.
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

	// owningElement mirrors Animation::OwningElement(): the element whose
	// style created a CSS animation, nil once the animation is cancelled by
	// style or for an animation script created.
	owningElement *Node

	// cssAnimation is the CSSAnimation this Animation is the base of, nil
	// for any other kind (Blink DynamicTo<CSSAnimation>).
	cssAnimation *CSSAnimation
}

// nextSequenceNumber mirrors Blink NextSequenceNumber (animation.cc:148).
var nextSequenceNumber uint

// initAnimation mirrors the Animation constructor (animation.cc:411-475):
// the animation takes the next sequence number and attaches to timeline.
func (a *Animation) initAnimation(timeline *DocumentTimeline, content AnimationEffect) {
	nextSequenceNumber++
	a.timeline = timeline
	a.content = content
	a.playbackRate = 1
	a.sequenceNumber = nextSequenceNumber
	a.outdated = true
	if timeline != nil {
		timeline.AnimationAttached(a)
	}
}

// AsCSSAnimation mirrors DynamicTo<CSSAnimation>(animation).
func (a *Animation) AsCSSAnimation() *CSSAnimation { return a.cssAnimation }

// Effect mirrors Animation::effect().
func (a *Animation) Effect() AnimationEffect { return a.content }

// SetEffect replaces the animation's content with an effect of the same
// animation, as CSSAnimations::MaybeApplyPendingUpdate updates a running
// animation's model and specified timing in place (css_animations.cc:
// 2344-2349) and then runs Animation::Update.
func (a *Animation) SetEffect(content AnimationEffect) {
	a.content = content
	a.SetOutdated()
}

// OwningElement mirrors Animation::OwningElement().
func (a *Animation) OwningElement() *Node { return a.owningElement }

// ClearOwningElement mirrors Animation::ClearOwningElement().
func (a *Animation) ClearOwningElement() { a.owningElement = nil }

// EffectEnd mirrors Animation::EffectEnd (animation.cc:488-491).
func (a *Animation) EffectEnd() AnimationTimeDelta {
	if a.content == nil {
		return 0
	}
	return a.content.EndTime()
}

// Limited mirrors Animation::Limited (animation.cc:493-502) at the
// animation's current time, for the playback rate 1.
func (a *Animation) Limited() bool {
	currentTime, ok := a.CurrentTimeInternal()
	if !ok {
		return false
	}
	return greaterThanOrEqualToWithinTimeTolerance(currentTime, a.EffectEnd())
}

// SetCurrentTime mirrors Animation::setCurrentTime with a resolved time
// (animation.cc:593-638).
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
// (animation.cc:643-665), "silently setting the current time".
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

// StartTimeInternal mirrors Animation::StartTimeInternal() (animation.h:293).
func (a *Animation) StartTimeInternal() (AnimationTimeDelta, bool) {
	return a.startTime.value, a.startTime.resolved
}

// CurrentTimeInternal mirrors Animation::CurrentTimeInternal
// (animation.cc:722-724).
func (a *Animation) CurrentTimeInternal() (AnimationTimeDelta, bool) {
	if a.holdTime.resolved {
		return a.holdTime.value, true
	}
	t := a.CalculateCurrentTime()
	return t.value, t.resolved
}

// UnlimitedCurrentTime mirrors Animation::UnlimitedCurrentTime
// (animation.cc:726-731).
func (a *Animation) UnlimitedCurrentTime() (AnimationTimeDelta, bool) {
	if a.CalculateAnimationPlayState() == AnimationPlayStatePaused || !a.startTime.resolved {
		return a.CurrentTimeInternal()
	}
	t := a.CalculateCurrentTime()
	return t.value, t.resolved
}

// NotifyReady mirrors Animation::NotifyReady (animation.cc:1088-1106).
func (a *Animation) NotifyReady(readyTime AnimationTimeDelta) {
	if a.pendingPlay {
		a.CommitPendingPlay(readyTime)
	} else if a.pendingPause {
		a.CommitPendingPause(readyTime)
	}
}

// CommitPendingPlay mirrors Animation::CommitPendingPlay
// (animation.cc:1111-1167), the pending play task of
// https://www.w3.org/TR/web-animations-1/#playing-an-animation-section.
// Branch B (a pending playback rate) does not arise: louis14 never changes
// the playback rate.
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
// (animation.cc:1172-1200), the pending pause task of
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
// (animation.cc:1339-1350).
func (a *Animation) CalculateStartTime(currentTime AnimationTimeDelta) optionalAnimationTime {
	if a.timeline == nil {
		return optionalAnimationTime{}
	}
	return resolvedAnimationTime(a.timeline.CurrentTime() - currentTime/AnimationTimeDelta(a.playbackRate))
}

// CalculateCurrentTime mirrors Animation::CalculateCurrentTime
// (animation.cc:1352-1362).
func (a *Animation) CalculateCurrentTime() optionalAnimationTime {
	if !a.startTime.resolved || a.timeline == nil {
		return optionalAnimationTime{}
	}
	return resolvedAnimationTime((a.timeline.CurrentTime() - a.startTime.value) * AnimationTimeDelta(a.playbackRate))
}

// CalculateAnimationPlayState mirrors Animation::CalculateAnimationPlayState
// (animation.cc:1582-1611).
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

// PendingInternal mirrors Animation::PendingInternal (animation.cc:1613-1615).
func (a *Animation) PendingInternal() bool { return a.pendingPause || a.pendingPlay }

// Paused mirrors Animation::Paused() (animation.h).
func (a *Animation) Paused() bool {
	return a.CalculateAnimationPlayState() == AnimationPlayStatePaused
}

// ResetPendingTasks mirrors Animation::ResetPendingTasks
// (animation.cc:1622-1643).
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

// Pause mirrors Animation::pause → PauseInternal (animation.cc:1650-1740).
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

// Unpause mirrors Animation::Unpause (animation.cc:1744-1754): the document
// timeline is monotonic, so auto-rewind is disabled.
func (a *Animation) Unpause() {
	if a.CalculateAnimationPlayState() != AnimationPlayStatePaused {
		return
	}
	a.playInternal(false)
}

// Play mirrors Animation::play (animation.cc:1759-1764): PlayInternal with
// auto-rewind enabled.
func (a *Animation) Play() { a.playInternal(true) }

// playInternal mirrors Animation::PlayInternal (animation.cc:1769-1956),
// https://www.w3.org/TR/web-animations-1/#playing-an-animation-section, for
// a monotonic timeline and the playback rate 1. autoRewind is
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

	a.committedFinishNotification = false
	a.SetOutdated()
	a.addToPendingAnimations()

	// 12. Update the finished state (continuous, asynchronous).
	a.UpdateFinishedState(updateTypeContinuous, notificationTypeAsync)
}

// ErrFinishInfiniteEffect is Animation.Finish's InvalidStateError: "Cannot
// finish Animation with an infinite target effect end."
var ErrFinishInfiniteEffect = errors.New("Cannot finish Animation with an infinite target effect end.")

// Finish mirrors Animation::finish (animation.cc:2005-2049),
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
// (animation.cc:2051-2155),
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
		a.pendingFinishNotification = false
		a.committedFinishNotification = false
		if a.finishedPromise != nil && a.finishedPromise.GetState() == AnimationPromiseResolved {
			a.finishedPromise.Reset()
		}
	}
}

// ScheduleAsyncFinish mirrors Animation::ScheduleAsyncFinish
// (animation.cc:2157-2171): the finished promise resolves in a microtask,
// because an animation can be in the finished state only temporarily.
// Without a microtask queue (no script engine) the notification is committed
// directly: nothing can observe the difference.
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
// (animation.cc:2173-2188).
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
// (animation.cc:2190-2210), the finished notification steps. louis14 does
// not dispatch the AnimationPlaybackEvent `finish` (step 3).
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

// Finished mirrors Animation::finished (animation.cc:2291-2308): the
// finished promise, created on first use.
func (a *Animation) Finished() *AnimationPromise {
	if a.finishedPromise == nil {
		a.finishedPromise = &AnimationPromise{}
		// Defer resolving the finished promise if the finish notification
		// task is pending.
		if a.CalculateAnimationPlayState() == AnimationPlayStateFinished && !a.pendingFinishNotification {
			a.finishedPromise.Resolve()
		}
	}
	return a.finishedPromise
}

// Ready mirrors Animation::ready (animation.cc:2310-2325): the ready
// promise, created on first use.
func (a *Animation) Ready() *AnimationPromise {
	isPending := a.PendingInternal()
	if a.readyPromise == nil {
		a.readyPromise = &AnimationPromise{}
		if !isPending {
			a.readyPromise.Resolve()
		}
	}
	return a.readyPromise
}

// rejectAndResetPromise mirrors Animation::RejectAndResetPromise
// (animation.cc:3639-3643).
func (a *Animation) rejectAndResetPromise(p *AnimationPromise) {
	p.Reject()
	p.Reset()
}

// SetOutdated mirrors Animation::SetOutdated (animation.cc:2467-2473).
func (a *Animation) SetOutdated() { a.outdated = true }

// Update mirrors Animation::Update (animation.cc:3228-3287): bring the
// finished state up to date for an animation frame. louis14 samples the
// effect from the animation's current time during style resolution instead
// of caching it in content_->UpdateInheritedTime.
func (a *Animation) Update(reason TimingUpdateReason) {
	a.outdated = false
	idle := a.CalculateAnimationPlayState() == AnimationPlayStateIdle
	if !idle && reason == TimingUpdateForAnimationFrame {
		a.UpdateFinishedState(updateTypeContinuous, notificationTypeAsync)
	}
}

// Cancel mirrors Animation::cancel (animation.cc:3346-3392),
// https://www.w3.org/TR/web-animations-1/#canceling-an-animation-section.
// louis14 does not dispatch the AnimationPlaybackEvent `cancel`.
func (a *Animation) Cancel() {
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
	a.Update(TimingUpdateOnDemand)
}

// addToPendingAnimations is the part of Animation::SetCompositorPending
// louis14 has: the animation joins the document's pending animations
// (document_->GetPendingAnimations().Add(this), animation.cc:2805), which
// make it ready at the next frame.
func (a *Animation) addToPendingAnimations() {
	if a.timeline != nil {
		a.timeline.pendingAnimations.Add(a)
	}
}

// CSSAnimation is the Animation of a CSS animation. Mirrors Blink
// CSSAnimation (core/animation/css/css_animation.h, css_animation.cc @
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
// (css_animation.cc:15-27): the owning element is the effect's target.
func NewCSSAnimation(timeline *DocumentTimeline, content AnimationEffect, owningElement *Node, animationIndex int, animationName string) *CSSAnimation {
	c := &CSSAnimation{animationIndex: animationIndex, animationName: animationName}
	c.cssAnimation = c
	c.owningElement = owningElement
	c.initAnimation(timeline, content)
	return c
}

// AnimationName mirrors CSSAnimation::animationName().
func (c *CSSAnimation) AnimationName() string { return c.animationName }

// SetAnimationIndex mirrors CSSAnimation::SetAnimationIndex().
func (c *CSSAnimation) SetAnimationIndex(i int) { c.animationIndex = i }

// Pause mirrors CSSAnimation::pause (css_animation.cc:45-50): a script's
// pause() makes the animation ignore animation-play-state.
func (c *CSSAnimation) Pause() {
	c.Animation.Pause()
	c.ignoreCSSPlayState = true
}

// Play mirrors CSSAnimation::play (css_animation.cc:52-57).
func (c *CSSAnimation) Play() {
	c.Animation.Play()
	c.ignoreCSSPlayState = true
}

// GetIgnoreCSSPlayState mirrors CSSAnimation::GetIgnoreCSSPlayState().
func (c *CSSAnimation) GetIgnoreCSSPlayState() bool { return c.ignoreCSSPlayState }

// ResetIgnoreCSSPlayState mirrors CSSAnimation::ResetIgnoreCSSPlayState().
func (c *CSSAnimation) ResetIgnoreCSSPlayState() { c.ignoreCSSPlayState = false }
