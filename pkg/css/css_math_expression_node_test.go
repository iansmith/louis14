package css

import (
	"math"
	"testing"
)

// TestMathFunctionCategory covers the type of a math function: the rules
// of CSSMathExpressionNode's DetermineCategory and
// DetermineComparisonCategory (css_math_expression_node.cc:1570-1629 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) as mathFunctionParser applies
// them. ok is false for what is no valid expression.
func TestMathFunctionCategory(t *testing.T) {
	cases := []struct {
		input    string
		category CalculationResultCategory
		known    bool
		ok       bool
	}{
		{"calc(1)", CalcNumber, true, true},
		{"calc(1 + 2 * 3)", CalcNumber, true, true},
		{"calc(1px)", CalcLength, true, true},
		{"calc(1px + 2cm)", CalcLength, true, true},
		{"calc(1px + 2em)", CalcLength, false, true},
		{"calc(100vw - 1px)", CalcLength, false, true},
		{"calc(2 * 1px)", CalcLength, true, true},
		{"calc(1px * 2)", CalcLength, true, true},
		{"calc(1px / 2)", CalcLength, true, true},
		{"calc((1px + 2px) * 3)", CalcLength, true, true},
		{"calc(2x - 96dpi)", CalcResolution, true, true},
		{"calc(1dppx * 2)", CalcResolution, true, true},
		{"calc(50%)", CalcPercent, true, true},
		{"calc(50% + 1px)", CalcLengthFunction, true, true},
		{"CALC( 1px )", CalcLength, true, true},
		{"min(1px, 2px)", CalcLength, true, true},
		{"max(1, 2, 3)", CalcNumber, true, true},
		{"clamp(1px, 2em, 3px)", CalcLength, false, true},
		{"sign(1px)", CalcNumber, true, true},
		{"sign(1px - 1em)", CalcNumber, false, true},
		{"abs(-1px)", CalcLength, true, true},
		{"calc(sign(50%) * 1dpi)", CalcResolution, true, true},
		{"calc(1px * sign(1em - 16px))", CalcLength, false, true},

		// Not expressions.
		{"calc()", 0, false, false},
		{"calc(1px + 2)", 0, false, false},
		{"calc(1 + 2px)", 0, false, false},
		{"calc(1px + 1dppx)", 0, false, false},
		{"calc(1px * 1px)", 0, false, false},
		{"calc(1 / 1px)", 0, false, false},
		{"calc(1px+2px)", 0, false, false},
		{"calc(1px +2px)", 0, false, false},
		{"calc(1px 2px)", 0, false, false},
		{"calc(1px,)", 0, false, false},
		{"min(1px, 2)", 0, false, false},
		{"min()", 0, false, false},
		{"clamp(1px, 2px)", 0, false, false},
		{"calc(1deg)", 0, false, false},
		{"calc(foo)", 0, false, false},
		{"round(1px, 2px)", 0, false, false},
		{"var(--x)", 0, false, false},
	}
	for _, c := range cases {
		parser := mathFunctionParser{stream: NewCSSParserTokenStream(c.input), allowPercent: true}
		expression, ok := parser.parseMathFunction()
		if ok != c.ok || (ok && (expression.category != c.category || expression.known != c.known)) {
			t.Errorf("%s: category %d, known %v, ok %v; want category %d, known %v, ok %v",
				c.input, expression.category, expression.known, ok, c.category, c.known, c.ok)
		}
	}

	parser := mathFunctionParser{stream: NewCSSParserTokenStream("calc(50% + 1px)")}
	if _, ok := parser.parseMathFunction(); ok {
		t.Errorf("a percentage must not parse without the AllowPercent flag")
	}
}

