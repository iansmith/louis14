package css

import (
	"testing"

	"louis14/pkg/html"
)

// TestTextAlign_MatchParent: match-parent computes to the parent's text-align,
// with start and end made left or right by the parent's direction (not the
// element's own). Blink TextAlign::ApplyValue
// (core/css/properties/longhands/longhands_custom.cc:9819 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :10015 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTextAlign_MatchParent(t *testing.T) {
	cases := []struct {
		name                   string
		parentStyle, parentDir string
		child, childDir, out   string // child's declaration and dir; computed value
	}{
		{"initial start, ltr parent, rtl child", "", "ltr", "match-parent", "rtl", "left"},
		{"initial start, rtl parent, ltr child", "", "rtl", "match-parent", "ltr", "right"},
		{"start, rtl parent", "text-align: start", "rtl", "match-parent", "ltr", "right"},
		{"end, ltr parent", "text-align: end", "ltr", "match-parent", "rtl", "right"},
		{"end, rtl parent", "text-align: end", "rtl", "match-parent", "ltr", "left"},
		{"left", "text-align: left", "rtl", "match-parent", "rtl", "left"},
		{"right", "text-align: right", "ltr", "match-parent", "ltr", "right"},
		{"center", "text-align: center", "ltr", "match-parent", "ltr", "center"},
		{"justify", "text-align: justify", "rtl", "match-parent", "ltr", "justify"},
		{"-webkit-center", "text-align: -webkit-center", "ltr", "match-parent", "ltr", "-webkit-center"},
		{"-webkit- spelling", "text-align: end", "ltr", "-webkit-match-parent", "ltr", "right"},
		{"any ASCII case", "text-align: END", "ltr", "Match-Parent", "ltr", "right"},
		{"through an inherited var()", "text-align: end", "ltr", "var(--m)", "ltr", "right"},
		// An empty var() fallback leaves a space after the substituted keyword.
		{"space after own var()", "text-align: end", "ltr", "var(--m) var(--none,)", "ltr", "right"},
		{"space after parent's var()", "--e: end; text-align: var(--e) var(--none,)", "ltr", "match-parent", "ltr", "right"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			styles := cascadeHTML(t, `<html><body style="--m: match-parent">
				<div style="`+c.parentStyle+`" dir="`+c.parentDir+`">
					<div id="child" dir="`+c.childDir+`" style="text-align: `+c.child+`">
						<span id="grandchild">x</span>
					</div>
				</div>
			</body></html>`, nil)
			wantProperty(t, styleByID(t, styles, "child"), "text-align", c.out)
			// The computed value is what descendants inherit.
			wantProperty(t, styleByID(t, styles, "grandchild"), "text-align", c.out)
		})
	}
}

// TestTextAlign_MatchParentOnRoot: on the document element match-parent
// computes to start, whatever its direction.
func TestTextAlign_MatchParentOnRoot(t *testing.T) {
	for _, src := range []string{
		`<html dir="rtl" style="text-align: match-parent"><body></body></html>`,
		`<style>:root { text-align: match-parent; direction: rtl }</style><div></div>`,
	} {
		doc, err := html.Parse(src)
		if err != nil {
			t.Fatalf("html.Parse: %v", err)
		}
		root := ApplyStylesToDocument(doc, 800, 600)[firstElementChild(doc.Root)]
		wantProperty(t, root, "text-align", "start")
	}
}

// TestTextAlign_MatchParentOnPseudoElement: a pseudo-element's parent is its
// originating element, so it is never the document element, even on the root.
// Blink resolves ::before with the PseudoElement as the element
// (PseudoElement::CustomStyleForLayoutObject, core/dom/pseudo_element.cc:374 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :387 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTextAlign_MatchParentOnPseudoElement(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"on a div", `<html><body><div id="o" style="text-align: start" dir="rtl"></div></body></html>`, "right"},
		{"on the root", `<html id="o" style="text-align: end; direction: rtl"><body></body></html>`, "left"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc, err := html.Parse(c.src)
			if err != nil {
				t.Fatalf("html.Parse: %v", err)
			}
			sheet := mustParseSheet(t, `#o::before { content: "x"; display: block; direction: ltr; text-align: match-parent }`, nil)
			origin := nodeByID(doc.Root, "o")
			styles := ApplyStylesToDocument(doc, 800, 600)
			before := ComputePseudoElementStyle(origin, "before", []*Stylesheet{sheet}, 800, 600, styles[origin])
			wantProperty(t, before, "text-align", c.want)
		})
	}
}

// TestTextAlign_EmptyAfterSubstitution: a var() that substitutes to nothing is
// invalid at computed-value time, so text-align, which is inherited, computes
// to the parent's value; and the whitespace substitution leaves around a
// keyword is not part of it.
func TestTextAlign_EmptyAfterSubstitution(t *testing.T) {
	const th = `<table style="text-align: var(--none,)"><tr><th id="e"><span id="c">x</span></th></tr></table>`
	for _, c := range []struct{ name, src, want string }{
		{"th, inherited start", `<body style="text-align: start">` + th, "center"},
		{"th, inherited end", `<body style="text-align: end">` + th, "end"},
		{"under right", `<body style="text-align: right"><div id="e" style="text-align: var(--none,)"><span id="c">x</span></div>`, "right"},
		{"no parent style", `<html id="e" style="text-align: var(--none,)"><body id="c">`, "start"},
		{"keyword before an empty fallback", `<div id="e" style="text-align: center var(--none,)"><span id="c">x</span></div>`, "center"},
	} {
		t.Run(c.name, func(t *testing.T) {
			styles := cascadeHTML(t, c.src, nil)
			// The computed value is what descendants inherit.
			for _, id := range []string{"e", "c"} {
				if got := computedOrInitial(styleByID(t, styles, id), "text-align"); got != c.want {
					t.Errorf("text-align of #%s = %q, want %q", id, got, c.want)
				}
			}
		})
	}
}
