package html

import (
	"fmt"
	gohtml "html"
	"net/url"
	"slices"
	"strings"
)

// CSSFetcher is a function that fetches CSS content from a URI.
// Used to support network-based stylesheet loading.
type CSSFetcher func(uri string) (string, error)

// ScriptFetcher is a function that fetches JavaScript source from a URI,
// used to support `<script src="...">` external scripts. Same shape as
// CSSFetcher since both resolve a same-origin-relative URI to file/network
// content; kept as a distinct named type (rather than reusing CSSFetcher)
// because the two resources are conceptually different fetch lists in
// Blink (ResourceFetcher::FetchCSSStyleSheet vs FetchScript /
// third_party/blink/renderer/core/loader/resource/script_resource.h).
type ScriptFetcher func(uri string) (string, error)

type Parser struct {
	tokenizer        *Tokenizer
	doc              *Document
	stack            []*Node       // Phase 2: Stack for tracking nested elements
	cssFetcher       CSSFetcher    // Optional fetcher for external stylesheets
	scriptFetcher    ScriptFetcher // Optional fetcher for external <script src> content
	fragmentMode     bool          // When true, <script> becomes a DOM node
	commentSeenInPre bool          // True when a comment has been seen inside a <pre> element
	isXML            bool          // True for XML/XHTML documents (governs <style> content rules)
	// xmlDocument is true for a document built as Blink's XMLDocumentParser
	// builds one: its elements are exactly the parsed ones, with no implied
	// html/head/body. louis14 uses it for SVG documents (ParseSVGDocument).
	xmlDocument bool
	// htmlElement, headElement and bodyElement are the document's html, head
	// and body once the tree builder has made them, from a tag or implied
	// (HTMLConstructionSite's open_elements_.HtmlElement(), head_ and
	// open_elements_.BodyElement()). Which of them exist, and which is the
	// current node, is the early insertion mode: see
	// processStartTagBeforeInBody.
	htmlElement, headElement, bodyElement *Node
	// textClosesHead is set when headElement came from defaultForBeforeHead
	// or from a self-closed <head/>, rather than from a <head> tag that
	// left it open: see the text case in Parse.
	textClosesHead bool
	// overrideInsertionTargets holds the shadow root nodes that take the
	// content of the open declarative <template>s
	// (HTMLTemplateElement::override_insertion_target_,
	// core/html/html_template_element.cc:112-115 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	overrideInsertionTargets map[*Node]*Node
}

func NewParser(html string) *Parser {
	return &Parser{
		tokenizer: NewTokenizer(html),
		doc:       NewDocument(),
		isXML:     looksLikeXML(html),
	}
}

