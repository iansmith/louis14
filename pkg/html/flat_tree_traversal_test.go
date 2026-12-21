package html

import "testing"

// A shadow root's child has the host as its flat tree parent, the host's
// flat tree children are the shadow root's, and the document element has the
// document for a parent but no parent element (FlatTreeTraversal::
// TraverseParent and TraverseChild, core/dom/flat_tree_traversal.cc:103-122,
// :160-190 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; ParentElement,
// core/dom/flat_tree_traversal.h:226-228 @ the same SHA).
func TestFlatTreeTraversalShadowRootChildren(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><b id=light></b></div>`)
	root := s.attach("host", `<p id=first></p>text<p id=last></p>`)
	s.doc.RecalcSlotAssignments()
	host, first, last := s.node("host"), s.node("first"), s.node("last")
	text := root.RootNode().Children[1]
	shadowChildren := []*Node{first, text, last}

	wantNodes(t, "FlatTreeTraversalChildrenOf(host)", FlatTreeTraversalChildrenOf(host), shadowChildren)
	wantNode(t, "FirstChild(host)", FlatTreeTraversalFirstChild(host), first)
	wantNode(t, "LastChild(host)", FlatTreeTraversalLastChild(host), last)
	for _, n := range shadowChildren {
		wantNode(t, "Parent("+nodeLabel(n)+")", FlatTreeTraversalParent(n), host)
		wantNode(t, "ParentElement("+nodeLabel(n)+")", FlatTreeTraversalParentElement(n), host)
	}
	wantNode(t, "NextSibling(first)", FlatTreeTraversalNextSibling(first), text)
	wantNode(t, "PreviousSibling(last)", FlatTreeTraversalPreviousSibling(last), text)
	wantNode(t, "NextSibling(last)", FlatTreeTraversalNextSibling(last), nil)
	if !FlatTreeTraversalHasChildren(host) || FlatTreeTraversalHasChildren(first) {
		t.Error("HasChildren: want true for the host and false for an empty element")
	}

	html := s.doc.Root.Children[0]
	wantNode(t, "Parent(html)", FlatTreeTraversalParent(html), s.doc.Root)
	wantNode(t, "ParentElement(html)", FlatTreeTraversalParentElement(html), nil)
	wantNode(t, "Parent(document)", FlatTreeTraversalParent(s.doc.Root), nil)
	wantNode(t, "Parent of a detached node", FlatTreeTraversalParent(&Node{Type: ElementNode, TagName: "div"}), nil)
}

// Blink's FlatTreeTraversalTest.childAt (core/dom/flat_tree_traversal_test.cc:
// 103-162 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), for the functions
// ported: the host's flat tree children, each a descendant of the host, and
// the node distributed through a slot nested in the shadow tree.
func TestFlatTreeTraversalChildren(t *testing.T) {
	s := newShadowTestTree(t, `<div id=m0><span slot=#m00 id=m00>m00</span><span slot=#m01 id=m01>m01</span></div>`)
	s.attach("m0", `<a id=s00>s00</a><slot id=slot01 name=#m01></slot><a id=s02>s02</a><a id=s03><slot id=slot00 name=#m00></slot></a><a id=s04>s04</a>`)
	s.doc.RecalcSlotAssignments()
	host := s.node("m0")

	children := FlatTreeTraversalChildrenOf(host)
	wantNodes(t, "the host's flat tree children", children, s.nodes("s00", "slot01", "s02", "s03", "s04"))
	if !FlatTreeTraversalHasChildren(host) {
		t.Error("HasChildren(host) = false")
	}
	for _, child := range children {
		if !FlatTreeTraversalIsDescendantOf(child, host) {
			t.Errorf("IsDescendantOf(%s, host) = false", nodeLabel(child))
		}
	}
	wantNode(t, "FirstChild of the slot named #m01", FlatTreeTraversalFirstChild(s.node("slot01")), s.node("m01"))
	wantNode(t, "the node distributed into s03's slot",
		FlatTreeTraversalFirstChild(FlatTreeTraversalFirstChild(s.node("s03"))), s.node("m00"))

	if FlatTreeTraversalIsDescendantOf(host, host) || !FlatTreeTraversalContains(host, host) {
		t.Error("a node is not its own descendant, and it contains itself")
	}
	if !FlatTreeTraversalIsDescendantOf(s.node("m00").Children[0], host) {
		t.Error("the text of a slotted node is not a flat tree descendant of the host")
	}
	if FlatTreeTraversalIsDescendantOf(host, s.node("m00")) {
		t.Error("the host is a flat tree descendant of its own child")
	}
}

