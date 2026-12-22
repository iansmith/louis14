package css

import (
	"testing"

	"louis14/pkg/html"
)

const pseudoClassArgumentPage = `<section class=a id=outer dir=rtl>
<div id=a-b><p class=a><span class=b></span></p></div>
<div id=b-only><span class=b id=b-in-div></span></div>
<div id=a-i-b><p class=a><i><span class=b id=b-in-p></span></i></p></div>
</section>`

// pseudoClassArgumentCase is whether selector matches the element with id in
// pseudoClassArgumentPage.
type pseudoClassArgumentCase struct {
	selector, id string
	matches      bool
}

func checkPseudoClassArgumentMatches(t *testing.T, cases []pseudoClassArgumentCase) {
	t.Helper()
	doc, err := html.Parse(pseudoClassArgumentPage)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		if got := MatchesSelector(doc.Root.ElementByID(tc.id), parseSelector(tc.selector)); got != tc.matches {
			t.Errorf("%q matches #%s: %v, want %v", tc.selector, tc.id, got, tc.matches)
		}
	}
}

// Any whitespace token is the descendant combinator, a tab, newline, carriage
// return or form feed as a space (CSSSelectorParser::ConsumeCombinator,
// core/css/parser/css_selector_parser.cc:2120-2126 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestWhitespaceCombinatorInPseudoClassArgument(t *testing.T) {
	checkPseudoClassArgumentMatches(t, []pseudoClassArgumentCase{
		{"div:has(.a\n.b)", "a-b", true},
		{"div:has(.a\n.b)", "b-only", false},
		{"div:has(.a\t.b)", "b-only", false},
		{"div:has(.a\f.b)", "b-only", false},
		{"div:has(.a\r\n.b)", "b-only", false},
		{"div:has(.a\n>\n.b)", "a-b", true},
		{"div:has(.a\n>\n.b)", "a-i-b", false},
		{"span:is(.a\n.b)", "b-in-p", true},
		{"span:not(div\t.b)", "b-in-div", false},
		{"span:is(p\t.b)", "b-in-div", false},
		{"span:is(p\n.b, .none)", "b-in-p", true},
	})
}

// A pseudo-class name is an ident or function token matched ASCII
// case-insensitively (CSSSelectorParser::ConsumePseudo,
// css_selector_parser.cc:1597-1608; CSSSelector::UpdatePseudoType lower-cases
// it, core/css/css_selector.cc:979-988 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestPseudoClassNamesAreCaseInsensitive(t *testing.T) {
	checkPseudoClassArgumentMatches(t, []pseudoClassArgumentCase{
		{"div:NOT(#a-b)", "a-b", false},
		{"div:NOT(#a-b)", "b-only", true},
		{"div:HAS(.a)", "a-b", true},
		{"div:Has(.a)", "b-only", false},
		{"div:IS(#a-b)", "a-b", true},
		{"div:WHERE(#a-b)", "a-b", true},
		{"section:DIR(rtl)", "outer", true},
		{"section:DIR(ltr)", "outer", false},
		{"div:FIRST-CHILD", "a-b", true},
		{"div:Nth-Child(2)", "b-only", true},
		{"section:\\64ir(rtl)", "outer", true},
		{"div:\\48 as(.a)", "a-b", true},
		// A :has() in a :has() argument is invalid however it is written.
		{"section:has(div:HAS(.a))", "outer", false},
		// An escaped parenthesis is part of the name, which names no
		// pseudo-class: no function.
		{"section:is\\(\\.a\\)", "outer", false},
	})
	if got, want := parseSelector("div:NOT(#a-b)").Specificity, parseSelector("div:not(#a-b)").Specificity; got != want {
		t.Errorf("specificity of div:NOT(#a-b): %d, want %d", got, want)
	}
}

// A combinator is followed by a compound selector
// (CSSSelectorParser::ConsumePartialComplexSelector, reached from
// ConsumeComplexSelector, css_selector_parser.cc:880-889 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): two in a row make the selector
// invalid.
func TestDoubledCombinatorIsInvalid(t *testing.T) {
	checkPseudoClassArgumentMatches(t, []pseudoClassArgumentCase{
		{"div:has(.a > > .b)", "a-b", false},
		{"div:has(.a + > .b)", "a-b", false},
		{"div:has(.a >> .b)", "a-b", false},
		{"div:has(.a > .b)", "a-b", true},
		{"span:is(.a > > .b)", "a-b", false},
		{"section > > p", "a-b", false},
		{".a > > .b", "a-b", false},
		// :not() is not forgiving: with an invalid argument it is invalid.
		{"span:not(.a > > .b)", "b-in-p", false},
	})
	// The rule is dropped, and @supports selector() is false.
	for _, sel := range []string{".a > > .b", "a + > b", ".a >> .b", "> > .b"} {
		if isValidSelector(sel) {
			t.Errorf("isValidSelector(%q): true, want false", sel)
		}
		if isValidComplexSelector(sel) {
			t.Errorf("isValidComplexSelector(%q): true, want false", sel)
		}
	}
	for _, sel := range []string{".a > .b", ".a\n>\n.b", ".a ~ .b + .c"} {
		if !isValidSelector(sel) {
			t.Errorf("isValidSelector(%q): false, want true", sel)
		}
		if !isValidComplexSelector(sel) {
			t.Errorf("isValidComplexSelector(%q): false, want true", sel)
		}
	}
}

// :has() takes an unforgiving list: one invalid relative selector makes the
// :has(), and the selector, invalid (ConsumeRelativeSelectorList,
// css_selector_parser.cc:621-633, and kPseudoHas, :1728-1739 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). :is() and :where() only drop
// the branch.
func TestHasListIsNotForgiving(t *testing.T) {
	checkPseudoClassArgumentMatches(t, []pseudoClassArgumentCase{
		{"div:has(.a, .b >)", "a-b", false},
		{"div:has(.b >, .a)", "a-b", false},
		{"div:has(.a, )", "a-b", false},
		{"div:has(.a, .x > > .y)", "a-b", false},
		{"div:has(.a, .none)", "a-b", true},
		{"div:is(#a-b, .x > > .y)", "a-b", true},
		{"div:where(#a-b, )", "a-b", true},
	})
}