func (p *Parser) Parse() (*Document, error) {
	// Phase 2: Initialize stack with root node
	p.stack = []*Node{p.doc.Root}

	for {
		token, err := p.tokenizer.NextToken()
		if err != nil {
			return nil, fmt.Errorf("tokenizer error: %w", err)
		}
		if token.Type == TokenEOF {
			break
		}

		switch token.Type {
		case TokenStartTag:
			// Special handling for <script> tags in normal mode: extract
			// raw content. In fragment mode, treat them as DOM nodes.
			if !p.fragmentMode {
				if token.TagName == "script" {
					content := p.tokenizer.ReadRawUntil("script")
					// HTML §4.12.1: only `type=""`, `type="text/javascript"`,
					// or a JavaScript MIME-type subset cause the script to
					// be executed. Other types (`text/html`,
					// `application/json`, …) are DATA blocks — they remain
					// in the DOM as inert `<script>` elements whose
					// textContent can be read by other scripts. The
					// effect-reference-feimage-003.html WPT reftest uses
					// `<script type="text/html" id="source">` as a template
					// container and copies its textContent via
					// document.getElementById; treating it as executable JS
					// drops the markup entirely and silently breaks the
					// test.
					typ := ""
					if t, ok := token.Attributes["type"]; ok {
						typ = strings.ToLower(strings.TrimSpace(t))
					}
					isExecutableJS := typ == "" || typ == "text/javascript" ||
						typ == "application/javascript" || typ == "application/ecmascript" ||
						typ == "text/ecmascript" || typ == "module"
					if isExecutableJS && !p.inTemplateContent() {
						// HTML5 §4.12.1: a `src` attribute makes this an
						// external script — Blink's HTMLScriptElement
						// fetches and runs the external resource INSTEAD OF
						// any inline text (third_party/blink/renderer/core/
						// html/script_runner.cc). Mirror that precedence:
						// src wins over inline content when both are
						// present (malformed markup, but match Blink).
						if src, ok := token.Attributes["src"]; ok && strings.TrimSpace(src) != "" {
							// src wins over inline content even when the
							// fetch fails (scriptFetcher nil, or the fetch
							// itself errors) — matching the comment above:
							// Blink never falls back to inline text for an
							// external script that 404s/fails to load.
							if p.scriptFetcher != nil {
								if fetched, err := p.scriptFetcher(strings.TrimSpace(src)); err == nil && strings.TrimSpace(fetched) != "" {
									p.doc.Scripts = append(p.doc.Scripts, fetched)
								}
							}
							continue
						}
						if strings.TrimSpace(content) != "" {
							p.doc.Scripts = append(p.doc.Scripts, content)
						}
						continue
					}
					// Non-JS `<script>`, or one that does not run — preserve as a DOM element with
					// its content as a text-node child so the JS engine can
					// read `.textContent`.
					node := &Node{
						Type:       ElementNode,
						TagName:    "script",
						Attributes: token.Attributes,
						Children:   make([]*Node, 0),
					}
					if content != "" {
						node.Children = append(node.Children, &Node{
							Type:    TextNode,
							Text:    content,
							RawText: content,
							Parent:  node,
						})
					}
					if parent := p.parentForStartTag(node); parent != nil {
						p.insertElement(node, parent)
					}
					continue
				}
			}

			// Auto-close <p> when a block-level element is encountered inside it
			if p.isBlockElement(token.TagName) {
				p.autoCloseP()
			}

			// HTML5 implied end tags: <li> closes an open <li>;
			// <dt>/<dd> close an open <dt>/<dd>.
			p.autoCloseListItem(token.TagName)

			// Table insertion modes: close an open cell/row/row group and
			// insert implied <tbody>/<tr>/<colgroup> (Blink HTMLTreeBuilder).
			p.processStartTagForTable(token.TagName)

			// Ruby: <rb>/<rtc>/<rt>/<rp> close the open ruby elements
			// before them (Blink HTMLTreeBuilder).
			p.processStartTagForRuby(token.TagName)

			// Create new element node
			node := &Node{
				Type:       ElementNode,
				TagName:    token.TagName,
				Attributes: token.Attributes,
				Children:   make([]*Node, 0),
			}

			// The element's parent: the current node, once html, head and
			// body are in place for it. nil for a start tag that makes no
			// element (a repeated html, head or body).
			parent := p.parentForStartTag(node)
			if parent == nil {
				continue
			}

			if !p.attachDeclarativeShadowRoot(node, parent) {
				p.insertElement(node, parent)
			}
			if node == p.headElement && token.SelfClosing {
				p.textClosesHead = true
			}

			if p.isTextOnlyElement(node, token.SelfClosing) {
				// <title> is RCDATA and <noscript>, scripting being on,
				// raw text: the content up to the end tag is the element's
				// text, never markup, and the element is never pushed
				// (HTMLTreeBuilder::ProcessGenericRCDATAStartTag and
				// ProcessGenericRawTextStartTag, html_tree_builder.cc:
				// 2964-2978; the title and noscript cases at :2935-2945
				// and :1087-1093 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). RCDATA has
				// character references; raw text does not.
				content := p.tokenizer.ReadRawUntil(token.TagName)
				if token.TagName == "title" {
					content = gohtml.UnescapeString(content)
				}
				node.AppendTextWithRaw(content, content)
				continue
			}

			if token.TagName == "style" {
				// <style> is a raw-text element (HTML §13.2.6.4.4 "in
				// head": generic raw text element parsing algorithm): its
				// content is one Text child, never tokenized as markup,
				// and the end tag is consumed with it, so the element is
				// never pushed. It stays in the DOM as an HTMLStyleElement
				// (placed above as head content, see isHeadElement) and
				// the author sheet is derived from it by
				// Document.UpdateActiveStyleSheets at the end of Parse —
				// Blink HTMLStyleElement::InsertedInto →
				// StyleElement::ProcessStyleSheet (core/html/
				// html_style_element.cc:71-82 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
				styleText := p.tokenizer.ReadRawUntil("style")
				if p.isXML {
					// In XML/XHTML, <style> content is element text, so the
					// XML processor strips whole comments — delimiters AND
					// the prose inside them — before the CSS parser ever
					// sees it. (In HTML, <style> is rawtext and only the
					// CDO/CDC `<!--`/`-->` delimiters are stripped by the
					// CSS tokenizer, leaving any prose between them.) Mirror
					// the XML processor so a `<!-- note -->` between two
					// rules can't contaminate the following selector.
					styleText = stripXMLComments(styleText)
				}
				styleText = stripCDATA(styleText)
				node.AppendTextWithRaw(styleText, styleText)
				continue
			}

			// Handle <meta name="viewport" content="width=...">, which only
			// the document tree's own meta sets, not one in a <template>
			// or in the shadow tree it declares
			// (HTMLMetaElement::ProcessContent,
			// core/html/html_meta_element.cc:673-675 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			if token.TagName == "meta" && !slices.ContainsFunc(p.stack, (*Node).IsHTMLTemplateElement) {
				if name, ok := token.Attributes["name"]; ok && strings.EqualFold(name, "viewport") {
					if content, ok := token.Attributes["content"]; ok {
						p.doc.ViewportWidth = parseViewportWidth(content)
					}
				}
			}

			// Handle <link rel="stylesheet">.
			if token.TagName == "link" {
				if rel, ok := token.Attributes["rel"]; ok {
					if strings.Contains(rel, "stylesheet") {
						if href, ok := token.Attributes["href"]; ok {
							if css := p.loadLinkStylesheet(href); css != "" {
								// External sheet — capture the href so the
								// CSS layer can derive per-sheet BaseDir
								// against the (possibly later-set)
								// doc.BaseDir, so url() refs inside resolve
								// against the sheet's own location rather
								// than the document's. The sheet hangs off
								// the element (HTMLLinkElement's LinkStyle)
								// and joins doc.Stylesheets in tree order
								// via UpdateActiveStyleSheets.
								node.LinkStyle = &StylesheetSource{
									Text: css,
									Href: href,
								}
							}
						}
					}
				}
			}

			// Check if this is a self-closing/void element
			// In XHTML, any element can be self-closing with /> syntax.
			// HTML has no such syntax: the flag is ignored on a non-void
			// element (HTML §13.2.5.40, non-void-html-element-start-tag-
			// with-trailing-solidus). louis14 honours it for every tag,
			// not knowing which of the two a document is, except on the
			// html, head and body of a document without an XML prolog,
			// which the insertion modes need open.
			if !p.isSelfClosing(token.TagName) && (!token.SelfClosing || p.staysOpenWhenSelfClosing(node)) {
				// Push onto stack to become new parent
				p.push(node)
			}

		case TokenComment:
			// HTML comment inside a <pre>: treat it as a child for the purpose of
			// the leading-newline strip rule. HTML5 §13.2.6.4.1 says to strip only
			// the first newline of a <pre> text node when the <pre> has no prior
			// children; a comment before the text counts as such a child.
			if p.isInsidePreformatted() {
				p.commentSeenInPre = true
			}

		case TokenText:
			// Add text to current parent
			// Use raw text (preserving whitespace) inside preformatted elements
			parent := p.currentParent()
			text := token.Text
			rawText := token.RawText
			if rawText != "" && p.isInsidePreformatted() {
				text = rawText
				// HTML spec: strip a single leading newline in <pre> elements.
				// This applies to the first text node immediately after the <pre> tag,
				// but only when no comment preceded the text (a comment acts as a
				// child, suppressing the strip — matching browsers and the WPT tests).
				if parent.TagName == "pre" && len(parent.Children) == 0 && !p.commentSeenInPre && len(text) > 0 && text[0] == '\n' {
					text = text[1:]
					rawText = text
				}
			}
			if text != "" {
				// Non-whitespace characters before the body imply it, and
				// whatever is missing before it (HTMLTreeBuilder::
				// ProcessCharacterBuffer's kInitialMode..kAfterHeadMode
				// cases, html_tree_builder.cc:2620-2666 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Whitespace stays
				// where it is met; Blink drops it before the head.
				//
				// Not ported: text met in a head that a <head> tag left open
				// stays in it, where kInHeadMode (:2645-2655) closes the
				// head and implies the body. An XHTML document served as
				// application/xhtml+xml keeps such text in its head
				// (Blink's XML parser implies nothing), and this parser is
				// not told the MIME type: it sees the same bytes either way
				// (css-color/t425-hsla-basic-a.xht has prose in its head).
				// An implied head is HTML's alone, and text closes it, as
				// it does a self-closed <head/>, which no XML document
				// leaves open. LOU-1088.
				//
				// A document with an XML prolog implies no body for text:
				// the text is the html element's child, after the head an
				// earlier tag implied, and a <body> tag that follows is
				// the body.
				if !p.xmlDocument && !p.fragmentMode && !isHTMLSpaceOnly(text) && (p.textClosesHead || !p.inHeadMode()) {
					if !p.isXML {
						p.defaultsBeforeInBody()
					} else if p.inHeadMode() {
						p.defaultForInHead()
					}
					parent = p.currentParent()
				}
				// Always store rawText so that CSS white-space:pre-wrap can restore
				// original spacing at layout time, even when set via stylesheet rules.
				p.insertionTarget(parent).AppendTextWithRaw(text, rawText)
			}

		case TokenEndTag:
			// Reset commentSeenInPre when leaving a <pre> element.
			if token.TagName == "pre" {
				p.commentSeenInPre = false
			}
			// Pop stack until we find the matching tag
			p.closeTag(token.TagName)
		}
	}

	if !p.fragmentMode {
		if !p.xmlDocument {
			p.processEndOfFile()
		}
		p.doc.UpdateActiveStyleSheets()
	}

	return p.doc, nil
}

// parentForStartTag returns the element node is inserted under: the current
// node, after the html, head and body its start tag implies have been made.
// nil when the start tag makes no element. An XML document implies nothing.
//
// Nor does a fragment: its tree builder starts in the insertion mode of the
// context element (HTMLTreeBuilder's fragment constructor →
// ResetInsertionModeAppropriately, html_tree_builder.cc:383-417,
// :1949-2005 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), where html, head
// and body tags make no element (InsertHTMLHtmlStartTagInBody,
// html_construction_site.cc:624-632; the body and head cases of
// ProcessStartTagForInBody, :795-805, :1177-1185). ParseFragment is given
// no context element: every fragment is parsed as "in body".
func (p *Parser) parentForStartTag(node *Node) *Node {
	switch {
	case p.xmlDocument:
		return p.currentParent()
	case p.fragmentMode:
		if isHTMLHeadOrBodyTag(node.TagName) && !p.repeatedTagIsAnElement() {
			return nil
		}
		return p.currentParent()
	}
	return p.processStartTagBeforeInBody(node)
}

