package js

import (
	"fmt"
	"slices"
	"testing"

	"louis14/pkg/images"
	"louis14/pkg/network/cors"
	"louis14/pkg/weborigin"
)

// fetch() returns a promise that a later task settles with a Response, whose
// body is read once, as text, JSON, a Blob, an ArrayBuffer or bytes
// (GlobalFetch::ScopedFetcher::Fetch, core/fetch/global_fetch.cc:65 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; FetchManager::Fetch,
// core/fetch/fetch_manager.cc:1758 @ feb46ee8, :1615 @ a9f50e52; Response's
// attributes, core/fetch/response.cc:465-513 @ feb46ee8, :457-505 @
// a9f50e52; Body, core/fetch/body.cc:264-367 @ feb46ee8, :257-360 @
// a9f50e52).
func TestFetch(t *testing.T) { runChrome159Scenario(t, "fetch") }

// json() parses with v8::JSON::Parse and rejects with the exception it
// threw, which a page's own JSON.parse and SyntaxError do not replace
// (BodyJsonConsumer::DidFetchDataLoadedString, core/fetch/body.cc:189 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :182 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFetchJSON(t *testing.T) { runChrome159Scenario(t, "fetch_json") }

// A request resolves its blob: URL when it is made, so the fetch succeeds
// though the URL is revoked before the fetch starts
// (Request::CreateRequestWithRequestOrString, core/fetch/request.cc:410 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :419 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFetchOfARevokedBlobURL(t *testing.T) { runChrome159Scenario(t, "fetch_revoked_blob") }

// The method and body members of init: a method that is no token or is
// forbidden and a body with GET or HEAD reject the promise with a TypeError
// (Request::CreateRequestWithRequestOrString, core/fetch/request.cc:696 and
// :805 @ feb46ee8, :758 and :881 @ a9f50e52), a data: URL is fetched with
// any method, a blob: URL with GET alone.
func TestFetchMethodAndBody(t *testing.T) { runChrome159Scenario(t, "fetch_method_body") }

// A request in no-cors mode whose method is not CORS-safelisted (GET, HEAD or
// POST) rejects the promise with a TypeError
// (Request::CreateRequestWithRequestOrString, core/fetch/request.cc:758-766
// @ feb46ee8, :835-843 @ a9f50e52).
func TestFetchNoCorsMethod(t *testing.T) { runChrome159Scenario(t, "fetch_no_cors_method") }

// pageFetcher is a page's resource fetcher that keeps the requests it was
// asked, in order, answers the URLs in data with a response of responseType,
// and knows the MIME type of each. The type is asked of the fetcher by URL
// (ResponseMIMEType) because images.ImageResponse, the response of the
// page's fetcher, carries none.
type pageFetcher struct {
	data         map[string][]byte
	mimeTypes    map[string]string
	responseType cors.FetchResponseType
	requests     []images.ImageRequest
}

func (f *pageFetcher) CreateRequest(url string) images.ImageRequest {
	return images.NewImageRequest(url)
}

func (f *pageFetcher) Fetch(request images.ImageRequest) (images.ImageResponse, error) {
	f.requests = append(f.requests, request)
	data, ok := f.data[request.URL]
	if !ok {
		return images.ImageResponse{}, fmt.Errorf("refused: %s", request.URL)
	}
	return images.ImageResponse{Data: data, Type: f.responseType}, nil
}

func (f *pageFetcher) ResponseMIMEType(url string) string { return f.mimeTypes[url] }

