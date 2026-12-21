package html

// Stubs for the RED commit: FlatTreeTraversal (core/dom/flat_tree_traversal.h
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

func FlatTreeTraversalParent(n *Node) *Node                           { return nil }
func FlatTreeTraversalParentElement(n *Node) *Node                    { return nil }
func FlatTreeTraversalFirstChild(n *Node) *Node                       { return nil }
func FlatTreeTraversalLastChild(n *Node) *Node                        { return nil }
func FlatTreeTraversalHasChildren(n *Node) bool                       { return false }
func FlatTreeTraversalNextSibling(n *Node) *Node                      { return nil }
func FlatTreeTraversalPreviousSibling(n *Node) *Node                  { return nil }
func FlatTreeTraversalNext(n, stayWithin *Node) *Node                 { return nil }
func FlatTreeTraversalNextSkippingChildren(n, stayWithin *Node) *Node { return nil }
func FlatTreeTraversalChildrenOf(n *Node) []*Node                     { return nil }
func FlatTreeTraversalIsDescendantOf(n, other *Node) bool             { return false }
func FlatTreeTraversalContains(container, n *Node) bool               { return false }
