// Package fontselection holds the values a font is selected by — weight,
// width and slope — and the algorithm that picks the best of a family's
// faces for a request. It is a port of Blink's
// third_party/blink/renderer/platform/fonts/font_selection_types.h and
// font_selection_algorithm.{h,cc} @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; every line reference in this
// package is to those files at that commit.
//
// The package imports nothing from louis14, so pkg/css (the computed style's
// request, an @font-face rule's capabilities) and pkg/text (the matching)
// can both use it; pkg/text itself imports pkg/css.
package fontselection

import "math"

// FontSelectionValue is Blink's FontSelectionValue
// (font_selection_types.h:45-105): an unclamped, unchecked, signed
// fixed-point number with two fractional bits in sixteen bits, so the
// smallest positive value is 0.25, the largest 8191.75 and the smallest
// -8192. The Go value is Blink's backing_, so ==, <, +, - and unary - on two
// FontSelectionValues are Blink's operators (:107-158).
type FontSelectionValue int16

// fractionalEntropy is FontSelectionValue::fractionalEntropy (:101).
const fractionalEntropy = 4

// NewFontSelectionValue is FontSelectionValue's constructor from a number
// (:52-60): x times four, clamped to the sixteen bits (ClampTo<int16_t>,
// which truncates toward zero and maps NaN to 0).
func NewFontSelectionValue(x float64) FontSelectionValue {
	scaled := x * fractionalEntropy
	switch {
	case math.IsNaN(scaled):
		return 0
	case scaled >= math.MaxInt16:
		return math.MaxInt16
	case scaled <= math.MinInt16:
		return math.MinInt16
	}
	return FontSelectionValue(scaled)
}

// Float64 is FontSelectionValue's conversion to float (:63-67); every value
// is represented exactly.
func (v FontSelectionValue) Float64() float64 {
	return float64(v) / fractionalEntropy
}

// The named values of font_selection_types.h:160-245.
const (
	// ItalicThreshold is kItalicThreshold (:160).
	ItalicThreshold FontSelectionValue = 14 * fractionalEntropy
	// NormalSlopeValue is kNormalSlopeValue (:169).
	NormalSlopeValue FontSelectionValue = 0
	// ItalicSlopeValue is kItalicSlopeValue (:171).
	ItalicSlopeValue FontSelectionValue = 14 * fractionalEntropy
	// MaxObliqueValue and MinObliqueValue are kMaxObliqueValue and
	// kMinObliqueValue (:173-175).
	MaxObliqueValue FontSelectionValue = 90 * fractionalEntropy
	MinObliqueValue FontSelectionValue = -90 * fractionalEntropy

	// BoldThreshold is kBoldThreshold (:182).
	BoldThreshold FontSelectionValue = 600 * fractionalEntropy
	// MinWeightValue and MaxWeightValue are kMinWeightValue and
	// kMaxWeightValue (:184-186).
	MinWeightValue FontSelectionValue = 1 * fractionalEntropy
	MaxWeightValue FontSelectionValue = 1000 * fractionalEntropy
	// BoldWeightValue and NormalWeightValue are kBoldWeightValue and
	// kNormalWeightValue (:193, :201).
	BoldWeightValue   FontSelectionValue = 700 * fractionalEntropy
	NormalWeightValue FontSelectionValue = 400 * fractionalEntropy

	// UpperWeightSearchThreshold and LowerWeightSearchThreshold are
	// kUpperWeightSearchThreshold and kLowerWeightSearchThreshold
	// (:215-219).
	UpperWeightSearchThreshold FontSelectionValue = 500 * fractionalEntropy
	LowerWeightSearchThreshold FontSelectionValue = 400 * fractionalEntropy

	// The font-stretch keywords' widths (:221-245).
	UltraCondensedWidthValue FontSelectionValue = 50 * fractionalEntropy
	ExtraCondensedWidthValue FontSelectionValue = 62.5 * fractionalEntropy
	CondensedWidthValue      FontSelectionValue = 75 * fractionalEntropy
	SemiCondensedWidthValue  FontSelectionValue = 87.5 * fractionalEntropy
	NormalWidthValue         FontSelectionValue = 100 * fractionalEntropy
	SemiExpandedWidthValue   FontSelectionValue = 112.5 * fractionalEntropy
	ExpandedWidthValue       FontSelectionValue = 125 * fractionalEntropy
	ExtraExpandedWidthValue  FontSelectionValue = 150 * fractionalEntropy
	UltraExpandedWidthValue  FontSelectionValue = 200 * fractionalEntropy
)

// IsItalic is isItalic (:162-164).
func IsItalic(fontStyle FontSelectionValue) bool { return fontStyle >= ItalicThreshold }

