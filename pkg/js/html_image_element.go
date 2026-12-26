package js

import (
	"image"
	"math"
	"strconv"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/graphics"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/layout"
	"louis14/pkg/network/cors"
	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"

	"github.com/dop251/goja"
)

// This file ports the script-visible slice of Blink's HTMLImageElement and
// ImageLoader (core/html/html_image_element.cc, core/loader/image_loader.cc
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the `Image` named
// constructor, and the load / error events the image request of an <img>,
// or of an SVG <image> (SVGImageLoader, core/svg/svg_image_loader.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad), dispatches.
//
// louis14 loads synchronously, so an image request completes when it is
// observed; what stays asynchronous, as in Blink, is the event:
// DispatchPendingLoadEvent / DispatchPendingErrorEvent are posted tasks
// (image_loader.cc:375-380, :859-864), so they run after the script that
// set src (Engine.postTask).

// imageLoader is an image element's (isImageElement) ImageLoader state:
// whether its request has started, and the posted tasks that will dispatch
// its pending load and error events (Blink's pending_load_event_ /
// pending_error_event_).
type imageLoader struct {
	started bool
	// crossOrigin is the crossorigin state the request was made with.
	crossOrigin       html.CrossOriginAttributeValue
	pendingLoadEvent  *postedTask
	pendingErrorEvent *postedTask
	// imageComplete is image_complete_: false from the start of a request
	// to its end (ImageLoader::ImageNotifyFinished), true with no request.
	imageComplete bool
	// content is the image the current request loaded, nil until then and
	// for one that failed: image_content_ when it has an image and no
	// error. In Blink the content is there while the image still loads;
	// louis14 has no partly loaded image.
	content *imageContent
}

// imageContent is a loaded image as script reads it: an SVG document, or a
// bitmap both ways image-orientation can draw it. A loader keeps it as
// Blink's keeps its ImageResourceContent, whatever becomes of the URL it
// came from.
type imageContent struct {
	svg *images.SVGImage
	// oriented is the bitmap under kRespectImageOrientation, unoriented
	// under kDoNotRespectImageOrientation, which is the same bitmap for an
	// image its document may not read
	// (ImageResourceContent::ForceOrientationIfNecessary,
	// core/loader/resource/image_resource_content.cc:348 @ feb46ee8, :347 @
	// a9f50e52).
	oriented, unoriented image.Image
}

// imageDefaultObjectSize is the default object size an SVG image's natural
// size is resolved in: kDefaultObjectSize of
// ImageLoader::DensityCorrectedNaturalSize (core/loader/image_loader.cc:940
// @ feb46ee8; LayoutReplaced::kDefaultWidth and kDefaultHeight in
// ImageLoader::AccessNaturalSize, :957 @ a9f50e52).
var imageDefaultObjectSize = geometry.SizeF{Width: 300, Height: 150}

// loadImageContent loads the image at src, a completed URL, through fetcher;
// nil when it does not load to an image: Blink's "loaded without error and
// has an image", with a bitmap of no size an error
// (images.ImageIsPotentiallyAvailable).
func loadImageContent(src string, fetcher images.ImageFetcher) *imageContent {
	if svg := images.LoadSVGImageWithFetcher(src, fetcher); svg != nil {
		return &imageContent{svg: svg}
	}
	oriented, err := images.LoadImageForOrientation(src, fetcher, graphics.RespectImageOrientation)
	if err != nil || oriented.Bounds().Empty() {
		return nil
	}
	unoriented, err := images.LoadImageForOrientation(src, fetcher, graphics.DoNotRespectImageOrientation)
	if err != nil {
		return nil
	}
	return &imageContent{oriented: oriented, unoriented: unoriented}
}

