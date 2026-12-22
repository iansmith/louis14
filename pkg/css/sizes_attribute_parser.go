package css

// Mirrors core/css/parser/sizes_attribute_parser.{h,cc} as of Chrome 159
// (feb46ee808abee961e9321277b70b55697d3f8ad). Not ported: the two-dimensional
// "contain"/"cover" sizes (SrcsetTwoDimensionalSizes, experimental there) and
// sizes=auto's use of a lazy <img>'s layout size, so auto takes the fallback
// that follows it, else 100vw.

// sizesAttributeParser is blink::SizesAttributeParser.
type sizesAttributeParser struct {
	mediaValues *MediaValues
	size        float32
	sizeWasSet  bool
	isAuto      bool
}

func newSizesAttributeParser(mediaValues *MediaValues, attribute string) *sizesAttributeParser {
	p := &sizesAttributeParser{mediaValues: mediaValues}
	p.parse(NewCSSParserTokenStream(attribute))
	return p
}

// Size is the effective source size in CSS pixels: the first source size
// whose condition matches, else 100vw.
func (p *sizesAttributeParser) Size() float32 {
	if p.sizeWasSet {
		return p.size
	}
	return float32(p.mediaValues.ViewportWidth)
}

// IsAuto reports whether the attribute starts a source size with auto.
func (p *sizesAttributeParser) IsAuto() bool { return p.isAuto }

// parse is SizesAttributeParser::Parse (sizes_attribute_parser.cc:31).
func (p *sizesAttributeParser) parse(stream *CSSParserTokenStream) {
	evaluator := NewMediaQueryEvaluator(p.mediaValues)
	for !stream.AtEnd() {
		stream.ConsumeWhitespace()
		if AtIdent(stream.Peek(), "auto") {
			p.isAuto = true
			stream.ConsumeIncludingWhitespace()
			if stream.AtEnd() || stream.Peek().GetType() != CommaToken {
				return
			}
			stream.Consume()
			continue
		}
		savepoint := stream.Save()
		if !evaluator.Eval(parseMediaCondition(stream)) {
			// A size such as calc() reads as a failing condition.
			stream.Restore(savepoint)
		}
		if stream.Peek().GetType() != CommaToken {
			if length, ok := p.calculateLengthInPixels(stream); ok {
				stream.ConsumeWhitespace()
				if stream.AtEnd() || stream.Peek().GetType() == CommaToken {
					p.size, p.sizeWasSet = length, true
					return
				}
			}
		}
		consumeUntilCommaInclusive(stream)
	}
}

// calculateLengthInPixels is SizesAttributeParser::CalculateLengthInPixels
// (sizes_attribute_parser.cc:133).
func (p *sizesAttributeParser) calculateLengthInPixels(stream *CSSParserTokenStream) (float32, bool) {
	switch token := stream.Peek(); token.GetType() {
	case DimensionToken:
		if length, ok := p.mediaValues.computeLength(token); ok && length >= 0 {
			stream.Consume()
			return float32(length), true
		}
	case FunctionToken:
		return parseSizesMathFunction(stream, p.mediaValues)
	case NumberToken:
		if token.NumericValue() == 0 {
			stream.Consume()
			return 0, true
		}
	}
	return 0, false
}

// computeLength is MediaValues::ComputeLength for a dimension token; false
// when its unit is not a length.
func (v *MediaValues) computeLength(token CSSParserToken) (float64, bool) {
	literal := newCSSMathExpressionNumericLiteral(token.NumericValue(), token.Unit())
	if literal.Category() != CalcLength {
		return 0, false
	}
	return literal.ComputeValueInCanonicalUnit(v.lengthResolver())
}

// parseMediaCondition is MediaQueryParser::ParseMediaCondition
// (media_query_parser.cc:151 and ConsumeSingleCondition :584 @ a9f50e52): the
// condition a source size starts with, which need not reach the end of the
// stream. No condition is the empty set, which matches.
func parseMediaCondition(stream *CSSParserTokenStream) *MediaQuerySet {
	stream.ConsumeWhitespace()
	if stream.AtEnd() {
		return &MediaQuerySet{}
	}
	node := newMediaQueryParser().ConsumeCondition(stream, ParseModeNormal)
	if node == nil {
		return &MediaQuerySet{queries: []*MediaQuery{mediaQueryCreateNotAll()}}
	}
	return &MediaQuerySet{queries: []*MediaQuery{NewMediaQuery(RestrictorNone, mediaTypeAll, node)}}
}
