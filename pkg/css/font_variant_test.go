package css

import (
	"maps"
	"testing"
)

// TestFontVariantShorthand: font-variant is a shorthand that sets every
// font-variant-* longhand, the omitted ones to normal. Mirrors Blink's
// FontVariant::ParseShorthand (core/css/properties/shorthands/
// shorthands_custom.cc:3307-3445 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// WPT css-fonts/font-variant-01, font-variant-02.
func TestFontVariantShorthand(t *testing.T) {
	longhands := func(over map[string]string) map[string]string {
		m := map[string]string{
			"font-variant-ligatures":  "normal",
			"font-variant-caps":       "normal",
			"font-variant-alternates": "normal",
			"font-variant-numeric":    "normal",
			"font-variant-east-asian": "normal",
			"font-variant-position":   "normal",
			"font-variant-emoji":      "normal",
		}
		maps.Copy(m, over)
		return m
	}
	tests := []struct {
		value string
		want  map[string]string // nil: the declaration is invalid and dropped
	}{
		{"normal", longhands(nil)},
		{"none", longhands(map[string]string{"font-variant-ligatures": "none"})},
		{"NORMAL", longhands(nil)},
		{"small-caps", longhands(map[string]string{"font-variant-caps": "small-caps"})},
		{"Small-Caps", longhands(map[string]string{"font-variant-caps": "small-caps"})},
		{"super", longhands(map[string]string{"font-variant-position": "super"})},
		{"emoji", longhands(map[string]string{"font-variant-emoji": "emoji"})},
		{
			"ruby sub oldstyle-nums no-common-ligatures jis78 all-petite-caps styleset(a, b) historical-forms ordinal",
			longhands(map[string]string{
				"font-variant-ligatures": "no-common-ligatures",
				"font-variant-caps":      "all-petite-caps",
				// FontVariantAlternatesParser::FinalizeValue's order:
				// historical-forms before styleset().
				"font-variant-alternates": "historical-forms styleset(a, b)",
				"font-variant-numeric":    "oldstyle-nums ordinal",
				// FontVariantEastAsianParser::FinalizeValue's order: form,
				// width, ruby.
				"font-variant-east-asian": "jis78 ruby",
				"font-variant-position":   "sub",
			}),
		},
		// normal and none stand alone.
		{"normal small-caps", nil},
		{"small-caps normal", nil},
		{"none small-caps", nil},
		// One value of each group.
		{"small-caps all-small-caps", nil},
		{"sub super", nil},
		{"text emoji", nil},
		{"common-ligatures no-common-ligatures", nil},
		{"lining-nums oldstyle-nums", nil},
		{"jis78 simplified", nil},
		{"styleset(a) styleset(b)", nil},
		// swash() takes one name.
		{"swash(a, b)", nil},
		{"styleset()", nil},
		{"potato", nil},
		{"small-caps potato", nil},
		{"", nil},
	}
	for _, tt := range tests {
		got := parseDeclarations("font-variant: " + tt.value).Declarations
		if !maps.Equal(got, tt.want) {
			t.Errorf("font-variant: %s:\n got %v\nwant %v", tt.value, got, tt.want)
		}
	}
}

