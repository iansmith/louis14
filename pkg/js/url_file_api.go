package js

import (
	urlpkg "louis14/pkg/url"

	"github.com/dop251/goja"
)

// registerURLFileAPI defines the statics the File API adds to URL
// (core/fileapi/url_file_api.idl at both SHAs; URLFileAPI,
// core/fileapi/url_file_api.cc, lines cited @
// feb46ee808abee961e9321277b70b55697d3f8ad, then @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It runs after registerURL and
// registerBlob.
//
// Not ported: the MediaSource overload of createObjectURL.
func registerURLFileAPI(ctx *domContext) {
	vm, engine := ctx.vm, ctx.engine
	// URLFileAPI::createObjectURL (:19 at both), URL::CreatePublicURL
	// (core/url/url.cc:137 @ feb46ee8; DOMURL::CreatePublicURL,
	// core/url/dom_url.cc:136 @ a9f50e52).
	ctx.urlType.staticMethod("createObjectURL", 1, func(call goja.FunctionCall) goja.Value {
		context := failedToExecute("createObjectURL", urlInterface)
		requireArgumentCount(vm, context, call.Arguments, 1)
		b := ctx.blobType.toImpl(call.Arguments[0])
		if b == nil {
			// The argument fits neither overload, Blob or MediaSource.
			throwTypeError(vm, context+"Overload resolution failed.")
		}
		return vm.ToValue(engine.publicURLs.registerURL(ctx.doc.SecurityOrigin(), b))
	})
	// URLFileAPI::revokeObjectURL (:39,48; :31,40).
	ctx.urlType.staticMethod("revokeObjectURL", 1, func(call goja.FunctionCall) goja.Value {
		context := failedToExecute("revokeObjectURL", urlInterface)
		requireArgumentCount(vm, context, call.Arguments, 1)
		url := urlpkg.NewKURL(toUSVString(vm, context, call.Arguments[0]))
		engine.removeURLFromMemoryCache(url)
		engine.publicURLs.revoke(url)
		return goja.Undefined()
	})
}
