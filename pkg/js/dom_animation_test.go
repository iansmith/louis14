package js

import (
	"math"
	"strconv"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/layout"
)

// LOU-1079: document.getAnimations() / Element.getAnimations() and the
// Animation interface over the CSS animations style resolution creates.
// Expected values follow https://drafts.csswg.org/web-animations-1/ and
// https://drafts.csswg.org/css-animations-2/ as Blink implements them
// (core/animation/animation.cc, document_animations.cc, css/css_animation.cc
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

const animationTestCSS = `<style>
@keyframes fade { from { opacity: 0; } to { opacity: 1; } }
@keyframes grow { from { width: 0px; } to { width: 100px; } }
#a { animation: fade 1s linear, grow 2s linear; }
#b { animation: grow 4s linear; }
#c.go { animation: fade 1s linear; }
#forever { animation: fade 1s linear infinite; }
</style>`

// runAnimationScript runs script against body (after animationTestCSS) the
// way the render pipelines do: a style pass at clock 0, then the script with
// a layout updater that re-runs style. It returns the document and its
// styles from a final style pass. The script reports through
// document.body attributes; a thrown error fails the test.
func runAnimationScript(t *testing.T, body, script string) (*html.Document, map[*html.Node]*css.Style) {
	t.Helper()
	doc := parseHTML(t, animationTestCSS+`<body>`+body+`</body>`)
	stylePass := func() map[*html.Node]*layout.Box {
		css.ApplyStylesToDocument(doc, 800, 600)
		return nil
	}
	stylePass()
	eng := New()
	eng.SetLayoutUpdater(stylePass)
	doc.Scripts = append(doc.Scripts, script)
	if err := eng.Execute(doc); err != nil {
		t.Fatal(err)
	}
	failOnStepsError(t, doc)
	return doc, css.ApplyStylesToDocument(doc, 800, 600)
}

func bodyAttr(t *testing.T, doc *html.Document, name string) string {
	t.Helper()
	body := findElement(doc.Root, "body")
	if body == nil {
		t.Fatal("no <body>")
	}
	return body.Attributes[name]
}

// document.getAnimations() lists the CSS animations in composite order (tree
// order of the owning element, then position in animation-name), each a
// CSSAnimation with animationName and an effect; the same object each time.
// Element.getAnimations() lists the element's own.
func TestGetAnimationsListsCSSAnimations(t *testing.T) {
	doc, _ := runAnimationScript(t, `<div id="a"></div><div id="b"></div>`, `
		var all = document.getAnimations();
		var names = all.map(function (x) { return x.animationName; }).join(",");
		if (names !== "fade,grow,grow") throw new Error("names = " + names);
		if (all[0] !== document.getAnimations()[0]) throw new Error("wrapper is not stable");
		var a = document.getElementById("a"), b = document.getElementById("b");
		if (all[0].effect.target !== a) throw new Error("effect.target of the first animation is not #a");
		if (all[2].effect.target !== b) throw new Error("effect.target of the third animation is not #b");
		var own = b.getAnimations();
		if (own.length !== 1 || own[0] !== all[2]) throw new Error("b.getAnimations() is not [grow]");
		var timing = all[1].effect.getTiming();
		if (timing.duration !== 2000) throw new Error("duration = " + timing.duration);
		if (timing.iterations !== 1) throw new Error("iterations = " + timing.iterations);
		if (document.getElementById("forever") !== null) throw new Error("unexpected #forever");
		document.body.setAttribute("data-count", String(all.length));
	`)
	if got := bodyAttr(t, doc, "data-count"); got != "3" {
		t.Errorf("data-count = %q, want 3 (script did not finish)", got)
	}
}

