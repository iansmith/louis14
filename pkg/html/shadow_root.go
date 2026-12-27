package html

import (
	"maps"
	"slices"
)

// ShadowRootMode mirrors Blink's ShadowRootMode (core/dom/shadow_root.h:57 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ShadowRootMode uint8

const (
	ShadowRootModeOpen ShadowRootMode = iota
	ShadowRootModeClosed
	ShadowRootModeUserAgent
)

// SlotAssignmentMode mirrors Blink's SlotAssignmentMode (core/dom/element.h:
// 214 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Named is the zero value
// because it is ShadowRootInit's default.
type SlotAssignmentMode uint8

const (
	SlotAssignmentModeNamed SlotAssignmentMode = iota
	SlotAssignmentModeManual
)

// ShadowRoot is a shadow tree's root and its tree scope. Mirrors Blink's
// ShadowRoot (core/dom/shadow_root.h:59-61 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which is both a
// DocumentFragment and a TreeScope: here the fragment is RootNode(), a node of
// type ShadowRootNode whose Children are the shadow tree. That node's Parent
// is nil and it is never one of the host's Children, so a walk over Children
// stays in one tree scope; the host is reached through Host() or
// Node.ParentOrShadowHostNode.
type ShadowRoot struct {
	TreeScope

	host               *Node
	mode               ShadowRootMode
	slotAssignmentMode SlotAssignmentMode
	// slotAssignment is nil until the root's slot assignment is first
	// asked for; see GetSlotAssignment.
	slotAssignment *SlotAssignment

	isDeclarativeShadowRoot bool
	delegatesFocus          bool
	serializable            bool
	clonable                bool
}

// ShadowRootInit mirrors the ShadowRootInit dictionary Element.attachShadow
// takes (core/dom/shadow_root_init.idl @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Mode is the IDL enum's string,
// "open" or "closed". customElementRegistry and referenceTarget are not
// ported.
type ShadowRootInit struct {
	Mode           string
	DelegatesFocus bool
	SlotAssignment SlotAssignmentMode
	Serializable   bool
	Clonable       bool
}

// Host mirrors ShadowRoot::host (core/dom/shadow_root.h:81-84 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *ShadowRoot) Host() *Node { return s.host }

// GetMode, IsOpen and IsUserAgent mirror core/dom/shadow_root.h:85-89 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func (s *ShadowRoot) GetMode() ShadowRootMode { return s.mode }
func (s *ShadowRoot) IsOpen() bool            { return s.mode == ShadowRootModeOpen }
func (s *ShadowRoot) IsUserAgent() bool       { return s.mode == ShadowRootModeUserAgent }

// GetSlotAssignmentMode, IsNamedSlotting and IsManualSlotting mirror
// core/dom/shadow_root.h:160-170 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func (s *ShadowRoot) GetSlotAssignmentMode() SlotAssignmentMode { return s.slotAssignmentMode }
func (s *ShadowRoot) IsNamedSlotting() bool {
	return s.slotAssignmentMode == SlotAssignmentModeNamed
}
func (s *ShadowRoot) IsManualSlotting() bool {
	return s.slotAssignmentMode == SlotAssignmentModeManual
}

// GetSlotAssignment returns the root's slot assignment, creating it the
// first time. Mirrors ShadowRoot::GetSlotAssignment and EnsureSlotAssignment
// (core/dom/shadow_root.h:118-121, core/dom/shadow_root.cc:118-122 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *ShadowRoot) GetSlotAssignment() *SlotAssignment {
	if s.slotAssignment == nil {
		s.slotAssignment = &SlotAssignment{owner: s}
	}
	return s.slotAssignment
}

// HasSlotAssignment mirrors ShadowRoot::HasSlotAssignment
// (core/dom/shadow_root.h:123 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Blink creates the slot assignment when a slot is first inserted in the
// root; here it exists once Document.RecalcSlotAssignments, or a caller of
// GetSlotAssignment, has reached the root, whether or not it has a slot.
func (s *ShadowRoot) HasSlotAssignment() bool { return s.slotAssignment != nil }