// isHTMLHeadOrBodyTag reports the three tags whose elements the tree
// builder makes once.
func isHTMLHeadOrBodyTag(tag string) bool {
	return tag == "html" || tag == "head" || tag == "body"
}

// repeatedTagIsAnElement reports whether an html, head or body start tag
// met "in body" is inserted like any other element instead of being
// merged or dropped: in an XML document, and under a foreign (SVG or
// MathML) element, <foreignObject> content included.
//
// The second is not Blink's rule for an HTML document: there the tags
// break out of foreign content, or are met in an integration point, and
// merge (Chrome 157 merges <svg><foreignObject><body class=…> onto the
// document's body). It is XML's, and XHTML and SVG documents reach this
// parser as bytes without their MIME type (LOU-1088): a nested
// <foreignObject><body xmlns=…> is real markup there and common in tests.
func (p *Parser) repeatedTagIsAnElement() bool {
	if p.isXML {
		return true
	}
	for _, n := range p.stack {
		if n.Type == ElementNode && n.NamespaceURI() != XHTMLNamespaceURI {
			return true
		}
	}
	return false
}

// staysOpenWhenSelfClosing reports whether node is the html, head or body
// of a document that is not XML: see the push in Parse.
func (p *Parser) staysOpenWhenSelfClosing(node *Node) bool {
	return !p.isXML && !p.xmlDocument &&
		(node == p.htmlElement || node == p.headElement || node == p.bodyElement)
}

// isTextOnlyElement reports whether node, just inserted, takes everything
// up to its end tag as text: an HTML <title> or <noscript> outside an XML
// document. selfClosing is the start tag's flag, which an XHTML document
// without a prolog uses for an empty element.
func (p *Parser) isTextOnlyElement(node *Node, selfClosing bool) bool {
	return (node.TagName == "title" || node.TagName == "noscript") &&
		!selfClosing && !p.isXML && node.NamespaceURI() == XHTMLNamespaceURI
}

// isHTMLSpaceOnly reports whether s is HTML whitespace throughout (space,
// tab, LF, FF, CR): what the tree builder's SkipLeadingWhitespace and
// TakeLeadingWhitespace take. A no-break space is not.
func isHTMLSpaceOnly(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isHTMLSpace(s[i]) {
			return false
		}
	}
	return true
}

// processStartTagBeforeInBody runs node's start tag through the insertion
// modes that come before "in body" and returns the element node is inserted
// under, or nil when the tag makes no element. It mirrors the kInitialMode
// to kAfterHeadMode cases of HTMLTreeBuilder::ProcessStartTag
// (core/html/parser/html_tree_builder.cc:1396-1475 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), each of which falls through to
// the next after its DefaultFor…:
//
//   - before html (:1403-1411): an html tag is the document element; any
//     other implies one.
//   - before head (:1412-1424): a head tag is the head; any other implies
//     one. A second html tag adds its attributes to the first.
//   - in head (:1425-1430, ProcessStartTagForInHead :2914-2962): head
//     content goes in; a head tag is ignored; any other closes the head.
//   - after head (:1431-1469): a body tag is the body; head content goes
//     back into the head; a head tag is ignored; any other implies a body.
//
// Past those, "in body" and every later mode: a repeated html or body tag
// adds its attributes to the element (ProcessHtmlStartTagForInBody
// :1708-1715; ProcessStartTagForInBody :795-805) and a head tag is ignored
// (:1177-1185), unless repeatedTagIsAnElement.
//
// louis14 keeps no mode state (see insertionMode): the mode is which of
// html, head and body exist and which one is the current node.
//
// Not ported: <frameset> after the head (:1442-1445) implies a body here,
// as it did; and whitespace is kept where Blink drops it before the head.
func (p *Parser) processStartTagBeforeInBody(node *Node) *Node {
	tag := node.TagName
	if p.htmlElement == nil { // kInitialMode, kBeforeHTMLMode
		if tag == "html" {
			p.htmlElement = node
			return p.doc.Root
		}
		p.defaultForBeforeHTML()
	}
	if p.inBeforeHeadMode() {
		switch tag {
		case "html":
			mergeAttributesIntoElement(node.Attributes, p.htmlElement)
			return nil
		case "head":
			p.headElement = node
			return p.htmlElement
		}
		p.defaultForBeforeHead()
	}
	if p.inHeadMode() {
		switch {
		case tag == "html":
			mergeAttributesIntoElement(node.Attributes, p.htmlElement)
			return nil
		case tag == "head":
			return nil
		case isHeadElement(tag):
			return p.headElement
		}
		p.defaultForInHead()
	}
	if p.inAfterHeadMode() {
		switch {
		case tag == "html":
			mergeAttributesIntoElement(node.Attributes, p.htmlElement)
			return nil
		case tag == "body":
			p.bodyElement = node
			return p.htmlElement
		case tag == "head":
			return nil
		case isHeadElement(tag) && tag != "noscript": // :1445-1461
			return p.headElement
		}
		p.defaultForAfterHead()
	}
	if !isHTMLHeadOrBodyTag(tag) || p.repeatedTagIsAnElement() {
		return p.currentParent()
	}
	switch {
	case p.inScopeCommon(isTemplateScopeMarker, "template") >= 0:
		// HasTemplateInHTMLScope (:797-802, :1708-1711).
		return nil
	case tag == "html":
		mergeAttributesIntoElement(node.Attributes, p.htmlElement)
		return nil
	case tag == "body" && p.bodyElement != nil:
		mergeAttributesIntoElement(node.Attributes, p.bodyElement)
		return nil
	case tag == "head":
		return nil
	}
	return p.currentParent()
}

// defaultsBeforeInBody leaves the tree builder "in body" for
// non-whitespace characters: every DefaultFor… from the current mode on, as
// ProcessCharacterBuffer falls through them.
func (p *Parser) defaultsBeforeInBody() {
	if p.htmlElement == nil {
		p.defaultForBeforeHTML()
	}
	if p.inBeforeHeadMode() {
		p.defaultForBeforeHead()
	}
	if p.inHeadMode() {
		p.defaultForInHead()
	}
	if p.inAfterHeadMode() {
		p.defaultForAfterHead()
	}
}

// inBeforeHeadMode, inHeadMode and inAfterHeadMode report the insertion
// mode (kBeforeHeadMode, kInHeadMode, kAfterHeadMode) from the open
// elements: the html element is the current node before the head exists
// and again between the head and the body, and the head is the current
// node in between. The body, once made, is never popped.
func (p *Parser) inBeforeHeadMode() bool {
	return p.headElement == nil && p.currentParent() == p.htmlElement
}

func (p *Parser) inHeadMode() bool {
	return p.currentParent() == p.headElement
}

func (p *Parser) inAfterHeadMode() bool {
	return p.headElement != nil && p.bodyElement == nil && p.currentParent() == p.htmlElement
}

