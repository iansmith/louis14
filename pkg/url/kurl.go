package url

import (
	"strconv"
	"strings"
)

// KURL is a URL in canonical form with its parts, or what is left of a text
// that is no URL. Mirrors Blink's KURL
// (third_party/blink/renderer/platform/weborigin/kurl.h:66 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :67 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). kurl.cc is the same file at
// both, so a line of it given below with one SHA holds at the other; a line
// of kurl.h is given for both.
//
// A part of a URL that is not valid reads as empty, whatever was parsed of
// it (KURL::ComponentStringView, kurl.cc:1012-1014 @ feb46ee8): component is
// what each getter reads its part through.
//
// The zero KURL is Blink's null URL. Not ported: the inner URL of a
// filesystem: one, a query's character encoding (every query is UTF-8), and
// the members script's URL classes do not use.
type KURL struct {
	// spec is the canonical text: string_.
	spec    string
	isValid bool
	parsed  parsed
}

// NewKURL returns the URL a text that is an absolute URL gives. Mirrors
// KURL::KURL(const StringView&) (kurl.cc:240 @ feb46ee8).
func NewKURL(url string) KURL {
	return NewKURLWithBase(KURL{}, url)
}

// NewKURLWithBase resolves relative against base. Mirrors KURL::KURL(const
// KURL&, const StringView&) (kurl.cc:262 @ feb46ee8) with KURL::Init
// (:893-943) and url::ResolveRelative (DoResolveRelative,
// url/url_util.cc:321-389 @ feb46ee8): the tabs and new lines of relative are
// removed; what has a scheme of its own, other than base's with fewer than
// two slashes after it, is canonicalized alone; anything else is resolved
// against base, which is not possible when base has an opaque path and no
// slash after its scheme, a bare fragment aside.
//
// A base with a special scheme is canonical with a path, so the resolver of
// written bases (doResolveRelativeURL) gives Chromium's text, and its parts
// are read off that. A base whose scheme is not special is resolved on its
// parts (resolveRelativeURL), as Chromium does: the parts of the result are
// the base's with some replaced, which is not always what its text reads as.
func NewKURLWithBase(base KURL, relative string) KURL {
	relative = doRemoveURLWhitespace(relative)
	scheme := base.parsed.scheme.text
	special := isStandardScheme(scheme + ":")
	// base_is_authority_based and base_is_hierarchical count the slashes
	// and backslashes after the scheme; is_hierarchical_base is the parsed
	// base's (url/url_util.cc:334-345 @ feb46ee8). A base without a scheme
	// has nothing relative to it.
	var b baseURL
	numSlashes := 0
	switch {
	case scheme == "":
	case special:
		b = splitBase(base.spec)
	default:
		numSlashes = countConsecutiveSlashesOrBackslashes(base.spec[len(scheme)+1:])
		b = baseURL{scheme: scheme + ":", hierarchical: numSlashes > 0 || !base.parsed.hasOpaquePath}
	}
	component, isRelative, ok := doIsRelativeURL(b, trimURL(relative))
	switch {
	case !ok:
		return KURL{}
	case !isRelative:
		return newCanonicalKURL(doCanonicalize(relative))
	case special:
		// The resolver canonicalizes the path, the query and the fragment;
		// the authority of a reference that has one is canonicalized here,
		// with the parts read off the result.
		return newCanonicalKURL(doCanonicalize(doResolveRelativeURL(b, component)))
	case numSlashes > 1 && base.parsed.hasOpaquePath:
		// An opaque path that begins with two backslashes: base is read as
		// a standard URL for the time of the resolution, to keep what it
		// has for an authority, and the result is parsed anew. Without a
		// host there the reference is canonicalized alone (:360-374,
		// :386-388).
		authorityBased := parseStandardURL(base.spec, len(scheme)+1)
		if !authorityBased.host.isNonempty() {
			return newCanonicalKURL(doCanonicalize(relative))
		}
		temporary, _, didResolveSucceed := resolveRelativeURL(base.spec, authorityBased, component)
		spec, np, _ := doCanonicalize(temporary)
		return newCanonicalKURL(spec, np, didResolveSucceed)
	}
	return newCanonicalKURL(resolveRelativeURL(base.spec, base.parsed, component))
}

