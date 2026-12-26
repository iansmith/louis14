package js

import (
	urlpkg "louis14/pkg/url"

	"github.com/dop251/goja"
)

// fetchRequestData is the request fetch() makes: of Blink's FetchRequestData
// (core/fetch/fetch_request_data.h:40 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :41 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) the URL, the mode and the
// credentials mode, which is all a louis14 fetcher is told of a request. Its
// origin is the document's.
//
// Not ported: the Request interface (so a request is made from a URL string
// alone), Headers, and every member of RequestInit but mode and credentials:
// the method is GET, there is no body, a redirect is followed.
type fetchRequestData struct {
	url         urlpkg.KURL
	mode        string // a value of the IDL enum RequestMode
	credentials string // a value of the IDL enum RequestCredentials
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

// requestInit is the IDL dictionary RequestInit converted: the members
// louis14 reads, "" for one that is not set.
type requestInit struct {
	credentials, mode string
}

// toRequestInit converts v to a RequestInit. The bindings read a
// dictionary's members in the order of their names, so credentials before
// mode.
func toRequestInit(vm *goja.Runtime, context string, v goja.Value) requestInit {
	var init requestInit
	if d := toDictionary(vm, context, "RequestInit", v); d != nil {
		init.credentials = d.enumMember("credentials", "RequestCredentials",
			requestCredentialsOmit, requestCredentialsSameOrigin, requestCredentialsInclude)
		init.mode = d.enumMember("mode", "RequestMode",
			requestModeNavigate, requestModeSameOrigin, requestModeNoCors, requestModeCors)
	}
	return init
}

// createRequestWithString mirrors Request::CreateRequestWithRequestOrString
// for an input that is a string (core/fetch/request.cc:330 @ feb46ee8, :339
// @ a9f50e52): the input parsed with the document's base URL, and the mode
// and credentials mode of init, "cors" and "same-origin" when it sets none
// (:542-581 @ feb46ee8).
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
	request := &fetchRequestData{url: parsedURL, mode: requestModeCors, credentials: requestCredentialsSameOrigin}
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
	return request
}
