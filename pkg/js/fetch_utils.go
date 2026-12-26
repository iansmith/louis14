package js

import "strings"

// fetch_utils.go ports the methods of Blink's FetchUtils
// (platform/loader/fetch/fetch_utils.cc, the same lines @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) that fetch() asks about a
// request's method, a token (isHTTPToken).

// http_names::kGET and kHEAD.
const (
	httpMethodGET  = "GET"
	httpMethodHEAD = "HEAD"
)

// isForbiddenMethod mirrors FetchUtils::IsForbiddenMethod (:49) over
// network::cors::IsForbiddenMethod
// (services/network/public/cpp/cors/cors.cc:476 @ feb46ee8, :466 @
// a9f50e52).
func isForbiddenMethod(method string) bool {
	switch strings.ToUpper(method) {
	case "CONNECT", "TRACE", "TRACK":
		return true
	}
	return false
}

// normalizeMethod mirrors FetchUtils::NormalizeMethod (:63): a method the
// Fetch standard normalizes is written in upper case.
func normalizeMethod(method string) string {
	for _, known := range []string{httpMethodGET, "POST", "DELETE", httpMethodHEAD, "OPTIONS", "PUT"} {
		if strings.EqualFold(method, known) {
			return known
		}
	}
	return method
}
