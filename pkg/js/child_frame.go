package js

import (
	"fmt"
	"slices"
	"time"

	"louis14/pkg/html"
	"louis14/pkg/layout"
)

// Child frames. Each frame of a page has its own window and document and
// its own script context, whose global object is that window: a LocalFrame
// has one LocalDOMWindow, and LocalWindowProxy::CreateContext makes the V8
// context for it (bindings/core/v8/local_window_proxy.cc:312-346 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Here a frame's document gets an
// Engine of its own, so a goja runtime of its own: its scripts see their own
// globals, document and named elements, and nothing of the embedding page's.
// Its tasks, timers and animation frames run on the page's event loop
// (eventLoop) while the frame is there (isContextDestroyed).
//
// A value belongs to the runtime that made it, so nothing crosses the two
// scopes but the DOM itself, which a scope reaches through contentDocument,
// contentWindow, parent and the like (windowProxy), and messages, which are
// cloned (postMessage).
//
// Not ported:
//   - The globals of another window: parent.someFunction and
//     contentWindow.someVariable are undefined.
//   - Events across the scopes: each engine keeps the listeners its own
//     scripts registered (domContext.eventListeners), so an event the page
//     dispatches at a node of the frame's document does not reach the
//     frame's listeners, nor the other way round. Blink keeps listeners on
//     the node. The events of transitions and animations do reach the
//     listeners of every scope, those of the document's own first
//     (dispatchAnimationFrameEvents); stopPropagation holds in one scope.
//   - The computed style of an element in a frame that is not displayed:
//     getComputedStyle has none, where Element::EnsureComputedStyle
//     (core/dom/element.cc:10094 @
//     a9f50e522efa9005e6ec765a9a785c74f5c2c86b) computes one.
//   - Loading a frame on insertion (HTMLFrameElementBase::
//     DidNotifySubtreeInsertionsToDocument, core/html/
//     html_frame_element_base.cc:185-196 @
//     a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a frame has the document
//     the last layout pass loaded, which is every <iframe>'s, box or no
//     box, and that of an <object> with a box. The scripts of a frame that
//     script inserted or pointed elsewhere with no layout since, and of one
//     that gets its document after the embedding document's load event, do
//     not run, so the window of a frame navigated by then receives no
//     message. A frame whose source is taken
//     away, or cannot be fetched, has no document, where Blink shows an
//     empty one or an error page.
//   - Another document and window for a frame that is removed and inserted
//     again: Blink loads its source anew. Here it keeps the ones it had,
//     without the animations that ran (html.Document.Shutdown), and its
//     scripts go on (isContextDestroyed). contentDocument is that document,
//     not null, while the frame is out of the page. The load of a frame that
//     is removed while it loads ends there (load): the scripts it had left and
//     its load event do not run when it is inserted again.
//   - The time origin of a frame's document (DocumentLoadTiming::
//     ReferenceMonotonicTime, which DocumentTimeline::CalculateZeroTime,
//     core/animation/document_timeline.cc:150-157 @
//     a9f50e522efa9005e6ec765a9a785c74f5c2c86b, takes as the timeline's
//     zero): performance.now(), the time a frame callback gets and the
//     timeline's current time count from the page's.
//   - Geometry in the frame's own coordinates: getClientRects, offsetTop
//     and the like measure a frame's elements in the page's coordinates,
//     for the frame's scripts and the page's alike.

// childFrame is a child frame of a document: the element that embeds it, and
// the document in it.
type childFrame struct {
	owner *html.Node
	doc   *html.Document
}

// childFrames returns the child frames of doc in tree order, shadow trees
// included: those with a content document the layout passes so far loaded and
// the owner's source still names (layout.CurrentContentDocument). An
// <object> that never had a box has none.
func childFrames(doc *html.Document) []childFrame {
	var frames []childFrame
	doc.ForEachFrameOwner(func(owner *html.Node) {
		if child := layout.CurrentContentDocument(owner, doc.BaseDir); child != nil {
			frames = append(frames, childFrame{owner: owner, doc: child})
		}
	})
	return frames
}

// noteDocuments records the documents of the page whose top-level document
// is doc (documents), and the owner of the frame of each (frameOwners). A
// layout pass is what loads a document into a frame, so this follows each
// (updateStyleAndLayout), and Execute's caller made the first.
func (l *eventLoop) noteDocuments(doc *html.Document) {
	// A new slice: the loop may be going over the old one.
	l.documents = nil
	var note func(doc *html.Document)
	note = func(doc *html.Document) {
		l.documents = append(l.documents, doc)
		doc.ForEachFrameOwner(func(owner *html.Node) {
			if owner.NestedDocument.HasListenerType == nil {
				l.startDocument(owner.NestedDocument)
			}
			l.frameOwners[owner.NestedDocument] = owner
			note(owner.NestedDocument)
		})
	}
	note(doc)
}

