package js

import (
	"math"
	"testing"

	"github.com/dop251/goja"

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
	return runLayoutScripts(t, transitionTestCSS, root, body, script)
}

// runLayoutScripts is runLayoutScript for a document with its own style
// sheet, css, and any number of scripts, each a task of its own.
func runLayoutScripts(t *testing.T, css, root, body string, scripts ...string) (*html.Document, *layout.LayoutEngine) {
	t.Helper()
	doc := parseHTML(t, `<html`+root+`>`+css+`<body>`+body+`</body></html>`)
	eng := New()
	layoutPass := setTestLayout(eng, doc)
	doc.Scripts = append(doc.Scripts, scripts...)
	if err := eng.Execute(doc); err != nil {
		t.Fatal(err)
	}
	failOnStepsError(t, doc)
	return doc, layoutPass()
}

// A style change of a transitioned property starts a CSSTransition: play-
// pending, on the element, with the transition's timing and a backwards fill
// (CSSTransitionData::ConvertToTiming, css_transition_data.cc:24-30). It
// becomes ready when the frame ends and then follows the frames.
func TestStyleChangeStartsCSSTransition(t *testing.T) {
	doc, final := runLayoutScript(t, ``, `<div id="t">x</div>`, frameSteps+`
		steps(async function () {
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
			await tr.ready;
			document.body.setAttribute("data-start", String(tr.startTime));
			await nextFrame();
			await nextFrame();
			await nextFrame();
			document.body.setAttribute("data-time", String(tr.currentTime));
		});
	`)
	if got := bodyAttr(t, doc, "data-start"); got != "0" {
		t.Errorf("startTime once ready = %q, want 0", got)
	}
	if got := bodyAttrFloat(t, doc, "data-time"); math.Abs(got-frameMs(3)) > 1e-6 {
		t.Errorf("currentTime after three frames = %v, want %v", got, frameMs(3))
	}
	// rgb(0,0,0) -> rgb(200,0,0), linear. The screenshot is two frames after
	// the script is done in frame 3: five frames (83ms) into 1s.
	target := doc.Root.ElementByID("t")
	if got, _ := final.ComputedStyles()[target].Get("color"); got != "rgb(17, 0, 0)" {
		t.Errorf("color five frames in = %q, want rgb(17, 0, 0)", got)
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
	target := doc.Root.ElementByID("t")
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
	doc, _ := runLayoutScript(t, ``, `<div id="t">x</div>`, frameSteps+`
		steps(async function () {
			var t = document.getElementById("t");
			var log = [];
			["transitionrun", "transitionstart", "transitionend", "transitioncancel"].forEach(function (type) {
				t.addEventListener(type, function (e) { log.push(e.type); });
			});
			t.offsetTop;
			t.className = "on";
			await nextFrame();
			await nextFrame();
			var first = t.getAnimations()[0];
			t.className = "";
			await nextFrame();
			await nextTask();
			var second = t.getAnimations()[0];
			document.body.setAttribute("data-log", log.join(","));
			document.body.setAttribute("data-replaced", String(first !== second && first.playState === "idle"));
			document.body.setAttribute("data-duration", String(second.effect.getTiming().duration));
		});
	`)
	if got, want := bodyAttr(t, doc, "data-log"), "transitionrun,transitionstart,transitioncancel,transitionrun,transitionstart"; got != want {
		t.Errorf("events = %q, want %q", got, want)
	}
	if got := bodyAttr(t, doc, "data-replaced"); got != "true" {
		t.Errorf("the reversed style change did not replace the transition (data-replaced = %q)", got)
	}
	if got := bodyAttrFloat(t, doc, "data-duration"); math.Abs(got-frameMs(2)) > 1e-6 {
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
			// Paused: the two frames before the screenshot do not move it.
			tr.pause();
			tr.currentTime = tr.effect.getTiming().duration / 2;
			document.body.setAttribute("data-seeked", String(tr.currentTime));
		});
	`)
	if got := bodyAttr(t, doc, "data-seeked"); got != "50000" {
		t.Fatalf("currentTime after the seek = %q, want 50000", got)
	}
	// The ::before box is the child of #p's box that has a transform.
	p := doc.Root.ElementByID("p")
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

// After the load event the wait for the screenshot takes two frames
// (LOU-1082: wptrunner's wait_paints). Beyond them, animation frames keep
// coming only while the root element has the reftest-wait class and a frame
// can still change something: an animation is playing. The wait is bounded.
func TestAnimationFramesWhileWaiting(t *testing.T) {
	timeoutFrames := int(eventLoopTimeout / html.ApproximateFrameTime)
	startTransition := `
		var t = document.getElementById("t");
		t.offsetTop;
		t.className = "on";`
	for _, tc := range []struct {
		name, root, body, script string
		minFrames, maxFrames     int
	}{
		{"not waiting", ``, `<div id="t">x</div>`, startTransition, 2, 2},
		{"waiting with nothing animating", ` class="reftest-wait"`, `<div id="t">x</div>`, `document.body.offsetTop;`, 2, 2},
		// A 1s transition: the frames until it ends.
		{"waiting for a transition", ` class="reftest-wait"`, `<div id="t">x</div>`, startTransition, 60, 61},
		// A paused transition moves no further once its pause is committed.
		{"waiting with a paused transition", ` class="reftest-wait"`, `<div id="t">x</div>`,
			startTransition + ` t.getAnimations()[0].pause();`, 2, 2},
		{"waiting on an animation that never ends", ` class="reftest-wait"`, `<div id="forever">x</div>`,
			`document.body.offsetTop;`, timeoutFrames, timeoutFrames},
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

// PR #596 review, finding 2: a transition that exists only in a style sheet
// script inserted is seen by the frame lifecycle, so the style change the
// next frame makes starts its transition in that frame
// (Document::UpdateStyleAndLayoutTree → StyleEngine::UpdateActiveStyleSheets,
// core/css/style_engine.cc:674, runs before any style is read).
func TestTransitionFromScriptInsertedStyleSheetStartsInItsFrame(t *testing.T) {
	doc, final := runLayoutScripts(t, ``, ``, `<div id="u">x</div>`, `
		var u = document.getElementById("u");
		var sheet = document.createElement("style");
		sheet.textContent = "#u { color: rgb(0, 0, 0); transition: color 1s linear; } #u.on { color: rgb(200, 0, 0); }";
		document.body.appendChild(sheet);
		requestAnimationFrame(function () { u.className = "on"; });
	`)
	// The transition starts in the frame the class changes in, frame 1, one
	// frame before the screenshot's: 200 * 1/60.
	target := doc.Root.ElementByID("u")
	if got, _ := final.ComputedStyles()[target].Get("color"); got != "rgb(3, 0, 0)" {
		t.Errorf("color = %q, want rgb(3, 0, 0)", got)
	}
}

// PR #596 review, finding 3: a value changed in a task that ended while the
// document could not animate is committed by that task's frame. A later task
// that only adds a transition for the property starts none: the value did
// not change in its frame.
func TestValueCommittedBeforeTransitionWasDeclaredDoesNotTransition(t *testing.T) {
	doc, final := runLayoutScripts(t, `<style>#s { position: relative; left: 0px; }</style>`, ``, `<div id="s">x</div>`,
		`document.getElementById("s").style.left = "100px";`,
		`document.getElementById("s").style.transition = "left 1s linear";`,
		`document.body.setAttribute("data-count", String(document.getAnimations().length));`,
	)
	if got := bodyAttr(t, doc, "data-count"); got != "0" {
		t.Errorf("document.getAnimations().length = %q, want 0", got)
	}
	target := doc.Root.ElementByID("s")
	if got, _ := final.ComputedStyles()[target].Get("left"); got != "100px" {
		t.Errorf("left = %q, want 100px", got)
	}
}

