package html

import (
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/language"
	"golang.org/x/text/search"
	"golang.org/x/text/unicode/norm"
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
//   - The kana check (IsCorrectKanaMatch, :237), which keeps apart kana
//     letters that primary strength equates.
//
// The collation search is golang.org/x/text/search, the Go counterpart of
// ICU's usearch. Blink keeps this in core/editing/iterators and its helpers
// in platform/text (see unicode_utilities.go); louis14 has no package for
// either, so they sit beside their one caller, the text-fragment finder in
// text_fragment.go.
//
// Not ported: case-sensitive search and the whole-word option (no caller;
// text_fragment.go does its own word-boundary check, as Blink's
// TextFragmentFinder does).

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

// lowerCase lower-cases the non-ASCII runes of s. x/text's collation tables
// are Unicode 6.2 (CLDR 23): letters added since then get a weight of their
// own per code point, so their upper and lower case would not match as they
// do in ICU. Lower-casing both the text and the pattern with the standard
// library's current tables first makes such pairs the same code point.
// ASCII is left alone: the tables already equate its case.
func lowerCase(s string) mappedText {
	return mapRunes(s, func(r rune) rune {
		if r < utf8.RuneSelf {
			return r
		}
		return unicode.ToLower(r)
	})
}

// TextSearcherICU mirrors Blink's TextSearcherIcu for the case-insensitive
// search: set a pattern and a text, then take matches in order.
type TextSearcherICU struct {
	pattern *search.Pattern
	// normalizedSearchText mirrors Blink's normalized_search_text_: the
	// pattern in NFC, kept only when it has kana letters.
	normalizedSearchText []rune
	// source is the text as SetText received it; every offset this type
	// takes or returns is a byte offset in it.
	source string
	text   mappedText // source lower-cased, see lowerCase
	offset int        // next search position, in text.text
}

// SetPattern mirrors TextSearcherIcu::SetPattern(const StringView&,
// FindOptions) (text_searcher_icu.cc:160-169). A pattern with nothing to
// compare (empty, or made only of characters collation ignores) matches
// nothing: Blink DCHECKs against the first and discards the zero-length
// matches ICU returns for the second (:212). x/text instead matches such a
// pattern against any ignorable character, which is how it is recognised
// here.
func (s *TextSearcherICU) SetPattern(pattern string) {
	s.pattern = nil
	s.normalizedSearchText = nil
	compiled := primaryStrengthMatcher().CompileString(lowerCase(pattern).text)
	if start, _ := compiled.IndexString("\x00"); start >= 0 {
		return
	}
	s.pattern = compiled
	if containsKanaLetters(pattern) {
		s.normalizedSearchText = []rune(norm.NFC.String(pattern))
	}
}

// SetText mirrors TextSearcherIcu::SetText; like usearch_setText it moves
// the search back to the start of the text.
func (s *TextSearcherICU) SetText(text string) {
	s.source = text
	s.text = lowerCase(text)
	s.offset = 0
}

// SetOffset mirrors TextSearcherIcu::SetOffset: the next match starts at or
// after this byte offset, which must be on a rune boundary.
func (s *TextSearcherICU) SetOffset(offset int) {
	s.offset = s.text.mappedOffset(offset)
}

// NextMatchResult mirrors TextSearcherIcu::NextMatchResult
// (text_searcher_icu.cc:185-192): the next match that should not be skipped.
func (s *TextSearcherICU) NextMatchResult() (MatchResultICU, bool) {
	for {
		result, ok := s.nextMatchResultInternal()
		if !ok || !s.shouldSkipCurrentMatch(result) {
			return result, ok
		}
	}
}

// nextMatchResultInternal mirrors TextSearcherIcu::NextMatchResultInternal
// (text_searcher_icu.cc:194-216): the next match at or after the current
// offset, after which the search continues from the end of that match. A
// zero-length match counts as no match, as in Blink.
func (s *TextSearcherICU) nextMatchResultInternal() (MatchResultICU, bool) {
	if s.pattern == nil || s.offset >= len(s.text.text) {
		return MatchResultICU{}, false
	}
	start, end := s.pattern.IndexString(s.text.text[s.offset:])
	if start < 0 || end == start {
		return MatchResultICU{}, false
	}
	sourceStart := s.text.originOffset(s.offset + start)
	result := MatchResultICU{Start: sourceStart, Length: s.text.originOffset(s.offset+end) - sourceStart}
	s.offset += end
	return result, true
}

// shouldSkipCurrentMatch mirrors TextSearcherIcu::ShouldSkipCurrentMatch
// (text_searcher_icu.cc:218-235) without its whole-word option, which has no
// caller here.
func (s *TextSearcherICU) shouldSkipCurrentMatch(result MatchResultICU) bool {
	return s.normalizedSearchText != nil && !s.isCorrectKanaMatch(result)
}

// isCorrectKanaMatch mirrors TextSearcherIcu::IsCorrectKanaMatch
// (text_searcher_icu.cc:237-243). Primary strength equates kana letters
// that differ in size or in voiced sound marks; this keeps them apart.
func (s *TextSearcherICU) isCorrectKanaMatch(result MatchResultICU) bool {
	normalizedMatch := []rune(norm.NFC.String(s.source[result.Start : result.Start+result.Length]))
	return checkOnlyKanaLettersInStrings(s.normalizedSearchText, normalizedMatch)
}
