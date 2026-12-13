package css

import (
	"slices"
	"strings"

	"louis14/pkg/html"
)

// The ::scroll-button() and ::scroll-marker-group pseudo-elements of CSS
// Overflow 5. Blink has one PseudoId for each of the four buttons and for
// the group before and after its originating element (core/style/
// computed_style_constants.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
// here a button is one of ScrollButtonPseudoElements and the group is
// PseudoElementScrollMarkerGroup, wherever it is placed.

// PseudoElementScrollMarkerGroup is the ::scroll-marker-group pseudo-element.
const PseudoElementScrollMarkerGroup = "scroll-marker-group"

// The four ::scroll-button() pseudo-elements.
const (
	scrollButtonBlockStart  = "scroll-button-block-start"
	scrollButtonInlineStart = "scroll-button-inline-start"
	scrollButtonInlineEnd   = "scroll-button-inline-end"
	scrollButtonBlockEnd    = "scroll-button-block-end"
)

// ScrollButtonPseudoElements is the four ::scroll-button() pseudo-elements,
// in the order of their boxes (kBoxTreeOrder, core/dom/
// layout_tree_builder_traversal.cc:530-535, same SHA).
var ScrollButtonPseudoElements = [...]string{
	scrollButtonBlockStart, scrollButtonInlineStart, scrollButtonInlineEnd, scrollButtonBlockEnd,
}

// scrollButtonSelectorPrefix starts Selector.PseudoElement for a
// `::scroll-button(<arg>)` selector: "scroll-button(<arg>)", the argument
// lower-cased.
const scrollButtonSelectorPrefix = "scroll-button("

// scrollButtonSelectorArgument is the argument of a ::scroll-button()
// selector's PseudoElement, and whether pseudo is one.
func scrollButtonSelectorArgument(pseudo string) (string, bool) {
	arg, ok := strings.CutPrefix(pseudo, scrollButtonSelectorPrefix)
	return strings.TrimSuffix(arg, ")"), ok
}

// isScrollButtonArgument reports whether arg, lower-cased, is a valid
// ::scroll-button() argument: `*` or a <scroll-button-direction>
// (CSSSelectorParser::ConsumePseudo, kPseudoScrollButton, core/css/parser/
// css_selector_parser.cc:2014-2030, and IsScrollButtonDirectionKeyword,
// :114-128 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isScrollButtonArgument(arg string) bool {
	switch arg {
	case "*", "up", "down", "left", "right", "block-start", "block-end", "inline-start", "inline-end":
		return true
	}
	return false
}

// hasValidScrollButtonArguments reports whether every top-level
// `::scroll-button(` in sel has a valid argument.
func hasValidScrollButtonArguments(sel string) bool {
	const token = "::" + scrollButtonSelectorPrefix
	for strings.Contains(sel, token) {
		idx := findTopLevelPseudoElement(sel, token)
		if idx < 0 {
			return true
		}
		sel = sel[idx+len(token):]
		end := indexTopLevel(sel, ')')
		if end < 0 || !isScrollButtonArgument(strings.ToLower(trimCSSSpace(sel[:end]))) {
			return false
		}
		sel = sel[end+1:]
	}
	return true
}

// scrollButtonForArgument is the button a ::scroll-button() argument other
// than `*` names on an element with the originating style: a logical
// keyword names its button, and a physical one the button on that side in
// the element's writing direction (ScrollButtonPseudoElement::
// PseudoIdFromScrollButtonArgument, core/dom/
// scroll_button_pseudo_element.cc:29-80 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func scrollButtonForArgument(arg string, originating *Style) string {
	switch arg {
	case "block-start":
		return scrollButtonBlockStart
	case "inline-start":
		return scrollButtonInlineStart
	case "inline-end":
		return scrollButtonInlineEnd
	case "block-end":
		return scrollButtonBlockEnd
	}
	writingMode, rtl := "", false
	if originating != nil {
		writingMode, _ = originating.Get("writing-mode")
		rtl = originating.GetDirection() == DirectionRTL
	}
	side := arg // left, right
	switch arg {
	case "up":
		side = "top"
	case "down":
		side = "bottom"
	}
	switch inlineStart, inlineEnd, blockStart, _ := physicalSidesFor(writingMode, rtl); side {
	case blockStart:
		return scrollButtonBlockStart
	case inlineStart:
		return scrollButtonInlineStart
	case inlineEnd:
		return scrollButtonInlineEnd
	}
	return scrollButtonBlockEnd
}

// IsScrollButtonPseudoElement reports whether pseudoElement is one of
// ScrollButtonPseudoElements.
func IsScrollButtonPseudoElement(pseudoElement string) bool {
	return slices.Contains(ScrollButtonPseudoElements[:], pseudoElement)
}

// HasScrollButtonRules reports whether any rule of the stylesheets names a
// ::scroll-button(): without one no element has a button, and
// HasScrollButtonStyle need not be asked.
func HasScrollButtonRules(stylesheets []*Stylesheet) bool {
	for _, sheet := range stylesheets {
		for i := range sheet.Rules {
			if strings.Contains(sheet.Rules[i].Selector.PseudoElement, scrollButtonSelectorPrefix) {
				return true
			}
		}
	}
	return false
}