// densityCorrectedNaturalSize mirrors ImageLoader::DensityCorrectedNaturalSize
// (core/loader/image_loader.cc:925 @
// feb46ee808abee961e9321277b70b55697d3f8ad; at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b the scaling is in
// HTMLImageElement::DensityCorrectedIntrinsicDimensions,
// core/html/html_image_element.cc:674, over ImageLoader::AccessNaturalSize):
// the natural size scaled by inverseDensity, which for an SVG image is its
// concrete object size in the default object size. No image has no size.
func (l *imageLoader) densityCorrectedNaturalSize(inverseDensity float64) (width, height int32) {
	if l == nil || l.content == nil {
		return 0, 0
	}
	if svg := l.content.svg; svg != nil {
		// SVGImageForContainer::GetNaturalDimensions, as
		// layout.svgIntrinsicInfo has it.
		var info layout.NaturalSizingInfo
		info.Size.Width, info.Size.Height, info.HasWidth, info.HasHeight = svg.Sizing.NaturalSize()
		info.AspectRatio.Width, info.AspectRatio.Height = svg.Sizing.NaturalRatio()
		info.Size.Width *= inverseDensity
		info.Size.Height *= inverseDensity
		size := layout.ConcreteObjectSizeF(info, imageDefaultObjectSize)
		rounded := geometry.PhysicalSizeFromF64Floor(size.Width, size.Height)
		return rounded.Width.Round(), rounded.Height.Round()
	}
	// image.Size(kRespectImageOrientation), PhysicalSize::Scale, then
	// LayoutUnit::ToInt.
	size := l.content.oriented.Bounds().Size()
	return layoutunit.FromFloat64Trunc(float64(size.X) * inverseDensity).ToInt(),
		layoutunit.FromFloat64Trunc(float64(size.Y) * inverseDensity).ToInt()
}

// registerImageConstructor defines the `Image` named constructor:
// new Image([width[, height]]) creates an <img> not created by the parser
// whose width / height content attributes are set from the arguments
// (HTMLImageElement::CreateForJSConstructor, html_image_element.cc:149-165).
func (e *Engine) registerImageConstructor(ctx *domContext) {
	e.vm.Set("Image", func(call goja.ConstructorCall) *goja.Object {
		node := newElementNode("img")
		// setWidth / setHeight take an IDL unsigned long.
		for i, attr := range []string{"width", "height"} {
			if i < len(call.Arguments) {
				node.Attributes[attr] = unsignedIntegralAttribute(call.Argument(i), 0)
			}
		}
		return ctx.elementProxy(node).ToObject(e.vm)
	})
}

// isImageElement reports whether node is an element with an ImageLoader
// that is a canvas image source, an ImageElementBase: an <img>
// (HTMLImageElement) or an SVG <image> (SVGImageElement,
// core/svg/svg_image_element.h:39 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isImageElement(node *html.Node) bool {
	return node.HasHTMLTagName("img") || node.HasSVGTagName("image")
}

// imageSourceURL is Element::ImageSourceURL of the image element node, and
// whether it is the null string, that of an element without the attribute:
// an <img>'s selected source, else its src; an SVG <image>'s href, else its
// xlink:href (SVGImageElement::ImageSourceURL, core/svg/
// svg_image_element.cc:172 @ feb46ee8 and @ a9f50e52).
func imageSourceURL(ctx *domContext, node *html.Node) (url string, isNull bool) {
	if node.IsSVGElement() {
		_, hasHref := node.GetAttribute("href")
		_, hasXLinkHref := node.GetAttribute("xlink:href")
		return node.HrefString(), !hasHref && !hasXLinkHref
	}
	selectImageSource(ctx, node)
	_, hasSrc := node.GetAttribute("src")
	return node.ImageSourceURL(), !hasSrc
}

// selectImageSource is HTMLImageElement::SelectSourceURL for node in the
// document's viewport as of its latest layout, 0x0 before any, as with no
// frame view.
func selectImageSource(ctx *domContext, node *html.Node) {
	var width, height float64
	if view := ctx.layoutBoxes[ctx.doc.Root]; view != nil {
		width, height = view.Width, view.Height
	}
	css.SelectSourceURL(ctx.doc, node, width, height)
}

// elementImageRequest returns what the image element node requests for url,
// an image source: the URL completed against the base URL of node's
// document (documentOf), and the image fetcher making its requests for
// node, which for a blob: URL answers with the blob the URL names now
// (fetcherForURL). Mirrors ImageLoader::
// ImageSourceToKURL and ConfigureRequest (image_loader.cc:705, :338 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :725, :337 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *Engine) elementImageRequest(ctx *domContext, node *html.Node, url string) (string, images.ImageFetcher) {
	doc := ctx.documentOf(node)
	completed := doc.CompleteURL(url)
	fetcher := e.fetcherForURL(completed)
	return completed, images.FetcherWithCrossOrigin(images.FetcherForDocument(fetcher, doc), node.CrossOriginAttribute())
}

// imageRequest is the request fetcher makes for the image at url, the key
// of its response in the image caches (images.ImageCache); without a
// fetcher it is the one nothing is known about.
func imageRequest(url string, fetcher images.ImageFetcher) images.ImageRequest {
	if fetcher == nil {
		return images.NewImageRequest(url)
	}
	return fetcher.CreateRequest(url)
}

