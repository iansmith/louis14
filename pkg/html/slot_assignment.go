package html

// SlotAssignment assigns a shadow host's children to the slots of its
// shadow tree. Mirrors Blink's SlotAssignment (core/dom/slot_assignment.h:
// 20-76 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which ShadowRoot owns.
//
// No Blink analog for what is missing: Blink keeps the slot list, a name map
// and a dirty flag up to date from DOM mutation hooks (DidAddSlot,
// DidRemoveSlot, DidRenameSlot, DidChangeHostChildSlotName, :39-43 @ the
// same SHA, and Node::CheckSlotChange, core/dom/node.cc:3677-3719 @ the same
// SHA), which also decide when slotchange fires. html.Node has no mutation
// hooks, so Slots and FindSlotByName read the shadow tree on each call and
// RecalcAssignment recomputes whenever it is called.
type SlotAssignment struct {
	owner *ShadowRoot
}

// Slots returns the <slot> elements of the shadow tree in tree order; the
// slots of a nested shadow tree are that tree's. Mirrors
// SlotAssignment::Slots and CollectSlots (core/dom/slot_assignment.cc:
// 366-370, :394-405 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *SlotAssignment) Slots() []*Node {
	return collectSlots(a.owner.rootNode, nil)
}

func collectSlots(n *Node, slots []*Node) []*Node {
	for _, child := range n.Children {
		if child.IsHTMLSlotElement() {
			slots = append(slots, child)
		}
		slots = collectSlots(child, slots)
	}
	return slots
}

// FindSlot returns the slot node would be assigned to as the shadow tree is
// now, or nil. Mirrors SlotAssignment::FindSlot
// (core/dom/slot_assignment.cc:372-378 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In a root with manual slot
// assignment a node goes to the slot that slot.assign() named
// (FindSlotInManualSlotting, :385-392 @ the same SHA), an API louis14 does
// not have, so it goes nowhere.
func (a *SlotAssignment) FindSlot(node *Node) *Node {
	if !node.IsSlotable() || a.owner.IsManualSlotting() {
		return nil
	}
	return a.FindSlotByName(node.SlotName())
}

// FindSlotByName returns the first slot of the shadow tree, in tree order,
// whose name is slotName, or nil. Mirrors SlotAssignment::FindSlotByName
// (core/dom/slot_assignment.cc:380-383 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) by the scan
// TreeOrderedMap::GetSlotByName makes when it has no cached element
// (core/dom/tree_ordered_map.cc:128-137, :194-199 @ the same SHA).
func (a *SlotAssignment) FindSlotByName(slotName string) *Node {
	return firstSlotNamed(a.Slots(), slotName)
}

// FindHostChildBySlotName reports whether a slottable child of the host asks
// for the slot named slotName. Mirrors SlotAssignment::
// FindHostChildBySlotName (core/dom/slot_assignment.cc:182-192 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *SlotAssignment) FindHostChildBySlotName(slotName string) bool {
	for _, child := range a.owner.host.Children {
		if child.IsSlotable() && child.SlotName() == slotName {
			return true
		}
	}
	return false
}

// RecalcAssignment assigns the host's children to the shadow tree's slots:
// each slottable child, in the host's child order, goes to the first slot in
// tree order whose name is the child's slot name, and a child no slot takes
// leaves the flat tree. Each slot then records its assigned nodes' flat tree
// data and its flat tree children. Mirrors SlotAssignment::RecalcAssignment
// (core/dom/slot_assignment.cc:232-364 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): its steps at :266-268, the
// named-mode branch :306-325, and :333-345.
//
// Not ported: the manual-mode branch (:270-305 @ the same SHA) assigns the
// nodes slot.assign() named and UA manual slotting (:261-263) asks the host,
// neither of which louis14 has; a manual root assigns nothing, so every
// child leaves the flat tree, as that branch leaves a child no slot was
// given. The accessibility cache (:251-256), display locks (:342-344) and
// dir=auto on slots (:359-363) have no counterpart here.
//
// No Blink analog: Blink returns at once unless the root is dirty
// (:233-234); here every call recomputes (see SlotAssignment).
// Document.RecalcSlotAssignments calls it for each connected root before a
// style pass, and a reader of one root's assignment between passes calls it
// on that root.
func (a *SlotAssignment) RecalcAssignment() {
	slots := a.Slots()
	for _, slot := range slots {
		slot.willRecalcAssignedNodes()
	}

	named := a.owner.IsNamedSlotting()
	for _, child := range a.owner.host.Children {
		if !child.IsSlotable() {
			continue
		}
		var slot *Node
		if named {
			slot = firstSlotNamed(slots, child.SlotName())
		}
		if slot != nil {
			slot.appendAssignedNode(child)
		} else {
			child.clearFlatTreeNodeData()
			child.RemovedFromFlatTree()
		}
	}

	for _, slot := range slots {
		slot.didRecalcAssignedNodes()
	}
}

// firstSlotNamed returns the first of slots, which are in tree order, whose
// name is slotName, or nil.
func firstSlotNamed(slots []*Node, slotName string) *Node {
	for _, slot := range slots {
		if slot.SlotGetName() == slotName {
			return slot
		}
	}
	return nil
}
