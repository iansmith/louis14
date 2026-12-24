package css

import "slices"

// CSSPrimitiveValue is blink::CSSPrimitiveValue
// (third_party/blink/renderer/core/css/css_primitive_value.h,
// css_primitive_value.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a
// numeric CSS value, either a literal (CSSNumericLiteralValue) or a math
// function (CSSMathFunctionValue).
//
// This is the part of the class the token-stream consumers ConsumeInteger,
// ConsumeNumber, ConsumeLength and ConsumeResolution and their users
// (MediaQueryExpValue) need. louis14's properties still parse their values
// from strings and do not use it.
type CSSPrimitiveValue interface {
	// IsNumber mirrors CSSPrimitiveValue::IsNumber (css_primitive_value.cc:173-178).
	IsNumber() bool
	// IsInteger mirrors CSSPrimitiveValue::IsInteger (:180-192): an integer
	// literal, or a math function that resolves to a number.
	IsInteger() bool
	// IsLength mirrors CSSPrimitiveValue::IsLength (:159-164).
	IsLength() bool
	// IsResolution mirrors CSSPrimitiveValue::IsResolution (:138-143).
	IsResolution() bool
	// GetValueIfKnown mirrors CSSPrimitiveValue::GetValueIfKnown (:413-416):
	// the value in its canonical unit when it does not depend on a length
	// resolver.
	GetValueIfKnown() (float64, bool)
	// ComputeValueInCanonicalUnit mirrors
	// CSSPrimitiveValue::ComputeValueInCanonicalUnit: the value in px, dppx
	// or as a plain number. lengthResolver is louis14's CSSLengthResolver,
	// the calcContext.
	ComputeValueInCanonicalUnit(lengthResolver calcContext) float64
	// CssText mirrors CSSValue::CssText.
	CssText() string
}

// CSSPrimitiveValueRange is blink::CSSPrimitiveValue::ValueRange
// (css_primitive_value.h): the range a math function's result is clamped
// to.
type CSSPrimitiveValueRange int

const (
	ValueRangeAll CSSPrimitiveValueRange = iota
	ValueRangeNonNegative
	ValueRangeInteger
	ValueRangeNonNegativeInteger
	ValueRangePositiveInteger
)

// CSSPrimitiveValueUnitCategory is blink::CSSPrimitiveValue::UnitCategory
// (css_primitive_value.h), for the categories louis14's token-stream
// consumers tell apart.
type CSSPrimitiveValueUnitCategory int

const (
	UnitCategoryNumber CSSPrimitiveValueUnitCategory = iota
	UnitCategoryLength
	UnitCategoryResolution
	UnitCategoryOther
)

// resolutionUnits are the <resolution> units and how many dppx one is:
// CSSPrimitiveValue::ConversionToCanonicalUnitsScaleFactor
// (css_primitive_value.cc:492-548), whose canonical resolution unit is
// dppx. `x` is an alias of dppx.
var resolutionUnits = map[string]float64{
	"dppx": 1,
	"x":    1,
	"dpi":  1 / cssPixelsPerInch,
	"dpcm": 1 / cssPixelsPerCentimeter,
}

const (
	// cssPixelsPerInch is blink::kCssPixelsPerInch.
	cssPixelsPerInch = 96.0
	// cssPixelsPerCentimeter is blink::kCssPixelsPerCentimeter.
	cssPixelsPerCentimeter = cssPixelsPerInch / 2.54
)

// fontRelativeLengthUnits are the font-relative length units louis14
// resolves, of those CSSNumericLiteralValue::IsFontRelativeLength lists
// (core/css/css_numeric_literal_value.h:30-49 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var fontRelativeLengthUnits = []string{"em", "rem", "ex", "rex", "ch", "rch", "ic", "ric", "lh", "rlh", "cap", "rcap"}

// isFontRelativeLength is CSSNumericLiteralValue::IsFontRelativeLength for a
// lower-cased unit name.
func isFontRelativeLength(unit string) bool {
	return slices.Contains(fontRelativeLengthUnits, unit)
}

// relativeLengthUnits are the length units whose px value needs a length
// resolver: the font-relative units and the viewport units. They are the
// units parseLengthFullWithCh resolves from its calcContext.
var relativeLengthUnits = func() map[string]bool {
	units := map[string]bool{}
	for _, name := range fontRelativeLengthUnits {
		units[name] = true
	}
	for _, u := range viewportLengthUnits {
		units[u.name] = true
	}
	return units
}()

// absoluteLengthUnitPx is how many px one of an absolute length unit is,
// and whether unit is one (px and absoluteLengthUnits).
func absoluteLengthUnitPx(unit string) (float64, bool) {
	if unit == "px" {
		return 1, true
	}
	for _, u := range absoluteLengthUnits {
		if u.name == unit {
			return u.px, true
		}
	}
	return 0, false
}

// unitTypeToUnitCategory is the category of a dimension's lower-cased unit
// name: CSSPrimitiveValue::IsLength(UnitType) and IsResolution(UnitType)
// (css_primitive_value.h) as one switch. A length unit is one louis14 can
// resolve, absolute or relative; the units Blink knows and louis14 does not
// (the angle, time and frequency units) are UnitCategoryOther. Blink's own
// UnitTypeToUnitCategory differs: a relative length is kUOther there.
func unitTypeToUnitCategory(unit string) CSSPrimitiveValueUnitCategory {
	if _, ok := resolutionUnits[unit]; ok {
		return UnitCategoryResolution
	}
	if _, ok := absoluteLengthUnitPx(unit); ok || relativeLengthUnits[unit] {
		return UnitCategoryLength
	}
	return UnitCategoryOther
}
