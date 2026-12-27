package js

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"louis14/pkg/html"
)

// LOU-1082: script runs in an event loop in virtual time. Timers are tasks
// that fire at their due time (DOMTimer, core/scheduler/dom_timer.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); animation frames come between
// tasks, one per html.ApproximateFrameTime while something needs one
// (PageAnimator::ServiceScriptedAnimations, core/page/page_animator.cc:66-112);
// the loop ends at the moment wptrunner takes the screenshot
// (tools/wptrunner/wptrunner/executors/test-wait.js): two frames after the
// load event, or two frames after the root element loses `reftest-wait`.

// waiting is the root element attribute that keeps the event loop running
// until script removes the class (takeScreenshot()).
const waiting = ` class="reftest-wait"`

// bodyAttrFloat reads a numeric attribute script left on <body>.
// frameSteps is the script of a test that walks through animation frames.
// steps(run) keeps the document waiting for its screenshot until the async
// function run is done; in it, "await nextFrame()" continues among the next
// animation frame's callbacks, before that frame's lifecycle update, and
// "await nextTask()" in a task of its own, after the frame in progress.
const frameSteps = `
	function nextFrame() { return new Promise(function (resolve) { requestAnimationFrame(resolve); }); }
	function nextTask() { return new Promise(function (resolve) { setTimeout(resolve, 0); }); }
	function steps(run) {
		var root = document.documentElement;
		root.classList.add("reftest-wait");
		run().catch(function (e) {
			document.body.setAttribute("data-steps-error", String(e));
		}).then(function () { root.classList.remove("reftest-wait"); });
	}
`

// failOnStepsError fails the test when the function a script gave to steps
// threw.
func failOnStepsError(t *testing.T, doc *html.Document) {
	t.Helper()
	if body := findElement(doc.Root, "body"); body != nil && body.Attributes["data-steps-error"] != "" {
		t.Fatalf("steps: %s", body.Attributes["data-steps-error"])
	}
}

// bodyAttrFloat is the number the script left in <body>'s attribute name.
func bodyAttrFloat(t *testing.T, doc *html.Document, name string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(bodyAttr(t, doc, name), 64)
	if err != nil {
		t.Fatalf("%s = %q, want a number", name, bodyAttr(t, doc, name))
	}
	return v
}

// A timer's callback is a task of its own: it runs after the task that set
// it, and a requestAnimationFrame callback runs in a later frame still.
func TestTimerAndFrameCallbacksRunAfterTheCurrentTask(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, ``, ``, `
		var log = [];
		function record() { document.body.setAttribute("data-log", log.join(",")); }
		requestAnimationFrame(function () { log.push("frame"); record(); });
		setTimeout(function () { log.push("timeout"); record(); }, 0);
		Promise.resolve().then(function () { log.push("microtask"); record(); });
		log.push("script");
		record();
	`, `log.push("second script"); record();`)
	if got, want := bodyAttr(t, doc, "data-log"), "script,microtask,second script,timeout,frame"; got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// Timers fire in the order of their due times, equal times in the order they
// were set; clearTimeout removes one; a timer's arguments reach its callback
// (DOMTimer::setTimeout, DOMTimerCoordinator).
func TestTimersFireInDueOrder(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var log = [];
		function note(what) { log.push(what); document.body.setAttribute("data-log", log.join(",")); }
		setTimeout(function () { note("30"); takeScreenshot(); }, 30);
		setTimeout(note, 20, "20a");
		var cancelled = setTimeout(note, 15, "cancelled");
		setTimeout(note, 20, "20b");
		setTimeout(note, 10, "10");
		setTimeout("note('code')", 5);
		clearTimeout(cancelled);
	`)
	if got, want := bodyAttr(t, doc, "data-log"), "code,10,20a,20b,30"; got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// setInterval repeats until clearInterval, one interval apart, and the
// document timeline's time follows the timers: outside a frame it reads the
// time of the latest frame there would have been
// (AnimationClock::CurrentTime, core/animation/animation_clock.cc:55-88).
func TestIntervalRepeatsAndTimePasses(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var times = [];
		var id = setInterval(function () {
			times.push(document.timeline.currentTime);
			if (times.length === 3) {
				clearInterval(id);
				document.body.setAttribute("data-first", String(times[0]));
				document.body.setAttribute("data-third", String(times[2]));
				setTimeout(takeScreenshot, 100);
			}
		}, 100);
		setTimeout(function () { document.body.setAttribute("data-count", String(times.length)); }, 450);
	`)
	// 100 ms is frame 6 and 300 ms frame 18; a frame's time is a whole
	// number of nanoseconds, so compare with a tolerance.
	if got := bodyAttrFloat(t, doc, "data-first"); math.Abs(got-frameMs(6)) > 0.001 {
		t.Errorf("timeline time in the first callback = %v ms, want %v", got, frameMs(6))
	}
	if got := bodyAttrFloat(t, doc, "data-third"); math.Abs(got-frameMs(18)) > 0.001 {
		t.Errorf("timeline time in the third callback = %v ms, want %v", got, frameMs(18))
	}
	if got := bodyAttr(t, doc, "data-count"); got != "" {
		t.Errorf("a timer due after the screenshot ran (count %s)", got)
	}
}

