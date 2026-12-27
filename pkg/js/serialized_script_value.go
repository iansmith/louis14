package js

import (
	"fmt"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"louis14/pkg/html"

	"github.com/dop251/goja"
	"github.com/iansmith/catherine/jsbinding"
)

// This file is the structured clone of a message: what
// V8ScriptValueSerializer and V8ScriptValueDeserializer
// (bindings/core/v8/serialization/v8_script_value_serializer.cc) do over V8's
// ValueSerializer and ValueDeserializer (src/objects/value-serializer.cc in
// V8). The serialized form in between is not observable, so there is none: the
// clone is made in the receiving runtime as the source is read.
//
// Lines are cited at two revisions. Those of v8_script_value_serializer.cc
// and of serialized_script_value.cc beside it are @
// feb46ee808abee961e9321277b70b55697d3f8ad, then @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; those of value-serializer.cc are
// @ V8 f2f87d7723b08e31fde6cca9148937ce907309cf, then @ V8
// 656758a06c15addc37d10be10801718391848998, which the DEPS of the two name.
//
// Not ported: the [Serializable] and [Transferable] interfaces (Blob,
// DOMMatrix, ImageBitmap, MessagePort and so on), which throw as the other
// interfaces do.

// cloneIntrinsics are the built-in functions of a runtime a clone uses, as
// they were before any script ran: what script does to Map or Map.prototype
// does not change the clone of a Map. frozenArray is MessageEvent's
// (messageEvent.ports).
type cloneIntrinsics struct {
	vm        *goja.Runtime
	functions map[string]goja.Callable
	// hasOwnProperty and objectToString are %Object.prototype%'s
	// hasOwnProperty and toString, and iteratorPrototype is
	// %IteratorPrototype%.
	hasOwnProperty                    goja.Callable
	objectToString, iteratorPrototype *goja.Object
}

// cloneIntrinsicsProgram makes the functions of cloneIntrinsics. What they
// use when they are called was read here.
var cloneIntrinsicsProgram = goja.MustCompile("cloneIntrinsics", `(function () {
	var uncurry = Function.prototype.bind.bind(Function.prototype.call);
	var getterOf = (prototype, key) => uncurry(Object.getOwnPropertyDescriptor(prototype, key).get);
	var getPrototypeOf = Object.getPrototypeOf, getOwnPropertyDescriptor = Object.getOwnPropertyDescriptor;
	var defineProperty = Object.defineProperty, freeze = Object.freeze, setPrototypeOf = Object.setPrototypeOf, newInstance = Reflect.construct, toString = String;
	// A list to fill by index: no setter script gave Array.prototype sees it.
	var newList = () => setPrototypeOf([], null);
	var hasOwn = uncurry(Object.prototype.hasOwnProperty);
	var mapForEach = uncurry(Map.prototype.forEach), mapSet = uncurry(Map.prototype.set);
	var setForEach = uncurry(Set.prototype.forEach), setAdd = uncurry(Set.prototype.add);
	var typedArrayPrototype = getPrototypeOf(Uint8Array.prototype);
	var typedArrayName = getterOf(typedArrayPrototype, Symbol.toStringTag);
	var typedArrayView = ["buffer", "byteOffset", "length"].map(key => getterOf(typedArrayPrototype, key));
	var dataView = ["buffer", "byteOffset", "byteLength"].map(key => getterOf(DataView.prototype, key));
	var domExceptionName = getterOf(DOMException.prototype, "name"), domExceptionMessage = getterOf(DOMException.prototype, "message");
	var errors = {__proto__: null, EvalError, RangeError, ReferenceError, SyntaxError, TypeError, URIError};
	var constructors = {...errors, Date, RegExp, Map, Set, Error, DataView,
		Int8Array, Uint8Array, Uint8ClampedArray, Int16Array, Uint16Array, Int32Array, Uint32Array, Float32Array, Float64Array,
		BigInt64Array, BigUint64Array};
	// The value of an own data property in an array, an empty one for any other.
	var ownData = (object, key) => { var d = getOwnPropertyDescriptor(object, key); return d && hasOwn(d, "value") ? [d.value] : []; };
	return {
		frozenArray: () => freeze([]),
		construct: (name, ...args) => newInstance(constructors[name], args),
		sourceText: uncurry(Function.prototype.toString),
		primitiveNumber: uncurry(Number.prototype.valueOf),
		primitiveString: uncurry(String.prototype.valueOf),
		primitiveBoolean: uncurry(Boolean.prototype.valueOf),
		primitiveBigInt: uncurry(BigInt.prototype.valueOf),
		time: uncurry(Date.prototype.getTime),
		regExpSource: getterOf(RegExp.prototype, "source"),
		regExpFlags: getterOf(RegExp.prototype, "flags"),
		// The keys and values in turn.
		mapEntries: map => { var n = 0, entries = newList(); mapForEach(map, (value, key) => { entries[n++] = key; entries[n++] = value; }); return entries; },
		setValues: set => { var n = 0, values = newList(); setForEach(set, value => { values[n++] = value; }); return values; },
		mapSet, setAdd,
		// An array buffer view as its constructor's name and arguments. Only the buffer of a DataView can be read
		// once that is detached.
		view: object => {
			var name = typedArrayName(object), getters = typedArrayView;
			if (name === undefined) { name = "DataView"; getters = dataView; }
			var buffer = getters[0](object);
			try { return [name, buffer, getters[1](object), getters[2](object)]; } catch (e) { return [name, buffer]; }
		},
		// The constructor an error's name stands for.
		errorConstructor: error => { var name = toString(error.name); return errors[name] ? name : "Error"; },
		// The name and message of a DOMException, whose getters throw for any other object.
		domException: object => { try { return [domExceptionName(object), domExceptionMessage(object)]; } catch (e) { return []; } },
		ownData, ownSymbols: Object.getOwnPropertySymbols,
		keys: Object.keys, get: (object, key) => object[key],
		defineData: (object, key, value) => { defineProperty(object, key, {__proto__: null, value, writable: true, enumerable: true, configurable: true}); },
	};
})()`, false)

