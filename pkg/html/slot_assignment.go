package html

// SlotAssignment is a stub for the RED commit (core/dom/slot_assignment.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type SlotAssignment struct{}

func (s *ShadowRoot) GetSlotAssignment() *SlotAssignment { return &SlotAssignment{} }
func (s *ShadowRoot) HasSlotAssignment() bool            { return false }
func (s *ShadowRoot) AssignedSlotFor(n *Node) *Node      { return nil }

func (a *SlotAssignment) Slots() []*Node                           { return nil }
func (a *SlotAssignment) FindSlot(n *Node) *Node                   { return nil }
func (a *SlotAssignment) FindSlotByName(name string) *Node         { return nil }
func (a *SlotAssignment) FindHostChildBySlotName(name string) bool { return false }
func (a *SlotAssignment) RecalcAssignment()                        {}
