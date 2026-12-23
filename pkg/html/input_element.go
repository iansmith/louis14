package html

import (
	"iter"
	"slices"
)

// The checkedness of an <input> (HTMLInputElement, core/html/forms/
// html_input_element.cc; line numbers are @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and then @
// feb46ee808abee961e9321277b70b55697d3f8ad, or one number where the two
// agree).
//
// Until something dirties it, the checkedness is the presence of the checked
// attribute, so a node the parser or a constructor makes needs no setting up.
//
// Blink keeps each radio button group's checked button in a
// RadioButtonGroupScope; here the group is found by walking the tree
// (checkedInRestOfRadioGroup), and the paths that add a button to a group call
// AddToRadioButtonGroup or AddSubtreeToRadioButtonGroups.

// isCheckable reports whether n is a checkbox or a radio button
// (HTMLInputElement::IsCheckable, :1175, :1188).
func (n *Node) isCheckable() bool {
	if !n.HasHTMLTagName("input") {
		return false
	}
	t := InputTypeName(n)
	return t == "checkbox" || t == "radio"
}

func (n *Node) isRadioButton() bool {
	return n.HasHTMLTagName("input") && InputTypeName(n) == "radio"
}

// Checked is the element's checkedness, whatever its type
// (HTMLInputElement::Checked, :1179, :1192).
func (n *Node) Checked() bool {
	if n.dirtyCheckedness {
		return n.checkedness
	}
	_, has := n.Attributes["checked"]
	return has
}

// SetChecked sets the checkedness, which the checked attribute no longer
// moves after this. A radio button that becomes checked unchecks the rest of
// its group (HTMLInputElement::SetChecked, :1191, :1204).
func (n *Node) SetChecked(checked bool) {
	was := n.Checked()
	n.checkedness, n.dirtyCheckedness = checked, true
	if checked && !was && n.isRadioButton() {
		n.uncheckRestOfRadioGroup()
	}
}

// CheckedAttributeAdded follows the adding of a checked attribute: an element
// whose checkedness is not dirty becomes checked and stays not dirty
// (HTMLInputElement::ParseAttribute, :937-946, :950-959).
func (n *Node) CheckedAttributeAdded() {
	if !n.dirtyCheckedness && n.isRadioButton() {
		n.uncheckRestOfRadioGroup()
	}
}

// Indeterminate is the indeterminate IDL attribute
// (HTMLInputElement::indeterminate).
func (n *Node) Indeterminate() bool { return n.indeterminate }

// SetIndeterminate sets the indeterminate IDL attribute
// (HTMLInputElement::setIndeterminate, :1238, :1251).
func (n *Node) SetIndeterminate(indeterminate bool) { n.indeterminate = indeterminate }

// ShouldAppearChecked reports whether n is a checked checkbox or radio button
// (HTMLInputElement::ShouldAppearChecked, :2204, :2285).
func (n *Node) ShouldAppearChecked() bool { return n.isCheckable() && n.Checked() }

// ShouldAppearIndeterminate reports whether n is what :indeterminate matches:
// a checkbox with its indeterminate flag (checkbox_input_type.cc:127), a
// radio button whose group has none checked (radio_input_type.cc:317), or a
// <progress> with no value (HTMLProgressElement::ShouldAppearIndeterminate,
// core/html/html_progress_element.cc:170).
func (n *Node) ShouldAppearIndeterminate() bool {
	switch {
	case n.HasHTMLTagName("progress"):
		_, determinate := n.Attributes["value"]
		return !determinate
	case n.isRadioButton():
		if n.Checked() {
			return false
		}
		for range n.checkedInRestOfRadioGroup() {
			return false
		}
		return true
	}
	return n.isCheckable() && n.indeterminate
}

// AddToRadioButtonGroup follows n joining a radio button group, by being
// inserted or by a change of its name, type or form owner: a checked button
// takes the group (RadioButtonGroup::Add, radio_button_group_scope.cc:99 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A button neither in a document
// nor with a form owner is in no group scope
// (HTMLInputElement::GetRadioButtonGroupScope, :2249, :2330).
func (n *Node) AddToRadioButtonGroup() {
	if n.isRadioButton() && n.Checked() && n.inRadioButtonGroupScope() {
		n.uncheckRestOfRadioGroup()
	}
}

func (n *Node) inRadioButtonGroupScope() bool {
	return n.isConnected() || n.formOwner() != nil
}

