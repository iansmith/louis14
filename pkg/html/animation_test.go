package html

import (
	"testing"
	"time"
)

// Outside a rendering lifecycle the clock advances itself from its tick
// clock, once per task, to the time the most recent frame would have had;
// inside one it keeps the frame's time (AnimationClock::CurrentTime,
// core/animation/animation_clock.cc:55-88 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAnimationClockUpdatesItselfOncePerTask(t *testing.T) {
	var c AnimationClock
	var now time.Duration
	c.SetTickClock(func() time.Duration { return now })
	c.UpdateTime(ApproximateFrameTime)

	// Not allowed: the frame's time, whatever the tick clock says.
	now = 3*ApproximateFrameTime + time.Millisecond
	c.NotifyTaskStart()
	if got, want := c.CurrentTime(), ApproximateFrameTime; got != want {
		t.Errorf("inside a lifecycle: got %v, want %v", got, want)
	}

	// Allowed, in a new task: the frame boundary at or before the tick
	// clock's time.
	c.SetAllowedToDynamicallyUpdateTime(true)
	c.NotifyTaskStart()
	if got, want := c.CurrentTime(), 3*ApproximateFrameTime; got != want {
		t.Errorf("first read of a task: got %v, want %v", got, want)
	}

	// The same task sees one time.
	now = 5 * ApproximateFrameTime
	if got, want := c.CurrentTime(), 3*ApproximateFrameTime; got != want {
		t.Errorf("second read of the task: got %v, want %v", got, want)
	}

	// The next task sees the new one.
	c.NotifyTaskStart()
	if got, want := c.CurrentTime(), 5*ApproximateFrameTime; got != want {
		t.Errorf("first read of the next task: got %v, want %v", got, want)
	}

	// A frame sets the time for its task: no update on top of it.
	c.NotifyTaskStart()
	c.UpdateTime(6 * ApproximateFrameTime)
	now = 8 * ApproximateFrameTime
	if got, want := c.CurrentTime(), 6*ApproximateFrameTime; got != want {
		t.Errorf("after UpdateTime in the task: got %v, want %v", got, want)
	}
}

// TestAnimationClockIgnoresEarlierTime pins the monotonic guard in Blink
// AnimationClock::UpdateTime (core/animation/animation_clock.cc:45-53 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520): a time earlier than the current
// one leaves the clock unchanged.
func TestAnimationClockIgnoresEarlierTime(t *testing.T) {
	var c AnimationClock
	if got := c.CurrentTime(); got != 0 {
		t.Fatalf("zero-value clock reads %v, want 0", got)
	}
	c.UpdateTime(2 * ApproximateFrameTime)
	c.UpdateTime(ApproximateFrameTime)
	if got, want := c.CurrentTime(), 2*ApproximateFrameTime; got != want {
		t.Errorf("after UpdateTime(2f) then UpdateTime(f): got %v, want %v", got, want)
	}
}
