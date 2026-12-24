// Package cors mirrors the part of Chromium's network::cors that decides
// whether a response may be read by the document that asked for it:
// services/network/public/cpp/cors/cors.cc. Lines are cited at Chrome 159,
// feb46ee808abee961e9321277b70b55697d3f8ad (feb46ee8), and at the pin
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b (a9f50e52).
package cors

import (
	"errors"
	"fmt"

	"louis14/pkg/weborigin"
	stdnet "louis14/std/net"
)

// RequestMode is a request's mode (network::mojom::RequestMode,
// services/network/public/mojom/fetch_api.mojom:12 @ feb46ee8 and @ a9f50e52),
// of which louis14's image requests use two.
type RequestMode int

const (
	// RequestModeNoCors is an image's mode without a crossorigin attribute.
	RequestModeNoCors RequestMode = iota
	// RequestModeCors makes a cross-origin response subject to CheckAccess.
	RequestModeCors
)

// CredentialsMode says when a request carries credentials
// (network::mojom::CredentialsMode, fetch_api.mojom:94 @ feb46ee8 and @
// a9f50e52).
type CredentialsMode int

const (
	// CredentialsModeInclude sends them to every origin.
	CredentialsModeInclude CredentialsMode = iota
	// CredentialsModeSameOrigin sends them to the document's own origin.
	CredentialsModeSameOrigin
)

// FetchResponseType is a response's type (network::mojom::FetchResponseType,
// fetch_api.mojom:117 @ feb46ee8 and @ a9f50e52). A failed fetch is an error
// here, not kError, and louis14's fetchers follow no redirect by hand, so
// there is no kOpaqueRedirect.
type FetchResponseType int

const (
	// FetchResponseTypeDefault is the type of a response nothing gave one
	// (URLResponseHead.response_type, url_response_head.mojom:185 @
	// feb46ee8, :180 @ a9f50e52).
	FetchResponseTypeDefault FetchResponseType = iota
	// FetchResponseTypeBasic is a same-origin response.
	FetchResponseTypeBasic
	// FetchResponseTypeCors is a cross-origin response CheckAccess allowed.
	FetchResponseTypeCors
	// FetchResponseTypeOpaque is a cross-origin response to a no-cors request.
	FetchResponseTypeOpaque
)

// CheckAccess is the CORS check of a cross-origin http(s) response
// (cors::CheckAccess, cors.cc:141 @ feb46ee8, :144 @ a9f50e52), nil when
// origin may read it. The headers are the values of
// Access-Control-Allow-Origin and Access-Control-Allow-Credentials, "" for
// one that is not there; an empty one fails the check all the same.
func CheckAccess(allowOriginHeader, allowCredentialsHeader string, mode CredentialsMode, origin weborigin.SecurityOrigin) error {
	switch allowOriginHeader {
	case "*":
		if mode == CredentialsModeInclude {
			return errors.New("CORS: Access-Control-Allow-Origin is * but credentials are included")
		}
		return nil
	case "":
		return errors.New("CORS: no Access-Control-Allow-Origin header")
	case origin.ToString():
	default:
		return fmt.Errorf("CORS: Access-Control-Allow-Origin %q does not match %q", allowOriginHeader, origin.ToString())
	}
	if mode == CredentialsModeInclude && allowCredentialsHeader != "true" {
		return fmt.Errorf("CORS: Access-Control-Allow-Credentials is %q, not \"true\"", allowCredentialsHeader)
	}
	return nil
}

// ShouldCheckCors reports whether the response to initiator's request for
// url is subject to CheckAccess (cors::ShouldCheckCors, cors.cc:220 @
// feb46ee8, :223 @ a9f50e52). Blink requires an initiator; without a known
// one nothing is checked.
func ShouldCheckCors(url string, initiator weborigin.SecurityOrigin, mode RequestMode) bool {
	return mode == RequestModeCors && !initiator.IsZero() && !initiator.IsSameOriginWith(weborigin.Create(url))
}

// CalculateResponseTainting returns the type of the response to origin's
// request for url; corsFlag is ShouldCheckCors
// (network::cors::CalculateResponseTainting,
// services/network/cors/cors_url_loader.cc:193 @ feb46ee8, :183 @ a9f50e52).
func CalculateResponseTainting(url string, mode RequestMode, origin weborigin.SecurityOrigin, corsFlag bool) FetchResponseType {
	switch {
	case stdnet.IsDataURL(url):
		return FetchResponseTypeBasic
	case corsFlag:
		return FetchResponseTypeCors
	case mode == RequestModeNoCors && !origin.IsZero() && !origin.IsSameOriginWith(weborigin.Create(url)):
		return FetchResponseTypeOpaque
	}
	return FetchResponseTypeBasic
}

// IsCorsSameOriginResponseType reports whether a document may read a
// response of this type (cors::IsCorsSameOriginResponseType, cors.cc:483 @
// feb46ee8, :473 @ a9f50e52).
func IsCorsSameOriginResponseType(t FetchResponseType) bool {
	return t != FetchResponseTypeOpaque
}
