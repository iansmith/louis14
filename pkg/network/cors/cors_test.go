package cors

import (
	"testing"

	"louis14/pkg/weborigin"
)

const (
	pageOrigin = "http://web-platform.test:8000"
	pageURL    = pageOrigin + "/page.html"
	sameURL    = pageOrigin + "/x.jpg"
	otherURL   = "http://web-platform.test:8001/x.jpg"
)

func TestCheckAccess(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		allowOrigin, credentials string // "" = no header
		mode                     CredentialsMode
		want                     bool
	}{
		{"no header", "", "", CredentialsModeSameOrigin, false},
		{"any origin", "*", "", CredentialsModeSameOrigin, true},
		{"exact origin", pageOrigin, "", CredentialsModeSameOrigin, true},
		{"another origin", "http://web-platform.test:8001", "", CredentialsModeSameOrigin, false},
		{"origin with a slash", pageOrigin + "/", "", CredentialsModeSameOrigin, false},
		{"origin in capitals", "HTTP://web-platform.test:8000", "", CredentialsModeSameOrigin, false},
		{"two origins", pageOrigin + ", *", "", CredentialsModeSameOrigin, false},
		{"include, any origin", "*", "", CredentialsModeInclude, false},
		{"include, any origin and credentials", "*", "true", CredentialsModeInclude, false},
		{"include, exact origin", pageOrigin, "", CredentialsModeInclude, false},
		{"include, exact origin and credentials", pageOrigin, "true", CredentialsModeInclude, true},
		{"include, credentials in capitals", pageOrigin, "TRUE", CredentialsModeInclude, false},
		{"include, no origin header", "", "true", CredentialsModeInclude, false},
	} {
		if err := CheckAccess(tc.allowOrigin, tc.credentials, tc.mode, weborigin.Create(pageURL)); (err == nil) != tc.want {
			t.Errorf("%s: CheckAccess = %v, want allowed %v", tc.name, err, tc.want)
		}
	}
}

// An opaque origin is allowed by its serialization, "null".
func TestCheckAccess_OpaqueOrigin(t *testing.T) {
	if err := CheckAccess("null", "", CredentialsModeSameOrigin, weborigin.Create("data:,")); err != nil {
		t.Errorf("CheckAccess = %v, want allowed", err)
	}
}

func TestCalculateResponseTainting(t *testing.T) {
	page := weborigin.Create(pageURL)
	for _, tc := range []struct {
		name      string
		url       string
		mode      RequestMode
		initiator weborigin.SecurityOrigin
		corsFlag  bool
		want      FetchResponseType
	}{
		{"no-cors, same origin", sameURL, RequestModeNoCors, page, false, FetchResponseTypeBasic},
		{"no-cors, other origin", otherURL, RequestModeNoCors, page, false, FetchResponseTypeOpaque},
		{"no-cors, data", "data:,a", RequestModeNoCors, page, false, FetchResponseTypeBasic},
		{"no-cors, no known origin", otherURL, RequestModeNoCors, weborigin.SecurityOrigin{}, false, FetchResponseTypeBasic},
		{"cors, no known origin", otherURL, RequestModeCors, weborigin.SecurityOrigin{}, false, FetchResponseTypeBasic},
		{"no-cors, opaque origin", sameURL, RequestModeNoCors, weborigin.Create("data:,"), false, FetchResponseTypeOpaque},
		{"cors, same origin", sameURL, RequestModeCors, page, false, FetchResponseTypeBasic},
		{"cors, other origin", otherURL, RequestModeCors, page, true, FetchResponseTypeCors},
		{"cors, data", "data:,a", RequestModeCors, page, true, FetchResponseTypeBasic},
	} {
		if got := ShouldCheckCors(tc.url, tc.initiator, tc.mode); got != tc.corsFlag {
			t.Errorf("%s: ShouldCheckCors = %v, want %v", tc.name, got, tc.corsFlag)
		}
		if got := CalculateResponseTainting(tc.url, tc.mode, tc.initiator, tc.corsFlag); got != tc.want {
			t.Errorf("%s: CalculateResponseTainting = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestIsCorsSameOriginResponseType(t *testing.T) {
	for responseType, want := range map[FetchResponseType]bool{
		FetchResponseTypeBasic:   true,
		FetchResponseTypeCors:    true,
		FetchResponseTypeDefault: true,
		FetchResponseTypeOpaque:  false,
	} {
		if got := IsCorsSameOriginResponseType(responseType); got != want {
			t.Errorf("IsCorsSameOriginResponseType(%v) = %v, want %v", responseType, got, want)
		}
	}
}
