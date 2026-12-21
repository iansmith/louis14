package css

import "testing"

// CssAtRuleID looks an at-rule name up by exact name, ASCII
// case-insensitively (css_at_rule_id.cc:118-138 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCssAtRuleID(t *testing.T) {
	for _, tc := range []struct {
		name string
		want CSSAtRuleID
	}{
		{"media", CSSAtRuleMedia},
		{"MeDIa", CSSAtRuleMedia},
		{"MEDIA", CSSAtRuleMedia},
		{"-webkit-keyframes", CSSAtRuleWebkitKeyframes},
		{"-WEBKIT-Keyframes", CSSAtRuleWebkitKeyframes},
		{"keyframes", CSSAtRuleKeyframes},
		{"Font-Face", CSSAtRuleFontFace},
		{"font-feature-values", CSSAtRuleFontFeatureValues},
		{"view-transition", CSSAtRuleViewTransition},
		{"charset", CSSAtRuleCharset},
		// The name is matched whole: a longer or shorter name is another rule.
		{"mediax", CSSAtRuleInvalid},
		{"medi", CSSAtRuleInvalid},
		{"font", CSSAtRuleInvalid},
		{"", CSSAtRuleInvalid},
		// Only ASCII letters fold: U+0130 (İ) and U+212A (K) are not i and k.
		{"medİa", CSSAtRuleInvalid},
		{"Keyframes", CSSAtRuleInvalid},
		// Flag-gated at-rules (kFlaggedAtRuleEntries, css_at_rule_id.cc:84-101):
		// CSSFunctions is stable, so @function has an id; CSSCustomMedia
		// (test), CSSMixins and RouteMatching (experimental) are off.
		{"function", CSSAtRuleFunction},
		{"FUNCTION", CSSAtRuleFunction},
		{"custom-media", CSSAtRuleInvalid},
		{"mixin", CSSAtRuleInvalid},
		{"apply", CSSAtRuleInvalid},
		{"contents", CSSAtRuleInvalid},
		{"result", CSSAtRuleInvalid},
		{"route", CSSAtRuleInvalid},
		{"navigation", CSSAtRuleInvalid},
	} {
		if got := CssAtRuleID(tc.name); got != tc.want {
			t.Errorf("CssAtRuleID(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The at-rule table is binary searched, so it must be sorted as Blink's is
// (the static_assert at css_at_rule_id.cc:108-109).
func TestAtRuleEntriesSorted(t *testing.T) {
	for i := 1; i < len(atRuleEntries); i++ {
		if atRuleEntries[i-1].name >= atRuleEntries[i].name {
			t.Errorf("atRuleEntries not sorted: %q before %q", atRuleEntries[i-1].name, atRuleEntries[i].name)
		}
	}
}

func TestConsumeAtKeyword(t *testing.T) {
	for _, tc := range []struct {
		text    string
		want    CSSAtRuleID
		prelude string
	}{
		{"@media all { }", CSSAtRuleMedia, " all { }"},
		{"@MeDIa(color){}", CSSAtRuleMedia, "(color){}"},
		{"  @Import url(a.css);", CSSAtRuleImport, " url(a.css);"},
		{"@layer", CSSAtRuleLayer, ""},
		{"@mediax all { }", CSSAtRuleInvalid, " all { }"},
		{"div { }", CSSAtRuleInvalid, "div { }"},
	} {
		got, prelude := consumeAtKeyword(tc.text)
		if got != tc.want || prelude != tc.prelude {
			t.Errorf("consumeAtKeyword(%q) = %v, %q; want %v, %q", tc.text, got, prelude, tc.want, tc.prelude)
		}
	}
}

// An at-rule is recognised whatever the case of its name: the parser
// dispatches on CssAtRuleID(name) (CSSParserImpl::ConsumeAtRule,
// css_parser_impl.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAtRuleNamesMatchCaseInsensitively(t *testing.T) {
	for _, tc := range []struct{ css, want string }{
		// mq-case-insensitive-001's rule.
		{`@MeDIa aLL and (min-width: 0) { .t { color: blue } }`, "blue"},
		{`@MEDIA (min-width: 5000px) { .t { color: red } }`, "green"},
		{`@Supports (color: red) { .t { color: blue } }`, "blue"},
		{`@SUPPORTS (colour: red) { .t { color: red } }`, "green"},
		// An important declaration in a layer beats the unlayered base, and
		// among layers the first declared wins: the statement orders b first.
		{`@LAYER a { .t { color: blue !important } }`, "blue"},
		{`@Layer b, a; @LAYER a { .t { color: red !important } } @layer b { .t { color: blue !important } }`, "blue"},
		{`@SCOPE (.r) { .t { color: blue } }`, "blue"},
		{`@Scope (.none) { .t { color: red } }`, "green"},
		{`@CONTAINER (min-width: 5000px) { .t { color: red } }`, "green"},
		// Nested in a style rule, and in another at-rule's body.
		{`.t { @MEDIA all { color: blue } }`, "blue"},
		{`.t { @Media (min-width: 5000px) { color: red } }`, "green"},
		{`@media all { @SUPPORTS (color: red) { .t { color: blue } } }`, "blue"},
		{`@supports (color: red) { @MEDIA (min-width: 5000px) { .t { color: red } } }`, "green"},
		// The name is matched whole: @mediax is an unknown at-rule, dropped
		// with its block.
		{`@mediax all { .t { color: red } }`, "green"},
		{`@supportsx (color: red) { .t { color: red } }`, "green"},
		{`@layers a { .t { color: red !important } }`, "green"},
	} {
		t.Run(tc.css, func(t *testing.T) {
			styles := cascadeHTML(t, `<style>.t { color: green } `+tc.css+`</style>
			<div class="r"><div class="t" id="t"></div></div>`, nil)
			if got := colorOf(t, styles, "t"); got != tc.want {
				t.Errorf("#t color = %q, want %s", got, tc.want)
			}
		})
	}
}

// The at-rules that register on the sheet rather than yield style rules.
func TestRegistryAtRuleNamesMatchCaseInsensitively(t *testing.T) {
	ss, err := ParseStylesheet(`
		@NAMESPACE url(http://www.w3.org/1999/xhtml);
		@FONT-FACE { font-family: F; src: url(f.ttf); }
		@KeyFrames k { from { opacity: 0 } to { opacity: 1 } }
		@-WEBKIT-KEYFRAMES w { from { opacity: 0 } to { opacity: 1 } }
		@Counter-Style c { system: cyclic; symbols: "*"; }
		@FONT-FEATURE-VALUES F { @styleset { a: 1; } }
		@font-facex { font-family: G; src: url(g.ttf); }
		@keyframesx x { from { opacity: 0 } }
	`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ss.DefaultNamespace() != "http://www.w3.org/1999/xhtml" {
		t.Errorf("DefaultNamespace = %q, want the XHTML namespace", ss.DefaultNamespace())
	}
	if len(ss.FontFaces) != 1 || ss.FontFaces[0].Family != "F" {
		t.Errorf("FontFaces = %+v, want only F (@FONT-FACE kept, @font-facex dropped)", ss.FontFaces)
	}
	for _, name := range []string{"k", "w"} {
		if _, ok := ss.Keyframes[name]; !ok {
			t.Errorf("Keyframes[%q] missing", name)
		}
	}
	if _, ok := ss.Keyframes["x"]; ok {
		t.Errorf("Keyframes[x] registered by @keyframesx, an unknown at-rule")
	}
	if len(ss.CounterStyles) != 1 {
		t.Errorf("CounterStyles = %d, want 1", len(ss.CounterStyles))
	}
	if len(ss.FontFeatureValues) != 1 {
		t.Errorf("FontFeatureValues = %d, want 1", len(ss.FontFeatureValues))
	}
}
