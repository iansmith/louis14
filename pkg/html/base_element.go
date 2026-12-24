package html

// The document base URL. Document.BaseDir is Blink's Document::base_url_:
// the URL of the first <base href> (base_element_url_) when there is one,
// else the fallback base URL.

import (
	"slices"
	"strings"

	"louis14/pkg/network/mime"
	urlpkg "louis14/pkg/url"
)

// FallbackBaseURL is the base URL of the document with no <base href>: the
// directory the document was loaded from, or for a srcdoc document its
// container document's base URL (Document::FallbackBaseURL,
// core/dom/document.cc:5157 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *Document) FallbackBaseURL() string { return d.fallbackBaseURL }

// CompleteURL resolves raw against the document base URL
// (Document::CompleteURL, core/dom/document.cc:7786 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *Document) CompleteURL(raw string) string { return urlpkg.CompleteURL(raw, d.BaseDir) }

// ProcessBaseElement takes the document base URL from the first <base href>
// in tree order, after one was added, changed or removed. An empty href
// leaves the fallback base URL, as a data: or javascript: one does
// (Document::ProcessBaseElement, core/dom/document.cc:5221 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *Document) ProcessBaseElement() {
	var baseElementURL *string
	if href, ok := firstBaseHref(d.Root); ok {
		if href = stripLeadingAndTrailingHTMLSpaces(href); href != "" {
			url := d.fallbackBaseURL
			if !hasScheme(href, "data:") && !hasScheme(href, "javascript:") {
				url = urlpkg.ResolveBaseDir(href, d.fallbackBaseURL)
			}
			baseElementURL = &url
		}
	}
	if baseElementURL == nil && d.baseElementURL == nil {
		return
	}
	d.baseElementURL = baseElementURL
	d.updateBaseURL()
}

// updateBaseURL sets the document base URL (Document::UpdateBaseURL,
// core/dom/document.cc:5107 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// The sheets made before the change keep theirs.
func (d *Document) updateBaseURL() {
	base := d.fallbackBaseURL
	if d.baseElementURL != nil {
		base = *d.baseElementURL
	}
	if base == d.BaseDir {
		return
	}
	d.pinStyleSheetBaseURLs()
	d.BaseDir = base
}

// hasScheme reports whether url starts with scheme, in any case.
func hasScheme(url, scheme string) bool {
	return len(url) >= len(scheme) && strings.EqualFold(url[:len(scheme)], scheme)
}

// firstBaseHref returns the href of the first <base> that has one in the
// tree under n, which holds no shadow tree or template contents.
func firstBaseHref(n *Node) (string, bool) {
	if n.HasHTMLTagName("base") {
		if href, ok := n.GetAttribute("href"); ok {
			return href, true
		}
	}
	for _, c := range n.Children {
		if href, ok := firstBaseHref(c); ok {
			return href, true
		}
	}
	return "", false
}

// baseElementsMoved reprocesses the <base> elements when one of moved, which
// parent has just taken or lost, holds one and parent is in a document tree
// (HTMLBaseElement::InsertedInto and RemovedFrom,
// core/html/html_base_element.cc @ feb46ee808abee961e9321277b70b55697d3f8ad).
func baseElementsMoved(parent *Node, moved ...*Node) {
	if !slices.ContainsFunc(moved, holdsBaseHref) {
		return
	}
	if root := parent.treeRoot(); root.isDocumentNode() {
		root.treeScope.document.ProcessBaseElement()
	}
}

// childrenRemoved is baseElementsMoved for children taken out of parent: a
// removed <style>'s sheet is gone, so a reinserted one is made with the base
// in force then (HTMLStyleElement::RemovedFrom, core/html/
// html_style_element.cc).
func childrenRemoved(parent *Node, removed ...*Node) {
	for _, n := range removed {
		forgetStyleSheetBases(n)
	}
	baseElementsMoved(parent, removed...)
}

func forgetStyleSheetBases(n *Node) {
	n.styleSheetBase = nil
	for _, c := range n.Children {
		forgetStyleSheetBases(c)
	}
}

// ChildrenChanged tells the document about children appended to n without
// AddChild (ContainerNode::ChildrenChanged).
func (n *Node) ChildrenChanged() { baseElementsMoved(n, n.Children...) }

func holdsBaseHref(n *Node) bool {
	_, ok := firstBaseHref(n)
	return ok
}

// pinnedBaseURL is the base URL a <style>'s sheet of text was made with.
type pinnedBaseURL struct{ text, url string }

// pinStyleSheetBaseURLs records, before the document base URL changes, the
// one each <style>'s sheet was made with: a sheet keeps the base URL it was
// created with (CSSStyleSheet::InlineParserContext, core/css/
// css_style_sheet.cc:152 @ feb46ee808abee961e9321277b70b55697d3f8ad), and
// louis14 parses a sheet only when the cascade reads it.
func (d *Document) pinStyleSheetBaseURLs() {
	roots := []*Node{d.Root}
	for _, shadow := range d.ShadowRoots() {
		roots = append(roots, shadow.RootNode())
	}
	for _, root := range roots {
		for _, sheet := range styleSheetCandidates(root, 0) {
			// A <link>'s sheet carries its own from the start.
			if _, ok := sheet.CreationBaseURL(); !ok {
				sheet.Owner.styleSheetBase = &pinnedBaseURL{sheet.Text, d.BaseDir}
			}
		}
	}
}

// CreationBaseURL returns the base URL the sheet was made with, and false
// when that is still to be derived from Href and the document base URL.
func (s StylesheetSource) CreationBaseURL() (string, bool) {
	if s.BaseURL != nil {
		return *s.BaseURL, true
	}
	if s.Owner != nil {
		if pinned := s.Owner.styleSheetBase; pinned != nil && pinned.text == s.Text {
			return pinned.url, true
		}
	}
	return "", false
}

// ParseDocumentWithBaseURL is ParseDocument for a document whose fallback
// base URL is fallbackBaseURL.
func ParseDocumentWithBaseURL(htmlContent, mimeType, fallbackBaseURL string, cssFetcher CSSFetcher, scriptFetcher ScriptFetcher) (*Document, error) {
	parser := NewParser(htmlContent)
	parser.doc.fallbackBaseURL, parser.doc.BaseDir = fallbackBaseURL, fallbackBaseURL
	mimeType, _, _ = strings.Cut(mimeType, ";") // a Content-Type's parameters
	if mimeType = strings.ToLower(strings.TrimSpace(mimeType)); mimeType != "" {
		parser.setXML(mime.IsXMLMIMEType(mimeType))
		parser.doc.MIMEType = mimeType
	}
	parser.cssFetcher = cssFetcher
	parser.scriptFetcher = scriptFetcher
	doc, err := parser.Parse()
	if doc != nil {
		doc.CSSResourceFetcher = cssFetcher
	}
	return doc, err
}
