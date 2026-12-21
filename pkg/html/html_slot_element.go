package html

// htmlSlotElement holds the members of Blink's HTMLSlotElement
// (core/html/html_slot_element.h:177-183 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for a <slot> node; see Node.slot.
// Not ported: slotchange_event_enqueued_ (louis14 dispatches no slotchange
// event) and manually_assigned_nodes_ (the imperative slot.assign() API).
type htmlSlotElement struct {
	// assignedNodes are the host's children assigned to the slot by the
	// latest slot assignment, in the host's child order.
	assignedNodes []*Node
	// flatTreeChildren are the slot's children in the flat tree as of the
	// latest slot assignment: the assigned nodes, or the slot's own
	// children, its fallback content, when it has none. Kept to find the
	// fallback content that stops showing (recalcFlatTreeChildren); the
	// traversal reads assignedNodes and Children.
	flatTreeChildren []*Node
}

// IsHTMLSlotElement reports whether n is an HTML <slot> element
// (IsA<HTMLSlotElement>, core/html/html_slot_element.h:45 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); an SVG element named slot is
// not one.
func (n *Node) IsHTMLSlotElement() bool {
	return n != nil && n.HasHTMLTagName("slot")
}

// SupportsAssignment reports whether n is a slot that takes part in slot
// assignment: a <slot> in a shadow tree. A <slot> in the document tree is an
// ordinary element. Mirrors ToHTMLSlotElementIfSupportsAssignmentOrNull and
// HTMLSlotElement::SupportsAssignment (core/html/html_slot_element.h:110,
// :234-241 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) SupportsAssignment() bool {
	return n.IsHTMLSlotElement() && n.IsInShadowTree()
}

// SlotGetName returns the name of the slot n, a <slot>: its name attribute,
// empty for a default slot. Mirrors HTMLSlotElement::GetName
// (core/html/html_slot_element.cc:406-408 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not to be confused with
// Node.SlotName, the slot a node asks to be assigned to.
func (n *Node) SlotGetName() string {
	return n.Attributes["name"]
}

// AssignedNodes returns the nodes the latest slot assignment assigned to
// the slot n, in the host's child order; nil for a slot with none, for a
// slot outside a shadow tree and for a node that is not a slot. The caller
// must not modify the slice. Mirrors HTMLSlotElement::AssignedNodes
// (core/html/html_slot_element.cc:82-89 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which recalculates a dirty root
// first; see Node.AssignedSlot for why the caller does that here.
func (n *Node) AssignedNodes() []*Node {
	if n.slot == nil || !n.SupportsAssignment() {
		return nil
	}
	return n.slot.assignedNodes
}

// FlattenedAssignedNodes returns the slot's assigned nodes with each slot
// among them replaced by its own flattened assigned nodes, or, for a slot
// with no assigned node, its fallback content flattened the same way: what
// slot.assignedNodes({flatten: true}) returns. nil for a slot outside a
// shadow tree and for a node that is not a slot. Mirrors
// HTMLSlotElement::FlattenedAssignedNodes and CollectFlattenedAssignedNodes
// (core/html/html_slot_element.cc:93-120, :155-161 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) FlattenedAssignedNodes() []*Node {
	if !n.SupportsAssignment() {
		return nil
	}
	return n.collectFlattenedAssignedNodes(nil)
}

// collectFlattenedAssignedNodes appends the flattened assigned nodes of n, a
// slot that supports assignment, to nodes.
func (n *Node) collectFlattenedAssignedNodes(nodes []*Node) []*Node {
	candidates := n.AssignedNodes()
	if len(candidates) == 0 {
		// Fallback contents.
		candidates = n.Children
	}
	for _, node := range candidates {
		switch {
		case !node.IsSlotable():
		case node.SupportsAssignment():
			nodes = node.collectFlattenedAssignedNodes(nodes)
		default:
			nodes = append(nodes, node)
		}
	}
	return nodes
}

