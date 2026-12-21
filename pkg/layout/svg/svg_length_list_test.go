package svg

import (
	"slices"
	"testing"

	"louis14/pkg/css"
)

// SVGLengthList::SetValueAsString (core/svg/svg_length_list.cc:39-73 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): tokens separated by spaces
// and at most one comma; the scan stops, with no error, at an empty token;
// a token that is not a length clears the list.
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

// Without a style a font-relative unit takes the initial font size.
func TestParseSVGLengthList_NoStyle(t *testing.T) {
	got := ParseSVGLengthList("10 2em 50%", LengthModeWidth, testLengthContext, nil)
	if want := []float64{10, 32, 100}; !slices.Equal(got, want) {
		t.Errorf("ParseSVGLengthList = %v, want %v", got, want)
	}
}
