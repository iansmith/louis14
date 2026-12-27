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

// adjustTextButtonStyle makes the changes of the theme to the computed style
// of an input button (html.IsTextButton) that has an `appearance`. Its display
// is that of a widget (IsLaidOutAsWidget, :164-171). Unless the author gave
// it a background or a border (hasAuthorLook), which leave its
// EffectiveAppearance none, it is drawn as a push button, whose line-height is
// normal (AdjustPushButtonStyle, :566-568). Mirrors LayoutTheme::AdjustStyle
// (:293-350), which does so for every form control.
func adjustTextButtonStyle(style *Style, hasAuthorLook bool) {
	if !style.HasAppearance() {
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
	if !hasAuthorLook {
		style.Set("line-height", "normal")
	}
}

// authorLook holds, by declared name, the background and border properties an
// author declaration set as the cascade ran, and whether the last one left the
// author's value: not with `revert`. A nil one records nothing. A longhand and
// its shorthand are not matched up, so one reverted under the other's name
// still counts, and so does a `revert-layer` without a lower layer's value.
// Mirrors the author flags of CascadeResolver::CollectFlags (core/css/resolver/
// cascade_resolver.h:121-125 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type authorLook map[string]bool

func (l authorLook) record(property, value string) {
	if l == nil {
		return
	}
	// A logical longhand may be held under its internal key.
	if name := strings.TrimPrefix(property, "_"); name == "all" || isBackgroundOrBorder(name) {
		keyword, _ := cssWideKeyword(value)
		l[property] = keyword != "revert"
	}
}

// hasBackgroundOrBorder reports whether the author gave the element a
// background or a border. Mirrors ComputedStyle::HasAuthorBackground and
// HasAuthorBorder, which StyleResolverState::SetComputedStyleFlagsFromAuthorFlags
// sets (core/css/resolver/style_resolver_state.cc:554-560 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l authorLook) hasBackgroundOrBorder() bool {
	for _, fromAuthor := range l {
		if fromAuthor {
			return true
		}
	}
	return false
}

// isBackgroundOrBorder reports whether property is, or sets, a longhand with
// is_background or is_border in core/css/css_properties.json5 (:2221-2404,
// :2453-2922).
func isBackgroundOrBorder(property string) bool {
	switch property {
	case "background-repeat", "background-blend-mode", "border-collapse", "border-spacing":
		return false
	}
	return strings.HasPrefix(property, "background") || strings.HasPrefix(property, "border")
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
	style.Set(InternalEmptyLineHeightProperty, "fabricated")
	style.Set("user-select", "none")
	style.Set("white-space", "pre")
}

// TextButtonLayoutDisplay returns the display an input button whose computed
// display is d is laid out with: the button always makes a LayoutBlockFlow,
// inline-level or block-level as d is (BaseButtonInputType::
// CreateLayoutObject, core/html/forms/base_button_input_type.cc:86-89 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TextButtonLayoutDisplay(d DisplayType) DisplayType {
	switch d {
	case DisplayInlineListItem, DisplayMath, DisplayRubyText:
		return DisplayInlineBlock
	case DisplayListItem, DisplayFlowRoot, DisplayBlockMath:
		return DisplayBlock
	}
	return blockFlowDisplay(d)
}

// respectsHeightAndWidthAttributes reports whether the width and height
// attributes size node: not an input button. Mirrors InputType::
// ShouldRespectHeightAndWidthAttributes (core/html/forms/input_type.cc:972 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which only image and hidden
// inputs override; the other types are not ported.
func respectsHeightAndWidthAttributes(node *html.Node) bool {
	return !html.IsTextButton(node)
}

// textButtonOrElementDirectionality returns the directionality of node with an
// auto dir: an input button's is that of its value (Element::
// ResolveAutoDirectionality, core/dom/element.cc:6417-6420 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func textButtonOrElementDirectionality(node *html.Node) Direction {
	if !html.IsTextButton(node) {
		return elementDirectionality(node)
	}
	value, _ := node.GetAttribute("value")
	dir, _ := autoDirectionality(&html.Node{Type: html.TextNode, Text: value})
	return dir
}
