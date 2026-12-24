package text

import (
	"strings"
	"testing"
	"unicode"
)

// Only space, LF, tab and CR collapse (Character::IsCollapsibleSpace,
// platform/text/character.h:150-153 @ a9f50e52): no other Unicode space
// does, the ideographic space, the em space and the no-break space included.
func TestIsCollapsibleSpace(t *testing.T) {
	for _, r := range " \n\t\r" {
		if !IsCollapsibleSpace(r) {
			t.Errorf("IsCollapsibleSpace(%U) = false, want true", r)
		}
	}
	for _, r := range "\f\v\u0085\u00A0\u1680\u2003\u2028\u2029\u202F\u3000X" {
		if IsCollapsibleSpace(r) {
			t.Errorf("IsCollapsibleSpace(%U) = true, want false", r)
		}
	}
}

// The ideographic space is the one other space separator
// (Character::IsOtherSpaceSeparator, platform/text/character.h:155-158 @
// a9f50e52).
func TestIsOtherSpaceSeparator(t *testing.T) {
	if !IsOtherSpaceSeparator('\u3000') {
		t.Error("IsOtherSpaceSeparator(U+3000) = false, want true")
	}
	for _, r := range " \t\u00A0\u2003\u1680" {
		if IsOtherSpaceSeparator(r) {
			t.Errorf("IsOtherSpaceSeparator(%U) = true, want false", r)
		}
	}
}

// TestIsDefaultIgnorable checks characters on both sides of the property's
// boundaries (Default_Ignorable_Code_Point in DerivedCoreProperties.txt).
func TestIsDefaultIgnorable(t *testing.T) {
	for _, c := range []rune{0x00AD, 0x034F, 0x061C, 0x200B, 0x200F, 0x202E, 0x2060, 0x2065, 0x3164, 0xFE0F, 0xFEFF, 0xE0001, 0xE0FFF} {
		if !IsDefaultIgnorable(c) {
			t.Errorf("IsDefaultIgnorable(%U) = false, want true", c)
		}
	}
	for _, c := range []rune{'a', ' ', 0x00A0, 0x0600, 0x06DD, 0x2028, 0x3000, 0xFFF9, 0xFFFC, 0x110BD, 0x13430} {
		if IsDefaultIgnorable(c) {
			t.Errorf("IsDefaultIgnorable(%U) = true, want false", c)
		}
	}
}

// Character::IsUnicodeVariationSelector (platform/text/character.h:81 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestIsUnicodeVariationSelector(t *testing.T) {
	for _, c := range []rune{0x180B, 0x180D, 0xFE00, 0xFE0F, 0xE0100, 0xE01EF} {
		if !isUnicodeVariationSelector(c) {
			t.Errorf("isUnicodeVariationSelector(%U) = false, want true", c)
		}
	}
	for _, c := range []rune{0, 'a', 0x180A, 0x180E, 0xFDFF, 0xFE10, 0xE00FF, 0xE01F0} {
		if isUnicodeVariationSelector(c) {
			t.Errorf("isUnicodeVariationSelector(%U) = true, want false", c)
		}
	}
}

// containsVariationSelector agrees with isUnicodeVariationSelector over the
// characters of a text, whatever bytes it skips.
func TestContainsVariationSelector(t *testing.T) {
	for _, text := range []string{
		"", "plain", "caf\u00e9", "\u2603", "\u0fff\u1000\u180a\u180e", "\u6f22\u5b57", "\ufdff\ufe10", "\U0001f600", "\U000e00ff\U000e01f0",
		// Not UTF-8: a first byte without the bytes after it.
		"\xe1", "\xef\xb8", "\xf3\xa0\x84", "\xe1\ufe0f", "\xef\u00e9",
		"\u180b", "a\u180d", "\u2603\ufe0f", "\ufe00z", "\u845b\U000e0100", "x\U000e01efy",
	} {
		if got, want := containsVariationSelector(text), strings.ContainsFunc(text, isUnicodeVariationSelector); got != want {
			t.Errorf("containsVariationSelector(%+q) = %t, want %t", text, got, want)
		}
	}
	// The first bytes it looks for are those of every selector.
	for c := rune(0); c <= unicode.MaxRune; c++ {
		if got, want := containsVariationSelector(string(c)), isUnicodeVariationSelector(c); got != want {
			t.Fatalf("containsVariationSelector(%+q) = %t, want %t", c, got, want)
		}
	}
}

