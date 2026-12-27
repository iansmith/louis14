package html

// ForEachFrameOwner calls visit for each element of the document, its shadow
// trees included, that a layout pass loaded a content document into
// (Node.NestedDocument), in tree order: the child frames of the document's
// frame. Stands in for the walk of FrameTree::FirstChild and ::NextSibling
// in LocalFrameView::ForAllChildLocalFrameViews
// (core/frame/local_frame_view.cc:459 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :384 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 has no frame tree.
func (d *Document) ForEachFrameOwner(visit func(owner *Node)) {
	if d.Root != nil {
		d.Root.forEachFrameOwner(visit)
	}
}

func (n *Node) forEachFrameOwner(visit func(owner *Node)) {
	if n.NestedDocument != nil {
		visit(n)
	}
	n.ForEachShadowIncludingChild(func(child *Node) { child.forEachFrameOwner(visit) })
}

// DisplayNoneChangedForFrame is told that the document's frame is not
// displayed: its elements have no style any more, so what they stored is
// dropped, their CSS animations and transitions are cancelled, and the style
// they get when the frame is shown again is their first. Mirrors
// Document::DisplayNoneChangedForFrame (core/dom/document.cc:3632-3646 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose style recalc finds a
// LayoutView that cannot have children (LayoutView::CanHaveChildren,
// core/layout/layout_view.cc:279-303, same SHA) and detaches the document's
// styles. Unlike Blink's it may be called again while the frame stays
// hidden, and does nothing then. The documents of the frames in it are not
// displayed either.
func (d *Document) DisplayNoneChangedForFrame() {
	if d.Root != nil {
		d.Root.removedFrom()
	}
	d.ForEachFrameOwner(func(owner *Node) { owner.NestedDocument.DisplayNoneChangedForFrame() })
}
