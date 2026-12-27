package js

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/dop251/goja"
)

// This file is the part of Blink's bindings that the interfaces written as
// classes of their own share (URL, Blob, FileReader, Response, DOMMatrix,
// CanvasPattern, StylePropertyMapReadOnly, CSSStyleValue): the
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
	// wrapped, when set, is told of each wrapper made and the object it
	// wraps.
	wrapped func(impl *T, wrapper *goja.Object)
	// derived are the interfaces that inherit from this one (inherit): a
	// wrapper of one of them is a wrapper of this interface too.
	derived []*wrapperTypeInfo[T]
}

// scriptWrappable is what a wrapper's slot holds: the Go object and the
// wrapper it belongs to, which tells the wrapper from an object that
// inherits the slot (Object.create(wrapper)).
type scriptWrappable[T any] struct {
	impl    *T
	wrapper *goja.Object
}

// interfaceObjectFactory makes the function object of an interface: one
// that hands its `this` and arguments to construct when it runs for `new`
// (or super(), or Reflect.construct), and an undefined `this` when it is
// called as a function. It is script because goja's native constructors
// cannot tell the two apart: ConstructorCall.NewTarget is nil for a plain
// `new` as it is for a call.
var interfaceObjectFactory = goja.MustCompile("interfaceObjectFactory", `(function(construct) {
	return function() { construct.apply(new.target === undefined ? undefined : this, arguments); };
})`, false)

