package html

import "testing"

// LOU-1080: CSSTransition objects, pseudo-element nodes and the composite
// order of transitions. Blink citations are @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// transitionOn gives n a running transition of property recorded in its
// ElementAnimations, as style resolution does, with a 10s effect.
func (d *modelDocument) transitionOn(n *Node, property string, generation uint64) *CSSTransition {
	transition := NewCSSTransition(d.Timeline(), testEffect{end: 10}, n, generation, property)
	transition.Animation.Play()
	if n.ElementAnimations == nil {
		n.ElementAnimations = &ElementAnimations{}
	}
	if n.ElementAnimations.Transitions == nil {
		n.ElementAnimations.Transitions = make(map[string]*RunningTransition)
	}
	n.ElementAnimations.Transitions[property] = &RunningTransition{Animation: transition}
	return transition
}

// A CSSTransition is an Animation that knows its property, its generation and
// its owning element (css_transition.cc:13-28).
func TestCSSTransition(t *testing.T) {
	d := newModelDocument()
	transition := d.transitionOn(d.div, "opacity", 3)
	if got := transition.TransitionProperty(); got != "opacity" {
		t.Errorf("transitionProperty = %q, want opacity", got)
	}
	if got := transition.TransitionGeneration(); got != 3 {
		t.Errorf("generation = %d, want 3", got)
	}
	if transition.OwningElement() != d.div {
		t.Error("owning element is not the element")
	}
	if transition.Animation.AsCSSTransition() != transition {
		t.Error("AsCSSTransition does not return the transition")
	}
	if transition.Animation.AsCSSAnimation() != nil {
		t.Error("a transition is also a CSSAnimation")
	}
	if d.playing("a", 0).Animation.AsCSSTransition() != nil {
		t.Error("a CSS animation is also a CSSTransition")
	}
	wantPlayState(t, &transition.Animation, AnimationPlayStateRunning)
	if !transition.PendingInternal() {
		t.Error("a played transition is not pending")
	}
}

// An animation may dispatch events once it has a start time or is paused
// (Animation::IsEventDispatchAllowed, animation.cc:3316-3318).
func TestAnimationIsEventDispatchAllowed(t *testing.T) {
	d := newModelDocument()
	transition := d.transitionOn(d.div, "opacity", 1)
	if transition.IsEventDispatchAllowed() {
		t.Error("a play-pending animation may dispatch events")
	}
	d.frame(0)
	if !transition.IsEventDispatchAllowed() {
		t.Error("an animation with a start time may not dispatch events")
	}
}

// The composite order of CSS transitions and animations
// (Animation::HasLowerCompositeOrdering, animation.cc:948-1040): transitions
// before animations; then by originating element in tree order, an element
// before its ::before and that before its ::after; two transitions then by
// generation and property name.
func TestCompositeOrderOfTransitions(t *testing.T) {
	d := newModelDocument()
	second := &Node{Type: ElementNode, TagName: "p", Parent: d.Root}
	d.Root.Children = append(d.Root.Children, second)
	before, after := d.div.EnsurePseudoElement("before"), d.div.EnsurePseudoElement("after")

	// Created in the reverse of the expected order, so that sequence numbers
	// cannot produce it.
	animation := d.playing("a", 0)
	onSecond := d.transitionOn(second, "color", 1)
	onAfter := d.transitionOn(after, "color", 1)
	onBefore := d.transitionOn(before, "color", 1)
	laterGeneration := d.transitionOn(d.div, "color", 2)
	width := d.transitionOn(d.div, "width", 1)
	opacity := d.transitionOn(d.div, "opacity", 1)

	want := []*Animation{
		&opacity.Animation, &width.Animation, &laterGeneration.Animation,
		&onBefore.Animation, &onAfter.Animation, &onSecond.Animation,
		&animation.Animation,
	}
	got := d.GetAnimations()
	if len(got) != len(want) {
		t.Fatalf("document.getAnimations() returned %d animations, want %d", len(got), len(want))
	}
	name := func(a *Animation) string {
		if transition := a.AsCSSTransition(); transition != nil {
			return transition.OwningElement().TagName + " " + transition.TransitionProperty()
		}
		return "animation " + a.AsCSSAnimation().AnimationName()
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("getAnimations()[%d] = %s, want %s", i, name(got[i]), name(want[i]))
		}
	}

	// The element's own list leaves its pseudo-elements' animations out.
	wantOwn := []*Animation{&opacity.Animation, &width.Animation, &laterGeneration.Animation, &animation.Animation}
	d.div.ElementAnimations.CSSAnimations = []RunningAnimation{{Name: "a", Animation: animation}}
	own := d.div.GetAnimations()
	if len(own) != len(wantOwn) {
		t.Fatalf("element.getAnimations() returned %d animations, want %d", len(own), len(wantOwn))
	}
	for i := range wantOwn {
		if own[i] != wantOwn[i] {
			t.Errorf("element.getAnimations()[%d] = %s, want %s", i, name(own[i]), name(wantOwn[i]))
		}
	}

	// A transition that lost its owning element sorts with the other
	// animations, by sequence number (AnimationPriority, animation.cc:186-206).
	opacity.ClearOwningElement()
	if !hasLowerCompositeOrdering(&animation.Animation, &opacity.Animation, nil) {
		t.Error("an ownerless transition sorts before a CSS animation")
	}
}

