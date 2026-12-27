package layout

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/graphics"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/text"
	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
)

// LayoutEngine performs CSS layout, producing a tree of positioned Box fragments.
type LayoutEngine struct {
	viewport        viewport
	imageFetcher    images.ImageFetcher
	documentFetcher DocumentFetcher
	fontConfig      text.FontConfig
	scrollY         float64

	lastStyles    map[*html.Node]*css.Style
	lastNodeBoxes map[*html.Node]*Box

	// svgRootContainerSize: see SetSVGRootContainerSize.
	svgRootContainerSize geometry.PhysicalSize

	// viewportHeightIsAuto: see SetViewportHeightIsAuto.
	viewportHeightIsAuto bool

	// hideScrollbars: see SetHideScrollbars.
	hideScrollbars bool
}

type viewport struct {
	width  float64
	height float64
}

// NewLayoutEngine creates a new layout engine with the given viewport dimensions.
func NewLayoutEngine(viewportWidth, viewportHeight float64) *LayoutEngine {
	return &LayoutEngine{
		viewport: viewport{width: viewportWidth, height: viewportHeight},
	}
}

// SetImageFetcher sets the image fetcher for loading network images during layout.
func (le *LayoutEngine) SetImageFetcher(fetcher images.ImageFetcher) {
	le.imageFetcher = fetcher
}

// SetDocumentFetcher sets the document fetcher for loading nested documents
// (iframe, object) during layout.
func (le *LayoutEngine) SetDocumentFetcher(fetcher DocumentFetcher) {
	le.documentFetcher = fetcher
}

// SetSVGRootContainerSize lays the document out as an SVG image's document
// in a container of size: the document-element <svg> takes that size
// (SVGImage::PaintRecordForCurrentFrame → LayoutSVGRoot::SetContainerSize,
// svg_image.cc:462-466 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (le *LayoutEngine) SetSVGRootContainerSize(size geometry.PhysicalSize) {
	le.svgRootContainerSize = size
}

// SetHideScrollbars sets the page's hide-scrollbars setting
// (WebSettings::SetHideScrollbars, Chrome's --hide-scrollbars): see
// LayoutContext.HideScrollbars.
func (le *LayoutEngine) SetHideScrollbars(hide bool) {
	le.hideScrollbars = hide
}

// SetViewportHeightIsAuto says the viewport has no height of its own: the
// engine's viewport height is a placeholder for a render whose target is
// as tall as the document (an auto-height render). The LayoutView then has
// no bottom edge to reserve a scrollbar at and nothing to scroll
// vertically (LayoutContext.ViewportHeightIsAuto). No Blink analog: a
// frame view always has a size.
func (le *LayoutEngine) SetViewportHeightIsAuto(auto bool) {
	le.viewportHeightIsAuto = auto
}

// SetFontConfig sets the font configuration for text measurement during layout.
// This should include any @font-face fonts loaded from the document.
func (le *LayoutEngine) SetFontConfig(fc text.FontConfig) {
	le.fontConfig = fc
}

// SetScrollY sets the vertical scroll offset for fixed positioning.
func (le *LayoutEngine) SetScrollY(scrollY float64) {
	le.scrollY = scrollY
}

// GetScrollY returns the current vertical scroll offset.
func (le *LayoutEngine) GetScrollY() float64 {
	return le.scrollY
}

// Layout performs CSS layout on the document and returns a tree of positioned boxes.
func (le *LayoutEngine) Layout(doc *html.Document) []*Box {
	if doc == nil || doc.Root == nil {
		return []*Box{{Width: le.viewport.width, Height: le.viewport.height}}
	}

	// Phase 1: Compute styles. The cascade builds each element's font from
	// the font selector as it goes (Blink's StyleResolverState::UpdateFont),
	// so font metrics and font-relative units are final when it returns.
	fontConfig := le.fontConfig
	if fontConfig.Regular == "" {
		fontConfig = text.DefaultFontConfig()
	}
	imageFetcher := images.FetcherForDocument(le.imageFetcher, doc)
	computedStyles := computeDocumentStyles(doc, le.viewport.width, le.viewport.height, imageFetcher, text.NewCSSFontSelector(fontConfig))

	// Phase 2: Build layout context.
	ctx := &LayoutContext{
		ViewportWidth:   le.viewport.width,
		ViewportHeight:  le.viewport.height,
		BaseDir:         doc.BaseDir,
		ImageFetcher:    imageFetcher,
		DocumentFetcher: le.documentFetcher,
		FontConfig:      fontConfig,
		ComputedStyles:  computedStyles,

		SVGRootContainerSize: le.svgRootContainerSize,
		ViewportHeightIsAuto: le.viewportHeightIsAuto,
		HideScrollbars:       le.hideScrollbars,
		// SVG Images never see scrollbars (IsolatedSVGDocumentHost).
		FrameViewCannotHaveScrollbars: !le.svgRootContainerSize.IsEmpty(),
	}

	// Phase 3: Find the root element (skip document-level wrapper nodes).
	rootElement := findRootElement(doc.Root)
	if rootElement == nil {
		return []*Box{{Width: le.viewport.width, Height: le.viewport.height}}
	}

	// Phase 4: Build the layout tree from the DOM.
	// Parse stylesheets for pseudo-element generation (::before, ::after).
	stylesheets := css.ActiveDocumentStylesheets(doc, le.viewport.width, le.viewport.height)
	treeBuilder := &LayoutTreeBuilder{
		styles:         computedStyles,
		stylesheets:    stylesheets,
		viewportWidth:  le.viewport.width,
		viewportHeight: le.viewport.height,
		fontConfig:     fontConfig,
	}
	layoutRoot := treeBuilder.BuildLayoutTree(rootElement)

	// Phases 5-7: Lay the root out in the view, then convert the fragment
	// tree to the box tree with the root at its place in the view.
	result, rootSpace, rootOffset := layoutRootInView(ctx, layoutRoot, true)
	updateStyleAndLayoutOfChildFrames(ctx, doc, result.Fragment)
	layoutRoot.TreeScopeSVGResources = treeScopeSVGResources(doc.Root, computedStyles, ctx.SVGRoots)
	rootWDM := rootSpace.WritingDirection
	rootRelative := rootRelativeOffset(result, rootSpace)
	rootPlacement := PhysicalOffset{X: rootOffset.X + rootRelative.X, Y: rootOffset.Y + rootRelative.Y}
	// The LayoutView scrolls the document: its scrollable area clamps the
	// requested viewport scroll offset (kept on the Document node, the
	// LayoutView's node), and the scrolled content offset translates the
	// view's scrolling contents (the ScrollTranslation paint property node
	// of the view, FragmentPaintPropertyTreeBuilder::UpdateScrollTranslation,
	// paint/paint_property_tree_builder.cc:3556 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The view's box carries
	// the scroll state for the scroll bindings (NodeBoxes).
	scrollDX, scrollDY := ctx.LayoutView.updateScrollBox(doc.Root, doc.Root.ScrollOffset, result.Fragment, rootOffset, rootRelative, rootWDM)
	rootBox := fragmentToBox(result.Fragment, nil, rootPlacement.X-scrollDX, rootPlacement.Y-scrollDY)
	shiftViewFixedBoxes(rootBox)

	// Phase 8: Apply sticky offsets. The boxes are where the scroll offsets
	// put them; sticky elements that are above their top/left inset threshold
	// are pushed into their scrollport. Mirrors Blink's StickyPositionScrollingConstraints
	// computation, applied post-layout because absolute positions are not known
	// until the full box tree is built.
	applyStickyOffsets(rootBox, stickyScrollport{})
	le.lastStyles = computedStyles
	le.lastNodeBoxes = buildNodeBoxIndex([]*Box{rootBox})
	updateSnapContainers(doc, le.lastNodeBoxes)

	return []*Box{rootBox}
}

