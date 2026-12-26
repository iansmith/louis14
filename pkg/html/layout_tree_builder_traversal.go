package html

import (
	"slices"
	"strings"
)

// LayoutTreeBuilderTraversal walks the tree boxes are built from: the flat
// tree, with each element's pseudo-elements as its first and last children.
// Mirrors Blink's static class LayoutTreeBuilderTraversal (core/dom/
// layout_tree_builder_traversal.h:39-70 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) as functions with its name for a
// prefix. Like FlatTreeTraversal it reads slot assignment as the latest
// Document.RecalcSlotAssignments left it.
//
// Not ported: LayoutParent, LayoutParentElement and IsLayoutParent (:44,
// :62-65 @ the same SHA) skip display:contents ancestors, which takes a
// computed style, so they live in pkg/css (css.LayoutParentStyle);
// ParentLayoutObject, NextSiblingLayoutObject, NextLayoutSibling,
// FirstLayoutChild and NextInTopLayer take a layout tree (the last is
// LayoutTreeBuilder.topLayerInOrder of pkg/layout); and
// ComparePreorderTreePosition has no caller yet.

// pseudoIDNone stands in elementChildPseudoOrder for an element's ordinary
// children: Blink's kPseudoIdNone.
const pseudoIDNone = ""

// elementChildPseudoOrder lists, in box tree order, what an element's
// children in the layout tree builder's traversal are: the pseudo-elements
// by pseudo id (Node.GetPseudoElement), and pseudoIDNone for its flat tree
// children. Mirrors Node::kElementChildPseudoOrder (core/dom/node.h:321-342
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for the pseudo-elements
// louis14 could hold a node for; the scroll-marker, scroll-button, column,
// checkmark, picker and view-transition entries have none.
var elementChildPseudoOrder = [...]string{"marker", "before", pseudoIDNone, "after"}

// pseudoIDOf returns the pseudo id of a pseudo-element's node ("before" for
// "::before"), and pseudoIDNone for any other node: Blink's
// Node::GetPseudoId.
func pseudoIDOf(n *Node) string {
	if !isPseudoElementNode(n) {
		return pseudoIDNone
	}
	return strings.TrimPrefix(n.TagName, pseudoElementNamePrefix)
}

// LayoutTreeBuilderTraversalParent returns the node whose box n's box goes
// under, display:contents aside: a pseudo-element's originating element, and
// otherwise the flat tree parent. Mirrors LayoutTreeBuilderTraversal::Parent
// (core/dom/layout_tree_builder_traversal.cc:53-63 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func LayoutTreeBuilderTraversalParent(n *Node) *Node {
	if isPseudoElementNode(n) {
		return n.Parent
	}
	return FlatTreeTraversalParent(n)
}

// LayoutTreeBuilderTraversalParentElement mirrors
// LayoutTreeBuilderTraversal::ParentElement (core/dom/
// layout_tree_builder_traversal.h:59-61 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the element whose style n
// inherits from.
func LayoutTreeBuilderTraversalParentElement(n *Node) *Node {
	return LayoutTreeBuilderTraversalParent(n).asElement()
}

// firstChildInPseudoOrder returns the first child parent has among the
// entries of elementChildPseudoOrder walked from index start in direction (1
// forward, -1 backward), or nil: a pseudo-element, or at pseudoIDNone the
// first (forward) or last (backward) flat tree child.
func firstChildInPseudoOrder(parent *Node, start, direction int) *Node {
	for i := start; i >= 0 && i < len(elementChildPseudoOrder); i += direction {
		var child *Node
		switch entry := elementChildPseudoOrder[i]; {
		case entry != pseudoIDNone:
			child = parent.GetPseudoElement(entry)
		case direction > 0:
			child = FlatTreeTraversalFirstChild(parent)
		default:
			child = FlatTreeTraversalLastChild(parent)
		}
		if child != nil {
			return child
		}
	}
	return nil
}

// LayoutTreeBuilderTraversalFirstChild returns n's first child: its first
// pseudo-element in elementChildPseudoOrder, or its first flat tree child
// when no pseudo-element comes before. Mirrors
// LayoutTreeBuilderTraversal::FirstChild (core/dom/
// layout_tree_builder_traversal.cc:355-394 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func LayoutTreeBuilderTraversalFirstChild(n *Node) *Node {
	if len(n.pseudoElements) == 0 {
		return FlatTreeTraversalFirstChild(n)
	}
	return firstChildInPseudoOrder(n, 0, 1)
}

