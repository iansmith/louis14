package css

import (
	"strconv"
	"strings"

	"louis14/pkg/text/fontselection"
)

// Blink files cited in this file, all under third_party/blink/renderer/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
//
//	core/css/resolver/style_builder_converter.cc (ConvertFont*)
//	core/css/properties/css_parsing_utils.cc     (ConsumeFont*)
//	core/css/font_face.cc                        (GetFontSelectionCapabilities)
//	platform/fonts/font_description.cc           (GetFontSelectionRequest)

// GetFontSelectionRequest returns the weight, width and slope s asks its
// font for: Blink's FontDescription::GetFontSelectionRequest
// (font_description.cc:201-203), whose three values FontBuilder sets from
// the computed font-weight, font-stretch and font-style.
func (s *Style) GetFontSelectionRequest() fontselection.FontSelectionRequest {
	request := fontselection.NormalRequest
	if v, ok := s.Get("font-weight"); ok {
		request.Weight = convertFontWeight(v)
	}
	if v, ok := s.Get("font-stretch"); ok {
		request.Width = convertFontStretch(v)
	}
	if v, ok := s.Get("font-style"); ok {
		request.Slope = convertFontStyle(v)
	}
	return request
}

// convertFontWeight is StyleBuilderConverterBase::ConvertFontWeight
// (style_builder_converter.cc:1154-1186): a number, `normal` 400, `bold`
// 700. A value ConsumeFontWeight would not have accepted as a property
// (css_parsing_utils.cc:6579-6635), a number outside [1, 1000] among them
// (:6602-6605), is the initial value, normal. ConvertFontWeight's own clamp
// to [1, 1000] (:1162-1163) is for math functions, which this does not
// read.
//
// Not ported: `bolder` and `lighter` (FontDescription::BolderWeight /
// LighterWeight, font_description.cc:161-191). They are relative to the
// parent's weight, which a computed-style getter does not have; they are
// 400 here, as Style.GetFontWeight has always read them.
func convertFontWeight(value string) fontselection.FontSelectionValue {
	value = asciiToLower(strings.TrimSpace(value))
	if value == "bold" {
		return fontselection.BoldWeightValue
	}
	if n, ok := fontWeightNumber(value); ok {
		return fontselection.NewFontSelectionValue(n)
	}
	return fontselection.NormalWeightValue
}

// fontWeightNumber parses a font-weight number, which is one in [1, 1000]
// (ConsumeFontWeight, css_parsing_utils.cc:6602-6615, the same for the
// property and the @font-face descriptor).
func fontWeightNumber(value string) (float64, bool) {
	n, err := strconv.ParseFloat(value, 64)
	return n, err == nil && n >= 1 && n <= 1000
}

// fontStretchKeyword is StyleBuilderConverter::ConvertFontStretchKeyword
// (style_builder_converter.cc:1042-1071).
func fontStretchKeyword(value string) (fontselection.FontSelectionValue, bool) {
	switch value {
	case "ultra-condensed":
		return fontselection.UltraCondensedWidthValue, true
	case "extra-condensed":
		return fontselection.ExtraCondensedWidthValue, true
	case "condensed":
		return fontselection.CondensedWidthValue, true
	case "semi-condensed":
		return fontselection.SemiCondensedWidthValue, true
	case "normal":
		return fontselection.NormalWidthValue, true
	case "semi-expanded":
		return fontselection.SemiExpandedWidthValue, true
	case "expanded":
		return fontselection.ExpandedWidthValue, true
	case "extra-expanded":
		return fontselection.ExtraExpandedWidthValue, true
	case "ultra-expanded":
		return fontselection.UltraExpandedWidthValue, true
	}
	return 0, false
}

// IsFontStretchKeyword reports whether value is one of the font-stretch
// keywords, the only font-stretch values the font shorthand takes
// (css_parsing_utils::ConsumeFontStretchKeywordOnly,
// css_parsing_utils.cc:6532-6546).
func IsFontStretchKeyword(value string) bool {
	_, ok := fontStretchKeyword(asciiToLower(value))
	return ok
}

// nonNegativePercent parses a <percentage [0,∞]>, the only numeric form
// ConsumeFontStretch takes (css_parsing_utils.cc:6557-6559).
func nonNegativePercent(value string) (float64, bool) {
	p, ok := ParsePercentage(value)
	return p, ok && p >= 0
}

// convertFontStretch is StyleBuilderConverterBase::ConvertFontStretch
// (style_builder_converter.cc:1073-1094): a percentage, or a keyword's
// width. A value ConsumeFontStretch would not have accepted
// (css_parsing_utils.cc:6548-6577) is the initial value, normal.
func convertFontStretch(value string) fontselection.FontSelectionValue {
	value = asciiToLower(strings.TrimSpace(value))
	if p, ok := nonNegativePercent(value); ok {
		return fontselection.NewFontSelectionValue(p)
	}
	if width, ok := fontStretchKeyword(value); ok {
		return width
	}
	return fontselection.NormalWidthValue
}