// IsFontWeightBold is isFontWeightBold (:211-213).
func IsFontWeightBold(fontWeight FontSelectionValue) bool { return fontWeight >= BoldThreshold }

// RangeType is FontSelectionRange::RangeType (:248), which records whether a
// descriptor gave the range. The range of a face without the descriptor, or
// with `auto`, gives way to the axis of a variable font.
type RangeType uint8

const (
	SetFromAuto RangeType = iota
	SetExplicitly
)

// FontSelectionRange is Blink's FontSelectionRange (:247-299): the values
// of one axis a face can serve, from Minimum to Maximum inclusive. Compare two
// with Equal, which ignores the Type.
type FontSelectionRange struct {
	Minimum, Maximum FontSelectionValue
	Type             RangeType
}

// SingleValueRange is FontSelectionRange's constructor from one value
// (:250-251), of the type SetFromAuto.
func SingleValueRange(v FontSelectionValue) FontSelectionRange {
	return FontSelectionRange{Minimum: v, Maximum: v}
}

// Equal is FontSelectionRange::operator== (:262-264).
func (r FontSelectionRange) Equal(other FontSelectionRange) bool {
	return r.Minimum == other.Minimum && r.Maximum == other.Maximum
}

// IsRangeSetFromAuto is FontSelectionRange::IsRangeSetFromAuto (:270).
func (r FontSelectionRange) IsRangeSetFromAuto() bool { return r.Type == SetFromAuto }

// Negated is the range of the values of r with the opposite sign.
func (r FontSelectionRange) Negated() FontSelectionRange {
	return FontSelectionRange{Minimum: -r.Maximum, Maximum: -r.Minimum, Type: r.Type}
}

// IsValid is FontSelectionRange::IsValid (:266).
func (r FontSelectionRange) IsValid() bool { return r.Minimum <= r.Maximum }

// IsRange is FontSelectionRange::IsRange (:268).
func (r FontSelectionRange) IsRange() bool { return r.Maximum > r.Minimum }

// Expand is FontSelectionRange::Expand (:272-281).
func (r *FontSelectionRange) Expand(other FontSelectionRange) {
	if !r.IsValid() {
		*r = other
		return
	}
	r.Minimum = min(r.Minimum, other.Minimum)
	r.Maximum = max(r.Maximum, other.Maximum)
}

// Includes is FontSelectionRange::Includes (:283-285).
func (r FontSelectionRange) Includes(target FontSelectionValue) bool {
	return target >= r.Minimum && target <= r.Maximum
}

// ClampToRange is FontSelectionRange::ClampToRange (:291-293).
func (r FontSelectionRange) ClampToRange(value FontSelectionValue) FontSelectionValue {
	return min(max(value, r.Minimum), r.Maximum)
}

// FontSelectionRequest is Blink's FontSelectionRequest (:301-321): the
// weight, width and slope a computed style asks for
// (FontDescription::GetFontSelectionRequest).
type FontSelectionRequest struct {
	Weight, Width, Slope FontSelectionValue
}

// NormalRequest is the request of the initial font-weight, font-stretch and
// font-style.
var NormalRequest = FontSelectionRequest{Weight: NormalWeightValue, Width: NormalWidthValue, Slope: NormalSlopeValue}

// FontSelectionCapabilities is Blink's FontSelectionCapabilities
// (:349-387): the width, slope and weight ranges of a face. The zero value
// is Blink's default-constructed one, every range {0, 0} (:383-385). Compare
// two with Equal.
type FontSelectionCapabilities struct {
	Width, Slope, Weight FontSelectionRange
}

// NormalCapabilities is the capabilities of an @font-face rule without
// font-stretch, font-style and font-weight descriptors: normal_capabilities
// in FontFace::GetFontSelectionCapabilities (core/css/font_face.cc:671-674).
var NormalCapabilities = FontSelectionCapabilities{
	Width:  SingleValueRange(NormalWidthValue),
	Slope:  SingleValueRange(NormalSlopeValue),
	Weight: SingleValueRange(NormalWeightValue),
}

// Equal is FontSelectionCapabilities::operator== (:377-381).
func (c FontSelectionCapabilities) Equal(other FontSelectionCapabilities) bool {
	return c.Width.Equal(other.Width) && c.Slope.Equal(other.Slope) && c.Weight.Equal(other.Weight)
}

// Expand is FontSelectionCapabilities::Expand (:362-366).
func (c *FontSelectionCapabilities) Expand(other FontSelectionCapabilities) {
	c.Width.Expand(other.Width)
	c.Slope.Expand(other.Slope)
	c.Weight.Expand(other.Weight)
}

// IsValid is FontSelectionCapabilities::IsValid (:368-371).
func (c FontSelectionCapabilities) IsValid() bool {
	return c.Width.IsValid() && c.Slope.IsValid() && c.Weight.IsValid()
}