// AssignedSlotFor returns the slot of the root that n, a child of the host,
// would be assigned to as the shadow tree is now. Mirrors
// ShadowRoot::AssignedSlotFor (core/dom/shadow_root.cc:124-128 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *ShadowRoot) AssignedSlotFor(n *Node) *Node {
	return s.GetSlotAssignment().FindSlot(n)
}

// IsDeclarativeShadowRoot mirrors core/dom/shadow_root.h:178 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b: whether the parser made the root
// from a <template shadowrootmode>, which a later attachShadow may then
// reuse. AttachDeclarativeShadowRoot sets it and AttachShadow clears it.
func (s *ShadowRoot) IsDeclarativeShadowRoot() bool { return s.isDeclarativeShadowRoot }

// DelegatesFocus, Serializable and Clonable mirror ShadowRoot::
// delegatesFocus, serializable and clonable (core/dom/shadow_root.h:91-94,
// :154 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Clonable decides whether
// CloneNode copies the root; the other two are stored for the IDL
// attributes only.
func (s *ShadowRoot) DelegatesFocus() bool { return s.delegatesFocus }
func (s *ShadowRoot) Serializable() bool   { return s.serializable }
func (s *ShadowRoot) Clonable() bool       { return s.clonable }

// IsShadowRoot mirrors Node::IsShadowRoot (core/dom/node.h:542-548 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) IsShadowRoot() bool { return n.Type == ShadowRootNode }

// IsDocumentFragment mirrors Node::IsDocumentFragment (core/dom/node.h:
// 408-410 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a shadow root is a
// DocumentFragment too, so inserting one inserts its children.
func (n *Node) IsDocumentFragment() bool {
	return n.Type == DocumentFragmentNode || n.Type == ShadowRootNode
}

// AsShadowRoot returns the ShadowRoot n is the node of, or nil: Blink's
// DynamicTo<ShadowRoot>(node).
func (n *Node) AsShadowRoot() *ShadowRoot {
	if n.Type != ShadowRootNode {
		return nil
	}
	return n.shadowRoot
}

// GetShadowRoot returns the shadow root attached to n, or nil. Mirrors
// Node::GetShadowRoot (core/dom/shadow_root.h:268-270 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) GetShadowRoot() *ShadowRoot {
	if n.Type != ElementNode {
		return nil
	}
	return n.shadowRoot
}

// OpenShadowRoot is the root Element.shadowRoot exposes: the element's root
// when it is open. Mirrors Element::OpenShadowRoot (core/dom/element.cc:
// 7829-7832 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) OpenShadowRoot() *ShadowRoot {
	if root := n.GetShadowRoot(); root != nil && root.IsOpen() {
		return root
	}
	return nil
}

// AuthorShadowRoot mirrors Element::AuthorShadowRoot (core/dom/element.cc:
// 7842-7848 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) AuthorShadowRoot() *ShadowRoot {
	if root := n.GetShadowRoot(); root != nil && !root.IsUserAgent() {
		return root
	}
	return nil
}

// UserAgentShadowRoot mirrors Element::UserAgentShadowRoot (core/dom/
// element.cc:7850-7854 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// asserts that the element's root, if any, is a user-agent one; an author
// root is not returned here.
func (n *Node) UserAgentShadowRoot() *ShadowRoot {
	if root := n.GetShadowRoot(); root != nil && root.IsUserAgent() {
		return root
	}
	return nil
}

// ContainingShadowRoot returns the shadow root of the shadow tree n is in
// (n's own for a shadow root's node), or nil. Mirrors
// Node::ContainingShadowRoot (core/dom/node.cc:2130-2133 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) ContainingShadowRoot() *ShadowRoot {
	return n.TreeRoot().AsShadowRoot()
}

// ParentElementShadowRoot mirrors Node::ParentElementShadowRoot
// (core/dom/node.cc:2109-2112 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) ParentElementShadowRoot() *ShadowRoot {
	if n.Parent == nil {
		return nil
	}
	return n.Parent.GetShadowRoot()
}

// OwnerShadowHost mirrors Node::OwnerShadowHost (core/dom/node.cc:2124-2128
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) OwnerShadowHost() *Node {
	if root := n.ContainingShadowRoot(); root != nil {
		return root.host
	}
	return nil
}

