package text

import (
	"math"
	"unicode/utf8"
)

// ShapeResultSpacing computes the letter-spacing and word-spacing of each
// character of a text, which ShapeResult.ApplySpacing adds to the advances.
// Blink's ShapeResultSpacing (platform/fonts/shaping/shape_result_spacing.cc
// @ feb46ee808abee961e9321277b70b55697d3f8ad), without its justification
// expansion and its canvas spacing.
type ShapeResultSpacing struct {
	text                     string  // text_
	allowWordSpacingAnywhere bool    // allow_word_spacing_anywhere_
	letterSpacing            float64 // letter_spacing_
	wordSpacing              float64 // word_spacing_
}

// NewShapeResultSpacing returns the spacing of text, without any spacing set.
// A space at the start of text gets word-spacing only if
// allowWordSpacingAnywhere.
func NewShapeResultSpacing(text string, allowWordSpacingAnywhere bool) *ShapeResultSpacing {
	return &ShapeResultSpacing{text: text, allowWordSpacingAnywhere: allowWordSpacingAnywhere}
}

// SetSpacing sets the letter-spacing and word-spacing in pixels, and reports
// whether either is not zero, so that there is spacing to apply
// (ShapeResultSpacing::SetSpacing, :20-33).
func (s *ShapeResultSpacing) SetSpacing(letterSpacing, wordSpacing float64) bool {
	s.letterSpacing = textRunLayoutUnit(letterSpacing)
	s.wordSpacing = textRunLayoutUnit(wordSpacing)
	return s.letterSpacing != 0 || s.wordSpacing != 0
}

// textRunLayoutUnit is v as Blink's TextRunLayoutUnit holds it: fixed point
// with 16 bits of fraction, made from a float by truncating and clamping to
// 32 bits (FixedPoint, platform/geometry/layout_unit.h:97-100 and :127-128 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func textRunLayoutUnit(v float64) float64 {
	const denominator = 1 << 16
	if math.IsNaN(v) {
		return 0
	}
	raw := math.Trunc(float64(float32(v)) * denominator)
	return min(max(raw, math.MinInt32), math.MaxInt32) / denominator
}

// ComputeSpacing returns what is added to the advance of the character at
// byte offset index of the text, in a run of a cursive script or not
// (ShapeResultSpacing::ComputeSpacing, :104-140).
func (s *ShapeResultSpacing) ComputeSpacing(index int, isCursiveScript bool) float64 {
	c, _ := utf8.DecodeRuneInString(s.text[index:])
	// A tab is not a space here (allow_tabs_).
	treatAsSpace := TreatAsSpace(c) && c != '\t'
	spacing := 0.0
	// Letter-spacing does not part the letters of a cursive script, but
	// does follow its word separators. It follows no zero-width character
	// of the BMP: Blink reads one UTF-16 code unit, a surrogate for a
	// character outside it, so it spaces those, zero-width or not.
	if s.letterSpacing != 0 && (!isCursiveScript || treatAsSpace) && (c > 0xFFFF || !TreatAsZeroWidthSpace(c)) {
		spacing += s.letterSpacing
	}
	if treatAsSpace && (s.allowWordSpacingAnywhere || index != 0 || c == '\u00A0') {
		spacing += s.wordSpacing
	}
	return spacing
}
