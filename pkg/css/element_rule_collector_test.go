package css

import (
	"slices"
	"testing"

	"louis14/pkg/html"
)

// Characterization tests for the ways matched author rules are collected:
// for an element (ComputeStyle, FindMatchingRules), for a pseudo-element's
// style (ComputePseudoElementStyle) and for the "does any rule match"
// questions (HasPseudoElementRules, HasFirstLetterRules, HasFirstLineRules,
// HasScrollButtonStyle). They differ in which rules they take, and these
// tests pin each difference as it is today. Where a difference is not
// Blink's, the test says so; it records the behavior, it does not endorse it.

// pseudoContent is the content of node's ::pseudo, computed with
// originating as the originating element's style.
func pseudoContent(node *html.Node, pseudo string, sheets []*Stylesheet, viewportWidth float64, originating *Style) string {
	content, _ := ComputePseudoElementStyle(node, pseudo, sheets, viewportWidth, 600, originating).Get("content")
	return content
}

// ruleAnswer is one "does a pseudo-element rule reach node" observation.
type ruleAnswer struct {
	name string
	got  bool
}

// pseudoRuleAnswers asks every pseudo-element path whether the sheets'
// rules for ::before, ::after (content "z"), ::first-letter, ::first-line
// and ::scroll-button() (content "y") reach node.
func pseudoRuleAnswers(node *html.Node, sheets []*Stylesheet, viewportWidth float64) []ruleAnswer {
	return []ruleAnswer{
		{"HasPseudoElementRules(before)", HasPseudoElementRules(node, "before", sheets, viewportWidth, 600)},
		{"HasPseudoElementRules(after)", HasPseudoElementRules(node, "after", sheets, viewportWidth, 600)},
		{"HasFirstLetterRules", HasFirstLetterRules(node, sheets, viewportWidth, 600)},
		{"HasFirstLineRules", HasFirstLineRules(node, sheets, viewportWidth, 600)},
		{"HasScrollButtonStyle", HasScrollButtonStyle(node, sheets, viewportWidth, 600)},
		{"::before has the rule's content", pseudoContent(node, "before", sheets, viewportWidth, NewStyle()) == `"x"`},
		{"::after has the rule's content", pseudoContent(node, "after", sheets, viewportWidth, NewStyle()) == `"z"`},
		{"::scroll-button has the rule's content", pseudoContent(node, "scroll-button-block-start", sheets, viewportWidth, NewStyle()) == `"y"`},
	}
}

// sectionDivP is <section><div><p></p></div></section>.
func sectionDivP() (section, div, p *html.Node) {
	section = &html.Node{Type: html.ElementNode, TagName: "section"}
	div = &html.Node{Type: html.ElementNode, TagName: "div", Parent: section}
	p = &html.Node{Type: html.ElementNode, TagName: "p", Parent: div}
	section.Children = []*html.Node{div}
	div.Children = []*html.Node{p}
	return section, div, p
}

// A rule with a descendant combinator before its pseudo-element
// (`section ::before`) styles the pseudo-element of every descendant of
// what its selector matches, however deep, and not of the match itself.
// ComputePseudoElementStyle, HasPseudoElementRules and HasScrollButtonStyle
// all read such rules (a button's style from one is
// TestComputePseudoElementStyle_ScrollButtonOfDescendants).
func TestCollectPseudoElementRules_OfDescendants(t *testing.T) {
	sheets := []*Stylesheet{mustParseSheet(t, `
		section ::before { content: "x" }
		section ::scroll-button(*) { content: "y" }
	`, nil)}
	section, div, p := sectionDivP()
	for _, tc := range []struct {
		node *html.Node
		want bool
	}{{section, false}, {div, true}, {p, true}} {
		wantBefore := ""
		if tc.want {
			wantBefore = `"x"`
		}
		if got := HasPseudoElementRules(tc.node, "before", sheets, 800, 600); got != tc.want {
			t.Errorf("HasPseudoElementRules(<%s>, before) = %v, want %v", tc.node.TagName, got, tc.want)
		}
		if got := pseudoContent(tc.node, "before", sheets, 800, NewStyle()); got != wantBefore {
			t.Errorf("<%s>::before content = %q, want %q", tc.node.TagName, got, wantBefore)
		}
		if got := HasScrollButtonStyle(tc.node, sheets, 800, 600); got != tc.want {
			t.Errorf("HasScrollButtonStyle(<%s>) = %v, want %v", tc.node.TagName, got, tc.want)
		}
	}
}

