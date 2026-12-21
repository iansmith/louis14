package svg

import (
	"math"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
)

// Every Blink reference in this file is @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and under core/ unless it
// starts with platform/.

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
// function converts as svgMathFunctionValue does.
//
// Not ported: a var() reference (svg/svg_length.cc:234-261). The length
// units are those css.ConsumeLength knows, which leaves out rex, rch, ric
// and rcap. A math function with a font-relative or viewport unit: see
// svgMathFunctionValue.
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
		var ok bool
		if value, ok = svgMathFunctionValue(stream, ctx.percentageBasis(mode), style); !ok {
			return 0, false
		}
	default:
		return 0, false
	}
	if !stream.AtEnd() {
		return 0, false
	}
	return value, true
}

// svgMathFunctionValue consumes the math function at the head of stream
// and returns its value in user units, a percentage being of percentBase.
// False when it is not a math function of a category SVGLength supports: a
// length, a percentage or a number (IsSupportedCalculationCategory,
// svg/svg_length.cc:88-98). A function that mixes a length and a percentage
// needs the spaces of a sum or the commas of several arguments, which no
// token of a list has.
//
// Mirrors SVGLengthContext::ResolveValue (svg/svg_length_context.cc:
// 147-161): the function converts to a Length, fixed for a length
// (CSSMathFunctionValue::ConvertToLength, css/css_math_function_value.cc:
// 150-156, and Length's constructor, platform/geometry/length.h:152-155),
// and otherwise pixels and a percentage that are each clamped to a float
// (CSSMathExpressionNode::ToCalcValue, css/css_math_expression_node.cc:
// 5258-5273) and summed against the viewport dimension
// (CalculationValue::Evaluate, platform/geometry/calculation_value.cc:
// 41-47).
//
// no Blink analog: the value of a length function with a font-relative or
// viewport unit comes from css.Style.EvalMathWithBase, not from the parsed
// function, for want of an exported way to compute a css.CSSPrimitiveValue
// against a style. That evaluator knows six functions and a narrower
// grammar: calc(+2em), calc(1em/0), calc(pi*1em) and an unclosed calc(2em
// are not lengths here, where their px forms are.
func svgMathFunctionValue(stream *css.CSSParserTokenStream, percentBase float64, style *css.Style) (float64, bool) {
	if percentage := css.ConsumePercent(stream, css.ValueRangeAll); percentage != nil {
		percent, ok := percentage.GetValueIfKnown()
		return clampLengthToFloat(clampLengthToFloat(percent) / 100 * percentBase), ok
	}
	function := css.ConsumeLength(stream, css.ValueRangeAll)
	if function == nil {
		function = css.ConsumeNumber(stream, css.ValueRangeAll)
	}
	if function == nil {
		return 0, false
	}
	value, known := function.GetValueIfKnown()
	if !known {
		// Function and unit names match in any case; the evaluator wants
		// them in lower case.
		var ok bool
		if value, ok = style.EvalMathWithBase(strings.ToLower(function.CssText()), 0); !ok {
			return 0, false
		}
	}
	return clampLengthToFloat(value), true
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

// clampLengthToFloat mirrors CSSValueClampingUtils::ClampLength(float)
// (css/css_value_clamping_utils.cc:18-20): NaN is 0, and the rest is
// clamped to the range of a float.
func clampLengthToFloat(value float64) float64 {
	return clampNaNToZero(value, -math.MaxFloat32, math.MaxFloat32)
}

// clampNaNToZero is 0 for NaN and value clamped to [low, high] otherwise.
func clampNaNToZero(value, low, high float64) float64 {
	if math.IsNaN(value) {
		return 0
	}
	return min(max(value, low), high)
}
