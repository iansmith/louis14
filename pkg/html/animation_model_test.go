package html

import (
	"errors"
	"math"
	"testing"
	"time"
)

// LOU-1079: the Web Animations timing model of Animation / CSSAnimation on the
// document timeline. The expected values follow the procedures of
// https://www.w3.org/TR/web-animations-1/ as Blink implements them in
// core/animation/animation.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b
// (play :1769-1956, pending play task :1111-1167, pause :1650-1740, pending
// pause task :1172-1200, finish :2005-2049, update finished state
// :2051-2155, cancel :3346-3392).

// testEffect is an AnimationEffect with a fixed end time, current before its
// end and in effect up to and including it (fill-mode forwards).
type testEffect struct{ end AnimationTimeDelta }

func (e testEffect) Attach(*Animation)                                                {}
func (e testEffect) UpdateInheritedTime(AnimationTimeDelta, bool, TimingUpdateReason) {}
func (e testEffect) SetCancelTime(AnimationTimeDelta)                                 {}
func (e testEffect) EndTime() AnimationTimeDelta                                      { return e.end }
func (e testEffect) IsCurrent(t AnimationTimeDelta) bool {
	return t < e.end
}
func (e testEffect) IsInEffect(t AnimationTimeDelta) bool { return t >= 0 && t <= e.end }

// modelDocument is a document with one <div> under its root and a microtask
// queue the test drains with runMicrotasks.
type modelDocument struct {
	*Document
	div        *Node
	microtasks []func()
}

func newModelDocument() *modelDocument {
	root := &Node{Type: ElementNode, TagName: "html"}
	div := &Node{Type: ElementNode, TagName: "div", Parent: root}
	root.Children = []*Node{div}
	d := &modelDocument{Document: &Document{Root: root}, div: div}
	d.EnqueueMicrotask = func(fn func()) { d.microtasks = append(d.microtasks, fn) }
	return d
}

func (d *modelDocument) runMicrotasks() {
	for len(d.microtasks) > 0 {
		fn := d.microtasks[0]
		d.microtasks = d.microtasks[1:]
		fn()
	}
}

// frame advances the clock to seconds and runs the frame's pending-animation
// update, as the script engine does at a frame boundary.
func (d *modelDocument) frame(seconds float64) {
	d.AnimationClock.UpdateTime(time.Duration(seconds * float64(time.Second)))
	d.Timeline().ServiceAnimations(TimingUpdateForAnimationFrame)
	d.Timeline().GetPendingAnimations().Update()
	d.runMicrotasks()
}

// playing returns a CSS animation named name with a 10s effect, play() called
// on it as CSSAnimations does for a new animation.
func (d *modelDocument) playing(name string, index int) *CSSAnimation {
	a := NewCSSAnimation(d.Timeline(), testEffect{end: 10}, d.div, index, name)
	a.Animation.Play()
	return a
}

func wantCurrentTime(t *testing.T, a *Animation, want float64) {
	t.Helper()
	got, ok := a.CurrentTimeInternal()
	if !ok {
		t.Fatalf("current time unresolved, want %v", want)
	}
	if math.Abs(got.InSecondsF()-want) > 1e-9 {
		t.Errorf("current time = %vs, want %vs", got.InSecondsF(), want)
	}
}

func wantPlayState(t *testing.T, a *Animation, want AnimationPlayState) {
	t.Helper()
	if got := a.CalculateAnimationPlayState(); got != want {
		t.Errorf("play state = %v, want %v", got, want)
	}
}

// A played animation is pending, held at 0, until the frame that makes it
// ready; that frame's time becomes its start time and resolves ready.
func TestAnimationPlayIsPendingUntilReady(t *testing.T) {
	d := newModelDocument()
	a := &d.playing("a", 0).Animation

	if !a.PendingInternal() {
		t.Error("pending = false right after play()")
	}
	wantPlayState(t, a, AnimationPlayStateRunning)
	wantCurrentTime(t, a, 0)
	if _, ok := a.StartTimeInternal(); ok {
		t.Error("start time resolved before the animation is ready")
	}
	ready := a.Ready()
	if ready.GetState() != AnimationPromisePending {
		t.Errorf("ready state = %v before the first frame, want pending", ready.GetState())
	}

	d.frame(2)
	if a.PendingInternal() {
		t.Error("pending = true after the frame that makes the animation ready")
	}
	if start, ok := a.StartTimeInternal(); !ok || start != 2 {
		t.Errorf("start time = %v (resolved %v), want 2", start, ok)
	}
	if ready.GetState() != AnimationPromiseResolved {
		t.Errorf("ready state = %v after the frame, want resolved", ready.GetState())
	}
	wantCurrentTime(t, a, 0)

	d.frame(5)
	wantCurrentTime(t, a, 3)
}

