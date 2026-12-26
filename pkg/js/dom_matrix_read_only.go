package js

import (
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/dop251/goja"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// DOMMatrixReadOnly: core/geometry/dom_matrix_read_only.{idl,h,cc} @
// feb46ee808abee961e9321277b70b55697d3f8ad. The lines cited are the same @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. DOMPoint is not ported, so
// transformPoint is not defined.

const domMatrixReadOnlyInterface = "DOMMatrixReadOnly"

// domMatrix is the state of a DOMMatrixReadOnly and of a DOMMatrix, which
// adds no field to it (matrix_ and is2d_, dom_matrix_read_only.h:149, :150).
type domMatrix struct {
	matrix geometry.Transform
	is2D   bool
}

// An element of the matrix is named here by its index in column-major order,
// the order of the attributes m11, m12, ... m44: element i is in row i%4 and
// column i/4.
const domMatrixElementCount = 16

// domMatrix2DElements are the elements a 2D matrix has (m11, m12, m21, m22,
// m41 and m42), in the order of their other names, domMatrix2DElementNames.
var domMatrix2DElements = [...]int{0, 1, 4, 5, 12, 13}

const domMatrix2DElementNames = "abcdef"

// domMatrixElementName is the name of the attribute of element i.
func domMatrixElementName(i int) string {
	return "m" + string(rune('1'+i/4)) + string(rune('1'+i%4))
}

// domMatrixIdentityElement is element i of the identity matrix.
func domMatrixIdentityElement(i int) float64 {
	if i%4 == i/4 {
		return 1
	}
	return 0
}

func (m *domMatrix) element(i int) float64 { return m.matrix.Rc(i%4, i/4) }

// domMatrixFromSequence is DOMMatrixReadOnly's constructor from a sequence
// (dom_matrix_read_only.h:51): a 2D matrix of 6 numbers, a 3D one of 16. A
// sequence of any other length is not a matrix.
func domMatrixFromSequence(s []float64) (m domMatrix, ok bool) {
	switch len(s) {
	case len(domMatrix2DElements):
		return domMatrix{matrix: geometry.TransformAffine(s[0], s[1], s[2], s[3], s[4], s[5]), is2D: true}, true
	case domMatrixElementCount:
		return domMatrix{matrix: geometry.TransformColMajor(s[0], s[1], s[2], s[3], s[4], s[5], s[6], s[7],
			s[8], s[9], s[10], s[11], s[12], s[13], s[14], s[15])}, true
	}
	return domMatrix{}, false
}

// The messages of DOMMatrixReadOnly::Create (dom_matrix_read_only.cc:111) and
// of ValidateAndFixup (:78).
const (
	domMatrixSequenceLength   = "The sequence must contain 6 elements for a 2D matrix or 16 elements for a 3D matrix."
	domMatrixPropertyMismatch = "Property mismatch on matrix initialization."
)

// constructDOMMatrix is the constructor of iface, DOMMatrixReadOnly or
// DOMMatrix (DOMMatrixReadOnly::Create, dom_matrix_read_only.cc:105, :111, and
// DOMMatrix::Create, dom_matrix.cc:14, :18): of nothing the identity, of a
// sequence its numbers, of anything else the transform list its string is.
func constructDOMMatrix(ctx *domContext, iface string, arguments []goja.Value) *domMatrix {
	vm, context := ctx.vm, failedToConstruct(iface)
	m := &domMatrix{is2D: true}
	if passedArgumentCount(arguments) == 0 {
		return m
	}
	// The union (DOMString or sequence<unrestricted double>): an array, and
	// an object with an @@iterator, is the sequence.
	if object, ok := arguments[0].(*goja.Object); ok &&
		(isArray(object) || !isUndefinedOrNull(object.GetSymbol(goja.SymIterator))) {
		var sequence []float64
		forEachInSequence(vm, context, object, func(element goja.Value) {
			sequence = append(sequence, toUnrestrictedDouble(vm, context, element))
		})
		matrix, ok := domMatrixFromSequence(sequence)
		if !ok {
			throwTypeError(vm, context+domMatrixSequenceLength)
		}
		return &matrix
	}
	m.setMatrixValueFromString(ctx, context, toUSVString(vm, context, arguments[0]))
	return m
}

// readDOMMatrix2DInit reads the members of a DOMMatrix2DInit in the order the
// bindings do, a to f then m11 to m42, and returns the matrix they are, the
// elements a 2D matrix does not have being the identity's. valid is false when
// an element's two names disagree (DOMMatrixReadOnly::ValidateAndFixup2D,
// dom_matrix_read_only.cc:48, and SetDictionaryMembers, :26).
func readDOMMatrix2DInit(d *dictionary) (elements [domMatrixElementCount]float64, valid bool) {
	var aliases, values [len(domMatrix2DElements)]float64
	var hasAlias, hasValue [len(domMatrix2DElements)]bool
	for k := range domMatrix2DElements {
		aliases[k], hasAlias[k] = d.unrestrictedDoubleMember(domMatrix2DElementNames[k : k+1])
	}
	for k, i := range domMatrix2DElements {
		values[k], hasValue[k] = d.unrestrictedDoubleMember(domMatrixElementName(i))
	}
	for i := range elements {
		elements[i] = domMatrixIdentityElement(i)
	}
	valid = true
	for k, i := range domMatrix2DElements {
		alias, value := aliases[k], values[k]
		switch {
		case hasValue[k]:
			if hasAlias[k] && alias != value && !(math.IsNaN(alias) && math.IsNaN(value)) {
				valid = false
			}
			elements[i] = value
		case hasAlias[k]:
			elements[i] = alias
		}
	}
	return elements, valid
}

// domMatrix2DSequence is the sequence of the elements a 2D matrix has.
func domMatrix2DSequence(elements [domMatrixElementCount]float64) []float64 {
	sequence := make([]float64, len(domMatrix2DElements))
	for k, i := range domMatrix2DElements {
		sequence[k] = elements[i]
	}
	return sequence
}

// domMatrixFromMatrix2D converts v to a DOMMatrix2DInit and returns the matrix
// it is (DOMMatrixReadOnly::fromMatrix2D, dom_matrix_read_only.cc:179).
func domMatrixFromMatrix2D(vm *goja.Runtime, context string, v goja.Value) domMatrix {
	elements, valid := readDOMMatrix2DInit(toDictionary(vm, context, "DOMMatrix2DInit", v))
	if !valid {
		throwTypeError(vm, context+domMatrixPropertyMismatch)
	}
	m, _ := domMatrixFromSequence(domMatrix2DSequence(elements))
	return m
}

// domMatrixFromMatrix converts v to a DOMMatrixInit and returns the matrix it
// is (DOMMatrixReadOnly::fromMatrix, dom_matrix_read_only.cc:192, and
// ValidateAndFixup, :78). Every member is read, DOMMatrix2DInit's first and
// then its own in their order, before any is found wrong.
func domMatrixFromMatrix(vm *goja.Runtime, context string, v goja.Value) domMatrix {
	d := toDictionary(vm, context, "DOMMatrixInit", v)
	elements, valid := readDOMMatrix2DInit(d.inherited("DOMMatrix2DInit"))
	is2D, hasIs2D := d.booleanMember("is2D")
	is3D := false
	for i := range elements {
		if slices.Contains(domMatrix2DElements[:], i) {
			continue
		}
		if value, isSet := d.unrestrictedDoubleMember(domMatrixElementName(i)); isSet {
			elements[i] = value
		}
		if elements[i] != domMatrixIdentityElement(i) {
			is3D = true
		}
	}
	if !valid {
		throwTypeError(vm, context+domMatrixPropertyMismatch)
	}
	if hasIs2D && is2D && is3D {
		throwTypeError(vm, context+"The is2D member is set to true but the input matrix is a 3d matrix.")
	}
	if !hasIs2D {
		is2D = !is3D
	}
	sequence := elements[:]
	if is2D {
		sequence = domMatrix2DSequence(elements)
	}
	m, _ := domMatrixFromSequence(sequence)
	return m
}

// typedArrayArgument returns the numbers of the first argument, which must be
// the typed array of E named typeName.
func typedArrayArgument[E float32 | float64](vm *goja.Runtime, context, typeName string, arguments []goja.Value) []float64 {
	requireArgumentCount(vm, context, arguments, 1)
	object, ok := arguments[0].(*goja.Object)
	if !ok || object.ExportType() != reflect.TypeFor[[]E]() {
		throwTypeError(vm, context+"parameter 1 is not of type '"+typeName+"'.")
	}
	elements := object.Export().([]E)
	sequence := make([]float64, len(elements))
	for i, element := range elements {
		sequence[i] = float64(element)
	}
	return sequence
}

// defineDOMMatrixStatics defines the static operations DOMMatrixReadOnly and
// DOMMatrix each have of their own, which make a matrix of the interface they
// are called on (dom_matrix_read_only.cc:153, :166, :192 and
// dom_matrix.cc:70, :81, :98). float32ArrayLength is the message of a
// Float32Array of the wrong length, which the two word differently.
func defineDOMMatrixStatics(ctx *domContext, info *wrapperTypeInfo[domMatrix], float32ArrayLength string) {
	vm := ctx.vm
	fromSequence := func(context string, sequence []float64, wrongLength string) goja.Value {
		m, ok := domMatrixFromSequence(sequence)
		if !ok {
			throwTypeError(vm, context+wrongLength)
		}
		return info.wrap(&m)
	}
	info.staticMethod("fromFloat32Array", 1, func(call goja.FunctionCall) goja.Value {
		context := failedToExecute("fromFloat32Array", info.name)
		return fromSequence(context, typedArrayArgument[float32](vm, context, "Float32Array", call.Arguments), float32ArrayLength)
	})
	info.staticMethod("fromFloat64Array", 1, func(call goja.FunctionCall) goja.Value {
		context := failedToExecute("fromFloat64Array", info.name)
		return fromSequence(context, typedArrayArgument[float64](vm, context, "Float64Array", call.Arguments), domMatrixSequenceLength)
	})
	info.staticMethod("fromMatrix", 0, func(call goja.FunctionCall) goja.Value {
		m := domMatrixFromMatrix(vm, failedToExecute("fromMatrix", info.name), call.Argument(0))
		return info.wrap(&m)
	})
}

// defineDOMMatrixElements defines the attributes of the elements on info's
// prototype, a to f and then m11 to m44: read-only when set is nil, as
// DOMMatrixReadOnly's are, and DOMMatrix's own otherwise.
func defineDOMMatrixElements(info *wrapperTypeInfo[domMatrix], set func(m *domMatrix, i int, value float64)) {
	forEachDOMMatrixElementAttribute(func(name string, i int) {
		var setter func(m *domMatrix, value goja.Value)
		if set != nil {
			context := failedToSet(name, info.name)
			setter = func(m *domMatrix, value goja.Value) { set(m, i, toUnrestrictedDouble(info.vm, context, value)) }
		}
		info.attribute(name, func(m *domMatrix) goja.Value { return info.vm.ToValue(m.element(i)) }, setter)
	})
}

// forEachDOMMatrixElementAttribute calls f with the name and the element of
// each attribute of an element, in the order of the IDL
// (dom_matrix_read_only.idl): a to f, then m11 to m44.
func forEachDOMMatrixElementAttribute(f func(name string, i int)) {
	for k, i := range domMatrix2DElements {
		f(domMatrix2DElementNames[k:k+1], i)
	}
	for i := range domMatrixElementCount {
		f(domMatrixElementName(i), i)
	}
}

// domMatrixToTypedArray is the 16 elements of m in column-major order, in an
// array made by constructor, the realm's own typed array of E, whose Export
// is its memory.
func domMatrixToTypedArray[E float32 | float64](vm *goja.Runtime, constructor *goja.Object, m *domMatrix) goja.Value {
	array := must(vm.New(constructor, vm.ToValue(domMatrixElementCount)))
	for i, elements := 0, array.Export().([]E); i < len(elements); i++ {
		elements[i] = E(m.element(i))
	}
	return array
}

// domMatrixOperation is an operation that changes a matrix by the arguments
// of call: the body of a method of DOMMatrix that returns the matrix it
// changed, and of the method of DOMMatrixReadOnly that does the same to a
// copy. context is the context of the exceptions converting the arguments
// throws.
type domMatrixOperation func(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall)

// domMatrixScaleNonUniform is DOMMatrixReadOnly::scaleNonUniform
// (dom_matrix_read_only.cc:253).
func domMatrixScaleNonUniform(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	number := doubleArguments(ctx, context, call)
	m.scaleSelf(number(0, 1), number(1, 1), 1, 0, 0, 0)
}

// domMatrixFlip negates the four elements of the column that starts at
// element first, through DOMMatrix's setters: DOMMatrixReadOnly::flipX
// (dom_matrix_read_only.cc:288) for the first column and flipY (:297) for the
// second.
func domMatrixFlip(first int) domMatrixOperation {
	return func(m *domMatrix, _ *domContext, _ string, _ goja.FunctionCall) {
		for i := first; i < first+4; i++ {
			m.setElement(i, -m.element(i))
		}
	}
}

// registerDOMMatrixReadOnly defines the DOMMatrixReadOnly interface, its
// members in the order Chrome 159's bindings do: the attributes as
// dom_matrix_read_only.idl has them, the methods in alphabetical order, the
// stringifier last.
func registerDOMMatrixReadOnly(ctx *domContext) {
	vm := ctx.vm
	info := newWrapperTypeInfo(vm, domMatrixReadOnlyInterface, 0, func(arguments []goja.Value) *domMatrix {
		return constructDOMMatrix(ctx, domMatrixReadOnlyInterface, arguments)
	})
	ctx.domMatrixReadOnlyType = info
	// DOMMatrixReadOnly::fromFloat32Array's message has two words swapped
	// (dom_matrix_read_only.cc:153).
	defineDOMMatrixStatics(ctx, info, "The sequence must contain 6 elements for a 2D matrix or 16 elements a for 3D matrix.")

	defineDOMMatrixElements(info, nil)
	info.attribute("is2D", func(m *domMatrix) goja.Value { return vm.ToValue(m.is2D) }, nil)
	info.attribute("isIdentity", func(m *domMatrix) goja.Value { return vm.ToValue(m.matrix.IsIdentity()) }, nil)

	// Each of these makes a DOMMatrix that is a copy of the matrix
	// (DOMMatrix::Create(this)) and changes that; the context of what it
	// throws is DOMMatrixReadOnly's, whichever interface it is called on.
	immutable := func(name string, operation domMatrixOperation) {
		info.method(name, 0, func(m *domMatrix, call goja.FunctionCall) goja.Value {
			result := *m
			operation(&result, ctx, failedToExecute(name, domMatrixReadOnlyInterface), call)
			return ctx.domMatrixType.wrap(&result)
		})
	}
	immutable("flipX", domMatrixFlip(0))
	immutable("flipY", domMatrixFlip(4))
	immutable("inverse", domMatrixInvert)
	immutable("multiply", domMatrixMultiply)
	immutable("rotate", domMatrixRotate)
	immutable("rotateAxisAngle", domMatrixRotateAxisAngle)
	immutable("rotateFromVector", domMatrixRotateFromVector)
	immutable("scale", domMatrixScale)
	immutable("scale3d", domMatrixScale3d)
	immutable("scaleNonUniform", domMatrixScaleNonUniform)
	immutable("skewX", domMatrixSkewX)
	immutable("skewY", domMatrixSkewY)

	// toFloat32Array and toFloat64Array (dom_matrix_read_only.cc:331, :337).
	float32Array, float64Array := vm.Get("Float32Array").ToObject(vm), vm.Get("Float64Array").ToObject(vm)
	info.method("toFloat32Array", 0, func(m *domMatrix, _ goja.FunctionCall) goja.Value {
		return domMatrixToTypedArray[float32](vm, float32Array, m)
	})
	info.method("toFloat64Array", 0, func(m *domMatrix, _ goja.FunctionCall) goja.Value {
		return domMatrixToTypedArray[float64](vm, float64Array, m)
	})

	// DOMMatrixReadOnly::toJSONForBinding (dom_matrix_read_only.cc:422).
	info.method("toJSON", 0, func(m *domMatrix, _ goja.FunctionCall) goja.Value {
		object := vm.NewObject()
		forEachDOMMatrixElementAttribute(func(name string, i int) { _ = object.Set(name, m.element(i)) })
		_ = object.Set("is2D", m.is2D)
		_ = object.Set("isIdentity", m.matrix.IsIdentity())
		return object
	})
	immutable("translate", domMatrixTranslate)

	// The stringifier (DOMMatrixReadOnly::toString, dom_matrix_read_only.cc:343):
	// matrix() of a 2D matrix, matrix3d() of any other, each number as
	// ECMAScript's Number::toString writes it.
	info.method("toString", 0, func(m *domMatrix, _ goja.FunctionCall) goja.Value {
		function, elements := "matrix3d", domMatrixElementCount
		if m.is2D {
			function, elements = "matrix", len(domMatrix2DElements)
		}
		numbers := make([]string, elements)
		for k := range numbers {
			number := m.element(k)
			if m.is2D {
				number = m.element(domMatrix2DElements[k])
			}
			if math.IsNaN(number) || math.IsInf(number, 0) {
				ctx.throwNamedError("InvalidStateError", failedToExecute("toString", domMatrixReadOnlyInterface)+
					"DOMMatrix cannot be serialized with NaN or Infinity values.")
			}
			numbers[k] = vm.ToValue(number).String()
		}
		return vm.ToValue(function + "(" + strings.Join(numbers, ", ") + ")")
	})
}

// setMatrixValueFromString makes the matrix the one the transform list input
// is (DOMMatrixReadOnly::SetMatrixValueFromString,
// dom_matrix_read_only.cc:456): the identity for the empty string and for
// none. A string that is not a value of the transform property, or one with a
// length that only an element could resolve, throws a SyntaxError and leaves
// the matrix as it was.
func (m *domMatrix) setMatrixValueFromString(ctx *domContext, context, input string) {
	text := input
	if text == "" {
		text = "matrix(1, 0, 0, 1, 0, 0)"
	}
	value, ok := parseTransformValue(text)
	if !ok {
		ctx.throwNamedError("SyntaxError", context+"Failed to parse '"+input+"'.")
	}
	if !value.isResolvableAtParseTime {
		ctx.throwNamedError("SyntaxError", context+"Values must be resolvable at parse time")
	}
	// Blink's third exception, of a length that depends on the box size
	// (BoxSizeDependencies), has no case left: a percentage is not
	// resolvable at parse time.
	m.matrix.MakeIdentity()
	value.operations.Apply(geometry.SizeF{}, &m.matrix)
	m.is2D = !slices.ContainsFunc(value.operations.Operations, css.Is3DOperation)
}

// transformValue is a value of the transform property that is not a CSS-wide
// keyword: its operations, none for the keyword none, and whether every
// number in it is known without an element
// (TransformBuilder::IsResolvableAtParseTime,
// core/css/resolver/transform_builder.cc:105 @ feb46ee8).
type transformValue struct {
	operations              css.TransformOperations
	isResolvableAtParseTime bool
}

// parseTransformValue parses text as CSSParser::ParseSingleValue does for the
// transform property (ConsumeTransformList, core/css/properties/
// css_parsing_utils.cc:9590 @ feb46ee8): none, or one or more transform
// functions with nothing but whitespace between them.
//
// Blink's style builder starts from the values its parser made. pkg/css's
// starts from the property's text, which nothing has checked and which it
// reads more loosely than CSS does, so it is given the list written out again
// from the values consumed here, each number in its canonical unit.
func parseTransformValue(text string) (value transformValue, ok bool) {
	value.isResolvableAtParseTime = true
	stream := css.NewCSSParserTokenStream(text)
	stream.ConsumeWhitespace()
	if css.ConsumeIfIdent(stream, "none") {
		return value, stream.AtEnd()
	}
	var functions []string
	for !stream.AtEnd() {
		function, ok := consumeTransformFunction(stream)
		if !ok {
			return value, false
		}
		value.isResolvableAtParseTime = value.isResolvableAtParseTime && function.isResolvable
		functions = append(functions, function.text)
		stream.ConsumeWhitespace()
	}
	if value.isResolvableAtParseTime {
		style := css.NewStyle()
		style.Set("transform", strings.Join(functions, " "))
		value.operations = style.Transform()
	}
	return value, len(functions) > 0
}

// transformText is a transform function, or an argument of one, as
// pkg/css's builder takes it. text means nothing when the value is not
// resolvable: it has a length in a relative unit, or a percentage that is not
// a number.
type transformText struct {
	text         string
	isResolvable bool
}

// transformArgument consumes an argument of a transform function and the
// whitespace after it. ok is false when the stream is not at one.
type transformArgument func(stream *css.CSSParserTokenStream) (argument transformText, ok bool)

// transformFunctions is the arguments each transform function takes
// (ConsumeTransformValue, css_parsing_utils.cc:9452 @ feb46ee8), by its
// lower-cased name.
var transformFunctions = map[string]struct {
	arguments      []transformArgument
	lastIsOptional bool
}{
	"rotate":      {arguments: []transformArgument{consumeTransformAngle}},
	"rotatex":     {arguments: []transformArgument{consumeTransformAngle}},
	"rotatey":     {arguments: []transformArgument{consumeTransformAngle}},
	"rotatez":     {arguments: []transformArgument{consumeTransformAngle}},
	"skewx":       {arguments: []transformArgument{consumeTransformAngle}},
	"skewy":       {arguments: []transformArgument{consumeTransformAngle}},
	"skew":        {arguments: slices.Repeat([]transformArgument{consumeTransformAngle}, 2), lastIsOptional: true},
	"scalex":      {arguments: []transformArgument{consumeTransformNumberOrPercent}},
	"scaley":      {arguments: []transformArgument{consumeTransformNumberOrPercent}},
	"scalez":      {arguments: []transformArgument{consumeTransformNumberOrPercent}},
	"scale":       {arguments: slices.Repeat([]transformArgument{consumeTransformNumberOrPercent}, 2), lastIsOptional: true},
	"perspective": {arguments: []transformArgument{consumeTransformPerspective}},
	"translatex":  {arguments: []transformArgument{consumeTransformLengthOrPercent}},
	"translatey":  {arguments: []transformArgument{consumeTransformLengthOrPercent}},
	"translate":   {arguments: slices.Repeat([]transformArgument{consumeTransformLengthOrPercent}, 2), lastIsOptional: true},
	"translatez":  {arguments: []transformArgument{consumeTransformLength}},
	"matrix":      {arguments: slices.Repeat([]transformArgument{consumeTransformNumber}, 6)},
	"matrix3d":    {arguments: slices.Repeat([]transformArgument{consumeTransformNumber}, 16)},
	"scale3d":     {arguments: slices.Repeat([]transformArgument{consumeTransformNumberOrPercent}, 3)},
	"rotate3d": {arguments: []transformArgument{
		consumeTransformNumber, consumeTransformNumber, consumeTransformNumber, consumeTransformAngle}},
	"translate3d": {arguments: []transformArgument{
		consumeTransformLengthOrPercent, consumeTransformLengthOrPercent, consumeTransformLength}},
}

// consumeTransformFunction is ConsumeTransformValue. When ok is false the
// value is invalid, and where the stream is left does not matter.
func consumeTransformFunction(stream *css.CSSParserTokenStream) (function transformText, ok bool) {
	token := stream.Peek()
	if token.GetType() != css.FunctionToken {
		return function, false
	}
	name := asciiLower(token.Value())
	grammar, ok := transformFunctions[name]
	if !ok {
		return function, false
	}
	guard := css.NewBlockGuard(stream)
	defer guard.Close()
	stream.ConsumeWhitespace()
	function.isResolvable = true
	var arguments []string
	for i, consume := range grammar.arguments {
		if i > 0 && !css.ConsumeCommaIncludingWhitespace(stream) {
			if grammar.lastIsOptional && i == len(grammar.arguments)-1 {
				break
			}
			return function, false
		}
		argument, ok := consume(stream)
		if !ok {
			return function, false
		}
		function.isResolvable = function.isResolvable && argument.isResolvable
		arguments = append(arguments, argument.text)
	}
	function.text = name + "(" + strings.Join(arguments, ", ") + ")"
	return function, stream.AtEnd()
}

// transformNumberText is number as CSS text, in unit.
func transformNumberText(number float64, unit string) string {
	return strconv.FormatFloat(number, 'f', -1, 64) + unit
}

// consumeTransformNumber consumes a number (ConsumeNumber, as ConsumeNumbers,
// css_parsing_utils.cc:707 @ feb46ee8, calls it).
func consumeTransformNumber(stream *css.CSSParserTokenStream) (argument transformText, ok bool) {
	value := css.ConsumeNumber(stream, css.ValueRangeAll)
	if value == nil {
		return argument, false
	}
	number, isKnown := value.GetValueIfKnown()
	return transformText{transformNumberText(number, ""), isKnown}, true
}

// consumeTransformNumberOrPercent is ConsumeNumberOrPercent
// (css_parsing_utils.cc:1423 @ feb46ee8): a percentage is the number it is a
// hundred times of, but a math function's stays a percentage.
func consumeTransformNumberOrPercent(stream *css.CSSParserTokenStream) (argument transformText, ok bool) {
	if argument, ok = consumeTransformNumber(stream); ok {
		return argument, true
	}
	value := css.ConsumePercent(stream, css.ValueRangeAll)
	if value == nil {
		return argument, false
	}
	percentage, _ := value.GetValueIfKnown()
	_, isLiteral := value.(*css.CSSNumericLiteralValue)
	return transformText{transformNumberText(percentage/100, ""), isLiteral}, true
}

// absoluteLengthUnits are the units of length CSSPrimitiveValue::
// IsRelativeUnit is false for.
var absoluteLengthUnits = []string{"px", "cm", "mm", "q", "in", "pt", "pc"}

// transformLengthOrPercent is the argument value is, the result of consuming
// a length or a percentage.
func transformLengthOrPercent(value css.CSSPrimitiveValue) (argument transformText, ok bool) {
	if value == nil {
		return argument, false
	}
	// A literal's number is known in any unit, a percentage's is not a length.
	number, isKnown := value.GetValueIfKnown()
	isResolvable := isKnown && value.IsLength()
	if literal, isLiteral := value.(*css.CSSNumericLiteralValue); isLiteral {
		isResolvable = slices.Contains(absoluteLengthUnits, literal.GetType())
	}
	return transformText{transformNumberText(number, "px"), isResolvable}, true
}

func consumeTransformLengthOrPercent(stream *css.CSSParserTokenStream) (argument transformText, ok bool) {
	return transformLengthOrPercent(css.ConsumeLengthOrPercent(stream, css.ValueRangeAll))
}

func consumeTransformLength(stream *css.CSSParserTokenStream) (argument transformText, ok bool) {
	return transformLengthOrPercent(css.ConsumeLength(stream, css.ValueRangeAll))
}

// consumeTransformPerspective is ConsumePerspective (css_parsing_utils.cc:745
// @ feb46ee8): a length that is not negative, or none.
func consumeTransformPerspective(stream *css.CSSParserTokenStream) (argument transformText, ok bool) {
	if css.ConsumeIfIdent(stream, "none") {
		return transformText{"none", true}, true
	}
	return transformLengthOrPercent(css.ConsumeLength(stream, css.ValueRangeNonNegative))
}

// consumeTransformAngle consumes an angle, or a 0 without a unit
// (ConsumeNumericLiteralAngle, css_parsing_utils.cc:1548 @ feb46ee8). pkg/css
// has no math function of angles.
func consumeTransformAngle(stream *css.CSSParserTokenStream) (argument transformText, ok bool) {
	token, unit := stream.Peek(), "deg"
	switch token.GetType() {
	case css.NumberToken:
		ok = token.NumericValue() == 0
	case css.DimensionToken:
		unit = token.Unit()
		ok = slices.Contains([]string{"deg", "rad", "grad", "turn"}, unit)
	}
	if !ok {
		return argument, false
	}
	stream.ConsumeIncludingWhitespace()
	return transformText{transformNumberText(token.NumericValue(), unit), true}, true
}
