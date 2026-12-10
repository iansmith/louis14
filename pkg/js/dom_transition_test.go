package js

import (
	"math"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/layout"
)

// LOU-1080: CSS transitions are CSSTransition objects on the document
// timeline, started by style resolution when a transitioned property's
// computed value changes (CSSAnimations::CalculateTransitionUpdate →
// MaybeApplyPendingUpdate, core/animation/css/css_animations.cc:2954-3064,
// :2454-2497 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and they dispatch
// transition events as their effect changes phase
// (CSSAnimations::TransitionEventDelegate::OnEventCondition, :3594-3672).
// Expected values follow https://drafts.csswg.org/css-transitions-2/.

const transitionTestCSS = `<style>
#t { color: rgb(0, 0, 0); transition: color 1s linear; }
#t.on { color: rgb(200, 0, 0); }
#p::before { content: ""; display: block; width: 100px; height: 10px;
  transform: scaleX(0); transition: transform 100s linear; }
#p.on::before { transform: scaleX(1); }
@keyframes pulse { to { opacity: 0.5; } }
#forever { animation: pulse 1s infinite; }
</style>`

// runLayoutScript runs script against body (after transitionTestCSS) the way
// the render pipelines do: a layout pass at clock 0, the script with a layout
// updater, then a final layout pass, whose engine it returns with the
// document. root is the root element's attributes. The script reports through
// document.body attributes.
func runLayoutScript(t *testing.T, root, body, script string) (*html.Document, *layout.LayoutEngine) {
	t.Helper()
	doc := parseHTML(t, `<html`+root+`>`+transitionTestCSS+`<body>`+body+`</body></html>`)
	layoutPass := func() *layout.LayoutEngine {
		e := layout.NewLayoutEngine(800, 600)
		e.Layout(doc)
		return e
	}
	first := layoutPass()
	eng := New()
	eng.SetLayoutSnapshot(first.ComputedStyles(), first.NodeBoxes())
	eng.SetLayoutUpdater(func() map[*html.Node]*layout.Box { return layoutPass().NodeBoxes() })
	doc.Scripts = append(doc.Scripts, script)
	if err := eng.Execute(doc); err != nil {
		t.Fatal(err)
	}
	return doc, layoutPass()
}

// A style change of a transitioned property starts a CSSTransition: play-
// pending, on the element, with the transition's timing and a backwards fill
// (CSSTransitionData::ConvertToTiming, css_transition_data.cc:24-30). It
// becomes ready when the frame ends and then follows the frames.
func TestStyleChangeStartsCSSTransition(t *testing.T) {
	doc, final := runLayoutScript(t, ``, `<div id="t">x</div>`, `
		var t = document.getElementById("t");
		if (t.getAnimations().length !== 0) throw new Error("a transition before the style change");
		t.className = "on";
		var anims = t.getAnimations();
		if (anims.length !== 1) throw new Error("getAnimations().length = " + anims.length);
		var tr = anims[0];
		if (tr.transitionProperty !== "color") throw new Error("transitionProperty = " + tr.transitionProperty);
		if (document.getAnimations()[0] !== tr) throw new Error("document.getAnimations() does not list the transition");
		if (!tr.pending) throw new Error("a new transition is not pending");
		if (tr.effect.target !== t) throw new Error("effect.target is not the element");
		var timing = tr.effect.getTiming();
		if (timing.duration !== 1000) throw new Error("duration = " + timing.duration);
		if (timing.fill !== "backwards") throw new Error("fill = " + timing.fill);
		tr.ready.then(function () {
			document.body.setAttribute("data-start", String(tr.startTime));
			requestAnimationFrame(function () {});
			requestAnimationFrame(function () {});
			requestAnimationFrame(function () {});
			document.body.setAttribute("data-time", String(tr.currentTime));
		});
	`)
	if got := bodyAttr(t, doc, "data-start"); got != "0" {
		t.Errorf("startTime once ready = %q, want 0", got)
	}
	if got := bodyAttrMs(t, doc, "data-time"); math.Abs(got-frameMs(3)) > 1e-6 {
		t.Errorf("currentTime after three frames = %v, want %v", got, frameMs(3))
	}
	// rgb(0,0,0) -> rgb(200,0,0), linear, three frames (50ms) into 1s.
	target := getElementById(doc.Root, "t")
	if got, _ := final.ComputedStyles()[target].Get("color"); got != "rgb(10, 0, 0)" {
		t.Errorf("color three frames in = %q, want rgb(10, 0, 0)", got)
	}
}

