package css

import "slices"

// CSSParserTokenStream is blink::CSSParserTokenStream
// (third_party/blink/renderer/core/css/parser/css_parser_token_stream.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the parser's view of a token
// sequence. The stream ends at the end of the input or at the end of the
// block being read; a nested block is entered with a BlockGuard or a
// RestoringBlockGuard and is otherwise never consumed token by token.
//
// Differences from Blink, all of mechanism: Blink tokenizes lazily with one
// token of lookahead and restores by re-tokenizing from an offset; this
// stream tokenizes its whole input up front, so Peek never tokenizes, a
// State is a token index, and a restore may cross anything. Blink's
// Boundary (a token type treated as the end) is not ported: no caller needs
// one yet.
type CSSParserTokenStream struct {
	tokenizer *CSSTokenizer
	// tokens are all the input's tokens; the last is the EOF token.
	tokens []CSSParserToken
	// blockEnd maps a block-start token's index to the index of the token
	// that ends its block: its block-end token, or the EOF token when the
	// input ends first (CSSTokenizer::BlockEnd closes open blocks at EOF).
	blockEnd map[int]int
	index    int
}

// CSSParserTokenStreamState is CSSParserTokenStream::State
// (css_parser_token_stream.h): a position to Restore to.
type CSSParserTokenStreamState int

// NewCSSParserTokenStream mirrors CSSParserTokenStream::CSSParserTokenStream
// (css_parser_token_stream.h).
func NewCSSParserTokenStream(text string) *CSSParserTokenStream {
	s := &CSSParserTokenStream{tokenizer: NewCSSTokenizer(text), blockEnd: map[int]int{}}
	var open []int
	for {
		tok := s.tokenizer.TokenizeSingle()
		switch tok.GetBlockType() {
		case BlockStart:
			open = append(open, len(s.tokens))
		case BlockEnd:
			s.blockEnd[open[len(open)-1]] = len(s.tokens)
			open = open[:len(open)-1]
		}
		s.tokens = append(s.tokens, tok)
		if tok.IsEOF() {
			break
		}
	}
	for _, start := range open {
		s.blockEnd[start] = len(s.tokens) - 1
	}
	return s
}

// Peek mirrors CSSParserTokenStream::Peek: the next token, not consumed.
// At the end of a block it is the block-end token.
func (s *CSSParserTokenStream) Peek() CSSParserToken { return s.tokens[s.index] }

// AtEnd mirrors CSSParserTokenStream::AtEnd / UncheckedAtEnd
// (css_parser_token_stream.h): at the end of the input or of the
// block being read.
func (s *CSSParserTokenStream) AtEnd() bool {
	tok := s.Peek()
	return tok.IsEOF() || tok.GetBlockType() == BlockEnd
}

// Consume mirrors CSSParserTokenStream::Consume
// (css_parser_token_stream.h). The caller must have peeked: the
// token must not start or end a block. At the end it returns the end token
// without moving.
func (s *CSSParserTokenStream) Consume() CSSParserToken {
	tok := s.Peek()
	if !s.AtEnd() {
		s.index++
	}
	return tok
}

// ConsumeWhitespace mirrors CSSParserTokenStream::ConsumeWhitespace.
func (s *CSSParserTokenStream) ConsumeWhitespace() {
	for s.Peek().GetType() == WhitespaceToken {
		s.index++
	}
}

// ConsumeIncludingWhitespace mirrors
// CSSParserTokenStream::ConsumeIncludingWhitespace: Consume, then skip
// whitespace.
func (s *CSSParserTokenStream) ConsumeIncludingWhitespace() CSSParserToken {
	tok := s.Consume()
	s.ConsumeWhitespace()
	return tok
}

// Offset mirrors CSSParserTokenStream::Offset
// (css_parser_token_stream.h): the input offset after the last
// consumed token.
func (s *CSSParserTokenStream) Offset() int {
	if s.index == 0 {
		return 0
	}
	return s.tokens[s.index-1].end
}

