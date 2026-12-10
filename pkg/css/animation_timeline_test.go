package css

import (
	"math"
	"strconv"
	"testing"
	"time"

	"louis14/pkg/html"
)

// LOU-432: CSS animations against the document timeline.
//
// Each test runs the style passes the render pipelines run around script
// execution: a first ApplyStylesToDocument with the AnimationClock at 0, a
// DOM change, the animation frames after it (runAnimationFrames), then a
// final pass. The expected values follow Blink's timing: an animation style
// resolution starts is play-pending at local time 0 until its frame's
// PendingAnimations::Update gives it start time = the timeline's current time
// (core/animation/pending_animations.cc:60-81 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), after which its local time
// follows the clock; plus CSS linear timing math.
//
// LOU-1080 changed this contract by review direction (PR #590 round 2, item
// 6): LOU-432 had committed a new animation's pending play with ready time 0
// when the clock read > 0, so its local time was the clock's time at once.

const timelineTestCSS = `<style>
@keyframes display-animation { 0% { display: none; } 100% { display: block; } }
@keyframes fade { from { opacity: 0; } to { opacity: 1; } }
#target { display: none; }
#target.animate { animation: display-animation 1s; display: block; }
@keyframes stay-displayed { from { display: block; } to { display: block; } }
#target.go { animation: fade 1s linear; display: block; }
#target.held { animation: fade 1s linear; animation-play-state: paused; display: block; }
#target.hidden-go { animation: fade 1s linear; }
#target.exit { animation: stay-displayed 1s; }
#target.hidden-animate { animation: display-animation 1s; }
.parent-hidden { display: none; }
#child { animation: fade 1s linear; }
</style>`

// timelineTarget returns the single <div> in doc.
func timelineTarget(t *testing.T, doc *html.Document) *html.Node {
	t.Helper()
	var found *html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.TagName == "div" {
			found = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Root)
	if found == nil {
		t.Fatal("no <div> in document")
	}
	return found
}

// runAnimationFrames runs n animation frames as the script engine does: each
// ends with a style recalc and PendingAnimations::Update, and the clock then
// advances to the next frame.
func runAnimationFrames(doc *html.Document, n int) {
	for range n {
		ApplyStylesToDocument(doc, 800, 600)
		doc.Timeline().GetPendingAnimations().Update()
		doc.AnimationClock.UpdateTime(doc.AnimationClock.CurrentTime() + html.ApproximateFrameTime)
	}
}

// restyleAfterFrames runs pass 1 at clock 0 with the div's class set to
// classAtLoad, advances the clock by framesBefore frames, sets the class to
// classAfter, runs framesAfter animation frames, and returns the div's style
// from a final pass. No PendingAnimations::Update runs before the class
// change, so an animation present at load stays play-pending until the
// frames after it.
func restyleAfterFrames(t *testing.T, classAtLoad, classAfter string, framesBefore, framesAfter int) *Style {
	t.Helper()
	src := timelineTestCSS + `<div id="target"`
	if classAtLoad != "" {
		src += ` class="` + classAtLoad + `"`
	}
	src += `></div>`
	doc, err := html.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	target := timelineTarget(t, doc)
	ApplyStylesToDocument(doc, 800, 600)
	doc.AnimationClock.UpdateTime(time.Duration(framesBefore) * html.ApproximateFrameTime)
	target.Attributes["class"] = classAfter
	runAnimationFrames(doc, framesAfter)
	styles := ApplyStylesToDocument(doc, 800, 600)
	style := styles[target]
	if style == nil {
		t.Fatal("no style for target after pass 2")
	}
	return style
}

func opacityOf(t *testing.T, s *Style) float64 {
	t.Helper()
	v, ok := s.Get("opacity")
	if !ok {
		return 1
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		t.Fatalf("opacity %q: %v", v, err)
	}
	return f
}

