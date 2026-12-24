package text

// getFallbackFontFamily is GetFallbackFontFamily
// (platform/fonts/alternate_font_family.h:107-124 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the family of the last resort
// font of a description with this generic family, "" for the system default
// font.
func getFallbackFontFamily(genericFamily genericFamilyType) string {
	switch genericFamily {
	case kSansSerifFamily:
		return "sans-serif"
	case kSerifFamily:
		return "serif"
	case kMonospaceFamily:
		return "monospace"
	case kCursiveFamily:
		return "cursive"
	case kFantasyFamily:
		return "fantasy"
	}
	return ""
}
