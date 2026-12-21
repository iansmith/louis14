package svg

import (
	"math"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
)

// Every Blink reference in this file is under core/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// svgLengthValue resolves token, one SVG <length>, to user units: a
// percentage against the viewport of ctx along mode, a font-relative unit
// against style. False when token is not a length.
//
// Mirrors SVGLength::SetValueAsString, which parses the string as the CSS x
// property in SVG attribute mode, where a number needs no unit
// (svg/svg_length.cc:218-278), and SVGLength::Value (:163-175). A literal
// converts with SVGLengthContext::ConvertValueToUserUnits: a number is user
// units, a percentage is of the viewport dimension of mode, every other
// length unit goes through the element's style, and the result is clamped
// to the CSS length range (svg/svg_length_context.cc:163-221). A math
// function converts with SVGLengthContext::ResolveValue (:147-161).
//
// Not ported: a var() reference (svg/svg_length.cc:234-261). A math
// function evaluates as far as css.Style.EvalMathWithBase goes: it knows
// six functions, and it takes no percentage of a viewport dimension that
// is 0.
//
// no Blink analog: a nil style, which only a tree built with no style
// resolver has, stands for the initial style; Blink always has the
// element's.
func svgLengthValue(token string, mode SVGLengthMode, ctx SVGLengthContext, style *css.Style) (float64, bool) {
	if style == nil {
		style = css.NewStyle()
	}
	stream := css.NewCSSParserTokenStream(token)
	first := stream.Peek()
	var value float64
	switch first.GetType() {
	case css.NumberToken:
		stream.Consume()
		value = clampToCSSLengthRange(first.NumericValue())
	case css.PercentageToken:
		stream.Consume()
		value = clampToCSSLengthRange(first.NumericValue() * ctx.percentageBasis(mode) / 100)
	case css.DimensionToken:
		// ConsumeLength takes the token only when its unit is a length's.
		if css.ConsumeLength(stream, css.ValueRangeAll) == nil {
			return 0, false
		}
		unitSize, ok := style.GetLengthForVal("1" + first.Unit())
		if !ok {
			return 0, false
		}
		value = clampToCSSLengthRange(first.NumericValue() * unitSize)
	case css.FunctionToken:
		// A math function of a category SVGLength supports: a length, a
		// percentage or a number (IsSupportedCalculationCategory,
		// svg/svg_length.cc:88-98). One that mixes a length and a
		// percentage needs the spaces of a sum, which no token has.
		if css.ConsumeLength(stream, css.ValueRangeAll) == nil &&
			css.ConsumePercent(stream, css.ValueRangeAll) == nil &&
			css.ConsumeNumber(stream, css.ValueRangeAll) == nil {
			return 0, false
		}
		// Function and unit names match in any case; the evaluator wants
		// them in lower case.
		result, ok := style.EvalMathWithBase(strings.ToLower(token), ctx.percentageBasis(mode))
		if !ok {
			return 0, false
		}
		value = clampMathFunctionLength(result)
	default:
		return 0, false
	}
	if !stream.AtEnd() {
		return 0, false
	}
	return value, true
}

// The range of a CSS length: LayoutUnit's, less two "to allow for values to
// be converted to float and back without exceeding the LayoutUnit::Max"
// (kMaxValueForCssLength and kMinValueForCssLength,
// css/css_primitive_value.cc:46-53).
const (
	maxValueForCSSLength = layoutunit.IntMax - 2
	minValueForCSSLength = math.MinInt32/layoutunit.FixedPointDenominator + 2
)

// clampToCSSLengthRange mirrors CSSPrimitiveValue::ClampToCSSLengthRange
// (css/css_primitive_value.cc:60-66): NaN is 0
// (CSSValueClampingUtils::ClampLength, css/css_value_clamping_utils.cc:
// 10-16), and the rest is clamped to the range of a CSS length.
func clampToCSSLengthRange(value float64) float64 {
	return clampNaNToZero(value, minValueForCSSLength, maxValueForCSSLength)
}

// clampMathFunctionLength is the value of a math function as a length: NaN
// is 0 (CSSMathFunctionValue::ClampToPermittedRange, called by
// ComputeLengthPx, css/css_math_function_value.cc:80-87), and the rest is
// clamped to the range of the float a Length holds (Length::Fixed, by
// CSSMathFunctionValue::ConvertToLength, :150-156; platform/geometry/
// length.h is not in the pinned checkout, so that clamp is from memory).
func clampMathFunctionLength(value float64) float64 {
	return clampNaNToZero(value, -math.MaxFloat32, math.MaxFloat32)
}

// clampNaNToZero is 0 for NaN and value clamped to [low, high] otherwise.
func clampNaNToZero(value, low, high float64) float64 {
	if math.IsNaN(value) {
		return 0
	}
	return min(max(value, low), high)
}