// processEndOfFile implies the html, head and body the document ends
// without: HTMLTreeBuilder::ProcessEndOfFile's fall-through from
// kInitialMode to kAfterHeadMode (html_tree_builder.cc:2781-2798 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Elements still open are
// closed first, as the in-head-noscript and text modes pop theirs
// (:2812-2815, :2841-2855).
func (p *Parser) processEndOfFile() {
	if p.htmlElement == nil {
		p.defaultForBeforeHTML()
	}
	if p.headElement == nil {
		p.popUntilHTMLElement()
		p.defaultForBeforeHead()
	}
	if p.bodyElement == nil {
		p.popUntilHTMLElement()
		p.defaultForAfterHead()
	}
}

// popUntilHTMLElement pops the open elements above the html element,
// leaving it the current node.
func (p *Parser) popUntilHTMLElement() {
	for len(p.stack) > 1 && p.currentParent() != p.htmlElement {
		p.pop()
	}
}

// defaultForBeforeHTML implies the html element: HTMLTreeBuilder::
// DefaultForBeforeHTML (html_tree_builder.cc:2871-2875 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *Parser) defaultForBeforeHTML() {
	p.htmlElement = p.insertImpliedElement("html", p.doc.Root)
}

// defaultForBeforeHead implies the head: HTMLTreeBuilder::
// DefaultForBeforeHead (html_tree_builder.cc:2877-2880, same SHA).
func (p *Parser) defaultForBeforeHead() {
	p.headElement = p.insertImpliedElement("head", p.htmlElement)
	p.textClosesHead = true
}

// defaultForInHead closes the head, the current node: HTMLTreeBuilder::
// DefaultForInHead (html_tree_builder.cc:2882-2885, same SHA).
func (p *Parser) defaultForInHead() {
	p.pop()
}

// defaultForAfterHead implies the body: HTMLTreeBuilder::
// DefaultForAfterHead (html_tree_builder.cc:2892-2896, same SHA).
func (p *Parser) defaultForAfterHead() {
	p.bodyElement = p.insertImpliedElement("body", p.htmlElement)
}

// insertImpliedElement appends a new, attribute-less tag element to parent
// and makes it the current node.
func (p *Parser) insertImpliedElement(tag string, parent *Node) *Node {
	node := &Node{
		Type:       ElementNode,
		TagName:    tag,
		Attributes: map[string]string{},
		Children:   make([]*Node, 0),
	}
	parent.AddChild(node)
	p.push(node)
	return node
}

// mergeAttributesIntoElement gives element the attributes it does not have
// yet: HTMLConstructionSite::MergeAttributesFromTokenIntoElement
// (core/html/parser/html_construction_site.cc:605-622 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func mergeAttributesIntoElement(attributes map[string]string, element *Node) {
	for name, value := range attributes {
		if _, has := element.Attributes[name]; !has {
			if element.Attributes == nil {
				element.Attributes = map[string]string{}
			}
			element.Attributes[name] = value
		}
	}
}

// currentParent returns the current parent node (top of stack)
func (p *Parser) currentParent() *Node {
	if len(p.stack) == 0 {
		return p.doc.Root
	}
	return p.stack[len(p.stack)-1]
}

// push adds a node to the stack
func (p *Parser) push(node *Node) {
	p.stack = append(p.stack, node)
}

// pop removes the top node from the stack
func (p *Parser) pop() *Node {
	if len(p.stack) == 0 {
		return nil
	}
	node := p.stack[len(p.stack)-1]
	p.stack = p.stack[:len(p.stack)-1]
	return node
}

// isSelfClosing returns true for void/self-closing HTML elements
func (p *Parser) isSelfClosing(tagName string) bool {
	selfClosingTags := map[string]bool{
		"br": true, "hr": true, "img": true, "input": true,
		"meta": true, "link": true, "area": true, "base": true,
		"col": true, "embed": true, "param": true, "source": true,
		"track": true, "wbr": true,
	}
	return selfClosingTags[tagName]
}

// isHeadElement reports whether a tagName start tag is head content: one
// HTMLTreeBuilder::ProcessStartTagForInHead inserts (html_tree_builder.cc:
// 2914-2962 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's list also
// has basefont, bgsound and noframes, which louis14's tree builder does not
// treat as head content.
func isHeadElement(tagName string) bool {
	switch tagName {
	case "meta", "title", "link", "base", "noscript", "style", "script", "template":
		return true
	}
	return false
}

// closeTag pops the stack until the matching tag is found and closed
func (p *Parser) closeTag(tagName string) {
	// Per HTML5 §12.2.6: </html> and </body> end tags should not actually
	// remove the element from the stack in most contexts. Ignoring them
	// prevents malformed HTML (e.g. </html> appearing before </head>)
	// from orphaning subsequent content.
	if tagName == "html" || tagName == "body" {
		return
	}
	// Table-structure end tags act only when the element is in table scope
	// (ProcessEndTagForInTable / InTableBody / InRow / InCell,
	// html_tree_builder.cc:2007-2117, :2319-2345 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); popping through it also
	// covers CloseTheCell and the fake </tr> those modes issue first. Any
	// other end tag never pops past a cell, caption or table: those are
	// scope markers for "has an element in scope" (IsScopeMarkerTag,
	// html_element_stack.cc:47-56) and special elements for
	// ProcessAnyOtherEndTagForInBody (html_tree_builder.cc:1730) @ the same
	// SHA. Unmatched end tags are ignored.
	// </template> goes to the innermost open template, whatever is open in
	// it (ProcessTemplateEndTag, html_tree_builder.cc:1248-1270 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	marker := isCellOrTableScopeMarker
	if tagName == "template" {
		marker = isTemplateScopeMarker
	} else if tagName == "caption" || tagName == "colgroup" || tagName == "tr" || tagName == "table" ||
		isTableCellContextTag(tagName) || isTableBodyContextTag(tagName) {
		marker = isTableScopeMarker
	}
	if i := p.inScopeCommon(marker, tagName); i >= 0 {
		p.popUntilPopped(i)
	}
}

// insertionMode is the subset of Blink's HTMLTreeBuilder::InsertionMode
// (core/html/parser/html_tree_builder.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) that the table start-tag rules
// distinguish. louis14's tree builder keeps no explicit mode state: the mode
// is recomputed from the stack of open elements on demand, exactly as
// ResetInsertionModeAppropriately does (html_tree_builder.cc:1949-2005 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Every non-table mode collapses
// to inOtherMode, where the table rules do not apply.
type insertionMode int

const (
	inOtherMode insertionMode = iota
	inTableMode
	inCaptionMode
	inColumnGroupMode
	inTableBodyMode
	inRowMode
	inCellMode
)

// resetInsertionModeAppropriately mirrors HTMLTreeBuilder::
// ResetInsertionModeAppropriately (html_tree_builder.cc:1949-2005 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), restricted to the table
// modes: the nearest table-structure element on the stack picks the mode;
// template/head/body/html (or reaching the document root) means a non-table
// mode. Only HTML-namespace items count (item->IsHTMLNamespace()).
func (p *Parser) resetInsertionModeAppropriately() insertionMode {
	for i := len(p.stack) - 1; i >= 1; i-- {
		n := p.stack[i]
		if n.NamespaceURI() != XHTMLNamespaceURI {
			continue
		}
		switch n.TagName {
		case "td", "th":
			return inCellMode
		case "tr":
			return inRowMode
		case "tbody", "thead", "tfoot":
			return inTableBodyMode
		case "caption":
			return inCaptionMode
		case "colgroup":
			return inColumnGroupMode
		case "table":
			return inTableMode
		case "template", "head", "body", "frameset", "html":
			return inOtherMode
		}
	}
	return inOtherMode
}

