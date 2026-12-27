package html

import (
	"strconv"
	"strings"
)

// IsEditable reports whether node is editable content: its nearest
// element, or that element's nearest ancestor, with a contenteditable
// attribute has a value other than "false". Stands in for Blink's
// IsEditable (core/editing/editing_utilities.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which reads the computed
// -webkit-user-modify that html.css derives from the same attribute;
// louis14 has no user-modify property or designMode.
func IsEditable(node *Node) bool {
	for e := node; e != nil; e = e.Parent {
		if e.Type != ElementNode {
			continue
		}
		switch ContentEditable(e) {
		case "true", "plaintext-only":
			return true
		case "false":
			return false
		}
	}
	return false
}

// ContentEditable returns the state of element's contenteditable attribute:
// "true", "false", "plaintext-only" or, without a valid value, "inherit".
// Mirrors HTMLElement::contentEditable (core/html/html_element.cc:1148-1180 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ContentEditable(element *Node) string {
	value, has := element.GetAttribute("contenteditable")
	switch value = strings.ToLower(value); {
	case has && value == "":
		return "true"
	case value == "true", value == "false", value == "plaintext-only":
		return value
	}
	return "inherit"
}

// RootEditableElementOf returns the outermost editable element containing
// node, or nil when node is not editable. Mirrors RootEditableElement
// (core/editing/editing_utilities.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func RootEditableElementOf(node *Node) *Node {
	var root *Node
	for e := node; e != nil && IsEditable(e); e = e.Parent {
		if e.Type == ElementNode {
			root = e
		}
	}
	return root
}

// IsRootEditableElement reports whether node is an editable element whose
// parent is not editable. Mirrors IsRootEditableElement
// (core/editing/editing_utilities.cc).
func IsRootEditableElement(node *Node) bool {
	return node != nil && node.Type == ElementNode && RootEditableElementOf(node) == node
}

// RootEditableElement returns the root editable element of node, a node of the
// range: the text control whose inner editor holds the range, which the
// control stands for and which is no part of an editing host around the
// control, else node's own.
func (r *Range) RootEditableElement(node *Node) *Node {
	if r.TextControl != nil {
		return r.TextControl
	}
	return RootEditableElementOf(node)
}

// FocusElement makes element the document's focused element. Mirrors
// Element::Focus(const FocusParams&) (core/dom/element.cc:8304 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): Document::SetFocusedElement,
// then Element::UpdateSelectionOnFocus, which updateSelection false skips as
// SelectionBehaviorOnFocus::kNone does. suppressFocusVisible is
// FocusOptions.focusVisible: false, which keeps :focus-visible from matching
// for this focus (SelectorChecker::MatchesFocusVisiblePseudoClass,
// core/css/selector_checker.cc:3846-3852). The caller asks first whether
// element is focusable (SupportsFocus), which takes its layout object.
func (d *Document) FocusElement(element *Node, suppressFocusVisible, updateSelection bool) {
	d.SetFocusedElement(element)
	if element == nil || d.FocusedElement != element {
		return // SetFocusedElement refused it
	}
	element.FocusVisibleSuppressed = suppressFocusVisible
	if updateSelection {
		d.UpdateSelectionOnFocus(element)
	}
}

// SupportsFocus reports whether element is one that can take focus, whether
// or not it is rendered. Mirrors Element::SupportsFocus (core/dom/element.cc:
// 8864-8884 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :9298 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and its overrides, which are the
// same at both commits (the lines below are of a9f50e52).
//
// What this package does not know is passed in: hasFocusEventListeners is
// SVGElement::HasFocusEventListeners (svg/svg_element.cc:902-907), and
// isKeyboardFocusableScroller is Element::CanBeKeyboardFocusableScroller
// (dom/element.cc:8701). HTMLPlugInElement's override, which is always true, is
// the caller's too: its IsFocusableStyle asks for the answer given here.
func SupportsFocus(element *Node, hasFocusEventListeners, isKeyboardFocusableScroller bool) bool {
	switch element.NamespaceURI() {
	case XHTMLNamespaceURI:
		switch element.TagName {
		// html/forms/html_form_control_element.cc:344-347.
		case "button", "input", "select", "textarea":
			return isFocusableFormControl(element)
		// html/forms/html_option_element.cc:142-167, html/forms/
		// html_opt_group_element.cc:82-88.
		case "option", "optgroup":
			if isDisabledOption(element) || isInMenuList(element) {
				return false
			}
		// html/html_anchor_element.cc:100-106.
		case "a", "area":
			if _, isLink := element.GetAttribute("href"); isLink && !IsEditable(element) {
				return true
			}
		// html/html_summary_element.cc:169-182.
		case "summary":
			if isMainSummary(element) {
				return true
			}
		// html/media/html_media_element.cc:765-778.
		case "audio", "video":
			if _, controls := element.GetAttribute("controls"); controls {
				return true
			}
		// html/html_dialog_element.h:113, html/html_frame_element_base.h:72.
		case "dialog", "iframe", "frame":
			return true
		}
	// svg/svg_element.h:274, svg/svg_graphics_element.h:68-77, svg/
	// svg_a_element.cc:250-265.
	case SVGNamespaceURI:
		if !isSVGGraphicsElement(element) {
			return false
		}
		if hasFocusEventListeners || element.TagName == "a" && hasHref(element) && !IsEditable(element) {
			return true
		}
	}
	if root := element.GetShadowRoot(); root != nil && root.DelegatesFocus() {
		return false
	}
	tabIndex, _ := element.GetAttribute("tabindex")
	_, hasTabIndex := ParseHTMLInteger(tabIndex)
	return hasTabIndex || IsRootEditableElement(element) || isKeyboardFocusableScroller
}

