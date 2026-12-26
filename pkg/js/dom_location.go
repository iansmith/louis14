package js

import (
	"strings"

	"louis14/pkg/html"
	urlpkg "louis14/pkg/url"

	"github.com/dop251/goja"
)

// location is script's Location, of the document's window: Blink's Location
// (core/frame/location.h and location.cc, the same lines @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, where the getters are those of
// DOMURLUtilsReadOnly, the older name of UrlUtilsReadOnly).
//
// louis14 loads one document and never another, so of a navigation only the
// one within the document happens: a URL that has a fragment and is
// otherwise the document's becomes the document's URL, and its fragment
// directive is resolved (notifyFragmentChanged). A navigation to any other
// URL is not made.
//
// Not ported: assign(), replace(), reload(), ancestorOrigins, the setters of
// protocol, host, hostname, port, pathname and search, and the hashchange
// event of a fragment navigation.
type location struct {
	ctx *domContext
}

const locationInterface = "Location"

// url mirrors Location::Url (location.cc:85).
func (l *location) url() urlpkg.KURL {
	if url := l.ctx.url; url.IsValid() {
		return url
	}
	return urlpkg.BlankURL()
}

// href mirrors Location::href (location.cc:96).
func (l *location) href() string { return l.url().StrippedForUseAsHref() }

// setHash mirrors Location::setHash (location.cc:225).
func (l *location) setHash(context, hash string) {
	url := l.ctx.url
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
// against the document's base URL is where the frame navigates.
func (l *location) setLocation(context, url string) {
	ctx := l.ctx
	completedURL := urlpkg.NewKURLWithBase(ctx.baseURL(), url)
	if completedURL.IsNull() {
		return
	}
	if !completedURL.IsValid() {
		ctx.throwNamedError("SyntaxError", context+"'"+completedURL.GetString()+"' is not a valid URL.")
	}
	// A navigation within the document; see location. Without a fragment it
	// is a load of the document's URL
	// (FrameLoader::ShouldPerformFragmentNavigation,
	// core/loader/frame_loader.cc:1645, the fragment at :1654, @ feb46ee8;
	// :1593 and :1602 @ a9f50e52).
	if completedURL.HasFragmentIdentifier() && urlpkg.EqualIgnoringFragmentIdentifier(completedURL, ctx.url) {
		ctx.url = completedURL
		ctx.notifyFragmentChanged()
	}
}

// notifyFragmentChanged parses and resolves a `:~:` Text Fragment directive
// (LOU-349) out of the current fragment, when one is present, updating
// ctx.doc.TargetTextRanges with the resulting matches (see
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
func (ctx *domContext) notifyFragmentChanged() {
	if ctx.doc != nil {
		ctx.doc.TargetTextRanges = nil
	}
	_, directive, found := strings.Cut(ctx.url.FragmentIdentifier(), ":~:")
	if !found {
		return
	}
	if ctx.engine != nil && ctx.engine.OnFragmentDirective != nil {
		ctx.engine.OnFragmentDirective(directive)
	}
	if ctx.doc == nil || ctx.doc.Root == nil {
		return
	}
	selectors := html.ParseTextFragmentDirectives(directive)
	ctx.doc.TargetTextRanges = html.FindTextFragmentMatches(ctx.doc.Root, selectors)
}

// setHref mirrors Location::setHref (location.cc:157).
func (l *location) setHref(value goja.Value) {
	context := failedToSet("href", locationInterface)
	l.setLocation(context, toUSVString(l.ctx.vm, context, value))
}

// windowLocationSlot keys, on the global object, the Location
// DOMWindow::location returns (core/frame/dom_window.cc:297 at both SHAs),
// with its wrapper. An engine's documents share one global object, so it is
// the Location of the document registered last.
var windowLocationSlot = goja.NewSymbol("location")

// defineLocationAttribute defines the attribute location of the window or of
// the document on holder: "[PutForwards=href, LegacyUnforgeable] readonly
// attribute Location location" (core/frame/window.idl:43 at both SHAs;
// core/dom/document.idl:94 @ feb46ee8, :98 @ a9f50e52). It is an accessor of
// the object itself that script cannot redefine, and its setter sets the
// Location's href, which is unforgeable too, so it is set without a lookup.
// of returns the Location of the `this` an accessor is called on, nil for a
// `this` that is not holder.
func defineLocationAttribute(vm *goja.Runtime, holder *goja.Object, of func(this goja.Value) *scriptWrappable[location]) {
	defineAttribute(vm, holder, goja.FLAG_FALSE, "location", of,
		func(l *scriptWrappable[location]) goja.Value { return l.wrapper },
		func(l *scriptWrappable[location], value goja.Value) { l.impl.setHref(value) })
}

// registerLocationAPI defines the Location interface
// (core/frame/location.idl at both SHAs) and the one Location of the
// window, which window.location and document.location (Document::location,
// core/dom/document.cc:1293 @ feb46ee8, :1242 @ a9f50e52) both return. Every
// member is [LegacyUnforgeable]: an own property of the object that script
// cannot redefine.
func registerLocationAPI(ctx *domContext, docObj *goja.Object) {
	vm := ctx.vm
	info := newWrapperTypeInfo[location](vm, locationInterface, 0, nil)
	impl := &location{ctx: ctx}
	wrapper := info.wrap(impl)
	stringAttribute := func(get func(l *location) string) func(l *location) goja.Value {
		return func(l *location) goja.Value { return vm.ToValue(get(l)) }
	}

	info.unforgeableAttribute(wrapper, "href", stringAttribute((*location).href), (*location).setHref)
	// Location::toString (location.cc:149).
	_ = wrapper.DefineDataProperty("toString", info.operation("toString", 0, func(l *location, _ goja.FunctionCall) goja.Value {
		return vm.ToValue(l.href())
	}), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
	for _, attribute := range urlUtilsReadOnlyAttributes {
		var set func(l *location, value goja.Value)
		switch attribute.name {
		case "username", "password":
			continue // of URL alone
		case "hash":
			set = func(l *location, value goja.Value) {
				context := failedToSet("hash", locationInterface)
				l.setHash(context, toUSVString(vm, context, value))
			}
		}
		info.unforgeableAttribute(wrapper, attribute.name, stringAttribute(func(l *location) string { return attribute.get(l.url()) }), set)
	}

	current := scriptWrappable[location]{impl: impl, wrapper: wrapper}
	defineLocationAttribute(vm, docObj, func(this goja.Value) *scriptWrappable[location] {
		if !docObj.StrictEquals(this) {
			return nil
		}
		return &current
	})
	// The window is the global object, which outlives a document: its
	// accessor is defined once and reads the slot.
	window := vm.GlobalObject()
	var ofWindow *scriptWrappable[location]
	if slot, ok := window.GetSymbol(windowLocationSlot).(*goja.Object); ok {
		ofWindow = slot.Export().(*scriptWrappable[location])
	} else {
		ofWindow = &scriptWrappable[location]{}
		_ = window.DefineDataPropertySymbol(windowLocationSlot, vm.ToValue(ofWindow), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
		defineLocationAttribute(vm, window, func(this goja.Value) *scriptWrappable[location] {
			// The window's own members run for the global object when
			// they are called on nothing.
			if !isUndefinedOrNull(this) && !window.StrictEquals(this) {
				return nil
			}
			return ofWindow
		})
	}
	*ofWindow = current
}