// A nested timer is clamped to 4 ms once its nesting level passes the
// limit (DOMTimer::DOMTimer step 11, kMinimumInterval,
// core/scheduler/dom_timer.cc:56-62, :325-328): of fifteen chained
// zero-delay timers the first six fire at time 0 and the other nine 4 ms
// apart, the last at 36 ms.
func TestNestedTimersAreClamped(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var fired = 0;
		(function next() {
			if (fired === 15) {
				document.body.setAttribute("data-time", String(document.timeline.currentTime));
				requestAnimationFrame(function (time) {
					document.body.setAttribute("data-next-frame", String(time));
					takeScreenshot();
				});
				return;
			}
			fired++;
			setTimeout(next, 0);
		})();
	`)
	// 36 ms is after frame 2 (33.3 ms) and before frame 3 (50 ms).
	if got := bodyAttrFloat(t, doc, "data-time"); math.Abs(got-frameMs(2)) > 0.001 {
		t.Errorf("timeline time after fifteen nested timers = %v ms, want %v", got, frameMs(2))
	}
	if got := bodyAttrFloat(t, doc, "data-next-frame"); math.Abs(got-frameMs(3)) > 0.001 {
		t.Errorf("the frame after them = %v ms, want %v", got, frameMs(3))
	}
}

// A CSS animation moves on while script waits for a timer: frames keep
// coming while an animation plays.
func TestAnimationTimePassesWhileATimerWaits(t *testing.T) {
	doc, _ := runLayoutScripts(t, `<style>
		@keyframes move { from { margin-left: 0px; } to { margin-left: 100px; } }
		#a { animation: move 2s linear; }
	</style>`, waiting, `<div id="a">x</div>`, `
		setTimeout(function () {
			document.body.setAttribute("data-time", String(document.getElementById("a").getAnimations()[0].currentTime));
			takeScreenshot();
		}, 500);
	`)
	// The animation started in frame 0 and the last frame before 500 ms is
	// frame 29 or 30 (500 ms is frame 30 to within a nanosecond).
	if got := bodyAttrFloat(t, doc, "data-time"); got < frameMs(29)-0.001 || got > 500.001 {
		t.Errorf("animation currentTime after a 500 ms timer = %v ms, want about 500", got)
	}
}

// PR #600 round 2, finding 1: script that polls with requestAnimationFrame
// for something a later task sets sees it in its next frame.
func TestFramePollSeesALaterTask(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var loaded = false, polls = 0;
		window.onload = function () { loaded = true; };
		(function poll() {
			polls++;
			document.body.setAttribute("data-polls", String(polls));
			if (loaded) {
				document.documentElement.classList.remove("reftest-wait");
			} else {
				requestAnimationFrame(poll);
			}
		})();
	`)
	if got := bodyAttr(t, doc, "data-polls"); got != "2" {
		t.Errorf("poll ran %s times, want 2 (once before load, once in the next frame)", got)
	}
	if root := documentElement(doc.Root); root.Attributes["class"] != "" {
		t.Errorf("the document still waits: class=%q", root.Attributes["class"])
	}
}

// PR #600 round 2, finding 2: the same poll written with promises. The
// guard keeps the loop finite where frames run inside the microtask
// checkpoint.
func TestAwaitedFramePollSeesALaterTask(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var loaded = false;
		window.onload = function () { loaded = true; };
		(async function () {
			var frames = 0;
			while (!loaded && frames < 2000) {
				await new Promise(function (resolve) { requestAnimationFrame(resolve); });
				frames++;
			}
			document.body.setAttribute("data-frames", String(frames));
			takeScreenshot();
		})();
	`)
	if got := bodyAttr(t, doc, "data-frames"); got != "1" {
		t.Errorf("waited %s frames for load, want 1", got)
	}
}

// PR #600 round 2, finding 3: an engine that runs a second document starts
// it with nothing left of the first: no frame callback, no timer.
func TestExecuteStartsWithNothingOfThePreviousDocument(t *testing.T) {
	eng := New()
	run := func(markup string, scripts ...string) *html.Document {
		doc := parseHTML(t, markup)
		setTestLayout(eng, doc)
		doc.Scripts = append(doc.Scripts, scripts...)
		if err := eng.Execute(doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	// The first document never stops waiting: its frame callback and its
	// interval are still registered when its ten seconds are over.
	run(`<html class="reftest-wait">`+transitionTestCSS+`<body><div id="t">x</div></body></html>`, `
		var t = document.getElementById("t");
		t.addEventListener("transitionend", function () {
			(function loop() {
				document.body.setAttribute("data-frame-of-first", "ran");
				requestAnimationFrame(loop);
			})();
			setInterval(function () { document.body.setAttribute("data-timer-of-first", "ran"); }, 50);
		});
		t.offsetTop;
		t.className = "on";
	`)
	second := run(`<html class="reftest-wait"><body></body></html>`, `
		requestAnimationFrame(function () {
			setTimeout(takeScreenshot, 200);
		});
	`)
	for _, name := range []string{"data-frame-of-first", "data-timer-of-first"} {
		if got := bodyAttr(t, second, name); got != "" {
			t.Errorf("%s: a callback of the first document ran in the second", name)
		}
	}
}

// wptrunner waits for the load event and two animation frames, then
// dispatches TestRendered if the root element has `reftest-wait`
// (test-wait.js: wait_load → wait_paints → screenshot_if_ready).
func TestTestRenderedFollowsTwoFramesAfterLoad(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var log = [];
		window.addEventListener("load", function () { log.push("load@" + document.timeline.currentTime); });
		requestAnimationFrame(function () { log.push("frame"); });
		document.addEventListener("TestRendered", function () {
			log.push("TestRendered");
			document.body.setAttribute("data-log", log.join(","));
			document.body.setAttribute("data-time", String(document.timeline.currentTime));
			takeScreenshot();
		});
	`)
	if got, want := bodyAttr(t, doc, "data-log"), "load@0,frame,TestRendered"; got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
	if got := bodyAttrFloat(t, doc, "data-time"); math.Abs(got-frameMs(2)) > 0.001 {
		t.Errorf("TestRendered at %v ms, want frame 2 (%v)", got, frameMs(2))
	}
}

