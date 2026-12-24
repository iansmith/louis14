package text

import (
	"unicode"

	"github.com/go-text/typesetting/language"

	"louis14/pkg/wtf"
)

// emojiSegmentationCategory is the class of a character in the grammar of
// scanEmojiPresentation. Mirrors EmojiSegmentationCategory
// (platform/text/emoji_segmentation_category.h:14 @
// feb46ee808abee961e9321277b70b55697d3f8ad), without the values no character
// has.
type emojiSegmentationCategory uint8

const (
	emojiCategoryEmoji emojiSegmentationCategory = iota
	emojiCategoryEmojiTextPresentation
	emojiCategoryEmojiEmojiPresentation
	emojiCategoryEmojiModifierBase
	emojiCategoryEmojiModifier
	emojiCategoryRegionalIndicator
	emojiCategoryKeycapBase
	emojiCategoryCombiningEnclosingKeycap
	emojiCategoryCombiningEnclosingCircleBackslash
	emojiCategoryZWJ
	emojiCategoryVS15
	emojiCategoryVS16
	emojiCategoryTagBase
	emojiCategoryTagSequence
	emojiCategoryTagTerm
	// emojiCategoryNone: any other character. Mirrors
	// EmojiSegmentationCategory::kMaxCategory
	// (platform/text/emoji_segmentation_category.h:32 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	emojiCategoryNone
)

const (
	variationSelector15 = 0xFE0E
	variationSelector16 = 0xFE0F
)

// getEmojiSegmentationCategory mirrors GetEmojiSegmentationCategory
// (platform/text/emoji_segmentation_category_inline_header.h:15-75 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the more specific classes come
// first.
func getEmojiSegmentationCategory(ch rune) emojiSegmentationCategory {
	if ch <= unicode.MaxASCII {
		if isEmojiKeycapBase(ch) {
			return emojiCategoryKeycapBase
		}
		return emojiCategoryNone
	}
	switch {
	case ch == 0x20E3:
		return emojiCategoryCombiningEnclosingKeycap
	case ch == 0x20E0:
		return emojiCategoryCombiningEnclosingCircleBackslash
	case ch == zeroWidthJoiner:
		return emojiCategoryZWJ
	case ch == variationSelector15:
		return emojiCategoryVS15
	case ch == variationSelector16:
		return emojiCategoryVS16
	case ch == 0x1F3F4: // WAVING BLACK FLAG
		return emojiCategoryTagBase
	case isEmojiTagSequence(ch):
		return emojiCategoryTagSequence
	case ch == 0xE007F: // CANCEL TAG
		return emojiCategoryTagTerm
	case unicode.Is(emojiModifierBase, ch):
		return emojiCategoryEmojiModifierBase
	case isEmojiModifier(ch):
		return emojiCategoryEmojiModifier
	case isRegionalIndicator(ch):
		return emojiCategoryRegionalIndicator
	case unicode.Is(emojiPresentation, ch):
		return emojiCategoryEmojiEmojiPresentation
	case unicode.Is(emoji, ch):
		return emojiCategoryEmojiTextPresentation
	case isExtendedPictographic(ch) && language.LookupScript(ch) == language.Unknown:
		// Reserved for emoji. An unassigned character has no script (UAX #24).
		return emojiCategoryEmoji
	}
	return emojiCategoryNone
}

// isEmojiKeycapBase mirrors IsEmojiKeycapBase (platform/text/character.h:228 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isEmojiKeycapBase(ch rune) bool {
	return ch >= '0' && ch <= '9' || ch == '#' || ch == '*'
}

// isEmojiModifier mirrors IsModifier (platform/text/character.h:232-234 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isEmojiModifier(ch rune) bool {
	return ch >= 0x1F3FB && ch <= 0x1F3FF
}

// isRegionalIndicator mirrors IsRegionalIndicator (platform/text/character.h:231
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func isRegionalIndicator(ch rune) bool {
	return ch >= 0x1F1E6 && ch <= 0x1F1FF
}

// isEmojiTagSequence reports a tag digit or a tag small letter. Mirrors
// IsEmojiTagSequence (platform/text/character.cc:236-241 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isEmojiTagSequence(ch rune) bool {
	return ch >= 0xE0030 && ch <= 0xE0039 || ch >= 0xE0061 && ch <= 0xE007A
}

// isExtendedPictographic mirrors IsExtendedPictographic
// (platform/text/character.cc:243-245 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isExtendedPictographic(ch rune) bool {
	return wtf.IsExtendedPictographic(ch)
}

// maybeEmojiPresentation reports whether ch may be part of an emoji: a quick
// test, true for many characters that are not. Mirrors MaybeEmojiPresentation
// (platform/text/character.cc:273-282 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func maybeEmojiPresentation(ch rune) bool {
	if ch <= unicode.MaxASCII {
		return isEmojiKeycapBase(ch)
	}
	return ch == zeroWidthJoiner || ch >= 0x203C && ch <= 0x2B55 ||
		ch == variationSelector15 || ch == variationSelector16 ||
		ch == 0x3030 || ch == 0x303D || ch == 0x3297 || ch == 0x3299 ||
		ch >= 0x10000
}
