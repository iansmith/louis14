package html

import "strings"

// Author style sheets are derived from the document's style sheet candidate
// nodes — <style> elements and <link rel=stylesheet> elements — in tree
// order, mirroring Blink's StyleEngine candidate collection (StyleEngine::
// AddStyleSheetCandidateNode, core/css/style_engine.cc:448 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which StyleElement::
// ProcessStyleSheet (core/css/style_element.cc:87) and
// HTMLLinkElement::InsertedInto (core/html/html_link_element.cc:322) call
// when the element is connected).
//
// Blink processes each candidate eagerly from its InsertedInto / RemovedFrom
// / ChildrenChanged hooks and gathers the active list lazily in
// StyleEngine::UpdateActiveStyleSheets (style_engine.cc:674) before style
// recalc. louis14 keeps only the second half: UpdateActiveStyleSheets
// re-walks the tree and rebuilds Document.Stylesheets, and is called at the
// end of parsing and by pkg/js before every layout flush, so the derived
// list is current whenever the cascade reads it.

// TextFromChildren concatenates the data of n's direct Text children,
// skipping every other child (elements, comments). Mirrors
// Element::TextFromChildren (core/dom/element.cc:9983 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the text StyleElement::Process
// (core/css/style_element.cc:163-168) builds the sheet from.
func (n *Node) TextFromChildren() string {
	// Fast path (as Blink's, element.cc:10009-10012): a single Text child's
	// data is returned as-is, which also keeps the pkg/css sheet-cache
	// Text comparison a same-pointer check.
	if len(n.Children) == 1 && n.Children[0].Type == TextNode {
		return n.Children[0].Text
	}
	var sb strings.Builder
	for _, c := range n.Children {
		if c.Type == TextNode {
			sb.WriteString(c.Text)
		}
	}
	return sb.String()
}

// isCSSStyleType mirrors style_element.cc:60 IsCSS: a <style> creates a
// CSS sheet only when its type attribute is absent/empty or "text/css".
func isCSSStyleType(n *Node) bool {
	t, _ := n.GetAttribute("type")
	return t == "" || strings.EqualFold(t, "text/css")
}

// UpdateActiveStyleSheets rebuilds the lists of style sheets of the document
// (d.Stylesheets) and of each connected shadow tree (TreeScope.Stylesheets):
// a candidate's sheet belongs to the tree scope it is in
// (StyleEngine::AddStyleSheetCandidateNode, core/css/style_engine.cc:448-461).
// Mirrors StyleEngine::UpdateActiveStyleSheets (core/css/style_engine.cc:
// 674-726 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *Document) UpdateActiveStyleSheets() {
	d.Stylesheets = styleSheetCandidates(d.Root, len(d.Stylesheets))
	for _, root := range d.ShadowRoots() {
		root.Stylesheets = styleSheetCandidates(root.RootNode(), len(root.Stylesheets))
	}
}

// styleSheetCandidates returns the sheets of the style sheet candidates in
// the tree under root, in tree order: each <style> element's TextFromChildren
// (StyleElement::CreateSheetOrModule, core/css/style_element.cc:190-283)
// and each <link rel=stylesheet>'s loaded sheet (Node.LinkStyle), @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. sizeHint is about how many there
// are.
//
// Every CSS <style> owns a sheet, an empty one too (StyleElement::Process,
// core/css/style_element.cc:163-190), so style.sheet and
// document.styleSheets see it. Each source names its owner element
// (StyleSheet::ownerNode) and carries the owner's media attribute as it is
// now (StyleElement::CreateSheetOrModule, style_element.cc:247-272;
// LinkStyle::NotifyFinished and ::Process, core/html/link_style.cc:103-105,
// :330-337), so a media change reaches the sheet at the next update. <template> subtrees are skipped: their
// content belongs to the template's unconnected content fragment
// (HTMLTemplateElement::content), so no candidate inside one is connected.
func styleSheetCandidates(root *Node, sizeHint int) []StylesheetSource {
	sheets := make([]StylesheetSource, 0, sizeHint)
	var collect func(n *Node)
	collect = func(n *Node) {
		if n.Type == ElementNode {
			switch n.TagName {
			case "template":
				return
			case "style":
				if isCSSStyleType(n) {
					media, _ := n.GetAttribute("media")
					sheets = append(sheets, StylesheetSource{Text: n.TextFromChildren(), Owner: n, Media: media})
				}
			case "link":
				if n.LinkStyle != nil {
					sheet := *n.LinkStyle
					sheet.Owner = n
					sheet.Media, _ = n.GetAttribute("media")
					sheets = append(sheets, sheet)
				}
			}
		}
		for _, c := range n.Children {
			collect(c)
		}
	}
	collect(root)
	return sheets
}
