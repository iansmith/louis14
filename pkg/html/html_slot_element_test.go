package html

import "testing"

// A slot is an HTML <slot> element, and it takes part in slot assignment
// only inside a shadow tree (HTMLSlotElement::SupportsAssignment,
// core/html/html_slot_element.h:110 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Text and elements are
// slottable (Node::IsSlotable, core/dom/node.h:551 @ the same SHA); a text
// node's slot name is empty (Node::SlotName, core/dom/node.cc:2099-2107 @
// the same SHA).
func TestHTMLSlotElementPredicates(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host>text<b id=b slot=named></b></div><slot id=light name=n></slot><svg><slot id=svg-slot></slot></svg>`)
	root := s.attach("host", `<slot id=shadow name=n></slot><p id=p></p>`)
	host, light, shadow, svgSlot := s.node("host"), s.node("light"), s.node("shadow"), s.node("svg-slot")

	for _, tc := range []struct {
		n                            *Node
		isSlot, supportsAssignment   bool
		isSlotable                   bool
		slotGetName, slotName, label string
	}{
		{n: light, isSlot: true, isSlotable: true, slotGetName: "n", label: "a slot in the document tree"},
		{n: shadow, isSlot: true, supportsAssignment: true, isSlotable: true, slotGetName: "n", label: "a slot in a shadow tree"},
		{n: svgSlot, isSlotable: true, label: "an SVG element named slot"},
		{n: s.node("p"), isSlotable: true, label: "another element"},
		{n: s.node("b"), isSlotable: true, slotName: "named", label: "an element with a slot attribute"},
		{n: host.Children[0], isSlotable: true, label: "a text node"},
		{n: root.RootNode(), label: "a shadow root"},
		{n: &Node{Type: DocumentFragmentNode}, label: "a document fragment"},
	} {
		if got := tc.n.IsHTMLSlotElement(); got != tc.isSlot {
			t.Errorf("%s: IsHTMLSlotElement() = %v, want %v", tc.label, got, tc.isSlot)
		}
		if got := tc.n.SupportsAssignment(); got != tc.supportsAssignment {
			t.Errorf("%s: SupportsAssignment() = %v, want %v", tc.label, got, tc.supportsAssignment)
		}
		if got := tc.n.IsSlotable(); got != tc.isSlotable {
			t.Errorf("%s: IsSlotable() = %v, want %v", tc.label, got, tc.isSlotable)
		}
		if got := tc.n.SlotGetName(); got != tc.slotGetName {
			t.Errorf("%s: SlotGetName() = %q, want %q", tc.label, got, tc.slotGetName)
		}
		if got := tc.n.SlotName(); got != tc.slotName {
			t.Errorf("%s: SlotName() = %q, want %q", tc.label, got, tc.slotName)
		}
	}
}

// A slot with no assigned node shows its children, its fallback content, and
// stops showing them when a node is assigned: they leave the flat tree, and
// what style resolution stored on them goes (HTMLSlotElement::
// RecalcFlatTreeChildren, core/html/html_slot_element.cc:372-396 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's
// HTMLSlotElementInDocumentTest.SlotableFallback (core/html/
// html_slot_element_test.cc:179-195 @ the same SHA) is the first half.
func TestSlotFallback(t *testing.T) {
	d := newModelDocument()
	root := attachOpenShadow(t, d.Document, d.div)
	slot := appendElement(root.RootNode(), "slot", "slot")
	fallback := appendElement(slot, "span", "fallback")
	slot.AppendText("text")
	text := slot.Children[1]
	d.RecalcSlotAssignments()

	wantNodes(t, "AssignedNodes() with nothing to assign", slot.AssignedNodes(), nil)
	wantNodes(t, "the slot's flat tree children", FlatTreeTraversalChildrenOf(slot), []*Node{fallback, text})
	wantNode(t, "FlatTreeTraversalParent(fallback)", FlatTreeTraversalParent(fallback), slot)
	wantNode(t, "FlatTreeTraversalNextSibling(fallback)", FlatTreeTraversalNextSibling(fallback), text)
	wantNodes(t, "FlattenedAssignedNodes() of the fallback", slot.FlattenedAssignedNodes(), []*Node{fallback, text})

	fallback.ComputedStyle, fallback.HasDisplayedStyle = "style", true
	running := d.runningOn(fallback, "fallback")
	d.frame(1)
	d.RecalcSlotAssignments()
	wantPlayState(t, &running.Animation, AnimationPlayStateRunning)

	assigned := appendElement(d.div, "b", "assigned")
	d.RecalcSlotAssignments()
	wantNodes(t, "the slot's flat tree children once a node is assigned", FlatTreeTraversalChildrenOf(slot), []*Node{assigned})
	wantNode(t, "FlatTreeTraversalParent of the hidden fallback", FlatTreeTraversalParent(fallback), nil)
	wantNode(t, "FlatTreeTraversalParent of the hidden fallback text", FlatTreeTraversalParent(text), nil)
	wantPlayState(t, &running.Animation, AnimationPlayStateIdle)
	if fallback.ComputedStyle != nil || fallback.HasDisplayedStyle {
		t.Error("the hidden fallback keeps its stored style")
	}

	d.div.RemoveChild(assigned)
	d.RecalcSlotAssignments()
	wantNodes(t, "the slot's flat tree children once nothing is assigned again", FlatTreeTraversalChildrenOf(slot), []*Node{fallback, text})
	wantNode(t, "FlatTreeTraversalParent(fallback) once shown again", FlatTreeTraversalParent(fallback), slot)
}

// A slot in another slot's fallback is assigned its nodes whether or not the
// fallback shows. While it does not, the inner slot is out of the flat tree,
// and its assigned nodes lose their stored style with it
// (HTMLSlotElement::DetachLayoutTree detaches the assigned nodes that are
// still the host's children, core/html/html_slot_element.cc:416-437 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSlotNestedInFallback(t *testing.T) {
	d := newModelDocument()
	x := appendElement(d.div, "b", "x")
	root := attachOpenShadow(t, d.Document, d.div)
	outer := appendElement(root.RootNode(), "slot", "outer")
	outer.Attributes["name"] = "a"
	inner := appendElement(outer, "slot", "inner")
	fallback := appendElement(inner, "p", "fallback")
	d.RecalcSlotAssignments()

	wantNodes(t, "the inner slot's AssignedNodes()", inner.AssignedNodes(), []*Node{x})
	wantNodes(t, "the outer slot's AssignedNodes()", outer.AssignedNodes(), nil)
	wantNodes(t, "the outer slot's flat tree children", FlatTreeTraversalChildrenOf(outer), []*Node{inner})
	wantNodes(t, "the outer slot's FlattenedAssignedNodes()", outer.FlattenedAssignedNodes(), []*Node{x})
	wantNode(t, "FlatTreeTraversalParent(x)", FlatTreeTraversalParent(x), inner)
	wantNode(t, "FlatTreeTraversalParent(inner)", FlatTreeTraversalParent(inner), outer)
	wantNode(t, "FlatTreeTraversalParent of the inner slot's hidden fallback", FlatTreeTraversalParent(fallback), nil)
	if !FlatTreeTraversalContains(d.div, x) || !FlatTreeTraversalIsDescendantOf(x, outer) {
		t.Error("x is not a flat tree descendant of the host and the outer slot")
	}

	x.ComputedStyle = "style"
	running := d.runningOn(x, "x")
	d.frame(1)
	y := appendElement(d.div, "i", "y")
	y.Attributes["slot"] = "a"
	d.RecalcSlotAssignments()

	wantNodes(t, "the outer slot's AssignedNodes() once y is assigned", outer.AssignedNodes(), []*Node{y})
	wantNodes(t, "the outer slot's FlattenedAssignedNodes() once y is assigned", outer.FlattenedAssignedNodes(), []*Node{y})
	wantNode(t, "FlatTreeTraversalParent of the hidden inner slot", FlatTreeTraversalParent(inner), nil)
	wantNodes(t, "the hidden inner slot's AssignedNodes()", inner.AssignedNodes(), []*Node{x})
	if FlatTreeTraversalContains(d.div, x) {
		t.Error("a node assigned to a hidden slot is a flat tree descendant of the host")
	}
	wantPlayState(t, &running.Animation, AnimationPlayStateIdle)
	if x.ComputedStyle != nil {
		t.Error("a node assigned to a hidden slot keeps its stored style")
	}
}

// A slot that is a child of a nested host with no slot for it is out of the
// flat tree, and so are the nodes the outer host assigns to it: they lose
// their stored style with the slot (HTMLSlotElement::DetachLayoutTree,
// core/html/html_slot_element.cc:416-437 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSlotOutsideFlatTreeDetachesAssignedNodes(t *testing.T) {
	d := newModelDocument()
	x := appendElement(d.div, "b", "x")
	outerRoot := attachOpenShadow(t, d.Document, d.div)
	inner := appendElement(outerRoot.RootNode(), "div", "inner")
	slot := appendElement(appendElement(inner, "p", "wrap"), "slot", "slot")
	attachOpenShadow(t, d.Document, inner)

	x.ComputedStyle = "style"
	running := d.runningOn(x, "x")
	d.frame(1)
	d.RecalcSlotAssignments()

	wantNode(t, "x.AssignedSlot()", x.AssignedSlot(), slot)
	wantNode(t, "FlatTreeTraversalParent of the nested host's unassigned child", FlatTreeTraversalParent(slot.Parent), nil)
	if FlatTreeTraversalContains(d.div, x) {
		t.Error("a node assigned to a slot outside the flat tree is in the flat tree")
	}
	wantPlayState(t, &running.Animation, AnimationPlayStateIdle)
	if x.ComputedStyle != nil {
		t.Error("a node assigned to a slot outside the flat tree keeps its stored style")
	}
}

// A slot moved out of its shadow tree stops supporting assignment at once,
// whatever the latest slot assignment gave it: it is an ordinary element
// again, and the node it held is unassigned at the next recalc
// (HTMLSlotElement::RemovedFrom clears the assigned nodes, core/html/
// html_slot_element.cc:536-542 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// louis14 has no removal hook, so AssignedNodes checks SupportsAssignment).
func TestSlotMovedOutOfShadowTree(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><b id=b></b></div><div id=plain></div>`)
	s.attach("host", `<slot id=slot><i id=fallback></i></slot>`)
	s.doc.RecalcSlotAssignments()
	slot, b, plain := s.node("slot"), s.node("b"), s.node("plain")
	wantNodes(t, "AssignedNodes() in the shadow tree", slot.AssignedNodes(), []*Node{b})

	plain.AddChild(slot.Parent.RemoveChild(slot))
	wantNodes(t, "AssignedNodes() in the document tree", slot.AssignedNodes(), nil)
	wantNode(t, "b.AssignedSlot() once the slot left the shadow tree", b.AssignedSlot(), nil)
	if FlatTreeTraversalContains(plain, b) {
		t.Error("the host's child is a flat tree descendant of the slot's new parent")
	}
	wantNodes(t, "the moved slot's flat tree children", FlatTreeTraversalChildrenOf(slot), s.nodes("fallback"))
	wantNode(t, "FlatTreeTraversalParent of the moved slot's child", FlatTreeTraversalParent(s.node("fallback")), slot)

	s.doc.RecalcSlotAssignments()
	wantNode(t, "b.AssignedSlot() after the recalc", b.AssignedSlot(), nil)
	wantNode(t, "FlatTreeTraversalParent(b) after the recalc", FlatTreeTraversalParent(b), nil)
}

