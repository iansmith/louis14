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
// originating element.
func TestTextAlign_MatchParentOnPseudoElement(t *testing.T) {
	doc, err := html.Parse(`<html><body><div id="host" style="text-align: start" dir="rtl"></div></body></html>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	sheet := mustParseSheet(t, `#host::before { content: "x"; display: block; direction: ltr; text-align: match-parent }`, nil)
	host := nodeByID(doc.Root, "host")
	styles := ApplyStylesToDocument(doc, 800, 600)
	before := ComputePseudoElementStyle(host, "before", []*Stylesheet{sheet}, 800, 600, styles[host])
	wantProperty(t, before, "text-align", "right")
}
