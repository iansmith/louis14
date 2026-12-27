package js

import (
	"fmt"
	"testing"
)

// document.compatMode is "BackCompat" in quirks mode and "CSS1Compat" in
// limited-quirks and no-quirks mode, and cannot be set (Document::compatMode,
// core/dom/document.cc:1231-1233, document.idl:39 @
// feb46ee808abee961e9321277b70b55697d3f8ad; document.cc:1218-1220 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The values are Chrome 159's.
func TestDocumentCompatMode(t *testing.T) {
	const quirks, noQuirks = "BackCompat", "CSS1Compat"
	for _, tc := range []struct{ prefix, want string }{
		{``, quirks},
		{`<!-- a comment -->`, quirks},
		{`<!DOCTYPE>`, quirks},
		{`<!DOCTYPE foo>`, quirks},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 3.2 Final//EN">`, quirks},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01 Transitional//EN">`, quirks},
		{`<!doctype HTML>`, noQuirks},
		{` <!-- a comment --> <!DOCTYPE html>`, noQuirks},
		{`<!DOCTYPE html SYSTEM "about:legacy-compat">`, noQuirks},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd">`, noQuirks},
		// Limited quirks.
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01 Transitional//EN" "http://www.w3.org/TR/html4/loose.dtd">`, noQuirks},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">`, noQuirks},
	} {
		doc := parseHTML(t, tc.prefix+`<p>x</p>`)
		doc.Scripts = append(doc.Scripts, fmt.Sprintf(`
			if (document.compatMode !== %[1]q) throw new Error("compatMode: " + document.compatMode);
			document.compatMode = "x";
			if (document.compatMode !== %[1]q) throw new Error("compatMode after setting it: " + document.compatMode);
		`, tc.want))
		if err := New().Execute(doc); err != nil {
			t.Errorf("%q: %v", tc.prefix, err)
		}
	}
}

// A frame's document has its own mode, whatever the page's is.
func TestDocumentCompatModeOfFrame(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html><body onload="document.body.setAttribute('data-modes',
[document, document.getElementById('quirks').contentDocument, document.getElementById('standards').contentDocument].map(function(d) { return d.compatMode }).join())">
<iframe id="quirks" src="quirks.html"></iframe><iframe id="standards" src="standards.html"></iframe></body>`,
		map[string]string{"quirks.html": `<p>x</p>`, "standards.html": `<!DOCTYPE html><p>x</p>`})
	if got, want := bodyAttr(t, doc, "data-modes"), "CSS1Compat,BackCompat,CSS1Compat"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
