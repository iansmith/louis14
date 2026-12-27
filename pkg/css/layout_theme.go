package css

import (
	"strings"

	"louis14/pkg/html"
)

// The parts of LayoutTheme that change a computed style (core/layout/
// layout_theme.cc). Line numbers are @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// HasAppearance reports whether `appearance` leaves a form control its native
// look: it is not none. louis14 does not alias the prefixed property, so both
// are read.
func (s *Style) HasAppearance() bool {
	for _, property := range []string{"appearance", "-webkit-appearance"} {
		if v, _ := s.Get(property); strings.EqualFold(v, "none") {
			return false
		}
	}
	return true
}

// InternalEmptyLineHeightProperty is the UA-only -internal-empty-line-height
// property: "fabricated" gives a block container without a line the height
// and the baseline of one, as an input button without a label has. Mirrors
// Blink's -internal-empty-line-height (css_properties.json5:10926, name
// HasLineIfEmpty). Blink's is inherited; here only the button's own box asks.
const InternalEmptyLineHeightProperty = "-internal-empty-line-height"

// HasLineIfEmpty reports -internal-empty-line-height: fabricated. Mirrors
// ComputedStyle::HasLineIfEmpty.
func (s *Style) HasLineIfEmpty() bool {
	return s.Properties[InternalEmptyLineHeightProperty] == "fabricated"
}

// nativeAppearance returns the computed `appearance` of an <input> whose UA
// style has one, and false when that is none.
func nativeAppearance(style *Style) (string, bool) {
	// Without one the author's is the initial none.
	appearance, ok := style.Get("appearance")
	if !ok || !style.HasAppearance() {
		return "", false
	}
	if prefixed, ok := style.Get("-webkit-appearance"); ok { // the author's, as HasAppearance has it
		appearance = prefixed
	}
	return appearance, true
}

// adjustInputStyle makes the changes of the theme to the computed style of an
// input button (html.IsTextButton), a range input or a text field
// (html.IsTextField) that has an `appearance`.
// Its display is that of a widget (IsLaidOutAsWidget, :164-171). Unless
// `appearance` is button (AdjustAppearanceWithElementType, :254-258) or the
// author gave it a background or a border (hasAuthorLook; IsControlStyled,
// :490-497), an input button is drawn as a push button, whose line-height is
// normal (AdjustPushButtonStyle, :566-568). Mirrors LayoutTheme::AdjustStyle
// (:293-350), which does so for every form control.
//
// A text field without a look of its author's, or a box-shadow
// (IsControlStyled, :502-507), is drawn by ThemePainter with a flat border,
// which is here a solid one.
func adjustInputStyle(node *html.Node, style *Style, hasAuthorLook bool) {
	appearance, ok := nativeAppearance(style)
	if !ok {
		return
	}
	switch style.GetDisplay() {
	case DisplayInline, DisplayInlineTable, DisplayTableRowGroup, DisplayTableHeaderGroup,
		DisplayTableFooterGroup, DisplayTableRow, DisplayTableColumnGroup, DisplayTableColumn,
		DisplayTableCell, DisplayTableCaption:
		setDisplay(style, DisplayInlineBlock)
	case DisplayListItem, DisplayTable:
		setDisplay(style, DisplayBlock)
	}
	if html.IsTextButton(node) && !hasAuthorLook && !strings.EqualFold(appearance, "button") {
		style.Set("line-height", "normal")
	}
	if html.IsTextField(node) && !hasAuthorLook && len(style.GetBoxShadow()) == 0 {
		for _, side := range physicalSides {
			style.Set("border-"+side+"-style", "solid")
		}
	}
}

// authorLook holds the keys of the background and border longhands whose value
// is an author declaration's as the cascade runs; a `revert` takes them out. A
// `revert-layer` counts without a lower layer's value too. Mirrors the author
// flags of CascadeResolver::CollectFlags (core/css/resolver/
// cascade_resolver.h:121-125 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type authorLook map[string]bool

func (l authorLook) record(property, value string) {
	var keys []string
	switch property {
	case "all":
		keys = allShorthandKeys
	case "-webkit-border-image": // a longhand without is_border (:6912)
		return
	default:
		// louis14 does not resolve the prefixed aliases (css_properties.json5:
		// 8688-8733, :10048-10061, :10712-10745 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		keys = declarationKeys(strings.TrimPrefix(property, "-webkit-"))
	}
	keyword, _ := cssWideKeyword(value)
	for _, key := range keys {
		if !isBackgroundOrBorder(longhandOfStorageKey(key)) {
			continue
		}
		if keyword == "revert" {
			delete(l, key)
		} else {
			l[key] = true
		}
	}
}

// hasBackgroundOrBorder reports whether the author gave the element a
// background or a border. Mirrors ComputedStyle::HasAuthorBackground and
// HasAuthorBorder, which StyleResolverState::SetComputedStyleFlagsFromAuthorFlags
// sets (core/css/resolver/style_resolver_state.cc:554-560 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l authorLook) hasBackgroundOrBorder() bool { return len(l) > 0 }

// isBackgroundOrBorder reports whether property is, or sets, a longhand with
// is_background or is_border in core/css/css_properties.json5 (:2221-2404,
// :2453-2922).
func isBackgroundOrBorder(property string) bool {
	switch property {
	case "background-repeat", "background-blend-mode", "border-collapse", "border-spacing",
		"border-horizontal-spacing", "border-vertical-spacing":
		return false
	}
	return strings.HasPrefix(property, "background") || strings.HasPrefix(property, "border")
}

