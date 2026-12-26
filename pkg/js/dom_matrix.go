package js

import (
	"math"
	"slices"

	"github.com/dop251/goja"

	"louis14/pkg/geometry"
)

// DOMMatrix: core/geometry/dom_matrix.{idl,h,cc} @
// feb46ee808abee961e9321277b70b55697d3f8ad. The lines cited are the same @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, where rotateFromVectorSelf
// (dom_matrix.cc:244) calls Rad2deg for feb46ee8's base::RadToDeg.

const domMatrixInterface = "DOMMatrix"

// setElement sets element i as DOMMatrix's setter of it does
// (dom_matrix.h:50 to :92): giving an element a 2D matrix does not have any
// value but the identity's makes the matrix 3D, which no setter undoes
// (DOMMatrix::SetIs2D, dom_matrix.cc:120).
func (m *domMatrix) setElement(i int, value float64) {
	m.matrix.SetRc(i%4, i/4, value)
	if !slices.Contains(domMatrix2DElements[:], i) && value != domMatrixIdentityElement(i) {
		m.is2D = false
	}
}

// doubleArguments reads the arguments of call that are unrestricted doubles:
// argument i, or fallback when it is missing or undefined. context is that of
// the exceptions converting one throws.
func doubleArguments(ctx *domContext, context string, call goja.FunctionCall) func(i int, fallback float64) float64 {
	return func(i int, fallback float64) float64 {
		if v := call.Argument(i); !isUndefined(v) {
			return toUnrestrictedDouble(ctx.vm, context, v)
		}
		return fallback
	}
}

// passedArgumentCount is the number of arguments the bindings choose an
// overload by: all but the trailing undefined ones (measured in Chrome 159:
// rotate(30, undefined) is rotate(30), a rotation about the z axis, and
// scale(2, undefined, 1) scales y by NaN).
func passedArgumentCount(arguments []goja.Value) int {
	n := len(arguments)
	for n > 0 && isUndefined(arguments[n-1]) {
		n--
	}
	return n
}

// translateSelf is DOMMatrix::translateSelf (dom_matrix.cc:165).
func (m *domMatrix) translateSelf(tx, ty, tz float64) {
	if tx == 0 && ty == 0 && tz == 0 {
		return
	}
	if tz != 0 {
		m.is2D = false
	}
	if m.is2D {
		m.matrix.Translate(tx, ty)
	} else {
		m.matrix.Translate3d(tx, ty, tz)
	}
}

// scaleSelf is DOMMatrix::scaleSelf (dom_matrix.cc:184).
func (m *domMatrix) scaleSelf(sx, sy, sz, ox, oy, oz float64) {
	if sz != 1 || oz != 0 {
		m.is2D = false
	}
	if sx == 1 && sy == 1 && sz == 1 {
		return
	}
	hasTranslation := ox != 0 || oy != 0 || oz != 0
	if hasTranslation {
		m.translateSelf(ox, oy, oz)
	}
	if m.is2D {
		m.matrix.Scale(sx, sy)
	} else {
		m.matrix.Scale3d(sx, sy, sz)
	}
	if hasTranslation {
		m.translateSelf(-ox, -oy, -oz)
	}
}

// domMatrixTranslate is translateSelf(tx, ty, tz).
func domMatrixTranslate(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	number := doubleArguments(ctx, context, call)
	m.translateSelf(number(0, 0), number(1, 0), number(2, 0))
}

// domMatrixScale is the two overloads of scaleSelf: scaleSelf(scaleX)
// (dom_matrix.cc:180), which scales y by scaleX too, and scaleSelf(scaleX,
// scaleY, scaleZ, originX, originY, originZ), whose scaleY has no default: an
// undefined one is NaN.
func domMatrixScale(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	number := doubleArguments(ctx, context, call)
	sx := number(0, 1)
	if passedArgumentCount(call.Arguments) <= 1 {
		m.scaleSelf(sx, sx, 1, 0, 0, 0)
		return
	}
	m.scaleSelf(sx, number(1, math.NaN()), number(2, 1), number(3, 0), number(4, 0), number(5, 0))
}

// domMatrixScale3d is DOMMatrix::scale3dSelf (dom_matrix.cc:212).
func domMatrixScale3d(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	number := doubleArguments(ctx, context, call)
	scale := number(0, 1)
	m.scaleSelf(scale, scale, scale, number(1, 0), number(2, 0), number(3, 0))
}

// domMatrixRotate is the three overloads of rotateSelf (dom_matrix.cc:219,
// :223, :227): of one angle a rotation about the z axis, of two about x and
// y, of three about all. rotY and rotZ have no default: an undefined one is
// NaN.
func domMatrixRotate(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	number := doubleArguments(ctx, context, call)
	x, y, z := number(0, 0), 0.0, 0.0
	switch passed := passedArgumentCount(call.Arguments); {
	case passed <= 1:
		x, z = 0, x
	case passed == 2:
		y = number(1, math.NaN())
	default:
		y, z = number(1, math.NaN()), number(2, math.NaN())
	}
	if z != 0 {
		m.matrix.RotateAboutZAxis(z)
	}
	if y != 0 {
		m.matrix.RotateAboutYAxis(y)
		m.is2D = false
	}
	if x != 0 {
		m.matrix.RotateAboutXAxis(x)
		m.is2D = false
	}
}

