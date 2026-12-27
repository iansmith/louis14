package js

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/layout"

	"github.com/dop251/goja"
)

// Web Animations bindings for the animations style resolution creates: the
// Animation interface (https://drafts.csswg.org/web-animations-1/#animation)
// over html.Animation, and getAnimations() on Document and Element. All Blink
// citations are @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// Element.animate() does not go through here yet: its animations are not on
// the document timeline (see animationAccessor in dom.go).

// registerDocumentGetAnimations defines document.getAnimations(): update
// style, then the document's animations in composite order. Mirrors Blink
// Document::getAnimations → DocumentAnimations::getAnimations
// (core/animation/document_animations.cc:277-291 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func registerDocumentGetAnimations(ctx *domContext, docObj *goja.Object, doc *html.Document) {
	_ = docObj.Set("getAnimations", func(goja.FunctionCall) goja.Value {
		ctx.updateStyleAndLayoutTree()
		return ctx.animationArray(doc.GetAnimations())
	})
}

// updateStyleAndLayoutTree brings style up to date before a binding reads the
// animations style creates. Mirrors Document::UpdateStyleAndLayoutTree
// (core/dom/document.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14's only style update is a full layout
// pass (Engine.updateLayout).
func (ctx *domContext) updateStyleAndLayoutTree() {
	if ctx.updateLayout != nil {
		ctx.updateLayout()
	}
}

// animationArray returns animations as a JS array of Animation wrappers.
func (ctx *domContext) animationArray(animations []*html.Animation) goja.Value {
	items := make([]interface{}, len(animations))
	for i, animation := range animations {
		items[i] = ctx.animationWrapper(animation)
	}
	return ctx.vm.NewArray(items...)
}

// animationWrapper returns the JS wrapper of animation, the same object each
// time.
func (ctx *domContext) animationWrapper(animation *html.Animation) goja.Value {
	if v, ok := ctx.animationWrappers[animation]; ok {
		return v
	}
	if ctx.animationWrappers == nil {
		ctx.animationWrappers = make(map[*html.Animation]goja.Value)
	}
	w := &animationWrapper{ctx: ctx, animation: animation}
	v := ctx.vm.NewDynamicObject(w)
	w.self = v
	ctx.animationWrappers[animation] = v
	return v
}

// animationWrapper is the JS wrapper of an html.Animation: the Animation
// interface, plus CSSAnimation.animationName for a CSS animation and
// CSSTransition.transitionProperty for a CSS transition.
type animationWrapper struct {
	ctx       *domContext
	animation *html.Animation
	self      goja.Value

	// ready and finished are the JS promises of the animation's current
	// ready and finished promises; nil until script reads them, and again
	// after the Animation resets the promise.
	ready, finished goja.Value

	// effectObject is the effect attribute's value once script has read it:
	// Animation::effect() returns the animation's one effect, so script
	// gets the same object each time.
	effectObject goja.Value

	// properties holds what script stored on the wrapper under names the
	// wrapper does not define: the event handler attributes (onfinish,
	// oncancel, onremove), id and expandos. louis14 dispatches no animation
	// playback events, so a handler is kept but never called.
	properties map[string]goja.Value
}

// animationWrapperKeys lists the members the wrapper defines.
var animationWrapperKeys = []string{
	"currentTime", "startTime", "playState", "pending", "ready", "finished",
	"effect", "play", "pause", "finish", "cancel",
}

// storedAttributeDefault returns the initial value of an Animation attribute
// the wrapper only stores for script (core/animation/animation.idl:60-64 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): id is "" and an event handler
// attribute is null until set. ok is false for any other name.
func (w *animationWrapper) storedAttributeDefault(key string) (v goja.Value, ok bool) {
	switch key {
	case "id":
		return w.ctx.vm.ToValue(""), true
	case "onfinish", "oncancel", "onremove":
		return goja.Null(), true
	}
	return nil, false
}

