package css

import (
	"testing"

	"louis14/pkg/html"
)

// TestPseudoElementFontLanguageOverride checks that a ::first-letter,
// ::first-line or ::marker rule's font-language-override is dropped, the reset
// by the font shorthand included, so the pseudo-element keeps the one it
// inherits. computePseudoElementStyle's filter cites Blink.
func TestPseudoElementFontLanguageOverride(t *testing.T) {
	for _, pseudo := range []string{"first-letter", "first-line", "marker"} {
		for _, tc := range []struct {
			name, element, rule, want string
		}{
			{"declared, normal element", "", "font-language-override: 'ROM'", ""},
			{"declared, element's kept", "font-language-override: 'MOL'", "font-language-override: 'ROM'", "MOL"},
			{"declared normal", "font-language-override: 'MOL'", "font-language-override: normal", "MOL"},
			{"important", "font-language-override: 'MOL'", "font-language-override: 'ROM' !important", "MOL"},
			{"font shorthand", "font-language-override: 'MOL'", "font: 10px serif", "MOL"},
		} {
			doc, err := html.Parse(`<style>#d { display: list-item; ` + tc.element + ` }
#d::` + pseudo + ` { ` + tc.rule + ` }</style><div id="d">x</div>`)
			if err != nil {
				t.Fatalf("html.Parse: %v", err)
			}
			styles := ApplyStylesToDocument(doc, 800, 600)
			node := doc.Root.ElementByID("d")
			style := ComputePseudoElementStyle(node, pseudo, ParseDocumentStylesheets(doc), 800, 600, styles[node])
			if got := style.GetFontLanguageOverride(); got != tc.want {
				t.Errorf("::%s, %s: GetFontLanguageOverride() = %q, want %q", pseudo, tc.name, got, tc.want)
			}
		}
	}
}
