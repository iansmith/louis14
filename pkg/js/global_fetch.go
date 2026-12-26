package js

import "github.com/dop251/goja"

// registerGlobalFetch defines the global fetch(): Blink's
// GlobalFetch::ScopedFetcher::Fetch (core/fetch/global_fetch.cc:65 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) of the IDL mixin
// WindowOrWorkerGlobalScope
// (core/fetch/window_or_worker_global_scope_fetch.idl:10 at both SHAs),
// "Promise<Response> fetch(RequestInfo input, optional RequestInit init =
// {})". Its return type is a promise, so what its steps throw rejects the
// promise.
//
// Not ported: an input that is a Request (the interface does not exist), so
// the input is converted to a string.
func registerGlobalFetch(ctx *domContext) {
	vm := ctx.vm
	const name = "fetch"
	context := failedToExecute(name, "Window")
	operation := newFunction(vm, name, 1, func(call goja.FunctionCall) goja.Value {
		requireArgumentCount(vm, context, call.Arguments, 1)
		input := toUSVString(vm, context, call.Argument(0))
		init := toRequestInit(vm, context, call.Argument(1))
		// "Let |r| be the associated request of the result of invoking the
		// initial value of Request as constructor with |input| and |init| as
		// arguments. If this throws an exception, reject |p| with it."
		return ctx.fetch(createRequestWithString(ctx, context, input, init))
	})
	_ = vm.GlobalObject().DefineDataProperty(name, promiseOperation(vm, operation),
		goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
}