// definesKey reports whether key is a member the wrapper computes, as
// opposed to one it stores for script.
func (w *animationWrapper) definesKey(key string) bool {
	switch key {
	case "animationName":
		return w.animation.AsCSSAnimation() != nil
	case "transitionProperty":
		return w.animation.AsCSSTransition() != nil
	}
	return slices.Contains(animationWrapperKeys, key)
}

func (w *animationWrapper) Get(key string) goja.Value {
	vm := w.ctx.vm
	a := w.animation
	if !w.definesKey(key) {
		if v, ok := w.properties[key]; ok {
			return v
		}
		if v, ok := w.storedAttributeDefault(key); ok {
			return v
		}
		return goja.Undefined()
	}
	switch key {
	case "currentTime":
		// Animation::currentTime (animation.cc:693-720): milliseconds, null
		// when unresolved.
		t, ok := a.CurrentTimeInternal()
		if !ok {
			return goja.Null()
		}
		return vm.ToValue(t.InMillisecondsF())
	case "startTime":
		t, ok := a.StartTimeInternal()
		if !ok {
			return goja.Null()
		}
		return vm.ToValue(t.InMillisecondsF())
	case "playState":
		w.flushStyles()
		return vm.ToValue(a.CalculateAnimationPlayState().String())
	case "pending":
		w.flushStyles()
		return vm.ToValue(a.PendingInternal())
	case "ready":
		return w.promise(a.Ready(), &w.ready)
	case "finished":
		return w.promise(a.Finished(), &w.finished)
	case "effect":
		if w.effectObject == nil {
			w.effectObject = w.effect()
		}
		return w.effectObject
	case "animationName":
		if cssAnimation := a.AsCSSAnimation(); cssAnimation != nil {
			return vm.ToValue(cssAnimation.AnimationName())
		}
	case "transitionProperty":
		if cssTransition := a.AsCSSTransition(); cssTransition != nil {
			return vm.ToValue(cssTransition.TransitionProperty())
		}
	case "play":
		return vm.ToValue(func(goja.FunctionCall) goja.Value {
			if cssAnimation := a.AsCSSAnimation(); cssAnimation != nil {
				cssAnimation.Play()
			} else {
				a.Play()
			}
			return goja.Undefined()
		})
	case "pause":
		return vm.ToValue(func(goja.FunctionCall) goja.Value {
			if cssAnimation := a.AsCSSAnimation(); cssAnimation != nil {
				cssAnimation.Pause()
			} else {
				a.Pause()
			}
			return goja.Undefined()
		})
	case "finish":
		return vm.ToValue(func(goja.FunctionCall) goja.Value {
			if err := a.Finish(); err != nil {
				w.ctx.throwNamedError("InvalidStateError", err.Error())
			}
			return goja.Undefined()
		})
	case "cancel":
		return vm.ToValue(func(goja.FunctionCall) goja.Value {
			a.Cancel()
			return goja.Undefined()
		})
	}
	return goja.Undefined()
}

func (w *animationWrapper) Set(key string, val goja.Value) bool {
	if !w.definesKey(key) {
		if w.properties == nil {
			w.properties = make(map[string]goja.Value)
		}
		w.properties[key] = val
		return true
	}
	if key != "currentTime" {
		// The other members the wrapper defines are read-only here.
		return false
	}
	// Animation::setCurrentTime (animation.cc:593-638). A null leaves an
	// unresolved current time alone and throws for a resolved one.
	if goja.IsNull(val) || goja.IsUndefined(val) {
		if _, ok := w.animation.CurrentTimeInternal(); ok {
			panic(w.ctx.vm.NewTypeError("currentTime may not be changed from resolved to unresolved"))
		}
		return true
	}
	w.animation.SetCurrentTime(html.AnimationTimeDeltaFromMilliseconds(val.ToFloat()))
	return true
}

