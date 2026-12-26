package js

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"time"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/layout"

	"github.com/dop251/goja"
)

// Engine executes JavaScript against an HTML document's DOM.
type Engine struct {
	vm *goja.Runtime
	// eventLoop is the event loop of the page the engine's document is in,
	// one for the page's top-level document and its frames' (event_loop.go).
	*eventLoop
	// imageFetcher loads the images script asks for (img.src); nil serves
	// only data: URLs, and blob: URLs to script (fetcherForURL). See
	// SetImageFetcher.
	imageFetcher images.ImageFetcher
	// svgImageForCanvas draws an SVG image for a canvas. See
	// SetSVGImageForCanvas.
	svgImageForCanvas func(svg *images.SVGImage, defaultObjectSize geometry.SizeF) image.Image
	// imageLoaders holds each <img>'s ImageLoader state
	// (html_image_element.go).
	imageLoaders map[*html.Node]*imageLoader
	// availableImages is the list of available images: the request each
	// loaded image was fetched with, by its URL as the memory cache keys
	// it (shouldLoadImmediately in html_image_element.go).
	availableImages map[string]images.ImageRequest
	// styleImages holds the images the document's styles requested, by
	// styleImageKey (element_style_resources.go), and loadingStyleImages
	// those whose request has not ended. mayReadStyleImages is true for a
	// page whose script can tell when they load (updateAllLifecyclePhases).
	styleImages        map[string]*styleImage
	loadingStyleImages []*styleImage
	mayReadStyleImages bool
	// tasks queues posted tasks (postTask), run after the current one.
	tasks []*postedTask
	// publicURLs holds the blob: URLs script registered
	// (URL.createObjectURL).
	publicURLs publicURLManager
	// messageEvents is the MessageEvent interface (registerMessageEvent),
	// and cloneIntrinsics the built-in functions a structured clone uses in
	// this runtime (intrinsicsForClone).
	messageEvents   *wrapperTypeInfo[messageEvent]
	cloneIntrinsics *cloneIntrinsics

	// Layout snapshot from the most recent layout pass, used to back
	// getComputedStyle. Set via SetLayoutSnapshot before Execute, and again
	// by a layout updater that has one (ExecuteWithLayout's).
	layoutStyles map[*html.Node]*css.Style
	layoutBoxes  map[*html.Node]*layout.Box

	// updateLayout lays the document out again and returns the node→box
	// index, for the bindings that read or write layout state mid-script
	// (Element.scrollLeft/scrollTop, offsetWidth, getComputedStyle). Mirrors Document::
	// UpdateStyleAndLayoutForNode, which Element::scrollLeft/setScrollLeft
	// call first (dom/element.cc:2724-2760, 2811-2866 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Set via SetLayoutUpdater
	// before Execute; nil leaves those bindings without layout (the
	// requested offset is stored and read back unclamped).
	updateLayout func() map[*html.Node]*layout.Box

	// ctx is the DOM context of the document most recently passed to
	// Execute: the frame lifecycle updates style and layout through it.
	ctx *domContext

	// isChildFrame is true for the engine of a child frame's document
	// (loadChildFrame).
	isChildFrame bool
	// destroyed is true once that frame is gone (isContextDestroyed).
	destroyed bool

	// frameCallbacks are the requestAnimationFrame callbacks waiting for
	// their frame, callbacksToInvoke the ones the frame in progress is
	// running, and nextCallbackID the last id handed out. Mirror
	// FrameRequestCallbackCollection::frame_callbacks_, callbacks_to_invoke_
	// and next_callback_id_
	// (core/dom/frame_request_callback_collection.h:93-97 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	frameCallbacks    []*frameCallback
	callbacksToInvoke []*frameCallback
	nextCallbackID    int64

	// timers are the document's timers (event_loop.go).
	timers domTimerCoordinator
	// taskBudget is the wall-clock time one task of the page may take
	// (SetTaskBudget): the engine of its top-level document has it.
	taskBudget time.Duration

	// doc is the document most recently passed to Execute, retained so
	// CurrentSelection() can read doc.Selection after scripts finish
	// running (e.g. from a test, without the caller needing to thread the
	// *html.Document back through separately).
	doc *html.Document

	// OnFragmentDirective is invoked synchronously by window.location's
	// hash/href setters (pkg/js/dom_location.go, LOU-349) whenever the
	// newly-assigned fragment contains a `:~:` Text Fragment directive
	// marker. The callback receives everything after the marker (e.g.
	// "text=match%20me" for "#:~:text=match%20me"). nil (the zero value) is
	// a valid "no listener configured" state — callers that don't need
	// ::target-text matching (e.g. existing ::selection-only tests) simply
	// never set this and the hash/href setters become plain field writes.
	// Set directly by the caller before Execute, mirroring
	// SetLayoutSnapshot's "configure before Execute" shape.
	OnFragmentDirective func(directive string)
}

