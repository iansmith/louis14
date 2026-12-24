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

// wantFetched reports an error unless the sheets asked for are want, in order.
func wantFetched(t *testing.T, fetched *[]string, want ...string) {
	t.Helper()
	if !slices.Equal(*fetched, want) {
		t.Errorf("fetched %q, want %q", *fetched, want)
	}
}

// newElement returns an element in no tree.
func newElement(tag string, attrs map[string]string) *html.Node {
	return &html.Node{Type: html.ElementNode, TagName: tag, Attributes: attrs}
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
	doc.Root.AddChild(newElement("base", map[string]string{"href": "sub/"}))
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
	doc.Root.AddChild(newElement("base", map[string]string{"href": "sub/"}))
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
	wantFetched(t, fetched, "sub/i.css")

	doc, fetched = parseWithBase(t, `<link rel="stylesheet" href="dir/s.css"><base href="sub/">`, "",
		map[string]string{"dir/s.css": `@import "i.css";`, "dir/i.css": imported})
	wantBackgrounds(t, doc, "dir/c.png")
	wantFetched(t, fetched, "dir/s.css", "dir/i.css")
}

// A change to a <style>'s children makes a new sheet, with the base in force
// then, the text being what it was or not (HTMLStyleElement::ChildrenChanged,
// core/html/html_style_element.cc:89-95 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestStyleSheetBaseURL_SameTextSetAgain(t *testing.T) {
	doc, _ := parseWithBase(t, `<style>:root { background-image: url(x.png) }</style>`, "", nil)
	style := doc.Stylesheets[0].Owner
	doc.Root.AddChild(newElement("base", map[string]string{"href": "sub/"}))
	doc.SetTextContent(style, style.TextFromChildren())
	doc.UpdateActiveStyleSheets()
	wantBackgrounds(t, doc, "sub/x.png")
}

// An @import's URL is completed once, against the base of the sheet that
// holds it, whichever form names it (StyleRuleImport::RequestStyleSheet,
// core/css/style_rule_import.cc:149-168 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :154-173 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the url()s beside it are
// completed as before.
func TestStyleSheetBaseURL_ImportURLFunction(t *testing.T) {
	const imported = `:root { background-image: url(c.png) }`
	for _, form := range []string{`url(i.css)`, `url("i.css")`, `url('i.css')`, `URL( i.css )`} {
		doc, fetched := parseWithBase(t, `<base href="sub/"><style>@import `+form+`;</style>`, "",
			map[string]string{"sub/i.css": imported})
		wantBackgrounds(t, doc, "sub/c.png")
		wantFetched(t, fetched, "sub/i.css")
	}

	doc, fetched := parseWithBase(t,
		`<base href="sub/"><style>@import url(i.css); :root { background-image: url(b.png) }</style>`, "",
		map[string]string{"sub/i.css": imported})
	wantBackgrounds(t, doc, "sub/b.png")
	wantFetched(t, fetched, "sub/i.css")

	// A <link> sheet's @import, and the @import of the sheet that one names.
	doc, fetched = parseWithBase(t, `<link rel="stylesheet" href="dir/s.css">`, "", map[string]string{
		"dir/s.css":   `@import url(a/i.css);`,
		"dir/a/i.css": `@import url("j.css");`,
		"dir/a/j.css": imported,
	})
	wantBackgrounds(t, doc, "dir/a/c.png")
	wantFetched(t, fetched, "dir/s.css", "dir/a/i.css", "dir/a/j.css")
}

// An imported sheet's base is its own URL, whose query and fragment are no
// part of the directory (StyleRuleImport::NotifyFinished makes the sheet's
// CSSParserContext from the response URL, core/css/style_rule_import.cc:83
// and :122-123 @ feb46ee808abee961e9321277b70b55697d3f8ad, :84 and :127-128 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestStyleSheetBaseURL_ImportedSheetURLWithQueryOrFragment(t *testing.T) {
	for _, c := range []struct{ href, want string }{
		{"i.css?v=a/b", "sub/c.png"},
		{"i.css#a/b", "sub/c.png"},
		{"d/i.css?v=a/b#c/d", "sub/d/c.png"},
	} {
		doc, fetched := parseWithBase(t, `<base href="sub/"><style>@import "`+c.href+`";</style>`, "",
			map[string]string{"sub/" + c.href: `:root { background-image: url(c.png) }`})
		wantBackgrounds(t, doc, c.want)
		wantFetched(t, fetched, "sub/"+c.href)
	}
}

// A url() with a "%" that escapes nothing is completed against the imported
// sheet's URL like any other.
func TestStyleSheetBaseURL_ImportedSheetURLFunctionWithStrayPercent(t *testing.T) {
	doc, fetched := parseWithBase(t, `<style>@import "/a/i.css";</style>`, "",
		map[string]string{"/a/i.css": `:root { background-image: url(100%.png) }`})
	wantBackgrounds(t, doc, "/a/100%.png")
	wantFetched(t, fetched, "/a/i.css")
}

