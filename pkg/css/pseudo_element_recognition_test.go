package css

import "testing"

// A rule naming a pseudo-element louis14 builds no box for is still a rule
// for that pseudo-element, never for its originating element; the other
// selectors of its list apply. ::column is one (kPseudoColumn,
// core/css/css_selector.cc:653): it has no box of its own
// (ColumnPseudoElement::LayoutObjectIsNeeded,
// core/dom/column_pseudo_element.cc:132-134), so nothing paints a background
// set on it. A name starting with -webkit- is always a pseudo-element
// (kPseudoWebKitCustomElement, CSSSelectorParser::ParsePseudoType,
// core/css/parser/css_selector_parser.cc:985-987). All @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestUnstyledPseudoElementRuleDoesNotStyleElement(t *testing.T) {
	for pseudo, name := range map[string]string{
		"::column":                   "column",
		"::placeholder":              "placeholder",
		"::scroll-marker":            "scroll-marker",
		"::backdrop":                 "backdrop",
		"::file-selector-button":     "file-selector-button",
		"::part(x)":                  "", // in Selector.part, cutPart
		"::view-transition-group(a)": "view-transition-group(a)",
		"::cue(b)":                   "cue(b)",
		"::picker(select)":           "picker(select)",
		"::-webkit-foo":              "-webkit-foo",
	} {
		t.Run(pseudo, func(t *testing.T) {
			if got := ParseSelector("#t" + pseudo).PseudoElement; got != name {
				t.Errorf("ParseSelector(%q).PseudoElement = %q, want %q", "#t"+pseudo, got, name)
			}
			styles := cascadeHTML(t, `<style>div { color: green }
				#u, #t`+pseudo+` { color: blue }
				#v `+pseudo+` { color: blue }</style>
				<div id="t"></div><div id="u"></div><div id="v"><div id="w"></div></div>`, nil)
			if got := colorOf(t, styles, "t"); got != "green" {
				t.Errorf("#t color = %q, want green: the %s rule styled the element", got, pseudo)
			}
			if got := colorOf(t, styles, "w"); got != "green" {
				t.Errorf("#w color = %q, want green: the descendant %s rule styled an element", got, pseudo)
			}
			if got := colorOf(t, styles, "u"); got != "blue" {
				t.Errorf("#u color = %q, want blue: the rule was dropped", got)
			}
		})
	}
}

// An unknown pseudo-element makes its selector invalid
// (CSSSelectorParser::ConsumePseudo, kPseudoUnknown,
// core/css/parser/css_selector_parser.cc:1646-1648 and :1661-1663), which
// drops the rule, its other selectors included. So does a pseudo-element written without the
// arguments it takes, or with arguments it does not take: the name is looked
// up by has_arguments (CSSSelector::NameToPseudoType,
// core/css/css_selector.cc:789-792), and no -webkit- name is a function
// (ConsumePseudo's default, css_selector_parser.cc:2072-2076). A name may be
// spelled with escapes. Inside :is() or :where() such a pseudo-element only
// voids its own argument, which then matches nothing
// (ConsumeForgivingComplexSelectorList, :427-470); matchesIsLike still voids
// the whole list for the five it gated before. All @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestUnknownPseudoElementInvalidatesRule(t *testing.T) {
	for _, tc := range []struct{ rule, want string }{
		{`.t::foo { color: red }`, "green"},
		{`.t, .t::foo { color: red }`, "green"},
		{`.t, .t::foo(bar) { color: red }`, "green"},
		{`.t, .u ::foo { color: red }`, "green"},
		{`.t, .t:not(::foo) { color: red }`, "green"},
		{`.t, .t::before::foo { color: red }`, "green"},
		{`.t, .t::part { color: red }`, "green"},
		{`.t, .t::scroll-button { color: red }`, "green"},
		{`.t, .t::column(x) { color: red }`, "green"},
		{`.t, .t::-webkit-foo(x) { color: red }`, "green"},
		{`.t, .t:is(::foo) { color: blue }`, "blue"},
		{`.t:is(::foo) { color: red }`, "green"},
		{`.t:is(::column) { color: red }`, "green"},
		{`.t:where(.t, ::placeholder) { color: blue }`, "blue"},
		{`.t, .t::SCROLL-BUTTON(sideways) { color: red }`, "green"},
		{`.t, .t::\62 efore { color: blue }`, "blue"},
		{`.t, .t::col\75mn { color: blue }`, "blue"},
		{`.t, .t::search-text { color: blue }`, "blue"},
		{`.t, .t::permission-icon { color: blue }`, "blue"},
		{`.t, .t[title="::foo"] { color: blue }`, "blue"},
		{`.t, .t::COLUMN { color: blue }`, "blue"},
	} {
		t.Run(tc.rule, func(t *testing.T) {
			styles := cascadeHTML(t, `<style>.t { color: green } `+tc.rule+`</style>
			<div class="t" id="t"></div>`, nil)
			if got := colorOf(t, styles, "t"); got != tc.want {
				t.Errorf("#t color = %q, want %s", got, tc.want)
			}
		})
	}
}

// @supports selector() knows the pseudo-elements a rule can name
// (core/css/css_selector.cc: column :653, scroll-marker-group :723,
// scroll-button :775), but no unknown one, and no -webkit- name outside
// Blink's list (CSSSelectorParser::SupportsComplexSelector,
// core/css/parser/css_selector_parser.cc:244-264). A single colon names only
// the four legacy pseudo-elements (CSSSelector::UpdatePseudoType,
// core/css/css_selector.cc:990-1000). All @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestSupportsSelectorPseudoElements(t *testing.T) {
	for sel, want := range map[string]bool{
		"::column":                  true,
		"#m::column":                true,
		"::scroll-marker-group":     true,
		"::scroll-button(*)":        true,
		"div::scroll-button(up)":    true,
		"::scroll-button(sideways)": false,
		"::foo":                     false,
		"::part(x)":                 true,
		"::part":                    false,
		"::column(x)":               false,
		":before":                   true,
		":column":                   false,
		":scroll-marker":            false,
		":scroll-button(sideways)":  false,
		"::-webkit-foo":             false,
	} {
		if got := evaluateSupportsSelector(sel, nil); got != want {
			t.Errorf("@supports selector(%s) = %v, want %v", sel, got, want)
		}
	}
}

// A function left open is closed by the end of the selector (CSS Syntax 3
// §5.4.9, consume a function).
func TestParseSelector_UnclosedPseudoElementFunction(t *testing.T) {
	sel := ParseSelector("div::highlight(foo")
	if sel.PseudoElement != "highlight(foo)" || sel.Raw != "div" {
		t.Errorf(`ParseSelector("div::highlight(foo") = PseudoElement %q, Raw %q; want "highlight(foo)", "div"`, sel.PseudoElement, sel.Raw)
	}
}
