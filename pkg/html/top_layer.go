package html

import "slices"

// This file is the top layer of a document: the elements whose boxes are
// children of the LayoutView and paint over the rest of the document, in the
// order they were added. It mirrors the top layer of Document
// (core/dom/document.cc:8749-8885 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// An element with a ::backdrop has it in the list, right before itself.
//
// Of what puts an element in the top layer in Blink, popovers do here
// (pkg/js/html_element_popover.go). louis14 has no HTMLDialogElement's
// showModal(), and no fullscreen API.

// TopLayerReason is the API that put an element in the top layer
// (Document::TopLayerReason, core/dom/document.h:1748-1752 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type TopLayerReason uint8

const (
	TopLayerReasonFullscreen TopLayerReason = iota
	TopLayerReasonDialog
	TopLayerReasonPopover
)

// topLayerPendingRemoval is an element that leaves the top layer once its
// overlay computes to none (Document::TopLayerPendingRemoval,
// core/dom/document.h:3064-3072 @ feb46ee808abee961e9321277b70b55697d3f8ad).
type topLayerPendingRemoval struct {
	element *Node
	reason  TopLayerReason
}

// PseudoIDBackdrop is the pseudo id of ::backdrop (Node.GetPseudoElement).
const PseudoIDBackdrop = "backdrop"

// IsInTopLayer reports whether n is in the top layer of its document
// (Element::IsInTopLayer, core/dom/element.h:1698 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) IsInTopLayer() bool { return n.topLayerDocument != nil }

// TopLayerElements returns the top layer, its topmost element last
// (Document::TopLayerElements, core/dom/document.h:1755-1757 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *Document) TopLayerElements() []*Node { return d.topLayerElements }

// AddToTopLayer adds element to the top of the top layer, or, when before is
// not nil, right before that element, which only its ::backdrop is. An element
// that is to be removed moves to the top; one that stays keeps its place.
// Mirrors Document::AddToTopLayer (core/dom/document.cc:8749-8794 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *Document) AddToTopLayer(element, before *Node) {
	if element.IsInTopLayer() {
		if _, scheduled := d.IsScheduledForTopLayerRemoval(element); !scheduled {
			return
		}
		element.RemoveFromTopLayerImmediately()
	}
	position := len(d.topLayerElements)
	if before != nil {
		position = slices.Index(d.topLayerElements, before)
	}
	d.topLayerElements = slices.Insert(d.topLayerElements, position, element)
	element.topLayerDocument = d
	if backdrop := element.GetPseudoElement(PseudoIDBackdrop); backdrop != nil {
		d.AddToTopLayer(backdrop, element)
	}
}

// ScheduleForTopLayerRemoval makes element leave the top layer at the style
// recalc that computes its overlay to none, which a transition of overlay
// puts off. Mirrors Document::ScheduleForTopLayerRemoval
// (core/dom/document.cc:8796-8817 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *Document) ScheduleForTopLayerRemoval(element *Node, reason TopLayerReason) {
	if !element.IsInTopLayer() {
		return
	}
	if _, scheduled := d.IsScheduledForTopLayerRemoval(element); !scheduled {
		d.topLayerElementsPendingRemoval = append(d.topLayerElementsPendingRemoval, topLayerPendingRemoval{element, reason})
	}
}

// IsScheduledForTopLayerRemoval reports whether element is to leave the top
// layer, and what had put it there. Mirrors
// Document::IsScheduledForTopLayerRemoval (core/dom/document.cc:8877-8885 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *Document) IsScheduledForTopLayerRemoval(element *Node) (TopLayerReason, bool) {
	for _, pending := range d.topLayerElementsPendingRemoval {
		if pending.element == element {
			return pending.reason, true
		}
	}
	return 0, false
}

// RemoveFinishedTopLayerElements removes from the top layer the elements
// scheduled for it whose overlay computes to none, or that have no computed
// style: those overlayIsAuto is false for. Mirrors
// Document::RemoveFinishedTopLayerElements (core/dom/document.cc:8819-8841 @
// feb46ee808abee961e9321277b70b55697d3f8ad), which every style update ends
// with.
func (d *Document) RemoveFinishedTopLayerElements(overlayIsAuto func(element *Node) bool) {
	for _, pending := range slices.Clone(d.topLayerElementsPendingRemoval) {
		if !overlayIsAuto(pending.element) {
			pending.element.RemoveFromTopLayerImmediately()
		}
	}
}

// RemoveFromTopLayerImmediately removes n, and its ::backdrop, from the top
// layer it is in, if any. Mirrors Document::RemoveFromTopLayerImmediately
// (core/dom/document.cc:8843-8875 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (n *Node) RemoveFromTopLayerImmediately() {
	d := n.topLayerDocument
	if d == nil {
		return
	}
	d.topLayerElements = slices.DeleteFunc(d.topLayerElements, func(e *Node) bool { return e == n })
	d.topLayerElementsPendingRemoval = slices.DeleteFunc(d.topLayerElementsPendingRemoval,
		func(pending topLayerPendingRemoval) bool { return pending.element == n })
	n.topLayerDocument = nil
	if backdrop := n.GetPseudoElement(PseudoIDBackdrop); backdrop != nil {
		backdrop.RemoveFromTopLayerImmediately()
	}
}

// removeSubtreeFromTopLayer removes from the top layer the elements in the
// subtree of removed, which is being removed from the document
// (Element::RemovedFrom, core/dom/element.cc:4781-4784 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *Document) removeSubtreeFromTopLayer(removed *Node) {
	for _, element := range slices.Clone(d.topLayerElements) {
		if removed.IsShadowIncludingInclusiveAncestorOf(element) {
			element.RemoveFromTopLayerImmediately()
		}
	}
}

// IsPopoverInTopLayer reports whether n is a popover in the top layer, open
// or on its way out, which is what :-internal-popover-in-top-layer matches.
// Mirrors Element::IsPopoverInTopLayer (core/dom/element.cc:1914-1931 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (n *Node) IsPopoverInTopLayer() bool {
	if !n.IsInTopLayer() || n.PopoverData == nil {
		return false
	}
	if n.IsPopoverOpen {
		return true
	}
	reason, scheduled := n.topLayerDocument.IsScheduledForTopLayerRemoval(n)
	return scheduled && reason == TopLayerReasonPopover
}
