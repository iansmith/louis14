package css

import "testing"

func TestDeclarationOrderMatters(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"white-space", "text-wrap", true},
		{"white-space", "text-wrap-style", false},
		{"overflow", "overflow-y", true},
		{"all", "margin", true},
		{"all", "direction", false},
		{"all", "--a", false},
		{"--a", "--A", false},
		// A logical longhand and any physical one of its group, on any side or
		// axis; not two of one mapping logic.
		{"margin-block-start", "margin-left", true},
		{"block-size", "height", true},
		{"min-block-size", "min-width", true},
		{"inset-block-end", "left", true},
		{"border-block-start-width", "border-right-width", true},
		{"margin-block-start", "padding-left", false},
		{"border-block-start-width", "border-right-color", false},
		{"block-size", "min-height", false},
		{"margin-block-start", "margin-inline-start", false},
		{"margin-top", "margin-left", false},
	} {
		if got := DeclarationOrderMatters(tc.a, tc.b); got != tc.want {
			t.Errorf("DeclarationOrderMatters(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
		if got := DeclarationOrderMatters(tc.b, tc.a); got != tc.want {
			t.Errorf("DeclarationOrderMatters(%q, %q) = %v, want %v", tc.b, tc.a, got, tc.want)
		}
	}
}
