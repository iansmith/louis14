package css

import (
	"strings"

	"louis14/pkg/html"
)

// This file ports the display adjustments of Blink's StyleAdjuster
// (core/css/resolver/style_adjuster.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the computed-style fixups that
// run once an element's cascade is complete and before its children are
// styled. Only the display-related parts are ported; the rest of Blink's
// AdjustComputedStyle (overflow, touch-action, text-decoration skip-ink,
// columns on SVG text, ...) is either handled elsewhere in louis14 or not
// yet ported.

// IsInBlockifyingDisplay mirrors ComputedStyle::IsInBlockifyingDisplay: true
// when AdjustStyleForDisplay ran under a layout parent that blockifies its
// children (style_adjuster.cc:765-766).
func (s *Style) IsInBlockifyingDisplay() bool { return s.isInBlockifyingDisplay }

// IsInInlinifyingDisplay mirrors ComputedStyle::IsInInlinifyingDisplay: true
// when AdjustStyleForDisplay ran under a layout parent that inlinifies its
// children (core/css/resolver/style_adjuster.cc:805 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) IsInInlinifyingDisplay() bool { return s.isInInlinifyingDisplay }

// IsDisplayMath mirrors ComputedStyle::IsDisplayMath (kMath / kBlockMath).
func (s *Style) IsDisplayMath() bool {
	d := s.GetDisplay()
	return d == DisplayMath || d == DisplayBlockMath
}

// OriginalDisplay mirrors ComputedStyle::OriginalDisplay: the display
// before StyleAdjuster blockified or otherwise adjusted it. A style that
// never went through AdjustComputedStyle reports its current display.
func (s *Style) OriginalDisplay() DisplayType {
	if s.originalDisplay != "" {
		return s.originalDisplay
	}
	return s.GetDisplay()
}

// isDisplayInlineType mirrors ComputedStyle::IsDisplayInlineType (core/style/
// computed_style.h:2756-2759 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isDisplayInlineType(d DisplayType) bool {
	switch d {
	case DisplayInline, DisplayInlineBlock, DisplayInlineFlex, DisplayInlineGrid,
		DisplayInlineTable, DisplayInlineListItem, DisplayRuby, DisplayRubyText,
		DisplayMath:
		return true
	}
	return false
}

// IsOriginalDisplayInlineType mirrors ComputedStyle::
// IsOriginalDisplayInlineType, isDisplayInlineType of OriginalDisplay:
// an out-of-flow box that was inline-level before blockification takes
// its static position beside the inline cursor
// (inline_layout_algorithm.cc:807, block_layout_algorithm.cc:1663).
func (s *Style) IsOriginalDisplayInlineType() bool {
	return isDisplayInlineType(s.OriginalDisplay())
}

// BlockifiesChildren mirrors ComputedStyle::BlockifiesChildren
// (core/style/computed_style.h:1798-1803 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): flex, grid and math containers,
// and a display:contents box that was itself blockified. louis14 has no
// grid-lanes, layout-custom or ForcesBlockifiesChildren (<mtd>) yet.
func (s *Style) BlockifiesChildren() bool {
	switch d := s.GetDisplay(); d {
	case DisplayFlex, DisplayInlineFlex, DisplayGrid, DisplayInlineGrid,
		DisplayMath, DisplayBlockMath:
		return true
	case DisplayContents:
		return s.isInBlockifyingDisplay
	}
	return false
}

// InlinifiesChildren mirrors ComputedStyle::InlinifiesChildren
// (core/style/computed_style.h:1805-1817 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a ruby, block ruby or ruby-text
// box always inlinifies its in-flow children (css-ruby-1
// #anon-gen-inlinize), and an inline box, a display:contents box or an
// inline list item does when it was itself inlinified (css-display-4
// #inlinify).
func (s *Style) InlinifiesChildren() bool {
	switch s.GetDisplay() {
	case DisplayRuby, DisplayBlockRuby, DisplayRubyText:
		return true
	case DisplayContents, DisplayInline:
		return s.isInInlinifyingDisplay
	case DisplayInlineListItem:
		// kInlineListItem only: louis14 folds kInlineFlowRootListItem, an
		// atomic inline, into the same DisplayType.
		return s.isInInlinifyingDisplay && s.IsInlineBoxListItem()
	}
	return false
}

