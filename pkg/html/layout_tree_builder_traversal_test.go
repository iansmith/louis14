package html

import "testing"

// Blink's LayoutTreeBuilderTraversalTest.emptySubTree (core/dom/
// layout_tree_builder_traversal_test.cc:28-38 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestLayoutTreeBuilderTraversalEmptySubTree(t *testing.T) {
	s := newShadowTestTree(t, `<div id=top></div>`)
	top := s.node("top")

	wantNode(t, "FirstChild(top)", LayoutTreeBuilderTraversalFirstChild(top), nil)
	wantNode(t, "LastChild(top)", LayoutTreeBuilderTraversalLastChild(top), nil)
	wantNode(t, "NextSibling(top)", LayoutTreeBuilderTraversalNextSibling(top), nil)
	wantNode(t, "PreviousSibling(top)", LayoutTreeBuilderTraversalPreviousSibling(top), nil)
	wantNode(t, "Parent(top)", LayoutTreeBuilderTraversalParent(top), bodyOf(s.doc))
}

// Blink's LayoutTreeBuilderTraversalTest.pseudos (core/dom/
// layout_tree_builder_traversal_test.cc:40-64 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with a child between ::before
// and ::after: an element's pseudo-elements are its first and last children
// in Node::kElementChildPseudoOrder (core/dom/node.h:321-342 @ the same SHA).
func TestLayoutTreeBuilderTraversalPseudos(t *testing.T) {
	s := newShadowTestTree(t, `<div id=top><b id=child></b></div><p id=after-top></p>`)
	top, child := s.node("top"), s.node("child")
	marker := top.EnsurePseudoElement("marker")
	before := top.EnsurePseudoElement("before")
	after := top.EnsurePseudoElement("after")

	wantNode(t, "Next(top)", LayoutTreeBuilderTraversalNext(top, nil), marker)
	wantNode(t, "FirstChild(top)", LayoutTreeBuilderTraversalFirstChild(top), marker)
	wantNode(t, "LastChild(top)", LayoutTreeBuilderTraversalLastChild(top), after)
	wantNode(t, "NextSibling(marker)", LayoutTreeBuilderTraversalNextSibling(marker), before)
	wantNode(t, "NextSibling(before)", LayoutTreeBuilderTraversalNextSibling(before), child)
	wantNode(t, "NextSibling(child)", LayoutTreeBuilderTraversalNextSibling(child), after)
	wantNode(t, "NextSibling(after)", LayoutTreeBuilderTraversalNextSibling(after), nil)
	wantNode(t, "PreviousSibling(after)", LayoutTreeBuilderTraversalPreviousSibling(after), child)
	wantNode(t, "PreviousSibling(child)", LayoutTreeBuilderTraversalPreviousSibling(child), before)
	wantNode(t, "PreviousSibling(before)", LayoutTreeBuilderTraversalPreviousSibling(before), marker)
	wantNode(t, "PreviousSibling(marker)", LayoutTreeBuilderTraversalPreviousSibling(marker), nil)
	for _, pseudo := range []*Node{marker, before, after} {
		wantNode(t, "Parent("+pseudo.TagName+")", LayoutTreeBuilderTraversalParent(pseudo), top)
		wantNode(t, "ParentElement("+pseudo.TagName+")", LayoutTreeBuilderTraversalParentElement(pseudo), top)
	}

	afterTop := s.node("after-top")
	wantNode(t, "Next(after)", LayoutTreeBuilderTraversalNext(after, nil), afterTop)
	wantNode(t, "Next(after, top)", LayoutTreeBuilderTraversalNext(after, top), nil)
	wantNode(t, "NextSkippingChildren(top)", LayoutTreeBuilderTraversalNextSkippingChildren(top, nil), afterTop)
	wantNode(t, "NextSkippingChildren(top, top)", LayoutTreeBuilderTraversalNextSkippingChildren(top, top), nil)
	wantNode(t, "Previous(after-top)", LayoutTreeBuilderTraversalPrevious(afterTop, nil), after)
	wantNode(t, "Previous(marker)", LayoutTreeBuilderTraversalPrevious(marker, nil), top)
	wantNode(t, "Previous(top, top)", LayoutTreeBuilderTraversalPrevious(top, top), nil)

	// Without ::before the first child comes after ::marker, and without
	// children ::after follows ::before.
	top.ClearPseudoElement("before")
	wantNode(t, "NextSibling(marker) without ::before", LayoutTreeBuilderTraversalNextSibling(marker), child)
	wantNode(t, "PreviousSibling(child) without ::before", LayoutTreeBuilderTraversalPreviousSibling(child), marker)
	top.RemoveChild(child)
	wantNode(t, "NextSibling(marker) without children", LayoutTreeBuilderTraversalNextSibling(marker), top.GetPseudoElement("after"))
}

// The layout tree builder's traversal is the flat tree's between the
// pseudo-elements: a host's ::before is followed by the shadow tree, a
// slotted node's parent is its slot, and a node outside the flat tree has no
// parent (LayoutTreeBuilderTraversal::Parent and NextSibling,
// core/dom/layout_tree_builder_traversal.cc:53-63, :109-174 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestLayoutTreeBuilderTraversalOverFlatTree(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><b id=slotted></b><i id=unslotted slot=none></i></div>`)
	s.attach("host", `<p id=in-shadow></p><slot id=slot></slot>`)
	s.doc.RecalcSlotAssignments()
	host, slotted, slot, inShadow := s.node("host"), s.node("slotted"), s.node("slot"), s.node("in-shadow")
	before := host.EnsurePseudoElement("before")
	after := host.EnsurePseudoElement("after")
	slottedAfter := slotted.EnsurePseudoElement("after")

	wantNodes(t, "the host's layout tree builder descendants", descendantsOf(host, LayoutTreeBuilderTraversalNext),
		[]*Node{before, inShadow, slot, slotted, slottedAfter, after})

	wantNode(t, "Parent(slotted)", LayoutTreeBuilderTraversalParent(slotted), slot)
	wantNode(t, "Parent(in-shadow)", LayoutTreeBuilderTraversalParent(inShadow), host)
	wantNode(t, "Parent(unslotted)", LayoutTreeBuilderTraversalParent(s.node("unslotted")), nil)
	wantNode(t, "ParentElement(slotted's ::after)", LayoutTreeBuilderTraversalParentElement(slottedAfter), slotted)
	wantNode(t, "PreviousSibling(in-shadow)", LayoutTreeBuilderTraversalPreviousSibling(inShadow), before)
	wantNode(t, "NextSibling(slot)", LayoutTreeBuilderTraversalNextSibling(slot), after)
	wantNode(t, "LastChild(slot)", LayoutTreeBuilderTraversalLastChild(slot), slotted)
	wantNode(t, "Previous(after)", LayoutTreeBuilderTraversalPrevious(after, host), slottedAfter)
	wantNode(t, "NextSibling(unslotted)", LayoutTreeBuilderTraversalNextSibling(s.node("unslotted")), nil)

	html := s.doc.Root.Children[0]
	wantNode(t, "ParentElement(html)", LayoutTreeBuilderTraversalParentElement(html), nil)
}
