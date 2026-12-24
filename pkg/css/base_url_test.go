package css

import (
	"slices"
	"testing"

	"louis14/pkg/html"
)

// parseWithBase parses markup as a document whose fallback base URL is
// fallback, loading each sheet from files and recording the URIs asked for.
func parseWithBase(t *testing.T, markup, fallback string, files map[string]string) (*html.Document, *[]string) {
	t.Helper()
	var fetched []string
	doc, err := html.ParseDocumentWithBaseURL(markup, "text/html", fallback, func(uri string) (string, error) {
		fetched = append(fetched, uri)
		return files[uri], nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return doc, &fetched
}

// wantBackgrounds reports an error unless the background-image of each
// sheet's last rule names want's URL.
func wantBackgrounds(t *testing.T, doc *html.Document, want ...string) {
	t.Helper()
	var got []string
	for _, sheet := range ParseDocumentStylesheets(doc) {
		if len(sheet.Rules) == 0 {
			got = append(got, "(no rules)")
			continue
		}
		value := sheet.Rules[len(sheet.Rules)-1].Declarations["background-image"]
		if u, ok := ParseURLValue(value); ok {
			value = u
		}
		got = append(got, value)
	}
	if !slices.Equal(got, want) {
		t.Errorf("background images = %q, want %q", got, want)
	}
}

// A sheet's base URL is the document's when the sheet is made, and stays
// (CSSStyleSheet::BaseURL, core/css/css_style_sheet.cc:602 @
// feb46ee808abee961e9321277b70b55697d3f8ad; CSSStyleSheet::
// InlineParserContext takes Document::BaseURL, :152 @ feb46ee8).
func TestStyleSheetBaseURL_BeforeAndAfterBaseElement(t *testing.T) {
	doc, _ := parseWithBase(t, `<style>:root { background-image: url(a.png) }</style>`+
		`<base href="sub/">`+
		`<style>:root { background-image: url(b.png) }</style>`, "", nil)
	wantBackgrounds(t, doc, "a.png", "sub/b.png")

	// A <base> a script adds leaves the sheets already made alone.
	doc, _ = parseWithBase(t, `<style>:root { background-image: url(a.png) }</style>`, "", nil)
	doc.Root.AddChild(&html.Node{Type: html.ElementNode, TagName: "base", Attributes: map[string]string{"href": "sub/"}})
	doc.UpdateActiveStyleSheets()
	wantBackgrounds(t, doc, "a.png")

	// A sheet rebuilt from new text takes the base in force then.
	style := doc.Stylesheets[0].Owner
	doc.SetTextContent(style, `:root { background-image: url(c.png) }`)
	doc.UpdateActiveStyleSheets()
	wantBackgrounds(t, doc, "sub/c.png")
}

// A <style> taken out and put back makes a new sheet, with the base in force
// then (HTMLStyleElement::RemovedFrom, core/html/html_style_element.cc:84-87 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestStyleSheetBaseURL_ReinsertedStyleElement(t *testing.T) {
	doc, _ := parseWithBase(t, `<style>:root { background-image: url(x.png) }</style>`, "", nil)
	style := doc.Stylesheets[0].Owner
	doc.Root.AddChild(&html.Node{Type: html.ElementNode, TagName: "base", Attributes: map[string]string{"href": "sub/"}})
	parent := style.Parent
	parent.RemoveChild(style)
	parent.AddChild(style)
	doc.UpdateActiveStyleSheets()
	wantBackgrounds(t, doc, "sub/x.png")
}

// The same <style> text in two documents resolves against each one's base.
func TestStyleSheetBaseURL_SameTextInTwoDocuments(t *testing.T) {
	const markup = `<style>:root { background-image: url(x.png) }</style>`
	first, _ := parseWithBase(t, markup, "a", nil)
	wantBackgrounds(t, first, "a/x.png")
	second, _ := parseWithBase(t, markup, "b", nil)
	wantBackgrounds(t, second, "b/x.png")
}

// insertRule resolves url() against the base of the sheet it inserts into
// (css-values/inline-cache-base-uri-cssom).
func TestStyleSheetBaseURL_InsertRule(t *testing.T) {
	doc, _ := parseWithBase(t, `<style>p {}</style><base href="/images/"><style>p {}</style>`, "", nil)
	for _, sheet := range DocumentStyleSheetContents(doc) {
		if _, err := sheet.InsertRule(`:root { background-image: url(green.png) }`, 1); err != nil {
			t.Fatal(err)
		}
	}
	wantBackgrounds(t, doc, "green.png", "/images/green.png")
}

// An @import and the url()s of the imported sheet resolve against the base of
// the sheet holding the @import; a <link> sheet's base is its own URL's.
func TestStyleSheetBaseURL_Import(t *testing.T) {
	const imported = `:root { background-image: url(c.png) }`
	doc, fetched := parseWithBase(t, `<base href="sub/"><style>@import "i.css";</style>`, "",
		map[string]string{"sub/i.css": imported})
	wantBackgrounds(t, doc, "sub/c.png")
	if want := []string{"sub/i.css"}; !slices.Equal(*fetched, want) {
		t.Errorf("fetched %q, want %q", *fetched, want)
	}

	doc, fetched = parseWithBase(t, `<link rel="stylesheet" href="dir/s.css"><base href="sub/">`, "",
		map[string]string{"dir/s.css": `@import "i.css";`, "dir/i.css": imported})
	wantBackgrounds(t, doc, "dir/c.png")
	if want := []string{"dir/s.css", "dir/i.css"}; !slices.Equal(*fetched, want) {
		t.Errorf("fetched %q, want %q", *fetched, want)
	}
}

// A change to a <style>'s children makes a new sheet, with the base in force
// then, the text being what it was or not (HTMLStyleElement::ChildrenChanged,
// core/html/html_style_element.cc:89-95 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestStyleSheetBaseURL_SameTextSetAgain(t *testing.T) {
	doc, _ := parseWithBase(t, `<style>:root { background-image: url(x.png) }</style>`, "", nil)
	style := doc.Stylesheets[0].Owner
	doc.Root.AddChild(&html.Node{Type: html.ElementNode, TagName: "base", Attributes: map[string]string{"href": "sub/"}})
	doc.SetTextContent(style, style.TextFromChildren())
	doc.UpdateActiveStyleSheets()
	wantBackgrounds(t, doc, "sub/x.png")
}
