package css

import "testing"

// The computed style of an input button, as Chrome 159 has it: the theme's
// look has a normal line height (LayoutTheme::AdjustPushButtonStyle,
// core/layout/layout_theme.cc:566-568 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and is an inline-block or a block
// (LayoutTheme::AdjustStyle, :293-350); dir=auto goes by the value
// (BaseButtonInputType::IsAutoDirectionalityFormAssociated).
func TestInputButtonComputedStyle(t *testing.T) {
	cases := []struct{ attributes, property, want string }{
		{``, "display", "inline-block"},
		{``, "white-space", "pre"},
		{``, "text-align", "center"},
		{``, "user-select", "none"},
		{``, "box-sizing", "border-box"},
		{``, "overflow-x", "clip"},
		{``, "overflow-y", "clip"},
		{``, "overflow-clip-margin", "0px"},
		{`style="overflow:scroll!important"`, "overflow-x", "clip"},
		{`style="line-height:60px"`, "line-height", "normal"},
		{`style="line-height:60px;background-repeat:no-repeat"`, "line-height", "normal"},
		{`style="line-height:60px;border-color:red"`, "line-height", "60px"},
		{`style="line-height:60px;appearance:none"`, "line-height", "60px"},
		{`style="display:inline"`, "display", "inline-block"},
		{`style="display:inline;appearance:none"`, "display", "inline"},
		{`style="display:table"`, "display", "block"},
		{`style="display:table-row"`, "display", "inline-block"},
		{`style="display:flex"`, "display", "flex"},
		{`dir=auto value="&#x5d0;"`, "direction", "rtl"},
		{`dir=auto value="1 &#x5d0;a"`, "direction", "rtl"},
		{`dir=auto value="a&#x5d0;"`, "direction", "ltr"},
		{`dir=auto value="12"`, "direction", "ltr"},
		{`dir=auto`, "direction", "ltr"},
	}
	for _, kind := range []string{"button", "submit", "reset"} {
		for _, tc := range cases {
			t.Run(kind+" "+tc.attributes+" "+tc.property, func(t *testing.T) {
				styles := cascadeHTML(t, `<!DOCTYPE html><input type=`+kind+` id=b `+tc.attributes+`>`, nil)
				if got, _ := styleByID(t, styles, "b").Get(tc.property); got != tc.want {
					t.Errorf("%s = %q, Chrome 159 has %q", tc.property, got, tc.want)
				}
			})
		}
	}
}