// ComputedStyles returns the per-node computed style map produced by the most
// recent Layout() call, of the document and of those in its frames. Used by JS
// bindings to back getComputedStyle().
func (le *LayoutEngine) ComputedStyles() map[*html.Node]*css.Style {
	return le.lastStyles
}

// NodeBoxes returns a node→principal-box index from the most recent Layout()
// call. Used by JS bindings to back getComputedStyle() for layout-dependent
// used values (width, margins, padding, borders).
func (le *LayoutEngine) NodeBoxes() map[*html.Node]*Box {
	return le.lastNodeBoxes
}

// buildNodeBoxIndex walks the box tree and returns a map from DOM node to the
// first (principal) box produced by that node. Anonymous boxes and line boxes
// are skipped. When an element produces multiple fragments (split inlines,
// continuations), the first one encountered wins. A document's view, the
// top-level one and each frame's, is indexed by its Document node
// (Box.FrameView).
func buildNodeBoxIndex(boxes []*Box) map[*html.Node]*Box {
	idx := make(map[*html.Node]*Box)
	var walk func(*Box)
	walk = func(b *Box) {
		if b == nil {
			return
		}
		if b.Node != nil {
			if _, ok := idx[b.Node]; !ok {
				idx[b.Node] = b
			}
		}
		if view := b.FrameView(); view != nil {
			idx[view.Node] = view
		}
		for _, c := range b.Children {
			walk(c)
		}
	}
	for _, b := range boxes {
		walk(b)
	}
	return idx
}

// frameOwnerSource selects the document an <iframe> or <object> embeds.
//
//   - the document script navigated the frame to (NavigateFrame): no
//     attribute names it, and it stays until one that names a document is set.
//   - <iframe srcdoc>: the srcdoc text, though it be empty, under the URL
//     about:srcdoc (srcdoc takes
//     priority over src, HTMLFrameElementBase::ParseAttribute,
//     core/html/html_frame_element_base.cc:107-133 @
//     feb46ee808abee961e9321277b70b55697d3f8ad, :90-116 @
//     a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//   - <iframe src> / <object data> (type "" or text/html): the URL
//     completed against the embedding document's base, as
//     HTMLFrameElementBase::OpenURL does with
//     GetDocument().CompleteURL(url_)
//     (third_party/blink/renderer/core/html/html_frame_element_base.cc:70)
//     and HTMLPlugInElement::RequestObject with
//     GetDocument().CompleteURL(url_)
//     (third_party/blink/renderer/core/html/html_plugin_element.cc:702),
//     both @ d4ecdfed88f962439247c2ad36b8fe47805b1520.
//
// ok is false when owner embeds no HTML document.
func frameOwnerSource(baseDir string, owner *html.Node) (src html.FrameSource, ok bool) {
	navigated := navigatedContentDocument(owner)
	var raw string
	switch owner.TagName {
	case "iframe":
		if navigated != nil {
			return navigated.Source, true
		}
		if srcdoc, has := owner.GetAttribute("srcdoc"); has {
			return html.FrameSource{Location: urlpkg.AboutSrcdocURL, URL: urlpkg.AboutSrcdocURL, Srcdoc: srcdoc}, true
		}
		raw = owner.FrameURL()
	case "object":
		// Only an object whose content is a frame embeds a document
		// (HTMLPlugInElement::GetObjectContentType, html_plugin_element.cc:
		// 643-670 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); an image-typed
		// one is a LayoutImage.
		if owner.GetObjectContentType() == html.ObjectContentTypeFrame {
			if navigated != nil {
				return navigated.Source, true
			}
			raw = owner.PlugInURL()
		}
	default:
		return html.FrameSource{}, false
	}
	uri := urlpkg.CompleteURL(raw, baseDir)
	if uri == "" {
		return html.FrameSource{}, false
	}
	return html.FrameSource{Location: raw, URL: uri}, true
}

// navigatedContentDocument returns owner's content document if NavigateFrame
// loaded it, for the document owner is in, and no attribute has named another
// since (FrameOwnerAttributeSet); else nil. Its source has no location: that
// is the element's.
func navigatedContentDocument(owner *html.Node) *html.Document {
	doc := owner.NestedDocument
	if doc != nil && doc.Source.Location == "" &&
		doc.Source.Container != nil && doc.Source.Container == owner.GetDocument() {
		return doc
	}
	return nil
}

// frameOwnerScrollbarsOff reports whether owner, a frame owner element,
// turns its frame's scrollbars off: an <iframe> or <frame> whose
// `scrolling` attribute is "no", "off" or "noscroll", ASCII
// case-insensitively (HTML Rendering, "The page",
// https://html.spec.whatwg.org/multipage/rendering.html#the-page).
// Mirrors FrameOwner::ScrollbarMode() == kAlwaysOff, which
// LayoutView::CalculateScrollbarModes reads (core/layout/layout_view.cc:
// 702-707 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink sets it in
// HTMLFrameElementBase::ParseAttribute; html_frame_element_base.cc is not
// in the local Blink copy, so the three values are the specification's,
// and "no" is checked against Chrome 157.
func frameOwnerScrollbarsOff(owner *html.Node) bool {
	if owner == nil || (owner.TagName != "iframe" && owner.TagName != "frame") {
		return false
	}
	scrolling, _ := owner.GetAttribute("scrolling")
	for _, off := range []string{"no", "off", "noscroll"} {
		if strings.EqualFold(scrolling, off) {
			return true
		}
	}
	return false
}

// CurrentContentDocument returns the content document a layout pass loaded
// into owner when it is still the one owner's source names; nil for a node
// that embeds no document, for an owner no pass has loaded yet, and for one
// whose source changed since (the next pass that reaches it loads the new
// document: openFrameOwnerURL). A pass reaches every <iframe> in the
// document, and an <object> only when it has a box. baseDir is the BaseDir of
// owner's document, which layout completes the source against.
func CurrentContentDocument(owner *html.Node, baseDir string) *html.Document {
	if src, ok := frameOwnerSource(baseDir, owner); ok {
		return loadedContentDocument(owner, src)
	}
	return nil
}

// AwaitsContentDocument reports whether a layout pass that reaches owner would
// give it another content document (openFrameOwnerURL) or, when its source was
// taken away, end the one it has. It would try again when a source does not
// load.
func AwaitsContentDocument(owner *html.Node, baseDir string) bool {
	if src, ok := frameOwnerSource(baseDir, owner); ok {
		return loadedContentDocument(owner, src) == nil
	}
	return owner.NestedDocument != nil
}

// loadedContentDocument returns owner's content document if it was loaded
// from src, else nil. A location that now completes to another URL is still
// the same source while owner stays in the document it was last set in: a
// <base> added there loads nothing.
func loadedContentDocument(owner *html.Node, src html.FrameSource) *html.Document {
	doc := owner.NestedDocument
	if doc != nil && doc.Source.Location == src.Location && doc.Source.Srcdoc == src.Srcdoc &&
		(doc.Source.URL == src.URL || doc.Source.Container == owner.GetDocument()) {
		return doc
	}
	return nil
}