// Once `reftest-wait` is gone wptrunner waits two more frames and takes the
// screenshot (test-wait.js: the MutationObserver calls wait_paints). What
// those frames and the time up to them run is in the picture; what is due
// later is not.
func TestScreenshotTwoFramesAfterReftestWaitIsRemoved(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var log = [];
		function note(what) { log.push(what); document.body.setAttribute("data-log", log.join(",")); }
		document.addEventListener("TestRendered", function () {
			requestAnimationFrame(function () {
				note("frame 1");
				requestAnimationFrame(function () {
					note("frame 2");
					requestAnimationFrame(function () { note("frame 3"); });
				});
			});
			setTimeout(note, 20, "20 ms");
			setTimeout(note, 100, "100 ms");
			takeScreenshot();
		});
	`)
	if got, want := bodyAttr(t, doc, "data-log"), "frame 1,20 ms,frame 2"; got != want {
		t.Errorf("ran = %q, want %q", got, want)
	}
}

// A document that never waits is done two frames after its load event.
func TestScreenshotTwoFramesAfterLoad(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, ``, ``, `
		var log = [];
		function note(what) { log.push(what); document.body.setAttribute("data-log", log.join(",")); }
		window.addEventListener("load", function () {
			requestAnimationFrame(function () {
				note("frame 1");
				requestAnimationFrame(function () {
					note("frame 2");
					requestAnimationFrame(function () { note("frame 3"); });
				});
			});
			setTimeout(note, 0, "0 ms");
			setTimeout(note, 1000, "1000 ms");
		});
	`)
	if got, want := bodyAttr(t, doc, "data-log"), "0 ms,frame 1,frame 2"; got != want {
		t.Errorf("ran = %q, want %q", got, want)
	}
}

// LOU-1082: a CSS animation dispatches animationstart, animationiteration
// and animationend as its effect changes phase and iteration
// (CSSAnimations::AnimationEventDelegate::OnEventCondition,
// core/animation/css/css_animations.cc:3510-3583 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), each with the animation's name
// and the elapsed time (AnimationEvent, core/events/animation_event.idl).
func TestCSSAnimationEvents(t *testing.T) {
	doc, _ := runLayoutScripts(t, `<style>
		@keyframes move { from { margin-left: 0px; } to { margin-left: 100px; } }
		#a { animation: move 100ms linear 2; }
	</style>`, waiting, `<div id="a">x</div>`, `
		var log = [];
		function note(e) {
			log.push(e.type + " " + e.animationName + " " + e.elapsedTime + (e.target.id === "a" ? "" : " wrong target"));
			document.body.setAttribute("data-log", log.join(","));
		}
		// The events bubble: the document hears them.
		document.addEventListener("animationstart", note);
		document.addEventListener("animationiteration", note);
		document.addEventListener("animationend", function (e) { note(e); takeScreenshot(); });
	`)
	want := "animationstart move 0,animationiteration move 0.1,animationend move 0.2"
	if got := bodyAttr(t, doc, "data-log"); got != want {
		t.Errorf("events = %q, want %q", got, want)
	}
}

// An animation that style removes while it plays is cancelled:
// animationcancel, with the time it had run (OnEventCondition: "not idle and
// not after --> idle").
func TestCSSAnimationCancelEvent(t *testing.T) {
	doc, _ := runLayoutScripts(t, `<style>
		@keyframes move { from { margin-left: 0px; } to { margin-left: 100px; } }
		#a { animation: move 10s linear; }
		#a.off { animation: none; }
	</style>`, waiting, `<div id="a">x</div>`, `
		var a = document.getElementById("a");
		a.addEventListener("animationcancel", function (e) {
			document.body.setAttribute("data-cancel", e.animationName + " " + e.elapsedTime);
			takeScreenshot();
		});
		a.addEventListener("animationend", function () { document.body.setAttribute("data-end", "fired"); });
		setTimeout(function () { a.className = "off"; }, 1000);
	`)
	// The timer's style change takes effect in the next frame's style
	// update, as a style change schedules a frame in Blink: frame 61, since
	// 1000 ms is just after frame 60.
	var name string
	var elapsed float64
	if got := bodyAttr(t, doc, "data-cancel"); got == "" {
		t.Fatal("no animationcancel")
	} else if n, _ := fmt.Sscan(got, &name, &elapsed); n != 2 || name != "move" || math.Abs(elapsed-frameMs(61)/1000) > 1e-6 {
		t.Errorf("animationcancel = %q, want move and %v s (frame 61)", got, frameMs(61)/1000)
	}
	if got := bodyAttr(t, doc, "data-end"); got != "" {
		t.Error("a cancelled animation dispatched animationend")
	}
}

// A task posted from an animation frame, here the load event of an image a
// frame callback starts loading, runs after that frame: the frame was not
// part of a task that could run it.
func TestTaskPostedInAFrameRunsAfterIt(t *testing.T) {
	got := runImageScript(t, New(), fmt.Sprintf(`
		document.documentElement.classList.add("reftest-wait");
		requestAnimationFrame(function () {
			var img = new Image();
			img.onload = function () {
				log("load");
				document.documentElement.classList.remove("reftest-wait");
			};
			img.src = %q;
			log("frame");
		});
	`, pngDataURL(t, 3, 2)))
	if want := "frame;load;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// PR #607 review 1: an uncaught exception is reported and the event loop
// goes on (HTML "report an exception"). The scripts after the one that
// threw still run, and so do the timers and frame callbacks the page had
// registered; Execute returns the first error once the page is done.
func TestUncaughtExceptionDoesNotStopTheEventLoop(t *testing.T) {
	for _, tc := range []struct {
		name    string
		scripts []string
		wantErr string
	}{
		{"a script", []string{
			`setTimeout(function () { document.body.setAttribute("data-timer", "ran"); }, 0);
			 requestAnimationFrame(function () { document.body.setAttribute("data-frame", "ran"); });`,
			`undefinedFunction();`,
			`document.body.setAttribute("data-later", "ran");`,
		}, "script 1"},
		{"window.onload", []string{
			`onload = function () {
				setTimeout(function () { document.body.setAttribute("data-timer", "ran"); }, 0);
				requestAnimationFrame(function () { document.body.setAttribute("data-frame", "ran"); });
				document.body.setAttribute("data-later", "ran");
				throw new Error("in onload");
			};`,
		}, "onload"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := parseHTML(t, `<html><body></body></html>`)
			doc.Scripts = append(doc.Scripts, tc.scripts...)
			err := New().Execute(doc)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Execute error = %v, want one naming %q", err, tc.wantErr)
			}
			for _, name := range []string{"data-timer", "data-frame", "data-later"} {
				if got := bodyAttr(t, doc, name); got != "ran" {
					t.Errorf("%s = %q, want \"ran\"", name, got)
				}
			}
		})
	}
}

// PR #607 review 2: an animation style removes before any frame sampled it
// dispatches no event. Its event delegate starts in the idle phase
// (CSSAnimations::AnimationEventDelegate's previous_phase = Timing::kPhaseNone,
// core/animation/css/css_animations.h:501-509 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the cancellation is no phase
// change.
func TestAnimationRemovedBeforeItsFirstFrameDispatchesNoEvent(t *testing.T) {
	doc, _ := runAnimationScript(t, `<div id="c"></div>`, `
		var c = document.getElementById("c");
		var log = [];
		["animationstart", "animationiteration", "animationend", "animationcancel"].forEach(function (type) {
			c.addEventListener(type, function (e) { log.push(e.type + "@" + e.elapsedTime); });
		});
		c.className = "go";
		document.getAnimations();
		c.className = "";
		document.getAnimations();
		requestAnimationFrame(function () {
			requestAnimationFrame(function () {
				document.body.setAttribute("data-log", "[" + log.join(",") + "]");
			});
		});
	`)
	if got := bodyAttr(t, doc, "data-log"); got != "[]" {
		t.Errorf("events = %q, want none", got)
	}
}

// PR #607 review 3: the timeout of setTimeout is a WebIDL long
// (`optional long timeout = 0`; DOMTimer::setTimeout takes an int,
// core/scheduler/dom_timer.cc:170-174 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which is ECMAScript ToInt32: a
// fraction is truncated, NaN and the infinities are 0, and a value beyond 32
// bits wraps. 2^31 wraps to a negative number, which is 0; 2^32 + 5000 to
// 5000; the double 1e30 is a multiple of 2^32, so it is 0 too (`1e30 | 0`).
// performance.now() is the loop's time (review 5).
func TestTimerDelayIsAWebIDLLong(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var log = [];
		function note(what) { log.push(what); document.body.setAttribute("data-log", log.join(",")); }
		setTimeout(note, 4294967296 + 5000, "2^32+5000");
		setTimeout(note, 1e30, "1e30");
		setTimeout(note, 2147483648, "2^31");
		setTimeout(note, Infinity, "Infinity");
		setTimeout(function () { note("1.9@" + performance.now()); }, 1.9);
		setTimeout(note, -5, "-5");
		setTimeout(note, NaN, "NaN");
		setTimeout(function () { note("'7'@" + performance.now()); takeScreenshot(); }, "7");
	`)
	if got, want := bodyAttr(t, doc, "data-log"), "1e30,2^31,Infinity,-5,NaN,1.9@1,'7'@7"; got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// PR #607 review 4: the first timer of a chain that gets the 4 ms minimum is
