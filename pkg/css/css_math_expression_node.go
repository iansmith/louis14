package css

import (
	"strconv"
	"strings"
)

// CalculationResultCategory is blink::CalculationResultCategory
// (third_party/blink/renderer/core/css/css_math_expression_node.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the type of a math
// expression. The order is Blink's: the values index kAddSubtractResult.
type CalculationResultCategory int

const (
	CalcNumber CalculationResultCategory = iota
	CalcLength
	CalcPercent
	CalcLengthFunction
	CalcIntermediate
	CalcAngle
	CalcTime
	CalcFrequency
	CalcResolution
	CalcIdent
	CalcPercentAngle
	CalcOther
)

// addSubtractResult is blink::kAddSubtractResult
// (css_math_expression_node.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the category of the sum or
// difference of two categories.
var addSubtractResult = [CalcOther][CalcOther]CalculationResultCategory{
	CalcNumber:         {CalcNumber, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcLength:         {CalcOther, CalcLength, CalcLengthFunction, CalcLengthFunction, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcPercent:        {CalcOther, CalcLengthFunction, CalcPercent, CalcLengthFunction, CalcOther, CalcPercentAngle, CalcOther, CalcOther, CalcOther, CalcOther, CalcPercentAngle},
	CalcLengthFunction: {CalcOther, CalcLengthFunction, CalcLengthFunction, CalcLengthFunction, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcIntermediate:   {CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcAngle:          {CalcOther, CalcOther, CalcPercentAngle, CalcOther, CalcOther, CalcAngle, CalcOther, CalcOther, CalcOther, CalcOther, CalcPercentAngle},
	CalcTime:           {CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcTime, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcFrequency:      {CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcFrequency, CalcOther, CalcOther, CalcOther},
	CalcResolution:     {CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcResolution, CalcOther, CalcOther},
	CalcIdent:          {CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcPercentAngle:   {CalcOther, CalcOther, CalcPercentAngle, CalcOther, CalcOther, CalcPercentAngle, CalcOther, CalcOther, CalcOther, CalcOther, CalcPercentAngle},
}

// addSubtractCategory is kAddSubtractResult[left][right], with CalcOther
// for a CalcOther operand (DetermineCategory's first check,
// css_math_expression_node.cc:1570-1604).
func addSubtractCategory(left, right CalculationResultCategory) CalculationResultCategory {
	if left == CalcOther || right == CalcOther {
		return CalcOther
	}
	return addSubtractResult[left][right]
}

// mathExpression is what parsing a math expression yields: louis14's
// stand-in for a blink::CSSMathExpressionNode tree. Blink keeps the tree
// and evaluates it; louis14 evaluates math functions from their text
// (EvalMathFunction), so the parse here only finds the expression's
// category and whether its value is known without a length resolver.
type mathExpression struct {
	category CalculationResultCategory
	// known is CSSMathExpressionNode::GetValueIfKnown having a value: no
	// operand is a relative length.
	known bool
}

// mathFunctionParser parses a math function's arguments for their
// category: the type rules of CSSMathExpressionNode::ParseMathFunction and
// CSSMathExpressionNodeParser (css_math_expression_node.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for the functions louis14's
// evaluator knows: calc(), min(), max(), clamp(), sign() and abs().
//
// Not ported: every other math function (round, mod, rem, the
// trigonometric and exponential functions, calc-size, anchor queries,
// random, sibling-index, ...), and dimensions that are not lengths or
// resolutions (angles, times, frequencies). An expression that uses one
// is CalcOther here, so the value it is in is invalid.
type mathFunctionParser struct {
	stream *CSSParserTokenStream
	// allowPercent is CSSMathExpressionNode::Flag::AllowPercent: whether a
	// percentage is a value (css_math_expression_node.cc).
	allowPercent bool
	// text is the expression rebuilt for EvalMathFunction: the source
	// lower-cased, with each resolution written in dppx.
	text strings.Builder
}

// isSupportedMathFunction reports whether name (lower-case) is a math
// function mathFunctionParser parses.
func isSupportedMathFunction(name string) bool {
	switch name {
	case "calc", "min", "max", "clamp", "sign", "abs":
		return true
	}
	return false
}

// parseMathFunction parses the function whose function token is next in
// the stream, and leaves the stream after the function's block. ok is
// false when it is no math function louis14 supports or its arguments are
// not a valid expression. Mirrors CSSMathExpressionNode::ParseMathFunction
// (css_math_expression_node.cc), entered as MathFunctionParser does
// (core/css/properties/css_parsing_utils.cc): through a
// BlockGuard.
func (p *mathFunctionParser) parseMathFunction() (expr mathExpression, ok bool) {
	name := asciiToLower(p.stream.Peek().Value())
	if !isSupportedMathFunction(name) {
		return mathExpression{}, false
	}
	guard := NewBlockGuard(p.stream)
	defer guard.Close()
	p.text.WriteString(name + "(")
	p.stream.ConsumeWhitespace()

	switch name {
	case "calc", "sign", "abs":
		expr, ok = p.parseSum()
		if name == "sign" {
			// sign() is a number whatever its argument's type.
			expr.category = CalcNumber
		}
	default: // min, max, clamp
		expr, ok = p.parseSum()
		args := 1
		for ok && ConsumeCommaIncludingWhitespace(p.stream) {
			p.text.WriteString(", ")
			var arg mathExpression
			arg, ok = p.parseSum()
			// DetermineComparisonCategory
			// (css_math_expression_node.cc:1606-1629).
			expr.category = addSubtractCategory(expr.category, arg.category)
			expr.known = expr.known && arg.known
			args++
		}
		if name == "clamp" && args != 3 {
			ok = false
		}
	}
	p.text.WriteString(")")
	if !ok || expr.category == CalcOther || !p.stream.AtEnd() {
		return mathExpression{}, false
	}
	return expr, true
}

// parseSum parses `<calc-product> [ [ '+' | '-' ] <calc-product> ]*`. The
// operators need whitespace on both sides (CSS Values 4 §10.1).
func (p *mathFunctionParser) parseSum() (mathExpression, bool) {
	left, ok := p.parseProduct()
	for ok {
		hadWhitespace := p.stream.Peek().GetType() == WhitespaceToken
		p.stream.ConsumeWhitespace()
		op := p.stream.Peek().Delimiter()
		if op != '+' && op != '-' {
			break
		}
		p.stream.Consume()
		if !hadWhitespace || p.stream.Peek().GetType() != WhitespaceToken {
			return mathExpression{}, false
		}
		p.stream.ConsumeWhitespace()
		p.text.WriteString(" " + string(op) + " ")
		var right mathExpression
		right, ok = p.parseProduct()
		// DetermineCategory, kAdd / kSubtract
		// (css_math_expression_node.cc:1570-1604).
		left.category = addSubtractCategory(left.category, right.category)
		left.known = left.known && right.known
	}
	return left, ok
}

// parseProduct parses `<calc-value> [ [ '*' | '/' ] <calc-value> ]*`.
func (p *mathFunctionParser) parseProduct() (mathExpression, bool) {
	left, ok := p.parseValue()
	for ok {
		state := p.stream.Save()
		p.stream.ConsumeWhitespace()
		op := p.stream.Peek().Delimiter()
		if op != '*' && op != '/' {
			p.stream.Restore(state)
			break
		}
		p.stream.ConsumeIncludingWhitespace()
		p.text.WriteString(" " + string(op) + " ")
		var right mathExpression
		right, ok = p.parseValue()
		// DetermineCategory, kMultiply / kDivide
		// (css_math_expression_node.cc:1570-1604).
		switch {
		case left.category == CalcOther || right.category == CalcOther:
			left.category = CalcOther
		case op == '*' && left.category == CalcNumber:
			left.category = right.category
		case right.category != CalcNumber:
			left.category = CalcOther
		}
		left.known = left.known && right.known
	}
	return left, ok
}

// parseValue parses a <calc-value>: a number, a dimension, a percentage, a
// parenthesized sum or a nested math function.
func (p *mathFunctionParser) parseValue() (mathExpression, bool) {
	tok := p.stream.Peek()
	switch tok.GetType() {
	case NumberToken:
		p.stream.Consume()
		p.text.WriteString(formatCSSNumber(tok.NumericValue()))
		return mathExpression{category: CalcNumber, known: true}, true
	case PercentageToken:
		if !p.allowPercent {
			return mathExpression{}, false
		}
		p.stream.Consume()
		p.text.WriteString(formatCSSNumber(tok.NumericValue()) + "%")
		return mathExpression{category: CalcPercent, known: true}, true
	case DimensionToken:
		p.stream.Consume()
		unit := tok.Unit()
		switch unitTypeToUnitCategory(unit) {
		case UnitCategoryLength:
			p.text.WriteString(formatCSSNumber(tok.NumericValue()) + unit)
			return mathExpression{category: CalcLength, known: !relativeLengthUnits[unit]}, true
		case UnitCategoryResolution:
			p.text.WriteString(formatCSSNumber(tok.NumericValue()*resolutionUnits[unit]) + "dppx")
			return mathExpression{category: CalcResolution, known: true}, true
		}
		return mathExpression{}, false
	case LeftParenthesisToken:
		guard := NewBlockGuard(p.stream)
		defer guard.Close()
		p.stream.ConsumeWhitespace()
		p.text.WriteString("(")
		expr, ok := p.parseSum()
		p.text.WriteString(")")
		return expr, ok && p.stream.AtEnd()
	case FunctionToken:
		return p.parseMathFunction()
	}
	return mathExpression{}, false
}

// formatCSSNumber is a number as CSS text, with no exponent.
func formatCSSNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}