// A fetch goes through the fetcher the page loads its resources with: the
// request is the document's, for the URL completed against its base URL, a
// CORS one with credentials for its own origin unless the init says
// otherwise (Request::CreateRequestWithRequestOrString,
// core/fetch/request.cc:330,395,542,580 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :339,404,551,589 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A request the fetcher refuses
// rejects with the "Failed to fetch" TypeError made when fetch() was called
// (core/fetch/fetch_manager.cc:317 @ feb46ee8, :312 @ a9f50e52), and an
// opaque response shows nothing of itself
// (FetchResponseData::CreateOpaqueFilteredResponse,
// core/fetch/fetch_response_data.cc:109 @ both).
func TestFetchGoesThroughThePageFetcher(t *testing.T) {
	const sameOrigin = testOrigin + "/dir/support/a.txt?q"
	const crossOrigin = "http://www1.web-platform.test:8000/b.bin"
	origin := weborigin.Create(testPageURL)
	for _, tc := range []struct {
		name         string
		script       string
		responseType cors.FetchResponseType
		want         string
		request      images.ImageRequest
	}{
		{
			name: "relative URL",
			script: `fetch("support/a.txt?q#frag").then(function(r) {
				log([r.url, r.type, r.status, r.ok].join(","));
				return r.blob();
			}).then(function(b) { log(b.type + "," + b.size); return b.text(); }).then(log);`,
			responseType: cors.FetchResponseTypeBasic,
			want:         sameOrigin + ",basic,200,true;text/plain,5;hello;",
			request:      images.ImageRequest{URL: sameOrigin, RequestorOrigin: origin, Mode: cors.RequestModeCors, Credentials: cors.CredentialsModeSameOrigin},
		},
		{
			name: "cross-origin, allowed",
			script: `fetch("` + crossOrigin + `", {credentials: "include"}).then(function(r) {
				log([r.url, r.type, r.status].join(","));
				return r.blob();
			}).then(function(b) { log(b.type + "," + b.size); });`,
			responseType: cors.FetchResponseTypeCors,
			want:         crossOrigin + ",cors,200;,3;",
			request:      images.ImageRequest{URL: crossOrigin, RequestorOrigin: origin, Mode: cors.RequestModeCors, Credentials: cors.CredentialsModeInclude},
		},
		{
			name:    "refused",
			script:  `fetch("/missing").then(function() { log("resolved"); }, function(e) { log(String(e)); });`,
			want:    "TypeError: Failed to fetch;",
			request: images.ImageRequest{URL: testOrigin + "/missing", RequestorOrigin: origin, Mode: cors.RequestModeCors, Credentials: cors.CredentialsModeSameOrigin},
		},
		{
			name: "no-cors",
			script: `fetch("` + crossOrigin + `", {mode: "no-cors"}).then(function(r) {
				log([r.url, r.type, r.status, r.ok, r.statusText].join(","));
				return r.text();
			}).then(function(s) { log("[" + s + "]"); });`,
			responseType: cors.FetchResponseTypeOpaque,
			want:         ",opaque,0,false,;[];",
			request:      images.ImageRequest{URL: crossOrigin, RequestorOrigin: origin, Mode: cors.RequestModeNoCors, Credentials: cors.CredentialsModeSameOrigin},
		},
		{
			name:   "same-origin mode, cross-origin URL",
			script: `fetch("` + crossOrigin + `", {mode: "same-origin"}).then(function() { log("resolved"); }, function(e) { log(String(e)); });`,
			want:   "TypeError: Failed to fetch;",
		},
	} {
		fetcher := &pageFetcher{
			data:         map[string][]byte{sameOrigin: []byte("hello"), crossOrigin: {1, 2, 3}},
			mimeTypes:    map[string]string{sameOrigin: "text/plain"},
			responseType: tc.responseType,
		}
		engine := New()
		engine.SetImageFetcher(fetcher)
		if got := runScriptAt(t, engine, testPageURL, "", tc.script); got != tc.want {
			t.Errorf("%s: log = %q, want %q", tc.name, got, tc.want)
		}
		var want []images.ImageRequest
		if tc.request != (images.ImageRequest{}) {
			want = append(want, tc.request)
		}
		if !slices.Equal(fetcher.requests, want) {
			t.Errorf("%s: requests = %+v, want %+v", tc.name, fetcher.requests, want)
		}
	}
}
