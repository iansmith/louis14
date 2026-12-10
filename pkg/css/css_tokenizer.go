package css

import (
	"math"
	"strconv"
	"strings"
)

// CSSTokenizer is blink::CSSTokenizer
// (third_party/blink/renderer/core/css/parser/css_tokenizer.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the CSS Syntax 3 tokenizer.
// TokenizeSingle returns the next token, comments skipped.
//
// The input is UTF-8 bytes where Blink's is UTF-16 code units: every byte
// of a non-ASCII code point is a name code point, as the code point is. A
// NUL in the input is U+FFFD (the replacement CSSTokenizerInputStream::
// NextInputChar makes), done once up front; 0 then only marks the end.
//
// Not ported: unicode-range tokens (CSSTokenizer::LetterU's
// unicode_ranges_allowed_ branch, only on inside @font-face's
// unicode-range), so `u+26` is an ident and a number as it is in Blink with
// the flag off.
type CSSTokenizer struct {
	input      string
	offset     int
	prevOffset int
	blockStack []CSSParserTokenType
}

// NewCSSTokenizer mirrors CSSTokenizer::CSSTokenizer (css_tokenizer.cc:22-33).
func NewCSSTokenizer(input string) *CSSTokenizer {
	return &CSSTokenizer{input: strings.ReplaceAll(input, "\x00", "�")}
}

// endOfFileMarker is kEndOfFileMarker: what peek returns past the end.
const endOfFileMarker = 0

// peek is CSSTokenizerInputStream::PeekWithoutReplacement.
func (t *CSSTokenizer) peek(lookahead int) byte {
	if t.offset+lookahead >= len(t.input) {
		return endOfFileMarker
	}
	return t.input[t.offset+lookahead]
}

// Offset mirrors CSSTokenizer::Offset: where the next token starts.
func (t *CSSTokenizer) Offset() int { return t.offset }

// StringRangeAt mirrors CSSTokenizer::StringRangeAt (css_tokenizer.cc:39-42).
func (t *CSSTokenizer) StringRangeAt(start, length int) string {
	return t.input[start : start+length]
}

// isNameStartCodePoint mirrors IsNameStartCodePoint
// (core/css/parser/css_parser_idioms.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isNameStartCodePoint(c byte) bool {
	return (c|0x20 >= 'a' && c|0x20 <= 'z') || c == '_' || c >= 0x80
}

// isNameCodePoint mirrors IsNameCodePoint (css_parser_idioms.h): a byte
// that can be inside an ident-token — a letter, a digit, a hyphen, an
// underscore, or any byte of a non-ASCII code point.
func isNameCodePoint(c byte) bool {
	return isNameStartCodePoint(c) || isASCIIDigit(c) || c == '-'
}

func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }

// twoCharsAreValidEscape mirrors TwoCharsAreValidEscape
// (css_parser_idioms.h). The end of input (0) is no newline, so a
// backslash that ends the input is a valid escape.
func twoCharsAreValidEscape(first, second byte) bool {
	return first == '\\' && !isCSSNewline(second)
}

// nextCharsAreNumber mirrors CSSTokenizer::NextCharsAreNumber
// (css_tokenizer.cc): whether the input at lookahead starts a
// number.
func (t *CSSTokenizer) nextCharsAreNumber(lookahead int) bool {
	first, second := t.peek(lookahead), t.peek(lookahead+1)
	if isASCIIDigit(first) {
		return true
	}
	if first == '+' || first == '-' {
		return isASCIIDigit(second) || (second == '.' && isASCIIDigit(t.peek(lookahead+2)))
	}
	if first == '.' {
		return isASCIIDigit(second)
	}
	return false
}

// nextCharsAreIdentifier mirrors NextCharsAreIdentifier
// (core/css/parser/css_parser_idioms.cc:76-88): whether the input at
// lookahead starts an ident sequence.
func (t *CSSTokenizer) nextCharsAreIdentifier(lookahead int) bool {
	if t.offset+lookahead >= len(t.input) {
		return false
	}
	first, second := t.peek(lookahead), t.peek(lookahead+1)
	if isNameStartCodePoint(first) || twoCharsAreValidEscape(first, second) {
		return true
	}
	if first == '-' {
		return isNameStartCodePoint(second) || second == '-' ||
			twoCharsAreValidEscape(second, t.peek(lookahead+2))
	}
	return false
}

