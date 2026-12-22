package css

// WhiteSpaceCollapse is the white-space-collapse value (Blink
// WhiteSpaceCollapse, core/css/white_space.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type WhiteSpaceCollapse string

const (
	WhiteSpaceCollapseCollapse       WhiteSpaceCollapse = "collapse"
	WhiteSpaceCollapsePreserve       WhiteSpaceCollapse = "preserve"
	WhiteSpaceCollapsePreserveBreaks WhiteSpaceCollapse = "preserve-breaks"
	WhiteSpaceCollapseBreakSpaces    WhiteSpaceCollapse = "break-spaces"
)

// TextWrapMode is the text-wrap-mode value (Blink TextWrapMode,
// core/css/white_space.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TextWrapMode string

const (
	TextWrapModeWrap   TextWrapMode = "wrap"
	TextWrapModeNowrap TextWrapMode = "nowrap"
)

// TextWrapStyle is the text-wrap-style value (Blink TextWrapStyle,
// text-wrap-style in css_properties.json5:8307 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type TextWrapStyle string

const (
	TextWrapStyleAuto    TextWrapStyle = "auto"
	TextWrapStyleBalance TextWrapStyle = "balance"
	TextWrapStylePretty  TextWrapStyle = "pretty"
	TextWrapStyleStable  TextWrapStyle = "stable"
)

// GetWhiteSpaceCollapse returns the white-space-collapse value
// (ComputedStyle::GetWhiteSpaceCollapse, white-space-collapse in
// core/css/css_properties.json5:8029 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetWhiteSpaceCollapse() WhiteSpaceCollapse {
	return WhiteSpaceCollapse(s.keywordLonghand("white-space-collapse"))
}

// GetTextWrapMode returns the text-wrap-mode value (ComputedStyle::
// GetTextWrapMode, text-wrap-mode in core/css/css_properties.json5:8053 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetTextWrapMode() TextWrapMode {
	return TextWrapMode(s.keywordLonghand("text-wrap-mode"))
}

// GetTextWrapStyle returns the text-wrap-style value (ComputedStyle::
// GetTextWrapStyle, text-wrap-style in core/css/css_properties.json5:8067 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetTextWrapStyle() TextWrapStyle {
	return TextWrapStyle(s.keywordLonghand("text-wrap-style"))
}

// keywordLonghand is s's computed value of property, a longhand of
// keywordPropertyValues with an initial value: that one when s holds none of
// the property's keywords.
func (s *Style) keywordLonghand(property string) string {
	if value, ok := s.Get(property); ok {
		if keyword, ok := consumeKeywordPropertyValue(property, value); ok {
			return keyword
		}
	}
	return nonDefaultInitialValues[property]
}

// whiteSpaceKeywords are the longhands each white-space keyword stands for:
// Blink's EWhiteSpace packs the two (core/css/white_space.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var whiteSpaceKeywords = []struct {
	keyword  WhiteSpace
	collapse WhiteSpaceCollapse
	mode     TextWrapMode
}{
	{WhiteSpaceNormal, WhiteSpaceCollapseCollapse, TextWrapModeWrap},
	{WhiteSpaceNowrap, WhiteSpaceCollapseCollapse, TextWrapModeNowrap},
	{WhiteSpacePre, WhiteSpaceCollapsePreserve, TextWrapModeNowrap},
	{WhiteSpacePreWrap, WhiteSpaceCollapsePreserve, TextWrapModeWrap},
	{WhiteSpacePreLine, WhiteSpaceCollapsePreserveBreaks, TextWrapModeWrap},
	{WhiteSpaceBreakSpaces, WhiteSpaceCollapseBreakSpaces, TextWrapModeWrap},
}

// toWhiteSpace returns the white-space keyword of the two longhands, false
// when none names the pair (ToWhiteSpace, IsValidWhiteSpace).
func toWhiteSpace(collapse WhiteSpaceCollapse, mode TextWrapMode) (WhiteSpace, bool) {
	for _, k := range whiteSpaceKeywords {
		if k.collapse == collapse && k.mode == mode {
			return k.keyword, true
		}
	}
	return "", false
}

// isWrappingShorthand reports whether property is white-space or text-wrap,
// the shorthands of the three longhands (css_properties.json5:8261 and :8285 @
// feb46ee808abee961e9321277b70b55697d3f8ad). louis14's callers also read and
// set them as properties of their own (Style.Get and Style.Set).
func isWrappingShorthand(property string) bool {
	return property == "white-space" || property == "text-wrap"
}