func isTableCellContextTag(tag string) bool { return tag == "td" || tag == "th" } // TABLE_CELL_CONTEXT_CASES
func isTableBodyContextTag(tag string) bool {
	return tag == "tbody" || tag == "thead" || tag == "tfoot" // TABLE_BODY_CONTEXT_CASES
}
func isCaptionColOrColgroupTag(tag string) bool {
	return tag == "caption" || tag == "col" || tag == "colgroup" // CAPTION_COL_OR_COLGROUP_CASES
}

// isTableStructureTag reports the start tags that end an open cell or row:
// the union of the case labels at html_tree_builder.cc:1557-1559 / 1573-1576
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func isTableStructureTag(tag string) bool {
	return isCaptionColOrColgroupTag(tag) || isTableCellContextTag(tag) ||
		tag == "tr" || isTableBodyContextTag(tag)
}

// Scope markers, html_element_stack.cc:94-136 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b (HTML namespace only). The
// parse root (stack[0]) stands in for html where none is open: in a
// fragment and in an XML document.
func isTableScopeMarker(n *Node) bool {
	return n.NamespaceURI() == XHTMLNamespaceURI &&
		(n.TagName == "html" || n.TagName == "table" || n.TagName == "template")
}
func isTableBodyScopeMarker(n *Node) bool {
	return n.NamespaceURI() == XHTMLNamespaceURI && (n.TagName == "html" ||
		isTableBodyContextTag(n.TagName) || n.TagName == "template")
}
func isTableRowScopeMarker(n *Node) bool {
	return n.NamespaceURI() == XHTMLNamespaceURI &&
		(n.TagName == "html" || n.TagName == "tr" || n.TagName == "template")
}

// popUntil pops open elements until the current node satisfies marker or
// only the document root remains. Shared body of HTMLElementStack::
// PopUntilTableScopeMarker / PopUntilTableBodyScopeMarker /
// PopUntilTableRowScopeMarker (html_element_stack.cc:243-259 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *Parser) popUntil(marker func(*Node) bool) {
	for len(p.stack) > 1 && !marker(p.currentParent()) {
		p.pop()
	}
}

// inScopeCommon mirrors HTMLElementStack's InScopeCommon template
// (html_element_stack.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the
// index of the topmost open element named one of tags, searching down to the
// first element satisfying marker (inclusive), or -1.
func (p *Parser) inScopeCommon(marker func(*Node) bool, tags ...string) int {
	for i := len(p.stack) - 1; i >= 1; i-- {
		n := p.stack[i]
		for _, t := range tags {
			if n.TagName == t {
				return i
			}
		}
		if marker(n) {
			return -1
		}
	}
	return -1
}

// inTableScope mirrors HTMLElementStack::InTableScope
// (html_element_stack.cc:484-491 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *Parser) inTableScope(tags ...string) int {
	return p.inScopeCommon(isTableScopeMarker, tags...)
}

// isCellOrTableScopeMarker is the table-related subset of IsScopeMarkerTag
// (html_element_stack.cc:47-56 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// that bounds non-table end tags, and the template.
func isCellOrTableScopeMarker(n *Node) bool {
	return n.NamespaceURI() == XHTMLNamespaceURI &&
		(isTableCellContextTag(n.TagName) || n.TagName == "caption" || n.TagName == "table" ||
			n.TagName == "template")
}

// isTemplateScopeMarker is the scope marker of HTMLElementStack::
// HasTemplateInHTMLScope (html_element_stack.cc:497-499 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isTemplateScopeMarker(n *Node) bool {
	return n.NamespaceURI() == XHTMLNamespaceURI && n.TagName == "html"
}

// popUntilPopped pops open elements through stack[i] (HTMLElementStack::
// PopUntilPopped, after the caller located the element).
func (p *Parser) popUntilPopped(i int) {
	p.stack = p.stack[:i]
}

// processFakeStartTag inserts an implied element (no attributes) as the
// current node — HTMLTreeBuilder::ProcessFakeStartTag
// (html_tree_builder.cc:599 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), used
// for the implied <tbody>, <tr> and <colgroup>.
func (p *Parser) processFakeStartTag(tag string) {
	node := &Node{Type: ElementNode, TagName: tag, Attributes: map[string]string{}, Children: make([]*Node, 0)}
	p.insertElement(node, p.currentParent())
	p.push(node)
}

// closeTheCell mirrors HTMLTreeBuilder::CloseTheCell
// (html_tree_builder.cc:1304-1314 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// the fake </td> or </th> pops through the open cell
// (ProcessEndTagForInCell, :2096-2107), leaving the row as current node.
func (p *Parser) closeTheCell() bool {
	i := p.inTableScope("td", "th")
	if i < 0 {
		return false
	}
	p.popUntilPopped(i)
	return true
}

// processTrEndTagForInRow mirrors HTMLTreeBuilder::ProcessTrEndTagForInRow
// (html_tree_builder.cc:2306-2317 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *Parser) processTrEndTagForInRow() bool {
	if p.inTableScope("tr") < 0 {
		return false
	}
	p.popUntil(isTableRowScopeMarker)
	p.pop() // the <tr>
	return true
}

// processStartTagForTable runs the table insertion modes' start-tag rules
// for tag before the generic insertion path inserts it as the current
// node. It mirrors the kInTableMode / kInCaptionMode / kInColumnGroupMode /
// kInTableBodyMode / kInRowMode / kInCellMode arms of
// HTMLTreeBuilder::ProcessStartTag (html_tree_builder.cc:1497-1590 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) plus ProcessStartTagForInTable
// (:1316-1393). Blink's "reprocess the token" (ProcessStartTag(token) after a
// mode change) is the loop's continue; returning lets the caller insert the
// element.
//
// Not modelled: foster parenting of non-table content inside a table (the
// RedirectToFosterParentGuard at :1392) and the active-formatting-element
// markers; such content stays where louis14 already puts it (the current
// node). XML documents are parsed by Blink's XMLDocumentParser, not the
// HTML tree builder, so none of this applies to them.
func (p *Parser) processStartTagForTable(tag string) {
	if p.isXML {
		return
	}
	// Tokens in foreign content bypass the insertion modes
	// (HTMLTreeBuilder::ProcessToken → ProcessTokenInForeignContent). The
	// loop below only pops or inserts HTML elements, so this holds for
	// every reprocess iteration.
	if p.processTokenInForeignContent(tag) {
		return
	}
	for {
		switch p.resetInsertionModeAppropriately() {
		case inCellMode: // :1571-1590
			if !isTableStructureTag(tag) || !p.closeTheCell() {
				return
			}
		case inRowMode: // :1548-1570
			switch {
			case isTableCellContextTag(tag):
				p.popUntil(isTableRowScopeMarker)
				return
			case tag == "tr" || isCaptionColOrColgroupTag(tag) || isTableBodyContextTag(tag):
				if !p.processTrEndTagForInRow() {
					return
				}
			default:
				if !p.processStartTagForInTable(tag) {
					return
				}
			}
		case inTableBodyMode: // :1516-1547
			switch {
			case tag == "tr":
				p.popUntil(isTableBodyScopeMarker)
				return
			case isTableCellContextTag(tag):
				p.popUntil(isTableBodyScopeMarker) // ProcessFakeStartTag(kTr) → the tr arm
				p.processFakeStartTag("tr")
			case isCaptionColOrColgroupTag(tag) || isTableBodyContextTag(tag):
				if p.inTableScope("tbody", "thead", "tfoot") < 0 {
					return
				}
				p.popUntil(isTableBodyScopeMarker)
				p.pop() // ProcessFakeEndTag(current table body)
			default:
				if !p.processStartTagForInTable(tag) {
					return
				}
			}
		case inCaptionMode: // :1478-1489 → ProcessCaptionEndTagForInCaption
			i := p.inTableScope("caption")
			if !isTableStructureTag(tag) || i < 0 {
				return
			}
			p.popUntilPopped(i)
		case inColumnGroupMode: // :1496-1515 → ProcessColgroupEndTagForInColumnGroup
			if tag == "col" || tag == "template" || p.currentParent().TagName != "colgroup" {
				return
			}
			p.pop()
		case inTableMode:
			if !p.processStartTagForInTable(tag) {
				return
			}
		default:
			return
		}
	}
}