// PR #596 review, finding 4: a pseudo-element with its own transition of an
// inherited property keeps that transition while its originating element
// transitions the same property. Its after-change style inherits from the
// originating element's after-change style, not from the value the
// originating element's transition has reached
// (CSSAnimations::EnsureAfterChangeStyleIfNecessary,
// core/animation/css/css_animations.cc:3235-3290 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestPseudoElementTransitionOfInheritedPropertyIsKept(t *testing.T) {
	doc, _ := runLayoutScripts(t, `<style>
		*, *::before { transition: color 1s linear; }
		#d { color: rgb(0, 0, 0); }
		#d.on { color: rgb(200, 0, 0); }
		#d::before { content: "x"; }
	</style>`, ``, `<div id="d">y</div>`, frameSteps+`
		steps(async function () {
			var d = document.getElementById("d");
			function pseudoTransition() {
				return document.getAnimations().filter(function (a) { return a.effect.pseudoElement === "::before"; })[0];
			}
			d.offsetTop;
			d.className = "on";
			var first = pseudoTransition();
			await nextFrame();
			await nextFrame();
			await nextFrame();
			var later = pseudoTransition();
			document.body.setAttribute("data-same", String(first !== undefined && first === later));
			document.body.setAttribute("data-state", first ? first.playState : "none");
			document.body.setAttribute("data-count", String(document.getAnimations().length));
		});
	`)
	if got := bodyAttr(t, doc, "data-same"); got != "true" {
		t.Errorf("the ::before transition was replaced while its originating element transitioned (same = %q)", got)
	}
	if got := bodyAttr(t, doc, "data-state"); got != "running" {
		t.Errorf("the first ::before transition is %q, want running", got)
	}
	if got := bodyAttr(t, doc, "data-count"); got != "2" {
		t.Errorf("document.getAnimations().length = %q, want 2", got)
	}
}

