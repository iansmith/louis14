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

// Hangul syllable decomposition constants (The Unicode Standard, 3.12
// Conjoining Jamo Behavior).
const (
	hangulSyllableBase  = 0xAC00
	hangulSyllableCount = 11172
	hangulLeadBase      = 0x1100
	hangulVowelBase     = 0x1161
	hangulTrailBase     = 0x11A7
	hangulVowelCount    = 21
	hangulTrailCount    = 28
)

// Conjoining jamo classes (UAX #29, Hangul_Syllable_Type L, V and T).
func isHangulLead(r rune) bool {
	return (r >= 0x1100 && r <= 0x115F) || (r >= 0xA960 && r <= 0xA97C)
}

func isHangulVowel(r rune) bool {
	return (r >= 0x1160 && r <= 0x11A7) || (r >= 0xD7B0 && r <= 0xD7C6)
}

func isHangulTrail(r rune) bool {
	return (r >= 0x11A8 && r <= 0x11FF) || (r >= 0xD7CB && r <= 0xD7FB)
}

// splitsHangulSyllable reports whether a byte offset in text, on a rune
// boundary, falls inside a Hangul syllable. text is prepared text, where
// every syllable is conjoining jamo, so the grapheme rules for jamo decide
// (UAX #29 GB6-GB8): no break between a lead and a lead or vowel, between a
// vowel and a vowel or trail, or between two trails.
func splitsHangulSyllable(text string, offset int) bool {
	if offset <= 0 || offset >= len(text) {
		return false
	}
	before, _ := utf8.DecodeLastRuneInString(text[:offset])
	after, _ := utf8.DecodeRuneInString(text[offset:])
	switch {
	case isHangulLead(before):
		return isHangulLead(after) || isHangulVowel(after)
	case isHangulVowel(before):
		return isHangulVowel(after) || isHangulTrail(after)
	case isHangulTrail(before):
		return isHangulTrail(after)
	}
	return false
}

// prepareForCollation rewrites s so that x/text's collation search gives the
// answers ICU's does. It makes up for two defects of x/text, and Blink has
// no counterpart:
//
//   - Its collation tables are Unicode 6.2 (CLDR 23). A letter added since
//     then gets a weight of its own per code point, so it would not match
//     its other case as it does in ICU. Every non-ASCII letter is replaced
//     by the smallest letter of its simple case-fold orbit, from the
//     standard library's current tables, so that fold-equivalent letters
//     become one code point (a pair newer than those tables still does not
//     match). Only letters: the orbit of the Greek iota also
//     holds a combining mark (U+0345), which collation must go on ignoring.
//     ASCII is left alone: the tables already equate its case.
//   - Its search drops the weights of most precomposed Hangul syllables
//     (doubled initials, compound vowels, compound finals), which then match
//     the wrong syllables or nothing. Each syllable is replaced by its
//     conjoining jamo, which the search handles.
//
// Still open: a character added since Unicode 6.2 has a weight of its own,
// so apart from case it equals nothing else. One that collation should
// ignore (the bidi isolates U+2066-U+2069, newer combining marks) blocks a
// match that spans it, and one that should equal an older character (a
// newer script's digit zero against "0") does not.
func prepareForCollation(s string) mappedText {
	return mapRunes(s, func(dst []rune, r rune) []rune {
		if r < utf8.RuneSelf {
			return append(dst, r)
		}
		if index := r - hangulSyllableBase; index >= 0 && index < hangulSyllableCount {
			dst = append(dst,
				hangulLeadBase+index/(hangulVowelCount*hangulTrailCount),
				hangulVowelBase+index%(hangulVowelCount*hangulTrailCount)/hangulTrailCount)
			if trail := index % hangulTrailCount; trail != 0 {
				dst = append(dst, hangulTrailBase+trail)
			}
			return dst
		}
		folded := r
		if unicode.IsLetter(r) {
			for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
				if unicode.IsLetter(next) {
					folded = min(folded, next)
				}
			}
		}
		return append(dst, folded)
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
	text   mappedText // source after prepareForCollation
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
	compiled := primaryStrengthMatcher().CompileString(prepareForCollation(pattern).text)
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
	s.text = prepareForCollation(text)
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
//
// A match that starts or ends inside a Hangul syllable is not a match
// (ICU's search likewise keeps matches on character boundaries); the search
// goes on one rune after its start. Since a syllable of the source is jamo in
// the prepared text, this also keeps every match between runes of the
// source.
func (s *TextSearcherICU) nextMatchResultInternal() (MatchResultICU, bool) {
	text := s.text.text
	for s.pattern != nil && s.offset < len(text) {
		start, end := s.pattern.IndexString(text[s.offset:])
		if start < 0 || end == start {
			break
		}
		start, end = s.offset+start, s.offset+end
		if !splitsHangulSyllable(text, start) && !splitsHangulSyllable(text, end) {
			sourceStart := s.text.originOffset(start)
			s.offset = end
			return MatchResultICU{Start: sourceStart, Length: s.text.originOffset(end) - sourceStart}, true
		}
		_, size := utf8.DecodeRuneInString(text[start:])
		s.offset = start + size
	}
	return MatchResultICU{}, false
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