// TestFontVariantShorthand_InvalidKeepsEarlier: an invalid font-variant
// leaves an earlier declaration's longhands in place.
func TestFontVariantShorthand_InvalidKeepsEarlier(t *testing.T) {
	got := parseDeclarations("font-variant-caps: unicase; font-variant: small-caps potato").Declarations
	if want := map[string]string{"font-variant-caps": "unicase"}; !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestFontVariantLonghands: the grammar of each font-variant-* longhand,
// the cases of WPT css-fonts/support/js/font-variant-features.js and more.
// Mirrors Blink's FontVariantCaps/EastAsian/Ligatures/Numeric::
// ParseSingleValue (core/css/properties/longhands/longhands_custom.cc:
// 4606-4725 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and the keyword
// properties font-variant-position and font-variant-emoji (core/css/parser/
// css_parser_fast_paths.cc:1599-1604 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). want is the stored value, "" for
// an invalid declaration.
func TestFontVariantLonghands(t *testing.T) {
	tests := []struct{ prop, value, want string }{
		{"font-variant-caps", "normal", "normal"},
		{"font-variant-caps", "Titling-Caps", "titling-caps"},
		{"font-variant-caps", "normal small-caps", ""},
		{"font-variant-caps", "small-caps potato", ""},
		{"font-variant-caps", "small-caps petite-caps", ""},
		{"font-variant-caps", "small-cap", ""},
		{"font-variant-caps", "var(--x)", "var(--x)"},
		{"font-variant-caps", "inherit", "inherit"},

		{"font-variant-emoji", "normal", "normal"},
		{"font-variant-emoji", "Emoji", "emoji"},
		{"font-variant-emoji", "unicode", "unicode"},
		{"font-variant-emoji", "potato", ""},
		{"font-variant-emoji", "text emoji", ""},
		{"font-variant-emoji", "var(--x)", "var(--x)"},
		{"font-variant-emoji", "inherit", "inherit"},

		{"font-variant-east-asian", "normal", "normal"},
		{"font-variant-east-asian", "jis78 full-width ruby", "jis78 full-width ruby"},
		// Stored in FinalizeValue's order: form, width, ruby.
		{"font-variant-east-asian", "ruby simplified", "simplified ruby"},
		{"font-variant-east-asian", "RUBY proportional-width Jis04", "jis04 proportional-width ruby"},
		{"font-variant-east-asian", "ruby normal", ""},
		{"font-variant-east-asian", "normal ruby", ""},
		{"font-variant-east-asian", "jis90 jis04", ""},
		{"font-variant-east-asian", "simplified traditional", ""},
		{"font-variant-east-asian", "full-width proportional-width", ""},
		{"font-variant-east-asian", "ruby simplified ruby", ""},
		{"font-variant-east-asian", "jis78 ruby simplified", ""},
		{"font-variant-east-asian", "none", ""},
		{"font-variant-east-asian", "var(--x)", "var(--x)"},

		{"font-variant-ligatures", "normal", "normal"},
		{"font-variant-ligatures", "none", "none"},
		{"font-variant-ligatures", "historical-ligatures no-common-ligatures", "historical-ligatures no-common-ligatures"},
		{"font-variant-ligatures", "Common-Ligatures NO-contextual", "common-ligatures no-contextual"},
		{"font-variant-ligatures", "common-ligatures normal", ""},
		{"font-variant-ligatures", "common-ligatures none", ""},
		{"font-variant-ligatures", "none common-ligatures", ""},
		{"font-variant-ligatures", "common-ligatures no-common-ligatures", ""},
		{"font-variant-ligatures", "common-ligatures common-ligatures", ""},
		{"font-variant-ligatures", "no-historical-ligatures historical-ligatures", ""},
		{"font-variant-ligatures", "no-contextual contextual", ""},
		{"font-variant-ligatures", "no-discretionary-ligatures discretionary-ligatures", ""},
		{"font-variant-ligatures", "common-ligatures no-discretionary-ligatures no-common-ligatures", ""},
		{"font-variant-ligatures", "unset", "unset"},

		{"font-variant-numeric", "normal", "normal"},
		{"font-variant-numeric", "proportional-nums slashed-zero diagonal-fractions oldstyle-nums ordinal", "proportional-nums slashed-zero diagonal-fractions oldstyle-nums ordinal"},
		{"font-variant-numeric", "Tabular-Nums", "tabular-nums"},
		{"font-variant-numeric", "lining-nums normal", ""},
		{"font-variant-numeric", "lining-nums oldstyle-nums", ""},
		{"font-variant-numeric", "lining-nums normal slashed-zero ordinal", ""},
		{"font-variant-numeric", "proportional-nums tabular-nums", ""},
		{"font-variant-numeric", "diagonal-fractions stacked-fractions", ""},
		{"font-variant-numeric", "slashed-zero diagonal-fractions slashed-zero", ""},
		{"font-variant-numeric", "lining-nums slashed-zero diagonal-fractions oldstyle-nums", ""},
		{"font-variant-numeric", "ordinal ordinal", ""},

		{"font-variant-position", "normal", "normal"},
		{"font-variant-position", "sub", "sub"},
		{"font-variant-position", "SUPER", "super"},
		{"font-variant-position", "super sub", ""},
		{"font-variant-position", "subscript", ""},
	}
	for _, tt := range tests {
		got := parseDeclarations(tt.prop + ": " + tt.value).Declarations
		want := map[string]string{}
		if tt.want != "" {
			want[tt.prop] = tt.want
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: %s: got %v, want %v", tt.prop, tt.value, got, want)
		}
	}
}

func TestGetFontVariantEmoji(t *testing.T) {
	for value, want := range map[string]FontVariantEmoji{
		"":        FontVariantEmojiNormal,
		"normal":  FontVariantEmojiNormal,
		"text":    FontVariantEmojiText,
		"emoji":   FontVariantEmojiEmoji,
		"unicode": FontVariantEmojiUnicode,
		"UNICODE": FontVariantEmojiUnicode,
	} {
		s := NewStyle()
		if value != "" {
			s.Set("font-variant-emoji", value)
		}
		if got := s.GetFontVariantEmoji(); got != want {
			t.Errorf("font-variant-emoji: %q = %v, want %v", value, got, want)
		}
	}
}
