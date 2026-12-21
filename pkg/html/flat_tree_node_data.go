package html

// Stubs for the RED commit: FlatTreeNodeData (core/dom/flat_tree_node_data.h
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and the Node members that read
// it.

func (n *Node) IsSlotable() bool     { return false }
func (n *Node) SlotName() string     { return "" }
func (n *Node) AssignedSlot() *Node  { return nil }
func (n *Node) RemovedFromFlatTree() {}
