package wtf

import (
	"strings"
	"testing"
)

// wordSegments returns text with "|" at every word boundary inside it.
func wordSegments(text string) string {
	runes := []rune(text)
	var b strings.Builder
	start := 0
	for _, end := range wordBoundaries(runes) {
		if start > 0 {
			b.WriteByte('|')
		}
		b.WriteString(string(runes[start:end]))
		start = end
	}
	return b.String()
}

// TestWordBoundaries: the word boundaries of ICU's root word rules
// (icu4c/source/data/brkitr/rules/word.txt @ ICU 78), which titlecasing
// uses. They are those of UAX #29 but for the changes the cases name.
func TestWordBoundaries(t *testing.T) {
	tests := []struct{ text, want string }{
		{"", ""},
		{"abc", "abc"},
		{"abc def", "abc| |def"},
		{"can't", "can't"},
		{"a'", "a|'"},
		// ICU: the full stop is MidNum, not MidNumLet.
		{"a.b", "a|.|b"},
		{"1.5", "1.5"},
		// ICU: the colon is not MidLetter.
		{"a:b", "a|:|b"},
		{"a\u00b7b", "a\u00b7b"},
		{"a1b_c", "a1b_c"},
		{"1,234.5", "1,234.5"},
		{"a,b", "a|,|b"},
		{"\r\n", "\r\n"},
		{"a\nb", "a|\n|b"},
		{"  ", "  "},
		{"a  b", "a|  |b"},
		// Extend and Format stay with what is before them.
		{"a\u0301b", "a\u0301b"},
		{"a\u00adb", "a\u00adb"},
		{" \u0301a", " \u0301|a"},
		{"\u0301a", "\u0301|a"},
		// Hebrew letters and quotes.
		{"\u05d0'", "\u05d0'"},
		{"\u05d0\"\u05d1", "\u05d0\"\u05d1"},
		{"a\"b", "a|\"|b"},
		// Katakana.
		{"\u30a2\u30a4a", "\u30a2\u30a4|a"},
		// ICU: Han and Hiragana go together with each other and with
		// Katakana, and with nothing else.
		{"\u6f22\u5b57\u304b\u30ab", "\u6f22\u5b57\u304b\u30ab"},
		{"\u6f22a", "\u6f22|a"},
		{"a\u6f22", "a|\u6f22"},
		// ICU: Hangul syllables go together, not with other letters.
		{"\ud55c\uae00", "\ud55c\uae00"},
		{"\ud55ca", "\ud55c|a"},
		// ICU: the letters of Line_Break SA (Thai here) are letters.
		{"\u0e01\u0e02a", "\u0e01\u0e02a"},
		// Regional indicators pair up.
		{"\U0001f1e6\U0001f1e7\U0001f1e8\U0001f1e9", "\U0001f1e6\U0001f1e7|\U0001f1e8\U0001f1e9"},
		// ZWJ and an Extended_Pictographic.
		{"\U0001f469\u200d\U0001f469", "\U0001f469\u200d\U0001f469"},
		{"a\u200db", "a\u200db"},
		{"(a)", "(|a|)"},
	}
	for _, tt := range tests {
		if got := wordSegments(tt.text); got != tt.want {
			t.Errorf("word segments of %q = %q, want %q", tt.text, got, tt.want)
		}
	}
}