// newCloneIntrinsics returns the intrinsics of vm, in which no script has run
// yet.
func newCloneIntrinsics(vm *goja.Runtime) *cloneIntrinsics {
	functions := must(vm.RunProgram(cloneIntrinsicsProgram)).ToObject(vm)
	object := vm.NewObject()
	intrinsics := &cloneIntrinsics{
		vm: vm, functions: make(map[string]goja.Callable),
		objectToString:    object.Get("toString").ToObject(vm),
		iteratorPrototype: must(vm.RunProgram(iteratorPrototype)).ToObject(vm),
	}
	intrinsics.hasOwnProperty, _ = goja.AssertFunction(object.Get("hasOwnProperty"))
	for _, name := range functions.Keys() {
		intrinsics.functions[name], _ = goja.AssertFunction(functions.Get(name))
	}
	return intrinsics
}

// call calls the function name with arguments. What it throws, a getter of
// script's own included, is thrown on.
func (i *cloneIntrinsics) call(name string, arguments ...goja.Value) goja.Value {
	value, err := i.functions[name](goja.Undefined(), arguments...)
	if err != nil {
		panic(err)
	}
	return value
}

// construct returns a new object of the built-in class name.
func (i *cloneIntrinsics) construct(name string, arguments ...goja.Value) goja.Value {
	return i.call("construct", append([]goja.Value{i.vm.ToValue(name)}, arguments...)...)
}

// list calls the function name, whose result is an array, and returns the
// array's elements.
func (i *cloneIntrinsics) list(name string, arguments ...goja.Value) []goja.Value {
	var elements []goja.Value
	forEachInSequence(i.vm, "", i.call(name, arguments...), func(element goja.Value) { elements = append(elements, element) })
	return elements
}

// hasOwn reports whether object has a property key of its own.
func (i *cloneIntrinsics) hasOwn(object *goja.Object, key goja.Value) bool {
	return must(i.hasOwnProperty(object, key)).ToBoolean()
}

// ownData returns the value of object's own property key, and whether it has
// one that is a data property.
func (i *cloneIntrinsics) ownData(object *goja.Object, key goja.Value) (goja.Value, bool) {
	if value := i.list("ownData", object, key); len(value) > 0 {
		return value[0], true
	}
	return nil, false
}

