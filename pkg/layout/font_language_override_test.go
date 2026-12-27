package layout

import (
	"testing"

	"louis14/pkg/text"
)

// The Font of a style has its font-language-override: Libertine's "fi" is
// two glyphs, not its ligature, in the Turkish language system
// (css-fonts/font-language-override-01.html).
func TestResolveFontFontLanguageOverride(t *testing.T) {
	fonts := text.DefaultFontConfig()
	fonts.Registry = text.NewFontRegistry()
	registerTestFont(t, fonts, "LOU1314", "../pkg/visualtest/testdata/wpt-css3/css-fonts/support/fonts/LinLibertine_Re-4.7.5.woff")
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

// Text with another font-language-override is shaped apart, as the override is
// part of the FontDescription (equalFont).
func TestShapeText_FontLanguageOverride(t *testing.T) {
	fonts := notoSerifFonts(t)
	for _, c := range []struct{ name, content, want string }{
		{"the same override", `<span style="font-language-override:'DEU'">ff<span>i</span></span>`, "1 0"},
		{"another override", `ff<span style="font-language-override:'DEU'">i</span>`, "1 1"},
	} {
		if got := glyphCounts(collectShapedItems(t, fonts, "", c.content)); got != c.want {
			t.Errorf("%s: glyphs per item %q, want %q", c.name, got, c.want)
		}
	}
}
