package css

import "testing"

// TestCSSParserTokenStream covers CSSParserTokenStream
// (css_parser_token_stream.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// consuming, block guards, save / restore and offsets.
func TestCSSParserTokenStream(t *testing.T) {
	t.Run("consume and whitespace", func(t *testing.T) {
		stream := NewCSSParserTokenStream("a  b")
		if got := tokenText(stream.Peek()); got != "ident(a)" {
			t.Fatalf("Peek = %s, want ident(a)", got)
		}
		if got := tokenText(stream.ConsumeIncludingWhitespace()); got != "ident(a)" {
			t.Fatalf("ConsumeIncludingWhitespace = %s, want ident(a)", got)
		}
		if got := tokenText(stream.Consume()); got != "ident(b)" {
			t.Fatalf("Consume = %s, want ident(b)", got)
		}
		if !stream.AtEnd() || !stream.Peek().IsEOF() {
			t.Fatalf("stream not at its end after the last token")
		}
		if !stream.Consume().IsEOF() || !stream.AtEnd() {
			t.Fatalf("consuming at the end must stay at the end")
		}
	})

	t.Run("a block ends the stream until its guard closes", func(t *testing.T) {
		stream := NewCSSParserTokenStream("(a b) c")
		guard := NewBlockGuard(stream)
		if got := tokenText(stream.Consume()); got != "ident(a)" {
			t.Fatalf("first token in the block = %s, want ident(a)", got)
		}
		stream.ConsumeWhitespace()
		stream.Consume()
		if !stream.AtEnd() {
			t.Fatalf("AtEnd = false at the block's end token")
		}
		if got := tokenText(stream.Consume()); got != ")" {
			t.Fatalf("Consume at a block's end returned %s, want the end token, unconsumed", got)
		}
		guard.Close()
		stream.ConsumeWhitespace()
		if got := tokenText(stream.Peek()); got != "ident(c)" {
			t.Fatalf("after the guard closed, Peek = %s, want ident(c)", got)
		}
	})

	t.Run("closing a guard skips the rest of the block", func(t *testing.T) {
		stream := NewCSSParserTokenStream("f(a (b) [c]) d")
		NewBlockGuard(stream).Close()
		if got := tokenText(stream.ConsumeIncludingWhitespace()); got != "ws" {
			t.Fatalf("after the block = %s, want ws", got)
		}
		if got := tokenText(stream.Peek()); got != "ident(d)" {
			t.Fatalf("after the block and whitespace = %s, want ident(d)", got)
		}
	})

	t.Run("an unclosed block ends at the end of input", func(t *testing.T) {
		stream := NewCSSParserTokenStream("(a")
		guard := NewBlockGuard(stream)
		stream.Consume()
		if !stream.AtEnd() {
			t.Fatalf("AtEnd = false at the end of input inside a block")
		}
		guard.Close()
		if !stream.Peek().IsEOF() {
			t.Fatalf("closing the guard of an unclosed block must leave the stream at EOF")
		}
	})

	t.Run("restoring guard", func(t *testing.T) {
		stream := NewCSSParserTokenStream("(a b) c")
		guard := NewRestoringBlockGuard(stream)
		stream.Consume()
		if guard.Release() {
			t.Fatalf("Release = true before the block's end")
		}
		guard.Close()
		if got := tokenText(stream.Peek()); got != "(" {
			t.Fatalf("an unreleased guard must restore the stream; Peek = %s", got)
		}

		guard = NewRestoringBlockGuard(stream)
		for !stream.AtEnd() {
			stream.Consume()
		}
		if !guard.Release() {
			t.Fatalf("Release = false at the block's end")
		}
		guard.Close()
		if got := tokenText(stream.Peek()); got != "ws" {
			t.Fatalf("a released guard leaves the stream after the block; Peek = %s", got)
		}
	})

	t.Run("save and restore", func(t *testing.T) {
		stream := NewCSSParserTokenStream("a b c")
		stream.ConsumeIncludingWhitespace()
		state := stream.Save()
		stream.ConsumeIncludingWhitespace()
		stream.ConsumeIncludingWhitespace()
		stream.Restore(state)
		if got := tokenText(stream.Peek()); got != "ident(b)" {
			t.Fatalf("after Restore, Peek = %s, want ident(b)", got)
		}
	})

	t.Run("offsets", func(t *testing.T) {
		const text = "ab  (cd) ef"
		stream := NewCSSParserTokenStream(text)
		if stream.Offset() != 0 || stream.LookAheadOffset() != 0 {
			t.Fatalf("offsets at the start = %d, %d, want 0, 0", stream.Offset(), stream.LookAheadOffset())
		}
		stream.Consume() // ab
		if stream.Offset() != 2 {
			t.Fatalf("Offset after `ab` = %d, want 2", stream.Offset())
		}
		stream.ConsumeWhitespace()
		start := stream.Offset()
		if start != 4 || stream.LookAheadOffset() != 4 {
			t.Fatalf("offsets before the block = %d, %d, want 4, 4", start, stream.LookAheadOffset())
		}
		NewBlockGuard(stream).Close()
		if got := stream.StringRangeAt(start, stream.Offset()-start); got != "(cd)" {
			t.Fatalf("the block's text = %q, want %q", got, "(cd)")
		}
	})

	t.Run("skip until", func(t *testing.T) {
		stream := NewCSSParserTokenStream("a (b, c) [d: e], f: g")
		stream.SkipUntilPeekedTypeIs(CommaToken)
		if got := tokenText(stream.Peek()); got != "," {
			t.Fatalf("SkipUntilPeekedTypeIs(comma) stopped at %s, want the top-level comma", got)
		}
		stream.SkipUntilPeekedTypeIs(DelimiterToken, ColonToken)
		if got := tokenText(stream.Peek()); got != ":" {
			t.Fatalf("SkipUntilPeekedTypeIs(delimiter, colon) stopped at %s, want :", got)
		}
		stream.SkipUntilPeekedTypeIs(SemicolonToken)
		if !stream.Peek().IsEOF() {
			t.Fatalf("SkipUntilPeekedTypeIs with no match must stop at the end")
		}
	})
}

// AtIdent compares ASCII case-insensitively (EqualIgnoringASCIICase,
// css_parsing_utils.h:1039-1042 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the Kelvin sign and the long
// s, which Unicode case folding makes equal to k and s, are other
// identifiers.
func TestAtIdent(t *testing.T) {
	cases := []struct {
		input, ident string
		want         bool
	}{
		{"and", "and", true},
		{"AND", "and", true},
		{"aNd", "and", true},
		{"andy", "and", false},
		{"an", "and", false},
		{"K", "k", false},
		{"ſcreen", "screen", false},
		{"SCREEN", "screen", true},
		{"and(", "and", false},
		{"'and'", "and", false},
	}
	for _, c := range cases {
		if got := AtIdent(NewCSSParserTokenStream(c.input).Peek(), c.ident); got != c.want {
			t.Errorf("AtIdent(%q, %q) = %v, want %v", c.input, c.ident, got, c.want)
		}
	}
}
