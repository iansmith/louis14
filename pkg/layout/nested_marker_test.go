package layout

// Tests for LOU-1136: the ::marker of a ::before or ::after list item is
// styled by `::before::marker` / `::after::marker` rules, and by no other
// ::marker rule.
//
// Blink @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b: the marker of a
// pseudo-element list item resolves its own style, matching rules against
// its chain of pseudo-element ancestors (PseudoElement::
// CustomStyleForLayoutObject, core/dom/pseudo_element.cc:385-391;
// ElementResolveContext::BuildPseudoElementAncestors,
// core/css/resolver/element_resolve_context.cc:47-70). A selector matches
// only when it names the whole chain (SelectorChecker::MatchSelector,
// core/css/selector_checker.cc:917-938; CheckPseudoElement, :3519-3566).
// WPT css-lists/nested-marker-styling.html and nested-marker.html.

import (
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// buildNestedMarkers builds <div></div> under nestedMarkerListItems and
// sheetText and returns the
// markers of the div's ::before and ::after list items, by pseudo-element
// tag name.
func buildNestedMarkers(t *testing.T, sheetText string) map[string]*LayoutInputNode {
	t.Helper()
	sheet, err := css.ParseStylesheet(nestedMarkerListItems+sheetText, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	div := makeNode("div")
	body := makeNode("body", div)
	styles := map[*html.Node]*css.Style{
		body: makeStyle("display", "block"),
		div:  makeStyle("display", "block", "list-style-type", "decimal"),
	}
	builder := &LayoutTreeBuilder{styles: styles, stylesheets: []*css.Stylesheet{sheet}}
	root := builder.BuildLayoutTree(body)
	if root == nil || len(root.Children()) != 1 {
		t.Fatalf("layout tree does not have the div")
	}
	markers := make(map[string]*LayoutInputNode)
	for _, pseudo := range root.Children()[0].Children() {
		if pseudo.DOMNode == nil {
			continue
		}
		tag := pseudo.DOMNode.TagName
		kids := pseudo.Children()
		if len(kids) == 0 || !kids[0].IsMarkerNode() {
			t.Fatalf("%s has no inside ::marker as its first child", tag)
		}
		markers[tag] = kids[0]
		// nestedMarkerListItems gives each pseudo-element its name as content.
		var own string
		for _, k := range kids[1:] {
			own += k.TextContent()
		}
		if want := strings.TrimPrefix(tag, "::"); own != want {
			t.Errorf("%s content = %q, want %q", tag, own, want)
		}
	}
	if len(markers) != 2 {
		t.Fatalf("got %d pseudo-element list items, want ::before and ::after", len(markers))
	}
	return markers
}

const nestedMarkerListItems = `
div::before { content: "before"; display: list-item; list-style-position: inside; }
div::after { content: "after"; display: list-item; list-style-position: inside; }
`

func TestNestedMarkerStyledByNestedPseudoElementSelector(t *testing.T) {
	markers := buildNestedMarkers(t, `
div::before::marker { content: "before-marker"; }
div:after::marker { content: "after-marker"; }
`)
	for tag, want := range map[string]string{"::before": "before-marker", "::after": "after-marker"} {
		if got := markerText(markers[tag]); got != want {
			t.Errorf("%s marker text = %q, want %q", tag, got, want)
		}
	}
}

// A ::marker rule that does not name the originating pseudo-element styles
// the element's own marker only, and a ::before::marker rule does not style
// the marker of ::after.
func TestNestedMarkerNotStyledByOtherMarkerSelectors(t *testing.T) {
	markers := buildNestedMarkers(t, `
::marker { content: "universal"; }
div::marker { content: "element"; }
div::before::marker { content: "before-marker"; }
`)
	if got := markerText(markers["::before"]); got != "before-marker" {
		t.Errorf("::before marker text = %q, want %q", got, "before-marker")
	}
	if got := markerText(markers["::after"]); got != "2. " {
		t.Errorf("::after marker text = %q, want the default %q", got, "2. ")
	}
}