// An animation present at load became ready in frame 0: start time 0, not
// pending, running; its current time follows the frames
// requestAnimationFrame runs.
func TestCSSAnimationStartsAtFrameZeroAndAdvances(t *testing.T) {
	doc, styles := runAnimationScript(t, `<div id="b"></div>`, `
		var anim = document.getAnimations()[0];
		if (anim.pending) throw new Error("pending at load");
		if (anim.playState !== "running") throw new Error("playState = " + anim.playState);
		if (anim.startTime !== 0) throw new Error("startTime = " + anim.startTime);
		if (anim.currentTime !== 0) throw new Error("currentTime = " + anim.currentTime);
		anim.ready.then(function () {
			document.body.setAttribute("data-ready", "yes");
			requestAnimationFrame(function () {
				requestAnimationFrame(function (now) {
					document.body.setAttribute("data-time", String(anim.currentTime));
					document.body.setAttribute("data-now", String(now));
				});
			});
		});
	`)
	if got := bodyAttr(t, doc, "data-ready"); got != "yes" {
		t.Fatalf("ready did not resolve (data-ready = %q)", got)
	}
	wantMs := 2 * html.ApproximateFrameTime.Seconds() * 1000
	gotMs, err := strconv.ParseFloat(bodyAttr(t, doc, "data-time"), 64)
	if err != nil || math.Abs(gotMs-wantMs) > 1e-6 {
		t.Errorf("currentTime after two frames = %q, want %v", bodyAttr(t, doc, "data-time"), wantMs)
	}
	// grow 4s linear over 0px..100px sampled at two frames.
	b := doc.Root.ElementByID("b")
	wantWidth := 100 * (wantMs / 4000)
	width, _ := styles[b].Get("width")
	gotWidth, err := strconv.ParseFloat(trimPx(width), 64)
	if err != nil || math.Abs(gotWidth-wantWidth) > 1e-6 {
		t.Errorf("width after two frames = %q, want %vpx", width, wantWidth)
	}
}

func trimPx(s string) string {
	if n := len(s); n > 2 && s[n-2:] == "px" {
		return s[:n-2]
	}
	return s
}

// finish() seeks to the effect end; finished resolves and the style samples
// the end of the animation (fill-mode none: no effect past the end).
func TestAnimationFinishFromScript(t *testing.T) {
	doc, _ := runAnimationScript(t, `<div id="b"></div><div id="forever"></div>`, `
		var anims = document.getAnimations();
		var grow = anims[0], forever = anims[1];
		grow.finished.then(function (a) {
			document.body.setAttribute("data-finished", a === grow ? "same" : "other");
		});
		grow.finish();
		if (grow.playState !== "finished") throw new Error("playState = " + grow.playState);
		if (grow.currentTime !== 4000) throw new Error("currentTime = " + grow.currentTime);
		var name = "";
		try { forever.finish(); } catch (e) { name = e.name; }
		if (name !== "InvalidStateError") throw new Error("finish() on an infinite animation threw " + name);
		document.body.setAttribute("data-left", String(document.getAnimations().length));
	`)
	if got := bodyAttr(t, doc, "data-finished"); got != "same" {
		t.Errorf("finished resolved with %q, want the animation itself", got)
	}
	// A finished animation without fill is neither current nor in effect.
	if got := bodyAttr(t, doc, "data-left"); got != "1" {
		t.Errorf("getAnimations().length after finish() = %q, want 1", got)
	}
}

// Script pauses an animation and seeks it; style samples the seeked time,
// and the animation-play-state the style still names does not resume it.
func TestAnimationPauseAndSeekFromScript(t *testing.T) {
	doc, styles := runAnimationScript(t, `<div id="c" class="go"></div>`, `
		var anim = document.getAnimations()[0];
		anim.pause();
		anim.currentTime = 250;
		requestAnimationFrame(function () {
			requestAnimationFrame(function () {
				document.body.setAttribute("data-state", anim.playState);
				document.body.setAttribute("data-time", String(anim.currentTime));
			});
		});
	`)
	if got := bodyAttr(t, doc, "data-state"); got != "paused" {
		t.Errorf("playState = %q, want paused", got)
	}
	if got := bodyAttr(t, doc, "data-time"); got != "250" {
		t.Errorf("currentTime = %q, want 250", got)
	}
	c := doc.Root.ElementByID("c")
	if got, _ := styles[c].Get("opacity"); got != "0.25" {
		t.Errorf("opacity = %q, want 0.25", got)
	}
}

