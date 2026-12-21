package html

import "testing"

// Node::GetTreeScope for nested shadow trees, TreeScope::ParentTreeScope and
// IsInclusiveAncestorTreeScopeOf (core/dom/tree_scope.h:90-92 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A detached subtree has no scope
// here, where Blink reports its document's.
func TestNodeTreeScope(t *testing.T) {
	d := newNestedShadowDocument(t)
	docScope := d.doc.TreeScope()
	if docScope == nil || docScope.RootNode() != d.doc.Root || docScope.GetDocument() != d.doc {
		t.Fatalf("Document.TreeScope() = %+v, want the scope rooted at Document.Root", docScope)
	}
	outerScope, innerScope := &d.outerRoot.TreeScope, &d.innerRoot.TreeScope
	for _, c := range []struct {
		name string
		node *Node
		want *TreeScope
	}{
		{"document root", d.doc.Root, docScope},
		{"outer", d.outer, docScope},
		{"light", d.light, docScope},
		{"outer root", d.outerRoot.RootNode(), outerScope},
		{"inner", d.inner, outerScope},
		{"sibling", d.sibling, outerScope},
		{"inner light", d.innerLight, outerScope},
		{"inner root", d.innerRoot.RootNode(), innerScope},
		{"deep", d.deep, innerScope},
	} {
		if got := c.node.TreeScope(); got != c.want {
			t.Errorf("%s: TreeScope() = %p, want %p", c.name, got, c.want)
		}
		if got := c.node.OriginatingTreeScope(); got != c.want {
			t.Errorf("%s: OriginatingTreeScope() = %p, want %p", c.name, got, c.want)
		}
	}
	if outerScope.RootNode() != d.outerRoot.RootNode() || outerScope.GetDocument() != d.doc || innerScope.GetDocument() != d.doc {
		t.Error("a shadow root's scope is not rooted at its node in its document")
	}

	if got := docScope.ParentTreeScope(); got != nil {
		t.Errorf("the document scope's parent = %p, want nil", got)
	}
	if got := outerScope.ParentTreeScope(); got != docScope {
		t.Errorf("the outer scope's parent = %p, want the document scope", got)
	}
	if got := innerScope.ParentTreeScope(); got != outerScope {
		t.Errorf("the inner scope's parent = %p, want the outer scope", got)
	}
	for _, c := range []struct {
		name            string
		ancestor, other *TreeScope
		want            bool
	}{
		{"document of inner", docScope, innerScope, true},
		{"outer of inner", outerScope, innerScope, true},
		{"inner of inner", innerScope, innerScope, true},
		{"inner of outer", innerScope, outerScope, false},
		{"outer of document", outerScope, docScope, false},
	} {
		if got := c.ancestor.IsInclusiveAncestorTreeScopeOf(c.other); got != c.want {
			t.Errorf("IsInclusiveAncestorTreeScopeOf, %s: got %v, want %v", c.name, got, c.want)
		}
	}

	detached := &Node{Type: ElementNode, TagName: "div"}
	child := appendElement(detached, "span", "child")
	if got := child.TreeScope(); got != nil {
		t.Errorf("a detached node's TreeScope() = %p, want nil", got)
	}
	// A shadow tree on a detached host is still a scope, without a parent
	// until the host is inserted.
	root := attachOpenShadow(t, d.doc, detached)
	inShadow := appendElement(root.RootNode(), "p", "x")
	if got := inShadow.TreeScope(); got != &root.TreeScope {
		t.Errorf("TreeScope() in a detached host's shadow tree = %p, want the root's", got)
	}
	if root.ParentTreeScope() != nil || root.GetDocument() != nil {
		t.Errorf("a detached host's shadow scope has parent %p and document %p, want neither",
			root.ParentTreeScope(), root.GetDocument())
	}
	d.light.AddChild(detached)
	if root.ParentTreeScope() != docScope || root.GetDocument() != d.doc {
		t.Errorf("after inserting the host, the shadow scope's parent = %p and document = %p, want the document's",
			root.ParentTreeScope(), root.GetDocument())
	}
}

// TreeScope::getElementById finds the first element with the id in its own
// scope: the document does not see into a shadow tree and a shadow tree does
// not see out (TreeOrderedMap::Get scans ElementTraversal::StartsAfter(scope.
// RootNode()), core/dom/tree_ordered_map.cc:115-147 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; an empty id finds nothing,
// core/dom/tree_scope.cc:121-127 @ the same SHA).
func TestTreeScopeGetElementByID(t *testing.T) {
	doc := editingTestDoc(t, `<div id=host><i id=dup></i><i id=light-only></i></div><b id=dup></b><u id></u>`)
	host := doc.Root.ElementByID("host")
	lightDup := host.Children[0]
	root := attachOpenShadow(t, doc, host)
	shadowOnly := appendElement(root.RootNode(), "p", "shadow-only")
	inner := appendElement(root.RootNode(), "div", "inner")
	shadowDup := appendElement(inner, "p", "dup")
	innerRoot := attachOpenShadow(t, doc, inner)
	deep := appendElement(innerRoot.RootNode(), "p", "deep")

	docScope := doc.TreeScope()
	for _, c := range []struct {
		name  string
		scope *TreeScope
		id    string
		want  *Node
	}{
		{"document: first in tree order", docScope, "dup", lightDup},
		{"document: host", docScope, "host", host},
		{"document: not into the shadow tree", docScope, "shadow-only", nil},
		{"document: not into a nested shadow tree", docScope, "deep", nil},
		{"document: empty id", docScope, "", nil},
		{"shadow: its own element", &root.TreeScope, "shadow-only", shadowOnly},
		{"shadow: its own duplicate", &root.TreeScope, "dup", shadowDup},
		{"shadow: not out to the document", &root.TreeScope, "light-only", nil},
		{"shadow: not out to its host", &root.TreeScope, "host", nil},
		{"shadow: not into a nested shadow tree", &root.TreeScope, "deep", nil},
		{"nested shadow: its own element", &innerRoot.TreeScope, "deep", deep},
		{"nested shadow: not out to the outer tree", &innerRoot.TreeScope, "shadow-only", nil},
	} {
		if got := c.scope.GetElementByID(c.id); got != c.want {
			t.Errorf("%s: GetElementByID(%q) = %v, want %v", c.name, c.id, got, c.want)
		}
	}
}

// TreeScope::AncestorInThisScope climbs shadow hosts until it reaches a node
// of the scope (core/dom/tree_scope.cc:163-174 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTreeScopeAncestorInThisScope(t *testing.T) {
	d := newNestedShadowDocument(t)
	docScope := d.doc.TreeScope()
	for _, c := range []struct {
		name  string
		scope *TreeScope
		node  *Node
		want  *Node
	}{
		{"document, deep", docScope, d.deep, d.outer},
		{"document, inner", docScope, d.inner, d.outer},
		{"document, own node", docScope, d.light, d.light},
		{"outer scope, deep", &d.outerRoot.TreeScope, d.deep, d.inner},
		{"outer scope, own node", &d.outerRoot.TreeScope, d.sibling, d.sibling},
		{"inner scope, deep", &d.innerRoot.TreeScope, d.deep, d.deep},
		{"inner scope, node outside", &d.innerRoot.TreeScope, d.sibling, nil},
		{"outer scope, document node", &d.outerRoot.TreeScope, d.light, nil},
	} {
		if got := c.scope.AncestorInThisScope(c.node); got != c.want {
			t.Errorf("%s: AncestorInThisScope = %v, want %v", c.name, got, c.want)
		}
	}
}