// HasFirstLetterRules and HasFirstLineRules take only a rule whose
// pseudo-element is on the matched element itself: `section ::first-letter`
// is not one of theirs, though HasPseudoElementRules and
// ComputePseudoElementStyle take it for the descendants. Not Blink's
// behavior (there the rule styles the first letter of section's
// descendants); pinned as it is today.
func TestHasFirstLetterAndFirstLineRules_IgnoreRulesOfDescendants(t *testing.T) {
	sheets := []*Stylesheet{mustParseSheet(t, `
		section ::first-letter { color: green }
		section ::first-line { color: green }
		div::first-letter { color: blue }
		div::first-line { color: blue }
	`, nil)}
	_, div, p := sectionDivP()
	for _, tc := range []struct {
		node *html.Node
		want bool
	}{{div, true}, {p, false}} {
		if got := HasFirstLetterRules(tc.node, sheets, 800, 600); got != tc.want {
			t.Errorf("HasFirstLetterRules(<%s>) = %v, want %v", tc.node.TagName, got, tc.want)
		}
		if got := HasFirstLineRules(tc.node, sheets, 800, 600); got != tc.want {
			t.Errorf("HasFirstLineRules(<%s>) = %v, want %v", tc.node.TagName, got, tc.want)
		}
	}
	for _, pseudo := range []string{"first-letter", "first-line"} {
		if !HasPseudoElementRules(p, pseudo, sheets, 800, 600) {
			t.Errorf("HasPseudoElementRules(<p>, %s) = false, want true (the section rule)", pseudo)
		}
		color, _ := ComputePseudoElementStyle(p, pseudo, sheets, 800, 600, NewStyle()).Get("color")
		if color != "green" {
			t.Errorf("<p>::%s color = %q, want green (the section rule)", pseudo, color)
		}
	}
}

// Every way of collecting drops a rule whose @media does not match, and
// every one reads all the sheets it is given: the rules are in the second.
// The element's own paths take no pseudo-element rule.
func TestCollectRules_MediaGatesEveryPath(t *testing.T) {
	sheets := []*Stylesheet{
		mustParseSheet(t, `p { color: red }`, nil),
		mustParseSheet(t, `
		@media (min-width: 1000px) {
			div { color: green }
			div::before { content: "x" }
			div::first-letter { color: green }
			div::first-line { color: green }
			div::scroll-button(*) { content: "y" }
			section ::after { content: "z" }
		}
	`, nil)}
	_, div, _ := sectionDivP()
	for _, tc := range []struct {
		viewportWidth float64
		want          bool
	}{{800, false}, {1200, true}} {
		wantRules := 0
		if tc.want {
			wantRules = 1
		}
		if got := len(FindMatchingRules(div, sheets[1], tc.viewportWidth, 600)); got != wantRules {
			t.Errorf("at %vpx: FindMatchingRules(<div>) = %d rules, want %d", tc.viewportWidth, got, wantRules)
		}
		color, _ := ComputeStyle(div, sheets, tc.viewportWidth, 600, nil).Get("color")
		if got := color == "green"; got != tc.want {
			t.Errorf("at %vpx: <div> color = %q; is green = %v, want %v", tc.viewportWidth, color, got, tc.want)
		}
		for _, a := range pseudoRuleAnswers(div, sheets, tc.viewportWidth) {
			if a.got != tc.want {
				t.Errorf("at %vpx: %s = %v, want %v", tc.viewportWidth, a.name, a.got, tc.want)
			}
		}
	}
}