// ParentOrShadowHostNode returns n's parent, or for a shadow root's node its
// host. Mirrors Node::ParentOrShadowHostNode (core/dom/node.h:1465-1469 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) ParentOrShadowHostNode() *Node {
	if root := n.AsShadowRoot(); root != nil {
		return root.host
	}
	return n.Parent
}

// ParentOrShadowHostElement mirrors Node::ParentOrShadowHostElement
// (core/dom/node.cc:2154-2163 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// the parent element, the host when the parent is a shadow root, and nil
// when the parent is the document.
func (n *Node) ParentOrShadowHostElement() *Node {
	parent := n.ParentOrShadowHostNode()
	if parent == nil {
		return nil
	}
	if root := parent.AsShadowRoot(); root != nil {
		return root.host
	}
	return parent.asElement()
}

// IsInShadowTree mirrors Node::IsInShadowTree (core/dom/node.h:817 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); true for a shadow root's node.
func (n *Node) IsInShadowTree() bool { return n.ContainingShadowRoot() != nil }

// IsInUserAgentShadowRoot mirrors Node::IsInUserAgentShadowRoot
// (core/dom/shadow_root.h:264-266 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) IsInUserAgentShadowRoot() bool {
	root := n.ContainingShadowRoot()
	return root != nil && root.IsUserAgent()
}

// IsChildOfShadowHost mirrors Node::IsChildOfShadowHost (core/dom/node.cc:
// 2114-2116 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) IsChildOfShadowHost() bool { return n.ParentElementShadowRoot() != nil }

// IsShadowIncludingInclusiveAncestorOf reports whether n is other or an
// ancestor of it across shadow boundaries, which Contains does not cross.
// Mirrors Node::IsShadowIncludingInclusiveAncestorOf (core/dom/node.cc:
// 1841-1868 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which compares the
// tree scopes each node caches; this climbs from other instead.
func (n *Node) IsShadowIncludingInclusiveAncestorOf(other *Node) bool {
	for ; other != nil; other = other.ParentOrShadowHostNode() {
		if other == n {
			return true
		}
	}
	return false
}

// IsValidShadowHostName reports whether an element with this local name can
// host a shadow root without being a custom element. Mirrors
// IsValidShadowHostName (core/dom/element.cc:623-645 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsValidShadowHostName(localName string) bool {
	switch localName {
	case "article", "aside", "blockquote", "body", "div", "footer",
		"h1", "h2", "h3", "h4", "h5", "h6",
		"header", "nav", "main", "p", "section", "span":
		return true
	}
	return false
}

// CanAttachShadowRoot mirrors Element::CanAttachShadowRoot (core/dom/
// element.cc:7505-7518 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A valid
// shadow host name is matched by local name, whatever the namespace: Blink's
// ShadowRootNamespaceCheck is off at that SHA and at
// feb46ee808abee961e9321277b70b55697d3f8ad. Blink's IsCustomElement() is
// true for an element created with a valid custom element name in the HTML
// namespace, whatever is defined (CustomElement::ShouldCreateCustomElement,
// core/html/custom/custom_element.cc:91-94 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which is all louis14 can tell
// without a custom element registry. A node that is not an element cannot
// host a shadow root.
func (n *Node) CanAttachShadowRoot() bool {
	if n.Type != ElementNode {
		return false
	}
	isCustomElement := n.namespaceURI == "" && CustomElementIsValidName(n.TagName)
	return isCustomElement || IsValidShadowHostName(n.LocalName())
}

