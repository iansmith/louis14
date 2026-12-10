package css

import (
	"math"
	"strings"
	"testing"
)

// TestMathFunctionCategory covers the type of a math function: the rules
// of CSSMathExpressionNode's DetermineCategory and
// DetermineComparisonCategory (css_math_expression_node.cc:1570-1629 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) as CSSMathExpressionNodeParser
// applies them. ok is false for what is no valid expression.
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
		// A mix of a length and a percentage has no canonical unit, so no
		// known value (HasCanonicalUnit, css_math_expression_node.cc:3196-3201).
		{"calc(50% + 1px)", CalcLengthFunction, false, true},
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
		value := consumeMathFunctionForTest(c.input, true)
		ok := value != nil
		if ok != c.ok {
			t.Errorf("%s: ok %v, want %v", c.input, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if _, known := value.GetValueIfKnown(); value.Category() != c.category || known != c.known {
			t.Errorf("%s: category %d, known %v; want category %d, known %v",
				c.input, value.Category(), known, c.category, c.known)
		}
	}

	if consumeMathFunctionForTest("calc(50% + 1px)", false) != nil {
		t.Errorf("a percentage must not parse without the AllowPercent flag")
	}
}

// consumeMathFunctionForTest is the math function input is, or nil when it
// is none.
func consumeMathFunctionForTest(input string, allowPercent bool) *CSSMathFunctionValue {
	return consumeMathFunction(NewCSSParserTokenStream(input), ValueRangeAll, allowPercent,
		func(*CSSMathFunctionValue) bool { return true })
}

