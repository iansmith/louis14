package html

import (
	"strconv"
	"strings"
)

// The inner editor of an <input> text field (TextFieldInputType, core/html/
// forms/text_field_input_type.cc). Line numbers are @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// IsTextField reports whether n is an <input> whose type is a text field.
// Mirrors HTMLInputElement::IsTextField, that is InputType::
// IsTextFieldInputType (core/html/forms/input_type.h:162-169 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsTextField(n *Node) bool {
	if !n.HasHTMLTagName("input") {
		return false
	}
	switch InputTypeName(n) {
	case "email", "password", "search", "tel", "url", "text", "number":
		return true
	}
	return false
}

// InnerEditor returns the element in the user-agent shadow tree of the text
// field input that holds its text (TextControlInnerEditorElement), or nil
// before that tree is made.
//
// Blink puts it in a container when the field also has a spin button, a cancel
// button or a list of values (TextFieldInputType::CreateShadowSubtree,
// :471-517). None of these is ported, and the container alone changes no box.
func InnerEditor(input *Node) *Node {
	if !IsTextField(input) {
		return nil
	}
	root := input.UserAgentShadowRoot()
	if root == nil || len(root.rootNode.Children) == 0 || !isInnerEditorSubtree(root.rootNode.Children[0]) {
		return nil
	}
	return root.rootNode.Children[0]
}

// TextFieldOf returns the text field whose inner editor n is, or nil.
func TextFieldOf(n *Node) *Node {
	if n == nil || n.Parent == nil {
		return nil
	}
	if root := n.Parent.AsShadowRoot(); root != nil && root.IsUserAgent() && InnerEditor(root.host) == n {
		return root.host
	}
	return nil
}

// isInnerEditorSubtree tells an inner editor from what other <input> types
// have in their shadow tree: it is an element holding at most a text, where a
// slider holds elements (createSliderShadowSubtree).
func isInnerEditorSubtree(n *Node) bool {
	return n.Type == ElementNode && (len(n.Children) == 0 || n.Children[0].Type == TextNode)
}

// setInnerEditorValue makes value the text of input's inner editor, which has
// no child when it is empty. Mirrors TextControlElement::SetInnerEditorValue
// (core/html/forms/text_control_element.cc:1136-1179). A selection in the
// editor goes to the end of a new text, as the value setter puts it
// (TextFieldInputType::SetValue with kSetSelectionToEnd, :209-212).
func (d *Document) setInnerEditorValue(input, editor *Node, value string) {
	if editor.TextFromChildren() == value {
		return
	}
	inEditor := d.Selection != nil && editor.Contains(d.Selection.StartContainer)
	d.SetTextContent(editor, value)
	if inEditor {
		end := len(editor.Children)
		d.Selection = textControlRange(input, editor, end, end)
	}
}

// innerEditorValue returns the text a text field shows: its value attribute as
// its type sanitizes it. Mirrors the SanitizeValue of TextFieldInputType
// (:645-655), NumberInputType (number_input_type.cc:367-373), EmailInputType
// (email_input_type.cc:284-294) and URLInputType (url_input_type.cc:59-62, both
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The value is the attribute's: html.Node keeps no other. VisibleValue is not
// ported: it shows the Unicode form of an email's punycode host and the
// locale's form of a number, which in English is the value.
func innerEditorValue(input *Node) string {
	value, _ := input.GetAttribute("value")
	switch InputTypeName(input) {
	case "number":
		if !validFloatingPointNumber.MatchString(value) {
			return ""
		}
		if _, err := strconv.ParseFloat(value, 64); err != nil { // out of range
			return ""
		}
		return value
	case "email":
		value = removeLineBreaks(value)
		if _, multiple := input.GetAttribute("multiple"); !multiple {
			return stripLeadingAndTrailingHTMLSpaces(value)
		}
		addresses := strings.Split(value, ",")
		for i, address := range addresses {
			addresses[i] = stripLeadingAndTrailingHTMLSpaces(address)
		}
		return strings.Join(addresses, ",")
	case "url":
		return removeLineBreaks(stripLeadingAndTrailingHTMLSpaces(value))
	}
	return removeLineBreaks(value)
}

var lineBreakRemover = strings.NewReplacer("\r", "", "\n", "")

func removeLineBreaks(s string) string { return lineBreakRemover.Replace(s) }
