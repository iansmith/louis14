package url

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

// This file canonicalizes a whole URL, as Chromium's url::Canonicalize does
// for KURL. Like url.go it cites Chrome 159 (feb46ee8); every file cited here
// is the same at the pin a9f50e52 unless the pin's line is given too.
//
// Not ported: filesystem: URLs (CanonicalizeFileSystemUrl), Windows drive
// letters and UNC paths, a query's character encoding (every query is
// UTF-8), and the schemes an embedder registers (kStandardURLSchemes is
// Chromium's own list, and no scheme is an "opaque non-special" one).

// component is one part of a URL: its text, and whether the URL has that
// part at all. Mirrors url::Component
// (url/third_party/mozilla/url_parse.h:33 @ feb46ee8 and @ a9f50e52), which
// is a range of the spec: a URL may hold an empty query ("?"), which is
// not the same as none.
type component struct {
	text  string
	valid bool
}

// some returns the component with the text s.
func some(s string) component { return component{text: s, valid: true} }

// isNonempty mirrors url::Component::is_nonempty
// (url/third_party/mozilla/url_parse.h:76 at both SHAs).
func (c component) isNonempty() bool { return c.valid && c.text != "" }

// parsed holds the parts of a URL. Mirrors url::Parsed
// (url/third_party/mozilla/url_parse.h:171 @ feb46ee8 and @ a9f50e52), with
// each part's text in place of its range.
type parsed struct {
	scheme, username, password, host, port, path, query, ref component
	// hasOpaquePath: the URL is not hierarchical (data:, about:blank).
	hasOpaquePath bool
}

// DefaultPortForScheme returns the default port of a canonical scheme, and
// a negative number (portUnspecified) for a scheme that has none. Mirrors
// DefaultPortForScheme (url/url_canon_stdurl.cc:122-148 @ feb46ee8).
func DefaultPortForScheme(scheme string) int {
	switch scheme {
	case "http", "ws":
		return 80
	case "https", "wss":
		return 443
	case "ftp":
		return 21
	}
	return portUnspecified
}

// The results of parsePort that are no port number. Mirror PORT_UNSPECIFIED
// and PORT_INVALID (url/third_party/mozilla/url_parse.h:486 @ feb46ee8 and @
// a9f50e52).
const (
	portUnspecified = -1
	portInvalid     = -2
)

// parsePort reads a port: portUnspecified for an empty one, portInvalid for
// one that is no number of at most five digits, zeros in front aside, or
// that is above 65535. Mirrors DoParsePort
// (url/third_party/mozilla/url_parse.cc:679-719 @ feb46ee8).
func parsePort(port string) int {
	if port == "" {
		return portUnspecified
	}
	digits := strings.TrimLeft(port, "0")
	if digits == "" {
		return 0
	}
	const maxDigits = 5
	if len(digits) > maxDigits {
		return portInvalid
	}
	n := 0
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return portInvalid
		}
		n = n*10 + int(digits[i]-'0')
	}
	if n > 65535 {
		return portInvalid
	}
	return n
}

// parseUserInfo splits what is before an authority's "@" at its first ":".
// Mirrors ParseUserInfo (url/third_party/mozilla/url_parse.cc:88-108 @
// feb46ee8).
func parseUserInfo(user string) (username, password component) {
	if name, pass, found := strings.Cut(user, ":"); found {
		return some(name), some(pass)
	}
	return some(user), component{}
}

// parseServerInfo splits a host with its port at the last ":" that follows
// the "]" of an IPv6 literal. Mirrors ParseServerInfo
// (url/third_party/mozilla/url_parse.cc:111-154 @ feb46ee8).
func parseServerInfo(serverInfo string) (host, port component) {
	if serverInfo == "" {
		return component{}, component{}
	}
	ipv6Terminator := -1
	if serverInfo[0] == '[' {
		ipv6Terminator = len(serverInfo)
	}
	if i := strings.LastIndexByte(serverInfo, ']'); i >= 0 {
		ipv6Terminator = i
	}
	colon := strings.LastIndexByte(serverInfo, ':')
	if colon <= ipv6Terminator {
		return some(serverInfo), component{}
	}
	if colon > 0 {
		host = some(serverInfo[:colon])
	}
	return host, some(serverInfo[colon+1:])
}

// doParseAuthority splits an authority into the user name, the password, the
// host and the port. An empty authority has no host in a special URL and an
// empty one in any other. Mirrors DoParseAuthority
// (url/third_party/mozilla/url_parse.cc:161-206 @ feb46ee8).
func doParseAuthority(authority string, special bool, p *parsed) {
	if authority == "" {
		p.host = component{valid: !special}
		return
	}
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		p.username, p.password = parseUserInfo(authority[:at])
		authority = authority[at+1:]
	}
	p.host, p.port = parseServerInfo(authority)
}