// TestConsumePrimitiveValues covers the token-stream consumers
// ConsumeInteger, ConsumeNumber, ConsumeLength and ConsumeResolution
// (css_parsing_utils.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): what
// each takes, the value it yields in its canonical unit, and that a
// refused value is left unconsumed.
func TestConsumePrimitiveValues(t *testing.T) {
	resolver := calcContext{fontSize: 20, viewportWidth: 800, viewportHeight: 600}
	const (
		integer = iota
		number
		nonNegativeNumber
		length
		resolution
	)
	consume := func(kind int, stream *CSSParserTokenStream) CSSPrimitiveValue {
		switch kind {
		case integer:
			return ConsumeInteger(stream, -math.MaxFloat64)
		case number:
			return ConsumeNumber(stream, ValueRangeAll)
		case nonNegativeNumber:
			return ConsumeNumber(stream, ValueRangeNonNegative)
		case length:
			return ConsumeLength(stream, ValueRangeAll)
		}
		return ConsumeResolution(stream)
	}
	cases := []struct {
		kind  int
		input string
		ok    bool
		want  float64
	}{
		{integer, "8", true, 8},
		{integer, "-8", true, -8},
		{integer, "8.0", false, 0},
		{integer, "8px", false, 0},
		{integer, "calc(4 + 4)", true, 8},
		// A math function is rounded to the nearest integer.
		{integer, "calc(2.5)", true, 3},
		{integer, "calc(-2.5)", true, -2},
		{integer, "calc(4px + 4px)", false, 0},
		{number, "1.5", true, 1.5},
		{number, "calc(3 / 2)", true, 1.5},
		{number, "1px", false, 0},
		{nonNegativeNumber, "-1", false, 0},
		{nonNegativeNumber, "calc(-1)", true, 0},
		{length, "10px", true, 10},
		{length, "1in", true, 96},
		{length, "2EM", true, 40},
		{length, "50vw", true, 400},
		{length, "0", true, 0},
		{length, "1", false, 0},
		{length, "1dppx", false, 0},
		{length, "1deg", false, 0},
		{length, "calc(1em + 10px)", true, 30},
		{length, "calc(1 + 1)", false, 0},
		{resolution, "2dppx", true, 2},
		{resolution, "2x", true, 2},
		{resolution, "96dpi", true, 1},
		{resolution, "1dpcm", true, 2.54 / 96},
		{resolution, "-1dppx", false, 0},
		{resolution, "1px", false, 0},
		{resolution, "calc(2x - 96dpi)", true, 1},
		// A resolution math function is clamped at zero.
		{resolution, "calc(1x - 2x)", true, 0},
		{resolution, "calc(sign(50%) * 1dpi)", false, 0},
		// Number-typed comparison and sign-related functions.
		{integer, "max(8, 1)", true, 8},
		{integer, "min(8, 1)", true, 1},
		{integer, "clamp(1, 20, 8)", true, 8},
		{integer, "abs(-9)", true, 9},
		{integer, "sign(-3)", true, -1},
		{number, "max(1.5, 0.5)", true, 1.5},
		{number, "calc(abs(-3) / 2)", true, 1.5},
		{number, "calc(10 / 4 * 2)", true, 5},
		{number, "calc(1 / 4)", true, 0.25},
		{number, "calc(2 * (3 + 4) - 1)", true, 13},
		{length, "calc(abs(-900) * 1px)", true, 900},
		{length, "max(1em, 10px)", true, 20},
		{length, "min(1em, 10px, 1vw)", true, 8},
		{length, "clamp(1px, 1em, 10px)", true, 10},
		{length, "abs(-1em)", true, 20},
		{length, "calc(1px * sign(1em - 30px))", true, -1},
		{resolution, "max(1x, 192dpi)", true, 2},
		// A number token is clamped to the float range.
		{length, "1e999px", true, math.MaxFloat32},
		{length, "calc(1e999px)", true, math.MaxFloat32},
		{length, "calc(-1e999px)", true, -math.MaxFloat32},
		{number, "calc(1e999)", true, math.MaxFloat32},
		// A division by zero is an infinity; 0/0 is NaN, censored to zero.
		{number, "calc(1 / 0)", true, math.Inf(1)},
		{number, "calc(-1 / 0)", true, math.Inf(-1)},
		{number, "calc(0 / 0)", true, 0},
		{length, "calc(1px / 0)", true, math.Inf(1)},
		// The calc keywords.
		{number, "calc(infinity)", true, math.Inf(1)},
		{number, "calc(-INFINITY)", true, math.Inf(-1)},
		{number, "calc(NaN)", true, 0},
		{number, "calc(pi)", true, math.Pi},
		{number, "calc(E)", true, math.E},
		{integer, "calc(pi)", true, 3},
		{number, "calc(pie)", false, 0},
		// An invalid calculation inside sign() or abs() is no value.
		{integer, "sign(1px + 1)", false, 0},
		{length, "calc(sign(1px * 1px) * 1px)", false, 0},
		{length, "abs(1px + 1)", false, 0},
		{integer, "sign()", false, 0},
		{integer, "sign(1, 2)", false, 0},
		// cqmin and cqmax are lengths, as the other container units are.
		{length, "1cqmin", true, 6},
		{length, "1cqmax", true, 8},
		{length, "calc(1cqmin + 1cqmax)", true, 14},
	}
	for _, c := range cases {
		stream := NewCSSParserTokenStream(c.input + " next")
		value := consume(c.kind, stream)
		if (value != nil) != c.ok {
			t.Errorf("consumer %d on %q: accepted = %v, want %v", c.kind, c.input, value != nil, c.ok)
			continue
		}
		if value == nil {
			if stream.Offset() != 0 {
				t.Errorf("consumer %d refused %q but consumed %d bytes", c.kind, c.input, stream.Offset())
			}
			continue
		}
		if got := value.ComputeValueInCanonicalUnit(resolver); got != c.want && !(math.Abs(got-c.want) <= 1e-9) {
			t.Errorf("consumer %d on %q = %v, want %v", c.kind, c.input, got, c.want)
		}
		if !AtIdent(stream.Peek(), "next") {
			t.Errorf("consumer %d on %q left the stream at %s, want the next token", c.kind, c.input, tokenText(stream.Peek()))
		}
	}
}
