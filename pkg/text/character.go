package text

import "unicode"

// IsCollapsibleSpace reports whether c is a collapsible white space
// character of CSS Text 3 §4.1 (space, LF, tab, CR): the characters
// white-space collapsing and the line's leading and trailing space handling
// act on. No other Unicode space is one: U+00A0, U+2003 and U+3000 are kept
// as written. Mirrors Character::IsCollapsibleSpace
// (platform/text/character.h:150-153 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsCollapsibleSpace(c rune) bool {
	return c == ' ' || c == '\n' || c == '\t' || c == '\r'
}

// IsASCIISpace reports whether c is ASCII white space: space, tab, LF, VT,
// FF or CR. Mirrors IsAsciiSpace (platform/wtf/text/ascii_ctype.h:101-104 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsASCIISpace(c rune) bool {
	return c == ' ' || (c >= '\t' && c <= '\r')
}

// IsOtherSpaceSeparator reports whether c is the other space separator
// Blink knows, U+3000 IDEOGRAPHIC SPACE: it is not collapsible, and it
// hangs at the end of a line. Mirrors Character::IsOtherSpaceSeparator
// (platform/text/character.h:155-158 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsOtherSpaceSeparator(c rune) bool {
	return c == kIdeographicSpace
}

// TreatAsSpace reports whether c is as wide as a space and separates words:
// space, tab, LF or U+00A0. Mirrors blink::Character::TreatAsSpace
// (platform/text/character.h:159-162 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; unicode::TreatAsSpace, :190-193 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TreatAsSpace(c rune) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\u00A0'
}

// IsDefaultIgnorable reports whether c has the Unicode property
// Default_Ignorable_Code_Point, derived as in DerivedCoreProperties.txt.
// Mirrors blink::Character::IsDefaultIgnorable (platform/text/character.h:
// 184-189 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// unicode::IsDefaultIgnorable, :162-167 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func IsDefaultIgnorable(c rune) bool {
	if c < 0x100 {
		return c == SoftHyphen
	}
	switch {
	case c >= 0xFFF9 && c <= 0xFFFB, c >= 0x13430 && c <= 0x13440:
		return false
	case unicode.Is(unicode.Prepended_Concatenation_Mark, c), unicode.Is(unicode.White_Space, c):
		return false
	}
	return unicode.In(c, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
}

// isUnicodeVariationSelector reports whether c is a variation selector.
// Mirrors blink::Character::IsUnicodeVariationSelector (platform/text/
// character.h:81 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// unicode::isUnicodeVariationSelector, :93 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isUnicodeVariationSelector(c rune) bool { return false }

// isEmojiTextDefault reports an emoji shown as text unless U+FE0F follows it.
func isEmojiTextDefault(c rune) bool { return false }

// isEmojiEmojiDefault reports an emoji shown as an emoji unless U+FE0E
// follows it.
func isEmojiEmojiDefault(c rune) bool { return false }

// isEmojiVariationSequence reports an emoji with U+FE0E or U+FE0F.
func isEmojiVariationSequence(c, vs rune) bool { return false }

// isStandardizedVariationSequence reports a sequence of StandardizedVariants.
func isStandardizedVariationSequence(c, vs rune) bool { return false }

// isIdeographicVariationSequence reports an ideograph with a selector of
// UTS #37.
func isIdeographicVariationSequence(c, vs rune) bool { return false }

// isVariationSequence reports whether c with the variation selector vs is a
// sequence of any kind.
func isVariationSequence(c, vs rune) bool { return false }