// The current time stops at the effect end; reaching it resolves finished in
// a microtask.
func TestAnimationFinishesAtEffectEnd(t *testing.T) {
	d := newModelDocument()
	a := &d.playing("a", 0).Animation
	finished := a.Finished()
	d.frame(0)

	d.frame(9)
	wantPlayState(t, a, AnimationPlayStateRunning)
	if finished.GetState() != AnimationPromisePending {
		t.Errorf("finished state = %v before the end, want pending", finished.GetState())
	}

	d.frame(25)
	wantCurrentTime(t, a, 10)
	wantPlayState(t, a, AnimationPlayStateFinished)
	if finished.GetState() != AnimationPromiseResolved {
		t.Errorf("finished state = %v past the end, want resolved", finished.GetState())
	}
}

// finish() seeks to the effect end and resolves both promises without a
// frame or a microtask checkpoint: it updates the finished state with the
// synchronously notify flag set (animation.cc:2005-2049).
func TestAnimationFinishSeeksToEndAndResolves(t *testing.T) {
	d := newModelDocument()
	a := &d.playing("a", 0).Animation
	ready, finished := a.Ready(), a.Finished()

	if err := a.Finish(); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	wantCurrentTime(t, a, 10)
	wantPlayState(t, a, AnimationPlayStateFinished)
	if a.PendingInternal() {
		t.Error("pending = true after finish()")
	}
	if ready.GetState() != AnimationPromiseResolved {
		t.Errorf("ready state = %v after finish(), want resolved", ready.GetState())
	}
	if finished.GetState() != AnimationPromiseResolved {
		t.Errorf("finished state = %v after finish(), want resolved", finished.GetState())
	}
}

// Reaching the effect end during playback notifies asynchronously: finished
// resolves at the next microtask checkpoint, not during the frame's update
// (ScheduleAsyncFinish, animation.cc:2157-2186).
func TestAnimationNaturalFinishResolvesInMicrotask(t *testing.T) {
	d := newModelDocument()
	a := &d.playing("a", 0).Animation
	finished := a.Finished()
	d.frame(0)

	d.AnimationClock.UpdateTime(25 * time.Second)
	d.Timeline().ServiceAnimations(TimingUpdateForAnimationFrame)
	if finished.GetState() != AnimationPromisePending {
		t.Errorf("finished state = %v before the microtask checkpoint, want pending", finished.GetState())
	}
	d.runMicrotasks()
	if finished.GetState() != AnimationPromiseResolved {
		t.Errorf("finished state = %v after the microtask checkpoint, want resolved", finished.GetState())
	}
}

func TestAnimationFinishWithInfiniteEffectEndFails(t *testing.T) {
	d := newModelDocument()
	a := NewCSSAnimation(d.Timeline(), testEffect{end: AnimationTimeDelta(math.Inf(1))}, d.div, 0, "a")
	a.Animation.Play()
	if err := a.Animation.Finish(); !errors.Is(err, ErrFinishInfiniteEffect) {
		t.Errorf("Finish = %v, want ErrFinishInfiniteEffect", err)
	}
}

// Setting the current time of a running animation moves its start time, so
// the animation keeps advancing from the new time.
func TestAnimationSetCurrentTimeSeeks(t *testing.T) {
	d := newModelDocument()
	a := &d.playing("a", 0).Animation
	d.frame(1)

	a.SetCurrentTime(4)
	wantCurrentTime(t, a, 4)
	d.frame(3)
	wantCurrentTime(t, a, 6)

	// Seeking a pending animation holds it at the new time until it is ready.
	b := &d.playing("b", 1).Animation
	b.SetCurrentTime(7)
	wantCurrentTime(t, b, 7)
	d.frame(4)
	wantCurrentTime(t, b, 7)
	d.frame(5)
	wantCurrentTime(t, b, 8)
}

// A paused animation holds its current time; play() resumes from it.
func TestAnimationPauseHoldsCurrentTime(t *testing.T) {
	d := newModelDocument()
	a := &d.playing("a", 0).Animation
	d.frame(0)
	d.frame(2)

	a.Pause()
	if !a.PendingInternal() {
		t.Error("pending = false right after pause()")
	}
	wantPlayState(t, a, AnimationPlayStatePaused)
	d.frame(3)
	if a.PendingInternal() {
		t.Error("pending = true after the frame that commits the pause")
	}
	wantCurrentTime(t, a, 3)
	d.frame(6)
	wantCurrentTime(t, a, 3)

	a.Play()
	wantPlayState(t, a, AnimationPlayStateRunning)
	d.frame(7)
	wantCurrentTime(t, a, 3)
	d.frame(8)
	wantCurrentTime(t, a, 4)
}