// canReuseFromListOfAvailableImages mirrors the function of that name
// (image_loader.cc:96 @ feb46ee808abee961e9321277b70b55697d3f8ad, :95 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for the request an available
// image was fetched with, the crossorigin state of the element that asks
// and its document's origin. In louis14 alone that origin may be unknown,
// and then nothing is refused, as for the document's images
// (images.FetcherForDocument).
func canReuseFromListOfAvailableImages(request images.ImageRequest, crossOrigin html.CrossOriginAttributeValue, origin weborigin.SecurityOrigin) bool {
	isSameOrigin := origin.IsZero() || request.RequestorOrigin.IsSameOriginWith(origin)
	if crossOrigin != html.CrossOriginAttributeNotSet && !isSameOrigin {
		return false
	}
	if request.Credentials == cors.CredentialsModeSameOrigin && crossOrigin != html.CrossOriginAttributeAnonymous {
		return false
	}
	return true
}

// availableImageRequest is the entry of the list of available images for the
// image node requests at url, as elementImageRequest completed it, through
// fetcher: the request, with the absolute URL the memory cache keys a
// resource by in place of its own (MemoryCache::
// RemoveFragmentIdentifierIfNeeded, memory_cache.cc:217 @ feb46ee8, :238 @
// a9f50e52). The request keeps the URL as the document completed it, which
// for a document read from a directory is a path, and the image caches are
// keyed by that; the list must hold the URL script reads back from img.src,
// so that an element given that URL finds the image another loaded from
// the relative one.
func (e *Engine) availableImageRequest(ctx *domContext, node *html.Node, url string, fetcher images.ImageFetcher) images.ImageRequest {
	request := imageRequest(url, fetcher)
	doc := ctx.documentOf(node)
	if absolute := urlpkg.NewKURLWithBase(ctx.documentBaseURL(doc), url); absolute.IsValid() {
		url = absolute.GetString()
	}
	request.URL = images.RemoveFragmentIdentifierIfNeeded(url)
	return request
}

// shouldLoadImmediately mirrors ImageLoader::ShouldLoadImmediately
// (image_loader.cc:732 @ feb46ee8, :752 @ a9f50e52) for the image node
// requests, as its entry of the list of available images would be
// (availableImageRequest): the list holds it and node may reuse it. Blink's
// list is the memory cache, and what decides there that the loaded resource
// is the one a new request gets is the ResourceFetcher, "much stricter"
// (:90-95); in louis14 it is that the request equals the one the image was
// fetched with.
func (e *Engine) shouldLoadImmediately(ctx *domContext, node *html.Node, request images.ImageRequest) bool {
	available, ok := e.availableImages[request.URL]
	if !ok || available != request {
		return false
	}
	doc := ctx.documentOf(node)
	return canReuseFromListOfAvailableImages(available, node.CrossOriginAttribute(), doc.SecurityOrigin())
}

// currentSrc is HTMLImageElement::currentSrc (html_image_element.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad): the selected image's completed
// URL once it has loaded, the URL as selected once it has failed, else "".
func (e *Engine) currentSrc(ctx *domContext, node *html.Node) string {
	selectImageSource(ctx, node)
	url := node.ImageSourceURL()
	if url == "" {
		return ""
	}
	completed, fetcher := e.elementImageRequest(ctx, node, url)
	switch {
	case !images.ImageLoadIsAttempted(completed, fetcher):
		return ""
	case !images.ImageIsPotentiallyAvailable(completed, fetcher):
		return url
	}
	return completed
}

