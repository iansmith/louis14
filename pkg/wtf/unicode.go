package wtf

import "slices"

// The tables of unicode_data.go and the questions the case mapping asks of
// them. They stand in for ICU's ucase and uchar data (ucase.cpp, uchar.cpp
// of ICU 78, third_party/icu @ d3c612f4414600bd06a68db89944df130b5bc248 in
// the DEPS of chromium feb46ee808abee961e9321277b70b55697d3f8ad).

type codePointRange struct{ lo, hi rune }

// simpleCaseMapping holds the simple mappings of one code point; 0 is none.
type simpleCaseMapping struct{ cp, lower, upper, title rune }

// fullCaseMapping holds the full mappings of one code point; "" is none.
type fullCaseMapping struct{ lower, title, upper string }

// classRange gives one class to a range of code points.
type classRange[C any] struct {
	lo, hi rune
	class  C
}

// generalCategory holds the groups of General_Category values the case
// mapping tells apart; gcOther is every other value.
type generalCategory uint8

const (
	gcOther generalCategory = iota
	gcLetter
	gcModifierLetter
	gcNumber
	gcSymbol
	gcPrivateUse
	gcMark
)

type generalCategoryRange = classRange[generalCategory]

// wordBreakClass is a character class of ICU's root word rules (see
// word_break_iterator.go).
type wordBreakClass uint8

const (
	wbOther wordBreakClass = iota
	wbCR
	wbLF
	wbNewline
	wbExtend
	wbZWJ
	wbFormat
	wbKatakana
	wbALetter
	wbHebrewLetter
	wbMidLetter
	wbMidNum
	wbMidNumLet
	wbNumeric
	wbExtendNumLet
	wbSingleQuote
	wbDoubleQuote
	wbRegionalIndicator
	wbWSegSpace
	wbHangulSyllable
	wbKanaKanji
)

type wordBreakRange = classRange[wordBreakClass]

// compareRange orders the code points lo to hi against c, for the binary
// search of a table of ranges.
func compareRange(lo, hi, c rune) int {
	switch {
	case hi < c:
		return -1
	case lo > c:
		return 1
	}
	return 0
}

func inRanges(ranges []codePointRange, c rune) bool {
	_, found := slices.BinarySearchFunc(ranges, c, func(r codePointRange, c rune) int {
		return compareRange(r.lo, r.hi, c)
	})
	return found
}

// IsExtendedPictographic reports whether c has the property
// Extended_Pictographic: ICU's u_hasBinaryProperty(c,
// UCHAR_EXTENDED_PICTOGRAPHIC), which the word break rules and Blink's
// Character::IsExtendedPictographic ask (platform/text/character.cc:243-245
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func IsExtendedPictographic(c rune) bool {
	return inRanges(extendedPictographicRanges, c)
}

// classOf returns the class of c, the zero class if no range holds it.
func classOf[C any](ranges []classRange[C], c rune) C {
	i, found := slices.BinarySearchFunc(ranges, c, func(r classRange[C], c rune) int {
		return compareRange(r.lo, r.hi, c)
	})
	if !found {
		var none C
		return none
	}
	return ranges[i].class
}

func simpleMapping(c rune) (simpleCaseMapping, bool) {
	i, found := slices.BinarySearchFunc(simpleCaseMappings, c, func(m simpleCaseMapping, c rune) int {
		return int(m.cp) - int(c)
	})
	if !found {
		return simpleCaseMapping{}, false
	}
	return simpleCaseMappings[i], true
}

// simpleLower is u_tolower: the Simple_Lowercase_Mapping of c.
func simpleLower(c rune) rune {
	if m, ok := simpleMapping(c); ok && m.lower != 0 {
		return m.lower
	}
	return c
}

// simpleUpper is u_toupper: the Simple_Uppercase_Mapping of c.
func simpleUpper(c rune) rune {
	if m, ok := simpleMapping(c); ok && m.upper != 0 {
		return m.upper
	}
	return c
}

// simpleTitle is u_totitle: the Simple_Titlecase_Mapping of c, which is the
// uppercase one where UnicodeData.txt names none.
func simpleTitle(c rune) rune {
	if m, ok := simpleMapping(c); ok {
		if m.title != 0 {
			return m.title
		}
		if m.upper != 0 {
			return m.upper
		}
	}
	return c
}

// isCased is ucase_getType(c) != UCASE_NONE.
func isCased(c rune) bool { return inRanges(casedRanges, c) }

// isCaseIgnorable is the UCASE_IGNORABLE bit of ucase_getTypeOrIgnorable.
func isCaseIgnorable(c rune) bool { return inRanges(caseIgnorableRanges, c) }

// isSoftDotted is ucase_isSoftDotted.
func isSoftDotted(c rune) bool { return inRanges(softDottedRanges, c) }

// dotType is the answer of ICU's getDotType (ucase.cpp:687 @ ICU 78).
type dotType uint8

const (
	// dotNone: a base character that is not Soft_Dotted.
	dotNone dotType = iota
	// dotSoftDotted: UCASE_SOFT_DOTTED.
	dotSoftDotted
	// dotAbove: UCASE_ABOVE, Canonical_Combining_Class 230.
	dotAbove
	// dotOtherAccent: UCASE_OTHER_ACCENT, another class that is not 0.
	dotOtherAccent
)

func dotTypeOf(c rune) dotType {
	switch {
	case c < 0x0300:
		// No combining mark is below U+0300.
		if isSoftDotted(c) {
			return dotSoftDotted
		}
		return dotNone
	case inRanges(combiningClassAboveRanges, c):
		return dotAbove
	case inRanges(combiningClassOtherRanges, c):
		return dotOtherAccent
	case isSoftDotted(c):
		return dotSoftDotted
	}
	return dotNone
}

func generalCategoryOf(c rune) generalCategory { return classOf(generalCategoryRanges, c) }

// isAlpha is u_isalpha: General_Category L.
func isAlpha(c rune) bool {
	gc := generalCategoryOf(c)
	return gc == gcLetter || gc == gcModifierLetter
}

// IsGcMark is General_Category M (unicode::IsGcMark, platform/text/character.h:83
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func IsGcMark(c rune) bool { return generalCategoryOf(c) == gcMark }

// isLNS is ustrcase_isLNS (ucasemap_imp.h:82-89 @ ICU 78): a letter, number,
// symbol or private use character; a modifier letter only if it is cased.
func isLNS(c rune) bool {
	switch generalCategoryOf(c) {
	case gcLetter, gcNumber, gcSymbol, gcPrivateUse:
		return true
	case gcModifierLetter:
		return isCased(c)
	}
	return false
}