// setFullPath sets the path, the query and the fragment of p from what
// follows the authority. An empty path is no path; a query and a fragment
// are there, empty or not, once their delimiter is. Mirrors ParsePath
// (url/third_party/mozilla/url_parse.cc:229-279 @ feb46ee8).
func (p *parsed) setFullPath(fullPath string) {
	path, query, ref := parsePath(fullPath)
	p.path = component{text: path, valid: path != ""}
	p.query = withoutDelimiter(query)
	p.ref = withoutDelimiter(ref)
}

// withoutDelimiter makes a component of a query or a fragment as parsePath
// returns them: with the delimiter, or empty for none.
func withoutDelimiter(s string) component {
	if s == "" {
		return component{}
	}
	return some(s[1:])
}

// parseStandardURL parses a URL with a special scheme other than file:,
// whose scheme with its ":" is the first schemeLen bytes. Mirrors
// DoParseStandardUrl (url/third_party/mozilla/url_parse.cc:353-371 @
// feb46ee8).
func parseStandardURL(spec string, schemeLen int) parsed {
	p := parsed{scheme: some(spec[:schemeLen-1])}
	authority, fullPath := doParseAfterSpecialScheme(spec[schemeLen:])
	doParseAuthority(authority, true, &p)
	p.setFullPath(fullPath)
	return p
}

// parseFileURL parses a file: URL. Mirrors DoParseFileUrl
// (url/url_parse_file.cc:108-185 @ feb46ee8, the lines that are not
// Windows').
func parseFileURL(spec string, schemeLen int) parsed {
	p := parsed{scheme: some(spec[:schemeLen-1])}
	host, fullPath := doParseFileURL(spec[schemeLen:])
	p.host = component{text: host, valid: host != ""}
	p.setFullPath(fullPath)
	return p
}

// parseNonSpecialURL parses a URL whose scheme is not special, the scheme
// with its ":" being the first schemeLen bytes. Mirrors DoParseNonSpecialUrl
// (url/third_party/mozilla/url_parse.cc:460-479 @ feb46ee8).
func parseNonSpecialURL(spec string, schemeLen int) parsed {
	p := doParseAfterNonSpecialScheme(spec[schemeLen:])
	p.scheme = some(spec[:schemeLen-1])
	return p
}

// doParseAfterNonSpecialScheme parses what follows a scheme that is not
// special: two slashes begin an authority, which ends at the next "/", "?"
// or "#" (a backslash is no slash here); one slash begins a path; with no
// slash the path is opaque. Mirrors DoParseAfterNonSpecialScheme
// (url/third_party/mozilla/url_parse.cc:374-457 @ feb46ee8).
func doParseAfterNonSpecialScheme(rest string) parsed {
	var p parsed
	if strings.HasPrefix(rest, "//") {
		rest = rest[2:]
		end := strings.IndexAny(rest, "/?#")
		if end < 0 {
			end = len(rest)
		}
		doParseAuthority(rest[:end], false, &p)
		p.setFullPath(rest[end:])
		return p
	}
	p.hasOpaquePath = !strings.HasPrefix(rest, "/")
	p.setFullPath(rest)
	return p
}

// doScheme appends the canonical form of a scheme and its ":": the letters in
// lower case. A character no scheme has is percent-encoded and makes the
// scheme invalid, as an empty scheme is. Mirrors DoScheme
// (url/url_canon_etc.cc:124-182 @ feb46ee8, :129-187 @ a9f50e52) with
// kSchemeCanonical (:99-114, :104-119).
func doScheme(out []byte, scheme component) (canonical []byte, text string, ok bool) {
	if scheme.text == "" {
		return append(out, ':'), "", false
	}
	begin := len(out)
	ok = true
	for i, r := range scheme.text {
		switch {
		case 'a' <= r && r <= 'z', 'A' <= r && r <= 'Z':
			out = append(out, byte(r|0x20))
		case i > 0 && ('0' <= r && r <= '9' || r == '+' || r == '-' || r == '.'):
			out = append(out, byte(r))
		case r == '%':
			out, ok = append(out, '%'), false
		default:
			out, ok = appendUTF8EscapedChar(out, r), false
		}
	}
	text = string(out[begin:])
	return append(out, ':'), text, ok
}

// appendUTF8EscapedChar appends the UTF-8 bytes of r, each percent-encoded.
// Mirrors AppendUtf8EscapedValue (url/url_canon_internal.h:320 @ feb46ee8
// and @ a9f50e52), which AppendUtf8EscapedChar (:372, :385) calls for the
// character it read.
func appendUTF8EscapedChar(out []byte, r rune) []byte {
	for _, b := range utf8.AppendRune(nil, r) {
		out = appendEscapedChar(out, b)
	}
	return out
}

// shouldEscapeInUserInfo reports whether c is percent-encoded in a user name
// or a password: it has no CHAR_USERINFO in kSharedCharTypeTable
// (url/url_canon_internal.h:64-171 @ feb46ee8).
func shouldEscapeInUserInfo(c byte) bool {
	return !isASCIIAlphanumeric(c) && strings.IndexByte("!$%&()*+,-._~", c) < 0
}

func isASCIIAlphanumeric(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}

