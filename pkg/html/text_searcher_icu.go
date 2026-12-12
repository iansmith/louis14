package html

import (
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/text/language"
	"golang.org/x/text/search"
)

// text_searcher_icu.go ports the text search Blink runs under find-in-page
// and text fragments (LOU-1090). All citations are Chromium
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
//
//   - TextSearcherIcu, core/editing/iterators/text_searcher_icu.cc: an ICU
//     string search (usearch) whose collator runs at UCOL_PRIMARY strength
//     for a case-insensitive search (SetCaseSensitivity, :253). At primary
//     strength characters that differ only by case, accent or width are
//     equal, and so are U+0020 and U+00A0.
//   - FoldQuoteMarksAndSoftHyphens, platform/text/unicode_utilities.cc:44-69,
//     which FindBuffer applies to the pattern (find_buffer.cc:416) and to
//     the text it searches (find_buffer.cc:468).
//
// The collation search is golang.org/x/text/search, the Go counterpart of
// ICU's usearch. Blink keeps these in core/editing and platform/text;
// louis14 has no package for either, so they sit beside their one caller,
// the text-fragment finder in text_fragment.go.
//
// Not ported: case-sensitive search (no caller), the kana-variant check
// (IsCorrectKanaMatch) and ICU's whole-word break iterator (text_fragment.go
// keeps its own word-boundary check, see isWordBoundary).

// MatchResultICU mirrors Blink's MatchResultIcu: where a match starts in the
// searched text and how long it is, in bytes. The length is the matched
// text's, which can differ from the pattern's.
type MatchResultICU struct {
	Start  int
	Length int
}

// primaryStrengthMatcher is the shared matcher, built on first use.
// search.Loose ignores case, diacritics and width, which is what
// UCOL_PRIMARY leaves out.
var primaryStrengthMatcher = sync.OnceValue(func() *search.Matcher {
	return search.New(language.Und, search.Loose)
})

// TextSearcherICU mirrors Blink's TextSearcherIcu for the case-insensitive
// search: set a pattern and a text, then take matches in order.
type TextSearcherICU struct {
	pattern *search.Pattern
	text    string
	offset  int
}

// SetPattern mirrors TextSearcherIcu::SetPattern. An empty pattern matches
// nothing (Blink DCHECKs that the pattern is not empty).
func (s *TextSearcherICU) SetPattern(pattern string) {
	s.pattern = nil
	if pattern != "" {
		s.pattern = primaryStrengthMatcher().CompileString(pattern)
	}
}

// SetText mirrors TextSearcherIcu::SetText; like usearch_setText it moves
// the search back to the start of the text.
func (s *TextSearcherICU) SetText(text string) {
	s.text = text
	s.offset = 0
}

// SetOffset mirrors TextSearcherIcu::SetOffset: the next match starts at or
// after this byte offset, which must be on a rune boundary.
func (s *TextSearcherICU) SetOffset(offset int) {
	s.offset = offset
}

// NextMatchResult mirrors TextSearcherIcu::NextMatchResultInternal: the next
// match at or after the current offset, after which the search continues
// from the end of that match. A zero-length match counts as no match, as in
// Blink.
func (s *TextSearcherICU) NextMatchResult() (MatchResultICU, bool) {
	if s.pattern == nil || s.offset >= len(s.text) {
		return MatchResultICU{}, false
	}
	start, end := s.pattern.IndexString(s.text[s.offset:])
	if start < 0 || end == start {
		return MatchResultICU{}, false
	}
	result := MatchResultICU{Start: s.offset + start, Length: end - start}
	s.offset += end
	return result, true
}

// foldQuoteMarkOrSoftHyphen mirrors Blink's FoldQuoteMarkOrSoftHyphen
// (platform/text/unicode_utilities.cc:44-63): quote marks become their ASCII
// forms and a soft hyphen becomes U+0000, which collation ignores, so its
// presence or absence does not affect a comparison.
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

// foldedText is a string after FoldQuoteMarksAndSoftHyphens, with the way
// back to the original. Blink folds UTF-16 in place, one code unit for one;
// in UTF-8 a fold changes the byte length, so origin maps each byte offset
// of text to the byte offset it came from. A nil origin means the fold
// changed nothing.
type foldedText struct {
	text   string
	origin []int
}

// originOffset converts a byte offset in the folded text, on a rune
// boundary, to the byte offset in the original string.
func (f foldedText) originOffset(offset int) int {
	if f.origin == nil {
		return offset
	}
	return f.origin[offset]
}

// foldQuoteMarksAndSoftHyphens mirrors Blink's FoldQuoteMarksAndSoftHyphens
// (platform/text/unicode_utilities.cc:65-69).
func foldQuoteMarksAndSoftHyphens(s string) foldedText {
	first := strings.IndexFunc(s, func(r rune) bool { return foldQuoteMarkOrSoftHyphen(r) != r })
	if first < 0 {
		return foldedText{text: s}
	}
	var b strings.Builder
	b.Grow(len(s))
	origin := make([]int, 0, len(s)+1)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		before := b.Len()
		if folded := foldQuoteMarkOrSoftHyphen(r); folded != r {
			b.WriteRune(folded)
		} else {
			b.WriteString(s[i : i+size])
		}
		for range b.Len() - before {
			origin = append(origin, i)
		}
		i += size
	}
	return foldedText{text: b.String(), origin: append(origin, len(s))}
}
