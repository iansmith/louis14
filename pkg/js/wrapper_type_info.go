package js

import (
	"fmt"

	"github.com/dop251/goja"
)

// This file is the part of Blink's bindings that the interfaces written as
// classes of their own share (URL, Blob, FileReader, Response): the
// interface object, its prototype, and the test that tells a wrapper of the
// interface from any other object. Blink generates this per interface from
// the IDL (V8URL and the like) over WrapperTypeInfo
// (platform/bindings/wrapper_type_info.h @
// feb46ee808abee961e9321277b70b55697d3f8ad); the messages are
// ExceptionMessages' (platform/bindings/exception_messages.cc, lines cited
// @ feb46ee8, then @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

// wrapperTypeInfo is one interface: its interface object (constructor), its
// interface prototype object, and the slot in which a wrapper holds the Go
// object of type T it wraps.
type wrapperTypeInfo[T any] struct {
	vm   *goja.Runtime
	name string
	// slot keys the wrapped object on a wrapper. A symbol no script can
	// reach, so that the wrapper alone keeps the Go object alive.
	slot        *goja.Symbol
	constructor *goja.Object
	prototype   *goja.Object
}

// scriptWrappable is what a wrapper's slot holds: the Go object and the
// wrapper it belongs to, which tells the wrapper from an object that
// inherits the slot (Object.create(wrapper)).
type scriptWrappable[T any] struct {
	impl    *T
	wrapper *goja.Object
}

