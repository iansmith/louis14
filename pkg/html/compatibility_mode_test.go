package html

import (
	"testing"

	urlpkg "louis14/pkg/url"
)

// The HTML tree builder gives the document its compatibility mode from the
// doctype, or from its absence: HTMLConstructionSite::InsertDoctype and
// SetCompatibilityModeFromDoctype (core/html/parser/
// html_construction_site.cc:699, :547 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :821, :666 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for a doctype token met in the
// initial insertion mode, HTMLTreeBuilder::DefaultForInitial
// (core/html/parser/html_tree_builder.cc:2864 @ a9f50e52) for anything else
// but a comment or white space. Which of the tokenizer's DOCTYPE states
// (core/html/parser/html_tokenizer.cc:1365-1705 @ a9f50e52) sets force-quirks
// decides the rows with a malformed doctype.
//
// Every row is Chrome 159's document.compatMode for the same text read by
// DOMParser as text/html (BackCompat = quirks); compatMode does not tell
// limited quirks from no quirks, so those two follow
// SetCompatibilityModeFromDoctype.
func TestCompatibilityModeFromDoctype(t *testing.T) {
	for _, tc := range []struct {
		prefix string
		want   CompatibilityMode
	}{
		// No doctype in the initial insertion mode.
		{``, QuirksMode},
		{`<!--c-->`, QuirksMode},
		{`x<!DOCTYPE html>`, QuirksMode},
		{`<html><!DOCTYPE html>`, QuirksMode},
		{`</p><!DOCTYPE html>`, QuirksMode},

		// The doctype is the first token, or follows only comments, white
		// space and what the tokenizer reads as a comment.
		{`<!DOCTYPE html>`, NoQuirksMode},
		{`<!doctype HTML>`, NoQuirksMode},
		{`<!DOCTYPEhtml>`, NoQuirksMode},
		{"<!DOCTYPE\thtml\n>", NoQuirksMode},
		{`<!--c--><!DOCTYPE html>`, NoQuirksMode},
		{" \n<!DOCTYPE html>", NoQuirksMode},
		{"<!-- c --> \n <!DOCTYPE html>", NoQuirksMode},
		{`<![CDATA[x]]><!DOCTYPE html>`, NoQuirksMode},
		{`<!x><!DOCTYPE html>`, NoQuirksMode},
		{`<?x?><!DOCTYPE html>`, NoQuirksMode},
		// A second doctype is ignored.
		{`<!DOCTYPE html><!DOCTYPE foo>`, NoQuirksMode},

		// The name.
		{`<!DOCTYPE>`, QuirksMode},
		{`<!DOCTYPE foo>`, QuirksMode},

		// force-quirks from the tokenizer.
		{`<!DOCTYPE html x>`, QuirksMode},
		{`<!DOCTYPE html SYSTEM>`, QuirksMode},
		{`<!DOCTYPE html PUBLIC>`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "a" x>`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "a>b"><p>`, QuirksMode},
		{`<!DOCTYPE html SYSTEM 'a>`, QuirksMode},
		// Cut off by the end of the text ("<p>x" follows each prefix).
		{`<!DOCTYPE html PUBLIC "a`, QuirksMode},
		{`<!DOCTYPE html SYSTEM "a`, QuirksMode},
		{`<!DOCTYPE html`, QuirksMode},
		{`<!DOCTYPE`, QuirksMode},
		{`<!DOCTYPE `, QuirksMode},
		{`<!DOCTYPE html PUBLIC "a" `, QuirksMode},
		// Text after the system identifier makes a bogus doctype without
		// force-quirks.
		{`<!DOCTYPE html SYSTEM "a" x>`, NoQuirksMode},
		{`<!DOCTYPE html PUBLIC "a" "b" x>`, NoQuirksMode},
		{`<!DOCTYPE html SYSTEM "a" `, NoQuirksMode},

		// Identifiers that ask for nothing.
		{`<!DOCTYPE html PUBLIC 'a' 'b'>`, NoQuirksMode},
		{`<!DOCTYPE html PUBLIC"a">`, NoQuirksMode},
		{`<!DOCTYPE html PUBLIC "a""b">`, NoQuirksMode},
		{"<!DOCTYPE html PUBLIC  \"a\"\n\"b\"  >", NoQuirksMode},
		{`<!DOCTYPE html SYSTEM"a">`, NoQuirksMode},
		{`<!DOCTYPE html system "x">`, NoQuirksMode},
		{`<!DOCTYPE html PUBLIC "">`, NoQuirksMode},
		{`<!DOCTYPE html SYSTEM "about:legacy-compat">`, NoQuirksMode},
		{`<!DOCTYPE html PUBLIC "HTML4">`, NoQuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd">`, NoQuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.0//EN">`, NoQuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Strict//EN" "x">`, NoQuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.1//EN" "http://www.w3.org/TR/xhtml11/DTD/xhtml11.dtd">`, NoQuirksMode},

		// Public identifiers of quirks mode: by prefix, whatever the case.
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 3.2 Final//EN">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "-//w3c//dtd html 3.2 final//en">`, QuirksMode},
		{`<!DOCTYPE html public "-//W3C//DTD HTML 3.2//EN">`, QuirksMode},
		{`<!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2.0//EN">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "-//Netscape Comm. Corp.//DTD HTML//EN">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.0 Transitional//EN" "x">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "+//Silmaril//dtd html Pro v0r11 19970101//EN">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "-//WebTechs//DTD Mozilla HTML//EN">`, QuirksMode},
		// By the whole identifier.
		{`<!DOCTYPE html PUBLIC "HTML">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "html">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3O//DTD W3 HTML Strict 3.0//EN//">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "-/W3C/DTD HTML 4.0 Transitional/EN">`, QuirksMode},
		// By the system identifier.
		{`<!DOCTYPE html SYSTEM "http://www.ibm.com/data/dtd/v11/ibmxhtml1-transitional.dtd">`, QuirksMode},
		{`<!DOCTYPE html SYSTEM "HTTP://www.ibm.com/data/dtd/v11/ibmxhtml1-transitional.dtd">`, QuirksMode},

		// HTML 4.01 Transitional and Frameset: quirks without a system
		// identifier, limited quirks with one.
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01 Transitional//EN">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01 Frameset//EN">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01 Frameset//EN" "">`, QuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01 Transitional//EN" "http://www.w3.org/TR/html4/loose.dtd">`, LimitedQuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01 Frameset//EN" "x">`, LimitedQuirksMode},
		// XHTML 1.0 Transitional and Frameset: limited quirks either way.
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "x">`, LimitedQuirksMode},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Frameset//EN">`, LimitedQuirksMode},
	} {
		doc, err := Parse(tc.prefix + "<p>x")
		if err != nil {
			t.Fatalf("%q: %v", tc.prefix, err)
		}
		if got := doc.GetCompatibilityMode(); got != tc.want {
			t.Errorf("%q: %v, want %v", tc.prefix, got, tc.want)
		}
	}
}