// A pseudo-element node belongs to its originating element without being one
// of its children, and is disposed of with its animations
// (core/dom/pseudo_element.h).
func TestPseudoElementNode(t *testing.T) {
	d := newModelDocument()
	if d.div.GetPseudoElement("before") != nil {
		t.Fatal("an element has a pseudo-element before one is created")
	}
	before := d.div.EnsurePseudoElement("before")
	if d.div.EnsurePseudoElement("before") != before || d.div.GetPseudoElement("before") != before {
		t.Error("EnsurePseudoElement created a second node")
	}
	if !before.IsPseudoElement() || d.div.IsPseudoElement() {
		t.Error("IsPseudoElement is wrong for the pseudo-element or its originating element")
	}
	if before.OriginatingElement() != d.div || d.div.OriginatingElement() != d.div {
		t.Error("OriginatingElement is not the element")
	}
	if got := before.PseudoElementNameForEvents(); got != "::before" {
		t.Errorf("PseudoElementNameForEvents = %q, want ::before", got)
	}
	if got := d.div.PseudoElementNameForEvents(); got != "" {
		t.Errorf("an element's PseudoElementNameForEvents = %q, want empty", got)
	}
	if len(d.div.Children) != 0 {
		t.Error("the pseudo-element is among its originating element's children")
	}
	if !d.isConnected(before) {
		t.Error("the pseudo-element of a connected element is not connected")
	}

	transition := d.transitionOn(before, "opacity", 1)
	before.ComputedStyle = "style"
	d.frame(1)
	d.div.ClearPseudoElement("before")
	if d.div.GetPseudoElement("before") != nil {
		t.Error("ClearPseudoElement left the node")
	}
	wantPlayState(t, &transition.Animation, AnimationPlayStateIdle)
	if before.ComputedStyle != nil || before.Parent != nil {
		t.Error("the disposed pseudo-element keeps its style or its parent")
	}
	d.div.ClearPseudoElement("before") // no pseudo-element: nothing to do
}

// Removing an element cancels its transitions and those of its
// pseudo-elements, and drops the stored styles (Element::RemovedFrom,
// element.cc:4420-4428, :4515-4521).
func TestRemovedElementCancelsTransitions(t *testing.T) {
	d := newModelDocument()
	after := d.div.EnsurePseudoElement("after")
	onDiv := d.transitionOn(d.div, "opacity", 1)
	onAfter := d.transitionOn(after, "opacity", 1)
	d.div.ComputedStyle = "style"
	d.frame(1)

	d.Root.RemoveChild(d.div)
	wantPlayState(t, &onDiv.Animation, AnimationPlayStateIdle)
	wantPlayState(t, &onAfter.Animation, AnimationPlayStateIdle)
	if d.div.ElementAnimations.Transitions != nil {
		t.Error("the removed element keeps its transitions")
	}
	if d.div.ComputedStyle != nil {
		t.Error("the removed element keeps its computed style")
	}
	if d.div.GetPseudoElement("after") != nil {
		t.Error("the removed element keeps its pseudo-element")
	}
}

// AnimationsNeedingUpdateCount counts the animations a later frame moves: a
// pending or a running one, not a paused or a finished one
// (AnimationTimeline::AnimationsNeedingUpdateCount, animation_timeline.cc:86-98).
func TestAnimationsNeedingUpdateCount(t *testing.T) {
	d := newModelDocument()
	if got := d.Timeline().AnimationsNeedingUpdateCount(); got != 0 {
		t.Fatalf("an empty timeline needs %d updates", got)
	}
	running := d.transitionOn(d.div, "opacity", 1)
	paused := d.playing("paused", 0)
	if got := d.Timeline().AnimationsNeedingUpdateCount(); got != 2 {
		t.Errorf("two pending animations: count = %d, want 2", got)
	}
	d.frame(0)
	paused.Animation.Pause()
	if got := d.Timeline().AnimationsNeedingUpdateCount(); got != 2 {
		t.Errorf("one running, one pause-pending: count = %d, want 2", got)
	}
	d.frame(1)
	if got := d.Timeline().AnimationsNeedingUpdateCount(); got != 1 {
		t.Errorf("one running, one paused: count = %d, want 1", got)
	}
	d.frame(11)
	wantPlayState(t, &running.Animation, AnimationPlayStateFinished)
	if got := d.Timeline().AnimationsNeedingUpdateCount(); got != 0 {
		t.Errorf("one finished, one paused: count = %d, want 0", got)
	}
}