// Blink's FlatTreeTraversalTest.SkippingChildrenFunctions (core/dom/
// flat_tree_traversal_test.cc:396-450 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the NextSkippingChildren half.
func TestFlatTreeTraversalNextSkippingChildren(t *testing.T) {
	s := newShadowTestTree(t, `<div id=m0>m0</div>`+
		`<div id=m1><span slot=#m10 id=m10>m10</span><span slot=#m11 id=m11>m11</span></div>`+
		`<div id=m2>m2</div>`)
	s.attach("m1", `<slot id=slot11 name=#m11></slot><a id=s11>s11</a><a id=s12><b id=s120>s120</b><slot id=slot10 name=#m10></slot></a>`)
	s.doc.RecalcSlotAssignments()

	skip := func(from, to string) {
		t.Helper()
		wantNode(t, "NextSkippingChildren("+from+")", FlatTreeTraversalNextSkippingChildren(s.node(from), nil), s.node(to))
	}
	// Main tree node to main tree node.
	skip("m0", "m1")
	// Distributed node to main tree node.
	skip("m10", "m2")
	// Distributed node to node in shadow tree.
	skip("m11", "s11")
	// Node in shadow tree to the slot of a distributed node.
	skip("s120", "slot10")
	// Node in shadow tree to main tree.
	skip("s12", "m2")
	wantNode(t, "NextSkippingChildren of the last node", FlatTreeTraversalNextSkippingChildren(s.node("m2"), nil), nil)

	// Next stops at stayWithin.
	m1 := s.node("m1")
	wantNode(t, "Next(m10, m1)", FlatTreeTraversalNext(s.node("m10").Children[0], m1), nil)
	wantNode(t, "Next(m10, nil)", FlatTreeTraversalNext(s.node("m10").Children[0], nil), s.node("m2"))
	wantNode(t, "Next(m1, m1)", FlatTreeTraversalNext(m1, m1), s.node("slot11"))
}

// Blink's FlatTreeTraversalTest.nextSiblingNotInDocumentFlatTree
// (core/dom/flat_tree_traversal_test.cc:584-600 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the children of a host whose
// shadow tree has no slot have no flat tree siblings.
func TestFlatTreeTraversalSiblingNotInFlatTree(t *testing.T) {
	s := newShadowTestTree(t, `<div id=m0>m0</div><div id=m1><span id=m10>m10</span><span id=m11>m11</span></div><div id=m2>m2</div>`)
	s.attach("m1", `<content select=#m11></content>`)
	s.doc.RecalcSlotAssignments()

	wantNode(t, "NextSibling(m10)", FlatTreeTraversalNextSibling(s.node("m10")), nil)
	wantNode(t, "PreviousSibling(m10)", FlatTreeTraversalPreviousSibling(s.node("m10")), nil)
}

// Blink's FlatTreeTraversalTest.v1Simple (core/dom/flat_tree_traversal_test.cc:
// 603-638 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlatTreeTraversalV1Simple(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><div id=child1 slot=slot1></div><div id=child2 slot=slot2></div></div>`)
	s.attach("host", `<div id=shadow-child1></div><slot id=slot1 name=slot1></slot><slot id=slot2 name=slot2></slot><div id=shadow-child2></div>`)
	s.doc.RecalcSlotAssignments()

	wantNode(t, "FirstChild(host)", FlatTreeTraversalFirstChild(s.node("host")), s.node("shadow-child1"))
	wantNode(t, "NextSibling(shadow-child1)", FlatTreeTraversalNextSibling(s.node("shadow-child1")), s.node("slot1"))
	wantNode(t, "NextSibling(child1)", FlatTreeTraversalNextSibling(s.node("child1")), nil)
	wantNode(t, "NextSibling(child2)", FlatTreeTraversalNextSibling(s.node("child2")), nil)
	wantNode(t, "NextSibling(slot1)", FlatTreeTraversalNextSibling(s.node("slot1")), s.node("slot2"))
	wantNode(t, "NextSibling(slot2)", FlatTreeTraversalNextSibling(s.node("slot2")), s.node("shadow-child2"))
}

