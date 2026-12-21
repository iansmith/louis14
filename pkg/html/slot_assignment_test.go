package html

import (
	"slices"
	"testing"
)

// shadowTestTree is a document with shadow trees built from markup, slot
// assignment computed, for the slot and flat tree tests.
type shadowTestTree struct {
	t   testing.TB
	doc *Document
}

// newShadowTestTree parses mainHTML as the document's body content.
func newShadowTestTree(t testing.TB, mainHTML string) *shadowTestTree {
	t.Helper()
	return &shadowTestTree{t: t, doc: editingTestDoc(t, mainHTML)}
}

// attach attaches an open shadow root to the element whose id is hostID,
// found in the document or in any shadow tree attached so far, and fills it
// with shadowHTML, as Blink's tests do with AttachShadowRootForTesting and
// setInnerHTML.
func (s *shadowTestTree) attach(hostID, shadowHTML string) *ShadowRoot {
	s.t.Helper()
	root := attachOpenShadow(s.t, s.doc, s.node(hostID))
	nodes, err := ParseFragment(shadowHTML)
	if err != nil {
		s.t.Fatalf("ParseFragment(%q): %v", shadowHTML, err)
	}
	for _, n := range nodes {
		root.RootNode().AddChild(n)
	}
	return root
}

// node returns the element whose id is id, in the document's tree or in a
// connected shadow tree.
func (s *shadowTestTree) node(id string) *Node {
	s.t.Helper()
	if n := s.doc.Root.ElementByID(id); n != nil {
		return n
	}
	for _, root := range s.doc.ShadowRoots() {
		if n := root.GetElementByID(id); n != nil {
			return n
		}
	}
	s.t.Fatalf("no element with id %q", id)
	return nil
}

func (s *shadowTestTree) nodes(ids ...string) []*Node {
	s.t.Helper()
	nodes := make([]*Node, len(ids))
	for i, id := range ids {
		nodes[i] = s.node(id)
	}
	return nodes
}

func nodeLabels(nodes []*Node) []string {
	labels := make([]string, len(nodes))
	for i, n := range nodes {
		labels[i] = nodeLabel(n)
	}
	return labels
}

// nodeLabel names a node for a failure message: an element by its id, or its
// tag name when it has none, and a text node by its text.
func nodeLabel(n *Node) string {
	switch {
	case n == nil:
		return "<nil>"
	case n.Type == TextNode:
		return "#text " + n.Text
	case n.Type == ShadowRootNode:
		return "#shadow-root"
	case n.Attributes["id"] != "":
		return "#" + n.Attributes["id"]
	}
	return n.TagName
}

func wantNodes(t *testing.T, what string, got, want []*Node) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, nodeLabels(got), nodeLabels(want))
	}
}

func wantNode(t *testing.T, what string, got, want *Node) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %s, want %s", what, nodeLabel(got), nodeLabel(want))
	}
}

// descendantsOf collects root's descendants in the order next visits them:
// FlatTreeTraversalNext or LayoutTreeBuilderTraversalNext, staying in root.
func descendantsOf(root *Node, next func(n, stayWithin *Node) *Node) []*Node {
	var nodes []*Node
	for n := next(root, root); n != nil; n = next(n, root) {
		nodes = append(nodes, n)
	}
	return nodes
}

