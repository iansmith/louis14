package js

import (
	"fmt"
	"testing"
)

// LOU-1222 (dynamic-filter-changes-001): an event handler content attribute
// (<img onload="...">) is an event handler of its element. Blink registers a
// lazily compiled listener when the attribute is parsed or set
// (HTMLElement::ParseAttribute, core/html/html_element.cc:915-927 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and compiles its body as a
// function with one `event` parameter whose scope chain is the element,
// then its document, then the global (JSEventHandlerForContentAttribute::
// GetCompiledHandler, bindings/core/v8/
// js_event_handler_for_content_attribute.cc:75-260 @ a9f50e52).

func TestEventHandlerContentAttribute_ParsedImage(t *testing.T) {
	got := runMarkupScript(t, New(), fmt.Sprintf(
		`<img id="i" src=%q onload="log('load:' + (this === document.getElementById('i')) + ',' + event.type)" onerror="log('error')">`+
			`<img src="" onload="log('load2')" onerror="log('error2:' + event.type)">`,
		pngDataURL(t, 3, 2)), `log("script");`)
	if want := "script;load:true,load;error2:error;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// The handler's scope chain is the element, then the document, then the
// global: tagName is the element's, not the global of that name;
// getElementById is the document's; a name neither has is the global's.
func TestEventHandlerContentAttribute_Scope(t *testing.T) {
	got := runMarkupScript(t, New(), fmt.Sprintf(
		`<img id="i" src=%q onload="load(tagName, getElementById('i') === this, typeof arguments)">`, pngDataURL(t, 3, 2)),
		`var tagName = "global"; function load(tag, same, args) { log(tag + "," + same + "," + args); }`)
	if want := "IMG,true,object;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Setting the attribute sets the handler, replacing it in the listener
// order; removing the attribute removes it; a body that does not parse is
// no handler and stops nothing else.
func TestEventHandlerContentAttribute_SetAndRemove(t *testing.T) {
	src := pngDataURL(t, 3, 2)
	got := runMarkupScript(t, New(), "", fmt.Sprintf(`
		var a = new Image();
		a.setAttribute("onload", "log('a first')");
		a.addEventListener("load", function() { log("a listener"); });
		a.setAttribute("onload", "log('a second')");
		a.src = %[1]q;
		var b = new Image();
		b.setAttribute("onload", "log('b attribute')");
		b.removeAttribute("onload");
		b.addEventListener("load", function() { log("b listener"); });
		b.src = %[1]q;
		var c = new Image();
		c.setAttribute("onload", "log('c attribute')");
		c.onload = function() { log("c idl"); };
		c.src = %[1]q;
		var d = new Image();
		d.setAttribute("onload", "this is not script (");
		d.addEventListener("load", function() { log("d listener"); });
		d.src = %[1]q;
	`, src))
	if want := "a second;a listener;b listener;c idl;d listener;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Elements made by innerHTML and cloneNode have their attributes parsed too.
func TestEventHandlerContentAttribute_FragmentAndClone(t *testing.T) {
	got := runMarkupScript(t, New(), `<div id="host"></div>`, fmt.Sprintf(`
		var host = document.getElementById("host");
		host.innerHTML = '<img src=%[1]q onload="log(\'fragment\')">';
		var clone = host.firstChild.cloneNode(false);
		clone.setAttribute("src", %[1]q);
	`, pngDataURL(t, 3, 2)))
	if want := "fragment;fragment;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// So do those in the contents of a <template>, parsed or cloned. The contents
// are of a document that is not active, where an image requests nothing
// (ImageLoader::UpdateFromElement, core/loader/image_loader.cc:627 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :648 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the images load once they
// are in the page: this log is Chrome 159's, which logs nothing while they
// stay in the template.
func TestEventHandlerContentAttribute_TemplateContents(t *testing.T) {
	got := runMarkupScript(t, New(), `<template id="t"><img onload="log('template')"></template>`, fmt.Sprintf(`
		var t = document.getElementById("t"), clone = t.cloneNode(true);
		var parsed = t.content.firstChild, cloned = clone.content.firstChild;
		parsed.setAttribute("src", %[1]q);
		cloned.setAttribute("src", %[1]q);
		document.body.appendChild(parsed);
		document.body.appendChild(cloned);
		log("moved");
		window.addEventListener("load", function() { log("window load"); });
	`, pngDataURL(t, 3, 2)))
	if want := "moved;template;template;window load;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// A document whose only script is an element's event handler content
// attribute has script work.
func TestHasScriptWork_EventHandlerContentAttribute(t *testing.T) {
	if doc := parseHTML(t, `<img src="a.png" onload="x()">`); !HasScriptWork(doc) {
		t.Error("HasScriptWork = false for <img onload>")
	}
	if doc := parseHTML(t, `<img src="a.png">`); HasScriptWork(doc) {
		t.Error("HasScriptWork = true for a document with no script")
	}
}

// Removing an attribute the element does not have changes nothing
// (Element::RemoveAttributeInternal returns for a missing attribute): the
// handler set through the IDL attribute stays.
func TestEventHandlerContentAttribute_RemoveMissingAttribute(t *testing.T) {
	got := runMarkupScript(t, New(), "", fmt.Sprintf(`
		var a = new Image();
		a.onload = function() { log("idl"); };
		a.removeAttribute("onload");
		a.src = %q;
	`, pngDataURL(t, 3, 2)))
	if want := "idl;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// The value is compiled as a function body on its own (ScriptCompiler::
// CompileFunction): one that only parses once spliced into a function is
// no handler.
func TestEventHandlerContentAttribute_BodyIsParsedAlone(t *testing.T) {
	got := runMarkupScript(t, New(), fmt.Sprintf(
		`<img src=%q onload="}}}}); log('escaped'); (function(){ with({}){ with({}){ return function(){">`, pngDataURL(t, 3, 2)),
		`log("script");`)
	if want := "script;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// The load event that follows the window's is dispatched at the elements
// that load something: a frame owner (HTMLFrameOwnerElement::DispatchLoad,
// core/html/html_frame_owner_element.cc:606-608 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), a link, style or script, an
// SVG root. An onload handler on another element never runs.
func TestEventHandlerContentAttribute_LoadOnlyAtLoadingElements(t *testing.T) {
	got := runMarkupScript(t, New(),
		`<div onload="log('div')"></div><span id="s"></span><svg onload="log('svg:' + evt.type)"></svg>`,
		`document.getElementById("s").onload = function() { log("span"); };`)
	if want := "svg:load;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// The element is in the handler's scope with the properties its interface
// has, no others: a name HTMLImageElement lacks is the global's.
func TestEventHandlerContentAttribute_ScopeHasOnlyInterfaceProperties(t *testing.T) {
	got := runMarkupScript(t, New(), fmt.Sprintf(
		`<img src=%q onload="log([data, type, value, poster, sheet, typeof src].join())">`, pngDataURL(t, 3, 2)),
		`var data = "g1", type = "g2", value = "g3", poster = "g4", sheet = "g5", src = 6;`)
	if want := "g1,g2,g3,g4,g5,string;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// A load event is dispatched at a <script> for an external script, not at
// an inline one (HTMLScriptElement::DispatchLoadEvent, called by
// ScriptLoader for an external script only).
func TestEventHandlerContentAttribute_ScriptLoad(t *testing.T) {
	got := runMarkupScript(t, New(), "", `
		var inline = document.createElement("script");
		inline.setAttribute("onload", "log('inline')");
		document.body.appendChild(inline);
		var external = document.createElement("script");
		external.setAttribute("onload", "log('external')");
		external.setAttribute("src", "a.js");
		document.body.appendChild(external);
	`)
	if want := "external;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
