package js

import (
	"louis14/pkg/network/cors"
	urlpkg "louis14/pkg/url"

	"github.com/dop251/goja"
)

// fetchResponseData is a response: of Blink's FetchResponseData
// (core/fetch/fetch_response_data.h:34 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :31 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; .cc lines cited in that order)
// what a louis14 fetcher tells of one. There is no header list: mimeType
// stands for the Content-Type header, the one header louis14 reads.
type fetchResponseData struct {
	responseType cors.FetchResponseType
	// url is the last URL of the response's URL list, the null URL for an
	// empty list.
	url           urlpkg.KURL
	status        int
	statusMessage string
	mimeType      string
	// buffer is the body, nil for none.
	buffer *bodyStreamBuffer
}

// createBasicFilteredResponse and createCorsFilteredResponse mirror
// FetchResponseData::CreateBasicFilteredResponse and
// CreateCorsFilteredResponse (fetch_response_data.cc:62,81 at both SHAs):
// the response under another type. The headers they drop are not ported.
func (r *fetchResponseData) createBasicFilteredResponse() *fetchResponseData {
	filtered := *r
	filtered.responseType = cors.FetchResponseTypeBasic
	return &filtered
}

func (r *fetchResponseData) createCorsFilteredResponse() *fetchResponseData {
	filtered := *r
	filtered.responseType = cors.FetchResponseTypeCors
	return &filtered
}

// createOpaqueFilteredResponse mirrors
// FetchResponseData::CreateOpaqueFilteredResponse
// (fetch_response_data.cc:109 at both SHAs): "type is 'opaque', url list is
// the empty list, status is 0, status message is the empty byte sequence,
// header list is the empty list, body is null".
func (r *fetchResponseData) createOpaqueFilteredResponse() *fetchResponseData {
	return &fetchResponseData{responseType: cors.FetchResponseTypeOpaque}
}

// response is script's Response: Blink's Response (core/fetch/response.h
// and response.cc, lines cited @ feb46ee8, then @ a9f50e52).
//
// Not ported: the constructor and the statics error(), redirect() and
// json(), the headers attribute and clone(); of Body, see body.
type response struct {
	response *fetchResponseData
}

const responseInterface = "Response"

func (r *response) bodyBuffer() *bodyStreamBuffer { return r.response.buffer }

// mimeType mirrors Response::MimeType (response.cc:566, :558): the
// Content-Type header in lower case, its parameters included
// (FetchHeaderList::ExtractMIMEType, core/fetch/fetch_header_list.cc:59 at
// both SHAs).
func (r *response) mimeType() string { return r.response.mimeType }

// responseTypeNames are the values of the IDL enum ResponseType that a
// fetch response has (Response::type, response.cc:465, :457).
var responseTypeNames = map[cors.FetchResponseType]string{
	cors.FetchResponseTypeDefault: "default",
	cors.FetchResponseTypeBasic:   "basic",
	cors.FetchResponseTypeCors:    "cors",
	cors.FetchResponseTypeOpaque:  "opaque",
}

// registerResponse defines the Response interface
// (core/fetch/response.idl:9-31 @ feb46ee8), which script cannot construct
// here: a response is what fetch() resolves with (Response::Create,
// response.cc:330, :329).
func registerResponse(ctx *domContext) {
	vm := ctx.vm
	info := newWrapperTypeInfo[response](vm, responseInterface, 0, nil)
	ctx.responseType = info

	info.attribute("type", func(r *response) goja.Value { return vm.ToValue(responseTypeNames[r.response.responseType]) }, nil)
	// Response::url (response.cc:484, :476): "the empty string if
	// response's url is null and response's url, serialized with the exclude
	// fragment flag set, otherwise."
	info.attribute("url", func(r *response) goja.Value {
		url := r.response.url // a null URL's text is the empty string
		url.RemoveFragmentIdentifier()
		return vm.ToValue(url.GetString())
	}, nil)
	// Response::redirected (response.cc:498, :490): the URL list has more
	// than one URL, which no louis14 fetcher reports.
	info.attribute("redirected", func(*response) goja.Value { return vm.ToValue(false) }, nil)
	info.attribute("status", func(r *response) goja.Value { return vm.ToValue(r.response.status) }, nil)
	// Response::ok (response.cc:507, :499).
	info.attribute("ok", func(r *response) goja.Value {
		return vm.ToValue(r.response.status >= 200 && r.response.status <= 299)
	}, nil)
	info.attribute("statusText", func(r *response) goja.Value { return vm.ToValue(r.response.statusMessage) }, nil)
	registerBody(ctx, info)
}
