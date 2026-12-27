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

// DisconnectContentFrame takes the content document from owner, which has no
// source any more or is about to get another document: the document ends
// (Document.Shutdown) and is owner's no longer. Mirrors
// HTMLFrameOwnerElement::DisconnectContentFrame
// (core/html/html_frame_owner_element.cc:360-388 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (owner *Node) DisconnectContentFrame() {
	if owner.NestedDocument != nil {
		owner.NestedDocument.Shutdown()
		owner.NestedDocument = nil
	}
}

// shutdownContentFrames ends the documents of the frames in n's subtree, n's
// own included, when n is removed.
//
// Divergence: Blink disconnects each owner from its frame
// (ChildFrameDisconnector, core/dom/child_frame_disconnector.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and loads a new document into a
// new frame when the owner is inserted again. louis14 loads a frame only in a
// layout pass, and the scripts of one only while the page loads, so an owner
// keeps its document, and has it at once when it is inserted again.
func (n *Node) shutdownContentFrames() {
	n.forEachFrameOwner(func(owner *Node) { owner.NestedDocument.Shutdown() })
}

// Shutdown ends what runs in the document, whose frame was removed or gets
// another document. The frames in it go first, then its execution context, so
// that its animations send no event and settle no promise; then its styles are
// dropped, which cancels its CSS animations and transitions, and it lets go of
// its timeline, which nothing services any more. Mirrors
// LocalDOMWindow::FrameDestroyed (core/frame/local_dom_window.cc:1114-1147)
// and Document::Shutdown (core/dom/document.cc:3250), which detaches the
// layout tree, both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// Unlike Blink's, the document may be shown again (shutdownContentFrames): it
// has another execution context and timeline then, for new animations.
func (d *Document) Shutdown() {
	d.ForEachFrameOwner(func(owner *Node) { owner.NestedDocument.Shutdown() })
	d.GetExecutionContext().destroyed = true
	d.animationFrameEvents = nil
	if d.Root != nil {
		d.Root.removedFrom()
	}
	// Nothing lists these animations again, and script of another document
	// that holds one is not to keep the engine of this one's.
	for _, animation := range d.Timeline().GetAnimations() {
		animation.ScriptObject = nil
	}
	d.timeline = nil
}

// ExecutionContext is what the scripts, timers and animations of a document
// run in, until the document is shut down (Document.Shutdown). Mirrors
// ExecutionContext (core/execution_context/execution_context.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), a document's LocalDOMWindow, as
// far as its end goes. A nil one, that of an animation with no timeline, does
// not end.
type ExecutionContext struct{ destroyed bool }

// IsContextDestroyed mirrors ContextLifecycleNotifier::IsContextDestroyed
// (platform/context_lifecycle_notifier.h:26 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *ExecutionContext) IsContextDestroyed() bool { return c != nil && c.destroyed }

// GetExecutionContext returns the document's execution context, a new one when
// the last has ended. Mirrors Document::GetExecutionContext (core/dom/
// document.h:1468 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *Document) GetExecutionContext() *ExecutionContext { return d.Timeline().executionContext }
