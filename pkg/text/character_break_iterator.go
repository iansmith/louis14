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
// offset must be where a cluster starts. The segmenter starts there, so the
// rules that look back (a regional indicator pair, a ZWJ sequence, a
// conjunct) see nothing before it, where Blink's iterator has the whole
// string.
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
		// The cluster in bytes of rest, not of the segmenter's runes: it
		// reads an invalid byte as U+FFFD, which is longer.
		length := 0
		for range it.Grapheme().Text {
			_, size := utf8.DecodeRuneInString(rest[length:])
			length += size
		}
		// A cluster that fills a cut-off prefix may go on past the cut.
		if length < len(prefix) || len(prefix) == len(rest) {
			return length
		}
	}
}
