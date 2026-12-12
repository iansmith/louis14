package html

import (
	"reflect"
	"testing"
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
		// A lower-cased rune of another byte length (U+0130 is two bytes,
		// "i" is one): offsets are still the text's own.
		{"offsets after a length-changing lower-case", string(rune(0x0130)) + " abc", "ABC", []MatchResultICU{{3, 3}}},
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
// in the text as given, also when lower-casing moved the bytes after it.
func TestTextSearcherICU_SetOffsetAfterLengthChange(t *testing.T) {
	text := string(rune(0x0130)) + " me me"
	var s TextSearcherICU
	s.SetPattern("me")
	s.SetText(text)
	s.SetOffset(len(text) - 2)
	if m, ok := s.NextMatchResult(); !ok || m != (MatchResultICU{len(text) - 2, 2}) {
		t.Errorf("got %v, %v; want {%d 2}, true", m, ok, len(text)-2)
	}
}
