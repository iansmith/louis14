package html

import (
	"slices"
	"strings"
)

// FlatTreeTraversal walks the flat tree: the tree style and layout see, in
// which a shadow host's children are its shadow root's, a slot's children
// are the nodes assigned to it (or its own, as fallback content, when it has
// none), and a host's child that no slot takes is not in the tree at all.
// Mirrors Blink's static class FlatTreeTraversal (core/dom/
// flat_tree_traversal.h:51-217 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// as functions with its name for a prefix. No function takes a shadow root's
// node: a shadow root is not in the flat tree (AssertPrecondition, :179-184
// @ the same SHA).
//
// Slot assignment is read as the latest Document.RecalcSlotAssignments left
// it. Blink's traversal recalculates a dirty root where it meets one
// (HTMLSlotElement::AssignedNodes, Node::AssignedSlot and
// TraverseSiblingsForHostChild, core/dom/flat_tree_traversal.cc:142 @ the
// same SHA); these functions never recalculate (see SlotAssignment).
//
// Not ported, having no caller yet: Previous, PreviousPostOrder,
// PreviousAbsoluteSibling, ChildAt, Index, CountChildren, CommonAncestor,
// LastWithin, InclusiveParentElement and ContainsIncludingPseudoElement
// (core/dom/flat_tree_traversal.h:66-160 @ the same SHA).

// isPseudoElementNode reports whether n is a pseudo-element's node: a
// PseudoElementNode (Node.EnsurePseudoElement), or the element node the
// layout tree builder makes for a generated box, whose tag name is the
// pseudo-element's selector ("::before"). Neither is among its Parent's
// Children; the Parent is the originating element, or for the layout tree
// builder's scroll-marker-group and scroll-button nodes that element's
// parent.
func isPseudoElementNode(n *Node) bool {
	return n.Type == PseudoElementNode ||
		n.Type == ElementNode && strings.HasPrefix(n.TagName, pseudoElementNamePrefix)
}

// asElement returns n when it is an element and nil otherwise: Blink's
// DynamicTo<Element>. louis14's document node is typed as an element and is
// not one.
func (n *Node) asElement() *Node {
	if n == nil || n.Type != ElementNode || n.isDocumentNode() {
		return nil
	}
	return n
}

// FlatTreeTraversalChildrenOf returns n's children in the flat tree: a
// slot's assigned nodes, or its own children when it has none; a shadow
// host's shadow root's children; any other node's children. The slice is the
// tree's own, so the caller must not modify it. Mirrors
// FlatTreeTraversal::ChildrenOf (core/dom/flat_tree_traversal.h:369-373 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) over TraverseChild and
// TraverseSiblings (core/dom/flat_tree_traversal.cc:103-158 @ the same SHA).
func FlatTreeTraversalChildrenOf(n *Node) []*Node {
	if assigned := n.AssignedNodes(); len(assigned) > 0 {
		return assigned
	}
	// A slot that supports assignment shows its own children even if it
	// hosts a shadow root (TraverseChild tests the slot first).
	if root := n.GetShadowRoot(); root != nil && !n.SupportsAssignment() {
		return root.rootNode.Children
	}
	return n.Children
}

// FlatTreeTraversalFirstChild mirrors FlatTreeTraversal::FirstChild
// (core/dom/flat_tree_traversal.h:323-328 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func FlatTreeTraversalFirstChild(n *Node) *Node {
	if children := FlatTreeTraversalChildrenOf(n); len(children) > 0 {
		return children[0]
	}
	return nil
}

// FlatTreeTraversalLastChild mirrors FlatTreeTraversal::LastChild
// (core/dom/flat_tree_traversal.h:330-335 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func FlatTreeTraversalLastChild(n *Node) *Node {
	if children := FlatTreeTraversalChildrenOf(n); len(children) > 0 {
		return children[len(children)-1]
	}
	return nil
}

// FlatTreeTraversalHasChildren mirrors FlatTreeTraversal::HasChildren
// (core/dom/flat_tree_traversal.h:337-339 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func FlatTreeTraversalHasChildren(n *Node) bool {
	return len(FlatTreeTraversalChildrenOf(n)) > 0
}

// FlatTreeTraversalParent returns n's parent in the flat tree: the slot a
// shadow host's child is assigned to, the host for a shadow root's child,
// and otherwise the parent; nil for a host's child that no slot takes and
// for fallback content of a slot that has assigned nodes. Mirrors
// FlatTreeTraversal::Parent and TraverseParent (core/dom/
// flat_tree_traversal.h:219-224, core/dom/flat_tree_traversal.cc:160-190 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func FlatTreeTraversalParent(n *Node) *Node {
	if isPseudoElementNode(n) {
		return n.ParentOrShadowHostNode()
	}
	parent := n.Parent
	if parent == nil {
		return nil
	}
	if parent.GetShadowRoot() != nil {
		return n.AssignedSlot()
	}
	// Fallback content of a slot that has assigned nodes is not shown.
	if len(parent.AssignedNodes()) > 0 {
		return nil
	}
	if root := parent.AsShadowRoot(); root != nil {
		return root.host
	}
	return parent
}