// PR #596 review, finding 6: the events of one animation frame are delivered
// before the frame callback a listener asks for runs
// (ScriptedAnimationController::ServiceScriptedAnimations,
// core/dom/scripted_animation_controller.cc:176-181 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFrameEventsAreDeliveredBeforeAFrameAListenerRequests(t *testing.T) {
	doc, _ := runLayoutScript(t, ``, `<div id="t">x</div>`, `
		var t = document.getElementById("t");
		var log = [];
		t.addEventListener("transitionrun", function () {
			log.push("run");
			requestAnimationFrame(function () {
				log.push("frame");
				document.body.setAttribute("data-log", log.join(","));
			});
		});
		t.addEventListener("transitionstart", function () { log.push("start"); });
		t.offsetTop;
		t.className = "on";
	`)
	if got, want := bodyAttr(t, doc, "data-log"), "run,start,frame"; got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// PR #596 review, finding 8: a transition script kept after its
// pseudo-element is gone has no target, and dispatches no event at one.
func TestTransitionOfDisposedPseudoElementHasNoTarget(t *testing.T) {
	doc, _ := runLayoutScripts(t, transitionTestCSS+`<style>#p.gone::before { content: none; }</style>`, ``, `<div id="p"></div>`, `
		var p = document.getElementById("p");
		document.addEventListener("transitionrun", function () {
			document.body.setAttribute("data-run", "fired");
		});
		p.offsetTop;
		p.className = "on";
		var tr = document.getAnimations()[0];
		document.body.removeAttribute("data-run");
		p.className = "gone";
		p.offsetTop;
		document.body.setAttribute("data-state", tr.playState);
		document.body.setAttribute("data-target", String(tr.effect.target === null));
		tr.play();
		requestAnimationFrame(function () {});
		requestAnimationFrame(function () {});
		document.body.setAttribute("data-done", "yes");
	`)
	if got := bodyAttr(t, doc, "data-state"); got != "idle" {
		t.Errorf("the transition of the removed pseudo-element is %q, want idle", got)
	}
	if got := bodyAttr(t, doc, "data-target"); got != "true" {
		t.Errorf("effect.target === null is %q, want true", got)
	}
	if got := bodyAttr(t, doc, "data-run"); got != "" {
		t.Errorf("an event was dispatched for a transition with no target (data-run = %q)", got)
	}
	if got := bodyAttr(t, doc, "data-done"); got != "yes" {
		t.Errorf("the script did not finish (data-done = %q)", got)
	}
}