func newCanonicalKURL(spec string, p parsed, ok bool) KURL {
	return KURL{spec: spec, isValid: ok, parsed: p}
}

// component returns the text of one part, empty when the URL is not valid.
// Mirrors KURL::ComponentStringView (kurl.cc:1012-1014 @ feb46ee8).
func (u KURL) component(c component) string {
	if !u.isValid {
		return ""
	}
	return c.text
}

// IsNull mirrors KURL::IsNull (kurl.cc:316 @ feb46ee8) for the zero KURL; a
// text that gave nothing is null here too, where Blink's is empty.
func (u KURL) IsNull() bool { return u.spec == "" && !u.isValid }

// IsValid mirrors KURL::IsValid (kurl.cc:324 @ feb46ee8).
func (u KURL) IsValid() bool { return u.isValid }

// GetString returns the canonical text. Mirrors KURL::GetString (kurl.h:160
// @ feb46ee8, :161 @ a9f50e52).
func (u KURL) GetString() string { return u.spec }

// Protocol returns the scheme, without its ":": protocol_, which is empty for
// a URL that is not valid. Mirrors KURL::Protocol (kurl.cc:374 @ feb46ee8)
// with KURL::InitProtocolMetadata (:959-978).
func (u KURL) Protocol() string { return u.component(u.parsed.scheme) }

// ProtocolIs mirrors KURL::ProtocolIs (kurl.cc:995 @ feb46ee8).
func (u KURL) ProtocolIs(protocol string) bool { return u.Protocol() == protocol }

// ProtocolIs reports whether the text url, which need be no valid URL, has
// the scheme protocol, given in lower case. Mirrors the function ProtocolIs
// (platform/weborigin/kurl.cc:880 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) over DoFindAndCompareScheme
// (url/url_util.cc:223 at both): the scheme is what is before the first
// ":" of the text without its tabs and new lines and the spaces and control
// characters in front (extractSchemeLength). It reads no more of url than
// its scheme, where a KURL is the canonical form of all of it: the question
// to ask of a data: URL, which may hold megabytes.
func ProtocolIs(url, protocol string) bool {
	i := 0
	for i < len(url) && url[i] <= ' ' {
		i++
	}
	matched := 0
	for ; i < len(url); i++ {
		switch c := url[i]; {
		case c == '\t' || c == '\n' || c == '\r':
		case c == ':':
			return matched == len(protocol)
		case matched < len(protocol) && (c == protocol[matched] || 'A' <= c && c <= 'Z' && c+('a'-'A') == protocol[matched]):
			matched++
		default:
			return false
		}
	}
	return false
}

// Host mirrors KURL::Host (kurl.cc:379 @ feb46ee8).
func (u KURL) Host() string { return u.component(u.parsed.host) }

// HasPort mirrors KURL::HasPort (kurl.cc:328 @ feb46ee8).
func (u KURL) HasPort() bool { return u.parsed.port.valid }

// Port returns the port, and 0 for none: a default port is none. Mirrors
// KURL::Port (kurl.cc:383 @ feb46ee8).
func (u KURL) Port() uint16 {
	if !u.isValid || u.parsed.port.text == "" {
		return 0
	}
	return uint16(parsePort(u.parsed.port.text))
}

// User mirrors KURL::User (kurl.cc:404 @ feb46ee8).
func (u KURL) User() string { return u.component(u.parsed.username) }

// Pass mirrors KURL::Pass (kurl.cc:396 @ feb46ee8).
func (u KURL) Pass() string { return u.component(u.parsed.password) }

// GetPath mirrors KURL::GetPath (kurl.cc:457 @ feb46ee8).
func (u KURL) GetPath() string { return u.component(u.parsed.path) }

// QueryWithLeadingQuestionMark returns the query with its "?", and "" for
// none or an empty one. Mirrors KURL::QueryWithLeadingQuestionMark
// (kurl.cc:446 @ feb46ee8).
func (u KURL) QueryWithLeadingQuestionMark() string {
	return withLeading('?', u.component(u.parsed.query))
}