// An element's own rule in an @container applies only when the query
// matches (TestContainerChainAllGate), and never in a probe, which has no
// ancestor styles to evaluate it against. A pseudo-element rule in an
// @container is collected without evaluating the query, by
// ComputePseudoElementStyle and by the "does any rule match" questions.
// For the questions that is Blink's behavior
// (CollectMatchingRulesForListInternal returns at stop_at_first_match
// before it reads the container query, core/css/
// element_rule_collector.cc:659-661 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); for the pseudo-element's own
// style it is not (:672-682, same SHA, evaluates it); pinned as it is today.
func TestCollectRules_ContainerQueryOnlyGatesElementRules(t *testing.T) {
	sheets := []*Stylesheet{mustParseSheet(t, `
		@container (min-width: 10000px) {
			div { color: red }
			div::before { content: "x" }
			div::first-letter { color: red }
			div::first-line { color: red }
			div::scroll-button(*) { content: "y" }
			section ::after { content: "z" }
		}
	`, nil)}
	_, div, _ := sectionDivP()
	if got := FindMatchingRules(div, sheets[0], 800, 600); len(got) != 0 {
		t.Errorf("FindMatchingRules(<div>) = %d rules, want none: a probe matches no @container rule", len(got))
	}
	if color, _ := ComputeStyle(div, sheets, 800, 600, nil).Get("color"); color == "red" {
		t.Errorf("<div> color = red: a probe matched an @container rule")
	}
	for _, a := range pseudoRuleAnswers(div, sheets, 800) {
		if !a.got {
			t.Errorf("%s = false, want true: a pseudo-element rule's @container is not evaluated", a.name)
		}
	}
}

// HasPseudoElementRules compares the pseudo-element's name with the rule's
// as spelled, so it does not see a ::scroll-button() rule as styling one of
// the four buttons. HasScrollButtonStyle answers for those, whichever
// button the rule names, and ComputePseudoElementStyle resolves the rule's
// argument to the button it styles.
func TestHasPseudoElementRules_ComparesTheNameAsSpelled(t *testing.T) {
	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	for _, tc := range []struct {
		css    string
		styled []string // the buttons the rule styles
	}{
		{`div::scroll-button(*) { content: "x" }`, ScrollButtonPseudoElements[:]},
		{`div::scroll-button(right) { content: "x" }`, []string{scrollButtonInlineEnd}},
	} {
		sheets := []*Stylesheet{mustParseSheet(t, tc.css, nil)}
		for _, button := range ScrollButtonPseudoElements {
			if HasPseudoElementRules(div, button, sheets, 800, 600) {
				t.Errorf("%s: HasPseudoElementRules(<div>, %s) = true, want false", tc.css, button)
			}
			want := ""
			if slices.Contains(tc.styled, button) {
				want = `"x"`
			}
			if got := pseudoContent(div, button, sheets, 800, NewStyle()); got != want {
				t.Errorf("%s: <div>::%s content = %q, want %q", tc.css, button, got, want)
			}
		}
		if !HasScrollButtonStyle(div, sheets, 800, 600) {
			t.Errorf("%s: HasScrollButtonStyle(<div>) = false, want true", tc.css)
		}
	}
}

// A scoped rule of descendants (`@scope (.s) { .a ::before }`) is matched
// against the element's ancestors within the scope, with the cascade
// pass's scope frames when the originating style carries them and without
// when it does not. The matched rule keeps its scope proximity, so where
// two scopes reach the element the nearer scoping root's rule wins though
// it comes first in the sheet; and the proximity is the nearest matching
// ancestor's (#deep: `.a` matches at 1 and at 3 generations from .far, .b
// at 2 from .mid; from the outer .a the .far rule would win).
func TestCollectPseudoElementRules_ScopedRuleOfDescendants(t *testing.T) {
	doc, err := html.Parse(`<style>
		@scope (.near) { .a ::before { content: "near" } }
		@scope (.far) { .a ::before { content: "far" } }
		@scope (.far) { .a ::after { content: "far" } }
		@scope (.mid) { .b ::marker { content: "mid" } }
		@scope (.far) { .a ::marker { content: "far" } }
	</style>
	<div class="far"><div class="near"><div class="a"><p id="in"></p></div></div></div>
	<div class="a"><p id="out"></p></div>
	<div class="far"><div class="a"><div class="mid"><div class="a"><div class="b"><p id="deep"></p></div></div></div></div></div>`)
	if err != nil {
		t.Fatal(err)
	}
	styles := ApplyStylesToDocument(doc, 800, 600)
	sheets := ActiveDocumentStylesheets(doc, 800, 600)
	for _, tc := range []struct {
		id, pseudo, want string
	}{
		{"in", "before", `"near"`},
		{"in", "after", `"far"`},
		{"out", "before", ""},
		{"out", "after", ""},
		{"deep", "marker", `"mid"`},
	} {
		node := doc.Root.ElementByID(tc.id)
		if styles[node].scopeFrameOf(node) == nil {
			t.Fatalf("#%s's style has no scope frame", tc.id)
		}
		if got := pseudoContent(node, tc.pseudo, sheets, 800, styles[node]); got != tc.want {
			t.Errorf("#%s::%s content = %q with scope frames, want %q", tc.id, tc.pseudo, got, tc.want)
		}
		if got := pseudoContent(node, tc.pseudo, sheets, 800, NewStyle()); got != tc.want {
			t.Errorf("#%s::%s content = %q without scope frames, want %q", tc.id, tc.pseudo, got, tc.want)
		}
		if got := HasPseudoElementRules(node, tc.pseudo, sheets, 800, 600); got != (tc.want != "") {
			t.Errorf("HasPseudoElementRules(#%s, %s) = %v, want %v", tc.id, tc.pseudo, got, tc.want != "")
		}
	}
}