// processStartTagForInTable mirrors HTMLTreeBuilder::ProcessStartTagForInTable
// (html_tree_builder.cc:1316-1393 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// It reports whether the token must be reprocessed in the new mode.
func (p *Parser) processStartTagForInTable(tag string) bool {
	switch {
	case tag == "caption" || tag == "colgroup" || isTableBodyContextTag(tag):
		p.popUntil(isTableScopeMarker)
		return false
	case tag == "col":
		p.popUntil(isTableScopeMarker) // ProcessFakeStartTag(kColgroup) → the colgroup arm
		p.processFakeStartTag("colgroup")
		return true
	case isTableCellContextTag(tag) || tag == "tr":
		p.popUntil(isTableScopeMarker) // ProcessFakeStartTag(kTbody) → the tbody arm
		p.processFakeStartTag("tbody")
		return true
	case tag == "table":
		// ProcessTableEndTagForInTable (:2319-2328): a <table> start tag in
		// table context closes the open table.
		i := p.inTableScope("table")
		if i < 0 {
			return false
		}
		p.popUntilPopped(i)
		return true
	}
	return false
}

// processTokenInForeignContent reports whether the start tag tag is handled
// by the foreign-content rules instead of the insertion modes: the current
// node is a non-HTML element and
// blink::HTMLTreeBuilder::ShouldProcessTokenInForeignContent holds
// (third_party/blink/renderer/core/html/parser/html_tree_builder.cc:2994-3023
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the test
// blink::HTMLTreeBuilder::ConstructTree makes before ProcessToken (:469-472).
func (p *Parser) processTokenInForeignContent(tag string) bool {
	cur := p.currentParent()
	return cur.Type == ElementNode && cur.NamespaceURI() != XHTMLNamespaceURI &&
		shouldProcessTokenInForeignContent(tag, cur)
}

// processStartTagForRuby ports the rb/rtc and rt/rp cases of
// blink::HTMLTreeBuilder::ProcessStartTagForInBody
// (third_party/blink/renderer/core/html/parser/html_tree_builder.cc:1154-1172
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): when a ruby element is in
// scope, <rb> and <rtc> generate implied end tags, and <rt> and <rp>
// generate them with rtc excluded, so they stay inside an open <rtc>. The
// caller then inserts the element (InsertHTMLElement). The ParseError calls
// are not modelled: louis14 reports no parse errors.
//
// XML documents are built by blink::XMLDocumentParser, not the HTML tree
// builder, and tokens in foreign content bypass the insertion modes; neither
// reaches this rule.
func (p *Parser) processStartTagForRuby(tag string) {
	var excludeRTC bool
	switch tag {
	case "rb", "rtc":
	case "rt", "rp":
		excludeRTC = true
	default:
		return
	}
	if p.isXML || p.processTokenInForeignContent(tag) || !p.inScope("ruby") {
		return
	}
	if excludeRTC {
		p.generateImpliedEndTagsWithExclusion("rtc")
	} else {
		p.generateImpliedEndTags()
	}
}

// hasImpliedEndTag ports blink's static HasImpliedEndTag
// (third_party/blink/renderer/core/html/parser/html_construction_site.cc:111-127
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the HTML elements whose end
// tag "generate implied end tags" supplies.
func hasImpliedEndTag(n *Node) bool {
	if n.Type != ElementNode {
		return false
	}
	switch n.TagName {
	case "dd", "dt", "li", "option", "optgroup", "p", "rb", "rp", "rt", "rtc":
		return n.NamespaceURI() == XHTMLNamespaceURI
	}
	return false
}

// generateImpliedEndTags ports
// blink::HTMLConstructionSite::GenerateImpliedEndTags
// (third_party/blink/renderer/core/html/parser/html_construction_site.cc:1547-1550
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *Parser) generateImpliedEndTags() {
	for hasImpliedEndTag(p.currentParent()) {
		p.pop()
	}
}

// generateImpliedEndTagsWithExclusion ports
// blink::HTMLConstructionSite::GenerateImpliedEndTagsWithExclusion
// (third_party/blink/renderer/core/html/parser/html_construction_site.cc:1540-1545
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): as generateImpliedEndTags,
// but stops at a current node that is the HTML element named name.
func (p *Parser) generateImpliedEndTagsWithExclusion(name string) {
	for cur := p.currentParent(); hasImpliedEndTag(cur) && cur.TagName != name; cur = p.currentParent() {
		p.pop()
	}
}

// isScopeMarker ports blink's IsScopeMarker
// (third_party/blink/renderer/core/html/parser/html_element_stack.cc:76-82
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the boundary of "has an
// element in scope": IsScopeMarkerTag (:47-56) for HTML elements and
// IsScopeMarkerNonHTML (:63-74) for MathML mi/mo/mn/ms/mtext/annotation-xml
// and SVG foreignObject/desc/title. The document-fragment case is not
// modelled: louis14 has no fragment stack item. Tag names arrive lowercased
// from the tokenizer, so SVG's foreignObject is "foreignobject".
func isScopeMarker(n *Node) bool {
	switch n.NamespaceURI() {
	case XHTMLNamespaceURI:
		switch n.TagName {
		case "caption", "applet", "html", "marquee", "object", "table", "td", "template", "th", "select":
			return true
		}
	case MathMLNamespaceURI:
		return isMathMLTextIntegrationPoint(n) || n.TagName == "annotation-xml"
	case SVGNamespaceURI:
		switch n.TagName {
		case "foreignobject", "desc", "title":
			return true
		}
	}
	return false
}

// inScope ports blink::HTMLElementStack::InScope
// (third_party/blink/renderer/core/html/parser/html_element_stack.cc:476-478
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): whether an HTML element
// named tag is open with no scope marker above it. InScopeCommon (:419-431)
// matches HTML-namespace elements only; louis14's inScopeCommon matches by
// name alone because closeTag also uses it for foreign end tags, so the
// namespace is checked here.
func (p *Parser) inScope(tag string) bool {
	i := p.inScopeCommon(isScopeMarker, tag)
	return i >= 0 && p.stack[i].NamespaceURI() == XHTMLNamespaceURI
}

// autoCloseP closes an open <p> element if one is on the stack
func (p *Parser) autoCloseP() {
	for i := len(p.stack) - 1; i >= 1; i-- {
		if p.stack[i].TagName == "p" {
			p.stack = p.stack[:i]
			return
		}
		// Don't close past block-level containers, or out of a template
		if p.isBlockElement(p.stack[i].TagName) || p.stack[i].TagName == "template" {
			return
		}
	}
}