// LayoutParentStyle returns the style Blink's StyleResolverState::
// LayoutParentStyle would hold for a box whose flat-tree parent is parent:
// the style of the nearest ancestor-or-self of parent that is a layout
// parent, i.e. not display:contents (LayoutTreeBuilderTraversal::
// IsLayoutParent / LayoutParent, core/dom/layout_tree_builder_traversal.cc:
// 65-80 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, read by
// ElementResolveContext, element_resolve_context.cc:107). With no layout
// parent it falls back to parent's own style (style_resolver_state.cc:
// 135-137). For a pseudo-element, parent is its originating element.
func LayoutParentStyle(parent *html.Node, styles map[*html.Node]*Style) *Style {
	for p := parent; p != nil; p = styleParent(p) {
		s := styles[p]
		if s == nil {
			break
		}
		if s.GetDisplay() != DisplayContents {
			return s
		}
	}
	if parent == nil {
		return nil
	}
	return styles[parent]
}

// AdjustComputedStyle applies StyleAdjuster's display adjustments to style,
// the computed style of element (nil for a pseudo-element, which is neither
// an HTML, SVG nor MathML element) whose layout parent has style
// layoutParentStyle (see LayoutParentStyle; nil at the root). Mirrors the
// display steps of StyleAdjuster::AdjustComputedStyle in Blink's order
// (style_adjuster.cc:1118-1199, :1316-1325 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//  1. AdjustStyleForHTMLElement (:1126-1130);
//  2. an element rendered in the top layer, and a ::backdrop, are out of flow
//     and not display: contents (adjustStyleForTopLayer);
//  3. the document element and floated / out-of-flow boxes get
//     EquivalentBlockDisplay (:1172-1178);
//  4. math display values on non-MathML elements compute to inline / block
//     (:1186-1191);
//  5. AdjustStyleForDisplay against the layout parent (:1196-1199);
//  6. AdjustStyleForSvgElement, or display:contents → none on MathML
//     elements (:1316-1325).
func AdjustComputedStyle(element *html.Node, style, layoutParentStyle *Style) {
	style.originalDisplay = style.GetDisplay()
	// IsInBlockifyingDisplay is computed fresh for every style, as Blink's
	// builder starts from its initial (false) value; a Clone of a
	// blockified style must not carry it under a non-blockifying parent.
	style.isInBlockifyingDisplay = false
	style.isInInlinifyingDisplay = false
	style.isSpecifiedDisplayWebkitBox = false
	style.isFieldSetOrMediaElement = isFieldSetOrMediaElement(element)
	ns := ""
	if element != nil {
		ns = element.NamespaceURI()
	}
	if ns == html.XHTMLNamespaceURI && style.GetDisplay() != DisplayNone {
		AdjustStyleForHTMLElement(element, style)
	}
	adjustStyleForTopLayer(element, style)

	if style.GetDisplay() != DisplayNone {
		display := style.GetDisplay()
		if isDocumentElement(element) ||
			(display != DisplayContents && (style.HasOutOfFlowPosition() || style.IsFloating())) {
			setDisplay(style, EquivalentBlockDisplay(display))
		}
		if ns != html.MathMLNamespaceURI && style.IsDisplayMath() {
			if style.GetDisplay() == DisplayBlockMath {
				setDisplay(style, DisplayBlock)
			} else {
				setDisplay(style, DisplayInline)
			}
		}
		AdjustStyleForDisplay(element, style, layoutParentStyle)
	}

	switch ns {
	case html.SVGNamespaceURI:
		AdjustStyleForSvgElement(element, style)
	case html.MathMLNamespaceURI:
		// https://drafts.csswg.org/css-display/#unbox-mathml
		if style.GetDisplay() == DisplayContents {
			setDisplay(style, DisplayNone)
		}
	}
}