func (w *animationWrapper) Has(key string) bool {
	if w.definesKey(key) {
		return true
	}
	if _, ok := w.properties[key]; ok {
		return true
	}
	_, ok := w.storedAttributeDefault(key)
	return ok
}

// Delete removes a property script stored; the members the wrapper defines
// stay.
func (w *animationWrapper) Delete(key string) bool {
	if w.definesKey(key) {
		return false
	}
	delete(w.properties, key)
	return true
}

func (w *animationWrapper) Keys() []string {
	keys := slices.Clone(animationWrapperKeys)
	for key := range w.properties {
		keys = append(keys, key)
	}
	sort.Strings(keys[len(animationWrapperKeys):])
	return keys
}

// flushStyles mirrors CSSAnimation::FlushStyles
// (core/animation/css/css_animation.cc:109-115 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): playState and pending of a CSS
// animation read style-driven state, so style is updated first.
func (w *animationWrapper) flushStyles() {
	if w.animation.AsCSSAnimation() != nil {
		w.ctx.updateStyleAndLayoutTree()
	}
}

// promise returns the JS promise that follows p, the animation's current ready
// or finished promise, and keeps it in jsPromise: already settled when p is,
// otherwise settled when p settles. When the Animation resets p, jsPromise is
// forgotten so the next read builds the new promise. There is none, not even
// one script asked for before, once the animation's document has ended.
// Mirrors ScriptPromiseProperty::Promise
// (bindings/core/v8/script_promise_property.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (w *animationWrapper) promise(p *html.AnimationPromise, jsPromise *goja.Value) goja.Value {
	if p.IsContextDestroyed() {
		return goja.Undefined()
	}
	if *jsPromise != nil {
		return *jsPromise
	}
	vm := w.ctx.vm
	promise, resolve, reject := vm.NewPromise()
	settle := func() {
		switch p.GetState() {
		case html.AnimationPromiseResolved:
			resolve(w.self)
		case html.AnimationPromiseRejected:
			reject(w.ctx.namedError("AbortError", "The user aborted a request."))
		default:
			return
		}
		// The promise's reactions are script that can change style.
		w.ctx.engine.needsLayoutTreeUpdate = true
	}
	settle()
	p.Bind(settle, settle, func() { *jsPromise = nil })
	*jsPromise = vm.ToValue(promise)
	return *jsPromise
}

// effect returns the animation's effect: its target and pseudoElement, and
// getTiming(), the EffectTiming dictionary of the specified timing
// (https://drafts.csswg.org/web-animations-1/#dictdef-effecttiming; Blink
// Timing::ConvertToEffectTiming, core/animation/timing.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Times are in milliseconds. A
// pseudo-element's animation targets the originating element and names the
// pseudo-element's selector (KeyframeEffect::target / pseudoElement,
// core/animation/keyframe_effect.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (w *animationWrapper) effect() goja.Value {
	if _, ok := css.SpecifiedTiming(w.animation.Effect()); !ok {
		return goja.Null()
	}
	vm := w.ctx.vm
	obj := vm.NewObject()
	_ = obj.Set("target", goja.Null())
	_ = obj.Set("pseudoElement", goja.Null())
	if target := w.animation.OwningElement(); target != nil {
		// A pseudo-element that was disposed of has no originating element.
		if originating := target.OriginatingElement(); originating != nil {
			_ = obj.Set("target", w.ctx.elementProxy(originating))
		}
		if target.IsPseudoElement() {
			_ = obj.Set("pseudoElement", target.PseudoElementNameForEvents())
		}
	}
	_ = obj.Set("getTiming", func(goja.FunctionCall) goja.Value {
		// Style replaces the animation's content on each recalc, so the
		// specified timing is read from the current one.
		t := vm.NewObject()
		timing, ok := css.SpecifiedTiming(w.animation.Effect())
		if !ok {
			return t
		}
		_ = t.Set("delay", timing.StartDelay*1000)
		_ = t.Set("endDelay", 0)
		_ = t.Set("fill", timing.Fill.String())
		_ = t.Set("iterationStart", 0)
		if math.IsInf(timing.IterationCount, 1) {
			_ = t.Set("iterations", math.Inf(1))
		} else {
			_ = t.Set("iterations", timing.IterationCount)
		}
		_ = t.Set("duration", timing.IterationDuration*1000)
		_ = t.Set("direction", timing.Direction.String())
		return t
	})
	return obj
}

