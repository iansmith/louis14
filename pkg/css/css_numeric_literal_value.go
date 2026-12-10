package css

import "strconv"

// CSSNumericLiteralValue is blink::CSSNumericLiteralValue
// (third_party/blink/renderer/core/css/css_numeric_literal_value.h,
// css_numeric_literal_value.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// a number with a unit. The unit is its lower-cased name where Blink has a
// CSSPrimitiveValue::UnitType: "" is kNumber, or kInteger when isInteger.
type CSSNumericLiteralValue struct {
	num       float64
	unit      string
	isInteger bool
}

// newCSSNumericLiteralValue mirrors CSSNumericLiteralValue::Create.
func newCSSNumericLiteralValue(num float64, unit string, isInteger bool) *CSSNumericLiteralValue {
	return &CSSNumericLiteralValue{num: num, unit: unit, isInteger: isInteger}
}

func (v *CSSNumericLiteralValue) unitCategory() CSSPrimitiveValueUnitCategory {
	if v.unit == "" {
		return UnitCategoryNumber
	}
	return unitTypeToUnitCategory(v.unit)
}

// IsNumber mirrors CSSNumericLiteralValue::IsNumber.
func (v *CSSNumericLiteralValue) IsNumber() bool { return v.unit == "" }

// IsInteger mirrors CSSNumericLiteralValue::IsInteger.
func (v *CSSNumericLiteralValue) IsInteger() bool { return v.unit == "" && v.isInteger }

// IsLength mirrors CSSNumericLiteralValue::IsLength.
func (v *CSSNumericLiteralValue) IsLength() bool { return v.unitCategory() == UnitCategoryLength }

// IsResolution mirrors CSSNumericLiteralValue::IsResolution.
func (v *CSSNumericLiteralValue) IsResolution() bool {
	return v.unitCategory() == UnitCategoryResolution
}

// GetType stands in for CSSNumericLiteralValue::GetType: the unit name.
func (v *CSSNumericLiteralValue) GetType() string { return v.unit }

// GetValueIfKnown mirrors CSSNumericLiteralValue::GetValueIfKnown
// (css_numeric_literal_value.h): ComputeInCanonicalUnit with no
// resolver, which scales an absolute unit to its canonical one and leaves
// a relative length's number as it is.
func (v *CSSNumericLiteralValue) GetValueIfKnown() (float64, bool) {
	if factor, ok := resolutionUnits[v.unit]; ok {
		return v.num * factor, true
	}
	if px, ok := absoluteLengthUnitPx(v.unit); ok {
		return v.num * px, true
	}
	return v.num, true
}

// ComputeValueInCanonicalUnit mirrors
// CSSNumericLiteralValue::ComputeInCanonicalUnit(const CSSLengthResolver&):
// a relative length resolves against lengthResolver.
func (v *CSSNumericLiteralValue) ComputeValueInCanonicalUnit(lengthResolver calcContext) float64 {
	if relativeLengthUnits[v.unit] {
		px, _ := parseLengthFullWithCh(v.CssText(), lengthResolver)
		return px
	}
	value, _ := v.GetValueIfKnown()
	return value
}

// CssText mirrors CSSNumericLiteralValue::CustomCSSText: the number and
// the unit name.
func (v *CSSNumericLiteralValue) CssText() string {
	return strconv.FormatFloat(v.num, 'f', -1, 64) + v.unit
}
