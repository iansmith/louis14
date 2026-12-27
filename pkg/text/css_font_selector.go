package text

import (
	"math"

	"louis14/pkg/css"
)

// CSSFontSelector builds an element's font for the cascade from a
// FontConfig (builtin families plus the @font-face Registry) and implements
// css.FontSelector. Mirrors Blink's CSSFontSelector
// (core/css/css_font_selector.h:45 @ 5992657f556bcd9d207a4aca187488462f027cab),
// the document's font lookup over its @font-face cache (GetFontFaceCache
// :64 — louis14's FontConfig.Registry). Each font's glyph presence and
// measurements are cached per fontPlatformData (font, exact size,
// orientation), as Blink's FontCache keeps one SimpleFontData per
// FontPlatformData (FontCache::FontDataFromFontPlatformData,
// platform/fonts/font_cache.cc:193-196, into FontDataCache::Get keyed by the
// platform data, font_data_cache.cc:47-61, @
// 5992657f556bcd9d207a4aca187488462f027cab).
// One selector serves one cascade; it is not safe for concurrent use.
type CSSFontSelector struct {
	fc    FontConfig
	cache map[fontPlatformData]simpleFontData
}

// NewCSSFontSelector returns a selector over fc with an empty metric cache.
func NewCSSFontSelector(fc FontConfig) *CSSFontSelector {
	return &CSSFontSelector{fc: fc, cache: make(map[fontPlatformData]simpleFontData)}
}

// CreateFont selects s's per-probe primary fonts from its font properties
// and returns their metrics at the CSS Fonts 5 §1.7 font-size-adjust used
// size. Mirrors Blink's FontBuilder::CreateFont (core/css/resolver/
// font_builder.cc:656): UpdateAdjustedSize (:378) derives the used size from
// the aspect value of Font::PrimaryFont() (:397) — the first font covering
// U+0020 — for every font-size-adjust metric. The unit metrics then come from
// the primary font for each probe character, as
// CSSToLengthConversionData::FontSizes reads them (core/css/
// css_to_length_conversion_data.cc): x-height (Ex :97) and cap-height (Cap
// :171) from PrimaryFont(); the "0" advance (Ch :119) from
// PrimaryFontWithDigitZero() — the first font covering U+0030, whose
// ZeroWidth is SetZeroWidth(ZeroInlineSize()) (platform/fonts/
// simple_font_data.cc:245); and the optional 水 advance (Ic :141) from
// PrimaryFontWithCjkWater()'s IdeographicInlineSize (simple_font_data.cc:461)
// — all @ 5992657f556bcd9d207a4aca187488462f027cab. The fonts carry s's
// FontOrientation, as FontBuilder puts ComputeFontOrientation into the
// FontDescription.
func (fs *CSSFontSelector) CreateFont(s *css.Style) css.Font {
	adjust := s.GetFontSizeAdjust()
	specifiedSize := s.GetFontSize()
	orientation := s.ComputeFontOrientation()
	// The adjusted size is not known before the primary font is. That font is
	// asked for at the computed size, but one with an optical size is measured
	// where its own aspect value puts it (FontBuilder::UpdateAdjustedSize,
	// core/css/resolver/font_builder.cc:390-417 @
	// feb46ee808abee961e9321277b70b55697d3f8ad: the Font made there has the
	// font-size-adjust value already, unless that is `from-font`).
	fc := fs.fc.WithFontSizeAdjust(adjust, specifiedSize, 0, orientation).
		withVariations(s).WithLocale(s.Locale())
	family, _ := s.Get("font-family")
	request := s.GetFontSelectionRequest()
	ahem := s.IsAhemFamily()
	synth := s.GetFontSynthesis()
	// The primary font for a probe character: Blink's Font::PrimaryFont()
	// (U+0020), PrimaryFontWithDigitZero() (U+0030) and
	// PrimaryFontWithCjkWater() (U+6C34), platform/fonts/font.h:231/:237/:243
	// @ 5992657f556bcd9d207a4aca187488462f027cab.
	primaryFontFor := func(lookupChar rune) string {
		return fc.FontPathForCovering(family, request, false, ahem, synth.Weight, synth.Style, lookupChar)
	}
	spacePath := primaryFontFor(kSpace)

	// The primary font's aspect value, 0 when there is nothing to adjust.
	var aspect float64
	if !adjust.None {
		aspect = firstFontAspectRatio(adjust.Metric, fs.simpleFontData(spacePath, math.Round(specifiedSize), orientation))
	}
	// `from-font` is that value (FontBuilder::UpdateAdjustedSize).
	var fromFont float64
	if adjust.FromFont && aspect != 0 {
		fromFont = aspect
		adjust.FromFont, adjust.Value = false, aspect
	}

	// CSS Fonts 5 §1.7: derive the used font-size from font-size-adjust. A
	// zero aspect (a present metric that measures 0) leaves the size
	// unadjusted: FontSizeFunctions::MetricsMultiplierAdjustedFontSize returns
	// nullopt for !aspect_value (core/css/font_size_functions.cc:292-296 @
	// 5992657f556bcd9d207a4aca187488462f027cab).
	usedSize := specifiedSize
	if adjust.IsActive() && specifiedSize > 0 && aspect != 0 {
		usedSize = specifiedSize * sizeAdjustFactor(adjust.Value, aspect)
	}
	// The other fonts of the list are sized from the adjusted size.
	fc = fc.WithFontSizeAdjust(adjust, specifiedSize, usedSize, orientation)
	if usedSize != specifiedSize && isVariedFontPath(spacePath) {
		// Optical sizing has the primary font follow it too.
		spacePath = primaryFontFor(kSpace)
	}
	zeroPath, icPath := primaryFontFor(kDigitZero), primaryFontFor(kCjkWater)

	usedData := fs.simpleFontData(spacePath, usedSize, orientation)
	icWidth, hasIC := fs.simpleFontData(icPath, usedSize, orientation).IdeographicInlineSize()

	return css.Font{
		AdjustedSize:             usedSize,
		FromFontSizeAdjust:       fromFont,
		ZeroWidth:                fs.simpleFontData(zeroPath, usedSize, orientation).ZeroInlineSize(),
		XHeight:                  usedData.xHeight,
		CapHeight:                usedData.capHeight,
		LineSpacing:              FontHeightFromFont(usedSize, spacePath, fc.Registry),
		IdeographicInlineSize:    icWidth,
		HasIdeographicInlineSize: hasIC,
	}
}

