package html

// The user-agent shadow trees of the <input> types (InputTypeView, core/html/
// forms/input_type_view.cc). Line numbers are @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// updateInputShadowTrees makes the user-agent shadow tree of every connected
// <input> the one of its type (updateInputShadowTree).
//
// No Blink analog for visiting them all: Blink makes the tree when the element
// is inserted, and HTMLInputElement::UpdateType (html_input_element.cc:453-534)
// and BaseButtonInputType::ValueAttributeChanged (base_button_input_type.cc:
// 67-70) bring it up to date. html.Node has no such hooks, so each input
// compares its tree with its type.
func (d *Document) updateInputShadowTrees() {
	if d.Root == nil {
		return
	}
	var visit func(n *Node)
	visit = func(n *Node) {
		if n.HasHTMLTagName("input") {
			d.updateInputShadowTree(n)
		}
		n.ForEachShadowIncludingChild(visit)
	}
	visit(d.Root)
}

// updateInputShadowTree makes input's user-agent shadow tree a text with its
// label when it is an input button (BaseButtonInputType::CreateShadowSubtree,
// base_button_input_type.cc:56-60) and a slider when it is a range input
// (createSliderShadowSubtree), and takes out what its type before had there
// (InputTypeView::DestroyShadowSubtree, input_type_view.cc:171-174).
func (d *Document) updateInputShadowTree(input *Node) {
	isTextButton, isRange := IsTextButton(input), IsRangeInput(input)
	if isTextButton || isRange {
		d.EnsureUserAgentShadowRoot(input, SlotAssignmentModeNamed)
	}
	root := input.UserAgentShadowRoot()
	if root == nil {
		return
	}
	// Of the types only these two have a tree here: a text, and an element.
	var child *Node
	if len(root.rootNode.Children) > 0 {
		child = root.rootNode.Children[0]
	}
	if child != nil && !(isTextButton && child.Type == TextNode || isRange && child.Type == ElementNode) {
		root.rootNode.RemoveChild(child)
		child = nil
	}
	if child == nil && isRange {
		root.rootNode.AddChild(createSliderShadowSubtree())
	}
	if isTextButton {
		if child == nil {
			child = &Node{Type: TextNode}
			root.rootNode.AddChild(child)
		}
		child.Text = ValueOrDefaultLabel(input)
	}
}