// FrameOwnerAttributeSet is told that owner's attribute name was set or
// removed, and acts when that sets its location (frameOwnerSource), which it
// reports: an <iframe>'s srcdoc, its src with no srcdoc there, an <object>'s
// data. Blink navigates the frame to
// what the location completes to then (HTMLFrameElementBase::SetLocation,
// core/html/html_frame_element_base.cc:220-224 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :205-209 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), even to the URL it shows; a
// srcdoc that is removed sets the location to the src again (ParseAttribute,
// :111-130 @ feb46ee8, :94-113 @ a9f50e52), which a <base> added since
// completes to another URL. louis14 loads a source once: the loaded document
// stays owner's while the location names it still, whatever a later <base>
// makes of it, and else the next layout loads the other URL.
func FrameOwnerAttributeSet(owner *html.Node, name string) (setsLocation bool) {
	switch {
	case owner.TagName == "iframe" && name == "srcdoc":
	case owner.TagName == "iframe" && name == "src":
		if _, has := owner.GetAttribute("srcdoc"); has {
			return false
		}
	case owner.TagName == "object" && name == "data":
	default:
		return false
	}
	doc := owner.NestedDocument
	if doc == nil {
		return true
	}
	doc.Source.Container = nil
	if container := owner.GetDocument(); container != nil && CurrentContentDocument(owner, container.BaseDir) == doc {
		doc.Source.Container = container
	}
	return true
}

// ReloadFrameOwnerURL has the next layout pass that reaches owner load what it
// names, also when the document its frame shows came from there; that document
// is shown until then. Blink does so whenever the location is set, to the same
// URL too (HTMLFrameElementBase::SetLocation and OpenURL,
// core/html/html_frame_element_base.cc:220-225 and :78 @
// feb46ee808abee961e9321277b70b55697d3f8ad). FrameOwnerAttributeSet leaves
// such a document, so this is for the caller that knows that its load was
// ended, or that another was to replace it. What owner names is its srcdoc if
// it has one, so a src that is set then is no reason to call this: it sets no
// location (ParseAttribute, :130-132), and FrameOwnerAttributeSet reports
// false.
func ReloadFrameOwnerURL(owner *html.Node) {
	if doc := owner.NestedDocument; doc != nil {
		doc.Source.Location, doc.Source.Container = "", nil
	}
}

// openFrameOwnerURL returns owner's content document, loading it only when
// owner has none yet or its source (frameOwnerSource) changed since the
// load. Blink loads the content frame when the owner is inserted into the
// document (HTMLFrameElementBase::DidNotifySubtreeInsertionsToDocument,
// core/html/html_frame_element_base.cc:185-196) and re-uses it when the
// layout tree is re-attached, e.g. on a display change
// (HTMLFrameElementBase::AttachLayoutTree, :198-203;
// HTMLPlugInElement::AttachLayoutTree, core/html/html_plugin_element.cc:209-237),
// both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b. louis14 has no insertion
// hook, so the first layout reaching owner loads it and every later pass —
// on any LayoutEngine — re-styles and re-lays-out that same document, which
// keeps mutations made through contentDocument. An <iframe> with no box is
// loaded too (updateStyleAndLayoutOfChildFrames). Returns nil when owner
// embeds no HTML document, may not load it (mayLoadFrame) or the fetch fails.
func openFrameOwnerURL(ctx *LayoutContext, owner *html.Node) *html.Document {
	src, ok := frameOwnerSource(ctx.BaseDir, owner)
	if !ok {
		return nil
	}
	if doc := loadedContentDocument(owner, src); doc != nil {
		if doc.Source.Container != nil {
			// The owner may have been moved to another document.
			doc.Source.Container = owner.GetDocument()
		}
		return doc
	}
	if !mayLoadFrame(owner, src.URL) {
		return nil
	}
	content, mimeType, err := fetchContentDocument(ctx, src)
	if err != nil {
		return nil
	}
	// What an attribute names is loaded for the owner's document.
	request := FrameLoadRequest{URL: src.URL, RequestorBaseURL: ctx.BaseDir, RequestorOrigin: owner.GetDocument().SecurityOrigin()}
	if request.RequestorOrigin.IsZero() && ctx.ImageFetcher != nil {
		// Only the image fetcher knows a top-level document's origin.
		request.RequestorOrigin = ctx.ImageFetcher.CreateRequest("").RequestorOrigin
	}
	return commitContentDocument(ctx, owner, src, request, content, mimeType)
}

// FrameLoadRequest is what a navigation of a frame asks for, and what the new
// document takes from the one that asked, its requestor, as that was when it
// did: what becomes of the requestor later is of no account. Mirrors
// FrameLoadRequest, whose constructor captures both (core/loader/
// frame_load_request.cc:101 and :111-115 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type FrameLoadRequest struct {
	// URL is an absolute URL, or one a document fetcher completes.
	URL string
	// RequestorBaseURL is the requestor's base URL
	// (FrameLoadRequest::requestor_base_url_), the fallback one of the new
	// document. It is read for an about: URL only; Blink sets it for no other
	// (:111-113).
	RequestorBaseURL string
	// RequestorOrigin is the requestor's origin
	// (ResourceRequestHead::RequestorOrigin), which is an about: document's too
	// (html.Document.CommitSecurityOrigin). The zero value is one not known.
	RequestorOrigin weborigin.SecurityOrigin
}

// NavigateFrame gives the frame of owner, a frame owner in a document this
// engine lays out, the document request asks for, and reports whether it did.
// The document stays when later passes lay the frame out, until the owner's
// own source is set again (FrameOwnerAttributeSet). It is what
// LocalFrame::Navigate
// (core/frame/local_frame.cc:589 @ feb46ee808abee961e9321277b70b55697d3f8ad)
// leads to for a script that sets the location of the frame's window; when it
// happens is the caller's. The frame keeps its document when it may not
// navigate to the URL (mayLoadFrame). One that cannot be fetched is empty, as
// that of an error response with no body: Blink commits an error page.
func (le *LayoutEngine) NavigateFrame(owner *html.Node, request FrameLoadRequest) bool {
	container := owner.GetDocument()
	if container == nil || !mayLoadFrame(owner, request.URL) {
		return false
	}
	ctx := frameLayoutContext(&LayoutContext{ImageFetcher: le.imageFetcher, DocumentFetcher: le.documentFetcher}, container)
	src := html.FrameSource{URL: request.URL}
	content, mimeType, err := fetchContentDocument(ctx, src)
	if err != nil {
		content, mimeType = "", "text/html"
	}
	return commitContentDocument(ctx, owner, src, request, content, mimeType) != nil
}

// maxNumberOfFrames is the number of frames a page may have, its own not
// counted. Mirrors kMaxNumberOfFrames (core/page/page.cc:117, "mutually
// recursive frameset pages can quickly bring the program to its knees with
// exponential growth in the number of frames") @
// feb46ee808abee961e9321277b70b55697d3f8ad.
const maxNumberOfFrames = 1000

// mayLoadFrame reports whether owner's frame may load the document at url: not
// one that is self-referential (isSelfReferentialURL), nor any in a new frame
// when the page has as many as it may have (HTMLFrameOwnerElement::LoadOrRedirectSubframe,
// core/html/html_frame_owner_element.cc:760-763 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func mayLoadFrame(owner *html.Node, url string) bool {
	if isSelfReferentialURL(owner, url) {
		return false
	}
	return owner.NestedDocument != nil || subframeCount(owner) < maxNumberOfFrames
}

// subframeCount returns the number of frames in the page owner is in. Mirrors
// Page::SubframeCount (core/page/page.cc:935 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func subframeCount(owner *html.Node) int {
	page := owner.GetDocument()
	for page != nil && page.Source.Container != nil {
		page = page.Source.Container
	}
	count := 0
	var add func(doc *html.Document)
	add = func(doc *html.Document) {
		doc.ForEachFrameOwner(func(owner *html.Node) {
			count++
			add(owner.NestedDocument)
		})
	}
	if page != nil {
		add(page)
	}
	return count
}

