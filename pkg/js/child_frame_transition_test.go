package js

import "testing"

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