// updateImageFromElement selects the image of node, an image element
// (isImageElement), and starts the request for it: after an attribute that
// selects it changed (attributeChanged), or for an image that got its
// attributes from the parser or as a clone (updateImagesFromElements).
// Mirrors
// ImageLoader::UpdateFromElement → DoUpdateFromElement
// (image_loader.cc:625, :434 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :646, :427 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//   - no selected image and no src attribute (a null source): no request and
//     no error of its own; the pending load event is canceled, an error event
//     already queued by the previous request still fires. The image is
//     complete (image_complete_ = true, :687 @ feb46ee8);
//   - an empty src: the same, with QueuePendingErrorEvent;
//   - otherwise a request, not complete until it ends (:695): both pending
//     events are canceled, and the loaded image posts load, a failed one
//     error (ImageNotifyFinished, :773 @ feb46ee8, :793 @ a9f50e52). An image
//     of the list of available images that node may reuse is complete at
//     once, with its load event still posted (shouldLoadImmediately; the
//     synchronous branch, :671 @ feb46ee8, :692 @ a9f50e52). With no fetcher
//     only data: and blob: URLs load; any other source stays loading, with
//     no event yet.
//
// An element of a document that is not active requests nothing (:627 @
// feb46ee8, :648 @ a9f50e52).
//
// louis14 fetches synchronously, so two steps of Blink's are one here: the
// microtask between UpdateFromElement and DoUpdateFromElement (the old image
// is given up at once, not a microtask later), and the end of the request,
// which is the task that dispatches the event.
func (e *Engine) updateImageFromElement(ctx *domContext, node *html.Node) {
	if !isInActiveDocument(node) {
		return
	}
	loader := e.imageLoaders[node]
	if loader == nil {
		loader = &imageLoader{}
		e.imageLoaders[node] = loader
	}
	loader.started = true
	loader.crossOrigin = node.CrossOriginAttribute()
	loader.content = nil
	src, isNull := imageSourceURL(ctx, node)
	if !isNull && src == "" {
		e.queuePendingImageEvent(ctx, node, &loader.pendingErrorEvent, eventTypeError, nil)
	}
	cancelPostedTask(&loader.pendingLoadEvent)
	loader.imageComplete = src == ""
	if src == "" {
		return
	}
	cancelPostedTask(&loader.pendingErrorEvent)
	src, fetcher := e.elementImageRequest(ctx, node, src)
	if !images.ImageLoadIsAttempted(src, fetcher) {
		return
	}
	var content *imageContent
	if e.canRequestImage(src) {
		content = loadImageContent(src, fetcher)
	}
	if content == nil {
		e.queuePendingImageEvent(ctx, node, &loader.pendingErrorEvent, eventTypeError, func() {
			loader.imageComplete = true
		})
		return
	}
	available := e.availableImageRequest(ctx, node, src, fetcher)
	imageNotifyFinished := func() {
		loader.imageComplete, loader.content = true, content
		if e.availableImages == nil {
			e.availableImages = map[string]images.ImageRequest{}
		}
		e.availableImages[available.URL] = available
	}
	if e.shouldLoadImmediately(ctx, node, available) {
		imageNotifyFinished()
		imageNotifyFinished = nil
	}
	e.queuePendingImageEvent(ctx, node, &loader.pendingLoadEvent, eventTypeLoad, imageNotifyFinished)
}

// startedImageLoader returns the ImageLoader state of the image element
// node, with its request started. Blink starts an image's request when the
// element gets its attributes; louis14 does so for an attribute script sets
// (attributeChanged), for a clone and for the elements innerHTML parses
// (updateImagesFromElements). The request of an element the document's own
// parser made starts when script first asks for the image, if the element is
// connected in the script's document, and else before the window load event
// (startParsedImageLoads). Nil for an image with no request.
func (e *Engine) startedImageLoader(ctx *domContext, node *html.Node) *imageLoader {
	if loader := e.imageLoaders[node]; (loader == nil || !loader.started) && isInDocument(node, ctx.doc) {
		e.updateImageFromElement(ctx, node)
	}
	return e.imageLoaders[node]
}

// documentOf returns node's document, which for a node in no document, such
// as one script made, is the script's.
func (ctx *domContext) documentOf(node *html.Node) *html.Document {
	if doc := node.GetDocument(); doc != nil {
		return doc
	}
	return ctx.doc
}

// isInActiveDocument reports whether node's document is active
// (Document::IsActive): any document but the inert one of a <template>'s
// contents, which the contents stand for (html.Node.NodeDocument). A node
// script made is of the script's document.
func isInActiveDocument(node *html.Node) bool {
	document := node.NodeDocument()
	return document == nil || !document.IsDocumentFragment()
}

// isInDocument reports whether node is in doc's tree or in a shadow tree of
// it (Node::isConnected).
func isInDocument(node *html.Node, doc *html.Document) bool {
	return doc.Root.IsShadowIncludingInclusiveAncestorOf(node)
}

