package html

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
// DocumentFragment and a TreeScope.
type ShadowRoot struct {
	TreeScope

	host               *Node
	mode               ShadowRootMode
	slotAssignmentMode SlotAssignmentMode

	isDeclarativeShadowRoot bool
	delegatesFocus          bool
	serializable            bool
	clonable                bool
}

// ShadowRootInit mirrors the ShadowRootInit dictionary Element.attachShadow
// takes (core/dom/shadow_root_init.idl @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ShadowRootInit struct {
	Mode           string
	DelegatesFocus bool
	SlotAssignment SlotAssignmentMode
	Serializable   bool
	Clonable       bool
}

func (s *ShadowRoot) Node() *Node                               { return nil }
func (s *ShadowRoot) Host() *Node                               { return nil }
func (s *ShadowRoot) GetMode() ShadowRootMode                   { return 0 }
func (s *ShadowRoot) IsOpen() bool                              { return false }
func (s *ShadowRoot) IsUserAgent() bool                         { return false }
func (s *ShadowRoot) GetSlotAssignmentMode() SlotAssignmentMode { return 0 }
func (s *ShadowRoot) IsNamedSlotting() bool                     { return false }
func (s *ShadowRoot) IsManualSlotting() bool                    { return false }
func (s *ShadowRoot) IsDeclarativeShadowRoot() bool             { return false }
func (s *ShadowRoot) DelegatesFocus() bool                      { return false }
func (s *ShadowRoot) Serializable() bool                        { return false }
func (s *ShadowRoot) Clonable() bool                            { return false }

func (n *Node) IsShadowRoot() bool                              { return false }
func (n *Node) IsDocumentFragment() bool                        { return false }
func (n *Node) AsShadowRoot() *ShadowRoot                       { return nil }
func (n *Node) GetShadowRoot() *ShadowRoot                      { return nil }
func (n *Node) OpenShadowRoot() *ShadowRoot                     { return nil }
func (n *Node) AuthorShadowRoot() *ShadowRoot                   { return nil }
func (n *Node) UserAgentShadowRoot() *ShadowRoot                { return nil }
func (n *Node) ContainingShadowRoot() *ShadowRoot               { return nil }
func (n *Node) ParentElementShadowRoot() *ShadowRoot            { return nil }
func (n *Node) OwnerShadowHost() *Node                          { return nil }
func (n *Node) ParentOrShadowHostNode() *Node                   { return nil }
func (n *Node) ParentOrShadowHostElement() *Node                { return nil }
func (n *Node) IsInShadowTree() bool                            { return false }
func (n *Node) IsInUserAgentShadowRoot() bool                   { return false }
func (n *Node) IsChildOfShadowHost() bool                       { return false }
func (n *Node) IsShadowIncludingInclusiveAncestorOf(*Node) bool { return false }
func (n *Node) CanAttachShadowRoot() bool                       { return false }
func (n *Node) ErrorMessageForAttachShadow(mode string, forDeclarative bool) (ShadowRootMode, string) {
	return 0, ""
}

func IsValidShadowHostName(localName string) bool { return false }

func (d *Document) MayContainShadowRoots() bool { return false }
func (d *Document) ShadowRoots() []*ShadowRoot  { return nil }
func (d *Document) AttachShadow(host *Node, init ShadowRootInit) (*ShadowRoot, string) {
	return nil, ""
}
func (d *Document) AttachDeclarativeShadowRoot(host *Node, mode string, delegatesFocus bool, slotAssignment SlotAssignmentMode, serializable, clonable bool) bool {
	return false
}
func (d *Document) EnsureUserAgentShadowRoot(host *Node, slotAssignment SlotAssignmentMode) *ShadowRoot {
	return nil
}
func (d *Document) AttachShadowRootInternal(host *Node, mode ShadowRootMode, delegatesFocus bool, slotAssignment SlotAssignmentMode, serializable, clonable bool) *ShadowRoot {
	return nil
}
func (d *Document) CreateUserAgentShadowRoot(host *Node, slotAssignment SlotAssignmentMode) *ShadowRoot {
	return nil
}