// A transition script seeks to just before its end finishes in a later frame
// with no script running: frames keep coming while the root has the
// reftest-wait class. transitionend then fires at the element, with the
// property name and the elapsed time in seconds, and the finished transition
// no longer affects style.
func TestTransitionEndFiresWhenTransitionFinishesNaturally(t *testing.T) {
	doc, final := runLayoutScript(t, ` class="reftest-wait"`, `<div id="t">x</div>`, `
		var t = document.getElementById("t");
		t.addEventListener("transitionend", function (e) {
			document.body.setAttribute("data-end", e.type + " " + e.propertyName + " " + e.elapsedTime + " " + e.pseudoElement + " " + (e.target === t) + " " + e.bubbles);
			document.documentElement.classList.remove("reftest-wait");
		});
		t.offsetTop;
		t.className = "on";
		var tr = t.getAnimations()[0];
		tr.ready.then(function () {
			tr.currentTime = tr.effect.getTiming().duration - 1;
		});
	`)
	if got, want := bodyAttr(t, doc, "data-end"), "transitionend color 1  true true"; got != want {
		t.Errorf("transitionend = %q, want %q", got, want)
	}
	target := getElementById(doc.Root, "t")
	if got, _ := final.ComputedStyles()[target].Get("color"); got != "rgb(200, 0, 0)" {
		t.Errorf("color after the transition ended = %q, want rgb(200, 0, 0)", got)
	}
	if got := len(doc.GetAnimations()); got != 0 {
		t.Errorf("document lists %d animations after the transition ended, want 0", got)
	}
}

// transitionrun fires in the first frame of a transition and transitionstart
// when its delay is over, here in the same frame. A second style change that
// reverts the value two frames in cancels the transition (transitioncancel)
// and starts the reverse one from the value the first had reached, shortened
// to the part of the duration the first had covered
// (https://drafts.csswg.org/css-transitions-1/#reversing).
func TestTransitionRunStartAndCancelEvents(t *testing.T) {
	doc, _ := runLayoutScript(t, ``, `<div id="t">x</div>`, `
		var t = document.getElementById("t");
		var log = [];
		["transitionrun", "transitionstart", "transitionend", "transitioncancel"].forEach(function (type) {
			t.addEventListener(type, function (e) { log.push(e.type); });
		});
		t.offsetTop;
		t.className = "on";
		requestAnimationFrame(function () {});
		requestAnimationFrame(function () {});
		var first = t.getAnimations()[0];
		t.className = "";
		requestAnimationFrame(function () {});
		var second = t.getAnimations()[0];
		document.body.setAttribute("data-log", log.join(","));
		document.body.setAttribute("data-replaced", String(first !== second && first.playState === "idle"));
		document.body.setAttribute("data-duration", String(second.effect.getTiming().duration));
	`)
	if got, want := bodyAttr(t, doc, "data-log"), "transitionrun,transitionstart,transitioncancel,transitionrun,transitionstart"; got != want {
		t.Errorf("events = %q, want %q", got, want)
	}
	if got := bodyAttr(t, doc, "data-replaced"); got != "true" {
		t.Errorf("the reversed style change did not replace the transition (data-replaced = %q)", got)
	}
	if got := bodyAttrMs(t, doc, "data-duration"); math.Abs(got-frameMs(2)) > 1e-6 {
		t.Errorf("duration of the reversing transition = %v, want %v", got, frameMs(2))
	}
}