// doUserInfo appends the user name and the password with their ":" and "@".
// Both empty is none of them; an empty password loses its ":". Mirrors
// DoUserInfo (url/url_canon_etc.cc:188-223 @ feb46ee8, :193-228 @ a9f50e52).
func doUserInfo(out []byte, username, password component, np *parsed) []byte {
	if username.text == "" && password.text == "" {
		return out
	}
	begin := len(out)
	out = appendStringOfType(out, username.text, shouldEscapeInUserInfo)
	np.username = some(string(out[begin:]))
	if password.text != "" {
		out = append(out, ':')
		begin = len(out)
		out = appendStringOfType(out, password.text, shouldEscapeInUserInfo)
		np.password = some(string(out[begin:]))
	}
	return append(out, '@')
}

// doPort appends a port with its ":", and nothing for no port, an empty one
// or the scheme's default. A port that is no number is copied and makes the
// URL invalid. Mirrors DoPort (url/url_canon_etc.cc:226-263 @ feb46ee8,
// :231-268 @ a9f50e52).
func doPort(out []byte, port component, defaultPort int, np *parsed) (canonical []byte, ok bool) {
	if !port.valid {
		return out, true
	}
	switch n := parsePort(port.text); n {
	case portUnspecified, defaultPort:
		return out, true
	case portInvalid:
		out = append(out, ':')
		begin := len(out)
		out = appendInvalidNarrowString(out, port.text)
		np.port = some(string(out[begin:]))
		return out, false
	default:
		text := strconv.Itoa(n)
		np.port = some(text)
		return append(append(out, ':'), text...), true
	}
}

// appendInvalidNarrowString appends text that is part of an invalid URL: its
// control characters and what is not ASCII percent-encoded. Mirrors
// AppendInvalidNarrowString (url/url_canon_internal.cc:224 at both SHAs).
func appendInvalidNarrowString(out []byte, s string) []byte {
	return appendStringOfType(out, s, isInC0ControlPercentEncodeSet)
}

// isInC0ControlPercentEncodeSet mirrors IsInC0ControlPercentEncodeSet
// (url/url_canon_internal.h:399 @ feb46ee8 and @ a9f50e52).
func isInC0ControlPercentEncodeSet(c byte) bool {
	return c < 0x20 || c > 0x7e
}

// hostCharEscape marks, in hostCharLookup, a character a host has
// percent-encoded. Mirrors kEsc (url/url_canon_host.cc:23 @ feb46ee8 and @
// a9f50e52).
const hostCharEscape = 0xff

// hostCharLookup returns what a host has for the ASCII character c: the
// character itself, in lower case; hostCharEscape for one it has
// percent-encoded; 0 for one no host has. Mirrors kHostCharLookup
// (url/url_canon_host.cc:25-40 @ feb46ee8).
func hostCharLookup(c byte) byte {
	switch {
	case 'A' <= c && c <= 'Z':
		return c | 0x20
	case 'a' <= c && c <= 'z', '0' <= c && c <= '9':
		return c
	case c == ' ', c == '*':
		return hostCharEscape
	case strings.IndexByte("!\"$&'()+,-.:;=[]_`{}~", c) >= 0:
		return c
	}
	return 0
}

// decodeEscaped reads the percent-escape s begins with. Mirrors
// DecodeEscaped (url/url_canon_internal.h:420 @ feb46ee8 and @ a9f50e52).
func decodeEscaped(s string) (value byte, ok bool) {
	if len(s) < 3 {
		return 0, false
	}
	high, okHigh := hexDigitValue(s[1])
	low, okLow := hexDigitValue(s[2])
	return high<<4 | low, okHigh && okLow
}

