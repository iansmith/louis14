package css

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// tokenText is one token as the tokenizer tests write it.
func tokenText(token CSSParserToken) string {
	numeric := func() string {
		kind := "number"
		if token.GetNumericValueType() == IntegerValueType {
			kind = "integer"
		}
		return fmt.Sprintf("%v %s", token.NumericValue(), kind)
	}
	switch token.GetType() {
	case IdentToken:
		return "ident(" + token.Value() + ")"
	case FunctionToken:
		return "function(" + token.Value() + ")"
	case AtKeywordToken:
		return "at-keyword(" + token.Value() + ")"
	case HashToken:
		return "hash(" + token.Value() + ")"
	case UrlToken:
		return "url(" + token.Value() + ")"
	case BadUrlToken:
		return "bad-url"
	case DelimiterToken:
		return "delim(" + string(token.Delimiter()) + ")"
	case NumberToken:
		return "number(" + numeric() + ")"
	case PercentageToken:
		return "percentage(" + numeric() + ")"
	case DimensionToken:
		return "dimension(" + numeric() + " " + token.Unit() + ")"
	case WhitespaceToken:
		return "ws"
	case CDOToken:
		return "cdo"
	case CDCToken:
		return "cdc"
	case ColonToken:
		return ":"
	case SemicolonToken:
		return ";"
	case CommaToken:
		return ","
	case LeftParenthesisToken:
		return "("
	case RightParenthesisToken:
		if token.GetBlockType() != BlockEnd {
			return "stray )"
		}
		return ")"
	case LeftBracketToken:
		return "["
	case RightBracketToken:
		if token.GetBlockType() != BlockEnd {
			return "stray ]"
		}
		return "]"
	case LeftBraceToken:
		return "{"
	case RightBraceToken:
		if token.GetBlockType() != BlockEnd {
			return "stray }"
		}
		return "}"
	case StringToken:
		return "string(" + token.Value() + ")"
	case BadStringToken:
		return "bad-string"
	case IncludeMatchToken:
		return "~="
	case DashMatchToken:
		return "|="
	case PrefixMatchToken:
		return "^="
	case SuffixMatchToken:
		return "$="
	case SubstringMatchToken:
		return "*="
	case ColumnToken:
		return "||"
	}
	return fmt.Sprintf("token(%d)", token.GetType())
}

// tokenize is input's tokens, without the EOF token.
func tokenize(input string) string {
	tokenizer := NewCSSTokenizer(input)
	var tokens []string
	for {
		token := tokenizer.TokenizeSingle()
		if token.IsEOF() {
			return strings.Join(tokens, " ")
		}
		tokens = append(tokens, tokenText(token))
	}
}

