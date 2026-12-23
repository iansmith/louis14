/* Copyright 2019 Google LLC
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     https://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// This file is a change of emoji_presentation_scanner.rl of
// https://github.com/google/emoji-segmenter at
// 955936be8b391e00835257059607d7c5b72ce744, the revision Chromium
// feb46ee808abee961e9321277b70b55697d3f8ad uses: its Ragel grammar is written
// out by hand in Go. LICENSE.emoji-segmenter is its license.

package text

import "unicode/utf8"

// scanEmojiPresentation returns the length in bytes of the first token of
// text, which is not empty, whether the token is an emoji in emoji
// presentation, and whether a variation selector says so. Mirrors
// scan_emoji_presentation (emoji_presentation_scanner.rl:102-124). A token is
// the longest match of the grammar (:30-98):
//
//	any_emoji VS15 | KEYCAP_BASE VS15 COMBINING_ENCLOSING_KEYCAP   text, VS
//	any_emoji VS16 | KEYCAP_BASE VS16 COMBINING_ENCLOSING_KEYCAP   emoji, VS
//	any_emoji COMBINING_ENCLOSING_CIRCLE_BACKSLASH                 emoji
//	EMOJI_MODIFIER_BASE EMOJI_MODIFIER                             emoji
//	REGIONAL_INDICATOR REGIONAL_INDICATOR                          emoji
//	TAG_BASE TAG_SEQUENCE+ TAG_TERM                                emoji
//	element (ZWJ element)+, where element is any_emoji,
//	  any_emoji VS16 or EMOJI_MODIFIER_BASE EMOJI_MODIFIER         emoji
//	EMOJI_EMOJI_PRESENTATION | TAG_BASE | EMOJI_MODIFIER_BASE      emoji
//	any                                                            text
func scanEmojiPresentation(text string) (width int, isEmoji, hasVs bool) {
	first, width := emojiCategoryAt(text, 0)
	if first != emojiCategoryRegionalIndicator && !first.isAnyEmoji() {
		return width, false, false
	}
	second, secondEnd := emojiCategoryAt(text, width)
	if first == emojiCategoryRegionalIndicator {
		if second == first {
			return secondEnd, true, false
		}
		return width, false, false
	}

	switch second {
	case emojiCategoryVS15, emojiCategoryVS16:
		isEmoji = second == emojiCategoryVS16
		if first == emojiCategoryKeycapBase {
			if third, thirdEnd := emojiCategoryAt(text, secondEnd); third == emojiCategoryCombiningEnclosingKeycap {
				return thirdEnd, isEmoji, true
			}
		}
		if !isEmoji {
			return secondEnd, false, true
		}
	case emojiCategoryCombiningEnclosingCircleBackslash:
		return secondEnd, true, false
	case emojiCategoryTagSequence:
		if first == emojiCategoryTagBase {
			category, end := second, secondEnd
			for category == emojiCategoryTagSequence {
				category, end = emojiCategoryAt(text, end)
			}
			if category == emojiCategoryTagTerm {
				return end, true, false
			}
		}
	}

	elementEnd := width
	if second.endsEmojiElement(first) {
		elementEnd = secondEnd
	}
	end := elementEnd
	for {
		category, zwjEnd := emojiCategoryAt(text, end)
		if category != emojiCategoryZWJ {
			break
		}
		next := scanEmojiZWJElement(text, zwjEnd)
		if next == zwjEnd {
			break
		}
		end = next
	}
	switch {
	case end > elementEnd:
		return end, true, false
	case elementEnd > width: // any_emoji VS16, or a modifier sequence
		return elementEnd, true, second == emojiCategoryVS16
	}
	isEmoji = first == emojiCategoryEmojiEmojiPresentation || first == emojiCategoryTagBase ||
		first == emojiCategoryEmojiModifierBase
	return width, isEmoji, false
}

// scanEmojiZWJElement returns the end of the emoji_zwj_element at pos, or pos
// if there is none.
func scanEmojiZWJElement(text string, pos int) int {
	first, end := emojiCategoryAt(text, pos)
	if !first.isAnyEmoji() {
		return pos
	}
	second, secondEnd := emojiCategoryAt(text, end)
	if second.endsEmojiElement(first) {
		return secondEnd
	}
	return end
}

// endsEmojiElement reports whether a character of category c after one of
// category first, which is any_emoji, is in the same emoji_zwj_element.
func (c emojiSegmentationCategory) endsEmojiElement(first emojiSegmentationCategory) bool {
	return c == emojiCategoryVS16 || first == emojiCategoryEmojiModifierBase && c == emojiCategoryEmojiModifier
}

// emojiCategoryAt returns the category of the character at pos and the end of
// the character; emojiCategoryNone and pos at the end of the text.
func emojiCategoryAt(text string, pos int) (emojiSegmentationCategory, int) {
	ch, width := utf8.DecodeRuneInString(text[pos:])
	return getEmojiSegmentationCategory(ch), pos + width
}

// isAnyEmoji is any_emoji of the grammar.
func (c emojiSegmentationCategory) isAnyEmoji() bool {
	switch c {
	case emojiCategoryEmoji, emojiCategoryEmojiTextPresentation, emojiCategoryEmojiEmojiPresentation,
		emojiCategoryEmojiModifierBase, emojiCategoryKeycapBase, emojiCategoryTagBase:
		return true
	}
	return false
}
