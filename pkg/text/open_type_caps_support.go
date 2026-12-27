package text

import (
	"math"
	"slices"

	"github.com/go-text/typesetting/font/opentype/tables"
	"github.com/go-text/typesetting/language"

	"mazarin/textshape"
)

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

var (
	smcpTag = [4]byte{'s', 'm', 'c', 'p'}
	c2scTag = [4]byte{'c', '2', 's', 'c'}
	pcapTag = [4]byte{'p', 'c', 'a', 'p'}
	c2pcTag = [4]byte{'c', '2', 'p', 'c'}
	unicTag = [4]byte{'u', 'n', 'i', 'c'}
	titlTag = [4]byte{'t', 'i', 't', 'l'}
)

// features are the font features of the value, in the order Blink puts them in
// front of the others (CapsFeatureSettingsScopedOverlay::OverlayCapsFeatures,
// platform/fonts/shaping/harfbuzz_shaper.cc:824-852 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (caps FontVariantCaps) features() []textshape.FontFeature {
	switch caps {
	case FontVariantCapsSmallCaps:
		return []textshape.FontFeature{{Tag: smcpTag, Value: 1}}
	case FontVariantCapsAllSmallCaps:
		return []textshape.FontFeature{{Tag: c2scTag, Value: 1}, {Tag: smcpTag, Value: 1}}
	case FontVariantCapsPetiteCaps:
		return []textshape.FontFeature{{Tag: pcapTag, Value: 1}}
	case FontVariantCapsAllPetiteCaps:
		return []textshape.FontFeature{{Tag: c2pcTag, Value: 1}, {Tag: pcapTag, Value: 1}}
	case FontVariantCapsUnicase:
		return []textshape.FontFeature{{Tag: unicTag, Value: 1}}
	case FontVariantCapsTitlingCaps:
		return []textshape.FontFeature{{Tag: titlTag, Value: 1}}
	}
	return nil
}

// capsFontSupport is OpenTypeCapsSupport::FontSupport (platform/fonts/
// opentype/open_type_caps_support.h:52-56 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type capsFontSupport uint8

const (
	capsFontSupportFull     capsFontSupport = iota
	capsFontSupportFallback                 // to smcp, or smcp and c2sc
	capsFontSupportNone
)

// capsSynthesis is OpenTypeCapsSupport::CapsSynthesis (platform/fonts/
// opentype/open_type_caps_support.h:58-63 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the letters to make small
// capitals of.
type capsSynthesis uint8

const (
	capsSynthesisNone capsSynthesis = iota
	capsSynthesisLowerToSmallCaps
	capsSynthesisUpperToSmallCaps
	capsSynthesisBothToSmallCaps
)

// openTypeCapsSupport says how a font sets text of one script in a
// font-variant-caps: with its features, with those of another value, or with
// synthesized small capitals. Mirrors OpenTypeCapsSupport (platform/fonts/
// opentype/open_type_caps_support.h:18 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The zero value is for
// font-variant-caps: normal.
type openTypeCapsSupport struct {
	requestedCaps             FontVariantCaps
	syntheticSmallCapsAllowed bool
	fontSupport               capsFontSupport
	capsSynthesis             capsSynthesis
}