// autoCloseListItem implements the HTML5 "in body" implied end tags for
// list items and definition list items (§13.2.6.4.7): a new <li> start tag
// closes any open <li> up to the nearest list container (ol/ul/menu — the
// "list item scope" boundary), and a new <dt>/<dd> closes any open <dt>/<dd>
// up to the nearest <dl>. Without this, `<li>a<li>b` nests b inside a,
// corrupting list-item counter scoping and box nesting.
func (p *Parser) autoCloseListItem(tagName string) {
	var closes func(string) bool
	var boundary func(string) bool
	switch tagName {
	case "li":
		closes = func(t string) bool { return t == "li" }
		boundary = func(t string) bool { return t == "ol" || t == "ul" || t == "menu" }
	case "dt", "dd":
		closes = func(t string) bool { return t == "dt" || t == "dd" }
		boundary = func(t string) bool { return t == "dl" }
	default:
		return
	}
	for i := len(p.stack) - 1; i >= 1; i-- {
		t := p.stack[i].TagName
		if closes(t) {
			p.stack = p.stack[:i]
			return
		}
		if boundary(t) || t == "template" {
			return
		}
	}
}

// isInsidePreformatted returns true if the current parse position is inside
// a preformatted element (<pre>, <xmp>, <listing>) where whitespace should be preserved.
func (p *Parser) isInsidePreformatted() bool {
	for i := len(p.stack) - 1; i >= 0; i-- {
		switch p.stack[i].TagName {
		case "pre", "xmp", "listing", "textarea":
			return true
		}
	}
	return false
}

// isBlockElement returns true for elements that auto-close <p>
func (p *Parser) isBlockElement(tagName string) bool {
	switch tagName {
	case "address", "article", "aside", "blockquote", "details", "dialog",
		"dd", "div", "dl", "dt", "fieldset", "figcaption", "figure",
		"footer", "form", "h1", "h2", "h3", "h4", "h5", "h6",
		"header", "hgroup", "hr", "li", "main", "nav", "ol",
		"p", "pre", "section", "table", "ul":
		return true
	}
	return false
}

// loadLinkStylesheet loads CSS from a data URI href or via the CSS fetcher.
// @import resolution is deferred to CSS-parse time (pkg/css/at_import.go)
// so each imported sheet's URL identity survives into its own ParserContext.
func (p *Parser) loadLinkStylesheet(href string) string {
	href = strings.TrimSpace(href)
	if strings.HasPrefix(href, "data:text/css,") {
		encoded := href[len("data:text/css,"):]
		decoded, err := url.PathUnescape(encoded)
		if err != nil {
			return encoded
		}
		return decoded
	}
	if p.cssFetcher != nil {
		if css, err := p.cssFetcher(href); err == nil {
			return css
		}
	}
	return ""
}

func Parse(html string) (*Document, error) {
	parser := NewParser(html)
	return parser.Parse()
}

// ParseSVGDocument parses an SVG resource into an SVG document whose
// document element is the root <svg>, as Blink builds an SVGImage's
// document with XMLDocument::CreateSVG and the XML document parser
// (SVGImage::DataChanged, core/svg/graphics/svg_image.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Interim: louis14 has no XML
// tree builder, so this runs the HTML parser in XML mode with no implied
// html/head/body (xmlDocument); its other HTML tree-building rules still
// apply. Scripts are collected into Document.Scripts, never run here.
func ParseSVGDocument(content string) (*Document, error) {
	parser := NewParser(content)
	parser.isXML, parser.xmlDocument = true, true
	return parser.Parse()
}

// ParseWithFetcher parses HTML and uses the provided fetcher to load external
// stylesheets referenced by <link rel="stylesheet"> tags. The same fetcher is
// stamped onto the resulting Document.CSSResourceFetcher so the pkg/css layer
// can resolve @import targets at CSS-parse time.
func ParseWithFetcher(htmlContent string, cssFetcher CSSFetcher) (*Document, error) {
	return ParseWithScriptFetcher(htmlContent, cssFetcher, nil)
}

// ParseWithScriptFetcher is ParseWithFetcher plus a fetcher for external
// `<script src="...">` content. scriptFetcher may be nil, in which case
// external scripts are silently skipped (same as before this function
// existed) — mirrors Blink's ScriptLoader, which no-ops a script load that
// the ResourceFetcher cannot resolve rather than failing the parse.
func ParseWithScriptFetcher(htmlContent string, cssFetcher CSSFetcher, scriptFetcher ScriptFetcher) (*Document, error) {
	parser := NewParser(htmlContent)
	parser.cssFetcher = cssFetcher
	parser.scriptFetcher = scriptFetcher
	doc, err := parser.Parse()
	if doc != nil {
		doc.CSSResourceFetcher = cssFetcher
	}
	return doc, err
}

// ParseFragment parses an HTML fragment string and returns detached child nodes.
// Unlike Parse, <script> tags become DOM nodes instead of being extracted
// into Document.Scripts (<style> is a DOM node in both modes).
//
// A fragment has no html, head or body of its own (HTML §13.4 "Parsing
// HTML fragments"): its nodes are the direct children of the parse root,
// leading whitespace included. See parentForStartTag.
func ParseFragment(htmlContent string) ([]*Node, error) {
	parser := NewParser(htmlContent)
	parser.fragmentMode = true
	doc, err := parser.Parse()
	if err != nil {
		return nil, err
	}
	rootChildren := doc.Root.Children
	// Detach from the parse root so adopters own the nodes outright.
	children := make([]*Node, len(rootChildren))
	copy(children, rootChildren)
	for _, child := range children {
		child.Parent = nil
	}
	doc.Root.Children = nil
	return children, nil
}

// parseViewportWidth extracts the width value from a viewport meta content string.
// e.g. "width=1120, initial-scale=1" → 1120. Returns 0 if not found or not numeric.
func parseViewportWidth(content string) int {
	for _, part := range strings.Split(content, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(strings.ToLower(part), "width=") {
			val := strings.TrimSpace(part[6:])
			if val == "device-width" {
				return 0 // ignore device-width
			}
			var w int
			if _, err := fmt.Sscanf(val, "%d", &w); err == nil && w > 0 {
				return w
			}
		}
	}
	return 0
}

// looksLikeXML reports whether the document is XML/XHTML, mirroring Blink's
// choice of XMLDocumentParser (for `application/xhtml+xml`) over
// HTMLDocumentParser. louis14's parse entry points receive only the byte
// stream, not a MIME type, so we key off the definitive in-band XML signal:
// an `<?xml …?>` prolog, which is only legal at the very start of an XML
// document (XML 1.0 §2.8) and never appears in an HTML document. HTML
// documents containing a `<?xml>`-looking processing instruction are a parse
// error and are not affected here because the prolog must be the first thing
// in the stream.
func looksLikeXML(s string) bool {
	s = strings.TrimPrefix(s, "\xef\xbb\xbf") // strip UTF-8 BOM (HTML5 §8.2.2.4)
	return strings.HasPrefix(s, "<?xml")
}

// stripXMLComments removes whole XML comments (`<!-- … -->`, delimiters and the
// content between them) from XML/XHTML <style> element text. An unterminated
// comment consumes to end-of-string, matching the XML well-formedness rule
// that an open comment must be closed (XML 1.0 §2.5).
func stripXMLComments(s string) string {
	const open, closeTag = "<!--", "-->"
	if !strings.Contains(s, open) {
		return s // common case: no comments, avoid the Builder allocation
	}
	var b strings.Builder
	for {
		before, rest, found := strings.Cut(s, open)
		b.WriteString(before)
		if !found {
			break
		}
		_, after, closed := strings.Cut(rest, closeTag)
		if !closed {
			// Unterminated comment: drop the remainder.
			break
		}
		s = after
	}
	return b.String()
}

