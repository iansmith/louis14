package layout

import (
	"os"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text"
)

// The Font of a style has its font-language-override: Libertine's "fi" is
// two glyphs, not its ligature, in the Turkish language system
// (css-fonts/font-language-override-01.html).
func TestResolveFontFontLanguageOverride(t *testing.T) {
	fonts := text.DefaultFontConfig()
	fonts.Registry = text.NewFontRegistry()
	if _, err := fonts.Registry.RegisterFontFace(css.FontFaceRule{Family: "LOU1314"}, "LinLibertine_Re-4.7.5.woff", func(url string) ([]byte, error) {
		return os.ReadFile("../visualtest/testdata/wpt-css3/css-fonts/support/fonts/" + url)
	}); err != nil {
		t.Fatal(err)
	}
	glyphs := func(props ...string) int {
		style := makeStyle(append([]string{"font-family", "LOU1314"}, props...)...)
		return resolveFont(style, fonts).Shape("fi", nil, 32, nil).NumGlyphs()
	}
	if got := glyphs(); got != 1 {
		t.Fatalf("test premise: fi shapes to %d glyphs, want the ligature", got)
	}
	if got := glyphs("font-language-override", `"TRK"`); got != 2 {
		t.Errorf(`font-language-override: "TRK" shapes fi to %d glyphs, want 2`, got)
	}
}
