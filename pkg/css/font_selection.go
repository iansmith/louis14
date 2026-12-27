package css

import (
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

// IsFontStyleItalicKeyword reports whether font-style is `italic`, and not the
// `oblique` that asks for the same slope: whether FontDescription's StyleSyntax
// is kItalicKeyword.
func (s *Style) IsFontStyleItalicKeyword() bool {
	v, _ := s.Get("font-style")
	return asciiToLower(trimCSSSpace(v)) == "italic"
}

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
// (style_builder_converter.cc:1154-1186): a number clamped to [1, 1000],
// `normal` 400, `bold` 700. The clamp is what a math function is held to;
// a literal outside the range is not a value (consumeFontWeightNumber). A
// value ConsumeFontWeight would not have accepted as a property
// (css_parsing_utils.cc:6579-6635) is the initial value, normal.
//
// `bolder` and `lighter` are relative to the parent's weight: the cascade
// writes them as numbers (convertRelativeFontWeight). One that did not go
// through the cascade is normal here.
func convertFontWeight(value string) fontselection.FontSelectionValue {
	if asciiToLower(strings.TrimSpace(value)) == "bold" {
		return fontselection.BoldWeightValue
	}
	if numbers, ok := consumeOneOrTwo(value, consumeFontWeightNumber); ok && len(numbers) == 1 {
		return fontselection.NewFontSelectionValue(min(max(numbers[0], 1), 1000))
	}
	return fontselection.NormalWeightValue
}

// lighterWeight is FontDescription::LighterWeight, the weight `font-weight:
// lighter` gives below weight (platform/fonts/font_description.cc:153-166 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :161-174 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func lighterWeight(weight fontselection.FontSelectionValue) fontselection.FontSelectionValue {
	switch {
	case weight < fontselection.NewFontSelectionValue(100):
		return weight
	case weight < fontselection.NewFontSelectionValue(550):
		return fontselection.NewFontSelectionValue(100)
	case weight < fontselection.NewFontSelectionValue(750):
		return fontselection.NormalWeightValue
	}
	return fontselection.BoldWeightValue
}

// bolderWeight is FontDescription::BolderWeight (font_description.cc:170-183
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :178-191 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func bolderWeight(weight fontselection.FontSelectionValue) fontselection.FontSelectionValue {
	switch {
	case weight < fontselection.NewFontSelectionValue(350):
		return fontselection.NormalWeightValue
	case weight < fontselection.NewFontSelectionValue(550):
		return fontselection.BoldWeightValue
	case weight < fontselection.NewFontSelectionValue(900):
		return fontselection.NewFontSelectionValue(900)
	}
	return weight
}

// convertRelativeFontWeight writes a `bolder` or `lighter` font-weight of s as
// the number it computes to below parent (nil: the initial style), which is
// what s's children inherit: the two keywords of
// StyleBuilderConverterBase::ConvertFontWeight
// (core/css/resolver/style_builder_converter.cc:1155-1187 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1154-1186 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) that need the parent's weight.
func convertRelativeFontWeight(s, parent *Style) {
	value, _ := s.Get("font-weight")
	var relative func(fontselection.FontSelectionValue) fontselection.FontSelectionValue
	switch asciiToLower(trimCSSSpace(value)) {
	case "bolder":
		relative = bolderWeight
	case "lighter":
		relative = lighterWeight
	default:
		return
	}
	parentWeight := fontselection.NormalWeightValue
	if parent != nil {
		parentWeight = parent.GetFontSelectionRequest().Weight
	}
	computed := formatCSSNumber(relative(parentWeight).Float64())
	s.keepDeclaredLength("font-weight", declaredLength{value, computed})
	s.Set("font-weight", computed)
}

// consumeFontWeightNumber is the number of ConsumeFontWeight
// (css_parsing_utils.cc:6602-6615, the same for the property and the
// @font-face descriptor): a number token in [1, 1000], or a math function
// that is a number, whatever it computes to.
func consumeFontWeightNumber(stream *CSSParserTokenStream) (float64, bool) {
	if token := stream.Peek(); token.GetType() == NumberToken && (token.NumericValue() < 1 || token.NumericValue() > 1000) {
		return 0, false
	}
	return primitiveValueIfKnown(ConsumeNumber(stream, ValueRangeNonNegative))
}

