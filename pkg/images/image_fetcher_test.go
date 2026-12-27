package images

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"testing"

	"louis14/pkg/graphics"
	"louis14/pkg/html"
	"louis14/pkg/network/cors"
	"louis14/pkg/weborigin"
)

// documentAt returns a document that was loaded from url.
func documentAt(url string) *html.Document {
	doc := &html.Document{Source: html.FrameSource{URL: url}}
	doc.CommitSecurityOrigin(weborigin.SecurityOrigin{})
	return doc
}

// No fetch function is no fetcher, in every check the loader makes: a nil
// func in a non-nil interface would be called.
func TestBytesFetcher_NilFetchIsNoFetcher(t *testing.T) {
	fetcher := BytesFetcher(nil)
	if fetcher != nil {
		t.Fatal("BytesFetcher(nil) is not nil")
	}
	doc := documentAt("http://a.test/")
	for name, f := range map[string]ImageFetcher{
		"BytesFetcher":           fetcher,
		"FetcherForDocument":     FetcherForDocument(fetcher, doc),
		"FetcherWithCrossOrigin": FetcherWithCrossOrigin(fetcher, html.CrossOriginAttributeAnonymous),
	} {
		if f != nil {
			t.Fatalf("%s: a nil fetcher became %#v", name, f)
		}
		const src = "nil-fetcher.png"
		if ImageLoadIsAttempted(src, f) {
			t.Errorf("%s: a load is attempted", name)
		}
		if !ImageIsPotentiallyAvailable(src, f) {
			t.Errorf("%s: an image that is still loading is not available", name)
		}
		if _, err := LoadImageWithFetcher(createTestPNGDataURI(), f); err != nil {
			t.Errorf("%s: a data: URL does not load: %v", name, err)
		}
		if globalCache.cached(NewImageRequest(createTestPNGDataURI())) == nil {
			t.Errorf("%s: the image is not cached under the plain request", name)
		}
		if _, err := LoadImageWithFetcher(src, f); err == nil {
			t.Errorf("%s: an image that is not on disk loads", name)
		}
	}
}

