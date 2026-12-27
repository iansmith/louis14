package js

import (
	"runtime"
	"testing"
	"weak"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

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
	runtime.GC()
	runtime.GC() // what a cleanup held in the first
	alive := 0
	for _, animation := range animations {
		if animation.Value() != nil {
			alive++
		}
	}
	// Script has the first, and the element may still have the last.
	if len(animations) != transitions || alive > 2 {
		t.Errorf("%d of %d animations are alive, want at most 2", alive, len(animations))
	}
	runtime.KeepAlive(engine)
	runtime.KeepAlive(doc)
}