// newOpenTypeCapsSupport returns what the font at fontPath, in size, has for
// script (the constructor and DetermineFontSupport, platform/fonts/opentype/
// open_type_caps_support.cc:40-51 and :223-278 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func newOpenTypeCapsSupport(fontPath string, size float64, requestedCaps FontVariantCaps, syntheticSmallCapsAllowed bool, script language.Script) openTypeCapsSupport {
	c := openTypeCapsSupport{requestedCaps: requestedCaps, syntheticSmallCapsAllowed: syntheticSmallCapsAllowed}
	m := openFont(fontPath, size)
	aatFeatures := typefaceForPath(fontPath).aatFeatures
	// supports reports whether the font has all of the features of caps
	// (SupportsFeature, platform/fonts/opentype/open_type_caps_support.cc:157-162
	// @ feb46ee808abee961e9321277b70b55697d3f8ad), in GSUB or, for a font
	// without that table, in aatFeatures. A font that cannot be opened has none.
	//
	// In GSUB they are looked for in the default language system of the first
	// script it has: the script's tags, DFLT, dflt, latn
	// (SupportsOpenTypeFeature, platform/fonts/opentype/
	// open_type_caps_support_mpl.cc:15-50 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). For Indic scripts and Myanmar
	// HasFeature tries the old tag too, where Blink has room for two tags.
	supports := func(caps FontVariantCaps) bool {
		return m.FontID >= 0 && !slices.ContainsFunc(caps.features(), func(f textshape.FontFeature) bool {
			return !getLayout().HasFeature(m.FontID, textshape.GSUB, f.Tag, textshape.Script(script), [4]byte{}) &&
				!supportsAATFeature(aatFeatures, f.Tag)
		})
	}
	if supports(requestedCaps) {
		return c
	}
	c.fontSupport = capsFontSupportNone
	fallback := FontVariantCapsNormal
	switch requestedCaps {
	case FontVariantCapsSmallCaps:
		c.capsSynthesis = capsSynthesisLowerToSmallCaps
	case FontVariantCapsAllSmallCaps:
		c.capsSynthesis = capsSynthesisBothToSmallCaps
	case FontVariantCapsPetiteCaps:
		c.capsSynthesis, fallback = capsSynthesisLowerToSmallCaps, FontVariantCapsSmallCaps
	case FontVariantCapsAllPetiteCaps:
		c.capsSynthesis, fallback = capsSynthesisBothToSmallCaps, FontVariantCapsAllSmallCaps
	case FontVariantCapsUnicase:
		c.capsSynthesis, fallback = capsSynthesisUpperToSmallCaps, FontVariantCapsSmallCaps
	}
	if fallback != FontVariantCapsNormal && supports(fallback) {
		c.fontSupport = capsFontSupportFallback
		// For unicase the capitals are made small for smcp too
		// (needsCaseChange).
		if requestedCaps != FontVariantCapsUnicase {
			c.capsSynthesis = capsSynthesisNone
		}
	}
	return c
}

// aatFeaturesOf returns the feat table of a font with morx and without GSUB,
// whose features are those of feat, and an empty one for any other
// (OpenTypeCapsSupport::GetFontFormat, platform/fonts/opentype/
// open_type_caps_support.cc:135-155 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Blink counts mort like morx, but
// go-text does not shape with it, so such a font has no feature here.
func aatFeaturesOf(get func(tag uint32) []byte) tables.Feat {
	if len(get(tagMorx)) == 0 || len(get(tagGSUB)) > 0 {
		return tables.Feat{}
	}
	feat, _, err := tables.ParseFeat(get(tagFeat))
	if err != nil {
		return tables.Feat{}
	}
	return feat
}

const (
	tagGSUB = 0x47535542
	tagFeat = 0x66656174
	tagMorx = 0x6d6f7278
)

// The feature types of a feat table, and the selectors that switch small
// capitals on in them.
const (
	aatLetterCase = 3 // the old type, for small letters only
	aatLowerCase  = 37
	aatUpperCase  = 38

	aatLetterCaseSmallCaps = 3
	aatLowerCaseSmallCaps  = 1
	aatUpperCaseSmallCaps  = 1
)

// supportsAATFeature reports whether feat has the feature of tag, which only
// smcp and c2sc can be (OpenTypeCapsSupport::SupportsAatFeature, platform/
// fonts/opentype/open_type_caps_support.cc:164-221 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func supportsAATFeature(feat tables.Feat, tag [4]byte) bool {
	// has is ActivationSelectorPresent (platform/fonts/opentype/
	// open_type_caps_support.cc:16-37 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	has := func(featureType, selector uint16) bool {
		feature := feat.GetFeature(featureType)
		return feature != nil && slices.ContainsFunc(feature.SettingTable, func(s tables.FeatureSettingName) bool {
			return s.Setting == selector
		})
	}
	switch tag {
	case smcpTag:
		return has(aatLowerCase, aatLowerCaseSmallCaps) || has(aatLetterCase, aatLetterCaseSmallCaps)
	case c2scTag:
		return has(aatUpperCase, aatUpperCaseSmallCaps)
	}
	return false
}

