package css

import (
	"slices"
	"testing"
)

// A text-shadow list splits at its top-level commas only, and each shadow
// is one ParseSingleShadow (css_parsing_utils::ConsumeShadow,
// core/css/properties/css_parsing_utils.cc:5979-6052 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a color function keeps its
// commas, whichever syntax it uses, an omitted color is currentcolor, and
// any CSS whitespace separates a shadow's components.
func TestGetTextShadow_List(t *testing.T) {
	red := Color{R: 255, A: 1}
	blue := Color{B: 255, A: 1}
	halfGreen := Color{G: 128, A: 0.5}
	for _, tc := range []struct {
		value string
		want  []TextShadow
	}{
		{"0 0 rgba(0, 128, 0, 0.5), 1px 2px blue", []TextShadow{{Color: halfGreen}, {OffsetX: 1, OffsetY: 2, Color: blue}}},
		{"rgba(0, 128, 0, 0.5) 3px 4px 5px", []TextShadow{{OffsetX: 3, OffsetY: 4, Blur: 5, Color: halfGreen}}},
		{"3px 4px rgb(0 128 0 / 0.5)", []TextShadow{{OffsetX: 3, OffsetY: 4, Color: halfGreen}}},
		{"1px 2px", []TextShadow{{OffsetX: 1, OffsetY: 2, Color: red}}},
		{"1px\n2px\rblue,\n3px\f4px", []TextShadow{{OffsetX: 1, OffsetY: 2, Color: blue}, {OffsetX: 3, OffsetY: 4, Color: red}}},
		{"1px 2px currentcolor, 3px 4px blue", []TextShadow{{OffsetX: 1, OffsetY: 2, Color: red}, {OffsetX: 3, OffsetY: 4, Color: blue}}},
	} {
		s := ahemStyle20()
		s.Set("color", "red")
		s.Set("text-shadow", tc.value)
		if got := s.GetTextShadow(); !slices.Equal(got, tc.want) {
			t.Errorf("text-shadow %q = %+v, want %+v", tc.value, got, tc.want)
		}
	}
}

// text-shadow takes no inset keyword and no spread length
// (AllowInsetAndSpread::kForbid, css_parsing_utils.cc:6002-6033, same SHA),
// needs both offsets, and its blur is not negative. `none` stands alone.
func TestGetTextShadow_InvalidShadow(t *testing.T) {
	for _, value := range []string{"1px 2px inset", "1px 2px 3px 4px", "1px blue", "1px 2px -3px", "none, 1px 2px"} {
		s := ahemStyle20()
		s.Set("text-shadow", value)
		if got := s.GetTextShadow(); len(got) != 0 {
			t.Errorf("text-shadow %q = %+v, want no shadow", value, got)
		}
	}
}