// namedError builds an Error object with the given name, the shape of a
// DOMException. goja makes a built-in error of the TypeError class alone,
// whatever script did to the global Error and TypeError; the prototype of
// that class's is Error's.
func (ctx *domContext) namedError(name, message string) goja.Value {
	ex := ctx.vm.NewTypeError("%s", message)
	_ = ex.SetPrototype(ex.Prototype().Prototype())
	_ = ex.Set("name", name)
	return ex
}

// throwNamedError throws namedError(name, message).
func (ctx *domContext) throwNamedError(name, message string) {
	panic(ctx.namedError(name, message))
}

// enqueueMicrotask queues fn on the runtime's promise job queue, so it runs
// when the current script (or the engine's current step) finishes. It is the
// document's html.Document.EnqueueMicrotask.
func (e *Engine) enqueueMicrotask(fn func()) {
	if !e.canEnterScript() {
		return
	}
	promise, resolve, _ := e.vm.NewPromise()
	then, _ := goja.AssertFunction(e.vm.ToValue(promise).ToObject(e.vm).Get("then"))
	_, _ = e.callFunction(then, e.vm.ToValue(promise), e.vm.ToValue(func(goja.FunctionCall) goja.Value {
		fn()
		return goja.Undefined()
	}))
	resolve(goja.Undefined())
}

// runInScript runs fn as one script step: promise jobs fn queues (resolved
// ready and finished promises, finish notifications) run when it returns,
// unless a script is already running, in which case they run when that
// script returns.
func (e *Engine) runInScript(fn func()) {
	if !e.canEnterScript() {
		return
	}
	defer e.guardTask()()
	step, _ := goja.AssertFunction(e.vm.ToValue(func(goja.FunctionCall) goja.Value {
		fn()
		return goja.Undefined()
	}))
	_, _ = e.callFunction(step, goja.Undefined())
}

