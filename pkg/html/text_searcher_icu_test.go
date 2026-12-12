package html

import (
	"reflect"
	"testing"
	"unicode"
)

// Runes written by code point so the source stays ASCII and the page text
// cannot be confused with the pattern.
const (
	noBreakSpace = string(rune(0x00A0))
	softHyphen   = string(rune(0x00AD))
	eAcute       = string(rune(0x00E9))
	fullwidthA   = string(rune(0xFF21))
	leftDouble   = string(rune(0x201C))
	rightDouble  = string(rune(0x201D))
	rightSingle  = string(rune(0x2019))
	gershayim    = string(rune(0x05F4))
	combAcute    = string(rune(0x0301))

	cherokeeUpper = string(rune(0x13A3)) // CHEROKEE LETTER TSA
	cherokeeLower = string(rune(0xAB73)) // CHEROKEE SMALL LETTER TSA, added in Unicode 8
	mtavruliAn    = string(rune(0x1C90)) // GEORGIAN MTAVRULI CAPITAL LETTER AN, added in Unicode 11
	georgianAn    = string(rune(0x10D0)) // GEORGIAN LETTER AN

	hiraganaKa      = string(rune(0x304B))
	hiraganaGa      = string(rune(0x304C))
	katakanaKa      = string(rune(0x30AB))
	hiraganaTu      = string(rune(0x3064))
	hiraganaSmallTu = string(rune(0x3063))
	combVoiced      = string(rune(0x3099))

	kelvinSign = string(rune(0x212A))
	hangulTtae = string(rune(0xB54C)) // doubled initial, compound vowel
	hangulGae  = string(rune(0xAC1C))
	hangulGe   = string(rune(0xAC8C))
	hangulGeu  = string(rune(0xADF8))
	hangulGan  = string(rune(0xAC04))
	hangulIss  = string(rune(0xC788)) // compound final
	hangulI    = string(rune(0xC774))
	hangulDa   = string(rune(0xB2E4))
)

func allMatches(text, pattern string) []MatchResultICU {
	var s TextSearcherICU
	s.SetPattern(pattern)
	s.SetText(text)
	var out []MatchResultICU
	for {
		m, ok := s.NextMatchResult()
		if !ok {
			return out
		}
		out = append(out, m)
	}
}

// TestTextSearcherICU_PrimaryStrength pins what UCOL_PRIMARY treats as
// equal (text_searcher_icu.cc:253 @ Chromium a9f50e52): case, accents,
// width, and a space against a no-break space. The match length is the
// text's, in bytes.
func TestTextSearcherICU_PrimaryStrength(t *testing.T) {
	cases := []struct {
		name, text, pattern string
		want                []MatchResultICU
	}{
		{"case", "say PASS now", "pass", []MatchResultICU{{4, 4}}},
		{"no-break space in text", "PASS" + noBreakSpace + "x", "pass ", []MatchResultICU{{0, 6}}},
		{"no-break space in pattern", "pass x", "PASS" + noBreakSpace, []MatchResultICU{{0, 5}}},
		{"accent in text", "r" + eAcute + "sum" + eAcute, "resume", []MatchResultICU{{0, 8}}},
		{"accent in pattern", "resume", "r" + eAcute + "sum" + eAcute, []MatchResultICU{{0, 6}}},
		{"width", fullwidthA + "bc", "abc", []MatchResultICU{{0, 5}}},
		{"different letters", "abc", "abd", nil},
		{"successive matches do not overlap", "aaaa", "aa", []MatchResultICU{{0, 2}, {2, 2}}},
		{"empty pattern", "abc", "", nil},
		// A pattern collation sees nothing in matches nothing (ICU gives
		// zero-length matches, which Blink discards, :212).
		{"empty pattern, text with an ignorable", "ab" + softHyphen + "c", "", nil},
		{"pattern of a soft hyphen only", "ab" + softHyphen + "c", softHyphen, nil},
		{"pattern of three soft hyphens", "ab" + softHyphen + "c", softHyphen + softHyphen + softHyphen, nil},
		{"pattern of a combining mark only", "re" + combAcute + "sume", combAcute, nil},
		// Case pairs newer than x/text's Unicode 6.2 collation tables.
		{"Cherokee case", "x " + cherokeeUpper + " y", cherokeeLower, []MatchResultICU{{2, 3}}},
		{"Georgian Mtavruli case", "x " + mtavruliAn + " y", georgianAn, []MatchResultICU{{2, 3}}},
		{"case fold with no upper or lower pair", "x " + string(rune(0x1C80)) + " y", string(rune(0x0432)), []MatchResultICU{{2, 3}}}, // CYRILLIC SMALL LETTER ROUNDED VE (Unicode 9) against VE
		// The Kelvin sign (three bytes) is prepared as "K" (one byte):
		// offsets are still the text's own.
		{"offsets after a length-changing preparation", kelvinSign + " abc", "ABC", []MatchResultICU{{4, 3}}},
		{"empty text", "", "abc", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := allMatches(tc.text, tc.pattern); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("matches of %q in %q = %v, want %v", tc.pattern, tc.text, got, tc.want)
			}
		})
	}
}

