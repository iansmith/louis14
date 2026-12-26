package text

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Hyphenation is where the words of a locale may be hyphenated, within the
// limits of one style. It mirrors blink::Hyphenation and HyphenationMinikin
// (platform/text/hyphenation.h; hyphenation/hyphenation_minikin.cc).
//
// Blink's LayoutLocale keeps one for each locale and sets the limits of a
// style on it before each use. Here each caller has its own, and the
// dictionary behind them is shared.
//
// A file:line below is of platform/text/, at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and at
// feb46ee808abee961e9321277b70b55697d3f8ad. The limits count UTF-16 units, as
// Blink's do; the locations in a word are byte offsets.
type Hyphenation struct {
	dictionary               *hyphenator
	hyphenateCapitalizedWord bool

	minPrefixLength, minSuffixLength, minWordLength int
}

// The limits css-text-4 suggests (hyphenation.h:69-71).
const (
	hyphenationDefaultMinPrefixLength = 2
	hyphenationDefaultMinSuffixLength = 2
	hyphenationDefaultMinWordLength   = 5
)

// GetHyphenation returns the Hyphenation of locale, with the default limits, or
// nil if locale has no dictionary. It is LayoutLocale::GetHyphenation
// (layout_locale.cc:322 @ a9f50e52; :332 @ feb46ee8) with
// Hyphenation::PlatformGetHyphenation (hyphenation/hyphenation_minikin.cc:285
// @ a9f50e52; :286 @ feb46ee8).
func GetHyphenation(locale string) *Hyphenation {
	mapped := mapHyphenationLocale(locale)
	load := hyphenationDictionaries()[mapped]
	if load == nil {
		return nil
	}
	dictionary := load()
	if dictionary == nil {
		return nil
	}
	h := &Hyphenation{
		dictionary: dictionary,
		// Capitalized words are not hyphenated in English
		// (Hyphenation::Initialize, hyphenation.cc:12 @ a9f50e52; :13 @
		// feb46ee8).
		hyphenateCapitalizedWord: !strings.HasPrefix(mapped, "en"),
	}
	h.SetLimits(0, 0, 0)
	return h
}

// SetLimits sets the fewest characters before a hyphen, after it, and in a
// word that is hyphenated; 0 is auto. A suffix that is auto is as long as a
// prefix that is not (hyphenation.cc:18 @ a9f50e52; :19 @ feb46ee8).
func (h *Hyphenation) SetLimits(minPrefixLength, minSuffixLength, minWordLength int) {
	h.minPrefixLength = cmp.Or(minPrefixLength, hyphenationDefaultMinPrefixLength)
	h.minSuffixLength = cmp.Or(minSuffixLength, minPrefixLength, hyphenationDefaultMinSuffixLength)
	h.minWordLength = max(cmp.Or(minWordLength, hyphenationDefaultMinWordLength),
		h.minPrefixLength+h.minSuffixLength)
}

// MinPrefixLength is the fewest characters before a hyphen.
func (h *Hyphenation) MinPrefixLength() int { return h.minPrefixLength }

// MinSuffixLength is the fewest characters after a hyphen.
func (h *Hyphenation) MinSuffixLength() int { return h.minSuffixLength }

// MinWordLength is the fewest characters of a word that is hyphenated.
func (h *Hyphenation) MinWordLength() int { return h.minWordLength }

// shouldHyphenateWord is Hyphenation::ShouldHyphenateWord (hyphenation.h:50).
func (h *Hyphenation) shouldHyphenateWord(word []uint16) bool {
	return len(word) >= h.minWordLength &&
		(h.hyphenateCapitalizedWord || !unicode.IsUpper(rune(word[0])))
}

// HyphenLocations returns where word may be hyphenated, the last location
// first. The spaces and punctuation around the word are not part of it
// (HyphenationMinikin::HyphenLocations, hyphenation/hyphenation_minikin.cc:166
// @ a9f50e52; :167 @ feb46ee8).
func (h *Hyphenation) HyphenLocations(word string) []int {
	trimmed, leading := wordToHyphenate(word)
	units := make([]uint16, 0, len(trimmed))
	// offsets has the byte offset in word of the character of each unit.
	offsets := make([]int, 0, len(trimmed))
	for i, r := range trimmed {
		units = utf16.AppendRune(units, r)
		for len(offsets) < len(units) {
			offsets = append(offsets, leading+i)
		}
	}
	if !h.shouldHyphenateWord(units) {
		return nil
	}
	result := h.dictionary.hyphenate(units)
	var locations []int
	for i := len(units) - h.minSuffixLength; i >= h.minPrefixLength; i-- {
		if result[i] != 0 {
			locations = append(locations, offsets[i])
		}
	}
	return locations
}

// LastHyphenLocation returns the last location word may be hyphenated at before
// beforeIndex, or 0 if there is none (HyphenationMinikin::LastHyphenLocation,
// hyphenation/hyphenation_minikin.cc:139 @ a9f50e52; :140 @ feb46ee8).
func (h *Hyphenation) LastHyphenLocation(word string, beforeIndex int) int {
	for _, location := range h.HyphenLocations(word) {
		if location < beforeIndex {
			return location
		}
	}
	return 0
}

// FirstHyphenLocation returns the first location word may be hyphenated at
// after afterIndex, or 0 if there is none (hyphenation.cc:40 @ a9f50e52; :41 @
// feb46ee8).
func (h *Hyphenation) FirstHyphenLocation(word string, afterIndex int) int {
	for _, location := range slices.Backward(h.HyphenLocations(word)) {
		if location > afterIndex {
			return location
		}
	}
	return 0
}
