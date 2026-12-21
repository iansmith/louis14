package html

// TreeScope is a document's or a shadow root's scope: the tree under its
// root node, which a shadow host's shadow tree is not part of. Mirrors
// Blink's TreeScope (core/dom/tree_scope.h:243-264 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A scope hangs off its root node:
// Document.Root for a document's, a ShadowRootNode for a shadow root's.
//
// No Blink analog for what is missing: Blink caches the scope on every node
// and keeps an id map, the parent scope and the scope's document up to date
// through insertion and adoption hooks. html.Node has none, so
// Node.TreeScope climbs to the root node, and GetElementByID, ParentTreeScope
// and GetDocument compute their answer on each call.
type TreeScope struct {
	rootNode *Node
	// document is set on a document's own scope only; see GetDocument.
	document *Document

	// Stylesheets and ParsedStylesheetsCache are for a shadow root what the
	// Document fields of these names are for a document, which has its sheets
	// there and leaves these empty.
	Stylesheets            []StylesheetSource
	ParsedStylesheetsCache any
}

// RootNode mirrors TreeScope::RootNode (core/dom/tree_scope.h:149 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *TreeScope) RootNode() *Node { return t.rootNode }

// GetDocument returns the document the scope is in: its own for a
// document's scope, and for a shadow root's the document its host is
// connected to, nil while the host is not. Mirrors TreeScope::GetDocument
// (core/dom/tree_scope.h:112 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// which Blink stores and updates when a host is adopted
// (TreeScopeAdopter, core/dom/tree_scope_adopter.cc:174 @ the same SHA).
func (t *TreeScope) GetDocument() *Document {
	for scope := t; scope != nil; scope = scope.ParentTreeScope() {
		if scope.document != nil {
			return scope.document
		}
	}
	return nil
}

// ParentTreeScope returns the scope of a shadow root's host: nil for a
// document's scope and while the host is in a detached subtree. Mirrors
// TreeScope::ParentTreeScope (core/dom/tree_scope.h:90 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *TreeScope) ParentTreeScope() *TreeScope {
	root := t.rootNode.AsShadowRoot()
	if root == nil {
		return nil
	}
	return root.host.TreeScope()
}

// IsInclusiveAncestorTreeScopeOf mirrors TreeScope::
// IsInclusiveAncestorTreeScopeOf (core/dom/tree_scope.cc:91-98 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *TreeScope) IsInclusiveAncestorTreeScopeOf(scope *TreeScope) bool {
	for current := scope; current != nil; current = current.ParentTreeScope() {
		if current == t {
			return true
		}
	}
	return false
}

// GetElementByID returns the first element of the scope, in tree order, whose
// id is id, or nil; an empty id finds nothing. It does not look into the
// shadow trees of the scope's hosts. Mirrors TreeScope::getElementById
// (core/dom/tree_scope.cc:121-127 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// by the scan TreeOrderedMap::Get makes when it has no cached element
// (core/dom/tree_ordered_map.cc:128-137 @ the same SHA).
func (t *TreeScope) GetElementByID(id string) *Node {
	if id == "" {
		return nil
	}
	return t.rootNode.ElementByID(id)
}

// AncestorInThisScope returns node, or the nearest shadow host above it,
// that is in this scope; nil when node is not under the scope. Mirrors
// TreeScope::AncestorInThisScope (core/dom/tree_scope.cc:163-174 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *TreeScope) AncestorInThisScope(node *Node) *Node {
	for node != nil {
		root := node.treeRoot()
		if root.treeScope == t {
			return node
		}
		shadowRoot := root.AsShadowRoot()
		if shadowRoot == nil {
			return nil
		}
		node = shadowRoot.host
	}
	return nil
}

// TreeScope returns the document's own scope, rooted at Document.Root.
func (d *Document) TreeScope() *TreeScope {
	if d.Root == nil {
		return nil
	}
	if d.Root.treeScope == nil {
		d.Root.treeScope = &TreeScope{rootNode: d.Root, document: d}
	}
	return d.Root.treeScope
}

// TreeScope returns the scope n is in: its shadow root's, or its document's.
// A node of a detached subtree has none and gets nil, where Blink's
// Node::GetTreeScope (core/dom/node.h:798-801 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) reports the document's: html.Node
// has no pointer to its document.
func (n *Node) TreeScope() *TreeScope { return n.treeRoot().treeScope }

// OriginatingTreeScope returns the scope whose style rules apply to n.
// Mirrors Node::OriginatingTreeScope (core/dom/node.cc:2172-2180 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which differs from the node's
// own scope only for an SVG element with a CorrespondingElement, a <use>
// instance: that takes its corresponding element's scope.
func (n *Node) OriginatingTreeScope() *TreeScope {
	if n.correspondingElement != nil {
		return n.correspondingElement.TreeScope()
	}
	return n.TreeScope()
}

// treeRoot returns the root of the tree n is in: the node its Parent chain
// ends at. Mirrors Node::TreeRoot (core/dom/node.cc:699-707 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) treeRoot() *Node {
	for n.Parent != nil {
		n = n.Parent
	}
	return n
}

// NodeDocument returns the root of the document n belongs to, whether or not
// n is in it: a document's root node, or the contents of a <template>, which
// stand for its inert template document. nil when nothing has told: a node
// made by script. Mirrors Node::GetDocument (core/dom/node.h:796 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), for the nodes that
// SetNodeDocument and the removal of a child have set it on.
func (n *Node) NodeDocument() *Node {
	root := n.treeRoot()
	for host := root.ParentOrShadowHostNode(); host != nil; host = root.ParentOrShadowHostNode() {
		root = host.treeRoot()
	}
	if root.isDocumentNode() || root.templateHost != nil {
		return root
	}
	return root.detachedFrom
}

// SetNodeDocument makes n, which has no parent, a node of the document with
// the root node document.
func (n *Node) SetNodeDocument(document *Node) { n.detachedFrom = document }

// isDocumentNode reports whether n is a document's root node: the root node
// of a tree scope that is not a shadow root. Mirrors Node::IsDocumentNode
// (core/dom/node.h:540 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14's
// document node is typed as an element.
func (n *Node) isDocumentNode() bool {
	return n.treeScope != nil && n.Type != ShadowRootNode
}
