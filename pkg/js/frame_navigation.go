package js

import (
	"net/netip"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"louis14/pkg/html"
	"louis14/pkg/layout"
	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
)

// This file is what the event loop does for the loads of the page's frames
// after the first layout pass: a navigation that script starts (navigate),
// the load of a document that came into a frame late (scheduleFrameLoads),
// and how far each document's load has come (loadProgress). It stands in for
// FrameLoader (core/loader/frame_loader.cc) and the browser process behind it.
// Blink's lines are cited @ feb46ee808abee961e9321277b70b55697d3f8ad.

// loadProgress is how far the load of a document has come. loadEventInProgress
// and loadEventCompleted are values of Document::LoadEventProgress
// (core/dom/document.h); Blink's document learns the rest from its parser and from
// Document::ShouldComplete (core/dom/document.cc:4481).
type loadProgress int

const (
	// loadNotStarted: no script of the document has run.
	loadNotStarted loadProgress = iota
	// loadScheduled: the task that loads it is queued (scheduleFrameLoads).
	loadScheduled
	// loadStarted: its scripts and child frames load. A frame that comes into
	// it holds its load event.
	loadStarted
	// loadFramesLoaded: its child frames have loaded. A frame that comes into
	// it from now on loads in a task of its own.
	loadFramesLoaded
	loadEventInProgress
	loadEventCompleted
	// loadCancelled: a navigation of its frame ended the load before the load
	// event, which it does not get (Document::CancelParsing, core/dom/
	// document.cc:4119-4145, which sets kLoadEventCompleted).
	loadCancelled
)

// maxFrameLoadCost is the cost of the layout passes that load documents into
// the frames of a page (noteDocuments: each costs frameLoadPassCost and one for
// each document the page has) after which documents are no longer loaded but
// only shown: their scripts do not run and no load event follows. So a page
// that answers each load with another ends. No Blink analog: there the time
// passes that wptrunner gives the page (eventLoopTimeout), while no time
// passes here. In ten seconds Chrome 159 loads some 1000 documents one after
// the other into one frame, but 100 frames in each other take it 2 s and 300
// more than 40 s; here they are some 450 documents, and 120 frames. Frames added
// beside each other, each when the one before it has loaded, end at some 120
// too, where Chrome loads 400 in 2 s: a layout pass lays out every frame of the
// page here, so that 400 take 24 s.
const (
	maxFrameLoadCost  = 10000
	frameLoadPassCost = 20
)

// frameLoader is the loader of one frame, for the navigations script starts.
// It is kept by the frame's owner. Mirrors FrameLoader.
type frameLoader struct {
	// navigation is the one the frame waits for, or nil.
	navigation  *frameNavigation
	rateLimiter navigationRateLimiter
}

// frameNavigation is a navigation of a frame that has not committed.
type frameNavigation struct {
	request layout.FrameLoadRequest
	// doc is the document the frame showed when script started it, in
	// executionContext.
	doc              *html.Document
	executionContext *html.ExecutionContext
	// task is the next step of the navigation.
	task delayedTask
}

// navigationRateLimiter keeps script from navigating one frame over and over.
// Mirrors NavigationRateLimiter (core/frame/navigation_rate_limiter.cc);
// time is the event loop's.
type navigationRateLimiter struct {
	timeFirstCount time.Duration
	count          int
}

// canProceed reports whether a navigation asked for at now is allowed. Mirrors
// NavigationRateLimiter::CanProceed (navigation_rate_limiter.cc:23), which
// counts the navigations within a document too.
func (r *navigationRateLimiter) canProceed(now time.Duration) bool {
	const (
		stateUpdateLimit              = 200
		stateUpdateLimitResetInterval = 10 * time.Second
	)
	r.count++
	if r.count <= stateUpdateLimit {
		return true
	}
	if now-r.timeFirstCount > stateUpdateLimitResetInterval {
		r.timeFirstCount, r.count = now, 1
		return true
	}
	return false
}