// The default slot takes the host's text and its elements without a slot
// attribute, in the host's child order; an element naming a slot the shadow
// tree does not have is assigned nowhere (the named-mode branch of
// SlotAssignment::RecalcAssignment, core/dom/slot_assignment.cc:306-325 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The assigned nodes are linked
// as each other's flat tree siblings (HTMLSlotElement::
// UpdateFlatTreeNodeDataForAssignedNodes, core/html/html_slot_element.cc:
// 313-351 @ the same SHA).
func TestSlotAssignmentDefaultSlot(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host>text<b id=b></b><i id=i slot=x></i><u id=u slot=""></u></div>`)
	s.attach("host", `<slot id=s></slot>`)
	s.doc.RecalcSlotAssignments()

	host, slot, b, i, u := s.node("host"), s.node("s"), s.node("b"), s.node("i"), s.node("u")
	text := host.Children[0]
	assigned := []*Node{text, b, u}
	wantNodes(t, "the default slot's AssignedNodes()", slot.AssignedNodes(), assigned)
	for _, n := range assigned {
		wantNode(t, nodeLabel(n)+".AssignedSlot()", n.AssignedSlot(), slot)
		wantNode(t, "FlatTreeTraversalParent("+nodeLabel(n)+")", FlatTreeTraversalParent(n), slot)
	}
	wantNode(t, "the AssignedSlot() of a child naming a missing slot", i.AssignedSlot(), nil)
	wantNode(t, "FlatTreeTraversalParent of a child naming a missing slot", FlatTreeTraversalParent(i), nil)

	wantNode(t, "FlatTreeTraversalNextSibling(text)", FlatTreeTraversalNextSibling(text), b)
	wantNode(t, "FlatTreeTraversalNextSibling(b)", FlatTreeTraversalNextSibling(b), u)
	wantNode(t, "FlatTreeTraversalNextSibling(u)", FlatTreeTraversalNextSibling(u), nil)
	wantNode(t, "FlatTreeTraversalPreviousSibling(u)", FlatTreeTraversalPreviousSibling(u), b)
	wantNode(t, "FlatTreeTraversalPreviousSibling(text)", FlatTreeTraversalPreviousSibling(text), nil)
	wantNode(t, "FlatTreeTraversalNextSibling of an unassigned child", FlatTreeTraversalNextSibling(i), nil)
	wantNode(t, "FlatTreeTraversalPreviousSibling of an unassigned child", FlatTreeTraversalPreviousSibling(i), nil)
}

// Blink's SlotAssignmentTest.AssignedNodesAreSet (core/dom/
// slot_assignment_test.cc:110-132 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSlotAssignmentAssignedNodesAreSet(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><div id=host-child></div></div>`)
	s.attach("host", `<slot id=slot></slot>`)
	s.doc.RecalcSlotAssignments()

	slot, hostChild := s.node("slot"), s.node("host-child")
	wantNode(t, "host_child->AssignedSlot()", hostChild.AssignedSlot(), slot)
	wantNodes(t, "slot->AssignedNodes()", slot.AssignedNodes(), []*Node{hostChild})
}

// A host child goes to the slot its slot attribute names
// (SlotAssignment::FindSlot, core/dom/slot_assignment.cc:372-378 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; Node::SlotName, core/dom/node.cc:
// 2099-2107 @ the same SHA). A slot's name is its name attribute, and a slot
// with an empty one is a default slot (HTMLSlotElement::GetName and
// NormalizeSlotName, core/html/html_slot_element.cc:64-66, :406-408 @ the
// same SHA).
func TestSlotAssignmentNamedSlots(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><a id=a slot=x></a><b id=b slot=y></b><i id=c></i><u id=d slot=x></u></div>`)
	root := s.attach("host", `<slot id=sx name=x></slot><p><slot id=sy name=y></slot></p><slot id=sd name=""></slot>`)
	s.doc.RecalcSlotAssignments()

	wantNodes(t, "slot x", s.node("sx").AssignedNodes(), s.nodes("a", "d"))
	wantNodes(t, "slot y", s.node("sy").AssignedNodes(), s.nodes("b"))
	wantNodes(t, "the default slot", s.node("sd").AssignedNodes(), s.nodes("c"))

	assignment := root.GetSlotAssignment()
	wantNodes(t, "Slots()", assignment.Slots(), s.nodes("sx", "sy", "sd"))
	wantNode(t, `FindSlotByName("y")`, assignment.FindSlotByName("y"), s.node("sy"))
	wantNode(t, `FindSlotByName("")`, assignment.FindSlotByName(""), s.node("sd"))
	wantNode(t, `FindSlotByName("z")`, assignment.FindSlotByName("z"), nil)
	wantNode(t, "FindSlot(a)", assignment.FindSlot(s.node("a")), s.node("sx"))
	wantNode(t, "root.AssignedSlotFor(c)", root.AssignedSlotFor(s.node("c")), s.node("sd"))
	wantNode(t, "FindSlot of a node that is not slotable", assignment.FindSlot(root.RootNode()), nil)
	for name, want := range map[string]bool{"x": true, "y": true, "": true, "z": false} {
		if got := assignment.FindHostChildBySlotName(name); got != want {
			t.Errorf("FindHostChildBySlotName(%q) = %v, want %v", name, got, want)
		}
	}
}

// Of two slots with one name the first in the shadow tree's order takes the
// nodes, wherever it is nested, and the other stays empty
// (SlotAssignment::FindSlotByName → TreeOrderedMap::GetSlotByName,
// core/dom/slot_assignment.cc:380-383, core/dom/tree_ordered_map.cc:194-199 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The slots of a nested shadow
// tree are not this root's (Traversal<HTMLSlotElement>::DescendantsOf is a
// walk of one tree, slot_assignment.cc:394-405 @ the same SHA).
func TestSlotAssignmentFirstSlotWins(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><b id=b1 slot=b></b><b id=b2 slot=b></b></div>`)
	root := s.attach("host", `<div id=inner><p><slot id=first name=b></slot></p></div><slot id=second name=b></slot>`)
	s.attach("inner", `<slot id=nested name=b></slot>`)
	s.doc.RecalcSlotAssignments()

	wantNodes(t, "the first slot named b", s.node("first").AssignedNodes(), s.nodes("b1", "b2"))
	wantNodes(t, "the second slot named b", s.node("second").AssignedNodes(), nil)
	wantNodes(t, "the second slot's flat tree children", FlatTreeTraversalChildrenOf(s.node("second")), nil)
	wantNodes(t, "the outer root's Slots()", root.GetSlotAssignment().Slots(), s.nodes("first", "second"))
	wantNodes(t, "the nested root's slot", s.node("nested").AssignedNodes(), nil)
}

