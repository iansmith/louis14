package html

// Stubs for the RED commit: HTMLSlotElement (core/html/html_slot_element.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

func (n *Node) IsHTMLSlotElement() bool         { return false }
func (n *Node) SupportsAssignment() bool        { return false }
func (n *Node) SlotGetName() string             { return "" }
func (n *Node) AssignedNodes() []*Node          { return nil }
func (n *Node) FlattenedAssignedNodes() []*Node { return nil }
