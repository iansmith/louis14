package css

import "testing"

// The computed style of an <input type=range>, as Chrome 159 has it: the rules
// of html.css (core/html/resources/html.css:843-859 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the display the theme allows
// a control it draws (LayoutTheme::AdjustStyle, core/layout/
// layout_theme.cc:293-350 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestRangeInputComputedStyle(t *testing.T) {
	cases := []struct{ attributes, property, want string }{
		{``, "display", "inline-block"},
		{``, "appearance", "auto"},
		{``, "box-sizing", "content-box"},
		{``, "margin-top", "2px"},
		{``, "margin-left", "2px"},
		{``, "padding-top", "0px"},
		{``, "padding-left", "0px"},
		{``, "border-top-style", "none"},
		{``, "cursor", "default"},
		{`style="display:inline"`, "display", "inline-block"},
		{`style="display:inline-table"`, "display", "inline-block"},
		{`style="display:table-cell"`, "display", "inline-block"},
		{`style="display:table"`, "display", "block"},
		{`style="display:list-item"`, "display", "block"},
		{`style="display:flex"`, "display", "flex"},
		{`style="display:inline;appearance:none"`, "display", "inline"},
		{`style="display:table;appearance:none"`, "display", "table"},
	}
	for _, tc := range cases {
		checkInputComputedStyle(t, "range", tc.attributes, tc.property, tc.want)
	}
}