// willRecalcAssignedNodes clears the slot's assigned nodes before a slot
// assignment. Mirrors HTMLSlotElement::WillRecalcAssignedNodes
// (core/html/html_slot_element.h:79 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The slice is dropped, not
// truncated: a caller may still hold the one AssignedNodes returned.
func (n *Node) willRecalcAssignedNodes() {
	if n.slot == nil {
		n.slot = &htmlSlotElement{}
	}
	n.slot.assignedNodes = nil
}

// appendAssignedNode mirrors HTMLSlotElement::AppendAssignedNode
// (core/html/html_slot_element.cc:299-302 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) appendAssignedNode(hostChild *Node) {
	n.slot.assignedNodes = append(n.slot.assignedNodes, hostChild)
}

// didRecalcAssignedNodes mirrors HTMLSlotElement::DidRecalcAssignedNodes
// (core/html/html_slot_element.h:80-85 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 has no display locks.
func (n *Node) didRecalcAssignedNodes() {
	n.updateFlatTreeNodeDataForAssignedNodes()
	n.recalcFlatTreeChildren()
}

// updateFlatTreeNodeDataForAssignedNodes records on each assigned node its
// slot and its neighbors. Mirrors HTMLSlotElement::
// UpdateFlatTreeNodeDataForAssignedNodes (core/html/html_slot_element.cc:
// 313-351 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose
// ParentSlotChanged call marks a node for style recalc; louis14 restyles
// every node on every pass.
func (n *Node) updateFlatTreeNodeDataForAssignedNodes() {
	var previous *Node
	for _, current := range n.slot.assignedNodes {
		if current.flatTreeNodeData == nil {
			current.flatTreeNodeData = &FlatTreeNodeData{}
		}
		*current.flatTreeNodeData = FlatTreeNodeData{assignedSlot: n, previousInAssignedNodes: previous}
		if previous != nil {
			previous.flatTreeNodeData.nextInAssignedNodes = current
		}
		previous = current
	}
}

// recalcFlatTreeChildren sets the slot's flat tree children after a slot
// assignment: its assigned nodes, or its own slottable children as fallback
// content when it has none. Fallback content that was showing and no longer
// is leaves the flat tree; a host's child that is no longer assigned is
// handled by SlotAssignment.RecalcAssignment. Mirrors
// HTMLSlotElement::RecalcFlatTreeChildren (core/html/html_slot_element.cc:
// 372-396 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose
// NotifySlottedNodesOfFlatTreeChange marks the moved nodes for style recalc;
// louis14 restyles every node on every pass.
func (n *Node) recalcFlatTreeChildren() {
	oldFlatTreeChildren := n.slot.flatTreeChildren
	if len(n.slot.assignedNodes) == 0 {
		// Use children as fallback.
		var fallback []*Node
		for _, child := range n.Children {
			if child.IsSlotable() {
				fallback = append(fallback, child)
			}
		}
		n.slot.flatTreeChildren = fallback
		return
	}
	n.slot.flatTreeChildren = n.slot.assignedNodes
	for _, node := range oldFlatTreeChildren {
		if node.Parent == n {
			node.RemovedFromFlatTree()
		}
	}
}

// detachAssignedNodesLayoutTree runs for n, the root of a subtree that left
// the flat tree: the nodes assigned to a slot in it leave the flat tree with
// their slot, though they are children of the slot's host and not in the
// subtree. Mirrors HTMLSlotElement::DetachLayoutTree (core/html/
// html_slot_element.cc:416-437 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// which Element::DetachLayoutTree reaches for every slot under the detached
// node. A node that is no longer the host's child is not the slot's to
// detach (:422-433 @ the same SHA).
//
// Only n's own tree is searched: a slot in the shadow tree of a host under
// n is assigned that host's children, which are under n themselves.
func (n *Node) detachAssignedNodesLayoutTree() {
	if assigned := n.AssignedNodes(); len(assigned) > 0 {
		host := n.OwnerShadowHost()
		for _, node := range assigned {
			if node.Parent == host {
				node.RemovedFromFlatTree()
			}
		}
	}
	for _, child := range n.Children {
		child.detachAssignedNodesLayoutTree()
	}
}
