package css

import "math"

// CSSMathFunctionValue is blink::CSSMathFunctionValue
// (third_party/blink/renderer/core/css/css_math_function_value.h,
// css_math_function_value.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// a math function used as a numeric value. It holds the function's
// expression tree and the range its result is clamped to.
type CSSMathFunctionValue struct {
	expression CSSMathExpressionNode
	valueRange CSSPrimitiveValueRange
	// text is the function as written. no Blink analog: Blink serializes
	// the expression tree (CSSMathExpressionNode::CustomCSSText); louis14
	// keeps the source.
	text string
}

// Category mirrors CSSMathFunctionValue::Category
// (css_math_function_value.h).
func (v *CSSMathFunctionValue) Category() CalculationResultCategory {
	return v.expression.Category()
}

// IsNumber mirrors CSSMathFunctionValue::IsNumber (css_math_function_value.h).
func (v *CSSMathFunctionValue) IsNumber() bool { return v.Category() == CalcNumber }

// IsInteger is CSSPrimitiveValue::IsInteger for a math function: one that
// resolves to a number (css_primitive_value.cc:180-192).
func (v *CSSMathFunctionValue) IsInteger() bool { return v.IsNumber() }

// IsLength mirrors CSSMathFunctionValue::IsLength (css_math_function_value.h).
func (v *CSSMathFunctionValue) IsLength() bool { return v.Category() == CalcLength }

// IsPercentage mirrors CSSMathFunctionValue::IsPercentage
// (css_math_function_value.h:42 @ feb46ee808abee961e9321277b70b55697d3f8ad
// and @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (v *CSSMathFunctionValue) IsPercentage() bool { return v.Category() == CalcPercent }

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

// clampDouble mirrors CSSValueClampingUtils::ClampDouble
// (core/css/css_value_clamping_utils.cc): NaN is zero and an infinity is
// the largest double of its sign.
func clampDouble(value float64) float64 {
	if math.IsNaN(value) {
		return 0
	}
	return math.Max(-math.MaxFloat64, math.Min(math.MaxFloat64, value))
}

// GetValueIfKnown mirrors CSSMathFunctionValue::GetValueIfKnown
// (css_math_function_value.cc:137-143).
func (v *CSSMathFunctionValue) GetValueIfKnown() (float64, bool) {
	value, ok := v.expression.GetValueIfKnown()
	if !ok {
		return 0, false
	}
	return v.clampToPermittedRange(clampDouble(value)), true
}

// IsResolvableBeforeLayout reports whether the expression has a value in
// its canonical unit given a length resolver: no operand, at any depth, is
// a mix of a length and a percentage. Blink's
// CSSPrimitiveValue::IsResolvableBeforeLayout (css_primitive_value.cc:
// 128-136) looks at the top category only, and
// CSSMathFunctionValue::ComputeValueInCanonicalUnit DCHECKs the rest
// (css_math_function_value.cc:126-135); louis14 checks all of it, so that
// its callers can refuse the value instead.
func (v *CSSMathFunctionValue) IsResolvableBeforeLayout() bool {
	_, ok := v.expression.ComputeValueInCanonicalUnit(calcContext{})
	return ok
}

// ComputeValueInCanonicalUnit mirrors
// CSSMathFunctionValue::ComputeValueInCanonicalUnit
// (css_math_function_value.cc:126-135). The value must be
// IsResolvableBeforeLayout; one that is not computes as zero.
func (v *CSSMathFunctionValue) ComputeValueInCanonicalUnit(lengthResolver calcContext) float64 {
	value, _ := v.expression.ComputeValueInCanonicalUnit(lengthResolver)
	return v.clampToPermittedRange(value)
}

// ComputeNumber mirrors CSSMathFunctionValue::ComputeNumber
// (css_math_function_value.cc:99-114): the value of a number or percentage
// math function, a percentage divided by 100, clamped to a finite double.
// false when the expression has no value against lengthResolver.
func (v *CSSMathFunctionValue) ComputeNumber(lengthResolver calcContext) (float64, bool) {
	value, ok := v.expression.ComputeValueInCanonicalUnit(lengthResolver)
	if !ok {
		return 0, false
	}
	value = v.clampToPermittedRange(value)
	if v.Category() == CalcPercent {
		value /= 100
	}
	return clampDouble(value), true
}

// CssText mirrors CSSMathFunctionValue::CustomCSSText.
func (v *CSSMathFunctionValue) CssText() string { return v.text }
