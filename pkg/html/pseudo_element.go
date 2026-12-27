package html

// Pseudo-element nodes. Mirrors Blink PseudoElement (core/dom/pseudo_element.h
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), an Element that is not among
// its parent's children: the originating element owns it
// (Element::GetPseudoElement) and its parent is the originating element.
// louis14 creates one for a generated ::before or ::after box, to carry what
// style resolution keeps for an element across recalcs, its computed style and
// its animations, and for a ::backdrop box, which has a place of its own in
// the top layer (top_layer.go).

// pseudoElementNamePrefix starts a pseudo-element node's TagName, which is the
// pseudo-element's selector ("::before"), as PseudoElementTagName names it
// (core/dom/pseudo_element.cc:164-173 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const pseudoElementNamePrefix = "::"

// GetPseudoElement mirrors Element::GetPseudoElement(PseudoId)
// (core/dom/element.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): n's
// pseudo-element pseudoID ("before", "after", PseudoIDBackdrop), or nil when it
// has none.
func (n *Node) GetPseudoElement(pseudoID string) *Node {
	return n.pseudoElements[pseudoID]
}

// EnsurePseudoElement returns n's pseudo-element pseudoID, creating it when n
// has none. Mirrors the creation in Element::UpdatePseudoElement →
// PseudoElement::Create (core/dom/element.cc, core/dom/pseudo_element.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which style recalc runs when the
// pseudo-element's style generates a box.
func (n *Node) EnsurePseudoElement(pseudoID string) *Node {
	if pseudo := n.pseudoElements[pseudoID]; pseudo != nil {
		return pseudo
	}
	pseudo := &Node{Type: PseudoElementNode, TagName: pseudoElementNamePrefix + pseudoID, Parent: n}
	if n.pseudoElements == nil {
		n.pseudoElements = make(map[string]*Node)
	}
	n.pseudoElements[pseudoID] = pseudo
	return pseudo
}

// ClearPseudoElement removes n's pseudo-element pseudoID, cancelling its
// animations and taking it out of the top layer. Mirrors
// Element::UpdatePseudoElement's removal branch → PseudoElement::Dispose, whose
// RemovedFrom does both (core/dom/pseudo_element.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; Element::RemovedFrom,
// core/dom/element.cc:4781-4784 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (n *Node) ClearPseudoElement(pseudoID string) {
	pseudo := n.pseudoElements[pseudoID]
	if pseudo == nil {
		return
	}
	delete(n.pseudoElements, pseudoID)
	pseudo.removedFrom()
	pseudo.RemoveFromTopLayerImmediately()
	pseudo.Parent = nil
}

// ClearPseudoElements removes all of n's pseudo-elements, as
// Element::ClearPseudoElements does (core/dom/element.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for an element that stops being
// rendered.
func (n *Node) ClearPseudoElements() {
	for pseudoID := range n.pseudoElements {
		n.ClearPseudoElement(pseudoID)
	}
}

// IsPseudoElement mirrors Node::IsPseudoElement() (core/dom/node.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) IsPseudoElement() bool { return n.Type == PseudoElementNode }

// PseudoElementNameForEvents mirrors PseudoElement::PseudoElementNameForEvents
// (core/dom/pseudo_element.cc:296-325 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the pseudo-element's selector,
// for an event's pseudoElement attribute, and the empty string for an element
// that is not a pseudo-element.
func (n *Node) PseudoElementNameForEvents() string {
	if !n.IsPseudoElement() {
		return ""
	}
	return n.TagName
}

// OriginatingElement mirrors OriginatingElement
// (core/animation/animation.cc:287-292 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the element a pseudo-element
// belongs to, or n itself.
func (n *Node) OriginatingElement() *Node {
	if n.IsPseudoElement() {
		return n.Parent
	}
	return n
}