// Blink's FlatTreeTraversalTest.v1FallbackContent and
// v1FallbackContentSkippedInTraversal (core/dom/flat_tree_traversal_test.cc:
// 775-845 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): fallback content is
// the slot's child in the flat tree only while the slot has no assigned
// node.
func TestFlatTreeTraversalFallbackContent(t *testing.T) {
	const shadowHTML = `<div id=before></div><slot id=slot><p id=fallback>fallback content</p></slot><div id=after></div>`
	for _, tc := range []struct {
		name, mainHTML string
		assigned       bool
	}{
		{"v1FallbackContent", `<div id=d1></div>`, false},
		{"v1FallbackContentSkippedInTraversal", `<div id=d1><span id=span></span></div>`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newShadowTestTree(t, tc.mainHTML)
			s.attach("d1", shadowHTML)
			s.doc.RecalcSlotAssignments()
			d1, before, after, slot, fallback := s.node("d1"), s.node("before"), s.node("after"), s.node("slot"), s.node("fallback")

			wantNode(t, "FirstChild(d1)", FlatTreeTraversalFirstChild(d1), before)
			wantNode(t, "LastChild(d1)", FlatTreeTraversalLastChild(d1), after)
			wantNode(t, "Parent(slot)", FlatTreeTraversalParent(slot), d1)
			wantNode(t, "NextSibling(before)", FlatTreeTraversalNextSibling(before), slot)
			wantNode(t, "NextSibling(slot)", FlatTreeTraversalNextSibling(slot), after)
			wantNode(t, "NextSibling(after)", FlatTreeTraversalNextSibling(after), nil)
			wantNode(t, "PreviousSibling(after)", FlatTreeTraversalPreviousSibling(after), slot)
			wantNode(t, "PreviousSibling(slot)", FlatTreeTraversalPreviousSibling(slot), before)
			wantNode(t, "PreviousSibling(before)", FlatTreeTraversalPreviousSibling(before), nil)
			wantNode(t, "NextSibling(fallback)", FlatTreeTraversalNextSibling(fallback), nil)
			wantNode(t, "PreviousSibling(fallback)", FlatTreeTraversalPreviousSibling(fallback), nil)
			if tc.assigned {
				wantNode(t, "Parent(span)", FlatTreeTraversalParent(s.node("span")), slot)
				wantNode(t, "Parent of the skipped fallback", FlatTreeTraversalParent(fallback), nil)
				wantNode(t, "LastChild(slot)", FlatTreeTraversalLastChild(slot), s.node("span"))
			} else {
				wantNode(t, "Parent(fallback)", FlatTreeTraversalParent(fallback), slot)
				wantNode(t, "LastChild(slot)", FlatTreeTraversalLastChild(slot), fallback)
			}
		})
	}
}

// Blink's FlatTreeTraversalTest.v1AllFallbackContent (core/dom/
// flat_tree_traversal_test.cc:847-887 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlatTreeTraversalAllFallbackContent(t *testing.T) {
	s := newShadowTestTree(t, `<div id=d1></div>`)
	s.attach("d1", `<slot id=a name=a><p id=x>fallback content X</p></slot>`+
		`<slot id=b name=b><p id=y>fallback content Y</p></slot>`+
		`<slot id=c name=c><p id=z>fallback content Z</p></slot>`)
	s.doc.RecalcSlotAssignments()

	wantNode(t, "FirstChild(d1)", FlatTreeTraversalFirstChild(s.node("d1")), s.node("a"))
	wantNode(t, "LastChild(d1)", FlatTreeTraversalLastChild(s.node("d1")), s.node("c"))
	for slot, fallback := range map[string]string{"a": "x", "b": "y", "c": "z"} {
		wantNode(t, "FirstChild("+slot+")", FlatTreeTraversalFirstChild(s.node(slot)), s.node(fallback))
		wantNode(t, "Parent("+fallback+")", FlatTreeTraversalParent(s.node(fallback)), s.node(slot))
		wantNode(t, "NextSibling("+fallback+")", FlatTreeTraversalNextSibling(s.node(fallback)), nil)
		wantNode(t, "PreviousSibling("+fallback+")", FlatTreeTraversalPreviousSibling(s.node(fallback)), nil)
	}
	wantNode(t, "Parent(a)", FlatTreeTraversalParent(s.node("a")), s.node("d1"))
}

