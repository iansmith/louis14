package js

import (
	"testing"
	"time"

	"louis14/pkg/layout"
)

// CSS transitions in the documents of frames. The frame_transition_* pages
// and their logs are in testdata/chrome159.

// A style change in a frame starts a transition: its events fire in the
// frame's document, and both the frame's script and the page's read the
// value on the way.
func TestChildFrame_TransitionEvents(t *testing.T) {
	if err := runChrome159Page(t, "frame_transition_events"); err != nil {
		t.Error(err)
	}
}

// The first style of a frame's document starts no transition: neither when
// the frame loads, nor when it navigates, nor when it is shown again after
// display: none, which cancels the ones that run.
func TestChildFrame_FirstStyleStartsNoTransition(t *testing.T) {
	if err := runChrome159Page(t, "frame_transition_first_style"); err != nil {
		t.Error(err)
	}
}

// A frame's style is computed at the frame's final size only: a frame that
// is a flex item, a grid item, or in a scroller or a page that gets a
// scrollbar starts no transition from a size its layout tried on the way.
func TestChildFrame_NoTransitionFromIntermediateSize(t *testing.T) {
	if err := runChrome159Page(t, "frame_transition_sizes"); err != nil {
		t.Error(err)
	}
}

// A frame the page resizes runs one transition of a viewport-relative
// length, from its value at the old size to its value at the new one.
func TestChildFrame_TransitionOnResize(t *testing.T) {
	if err := runChrome159Page(t, "frame_transition_resized"); err != nil {
		t.Error(err)
	}
}

// A frame the page resizes starts transitions of lengths in viewport units for
// the same properties as any other change of their values.
func TestChildFrame_ViewportUnitTransitions(t *testing.T) {
	if err := runChrome159Page(t, "frame_transition_viewport_units"); err != nil {
		t.Error(err)
	}
}

// Transitions run in the frame of a frame and in the frame of an <object>.
func TestChildFrame_NestedFrameTransitions(t *testing.T) {
	if err := runChrome159Page(t, "frame_transition_nested"); err != nil {
		t.Error(err)
	}
}

// A frame that was removed and inserted again starts afresh, with script or
// without: its first style starts no transition, those that ran are gone, and
// the events of new ones reach the listeners the page adds.
func TestChildFrame_InsertedAgain(t *testing.T) {
	if err := runChrome159Page(t, "frame_reinserted"); err != nil {
		t.Error(err)
	}
}

// The animations in a frame that is removed, or gets another document, end with
// its document: no cancel event is sent and no promise settles. That goes for a
// frame in it, and for one below a removed element or in a shadow tree there.
// In a frame that is only hidden they are cancelled.
func TestChildFrame_RemovedFrameAnimations(t *testing.T) {
	if err := runChrome159Page(t, "frame_removed_animations"); err != nil {
		t.Error(err)
	}
}

// A frame that is inserted again, later or in the same task, has a document and
// a window at once, its old animations stay ended, and new ones run and send
// their events, to its own script's listeners and to the page's.
//
// Difference from Chrome, which loads another document into the frame: louis14
// keeps the one it had (child_frame.go), also while the frame is out of the
// page. The page of the test names what it leaves out for that.
func TestChildFrame_InsertedAgainRunsNewAnimations(t *testing.T) {
	if err := runChrome159Page(t, "frame_inserted_again"); err != nil {
		t.Error(err)
	}
}

// The scripts of a frame that is out of the page do not run, and do again once
// it is back: its timers, frame callbacks and message listeners, and those of
// the frame in it.
func TestChildFrame_ScriptsRunWhenInsertedAgain(t *testing.T) {
	if err := runChrome159Page(t, "frame_scripts_inserted_again"); err != nil {
		t.Error(err)
	}
}

// A frame that the script of an earlier one moves while the page loads runs its
// scripts.
func TestChildFrame_MovedWhileLoading(t *testing.T) {
	if err := runChrome159Page(t, "frame_moved_while_loading"); err != nil {
		t.Error(err)
	}
}

// A listener that takes a frame out of the page, or moves it, ends the events
// still queued for its document.
func TestChildFrame_RemovedInAnimationListener(t *testing.T) {
	if err := runChrome159Page(t, "frame_removed_in_animation_listener"); err != nil {
		t.Error(err)
	}
}

// A frame moved into its own document, or two moved into each other's, are out
// of the page: the frames around them go round in a circle.
func TestChildFrame_MovedIntoItself(t *testing.T) {
	if err := runChrome159Page(t, "frame_moved_into_itself"); err != nil {
		t.Error(err)
	}
}

// The document of a frame that is out of the page keeps nothing going: no
// animation frame runs for its animations or frame callbacks, and no layout
// pass.
func TestChildFrame_RemovedFrameIsIdle(t *testing.T) {
	doc := parseHTML(t, `<html class="reftest-wait">
<iframe id="frame" srcdoc="<!DOCTYPE html><style>@keyframes fade { from { opacity: 0 } } #box { animation: fade 1s infinite }</style><div id='box'></div>
<script>setInterval(() => {}, 20); (function step() { requestAnimationFrame(step); })();</script>"></iframe>
<script>
setTimeout(() => { note("running"); frame.remove(); }, 200);
setTimeout(() => note("removed"), 300);
setTimeout(() => { note("still removed"); document.documentElement.className = ""; }, 5000);
</script>`)
	first, newEngine := firstLayout(doc, nil)
	engine := New()
	layouts := 0
	type count struct {
		layouts int
		frame   time.Duration
	}
	counts := make(map[string]count)
	_ = engine.vm.Set("note", func(when string) { counts[when] = count{layouts, engine.lastFrameTime} })
	if _, err := engine.ExecuteWithLayout(doc, first, func() *layout.LayoutEngine {
		layouts++
		return newEngine()
	}); err != nil {
		t.Fatal(err)
	}
	if counts["running"].layouts == 0 {
		t.Error("the frame's animation ran without a layout pass")
	}
	// The page's own timer at 300 ms asks for one more frame.
	removed, later := counts["removed"], counts["still removed"]
	if removed.frame == 0 || later.layouts != removed.layouts || later.frame > 400*time.Millisecond {
		t.Errorf("4.7 s without the frame: from %+v to %+v, want no layout and no animation frame after 400 ms", removed, later)
	}
}

// A frame that a script of the page moves, or gives another source, before the
// page has loaded gets its document and runs its scripts, though nothing else
// on the page asks for a layout.
func TestChildFrame_MovedBeforeLoad(t *testing.T) {
	if err := runChrome159Page(t, "frame_moved_before_load"); err != nil {
		t.Error(err)
	}
}

// The promises of an animation in a removed frame settle no more, also when
// script asks for them only then.
func TestChildFrame_RemovedFrameAnimationPromises(t *testing.T) {
	if err := runChrome159Page(t, "frame_removed_animation_promises"); err != nil {
		t.Error(err)
	}
}
