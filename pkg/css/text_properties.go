package css

import (
	"maps"
	"slices"
	"strings"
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
	// Every font that layout and paint resolve asks for this, and nearly
	// every style has normal: that is not parsed.
	value, ok := s.Get("font-variation-settings")
	if !ok || value == "normal" {
		return nil
	}
	if value, ok = parseLonghandValue("font-variation-settings", value); !ok {
		return nil
	}
	return convertFontVariationSettings(s, value)
}

// parseFontVariationSettingsDescriptor parses the font-variation-settings
// descriptor of @font-face, with the grammar of the property (core/css/parser/
// at_rule_descriptor_parser.cc:407-409 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :404-406 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and converts it as FontFace::
// GetFontVariationSettings does (core/css/font_face.cc:1195 @ feb46ee8,
// :1130 @ a9f50e52): nil for normal, false for an invalid value.
func parseFontVariationSettingsDescriptor(value string) ([]FontVariationAxis, bool) {
	stream := NewCSSParserTokenStream(value)
	if ConsumeIfIdent(stream, "normal") {
		return nil, stream.AtEnd()
	}
	list, ok := consumeFontVariationList(stream)
	if !ok || !stream.AtEnd() {
		return nil, false
	}
	return fontVariationAxes(list, calcContext{}), true
}

// convertFontVariationSettings mirrors StyleBuilderConverter::
// ConvertFontVariationSettings (core/css/resolver/
// style_builder_converter.cc:727-757 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the last value of a tag wins,
// and the axes are sorted by tag.
func convertFontVariationSettings(s *Style, value string) []FontVariationAxis {
	list, _ := consumeFontVariationList(NewCSSParserTokenStream(value))
	return fontVariationAxes(list, s.cssToLengthConversionData())
}

// fontVariationAxes is the axes of list sorted by tag, each with the last
// value it has there.
func fontVariationAxes(list []fontVariationTag, ctx calcContext) []FontVariationAxis {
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

// UnderlineOffsetIsAuto reports whether td's text-underline-offset is auto,
// which leaves a gap that a length of zero does not (Length::IsAuto in
// TextDecorationOffset::ComputeUnderlineOffset, core/layout/
// text_decoration_offset.cc:105-111 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (td AppliedTextDecoration) UnderlineOffsetIsAuto() bool {
	if td.declaringStyle == nil {
		return false
	}
	value, ok := td.declaringStyle.Get("text-underline-offset")
	value = strings.TrimSpace(value)
	return !ok || value == "" || strings.EqualFold(value, "auto")
}