// The accessors of the three modes (Document::InQuirksMode and its
// neighbours, core/dom/document.h:1123-1128 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A node in no document has a nil
// one, which is in no-quirks mode.
func TestCompatibilityModeAccessors(t *testing.T) {
	check := func(doc *Document, quirks, limited, none, lineHeight bool) {
		t.Helper()
		if doc.InQuirksMode() != quirks || doc.InLimitedQuirksMode() != limited ||
			doc.InNoQuirksMode() != none || doc.InLineHeightQuirksMode() != lineHeight {
			t.Errorf("%v: quirks %v, limited %v, none %v, line-height %v; want %v, %v, %v, %v", doc.GetCompatibilityMode(),
				doc.InQuirksMode(), doc.InLimitedQuirksMode(), doc.InNoQuirksMode(), doc.InLineHeightQuirksMode(),
				quirks, limited, none, lineHeight)
		}
	}
	for _, tc := range []struct {
		mode                              CompatibilityMode
		quirks, limited, none, lineHeight bool
	}{
		{QuirksMode, true, false, false, true},
		{LimitedQuirksMode, false, true, false, true},
		{NoQuirksMode, false, false, true, false},
	} {
		doc := NewDocument()
		doc.SetCompatibilityMode(tc.mode)
		check(doc, tc.quirks, tc.limited, tc.none, tc.lineHeight)
	}
	check(NewDocument(), false, false, true, false)
	check(nil, false, false, true, false)
}