// formControlTextStyle is what a button, a range input or a text field does not
// take from its parent, next to the longhands of `font` (core/html/resources/
// html.css:424-440 and, for a button, :896-908). The other form controls of
// louis14 still inherit it.
var formControlTextStyle = []struct{ property, value string }{
	{"line-height", "normal"},
	{"letter-spacing", "normal"},
	{"word-spacing", "normal"},
	{"text-transform", "none"},
	{"text-indent", "0px"},
	{"text-shadow", "none"},
	{"cursor", "default"},
}

// applyFormControlTextStyles gives style formControlTextStyle and the initial
// value of the longhands of `font` that applyUserAgentStyles does not set.
func applyFormControlTextStyles(style *Style) {
	for _, longhand := range shorthandLonghands["font"] {
		switch longhand {
		case "font-family", "font-size", "font-style", "font-weight", "font-language-override": // applyUserAgentStyles has them
		default:
			applyInitialOrUnset(style, longhand, "initial")
		}
	}
	for _, d := range formControlTextStyle {
		style.Set(d.property, d.value)
	}
}

// applyButtonUserAgentStyles gives style what a <button> and an input button
// share. In the UA sheet (core/html/resources/html.css:504-506, :896-) it is
// the look and the internal -internal-align-content-block: center, with which
// layout's AlignBlockContent centers the content of the block container both
// make (HTMLButtonElement::CreateLayoutObject, core/html/forms/
// html_button_element.cc:59-74, and BaseButtonInputType::CreateLayoutObject,
// base_button_input_type.cc:86-89, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Without a baseline of its own such a box synthesizes one off its content
// box, and its overflow does not force that (HTMLButtonElement::AdjustStyle,
// html_button_element.cc:76-80; ButtonInputType, SubmitInputType and
// ResetInputType::AdjustStyle, button_input_type.cc:47-51,
// submit_input_type.cc:87-91, reset_input_type.cc:64-68, all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func applyButtonUserAgentStyles(node *html.Node, style *Style) {
	applyFormControlTextStyles(style)
	style.Set("color", "buttontext")
	style.Set(InternalAlignContentBlockProperty, "center")
	if node.IsHTMLElement() {
		style.Set(InternalInlineBlockBaselineEdgeProperty, "content-box")
		style.Set(InternalIgnoreOverflowForInlineBlockBaselineProperty, "true")
	}
	style.Set("box-sizing", "border-box")
	expandShorthand(style, "padding-block", "1px")
	expandShorthand(style, "padding-inline", "6px")
	setFormBorder(style, "2px", "solid", "#767676")
	style.Set("background-color", "#efefef")
	style.Set("text-align", "center")
}

// applyInputButtonUserAgentStyles gives style the UA rules of an input button
// (html.IsTextButton): those of a button, and its own (core/html/resources/
// html.css:870-875).
func applyInputButtonUserAgentStyles(node *html.Node, style *Style) {
	applyButtonUserAgentStyles(node, style)
	style.Set("appearance", "auto")
	style.Set(InternalEmptyLineHeightProperty, "fabricated")
	style.Set("user-select", "none")
	style.Set("white-space", "pre")
}

// TextButtonLayoutDisplay returns the display an input button or a text field
// whose computed display is d is laid out with: either always makes a
// LayoutBlockFlow, inline-level or block-level as d is (BaseButtonInputType::
// CreateLayoutObject, core/html/forms/base_button_input_type.cc:86-89 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; TextFieldInputType's,
// text_field_input_type.cc:455-458 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TextButtonLayoutDisplay(d DisplayType) DisplayType {
	switch d {
	case DisplayInlineListItem, DisplayMath, DisplayRubyText:
		return DisplayInlineBlock
	case DisplayListItem, DisplayFlowRoot, DisplayBlockMath:
		return DisplayBlock
	}
	return blockFlowDisplay(d)
}

// RangeInputLayoutDisplay is TextButtonLayoutDisplay for a range input, which
// always makes a LayoutFlexibleBox (RangeInputType::CreateLayoutObject,
// core/html/forms/range_input_type.cc:293-296 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func RangeInputLayoutDisplay(d DisplayType) DisplayType {
	switch d = TextButtonLayoutDisplay(d); d {
	case DisplayInlineBlock:
		return DisplayInlineFlex
	case DisplayBlock:
		return DisplayFlex
	}
	return d
}

// respectsHeightAndWidthAttributes reports whether the width and height
// attributes size node: not an input button, a range input or a text field.
// Mirrors InputType::ShouldRespectHeightAndWidthAttributes (core/html/forms/
// input_type.cc:972 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which only
// image and hidden inputs override; the other types are not ported.
func respectsHeightAndWidthAttributes(node *html.Node) bool {
	return !html.IsTextButton(node) && !html.IsRangeInput(node) && !html.IsTextField(node)
}

// textButtonOrElementDirectionality returns the directionality of node with an
// auto dir: that of an input button or a text field, but for a number, is that
// of its value (Element::ResolveAutoDirectionality, core/dom/element.cc:
// 6417-6420, with the IsAutoDirectionalityFormAssociated of BaseTextInputType,
// core/html/forms/base_text_input_type.cc:150-152, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func textButtonOrElementDirectionality(node *html.Node) Direction {
	if !html.IsTextButton(node) && (!html.IsTextField(node) || html.InputTypeName(node) == "number") {
		return elementDirectionality(node)
	}
	value, _ := node.GetAttribute("value")
	dir, _ := autoDirectionality(&html.Node{Type: html.TextNode, Text: value})
	return dir
}
