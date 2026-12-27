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

// DisconnectContentFrame takes the content frame from owner, which was removed
// from its document or has no source any more: the document in it ends
// (Document.Shutdown) and is owner's no longer, so an owner that is inserted
// again gets another. Mirrors HTMLFrameOwnerElement::DisconnectContentFrame
// (core/html/html_frame_owner_element.cc:360-388), whose Frame::Detach shuts
// the document down, disconnects the owner (Frame::Detach,
// core/frame/frame.cc:112) and does the same for the frames in it first, all
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func (owner *Node) DisconnectContentFrame() {
	if owner.NestedDocument != nil {
		owner.NestedDocument.Shutdown()
		owner.NestedDocument = nil
	}
}

// Shutdown ends the document for good: its frame is gone, or has another
// document. The frames in it go first, then its script context, so that its
// animations send no event and settle no promise (Animation::ContextDestroyed,
// core/animation/animation.cc:2374-2379; AnimationPromise.IsContextDestroyed);
// then its styles are dropped and what is left of its CSS animations and
// transitions is cancelled. Mirrors
// LocalDOMWindow::FrameDestroyed (core/frame/local_dom_window.cc:1114-1147)
// and Document::Shutdown (core/dom/document.cc:3250), which detaches the
// layout tree, all @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func (d *Document) Shutdown() {
	d.ForEachFrameOwner((*Node).DisconnectContentFrame)
	d.NotifyContextDestroyed()
	d.Timeline().contextDestroyed = true
	if d.Root != nil {
		d.Root.removedFrom()
	}
}

// NotifyContextDestroyed ends the document's script context: its animation
// clock stands still between frames, and it queues no microtask or event.
// Mirrors ExecutionContext::NotifyContextDestroyed (core/execution_context/
// execution_context.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), after
// which no task, timer or callback of the context runs.
func (d *Document) NotifyContextDestroyed() {
	d.AnimationClock.SetAllowedToDynamicallyUpdateTime(false)
	d.HasListenerType = nil
	d.EnqueueMicrotask = nil
}