// updateAllLifecyclePhases ends the current animation frame: style and layout
// are brought up to date, which starts the animations and transitions the
// frame's style changes name, and the pending animations of the page's
// documents then become ready at their timelines' current time. Mirrors
// LocalFrameView::UpdateAllLifecyclePhases → UpdateLifecyclePhasesInternal,
// which runs RunStyleAndLayoutLifecyclePhases and then, in
// RunPaintLifecyclePhase, DocumentAnimations::UpdateAnimations
// (core/frame/local_frame_view.cc:2409-2451, :2913-2964 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// The tasks of the page's load (its scripts, the load event) each end with a
// lifecycle update: they all run at time 0, in the frame the first layout
// pass was. A task the event loop runs later (a timer) leaves its style
// changes to the next animation frame, as in Blink, where a style change
// schedules a frame (runEventLoop, frameNeeded).
//
// Blink recalculates only dirty style (Document::NeedsLayoutTreeUpdate).
// louis14 has no dirty bits and its style update is a full layout pass, so
// the pass runs only when script has run since the last one
// (needsLayoutTreeUpdate) and only for a document a style recalc can start,
// update or end an animation in (css.DocumentMayAnimate), or whose script may
// read the images of its styles. The gate is a
// louis14 optimisation with no Blink analog. What keeps it from showing:
//
//   - It reads the style sheets as script left them
//     (Document::UpdateActiveStyleSheets runs first), so a transition or
//     animation a script-inserted sheet declares opens it.
//   - A skipped update cannot start, update or end an animation: the
//     document declares none and its timeline has none.
//   - A skipped update leaves the styles the elements stored
//     (html.Node.ComputedStyle) behind the DOM, so they are forgotten
//     (Document.ForgetComputedStyles): the next update stores new ones and
//     starts no transition from a value committed frames earlier.
//   - A skipped update requests none of the images of the styles, and only
//     what computedStyleMap() returns can tell: no update is skipped when
//     the text of a script or of an event handler attribute names it, or
//     script has called it (mayReadStyleImages).
//   - A frame that script navigated has no document until a layout pass
//     loads one, and one it inserted again is not among the page's
//     documents, so no update is skipped until then (frameAwaitsLayout).
//
// Two differences remain:
//
//   - After a skipped frame, the frame that first makes the document able to
//     animate starts no transition for a value that same frame also changed;
//     Blink starts one from the value the skipped frame committed.
//   - A skipped update loads no document into a frame that script inserted
//     (see child_frame.go), so an animation that only that document declares
//     waits for the next layout.
func (l *eventLoop) updateAllLifecyclePhases() {
	if l.needsLayoutTreeUpdate {
		mayChange := l.frameAwaitsLayout()
		l.forEachEngine(func(e *Engine) { mayChange = mayChange || e.mayReadStyleImages })
		l.forEachDocument(func(doc *html.Document) {
			doc.UpdateActiveStyleSheets()
			mayChange = mayChange || css.DocumentMayAnimate(doc)
		})
		if mayChange {
			l.page.ctx.updateStyleAndLayoutTree()
		} else {
			l.forEachDocument((*html.Document).ForgetComputedStyles)
		}
	}
	l.needsLayoutTreeUpdate = false
	l.finishStyleImageLoads()
	l.forEachDocument(l.updateAnimations)
}

// updateStyleAndLayout lays the page out again, for a binding that reads
// layout state or a frame's lifecycle update, and hands the pass's styles and
// boxes to every document of the page: one pass lays out the page and its
// frames. It returns the boxes by node.
//
// Script mutations of <style>/<link> elements (insert, remove, text change)
// must reach the derived Document.Stylesheets before anything reads the
// cascade. Mirrors Document::UpdateStyleAndLayoutTree →
// StyleEngine::UpdateActiveStyleSheets (core/css/style_engine.cc:674 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l *eventLoop) updateStyleAndLayout() map[*html.Node]*layout.Box {
	l.forEachDocument((*html.Document).UpdateActiveStyleSheets)
	boxes := l.page.updateLayout()
	l.noteDocuments(l.page.doc)
	l.forEachEngine(func(e *Engine) {
		e.ctx.layoutStyles, e.ctx.layoutBoxes = l.page.layoutStyles, boxes
		e.ctx.navigateWindowProxies()
	})
	l.loadPendingStyleImages()
	return boxes
}

// frameCallback is a callback passed to requestAnimationFrame. Mirrors
// blink::FrameCallback (core/dom/frame_request_callback_collection.h:22-49 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): its id and whether it was
// cancelled after its frame began to run its callbacks. callback takes the
// frame's time in ms.
type frameCallback struct {
	id        int64
	callback  func(frameTime float64)
	cancelled bool
}

// registerFrameCallback registers callback for the next animation frame and
// returns its id. Mirrors
// FrameRequestCallbackCollection::RegisterFrameCallback
// (core/dom/frame_request_callback_collection.cc:17-31 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The event loop runs the frame
// (runEventLoop): a callback a listener of a frame's events registers runs
// in that frame, any other in a later one.
func (e *Engine) registerFrameCallback(callback func(frameTime float64)) int64 {
	e.nextCallbackID++
	e.frameCallbacks = append(e.frameCallbacks, &frameCallback{id: e.nextCallbackID, callback: callback})
	return e.nextCallbackID
}

