package css

import (
	"maps"
	"testing"
)

// fontLonghands reads the longhands of a `font` value that these tests name.
func fontLonghands(s *Style) [3]string {
	var got [3]string
	for i, p := range []string{"font-size", "line-height", "font-family"} {
		got[i], _ = s.Get(p)
	}
	return got
}

// TestFontShorthandSlashWhitespace pins that the `/` between font-size and
// line-height takes white space on either side, and that a math function's
// own spaces and slashes don't end the size or the line-height (ConsumeFont
// calls ConsumeSlashIncludingWhitespace, core/css/properties/shorthands/
// shorthands_custom.cc:3253 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :3373 @ feb46ee808abee961e9321277b70b55697d3f8ad). WPT css-text
// line-break-anywhere-001 and others write `font: 25px / 1 Ahem`.
func TestFontShorthandSlashWhitespace(t *testing.T) {
	for _, c := range []struct {
		font string
		want [3]string // font-size, line-height, font-family
	}{
		{"25px/1 Ahem", [3]string{"25px", "1", "Ahem"}},
		{"25px / 1 Ahem", [3]string{"25px", "1", "Ahem"}},
		{"25px /1 Ahem", [3]string{"25px", "1", "Ahem"}},
		{"25px/ 1 Ahem", [3]string{"25px", "1", "Ahem"}},
		{"25px\n/\t1 Ahem", [3]string{"25px", "1", "Ahem"}},
		{"bold 32px / 40px Ahem, serif", [3]string{"32px", "40px", "Ahem, serif"}},
		{"32px / 150% Ahem,serif", [3]string{"32px", "150%", "Ahem, serif"}},
		{"32px / NORMAL Times   New Roman", [3]string{"32px", "NORMAL", "Times New Roman"}},
		{`12px / 1 "Foo / Bar", serif`, [3]string{"12px", "1", `"Foo / Bar", serif`}},
		{`12px / 1 Foo\,Bar\/Baz`, [3]string{"12px", "1", `Foo\,Bar\/Baz`}},
		{"calc(1px + 2px) / 1.2 serif", [3]string{"calc(1px + 2px)", "1.2", "serif"}},
		{"calc(20px / 2)/calc(40px / 2) serif", [3]string{"calc(20px / 2)", "calc(40px / 2)", "serif"}},
		// -webkit-calc() is calc(), and function names take either case.
		{"16px / -webkit-calc(10px + 2px) serif", [3]string{"16px", "-webkit-calc(10px + 2px)", "serif"}},
		{"16px/CALC(10px + 2px) serif", [3]string{"16px", "CALC(10px + 2px)", "serif"}},
		// A quoted family name keeps its spaces.
		{`12px / 1 "A  B"`, [3]string{"12px", "1", `"A  B"`}},
		// Get substitutes env(): the fallback shows it was one value.
		{"12px / env(x, 30px) serif", [3]string{"12px", "30px", "serif"}},
	} {
		if got := fontLonghands(ParseInlineStyle("font: "+c.font, &ParserContext{})); got != c.want {
			t.Errorf("font: %q: got %q, want %q", c.font, got, c.want)
		}
	}
}

// A slash with no line-height after it, a value with no family, or a delimiter
// where the size or the family should start, is invalid: ConsumeFont returns
// false (shorthands_custom.cc:3239-3286 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the declaration sets no
// longhand and an earlier one stands.
func TestFontShorthandInvalid(t *testing.T) {
	const earlier = "font: 20px/2 monospace"
	want := ParseInlineStyle(earlier, &ParserContext{}).Properties
	for _, font := range []string{
		"25px / Ahem",
		"25px/ serif",
		"25px / Times New Roman",
		"25px /",
		"25px / 1",
		"25px // 1 serif",
		"25px / -1 serif",
		"25px / -2px serif",
		"25px / , serif",
		"/ 1 serif",
		"25px / 1 / serif",
		"25px,serif",
		"25px, serif",
		"25px/1, serif",
		", serif",
	} {
		// italic and bold would show if the invalid declaration set any
		// longhand.
		got := ParseInlineStyle(earlier+"; font: italic bold "+font, &ParserContext{}).Properties
		if !maps.Equal(got, want) {
			t.Errorf("font: %q: got %v, want the earlier declaration's %v", font, got, want)
		}
	}
}

// ConsumeFont accepts these values. louis14 does not read their keywords or
// family fully, so the family must not take the other longhands with it.
func TestFontShorthandUnreadFamilyKeepsLonghands(t *testing.T) {
	for _, c := range []struct{ font, property, want string }{
		{"bold italic 16px serif", "font-weight", "bold"},
		{"bold normal 16px serif", "font-weight", "bold"},
		{`16px env(x, "Source Sans 3")`, "font-size", "16px"},
		{"16px Icon Sans", "font-size", "16px"},
		{`16px \31 23`, "font-size", "16px"},
	} {
		got, _ := ParseInlineStyle("font: "+c.font, &ParserContext{}).Get(c.property)
		if got != c.want {
			t.Errorf("font: %q: %s = %q, want %q", c.font, c.property, got, c.want)
		}
	}
}

// A var() value is tokenised the same once it is substituted.
func TestFontShorthandSlashWhitespaceAfterVar(t *testing.T) {
	styles := cascadeHTML(t, `<style>
		div { --size: 25px; font: var(--size) / 2 Ahem; }
	</style><div id="t"></div>`, nil)
	got := fontLonghands(styleByID(t, styles, "t"))
	if want := ([3]string{"25px", "2", "Ahem"}); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
