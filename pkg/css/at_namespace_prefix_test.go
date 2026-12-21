package css

import (
	"slices"
	"testing"
)

// checkRuleSelectors fails t unless ss's style rules have the selectors
// want, in order.
func checkRuleSelectors(t *testing.T, ss *Stylesheet, want []string) {
	t.Helper()
	if got := ruleSelectors(ss); !slices.Equal(got, want) {
		t.Errorf("rules = %q, want %q", got, want)
	}
}

// A `prefix|` in a selector resolves through the sheet's @namespace rules
// (CSSSelectorParser::DetermineNamespace -> StyleSheetContents::
// NamespaceURIFromPrefix, css_selector_parser.cc:2327-2344 and
// style_sheet_contents.cc:429-433 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a prefix no valid @namespace
// declares makes the selector, and so its whole list, invalid.
func TestParseStylesheet_NamespacePrefix(t *testing.T) {
	const x = `@namespace x "http://www.w3.org/";`
	tests := []struct {
		name, css string
		want      []string
	}{
		{"declared prefix", x + `.a, x|div {color:red}`, []string{".a", "x|div"}},
		{"undeclared prefix voids the list", x + `.a, y|div {color:red} .b {color:red}`, []string{".b"}},
		{"no @namespace at all", `y|div {color:red} .b {color:red}`, []string{".b"}},
		{"any and no namespace need no declaration", `*|div {color:red} |p {color:red} *|* {color:red}`, []string{"*|div", "|p", "*|*"}},
		{"an escaped * names a prefix", x + `\*|div {color:red} .b {color:red}`, []string{".b"}},
		{"prefixes are case-sensitive", x + `X|div {color:red} .b {color:red}`, []string{".b"}},
		{"in a later compound", x + `y|a .c {color:red} x|a > .d {color:red}`, []string{"x|a > .d"}},
		// at-media-003 / at-supports-045: the @namespace after a regular
		// rule is dropped, so its prefix is undeclared.
		{"@namespace after @media", x + `@media {} @namespace y "http://www.w3.org/"; .a, x|div {color:green} .a, y|div {color:red}`, []string{".a", "x|div"}},
		{"@namespace after @supports", x + `@supports (color: blue) {} @namespace y "http://www.w3.org/"; .a, y|div {color:red} .b {color:red}`, []string{".b"}},
		{"in a conditional body", x + `@media all { .a, y|div {color:red} .b, x|div {color:red} }`, []string{".b", "x|div"}},
		{"in a layer body", x + `@layer l { .a, y|div {color:red} .b {color:red} }`, []string{".b"}},
		{"attribute prefix", x + `[y|href] {color:red} [x|href] {color:red} [*|href] {color:red} [|href] {color:red}`, []string{"[x|href]", "[*|href]", "[|href]"}},
		// :not() and :has() take unforgiving lists; :is() and :where()
		// forgiving ones, which drop only the invalid branch.
		{"in :not()", x + `:not(y|div) {color:red} :not(x|div) {color:red}`, []string{":not(x|div)"}},
		{"in :has()", x + `.a:has(> y|div) {color:red} .a:has(> x|div) {color:red}`, []string{".a:has(> x|div)"}},
		{"in :is()", x + `:is(y|div, .a) {color:red}`, []string{":is(y|div, .a)"}},
		{"in :nth-child(of)", x + `:nth-child(1 of y|div) {color:red} :nth-child(1 of x|div) {color:red}`, []string{":nth-child(1 of x|div)"}},
		{"in :not(:is())", x + `:not(:is(y|div)) {color:red}`, []string{":not(:is(y|div))"}},
		// An @scope with an invalid prelude is no rule. (A scoped rule's
		// selector is relative to the scoping root: `*|*& .c`.)
		{"in an @scope prelude", x + `@scope (y|div) { .a {color:red} } @scope (x|div) to (y|p) { .b {color:red} } @scope (x|div) { .c {color:red} }`, []string{"*|*& .c"}},
		// A pseudo-class name is ASCII case-insensitive.
		{"in :NOT()", x + `:NOT(y|div) {color:red} .b {color:red}`, []string{".b"}},
		// A voided rule takes its nested rules with it.
		{"nested in a voided rule", x + `.a, y|div { color:red; .c {color:red} & > .d {color:red} } .b {color:red}`, []string{".b"}},
		{"nested in a voided @scope", x + `@scope (y|div) { .a { .c {color:red} } } .b {color:red}`, []string{".b"}},
		{"a later @namespace replaces the prefix", x + `@namespace x "http://www.w3.org/2000/svg"; x|div {color:red}`, []string{"x|div"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkRuleSelectors(t, mustParseSheet(t, tt.css, nil), tt.want)
		})
	}
}

