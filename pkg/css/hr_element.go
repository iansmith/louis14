package css

import (
	"strconv"
	"strings"

	"louis14/pkg/html"
)

// applyHRUserAgentStyles sets html.css's `hr` rule and, for one in a list box,
// its `select:-internal-list-box hr` rule (core/html/resources/html.css:129-139
// and :1332-1336 @ feb46ee808abee961e9321277b70b55697d3f8ad). display is block
// without it.
func applyHRUserAgentStyles(node *html.Node, style *Style) {
	expandShorthand(style, "overflow", "hidden")
	expandShorthand(style, "margin-block", "0.5em")
	expandShorthand(style, "margin-inline", "auto")
	expandShorthand(style, "border-style", "inset")
	expandShorthand(style, "border-width", "1px")
	style.Set("color", "gray")
	for p := node.Parent; p != nil; p = p.Parent {
		if p.HasHTMLTagName("select") && !p.UsesMenuList() {
			expandShorthand(style, "border-style", "none")
			style.Set("_margin-block-end", "0")
			return
		}
	}
}

// applyHRPresentationalAttributes maps an <hr>'s align, color, noshade and size
// attributes (HTMLHRElement::CollectStyleForPresentationAttribute,
// core/html/html_hr_element.cc:47-121 @
// feb46ee808abee961e9321277b70b55697d3f8ad). width is mapped with other
// elements' (applyPresentationalAttributes).
func applyHRPresentationalAttributes(node *html.Node, style *Style) {
	if align, ok := node.GetAttribute("align"); ok {
		left, right := "auto", "auto"
		switch asciiToLower(align) {
		case "left":
			left = "0px"
		case "right":
			right = "0px"
		}
		// The position puts these over the `hr` rule's logical margins.
		for _, margin := range [...]struct{ property, value string }{{"margin-left", left}, {"margin-right", right}} {
			style.Set(margin.property, margin.value)
			style.setCascadePosition(margin.property, cascadeRankPresentationalHint)
		}
	}
	if value, ok := node.GetAttribute("color"); ok {
		expandShorthand(style, "border-style", "solid")
		if c, ok := parseColorWithLegacyRules(value); ok {
			setHRColor(style, formatColorAsRGBA(c))
		}
	} else if _, ok := node.GetAttribute("noshade"); ok {
		expandShorthand(style, "border-style", "solid")
		setHRColor(style, "#808080") // Color::kDarkGray
	}
	if value, ok := node.GetAttribute("size"); ok {
		// Blink's StringToIntLoose also skips a vertical tab.
		size, parsed := html.ParseHTMLInteger(strings.TrimLeft(value, cssWhitespace+"\v"))
		if !parsed || size <= 1 {
			style.Set("border-bottom-width", "0px")
		} else {
			style.Set("height", strconv.Itoa(size-2)+"px")
		}
	}
}

// setHRColor sets the colour of the four borders and the background.
func setHRColor(style *Style, color string) {
	expandShorthand(style, "border-color", color)
	style.Set("background-color", color)
}
