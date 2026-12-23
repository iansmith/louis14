package text

import "testing"

// The languages hyphens: auto hyphenates, measured in Chrome 158.
func TestHasHyphenation(t *testing.T) {
	for locale, want := range map[string]bool{
		"en": true, "EN-au": true, "de": true, "nb": true, "no": true,
		"fr-CA": true, "am-ET": true, "und-Deva-IN": true,
		"": false, "ja": false, "xx": false, "und": false,
		"mul-ethi": false, "en_US": false,
	} {
		if got := HasHyphenation(locale); got != want {
			t.Errorf("HasHyphenation(%q) = %v, want %v", locale, got, want)
		}
	}
}
