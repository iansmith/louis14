package html

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// unicode_utilities.go ports the helpers of Blink's
// platform/text/unicode_utilities.cc that text search needs (LOU-1090).
// All citations are Chromium a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// foldQuoteMarkOrSoftHyphen mirrors Blink's FoldQuoteMarkOrSoftHyphen
// (unicode_utilities.cc:44-63): quote marks become their ASCII forms and a
// soft hyphen becomes U+0000, which collation ignores, so its presence or
// absence does not affect a comparison.
func foldQuoteMarkOrSoftHyphen(r rune) rune {
	switch r {
	case 0x05F4, 0x201C, 0x201D: // Hebrew gershayim, left and right double quotation marks
		return '"'
	case 0x05F3, 0x2018, 0x2019: // Hebrew geresh, left and right single quotation marks
		return 0x27
	case 0x00AD: // soft hyphen
		return 0
	}
	return r
}

// mappedText is a string after a mapping of its runes (the quote fold
// below, or the searcher's prepareForCollation), with the way back to the
// original. Blink maps UTF-16 in place, one code unit for one; here a
// mapping can change the byte length or turn one rune into several, so
// origin maps each byte offset of text to the byte offset of the rune it
// came from. A nil origin means every offset is its own.
type mappedText struct {
	text   string
	origin []int
}

// originOffset converts a byte offset in the mapped text, on a rune
// boundary, to the byte offset in the original string. An offset inside
// what one original rune mapped to gives that rune's start.
func (f mappedText) originOffset(offset int) int {
	if f.origin == nil {
		return offset
	}
	return f.origin[offset]
}

// atOriginBoundary reports whether a byte offset in the mapped text, on a
// rune boundary, is where a rune of the original starts or ends, rather
// than inside what one rune became.
func (f mappedText) atOriginBoundary(offset int) bool {
	return f.origin == nil || offset == 0 || f.origin[offset-1] != f.origin[offset]
}

// mappedOffset is the inverse of originOffset: a byte offset in the original
// string, on a rune boundary, to the byte offset in the mapped text.
func (f mappedText) mappedOffset(offset int) int {
	if f.origin == nil {
		return offset
	}
	return sort.SearchInts(f.origin, offset)
}

// runeMapping appends what r maps to (one rune or several) to dst.
type runeMapping func(dst []rune, r rune) []rune

// mapRunes applies mapping to every rune of s. The offset map is built only
// from the first rune that changes its byte length or becomes several.
func mapRunes(s string, mapping runeMapping) mappedText {
	var scratch [4]rune
	first := strings.IndexFunc(s, func(r rune) bool {
		mapped := mapping(scratch[:0], r)
		return len(mapped) != 1 || mapped[0] != r
	})
	if first < 0 {
		return mappedText{text: s}
	}
	var b strings.Builder
	b.Grow(len(s))
	b.WriteString(s[:first])
	var origin []int
	for i := first; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		before := b.Len()
		mapped := mapping(scratch[:0], r)
		if len(mapped) == 1 && mapped[0] == r {
			// Copied as bytes, so invalid UTF-8 stays what it was.
			b.WriteString(s[i : i+size])
		} else {
			for _, m := range mapped {
				b.WriteRune(m)
			}
		}
		written := b.Len() - before
		if origin == nil && (written != size || len(mapped) > 1) {
			// Nothing moved before this rune: offsets so far are their own.
			origin = make([]int, before, len(s)+1)
			for j := range origin {
				origin[j] = j
			}
		}
		if origin != nil {
			for range written {
				origin = append(origin, i)
			}
		}
		i += size
	}
	if origin != nil {
		origin = append(origin, len(s))
	}
	return mappedText{text: b.String(), origin: origin}
}

// foldQuoteMarksAndSoftHyphens mirrors Blink's FoldQuoteMarksAndSoftHyphens
// (unicode_utilities.cc:65-69).
func foldQuoteMarksAndSoftHyphens(s string) mappedText {
	return mapRunes(s, func(dst []rune, r rune) []rune {
		return append(dst, foldQuoteMarkOrSoftHyphen(r))
	})
}

// isKanaLetter mirrors Blink's IsKanaLetter (unicode_utilities.cc:147-163).
func isKanaLetter(r rune) bool {
	switch {
	case r >= 0x3041 && r <= 0x3096, // hiragana
		r >= 0x30A1 && r <= 0x30FA,                // katakana
		r >= 0x31F0 && r <= 0x31FF,                // katakana phonetic extensions
		r >= 0xFF66 && r <= 0xFF9D && r != 0xFF70: // halfwidth katakana
		return true
	}
	return false
}

