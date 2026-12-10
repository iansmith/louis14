package css

// CSSMathOperator is blink::CSSMathOperator
// (third_party/blink/renderer/core/css/css_math_operator.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), for the operators of the math
// functions louis14 parses.
type CSSMathOperator int

const (
	CSSMathOperatorAdd CSSMathOperator = iota
	CSSMathOperatorSubtract
	CSSMathOperatorMultiply
	CSSMathOperatorDivide
	CSSMathOperatorMin
	CSSMathOperatorMax
	CSSMathOperatorClamp
	CSSMathOperatorAbs
	CSSMathOperatorSign
	CSSMathOperatorInvert
	CSSMathOperatorInvalid
)

// parseCSSArithmeticOperator mirrors blink::ParseCSSArithmeticOperator
// (css_math_operator.cc:12-28).
func parseCSSArithmeticOperator(token CSSParserToken) CSSMathOperator {
	if token.GetType() != DelimiterToken {
		return CSSMathOperatorInvalid
	}
	switch token.Delimiter() {
	case '+':
		return CSSMathOperatorAdd
	case '-':
		return CSSMathOperatorSubtract
	case '*':
		return CSSMathOperatorMultiply
	case '/':
		return CSSMathOperatorDivide
	}
	return CSSMathOperatorInvalid
}