// the seventh. A timer set outside a timer has nesting level 1 (the level of
// the timer that is firing, 0, incremented), each timer a timer sets one
// more, and the clamp applies above kSpecCompliantMaxTimerNestingLevel = 6
// (core/scheduler/dom_timer.cc:56-62, :301, :311-314, :323-328 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTimerNestingClampStartsAtTheSeventhTimer(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var times = [];
		function chain(n) {
			setTimeout(function () {
				times.push(performance.now());
				if (n > 1) return chain(n - 1);
				document.body.setAttribute("data-times", times.join(","));
				takeScreenshot();
			}, 0);
		}
		chain(9);
	`)
	if got, want := bodyAttr(t, doc, "data-times"), "0,0,0,0,0,0,4,8,12"; got != want {
		t.Errorf("times = %q, want %q", got, want)
	}
}

// PR #607 review 5: the clocks script reads follow the event loop's time:
// Date.now(), new Date() and performance.now() advance with a timer's delay,
// not with the wall clock, and a frame callback's timestamp is
// performance.now(). Date keeps the rest of its behaviour.
func TestScriptClocksFollowTheEventLoopsTime(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var date0 = Date.now(), perf0 = performance.now(), new0 = new Date().getTime();
		setTimeout(function () {
			document.body.setAttribute("data-elapsed",
				[Date.now() - date0, performance.now() - perf0, new Date().getTime() - new0].join(","));
			document.body.setAttribute("data-date", [
				new Date(2020, 0, 2).getFullYear(), typeof Date(), new Date() instanceof Date,
				Date.UTC(1970, 0, 1), new Date(5).getTime(), Date.prototype.constructor === Date,
				Math.abs(performance.timeOrigin + performance.now() - Date.now()) < 1
			].join(","));
			requestAnimationFrame(function (time) {
				document.body.setAttribute("data-frame", String(time === performance.now()));
				takeScreenshot();
			});
		}, 250);
	`)
	if got, want := bodyAttr(t, doc, "data-elapsed"), "250,250,250"; got != want {
		t.Errorf("elapsed (Date.now, performance.now, new Date) = %q, want %q", got, want)
	}
	if got, want := bodyAttr(t, doc, "data-date"), "2020,string,true,0,5,true,true"; got != want {
		t.Errorf("Date behaviour = %q, want %q", got, want)
	}
	if got := bodyAttr(t, doc, "data-frame"); got != "true" {
		t.Errorf("frame timestamp === performance.now(): %q, want true", got)
	}
}

// PR #607 review 6: a second Execute for the same document goes on from the
// document's time: its frames come after the first run's.
func TestSecondExecuteContinuesTheDocumentsTime(t *testing.T) {
	doc := parseHTML(t, `<html><body></body></html>`)
	doc.Scripts = append(doc.Scripts, `
		requestAnimationFrame(function (first) {
			requestAnimationFrame(function (second) {
				document.body.setAttribute("data-times", first + " " + second);
			});
		});
	`)
	eng := New()
	for run, want := range [][2]float64{{frameMs(1), frameMs(2)}, {frameMs(3), frameMs(4)}} {
		if err := eng.Execute(doc); err != nil {
			t.Fatal(err)
		}
		var first, second float64
		if _, err := fmt.Sscan(bodyAttr(t, doc, "data-times"), &first, &second); err != nil {
			t.Fatalf("run %d: data-times = %q: %v", run, bodyAttr(t, doc, "data-times"), err)
		}
		if math.Abs(first-want[0]) > 1e-6 || math.Abs(second-want[1]) > 1e-6 {
			t.Errorf("run %d: frame times = %v, %v, want %v, %v", run, first, second, want[0], want[1])
		}
	}
}