// getAnimations() updates style first, so it sees an animation the script
// just started; cancel() removes it and ends its effect.
func TestGetAnimationsSeesScriptStartedAnimation(t *testing.T) {
	doc, styles := runAnimationScript(t, `<div id="c"></div>`, `
		if (document.getAnimations().length !== 0) throw new Error("animations before the class is set");
		var c = document.getElementById("c");
		c.className = "go";
		var anims = c.getAnimations();
		if (anims.length !== 1 || anims[0].animationName !== "fade") throw new Error("no fade animation after the class is set");
		if (!anims[0].pending) throw new Error("a new animation is not pending");
		anims[0].cancel();
		if (anims[0].playState !== "idle") throw new Error("playState after cancel() = " + anims[0].playState);
		if (anims[0].currentTime !== null) throw new Error("currentTime after cancel() = " + anims[0].currentTime);
		document.body.setAttribute("data-left", String(document.getAnimations().length));
	`)
	if got := bodyAttr(t, doc, "data-left"); got != "0" {
		t.Errorf("getAnimations().length after cancel() = %q, want 0", got)
	}
	c := doc.Root.ElementByID("c")
	if got, ok := styles[c].Get("opacity"); ok && got != "1" {
		t.Errorf("opacity after cancel() = %q, want no animated value", got)
	}
}

// Removing an element cancels its CSS animations; inserting it again starts
// new ones (Element::RemovedFrom → CSSAnimations::Cancel,
// core/dom/element.cc:4515-4521 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRemovedElementHasNoAnimations(t *testing.T) {
	doc, _ := runAnimationScript(t, `<div id="b"></div>`, `
		var b = document.getElementById("b");
		var old = b.getAnimations()[0];
		requestAnimationFrame(function () {
			requestAnimationFrame(function () {
				b.remove();
				if (b.getAnimations().length !== 0) throw new Error("a removed element lists " + b.getAnimations().length + " animations");
				if (document.getAnimations().length !== 0) throw new Error("the document lists a removed element's animation");
				if (old.playState !== "idle") throw new Error("playState after removal = " + old.playState);
				document.body.appendChild(b);
				var fresh = b.getAnimations();
				if (fresh.length !== 1) throw new Error("re-inserted element lists " + fresh.length + " animations");
				if (fresh[0] === old) throw new Error("re-insertion resumed the cancelled animation");
				document.body.setAttribute("data-done", "yes");
			});
		});
	`)
	if got := bodyAttr(t, doc, "data-done"); got != "yes" {
		t.Errorf("script did not finish (data-done = %q)", got)
	}
}

// A CSS animation script cancelled stays cancelled when
// animation-play-state changes.
func TestScriptCancelledAnimationIgnoresPlayState(t *testing.T) {
	doc, _ := runAnimationScript(t, `<div id="b"></div>`, `
		var b = document.getElementById("b");
		var anim = b.getAnimations()[0];
		anim.cancel();
		b.style.animationPlayState = "paused";
		if (b.getAnimations().length !== 0) throw new Error("paused: the cancelled animation is listed");
		if (anim.playState !== "idle") throw new Error("paused: playState = " + anim.playState);
		b.style.animationPlayState = "running";
		if (b.getAnimations().length !== 0) throw new Error("running: the cancelled animation is listed");
		if (anim.playState !== "idle") throw new Error("running: playState = " + anim.playState);
		document.body.setAttribute("data-done", "yes");
	`)
	if got := bodyAttr(t, doc, "data-done"); got != "yes" {
		t.Errorf("script did not finish (data-done = %q)", got)
	}
}