// New creates a new JS engine with a fresh goja runtime.
func New() *Engine {
	vm := goja.New()
	e := &Engine{
		vm:           vm,
		imageLoaders: make(map[*html.Node]*imageLoader),
		taskBudget:   defaultTaskBudget,
	}
	e.eventLoop = newEventLoop(e, 0, time.Now().UnixMilli())

	// Register console API
	c := &consoleAPI{}
	c.register(vm)

	// In browsers, `window` is the global object. Set it so scripts using
	// `window.onload`, `window.document`, etc. work as expected.
	vm.Set("window", vm.GlobalObject())
	// Window.self, the same object (core/frame/window.idl:40 @
	// feb46ee808abee961e9321277b70b55697d3f8ad and @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	vm.Set("self", vm.GlobalObject())
	e.registerGlobalWindow()

	// requestAnimationFrame and cancelAnimationFrame: see
	// Engine.requestAnimationFrame for when the frame runs. A first argument
	// that is not a function registers nothing (Blink throws a TypeError).
	vm.Set("requestAnimationFrame", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			e.nextCallbackID++
			return vm.ToValue(e.nextCallbackID)
		}
		return vm.ToValue(e.requestAnimationFrame(fn))
	})
	vm.Set("cancelAnimationFrame", func(call goja.FunctionCall) goja.Value {
		e.cancelAnimationFrame(call.Argument(0).ToInteger())
		return goja.Undefined()
	})

	// setTimeout / setInterval / clearTimeout / clearInterval: the timer is
	// a task of the event loop (Engine.setTimer). clearTimeout and
	// clearInterval share one id space (DOMTimer::clearTimeout,
	// clearInterval → RemoveByID).
	timerFn := func(singleShot bool) func(goja.FunctionCall) goja.Value {
		return func(call goja.FunctionCall) goja.Value {
			// The arguments outlive the call, whose slice goja reuses.
			var args []goja.Value
			if len(call.Arguments) > 2 {
				args = slices.Clone(call.Arguments[2:])
			}
			// `optional long timeout = 0`: DOMTimer::setTimeout and
			// setInterval take an int of milliseconds
			// (core/scheduler/dom_timer.cc:170-174, :224-228 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			timeout := time.Duration(toWebIDLLong(call.Argument(1))) * time.Millisecond
			return vm.ToValue(e.setTimer(call.Argument(0), timeout, singleShot, args))
		}
	}
	vm.Set("setTimeout", timerFn(true))
	vm.Set("setInterval", timerFn(false))
	clearTimer := func(call goja.FunctionCall) goja.Value {
		e.clearTimer(int64(toWebIDLLong(call.Argument(0))))
		return goja.Undefined()
	}
	vm.Set("clearTimeout", clearTimer)
	vm.Set("clearInterval", clearTimer)

	e.registerScriptClocks()

	// WPT reftest helpers. Tests load these via external
	// <script src="/common/rendering-utils.js">,
	// <script src="/common/reftest-wait.js"> and
	// <script src="/web-animations/testcommon.js">. A fetched upstream
	// script's declarations replace these; the prelude covers documents
	// parsed without a script fetcher and scripts that are not fetched.
	// The prelude is compiled once at init (goja *Program is cross-runtime
	// safe) and re-run into each fresh runtime — a sweep builds many Engines.
	if _, err := vm.RunProgram(wptReftestPrelude); err != nil {
		panic(fmt.Errorf("wpt reftest prelude: %w", err))
	}

	return e
}