// startDocument puts doc on the event loop, a document new to the page or one
// that is still in its frame after it was taken off, its owner's source having
// changed and changed back (isContextDestroyed): its animation
// clock follows the loop's time between frames, its animations notify a
// finished state in a microtask, and its transitions and animations queue an
// event only when a listener for it exists, in any document's script. A
// frame's document needs these with no script of its own: the page's script can
// reach its animations and add listeners in it.
func (l *eventLoop) startDocument(doc *html.Document) {
	doc.AnimationClock.SetTickClock(func() time.Duration { return l.now })
	doc.AnimationClock.SetAllowedToDynamicallyUpdateTime(true)
	doc.EnqueueMicrotask = func(fn func()) { l.engineOf(doc).enqueueMicrotask(fn) }
	doc.HasListenerType = func(eventType string) bool {
		return slices.ContainsFunc(l.engines, func(e *Engine) bool { return e.ctx.hasListenerType(eventType) })
	}
}

// stopDocument takes doc off the event loop, for good: its frame has another
// document, or Execute has returned. Its animation clock stands still between
// frames, and it queues no microtask or event.
func (l *eventLoop) stopDocument(doc *html.Document) {
	doc.AnimationClock.SetAllowedToDynamicallyUpdateTime(false)
	doc.HasListenerType = nil
	doc.EnqueueMicrotask = nil
	// For the caller's post-script layout (updateStyleAndLayout), on every
	// path, including a script error.
	doc.UpdateActiveStyleSheets()
}

// engineOf returns the engine of doc, a document of the page, or the page's
// when doc has none: it has no script, or has not begun to load.
func (l *eventLoop) engineOf(doc *html.Document) *Engine {
	for _, e := range l.engines {
		if e.doc == doc {
			return e
		}
	}
	return l.page
}

// loadChildFrames loads the child frames of doc, a document of this
// engine's page, in tree order: each runs its scripts and dispatches its
// load event (loadChildFrame), which loads its own child frames first. A
// document completes, and dispatches its window's load event, only once no
// frame under it is loading (Document::ShouldComplete →
// AllDescendantsAreComplete, core/dom/document.cc:4313-4333 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so load calls this before its
// document's load event. A frame document with no script has nothing to run,
// and its child frames are loaded from here. A frame that the script of an
// earlier one removed, or pointed elsewhere, does not load.
//
// Divergence: a child frame's load event is followed in Blink by the load
// event of its owner element (LocalDOMWindow::DispatchLoadEvent →
// FrameOwner::DispatchLoad, core/frame/local_dom_window.cc:2308-2332, same
// SHA), before the embedding document's; load dispatches the owner elements'
// after its document's.
func (e *Engine) loadChildFrames(doc *html.Document) {
	for _, frame := range childFrames(doc) {
		child := frame.doc
		switch {
		case !e.canEnterScript():
			return
		case !e.isCurrent(child):
		case hasScripts(child):
			e.loadChildFrame(child)
		default:
			e.loadChildFrames(child)
		}
	}
}

// loadChildFrame runs the scripts of doc, the document of a child frame of
// this engine's page, in a script context of its own (see the top of this
// file), up to and including its window's load event. Its style and layout
// reads and writes go through the page's layout passes, which lay the frame
// out in the page: the frame's view is the box of doc's Document node
// (window.scrollTo, innerWidth).
func (e *Engine) loadChildFrame(doc *html.Document) {
	child := New()
	child.isChildFrame = true
	child.imageFetcher = e.imageFetcher
	child.eventLoop = e.eventLoop
	child.SetLayoutSnapshot(e.ctx.layoutStyles, e.ctx.layoutBoxes)
	doc.TimeOrigin = e.timeOrigin
	child.load(doc)
}

// nameFrame returns err, an error of the engine's document, with the frame
// named when that is a frame's.
func (e *Engine) nameFrame(err error) error {
	if !e.isChildFrame {
		return err
	}
	return fmt.Errorf("frame %q: %w", e.doc.Source.URL, err)
}

// frameOwner returns the element that embeds doc as its content document,
// while it is in a document. nil is the answer for a top-level document, for
// one that another has replaced in its frame, and for the document of a frame
// that is gone. Mirrors Document::LocalOwner → Frame::DeprecatedLocalOwner,
// which a frame detached from its owner no longer has (Frame::Detach,
// core/frame/frame.cc:112 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l *eventLoop) frameOwner(doc *html.Document) *html.Node {
	if owner := l.frameOwners[doc]; owner != nil && owner.NestedDocument == doc && isInItsDocument(owner) {
		return owner
	}
	return nil
}

// isInItsDocument reports whether owner, a frame owner, is in a document's
// tree, not removed from it.
func isInItsDocument(owner *html.Node) bool {
	container := owner.GetDocument()
	return container != nil && isInDocument(owner, container)
}