// requestAnimationFrame is window.requestAnimationFrame(callback).
func (e *Engine) requestAnimationFrame(callback goja.Callable) int64 {
	return e.registerFrameCallback(func(frameTime float64) {
		e.needsLayoutTreeUpdate = true
		if _, err := e.callFunction(callback, goja.Undefined(), e.vm.ToValue(frameTime)); err != nil {
			e.reportException(fmt.Errorf("requestAnimationFrame callback: %w", err))
		}
	})
}

// cancelAnimationFrame cancels the callback with the given id if it has not
// run: one waiting for its frame is removed, one the frame in progress has
// not reached yet is skipped. Mirrors
// FrameRequestCallbackCollection::CancelFrameCallback
// (core/dom/frame_request_callback_collection.cc:33-57 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *Engine) cancelAnimationFrame(id int64) {
	for i, callback := range e.frameCallbacks {
		if callback.id == id {
			e.frameCallbacks = slices.Delete(e.frameCallbacks, i, i+1)
			return
		}
	}
	for _, callback := range e.callbacksToInvoke {
		if callback.id == id {
			callback.cancelled = true
			return
		}
	}
}

// runAnimationFrame runs one animation frame of the page at the event loop's
// current time: the animation clocks take the frame's time, the animations
// are serviced at it, the animation frame events they queued are dispatched,
// the waiting frame callbacks run with the frame time in ms as their
// DOMHighResTimeStamp, and the frame's lifecycle update follows. Each step is
// taken for every document of the page, in tree order, before the next one.
// Mirrors PageAnimator::ServiceScriptedAnimations
// (core/page/page_animator.cc:78-120 and :122-374 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :66-112 and :114-305 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the clocks stop updating
// themselves and are set, UpdateAnimationsForDocument, then the
// scripted animation controllers' DispatchEvents and ExecuteFrameCallbacks,
// each a run_for_all_active_controllers_with_timing; the lifecycle update is
// the rest of the frame, after which the clocks may update themselves again
// (PostAnimate, :376-390, :307-321).
//
// A frame that does not finish (a panic unwinds through it) takes its
// callbacks with it: none is left for a later frame.
func (l *eventLoop) runAnimationFrame() {
	if l.givenUp() || l.page.doc == nil {
		return
	}
	defer l.page.guardTask()()
	finished := false
	defer func() {
		// Without the engines whose frame is gone by now.
		l.forEachEngine(func(e *Engine) {
			e.callbacksToInvoke = nil
			if !finished {
				e.frameCallbacks = nil
			}
		})
		l.forEachDocument(func(doc *html.Document) { doc.AnimationClock.SetAllowedToDynamicallyUpdateTime(true) })
	}()
	l.lastFrameTime = l.now
	l.notifyTaskStart()
	l.forEachDocument(func(doc *html.Document) {
		clock := &doc.AnimationClock
		clock.SetAllowedToDynamicallyUpdateTime(false)
		clock.UpdateTime(l.now)
	})
	l.forEachDocument(l.serviceAnimations)
	l.forEachDocument(l.dispatchAnimationFrameEvents)
	l.forEachEngine(func(e *Engine) { e.executeFrameCallbacks(frameTimeMs(l.now)) })
	l.updateAllLifecyclePhases()
	finished = true
}

// executeFrameCallbacks runs the callbacks registered before it starts, the
// ones the frame's events registered included, with the frame's time. A
// callback registered while they run waits for the next frame, one cancelled
// before its turn is skipped, and none runs while the document's frame is out
// of the page (those left wait until it is back) or once the page is given up.
// Mirrors
// FrameRequestCallbackCollection::ExecuteFrameCallbacks
// (core/dom/frame_request_callback_collection.cc:59-99 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *Engine) executeFrameCallbacks(frameTime float64) {
	// Callbacks registered from this point on are considered only for the
	// "next" frame, not this one.
	e.callbacksToInvoke, e.frameCallbacks = e.frameCallbacks, nil
	for i, callback := range e.callbacksToInvoke {
		if !e.canEnterScript() {
			e.frameCallbacks = append(e.callbacksToInvoke[i:], e.frameCallbacks...)
			break
		}
		if callback.cancelled {
			continue
		}
		callback.callback(frameTime)
		e.observeRootElement()
	}
	e.callbacksToInvoke = nil
}

