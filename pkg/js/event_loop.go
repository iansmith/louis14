package js

import (
	"container/heap"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// The event loop. Script runs as tasks in virtual time: a task takes no time,
// and time passes only when the loop has nothing to run, up to the next thing
// that is due (runEventLoop). What can be due is a timer (DOMTimer) or an
// animation frame, which Blink produces at most once per vsync and only when
// something asked for one; here the vsyncs are html.ApproximateFrameTime
// apart. The loop ends when wptrunner would take the screenshot
// (screenshotWait).
//
// No Blink analog for the loop as a whole: it stands in for the renderer's
// main-thread scheduler and the compositor's BeginMainFrame, with their real
// time replaced by a deterministic one.

// eventLoopTimeout is the time after which the event loop gives up on a
// document that is still waiting: the ten seconds wptrunner gives a reftest
// before it reports a timeout. Engine.deadline is the loop's time it
// ends at.
const eventLoopTimeout = 10 * time.Second

// resetEventLoop starts the event loop anew for the document Execute is about
// to run: the document's time (0 for a new document; a document Execute ran
// for before goes on from where its animation clock is), the first layout
// pass as the latest frame, and no timer, frame callback or posted task of an
// earlier document. A document's timers
// and frame callbacks count their ids from 1 (DOMTimerCoordinator and
// FrameRequestCallbackCollection belong to the document).
func (e *Engine) resetEventLoop(documentTime time.Duration) {
	e.now = documentTime
	e.lastFrameTime = documentTime
	e.deadline = documentTime + eventLoopTimeout
	e.timeOrigin = e.doc.TimeOrigin
	e.firstErr = nil
	e.watchdog = &taskWatchdog{}
	e.tasks = nil
	e.frameCallbacks = nil
	e.callbacksToInvoke = nil
	e.nextCallbackID = 0
	e.timers = domTimerCoordinator{}
	e.screenshot = screenshotWait{}
}

// runTask runs step as one task: the animation clock learns that a new task
// began, the tasks step posts (image load and error events) run after it,
// and the wait for the screenshot sees what it did to the root element.
// Script has run, so style needs an update.
func (e *Engine) runTask(step func() error) (err error) {
	if e.givenUp() {
		return nil
	}
	defer e.guardTask()()
	// Script entered through a goja call that has no error result (a
	// value's toString, a getter) unwinds with a panic when it is
	// interrupted or throws. It is the task's error.
	defer func() {
		switch r := recover().(type) {
		case nil:
		case *goja.InterruptedError:
			err = r
		case *goja.Exception:
			err = r
		default:
			panic(r)
		}
	}()
	e.doc.AnimationClock.NotifyTaskStart()
	e.needsLayoutTreeUpdate = true
	err = step()
	e.runPostedTasks()
	e.observeRootElement()
	return err
}

// runEventLoop runs the timers and animation frames that are due, in time
// order, until the screenshot is ready, nothing is left to wait for, or
// eventLoopTimeout has passed. A timer due at a frame's time fires before
// the frame, and the tasks a frame posted (an image's load event) run before
// anything later.
func (e *Engine) runEventLoop() {
	for !e.screenshot.ready && !e.givenUp() {
		if len(e.tasks) > 0 {
			_ = e.runTask(func() error { return nil })
			continue
		}
		timer := e.timers.next()
		if timer != nil && timer.due <= e.now {
			e.fireTimer(timer)
			continue
		}
		// Nothing is due now: time passes.
		next, isFrame := time.Duration(0), false
		if e.frameNeeded() {
			next, isFrame = e.nextFrameTime(), true
		}
		if timer != nil && (!isFrame || timer.due <= next) {
			next, isFrame = timer.due, false
		} else if !isFrame {
			return
		}
		if next > e.deadline {
			return
		}
		e.now = next
		if isFrame {
			e.runAnimationFrame()
		}
	}
}

// frameNeeded reports whether something waits for an animation frame: a
// frame callback, an animation frame event, an animation that plays, or a
// style change script made in a task. Blink schedules a frame for each
// (ScriptedAnimationController::ScheduleAnimationIfNeeded,
// core/dom/scripted_animation_controller.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; Document::ScheduleLayoutTreeUpdate;
// DocumentTimeline's timing wake-up).
func (e *Engine) frameNeeded() bool {
	return len(e.frameCallbacks) > 0 || e.needsLayoutTreeUpdate ||
		e.doc.HasAnimationFrameEvents() || e.doc.Timeline().AnimationsNeedingUpdateCount() > 0
}

// nextFrameTime is the time of the next animation frame: the first vsync at
// or after the loop's time that no frame has run at.
func (e *Engine) nextFrameTime() time.Duration {
	frame := (e.now + html.ApproximateFrameTime - 1) / html.ApproximateFrameTime * html.ApproximateFrameTime
	if frame <= e.lastFrameTime {
		frame += html.ApproximateFrameTime
	}
	return frame
}

// Timer nesting. Mirrors kSpecCompliantMaxTimerNestingLevel and
// kMinimumInterval (core/scheduler/dom_timer.cc:56-62 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): "a timeout less than 4ms is
// increased to 4ms when the nesting level is greater than 5", counted from 1
// here as in Blink.
const (
	maxTimerNestingLevel = 6
	minimumTimerInterval = 4 * time.Millisecond
)

// domTimer is a timer set with setTimeout or setInterval. Mirrors DOMTimer
// (core/scheduler/dom_timer.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type domTimer struct {
	// id is the timeout id (timeout_id_).
	id int64
	// due is the time the timer fires at, and sequence the order it was
	// queued in among the timers due at the same time. heapIndex is its
	// place in the coordinator's queue, -1 while it is not queued.
	due       time.Duration
	sequence  int64
	heapIndex int
	// repeatInterval is the interval of a setInterval timer; isInterval is
	// false for a setTimeout one (TimerBase::RepeatInterval).
	repeatInterval time.Duration
	isInterval     bool
	// nestingLevel mirrors nesting_level_.
	nestingLevel int
	// handler and arguments are the ScheduledAction: a function with its
	// arguments, or a string of script.
	handler   goja.Value
	arguments []goja.Value
}

