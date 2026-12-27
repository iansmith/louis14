package text

import (
	"math"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
)

// Lines named in this file are of platform/fonts/shaping/shape_result_spacing.cc
// @ feb46ee808abee961e9321277b70b55697d3f8ad.

// ShapeResultSpacing computes the letter-spacing and word-spacing of each
// character of a text, which ShapeResult.ApplySpacing adds to the advances, or
// the expansion that justifies a line, which ShapeResult.ApplyExpansion adds.
// Blink's ShapeResultSpacing, without its canvas spacing.
type ShapeResultSpacing struct {
	text                     string  // text_
	allowWordSpacingAnywhere bool    // allow_word_spacing_anywhere_
	letterSpacing            float64 // letter_spacing_
	wordSpacing              float64 // word_spacing_

	// What is left of the expansion, and of the opportunities it is for.
	expansion                 float64              // expansion_
	expansionOpportunityCount int                  // expansion_opportunity_count_
	expansionPerOpportunity   float64              // expansion_per_opportunity_
	justificationContext      JustificationContext // justification_context_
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
	s.letterSpacing = layoutunit.TextRunLayoutUnit(letterSpacing)
	s.wordSpacing = layoutunit.TextRunLayoutUnit(wordSpacing)
	return s.letterSpacing != 0 || s.wordSpacing != 0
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

// HasExpansion reports whether there is expansion left to apply.
func (s *ShapeResultSpacing) HasExpansion() bool { return s.expansionOpportunityCount > 0 }

// ExpansionOpportunityCount is the number of places left to expand.
func (s *ShapeResultSpacing) ExpansionOpportunityCount() int { return s.expansionOpportunityCount }

// ExpansionSetup divides an expansion among the justification opportunities of
// a line: NewExpansionSetup, a count of everything on the line from left to
// right, and Finish (ShapeResultSpacing::ExpansionSetup, :35-77, whose
// destructor is Finish). There is no opportunity at either end of the line: no
// caller in Blink allows a leading or trailing one.
type ExpansionSetup struct {
	spacing *ShapeResultSpacing
	context JustificationContext
}

// NewExpansionSetup starts dividing expansion, more than 0 pixels, for spacing.
func NewExpansionSetup(expansion float64, spacing *ShapeResultSpacing) *ExpansionSetup {
	context := NewJustificationContext()
	spacing.expansion = expansion
	spacing.expansionOpportunityCount = 0
	spacing.justificationContext = context
	return &ExpansionSetup{spacing: spacing, context: context}
}

// CountText counts the opportunities of a text of the line.
func (e *ExpansionSetup) CountText(method css.TextJustify, text string, direction geometry.Direction) {
	e.spacing.expansionOpportunityCount += e.context.countOpportunities(method, text, direction)
}

// CountCharacter counts the opportunities around a character that stands for
// something else than text.
func (e *ExpansionSetup) CountCharacter(method css.TextJustify, c rune) {
	e.spacing.expansionOpportunityCount += e.context.countOpportunity(method, c)
}

// Finish makes spacing ready for ComputeExpansion.
func (e *ExpansionSetup) Finish() {
	s := e.spacing
	if e.context.isAfterOpportunity && s.expansionOpportunityCount > 0 {
		s.expansionOpportunityCount--
	}
	if s.expansionOpportunityCount > 0 {
		// A division of FixedPoint<16> numbers, which rounds down.
		const denominator = 1 << 16
		s.expansionPerOpportunity = math.Floor(s.expansion*denominator/float64(s.expansionOpportunityCount)) / denominator
	}
}

// nextExpansion takes the expansion of one opportunity; the last one gets all
// that is left (ShapeResultSpacing::NextExpansion, :87-102).
func (s *ShapeResultSpacing) nextExpansion() float64 {
	s.justificationContext.isAfterOpportunity = true
	s.expansionOpportunityCount--
	expansion := s.expansionPerOpportunity
	if s.expansionOpportunityCount == 0 {
		expansion = s.expansion
	}
	s.expansion -= expansion
	return expansion
}

// ComputeExpansion returns how much a line of text-justify method is expanded
// before the character at byte offset index of the text and after it. It has to
// be called for each character that was counted, in the same order
// (ShapeResultSpacing::ComputeExpansion, :142-166).
func (s *ShapeResultSpacing) ComputeExpansion(method css.TextJustify, index int) (before, after float64) {
	if index >= len(s.text) {
		return 0, 0
	}
	c, _ := utf8.DecodeRuneInString(s.text[index:])
	return s.ComputeCharacterExpansion(method, c)
}

// ComputeCharacterExpansion is ComputeExpansion for a character that stands for
// something else than text (:168-196).
func (s *ShapeResultSpacing) ComputeCharacterExpansion(method css.TextJustify, c rune) (before, after float64) {
	if !s.HasExpansion() {
		return 0, 0
	}
	opportunityBefore, opportunityAfter := s.justificationContext.CheckOpportunity(method, c)
	if opportunityBefore {
		before = s.nextExpansion()
	}
	if opportunityAfter && s.HasExpansion() {
		after = s.nextExpansion()
	}
	return before, after
}