// token is a token of the given type that started at prevOffset.
func (t *CSSTokenizer) token(tokenType CSSParserTokenType) CSSParserToken {
	return CSSParserToken{tokenType: tokenType, start: t.prevOffset, end: t.offset}
}

func (t *CSSTokenizer) delimiterToken(c byte) CSSParserToken {
	tok := t.token(DelimiterToken)
	tok.delimiter = c
	return tok
}

func (t *CSSTokenizer) valueToken(tokenType CSSParserTokenType, value string) CSSParserToken {
	tok := t.token(tokenType)
	tok.value = value
	return tok
}

// blockStart mirrors CSSTokenizer::BlockStart (css_tokenizer.cc).
func (t *CSSTokenizer) blockStart(blockType, tokenType CSSParserTokenType, name string) CSSParserToken {
	t.blockStack = append(t.blockStack, blockType)
	tok := t.valueToken(tokenType, name)
	tok.blockType = BlockStart
	return tok
}

// blockEnd mirrors CSSTokenizer::BlockEnd (css_tokenizer.cc:80-87): a
// closing token ends a block only when it matches the innermost open one.
func (t *CSSTokenizer) blockEnd(tokenType, startType CSSParserTokenType) CSSParserToken {
	tok := t.token(tokenType)
	if n := len(t.blockStack); n > 0 && t.blockStack[n-1] == startType {
		t.blockStack = t.blockStack[:n-1]
		tok.blockType = BlockEnd
	}
	return tok
}

// consumeIfNext mirrors CSSTokenizer::ConsumeIfNext (css_tokenizer.cc:564-574).
func (t *CSSTokenizer) consumeIfNext(c byte) bool {
	if t.peek(0) == c {
		t.offset++
		return true
	}
	return false
}