// newWrapperTypeInfo makes the interface name and defines it on the global
// object. Its constructor takes length arguments and wraps what construct
// returns; an interface with a nil construct cannot be constructed by script.
func newWrapperTypeInfo[T any](vm *goja.Runtime, name string, length int, construct func(call goja.ConstructorCall) *T) *wrapperTypeInfo[T] {
	info := &wrapperTypeInfo[T]{vm: vm, name: name, slot: goja.NewSymbol(name)}
	info.constructor = vm.ToValue(func(call goja.ConstructorCall) *goja.Object {
		if construct == nil {
			panic(vm.NewTypeError("Illegal constructor"))
		}
		if call.NewTarget == nil {
			// ExceptionMessages::ConstructorCalledAsFunction, :208, :214.
			panic(vm.NewTypeError(failedToConstruct(name) + "Please use the 'new' operator, this DOM object constructor cannot be called as a function."))
		}
		info.associate(call.This, construct(call))
		return nil
	}).ToObject(vm)
	defineFunctionNameAndLength(vm, info.constructor, name, length)
	info.prototype = info.constructor.Get("prototype").ToObject(vm)
	_ = info.constructor.DefineDataProperty("prototype", info.prototype, goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
	_ = info.prototype.DefineDataPropertySymbol(goja.SymToStringTag, vm.ToValue(name), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	_ = vm.GlobalObject().DefineDataProperty(name, info.constructor, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	return info
}

// defineFunctionNameAndLength gives a function object its name and length
// properties.
func defineFunctionNameAndLength(vm *goja.Runtime, fn *goja.Object, name string, length int) {
	_ = fn.DefineDataProperty("name", vm.ToValue(name), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	_ = fn.DefineDataProperty("length", vm.ToValue(length), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
}

// newFunction makes a function object with a name and a length.
func newFunction(vm *goja.Runtime, name string, length int, fn func(call goja.FunctionCall) goja.Value) *goja.Object {
	object := vm.ToValue(fn).ToObject(vm)
	defineFunctionNameAndLength(vm, object, name, length)
	return object
}

// associate makes wrapper the wrapper of impl.
func (info *wrapperTypeInfo[T]) associate(wrapper *goja.Object, impl *T) {
	_ = wrapper.DefineDataPropertySymbol(info.slot, info.vm.ToValue(&scriptWrappable[T]{impl: impl, wrapper: wrapper}),
		goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
}

// wrap returns a new wrapper of impl, an object the engine made rather than
// script's `new`.
func (info *wrapperTypeInfo[T]) wrap(impl *T) *goja.Object {
	wrapper := info.vm.CreateObject(info.prototype)
	info.associate(wrapper, impl)
	return wrapper
}

// toImpl returns the object v wraps, nil when v is not a wrapper of this
// interface (V8URL::ToWrappable and the like).
func (info *wrapperTypeInfo[T]) toImpl(v goja.Value) *T {
	object, ok := v.(*goja.Object)
	if !ok {
		return nil
	}
	slot := object.GetSymbol(info.slot)
	if slot == nil {
		return nil
	}
	if wrappable, ok := slot.Export().(*scriptWrappable[T]); ok && wrappable.wrapper == object {
		return wrappable.impl
	}
	return nil
}

// operation makes the function of a member of the interface: fn runs for the
// wrapper it is called on, and any other `this` throws.
func (info *wrapperTypeInfo[T]) operation(name string, length int, fn func(impl *T, call goja.FunctionCall) goja.Value) *goja.Object {
	return newFunction(info.vm, name, length, func(call goja.FunctionCall) goja.Value {
		impl := info.toImpl(call.This)
		if impl == nil {
			panic(info.vm.NewTypeError("Illegal invocation"))
		}
		return fn(impl, call)
	})
}

// attribute defines an attribute on the prototype, read-only when set is
// nil.
func (info *wrapperTypeInfo[T]) attribute(name string, get func(impl *T) goja.Value, set func(impl *T, value goja.Value)) {
	getter := info.operation("get "+name, 0, func(impl *T, _ goja.FunctionCall) goja.Value { return get(impl) })
	var setter goja.Value
	if set != nil {
		setter = info.operation("set "+name, 1, func(impl *T, call goja.FunctionCall) goja.Value {
			set(impl, call.Argument(0))
			return goja.Undefined()
		})
	}
	_ = info.prototype.DefineAccessorProperty(name, getter, setter, goja.FLAG_TRUE, goja.FLAG_TRUE)
}

// method defines an operation on the prototype.
func (info *wrapperTypeInfo[T]) method(name string, length int, fn func(impl *T, call goja.FunctionCall) goja.Value) {
	_ = info.prototype.DefineDataProperty(name, info.operation(name, length, fn), goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
}

// staticMethod defines a static operation on the interface object.
func (info *wrapperTypeInfo[T]) staticMethod(name string, length int, fn func(call goja.FunctionCall) goja.Value) {
	_ = info.constructor.DefineDataProperty(name, newFunction(info.vm, name, length, fn), goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
}

// constant defines a constant on the interface object and on the prototype.
func (info *wrapperTypeInfo[T]) constant(name string, value int) {
	for _, object := range []*goja.Object{info.constructor, info.prototype} {
		_ = object.DefineDataProperty(name, info.vm.ToValue(value), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
}

// failedToConstruct and failedToExecute are the context the bindings put
// before an exception's message (ExceptionMessages::FailedToConstruct, :110,
// and FailedToExecute, :131, at both SHAs).
func failedToConstruct(iface string) string {
	return "Failed to construct '" + iface + "': "
}

func failedToExecute(method, iface string) string {
	return "Failed to execute '" + method + "' on '" + iface + "': "
}

// requireArgumentCount throws the bindings' TypeError when fewer than n
// arguments were passed (ExceptionMessages::NotEnoughArguments, :228, :252).
func requireArgumentCount(vm *goja.Runtime, context string, arguments []goja.Value, n int) {
	if got := len(arguments); got < n {
		plural := ""
		if n > 1 {
			plural = "s"
		}
		panic(vm.NewTypeError(fmt.Sprintf("%s%d argument%s required, but only %d present.", context, n, plural, got)))
	}
}

// isUndefined reports whether an argument is missing or undefined, which
// the bindings treat alike for an optional argument.
func isUndefined(v goja.Value) bool {
	return v == nil || goja.IsUndefined(v)
}

// toUSVString converts v to an IDL USVString: its string, a lone surrogate
// replaced by U+FFFD.
func toUSVString(v goja.Value) string {
	return v.String()
}
