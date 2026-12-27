package html

import (
	"fmt"
	urlpkg "louis14/pkg/url"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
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
	fragmentContext  *Node         // The element a fragment goes into, if known
	commentSeenInPre bool          // True when a comment has been seen inside a <pre> element
	// isXML is true for a document built as Blink's XMLDocumentParser builds
	// one: its elements are exactly the parsed ones, each where it is
	// written, with no implied start or end tags.
	isXML bool
	// htmlElement, headElement and bodyElement are the document's html, head
	// and body once the tree builder has made them, from a tag or implied
	// (HTMLConstructionSite's open_elements_.HtmlElement(), head_ and
	// open_elements_.BodyElement()). Which of them exist, and which is the
	// current node, is the early insertion mode: see
	// processStartTagBeforeInBody.
	htmlElement, headElement, bodyElement *Node
	// hasFrameset is set once the document has a frameset: from then on the
	// insertion mode is kInFramesetMode or kAfterFramesetMode.
	hasFrameset bool
	// framesetOK is cleared once a frameset can no longer take the place of
	// the body (HTMLTreeBuilder::frameset_ok_, core/html/parser/
	// html_tree_builder.cc:381, :839 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). louis14 also clears it where
	// it may have lost track of Blink: whether that is still in foreign content,
	// or takes tags as text. A frameset must not remove a body Blink keeps.
	framesetOK bool
	// templateModes is the insertion mode of the contents of each open HTML
	// <template>, and of a fragment's context that is one, that has left
	// inTemplateContentsMode (HTMLTreeBuilder::template_insertion_modes_).
	templateModes map[*Node]insertionMode
	// leftInitialMode is set once the tree builder has left kInitialMode,
	// the one insertion mode the open elements do not tell from the next
	// (kBeforeHTMLMode): in it a doctype gives the document its
	// compatibility mode, and anything else but white space and comments
	// makes that quirks mode. See inInitialMode.
	leftInitialMode bool
	// overrideInsertionTargets holds the shadow root nodes that take the
	// content of the open declarative <template>s
	// (HTMLTemplateElement::override_insertion_target_,
	// core/html/html_template_element.cc:112-115 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	overrideInsertionTargets map[*Node]*Node
	// formElement is the form element pointer
	// (HTMLConstructionSite::form_): the form that takes the inputs parsed
	// until its end tag, wherever the tree puts them. An XML document has
	// none, and neither does a fragment: its forms are not connected, so
	// Blink associates nothing with them either
	// (ListedElement::AssociateByParser, core/html/forms/listed_element.cc:
	// 226 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :279 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	formElement *Node

	// xmlFragment is set for a fragment of an XML document, where a start
	// tag's xmlns attribute gives its namespace.
	xmlFragment bool
	// htmlStartTagsBreakOut is set for a fragment the HTML tree builder
	// parses in a context outside the XHTML namespace, where an HTML start
	// tag leaves the foreign content (see isForeignContentBreakoutStartTag).
	// A fragment in an HTML context does not model that for the foreign
	// elements it opens itself, as a whole document does not (LOU-437
	// decision L7).
	htmlStartTagsBreakOut bool
	// startTagIsHTML is set while such a fragment's start tag is an HTML one:
	// a breakout tag, or a tag that arrives while another element is open.
	// The adjusted current node is the one the tag arrives at, so it stays
	// HTML when its implied end tags close that element.
	startTagIsHTML bool
}

func NewParser(html string) *Parser {
	p := &Parser{
		tokenizer:  NewTokenizer(html),
		doc:        NewDocument(),
		framesetOK: true,
	}
	p.setXML(looksLikeXML(html))
	return p
}

// setXML makes the parser one of XML or of HTML.
func (p *Parser) setXML(isXML bool) {
	p.isXML, p.tokenizer.xml, p.doc.IsXML = isXML, isXML, isXML
}

// usesHTMLTreeBuilder reports whether Blink would build the tree with its
// HTMLTreeBuilder: XMLDocumentParser has no insertion modes.
func (p *Parser) usesHTMLTreeBuilder() bool {
	return !p.isXML && !p.xmlFragment
}

