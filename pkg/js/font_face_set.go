package js

import "github.com/dop251/goja"

// fontFaceSet is document.fonts, the document's FontFaceSet
// (core/css/font_face_set.idl @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// louis14 reads a font when layout first needs it, in that same pass, so no
// font is ever loading and the only thing the set waits for is the load
// event (signalReady).
//
// Not ported: the setlike<FontFace> members (there is no FontFace), the
// loading events, and the SyntaxError load() and check() raise for a font
// string that does not parse.
type fontFaceSet struct {
	ctx *domContext
	obj *goja.Object

	// ready is the ready promise once script has read it, resolveReady
	// its resolver, and signaled whether it has been resolved
	// (FontFaceSet::ready_, a ReadyProperty).
	ready        goja.Value
	resolveReady func(result interface{}) error
	signaled     bool
}

// registerDocumentFonts defines document.fonts.
func registerDocumentFonts(ctx *domContext, docObj *goja.Object) {
	vm := ctx.vm
	set := &fontFaceSet{ctx: ctx, obj: vm.NewObject()}
	ctx.fonts = set
	readOnly := func(obj *goja.Object, name string, get func() goja.Value) {
		_ = obj.DefineAccessorProperty(name, vm.ToValue(func(goja.FunctionCall) goja.Value { return get() }),
			nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}

	// FontFaceSet::status (core/css/font_face_set.cc:56): "loading" while
	// a font loads, otherwise "loaded".
	readOnly(set.obj, "status", func() goja.Value { return vm.ToValue("loaded") })
	readOnly(set.obj, "ready", set.readyPromise)

	// FontFaceSet::load (font_face_set.cc:193-222) resolves with the faces
	// that match once they have loaded: none, without FontFace objects.
	_ = set.obj.Set("load", func(goja.FunctionCall) goja.Value {
		promise, resolve, _ := vm.NewPromise()
		resolve(vm.NewArray())
		return vm.ToValue(promise)
	})

	// FontFaceSet::check (font_face_set.cc:232-270): whether every
	// matching face is loaded.
	_ = set.obj.Set("check", func(goja.FunctionCall) goja.Value { return vm.ToValue(true) })

	readOnly(docObj, "fonts", func() goja.Value { return set.obj })
}

// readyPromise is FontFaceSetDocument::ready
// (core/css/font_face_set_document.cc:127-136): the ready promise, one
// object until it is reset, which without font loads is never. Reading it
// once it is resolved first updates style and layout, which in Blink may
// start a load and replace the promise.
func (s *fontFaceSet) readyPromise() goja.Value {
	if s.signaled {
		s.ctx.updateStyleAndLayoutTree()
	}
	if s.ready == nil {
		promise, resolve, _ := s.ctx.vm.NewPromise()
		s.ready, s.resolveReady = s.ctx.vm.ToValue(promise), resolve
		if s.signaled {
			resolve(s.obj)
		}
	}
	return s.ready
}

// signalReady resolves the ready promise with the set, after a style and
// layout update, in a task of its own. Blink does this in a font loading
// task the first layout after the load event posts
// (FontFaceSetDocument::DidLayout(Document&),
// font_face_set_document.cc:237-248, returns until LoadEventFinished:
// "the existing tests depend on it firing after onload"; then
// HandlePendingEventsAndPromisesSoon → FireDoneEventIfPossible, :146-172 →
// FontFaceSet::FireDoneEvent, font_face_set.cc:272-294).
//
// Blink's task and its update are free on a clean tree; louis14's each end
// in a full layout pass. So the task runs only when script holds the
// promise: with no reaction to run, nothing reads what it would update
// before the frame's own update. The gate has no Blink analog.
func (s *fontFaceSet) signalReady(runTask func(step func() error)) {
	s.signaled = true
	if s.resolveReady == nil {
		return
	}
	runTask(func() error {
		s.ctx.updateStyleAndLayoutTree()
		s.resolveReady(s.obj)
		return nil
	})
}