// PR #607 review 7: timers stay in due order through clearing and through an
// interval's rescheduling, whatever the order they were set in.
func TestTimersKeepDueOrderThroughClearAndReschedule(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, waiting, ``, `
		var log = [];
		function note(what) { log.push(what + "@" + performance.now()); }
		var ids = [];
		[9, 3, 7, 1, 5, 8, 2, 6, 4].forEach(function (ms) { ids[ms] = setTimeout(note, ms, "t" + ms); });
		var ticks = 0;
		var interval = setInterval(function () {
			note("i");
			if (++ticks === 3) clearInterval(interval);
		}, 3);
		clearTimeout(ids[7]);
		clearTimeout(ids[1]);
		setTimeout(function () {
			document.body.setAttribute("data-log", log.join(","));
			takeScreenshot();
		}, 10);
	`)
	want := "t2@2,t3@3,i@3,t4@4,t5@5,t6@6,i@6,t8@8,t9@9,i@9"
	if got := bodyAttr(t, doc, "data-log"); got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// executeWithin runs eng.Execute(doc) and fails the test if it has not
// returned after limit of wall-clock time.
func executeWithin(t *testing.T, eng *Engine, doc *html.Document, limit time.Duration) error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("Execute panicked: %v", r)
			}
		}()
		done <- eng.Execute(doc)
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		t.Fatalf("Execute has not returned after %v", limit)
		return nil
	}
}

// LOU-1084: a task that does not return is stopped when it has used its
// wall-clock budget, and reported. The clocks script reads do not move inside
// a task, so a script that waits for one spins forever; so does any endless
// loop, and a regular expression that backtracks for longer than anyone waits
// (LOU-1588). The page is given up: no later task runs.
func TestTaskThatDoesNotReturnIsStoppedAndReported(t *testing.T) {
	const spin = `var start = Date.now(); while (Date.now() - start < 20) {}`
	const backtrack = `try { %s.test("a".repeat(60) + "b"); } catch (e) { document.body.setAttribute("data-later", "caught"); }`
	for _, tc := range []struct {
		name    string
		scripts []string
	}{
		{"a script", []string{spin}},
		{"a timer", []string{`setTimeout(function () { ` + spin + ` }, 0);`}},
		{"a frame callback", []string{`requestAnimationFrame(function () { ` + spin + ` });`}},
		{"a load listener", []string{`addEventListener("load", function () { ` + spin + ` });`}},
		{"microtasks", []string{`(function again() { Promise.resolve().then(again); })();`}},
		{"microtasks that run no script", []string{`var p = {}; p.then = Promise.resolve.bind(Promise, p); Promise.resolve(p);`}},
		{"a regular expression", []string{fmt.Sprintf(backtrack, `/(a+)+$/`)}},
		{"a regular expression with a back reference", []string{fmt.Sprintf(backtrack, `/(a+)+\1$/`)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := parseHTML(t, `<html class="reftest-wait"><body></body></html>`)
			doc.Scripts = append(doc.Scripts, tc.scripts...)
			doc.Scripts = append(doc.Scripts, `setTimeout(function () { document.body.setAttribute("data-later", "ran"); }, 100);`)
			eng := New()
			eng.taskBudget = 50 * time.Millisecond
			err := executeWithin(t, eng, doc, 5*time.Second)
			if err == nil || !strings.Contains(err.Error(), "did not return") {
				t.Errorf("Execute error = %v, want one saying the task did not return", err)
			}
			if got := bodyAttr(t, doc, "data-later"); got != "" {
				t.Errorf("a task ran after the page was given up (data-later = %q)", got)
			}
		})
	}
}

// LOU-1084: a task that returns within its budget is not disturbed, and the
// engine runs the next document as usual after one that was given up.
func TestTaskBudgetLeavesOtherTasksAlone(t *testing.T) {
	eng := New()
	eng.taskBudget = 50 * time.Millisecond
	spinning := parseHTML(t, `<html><body></body></html>`)
	spinning.Scripts = append(spinning.Scripts, `while (true) {}`)
	if err := executeWithin(t, eng, spinning, 5*time.Second); err == nil {
		t.Fatal("the endless loop was not reported")
	}
	// The healthy document gets a budget no stall of the machine uses up.
	eng.taskBudget = time.Minute
	doc := parseHTML(t, `<html class="reftest-wait"><body></body></html>`)
	doc.Scripts = append(doc.Scripts, `
		var sum = 0;
		for (var i = 0; i < 1000; i++) sum += i;
		setTimeout(function () {
			document.body.setAttribute("data-sum", String(sum));
			takeScreenshot();
		}, 5000);
	`)
	if err := executeWithin(t, eng, doc, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if got := bodyAttr(t, doc, "data-sum"); got != "499500" {
		t.Errorf("data-sum = %q, want 499500", got)
	}
}

// LOU-1084: an uncaught exception in a timer or a frame callback is reported
// like one in a script: Execute returns the first.
func TestUncaughtExceptionInTimerOrFrameCallbackIsReported(t *testing.T) {
	for name, script := range map[string]string{
		"timer":          `setTimeout(function () { throw new Error("in the callback"); }, 0);`,
		"frame callback": `requestAnimationFrame(function () { throw new Error("in the callback"); });`,
	} {
		t.Run(name, func(t *testing.T) {
			doc := parseHTML(t, `<html><body></body></html>`)
			doc.Scripts = append(doc.Scripts, script)
			if err := New().Execute(doc); err == nil || !strings.Contains(err.Error(), "in the callback") {
				t.Errorf("Execute error = %v, want the callback's exception", err)
			}
		})
	}
}

// LOU-1084: a document has one time origin. A second Execute goes on from
// the document's time (PR #607), so Date.now() must not fall back to the
// wall clock of the second run: virtual time ran ahead of it in the first.
func TestSecondExecuteKeepsTheTimeOrigin(t *testing.T) {
	doc := parseHTML(t, `<html><body></body></html>`)
	doc.Scripts = append(doc.Scripts, `
		document.documentElement.classList.add("reftest-wait");
		var runs = document.body.getAttribute("data-runs") || "";
		runs += performance.timeOrigin + " " + Date.now() + " ";
		setTimeout(function () {
			document.body.setAttribute("data-runs", runs + Date.now() + " ");
			takeScreenshot();
		}, 5000);
	`)
	eng := New()
	for run := 0; run < 2; run++ {
		if err := eng.Execute(doc); err != nil {
			t.Fatal(err)
		}
	}
	var origin1, start1, end1, origin2, start2, end2 float64
	if _, err := fmt.Sscan(bodyAttr(t, doc, "data-runs"), &origin1, &start1, &end1, &origin2, &start2, &end2); err != nil {
		t.Fatalf("data-runs = %q: %v", bodyAttr(t, doc, "data-runs"), err)
	}
	if origin2 != origin1 {
		t.Errorf("performance.timeOrigin changed between runs: %v, then %v", origin1, origin2)
	}
	if end1-start1 != 5000 || end2-start2 != 5000 {
		t.Errorf("a 5 s timer took %v and %v ms of Date.now()", end1-start1, end2-start2)
	}
	if start2 < end1 {
		t.Errorf("Date.now() went back from %v to %v at the second run", end1, start2)
	}
}

// LOU-1084: the Date script sees has the shape of the built-in constructor
// (https://tc39.es/ecma262/#sec-properties-of-the-date-constructor): length
// 7, name "Date", non-enumerable now / parse / UTC, and a prototype that is
// not writable, enumerable or configurable.
func TestDateConstructorHasTheBuiltInsShape(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, ``, ``, `
		function flags(name) {
			var d = Object.getOwnPropertyDescriptor(Date, name);
			return name + ":" + (d.writable ? "w" : "-") + (d.enumerable ? "e" : "-") + (d.configurable ? "c" : "-");
		}
		document.body.setAttribute("data-shape", [
			Date.length, Date.name, "[" + Object.keys(Date).join(" ") + "]",
			flags("now"), flags("parse"), flags("UTC"), flags("prototype"), flags("length"), flags("name"),
			typeof Date.now(), Date.parse("1970-01-01T00:00:01Z"), Date.prototype.constructor === Date
		].join(","));
	`)
	want := "7,Date,[],now:w-c,parse:w-c,UTC:w-c,prototype:---,length:--c,name:--c,number,1000,true"
	if got := bodyAttr(t, doc, "data-shape"); got != want {
		t.Errorf("Date = %q, want %q", got, want)
	}
}

