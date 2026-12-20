package js

import (
	"errors"
	"fmt"
	"slices"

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
// Nothing crosses the two scopes but the DOM itself — the page reaches the
// frame's document through contentDocument and contentWindow (windowProxy).
//
// Not ported:
//   - window.parent, top, frames and frameElement, and postMessage between
//     frames.
//   - The frame's place in the page's event loop: a child frame runs its
//     scripts, its timers that are due at once and its load event, and the
//     timers and animation frames it leaves waiting never run. Blink's
//     frames of one agent share an event loop.
//   - Events across the scopes: each engine keeps the listeners its own
//     scripts registered (domContext.eventListeners), so an event the page
//     dispatches at a node of the frame's document does not reach the
//     frame's listeners, nor the other way round. Blink keeps listeners on
//     the node.
//   - Frames that get their document after the embedding document's load
//     event: their scripts do not run.
//   - The page's layout reads of a frame's elements other than scrolling
//     (offsetTop and the like) still measure against the page's document.

// childFrameDocuments returns the documents the frame owners of doc embed,
// in tree order: the content documents the layout passes so far loaded
// (html.Node.NestedDocument). A frame owner that was never laid out has
// none.
func childFrameDocuments(doc *html.Document) []*html.Document {
	var docs []*html.Document
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if child := contentFrameDocument(n); child != nil {
			docs = append(docs, child)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Root)
	return docs
}

// hasFrameOwners reports whether the tree under n has an element that can
// embed a document, loaded or not.
func hasFrameOwners(n *html.Node) bool {
	return isFrameOwner(n) || slices.ContainsFunc(n.Children, hasFrameOwners)
}

// hasScriptsInFrameTree reports whether doc or a document in a frame under
// it has script to run (hasScripts).
func hasScriptsInFrameTree(doc *html.Document) bool {
	return hasScripts(doc) || slices.ContainsFunc(childFrameDocuments(doc), hasScriptsInFrameTree)
}

// loadChildFrames loads the child frames of doc, a document of this
// engine's page, in tree order: each runs its scripts and dispatches its
// load event (loadChildFrame), which loads its own child frames first. A
// document completes, and dispatches its window's load event, only once no
// frame under it is loading (Document::ShouldComplete →
// AllDescendantsAreComplete, core/dom/document.cc:4313-4333 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so Execute calls this before
// its document's load event. A frame document with no script has nothing
// to run, and its child frames are loaded from here.
//
// Divergence: a child frame's load event is followed in Blink by the load
// event of its owner element (LocalDOMWindow::DispatchLoadEvent →
// FrameOwner::DispatchLoad, core/frame/local_dom_window.cc:2308-2332, same
// SHA), before the embedding document's; Execute dispatches the owner
// elements' after its document's.
//
// It reports whether a frame ran script.
func (e *Engine) loadChildFrames(doc *html.Document) (ranScript bool) {
	for _, child := range childFrameDocuments(doc) {
		if e.givenUp() {
			break
		}
		if hasScripts(child) {
			e.loadChildFrame(child)
			ranScript = true
		} else if e.loadChildFrames(child) {
			ranScript = true
		}
	}
	return ranScript
}

// loadChildFrame runs the scripts of doc, the document of a child frame of
// this engine's page, in a script context of its own (see the top of this
// file), up to and including its window's load event. Its style and layout
// reads and writes go through this engine's layout passes, which lay the
// frame out in the page: the frame's view is the box of doc's Document node
// (window.scrollTo, innerWidth). getComputedStyle has no styles there: a
// layout pass hands over the top-level document's only.
//
// An uncaught exception of the frame is reported as the page's, and a frame
// task that does not return gives the page up.
func (e *Engine) loadChildFrame(doc *html.Document) {
	child := New()
	child.isChildFrame = true
	child.imageFetcher = e.imageFetcher
	child.taskBudget = e.taskBudget
	if page := e.ctx; page.updateLayout != nil {
		child.SetLayoutSnapshot(page.layoutStyles, page.layoutBoxes)
		child.SetLayoutUpdater(func() map[*html.Node]*layout.Box {
			boxes := page.updateLayout()
			child.SetLayoutSnapshot(page.layoutStyles, boxes)
			return boxes
		})
	}
	err := child.Execute(doc)
	if err == nil {
		return
	}
	err = fmt.Errorf("frame %q: %w", doc.Source.URL, err)
	if errors.Is(err, ErrTaskDidNotReturn) {
		e.watchdog.expired.Store(true)
		e.reportGivenUp(err)
		return
	}
	e.reportException(err)
}