func TestCSSAnimationStartedAfterFramesStartsAtItsFrame(t *testing.T) {
	// (a) display-none-to-display-block.html's CSS, with the class set once
	// the clock has run three frames. In the frame of the class change the
	// animation's local time is 0, so none->block gives none; one frame
	// later it is > 0, which gives block
	// (css_display_interpolation_type.cc:29-40 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520).
	s := restyleAfterFrames(t, "", "animate", 3, 0)
	if got, _ := s.Get("display"); got != "none" {
		t.Errorf("(a) display in the frame of the change = %q, want \"none\"", got)
	}
	s = restyleAfterFrames(t, "", "animate", 3, 1)
	if got, _ := s.Get("display"); got != "block" {
		t.Errorf("(a) display one frame later = %q, want \"block\"", got)
	}
	// (b) a linear 1s opacity animation: local time 0 in the frame of the
	// change, whatever the clock reads, and two frames' worth two frames
	// later.
	s = restyleAfterFrames(t, "", "go", 3, 0)
	if got := opacityOf(t, s); got != 0 {
		t.Errorf("(b) opacity in the frame of the change = %v, want 0", got)
	}
	s = restyleAfterFrames(t, "", "go", 3, 2)
	want := (2 * html.ApproximateFrameTime).Seconds()
	if got := opacityOf(t, s); math.Abs(got-want) > 1e-9 {
		t.Errorf("(b) opacity two frames later = %v, want %v", got, want)
	}
}

func TestCSSAnimationPresentAtLoadHeldAtZero(t *testing.T) {
	// An animation the clock-0 style pass starts is play-pending, held at
	// 0, until a frame makes it ready (PendingAnimations::Update); no frame
	// boundary runs here, so it stays at local time 0 however far the clock
	// moves. The script engine runs the frame boundaries
	// (TestCSSAnimationPendingAtLoadAdvancesOnceReady has one).
	s := restyleAfterFrames(t, "go", "go", 3, 0)
	if got := opacityOf(t, s); got != 0 {
		t.Errorf("opacity = %v, want 0", got)
	}
}

func TestCSSAnimationNewPausedHeldAtZero(t *testing.T) {
	// A new animation with animation-play-state: paused is held at time 0
	// (Blink is_paused css_animations.cc:1885, pause() :2404, new animation
	// at inherited time 0 :325-327 @ d4ecdfed88f962439247c2ad36b8fe47805b1520).
	s := restyleAfterFrames(t, "", "held", 3, 2)
	if got := opacityOf(t, s); got != 0 {
		t.Errorf("opacity = %v, want 0", got)
	}
}

func TestCSSAnimationStartedWithoutFramesSamplesZero(t *testing.T) {
	// A class change with no frame after it samples at time 0, like Blink's
	// first frame after the style change (CSSAnimationProxy::
	// CalculateInheritedTime returns 0, css_animations.cc:325-327; Display(0)
	// gives none, css_display_interpolation_type.cc:34 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520).
	s := restyleAfterFrames(t, "", "animate", 0, 0)
	if got, _ := s.Get("display"); got != "none" {
		t.Errorf("display = %q, want \"none\"", got)
	}
	s = restyleAfterFrames(t, "", "go", 0, 0)
	if got := opacityOf(t, s); got != 0 {
		t.Errorf("opacity = %v, want 0", got)
	}
}