// LOU-1084: DOMContentLoaded is dispatched at the document when the parser
// is done, after the last script and before the load event; it bubbles, so
// a window listener hears it too. Blink dispatches it synchronously from
// Document::FinishedParsing (core/dom/document.cc:7921-7940 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), before any timer a script set.
func TestDOMContentLoadedFollowsTheScripts(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, ``, ``, `
		var log = [];
		function note(what) { log.push(what); document.body.setAttribute("data-log", log.join(",")); }
		document.addEventListener("DOMContentLoaded", function (e) {
			note("document " + e.type + " " + e.bubbles + " " + (e.target === document));
		});
		window.addEventListener("DOMContentLoaded", function () { note("window"); });
		window.addEventListener("load", function () { note("load"); });
		setTimeout(function () { note("timeout"); }, 0);
		note("script 1");
	`, `note("script 2");`)
	want := "script 1,script 2,document DOMContentLoaded true true,window,timeout,load"
	if got := bodyAttr(t, doc, "data-log"); got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// PR #609 review, finding 1: once a task has used up its budget the page
// stays given up. goja clears its interrupt when the interrupted call
// returns, so a second endless callback of the same task used to spin for
// ever, and script that came later in the task still ran.
func TestPageGivenUpStaysGivenUp(t *testing.T) {
	const forever = `function () { while (true) {} }`
	const later = `function () { document.body.setAttribute("data-later", "ran"); }`
	for _, tc := range []struct {
		name   string
		body   string
		script string
	}{
		{"two load listeners", `<body>`, `addEventListener("load", ` + forever + `); addEventListener("load", ` + forever + `);`},
		{"two frame callbacks", `<body>`, `requestAnimationFrame(` + forever + `); requestAnimationFrame(` + forever + `);`},
		{"onload, body onload and a load listener", `<body onload="while (true) {}">`,
			`window.onload = ` + forever + `; addEventListener("load", ` + forever + `);`},
		{"a listener after the endless one", `<body>`, `addEventListener("load", ` + forever + `); addEventListener("load", ` + later + `);`},
		{"a frame callback after the endless one", `<body>`, `requestAnimationFrame(` + forever + `); requestAnimationFrame(` + later + `);`},
		{"a microtask of the endless task", `<body>`, `addEventListener("load", function () { Promise.resolve().then(` + later + `); while (true) {} });`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := parseHTML(t, `<html class="reftest-wait">`+tc.body+`</body></html>`)
			doc.Scripts = append(doc.Scripts, tc.script)
			eng := New()
			eng.taskBudget = 100 * time.Millisecond
			err := executeWithin(t, eng, doc, 5*time.Second)
			if !errors.Is(err, ErrTaskDidNotReturn) {
				t.Errorf("Execute error = %v, want ErrTaskDidNotReturn", err)
			}
			if got := bodyAttr(t, doc, "data-later"); got != "" {
				t.Errorf("script ran after the page was given up (data-later = %q)", got)
			}
		})
	}
}

// PR #609 review, finding 5: the watchdog's interrupt can land in script that
// was entered through a goja call that panics instead of returning an error
// (a value's toString, a getter). It is the task's error, not a crash.
func TestInterruptInAToStringOrAGetterIsTheTasksError(t *testing.T) {
	for name, script := range map[string]string{
		"timer handler's toString": `setTimeout({ toString: function () { while (true) {} } }, 0);`,
		"onload getter":            `Object.defineProperty(window, "onload", { get: function () { while (true) {} }, configurable: true });`,
	} {
		t.Run(name, func(t *testing.T) {
			doc := parseHTML(t, `<html class="reftest-wait"><body></body></html>`)
			doc.Scripts = append(doc.Scripts, script)
			eng := New()
			eng.taskBudget = 100 * time.Millisecond
			if err := executeWithin(t, eng, doc, 5*time.Second); !errors.Is(err, ErrTaskDidNotReturn) {
				t.Errorf("Execute error = %v, want ErrTaskDidNotReturn", err)
			}
		})
	}
}