// adjustStyleForTopLayer marks style as rendered in the top layer when element
// is, and gives it, as a ::backdrop's, an absolute position unless it has a
// fixed one, and a box if it is display: contents. An element is rendered in
// the top layer when it is in it and its overlay is auto; the document element
// then keeps its style. Mirrors StyleAdjuster::AdjustComputedStyle
// (core/css/resolver/style_adjuster.cc:1135-1172 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and
// ComputedStyle::IsRenderedInTopLayer (core/style/computed_style.cc:3018 @ the
// same SHA). The forced stacking context of both is pkg/render's to read from
// IsRenderedInTopLayer.
func adjustStyleForTopLayer(element *html.Node, style *Style) {
	if element != nil {
		style.topLayerElement = nil
		if element.IsInTopLayer() && style.Properties["overlay"] == overlayAuto {
			style.topLayerElement = element
		}
	}
	if !style.IsRenderedInTopLayer() || isDocumentElement(element) || style.GetDisplay() == DisplayNone {
		return
	}
	if !style.HasOutOfFlowPosition() {
		style.Set("position", "absolute")
	}
	if style.GetDisplay() == DisplayContents {
		setDisplay(style, DisplayBlock)
	}
}

// overlayNone and overlayAuto are the values of `overlay` (EOverlay, generated
// from core/css/css_properties.json5:6555-6563 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const (
	overlayNone = "none"
	overlayAuto = "auto"
)

// IsRenderedInTopLayer reports whether the box of s goes in the top layer: s
// is the style of an element rendered there, or of its ::backdrop. Mirrors
// ComputedStyle::IsRenderedInTopLayer (core/style/computed_style.cc:3018 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *Style) IsRenderedInTopLayer() bool { return s != nil && s.topLayerElement != nil }

// OverlayCSSValue is the resolved value of `overlay` for an element of style
// s: none, unless the element has a box in the top layer. Mirrors
// Overlay::CSSValueFromComputedStyleInternal
// (core/css/properties/longhands/longhands_custom.cc:12567-12583 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *Style) OverlayCSSValue() string {
	if s.IsRenderedInTopLayer() && s.topLayerElement.HasDisplayedStyle {
		return overlayAuto
	}
	return overlayNone
}

// AdjustStyleForHTMLElement mirrors the display cases of
// StyleAdjuster::AdjustStyleForHTMLElement (style_adjuster.cc:539-650 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): unusual elements turn
// display:contents into none (css-display "Unboxing in HTML"), frames never
// honor position / display / float, and a legend is blockified.
// Image collapse (IsCollapsed) is not ported.
func AdjustStyleForHTMLElement(element *html.Node, style *Style) {
	switch element.TagName {
	case "frame", "frameset":
		// :560-567.
		style.Set("position", "static")
		setDisplay(style, DisplayBlock)
		style.Set("float", "none")
	case "legend":
		// :579-589.
		if d := style.GetDisplay(); d != DisplayContents {
			setDisplay(style, EquivalentBlockDisplay(d))
		}
	case "img", "textarea", "embed", "object",
		"br", "wbr", "meter", "progress", "canvas", "audio", "video",
		"input", "select", "iframe":
		// :542-548, :598-622, :631-645.
		if style.GetDisplay() == DisplayContents {
			setDisplay(style, DisplayNone)
		}
	}
}