func hexDigitValue(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// doSimpleHost appends a host with its percent-escapes decoded and its ASCII
// characters as hostCharLookup gives them. What is not ASCII is copied, and
// reported: such a host is an international name still. ok is false for a
// character no host has and for a "%" that escapes nothing. Mirrors
// DoSimpleHost (url/url_canon_host.cc:240-292 @ feb46ee8); a space is
// allowed, kDisallowSpaceCharacterInURLHostParsing being off
// (url/url_features.cc:10-11 @ feb46ee8).
func doSimpleHost(out []byte, host string) (canonical []byte, hasNonASCII, ok bool) {
	ok = true
	for i := 0; i < len(host); i++ {
		source := host[i]
		if source == '%' {
			decoded, valid := decodeEscaped(host[i:])
			if !valid {
				out, ok = appendEscapedChar(out, '%'), false
				continue
			}
			source = decoded
			i += 2
		}
		if source >= utf8.RuneSelf {
			out, hasNonASCII = append(out, source), true
			continue
		}
		switch replacement := hostCharLookup(source); replacement {
		case 0:
			out, ok = appendEscapedChar(out, source), false
		case hostCharEscape:
			out = appendEscapedChar(out, source)
		default:
			out = append(out, replacement)
		}
	}
	return out, hasNonASCII, ok
}

// idnProfile is UTS 46 processing as IDNToASCII asks ICU for it
// (url/url_idna_icu.cc:85 @ feb46ee8, with the options of CreateIDNA,
// :47-62): not transitional, with the Bidi and the joiner rules
// (kUseIDNAContextJRules is on, url/url_features.cc:23 @ feb46ee8), STD3
// rules off, and neither CheckHyphens (the three hyphen errors are masked,
// :108-110) nor VerifyDnsLength (:113-115).
var idnProfile = idna.New(
	idna.MapForLookup(),
	idna.Transitional(false),
	idna.BidiRule(),
	idna.CheckJoiners(true),
	idna.CheckHyphens(false),
	idna.StrictDomainName(false),
)

// idnMapping is the mapping of UTS 46 without the validation of labels: what
// ICU's UTS46::processLabel is given, and, for one label, what it decodes
// from Punycode.
var idnMapping = idna.New(
	idna.MapForLookup(),
	idna.Transitional(false),
	idna.ValidateLabels(false),
	idna.StrictDomainName(false),
)

// idnToASCII returns the ASCII form of host, which is not ASCII, and false
// for a host that has none. Mirrors IDNToASCII (url/url_idna_icu.cc:85 @
// feb46ee8): a host that maps to nothing fails (:128), and a label that
// starts with "xn--" must be valid Punycode, for which hasInvalidACELabel
// holds the rules of ICU that golang.org/x/net/idna does not have.
func idnToASCII(host string) (string, bool) {
	ascii, err := idnProfile.ToASCII(host)
	if err != nil || ascii == "" || hasInvalidACELabel(host) {
		return "", false
	}
	return ascii, true
}

// acePrefix begins a label that is Punycode.
const acePrefix = "xn--"

// hyphenSources are the runes UTS 46 maps to a hyphen: "-", U+FE63 SMALL
// HYPHEN-MINUS and U+FF0D FULLWIDTH HYPHEN-MINUS.
const hyphenSources = "-\ufe63\uff0d"

// hasInvalidACELabel reports whether a label of host that begins with "xn--"
// once host is mapped is one ICU calls an invalid ACE label where
// golang.org/x/net/idna decodes it: "xn--" alone, and one that ends with a
// hyphen ("xn--ss-"), which are other spellings of ASCII labels; and one
// whose decoded text begins with "xn--" again. Mirrors UTS46::processLabel
// (third_party/icu/source/common/uts46.cpp:716-718 and :764-766 @
// chromium/deps/icu d3c612f4414600bd06a68db89944df130b5bc248, the revision
// of Chrome 159, DEPS:2443-2444 @ feb46ee8; the same file @
// d578f2e8b7bd5938e21cfb6bf15c079e0aa5b738, the pin's, DEPS:2320-2321 @
// a9f50e52). "xn---" is not among them (:714-715): its Punycode does not decode,
// in ICU or here.
//
// The mapping is made a rune at a time, since idna maps and decodes in one
// step: what it misses, the normalization of a sequence, makes no "xn--" and
// no final hyphen.
func hasInvalidACELabel(host string) bool {
	// No label is "xn--" without a hyphen, and a hyphen is mapped from
	// itself and from these two alone.
	if !strings.ContainsAny(host, hyphenSources) {
		return false
	}
	var mapped strings.Builder
	for _, r := range host {
		if r < utf8.RuneSelf {
			mapped.WriteRune(r)
			continue
		}
		// A rune the mapping disallows fails idnProfile.
		s, _ := idnMapping.ToUnicode(string(r))
		mapped.WriteString(s)
	}
	for _, label := range strings.Split(mapped.String(), ".") {
		if !strings.HasPrefix(label, acePrefix) {
			continue
		}
		if len(label) == len(acePrefix) || (len(label) > len(acePrefix)+1 && strings.HasSuffix(label, "-")) {
			return true
		}
		// A label that does not decode fails idnProfile.
		if decoded, _ := idnMapping.ToUnicode(label); strings.HasPrefix(decoded, acePrefix) {
			return true
		}
	}
	return false
}

// doHostSubstring appends the canonical form of a special URL's host that is
// no IP address: doSimpleHost's, after UTS 46 for a host that is not ASCII
// once its escapes are decoded. Mirrors DoHostSubstring
// (url/url_canon_host.cc:447-460 @ feb46ee8) with DoComplexHost (:347-409)
// and DoIdnHost (:295-342).
func doHostSubstring(out []byte, host string) (canonical []byte, ok bool) {
	begin := len(out)
	out, hasNonASCII, ok := doSimpleHost(out, host)
	if !hasNonASCII {
		return out, ok
	}
	unescaped := string(out[begin:])
	out = out[:begin]
	if !utf8.ValidString(unescaped) {
		return appendInvalidNarrowString(out, unescaped), false
	}
	ascii, idnOK := idnToASCII(unescaped)
	if !idnOK {
		return appendInvalidNarrowString(out, unescaped), false
	}
	out, hasNonASCII, asciiOK := doSimpleHost(out, ascii)
	if hasNonASCII {
		return appendInvalidNarrowString(out[:begin], ascii), false
	}
	return out, ok && asciiOK
}

// isForbiddenHostCodePoint mirrors IsForbiddenHostCodePoint with
// kHostCharacterTable (url/url_canon_host.cc:50-184 @ feb46ee8).
func isForbiddenHostCodePoint(c byte) bool {
	switch c {
	case 0, '\t', '\n', '\r', ' ', '#', '/', ':', '<', '>', '?', '@', '[', '\\', ']', '^', '|':
		return true
	}
	return false
}

// doOpaqueHost appends the host of a URL that is not special: as written,
// with the C0 control percent-encode set encoded. A forbidden host code
// point other than those of an IPv6 literal makes it invalid. Mirrors
// DoOpaqueHost (url/url_canon_host.cc:462-500 @ feb46ee8).
func doOpaqueHost(out []byte, host string) (canonical []byte, ok bool) {
	for i := 0; i < len(host); i++ {
		if c := host[i]; c != '[' && c != ']' && c != ':' && isForbiddenHostCodePoint(c) {
			return out, false
		}
	}
	return appendStringOfType(out, host, isInC0ControlPercentEncodeSet), true
}

// canonMode says which kind of URL a host or a path belongs to. Mirrors
// CanonMode (url/url_canon.h:38 @ feb46ee8 and @ a9f50e52).
type canonMode int

const (
	canonSpecialURL canonMode = iota
	canonFileURL
	canonNonSpecialURL
)

// doHost appends the canonical form of a host and returns it. An absent or
// empty host is valid here (a standard URL refuses it itself). A special
// URL's host that reads as an IPv4 address, and any URL's that is an IPv6
// literal, is written as that address; one that is a broken address is
// invalid. Mirrors DoHost (url/url_canon_host.cc:502-567 @ feb46ee8).
func doHost(out []byte, host component, mode canonMode) (canonical []byte, text component, ok bool) {
	if host.text == "" {
		return out, component{valid: host.valid}, true
	}
	begin := len(out)
	if mode == canonNonSpecialURL {
		out, ok = doOpaqueHost(out, host.text)
	} else {
		out, ok = doHostSubstring(out, host.text)
	}
	if ok {
		written := string(out[begin:])
		family := familyNeutral
		var address string
		if mode != canonNonSpecialURL {
			address, family = doCanonicalizeIPv4Address(written)
		}
		if family == familyNeutral {
			address, family = doCanonicalizeIPv6Address(written)
		}
		switch family {
		case familyIPv4, familyIPv6:
			out = append(out[:begin], address...)
		case familyBroken:
			ok = false
		}
	}
	return out, some(string(out[begin:])), ok
}

// hostFamily mirrors CanonHostInfo::Family (url/url_canon.h:387 @ feb46ee8
// and @ a9f50e52).
type hostFamily int

const (
	// familyNeutral: a name, no IP address.
	familyNeutral hostFamily = iota
	// familyBroken: almost an IP address, which no name may be.
	familyBroken
	familyIPv4
	familyIPv6
)

// ipv4ComponentToNumber reads one number of an IPv4 address: decimal, octal
// after "0", hexadecimal after "0x". Mirrors IPv4ComponentToNumber
// (url/url_canon_ip.h:47-132 @ feb46ee8).
func ipv4ComponentToNumber(s string) (uint32, hostFamily) {
	if s == "" {
		return 0, familyNeutral
	}
	base, prefix := 10, 0
	if s[0] == '0' && len(s) > 1 {
		if s[1] == 'x' || s[1] == 'X' {
			base, prefix = 16, 2
		} else {
			base, prefix = 8, 1
		}
	}
	digits := strings.TrimLeft(s[prefix:], "0")
	mayBeBrokenOctal := false
	for i := 0; i < len(digits); i++ {
		c := digits[i]
		isDecimal := '0' <= c && c <= '9'
		var inBase bool
		switch base {
		case 16:
			_, inBase = hexDigitValue(c)
		case 8:
			inBase = '0' <= c && c <= '7'
		default:
			inBase = isDecimal
		}
		switch {
		case inBase:
		case isDecimal:
			mayBeBrokenOctal = true
		default:
			return 0, familyNeutral
		}
	}
	if mayBeBrokenOctal {
		return 0, familyBroken
	}
	if digits == "" {
		return 0, familyIPv4
	}
	// More than 16 digits overflow 32 bits in any base.
	const maxComponentLen = 16
	if len(digits) > maxComponentLen {
		return 0, familyBroken
	}
	n, err := strconv.ParseUint(digits, base, 64)
	if err != nil || n > 0xffffffff {
		return 0, familyBroken
	}
	return uint32(n), familyIPv4
}

// doIPv4AddressToNumber reads a host as an IPv4 address of one to four
// numbers, the last filling the bytes the others leave. It returns the four
// bytes and how many numbers the host had. Mirrors DoIPv4AddressToNumber
// (url/url_canon_ip.h:136-233 @ feb46ee8).
func doIPv4AddressToNumber(host string) (address [4]byte, numComponents int, family hostFamily) {
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return address, 0, familyNeutral
	}
	parts := strings.Split(host, ".")
	// The numbers are read from the last one: a last part that is no number
	// makes the host a name, whatever is before it.
	var values []uint32
	for i := len(parts) - 1; i >= 0; i-- {
		value, f := ipv4ComponentToNumber(parts[i])
		if f == familyNeutral && len(values) == 0 {
			return address, 0, familyNeutral
		}
		if f != familyIPv4 || len(values) == 4 {
			return address, 0, familyBroken
		}
		values = append(values, value)
	}
	slices.Reverse(values)
	n := len(values)
	for i, value := range values[:n-1] {
		if value > 0xff {
			return address, 0, familyBroken
		}
		address[i] = byte(value)
	}
	last := values[n-1]
	for i := 3; i >= n-1; i-- {
		address[i] = byte(last)
		last >>= 8
	}
	if last != 0 {
		return address, 0, familyBroken
	}
	return address, n, familyIPv4
}