// PR #609 review, finding 3: the harness sets the task budget.
func TestSetTaskBudget(t *testing.T) {
	doc := parseHTML(t, `<html><body></body></html>`)
	doc.Scripts = append(doc.Scripts, `while (true) {}`)
	eng := New()
	eng.SetTaskBudget(100 * time.Millisecond)
	if err := executeWithin(t, eng, doc, 5*time.Second); !errors.Is(err, ErrTaskDidNotReturn) {
		t.Errorf("Execute error = %v, want ErrTaskDidNotReturn", err)
	}
}

// PR #609 review, finding 4: the window is a step of its own in an event's
// path, after the document: its capture listeners run first and its other
// listeners last, with the window as currentTarget, and stopPropagation at
// the document keeps the event from it (EventDispatcher::
// DispatchEventAtCapturing, ::DispatchEventAtBubbling,
// core/dom/events/event_dispatcher.cc:296-308, :371-374;
// WindowEventContext::HandleLocalEvents, core/dom/events/
// window_event_context.cc:60-73 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The load event is dispatched at the window with the document as its
// target, and no document listener sees it (LocalDOMWindow::DispatchLoadEvent,
// core/frame/local_dom_window.cc:2308-2320; WindowEventContext's
// constructor, window_event_context.cc:39-58).
func TestWindowIsAStepOfTheEventPath(t *testing.T) {
	const prelude = `
		var log = [];
		function note(what) { log.push(what); document.body.setAttribute("data-log", log.join(",")); }
		function where(e) { return e.currentTarget === window ? "window" : e.currentTarget === document ? "document" : "other"; }
	`
	for _, tc := range []struct {
		name   string
		script string
		want   string
	}{
		{"order and currentTarget", `
			function both(e) { note("both@" + where(e)); }
			addEventListener("DOMContentLoaded", function (e) { note("bubble@" + where(e) + " " + e.eventPhase); });
			addEventListener("DOMContentLoaded", both);
			document.addEventListener("DOMContentLoaded", function (e) { note("target@" + where(e) + " " + e.eventPhase); });
			document.addEventListener("DOMContentLoaded", both);
			addEventListener("DOMContentLoaded", function (e) { note("capture@" + where(e) + " " + e.eventPhase); }, true);
		`, "capture@window 1,target@document 2,both@document,bubble@window 3,both@window"},
		{"stopPropagation at the document", `
			addEventListener("DOMContentLoaded", function () { note("window"); });
			document.addEventListener("DOMContentLoaded", function (e) { note("document"); e.stopPropagation(); });
		`, "document"},
		{"stopPropagation at the window's capture", `
			addEventListener("DOMContentLoaded", function (e) { note("capture"); e.stopPropagation(); }, true);
			document.addEventListener("DOMContentLoaded", function () { note("document"); });
		`, "capture"},
		{"load", `
			document.addEventListener("load", function () { note("document listener"); });
			addEventListener("load", function (e) { note("load@" + where(e) + " target " + (e.target === document)); });
		`, "load@window target true"},
		{"removeEventListener is per target", `
			function f(e) { note("f@" + where(e)); }
			addEventListener("DOMContentLoaded", f);
			document.addEventListener("DOMContentLoaded", f);
			removeEventListener("DOMContentLoaded", f);
		`, "f@document"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, _ := runLayoutScripts(t, ``, ``, ``, prelude+tc.script)
			if got := bodyAttr(t, doc, "data-log"); got != tc.want {
				t.Errorf("log = %q, want %q", got, tc.want)
			}
		})
	}
	// An element's bubbling event reaches the window too: TestRendered, at
	// the root of a document that waits.
	t.Run("an element's event reaches the window", func(t *testing.T) {
		doc, _ := runLayoutScripts(t, ``, waiting, ``, prelude+`
			addEventListener("TestRendered", function (e) {
				note("TestRendered@" + where(e) + " " + (e.target === document.documentElement));
				document.documentElement.classList.remove("reftest-wait");
			});
		`)
		if got, want := bodyAttr(t, doc, "data-log"), "TestRendered@window true"; got != want {
			t.Errorf("log = %q, want %q", got, want)
		}
	})
}

