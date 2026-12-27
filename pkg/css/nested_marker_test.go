package css

import (
	"testing"

	"louis14/pkg/html"
)

// LOU-1136: `::before::marker` and `::after::marker` select the marker of a
// pseudo-element list item. Blink accepts ::marker, and no other
// pseudo-element, after ::before or ::after
// (IsSimpleSelectorValidAfterPseudoElement,
// core/css/parser/css_selector_parser.cc:1239-1254 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestParseSelector_NestedMarker(t *testing.T) {
	cases := []struct {
		selector, pseudo string
	}{
		{"div::before::marker", "before::marker"},
		{"div::after::marker", "after::marker"},
		{"div:before::marker", "before::marker"},
		{"div:after::marker", "after::marker"},
		{"::before::marker", "before::marker"},
		{".a ::after::marker", descendantPseudoElementPrefix + "after::marker"},
		{"div::column::scroll-marker", "column::scroll-marker"},
		{"div::before::column", "before::column"},
		{"div::column::before", "column::before"},
		{"div::before", "before"},
		{"div::marker", "marker"},
	}
	// Every case's selector, less its pseudo-elements, matches this element.
	div := &html.Node{Type: html.ElementNode, TagName: "div", Attributes: map[string]string{"class": "a"}}
	for _, c := range cases {
		sel := ParseSelector(c.selector)
		if sel.PseudoElement != c.pseudo {
			t.Errorf("ParseSelector(%q).PseudoElement = %q, want %q", c.selector, sel.PseudoElement, c.pseudo)
		}
		if !MatchesSelector(div, sel) {
			t.Errorf("ParseSelector(%q) does not match <div class=a>", c.selector)
		}
	}
}

// The nested marker's rules apply to it alone, through the ::marker property
// filter, and its style inherits from the pseudo-element list item's.
func TestComputePseudoElementStyle_NestedMarker(t *testing.T) {
	sheets := []*Stylesheet{mustParseSheet(t, `
div::before { content: "before"; color: green; }
div::marker { content: "element"; }
div::before::marker { content: "nested"; width: 100px; }
`, nil)}
	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	divStyle := NewStyle()

	before := ComputePseudoElementStyle(div, "before", sheets, 800, 600, divStyle)
	if got, _ := before.Get("content"); got != `"before"` {
		t.Errorf("::before content = %q, want %q", got, `"before"`)
	}
	if got, _ := ComputePseudoElementStyle(div, "marker", sheets, 800, 600, divStyle).Get("content"); got != `"element"` {
		t.Errorf("::marker content = %q, want %q", got, `"element"`)
	}

	nested, _ := NestedMarkerPseudoElement("before")
	if !HasPseudoElementRules(div, nested, sheets, 800, 600) {
		t.Fatalf("HasPseudoElementRules(%q) = false", nested)
	}
	if afterMarker, _ := NestedMarkerPseudoElement("after"); HasPseudoElementRules(div, afterMarker, sheets, 800, 600) {
		t.Errorf("::after::marker has rules, want none")
	}
	marker := ComputePseudoElementStyle(div, nested, sheets, 800, 600, before)
	if got, _ := marker.Get("content"); got != `"nested"` {
		t.Errorf("::before::marker content = %q, want %q", got, `"nested"`)
	}
	if got, ok := marker.Get("width"); ok {
		t.Errorf("::before::marker width = %q, want it filtered out", got)
	}
	if got, _ := marker.Get("color"); got != "green" {
		t.Errorf("::before::marker color = %q, want green inherited from ::before", got)
	}
}