// doCanonicalizeIPv4Address returns host as a dotted IPv4 address when it
// reads as one. Mirrors DoCanonicalizeIPv4Address (url/url_canon_ip.cc:24-45
// @ feb46ee8) with AppendIPv4Address (:122-132).
func doCanonicalizeIPv4Address(host string) (string, hostFamily) {
	address, _, family := doIPv4AddressToNumber(host)
	if family != familyIPv4 {
		return "", family
	}
	var out []byte
	for i, b := range address {
		if i > 0 {
			out = append(out, '.')
		}
		out = strconv.AppendUint(out, uint64(b), 10)
	}
	return string(out), familyIPv4
}

// doIPv6AddressToNumber reads a bracketed IPv6 literal. Mirrors
// DoIPv6AddressToNumber (url/url_canon_ip.h:457-532 @ feb46ee8) with
// DoParseIPv6 (:300-395) and CheckIPv6ComponentsSize (:403-430).
func doIPv6AddressToNumber(host string) (address [16]byte, ok bool) {
	if len(host) < 2 || host[0] != '[' || host[len(host)-1] != ']' {
		return address, false
	}
	host = host[1 : len(host)-1]
	if host == "" {
		return address, false
	}
	var hexComponents []string
	indexOfContraction := -1
	ipv4Component := ""
	hasIPv4 := false
	begin := 0
	for i := 0; ; i++ {
		isColon := i < len(host) && host[i] == ':'
		isContraction := isColon && i < len(host)-1 && host[i+1] == ':'
		if isColon || i == len(host) {
			componentLen := i - begin
			if componentLen > 4 {
				return address, false
			}
			// An empty component is a contraction's: at the start, or at the
			// end right after "::".
			if componentLen == 0 && !(isContraction && i == 0) &&
				!(i == len(host) && indexOfContraction == len(hexComponents)) {
				return address, false
			}
			if componentLen > 0 {
				if len(hexComponents) >= 8 {
					return address, false
				}
				hexComponents = append(hexComponents, host[begin:i])
			}
		}
		if i == len(host) {
			break
		}
		if isContraction {
			if indexOfContraction != -1 {
				return address, false
			}
			indexOfContraction = len(hexComponents)
			i++
		}
		if isColon {
			begin = i + 1
			continue
		}
		c := host[i]
		if _, isHex := hexDigitValue(c); isHex {
			continue
		}
		// Not hexadecimal: the rest is an IPv4 address, or nothing valid.
		if c != '.' && c != 'x' && c != 'X' {
			return address, false
		}
		ipv4Component, hasIPv4 = host[begin:], true
		break
	}

	bytesWithoutContraction := len(hexComponents) * 2
	if hasIPv4 {
		bytesWithoutContraction += 4
	}
	bytesOfContraction := 0
	if indexOfContraction != -1 {
		bytesOfContraction = max(16-bytesWithoutContraction, 2)
	}
	if bytesWithoutContraction+bytesOfContraction != 16 {
		return address, false
	}

	cur := 0
	for i := 0; i <= len(hexComponents); i++ {
		if i == indexOfContraction {
			cur += bytesOfContraction
		}
		if i < len(hexComponents) {
			n, _ := strconv.ParseUint(hexComponents[i], 16, 16)
			address[cur], address[cur+1] = byte(n>>8), byte(n)
			cur += 2
		}
	}
	if hasIPv4 {
		v4, numComponents, family := doIPv4AddressToNumber(ipv4Component)
		if family != familyIPv4 || numComponents != 4 || strings.HasSuffix(ipv4Component, ".") {
			return address, false
		}
		copy(address[cur:], v4[:])
	}
	return address, true
}

