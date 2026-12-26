package js

import (
	"strings"

	urlpkg "louis14/pkg/url"
)

// urlUtils is what the setters of Blink's UrlUtils work on: the object's
// URL, and the way to replace it (UrlUtils::Url and SetUrl,
// core/url/url_utils.h @ feb46ee808abee961e9321277b70b55697d3f8ad;
// DOMURLUtils, core/url/dom_url_utils.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type urlUtils interface {
	Url() urlpkg.KURL
	SetUrl(url urlpkg.KURL)
}

// urlUtilsSetters are the setters of UrlUtils by attribute
// (core/url/url_utils.cc:36-164 @ feb46ee8; DOMURLUtils,
// core/url/dom_url_utils.cc:36-147 @ a9f50e52). href is not one of them: an
// interface sets it its own way.
var urlUtilsSetters = map[string]func(utils urlUtils, value string){
	"protocol": setURLProtocol,
	"username": setURLUsername,
	"password": setURLPassword,
	"host":     setURLHost,
	"hostname": setURLHostname,
	"port":     setURLPort,
	"pathname": setURLPathname,
	"search":   setURLSearch,
	"hash":     setURLHash,
}

// setURLIfValid keeps the changed URL only when it is still one, as all the
// setters but protocol's end.
func setURLIfValid(utils urlUtils, url urlpkg.KURL) {
	if url.IsValid() {
		utils.SetUrl(url)
	}
}

// setURLProtocol mirrors UrlUtils::setProtocol (url_utils.cc:36 @ feb46ee8,
// dom_url_utils.cc:36 @ a9f50e52).
func setURLProtocol(utils urlUtils, value string) {
	url := utils.Url()
	if url.IsNull() {
		return
	}
	url.SetProtocol(value)
	utils.SetUrl(url)
}

// setURLUsername mirrors UrlUtils::setUsername (url_utils.cc:45 @ feb46ee8,
// dom_url_utils.cc:44 @ a9f50e52).
func setURLUsername(utils urlUtils, value string) {
	url := utils.Url()
	if url.IsNull() {
		return
	}
	url.SetUser(value)
	setURLIfValid(utils, url)
}

// setURLPassword mirrors UrlUtils::setPassword (url_utils.cc:56 @ feb46ee8,
// dom_url_utils.cc:53 @ a9f50e52).
func setURLPassword(utils urlUtils, value string) {
	url := utils.Url()
	if url.IsNull() {
		return
	}
	url.SetPass(value)
	setURLIfValid(utils, url)
}

// canSetURLHost is the test setHost and setHostname begin with: an empty
// host only where the URL can be without one, and a host at all only in a
// URL that has an authority.
func canSetURLHost(url urlpkg.KURL, value string) bool {
	if value == "" && !url.CanRemoveHost() {
		return false
	}
	return url.CanSetHostOrPort()
}

// setURLHost mirrors UrlUtils::setHost (url_utils.cc:67 @ feb46ee8,
// dom_url_utils.cc:62 @ a9f50e52).
func setURLHost(utils urlUtils, value string) {
	url := utils.Url()
	if !canSetURLHost(url, value) {
		return
	}
	url.SetHostAndPort(value)
	setURLIfValid(utils, url)
}

// setURLHostname mirrors UrlUtils::setHostname (url_utils.cc:82 @ feb46ee8,
// dom_url_utils.cc:75 @ a9f50e52).
func setURLHostname(utils urlUtils, value string) {
	url := utils.Url()
	if !canSetURLHost(url, value) {
		return
	}
	url.SetHost(value)
	setURLIfValid(utils, url)
}

// setURLPort mirrors UrlUtils::setPort (url_utils.cc:97 @ feb46ee8,
// dom_url_utils.cc:88 @ a9f50e52).
func setURLPort(utils urlUtils, value string) {
	url := utils.Url()
	if !url.CanSetHostOrPort() {
		return
	}
	if value != "" {
		url.SetPort(value)
	} else {
		url.RemovePort()
	}
	setURLIfValid(utils, url)
}

// setURLPathname mirrors UrlUtils::setPathname (url_utils.cc:112 @ feb46ee8,
// dom_url_utils.cc:102 @ a9f50e52).
func setURLPathname(utils urlUtils, value string) {
	url := utils.Url()
	if !url.CanSetPathname() {
		return
	}
	url.SetPath(value)
	setURLIfValid(utils, url)
}

// setURLSearch mirrors UrlUtils::setSearch and SetSearchInternal
// (url_utils.cc:123,127 @ feb46ee8, dom_url_utils.cc:111,115 @ a9f50e52): a
// value that is empty or only "?" takes the query away.
func setURLSearch(utils urlUtils, value string) {
	url := utils.Url()
	if !url.IsValid() {
		return
	}
	if value == "?" || value == "" {
		url.ClearQuery()
	} else {
		url.SetQuery(value)
	}
	setURLIfValid(utils, url)
}

// setURLHash mirrors UrlUtils::setHash (url_utils.cc:148 @ feb46ee8,
// dom_url_utils.cc:133 @ a9f50e52).
func setURLHash(utils urlUtils, value string) {
	url := utils.Url()
	if url.IsNull() {
		return
	}
	switch {
	case strings.HasPrefix(value, "#"):
		url.SetFragmentIdentifier(value[1:])
	case value == "":
		url.RemoveFragmentIdentifier()
	default:
		url.SetFragmentIdentifier(value)
	}
	setURLIfValid(utils, url)
}