// fetchContentDocument returns the text and MIME type of the document src
// names. That of an about: URL is not fetched: it is the srcdoc text, or empty.
func fetchContentDocument(ctx *LayoutContext, src html.FrameSource) (content, mimeType string, err error) {
	switch {
	case urlpkg.ProtocolIs(src.URL, "about"):
		return src.Srcdoc, "text/html", nil
	case ctx.DocumentFetcher == nil:
		return "", "", errors.New("no document fetcher")
	}
	return ctx.DocumentFetcher(src.URL)
}

// commitContentDocument makes a document of content, the response for request,
// and gives it to owner in place of the one it has. src is the source the
// document keeps, with the request's URL. nil is the answer for a content that
// is no document.
//
// The document's fallback base URL is the fetched URL's directory, so each
// nesting level composes onto its parent's base. That of an about: document is
// its requestor's base URL: for about:blank, the initiator's
// (Document::FallbackBaseURL, core/dom/document.cc:5196-5203 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and for a srcdoc the container's
// (same_origin_parent->BaseURL(), :5190), which asks for it. Its <base>
// overrides either. Its style sheets are fetched as the container's are.
func commitContentDocument(ctx *LayoutContext, owner *html.Node, src html.FrameSource, request FrameLoadRequest, content, mimeType string) *html.Document {
	baseDir := request.RequestorBaseURL
	if !urlpkg.ProtocolIs(src.URL, "about") {
		baseDir = urlpkg.ResolveBaseDir(src.URL, "")
	}
	// The document's external scripts are fetched as the document was (the
	// parser completes them against its base): the document fetcher stands
	// in for a script fetcher, which layout has none of (it decodes data:text/html
	// and, in the WPT harness, substitutes in `.sub.` files, neither meant
	// for scripts). Nothing is fetched without a document fetcher.
	var scriptFetcher html.ScriptFetcher
	if ctx.DocumentFetcher != nil {
		scriptFetcher = func(uri string) (string, error) {
			script, _, err := ctx.DocumentFetcher(uri)
			return script, err
		}
	}
	src.Container = owner.GetDocument()
	var cssFetcher html.CSSFetcher
	if src.Container != nil {
		cssFetcher = src.Container.CSSResourceFetcher
	}
	// An image response makes an image document instead of being parsed
	// (DocumentInit::ComputeDocumentType, core/dom/document_init.cc @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	isImage := src.URL != "" && html.IsImageDocumentType(mimeType)
	var doc *html.Document
	if isImage {
		doc = html.NewImageDocument(mimeType, baseDir)
		doc.CSSResourceFetcher = cssFetcher
	} else {
		var err error
		if doc, err = html.ParseDocumentWithBaseURL(content, mimeType, baseDir, cssFetcher, scriptFetcher); err != nil {
			return nil
		}
	}
	doc.Source = src
	doc.CommitSecurityOrigin(request.RequestorOrigin)
	// A response without bytes leaves the image document empty
	// (ImageDocumentParser::AppendBytes, core/html/image_document.cc:140-143
	// @ feb46ee8).
	if isImage && content != "" {
		loadImageDocument(ctx, doc, src.URL, []byte(content))
	}
	owner.DisconnectContentFrame()
	owner.NestedDocument = doc
	return doc
}

// loadImageDocument gives the image document doc of the response data from url
// its elements and title. The image is decoded from that response into the
// image caches, under the request the <img> makes for it, so a network, data:,
// file: or absolute URL whose response decodes is not requested again; a
// relative one is still asked whether it is SVG on every layout pass
// (LOU-633).
// ImageDocumentParser::AppendBytes hands the bytes it received to the image
// element's resource (core/html/image_document.cc:140-182), and ::Finish
// titles the document when the image has decoded (:184-197), both @
// feb46ee808abee961e9321277b70b55697d3f8ad.
func loadImageDocument(ctx *LayoutContext, doc *html.Document, url string, data []byte) {
	imgSrc := doc.CreateImageDocumentStructure(url)
	response := responseImageFetcher{images.FetcherForDocument(ctx.ImageFetcher, doc), data}
	// Sizing it as the <img> does fills the caches the <img> reads. A broken
	// image has no size, which gives no title.
	info, _ := imageNaturalSizingInfo(urlpkg.CompleteURL(imgSrc, doc.BaseDir), response, graphics.RespectImageOrientation)
	doc.SetImageDocumentTitle(url, int(info.Size.Width), int(info.Size.Height))
}

// responseImageFetcher answers an image request with a response already
// received, making the request as requests does (nil: as a request nothing
// says anything about).
type responseImageFetcher struct {
	requests images.ImageFetcher
	data     []byte
}

func (f responseImageFetcher) CreateRequest(url string) images.ImageRequest {
	if f.requests == nil {
		return images.NewImageRequest(url)
	}
	return f.requests.CreateRequest(url)
}

func (f responseImageFetcher) Fetch(images.ImageRequest) (images.ImageResponse, error) {
	return images.ImageResponse{Data: f.data}, nil
}

// isSelfReferentialURL reports whether the frame of owner must not be loaded
// from url because two of the documents around it have that URL already: one
// level of self-reference is allowed, a second is not, which ends the
// recursion of a document that embeds itself. The document in the frame does
// not count, and about: URLs, a srcdoc document's among them, are exempt. It
// holds for whatever makes the frame navigate: an attribute of its
// owner or script (NavigationRequest::WillStartRequest). Mirrors
// NavigationRequest::IsSelfReferentialURL
// (content/browser/renderer_host/navigation_request.cc:9793-9826, called at
// :9664, @ feb46ee808abee961e9321277b70b55697d3f8ad).
//
// Divergence: a caller of layout need not give the top-level document a URL
// (Document.Source), and most do not. A page that embeds itself is loaded one
// level deeper then than in Chrome. So is a document that has a relative URL
// here (html.Document.BaseDir) and is embedded in itself by its absolute one.
func isSelfReferentialURL(owner *html.Node, url string) bool {
	if urlpkg.ProtocolIs(url, "about") {
		return false
	}
	withoutFragment := func(url string) string {
		url, _, _ = strings.Cut(url, "#")
		return url
	}
	foundSelfReference := false
	for doc := owner.GetDocument(); doc != nil; doc = doc.Source.Container {
		if doc.Source.URL != "" && withoutFragment(doc.Source.URL) == withoutFragment(url) {
			if foundSelfReference {
				return true
			}
			foundSelfReference = true
		}
	}
	return false
}

