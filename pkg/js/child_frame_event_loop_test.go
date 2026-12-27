package js

import (
	"errors"
	"strings"
	"testing"
	"time"

	"louis14/pkg/html"
)

// executePageWithFrame runs page, whose <iframe id="frame" src="child.html">
// embeds child, in engine (firstLayout), and returns the page's document, the
// frame's and Execute's error.
func executePageWithFrame(t *testing.T, engine *Engine, page, child string) (doc, frame *html.Document, err error) {
	t.Helper()
	doc = parseHTML(t, page)
	first, newEngine := firstLayout(doc, map[string]string{"child.html": child})
	// A script may remove the frame.
	frame = frameDocument(t, doc, "frame")
	_, err = engine.ExecuteWithLayout(doc, first, newEngine)
	return doc, frame, err
}

// waitingPage is a page that waits until ms milliseconds after its load
// (reftest-wait), with child.html in its frame.
func waitingPage(ms string) string {
	return `<!DOCTYPE html><html class="reftest-wait"><body>
<iframe id="frame" src="child.html"></iframe>
<script>setTimeout(() => {
	document.body.setAttribute("data-done", performance.now());
	document.documentElement.classList.remove("reftest-wait");
}, ` + ms + `);</script>`
}

// framePrologue gives a frame's scripts note(s), which appends s to the
// data-log attribute of the frame's own <body>.
const framePrologue = `<!DOCTYPE html><body data-log=""><script>
function note(s) { document.body.setAttribute("data-log", document.body.getAttribute("data-log") + s + ";"); }
</script>`

func expectBodyAttr(t *testing.T, doc *html.Document, name, want string) {
	t.Helper()
	if got := bodyAttr(t, doc, name); got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}

// The timers and frame callbacks of a frame run while the page waits, at the
// page's time: the frames of a page share one event loop (a WindowAgent has
// one scheduler::EventLoop, core/execution_context/window_agent.cc:11-20 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestChildFrame_LivesOnPageEventLoop(t *testing.T) {
	_, frame, err := executePageWithFrame(t, New(), waitingPage("100"), framePrologue+`<style>
@keyframes fade { from { opacity: 0 } } body { animation: fade 30ms }</style><script>
setTimeout(() => note("timer at " + performance.now()), 20);
var cleared = setTimeout(() => note("NO, cleared"), 25);
clearTimeout(cleared);
var runs = 0, interval = setInterval(() => { note("interval " + ++runs); if (runs == 2) clearInterval(interval); }, 30);
requestAnimationFrame(time => note("frame callback, time is now " + (Math.abs(time - performance.now()) < 1e-6)));
addEventListener("animationend", () => note("animation finished"));
</script>`)
	if err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, frame, "data-log",
		"frame callback, time is now true;timer at 20;interval 1;animation finished;interval 2;")
}

// One animation frame runs the callbacks of every document of the page, in
// tree order: the page's, then its frame's, then the frame's frame's. The
// microtasks of one document's callback run before the next document's.
// Mirrors PageAnimator::ServiceScriptedAnimations (core/page/page_animator.cc
// :78-120 @ feb46ee808abee961e9321277b70b55697d3f8ad, :66-112 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestChildFrame_AnimationFrameInTreeOrder(t *testing.T) {
	if err := runChrome159Page(t, "frame_animation_order"); err != nil {
		t.Error(err)
	}
}

// The end of the page's load depends on the page's own document: a frame
// whose timers and frame callbacks go on for ever, and whose root element has
// the reftest-wait class, neither delays the screenshot nor hangs the page.
// wptrunner's test-wait.js runs in the page's document only.
func TestChildFrame_EndlessFrameDoesNotHoldPage(t *testing.T) {
	const endless = `<!DOCTYPE html><html class="reftest-wait"><body><script>
var timers = 0, frames = 0;
setInterval(() => document.body.setAttribute("data-timers", ++timers), 10);
(function step() { document.body.setAttribute("data-frames", ++frames); requestAnimationFrame(step); })();
setTimeout(() => document.body.setAttribute("data-late", "1"), 5000);
</script>`
	doc, frame, err := executePageWithFrame(t, New(), waitingPage("200"), endless)
	if err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, doc, "data-done", "200")
	if got := bodyAttrFloat(t, frame, "data-timers"); got < 20 || got > 23 {
		t.Errorf("the frame's 10 ms interval ran %v times while the page waited 200 ms", got)
	}
	expectBodyAttr(t, frame, "data-late", "")

	// A page that does not wait takes its screenshot two frames after the
	// load event, whatever its frame waits for.
	_, frame, err = executePageWithFrame(t, New(), `<!DOCTYPE html><iframe id="frame" src="child.html"></iframe>`, endless)
	if err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, frame, "data-timers", "3")
	expectBodyAttr(t, frame, "data-late", "")
}