// obliqueAngles parses the angles after `oblique`, each within ±90deg
// (css_parsing_utils::IsAngleWithinLimits, css_parsing_utils.cc:6452-6461).
// ok is false when a field is not such an angle.
func obliqueAngles(fields []string) (degrees []float64, ok bool) {
	for _, f := range fields {
		d, isAngle := parseAngleValue(f)
		if !isAngle || d < -90 || d > 90 {
			return nil, false
		}
		degrees = append(degrees, d)
	}
	return degrees, true
}

// convertFontStyle is StyleBuilderConverterBase::ConvertFontStyle
// (style_builder_converter.cc:1103-1145): `normal` 0, `italic` and
// `oblique` kItalicSlopeValue, `oblique <angle>` the angle. A value
// ConsumeFontStyle would not have accepted as a property
// (css_parsing_utils.cc:6473-6530) is the initial value, normal.
func convertFontStyle(value string) fontselection.FontSelectionValue {
	fields := strings.Fields(asciiToLower(value))
	switch {
	case len(fields) == 1 && (fields[0] == "italic" || fields[0] == "oblique"):
		return fontselection.ItalicSlopeValue
	case len(fields) == 2 && fields[0] == "oblique":
		if degrees, ok := obliqueAngles(fields[1:]); ok {
			return fontselection.NewFontSelectionValue(degrees[0])
		}
	}
	return fontselection.NormalSlopeValue
}

// orderedRange returns the range between two values, swapped when they
// decrease: "User agents must swap the computed value of the startpoint and
// endpoint of the range in order to forbid decreasing ranges"
// (CSS Fonts 4 §11.1, quoted at font_face.cc:746-748).
func orderedRange(from, to float64) fontselection.FontSelectionRange {
	if to < from {
		from, to = to, from
	}
	return fontselection.FontSelectionRange{
		Minimum: fontselection.NewFontSelectionValue(from),
		Maximum: fontselection.NewFontSelectionValue(to),
	}
}

// GetFontSelectionCapabilities returns the width, slope and weight ranges
// the rule's font-stretch, font-style and font-weight descriptors declare:
// Blink's FontFace::GetFontSelectionCapabilities (font_face.cc:667-933).
// A descriptor that is absent, `auto`, or not a value its @font-face
// grammar accepts (ConsumeFontStretch, ConsumeFontStyle, ConsumeFontWeight
// in kCSSFontFaceRuleMode, css_parsing_utils.cc:6473-6635 — Blink drops
// such a descriptor when parsing) leaves its axis normal.
func (ff *FontFaceRule) GetFontSelectionCapabilities() fontselection.FontSelectionCapabilities {
	capabilities := fontselection.NormalCapabilities

	// font-stretch (font_face.cc:677-775): a keyword, a percentage, or two
	// percentages.
	switch fields := strings.Fields(asciiToLower(ff.Stretch)); len(fields) {
	case 1:
		if width, ok := fontStretchKeyword(fields[0]); ok {
			capabilities.Width = fontselection.SingleValueRange(width)
		} else if p, ok := nonNegativePercent(fields[0]); ok {
			capabilities.Width = fontselection.SingleValueRange(fontselection.NewFontSelectionValue(p))
		}
	case 2:
		from, okFrom := nonNegativePercent(fields[0])
		to, okTo := nonNegativePercent(fields[1])
		if okFrom && okTo {
			capabilities.Width = orderedRange(from, to)
		}
	}

	// font-style (font_face.cc:777-859): `italic` and a bare `oblique` are
	// both kItalicSlopeValue; `oblique` with one or two angles is that
	// angle or range.
	if fields := strings.Fields(asciiToLower(ff.Style)); len(fields) > 0 {
		switch {
		case len(fields) == 1 && (fields[0] == "italic" || fields[0] == "oblique"):
			capabilities.Slope = fontselection.SingleValueRange(fontselection.ItalicSlopeValue)
		case fields[0] == "oblique" && len(fields) <= 3:
			if degrees, ok := obliqueAngles(fields[1:]); ok {
				capabilities.Slope = orderedRange(degrees[0], degrees[len(degrees)-1])
			}
		}
	}

	// font-weight (font_face.cc:861-930): `normal`, `bold`, a number in
	// [1, 1000], or two of them.
	switch fields := strings.Fields(asciiToLower(ff.Weight)); len(fields) {
	case 1:
		if fields[0] == "bold" {
			capabilities.Weight = fontselection.SingleValueRange(fontselection.BoldWeightValue)
		} else if n, ok := fontWeightNumber(fields[0]); ok {
			capabilities.Weight = fontselection.SingleValueRange(fontselection.NewFontSelectionValue(n))
		}
	case 2:
		from, okFrom := fontWeightNumber(fields[0])
		to, okTo := fontWeightNumber(fields[1])
		if okFrom && okTo {
			capabilities.Weight = orderedRange(from, to)
		}
	}

	return capabilities
}

// IsObliqueStyle reports whether the rule's font-style descriptor is
// `oblique` (with or without angles) rather than `italic` or `normal`.
// Blink does not keep the difference — both keywords are kItalicSlopeValue
// (font_face.cc:784-791) — but CSS Fonts 4 §6.6 font-synthesis-style:
// oblique-only needs it, and louis14 implements that value
// (text.FontRegistry).
func (ff *FontFaceRule) IsObliqueStyle() bool {
	fields := strings.Fields(asciiToLower(ff.Style))
	return len(fields) > 0 && fields[0] == "oblique"
}
