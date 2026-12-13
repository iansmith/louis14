package css

import (
	"testing"

	"louis14/pkg/html"
)

// ::scroll-button(<arg>) and ::scroll-marker-group are pseudo-elements: a
// rule naming one is not a rule for the element itself. The button's
// argument is `*` or a direction keyword, and anything else makes the
// selector invalid (CSSSelectorParser::ConsumePseudo, kPseudoScrollButton,
// core/css/parser/css_selector_parser.cc:2014-2030, and
// IsScrollButtonDirectionKeyword, :114-128 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestParseSelector_ScrollPseudoElements(t *testing.T) {
	for sel, want := range map[string]string{
		"div::scroll-marker-group":       "scroll-marker-group",
		"div::scroll-button(up)":         "scroll-button(up)",
		"div::scroll-button( * )":        "scroll-button(*)",
		"div::scroll-button(Inline-End)": "scroll-button(inline-end)",
	} {
		if got := ParseSelector(sel).PseudoElement; got != want {
			t.Errorf("ParseSelector(%q).PseudoElement = %q, want %q", sel, got, want)
		}
		if !isValidSelector(sel) {
			t.Errorf("isValidSelector(%q) = false, want true", sel)
		}
	}
	for _, sel := range []string{
		"div::scroll-button()",
		"div::scroll-button(sideways)",
		"div::scroll-button(up down)",
		`div::scroll-button("up")`,
	} {
		if isValidSelector(sel) {
			t.Errorf("isValidSelector(%q) = true, want false", sel)
		}
	}
}

// A ::scroll-button() rule applies to the button its argument names: `*` to
// all four, a logical keyword to that one, and a physical keyword to the
// button on that side in the originating element's writing direction
// (ScrollButtonPseudoElement::PseudoIdFromScrollButtonArgument,
// core/dom/scroll_button_pseudo_element.cc:29-80 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestComputePseudoElementStyle_ScrollButton(t *testing.T) {
	sheet, err := ParseStylesheet(`
		div::scroll-button(*) { content: "x" }
		div::scroll-button(up) { color: rgb(1, 0, 0) }
		div::scroll-button(right) { color: rgb(2, 0, 0) }
		div::scroll-button(block-end) { color: rgb(3, 0, 0) }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	for _, tc := range []struct {
		writingMode, direction string
		want                   map[string]string // button → color; buttontext is the UA style's
	}{
		{"horizontal-tb", "ltr", map[string]string{
			"scroll-button-block-start": "rgb(1, 0, 0)", "scroll-button-inline-end": "rgb(2, 0, 0)",
			"scroll-button-block-end": "rgb(3, 0, 0)", "scroll-button-inline-start": "buttontext",
		}},
		{"horizontal-tb", "rtl", map[string]string{
			"scroll-button-block-start": "rgb(1, 0, 0)", "scroll-button-inline-start": "rgb(2, 0, 0)",
			"scroll-button-block-end": "rgb(3, 0, 0)", "scroll-button-inline-end": "buttontext",
		}},
		{"vertical-rl", "ltr", map[string]string{
			"scroll-button-inline-start": "rgb(1, 0, 0)", "scroll-button-block-start": "rgb(2, 0, 0)",
			"scroll-button-block-end": "rgb(3, 0, 0)", "scroll-button-inline-end": "buttontext",
		}},
	} {
		originating := NewStyle()
		originating.Set("writing-mode", tc.writingMode)
		originating.Set("direction", tc.direction)
		for button, wantColor := range tc.want {
			style := ComputePseudoElementStyle(div, button, []*Stylesheet{sheet}, 800, 600, originating)
			if content, _ := style.Get("content"); content != `"x"` {
				t.Errorf("%s %s ::%s: content = %q, want the ::scroll-button(*) rule's", tc.writingMode, tc.direction, button, content)
			}
			if color, _ := style.Get("color"); color != wantColor {
				t.Errorf("%s %s ::%s: color = %q, want %q", tc.writingMode, tc.direction, button, color, wantColor)
			}
		}
	}
}

// `section ::scroll-button(*)`, with a descendant combinator before the
// pseudo-element, styles the buttons of the section's descendants.
func TestComputePseudoElementStyle_ScrollButtonOfDescendants(t *testing.T) {
	sheet, err := ParseStylesheet(`section ::scroll-button(*) { content: "x" }`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	section := &html.Node{Type: html.ElementNode, TagName: "section"}
	div := &html.Node{Type: html.ElementNode, TagName: "div", Parent: section}
	section.Children = []*html.Node{div}
	for node, want := range map[*html.Node]string{div: `"x"`, section: ""} {
		style := ComputePseudoElementStyle(node, "scroll-button-block-end", []*Stylesheet{sheet}, 800, 600, NewStyle())
		if content, _ := style.Get("content"); content != want {
			t.Errorf("<%s>::scroll-button(block-end): content = %q, want %q", node.TagName, content, want)
		}
	}
}

// scroll-marker-group takes none, before or after; another value is not a
// declaration, and leaves an earlier one standing
// (core/css/css_properties.json5:5469-5482 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestScrollMarkerGroupDeclarationIsValidated(t *testing.T) {
	sheet, err := ParseStylesheet(`div { scroll-marker-group: after; scroll-marker-group: bogus; scroll-marker-group: before after }`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	if len(sheet.Rules) != 1 {
		t.Fatalf("got %d rules, want 1", len(sheet.Rules))
	}
	if got := sheet.Rules[0].Declarations["scroll-marker-group"]; got != "after" {
		t.Errorf("scroll-marker-group = %q, want the valid declaration's after", got)
	}
}