// currentDocument returns the document now in the frame doc was loaded into:
// doc itself until a layout pass loads another there, and for the page's.
// What script holds of the frame, its window, goes with the frame.
func (l *eventLoop) currentDocument(doc *html.Document) *html.Document {
	if owner := l.frameOwners[doc]; owner != nil && owner.NestedDocument != nil {
		return owner.NestedDocument
	}
	return doc
}

// frameAwaitsLayout reports whether a layout pass would change the documents of
// the page: a frame that had one has none now, or one its owner's source no
// longer names (layout.AwaitsContentDocument), or it was inserted again after
// the last pass, which did not reach it (noteDocuments). The first goes on
// being so while the source does not load. No Blink analog: Blink loads a frame
// when its owner is inserted or its source set.
func (l *eventLoop) frameAwaitsLayout() bool {
	for _, owner := range l.frameOwners {
		if !isInItsDocument(owner) || !l.isCurrent(owner.GetDocument()) {
			continue
		}
		if layout.AwaitsContentDocument(owner, owner.GetDocument().BaseDir) ||
			owner.NestedDocument != nil && !slices.Contains(l.documents, owner.NestedDocument) {
			return true
		}
	}
	return false
}

// frameState is what has become of the frame a document is in. From
// frameNavigated on the document is shown (isAttached).
type frameState int

const (
	// frameGone: the frame, or one around it, has another document, or is out
	// of the page and its owner names another source. That is for good.
	frameGone frameState = iota
	// frameRemoved: the frame, or one around it, is out of the page. Its
	// document is shown again when that one is inserted.
	frameRemoved
	// frameNavigated: the owner of the frame, or of one around it, names
	// another source (layout.FrameOwnerAttributeSet). The document is shown
	// until the next one is loaded.
	frameNavigated
	// frameCurrent: the document is shown in the page, or is the page's.
	frameCurrent
)

// frameState returns the state of doc's frame.
func (l *eventLoop) frameState(doc *html.Document) frameState {
	state := frameCurrent
	// A way up of more frames than there are goes round in a circle out of the
	// page: a frame was moved into its own document, or two into each other's.
	// Blink has no such circle, as a removed frame leaves its document.
	for range len(l.frameOwners) + 1 {
		if doc == l.page.doc {
			return state
		}
		owner := l.frameOwners[doc]
		if owner == nil || owner.NestedDocument != doc {
			return frameGone
		}
		if doc.Source.Container == nil {
			state = frameNavigated
		}
		if !isInItsDocument(owner) {
			// What became of the frames around it does not matter yet.
			break
		}
		doc = owner.GetDocument()
	}
	if state == frameNavigated {
		return frameGone
	}
	return frameRemoved
}

// isAttached reports whether doc is shown in a frame of the page, or is the
// page's top-level document.
func (l *eventLoop) isAttached(doc *html.Document) bool { return l.frameState(doc) >= frameNavigated }

// isCurrent reports whether doc is attached and no frame around it has been
// pointed at another source.
func (l *eventLoop) isCurrent(doc *html.Document) bool { return l.frameState(doc) == frameCurrent }

// isContextDestroyed reports whether the engine's document is a frame's that
// is gone, or about to be (isCurrent): removed from its page, pointed at
// another source, or in a frame that is. No script of it runs then. Mirrors
// ContextLifecycleNotifier::IsContextDestroyed
// (platform/context_lifecycle_notifier.h:26), which is true from
// LocalDOMWindow::FrameDestroyed on (core/frame/local_dom_window.cc:1116-1148
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :1114-1147 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Divergences: a frame that is only removed keeps its document, and its scripts
// go on when it is inserted again (resume); Blink loads another document. For
// the others the first call to find the frame gone takes the engine from the
// event loop, for good. A navigated frame's document lives on in Blink until
// the next one is ready; here its scripts stop at once.
func (e *Engine) isContextDestroyed() bool {
	if e.destroyed || !e.isChildFrame {
		return e.destroyed
	}
	switch e.frameState(e.doc) {
	case frameCurrent:
		return false
	case frameRemoved:
		return true
	}
	e.destroyed = true
	// A new slice: the loop may be going over the old one.
	e.engines = slices.DeleteFunc(slices.Clone(e.engines), func(engine *Engine) bool { return engine == e })
	e.stopDocument(e.doc)
	return true
}

// resume lets the timers of the engine's document go on in the execution
// context it has now, if its frame was removed and inserted again. A timer that
// came due in between fires now, once.
func (e *Engine) resume() {
	if !e.executionContext.IsContextDestroyed() {
		return
	}
	e.executionContext = e.doc.GetExecutionContext()
	for _, timer := range e.timers.inDueOrder() {
		timer.executionContext = e.executionContext
		if timer.heapIndex < 0 {
			e.schedule(&timer.delayedTask, max(timer.due, e.now))
		}
	}
}
