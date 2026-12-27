package text

import (
	"cmp"
	"slices"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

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

// TreatAsZeroWidthSpace reports whether c takes no space of its own: form
// feed, carriage return, U+FFFC or a default-ignorable, U+200C and U+200D
// among them. Mirrors unicode::TreatAsZeroWidthSpace and the
// TreatAsZeroWidthSpaceInComplexScript it calls (platform/text/character.h:
// 194-197 and :169-175 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TreatAsZeroWidthSpace(c rune) bool {
	return c == '\f' || c == '\r' || c == objectReplacementCharacter || IsDefaultIgnorable(c)
}

// objectReplacementCharacter stands for an atomic inline in the text of a line.
const objectReplacementCharacter = '\uFFFC'

// IsCjkIdeographOrSymbol reports whether c is an ideograph, a kana or a symbol
// of East Asian text, on both sides of which a justified line can be expanded.
// Mirrors unicode::IsCjkIdeographOrSymbol (platform/text/character.h:110-113 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func IsCjkIdeographOrSymbol(c rune) bool {
	// Below U+02C7 is likely a common case.
	return c >= 0x2C7 && unicode.Is(cjkIdeographOrSymbol, c)
}

// isUnicodeVariationSelector reports whether c is a variation selector: one
// of the first three Mongolian ones or of VARIATION SELECTOR-1 to -256.
// Mirrors blink::Character::IsUnicodeVariationSelector (platform/text/
// character.h:81 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// unicode::IsUnicodeVariationSelector, :93 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isUnicodeVariationSelector(c rune) bool {
	return c >= 0x180B && c <= 0x180D || c >= 0xFE00 && c <= 0xFE0F || c >= 0xE0100 && c <= 0xE01EF
}

// containsVariationSelector reports whether text has a variation selector.
// A character is decoded only at a byte the UTF-8 form of a selector starts
// with (0xE1 for U+180B to U+180D, 0xEF for U+FE00 to U+FE0F, 0xF3 for
// U+E0100 to U+E01EF): every text that is shaped passes through here.
//
// no Blink analog: Blink meets the selectors in HarfBuzz's glyph lookups
// (HarfBuzzGetGlyph, platform/fonts/shaping/harfbuzz_face.cc:88-229 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func containsVariationSelector(text string) bool {
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case 0xE1, 0xEF, 0xF3:
			if c, _ := utf8.DecodeRuneInString(text[i:]); isUnicodeVariationSelector(c) {
				return true
			}
		}
	}
	return false
}

// isUnicodeEmojiVariationSelector reports whether c is the selector of the
// text or of the emoji presentation. Mirrors
// blink::Character::IsUnicodeEmojiVariationSelector (platform/text/
// character.h:91 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// unicode::IsUnicodeEmojiVariationSelector, :104 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isUnicodeEmojiVariationSelector(c rune) bool {
	return c == variationSelector15 || c == variationSelector16
}

// isEmoji reports whether c has the property Emoji, as the ASCII digits do.
// Mirrors blink::Character::IsEmoji (platform/text/character_emoji.cc:320-322
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isEmoji(c rune) bool { return unicode.Is(emoji, c) }

// isEmojiTextDefault reports whether c is an emoji shown as text unless
// U+FE0F follows it. Mirrors blink::Character::IsEmojiTextDefault
// (platform/text/character_emoji.cc:323-326 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isEmojiTextDefault(c rune) bool { return isEmoji(c) && !isEmojiEmojiDefault(c) }

// isEmojiEmojiDefault reports whether c is an emoji shown as an emoji unless
// U+FE0E follows it. Mirrors blink::Character::IsEmojiEmojiDefault
// (platform/text/character_emoji.cc:328-330 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isEmojiEmojiDefault(c rune) bool { return unicode.Is(emojiPresentation, c) }

// isEmojiVariationSequence reports whether c is an emoji and vs one of its
// two selectors. Mirrors blink::Character::IsEmojiVariationSequence
// (platform/text/character_variation_sequences.cc:463-465 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isEmojiVariationSequence(c, vs rune) bool {
	return isUnicodeEmojiVariationSelector(vs) && isEmoji(c)
}

// isStandardizedVariationSequence reports whether c with the selector vs is
// in StandardizedVariants.txt and c is not above U+FFFF, whose sequences
// Blink's list misses (gen_variation_sequences.go). Mirrors
// blink::Character::IsStandardizedVariationSequence (platform/text/
// character_variation_sequences.cc:447-461 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isStandardizedVariationSequence(c, vs rune) bool {
	characters, ok := standardizedVariationSequences[vs]
	return ok && unicode.Is(characters, c)
}

