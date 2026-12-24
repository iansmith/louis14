// Package weborigin mirrors Blink's platform/weborigin: the origin of a URL
// and the same-origin comparison. Lines are cited at Chrome 159,
// feb46ee808abee961e9321277b70b55697d3f8ad (feb46ee8), and at the pin
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b (a9f50e52).
package weborigin

import (
	neturl "net/url"
	"strconv"
	"strings"
)

// SecurityOrigin is the origin of a document or a resource
// (platform/weborigin/security_origin.h:61 @ feb46ee8, :60 @ a9f50e52): a
// scheme, host and port, or an opaque origin. The zero value is an origin that
// is not known, such as that of a page rendered from a string; Blink has no
// such document.
//
// Blink's opaque origin equals itself by its nonce. Here it equals nothing:
// a URL has no origin to compare but the one Create makes, so no two values
// ever stand for one opaque origin.
type SecurityOrigin struct {
	protocol string
	// host is in lower case, an IPv6 address with its brackets.
	host string
	// port is the effective port: the scheme's default when a URL has none.
	port   uint16
	opaque bool
}

// defaultPorts are the default ports of the schemes whose URLs have a host
// (DefaultPortForProtocol, platform/weborigin/known_ports.cc:65 @ feb46ee8
// and a9f50e52).
var defaultPorts = map[string]uint16{"http": 80, "https": 443, "ws": 80, "wss": 443, "ftp": 21}

// Create returns the origin of url. Mirrors SecurityOrigin::Create and
// CreateInternal (security_origin.cc:151 @ feb46ee8 and a9f50e52): a blob:
// URL has the origin of the URL inside it, a file: URL one without a host;
// a URL that is not valid or absolute, or whose scheme has no authority
// (data:, about:), is opaque (ShouldTreatAsOpaqueOrigin, :104).
//
// A host is only put in lower case, not canonicalized otherwise.
func Create(url string) SecurityOrigin {
	protocol, rest := splitProtocol(url)
	if protocol == "blob" {
		// An inner URL that is itself wrapped makes the URL invalid.
		if protocol, rest = splitProtocol(rest); protocol == "blob" {
			return SecurityOrigin{opaque: true}
		}
	}
	if protocol == "file" {
		return SecurityOrigin{protocol: protocol}
	}
	defaultPort, ok := defaultPorts[protocol]
	if !ok {
		return SecurityOrigin{opaque: true}
	}
	authority := strings.TrimLeft(rest, `/\`)
	if end := strings.IndexAny(authority, `/\?#`); end >= 0 {
		authority = authority[:end]
	}
	hostAndPort := authority[strings.LastIndexByte(authority, '@')+1:]
	u, err := neturl.Parse("//" + hostAndPort)
	if err != nil || u.Hostname() == "" {
		return SecurityOrigin{opaque: true}
	}
	origin := SecurityOrigin{protocol: protocol, host: strings.ToLower(u.Hostname()), port: defaultPort}
	if strings.Contains(origin.host, ":") {
		origin.host = "[" + origin.host + "]"
	}
	if u.Port() != "" {
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil {
			return SecurityOrigin{opaque: true}
		}
		origin.port = uint16(port)
	}
	return origin
}

// splitProtocol splits url at its first colon, the scheme in lower case.
func splitProtocol(url string) (protocol, rest string) {
	protocol, rest, _ = strings.Cut(url, ":")
	return strings.ToLower(protocol), rest
}

// IsZero reports whether the origin is not known.
func (o SecurityOrigin) IsZero() bool { return o == SecurityOrigin{} }

// Protocol returns the origin's scheme without its colon, "" for an opaque
// origin and for one that is not known (SecurityOrigin::Protocol).
func (o SecurityOrigin) Protocol() string { return o.protocol }

// IsSameOriginWith reports whether both origins are known, neither is
// opaque, and their scheme, host and port are equal
// (SecurityOrigin::IsSameOriginWith, security_origin.cc:592 @ feb46ee8, :587
// @ a9f50e52).
func (o SecurityOrigin) IsSameOriginWith(other SecurityOrigin) bool {
	return o == other && !o.opaque && !o.IsZero()
}

// ToString is the origin's serialization: "null" for an opaque one, and no
// port when it is the scheme's default (SecurityOrigin::ToString,
// security_origin.cc:527 @ feb46ee8, :522 @ a9f50e52; BuildRawString, :554,
// :549).
func (o SecurityOrigin) ToString() string {
	if o.opaque {
		return "null"
	}
	s := o.protocol + "://" + o.host
	if o.port != defaultPorts[o.protocol] {
		s += ":" + strconv.Itoa(int(o.port))
	}
	return s
}
