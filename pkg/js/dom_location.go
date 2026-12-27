package js

import (
	"fmt"
	"strings"

	"louis14/pkg/html"
	urlpkg "louis14/pkg/url"

	"github.com/dop251/goja"
)

// location is script's Location, of the window of doc: Blink's Location
// (core/frame/location.h and location.cc, the same lines @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, where the getters are those of
// DOMURLUtilsReadOnly, the older name of UrlUtilsReadOnly).
//
// A URL set on it navigates (setLocation): within the document when it has a
// fragment and is otherwise the document's URL, and to another document in a
// frame (eventLoop.navigate).
//
// The page's top-level document stays: louis14 renders one page, so a
// navigation of it to another URL is not made.
//
// Not ported: assign(), replace(), reload(), ancestorOrigins, the setters of
// protocol, host, hostname, port, pathname and search, and the hashchange
// event of a fragment navigation.
type location struct {
	// ctx is the context of the script that has the object, and doc the
	// document of the window it is of: ctx's own, or a frame's or its
	// container's.
	ctx *domContext
	doc *html.Document
}

const locationInterface = "Location"

// url mirrors Location::Url (location.cc:85).
func (l *location) url() urlpkg.KURL { return l.ctx.documentURL(l.doc) }

// href mirrors Location::href (location.cc:96).
func (l *location) href() string { return l.url().StrippedForUseAsHref() }

// setHash mirrors Location::setHash (location.cc:225).
func (l *location) setHash(context, hash string) {
	url := l.url()
	oldFragmentIdentifier := url.FragmentIdentifier()
	url.SetFragmentIdentifier(strings.TrimPrefix(hash, "#"))
	// Note that by parsing the URL and *then* comparing fragments, we are
	// comparing fragments post-canonicalization, and so this handles the
	// cases where fragment identifiers are ignored or invalid.
	if oldFragmentIdentifier == url.FragmentIdentifier() {
		return
	}
	l.setLocation(context, url.GetString())
}

// setLocation mirrors Location::SetLocation (location.cc:274): url completed
// against the base URL of the script's document is where the frame navigates.
// It throws a SecurityError if the script may not navigate the frame
// (canNavigate), and does nothing if the Location's window or the script's own
// is no longer in a frame (:279, :282).
func (l *location) setLocation(context, url string) {
	ctx := l.ctx
	completedURL := urlpkg.NewKURLWithBase(ctx.baseURL(), url)
	destination := completedURL.GetString()
	if completedURL.IsNull() {
		// A relative URL in a page that has no URL. No Blink analog: the
		// document fetcher completes such a one, as it does a frame's src.
		destination = urlpkg.CompleteURL(url, ctx.doc.BaseDir)
	}
	if e := ctx.engine; e != nil {
		if !e.isAttached(l.doc) || !e.isAttached(ctx.doc) {
			return
		}
		if !e.canNavigate(ctx.doc, l.doc, destination) {
			ctx.throwNamedError("SecurityError", context+"The current window does not have permission to navigate the target frame to '"+destination+"'.")
		}
	}
	switch {
	case completedURL.IsNull():
		if destination != "" && destination[0] != '#' {
			ctx.navigate(l.doc, destination)
		}
	case !completedURL.IsValid():
		ctx.throwNamedError("SyntaxError", context+"'"+destination+"' is not a valid URL.")
	// A navigation within the document. Without a fragment it
	// is a load of the document's URL
	// (FrameLoader::ShouldPerformFragmentNavigation,
	// core/loader/frame_loader.cc:1645, the fragment at :1654, @ feb46ee8;
	// :1593 and :1602 @ a9f50e52).
	case completedURL.HasFragmentIdentifier() && urlpkg.EqualIgnoringFragmentIdentifier(completedURL, l.url()):
		ctx.documentURLs[l.doc] = completedURL
		ctx.notifyFragmentChanged(l.doc)
	default:
		ctx.navigate(l.doc, destination)
	}
}