// stripCDATA removes XHTML CDATA markers from style content.
// XHTML documents wrap CSS in <![CDATA[ ... ]]> sections.
func stripCDATA(s string) string {
	// CDATA delimiters may be surrounded by whitespace inside the
	// rawtext block; trim ONLY enough whitespace to find them, not the
	// trailing whitespace of the actual content (CSS Syntax §4.3.5
	// distinguishes a string clipped by newline `<bad-string-token>` from
	// one clipped by raw EOF `<string-token>`, so the trailing newline is
	// semantically significant — see variable-reference-032).
	leading := strings.TrimLeft(s, " \t\n\r\f")
	if strings.HasPrefix(leading, "<![CDATA[") {
		s = leading[len("<![CDATA["):]
	}
	trailing := strings.TrimRight(s, " \t\n\r\f")
	if strings.HasSuffix(trailing, "]]>") {
		s = trailing[:len(trailing)-len("]]>")]
	}
	return s
}

// insertElement appends the element node to parent, giving it the namespace
// namespaceForInsertedElement picks. Both start-tag insertion paths (the
// data-block <script> and the generic element path) use it, as Blink routes
// each start-tag element through HTMLConstructionSite::InsertHTMLElement or
// InsertForeignElement (core/html/parser/html_construction_site.cc:1059,
// :1127 @ d4ecdfed88f962439247c2ad36b8fe47805b1520). The implied
// html/head/body nodes (insertImpliedElement) bypass it and keep the unset
// (XHTML) namespace.
func (p *Parser) insertElement(node, parent *Node) {
	if ns := namespaceForInsertedElement(node.TagName, parent); ns != XHTMLNamespaceURI {
		node.namespaceURI = ns
	}
	p.insertionTarget(parent).AddChild(node)
}

// insertionTarget is the node that takes what is inserted under parent: for
// a <template> the shadow root it declares or its contents. Mirrors the
// template step of Insert (html_construction_site.cc:216-231 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and HTMLTemplateElement::
// InsertionTarget (core/html/html_template_element.cc:112-115, same SHA).
func (p *Parser) insertionTarget(parent *Node) *Node {
	if target := p.overrideInsertionTargets[parent]; target != nil {
		return target
	}
	return parent.ContentContainer()
}

// inTemplateContent reports whether what is inserted now goes into the
// contents of a <template>, which no script runs in: they belong to a
// document without a browsing context.
func (p *Parser) inTemplateContent() bool {
	return slices.ContainsFunc(p.stack, func(n *Node) bool {
		return n.IsHTMLTemplateElement() && p.overrideInsertionTargets[n] == nil
	})
}

// attachDeclarativeShadowRoot gives parent, the current node, the shadow root
// that node, a <template shadowrootmode>, declares. On success what follows
// in the template goes into the root, and the template, an open element like
// any other, is in no tree. false for any other element, and for a template
// whose root cannot be attached, which is an ordinary one. Mirrors
// HTMLConstructionSite::InsertHTMLTemplateElement
// (html_construction_site.cc:987-1064 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Neither a fragment
// (DeclarativeShadowRootModeFromToken, html_tree_builder.cc:1216-1234, same
// SHA) nor an XML document declares one.
func (p *Parser) attachDeclarativeShadowRoot(node, parent *Node) bool {
	mode, declares := node.Attributes["shadowrootmode"]
	if !declares || node.TagName != "template" || p.fragmentMode || p.isXML ||
		parent.Type != ElementNode || namespaceForInsertedElement(node.TagName, parent) != XHTMLNamespaceURI {
		return false
	}
	has := func(attribute string) bool {
		_, ok := node.Attributes[attribute]
		return ok
	}
	if !p.doc.AttachDeclarativeShadowRoot(parent, mode, has("shadowrootdelegatesfocus"), SlotAssignmentModeNamed,
		has("shadowrootserializable"), has("shadowrootclonable")) {
		return false
	}
	if p.overrideInsertionTargets == nil {
		p.overrideInsertionTargets = map[*Node]*Node{}
	}
	p.overrideInsertionTargets[node] = parent.GetShadowRoot().RootNode()
	return true
}

// namespaceForInsertedElement returns the namespace of an element with
// start tag tag inserted under parent. Inside foreign content (an SVG or
// MathML parent that is not an integration point for this tag) the element
// takes the parent's namespace — Blink ProcessTokenInForeignContent's
// InsertForeignElement(token, current_namespace)
// (core/html/parser/html_tree_builder.cc:3109, :3128 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520). Otherwise the "in body" rules
// apply: <math> is MathML (:1198), <svg> is SVG (:1203), anything else is
// HTML (HTMLConstructionSite::InsertHTMLElement,
// html_construction_site.cc:1059).
//
// Not modelled (LOU-437 decision L7): the "breakout" that pops foreign
// content for HTML start tags such as <div> or <p> directly inside <svg>,
// and fragment (innerHTML) parsing context. Tag names arrive lowercased
// from the tokenizer, so SVG's foreignObject is "foreignobject".
func namespaceForInsertedElement(tag string, parent *Node) string {
	if parent != nil && parent.Type == ElementNode && parent.NamespaceURI() != XHTMLNamespaceURI &&
		shouldProcessTokenInForeignContent(tag, parent) {
		return parent.NamespaceURI()
	}
	switch tag {
	case "math":
		return MathMLNamespaceURI
	case "svg":
		return SVGNamespaceURI
	}
	return XHTMLNamespaceURI
}

// shouldProcessTokenInForeignContent reports whether a start tag under the
// foreign (non-HTML) element parent stays in foreign content. Ports the
// start-tag cases of Blink HTMLTreeBuilder::ShouldProcessTokenInForeignContent
// (core/html/parser/html_tree_builder.cc:2998-3027 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
func shouldProcessTokenInForeignContent(tag string, parent *Node) bool {
	if isMathMLTextIntegrationPoint(parent) && tag != "mglyph" && tag != "malignmark" {
		return false
	}
	if parent.NamespaceURI() == MathMLNamespaceURI && parent.TagName == "annotation-xml" && tag == "svg" {
		return false
	}
	return !isHTMLIntegrationPoint(parent)
}

// isMathMLTextIntegrationPoint mirrors Blink
// HTMLElementStack::IsMathMLTextIntegrationPoint
// (core/html/parser/html_element_stack.cc:262-270 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
func isMathMLTextIntegrationPoint(n *Node) bool {
	if n.NamespaceURI() != MathMLNamespaceURI {
		return false
	}
	switch n.TagName {
	case "mi", "mo", "mn", "ms", "mtext":
		return true
	}
	return false
}

// isHTMLIntegrationPoint mirrors Blink HTMLElementStack::IsHTMLIntegrationPoint
// (core/html/parser/html_element_stack.cc:273-290 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520): MathML annotation-xml with an
// HTML encoding, and SVG foreignObject / desc / title.
func isHTMLIntegrationPoint(n *Node) bool {
	switch n.NamespaceURI() {
	case MathMLNamespaceURI:
		if n.TagName != "annotation-xml" {
			return false
		}
		encoding, _ := n.GetAttribute("encoding")
		return strings.EqualFold(encoding, "text/html") || strings.EqualFold(encoding, "application/xhtml+xml")
	case SVGNamespaceURI:
		switch n.TagName {
		case "foreignobject", "desc", "title":
			return true
		}
	}
	return false
}
