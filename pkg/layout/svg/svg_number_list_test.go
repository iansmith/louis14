package svg

import (
	"slices"
	"testing"
)

// SVGNumberList::SetValueAsString (core/svg/svg_number_list.cc:34-60 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): numbers, each with leading
// spaces and trailing spaces and at most one comma; anything that is not a
// number clears the list.
func TestParseSVGNumberList(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  []float64
	}{
		{"empty", "", nil},
		{"one", "45", []float64{45}},
		{"spaces", "10 20  30", []float64{10, 20, 30}},
		{"commas", "10,20 , 30", []float64{10, 20, 30}},
		{"leading and trailing spaces", "  10 20  ", []float64{10, 20}},
		{"signs fractions exponents", "-1.5 +2 .5 1e2", []float64{-1.5, 2, 0.5, 100}},
		{"trailing comma", "10,", []float64{10}},
		{"only spaces", "  ", nil},
		{"leading comma", ",10", nil},
		{"two commas", "10,,20", nil},
		{"not a number", "10 foo 30", nil},
		{"unit", "10deg", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseSVGNumberList(tc.value); !slices.Equal(got, tc.want) {
				t.Errorf("ParseSVGNumberList(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}
