package css

import (
	"testing"

	"louis14/pkg/html"
)

// The argument of :has() is a relative selector matched whole, with the
// :has() anchor element as the context of its leftmost compound
// (SelectorChecker::CheckPseudoHas, core/css/selector_checker.cc:2116-2275 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestHasMatchesWholeRelativeSelector(t *testing.T) {
	const page = `<section class=a id=outer>
<div id=only-b><span class=b></span></div>
<div id=a-b><p class=a><span class=b></span></p></div>
<div id=b-a><p class=b><span class=a></span></p></div>
<div id=child><span class=b></span></div>
<div id=grandchild><p><span class=b></span></p></div>
<div id=child-of-a><p class=a><i><span class=b></span></i></p></div>
</section>
<ul id=list>
<li id=first></li><li id=second class=b><i class=c></i></li><li id=third class=c></li><li id=fourth class=b></li><li id=last></li>
</ul>`
	doc, err := html.Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		selector, id string
		matches      bool
	}{
		// .a must be a descendant of the anchor, and an ancestor of .b.
		{"div:has(.a .b)", "only-b", false},
		{"div:has(.a .b)", "a-b", true},
		{"div:has(.a .b)", "b-a", false},
		{"div:has(.a > .b)", "a-b", true},
		{"div:has(.a > .b)", "child-of-a", false},
		{"div:has(.a .b)", "child-of-a", true},
		{"div:has(> .a .b)", "child-of-a", true},
		{"div:has(> .b)", "child", true},
		{"div:has(> .b)", "grandchild", false},
		{"div:has(.b)", "grandchild", true},
		{"div:has(> p > .b)", "grandchild", true},
		{"div:has(> i > .b)", "child-of-a", false},
		// The next sibling, and what follows it.
		{"li:has(+ .b)", "first", true},
		{"li:has(+ .b)", "second", false},
		{"li:has(+ .b)", "third", true},
		{"li:has(+ .c)", "first", false},
		{"li:has(~ .c)", "first", true},
		{"li:has(~ .c)", "third", false},
		{"li:has(+ .b .c)", "first", true},
		{"li:has(+ .b .c)", "third", false},
		{"li:has(+ .b + .c)", "first", true},
		{"li:has(+ .b + .c)", "third", false},
		{"li:has(~ .c + .b)", "first", true},
		{"li:has(~ .c + .b)", "third", false},
		{"li:has(~ .b > .c)", "first", true},
		{"li:has(~ .b > .c)", "second", false},
		{"li:has(~ .b ~ .c)", "first", true},
		{"li:has(~ .b ~ .c)", "second", false},
		{"li:has(~ .c ~ .b)", "first", true},
		{"li:has(~ .c ~ .b)", "second", true},
		{"li:has(~ .c ~ .b)", "third", false},
		{"li:has(~ .b ~ .b)", "first", true},
		{"li:has(~ .b ~ .b)", "second", false},
		{"li:has(~ .c ~ li ~ li)", "second", true},
		{"li:has(~ .c ~ li ~ li)", "third", false},
		{"li:has(~ .c + li + li)", "second", true},
		{"li:has(~ .c + li + .b)", "second", false},
		{"li:has(+ .c + li ~ li)", "second", true},
		{"li:has(+ .c + li ~ .b)", "second", false},
		{"li:has(~ .c ~ li ~ li)", "first", true},
		{"li:has(~ li > .c ~ li)", "first", false},
		{"ul:has(.b ~ .b ~ li)", "list", true},
		{"ul:has(.c ~ .c)", "list", false},
		// A list matches by any of its selectors.
		{"div:has(.none, .a .b)", "a-b", true},
		{"div:has(.none, .a .b)", "only-b", false},
		// A selector with a combinator that joins nothing is not one.
		{"div:has(> > .b)", "child", false},
		{"div:has(.b >)", "child", false},
		{"div:has(.none, .b >)", "child", false},
	} {
		if got := MatchesSelector(doc.Root.ElementByID(tc.id), parseSelector(tc.selector)); got != tc.matches {
			t.Errorf("%s matches #%s: %v, want %v", tc.selector, tc.id, got, tc.matches)
		}
	}
}

// :has() in a shadow tree's sheet does not look across the shadow boundary:
// with :host it matches in the shadow tree, where the host has no sibling
// (CheckPseudoHasArgumentContext, core/css/check_pseudo_has_argument_context.cc:
// 383-395 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the argument's
// compounds stop at the host.
func TestHasInShadowTreeMatchesWholeRelativeSelector(t *testing.T) {
	for _, tc := range []struct {
		selector, id string
		matches      bool
	}{
		{":host:has(.x .in)", "host", true},
		{":host:has(.in .x)", "host", false},
		{":host:has(> .x > .in)", "host", true},
		{":host:has(> .in)", "host", false},
		{":host:has(section .in)", "host", false},
		{":host:has(.a .in)", "host", false},
		{":host:has(+ .next)", "host", false},
		{":host:has(~ .next)", "host", false},
		{"div:has(.in)", "x", true},
		{"div:has(.x .in)", "x", false},
		{"div:has(section .in)", "x", false},
	} {
		s := styleShadowPage(t, `<section><div id=host class=a><i class=light></i></div><div class=next></div></section>`,
			[2]string{"host", `<style>` + tc.selector + ` { color: green }</style><div id=x class=x><p class=in></p></div><div class=next></div>`})
		want := ""
		if tc.matches {
			want = "green"
		}
		if got, _ := s.styles[s.node(tc.id)].Get("color"); got != want {
			t.Errorf("%s: the color of #%s is %q, want %q", tc.selector, tc.id, got, want)
		}
	}
}

// :not() and :has() take the specificity of their most specific argument,
// as :is() does (CSSSelector::SpecificityForOneSelector,
// core/css/css_selector.cc:216-222 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; Selectors 4 §17).
func TestNotAndHasTakeTheirArgumentsSpecificity(t *testing.T) {
	for selector, want := range map[string]int{
		":not(#x, .y)":      100,
		":not(.a .b)":       20,
		":not(div)":         1,
		":not(*)":           0,
		":has(.a)":          10,
		":has(> .a)":        10,
		":has(+ #x, ~ .a)":  100,
		":has(.a .b)":       20,
		":has(> div + .a)":  11,
		"div:has(~ #x .a)":  111,
		":is(#x, .y)":       100,
		":where(#x):not(a)": 1,
	} {
		if got := parseSelector(selector).Specificity; got != want {
			t.Errorf("the specificity of %s is %d, want %d", selector, got, want)
		}
	}
}