// A slotted node that is itself a shadow host: its flat tree parent is the
// slot, its flat tree children are its own shadow tree's, and its own
// children are assigned by its own root.
func TestFlatTreeTraversalNestedHosts(t *testing.T) {
	s := newShadowTestTree(t, `<div id=outer><div id=inner><b id=deep></b><i id=unslotted slot=none></i></div></div>`)
	s.attach("outer", `<p id=wrap><slot id=outer-slot></slot></p>`)
	s.attach("inner", `<span id=inner-shadow><slot id=inner-slot></slot></span>`)
	s.doc.RecalcSlotAssignments()
	outer, inner, deep := s.node("outer"), s.node("inner"), s.node("deep")

	wantNode(t, "Parent(inner)", FlatTreeTraversalParent(inner), s.node("outer-slot"))
	wantNodes(t, "ChildrenOf(inner)", FlatTreeTraversalChildrenOf(inner), s.nodes("inner-shadow"))
	wantNode(t, "Parent(deep)", FlatTreeTraversalParent(deep), s.node("inner-slot"))
	wantNode(t, "Parent of the nested host's unslotted child", FlatTreeTraversalParent(s.node("unslotted")), nil)

	var ancestors []*Node
	for n := FlatTreeTraversalParentElement(deep); n != nil; n = FlatTreeTraversalParentElement(n) {
		ancestors = append(ancestors, n)
		if n == outer {
			break
		}
	}
	wantNodes(t, "the flat tree ancestors of the deepest node", ancestors,
		s.nodes("inner-slot", "inner-shadow", "inner", "outer-slot", "wrap", "outer"))

	wantNodes(t, "the outer host's flat tree descendants", descendantsOf(outer, FlatTreeTraversalNext),
		s.nodes("wrap", "outer-slot", "inner", "inner-shadow", "inner-slot", "deep"))
}

// A pseudo-element's flat tree parent is its originating element, even when
// that is a shadow host, for both of louis14's pseudo-element nodes: the
// PseudoElementNode of Node.EnsurePseudoElement and the layout tree
// builder's element node named "::before" (FlatTreeTraversal::TraverseParent,
// core/dom/flat_tree_traversal.cc:166-167 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlatTreeTraversalPseudoElementParent(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><b id=light></b></div>`)
	s.attach("host", `<p id=in-shadow></p>`)
	s.doc.RecalcSlotAssignments()
	host := s.node("host")

	before := host.EnsurePseudoElement("before")
	wantNode(t, "Parent of the host's ::before", FlatTreeTraversalParent(before), host)
	synthetic := &Node{Type: ElementNode, TagName: "::after", Parent: host}
	wantNode(t, "Parent of the layout tree builder's ::after node", FlatTreeTraversalParent(synthetic), host)
	wantNode(t, "ParentElement of the host's ::before", FlatTreeTraversalParentElement(before), host)
}

// Blink's FlatTreeTraversalTest.v1SlotInDocumentTree (core/dom/
// flat_tree_traversal_test.cc:750-773 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a slot outside a shadow tree is
// an ordinary element with ordinary children, and it has no assigned nodes.
func TestSlotInDocumentTreeIsInert(t *testing.T) {
	s := newShadowTestTree(t, `<div id=parent><slot id=slot><div id=child1></div><div id=child2></div></slot></div>`)
	s.doc.RecalcSlotAssignments()
	parent, slot, child1, child2 := s.node("parent"), s.node("slot"), s.node("child1"), s.node("child2")

	wantNode(t, "FirstChild(parent)", FlatTreeTraversalFirstChild(parent), slot)
	wantNode(t, "FirstChild(slot)", FlatTreeTraversalFirstChild(slot), child1)
	wantNode(t, "NextSibling(child1)", FlatTreeTraversalNextSibling(child1), child2)
	wantNode(t, "NextSibling(child2)", FlatTreeTraversalNextSibling(child2), nil)
	wantNode(t, "Parent(child1)", FlatTreeTraversalParent(child1), slot)
	wantNode(t, "Parent(child2)", FlatTreeTraversalParent(child2), slot)
	wantNode(t, "Parent(slot)", FlatTreeTraversalParent(slot), parent)
	wantNodes(t, "AssignedNodes()", slot.AssignedNodes(), nil)
	wantNodes(t, "FlattenedAssignedNodes()", slot.FlattenedAssignedNodes(), nil)
}