// A slot's assigned nodes are in the host's child order, and the flat tree
// meets the slots in the shadow tree's order: css-lists/counter-slot-order's
// shape (SlotAssignment::RecalcAssignment walks NodeTraversal::ChildrenOf(
// host), core/dom/slot_assignment.cc:307-312 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSlotAssignmentOrder(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><p id=three slot=c3></p><p id=two slot=c2></p><p id=one slot=c1></p><p id=three-b slot=c3></p></div><p id=after></p>`)
	s.attach("host", `<div id=wrap><slot id=s1 name=c1></slot><slot id=s2 name=c2></slot><slot id=s3 name=c3></slot></div>`)
	s.doc.RecalcSlotAssignments()

	wantNodes(t, "slot c3", s.node("s3").AssignedNodes(), s.nodes("three", "three-b"))
	wantNodes(t, "the host's flat tree descendants", descendantsOf(s.node("host"), FlatTreeTraversalNext), s.nodes("wrap", "s1", "one", "s2", "two", "s3", "three", "three-b"))
	wantNode(t, "FlatTreeTraversalNext past the host's subtree", FlatTreeTraversalNext(s.node("three-b"), nil), s.node("after"))
}

// A host whose shadow tree has no slot keeps its children out of the flat
// tree: they have no flat tree parent, and what style resolution stored on
// them goes (SlotAssignment::RecalcAssignment calls ClearFlatTreeNodeData and
// RemovedFromFlatTree on each unassigned child, core/dom/slot_assignment.cc:
// 320-323 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; Node::
// RemovedFromFlatTree → Element::DetachLayoutTree cancels the CSS animations
// and drops the computed style, core/dom/node.cc:3825-3839,
// core/dom/element.cc:4757-4762, :4798-4802 @ the same SHA).
func TestSlotAssignmentHostWithoutSlot(t *testing.T) {
	d := newModelDocument()
	child := appendElement(d.div, "span", "child")
	grandchild := appendElement(child, "b", "grandchild")
	d.div.AppendText("text")
	root := attachOpenShadow(t, d.Document, d.div)
	inShadow := appendElement(root.RootNode(), "p", "in-shadow")

	// Styled after the attach, as a later insertion's stale state would be.
	child.ComputedStyle, child.HasDisplayedStyle = "style", true
	grandchild.ComputedStyle = "style"
	inShadow.ComputedStyle = "style"
	onChild := d.runningOn(child, "child")
	onGrandchild := d.runningOn(grandchild, "grandchild")
	onShadow := d.runningOn(inShadow, "shadow")
	d.frame(1)

	d.RecalcSlotAssignments()
	for _, n := range d.div.Children {
		wantNode(t, "FlatTreeTraversalParent("+nodeLabel(n)+")", FlatTreeTraversalParent(n), nil)
		wantNode(t, nodeLabel(n)+".AssignedSlot()", n.AssignedSlot(), nil)
	}
	wantNode(t, "FlatTreeTraversalParent of a shadow root's child", FlatTreeTraversalParent(inShadow), d.div)
	wantNodes(t, "the host's flat tree children", FlatTreeTraversalChildrenOf(d.div), []*Node{inShadow})
	for _, a := range []*CSSAnimation{onChild, onGrandchild} {
		wantPlayState(t, &a.Animation, AnimationPlayStateIdle)
	}
	wantPlayState(t, &onShadow.Animation, AnimationPlayStateRunning)
	if child.ComputedStyle != nil || child.HasDisplayedStyle || grandchild.ComputedStyle != nil {
		t.Error("a child outside the flat tree keeps its stored style")
	}
	if inShadow.ComputedStyle == nil {
		t.Error("the shadow tree's element lost its stored style")
	}
}