// A node assigned to a slot that is already outside the flat tree leaves the
// flat tree with it: x moves from a slot that shows to one in the hidden
// fallback content of a slot that has an assigned node. Blink's slot
// assignment reaches Node::FlatTreeParentChanged (core/dom/node.cc:
// 3766-3793 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which detaches a
// node whose new flat tree parent has no computed style.
func TestNodeMovedToHiddenSlotIsDetached(t *testing.T) {
	d := newModelDocument()
	y := appendElement(d.div, "i", "y")
	y.Attributes["slot"] = "a"
	x := appendElement(d.div, "b", "x")
	x.Attributes["slot"] = "c"
	root := attachOpenShadow(t, d.Document, d.div)
	a := appendElement(root.RootNode(), "slot", "a")
	a.Attributes["name"] = "a"
	b := appendElement(a, "slot", "b")
	b.Attributes["name"] = "b"
	c := appendElement(root.RootNode(), "slot", "c")
	c.Attributes["name"] = "c"
	d.RecalcSlotAssignments()

	x.ComputedStyle, x.HasDisplayedStyle = "style", true
	running := d.runningOn(x, "x")
	d.frame(1)
	d.RecalcSlotAssignments()
	wantPlayState(t, &running.Animation, AnimationPlayStateRunning)

	x.Attributes["slot"] = "b"
	d.RecalcSlotAssignments()
	wantNode(t, "x.AssignedSlot()", x.AssignedSlot(), b)
	wantPlayState(t, &running.Animation, AnimationPlayStateIdle)
	if x.ComputedStyle != nil || x.HasDisplayedStyle {
		t.Error("a node moved to a hidden slot keeps its stored style")
	}
}