// wptReftestPrelude is the compiled subset of WPT testharness globals that
// reftests use directly. Faithful to upstream WPT (see
// https://github.com/web-platform-tests/wpt/blob/master/common/rendering-utils.js
// and /common/reftest-wait.js):
//   - waitForAtLeastOneFrame returns a Promise that resolves after two
//     requestAnimationFrame ticks.
//   - takeScreenshot removes the root's reftest-wait class, as upstream
//     does; the event loop ends two frames later (screenshotIfReady).
//   - waitForCompositorReady (upstream in /web-animations/testcommon.js)
//     resolves once the compositor has committed a frame; louis14 has no
//     compositor, so an immediately-resolving promise is the faithful
//     equivalent — the caller's await continuation still runs before
//     Execute returns because goja drains the job queue.
var wptReftestPrelude = goja.MustCompile("wptReftestPrelude", `
function waitForAtLeastOneFrame() {
  return new Promise(function(resolve) {
    requestAnimationFrame(function() {
      requestAnimationFrame(resolve);
    });
  });
}
function takeScreenshot() {
  document.documentElement.classList.remove("reftest-wait");
}
function waitForCompositorReady() {
  return Promise.resolve();
}
`, false)

// toWebIDLLong converts v to a WebIDL long, which is ECMAScript ToInt32: NaN
// and the infinities are 0, a fraction is truncated, and the result is taken
// modulo 2^32 into the signed 32-bit range
// (https://webidl.spec.whatwg.org/#abstract-opdef-converttoint).
func toWebIDLLong(v goja.Value) int32 {
	f := v.ToFloat()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return int32(uint32(int64(math.Mod(math.Trunc(f), 1<<32))))
}