// TestTextSearcherICU_SetOffset: a search starts at the offset it is given,
// and SetText moves it back to the start.
func TestTextSearcherICU_SetOffset(t *testing.T) {
	var s TextSearcherICU
	s.SetPattern("me")
	s.SetText("me and me")
	s.SetOffset(1)
	if m, ok := s.NextMatchResult(); !ok || m != (MatchResultICU{7, 2}) {
		t.Errorf("after SetOffset(1): got %v, %v; want {7 2}, true", m, ok)
	}
	if m, ok := s.NextMatchResult(); ok {
		t.Errorf("past the last match: got %v, want none", m)
	}
	s.SetText("me and me")
	if m, ok := s.NextMatchResult(); !ok || m != (MatchResultICU{0, 2}) {
		t.Errorf("after SetText: got %v, %v; want {0 2}, true", m, ok)
	}
}

// TestTextSearcherICU_KanaMatch pins IsCorrectKanaMatch
// (text_searcher_icu.cc:237-243, CheckOnlyKanaLettersInStrings,
// unicode_utilities.cc:371-404 @ Chromium a9f50e52): primary strength
// equates kana letters that differ in voiced sound marks or in size, and
// Blink rejects those matches. Hiragana against katakana still matches.
func TestTextSearcherICU_KanaMatch(t *testing.T) {
	cases := []struct {
		name, text, pattern string
		want                []MatchResultICU
	}{
		{"same letter", "x " + hiraganaKa + " y", hiraganaKa, []MatchResultICU{{2, 3}}},
		{"hiragana against katakana", "x " + katakanaKa + " y", hiraganaKa, []MatchResultICU{{2, 3}}},
		{"voiced against unvoiced", "x " + hiraganaGa + " y", hiraganaKa, nil},
		{"unvoiced against voiced", "x " + hiraganaKa + " y", hiraganaGa, nil},
		{"small against full size", "x " + hiraganaSmallTu + " y", hiraganaTu, nil},
		{"combining voiced mark against precomposed", "x " + hiraganaGa + " y", hiraganaKa + combVoiced, []MatchResultICU{{2, 3}}},
		{"skips a wrong variant and finds the right one", hiraganaGa + " " + hiraganaKa, hiraganaKa, []MatchResultICU{{4, 3}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := allMatches(tc.text, tc.pattern); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("matches of %q in %q = %v, want %v", tc.pattern, tc.text, got, tc.want)
			}
		})
	}
}

// TestTextSearcherICU_SetOffsetAfterLengthChange: SetOffset takes an offset
// in the text as given, also when preparing the text moved the bytes after
// it.
func TestTextSearcherICU_SetOffsetAfterLengthChange(t *testing.T) {
	text := kelvinSign + " " + hangulTtae + " me me"
	var s TextSearcherICU
	s.SetPattern("me")
	s.SetText(text)
	s.SetOffset(len(text) - 2)
	if m, ok := s.NextMatchResult(); !ok || m != (MatchResultICU{len(text) - 2, 2}) {
		t.Errorf("got %v, %v; want {%d 2}, true", m, ok, len(text)-2)
	}
}