// An exception in a frame's task is reported as the frame's and ends neither
// the frame's other tasks nor the page's.
func TestChildFrame_ExceptionDoesNotEndLoop(t *testing.T) {
	doc, frame, err := executePageWithFrame(t, New(), waitingPage("100"), framePrologue+`<script>
setTimeout(() => { throw new Error("thrown by a timer"); }, 20);
requestAnimationFrame(() => { throw new Error("thrown by a frame callback"); });
requestAnimationFrame(() => note("frame callback"));
setTimeout(() => note("timer"), 30);
</script>`)
	if err == nil || !strings.Contains(err.Error(), `frame "child.html"`) || !strings.Contains(err.Error(), "thrown by a frame callback") {
		t.Errorf("Execute's error is %v, want the frame's first uncaught exception", err)
	}
	expectBodyAttr(t, frame, "data-log", "frame callback;timer;")
	expectBodyAttr(t, doc, "data-done", "100")
}

// A task of a frame that does not return gives the whole page up.
func TestChildFrame_EndlessTaskGivesPageUp(t *testing.T) {
	engine := New()
	engine.SetTaskBudget(200 * time.Millisecond)
	doc, frame, err := executePageWithFrame(t, engine, waitingPage("100"), framePrologue+`<script>
setTimeout(() => { note("before"); for (;;) {} }, 20);
setTimeout(() => note("NO, after"), 30);
</script>`)
	if err == nil || !strings.Contains(err.Error(), "did not return") {
		t.Errorf("Execute's error is %v, want the task that did not return", err)
	}
	expectBodyAttr(t, frame, "data-log", "before;")
	expectBodyAttr(t, doc, "data-done", "")
}

// A frame the page's callback removes in an animation frame runs no callback
// in that same frame.
func TestChildFrame_RemovedDuringAnimationFrame(t *testing.T) {
	_, frame, err := executePageWithFrame(t, New(), waitingPage("100")+`<script>
var n = 0;
requestAnimationFrame(function step() {
	if (++n == 2) document.getElementById("frame").remove();
	else requestAnimationFrame(step);
});
</script>`, framePrologue+`<script>
var n = 0;
requestAnimationFrame(function step() { note("frame " + ++n); requestAnimationFrame(step); });
</script>`)
	if err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, frame, "data-log", "frame 1;")
}

// A frame's script that changes the page's document starts the page's
// transitions: the animation frame after it updates the style of every
// document of the page.
func TestChildFrame_ScriptStartsTransitionInPage(t *testing.T) {
	doc, _, err := executePageWithFrame(t, New(), `<!DOCTYPE html><html class="reftest-wait">
<style>#box { width: 100px; height: 10px; transition: width 50ms } #box.wide { width: 200px }</style>
<body><div id="box"></div><iframe id="frame" src="child.html"></iframe>
<script>
document.getElementById("box").addEventListener("transitionend", e => {
	document.body.setAttribute("data-ended", e.propertyName);
	document.documentElement.classList.remove("reftest-wait");
});
</script>`, `<!DOCTYPE html><script>
setTimeout(() => parent.document.getElementById("box").classList.add("wide"), 40);
</script>`)
	if err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, doc, "data-ended", "width")
}

// The windows a page and its frames, one and two levels deep, reach through
// parent, top, frames, frameElement, window[i] and window[name]: the frame
// tree of the page (DOMWindow::parent, top, length and AnonymousIndexedGetter,
// core/frame/dom_window.cc:408-427, :311-313, :462 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFrameWindow(t *testing.T) {
	if err := runChrome159Page(t, "frame_window"); err != nil {
		t.Error(err)
	}
}

// Messages and timers of a page and its frame run in the order they were
// queued, after the page's load event when a frame queued them.
func TestFrameMessageOrder(t *testing.T) {
	if err := runChrome159Page(t, "frame_message_order"); err != nil {
		t.Error(err)
	}
}

