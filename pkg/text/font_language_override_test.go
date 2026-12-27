package text

import (
	"slices"
	"testing"
)

// The language of font-language-override is what HarfBuzz's
// hb_ot_tag_to_language gives for the tag (src/hb-ot-tag.cc:576 @
// 316e8022228475d7cf35c2b08f6acd5ebf93da57, Chrome 159's HarfBuzz), and the
// locale's without one (HarfBuzzShaper's GetLanguageFromFontDescription,
// platform/fonts/shaping/harfbuzz_shaper.cc:864 @
// feb46ee808abee961e9321277b70b55697d3f8ad). HarfBuzz's own language for a
// tag with only one language system ("tr" for TRK) is written in its
// "x-hbot" form, which gives the same system.
func TestGetLanguageFromFontDescription(t *testing.T) {
	turkish := DefaultFontConfig().WithLocale("tr").NewFontForPath("unused")
	cases := []struct {
		name, override, want string
	}{
		{"normal", "", "tr"},
		{"dflt", "dflt", "tr"},
		{"three letters, padded with a space", "TRK", "trk-x-hbot-54524b20"},
		{"four letters", "IPPH", "x-hbot-49505048"},
		{"unknown", "ZZZ", "zzz-x-hbot-5a5a5a20"},
		{"two letters", "QQ", "x-hbot-51512020"},
		{"language of two language systems", "BAL", "krc"},
		{"language with a region", "ZHTM", "zh-MO"},
		{"Moldavian, then Romanian", "MOL", "mo"},
	}
	for _, tc := range cases {
		if got := getLanguageFromFontDescription(turkish.WithLanguageOverride(tc.override)); got != tc.want {
			t.Errorf("%s: language of override %q = %q, want %q", tc.name, tc.override, got, tc.want)
		}
	}
}

// Linux Libertine forms no "fi" ligature in the Turkish language system,
// which font-language-override chooses whatever the locale is
// (css-fonts/font-language-override-01.html).
func TestShapeFontLanguageOverride(t *testing.T) {
	fr := NewFontRegistry()
	path := registerTestFace(t, fr, "LOU1314-Libertine", "../pkg/visualtest/testdata/wpt-css3/css-fonts/support/fonts/LinLibertine_Re-4.7.5.woff", fetchTestFont)
	fc := configWithRegistry(fr)
	english, turkish := fc.NewFontForPath(path), fc.WithLocale("tr").NewFontForPath(path)
	cases := []struct {
		name string
		font *Font
		want int
	}{
		{"normal, English locale", english, 1},
		{"normal, Turkish locale", turkish, 2},
		{"TRK, English locale", english.WithLanguageOverride("TRK"), 2},
		{"ENG, Turkish locale", turkish.WithLanguageOverride("ENG"), 1},
		{"dflt, Turkish locale", turkish.WithLanguageOverride("dflt"), 2},
		{"unknown, Turkish locale", turkish.WithLanguageOverride("ZZZ"), 1},
	}
	// The cases share a shaping cache, in which the override must tell them
	// apart.
	for _, tc := range cases {
		if got := glyphIDs(tc.font.Shape("fi", nil, 32, nil)); len(got) != tc.want {
			t.Errorf("%s: glyphs of fi = %v, want %d", tc.name, got, tc.want)
		}
	}
	if english.WithLanguageOverride("TRK").cacheKeyID() == english.cacheKeyID() {
		t.Error("a Font with a language override has the cache key of the Font without")
	}
}

// HarfBuzz looks for the MOL language system and then for ROM, which a font
// with no MOL system is drawn with (src/hb-ot-tag.cc:576 @
// 316e8022228475d7cf35c2b08f6acd5ebf93da57). Gentium Plus has ROM alone.
func TestShapeFontLanguageOverrideMoldavianFallsBackToRomanian(t *testing.T) {
	fr := NewFontRegistry()
	path := registerTestFace(t, fr, "LOU1314-Gentium", "../pkg/visualtest/testdata/wpt-css3/fonts/GentiumPlus-R.woff", fetchTestFont)
	english := configWithRegistry(fr).NewFontForPath(path)
	shape := func(override string) []uint32 {
		return glyphIDs(english.WithLanguageOverride(override).Shape("şţ", nil, 32, nil))
	}
	romanian := shape("ROM")
	if slices.Equal(romanian, shape("")) {
		t.Fatalf("glyphs under ROM = %v, those of no override", romanian)
	}
	if got := shape("MOL"); !slices.Equal(got, romanian) {
		t.Errorf("glyphs under MOL = %v, want those under ROM, %v", got, romanian)
	}
}