// HasScrollButtonStyle reports whether a ::scroll-button() rule matches
// node, whichever button it names: the element may then have buttons
// (ComputedStyle::HasPseudoElementStyle(kPseudoIdScrollButton) in
// ComputedStyle::CanGeneratePseudoElement, core/style/
// computed_style.h:2543-2548 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// A rule with a descendant combinator before the pseudo-element matches
// node when its selector matches an ancestor, as in
// computePseudoElementStyle.
func HasScrollButtonStyle(node *html.Node, stylesheets []*Stylesheet, viewportWidth, viewportHeight float64) bool {
	for _, sheet := range stylesheets {
		for i := range sheet.Rules {
			rule := &sheet.Rules[i]
			pseudo, ofDescendants := strings.CutPrefix(rule.Selector.PseudoElement, descendantPseudoElementPrefix)
			if !strings.HasPrefix(pseudo, scrollButtonSelectorPrefix) || !RuleMediaApplies(rule, viewportWidth, viewportHeight) {
				continue
			}
			if !ofDescendants {
				if _, ok := matchRule(node, rule, nil); ok {
					return true
				}
				continue
			}
			for ancestor := node.Parent; ancestor != nil; ancestor = ancestor.Parent {
				if _, ok := matchRule(ancestor, rule, nil); ok {
					return true
				}
			}
		}
	}
	return false
}

// pseudoElementRuleMatches reports whether a rule whose selector names the
// pseudo-element rulePseudo styles pseudoElement of an element with the
// originating style. A ::scroll-button() rule styles the buttons its
// argument names; any other rule styles the pseudo-element it names.
func pseudoElementRuleMatches(rulePseudo, pseudoElement string, originating *Style) bool {
	if rulePseudo == pseudoElement {
		return true
	}
	arg, ok := scrollButtonSelectorArgument(rulePseudo)
	if !ok || !IsScrollButtonPseudoElement(pseudoElement) {
		return false
	}
	return arg == "*" || scrollButtonForArgument(arg, originating) == pseudoElement
}

// applyScrollButtonUAStyle sets the UA style of a ::scroll-button() on
// style, which no rule has styled yet (core/css/scroll_button.css:1-23 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Its `appearance: auto` look is
// drawn as louis14 draws a <button>'s: a solid border, where the sheet has
// an outset one for the theme to replace. The :disabled, :active and
// :focus-visible rules (:25-41) are not applied (LOU-1116).
func applyScrollButtonUAStyle(style *Style) {
	for _, side := range physicalSides {
		style.Set("margin-"+side, "0")
	}
	// padding-block: 1px; padding-inline: 6px, in the writing mode the
	// button inherits. One an author rule gives the button itself does
	// not move them (LOU-1116).
	writingMode, _ := style.Get("writing-mode")
	inlineStart, inlineEnd, blockStart, blockEnd := physicalSidesFor(writingMode, style.GetDirection() == DirectionRTL)
	style.Set("padding-"+blockStart, "1px")
	style.Set("padding-"+blockEnd, "1px")
	style.Set("padding-"+inlineStart, "6px")
	style.Set("padding-"+inlineEnd, "6px")
	setFormBorder(style, "2px", "solid", "buttonborder")
	for _, decl := range scrollButtonUADeclarations {
		style.Set(decl[0], decl[1])
	}
}

// scrollButtonUADeclarations is the rest of scroll_button.css:1-23. Of the
// font shorthand's `-webkit-small-control` it has the size, style and
// weight; the family stays the inherited one, as for louis14's <button>.
var scrollButtonUADeclarations = [...][2]string{
	{InternalAlignContentBlockProperty, "center"},
	{"font-style", "normal"},
	{"font-weight", "normal"},
	{"font-size", "13.3333px"},
	{"text-rendering", "auto"},
	{"letter-spacing", "normal"},
	{"word-spacing", "normal"},
	{"line-height", "normal"},
	{"text-transform", "none"},
	{"text-indent", "0"},
	{"text-shadow", "none"},
	{"display", "inline-block"},
	{"text-align", "center"},
	{"cursor", "default"},
	{"box-sizing", "border-box"},
	{"background-color", "buttonface"},
	{"color", "buttontext"},
	{"align-items", "flex-start"},
}

// AdjustStyleForScrollMarkerGroup applies StyleAdjuster's
// ::scroll-marker-group rules to style: its display is blockified, and it
// has layout containment, and size containment too when in flow
// (core/css/resolver/style_adjuster.cc:809-811 and :1201-1213 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func AdjustStyleForScrollMarkerGroup(style *Style) {
	setDisplay(style, EquivalentBlockDisplay(style.GetDisplay()))
	contain := []string{"layout"}
	switch {
	case style.HasSizeContainment() || !style.HasOutOfFlowPosition():
		contain = append(contain, "size")
	case style.HasInlineSizeContainment():
		contain = append(contain, "inline-size")
	}
	if style.HasPaintContainment() {
		contain = append(contain, "paint")
	}
	if style.HasStyleContainment() {
		contain = append(contain, "style")
	}
	style.Set("contain", strings.Join(contain, " "))
}

// ScrollMarkerGroupPosition is the computed scroll-marker-group: "before",
// "after" or "" for none (core/css/css_properties.json5:5469-5482 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) ScrollMarkerGroupPosition() string {
	v, _ := s.Get("scroll-marker-group")
	if v = strings.ToLower(strings.TrimSpace(v)); v == "before" || v == "after" {
		return v
	}
	return ""
}

// isValidScrollMarkerGroupValue validates a scroll-marker-group
// declaration: none | before | after
// (core/css/css_properties.json5:5469-5482, same SHA).
func isValidScrollMarkerGroupValue(value string) bool {
	if isDeferredOrCSSWideValue(value) {
		return true
	}
	s := newComponentStream(value)
	return s.consumeIdent("none", "before", "after") != "" && s.atEnd()
}
