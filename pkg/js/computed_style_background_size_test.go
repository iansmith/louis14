package js

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// getComputedStyle serializes each background-size item from its computed
// FillSize: lengths in px, a width with its auto height, keywords in lower
// case (ComputedStyleUtils::ValueForFillSize, core/css/properties/
// computed_style_utils.cc:266 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// The values are Chrome 159's, but for the digits of the infinite one, which
// it writes 3.35544e+07px.
func TestComputedStyle_BackgroundSize(t *testing.T) {
	n := &html.Node{}
	styles := map[*html.Node]*css.Style{}
	c := &computedStyleAccessor{node: n, ctx: &domContext{layoutStyles: styles}}
	const two, three = "url(a), url(b)", "url(a), none, url(c)"
	// One item per size, whatever the number of images (FillLayer::
	// NextForComputedValue, core/style/fill_layer.cc:221 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	for _, tc := range []struct{ images, declared, want string }{
		{"", "", "auto"},
		{"", "auto", "auto"},
		{"", "auto auto", "auto"},
		{"", "COVER", "cover"},
		{"", "contain", "contain"},
		{"", "10px auto", "10px auto"},
		{"", "0.0 +0", "0px 0px"},
		{"", "auto 4%", "auto 4%"},
		{"", "10px 10px", "10px 10px"},
		{"", "0% 0px", "0% 0px"},
		{"", "1em 2em", "40px 80px"},
		{"", "calc(10px + 0.5em) auto", "30px auto"},
		{"", "calc(10px - 0.5em) auto", "0px auto"},
		{"", "max(1em, 5px) min(3px, 4px)", "40px 3px"},
		{"", "10px\f20px", "10px 20px"},
		// A non-finite math result still reads as a length.
		{"", "calc(infinity * 1px)", "33554431px auto"},
		{"", "calc(-infinity * 1px)", "0px auto"},
		{"", "calc(NaN * 1px)", "0px auto"},
		{two, "2% 3%, contain", "2% 3%, contain"},
		{two, "1em, auto 1em", "40px auto, auto 40px"},
		{"", "2% 3%, contain", "2% 3%, contain"},
		{"none", "2% 3%, contain", "2% 3%, contain"},
		{two, "10px", "10px auto"},
		{two, "", "auto"},
		{three, "1px, 2px", "1px auto, 2px auto"},
		{two, "1px, 2px, 3px", "1px auto, 2px auto, 3px auto"},
	} {
		s := css.NewStyle()
		s.Set("font-size", "40px")
		if tc.images != "" {
			s.Set("background-image", tc.images)
		}
		if tc.declared != "" {
			s.Set("background-size", tc.declared)
		}
		styles[n] = s
		if got := c.resolve("background-size"); got != tc.want {
			t.Errorf("background-image %q, background-size %q resolved to %q, want %q", tc.images, tc.declared, got, tc.want)
		}
	}
}