// canNavigate reports whether a script of initiator may navigate the frame
// that shows target to destination; both are shown in the page. Mirrors
// LocalFrame::CanNavigate (core/frame/local_frame.cc:2188).
//
// Not ported: the rules for sandboxes, fenced frames, openers and user
// activation, none of which louis14 has.
func (l *eventLoop) canNavigate(initiator, target *html.Document, destination string) bool {
	switch {
	case target == initiator:
		return true
	case urlpkg.ProtocolIs(destination, "javascript") && !l.isSameOrigin(initiator, target):
		return false
	case l.canAccessAncestor(initiator, target):
		return true
	}
	// A script of another origin may send the page to a URL of the page's
	// origin (:2353-2361), or of its registrable domain and scheme (:2363-2373).
	if target != l.page.doc {
		return false
	}
	origin := l.securityOrigin(target)
	if origin.IsSameOriginWith(weborigin.Create(destination)) {
		return true
	}
	url := urlpkg.NewKURL(destination)
	domain := domainAndRegistry(urlpkg.NewKURL(origin.ToString()).Host())
	return domain != "" && domain == domainAndRegistry(url.Host()) && origin.Protocol() == url.Protocol()
}

// domainAndRegistry returns the registrable domain of host, a KURL's: the public
// suffix it ends in, private ones included, and the label before that. It is ""
// for an IP address and for a host that is no more than a suffix. A host that
// ends in a dot keeps it. Mirrors network_utils::GetDomainAndRegistry
// (platform/network/network_utils.cc:62) with kIncludePrivateRegistries.
func domainAndRegistry(host string) string {
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return ""
	}
	name, isRooted := strings.CutSuffix(host, ".")
	domain, err := publicsuffix.EffectiveTLDPlusOne(name)
	if err != nil {
		return ""
	}
	if isRooted {
		domain += "."
	}
	return domain
}

// canAccessAncestor reports whether target, or a document around its frame,
// has the origin of initiator. Mirrors CanAccessAncestor (:2159), whose rule
// that a file: document may navigate any other (:2176-2182) needs no code
// here, where all of them have one origin (weborigin.CreateFromKURL).
func (l *eventLoop) canAccessAncestor(initiator, target *html.Document) bool {
	for !l.isSameOrigin(initiator, target) {
		owner := l.frameOwner(target)
		if owner == nil {
			return false
		}
		target = owner.GetDocument()
	}
	return true
}

// navigate has the script of ctx navigate the frame of doc to url.
func (ctx *domContext) navigate(doc *html.Document, url string) {
	if ctx.engine != nil {
		ctx.engine.eventLoop.navigate(doc, url, ctx.doc)
	}
}

// navigate starts a navigation of the frame that shows doc to url, for a
// script of initiator. It takes the place of the one the frame waits for. The
// script goes on, and doc is shown until the new document is there
// (commitNavigation), but a load of doc that has not come to its load event
// ends here. Mirrors LocalFrame::Navigate (core/frame/local_frame.cc:589),
// which asks the rate limiter (:595) before FrameLoader::StartNavigation
// (core/loader/frame_loader.cc:703).
//
// The page's top-level document does not navigate (location), nor does any
// frame of a page whose caller runs no layout passes. A javascript: URL
// (:893) and one for another application lead to no document; the first
// runs its script in Blink, which is not ported.
func (l *eventLoop) navigate(doc *html.Document, url string, initiator *html.Document) {
	owner := l.frameOwner(doc)
	if owner == nil || l.page.navigateFrame == nil || !leadsToDocument(url) {
		return
	}
	loader := l.frameLoaders[owner]
	if loader == nil {
		loader = &frameLoader{rateLimiter: navigationRateLimiter{timeFirstCount: l.now}}
		l.frameLoaders[owner] = loader
	}
	if !loader.rateLimiter.canProceed(l.now) {
		return
	}
	l.cancelNavigation(owner)
	if progress := l.loadProgress[doc]; progress >= loadStarted && progress < loadEventInProgress {
		l.loadProgress[doc] = loadCancelled
	}
	navigation := &frameNavigation{
		request:          layout.FrameLoadRequest{URL: url, RequestorBaseURL: initiator.BaseDir, RequestorOrigin: l.securityOrigin(initiator)},
		doc:              doc,
		executionContext: doc.GetExecutionContext(),
	}
	loader.navigation = navigation
	navigation.task = newLoopTask(func() { l.beginNavigation(owner, navigation) })
	l.schedule(&navigation.task, l.now)
}