// Pseudo-element rules from several sheets cascade as one list: by layer
// (the order is all the sheets' together), then specificity, then order of
// appearance.
func TestCollectPseudoElementRules_CascadeAcrossSheets(t *testing.T) {
	sheets := []*Stylesheet{
		mustParseSheet(t, `@layer low, high; @layer high { div::before { content: "high" } }`, nil),
		mustParseSheet(t, `@layer low { div.x::before { content: "low" } } div::after { content: "first" }`, nil),
		mustParseSheet(t, `div::after { content: "last" }`, nil),
	}
	div := &html.Node{Type: html.ElementNode, TagName: "div", Attributes: map[string]string{"class": "x"}}
	if got := pseudoContent(div, "before", sheets, 800, NewStyle()); got != `"high"` {
		t.Errorf("::before content = %q, want \"high\": the later layer wins over specificity", got)
	}
	if got := pseudoContent(div, "after", sheets, 800, NewStyle()); got != `"last"` {
		t.Errorf("::after content = %q, want \"last\": the later sheet wins", got)
	}
}

// FindMatchingRules returns an empty list, not nil, when no rule matches.
func TestFindMatchingRules_NoMatchIsEmptyNotNil(t *testing.T) {
	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	if got := FindMatchingRules(div, mustParseSheet(t, `p { color: red }`, nil), 800, 600); got == nil || len(got) != 0 {
		t.Errorf("FindMatchingRules = %#v, want an empty non-nil list", got)
	}
}

// Each group of rules is sorted by itself and takes the next tree order:
// a later group's rules follow an earlier group's whatever their
// specificity, and collecting a group leaves the transferred ones alone
// (ElementRuleCollector::SortAndTransferMatchedRules,
// core/css/element_rule_collector.cc:1233-1274;
// MatchResult::BeginAddingAuthorRulesForTreeScope and AddMatchedProperties,
// core/css/resolver/match_result.cc:85-90 and :55; all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestElementRuleCollector_GroupsTakeTreeOrder(t *testing.T) {
	div := &html.Node{Type: html.ElementNode, TagName: "div", Attributes: map[string]string{"class": "x"}}
	c := elementRuleCollector{element: div, viewportWidth: 800, viewportHeight: 600}
	for _, css := range []string{
		`div.x { color: red } div { color: red }`,
		`p { color: red }`, // a group with no match still takes a tree order
		`div.x { color: red } div { color: red } .x { color: red }`,
		`div.x { color: red } * { color: red }`,
	} {
		// One group, as a Match*Rules function of the resolver runs it.
		c.beginAddingAuthorRulesForTreeScope(nil)
		c.clearMatchedRules()
		c.collectMatchingRules(matchRequest{sheets: []*Stylesheet{mustParseSheet(t, css, nil)}})
		c.sortAndTransferMatchedRules(&scopedStyleResolver{})
	}
	type transferred struct {
		selector  string
		treeOrder uint16
	}
	want := []transferred{
		{"div", 0}, {"div.x", 0},
		{"div", 2}, {".x", 2}, {"div.x", 2},
		{"*", 3}, {"div.x", 3},
	}
	var got []transferred
	for _, rule := range c.result {
		got = append(got, transferred{rule.Selector.Raw, rule.treeOrder})
	}
	if !slices.Equal(got, want) {
		t.Errorf("transferred rules = %v, want %v", got, want)
	}
}