// HasFragmentIdentifier mirrors KURL::HasFragmentIdentifier (kurl.cc:431 @
// feb46ee8).
func (u KURL) HasFragmentIdentifier() bool { return u.parsed.ref.valid }

// FragmentIdentifier returns the fragment without its "#". Mirrors
// KURL::FragmentIdentifier (kurl.cc:411 @ feb46ee8).
func (u KURL) FragmentIdentifier() string { return u.component(u.parsed.ref) }

// FragmentIdentifierWithLeadingNumberSign returns the fragment with its "#",
// and "" for none or an empty one. Mirrors
// KURL::FragmentIdentifierWithLeadingNumberSign (kurl.cc:421 @ feb46ee8).
func (u KURL) FragmentIdentifierWithLeadingNumberSign() string {
	return withLeading('#', u.component(u.parsed.ref))
}

func withLeading(delimiter byte, text string) string {
	if text == "" {
		return ""
	}
	return string(delimiter) + text
}

// IncludesCredentials mirrors KURL::IncludesCredentials (kurl.h:283 @
// feb46ee8, :284 @ a9f50e52).
func (u KURL) IncludesCredentials() bool { return u.User() != "" || u.Pass() != "" }

// IsStandard reports whether the scheme is special. Mirrors KURL::IsStandard
// (kurl.cc:816 @ feb46ee8).
func (u KURL) IsStandard() bool {
	return u.parsed.scheme.text != "" && isStandardScheme(u.parsed.scheme.text+":")
}

// IsHierarchical mirrors KURL::IsHierarchical (kurl.cc:812 @ feb46ee8).
func (u KURL) IsHierarchical() bool {
	return u.IsStandard() || (u.isValid && !u.parsed.hasOpaquePath)
}

// CanSetHostOrPort mirrors KURL::CanSetHostOrPort (kurl.cc:800 @ feb46ee8).
func (u KURL) CanSetHostOrPort() bool { return u.IsHierarchical() }

// CanSetPathname mirrors KURL::CanSetPathname (kurl.cc:804 @ feb46ee8).
func (u KURL) CanSetPathname() bool { return u.IsHierarchical() }

// CanRemoveHost mirrors KURL::CanRemoveHost (kurl.cc:808 @ feb46ee8).
func (u KURL) CanRemoveHost() bool {
	return u.IsHierarchical() && !u.IncludesCredentials() && !u.HasPort()
}

// replaceComponents canonicalizes the URL anew from source, its own parts
// with some replaced, and keeps the result; with preserveValidity only when
// that is a valid URL. Mirrors KURL::ReplaceComponents (kurl.cc:1034-1054 @
// feb46ee8) with url::ReplaceComponents for parts other than the scheme
// (DoReplaceComponents, url/url_util.cc:470-488 @ feb46ee8).
func (u *KURL) replaceComponents(source parsed, preserveValidity bool) {
	spec, np, ok := canonicalizeParsed(source)
	if ok || !preserveValidity {
		*u = newCanonicalKURL(spec, np, ok)
	}
}

// SetProtocol sets the scheme to what protocol has before its first ":", and
// reports whether that is a scheme. It changes nothing where the URL would
// stop or begin to be special, or would be a file: URL with credentials or a
// port, or a special one without a host. Mirrors KURL::SetProtocol
// (kurl.cc:477-547 @ feb46ee8); the URL with the new scheme is canonicalized
// whole, as DoReplaceComponents does (url/url_util.cc:398-437 @ feb46ee8).
func (u *KURL) SetProtocol(protocol string) bool {
	newProtocol, _, _ := strings.Cut(protocol, ":")
	_, canon, ok := doScheme(nil, some(newProtocol))
	if !ok || canon == "" {
		return false
	}
	if isStandardScheme(u.Protocol() + ":") {
		if !isStandardScheme(canon + ":") {
			return true
		}
		const file = "file"
		newIsFile, oldIsFile := canon == file, u.ProtocolIs(file)
		if newIsFile && !oldIsFile && (u.HasPort() || u.parsed.username.isNonempty() || u.parsed.password.isNonempty()) {
			return true
		}
		if !newIsFile && oldIsFile && u.parsed.host.text == "" {
			return true
		}
	}
	afterColon := ""
	if n := len(u.parsed.scheme.text) + 1; len(u.spec) > n {
		afterColon = u.spec[n:]
	}
	_, recanonicalized, _ := doCanonicalize(doRemoveURLWhitespace(canon + ":" + afterColon))
	u.replaceComponents(recanonicalized, false)
	return true
}