// isDisabledOption reports whether an <option> or <optgroup> is disabled.
// Mirrors HTMLOptionElement::IsDisabledFormControl (core/html/forms/
// html_option_element.cc:537-542) and HTMLOptGroupElement's (core/html/forms/
// html_opt_group_element.cc:66-68), both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func isDisabledOption(element *Node) bool {
	_, disabled := element.GetAttribute("disabled")
	return disabled || element.TagName == "option" && element.Parent.HasHTMLTagName("optgroup") && isDisabledOption(element.Parent)
}

// isInMenuList reports whether the <select> an <option> or <optgroup> is in is
// a drop-down (OwnerSelectElement and UsesMenuList).
func isInMenuList(element *Node) bool {
	for n := element.Parent; n != nil; n = n.Parent {
		if n.HasHTMLTagName("select") {
			return n.UsesMenuList()
		}
	}
	return false
}

// isSVGGraphicsElement reports whether the SVG element's class inherits
// SVGGraphicsElement (core/svg/svg_graphics_element.h:34 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isSVGGraphicsElement(element *Node) bool {
	switch element.TagName {
	case "a", "defs", "foreignobject", "g", "image", "svg", "switch", "symbol", "use",
		"circle", "ellipse", "line", "path", "polygon", "polyline", "rect", // SVGGeometryElement
		"text", "textpath", "tspan": // SVGTextContentElement
		return true
	}
	return false
}

// IsInert reports whether element is inert: it, or an element it is in, has
// the inert attribute (Element::IsInertRoot, core/dom/element.cc:13213 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :13765 @
// feb46ee808abee961e9321277b70b55697d3f8ad, which ComputedStyle::IsInert
// inherits down the flat tree). The interactivity property and what a modal
// dialog makes inert are not supported.
func IsInert(element *Node) bool {
	for ; element != nil; element = FlatTreeTraversalParent(element) {
		if _, inert := element.GetAttribute("inert"); inert && element.NamespaceURI() == XHTMLNamespaceURI {
			return true
		}
	}
	return false
}

// hasHref reports whether an SVG element has a reference, an empty one
// included (HrefString().IsNull(), core/svg/svg_a_element.cc:97 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasHref(element *Node) bool {
	_, href := element.GetAttribute("href")
	_, xlinkHref := element.GetAttribute("xlink:href")
	return href || xlinkHref
}

// hasDisabledFieldsetAncestor reports whether a disabled <fieldset> disables
// control, which one does not to the controls in its legend, its first
// <legend> child. Mirrors ListedElement::UpdateAncestorDisabledState
// (core/html/forms/listed_element.cc:692-720 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasDisabledFieldsetAncestor(control *Node) bool {
	for child, ancestor := control, control.Parent; ancestor != nil; child, ancestor = ancestor, ancestor.Parent {
		if !ancestor.HasHTMLTagName("fieldset") {
			continue
		}
		if _, disabled := ancestor.GetAttribute("disabled"); disabled && child != firstHTMLChild(ancestor, "legend") {
			return true
		}
	}
	return false
}

// firstHTMLChild returns parent's first child that is the HTML element named
// tag, or nil (Traversal<ElementType>::FirstChild, core/dom/
// element_traversal.h:96 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func firstHTMLChild(parent *Node, tag string) *Node {
	for _, child := range parent.Children {
		if child.HasHTMLTagName(tag) {
			return child
		}
	}
	return nil
}

// isMainSummary reports whether summary is the first <summary> child of a
// <details> (HTMLSummaryElement::IsMainSummary, core/html/html_summary_element.cc:
// 169-174 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isMainSummary(summary *Node) bool {
	details := summary.Parent
	return details.HasHTMLTagName("details") && firstHTMLChild(details, "summary") == summary
}

