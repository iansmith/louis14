package css

import (
	"testing"

	"louis14/pkg/html"
)

// TestPseudoElementFontLanguageOverride checks that a ::first-letter,
// ::first-line or ::marker pseudo-element keeps the font-language-override it
// inherits, whatever its own rules declare: the property itself, the reset of
// it by the font or all shorthand, or an animation of it.
// computePseudoElementStyle cites Blink.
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
			{"all shorthand", "font-language-override: 'MOL'", "all: initial", "MOL"},
			{"important all shorthand", "font-language-override: 'MOL'", "all: initial !important", "MOL"},
			{"animation", "font-language-override: 'MOL'", "animation: k 10s", "MOL"},
		} {
			doc, err := html.Parse(`<style>@keyframes k { from, to { font-language-override: 'ROM' } }
#d { display: list-item; ` + tc.element + ` }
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