// recordingEffect records what its animation tells it.
type recordingEffect struct {
	testEffect
	owner   *Animation
	updates []recordedUpdate
}

type recordedUpdate struct {
	inheritedTime AnimationTimeDelta
	isIdle        bool
	reason        TimingUpdateReason
}

func (e *recordingEffect) Attach(owner *Animation) { e.owner = owner }
func (e *recordingEffect) UpdateInheritedTime(inheritedTime AnimationTimeDelta, isIdle bool, reason TimingUpdateReason) {
	e.updates = append(e.updates, recordedUpdate{inheritedTime, isIdle, reason})
}

// An animation attaches its effect and tells it the inherited time on every
// update, idle or not (Animation::Update, animation.cc:3228-3287).
func TestAnimationUpdatesItsEffect(t *testing.T) {
	d := newModelDocument()
	effect := &recordingEffect{testEffect: testEffect{end: 10}}
	transition := NewCSSTransition(d.Timeline(), effect, d.div, 1, "opacity")
	if effect.owner != &transition.Animation {
		t.Fatal("the effect is not attached to its animation")
	}
	transition.Animation.Play()
	d.frame(0)
	d.frame(2)
	last := effect.updates[len(effect.updates)-1]
	if last.isIdle || last.inheritedTime.InSecondsF() != 2 || last.reason != TimingUpdateForAnimationFrame {
		t.Errorf("update in the frame at 2s = %+v", last)
	}
	transition.Animation.Cancel()
	transition.Animation.Update(TimingUpdateOnDemand)
	last = effect.updates[len(effect.updates)-1]
	if !last.isIdle || last.reason != TimingUpdateOnDemand {
		t.Errorf("update after cancel = %+v, want idle on demand", last)
	}

	other := &recordingEffect{testEffect: testEffect{end: 10}}
	transition.Animation.SetEffect(other)
	if other.owner != &transition.Animation {
		t.Error("SetEffect did not attach the new effect")
	}
}

// Animation frame events are dispatched in the order they were queued, once
// (Document::EnqueueAnimationFrameEvent).
func TestAnimationFrameEventQueue(t *testing.T) {
	d := newModelDocument()
	if d.HasAnimationFrameEvents() {
		t.Fatal("a new document has queued events")
	}
	d.EnqueueAnimationFrameEvent(&TransitionEvent{Type: "transitionrun"})
	d.EnqueueAnimationFrameEvent(&TransitionEvent{Type: "transitionstart"})
	if !d.HasAnimationFrameEvents() {
		t.Error("queued events are not reported")
	}
	events := takeTransitionEvents(d.Document)
	if len(events) != 2 || events[0].Type != "transitionrun" || events[1].Type != "transitionstart" {
		t.Errorf("taken events = %v", events)
	}
	if d.HasAnimationFrameEvents() || len(takeTransitionEvents(d.Document)) != 0 {
		t.Error("the queue is not empty after it was taken")
	}
	if d.TransitionGeneration() != 0 {
		t.Error("a new document's transition generation is not 0")
	}
	d.IncrementTransitionGeneration()
	if d.TransitionGeneration() != 1 {
		t.Error("IncrementTransitionGeneration did not advance the generation")
	}
}

// ForgetComputedStyles drops every stored style, the pseudo-elements'
// included, and leaves the animations alone.
func TestForgetComputedStyles(t *testing.T) {
	d := newModelDocument()
	before := d.div.EnsurePseudoElement("before")
	transition := d.transitionOn(d.div, "opacity", 1)
	d.Root.ComputedStyle, d.div.ComputedStyle, before.ComputedStyle = "root", "div", "before"
	d.ForgetComputedStyles()
	if d.Root.ComputedStyle != nil || d.div.ComputedStyle != nil || before.ComputedStyle != nil {
		t.Error("a stored style survived ForgetComputedStyles")
	}
	if d.div.GetPseudoElement("before") != before {
		t.Error("ForgetComputedStyles removed the pseudo-element")
	}
	wantPlayState(t, &transition.Animation, AnimationPlayStateRunning)
	(&Document{}).ForgetComputedStyles() // no root: nothing to do
}

// takeTransitionEvents takes the document's queued animation frame events,
// which the test expects to be transition events.
func takeTransitionEvents(doc *Document) []*TransitionEvent {
	var events []*TransitionEvent
	for _, event := range doc.TakeAnimationFrameEvents() {
		events = append(events, event.(*TransitionEvent))
	}
	return events
}