// TabIndex is Element::tabIndex (core/dom/element.cc:850-862, with the
// overrides of DefaultTabIndex under core/html/ and core/svg/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :919 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the tabindex attribute or, without
// a valid one, 0 for an element that is made to take focus and -1 for others.
func TabIndex(element *Node) int {
	attribute, _ := element.GetAttribute("tabindex")
	if value, ok := ParseHTMLInteger(attribute); ok {
		return value
	}
	switch element.NamespaceURI() {
	case XHTMLNamespaceURI:
		switch element.TagName {
		case "a", "area", "audio", "button", "frame", "iframe", "input", "object", "select", "textarea", "video":
			return 0
		case "summary":
			if isMainSummary(element) {
				return 0
			}
		}
	case SVGNamespaceURI:
		if element.TagName == "a" {
			return 0
		}
	}
	return -1
}

// ParseHTMLInteger implements HTML's rules for parsing integers: white space, a
// sign and digits, whatever follows. It fails without digits and for a number
// that does not fit in 32 bits. Mirrors ParseHTMLInteger (core/html/parser/
// html_parser_idioms.cc:143-173 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// the same @ feb46ee808abee961e9321277b70b55697d3f8ad).
func ParseHTMLInteger(s string) (int, bool) {
	for s != "" && isHTMLSpace(s[0]) {
		s = s[1:]
	}
	end := 0
	if s != "" && (s[0] == '-' || s[0] == '+') {
		end++
	}
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	value, err := strconv.ParseInt(s[:end], 10, 32)
	return int(value), err == nil
}

// UpdateSelectionOnFocus places the selection for an element that has just
// been focused: a root editable element gets a caret at its first position,
// unless the selection is already in it. Mirrors Blink's
// Element::UpdateSelectionOnFocus (core/dom/element.cc:8559-8600 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose
// FirstPositionInOrBeforeNode is (element, 0) for an element that can hold
// children.
//
// A text control gets the selection inside itself, as its override restores
// the range the control cached (HTMLTextAreaElement::UpdateSelectionOnFocus,
// core/html/forms/html_text_area_element.cc:402-417 @
// feb46ee808abee961e9321277b70b55697d3f8ad, and HTMLInputElement::
// UpdateSelectionOnFocus, html_input_element.cc:349-378 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 does not store that
// range: a selection already in the control stays, and any other gives a caret
// at (0, 0).
func (d *Document) UpdateSelectionOnFocus(element *Node) {
	if element.IsHTMLElement() && IsTextControl(element) {
		// A frame's text control, focused from this document's script, is not
		// in this document's tree and takes none of its selection.
		if !d.isConnected(element) {
			return
		}
		editor := d.ensureInnerEditor(element)
		if d.Selection == nil || d.Selection.TextControl != element || !editor.Contains(d.Selection.StartContainer) {
			d.Selection = textControlRange(element, editor, 0, 0)
		}
		return
	}
	if !IsRootEditableElement(element) {
		return
	}
	if d.Selection != nil && d.Selection.RootEditableElement(d.Selection.StartContainer) == element {
		return
	}
	d.Selection = &Range{StartContainer: element, StartOffset: 0, EndContainer: element, EndOffset: 0}
}

// ElementByID returns the first element in n's subtree, n included, in tree
// order whose id is id, or nil; it stays out of the shadow trees of the hosts
// it passes. TreeScope.GetElementByID is the lookup for a whole tree scope.
func (n *Node) ElementByID(id string) *Node {
	if n == nil {
		return nil
	}
	if n.Type == ElementNode {
		if v, ok := n.GetAttribute("id"); ok && v == id {
			return n
		}
	}
	for _, c := range n.Children {
		if f := c.ElementByID(id); f != nil {
			return f
		}
	}
	return nil
}

// SetFocusedNodeIfNeeded focuses the root editable element of a non-empty
// selection, as FrameSelection::SetFocusedNodeIfNeeded does after a selection
// is set (core/editing/frame_selection.cc:360-361 and :1221-1246 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): it walks up from the
// selection's RootEditableElement to the first focusable element. An
// editable element is focusable (it has editable style), so that is the root
// itself. A selection outside any editable element leaves focus alone. The
// FrameIsFocused gate always passes in louis14, which renders a focused frame.
func (d *Document) SetFocusedNodeIfNeeded() {
	if d.Selection == nil {
		return
	}
	if root := d.Selection.RootEditableElement(d.Selection.StartContainer); root != nil {
		d.SetFocusedElement(root)
	}
}