// requireSameOrigin throws the SecurityError of a script that reads or sets
// ("read", "set") the attribute name of a Location of another origin:
// everything but setting href (location.idl's [CrossOrigin]). Mirrors
// DOMWindow::SanitizedCrossDomainAccessErrorMessage (core/frame/
// dom_window.cc:486 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (l *location) requireSameOrigin(access, name string) {
	if l.isSameOrigin() {
		return
	}
	l.ctx.throwNamedError("SecurityError", fmt.Sprintf("%sBlocked a frame with origin %q from accessing a cross-origin frame.",
		crossOriginContext(access, name), serializedOrigin(l.ctx.engine.securityOrigin(l.ctx.doc))))
}

// isSameOrigin reports whether the Location's window is of the origin of the
// script that has it.
func (l *location) isSameOrigin() bool {
	e := l.ctx.engine
	return e == nil || e.isSameOrigin(l.ctx.doc, l.doc)
}

// crossOriginContext is what the bindings put before the message of an error
// when a script reads or sets ("read", "set") the attribute name of a Location
// of another origin, as Chrome 159 has it.
func crossOriginContext(access, name string) string {
	preposition := "from"
	if access == "set" {
		preposition = "on"
	}
	return fmt.Sprintf("Failed to %s a named property '%s' %s '%s': ", access, name, preposition, locationInterface)
}

// notifyFragmentChanged parses and resolves a `:~:` Text Fragment directive
// (LOU-349) out of doc's fragment, when one is present, updating
// doc.TargetTextRanges with the resulting matches (see
// html.FindTextFragmentMatches). A fragment with no `:~:` marker (a plain
// element-id anchor, or no fragment at all) clears any PREVIOUSLY resolved
// target-text ranges without re-matching — mirrors WHATWG's Text Fragments
// integration, which only invokes the fragment-directive processing steps
// when a directive delimiter is present
// (https://wicg.github.io/scroll-to-text-fragment/#parsing-the-fragment-directive),
// but navigating AWAY from a directive (to a plain anchor, or clearing the
// fragment) must not leave stale highlights painted from the old directive.
// Also invokes ctx.engine.OnFragmentDirective (when set) so callers/tests
// can observe the raw directive string independent of the match resolution
// itself.
func (ctx *domContext) notifyFragmentChanged(doc *html.Document) {
	if doc != nil {
		doc.TargetTextRanges = nil
	}
	_, directive, found := strings.Cut(ctx.documentURL(doc).FragmentIdentifier(), ":~:")
	if !found {
		return
	}
	if ctx.engine != nil && ctx.engine.OnFragmentDirective != nil {
		ctx.engine.OnFragmentDirective(directive)
	}
	if doc == nil || doc.Root == nil {
		return
	}
	selectors := html.ParseTextFragmentDirectives(directive)
	doc.TargetTextRanges = html.FindTextFragmentMatches(doc.Root, selectors)
}

// setHref mirrors Location::setHref (location.cc:157).
func (l *location) setHref(value goja.Value) {
	context := failedToSet("href", locationInterface)
	if !l.isSameOrigin() {
		context = crossOriginContext("set", "href")
	}
	l.setLocation(context, toUSVString(l.ctx.vm, context, value))
}

// defineLocationAttribute defines the attribute location of a window or of
// a document, an object of the interface iface, on holder:
// "[PutForwards=href, LegacyUnforgeable] readonly
// attribute Location location" (core/frame/window.idl:43 at both SHAs;
// core/dom/document.idl:94 @ feb46ee8, :98 @ a9f50e52). It is an accessor of
// the object itself that script cannot redefine, and its setter sets the
// Location's href, which is unforgeable too, so it is set without a lookup.
// isHolder tells holder from any other `this` an accessor is called on, and
// of returns the Location, nil for null.
func defineLocationAttribute(vm *goja.Runtime, holder *goja.Object, iface string, isHolder func(this goja.Value) bool, of func() *scriptWrappable[location]) {
	defineAttribute(vm, holder, goja.FLAG_FALSE, "location",
		func(this goja.Value) *goja.Object {
			if !isHolder(this) {
				return nil
			}
			return holder
		},
		func(*goja.Object) goja.Value {
			if l := of(); l != nil {
				return l.wrapper
			}
			return goja.Null()
		},
		func(_ *goja.Object, value goja.Value) {
			l := of()
			if l == nil {
				throwTypeError(vm, failedToSet("location", iface)+"The attribute value is not an object")
			}
			l.impl.setHref(value)
		})
}

