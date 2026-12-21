package html

// RecalcSlotAssignments brings slot assignment up to date with the DOM for
// every shadow root connected to the document, in shadow-including tree
// order (a host's root before the roots inside its shadow tree): the flat
// tree that Node.AssignedSlot, Node.AssignedNodes, FlatTreeTraversal and
// LayoutTreeBuilderTraversal read is then the current one. Run it before a
// style pass, after the last DOM change. Mirrors
// SlotAssignmentEngine::RecalcSlotAssignments (core/dom/
// slot_assignment_engine.cc:43-56 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// which Document::UpdateStyleAndLayoutTreeForThisDocument calls before it
// recalculates style (core/dom/document.cc:2654-2657 @ the same SHA).
//
// No Blink analog for the set of roots: Blink's engine holds the connected
// roots that are dirty (AddShadowRootNeedingRecalc, :15-19 @ the same SHA);
// this recomputes every connected root on each call (see SlotAssignment).
// On a document without a shadow root that is
// one walk of the tree to find none (Document.ShadowRoots);
// BenchmarkRecalcSlotAssignmentsNoShadowRoot measures it.
func (d *Document) RecalcSlotAssignments() {
	for _, root := range d.ShadowRoots() {
		root.GetSlotAssignment().RecalcAssignment()
	}
}
