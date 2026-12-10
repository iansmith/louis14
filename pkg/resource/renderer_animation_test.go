package resource

import (
	"image"
	"testing"

	"louis14/pkg/js"
)

// PR #596 review, finding 1: the renderer's pipeline runs the frame
// lifecycle. A CSS animation and a CSS transition that script starts, then
// lets run for 30 animation frames (28, and the two between the removal of
// reftest-wait and the screenshot), are painted half-way through their 1s:
// each frame's style update needs the pipeline's layout
// (LocalFrameView::UpdateAllLifecyclePhases,
// core/frame/local_frame_view.cc:2409-2451 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRenderRunsScriptStartedAnimationsOverFrames(t *testing.T) {
	const page = `<!DOCTYPE html>
<html class="reftest-wait">
<style>
html, body { margin: 0; }
@keyframes redden { from { background-color: rgb(0, 0, 0); } to { background-color: rgb(240, 0, 0); } }
#a, #b { width: 100px; height: 100px; background-color: rgb(0, 0, 0); }
#a.go { animation: redden 1s linear; }
#b { transition: background-color 1s linear; }
#b.on { background-color: rgb(0, 0, 240); }
</style>
<div id="a"></div>
<div id="b"></div>
<script>
function frames(n) {
  if (n > 0) requestAnimationFrame(function () { frames(n - 1); });
  else document.documentElement.classList.remove("reftest-wait");
}
document.getElementById("a").className = "go";
document.getElementById("b").className = "on";
frames(28);
</script>`
	renderer := NewLouis14Renderer(nil)
	renderer.SetJSEngine(js.New())
	target := image.NewRGBA(image.Rect(0, 0, 200, 200))
	if err := renderer.Render(page, target); err != nil {
		t.Fatal(err)
	}
	// 30 frames of 1/60 s into 1s, linear: half of 240.
	near := func(got uint8) bool { return got >= 118 && got <= 122 }
	if c := target.RGBAAt(50, 50); !near(c.R) || c.G != 0 || c.B != 0 {
		t.Errorf("#a (animation) painted %v, want about rgb(120, 0, 0)", c)
	}
	if c := target.RGBAAt(50, 150); c.R != 0 || c.G != 0 || !near(c.B) {
		t.Errorf("#b (transition) painted %v, want about rgb(0, 0, 120)", c)
	}
}

// LOU-1089: a document with no script is painted when a scripted one is, two
// animation frames after it loaded (wptrunner's wait_paints): a CSS animation
// that plays in it is two frames in, like the same animation in a document
// that happens to have a script.
func TestRenderSamplesScriptlessAnimationTwoFramesAfterLoad(t *testing.T) {
	const style = `<!DOCTYPE html>
<style>
html, body { margin: 0; }
@keyframes redden { from { background-color: rgb(0, 0, 0); } to { background-color: rgb(240, 0, 0); } }
#a { width: 100px; height: 100px; animation: redden 1s linear; }
</style>
<div id="a"></div>`
	for _, tc := range []struct{ name, page string }{
		{"no script", style},
		{"a script", style + `<script>document.body.offsetTop;</script>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			renderer := NewLouis14Renderer(nil)
			renderer.SetJSEngine(js.New())
			target := image.NewRGBA(image.Rect(0, 0, 200, 200))
			if err := renderer.Render(tc.page, target); err != nil {
				t.Fatal(err)
			}
			// Two frames of 1/60 s into 1s, linear: 240 * 2/60.
			if c := target.RGBAAt(50, 50); c.R != 8 || c.G != 0 || c.B != 0 {
				t.Errorf("#a painted %v, want rgb(8, 0, 0)", c)
			}
		})
	}
}