// fontFeatureToUse is the value whose features the font sets text of
// sourceTextCase with (FontFeatureToUse, platform/fonts/opentype/
// open_type_caps_support.cc:53-69 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c openTypeCapsSupport) fontFeatureToUse(sourceTextCase SmallCapsBehavior) FontVariantCaps {
	switch c.fontSupport {
	case capsFontSupportFull:
		return c.requestedCaps
	case capsFontSupportFallback:
		switch {
		case c.requestedCaps == FontVariantCapsAllPetiteCaps:
			return FontVariantCapsAllSmallCaps
		case c.requestedCaps == FontVariantCapsPetiteCaps,
			c.requestedCaps == FontVariantCapsUnicase && sourceTextCase == SmallCapsSameCase:
			return FontVariantCapsSmallCaps
		}
	}
	return FontVariantCapsNormal
}

// needsRunCaseSplitting reports whether the text is to be split where the case
// of its characters changes (NeedsRunCaseSplitting, platform/fonts/opentype/
// open_type_caps_support.cc:71-76 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Titling capitals are not
// synthesized.
func (c openTypeCapsSupport) needsRunCaseSplitting() bool {
	return c.fontSupport != capsFontSupportFull && c.requestedCaps != FontVariantCapsTitlingCaps && c.syntheticSmallCapsAllowed
}

// synthesizes reports whether runCase is of the letters to make small capitals
// of.
func (c openTypeCapsSupport) synthesizes(runCase SmallCapsBehavior) bool {
	switch runCase {
	case SmallCapsUppercaseNeeded:
		return c.capsSynthesis == capsSynthesisLowerToSmallCaps || c.capsSynthesis == capsSynthesisBothToSmallCaps
	case SmallCapsSameCase:
		return c.capsSynthesis == capsSynthesisUpperToSmallCaps || c.capsSynthesis == capsSynthesisBothToSmallCaps
	}
	return false
}

// needsSyntheticFont reports whether text of runCase is set in the smaller font
// (NeedsSyntheticFont, platform/fonts/opentype/
// open_type_caps_support.cc:78-103 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c openTypeCapsSupport) needsSyntheticFont(runCase SmallCapsBehavior) bool {
	return c.fontSupport == capsFontSupportNone && c.syntheticSmallCapsAllowed && c.synthesizes(runCase)
}

// needsCaseChange returns the case to set text of runCase in
// (NeedsCaseChange, platform/fonts/opentype/open_type_caps_support.cc:105-133 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c openTypeCapsSupport) needsCaseChange(runCase SmallCapsBehavior) caseMapIntend {
	if c.fontSupport == capsFontSupportFull || !c.syntheticSmallCapsAllowed || !c.synthesizes(runCase) {
		return caseMapKeepSameCase
	}
	switch {
	case runCase == SmallCapsSameCase && c.fontSupport == capsFontSupportFallback:
		return caseMapLowerCase
	case runCase == SmallCapsUppercaseNeeded && c.fontSupport == capsFontSupportNone:
		return caseMapUpperCase
	}
	return caseMapKeepSameCase
}

// kSmallCapsFontSizeMultiplier is Blink's (platform/fonts/
// simple_font_data.cc:67 @ feb46ee808abee961e9321277b70b55697d3f8ad).
const kSmallCapsFontSizeMultiplier = 0.7

// smallCapsFontData returns the font for the synthesized small capitals of a
// text whose font at fontPath is one of f's: the same font at 0.7 of the
// computed size, in whole pixels (SimpleFontData::SmallCapsFontData and
// CreateScaledFontData, platform/fonts/simple_font_data.cc:293-300 and :311-319
// @ feb46ee808abee961e9321277b70b55697d3f8ad). The size is the computed one, so
// neither font-size-adjust nor the size-adjust descriptor of @font-face changes
// it: the path returned is of the font without them.
func (f *Font) smallCapsFontData(fontPath string, description FontDescription) simpleFontData {
	fc := &f.fontFallbackList.fc
	computedSize := description.Size
	if fc.hasSizeAdjust() {
		computedSize = fc.sizeAdjust.computedSize
	}
	return simpleFontData{platformData: fontPlatformData{
		fontPath: withoutSizeAdjust(UnsizedFontPath(fontPath)),
		size:     math.Round(float64(float32(computedSize) * kSmallCapsFontSizeMultiplier)),
	}}
}