// consumeFontWeight is ConsumeFontWeight for the property
// (css_parsing_utils.cc:6533-6589 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :6579-6635 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): `normal`, `bold`,
// `bolder`, `lighter` or a number in [1, 1000]. It returns the value as the
// longhand holds it, or "" with the stream unmoved.
func consumeFontWeight(stream *CSSParserTokenStream) string {
	if token := stream.Peek(); token.GetType() == IdentToken {
		switch ident := asciiToLower(token.Value()); ident {
		case "normal", "bold", "bolder", "lighter":
			stream.ConsumeIncludingWhitespace()
			return ident
		}
		return ""
	}
	return consumeComponentTextIf(stream, func() bool {
		_, ok := consumeFontWeightNumber(stream)
		return ok
	})
}

// consumeFontStyle is ConsumeFontStyle for the property
// (css_parsing_utils.cc:6427-6484 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :6473-6530 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), at an `italic` or
// `oblique` identifier: it returns the value as the longhand holds it,
// `normal` for a zero angle, or "" for `oblique` with an angle beyond its
// limits, which makes the declaration invalid. An angle in a math function is
// not ported, as in convertFontStyle.
func consumeFontStyle(stream *CSSParserTokenStream) string {
	style, _ := ConsumeIdent(stream)
	if token := stream.Peek(); style == "oblique" && token.GetType() == DimensionToken {
		angle := asciiToLower(stream.StringRangeAt(token.start, token.end-token.start))
		if degrees, isAngle := parseAngleValue(angle); isAngle {
			if !isAngleWithinLimits(degrees) {
				return ""
			}
			stream.ConsumeIncludingWhitespace()
			if degrees == 0 {
				return "normal"
			}
			return style + " " + angle
		}
	}
	return style
}

// consumeFontStretchPercent is the percentage of ConsumeFontStretch
// (css_parsing_utils.cc:6557-6559): a <percentage [0,∞]>.
func consumeFontStretchPercent(stream *CSSParserTokenStream) (float64, bool) {
	return primitiveValueIfKnown(ConsumePercent(stream, ValueRangeNonNegative))
}

// primitiveValueIfKnown returns value's number; false for no value (nil)
// and for one that needs a length resolver, which a font-weight or
// font-stretch value never does.
func primitiveValueIfKnown(value CSSPrimitiveValue) (float64, bool) {
	if value == nil {
		return 0, false
	}
	return value.GetValueIfKnown()
}