// imageGet answers the HTMLImageElement IDL attributes of an <img> that read
// its image; ok is false for any other key.
func (e *elementAccessor) imageGet(key string) (goja.Value, bool) {
	vm := e.ctx.vm
	switch key {
	case "width", "height":
		return vm.ToValue(e.imageWidthOrHeight(key)), true
	case "naturalWidth", "naturalHeight":
		// HTMLImageElement::naturalWidth / naturalHeight
		// (html_image_element.cc:794, :798 @ feb46ee8, :689, :693 @
		// a9f50e52) over DensityCorrectedIntrinsicDimensions; the
		// Content-DPR header is not ported.
		width, height := e.imageLoader().densityCorrectedNaturalSize(float64(e.node.ImageDevicePixelRatio()))
		if key == "naturalWidth" {
			return vm.ToValue(width), true
		}
		return vm.ToValue(height), true
	case "complete":
		// HTMLImageElement::complete (html_image_element.cc:965 @ feb46ee8,
		// :843 @ a9f50e52) is ImageLoader::ImageComplete, true for a
		// loader that never had a request.
		loader := e.imageLoader()
		return vm.ToValue(loader == nil || !loader.started || loader.imageComplete), true
	}
	return nil, false
}

// imageLoader is the element's started ImageLoader state
// (Engine.startedImageLoader), nil with no engine.
func (e *elementAccessor) imageLoader() *imageLoader {
	if e.ctx.engine == nil {
		return nil
	}
	return e.ctx.engine.startedImageLoader(e.ctx, e.node)
}

// imageWidthOrHeight mirrors HTMLImageElement::width / height
// (html_image_element.cc:739, :760 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :632, :653 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for attribute,
// "width" or "height": after a layout update for a connected element, the
// content box of its layout box rounded (LayoutBoxWidth, :802, :697), and
// for an element with no box the attribute when it is a non-negative
// integer, else the natural size of its image.
func (e *elementAccessor) imageWidthOrHeight(attribute string) uint32 {
	loader := e.imageLoader()
	var box *layout.Box
	if isInDocument(e.node, e.ctx.doc) {
		_, box = e.offsetLayout()
	}
	if box == nil {
		value, _ := e.node.GetAttribute(attribute)
		if v, ok := html.ParseHTMLNonNegativeInteger(value); ok {
			return v
		}
		width, height := loader.densityCorrectedNaturalSize(1)
		if attribute == "width" {
			return uint32(width)
		}
		return uint32(height)
	}
	content := contentBoxRect(box)
	if attribute == "width" {
		return uint32(layoutunit.FromFloat64Round(content.Width()).Round())
	}
	return uint32(layoutunit.FromFloat64Round(content.Height()).Round())
}

// imageSet sets an <img>'s width / height, which reflect the content
// attributes as an IDL unsigned long with the default 0
// (HTMLImageElement::setWidth / setHeight, html_image_element.cc:931, :927 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :809, :805 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); ok is false for any other key.
func (e *elementAccessor) imageSet(key string, val goja.Value) bool {
	if key != "width" && key != "height" {
		return false
	}
	e.setAttribute(key, unsignedIntegralAttribute(val, 0))
	return true
}

// crossOriginAttributeChanged starts a new request for the image element
// node when its crossorigin attribute changed state; another spelling of the
// same state starts none (HTMLImageElement::ParseAttribute,
// html_image_element.cc:399-416 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :378-395 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; SVGImageElement::
// ParseAttribute, core/svg/svg_image_element.cc:134 @ both).
func (e *Engine) crossOriginAttributeChanged(ctx *domContext, node *html.Node) {
	if loader := e.imageLoaders[node]; loader == nil || loader.crossOrigin != node.CrossOriginAttribute() {
		e.updateImageFromElement(ctx, node)
	}
}

// crossOriginIDLValue is what img.crossOrigin returns for the state of the
// attribute it reflects: null, or the state's canonical keyword (`Reflect,
// ReflectOnly=("anonymous","use-credentials"), ReflectEmpty="anonymous",
// ReflectInvalid="anonymous"`, core/html/html_image_element.idl:35 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func crossOriginIDLValue(vm *goja.Runtime, state html.CrossOriginAttributeValue) goja.Value {
	switch state {
	case html.CrossOriginAttributeNotSet:
		return goja.Null()
	case html.CrossOriginAttributeUseCredentials:
		return vm.ToValue("use-credentials")
	}
	return vm.ToValue("anonymous")
}

