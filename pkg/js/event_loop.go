package js

import (
	"cmp"
	"container/heap"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"louis14/pkg/html"
	urlpkg "louis14/pkg/url"

	"github.com/dop251/goja"
)

// The event loop. Script runs as tasks in virtual time: a task takes no time,
// and time passes only when the loop has nothing to run, up to the next thing
// that is due (runEventLoop). What can be due is a delayed task (a timer, a
// posted message) or an animation frame, which Blink produces at most once
// per vsync and only when something asked for one; here the vsyncs are
// html.ApproximateFrameTime apart. The loop ends when wptrunner would take
// the screenshot (screenshotWait).
//
// No Blink analog for the loop as a whole: it stands in for the renderer's
// main-thread scheduler and the compositor's BeginMainFrame, with their real
// time replaced by a deterministic one.

// eventLoop is the event loop of a page: of its top-level document and the
// documents in its frames, whose tasks, timers and animation frames it runs
// in one order and at one time. Blink gives all windows of an agent one
// scheduler::EventLoop (WindowAgent, core/execution_context/window_agent.cc:
// 11-20 @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); frames of other origins have
// other agents there, and louis14 has one loop for them too.
//
// Each Engine of the page embeds it.
type eventLoop struct {
	// page is the engine of the page's top-level document, and engines the
	// engines of all its documents that have script, page first, in tree
	// order (setEngines). A frame's engine is in it from the start of its
	// document's load until the frame is gone for good
	// (Engine.isContextDestroyed).
	page    *Engine
	engines []*Engine
	// documents are the documents of the page, its own first, in tree
	// order, as the last layout pass left them (noteDocuments): those of the
	// engines, and those of the frames that have no script or have yet to
	// load.
	documents []*html.Document

	// now is the loop's time, lastFrameTime the time of its latest
	// animation frame, and deadline the time it gives up at
	// (eventLoopTimeout).
	now           time.Duration
	lastFrameTime time.Duration
	deadline      time.Duration
	// timeOrigin is the wall-clock time, in ms since the Unix epoch, that
	// the loop's time 0 stands for: the page's html.Document.TimeOrigin
	// (registerScriptClocks).
	timeOrigin int64

	// delayedTasks are the timers and messages waiting for their turn,
	// lastSequence counts the ones scheduled so far, and
	// tasksSinceTimePassed the ones run since the loop's time last changed.
	delayedTasks         delayedTaskQueue
	lastSequence         int64
	tasksSinceTimePassed int

	// needsLayoutTreeUpdate is true when script has run since the frame
	// lifecycle last updated style, so the next lifecycle update must
	// (updateAllLifecyclePhases). It stands in for
	// Document::NeedsLayoutTreeUpdate (core/dom/document.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which reads the style dirty
	// bits louis14 does not have. It is the page's: one layout pass updates
	// the style of all its documents.
	needsLayoutTreeUpdate bool

	// screenshot is the wait for the screenshot, watchdog what enforces the
	// time a task may take (guardTask, givenUp), and firstErr the page's
	// first uncaught exception (reportException).
	screenshot screenshotWait
	watchdog   taskWatchdog
	firstErr   error

	// frameOwners has the element that embeds each document a layout pass
	// loaded into a frame of the page (noteDocuments), or did until another
	// document replaced it (currentDocument). A removed owner embeds it still.
	frameOwners map[*html.Document]*html.Node
	// failedFrameOwners are the frame owners whose frame the last layout pass
	// did not give the document they name (noteDocuments), each with where it
	// was then (frameAwaitsLayout).
	failedFrameOwners map[*html.Node]frameContainer

	// documentURLs has the URL of each document that was asked for its own
	// (domContext.documentURL).
	documentURLs map[*html.Document]urlpkg.KURL
	// frameLoaders has the loader of each frame script navigated, by its
	// owner, loadProgress how far the load of each document has come, and
	// frameLoadCost what the loads of frames have cost so far
	// (maxFrameLoadCost).
	frameLoaders  map[*html.Node]*frameLoader
	loadProgress  map[*html.Document]loadProgress
	frameLoadCost int

	// styleImages holds the images the styles of each document requested, by
	// styleImageKey (element_style_resources.go), and loadingStyleImages
	// those whose request has not ended.
	styleImages        map[*html.Document]map[string]*styleImage
	loadingStyleImages []*styleImage
}

// eventLoopTimeout is the time after which the event loop gives up on a
// document that is still waiting: the ten seconds wptrunner gives a reftest
// before it reports a timeout. eventLoop.deadline is the loop's time it
// ends at.
const eventLoopTimeout = 10 * time.Second