// AdjustStyleForDisplay mirrors StyleAdjuster::AdjustStyleForDisplay
// (style_adjuster.cc:757-824 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a
// box whose layout parent blockifies its children is marked
// IsInBlockifyingDisplay and, unless it is display:contents, takes its
// EquivalentBlockDisplay; an in-flow box whose layout parent inlinifies its
// children is marked IsInInlinifyingDisplay, takes its
// EquivalentInlineDisplay and does not float (:789-806), except an element
// whose layout parent is a fieldset or a media element (ShouldBeInlinified,
// :160-172, which finds that parent by skipping display:contents ancestors
// as LayoutParentStyle does); an inline box whose
// writing mode differs from its layout parent's becomes inline-block (CSS
// Writing Modes 4 §3.1; not for pseudo-elements, element == nil); and last, a
// -webkit-box or -webkit-inline-box with a vertical orient and a
// -webkit-line-clamp becomes a flow-root or an inline-block that HasLineClamp
// (:850-862 @ feb46ee808abee961e9321277b70b55697d3f8ad). Not ported:
// SetIsFlexOrGridOrCustomItem and SetIsInsideDisplayIgnoringFloatingChildren
// (louis14 reads the parent's display at layout time instead) and the
// input-file / canvas-subtree exceptions.
func AdjustStyleForDisplay(element *html.Node, style, layoutParentStyle *Style) {
	if layoutParentStyle != nil && layoutParentStyle.BlockifiesChildren() {
		style.isInBlockifyingDisplay = true
		if d := style.GetDisplay(); d != DisplayContents {
			setDisplay(style, EquivalentBlockDisplay(d))
		}
	}
	if layoutParentStyle != nil && layoutParentStyle.InlinifiesChildren() &&
		!style.HasOutOfFlowPosition() &&
		(element == nil || !layoutParentStyle.isFieldSetOrMediaElement) {
		if style.IsFloating() {
			style.Set("float", "none")
		}
		style.isInInlinifyingDisplay = true
		setDisplay(style, EquivalentInlineDisplay(style.GetDisplay()))
	}
	// No layout parent (the root): compare against the initial horizontal-tb.
	parentIsVertical := layoutParentStyle != nil && IsVerticalWritingMode(layoutParentStyle)
	if element != nil && style.GetDisplay() == DisplayInline &&
		IsVerticalWritingMode(style) != parentIsVertical {
		setDisplay(style, DisplayInlineBlock)
	}
	if style.GetLineClamp() != 0 && style.isBoxOrientVertical() {
		switch style.specifiedDisplay() {
		case displayWebkitBox:
			setDisplay(style, DisplayFlowRoot)
			style.isSpecifiedDisplayWebkitBox = true
		case displayWebkitInlineBox:
			setDisplay(style, DisplayInlineBlock)
			style.isSpecifiedDisplayWebkitBox = true
		}
	}
}

// isFieldSetOrMediaElement reports the elements whose children
// ShouldBeInlinified exempts: HTMLFieldSetElement and HTMLMediaElement.
func isFieldSetOrMediaElement(element *html.Node) bool {
	if element == nil || element.NamespaceURI() != html.XHTMLNamespaceURI {
		return false
	}
	switch element.TagName {
	case "fieldset", "audio", "video":
		return true
	}
	return false
}

// AdjustStyleForSvgElement mirrors the display and position parts of
// StyleAdjuster::AdjustStyleForSvgElement (style_adjuster.cc:176-225 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): only the outermost <svg>
// honors CSS position, and display:contents computes to none on the
// outermost <svg> and on every SVG element except nested <svg>, <g>, <use>
// and <tspan>, whose children are hoisted (css-display "Unboxing in SVG").
// A <foreignObject> with an inline display computes to block. The
// text-decoration resets and the same blockification of <text> are not
// ported.
func AdjustStyleForSvgElement(element *html.Node, style *Style) {
	// SVGElement::IsOutermostSVGSVGElement (core/svg/svg_element.cc:116-140 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a copy in the shadow tree of
	// a <use> has that as its parent, and a direct child of a
	// <foreignObject> is an outermost <svg>.
	parent := element.ParentOrShadowHostElement()
	isSVGRoot := element.TagName == "svg" && (!parent.IsSVGElement() || parent.HasSVGTagName("foreignobject"))
	if !isSVGRoot {
		style.Set("position", "static")
	}
	if element.TagName == "foreignobject" && isDisplayInlineType(style.GetDisplay()) {
		setDisplay(style, DisplayBlock)
	}
	if style.GetDisplay() != DisplayContents {
		return
	}
	switch element.TagName {
	case "svg", "g", "use", "tspan":
		if !isSVGRoot {
			return
		}
	}
	setDisplay(style, DisplayNone)
}

// isDocumentElement reports whether element is the document's root element
// (element->GetDocument().documentElement() == element): the first
// element child of the document node, whatever its name, or an <html>
// without a parent. louis14 parses fragments without an
// implicit <html>; their top-level elements are not document elements.
func isDocumentElement(element *html.Node) bool {
	return element != nil && (isRootElement(element) || element.Parent == nil &&
		element.TagName == "html" && element.NamespaceURI() == html.XHTMLNamespaceURI)
}

