package svg

import (
	"math"
	"strconv"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
)

// Every Blink reference in this file is @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and under core/ unless it
// starts with platform/.

// SVGGradientLength is one SVG <length> as SVGLength::ConvertToLength makes
// it (svg/svg_length.cc:140-149), a Length: the element's own style has
// resolved its units, and a percentage stays apart until a viewport or a
// bounding box gives its basis. The zero value is no length.
type SVGGradientLength struct {
	// Value is the length in user units, or with IsPercent the number
	// before the `%`.
	Value float64
	// IsPercent reports a literal percentage.
	IsPercent bool
	// HasValue reports whether there is a length: false for an attribute
	// that is absent or does not parse, which leaves its initial value.
	HasValue bool
	// calculated is the value of a math function with a percentage, for a
	// percentage basis.
	calculated func(percentBase float64) float64
}

// valueFor is the length in user units, a percentage being of percentBase.
func (l SVGGradientLength) valueFor(percentBase float64) float64 {
	switch {
	case l.calculated != nil:
		return clampLengthToFloat(l.calculated(percentBase))
	case l.IsPercent:
		return clampToCSSLengthRange(l.Value * percentBase / 100)
	}
	return l.Value
}

// ResolveAgainst is the length along axis in the units of mode: user units
// for userSpaceOnUse, a percentage being of the viewport of ctx, and
// fractions of the bounding box for objectBoundingBox, where 100% and 1 are
// the whole box (ObjectBoundingBoxUnitToUserUnits,
// layout/svg/layout_svg_resource_container.cc:46-63). defaultValue stands
// for no length.
func (l SVGGradientLength) ResolveAgainst(mode SVGUnitType, axis SVGLengthMode, ctx SVGLengthContext, defaultValue float64) float64 {
	if !l.HasValue {
		return defaultValue
	}
	switch mode {
	case SVGUnitObjectBoundingBox:
		return l.valueFor(1)
	case SVGUnitUserSpaceOnUse:
		return l.valueFor(ctx.percentageBasis(axis))
	}
	return defaultValue
}

// parseSVGLength parses text, one SVG <length>, against style, the style of
// the element that has it. False when text is not a length.
//
// Mirrors SVGLength::SetValueAsString, which parses the string as the CSS x
// property in SVG attribute mode, where a number needs no unit
// (svg/svg_length.cc:218-278). A number is user units, every length unit
// goes through the style, and a literal is clamped to the CSS length range
// (SVGLengthContext::ConvertValueToUserUnits,
// svg/svg_length_context.cc:163-221). For a math function see
// parseSVGMathFunction.
//
// Not ported: a var() reference (svg/svg_length.cc:234-261). The length
// units are those css.ConsumeLength knows.
//
// no Blink analog: a nil style, which only a tree built with no style
// resolver has, stands for the initial style; Blink always has the
// element's.
func parseSVGLength(text string, style *css.Style) (SVGGradientLength, bool) {
	if style == nil {
		style = css.NewStyle()
	}
	stream := css.NewCSSParserTokenStream(text)
	stream.ConsumeWhitespace()
	first := stream.Peek()
	length := SVGGradientLength{HasValue: true}
	switch first.GetType() {
	case css.NumberToken:
		stream.Consume()
		length.Value = clampToCSSLengthRange(first.NumericValue())
	case css.PercentageToken:
		stream.Consume()
		length.Value, length.IsPercent = first.NumericValue(), true
	case css.DimensionToken:
		// ConsumeLength takes the token only when its unit is a length's.
		if css.ConsumeLength(stream, css.ValueRangeAll) == nil {
			return SVGGradientLength{}, false
		}
		unitSize, ok := style.GetLengthForVal("1" + first.Unit())
		if !ok {
			return SVGGradientLength{}, false
		}
		length.Value = clampToCSSLengthRange(first.NumericValue() * unitSize)
	case css.FunctionToken:
		var ok bool
		if length, ok = parseSVGMathFunction(stream, style); !ok {
			return SVGGradientLength{}, false
		}
	default:
		return SVGGradientLength{}, false
	}
	stream.ConsumeWhitespace()
	if !stream.AtEnd() {
		return SVGGradientLength{}, false
	}
	return length, true
}

