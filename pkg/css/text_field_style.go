package css

import (
	"math"

	"louis14/pkg/html"
)

// The styles of an <input> text field (html.IsTextField) and of the inner
// editor in its user-agent shadow tree. Line numbers are @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// textSecurityProperty is the `-webkit-text-security` property
// (css_properties.json5:8140), which any text is masked by and which an inner
// editor inherits from its field.
const textSecurityProperty = "-webkit-text-security"

// GetTextSecurity returns -webkit-text-security: none, disc, circle or square.
// Mirrors ComputedStyle::TextSecurity.
func (s *Style) GetTextSecurity() string {
	if value, ok := s.Get(textSecurityProperty); ok {
		return value
	}
	return "none"
}

// applyTextFieldUserAgentStyles gives style the UA rules of a text field
// (core/html/resources/html.css:424-437, 485-509, 548-569 and, disabled,
// :1042-1055). A `size` gives its width, in layout. Its overflow does not
// change its baseline (TextFieldInputType::AdjustStyle, core/html/forms/
// text_field_input_type.cc:449-453).
func applyTextFieldUserAgentStyles(node *html.Node, style *Style) {
	applyFormControlTextStyles(style)
	style.Set("font-family", "Arial") // -webkit-small-control
	style.Set("text-align", "start")
	style.Set("appearance", "auto")
	style.Set(InternalAlignContentBlockProperty, "center")
	style.Set(InternalIgnoreOverflowForInlineBlockBaselineProperty, "true")
	expandShorthand(style, "padding-block", "1px")
	expandShorthand(style, "padding-inline", "2px")
	setFormBorder(style, "2px", "inset", "#767676")
	style.Set("box-sizing", "content-box")
	switch html.InputTypeName(node) {
	case "search":
		style.Set("box-sizing", "border-box")
	case "tel":
		style.Set("direction", "ltr")
	}
	if html.IsDisabledFormControl(node) {
		style.Set("background-color", "rgba(239, 239, 239, 0.3)")
		style.Set("color", "rgb(84, 84, 84)")
	} else {
		style.Set("cursor", "text")
		style.Set("background-color", "field")
		style.Set("color", "fieldtext")
	}
}

// adjustInnerEditorStyle makes style, which inherits from the text field, that
// of node when it is an inner editor. Mirrors TextControlInnerEditorElement::
// CustomStyleForLayoutObject (core/html/forms/text_control_inner_elements.cc:
// 155-268). `field-sizing: content` (its caret width), user-select and
// user-modify are not ported.
func adjustInnerEditorStyle(node *html.Node, style *Style, styles map[*html.Node]*Style) {
	input := html.TextFieldOf(node)
	if input == nil {
		return
	}
	field := styles[input]
	for _, property := range []string{"direction", "unicode-bidi", "text-overflow"} {
		if value, ok := field.Get(property); ok {
			style.Set(property, value)
		}
	}
	if input.IsFocused { // TextControlElement::ValueForTextOverflow
		style.Set("text-overflow", "clip")
	}
	setDisplay(style, DisplayFlowRoot)
	style.Set("white-space-collapse", string(WhiteSpaceCollapsePreserve))
	style.Set("text-wrap-mode", string(TextWrapModeNowrap))
	style.Set("overflow-wrap", "normal")
	style.Set("overflow-x", "scroll")
	style.Set("overflow-y", "scroll")
	style.Set("scrollbar-width", "none")
	style.Set("scrollbar-color", "auto")
	style.Set(InternalEmptyLineHeightProperty, "fabricated")
	style.Set(InternalIgnoreOverflowForInlineBlockBaselineProperty, "true")

	// The author's line-height does not make the line lower than the font is
	// high, nor count in a field with a height above it.
	lineHeight := float64(int(field.GetLineHeight()))
	logicalHeight := "height"
	if IsVerticalWritingMode(field) {
		logicalHeight = "width"
	}
	height, isFixed := field.GetLength(logicalHeight)
	value, _ := field.Get(logicalHeight)
	_, isPercent := ParsePercentage(value)
	if math.Floor(field.GetFontSize()+0.5) >= lineHeight || isPercent || IsMathFunctionWithPercent(value) ||
		isFixed && height > lineHeight {
		style.Set("line-height", "normal")
	}
}
