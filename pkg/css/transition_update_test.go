package css

import (
	"math"
	"strings"
	"testing"
	"time"

	"louis14/pkg/html"
)

// LOU-1080: the transitions of an element across style recalcs — which start,
// are kept, are cancelled and are finished. Expected values follow
// https://drafts.csswg.org/css-transitions-1/#starting and Blink
// CSSAnimations::CalculateTransitionUpdate /
// CalculateTransitionUpdateForPropertyHandle / MaybeApplyPendingUpdate
// (core/animation/css/css_animations.cc:2954-3064, :2541-2804, :2416-2497 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

const transitionUpdateCSS = `<style>
@keyframes fade { from { opacity: 0.25; } to { opacity: 0.75; } }
#t { color: rgb(0, 0, 0); opacity: 0; transition-property: color;
  transition-duration: 1s; transition-timing-function: linear; }
#t.on { color: rgb(200, 0, 0); }
#t.other { color: rgb(0, 0, 100); }
#t.unlisted { color: rgb(200, 0, 0); transition-property: opacity; }
#t.none { color: rgb(200, 0, 0); transition-property: none; }
#t.zero { color: rgb(200, 0, 0); transition-duration: 0s; }
#t.negative { color: rgb(200, 0, 0); transition-delay: -1s; }
#t.overridden { color: rgb(200, 0, 0); transition-property: color, color; transition-duration: 1s, 0s; }
#t.all { color: rgb(200, 0, 0); opacity: 1; transition-property: all; }
#t.discrete { color: rgb(200, 0, 0); float: left; transition-property: all; }
#t.opaque { opacity: 1; transition-property: opacity; }
#t.animated { opacity: 1; transition-property: opacity; animation: fade 1s linear; }
#t.delayed { color: rgb(200, 0, 0); transition-delay: 1s; }
#parent { background-color: rgb(0, 0, 0); transition: background-color 1s steps(2, start); }
#parent.on { background-color: rgb(0, 200, 0); }
#child { background-color: inherit; }
#stranger { }
#lparent { margin-left: 100px; transition: margin-left 1s steps(2, start); }
#lparent.on { margin-left: 0px; }
#lchild { margin-inline-start: 0px; }
.sized { width: 100px; margin-left: 100px; transition: width 1s steps(2, start), margin-left 1s steps(2, start); }
.sized.on { width: 0px; margin-left: 0px; }
#logical { inline-size: inherit; margin-inline-start: inherit; }
#overridden { width: inherit; inline-size: 0px; margin-left: inherit; margin-inline-start: 0px; }
#upper { width: INHERIT; }
#logical-upper { inline-size: INHERIT; }
#custom { --x: 100px; transition: --x 1s steps(2, start); }
#custom.on { --x: 0px; }
@keyframes vanish { from { display: none; } to { display: none; } }
#t.vanish { animation: vanish 1s; }
</style>`

// transitionFixture is a document whose element #t the tests restyle, with
// the style recalcs and animation frames the script engine runs.
type transitionFixture struct {
	t      *testing.T
	doc    *html.Document
	target *html.Node
	fonts  FontSelector // nil = no fonts
}

// transitionFixtureOf returns the fixture of doc, before its first style recalc.
func transitionFixtureOf(t *testing.T, doc *html.Document, fonts FontSelector) *transitionFixture {
	return &transitionFixture{t: t, doc: doc, target: doc.Root.ElementByID("t"), fonts: fonts}
}

