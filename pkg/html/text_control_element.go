package html

import (
	"slices"
	"strings"

	"louis14/pkg/wtf"
)

// InputTypeName returns the state of an <input>'s type attribute as its
// keyword. A missing or unknown value is the Text state. Mirrors
// InputType::NormalizeTypeName (core/html/forms/input_type.cc:133-186 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which lower-cases the value's
// ASCII letters and does not trim it.
func InputTypeName(input *Node) string {
	typeAttr, _ := input.GetAttribute("type")
	for i := 0; i < len(typeAttr); i++ {
		if typeAttr[i] >= 0x80 {
			return "text" // no keyword has one; ToLower would fold some to ASCII
		}
	}
	switch name := strings.ToLower(typeAttr); name {
	case "button", "checkbox", "color", "date", "datetime-local", "email",
		"file", "hidden", "image", "month", "number", "password", "radio",
		"range", "reset", "search", "submit", "tel", "time", "url", "week":
		return name
	}
	return "text"
}

// IsTextControl reports whether node is an element with a text entry area:
// a <textarea>, or an <input> whose type is a text field. Mirrors
// Element::IsTextControl, which HTMLTextAreaElement overrides to true
// (html_text_area_element.h:138) and HTMLInputElement to IsTextField()
// (html_input_element.h:432, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsTextControl(node *Node) bool {
	if node == nil || node.Type != ElementNode {
		return false
	}
	return node.TagName == "textarea" || IsTextField(node)
}

// SelectTextControl selects all the text of a text control and focuses it.
// Mirrors TextControlElement::select (core/html/forms/
// text_control_element.cc:345-353 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//   - setSelectionRangeForBinding(0, max) on a control that is not focused
//     only caches the range (SetSelectionRange, :575-598);
//   - Focus with SelectionBehaviorOnFocus::kNone focuses the control and
//     leaves the selection alone (Element::UpdateSelectionOnFocus,
//     core/dom/element.cc:8559-8564), with default FocusOptions;
//   - RestoreCachedSelection (:870-874) then makes the cached range, clamped
//     to the value, the frame's selection inside the inner editor
//     (SetSelectionRange, :600-636).
//
// An element that is not a text control is only focused: SetSelectionRange
// returns before touching the selection (:579-580). A control that cannot
// take focus is left alone: Element::Focus returns for a node that is not
// connected or not focusable (core/dom/element.cc:8305, :8369), and
// SetSelectionRange only caches the range of an unfocused control
// (:593-598).
//
// The cached range itself (selectionStart and selectionEnd) and the select
// event are not ported.
func (d *Document) SelectTextControl(control *Node) {
	if !d.isConnected(control) || !isFocusableFormControl(control) {
		return
	}
	d.FocusElement(control, false, false)
	if d.FocusedElement != control || !IsTextControl(control) {
		return
	}
	editor := d.ensureInnerEditor(control)
	d.Selection = textControlRange(control, editor, 0, len(editor.Children))
}

// ensureInnerEditor returns the element that holds the text of the text control
// control, with its present value: the inner editor of an <input>, which a
// script may need before the next layout makes it (TextControlElement::
// EnsureInnerEditorElement, core/html/forms/text_control_element.h:280 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A <textarea> has none here: its
// text children are laid out as its content.
func (d *Document) ensureInnerEditor(control *Node) *Node {
	if !IsTextField(control) {
		return control
	}
	d.updateInputShadowTree(control)
	return InnerEditor(control)
}

// textControlRange is the range from start to end of the children of editor,
// the element that holds the text of control (ensureInnerEditor).
func textControlRange(control, editor *Node, start, end int) *Range {
	return &Range{StartContainer: editor, StartOffset: start, EndContainer: editor, EndOffset: end, TextControl: control}
}

// IsDisabledFormControl reports whether the form control control is disabled,
// by its own attribute or by a <fieldset> it is in. Mirrors
// HTMLFormControlElement::IsDisabledFormControl (core/html/forms/
// html_form_control_element.cc:308-330) and ListedElement::IsActuallyDisabled
// (listed_element.cc:728-734, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsDisabledFormControl(control *Node) bool {
	_, disabled := control.GetAttribute("disabled")
	return disabled || hasDisabledFieldsetAncestor(control)
}

// isFocusableFormControl reports whether a form control can take focus: it
// is not disabled (HTMLFormControlElement::SupportsFocus,
// core/html/forms/html_form_control_element.cc:344-347 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and, for an <input>, not in
// the Hidden state, which has no box (IsFocusable needs a layout object).
func isFocusableFormControl(control *Node) bool {
	return !IsDisabledFormControl(control) &&
		(control.TagName != "input" || InputTypeName(control) != "hidden")
}

// SetTextAreaValue replaces a <textarea>'s text with value. Mirrors
// HTMLTextAreaElement::setValueForBinding, whose SetValueCommon makes the
// line endings LF, returns for the value the control already has and, with
// kSetSelectionToEnd, ends in SetSelectionRange(end, end) (core/html/forms/
// html_text_area_element.cc:628-642, 678-681 @
// feb46ee808abee961e9321277b70b55697d3f8ad): a focused control gets the caret
// at the end of the new value; an unfocused one only caches it
// (text_control_element.cc:623-692 @
// feb46ee808abee961e9321277b70b55697d3f8ad). louis14 keeps the value as the
// textarea's children, as it has no inner editor; the dirty flag and the
// cached range are not ported. A selection still in an unfocused control
// stands for the cache: it moves to the end too. The value getter in pkg/js
// reads all descendants, so a textarea holding an element never has the value
// already.
func (d *Document) SetTextAreaValue(textarea *Node, value string) {
	value = wtf.NormalizeLineEndingsToLF(value)
	isElement := func(n *Node) bool { return n.Type == ElementNode }
	if value == textarea.TextFromChildren() && !slices.ContainsFunc(textarea.Children, isElement) {
		return
	}
	d.SetTextContent(textarea, value)
	// As on focus, a frame's textarea takes none of this document's selection.
	if d.isConnected(textarea) && (d.FocusedElement == textarea || d.Selection != nil && d.Selection.TextControl == textarea) {
		end := len(textarea.Children)
		d.Selection = textControlRange(textarea, textarea, end, end)
	}
}