// ErrorMessageForAttachShadow validates attaching a shadow root of the given
// mode ("open" or "closed", ASCII case-insensitively) to n, for the parser's
// declarative attach or for attachShadow. It returns the parsed mode and the
// message of the NotSupportedError to report, empty when the attach may go
// ahead. Mirrors Element::ErrorMessageForAttachShadow (core/dom/element.cc:
// 7520-7583 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: a
// custom element definition's disabledFeatures (:7537-7553), which needs a
// registry. Blink CHECKs that only a declarative attach passes an invalid
// mode (IDL conversion rejects it for attachShadow); here either gets the
// message.
func (n *Node) ErrorMessageForAttachShadow(mode string, forDeclarative bool) (ShadowRootMode, string) {
	if !n.CanAttachShadowRoot() {
		return 0, "This element does not support attachShadow"
	}
	var modeOut ShadowRootMode
	switch {
	case equalIgnoringASCIICase(mode, "open"):
		modeOut = ShadowRootModeOpen
	case equalIgnoringASCIICase(mode, "closed"):
		modeOut = ShadowRootModeClosed
	default:
		return 0, `Invalid declarative shadowrootmode attribute value. Valid values are "open" and "closed".`
	}
	if root := n.GetShadowRoot(); root != nil {
		if forDeclarative {
			return modeOut, "A second declarative shadow root cannot be created on a host."
		}
		if !root.isDeclarativeShadowRoot {
			return modeOut, "Shadow root cannot be created on a host which already hosts a shadow tree."
		}
	}
	return modeOut, ""
}

// equalIgnoringASCIICase is WTF's EqualIgnoringAsciiCase, as
// Element::ErrorMessageForAttachShadow calls it (core/dom/element.cc:
// 7557-7559 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), for an
// all-lowercase ASCII keyword: only ASCII letters fold, where
// strings.EqualFold also folds U+017F to "s" and U+212A to "k".
func equalIgnoringASCIICase(s, lowerKeyword string) bool {
	if len(s) != len(lowerKeyword) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lowerKeyword[i] {
			return false
		}
	}
	return true
}

// ShadowRoots returns the shadow roots of the document's connected hosts in
// shadow-including tree order: a host's root, then the roots in its shadow
// tree, then those under its children. No Blink analog: Blink reaches shadow
// roots through per-node dirty bits; louis14 has no mutation hooks, so a pass
// that must visit every shadow tree asks for them. Nor is it gated on Blink's
// Document::MayContainShadowRoots (core/dom/document.h:1896 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): Blink sets that flag on a
// document a host is adopted into as well, which louis14 cannot see.
func (d *Document) ShadowRoots() []*ShadowRoot {
	if d.Root == nil {
		return nil
	}
	var roots []*ShadowRoot
	var walk func(n *Node)
	walk = func(n *Node) {
		if root := n.AsShadowRoot(); root != nil {
			roots = append(roots, root)
		}
		n.ForEachShadowIncludingChild(walk)
	}
	walk(d.Root)
	return roots
}

// ForEachShadowIncludingChild calls fn on the root node of n's shadow tree,
// when n hosts one, and then on each of n's children: one level of a walk in
// shadow-including tree order
// (https://dom.spec.whatwg.org/#concept-shadow-including-tree-order).
func (n *Node) ForEachShadowIncludingChild(fn func(*Node)) {
	if root := n.GetShadowRoot(); root != nil {
		fn(root.rootNode)
	}
	for _, c := range n.Children {
		fn(c)
	}
}

// AttachShadow attaches a shadow root to host, an element of this document,
// as Element.attachShadow does.
// It returns the root, or nil and the message of the NotSupportedError
// DOMException to throw. Mirrors Element::attachShadow (core/dom/element.cc:
// 7585-7675 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the custom element
// registry and reference target members are not ported.
func (d *Document) AttachShadow(host *Node, init ShadowRootInit) (*ShadowRoot, string) {
	mode, message := host.ErrorMessageForAttachShadow(init.Mode, false)
	if message != "" {
		return nil, message
	}
	// An existing root is declarative here; its mode must be the requested
	// one.
	if existing := host.GetShadowRoot(); existing != nil && existing.mode != mode {
		return nil, "The requested mode does not match the existing declarative shadow root's mode"
	}
	root := d.attachShadowRootInternal(host, mode, init.DelegatesFocus, init.SlotAssignment, init.Serializable, init.Clonable)
	// Not declarative any more, so that a later attachShadow fails.
	root.isDeclarativeShadowRoot = false
	return root, ""
}

