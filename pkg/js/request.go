package js

import (
	"louis14/pkg/images"
	urlpkg "louis14/pkg/url"

	"github.com/dop251/goja"
)

// fetchRequestData is the request fetch() makes: of Blink's FetchRequestData
// (core/fetch/fetch_request_data.h:40 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :41 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) the URL, the method, the mode
// and the credentials mode. Its origin is the document's.
//
// Not ported: the Request interface (so a request is made from a URL string
// alone), Headers, and every member of RequestInit but method, body, mode
// and credentials: a redirect is followed. Of a body only its presence is
// read, which a GET or HEAD request refuses; its value is not converted,
// and nothing sends it (fetchLoader.performHTTPFetch).
type fetchRequestData struct {
	url         urlpkg.KURL
	method      string
	mode        string // a value of the IDL enum RequestMode
	credentials string // a value of the IDL enum RequestCredentials
	// urlLoaderFactory loads the request of a blob: URL: the loader of the
	// blob the URL named when the request was made, nil for any other URL
	// (FetchRequestData::URLLoaderFactory, fetch_request_data.h:154 @
	// feb46ee8, :165 @ a9f50e52).
	urlLoaderFactory images.ImageFetcher
}

// The values of the IDL enums RequestMode and RequestCredentials
// (core/fetch/request.idl at both SHAs).
const (
	requestModeNavigate   = "navigate"
	requestModeSameOrigin = "same-origin"
	requestModeNoCors     = "no-cors"
	requestModeCors       = "cors"

	requestCredentialsOmit       = "omit"
	requestCredentialsSameOrigin = "same-origin"
	requestCredentialsInclude    = "include"
)

// requestInit is the IDL dictionary RequestInit converted
// (core/fetch/request_init.idl at both SHAs): the members louis14 reads.
type requestInit struct {
	// hasBody: the member body ("any body", :15) is set and is not null.
	hasBody bool
	// credentials and mode are "" when the member is not set.
	credentials, mode string
	// method is the member method ("ByteString method", :11), hasMethod
	// whether it is set.
	method    string
	hasMethod bool
}

// toRequestInit converts v to a RequestInit. The bindings read a
// dictionary's members in the order of their names.
func toRequestInit(vm *goja.Runtime, context string, v goja.Value) requestInit {
	var init requestInit
	if d := toDictionary(vm, context, "RequestInit", v); d != nil {
		body := d.get("body")
		init.hasBody = !isUndefinedOrNull(body)
		init.credentials = d.enumMember("credentials", "RequestCredentials",
			requestCredentialsOmit, requestCredentialsSameOrigin, requestCredentialsInclude)
		init.method, init.hasMethod = d.byteStringMember("method")
		init.mode = d.enumMember("mode", "RequestMode",
			requestModeNavigate, requestModeSameOrigin, requestModeNoCors, requestModeCors)
	}
	return init
}

// createRequestWithString mirrors Request::CreateRequestWithRequestOrString
// for an input that is a string (core/fetch/request.cc:330 @ feb46ee8, :339
// @ a9f50e52): the input parsed with the document's base URL, and the
// mode, the credentials mode and the method of init, "cors", "same-origin"
// and GET when it sets none (:542-581 and :696-713 @ feb46ee8, where the
// method is at :758-775 @ a9f50e52).
func createRequestWithString(ctx *domContext, context, input string, init requestInit) *fetchRequestData {
	// "Let |parsedURL| be the result of parsing |input| with |baseURL|."
	parsedURL := urlpkg.NewKURLWithBase(ctx.baseURL(), input)
	// "If |parsedURL| is failure, throw a TypeError."
	if !parsedURL.IsValid() {
		throwTypeError(ctx.vm, context+"Failed to parse URL from "+input)
	}
	// "If |parsedURL| includes credentials, throw a TypeError."
	if parsedURL.IncludesCredentials() {
		throwTypeError(ctx.vm, context+"Request cannot be constructed from a URL that includes credentials: "+input)
	}
	request := &fetchRequestData{url: parsedURL, method: httpMethodGET, mode: requestModeCors, credentials: requestCredentialsSameOrigin}
	// "Parsing URLs should also resolve blob URLs. This is important because
	// fetching of a blob URL should work even after the URL is revoked as
	// long as the request was created while the URL was still valid."
	// (:410-421 @ feb46ee8, :419-430 @ a9f50e52)
	if parsedURL.ProtocolIs("blob") {
		request.urlLoaderFactory = blobURLFetcher{blob: ctx.engine.publicURLs.resolve(parsedURL)}
	}
	// "If |mode| is "navigate", throw a TypeError."
	if init.mode == requestModeNavigate {
		throwTypeError(ctx.vm, context+"Cannot construct a Request with a RequestInit whose mode member is set as 'navigate'.")
	}
	if init.mode != "" {
		request.mode = init.mode
	}
	if init.credentials != "" {
		request.credentials = init.credentials
	}
	// "If |init|'s method member is present, let |method| be it and run
	// these substeps:"
	if init.hasMethod {
		// "If |method| is not a method or method is a forbidden method, throw
		// a TypeError." IsValidHTTPToken (platform/network/http_parsers.cc:520
		// @ feb46ee8, :518 @ a9f50e52) is isHTTPToken for a string that is
		// UTF-8 here: a character above 0x7F is no token character.
		if !isHTTPToken(init.method) {
			throwTypeError(ctx.vm, context+"'"+init.method+"' is not a valid HTTP method.")
		}
		if isForbiddenMethod(init.method) {
			throwTypeError(ctx.vm, context+"'"+init.method+"' HTTP method is unsupported.")
		}
		// "Normalize |method|." "Set |request|'s method to |method|."
		request.method = normalizeMethod(init.method)
	}
	// "If |r|'s request's mode is "no-cors", run these substeps: If |r|'s
	// request's method is not a CORS-safelisted method, throw a TypeError."
	// (:758-766 @ feb46ee8, :835-843 @ a9f50e52)
	if request.mode == requestModeNoCors && !isCorsSafelistedMethod(request.method) {
		throwTypeError(ctx.vm, context+"'"+request.method+"' is unsupported in no-cors mode.")
	}
	// "If either |init|["body"] exists and is non-null or |inputBody| is
	// non-null, and |request|'s method is `GET` or `HEAD`, throw a
	// TypeError." (:805-816 @ feb46ee8, :881-892 @ a9f50e52)
	if init.hasBody && (request.method == httpMethodGET || request.method == httpMethodHEAD) {
		throwTypeError(ctx.vm, context+"Request with GET/HEAD method cannot have body.")
	}
	return request
}
