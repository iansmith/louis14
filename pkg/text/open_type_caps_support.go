package text

import (
	"math"
	"slices"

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

// capsSynthesis is OpenTypeCapsSupport::CapsSynthesis (:58-63): the letters to
// make small capitals of.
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
// opentype/open_type_caps_support.h:18 and .cc @
// feb46ee808abee961e9321277b70b55697d3f8ad; the lines below are the .cc's).
// The zero value is for font-variant-caps: normal.
//
// Not ported: the features of a font with morx or mort and without GSUB
// (SupportsAatFeature), which mazarin does not shape with either.
type openTypeCapsSupport struct {
	requestedCaps             FontVariantCaps
	syntheticSmallCapsAllowed bool
	fontSupport               capsFontSupport
	capsSynthesis             capsSynthesis
}

// newOpenTypeCapsSupport returns what the font at fontPath, in size, has for
// script (the constructor, :40-51, and DetermineFontSupport, :223-278).
func newOpenTypeCapsSupport(fontPath string, size float64, requestedCaps FontVariantCaps, syntheticSmallCapsAllowed bool, script language.Script) openTypeCapsSupport {
	c := openTypeCapsSupport{requestedCaps: requestedCaps, syntheticSmallCapsAllowed: syntheticSmallCapsAllowed}
	m := openFont(fontPath, size)
	// supports reports whether the font has all of the features of caps
	// (SupportsFeature, :157-162, with SupportsOpenTypeFeature, platform/fonts/
	// opentype/open_type_caps_support_mpl.cc:15-50 @
	// feb46ee808abee961e9321277b70b55697d3f8ad): in the default language system
	// of the first script in GSUB of those of the script's tags, DFLT, dflt and
	// latn. For Indic scripts and Myanmar HasFeature looks for the old tag too,
	// where Blink has room for two tags. A font that cannot be opened has none.
	supports := func(caps FontVariantCaps) bool {
		return m.FontID >= 0 && !slices.ContainsFunc(caps.features(), func(f textshape.FontFeature) bool {
			return !getLayout().HasFeature(m.FontID, textshape.GSUB, f.Tag, textshape.Script(script), [4]byte{})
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

// fontFeatureToUse is the value whose features the font sets text of
// sourceTextCase with (FontFeatureToUse, :53-69).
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
// of its characters changes (NeedsRunCaseSplitting, :71-76). Titling capitals
// are not synthesized.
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
// (NeedsSyntheticFont, :78-103).
func (c openTypeCapsSupport) needsSyntheticFont(runCase SmallCapsBehavior) bool {
	return c.fontSupport == capsFontSupportNone && c.syntheticSmallCapsAllowed && c.synthesizes(runCase)
}

// needsCaseChange returns the case to set text of runCase in
// (NeedsCaseChange, :105-133).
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
		fontPath: fc.Registry.withoutSizeAdjust(UnsizedFontPath(fontPath)),
		size:     math.Round(float64(float32(computedSize) * kSmallCapsFontSizeMultiplier)),
	}}
}

// withoutSizeAdjust returns the path of the font at fontPath, which has no
// sizes (UnsizedFontPath), without the size-adjust descriptor of its face, and
// at the same variation position.
func (fr *FontRegistry) withoutSizeAdjust(fontPath string) string {
	base := baseFontPath(fontPath)
	if _, ok := sizeAdjustByPath.Load(base); !ok || fr == nil {
		return fontPath
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()
	for i := range fr.entries {
		if e := &fr.entries[i]; e.path() == base {
			return e.unadjustedPath() + fontPath[len(base):]
		}
	}
	return fontPath
}