// leadsToDocument reports whether a navigation to url gives a frame another
// document. A url with no scheme is a page's that has none (setLocation).
func leadsToDocument(url string) bool {
	completed := urlpkg.NewKURL(url)
	if !completed.IsValid() {
		return true
	}
	switch completed.Protocol() {
	case "http", "https", "file", "data", "blob":
		return true
	}
	return completed.IsAboutBlankURL()
}

// pendingNavigation returns the navigation the frame of owner waits for, or
// nil.
func (l *eventLoop) pendingNavigation(owner *html.Node) *frameNavigation {
	if loader := l.frameLoaders[owner]; loader != nil {
		return loader.navigation
	}
	return nil
}

// cancelNavigation ends the navigation the frame of owner waits for, if any.
func (l *eventLoop) cancelNavigation(owner *html.Node) {
	if navigation := l.pendingNavigation(owner); navigation != nil {
		l.unschedule(&navigation.task)
		l.frameLoaders[owner].navigation = nil
	}
}

// beginNavigation is the first task of navigation, a navigation of owner's
// frame: a document whose load it ended is complete now (Document::
// CancelParsing, core/dom/document.cc:4119-4145). The next task commits it, so
// what the script that started it posted for the same time runs in the old
// document, as in Chrome 159, where the request takes longer.
func (l *eventLoop) beginNavigation(owner *html.Node, navigation *frameNavigation) {
	if e := l.engineOf(navigation.doc); e.doc == navigation.doc && l.loadProgress[e.doc] == loadCancelled {
		e.reportException(e.runTask(func() error {
			e.ctx.setReadyState(readyStateComplete)
			return nil
		}))
	}
	// A listener of readystatechange may have started another.
	if l.pendingNavigation(owner) == navigation {
		navigation.task = newLoopTask(func() { l.commitNavigation(owner, navigation) })
		l.schedule(&navigation.task, l.now)
	}
}

// commitNavigation gives owner's frame the document navigation leads to, lays
// the page out with it, and has it load. Mirrors FrameLoader::CommitNavigation
// (core/loader/frame_loader.cc:1157) as far as frames go. A frame that is gone, or
// may not load the URL (LayoutEngine.NavigateFrame), does not navigate.
func (l *eventLoop) commitNavigation(owner *html.Node, navigation *frameNavigation) {
	l.cancelNavigation(owner)
	// A frame that was removed and inserted again is another in Blink.
	insertedAgain := navigation.executionContext.IsContextDestroyed()
	if !l.isInCurrentDocument(owner) || insertedAgain ||
		!l.page.navigateFrame(owner, navigation.request) {
		// The document it has may have waited for this.
		l.scheduleFrameLoads()
		return
	}
	l.updateStyleAndLayout()
}

// frameOwnerLocationSet is told that an attribute of owner that names its
// document was set (layout.FrameOwnerAttributeSet): the frame navigates there,
// not to where script sent it before, at the next layout pass
// (HTMLFrameElementBase::SetLocation,
// core/html/html_frame_element_base.cc:220). The document the frame shows,
// whose load that navigation may have ended, is loaded again if it is the one
// named.
func (l *eventLoop) frameOwnerLocationSet(owner *html.Node) {
	delete(l.failedFrameOwners, owner)
	if l.pendingNavigation(owner) != nil {
		l.cancelNavigation(owner)
		layout.ReloadFrameOwnerURL(owner)
	}
}

// scheduleFrameLoads queues a task for each document of the page that came
// into its frame after the frames of the document around it had loaded: it
// loads the document (loadFrame). One that came earlier is loaded with the
// others (loadChildFrames), and one whose frame, or the frame around it, waits
// for another document is not. A frame that is out of the page when its task
// runs gets another once it is back (nextDelayedTask).
func (l *eventLoop) scheduleFrameLoads() {
	for _, doc := range l.documents {
		if l.loadProgress[doc] != loadNotStarted {
			continue
		}
		owner := l.frameOwner(doc)
		if owner == nil || l.loadProgress[owner.GetDocument()] < loadFramesLoaded || !l.mayLoad(doc) {
			continue
		}
		l.loadProgress[doc] = loadScheduled
		task := newLoopTask(func() {
			l.loadProgress[doc] = loadNotStarted
			if l.mayLoad(doc) {
				l.loadFrame(doc)
			}
		})
		l.schedule(&task, l.now)
	}
}

