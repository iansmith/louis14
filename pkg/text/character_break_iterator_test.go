package text

import (
	"slices"
	"strings"
	"testing"
)

// TestLengthOfGraphemeCluster: the length of the extended grapheme cluster
// at an offset, in bytes (Unicode Standard Annex 29; blink::
// LengthOfGraphemeCluster, platform/text/character_break_iterator.cc:201-223
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestLengthOfGraphemeCluster(t *testing.T) {
	const (
		conjunct = "\u0938\u094d\u0925" // sa, virama, tha (GB9c)
		flag     = "\U0001f1eb\U0001f1f7"
		family   = "\U0001f468\u200d\U0001f469\u200d\U0001f467" // joined by ZWJ (GB11)
		hangul   = "\u1112\u1161\u11ab"                         // lead, vowel, trail (GB6-GB8)
	)
	// A base with more combining marks than the first window holds.
	stacked := "a" + strings.Repeat("\u0301", 3*graphemeClusterWindow)
	for _, tc := range []struct {
		name   string
		text   string
		offset int
		want   int
	}{
		{"empty", "", 0, 0},
		{"at the end", "ab", 2, 0},
		{"last byte", "ab", 1, 1},
		{"ASCII", "ab", 0, 1},
		{"CR LF", "\r\nb", 0, 2},
		{"LF CR", "\n\rb", 0, 1},
		{"ASCII before a mark", "e\u0301x", 0, 3},
		{"offset in the middle", "xe\u0301x", 1, 3},
		{"conjunct", conjunct + "\u0932", 0, len(conjunct)},
		{"flag", flag + "x", 0, len(flag)},
		{"second flag of three indicators", flag + "\U0001f1e9" + "x", len(flag), 4},
		{"emoji joined by ZWJ", family + "x", 0, len(family)},
		{"Hangul jamo", hangul + "x", 0, len(hangul)},
		{"cluster longer than the window", stacked + "b", 0, len(stacked)},
		{"cluster that ends the text", stacked, 0, len(stacked)},
		{"invalid byte", "\xffab", 0, 1},
		{"invalid byte after a letter", "\u00e9\xffb", 0, 2},
		{"more stray continuation bytes than the window", "\u00e9" + strings.Repeat("\x80", 3*graphemeClusterWindow), 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := LengthOfGraphemeCluster(tc.text, tc.offset); got != tc.want {
				t.Errorf("LengthOfGraphemeCluster(%+q, %d) = %d, want %d", tc.text, tc.offset, got, tc.want)
			}
		})
	}
}

// TestGraphemeClusterEnds: the end of each cluster, in bytes of the text as
// given, also past an invalid byte (which the segmenter reads as U+FFFD).
func TestGraphemeClusterEnds(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		want []int
	}{
		{"empty", "", nil},
		{"ASCII", "ab", []int{1, 2}},
		{"mark and conjunct", "e\u0301\u0938\u094d\u0925x", []int{3, 12, 13}},
		{"invalid byte", "a\xffb", []int{1, 2, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := GraphemeClusterEnds(tc.text); !slices.Equal(got, tc.want) {
				t.Errorf("GraphemeClusterEnds(%+q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}
