package js

import (
	"runtime"
	"strings"
	"testing"
	"time"
	"weak"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// collectUntil collects garbage until done, for a while: one collection can
// leave what a stack, a finalizer or a pool still held. It reports whether
// done was.
func collectUntil(done func() bool) bool {
	for range 100 {
		if runtime.GC(); done() {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

// The object script has for an animation is one for as long as the animation
// or script is there, and goes with the animation: neither is kept for having
// been read (LOU-1627).
func TestAnimationObjectIsLetGo(t *testing.T) {
	const transitions = 10
	doc := parseHTML(t, `<html class="reftest-wait"><style>
		#t { width: 100px; transition: width 20ms linear }
		#t.on { width: 200px }
	</style><body><div id="t"></div></body></html>`)
	engine := New()
	setTestLayout(engine, doc)
	var animations []weak.Pointer[html.Animation]
	_ = engine.vm.Set("watch", func(call goja.FunctionCall) goja.Value {
		animations = append(animations, weak.Make(call.Argument(0).Export().(*animationWrapper).animation))
		return goja.Undefined()
	})
	_ = engine.vm.Set("transitions", transitions)
	doc.Scripts = append(doc.Scripts, `
		var t = document.getElementById("t"), kept, same = 0, heard = 0;
		document.addEventListener("transitionend", function (e) {
			if (e.animation.mine === ++heard) same++;
			if (heard === 1) kept = e.animation;
			e.animation.finished; e.animation.ready;
		});
		(function turn() {
			getComputedStyle(t).width;
			t.className = t.className ? "" : "on";
			var animation = document.getAnimations()[0];
			animation.mine = heard + 1;
			watch(animation);
			setTimeout(function () {
				if (heard < transitions) return turn();
				document.body.setAttribute("data-log", [heard, same, kept.mine, kept.playState].join());
				takeScreenshot();
			}, 200);
		})();
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	if got := bodyAttr(t, doc, "data-log"); got != "10,10,1,finished" {
		t.Errorf("transitions heard, those with the object script had, what script kept = %q", got)
	}
	alive := 0
	// Script has the first, and the element may still have the last.
	collectUntil(func() bool {
		alive = 0
		for _, animation := range animations {
			if animation.Value() != nil {
				alive++
			}
		}
		return alive <= 2
	})
	if len(animations) != transitions || alive > 2 {
		t.Errorf("%d of %d animations are alive, want at most 2", alive, len(animations))
	}
	runtime.KeepAlive(engine)
	runtime.KeepAlive(doc)
}

// Whether garbage was collected does not show: a transition that is gone still
// makes the frames after it update style, as it does while it is there.
func TestCollectedAnimationIsNotObservable(t *testing.T) {
	run := func(collect bool) string {
		doc := parseHTML(t, `<html class="reftest-wait"><style id="s">#t { transition: width 20ms linear }</style>
			<style>#t { width: 100px; height: 1px }</style><body><div id="t"></div></body></html>`)
		engine := New()
		setTestLayout(engine, doc)
		_ = engine.vm.Set("collect", func(goja.FunctionCall) goja.Value {
			if collect {
				runtime.GC()
				runtime.GC()
			}
			return goja.Undefined()
		})
		doc.Scripts = append(doc.Scripts, `
			var t = document.getElementById("t"), runs = 0;
			document.addEventListener("transitionrun", function () { runs++; });
			var steps = [
				function () { getComputedStyle(t).width; t.style.width = "200px"; },
				function () { t.style.height = "2px"; getComputedStyle(t).width; document.getElementById("s").remove(); },
				function () { collect(); t.style.width = "300px"; },
				function () { collect(); t.style.width = "350px"; },
				function () {
					var s = document.createElement("style");
					s.textContent = "#t { transition: width 20ms linear }";
					document.head.appendChild(s);
					t.style.width = "400px";
				},
				function () { document.body.setAttribute("data-runs", runs); takeScreenshot(); },
			];
			(function next() { steps.shift()(); if (steps.length) setTimeout(next, 200); })();
		`)
		if err := engine.Execute(doc); err != nil {
			t.Fatal(err)
		}
		return bodyAttr(t, doc, "data-runs")
	}
	if without, with := run(false), run(true); without != "2" || with != "2" {
		t.Errorf("transitions run: %s, and %s when garbage is collected; want 2", without, with)
	}
}

// Script of the page and of a frame each have an object of their own runtime
// for an animation of either document, the same one each time. Once the frame
// has another document its engine goes, though its script read an animation of
// the page's that still runs, and the page's script one of its.
func TestAnimationObjectsOfFrames(t *testing.T) {
	const animated = `<style>@keyframes k { to { opacity: 0 } } #t { animation: k 1s infinite }</style><div id='t'>x</div>`
	doc := parseHTML(t, `<html class="reftest-wait"><body>`+animated+`<iframe id="f" srcdoc="<!DOCTYPE html>`+animated+`<script>
		function read(d, mark) {
			var a = d.getElementById('t').getAnimations()[0];
			var seen = a.mark; a.mark = mark;
			return (a instanceof Object) + ' ' + seen + ' ' + (a === d.getElementById('t').getAnimations()[0]);
		}
		var lines = [read(parent.document, 'frame 1'), read(document, 'frame 2'), read(parent.document, ''), read(document, '')];
		parent.document.body.setAttribute('data-frame', lines.join());
	</script>"></iframe></body></html>`)
	engine := New()
	setTestLayout(engine, doc)
	var frames []weak.Pointer[Engine]
	_ = engine.vm.Set("note", func(goja.FunctionCall) goja.Value {
		for _, e := range engine.engines {
			if e != engine {
				frames = append(frames, weak.Make(e))
			}
		}
		return goja.Undefined()
	})
	doc.Scripts = append(doc.Scripts, `
		var f = document.getElementById("f"), kept;
		function read(d, mark) {
			var a = d.getElementById("t").getAnimations()[0];
			var seen = a.mark; a.mark = mark;
			return (a instanceof Object) + " " + seen + " " + (a === d.getElementById("t").getAnimations()[0]);
		}
		setTimeout(function () {
			var lines = [read(document, "page 1"), read(f.contentDocument, "page 2"), read(document, ""), read(f.contentDocument, "")];
			document.body.setAttribute("data-page", lines.join());
			kept = f.contentDocument.getElementById("t").getAnimations()[0];
			note();
			f.contentDocument.getElementById("t").style.animation = "none";
			setTimeout(function () {
				f.setAttribute("srcdoc", "<p>another");
				f.getBoundingClientRect();
				setTimeout(function () { document.body.setAttribute("data-kept", kept.playState); takeScreenshot(); }, 300);
			}, 100);
		}, 100);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	const of = "true undefined true,true undefined true,true %s 1 true,true %s 2 true"
	for who, attribute := range map[string]string{"frame": "data-frame", "page": "data-page"} {
		if got, want := bodyAttr(t, doc, attribute), strings.ReplaceAll(of, "%s", who); got != want {
			t.Errorf("the %s's script reads %q, want %q", who, got, want)
		}
	}
	if got := bodyAttr(t, doc, "data-kept"); got != "idle" {
		t.Errorf("playState of an animation of the document that is gone = %q", got)
	}
	if len(frames) != 1 || !collectUntil(func() bool { return frames[0].Value() == nil }) {
		t.Errorf("the engine of the document that is gone is kept (%d noted)", len(frames))
	}
	runtime.KeepAlive(engine)
	runtime.KeepAlive(doc)
}

// The animation of an event is one object though its document ends between
// two reads: a listener takes its own frame out of the page.
func TestAnimationOfEventIsOneObject(t *testing.T) {
	doc := parseHTML(t, `<html class="reftest-wait"><body><iframe id="f" srcdoc="<!DOCTYPE html>
		<style>@keyframes k { to { opacity: 0 } } #t { animation: k 20ms }</style><div id='t'>x</div><script>
		document.addEventListener('animationend', function (e) {
			var page = parent.document, before = e.animation;
			before.mark = 1;
			page.getElementById('f').remove();
			page.body.setAttribute('data-same', (e.animation === before) + ' ' + e.animation.mark);
		});
	</script>"></iframe></body></html>`)
	engine := New()
	setTestLayout(engine, doc)
	doc.Scripts = append(doc.Scripts, `setTimeout(takeScreenshot, 500);`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	if got := bodyAttr(t, doc, "data-same"); got != "true 1" {
		t.Errorf("after its document has ended: same object and mark = %q", got)
	}
}