// The Animation wrapper is an ordinary object for properties it does not
// define (event handler attributes, id, expandos; core/animation/
// animation.idl:60-64 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and effect
// is the same object on every read (Animation::effect() returns the
// animation's one effect).
func TestAnimationWrapperKeepsScriptProperties(t *testing.T) {
	doc, _ := runAnimationScript(t, `<div id="b"></div>`, `
		var anim = document.getAnimations()[0];
		var handler = function () {};
		anim.onfinish = handler;
		anim.oncancel = handler;
		anim.id = "mine";
		anim.custom = 7;
		if (anim.onfinish !== handler) throw new Error("onfinish was not stored");
		if (anim.oncancel !== handler) throw new Error("oncancel was not stored");
		if (anim.id !== "mine") throw new Error("id = " + anim.id);
		if (anim.custom !== 7) throw new Error("expando = " + anim.custom);
		if (document.getAnimations()[0].id !== "mine") throw new Error("id is not kept on the wrapper");
		if (anim.effect !== anim.effect) throw new Error("effect is a new object on each read");
		delete anim.custom;
		if ("custom" in anim) throw new Error("expando survived delete");
		document.body.setAttribute("data-done", "yes");
	`)
	if got := bodyAttr(t, doc, "data-done"); got != "yes" {
		t.Errorf("script did not finish (data-done = %q)", got)
	}
}

// LOU-1080: the frame lifecycle. Each animation frame ends with a style
// recalc and then PendingAnimations::Update, which commits a pending play at
// the timeline's current time (LocalFrameView::UpdateLifecyclePhasesInternal
// → DocumentAnimations::UpdateAnimations → PendingAnimations::Update,
// core/animation/pending_animations.cc:60-81 →
// Animation::NotifyReady(timeline->CurrentTime()) @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An animation a script's style
// change starts therefore has start time = the time of the frame the change
// was made in, and current time 0 in that frame.

// frameMs is n animation frames in milliseconds.
func frameMs(n int) float64 {
	return float64(n) * html.ApproximateFrameTime.Seconds() * 1000
}

// The style change of frame 2's callback starts the animation in frame 2:
// when the frame ends it is ready with start time = frame 2's time and
// current time 0, and it advances one frame per frame after that.
func TestAnimationStartedInFrameCallbackStartsAtThatFrame(t *testing.T) {
	doc, styles := runAnimationScript(t, `<div id="c"></div>`, frameSteps+`
		steps(async function () {
			var c = document.getElementById("c");
			await nextFrame();
			await nextFrame();
			c.className = "go";
			await nextTask();
			var anim = document.getAnimations()[0];
			document.body.setAttribute("data-pending", String(anim.pending));
			document.body.setAttribute("data-start", String(anim.startTime));
			document.body.setAttribute("data-time", String(anim.currentTime));
			await nextFrame();
			await nextFrame();
			await nextTask();
			document.body.setAttribute("data-later", String(anim.currentTime));
		});
	`)
	if got := bodyAttr(t, doc, "data-pending"); got != "false" {
		t.Errorf("pending after the frame of the style change = %q, want false", got)
	}
	if got := bodyAttrFloat(t, doc, "data-start"); math.Abs(got-frameMs(2)) > 1e-6 {
		t.Errorf("startTime = %v, want %v (the time of frame 2)", got, frameMs(2))
	}
	if got := bodyAttrFloat(t, doc, "data-time"); got != 0 {
		t.Errorf("currentTime in the frame of the style change = %v, want 0", got)
	}
	if got := bodyAttrFloat(t, doc, "data-later"); math.Abs(got-frameMs(2)) > 1e-6 {
		t.Errorf("currentTime two frames later = %v, want %v", got, frameMs(2))
	}
	// fade 1s linear: the screenshot is two frames after takeScreenshot(),
	// four after the start.
	c := doc.Root.ElementByID("c")
	opacity, _ := styles[c].Get("opacity")
	got, err := strconv.ParseFloat(opacity, 64)
	if want := frameMs(4) / 1000; err != nil || math.Abs(got-want) > 1e-9 {
		t.Errorf("opacity four frames after the start = %q, want %v", opacity, want)
	}
}

