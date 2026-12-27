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

// documentInTree returns the document whose tree n is in: nil for a node in
// a shadow tree or in no document (Node::IsInDocumentTree, core/dom/node.h:804
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :816 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) documentInTree() *Document {
	if root := n.treeRoot(); root.isDocumentNode() {
		return root.treeScope.document
	}
	return nil
}

// BaseHrefChanged is told that the href of n, a <base>, was set or removed:
// its document processes its <base> elements again when n is in its tree
// (HTMLBaseElement::ParseAttribute, core/html/html_base_element.cc:36-46 @
// feb46ee808abee961e9321277b70b55697d3f8ad; at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :36-43, the document does so for
// any <base> and finds only those in its tree).
func (n *Node) BaseHrefChanged() {
	if document := n.documentInTree(); document != nil {
		document.ProcessBaseElement()
	}
}

// childrenAdded is told of the children parent has taken, in their order. A
// <style> makes its sheet anew when its children change
// (HTMLStyleElement::ChildrenChanged, core/html/html_style_element.cc:89-95),
// and when it is inserted, whatever tree it was in before (InsertedInto,
// :71-82; the same lines @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Blink inserts the children one at a time and tells each one's nodes of the
// insertion in tree order, a shadow tree after its host
// (ContainerNode::InsertNodeVector, core/dom/container_node.cc:398, and
// NotifyNodeInsertedInternal, :1402-1433, @
// feb46ee808abee961e9321277b70b55697d3f8ad; :388 and :1375-1406 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a <base> told of it, with
// or without an href, has a document it is connected to process its <base>
// elements again (HTMLBaseElement::InsertedInto, core/html/
// html_base_element.cc:48-54 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :45-51 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The children are all
// in the tree here, so the first <base> of the first child that holds a
// <base href> changes the base URL: the <style>s told before it make their
// sheets with the old base URL, which pinStyleSheetBaseURLs records then,
// and those told after it with the new.
func childrenAdded(parent *Node, added ...*Node) {
	parent.styleSheetBase = nil
	var document *Document // parent's, once an added child holds a <base href>
	for _, n := range added {
		if document == nil && holdsBaseHref(n) {
			document = parent.documentInTree()
		}
		if document != nil {
			insertedWithBase(n, document)
		} else {
			forgetStyleSheetBases(n)
		}
	}
}

// insertedWithBase tells n's subtree, shadow trees included, of its insertion
// into document's tree, in tree order, once a <base href> is among the nodes
// inserted: see childrenAdded.
func insertedWithBase(n *Node, document *Document) {
	n.styleSheetBase = nil
	if n.HasHTMLTagName("base") {
		document.ProcessBaseElement()
	}
	n.ForEachShadowIncludingChild(func(child *Node) { insertedWithBase(child, document) })
}

// childrenRemoved is childrenAdded for children taken out of parent. A removed
// <style>'s sheet is gone too, so a reinserted one is made with the base in
// force then (HTMLStyleElement::RemovedFrom, core/html/
// html_style_element.cc:84-87 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and
// a document that lost a <base> processes those it has left
// (HTMLBaseElement::RemovedFrom, core/html/html_base_element.cc:56-60 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :53-57 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The document of a removed
// frame ends (shutdownContentFrames), and a scroller starts again
// (clearScrollState).
func childrenRemoved(parent *Node, removed ...*Node) {
	parent.styleSheetBase = nil
	for _, n := range removed {
		forgetStyleSheetBases(n)
		n.clearScrollState()
		n.shutdownContentFrames()
	}
	if document := parent.documentInTree(); document != nil && slices.ContainsFunc(removed, holdsBaseHref) {
		document.ProcessBaseElement()
	}
}

// forgetStyleSheetBases forgets the base URL of every sheet in n's subtree,
// shadow trees included, so that each is made with the base in force then.
func forgetStyleSheetBases(n *Node) {
	n.styleSheetBase = nil
	n.ForEachShadowIncludingChild(forgetStyleSheetBases)
}

// ChildrenChanged is childrenAdded for children appended to n without
// AddChild (ContainerNode::ChildrenChanged, core/dom/container_node.cc:1454 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) ChildrenChanged() { childrenAdded(n, n.Children...) }

// DidModifyData tells n's parent that the data of n, a text node, changed
// (CharacterData::DidModifyData, core/dom/character_data.cc:225-242 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) DidModifyData() {
	if n.Parent != nil {
		n.Parent.styleSheetBase = nil
	}
}

// BaseHref is the href IDL attribute of n, a <base> of document: the
// attribute completed against the fallback base URL, not against the base URL
// it sets itself (HTMLBaseElement::href, core/html/html_base_element.cc:67-92
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :64-89 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). With no href Blink gives the
// document's URL, and it resolves a fragment against one with a file name;
// louis14 has only the fallback base URL.
func (n *Node) BaseHref(document *Document) string {
	fallback := document.FallbackBaseURL()
	href := stripLeadingAndTrailingHTMLSpaces(n.Attributes["href"])
	if href != "" && href[0] != '#' {
		return urlpkg.CompleteURL(href, fallback)
	}
	// A relative fallback base URL is a directory, kept without its slash
	// unless its last segment is empty ("a//").
	if fallback != "" && !urlpkg.IsAbsoluteURL(fallback) && !strings.HasSuffix(fallback, "/") {
		fallback += "/"
	}
	return fallback + href
}

func holdsBaseHref(n *Node) bool {
	_, ok := firstBaseHref(n)
	return ok
}

// pinStyleSheetBaseURLs records, before the document base URL changes, the
// one each <style>'s sheet was made with: a sheet keeps the base URL it was
// created with (CSSStyleSheet::InlineParserContext, core/css/
// css_style_sheet.cc:152 @ feb46ee808abee961e9321277b70b55697d3f8ad), and
// louis14 parses a sheet only when the cascade reads it.
func (d *Document) pinStyleSheetBaseURLs() {
	base := d.BaseDir
	roots := []*Node{d.Root}
	for _, shadow := range d.ShadowRoots() {
		roots = append(roots, shadow.RootNode())
	}
	for _, root := range roots {
		for _, sheet := range styleSheetCandidates(root, 0) {
			// A <link>'s sheet carries its own from the start.
			if _, ok := sheet.CreationBaseURL(); !ok {
				sheet.Owner.styleSheetBase = &base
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
	if s.Owner != nil && s.Owner.styleSheetBase != nil {
		return *s.Owner.styleSheetBase, true
	}
	return "", false
}

// ParseDocumentWithBaseURL is ParseDocument for a document whose fallback
// base URL is fallbackBaseURL.
func ParseDocumentWithBaseURL(htmlContent, mimeType, fallbackBaseURL string, cssFetcher CSSFetcher, scriptFetcher ScriptFetcher) (*Document, error) {
	parser := NewParser(htmlContent)
	parser.doc.fallbackBaseURL, parser.doc.BaseDir = fallbackBaseURL, fallbackBaseURL
	if mimeType = mimeEssence(mimeType); mimeType != "" {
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

// mimeEssence returns the type and subtype of a Content-Type, in lower case
// and without its parameters.
func mimeEssence(contentType string) string {
	essence, _, _ := strings.Cut(contentType, ";")
	return strings.ToLower(strings.TrimSpace(essence))
}
