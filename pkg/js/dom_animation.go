package js

import (
	"math"
	"slices"
	"sort"

	"louis14/pkg/css"
	"louis14/pkg/html"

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
		if w.ready == nil {
			w.ready = w.promise(a.Ready(), func() { w.ready = nil })
		}
		return w.ready
	case "finished":
		if w.finished == nil {
			w.finished = w.promise(a.Finished(), func() { w.finished = nil })
		}
		return w.finished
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

// promise returns a JS promise that follows p, the animation's current ready
// or finished promise: already settled when p is, otherwise settled when p
// settles. When the Animation resets p, forget runs so the next read builds
// the new promise. Mirrors ScriptPromiseProperty::Promise
// (bindings/core/v8/script_promise_property.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (w *animationWrapper) promise(p *html.AnimationPromise, forget func()) goja.Value {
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
	p.Bind(settle, settle, forget)
	return vm.ToValue(promise)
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
// DOMException.
func (ctx *domContext) namedError(name, message string) goja.Value {
	ex, err := ctx.vm.New(ctx.vm.Get("Error"), ctx.vm.ToValue(message))
	if err != nil {
		return ctx.vm.ToValue(message)
	}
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
	promise, resolve, _ := e.vm.NewPromise()
	then, _ := goja.AssertFunction(e.vm.ToValue(promise).ToObject(e.vm).Get("then"))
	_, _ = then(e.vm.ToValue(promise), e.vm.ToValue(func(goja.FunctionCall) goja.Value {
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
	step, _ := goja.AssertFunction(e.vm.ToValue(func(goja.FunctionCall) goja.Value {
		fn()
		return goja.Undefined()
	}))
	_, _ = step(goja.Undefined())
}

// updateAllLifecyclePhases ends the current animation frame: style and layout
// are brought up to date, which starts the animations and transitions the
// frame's style changes name, and the document's pending animations then
// become ready at the timeline's current time. Mirrors
// LocalFrameView::UpdateAllLifecyclePhases → UpdateLifecyclePhasesInternal,
// which runs RunStyleAndLayoutLifecyclePhases and then, in
// RunPaintLifecyclePhase, DocumentAnimations::UpdateAnimations
// (core/frame/local_frame_view.cc:2409-2451, :2913-2964 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// louis14 has no frame loop of its own. Execute ends a frame after every
// task; a frame (runAnimationFrame) ends the current one before it begins and
// ends itself after its callbacks, so a style change belongs to the frame it
// was made in.
//
// Blink recalculates only dirty style (Document::NeedsLayoutTreeUpdate).
// louis14 has no dirty bits and its style update is a full layout pass, so
// the pass runs only when script has run since the last one
// (needsLayoutTreeUpdate) and only for a document a style recalc can start,
// update or end an animation in (css.DocumentMayAnimate). The gate is a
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
//
// One difference remains. After a skipped frame, the frame that first makes
// the document able to animate starts no transition for a value that same
// frame also changed; Blink starts one from the value the skipped frame
// committed.
func (e *Engine) updateAllLifecyclePhases() {
	if e.doc == nil {
		return
	}
	if e.needsLayoutTreeUpdate && e.ctx != nil {
		e.doc.UpdateActiveStyleSheets()
		if css.DocumentMayAnimate(e.doc) {
			e.ctx.updateStyleAndLayoutTree()
		} else {
			e.doc.ForgetComputedStyles()
		}
	}
	e.needsLayoutTreeUpdate = false
	e.updateAnimations()
}

// frameCallback is a callback passed to requestAnimationFrame. Mirrors
// blink::FrameCallback (core/dom/frame_request_callback_collection.h:22-49 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): its id and whether it was
// cancelled after its frame began to run its callbacks.
type frameCallback struct {
	id        int64
	callback  goja.Callable
	cancelled bool
}

// requestAnimationFrame registers callback for the next animation frame and
// returns its id. Mirrors
// FrameRequestCallbackCollection::RegisterFrameCallback
// (core/dom/frame_request_callback_collection.cc:17-31 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// louis14 has no frame loop, so a call made outside an animation frame runs
// frames then and there until no callback waits (runAnimationFrames): script
// that asks for a frame has had it, and the frames its callbacks asked for,
// when the call returns. A call made inside a frame only registers, as in
// Blink: from a listener of the frame's events the callback runs in that
// frame, from one of the frame's callbacks in the next one
// (executeFrameCallbacks). Before Execute has a document the frame's
// timestamp is 0 and no clock advances.
func (e *Engine) requestAnimationFrame(callback goja.Callable) int64 {
	e.nextCallbackID++
	id := e.nextCallbackID
	e.frameCallbacks = append(e.frameCallbacks, &frameCallback{id: id, callback: callback})
	if !e.inAnimationFrame {
		e.runAnimationFrames()
		// The script that asked for the frame runs on.
		e.needsLayoutTreeUpdate = true
	}
	return id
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

// maxAnimationFrames bounds the frames louis14 runs where a browser's frame
// loop would run them (runAnimationFrames, runAnimationFramesWhileWaiting):
// ten seconds of frames, the time wptrunner gives a reftest before it
// reports a timeout.
const maxAnimationFrames = 600

// runAnimationFrames runs animation frames until no callback waits for one,
// and gives up on a chain of callbacks that never ends (each asks for the
// next frame) after maxAnimationFrames. No Blink analog: it stands in for
// the browser's frame loop.
func (e *Engine) runAnimationFrames() {
	for frame := 0; len(e.frameCallbacks) > 0; frame++ {
		if frame == maxAnimationFrames {
			e.frameCallbacks = nil
			return
		}
		e.runAnimationFrame()
	}
}

// runAnimationFrame runs one animation frame: the current frame ends, the
// clock advances by one html.ApproximateFrameTime (Blink
// kApproximateFrameTime, core/animation/animation_clock.cc:40 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520), the animations are serviced at
// the new time, the animation frame events they queued are dispatched, the
// waiting frame callbacks run with the frame time in ms as their
// DOMHighResTimeStamp, and the frame's lifecycle update follows. Mirrors
// PageAnimator::ServiceScriptedAnimations
// (core/page/page_animator.cc:66-112 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// DocumentAnimations::UpdateAnimationTimingForAnimationFrame, then
// ScriptedAnimationController::ServiceScriptedAnimations, which dispatches
// the queued events before it executes the frame callbacks
// (core/dom/scripted_animation_controller.cc:127-181 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the lifecycle update is the rest
// of the frame.
//
// A frame that does not finish (a panic unwinds through it) takes its
// callbacks with it: none is left for a later frame.
func (e *Engine) runAnimationFrame() {
	e.inAnimationFrame = true
	finished := false
	defer func() {
		e.inAnimationFrame = false
		e.callbacksToInvoke = nil
		if !finished {
			e.frameCallbacks = nil
		}
	}()
	// What ran before the frame ran in the current frame: that frame ends
	// (its style changes start their animations at its time) before the
	// clock advances.
	e.updateAllLifecyclePhases()
	var frameTime float64
	if e.doc != nil {
		clock := &e.doc.AnimationClock
		clock.UpdateTime(clock.CurrentTime() + html.ApproximateFrameTime)
		frameTime = frameTimeMs(clock.CurrentTime())
	}
	e.serviceAnimations()
	e.dispatchAnimationFrameEvents()
	e.executeFrameCallbacks(frameTime)
	e.updateAllLifecyclePhases()
	finished = true
}

// executeFrameCallbacks runs the callbacks registered before it starts, the
// ones the frame's events registered included, with the frame's time. A
// callback registered while they run waits for the next frame, and one
// cancelled before its turn is skipped. Mirrors
// FrameRequestCallbackCollection::ExecuteFrameCallbacks
// (core/dom/frame_request_callback_collection.cc:59-99 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *Engine) executeFrameCallbacks(frameTime float64) {
	// Callbacks registered from this point on are considered only for the
	// "next" frame, not this one.
	e.callbacksToInvoke, e.frameCallbacks = e.frameCallbacks, nil
	for _, callback := range e.callbacksToInvoke {
		if callback.cancelled {
			continue
		}
		e.needsLayoutTreeUpdate = true
		callback.callback(goja.Undefined(), e.vm.ToValue(frameTime)) //nolint:errcheck
	}
	e.callbacksToInvoke = nil
}

// dispatchAnimationFrameEvents dispatches the events queued for this
// animation frame, the transition events, in queue order; an event queued
// while they are dispatched waits for the next frame. Mirrors
// ScriptedAnimationController::DispatchEvents
// (core/dom/scripted_animation_controller.cc:127-174 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A TransitionEvent bubbles and
// carries propertyName, elapsedTime in seconds and pseudoElement
// (core/events/transition_event.idl @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *Engine) dispatchAnimationFrameEvents() {
	if e.doc == nil || e.ctx == nil {
		return
	}
	for _, event := range e.doc.TakeAnimationFrameEvents() {
		e.needsLayoutTreeUpdate = true
		e.runInScript(func() {
			e.ctx.dispatchEventWithInit(event.Target, event.Type, true, func(obj *goja.Object) {
				_ = obj.Set("propertyName", event.PropertyName)
				_ = obj.Set("elapsedTime", event.ElapsedTime.InSecondsF())
				_ = obj.Set("pseudoElement", event.PseudoElement)
			})
		})
	}
}

// runAnimationFramesWhileWaiting keeps animation frames coming after the last
// task while the document waits for its screenshot: the root element has the
// reftest-wait class (/common/reftest-wait.js) and a later frame can still
// change something, because an animation is playing or an event is queued. A
// browser produces frames until the test removes the class; a test that
// waits for a transition to end removes it from a transitionend listener.
// No Blink analog: it stands in for the browser's frame loop.
func (e *Engine) runAnimationFramesWhileWaiting() {
	root := documentElement(e.doc)
	if root == nil {
		return
	}
	for frame := 0; frame < maxAnimationFrames; frame++ {
		// A callback one of these frames registered has its frame whether
		// or not the document still waits.
		if len(e.frameCallbacks) == 0 {
			if !slices.Contains(nodeClasses(root), "reftest-wait") {
				return
			}
			if e.doc.Timeline().AnimationsNeedingUpdateCount() == 0 && !e.doc.HasAnimationFrameEvents() {
				return
			}
		}
		e.runAnimationFrame()
	}
}

// updateAnimations makes the document's pending animations ready at the
// timeline's current time. Mirrors DocumentAnimations::UpdateAnimations →
// PendingAnimations::Update (core/animation/document_animations.cc:224-234 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// core/animation/pending_animations.cc:62 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Execute runs it alone for frame
// 0, whose style and layout the caller's first layout pass computed.
func (e *Engine) updateAnimations() {
	if e.doc == nil {
		return
	}
	e.runInScript(e.doc.Timeline().GetPendingAnimations().Update)
}

// serviceAnimations is the start of an animation frame: every animation's
// finished state is brought up to the new timeline time. Mirrors
// DocumentAnimations::UpdateAnimationTimingForAnimationFrame →
// AnimationTimeline::ServiceAnimations(kTimingUpdateForAnimationFrame)
// (core/animation/document_animations.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// core/animation/animation_timeline.cc:118 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *Engine) serviceAnimations() {
	if e.doc == nil {
		return
	}
	e.runInScript(func() {
		e.doc.Timeline().ServiceAnimations(html.TimingUpdateForAnimationFrame)
	})
}