// The nodes assigned to a slot are detached when the slot leaves the flat
// tree between two slot assignments, though the next one assigns them again:
// their animations are cancelled and start anew (HTMLSlotElement::
// DetachLayoutTree, core/html/html_slot_element.cc:416-437 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, reached from the detach of the
// removed subtree and of a new shadow host's children).
func TestSlotLeavingFlatTreeDetachesAssignedNodes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		leave func(t *testing.T, d *Document, wrap *Node)
	}{
		{"RemoveChild and back", func(t *testing.T, d *Document, wrap *Node) {
			parent := wrap.Parent
			parent.AddChild(parent.RemoveChild(wrap))
		}},
		{"RemoveChildren and back", func(t *testing.T, d *Document, wrap *Node) {
			parent := wrap.Parent
			d.RemoveChildren(parent)
			parent.AddChild(wrap)
		}},
		{"the slot's parent becomes a host", func(t *testing.T, d *Document, wrap *Node) {
			inner := attachOpenShadow(t, d, wrap)
			appendElement(inner.RootNode(), "slot", "inner-slot")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newModelDocument()
			x := appendElement(d.div, "b", "x")
			root := attachOpenShadow(t, d.Document, d.div)
			wrap := appendElement(root.RootNode(), "div", "wrap")
			slot := appendElement(wrap, "slot", "slot")
			d.RecalcSlotAssignments()
			x.ComputedStyle = "style"
			running := d.runningOn(x, "x")
			d.frame(1)

			tc.leave(t, d.Document, wrap)
			d.RecalcSlotAssignments()

			wantNode(t, "x.AssignedSlot()", x.AssignedSlot(), slot)
			wantPlayState(t, &running.Animation, AnimationPlayStateIdle)
			if x.ComputedStyle != nil {
				t.Error("the slot's assigned node keeps its stored style")
			}
		})
	}
}