// LOU-1081 (c): a frame an event listener requests runs once the events of
// the frame in progress have all been delivered, each to all of its
// listeners: the first event's remaining listeners (here one on the
// document, reached by bubbling) and the rest of the requesting listener do
// not run after a later event
// (ScriptedAnimationController::ServiceScriptedAnimations dispatches every
// event, then executes the frame callbacks,
// core/dom/scripted_animation_controller.cc:176-181 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFrameRequestedByListenerWaitsForTheFramesEvents(t *testing.T) {
	doc, _ := runLayoutScripts(t, twoTransitionsCSS, ``, `<div id="two">x</div>`, frameSteps+`
		steps(async function () {
			var el = document.getElementById("two");
			var log = [];
			el.addEventListener("transitionend", function (e) {
				log.push("L1 " + e.propertyName);
				requestAnimationFrame(function () { log.push("frame"); });
				log.push("L1 done " + e.propertyName);
			});
			document.addEventListener("transitionend", function (e) { log.push("L2 " + e.propertyName); });
			el.offsetTop;
			el.className = "on";
			var transitions = el.getAnimations();
			document.body.setAttribute("data-count", String(transitions.length));
			await nextFrame();
			transitions.forEach(function (tr) { tr.currentTime = 999; });
			await nextFrame();
			await nextTask();
			document.body.setAttribute("data-log", log.join(","));
		});
	`)
	if got := bodyAttr(t, doc, "data-count"); got != "2" {
		t.Fatalf("%s transitions started, want 2", got)
	}
	want := "L1 color,L1 done color,L2 color,L1 opacity,L1 done opacity,L2 opacity,frame,frame"
	if got := bodyAttr(t, doc, "data-log"); got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// twoTransitionsCSS styles #two with two transitions that end together.
const twoTransitionsCSS = `<style>
	#two { color: rgb(0, 0, 0); opacity: 0; transition: color 1s linear, opacity 1s linear; }
	#two.on { color: rgb(200, 0, 0); opacity: 1; }
</style>`

// endTwoTransitionsNextFrame is script that starts #two's transitions and
// seeks them to just before their end, so the next frame, frame 1, dispatches
// their transitionend events; `el` is the element and `log` an empty array.
const endTwoTransitionsNextFrame = `
	var el = document.getElementById("two");
	var log = [];
	el.offsetTop;
	el.className = "on";
	el.getAnimations().forEach(function (tr) { tr.currentTime = 999; });
`

// PR #600 review 1: a frame callback that calls requestAnimationFrame asks
// for the next frame. The callbacks the frame's event listeners registered
// still belong to the frame in progress, and run in it, with its timestamp,
// before the next frame begins
// (FrameRequestCallbackCollection::ExecuteFrameCallbacks swaps the list out:
// "Callbacks registered from this point on are considered only for the
// 'next' frame", core/dom/frame_request_callback_collection.cc:67-70 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFrameRequestedByFrameCallbackIsTheNextFrame(t *testing.T) {
	doc, _ := runLayoutScripts(t, twoTransitionsCSS, ``, `<div id="two">x</div>`, endTwoTransitionsNextFrame+`
		var times = {};
		el.addEventListener("transitionend", function (e) {
			if (e.propertyName !== "color") return;
			log.push("event");
			requestAnimationFrame(function (time) { times.listener = time; log.push("listener"); });
		});
		requestAnimationFrame(function (time) {
			times.outer = time;
			log.push("outer");
			requestAnimationFrame(function (time) {
				times.done = time;
				log.push("done");
				document.body.setAttribute("data-log", log.join(","));
				document.body.setAttribute("data-same-frame", String(times.listener === times.outer));
				document.body.setAttribute("data-next-frame", String(times.done > times.outer));
			});
			log.push("outer end");
		});
		log.push("script");
	`)
	if got, want := bodyAttr(t, doc, "data-log"), "script,event,outer,outer end,listener,done"; got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
	if got := bodyAttr(t, doc, "data-same-frame"); got != "true" {
		t.Errorf("the listener's callback ran with the frame's timestamp: %s, want true", got)
	}
	if got := bodyAttr(t, doc, "data-next-frame"); got != "true" {
		t.Errorf("the nested callback ran with a later timestamp: %s, want true", got)
	}
}