// A style change made in a task is not seen until the next frame's style
// recalc (the change schedules the frame): made in a task after frame 1, it
// starts the animation at frame 2's time, and the animation is one frame in
// after frame 3.
func TestStyleChangeInATaskStartsInTheNextFrame(t *testing.T) {
	doc, _ := runAnimationScript(t, `<div id="c"></div>`, frameSteps+`
		steps(async function () {
			var c = document.getElementById("c");
			await nextFrame();
			await nextTask();
			c.className = "go";
			await nextFrame();
			await nextFrame();
			await nextTask();
			var anim = document.getAnimations()[0];
			document.body.setAttribute("data-start", String(anim.startTime));
			document.body.setAttribute("data-time", String(anim.currentTime));
		});
	`)
	if got := bodyAttrFloat(t, doc, "data-start"); math.Abs(got-frameMs(2)) > 1e-6 {
		t.Errorf("startTime = %v, want %v (the time of frame 2)", got, frameMs(2))
	}
	if got := bodyAttrFloat(t, doc, "data-time"); math.Abs(got-frameMs(1)) > 1e-6 {
		t.Errorf("currentTime = %v, want %v", got, frameMs(1))
	}
}

// An animation a forced style update creates mid-frame is play-pending, with
// no start time and current time 0, until the frame ends; ready then resolves
// with the start time set to the timeline's time.
func TestScriptStartedAnimationIsPendingUntilFrameEnds(t *testing.T) {
	doc, _ := runAnimationScript(t, `<div id="c"></div>`, frameSteps+`
		steps(async function () {
			var c = document.getElementById("c");
			await nextFrame();
			c.className = "go";
			var anim = document.getAnimations()[0];
			document.body.setAttribute("data-pending", String(anim.pending));
			document.body.setAttribute("data-start", String(anim.startTime));
			document.body.setAttribute("data-time", String(anim.currentTime));
			await anim.ready;
			document.body.setAttribute("data-ready-start", String(anim.startTime));
		});
	`)
	if got := bodyAttr(t, doc, "data-pending"); got != "true" {
		t.Errorf("pending before the frame ends = %q, want true", got)
	}
	if got := bodyAttr(t, doc, "data-start"); got != "null" {
		t.Errorf("startTime before the frame ends = %q, want null", got)
	}
	if got := bodyAttr(t, doc, "data-time"); got != "0" {
		t.Errorf("currentTime before the frame ends = %q, want 0", got)
	}
	if got := bodyAttrFloat(t, doc, "data-ready-start"); math.Abs(got-frameMs(1)) > 1e-6 {
		t.Errorf("startTime once ready = %v, want %v", got, frameMs(1))
	}
}

// The frame lifecycle updates style only for a document that can animate
// (css.DocumentMayAnimate): louis14's style update is a full layout pass.
func TestFrameLifecycleUpdatesStyleOnlyForAnimatingDocuments(t *testing.T) {
	countUpdates := func(src string) int {
		doc := parseHTML(t, src)
		updates := 0
		eng := New()
		eng.SetLayoutUpdater(func() map[*html.Node]*layout.Box {
			updates++
			css.ApplyStylesToDocument(doc, 800, 600)
			return nil
		})
		doc.Scripts = append(doc.Scripts, `requestAnimationFrame(function () {});`)
		if err := eng.Execute(doc); err != nil {
			t.Fatal(err)
		}
		return updates
	}
	if got := countUpdates(`<style>div { color: red; }</style><body><div></div></body>`); got != 0 {
		t.Errorf("style updates for a document without animations = %d, want 0", got)
	}
	if got := countUpdates(animationTestCSS + `<body><div id="c"></div></body>`); got == 0 {
		t.Error("no style update for a document with animation rules")
	}
}

// An animation without a value at its start runs from the value an earlier
// animation gives the property, when Blink interpolates that property.
func TestKeyframes_StackedInterpolableProperties(t *testing.T) {
	if err := runChrome159Page(t, "keyframes_stacked_interpolable"); err != nil {
		t.Fatal(err)
	}
}
