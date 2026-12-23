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
	const two, three = "url(a), url(b)", "url(a), none, url(c)"
	// One item per background layer: the images count the layers, and the
	// size list is repeated or cut to match (FillLayer::CullEmptyLayers and
	// FillUnsetProperties, core/style/fill_layer.cc:356 and :209 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	for _, tc := range []struct{ images, declared, want string }{
		{"", "", "auto"},
		{"", "auto", "auto"},
		{"", "auto auto", "auto"},
		{"", "COVER", "cover"},
		{"", "contain", "contain"},
		{"", "10px auto", "10px"},
		{"", "0.0 +0", "0px 0px"},
		{"", "auto 4%", "auto 4%"},
		{"", "10px 10px", "10px 10px"},
		{"", "0% 0px", "0% 0px"},
		{"", "1em 2em", "40px 80px"},
		{"", "calc(10px + 0.5em) auto", "30px"},
		{"", "calc(10px - 0.5em) auto", "0px"},
		{"", "max(1em, 5px) min(3px, 4px)", "40px 3px"},
		{"", "10px\f20px", "10px 20px"},
		// A non-finite math result still reads as a length.
		{"", "calc(infinity * 1px)", "33554431px"},
		{"", "calc(-infinity * 1px)", "0px"},
		{"", "calc(NaN * 1px)", "0px"},
		{two, "2% 3%, contain", "2% 3%, contain"},
		{two, "1em, auto 1em", "40px, auto 40px"},
		{"", "2% 3%, contain", "2% 3%"},
		{"none", "2% 3%, contain", "2% 3%"},
		{two, "10px", "10px, 10px"},
		{two, "", "auto, auto"},
		{three, "1px, 2px", "1px, 2px, 1px"},
		{two, "1px, 2px, 3px", "1px, 2px"},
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
