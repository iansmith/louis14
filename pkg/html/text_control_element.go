package html

// IsTextControl reports whether node is an element with a text entry area.
// Not implemented yet (LOU-1117).
func IsTextControl(node *Node) bool { return false }

// SelectTextControl is TextControlElement::select(). Not implemented yet
// (LOU-1117).
func (d *Document) SelectTextControl(control *Node) {}