// maxCloneDepth is how deeply objects may be nested in a message: V8 throws
// its stack overflow RangeError where the native stack ends.
const maxCloneDepth = 10000

// structuredCloner clones values of the runtime of ctx, the sender's, into
// the runtime of target.
type structuredCloner struct {
	ctx     *domContext
	context string
	from    *cloneIntrinsics
	to      *cloneIntrinsics
	// clones holds the clone of each object met so far (ValueSerializer's
	// id_map_): an object met twice, in a cycle too, has one clone.
	clones map[*goja.Object]*goja.Object
	depth  int
	// unreadable is whether the message has something that Chrome writes and
	// cannot read again, which makes null of the whole of it.
	unreadable bool
}

// structuredClone returns the clone of message in the runtime of target, with
// the array buffers of transfer moved there. What cannot be cloned or
// transferred throws a DataCloneError, after context, and leaves the buffers
// as they were. Mirrors V8ScriptValueSerializer::Serialize: PrepareTransfer
// (:334, :325), the value, FinalizeTransfer (:347, :346).
func (ctx *domContext) structuredClone(context string, message goja.Value, transfer []*goja.Object, target *Engine) goja.Value {
	_, isObject := message.(*goja.Object)
	_, isSymbol := message.(*goja.Symbol)
	if !isObject && !isSymbol && len(transfer) == 0 {
		return message // its own clone (clone), with no need of the intrinsics
	}
	c := &structuredCloner{
		ctx: ctx, context: context,
		from: ctx.engine.cloneIntrinsics, to: target.cloneIntrinsics,
		clones: make(map[*goja.Object]*goja.Object),
	}
	buffers := c.prepareTransfer(transfer)
	clone := c.clone(message)
	// SerializedScriptValue::TransferArrayBufferContents
	// (serialized_script_value.cc:618-630, :612-626).
	for index, buffer := range buffers {
		if buffer.Detached() {
			c.throwDataCloneError(fmt.Sprintf("ArrayBuffer at index %d is already detached.", index))
		}
	}
	for _, buffer := range buffers {
		buffer.Detach()
	}
	if c.unreadable {
		return goja.Null()
	}
	return clone
}

// prepareTransfer gives each buffer of transfer its clone, over the same
// bytes, and returns the buffers. Mirrors SerializedScriptValue::
// ExtractTransferables (serialized_script_value.cc:586, :560), and the
// serializer's test for a buffer listed twice (:143, :131).
func (c *structuredCloner) prepareTransfer(transfer []*goja.Object) []goja.ArrayBuffer {
	buffers := make([]goja.ArrayBuffer, len(transfer))
	for index, object := range transfer {
		if object.ExportType() != arrayBufferType {
			c.throwDataCloneError(fmt.Sprintf("Value at index %d does not have a transferable type.", index))
		}
		buffers[index] = object.Export().(goja.ArrayBuffer)
	}
	for index, object := range transfer {
		if c.clones[object] != nil {
			c.throwDataCloneError(fmt.Sprintf("ArrayBuffer at index %d is a duplicate of an earlier ArrayBuffer.", index))
		}
		c.clones[object] = c.to.vm.ToValue(c.to.vm.NewArrayBuffer(buffers[index].Bytes())).ToObject(c.to.vm)
	}
	return buffers
}

// throwDataCloneError throws a DataCloneError (V8ScriptValueSerializer::
// ThrowDataCloneError, :940, :943).
func (c *structuredCloner) throwDataCloneError(message string) {
	c.ctx.throwNamedError("DataCloneError", c.context+message)
}

// throwNotCloneable throws for a value no clone can be made of, which what
// describes (kDataCloneError, "%s could not be cloned.").
func (c *structuredCloner) throwNotCloneable(what string) {
	c.throwDataCloneError(what + " could not be cloned.")
}

// clone returns the clone of value. A primitive belongs to no runtime, and is
// its own.
func (c *structuredCloner) clone(value goja.Value) goja.Value {
	object, ok := value.(*goja.Object)
	if !ok {
		if symbol, ok := value.(*goja.Symbol); ok {
			c.throwNotCloneable("Symbol(" + symbol.String() + ")")
		}
		return value
	}
	if clone := c.clones[object]; clone != nil {
		return clone
	}
	if c.depth++; c.depth > maxCloneDepth {
		panic(c.from.construct("RangeError", c.from.vm.ToValue("Maximum call stack size exceeded")))
	}
	defer func() { c.depth-- }()
	return c.cloneObject(object)
}