// LookAheadOffset mirrors CSSParserTokenStream::LookAheadOffset
// (css_parser_token_stream.h): where the next token starts.
func (s *CSSParserTokenStream) LookAheadOffset() int { return s.Peek().start }

// StringRangeAt mirrors CSSParserTokenStream::StringRangeAt.
func (s *CSSParserTokenStream) StringRangeAt(start, length int) string {
	return s.tokenizer.StringRangeAt(start, length)
}

// Save mirrors CSSParserTokenStream::Save (css_parser_token_stream.h).
func (s *CSSParserTokenStream) Save() CSSParserTokenStreamState {
	return CSSParserTokenStreamState(s.index)
}

// Restore mirrors CSSParserTokenStream::Restore
// (css_parser_token_stream.h).
func (s *CSSParserTokenStream) Restore(state CSSParserTokenStreamState) { s.index = int(state) }

// skipBlock moves past the block that starts at the next token.
func (s *CSSParserTokenStream) skipBlock() {
	s.index = s.blockEnd[s.index]
	if !s.Peek().IsEOF() {
		s.index++
	}
}

// SkipUntilPeekedTypeIs mirrors CSSParserTokenStream::SkipUntilPeekedTypeIs
// (css_parser_token_stream.h): skip tokens until the end of the
// input or of the block being read, or a token of one of types outside any
// nested block.
func (s *CSSParserTokenStream) SkipUntilPeekedTypeIs(types ...CSSParserTokenType) {
	for !s.AtEnd() && !slices.Contains(types, s.Peek().GetType()) {
		if s.Peek().GetBlockType() == BlockStart {
			s.skipBlock()
		} else {
			s.index++
		}
	}
}

// BlockGuard is CSSParserTokenStream::BlockGuard
// (css_parser_token_stream.h): made at a block-start token, it
// enters the block; Close, which stands for its destructor, consumes the
// rest of the block and its end token.
type BlockGuard struct {
	stream *CSSParserTokenStream
	end    int
}

// NewBlockGuard mirrors BlockGuard::BlockGuard. The next token must start a
// block.
func NewBlockGuard(stream *CSSParserTokenStream) BlockGuard {
	g := BlockGuard{stream: stream, end: stream.blockEnd[stream.index]}
	stream.index++
	return g
}

// Close mirrors BlockGuard::~BlockGuard.
func (g BlockGuard) Close() {
	g.stream.index = g.end
	if !g.stream.Peek().IsEOF() {
		g.stream.index++
	}
}

// RestoringBlockGuard is CSSParserTokenStream::RestoringBlockGuard
// (css_parser_token_stream.h): it enters a block like BlockGuard,
// but leaves it only through Release, which succeeds when the whole block
// was consumed; otherwise Close, which stands for its destructor, puts the
// stream back before the block.
type RestoringBlockGuard struct {
	stream   *CSSParserTokenStream
	state    CSSParserTokenStreamState
	released bool
}

// NewRestoringBlockGuard mirrors RestoringBlockGuard::RestoringBlockGuard.
// The next token must start a block.
func NewRestoringBlockGuard(stream *CSSParserTokenStream) *RestoringBlockGuard {
	g := &RestoringBlockGuard{stream: stream, state: stream.Save()}
	stream.index++
	return g
}

// Release mirrors RestoringBlockGuard::Release: at the end of the block it
// consumes the block-end token and reports true.
func (g *RestoringBlockGuard) Release() bool {
	if !g.stream.AtEnd() {
		return false
	}
	if !g.stream.Peek().IsEOF() {
		g.stream.index++
	}
	g.released = true
	return true
}

// Close mirrors RestoringBlockGuard::~RestoringBlockGuard.
func (g *RestoringBlockGuard) Close() {
	if !g.released {
		g.stream.Restore(g.state)
	}
}
