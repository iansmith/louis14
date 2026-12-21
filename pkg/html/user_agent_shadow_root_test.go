package html

import "testing"

// ensureUserAgentShadow gives host a user-agent shadow root holding one
// element with the given tag and id, and returns the root and the element.
func ensureUserAgentShadow(t testing.TB, doc *Document, host *Node, tag, id string) (*ShadowRoot, *Node) {
	t.Helper()
	root := doc.EnsureUserAgentShadowRoot(host, SlotAssignmentModeNamed)
	if root == nil {
		t.Fatalf("EnsureUserAgentShadowRoot(<%s>) returned nil", host.TagName)
	}
	return root, appendElement(root.RootNode(), tag, id)
}

// A user-agent shadow root has no slot, so none of its host's children is in
// the flat tree, and a child of the root has the host for its flat tree
// parent (FlatTreeTraversal::TraverseParent, core/dom/
// flat_tree_traversal.cc:160-190 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The host is an element that
// takes no author shadow root: Element::EnsureUserAgentShadowRoot
// (core/dom/element.cc:7856-7865 @ the same SHA) does not ask
// CanAttachShadowRoot.
func TestUserAgentShadowRootFlatTree(t *testing.T) {
	doc := editingTestDoc(t, `<svg><g id=host><rect id=light /></g></svg>`)
	host := doc.Root.ElementByID("host")
	light := doc.Root.ElementByID("light")
	if host.CanAttachShadowRoot() {
		t.Fatal("an SVG <g> takes an author shadow root")
	}
	_, inside := ensureUserAgentShadow(t, doc, host, "g", "inside")

	doc.RecalcSlotAssignments()

	wantNode(t, "flat tree parent of the root's child", FlatTreeTraversalParent(inside), host)
	wantNode(t, "layout tree builder parent of the root's child", LayoutTreeBuilderTraversalParent(inside), host)
	wantNodes(t, "flat tree children of the host", FlatTreeTraversalChildrenOf(host), []*Node{inside})
	wantNode(t, "flat tree parent of the host's own child", FlatTreeTraversalParent(light), nil)
	wantNode(t, "slot of the host's own child", light.AssignedSlot(), nil)
}

// A user-agent shadow root made on a host inside an author's shadow tree,
// and on one assigned to a slot, is in the flat tree after the same slot
// assignment pass that places its host.
func TestUserAgentShadowRootInAuthorShadowTree(t *testing.T) {
	doc := editingTestDoc(t, `<div id=author><template shadowrootmode=open><img id=within><slot></slot></template><img id=slotted></div>`)
	author := doc.Root.ElementByID("author")
	hosts := []*Node{author.GetShadowRoot().GetElementByID("within"), doc.Root.ElementByID("slotted")}
	var insides []*Node
	for _, host := range hosts {
		_, inside := ensureUserAgentShadow(t, doc, host, "span", "alt")
		insides = append(insides, inside)
	}
	doc.RecalcSlotAssignments()
	for i, host := range hosts {
		wantNode(t, nodeLabel(host)+": flat tree parent of the root's child", FlatTreeTraversalParent(insides[i]), host)
		if !FlatTreeTraversalIsDescendantOf(insides[i], author) {
			t.Errorf("%s: the root's child is not a flat tree descendant of the author's host", nodeLabel(host))
		}
	}
}