// IsVerticalWritingMode reports whether s has a vertical writing mode.
func IsVerticalWritingMode(s *Style) bool {
	switch wm, _ := s.Get("writing-mode"); wm {
	case "vertical-rl", "vertical-lr", "sideways-rl", "sideways-lr":
		return true
	}
	return false
}

// IsHorizontalTypographicMode reports whether s sets its text in a
// horizontal typographic mode: horizontal-tb and the two sideways modes.
// Mirrors blink::IsHorizontalTypographicMode (platform/text/writing_mode.h:97
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsHorizontalTypographicMode(s *Style) bool {
	switch wm, _ := s.Get("writing-mode"); wm {
	case "vertical-rl", "vertical-lr":
		return false
	}
	return true
}

// AdjustStyleForTextCombine turns style, an anonymous inline-block style
// inherited from combined text's, into the style of the box that holds the
// text: as wide as the font is high and one em high, in a horizontal line.
// fontHeight is the height of the style's primary font, its ascent plus its
// descent (ComputedStyleBuilder::FontHeight). Mirrors
// StyleAdjuster::AdjustStyleForTextCombine (core/css/resolver/
// style_adjuster.cc:423-442 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func AdjustStyleForTextCombine(style *Style, fontHeight float64) {
	width, oneEm := formatPx(fontHeight), formatPx(style.GetFontSize())
	style.Set("contain-intrinsic-width", width)
	style.Set("contain-intrinsic-height", oneEm)
	style.Set("height", oneEm)
	style.Set("line-height", oneEm)
	style.Set("max-height", oneEm)
	style.Set("max-width", width)
	style.Set("min-height", oneEm)
	style.Set("min-width", width)
	style.Set("width", width)
	AdjustStyleForCombinedText(style)
}

// AdjustStyleForCombinedText resets, on the style of combined text, what a
// composition set as one glyph does not take from its characters: it is set
// horizontally and centred, with no spacing, indent, decoration or emphasis
// mark of its own. Mirrors StyleAdjuster::AdjustStyleForCombinedText
// (core/css/resolver/style_adjuster.cc:444-466 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func AdjustStyleForCombinedText(style *Style) {
	style.Set("text-combine-upright", "none")
	style.Set("letter-spacing", "0px")
	style.Set("text-align", "center")
	style.Set("text-decoration-line", "none")
	style.Set("text-emphasis-style", "none")
	style.Set("vertical-align", "middle")
	style.Set("word-break", "keep-all")
	style.Set("word-spacing", "0px")
	style.Set("writing-mode", "horizontal-tb")
	style.AppliedTextDecorations = nil
	style.Set("text-indent", "0px")
}

// displayWebkitBox and displayWebkitInlineBox are the display values that
// GetDisplay reads as flex and inline-flex, but that Blink keeps apart
// (EDisplay::kWebkitBox and kWebkitInlineBox).
const (
	displayWebkitBox       = "-webkit-box"
	displayWebkitInlineBox = "-webkit-inline-box"
)

// specifiedDisplay returns the display value of s as it is written.
func (s *Style) specifiedDisplay() string {
	val, _ := s.Get("display")
	return asciiToLower(strings.TrimSpace(val))
}

// setDisplay sets the display of s to d. A -webkit-box stays one where d is its
// block or inline equivalent (EquivalentBlockDisplay and
// EquivalentInlineDisplay, core/css/resolver/style_adjuster.cc:248-356 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func setDisplay(s *Style, d DisplayType) {
	if s.GetDisplay() == d {
		return
	}
	switch specified := s.specifiedDisplay(); {
	case specified == displayWebkitInlineBox && d == DisplayFlex:
		s.Set("display", displayWebkitBox)
	case specified == displayWebkitBox && d == DisplayInlineFlex:
		s.Set("display", displayWebkitInlineBox)
	default:
		s.Set("display", string(d))
	}
}