func (p *Parser) Parse() (*Document, error) {
	// Phase 2: Initialize stack with root node
	p.stack = []*Node{p.doc.Root}

	for {
		start := p.tokenizer.pos
		token, err := p.tokenizer.NextToken()
		if err != nil {
			return nil, fmt.Errorf("tokenizer error: %w", err)
		}
		// In foreign content a CDATA section is text. The HTML tokenizer skips
		// it on the way to a token: see framesetOK.
		if isForeignElement(p.currentParent()) &&
			strings.Contains(p.tokenizer.input[start:p.tokenizer.pos], xmlCDATAStart) {
			p.clearFramesetOK()
		}
		if token.Type == TokenEOF {
			break
		}

		if token.Type == TokenEndTag && token.TagName == "br" && p.usesHTMLTreeBuilder() {
			if !p.processBrEndTag() {
				continue
			}
			token = Token{Type: TokenStartTag, TagName: "br", Attributes: map[string]string{}}
		}

		switch token.Type {
		case TokenDoctype:
			p.processDoctypeToken(token.Doctype)

		case TokenStartTag:
			p.defaultForInitial()
			// The element the start tag makes.
			node := &Node{
				Type:       ElementNode,
				TagName:    token.TagName,
				Attributes: token.Attributes,
				Children:   make([]*Node, 0),
			}
			if p.isXML {
				p.startElementNs(node)
			}

			// An HTML start tag in a fragment's foreign content pops out of it
			// before the HTML rules take it.
			breakout := p.htmlStartTagsBreakOut && isForeignContentBreakoutStartTag(node)
			p.startTagIsHTML = breakout || p.htmlStartTagsBreakOut && p.currentParent() != p.doc.Root
			if breakout {
				p.popUntil(isForeignContentScopeMarker)
			}

			// The insertion mode: close an open cell/row/row group and insert
			// implied <tbody>/<tr>/<colgroup>, or make no element of the tag,
			// which still implies the html, head and body. Tokens in foreign
			// content bypass it (HTMLTreeBuilder::ConstructTree,
			// html_tree_builder.cc:469-472 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			if p.usesHTMLTreeBuilder() {
				if p.processTokenInForeignContent(token.TagName) {
					// A whole document does not model the breakout
					// (LOU-437 decision L7): see framesetOK.
					if isForeignContentBreakoutStartTag(node) {
						p.clearFramesetOK()
					}
				} else if !p.processStartTag(node) {
					if !p.fragmentMode {
						p.defaultsBeforeInBody()
					}
					continue
				}
			}

			// Special handling for <script> tags in normal mode: extract
			// raw content. In fragment mode, treat them as DOM nodes.
			if !p.fragmentMode {
				if p.isElementNamed(node, "script", true) {
					content := p.readRawText(token)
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
						addScript := func(source string) {
							if strings.TrimSpace(source) == "" {
								return
							}
							if typ == "module" {
								source = moduleScriptSource(source)
							}
							p.doc.Scripts = append(p.doc.Scripts, source)
						}
						// HTML5 §4.12.1: a `src` attribute makes this an
						// external script — Blink's HTMLScriptElement
						// fetches and runs the external resource INSTEAD OF
						// any inline text (third_party/blink/renderer/core/
						// html/script_runner.cc). Mirror that precedence:
						// src wins over inline content when both are
						// present (malformed markup, but match Blink).
						if src, ok := token.Attributes["src"]; ok && strings.TrimSpace(src) != "" {
							// src wins over inline content even when
							// nothing is fetched (scriptFetcher nil, a src
							// that completes to no URL, or the fetch itself
							// errors) — matching the comment above: Blink
							// never falls back to inline text for an
							// external script, one whose URL is invalid
							// included (ScriptLoader::PrepareScript,
							// core/script/script_loader.cc:798-809 @
							// feb46ee808abee961e9321277b70b55697d3f8ad,
							// :794-805 @
							// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
							if fetched, ok := fetchCompletedURL(p.scriptFetcher, p.doc.CompleteURL(strings.TrimSpace(src))); ok {
								addScript(fetched)
							}
							continue
						}
						addScript(content)
						continue
					}
					// Non-JS `<script>`, or one that does not run — preserve as a DOM element with
					// its content as a text-node child so the JS engine can
					// read `.textContent`.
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
			if !p.isXML && p.isBlockElement(token.TagName) {
				p.autoCloseP()
			}

			// HTML5 implied end tags: <li> closes an open <li>;
			// <dt>/<dd> close an open <dt>/<dd>.
			if !p.isXML {
				p.autoCloseListItem(token.TagName)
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

			if !token.SelfClosing && p.isTextOnlyElement(node) {
				// <title> is RCDATA, <noframes> and, scripting being on,
				// <noscript> raw text: the content up to the end tag is the
				// element's text, never markup, and the element is never
				// pushed (HTMLTreeBuilder::ProcessGenericRCDATAStartTag and
				// ProcessGenericRawTextStartTag, html_tree_builder.cc:
				// 2964-2978; the title, noframes and noscript cases at
				// :2935-2945 and :1087-1093 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). RCDATA has
				// character references; raw text does not.
				content := p.tokenizer.ReadRawUntil(token.TagName)
				if token.TagName == "title" {
					content = p.tokenizer.decodeReferences(content)
				}
				node.AppendTextWithRaw(content, content)
				continue
			}

			if p.isElementNamed(node, "style", true) {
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
				styleText := p.readRawText(token)
				if !p.isXML {
					styleText = stripCDATA(styleText)
				}
				node.AppendTextWithRaw(styleText, styleText)
				continue
			}

			// Handle <meta name="viewport" content="width=...">, which only
			// the document tree's own meta sets, not one in a <template>
			// or in the shadow tree it declares
			// (HTMLMetaElement::ProcessContent,
			// core/html/html_meta_element.cc:673-675 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			if p.isElementNamed(node, "meta", false) && !p.parsingTemplateContents() {
				if name, ok := token.Attributes["name"]; ok && strings.EqualFold(name, "viewport") {
					if content, ok := token.Attributes["content"]; ok {
						p.doc.ViewportWidth = parseViewportWidth(content)
					}
				}
			}

			// Handle <link rel="stylesheet">.
			if p.isElementNamed(node, "link", false) {
				if rel, ok := token.Attributes["rel"]; ok {
					if strings.Contains(rel, "stylesheet") {
						if href, ok := token.Attributes["href"]; ok {
							url := stripLeadingAndTrailingHTMLSpaces(href)
							if css := p.loadLinkStylesheet(p.doc.CompleteURL(url)); css != "" {
								// url() refs inside an external sheet resolve
								// against the sheet's own location, which the
								// document base URL in force now completed
								// (LinkStyle::NotifyFinished, core/html/
								// link_style.cc:90 @
								// feb46ee808abee961e9321277b70b55697d3f8ad).
								// The sheet hangs off the element
								// (HTMLLinkElement's LinkStyle) and joins
								// doc.Stylesheets in tree order via
								// UpdateActiveStyleSheets.
								base := urlpkg.ResolveBaseDir(url, p.doc.BaseDir)
								node.LinkStyle = &StylesheetSource{
									Text:    css,
									Href:    href,
									BaseURL: &base,
								}
							}
						}
					}
				}
			}

			// In an XML document the self-closing flag alone decides: both
			// helpers are false there. HTML has no such syntax: the flag is
			// ignored on a non-void element (HTML §13.2.5.40,
			// non-void-html-element-start-tag-with-trailing-solidus).
			// louis14 honours it there too, except on the html, head,
			// body and frameset, which the insertion modes need open.
			switch {
			case p.isSelfClosing(node):
			case !token.SelfClosing || p.staysOpenWhenSelfClosing(node):
				// Push onto stack to become new parent
				p.push(node)
			case p.isTextOnlyElement(node) || node.IsHTMLElement() && slices.ContainsFunc(p.stack, isForeignElement):
				// In Blink what follows is the element's text, or still in
				// the integration point it is in: see framesetOK.
				p.clearFramesetOK()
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
				if parent.TagName == "pre" && len(parent.Children) == 0 && !p.commentSeenInPre && !p.isXML && len(text) > 0 && text[0] == '\n' {
					text = text[1:]
					rawText = text
				}
			}
			if p.usesHTMLTreeBuilder() {
				if p.takesOnlyWhiteSpace() {
					text, rawText = htmlSpaces(text), htmlSpaces(rawText)
				}
				// ProcessCharacterBufferForInBody and ProcessTokenInForeignContent
				// (html_tree_builder.cc:2868-2874, :3140 @
				// feb46ee808abee961e9321277b70b55697d3f8ad).
				if p.framesetOK && !isHTMLSpaceOnly(strings.ReplaceAll(text, "\uFFFD", "")) {
					p.clearFramesetOK()
				}
			}
			// An XML document has no text outside its document element.
			if text != "" && !(p.isXML && parent == p.doc.Root) {
				// Non-whitespace characters before the body imply it, and
				// whatever is missing before it (HTMLTreeBuilder::
				// ProcessCharacterBuffer's kInitialMode..kAfterHeadMode
				// cases, html_tree_builder.cc:2620-2666 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Whitespace stays
				// where it is met; Blink drops it before the head.
				// An XML document implies nothing.
				if !p.isXML && !p.fragmentMode && !isHTMLSpaceOnly(text) {
					p.defaultForInitial()
					p.defaultsBeforeInBody()
					parent = p.currentParent()
				}
				// Always store rawText so that CSS white-space:pre-wrap can restore
				// original spacing at layout time, even when set via stylesheet rules.
				p.insertionTarget(parent).AppendTextWithRaw(text, rawText)
			}

		case TokenEndTag:
			p.defaultForInitial()
			// Reset commentSeenInPre when leaving a <pre> element.
			if token.TagName == "pre" {
				p.commentSeenInPre = false
			}
			// Pop stack until we find the matching tag
			p.closeTag(token.TagName)
		}
	}

	if !p.fragmentMode {
		if !p.isXML {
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
// ProcessStartTagForInBody, :795-805, :1177-1185).
func (p *Parser) parentForStartTag(node *Node) *Node {
	switch {
	case p.isXML:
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
// merged or dropped: under a foreign (SVG or MathML) element,
// <foreignObject> content included.
//
// Not Blink's rule: there the tags break out of foreign content, or are met
// in an integration point, and merge (Chrome 157 merges
// <svg><foreignObject><body class=…> onto the document's body).
func (p *Parser) repeatedTagIsAnElement() bool {
	return slices.ContainsFunc(p.stack, isForeignElement)
}

// isForeignElement reports an element in another namespace than HTML's.
func isForeignElement(n *Node) bool {
	return n.Type == ElementNode && n.NamespaceURI() != XHTMLNamespaceURI
}

// staysOpenWhenSelfClosing reports whether node is the html, head or body of a
// document, or a frameset, and is not XML: see the push in Parse.
func (p *Parser) staysOpenWhenSelfClosing(node *Node) bool {
	return p.usesHTMLTreeBuilder() &&
		(node == p.htmlElement || node == p.headElement || node == p.bodyElement || node.HasHTMLTagName("frameset"))
}

// isTextOnlyElement reports whether node, just inserted, takes everything
// up to its end tag as text: an HTML <title>, <noscript> or <noframes>
// that is not XML. louis14 honours a self-closing flag on its start tag, in an
// HTML document too: see the push in Parse.
func (p *Parser) isTextOnlyElement(node *Node) bool {
	return (node.TagName == "title" || node.TagName == "noscript" || node.TagName == "noframes") &&
		p.usesHTMLTreeBuilder() && node.NamespaceURI() == XHTMLNamespaceURI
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
// Not ported: a <frameset> after the head (:1442-1445), which here goes into
// an implied body (see clearBodyForFrameset); and whitespace is kept where
// Blink drops it before the head.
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
// non-whitespace characters and for start tags that make no element: every
// DefaultFor… from the current mode on, as ProcessCharacterBuffer and
// ProcessStartTag fall through them.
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
	p.defaultForInitial()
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

// inInitialMode reports kInitialMode: nothing but white space, comments and
// bogus comments has been met, the mode a document's tree builder starts in
// (HTMLTreeBuilder::HTMLTreeBuilder, core/html/parser/html_tree_builder.cc:
// 358 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A fragment's tree
// builder starts past it (its constructor calls HTMLTreeBuilder::
// ResetInsertionModeAppropriately, :415, defined at :1949), and an XML
// document has no insertion modes.
func (p *Parser) inInitialMode() bool {
	return !p.leftInitialMode && !p.fragmentMode && !p.isXML
}

// defaultForInitial leaves kInitialMode for a document with no doctype,
// which is then in quirks mode: HTMLTreeBuilder::DefaultForInitial
// (html_tree_builder.cc:2864-2869 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and HTMLConstructionSite::
// SetDefaultCompatibilityMode (html_construction_site.cc:654 @ that SHA,
// :534 @ feb46ee808abee961e9321277b70b55697d3f8ad). It is called where
// Blink calls it in kInitialMode: for a start tag (:1400-1402), an end tag
// (:2357-2359), characters that are not white space (:2620-2626) and the
// end of the file (:2784-2786); in every other mode it does nothing.
func (p *Parser) defaultForInitial() {
	if !p.inInitialMode() {
		return
	}
	p.doc.SetCompatibilityMode(QuirksMode)
	p.leftInitialMode = true
}

// processDoctypeToken gives the document the compatibility mode of its
// doctype: HTMLTreeBuilder::ProcessDoctypeToken (html_tree_builder.cc:
// 584-598 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and the mode half of
// HTMLConstructionSite::InsertDoctype (html_construction_site.cc:821-848 @
// that SHA, :699-727 @ feb46ee808abee961e9321277b70b55697d3f8ad). A doctype
// met after kInitialMode is a parse error and changes nothing, and so is
// one in a fragment (InsertDoctype returns at is_parsing_fragment_).
//
// Not ported: the DocumentType node InsertDoctype attaches; louis14's DOM
// has none.
func (p *Parser) processDoctypeToken(doctype *DoctypeData) {
	if !p.inInitialMode() {
		return
	}
	p.leftInitialMode = true
	if doctype.ForceQuirks {
		p.doc.SetCompatibilityMode(QuirksMode)
		return
	}
	p.doc.SetCompatibilityMode(compatibilityModeFromDoctype(doctype.Name, doctype.PublicIdentifier, doctype.SystemIdentifier))
}

// compatibilityModeFromDoctype is HTMLConstructionSite::
// SetCompatibilityModeFromDoctype (html_construction_site.cc:547-686 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :666-805 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; HTML §13.2.6.4.1 "The initial
// insertion mode"), returning the mode it sets. Every comparison ignores
// the case of ASCII letters and of nothing else.
func compatibilityModeFromDoctype(name, publicID, systemID string) CompatibilityMode {
	// The public identifiers that mean quirks mode without a system
	// identifier and limited quirks mode with one.
	html401 := hasAnyPrefixIgnoringASCIICase(publicID, html401PublicIDPrefixes)
	// :562-668 @ feb46ee8.
	if !equalIgnoringASCIICase(name, "html") ||
		hasAnyPrefixIgnoringASCIICase(publicID, quirksModePublicIDPrefixes) ||
		equalsAnyIgnoringASCIICase(publicID, quirksModePublicIDs) ||
		equalIgnoringASCIICase(systemID, quirksModeSystemID) ||
		(systemID == "" && html401) {
		return QuirksMode
	}
	// :672-682 @ feb46ee8.
	if hasAnyPrefixIgnoringASCIICase(publicID, limitedQuirksModePublicIDPrefixes) || html401 {
		return LimitedQuirksMode
	}
	return NoQuirksMode
}

// hasAnyPrefixIgnoringASCIICase reports whether s starts with one of
// lowerPrefixes, and equalsAnyIgnoringASCIICase whether it is one of
// lowerKeywords.
func hasAnyPrefixIgnoringASCIICase(s string, lowerPrefixes []string) bool {
	return slices.ContainsFunc(lowerPrefixes, func(prefix string) bool { return startsWithIgnoringASCIICase(s, prefix) })
}

func equalsAnyIgnoringASCIICase(s string, lowerKeywords []string) bool {
	return slices.ContainsFunc(lowerKeywords, func(keyword string) bool { return equalIgnoringASCIICase(s, keyword) })
}

// lowerCased returns the ASCII strings lowercased, for
// equalIgnoringASCIICase and startsWithIgnoringASCIICase, which take the
// string to match in lowercase. The lists below stay as Blink writes them.
func lowerCased(ss ...string) []string {
	for i, s := range ss {
		ss[i] = strings.ToLower(s)
	}
	return ss
}

// The doctype identifiers SetCompatibilityModeFromDoctype tests, in its
// order within each list.
var (
	// quirksModePublicIDPrefixes: a public identifier starting with one of
	// them means quirks mode.
	quirksModePublicIDPrefixes = lowerCased(
		"+//Silmaril//dtd html Pro v0r11 19970101//",
		"-//AdvaSoft Ltd//DTD HTML 3.0 asWedit + extensions//",
		"-//AS//DTD HTML 3.0 asWedit + extensions//",
		"-//IETF//DTD HTML 2.0 Level 1//",
		"-//IETF//DTD HTML 2.0 Level 2//",
		"-//IETF//DTD HTML 2.0 Strict Level 1//",
		"-//IETF//DTD HTML 2.0 Strict Level 2//",
		"-//IETF//DTD HTML 2.0 Strict//",
		"-//IETF//DTD HTML 2.0//",
		"-//IETF//DTD HTML 2.1E//",
		"-//IETF//DTD HTML 3.0//",
		"-//IETF//DTD HTML 3.2 Final//",
		"-//IETF//DTD HTML 3.2//",
		"-//IETF//DTD HTML 3//",
		"-//IETF//DTD HTML Level 0//",
		"-//IETF//DTD HTML Level 1//",
		"-//IETF//DTD HTML Level 2//",
		"-//IETF//DTD HTML Level 3//",
		"-//IETF//DTD HTML Strict Level 0//",
		"-//IETF//DTD HTML Strict Level 1//",
		"-//IETF//DTD HTML Strict Level 2//",
		"-//IETF//DTD HTML Strict Level 3//",
		"-//IETF//DTD HTML Strict//",
		"-//IETF//DTD HTML//",
		"-//Metrius//DTD Metrius Presentational//",
		"-//Microsoft//DTD Internet Explorer 2.0 HTML Strict//",
		"-//Microsoft//DTD Internet Explorer 2.0 HTML//",
		"-//Microsoft//DTD Internet Explorer 2.0 Tables//",
		"-//Microsoft//DTD Internet Explorer 3.0 HTML Strict//",
		"-//Microsoft//DTD Internet Explorer 3.0 HTML//",
		"-//Microsoft//DTD Internet Explorer 3.0 Tables//",
		"-//Netscape Comm. Corp.//DTD HTML//",
		"-//Netscape Comm. Corp.//DTD Strict HTML//",
		"-//O'Reilly and Associates//DTD HTML 2.0//",
		"-//O'Reilly and Associates//DTD HTML Extended 1.0//",
		"-//O'Reilly and Associates//DTD HTML Extended Relaxed 1.0//",
		"-//Spyglass//DTD HTML 2.0 Extended//",
		"-//SQ//DTD HTML 2.0 HoTMetaL + extensions//",
		"-//Sun Microsystems Corp.//DTD HotJava HTML//",
		"-//Sun Microsystems Corp.//DTD HotJava Strict HTML//",
		"-//W3C//DTD HTML 3 1995-03-24//",
		"-//W3C//DTD HTML 3.2 Draft//",
		"-//W3C//DTD HTML 3.2 Final//",
		"-//W3C//DTD HTML 3.2//",
		"-//W3C//DTD HTML 3.2S Draft//",
		"-//W3C//DTD HTML 4.0 Frameset//",
		"-//W3C//DTD HTML 4.0 Transitional//",
		"-//W3C//DTD HTML Experimental 19960712//",
		"-//W3C//DTD HTML Experimental 970421//",
		"-//W3C//DTD W3 HTML//",
		"-//W3O//DTD W3 HTML 3.0//",
		"-//WebTechs//DTD Mozilla HTML 2.0//",
		"-//WebTechs//DTD Mozilla HTML//",
	)
	// quirksModePublicIDs: a public identifier that is one of them means
	// quirks mode.
	quirksModePublicIDs = lowerCased(
		"-//W3O//DTD W3 HTML Strict 3.0//EN//",
		"-/W3C/DTD HTML 4.0 Transitional/EN",
		"HTML",
	)
	// html401PublicIDPrefixes: quirks mode when the doctype has no system
	// identifier, limited quirks mode when it has one.
	html401PublicIDPrefixes = lowerCased(
		"-//W3C//DTD HTML 4.01 Frameset//",
		"-//W3C//DTD HTML 4.01 Transitional//",
	)
	// limitedQuirksModePublicIDPrefixes: limited quirks mode.
	limitedQuirksModePublicIDPrefixes = lowerCased(
		"-//W3C//DTD XHTML 1.0 Frameset//",
		"-//W3C//DTD XHTML 1.0 Transitional//",
	)
)

// quirksModeSystemID is the system identifier that means quirks mode.
const quirksModeSystemID = "http://www.ibm.com/data/dtd/v11/ibmxhtml1-transitional.dtd"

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

// isSelfClosing reports whether node, just inserted, takes no children: an
// element with a void element's name, whatever its namespace, or an HTML frame.
// frame is not in isVoidElement, which the serializers share: they write its end
// tag. In an XML document only the self-closing flag counts.
//
// Not Blink's rule for foreign content, where those names are like any other.
func (p *Parser) isSelfClosing(node *Node) bool {
	return !p.isXML && isVoidElement(node.TagName) || p.usesHTMLTreeBuilder() && node.HasHTMLTagName("frame")
}

// isHeadElement reports whether a tagName start tag is head content: one
// HTMLTreeBuilder::ProcessStartTagForInHead inserts (html_tree_builder.cc:
// 2914-2962 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's list also
// has basefont and bgsound, which louis14's tree builder does not treat as
// head content.
func isHeadElement(tagName string) bool {
	switch tagName {
	case "meta", "title", "link", "base", "noframes", "noscript", "style", "script", "template":
		return true
	}
	return false
}

// closeTag pops the stack until the matching tag is found and closed
func (p *Parser) closeTag(tagName string) {
	// An XML end tag closes the element it matches, whichever that is.
	if p.isXML {
		for i := len(p.stack) - 1; i >= 1; i-- {
			if p.stack[i].QualifiedName() == tagName {
				p.popUntilPopped(i)
				return
			}
		}
		return
	}
	// In foreign content an end tag closes the nearest element of its local
	// name, up to the first HTML element, from where the HTML rules take it
	// (HTMLTreeBuilder::ProcessTokenInForeignContent, html_tree_builder.cc:
	// 3025 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3136 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). The </p> that breaks out of
	// foreign content is not modelled; for </br> see processBrEndTag.
	if tagName == "p" && isForeignElement(p.currentParent()) {
		p.clearFramesetOK() // the breakout: see framesetOK
	}
	for i := len(p.stack) - 1; i >= 1 && isForeignElement(p.stack[i]); i-- {
		if p.stack[i].LocalName() == tagName {
			p.popUntilPopped(i)
			return
		}
	}
	// A </form> the HTML rules take resets the form element pointer
	// (HTMLTreeBuilder::ProcessEndTagForInBody, html_tree_builder.cc:2174 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if tagName == "form" && !p.parsingTemplateContents() {
		p.formElement = nil
	}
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
	if isTableStructureTag(tagName) {
		p.processEndTagInTableScope(tagName)
		return
	}
	// </template> goes to the innermost open template, whatever is open in
	// it (ProcessTemplateEndTag, html_tree_builder.cc:1248-1270 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	//
	// Unlike a table part's, these end tags close a foreign element too, past
	// HTML ones that are still open: Blink has closed those by then, by rules
	// louis14 does not have (the headings, <a>, <button>, the active formatting
	// list).
	marker := isCellOrTableScopeMarker
	switch tagName {
	case "template":
		marker = isTemplateScopeMarker
	case "table":
		marker = isTableScopeMarker
	}
	if i := p.topmostInScope(marker, func(n *Node) bool { return n.TagName == tagName }); i >= 0 {
		p.popOutOfForeignContent(i)
	}
}

// insertionMode is the subset of Blink's HTMLTreeBuilder::InsertionMode
// (core/html/parser/html_tree_builder.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) that the start-tag rules
// distinguish. louis14's tree builder keeps no explicit mode state but that
// of a template's contents (templateModes): the mode is recomputed from the
// stack of open elements on demand, exactly as
// ResetInsertionModeAppropriately does. Every other mode collapses to
// inOtherMode, where the "in body" rules apply; processStartTagBeforeInBody
// has the ones before it.
type insertionMode int

const (
	// inTemplateContentsMode is the zero value: the mode of a template that
	// templateModes does not have.
	inTemplateContentsMode insertionMode = iota
	inOtherMode
	inTableMode
	inCaptionMode
	inColumnGroupMode
	inTableBodyMode
	inRowMode
	inCellMode
	// inFramesetMode is kAfterFramesetMode too: see processStartTag.
	inFramesetMode
)

// resetInsertionModeAppropriately mirrors HTMLTreeBuilder::
// ResetInsertionModeAppropriately (html_tree_builder.cc:2043-2101 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1949-2005 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), restricted to the modes above: the
// nearest open element that has a mode picks it, and a fragment's context
// element stands in for the parse root. Only HTML-namespace items count
// (item->IsHTMLNamespace()).
//
// Not ported: a context that is the html element starts before the head
// (kBeforeHeadMode); here it is "in body".
func (p *Parser) resetInsertionModeAppropriately() insertionMode {
	if p.hasFrameset {
		return inFramesetMode
	}
	for i := len(p.stack) - 1; i >= 0; i-- {
		n, last := p.stack[i], i == 0
		if last {
			n = p.fragmentContext
		}
		if n == nil {
			break
		}
		if n.NamespaceURI() != XHTMLNamespaceURI {
			continue
		}
		switch n.TagName {
		case "td", "th":
			if !last {
				return inCellMode
			}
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
		case "template":
			return p.templateModes[n]
		case "frameset":
			return inFramesetMode
		case "body", "head", "html":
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

// isTableStructureTag reports the start tags of a table's parts, which end an
// open cell or caption and make no element "in body": the case labels at
// html_tree_builder.cc:1602-1608, :1509-1515 and :1199-1212 @
// feb46ee808abee961e9321277b70b55697d3f8ad.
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
// (html_element_stack.cc:420-454 @ feb46ee808abee961e9321277b70b55697d3f8ad):
// the index of the topmost open HTML element named one of tags, searching down
// to the first element satisfying marker (inclusive), or -1.
func (p *Parser) inScopeCommon(marker func(*Node) bool, tags ...string) int {
	return p.topmostInScope(marker, func(n *Node) bool { return slices.ContainsFunc(tags, n.HasHTMLTagName) })
}

// topmostInScope returns the index of the topmost open element that satisfies
// match, searching down to the first element satisfying marker (inclusive), or
// -1.
func (p *Parser) topmostInScope(marker, match func(*Node) bool) int {
	for i := len(p.stack) - 1; i >= 1; i-- {
		if match(p.stack[i]) {
			return i
		}
		if marker(p.stack[i]) {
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

// popOutOfForeignContent is popUntilPopped for the rules that, unlike Blink's,
// pop foreign elements and leave an integration point: see framesetOK.
func (p *Parser) popOutOfForeignContent(i int) {
	if slices.ContainsFunc(p.stack[i:], isForeignElement) {
		p.clearFramesetOK()
	}
	p.popUntilPopped(i)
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
	return p.processEndTagInTableScope("td", "th")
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

// processStartTag runs the insertion mode's rules for node's start tag before
// the generic insertion path inserts node under the current node, and reports
// whether the tag makes an element at all. It mirrors the kInBodyMode and
// later cases of HTMLTreeBuilder::ProcessStartTag (html_tree_builder.cc:
// 1493-1740 @ feb46ee808abee961e9321277b70b55697d3f8ad, as are the line numbers
// in it), and like it calls itself to reprocess the tag after a mode change;
// for the modes before those see processStartTagBeforeInBody.
//
// An end tag that a start tag implies is ignored in a fragment or a template
// without the element, and the start tag with it.
//
// Not modelled: foster parenting of non-table content inside a table (the
// RedirectToFosterParentGuard at :1423) and the active-formatting-element
// markers; such content stays where louis14 already puts it (the current
// node).
func (p *Parser) processStartTag(node *Node) bool {
	tag := node.TagName
	switch p.resetInsertionModeAppropriately() {
	case inCellMode: // :1602-1622
		if isTableStructureTag(tag) {
			return p.closeTheCell() && p.processStartTag(node)
		}
	case inRowMode: // :1579-1601
		switch {
		case isTableCellContextTag(tag):
			p.popUntil(isTableRowScopeMarker)
			return true
		case isTableStructureTag(tag):
			return p.processTrEndTagForInRow() && p.processStartTag(node)
		}
		return p.processStartTagForInTable(node)
	case inTableBodyMode: // :1547-1578
		switch {
		case tag == "tr":
			p.popUntil(isTableBodyScopeMarker)
			return true
		case isTableCellContextTag(tag):
			p.popUntil(isTableBodyScopeMarker) // ProcessFakeStartTag(kTr) → the tr case
			p.processFakeStartTag("tr")
			return p.processStartTag(node)
		case isTableStructureTag(tag):
			if p.inTableScope("tbody", "thead", "tfoot") < 0 {
				return false
			}
			p.popUntil(isTableBodyScopeMarker)
			p.pop() // ProcessFakeEndTag(current table body)
			return p.processStartTag(node)
		}
		return p.processStartTagForInTable(node)
	case inCaptionMode: // :1509-1526
		if isTableStructureTag(tag) {
			return p.processEndTagInTableScope("caption") && p.processStartTag(node)
		}
	case inColumnGroupMode: // :1527-1546
		if tag == "html" || tag == "col" || tag == "template" {
			return true
		}
		return p.processColgroupEndTagForInColumnGroup() && p.processStartTag(node)
	case inTableMode:
		return p.processStartTagForInTable(node)
	case inFramesetMode: // :1662-1692
		// After the outermost frameset (kAfterFramesetMode) the current node
		// is the body, and only a noframes makes an element.
		return tag == "html" || tag == "noframes" ||
			(tag == "frameset" || tag == "frame") && p.currentParent() != p.bodyElement
	case inTemplateContentsMode: // :1699-1739
		mode := inOtherMode
		switch {
		case tag == "template" || tag == "link" || tag == "script" || tag == "style" || tag == "meta":
			return true
		case tag == "col":
			mode = inColumnGroupMode
		case isCaptionColOrColgroupTag(tag) || isTableBodyContextTag(tag):
			mode = inTableMode
		case tag == "tr":
			mode = inTableBodyMode
		case isTableCellContextTag(tag):
			mode = inRowMode
		}
		p.setTemplateMode(mode)
		return p.processStartTag(node)
	}
	return p.processStartTagForInBody(node)
}

// setTemplateMode gives the contents of the innermost open template, or of a
// fragment's context, their insertion mode.
func (p *Parser) setTemplateMode(mode insertionMode) {
	template := p.fragmentContext
	for _, n := range p.stack {
		if n.IsHTMLTemplateElement() {
			template = n
		}
	}
	if p.templateModes == nil {
		p.templateModes = map[*Node]insertionMode{}
	}
	p.templateModes[template] = mode
}

// processStartTagForInBody mirrors HTMLTreeBuilder::ProcessStartTagForInBody
// (html_tree_builder.cc:801-1260 @ feb46ee808abee961e9321277b70b55697d3f8ad) in
// which start tags make an element and which leave a frameset no way in. The
// tags of a table's parts and a frame make none (:1199-1213), and a frameset
// one only in place of a body that shows nothing yet (:832-854).
func (p *Parser) processStartTagForInBody(node *Node) bool {
	tag := node.TagName
	if tag == "frame" || isTableStructureTag(tag) {
		return false
	}
	switch tag {
	case "frameset":
		if p.fragmentMode || p.parsingTemplateContents() || p.bodyElement != nil && !p.framesetOK {
			return false
		}
		p.hasFrameset = true
		p.clearBodyForFrameset()
	case "rb", "rp", "rt", "rtc":
		p.processStartTagForRuby(tag)
	case "template":
		if p.bodyElement != nil { // else it goes into the head: see clearFramesetOK
			p.clearFramesetOK()
		}
	case "image": // :1060-1064
		node.TagName = "img"
		fallthrough
	case "body", "li", "dd", "dt", "button", "pre", "listing", "applet", "object", "marquee", "table",
		"area", "br", "embed", "img", "keygen", "wbr", "hr", "textarea", "xmp", "iframe", "select":
		p.clearFramesetOK()
	case "plaintext", "noembed":
		// Tags are text from here on (:997-1001), or to its end tag
		// (:1110-1112), which louis14 does not model: see framesetOK.
		p.clearFramesetOK()
	case "input":
		if InputTypeName(node) != "hidden" {
			p.clearFramesetOK()
		}
	}
	return true
}

// clearFramesetOK clears framesetOK for a tag or characters that show in the
// body or imply it. A template in the head, and what it holds, does not count:
// Blink sets frameset_ok_ again when it implies the body
// (DefaultForAfterHead, html_tree_builder.cc:2997-3001 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and a body tag clears it anyway.
func (p *Parser) clearFramesetOK() {
	if p.framesetOK && (p.bodyElement != nil || !p.parsingTemplateContents()) {
		p.framesetOK = false
	}
}

// clearBodyForFrameset empties the body, if there is one yet, for the outermost
// frameset, which goes into it.
//
// louis14 divergence: in Blink the frameset takes the place of the body, or
// comes after the head when there is none yet (the kFrameset cases of
// ProcessStartTagForInBody and of kAfterHeadMode, html_tree_builder.cc:
// 832-854, :1473-1476 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (p *Parser) clearBodyForFrameset() {
	if p.bodyElement == nil {
		return // parentForStartTag implies it
	}
	p.popUntil(func(n *Node) bool { return n == p.bodyElement })
	p.doc.RemoveChildren(p.bodyElement)
}

// processStartTagForInTable mirrors HTMLTreeBuilder::ProcessStartTagForInTable
// (html_tree_builder.cc:1347-1425 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :1316-1393 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *Parser) processStartTagForInTable(node *Node) bool {
	switch tag := node.TagName; {
	case tag == "col":
		p.popUntil(isTableScopeMarker) // ProcessFakeStartTag(kColgroup) → the colgroup case
		p.processFakeStartTag("colgroup")
		return p.processStartTag(node)
	case isCaptionColOrColgroupTag(tag) || isTableBodyContextTag(tag):
		p.popUntil(isTableScopeMarker)
		return true
	case isTableCellContextTag(tag) || tag == "tr":
		p.popUntil(isTableScopeMarker) // ProcessFakeStartTag(kTbody) → the tbody case
		p.processFakeStartTag("tbody")
		return p.processStartTag(node)
	case tag == "table":
		// ProcessTableEndTagForInTable (:2415-2424): a <table> start tag in
		// table context closes the open table, if there is one.
		return p.processEndTagInTableScope("table") && p.processStartTag(node)
	}
	return p.processStartTagForInBody(node)
}

// processEndTagInTableScope closes the nearest element named one of tags if it
// is in table scope, and reports whether it was: ProcessCaptionEndTagForInCaption
// and ProcessTableEndTagForInTable (html_tree_builder.cc:2387-2424 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (p *Parser) processEndTagInTableScope(tags ...string) bool {
	i := p.inTableScope(tags...)
	if i < 0 {
		return false
	}
	p.popUntilPopped(i)
	return true
}

// processColgroupEndTagForInColumnGroup closes the open colgroup and reports
// whether there was one: a template whose contents, or a fragment whose
// context, puts the parser "in column group" has none (HTMLTreeBuilder::
// ProcessColgroupEndTagForInColumnGroup, html_tree_builder.cc:1312-1323 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (p *Parser) processColgroupEndTagForInColumnGroup() bool {
	if !p.currentParent().HasHTMLTagName("colgroup") {
		return false
	}
	p.pop()
	return true
}

// takesOnlyWhiteSpace reports whether the insertion mode drops every other
// character: in a frameset and after it, and "in column group" with no
// colgroup to close (the kInFramesetMode and kInColumnGroupMode cases of
// HTMLTreeBuilder::ProcessCharacterBuffer, html_tree_builder.cc:2843-2853,
// :2794-2810 @ feb46ee808abee961e9321277b70b55697d3f8ad).
//
// Not modelled: other characters close an open colgroup.
func (p *Parser) takesOnlyWhiteSpace() bool {
	if !p.hasFrameset && p.templateModes == nil && p.fragmentContext == nil {
		return false // an open colgroup is the only way into kInColumnGroupMode
	}
	switch p.resetInsertionModeAppropriately() {
	case inFramesetMode:
		return true
	case inColumnGroupMode:
		return !p.currentParent().HasHTMLTagName("colgroup")
	}
	return false
}

// htmlSpaces returns the HTML white space of s.
func htmlSpaces(s string) string {
	return strings.Map(func(r rune) rune {
		if r < utf8.RuneSelf && isHTMLSpace(byte(r)) {
			return r
		}
		return -1
	}, s)
}

// processBrEndTag reports whether a </br> is processed as a <br> start tag
// without attributes, which it is but in a template's contents that have no
// insertion mode of their own yet (the kBr case of HTMLTreeBuilder::
// ProcessEndTagForInBody, html_tree_builder.cc:2374-2377, and the
// kTemplateContentsMode case of ProcessEndTag, :2659-2664 @
// feb46ee808abee961e9321277b70b55697d3f8ad). It leaves foreign content first
// (ProcessTokenInForeignContent, :3202).
func (p *Parser) processBrEndTag() bool {
	p.popUntil(isForeignContentScopeMarker)
	return p.resetInsertionModeAppropriately() != inTemplateContentsMode
}

// adjustedCurrentNode returns the node whose namespace decides how a start tag
// that arrives at the current node current is processed: a fragment's context
// element stands in for the parse root (HTMLTreeBuilder::
// AdjustedCurrentStackItem, html_tree_builder.cc:1326-1332 @
// feb46ee808abee961e9321277b70b55697d3f8ad), except for an HTML start tag in its
// foreign content.
func (p *Parser) adjustedCurrentNode(current *Node) *Node {
	if p.fragmentContext != nil && current == p.doc.Root && !p.startTagIsHTML {
		return p.fragmentContext
	}
	return current
}

// processTokenInForeignContent reports whether the start tag tag is handled
// by the foreign-content rules instead of the insertion modes: the current
// node is a non-HTML element and
// blink::HTMLTreeBuilder::ShouldProcessTokenInForeignContent holds
// (third_party/blink/renderer/core/html/parser/html_tree_builder.cc:2994-3023
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the test
// blink::HTMLTreeBuilder::ConstructTree makes before ProcessToken (:469-472).
func (p *Parser) processTokenInForeignContent(tag string) bool {
	cur := p.adjustedCurrentNode(p.currentParent())
	return isForeignElement(cur) && shouldProcessTokenInForeignContent(tag, cur)
}

// processStartTagForRuby ports the rb/rtc and rt/rp cases of
// blink::HTMLTreeBuilder::ProcessStartTagForInBody
// (third_party/blink/renderer/core/html/parser/html_tree_builder.cc:1154-1172
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): when a ruby element is in
// scope, <rb> and <rtc> generate implied end tags, and <rt> and <rp>
// generate them with rtc excluded, so they stay inside an open <rtc>. The
// caller then inserts the element (InsertHTMLElement). The ParseError calls
// are not modelled: louis14 reports no parse errors.
func (p *Parser) processStartTagForRuby(tag string) {
	switch {
	case !p.inScope("ruby"):
	case tag == "rt" || tag == "rp":
		p.generateImpliedEndTagsWithExclusion("rtc")
	default:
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
// named tag is open with no scope marker above it.
func (p *Parser) inScope(tag string) bool {
	return p.inScopeCommon(isScopeMarker, tag) >= 0
}

// autoCloseP closes an open <p> element if one is on the stack, but not past
// block-level containers, or out of a template.
func (p *Parser) autoCloseP() {
	marker := func(n *Node) bool { return p.isBlockElement(n.TagName) || n.TagName == "template" }
	if i := p.topmostInScope(marker, func(n *Node) bool { return n.TagName == "p" }); i >= 0 {
		p.popOutOfForeignContent(i)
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

// fetchCompletedURL fetches the resource at uri, a URL that Document.
// CompleteURL returned. It reports false when nothing was fetched: there is
// no fetcher, the fetch failed, or uri is "", the invalid URL of a reference
// that nothing resolves. Blink loads nothing for an invalid URL
// (LinkStyle::LoadStylesheetIfNeeded, core/html/link_style.cc:259-265, the
// same lines @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a fetcher handed "" would
// read it as its own base, the page.
func fetchCompletedURL(fetch func(uri string) (string, error), uri string) (string, bool) {
	if fetch == nil || uri == "" {
		return "", false
	}
	text, err := fetch(uri)
	return text, err == nil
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
	css, _ := fetchCompletedURL(p.cssFetcher, href)
	return css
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
// html/head/body (isXML). It still lowercases tag names and reads script
// and style as raw text. Scripts are collected into Document.Scripts, never
// run here.
func ParseSVGDocument(content string) (*Document, error) {
	parser := NewParser(content)
	parser.setXML(true)
	parser.doc.MIMEType = "image/svg+xml"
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
	return ParseDocument(htmlContent, "", cssFetcher, scriptFetcher)
}

// ParseDocument parses a document of the MIME type mimeType: an XML one by
// the rules of XML, where every element and text stays where it is written
// and nothing is implied, any other as HTML. With no MIME type, a document
// that starts with an <?xml prolog is XML (looksLikeXML). Mirrors Document::CreateParser
// (core/dom/document.cc:3586-3620 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which chooses by the
// DocumentInit::Type of the MIME type (core/dom/document_init.cc:154-219).
func ParseDocument(htmlContent, mimeType string, cssFetcher CSSFetcher, scriptFetcher ScriptFetcher) (*Document, error) {
	return ParseDocumentWithBaseURL(htmlContent, mimeType, "", cssFetcher, scriptFetcher)
}

// ParseFragment parses an HTML fragment string and returns detached child nodes.
// Unlike Parse, <script> tags become DOM nodes instead of being extracted
// into Document.Scripts (<style> is a DOM node in both modes).
//
// A fragment has no html, head or body of its own (HTML §13.4 "Parsing
// HTML fragments"): its nodes are the direct children of the parse root,
// leading whitespace included. See parentForStartTag.
func ParseFragment(htmlContent string) ([]*Node, error) {
	return ParseFragmentInContext(htmlContent, nil, false)
}

// ParseFragmentInContext is ParseFragment for the fragment that goes into
// context, as innerHTML's does: a start tag not inside another element of
// the fragment takes its namespace from context
// (HTMLTreeBuilder::AdjustedCurrentStackItem,
// core/html/parser/html_tree_builder.cc:1295 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1326 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A shadow root's context is its
// host (ParseHTMLFragment, core/html/parser/fragment_parser.cc:213 @
// a9f50e52, :242 @ feb46ee8). xmlDocument says context is in an XML
// document, where no start tag breaks out of foreign content and the
// namespace is the default one in scope: an xmlns attribute's in the
// fragment, or else context's (xmlFragmentContext).
//
// Blink parses such a fragment with the XML parser
// (XMLDocumentParser::ParseDocumentFragment,
// core/xml/parser/xml_document_parser.cc:541 @ a9f50e52, :562 @ feb46ee8).
// louis14 has no XML fragment parser and keeps the HTML tree builder's
// integration points: in a <foreignObject>, <desc>, <title> or MathML text
// element it makes HTML elements, where Blink's stay in the default
// namespace. Nor does it read a prefix written in the fragment, and an <svg>
// or <math> there without an xmlns takes that namespace by its name.
func ParseFragmentInContext(htmlContent string, context *Node, xmlDocument bool) ([]*Node, error) {
	parser := NewParser(htmlContent)
	parser.setXML(false) // the fragment is HTML, even with an <?xml prolog
	parser.fragmentMode = true
	parser.xmlFragment = xmlDocument
	if context != nil && context.Type == ShadowRootNode {
		context = context.ParentOrShadowHostNode()
	}
	if xmlDocument {
		context = xmlFragmentContext(context)
	}
	parser.fragmentContext = context
	parser.htmlStartTagsBreakOut = !xmlDocument && context != nil &&
		context.NamespaceURI() != XHTMLNamespaceURI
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

// xmlFragmentContext returns the element whose namespace is the default one
// in scope at context, in an XML document: the nearest of context and its
// ancestors to set it, by its own name, written without a prefix, or else by
// an xmlns attribute; an element in no namespace when none does. Mirrors
// XMLDocumentParser's fragment constructor
// (core/xml/parser/xml_document_parser.cc:896-943 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :918-965 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func xmlFragmentContext(context *Node) *Node {
	for e := context.asElement(); e != nil; e = e.Parent.asElement() {
		if e.prefix == "" && e.NamespaceURI() != "" {
			return e
		}
		if uri, ok := e.Attributes[xmlnsAttribute]; ok {
			return elementInNamespace(uri)
		}
	}
	return elementInNamespace("")
}

// elementInNamespace returns a nameless element that stands for the
// namespace ns as a fragment's context.
func elementInNamespace(ns string) *Node {
	n := &Node{Type: ElementNode}
	n.SetNamespaceURI(ns)
	return n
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
// HTMLDocumentParser, for a document whose MIME type the caller does not
// know. It keys off the definitive in-band XML signal:
// an `<?xml …?>` prolog, which is only legal at the very start of an XML
// document (XML 1.0 §2.8) and never appears in an HTML document. HTML
// documents containing a `<?xml>`-looking processing instruction are a parse
// error and are not affected here because the prolog must be the first thing
// in the stream.
func looksLikeXML(s string) bool {
	s = strings.TrimPrefix(s, "\xef\xbb\xbf") // strip UTF-8 BOM (HTML5 §8.2.2.4)
	return strings.HasPrefix(s, "<?xml")
}

// readRawText reads the content of the script or style element that token
// starts, through its end tag. In HTML it is raw text (HTML §13.2.6.2); in
// XML it is the element's character data, and an empty-element tag has none.
func (p *Parser) readRawText(token Token) string {
	if !p.isXML {
		content := p.tokenizer.ReadRawUntil(token.TagName)
		// In foreign content Blink takes it as any other: see framesetOK.
		if p.processTokenInForeignContent(token.TagName) && !isHTMLSpaceOnly(content) {
			p.clearFramesetOK()
		}
		return content
	}
	if token.SelfClosing {
		return ""
	}
	return p.tokenizer.xmlCharacterData(p.tokenizer.ReadRawUntil(token.TagName))
}

// xmlCharacterData returns the character data of the XML content s, which
// holds no elements: comments are dropped, CDATA sections are literal text
// (XML 1.0 §2.4, §2.5, §2.7) and references are decoded everywhere else. A
// comment or CDATA section that is not closed takes the rest of s.
func (t *Tokenizer) xmlCharacterData(s string) string {
	var b strings.Builder
	for {
		i, j := strings.Index(s, xmlCommentStart), strings.Index(s, xmlCDATAStart)
		switch {
		case i < 0 && j < 0:
			b.WriteString(t.decodeReferences(s))
			return b.String()
		case j < 0 || (i >= 0 && i < j):
			b.WriteString(t.decodeReferences(s[:i]))
			_, s, _ = strings.Cut(s[i+len(xmlCommentStart):], xmlCommentEnd)
		default:
			b.WriteString(t.decodeReferences(s[:j]))
			var literal string
			literal, s, _ = strings.Cut(s[j+len(xmlCDATAStart):], xmlCDATAEnd)
			b.WriteString(literal)
		}
	}
}

// stripCDATA removes the CDATA markers around the content of an HTML
// document's <style>, which some XHTML pages served as HTML have.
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

// insertElement appends the element node to parent, giving an HTML
// document's element the namespace namespaceForInsertedElement picks (an
// XML one is already named, see startElementNs). Both start-tag insertion paths (the
// data-block <script> and the generic element path) use it, as Blink routes
// each start-tag element through HTMLConstructionSite::InsertHTMLElement or
// InsertForeignElement (core/html/parser/html_construction_site.cc:1059,
// :1127 @ d4ecdfed88f962439247c2ad36b8fe47805b1520). The implied
// html/head/body nodes (insertImpliedElement) bypass it and keep the unset
// (XHTML) namespace.
func (p *Parser) insertElement(node, parent *Node) {
	if !p.isXML {
		namespace := namespaceForInsertedElement(node.TagName, p.adjustedCurrentNode(parent))
		if uri, ok := node.Attributes[xmlnsAttribute]; ok && p.xmlFragment {
			namespace = uri
		}
		node.SetNamespaceURI(namespace)
	}
	target := p.insertionTarget(parent)
	p.associateWithFormElement(node, target)
	target.AddChild(node)
	// A fragment's radio buttons join their groups when the caller inserts
	// the fragment.
	if !p.fragmentMode {
		node.AddToRadioButtonGroup()
	}
}

// associateWithFormElement keeps the form element pointer and gives it the
// input about to be inserted into target, if the two are then in one tree
// (which template contents and a shadow root are not) and no form attribute
// names an owner (HTMLConstructionSite::InsertHTMLFormElement and
// CreateElement, html_construction_site.cc:970-985, :1455-1486 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *Parser) associateWithFormElement(node, target *Node) {
	if p.fragmentMode || p.isXML {
		return
	}
	switch {
	case node.HasHTMLTagName("form"):
		if p.formElement == nil && !p.parsingTemplateContents() {
			p.formElement = node
		}
	case node.HasHTMLTagName("input") && p.formElement != nil:
		if _, named := node.Attributes["form"]; !named && target.TreeRoot() == p.formElement.TreeRoot() {
			node.parserForm = p.formElement
			p.formElement.parserInputs = append(p.formElement.parserInputs, node)
		}
	}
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

// parsingTemplateContents reports whether a <template> is open, one that
// declares a shadow root included (HTMLTreeBuilder::IsParsingTemplateContents,
// html_tree_builder.h:102 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Meanwhile the form element pointer stays as it is and a viewport <meta>
// sets nothing.
func (p *Parser) parsingTemplateContents() bool {
	return slices.ContainsFunc(p.stack, (*Node).IsHTMLTemplateElement)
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
// The "breakout" that pops foreign content for HTML start tags such as <div>
// or <p> is modelled only for a fragment in a foreign context (see
// htmlStartTagsBreakOut; LOU-437 decision L7). Tag names arrive lowercased
// from the tokenizer, so SVG's foreignObject is "foreignobject".
func namespaceForInsertedElement(tag string, parent *Node) string {
	if parent != nil && isForeignElement(parent) && shouldProcessTokenInForeignContent(tag, parent) {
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

// isForeignContentBreakoutStartTag reports whether node, named and
// attributed as its start tag wrote it, is one of the HTML elements that leave
// foreign content: HTMLTreeBuilder::IsForeignContentBreakoutStartTag
// (core/html/parser/html_tree_builder.h:83-139 @
// feb46ee808abee961e9321277b70b55697d3f8ad), the first start-tag cases of
// ProcessTokenInForeignContent (html_tree_builder.cc:3049-3098 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isForeignContentBreakoutStartTag(node *Node) bool {
	switch node.TagName {
	case "b", "big", "blockquote", "body", "br", "center", "code", "dd", "div",
		"dl", "dt", "em", "embed", "h1", "h2", "h3", "h4", "h5", "h6", "head",
		"hr", "i", "img", "li", "listing", "menu", "meta", "nobr", "ol", "p",
		"pre", "ruby", "s", "small", "span", "strong", "strike", "sub", "sup",
		"table", "tt", "u", "ul", "var":
		return true
	case "font":
		for _, name := range []string{"color", "face", "size"} {
			if _, ok := node.Attributes[name]; ok {
				return true
			}
		}
	}
	return false
}

// isForeignContentScopeMarker reports whether a breakout stops at n: the
// HTMLElementStack::PopUntilForeignContentScopeMarker test
// (IsForeignContentScopeMarker, core/html/parser/html_element_stack.cc:138 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :139 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isForeignContentScopeMarker(n *Node) bool {
	return n.NamespaceURI() == XHTMLNamespaceURI || isHTMLIntegrationPoint(n) || isMathMLTextIntegrationPoint(n)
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
