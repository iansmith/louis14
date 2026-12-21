package html

// FlatTreeNodeData is a slotted node's place in the flat tree: the slot it
// is assigned to and its neighbors among that slot's assigned nodes, which
// are its flat tree siblings. Mirrors Blink's FlatTreeNodeData
// (core/dom/flat_tree_node_data.h:17-74 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Slot assignment writes it
// (SlotAssignment.RecalcAssignment); Node.AssignedSlot and the flat tree
// traversal read it. Blink's manually_assigned_slot_ belongs to the
// imperative slot.assign() API, which is not ported.
type FlatTreeNodeData struct {
	assignedSlot            *Node
	previousInAssignedNodes *Node
	nextInAssignedNodes     *Node
}

// clearFlatTreeNodeData mirrors Node::ClearFlatTreeNodeData
// (core/dom/node.cc:1793-1796 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) clearFlatTreeNodeData() {
	if n.flatTreeNodeData != nil {
		*n.flatTreeNodeData = FlatTreeNodeData{}
	}
}

// IsSlotable reports whether n can be assigned to a slot: a text node or an
// element. Mirrors Node::IsSlotable (core/dom/node.h:551 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) IsSlotable() bool {
	return n.Type == TextNode || n.Type == ElementNode
}

// SlotName returns the name of the slot n asks for: an element's slot
// attribute, and the empty name, the default slot's, for an element without
// one and for a text node. Mirrors Node::SlotName (core/dom/node.cc:
// 2099-2107 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a missing attribute
// already reads as the empty string here, which is what
// HTMLSlotElement::NormalizeSlotName (core/html/html_slot_element.cc:64-66 @
// the same SHA) turns Blink's null into.
func (n *Node) SlotName() string {
	if n.Type != ElementNode {
		return ""
	}
	return n.Attributes["slot"]
}

// slotAssignmentRoot returns the shadow root that assigns n to a slot: its
// parent's, when that root has a slot assignment. Mirrors
// Node::GetSlotAssignmentRoot (core/dom/node.cc:3531-3535 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) slotAssignmentRoot() *ShadowRoot {
	if root := n.ParentElementShadowRoot(); root != nil && root.HasSlotAssignment() {
		return root
	}
	return nil
}

// AssignedSlot returns the slot n is assigned to, or nil: n is not a shadow
// host's child, the host's shadow tree has no slot for it, the slot is no
// longer in that shadow tree, or the host's root has had no slot assignment
// yet. Mirrors Node::AssignedSlotWithoutRecalc (core/dom/node.cc:3580-3588 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// The answer is the latest slot assignment's. Blink's Node::AssignedSlot
// (:3537-3576 @ the same SHA) recalculates a dirty root first; here, after a
// change to the DOM, the caller runs Document.RecalcSlotAssignments, or
// SlotAssignment.RecalcAssignment on the parent's root, before asking (see
// SlotAssignment).
func (n *Node) AssignedSlot() *Node {
	if n.flatTreeNodeData == nil || n.slotAssignmentRoot() == nil {
		return nil
	}
	// Blink clears the slot from its removal hooks; louis14 has none, so a
	// slot that has left the shadow tree, or n its host, is found here.
	slot := n.flatTreeNodeData.assignedSlot
	if slot == nil || slot.OwnerShadowHost() != n.Parent {
		return nil
	}
	return slot
}

// RemovedFromFlatTree runs when n leaves the flat tree, while it is still
// attached: slot assignment finds a host's child no slot takes or fallback
// content of a slot that has assigned nodes, n's parent becomes a shadow
// host, or n is about to be removed from the DOM. n and its descendants lose
// what style resolution stored on them, and their CSS animations and
// transitions are cancelled. Mirrors Node::RemovedFromFlatTree
// (core/dom/node.cc:3825-3839 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// which detaches the layout tree:
// Element::DetachLayoutTree(false) clears the pseudo-elements, cancels the
// CSS animations and drops the computed style (core/dom/element.cc:
// 4745-4763, :4798-4802 @ the same SHA) for the element, its shadow tree and
// its children, the state Node.removedFrom clears.
//
// A slot in the detached subtree takes its assigned nodes with it; see
// detachAssignedNodesLayoutTree.
func (n *Node) RemovedFromFlatTree() {
	n.removedFrom()
	n.detachAssignedNodesLayoutTree()
}
