package css

import (
	"slices"
	"strings"
	"testing"
)

// Each selector of a nested selector list is relative to the parent rule on
// its own (CSSSelectorParser::ConsumeComplexSelectorList reaches
// MaybeCreateImplicitDescendantAnchor once per complex selector,
// css_selector_parser.cc:773-801 and :886-905 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The wanted elements are the
// ones Chrome 159 matches.
func TestNestedSelectorList(t *testing.T) {
	// Every id names the element's path: `ab` is the <b> in .a.
	const dom = `<div class="a" id="a"><b id="ab"><i class="e" id="abe"></i></b><c id="ac"></c><d id="ad"><b id="adb"></b></d></div>
	<b id="b"><i class="e" id="be"></i></b><c id="c"><i class="e" id="ce"></i></c>
	<div class="d" id="d"><b id="db"></b><c id="dc"></c></div>`
	const g = `{ background-color: green }`
	for _, tc := range []struct{ css, want string }{
		{`.a { b, c ` + g + ` }`, "ab ac adb"},
		{`.a { b, & c ` + g + ` }`, "ab ac adb"},
		{`.a { & b, c ` + g + ` }`, "ab ac adb"},
		{`.a, .d { b, c ` + g + ` }`, "ab ac adb db dc"},
		// A comma inside :is() does not split the list.
		{`.a { b, :is(c, d) ` + g + ` }`, "ab ac ad adb"},
		// Relative selectors in a list.
		{`.a { > b, ~ c ` + g + ` }`, "ab c"},
		{`.a { b, :not(&) c ` + g + ` }`, "ab ac adb c dc"},
		// Deeper nesting.
		{`.a { b, c { .e ` + g + ` } }`, "abe"},
		{`.a { d, c { b, i ` + g + ` } }`, "adb"},
		// In grouping rules and @scope.
		{`@media all { .a { b, c ` + g + ` } }`, "ab ac adb"},
		{`.a { @media all { b, c ` + g + ` } }`, "ab ac adb"},
		{`.a { @layer { b, & c ` + g + ` } }`, "ab ac adb"},
		{`@scope (.a) { d { b, c ` + g + ` } }`, "adb"},
		{`.a { @scope (b, c) { :scope ` + g + ` } }`, "ab ac adb"},
		// One invalid selector voids the list, and so the rule with the
		// rules nested in it, but not its siblings. An empty selector is
		// invalid: it is never the parent alone.
		{`.a { b,,c ` + g + ` d ` + g + ` }`, "ad"},
		{`.a { b, ` + g + ` }`, ""},
		{`.a { , b ` + g + ` }`, ""},
		{`.a { b, !c ` + g + ` }`, ""},
		{`.a { b, !c { .e ` + g + ` } }`, ""},
		{`.a { @scope (b,) { :scope ` + g + ` } }`, ""},
		{`.a { @scope () { :scope ` + g + ` } }`, ""},
		// So is one ending in a combinator (ConsumePartialComplexSelector),
		// nested or at the top level.
		{`.a { > ` + g + ` }`, ""},
		{`.a { b, > ` + g + ` }`, ""},
		{`.a { b, c > ` + g + ` }`, ""},
		{`b > ` + g, ""},
	} {
		t.Run(tc.css, func(t *testing.T) {
			var got []string
			for node, style := range cascadeHTML(t, `<style>`+tc.css+`</style>`+dom, nil) {
				if c, _ := style.Get("background-color"); c == "green" {
					got = append(got, node.Attributes["id"])
				}
			}
			slices.Sort(got)
			if strings.Join(got, " ") != tc.want {
				t.Errorf("green: %v, want %q", got, tc.want)
			}
		})
	}
}

// resolveNestedSelector anchors each selector of a list on its own, for a
// nested rule and for @scope's <scope-start> alike; an empty one stays
// empty.
func TestResolveNestedSelectorList(t *testing.T) {
	for _, tc := range []struct{ parent, nested, want string }{
		{".a", "b, c", ":is(.a) b, :is(.a) c"},
		{".a", "b, & c", ":is(.a) b, :is(.a) c"},
		{".a, .d", "b, c", ":is(.a, .d) b, :is(.a, .d) c"},
		{".a", ":is(b, c) d, e", ":is(.a) :is(b, c) d, :is(.a) e"},
		{".a", "> b, + c", ":is(.a) > b, :is(.a) + c"},
		{".a", "b,,c", ":is(.a) b, , :is(.a) c"},
	} {
		if got := resolveNestedSelector(tc.parent, tc.nested); got != tc.want {
			t.Errorf("resolveNestedSelector(%q, %q) = %q, want %q", tc.parent, tc.nested, got, tc.want)
		}
	}
}
