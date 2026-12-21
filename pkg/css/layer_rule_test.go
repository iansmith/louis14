package css

import (
	"slices"
	"testing"
)

// An @layer rule is a rule only when its prelude is a valid layer-name
// list: a statement needs one name or more, a block at most one. Otherwise
// CSSParserImpl::ConsumeLayerRule returns no rule (css_parser_impl.cc:2252-2318
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a name is ident tokens joined
// by `.` with no whitespace (ConsumeCascadeLayerName, :128-155).
func TestLayerRulePrelude(t *testing.T) {
	for _, tc := range []struct {
		rule string
		want bool
	}{
		{"@layer a", true},
		{"@layer a;", true},
		{"@layer a, b;", true},
		{"@layer a.b , c;", true},
		{"@LAYER a;", true},
		{"@layer --a;", true},
		{`@layer \31 a;`, true},
		{"@layer {}", true},
		{"@layer a {}", true},
		{"@layer a.b { }", true},
		// No names: the statement's name list is empty.
		{"@layer", false},
		{"@layer;", false},
		{"@layer ;", false},
		{"@LAYER", false},
		// Not a comma-separated list of names.
		{"@layer a b;", false},
		{"@layer a,;", false},
		{"@layer ,a;", false},
		{"@layer 1;", false},
		{"@layer -;", false},
		{"@layer a. b;", false},
		{"@layer a .b;", false},
		{"@layer a.;", false},
		{"@layer (a);", false},
		// A block names one layer at most.
		{"@layer a, b {}", false},
		{"@layer 1 {}", false},
		{"@layer a b {}", false},
	} {
		if got := isValidTopLevelRule(tc.rule, noNamespaces); got != tc.want {
			t.Errorf("isValidTopLevelRule(%q) = %v, want %v", tc.rule, got, tc.want)
		}
	}
}

// A statement at-rule with nothing after its name is no rule: the sheet's
// rule list leaves it out and insertRule throws.
func TestStatementAtRuleWithEmptyPreludeIsDropped(t *testing.T) {
	for _, tail := range []string{"@layer", "@layer;", "@import", "@import;", "@namespace", "@namespace;", "@charset", "@charset;"} {
		sheet := mustParseSheet(t, ".a{color:red} "+tail, nil)
		if want := []string{".a{color:red}"}; !slices.Equal(sheet.RuleTexts, want) {
			t.Errorf("sheet ending in %q: RuleTexts = %q, want %q", tail, sheet.RuleTexts, want)
		}
		sheet = mustParseSheet(t, tail, nil)
		if len(sheet.RuleTexts) != 0 {
			t.Errorf("sheet %q: RuleTexts = %q, want none", tail, sheet.RuleTexts)
		}
		c := NewStyleSheetContents("", NewParserContext(""))
		if _, err := c.InsertRule(tail, 0); mutationErrName(err) != "SyntaxError" {
			t.Errorf("InsertRule(%q) error = %v, want SyntaxError", tail, err)
		}
	}
}

// An @layer rule with an invalid prelude declares no layer and applies no
// rule, at the top level and nested in a group rule alike.
func TestInvalidLayerRuleHasNoEffect(t *testing.T) {
	for _, css := range []string{"@layer a b;", "@layer a,;", "@layer 1;", "@media all { @layer a b; }"} {
		if sheet := mustParseSheet(t, css, nil); len(sheet.LayerOrder) != 0 {
			t.Errorf("%q: LayerOrder = %q, want none", css, sheet.LayerOrder)
		}
	}
	for _, css := range []string{
		`@layer a, b { .t { color: red !important } }`,
		`@layer 1 { .t { color: red !important } }`,
		`@media all { @layer a, b { .t { color: red !important } } }`,
	} {
		html := `<style>.t { color: green } ` + css + `</style><div id="t" class="t"></div>`
		if got := colorOf(t, cascadeHTML(t, html, nil), "t"); got != "green" {
			t.Errorf("%s: color = %q, want green (the @layer block is no rule)", css, got)
		}
	}
	// The valid forms still apply.
	html := `<style>.t { color: red } @layer a.b { .t { color: green !important } }</style><div id="t" class="t"></div>`
	if got := colorOf(t, cascadeHTML(t, html, nil), "t"); got != "green" {
		t.Errorf("@layer a.b block: color = %q, want green", got)
	}
}