// isIdeographicVariationSequence reports whether c with the selector vs is an
// Ideographic Variation Sequence of UTS #37: an ideograph that does not
// decompose, and a selector from U+E0100 to U+E01EF. Mirrors
// blink::Character::IsIdeographicVariationSequence (platform/text/
// character_variation_sequences.cc:472-481 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). ideographic is of Unicode 17
// like Blink's ICU (source/common/unicode/uchar.h:64 @ icu
// d3c612f4414600bd06a68db89944df130b5bc248); unicode.Ideographic is older.
func isIdeographicVariationSequence(c, vs rune) bool {
	return vs >= 0xE0100 && vs <= 0xE01EF && unicode.Is(ideographic, c) &&
		len(norm.NFKD.PropertiesString(string(c)).Decomposition()) == 0
}

// isVariationSequence reports whether c with the selector vs is a variation
// sequence of any kind. Mirrors blink::Character::IsVariationSequence
// (platform/text/character_variation_sequences.cc:483-487 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isVariationSequence(c, vs rune) bool {
	return isEmojiVariationSequence(c, vs) || isStandardizedVariationSequence(c, vs) || isIdeographicVariationSequence(c, vs)
}

// hanKerningCharTypeEntry is an entry of hanKerningCharTypes.
type hanKerningCharTypeEntry struct {
	character rune
	charType  HanKerningCharType
}

// hanKerningCharTypesOfASCII is hanKerningCharTypes for ASCII: in Latin text
// with curly quotes the searches would take longer than the rest of the kerning.
var hanKerningCharTypesOfASCII = func() (types [utf8.RuneSelf]HanKerningCharType) {
	for _, entry := range hanKerningCharTypes {
		if entry.character < utf8.RuneSelf {
			types[entry.character] = entry.charType
		}
	}
	return types
}()

// GetHanKerningCharType returns the type of c without looking at a font.
// Mirrors unicode::GetHanKerningCharType (platform/text/character.cc:115 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func GetHanKerningCharType(c rune) HanKerningCharType {
	if c >= 0 && c < utf8.RuneSelf {
		return hanKerningCharTypesOfASCII[c]
	}
	i, ok := slices.BinarySearchFunc(hanKerningCharTypes[:], c, func(entry hanKerningCharTypeEntry, c rune) int {
		return cmp.Compare(entry.character, c)
	})
	if !ok {
		return HanKerningOther
	}
	return hanKerningCharTypes[i].charType
}

// maybeHanKerningOpenOrCloseFast reports whether c is in the ranges that have
// every HanKerningOpen, HanKerningClose and quote character, among others: a
// check without the table. Mirrors unicode::MaybeHanKerningOpenOrCloseFast
// (platform/text/character.h:141-144 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func maybeHanKerningOpenOrCloseFast(c rune) bool {
	return c >= 0x2018 && c <= 0x301F || c >= 0xFF08 && c <= 0xFF60
}

// MaybeHanKerningOpen reports whether c is full-width opening punctuation in
// some font: a quote is only in the fonts where it is full-width. Mirrors
// unicode::MaybeHanKerningOpen (platform/text/character.h:148-151 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func MaybeHanKerningOpen(c rune) bool {
	if !maybeHanKerningOpenOrCloseFast(c) {
		return false
	}
	charType := GetHanKerningCharType(c)
	return charType == HanKerningOpen || charType == HanKerningOpenQuote
}

// MaybeHanKerningClose is MaybeHanKerningOpen for closing punctuation. Whether
// a dot, a colon or a semicolon is closing depends on the font too, but for
// those it is false. Mirrors unicode::MaybeHanKerningClose (platform/text/
// character.h:152-155 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func MaybeHanKerningClose(c rune) bool {
	if !maybeHanKerningOpenOrCloseFast(c) {
		return false
	}
	charType := GetHanKerningCharType(c)
	return charType == HanKerningClose || charType == HanKerningCloseQuote
}

// MaybeHanKerningMiddle reports whether c is a middle dot or the ideographic
// space. Mirrors unicode::MaybeHanKerningMiddle (platform/text/character.h:
// 157-159 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func MaybeHanKerningMiddle(c rune) bool { return GetHanKerningCharType(c) == HanKerningMiddle }
