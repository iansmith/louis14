package css

import "testing"

// The computed style of a text field, as Chrome 159 has it. dir=auto goes by the
// value, but not in a number field (HTMLInputElement::
// IsAutoDirectionalityFormAssociated).
func TestTextFieldComputedStyle(t *testing.T) {
	cases := []struct{ attributes, property, want string }{
		{``, "display", "inline-block"},
		{`style="white-space:nowrap"`, "white-space", "nowrap"},
		{``, "text-align", "start"},
		{``, "cursor", "text"},
		{``, "box-sizing", "content-box"},
		{``, "overflow-x", "clip"},
		{``, "overflow-y", "clip"},
		{``, "overflow-clip-margin", "0px"},
		{``, "line-height", "normal"},
		{``, "font-family", "Arial"},
		{``, "letter-spacing", "normal"},
		{`style="overflow:scroll!important"`, "overflow-x", "clip"},
		{`style="overflow:visible"`, "overflow-y", "clip"},
		{`style="line-height:60px"`, "line-height", "60px"},
		{`style="font-family:serif"`, "font-family", "serif"},
		{`style="display:inline"`, "display", "inline-block"},
		{`style="display:inline;appearance:none"`, "display", "inline"},
		{`style="display:table"`, "display", "block"},
		{`style="display:table;appearance:none"`, "display", "table"},
		{`style="display:table-row"`, "display", "inline-block"},
		{`style="display:flex"`, "display", "flex"},
		{`style="display:contents"`, "display", "none"},
		{`disabled`, "cursor", "default"},
		{`disabled`, "color", "rgb(84, 84, 84)"},
		{`dir=rtl`, "direction", "rtl"},
		{`dir=auto value="&#x5d0;"`, "direction", "rtl"},
		{`dir=auto value="1 &#x5d0;a"`, "direction", "rtl"},
		{`dir=auto value="a&#x5d0;"`, "direction", "ltr"},
		{`dir=auto value="12"`, "direction", "ltr"},
	}
	for _, kind := range []string{"text", "password", "tel", "email", "url", "foo"} {
		for _, tc := range cases {
			checkInputComputedStyle(t, kind, tc.attributes, tc.property, tc.want)
		}
	}
	checkInputComputedStyle(t, "search", ``, "box-sizing", "border-box")
	checkInputComputedStyle(t, "number", `dir=auto value="&#x5d0;"`, "direction", "ltr")
	checkInputComputedStyle(t, "password", ``, "-webkit-text-security", "disc")
	checkInputComputedStyle(t, "password", `style="-webkit-text-security:none"`, "-webkit-text-security", "disc")
}

// A tel field is left to right unless it has a dir attribute (core/html/
// resources/html.css, input[type="tel" i] @
// feb46ee808abee961e9321277b70b55697d3f8ad); the others inherit.
func TestTextFieldInheritsDirection(t *testing.T) {
	for kind, want := range map[string]string{"text": "rtl", "email": "rtl", "url": "rtl", "tel": "ltr"} {
		styles := cascadeHTML(t, `<!DOCTYPE html><div style="direction:rtl"><input type=`+kind+` id=b></div>`, nil)
		if got, _ := styleByID(t, styles, "b").Get("direction"); got != want {
			t.Errorf("type=%s in a right-to-left block: direction = %q, Chrome 159 has %q", kind, got, want)
		}
	}
}
