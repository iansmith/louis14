package images

// Lines of Chromium are cited here at Chrome 159,
// feb46ee808abee961e9321277b70b55697d3f8ad (feb46ee8), and at the pin
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b (a9f50e52).

import (
	"louis14/pkg/html"
	"louis14/pkg/network/cors"
	"louis14/pkg/weborigin"
)

// ImageRequest is a request for an image, of which louis14 keeps what decides
// whether the document may read the response (network::ResourceRequest,
// services/network/public/cpp/resource_request.h:74 @ feb46ee8, :75 @
// a9f50e52). Equal requests have one response: it is the caches' key.
type ImageRequest struct {
	URL string
	// RequestorOrigin is the origin of the document that asks for the image
	// (ResourceRequestHead::RequestorOrigin, platform/loader/fetch/
	// resource_request.h:158 @ feb46ee8, :164 @ a9f50e52), the zero value
	// when not known.
	RequestorOrigin weborigin.SecurityOrigin
	Mode            cors.RequestMode
	Credentials     cors.CredentialsMode
}

// ImageResponse is the answer to an ImageRequest: an image's bytes and the
// type of the response (ResourceResponse::GetType, platform/loader/fetch/
// resource_response.h:267 @ feb46ee8, :255 @ a9f50e52).
type ImageResponse struct {
	Data []byte
	Type cors.FetchResponseType
}

// ImageFetcher fetches images. It supports network-based image loading
// without a dependency on the resource package.
type ImageFetcher interface {
	// CreateRequest returns the request the fetcher makes for the image at
	// url, from the document's origin (ResourceFetcher::RequestResource,
	// platform/loader/fetch/resource_fetcher.cc:1422 @ feb46ee8, :1411 @
	// a9f50e52).
	CreateRequest(url string) ImageRequest
	// Fetch returns the response to request; a failed CORS check is an error.
	Fetch(request ImageRequest) (ImageResponse, error)
}

// NewImageRequest returns the request for the image at url that no document
// or element says anything about: a no-cors one with credentials, from an
// origin that is not known.
func NewImageRequest(url string) ImageRequest { return ImageRequest{URL: url} }

// BytesFetcher returns the ImageFetcher over fetch, which knows no origins:
// its responses have the default type, whose image a page may read. It is
// nil for a nil fetch.
func BytesFetcher(fetch func(uri string) ([]byte, error)) ImageFetcher {
	if fetch == nil {
		return nil
	}
	return bytesFetcher(fetch)
}

type bytesFetcher func(uri string) ([]byte, error)

func (f bytesFetcher) CreateRequest(url string) ImageRequest { return NewImageRequest(url) }

func (f bytesFetcher) Fetch(request ImageRequest) (ImageResponse, error) {
	data, err := f(request.URL)
	return ImageResponse{Data: data}, err
}

// FetcherForDocument returns fetcher making its requests for doc: from doc's
// origin, or as they are when that is not known.
func FetcherForDocument(fetcher ImageFetcher, doc *html.Document) ImageFetcher {
	origin := doc.SecurityOrigin()
	if fetcher == nil || origin.IsZero() {
		return fetcher
	}
	return documentFetcher{fetcher, origin}
}

type documentFetcher struct {
	ImageFetcher
	origin weborigin.SecurityOrigin
}

func (f documentFetcher) CreateRequest(url string) ImageRequest {
	request := f.ImageFetcher.CreateRequest(url)
	request.RequestorOrigin = f.origin
	return request
}

// FetcherWithCrossOrigin returns fetcher making its requests with the state
// of a crossorigin attribute: anonymous makes a CORS request with
// credentials for the document's own origin only, use-credentials one with
// credentials. Mirrors FetchParameters::SetCrossOriginAccessControl
// (platform/loader/fetch/fetch_parameters.cc:55 @ feb46ee8, :54 @ a9f50e52),
// which ConfigureRequest calls for an element with the attribute
// (core/loader/image_loader.cc:338 @ feb46ee8, :337 @ a9f50e52).
func FetcherWithCrossOrigin(fetcher ImageFetcher, crossOrigin html.CrossOriginAttributeValue) ImageFetcher {
	if fetcher == nil || crossOrigin == html.CrossOriginAttributeNotSet {
		return fetcher
	}
	credentials := cors.CredentialsModeSameOrigin
	if crossOrigin == html.CrossOriginAttributeUseCredentials {
		credentials = cors.CredentialsModeInclude
	}
	return crossOriginFetcher{fetcher, credentials}
}

type crossOriginFetcher struct {
	ImageFetcher
	credentials cors.CredentialsMode
}

func (f crossOriginFetcher) CreateRequest(url string) ImageRequest {
	request := f.ImageFetcher.CreateRequest(url)
	request.Mode, request.Credentials = cors.RequestModeCors, f.credentials
	return request
}