// newEventLoop returns the event loop of the page whose top-level document's
// engine is page, with nothing in it. documentTime is the document's time: 0
// for a new document; a document Execute ran for before goes on from where
// its animation clock is, with the first layout pass as the latest frame.
func newEventLoop(page *Engine, documentTime time.Duration, timeOrigin int64) *eventLoop {
	return &eventLoop{
		page:              page,
		engines:           []*Engine{page},
		now:               documentTime,
		lastFrameTime:     documentTime,
		deadline:          documentTime + eventLoopTimeout,
		timeOrigin:        timeOrigin,
		frameOwners:       make(map[*html.Document]*html.Node),
		failedFrameOwners: make(map[*html.Node]frameContainer),
		documentURLs:      make(map[*html.Document]urlpkg.KURL),
		frameLoaders:      make(map[*html.Node]*frameLoader),
		loadProgress:      make(map[*html.Document]loadProgress),
		styleImages:       make(map[*html.Document]map[string]*styleImage),
	}
}

// shutdown takes the page's documents off the loop and lets go of all but the
// page's own engine, which its caller may keep.
func (l *eventLoop) shutdown() {
	l.stopDocument(l.page.doc)
	for doc := range l.frameOwners {
		l.stopDocument(doc)
	}
	for len(l.delayedTasks) > 0 {
		l.unschedule(l.delayedTasks[0])
	}
	l.engines = []*Engine{l.page}
	// A page given up for a task that did not return kept its script
	// stopped until now (givenUp).
	l.page.vm.ClearInterrupt()
}

// forEachEngine calls step for the engine of each of the page's documents, in
// tree order, less those whose frame is gone, an earlier step's doing
// included.
func (l *eventLoop) forEachEngine(step func(e *Engine)) {
	for _, e := range l.engines {
		if !e.isContextDestroyed() {
			step(e)
		}
	}
}

// forEachDocument calls step for each of the page's documents, in tree
// order, less those whose frame is gone, an earlier step's doing included.
// Mirrors a loop over GetAllDocuments (core/page/page_animator.cc:43 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :42 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l *eventLoop) forEachDocument(step func(doc *html.Document)) {
	for _, doc := range l.documents {
		if l.isCurrent(doc) {
			step(doc)
		}
	}
}

// delayedTask is a task the event loop runs at a time of its own (schedule):
// a timer that fires, a message that arrives, a step of a frame's load. It
// does not run once executionContext, the one its engine's document had when it
// was made, is destroyed, as a task of a document's FrameScheduler does not; a timer is
// given the next one (Engine.resume). A task with no engine is the loop's own
// (newLoopTask).
type delayedTask struct {
	engine           *Engine
	executionContext *html.ExecutionContext
	run              func() error
	// due is the time the task is due at, and sequence the order it was
	// scheduled in among those due at the same time. heapIndex is its place
	// in the queue, -1 while it is not queued.
	due       time.Duration
	sequence  int64
	heapIndex int
}

// compare orders tasks as they run: by due time, then as they were scheduled.
func (t *delayedTask) compare(other *delayedTask) int {
	return cmp.Or(cmp.Compare(t.due, other.due), cmp.Compare(t.sequence, other.sequence))
}

// newDelayedTask returns a task of e that runs step, not yet scheduled.
func newDelayedTask(e *Engine, step func() error) delayedTask {
	return delayedTask{engine: e, executionContext: e.doc.GetExecutionContext(), run: step, heapIndex: -1}
}

// newLoopTask returns a task of the event loop itself that runs step, not yet
// scheduled. It enters script only through tasks of the page's engines, each
// with a budget of its own (runTask).
func newLoopTask(step func()) delayedTask {
	return delayedTask{run: func() error { step(); return nil }, heapIndex: -1}
}

// delayedTaskQueue is a heap of tasks by due time, then by the order they
// were scheduled in (container/heap). It stands in for the delayed task
// queues of the task runners.
type delayedTaskQueue []*delayedTask

func (q delayedTaskQueue) Len() int { return len(q) }
func (q delayedTaskQueue) Less(i, j int) bool {
	return q[i].compare(q[j]) < 0
}
func (q delayedTaskQueue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
	q[i].heapIndex, q[j].heapIndex = i, j
}
func (q *delayedTaskQueue) Push(x any) {
	task := x.(*delayedTask)
	task.heapIndex = len(*q)
	*q = append(*q, task)
}
func (q *delayedTaskQueue) Pop() any {
	old := *q
	task := old[len(old)-1]
	old[len(old)-1] = nil
	*q = old[:len(old)-1]
	task.heapIndex = -1
	return task
}