// TestTextSearcherICU_Hangul: x/text's search mishandles most precomposed
// Hangul syllables; prepareForCollation hands it conjoining jamo instead.
// Offsets and lengths are those of the text as given.
func TestTextSearcherICU_Hangul(t *testing.T) {
	decomposedIss := string([]rune{0x110B, 0x1175, 0x11BB}) // the jamo of hangulIss
	cases := []struct {
		name, text, pattern string
		want                []MatchResultICU
	}{
		{"doubled initial and compound vowel", hangulGeu + " " + hangulTtae + " " + hangulGan, hangulTtae, []MatchResultICU{{4, 3}}},
		{"different vowels", hangulGe, hangulGae, nil},
		{"compound final against none", hangulIss + hangulDa, hangulI + hangulDa, nil},
		{"a syllable in between is not skipped", hangulGeu + hangulTtae + hangulGan, hangulGeu + hangulGan, nil},
		// Part of a syllable is not a match: U+AC00 is the lead and vowel
		// of U+AC01, and U+1100 is its lead.
		{"a syllable against one with a final added", "x" + string(rune(0xAC01)) + "y", string(rune(0xAC00)), nil},
		{"a lead jamo against a syllable", string(rune(0xAC00)), string(rune(0x1100)), nil},
		{"found after a partial candidate", " " + string(rune(0xAC01)) + " " + string(rune(0xAC00)), string(rune(0xAC00)), []MatchResultICU{{5, 3}}},
		// The same when the text spells the syllable in jamo.
		{"a syllable against jamo with a final added", "x" + string([]rune{0x1100, 0x1161, 0x11A8}) + "y", string(rune(0xAC00)), nil},
		{"a lead jamo against lead and vowel jamo", string([]rune{0x1100, 0x1161}), string(rune(0x1100)), nil},
		{"a syllable against itself with a trailing jamo", string([]rune{0xAC00, 0x11A8}), string(rune(0xAC00)), nil},
		{"a lone lead jamo", "x " + string(rune(0x1100)) + " y", string(rune(0x1100)), []MatchResultICU{{2, 3}}},
		{"a vowel jamo against a syllable", string(rune(0xAC00)), string(rune(0x1161)), nil},
		{"a syllable after another lead", string([]rune{0x1100, 0xAC00}), string(rune(0xAC00)), nil},
		{"a syllable before another vowel", string([]rune{0xAC00, 0x1161}), string(rune(0xAC00)), nil},
		{"a syllable with a final before another trail", string([]rune{0xAC01, 0x11A8}), string(rune(0xAC01)), nil},
		{"extended jamo: lead before a syllable", string([]rune{0xA960, 0xAC00}), string(rune(0xAC00)), nil},
		{"extended jamo: vowel and trail after a syllable", string([]rune{0xAC00, 0xD7B0, 0xD7CB}), string(rune(0xAC00)), nil},
		// A candidate rejected at its end; the match after it is found.
		{"found after a candidate that starts at a two-byte rune", eAcute + string(rune(0xAC01)) + " " + eAcute + string(rune(0xAC00)), eAcute + string(rune(0xAC00)), []MatchResultICU{{6, 5}}},
		{"jamo pattern against a precomposed syllable", hangulIss + hangulDa, decomposedIss + hangulDa, []MatchResultICU{{0, 6}}},
		{"precomposed pattern against jamo", decomposedIss + hangulDa, hangulIss + hangulDa, []MatchResultICU{{0, 12}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := allMatches(tc.text, tc.pattern); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("matches of %q in %q = %v, want %v", tc.pattern, tc.text, got, tc.want)
			}
		})
	}
}

// TestTextSearcherICU_EveryLetterAndDigitMatchesItself sweeps every letter
// and number in Unicode: each must be found, whole, in a text that holds
// it, unless collation ignores it. It is how a script that x/text's search
// loses (as it lost Hangul) would show up; it does not check what a
// character equals besides itself.
func TestTextSearcherICU_EveryLetterAndDigitMatchesItself(t *testing.T) {
	var s TextSearcherICU
	var failed []rune
	ignored := 0
	for r := rune(0x80); r <= unicode.MaxRune; r++ {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			continue
		}
		s.SetPattern(string(r))
		if s.pattern == nil {
			ignored++
			continue
		}
		// The fillers are punctuation, which no letter or number equals.
		s.SetText("- " + string(r) + " -")
		m, ok := s.NextMatchResult()
		if !ok || m != (MatchResultICU{2, len(string(r))}) {
			failed = append(failed, r)
		}
	}
	if len(failed) > 0 {
		t.Errorf("%d letters or numbers do not match themselves, first ones: %U", len(failed), failed[:min(len(failed), 30)])
	}
	// Extenders and modifier signs with no primary weight (the Arabic
	// tatweel, for one). A jump in this count means a script went missing.
	if ignored > 40 {
		t.Errorf("%d letters or numbers are treated as ignorable, want at most 40", ignored)
	}
	t.Logf("%d ignorable", ignored)
}
