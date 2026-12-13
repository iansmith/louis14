package text

import (
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

// graphemeClusterWindow is how much text LengthOfGraphemeCluster hands the
// segmenter at first: the segmenter classifies all it is given, and a
// cluster is almost always far shorter than a text node.
const graphemeClusterWindow = 64

// LengthOfGraphemeCluster returns the length in bytes of the extended
// grapheme cluster of text that starts at the byte offset: a base with its
// combining marks, a conjunct, an emoji sequence, a regional indicator pair
// (Unicode Standard Annex 29). Mirrors blink::LengthOfGraphemeCluster
// (platform/text/character_break_iterator.cc:201-223 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which asks ICU's character
// break iterator for the boundary following offset; here the go-text
// segmenter finds it.
//
// The segmenter starts at offset, so the rules that look back (a regional
// indicator pair, a ZWJ sequence, a conjunct) see nothing before it, where
// Blink's iterator has the whole string. The result is Blink's when offset
// is where a cluster starts, and also after white space (::first-letter
// skips it rune by rune and may stop before a combining mark): none of
// those rules can start on white space.
func LengthOfGraphemeCluster(text string, offset int) int {
	rest := text[offset:]
	if len(rest) <= 1 {
		return len(rest)
	}
	// Two ASCII characters are two clusters, except CR LF (Blink's 8-bit
	// string case).
	if rest[0] < utf8.RuneSelf && rest[1] < utf8.RuneSelf {
		if rest[0] == '\r' && rest[1] == '\n' {
			return 2
		}
		return 1
	}
	for window := graphemeClusterWindow; ; window *= 2 {
		prefix := rest
		if window < len(rest) {
			// Cut between runes, after any stray continuation bytes.
			for window < len(rest) && !utf8.RuneStart(rest[window]) {
				window++
			}
			prefix = rest[:window]
		}
		var seg segmenter.Segmenter
		seg.InitWithString(prefix)
		it := seg.GraphemeIterator()
		if !it.Next() {
			return len(rest)
		}
		length := lengthOfRunes(rest, len(it.Grapheme().Text))
		// A cluster that fills a cut-off prefix may go on past the cut.
		if length < len(prefix) || len(prefix) == len(rest) {
			return length
		}
	}
}

// GraphemeClusterEnds returns the byte offset just past each extended
// grapheme cluster of s.
func GraphemeClusterEnds(s string) []int {
	var seg segmenter.Segmenter
	seg.InitWithString(s)
	var ends []int
	end := 0
	for it := seg.GraphemeIterator(); it.Next(); {
		end += lengthOfRunes(s[end:], len(it.Grapheme().Text))
		ends = append(ends, end)
	}
	return ends
}

// lengthOfRunes is the length in bytes of the first n runes of s. It is how
// a cluster the segmenter gives as runes is measured in the source: the
// segmenter reads an invalid byte as U+FFFD, which is longer than the byte.
func lengthOfRunes(s string, n int) int {
	length := 0
	for ; n > 0; n-- {
		_, size := utf8.DecodeRuneInString(s[length:])
		length += size
	}
	return length
}