// A rule whose selector names an undeclared prefix is no rule of the
// sheet's CSSOM rule list either, and insertRule rejects it as it rejects
// any rule that does not parse (CSSStyleSheet::insertRule's SyntaxError,
// css_style_sheet.cc:423-460 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestStyleSheetContents_NamespacePrefix(t *testing.T) {
	sheet := NewStyleSheetContents(`@namespace x "http://www.w3.org/"; y|a {color:red} x|a {color:red}`, nil)
	if got := sheet.RuleCount(); got != 2 {
		t.Fatalf("RuleCount = %d, want 2 (@namespace and x|a)", got)
	}
	if _, err := sheet.InsertRule(`y|b {color:red}`, 2); err == nil {
		t.Error("InsertRule of a rule with an undeclared prefix succeeded")
	}
	if _, err := sheet.InsertRule(`x|b {color:red}`, 2); err != nil {
		t.Errorf("InsertRule of a rule with a declared prefix: %v", err)
	}
	if _, err := sheet.InsertRule(`@scope (y|div) { .a {color:red} }`, 2); err == nil {
		t.Error("InsertRule of an @scope with an undeclared prefix succeeded")
	}
}

// A branch a forgiving list drops for its undeclared prefix does not count
// in the selector's specificity: :is() takes its most specific remaining
// argument (CSSSelector::Specificity over the parsed list,
// core/css/css_selector.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestParseStylesheet_NamespacePrefixSpecificity(t *testing.T) {
	const x = `@namespace x "http://www.w3.org/";`
	tests := []struct{ sel, same string }{
		{"div:is(y|a#id, .a)", "div:is(.a)"},
		{"div:is(x|a#id, .a)", "div:is(a#id)"},
		{"div:is(y|a#id)", "div:is()"},
		{"div:is(:is(y|a#id, b), .a)", "div:is(.a)"},
		{"div:where(y|a#id, .a)", "div:where(.a)"},
		{"div:nth-child(1 of :is(y|a#id, .a))", "div:nth-child(1 of .a)"},
	}
	for _, tt := range tests {
		t.Run(tt.sel, func(t *testing.T) {
			got, want := sheetSelector(t, x, tt.sel).Specificity, sheetSelector(t, x, tt.same).Specificity
			if got != want {
				t.Errorf("specificity = %d, want %d (that of %s)", got, want, tt.same)
			}
		})
	}
}