// parseSVGMathFunction consumes the math function at the head of stream.
// False when it is not one of a category SVGLength supports: a length, a
// percentage, a number or a length and a percentage
// (IsSupportedCalculationCategory, svg/svg_length.cc:88-98).
//
// Mirrors CSSPrimitiveValue::ConvertToLength (css/css_primitive_value.cc:
// 550-564): the function is fixed for a length, and otherwise pixels and a
// percentage that are each clamped to a float
// (CSSMathExpressionNode::ToCalcValue, css/css_math_expression_node.cc:
// 5258-5273) and summed against the percentage basis
// (CalculationValue::Evaluate, platform/geometry/calculation_value.cc:
// 41-47).
//
// no Blink analog: the value of a function that the parser does not know,
// one with a font-relative or viewport unit or a mix with a percentage,
// comes from css.Style.EvalMathWithBase, not from the parsed function, for
// want of an exported way to compute a css.CSSPrimitiveValue against a
// style. That evaluator reads the text canonicalMathText makes, and knows
// six functions and no keyword: calc(1em/0) and calc(pi*1em) are not
// lengths here, where their px forms are.
func parseSVGMathFunction(stream *css.CSSParserTokenStream, style *css.Style) (SVGGradientLength, bool) {
	function := css.ConsumeLengthOrPercent(stream, css.ValueRangeAll)
	if function == nil {
		function = css.ConsumeNumber(stream, css.ValueRangeAll)
	}
	if function == nil {
		return SVGGradientLength{}, false
	}
	category := function.(*css.CSSMathFunctionValue).Category()
	value, known := function.GetValueIfKnown()
	if known && category == css.CalcPercent {
		percent := clampLengthToFloat(value)
		return SVGGradientLength{HasValue: true, calculated: func(percentBase float64) float64 {
			return percent / 100 * percentBase
		}}, true
	}
	if !known {
		text := canonicalMathText(function.CssText())
		evaluate := func(percentBase float64) (float64, bool) {
			// The evaluator reads a percentage only against a basis above 0.
			return style.EvalMathWithBase(text, max(percentBase, math.SmallestNonzeroFloat64))
		}
		if value, known = evaluate(0); !known {
			return SVGGradientLength{}, false
		}
		if category == css.CalcPercent || category == css.CalcLengthFunction {
			return SVGGradientLength{HasValue: true, calculated: func(percentBase float64) float64 {
				value, _ := evaluate(percentBase)
				return value
			}}, true
		}
	}
	return SVGGradientLength{HasValue: true, Value: clampLengthToFloat(value)}, true
}

// canonicalMathText rewrites the math function text from its CSS tokens,
// in the only spelling css.Style.EvalMathWithBase reads: names in lower
// case, numbers with no exponent and no `+` sign, no comments, and every
// function closed, as the end of a value closes it (CSS Syntax 3, "consume
// a function").
//
// no Blink analog: Blink computes the parsed expression tree.
func canonicalMathText(text string) string {
	var out strings.Builder
	open := 0
	// The tokenizer, not a token stream: a stream stops at the end of each
	// block it is in.
	tokenizer := css.NewCSSTokenizer(text)
	for token := tokenizer.TokenizeSingle(); !token.IsEOF(); token = tokenizer.TokenizeSingle() {
		switch token.GetType() {
		case css.NumberToken, css.PercentageToken, css.DimensionToken:
			out.WriteString(strconv.FormatFloat(token.NumericValue(), 'f', -1, 64))
			if token.GetType() == css.PercentageToken {
				out.WriteByte('%')
			}
			out.WriteString(token.Unit())
		case css.FunctionToken:
			out.WriteString(strings.ToLower(token.Value()))
			fallthrough
		case css.LeftParenthesisToken:
			out.WriteByte('(')
			open++
		case css.RightParenthesisToken:
			out.WriteByte(')')
			open--
		case css.CommaToken:
			out.WriteByte(',')
		case css.DelimiterToken:
			out.WriteByte(token.Delimiter())
		case css.IdentToken:
			out.WriteString(strings.ToLower(token.Value()))
		default:
			out.WriteByte(' ')
		}
	}
	out.WriteString(strings.Repeat(")", max(open, 0)))
	return out.String()
}

// svgLengthValue resolves token, one SVG <length>, to user units: a
// percentage against the viewport of ctx along mode, the rest as
// parseSVGLength does. False when token is not a length. Mirrors
// SVGLength::Value (svg/svg_length.cc:163-175).
func svgLengthValue(token string, mode SVGLengthMode, ctx SVGLengthContext, style *css.Style) (float64, bool) {
	length, ok := parseSVGLength(token, style)
	if !ok {
		return 0, false
	}
	return length.valueFor(ctx.percentageBasis(mode)), true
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
