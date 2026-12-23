package css

import (
	"fmt"
	"testing"

	"louis14/pkg/html"
)

// attr() is substituted as var() is, before the value is parsed, whether
// declared itself or through a var() (StyleCascade::ResolveTokensInto,
// core/css/resolver/style_cascade.cc:1665-1694 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1703-1732 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestAttrSubstitution(t *testing.T) {
	for declared, want := range map[string]struct{ property, computed string }{
		"--n: attr(data-len type(<length>)); text-indent: var(--n)": {"text-indent", "9px"},
		"text-indent: var(--none, attr(data-len type(<length>)))":   {"text-indent", "9px"},
		"--n: attr(data-int type(<integer>)); tab-size: var(--n)":   {"tab-size", "5"},
		"--w: attr(data-none, pre); white-space: var(--w)":          {"white-space", "pre"},
		"text-wrap: attr(data-none, balance)":                       {"text-wrap-style", "balance"},
		"--n: attr(data-len type(<length>)); margin: var(--n)":      {"margin-left", "9px"},
		"tab-size: var(--none, attr(data-none type(<integer>)))":    {"tab-size", "3"},
		"white-space: attr(data-none)":                              {"white-space", "pre-line"},
		"white-space: attr(data-none, nowrap)":                      {"white-space", "nowrap"},
		"tab-size: attr(data-none, initial)":                        {"tab-size", "8"},
		"tab-size: var(--none, attr(data-none, initial))":           {"tab-size", "8"},
	} {
		t.Run(declared, func(t *testing.T) {
			styles := cascadeHTML(t, fmt.Sprintf(
				`<div style="tab-size: 3; white-space: pre-line"><p id="t" data-len="9px" data-int="5" style="%s">x</p></div>`, declared), nil)
			s := styleByID(t, styles, "t")
			if got, _ := s.Get(want.property); got != want.computed {
				t.Errorf("%s = %q, want %q", want.property, got, want.computed)
			}
			assertNoPendingSubstitution(t, "<p>", s)
		})
	}
}

// A pseudo-element's attr() reads its originating element's attributes
// (StyleCascade::ResolveAttrInto, core/css/resolver/style_cascade.cc:2424 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2470 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestAttrSubstitutionOnPseudoElement(t *testing.T) {
	doc, err := html.Parse(`<style>#t::before { content: ""; text-indent: attr(data-len type(<length>)) }</style><p id="t" data-len="9px">x</p>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	styles := ApplyStylesToDocument(doc, 800, 600)
	node := doc.Root.ElementByID("t")
	before := ComputePseudoElementStyle(node, "before", ParseDocumentStylesheets(doc), 800, 600, styles[node])
	if got, _ := before.Get("text-indent"); got != "9px" {
		t.Errorf("text-indent = %q, want 9px", got)
	}
}

// Only a function token is substituted: attr() in a string is its text.
func TestAttrInStringIsNotSubstituted(t *testing.T) {
	const want = `"a attr(data-len) b"`
	doc, err := html.Parse(`<style>#t, #t::before { content: ""; hyphenate-character: 'a attr(data-len) b' }</style><p id="t" data-len="9px">x</p>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	styles := ApplyStylesToDocument(doc, 800, 600)
	node := doc.Root.ElementByID("t")
	before := ComputePseudoElementStyle(node, "before", ParseDocumentStylesheets(doc), 800, 600, styles[node])
	for where, s := range map[string]*Style{"element": styles[node], "::before": before} {
		if got, _ := s.Get("hyphenate-character"); got != want {
			t.Errorf("%s: hyphenate-character = %q, want %q", where, got, want)
		}
	}
}

// The text an attribute substitutes is not scanned again, so a quote in it
// does not hide a later attr(); a fallback is, so a nested one resolves.
// Blink resolves an attribute's own var() and attr() only for a syntax type
// (StyleCascade::ResolveAttrInto,
// core/css/resolver/style_cascade.cc:2429-2455 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAttrSubstitutionScansPastSubstitutedText(t *testing.T) {
	node := &html.Node{Type: html.ElementNode, Attributes: map[string]string{"data-a": "it's", "data-b": "B", "data-c": "attr(data-b)"}}
	for _, tc := range []struct{ value, want string }{
		{"attr(data-a) attr(data-b)", "it's B"},
		{"attr(data-c) attr(data-b)", "attr(data-b) B"},
		{"attr(data-x, attr(data-b)) attr(data-a)", "B it's"},
	} {
		if got := resolveAttrInValue(tc.value, node); got != tc.want {
			t.Errorf("resolveAttrInValue(%q) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

// attr() with a unit gives a number that unit, and one with an unknown type
// is invalid (StyleCascade::ResolveAttrInto, core/css/resolver/
// style_cascade.cc:2377 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2423 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestAttrType(t *testing.T) {
	styles := cascadeHTML(t, `<style>#t{--px:attr(w px); --percent:attr(w %); --raw:attr(w raw-string);
		--missing:attr(nope px,7px); --word:attr(q px,7px); --unknown:attr(w bogus,1);
		--number:attr(w number); --typed:attr(w type(<Number>)); --infinite:attr(i type(<number>),3); margin:attr(w px)}
		</style><div id="t" w="5" q="a" i="inf">a</div>`, nil)
	for prop, want := range map[string]string{
		"--px": "5px", "--percent": "5%", "--raw": `"5"`, "--missing": "7px", "--word": "7px", "--unknown": "1",
		"--number": "5", "--typed": "5", "--infinite": "3",
		"margin-left": "5px",
	} {
		if got, _ := styleByID(t, styles, "t").Get(prop); got != want {
			t.Errorf("%s = %q, want %q", prop, got, want)
		}
	}
}