// registerLocationAPI defines the Location interface
// (core/frame/location.idl at both SHAs), and location on the document and
// on the window of ctx.
func registerLocationAPI(ctx *domContext, docObj *goja.Object) {
	vm := ctx.vm
	ctx.locationType = newWrapperTypeInfo[location](vm, locationInterface, 0, nil)
	registerDocumentLocation(ctx, docObj, ctx.doc)

	// The window is the global object, which outlives a document: its
	// accessor is defined once, and is that of the document registered last
	// (DOMWindow::location, core/frame/dom_window.cc:297 at both SHAs).
	window := vm.GlobalObject()
	if window.Get("location") != nil {
		return
	}
	env := ctx.bindings.Environment().(*bindingsEnv)
	// The window's own members run for the global object when they are
	// called on nothing.
	isWindow := func(this goja.Value) bool { return isUndefinedOrNull(this) || window.StrictEquals(this) }
	defineLocationAttribute(vm, window, "Window", isWindow, func() *scriptWrappable[location] { return env.ctx.locationOf(env.ctx.doc) })
}

// registerDocumentLocation defines location on docObj, ctx's object for doc:
// the Location of its window, which one that is in no frame, such as a
// parser's or a removed frame's, does not have (Document::location,
// core/dom/document.cc:1293 @ feb46ee8, :1242 @ a9f50e52).
func registerDocumentLocation(ctx *domContext, docObj *goja.Object, doc *html.Document) {
	defineLocationAttribute(ctx.vm, docObj, "HTMLDocument", docObj.StrictEquals, func() *scriptWrappable[location] {
		if e := ctx.engine; e == nil && doc != ctx.doc || e != nil && !e.isAttached(doc) {
			return nil
		}
		return ctx.locationOf(doc)
	})
}

// registerWindowLocation defines location on window, ctx's object for the
// window of a frame, whose document current returns: a frame that gets
// another document has another Location.
func registerWindowLocation(ctx *domContext, window *goja.Object, current func() *html.Document) {
	defineLocationAttribute(ctx.vm, window, "Window", window.StrictEquals, func() *scriptWrappable[location] {
		return ctx.locationOf(current())
	})
}

// locationOf returns the one Location ctx has of the window of doc, with its
// wrapper. Every member is [LegacyUnforgeable]: an own property of the object
// that script cannot redefine.
func (ctx *domContext) locationOf(doc *html.Document) *scriptWrappable[location] {
	if l, ok := ctx.locations[doc]; ok {
		return l
	}
	vm, info := ctx.vm, ctx.locationType
	impl := &location{ctx: ctx, doc: doc}
	wrapper := info.wrap(impl)
	attribute := func(name string, get func(l *location) string, set func(l *location, value goja.Value)) {
		info.unforgeableAttribute(wrapper, name, func(l *location) goja.Value {
			l.requireSameOrigin("read", name)
			return vm.ToValue(get(l))
		}, set)
	}

	attribute("href", (*location).href, (*location).setHref)
	// Location::toString (location.cc:149).
	_ = wrapper.DefineDataProperty("toString", info.operation("toString", 0, func(l *location, _ goja.FunctionCall) goja.Value {
		l.requireSameOrigin("read", "toString")
		return vm.ToValue(l.href())
	}), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
	for _, urlAttribute := range urlUtilsReadOnlyAttributes {
		var set func(l *location, value goja.Value)
		switch urlAttribute.name {
		case "username", "password":
			continue // of URL alone
		case "hash":
			set = func(l *location, value goja.Value) {
				l.requireSameOrigin("set", "hash")
				context := failedToSet("hash", locationInterface)
				l.setHash(context, toUSVString(vm, context, value))
			}
		}
		attribute(urlAttribute.name, func(l *location) string { return urlAttribute.get(l.url()) }, set)
	}

	ctx.locations[doc] = &scriptWrappable[location]{impl: impl, wrapper: wrapper}
	return ctx.locations[doc]
}