// Renaming the slot unassigns its node: css-animations/
// cancel-animation-shadow-slot-invalidation. The node leaves the flat tree
// and its animation is cancelled; naming the slot back assigns it again.
func TestSlotAssignmentSlotRenamed(t *testing.T) {
	d := newModelDocument()
	anim := appendElement(d.div, "span", "anim")
	root := attachOpenShadow(t, d.Document, d.div)
	slot := appendElement(root.RootNode(), "slot", "slot")
	d.RecalcSlotAssignments()
	wantNode(t, "FlatTreeTraversalParent(anim)", FlatTreeTraversalParent(anim), slot)

	anim.ComputedStyle, anim.HasDisplayedStyle = "style", true
	running := d.runningOn(anim, "anim")
	d.frame(1)
	d.RecalcSlotAssignments()
	wantPlayState(t, &running.Animation, AnimationPlayStateRunning)
	if anim.ComputedStyle == nil {
		t.Error("a recalc that keeps the node assigned dropped its stored style")
	}

	slot.Attributes["name"] = "skip-slot"
	d.RecalcSlotAssignments()
	wantNode(t, "anim.AssignedSlot() after the rename", anim.AssignedSlot(), nil)
	wantNode(t, "FlatTreeTraversalParent(anim) after the rename", FlatTreeTraversalParent(anim), nil)
	wantNodes(t, "the renamed slot's AssignedNodes()", slot.AssignedNodes(), nil)
	wantNodes(t, "the renamed slot's flat tree children", FlatTreeTraversalChildrenOf(slot), nil)
	wantPlayState(t, &running.Animation, AnimationPlayStateIdle)
	if anim.ComputedStyle != nil || anim.HasDisplayedStyle {
		t.Error("the unassigned node keeps its stored style")
	}

	delete(slot.Attributes, "name")
	d.RecalcSlotAssignments()
	wantNode(t, "FlatTreeTraversalParent(anim) after naming the slot back", FlatTreeTraversalParent(anim), slot)
}

// Slot assignment follows the DOM as it is at each recalc: a child added to
// the host is assigned, one whose slot attribute changes moves, and one
// moved out of the host is an ordinary child of its new parent. No Blink
// analog for the mechanism: Blink marks the root dirty from its mutation
// hooks (Node::CheckSlotChange, core/dom/node.cc:3677-3719 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 recomputes.
func TestSlotAssignmentFollowsMutation(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><b id=b slot=a></b></div><div id=plain></div>`)
	s.attach("host", `<slot id=sa name=a></slot><slot id=sd></slot>`)
	s.doc.RecalcSlotAssignments()
	host, b, sa, sd := s.node("host"), s.node("b"), s.node("sa"), s.node("sd")
	wantNodes(t, "slot a", sa.AssignedNodes(), []*Node{b})

	added := &Node{Type: ElementNode, TagName: "i", Attributes: map[string]string{"id": "added", "slot": "a"}}
	host.InsertBefore(added, b)
	s.doc.RecalcSlotAssignments()
	wantNodes(t, "slot a after an insertion", sa.AssignedNodes(), []*Node{added, b})
	wantNode(t, "FlatTreeTraversalNextSibling(added)", FlatTreeTraversalNextSibling(added), b)

	delete(b.Attributes, "slot")
	s.doc.RecalcSlotAssignments()
	wantNodes(t, "slot a after b lost its slot attribute", sa.AssignedNodes(), []*Node{added})
	wantNodes(t, "the default slot", sd.AssignedNodes(), []*Node{b})
	wantNode(t, "FlatTreeTraversalNextSibling(added) after b moved", FlatTreeTraversalNextSibling(added), nil)
	wantNode(t, "FlatTreeTraversalPreviousSibling(b) after b moved", FlatTreeTraversalPreviousSibling(b), nil)

	plain := s.node("plain")
	plain.AddChild(host.RemoveChild(added))
	s.doc.RecalcSlotAssignments()
	wantNodes(t, "slot a after its node left the host", sa.AssignedNodes(), nil)
	wantNode(t, "FlatTreeTraversalParent of the moved node", FlatTreeTraversalParent(added), plain)
	wantNode(t, "the moved node's AssignedSlot()", added.AssignedSlot(), nil)
}

// A root with manual slot assignment assigns only what slot.assign() names,
// which louis14 does not have: nothing is assigned by name
// (SlotAssignment::FindSlot, core/dom/slot_assignment.cc:372-378, and the
// manual branch of RecalcAssignment, :270-305 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSlotAssignmentManualSlotting(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><b id=b></b></div>`)
	host := s.node("host")
	root, msg := s.doc.AttachShadow(host, ShadowRootInit{Mode: "open", SlotAssignment: SlotAssignmentModeManual})
	if root == nil {
		t.Fatalf("AttachShadow: %q", msg)
	}
	slot := appendElement(root.RootNode(), "slot", "slot")
	s.doc.RecalcSlotAssignments()

	wantNodes(t, "a manual root's slot", slot.AssignedNodes(), nil)
	wantNode(t, "FindSlot(b)", root.GetSlotAssignment().FindSlot(s.node("b")), nil)
	wantNode(t, "FlatTreeTraversalParent(b)", FlatTreeTraversalParent(s.node("b")), nil)
}

