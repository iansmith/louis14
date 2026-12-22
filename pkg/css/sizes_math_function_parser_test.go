package css

import (
	"math"
	"testing"
)

// The cases are Blink's (core/css/parser/sizes_math_function_parser_test.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

func TestSizesMathFunctionParser(t *testing.T) {
	values := NewMediaValues(500, 643)
	for _, tc := range []struct {
		input string
		want  float64
		valid bool
	}{
		{"calc(500px + 10em)", 660, true},
		{"calc(500px / 8)", 62.5, true},
		{"calc(500px + 2 * 10em)", 820, true},
		{"calc(500px + 2*10em)", 820, true},
		{"calc(500px + 0.5*10em)", 580, true},
		{"calc(500px + (0.5*10em + 13px))", 593, true},
		{"calc(100vw + (0.5*10em + 13px))", 593, true},
		{"calc(100vh + (0.5*10em + 13px))", 736, true},
		{"calc(100vh + calc(0.5*10em + 13px))", 736, true},
		{"calc(100vh + (50%*10em + 13px))", 0, false},
		{"calc(50em+13px)", 0, false},
		{"calc(50em-13px)", 0, false},
		{"calc(500px + 10)", 0, false},
		{"calc(500 + 10)", 0, false},
		{"calc(500px + 10s)", 0, false},
		{"calc(500px + 1cm)", 537.795276, true},
		{"calc(500px - 10s)", 0, false},
		{"calc(500px - 1cm)", 462.204724, true},
		{"calc(500px - 1vw)", 495, true},
		{"calc(50px*10)", 500, true},
		{"calc(50px*10px)", 0, false},
		{"calc(50px/10px)", 0, false},
		{"calc(500px/10)", 50, true},
		{"calc(500/10)", 0, false},
		{"calc(500px/0.5)", 1000, true},
		{"calc(500px/.5)", 1000, true},
		{"calc(500/0)", 0, false},
		{"calc(-500px/10)", 0, true},
		{"calc(((4) * ((10px))))", 40, true},
		{"calc(50px / (10 + 10))", 2.5, true},
		{"calc(50px / (10 * 10))", 0.5, true},
		{"calc(50px / (10 / 10))", 50, true},
		{"calc(200px*)", 0, false},
		{"calc(+ +200px)", 0, false},
		{"calc()", 0, false},
		{"calc(100px + + +100px)", 0, false},
		{"calc(200px 200px)", 0, false},
		{"calc(100px * * 2)", 0, false},
		{"calc(100px @ 2)", 0, false},
		{"calc(1 flim 2)", 0, false},
		{"calc(1 flim (2))", 0, false},
		{"calc((100vw - 2 * 40px - 2 * 30px) / 3)", 120, true},
		{"calc((100vw - 40px - 60px - 40px) / 3)", 120, true},
		{"calc((50vw + 40px + 30px + 40px) / 3)", 120, true},
		{"calc((100vw - 2 / 2 * 40px - 2 * 30px) / 4)", 100, true},
		{"calc((100vw - 2 * 2 / 2 * 40px - 2 * 30px) / 3)", 120, true},
		{"calc((100vw - 2 * 2 * 20px - 2 * 30px) / 3)", 120, true},
		{"calc((100vw - 320px / 2 / 2 - 2 * 30px) / 3)", 120, true},
		{"min()", 0, false},
		{"min(100px)", 100, true},
		{"min(200px, 100px, 300px, 40px, 1000px)", 40, true},
		{"min( 100px , 200px )", 100, true},
		{"min(100, 200, 300)", 0, false},
		{"min(100, 200px, 300px)", 0, false},
		{"min(100px 200px)", 0, false},
		{"min(100px, , 200px)", 0, false},
		{"min(100px, 200px,)", 0, false},
		{"min(, 100px, 200px)", 0, false},
		{"max()", 0, false},
		{"max(100px)", 100, true},
		{"max(200px, 100px, 300px, 40px, 1000px)", 1000, true},
		{"max( 100px , 200px )", 200, true},
		{"max(100, 200, 300)", 0, false},
		{"max(100, 200px, 300px)", 0, false},
		{"max(100px 200px)", 0, false},
		{"max(100px, , 200px)", 0, false},
		{"max(100px, 200px,)", 0, false},
		{"max(, 100px, 200px)", 0, false},
		{"calc(min(100px, 200px) + max(300px, 400px))", 500, true},
		{"calc(max(300px, 400px) - min(100px, 200px))", 300, true},
		{"calc(min(100px, 200px) * max(3, 4, 5))", 500, true},
		{"calc(min(100px, 200px) / max(3, 4, 5))", 20, true},
		{"max(10px, min(20px, 1em))", 16, true},
		{"min(20px, max(10px, 1em))", 16, true},
		{"clamp(10px, 20px, 30px)", 20, true},
		{"clamp(10px, 5px, 30px)", 10, true},
		{"clamp(10px, 35px, 30px)", 30, true},
		{"clamp(30px, 20px, 10px)", 30, true},
		{"clamp(10px, 20px, clamp(20px, 30px, 40px))", 20, true},
		{"clamp()", 0, false},
		{"clamp( )", 0, false},
		{"clamp(,)", 0, false},
		{"clamp(1px, )", 0, false},
		{"clamp(, 1px)", 0, false},
		{"clamp(1px, 1px)", 0, false},
		{"clamp(1px, , 1px)", 0, false},
		{"clamp(, 1px, 1px)", 0, false},
		{"clamp(1px, 1px, )", 0, false},
		{"clamp(1px, 1px, 1px, )", 0, false},
		{"clamp(1px 1px 1px)", 0, false},
		{"calc(1px + 2px) )", 0, false},
	} {
		stream := NewCSSParserTokenStream(tc.input)
		got, ok := parseSizesMathFunction(stream, values)
		valid := ok && stream.AtEnd()
		if valid != tc.valid || valid && math.Abs(float64(got)-tc.want) > 1e-4 {
			t.Errorf("%q = %v, valid %v; want %v, valid %v", tc.input, got, valid, tc.want, tc.valid)
		}
	}
}

// The stream keeps what follows the function, and all of it on failure.
func TestSizesMathFunctionParserStreamPosition(t *testing.T) {
	for input, want := range map[string]string{
		"calc(1px)    ":               "",
		"calc(1px @)":                 "calc(1px @)",
		"calc(1px) , more stuff":      ", more stuff",
		"calc(1px) ! trailing tokens": "! trailing tokens",
		"var(--a) 1px":                "var(--a) 1px",
	} {
		stream := NewCSSParserTokenStream(input)
		parseSizesMathFunction(stream, NewMediaValues(500, 643))
		if got := input[stream.LookAheadOffset():]; got != want {
			t.Errorf("%q: %q left, want %q", input, got, want)
		}
	}
}