// The timers of a page and its frame run in due order, clearTimeout and
// clearInterval work in the frame, and a timer that throws ends nothing.
func TestFrameTimers(t *testing.T) {
	if err := runChrome159Page(t, "frame_timers"); err == nil || !strings.Contains(err.Error(), "thrown on purpose") {
		t.Errorf("Execute's error is %v, want the frame's uncaught exception", err)
	}
}

// A removed frame runs none of its timers, frame callbacks and messages, and
// its window has no place in the frame tree.
func TestFrameRemoved(t *testing.T) {
	if err := runChrome159Page(t, "frame_removed"); err != nil {
		t.Error(err)
	}
}

// A frame removed by one of its listeners runs none of its later ones: not
// the next listener of the event, nor window.onload's successors, nor the
// listeners of the events queued behind it.
func TestFrameRemovedInListener(t *testing.T) {
	if err := runChrome159Page(t, "frame_removed_in_listener"); err != nil {
		t.Error(err)
	}
}

// A message is cloned with the built-ins its windows started with, whatever
// their scripts put in the place of them.
func TestFrameMessageIntrinsics(t *testing.T) {
	if err := runChrome159Page(t, "frame_message_intrinsics"); err != nil {
		t.Error(err)
	}
}

// A task of one document sees the present time on the animation clocks of all
// of them: a frame's timer that seeks an animation of the page starts it from
// now, not from the page's last frame, and the page's timer one of the frame.
func TestFrameSeeksAnimation(t *testing.T) {
	if err := runChrome159Page(t, "frame_seeks_animation"); err != nil {
		t.Error(err)
	}
}

// The timeline of a frame without script moves with the page's: the page
// seeks, reads and finishes the frame's animations.
func TestChildFrame_TimelineWithoutScript(t *testing.T) {
	if err := runChrome159Page(t, "frame_without_script_seeked"); err != nil {
		t.Error(err)
	}
}

// The events of the animations in a frame without script reach the listeners
// the page adds on the nodes of the frame's document.
func TestChildFrame_EventsWithoutScript(t *testing.T) {
	if err := runChrome159Page(t, "frame_without_script_events"); err != nil {
		t.Error(err)
	}
}

// A window is its frame's, not its document's: the reference script holds
// stays the frame's contentWindow when the frame is pointed at another
// source, shows the old document until the new one is there and the new one
// from then on, and closes with the frame. What script put on it goes with the
// old document, and the windows of the frames in that one close ("The outer
// global proxy is reused across navigations", bindings/core/v8/
// window_proxy.h:75 @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFrameNavigated(t *testing.T) {
	if err := runChrome159Page(t, "frame_navigated"); err != nil {
		t.Error(err)
	}
}

// It goes along with every navigation, also when script reads nothing of the
// window between one and the next.
func TestFrameNavigatedUnread(t *testing.T) {
	if err := runChrome159Page(t, "frame_navigated_unread"); err != nil {
		t.Error(err)
	}
}

// The window a script got before it pointed the frame elsewhere sends to and
// hears from the scripts of the document that then loads.
func TestFrameNavigatedWhileLoading(t *testing.T) {
	if err := runChrome159Page(t, "frame_navigated_while_loading"); err != nil {
		t.Error(err)
	}
}

// The same for a frame pointed at another URL.
func TestFrameNavigatedToURL(t *testing.T) {
	if err := runChrome159Page(t, "frame_navigated_to_url"); err != nil {
		t.Error(err)
	}
}

// A frame whose name is a member of the window does not take the place of
// the member, on the global object as on another window: frameElement stays
// the frame's owner.
func TestFrameNamedAsMember(t *testing.T) {
	if err := runChrome159Page(t, "frame_named_as_member"); err != nil {
		t.Error(err)
	}
}

// The end of a frame's script context leaves the interrupt of a task that
// was given up in place: the frame's script that removed the frame is still
// running then.
func TestChildFrame_RemovalKeepsTheInterrupt(t *testing.T) {
	page, frame := New(), New()
	page.doc, frame.doc = parseHTML(t, `<p>page</p>`), parseHTML(t, `<p>frame</p>`)
	frame.isChildFrame, frame.eventLoop = true, page.eventLoop
	page.engines = append(page.engines, frame)
	interruptScript(page.engines)
	if !frame.isContextDestroyed() {
		t.Fatal("the context of a frame that no element embeds is not destroyed")
	}
	if _, err := frame.vm.RunString("1"); !errors.Is(err, ErrTaskDidNotReturn) {
		t.Errorf("the frame's script ended with %v, want ErrTaskDidNotReturn", err)
	}
}