func TestCSSAnimationRemovedThenReaddedRestarts(t *testing.T) {
	// An animation-name dropped from the style cancels the running animation
	// (Blink CalculateAnimationUpdate cancels every running animation left
	// unmatched, update.CancelAnimation at css_animations.cc:2050-2053 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520); naming it again later
	// starts a new one. Here the
	// load-time animation is held at 0, removed once the clock has advanced,
	// then re-added: the new animation starts in the frame it is re-added
	// in, and is two frames in two frames later.
	doc, err := html.Parse(timelineTestCSS + `<div id="target" class="go"></div>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	target := timelineTarget(t, doc)
	ApplyStylesToDocument(doc, 800, 600)
	doc.AnimationClock.UpdateTime(3 * html.ApproximateFrameTime)
	target.Attributes["class"] = ""
	ApplyStylesToDocument(doc, 800, 600)
	target.Attributes["class"] = "go"
	runAnimationFrames(doc, 2)
	s := ApplyStylesToDocument(doc, 800, 600)[target]
	want := (2 * html.ApproximateFrameTime).Seconds()
	if got := opacityOf(t, s); math.Abs(got-want) > 1e-9 {
		t.Errorf("opacity = %v, want %v", got, want)
	}
}

// The display:none tests below follow CSS Animations 1 §2: setting display to
// none terminates the running animations of the element and its descendants,
// and making it displayed again starts the ones its style names. In Blink,
// CalculateAnimationUpdate walks the animation-name list only when the new
// base display or the previous computed style's display is not none
// (css_animations.cc:1864-1866), and Element::RecalcOwnStyle cancels the
// element's CSS animations when its base display is none and no style is
// stored (element.cc:5572-5583), all @ d4ecdfed88f962439247c2ad36b8fe47805b1520.

func TestCSSAnimationDisplayNoneAtLoadStartsWhenShown(t *testing.T) {
	// The clock-0 pass names the animation while the element is display:none
	// and has no previous style, so the animation does not start then. It
	// starts in the frame that displays the element, after 3 frames, and is
	// two frames in two frames later.
	s := restyleAfterFrames(t, "hidden-go", "go", 3, 2)
	want := (2 * html.ApproximateFrameTime).Seconds()
	if got := opacityOf(t, s); math.Abs(got-want) > 1e-9 {
		t.Errorf("opacity = %v, want %v", got, want)
	}
}

func TestCSSAnimationInDisplayNoneSubtreeStartsWhenShown(t *testing.T) {
	// A displayed grandchild of a display:none element is in a display:none
	// subtree: its animation starts only when the ancestor is displayed.
	doc, err := html.Parse(timelineTestCSS + `<section id="parent" class="parent-hidden"><div><p id="child">x</p></div></section>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var parent, child *html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		switch n.Attributes["id"] {
		case "parent":
			parent = n
		case "child":
			child = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Root)
	if parent == nil || child == nil {
		t.Fatal("parent or child missing")
	}
	ApplyStylesToDocument(doc, 800, 600)
	doc.AnimationClock.UpdateTime(3 * html.ApproximateFrameTime)
	parent.Attributes["class"] = ""
	runAnimationFrames(doc, 2)
	s := ApplyStylesToDocument(doc, 800, 600)[child]
	want := (2 * html.ApproximateFrameTime).Seconds()
	if got := opacityOf(t, s); math.Abs(got-want) > 1e-9 {
		t.Errorf("grandchild opacity = %v, want %v", got, want)
	}
}

func TestCSSAnimationCancelledByDisplayNoneRestarts(t *testing.T) {
	// The load-time animation is held at 0. Hiding the element cancels it
	// (element.cc:5572-5583); showing it again starts a new animation, which
	// is two frames in two frames later.
	doc, err := html.Parse(timelineTestCSS + `<div id="target" class="go"></div>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	target := timelineTarget(t, doc)
	ApplyStylesToDocument(doc, 800, 600)
	doc.AnimationClock.UpdateTime(3 * html.ApproximateFrameTime)
	target.Attributes["class"] = "hidden-go"
	ApplyStylesToDocument(doc, 800, 600)
	target.Attributes["class"] = "go"
	runAnimationFrames(doc, 2)
	s := ApplyStylesToDocument(doc, 800, 600)[target]
	want := (2 * html.ApproximateFrameTime).Seconds()
	if got := opacityOf(t, s); math.Abs(got-want) > 1e-9 {
		t.Errorf("opacity = %v, want %v", got, want)
	}
}

func TestCSSAnimationStartedAsElementIsHiddenKeepsItDisplayed(t *testing.T) {
	// The element was displayed in the previous pass, so the pass that sets
	// its base display to none still starts the animations it names
	// (css_animations.cc:1864-1866 checks the old style's display). An
	// animation that interpolates display to block keeps it displayed and
	// running, so it is not cancelled and holds display: block in a later
	// pass too.
	doc, err := html.Parse(timelineTestCSS + `<div id="target" class="go"></div>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	target := timelineTarget(t, doc)
	ApplyStylesToDocument(doc, 800, 600)
	doc.AnimationClock.UpdateTime(3 * html.ApproximateFrameTime)
	target.Attributes["class"] = "exit"
	for pass := 1; pass <= 2; pass++ {
		s := ApplyStylesToDocument(doc, 800, 600)[target]
		if got, _ := s.Get("display"); got != "block" {
			t.Errorf("pass %d: display = %q, want \"block\"", pass, got)
		}
	}
}

func TestCSSAnimationNamedWhileStayingHiddenDoesNotStart(t *testing.T) {
	// The element was display:none in the previous pass and its base display
	// stays none, so the newly named none->block animation does not start
	// (css_animations.cc:1864-1866) and the element stays display:none.
	s := restyleAfterFrames(t, "", "hidden-animate", 3, 2)
	if got, _ := s.Get("display"); got != "none" {
		t.Errorf("display = %q, want \"none\"", got)
	}
}

// LOU-1079: style resolution's CSS animations are CSSAnimation objects on the
// document timeline (CSSAnimations::MaybeApplyPendingUpdate,
// css_animations.cc:2382-2420 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

// soleAnimation returns the document's one animation.
func soleAnimation(t *testing.T, doc *html.Document) *html.Animation {
	t.Helper()
	animations := doc.GetAnimations()
	if len(animations) != 1 {
		t.Fatalf("document has %d animations, want 1", len(animations))
	}
	return animations[0]
}

func TestCSSAnimationPendingAtLoadAdvancesOnceReady(t *testing.T) {
	doc, err := html.Parse(timelineTestCSS + `<div id="target" class="go"></div>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	target := timelineTarget(t, doc)
	ApplyStylesToDocument(doc, 800, 600)

	animation := soleAnimation(t, doc)
	cssAnimation := animation.AsCSSAnimation()
	if cssAnimation == nil || cssAnimation.AnimationName() != "fade" {
		t.Fatalf("the animation is not the CSSAnimation \"fade\"")
	}
	if animation.OwningElement() != target {
		t.Error("owning element is not the target")
	}
	if !animation.PendingInternal() {
		t.Error("a new animation is not play-pending")
	}

	// Frame 0 makes it ready at timeline time 0; three frames later its
	// current time is the clock's.
	doc.Timeline().GetPendingAnimations().Update()
	if start, ok := animation.StartTimeInternal(); !ok || start != 0 {
		t.Errorf("start time = %v (resolved %v), want 0", start, ok)
	}
	doc.AnimationClock.UpdateTime(3 * html.ApproximateFrameTime)
	s := ApplyStylesToDocument(doc, 800, 600)[target]
	want := (3 * html.ApproximateFrameTime).Seconds()
	if got := opacityOf(t, s); math.Abs(got-want) > 1e-9 {
		t.Errorf("opacity = %v, want %v", got, want)
	}
	if soleAnimation(t, doc) != animation {
		t.Error("a later style pass replaced the running animation")
	}
}

func TestCSSAnimationCancelledWhenNameIsDropped(t *testing.T) {
	doc, err := html.Parse(timelineTestCSS + `<div id="target" class="go"></div>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	target := timelineTarget(t, doc)
	ApplyStylesToDocument(doc, 800, 600)
	animation := soleAnimation(t, doc)

	target.Attributes["class"] = ""
	ApplyStylesToDocument(doc, 800, 600)
	if got := animation.CalculateAnimationPlayState(); got != html.AnimationPlayStateIdle {
		t.Errorf("play state = %v after the name is dropped, want idle", got)
	}
	if animation.OwningElement() != nil {
		t.Error("a cancelled CSS animation keeps its owning element")
	}
	if n := len(doc.GetAnimations()); n != 0 {
		t.Errorf("document has %d animations after the cancel, want 0", n)
	}
}

// animation-play-state pauses and resumes the running animation
// (css_animations.cc:1921-1953, :2322-2337), until script takes over the
// play state (CSSAnimation::pause, css/css_animation.cc).
func TestCSSAnimationPlayStateTogglesAnimation(t *testing.T) {
	doc, err := html.Parse(timelineTestCSS + `<div id="target" class="go"></div>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	target := timelineTarget(t, doc)
	ApplyStylesToDocument(doc, 800, 600)
	animation := soleAnimation(t, doc)
	frame := func() {
		doc.Timeline().GetPendingAnimations().Update()
		doc.AnimationClock.UpdateTime(doc.AnimationClock.CurrentTime() + html.ApproximateFrameTime)
	}
	frame()

	target.Attributes["class"] = "held"
	ApplyStylesToDocument(doc, 800, 600)
	if got := animation.CalculateAnimationPlayState(); got != html.AnimationPlayStatePaused {
		t.Fatalf("play state = %v with animation-play-state: paused, want paused", got)
	}
	frame()
	frame()
	s := ApplyStylesToDocument(doc, 800, 600)[target]
	held := html.ApproximateFrameTime.Seconds()
	if got := opacityOf(t, s); math.Abs(got-held) > 1e-9 {
		t.Errorf("opacity while paused = %v, want %v", got, held)
	}

	target.Attributes["class"] = "go"
	ApplyStylesToDocument(doc, 800, 600)
	if got := animation.CalculateAnimationPlayState(); got != html.AnimationPlayStateRunning {
		t.Errorf("play state = %v with animation-play-state: running, want running", got)
	}

	// Script pauses: the style's `running` no longer resumes it.
	animation.AsCSSAnimation().Pause()
	target.Attributes["class"] = "held"
	ApplyStylesToDocument(doc, 800, 600)
	target.Attributes["class"] = "go"
	ApplyStylesToDocument(doc, 800, 600)
	if got := animation.CalculateAnimationPlayState(); got != html.AnimationPlayStatePaused {
		t.Errorf("play state = %v after a script pause, want paused", got)
	}
}

// A CSS animation script cancelled is idle, and a change of
// animation-play-state does not revive it: CalculateAnimationUpdate toggles
// the pause state by the animation's play state — idle: never; paused: only
// to resume; running or finished: only to pause
// (css_animations.cc:1939-1967 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCSSAnimationCancelledByScriptIgnoresPlayState(t *testing.T) {
	doc, err := html.Parse(timelineTestCSS + `<div id="target" class="go"></div>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	target := timelineTarget(t, doc)
	ApplyStylesToDocument(doc, 800, 600)
	animation := soleAnimation(t, doc)
	doc.Timeline().GetPendingAnimations().Update()

	animation.Cancel()
	for _, class := range []string{"held", "go", "held"} {
		target.Attributes["class"] = class
		s := ApplyStylesToDocument(doc, 800, 600)[target]
		if got := animation.CalculateAnimationPlayState(); got != html.AnimationPlayStateIdle {
			t.Fatalf("class %q: play state = %v, want idle", class, got)
		}
		if got := opacityOf(t, s); got != 1 {
			t.Errorf("class %q: opacity = %v, want 1 (a cancelled animation has no effect)", class, got)
		}
	}
	if n := len(doc.GetAnimations()); n != 0 {
		t.Errorf("document has %d animations, want 0", n)
	}
}

// DocumentMayAnimate gates the script engine's per-frame style update: true
// for a document whose style can start an animation or a transition.
func TestDocumentMayAnimate(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want bool
	}{
		{"no animation or transition", `<style>div { color: red; }</style><div></div>`, false},
		{"animation shorthand in a rule", `<style>.go { animation: fade 1s; }</style><div></div>`, true},
		{"animation longhand in a rule", `<style>.go { animation-name: fade; }</style><div></div>`, true},
		{"@keyframes alone", `<style>@keyframes fade { to { opacity: 0; } }</style><div></div>`, true},
		{"transition shorthand in a rule", `<style>div { transition: color 1s; }</style><div></div>`, true},
		{"transition longhand in a conditional rule", `<style>@media all { div { transition-duration: 1s; } }</style><div></div>`, true},
		{"transition in a style attribute", `<div style="transition: color 1s"></div>`, true},
		{"animation in a style attribute", `<div><p style="ANIMATION: fade 1s"></p></div>`, true},
	}
	for _, c := range cases {
		doc, err := html.Parse(c.src)
		if err != nil {
			t.Fatalf("%s: parse: %v", c.name, err)
		}
		if got := DocumentMayAnimate(doc); got != c.want {
			t.Errorf("%s: DocumentMayAnimate = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDocumentMayAnimateWithTimelineAnimation(t *testing.T) {
	// An animation on the timeline keeps the document animating after the
	// style that started it is gone.
	doc, err := html.Parse(`<style>@keyframes fade { to { opacity: 0; } } div { animation: fade 1s; }</style><div></div>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ApplyStylesToDocument(doc, 800, 600)
	doc.Stylesheets = nil
	if !DocumentMayAnimate(doc) {
		t.Error("DocumentMayAnimate = false with an animation on the timeline")
	}
}