// add makes clone the clone of object before what is in object is cloned.
func (c *structuredCloner) add(object *goja.Object, clone goja.Value) *goja.Object {
	c.clones[object] = clone.ToObject(c.to.vm)
	return c.clones[object]
}

// cloneObject returns the clone of an object met for the first time. The
// cases are those of V8's ValueSerializer::WriteJSReceiver (:611, :587), told
// apart by goja's class names and Go types, which script cannot change, as
// it can an object's prototype and class string; a platform object is
// V8ScriptValueSerializer::WriteHostObject's (:956, :959), whose message
// names the interface.
func (c *structuredCloner) cloneObject(object *goja.Object) *goja.Object {
	if c.ctx.isWindow(object) {
		c.throwNotCloneable("#<Window>")
	}
	if isProxyIn(c.ctx.documentProxies, object) {
		c.throwNotCloneable("HTMLDocument object")
	}
	// None of the generated interfaces is serializable. What implements one
	// says which it is.
	if impl := c.ctx.bindings.Unwrap(object); impl != nil {
		c.throwNotCloneable(impl.(jsbinding.ScriptWrappable).InterfaceName() + " object")
	}
	kind := object.ExportType()
	switch {
	case kind.Implements(dynamicObjectType):
		c.throwNotCloneable(platformInterfaceName(object.Export()) + " object")
	case kind == proxyType:
		c.throwNotCloneable(c.describeProxy(object))
	}
	if _, isFunction := goja.AssertFunction(object); isFunction {
		c.throwNotCloneable(c.from.call("sourceText", object).String())
	}

	switch class := object.ClassName(); class {
	case "Array":
		clone := c.add(object, c.to.vm.NewArray())
		_ = clone.Set("length", object.Get("length"))
		return c.cloneProperties(object, clone)
	case "Date":
		return c.add(object, c.to.construct(class, c.from.call("time", object)))
	case "RegExp":
		return c.add(object, c.to.construct(class, c.from.call("regExpSource", object), c.from.call("regExpFlags", object)))
	case "Number", "String", "Boolean":
		return c.add(object, c.from.call("primitive"+class, object))
	case "Error":
		// A DOMException is a platform object, cloned by its name and message
		// (V8ScriptValueSerializer::WriteDOMObject,
		// v8_script_value_serializer.cc:840-849, and
		// V8ScriptValueDeserializer::ReadDOMObject,
		// v8_script_value_deserializer.cc:813-822, both @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). They are written as UTF-8,
		// and a surrogate that is not half of a pair cannot be read from that
		// (WriteUTF8String, :416-420, ReadUTF8String, :454-466, both @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		if exception := c.from.list("domException", object); len(exception) > 0 {
			name, message := jsbinding.ToDOMString[string](c.ctx.bindings, exception[0]), jsbinding.ToDOMString[string](c.ctx.bindings, exception[1])
			c.unreadable = c.unreadable || !utf8.ValidString(name) || !utf8.ValidString(message)
			return c.add(object, jsbinding.NewDOMException(c.to.vm, name, message))
		}
		return c.cloneError(object)
	case "Arguments":
		c.throwNotCloneable(c.describe(object, class))
	}
	switch kind {
	case bigIntType:
		return c.add(object, c.from.call("primitiveBigInt", object))
	case arrayBufferType:
		buffer := object.Export().(goja.ArrayBuffer)
		if buffer.Detached() {
			c.throwDataCloneError("An ArrayBuffer is detached and could not be cloned.")
		}
		return c.add(object, newArrayBuffer(c.to.vm, buffer.Bytes()))
	case mapType:
		entries, clone := c.from.list("mapEntries", object), c.add(object, c.to.construct("Map"))
		for i := 0; i < len(entries); i += 2 {
			key := c.clone(entries[i])
			c.to.call("mapSet", clone, key, c.clone(entries[i+1]))
		}
		return clone
	case setType:
		values, clone := c.from.list("setValues", object), c.add(object, c.to.construct("Set"))
		for _, value := range values {
			c.to.call("setAdd", clone, c.clone(value))
		}
		return clone
	}
	implementation := implementationType(object)
	if kind.Kind() == reflect.Slice || implementation == "*goja.dataViewObject" {
		view := c.from.list("view", object)
		view[1] = c.clone(view[1])
		return c.add(object, c.to.construct(view[0].String(), view[1:]...))
	}
	if className, ok := uncloneableClassNames[implementation]; ok {
		c.throwNotCloneable(c.describe(object, className))
	}
	if name := c.wrappedInterfaceName(object); name != "" {
		c.throwNotCloneable(name + " object")
	}
	return c.cloneProperties(object, c.add(object, c.to.vm.NewObject()))
}

