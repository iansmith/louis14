package text

import (
	"slices"
	"testing"
)

// hyphenationOf returns the Hyphenation of a locale that has a dictionary.
func hyphenationOf(t *testing.T, locale string) *Hyphenation {
	t.Helper()
	h := GetHyphenation(locale)
	if h == nil {
		t.Fatalf("GetHyphenation(%q) = nil", locale)
	}
	return h
}

// The languages hyphens: auto hyphenates, measured in Chrome 158: those of
// HasHyphenation, which have a Hyphenation.
func TestHasHyphenation(t *testing.T) {
	for locale, want := range map[string]bool{
		"en": true, "EN-au": true, "de": true, "De-dE": true, "nb": true,
		"no": true, "fr-CA": true, "am-ET": true, "und-Deva-IN": true,
		"": false, "ja": false, "xx": false, "und": false,
		"mul-ethi": false, "en_US": false, "../LICENSE": false,
	} {
		if got := HasHyphenation(locale); got != want {
			t.Errorf("HasHyphenation(%q) = %v, want %v", locale, got, want)
		}
		if got := GetHyphenation(locale) != nil; got != want {
			t.Errorf("GetHyphenation(%q) != nil is %v, want %v", locale, got, want)
		}
	}
}

// The places, last first as Blink lists them, in bytes. Blink's English,
// German, LeadingSpaces, NonLetters and CapitalizedWords (platform/text/
// hyphenation_test.cc:207-305 @ feb46ee808abee961e9321277b70b55697d3f8ad) are
// among them.
func TestHyphenLocations(t *testing.T) {
	for locale, words := range map[string]map[string][]int{
		"en-us": {
			"example": {4, 2}, "example.": {4, 2}, "(example": {5, 3},
			"eXample": {4, 2}, "regulation": {6, 4, 3},
			"implementation": {10, 8, 5, 2}, "hyphenate!": {6, 2},
			"hyphenation": {7, 6, 2}, "principle": {6, 4}, "engines": {2},
			"deoxyribonucleic": {11, 7, 2},
			" principle":       {7, 5}, "   principle": {9, 7}, "   ": nil,
			"now": nil, "are": nil, "new": nil, "**********": nil, "": nil,
			// A capitalized word is left whole in English.
			"There": nil, "Test": nil, "Hyphenation": nil, "(Example": nil,
		},
		"en-gb": {
			"example": {2}, "principle": {4}, "implementation": {10, 9, 5, 2},
			"Example": nil,
		},
		"de-1996": {
			"Donaudampfschifffahrt": {16, 10, 5, 2},
			// Behind U+201E, three bytes.
			"\u201EDonaudampfschifffahrt": {19, 13, 8, 5},
			"konsonantien":                {8, 5, 3},
			"Konsonantien":                {8, 5, 3},
			// Four UTF-16 units in, five bytes.
			"B\u00E4chlein": {5},
		},
	} {
		h := hyphenationOf(t, locale)
		for word, want := range words {
			if got := h.HyphenLocations(word); !slices.Equal(got, want) {
				t.Errorf("%s HyphenLocations(%q) = %v, want %v", locale, word, got, want)
			}
		}
	}
}

// Blink's HyphenationTest.SetLimits (hyphenation_test.cc:309-349 @ feb46ee8).
func TestHyphenationSetLimits(t *testing.T) {
	// The limits before the hyphen, after it, and of the word.
	limits := func(h *Hyphenation) [3]int {
		return [3]int{h.MinPrefixLength(), h.MinSuffixLength(), h.MinWordLength()}
	}
	h := hyphenationOf(t, "en-us")
	for _, c := range []struct{ set, want [3]int }{
		{[3]int{0, 0, 0}, [3]int{2, 2, 5}},
		{[3]int{0, 0, 6}, [3]int{2, 2, 6}},
		{[3]int{3, 12, 0}, [3]int{3, 12, 15}},
		{[3]int{3, 0, 0}, [3]int{3, 3, 6}},
		{[3]int{0, 12, 0}, [3]int{2, 12, 14}},
	} {
		h.SetLimits(c.set[0], c.set[1], c.set[2])
		if got := limits(h); got != c.want {
			t.Errorf("SetLimits%v gives %v, want %v", c.set, got, c.want)
		}
	}
	// The limits belong to the caller's value, not to the dictionary.
	if got := limits(hyphenationOf(t, "en-us")); got != [3]int{2, 2, 5} {
		t.Errorf("SetLimits changed another Hyphenation of the locale: %v", got)
	}
}

// Blink's HyphenationTest.Limits (hyphenation_test.cc:352-413 @ feb46ee8): the
// three queries on "example", ex-am-ple. first and last are the answers for
// each offset of the word.
func TestHyphenationLimits(t *testing.T) {
	const word = "example"
	all := []int{4, 2}
	allFirst := []int{2, 2, 4, 4, 0, 0, 0}
	allLast := []int{0, 0, 0, 2, 2, 4, 4}
	none := []int{0, 0, 0, 0, 0, 0, 0}
	for _, c := range []struct {
		prefix, suffix, min int
		locations           []int
		first, last         []int
	}{
		{0, 0, 0, all, allFirst, allLast},
		{2, 3, 0, all, allFirst, allLast},
		{3, 0, 0, []int{4}, []int{4, 4, 4, 4, 0, 0, 0}, []int{0, 0, 0, 0, 0, 4, 4}},
		{0, 4, 0, []int{2}, []int{2, 2, 0, 0, 0, 0, 0}, []int{0, 0, 0, 2, 2, 2, 2}},
		{3, 4, 0, nil, none, none},
		{0, 0, 7, all, allFirst, allLast},
		{0, 0, 8, nil, none, none},
	} {
		h := hyphenationOf(t, "en-us")
		h.SetLimits(c.prefix, c.suffix, c.min)
		var first, last []int
		for i := range len(word) {
			first = append(first, h.FirstHyphenLocation(word, i))
			last = append(last, h.LastHyphenLocation(word, i))
		}
		if got := h.HyphenLocations(word); !slices.Equal(got, c.locations) {
			t.Errorf("limits %d, %d, %d: HyphenLocations = %v, want %v", c.prefix, c.suffix, c.min, got, c.locations)
		}
		if !slices.Equal(first, c.first) {
			t.Errorf("limits %d, %d, %d: FirstHyphenLocation = %v, want %v", c.prefix, c.suffix, c.min, first, c.first)
		}
		if !slices.Equal(last, c.last) {
			t.Errorf("limits %d, %d, %d: LastHyphenLocation = %v, want %v", c.prefix, c.suffix, c.min, last, c.last)
		}
	}
	// LeadingSpaces (hyphenation_test.cc:207-230).
	h := hyphenationOf(t, "en-us")
	for _, c := range []struct {
		word         string
		before, want int
	}{{" principle", 6, 5}, {"   principle", 8, 7}, {"   ", 3, 0}} {
		if got := h.LastHyphenLocation(c.word, c.before); got != c.want {
			t.Errorf("LastHyphenLocation(%q, %d) = %d, want %d", c.word, c.before, got, c.want)
		}
	}
}