func TestFetcherRequests(t *testing.T) {
	fetcher := BytesFetcher(func(string) ([]byte, error) { return nil, nil })
	doc := documentAt("http://a.test/x.html")
	origin := weborigin.Create("http://a.test")
	bound := FetcherForDocument(fetcher, doc)
	for _, tc := range []struct {
		name    string
		fetcher ImageFetcher
		want    ImageRequest
	}{
		{"plain", fetcher, ImageRequest{URL: "u"}},
		{"no document", FetcherForDocument(fetcher, nil), ImageRequest{URL: "u"}},
		{"document of unknown origin", FetcherForDocument(fetcher, &html.Document{}), ImageRequest{URL: "u"}},
		{"document", bound, ImageRequest{URL: "u", RequestorOrigin: origin}},
		{"no attribute", FetcherWithCrossOrigin(bound, html.CrossOriginAttributeNotSet), ImageRequest{URL: "u", RequestorOrigin: origin}},
		{"anonymous", FetcherWithCrossOrigin(bound, html.CrossOriginAttributeAnonymous),
			ImageRequest{"u", origin, cors.RequestModeCors, cors.CredentialsModeSameOrigin}},
		{"use-credentials", FetcherWithCrossOrigin(bound, html.CrossOriginAttributeUseCredentials),
			ImageRequest{"u", origin, cors.RequestModeCors, cors.CredentialsModeInclude}},
		// A frame's fetcher is made from its container's.
		{"document in a document", FetcherForDocument(bound, documentAt("http://b.test/")),
			ImageRequest{URL: "u", RequestorOrigin: weborigin.Create("http://b.test")}},
	} {
		if got := tc.fetcher.CreateRequest("u"); got != tc.want {
			t.Errorf("%s: request %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// typedFetcher serves data with the response type of the request's mode, and
// counts the fetches.
type typedFetcher struct {
	data    []byte
	types   map[cors.RequestMode]cors.FetchResponseType
	fetches *int
}

func (f typedFetcher) CreateRequest(url string) ImageRequest { return NewImageRequest(url) }

func (f typedFetcher) Fetch(request ImageRequest) (ImageResponse, error) {
	*f.fetches++
	return ImageResponse{Data: f.data, Type: f.types[request.Mode]}, nil
}

// exifJPEG returns a w×h JPEG whose EXIF orientation is 6 (rotated).
func exifJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	header := exifJPEGHeader(binary.BigEndian, 6)
	header = header[:len(header)-4] // its SOS marker
	return append(header, buf.Bytes()[2:]...)
}

// Only an opaque response forces the orientation: the size layout takes and
// the bitmap paint draws agree for every type. A response of the default
// type, from a fetcher that knows no origins, is not forced.
func TestForceOrientationIfNecessary(t *testing.T) {
	data := exifJPEG(t, 6, 4)
	for _, tc := range []struct {
		name   string
		typ    cors.FetchResponseType
		forced bool
	}{
		{"default", cors.FetchResponseTypeDefault, false},
		{"basic", cors.FetchResponseTypeBasic, false},
		{"cors", cors.FetchResponseTypeCors, false},
		{"opaque", cors.FetchResponseTypeOpaque, true},
	} {
		fetcher := typedFetcher{data, map[cors.RequestMode]cors.FetchResponseType{cors.RequestModeNoCors: tc.typ}, new(int)}
		for _, respect := range []graphics.RespectImageOrientationEnum{graphics.RespectImageOrientation, graphics.DoNotRespectImageOrientation} {
			wantW, wantH := 6, 4
			if tc.forced || respect == graphics.RespectImageOrientation {
				wantW, wantH = 4, 6
			}
			url := "force-" + tc.name + ".jpg"
			w, h, err := IntrinsicSizeWithFetcher(url, fetcher, respect)
			if err != nil || w != wantW || h != wantH {
				t.Errorf("%s, respect %v: size %dx%d, %v; want %dx%d", tc.name, respect, w, h, err, wantW, wantH)
			}
			img, err := LoadImageForOrientation(url, fetcher, respect)
			if err != nil {
				t.Fatal(err)
			}
			if size := img.Bounds().Size(); size.X != wantW || size.Y != wantH {
				t.Errorf("%s, respect %v: bitmap %v, want %dx%d", tc.name, respect, size, wantW, wantH)
			}
		}
	}
}

// The caches answer a request only with the response to an equal one,
// whichever comes first (Resource::CanReuse).
func TestImageCache_KeyedByRequest(t *testing.T) {
	const none = graphics.DoNotRespectImageOrientation
	for _, corsFirst := range []bool{true, false} {
		fetches := 0
		plain := typedFetcher{exifJPEG(t, 6, 4), map[cors.RequestMode]cors.FetchResponseType{
			cors.RequestModeNoCors: cors.FetchResponseTypeOpaque,
			cors.RequestModeCors:   cors.FetchResponseTypeCors,
		}, &fetches}
		url := "keyed-cors-last.jpg"
		order := []ImageFetcher{plain, FetcherWithCrossOrigin(plain, html.CrossOriginAttributeAnonymous)}
		if corsFirst {
			url = "keyed-cors-first.jpg"
			order[0], order[1] = order[1], order[0]
		}
		for range 2 {
			for _, fetcher := range order {
				wantWidth := 4
				if fetcher.CreateRequest(url).Mode == cors.RequestModeCors {
					wantWidth = 6
				}
				if w, _, err := IntrinsicSizeWithFetcher(url, fetcher, none); err != nil || w != wantWidth {
					t.Errorf("CORS first %v: width %d, %v; want %d", corsFirst, w, err, wantWidth)
				}
			}
		}
		if fetches != 2 {
			t.Errorf("CORS first %v: %d fetches, want one for each request", corsFirst, fetches)
		}
	}
}

// A document of opaque origin loads an image once, however often it is asked
// for, and shares it with the documents that have its origin, not with one
// that has another (Resource::CanReuse, platform/loader/fetch/resource.cc:1016 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestImageCache_OpaqueOrigin(t *testing.T) {
	fetches := 0
	data := exifJPEG(t, 6, 4)
	fetcher := BytesFetcher(func(string) ([]byte, error) {
		fetches++
		return data, nil
	})
	document := documentAt("data:text/html,x")
	child := &html.Document{Source: html.FrameSource{URL: "about:blank"}}
	child.CommitSecurityOrigin(document.SecurityOrigin())
	for _, step := range []struct {
		name string
		doc  *html.Document
		want int
	}{
		{"first use", document, 1},
		{"second use", document, 1},
		{"in a child of the same origin", child, 1},
		{"in another document of the same URL", documentAt("data:text/html,x"), 2},
	} {
		if _, err := LoadImageWithFetcher("opaque-origin.jpg", FetcherForDocument(fetcher, step.doc)); err != nil {
			t.Fatal(err)
		}
		if fetches != step.want {
			t.Errorf("%s: %d fetches, want %d", step.name, fetches, step.want)
		}
	}
}