// schedule queues task, which is not queued, behind the tasks already due at
// the same time.
func (l *eventLoop) schedule(task *delayedTask, due time.Duration) {
	l.lastSequence++
	task.due, task.sequence = due, l.lastSequence
	heap.Push(&l.delayedTasks, task)
}

// unschedule takes task out of the queue, if it is there.
func (l *eventLoop) unschedule(task *delayedTask) {
	if task.heapIndex >= 0 {
		heap.Remove(&l.delayedTasks, task.heapIndex)
	}
}

// nextDelayedTask returns the task that is due first, or nil when there is
// none. The timers of a frame that is back in the page are due again, and so is
// the load of its document if that has not begun.
func (l *eventLoop) nextDelayedTask() *delayedTask {
	l.forEachEngine((*Engine).resume)
	l.scheduleFrameLoads()
	for len(l.delayedTasks) > 0 {
		task := l.delayedTasks[0]
		if task.engine == nil || !task.engine.isContextDestroyed() && !task.executionContext.IsContextDestroyed() {
			return task
		}
		l.unschedule(task)
	}
	return nil
}

// maxTasksWithoutTimePassing is the number of delayed tasks the loop runs at
// one time before it lets time pass although more are due: two windows that
// answer each other's messages for ever would else keep every timer and
// animation frame from coming due. Mirrors max_task_starvation_count_, after
// which AutoAdvancingVirtualTimeDomain::DidProcessTask advances the time to
// the next delayed task (platform/scheduler/common/
// auto_advancing_virtual_time_domain.cc:119-130 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the count is the embedder's
// there.
const maxTasksWithoutTimePassing = 1000

// runReadyTasks runs the delayed tasks that are due at the loop's time, and
// the ones those schedule for the same time, up to
// maxTasksWithoutTimePassing.
func (l *eventLoop) runReadyTasks() {
	for l.runReadyTask() {
	}
}

// runReadyTask runs the first delayed task if it is due and may run now
// (maxTasksWithoutTimePassing), and reports whether it did.
func (l *eventLoop) runReadyTask() bool {
	task := l.nextDelayedTask()
	if task == nil || task.due > l.now || l.tasksSinceTimePassed >= maxTasksWithoutTimePassing || l.givenUp() {
		return false
	}
	l.tasksSinceTimePassed++
	l.unschedule(task)
	if task.engine == nil {
		l.notifyTaskStart()
		_ = task.run()
	} else {
		task.engine.reportException(task.engine.runTask(task.run))
	}
	return true
}

// notifyTaskStart tells the animation clocks of all the page's documents
// that a new task begins: the task may read the time of any of
// them, and the count of tasks is one for all clocks in Blink
// (AnimationClock::NotifyTaskStart and the static currently_running_task_,
// core/animation/animation_clock.h:86, :101 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l *eventLoop) notifyTaskStart() {
	for _, doc := range l.documents {
		doc.AnimationClock.NotifyTaskStart()
	}
}

// runTask runs step as one task: the animation clocks learn that a new task
// began, the tasks step posts (image load and error events) run after it,
// and the wait for the screenshot sees what it did to the root element.
// Script has run, so style needs an update.
func (e *Engine) runTask(step func() error) (err error) {
	if !e.canEnterScript() {
		return nil
	}
	defer e.guardTask()()
	// Script entered through a goja call that has no error result (a
	// value's toString, a getter) unwinds with a panic when it is
	// interrupted, throws or overflows the stack. It is the task's error.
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
	e.notifyTaskStart()
	e.needsLayoutTreeUpdate = true
	err = step()
	e.runPostedTasks()
	e.observeRootElement()
	return err
}

