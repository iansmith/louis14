package css

// CSSParserTokenType is blink::CSSParserTokenType
// (third_party/blink/renderer/core/css/parser/css_parser_token.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), in Blink's order.
type CSSParserTokenType int

const (
	IdentToken CSSParserTokenType = iota
	FunctionToken
	AtKeywordToken
	HashToken
	UrlToken
	BadUrlToken
	DelimiterToken
	NumberToken
	PercentageToken
	DimensionToken
	IncludeMatchToken
	DashMatchToken
	PrefixMatchToken
	SuffixMatchToken
	SubstringMatchToken
	ColumnToken
	UnicodeRangeToken
	WhitespaceToken
	CDOToken
	CDCToken
	ColonToken
	SemicolonToken
	CommaToken
	LeftParenthesisToken
	RightParenthesisToken
	LeftBracketToken
	RightBracketToken
	LeftBraceToken
	RightBraceToken
	StringToken
	BadStringToken
	EOFToken
	CommentToken
)

// NumericValueType is blink::NumericValueType (css_parser_token.h).
type NumericValueType int

const (
	IntegerValueType NumericValueType = iota
	NumberValueType
)

// CSSParserTokenBlockType is blink::CSSParserToken::BlockType
// (css_parser_token.h): whether the token opens or closes a block.
type CSSParserTokenBlockType int

const (
	NotBlock CSSParserTokenBlockType = iota
	BlockStart
	BlockEnd
)

// CSSParserToken is blink::CSSParserToken (css_parser_token.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): one CSS Syntax token.
//
// Differences from Blink, all of representation: the value is a Go string
// (escapes decoded), a dimension's unit is its name rather than a
// CSSPrimitiveValue::UnitType (Unit lower-cases it), and a function token
// has no CSSValueID (callers compare its lower-cased name). The token also
// records its source range, which Blink reads from the tokenizer.
type CSSParserToken struct {
	tokenType        CSSParserTokenType
	blockType        CSSParserTokenBlockType
	value            string // ident, function, at-keyword, hash, string, url; a dimension's unit
	delimiter        byte
	numericValue     float64
	numericValueType NumericValueType
	// start and end are the token's byte range in the tokenizer's input.
	start, end int
}

// GetType mirrors CSSParserToken::GetType.
func (t CSSParserToken) GetType() CSSParserTokenType { return t.tokenType }

// GetBlockType mirrors CSSParserToken::GetBlockType.
func (t CSSParserToken) GetBlockType() CSSParserTokenBlockType { return t.blockType }

// IsEOF mirrors CSSParserToken::IsEOF.
func (t CSSParserToken) IsEOF() bool { return t.tokenType == EOFToken }

// Value mirrors CSSParserToken::Value: the token's string value.
func (t CSSParserToken) Value() string { return t.value }

// Delimiter mirrors CSSParserToken::Delimiter. It is 0 for a token that is
// no delimiter, so a caller need not check the type first.
func (t CSSParserToken) Delimiter() byte {
	if t.tokenType != DelimiterToken {
		return 0
	}
	return t.delimiter
}

// NumericValue mirrors CSSParserToken::NumericValue.
func (t CSSParserToken) NumericValue() float64 { return t.numericValue }

// GetNumericValueType mirrors CSSParserToken::GetNumericValueType.
func (t CSSParserToken) GetNumericValueType() NumericValueType { return t.numericValueType }

// Unit is a dimension token's unit name, ASCII lower-cased: unit names
// match case-insensitively (CSSPrimitiveValue::StringToUnitType,
// core/css/css_primitive_value.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Stands in for
// CSSParserToken::GetUnitType.
func (t CSSParserToken) Unit() string {
	if t.tokenType != DimensionToken {
		return ""
	}
	return asciiToLower(t.value)
}
