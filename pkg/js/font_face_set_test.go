package js

import "testing"

// document.fonts is the document's FontFaceSet (core/css/font_face_set.idl
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 reads fonts while it
// lays out, so none is ever loading: status is "loaded", check() is true,
// and ready and load() are resolved promises, ready with the set itself
// (FontFaceSetDocument::ready, core/css/font_face_set_document.cc:127-136;
// FontFaceSet::status, load and check, core/css/font_face_set.cc:56, :193
// and :232). WPT tests run their body in document.fonts.ready.then(...).
func TestDocumentFonts(t *testing.T) {
	runLayoutScripts(t, "", "", `<div id="a" style="position:absolute;left:10px"></div>`, `
		function expect(name, got, want) { if (got !== want) throw new Error(name + ": got " + got + ", want " + want); }
		var fonts = document.fonts;
		expect("status", fonts.status, "loaded");
		expect("check", fonts.check("20px Ahem"), true);
		expect("ready is one promise", fonts.ready, fonts.ready);
		var results = window.results = {};
		fonts.ready.then(function (set) { results.ready = set === document.fonts; });
		fonts.load("20px Ahem", "x").then(function (faces) { results.load = Array.isArray(faces); });

		// Reading ready brings style and layout up to date first.
		var a = document.getElementById("a");
		a.style.left = "30px";
		fonts.ready.then(function () { results.left = a.offsetLeft; });
	`, `
		expect("ready resolved with the set", results.ready, true);
		expect("load resolved with a sequence", results.load, true);
		expect("layout when ready ran", results.left, 30);
	`)
}