// A declared prefix selects elements in its namespace only, whatever the
// sheet's default namespace is, in a functional pseudo-class argument too
// (one row per site the matcher re-parses); a forgiving list drops a branch
// with an undeclared prefix.
func TestMatchesSelector_NamespacePrefix(t *testing.T) {
	const doc = `<section><p></p><div class="a"></div></section><svg><rect class="a"></rect></svg>`
	const prelude = svgDefaultNamespaceRule + ` @namespace h "http://www.w3.org/1999/xhtml"; @namespace s "http://www.w3.org/2000/svg"; @namespace o "http://www.w3.org/";`
	tests := []struct {
		sel     string
		subject string // tag of the element the selector is matched against
		want    bool
	}{
		{"h|div", "div", true},
		{"s|div", "div", false},
		{"o|div", "div", false},
		{"h|*", "div", true},
		{"h|*", "rect", false},
		{"s|*", "div", false},
		{"s|*", "rect", true},
		{"o|*", "rect", false},
		{"s|rect", "rect", true},
		{"h|*.a", "div", true},
		{"h|*.a", "rect", false},
		{"*|*:is(h|div)", "div", true},
		{"*|*:is(s|div)", "div", false},
		{"*|*:is(u|div, s|rect)", "div", false},
		{"*|*:is(u|div, s|rect)", "rect", true},
		{"*|*:where(o|div)", "div", false},
		{"*|*:not(h|*)", "div", false},
		{"*|*:not(h|*)", "rect", true},
		{"*|*:has(h|div)", "section", true},
		{"*|*:has(> s|div)", "section", false},
		{"*|*:has(+ h|div)", "p", true},
		{"*|*:has(~ o|div)", "p", false},
		{"*|*:nth-child(1 of h|div)", "div", true},
		{"*|*:nth-child(1 of s|div)", "div", false},
	}
	for _, tt := range tests {
		t.Run(tt.sel+" on "+tt.subject, func(t *testing.T) {
			node := firstElement(t, doc, tt.subject)
			if got := MatchesSelector(node, sheetSelector(t, prelude, tt.sel)); got != tt.want {
				t.Errorf("matches <%s> = %v, want %v", tt.subject, got, tt.want)
			}
		})
	}
}

// A sheet's prefixes are its own (StyleSheetContents::namespaces_): an
// imported sheet, which louis14 folds into the importing Stylesheet,
// neither sees the importer's prefixes nor gives it its own.
func TestParseStylesheet_NamespacePrefixScopedPerSheet(t *testing.T) {
	const x = `@namespace x "http://www.w3.org/";`
	tests := []struct {
		name, parent, child string
		want                []string
	}{
		{"declared in importer", `@import "c.css"; ` + x + ` x|a {color:red}`, `x|b {color:red} .c {color:red}`, []string{".c", "x|a"}},
		{"declared in imported", `@import "c.css"; x|a {color:red} .d {color:red}`, x + ` x|b {color:red}`, []string{"x|b", ".d"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &ParserContext{Fetcher: func(string) (string, error) { return tt.child, nil }}
			checkRuleSelectors(t, mustParseSheet(t, tt.parent, ctx), tt.want)
		})
	}
}

// @supports selector() resolves prefixes through the sheet's @namespace
// rules (CSSSupportsParser::ConsumeSupportsSelectorFn passes the parser's
// style sheet to CSSSelectorParser::SupportsComplexSelector,
// css_supports_parser.cc:141-156 and css_selector_parser.cc:232-252 @
// 81205b2dce9c8828c5acfe6d015a544a703bd1df): at-supports-namespace-002.
func TestSupportsSelector_NamespacePrefix(t *testing.T) {
	const prelude = `@namespace x "http://www.w3.org/1999/xlink"; @supports (color: green) {} @namespace y "http://www.w3.org/1999/xlink";`
	tests := []struct {
		name, css string
		want      []string
	}{
		{"declared", `@supports selector(x|y) { .a {color:green} }`, []string{".a"}},
		{"undeclared", `@supports selector(y|x) { .a {color:red} }`, []string{}},
		{"not undeclared", `@supports not selector(y|x) { .a {color:green} }`, []string{".a"}},
		{"any namespace", `@supports selector(*|x) { .a {color:green} }`, []string{".a"}},
		{"undeclared attribute prefix", `@supports selector([y|x]) { .a {color:red} }`, []string{}},
		{"undeclared in :is()", `@supports selector(:is(y|x)) { .a {color:red} }`, []string{}},
		{"undeclared in :IS()", `@supports selector(:IS(y|x)) { .a {color:red} }`, []string{}},
		{"nested in @media", `@media all { @supports selector(y|x) { .a {color:red} } @supports selector(x|y) { .b {color:green} } }`, []string{".b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkRuleSelectors(t, mustParseSheet(t, prelude+tt.css, nil), tt.want)
		})
	}
}