// A document that is empty, or holds only white space or comments, reaches
// the end of the file in the initial insertion mode, and is in quirks mode
// (HTMLTreeBuilder::ProcessEndOfFile, core/html/parser/
// html_tree_builder.cc:2785 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Chrome 159: BackCompat for all three.
func TestCompatibilityModeAtEndOfFile(t *testing.T) {
	for _, src := range []string{"", " \n", "<!--c-->"} {
		doc, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if !doc.InQuirksMode() {
			t.Errorf("%q: not in quirks mode", src)
		}
	}
}

// The doctype leaves no node behind, and what follows it is read as before:
// a ">" inside a quoted identifier ends the doctype (Chrome 159: the body's
// text is `b">x`).
func TestDoctypeLeavesTheTreeAlone(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{`<!DOCTYPE html><p>x`, `document(html(head body(p("x"))))`},
		{`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd"><p>x`, `document(html(head body(p("x"))))`},
		{`<!DOCTYPE html PUBLIC "a>b"><p>x`, `document(html(head body("b">" p("x"))))`},
		{`<!DOCTYPE html SYSTEM "a" junk><p>x`, `document(html(head body(p("x"))))`},
		{`<p>x<!DOCTYPE html><b>y`, `document(html(head body(p("x" b("y")))))`},
	} {
		doc, err := Parse(tc.src)
		if err != nil {
			t.Fatal(err)
		}
		if got := treeShape(doc.Root); got != tc.want {
			t.Errorf("%s\n got %s\nwant %s", tc.src, got, tc.want)
		}
	}
}

// Only the HTML tree builder sets the mode. An XML document is in no-quirks
// mode whatever its doctype (Chrome 159: CSS1Compat for XHTML, XML and SVG
// documents with no doctype and with <!DOCTYPE foo>), and so is a fragment's
// document (HTMLConstructionSite::SetDefaultCompatibilityMode returns for a
// fragment, core/html/parser/html_construction_site.cc:534 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :654 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCompatibilityModeOutsideHTMLDocuments(t *testing.T) {
	const xhtml = `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>x</p></body></html>`
	for _, tc := range []struct{ src, mimeType string }{
		{xhtml, "application/xhtml+xml"},
		{xhtml, "application/xml"},
		{`<!DOCTYPE foo>` + xhtml, "application/xhtml+xml"},
		{`<?xml version="1.0"?>` + xhtml, ""},
		{`<svg xmlns="http://www.w3.org/2000/svg"/>`, "image/svg+xml"},
	} {
		doc, err := ParseDocument(tc.src, tc.mimeType, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !doc.InNoQuirksMode() {
			t.Errorf("%q as %q: %v, want no quirks", tc.src, tc.mimeType, doc.GetCompatibilityMode())
		}
	}

	doc, err := Parse(`<!DOCTYPE html><p>y`)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := ParseFragmentInContext(`<p>x`, doc.Root.Children[0], false)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || !doc.InNoQuirksMode() {
		t.Errorf("%d nodes, %v: a fragment changed its context's document", len(nodes), doc.GetCompatibilityMode())
	}
}

// An <iframe srcdoc> document is in no-quirks mode whatever its doctype:
// its mode is locked (HTMLDocument::HTMLDocument, core/html/
// html_document.cc:71-74 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Chrome 159: CSS1Compat for srcdoc="<p>x" and for one with the HTML 3.2
// doctype.
func TestSrcdocDocumentIsInNoQuirksMode(t *testing.T) {
	for _, src := range []string{`<p>x`, `<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 3.2//EN"><p>x`} {
		doc, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if !doc.InQuirksMode() {
			t.Errorf("%q: not in quirks mode as a document of its own", src)
		}
		doc.Source = FrameSource{URL: urlpkg.AboutSrcdocURL, Srcdoc: src}
		if !doc.IsSrcdocDocument() || !doc.InNoQuirksMode() {
			t.Errorf("%q as srcdoc: %v, want no quirks", src, doc.GetCompatibilityMode())
		}
	}
}