// registerScriptClocks makes the clocks script reads follow the event loop's
// time instead of the wall clock: performance.now() is the loop's time in
// ms, performance.timeOrigin the wall-clock time its zero stands for, and
// Date.now() and `new Date()` their sum. A timer's delay then passes for
// script as it passes for the animations.
//
// Blink's virtual time does the same: AutoAdvancingVirtualTimeDomain
// overrides base::Time::Now and base::TimeTicks::Now for the process
// (platform/scheduler/common/auto_advancing_virtual_time_domain.cc:15-31 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which Date and
// Performance::now (core/timing/performance.cc:1318-1320) read. louis14 does
// not coarsen the time as Performance::now does (ClampTimeResolution).
func (e *Engine) registerScriptClocks() {
	performance := e.vm.NewObject()
	_ = performance.Set("now", func() float64 { return frameTimeMs(e.now) })
	_ = performance.DefineAccessorProperty("timeOrigin", e.vm.ToValue(func() float64 {
		return float64(e.timeOrigin)
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	e.vm.Set("performance", performance)

	install, err := e.vm.RunProgram(virtualDate)
	if err != nil {
		panic(fmt.Errorf("virtual Date: %w", err))
	}
	installFn, _ := goja.AssertFunction(install)
	if _, err := installFn(goja.Undefined(), e.vm.ToValue(func() float64 {
		return float64(e.timeOrigin + e.now.Milliseconds())
	})); err != nil {
		panic(fmt.Errorf("virtual Date: %w", err))
	}
}

// virtualDate is a function that replaces the Date constructor by one whose
// current time is its argument's result: Date.now(), `new Date()` and Date()
// read it; everything else is the built-in Date, with the same prototype.
// The replacement has the built-in's own properties with their attributes
// (https://tc39.es/ecma262/#sec-properties-of-the-date-constructor): length
// 7, name "Date", non-enumerable now / parse / UTC and a prototype that is
// not writable. Its source text (Function.prototype.toString) is not the
// built-in's.
var virtualDate = goja.MustCompile("virtualDate", `(function (now) {
  var NativeDate = Date;
  function VirtualDate() {
    if (!new.target) return new NativeDate(now()).toString();
    var args = arguments.length === 0 ? [now()] : Array.prototype.slice.call(arguments);
    return Reflect.construct(NativeDate, args, new.target);
  }
  function method(name, value) {
    Object.defineProperty(VirtualDate, name, {value: value, writable: true, enumerable: false, configurable: true});
  }
  method("now", function now_() { return now(); });
  Object.defineProperty(VirtualDate.now, "name", {value: "now", configurable: true});
  method("parse", NativeDate.parse);
  method("UTC", NativeDate.UTC);
  Object.defineProperty(VirtualDate, "length", {value: 7, configurable: true});
  Object.defineProperty(VirtualDate, "name", {value: "Date", configurable: true});
  Object.defineProperty(VirtualDate, "prototype", {value: NativeDate.prototype, writable: false});
  NativeDate.prototype.constructor = VirtualDate;
  Date = VirtualDate;
})`, false)

// frameTimeMs converts an AnimationClock time to the milliseconds that
// DOMHighResTimeStamp and CSSNumberish timeline times use.
func frameTimeMs(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}

// SetSVGImageForCanvas sets how drawImage gets the image of an <img> whose
// image is an SVG document, given the default object size, the canvas's:
// render.SVGImageForCanvas, which pkg/js cannot import. Without it such an
// image draws nothing.
func (e *Engine) SetSVGImageForCanvas(draw func(svg *images.SVGImage, defaultObjectSize geometry.SizeF) image.Image) {
	e.svgImageForCanvas = draw
}

// SetImageFetcher sets the fetcher the document's images load through when
// script sets an <img>'s src: the same document-relative fetcher layout and
// paint use (the Document's ResourceFetcher, in Blink).
func (e *Engine) SetImageFetcher(fetcher images.ImageFetcher) {
	e.imageFetcher = fetcher
}

// postedTask is a task posted to the engine's queue; a canceled one is
// skipped (Blink's TaskHandle from PostCancellableTask).
type postedTask struct {
	run      func()
	canceled bool
}

// postTask queues fn to run after the current task, as Blink posts to the
// document's task runner (Document::GetTaskRunner(TaskType::
// kDOMManipulation) + PostCancellableTask, core/loader/image_loader.cc:375,
// :859 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *Engine) postTask(fn func()) *postedTask {
	t := &postedTask{run: fn}
	e.tasks = append(e.tasks, t)
	return t
}

// runPostedTasks runs the queued tasks in order, including any they post. An
// image a style requested in one task has loaded in the next. The tasks of a
// document whose frame is gone do not run.
func (e *Engine) runPostedTasks() {
	e.finishStyleImageLoads()
	for len(e.tasks) > 0 && !e.isContextDestroyed() {
		t := e.tasks[0]
		e.tasks = e.tasks[1:]
		if !t.canceled {
			t.run()
			e.finishStyleImageLoads()
		}
	}
	e.tasks = nil
}

// CurrentSelection returns the document's current DOM Selection/Range
// (set via document.createRange()/selectNodeContents()/getSelection().
// addRange() during script execution), or nil if nothing is selected or
// Execute hasn't run yet. Thin accessor over html.Document.Selection — see
// that field's doc comment for why the state itself lives on *html.Document
// rather than on Engine (pkg/render needs to read it at paint time without
// importing pkg/js).
func (e *Engine) CurrentSelection() *html.Range {
	if e.doc == nil {
		return nil
	}
	return e.doc.Selection
}

// SetLayoutSnapshot stores the computed-style map and node→box index from the
// most recent layout pass so that getComputedStyle can return real values.
// Callers invoke this after layout completes and before Execute; a layout
// updater invokes it again for each pass it runs.
func (e *Engine) SetLayoutSnapshot(styles map[*html.Node]*css.Style, boxes map[*html.Node]*layout.Box) {
	e.layoutStyles = styles
	e.layoutBoxes = boxes
}

// SetLayoutUpdater installs the function that re-runs layout on the
// current DOM and returns its node→box index (see Engine.updateLayout).
// getComputedStyle reads the styles of the pass only when update also hands
// them over with SetLayoutSnapshot, as setLayoutPasses' does.
func (e *Engine) SetLayoutUpdater(update func() map[*html.Node]*layout.Box) {
	e.updateLayout = update
}

// setLayoutPasses backs script's style and layout reads with first, the pass
// already run, and from then on with the pass layoutPass runs each time
// script forces one: its node→box index and, for getComputedStyle, its
// styles.
func (e *Engine) setLayoutPasses(first *layout.LayoutEngine, layoutPass func() *layout.LayoutEngine) {
	e.SetLayoutSnapshot(first.ComputedStyles(), first.NodeBoxes())
	e.SetLayoutUpdater(func() map[*html.Node]*layout.Box {
		le := layoutPass()
		e.SetLayoutSnapshot(le.ComputedStyles(), le.NodeBoxes())
		return e.layoutBoxes
	})
}

// ExecuteWithLayout runs doc's scripts (Execute) for a render pipeline that
// has run its first layout pass, first, and returns the boxes of the layout
// pass that follows the scripts. newLayoutEngine builds the engine of every
// later pass, configured as first was: the layouts script forces, the style
// and layout update each animation frame ends with
// (updateAllLifecyclePhases) and the final pass. Every pipeline that runs
// script goes through here, so that each one runs the frame lifecycle: a
// pipeline with no layout updater never recalculates style while script
// runs, and its animations and transitions do not start until the final
// pass. The error is Execute's; the boxes are valid either way.
func (e *Engine) ExecuteWithLayout(doc *html.Document, first *layout.LayoutEngine, newLayoutEngine func() *layout.LayoutEngine) ([]*layout.Box, error) {
	e.setLayoutPasses(first, func() *layout.LayoutEngine {
		le := newLayoutEngine()
		le.Layout(doc)
		return le
	})
	err := e.Execute(doc)
	return newLayoutEngine().Layout(doc), err
}

// HasScriptWork reports whether Execute has anything to run for doc: its
// scripts, or a <body onload="..."> handler, which fires on the window's
// load event even in a document with no <script> (HTML §8.1.8.2 body
// element event handlers), or the animation frames an animation that plays
// needs. The screenshot is taken two frames after the load event whether or
// not the document has script (waitLoad), and only a playing animation makes
// that moment differ from the first layout pass, so a document with neither
// skips Execute. The scripts of the documents its frames embed, loaded by
// the first layout pass, are the page's work too (loadChildFrames).
func HasScriptWork(doc *html.Document) bool {
	return hasScriptsInFrameTree(doc) || doc.Timeline().AnimationsNeedingUpdateCount() > 0
}

// hasScripts reports whether doc has script of its own to run: its scripts,
// a <body onload="..."> handler, or an element's event handler content
// attribute.
func hasScripts(doc *html.Document) bool {
	return len(doc.Scripts) > 0 || bodyOnloadHandler(doc) != "" ||
		(doc.Root != nil && walkTree(doc.Root, hasEventHandlerContentAttribute))
}

// scriptNames reports whether the text of a script or of an event handler
// content attribute of doc has name.
func scriptNames(doc *html.Document, name string) bool {
	names := func(script string) bool { return strings.Contains(script, name) }
	return slices.ContainsFunc(doc.Scripts, names) || doc.Root != nil && walkTree(doc.Root, func(element *html.Node) bool {
		for attribute := range eventHandlerContentAttributes {
			if names(element.Attributes[attribute]) {
				return true
			}
		}
		return false
	})
}

// bodyOnloadHandler returns the source of the <body onload="..."> event
// handler content attribute, or "" when there is none.
func bodyOnloadHandler(doc *html.Document) string {
	if body := findBodyNode(doc.Root); body != nil {
		onload, _ := body.GetAttribute("onload")
		return onload
	}
	return ""
}

// Execute runs all scripts from the document against the DOM (load), and
// then the page's event loop until the screenshot would be taken: the timers,
// messages and animation frames of the document and of the documents in its
// frames. An uncaught error does not stop the page: the first one is returned
// when the page is done, for the caller to log.
func (e *Engine) Execute(doc *html.Document) error {
	if doc.TimeOrigin == 0 {
		doc.TimeOrigin = time.Now().UnixMilli()
	}
	// The event loop starts at the document's time, 0 for a new document,
	// with nothing of an earlier document.
	e.eventLoop = newEventLoop(e, doc.AnimationClock.CurrentTime(), doc.TimeOrigin)
	defer e.shutdown()
	e.noteFrames(doc)
	e.load(doc)
	// The page has loaded: the wait for the screenshot begins, and the
	// event loop runs the page's timers and animation frames until it ends.
	e.waitLoad()
	e.runEventLoop()
	// The caller's last layout pass paints what the loop left.
	e.updateAllLifecyclePhases()

	return e.firstErr
}

// load runs the scripts of doc, the page's top-level document or a frame's,
// in order, loads its child frames and dispatches its load event: any onload
// handler registered on the global scope (window.onload = ... or just
// onload = ...) is called, then the <body onload="..."> attribute, and
// finally any element-level onload callbacks (e.g. iframe.onload). What the
// scripts left waiting is the event loop's.
func (e *Engine) load(doc *html.Document) {
	e.doc = doc
	// The document starts with nothing of the document an earlier Execute
	// ran: an ImageLoader belongs to its element, a document's destruction
	// revokes its blob: URLs (PublicURLManager::ContextDestroyed,
	// core/fileapi/public_url_manager.cc:259 @
	// feb46ee808abee961e9321277b70b55697d3f8ad, :227 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the list of available
	// images is the engine's own (no Blink analog: the memory cache is the
	// renderer's and holds a resource weakly), so that what a page loads
	// does not depend on the page before it. The timers and frame callbacks
	// are the document's too, and count their ids from 1
	// (DOMTimerCoordinator, FrameRequestCallbackCollection).
	e.tasks = nil
	e.frameCallbacks, e.callbacksToInvoke, e.nextCallbackID = nil, nil, 0
	e.timers = domTimerCoordinator{}
	clear(e.imageLoaders)
	e.availableImages = nil
	e.publicURLs = publicURLManager{}
	e.styleImages, e.loadingStyleImages = nil, nil
	e.mayReadStyleImages = scriptNames(doc, "computedStyleMap")
	// Register document global pointing at this document's DOM
	ctx := registerDocument(e.vm, doc)
	// Give the DOM context a reference to the engine so element proxies
	// can set event handlers and start image requests.
	ctx.engine = e
	e.ctx = ctx
	if e.isChildFrame {
		e.engines = append(e.engines, e)
	}
	ctx.layoutStyles = e.layoutStyles
	ctx.layoutBoxes = e.layoutBoxes
	// The images of the parsed document load while its first script runs.
	e.loadPendingStyleImages(ctx)
	// The parser set each element's attributes as it created it.
	if doc.Root != nil {
		ctx.parseEventHandlerAttributes(doc.Root)
	}
	if e.page.updateLayout != nil {
		ctx.updateLayout = e.updateStyleAndLayout
	}

	e.registerImageConstructor(ctx)
	registerURL(ctx)
	registerBlob(ctx)
	registerDOMMatrixReadOnly(ctx)
	registerDOMMatrix(ctx)
	registerCanvasPattern(ctx)
	registerCSSStyleValue(ctx)
	registerStylePropertyMapReadOnly(ctx)
	registerURLFileAPI(ctx)
	registerFileReader(ctx)
	registerResponse(ctx)
	registerGlobalFetch(ctx)
	e.registerXMLSerializer(ctx)
	registerWindowViewportSize(e.vm, ctx)
	registerWindowScroll(ctx, e.vm.GlobalObject(), doc)
	registerDOMWindow(ctx, e.vm.GlobalObject(), doc)
	registerNamedFrames(ctx)
	registerMessageEvent(ctx)
	registerOnMessage(ctx)

	// Animations notify a finished state in a microtask.
	doc.EnqueueMicrotask = e.enqueueMicrotask
	// Transitions queue an event only when a listener for it exists.
	doc.HasListenerType = ctx.hasListenerType
	// The animation clock follows the event loop's time between frames.
	clock := &doc.AnimationClock
	clock.SetTickClock(func() time.Duration { return e.now })
	clock.SetAllowedToDynamicallyUpdateTime(true)

	// The caller's first layout pass was frame 0: the animations its style
	// started become ready at timeline time 0.
	e.updateAnimations()

	// Each step below is a task of the page's load. They run at time 0, in
	// the frame the first layout pass was: each ends with the rendering
	// update (updateAllLifecyclePhases). An uncaught exception is reported
	// and the page goes on (reportException). A script that removes the
	// frame it runs in ends the load.
	runLoadTask := func(step func() error) {
		if e.givenUp() || e.isContextDestroyed() {
			return
		}
		e.reportException(e.runTask(step))
		e.updateAllLifecyclePhases()
	}

	// Execute each script in document order.
	for i, script := range doc.Scripts {
		runLoadTask(func() error {
			if _, err := e.runString(script); err != nil {
				return fmt.Errorf("script %d: %w", i, err)
			}
			return nil
		})
	}
	// The parser is done: the document is interactive
	// (HTMLDocumentParser::PrepareToStopParsing,
	// core/html/parser/html_document_parser.cc:550-552), and DOMContentLoaded
	// is dispatched at the document and bubbles to the window, before any
	// timer runs. Mirrors Document::FinishedParsing, which dispatches it
	// synchronously (core/dom/document.cc:7921-7940 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). With no listener neither
	// event can be observed, and the task's rendering update is skipped;
	// it is still a task, since reading document.readyState can enter
	// script (an accessor the page defined).
	parserDone := func() error {
		ctx.setReadyState(readyStateInteractive)
		ctx.dispatchEvent(doc.Root, eventTypeDOMContentLoaded, true)
		return nil
	}
	if ctx.hasListenerType(eventTypeDOMContentLoaded) || ctx.hasListenerType(eventTypeReadystatechange) {
		runLoadTask(parserDone)
	} else if !e.isContextDestroyed() {
		e.reportException(e.runTask(parserDone))
	}
	// The timers the page's scripts set with no delay were queued before the
	// load event's task. A frame's wait for the page's load event: Chrome
	// 159 runs them after it (testdata/chrome159/frame_message_order.txt).
	if !e.isChildFrame {
		e.runReadyTasks()
	}
	// The document's images finish loading before the window load event.
	runLoadTask(func() error {
		e.startParsedImageLoads(ctx)
		return nil
	})

	// The document's child frames load before it completes
	// (loadChildFrames); each frame's tasks are its own, with their own
	// budgets.
	if !e.isContextDestroyed() {
		e.loadChildFrames(doc)
	}

	// The document is complete (Document::CheckCompletedInternal,
	// document.cc:4374-4375), then the window load event: window.onload, then the <body
	// onload="..."> attribute (per HTML, an event handler for the Window's
	// load event; many WPT tests use this form directly), then load
	// listeners. A handler that throws does not keep the others from
	// running.
	runLoadTask(func() error {
		ctx.setReadyState(readyStateComplete)
		var err error
		// Reading window.onload runs a getter the page may have defined.
		if !e.givenUp() {
			if fn, ok := goja.AssertFunction(e.vm.Get("onload")); ok {
				if _, onloadErr := e.callFunction(fn, goja.Undefined()); onloadErr != nil {
					err = fmt.Errorf("onload: %w", onloadErr)
				}
			}
		}
		if onloadAttr := bodyOnloadHandler(doc); onloadAttr != "" {
			if _, onloadErr := e.runString(onloadAttr); onloadErr != nil && err == nil {
				err = fmt.Errorf("body onload: %w", onloadErr)
			}
		}
		ctx.dispatchWindowLoadEvent()
		return err
	})

	// Dispatch the other elements' load events (an iframe's: it has
	// already loaded, the first layout pass fetched the content) to their
	// onload handlers and load listeners, in the order the elements first
	// got one (HTMLFrameOwnerElement::DispatchLoad → DispatchScopedEvent,
	// core/html/html_frame_owner_element.cc:606-608 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), at the elements that
	// dispatch one (dispatchesLoadEvent). An image element is not one of
	// them, an SVG <image> included: its image loader posts load or error
	// when its request ends (updateImageFromElement).
	runLoadTask(func() error {
		for _, node := range append([]*html.Node(nil), ctx.listenerTargets...) {
			if node != doc.Root && node != ctx.window && dispatchesLoadEvent(node) && !isImageElement(node) && ctx.hasEventListeners(node, eventTypeLoad) {
				ctx.dispatchEvent(node, eventTypeLoad, false)
			}
		}
		return nil
	})

	// The load event has finished, so the layout that followed it signals
	// document.fonts.ready.
	ctx.fonts.signalReady(runLoadTask)
}

// contextDestroyed ends the script context of the engine's document: Execute
// has returned, or the document's frame is gone. Mirrors
// ExecutionContext::NotifyContextDestroyed (core/execution_context/
// execution_context.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), after
// which no task, timer or callback of the context runs.
func (e *Engine) contextDestroyed() {
	// The tick clock is the event loop's.
	e.doc.AnimationClock.SetAllowedToDynamicallyUpdateTime(false)
	// A page given up for a task that did not return keeps its script
	// stopped until Execute returns (givenUp).
	e.vm.ClearInterrupt()
	e.doc.HasListenerType = nil
	e.doc.EnqueueMicrotask = nil
	// For the caller's post-script layout (updateStyleAndLayout), on every
	// path, including a script error.
	e.doc.UpdateActiveStyleSheets()
}

// eventTypeDOMContentLoaded and eventTypeReadystatechange mirror
// event_type_names::kDOMContentLoaded and ::kReadystatechange.
const (
	eventTypeDOMContentLoaded = "DOMContentLoaded"
	eventTypeReadystatechange = "readystatechange"
)

// reportException records an uncaught exception of the page; nil is none.
// The page goes on (HTML "report an exception",
// https://html.spec.whatwg.org/#report-an-exception): Execute returns the
// first one when the page is done, for the caller to log. An exception a
// listener of a dispatched event throws is not reported (fireEventListeners).
//
// An exception of a frame's document names the frame.
func (e *Engine) reportException(err error) {
	if err != nil && e.firstErr == nil {
		e.firstErr = e.nameFrame(err)
	}
}

// fireTestRendered dispatches the reftest harness's "TestRendered" event:
// a bubbling event at the root element, so root-element listeners run and
// then the document's (wptrunner's reftest-wait support dispatches
// `new Event("TestRendered", {bubbles: true})` at
// document.documentElement). A failing listener does not stop the others.
func fireTestRendered(ctx *domContext) {
	target := documentElement(ctx.doc.Root)
	if target == nil {
		target = ctx.doc.Root
	}
	ctx.dispatchEvent(target, "TestRendered", true)
}

// findBodyNode walks the document tree to find the <body> element.
func findBodyNode(root *html.Node) *html.Node {
	if root == nil {
		return nil
	}
	if root.Type == html.ElementNode && root.TagName == "body" {
		return root
	}
	for _, child := range root.Children {
		if found := findBodyNode(child); found != nil {
			return found
		}
	}
	return nil
}

// registerWindowViewportSize defines window.innerWidth and innerHeight: the
// viewport's size, scrollbars included, as integers, after bringing layout
// up to date (LocalDOMWindow::innerWidth / innerHeight → GetViewportSize →
// LocalFrameView::Size, core/frame/local_dom_window.cc:1723-1771 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14's LayoutView box,
// keyed by the Document node, is the viewport. Without a layout updater
// (no frame view) both are 0, as with no frame.
func registerWindowViewportSize(vm *goja.Runtime, ctx *domContext) {
	viewportSize := func() (int, int) {
		view, ok := ctx.layoutBoxForScrolling(ctx.doc.Root)
		if !ok {
			return 0, 0
		}
		return int(view.Width), int(view.Height)
	}
	window := vm.GlobalObject()
	defineReadOnlyAttribute(vm, window, goja.FLAG_TRUE, "innerWidth", func() goja.Value {
		w, _ := viewportSize()
		return vm.ToValue(w)
	})
	defineReadOnlyAttribute(vm, window, goja.FLAG_TRUE, "innerHeight", func() goja.Value {
		_, h := viewportSize()
		return vm.ToValue(h)
	})
}

// registerWindowScroll defines on window, the window of doc, its viewport
// scrolling (core/frame/window.idl:134-143 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which acts on doc's layout
// viewport, as the scrolling element's scrollLeft / scrollTop do. window
// is the global object for the document script runs in and a
// contentWindow object for a frame's (windowProxy).
//
//   - scrollX, scrollY and their aliases pageXOffset, pageYOffset
//     (LocalDOMWindow::scrollX / scrollY, core/frame/local_dom_window.cc:
//     1814-1858, same SHA): viewportScrollOffset. They are [Replaceable]:
//     assigning one replaces it with a data property of that value.
//   - scrollTo, scroll (ImplementedAs=scrollTo) and scrollBy
//     (LocalDOMWindow::scrollTo, scrollBy, local_dom_window.cc:1991-2066,
//     1924-1989, same SHA): scrollTo is scrollFrameTo; scrollBy is
//     scrollFrameTo from the current offset plus the options' left and top,
//     0 when left out. Script scrolls the viewport whatever the root's
//     `overflow`.
//
// Not ported: the scroll behavior (every scroll is instant) and scroll
// snap.
func registerWindowScroll(ctx *domContext, window *goja.Object, doc *html.Document) {
	vm := ctx.vm
	accessor := func(name string, axis func(html.ScrollOffset) float64) {
		defineReplaceableAttribute(vm, window, name, func() goja.Value {
			return vm.ToValue(axis(ctx.viewportScrollOffset(doc.Root)))
		})
	}
	x := func(o html.ScrollOffset) float64 { return o.X }
	y := func(o html.ScrollOffset) float64 { return o.Y }
	accessor("scrollX", x)
	accessor("pageXOffset", x)
	accessor("scrollY", y)
	accessor("pageYOffset", y)

	scrollTo := func(method string) func(goja.FunctionCall) goja.Value {
		return func(call goja.FunctionCall) goja.Value {
			left, top := scrollToOptionsArguments(vm, "Window", method, call)
			ctx.scrollFrameTo(doc.Root, left, top)
			return goja.Undefined()
		}
	}
	_ = window.Set("scrollTo", scrollTo("scrollTo"))
	_ = window.Set("scroll", scrollTo("scroll"))
	_ = window.Set("scrollBy", func(call goja.FunctionCall) goja.Value {
		left, top := scrollToOptionsArguments(vm, "Window", "scrollBy", call)
		current := ctx.scrollOffset(doc.Root)
		x, y := current.X, current.Y
		if left != nil {
			x += normalizeNonFiniteScroll(*left)
		}
		if top != nil {
			y += normalizeNonFiniteScroll(*top)
		}
		ctx.scrollFrameTo(doc.Root, &x, &y)
		return goja.Undefined()
	})
}