// The types goja exports the objects of a kind as (goja.Object.ExportType).
var (
	dynamicObjectType = reflect.TypeFor[goja.DynamicObject]()
	proxyType         = reflect.TypeFor[goja.Proxy]()
	bigIntType        = reflect.TypeFor[*big.Int]()
	arrayBufferType   = reflect.TypeFor[goja.ArrayBuffer]()
	mapType           = reflect.TypeFor[[][2]any]()
	setType           = reflect.TypeFor[[]any]()
)

// implementationType is the name of goja's Go type of object. For the kinds
// of object that goja.Object has no other way to tell from a plain one it
// stands in for the instance type of V8's map, which WriteJSReceiver
// switches on.
func implementationType(object *goja.Object) string {
	return reflect.ValueOf(object).Elem().FieldByIndex(implementationField.Index).Elem().Type().String()
}

var implementationField, _ = reflect.TypeFor[goja.Object]().FieldByName("self")

// uncloneableClassNames has the implementation types of the built-in objects
// with internal slots V8 does not clone, and the class name V8 has for each
// (JSReceiver::class_name). The wrapper of a BigInt has the type of a
// Symbol's.
var uncloneableClassNames = map[string]string{
	"*goja.weakMapObject":          "WeakMap",
	"*goja.weakSetObject":          "WeakSet",
	"*goja.Promise":                "Object",
	"*goja.primitiveValueObject":   "Symbol",
	"*goja.generatorObject":        "Generator",
	"*goja.arrayIterObject":        "Array Iterator",
	"*goja.mapIterObject":          "Map Iterator",
	"*goja.setIterObject":          "Set Iterator",
	"*goja.stringIterObject":       "Object",
	"*goja.regExpStringIterObject": "Object",
}

// describe is how V8 prints object, whose class name is className, in the
// message: by the constructor it finds, unless object has a toString other
// than Object's, and else by its class string. No getter runs. Mirrors
// Object::NoSideEffectsToMaybeString and NoSideEffectsToString
// (src/objects/objects.cc:576, :716 @ V8
// f2f87d7723b08e31fde6cca9148937ce907309cf, :578, :715 @ V8
// 656758a06c15addc37d10be10801718391848998). A function's own name property
// stands in for the name V8 keeps beside it.
func (c *structuredCloner) describe(object *goja.Object, className string) string {
	if c.from.objectToString.SameAs(c.dataProperty(object, c.from.vm.ToValue("toString"))) {
		constructor := c.dataProperty(object, c.from.vm.ToValue("constructor"))
		if _, isFunction := goja.AssertFunction(constructor); isFunction {
			if name, ok := c.dataProperty(constructor.(*goja.Object), c.from.vm.ToValue("name")).(goja.String); ok && name.Length() > 0 {
				return "#<" + name.String() + ">"
			}
		}
	}
	if tag, ok := c.dataProperty(object, goja.SymToStringTag).(goja.String); ok {
		className = tag.String()
	}
	return "[object " + className + "]"
}

// dataProperty returns the value of the data property key of object or of its
// prototype chain, undefined for none and for an accessor. Mirrors
// JSReceiver::GetDataProperty, which stops at a proxy. %IteratorPrototype%
// has a constructor accessor in V8 and nothing in goja.
func (c *structuredCloner) dataProperty(object *goja.Object, key goja.Value) goja.Value {
	for ; object != nil && object.ExportType() != proxyType; object = object.Prototype() {
		if c.from.hasOwn(object, key) {
			if value, ok := c.from.ownData(object, key); ok {
				return value
			}
			break
		}
		if object == c.from.iteratorPrototype && key.String() == "constructor" {
			break
		}
	}
	return goja.Undefined()
}

