package text

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
)

// emojiCategoryLetters names each category by a letter, and the character of
// that category that stands for it.
var emojiCategoryLetters = []struct {
	letter   byte
	category emojiSegmentationCategory
	ch       rune
}{
	{'e', emojiCategoryEmoji, 0x1FC00},
	{'t', emojiCategoryEmojiTextPresentation, '☎'},
	{'p', emojiCategoryEmojiEmojiPresentation, '😀'},
	{'b', emojiCategoryEmojiModifierBase, '👩'},
	{'m', emojiCategoryEmojiModifier, 0x1F3FD},
	{'r', emojiCategoryRegionalIndicator, 0x1F1E9},
	{'k', emojiCategoryKeycapBase, '1'},
	{'c', emojiCategoryCombiningEnclosingKeycap, 0x20E3},
	{'n', emojiCategoryCombiningEnclosingCircleBackslash, 0x20E0},
	{'z', emojiCategoryZWJ, 0x200D},
	{'x', emojiCategoryVS15, 0xFE0E},
	{'y', emojiCategoryVS16, 0xFE0F},
	{'g', emojiCategoryTagBase, 0x1F3F4},
	{'s', emojiCategoryTagSequence, 0xE0067},
	{'q', emojiCategoryTagTerm, 0xE007F},
	{'o', emojiCategoryNone, 'é'},
}

// Each character has the category of its letter, and the boundaries of the
// classes that are ranges are right.
func TestGetEmojiSegmentationCategory(t *testing.T) {
	for _, c := range emojiCategoryLetters {
		if got := getEmojiSegmentationCategory(c.ch); got != c.category {
			t.Errorf("U+%04X: got the category %d, want %d", c.ch, got, c.category)
		}
	}
	for _, tc := range []struct {
		first, last rune
		category    emojiSegmentationCategory
	}{
		{'0', '9', emojiCategoryKeycapBase},
		{'#', '#', emojiCategoryKeycapBase},
		{'*', '*', emojiCategoryKeycapBase},
		{0x1F1E6, 0x1F1FF, emojiCategoryRegionalIndicator},
		{0x1F3FB, 0x1F3FF, emojiCategoryEmojiModifier},
		{0xE0030, 0xE0039, emojiCategoryTagSequence},
		{0xE0061, 0xE007A, emojiCategoryTagSequence},
	} {
		for ch := tc.first - 1; ch <= tc.last+1; ch++ {
			got := getEmojiSegmentationCategory(ch)
			if in := ch >= tc.first && ch <= tc.last; (got == tc.category) != in {
				t.Errorf("U+%04X has the category %d", ch, got)
			}
		}
	}
}

// SymbolsIterator scans only from characters maybeEmojiPresentation accepts:
// it must accept every one that can be more than one text token.
func TestMaybeEmojiPresentationCoversEmoji(t *testing.T) {
	for ch := rune(0x80); ch <= 0x10FFFF; ch++ {
		switch getEmojiSegmentationCategory(ch) {
		case emojiCategoryEmojiEmojiPresentation, emojiCategoryEmojiModifierBase, emojiCategoryVS15, emojiCategoryVS16:
			if !maybeEmojiPresentation(ch) {
				t.Errorf("U+%04X is skipped", ch)
			}
		}
	}
}

// scanEmojiPresentation finds the longest match of the grammar
// (emoji_presentation_scanner.rl:30-98 of github.com/google/emoji-segmenter @
// 955936be8b391e00835257059607d7c5b72ce744), written here as regular
// expressions over the letters of the categories: in every sequence of up to
// four categories, and in random longer ones.
func TestScanEmojiPresentationMatchesGrammar(t *testing.T) {
	const (
		anyEmoji = `[tpkbge]`
		vs16     = anyEmoji + `y`
		modifier = `bm`
		keycap   = `kyc`
		element  = `(?:` + vs16 + `|` + modifier + `|` + anyEmoji + `)`
		zwj      = element + `(?:z` + element + `)+`
	)
	// In the order of the scanner, which breaks a tie between matches.
	tokens := []struct {
		pattern        *regexp.Regexp
		isEmoji, hasVs bool
	}{
		{regexp.MustCompile(`^(?:` + anyEmoji + `x|kxc)`), false, true},
		{regexp.MustCompile(`^(?:` + vs16 + `|` + keycap + `)`), true, true},
		{regexp.MustCompile(`^(?:[pgb]|` + vs16 + `|` + modifier + `|rr|gs+q|` + keycap + `|` + zwj + `|` + anyEmoji + `n)`), true, false},
		{regexp.MustCompile(`^.`), false, false},
	}
	for _, token := range tokens {
		token.pattern.Longest()
	}

	check := func(sequence []int) {
		var letters, text strings.Builder
		ends := []int{0} // the end in text of each number of letters
		for _, i := range sequence {
			letters.WriteByte(emojiCategoryLetters[i].letter)
			text.WriteRune(emojiCategoryLetters[i].ch)
			ends = append(ends, text.Len())
		}
		length, isEmoji, hasVs := 0, false, false
		for _, token := range tokens {
			if n := len(token.pattern.FindString(letters.String())); n > length {
				length, isEmoji, hasVs = n, token.isEmoji, token.hasVs
			}
		}
		gotWidth, gotEmoji, gotVs := scanEmojiPresentation(text.String())
		if gotWidth != ends[length] || gotEmoji != isEmoji || gotVs != hasVs {
			t.Fatalf("%s %+q: got the end %d, emoji %v, VS %v, want %d, %v, %v",
				letters.String(), text.String(), gotWidth, gotEmoji, gotVs, ends[length], isEmoji, hasVs)
		}
	}

	var extend func(sequence []int, more int)
	extend = func(sequence []int, more int) {
		if len(sequence) > 0 {
			check(sequence)
		}
		if more == 0 {
			return
		}
		for i := range emojiCategoryLetters {
			extend(append(sequence, i), more-1)
		}
	}
	extend(make([]int, 0, 4), 4)

	random := rand.New(rand.NewPCG(1, 2))
	// Mostly categories that make long tokens.
	const likely = "bbmzzzyypktgss"
	for range 20000 {
		sequence := make([]int, 5+random.IntN(12))
		for i := range sequence {
			sequence[i] = random.IntN(len(emojiCategoryLetters))
			if random.IntN(4) > 0 {
				letter := likely[random.IntN(len(likely))]
				for j, c := range emojiCategoryLetters {
					if c.letter == letter {
						sequence[i] = j
					}
				}
			}
		}
		check(sequence)
	}
}
