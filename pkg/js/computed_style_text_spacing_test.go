package js

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// getComputedStyle reads a fixed zero letter-spacing as normal and a fixed
// zero word-spacing as 0px, unset ones included
// (LetterSpacing::CSSValueFromComputedStyleInternal, core/css/properties/
// longhands/longhands_custom.cc:6524-6537 @
// feb46ee808abee961e9321277b70b55697d3f8ad, and WordSpacing's, :12900-12910).
func TestComputedStyle_TextSpacing(t *testing.T) {
	n := &html.Node{}
	styles := map[*html.Node]*css.Style{}
	c := &computedStyleAccessor{node: n, ctx: &domContext{layoutStyles: styles}}
	for _, tc := range []struct{ declared, letter, word string }{
		{"", "normal", "0px"},
		{"normal", "normal", "0px"},
		{"0", "normal", "0px"},
		{"0px", "normal", "0px"},
		{"3px", "3px", "3px"},
		{"10%", "10%", "10%"},
		{"0%", "0%", "0%"},
	} {
		s := css.NewStyle()
		if tc.declared != "" {
			s.Set("letter-spacing", tc.declared)
			s.Set("word-spacing", tc.declared)
		}
		styles[n] = s
		if got := c.resolve("letter-spacing"); got != tc.letter {
			t.Errorf("letter-spacing %q resolved to %q, want %q", tc.declared, got, tc.letter)
		}
		if got := c.resolve("word-spacing"); got != tc.word {
			t.Errorf("word-spacing %q resolved to %q, want %q", tc.declared, got, tc.word)
		}
	}
}
