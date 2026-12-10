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
	b := getElementById(doc.Root, "b")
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
	c := getElementById(doc.Root, "c")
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
	c := getElementById(doc.Root, "c")
	if got, ok := styles[c].Get("opacity"); ok && got != "1" {
		t.Errorf("opacity after cancel() = %q, want no animated value", got)
	}
}
