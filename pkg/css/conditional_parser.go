package css

// ConditionalParserParseMode is blink::ConditionalParser::ParseMode
// (third_party/blink/renderer/core/css/parser/conditional_parser.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ConditionalParserParseMode int

const (
	// ParseModeNormal is <media-condition>.
	ParseModeNormal ConditionalParserParseMode = iota
	// ParseModeWithoutOr is <media-condition-without-or>.
	ParseModeWithoutOr
)

// conditionalParserLeaves are ConditionalParser's two pure virtual
// functions (conditional_parser.h): what a concrete parser adds to
// the shared grammar. Each returns nil when it does not match; the caller
// then restores the stream.
type conditionalParserLeaves interface {
	// ConsumeLeaf consumes a feature expression, e.g. `width > 700px`.
	ConsumeLeaf(stream *CSSParserTokenStream) ConditionalExpNode
	// ConsumeFunction consumes a feature-specific function.
	ConsumeFunction(stream *CSSParserTokenStream) ConditionalExpNode
}

// ConditionalParser is blink::ConditionalParser
// (core/css/parser/conditional_parser.h, conditional_parser.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the parser shared by
// conditional queries (@media, @container, if()). It handles parentheses,
// `and`, `or` and `not`; leaves holds the concrete parser's part, which in
// Blink is a subclass's overrides.
type ConditionalParser struct {
	leaves conditionalParserLeaves
}

// ConsumeCondition mirrors ConditionalParser::ConsumeCondition
// (conditional_parser.cc:17-38). It returns the root expression node, or
// nil if parsing failed.
func (p *ConditionalParser) ConsumeCondition(stream *CSSParserTokenStream, parseMode ConditionalParserParseMode) ConditionalExpNode {
	if ConsumeIfIdent(stream, "not") {
		return conditionalExpNodeNot(p.consumeInner(stream))
	}

	result := p.consumeInner(stream)

	if AtIdent(stream.Peek(), "and") {
		for result != nil && ConsumeIfIdent(stream, "and") {
			result = conditionalExpNodeAnd(result, p.consumeInner(stream))
		}
	} else if result != nil && AtIdent(stream.Peek(), "or") && parseMode != ParseModeWithoutOr {
		for result != nil && ConsumeIfIdent(stream, "or") {
			result = conditionalExpNodeOr(result, p.consumeInner(stream))
		}
	}

	return result
}

// consumeInner mirrors ConditionalParser::ConsumeInner
// (conditional_parser.cc:40-65).
func (p *ConditionalParser) consumeInner(stream *CSSParserTokenStream) ConditionalExpNode {
	if stream.Peek().GetType() == LeftParenthesisToken {
		guard := NewRestoringBlockGuard(stream)
		stream.ConsumeWhitespace()
		savepoint := stream.Save()
		node := p.leaves.ConsumeLeaf(stream)
		if node == nil {
			stream.Restore(savepoint)
			node = p.ConsumeCondition(stream, ParseModeNormal)
		}
		if node != nil && guard.Release() {
			stream.ConsumeWhitespace()
			return conditionalExpNodeNested(node)
		}
		guard.Close()
	} else if stream.Peek().GetType() == FunctionToken {
		savepoint := stream.Save()
		if function := p.leaves.ConsumeFunction(stream); function != nil {
			stream.ConsumeWhitespace()
			return function
		}
		stream.Restore(savepoint)
	}

	return p.consumeGeneralEnclosed(stream)
}

// consumeGeneralEnclosed mirrors ConditionalParser::ConsumeGeneralEnclosed
// (conditional_parser.cc:67-98).
func (p *ConditionalParser) consumeGeneralEnclosed(stream *CSSParserTokenStream) ConditionalExpNode {
	if t := stream.Peek().GetType(); t != LeftParenthesisToken && t != FunctionToken {
		return nil
	}

	startOffset := stream.Offset()
	guard := NewBlockGuard(stream)
	stream.ConsumeWhitespace()
	// <any-value> is optional in <general-enclosed>, so an empty block is
	// fine.
	ConsumeAnyValue(stream)
	atEnd := stream.AtEnd()
	guard.Close()
	if !atEnd {
		return nil
	}
	endOffset := stream.Offset()

	generalEnclosed := stream.StringRangeAt(startOffset, endOffset-startOffset)

	stream.ConsumeWhitespace()
	return &ConditionalExpNodeUnknown{generalEnclosed}
}