// updateStyleAndLayoutOfChildFrames styles and lays out the document in each
// child frame of doc, whose own layout is finished and gave root as its root
// element's fragment, and makes the frame's root a child of the fragment of
// the element that embeds it. Mirrors the end of
// LocalFrameView::UpdateStyleAndLayoutIfNeededRecursive
// (core/frame/local_frame_view.cc:3687-3750 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :3340-3403 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which updates the view's own
// document first and then recurses into its child frame views. So a layout
// pass updates the style of a frame's document once, at the size the
// embedding document's finished layout gives the frame: the sizes that
// layout tried on the way (a flex or grid item is measured before it is laid
// out, a box or a page that gets a scrollbar is laid out again) start no
// transition of a viewport-relative length.
//
// Blink loads the frame of an <iframe> when it is inserted, box or no box
// (HTMLFrameElementBase::DidNotifySubtreeInsertionsToDocument,
// core/html/html_frame_element_base.cc:200-211 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so one that layout reached no
// box of is loaded here. An <object> is loaded only when layout reaches its
// box. A frame owner with no box is not displayed (display: none), nor is the
// document in it (html.Document.DisplayNoneChangedForFrame). That document is
// styled, in an empty viewport, for script to read, but not laid out, and
// this loads its frames in turn. An owner whose source was taken away, or
// changed to one that did not load (CurrentContentDocument), loses its
// document (DisconnectContentFrame). root is nil when nothing lays doc out.
//
// Divergence: every pass updates every frame. In Blink a pass that script
// forces (Document::UpdateStyleAndLayout, core/dom/document.cc:3053-3085 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) updates the document that is
// asked and those that embed it, and leaves the frames in it for the next
// animation frame.
func updateStyleAndLayoutOfChildFrames(ctx *LayoutContext, doc *html.Document, root *PhysicalFragment) {
	var owners []*html.Node
	var collect func(n *html.Node)
	collect = func(n *html.Node) {
		if mayEmbedDocument(n) {
			owners = append(owners, n)
		}
		n.ForEachShadowIncludingChild(collect)
	}
	if doc.Root != nil {
		collect(doc.Root)
	}
	if len(owners) == 0 {
		return
	}
	fragments := frameOwnerFragments(root)
	for _, owner := range owners {
		boxes := fragments[owner]
		// Layout loaded the frame of an <iframe> whose box it reached.
		if len(boxes) == 0 && owner.HasHTMLTagName("iframe") {
			openFrameOwnerURL(ctx, owner)
		}
		child := CurrentContentDocument(owner, ctx.BaseDir)
		if child == nil {
			owner.DisconnectContentFrame()
			continue
		}
		if len(boxes) == 0 {
			// Not computeDocumentStyles: a document that is not displayed
			// runs no transitions.
			maps.Copy(ctx.ComputedStyles, css.ApplyStylesToDocumentWithFontSelector(child, 0, 0, text.NewCSSFontSelector(ctx.FontConfig)))
			// After the recalc, which starts the animations of what it takes
			// for displayed.
			child.DisplayNoneChangedForFrame()
			updateStyleAndLayoutOfChildFrames(frameLayoutContext(ctx, child), child, nil)
			continue
		}
		// The frame's viewport is the content box of its owner. An owner
		// that is repeated (in a table header, on each page) has one frame.
		size, border, padding := geomSizeToOld(boxes[0].Size), boxes[0].BoxData.Border, boxes[0].BoxData.Padding
		fragment, offset := layoutNestedDocument(ctx, owner, child,
			max(0, size.Width-border.Left-border.Right-padding.Left-padding.Right),
			max(0, size.Height-border.Top-border.Bottom-padding.Top-padding.Bottom))
		if fragment == nil {
			continue
		}
		link := ChildLink{Offset: geometry.PhysicalOffsetFromF64Round(offset.X, offset.Y), Fragment: fragment}
		for _, box := range boxes {
			box.Children = append(box.Children, link)
		}
	}
}

// mayEmbedDocument reports whether n has a content document, or is an <iframe>,
// which updateStyleAndLayoutOfChildFrames may give one.
func mayEmbedDocument(n *html.Node) bool {
	return n.NestedDocument != nil || n.HasHTMLTagName("iframe")
}

// frameOwnerFragments returns the box fragments under root, if there is one,
// of the elements mayEmbedDocument reports, by element.
func frameOwnerFragments(root *PhysicalFragment) map[*html.Node][]*PhysicalFragment {
	fragments := make(map[*html.Node][]*PhysicalFragment)
	var walk func(f *PhysicalFragment)
	walk = func(f *PhysicalFragment) {
		if f.Node != nil && mayEmbedDocument(f.Node) && f.IsCSSBox() {
			if boxes := fragments[f.Node]; !slices.Contains(boxes, f) {
				fragments[f.Node] = append(boxes, f)
			}
		}
		for _, child := range f.Children {
			walk(child.Fragment)
		}
		for _, line := range f.unshown {
			walk(line.link.Fragment)
		}
	}
	if root != nil {
		walk(root)
	}
	return fragments
}

// frameLayoutContext returns the context of doc, the document in a frame of
// ctx's document: what loading the frames in it needs, and what laying it out
// inherits. The frame's viewport is left to the caller.
func frameLayoutContext(ctx *LayoutContext, doc *html.Document) *LayoutContext {
	return &LayoutContext{
		// Relative URLs reach the fetchers already completed against this.
		BaseDir: doc.BaseDir,
		// The document's images are requested from its own origin.
		ImageFetcher:    images.FetcherForDocument(ctx.ImageFetcher, doc),
		DocumentFetcher: ctx.DocumentFetcher,
		FontConfig:      ctx.FontConfig,
		ComputedStyles:  ctx.ComputedStyles,
		HideScrollbars:  ctx.HideScrollbars,
	}
}

// layoutNestedDocument styles and lays out a nested (iframe/object)
// document using the given physical dimensions as the viewport. Every
// relative URL in the document is completed against doc.BaseDir where it is
// used (Document::CompleteURL, document.cc:7553 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520), so the fetchers see URLs
// already completed. The document's frames are laid out after it
// (updateStyleAndLayoutOfChildFrames). Returns the root element's fragment
// and the physical offset of its border box in the viewport, scrolled; the
// fragment is nil when the document has no root element or the root no box.
//
// owner is the frame's owner element: it may turn the frame's scrollbars off
// (frameOwnerScrollbarsOff), and an <object> or <embed> sizes the root of an
// SVG document (SVGRootFillsFrame).
func layoutNestedDocument(ctx *LayoutContext, owner *html.Node, doc *html.Document, vpWidth, vpHeight float64) (*PhysicalFragment, PhysicalOffset) {
	nestedCtx := frameLayoutContext(ctx, doc)
	nestedCtx.ViewportWidth, nestedCtx.ViewportHeight = vpWidth, vpHeight
	nestedCtx.FrameViewCannotHaveScrollbars = frameOwnerScrollbarsOff(owner)
	nestedCtx.SVGRootFillsFrame = doc.IsSVGDocument() && owner.IsPlugInElement()
	computedStyles := computeDocumentStyles(doc, vpWidth, vpHeight, nestedCtx.ImageFetcher, text.NewCSSFontSelector(ctx.FontConfig))
	// The page's: what script reads of a frame's document it reads there.
	maps.Copy(ctx.ComputedStyles, computedStyles)

	rootElement := findRootElement(doc.Root)
	if rootElement == nil {
		return nil, PhysicalOffset{}
	}

	stylesheets := css.ActiveDocumentStylesheets(doc, vpWidth, vpHeight)
	treeBuilder := &LayoutTreeBuilder{
		styles:         computedStyles,
		stylesheets:    stylesheets,
		viewportWidth:  vpWidth,
		viewportHeight: vpHeight,
		fontConfig:     ctx.FontConfig,
	}
	layoutRoot := treeBuilder.BuildLayoutTree(rootElement)

	result, rootSpace, rootOffset := layoutRootInView(nestedCtx, layoutRoot, false)
	if result == nil || result.Fragment == nil {
		return nil, PhysicalOffset{}
	}
	updateStyleAndLayoutOfChildFrames(nestedCtx, doc, result.Fragment)
	// The frame's LayoutView scrolls its document as the top-level one
	// does (LayoutEngine.Layout): each LocalFrameView has its own layout
	// viewport, its LayoutView's scrollable area
	// (LocalFrameView::LayoutViewport, core/frame/local_frame_view.cc:
	// 4477-4480 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The requested
	// offset is on the frame's Document node, and the scrolled content
	// offset moves the root; fragmentToBox takes it back off the
	// fixed-position boxes the view contains (shiftViewFixedBoxes).
	rootRelative := rootRelativeOffset(result, rootSpace)
	scrollDX, scrollDY := nestedCtx.LayoutView.updateScrollBox(doc.Root, doc.Root.ScrollOffset, result.Fragment, rootOffset, rootRelative, rootSpace.WritingDirection)
	rootOffset = PhysicalOffset{X: rootOffset.X + rootRelative.X - scrollDX, Y: rootOffset.Y + rootRelative.Y - scrollDY}
	layoutRoot.TreeScopeSVGResources = treeScopeSVGResources(doc.Root, computedStyles, nestedCtx.SVGRoots)
	return result.Fragment, rootOffset
}