// doCanonicalizeIPv6Address returns host as a canonical IPv6 literal when it
// is one. A host that is none but has a bracket or a colon is broken.
// Mirrors DoCanonicalizeIPv6Address (url/url_canon_ip.cc:84-114 @ feb46ee8,
// :80-110 @ a9f50e52) with AppendIPv6Address (:134-168, :130-164) and
// ChooseIPv6ContractionRange (:50-79, :46-75).
func doCanonicalizeIPv6Address(host string) (string, hostFamily) {
	address, ok := doIPv6AddressToNumber(host)
	if !ok {
		if strings.ContainsAny(host, "[]:") {
			return "", familyBroken
		}
		return "", familyNeutral
	}
	// The longest run of zero groups, of two groups at least, is contracted.
	contractionBegin, contractionLen := -1, 0
	for i := 0; i < 16; {
		j := i
		for j < 16 && address[j] == 0 && address[j+1] == 0 {
			j += 2
		}
		if j-i > 2 && j-i > contractionLen {
			contractionBegin, contractionLen = i, j-i
		}
		i = max(j, i+2)
	}
	out := []byte{'['}
	for i := 0; i <= 14; {
		if i == contractionBegin {
			if i == 0 {
				out = append(out, ':')
			}
			out = append(out, ':')
			i += contractionLen
			continue
		}
		out = strconv.AppendUint(out, uint64(address[i])<<8|uint64(address[i+1]), 16)
		i += 2
		if i < 16 {
			out = append(out, ':')
		}
	}
	return string(append(out, ']')), familyIPv6
}