// domMatrixRotateFromVector is DOMMatrix::rotateFromVectorSelf
// (dom_matrix.cc:244).
func domMatrixRotateFromVector(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	number := doubleArguments(ctx, context, call)
	x, y := number(0, 0), number(1, 0)
	m.matrix.Rotate(math.Atan2(y, x) * 180 / math.Pi)
}

// domMatrixRotateAxisAngle is DOMMatrix::rotateAxisAngleSelf
// (dom_matrix.cc:249).
func domMatrixRotateAxisAngle(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	number := doubleArguments(ctx, context, call)
	x, y, z := number(0, 0), number(1, 0), number(2, 0)
	m.matrix.RotateAbout(x, y, z, number(3, 0))
	if x != 0 || y != 0 {
		m.is2D = false
	}
}

// domMatrixSkewX is DOMMatrix::skewXSelf (dom_matrix.cc:261).
func domMatrixSkewX(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	number := doubleArguments(ctx, context, call)
	m.matrix.SkewX(number(0, 0))
}

// domMatrixSkewY is DOMMatrix::skewYSelf (dom_matrix.cc:266).
func domMatrixSkewY(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	number := doubleArguments(ctx, context, call)
	m.matrix.SkewY(number(0, 0))
}

// domMatrixMultiply is DOMMatrix::multiplySelf (dom_matrix.cc:130, :140): the
// matrix times other.
func domMatrixMultiply(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	other := domMatrixFromMatrix(ctx.vm, context, call.Argument(0))
	if !other.is2D {
		m.is2D = false
	}
	m.matrix.PreConcat(other.matrix)
}

// domMatrixPreMultiply is DOMMatrix::preMultiplySelf (dom_matrix.cc:149):
// other times the matrix.
func domMatrixPreMultiply(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	other := domMatrixFromMatrix(ctx.vm, context, call.Argument(0))
	if !other.is2D {
		m.is2D = false
	}
	m.matrix.PostConcat(other.matrix)
}

// domMatrixInvert is DOMMatrix::invertSelf (dom_matrix.cc:276): a matrix
// with no inverse becomes sixteen NaN (SetNAN, :125), which is not 2D.
func domMatrixInvert(m *domMatrix, _ *domContext, _ string, _ goja.FunctionCall) {
	if m.matrix.GetInverse(&m.matrix) {
		return
	}
	nan := math.NaN()
	m.matrix = geometry.TransformColMajor(nan, nan, nan, nan, nan, nan, nan, nan, nan, nan, nan, nan, nan, nan, nan, nan)
	m.is2D = false
}

// domMatrixSetMatrixValue is DOMMatrix::setMatrixValue (dom_matrix.cc:289).
func domMatrixSetMatrixValue(m *domMatrix, ctx *domContext, context string, call goja.FunctionCall) {
	requireArgumentCount(ctx.vm, context, call.Arguments, 1)
	m.setMatrixValueFromString(ctx, context, toUSVString(ctx.vm, context, call.Argument(0)))
}

// registerDOMMatrix defines the DOMMatrix interface, which inherits from
// DOMMatrixReadOnly, and its other name WebKitCSSMatrix; its members are in
// the order Chrome 159's bindings define them: the attributes, the methods in
// alphabetical order, and setMatrixValue, which only a window has.
func registerDOMMatrix(ctx *domContext) {
	info := newWrapperTypeInfo(ctx.vm, domMatrixInterface, 0, func(arguments []goja.Value) *domMatrix {
		return constructDOMMatrix(ctx, domMatrixInterface, arguments)
	})
	info.inherit(ctx.domMatrixReadOnlyType)
	info.legacyWindowAlias("WebKitCSSMatrix")
	ctx.domMatrixType = info
	defineDOMMatrixStatics(ctx, info, domMatrixSequenceLength)

	defineDOMMatrixElements(info, (*domMatrix).setElement)

	// Each of these changes the matrix and returns it.
	self := func(name string, length int, operation domMatrixOperation) {
		info.method(name, length, func(m *domMatrix, call goja.FunctionCall) goja.Value {
			operation(m, ctx, failedToExecute(name, domMatrixInterface), call)
			return call.This
		})
	}
	self("invertSelf", 0, domMatrixInvert)
	self("multiplySelf", 0, domMatrixMultiply)
	self("preMultiplySelf", 0, domMatrixPreMultiply)
	self("rotateAxisAngleSelf", 0, domMatrixRotateAxisAngle)
	self("rotateFromVectorSelf", 0, domMatrixRotateFromVector)
	self("rotateSelf", 0, domMatrixRotate)
	self("scale3dSelf", 0, domMatrixScale3d)
	self("scaleSelf", 0, domMatrixScale)
	self("skewXSelf", 0, domMatrixSkewX)
	self("skewYSelf", 0, domMatrixSkewY)
	self("translateSelf", 0, domMatrixTranslate)
	self("setMatrixValue", 1, domMatrixSetMatrixValue)
}
