package text

// FontVariantCaps is FontDescription::FontVariantCaps (platform/fonts/
// font_description.h:97-105 @ feb46ee808abee961e9321277b70b55697d3f8ad): the
// value of font-variant-caps.
type FontVariantCaps uint8

const (
	FontVariantCapsNormal FontVariantCaps = iota
	FontVariantCapsSmallCaps
	FontVariantCapsAllSmallCaps
	FontVariantCapsPetiteCaps
	FontVariantCapsAllPetiteCaps
	FontVariantCapsUnicase
	FontVariantCapsTitlingCaps
)