// Document.RecalcSlotAssignments recomputes every connected shadow root,
// nested ones included, and leaves a document without one alone. A root
// that never had a slot assignment has no assigned slots to report
// (Node::GetSlotAssignmentRoot, core/dom/node.cc:3531-3535 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDocumentRecalcSlotAssignments(t *testing.T) {
	s := newShadowTestTree(t, `<div id=outer><b id=light></b></div>`)
	outerRoot := s.attach("outer", `<div id=inner><slot id=outer-slot></slot></div>`)
	innerRoot := s.attach("inner", `<slot id=inner-slot></slot>`)
	if outerRoot.HasSlotAssignment() || innerRoot.HasSlotAssignment() {
		t.Error("a root has a slot assignment before any recalc")
	}
	wantNode(t, "AssignedSlot() before any recalc", s.node("light").AssignedSlot(), nil)

	s.doc.RecalcSlotAssignments()
	if !outerRoot.HasSlotAssignment() || !innerRoot.HasSlotAssignment() {
		t.Error("RecalcSlotAssignments left a connected root without a slot assignment")
	}
	wantNodes(t, "the outer slot", s.node("outer-slot").AssignedNodes(), s.nodes("light"))
	wantNodes(t, "the inner slot", s.node("inner-slot").AssignedNodes(), s.nodes("outer-slot"))

	plain := editingTestDoc(t, `<div><slot><b></b></slot></div>`)
	plain.RecalcSlotAssignments()
	(&Document{}).RecalcSlotAssignments()
}

// BenchmarkRecalcSlotAssignmentsNoShadowRoot measures what a style pass pays
// for slot assignment on a document without a shadow root.
func BenchmarkRecalcSlotAssignmentsNoShadowRoot(b *testing.B) {
	doc := benchmarkDocument(b, false)
	b.ReportAllocs()
	for b.Loop() {
		doc.RecalcSlotAssignments()
	}
}

// BenchmarkRecalcSlotAssignments is the same document with a shadow root on
// every tenth row: 100 hosts with two slots and three children each.
func BenchmarkRecalcSlotAssignments(b *testing.B) {
	doc := benchmarkDocument(b, true)
	b.ReportAllocs()
	for b.Loop() {
		doc.RecalcSlotAssignments()
	}
}

// benchmarkDocument builds a body of 1000 rows of three elements and a text
// node each, about 5000 nodes, and with shadowRoots gives every tenth row a
// shadow tree with a named and a default slot.
func benchmarkDocument(b *testing.B, shadowRoots bool) *Document {
	b.Helper()
	doc := editingTestDoc(b, `<body></body>`)
	body := bodyOf(doc)
	for i := range 1000 {
		row := appendElement(body, "div", "")
		appendElement(row, "span", "").AppendText("text")
		named := appendElement(row, "b", "")
		named.Attributes["slot"] = "named"
		appendElement(row, "i", "")
		if shadowRoots && i%10 == 0 {
			wrap := appendElement(attachOpenShadow(b, doc, row).RootNode(), "div", "")
			appendElement(wrap, "slot", "").Attributes["name"] = "named"
			appendElement(wrap, "slot", "")
		}
	}
	return doc
}

// AssignedSlotFor answers from the shadow tree as it is now, before any slot
// assignment too: Blink's root has its SlotAssignment from the insertion of
// its first slot (ShadowRoot::EnsureSlotAssignment, core/dom/shadow_root.cc:
// 118-128 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAssignedSlotForBeforeRecalc(t *testing.T) {
	s := newShadowTestTree(t, `<div id=host><b id=b></b></div>`)
	root := s.attach("host", `<slot id=slot></slot>`)
	wantNode(t, "root.AssignedSlotFor(b)", root.AssignedSlotFor(s.node("b")), s.node("slot"))
}
