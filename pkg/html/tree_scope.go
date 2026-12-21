package html

// TreeScope is a document's or a shadow root's scope: the tree under its
// root node, which a shadow host's shadow tree is not part of. Mirrors
// Blink's TreeScope (core/dom/tree_scope.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TreeScope struct {
	rootNode *Node
	document *Document
}

func (t *TreeScope) RootNode() *Node                                { return nil }
func (t *TreeScope) GetDocument() *Document                         { return nil }
func (t *TreeScope) ParentTreeScope() *TreeScope                    { return nil }
func (t *TreeScope) IsInclusiveAncestorTreeScopeOf(*TreeScope) bool { return false }
func (t *TreeScope) GetElementByID(id string) *Node                 { return nil }
func (t *TreeScope) AncestorInThisScope(n *Node) *Node              { return nil }

func (d *Document) TreeScope() *TreeScope        { return nil }
func (n *Node) TreeScope() *TreeScope            { return nil }
func (n *Node) OriginatingTreeScope() *TreeScope { return nil }
