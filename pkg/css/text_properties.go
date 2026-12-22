package css

import (
	"maps"
	"slices"
)

// Typed getters of the CSS text properties whose values need no file of their
// own. The others are beside their types, in files named as Blink's.

// GetHyphenationString returns the hyphenate-character string, and false
// for auto, which Blink holds as a null string (ComputedStyle::
// HyphenationString, core/css/css_properties.json5:7412 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetHyphenationString() (string, bool) {
	if value, ok := s.longhandValue("hyphenate-character"); ok && value != "auto" {
		return CSSStringValue(value), true
	}
	return "", false
}

// TextAutospace is the text-autospace value (Blink ETextAutospace,
// text-autospace in css_properties.json5:6343 @
// feb46ee808abee961e9321277b70b55697d3f8ad, whose initial value is
// no-autospace).
type TextAutospace string

const (
	TextAutospaceNormal      TextAutospace = "normal"
	TextAutospaceNoAutospace TextAutospace = "no-autospace"
)

// GetTextAutospace returns the text-autospace value (ComputedStyle::
// TextAutospace, text-autospace in core/css/css_properties.json5:6173 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetTextAutospace() TextAutospace {
	if value, ok := s.longhandValue("text-autospace"); ok {
		return TextAutospace(value)
	}
	return TextAutospaceNoAutospace
}

// FontVariationAxis is one `<string> <number>` of font-variation-settings.
type FontVariationAxis struct {
	Tag   string
	Value float64
}

// GetFontVariationSettings returns the font-variation-settings axes sorted by
// tag, nil for normal (Blink FontDescription::VariationSettings,
// platform/fonts/font_description.h:352 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetFontVariationSettings() []FontVariationAxis {
	if value, ok := s.longhandValue("font-variation-settings"); ok {
		return convertFontVariationSettings(s, value)
	}
	return nil
}

// convertFontVariationSettings mirrors StyleBuilderConverter::
// ConvertFontVariationSettings (core/css/resolver/
// style_builder_converter.cc:727-757 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the last value of a tag wins,
// and the axes are sorted by tag.
func convertFontVariationSettings(s *Style, value string) []FontVariationAxis {
	list, _ := consumeFontVariationList(NewCSSParserTokenStream(value))
	ctx := s.cssToLengthConversionData()
	values := make(map[string]float64, len(list))
	for _, axis := range list {
		values[axis.tag] = axis.value.ComputeValueInCanonicalUnit(ctx)
	}
	var axes []FontVariationAxis
	for _, tag := range slices.Sorted(maps.Keys(values)) {
		axes = append(axes, FontVariationAxis{Tag: tag, Value: values[tag]})
	}
	return axes
}

// GetFontLanguageOverride returns the OpenType language system of
// font-language-override, "" for normal (Blink FontDescription::
// FontLanguageOverride, platform/fonts/font_description.h:355 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetFontLanguageOverride() string {
	if value, ok := s.longhandValue("font-language-override"); ok && value != "normal" {
		return CSSStringValue(value)
	}
	return ""
}
