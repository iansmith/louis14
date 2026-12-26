package text

import "louis14/pkg/geometry/layoutunit"

// Blink sources named in this file are under
// third_party/blink/renderer/platform/ @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159) unless another commit
// is named.
//
// The functions of this file do nothing yet (LOU-1519).

// EastAsianSpacingType is a character's East_Asian_Spacing property (UTR #59):
// EastAsianSpacingType (text/east_asian_spacing_type.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type EastAsianSpacingType uint8

const (
	EastAsianSpacingOther EastAsianSpacingType = iota
	EastAsianSpacingNarrow
	EastAsianSpacingConditional
	EastAsianSpacingWide
)

// GetEastAsianSpacingType is unicode::GetEastAsianSpacingType
// (text/character.cc:119).
func GetEastAsianSpacingType(c rune) EastAsianSpacingType { return EastAsianSpacingOther }

// MayNeedEastAsianSpacing is unicode::MayNeedEastAsianSpacing
// (text/character.h:347).
func MayNeedEastAsianSpacing(c rune) bool { return false }

// OffsetWithSpacing is a spacing to add before the character at Offset
// (fonts/shaping/shape_result.h:107).
type OffsetWithSpacing struct {
	Offset  int
	Spacing float64
}

// ApplyTextAutoSpacing is ShapeResult::ApplyTextAutoSpacing
// (fonts/shaping/shape_result.cc:1266).
func (r *ShapeResult) ApplyTextAutoSpacing(offsets []OffsetWithSpacing) { r.EnsurePositionData() }

// HasAutoSpacingAfter is ShapeResult::HasAutoSpacingAfter
// (fonts/shaping/shape_result.cc:1251).
func (r *ShapeResult) HasAutoSpacingAfter(offset int) bool { return false }

// HasAutoSpacingBefore is ShapeResult::HasAutoSpacingBefore
// (fonts/shaping/shape_result.cc:1262).
func (r *ShapeResult) HasAutoSpacingBefore(offset int) bool { return false }

// UnapplyAutoSpacing is ShapeResult::UnapplyAutoSpacing
// (fonts/shaping/shape_result.cc:1409).
func (r *ShapeResult) UnapplyAutoSpacing(spacingWidth float64, start, breakOffset int) *ShapeResult {
	return r.SubRange(start, breakOffset)
}

// AdjustOffsetForAutoSpacing is ShapeResult::AdjustOffsetForAutoSpacing
// (fonts/shaping/shape_result.cc:1437).
func (r *ShapeResult) AdjustOffsetForAutoSpacing(text string, spacingWidth float64, offset int, position layoutunit.LayoutUnit) int {
	return offset
}