// domTimerCoordinator holds a document's timers. Mirrors DOMTimerCoordinator
// (core/scheduler/dom_timer.cc:98-153 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the timers by id, the id counter
// and the nesting level of the timer that is firing. queue stands in for the
// task runner's delayed task queue: the scheduled timers, first due first.
type domTimerCoordinator struct {
	timers            map[int64]*domTimer
	queue             timerQueue
	lastTimeoutID     int64
	lastSequence      int64
	timerNestingLevel int
}

// timerQueue is a heap of timers by due time, then by the order they were
// scheduled in (container/heap).
type timerQueue []*domTimer

func (q timerQueue) Len() int { return len(q) }
func (q timerQueue) Less(i, j int) bool {
	if q[i].due != q[j].due {
		return q[i].due < q[j].due
	}
	return q[i].sequence < q[j].sequence
}
func (q timerQueue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
	q[i].heapIndex, q[j].heapIndex = i, j
}
func (q *timerQueue) Push(x any) {
	timer := x.(*domTimer)
	timer.heapIndex = len(*q)
	*q = append(*q, timer)
}
func (q *timerQueue) Pop() any {
	old := *q
	timer := old[len(old)-1]
	old[len(old)-1] = nil
	*q = old[:len(old)-1]
	timer.heapIndex = -1
	return timer
}

// install mirrors DOMTimerCoordinator::Install: the timer gets the next id.
func (c *domTimerCoordinator) install(timer *domTimer) {
	c.lastTimeoutID++
	timer.id, timer.heapIndex = c.lastTimeoutID, -1
	if c.timers == nil {
		c.timers = make(map[int64]*domTimer)
	}
	c.timers[timer.id] = timer
}