// simpleFontData returns the font at fontPath instantiated at fontSize and
// orientation o, cached per that fontPlatformData; the 水 advances are filled
// lazily, on first use. Measurements that shape (the "0" and 水 advances, and
// the x-height and cap-height textshape reports) come from the font opened at
// the rounded size (openFont: textshape opens fonts at integer sizes), where
// Blink's SimpleFontData measures at the exact size.
func (fs *CSSFontSelector) simpleFontData(fontPath string, fontSize float64, o css.FontOrientation) simpleFontData {
	p := fontPlatformData{fontPath: fontPath, size: fontSize, orientation: o}
	d, ok := fs.cache[p]
	if !ok {
		d = newSimpleFontData(p)
		fs.cache[p] = d
	}
	return d
}

// newSimpleFontData measures the font of p.
func newSimpleFontData(p fontPlatformData) simpleFontData {
	d := simpleFontData{
		platformData: p,
		xHeight:      FontXHeightFromFont(p.size, p.fontPath),
		capHeight:    FontCapHeightFromFont(p.size, p.fontPath),
		ideographic:  new(ideographicAdvance),
	}
	d.zeroGlyph, d.zeroAdvance = glyphAdvance(p.fontPath, p.size, kDigitZero)
	return d
}

// sizeAdjustFactor is what font-size-adjust multiplies the computed size of a
// font with aspect value aspect by. It divides in float, as
// FontSizeFunctions::MetricsMultiplierAdjustedFontSize does
// (core/css/font_size_functions.cc:281-301 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
// feb46ee808abee961e9321277b70b55697d3f8ad), so that a value which is the
// font's own aspect, after `from-font`, is a factor of exactly 1.
func sizeAdjustFactor(value, aspect float64) float64 {
	return float64(float32(value) / float32(aspect))
}

// firstFontAspectRatio returns the first available font's actual aspect ratio
// for the requested font-size-adjust metric (CSS Fonts 5 §1.7). Mirrors
// Blink's AspectValue (core/css/font_size_functions.cc:126-169 @
// 5992657f556bcd9d207a4aca187488462f027cab): d is the U+0020 primary font
// (FontBuilder::UpdateAdjustedSize uses font->PrimaryFont() for every
// metric, core/css/resolver/font_builder.cc:397 @ the same SHA), d's size is
// the one AspectValue divides by (PlatformData().size(), :128), and a metric
// the font lacks keeps the aspect at 1.0 (:136, csswg-drafts#6384): no 水
// glyph for ic-width / ic-height (IdeographicAdvanceWidth / Height empty,
// :148-160), cap-height <= 0 (:140-142), !HasXHeight (:163). ch-width reads
// ZeroInlineSize, so a font with no "0" glyph has aspect 0.5, as Blink's
// kChWidth reads ZeroWidth whenever HasZeroWidth (:143-145). Returns 0 only
// for a zero size or a present metric that measures 0 (a 水 or "0" glyph with
// a zero advance).
//
// d's size is the computed size rounded: the value is a ratio to the size the
// metric is measured at, and textshape opens fonts, so measures them and
// shapes with them, at integer sizes (openFontAtSize). At a fraction of a
// pixel the value would change with the fraction.
func firstFontAspectRatio(metric css.FontSizeAdjustMetric, d simpleFontData) float64 {
	fontSize := d.platformData.size
	if fontSize <= 0 {
		return 0
	}
	aspect := 1.0
	switch metric {
	case css.FontSizeAdjustCapHeight:
		if d.capHeight > 0 {
			aspect = d.capHeight / fontSize
		}
	case css.FontSizeAdjustChWidth:
		aspect = d.ZeroInlineSize() / fontSize
	case css.FontSizeAdjustIcWidth:
		if w, ok := d.IdeographicAdvanceWidth(); ok {
			aspect = w / fontSize
		}
	case css.FontSizeAdjustIcHeight:
		if h, ok := d.IdeographicAdvanceHeight(); ok {
			aspect = h / fontSize
		}
	default:
		// ex-height (default)
		if d.HasXHeight() {
			aspect = d.xHeight / fontSize
		}
	}
	return aspect
}
