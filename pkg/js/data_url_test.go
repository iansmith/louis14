package js

import "testing"

// The Content-Type of a data: URL's response is the type of the blob
// fetch(url).then(r => r.blob()) gives; the values are Chrome 159's
// (DataURL::BuildResponse, net/base/data_url.cc:471 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDataURLContentTypeMatchesChrome159(t *testing.T) {
	for url, want := range map[string]string{
		"data:,abc":                       "text/plain;charset=us-ascii",
		"data:text/plain;charset=UTF-8,x": "text/plain;charset=utf-8",
		"data:TEXT/Html;foo=Bar,x":        "text/html;foo=bar",
		"data:;charset=utf-8,x":           "text/plain;charset=utf-8",
		"data:image/png;base64,AAEC":      "image/png",
		"data:text/plain,x":               "text/plain",
		"data: text/plain ,x":             "text/plain",
		"data:bogus,x":                    "text/plain;charset=us-ascii",
	} {
		got, ok := dataURLContentType(url)
		if !ok {
			t.Errorf("%s: no response; Chrome 159 has the type %q", url, want)
			continue
		}
		// Blob::NormalizeType (core/fileapi/blob.cc:346 @ feb46ee8, :361 @
		// a9f50e52) puts the type in lower case, as response.blob() does.
		if got := asciiLower(got); got != want {
			t.Errorf("%s: blob type %q, Chrome 159 has %q", url, got, want)
		}
	}
	if got, ok := dataURLContentType("data:text/plain"); ok {
		t.Errorf("a data: URL without a comma has a response, %q; Chrome 159 fails the fetch", got)
	}
}