// computeDocumentStyles is the style phase shared by the top-level and
// nested-document layouts. Its first two steps are steps of Blink's
// Document::UpdateStyleAndLayoutTreeForThisDocument (core/dom/document.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It makes the user-agent shadow
// trees that elements scheduled, so that the cascade's slot assignment sees
// them (ProcessScheduledShadowTreeCreationsNow, :2616). It brings the shadow
// trees of the <use> elements up to date (UpdateUseShadowTreesIfNeeded,
// :2710). Then it decides each <img>'s layout disposition, runs the cascade
// (building fonts from fontSelector), resolves logical properties, and
// applies the fallback-content host style callback. The disposition must be
// known before the cascade because it changes replaced-ness
// (text-decoration propagation) and the host's style, as in Blink where
// SetLayoutDisposition triggers a style recalc (html_image_element.cc:1165-1170 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520). The host callback runs after
// logical-property resolution so it sees the final width/height, as
// Blink's AdjustHostStyle does.
//
// This is the document's style recalc: it runs its CSS transitions, so a
// layout pass does it once.
func computeDocumentStyles(doc *html.Document, vpWidth, vpHeight float64, fetcher images.ImageFetcher, fontSelector css.FontSelector) map[*html.Node]*css.Style {
	doc.ProcessScheduledShadowTreeCreationsNow()
	doc.UpdateUseShadowTreesIfNeeded()
	resetImageLayoutDispositions(doc, doc.Root, vpWidth, vpHeight, fetcher)
	styles := css.ApplyStylesAndTransitionsToDocument(doc, vpWidth, vpHeight, fontSelector)
	css.AdjustImageFallbackHostStylesInTree(doc.Root, styles)
	return styles
}

// resetImageLayoutDispositions chooses the image of every <img> under root,
// shadow trees included, for the viewport (css.SelectSourceURL), then sets
// the <img> to primary content when its image is potentially available and to fallback content
// otherwise. Mirrors HTMLImageElement::ResetLayoutDisposition
// (html_image_element.cc:1066-1088 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520): EnsurePrimaryContent when
// ImageLoader::ImageIsPotentiallyAvailable, else
// EnsureCollapsedOrFallbackContent (kCollapsed is not ported). louis14 lays
// out statically, so the disposition is recomputed on every layout pass
// rather than on load completion; the pass is idempotent. The URL is completed
// against the document's base before the availability check, as
// ImageLoader::ImageSourceToKURL does (image_loader.cc:746 @ the same SHA).
func resetImageLayoutDispositions(doc *html.Document, root *html.Node, vpWidth, vpHeight float64, fetcher images.ImageFetcher) {
	if root.Type == html.ElementNode && root.TagName == "img" {
		css.SelectSourceURL(doc, root, vpWidth, vpHeight)
		imageFetcher := images.FetcherWithCrossOrigin(fetcher, root.CrossOriginAttribute())
		if images.ImageIsPotentiallyAvailable(urlpkg.CompleteURL(root.ImageSourceURL(), doc.BaseDir), imageFetcher) {
			root.LayoutDisposition = html.LayoutDispositionPrimaryContent
		} else {
			root.LayoutDisposition = html.LayoutDispositionFallbackContent
		}
	}
	root.ForEachShadowIncludingChild(func(c *html.Node) {
		resetImageLayoutDispositions(doc, c, vpWidth, vpHeight, fetcher)
	})
}

// nonLayoutTags are elements that never participate in layout as root content.
var nonLayoutTags = map[string]bool{
	"link": true, "meta": true, "style": true, "script": true,
	"title": true, "head": true, "base": true, "noscript": true,
}

// findRootElement finds the root layout element in the document tree.
// Prefers <html>, then <body>, then falls back to the first renderable element.
// Skips elements that never participate in layout (link, meta, style, etc.).
func findRootElement(node *html.Node) *html.Node {
	if node.Type == html.ElementNode && node.TagName != "document" && !nonLayoutTags[node.TagName] {
		return node
	}
	// First pass: look for <html>.
	for _, child := range node.Children {
		if child.Type == html.ElementNode && child.TagName == "html" {
			return child
		}
	}
	// Second pass: look for <body>.
	for _, child := range node.Children {
		if child.Type == html.ElementNode && child.TagName == "body" {
			return child
		}
	}
	// Third pass: look for any renderable element child (skip non-layout tags).
	for _, child := range node.Children {
		if child.Type == html.ElementNode && !nonLayoutTags[child.TagName] {
			return child
		}
	}
	// Fall back: first element child recursively, still skipping non-layout tags.
	for _, child := range node.Children {
		if child.Type == html.ElementNode && !nonLayoutTags[child.TagName] {
			if found := findRootElement(child); found != nil {
				return found
			}
		}
	}
	return nil
}