// An animation paused before its first frame is held at 0 once ready.
func TestAnimationPausedBeforeReadyHoldsAtZero(t *testing.T) {
	d := newModelDocument()
	a := &d.playing("a", 0).Animation
	a.Pause()
	d.frame(5)
	wantPlayState(t, a, AnimationPlayStatePaused)
	wantCurrentTime(t, a, 0)
	if a.PendingInternal() {
		t.Error("pending = true after the frame")
	}
}

// cancel() makes the animation idle and rejects a pending finished promise,
// leaving a new pending one in its place.
func TestAnimationCancelMakesIdle(t *testing.T) {
	d := newModelDocument()
	a := &d.playing("a", 0).Animation
	d.frame(1)
	finished := a.Finished()
	rejected := false
	finished.Bind(nil, func() { rejected = true }, nil)

	a.Cancel()
	wantPlayState(t, a, AnimationPlayStateIdle)
	if _, ok := a.CurrentTimeInternal(); ok {
		t.Error("current time resolved after cancel()")
	}
	if !rejected {
		t.Error("finished promise was not rejected by cancel()")
	}
	if finished.GetState() != AnimationPromisePending {
		t.Errorf("finished state = %v after cancel(), want a new pending promise", finished.GetState())
	}
}

// CSSAnimation.Pause/Play record that script took over the play state
// (CSSAnimation::pause / play, css_animation.cc @ a9f50e52).
func TestCSSAnimationScriptPlayStateOverridesCSS(t *testing.T) {
	d := newModelDocument()
	a := d.playing("a", 0)
	if a.GetIgnoreCSSPlayState() {
		t.Error("ignore-CSS-play-state set on a new animation")
	}
	a.Pause()
	if !a.GetIgnoreCSSPlayState() {
		t.Error("ignore-CSS-play-state not set by pause()")
	}
	a.ResetIgnoreCSSPlayState()
	a.Play()
	if !a.GetIgnoreCSSPlayState() {
		t.Error("ignore-CSS-play-state not set by play()")
	}
}

// Document.GetAnimations lists the current-or-in-effect animations of
// connected elements in composite order: by owning element in tree order,
// then by position in animation-name (Animation::HasLowerCompositeOrdering,
// animation.cc:948-1040; DocumentAnimations::getAnimations,
// document_animations.cc:404-426).
func TestDocumentGetAnimationsCompositeOrder(t *testing.T) {
	d := newModelDocument()
	second := &Node{Type: ElementNode, TagName: "p", Parent: d.Root}
	d.Root.Children = append(d.Root.Children, second)

	onSecond := NewCSSAnimation(d.Timeline(), testEffect{end: 10}, second, 0, "s")
	onSecond.Animation.Play()
	divB := d.playing("b", 1)
	divA := d.playing("a", 0)

	got := d.GetAnimations()
	want := []*Animation{&divA.Animation, &divB.Animation, &onSecond.Animation}
	if len(got) != len(want) {
		t.Fatalf("GetAnimations returned %d animations, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("GetAnimations()[%d] = %q, want %q", i, got[i].AsCSSAnimation().AnimationName(), want[i].AsCSSAnimation().AnimationName())
		}
	}

	// A cancelled (idle) animation and one whose element left the tree drop
	// out.
	divB.Animation.Cancel()
	d.Root.Children = d.Root.Children[:1]
	second.Parent = nil
	got = d.GetAnimations()
	if len(got) != 1 || got[0] != &divA.Animation {
		t.Errorf("GetAnimations after cancel and removal returned %d animations, want only \"a\"", len(got))
	}
}

// runningOn gives n a running CSS animation recorded in its
// ElementAnimations, as style resolution does.
func (d *modelDocument) runningOn(n *Node, name string) *CSSAnimation {
	a := NewCSSAnimation(d.Timeline(), testEffect{end: 10}, n, 0, name)
	a.Animation.Play()
	n.ElementAnimations = &ElementAnimations{CSSAnimations: []RunningAnimation{{Name: name, Animation: a}}}
	return a
}