// schedule makes timer due after delay from now, behind the timers already
// due at that time. The sum cannot overflow: a delay is a 32-bit number of
// milliseconds (toWebIDLLong) and the loop's time ends at its deadline.
func (c *domTimerCoordinator) schedule(timer *domTimer, now, delay time.Duration) {
	c.lastSequence++
	timer.due, timer.sequence = now+delay, c.lastSequence
	if timer.heapIndex >= 0 {
		heap.Fix(&c.queue, timer.heapIndex)
	} else {
		heap.Push(&c.queue, timer)
	}
}

// removeByID mirrors DOMTimer::RemoveByID
// (core/scheduler/dom_timer.cc:281-290 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *domTimerCoordinator) removeByID(id int64) {
	timer := c.timers[id]
	if timer == nil {
		return
	}
	delete(c.timers, id)
	if timer.heapIndex >= 0 {
		heap.Remove(&c.queue, timer.heapIndex)
	}
}

// next returns the timer that fires first, or nil when there is none.
func (c *domTimerCoordinator) next() *domTimer {
	if len(c.queue) == 0 {
		return nil
	}
	return c.queue[0]
}

// setTimer is setTimeout (singleShot) and setInterval: handler runs as a task
// of its own once timeout has passed, and again every timeout for an
// interval. It returns the timer's id. Mirrors DOMTimer::setTimeout /
// setInterval and the DOMTimer constructor
// (core/scheduler/dom_timer.cc:170-271, :292-359 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which follows the timer
// initialization steps of
// https://html.spec.whatwg.org/multipage/timers-and-user-prompts.html.
func (e *Engine) setTimer(handler goja.Value, timeout time.Duration, singleShot bool, arguments []goja.Value) int64 {
	// Step 9: the timer's nesting level is the one of the timer that is
	// firing, if any.
	timer := &domTimer{nestingLevel: e.timers.timerNestingLevel, handler: handler, arguments: arguments}
	e.timers.install(timer)
	// Step 10.
	timeout = max(timeout, 0)
	// Steps 12 and 13: "The implementation increments the nesting level
	// before using it to adjust timeout, contrary to what the spec
	// requires crbug.com/1108877".
	timer.nestingLevel++
	// Step 11.
	if timer.nestingLevel > maxTimerNestingLevel && timeout < minimumTimerInterval {
		timeout = minimumTimerInterval
	}
	if !singleShot {
		// "Clamping up to 1ms for historical reasons crbug.com/402694."
		timeout = max(timeout, time.Millisecond)
		timer.repeatInterval, timer.isInterval = timeout, true
	}
	e.timers.schedule(timer, e.now, timeout)
	return timer.id
}

// fireTimer runs a timer's handler as a task. Mirrors DOMTimer::Fired
// (core/scheduler/dom_timer.cc:398-473 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the timers the handler sets
// nest one level deeper; an interval is due again one interval later, with
// its interval raised to the minimum once it is nested deeply enough; a
// timeout is gone before its handler runs.
func (e *Engine) fireTimer(timer *domTimer) {
	e.timers.timerNestingLevel = timer.nestingLevel
	if timer.isInterval {
		// Steps 12 and 13, then step 11.
		timer.nestingLevel++
		if timer.nestingLevel == maxTimerNestingLevel+1 && timer.repeatInterval < minimumTimerInterval {
			timer.repeatInterval = minimumTimerInterval
		}
		e.timers.schedule(timer, timer.due, timer.repeatInterval)
	} else {
		e.timers.removeByID(timer.id)
	}
	e.reportException(e.runTask(func() error {
		var err error
		if fn, ok := goja.AssertFunction(timer.handler); ok {
			_, err = e.callFunction(fn, goja.Undefined(), timer.arguments...)
		} else {
			// A handler that is not a function is a string of script
			// (ScheduledAction).
			_, err = e.runString(timer.handler.String())
		}
		if err != nil {
			return fmt.Errorf("timer: %w", err)
		}
		return nil
	}))
	e.timers.timerNestingLevel = 0
}