// TokenizeSingle mirrors CSSTokenizer::TokenizeSingle, which is
// NextToken<SkipComments=true> (css_tokenizer.cc:130-298, :130-309).
func (t *CSSTokenizer) TokenizeSingle() CSSParserToken {
	for {
		t.prevOffset = t.offset
		if t.offset >= len(t.input) {
			return t.token(EOFToken)
		}
		cc := t.input[t.offset]
		t.offset++
		switch cc {
		case '\t', '\n', '\f', '\r', ' ':
			for isCSSWhitespace(t.peek(0)) {
				t.offset++
			}
			return t.token(WhitespaceToken)
		case '\'', '"':
			return t.consumeStringTokenUntil(cc)
		case '(':
			return t.blockStart(LeftParenthesisToken, LeftParenthesisToken, "")
		case ')':
			return t.blockEnd(RightParenthesisToken, LeftParenthesisToken)
		case '[':
			return t.blockStart(LeftBracketToken, LeftBracketToken, "")
		case ']':
			return t.blockEnd(RightBracketToken, LeftBracketToken)
		case '{':
			return t.blockStart(LeftBraceToken, LeftBraceToken, "")
		case '}':
			return t.blockEnd(RightBraceToken, LeftBraceToken)
		case '+', '.':
			if t.nextCharsAreNumber(-1) {
				t.offset--
				return t.consumeNumericToken()
			}
			return t.delimiterToken(cc)
		case '-':
			// CSSTokenizer::HyphenMinus (css_tokenizer.cc:89-104).
			if t.nextCharsAreNumber(-1) {
				t.offset--
				return t.consumeNumericToken()
			}
			if t.peek(0) == '-' && t.peek(1) == '>' {
				t.offset += 2
				return t.token(CDCToken)
			}
			if t.nextCharsAreIdentifier(-1) {
				t.offset--
				return t.consumeIdentLikeToken()
			}
			return t.delimiterToken(cc)
		case '*':
			if t.consumeIfNext('=') {
				return t.token(SubstringMatchToken)
			}
			return t.delimiterToken(cc)
		case '<':
			if t.peek(0) == '!' && t.peek(1) == '-' && t.peek(2) == '-' {
				t.offset += 3
				return t.token(CDOToken)
			}
			return t.delimiterToken(cc)
		case ',':
			return t.token(CommaToken)
		case '/':
			if t.consumeIfNext('*') {
				t.consumeUntilCommentEndFound()
				continue // comments are skipped: read another token
			}
			return t.delimiterToken(cc)
		case '\\':
			if twoCharsAreValidEscape(cc, t.peek(0)) {
				t.offset--
				return t.consumeIdentLikeToken()
			}
			return t.delimiterToken(cc)
		case ':':
			return t.token(ColonToken)
		case ';':
			return t.token(SemicolonToken)
		case '#':
			// CSSTokenizer::Hash (css_tokenizer.cc). louis14 does
			// not record the hash type (id or unrestricted).
			if isNameCodePoint(t.peek(0)) || twoCharsAreValidEscape(t.peek(0), t.peek(1)) {
				return t.valueToken(HashToken, t.consumeName())
			}
			return t.delimiterToken(cc)
		case '^':
			if t.consumeIfNext('=') {
				return t.token(PrefixMatchToken)
			}
			return t.delimiterToken(cc)
		case '$':
			if t.consumeIfNext('=') {
				return t.token(SuffixMatchToken)
			}
			return t.delimiterToken(cc)
		case '|':
			if t.consumeIfNext('=') {
				return t.token(DashMatchToken)
			}
			if t.consumeIfNext('|') {
				return t.token(ColumnToken)
			}
			return t.delimiterToken(cc)
		case '~':
			if t.consumeIfNext('=') {
				return t.token(IncludeMatchToken)
			}
			return t.delimiterToken(cc)
		case '@':
			if t.nextCharsAreIdentifier(0) {
				return t.valueToken(AtKeywordToken, t.consumeName())
			}
			return t.delimiterToken(cc)
		case '!', '%', '&', '=', '>', '?', '`', 127:
			return t.delimiterToken(cc)
		default:
			if isASCIIDigit(cc) {
				t.offset--
				return t.consumeNumericToken()
			}
			if cc < 0x20 {
				// The control characters NextToken lists as delimiters
				// (whitespace is handled above).
				return t.delimiterToken(cc)
			}
			t.offset--
			return t.consumeIdentLikeToken()
		}
	}
}

// consumeNumericToken mirrors CSSTokenizer::ConsumeNumber and
// ConsumeNumericToken (css_tokenizer.cc:363-371): a number, a dimension or
// a percentage.
func (t *CSSTokenizer) consumeNumericToken() CSSParserToken {
	numericType := IntegerValueType
	n := 0
	if c := t.peek(0); c == '+' || c == '-' {
		n++
	}
	for isASCIIDigit(t.peek(n)) {
		n++
	}
	if t.peek(n) == '.' && isASCIIDigit(t.peek(n+1)) {
		numericType = NumberValueType
		n += 2
		for isASCIIDigit(t.peek(n)) {
			n++
		}
	}
	if c := t.peek(n); c == 'E' || c == 'e' {
		// The exponent's digits start after the E and an optional sign;
		// with no digit there the E starts a unit instead.
		digits := 0
		if next := t.peek(n + 1); isASCIIDigit(next) {
			digits = n + 1
		} else if (next == '+' || next == '-') && isASCIIDigit(t.peek(n+2)) {
			digits = n + 2
		}
		if digits > 0 {
			numericType = NumberValueType
			for n = digits; isASCIIDigit(t.peek(n)); n++ {
			}
		}
	}
	// The text is a valid number by construction; an exponent out of range
	// gives ±Inf or 0, as strtod does. The token clamps the value to the
	// range of a float (CSSParserToken::CSSParserToken,
	// css_parser_token.cc:32-46).
	value, _ := strconv.ParseFloat(strings.TrimPrefix(t.input[t.offset:t.offset+n], "+"), 64)
	value = math.Max(-math.MaxFloat32, math.Min(math.MaxFloat32, value))
	t.offset += n

	tok := t.token(NumberToken)
	tok.numericValue, tok.numericValueType = value, numericType
	if t.nextCharsAreIdentifier(0) {
		tok.tokenType = DimensionToken
		tok.value = t.consumeName()
	} else if t.consumeIfNext('%') {
		tok.tokenType = PercentageToken
	}
	tok.end = t.offset
	return tok
}

