package js

import (
	urlpkg "louis14/pkg/url"

	"github.com/dop251/goja"
)

// domURL is script's URL: Blink's URL (core/url/url.h and url.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad), which the pin still calls
// DOMURL (core/url/dom_url.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The Go name keeps the older prefix because the package that holds KURL is
// imported under the name url.
//
// Not ported: searchParams and URLSearchParams, so URL::setSearch is
// UrlUtils::setSearch alone (url.cc:128, dom_url.cc:127).
type domURL struct {
	url urlpkg.KURL
}

// Url and SetUrl mirror URL::Url and URL::SetUrl (url.h:79-80 @ feb46ee8).
func (u *domURL) Url() urlpkg.KURL { return u.url }

func (u *domURL) SetUrl(url urlpkg.KURL) { u.url = url }

const urlInterface = "URL"

// newDOMURL mirrors URL::Create and URL::URL (url.cc:45,50,61 @ feb46ee8;
// DOMURL::Create and DOMURL::DOMURL, dom_url.cc:42,48,60 @ a9f50e52): url
// resolved against base when there is one, and a TypeError for a base or a
// result that is no URL.
func newDOMURL(vm *goja.Runtime, url string, base *string) *domURL {
	u, invalid := parseURLAndBase(url, base)
	if u == nil {
		throwTypeError(vm, failedToConstruct(urlInterface)+invalid)
	}
	return u
}

// parseDOMURL mirrors URL::parse (url.cc:86,95 @ feb46ee8; DOMURL::parse,
// dom_url.cc:85,94 @ a9f50e52): the URL, or nil where the constructor
// throws.
func parseDOMURL(url string, base *string) *domURL {
	u, _ := parseURLAndBase(url, base)
	return u
}

// parseURLAndBase is the parsing the constructor and URL::parse share: url
// resolved against base when there is one, or nil and what the constructor's
// exception says is invalid, the base or the result.
func parseURLAndBase(url string, base *string) (u *domURL, invalid string) {
	var baseURL urlpkg.KURL
	if base != nil {
		if baseURL = urlpkg.NewKURL(*base); !baseURL.IsValid() {
			return nil, "Invalid base URL"
		}
	}
	parsed := urlpkg.NewKURLWithBase(baseURL, url)
	if !parsed.IsValid() {
		return nil, "Invalid URL"
	}
	return &domURL{url: parsed}, ""
}

// urlAndBaseArguments reads the arguments (USVString url, optional
// USVString base) of the constructor and the statics. A base that is
// undefined is one not given. context is that of the exceptions converting
// them throws.
func urlAndBaseArguments(vm *goja.Runtime, context string, call []goja.Value) (url string, base *string) {
	url = toUSVString(vm, context, call[0])
	if len(call) > 1 && !isUndefined(call[1]) {
		b := toUSVString(vm, context, call[1])
		base = &b
	}
	return url, base
}

// registerURL defines the URL interface (core/url/url.idl:29-52 @ feb46ee8,
// :30-53 @ a9f50e52) with webkitURL, its legacy alias (url.idl:31, :32).
func registerURL(ctx *domContext) {
	vm := ctx.vm
	info := newWrapperTypeInfo(vm, urlInterface, 1, func(arguments []goja.Value) *domURL {
		context := failedToConstruct(urlInterface)
		requireArgumentCount(vm, context, arguments, 1)
		url, base := urlAndBaseArguments(vm, context, arguments)
		return newDOMURL(vm, url, base)
	})
	ctx.urlType = info
	_ = vm.GlobalObject().DefineDataProperty("webkitURL", info.constructor, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_FALSE)

	info.staticMethod("parse", 1, func(call goja.FunctionCall) goja.Value {
		context := failedToExecute("parse", urlInterface)
		requireArgumentCount(vm, context, call.Arguments, 1)
		if u := parseDOMURL(urlAndBaseArguments(vm, context, call.Arguments)); u != nil {
			return info.wrap(u)
		}
		return goja.Null()
	})
	// URL::canParse (url.cc:108,113 @ feb46ee8; DOMURL::canParse,
	// dom_url.cc:107,112 @ a9f50e52).
	info.staticMethod("canParse", 1, func(call goja.FunctionCall) goja.Value {
		context := failedToExecute("canParse", urlInterface)
		requireArgumentCount(vm, context, call.Arguments, 1)
		return vm.ToValue(parseDOMURL(urlAndBaseArguments(vm, context, call.Arguments)) != nil)
	})

	// UrlUtilsReadOnly::href (url_utils_read_only.cc:35 @ feb46ee8): a URL
	// object's URL is never null, so it is the URL's text.
	href := func(u *domURL) goja.Value { return vm.ToValue(u.url.GetString()) }
	// URL::setHref (url.cc:118 @ feb46ee8; DOMURL::setHref, dom_url.cc:117 @
	// a9f50e52), the context ExceptionMessages::FailedToSet's
	// (exception_messages.cc:147 at both).
	hrefContext := failedToSet("href", urlInterface)
	info.attribute("href", href, func(u *domURL, value goja.Value) {
		url := urlpkg.NewKURL(toUSVString(vm, hrefContext, value))
		if !url.IsValid() {
			throwTypeError(vm, hrefContext+"Invalid URL")
		}
		u.url = url
	})
	for _, attribute := range urlUtilsReadOnlyAttributes {
		var set func(u *domURL, value goja.Value)
		if setter := urlUtilsSetters[attribute.name]; setter != nil {
			context := failedToSet(attribute.name, urlInterface)
			set = func(u *domURL, value goja.Value) { setter(u, toUSVString(vm, context, value)) }
		}
		info.attribute(attribute.name, func(u *domURL) goja.Value { return vm.ToValue(attribute.get(u.url)) }, set)
	}
	stringifier := func(u *domURL, _ goja.FunctionCall) goja.Value { return href(u) }
	info.method("toString", 0, stringifier)
	info.method("toJSON", 0, stringifier)
}
