package js

import (
	"louis14/pkg/images"
	"louis14/pkg/network/cors"
	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
	stdnet "louis14/std/net"

	"github.com/dop251/goja"
)

// fetch_manager.go ports the part of Blink's FetchManager that loads the
// request of a fetch() call (core/fetch/fetch_manager.cc, lines cited @
// feb46ee808abee961e9321277b70b55697d3f8ad, then @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's loader asks the
// network service through a ThreadableLoader; louis14's asks the fetcher the
// page loads its resources with, which answers with a whole response or an
// error.
//
// Not ported: abort signals, redirects, the HTTP status and headers of a
// response (a fetcher answers bytes, which is a 200 "OK", or an error, which
// is the network error), a method other than GET for an http: or https:
// URL (a fetcher has no method to be told, so such a request is the network
// error; see performHTTPFetch), a request's body, keepalive, fetchLater,
// Subresource Integrity and the console messages and DevTools issues of a
// failure.

// responseMIMETyper is a page fetcher that knows the MIME type of what it
// serves: the Content-Type header of a response, which images.ImageResponse
// does not carry.
type responseMIMETyper interface {
	// ResponseMIMEType returns the Content-Type of the response to url, ""
	// when it has none.
	ResponseMIMEType(url string) string
}

// responseResolver settles the promise fetch() returned: Blink's
// ResponseResolver (:255 at both SHAs).
type responseResolver struct {
	promise         *goja.Promise
	resolve, reject func(any) error
	// exception is the TypeError a failed fetch rejects with, made when
	// fetch() is called so that it is of that call (:317, :312).
	exception goja.Value
}

func newResponseResolver(vm *goja.Runtime) *responseResolver {
	r := &responseResolver{exception: vm.NewTypeError("Failed to fetch")}
	r.promise, r.resolve, r.reject = vm.NewPromise()
	return r
}

// rejectBecauseFailed mirrors ResponseResolver::RejectBecauseFailed (:351,
// :334).
func (r *responseResolver) rejectBecauseFailed() { _ = r.reject(r.exception) }

// fetchLoader loads one request: Blink's FetchManager::Loader over
// FetchLoaderBase.
type fetchLoader struct {
	ctx      *domContext
	request  *fetchRequestData
	resolver *responseResolver
}

// fetch mirrors FetchManager::Fetch (:1758, :1615): the promise of the
// response to request.
func (ctx *domContext) fetch(request *fetchRequestData) goja.Value {
	loader := &fetchLoader{ctx: ctx, request: request, resolver: newResponseResolver(ctx.vm)}
	loader.start()
	return ctx.vm.ToValue(loader.resolver.promise)
}

// canReadContent mirrors SecurityOrigin::CanReadContent over CanRequest for
// the document's origin (platform/weborigin/security_origin.cc:434,396 at
// both SHAs): a URL of the document's origin, a data: URL, and for an
// opaque origin a blob: URL it registered itself. In louis14 alone the
// origin of a document may be unknown, and then nothing is refused, as for
// its images (images.FetcherForDocument).
func (ctx *domContext) canReadContent(url urlpkg.KURL) bool {
	origin := ctx.doc.SecurityOrigin()
	switch {
	case origin.IsZero(), origin.IsSameOriginWith(weborigin.CreateFromKURL(url)):
		return true
	case url.ProtocolIs("blob"):
		return ctx.engine.publicURLs.resolve(url) != nil
	}
	return url.ProtocolIs("data")
}

// shouldTreatURLSchemeAsSupportingFetchAPI mirrors
// SchemeRegistry::ShouldTreatURLSchemeAsSupportingFetchAPI
// (platform/weborigin/scheme_registry.cc:283, :282; fetch_api_schemes, :73
// at both SHAs).
func shouldTreatURLSchemeAsSupportingFetchAPI(scheme string) bool {
	return scheme == "http" || scheme == "https"
}

// start mirrors FetchLoaderBase::Start (:966, :893), the main fetch of the
// Fetch standard.
func (l *fetchLoader) start() {
	url := l.request.url
	switch {
	// "- |request|'s url's origin is same origin with |request|'s origin,
	//    |request|'s tainted origin flag is unset, and the CORS flag is
	//    unset"
	// "- |request|'s current URL's scheme is |data|"
	case l.ctx.canReadContent(url):
		// "Return the result of performing a scheme fetch using request."
		l.performSchemeFetch()
	// "- |request|'s mode is |same-origin|"
	case l.request.mode == requestModeSameOrigin:
		// "A network error."
		l.performNetworkError()
	// "- |request|'s mode is |no CORS|"
	case l.request.mode == requestModeNoCors:
		// "Set |request|'s response tainting to |opaque|. Return the result
		// of performing a scheme fetch using |request|."
		l.performSchemeFetch()
	// "- |request|'s url's scheme is not one of 'http' and 'https'"
	case !shouldTreatURLSchemeAsSupportingFetchAPI(url.Protocol()):
		// "A network error."
		l.performNetworkError()
	// "- Otherwise: Set |request|'s response tainting to |cors|. The result
	//    of performing an HTTP fetch using |request| with the CORS flag
	//    set."
	default:
		l.performHTTPFetch()
	}
}