// TestCSSTokenizer covers CSSTokenizer (css_tokenizer.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the CSS Syntax 3 tokenizer.
func TestCSSTokenizer(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"", ""},
		{"screen and (min-width: 0)", "ident(screen) ws ident(and) ws ( ident(min-width) : ws number(0 integer) )"},
		{"  \t\n a", "ws ident(a)"},
		{"a/* comment */b", "ident(a) ident(b)"},
		{"a /* unterminated", "ident(a) ws"},
		{"/ *", "delim(/) ws delim(*)"},

		// Identifiers and escapes.
		{"--foo -bar _x -", "ident(--foo) ws ident(-bar) ws ident(_x) ws delim(-)"},
		{`\6d edia`, "ident(media)"},
		{`\6D edia`, "ident(media)"},
		{`m\65 dia`, "ident(media)"},
		{`med\ia`, "ident(media)"},
		{`\-a`, "ident(-a)"},
		{"he\u0130ght", "ident(he\u0130ght)"},
		{"a\\\nb", "ident(a) delim(\\) ws ident(b)"},
		{"x\x00y", "ident(x\uFFFDy)"},
		{"u+26", "ident(u) number(26 integer)"},

		// At-keywords and hashes.
		{"@media", "at-keyword(media)"},
		{`@\6d edia x`, "at-keyword(media) ws ident(x)"},
		// The whitespace after a hex escape is part of the escape.
		{"@media\\9 x", "at-keyword(media\tx)"},
		{"@media\\9  x", "at-keyword(media\t) ws ident(x)"},
		{"@ media", "delim(@) ws ident(media)"},
		{"@1", "delim(@) number(1 integer)"},
		{"#abc #1a # a", "hash(abc) ws hash(1a) ws delim(#) ws ident(a)"},

		// Numbers.
		{"1 +1 -1 1.5 .5 -.5 1e3 1E-2 1e", "number(1 integer) ws number(1 integer) ws number(-1 integer) ws number(1.5 number) ws number(0.5 number) ws number(-0.5 number) ws number(1000 number) ws number(0.01 number) ws dimension(1 integer e)"},
		{"1.", "number(1 integer) delim(.)"},
		{"1 - 1", "number(1 integer) ws delim(-) ws number(1 integer)"},
		{"10PX 2x 96dpi -1dppx 1.5em", "dimension(10 integer px) ws dimension(2 integer x) ws dimension(96 integer dpi) ws dimension(-1 integer dppx) ws dimension(1.5 number em)"},
		{"50% -5%", "percentage(50 integer) ws percentage(-5 integer)"},
		{"4/3", "number(4 integer) delim(/) number(3 integer)"},

		// Comparison operators are delimiters.
		{"width<=100px", "ident(width) delim(<) delim(=) dimension(100 integer px)"},
		{"a >= b", "ident(a) ws delim(>) delim(=) ws ident(b)"},
		{"<!-- -->", "cdo ws cdc"},
		{"~= |= ^= $= *= ||", "~= ws |= ws ^= ws $= ws *= ws ||"},

		// Functions, strings and urls.
		{"calc(1px + 2px)", "function(calc) dimension(1 integer px) ws delim(+) ws dimension(2 integer px) )"},
		{"CALC(1)", "function(CALC) number(1 integer) )"},
		{`"a b" 'c\'d'`, "string(a b) ws string(c'd)"},
		{`"unterminated`, "string(unterminated)"},
		{"\"a\nb", "bad-string ws ident(b)"},
		{"url(foo.png)", "url(foo.png)"},
		{"url(  foo.png  )", "url(foo.png)"},
		{`url("foo.png")`, "function(url) string(foo.png) )"},
		{"url(a b)", "bad-url"},

		// Blocks: an end token ends a block only when it matches the
		// innermost open one.
		{"(a [b] {c})", "( ident(a) ws [ ident(b) ] ws { ident(c) } )"},
		{")", "stray )"},
		{"(a]", "( ident(a) stray ]"},
		{"a } b", "ident(a) ws stray } ws ident(b)"},
		{"; , :", "; ws , ws :"},
	}
	for _, c := range cases {
		if got := tokenize(c.input); got != c.want {
			t.Errorf("tokens of %q:\n got %s\nwant %s", c.input, got, c.want)
		}
	}
}

// A numeric token's value is clamped to the range of a float
// (CSSParserToken::CSSParserToken, css_parser_token.cc:36-46 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a number too large for a
// double is the largest float, not an infinity.
func TestCSSTokenizerClampsNumbers(t *testing.T) {
	cases := []struct {
		input string
		want  float64
	}{
		{"1e999", math.MaxFloat32},
		{"-1e999", -math.MaxFloat32},
		{"1e999px", math.MaxFloat32},
		{"-1e999px", -math.MaxFloat32},
		{"1e999%", math.MaxFloat32},
		{"1e39", math.MaxFloat32},
		{"1e38", 1e38},
		{"-1e38", -1e38},
		{"1e-999", 0},
	}
	for _, c := range cases {
		token := NewCSSTokenizer(c.input).TokenizeSingle()
		if got := token.NumericValue(); got != c.want {
			t.Errorf("%s: numeric value %v, want %v", c.input, got, c.want)
		}
	}
}