// newWrapperTypeInfo makes the interface name and defines it on the global
// object. Its constructor takes length arguments and wraps what construct
// returns; an interface with a nil construct cannot be constructed by script.
func newWrapperTypeInfo[T any](vm *goja.Runtime, name string, length int, construct func(arguments []goja.Value) *T) *wrapperTypeInfo[T] {
	info := &wrapperTypeInfo[T]{vm: vm, name: name, slot: goja.NewSymbol(name)}
	factory, _ := goja.AssertFunction(must(vm.RunProgram(interfaceObjectFactory)))
	info.constructor = must(factory(goja.Undefined(), vm.ToValue(func(call goja.FunctionCall) goja.Value {
		wrapper, ok := call.This.(*goja.Object)
		if construct == nil {
			// The constructor callback the bindings generate for an
			// interface without a constructor: `new` has the context,
			// a call has none (measured in Chrome 159 for Location,
			// CanvasGradient and CanvasPattern).
			context := ""
			if ok {
				context = failedToConstruct(name)
			}
			throwTypeError(vm, context+"Illegal constructor")
		}
		if !ok {
			// ExceptionMessages::ConstructorCalledAsFunction, :208, :214.
			throwTypeError(vm, failedToConstruct(name)+"Please use the 'new' operator, this DOM object constructor cannot be called as a function.")
		}
		info.associate(wrapper, construct(call.Arguments))
		return goja.Undefined()
	}))).ToObject(vm)
	defineFunctionNameAndLength(vm, info.constructor, name, length)
	info.prototype = info.constructor.Get("prototype").ToObject(vm)
	_ = info.constructor.DefineDataProperty("prototype", info.prototype, goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
	info.defineToStringTag()
	_ = vm.GlobalObject().DefineDataProperty(name, info.constructor, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	return info
}

// defineToStringTag gives the prototype its class string, the info's name.
func (info *wrapperTypeInfo[T]) defineToStringTag() {
	_ = info.prototype.DefineDataPropertySymbol(goja.SymToStringTag, info.vm.ToValue(info.name), goja.FLAG_FALSE, goja.FLAG_TRUE, goja.FLAG_FALSE)
}

// inherit makes the interface one that inherits from parent: its interface
// object and prototype inherit from parent's, and parent's members take its
// wrappers. The two wrap the same Go type, as a Blink class and its subclass
// share the fields of the base; WrapperTypeInfo::parent_class
// (platform/bindings/wrapper_type_info.h:179 @ feb46ee8, :203 @ a9f50e52).
func (info *wrapperTypeInfo[T]) inherit(parent *wrapperTypeInfo[T]) {
	_ = info.constructor.SetPrototype(parent.constructor)
	_ = info.prototype.SetPrototype(parent.prototype)
	parent.derived = append(parent.derived, info)
}

// legacyWindowAlias defines alias on the global object as the interface
// object too: the IDL's [LegacyWindowAlias].
func (info *wrapperTypeInfo[T]) legacyWindowAlias(alias string) {
	_ = info.vm.GlobalObject().DefineDataProperty(alias, info.constructor, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_FALSE)
}

// must returns v; an error is a bug in this package's own script.
func must[V any](v V, err error) V {
	if err != nil {
		panic(err)
	}
	return v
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
	if info.wrapped != nil {
		info.wrapped(impl, wrapper)
	}
}

// wrap returns a new wrapper of impl, an object the engine made rather than
// script's `new`.
func (info *wrapperTypeInfo[T]) wrap(impl *T) *goja.Object {
	wrapper := info.vm.CreateObject(info.prototype)
	info.associate(wrapper, impl)
	return wrapper
}

// toImpl returns the object v wraps, nil when v is not a wrapper of this
// interface or of one that inherits from it: the test an interface's
// generated ToWrappable makes before ToScriptWrappable
// (platform/bindings/script_wrappable.h:153 @ feb46ee8, :149 @ a9f50e52).
func (info *wrapperTypeInfo[T]) toImpl(v goja.Value) *T {
	object, ok := v.(*goja.Object)
	if !ok {
		return nil
	}
	if slot := object.GetSymbol(info.slot); slot != nil {
		if wrappable, ok := slot.Export().(*scriptWrappable[T]); ok && wrappable.wrapper == object {
			return wrappable.impl
		}
	}
	for _, derived := range info.derived {
		if impl := derived.toImpl(object); impl != nil {
			return impl
		}
	}
	return nil
}

// operation makes the function of a member of the interface: fn runs for the
// wrapper it is called on, and any other `this` throws.
func (info *wrapperTypeInfo[T]) operation(name string, length int, fn func(impl *T, call goja.FunctionCall) goja.Value) *goja.Object {
	return operationOf(info.vm, name, length, info.toImpl, fn)
}

// operationOf makes the function of an operation or of an accessor of the
// object toImpl finds for a `this`: nil is a `this` the member is not of,
// and throws.
func operationOf[T any](vm *goja.Runtime, name string, length int, toImpl func(this goja.Value) *T, fn func(impl *T, call goja.FunctionCall) goja.Value) *goja.Object {
	return newFunction(vm, name, length, func(call goja.FunctionCall) goja.Value {
		impl := toImpl(call.This)
		if impl == nil {
			throwTypeError(vm, "Illegal invocation")
		}
		return fn(impl, call)
	})
}

// attribute defines an attribute on the prototype, read-only when set is
// nil.
func (info *wrapperTypeInfo[T]) attribute(name string, get func(impl *T) goja.Value, set func(impl *T, value goja.Value)) {
	info.attributeOn(info.prototype, goja.FLAG_TRUE, name, get, set)
}

// unforgeableAttribute defines an attribute the IDL marks
// [LegacyUnforgeable]: on the wrapper itself, where script cannot redefine
// it.
func (info *wrapperTypeInfo[T]) unforgeableAttribute(wrapper *goja.Object, name string, get func(impl *T) goja.Value, set func(impl *T, value goja.Value)) {
	info.attributeOn(wrapper, goja.FLAG_FALSE, name, get, set)
}

func (info *wrapperTypeInfo[T]) attributeOn(holder *goja.Object, configurable goja.Flag, name string, get func(impl *T) goja.Value, set func(impl *T, value goja.Value)) {
	defineAttribute(info.vm, holder, configurable, name, info.toImpl, get, set)
}

// defineAttribute defines the accessor property of an attribute on holder,
// read-only when set is nil, for the object toImpl finds for a `this`.
func defineAttribute[T any](vm *goja.Runtime, holder *goja.Object, configurable goja.Flag, name string, toImpl func(this goja.Value) *T, get func(impl *T) goja.Value, set func(impl *T, value goja.Value)) {
	getter := operationOf(vm, "get "+name, 0, toImpl, func(impl *T, _ goja.FunctionCall) goja.Value { return get(impl) })
	var setter goja.Value
	if set != nil {
		setter = operationOf(vm, "set "+name, 1, toImpl, func(impl *T, call goja.FunctionCall) goja.Value {
			set(impl, call.Argument(0))
			return goja.Undefined()
		})
	}
	_ = holder.DefineAccessorProperty(name, getter, setter, configurable, goja.FLAG_TRUE)
}

// method defines an operation on the prototype.
func (info *wrapperTypeInfo[T]) method(name string, length int, fn func(impl *T, call goja.FunctionCall) goja.Value) {
	_ = info.prototype.DefineDataProperty(name, info.operation(name, length, fn), goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
}

// promiseMethod defines an operation whose return type is a promise: what
// it throws, the wrong `this` included, is the reason of a rejected promise.
func (info *wrapperTypeInfo[T]) promiseMethod(name string, length int, fn func(impl *T, call goja.FunctionCall) goja.Value) {
	operation := promiseOperation(info.vm, info.operation(name, length, fn))
	_ = info.prototype.DefineDataProperty(name, operation, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
}

// promiseOperationFactory makes the function of an operation whose return
// type is a promise: an exception of its steps is not thrown but returned
// as a rejected promise (Web IDL, "create an operation function": "if op
// has a return type that is a promise type", the exception is the reason of
// a new rejected promise). It is a method, which script cannot construct.
var promiseOperationFactory = goja.MustCompile("promiseOperationFactory", `(function(operation) {
	var reject = Promise.reject.bind(Promise);
	return ({
		f() { try { return operation.apply(this, arguments); } catch (e) { return reject(e); } }
	}).f;
})`, false)

// promiseOperation returns operation as one whose return type is a promise,
// with operation's name and length.
func promiseOperation(vm *goja.Runtime, operation *goja.Object) *goja.Object {
	factory, _ := goja.AssertFunction(must(vm.RunProgram(promiseOperationFactory)))
	wrapped := must(factory(goja.Undefined(), operation)).ToObject(vm)
	defineFunctionNameAndLength(vm, wrapped, operation.Get("name").String(), int(operation.Get("length").ToInteger()))
	return wrapped
}

// iterationPair is the key and the value of one entry of a pair iterable.
type iterationPair struct{ key, value goja.Value }

// pairIterable defines the members of an interface the IDL declares
// `iterable<K, V>`: entries (which is @@iterator too), forEach, keys and
// values. pairsOf returns the entries when an iteration starts, and the
// iteration goes over those. Mirrors PairSyncIterable
// (bindings/core/v8/iterable.h:204 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :192 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (info *wrapperTypeInfo[T]) pairIterable(pairsOf func(impl *T) []iterationPair) {
	vm := info.vm
	iterators := newPairIteratorTypeInfo(vm, info.name)
	iteratorMethod := func(name string, item func(iterationPair) goja.Value) {
		info.method(name, 0, func(impl *T, _ goja.FunctionCall) goja.Value {
			return iterators.wrap(&pairIterator{pairs: pairsOf(impl), item: item})
		})
	}

	iteratorMethod("entries", func(pair iterationPair) goja.Value { return vm.NewArray(pair.key, pair.value) })
	_ = info.prototype.DefineDataPropertySymbol(goja.SymIterator, info.prototype.Get("entries"), goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	// PairSyncIterationSource::ForEach (iterable.h:105 @ feb46ee8, :93 @
	// a9f50e52).
	info.method("forEach", 1, func(impl *T, call goja.FunctionCall) goja.Value {
		context := failedToExecute("forEach", info.name)
		requireArgumentCount(vm, context, call.Arguments, 1)
		callback, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			throwTypeError(vm, context+"parameter 1 is not of type 'Function'.")
		}
		for _, pair := range pairsOf(impl) {
			if _, err := callback(call.Argument(1), pair.value, pair.key, call.This); err != nil {
				panic(err)
			}
		}
		return goja.Undefined()
	})
	iteratorMethod("keys", func(pair iterationPair) goja.Value { return pair.key })
	iteratorMethod("values", func(pair iterationPair) goja.Value { return pair.value })
}

// pairIterator is an iterator of a pair iterable: the entries it has not
// returned yet, and what it returns of one (SyncIteratorBase::Kind).
type pairIterator struct {
	pairs []iterationPair
	item  func(iterationPair) goja.Value
}

// iteratorPrototype returns %IteratorPrototype%.
var iteratorPrototype = goja.MustCompile("iteratorPrototype",
	`Object.getPrototypeOf(Object.getPrototypeOf([][Symbol.iterator]()))`, false)

// newPairIteratorTypeInfo makes the iterator objects of the interface
// iterable. Their prototype is not an interface prototype object: it
// inherits from %IteratorPrototype% and no interface object leads to it
// (Web IDL, "iterator prototype object").
func newPairIteratorTypeInfo(vm *goja.Runtime, iterable string) *wrapperTypeInfo[pairIterator] {
	name := iterable + " Iterator"
	info := &wrapperTypeInfo[pairIterator]{vm: vm, name: name, slot: goja.NewSymbol(name)}
	info.prototype = vm.CreateObject(must(vm.RunProgram(iteratorPrototype)).ToObject(vm))
	info.defineToStringTag()
	info.method("next", 0, func(iterator *pairIterator, _ goja.FunctionCall) goja.Value {
		value, done := goja.Undefined(), len(iterator.pairs) == 0
		if !done {
			value = iterator.item(iterator.pairs[0])
			iterator.pairs = iterator.pairs[1:]
		}
		// ESCreateIterResultObject defines done first.
		result := vm.NewObject()
		_ = result.Set("done", done)
		_ = result.Set("value", value)
		return result
	})
	return info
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

// throwTypeError throws a TypeError with message. (goja's NewTypeError takes
// a format, which a message that quotes script's own text is not.)
func throwTypeError(vm *goja.Runtime, message string) {
	panic(vm.NewTypeError("%s", message))
}

// failedToConstruct, failedToExecute and failedToSet are the context the
// bindings put before an exception's message
// (ExceptionMessages::FailedToConstruct, :110, FailedToExecute, :131, and
// FailedToSet, :147, at both SHAs).
func failedToConstruct(iface string) string {
	return "Failed to construct '" + iface + "': "
}

func failedToExecute(method, iface string) string {
	return "Failed to execute '" + method + "' on '" + iface + "': "
}

func failedToSet(property, iface string) string {
	return "Failed to set the '" + property + "' property on '" + iface + "': "
}

// requireArgumentCount throws the bindings' TypeError when fewer than n
// arguments were passed (ExceptionMessages::NotEnoughArguments, :228, :252).
func requireArgumentCount(vm *goja.Runtime, context string, arguments []goja.Value, n int) {
	if got := len(arguments); got < n {
		plural := ""
		if n > 1 {
			plural = "s"
		}
		throwTypeError(vm, fmt.Sprintf("%s%d argument%s required, but only %d present.", context, n, plural, got))
	}
}

// isUndefined reports whether an argument is missing or undefined, which
// the bindings treat alike for an optional argument.
func isUndefined(v goja.Value) bool {
	return v == nil || goja.IsUndefined(v)
}

// isUndefinedOrNull reports whether v is undefined, missing or null.
func isUndefinedOrNull(v goja.Value) bool {
	return isUndefined(v) || goja.IsNull(v)
}

// toDOMString converts v to an IDL DOMString, which keeps a lone surrogate.
// The conversion is ECMAScript's ToString
// (NativeValueTraits<IDLUSVStringBase>::NativeValue,
// bindings/core/v8/native_value_traits_impl.h:425 @ feb46ee8, :444 @
// a9f50e52, and of IDLStringBase, :363, :382), which throws for a Symbol,
// also one an object's toString returns: V8's kSymbolToString
// (src/common/message-template.h:372 @ v8 f2f87d77, :379 @ v8 656758a0, the
// revisions of DEPS @ feb46ee8 and @ a9f50e52), after context.
func toDOMString(vm *goja.Runtime, context string, v goja.Value) goja.String {
	defer addConversionContext(vm, context)
	switch s := v.ToString().(type) {
	case goja.String:
		return s
	case *goja.Symbol:
		throwTypeError(vm, context+"Cannot convert a Symbol value to a string")
	}
	// goja's ToString leaves a number, a boolean, null and undefined as they
	// are.
	return vm.ToValue(v.String()).(goja.String)
}

// toUSVString converts v to an IDL USVString: its DOMString, a lone surrogate
// replaced by U+FFFD, which is what a Go string holds of a DOMString and a
// ByteString too.
func toUSVString(vm *goja.Runtime, context string, v goja.Value) string {
	return toDOMString(vm, context, v).String()
}

// toUnrestrictedDouble converts v to an IDL unrestricted double: ECMAScript's
// ToNumber, NaN and the infinities included (NativeValueTraits<
// IDLUnrestrictedDouble>). ToNumber throws for a Symbol and a BigInt, also one
// an object's valueOf returns, after context; what valueOf itself throws is
// not changed.
func toUnrestrictedDouble(vm *goja.Runtime, context string, v goja.Value) float64 {
	defer addConversionContext(vm, context)
	return v.ToFloat()
}

// addConversionContext, deferred in a conversion, puts context before the
// message of a TypeError the conversion itself throws, and throws on what
// script throws in it as it is. goja panics with a type it does not export
// for some errors of its own, with the error's object for that of an object
// that does not become a primitive value (V8's kCannotConvertToPrimitive,
// src/common/message-template.h:76 @ v8 f2f87d77), and with a *goja.Exception
// for what a function of script's throws. A built-in that the conversion calls
// (the toString of an array with such an object in it) panics as the
// conversion does, and so gets the context too, which in Chrome it does not.
func addConversionContext(vm *goja.Runtime, context string) {
	const noPrimitive = "Cannot convert object to primitive value"
	thrown := recover()
	if thrown == nil {
		return
	}
	if object, ok := thrown.(*goja.Object); ok {
		if message := object.Get("message"); message != nil && message.String() == noPrimitive {
			throwTypeError(vm, context+noPrimitive)
		}
	}
	if fmt.Sprintf("%T", thrown) == "goja.typeError" {
		throwTypeError(vm, context+fmt.Sprint(thrown))
	}
	panic(thrown)
}

// isArray is v8::Value::IsArray: a proxy of an array is not one.
func isArray(object *goja.Object) bool { return object.ClassName() == "Array" }

// forEachInSequence converts v to an IDL sequence, calling each for every
// element in order: an array's by index, whatever its @@iterator is, and
// another object's by its @@iterator (NativeValueTraits<IDLSequence<T>>::
// NativeValue, bindings/core/v8/native_value_traits_impl.h:1023 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A value that is not iterable
// throws the bindings' TypeError.
func forEachInSequence(vm *goja.Runtime, context string, v goja.Value, each func(element goja.Value)) {
	object, ok := v.(*goja.Object)
	if ok && isArray(object) {
		for i := int64(0); i < object.Get("length").ToInteger(); i++ {
			element := object.Get(strconv.FormatInt(i, 10))
			if element == nil {
				element = goja.Undefined()
			}
			each(element)
		}
		return
	}
	if ok {
		_, ok = goja.AssertFunction(object.GetSymbol(goja.SymIterator))
	}
	if !ok {
		throwTypeError(vm, context+"The provided value cannot be converted to a sequence.")
	}
	vm.ForOf(object, func(element goja.Value) bool {
		each(element)
		return true
	})
}

// dictionary is a value being converted to the IDL dictionary name: the
// object whose members are read, and the context of the errors reading them
// throws.
type dictionary struct {
	vm      *goja.Runtime
	context string
	name    string
	object  *goja.Object
}

// toDictionary converts v to the IDL dictionary name. Undefined and null
// are the dictionary with no member set, which is nil; any other value that
// is not an object throws.
func toDictionary(vm *goja.Runtime, context, name string, v goja.Value) *dictionary {
	if isUndefinedOrNull(v) {
		return nil
	}
	object, ok := v.(*goja.Object)
	if !ok {
		throwTypeError(vm, context+"The provided value is not of type '"+name+"'.")
	}
	return &dictionary{vm: vm, context: context, name: name, object: object}
}

// inherited is d as name, a dictionary its own inherits from, whose members
// are read, and named in exceptions, as that dictionary's.
func (d *dictionary) inherited(name string) *dictionary {
	if d == nil {
		return nil
	}
	parent := *d
	parent.name = name
	return &parent
}

// get returns the value of a member, undefined when it is not set, as every
// member of the dictionary with no member set (nil) is.
func (d *dictionary) get(member string) goja.Value {
	if d == nil {
		return goja.Undefined()
	}
	return d.object.Get(member)
}

// memberContext is the context of an exception converting a member's value
// throws.
func (d *dictionary) memberContext(member string) string {
	return d.context + "Failed to read the '" + member + "' property from '" + d.name + "': "
}

// throwForMember throws the TypeError of a member whose value cannot be
// converted to its type.
func (d *dictionary) throwForMember(member, message string) {
	throwTypeError(d.vm, d.memberContext(member)+message)
}

// stringMember reads a member whose type is an IDL string: its string, and
// whether the member is set.
func (d *dictionary) stringMember(member string) (value string, isSet bool) {
	v := d.get(member)
	if isUndefined(v) {
		return "", false
	}
	return toUSVString(d.vm, d.memberContext(member), v), true
}

// enumMember reads a member whose type is the IDL enum enumType, none of
// whose values is the empty string: "" when the member is not set. A value
// that is not one of values throws.
func (d *dictionary) enumMember(member, enumType string, values ...string) string {
	value, isSet := d.stringMember(member)
	if !isSet {
		return ""
	}
	if !slices.Contains(values, value) {
		d.throwForMember(member, "The provided value '"+value+"' is not a valid enum value of type "+enumType+".")
	}
	return value
}

// byteStringMember reads a member whose type is the IDL ByteString: its
// string, and whether the member is set. A string with a code unit above
// 0xFF throws (NativeValueTraits<IDLByteStringBase>::NativeValue,
// bindings/core/v8/native_value_traits_impl.h:330 @ feb46ee8, :349 @
// a9f50e52).
func (d *dictionary) byteStringMember(member string) (value string, isSet bool) {
	value, isSet = d.stringMember(member)
	for _, r := range value {
		if r > 0xFF {
			d.throwForMember(member, "String contains non ISO-8859-1 code point.")
		}
	}
	return value, isSet
}

// unrestrictedDoubleMember reads a member whose type is the IDL unrestricted
// double: ECMAScript's ToNumber of its value, NaN and the infinities
// included, and whether the member is set.
func (d *dictionary) unrestrictedDoubleMember(member string) (value float64, isSet bool) {
	v := d.get(member)
	if isUndefined(v) {
		return 0, false
	}
	return toUnrestrictedDouble(d.vm, d.memberContext(member), v), true
}

// booleanMember reads a member whose type is the IDL boolean: ECMAScript's
// ToBoolean of its value, and whether the member is set.
func (d *dictionary) booleanMember(member string) (value, isSet bool) {
	v := d.get(member)
	if isUndefined(v) {
		return false, false
	}
	return v.ToBoolean(), true
}