// dispatchAnimationFrameEvents dispatches the events queued in doc for this
// animation frame, the transition and animation events, in queue order; an
// event queued while they are dispatched waits for the next frame, and a
// listener that takes the document's frame out of the page, or moves it, ends
// the ones still to come. The listeners of the document's own script hear of an
// event first, then those of the page's other documents. Mirrors
// ScriptedAnimationController::DispatchEvents
// (core/dom/scripted_animation_controller.cc:127-174 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Both kinds of event bubble and
// carry elapsedTime in seconds and pseudoElement; a TransitionEvent has
// propertyName and an AnimationEvent animationName
// (core/events/transition_event.idl, core/events/animation_event.idl @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Both can be canceled
// (core/events/transition_event.cc:42, core/events/animation_event.cc:50 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (l *eventLoop) dispatchAnimationFrameEvents(doc *html.Document) {
	events := doc.TakeAnimationFrameEvents()
	if len(events) == 0 {
		return
	}
	executionContext, own := doc.GetExecutionContext(), l.engineOf(doc)
	for _, event := range events {
		dispatch := func(e *Engine) {
			if !executionContext.IsContextDestroyed() && e.ctx.hasListenerType(event.EventType()) {
				e.dispatchAnimationFrameEvent(event)
			}
		}
		dispatch(own)
		l.forEachEngine(func(e *Engine) {
			if e != own {
				dispatch(e)
			}
		})
	}
}

// dispatchAnimationFrameEvent dispatches event to the listeners of the engine's
// scripts.
func (e *Engine) dispatchAnimationFrameEvent(event html.AnimationFrameEvent) {
	e.needsLayoutTreeUpdate = true
	e.runInScript(func() {
		e.ctx.dispatchEventWithInit(event.EventTarget(), event.EventType(), true, true, func(obj *goja.Object) {
			switch event := event.(type) {
			case *html.TransitionEvent:
				_ = obj.Set("propertyName", event.PropertyName)
				_ = obj.Set("elapsedTime", event.ElapsedTime.InSecondsF())
				_ = obj.Set("pseudoElement", event.PseudoElement)
			case *html.AnimationEvent:
				_ = obj.Set("animationName", event.AnimationName)
				_ = obj.Set("elapsedTime", event.ElapsedTime.InSecondsF())
				_ = obj.Set("pseudoElement", event.PseudoElement)
			}
		})
	})
	e.observeRootElement()
}

// updateAnimations makes doc's pending animations ready at the
// timeline's current time. Mirrors DocumentAnimations::UpdateAnimations →
// PendingAnimations::Update (core/animation/document_animations.cc:224-234 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// core/animation/pending_animations.cc:62 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Execute runs it alone for frame
// 0, whose style and layout the caller's first layout pass computed.
func (l *eventLoop) updateAnimations(doc *html.Document) {
	l.engineOf(doc).runInScript(doc.Timeline().GetPendingAnimations().Update)
}

// serviceAnimations is the start of an animation frame: the finished state of
// doc's animations is brought up to the new timeline time. Mirrors
// DocumentAnimations::UpdateAnimationTimingForAnimationFrame →
// AnimationTimeline::ServiceAnimations(kTimingUpdateForAnimationFrame)
// (core/animation/document_animations.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// core/animation/animation_timeline.cc:118 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l *eventLoop) serviceAnimations(doc *html.Document) {
	l.engineOf(doc).runInScript(func() {
		doc.Timeline().ServiceAnimations(html.TimingUpdateForAnimationFrame)
	})
}