// PR #600 review 2: cancelAnimationFrame removes a callback that has not run
// yet: one waiting for its frame's events to finish, and one a callback of
// the same frame cancels before its turn
// (FrameRequestCallbackCollection::CancelFrameCallback,
// core/dom/frame_request_callback_collection.cc:33-57 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCancelAnimationFrameCancelsAWaitingCallback(t *testing.T) {
	doc, _ := runLayoutScripts(t, twoTransitionsCSS, ``, `<div id="two">x</div>`, endTwoTransitionsNextFrame+`
		el.addEventListener("transitionend", function (e) {
			if (e.propertyName !== "color") return;
			var cancelled = requestAnimationFrame(function () { log.push("cancelled by the listener"); });
			cancelAnimationFrame(cancelled);
			var later;
			requestAnimationFrame(function () { log.push("first"); cancelAnimationFrame(later); });
			later = requestAnimationFrame(function () { log.push("cancelled by a callback"); });
			requestAnimationFrame(function () { log.push("last"); });
		});
		var id = requestAnimationFrame(function () {
			log.push("frame");
			requestAnimationFrame(function () {
				document.body.setAttribute("data-log", log.join(","));
				document.body.setAttribute("data-ids", [id, requestAnimationFrame(function () {})].join(","));
			});
		});
	`)
	if got, want := bodyAttr(t, doc, "data-log"), "frame,first,last"; got != want {
		t.Errorf("callbacks run = %q, want %q", got, want)
	}
	// The script's callback has id 1. Ids count every callback registered,
	// cancelled or not: the wait for the screenshot's first (2), the
	// listener's four (3-6), frame 1's two (7, and the wait's second, 8).
	if got, want := bodyAttr(t, doc, "data-ids"), "1,9"; got != want {
		t.Errorf("ids = %q, want %q", got, want)
	}
}

// PR #600 review 3: a frame that does not finish (a Go panic unwinds through
// the dispatch of its events) leaves no callback behind for a later frame to
// run.
func TestUnfinishedFrameLeavesNoCallbackBehind(t *testing.T) {
	doc := parseHTML(t, `<html>`+twoTransitionsCSS+`<body><div id="two">x</div></body></html>`)
	eng := New()
	setTestLayout(eng, doc)
	_ = eng.vm.Set("goPanic", func(goja.FunctionCall) goja.Value { panic("unwinding through the frame") })
	doc.Scripts = append(doc.Scripts, endTwoTransitionsNextFrame+`
		el.addEventListener("transitionend", function () {
			requestAnimationFrame(function () { document.body.setAttribute("data-stale", "ran"); });
			goPanic();
		});
	`)
	panicked := func() (panicked bool) {
		defer func() { panicked = recover() != nil }()
		_ = eng.Execute(doc)
		return false
	}()
	if !panicked {
		t.Fatal("the frame that dispatches transitionend did not panic")
	}
	eng.runAnimationFrame()
	if got := bodyAttr(t, doc, "data-stale"); got != "" {
		t.Errorf("a callback of the unfinished frame ran in a later one")
	}
}

// LOU-1330: script sees a custom property's transition where layout does.
// getComputedStyle and the boxes agree on the element, on a shorthand and on
// a descendant, and forcing layout again does not move the value. Every value
// is Chrome 158's.
func TestCustomPropertyTransitionReachesScriptAndLayout(t *testing.T) {
	const css = `<style>
@property --w { syntax: "<length>"; inherits: true; initial-value: 0px; }
#t { --w: 100px; width: var(--w); height: 20px;
  transition: --w 100s steps(2, start); }
#t.on { --w: 200px; }
#c { padding: 0 var(--w); width: 10px; height: 10px; }
</style>`
	doc, _ := runLayoutScripts(t, css, ``, `<div id="t"><div id="c"></div></div>`, `
		var t = document.getElementById("t"), c = document.getElementById("c");
		t.offsetWidth;
		t.className = "on";
		var read = function () {
			return [getComputedStyle(t).getPropertyValue("--w"), getComputedStyle(t).width, t.offsetWidth,
				getComputedStyle(c).paddingLeft, c.offsetWidth].join(" ");
		};
		document.body.setAttribute("data-first", read());
		document.body.setAttribute("data-again", read());
	`)
	const want = "150px 150px 150 150px 310"
	for _, name := range []string{"data-first", "data-again"} {
		if got := bodyAttr(t, doc, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// A relative length is px of the font of the element that declares it: a new
// font size starts transitions of the lengths the element declares and of
// those inherited from an ancestor whose font changes, and of no others.
func TestTransition_RelativeLengths(t *testing.T) {
	if err := runChrome159Page(t, "transition_relative_lengths"); err != nil {
		t.Fatal(err)
	}
}

// `transition: all` starts a transition of a property that Blink interpolates,
// also one declared under a logical, alias or shorthand name. Another property
// needs transition-behavior: allow-discrete, and one that affects animations
// never starts any.
func TestTransition_InterpolableProperties(t *testing.T) {
	if err := runChrome159Page(t, "transition_interpolable_properties"); err != nil {
		t.Fatal(err)
	}
}