// queuePendingImageEvent posts the dispatch of eventType at node into slot,
// replacing (canceling) what the slot held, as assigning a TaskHandle does
// (ImageLoader::QueuePendingErrorEvent, core/loader/image_loader.cc:364 @
// feb46ee8, :363 @ a9f50e52). finished, when not nil,
// is the end of the request (ImageLoader::ImageNotifyFinished), which the
// task runs before the event: louis14's requests end in the task of their
// event.
func (e *Engine) queuePendingImageEvent(ctx *domContext, node *html.Node, slot **postedTask, eventType string, finished func()) {
	cancelPostedTask(slot)
	*slot = e.postTask(func() {
		*slot = nil
		if finished != nil {
			finished()
		}
		// The event goes to the image's onload / onerror handler and
		// listeners, with the image as `this`, and does not bubble
		// (ImageLoader::DispatchPendingLoadEvent / DispatchPendingErrorEvent,
		// image_loader.cc:1010-1030).
		ctx.dispatchEvent(node, eventType, false)
	})
}

// cancelPostedTask cancels the task in slot, if any.
func cancelPostedTask(slot **postedTask) {
	if *slot != nil {
		(*slot).canceled = true
		*slot = nil
	}
}

// startParsedImageLoads starts, in tree order, the request of each parsed
// connected image element (isImageElement) in the document whose request
// script has not already replaced: a parsed image's load completes after the
// parser-blocking scripts and delays the window load event (Document
// load-event delay).
func (e *Engine) startParsedImageLoads(ctx *domContext) {
	e.updateImagesFromElements(ctx, e.doc.Root)
}

// updateImagesFromElements starts, in tree order, the request of each image
// element (isImageElement) of the subtree of root that has none yet: of a
// clone and of what the fragment parser made, which Blink starts as each
// element gets its attributes (Element::CloneAttributesFrom and
// ParserSetAttributes notify every attribute, core/dom/element.cc:12752,
// :4250 @ feb46ee808abee961e9321277b70b55697d3f8ad, :12221, :4166 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and HTMLImageElement::
// ParseAttribute selects the source for src, html_image_element.cc:337 @
// feb46ee8, :323 @ a9f50e52).
func (e *Engine) updateImagesFromElements(ctx *domContext, root *html.Node) {
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if isImageElement(n) {
			if l := e.imageLoaders[n]; l == nil || !l.started {
				e.updateImageFromElement(ctx, n)
			}
		}
		n.ForEachShadowIncludingChild(walk)
	}
	walk(root)
}

// unsignedIntegralAttribute is what Element::SetUnsignedIntegralAttribute
// (core/dom/element.cc:12057 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :11536 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) writes to a content
// attribute for val, an IDL unsigned long: its value, or defaultValue for one
// above 0x7fffffff, the range of an unsigned long that reflects a content
// attribute.
func unsignedIntegralAttribute(val goja.Value, defaultValue uint32) string {
	value := toUint32(val)
	if value > 0x7fffffff {
		value = defaultValue
	}
	return strconv.FormatUint(uint64(value), 10)
}

// toUint32 is WebIDL's ToUint32 conversion for an `unsigned long`
// argument: NaN and ±Infinity become 0, otherwise the value is truncated
// and taken modulo 2^32 (Web IDL §3.2.4.6, ConvertToUint32 in Blink's
// bindings).
func toUint32(v goja.Value) uint32 {
	f := v.ToFloat()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	m := math.Mod(math.Trunc(f), 1<<32)
	if m < 0 {
		m += 1 << 32
	}
	return uint32(m)
}

// removeURLFromMemoryCache mirrors ExecutionContext::RemoveURLFromMemoryCache
// (core/execution_context/execution_context.cc:548 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :543 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) over MemoryCache::
// RemoveURLFromCache (platform/loader/fetch/memory_cache.cc:426 @ feb46ee8,
// :430 @ a9f50e52): the image loaded from url is no longer one of the
// available images, so a new request for it is made again.
//
// The entry of louis14's image cache stays: layout and paint read the image
// an element has loaded from it by URL, where Blink's element keeps its
// ImageResourceContent. A new request is refused where it is made
// (canRequestImage).
func (e *Engine) removeURLFromMemoryCache(url urlpkg.KURL) {
	delete(e.availableImages, images.RemoveFragmentIdentifierIfNeeded(url.GetString()))
}

// canRequestImage reports whether a request for the image at url can be
// answered: not for a blob: URL that names no blob, which the image cache
// may still hold for the elements that loaded it before it was revoked
// (PublicURLManager::Resolve, as blobURLFetcher cites it, gives such a
// request no loader, and Blink's memory cache no longer has it).
func (e *Engine) canRequestImage(url string) bool {
	return !urlpkg.ProtocolIs(url, "blob") || e.publicURLs.resolve(urlpkg.NewKURL(url)) != nil
}
