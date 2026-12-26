package css

import "testing"

// TestUserAgentSVGOverflow checks svg.css's overflow rules
// (core/css/svg.css:48-54 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// svg:not(:root), symbol, image, marker, pattern and foreignObject get
// overflow: hidden, and svg:not(:root) overflow-clip-margin: content-box,
// unless the author sets them (LOU-878).
func TestUserAgentSVGOverflow(t *testing.T) {
	styles := cascadeHTML(t, `<style>#auth { overflow: visible }</style>
	<div><svg id="s"><symbol id="sym"/><image id="img"/><marker id="mk"/>
	<pattern id="pt"/><foreignObject id="fo"/><rect id="r"/>
	<svg id="nested"/></svg><svg id="auth"/></div>`, nil)
	for _, tt := range []struct{ id, overflow, clipMargin string }{
		{"s", "hidden", "content-box"},
		{"nested", "hidden", "content-box"},
		{"sym", "hidden", ""},
		{"img", "hidden", ""},
		{"mk", "hidden", ""},
		{"pt", "hidden", ""},
		{"fo", "hidden", ""},
		{"r", "", ""},
		{"auth", "visible", "content-box"},
	} {
		s := styleByID(t, styles, tt.id)
		if got, _ := s.Get("overflow"); got != tt.overflow {
			t.Errorf("#%s overflow = %q, want %q", tt.id, got, tt.overflow)
		}
		if got, _ := s.Get("overflow-clip-margin"); got != tt.clipMargin {
			t.Errorf("#%s overflow-clip-margin = %q, want %q", tt.id, got, tt.clipMargin)
		}
	}
}

// TestUserAgentSVGOverflowAxis checks an author overflow-x on an svg keeps
// the UA overflow: hidden on the other axis.
func TestUserAgentSVGOverflowAxis(t *testing.T) {
	styles := cascadeHTML(t, `<style>svg { overflow-x: visible }</style><svg id="s"></svg>`, nil)
	s := styleByID(t, styles, "s")
	if got := s.GetOverflowY(); got != OverflowHidden {
		t.Errorf("overflow-y = %v, want hidden", got)
	}
}

// The x, y, width and height attributes of a <foreignObject> are the CSS
// properties (SVGForeignObjectElement, core/svg/
// svg_foreign_object_element.cc:33-60 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which a declaration overrides.
func TestSVGForeignObjectGeometryAttributes(t *testing.T) {
	styles := cascadeHTML(t, `<svg><foreignObject id="fo" x="-5" y="10%" width="50" height="20" style="height:30px"></foreignObject></svg>`, nil)
	fo := styleByID(t, styles, "fo")
	for property, want := range map[string]string{"x": "-5px", "y": "10%", "width": "50px", "height": "30px"} {
		if got, _ := fo.Get(property); got != want {
			t.Errorf("%s = %q, want %q", property, got, want)
		}
	}
}

// The display attribute of an SVG element is the CSS property, over the user
// agent's value and below any rule; an invalid value is dropped. An HTML
// element has no such attribute.
func TestSVGDisplayAttribute(t *testing.T) {
	styles := cascadeHTML(t, `<style>.show { display: block }</style><span id="html" display="none"></span>
	<svg><rect id="none" display="none"/><rect id="upper" display=" NONE "/><rect id="rule" display="none" class="show"/>
	<rect id="bogus" display="bogus"/><rect id="important" display="none !important"/>
	<foreignObject id="fo" display="none"></foreignObject><g id="contents" display="contents"/>
	<g display="none"><g id="inherit" display="inherit"/></g></svg>`, nil)
	for id, want := range map[string]DisplayType{
		"html": DisplayInline, "none": DisplayNone, "upper": DisplayNone, "rule": DisplayBlock, "bogus": DisplayInline,
		"important": DisplayInline, "fo": DisplayNone, "contents": DisplayContents, "inherit": DisplayNone,
	} {
		if got := styleByID(t, styles, id).GetDisplay(); got != want {
			t.Errorf("#%s: display = %v, want %v", id, got, want)
		}
	}
}
