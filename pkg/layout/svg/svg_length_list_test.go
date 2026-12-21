package svg

import (
	"math"
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// Every Blink reference in this file is @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and under core/ unless it
// starts with platform/; a bare `:N` is svg/svg_length_list.cc.

// SVGLengthList::SetValueAsString (:39-73): tokens separated by spaces and
// at most one comma; the scan stops, with no error, at an empty token; a
// token that is not a length clears the list.
func TestParseSVGLengthList(t *testing.T) {
	style := css.NewStyle()
	style.Set("font-size", "10px")

	tests := []struct {
		name  string
		value string
		mode  SVGLengthMode
		want  []float64
	}{
		{"empty", "", LengthModeWidth, nil},
		{"one", "10", LengthModeWidth, []float64{10}},
		{"spaces", "10 20  30", LengthModeWidth, []float64{10, 20, 30}},
		{"commas", "10,20 , 30", LengthModeWidth, []float64{10, 20, 30}},
		{"trailing space", "10 20 ", LengthModeWidth, []float64{10, 20}},
		{"trailing comma", "10,", LengthModeWidth, []float64{10}},
		{"signs fractions exponents", "-1.5 +2 .5 1e2", LengthModeWidth, []float64{-1.5, 2, 0.5, 100}},
		{"px", "10px 20PX", LengthModeWidth, []float64{10, 20}},
		{"absolute units", "1in 12pt", LengthModeWidth, []float64{96, 16}},
		{"em of the style", "2em 1e1em", LengthModeWidth, []float64{20, 100}},
		{"percent of width", "50%", LengthModeWidth, []float64{100}},
		{"percent of height", "50%", LengthModeHeight, []float64{50}},
		// A token is any CSS length, a math function included, as long as
		// it holds no space and no comma (:44-45).
		{"math function", "calc(2px*3) calc(50%) calc(1em/2)", LengthModeWidth, []float64{6, 100, 5}},
		{"math function with a comma", "max(1px,2px)", LengthModeWidth, nil},
		// The token is a CSS value (SVGLength::SetValueAsString,
		// svg/svg_length.cc:230-231): unit and function names match in any
		// case, and an "e" starts an exponent only before a digit.
		{"upper-case units", "5EM 2Em 3eM", LengthModeWidth, []float64{50, 20, 30}},
		{"upper-case math function", "CALC(2px*3)", LengthModeWidth, []float64{6}},
		// A literal is clamped to the CSS length range
		// (CSSPrimitiveValue::ClampToCSSLengthRange,
		// css/css_primitive_value.cc:44-66, by SVGLengthContext::
		// ConvertValueToUserUnits, svg/svg_length_context.cc:212-221).
		{"out of range", "1e39 -1e39px", LengthModeWidth, []float64{33554429, -33554430}},
		// A math function's NaN is 0 (CSSMathFunctionValue::
		// ClampToPermittedRange, css/css_math_function_value.cc:80-87) and
		// its infinity the largest float (Length::Fixed,
		// css/css_math_function_value.cc:150-156, and
		// platform/geometry/length.h:152-155).
		{"not a number result", "10 calc(NaN*1px) 30", LengthModeWidth, []float64{10, 0, 30}},
		{"infinite result", "calc(infinity*1px) calc(-infinity*1px)", LengthModeWidth, []float64{math.MaxFloat32, -math.MaxFloat32}},
		// A math function is read by the CSS parser: a sum needs spaces,
		// and nothing may follow the function.
		{"math function sum without spaces", "calc(1px+2px)", LengthModeWidth, nil},
		{"math function then junk", "calc(2px*3)x)", LengthModeWidth, nil},
		{"math function of an angle", "calc(1deg*2)", LengthModeWidth, nil},
		{"math function signed operand", "10 calc(+20px) calc(-5px) 30", LengthModeWidth, []float64{10, 20, -5, 30}},
		{"math function division by zero", "calc(1px/0)", LengthModeWidth, []float64{math.MaxFloat32}},
		{"math function nested", "calc(1px*max(2))", LengthModeWidth, []float64{2}},
		{"math function constant", "calc(e*0px) calc(pi*0)", LengthModeWidth, []float64{0, 0}},
		{"math function then a comment", "calc(1px)/**/", LengthModeWidth, []float64{1}},
		{"math function left open", "5 calc(10px", LengthModeWidth, []float64{5, 10}},
		{"math function of a number", "calc(2*3)", LengthModeWidth, []float64{6}},
		// An infinite percentage is the largest float before it is taken
		// of the viewport dimension (CSSMathExpressionNode::ToCalcValue,
		// css/css_math_expression_node.cc:5258-5273, and
		// CalculationValue::Evaluate,
		// platform/geometry/calculation_value.cc:41-47).
		{"math function infinite percentage", "calc(infinity*1%)", LengthModeHeight, []float64{math.MaxFloat32 / 100 * 100}},
		{"math function percentage of height", "calc(50%*3)", LengthModeHeight, []float64{150}},
		// The first token is scanned from position 0 with nothing skipped,
		// so a leading space or comma gives an empty token and an empty
		// list (:42-48).
		{"leading space", " 10", LengthModeWidth, nil},
		{"leading comma", ",10", LengthModeWidth, nil},
		// The second comma starts an empty token: the scan stops there and
		// keeps what it has.
		{"two commas", "10,,20", LengthModeWidth, []float64{10}},
		// A parse error clears the whole list (:69-71).
		{"not a length", "10 foo 30", LengthModeWidth, nil},
		{"unknown unit", "10 5foo", LengthModeWidth, nil},
		{"number then junk", "10 1.", LengthModeWidth, nil},
		{"semicolon", "10;20", LengthModeWidth, nil},
		{"hexadecimal", "0x10", LengthModeWidth, nil},
		{"not a length unit", "5deg", LengthModeWidth, nil},
		{"resolution units", "5dpi", LengthModeWidth, nil},
		{"resolution unit x", "5dppx", LengthModeWidth, nil},
		{"hexadecimal float", "0x1p4px", LengthModeWidth, nil},
		{"two values in a token", "10px5", LengthModeWidth, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseSVGLengthList(tc.value, tc.mode, testLengthContext, style)
			if !slices.Equal(got, tc.want) {
				t.Errorf("ParseSVGLengthList(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

// A percentage of a viewport dimension of 0 is 0, in a math function too.
func TestParseSVGLengthList_ZeroViewport(t *testing.T) {
	got := ParseSVGLengthList("10 calc(50%/2) 50% 30", LengthModeWidth, NewSVGLengthContext(geometry.SizeF{}), nil)
	if want := []float64{10, 0, 0, 30}; !slices.Equal(got, want) {
		t.Errorf("ParseSVGLengthList = %v, want %v", got, want)
	}
}

// Without a style a font-relative unit takes the initial font size.
func TestParseSVGLengthList_NoStyle(t *testing.T) {
	got := ParseSVGLengthList("10 2em 50%", LengthModeWidth, testLengthContext, nil)
	if want := []float64{10, 32, 100}; !slices.Equal(got, want) {
		t.Errorf("ParseSVGLengthList = %v, want %v", got, want)
	}
}
