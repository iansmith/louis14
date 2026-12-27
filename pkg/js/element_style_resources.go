package js

import (
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/images"
	stdnet "louis14/std/net"
)

// This file ports the part of Blink's ElementStyleResources (core/css/
// resolver/element_style_resources.cc) that script can observe: which images
// the styles of the document have requested, and when each has loaded.
// Layout and paint load the same images through the same caches
// (pkg/images), at once; here the load ends when Blink's can, after the task
// that requested it.

// styleImage is the image of a url() the styles of rendered elements have:
// Blink's StyleFetchedImage and its ImageResourceContent.
type styleImage struct {
	url string
	// fetcher is what the image was requested through: for a blob: URL the
	// blob it named then (Engine.fetcherForURL).
	fetcher images.ImageFetcher
	// loaded is true once the request has ended (finishStyleImageLoads), and
	// at once for a data: URL and an image the document already had.
	loaded bool
	// elements are the elements whose style had the image while they were
	// rendered.
	elements map[*html.Node]bool
	// content is the image once hasContent, nil for a broken one.
	content    *imageContent
	hasContent bool
}

// styleImageKey is the key of the image at url in eventLoop.styleImages, as
// the memory cache has it.
func styleImageKey(url string) string { return images.RemoveFragmentIdentifierIfNeeded(url) }

// loadPendingStyleImages requests the images of the styles the last layout
// computed, which are those of all the page's documents. Each document loads
// its own images, against its own base URL and from its own origin:
// StyleImageLoader is made with element_.GetDocument()
// (element_style_resources.cc:463 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :413 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Mirrors
// ElementStyleResources::LoadPendingImages (:443 @ feb46ee8, :393 @ a9f50e52)
// for the properties whose url() is a CSSImageValue (imageProperties); an
// element that is not rendered requests none
// (StyleResolverState::LoadPendingResources, core/css/resolver/
// style_resolver_state.cc:307 @ feb46ee8, :281 @ a9f50e52).
func (l *eventLoop) loadPendingStyleImages() {
	ctx := l.page.ctx
	// The elements that inherit a value have the same text: each property's
	// last one is kept with its URLs.
	last := make([]struct {
		value string
		urls  []string
	}, len(imageProperties))
	for node, style := range ctx.layoutStyles {
		for i, property := range imageProperties {
			value := cascadedValue(style, property)
			if !strings.Contains(value, "(") {
				continue
			}
			if value != last[i].value {
				last[i].value, last[i].urls = value, imageURLs(value)
			}
			if len(last[i].urls) == 0 || !ctx.isRendered(node) {
				continue
			}
			for _, url := range last[i].urls {
				l.loadStyleImage(node, url)
			}
		}
	}
}

// imageURLs returns the URL of each url() in value, a list of images.
func imageURLs(value string) []string {
	var urls []string
	for _, item := range css.SplitTopLevelCommas(value) {
		if url, _, ok := css.ConsumeURL(item); ok && url != "" {
			urls = append(urls, url)
		}
	}
	return urls
}

// loadStyleImage requests the image at url for the style of node, unless a
// style of its document already has.
func (l *eventLoop) loadStyleImage(node *html.Node, url string) {
	doc := l.page.ctx.documentOf(node)
	key := styleImageKey(url)
	image := l.styleImages[doc][key]
	if image == nil {
		e := l.engineOf(doc)
		fetcher := images.FetcherForDocument(e.fetcherForURL(url), doc)
		request := e.availableImageRequest(e.ctx, node, url, fetcher)
		available, isAvailable := e.availableImages[request.URL]
		image = &styleImage{
			url:        url,
			fetcher:    fetcher,
			loaded:     stdnet.IsDataURL(url) || isAvailable && available == request,
			elements:   map[*html.Node]bool{},
			hasContent: !e.canRequestImage(url),
		}
		if !image.loaded {
			l.loadingStyleImages = append(l.loadingStyleImages, image)
		}
		if l.styleImages[doc] == nil {
			l.styleImages[doc] = make(map[string]*styleImage)
		}
		l.styleImages[doc][key] = image
	}
	image.elements[node] = true
}

// finishStyleImageLoads ends the requests the styles made so far. The page
// calls it between two tasks (runPostedTasks) and at the end of a frame
// (updateAllLifecyclePhases): the task that requested an image does not find
// it loaded, a later one does.
func (l *eventLoop) finishStyleImageLoads() {
	for _, image := range l.loadingStyleImages {
		image.loaded = true
	}
	l.loadingStyleImages = nil
}

// loadedContent returns the image, nil while it loads and for a broken one.
func (i *styleImage) loadedContent() *imageContent {
	if !i.loaded || !images.ImageLoadIsAttempted(i.url, i.fetcher) {
		return nil
	}
	if !i.hasContent {
		i.content, i.hasContent = loadImageContent(i.url, i.fetcher), true
	}
	return i.content
}

// isRendered reports whether neither element nor an ancestor of it has
// display: none in the last layout's styles.
func (ctx *domContext) isRendered(element *html.Node) bool {
	for ; element != nil; element = element.ParentOrShadowHostElement() {
		if style := ctx.layoutStyles[element]; style != nil && style.GetDisplay() == css.DisplayNone {
			return false
		}
	}
	return true
}
