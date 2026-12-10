package css

import "math"

// CSSMathFunctionValue is blink::CSSMathFunctionValue
// (third_party/blink/renderer/core/css/css_math_function_value.h,
// css_math_function_value.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// a math function used as a numeric value.
//
// Blink holds the expression tree (CSSMathExpressionNode) and evaluates
// it; louis14 holds the expression's text and evaluates it with
// EvalMathFunction, its string-based calc evaluator. The category and
// whether the value is known come from the parse (mathFunctionParser).
type CSSMathFunctionValue struct {
	// text is the function in the form EvalMathFunction reads.
	text       string
	expression mathExpression
	valueRange CSSPrimitiveValueRange
}

// Category mirrors CSSMathFunctionValue::Category
// (css_math_function_value.h).
func (v *CSSMathFunctionValue) Category() CalculationResultCategory {
	return v.expression.category
}

// IsNumber mirrors CSSMathFunctionValue::IsNumber (css_math_function_value.h).
func (v *CSSMathFunctionValue) IsNumber() bool { return v.Category() == CalcNumber }

// IsInteger is CSSPrimitiveValue::IsInteger for a math function: one that
// resolves to a number (css_primitive_value.cc:180-192).
func (v *CSSMathFunctionValue) IsInteger() bool { return v.IsNumber() }

// IsLength mirrors CSSMathFunctionValue::IsLength (css_math_function_value.h).
func (v *CSSMathFunctionValue) IsLength() bool { return v.Category() == CalcLength }

// IsResolution mirrors CSSMathFunctionValue::IsResolution
// (css_math_function_value.h).
func (v *CSSMathFunctionValue) IsResolution() bool { return v.Category() == CalcResolution }

// clampToPermittedRange mirrors CSSMathFunctionValue::ClampToPermittedRange
// (css_math_function_value.cc:190-204).
func (v *CSSMathFunctionValue) clampToPermittedRange(value float64) float64 {
	if math.IsNaN(value) {
		// CSSValueClampingUtils::CensorNaNToZero.
		value = 0
	}
	switch v.valueRange {
	case ValueRangeInteger:
		return roundHalfTowardsPositiveInfinity(value)
	case ValueRangeNonNegativeInteger:
		return roundHalfTowardsPositiveInfinity(math.Max(value, 0))
	case ValueRangePositiveInteger:
		return roundHalfTowardsPositiveInfinity(math.Max(value, 1))
	case ValueRangeNonNegative:
		return math.Max(value, 0)
	}
	return value
}

// roundHalfTowardsPositiveInfinity is blink::RoundHalfTowardsPositiveInfinity
// (third_party/blink/renderer/platform/wtf/math_extras.h).
func roundHalfTowardsPositiveInfinity(value float64) float64 {
	return math.Floor(value + 0.5)
}

// GetValueIfKnown mirrors CSSMathFunctionValue::GetValueIfKnown
// (css_math_function_value.cc:137-143).
func (v *CSSMathFunctionValue) GetValueIfKnown() (float64, bool) {
	if !v.expression.known {
		return 0, false
	}
	return v.ComputeValueInCanonicalUnit(calcContext{}), true
}

// ComputeValueInCanonicalUnit mirrors
// CSSMathFunctionValue::ComputeValueInCanonicalUnit
// (css_math_function_value.cc:126-135). An expression louis14's evaluator
// cannot compute (a division by zero) is 0, where Blink has an infinity
// or NaN.
func (v *CSSMathFunctionValue) ComputeValueInCanonicalUnit(lengthResolver calcContext) float64 {
	value, _ := EvalMathFunction(v.text, lengthResolver)
	return v.clampToPermittedRange(value)
}

// CssText mirrors CSSMathFunctionValue::CustomCSSText.
func (v *CSSMathFunctionValue) CssText() string { return v.text }