// An imported sheet whose own URL has a "%" that escapes nothing gives its
// url()s its directory like any other (CopyToLastSlash,
// url/url_canon_relative.cc:230-248, the "%" passed through by
// DoPartialPathInternal, url/url_canon_path.cc:281-288, the same lines @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestStyleSheetBaseURL_ImportedSheetURLWithStrayPercent(t *testing.T) {
	doc, fetched := parseWithBase(t, `<style>@import "/a/i.css";</style>`, "", map[string]string{
		"/a/i.css":    `@import "100%.css";`,
		"/a/100%.css": `:root { background-image: url(x.png) }`,
	})
	wantBackgrounds(t, doc, "/a/x.png")
	wantFetched(t, fetched, "/a/i.css", "/a/100%.css")
}

// An @import whose URL nothing resolves is not fetched: the sheet's base is
// one nothing is relative to, so the request has no valid URL and is blocked
// (PrepareResourceRequestForCacheAccess, platform/loader/fetch/
// resource_request_utils.cc:260-262 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :258-260 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, for the request that
// StyleRuleImport::RequestStyleSheet makes, core/css/style_rule_import.cc:
// 163-169 and :192 @ feb46ee8, :168-174 and :197 @ a9f50e52). Handed to the
// fetcher, "" would name the fetcher's own base, the page.
func TestStyleSheetBaseURL_ImportWithNoURLIsNotFetched(t *testing.T) {
	for _, c := range []struct{ name, markup, fallback string }{
		{"string in a data: document", `<style>@import "i.css";</style>`, "data:text/html,x"},
		{"url() in a data: document", `<style>@import url(i.css);</style>`, "data:text/html,x"},
		{"in an about:blank document", `<style>@import "i.css";</style>`, "about:blank"},
		{"in a data: sheet", `<link rel="stylesheet" href="data:text/css,@import 'i.css';">`, ""},
	} {
		doc, fetched := parseWithBase(t, c.markup, c.fallback, nil)
		ParseDocumentStylesheets(doc)
		if len(*fetched) != 0 {
			t.Errorf("%s: fetched %q, want no fetch", c.name, *fetched)
		}
	}
}

// A url() that nothing resolves stays a url(), of the URL that names no
// resource: it is no path in the top fixture directory, which the reference
// as written would be read as, and the value around it stays what it was.
// Blink keeps the reference and an empty absolute URL (CSSUrlData::
// MakeComputed, core/css/css_url_data.cc:166-169, the same lines @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14's text holds one of the
// two.
func TestParserContext_RewriteURLsWithNoURL(t *testing.T) {
	ctx := NewParserContext("data:text/css,x")
	const in = `div { background: url(x.png) green; mask: url("m.svg#a"), url('n.svg'), url(#local), url(http://h/y.png) }`
	const want = `div { background: url(about:invalid) green; mask: url("about:invalid"), url('about:invalid'), url(#local), url(http://h/y.png) }`
	if got := ctx.RewriteURLs(in); got != want {
		t.Errorf("RewriteURLs under a data: base:\n got  %s\n want %s", got, want)
	}
	if got := ctx.RewriteURLs(want); got != want {
		t.Errorf("RewriteURLs a second time:\n got  %s\n want %s", got, want)
	}
}

// A url() of only white space is not url(""): CollectUrlData completes it
// (CSSParserContext::CompleteNonEmptyURL,
// core/css/parser/css_parser_context.cc:214-219 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :212-217 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the URL parser trims it to
// an empty reference, which names the base; nothing names one that is no
// hierarchy (DoIsRelativeUrl, url/url_canon_relative.cc:115-124 @
// feb46ee8). louis14 keeps a base as its directory.
func TestParserContext_RewriteURLsOfWhiteSpace(t *testing.T) {
	const in = "url(\"  \") url('\t') url(\"\")"
	for _, c := range []struct{ base, want string }{
		{"support", `url("support/") url('support/') url("")`},
		{"https://h/x/", `url("https://h/x/") url('https://h/x/') url("")`},
		{"data:text/css,x", `url("about:invalid") url('about:invalid') url("")`},
	} {
		if got := NewParserContext(c.base).RewriteURLs(in); got != c.want {
			t.Errorf("RewriteURLs(%q) under %q:\n got  %q\n want %q", in, c.base, got, c.want)
		}
	}
}

// A <style> inserted in one subtree with a <base> before it makes its sheet
// after the base URL changed, and the sheets made before keep theirs
// (ContainerNode::NotifyNodeInsertedInternal tells the nodes in tree order,
// core/dom/container_node.cc:1402-1433 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestStyleSheetBaseURL_StyleInsertedWithBase(t *testing.T) {
	doc, _ := parseWithBase(t, `<style>:root { background-image: url(a.png) }</style>`, "", nil)
	style := func(text string) *html.Node {
		n := newElement("style", map[string]string{})
		doc.SetTextContent(n, text)
		return n
	}
	div := newElement("div", map[string]string{})
	div.AddChild(style(`:root { background-image: url(b.png) }`))
	div.AddChild(newElement("base", map[string]string{"href": "sub/"}))
	div.AddChild(style(`:root { background-image: url(c.png) }`))
	doc.Root.AddChild(div)
	doc.UpdateActiveStyleSheets()
	wantBackgrounds(t, doc, "a.png", "b.png", "sub/c.png")
}