// A pseudo-element's transition is a CSSTransition whose effect targets the
// originating element with pseudoElement "::before"; the element's own
// getAnimations() does not list it. Seeked to its midpoint it samples there.
func TestPseudoElementTransition(t *testing.T) {
	doc, final := runLayoutScript(t, ``, `<div id="p"></div>`, `
		var p = document.getElementById("p");
		p.offsetTop;
		p.className = "on";
		var anims = document.getAnimations();
		if (anims.length !== 1) throw new Error("document.getAnimations().length = " + anims.length);
		var tr = anims[0];
		if (tr.transitionProperty !== "transform") throw new Error("transitionProperty = " + tr.transitionProperty);
		if (tr.effect.target !== p) throw new Error("effect.target is not the originating element");
		if (tr.effect.pseudoElement !== "::before") throw new Error("effect.pseudoElement = " + tr.effect.pseudoElement);
		if (p.getAnimations().length !== 0) throw new Error("the element lists its pseudo-element's transition");
		tr.ready.then(function () {
			tr.currentTime = tr.effect.getTiming().duration / 2;
			document.body.setAttribute("data-seeked", String(tr.currentTime));
		});
	`)
	if got := bodyAttr(t, doc, "data-seeked"); got != "50000" {
		t.Fatalf("currentTime after the seek = %q, want 50000", got)
	}
	// The ::before box is the child of #p's box that has a transform.
	p := getElementById(doc.Root, "p")
	box := final.NodeBoxes()[p]
	if box == nil {
		t.Fatal("#p has no box")
	}
	var transform string
	for _, child := range box.Children {
		if v, ok := child.Style.Get("transform"); ok {
			transform = v
		}
	}
	if transform != "scaleX(0.5)" {
		t.Errorf("::before transform at the midpoint = %q, want scaleX(0.5)", transform)
	}
}

// A pseudo-element's transition events are dispatched at the originating
// element, bubble, and name the pseudo-element
// (CSSAnimations::TransitionEventDelegate::EnqueueEvent,
// css_animations.cc:3674-3688).
func TestPseudoElementTransitionEvent(t *testing.T) {
	doc, _ := runLayoutScript(t, ` class="reftest-wait"`, `<div id="p"></div>`, `
		var p = document.getElementById("p");
		document.addEventListener("transitionend", function (e) {
			document.body.setAttribute("data-end", e.pseudoElement + " " + e.propertyName + " " + (e.target === p));
			document.documentElement.classList.remove("reftest-wait");
		});
		p.offsetTop;
		p.className = "on";
		var tr = document.getAnimations()[0];
		tr.ready.then(function () {
			tr.currentTime = tr.effect.getTiming().duration - 1;
		});
	`)
	if got, want := bodyAttr(t, doc, "data-end"), "::before transform true"; got != want {
		t.Errorf("transitionend = %q, want %q", got, want)
	}
}

// After the last task, animation frames keep coming only while the root
// element has the reftest-wait class and a frame can still change something:
// an animation is playing. The wait is bounded.
func TestAnimationFramesWhileWaiting(t *testing.T) {
	startTransition := `
		var t = document.getElementById("t");
		t.offsetTop;
		t.className = "on";`
	for _, tc := range []struct {
		name, root, body, script string
		minFrames, maxFrames     int
	}{
		{"not waiting", ``, `<div id="t">x</div>`, startTransition, 0, 0},
		{"waiting with nothing animating", ` class="reftest-wait"`, `<div id="t">x</div>`, `document.body.offsetTop;`, 0, 0},
		// A 1s transition: the frames until it ends.
		{"waiting for a transition", ` class="reftest-wait"`, `<div id="t">x</div>`, startTransition, 60, 61},
		// A paused transition moves no further once its pause is committed.
		{"waiting with a paused transition", ` class="reftest-wait"`, `<div id="t">x</div>`,
			startTransition + ` t.getAnimations()[0].pause();`, 0, 1},
		{"waiting on an animation that never ends", ` class="reftest-wait"`, `<div id="forever">x</div>`,
			`document.body.offsetTop;`, maxFramesWhileWaiting, maxFramesWhileWaiting},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, _ := runLayoutScript(t, tc.root, tc.body, tc.script)
			frames := int(doc.AnimationClock.CurrentTime() / html.ApproximateFrameTime)
			if frames < tc.minFrames || frames > tc.maxFrames {
				t.Errorf("%d frames ran after the script, want %d to %d", frames, tc.minFrames, tc.maxFrames)
			}
		})
	}
}
