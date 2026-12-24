package visualtest

import (
	"net/http"
	"path/filepath"
	"reflect"
	"testing"

	"louis14/pkg/images"
	"louis14/pkg/network/cors"
	"louis14/pkg/weborigin"
)

func TestWPTPipeHeaders(t *testing.T) {
	for _, tc := range []struct {
		name, url string
		want      http.Header
	}{
		{"no query", "/x.png", http.Header{}},
		{"another parameter", "/x.png?a=header(A,b)", http.Header{}},
		{"one header", "/x.png?pipe=header(A,b)", http.Header{"A": {"b"}}},
		{"two headers", "/x.png?pipe=header(A,b)|header(C,d)", http.Header{"A": {"b"}, "C": {"d"}}},
		{"percent-encoded", "/x.png?pipe=header%28A,b%29%7Cheader(C,d%20e)", http.Header{"A": {"b"}, "C": {"d e"}}},
		{"other functions", "/x.png?pipe=trickle(d1)|header(A,b)|status(200)|gzip", http.Header{"A": {"b"}}},
		{"set twice", "/x.png?pipe=header(A,b)|header(a,c)", http.Header{"A": {"c"}}},
		{"appended", "/x.png?pipe=header(A,b)|header(A,c,True)", http.Header{"A": {"b", "c"}}},
		{"not appended", "/x.png?pipe=header(A,b)|header(A,c,false)", http.Header{"A": {"c"}}},
		{"escapes", `/x.png?pipe=header(A,b\,c\)\\)`, http.Header{"A": {`b,c)\`}}},
		{"empty value", "/x.png?pipe=header(A,)", http.Header{"A": {""}}},
		{"no value", "/x.png?pipe=header(A)", http.Header{}},
		{"not closed", "/x.png?pipe=header(A,b", http.Header{"A": {"b"}}},
		{"last pipe counts", "/x.png?pipe=header(A,b)&pipe=header(C,d)", http.Header{"C": {"d"}}},
		{"fragment", "/x.png#?pipe=header(A,b)", http.Header{}},
		// wptserve's parse_qs splits at "&" only, reads "+" as a space and
		// drops a parameter without a value (handlers.py:124-141 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"semicolon", "/x.png?pipe=header(A,b;c=d)|header(C,d)", http.Header{"A": {"b;c=d"}, "C": {"d"}}},
		{"plus", "/x.png?pipe=header(A,b+c%2Bd)", http.Header{"A": {"b c+d"}}},
		{"empty pipe does not count", "/x.png?pipe=header(A,b)&pipe=", http.Header{"A": {"b"}}},
		// The header reaches the browser without the space around its value.
		{"space around the value", "/x.png?pipe=header(A,%20b%20)", http.Header{"A": {"b"}}},
	} {
		if got := wptPipeHeaders(tc.url); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: headers %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWPTImageFetcher(t *testing.T) {
	base := filepath.Join(t.TempDir(), "wpt-css3", "css-x")
	writeTestFile(t, filepath.Join(base, "x.png"), "bytes")
	fetcher := wptImageFetcher{newWPTResourceResolver(base)}
	other := weborigin.Create(otherPortOrigin)
	if got, want := fetcher.CreateRequest("x.png"), (images.ImageRequest{URL: "x.png", RequestorOrigin: weborigin.Create(topOrigin)}); got != want {
		t.Errorf("request %+v, want %+v", got, want)
	}
	const otherURL = otherPortOrigin + "/css/css-x/x.png"
	for _, tc := range []struct {
		name    string
		request images.ImageRequest
		want    cors.FetchResponseType
		fails   bool
	}{
		{"relative", images.ImageRequest{URL: "x.png"}, cors.FetchResponseTypeBasic, false},
		{"root-relative", images.ImageRequest{URL: "/css/css-x/x.png"}, cors.FetchResponseTypeBasic, false},
		{"other port", images.ImageRequest{URL: otherURL}, cors.FetchResponseTypeOpaque, false},
		{"other port, asked from there", images.ImageRequest{URL: otherURL, RequestorOrigin: other}, cors.FetchResponseTypeBasic, false},
		{"other port, CORS", images.ImageRequest{URL: otherURL, Mode: cors.RequestModeCors}, 0, true},
		{"other port, CORS and allowed", images.ImageRequest{URL: otherURL + allowOrigin(topOrigin) + allowCredentials, Mode: cors.RequestModeCors}, cors.FetchResponseTypeCors, false},
		{"data URL, CORS", images.ImageRequest{URL: "data:,bytes", Mode: cors.RequestModeCors}, cors.FetchResponseTypeBasic, false},
		{"missing file", images.ImageRequest{URL: "y.png"}, 0, true},
	} {
		if tc.request.RequestorOrigin.IsZero() {
			tc.request.RequestorOrigin = weborigin.Create(topOrigin)
		}
		response, err := fetcher.Fetch(tc.request)
		if tc.fails {
			if err == nil {
				t.Errorf("%s: no error", tc.name)
			}
			continue
		}
		if err != nil || string(response.Data) != "bytes" || response.Type != tc.want {
			t.Errorf("%s: %q, type %v, %v; want type %v", tc.name, response.Data, response.Type, err, tc.want)
		}
	}
}
