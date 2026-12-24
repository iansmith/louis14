package text

import (
	"strings"
	"unicode/utf8"
)

// genericFamilyType is FontDescription::GenericFamilyType
// (platform/fonts/font_description.h:73-82 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :71-80 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type genericFamilyType uint8

const (
	kNoFamily genericFamilyType = iota
	kStandardFamily
	kWebkitBodyFamily
	kSerifFamily
	kSansSerifFamily
	kMonospaceFamily
	kCursiveFamily
	kFantasyFamily
)

// convertGenericFamily is ConvertGenericFamily
// (core/css/resolver/style_builder_converter.cc:448-466 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :445-463 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the generic family a keyword
// of font-family names, kNoFamily for any other entry. A keyword is matched
// as CSS matches one, without regard to the case of ASCII letters.
func convertGenericFamily(keyword string) genericFamilyType {
	// A letter outside ASCII that folds to an ASCII one (U+017F, U+212A)
	// is no letter of a keyword.
	if strings.IndexFunc(keyword, func(r rune) bool { return r >= utf8.RuneSelf }) >= 0 {
		return kNoFamily
	}
	switch strings.ToLower(keyword) {
	case "-webkit-body":
		return kWebkitBodyFamily
	case "serif":
		return kSerifFamily
	case "sans-serif":
		return kSansSerifFamily
	case "cursive":
		return kCursiveFamily
	case "fantasy":
		return kFantasyFamily
	case "monospace":
		return kMonospaceFamily
	}
	return kNoFamily
}

// genericFamilyOf returns FontDescription::GenericFamily of a font-family
// value, given as its entries (css.SplitTopLevelCommas): the generic family
// of the last entry that is one of convertGenericFamily's keywords,
// kNoFamily without one.
// StyleBuilderConverterBase::ConvertFontFamily walks the list from its end
// and keeps the first generic family it meets
// (style_builder_converter.cc:530-570 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :527-567 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a quoted entry is a family
// name, which has none (ConvertFontFamilyName, :468-506 and :465-503).
//
// Blink converts the value once, in the style resolver, and keeps the
// result on the FontDescription. Here the FontFallbackList is handed the
// value as the style has it, entries quoted as they were declared, and reads
// the generic family from that. kStandardFamily, which Blink gives the
// initial font-family (css.InitialFontFamily), is kNoFamily here: the two
// are one case wherever the generic family is read (getFallbackFontFamily).
func genericFamilyOf(entries []string) genericFamilyType {
	for i := len(entries) - 1; i >= 0; i-- {
		if genericFamily := convertGenericFamily(entries[i]); genericFamily != kNoFamily {
			return genericFamily
		}
	}
	return kNoFamily
}
