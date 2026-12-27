package css

import "testing"

// LOU-1555: the computed style of <hr>. Every expected value below was
// measured in Chrome 159 on the same markup.

// targetStyle cascades body and returns the style of its #t.
func targetStyle(t *testing.T, body string) *Style {
	t.Helper()
	return styleByID(t, cascadeHTML(t, `<!DOCTYPE html><body>`+body, nil), "t")
}

// ownColor returns the colour of s's property, and false if it names none of
// its own: unset, transparent or currentcolor.
func ownColor(t *testing.T, s *Style, property string) (Color, bool) {
	t.Helper()
	value, ok := s.Get(property)
	if !ok || value == "transparent" || value == "currentcolor" {
		return Color{}, false
	}
	c, ok := ParseColor(value)
	if !ok {
		t.Fatalf("%s = %q is no colour", property, value)
	}
	return c, true
}

// gray is the colour the user-agent sheet gives an hr.
var gray = Color{R: 128, G: 128, B: 128, A: 1}

// allSides is the border styles of a box with style on every side.
func allSides(style BorderStyle) BorderStyleEdge {
	return BorderStyleEdge{style, style, style, style}
}

// The user-agent rule (core/html/resources/html.css:129-139 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestHRElement_UserAgentStyle(t *testing.T) {
	style := targetStyle(t, `<hr id=t>`)
	if got := style.GetBorderStyle(); got != allSides("inset") {
		t.Errorf("border styles = %+v, want inset", got)
	}
	if c := style.GetColor(); c != gray {
		t.Errorf("color = %v, want gray", c)
	}
	if x, y := style.GetOverflowX(), style.GetOverflowY(); x != OverflowHidden || y != OverflowHidden {
		t.Errorf("overflow = %v %v, want hidden", x, y)
	}
	if display := style.GetDisplay(); display != DisplayBlock {
		t.Errorf("display = %v, want block", display)
	}
}

// The color and noshade attributes make the line solid and fill it
// (HTMLHRElement::CollectStyleForPresentationAttribute,
// core/html/html_hr_element.cc:72-106 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The colour follows the legacy
// rules (HTMLElement::ParseColorWithLegacyRules,
// core/html/html_element.cc:4229-4258, same SHA) and is not the element's
// color.
func TestHRElement_ColorAndNoShade(t *testing.T) {
	// A nil colour is no colour of its own: the borders are the element's
	// gray and the background is transparent.
	rgb := func(r, g, b uint8) *Color { return &Color{R: r, G: g, B: b, A: 1} }
	for _, tc := range []struct {
		name, attributes   string
		border, background *Color
	}{
		{"named", `color=red`, rgb(255, 0, 0), rgb(255, 0, 0)},
		{"six digits without a hash", `color="ff0000"`, rgb(255, 0, 0), rgb(255, 0, 0)},
		{"three digits", `color="#0f0"`, rgb(0, 255, 0), rgb(0, 255, 0)},
		{"spaces and case", `color="  GreEn "`, rgb(0, 128, 0), rgb(0, 128, 0)},
		{"legacy word", `color="chucknorris"`, rgb(192, 0, 0), rgb(192, 0, 0)},
		{"legacy short", `color="#12"`, rgb(1, 2, 0), rgb(1, 2, 0)},
		{"seven characters that are no hex colour", `color="#12345z"`, rgb(18, 52, 80), rgb(18, 52, 80)},
		{"four characters that are no hex colour", `color="#12z"`, rgb(1, 2, 0), rgb(1, 2, 0)},
		{"function syntax is not parsed", `color="rgb(1,2,3)"`, rgb(0, 16, 48), rgb(0, 16, 48)},
		{"keyword that is no named colour", `color="currentcolor"`, rgb(192, 224, 0), rgb(192, 224, 0)},
		{"empty", `color=""`, nil, nil},
		{"transparent", `color="Transparent"`, nil, nil},
		{"noshade", `noshade`, rgb(128, 128, 128), rgb(128, 128, 128)},
		{"noshade with a colour", `noshade color=red`, rgb(255, 0, 0), rgb(255, 0, 0)},
		{"noshade with an empty colour", `noshade color=""`, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			style := targetStyle(t, `<hr id=t `+tc.attributes+`>`)
			if got := style.GetBorderStyle(); got != allSides("solid") {
				t.Errorf("border styles = %+v, want solid", got)
			}
			check := func(property string, want *Color) {
				t.Helper()
				got, ok := ownColor(t, style, property)
				switch {
				case want == nil && ok:
					t.Errorf("%s = %v, want none", property, got)
				case want != nil && (!ok || got.R != want.R || got.G != want.G || got.B != want.B):
					t.Errorf("%s = %v (%v), want %v", property, got, ok, *want)
				}
			}
			for _, side := range physicalSides {
				check("border-"+side+"-color", tc.border)
			}
			check("background-color", tc.background)
			if c := style.GetColor(); c != gray {
				t.Errorf("color = %v, want gray", c)
			}
		})
	}
}

// Author declarations win over the attributes.
func TestHRElement_AuthorOverAttributes(t *testing.T) {
	style := targetStyle(t, `<style>hr { border-style: dotted; background-color: blue }</style><hr id=t color=red>`)
	if got := style.GetBorderStyle(); got != allSides("dotted") {
		t.Errorf("border styles = %+v, want dotted", got)
	}
	if c := mustColorProp(t, style, "background-color"); c != (Color{B: 255, A: 1}) {
		t.Errorf("background-color = %v, want blue", c)
	}
}

// A menu list's hr keeps the element's own rule: the rules of html.css:1332-
// 1336 @ feb46ee808abee961e9321277b70b55697d3f8ad are for list boxes.
func TestHRElement_InMenuList(t *testing.T) {
	style := targetStyle(t, `<select><option>a</option><hr id=t></select>`)
	if got := style.GetBorderStyle(); got != allSides("inset") {
		t.Errorf("border styles = %+v, want inset", got)
	}
}