// Blink's FlatTreeTraversalTest.v1Redistribution (core/dom/
// flat_tree_traversal_test.cc:640-748 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a slot that is itself a child
// of a nested host is assigned to that host's slot, carrying its own
// assigned nodes with it. The flat tree is
//
//	d1
//	└── d1-1
//	    ├── d1-1-1
//	    ├── slot name=d1-1-s1
//	    │   ├── slot name=d1-s1 slot=d1-1-s1
//	    │   │   └── d2 slot=d1-s1
//	    │   └── d1-4 slot=d1-1-s1
//	    ├── slot name=d1-1-s2
//	    └── d1-1-2
func TestSlotRedistribution(t *testing.T) {
	s := newShadowTestTree(t, `<div id=d1>`+
		`<div id=d2 slot=d1-s1></div>`+
		`<div id=d3 slot=d1-s2></div>`+
		`<div id=d4 slot=nonexistent></div>`+
		`<div id=d5></div>`+
		`</div>`+
		`<div id=d6></div>`)
	s.attach("d1", `<div id=d1-1>`+
		`<div id=d1-2></div>`+
		`<slot id=d1-s0></slot>`+
		`<slot id=d1-s1 name=d1-s1 slot=d1-1-s1></slot>`+
		`<slot id=d1-s2 name=d1-s2></slot>`+
		`<div id=d1-3></div>`+
		`<div id=d1-4 slot=d1-1-s1></div>`+
		`</div>`)
	s.attach("d1-1", `<div id=d1-1-1></div>`+
		`<slot id=d1-1-s1 name=d1-1-s1></slot>`+
		`<slot id=d1-1-s2 name=d1-1-s2></slot>`+
		`<div id=d1-1-2></div>`)
	s.doc.RecalcSlotAssignments()

	next := func(from, to string) {
		t.Helper()
		wantNode(t, "Next("+from+")", FlatTreeTraversalNext(s.node(from), nil), s.node(to))
	}
	next("d1", "d1-1")
	next("d1-1", "d1-1-1")
	next("d1-1-1", "d1-1-s1")
	next("d1-1-s1", "d1-s1")
	next("d1-s1", "d2")
	next("d2", "d1-4")
	next("d1-4", "d1-1-s2")
	next("d1-1-s2", "d1-1-2")
	next("d1-1-2", "d6")

	parent := func(of string, want *Node) {
		t.Helper()
		wantNode(t, "Parent("+of+")", FlatTreeTraversalParent(s.node(of)), want)
	}
	parent("d1-1-1", s.node("d1-1"))
	parent("d1-1-2", s.node("d1-1"))
	parent("d2", s.node("d1-s1"))
	parent("d1-4", s.node("d1-1-s1"))
	parent("d3", s.node("d1-s2"))
	parent("d4", nil)
	// d5 is assigned to the default slot d1-s0, which the nested host has no
	// slot for, and d1-s2 likewise: neither slot is in the flat tree.
	parent("d5", s.node("d1-s0"))
	parent("d1-s0", nil)
	parent("d1-s2", nil)

	wantNodes(t, "FlattenedAssignedNodes() of the nested host's slot",
		s.node("d1-1-s1").FlattenedAssignedNodes(), s.nodes("d2", "d1-4"))
	wantNodes(t, "AssignedNodes() of the nested host's slot",
		s.node("d1-1-s1").AssignedNodes(), s.nodes("d1-s1", "d1-4"))
}
