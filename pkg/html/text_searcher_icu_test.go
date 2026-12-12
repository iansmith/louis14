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

// TestFoldQuoteMarksAndSoftHyphens pins the fold table
// (platform/text/unicode_utilities.cc:44-63 @ Chromium a9f50e52) and the
// way back to original byte offsets.
func TestFoldQuoteMarksAndSoftHyphens(t *testing.T) {
	unchanged := foldQuoteMarksAndSoftHyphens("plain 'text'")
	if unchanged.text != "plain 'text'" || unchanged.origin != nil || unchanged.originOffset(5) != 5 {
		t.Errorf("text with nothing to fold = %+v, want it unchanged with a nil origin", unchanged)
	}

	original := "a" + leftDouble + "b" + rightDouble + softHyphen + rightSingle + gershayim + "c"
	folded := foldQuoteMarksAndSoftHyphens(original)
	if want := "a\"b\"\x00'\"c"; folded.text != want {
		t.Fatalf("folded text = %q, want %q", folded.text, want)
	}
	// One entry per folded byte and one for the end; each is where that
	// rune starts in the original.
	want := []int{0, 1, 4, 5, 8, 10, 13, 15, 16}
	if !reflect.DeepEqual(folded.origin, want) {
		t.Errorf("origin = %v, want %v", folded.origin, want)
	}
	if got := folded.originOffset(len(folded.text)); got != len(original) {
		t.Errorf("origin of the end = %d, want %d", got, len(original))
	}
}