// expandWrappingShorthand sets the longhands of property, white-space or
// text-wrap, from value, and nothing when value is invalid. As WhiteSpace::
// ParseShorthand (core/css/properties/shorthands/shorthands_custom.cc:6609 @
// feb46ee808abee961e9321277b70b55697d3f8ad), a white-space keyword standing
// alone names both longhands; any other value, and every text-wrap one, is
// consumed by the longhands.
func expandWrappingShorthand(style *Style, property, value string) {
	if containsEnvFunction(value) {
		// As parseDeclaredLonghand: what env() gives that does not parse
		// leaves the longhands unset.
		setLonghandsToCSSWideKeyword(style, "unset", shorthandLonghands[property])
		value = resolveEnvValue(value)
	}
	stream := NewCSSParserTokenStream(value)
	stream.ConsumeWhitespace()
	var keywords []string
	for !stream.AtEnd() {
		keyword, ok := ConsumeIdent(stream)
		if !ok {
			return
		}
		keywords = append(keywords, keyword)
	}
	if len(keywords) == 0 {
		return
	}
	if property == "white-space" && len(keywords) == 1 {
		for _, k := range whiteSpaceKeywords {
			if string(k.keyword) == keywords[0] {
				style.Set("white-space-collapse", string(k.collapse))
				style.Set("text-wrap-mode", string(k.mode))
				return
			}
		}
	}
	consumeShorthandGreedilyViaLonghands(style, property, keywords)
}

// consumeShorthandGreedilyViaLonghands mirrors
// css_parsing_utils::ConsumeShorthandGreedilyViaLonghands
// (css_parsing_utils.cc:4257 @ feb46ee808abee961e9321277b70b55697d3f8ad) for
// a shorthand of keyword longhands: each keyword goes to the first longhand
// not yet set that takes it, and a longhand left over gets its initial value.
func consumeShorthandGreedilyViaLonghands(style *Style, shorthand string, keywords []string) {
	longhands := shorthandLonghands[shorthand]
	values := make([]string, len(longhands))
next:
	for _, keyword := range keywords {
		for i, longhand := range longhands {
			if _, ok := consumeKeywordPropertyValue(longhand, keyword); ok && values[i] == "" {
				values[i] = keyword
				continue next
			}
		}
		return
	}
	for i, longhand := range longhands {
		if values[i] == "" {
			values[i] = nonDefaultInitialValues[longhand]
		}
		style.Set(longhand, values[i])
	}
}

// serializeWrappingShorthand is property, white-space or text-wrap, for the
// values of its two longhands, as StylePropertySerializer::WhiteSpaceValue and
// TextWrapValue write it (core/css/style_property_serializer.cc:3461 and
// :3431 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): for white-space its
// keyword, else the longhands that are not initial; for text-wrap the
// longhand that is not initial, the mode when both are.
func serializeWrappingShorthand(property, first, second string) string {
	longhands := shorthandLonghands[property]
	if property == "white-space" {
		if keyword, ok := toWhiteSpace(WhiteSpaceCollapse(first), TextWrapMode(second)); ok {
			return string(keyword)
		}
	} else {
		if second == nonDefaultInitialValues[longhands[1]] {
			return first
		}
		if first == nonDefaultInitialValues[longhands[0]] {
			return second
		}
	}
	return first + " " + second
}

// wrappingShorthandValue is s's computed property, white-space or text-wrap,
// false when s holds neither of its longhands.
func (s *Style) wrappingShorthandValue(property string) (string, bool) {
	longhands := shorthandLonghands[property]
	_, first := s.Properties[longhands[0]]
	_, second := s.Properties[longhands[1]]
	if !first && !second {
		return "", false
	}
	return serializeWrappingShorthand(property, s.keywordLonghand(longhands[0]), s.keywordLonghand(longhands[1])), true
}

// materializeWrappingShorthands writes the computed white-space and text-wrap
// beside their longhands, for the readers of the Properties map
// (getComputedStyle, pkg/js).
func materializeWrappingShorthands(style *Style) {
	for _, property := range []string{"white-space", "text-wrap"} {
		if value, ok := style.wrappingShorthandValue(property); ok {
			style.Properties[property] = value
		}
	}
}

// wrappingShorthandValue is white-space or text-wrap as a declaration block
// declares it: CommonShorthandChecks, then serializeWrappingShorthand.
func (d *DeclarationResult) wrappingShorthandValue(property string) string {
	values, serialized, ok := d.commonShorthandChecks(property)
	switch {
	case !ok:
		return ""
	case serialized != "":
		return serialized
	}
	return serializeWrappingShorthand(property, values[0], values[1])
}
