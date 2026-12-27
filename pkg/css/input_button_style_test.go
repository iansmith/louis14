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
		{`style="line-height:60px;appearance:initial"`, "line-height", "60px"},
		{`style="line-height:60px;appearance:unset"`, "line-height", "60px"},
		{`style="line-height:60px;appearance:button"`, "line-height", "60px"},
		{`style="line-height:60px;-webkit-appearance:button"`, "line-height", "60px"},
		{`style="line-height:60px;border-radius:3px;border-radius:revert"`, "line-height", "normal"},
		{`style="line-height:60px;border-top-color:red;border-color:revert"`, "line-height", "normal"},
		{`style="line-height:60px;border-color:red;border-top-color:revert"`, "line-height", "60px"},
		{`style="line-height:60px;appearance:textfield"`, "line-height", "normal"},
		{`style="line-height:60px;appearance:revert"`, "line-height", "normal"},
		{`style="line-height:60px;-webkit-border-radius:3px"`, "line-height", "60px"},
		{`style="line-height:60px;-webkit-background-size:3px"`, "line-height", "60px"},
		{`style="line-height:60px;-webkit-border-image:none"`, "line-height", "normal"},
		{`style="line-height:60px;background-color:red;background:revert"`, "line-height", "normal"},
		{`style="line-height:60px;border-color:red;border:revert"`, "line-height", "normal"},
		{`style="line-height:60px;border-radius:3px;border:revert"`, "line-height", "60px"},
		{`style="display:inline"`, "display", "inline-block"},
		{`style="display:inline;appearance:none"`, "display", "inline"},
		{`style="appearance:none;display:inline;appearance:revert"`, "display", "inline-block"},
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
			checkInputComputedStyle(t, kind, tc.attributes, tc.property, tc.want)
		}
	}
}

// checkInputComputedStyle compares the computed value of a property of an
// <input> of the given type and attributes with Chrome 159's.
func checkInputComputedStyle(t *testing.T, kind, attributes, property, want string) {
	t.Helper()
	t.Run(kind+" "+attributes+" "+property, func(t *testing.T) {
		styles := cascadeHTML(t, `<!DOCTYPE html><input type=`+kind+` id=b `+attributes+`>`, nil)
		if got, _ := styleByID(t, styles, "b").Get(property); got != want {
			t.Errorf("%s = %q, Chrome 159 has %q", property, got, want)
		}
	})
}

// A button takes no text style from its parent: html.css gives every form
// control its own (core/html/resources/html.css:424-440 and, for the color and
// the cursor of buttons, :896-908 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// The family stays the inherited one here.
func TestButtonTextStyleIsItsOwn(t *testing.T) {
	const page = `<!DOCTYPE html><style>
	#parent { font: 20px/60px Ahem; color: red; letter-spacing: 10px; word-spacing: 5px;
	  text-transform: uppercase; text-indent: 50px; text-shadow: 1px 1px red; font-variant-caps: small-caps;
	  font-stretch: condensed; font-kerning: none; font-feature-settings: "liga" 0;
	  font-variation-settings: "wght" 500; font-size-adjust: 0.5; font-variant-ligatures: none;
	  font-variant-numeric: ordinal; font-optical-sizing: none; cursor: help; tab-size: 3 }
	</style><div id=parent>`
	want := map[string]string{
		"line-height": "normal", "color": "buttontext", "letter-spacing": "normal", "word-spacing": "normal",
		"text-transform": "none", "text-indent": "0px", "text-shadow": "none", "font-variant-caps": "normal",
		"font-stretch": "normal", "font-kerning": "auto", "font-feature-settings": "normal",
		"font-variation-settings": "normal", "font-size-adjust": "none", "font-variant-ligatures": "normal",
		"font-variant-numeric": "normal", "font-optical-sizing": "auto", "cursor": "default", "tab-size": "3",
	}
	for _, button := range []string{
		`<input type=button id=b value=abc>`,
		`<input type=submit id=b value=abc style="border:1px solid">`,
		`<input type=reset id=b value=abc style="appearance:none">`,
		`<button id=b>abc</button>`,
	} {
		t.Run(button, func(t *testing.T) {
			style := styleByID(t, cascadeHTML(t, page+button+`</div>`, nil), "b")
			for property, value := range want {
				if got, _ := style.Get(property); got != value {
					t.Errorf("%s = %q, want %q", property, got, value)
				}
			}
		})
	}
}
