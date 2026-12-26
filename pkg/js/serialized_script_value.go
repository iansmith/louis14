package js

import (
	"fmt"
	"math/big"
	"reflect"
	"strings"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// This file is the structured clone of a message: what
// V8ScriptValueSerializer and V8ScriptValueDeserializer
// (bindings/core/v8/serialization/v8_script_value_serializer.cc, lines cited
// @ feb46ee808abee961e9321277b70b55697d3f8ad, then @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) do over V8's ValueSerializer and
// ValueDeserializer (src/objects/value-serializer.cc). The serialized form in
// between is not observable, so there is none: the clone is made in the
// receiving runtime as the source is read.
//
// Not ported: the [Serializable] and [Transferable] interfaces (Blob,
// DOMMatrix, ImageBitmap, MessagePort and so on), which throw as the other
// interfaces do.

// cloneIntrinsics are the built-in functions of a runtime a clone uses, as
// they were when the runtime first needed one: what script does to
// Map.prototype afterwards does not change the clone of a Map. frozenArray is
// MessageEvent's (messageEvent.ports).
type cloneIntrinsics struct {
	vm        *goja.Runtime
	functions map[string]goja.Callable
	// objectPrototype is %Object.prototype%.
	objectPrototype *goja.Object
}

// cloneIntrinsicsProgram makes the functions of cloneIntrinsics.
var cloneIntrinsicsProgram = goja.MustCompile("cloneIntrinsics", `(function () {
	var uncurry = Function.prototype.bind.bind(Function.prototype.call);
	var getterOf = (prototype, key) => uncurry(Object.getOwnPropertyDescriptor(prototype, key).get);
	var getPrototypeOf = Object.getPrototypeOf, getOwnPropertyDescriptor = Object.getOwnPropertyDescriptor;
	var getOwnPropertySymbols = Object.getOwnPropertySymbols, toStringTag = Symbol.toStringTag;
	var freeze = Object.freeze;
	var mapForEach = uncurry(Map.prototype.forEach), mapSet = uncurry(Map.prototype.set);
	var setForEach = uncurry(Set.prototype.forEach), setAdd = uncurry(Set.prototype.add);
	var typedArrayPrototype = getPrototypeOf(Uint8Array.prototype);
	var typedArrayName = getterOf(typedArrayPrototype, toStringTag);
	var typedArrayView = ["buffer", "byteOffset", "length"].map(key => getterOf(typedArrayPrototype, key));
	var dataView = ["buffer", "byteOffset", "byteLength"].map(key => getterOf(DataView.prototype, key));
	var constructors = {Date, RegExp, Map, Set, Error, EvalError, RangeError, ReferenceError, SyntaxError, TypeError, URIError, DataView,
		Int8Array, Uint8Array, Uint8ClampedArray, Int16Array, Uint16Array, Int32Array, Uint32Array, Float32Array, Float64Array,
		BigInt64Array, BigUint64Array};
	var isError = name => /^(Eval|Range|Reference|Syntax|Type|URI)Error$/.test(name);
	return {
		frozenArray: () => freeze([]),
		construct: (name, ...args) => new constructors[name](...args),
		sourceText: uncurry(Function.prototype.toString),
		primitiveNumber: uncurry(Number.prototype.valueOf),
		primitiveString: uncurry(String.prototype.valueOf),
		primitiveBoolean: uncurry(Boolean.prototype.valueOf),
		primitiveBigInt: uncurry(BigInt.prototype.valueOf),
		time: uncurry(Date.prototype.getTime),
		regExpSource: getterOf(RegExp.prototype, "source"),
		regExpFlags: getterOf(RegExp.prototype, "flags"),
		// The keys and values in turn.
		mapEntries: map => { var n = 0, entries = []; mapForEach(map, (value, key) => { entries[n++] = key; entries[n++] = value; }); return entries; },
		setValues: set => { var n = 0, values = []; setForEach(set, value => { values[n++] = value; }); return values; },
		mapSet, setAdd,
		// An array buffer view as its constructor's name and arguments, none for another object.
		view: object => {
			var name = typedArrayName(object), getters = typedArrayView;
			try {
				if (name === undefined) { name = "DataView"; getters = dataView; }
				return [name, getters[0](object), getters[1](object), getters[2](object)];
			} catch (e) { return []; }
		},
		// The constructor an error's name stands for.
		errorConstructor: error => { var name = error.name; return name !== undefined && isError(name = String(name)) ? name : "Error"; },
		// The value of an own data property in an array, an empty one for any other.
		ownData: (object, key) => { var d = getOwnPropertyDescriptor(object, key); return d && "value" in d ? [d.value] : []; },
		// The class string the object's prototype gives it.
		classString: object => { try { return String(getPrototypeOf(object)[toStringTag]); } catch (e) { return ""; } },
		// The values the object has under symbols, where a wrapper holds what it wraps.
		symbolValues: object => getOwnPropertySymbols(object).map(symbol => getOwnPropertyDescriptor(object, symbol).value),
	};
})()`, false)

// intrinsicsForClone returns the intrinsics of the engine's runtime, made
// when they are first asked for: most pages clone nothing.
func (e *Engine) intrinsicsForClone() *cloneIntrinsics {
	if e.cloneIntrinsics == nil {
		functions := must(e.vm.RunProgram(cloneIntrinsicsProgram)).ToObject(e.vm)
		e.cloneIntrinsics = &cloneIntrinsics{vm: e.vm, functions: make(map[string]goja.Callable), objectPrototype: e.vm.NewObject().Prototype()}
		for _, name := range functions.Keys() {
			e.cloneIntrinsics.functions[name], _ = goja.AssertFunction(functions.Get(name))
		}
	}
	return e.cloneIntrinsics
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

// list calls the function name, whose result is an array, and returns the
// array's elements.
func (i *cloneIntrinsics) list(name string, arguments ...goja.Value) []goja.Value {
	var elements []goja.Value
	forEachInSequence(i.vm, "", i.call(name, arguments...), func(element goja.Value) { elements = append(elements, element) })
	return elements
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
		from: ctx.engine.intrinsicsForClone(), to: target.intrinsicsForClone(),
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
		panic(must(c.from.vm.New(c.from.vm.Get("RangeError"), c.from.vm.ToValue("Maximum call stack size exceeded"))))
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
// cases are those of V8's ValueSerializer::WriteJSReceiver, told apart by
// goja's class names and Go types, which script cannot change; a platform
// object is WriteHostObject's (:956, :959), whose message names the
// interface.
func (c *structuredCloner) cloneObject(object *goja.Object) *goja.Object {
	if c.ctx.isWindow(object) {
		c.throwNotCloneable("#<Window>")
	}
	if isProxyIn(c.ctx.documentProxies, object) {
		c.throwNotCloneable("HTMLDocument object")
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
		return c.add(object, c.construct(class, c.from.call("time", object)))
	case "RegExp":
		return c.add(object, c.construct(class, c.from.call("regExpSource", object), c.from.call("regExpFlags", object)))
	case "Number", "String", "Boolean":
		return c.add(object, c.from.call("primitive"+class, object))
	case "Error":
		return c.cloneError(object)
	case "Arguments":
		c.throwNotCloneable("#<Object>")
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
	case promiseType:
		c.throwNotCloneable("#<Promise>")
	case mapType:
		entries, clone := c.from.list("mapEntries", object), c.add(object, c.construct("Map"))
		for i := 0; i < len(entries); i += 2 {
			key := c.clone(entries[i])
			c.to.call("mapSet", clone, key, c.clone(entries[i+1]))
		}
		return clone
	case setType:
		values, clone := c.from.list("setValues", object), c.add(object, c.construct("Set"))
		for _, value := range values {
			c.to.call("setAdd", clone, c.clone(value))
		}
		return clone
	}
	// What is left is an array buffer view, which goja exports as a slice
	// unless it is a DataView, a plain object, or one goja has no name for.
	class := ""
	prototype := object.Prototype()
	hasOwnPrototype := prototype != nil && prototype != c.from.objectPrototype
	if hasOwnPrototype {
		class = c.from.call("classString", object).String()
	}
	if kind.Kind() == reflect.Slice || class == "DataView" {
		if view := c.from.list("view", object); view != nil {
			view[1] = c.clone(view[1])
			return c.add(object, c.construct(view[0].String(), view[1:]...))
		}
	}
	if hasOwnPrototype {
		c.requirePlainObject(object, class)
	}
	return c.cloneProperties(object, c.add(object, c.to.vm.NewObject()))
}

// The types goja exports the objects of a kind as (goja.Object.ExportType).
var (
	dynamicObjectType = reflect.TypeFor[goja.DynamicObject]()
	proxyType         = reflect.TypeFor[goja.Proxy]()
	bigIntType        = reflect.TypeFor[*big.Int]()
	arrayBufferType   = reflect.TypeFor[goja.ArrayBuffer]()
	promiseType       = reflect.TypeFor[*goja.Promise]()
	mapType           = reflect.TypeFor[[][2]any]()
	setType           = reflect.TypeFor[[]any]()
)

// construct returns a new object of the receiving runtime, of the built-in
// class name.
func (c *structuredCloner) construct(name string, arguments ...goja.Value) goja.Value {
	return c.to.call("construct", append([]goja.Value{c.to.vm.ToValue(name)}, arguments...)...)
}

// cloneProperties clones the own enumerable properties of object that have a
// string for a name into clone, and returns it. The names are listed before
// the first getter runs; a property gone by its turn is left out
// (ValueSerializer::WriteJSObjectPropertiesSlow).
func (c *structuredCloner) cloneProperties(object, clone *goja.Object) *goja.Object {
	for _, key := range object.Keys() {
		if value := object.Get(key); value != nil {
			_ = clone.DefineDataProperty(key, c.clone(value), goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
		}
	}
	return clone
}

// cloneError clones an error: its class by its name, and its own message,
// cause and stack (ValueSerializer::WriteJSError). Its other properties are
// lost.
func (c *structuredCloner) cloneError(object *goja.Object) *goja.Object {
	clone := c.construct(c.from.call("errorConstructor", object).String()).ToObject(c.to.vm)
	define := func(name string, value goja.Value) {
		_ = clone.DefineDataProperty(name, value, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_FALSE)
	}
	own := func(name string) (goja.Value, bool) {
		property := c.from.list("ownData", object, c.from.vm.ToValue(name))
		if len(property) == 0 {
			return nil, false
		}
		return property[0], true
	}
	if message, ok := own("message"); ok {
		define("message", toDOMString(c.from.vm, c.context, message))
	}
	c.add(object, clone)
	if cause, ok := own("cause"); ok {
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

// requirePlainObject throws for an object that is no plain one although goja
// does not tell: a wrapper of an interface (wrapperTypeInfo) and the
// built-in objects with internal slots V8 does not clone, which their class
// string, class, tells. An object of a script's own class is a plain one.
func (c *structuredCloner) requirePlainObject(object *goja.Object, class string) {
	for _, value := range c.from.list("symbolValues", object) {
		if value.ExportType() == nil {
			continue
		}
		if wrapped, ok := value.Export().(interface {
			isWrapper(object *goja.Object) bool
		}); ok && wrapped.isWrapper(object) {
			c.throwNotCloneable(class + " object")
		}
	}
	switch {
	case class == "WeakMap", class == "WeakSet", class == "WeakRef":
		c.throwNotCloneable("#<" + class + ">")
	case class == "Symbol", class == "Generator", strings.HasSuffix(class, " Iterator"):
		c.throwNotCloneable("[object " + class + "]")
	}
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
	case *classListAccessor:
		return "DOMTokenList"
	case *datasetDOMStringMap:
		return "DOMStringMap"
	case *rangeAccessor:
		return "Range"
	case *selectionAccessor:
		return "Selection"
	}
	return "Object"
}