// fragmentToBox converts a PhysicalFragment tree into the Box tree
// expected by the renderer. absX/absY are the absolute position of
// this fragment's border-box top-left corner.
func fragmentToBox(frag *PhysicalFragment, parent *Box, absX, absY float64) *Box {
	node, style := frag.Node, frag.Style
	if frag.IsFragmentainerBox() {
		// A column box is laid out on the multicol node itself, so its
		// fragment carries the multicol's node and style (Blink
		// FragmentBuilder sets layout_object_ = node.GetLayoutBox(),
		// fragment_builder.h:541 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
		// but it is no CSS box (IsCSSBox) and paints no box of its own:
		// BoxFragmentPainter::PaintBlockChild goes straight to PaintObject
		// for a fragmentainer (paint/box_fragment_painter.cc:1194-1210 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). no Blink analog for
		// the Box: the paint tree gets an anonymous block in its place.
		node = nil
		style = css.CreateAnonymousStyleWithDisplay(frag.Style, string(css.DisplayBlock))
	}
	box := &Box{
		Node:                          node,
		Style:                         style,
		X:                             absX,
		Y:                             absY,
		Width:                         frag.Size.WidthF64(),
		Height:                        frag.Size.HeightF64(),
		Parent:                        parent,
		ClipContentToBorderBox:        frag.ClipContentToBorderBox,
		GapGeometry:                   frag.GapGeometry,
		IsColumnBox:                   frag.IsColumnBox(),
		IsLineBox:                     frag.Type == FragmentLineBox,
		IsEmptyLineBox:                frag.IsEmptyLineBox,
		BaseDirection:                 frag.BaseDirection,
		IsMulticolContainer:           frag.IsMulticolContainer,
		OverflowClipAxes:              frag.GetOverflowClipAxes(),
		IsFieldsetContainer:           frag.IsFieldsetContainer,
		IsRenderedLegend:              frag.IsRenderedLegend(),
		AppliedTextDecorations:        frag.AppliedTextDecorations,
		IsFirstTextOnLine:             frag.IsFirstTextOnLine,
		IsLastTextOnLine:              frag.IsLastTextOnLine,
		OutOfFlowContainer:            frag.OutOfFlowContainingNode,
		HasCollapsedBorders:           frag.HasCollapsedBorders,
		TableGridRect:                 frag.TableGridRect,
		TableCollapsedBorders:         frag.TableCollapsedBorders,
		TableCollapsedBordersGeometry: frag.TableCollapsedBordersGeometry,
		PaintGroup:                    frag.PaintGroup,
		IsHiddenForPaint:              frag.IsHiddenForPaint || (parent != nil && parent.IsHiddenForPaint),
		IsEllipsis:                    frag.IsEllipsis,
		HyphenOf:                      frag.HyphenOf,
		HyphenIsLineLeft:              frag.HyphenIsLineLeft,
		TextNode:                      frag.TextNode,
		BidiLevel:                     frag.BidiLevel,
		TextOffset:                    frag.TextOffset,
		laidText:                      frag.laidText,
		IsInlineBox:                   frag.IsInlineBox(),
		IsLineBreak:                   frag.IsLineBreak,
		HasSoftWrapToNextLine:         frag.HasSoftWrapToNextLine,
		HasForcedBreak:                frag.HasForcedBreak,
		TextShapeResult:               frag.TextShapeResult,
		TextFitScale:                  frag.TextFitScale,
		AnnotationMetrics:             frag.AnnotationMetrics,
	}

	// Text fragments carry their rendered text content.
	if frag.Type == FragmentText {
		box.Text = frag.TextContent
		box.IsVerticalText = frag.WritingDirection.IsVertical()
		box.IsSidewaysLR = frag.WritingDirection.WM == WritingModeSidewaysLR
		box.IsSidewaysRL = frag.WritingDirection.WM == WritingModeSidewaysRL
		// CSS Writing Modes §5.1: in vertical-rl/lr with text-orientation: mixed
		// (the default), Latin/etc. characters are rendered sideways (90° CW).
		// Only text-orientation: upright uses the vertical stacking path.
		if box.IsVerticalText && !box.IsSidewaysRL && !box.IsSidewaysLR {
			to := ""
			if frag.Style != nil {
				to, _ = frag.Style.Get("text-orientation")
			}
			if to != "upright" {
				box.IsSidewaysRL = true
				// Track when the original CSS writing-mode was vertical-lr so
				// decoration painters can place the underline on the correct side.
				// Both vertical-rl and vertical-lr with mixed text-orientation end
				// up with IsSidewaysRL=true; IsWritingModeVerticalLR disambiguates.
				box.IsWritingModeVerticalLR = frag.WritingDirection.WM == WritingModeVerticalLR
			}
		}
	}

	// Apply box model edges if present.
	if frag.BoxData != nil {
		box.Margin = css.BoxEdge{
			Top: frag.BoxData.Margin.Top, Right: frag.BoxData.Margin.Right,
			Bottom: frag.BoxData.Margin.Bottom, Left: frag.BoxData.Margin.Left,
		}
		box.Border = css.BoxEdge{
			Top: frag.BoxData.Border.Top, Right: frag.BoxData.Border.Right,
			Bottom: frag.BoxData.Border.Bottom, Left: frag.BoxData.Border.Left,
		}
		box.Padding = css.BoxEdge{
			Top: frag.BoxData.Padding.Top, Right: frag.BoxData.Padding.Right,
			Bottom: frag.BoxData.Padding.Bottom, Left: frag.BoxData.Padding.Left,
		}
		box.Scrollbar = css.BoxEdge{
			Top: frag.BoxData.Scrollbar.Top, Right: frag.BoxData.Scrollbar.Right,
			Bottom: frag.BoxData.Scrollbar.Bottom, Left: frag.BoxData.Scrollbar.Left,
		}
	}

	// CSS position applies to boxes (elements), never to text runs.
	// In Blink, NGPhysicalTextFragment does not carry a position property —
	// only NGPhysicalBoxFragment does. Text fragments inherit their parent's
	// complete style (including position: relative), but must not be classified
	// as positioned elements in the paint layer, or they corrupt paint order.
	if box.Style != nil && frag.Type != FragmentText && !frag.IsFragmentainerBox() {
		box.Position = box.Style.GetPosition()
		if box.Style.HasExplicitZIndex() {
			box.ZIndex = box.Style.GetZIndex()
		}
	}

	// Connect LayoutInputNode ↔ Box bidirectional link for DOM-ordered paint.
	// Only for element nodes: text nodes can produce multiple fragments (split
	// across lines), and anonymous boxes don't have a stable identity.
	box.IsBlockInInline = frag.LayoutNode != nil && frag.LayoutNode.IsBlockInInline()
	if lin := frag.LayoutNode; lin != nil && !lin.IsText() && !lin.IsAnonymous() && !frag.IsFragmentainerBox() {
		box.LayoutNode = lin
		box.DOMIndex = lin.DOMIndex
		lin.Box = box
		// Propagate ::marker style and resolved content from layout input to box.
	}

	// Content area origin = border-box + border + padding, moved by the
	// scroll translation when this is a scrolled scroll container.
	scrollDX, scrollDY := applyScrollableArea(frag, box)
	contentX := absX + box.Border.Left + box.Padding.Left - scrollDX
	contentY := absY + box.Border.Top + box.Padding.Top - scrollDY

	// Convert children. Child offsets are relative to the content area.
	for _, childLink := range frag.Children {
		childAbsX := contentX + childLink.Offset.LeftF64()
		childAbsY := contentY + childLink.Offset.TopF64()
		childBox := fragmentToBox(childLink.Fragment, box, childAbsX, childAbsY)
		if childBox.FrameView() != nil {
			// The root of a frame's document: layoutNestedDocument placed
			// it moved and scrolled, with the boxes its view contains.
			shiftViewFixedBoxes(childBox)
		}
		box.Children = append(box.Children, childBox)
	}
	for _, u := range frag.unshown {
		offset := u.link.Offset
		box.unshown = append(box.unshown, unshownBox{u.before, fragmentToBox(u.link.Fragment, box, offset.LeftF64(), offset.TopF64())})
	}

	return box
}

// stickyScrollport holds the scrollport rect for a sticky scroll container,
// in page coordinates.
type stickyScrollport struct {
	x, y, width, height float64
}

// stickyContainingBlock returns the bounds of the element's sticky containing
// block — the nearest block ancestor that is not the scroll container.
// Per CSS Position 3 §6.3, the sticky containing block is the padding-box of
// the nearest block-level proper ancestor of the sticky element (not the scroll
// container itself). We approximate this as the parent box's content area.
func stickyContainingBlock(box *Box) (x, y, width, height float64) {
	p := box.Parent
	if p == nil {
		return 0, 0, 0, 0
	}
	// CB is the parent's padding-box (border-box minus border).
	cbX := p.X + p.Border.Left
	cbY := p.Y + p.Border.Top
	cbW := p.Width - p.Border.Left - p.Border.Right
	cbH := p.Height - p.Border.Top - p.Border.Bottom
	return cbX, cbY, cbW, cbH
}

// computeStickyOffset computes the sticky push delta (dx, dy) for a sticky box
// within its scroll container's scrollport sp. The box and sp are in page
// coordinates, the box already moved by the scroll offsets.
//
// Mirrors Blink's StickyPositionScrollingConstraints::ComputeStickyOffset @
// third_party/blink/renderer/core/paint/sticky_position_scrolling_constraints.cc
// (Chromium SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f), simplified.
func computeStickyOffset(box *Box, sp stickyScrollport) (dx, dy float64) {
	if box.Style == nil {
		return 0, 0
	}
	off := box.Style.GetPositionOffsetResolved(sp.width, sp.height)

	cbX, cbY, cbW, cbH := stickyContainingBlock(box)

	// Top constraint: push down if element's top edge is above (spY + top inset).
	if off.HasTop {
		threshold := sp.y + off.Top
		if box.Y < threshold {
			// Clamp: cannot push element below containing block's bottom edge.
			maxDY := (cbY + cbH) - (box.Y + box.Height)
			if maxDY < 0 {
				maxDY = 0
			}
			dy = math.Min(threshold-box.Y, maxDY)
		}
	}

	// Bottom constraint: push up if element's bottom edge is below
	// (spY + spHeight - bottom inset). Bottom constraint is applied after top.
	if off.HasBottom {
		threshold := sp.y + sp.height - off.Bottom
		elemBottom := box.Y + dy + box.Height
		if elemBottom > threshold {
			// Clamp: top constraint takes priority; cannot push above CB top.
			minDY := cbY - box.Y
			if minDY > 0 {
				minDY = 0
			}
			dy = math.Max(dy-(elemBottom-threshold), minDY)
		}
	}

	// Left constraint: push right if element's left edge is left of (spX + left inset).
	if off.HasLeft {
		threshold := sp.x + off.Left
		if box.X < threshold {
			maxDX := (cbX + cbW) - (box.X + box.Width)
			if maxDX < 0 {
				maxDX = 0
			}
			dx = math.Min(threshold-box.X, maxDX)
		}
	}

	// Right constraint: push left if element's right edge is right of
	// (spX + spWidth - right inset). Right constraint is applied after left.
	if off.HasRight {
		threshold := sp.x + sp.width - off.Right
		elemRight := box.X + dx + box.Width
		if elemRight > threshold {
			minDX := cbX - box.X
			if minDX > 0 {
				minDX = 0
			}
			dx = math.Max(dx-(elemRight-threshold), minDX)
		}
	}

	return dx, dy
}