// FormAttributeChanged follows a change of an input's form attribute, which
// ends the parser's say in its form owner (ListedElement::
// FormAttributeChanged, core/html/forms/listed_element.cc:423 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (n *Node) FormAttributeChanged() { n.resetParserForm() }

// resetParserForm drops the form owner the parser gave n, which then joins
// the radio button group that leaves it in.
func (n *Node) resetParserForm() {
	n.parserForm = nil
	n.AddToRadioButtonGroup()
}

// AddSubtreeToRadioButtonGroups is AddToRadioButtonGroup for n and the
// elements under it, shadow trees included, after n is inserted
// (HTMLInputElement::InsertedInto, :1880, :1940). Of the checked buttons of
// one group the last in tree order takes it.
func (n *Node) AddSubtreeToRadioButtonGroups() {
	var buttons []*Node
	var collect func(*Node)
	collect = func(node *Node) {
		if node.isRadioButton() && node.Checked() {
			buttons = append(buttons, node)
		}
		node.ForEachShadowIncludingChild(collect)
	}
	collect(n)
	// Last first: it unchecks the earlier ones of its group, which then
	// have nothing to take.
	for _, button := range slices.Backward(buttons) {
		button.AddToRadioButtonGroup()
	}
}

// uncheckRestOfRadioGroup follows n taking its group. A group scope holds one
// checked button (RadioButtonGroup::SetCheckedButton); a button in none
// unchecks only the first it finds (RadioInputType::WillUpdateCheckedness,
// radio_input_type.cc:367).
func (n *Node) uncheckRestOfRadioGroup() {
	grouped := n.inRadioButtonGroupScope()
	for button := range n.checkedInRestOfRadioGroup() {
		button.SetChecked(false)
		if !grouped {
			return
		}
	}
}

// checkedInRestOfRadioGroup yields, in tree order, the checked ones of the
// other radio buttons of n's group: those of its tree with its form owner, or
// none, and its name, compared case-sensitively. A button with no name is
// alone (RadioButtonGroupScope::AddButton;
// RadioInputType::CheckedRadioButtonForGroup, radio_input_type.cc:340).
func (n *Node) checkedInRestOfRadioGroup() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		name := n.Attributes["name"]
		if name == "" {
			return
		}
		form := n.formOwner()
		var walk func(*Node) bool
		walk = func(node *Node) bool {
			if node != n && node.isRadioButton() && node.Checked() && node.Attributes["name"] == name &&
				node.formOwner() == form && !yield(node) {
				return false
			}
			for _, child := range node.Children {
				if !walk(child) {
					return false
				}
			}
			return true
		}
		walk(n.treeRoot())
	}
}

// partParserForms follows the detaching of n's subtree: an input and the form
// the parser gave it lose the association when only one of them is in it, and
// the input joins the radio button group that leaves it in (ListedElement::
// RemovedFrom, ::FormRemovedFromTree and ::ResetFormOwner,
// core/html/forms/listed_element.cc:212, :272, :378 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (n *Node) partParserForms() {
	var walk func(*Node)
	walk = func(node *Node) {
		if node.parserForm != nil && !n.IsShadowIncludingInclusiveAncestorOf(node.parserForm) {
			node.resetParserForm()
		}
		for _, input := range node.parserInputs {
			if input.parserForm == node && !n.IsShadowIncludingInclusiveAncestorOf(input) {
				input.resetParserForm()
			}
		}
		node.ForEachShadowIncludingChild(walk)
	}
	walk(n)
}

// formOwner is the <form> n belongs to: for a connected element with a form
// attribute the element of its tree with that id, if it is a form; else the
// form the parser gave it; else the nearest ancestor form
// (ListedElement::ResetFormOwner, core/html/forms/listed_element.cc:313,
// :378).
func (n *Node) formOwner() *Node {
	if id, ok := n.Attributes["form"]; ok && n.isConnected() {
		if form := n.TreeScope().GetElementByID(id); form.HasHTMLTagName("form") {
			return form
		}
		return nil
	}
	if n.parserForm != nil {
		return n.parserForm
	}
	for ancestor := n.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if ancestor.HasHTMLTagName("form") {
			return ancestor
		}
	}
	return nil
}

// isConnected reports whether n is in a document's tree or in a shadow tree
// of it (Node::isConnected, core/dom/node.h:814 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) isConnected() bool {
	for {
		host := n.ParentOrShadowHostNode()
		if host == nil {
			return n.isDocumentNode()
		}
		n = host
	}
}
