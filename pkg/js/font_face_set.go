package js

import "github.com/dop251/goja"

// registerDocumentFonts defines document.fonts, the document's FontFaceSet
// (core/css/font_face_set.idl @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// louis14 reads a font when layout first needs it, in that same pass, so no
// font is ever loading and the set's loading state never changes.
//
// Not ported: the setlike<FontFace> members (there is no FontFace), the
// loading events, and the SyntaxError load() and check() raise for a font
// string that does not parse.
func registerDocumentFonts(ctx *domContext, docObj *goja.Object) {
	vm := ctx.vm
	fonts := vm.NewObject()
	resolved := func(value goja.Value) goja.Value {
		promise, resolve, _ := vm.NewPromise()
		resolve(value)
		return vm.ToValue(promise)
	}
	getter := func(get func() goja.Value) goja.Value {
		return vm.ToValue(func(goja.FunctionCall) goja.Value { return get() })
	}

	// FontFaceSet::status (core/css/font_face_set.cc:56): "loading" while
	// a font loads, otherwise "loaded".
	_ = fonts.DefineAccessorProperty("status", getter(func() goja.Value {
		return vm.ToValue("loaded")
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)

	// FontFaceSetDocument::ready (core/css/font_face_set_document.cc:
	// 127-136): the ready promise, resolved with the set when no font is
	// loading. Reading it while it is resolved first updates style and
	// layout, which may start loads; here it never does.
	var ready goja.Value
	_ = fonts.DefineAccessorProperty("ready", getter(func() goja.Value {
		ctx.updateStyleAndLayoutTree()
		if ready == nil {
			ready = resolved(fonts)
		}
		return ready
	}), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)

	// FontFaceSet::load (font_face_set.cc:193-222) resolves with the faces
	// that match once they have loaded: none, without FontFace objects.
	_ = fonts.Set("load", func(goja.FunctionCall) goja.Value {
		return resolved(vm.NewArray())
	})

	// FontFaceSet::check (font_face_set.cc:232-270): whether every
	// matching face is loaded.
	_ = fonts.Set("check", func(goja.FunctionCall) goja.Value {
		return vm.ToValue(true)
	})

	_ = docObj.Set("fonts", fonts)
}