// FrameView returns the box of the view b is the document element's box
// in — the LayoutView's, which carries the view's scroll offset and range
// and whose node is the Document node — or nil for any other box.
func (b *Box) FrameView() *Box {
	if root := b.LayoutNode; root.IsDocumentElement() {
		if view := root.LayoutView(); view != nil {
			return view.ScrollBox()
		}
	}
	return nil
}

// shiftViewFixedBoxes takes back from the fixed-position boxes the view contains
// the shift (LayoutView.rootShift) they got with rootBox, the document element's
// box. A root that contains fixed-position boxes keeps its own, though not those
// of the top layer. A document element without a layout object has no view.
func shiftViewFixedBoxes(rootBox *Box) {
	root := rootBox.LayoutNode
	view := root.LayoutView()
	if view == nil || view.rootShift == (PhysicalOffset{}) {
		return
	}
	for _, child := range rootBox.Children {
		if child.Position == css.PositionFixed && (!root.IsFixedContainer() || root.HoldsForLayoutView(child.LayoutNode)) {
			shiftBox(child, -view.rootShift.X, -view.rootShift.Y)
		}
	}
}

// shiftBox recursively shifts a box and all its descendants by (dx, dy).
func shiftBox(box *Box, dx, dy float64) {
	if box == nil {
		return
	}
	box.X += dx
	box.Y += dy
	for _, child := range box.Children {
		shiftBox(child, dx, dy)
	}
}

// ViewScrollport returns the scrollport of the view b is the document
// element's box in — the view's overflow clip rect, which leaves out its
// scrollbars and gutters and does not move with the scroll, at the view's
// place in the page: the content box of a frame's owner, or the page's
// origin — and whether b is a document element's box at all.
func (b *Box) ViewScrollport() (PhysicalRect, bool) {
	if b.FrameView() == nil {
		return PhysicalRect{}, false
	}
	clip := b.LayoutNode.LayoutView().OverflowClipRect()
	if owner := b.Parent; owner != nil {
		clip.Offset.X += owner.X + owner.Border.Left + owner.Padding.Left
		clip.Offset.Y += owner.Y + owner.Border.Top + owner.Padding.Top
	}
	return clip, true
}

// applyStickyOffsets walks the box tree, the boxes already moved by their
// scrollers' offsets, and applies sticky positioning offsets. scrollport is
// that of box's nearest scroll container: a box's own when IsScrollContainer,
// else the view's of the document box is in (ViewScrollport), frames'
// documents included. Mirrors PaintLayer::ContainingScrollContainerLayer
// (core/paint/paint_layer.cc:275-292 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which stops at scroll
// containers and at the view's layer.
//
// This mirrors Blink's paint-time sticky offset application from
// PaintLayer::ApplyTransform (paint_layer.cc), adapted for post-layout box-tree
// traversal in louis14's static rendering model.
func applyStickyOffsets(box *Box, scrollport stickyScrollport) {
	if box == nil {
		return
	}
	if view, ok := box.ViewScrollport(); ok {
		scrollport = stickyScrollport{x: view.Offset.X, y: view.Offset.Y, width: view.Size.Width, height: view.Size.Height}
	}

	// Apply sticky offset to this element before processing children.
	if box.Position == css.PositionSticky {
		dx, dy := computeStickyOffset(box, scrollport)
		if dx != 0 || dy != 0 {
			shiftBox(box, dx, dy)
		}
	}

	// Determine scrollport for children. If this box is a scroll container,
	// the children's sticky scrollport is this box's content area.
	childScrollport := scrollport
	if box.IsScrollContainer() {
		// Content area: border-box minus border and padding.
		childScrollport = stickyScrollport{
			x:      box.X + box.Border.Left + box.Padding.Left,
			y:      box.Y + box.Border.Top + box.Padding.Top,
			width:  box.Width - box.Border.Left - box.Border.Right - box.Padding.Left - box.Padding.Right,
			height: box.Height - box.Border.Top - box.Border.Bottom - box.Padding.Top - box.Padding.Bottom,
		}
	}

	for _, child := range box.Children {
		applyStickyOffsets(child, childScrollport)
	}
}

// ReverseAndMirrorRunes returns s with its Unicode code points reversed and
// bidi-mirrored per UAX#9 rule L4. Characters with the Bidi_Mirrored property
// are substituted with their mirror glyph during reversal. This converts RTL
// text from logical (Unicode) order to visual order for left-to-right
// rendering; applied again, it converts visual order back to logical.
func ReverseAndMirrorRunes(s string) string {
	runes := []rune(s)
	for i, j := 0, len(runes)-1; i <= j; i, j = i+1, j-1 {
		ri, rj := runes[i], runes[j]
		ri = bidiMirror(ri)
		rj = bidiMirror(rj)
		runes[i], runes[j] = rj, ri
	}
	return string(runes)
}

// bidiMirror returns the bidi-mirrored glyph for paired bracket and
// punctuation characters (Unicode Bidi_Mirrored property, UAX#9 L4).
// Returns the same rune if no mirror exists.
func bidiMirror(r rune) rune {
	switch r {
	case '(':
		return ')'
	case ')':
		return '('
	case '<':
		return '>'
	case '>':
		return '<'
	case '[':
		return ']'
	case ']':
		return '['
	case '{':
		return '}'
	case '}':
		return '{'
	case '\u00AB': // «
		return '\u00BB' // »
	case '\u00BB': // »
		return '\u00AB' // «
	case '\u2039': // ‹
		return '\u203A' // ›
	case '\u203A': // ›
		return '\u2039' // ‹
	case '\u2045': // ⁅
		return '\u2046' // ⁆
	case '\u2046': // ⁆
		return '\u2045' // ⁅
	case '\u207D': // ⁽
		return '\u207E' // ⁾
	case '\u207E': // ⁾
		return '\u207D' // ⁽
	case '\u208D': // ₍
		return '\u208E' // ₎
	case '\u208E': // ₎
		return '\u208D' // ₍
	case '\u2308': // ⌈
		return '\u2309' // ⌉
	case '\u2309': // ⌉
		return '\u2308' // ⌈
	case '\u230A': // ⌊
		return '\u230B' // ⌋
	case '\u230B': // ⌋
		return '\u230A' // ⌊
	case '\u2329': // 〈
		return '\u232A' // 〉
	case '\u232A': // 〉
		return '\u2329' // 〈
	case '\u27E8': // ⟨
		return '\u27E9' // ⟩
	case '\u27E9': // ⟩
		return '\u27E8' // ⟨
	}
	return r
}
