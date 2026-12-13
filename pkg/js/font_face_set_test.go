package js

import (
	"testing"

	"louis14/pkg/layout"
)

// document.fonts is the document's FontFaceSet (core/css/font_face_set.idl
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 reads fonts while it
// lays out, so none is ever loading: status is "loaded", check() is true
// and load() is a resolved promise (FontFaceSet::status, load and check,
// core/css/font_face_set.cc:56, :193 and :232). ready is one promise,
// resolved with the set in a task after the load event
// (FontFaceSetDocument::DidLayout(Document&), core/css/
// font_face_set_document.cc:237-248: "the existing tests depend on it
// firing after onload"). WPT tests run their body in
// document.fonts.ready.then(...).
func TestDocumentFonts(t *testing.T) {
	doc, _ := runLayoutScripts(t, "", "", "", `
		function expect(name, got, want) { if (got !== want) throw new Error(name + ": got " + got + ", want " + want); }
		var fonts = document.fonts;
		expect("status", fonts.status, "loaded");
		expect("check", fonts.check("20px Ahem"), true);
		expect("ready is one promise", fonts.ready, fonts.ready);
		document.fonts = null;
		expect("document.fonts is read-only", document.fonts, fonts);

		var order = [];
		function note(what) { order.push(what); document.body.setAttribute("data-order", order.join(", ")); }
		fonts.ready.then(function (set) { note(set === fonts ? "ready" : "ready with " + set); });
		fonts.load("20px Ahem", "x").then(function (faces) { note(Array.isArray(faces) ? "load()" : "load() with " + faces); });
		window.onload = function () { note("onload"); };
	`, `note("second script");`)
	got, _ := findBodyNode(doc.Root).GetAttribute("data-order")
	if want := "load(), second script, onload, ready"; got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// Reading ready once it is resolved first updates style and layout
// (FontFaceSetDocument::ready, core/css/font_face_set_document.cc:127-136 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); while it is pending the read
// updates nothing.
func TestDocumentFontsReadyUpdatesLayoutOnceResolved(t *testing.T) {
	doc := parseHTML(t, `<html><body></body></html>`)
	passes := 0
	layoutPass := func() *layout.LayoutEngine {
		passes++
		e := layout.NewLayoutEngine(800, 600)
		e.Layout(doc)
		return e
	}
	eng := New()
	eng.setLayoutPasses(layoutPass(), layoutPass)
	_ = eng.vm.Set("layoutPasses", func() int { return passes })
	doc.Scripts = append(doc.Scripts, `
		function passesToRead() { var before = layoutPasses(); document.fonts.ready; return layoutPasses() - before; }
		document.body.setAttribute("data-pending", passesToRead());
		document.fonts.ready.then(function () { document.body.setAttribute("data-resolved", passesToRead()); });
	`)
	if err := eng.Execute(doc); err != nil {
		t.Fatal(err)
	}
	body := findBodyNode(doc.Root)
	if got, _ := body.GetAttribute("data-pending"); got != "0" {
		t.Errorf("layout passes for a read of the pending promise = %q, want 0", got)
	}
	if got, _ := body.GetAttribute("data-resolved"); got != "1" {
		t.Errorf("layout passes for a read of the resolved promise = %q, want 1", got)
	}
}