// LayoutTreeBuilderTraversalLastChild mirrors
// LayoutTreeBuilderTraversal::LastChild (core/dom/
// layout_tree_builder_traversal.cc:299-338 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func LayoutTreeBuilderTraversalLastChild(n *Node) *Node {
	if len(n.pseudoElements) == 0 {
		return FlatTreeTraversalLastChild(n)
	}
	return firstChildInPseudoOrder(n, len(elementChildPseudoOrder)-1, -1)
}

// LayoutTreeBuilderTraversalNextSibling mirrors
// LayoutTreeBuilderTraversal::NextSibling (core/dom/
// layout_tree_builder_traversal.cc:109-174 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the next flat tree sibling, and
// past the last one, or for a pseudo-element, whatever follows in the
// parent's elementChildPseudoOrder.
func LayoutTreeBuilderTraversalNextSibling(n *Node) *Node {
	return layoutTreeBuilderTraverseSiblings(n, 1)
}

// LayoutTreeBuilderTraversalPreviousSibling mirrors
// LayoutTreeBuilderTraversal::PreviousSibling (core/dom/
// layout_tree_builder_traversal.cc:232-297 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func LayoutTreeBuilderTraversalPreviousSibling(n *Node) *Node {
	return layoutTreeBuilderTraverseSiblings(n, -1)
}

// layoutTreeBuilderTraverseSiblings is NextSibling (direction 1) and
// PreviousSibling (direction -1), which differ in direction only.
func layoutTreeBuilderTraverseSiblings(n *Node, direction int) *Node {
	pseudoID := pseudoIDOf(n)
	var parent *Node
	if pseudoID != pseudoIDNone {
		parent = n.Parent
	} else {
		if sibling := flatTreeTraverseSiblings(n, direction); sibling != nil {
			return sibling
		}
		parent = FlatTreeTraversalParentElement(n)
	}
	if parent == nil || len(parent.pseudoElements) == 0 {
		return nil
	}
	// A pseudo-element that is not a child in this order has no sibling
	// (Blink: NOTREACHED past the view-transition cases).
	index := slices.Index(elementChildPseudoOrder[:], pseudoID)
	if index < 0 {
		return nil
	}
	return firstChildInPseudoOrder(parent, index+direction, direction)
}

// LayoutTreeBuilderTraversalNext returns the node after n in a pre-order
// walk, or nil when there is none or it would be outside stayWithin; a nil
// stayWithin does not bound the walk. Mirrors
// LayoutTreeBuilderTraversal::Next (core/dom/
// layout_tree_builder_traversal.cc:425-431 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func LayoutTreeBuilderTraversalNext(n, stayWithin *Node) *Node {
	if child := LayoutTreeBuilderTraversalFirstChild(n); child != nil {
		return child
	}
	return LayoutTreeBuilderTraversalNextSkippingChildren(n, stayWithin)
}

// LayoutTreeBuilderTraversalNextSkippingChildren mirrors
// LayoutTreeBuilderTraversal::NextSkippingChildren and NextAncestorSibling
// (core/dom/layout_tree_builder_traversal.cc:396-423 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func LayoutTreeBuilderTraversalNextSkippingChildren(n, stayWithin *Node) *Node {
	for next := n; next != nil; next = LayoutTreeBuilderTraversalParent(next) {
		if next == stayWithin {
			return nil
		}
		if sibling := LayoutTreeBuilderTraversalNextSibling(next); sibling != nil {
			return sibling
		}
	}
	return nil
}

// LayoutTreeBuilderTraversalPrevious returns the node before n in a
// pre-order walk: the last descendant of its previous sibling, or its
// parent; nil for stayWithin itself. Mirrors
// LayoutTreeBuilderTraversal::Previous (core/dom/
// layout_tree_builder_traversal.cc:340-353 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func LayoutTreeBuilderTraversalPrevious(n, stayWithin *Node) *Node {
	if n == stayWithin {
		return nil
	}
	previous := LayoutTreeBuilderTraversalPreviousSibling(n)
	if previous == nil {
		return LayoutTreeBuilderTraversalParent(n)
	}
	for lastChild := LayoutTreeBuilderTraversalLastChild(previous); lastChild != nil; lastChild = LayoutTreeBuilderTraversalLastChild(previous) {
		previous = lastChild
	}
	return previous
}