// runReadyTimers fires the timers that are due at the loop's time, and the
// ones those set for the same time.
func (e *Engine) runReadyTimers() {
	for timer := e.timers.next(); timer != nil && timer.due <= e.now; timer = e.timers.next() {
		e.fireTimer(timer)
	}
}

// reftestWaitClass is the class a reftest's root element carries while the
// test is not ready for its screenshot.
const reftestWaitClass = "reftest-wait"

// screenshotWait is the state of the wait for the moment the screenshot is
// taken. It mirrors the script wptrunner injects into a reftest once the
// page has loaded, tools/wptrunner/wptrunner/executors/test-wait.js in
// web-platform-tests/wpt (read from master on 2026-12-10): no Blink analog,
// it is the harness.
type screenshotWait struct {
	// ready is true once the screenshot may be taken: the event loop ends.
	ready bool
	// observing is true once TestRendered was dispatched: test-wait.js then
	// observes the root element's attributes (its `observer`), and
	// rootAttributes is what they were when last looked at.
	observing      bool
	rootAttributes map[string]string
}

// waitLoad mirrors wait_load, which test-wait.js runs at the load event: it
// waits for document.fonts.ready, signaled in the task before this
// (fontFaceSet.signalReady), and then for two paints.
func (e *Engine) waitLoad() {
	e.waitPaints()
}

// waitPaints mirrors wait_paints: two animation frames, then
// screenshotIfReady.
func (e *Engine) waitPaints() {
	e.registerFrameCallback(func(float64) {
		e.registerFrameCallback(func(float64) {
			e.screenshotIfReady()
		})
	})
}

// screenshotIfReady mirrors screenshot_if_ready. A root element with the
// reftest-wait class keeps the document waiting: the first time, TestRendered
// is dispatched at it and its attributes are observed from then on, each
// change starting another waitPaints. Without the class the screenshot is
// taken.
func (e *Engine) screenshotIfReady() {
	root := documentElement(e.doc.Root)
	if root != nil && slices.Contains(nodeClasses(root), reftestWaitClass) {
		if !e.screenshot.observing {
			e.screenshot.observing = true
			e.screenshot.rootAttributes = maps.Clone(root.Attributes)
			e.needsLayoutTreeUpdate = true
			fireTestRendered(e.ctx)
			e.observeRootElement()
		}
		return
	}
	e.screenshot.observing = false
	e.screenshot.ready = true
}

// observeRootElement stands in for test-wait.js's MutationObserver on the
// root element's attributes, whose callback is wait_paints. louis14 has no
// MutationObserver: the engine calls this after every piece of script it
// runs, and a change of the attributes since the last call counts as one
// mutation record.
func (e *Engine) observeRootElement() {
	if !e.screenshot.observing {
		return
	}
	root := documentElement(e.doc.Root)
	if root == nil || maps.Equal(root.Attributes, e.screenshot.rootAttributes) {
		return
	}
	e.screenshot.rootAttributes = maps.Clone(root.Attributes)
	e.waitPaints()
}

// defaultTaskBudget is the wall-clock time a task may take before the page
// is given up (SetTaskBudget changes it). What is charged to a task is all
// the time between its start and its end: its script, the layout its script
// forces, the tasks it posts and, for an animation frame, the frame's style
// and layout pass. Measured over 44 reftest sections at 0911f8dc, four at a
// time (2026-12-10): the slowest task took 2.1 s (the blur that
// filter-effects/support/simulate-backdrop-blur.js computes in script), the
// next 1.4 s (the same script), every other one under 0.2 s. Thirty seconds
// leaves that task room under the race detector or a loaded machine, and is
// as long as the reftest runner gives one test (perReftestTimeout): a task
// that takes longer is a TIMEOUT there too.
const defaultTaskBudget = 30 * time.Second

// SetTaskBudget sets the wall-clock time one task may take before the page
// is given up; see defaultTaskBudget.
func (e *Engine) SetTaskBudget(budget time.Duration) {
	e.taskBudget = budget
}