// Removing an element from the document cancels its CSS animations and those
// of its descendants, and forgets them, so re-inserting it starts new ones.
// Mirrors Element::RemovedFrom → CSSAnimations::Cancel
// (core/dom/element.cc:4515-4521, core/animation/css/css_animations.cc:
// 3311-3331 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRemovedElementCancelsCSSAnimations(t *testing.T) {
	for _, remove := range []struct {
		name string
		fn   func(d *modelDocument)
	}{
		{"NotifyNodeDetached", func(d *modelDocument) { d.NotifyNodeDetached(d.div) }},
		{"RemoveChild", func(d *modelDocument) { d.Root.RemoveChild(d.div) }},
	} {
		d := newModelDocument()
		child := &Node{Type: ElementNode, TagName: "span", Parent: d.div}
		d.div.Children = []*Node{child}
		onDiv := d.runningOn(d.div, "a")
		onChild := d.runningOn(child, "b")
		d.frame(1)

		remove.fn(d)
		for _, a := range []*CSSAnimation{onDiv, onChild} {
			if got := a.CalculateAnimationPlayState(); got != AnimationPlayStateIdle {
				t.Errorf("%s: animation %q play state = %v, want idle", remove.name, a.AnimationName(), got)
			}
		}
		for _, n := range []*Node{d.div, child} {
			if n.ElementAnimations != nil && len(n.ElementAnimations.CSSAnimations) != 0 {
				t.Errorf("%s: <%s> keeps %d running animations", remove.name, n.TagName, len(n.ElementAnimations.CSSAnimations))
			}
			if got := n.GetAnimations(); len(got) != 0 {
				t.Errorf("%s: <%s>.GetAnimations() returns %d animations, want 0", remove.name, n.TagName, len(got))
			}
		}
	}
}

// The timeline does not keep an animation nothing can reach: an idle
// animation without an owning element (a CSS animation style cancelled) is
// detached when animations are serviced, where in Blink it waits in the weak
// AnimationTimeline::animations_ to be collected. Playing it again
// attaches it again (Animation::SetOutdated →
// AnimationTimeline::SetOutdatedAnimation, animation.cc:2467-2473,
// animation_timeline.cc:183-190 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestServiceAnimationsDetachesUnreachableAnimations(t *testing.T) {
	d := newModelDocument()
	kept := d.playing("kept", 0)
	dropped := d.playing("dropped", 1)
	d.frame(1)

	dropped.ClearOwningElement()
	dropped.Animation.Cancel()
	d.frame(2)
	attached := d.Timeline().GetAnimations()
	if len(attached) != 1 || attached[0] != &kept.Animation {
		t.Fatalf("timeline keeps %d animations after the frame, want only \"kept\"", len(attached))
	}

	dropped.Animation.Play()
	if got := len(d.Timeline().GetAnimations()); got != 2 {
		t.Fatalf("timeline has %d animations after play(), want 2", got)
	}
	d.frame(3)
	d.frame(5)
	wantCurrentTime(t, &dropped.Animation, 2)
}

// Servicing a timeline with no animations does nothing, and one with
// animations on several elements needs no tree walk: a document with no root
// is serviced without a panic. Blink sorts by pointer order there
// (CompareAnimations, animation_timeline.cc:45-52).
func TestServiceAnimationsNeedsNoTree(t *testing.T) {
	d := newModelDocument()
	d.frame(1)

	second := &Node{Type: ElementNode, TagName: "p", Parent: d.Root}
	d.Root.Children = append(d.Root.Children, second)
	a := d.playing("a", 0)
	b := NewCSSAnimation(d.Timeline(), testEffect{end: 10}, second, 0, "b")
	b.Animation.Play()
	d.Root = nil
	d.frame(2)
	d.frame(4)
	wantCurrentTime(t, &a.Animation, 2)
	wantCurrentTime(t, &b.Animation, 2)
}

// A finished animation stops being serviced and is serviced again once it is
// replayed (Animation::Update returning false erases it from
// AnimationTimeline::animations_needing_update_, animation.cc:3228-3287,
// animation_timeline.cc:141-144).
func TestFinishedAnimationIsServicedAgainAfterPlay(t *testing.T) {
	d := newModelDocument()
	a := &d.playing("a", 0).Animation
	d.frame(0)
	d.frame(20)
	wantPlayState(t, a, AnimationPlayStateFinished)
	d.frame(21)

	a.Play()
	finished := a.Finished()
	d.frame(22)
	d.frame(40)
	wantPlayState(t, a, AnimationPlayStateFinished)
	if finished.GetState() != AnimationPromiseResolved {
		t.Errorf("finished state = %v after the replay ran out, want resolved", finished.GetState())
	}
}