// AttachDeclarativeShadowRoot attaches the shadow root a <template
// shadowrootmode=mode> in host declares, and reports whether it did; Blink
// logs the error message to the console when it does not. Mirrors
// Element::AttachDeclarativeShadowRoot (core/dom/element.cc:7677-7736 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the scoped custom element
// registry and adopted style sheet steps are not ported.
func (d *Document) AttachDeclarativeShadowRoot(host *Node, mode string, delegatesFocus bool, slotAssignment SlotAssignmentMode, serializable, clonable bool) bool {
	shadowRootMode, message := host.ErrorMessageForAttachShadow(mode, true)
	if message != "" {
		return false
	}
	root := d.attachShadowRootInternal(host, shadowRootMode, delegatesFocus, slotAssignment, serializable, clonable)
	root.isDeclarativeShadowRoot = true
	return true
}

// attachShadowRootInternal attaches an open or closed shadow root to host,
// which the caller has validated (ErrorMessageForAttachShadow). A host that
// already has a root has a declarative one: its children are removed and it
// is returned as it is. Mirrors Element::AttachShadowRootInternal
// (core/dom/element.cc:7744-7817 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// It is not exported: without that validation it would empty any root the
// host has (Blink asserts the root is declarative, :7774).
func (d *Document) attachShadowRootInternal(host *Node, mode ShadowRootMode, delegatesFocus bool, slotAssignment SlotAssignmentMode, serializable, clonable bool) *ShadowRoot {
	if root := host.GetShadowRoot(); root != nil {
		d.RemoveChildren(root.rootNode)
		return root
	}
	root := createAndAttachShadowRoot(host, mode, slotAssignment)
	root.delegatesFocus = delegatesFocus
	root.serializable = serializable
	root.clonable = clonable
	return root
}

// createAndAttachShadowRoot makes a shadow root and attaches it to host,
// which must not have one. Mirrors Element::CreateAndAttachShadowRoot
// (core/dom/element.cc:6615-6650 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// private there too: the host's children leave the flat tree as the root is
// set (Node.RemovedFromFlatTree); whether a slot takes them back is the next
// slot assignment's business. Blink does that only for a host in an active document; here it
// runs for every host, since the children of any other host hold none of
// that state.
// Blink also records the parent tree scope and its document on the root;
// TreeScope.ParentTreeScope and GetDocument compute them instead.
func createAndAttachShadowRoot(host *Node, mode ShadowRootMode, slotAssignment SlotAssignmentMode) *ShadowRoot {
	for _, child := range host.Children {
		child.RemovedFromFlatTree()
	}
	return newShadowRoot(host, mode, slotAssignment)
}

// newShadowRoot makes a shadow root with its node and tree scope and sets it
// as host's root. host must be an element: on a shadow root's node the field
// set here is the ShadowRoot the node is.
func newShadowRoot(host *Node, mode ShadowRootMode, slotAssignment SlotAssignmentMode) *ShadowRoot {
	root := &ShadowRoot{host: host, mode: mode, slotAssignmentMode: slotAssignment}
	node := &Node{Type: ShadowRootNode, shadowRoot: root}
	root.rootNode = node
	node.treeScope = &root.TreeScope
	host.shadowRoot = root
	return root
}

// CreateUserAgentShadowRoot attaches a user-agent shadow root to host.
// Unlike attachShadow it takes any element. Mirrors
// Element::CreateUserAgentShadowRoot (core/dom/element.cc:7738-7742 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which asserts that the host has
// no shadow root; a host that has one keeps it and gets nil, and so does a
// node that is not an element.
func (d *Document) CreateUserAgentShadowRoot(host *Node, slotAssignment SlotAssignmentMode) *ShadowRoot {
	if host.Type != ElementNode || host.shadowRoot != nil {
		return nil
	}
	return createAndAttachShadowRoot(host, ShadowRootModeUserAgent, slotAssignment)
}

// EnsureUserAgentShadowRoot returns host's user-agent shadow root, creating
// it the first time. Mirrors Element::EnsureUserAgentShadowRoot
// (core/dom/element.cc:7856-7865 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// whose DidAddUserAgentShadowRoot hook, where an element class fills its new
// root, is the caller's to do here. A host with an author's root keeps it
// and gets nil (Blink CHECKs the root's mode). An existing user-agent root
// is returned whatever slotAssignment says (Blink CHECKs that they agree).
func (d *Document) EnsureUserAgentShadowRoot(host *Node, slotAssignment SlotAssignmentMode) *ShadowRoot {
	if root := host.UserAgentShadowRoot(); root != nil {
		return root
	}
	return d.CreateUserAgentShadowRoot(host, slotAssignment)
}