// consumeOneOrTwo reads value as one or two values of consume's kind and
// nothing else. ConsumeFontWeight and ConsumeFontStretch share this shape
// (css_parsing_utils.cc:6548-6577, :6579-6635): one value, and in an
// @font-face rule optionally a second, the end of a range. The property's
// callers take len(values) == 1 only.
func consumeOneOrTwo(value string, consume func(*CSSParserTokenStream) (float64, bool)) (values []float64, ok bool) {
	stream := NewCSSParserTokenStream(value)
	stream.ConsumeWhitespace()
	for !stream.AtEnd() {
		v, ok := consume(stream)
		if !ok || len(values) == 2 {
			return nil, false
		}
		values = append(values, v)
	}
	return values, len(values) > 0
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

// convertFontStretch is StyleBuilderConverterBase::ConvertFontStretch
// (style_builder_converter.cc:1073-1094): a percentage, or a keyword's
// width. A value ConsumeFontStretch would not have accepted as a property
// (css_parsing_utils.cc:6548-6577) is the initial value, normal.
func convertFontStretch(value string) fontselection.FontSelectionValue {
	if width, ok := fontStretchKeyword(asciiToLower(strings.TrimSpace(value))); ok {
		return width
	}
	if percents, ok := consumeOneOrTwo(value, consumeFontStretchPercent); ok && len(percents) == 1 {
		return fontselection.NewFontSelectionValue(percents[0])
	}
	return fontselection.NormalWidthValue
}

// isAngleWithinLimits is css_parsing_utils::IsAngleWithinLimits
// (css_parsing_utils.cc:6406-6415 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :6452-6461 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an oblique angle is
// within ±90deg.
func isAngleWithinLimits(degrees float64) bool {
	return degrees >= -90 && degrees <= 90
}

// obliqueAngles parses the angles after `oblique`, each within the limits.
// ok is false when a field is not such an angle.
func obliqueAngles(fields []string) (degrees []float64, ok bool) {
	for _, f := range fields {
		d, isAngle := parseAngleValue(f)
		if !isAngle || !isAngleWithinLimits(d) {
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
// (CSS Fonts 4 §11.1, quoted at font_face.cc:746-748). The range is one that a
// descriptor set.
func orderedRange(from, to float64) fontselection.FontSelectionRange {
	if to < from {
		from, to = to, from
	}
	return fontselection.FontSelectionRange{
		Minimum: fontselection.NewFontSelectionValue(from),
		Maximum: fontselection.NewFontSelectionValue(to),
		Type:    fontselection.SetExplicitly,
	}
}

// keywordRange returns the range of a descriptor that is a keyword for value.
func keywordRange(value fontselection.FontSelectionValue) fontselection.FontSelectionRange {
	return fontselection.FontSelectionRange{Minimum: value, Maximum: value, Type: fontselection.SetExplicitly}
}

// GetFontSelectionCapabilities returns the width, slope and weight ranges
// the rule's font-stretch, font-style and font-weight descriptors declare:
// Blink's FontFace::GetFontSelectionCapabilities (font_face.cc:667-933).
// A descriptor that is absent, `auto`, or not a value its @font-face
// grammar accepts (ConsumeFontStretch, ConsumeFontStyle, ConsumeFontWeight
// in kCSSFontFaceRuleMode, css_parsing_utils.cc:6473-6635 — Blink drops
// such a descriptor when parsing) leaves its axis normal and SetFromAuto; so
// does `font-stretch: normal`, which Blink's switch has no case for.
func (ff *FontFaceRule) GetFontSelectionCapabilities() fontselection.FontSelectionCapabilities {
	capabilities := fontselection.NormalCapabilities

	// font-stretch (font_face.cc:677-775): a keyword, a percentage, or two
	// percentages.
	if width, ok := fontStretchKeyword(asciiToLower(strings.TrimSpace(ff.Stretch))); ok {
		if width != fontselection.NormalWidthValue {
			capabilities.Width = keywordRange(width)
		}
	} else if percents, ok := consumeOneOrTwo(ff.Stretch, consumeFontStretchPercent); ok {
		capabilities.Width = orderedRange(percents[0], percents[len(percents)-1])
	}

	// font-style (font_face.cc:777-859): `italic` and a bare `oblique` are
	// both kItalicSlopeValue; `oblique` with one or two angles is that
	// angle or range.
	if fields := strings.Fields(asciiToLower(ff.Style)); len(fields) > 0 {
		switch {
		case len(fields) == 1 && fields[0] == "normal":
			capabilities.Slope = keywordRange(fontselection.NormalSlopeValue)
		case len(fields) == 1 && (fields[0] == "italic" || fields[0] == "oblique"):
			capabilities.Slope = keywordRange(fontselection.ItalicSlopeValue)
		case fields[0] == "oblique" && len(fields) <= 3:
			if degrees, ok := obliqueAngles(fields[1:]); ok {
				capabilities.Slope = orderedRange(degrees[0], degrees[len(degrees)-1])
			}
		}
	}

	// font-weight (font_face.cc:861-930): `normal`, `bold`, a number, or
	// two numbers. One outside [1, 1000], which only a math function can
	// compute to, makes the whole face normal (:929-944 and :978-989 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	if weight := asciiToLower(strings.TrimSpace(ff.Weight)); weight == "normal" {
		capabilities.Weight = keywordRange(fontselection.NormalWeightValue)
	} else if weight == "bold" {
		capabilities.Weight = keywordRange(fontselection.BoldWeightValue)
	} else if weights, ok := consumeOneOrTwo(ff.Weight, consumeFontWeightNumber); ok {
		from, to := weights[0], weights[len(weights)-1]
		if min(from, to) < 1 || max(from, to) > 1000 {
			return fontselection.NormalCapabilities
		}
		capabilities.Weight = orderedRange(from, to)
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