// TestEvaluateOperator covers CSSMathExpressionOperation::EvaluateOperator
// (css_math_expression_node.cc:3675-3844 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestEvaluateOperator(t *testing.T) {
	negativeZero := math.Copysign(0, -1)
	inf := math.Inf(1)
	cases := []struct {
		name     string
		op       CSSMathOperator
		operands []float64
		want     float64
	}{
		{"add", CSSMathOperatorAdd, []float64{1, 2}, 3},
		{"subtract", CSSMathOperatorSubtract, []float64{1, 2}, -1},
		{"multiply", CSSMathOperatorMultiply, []float64{3, 2}, 6},
		{"divide", CSSMathOperatorDivide, []float64{3, 2}, 1.5},
		{"divide by zero", CSSMathOperatorDivide, []float64{3, 0}, inf},
		{"divide negative by zero", CSSMathOperatorDivide, []float64{-3, 0}, -inf},
		{"invert", CSSMathOperatorInvert, []float64{4}, 0.25},
		{"invert zero", CSSMathOperatorInvert, []float64{0}, inf},
		{"invert negative zero", CSSMathOperatorInvert, []float64{negativeZero}, -inf},
		{"infinity minus infinity", CSSMathOperatorSubtract, []float64{inf, inf}, math.NaN()},
		{"zero times infinity", CSSMathOperatorMultiply, []float64{0, inf}, math.NaN()},
		{"min", CSSMathOperatorMin, []float64{3, 1, 2}, 1},
		{"min of one", CSSMathOperatorMin, []float64{3}, 3},
		{"min of zeros", CSSMathOperatorMin, []float64{0, negativeZero}, negativeZero},
		{"min of zeros, reversed", CSSMathOperatorMin, []float64{negativeZero, 0}, negativeZero},
		{"max", CSSMathOperatorMax, []float64{3, 1, 5}, 5},
		{"max of zeros", CSSMathOperatorMax, []float64{negativeZero, 0}, 0},
		{"max of zeros, reversed", CSSMathOperatorMax, []float64{0, negativeZero}, 0},
		{"max with infinity", CSSMathOperatorMax, []float64{1, inf}, inf},
		{"clamp inside", CSSMathOperatorClamp, []float64{1, 5, 9}, 5},
		{"clamp below", CSSMathOperatorClamp, []float64{1, 0, 9}, 1},
		{"clamp above", CSSMathOperatorClamp, []float64{1, 20, 9}, 9},
		// The lower bound wins when the bounds cross.
		{"clamp, crossed bounds", CSSMathOperatorClamp, []float64{9, 5, 1}, 9},
		{"clamp of zeros", CSSMathOperatorClamp, []float64{negativeZero, 0, negativeZero}, negativeZero},
		{"abs", CSSMathOperatorAbs, []float64{-2.5}, 2.5},
		{"abs of negative zero", CSSMathOperatorAbs, []float64{negativeZero}, 0},
		{"abs of -infinity", CSSMathOperatorAbs, []float64{-inf}, inf},
		{"sign of positive", CSSMathOperatorSign, []float64{2.5}, 1},
		{"sign of negative", CSSMathOperatorSign, []float64{-2.5}, -1},
		{"sign of zero", CSSMathOperatorSign, []float64{0}, 0},
		{"sign of negative zero", CSSMathOperatorSign, []float64{negativeZero}, negativeZero},
		{"sign of infinity", CSSMathOperatorSign, []float64{-inf}, -1},
		// A NaN operand makes any operation NaN.
		{"NaN in add", CSSMathOperatorAdd, []float64{1, math.NaN()}, math.NaN()},
		{"NaN in min", CSSMathOperatorMin, []float64{1, math.NaN(), 0}, math.NaN()},
		{"NaN in max", CSSMathOperatorMax, []float64{math.NaN(), 1}, math.NaN()},
		{"NaN in clamp", CSSMathOperatorClamp, []float64{0, 1, math.NaN()}, math.NaN()},
		{"NaN in sign", CSSMathOperatorSign, []float64{math.NaN()}, math.NaN()},
		{"NaN in abs", CSSMathOperatorAbs, []float64{math.NaN()}, math.NaN()},
	}
	for _, c := range cases {
		got := evaluateOperator(c.operands, c.op)
		same := got == c.want && math.Signbit(got) == math.Signbit(c.want)
		if math.IsNaN(c.want) {
			same = math.IsNaN(got)
		}
		if !same {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestMathExpressionTree covers the tree the parser builds: which
// operations CSSMathExpressionOperation::CreateArithmeticOperationSimplified
// folds into a literal (css_math_expression_node.cc:2357-2458), a division
// becoming a multiplication by the inverse (CreateArithmeticOperation,
// :1838-1875; CreateInvertFunction, :2267-2296), and the depth limit.
func TestMathExpressionTree(t *testing.T) {
	// shape is the expression as nested operations, a literal as its number
	// and unit.
	var shape func(node CSSMathExpressionNode) string
	shape = func(node CSSMathExpressionNode) string {
		switch n := node.(type) {
		case *CSSMathExpressionNumericLiteral:
			return n.value.CssText()
		case *CSSMathExpressionOperation:
			name := map[CSSMathOperator]string{
				CSSMathOperatorAdd: "add", CSSMathOperatorSubtract: "subtract",
				CSSMathOperatorMultiply: "multiply", CSSMathOperatorInvert: "invert",
				CSSMathOperatorMin: "min", CSSMathOperatorMax: "max", CSSMathOperatorClamp: "clamp",
				CSSMathOperatorAbs: "abs", CSSMathOperatorSign: "sign",
			}[n.operator]
			text := name + "("
			for i, operand := range n.operands {
				if i > 0 {
					text += ", "
				}
				text += shape(operand)
			}
			return text + ")"
		}
		return "?"
	}
	cases := []struct {
		input, want string
	}{
		// Two numbers fold.
		{"calc(1 + 2)", "3"},
		{"calc(3 / 2)", "1.5"},
		{"calc(2 * 3 + 4)", "10"},
		{"calc(2 * (3 + 4))", "14"},
		// The same unit folds; two absolute lengths fold to px, two
		// resolutions to dppx.
		{"calc(1px + 2px)", "3px"},
		{"calc(1em + 2em)", "3em"},
		{"calc(1in + 4px)", "100px"},
		{"calc(2x - 96dpi)", "1dppx"},
		{"calc(10% + 5%)", "15%"},
		// A number folds into the literal it multiplies or divides.
		{"calc(2 * 3px)", "6px"},
		{"calc(3em * 2)", "6em"},
		{"calc(10px / 4)", "2.5px"},
		// What does not fold is an operation.
		{"calc(1px + 1em)", "add(1px, 1em)"},
		{"calc(1em - 1vw)", "subtract(1em, 1vw)"},
		{"calc(1px + 50%)", "add(1px, 50%)"},
		{"calc((1px + 1em) * 2)", "multiply(add(1px, 1em), 2)"},
		// A division is a multiplication by the inverse; the inverse of a
		// non-zero number is a number.
		{"calc((1px + 1em) / 4)", "multiply(add(1px, 1em), 0.25)"},
		{"calc((1px + 1em) / sign(1em))", "multiply(add(1px, 1em), invert(sign(1em)))"},
		{"calc(1 / sign(1em))", "invert(sign(1em))"},
		{"calc(2 / sign(1em))", "multiply(2, invert(sign(1em)))"},
		// A nested calc() and parentheses are their expression.
		{"calc(calc(1px + 1em))", "add(1px, 1em)"},
		{"calc(((1em)))", "1em"},
		// Comparison and sign-related functions; one operand is itself.
		{"min(1px, 1em)", "min(1px, 1em)"},
		{"max(1px, 1em, 1vw)", "max(1px, 1em, 1vw)"},
		{"min(1em)", "1em"},
		{"clamp(1px, 1em, 10px)", "clamp(1px, 1em, 10px)"},
		{"abs(1em - 20px)", "abs(subtract(1em, 20px))"},
		{"sign(1em - 20px)", "sign(subtract(1em, 20px))"},
		{"calc(1px * sign(1em))", "multiply(1px, sign(1em))"},
	}
	for _, c := range cases {
		value := consumeMathFunctionForTest(c.input, true)
		if value == nil {
			t.Errorf("%s: no value, want %s", c.input, c.want)
			continue
		}
		if got := shape(value.expression); got != c.want {
			t.Errorf("%s: %s, want %s", c.input, got, c.want)
		}
	}

	// An expression is at most kMaxExpressionDepth deep, nested or flat.
	nested := func(depth int) string {
		return "calc(" + strings.Repeat("(", depth) + "1em" + strings.Repeat(")", depth) + ")"
	}
	flat := func(operations int) string {
		return "calc(1em" + strings.Repeat(" + 1vw - 1em", operations/2) + ")"
	}
	for _, c := range []struct {
		name, input string
		ok          bool
	}{
		{"nested, at the limit", nested(kMaxExpressionDepth - 1), true},
		{"nested, over the limit", nested(kMaxExpressionDepth), false},
		{"flat, at the limit", flat(kMaxExpressionDepth - 2), true},
		{"flat, over the limit", flat(kMaxExpressionDepth + 2), false},
	} {
		if ok := consumeMathFunctionForTest(c.input, true) != nil; ok != c.ok {
			t.Errorf("%s: ok %v, want %v", c.name, ok, c.ok)
		}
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
		// A relative length keeps an infinity.
		{length, "calc(infinity * 1em)", true, math.Inf(1)},
		{length, "calc(-infinity * 1vw)", true, math.Inf(-1)},
		{length, "calc(NaN * 1em)", true, 0},
		{length, "calc(1em / 0)", true, math.Inf(1)},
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