// performSchemeFetch mirrors FetchLoaderBase::PerformSchemeFetch (:1110,
// :1037).
func (l *fetchLoader) performSchemeFetch() {
	url := l.request.url
	switch {
	case shouldTreatURLSchemeAsSupportingFetchAPI(url.Protocol()), url.ProtocolIs("blob"):
		// "Return the result of performing an HTTP fetch using |request|."
		l.performHTTPFetch()
	case url.ProtocolIs("data"):
		l.performDataFetch()
	default:
		l.performNetworkError()
	}
}

// performNetworkError mirrors FetchManager::Loader::PerformNetworkError
// (:1170, :1097): the promise is rejected before fetch() returns.
func (l *fetchLoader) performNetworkError() { l.failed() }

// performHTTPFetch mirrors FetchManager::Loader::PerformHTTPFetch (:1179,
// :1106): the request goes to the page's fetcher, which makes it for the
// document (its origin) and is told the mode and the credentials mode. A
// blob: URL is answered by the loader of its blob, which the request has had
// since it was made (:1285, :1221).
//
// A louis14 fetcher can make a GET request alone, so a request of any other
// method is the network error: what Blink answers for a blob: URL
// (BlobURLLoader::Start, storage/browser/blob/blob_url_loader.cc:124 @
// feb46ee8, :128 @ a9f50e52), but not for an http: or https: URL, where it
// sends the method.
func (l *fetchLoader) performHTTPFetch() {
	ctx, engine := l.ctx, l.ctx.engine
	// "ResourceRequest request(fetch_request_data_->Url())": a request
	// carries no fragment.
	url := l.request.url
	url.RemoveFragmentIdentifier()
	base := l.request.urlLoaderFactory
	if base == nil {
		base = engine.imageFetcher
	}
	fetcher := images.FetcherForDocument(base, ctx.doc)
	engine.postTask(func() {
		if fetcher == nil || l.request.method != httpMethodGET {
			engine.runInScript(l.failed)
			return
		}
		request := fetcher.CreateRequest(url.GetString())
		request.Mode = cors.RequestModeCors
		if l.request.mode == requestModeNoCors {
			request.Mode = cors.RequestModeNoCors
		}
		// A louis14 fetcher knows two credentials modes: "omit" sends what
		// "same-origin" sends to another origin.
		request.Credentials = cors.CredentialsModeSameOrigin
		if l.request.credentials == requestCredentialsInclude {
			request.Credentials = cors.CredentialsModeInclude
		}
		fetched, err := fetcher.Fetch(request)
		if err != nil {
			engine.runInScript(l.failed)
			return
		}
		var mimeType string
		if typer, ok := base.(responseMIMETyper); ok {
			mimeType = typer.ResponseMIMEType(request.URL)
		}
		engine.runInScript(func() { l.didReceiveResponse(fetched.Type, mimeType, fetched.Data) })
	})
}

// performDataFetch mirrors FetchManager::Loader::PerformDataFetch (:1307,
// :1243): the response to a data: URL is what the URL holds, of the
// document's own origin. The request may be of any method, and the response
// to HEAD has no body (DataURL::BuildResponse, net/base/data_url.cc:511 at
// both SHAs).
func (l *fetchLoader) performDataFetch() {
	engine := l.ctx.engine
	url := l.request.url
	url.RemoveFragmentIdentifier()
	engine.postTask(func() {
		contentType, ok := dataURLContentType(url.GetString())
		data, _, err := stdnet.DecodeDataURL(url.GetString())
		if !ok || err != nil {
			engine.runInScript(l.failed)
			return
		}
		if l.request.method == httpMethodHEAD {
			data = nil
		}
		engine.runInScript(func() { l.didReceiveResponse(cors.FetchResponseTypeBasic, contentType, data) })
	})
}

// didReceiveResponse mirrors FetchManager::Loader::DidReceiveResponse (:732,
// :697) for a response of the type the fetcher gave it, the Content-Type
// contentType and the body data: the response is filtered by its type
// (:814, :765) and the promise resolved with its Response (:841, :792).
func (l *fetchLoader) didReceiveResponse(responseType cors.FetchResponseType, contentType string, data []byte) {
	// FetchResponseData::InitFromResourceResponse (fetch_response_data.cc:319,
	// :307). FetchHeaderList::ExtractMIMEType (fetch_header_list.cc:59 at
	// both SHAs) reads the Content-Type header in lower case.
	responseData := &fetchResponseData{
		url:           l.request.url,
		status:        200,
		statusMessage: "OK",
		mimeType:      asciiLower(contentType),
		buffer:        &bodyStreamBuffer{data: data},
	}
	var tainted *fetchResponseData
	switch responseType {
	case cors.FetchResponseTypeCors:
		tainted = responseData.createCorsFilteredResponse()
	case cors.FetchResponseTypeOpaque:
		tainted = responseData.createOpaqueFilteredResponse()
	default:
		tainted = responseData.createBasicFilteredResponse()
	}
	_ = l.resolver.resolve(l.ctx.responseType.wrap(&response{response: tainted}))
}

// failed mirrors FetchManager::Loader::Failed (:1361, :1296).
func (l *fetchLoader) failed() { l.resolver.rejectBecauseFailed() }