// consumeIdentLikeToken mirrors CSSTokenizer::ConsumeIdentLikeToken
// (css_tokenizer.cc:374-390): an ident, a function or a url token.
func (t *CSSTokenizer) consumeIdentLikeToken() CSSParserToken {
	name := t.consumeName()
	if !t.consumeIfNext('(') {
		return t.valueToken(IdentToken, name)
	}
	if asciiToLower(name) == "url" {
		for isCSSWhitespace(t.peek(0)) {
			t.offset++
		}
		if next := t.peek(0); next != '"' && next != '\'' {
			return t.consumeURLToken()
		}
	}
	return t.blockStart(LeftParenthesisToken, FunctionToken, name)
}

// consumeStringTokenUntil mirrors CSSTokenizer::ConsumeStringTokenUntil
// (css_tokenizer.cc:393-435), by consumeStringToken. A bad string ends
// before the newline that breaks it.
func (t *CSSTokenizer) consumeStringTokenUntil(endingCodePoint byte) CSSParserToken {
	rest := t.input[t.offset:]
	if value, n, ok := consumeStringToken(rest, endingCodePoint); ok {
		t.offset += n
		return t.valueToken(StringToken, value)
	}
	for i := 0; i < len(rest); i++ {
		if isCSSNewline(rest[i]) {
			t.offset += i
			break
		}
		if rest[i] == '\\' && i+1 < len(rest) {
			if rest[i+1] == '\r' && i+2 < len(rest) && rest[i+2] == '\n' {
				i++
			}
			i++
		}
	}
	return t.token(BadStringToken)
}

// consumeURLToken mirrors CSSTokenizer::ConsumeUrlToken and
// ConsumeBadUrlRemnants (css_tokenizer.cc:531-541), by the string-based
// consumeURLToken.
func (t *CSSTokenizer) consumeURLToken() CSSParserToken {
	rest := t.input[t.offset:]
	if value, n, ok := consumeURLToken(rest); ok {
		t.offset += n
		return t.valueToken(UrlToken, value)
	}
	i := 0
	for i < len(rest) {
		c := rest[i]
		i++
		if c == ')' {
			break
		}
		if c == '\\' && (i == len(rest) || !isCSSNewline(rest[i])) {
			_, n := consumeEscape(rest[i:])
			i += n
		}
	}
	t.offset += i
	return t.token(BadUrlToken)
}

// consumeUntilCommentEndFound mirrors CSSTokenizer::ConsumeUntilCommentEndFound
// (css_tokenizer.cc:547-562): the offset is after the opening `/*`.
func (t *CSSTokenizer) consumeUntilCommentEndFound() {
	if end := strings.Index(t.input[t.offset:], "*/"); end >= 0 {
		t.offset += end + 2
		return
	}
	t.offset = len(t.input)
}

// consumeName mirrors CSSTokenizer::ConsumeName and blink::ConsumeName
// (css_tokenizer.cc:594-686; css_parser_idioms.cc:59-73): name code points
// and escapes, the escapes decoded.
func (t *CSSTokenizer) consumeName() string {
	start := t.offset
	for isNameCodePoint(t.peek(0)) {
		t.offset++
	}
	if t.peek(0) != '\\' || !twoCharsAreValidEscape('\\', t.peek(1)) {
		return t.input[start:t.offset] // no escape: the name is a substring
	}
	var result strings.Builder
	result.WriteString(t.input[start:t.offset])
	for {
		cc := t.peek(0)
		if isNameCodePoint(cc) {
			t.offset++
			result.WriteByte(cc)
		} else if twoCharsAreValidEscape(cc, t.peek(1)) {
			t.offset++
			r, n := consumeEscape(t.input[t.offset:])
			t.offset += n
			result.WriteRune(r)
		} else {
			return result.String()
		}
	}
}
