package css

import (
	"fmt"
	"testing"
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
		"white-space: attr(data-ws)":                                {"white-space", "pre"},
		"--w: attr(data-ws); white-space: var(--w)":                 {"white-space", "pre"},
		"text-wrap: attr(data-wrap)":                                {"text-wrap-style", "balance"},
		"--n: attr(data-len type(<length>)); margin: var(--n)":      {"margin-left", "9px"},
		"tab-size: var(--none, attr(data-none type(<integer>)))":    {"tab-size", "3"},
		"white-space: attr(data-none)":                              {"white-space", "pre-line"},
		"white-space: attr(data-none, nowrap)":                      {"white-space", "nowrap"},
	} {
		t.Run(declared, func(t *testing.T) {
			styles := cascadeHTML(t, fmt.Sprintf(
				`<div style="tab-size: 3; white-space: pre-line"><p id="t" data-len="9px" data-int="5" data-ws="pre" data-wrap="balance" style="%s">x</p></div>`, declared), nil)
			s := styleByID(t, styles, "t")
			if got, _ := s.Get(want.property); got != want.computed {
				t.Errorf("%s = %q, want %q", want.property, got, want.computed)
			}
			assertNoPendingSubstitution(t, "<p>", s)
		})
	}
}