// PR #609 review, finding 7: document.readyState is "loading" while the
// scripts run, "interactive" once the parser is done and "complete" before
// the load event, with a readystatechange event at the document at each
// change (Document::SetReadyState, core/dom/document.cc:1815-1854;
// kInteractive at the end of parsing, HTMLDocumentParser::
// PrepareToStopParsing, core/html/parser/html_document_parser.cc:550-552;
// kComplete before the load event, Document::CheckCompletedInternal,
// document.cc:4374-4375 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDocumentReadyState(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, ``, ``, `
		var log = [];
		function note(what) { log.push(what + ":" + document.readyState); document.body.setAttribute("data-log", log.join(",")); }
		document.addEventListener("readystatechange", function (e) { note("change " + e.bubbles); });
		document.addEventListener("DOMContentLoaded", function () { note("DOMContentLoaded"); });
		addEventListener("load", function () { note("load"); });
		setTimeout(function () { note("timeout"); }, 0);
		note("script 1");
	`, `note("script 2");`)
	want := "script 1:loading,script 2:loading,change false:interactive,DOMContentLoaded:interactive,timeout:interactive,change false:complete,load:complete"
	if got := bodyAttr(t, doc, "data-log"); got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// The idiom that decides between waiting for DOMContentLoaded and running at
// once takes the waiting branch while the document loads, and runs once.
func TestReadyStateIdiomWaitsForDOMContentLoaded(t *testing.T) {
	doc, _ := runLayoutScripts(t, ``, ``, ``, `
		var runs = 0;
		function init() { runs++; document.body.setAttribute("data-init", runs + " " + document.readyState); }
		if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init); else init();
	`)
	if got := bodyAttr(t, doc, "data-init"); got != "1 interactive" {
		t.Errorf("data-init = %q, want %q", got, "1 interactive")
	}
}

// An exception thrown in script that was entered through a goja call with no
// error result (a timer handler's toString, the onload getter), or the stack
// overflow of calls without end there, is the task's error, like the
// watchdog's interrupt there: reported, and the page goes on.
func TestExceptionInAToStringOrAGetterIsTheTasksError(t *testing.T) {
	for how, isReported := range map[string]func(err error) bool{
		"thrower": func(err error) bool { return err != nil && strings.Contains(err.Error(), "thrown in there") },
		"endless": isStackOverflow,
	} {
		for name, script := range map[string]string{
			"timer handler's toString": `setTimeout({ toString: fail }, 0);`,
			"onload getter":            `Object.defineProperty(window, "onload", { get: fail, configurable: true });`,
			// Read when the parser is done, listener or not (review round 2).
			"document.readyState getter": `Object.defineProperty(document, "readyState", { get: fail, configurable: true });`,
		} {
			t.Run(how+", "+name, func(t *testing.T) {
				doc := parseHTML(t, `<html><body></body></html>`)
				doc.Scripts = append(doc.Scripts, `
					function thrower() { throw new Error("thrown in there"); }
					function endless() { return endless() + 1; }
					var fail = `+how, script, `setTimeout(function () { document.body.setAttribute("data-later", "ran"); }, 10);`)
				if err := executeWithin(t, New(), doc, 5*time.Second); !isReported(err) || strings.Contains(err.Error(), "panicked") {
					t.Errorf("Execute error = %v, want that of the script", err)
				}
				if got := bodyAttr(t, doc, "data-later"); got != "ran" {
					t.Errorf("the page did not go on (data-later = %q)", got)
				}
			})
		}
	}
}

// Script may call as deep as Chrome lets it: V8 stops f near 11,000 calls
// before it has optimised it (Node 25.9), and Chrome 159 near 12,000.
func TestCallsNestAsDeepAsInChrome(t *testing.T) {
	doc := parseHTML(t, `<html><body></body></html>`)
	doc.Scripts = append(doc.Scripts, `
		function f(n) { return n ? f(n - 1) + 1 : 0; }
		Promise.resolve().then(function () { document.body.setAttribute("data-job", "ran"); });
		document.body.setAttribute("data-depth", f(15000));
	`)
	if err := New().Execute(doc); err != nil {
		t.Error(err)
	}
	if depth, job := bodyAttr(t, doc, "data-depth"), bodyAttr(t, doc, "data-job"); depth != "15000" || job != "ran" {
		t.Errorf("depth = %q, job = %q, want 15000 and ran", depth, job)
	}
}

// A frame's animation events and a ready promise's reactions are entries
// into script too: after the first endless one, none of the others runs.
func TestPageGivenUpInAnAnimationFrameStaysGivenUp(t *testing.T) {
	const forever = `function () { while (true) {} }`
	for name, script := range map[string]string{
		"animation events": `
			var target = document.getElementById("target");
			target.addEventListener("animationstart", ` + forever + `);
			document.addEventListener("animationstart", ` + forever + `);
			addEventListener("animationstart", ` + forever + `);`,
		"ready promise reactions": `
			var animation = document.getAnimations()[0];
			animation.ready.then(` + forever + `);
			animation.ready.then(` + forever + `);`,
	} {
		t.Run(name, func(t *testing.T) {
			doc := parseHTML(t, `<html class="reftest-wait"><style>@keyframes fade { to { opacity: 0; } } #target { animation: fade 1s; }</style><body><div id="target"></div></body></html>`)
			eng := New()
			eng.SetTaskBudget(100 * time.Millisecond)
			setTestLayout(eng, doc)
			doc.Scripts = append(doc.Scripts, script)
			if err := executeWithin(t, eng, doc, 5*time.Second); !errors.Is(err, ErrTaskDidNotReturn) {
				t.Errorf("Execute error = %v, want ErrTaskDidNotReturn", err)
			}
		})
	}
}

// PR #609 review round 2: once the page is given up, nothing enters its
// script again — not the next handler of the same task (window.onload after
// a readystatechange listener), and not an accessor the engine reads or
// writes between handlers (window.onload's getter, a setter on the event
// object, document.readyState). goja clears the interrupt when the
// interrupted call returns, so each of them would otherwise run with the
// watchdog spent.
func TestNothingEntersScriptAfterThePageIsGivenUp(t *testing.T) {
	const forever = `function () { while (true) {} }`
	const later = `function () { document.body.setAttribute("data-later", "ran"); }`
	const completeForever = `document.addEventListener("readystatechange", function () { if (document.readyState === "complete") while (true) {} });`
	for _, tc := range []struct {
		name   string
		script string
	}{
		{"window.onload after a readystatechange listener", completeForever + `window.onload = ` + forever + `;`},
		{"window.onload does not run", completeForever + `window.onload = ` + later + `;`},
		{"window.onload's getter", completeForever + `Object.defineProperty(window, "onload", { get: ` + forever + `, configurable: true });`},
		{"a setter on the event object", `addEventListener("load", function (event) {
			Object.defineProperty(event, "currentTarget", { set: ` + forever + `, configurable: true });
			Object.defineProperty(event, "eventPhase", { set: ` + forever + `, configurable: true });
			while (true) {}
		}, true);`},
		{"a setter on a dispatched event's object", `document.addEventListener("DOMContentLoaded", function (event) {
			Object.defineProperty(event, "currentTarget", { set: ` + forever + `, configurable: true });
			Object.defineProperty(event, "eventPhase", { set: ` + forever + `, configurable: true });
			while (true) {}
		});`},
		{"document.readyState's accessor", `Object.defineProperty(document, "readyState", { get: ` + forever + `, set: ` + forever + `, configurable: true }); while (true) {}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := parseHTML(t, `<html class="reftest-wait"><body></body></html>`)
			doc.Scripts = append(doc.Scripts, tc.script)
			eng := New()
			eng.taskBudget = 100 * time.Millisecond
			err := executeWithin(t, eng, doc, 5*time.Second)
			if !errors.Is(err, ErrTaskDidNotReturn) {
				t.Errorf("Execute error = %v, want ErrTaskDidNotReturn", err)
			}
			if got := bodyAttr(t, doc, "data-later"); got != "" {
				t.Errorf("script ran after the page was given up (data-later = %q)", got)
			}
		})
	}
}