// parsePortFromString returns the digits value begins with, without the
// zeros in front but for one. Mirrors ParsePortFromString (kurl.cc:551-569 @
// feb46ee8).
func parsePortFromString(value string) string {
	digits := 0
	for digits < len(value) && '0' <= value[digits] && value[digits] <= '9' {
		digits++
	}
	zeros := 0
	for zeros < digits && value[zeros] == '0' {
		zeros++
	}
	if zeros == digits && zeros > 0 {
		zeros--
	}
	return value[zeros:digits]
}

// findHostPart returns host up to what ends a host: a "/", "?" or "#", and a
// backslash in a special URL. Mirrors FindHostPart (kurl.cc:581 @ feb46ee8).
func findHostPart(host string, isSpecial bool) string {
	terminators := "/?#"
	if isSpecial {
		terminators = `/?#\`
	}
	if end := strings.IndexAny(host, terminators); end >= 0 {
		return host[:end]
	}
	return host
}

// SetHost mirrors KURL::SetHost (kurl.cc:588 @ feb46ee8).
func (u *KURL) SetHost(input string) {
	source := u.parsed
	source.host = some(findHostPart(doRemoveURLWhitespace(input), u.IsStandard()))
	u.replaceComponents(source, false)
}

// SetHostAndPort sets the host, and the port when input has one after the
// host that leaves the URL valid. Mirrors KURL::SetHostAndPort
// (kurl.cc:597-648 @ feb46ee8).
func (u *KURL) SetHostAndPort(input string) {
	hostAndPort := findHostPart(doRemoveURLWhitespace(input), u.IsStandard())
	ipv6Terminator := strings.LastIndexByte(hostAndPort, ']')
	if ipv6Terminator < 0 {
		ipv6Terminator = 0
		if strings.HasPrefix(hostAndPort, "[") {
			ipv6Terminator = len(hostAndPort)
		}
	}
	host, port := hostAndPort, ""
	switch colon := strings.IndexByte(hostAndPort[ipv6Terminator:], ':'); {
	case colon == 0 && ipv6Terminator == 0:
		return
	case colon >= 0:
		colon += ipv6Terminator
		host, port = hostAndPort[:colon], parsePortFromString(hostAndPort[colon+1:])
	}
	source := u.parsed
	source.host = some(host)
	u.replaceComponents(source, false)
	if u.isValid && port != "" {
		source = u.parsed
		source.port = some(port)
		u.replaceComponents(source, true)
	}
}

// RemovePort mirrors KURL::RemovePort (kurl.cc:650 @ feb46ee8).
func (u *KURL) RemovePort() {
	if !u.HasPort() {
		return
	}
	source := u.parsed
	source.port = component{}
	u.replaceComponents(source, false)
}

// SetPort sets the port to the number input begins with, and reports whether
// it begins with one that a port can be. Mirrors KURL::SetPort(const String&)
// (kurl.cc:658 @ feb46ee8) with KURL::SetPort(uint16_t) (:672), where the
// scheme's default port is no port.
func (u *KURL) SetPort(input string) bool {
	parsedPort := parsePortFromString(doRemoveURLWhitespace(input))
	if parsedPort == "" {
		return false
	}
	port, err := strconv.ParseUint(parsedPort, 10, 16)
	if err != nil {
		return false
	}
	if int(port) == DefaultPortForScheme(u.Protocol()) {
		u.RemovePort()
		return true
	}
	source := u.parsed
	source.port = some(strconv.FormatUint(port, 10))
	u.replaceComponents(source, false)
	return true
}

// SetUser mirrors KURL::SetUser (kurl.cc:686 @ feb46ee8).
func (u *KURL) SetUser(user string) {
	if user == "" && !u.parsed.username.valid {
		return
	}
	source := u.parsed
	source.username = some(user)
	u.replaceComponents(source, false)
}

// SetPass mirrors KURL::SetPass (kurl.cc:703 @ feb46ee8).
func (u *KURL) SetPass(pass string) {
	if pass == "" && !u.parsed.password.valid {
		return
	}
	source := u.parsed
	source.password = some(pass)
	u.replaceComponents(source, false)
}

// SetFragmentIdentifier sets the fragment, be it empty. Mirrors
// KURL::SetFragmentIdentifier (kurl.cc:720 @ feb46ee8) for a string that is
// not null; RemoveFragmentIdentifier is the null one.
func (u *KURL) SetFragmentIdentifier(input string) {
	source := u.parsed
	source.ref = some(doRemoveURLWhitespace(input))
	u.replaceComponents(source, false)
}

// RemoveFragmentIdentifier mirrors KURL::RemoveFragmentIdentifier
// (kurl.cc:738 @ feb46ee8).
func (u *KURL) RemoveFragmentIdentifier() {
	if !u.HasFragmentIdentifier() {
		return
	}
	source := u.parsed
	source.ref = component{}
	u.replaceComponents(source, false)
}

// SetQuery sets the query, be it empty, to input without the "?" it may
// begin with. Mirrors KURL::SetQuery (kurl.cc:747 @ feb46ee8) for a string
// that is not null; ClearQuery is the null one.
func (u *KURL) SetQuery(input string) {
	source := u.parsed
	source.query = some(strings.TrimPrefix(doRemoveURLWhitespace(input), "?"))
	u.replaceComponents(source, false)
}

// ClearQuery takes the query away with its "?": KURL::SetQuery of a null
// string, which is url::Replacements::ClearQuery (kurl.cc:751-752 @
// feb46ee8). Go has no null string to pass SetQuery.
func (u *KURL) ClearQuery() {
	source := u.parsed
	source.query = component{}
	u.replaceComponents(source, false)
}

// SetPath mirrors KURL::SetPath (kurl.cc:770 @ feb46ee8).
func (u *KURL) SetPath(input string) {
	source := u.parsed
	source.path = some(doRemoveURLWhitespace(input))
	u.replaceComponents(source, false)
}

// StrippedForUseAsHref returns the URL's text without its credentials.
// Mirrors KURL::StrippedForUseAsHref (kurl.cc:159 @ feb46ee8).
func (u KURL) StrippedForUseAsHref() string {
	if u.User() != "" || u.Pass() != "" {
		u.SetUser("")
		u.SetPass("")
	}
	return u.GetString()
}

// EqualIgnoringFragmentIdentifier reports whether two URLs have the same
// text before their fragments. Mirrors EqualIgnoringFragmentIdentifier
// (kurl.cc:825 @ feb46ee8), which compares the texts up to the "#" that
// taking the fragment away here removes.
func EqualIgnoringFragmentIdentifier(a, b KURL) bool {
	a.RemoveFragmentIdentifier()
	b.RemoveFragmentIdentifier()
	return a.spec == b.spec
}

// IsAboutBlankURL reports whether u is about:blank, with or without a query
// and a fragment. Mirrors KURL::IsAboutBlankUrl (kurl.cc:210 @ feb46ee8) with
// IsAboutUrl (:193) and GURL::IsAboutPath (url/gurl.cc:524), which allow a
// "/" at the end.
//
// Divergence: the case of "blank" does not count here. In Blink it does, but
// the empty document Chrome 159 loads for about:Blank has the origin of the
// document around its frame too.
func (u KURL) IsAboutBlankURL() bool {
	return u.ProtocolIs("about") && strings.EqualFold(strings.TrimSuffix(u.GetPath(), "/"), "blank")
}

// AboutSrcdocURL is the URL of the document of an <iframe srcdoc>. Mirrors
// url::kAboutSrcdocURL, of which Blink makes SrcdocUrl (kurl.cc:187 @
// feb46ee8).
const AboutSrcdocURL = "about:srcdoc"

// BlankURL is about:blank. Mirrors BlankUrl (kurl.cc:181 @ feb46ee8).
func BlankURL() KURL { return NewKURL("about:blank") }