// isSmallKanaLetter mirrors Blink's IsSmallKanaLetter
// (unicode_utilities.cc:165-221).
func isSmallKanaLetter(r rune) bool {
	switch r {
	case 0x3041, 0x3043, 0x3045, 0x3047, 0x3049, 0x3063, 0x3083, 0x3085, 0x3087, 0x308E, 0x3095, 0x3096, // hiragana
		0x30A1, 0x30A3, 0x30A5, 0x30A7, 0x30A9, 0x30C3, 0x30E3, 0x30E5, 0x30E7, 0x30EE, 0x30F5, 0x30F6: // katakana
		return true
	}
	return (r >= 0x31F0 && r <= 0x31FF) || // katakana phonetic extensions, all small
		(r >= 0xFF67 && r <= 0xFF6F) // halfwidth katakana small letters
}

// voicedSoundMarkType mirrors Blink's VoicedSoundMarkType.
type voicedSoundMarkType int

const (
	noVoicedSoundMark voicedSoundMarkType = iota
	voicedSoundMark
	semiVoicedSoundMark
)

// composedVoicedSoundMark mirrors Blink's ComposedVoicedSoundMark
// (unicode_utilities.cc:223-287): the sound mark a precomposed kana letter
// carries.
func composedVoicedSoundMark(r rune) voicedSoundMarkType {
	switch r {
	case 0x304C, 0x304E, 0x3050, 0x3052, 0x3054, // hiragana GA GI GU GE GO
		0x3056, 0x3058, 0x305A, 0x305C, 0x305E, // ZA ZI ZU ZE ZO
		0x3060, 0x3062, 0x3065, 0x3067, 0x3069, // DA DI DU DE DO
		0x3070, 0x3073, 0x3076, 0x3079, 0x307C, // BA BI BU BE BO
		0x3094,                                 // VU
		0x30AC, 0x30AE, 0x30B0, 0x30B2, 0x30B4, // katakana GA GI GU GE GO
		0x30B6, 0x30B8, 0x30BA, 0x30BC, 0x30BE, // ZA ZI ZU ZE ZO
		0x30C0, 0x30C2, 0x30C5, 0x30C7, 0x30C9, // DA DI DU DE DO
		0x30D0, 0x30D3, 0x30D6, 0x30D9, 0x30DC, // BA BI BU BE BO
		0x30F4, 0x30F7, 0x30F8, 0x30F9, 0x30FA: // VU VA VI VE VO
		return voicedSoundMark
	case 0x3071, 0x3074, 0x3077, 0x307A, 0x307D, // hiragana PA PI PU PE PO
		0x30D1, 0x30D4, 0x30D7, 0x30DA, 0x30DD: // katakana PA PI PU PE PO
		return semiVoicedSoundMark
	}
	return noVoicedSoundMark
}

// isCombiningVoicedSoundMark mirrors Blink's IsCombiningVoicedSoundMark
// (unicode_utilities.cc:289-296).
func isCombiningVoicedSoundMark(r rune) bool {
	return r == 0x3099 || r == 0x309A
}

// containsKanaLetters mirrors Blink's ContainsKanaLetters
// (unicode_utilities.cc:298-305).
func containsKanaLetters(s string) bool {
	return strings.ContainsFunc(s, isKanaLetter)
}

// compareKanaLetterAndComposedVoicedSoundMarks mirrors Blink's function of
// that name (unicode_utilities.cc:340-369). first and second each start at a
// kana letter. It returns how many runes the letter and its combining sound
// marks take, or -1 when the two differ in size or in sound marks.
func compareKanaLetterAndComposedVoicedSoundMarks(first, second []rune) int {
	if isSmallKanaLetter(first[0]) != isSmallKanaLetter(second[0]) {
		return -1
	}
	if composedVoicedSoundMark(first[0]) != composedVoicedSoundMark(second[0]) {
		return -1
	}
	for i := 1; ; i++ {
		secondIsNotSoundMark := i == len(second) || !isCombiningVoicedSoundMark(second[i])
		if i == len(first) || !isCombiningVoicedSoundMark(first[i]) {
			if secondIsNotSoundMark {
				return i
			}
			return -1
		}
		if secondIsNotSoundMark || first[i] != second[i] {
			return -1
		}
	}
}

// checkOnlyKanaLettersInStrings mirrors Blink's
// CheckOnlyKanaLettersInStrings (unicode_utilities.cc:371-404): the kana
// letters of the two strings, taken in order, agree in size (small or not)
// and in sound marks. Hiragana against katakana is not a difference here.
func checkOnlyKanaLettersInStrings(first, second []rune) bool {
	for {
		a := slices.IndexFunc(first, isKanaLetter)
		b := slices.IndexFunc(second, isKanaLetter)
		if a < 0 || b < 0 {
			return a < 0 && b < 0
		}
		length := compareKanaLetterAndComposedVoicedSoundMarks(first[a:], second[b:])
		if length < 0 {
			return false
		}
		first, second = first[a+length:], second[b+length:]
	}
}