// mayLoad reports whether doc, a document of the page, may load now: it is
// shown (isCurrent) and is not about to be replaced, as one is whose frame, or
// one around it, waits for another document.
func (l *eventLoop) mayLoad(doc *html.Document) bool {
	if !l.isCurrent(doc) {
		return false
	}
	for owner := l.frameOwners[doc]; owner != nil; owner = l.frameOwners[owner.GetDocument()] {
		if l.pendingNavigation(owner) != nil {
			return false
		}
	}
	return true
}

// loadFrame loads doc, the document of a child frame: it runs its scripts and
// dispatches its window's load event (loadChildFrame), which loads its own
// child frames first, and then the load event of the element that embeds it.
// A document with no script has nothing to run but in its child frames. The
// owner gets no load event for a document whose load was cancelled or whose
// frame is gone. Mirrors LocalDOMWindow::DispatchLoadEvent
// (core/frame/local_dom_window.cc:2308-2340, the owner at :2330).
func (l *eventLoop) loadFrame(doc *html.Document) {
	if l.frameLoadCost > maxFrameLoadCost {
		l.loadProgress[doc] = loadEventCompleted
		return
	}
	l.loadProgress[doc] = loadStarted
	if hasScripts(doc) {
		l.loadChildFrame(doc)
	} else {
		l.loadChildFrames(doc)
		if l.loadProgress[doc] == loadFramesLoaded && l.isCurrent(doc) {
			l.loadProgress[doc] = loadEventInProgress
		}
	}
	if l.loadProgress[doc] == loadEventInProgress && l.isAttached(doc) {
		l.dispatchLoadToOwner(l.frameOwners[doc])
	}
	// Whatever ended it, the load does not start again.
	l.loadProgress[doc] = max(l.loadProgress[doc], loadEventCompleted)
}

// dispatchLoadToOwner dispatches the load event at owner, a frame owner, to
// the listeners of its own document's scripts and then to those of the
// others. Mirrors HTMLFrameOwnerElement::DispatchLoad
// (core/html/html_frame_owner_element.cc:559).
func (l *eventLoop) dispatchLoadToOwner(owner *html.Node) {
	dispatch := func(e *Engine) {
		if !e.ctx.hasEventListeners(owner, eventTypeLoad) {
			return
		}
		e.reportException(e.runTask(func() error {
			e.ctx.dispatchEvent(owner, eventTypeLoad, false)
			return nil
		}))
	}
	own := l.engineOf(owner.GetDocument())
	dispatch(own)
	l.forEachEngine(func(e *Engine) {
		if e != own {
			dispatch(e)
		}
	})
}

// loadChildFrames loads the child frames of doc, a document of the page that
// is loading, in tree order (loadFrame), and those that come into it
// meanwhile, until none is left that loads or waits for another document. A
// document completes, and dispatches its window's load event, only once no
// frame under it is loading (Document::ShouldComplete →
// AllDescendantsAreComplete, core/dom/document.cc:4481-4487), so load calls
// this before its document's load event. A frame that the script of an earlier
// one removed, or pointed elsewhere, does not load. The rendering update after
// each round loads what a listener of a load event put into the frames.
func (l *eventLoop) loadChildFrames(doc *html.Document) {
	for l.loadProgress[doc] == loadStarted && l.isCurrent(doc) && !l.givenUp() {
		loaded := false
		frames := childFrames(doc)
		for _, frame := range frames {
			if l.loadProgress[frame.doc] == loadNotStarted && l.mayLoad(frame.doc) {
				l.loadFrame(frame.doc)
				loaded = true
			}
		}
		if loaded || l.hasLoadingFrame(frames) && l.runReadyTask() {
			l.updateAllLifecyclePhases()
		} else {
			l.loadProgress[doc] = loadFramesLoaded
		}
	}
}

// hasLoadingFrame reports whether one of frames, or a frame under one, waits
// for another document or for the task that loads the one it has.
func (l *eventLoop) hasLoadingFrame(frames []childFrame) bool {
	return slices.ContainsFunc(frames, func(frame childFrame) bool {
		return l.pendingNavigation(frame.owner) != nil || l.loadProgress[frame.doc] == loadScheduled || l.hasLoadingFrame(childFrames(frame.doc))
	})
}
