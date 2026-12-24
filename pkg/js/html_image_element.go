package js

import (
	"math"
	"strconv"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/images"

	"github.com/dop251/goja"
)

// This file ports the script-visible slice of Blink's HTMLImageElement and
// ImageLoader (core/html/html_image_element.cc, core/loader/image_loader.cc
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the `Image` named
// constructor, and the load / error events an <img>'s image request
// dispatches.
//
// louis14 loads synchronously, so an image request completes when it is
// observed; what stays asynchronous, as in Blink, is the event:
// DispatchPendingLoadEvent / DispatchPendingErrorEvent are posted tasks
// (image_loader.cc:375-380, :859-864), so they run after the script that
// set src (Engine.postTask).

// imageLoader is an <img>'s ImageLoader state: whether its request has
// started, and the posted tasks that will dispatch its pending load and
// error events (Blink's pending_load_event_ / pending_error_event_).
type imageLoader struct {
	started bool
	// crossOrigin is the crossorigin state the request was made with.
	crossOrigin       html.CrossOriginAttributeValue
	pendingLoadEvent  *postedTask
	pendingErrorEvent *postedTask
	// imageLoaded is true once the current request's image has loaded:
	// set when its load task runs, cleared by a new request. Canvas
	// drawImage reads it (HTMLImageElement::GetSourceImageForCanvas draws
	// only a fully decodable image).
	imageLoaded bool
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
				node.Attributes[attr] = strconv.FormatUint(uint64(toUint32(call.Argument(i))), 10)
			}
		}
		return ctx.elementProxy(node).ToObject(e.vm)
	})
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

// elementImageRequest returns what the <img> node requests for url, an image
// source: the URL completed against the base URL of node's document, and the
// image fetcher making its requests for node. A node in no document, such as
// one script made, is the script's document's. Mirrors ImageLoader::
// ImageSourceToKURL and ConfigureRequest (image_loader.cc:705, :338 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :725, :337 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *Engine) elementImageRequest(ctx *domContext, node *html.Node, url string) (string, images.ImageFetcher) {
	doc := node.GetDocument()
	if doc == nil {
		doc = ctx.doc
	}
	fetcher := images.FetcherWithCrossOrigin(images.FetcherForDocument(e.imageFetcher, doc), node.CrossOriginAttribute())
	return doc.CompleteURL(url), fetcher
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

// updateImageFromElement selects an <img>'s image and starts the request for
// it: after an attribute that selects it changed (attributeChanged), or for a
// parsed image before the window load event (startParsedImageLoads). Mirrors
// ImageLoader::UpdateFromElement → DoUpdateFromElement
// (image_loader.cc:427-645):
//   - no selected image and no src attribute (a null source): no request and
//     no error of its own; the pending load event is canceled, an error event
//     already queued by the previous request still fires (:585-628);
//   - an empty src: QueuePendingErrorEvent (:586-590);
//   - otherwise a request: both pending events are canceled, and the
//     loaded image posts load, a failed one error (ImageNotifyFinished,
//     :844-864). With no fetcher only data: URLs load; any other source
//     stays loading, with no event yet.
func (e *Engine) updateImageFromElement(ctx *domContext, node *html.Node) {
	loader := e.imageLoaders[node]
	if loader == nil {
		loader = &imageLoader{}
		e.imageLoaders[node] = loader
	}
	loader.started = true
	loader.crossOrigin = node.CrossOriginAttribute()
	loader.imageLoaded = false
	selectImageSource(ctx, node)
	src := node.ImageSourceURL()
	if _, hasSrc := node.GetAttribute("src"); hasSrc && src == "" {
		e.queuePendingImageEvent(ctx, node, &loader.pendingErrorEvent, eventTypeError)
	}
	cancelPostedTask(&loader.pendingLoadEvent)
	if src == "" {
		return
	}
	cancelPostedTask(&loader.pendingErrorEvent)
	src, fetcher := e.elementImageRequest(ctx, node, src)
	switch {
	case !images.ImageLoadIsAttempted(src, fetcher):
	case images.ImageIsPotentiallyAvailable(src, fetcher):
		e.queuePendingImageEvent(ctx, node, &loader.pendingLoadEvent, eventTypeLoad)
	default:
		e.queuePendingImageEvent(ctx, node, &loader.pendingErrorEvent, eventTypeError)
	}
}

// crossOriginAttributeChanged starts a new request for the <img> node when
// its crossorigin attribute changed state; another spelling of the same state
// starts none (HTMLImageElement::ParseAttribute, html_image_element.cc:399-416
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :378-395 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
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
// (QueuePendingErrorEvent, image_loader.cc:363-381).
func (e *Engine) queuePendingImageEvent(ctx *domContext, node *html.Node, slot **postedTask, eventType string) {
	cancelPostedTask(slot)
	*slot = e.postTask(func() {
		*slot = nil
		if eventType == eventTypeLoad {
			e.imageLoaders[node].imageLoaded = true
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
// connected <img> in the document whose request script has not already
// replaced: a
// parsed image's load completes after the parser-blocking scripts and
// delays the window load event (Document load-event delay).
func (e *Engine) startParsedImageLoads(ctx *domContext) {
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.TagName == "img" {
			if l := e.imageLoaders[n]; l == nil || !l.started {
				e.updateImageFromElement(ctx, n)
			}
		}
		n.ForEachShadowIncludingChild(walk)
	}
	walk(e.doc.Root)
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
