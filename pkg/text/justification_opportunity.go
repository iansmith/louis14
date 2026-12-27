package text

import (
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/text/ @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// justificationType is the type of a character justification has just looked at
// (JustificationContext::Type, justification_opportunity.h:66-70).
type justificationType uint8

const (
	justificationNormal justificationType = iota
	justificationAtomicInline
	justificationCursive
)

// JustificationContext is what is carried from one character of a line to the
// next while its justification opportunities are looked for: Blink's
// JustificationContext (justification_opportunity.h:21-80). Make one with
// NewJustificationContext.
type JustificationContext struct {
	previousType       justificationType // previous_type_
	isAfterOpportunity bool              // is_after_opportunity_
}

// NewJustificationContext returns the context of the start of a line, where
// there is no opportunity before the first character.
func NewJustificationContext() JustificationContext {
	return JustificationContext{isAfterOpportunity: true}
}

// CheckOpportunity reports whether a line of text-justify method can be expanded
// just before ch, and just after it, and moves the context past ch. It knows
// nothing of the ends of the line: after the last character of one there is no
// opportunity, whatever it says (JustificationContext::CheckOpportunity,
// justification_opportunity.cc:34-124). Blink has a form of it for strings of
// 8-bit characters, which gives the same answers for those.
func (c *JustificationContext) CheckOpportunity(method css.TextJustify, ch rune) (before, after bool) {
	if IsDefaultIgnorable(ch) {
		return false, false
	}
	charType := justificationNormal
	if ch == objectReplacementCharacter {
		charType = justificationAtomicInline
	} else if IsCursiveScriptCharacter(ch) {
		charType = justificationCursive
	}
	previousType, wasAfterOpportunity := c.previousType, c.isAfterOpportunity
	c.previousType, c.isAfterOpportunity = charType, false

	switch method {
	case css.TextJustifyNone:
		return false, false
	case css.TextJustifyInterCharacter:
		if charType != justificationNormal {
			// There is an opportunity between an atomic inline or a
			// cursive letter and a character of another type, but none
			// after it: the next character may be of the same type.
			return !wasAfterOpportunity && previousType != charType, false
		}
	case css.TextJustifyInterWord:
		c.isAfterOpportunity = TreatAsSpace(ch)
		return false, c.isAfterOpportunity
	default: // auto
		if TreatAsSpace(ch) {
			c.isAfterOpportunity = true
			return false, true
		}
		if !IsCjkIdeographOrSymbol(ch) {
			return false, false
		}
	}
	// There are opportunities on both sides, but only one between two such
	// characters.
	c.isAfterOpportunity = true
	return !wasAfterOpportunity, true
}

// countOpportunity returns how many opportunities there are around ch
// (JustificationContext::CountOpportunity16, justification_opportunity.h:48-51).
func (c *JustificationContext) countOpportunity(method css.TextJustify, ch rune) int {
	count := 0
	before, after := c.CheckOpportunity(method, ch)
	if before {
		count++
	}
	if after {
		count++
	}
	return count
}

// countOpportunities returns how many opportunities str has, a stretch of a line
// of the base direction direction. The characters are looked at from left to
// right, each grapheme cluster by its first one (JustificationContext::
// CountOpportunities, justification_opportunity.cc:138-177). Those of an ASCII
// string need no search for clusters, as in Blink those of an 8-bit one.
func (c *JustificationContext) countOpportunities(method css.TextJustify, str string, direction geometry.Direction) int {
	var ends []int // nil where each byte is a cluster
	clusters := len(str)
	if !isASCII(str) {
		ends = GraphemeClusterEnds(str)
		clusters = len(ends)
	}
	count := 0
	for i := range clusters {
		if direction == geometry.DirectionRTL {
			i = clusters - 1 - i
		}
		start := i
		if ends != nil && i > 0 {
			start = ends[i-1]
		}
		ch, _ := utf8.DecodeRuneInString(str[start:])
		count += c.countOpportunity(method, ch)
	}
	return count
}

// isASCII reports whether str has only ASCII characters.
func isASCII(str string) bool {
	for i := range len(str) {
		if str[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
