package html

// The label of an <input> button (BaseButtonInputType, core/html/forms/
// base_button_input_type.cc, and its subclasses' default labels). Line
// numbers without a SHA are @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// IsTextButton reports whether n is an <input> whose button shows a text: one
// of type button, submit or reset. Mirrors HTMLInputElement::IsTextButton
// (core/html/forms/html_input_element.cc:2138-2140, input_type.h:126-129).
func IsTextButton(n *Node) bool {
	if !n.HasHTMLTagName("input") {
		return false
	}
	switch InputTypeName(n) {
	case "button", "submit", "reset":
		return true
	}
	return false
}

// ValueOrDefaultLabel returns the text of an input button: its value
// attribute, the empty one too, or without one the default label of its type
// in English (IDS_FORM_SUBMIT_LABEL, IDS_FORM_RESET_LABEL). Mirrors
// HTMLInputElement::ValueOrDefaultLabel (core/html/forms/
// html_input_element.cc:1293-1298) over SubmitInputType::DefaultLabel
// (submit_input_type.cc:77 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// ResetInputType::DefaultLabel (reset_input_type.cc:60 @ the same SHA) and
// InputType::DefaultLabel, which is null.
func ValueOrDefaultLabel(input *Node) string {
	if value, ok := input.GetAttribute("value"); ok {
		return value
	}
	switch InputTypeName(input) {
	case "submit":
		return "Submit"
	case "reset":
		return "Reset"
	}
	return ""
}

// updateTextButtonShadowTrees makes the user-agent shadow tree of every
// connected input button hold its label (updateTextButtonShadowTree).
//
// No Blink analog for visiting them all: Blink makes the tree when the element
// is inserted, and HTMLInputElement::UpdateType and BaseButtonInputType::
// ValueAttributeChanged (base_button_input_type.cc:67-70) bring it up to date.
// html.Node has no such hooks, so each button compares its text with its
// label.
func (d *Document) updateTextButtonShadowTrees() {
	if d.Root == nil {
		return
	}
	var visit func(n *Node)
	visit = func(n *Node) {
		if n.HasHTMLTagName("input") {
			d.updateTextButtonShadowTree(n)
		}
		n.ForEachShadowIncludingChild(visit)
	}
	visit(d.Root)
}

// updateTextButtonShadowTree makes input's user-agent shadow tree one text
// node with its label when it is an input button (BaseButtonInputType::
// CreateShadowSubtree, base_button_input_type.cc:56-60), and takes that text
// node out when it is one no longer (InputTypeView::DestroyShadowSubtree,
// input_type_view.cc:171-174).
func (d *Document) updateTextButtonShadowTree(input *Node) {
	isTextButton := IsTextButton(input)
	if isTextButton {
		d.EnsureUserAgentShadowRoot(input, SlotAssignmentModeNamed)
	}
	root := input.UserAgentShadowRoot()
	if root == nil {
		return
	}
	var text *Node
	if children := root.rootNode.Children; len(children) == 1 && children[0].Type == TextNode {
		text = children[0]
	}
	if !isTextButton {
		if text != nil {
			root.rootNode.RemoveChild(text)
		}
		return
	}
	if text == nil {
		text = &Node{Type: TextNode}
		root.rootNode.AddChild(text)
	}
	text.Text = ValueOrDefaultLabel(input)
}