// The three kinds of variation sequence (platform/text/
// character_variation_sequences.cc:447-487 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestIsVariationSequence(t *testing.T) {
	const (
		emojiSequence = 1 << iota
		standardized
		ideographic
	)
	for _, tc := range []struct {
		c, vs rune
		want  int
	}{
		{'1', 0xFE0F, emojiSequence},
		{'1', 0xFE0E, emojiSequence},
		{0x1FAE8, 0xFE0E, emojiSequence}, // any emoji, listed in emoji-variation-sequences.txt or not
		{'a', 0xFE0F, 0},
		{0x4E00, 0xFE0F, 0},
		{0x2205, 0xFE00, standardized},
		{0x2205, 0xFE01, 0},
		{0xFF01, 0xFE01, standardized},
		{0x1820, 0x180B, standardized},
		{0x4FAE, 0xFE00, standardized},
		{0x8279, 0xFE01, standardized},
		// In StandardizedVariants.txt, but not as Blink reads its list.
		{0x1D49C, 0xFE00, 0},
		{0x8279, 0xE0100, ideographic},
		{0x3402, 0xE01EF, ideographic},
		{0x2EBF0, 0xE0100, ideographic}, // Unicode 15.1
		{0x323B0, 0xE0100, ideographic}, // Unicode 17.0
		{0x4E00, 0xE01F0, 0},
		{'A', 0xE0100, 0},
		{0xF900, 0xE0100, 0}, // canonically decomposable
		{0x3038, 0xE0100, 0}, // compatibly decomposable
		{0x2205, 0, 0},
		{'1', 0, 0},
	} {
		got := 0
		if isEmojiVariationSequence(tc.c, tc.vs) {
			got |= emojiSequence
		}
		if isStandardizedVariationSequence(tc.c, tc.vs) {
			got |= standardized
		}
		if isIdeographicVariationSequence(tc.c, tc.vs) {
			got |= ideographic
		}
		if got != tc.want {
			t.Errorf("%U %U: kinds %03b, want %03b", tc.c, tc.vs, got, tc.want)
		}
		if isVariationSequence(tc.c, tc.vs) != (tc.want != 0) {
			t.Errorf("isVariationSequence(%U, %U) = %v", tc.c, tc.vs, tc.want == 0)
		}
	}
}

// Character::IsEmojiTextDefault and IsEmojiEmojiDefault (platform/text/
// character_emoji.cc:320-330 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestEmojiDefaultPresentation(t *testing.T) {
	for _, tc := range []struct {
		c           rune
		text, emoji bool
	}{
		{'1', true, false}, {'#', true, false}, {0xA9, true, false}, {0x2139, true, false},
		{0x1FAE8, false, true}, {0x2614, false, true},
		{'a', false, false}, {0x20E3, false, false}, {0xFE0F, false, false},
	} {
		if got := isEmojiTextDefault(tc.c); got != tc.text {
			t.Errorf("isEmojiTextDefault(%U) = %v", tc.c, got)
		}
		if got := isEmojiEmojiDefault(tc.c); got != tc.emoji {
			t.Errorf("isEmojiEmojiDefault(%U) = %v", tc.c, got)
		}
	}
}

// unicode::TreatAsZeroWidthSpace (platform/text/character.h:194-197 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTreatAsZeroWidthSpace(t *testing.T) {
	for _, c := range []rune{'\f', '\r', 0x00AD, 0x200B, 0x200C, 0x200D, 0x2060, 0xFEFF, 0xFFFC, 0xE0001} {
		if !TreatAsZeroWidthSpace(c) {
			t.Errorf("TreatAsZeroWidthSpace(%U) = false, want true", c)
		}
	}
	for _, c := range []rune{'a', ' ', '\t', '\n', 0x00A0, 0x0301, 0x3000, 0xD834} {
		if TreatAsZeroWidthSpace(c) {
			t.Errorf("TreatAsZeroWidthSpace(%U) = true, want false", c)
		}
	}
}