// ErrTaskDidNotReturn is what a task stopped by the watchdog is interrupted
// with; Execute's error wraps it when the page was given up.
var ErrTaskDidNotReturn = errors.New("the task did not return and was stopped")

// taskWatchdog stops a task that does not return. The clocks script reads
// stand still inside a task (registerScriptClocks), as they do under Blink's
// virtual time, where they move only when the scheduler runs out of
// immediate work or has starved delayed tasks for a number of tasks
// (AutoAdvancingVirtualTimeDomain::MaybeFastForwardToWakeUp, ::DidProcessTask,
// platform/scheduler/common/auto_advancing_virtual_time_domain.cc:51-65,
// :119-130; ProcessTimeOverrideCoordinator::CurrentTime / CurrentTicks,
// platform/scheduler/common/process_time_override_coordinator.cc:140-156 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a script that waits for the
// clock in a loop never ends there either. No Blink analog for the watchdog:
// it is the harness's timeout for a page that stops responding.
type taskWatchdog struct {
	// armed is true while a task is guarded: the tasks and script steps
	// inside it are covered by its watchdog.
	armed bool
	// expired is set, by the timer's goroutine, when a task has used up its
	// budget: the page is given up for the rest of Execute (givenUp).
	expired atomic.Bool
	// reported is true once the page's error says so.
	reported bool
}

// guardTask arms the watchdog for the task that begins and returns the
// function that ends the guard, to be called when the task returns. A task
// that takes longer than Engine.taskBudget of wall-clock time is interrupted
// (goja.Runtime.Interrupt stops the script at its next instruction) and the
// page is given up: the error is reported and no script of the page is
// entered after it (givenUp).
func (e *Engine) guardTask() (done func()) {
	watchdog := e.watchdog
	if watchdog.armed || watchdog.expired.Load() {
		return func() {}
	}
	watchdog.armed = true
	budget := e.taskBudget
	fired := make(chan struct{})
	timer := time.AfterFunc(budget, func() {
		watchdog.expired.Store(true)
		e.vm.Interrupt(ErrTaskDidNotReturn)
		close(fired)
	})
	return func() {
		watchdog.armed = false
		if !timer.Stop() {
			// The timer fired, or is firing.
			<-fired
		}
		if watchdog.expired.Load() {
			e.reportGivenUp(fmt.Errorf("%w after %v", ErrTaskDidNotReturn, budget))
		}
	}
}

// reportGivenUp adds err, which says the page was given up, to the page's
// error, unless the error says so already.
func (e *Engine) reportGivenUp(err error) {
	if e.watchdog.reported {
		return
	}
	e.watchdog.reported = true
	e.firstErr = errors.Join(e.firstErr, err)
}

// givenUp reports whether the page was given up: a task used up its budget.
// Every entry into the page's script asks first, and none is made after. The
// interrupt that stopped the task does not do that by itself: goja clears it
// when the interrupted call returns to Go (Runtime.leaveAbrupt), so the next
// callback of the same task would run, and never return if it is endless
// too. The interrupt is issued again here, so that an entry made without
// asking is stopped at its first instruction; Execute clears it when it
// returns.
func (e *Engine) givenUp() bool {
	if !e.watchdog.expired.Load() {
		return false
	}
	e.vm.Interrupt(ErrTaskDidNotReturn)
	return true
}

// callFunction calls fn, a function of the page's script, unless the page
// was given up. It and runString are how the engine enters the page's
// script: each asks givenUp first, so no caller can forget to.
func (e *Engine) callFunction(fn goja.Callable, this goja.Value, args ...goja.Value) (goja.Value, error) {
	if e.givenUp() {
		return goja.Undefined(), nil
	}
	return fn(this, args...)
}

// runString runs source as script of the page, unless the page was given
// up (see callFunction).
func (e *Engine) runString(source string) (goja.Value, error) {
	if e.givenUp() {
		return goja.Undefined(), nil
	}
	return e.vm.RunString(source)
}
