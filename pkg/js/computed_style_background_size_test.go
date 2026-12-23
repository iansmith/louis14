package js

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// getComputedStyle serializes each background-size item from its computed
// FillSize: lengths in px, an auto height dropped, keywords in lower case
// (ComputedStyleUtils::ValueForFillSize, core/css/properties/
// computed_style_utils.cc:256 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestComputedStyle_BackgroundSize(t *testing.T) {
	n := &html.Node{}
	styles := map[*html.Node]*css.Style{}
	c := &computedStyleAccessor{node: n, ctx: &domContext{layoutStyles: styles}}
	for _, tc := range []struct{ declared, want string }{
		{"", "auto"},
		{"auto", "auto"},
		{"auto auto", "auto"},
		{"COVER", "cover"},
		{"contain", "contain"},
		{"10px auto", "10px"},
		{"0.0 +0", "0px 0px"},
		{"auto 4%", "auto 4%"},
		{"10px 10px", "10px 10px"},
		{"0% 0px", "0% 0px"},
		{"1em 2em", "40px 80px"},
		{"calc(10px + 0.5em) auto", "30px"},
		{"calc(10px - 0.5em) auto", "0px"},
		{"max(1em, 5px) min(3px, 4px)", "40px 3px"},
		{"2% 3%, contain", "2% 3%, contain"},
		{"1em, auto 1em", "40px, auto 40px"},
	} {
		s := css.NewStyle()
		s.Set("font-size", "40px")
		if tc.declared != "" {
			s.Set("background-size", tc.declared)
		}
		styles[n] = s
		if got := c.resolve("background-size"); got != tc.want {
			t.Errorf("background-size %q resolved to %q, want %q", tc.declared, got, tc.want)
		}
	}
}
