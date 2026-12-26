package js

import "strings"

// data_url.go ports the half of Chromium's net::DataURL that names a data:
// URL's Content-Type (net/base/data_url.cc, the same at
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The half that decodes the body
// is stdnet.DecodeDataURL.

// base::kWhitespaceASCII (base/strings/whitespace_constants.h:54 @ feb46ee8;
// base/strings/string_util_constants.cc:49 @ a9f50e52).
const baseWhitespaceASCII = "\t\n\v\f\r "

// asciiLower mirrors base::ToLowerASCII (base/strings/string_util.h:129 @
// feb46ee8, :123 @ a9f50e52).
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

// isHTTPToken mirrors HttpUtil::IsToken (net/http/http_util.cc:597 @
// feb46ee8, :588 @ a9f50e52): a token of RFC 7230, section 3.2.6.
func isHTTPToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 0x7F || c <= 0x20 || strings.IndexByte(`()<>@,;:\"/[]?={}`, c) >= 0 {
			return false
		}
	}
	return true
}

// parseMimeTypeWithoutParameter mirrors
// MimeUtil::ParseMimeTypeWithoutParameter (net/base/mime_util.cc:634 @
// feb46ee8, :629 @ a9f50e52): whether s is "type/subtype", both tokens.
func parseMimeTypeWithoutParameter(s string) bool {
	components := strings.Split(s, "/")
	if len(components) != 2 {
		return false
	}
	return isHTTPToken(strings.TrimLeft(components[0], baseWhitespaceASCII)) &&
		isHTTPToken(strings.TrimRight(components[1], baseWhitespaceASCII))
}

// dataURLCharset is what ParseCharsetParameter (data_url.cc:60) makes of the
// charset parameters of a data: URL.
type dataURLCharset struct {
	// value is the first valid charset; quoted is one that starts with a
	// space, which is written back in quotes.
	value, quoted string
}

// parse mirrors ParseCharsetParameter (data_url.cc:60): candidate is what
// follows "charset=". It reports whether the charset is valid.
func (c *dataURLCharset) parse(candidate string) bool {
	if candidate == "" {
		return false
	}
	toValidate := candidate
	// Handle quoted charset values like charset="utf-8".
	if len(candidate) >= 2 && candidate[0] == '"' && candidate[len(candidate)-1] == '"' {
		toValidate = candidate[1 : len(candidate)-1]
		if toValidate != "" && toValidate[0] == ' ' {
			c.quoted = toValidate
			return true
		}
	} else if candidate[0] == ' ' {
		c.quoted = candidate
		return true
	}
	if !isHTTPToken(toValidate) {
		return false
	}
	// Use the first valid charset parameter value encountered.
	if c.value == "" {
		c.value = toValidate
	}
	return true
}

// dataURLContentType returns the Content-Type header of the response to a
// data: URL, url without its fragment: DataURL::BuildResponse
// (data_url.cc:471) over DataURL::Parse (:323) and
// ParseMetadataWithParameterPreservation (:190), the form Chrome 159 runs
// (measured: fetch("data:TEXT/Html;foo=Bar,x") has the blob type
// "text/html;foo=bar"). ok is false for a URL Chrome fails to load.
func dataURLContentType(url string) (contentType string, ok bool) {
	mediaType, _, found := strings.Cut(url[len("data:"):], ",")
	if !found {
		return "", false
	}
	// base::SplitStringPiece gives nothing for an empty input and
	// strings.Split one empty piece, which is the empty MIME type too.
	metaData := strings.Split(mediaType, ";")
	for i, piece := range metaData {
		metaData[i] = strings.Trim(piece, baseWhitespaceASCII)
	}
	mimeType, parameterTokens := asciiLower(metaData[0]), metaData[1:]
	mimeTypeIsEmpty := mimeType == ""

	// "base64" must be the last token before the comma separator.
	base64Encoded := len(parameterTokens) > 0 && asciiLower(parameterTokens[len(parameterTokens)-1]) == "base64"
	if base64Encoded {
		parameterTokens = parameterTokens[:len(parameterTokens)-1]
	}
	const charsetTag = "charset="
	var charset dataURLCharset
	var parameters []string
	for _, token := range parameterTokens {
		equals := strings.IndexByte(token, '=')
		if equals < 0 {
			continue
		}
		if len(token) >= len(charsetTag) && asciiLower(token[:len(charsetTag)]) == charsetTag {
			if candidate := token[len(charsetTag):]; !charset.parse(candidate) && candidate != "" {
				return "", false // Invalid charset token.
			}
			continue
		}
		// ParseNonCharsetParameter (:126).
		name, value := token[:equals], token[equals+1:]
		if name == "" || name[len(name)-1] == ' ' {
			continue
		}
		if strings.HasPrefix(value, `"`) && !(len(value) >= 2 && value[len(value)-1] == '"') {
			token += `"` // a="word becomes a="word"
		}
		parameters = append(parameters, token)
	}

	// Apply default MIME type and charset fallbacks.
	if mimeTypeIsEmpty {
		mimeType = "text/plain"
		if charset.value == "" && len(parameters) == 0 &&
			(len(metaData) <= 1 || (len(metaData) == 2 && base64Encoded)) {
			charset.value = "US-ASCII"
		}
	} else if !parseMimeTypeWithoutParameter(mimeType) {
		mimeType, charset.value, parameters = "text/plain", "US-ASCII", nil
	}

	// AppendParametersToMimeType (:161), then BuildResponse's charset.
	var contentTypeBuilder strings.Builder
	contentTypeBuilder.WriteString(mimeType)
	for _, parameter := range parameters {
		contentTypeBuilder.WriteString(";" + parameter)
	}
	if charset.quoted != "" {
		contentTypeBuilder.WriteString(`;charset="` + charset.quoted + `"`)
	}
	if charset.value != "" {
		contentTypeBuilder.WriteString(";charset=" + charset.value)
	}
	return contentTypeBuilder.String(), true
}