// newTransitionFixture parses transitionUpdateCSS followed by body and runs
// the first style recalc, which stores every element's style.
func newTransitionFixture(t *testing.T, body string) *transitionFixture {
	t.Helper()
	doc, err := html.Parse(transitionUpdateCSS + body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	f := transitionFixtureOf(t, doc, nil)
	f.recalc()
	return f
}

// nodeWithID returns the element under n whose id is id, or nil.
func nodeWithID(n *html.Node, id string) *html.Node {
	if n.Type == html.ElementNode && n.Attributes["id"] == id {
		return n
	}
	for _, c := range n.Children {
		if found := nodeWithID(c, id); found != nil {
			return found
		}
	}
	return nil
}

// recalc runs a document style recalc with its transitions and returns the
// styles.
func (f *transitionFixture) recalc() map[*html.Node]*Style {
	styles := ApplyStylesToDocumentWithFontSelector(f.doc, 800, 600, f.fonts)
	UpdateTransitions(f.doc, styles)
	return styles
}

// recalcBefore runs the style recalc of n's ::before with its transitions, as
// LayoutTreeBuilder.createPseudoElement does, and returns the style. parent is
// n's.
func (f *transitionFixture) recalcBefore(n *html.Node, parent *Style) *Style {
	sheets := ActiveDocumentStylesheets(f.doc, 800, 600)
	style := ComputePseudoElementStyle(n, "before", sheets, 800, 600, parent)
	if content, _ := style.GetContentValues(); len(content) == 0 {
		n.ClearPseudoElement("before")
		return style
	}
	afterChangeStyle := style
	if parentAfterChangeStyle := parent.AfterChangeStyle(); parentAfterChangeStyle != nil {
		afterChangeStyle = ComputePseudoElementStyle(n, "before", sheets, 800, 600, parentAfterChangeStyle)
	}
	UpdatePseudoElementTransitions(f.doc, n, "before", style, afterChangeStyle, parent)
	return style
}

// frames runs n animation frames as the script engine does: the current frame
// ends with a style recalc and PendingAnimations::Update, the clock advances
// and the animations are serviced at the new time.
func (f *transitionFixture) frames(n int) {
	for range n {
		f.recalc()
		f.nextFrame(html.ApproximateFrameTime)
	}
}

// nextFrame ends the current frame and services the animations d later.
func (f *transitionFixture) nextFrame(d time.Duration) {
	f.doc.Timeline().GetPendingAnimations().Update()
	f.doc.AnimationClock.UpdateTime(f.doc.AnimationClock.CurrentTime() + d)
	f.doc.Timeline().ServiceAnimations(html.TimingUpdateForAnimationFrame)
}

// restyle sets #t's class and runs a style recalc, returning #t's new style.
func (f *transitionFixture) restyle(class string) *Style {
	return f.recalcWithClass(class)[f.target]
}

// recalcWithClass is restyle, returning every element's new style.
func (f *transitionFixture) recalcWithClass(class string) map[*html.Node]*Style {
	f.target.Attributes["class"] = class
	return f.recalc()
}

// running returns n's running transition of property, or nil.
func running(n *html.Node, property string) *html.RunningTransition {
	if n.ElementAnimations == nil {
		return nil
	}
	return n.ElementAnimations.Transitions[property]
}

// wantRunning returns #t's running transition of property, failing the test
// when it has none.
func (f *transitionFixture) wantRunning(property string) *html.RunningTransition {
	f.t.Helper()
	transition := running(f.target, property)
	if transition == nil {
		f.t.Fatalf("no running transition of %s", property)
	}
	return transition
}

func wantProperty(t *testing.T, style *Style, property, want string) {
	t.Helper()
	if got := style.Properties[property]; got != want {
		t.Errorf("%s = %q, want %q", property, got, want)
	}
}

// wantOpacity checks style's opacity to the precision of a frame time, which
// is a whole number of nanoseconds.
func wantOpacity(t *testing.T, style *Style, want float64) {
	t.Helper()
	if got := opacityOf(t, style); math.Abs(got-want) > frameTolerance {
		t.Errorf("opacity = %v, want %v", got, want)
	}
}

// effectOf returns transition's effect.
func effectOf(t *testing.T, transition *html.RunningTransition) *TransitionEffect {
	t.Helper()
	effect, ok := transition.Animation.Effect().(*TransitionEffect)
	if !ok {
		t.Fatalf("effect is %T, want *TransitionEffect", transition.Animation.Effect())
	}
	return effect
}

const (
	frameSeconds = 1.0 / 60
	// frameTolerance covers html.ApproximateFrameTime's rounding of 1/60 s
	// to nanoseconds over the frames a test runs.
	frameTolerance = 1e-6
)

// A change of a transitioned property starts one transition between the
// before-change and after-change values, play-pending on the document
// timeline with the element as its owning element; the style shows the value
// at the transition's current time.
func TestStyleChangeStartsTransition(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	if running(f.target, "color") != nil {
		t.Fatal("a transition before any style change")
	}
	style := f.restyle("on")
	transition := f.wantRunning("color")
	if transition.From != "rgb(0, 0, 0)" || transition.To != "rgb(200, 0, 0)" {
		t.Errorf("from %q to %q, want rgb(0, 0, 0) to rgb(200, 0, 0)", transition.From, transition.To)
	}
	animation := transition.Animation
	if animation.TransitionProperty() != "color" {
		t.Errorf("transitionProperty = %q", animation.TransitionProperty())
	}
	if animation.OwningElement() != f.target {
		t.Error("owning element is not the element")
	}
	if !animation.PendingInternal() {
		t.Error("a new transition is not play-pending")
	}
	if animation.TransitionGeneration() != f.doc.TransitionGeneration() || f.doc.TransitionGeneration() == 0 {
		t.Errorf("generation = %d, document's = %d", animation.TransitionGeneration(), f.doc.TransitionGeneration())
	}
	if got := f.doc.GetAnimations(); len(got) != 1 || got[0] != &animation.Animation {
		t.Errorf("document.getAnimations() = %v, want the transition", got)
	}
	effect := effectOf(t, transition)
	if effect.Timing.IterationDuration != 1 || effect.Timing.Fill != FillBackwards {
		t.Errorf("timing = %+v, want 1s with a backwards fill", effect.Timing)
	}
	wantProperty(t, style, "color", "rgb(0, 0, 0)")

	// Six frames: the first makes the transition ready at time 0, so it is
	// 6/60 of 1s along: 200 * 0.1.
	f.frames(6)
	wantProperty(t, f.recalc()[f.target], "color", "rgb(20, 0, 0)")
}

// A recalc whose after-change value is still the running transition's end
// value keeps the transition.
func TestTransitionKeptWhileEndValueStands(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	f.restyle("on")
	before := f.wantRunning("color").Animation
	generation := f.doc.TransitionGeneration()
	f.frames(3)
	f.recalc()
	if after := f.wantRunning("color").Animation; after != before {
		t.Error("the transition was replaced by a recalc that changed nothing")
	}
	if f.doc.TransitionGeneration() != generation {
		t.Error("the transition generation advanced without a new transition")
	}
}

// A recalc that moves the after-change value away from the running
// transition's end value cancels it and starts a new one from the value the
// old one had reached (the before-change style includes running transitions:
// CSSAnimations::CalculateBeforeChangeStyle, css_animations.cc:3066-3170).
func TestTransitionRetargeted(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	f.restyle("on")
	first := f.wantRunning("color").Animation
	f.frames(30) // ready at time 0 in the first, so 30/60 of 1s along
	style := f.restyle("other")
	if first.CalculateAnimationPlayState() != html.AnimationPlayStateIdle {
		t.Errorf("the retargeted transition is %v, want idle", first.CalculateAnimationPlayState())
	}
	if first.OwningElement() != nil {
		t.Error("the cancelled transition kept its owning element")
	}
	second := f.wantRunning("color")
	if second.Animation == first {
		t.Fatal("no new transition")
	}
	if second.From != "rgb(100, 0, 0)" || second.To != "rgb(0, 0, 100)" {
		t.Errorf("from %q to %q, want rgb(100, 0, 0) to rgb(0, 0, 100)", second.From, second.To)
	}
	if second.Animation.TransitionGeneration() <= first.TransitionGeneration() {
		t.Error("the new transition is not of a later generation")
	}
	// Not a reversal: the full duration.
	if got := effectOf(t, second).Timing.IterationDuration; got != 1 {
		t.Errorf("duration = %v, want 1", got)
	}
	wantProperty(t, style, "color", "rgb(100, 0, 0)")
}

// A change back to the value the running transition started from reverses
// it: the new transition's duration is scaled by the reversing shortening
// factor, the progress the interrupted one had made
// (https://drafts.csswg.org/css-transitions-1/#reversing).
func TestTransitionReversed(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	f.restyle("on")
	f.frames(15) // 15/60 = 0.25 of 1s
	f.restyle("")
	reversed := f.wantRunning("color")
	if reversed.From != "rgb(50, 0, 0)" || reversed.To != "rgb(0, 0, 0)" {
		t.Errorf("from %q to %q, want rgb(50, 0, 0) to rgb(0, 0, 0)", reversed.From, reversed.To)
	}
	if reversed.ReversingAdjustedStartValue != "rgb(200, 0, 0)" {
		t.Errorf("reversing-adjusted start value = %q, want rgb(200, 0, 0)", reversed.ReversingAdjustedStartValue)
	}
	if math.Abs(reversed.ReversingShorteningFactor-0.25) > frameTolerance {
		t.Errorf("reversing shortening factor = %v, want 0.25", reversed.ReversingShorteningFactor)
	}
	if got := effectOf(t, reversed).Timing.IterationDuration; math.Abs(got-0.25) > frameTolerance {
		t.Errorf("duration = %v, want 0.25", got)
	}

	// Reversing again, 6 frames into the 15 the way back takes:
	// factor = 6/15 * 0.25 + (1 - 0.25).
	f.frames(6)
	f.restyle("on")
	again := f.wantRunning("color")
	if again.ReversingAdjustedStartValue != "rgb(0, 0, 0)" {
		t.Errorf("second reversal's adjusted start value = %q, want rgb(0, 0, 0)", again.ReversingAdjustedStartValue)
	}
	if want := 0.4*0.25 + 0.75; math.Abs(again.ReversingShorteningFactor-want) > frameTolerance {
		t.Errorf("second reversal's factor = %v, want %v", again.ReversingShorteningFactor, want)
	}
}

// A running transition whose property transition-property no longer lists is
// cancelled, and the after-change value shows.
func TestTransitionCancelledWhenPropertyUnlisted(t *testing.T) {
	for _, class := range []string{"unlisted", "none"} {
		t.Run(class, func(t *testing.T) {
			f := newTransitionFixture(t, `<div id="t"></div>`)
			f.restyle("on")
			animation := f.wantRunning("color").Animation
			f.frames(3)
			style := f.restyle(class)
			if running(f.target, "color") != nil {
				t.Error("the transition still runs")
			}
			if animation.CalculateAnimationPlayState() != html.AnimationPlayStateIdle {
				t.Errorf("the transition is %v, want idle", animation.CalculateAnimationPlayState())
			}
			wantProperty(t, style, "color", "rgb(200, 0, 0)")
		})
	}
}

// A combined duration of zero or less starts no transition, and a later
// entry for the same property overrides an earlier one
// (UnstartTransition, css_animations.cc:2541-2804).
func TestTransitionWithoutDurationDoesNotStart(t *testing.T) {
	for _, class := range []string{"zero", "negative", "overridden"} {
		t.Run(class, func(t *testing.T) {
			f := newTransitionFixture(t, `<div id="t"></div>`)
			style := f.restyle(class)
			if running(f.target, "color") != nil {
				t.Error("a transition started")
			}
			wantProperty(t, style, "color", "rgb(200, 0, 0)")
		})
	}
}

// During a positive delay the backwards fill shows the before-change value.
func TestTransitionDelayShowsBeforeChangeValue(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	f.restyle("delayed")
	f.frames(30)
	wantProperty(t, f.recalc()[f.target], "color", "rgb(0, 0, 0)")
	if got := effectOf(t, f.wantRunning("color")).calculatedPhase; got != PhaseBefore {
		t.Errorf("phase = %v, want PhaseBefore", got)
	}
}

// `all` transitions every property whose value changed and interpolates; the
// transitions one recalc starts share a generation. A pair that does not
// interpolate starts nothing.
func TestTransitionAll(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	f.restyle("all")
	color, opacity := f.wantRunning("color"), f.wantRunning("opacity")
	if color.Animation.TransitionGeneration() != opacity.Animation.TransitionGeneration() {
		t.Error("the two transitions are of different generations")
	}
	// Composite order within a generation is by property name.
	animations := f.doc.GetAnimations()
	if len(animations) != 2 || animations[0] != &color.Animation.Animation || animations[1] != &opacity.Animation.Animation {
		t.Errorf("document.getAnimations() order is not color, opacity")
	}
	if got := f.target.ElementAnimations.TransitionProperties(); strings.Join(got, ",") != "color,opacity" {
		t.Errorf("running transitions = %v, want color and opacity", got)
	}

	f = newTransitionFixture(t, `<div id="t"></div>`)
	style := f.restyle("discrete")
	if running(f.target, "float") != nil {
		t.Error("float, which does not interpolate, transitions")
	}
	wantProperty(t, style, "float", "left")
	f.wantRunning("color")
}

// An element that stops being displayed has its transitions cancelled and
// starts none; nothing transitions when it is displayed again, because it
// had no style to change from.
func TestTransitionCancelledByDisplayNone(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	f.restyle("on")
	animation := f.wantRunning("color").Animation
	f.frames(3)
	f.target.Attributes["style"] = "display: none"
	f.recalc()
	if running(f.target, "color") != nil {
		t.Error("the transition survived display: none")
	}
	if animation.CalculateAnimationPlayState() != html.AnimationPlayStateIdle {
		t.Errorf("the transition is %v, want idle", animation.CalculateAnimationPlayState())
	}
	if f.target.ComputedStyle != nil {
		t.Error("an element that is not displayed kept its computed style")
	}
	delete(f.target.Attributes, "style")
	f.target.Attributes["class"] = ""
	style := f.recalc()[f.target]
	if running(f.target, "color") != nil {
		t.Error("a transition started on an element with no old style")
	}
	wantProperty(t, style, "color", "rgb(0, 0, 0)")
}

// A transition that reached its end is finished: it leaves the element, the
// after-change value shows and the animation is not cancelled.
func TestFinishedTransitionLeavesElement(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	f.restyle("on")
	animation := f.wantRunning("color").Animation
	f.frames(62)
	style := f.recalc()[f.target]
	if running(f.target, "color") != nil {
		t.Error("the finished transition still runs")
	}
	if got := animation.CalculateAnimationPlayState(); got != html.AnimationPlayStateFinished {
		t.Errorf("the transition is %v, want finished", got)
	}
	wantProperty(t, style, "color", "rgb(200, 0, 0)")
	if got := f.doc.GetAnimations(); len(got) != 0 {
		t.Errorf("document.getAnimations() lists %d animations, want 0", len(got))
	}
}

// A property a CSS animation animates does not start a transition
// (CSSAnimations::CanCalculateTransitionUpdateForProperty,
// css_animations.cc:2523-2539), and a running transition gives it no value
// (CalculateTransitionActiveInterpolations, :3436-3473).
func TestTransitionBlockedByAnimation(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	style := f.restyle("animated")
	if running(f.target, "opacity") != nil {
		t.Error("a transition started on a property an animation animates")
	}
	wantProperty(t, style, "opacity", "0.25")

	f = newTransitionFixture(t, `<div id="t"></div>`)
	f.restyle("opaque")
	f.frames(30)
	wantOpacity(t, f.recalc()[f.target], 0.5)
	// The animation takes the property: its value shows, not the
	// transition's.
	wantProperty(t, f.restyle("animated"), "opacity", "0.25")
}

// A transition's value reaches the descendants that inherit the property,
// including by an explicit `inherit` of a property that does not inherit by
// default, and no others.
func TestTransitionValueInheritedByDescendants(t *testing.T) {
	f := newTransitionFixture(t, `<div id="parent"><div id="child"></div><div id="stranger"></div></div>`)
	parent := nodeWithID(f.doc.Root, "parent")
	child, stranger := nodeWithID(f.doc.Root, "child"), nodeWithID(f.doc.Root, "stranger")
	parent.Attributes["class"] = "on"
	styles := f.recalc()
	// steps(2, start): half-way at once.
	wantProperty(t, styles[parent], "background-color", "rgb(0, 100, 0)")
	wantProperty(t, styles[child], "background-color", "rgb(0, 100, 0)")
	if got := styles[stranger].Properties["background-color"]; got == "rgb(0, 100, 0)" {
		t.Errorf("an element that does not inherit background-color has the transition's value")
	}
	if running(child, "background-color") != nil {
		t.Error("the inheriting child runs a transition of its own")
	}
}

// eventLog collects the transition events queued on doc, for a document
// whose every event type has a listener.
func eventLog(doc *html.Document) string {
	var log []string
	for _, event := range doc.TakeAnimationFrameEvents() {
		log = append(log, event.EventType())
	}
	return strings.Join(log, ",")
}

// takeTransitionEvents takes the document's queued animation frame events,
// which the test expects to be transition events.
func takeTransitionEvents(doc *html.Document) []*html.TransitionEvent {
	var events []*html.TransitionEvent
	for _, event := range doc.TakeAnimationFrameEvents() {
		events = append(events, event.(*html.TransitionEvent))
	}
	return events
}

// The transition events of a transition's life, in the frames they belong
// to: transitionrun and transitionstart in the first frame the transition has
// a start time in, transitionend in the frame it reaches its end
// (CSSAnimations::TransitionEventDelegate::OnEventCondition,
// css_animations.cc:3594-3672).
func TestTransitionEventsFollowPhases(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	f.doc.HasListenerType = func(string) bool { return true }
	f.restyle("delayed") // 1s delay, 1s duration
	if got := eventLog(f.doc); got != "" {
		t.Errorf("events at the style change = %q, want none", got)
	}
	f.frames(1)
	if got := eventLog(f.doc); got != "transitionrun" {
		t.Errorf("events in the first frame = %q, want transitionrun", got)
	}
	f.frames(59)
	if got := eventLog(f.doc); got != "" {
		t.Errorf("events during the delay = %q, want none", got)
	}
	// A frame time is 1/60 s rounded down to nanoseconds, so frame 60 is
	// just short of the delay's end and frame 61 is the first past it. The
	// animation's finish has Blink's time tolerance, so frame 120 ends it.
	f.frames(1)
	if got := eventLog(f.doc); got != "transitionstart" {
		t.Errorf("events when the delay ends = %q, want transitionstart", got)
	}
	f.frames(58)
	if got := eventLog(f.doc); got != "" {
		t.Errorf("events while active = %q, want none", got)
	}
	f.frames(1)
	events := takeTransitionEvents(f.doc)
	if len(events) != 1 || events[0].Type != "transitionend" {
		t.Fatalf("events at the end = %v, want one transitionend", events)
	}
	if end := events[0]; end.Target != f.target || end.PropertyName != "color" || end.ElapsedTime.InSecondsF() != 1 || end.PseudoElement != "" {
		t.Errorf("transitionend = %+v", *end)
	}
}

// A cancelled transition queues transitioncancel with the active time it had
// reached; one that already ended does not. Without a listener for a type no
// event of it is queued.
func TestTransitionCancelEvent(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	f.doc.HasListenerType = func(eventType string) bool { return eventType == "transitioncancel" }
	f.restyle("on")
	f.frames(30)
	if got := eventLog(f.doc); got != "" {
		t.Errorf("events with only a transitioncancel listener = %q, want none", got)
	}
	f.restyle("none")
	events := takeTransitionEvents(f.doc)
	if len(events) != 1 || events[0].Type != "transitioncancel" {
		t.Fatalf("events at the cancel = %v, want one transitioncancel", events)
	}
	if got := events[0].ElapsedTime.InSecondsF(); math.Abs(got-30*frameSeconds) > frameTolerance {
		t.Errorf("elapsedTime = %v, want %v", got, 30*frameSeconds)
	}

	f = newTransitionFixture(t, `<div id="t"></div>`)
	f.doc.HasListenerType = func(string) bool { return true }
	f.restyle("on")
	animation := f.wantRunning("color").Animation
	f.frames(62)
	takeTransitionEvents(f.doc)
	animation.Cancel()
	animation.Update(html.TimingUpdateOnDemand)
	if got := eventLog(f.doc); got != "" {
		t.Errorf("events cancelling an ended transition = %q, want none", got)
	}
}

// A transition with a negative delay starts part-way: its transitionrun and
// transitionstart carry the time skipped (StartTimeFromDelay).
func TestTransitionEventElapsedTimeWithNegativeDelay(t *testing.T) {
	doc := html.NewDocument()
	doc.HasListenerType = func(string) bool { return true }
	target := &html.Node{Type: html.ElementNode, TagName: "div"}
	effect := &TransitionEffect{
		Property: "color",
		Timing:   Timing{StartDelay: -0.5, IterationDuration: 2, IterationCount: 1, Fill: FillBackwards},
		eventDelegate: &transitionEventDelegate{
			transitionTarget: target, property: "color", previousPhase: PhaseNone, document: doc,
		},
	}
	effect.UpdateInheritedTime(0, false, html.TimingUpdateForAnimationFrame)
	events := takeTransitionEvents(doc)
	if len(events) != 2 || events[0].Type != "transitionrun" || events[1].Type != "transitionstart" {
		t.Fatalf("events = %v, want transitionrun, transitionstart", events)
	}
	for _, event := range events {
		if event.ElapsedTime.InSecondsF() != 0.5 {
			t.Errorf("%s elapsedTime = %v, want 0.5", event.Type, event.ElapsedTime.InSecondsF())
		}
	}
	// Seeking back before the start: the transition ends at its start.
	effect.Timing.StartDelay = 1
	effect.UpdateInheritedTime(0, false, html.TimingUpdateForAnimationFrame)
	events = takeTransitionEvents(doc)
	if len(events) != 1 || events[0].Type != "transitionend" || events[0].ElapsedTime != 0 {
		t.Errorf("events seeking back into the delay = %v, want transitionend at 0", events)
	}
}

// A pseudo-element's transitions live on its pseudo-element node: started by
// a recalc that changes the pseudo-element's style, cancelled when the
// pseudo-element stops generating a box, and their events target the
// originating element and name the pseudo-element.
func TestPseudoElementTransitions(t *testing.T) {
	doc := html.NewDocument()
	doc.HasListenerType = func(string) bool { return true }
	originating := &html.Node{Type: html.ElementNode, TagName: "div", Parent: doc.Root}
	doc.Root.Children = append(doc.Root.Children, originating)
	pseudoStyle := func(opacity string) *Style {
		s := NewStyle()
		s.Properties["opacity"] = opacity
		s.Properties["transition"] = "opacity 1s linear"
		return s
	}
	parentStyle := NewStyle()

	first := pseudoStyle("0")
	UpdatePseudoElementTransitions(doc, originating, "before", first, first, parentStyle)
	pseudo := originating.GetPseudoElement("before")
	if pseudo == nil {
		t.Fatal("no ::before pseudo-element node")
	}
	if running(pseudo, "opacity") != nil {
		t.Fatal("a transition on the pseudo-element's first style")
	}

	second := pseudoStyle("1")
	UpdatePseudoElementTransitions(doc, originating, "before", second, second, parentStyle)
	transition := running(pseudo, "opacity")
	if transition == nil {
		t.Fatal("no transition on ::before")
	}
	if transition.Animation.OwningElement() != pseudo {
		t.Error("the transition's owning element is not the pseudo-element")
	}
	if running(originating, "opacity") != nil {
		t.Error("the originating element runs the pseudo-element's transition")
	}
	if got := originating.GetAnimations(); len(got) != 0 {
		t.Errorf("the originating element's getAnimations() lists %d, want 0", len(got))
	}

	doc.Timeline().GetPendingAnimations().Update()
	doc.AnimationClock.UpdateTime(30 * html.ApproximateFrameTime)
	doc.Timeline().ServiceAnimations(html.TimingUpdateForAnimationFrame)
	events := takeTransitionEvents(doc)
	if len(events) != 2 || events[0].Type != "transitionrun" {
		t.Fatalf("events = %v, want transitionrun, transitionstart", events)
	}
	if events[0].Target != originating || events[0].PseudoElement != "::before" {
		t.Errorf("event target/pseudoElement = %v / %q, want the originating element / ::before", events[0].Target, events[0].PseudoElement)
	}
	style := pseudoStyle("1")
	UpdatePseudoElementTransitions(doc, originating, "before", style, style, parentStyle)
	wantOpacity(t, style, 0.5)

	originating.ClearPseudoElement("before")
	if originating.GetPseudoElement("before") != nil {
		t.Error("the pseudo-element node survived ClearPseudoElement")
	}
	if got := transition.Animation.CalculateAnimationPlayState(); got != html.AnimationPlayStateIdle {
		t.Errorf("the pseudo-element's transition is %v, want idle", got)
	}
	if got := eventLog(doc); got != "transitioncancel" {
		t.Errorf("events = %q, want transitioncancel", got)
	}
}

// resolveTransitions keeps every entry of transition-property, repeating the
// other lists to its length (CSSTimingData::GetRepeated), and resolves a
// property alias to its target.
func TestResolveTransitions(t *testing.T) {
	style := NewStyle()
	style.Properties["transition-property"] = "color, none, opacity"
	style.Properties["transition-duration"] = "1s, 2s"
	style.Properties["transition-delay"] = "3s"
	got := resolveTransitions(style)
	if len(got) != 3 {
		t.Fatalf("%d entries, want 3", len(got))
	}
	want := []struct {
		property        string
		duration, delay float64
	}{{"color", 1, 3}, {"none", 2, 3}, {"opacity", 1, 3}}
	for i, w := range want {
		if got[i].property != w.property || got[i].timing.IterationDuration != w.duration || got[i].timing.StartDelay != w.delay {
			t.Errorf("entry %d = %s %vs %vs, want %s %vs %vs", i, got[i].property,
				got[i].timing.IterationDuration, got[i].timing.StartDelay, w.property, w.duration, w.delay)
		}
		if got[i].timing.Fill != FillBackwards {
			t.Errorf("entry %d fill = %v, want backwards", i, got[i].timing.Fill)
		}
	}
	if resolveTransitions(NewStyle()) != nil {
		t.Error("a style with no transition has a transition list")
	}
}

// PR #596 review, finding 5: a transition's value reaches a descendant only
// through inheritance. A property that does not inherit by default is not
// carried to a child whose own declaration happens to compute to the
// parent's after-change value, here a logical margin-inline-start that
// resolves to the same margin-left.
func TestTransitionValueNotCarriedToDeclaringChild(t *testing.T) {
	f := newTransitionFixture(t, `<div id="lparent"><div id="lchild"></div></div>`)
	parent, child := nodeWithID(f.doc.Root, "lparent"), nodeWithID(f.doc.Root, "lchild")
	parent.Attributes["class"] = "on"
	styles := f.recalc()
	// steps(2, start): half-way at once.
	wantProperty(t, styles[parent], "margin-left", "50px")
	wantProperty(t, styles[child], "margin-left", "0px")
}

// PR #596 review, finding 7: an animation that sets display: none on an
// element whose base display is not none does not cancel itself, nor the
// element's transitions; only a base display of none cancels them
// (Element::RecalcOwnStyle, core/dom/element.cc:5614-5626 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b: "an animation shouldn't cancel
// itself in this case"). The element is displayed again when the animation
// ends.
//
// The finding's own scenario, an element whose base display is none, is
// cancelled by the animation update before the transitions are looked at
// (recordDisplayedStyle), as Blink cancels it; TestTransitionCancelledByDisplayNone
// pins that.
func TestDisplayNoneAnimationDoesNotCancelItself(t *testing.T) {
	f := newTransitionFixture(t, `<div id="t"></div>`)
	f.restyle("opaque")
	f.frames(3)
	transition := f.wantRunning("opacity").Animation
	f.restyle("opaque vanish")
	if f.target.ElementAnimations == nil || len(f.target.ElementAnimations.CSSAnimations) != 1 {
		t.Fatal("the recalc that started the display animation did not leave it on the element")
	}
	animation := f.target.ElementAnimations.CSSAnimations[0].Animation
	if got := transition.CalculateAnimationPlayState(); got != html.AnimationPlayStateRunning {
		t.Errorf("the opacity transition is %v, want running", got)
	}
	f.frames(3)
	style := f.recalc()[f.target]
	if len(f.target.ElementAnimations.CSSAnimations) != 1 || f.target.ElementAnimations.CSSAnimations[0].Animation != animation {
		t.Error("the display animation was replaced")
	}
	if got := animation.CalculateAnimationPlayState(); got != html.AnimationPlayStateRunning {
		t.Errorf("the display animation is %v, want running", got)
	}
	if got := style.GetDisplay(); got != DisplayNone {
		t.Errorf("display while the animation runs = %q, want none", got)
	}
	f.frames(60)
	if got := f.recalc()[f.target].GetDisplay(); got != DisplayBlock {
		t.Errorf("display after the animation ended = %q, want block", got)
	}
}

// LOU-1081 (a): a child that inherits a property through a logical longhand
// (`inline-size: inherit`) inherits its physical longhand explicitly, and
// follows the parent's transition of it. A logical declaration that wins over
// an earlier `inherit` of the physical longhand ends the inheritance.
// (ComputedStyle::HasExplicitInheritance, read by
// CSSAnimations::EnsureAfterChangeStyleIfNecessary,
// core/animation/css/css_animations.cc:3240-3245 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.)
func TestTransitionValueInheritedThroughLogicalProperty(t *testing.T) {
	f := newTransitionFixture(t, `<div id="sized" class="sized"><div id="logical"></div><div id="overridden"></div></div>`)
	parent := nodeWithID(f.doc.Root, "sized")
	logical, overridden := nodeWithID(f.doc.Root, "logical"), nodeWithID(f.doc.Root, "overridden")
	parent.Attributes["class"] = "sized on"
	styles := f.recalc()
	for _, property := range []string{"width", "margin-left"} {
		// steps(2, start): half-way at once.
		wantProperty(t, styles[parent], property, "50px")
		wantProperty(t, styles[logical], property, "50px")
		wantProperty(t, styles[overridden], property, "0px")
	}
}

// LOU-1081 (b): a custom property inherits by default, so a descendant that
// does not declare it follows an ancestor's transition of it. (That --x
// transitions at all, unregistered, is louis14's: see the differences from
// Blink in transition.go. The test pins the inheritance.)
func TestCustomPropertyTransitionValueInherited(t *testing.T) {
	f := newTransitionFixture(t, `<div id="custom"><div id="inner"></div></div>`)
	parent, child := nodeWithID(f.doc.Root, "custom"), nodeWithID(f.doc.Root, "inner")
	parent.Attributes["class"] = "on"
	styles := f.recalc()
	wantProperty(t, styles[parent], "--x", "50px")
	wantProperty(t, styles[child], "--x", "50px")
}

// PR #600 review 4: a CSS-wide keyword is ASCII case-insensitive, so
// `width: INHERIT` is recorded as an explicit inheritance like
// `inline-size: INHERIT`, whose mapping onto width already compares that way.
// The cascade resolves it the same way (resolveInheritKeywords), so each
// child's width is the parent's.
func TestExplicitInheritanceIsCaseInsensitive(t *testing.T) {
	f := newTransitionFixture(t, `<div class="sized"><div id="upper"></div><div id="logical-upper"></div></div>`)
	styles := f.recalc()
	for _, id := range []string{"upper", "logical-upper"} {
		style := styles[nodeWithID(f.doc.Root, id)]
		if !style.explicitInheritance["width"] {
			t.Errorf("#%s: width is not recorded as explicitly inherited", id)
		}
		if style.CascadedProps["width"] {
			t.Errorf("#%s: width is recorded as a declared value", id)
		}
		wantProperty(t, style, "width", "100px")
	}
}

// LOU-1082: a CSS animation's events, in the frames they belong to:
// animationstart in the first frame the animation is active in,
// animationiteration in the first frame of each later iteration and
// animationend in the frame it reaches its end; animationcancel when style
// removes it before that (CSSAnimations::AnimationEventDelegate::
// OnEventCondition, core/animation/css/css_animations.cc:3510-3583 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAnimationEventsFollowPhases(t *testing.T) {
	const animationCSS = `<style>
		@keyframes move { from { margin-left: 0px; } to { margin-left: 100px; } }
		#a { animation: move 1s linear 2; }
		#a.off { animation: none; }
	</style>`
	f := newTransitionFixture(t, animationCSS+`<div id="a"></div>`)
	f.doc.HasListenerType = func(string) bool { return true }
	steps := []struct {
		frames int
		want   string
	}{
		{1, "animationstart"},
		{58, ""},
		// Frame 60 is the first of the second iteration.
		{2, "animationiteration"},
		{58, ""},
		{2, "animationend"},
		{10, ""},
	}
	for _, step := range steps {
		f.frames(step.frames)
		if got := eventLog(f.doc); got != step.want {
			t.Errorf("after %d more frames: events %q, want %q", step.frames, got, step.want)
		}
	}

	f = newTransitionFixture(t, animationCSS+`<div id="a"></div>`)
	f.doc.HasListenerType = func(string) bool { return true }
	f.frames(10)
	if got := eventLog(f.doc); got != "animationstart" {
		t.Fatalf("events %q, want animationstart", got)
	}
	nodeWithID(f.doc.Root, "a").Attributes["class"] = "off"
	f.frames(1)
	if got := eventLog(f.doc); got != "animationcancel" {
		t.Errorf("after style removed the animation: events %q, want animationcancel", got)
	}
}