// cloneProperties clones the own enumerable properties of object that have a
// string for a name into clone, and returns it. The names are listed before
// the first getter runs; a property that is no longer object's own by its
// turn is left out (ValueSerializer::WriteJSObjectPropertiesSlow, :1306,
// :1283).
func (c *structuredCloner) cloneProperties(object, clone *goja.Object) *goja.Object {
	keys := object.Keys()
	if slices.ContainsFunc(keys, func(key string) bool { return strings.ContainsRune(key, utf8.RuneError) }) {
		// A name can have a surrogate that is not half of a pair, which a Go
		// string has not.
		for _, key := range c.from.list("keys", object) {
			if c.from.hasOwn(object, key) {
				c.to.call("defineData", clone, key, c.clone(c.from.call("get", object, key)))
			}
		}
		return clone
	}
	for _, key := range keys {
		if c.from.hasOwn(object, c.from.vm.ToValue(key)) {
			defineDataProperty(clone, key, c.clone(object.Get(key)))
		}
	}
	return clone
}

// cloneError clones an error: its class by its name, and its own message,
// cause and stack (ValueSerializer::WriteJSError, :1152, :1116). Its other
// properties are lost.
func (c *structuredCloner) cloneError(object *goja.Object) *goja.Object {
	clone := c.to.construct(c.from.call("errorConstructor", object).String()).ToObject(c.to.vm)
	define := func(name string, value goja.Value) {
		_ = clone.DefineDataProperty(name, value, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	}
	if message, ok := c.from.ownData(object, c.from.vm.ToValue("message")); ok {
		define("message", toDOMString(c.from.vm, c.context, message))
	}
	c.add(object, clone)
	if cause, ok := c.from.ownData(object, c.from.vm.ToValue("cause")); ok {
		define("cause", c.clone(cause))
	}
	if stack, ok := object.Get("stack").(goja.String); ok {
		define("stack", stack)
	}
	return clone
}

// describeProxy is how V8 prints a proxy in the message, which is how it
// prints a function, or the object its class string is of.
func (c *structuredCloner) describeProxy(object *goja.Object) string {
	target := object
	for target != nil && target.ExportType() == proxyType {
		target = target.Export().(goja.Proxy).Target()
	}
	if target == nil {
		return "#<Object>"
	}
	if _, isFunction := goja.AssertFunction(target); isFunction {
		return c.from.call("sourceText", target).String()
	}
	if isArray(target) {
		return "[object Object]"
	}
	return "#<Object>"
}

// wrappedInterfaceName returns the name of the interface object is a wrapper
// of (wrapperTypeInfo), or "": the slot that holds what it wraps is named for
// it.
func (c *structuredCloner) wrappedInterfaceName(object *goja.Object) string {
	for _, slot := range c.from.list("ownSymbols", object) {
		value, ok := c.from.ownData(object, slot)
		if !ok || value.ExportType() == nil {
			continue
		}
		if wrapped, ok := value.Export().(interface {
			isWrapper(object *goja.Object) bool
		}); ok && wrapped.isWrapper(object) {
			return slot.String()
		}
	}
	return ""
}

// isWrapper reports whether object is the wrapper the slot was made for.
func (w *scriptWrappable[T]) isWrapper(object *goja.Object) bool { return w.wrapper == object }

// platformInterfaceName is the interface of a platform object that is one of
// goja's dynamic objects, whose implementation is impl. As everywhere in
// louis14 an HTML element is an HTMLElement.
func platformInterfaceName(impl any) string {
	switch impl := impl.(type) {
	case *elementAccessor:
		switch {
		case impl.node.Type == html.TextNode:
			return "Text"
		case impl.node.NamespaceURI() == html.SVGNamespaceURI:
			return "SVGElement"
		}
		return "HTMLElement"
	case *styleAccessor, *ruleStyleAccessor, *computedStyleAccessor:
		return "CSSStyleDeclaration"
	case *datasetDOMStringMap:
		return "DOMStringMap"
	case *rangeAccessor:
		return "Range"
	case *selectionAccessor:
		return "Selection"
	}
	return "Object"
}