// FlatTreeTraversalParentElement mirrors FlatTreeTraversal::ParentElement
// (core/dom/flat_tree_traversal.h:226-228 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the flat tree parent, unless it
// is the document.
func FlatTreeTraversalParentElement(n *Node) *Node {
	return FlatTreeTraversalParent(n).asElement()
}

// FlatTreeTraversalNextSibling mirrors FlatTreeTraversal::NextSibling
// (core/dom/flat_tree_traversal.h:230-235 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func FlatTreeTraversalNextSibling(n *Node) *Node { return flatTreeTraverseSiblings(n, 1) }

// FlatTreeTraversalPreviousSibling mirrors FlatTreeTraversal::
// PreviousSibling (core/dom/flat_tree_traversal.h:237-242 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func FlatTreeTraversalPreviousSibling(n *Node) *Node { return flatTreeTraverseSiblings(n, -1) }

// flatTreeTraverseSiblings returns n's next (direction 1) or previous
// (direction -1) sibling in the flat tree. A shadow host's child has its
// neighbors among its slot's assigned nodes, and none when it is not
// assigned; any other node has its siblings in the DOM. Mirrors
// FlatTreeTraversal::TraverseSiblings and TraverseSiblingsForHostChild
// (core/dom/flat_tree_traversal.cc:124-158 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// html.Node has no sibling pointers, so the DOM sibling is found by n's
// index among its parent's children; a pseudo-element, which is not among
// them, has none. That makes a sibling step linear in the number of
// siblings, where Blink's is constant: walk a whole subtree with
// FlatTreeTraversalChildrenOf.
func flatTreeTraverseSiblings(n *Node, direction int) *Node {
	if n.IsChildOfShadowHost() {
		if n.AssignedSlot() == nil {
			return nil
		}
		if direction > 0 {
			return n.flatTreeNodeData.nextInAssignedNodes
		}
		return n.flatTreeNodeData.previousInAssignedNodes
	}
	if n.Parent == nil {
		return nil
	}
	siblings := n.Parent.Children
	index := slices.Index(siblings, n)
	if index < 0 || index+direction < 0 || index+direction >= len(siblings) {
		return nil
	}
	return siblings[index+direction]
}

// FlatTreeTraversalNext returns the node after n in a pre-order walk of the
// flat tree, or nil when there is none or when it would be outside
// stayWithin; a nil stayWithin does not bound the walk. Mirrors
// FlatTreeTraversal::Next with and without stay_within (core/dom/
// flat_tree_traversal.h:244-282 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func FlatTreeTraversalNext(n, stayWithin *Node) *Node {
	if next := FlatTreeTraversalFirstChild(n); next != nil {
		return next
	}
	return FlatTreeTraversalNextSkippingChildren(n, stayWithin)
}

// FlatTreeTraversalNextSkippingChildren is FlatTreeTraversalNext without n's
// descendants: n's next sibling, or the next sibling of its nearest ancestor
// that has one. Mirrors FlatTreeTraversal::NextSkippingChildren with and
// without stay_within (core/dom/flat_tree_traversal.h:259-294,
// core/dom/flat_tree_traversal.cc:201-205 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func FlatTreeTraversalNextSkippingChildren(n, stayWithin *Node) *Node {
	for next := n; next != nil; next = FlatTreeTraversalParent(next) {
		if next == stayWithin {
			return nil
		}
		if sibling := FlatTreeTraversalNextSibling(next); sibling != nil {
			return sibling
		}
	}
	return nil
}

// FlatTreeTraversalIsDescendantOf reports whether other is a flat tree
// ancestor of n; a node is not its own descendant. Mirrors
// FlatTreeTraversal::IsDescendantOf (core/dom/flat_tree_traversal.cc:262-273
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without its early return for
// two nodes of which one is connected: html.Node has no pointer to its
// document, and the walk gives the same answer.
func FlatTreeTraversalIsDescendantOf(n, other *Node) bool {
	if !FlatTreeTraversalHasChildren(other) {
		return false
	}
	for parent := FlatTreeTraversalParent(n); parent != nil; parent = FlatTreeTraversalParent(parent) {
		if parent == other {
			return true
		}
	}
	return false
}

// FlatTreeTraversalContains mirrors FlatTreeTraversal::Contains
// (core/dom/flat_tree_traversal.h:137-141 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func FlatTreeTraversalContains(container, n *Node) bool {
	return container == n || FlatTreeTraversalIsDescendantOf(n, container)
}
