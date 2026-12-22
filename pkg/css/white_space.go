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
// (ComputedStyle::GetWhiteSpaceCollapse).
func (s *Style) GetWhiteSpaceCollapse() WhiteSpaceCollapse {
	return WhiteSpaceCollapseCollapse
}

// GetTextWrapMode returns the text-wrap-mode value (ComputedStyle::
// GetTextWrapMode).
func (s *Style) GetTextWrapMode() TextWrapMode {
	return TextWrapModeWrap
}

// GetTextWrapStyle returns the text-wrap-style value (ComputedStyle::
// GetTextWrapStyle).
func (s *Style) GetTextWrapStyle() TextWrapStyle {
	return TextWrapStyleAuto
}
