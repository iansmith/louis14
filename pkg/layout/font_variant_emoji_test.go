package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text"
)

// The Font of a style has its font-variant-emoji: a digit, an emoji
// character, comes from the colour emoji font with emoji and from the list's
// with normal (css-fonts/font-variant-emoji-5.html).
func TestResolveFontFontVariantEmoji(t *testing.T) {
	path := func(props ...string) string {
		style := makeStyle(append([]string{"font-family", "serif"}, props...)...)
		runs := resolveFont(style, text.DefaultFontConfig()).Shape("1", nil, 20, nil).Runs
		if len(runs) != 1 {
			t.Fatalf("%v: %d runs, want 1", props, len(runs))
		}
		return runs[0].FontPath
	}
	normal := path()
	if got := path("font-variant-emoji", "emoji"); got == normal {
		t.Errorf("font-variant-emoji: emoji shapes 1 with %s, the font of normal", got)
	}
	if got := path("font-variant-emoji", "text"); got != normal {
		t.Errorf("font-variant-emoji: text shapes 1 with %s, want %s", got, normal)
	}
}

// font-variant-emoji applies to ::first-line (valid_for_first_line, core/css/
// css_properties.json5:1901-1916 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestMergeFirstLineStyle_FontVariantEmoji(t *testing.T) {
	merged := mergeFirstLineStyle(makeStyle(), makeStyle("font-variant-emoji", "emoji"), text.DefaultFontConfig())
	if got := merged.GetFontVariantEmoji(); got != css.FontVariantEmojiEmoji {
		t.Errorf("font-variant-emoji of the first line = %v, want %v", got, css.FontVariantEmojiEmoji)
	}
}