// scheduledShadowTreeCreation is what the document keeps for an element
// waiting for its user-agent shadow tree: the function that makes the tree,
// and a number that grows with each element scheduled.
type scheduledShadowTreeCreation struct {
	ensureShadowSubtree func(d *Document, element *Node)
	order               int
}

// ScheduleShadowTreeCreation has the next style pass make element's
// user-agent shadow tree by calling ensureShadowSubtree, before it assigns
// slots: the tree can hold slots for element's children. Mirrors
// Document::ScheduleShadowTreeCreation (core/dom/document.cc:10090-10092 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which adds an HTMLInputElement
// to a set and later calls its EnsureShadowSubtree. An element not connected
// to d when the pass runs is dropped (see
// ProcessScheduledShadowTreeCreationsNow): schedule it again when it is
// inserted, as HTMLInputElement::InsertedInto does
// (core/html/forms/html_input_element.cc:1881-1892 @ the same SHA).
//
// No Blink analog for the function argument: html.Node has no element
// classes, so the caller passes what Blink's virtual call would reach. An
// element already scheduled keeps its place and takes the new function. The
// function must do nothing for an element that already has its tree, and
// should capture nothing large: the document holds it until the pass.
//
// No Blink analog for the order: Blink's set is unordered; this makes the
// trees in the order of scheduling so that a pass is reproducible.
func (d *Document) ScheduleShadowTreeCreation(element *Node, ensureShadowSubtree func(d *Document, element *Node)) {
	if d.elementsNeedingShadowTree == nil {
		d.elementsNeedingShadowTree = make(map[*Node]scheduledShadowTreeCreation)
	}
	scheduled, ok := d.elementsNeedingShadowTree[element]
	if !ok {
		scheduled.order = d.nextShadowTreeCreationOrder
		d.nextShadowTreeCreationOrder++
	}
	scheduled.ensureShadowSubtree = ensureShadowSubtree
	d.elementsNeedingShadowTree[element] = scheduled
}

// UnscheduleShadowTreeCreation takes element out of what
// ScheduleShadowTreeCreation scheduled. Mirrors
// Document::UnscheduleShadowTreeCreation (core/dom/document.cc:10094-10096 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). As there, it does not reach the
// trees a running ProcessScheduledShadowTreeCreationsNow is making.
func (d *Document) UnscheduleShadowTreeCreation(element *Node) {
	delete(d.elementsNeedingShadowTree, element)
}

// ProcessScheduledShadowTreeCreationsNow makes the shadow trees scheduled
// with ScheduleShadowTreeCreation. An element scheduled while it runs waits
// for the next call. Run it before Document.RecalcSlotAssignments. Mirrors
// Document::ProcessScheduledShadowTreeCreationsNow (core/dom/document.cc:
// 10117-10126 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the first step
// of Document::UpdateStyleAndLayoutTreeForThisDocument (:2616 @ the same
// SHA). Here that is layout's style phase; css.ApplyStylesToDocument on its
// own does not run it.
//
// An element that is no longer connected to the document gets no tree and
// is no longer scheduled. No Blink analog for the check: Blink unschedules
// an element as it is removed (HTMLInputElement::RemovedFrom, core/html/
// forms/html_input_element.cc:1915-1925 @ the same SHA), and html.Node has
// no removal hook that knows its document.
//
// The trees of the input buttons need no scheduling
// (updateTextButtonShadowTrees).
func (d *Document) ProcessScheduledShadowTreeCreationsNow() {
	d.updateTextButtonShadowTrees()
	if len(d.elementsNeedingShadowTree) == 0 {
		return
	}
	elementsNeedingShadowTree := d.elementsNeedingShadowTree
	d.elementsNeedingShadowTree = nil
	elements := slices.SortedFunc(maps.Keys(elementsNeedingShadowTree), func(a, b *Node) int {
		return elementsNeedingShadowTree[a].order - elementsNeedingShadowTree[b].order
	})
	for _, element := range elements {
		if d.isConnected(element) {
			elementsNeedingShadowTree[element].ensureShadowSubtree(d, element)
		}
	}
}