// runEventLoop runs the delayed tasks and animation frames that are due, in
// time order, until the screenshot is ready, nothing is left to wait for, or
// eventLoopTimeout has passed. A timer due at a frame's time fires before
// the frame, and the tasks a frame posted (an image's load event) run before
// anything later.
func (l *eventLoop) runEventLoop() {
	for !l.screenshot.ready && !l.givenUp() {
		postedTasks := false
		l.forEachEngine(func(e *Engine) {
			if len(e.tasks) > 0 {
				postedTasks = true
				_ = e.runTask(func() error { return nil })
			}
		})
		if postedTasks || l.runReadyTask() {
			continue
		}
		// Nothing runs now: time passes. A task that is due already waits
		// for the next frame (maxTasksWithoutTimePassing).
		task := l.nextDelayedTask()
		starved := task != nil && task.due <= l.now
		next, isFrame := time.Duration(0), false
		if starved || l.frameNeeded() {
			next, isFrame = l.nextFrameTime(), true
		}
		if task != nil && !starved && (!isFrame || task.due <= next) {
			next, isFrame = task.due, false
		} else if !isFrame {
			return
		}
		if next > l.deadline {
			return
		}
		l.now, l.tasksSinceTimePassed = next, 0
		if isFrame {
			l.runAnimationFrame()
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
func (l *eventLoop) frameNeeded() bool {
	needed := l.needsLayoutTreeUpdate
	l.forEachEngine(func(e *Engine) {
		needed = needed || len(e.frameCallbacks) > 0
	})
	l.forEachDocument(func(doc *html.Document) {
		needed = needed || doc.HasAnimationFrameEvents() || doc.Timeline().AnimationsNeedingUpdateCount() > 0
	})
	return needed
}

// nextFrameTime is the time of the next animation frame: the first vsync at
// or after the loop's time that no frame has run at.
func (l *eventLoop) nextFrameTime() time.Duration {
	frame := (l.now + html.ApproximateFrameTime - 1) / html.ApproximateFrameTime * html.ApproximateFrameTime
	if frame <= l.lastFrameTime {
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
	// delayedTask is the task that fires the timer.
	delayedTask
	// id is the timeout id (timeout_id_).
	id int64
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
// and the nesting level of the timer that is firing. The timers of all the
// page's documents wait in the event loop's queue (eventLoop.delayedTasks).
type domTimerCoordinator struct {
	timers            map[int64]*domTimer
	lastTimeoutID     int64
	timerNestingLevel int
}

// install mirrors DOMTimerCoordinator::Install: the timer gets the next id.
func (c *domTimerCoordinator) install(timer *domTimer) {
	c.lastTimeoutID++
	timer.id = c.lastTimeoutID
	if c.timers == nil {
		c.timers = make(map[int64]*domTimer)
	}
	c.timers[timer.id] = timer
}

// inDueOrder returns the timers in the order they fire in.
func (c *domTimerCoordinator) inDueOrder() []*domTimer {
	return slices.SortedFunc(maps.Values(c.timers), func(a, b *domTimer) int { return a.compare(&b.delayedTask) })
}

// clearTimer is clearTimeout and clearInterval. Mirrors DOMTimer::RemoveByID
// (core/scheduler/dom_timer.cc:281-290 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *Engine) clearTimer(id int64) {
	timer := e.timers.timers[id]
	if timer == nil {
		return
	}
	delete(e.timers.timers, id)
	e.unschedule(&timer.delayedTask)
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
	timer.delayedTask = newDelayedTask(e, func() error { return e.fireTimer(timer) })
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
	// The sum cannot overflow: a timeout is a 32-bit number of milliseconds
	// (toWebIDLLong) and the loop's time ends at its deadline.
	e.schedule(&timer.delayedTask, e.now+timeout)
	return timer.id
}

// fireTimer is the task of a timer: it runs the handler. Mirrors DOMTimer::Fired
// (core/scheduler/dom_timer.cc:398-473 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the timers the handler sets
// nest one level deeper; an interval is due again one interval later, with
// its interval raised to the minimum once it is nested deeply enough; a
// timeout is gone before its handler runs.
func (e *Engine) fireTimer(timer *domTimer) error {
	e.timers.timerNestingLevel = timer.nestingLevel
	defer func() { e.timers.timerNestingLevel = 0 }()
	if timer.isInterval {
		// Steps 12 and 13, then step 11.
		timer.nestingLevel++
		if timer.nestingLevel == maxTimerNestingLevel+1 && timer.repeatInterval < minimumTimerInterval {
			timer.repeatInterval = minimumTimerInterval
		}
		e.schedule(&timer.delayedTask, timer.due+timer.repeatInterval)
	} else {
		e.clearTimer(timer.id)
	}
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
}

// reftestWaitClass is the class a reftest's root element carries while the
// test is not ready for its screenshot.
const reftestWaitClass = "reftest-wait"

// screenshotWait is the state of the wait for the moment the screenshot is
// taken. It mirrors the script wptrunner injects into a reftest once the
// page has loaded, tools/wptrunner/wptrunner/executors/test-wait.js in
// web-platform-tests/wpt (read from master on 2026-12-10): no Blink analog,
// it is the harness. The script runs in the page's top-level document: what
// its frames wait for does not delay the screenshot.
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
func (l *eventLoop) waitLoad() {
	l.waitPaints()
}

// waitPaints mirrors wait_paints: two animation frames, then
// screenshotIfReady.
func (l *eventLoop) waitPaints() {
	l.page.registerFrameCallback(func(float64) {
		l.page.registerFrameCallback(func(float64) {
			l.screenshotIfReady()
		})
	})
}

// screenshotIfReady mirrors screenshot_if_ready. A root element with the
// reftest-wait class keeps the document waiting: the first time, TestRendered
// is dispatched at it and its attributes are observed from then on, each
// change starting another waitPaints. Without the class the screenshot is
// taken.
func (l *eventLoop) screenshotIfReady() {
	root := documentElement(l.page.doc.Root)
	if root != nil && slices.Contains(root.ClassNames(), reftestWaitClass) {
		if !l.screenshot.observing {
			l.screenshot.observing = true
			l.screenshot.rootAttributes = maps.Clone(root.Attributes)
			l.needsLayoutTreeUpdate = true
			fireTestRendered(l.page.ctx)
			l.observeRootElement()
		}
		return
	}
	l.screenshot.observing = false
	l.screenshot.ready = true
}

// observeRootElement stands in for test-wait.js's MutationObserver on the
// root element's attributes, whose callback is wait_paints. louis14 has no
// MutationObserver: the engine calls this after every piece of script it
// runs, and a change of the attributes since the last call counts as one
// mutation record.
func (l *eventLoop) observeRootElement() {
	if !l.screenshot.observing {
		return
	}
	root := documentElement(l.page.doc.Root)
	if root == nil || maps.Equal(root.Attributes, l.screenshot.rootAttributes) {
		return
	}
	l.screenshot.rootAttributes = maps.Clone(root.Attributes)
	l.waitPaints()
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

// SetTaskBudget sets the wall-clock time one task of the page, its frames'
// included, may take before the page is given up; see defaultTaskBudget.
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
// that takes longer than the page's Engine.taskBudget of wall-clock time is
// interrupted (goja.Runtime.Interrupt stops the script at its next
// instruction), in whichever of the page's documents it runs, and the page is
// given up: the error is reported and no script of the page is entered after
// it (givenUp).
func (e *Engine) guardTask() (done func()) {
	watchdog, engines := &e.watchdog, e.engines
	if watchdog.armed || watchdog.expired.Load() {
		return func() {}
	}
	watchdog.armed = true
	budget := e.page.taskBudget
	fired := make(chan struct{})
	timer := time.AfterFunc(budget, func() {
		watchdog.expired.Store(true)
		interruptScript(engines)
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

// interruptScript stops the script that runs in one of engines, and the one
// entered next in each.
func interruptScript(engines []*Engine) {
	for _, e := range engines {
		e.vm.Interrupt(ErrTaskDidNotReturn)
	}
}

// reportGivenUp adds err, which says the page was given up, to the page's
// error, unless the error says so already.
func (e *Engine) reportGivenUp(err error) {
	if e.watchdog.reported {
		return
	}
	e.watchdog.reported = true
	e.firstErr = errors.Join(e.firstErr, e.nameFrame(err))
}

// givenUp reports whether the page was given up: a task used up its budget.
// No script of the page is entered after that (Engine.canEnterScript). The
// interrupt that stopped the task does not do that by itself: goja clears it
// when the interrupted call returns to Go (Runtime.leaveAbrupt), so the next
// callback of the same task would run, and never return if it is endless
// too. The interrupt is issued again here, so that an entry made without
// asking is stopped at its first instruction; Execute clears it when it
// returns (shutdown).
func (l *eventLoop) givenUp() bool {
	if !l.watchdog.expired.Load() {
		return false
	}
	interruptScript(l.engines)
	return true
}

// canEnterScript reports whether script of the engine's document may still
// run: the page was not given up, and the document's frame is not gone, an
// earlier step of the same task's doing included. The engine asks before each
// entry into script: callFunction and runString do, and what enters script
// another way (fireEventListeners, a read of window.onload) asks itself.
// Stands in for ScriptState::ContextIsValid, which
// JSBasedEventListener::Invoke asks before each listener
// (bindings/core/v8/js_based_event_listener.cc:111 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :106 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *Engine) canEnterScript() bool {
	return !e.givenUp() && !e.isContextDestroyed()
}

// callFunction calls fn, a function of the document's script, if it may run
// (canEnterScript).
func (e *Engine) callFunction(fn goja.Callable, this goja.Value, args ...goja.Value) (goja.Value, error) {
	if !e.canEnterScript() {
		return goja.Undefined(), nil
	}
	return fn(this, args...)
}

// runString runs source as script of the document, if it may run (see
// callFunction).
func (e *Engine) runString(source string) (goja.Value, error) {
	if !e.canEnterScript() {
		return goja.Undefined(), nil
	}
	return e.vm.RunString(source)
}