// canonicalizeQueryAndRef appends the query and the fragment with their
// delimiters, and sets them in np. Mirrors CanonicalizeQuery
// (url/url_canon_query.cc:102-119 @ feb46ee8) and CanonicalizeRef
// (url/url_canon_etc.cc:302-330 @ feb46ee8, :307-335 @ a9f50e52).
func canonicalizeQueryAndRef(out []byte, query, ref component, np *parsed) []byte {
	if query.valid {
		out = append(out, '?')
		begin := len(out)
		out = appendStringOfType(out, query.text, shouldEscapeInQuery)
		np.query = some(string(out[begin:]))
	}
	if ref.valid {
		out = append(out, '#')
		begin := len(out)
		out = appendStringOfType(out, ref.text, shouldEscapeInFragment)
		np.ref = some(string(out[begin:]))
	}
	return out
}

// doCanonicalizeStandardURL canonicalizes the parts of a URL with a special
// scheme other than file:. Such a URL has a host. Mirrors
// DoCanonicalizeStandardUrl (url/url_canon_stdurl.cc:19-113 @ feb46ee8) for
// SCHEME_WITH_HOST_PORT_AND_USER_INFORMATION, the type of each such scheme
// (url/url_util.cc:50-64 @ feb46ee8).
func doCanonicalizeStandardURL(source parsed) (string, parsed, bool) {
	var np parsed
	out, scheme, ok := doScheme(nil, source.scheme)
	np.scheme = some(scheme)

	haveAuthority := source.username.valid || source.password.valid ||
		source.host.isNonempty() || source.port.valid
	if haveAuthority {
		out = append(out, '/', '/')
		out = doUserInfo(out, source.username, source.password, &np)
		var hostOK, portOK bool
		out, np.host, hostOK = doHost(out, source.host, canonSpecialURL)
		out, portOK = doPort(out, source.port, DefaultPortForScheme(scheme), &np)
		ok = ok && hostOK && portOK && source.host.text != ""
	} else {
		ok = false
	}

	switch {
	case source.path.valid:
		begin := len(out)
		out = doPath(out, source.path.text, canonSpecialURL)
		np.path = some(string(out[begin:]))
	case haveAuthority || source.query.valid || source.ref.valid:
		out = append(out, '/')
		np.path = some("/")
	}
	out = canonicalizeQueryAndRef(out, source.query, source.ref, &np)
	return string(out), np, ok
}

// doCanonicalizeFileURL canonicalizes the parts of a file: URL, which has no
// user, password or port. Mirrors DoCanonicalizeFileUrl
// (url/url_canon_fileurl.cc:125-172 @ feb46ee8) with DoFileCanonicalizePath
// (:89-122), the lines that are not Windows'.
func doCanonicalizeFileURL(source parsed) (string, parsed, bool) {
	np := parsed{scheme: some("file")}
	var ok bool
	out := []byte("file://")
	out, np.host, ok = doHost(out, source.host, canonFileURL)
	begin := len(out)
	out = doPath(out, source.path.text, canonFileURL)
	np.path = some(string(out[begin:]))
	out = canonicalizeQueryAndRef(out, source.query, source.ref, &np)
	return string(out), np, ok
}

// insertSlashDot puts "/." before the path of a URL without a host, which
// begins at pathBegin of out, when it begins with two slashes and would read
// as a host: "git:/.//a". It returns where the path now begins, since "/."
// is no part of it. Chromium writes it in DoCanonicalizeNonSpecialUrl
// (url/url_canon_non_special_url.cc:132-160 @ feb46ee8) and in
// DoResolveRelativePath (url/url_canon_relative.cc:418-432 @ feb46ee8),
// both the same at a9f50e52.
func insertSlashDot(out []byte, pathBegin int) ([]byte, int) {
	if !bytes.HasPrefix(out[pathBegin:], []byte("//")) {
		return out, pathBegin
	}
	return slices.Insert(out, pathBegin, '/', '.'), pathBegin + 2
}

// doCanonicalizeNonSpecialURL canonicalizes the parts of a hierarchical URL
// whose scheme is not special: its host is opaque, and may be empty; it has
// no default port; a path without a host that would begin with two slashes
// has "/." in front. Mirrors DoCanonicalizeNonSpecialUrl
// (url/url_canon_non_special_url.cc:15-179 @ feb46ee8).
func doCanonicalizeNonSpecialURL(source parsed) (string, parsed, bool) {
	var np parsed
	out, scheme, ok := doScheme(nil, source.scheme)
	np.scheme = some(scheme)

	if source.username.valid || source.password.valid || source.host.valid || source.port.valid {
		out = append(out, '/', '/')
		if source.host.isNonempty() {
			out = doUserInfo(out, source.username, source.password, &np)
		}
		if source.host.valid {
			var hostOK bool
			out, np.host, hostOK = doHost(out, source.host, canonNonSpecialURL)
			ok = ok && hostOK
		} else {
			ok = false
		}
		if source.host.isNonempty() {
			var portOK bool
			out, portOK = doPort(out, source.port, portUnspecified, &np)
			ok = ok && portOK
		}
	}

	if source.path.valid {
		begin := len(out)
		if !source.host.valid && source.path.text == "" {
			out = append(out, '/')
		} else {
			out = doPath(out, source.path.text, canonNonSpecialURL)
			if !source.host.valid {
				out, begin = insertSlashDot(out, begin)
			}
		}
		np.path = some(string(out[begin:]))
	}
	out = canonicalizeQueryAndRef(out, source.query, source.ref, &np)
	return string(out), np, ok
}

// doCanonicalizePathURL canonicalizes the parts of a URL with an opaque
// path, which is copied with the C0 control percent-encode set encoded.
// Mirrors DoCanonicalizePathUrl (url/url_canon_pathurl.cc:53-81 @ feb46ee8)
// with DoCanonicalizePathComponent (:20-50).
func doCanonicalizePathURL(source parsed) (string, parsed, bool) {
	np := parsed{hasOpaquePath: true}
	out, scheme, ok := doScheme(nil, source.scheme)
	np.scheme = some(scheme)
	if source.path.valid {
		begin := len(out)
		out = appendStringOfType(out, source.path.text, isInC0ControlPercentEncodeSet)
		np.path = some(string(out[begin:]))
	}
	out = canonicalizeQueryAndRef(out, source.query, source.ref, &np)
	return string(out), np, ok
}

// canonicalizeParsed canonicalizes the parts of a URL by the canonicalizer of
// its scheme. Mirrors the choice DoCanonicalize (url/url_util.cc:289-316 @
// feb46ee8) and DoReplaceComponents (:470-488) both make;
// CanonicalizeNonSpecialUrl sends an opaque path to the path canonicalizer
// (url/url_canon_non_special_url.cc:183-196 @ feb46ee8).
func canonicalizeParsed(source parsed) (string, parsed, bool) {
	scheme := strings.ToLower(source.scheme.text) + ":"
	switch {
	case scheme == "file:":
		return doCanonicalizeFileURL(source)
	case isStandardScheme(scheme):
		return doCanonicalizeStandardURL(source)
	case source.hasOpaquePath:
		return doCanonicalizePathURL(source)
	}
	return doCanonicalizeNonSpecialURL(source)
}

// doCanonicalize canonicalizes a URL as it was written, tabs and new lines
// removed already when the caller removes them. A text without a scheme is
// no URL: the result is empty and invalid. Mirrors DoCanonicalize
// (url/url_util.cc:245-318 @ feb46ee8).
func doCanonicalize(spec string) (string, parsed, bool) {
	spec = trimURL(spec)
	schemeLen := extractSchemeLength(spec)
	if schemeLen == 0 {
		return "", parsed{}, false
	}
	var source parsed
	switch scheme := strings.ToLower(spec[:schemeLen]); {
	case scheme == "file:":
		source = parseFileURL(spec, schemeLen)
	case isStandardScheme(scheme):
		source = parseStandardURL(spec, schemeLen)
	default:
		source = parseNonSpecialURL(spec, schemeLen)
	}
	return canonicalizeParsed(source)
}

// extractSchemeLength returns the length of what is before the first ":" of
// spec with that ":", whatever its characters (doScheme judges them), and 0
// when a "/", "?" or "#" comes first or there is no ":". Mirrors
// DoExtractScheme (url/third_party/mozilla/url_parse.cc:282-300 @ feb46ee8).
func extractSchemeLength(spec string) int {
	for i := 0; i < len(spec); i++ {
		switch spec[i] {
		case ':':
			return i + 1
		case '/', '?', '#':
			return 0
		}
	}
	return 0
}
