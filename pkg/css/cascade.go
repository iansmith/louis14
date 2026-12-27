package css

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"louis14/pkg/html"
	urlpkg "louis14/pkg/url"
)

// Phase 3: CSS Cascade - computing final styles for a node

// uaBidiIsolateTags are the elements html.css's bidi-rendering chunk
// isolates (core/html/resources/html.css:1801-1817 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; HTML §15.3.5).
var uaBidiIsolateTags = map[string]bool{
	"address": true, "blockquote": true, "center": true, "div": true,
	"figure": true, "figcaption": true, "footer": true, "form": true,
	"header": true, "hr": true, "legend": true, "listing": true,
	"main": true, "p": true, "plaintext": true, "pre": true,
	"summary": true, "xmp": true, "article": true, "aside": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"hgroup": true, "nav": true, "section": true, "search": true,
	"table": true, "caption": true, "colgroup": true, "col": true,
	"thead": true, "tbody": true, "tfoot": true, "tr": true, "td": true,
	"th": true, "dir": true, "dd": true, "dl": true, "dt": true,
	"menu": true, "ol": true, "ul": true, "li": true, "bdi": true,
	"output": true,
}

// applyUABidiRendering applies html.css's bidi-rendering chunk
// (core/html/resources/html.css:1801-1817 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): unicode-bidi isolate on the
// listed elements and on [dir=ltr i], [dir=rtl i], [dir=auto i];
// isolate-override on every <bdo>; plaintext on textarea and pre with
// dir=auto. The dir presentational hint covers the rest of dir=auto
// (applyDirPresentationalHint).
func applyUABidiRendering(node *html.Node, dir dirAttribute, style *Style) {
	if node.Type != html.ElementNode || node.NamespaceURI() != html.XHTMLNamespaceURI {
		return
	}
	switch {
	case node.TagName == "bdo":
		style.Set("unicode-bidi", "isolate-override")
	case dir.value == "auto" && uaSetsDirAutoBidi(node.TagName):
		style.Set("unicode-bidi", "plaintext")
	case uaBidiIsolateTags[node.TagName] || dir.value != "":
		style.Set("unicode-bidi", "isolate")
	}
}

// uaSetsDirAutoBidi reports whether html.css's bidi rules, not the dir
// presentational hint, give tag its unicode-bidi under dir=auto: bdo,
// textarea and pre ("These three are handled by the UA stylesheet",
// HTMLElement::CollectStyleForPresentationAttribute,
// core/html/html_element.cc:428-432 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func uaSetsDirAutoBidi(tag string) bool {
	return tag == "bdo" || tag == "textarea" || tag == "pre"
}

// dirAttribute is an element's dir attribute, read once for both the UA bidi
// rules and the presentational hint: whether it is present, and its valid
// keyword (toValidDirValue; "" for an invalid value).
type dirAttribute struct {
	present bool
	value   string
}

// readDirAttr reads node's dir attribute.
func readDirAttr(node *html.Node) dirAttribute {
	raw, ok := node.GetAttribute("dir")
	return dirAttribute{present: ok, value: toValidDirValue(raw)}
}

// Phase 17: applyUserAgentStyles applies default browser styles based on element type.
// These are html.css's rules, which declare `@namespace
// "http://www.w3.org/1999/xhtml"` and so match only HTML elements: an
// element of another namespace with an HTML tag name gets none of them,
// only display's initial value (stampInitialDisplay)
// (core/html/resources/html.css @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func applyUserAgentStyles(node *html.Node, style *Style) {
	if node.Type != html.ElementNode {
		return
	}
	if node.NamespaceURI() != html.XHTMLNamespaceURI {
		// Inline <svg>, <math> and their descendants, and createElementNS
		// elements, sit on the line.
		stampInitialDisplay(style)
		if node.NamespaceURI() == html.SVGNamespaceURI {
			applySVGUserAgentStyles(node, style)
		}
		return
	}

	// Set on the root element so all descendants inherit it. Author/inline
	// styles override via normal cascade rules.
	if node.TagName == "html" {
		if _, ok := style.Get("font-family"); !ok {
			style.Set("font-family", InitialFontFamily)
		}
	}

	// :focus-visible's focus ring (applyFocusVisibleUserAgentStyles).
	if MatchesFocusVisible(node) {
		applyFocusVisibleUserAgentStyles(node, style)
	}

	// Default styles for <a> (anchor/link) elements. Gated on href presence:
	// the Blink UA rule is `a:-webkit-any-link` (html.css:1683-1687 @
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f) and HTML §4.6.1 defines
	// :any-link as an a/area element WITH an href attribute — a bare <a> is
	// not a link and gets neither the color nor the underline.
	if node.TagName == "a" {
		if _, isLink := node.GetAttribute("href"); isLink {
			style.Set("color", "#0645ad") // Standard link blue
			// Expressed as the text-decoration-line longhand (not the legacy
			// shorthand) so the AppliedTextDecoration model can append this
			// element's own contribution without colliding with other longhands.
			style.Set("text-decoration-line", "underline")
		}
	}

	// UA default decorations for <u>, <ins>: underline. <s>, <strike>, <del>:
	// line-through. CSS Text Decor 3 §2.1 list of UA-default decorated elements.
	switch node.TagName {
	case "u", "ins":
		style.Set("text-decoration-line", "underline")
	case "s", "strike", "del":
		style.Set("text-decoration-line", "line-through")
	}

	// Default margin for <body> element (CSS 2.1 §8.3.1).
	// Physical: 8px on all sides, same in every writing mode.
	if node.TagName == "body" {
		style.Set("margin-top", "8px")
		style.Set("margin-right", "8px")
		style.Set("margin-bottom", "8px")
		style.Set("margin-left", "8px")
	}

	// Default margin for block elements: logical margin-block, which
	// resolveDirectionAwareProperties maps to the physical side for the
	// writing-mode (HTML spec §15.3.3).
	if node.TagName == "p" || node.TagName == "dl" {
		style.Set("_margin-block-start", "1em")
		style.Set("_margin-block-end", "1em")
	}
	if node.TagName == "hr" {
		applyHRUserAgentStyles(node, style)
	}

	// Headings: a size relative to the parent's (h4 keeps it) and logical
	// block margins in ems of that size (html.css:187-243 @
	// feb46ee808abee961e9321277b70b55697d3f8ad and @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Their bold weight is set
	// with strong's below.
	switch node.TagName {
	case "h1":
		style.Set("font-size", "2em")
		style.Set("_margin-block-start", "0.67em")
		style.Set("_margin-block-end", "0.67em")
	case "h2":
		style.Set("font-size", "1.5em")
		style.Set("_margin-block-start", "0.83em")
		style.Set("_margin-block-end", "0.83em")
	case "h3":
		style.Set("font-size", "1.17em")
		style.Set("_margin-block-start", "1em")
		style.Set("_margin-block-end", "1em")
	case "h4":
		style.Set("_margin-block-start", "1.33em")
		style.Set("_margin-block-end", "1.33em")
	case "h5":
		style.Set("font-size", "0.83em")
		style.Set("_margin-block-start", "1.67em")
		style.Set("_margin-block-end", "1.67em")
	case "h6":
		style.Set("font-size", "0.67em")
		style.Set("_margin-block-start", "2.33em")
		style.Set("_margin-block-end", "2.33em")
	}

	// Lists and blockquotes: logical block margins.
	if node.TagName == "ul" || node.TagName == "ol" || node.TagName == "menu" ||
		node.TagName == "dir" || node.TagName == "blockquote" || node.TagName == "figure" {
		style.Set("_margin-block-start", "1em")
		style.Set("_margin-block-end", "1em")
	}

	// The elements with no box by default: html.css's hidden-elements rule
	// (core/html/resources/html.css:1070-1074 @
	// feb46ee808abee961e9321277b70b55697d3f8ad) and <noscript>. Author CSS
	// can override this (e.g., Acid2 sets display:block on head). The tag set
	// is pkg/html's, which its :~:text= search uses too.
	if html.NonRenderedTextContainerTag(node.TagName) {
		style.Set("display", "none")
	}

	// Dialog elements are hidden by default unless they have the "open" attribute
	if node.TagName == "dialog" {
		if _, hasOpen := node.GetAttribute("open"); !hasOpen {
			style.Set("display", "none")
		}
	}

	// <input type="hidden"> is not rendered. Per HTML "the input element"
	// and the UA stylesheet `input[type="hidden" i] { display: none ! important }`
	// (Blink html.css @ 4883d11fef4a). Author CSS cannot override this via
	// normal !important (the UA !important wins per cascade origin priority);
	// our implementation matches by setting display:none here, which sits at
	// the UA-default precedence — author rules that explicitly target a
	// hidden input with display still flow through the normal cascade. The
	// type-change reftests in css-selectors/ depend on this becoming
	// display:none after JS sets `type=hidden` so the visible input box
	// disappears.
	if node.TagName == "input" {
		if html.InputTypeName(node) == "hidden" {
			style.Set("display", "none")
		}
	}

	switch node.TagName {
	case "slot":
		// core/html/resources/html.css:1928-1930 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
		style.Set("display", "contents")
	// HTML5 semantic elements default to display: block
	case "main", "nav", "header", "footer", "section", "article", "aside",
		"figure", "figcaption", "details", "summary", "hgroup":
		if _, ok := style.Get("display"); !ok {
			style.Set("display", "block")
		}
	}

	// Default font-style for emphasis elements
	switch node.TagName {
	case "em", "i", "cite", "dfn", "var":
		style.Set("font-style", "italic")
	}

	// Default font-weight for strong elements and headings
	switch node.TagName {
	case "strong", "b", "h1", "h2", "h3", "h4", "h5", "h6":
		style.Set("font-weight", "bold")
	}

	// Sizes relative to the parent's, and the sub and superscript baselines
	// (html.css:1691-1712 @ feb46ee808abee961e9321277b70b55697d3f8ad,
	// :1556-1576 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	switch node.TagName {
	case "big":
		style.Set("font-size", "larger")
	case "small":
		style.Set("font-size", "smaller")
	case "sub":
		style.Set("font-size", "smaller")
		style.Set("vertical-align", "sub")
	case "sup":
		style.Set("font-size", "smaller")
		style.Set("vertical-align", "super")
	}

	// Default monospace font-family for code elements
	switch node.TagName {
	case "code", "kbd", "samp", "tt":
		style.Set("font-family", "monospace")
	}

	// The preformatted blocks. Blink html.css:1543-1549 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
	//   pre, xmp, plaintext, listing {
	//     display: block; font-family: monospace; white-space: pre;
	//     margin-block: 1__qem; margin-inline: 0;
	//   }
	// display: block is GetDisplay's fallback for a known HTML element and
	// margin-inline: 0 the initial value, so neither is declared here. The
	// quirky em (kQuirkyEms, core/css/css_primitive_value.h:158-164 @ the
	// same SHA) is a plain em, as for the other block margins above.
	switch node.TagName {
	case "pre", "xmp", "plaintext", "listing":
		style.Set("font-family", "monospace")
		style.Set("white-space", "pre")
		style.Set("_margin-block-start", "1em")
		style.Set("_margin-block-end", "1em")
	}

	// Default inline display for inline HTML elements.
	//
	// `first-letter` / `first-line` are not real HTML elements but WPT
	// reference pages routinely use them as inline stand-ins for the
	// `::first-letter` / `::first-line` pseudo-elements (e.g. css-pseudo
	// `first-letter-skip-empty-span-ref.html`). Per HTML living spec
	// §15.3.1 unknown elements default to `display: inline`; louis14's
	// `GetDisplay()` default is `block`, so without an explicit entry
	// these refs render the synthetic letter on its own line and fail to
	// match the (correctly inline) test side.
	switch node.TagName {
	case "span", "em", "strong", "b", "i", "u", "s", "a", "abbr", "cite",
		"code", "dfn", "kbd", "mark", "q", "samp", "small", "sub", "sup",
		"var", "time", "label", "br", "wbr", "img", "object", "audio",
		// Replaced elements take the initial display too: html.css sets no
		// display for any of them (Blink html.css @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		"canvas", "video", "embed", "iframe",
		"first-letter", "first-line":
		stampInitialDisplay(style)
	default:
		// HTML living spec §15.3.1: elements the UA stylesheet does not
		// address default to `display: inline` (the CSS initial value).
		// louis14's GetDisplay() falls back to block, so unknown/custom
		// elements (WPT refs use e.g. <x>, <ib> as styling hooks) must be
		// stamped inline here or they wrongly become block boxes.
		if !isKnownHTMLElement(node.TagName) {
			stampInitialDisplay(style)
		}
	}

	// Blink html.css:170-173 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
	//   audio { width: 300px; height: 54px; }
	// (its `audio:not([controls])` rule is !important, applied by
	// applyUserAgentImportantStyles).
	if node.HasHTMLTagName("audio") {
		if _, ok := style.Get("width"); !ok {
			style.Set("width", "300px")
		}
		if _, ok := style.Get("height"); !ok {
			style.Set("height", "54px")
		}
	}

	// Replaced elements clip to their content box. Blink html.css:175-183 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
	//   video, canvas, img { overflow: clip; overflow-clip-margin: content-box; }
	//   iframe, embed, object, fencedframe {
	//     overflow: clip !important;
	//     overflow-clip-margin: content-box !important;
	//   }
	// The frame owners' !important rule is applied after the author
	// cascade, by applyUserAgentImportantStyles.
	switch node.TagName {
	case "video", "canvas", "img":
		if _, ok := style.Get("overflow"); !ok {
			style.Set("overflow", "clip")
		}
		if _, ok := style.Get("overflow-clip-margin"); !ok {
			style.Set("overflow-clip-margin", "content-box")
		}
	}

	// Ruby UA stylesheet. Mirrors Blink's html.css
	// (third_party/blink/renderer/core/html/resources/html.css:1733-1752 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
	//
	//   ruby, rt { text-indent: 0 }                                  :1735-1737
	//   ruby { display: ruby }                                       :1739-1741
	//   rt { line-height: normal; text-emphasis: none }              :1743-1746
	//   ruby > rt { display: ruby-text; font-size: 50%;
	//               text-align: start }                              :1748-1752
	//
	// Only `ruby` and `ruby > rt` get a ruby display. No rule names rb, rbc
	// or rtc (Blink's EDisplay has no kRubyBase / kRubyBaseContainer /
	// kRubyTextContainer), so they take the initial display, inline,
	// whatever they contain: they are not in knownHTMLElements, and the
	// unknown-element default above stamps it. A block or form control
	// inside one is inlinified instead (blink::StyleAdjuster::
	// AdjustStyleForDisplay, core/css/resolver/style_adjuster.cc:789-806 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
	// louis14: AdjustStyleForDisplay). `rp` is hidden by the hidden-elements
	// rule above, whatever its parent.
	switch node.TagName {
	case "ruby":
		if _, ok := style.Get("display"); !ok {
			style.Set("display", "ruby")
		}
		if _, ok := style.Get("text-indent"); !ok {
			style.Set("text-indent", "0")
		}
	case "rt":
		// The unconditional rt rules.
		if _, ok := style.Get("line-height"); !ok {
			style.Set("line-height", "normal")
		}
		if _, ok := style.Get("text-indent"); !ok {
			style.Set("text-indent", "0")
		}
		// `text-emphasis: none` is the shorthand: it sets
		// text-emphasis-style to none and text-emphasis-color to its
		// initial value, currentcolor (css_properties.json5:10137, :7830,
		// :7865 @ same SHA).
		if _, ok := style.Get("text-emphasis-style"); !ok {
			style.Set("text-emphasis-style", "none")
		}
		if _, ok := style.Get("text-emphasis-color"); !ok {
			style.Set("text-emphasis-color", "currentcolor")
		}
		// The `ruby > rt` rules: a child selector, so only when the parent
		// is a ruby element. An <rt> inside <rb> or <rtc> does not match.
		if node.Parent != nil && node.Parent.TagName == "ruby" {
			if _, ok := style.Get("display"); !ok {
				style.Set("display", "ruby-text")
			}
			if _, ok := style.Get("font-size"); !ok {
				// 50%, not 0.5em, as Blink ships it (ruby-rt-fontsize-001).
				style.Set("font-size", "50%")
			}
			if _, ok := style.Get("text-align"); !ok {
				style.Set("text-align", "start")
			}
		} else {
			// An <rt> that is not a ruby's child has no UA display and
			// takes the initial value, inline.
			stampInitialDisplay(style)
		}
	}

	// Form controls take no style, weight, size or language override from their
	// parent: html.css gives them `font: -webkit-small-control` (:424-437 @
	// feb46ee808abee961e9321277b70b55697d3f8ad, :427-440 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the `font` shorthand
	// resets every longhand it has, font-language-override among them
	// (core/css/css_properties.json5:9641-9651 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The family stays the
	// inherited one, but for textarea's monospace below.
	switch node.TagName {
	case "input", "textarea", "select", "button":
		style.Set("font-style", "normal")
		style.Set("font-weight", "normal")
		style.Set("font-size", "13.3333px")
		style.Set("font-language-override", "normal")
	}

	// Default styles for form elements — rendered as simple boxes.
	// Note: must use individual properties (not shorthands like "border" or "padding")
	// because style.Set() does not expand shorthands.
	switch node.TagName {
	case "input":
		if _, ok := style.Get("display"); !ok {
			style.Set("display", "inline-block")
		}
		switch html.InputTypeName(node) {
		case "checkbox", "radio":
			// Do NOT inject explicit width/height for checkbox/radio. Their
			// 13×13 default is intrinsic (see pkg/layout/intrinsic_sizing.go),
			// not a user-agent-supplied CSS declaration. Mirroring Blink:
			// declaring it as CSS makes `width: auto` checks fail and
			// disables justify-self/align-self: stretch in grid/flex
			// containers (Chromium bug 768999). Keeping these auto lets the
			// replaced-element sizing path consult intrinsic info while still
			// honouring stretch when the container demands it.
			//
			// Browsers default checkbox/radio to box-sizing: border-box so
			// that `width: 50px` on the input describes the rendered box
			// (border included), matching how authors think about form
			// controls and the WPT reftests that compare to a stretched cell.
			style.Set("box-sizing", "border-box")
			setFormBorder(style, "1px", "solid", "#767676")
			if _, ok := style.Get("background-color"); !ok {
				style.Set("background-color", "white")
			}
		case "button", "submit", "reset":
			applyInputButtonUserAgentStyles(node, style)
		case "range":
			applyRangeInputUserAgentStyles(node, style)
		default:
			if html.IsTextField(node) {
				applyTextFieldUserAgentStyles(node, style)
				break
			}
			// date, time, color, file, etc.
			// UA uses border-box sizing (matches real browser UA stylesheets)
			style.Set("box-sizing", "border-box")
			if _, ok := style.Get("width"); !ok {
				style.Set("width", "173px")
			}
			if _, ok := style.Get("height"); !ok {
				style.Set("height", "19px")
			}
			setFormPadding(style, "1px", "2px", "1px", "2px")
			setFormBorder(style, "2px", "solid", "#767676")
			if _, ok := style.Get("background-color"); !ok {
				style.Set("background-color", "white")
			}
			style.Set("overflow", "hidden")
		}
	case "textarea":
		if _, ok := style.Get("display"); !ok {
			style.Set("display", "inline-block")
		}
		// Blink/Firefox/Safari: textarea defaults to content-box (border-box is
		// gated behind the experimental AppearanceBase feature). The UA sheet
		// gives it no width or height: its default size is layout's
		// (textareaNaturalSize), so containers can size it.
		setFormPadding(style, "2px", "2px", "2px", "2px")
		setFormBorder(style, "1px", "solid", "#767676")
		if _, ok := style.Get("background-color"); !ok {
			style.Set("background-color", "white")
		}
		style.Set("font-family", "monospace")
		style.Set("overflow", "hidden")
	case "select":
		if _, ok := style.Get("display"); !ok {
			style.Set("display", "inline-block")
		}
		// UA uses border-box sizing (matches real browser UA stylesheets)
		style.Set("box-sizing", "border-box")
		if _, ok := style.Get("width"); !ok {
			style.Set("width", "173px")
		}
		if _, ok := style.Get("height"); !ok {
			style.Set("height", "19px")
		}
		setFormPadding(style, "1px", "2px", "1px", "2px")
		setFormBorder(style, "1px", "solid", "#767676")
		if _, ok := style.Get("background-color"); !ok {
			style.Set("background-color", "white")
		}
		style.Set("overflow", "hidden")
	case "button":
		if _, ok := style.Get("display"); !ok {
			style.Set("display", "inline-block")
		}
		applyButtonUserAgentStyles(node, style)
	}

	// Phase 23: Default styles for table elements
	switch node.TagName {
	case "table":
		style.Set("display", "table")
		style.Set("border-collapse", "separate")
		style.Set("border-spacing", "2px")
		// `text-indent: initial` (html.css:248-254 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		style.Set("text-indent", "0")
		// CSS Tables: table 'width' effectively specifies border-box width.
		// Matches browser behavior where table width includes padding/border.
		style.Set("box-sizing", "border-box")
	case "thead":
		style.Set("display", "table-header-group")
	case "tbody":
		style.Set("display", "table-row-group")
	case "tfoot":
		style.Set("display", "table-footer-group")
	case "tr":
		style.Set("display", "table-row")
	case "td":
		style.Set("display", "table-cell")
		// HTML 15.3.4: `<td>` has no UA text-align rule — text-align inherits
		// from the enclosing table / row context. Mirrors Blink's html.css
		// which omits any td-specific text-align declaration.
		style.Set("vertical-align", "middle")
	case "th":
		style.Set("display", "table-cell")
		style.Set("font-weight", "bold")
		style.Set("vertical-align", "middle")
		// HTML 15.3.4 + Blink html.css `th { text-align: -internal-center; }`:
		// the UA-default centers the header cell ONLY when the inherited
		// text-align is the initial value (`start`). If the table or an
		// ancestor explicitly sets text-align: end/right/etc., the th's
		// text-align inherits that value rather than being forced to center.
		// The `-internal-center` sentinel marks this UA-defaulted state; it
		// is resolved post-cascade by applyTextAlignValue.
		// Mirrors Blink's HTMLBodyElement/ComputedStyle handling of
		// `-internal-center` at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		style.Set("text-align", "-internal-center")
	case "caption":
		style.Set("display", "table-caption")
		style.Set("text-align", "center")
	case "col":
		style.Set("display", "table-column")
	case "colgroup":
		style.Set("display", "table-column-group")

	// Phase 23: Default styles for list elements
	// Per HTML spec default stylesheet, list-style-type is set on ul/ol (not li),
	// so author "list-style: none" on ul/ol overrides it and li inherits "none".
	case "ul":
		style.Set("display", "block")
		style.Set("margin-top", "16px")
		style.Set("margin-bottom", "16px")
		expandShorthand(style, "padding-inline-start", "40px")
		style.Set("list-style-type", "disc")
	case "ol":
		style.Set("display", "block")
		style.Set("margin-top", "16px")
		style.Set("margin-bottom", "16px")
		expandShorthand(style, "padding-inline-start", "40px")
		style.Set("list-style-type", "decimal")
	case "li":
		style.Set("display", "list-item")

	// HTML §15.3.13 fieldset / legend UA rules. Mirrors Blink html.css:396-408
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
	//   fieldset { display: block; margin-inline: 2px;
	//              border: groove 2px ThreeDFace;
	//              padding-block: 0.35em 0.625em; padding-inline: 0.75em;
	//              min-inline-size: min-content; }
	//   legend { display: block; padding-inline: 2px; }
	case "fieldset":
		style.Set("display", "block")
		expandShorthand(style, "margin-inline", "2px")
		setFormBorder(style, "2px", "groove", "ThreeDFace")
		expandShorthand(style, "padding-block", "0.35em 0.625em")
		expandShorthand(style, "padding-inline", "0.75em")
		expandShorthand(style, "min-inline-size", "min-content")
	case "legend":
		style.Set("display", "block")
		expandShorthand(style, "padding-inline", "2px")
	case "iframe":
		// Blink html.css:1764-1766 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
		//   iframe { border: 2px inset }
		expandShorthand(style, "border", "2px inset")
	}

	applySliderUserAgentStyles(node, style)
	applyPopoverUserAgentStyles(node, style)
}

// popoverDeclarations are the declarations of [popover]
// (core/html/resources/html.css:1984-1995 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var popoverDeclarations = [...]struct{ property, value string }{
	{"position", "fixed"},
	{"inset", "0px"},
	{"width", "fit-content"},
	{"height", "fit-content"},
	{"margin", "auto"},
	{"border", "solid"},
	{"padding", "0.25em"},
	{"overflow", "auto"},
	{"color", "canvastext"},
	{"background-color", "canvas"},
}

// propertiesKeptFromPopover returns the popoverDeclarations that rules of the
// UA sheet for node win over: by an attribute or a pseudo-class besides the
// tag name, or by !important (core/html/resources/html.css @
// feb46ee808abee961e9321277b70b55697d3f8ad; every <input> type but checkbox,
// radio and range has overflow: clip !important, :1062). Of the ones for
// :disabled those of a range input and a text field are here, as louis14 has
// no other.
func propertiesKeptFromPopover(node *html.Node) []string {
	switch node.TagName {
	case "a": // a:-webkit-any-link, :1849
		if isHyperlink(node) {
			return []string{"color"}
		}
	case "select":
		if node.UsesMenuList() { // :1274, :2164
			return []string{"border", "padding", "overflow", "color", "background-color"}
		}
		return []string{"border", "overflow"} // :1260
	case "input":
		switch inputType := html.InputTypeName(node); inputType {
		case "checkbox", "radio": // :798-835
			return []string{"margin", "border", "padding", "background-color"}
		case "range": // :942
			kept := []string{"margin", "border", "padding", "color"}
			if html.IsDisabledFormControl(node) { // :843-850 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b
				kept = append(kept, "background-color")
			}
			return kept
		case "hidden", "image": // :778
			return []string{"border", "padding", "overflow", "background-color"}
		case "file", "button", "submit", "reset": // :778, :786; :896
			return []string{"border", "padding", "overflow", "color", "background-color"}
		case "color": // :1101
			return []string{"width", "height", "border", "padding", "overflow", "color", "background-color"}
		default:
			if !html.IsTextField(node) {
				break
			}
			kept := []string{"overflow"}
			// The rule is for the keyword, not for the type an input without
			// one has (:548).
			if keyword, _ := node.GetAttribute("type"); strings.EqualFold(keyword, inputType) {
				kept = append(kept, "padding")
			}
			if html.IsDisabledFormControl(node) { // :1042
				kept = append(kept, "color", "background-color")
			}
			return kept
		}
		// For the dates and times input_multiple_fields.css:12-29.
		return []string{"padding", "overflow"}
	}
	return nil
}

// applyPopoverUserAgentStyles applies the rules of the UA sheet for an
// element with a popover attribute. Their specificity is above that of every
// rule for a tag name alone. The display:none of a closed popover, (0,1,0),
// loses to the rules of <dialog open> and of the summary of a <details>
// (core/html/resources/html.css:1984-2011 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func applyPopoverUserAgentStyles(node *html.Node, style *Style) {
	if _, isPopover := node.GetAttribute("popover"); !isPopover {
		return
	}
	kept := propertiesKeptFromPopover(node)
	for _, declaration := range popoverDeclarations {
		if slices.Contains(kept, declaration.property) {
			continue
		}
		// The margins and paddings of a tag name's rule may be logical, which
		// resolveDirectionAwareProperties would put over these.
		maps.DeleteFunc(style.Properties, func(key, _ string) bool {
			return strings.HasPrefix(key, "_"+declaration.property+"-")
		})
		expandShorthand(style, declaration.property, declaration.value)
	}

	isMainSummary := applyDetailsSummaryUserAgentStyles(node, style)
	switch {
	case node.TagName == "input" && html.InputTypeName(node) == "hidden": // display: none !important, :1075
	case node.IsPopoverOpen, node.TagName == "dialog" && hasAttribute(node, "open"):
		style.Set("display", "block")
	case isMainSummary: // (0,1,2)
	default:
		style.Set("display", "none")
	}
}

// applyPopoverBackdropUserAgentStyles applies the normal declarations of the
// UA sheet's rules for
// [popover]:-internal-popover-in-top-layer::backdrop
// (core/html/resources/html.css:2012-2017 and :2030-2033 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The second also has
// pointer-events: none !important.
func applyPopoverBackdropUserAgentStyles(style *Style) {
	style.Set("position", "fixed")
	expandShorthand(style, "inset", "0px")
	style.Set("background-color", "transparent")
}

// applyDetailsSummaryUserAgentStyles applies the rules of the UA sheet for
// details > summary:first-of-type, if they match node, and returns whether
// they do (core/html/resources/html.css:1925-1933 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Only popovers have them yet.
func applyDetailsSummaryUserAgentStyles(node *html.Node, style *Style) bool {
	if !node.HasHTMLTagName("summary") || !node.Parent.HasHTMLTagName("details") || nthOfTypeIndex(node) != 1 {
		return false
	}
	style.Set("display", "list-item")
	style.Set("counter-increment", "list-item 0")
	marker := ListStyleTypeDisclosureClosed
	if hasAttribute(node.Parent, "open") {
		marker = ListStyleTypeDisclosureOpen
	}
	expandShorthand(style, "list-style", string(marker)+" inside")
	return true
}

// buildLayerOrder builds a combined layer order from all stylesheets.
// Earlier layers in the order have lower cascade priority (they lose to later layers).
// The order comes from @layer declaration statements and @layer block rules.
func buildLayerOrder(stylesheets []*Stylesheet) []string {
	seen := make(map[string]bool)
	var order []string
	for _, ss := range stylesheets {
		for _, name := range ss.LayerOrder {
			if !seen[name] {
				seen[name] = true
				order = append(order, name)
			}
		}
	}
	return order
}

// layerPriority returns the cascade priority of a rule based on its layer name.
// Rules in earlier layers get lower priority values (they lose to later layers).
// Unlayered rules (layerName == "") get priority = len(layerOrder) (highest priority).
// Anonymous @layer blocks get a synthetic non-empty name in parseLayerRule —
// they are NEVER treated as unlayered (CSS Cascade 5 §6.2).
func layerPriority(layerName string, layerOrder []string) int {
	if layerName == "" {
		// Unlayered rules win over any layered rule
		return len(layerOrder)
	}
	for i, name := range layerOrder {
		if name == layerName {
			return i
		}
	}
	// Unknown layer name: treat as last declared layer (just before unlayered)
	return len(layerOrder) - 1
}

// applyUserAgentImportantStyles applies the user-agent stylesheet's
// !important declarations after the author cascade: important user-agent
// declarations outrank every author declaration, important or not (CSS
// Cascade 5 §6.1 origin order). Ported from Blink html.css @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
//
//	audio:not([controls]) { display: none !important; }      (:160-162)
//	iframe, embed, object, fencedframe {                      (:180-183)
//	  overflow: clip !important;
//	  overflow-clip-margin: content-box !important;
//	}
//
// and @ feb46ee808abee961e9321277b70b55697d3f8ad:
//
//	dialog, [popover] { overlay: none !important; }          (:2039-2041)
//	dialog:modal, [popover]:popover-open {                    (:2046-2048)
//	  overlay: auto !important;
//	}
//	input:not([type="range" i], [type="checkbox" i], [type="radio" i]) {
//	  overflow: clip !important;                             (:1061-1064)
//	  overflow-clip-margin: 0px !important;
//	}
//
// The last is only applied to the input buttons and the text fields
// (html.IsTextButton, html.IsTextField); the other inputs here are replaced
// and have an overflow of their own. A password's -webkit-text-security: disc
// !important (:743-745) hides its value.
//
// No dialog is modal here (html.TopLayerReason).
//
// `overflow` sets both longhands, so an author overflow-x/-y is overridden
// too.
//
// It returns the properties it set: user-agent !important outranks the
// animation origin too (CSS Cascade 5 §6.1), so the caller keeps animations
// off them.
func applyUserAgentImportantStyles(node *html.Node, style *Style) []string {
	var set []string
	overflowClipMargin := ""
	switch node.TagName {
	case "audio":
		if _, controls := node.GetAttribute("controls"); !controls && node.HasHTMLTagName("audio") {
			set = []string{"display"}
			style.Set("display", "none")
		}
	case "iframe", "embed", "object", "fencedframe":
		overflowClipMargin = "content-box"
	case "input":
		if html.IsTextButton(node) || html.IsTextField(node) {
			overflowClipMargin = "0px"
		}
	}
	if overflowClipMargin != "" {
		set = []string{"overflow", "overflow-x", "overflow-y", "overflow-clip-margin"}
		for _, p := range set[:3] {
			style.Set(p, "clip")
		}
		style.Set("overflow-clip-margin", overflowClipMargin)
	}
	if node.HasHTMLTagName("input") && html.InputTypeName(node) == "password" {
		set = append(set, textSecurityProperty)
		style.Set(textSecurityProperty, "disc")
	}
	if isPopover := hasAttribute(node, "popover"); isPopover || node.HasHTMLTagName("dialog") {
		set = append(set, "overlay")
		overlay := overlayNone
		if isPopover && node.IsPopoverOpen {
			overlay = overlayAuto
		}
		style.Set("overlay", overlay)
	}
	return set
}

// sortCascadeOrder sorts matched rules into cascade order (cascadeOrderLess).
func sortCascadeOrder(rules []Rule) {
	sort.SliceStable(rules, func(i, j int) bool {
		return cascadeOrderLess(&rules[i], &rules[j])
	})
}

// importantCascadeOrder returns the rules that have !important
// declarations, in the order those cascade: rules, which is in cascade
// order, with the tree scopes and the layers reversed. The innermost scope
// wins (CSS Cascade 5 §6.1, "Context"), and in a scope the
// earliest-declared layer, unlayered rules sitting below every layer
// (§6.4.1 step 4; CascadePriority's EncodeTreeOrder and EncodeLayerOrder,
// core/css/resolver/cascade_priority.h:33-51 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func importantCascadeOrder(rules []Rule) []Rule {
	important := make([]Rule, 0, len(rules))
	for _, rule := range rules {
		if len(rule.Important) > 0 {
			important = append(important, rule)
		}
	}
	sort.SliceStable(important, func(i, j int) bool {
		a, b := &important[i], &important[j]
		if a.treeOrder != b.treeOrder {
			return a.treeOrder > b.treeOrder
		}
		return a.layerPriority > b.layerPriority
	})
	return important
}

// cascadeLayerKey identifies a cascade layer of an element's rules: the
// layer's priority in the tree scope of that tree order. Mirrors
// CascadePriority::ForLayerComparison (core/css/resolver/
// cascade_priority.h:185-208 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// for the author rules.
type cascadeLayerKey struct {
	treeOrder     uint16
	layerPriority int
}

// revertLayerResolver resolves the `revert-layer` values a layer's rules
// leave in style as the cascade goes from layer to layer: each stands for
// the value the layers below gave the property (CSS Cascade 5 §6.1.3), and is
// resolved once every declaration is applied (substitute). The layers below
// are those of the normal declarations' order, for an !important declaration
// too, and the layers of an inner tree scope are below those of an outer one.
// Mirrors
// StyleCascade::ResolveRevertLayer (core/css/resolver/style_cascade.cc:
// 1558-1574 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which searches the
// declarations of the property instead.
type revertLayerResolver struct {
	style *Style
	// origin is the style before any author rule, what `revert` goes to.
	origin allShorthandRevertSnapshot
	// starts holds the style at the start of each layer entered. The normal
	// pass enters every layer first.
	starts map[cascadeLayerKey]cascadeStart
	// first is the start of the first layer entered, the origin with the
	// hidden attribute's hint; empty once
	// that layer has it, or a style attribute was applied before any.
	first cascadeStart
	// deferred holds, under its storage key, each property that a declaration
	// left with a value of resolvesAfterCascade: a `revert-layer` that it is
	// or yields goes back to the start of that declaration's layer
	// (belowLayer).
	deferred map[string]*deferredRevertLayer
	// cascade substitutes, once every declaration is applied
	// (resolveSubstitutedKeywords).
	cascade *styleCascade
	// node is the element attr() reads its attributes from, a
	// pseudo-element's originating one
	// (StyleCascade::ResolveAttrInto's GetUltimateOriginatingElementOrSelf,
	// core/css/resolver/style_cascade.cc:2424 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2470 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	node *html.Node
}

// cascadeStart is what the cascade held at the start of a layer: the values
// of the style, with revertLayerResolver.deferred and Style.cascadePositions
// for the declarations they are of.
type cascadeStart struct {
	values    allShorthandRevertSnapshot
	deferred  map[string]*deferredRevertLayer
	positions map[string]cascadePosition
}

// startHere is the cascadeStart of a layer that begins now.
func (r *revertLayerResolver) startHere() cascadeStart {
	return cascadeStart{snapshotForAllRevert(r.style), maps.Clone(r.deferred), maps.Clone(r.style.cascadePositions)}
}

// deferredRevertLayer is the value of resolvesAfterCascade that a declaration
// left a property with, and the start of the declaration's layer. The
// declarations that start holds were all applied before this one.
type deferredRevertLayer struct {
	value string
	start cascadeStart
	// below is the same for the last such declaration applied to the
	// property before this one, nil when there is none.
	below *deferredRevertLayer
}

// find returns the entry for the declaration that left value, d or one
// below it; nil when there is none.
func (d *deferredRevertLayer) find(value string) *deferredRevertLayer {
	for ; d != nil && d.value != value; d = d.below {
	}
	return d
}

// deferRevertLayer notes that the declaration of property just applied, of
// a layer that began with start, is of a value that resolvesAfterCascade.
func (r *revertLayerResolver) deferRevertLayer(property, value string, start cascadeStart) {
	substitutes := containsSubstitutionFunction(value)
	if !substitutes && !isRevertLayer(value) {
		return
	}
	keys, left := []string{storageKey(property)}, value
	if held := pendingSubstitutionKeys(property); held != nil && !strings.HasPrefix(value, pendingSubstitutionPrefix) {
		keys = held
		if substitutes {
			left = pendingSubstitutionValue(property, value)
		}
	}
	for _, key := range keys {
		stored := r.style.Properties[key]
		// Some shorthands leave the keyword in lower case.
		if stored != left && (substitutes || !isRevertLayer(stored)) {
			continue // dropped, or not kept as declared
		}
		if r.deferred == nil {
			r.deferred = make(map[string]*deferredRevertLayer)
		}
		r.deferred[key] = &deferredRevertLayer{value: stored, start: start, below: r.deferred[key]}
	}
}

// resolvesAfterCascade reports whether value, a declared one, is resolved
// only once every declaration is applied (substitute): it has something to
// substitute, or it is a `revert-layer`, which may go back to such a value or
// to a declaration of the property's direction-aware counterpart, which the
// computed writing-mode and direction decide.
func resolvesAfterCascade(value string) bool {
	return isRevertLayer(value) || containsSubstitutionFunction(value)
}

// isTreeOrderKey reports whether key is a treeScopedName's treeOrderKey, a
// `revert-layer` under which goes back with the name's.
func isTreeOrderKey(key string) bool {
	return slices.ContainsFunc(treeScopedNames[:], func(name treeScopedName) bool { return name.treeOrderKey == key })
}

// belowLayer is the value a `revert-layer` that is or comes of the
// declaration d gives property, set being false when nothing below d's layer
// declares it, and the entry of the declaration that value is of. A nil d is
// a declaration of the origin, the presentation attributes with the user
// agent's: as an attribute is only used where the user agent has no value,
// nothing is below it. Every other step is to a declaration applied before d,
// so following the values ends. Mirrors StyleCascade::ResolveRevertLayer
// (core/css/resolver/style_cascade.cc:1558-1574 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1593-1630 @
// feb46ee808abee961e9321277b70b55697d3f8ad), where it is `unset` when
// CascadeMap::FindRevertLayer finds nothing.
func (r *revertLayerResolver) belowLayer(property string, d *deferredRevertLayer) (restored string, set bool, below *deferredRevertLayer) {
	if d == nil {
		return "", false, nil
	}
	key, restored, set := r.declarationIn(d.start, property)
	if !set {
		_, restored, set = r.declarationIn(cascadeStart{values: r.origin}, property)
		return restored, set, nil
	}
	return restored, set, d.start.deferred[key].find(restored)
}

// originValue is the value `revert` gives property, false when it is as if
// not declared. A value to substitute and a CSS-wide keyword are a
// presentation attribute's, which `revert` passes over:
// TargetOriginForRevert (core/css/resolver/style_cascade.cc:179-193 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) goes from the author origin to
// the user's.
func (r *revertLayerResolver) originValue(property string) (string, bool) {
	_, value, set := r.declarationIn(cascadeStart{values: r.origin}, property)
	_, wide := cssWideKeyword(value)
	return value, set && !wide && !containsSubstitutionFunction(value)
}

// declarationIn returns the value property, a storage key, has in start and
// the key it is under: its own, or that of its direction-aware counterpart
// when that is declared later, as the two are one property to the cascade
// (StyleCascade::ResolveSurrogate, core/css/resolver/style_cascade.cc:
// 3096-3106 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3163-3173 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *revertLayerResolver) declarationIn(start cascadeStart, property string) (key, value string, set bool) {
	value, set = start.values[property]
	counterpart := r.cascade.directionAwareCounterpart(property)
	if other, declared := start.values[counterpart]; declared && (!set || start.positions[counterpart].after(start.positions[property])) {
		return counterpart, other, true
	}
	return property, value, set
}

// copy returns the layers for a second application, as
// StyleResolver::ApplyAnimatedStyle applies the cascade that the base style
// was applied from (core/css/resolver/style_resolver.cc:2623-2636 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It must be made before the
// first one, which computes the values in place. What only the collection
// writes is shared.
func (r *revertLayerResolver) copy() *revertLayerResolver {
	layers := *r
	layers.style = r.style.Clone()
	layers.style.cascadePositions = maps.Clone(r.style.cascadePositions)
	layers.style.cascadeSeq = r.style.cascadeSeq
	return &layers
}

// declaresAnimation reports whether the element may have CSS animations. It
// must be asked before the declarations are computed.
func (r *revertLayerResolver) declaresAnimation() bool {
	name, declared := r.style.Properties["animation-name"]
	return declared && !strings.EqualFold(strings.TrimSpace(name), "none")
}

// resolveSubstitutedKeywords runs once every declaration is cascaded. It
// computes the element's custom properties, with those it inherits from
// parent, and substitutes the var(), env() and attr() of every other
// property (substitute). active, nil in the first application, enters the
// cascade before that, so that a var() reads what an animation or a
// transition gives a custom property.
func (r *revertLayerResolver) resolveSubstitutedKeywords(parent *Style, active *activeInterpolations) {
	if active != nil {
		r.keepAnimationAffectingProperties(active.base)
	}
	r.cascade = newStyleCascade(r.style, parent, r)
	if active != nil {
		active.addInterpolations(r.cascade)
	}
	r.substitute()
}

// keepAnimationAffectingProperties leaves the animation and transition
// properties as they are in base: they are not applied again, so an animated
// custom property does not change them (the kNotAnimation filter of
// StyleResolver::ApplyAnimatedStyle, core/css/resolver/
// style_resolver.cc:2634 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *revertLayerResolver) keepAnimationAffectingProperties(base *Style) {
	s := r.style
	for property := range s.Properties {
		if !isAnimationAffectingProperty(property) {
			continue
		}
		if value, ok := base.Properties[property]; ok {
			s.Properties[property] = value
		} else {
			delete(s.Properties, property)
		}
	}
	delete(s.Properties, animationNameScope.treeOrderKey)
	s.animationNameTreeScope, s.animationNameInherited = base.animationNameTreeScope, base.animationNameInherited
}

// substitute leaves in style the computed custom properties, and in each
// other property what its value substitutes to (styleCascade.resolve). A
// property that this gives a CSS-wide keyword holds it as if declared, for
// the passes that resolve keywords, and its names (treeScopedNames) no longer
// have the scope of the declaration. A `revert-layer` goes back to the layer
// below the declaration's own, with the scope its names have there, and what
// it goes back to is resolved in turn. Mirrors StyleCascade::Resolve, which
// substitutes (ResolveSubstitutions) before it asks whether the value is a
// CSS-wide keyword, and ResolveRevert / ResolveRevertLayer resolving the
// value, with GetTreeScope, of the priority gone back to
// (core/css/resolver/style_cascade.cc:1174-1207, :1524-1574 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1208-1242, :1567-1630 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *revertLayerResolver) substitute() {
	s := r.style
	// The corners hold a pending border-radius too.
	pendingRadius := strings.HasPrefix(s.Properties["border-radius"], pendingSubstitutionPrefix)
	if pendingRadius {
		delete(s.Properties, "border-radius")
	}
	var pending []string
	for prop, value := range s.Properties {
		if !isCustomProperty(prop) && resolvesAfterCascade(value) && !isTreeOrderKey(prop) {
			pending = append(pending, prop)
		}
	}
	// The writing-mode and direction come first, for the others'
	// directionAwareCounterpart (StyleCascade::ApplyCascadeAffecting,
	// core/css/resolver/style_cascade.cc:611-652 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	slices.SortFunc(pending, func(a, b string) int {
		if first := setsFlowDirection(a); first != setsFlowDirection(b) {
			if first {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	for _, prop := range pending {
		value := s.Properties[prop]
		// nil for a property with no scoped names, which has no record of
		// their tree order to keep in step.
		name := treeScopedNameOf(prop)
		for d, set := r.deferred[prop].find(value), true; set && resolvesAfterCascade(value); {
			computed := r.cascade.resolve(prop, value)
			keyword, wide := cssWideKeyword(computed)
			s.Properties[prop] = computed
			if keyword != "revert-layer" {
				if wide && name != nil {
					delete(s.Properties, name.treeOrderKey)
				}
				break
			}
			if name != nil && d != nil {
				revertLayerProperty(s, name.treeOrderKey, r.origin, d.start.values)
			}
			value, set, d = r.belowLayer(prop, d)
			s.setReverted(prop, value, set)
		}
	}
	if pendingRadius {
		s.holdBorderRadiusWhole()
	}
	// The custom properties come last, as in StyleCascade::ApplyMatchResult
	// (style_cascade.cc:807-849 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	r.cascade.applyCustomProperties(s)
}

func newRevertLayerResolver(node *html.Node, style *Style, origin allShorthandRevertSnapshot) *revertLayerResolver {
	return &revertLayerResolver{
		node:   node,
		style:  style,
		origin: origin,
		starts: map[cascadeLayerKey]cascadeStart{},
		first:  cascadeStart{values: origin},
	}
}

// enterLayerOf returns the start of rule's layer. It is called before each
// rule is applied, a pass's rules in cascade order.
func (r *revertLayerResolver) enterLayerOf(rule *Rule) cascadeStart {
	layer := cascadeLayerKey{rule.treeOrder, rule.layerPriority}
	start, ok := r.starts[layer]
	if !ok {
		if start = r.first; start.values == nil {
			start = r.startHere()
		}
		r.first = cascadeStart{}
		r.starts[layer] = start
	}
	return start
}

// withImportant returns what an !important `revert-layer` in the style
// attribute goes back to: snap, what the normal declarations of the rules
// left before it, with the !important ones of the element's own tree
// scope. They lose to the attribute's but are in layers below it;
// those of any other rule that loses to it are not. rules are in
// importantCascadeOrder.
func (r *revertLayerResolver) withImportant(snap cascadeStart, rules []Rule, collector *elementRuleCollector) cascadeStart {
	var own []Rule
	for _, rule := range rules {
		if rule.treeOrder == collector.elementTreeOrder {
			own = append(own, rule)
		}
	}
	if len(own) == 0 {
		return snap
	}
	below := revertLayerResolver{
		style: &Style{
			Properties:       maps.Clone(snap.values),
			cascadePositions: maps.Clone(snap.positions),
			cascadeSeq:       r.style.cascadeSeq,
		},
		origin:   r.origin,
		starts:   r.starts,
		deferred: maps.Clone(snap.deferred),
	}
	below.applyRules(own, true, map[string]bool{}, nil, func(rule *Rule, property string) {
		below.style.setCascadePosition(property, cascadeRankAuthorImportant)
		collector.recordNameScope(below.style, property, rule)
	})
	return below.startHere()
}

// applyRules applies one pass over rules, in cascade order: the important
// declarations or the others, of the properties allowed takes. applied is
// called for each property set, with the rule that set it.
func (r *revertLayerResolver) applyRules(rules []Rule, important bool, importantProps map[string]bool, allowed func(string) bool, applied func(rule *Rule, property string)) {
	for i := range rules {
		rule := &rules[i]
		start := r.enterLayerOf(rule)
		visitedOnly, takes := selectorMatchesVisited(rule.Selector), allowed
		if visitedOnly {
			takes = func(property string) bool {
				return setsVisitedAllowed(property) && (allowed == nil || allowed(property))
			}
		}
		applyDeclarationPass(r.style, rule.DeclarationResult, important, importantProps, takes, func(property, value string) {
			applyDeclarationWithVisitedFilter(r.style, property, value, visitedOnly)
			r.deferRevertLayer(property, value, start)
			applied(rule, property)
		})
	}
}

// cascadeOrderLess orders two matched rules of one tree scope for the
// cascade: layer, then specificity, then scope proximity (the
// nearer scoping root wins, an unscoped rule losing to any scoped one),
// with the stable sort keeping source order last. Mirrors
// ElementRuleCollector::SortMatchedRules' {layer, specificity, -proximity,
// sheet index, rule index} (cascade_priority.h:66-70 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func cascadeOrderLess(a, b *Rule) bool {
	if a.layerPriority != b.layerPriority {
		return a.layerPriority < b.layerPriority
	}
	if a.Selector.Specificity != b.Selector.Specificity {
		return a.Selector.Specificity < b.Selector.Specificity
	}
	return a.cascadeProximity() > b.cascadeProximity()
}

// ComputeStyle computes the final style for a node by applying the cascade.
// ctx is the owning document's ParserContext — used to resolve url() tokens
// inside the node's inline `style=""` attribute at parse time. Pass nil for
// "no base URL" (test fixtures that don't exercise URL composition).
//
// CSS animations are sampled at local time 0 and node's running-animation
// records are left untouched; the document cascade (ApplyStylesToDocument)
// samples them against the document timeline instead. @container rules
// never match here: they need the ancestors' computed styles, which only
// the document cascade has.
func ComputeStyle(node *html.Node, stylesheets []*Stylesheet, viewportWidth, viewportHeight float64, ctx *ParserContext) *Style {
	resolver := &styleResolver{stylesheets: stylesheets, viewport: frameViewport(viewportWidth, viewportHeight), ctx: ctx}
	declarations := resolver.collectDeclarations(node, nil)
	var again *collectedDeclarations
	if declarations.layers.declaresAnimation() {
		again = declarations.copy()
	}
	declarations.apply(nil, nil)
	if again == nil {
		return declarations.takeStyle()
	}
	cascade := declarations.layers.cascade
	active := newActiveInterpolations(cascade, declarations.resolveAnimations(), nil, declarations.importantProps)
	if !active.isEmpty() {
		active.base = underlyingAnimationStyle(declarations.layers.style, cascade)
		again.apply(nil, active)
		declarations = *again
	}
	style := declarations.takeStyle()
	style.currentAnimations |= active.currentAnimations
	return style
}

// styleResolver is what one cascade of a document resolves each element's
// style with. The styles keep it (Style.resolver), for their pseudo-elements'
// transitions (ApplyPseudoElementTransitions). Mirrors StyleResolver
// (core/css/resolver/style_resolver.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which the document owns.
type styleResolver struct {
	// stylesheets is the active style sheets.
	stylesheets []*Stylesheet
	viewport    styleViewport
	// ctx is ComputeStyle's.
	ctx *ParserContext
	// fontSelector is ApplyStylesToDocumentWithFontSelector's.
	fontSelector FontSelector
	// timeline is the document's; nil for a probe, which is not the
	// element's style recalc.
	timeline *html.DocumentTimeline
	// runsTransitions is whether this is a style recalc of a document that
	// runs CSS transitions (ApplyStylesAndTransitionsToDocument).
	runsTransitions bool
	// baseDir is the document's (Style.BaseDir).
	baseDir string
	// colorSchemes is the document's (Style.documentColorSchemes).
	colorSchemes documentColorSchemes
	// styles is the styles resolved so far, complete with the values of the
	// animations and transitions: Node::GetComputedStyle during a style
	// recalc. nil for a probe.
	styles map[*html.Node]*Style
	// afterChangeStyles keeps, by root, what ensureAncestorStyles returned,
	// so that the elements below an animating ancestor do not each resolve
	// the ancestors between again. nil keeps nothing. No Blink analog:
	// performance only (CSSAnimations::EnsureAfterChangeStyle,
	// core/animation/css/css_animations.cc:3187-3233 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, resolves them each time).
	afterChangeStyles map[*html.Node]map[*html.Node]*Style
	stats             styleResolverStats
}

// styleResolverStats counts what a styleResolver did. Mirrors
// StyleResolverStats (core/css/resolver/style_resolver_stats.h:42-63 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), of which it has the first two
// counters.
type styleResolverStats struct {
	// elementsStyled is the elements resolveStyle resolved, each as often as
	// it was (IncrementResolvedStyleCounters, style_resolver.cc:1340-1351 @
	// the same).
	elementsStyled int
	// stylesAnimated is how many of them had their declarations applied a
	// second time, for the values of their animations and transitions
	// (style_resolver.cc:1405-1407 @ the same).
	stylesAnimated int
	// ancestorsEnsured is how often an ancestor's style was resolved for the
	// after-change style of an element below it (ensureAncestorStyles). No
	// Blink analog: Blink does not count them.
	ancestorsEnsured int
}

// styleViewport is the two viewport sizes style resolution reads. Blink
// keeps them apart: media queries see the frame's size, root scrollbars
// included (MediaValues::CalculateViewportWidth / CalculateViewportHeight →
// LocalFrameView::ViewportSizeForMediaQueries,
// third_party/blink/renderer/core/css/media_values.cc:109-121,
// core/frame/local_frame_view.cc:962-976 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and viewport units resolve
// against that size less the root's unconditional scrollbars
// (LayoutView::SmallViewportSizeForViewportUnits →
// SubtractUnconditionalScrollbarsFromViewportUnits,
// core/layout/layout_view.cc:937-956).
type styleViewport struct {
	// width and height are the frame's size: what @media rules and
	// @import media query lists are evaluated against, as a sheet's media
	// attribute is (ActiveDocumentStylesheets).
	width, height float64
	// unitsWidth and unitsHeight are what vw / vh / vmin / vmax resolve
	// against (Style.ViewportWidth / ViewportHeight).
	unitsWidth, unitsHeight float64
}

// frameViewport is the styleViewport of a frame of the given size with no
// scrollbar taken from its viewport units.
func frameViewport(width, height float64) styleViewport {
	return styleViewport{width: width, height: height, unitsWidth: width, unitsHeight: height}
}

// collectedDeclarations is an element's cascade with every declaration in
// place and none computed: what StyleCascade holds between
// CollectDeclarationsIfNeeded and the rest of Apply
// (core/css/resolver/style_cascade.cc:297-298 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :294-295 @
// feb46ee808abee961e9321277b70b55697d3f8ad). What follows computes the
// values in place, in layers.style: apply, then takeStyle, each once. A copy
// made before apply can go through them again, with the values of the
// animations and transitions.
type collectedDeclarations struct {
	resolver  *styleResolver
	layers    *revertLayerResolver
	collector elementRuleCollector
	// authorLook is of an input button or a text field (html.IsTextButton,
	// html.IsTextField) only.
	authorLook authorLook
	// importantProps are the properties an !important declaration won, which
	// no animation overrides.
	importantProps map[string]bool
}

// collectDeclarations matches the rules of node and cascades their
// declarations and those of its style attribute over the user agent's style,
// and the user agent's !important ones over them.
//
// frame is node's styleScopeFrame during the document's cascade pass, nil for
// a probe. @container rules are matched against r.styles; a probe, which has
// none, matches none.
func (r *styleResolver) collectDeclarations(node *html.Node, frame *styleScopeFrame) collectedDeclarations {
	finalStyle := NewStyle()

	// Phase 17: Apply user agent (default browser) styles first
	applyUserAgentStyles(node, finalStyle)
	dir := readDirAttr(node)
	applyUABidiRendering(node, dir, finalStyle)

	// Map HTML presentational attributes to CSS (lower priority than stylesheets)
	applyPresentationalAttributes(node, finalStyle)
	applyDirPresentationalHint(node, dir, finalStyle)
	applyLanguagePresentationalHint(node, finalStyle)

	// CSS Cascade 3 §8 (`all` shorthand) + CSS Cascade 4 §6.1.2 (`revert`):
	// `revert` rolls the cascade back to the previous origin's cascaded value.
	// Capture the UA + presentational-attribute baseline now so post-cascade
	// resolveAllRevertValues can replay it for any longhand whose author-origin
	// declaration ended up as the `revert` sentinel.
	revertSnap := snapshotForAllRevert(finalStyle)

	// Collect the matching rules, in cascade order: layer, specificity, scope
	// proximity
	collector := elementRuleCollector{
		element:        node,
		frame:          frame,
		styles:         r.styles,
		viewportWidth:  r.viewport.width,
		viewportHeight: r.viewport.height,
		documentSheets: r.stylesheets,
	}
	matchAuthorRules(&collector)
	allRules := collector.result

	// Track which properties have been set with !important
	importantProps := make(map[string]bool)

	// Apply rules in order (lower specificity first, higher specificity overwrites).
	// Within a rule, the `all` shorthand must be applied BEFORE every other
	// declaration so subsequent longhands in the same rule (e.g. `all: unset;
	// color: green;`) override the reset. Per CSS Cascade 3 §8, this matches
	// the typical author idiom and Blink's StyleBuilder ordering where `all`
	// is processed before sibling longhand declarations in the same block.
	//
	// CSS Selectors 4 §17.2: declarations from a rule whose selector contains
	// `:visited` are filtered to the visitedAllowedProperties subset before
	// being applied. The non-color longhands a `:visited` rule names (or that
	// `all` would expand to) silently drop, preserving user-browsing-history
	// privacy. Mirrors Blink's StyleResolverState IsVisitedDependentProperty
	// gating at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	layers := newRevertLayerResolver(node, finalStyle, revertSnap)
	// The hidden attribute's hint is over what `revert` goes to and under
	// every layer.
	if applyHiddenPresentationalHint(node, finalStyle) {
		layers.first = layers.startHere()
	}
	var look authorLook
	if html.IsTextButton(node) || html.IsTextField(node) {
		look = make(authorLook)
	}
	applyRules := func(rules []Rule, important bool, rank int8) {
		layers.applyRules(rules, important, importantProps, nil, func(rule *Rule, property string) {
			finalStyle.setCascadePosition(property, rank)
			collector.recordNameScope(finalStyle, property, rule)
			if look != nil {
				look.record(property, rule.Declarations[property])
			}
		})
	}

	// Inline styles have highest specificity (specificity = 1000).
	// CSS Cascade 5 §6.4.1 step 3 places the style-attribute origin between
	// the unlayered author bucket and the !important author bucket. For
	// `revert-layer` purposes (CSS Cascade 5 §6.1.3) it is its own
	// cascade-layer-like origin, so we snapshot the cascade state
	// IMMEDIATELY before applying its normal declarations — revert-layer in
	// inline styles then rolls back to that pre-inline state, restoring
	// the unlayered/layered author value the stylesheets produced
	// (revert-layer-009).
	//
	// An inline normal declaration stays below an author !important one; an
	// inline !important declaration sorts above it, and joins importantProps
	// so the animation origin cannot override it either (CascadePriority
	// with is_inline_style, StyleCascade @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; CSS Cascade 5 §6.4).
	var inline *DeclarationResult
	if styleAttr, ok := node.GetAttribute("style"); ok {
		inline = parseInlineDeclarations(styleAttr, r.ctx)
	}
	// The snapshot is only for a value that goes back to it.
	inlineReverts := false
	if inline != nil {
		for _, value := range inline.Declarations {
			if inlineReverts = resolvesAfterCascade(value); inlineReverts {
				break
			}
		}
	}
	var preInlineSnap cascadeStart
	applyInline := func(important bool, layerSnap cascadeStart, rank int8) {
		applyInlineDeclarations(finalStyle, inline, important, importantProps, func(property string) {
			finalStyle.setCascadePosition(property, rank)
			collector.recordNameScope(finalStyle, property, nil)
			layers.deferRevertLayer(property, inline.Declarations[property], layerSnap)
			if look != nil {
				look.record(property, inline.Declarations[property])
			}
		})
	}

	// The normal declarations come first, so that the resolver has the start
	// of every layer. The rules of outer tree scopes, ::part() ones, come
	// after the style attribute, which belongs to the element's own scope,
	// and take its rank.
	outer := slices.IndexFunc(allRules, func(rule Rule) bool { return rule.treeOrder > collector.elementTreeOrder })
	if outer < 0 {
		outer = len(allRules)
	}
	applyRules(allRules[:outer], false, cascadeRankAuthorNormal)
	if inline != nil {
		if inlineReverts {
			preInlineSnap = layers.startHere()
		}
		applyInline(false, preInlineSnap, cascadeRankInlineNormal)
		layers.first = cascadeStart{} // no layer begins with the origin now
	}
	applyRules(allRules[outer:], false, cascadeRankInlineNormal)

	// Apply the !important declarations, in their reversed order
	// (importantCascadeOrder). Those of an inner tree scope, a :host rule's,
	// come after the style attribute's, which belongs to the element's own
	// scope; they take its rank, above the author's.
	importantRules := importantCascadeOrder(allRules)
	inner := slices.IndexFunc(importantRules, func(rule Rule) bool { return rule.treeOrder < collector.elementTreeOrder })
	if inner < 0 {
		inner = len(importantRules)
	}
	applyRules(importantRules[:inner], true, cascadeRankAuthorImportant)
	if inline != nil && len(inline.Important) > 0 {
		below := preInlineSnap
		if inlineReverts {
			below = layers.withImportant(preInlineSnap, importantRules, &collector)
		}
		applyInline(true, below, cascadeRankInlineImportant)
	}
	applyRules(importantRules[inner:], true, cascadeRankInlineImportant)

	// User-agent !important declarations also outrank the animation origin,
	// so they join the author !important properties activeInterpolations
	// skips.
	for _, p := range applyUserAgentImportantStyles(node, finalStyle) {
		importantProps[p] = true
	}

	return collectedDeclarations{
		resolver:       r,
		layers:         layers,
		collector:      collector,
		authorLook:     look,
		importantProps: importantProps,
	}
}

// mayTransition reports whether node, whose declarations these are, can have
// a transition to start, to end or in effect: it has a running one, or it had
// a style before this recalc and declares what makes a transition list
// (transitionLonghands) (StyleResolver's HasAnimationsOrTransitions, core/css/resolver/
// style_resolver.cc:260-265 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *collectedDeclarations) mayTransition() bool {
	node := d.layers.node
	if node.ElementAnimations != nil && len(node.ElementAnimations.Transitions) > 0 {
		return true
	}
	if node.ComputedStyle == nil {
		return false
	}
	_, declaresShorthand := d.layers.style.Properties["transition"]
	_, declaresProperty := d.layers.style.Properties["transition-property"]
	return declaresShorthand || declaresProperty
}

// copy returns the declarations for a second application
// (revertLayerResolver.copy).
func (d *collectedDeclarations) copy() *collectedDeclarations {
	again := *d
	again.layers = d.layers.copy()
	return &again
}

// apply computes the collected declarations. parent is the parent element's
// computed style (nil for the root or a probe), whose custom properties
// pending substitutions resolve against, and whose font the element's own
// computes against. active is nil in the first application, which gives the
// base style. In the second it is the values of the element's animations and
// transitions, which are applied with the declarations
// (StyleResolver::ApplyAnimatedStyle, core/css/resolver/
// style_resolver.cc:2611-2636 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *collectedDeclarations) apply(parent *Style, active *activeInterpolations) {
	layers, finalStyle := d.layers, d.layers.style

	// Every declaration is cascaded: compute the custom properties, and
	// substitute them before the CSS-wide keywords they may yield.
	layers.resolveSubstitutedKeywords(parent, active)

	// CSS Cascade 4 §6.1.2 / §6.1.3 / Cascade 5 §6.1.3: resolve the CSS-wide
	// keywords that may reach the cascaded value as literal strings —
	// `initial`, `unset`, `revert`, and `revert-layer`. These appear either
	// as longhand-level declarations (e.g. `color: unset`) or as the sentinel
	// placed by the `all` shorthand. `inherit` is resolved later in
	// resolveInheritValues once the parent style is available.
	//
	// `revert` replays the UA + presentational-attribute snapshot taken
	// before author rules ran. `revert-layer` was resolved above. `unset`
	// behaves as `inherit` for inheritable properties (handled in
	// resolveInheritValues) or as `initial` otherwise. `initial` deletes
	// the property so the getter fallback returns the initial value, with
	// the exception of properties in nonDefaultInitialValues: every
	// inherited property, and those whose getter default differs from spec.
	resolveCSSWideKeywords(finalStyle, layers)
	d.collector.takeCounterStyleNameScopes(finalStyle)
	computeLegacyKeywords(finalStyle, parent)

	// Store viewport dimensions for viewport unit resolution (vw, vh, vmin,
	// vmax). Must precede the animations: keyframe interpolation resolves
	// viewport-relative length endpoints against this style (Blink's
	// StyleResolverState::CssToLengthConversionData carries the viewport
	// size throughout style resolution, animation sampling included).
	finalStyle.ViewportWidth = d.resolver.viewport.unitsWidth
	finalStyle.ViewportHeight = d.resolver.viewport.unitsHeight

	if active != nil {
		active.apply(finalStyle, layers.cascade, parent)
		return
	}
	d.collector.takeAnimationNameScope(finalStyle)
}

// resolveAnimations returns the CSS animations that the applied declarations
// name: animation-name and the other animation-* longhands have their values.
func (d *collectedDeclarations) resolveAnimations() []ResolvedAnimation {
	return resolveAnimations(d.layers.cascade, d.collector.findKeyframesMaps(d.layers.style.animationNameTreeScope))
}

// takeStyle returns the style with the declarations applied, before anything
// is inherited.
func (d *collectedDeclarations) takeStyle() *Style {
	node, finalStyle := d.layers.node, d.layers.style

	resolveAttrReferences(node, finalStyle)
	// sibling-index() / sibling-count() resolve for this element, also
	// before inheritance (resolveTreeCountingFunctions).
	resolveTreeCountingFunctions(node, finalStyle)

	// CSS Fonts 4 §11.4: collect all @font-feature-values rules from every
	// active stylesheet so font-variant-alternates' named values can resolve
	// at paint time. Shared by reference; never mutated post-cascade.
	finalStyle.FontFeatureValues = collectFontFeatureValues(d.resolver.stylesheets)

	// Snapshot the element's own cascaded longhands (Style.CascadedProps).
	// At this point Properties holds ONLY values the element's own cascade
	// set — inheritance runs later (resolveInheritValues /
	// ApplyInheritedProperties in finishStyle) — so the key set IS the
	// declared set. Literal `inherit` values re-inherit and are excluded.
	recordCascadedProps(finalStyle)

	return finalStyle
}

// recordCascadedProps snapshots the longhand names the element's own cascade
// set into style.CascadedProps (see that field's doc comment for consumer
// semantics and the Blink citation), and the ones it set to `inherit` into
// style.explicitInheritance. Must run BEFORE parent values are copied into
// Properties by inheritance.
func recordCascadedProps(style *Style) {
	props := make(map[string]bool, len(style.Properties))
	// applyCustomProperties has recorded the custom properties already.
	explicitInheritance := maps.Clone(style.explicitInheritance)
	for prop, val := range style.Properties {
		if explicitInheritance[prop] {
			continue
		}
		if isInheritKeyword(val) {
			if explicitInheritance == nil {
				explicitInheritance = make(map[string]bool)
			}
			explicitInheritance[prop] = true
			continue
		}
		props[prop] = true
	}
	style.CascadedProps = props
	style.explicitInheritance = explicitInheritance
}

// collectFontFeatureValues flattens all @font-feature-values rules across
// every stylesheet into a single slice sorted by cascade-layer priority
// (ascending — lowest priority first, so the LAST element wins on per-name
// collisions during the later-wins merge in LookupFontFeatureValues). Rules
// within the same layer preserve document order.
//
// Per CSS Fonts 4 §11.4 + CSS Cascade 5 §6.2: unlayered @font-feature-values
// rules dominate any layered rule, and within layered rules later-declared
// layers dominate earlier-declared. Mirrors Blink's
// FontFeatureValuesStorage layer-aware merge in
// font_feature_values_storage.cc at Chromium SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func collectFontFeatureValues(stylesheets []*Stylesheet) []FontFeatureValuesRule {
	var total int
	for _, ss := range stylesheets {
		if ss != nil {
			total += len(ss.FontFeatureValues)
		}
	}
	if total == 0 {
		return nil
	}
	out := make([]FontFeatureValuesRule, 0, total)
	for _, ss := range stylesheets {
		if ss == nil {
			continue
		}
		out = append(out, ss.FontFeatureValues...)
	}
	layerOrder := buildLayerOrder(stylesheets)
	sort.SliceStable(out, func(i, j int) bool {
		return layerPriority(out[i].LayerName, layerOrder) <
			layerPriority(out[j].LayerName, layerOrder)
	})
	return out
}

// resolveAttrReferences resolves the typed attr() references (CSS Values 5
// §11.5) in the `content` of node's style. An attr() in any other property is
// substituted in the cascade (styleCascade.resolveVariableReference), and the
// legacy attr(name) of `content` by ParseContentValues.
func resolveAttrReferences(node *html.Node, style *Style) {
	if node == nil || node.Type != html.ElementNode {
		return
	}
	if content := style.Properties["content"]; strings.Contains(content, "attr(") {
		style.Properties["content"] = resolveAttrInValue(content, node)
	}
}

// resolveAttrInValue resolves all attr() function calls in a CSS property value
// string, using element attributes for substitution. Handles:
//
//   - attr(<name> type(<color>))              — typed color
//   - attr(<name> type(<length>))             — typed length
//   - attr(<name> type(<number>))             — typed number
//   - attr(<name> type(<integer>))            — typed integer
//   - attr(<name> type(<percentage>))         — typed percentage
//   - attr(<name> type(<length-percentage>))  — typed length or percentage
//   - attr(<name> <unit>), attr(<name> number) — a number, with the unit
//   - attr(<name>), attr(<name> raw-string)   — string (skip for non-content)
//   - attr(<name> type(<type>), <fallback>)   — with fallback
//
// Resolution rules (CSS Values 5 §11.5):
//  1. Read the attribute from the element.
//  2. If absent → use fallback.
//  3. If present → try to parse as the specified type. Success → substitute.
//     Failure → use fallback.
//
// Returns the value with attr() calls substituted. An attr() that fails with
// no fallback is cut from the value. Blink instead takes an empty string for
// one with no type, and makes the declaration invalid for one with a type
// (StyleCascade::ResolveAttrInto, core/css/resolver/style_cascade.cc:2482-2500
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2531-2550 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func resolveAttrInValue(value string, node *html.Node) string {
	// Nothing before scanned is left to resolve.
	scanned := 0
	for {
		// Find the next "attr(" occurrence.
		idx := indexAttrFunction(value[scanned:])
		if idx < 0 {
			break
		}
		idx += scanned
		// Find the matching closing paren.
		openParen := idx + 4
		closeIdx := matchClosingParen(value, openParen)
		if closeIdx < 0 {
			break // malformed
		}
		inner := strings.TrimSpace(value[openParen+1 : closeIdx])

		// Parse the attr() arguments: <name> <attr-type>? [, <fallback>]?
		attrName, attrType, fallbackRaw := parseAttrArgs(inner)

		// Read the attribute value from the element.
		attrVal, attrPresent := "", false
		if node.Attributes != nil {
			attrVal, attrPresent = node.Attributes[attrName]
		}

		// Resolve to a CSS token.
		var substituted string
		var ok bool
		if attrPresent {
			substituted, ok = resolveAttrTyped(attrVal, attrType)
		}
		if !ok {
			// Attribute absent or failed type parse → the fallback,
			// empty where there is none.
			substituted = fallbackRaw
		}

		// A fallback is scanned for its own attr(); an attribute's text is
		// not, and a quote in it must not open a string for the scan.
		scanned = idx
		if ok {
			scanned += len(substituted)
		}
		value = value[:idx] + substituted + value[closeIdx+1:]
	}
	return value
}

// indexAttrFunction returns the byte index of the first "attr(" (ASCII
// case-insensitive) in s that is a function token: outside every string and
// escape, and not the end of a longer name. -1 if none.
func indexAttrFunction(s string) int {
	const attr = "attr("
	if !containsFoldASCII(s, attr) {
		return -1
	}
	idx := -1
	walkBlocks(s, func(i int, _ blockState) bool {
		if i+len(attr) > len(s) || !strings.EqualFold(s[i:i+len(attr)], attr) || i > 0 && isNameCodePoint(s[i-1]) {
			return true
		}
		idx = i
		return false
	})
	return idx
}

// parseAttrArgs parses the inner content of attr(…): returns the attribute
// name, the lowercased type (e.g. "<color>", "px", rawStringAttrType), and the raw
// fallback text (everything after the first top-level comma, or "" if absent).
//
// Handles:
//
//	"data-foo"                          → name="data-foo", type="raw-string", fallback=""
//	"data-foo px"                       → name="data-foo", type="px", fallback=""
//	"data-foo type(<color>)"            → name="data-foo", type="<color>", fallback=""
//	"data-foo type(<length>), 100px"    → name="data-foo", type="<length>", fallback="100px"
//	"data-foo type(<color>), green"     → name="data-foo", type="<color>", fallback="green"
func parseAttrArgs(inner string) (name, attrType, fallback string) {
	// Split at the first top-level comma.
	commaIdx := indexTopLevel(inner, ',')
	namePart := inner
	if commaIdx >= 0 {
		namePart = strings.TrimSpace(inner[:commaIdx])
		fallback = strings.TrimSpace(inner[commaIdx+1:])
	}
	// namePart is "<attrname>", or that and a type.
	// Split on whitespace.
	spaceIdx := strings.IndexByte(namePart, ' ')
	if spaceIdx < 0 {
		return strings.TrimSpace(namePart), rawStringAttrType, fallback
	}
	name = strings.TrimSpace(namePart[:spaceIdx])
	rest := strings.TrimSpace(namePart[spaceIdx+1:])
	// rest is "type(<type>)", raw-string or a unit.
	attrType = asciiToLower(rest)
	if strings.HasPrefix(attrType, "type(") && strings.HasSuffix(rest, ")") {
		attrType = strings.TrimSpace(attrType[5 : len(rest)-1])
	}
	return name, attrType, fallback
}

// rawStringAttrType is the type of an attr() that names none
// (CSSAttrType::GetDefaultValue, core/css/css_attr_type.cc:105-107 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const rawStringAttrType = "raw-string"

// isAttrUnit reports whether attrType, lowercased, is a unit attr() gives a
// number: `%`, or one of a length, angle, time, frequency or flex value
// (ConsumeDimensionUnitType, core/css/css_attr_type.cc:23-51 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isAttrUnit(attrType string) bool {
	switch attrType {
	case "%", "deg", "grad", "rad", "turn", "s", "ms", "hz", "khz", "fr":
		return true
	}
	return unitTypeToUnitCategory(attrType) == UnitCategoryLength
}

// resolveAttrTyped parses attrVal as the CSS type named by attrType and returns
// the resolved CSS token string. Returns ("", false) if the value cannot be
// parsed as the requested type.
//
// Supported types (CSS Values 5 §11.5):
//
//	"<color>"             — parses as a CSS color; returns normalized color if valid.
//	"<length>"            — parses as a CSS length with unit; must not be a bare number.
//	"<percentage>"        — parses as a CSS percentage (number%).
//	"<number>", "number"  — parses as a CSS number (integer or decimal).
//	"<integer>"           — parses as a CSS integer (whole number only).
//	"<length-percentage>" — parses as a CSS length or percentage.
//	"raw-string"          — always valid; returns attrVal as-is.
//	a unit (isAttrUnit)   — parses as a CSS number; returns it with the unit.
//
// All other type tokens return ("", false) (unsupported type → fallback).
func resolveAttrTyped(attrVal, attrType string) (string, bool) {
	v := strings.TrimSpace(attrVal)
	switch attrType {
	case rawStringAttrType:
		// String type: attr value is used as-is.
		return v, true
	case "<color>":
		// Must parse as a CSS color.
		if _, ok := ParseColor(v); ok {
			return v, true
		}
		return "", false
	case "<length>":
		// Must parse as a CSS length with a unit (bare number is NOT a valid length).
		// CSS Values 4 §6.1.2: a <length> requires a unit unless the value is 0.
		return validateCSSLength(v)
	case "<percentage>":
		return validateCSSPercentage(v)
	case "<length-percentage>":
		if resolved, ok := validateCSSLength(v); ok {
			return resolved, true
		}
		return validateCSSPercentage(v)
	case "<number>", "number":
		return validateCSSNumber(v)
	case "<integer>":
		return validateCSSInteger(v)
	default:
		if number, ok := validateCSSNumber(v); ok && isAttrUnit(attrType) {
			return number + attrType, true
		}
		// An unsupported type fails, so that the fallback is used.
		return "", false
	}
}

// validateCSSLength checks whether v is a valid CSS <length>: a dimension
// the length parser resolves, or 0. Returns the value as-is if valid, else
// ("", false). A bare number other than 0 is not a length (CSS Values 4
// §6.2).
func validateCSSLength(v string) (string, bool) {
	if v == "0" {
		return "0px", true
	}
	if _, err := strconv.ParseFloat(v, 64); err == nil || strings.ContainsAny(v, "(%") {
		return "", false
	}
	if _, ok := ParseLength(v); !ok {
		return "", false
	}
	return v, true
}

// validateCSSPercentage checks whether v is a valid CSS <percentage>.
func validateCSSPercentage(v string) (string, bool) {
	if !strings.HasSuffix(v, "%") {
		return "", false
	}
	numStr := strings.TrimSpace(v[:len(v)-1])
	if _, err := strconv.ParseFloat(numStr, 64); err == nil {
		return v, true
	}
	return "", false
}

// validateCSSNumber checks whether v is a valid CSS <number> (integer or decimal).
func validateCSSNumber(v string) (string, bool) {
	if token, ok := singleToken(v); ok && token.GetType() == NumberToken {
		return v, true
	}
	return "", false
}

// validateCSSInteger checks whether v is a valid CSS <integer>.
func validateCSSInteger(v string) (string, bool) {
	if _, err := strconv.ParseInt(v, 10, 64); err == nil {
		return v, true
	}
	return "", false
}

// ApplyStylesToDocument cascades doc with no font selector: font-relative
// units keep their unmeasured fallbacks (ex 0.5em, ch 0.5em, ic 1em, cap
// 0.7em). See ApplyStylesToDocumentWithFontSelector.
// Phase 22: Added viewport dimensions for media query evaluation
func ApplyStylesToDocument(doc *html.Document, viewportWidth, viewportHeight float64) map[*html.Node]*Style {
	return ApplyStylesToDocumentWithFontSelector(doc, viewportWidth, viewportHeight, nil)
}

// ApplyStylesToDocumentWithFontSelector cascades doc, building each element's
// font from fs as the cascade goes so ex / ch / ic / cap resolve against the
// element's own font metrics at computed-value time. Blink's StyleEngine owns
// the document's FontSelector and FontBuilder hands it to every Font it
// creates (core/css/resolver/font_builder.cc:644/682 @
// 5992657f556bcd9d207a4aca187488462f027cab). nil means no fonts.
//
// The slots of doc's shadow trees are filled first
// (Document.RecalcSlotAssignments): the pass goes over the flat tree.
func ApplyStylesToDocumentWithFontSelector(doc *html.Document, viewportWidth, viewportHeight float64, fs FontSelector) map[*html.Node]*Style {
	return applyStylesToDocument(doc, viewportWidth, viewportHeight, fs, false)
}

// ApplyStylesAndTransitionsToDocument is ApplyStylesToDocumentWithFontSelector
// for a document that runs CSS transitions: each element's transitions are
// updated from the style its previous recalc stored on it
// (html.Node.ComputedStyle), their values are in the styles, and each
// displayed element's new style is stored for the next recalc.
func ApplyStylesAndTransitionsToDocument(doc *html.Document, viewportWidth, viewportHeight float64, fs FontSelector) map[*html.Node]*Style {
	return applyStylesToDocument(doc, viewportWidth, viewportHeight, fs, true)
}

func applyStylesToDocument(doc *html.Document, viewportWidth, viewportHeight float64, fs FontSelector, runsTransitions bool) map[*html.Node]*Style {
	resolver := newDocumentStyleResolver(doc, viewportWidth, viewportHeight, fs, runsTransitions)
	resolver.applyStylesToNode(doc.Root, nil)
	// PostStyleUpdateScope::Apply (core/css/post_style_update_scope.cc:55 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	doc.RemoveFinishedTopLayerElements(func(element *html.Node) bool {
		return resolver.styles[element].OverlayCSSValue() == overlayAuto
	})
	return resolver.styles
}

// newDocumentStyleResolver assigns the slots of doc's shadow trees and returns
// the resolver for one style recalc of doc.
func newDocumentStyleResolver(doc *html.Document, viewportWidth, viewportHeight float64, fs FontSelector, runsTransitions bool) *styleResolver {
	doc.RecalcSlotAssignments()

	// The active sheets: every sheet whose media attribute matches the
	// frame's size, root scrollbars included, whatever viewport the units
	// below resolve against (ActiveDocumentStylesheets).
	stylesheets := ActiveDocumentStylesheets(doc, viewportWidth, viewportHeight)

	// Build the document's ParserContext once — used to resolve inline
	// `style=""` url() tokens at the same parse-time chokepoint that
	// ParseStylesheet uses for embedded sheets.
	ctx := NewParserContextFromDocument(doc)

	// CSS Values 4 §5.1.2: When non-overlay scrollbars are unconditionally
	// present on the root element, `vw`/`vh` resolve against the small
	// viewport (viewport minus classic scrollbar reservation). Mirrors
	// Blink's `LayoutView::ViewportSizeForViewportUnits` selection between
	// small/large viewport size at
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	//
	// We don't know the final layout-time html box until layout runs, so
	// detect unconditional scrollbars from the cascaded `overflow*`/`width`
	// properties: `overflow:scroll` unconditionally reserves; `overflow:
	// auto` with html.width that resolves larger than the viewport (e.g.
	// `width: 200%`) overflows the ICB and thus also reserves. A first-
	// pass cascade with the raw viewport gives us the cascaded overflow +
	// width to make the decision; the final pass uses the resulting
	// effective viewport size for all elements (consistent vw/vh across
	// the document, matching Blink).
	//
	// Only the units see the reduced size: @media rules, like the sheets'
	// media above, are evaluated against the frame's size (styleViewport).
	viewport := frameViewport(viewportWidth, viewportHeight)
	viewport.unitsWidth, viewport.unitsHeight = effectiveViewportForUnits(doc, stylesheets, viewportWidth, viewportHeight, ctx)

	return &styleResolver{
		stylesheets:     stylesheets,
		viewport:        viewport,
		ctx:             ctx,
		fontSelector:    fs,
		timeline:        doc.Timeline(),
		runsTransitions: runsTransitions,
		baseDir:         doc.BaseDir,
		colorSchemes:    colorSchemesOfDocument(doc),
		styles:          make(map[*html.Node]*Style),

		afterChangeStyles: make(map[*html.Node]map[*html.Node]*Style),
	}
}

// effectiveViewportForUnits returns the viewport (width, height) to use for
// vw/vh/vmin/vmax resolution. When the root `<html>` element has
// unconditional non-overlay scrollbars (overflow:scroll on either axis, or
// overflow:auto with content that overflows the ICB), the viewport is
// reduced by the classic scrollbar width on the affected axis. Mirrors the
// Blink `LayoutView::ViewportSizeForViewportUnits` switch between
// small/large viewport at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
//
// Performs a first-pass cascade for just the root html element using the
// raw viewport so we have its cascaded `overflow*` and `width` to inspect.
// The cascade is cheap (single element), and the result is discarded; the
// final cascade in ApplyStylesToDocument uses the reduced viewport size.
func effectiveViewportForUnits(doc *html.Document, stylesheets []*Stylesheet, viewportWidth, viewportHeight float64, ctx *ParserContext) (float64, float64) {
	if doc == nil || doc.Root == nil {
		return viewportWidth, viewportHeight
	}
	htmlNode := findHTMLElement(doc.Root)
	if htmlNode == nil {
		return viewportWidth, viewportHeight
	}
	// First-pass cascade for root html with raw viewport.
	rootStyle := ComputeStyle(htmlNode, stylesheets, viewportWidth, viewportHeight, ctx)
	if rootStyle == nil {
		return viewportWidth, viewportHeight
	}

	// The thickness layout reserves for the root's scrollbars.
	scrollbarWidth := ScrollbarThickness(rootStyle.GetScrollbarWidth())

	reduceX, reduceY := scrollbarReservationForRoot(rootStyle, viewportWidth, viewportHeight)
	effW := viewportWidth
	effH := viewportHeight
	if reduceX {
		effW -= scrollbarWidth
	}
	if reduceY {
		effH -= scrollbarWidth
	}
	// The viewport never goes below empty
	// (LayoutView::SubtractUnconditionalScrollbarsFromViewportUnits,
	// core/layout/layout_view.cc:939-950 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	return max(0, effW), max(0, effH)
}

// scrollbarReservationForRoot reports whether the root html element will
// have unconditional non-overlay scrollbars on the inline / block axes,
// indicating that vw / vh should resolve against the small viewport.
//
// Returns (reduceX, reduceY). reduceX is true when the X-axis scrollbar
// reservation is unconditional (overflow-x: scroll, or overflow-x: auto
// with html width that exceeds the viewport). Same for Y.
func scrollbarReservationForRoot(rootStyle *Style, viewportWidth, viewportHeight float64) (bool, bool) {
	if rootStyle == nil {
		return false, false
	}
	overflowX := rootStyle.GetOverflowX()
	overflowY := rootStyle.GetOverflowY()
	// overflow: scroll unconditionally reserves.
	scrollX := overflowX == OverflowScroll
	scrollY := overflowY == OverflowScroll
	// overflow: auto reserves only when content actually overflows. We
	// approximate the overflow check by comparing the cascaded `width` /
	// `height` against the viewport — when set to a value larger than the
	// viewport (e.g. `width: 200%` or `width: 1600px` on an 800px viewport),
	// the html element itself overflows the ICB and scrollbars appear.
	autoX := overflowX == OverflowAuto
	autoY := overflowY == OverflowAuto
	if autoX || autoY {
		w, h := rootDeclaredSizeAgainstViewport(rootStyle, viewportWidth, viewportHeight)
		if autoX && w > viewportWidth {
			scrollX = true
		}
		if autoY && h > viewportHeight {
			scrollY = true
		}
	}
	return scrollX, scrollY
}

// rootDeclaredSizeAgainstViewport returns the cascaded width and height of
// the root html element resolved against the viewport (for percentage /
// vw / vh values). Returns (0, 0) when not declared. Used by
// scrollbarReservationForRoot to detect when the root element overflows
// the ICB and triggers unconditional scrollbar reservation.
func rootDeclaredSizeAgainstViewport(rootStyle *Style, viewportWidth, viewportHeight float64) (float64, float64) {
	if rootStyle == nil {
		return 0, 0
	}
	var w, h float64
	ctx := rootStyle.cssToLengthConversionData()
	ctx.viewportWidth, ctx.viewportHeight = viewportWidth, viewportHeight
	if wVal, ok := rootStyle.Get("width"); ok {
		if length, ok := parseLengthFullWithCh(wVal, ctx); ok {
			w = length
		} else if pct, ok := ParsePercentage(wVal); ok {
			w = pct / 100.0 * viewportWidth
		}
	}
	if hVal, ok := rootStyle.Get("height"); ok {
		if length, ok := parseLengthFullWithCh(hVal, ctx); ok {
			h = length
		} else if pct, ok := ParsePercentage(hVal); ok {
			h = pct / 100.0 * viewportHeight
		}
	}
	return w, h
}

// findHTMLElement returns the root <html> element, or nil if none.
func findHTMLElement(node *html.Node) *html.Node {
	if node == nil {
		return nil
	}
	if node.Type == html.ElementNode && node.TagName == "html" {
		return node
	}
	for _, child := range node.Children {
		if found := findHTMLElement(child); found != nil {
			return found
		}
	}
	return nil
}

// ParseDocumentStylesheets parses all stylesheets from a document and
// returns the cached parses. Per-document caching (StyleSheetContents)
// lets the 4-6 callers within one layout pass share a single parse;
// see StyleSheetContents for the Blink-aligned wrapper.
//
// These are the document's sheets (document.styleSheets), whatever their
// media attribute; ActiveDocumentStylesheets is the ones that apply.
func ParseDocumentStylesheets(doc *html.Document) []*Stylesheet {
	return parsedStylesheets(DocumentStyleSheetContents(doc), nil)
}

// ActiveDocumentStylesheets returns the parsed sheets of doc that are
// active in a viewport of the given size: those whose media query list,
// the owner's media attribute, matches. Mirrors the active sheets
// StyleEngine::UpdateActiveStyleSheets collects, each through
// StyleEngine::RuleSetForSheet, which has no rule set for a sheet that
// fails CSSStyleSheet::MatchesMediaQueries (core/css/style_engine.cc:
// 674, :1016-1022 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A sheet that
// is not active gives the document nothing: no rules, pseudo-elements,
// @keyframes, @layer order, font faces or counter styles
// (ScopedStyleResolver::AppendActiveStyleSheets skips a sheet with no rule
// set, core/css/resolver/scoped_style_resolver.cc:114-141).
//
// The viewport is the frame's size, root scrollbars included: the size
// MediaValues::CalculateViewportWidth / CalculateViewportHeight read from
// LocalFrameView::ViewportSizeForMediaQueries (core/css/media_values.cc:
// 109-121, core/frame/local_frame_view.cc:962-976). Every caller passes
// that one size, so a sheet is active for all of them or for none.
func ActiveDocumentStylesheets(doc *html.Document, viewportWidth, viewportHeight float64) []*Stylesheet {
	return parsedStylesheets(DocumentStyleSheetContents(doc), NewMediaQueryEvaluator(newDocumentMediaValues(doc, viewportWidth, viewportHeight)))
}

// parsedStylesheets is the parse of each of sheets that parses, and that
// matches its media queries when evaluator is not nil.
func parsedStylesheets(sheets []*StyleSheetContents, evaluator *MediaQueryEvaluator) []*Stylesheet {
	out := make([]*Stylesheet, 0, len(sheets))
	for _, sheet := range sheets {
		if evaluator != nil && !sheet.MatchesMediaQueries(evaluator) {
			continue
		}
		parsed, err := sheet.ParsedStylesheet()
		if err == nil {
			out = append(out, parsed)
		}
	}
	return out
}

// DocumentFontFaces returns every @font-face rule in doc's active
// stylesheets (ActiveDocumentStylesheets) in a viewport of the given size,
// in order: the rules a document's StyleEngine::AddUserFontFaceRules
// registers (core/css/style_engine.cc:3612-3629 @
// 5992657f556bcd9d207a4aca187488462f027cab), and
// ScopedStyleResolver::AddFontFaceRules for each active author sheet
// (core/css/resolver/scoped_style_resolver.cc:83-105, :140 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func DocumentFontFaces(doc *html.Document, viewportWidth, viewportHeight float64) []FontFaceRule {
	var faces []FontFaceRule
	for _, sheet := range ActiveDocumentStylesheets(doc, viewportWidth, viewportHeight) {
		faces = append(faces, sheet.FontFaces...)
	}
	return faces
}

// DocumentCounterStyles returns every @counter-style rule in doc's active
// stylesheets in a viewport of the given size, in order: the rules
// ScopedStyleResolver::AddCounterStyleRules takes from each active author
// sheet (core/css/resolver/scoped_style_resolver.cc:107-112, :141 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func DocumentCounterStyles(doc *html.Document, viewportWidth, viewportHeight float64) []CounterStyleRule {
	return counterStyleRules(ActiveDocumentStylesheets(doc, viewportWidth, viewportHeight))
}

// DocumentStyleSheetContents returns doc's author sheets in tree order (the
// sheets document.styleSheets lists): the cached []*StyleSheetContents for
// doc, rebuilding it if Stylesheets has been mutated since the last call
// (length or any source text/href differs, or a sheet's base URL does).
//
// Each entry's ParserContext carries:
//   - BaseDir, derived per-source (sheetBaseDir): the document's base URL
//     when the sheet was made; for a <link> sheet the sheet's own location,
//     so url() refs inside it resolve against that.
//   - Fetcher = doc.CSSResourceFetcher, so @import resolution
//     (LOU-138 phase 6) loads imported sheets through the same fetcher
//     the HTML parser used for <link rel=stylesheet> fetches.
//
// The wrappers parse lazily on first ParsedStylesheet() call, so this
// function is cheap on the hot path — only the source-slice equality check
// runs per call.
func DocumentStyleSheetContents(doc *html.Document) []*StyleSheetContents {
	return styleSheetContents(doc, doc.Stylesheets, &doc.ParsedStylesheetsCache)
}

// TreeScopeStyleSheetContents returns the author sheets of the elements of
// scope: the document's (DocumentStyleSheetContents), or those in a shadow
// tree, none while its host is in no document.
func TreeScopeStyleSheetContents(scope *html.TreeScope) []*StyleSheetContents {
	doc := scope.GetDocument()
	switch {
	case doc == nil:
		return nil
	case scope.RootNode().IsShadowRoot():
		return styleSheetContents(doc, scope.Stylesheets, &scope.ParsedStylesheetsCache)
	}
	return DocumentStyleSheetContents(doc)
}

// styleSheetContents returns the sheets of sources, the list of a tree scope
// in doc whose cache is parsedCache.
func styleSheetContents(doc *html.Document, sources []html.StylesheetSource, parsedCache *any) []*StyleSheetContents {
	cached, _ := (*parsedCache).([]*StyleSheetContents)
	if cached != nil && styleSheetCacheMatches(cached, sources, doc.BaseDir) {
		return cached
	}
	// An element keeps its sheet while its source is unchanged, as Blink's
	// StyleElement / HTMLLinkElement keep sheet_ until their text or href
	// changes: rule mutations (insertRule / deleteRule) live on the sheet,
	// not the source.
	byOwner := make(map[*html.Node]*StyleSheetContents, len(cached))
	for _, c := range cached {
		if c.Owner != nil {
			byOwner[c.Owner] = c
		}
	}
	sheets := make([]*StyleSheetContents, len(sources))
	for i, source := range sources {
		if c := byOwner[source.Owner]; c != nil && styleSheetSourceMatches(c, source, doc.BaseDir) {
			// A media change keeps the sheet and resets its queries.
			c.SetMediaQueries(source.Media)
			sheets[i] = c
			continue
		}
		ctx := NewParserContext(sheetBaseDir(source, doc.BaseDir))
		ctx.Fetcher = doc.CSSResourceFetcher
		sheets[i] = NewStyleSheetContents(source.Text, ctx)
		sheets[i].Href = source.Href
		sheets[i].Owner = source.Owner
		sheets[i].SetMediaQueries(source.Media)
	}
	*parsedCache = sheets
	return sheets
}

// sheetBaseDir computes the per-sheet ParserContext BaseDir for a single
// source. Mirrors Blink's `CSSStyleSheet::BaseURL`
// (third_party/blink/renderer/core/css/css_style_sheet.cc:519 @
// chromium-main d4ecdfed88f962439247c2ad36b8fe47805b1520): external
// sheets resolve url() refs against their own response URL, not the
// owning document's, and a sheet keeps the base it was made with when a
// <base> changes the document's.
func sheetBaseDir(source html.StylesheetSource, docBaseDir string) string {
	if base, ok := source.CreationBaseURL(); ok {
		return base
	}
	// A source built without one: an empty Href gives docBaseDir.
	return urlpkg.ResolveBaseDir(source.Href, docBaseDir)
}

// styleSheetCacheMatches reports whether each cached StyleSheetContents
// still wraps the same source (Text + Href) at the same index under the
// same media attribute and with the same base URL. Per-field equality (not pointer
// identity) so that an HTML re-parse that produces the same sources
// doesn't force a re-parse of the CSS.
func styleSheetCacheMatches(cached []*StyleSheetContents, sources []html.StylesheetSource, docBaseDir string) bool {
	return slices.EqualFunc(cached, sources, func(s *StyleSheetContents, src html.StylesheetSource) bool {
		return s.Owner == src.Owner && s.hasMedia(src.Media) && styleSheetSourceMatches(s, src, docBaseDir)
	})
}

// styleSheetSourceMatches reports whether s was built from src: the same
// source text and href at the same base. The media attribute is not part
// of what a sheet is built from.
func styleSheetSourceMatches(s *StyleSheetContents, src html.StylesheetSource, docBaseDir string) bool {
	return s.Text == src.Text && s.Href == src.Href && s.Context.baseDir() == sheetBaseDir(src, docBaseDir)
}

// resolvePseudoInheritKeyword resolves any property whose value is the literal
// `inherit` keyword against the originating element's computed style (the
// pseudo-element's "parent"). Properties the parent does not have are dropped
// so they fall back to their initial value.
func resolvePseudoInheritKeyword(finalStyle *Style, parentStyles []*Style) {
	if len(parentStyles) == 0 || parentStyles[0] == nil {
		return
	}
	parent := parentStyles[0]
	for property, value := range finalStyle.Properties {
		// A logical longhand inherits through its physical one
		// (resolveDirectionAwareProperties).
		if !isInheritKeyword(value) || logicalLonghandStorageKeys[property] != "" {
			continue
		}
		finalStyle.setExplicitInheritance(property, true)
		if !inheritProperty(finalStyle, parent, property) {
			delete(finalStyle.Properties, property)
		}
	}
}

// Phase 11: ComputePseudoElementStyle computes the style for a pseudo-element
// Phase 22: Added viewport dimensions for media query evaluation
func ComputePseudoElementStyle(node *html.Node, pseudoElement string, stylesheets []*Stylesheet, viewportWidth, viewportHeight float64, parentStyles ...*Style) *Style {
	return computePseudoElementStyle(node, pseudoElement, stylesheets, nil, viewportWidth, viewportHeight, nil, nil, parentStyles...)
}

// ComputePseudoElementStyleInContainers is ComputePseudoElementStyle for a
// caller that has styles, the computed styles of node and its ancestors: a
// rule in an @container applies only when its query matches. The first
// candidate for the container is node itself
// (StyleRecalcContext::FromPseudoElementAncestors,
// core/css/style_recalc_context.cc:119-124 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func ComputePseudoElementStyleInContainers(node *html.Node, pseudoElement string, stylesheets []*Stylesheet, styles map[*html.Node]*Style, viewportWidth, viewportHeight float64) *Style {
	return computePseudoElementStyle(node, pseudoElement, stylesheets, styles, viewportWidth, viewportHeight, nil, nil, styles[node])
}

// ComputeHighlightPseudoElementStyle computes a HIGHLIGHT pseudo-element
// style (::selection / ::target-text / ::highlight(name)) under CSS
// Pseudo-4's highlight cascade (LOU-352): highlightParent is the SAME
// highlight's resolved style on the originating element's parent element,
// and every property not set by this element's own matching rules defaults
// to highlightParent's value — whether or not the property is normally
// inherited. Mirrors Blink's Element::StyleForHighlightPseudoElement
// (core/dom/element.cc:11294-11303) feeding StyleRequest.parent_override
// into StyleResolver::InitStyle's highlight branch ("the spec requires that
// we default all properties (whether or not defined as inherited) to parent
// values", core/css/resolver/style_resolver.cc:1521-1546), both @ Chromium
// main 72259ecfb56eacf259e21783dd2b31608ac951a3. A nil highlightParent is
// the root of the highlight inheritance chain (no ancestor has a resolved
// style for this highlight) and behaves exactly like
// ComputePseudoElementStyle.
func ComputeHighlightPseudoElementStyle(node *html.Node, pseudoElement string, stylesheets []*Stylesheet, viewportWidth, viewportHeight float64, highlightParent *Style, parentStyles ...*Style) *Style {
	return computePseudoElementStyle(node, pseudoElement, stylesheets, nil, viewportWidth, viewportHeight, nil, highlightParent, parentStyles...)
}

// computePseudoElementStyle is ComputePseudoElementStyle, with transitions,
// the values of its running transitions over its base style, and
// ComputeHighlightPseudoElementStyle's highlightParent, both nil for none.
// With styles nil the @container queries of the rules are not evaluated
// (ComputePseudoElementStyleInContainers).
func computePseudoElementStyle(node *html.Node, pseudoElement string, stylesheets []*Stylesheet, styles map[*html.Node]*Style, viewportWidth, viewportHeight float64, transitions *activeInterpolations, highlightParent *Style, parentStyles ...*Style) *Style {
	finalStyle := NewStyle()
	// Match within the originating element's frame (Style.scopeFrame).
	var frame *styleScopeFrame
	if len(parentStyles) > 0 {
		frame = parentStyles[0].scopeFrameOf(node)
	}

	if highlightParent != nil {
		seedHighlightInheritance(finalStyle, highlightParent, parentStyles)
	} else if len(parentStyles) > 0 && parentStyles[0] != nil {
		parent := parentStyles[0]
		// A pseudo-element inherits from its originating element exactly as
		// a child element does — every inherited property (Blink resolves it
		// with the originating element as parent; there is no
		// pseudo-element-specific list). E.g. a display:list-item ::before
		// needs list-style-*, a ::marker box writing-mode/direction, and a
		// highlight's light-dark() the originating color-scheme (LOU-356).
		ApplyInheritedFrom(finalStyle, parent)
	}

	// HTML UA stylesheet pseudo-element defaults: <q> generates its
	// quotation marks as ::before/::after open-quote/close-quote content
	// (Blink core/html/resources/html.css:115-121 @ Chromium
	// 906a32d8634edf17db094507908f439bd9b52de5). Set at UA-origin position —
	// before author rules are applied — so any author `content` declaration
	// on q::before/q::after overrides it in normal cascade order.
	if node.TagName == "q" {
		switch pseudoElement {
		case "before":
			finalStyle.Set("content", "open-quote")
		case "after":
			finalStyle.Set("content", "close-quote")
		}
	}

	if IsScrollButtonPseudoElement(pseudoElement) {
		applyScrollButtonUAStyle(finalStyle)
	}

	// The originating element's style, which a ::scroll-button() rule's
	// argument is read against.
	var originating *Style
	if len(parentStyles) > 0 {
		originating = parentStyles[0]
	}

	isBackdrop := pseudoElement == html.PseudoIDBackdrop
	if isBackdrop && originating.IsRenderedInTopLayer() {
		finalStyle.topLayerElement = node
	}
	isPopoverBackdrop := isBackdrop && node.IsPopoverInTopLayer()
	if isPopoverBackdrop {
		applyPopoverBackdropUserAgentStyles(finalStyle)
	}

	// Collect the matching rules for this pseudo-element, in cascade order:
	// layer, specificity, scope proximity
	collector := elementRuleCollector{
		element: node,
		pseudoStyleRequest: &pseudoStyleRequest{
			matches: func(rulePseudo string) bool {
				return pseudoElementRuleMatches(rulePseudo, pseudoElement, originating)
			},
			rulesOfDescendants: true,
		},
		frame:          frame,
		styles:         styles,
		viewportWidth:  viewportWidth,
		viewportHeight: viewportHeight,
		documentSheets: stylesheets,
	}
	matchAuthorRules(&collector)
	allRules := collector.result

	// Track which properties have been set with !important
	importantProps := make(map[string]bool)

	// CSS Pseudo-4 §4.4: a ::marker rule only accepts the marker-allowed
	// property subset. Filter author declarations as they are applied (the
	// inherited values copied in above are not author declarations and are
	// left alone — the restriction is on what a ::marker rule can specify).
	isMarker := isMarkerPseudoElement(pseudoElement)

	// CSS Pseudo-4 §highlight-styling: a ::selection rule only accepts the
	// highlight-allowed property subset (selectionAllowedProperty, verified
	// against Blink's valid_for_highlight flags — see
	// selection_properties_test.go's file doc comment for the SHA).
	isSelection := pseudoElement == "selection"

	// CSS Pseudo-4 §highlight-styling / LOU-349: ::target-text is a sibling
	// highlight pseudo-element to ::selection, governed by the same
	// valid_for_highlight property set (targetTextAllowedProperty —
	// see target_text_properties_test.go's file doc comment for why this
	// reuses selectionAllowedProperty rather than duplicating the list).
	isTargetText := pseudoElement == "target-text"

	// CSS Pseudo-4 §highlight-styling / LOU-354: ::highlight(name) (CSS
	// Custom Highlight API) is a third sibling highlight pseudo-element,
	// governed by the same valid_for_highlight property set
	// (highlightAllowedProperty — see custom_highlight_properties_test.go's
	// file doc comment). Unlike ::selection/::target-text, ::highlight()
	// has NO UA-forced color pair (Blink's HighlightStyleUtils::
	// DefaultForegroundColor returns nullopt and DefaultBackgroundColor
	// returns kTransparent unconditionally for kPseudoIdHighlight, not a
	// paired default) — so there is no applyCustomHighlightCascade
	// counterpart to applySelectionCascade/applyTargetTextCascade below.
	isCustomHighlight := strings.HasPrefix(pseudoElement, "highlight(")
	isHighlight := isSelection || isTargetText || isCustomHighlight

	// A highlight style with no highlight parent is seeded from the initial
	// style, not the originating element's (StyleResolver::InitStyle clones
	// the highlight parent's style, core/css/resolver/style_resolver.cc:
	// 1527-1540 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the
	// text-shadow inherited above is not the highlight's. Dropped before
	// any rule applies, it is not what `revert` or `revert-layer` rolls
	// back to either. The originating shadow is painted as such, below
	// every highlight (pkg/render's drawText).
	rootHighlight := isHighlight && highlightParent == nil
	if rootHighlight {
		delete(finalStyle.Properties, "text-shadow")
	}

	// For ::marker and the highlight pseudos: track which properties were
	// explicitly set by author rules (as opposed to inherited from the
	// originating element). This lets applyMarkerCascade /
	// applySelectionCascade / applyTargetTextCascade correctly defer only
	// to author-set values — not to inherited values that happen to share
	// the same property name. One shared map serves all three highlight
	// kinds (LOU-352 dedupe of the formerly parallel selectionAuthorProps/
	// targetTextAuthorProps): exactly one pseudoElement is being resolved
	// per call, and ::highlight() now needs the same color-pair bookkeeping
	// to populate Style.HasAuthorHighlightColors (Blink's flag is likewise
	// a single pseudo-agnostic ComputedStyle field).
	var markerAuthorProps map[string]bool
	if isMarker {
		markerAuthorProps = make(map[string]bool)
	}
	var highlightAuthorProps map[string]bool
	if isHighlight {
		highlightAuthorProps = make(map[string]bool)
	}
	// pseudoAllowed filters a declaration to the pseudo-element's applicable
	// properties; recordPseudoAuthor records an applied one as author-set.
	// `all` resets every property, the highlight color pair included, so it
	// counts as authoring that pair too — otherwise
	// applySelectionCascade/applyHighlightPairedColorCascade sees neither
	// side as author-set and reapplies the UA pair default over it.
	pseudoAllowed := func(property string) bool {
		return !(isMarker && !markerAllowedProperty(property)) &&
			!(isSelection && !selectionAllowedProperty(property)) &&
			!(isTargetText && !targetTextAllowedProperty(property)) &&
			!(isCustomHighlight && !highlightAllowedProperty(property))
	}
	recordPseudoAuthor := func(property string) {
		if property == "all" {
			if isHighlight {
				highlightAuthorProps["color"] = true
				highlightAuthorProps["background-color"] = true
			}
			return
		}
		if isMarker {
			markerAuthorProps[property] = true
		}
		if isHighlight {
			highlightAuthorProps[property] = true
			recordHighlightShorthandLonghands(highlightAuthorProps, property)
		}
	}

	// Capture the pre-author baseline for `revert` resolution (mirrors
	// ComputeStyle). For pseudo-elements there's no UA + presentational pass
	// — the inheritance-only initialisation above is the closest analog —
	// so this snapshot is the inherited-only baseline.
	pseudoOriginSnap := snapshotForAllRevert(finalStyle)
	layers := newRevertLayerResolver(node, finalStyle, pseudoOriginSnap)

	// Apply rules in order (normal declarations first). Within a rule, `all`
	// runs before sibling longhand declarations so author idiom
	// `all: unset; color: green;` lets color win — see ComputeStyle for the
	// same ordering rationale. The visited-link filter applies here too,
	// though :visited pseudo-elements are unusual (typically pseudo-elements
	// don't combine with :visited in practice).
	applyRules := func(rules []Rule, important bool, rank int8) {
		layers.applyRules(rules, important, importantProps, pseudoAllowed, func(rule *Rule, property string) {
			finalStyle.setCascadePosition(property, rank)
			collector.recordNameScope(finalStyle, property, rule)
			recordPseudoAuthor(property)
		})
	}
	applyRules(allRules, false, cascadeRankAuthorNormal)
	applyRules(importantCascadeOrder(allRules), true, cascadeRankAuthorImportant)
	if isPopoverBackdrop {
		// The !important declaration of applyPopoverBackdropUserAgentStyles'
		// rules.
		finalStyle.Set("pointer-events", "none")
		importantProps["pointer-events"] = true
	}

	// CSS Pseudo-4 §4.4: the ::marker pseudo-element only accepts the
	// marker-allowed property subset, and the UA stylesheet sets specific
	// defaults. Apply the UA defaults under any value that was explicitly set
	// by an author ::marker rule. Inherited values from the originating element
	// (e.g. text-transform:uppercase from the li) are NOT considered author-set
	// and must not block the UA defaults.
	if isMarker {
		applyMarkerCascade(finalStyle, markerAuthorProps)
	}

	// CSS Pseudo-4 §highlight-cascade / LOU-352: author highlight colors
	// anywhere in the highlight inheritance chain — this element's own rules
	// OR the (cloned-from) parent highlight style — suppress the UA default
	// pair for the whole subtree. Mirrors Blink's monotonic
	// HasAuthorHighlightColors flag surviving InitStyle's clone of the
	// highlight parent (see the field's doc comment in style.go).
	inheritedAuthorColors := highlightParent != nil && highlightParent.HasAuthorHighlightColors
	if isHighlight {
		finalStyle.HasAuthorHighlightColors = inheritedAuthorColors ||
			highlightAuthorProps["color"] || highlightAuthorProps["background-color"]
	}

	// CSS Pseudo-4 §highlight-styling: ::selection's color/background-color
	// cascade against the UA's own highlight default, NOT the originating
	// element's computed/inherited color (see highlightAuthorProps doc
	// comment and applySelectionCascade below for the Blink mechanism this
	// mirrors — HighlightStyleUtils::UseDefaultHighlightColors /
	// DefaultForegroundColor / DefaultBackgroundColor).
	if isSelection {
		applySelectionCascade(finalStyle, highlightAuthorProps, inheritedAuthorColors)
	}

	// CSS Pseudo-4 §highlight-styling / LOU-349: ::target-text's color/
	// background-color cascade against ITS OWN UA highlight default (the
	// verified-distinct light-purple 0xFFE9D2FD, NOT ::selection's
	// Highlight/HighlightText system colors — see
	// targetTextDefaultBackground's doc comment), following the same
	// paired-cascade shape applySelectionCascade implements.
	if isTargetText {
		applyTargetTextCascade(finalStyle, highlightAuthorProps, inheritedAuthorColors)
	}

	// ::highlight(name) has no UA color pair to force (see the
	// isCustomHighlight declaration above), but a NON-author `color` must
	// still not survive on the pseudo style: with no highlight parent it is
	// the originating element's inherited color leaking in (Blink highlight
	// styles never inherit from the originating element —
	// style_resolver_state.cc:163-169 @ 72259ecf — an unset highlight color
	// defers to the previous overlay layer at paint time, which is what a
	// missing `color` already signals to pkg/render's
	// resolveHighlightColors). Without this, LOU-352's chain cloning would
	// propagate the chain ROOT's originating color to every descendant,
	// visibly replacing per-element deferred colors.
	//
	// Gated per-PROPERTY, not on HasAuthorHighlightColors (CodeRabbit,
	// LOU-352 PR #159): a rule authoring ONLY background-color sets the
	// flag, but its `color` is still non-author and must still be dropped —
	// in Blink an unauthored highlight `color` is currentColor
	// (ColorIsCurrentColor defaults true,
	// computed_style_extra_fields.json5:912-918 @ 72259ecf) and
	// MaybeResolveColor defers it to the previous overlay layer
	// (highlight_style_utils.cc:300-315) regardless of an authored
	// background. When inheritedAuthorColors is set, any `color` present
	// came from the highlight-parent clone (a real chain value; a bg-only
	// parent carries no color at all after its own compute ran this same
	// cleanup) and is kept.
	if isCustomHighlight && !inheritedAuthorColors && !highlightAuthorProps["color"] {
		delete(finalStyle.Properties, "color")
	}

	pendingParent, inheritParents := highlightParent, parentStyles
	if highlightParent != nil {
		inheritParents = []*Style{highlightParent}
	} else if len(parentStyles) > 0 {
		pendingParent = parentStyles[0]
	}

	// apply computes the collected declarations, of layers, and returns the
	// finished style: the base style when active is nil, and else the style
	// with the values of the animations and transitions, as
	// collectedDeclarations.apply and finishStyle do for an element.
	apply := func(layers *revertLayerResolver, active *activeInterpolations) *Style {
		finalStyle := layers.style

		// Substitute before the CSS-wide keywords that may yield. The custom
		// properties of a highlight are its originating element's too
		// (seedHighlightInheritance).
		layers.resolveSubstitutedKeywords(originating, active)
		inheritCustomProperties(finalStyle, originating)

		// A CSS-wide keyword left on a root highlight's text-shadow, declared or
		// yielded by a var(), would resolve against the originating element;
		// with no highlight parent it is the initial value.
		if rootHighlight {
			if _, wide := cssWideKeyword(finalStyle.Properties["text-shadow"]); wide {
				delete(finalStyle.Properties, "text-shadow")
			}
		}

		// Resolve longhand-level CSS-wide keywords for the pseudo-element style.
		// Same rationale as ComputeStyle: must happen before resolvePseudoInheritKeyword
		// (which is `inherit`-specific) so that `unset` first rewrites itself to
		// `inherit` for inheritable properties before that pass runs.
		resolveCSSWideKeywords(finalStyle, layers)
		collector.takeCounterStyleNameScopes(finalStyle)
		computeLegacyKeywords(finalStyle, pendingParent)

		// CSS Cascade §7.3: the `inherit` keyword resolves to the parent's computed
		// value. For pseudo-elements the "parent" is the originating element —
		// EXCEPT under the highlight cascade (LOU-352), where the inheritance
		// parent is the parent element's same-highlight style
		// (StyleRequest.parent_override, style_request.h:81-90 @ 72259ecf; CSS
		// Pseudo-4 §highlight-cascade). This must run before the animations are
		// resolved so that e.g. `animation-delay: inherit` is a real time value.
		resolvePseudoInheritKeyword(finalStyle, inheritParents)

		// Store viewport dimensions before the animation pass — keyframe
		// interpolation resolves viewport-relative length endpoints against this
		// style (see ComputeStyle).
		finalStyle.ViewportWidth = viewportWidth
		finalStyle.ViewportHeight = viewportHeight

		if active == nil {
			collector.takeAnimationNameScope(finalStyle)
		} else {
			// CSS Animations §4: the keyframes' values have the same cascade
			// position as for elements.
			active.apply(finalStyle, layers.cascade, originating)
			// A keyframe's value may itself be the `inherit` keyword (e.g.
			// @keyframes kf { from,to { font-size: inherit } }): it computes
			// against the same inheritance parent as above.
			resolvePseudoInheritKeyword(finalStyle, inheritParents)
		}
		// A ::first-letter, ::first-line or ::marker has the
		// font-language-override it inherits, whatever its own rules do to the
		// property: declare it, reset it with the font or all shorthand, or
		// animate it. It has no valid_for_* flag
		// (core/css/css_properties.json5:1806-1816), and those rules'
		// declarations pass only the properties that have the pseudo-element's
		// flag (DetermineValidPropertyFilter, core/css/rule_set.cc:88-118, and
		// AddValidPropertiesFilter,
		// core/css/resolver/cascade_expansion.cc:17-37 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if isMarker || pseudoElement == "first-letter" || pseudoElement == "first-line" {
			delete(finalStyle.Properties, "font-language-override")
			if pendingParent != nil {
				inheritProperty(finalStyle, pendingParent, "font-language-override")
			}
		}
		// Logical longhands onto their physical sides, as for an element, once
		// the animations have applied theirs.
		if resolveDirectionAwareProperties(finalStyle) {
			resolvePseudoInheritKeyword(finalStyle, inheritParents)
		}
		// text-align computes against the inheritance parent too. A pseudo-element
		// is never the document element, even the root's: Blink resolves it with the
		// PseudoElement as the element (PseudoElement::CustomStyleForLayoutObject,
		// core/dom/pseudo_element.cc:374 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
		// :387 @ feb46ee808abee961e9321277b70b55697d3f8ad).
		applyTextAlignValue(finalStyle, pendingParent, false)
		// sibling-index() / sibling-count() resolve against the originating
		// element, before the font step (resolveTreeCountingFunctions).
		resolveTreeCountingFunctions(node, finalStyle)

		// The pseudo-element's font-size computes against the originating
		// element's (its inheritance parent) inside applyFontAndLineHeight. This
		// must run after the animations so an animated `font-size: 1em` is
		// resolved too (e.g. inheritance-pseudo-element.html).
		if len(parentStyles) > 0 && parentStyles[0] != nil {
			// The pseudo-element builds its font from the originating element's
			// font selector (Blink resolves pseudo-element styles through the same
			// StyleCascade::Apply font step), then line-height computes against
			// that font and the originating element's line-height.
			finalStyle.fontSelector = parentStyles[0].fontSelector
			applyFontAndLineHeight(finalStyle, parentStyles[0])
		}
		// The pseudo-element's lengths compute against its now-final font, as
		// an element's do in applyStylesToNode.
		absolutizeComputedLengths(finalStyle)
		finalStyle.applyTransformConversions()

		// CSS 2.1 §12.1: Pseudo-elements default to display:inline unless
		// explicitly set by a rule. GetDisplay() defaults to DisplayBlock for
		// regular elements, but pseudo-elements are inline by default.
		if _, ok := finalStyle.Get("display"); !ok {
			finalStyle.Set("display", "inline")
		}

		// CSS Color 5 §4.2: light-dark() resolves against the pseudo-element's
		// own used color-scheme (now inherited above). ComputePseudoElementStyle
		// doesn't go through applyStylesToNode, so resolveInheritValues's
		// light-dark() pass never runs for pseudo-elements otherwise. The
		// originating element's own already-computed style (parentStyles[0])
		// stands in for the cross-node parent color (LOU-356:
		// highlight-styling-004.html, `::selection { color: light-dark(green,
		// blue) }`).
		var parentColorStyle *Style
		if len(parentStyles) > 0 {
			parentColorStyle = parentStyles[0]
		}
		resolveLightDarkValues(finalStyle, parentColorStyle)

		return finalStyle
	}

	if !layers.declaresAnimation() {
		style := apply(layers, transitions)
		if transitions != nil {
			style.keepBaseComputedStyle(transitions.base, transitions.transitions)
		}
		return style
	}
	again := layers.copy()
	base := apply(layers, nil)
	anims := resolveAnimations(layers.cascade, collector.findKeyframesMaps(base.animationNameTreeScope))
	active := newActiveInterpolations(layers.cascade, anims, nil, importantProps)
	if transitions != nil {
		active.transitions = transitions.transitions
	}
	style := base
	if !active.isEmpty() {
		active.setBase(base)
		style = apply(again, active)
		style.keepBaseComputedStyle(base, active.transitions)
	}
	style.currentAnimations |= active.currentAnimations
	return style
}

// seedHighlightInheritance initialises a highlight pseudo-element style
// under CSS Pseudo-4's highlight cascade (LOU-352). The style STARTS as a
// clone of the parent element's same-highlight style — ALL properties,
// inherited-or-not, default to the parent highlight's values (Blink
// InitStyle's CreateNewClonedStyle(*parent_style), "the spec requires that
// we default all properties (whether or not defined as inherited) to parent
// values", style_resolver.cc:1527-1539 @ Chromium main 72259ecf).
// color/background-color are excluded when the parent chain carries NO
// author highlight colors: in that case the parent's stored pair is
// louis14's baked stand-in for the UA default pair
// (applyHighlightPairedColorCascade — Blink never bakes; its unauthored
// highlight colors stay unset until paint-time DefaultHighlightColor), and
// copying it here would make the UA pair masquerade as inherited author
// values.
//
// The originating-element-derived subset is then re-copied over the clone —
// Blink's CopyHighlightPropertiesFrom(*originating_element_style)
// (style_resolver.cc:1539-1540), whose field set is marked
// highlight_style_comes_from_originating_element in
// computed_style_extra_fields.json5 @ 72259ecf: the font (:390-399), custom
// properties (InheritedVariables/NonInheritedVariables, :526-537/:696-705)
// and color-scheme (DarkColorScheme, :981-988). Everything else (color,
// text-shadow, text-decoration-*, ...) stays with the highlight-parent
// clone.
func seedHighlightInheritance(finalStyle, highlightParent *Style, parentStyles []*Style) {
	for prop, val := range highlightParent.Properties {
		if isCustomProperty(prop) {
			continue // the originating element's
		}
		if (prop == "color" || prop == "background-color") && !highlightParent.HasAuthorHighlightColors {
			continue
		}
		finalStyle.Set(prop, val)
	}
	if len(parentStyles) == 0 || parentStyles[0] == nil {
		return
	}
	parent := parentStyles[0]
	finalStyle.documentColorSchemes = parent.documentColorSchemes
	for _, prop := range []string{"font-size", "font-family", "font-weight", "font-style", "font-stretch", "-webkit-locale", "color-scheme"} {
		if val, ok := parent.Get(prop); ok {
			finalStyle.Set(prop, val)
		}
	}
}

// markerAllowedProperty reports whether a property may be specified on a
// ::marker pseudo-element. CSS Pseudo-4 §4.4: the ::marker rule only accepts
// color, direction, the font-* longhands/shorthand, content,
// text-combine-upright, unicode-bidi, white-space, the *-spacing properties,
// line-height, text-shadow, text-transform, and the animation-*/transition-*
// properties. Custom properties (--*) and the internal viewport tracking
// keys are always allowed (custom props inherit; var() must resolve).
// font-language-override, though a font-* longhand, is not allowed (see
// computePseudoElementStyle).
func markerAllowedProperty(name string) bool {
	if isCustomProperty(name) {
		return true
	}
	if name == "font-language-override" {
		return false
	}
	if strings.HasPrefix(name, "font-") ||
		strings.HasPrefix(name, "animation-") ||
		strings.HasPrefix(name, "transition-") {
		return true
	}
	switch name {
	case "color", "direction", "font", "content",
		"text-combine-upright", "unicode-bidi", "white-space",
		"white-space-collapse", "text-wrap-mode", "text-wrap-style",
		"letter-spacing", "word-spacing", "line-height",
		"text-shadow", "text-transform", "animation", "transition",
		"hyphens", "overflow-wrap", "tab-size", "word-break",
		"text-emphasis", "text-emphasis-style", "text-emphasis-color", "text-emphasis-position",
		// line-break, text-decoration-skip-ink and text-decoration-skip-spaces
		// carry valid_for_marker: true in Blink css_properties.json5
		// @ 43cee02dc59fdad798675a735737510ecf0c9064 (LOU-358;
		// WPT marker-line-break.html / marker-text-decoration-skip-ink.html).
		"line-break", "text-decoration-skip-ink", "text-decoration-skip-spaces",
		// quotes was added to the marker-applicable set by the CSSWG
		// (csswg-drafts#5265; WPT css-lists/marker-quotes.html).
		"quotes":
		// CSS Pseudo-4 §4.4: `display` is NOT marker-allowed — an author
		// `::marker { display: ... }` rule must be rejected. The engine's own
		// ::marker box display (inside = inline default, outside = inline-block)
		// is stamped outside this author-property filter, in the layout tree
		// builder (createMarkerPseudoElement).
		return true
	}
	return false
}

// ApplyMarkerAnimatedStyle applies property values sampled from a Web
// Animation targeting a ::marker pseudo-element (Element.animate with
// {pseudoElement: '::marker'}, stored on html.Node.MarkerAnimatedStyle) onto
// the marker's computed style, rejecting properties that are not valid on
// ::marker. This is the louis14 analog of Blink adding
// CSSProperty::kValidForMarker to the cascade filter when applying animation
// interpolations to a kPseudoIdMarker style (StyleResolver::ApplyAnimatedStyle,
// style_resolver.cc:2626-2636 @ 43cee02dc59fdad798675a735737510ecf0c9064):
// animations sit above author-normal declarations in the cascade, so the
// values are stamped over whatever the UA/author marker cascade produced.
// WPT css-pseudo/marker-animate-002.html (color applies, opacity must not).
func ApplyMarkerAnimatedStyle(markerStyle *Style, decls map[string]string) {
	for prop, v := range decls {
		if markerAllowedProperty(prop) {
			markerStyle.Set(prop, v)
		}
	}
}

// markerUADefaults lists the UA-stylesheet ::marker property defaults.
// Mirrors Blink's core/css/marker.css rule verified at SHA
// 43cee02dc59fdad798675a735737510ecf0c9064. marker.css does NOT set
// white-space: only OUTSIDE markers get white-space:pre, stamped by
// StyleAdjuster::AdjustStyleForMarker (style_adjuster.cc:502-507 @43cee02d;
// louis14: resolveMarkerStyle's !markerInside branch), so an inside marker's
// trailing suffix space stays end-of-line-collapsible (WPT css-pseudo/
// marker-text-decoration-skip-ink).
var markerUADefaults = [...][2]string{
	{"unicode-bidi", "isolate"},
	{"text-transform", "none"},
	{"font-variant-numeric", "tabular-nums"},
	// Blink core/css/marker.css (@43cee02d): text-indent: 0 !important;
	// text-align: start !important; text-align-last: auto !important. The
	// !important means even author ::marker rules cannot set them — none is
	// in markerAllowedProperty, so stamping the defaults here completes the
	// contract (an inherited li text-indent must not shift the marker;
	// WPT css-pseudo/marker-content-023).
	{"text-indent", "0"},
	{"text-align", "start"},
	{"text-align-last", "auto"},
}

// applyMarkerCascade layers the UA ::marker defaults onto style, deferring
// only to values that were explicitly set by an author ::marker rule
// (authorSet). Inherited values from the originating element (e.g.
// text-transform:uppercase from the li) are not author-set and must not block
// the UA defaults — the UA ::marker rule takes precedence over inheritance.
// The marker-allowed property filter is applied during rule application in
// ComputePseudoElementStyle, not here.
func applyMarkerCascade(style *Style, authorSet map[string]bool) {
	for _, kv := range markerUADefaults {
		if !authorSet[kv[0]] {
			style.Set(kv[0], kv[1])
		}
	}
}

// ApplyMarkerUADefaults unconditionally stamps the UA ::marker defaults onto
// style, overriding any inherited values. Called in the no-author-rule fast
// path where the style is a clone of the list-item's computed style and may
// carry inherited properties (e.g. text-transform:uppercase from the li) that
// the UA stylesheet must override.
func ApplyMarkerUADefaults(style *Style) {
	for _, kv := range markerUADefaults {
		style.Set(kv[0], kv[1])
	}
}

// selectionAllowedProperty reports whether a property may be specified on a
// ::selection (or other highlight) pseudo-element rule. Mirrors Blink's
// `valid_for_highlight: true` flag in css_properties.json5 — verified fresh
// (2026-06-30) against the chromium/chromium GitHub mirror at commit
// 15bace522cdc76c59f8dec8cea1aeb6fe25a8e36 (css_properties.json5 blob
// 8525eaca74436165e8403db0557ba6d8a2ec35f). See selection_properties_test.go's
// file doc comment for the full verification trail and the properties that
// were in LOU-344's conservative fallback list but are NOT actually
// highlight-valid in current Blink (caret-color, fill-opacity,
// stroke-opacity, -webkit-text-stroke-color/-width).
//
// Custom properties (--*) are always allowed (they inherit; var() must
// resolve), matching markerAllowedProperty's same carve-out.
func selectionAllowedProperty(name string) bool {
	if isCustomProperty(name) {
		return true
	}
	switch name {
	case "color", "background-color",
		"fill", "stroke", "stroke-width",
		"text-decoration-color", "text-decoration-line",
		"text-decoration-skip-ink", "text-decoration-skip-spaces",
		"text-decoration-style", "text-decoration-thickness",
		"text-underline-offset", "text-shadow", "text-emphasis-color",
		// "text-decoration" / "background" are shorthands whose longhands
		// are all individually allowed above (text-decoration-line/-color/
		// -style/-thickness; background-color). The cascade applies
		// shorthand EXPANSION inside applyDeclarationWithVisitedFilter,
		// which runs AFTER this allowed-property filter (the filter checks
		// the declaration's own property name before expansion), so each
		// shorthand name itself must be allowed too or the declaration is
		// dropped outright despite every longhand it expands to being
		// individually valid_for_highlight in Blink — active-selection-
		// 014.html's `text-decoration: underline` and selection-
		// originating-decoration-color.html's `background: transparent`.
		"text-decoration", "background":
		return true
	}
	return false
}

// selectionDefaultForeground / selectionDefaultBackground are the UA
// highlight default colors ::selection cascades against when the author
// doesn't set color/background-color with a valid value. Reuses the
// existing CSS Color 4 §9 `Highlight`/`HighlightText` system-color RGBs
// already defined in style.go's systemColors map (sourced from
// WebThemeEngineDefault::GetSystemColor, Chromium @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f) rather than duplicating the
// constant — these are exactly the keywords Blink's own
// HighlightStyleUtils::ForcedForegroundColor/ForcedBackgroundColor resolve
// `kPseudoIdSelection` to (CSSValueID::kHighlighttext / kHighlight; see
// third_party/blink/renderer/core/highlight/highlight_style_utils.cc @
// chromium/chromium GitHub mirror commit
// 15bace522cdc76c59f8dec8cea1aeb6fe25a8e36).
var (
	selectionDefaultForeground = systemColors["highlighttext"]
	selectionDefaultBackground = systemColors["highlight"]
)

// applySelectionCascade layers the UA ::selection default color/
// background-color onto style, deferring to values explicitly set by an
// author ::selection rule (authorSet). Mirrors Blink's
// HighlightStyleUtils::UseDefaultHighlightColors / DefaultForegroundColor /
// DefaultBackgroundColor (highlight_style_utils.cc, same SHA as above) —
// CSS Pseudo-4 §highlight-cascade "paired cascade": color and
// background-color default to the UA highlight colors ONLY as a PAIR, when
// the author set NEITHER. The moment the author sets EITHER ONE, the other
// resets to its CSS-wide initial value (transparent for background-color;
// inherited/canvas text — i.e. simply left unset here, so normal
// inheritance/initial resolution downstream applies — for color), NOT the
// UA highlight default. This is why div::selection { color: green } (no
// background-color) renders on a plain white page background, not the UA
// highlight blue (verified against active-selection-011's WPT reference,
// which is plain white behind the green text).
//
// Unlike ::marker (which defers to the *inherited* value when the author
// didn't set a UA-defaulted property), ::selection's color/background-color
// never fall back to the originating element's inherited/computed value —
// only to an author ::selection declaration, the UA pair default, or (when
// paired-cascade is broken by a sibling author declaration) the property's
// own initial value. This is also what makes div { color: transparent }
// not make its ::selection text invisible when no ::selection rule sets
// color (active-selection-051 through -054's "invalid declaration block"
// cases, where authorSet has neither key — full UA pair default applies).
func applySelectionCascade(style *Style, authorSet map[string]bool, inheritedAuthorColors bool) {
	applyHighlightPairedColorCascade(style, authorSet, inheritedAuthorColors, selectionDefaultForeground, selectionDefaultBackground)
}

// applyHighlightPairedColorCascade implements the CSS Pseudo-4
// §highlight-cascade "paired cascade" shared by every highlight
// pseudo-element this engine resolves (::selection, ::target-text — see
// applySelectionCascade/applyTargetTextCascade, its two callers): color and
// background-color default to the UA pair (fgDefault, bgDefault) ONLY when
// the author set NEITHER. The moment the author sets EITHER ONE, the other
// resets to its CSS-wide initial value (transparent for background-color;
// left unset for color — see the comment on the final branch below for
// why), NOT the UA pair default. Factored out of applySelectionCascade when
// LOU-349 added applyTargetTextCascade with an IDENTICAL shape differing
// only in which default-color pair is used (CLAUDE.md §4: 2+
// near-identical paths are dedupe-in-scope).
//
// computePseudoElementStyle's inheritance pass (before this function runs)
// copies the originating element's inheritable `color` into `style` as a
// starting point. A highlight pseudo's color/background-color never fall
// back to that inherited value — clear whichever side of the pair the
// author didn't set BEFORE the pair logic below runs, or the inherited
// value leaks through instead of resetting to the UA default / initial
// value.
//
// inheritedAuthorColors (LOU-352) short-circuits everything: when the
// highlight-parent chain this style was cloned from already carries author
// highlight colors, the color/background-color present on `style` are REAL
// inherited highlight-cascade values (the clone excludes the parent's pair
// when they were UA-baked — see computePseudoElementStyle's seed block) and
// any side this element's own rules didn't author simply keeps the
// inherited value: no deletion, no UA pair, no paired-initial reset.
// Mirrors Blink resolving each unauthored highlight color from the cascaded
// (cloned) pseudo style once UseDefaultHighlightColors is false
// (highlight_style_utils.cc:295-308 @ 72259ecf).
func applyHighlightPairedColorCascade(style *Style, authorSet map[string]bool, inheritedAuthorColors bool, fgDefault, bgDefault Color) {
	if inheritedAuthorColors {
		return
	}
	if !authorSet["color"] {
		delete(style.Properties, "color")
	}
	if !authorSet["background-color"] {
		delete(style.Properties, "background-color")
	}
	hasAuthorHighlightColors := authorSet["color"] || authorSet["background-color"]
	if !hasAuthorHighlightColors {
		// Neither set: full UA pair default.
		style.Set("color", formatColorAsRGBA(fgDefault))
		style.Set("background-color", formatColorAsRGBA(bgDefault))
		return
	}
	// Paired cascade broken: each property is either the author's own
	// value (already applied during rule application, left untouched
	// here) or resets to its initial value.
	if !authorSet["background-color"] {
		style.Set("background-color", "transparent")
	}
	if !authorSet["color"] {
		// CSS Color 4 §4.1: color's initial value is CanvasText. Using the
		// PAIRED default's foreground here would be wrong (that's the
		// paired default, not the initial value) — but louis14 has no
		// notion of "no color set, fall back to inherited" independent of
		// a literal value, and leaving the property entirely unset here
		// lets ComputePseudoElementStyle's existing UA-stylesheet-less
		// pseudo-element model leave color unset, which downstream paint
		// code already treats as "use the originating element's resolved
		// color" via normal currentColor/inheritance resolution — matching
		// initial color (CanvasText) being visually indistinguishable from
		// the originating element's own usual black/inherited text color
		// in every LOU-344/LOU-349 target test that hits this branch.
	}
}

// recordHighlightShorthandLonghands maps a highlight-pseudo-authored
// (LOU-349) shorthand property name onto the longhand keys
// applySelectionCascade/applyTargetTextCascade's paired
// color/background-color logic actually consults. selectionAllowedProperty/
// targetTextAllowedProperty allow "background" through the filter (its
// longhands are individually allowed, see that function's doc comment), and
// applyDeclarationWithVisitedFilter correctly expands it onto the style
// object — but the author-set BOOKKEEPING map (highlightAuthorProps) is
// keyed by the declaration's own (un-expanded)
// property name, so without this mapping `::selection { background:
// transparent }` (or the ::target-text equivalent,
// target-text-text-decoration-001.html's `background: transparent`) is
// applied to the style but still looks unauthored to the paired-cascade
// function, which then clobbers it with the UA pair default.
func recordHighlightShorthandLonghands(authorSet map[string]bool, property string) {
	if property == "background" {
		authorSet["background-color"] = true
	}
}

// targetTextAllowedProperty reports whether a property may be specified on
// a ::target-text rule (LOU-349). Delegates to selectionAllowedProperty
// rather than duplicating its switch: selectionAllowedProperty's own doc
// comment already documents that Blink's `valid_for_highlight` flag is a
// single, pseudo-element-agnostic flag in css_properties.json5 — it gates
// EVERY highlight pseudo (::selection, ::target-text, ::spelling-error,
// ::grammar-error, ::highlight()) identically, with no per-pseudo
// variation. Re-verified for this ticket (2026-06-30): no evidence found of
// a ::target-text-specific allowed-property carve-out anywhere in Blink's
// highlight styling code.
func targetTextAllowedProperty(name string) bool {
	return selectionAllowedProperty(name)
}

// highlightAllowedProperty reports whether a property may be specified on a
// ::highlight(name) rule (LOU-354, CSS Custom Highlight API). Delegates to
// selectionAllowedProperty for the same reason targetTextAllowedProperty
// does (see that function's doc comment) — Blink's `valid_for_highlight`
// flag gates ::highlight() identically to ::selection/::target-text, with
// no per-pseudo variation.
func highlightAllowedProperty(name string) bool {
	return selectionAllowedProperty(name)
}

// targetTextDefaultForeground / targetTextDefaultBackground are the UA
// highlight default colors ::target-text cascades against when the author
// doesn't set color/background-color with a valid value — DELIBERATELY
// DISTINCT from selectionDefaultForeground/selectionDefaultBackground.
// Verified fresh (2026-06-30) against live Blink `main` branch source
// (exact commit SHA not pinned this session — googlesource log endpoints
// and the GitHub mirror both became unreachable mid-session after the
// initial successful content fetches; re-verify and backfill the SHA next
// time this block is touched, per CLAUDE.md's "vet citations older than ~3
// months" guidance):
//
//   - Background: HighlightStyleUtils::DefaultBackgroundColor's
//     kPseudoIdTargetText case returns
//     Color::FromRGBA32(shared_highlighting::kFragmentTextBackgroundColorARGB),
//     defined in components/shared_highlighting/core/common/
//     fragment_directives_constants.cc as `0xFFE9D2FD` ("Light purple") —
//     a hardcoded constant, NOT ::selection's Highlight system color.
//   - Foreground: HighlightStyleUtils::DefaultForegroundColor's
//     kPseudoIdTargetText case delegates to
//     LayoutTheme::GetTheme().PlatformTextSearchColor(false /* active
//     match */, ...) — a platform find-in-page search-result text color,
//     not a single cross-platform constant and not HighlightText. Ported
//     here as plain black, matching PlatformTextSearchColor's typical
//     resolved value and (more importantly) NOT exercised by any of
//     LOU-349's 14 target tests — every one sets an explicit author
//     ::target-text color, so this default is unobserved by the DoD gate;
//     verified for correctness/future-proofing per the ticket's explicit
//     "don't assume you can reuse selection's colors verbatim" instruction,
//     not because any test pixel depends on the exact shade.
var (
	targetTextDefaultForeground = Color{R: 0, G: 0, B: 0, A: 1.0}
	targetTextDefaultBackground = Color{R: 0xE9, G: 0xD2, B: 0xFD, A: 1.0}
)

// applyTargetTextCascade layers the UA ::target-text default color/
// background-color onto style, deferring to values explicitly set by an
// author ::target-text rule (authorSet). Same paired-cascade shape as
// applySelectionCascade — both delegate to applyHighlightPairedColorCascade,
// differing only in which UA default-color pair is passed (see that
// function's doc comment for the shared rationale, and
// targetTextDefaultForeground/targetTextDefaultBackground's doc comment for
// why ::target-text's pair is verified-distinct from ::selection's).
func applyTargetTextCascade(style *Style, authorSet map[string]bool, inheritedAuthorColors bool) {
	applyHighlightPairedColorCascade(style, authorSet, inheritedAuthorColors, targetTextDefaultForeground, targetTextDefaultBackground)
}

// HasFirstLetterRules returns true if any stylesheet rules with ::first-letter
// pseudo-element match the given node. A rule of the node's ancestors
// (`section ::first-letter`) is not read.
func HasFirstLetterRules(node *html.Node, stylesheets []*Stylesheet, viewportWidth, viewportHeight float64) bool {
	request := pseudoStyleRequest{matches: pseudoElementNamed("first-letter")}
	return checkIfAnyPseudoElementRuleMatches(node, request, stylesheets, viewportWidth, viewportHeight)
}

// HasFirstLineRules returns true if any stylesheet rules with ::first-line
// pseudo-element match the given node, indicating first-line styling is needed.
// A rule of the node's ancestors (`section ::first-line`) is not read.
func HasFirstLineRules(node *html.Node, stylesheets []*Stylesheet, viewportWidth, viewportHeight float64) bool {
	request := pseudoStyleRequest{matches: pseudoElementNamed("first-line")}
	return checkIfAnyPseudoElementRuleMatches(node, request, stylesheets, viewportWidth, viewportHeight)
}

// HasPseudoElementRules returns true if any stylesheet rules with the given
// pseudo-element match the given node: node itself, or one of its ancestors
// when a descendant combinator comes before the pseudo-element
// (descendantPseudoElementPrefix).
func HasPseudoElementRules(node *html.Node, pseudoElement string, stylesheets []*Stylesheet, viewportWidth, viewportHeight float64) bool {
	request := pseudoStyleRequest{matches: pseudoElementNamed(pseudoElement), rulesOfDescendants: true}
	return checkIfAnyPseudoElementRuleMatches(node, request, stylesheets, viewportWidth, viewportHeight)
}

// containsCurrentColorToken reports whether s contains a `currentcolor`
// token, case-insensitive. Used to decide whether the `color` property's
// declared value needs early substitution against the parent's color (see
// resolveInheritValues for the CSS Color 4 §4.4 rule).
func containsCurrentColorToken(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "currentcolor")
}

// formatColorAsRGBA renders a Color back to a CSS rgba() literal so a
// downstream ParseColor or inheritor sees a concrete color value rather
// than a still-deferred functional form.
func formatColorAsRGBA(c Color) string {
	return fmt.Sprintf("rgba(%d, %d, %d, %g)", c.R, c.G, c.B, c.A)
}

// resolveLightDarkValues resolves any light-dark() property values on style
// against its own used color-scheme, mutating style in place. A currentColor
// operand on the `color` property itself refers to the *inherited* color
// (parentColorStyle's), since style.GetColor() would still return the
// unresolved light-dark(...) string; on every other property it refers to
// style's own now-computed color — which requires `color` to already be
// concrete by the time any other property resolves its own currentColor
// operand. `color` is therefore resolved in its own pass BEFORE the general
// loop below, which otherwise iterates style.Properties (a Go map, undefined
// order): without this, `background-color: light-dark(currentColor, white)`
// could read `color`'s still-unresolved "light-dark(...)" string on a run
// where map iteration happens to visit background-color first (CodeRabbit,
// LOU-356 PR #153).
//
// The same holds for a currentcolor inside a colour function in `color`
// (CSS Color 5 §3, Color 4 §4.4): it is replaced here, so that descendants
// inherit a concrete colour.
//
// Shared by resolveInheritValues (normal cascade, parent from the node tree)
// and ComputePseudoElementStyle (highlight pseudo-elements, parent is the
// originating element's own style).
func resolveLightDarkValues(style *Style, parentColorStyle *Style) {
	resolveLightDarkProperty(style, "color", parentColorStyle)
	if value, ok := style.Get("color"); ok && containsCurrentColorToken(value) &&
		!strings.EqualFold(strings.TrimSpace(value), "currentcolor") {
		inherited := Color{A: 1} // the initial color
		if parentColorStyle != nil {
			inherited = parentColorStyle.GetColor()
		}
		if resolved, ok := ParseColorWithCurrentColor(value, inherited); ok {
			style.Set("color", formatColorAsRGBA(resolved))
		}
	}
	for property := range style.Properties {
		if property != "color" {
			resolveLightDarkProperty(style, property, parentColorStyle)
		}
	}
}

// resolveLightDarkProperty resolves a single property's light-dark() value,
// if present, per resolveLightDarkValues' doc comment, and each light-dark()
// inside a colour. A no-op if property is unset or its value is neither.
func resolveLightDarkProperty(style *Style, property string, parentColorStyle *Style) {
	value, ok := style.Get(property)
	if !ok || !containsFoldASCII(value, "light-dark(") {
		return
	}
	dark := style.UsedColorSchemeDark()
	if _, isLightDark := resolveLightDark(value, dark); !isLightDark {
		if isCustomProperty(property) {
			return
		}
		if _, isColor := ParseColor(value); !isColor {
			return
		}
	}
	operand := resolveNestedLightDark(value, dark)
	if strings.EqualFold(strings.TrimSpace(operand), "currentcolor") {
		if property == "color" {
			if parentColorStyle != nil {
				operand = formatColorAsRGBA(parentColorStyle.GetColor())
			}
		} else if _, hasColor := style.Get("color"); hasColor {
			operand = formatColorAsRGBA(style.GetColor())
		}
	}
	style.Set(property, operand)
}

// resolveNestedLightDark replaces each light-dark() in value by its operand for
// the color-scheme, as resolveLightDark does a whole value.
func resolveNestedLightDark(value string, dark bool) string {
	if !containsFoldASCII(value, "light-dark(") {
		return value
	}
	return strings.TrimSpace(replaceFunctions(value, func(stream *CSSParserTokenStream) (string, bool) {
		if asciiToLower(stream.Peek().Value()) != "light-dark" {
			return "", false
		}
		operand, ok := resolveLightDark(consumeComponentText(stream), dark)
		return resolveNestedLightDark(operand, dark), ok
	}))
}

// resolveInheritValues resolves any "inherit" keyword values by copying from the parent's computed style.
func resolveInheritValues(node *html.Node, style *Style, styles map[*html.Node]*Style) {
	parent := styles[styleParent(node)]

	// The colour scheme decides light-dark(), so what an element that does not
	// declare it inherits comes first, as Blink applies the property before
	// the colours (its priority, core/css/css_properties.json5:3146-3148 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if value, ok := style.Get("color-scheme"); parent != nil && (!ok || isInheritKeyword(value)) {
		inheritProperty(style, parent, "color-scheme")
	}

	// First pass: resolve the "color" property's inherit and currentColor keywords
	// so that light-dark(currentColor, ...) in other properties can reference it.
	// Process "color" first due to map iteration randomness.
	if colorVal, ok := style.Properties["color"]; ok {
		resolveColorProperty(node, style, styles, "color", colorVal)
	}

	// Second pass: resolve light-dark() in all properties using the element's own
	// color-scheme. Light-dark values become concrete before inheritance, and
	// currentColor operands resolve to the element's own (now-computed) color. It
	// also resolves a currentcolor inside a colour function in "color".
	resolveLightDarkValues(style, parent)

	// Third pass: resolve inherit keyword in all other properties.
	resolveInheritKeywords(node, style, styles)
}

// isInheritKeyword reports whether value is the CSS-wide keyword inherit,
// in any ASCII case. The length is compared first so that the other values
// are not lower-cased.
func isInheritKeyword(value string) bool {
	value = strings.Trim(value, cssWhitespace)
	return len(value) == len("inherit") && asciiToLower(value) == "inherit"
}

// inheritProperty gives style the computed value that property has in parent,
// and reports whether parent holds one.
func inheritProperty(style, parent *Style, property string) bool {
	value, ok := parent.Get(property)
	if ok {
		style.Set(property, value)
		inheritComputedValue(style, parent, property)
	}
	return ok
}

// resolveInheritKeywords replaces each `inherit` value with the parent's
// computed value (or drops it when the parent has none). A logical
// longhand's storage key is skipped: like Blink's StyleCascade, which maps a
// logical property to its physical surrogate with the element's own
// writing-mode/direction before applying `inherit`, the keyword must inherit
// the parent's PHYSICAL value. resolveDirectionAwareProperties carries the
// `inherit` onto the physical property, and applyStylesToNode then runs this
// again to resolve it.
func resolveInheritKeywords(node *html.Node, style *Style, styles map[*html.Node]*Style) {
	for property := range style.Properties {
		if property == "color" || logicalLonghandStorageKeys[property] != "" {
			continue // color: resolveColorProperty; markers: see above
		}
		value, _ := style.Get(property)
		if isInheritKeyword(value) {
			// Look up parent's computed style
			if parent := styleParent(node); parent != nil {
				if parentStyle, ok := styles[parent]; ok {
					if inheritProperty(style, parentStyle, property) {
						continue
					}
					if slices.Contains(borderRadiusLonghands, property) {
						if held, ok := parentStyle.Get("border-radius"); ok { // held whole (expandBorderRadiusProperty)
							style.Set(property, held)
							continue
						}
					}
				}
			}
			// No parent or parent doesn't have the property: remove the inherit value
			// so the property falls back to its default
			delete(style.Properties, property)
		}
	}
}

// isInheritedCurrentColor reports whether value, property's, is a `color` of
// `currentcolor`, which is treated as `color: inherit` (CSS Color 4 §4.4).
// Mirrors StyleBuilderConverter::ConvertColor
// (core/css/resolver/style_builder_converter.cc @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func isInheritedCurrentColor(property, value string) bool {
	return property == "color" && strings.EqualFold(strings.TrimSpace(value), "currentcolor")
}

// resolveColorProperty resolves the currentcolor and inherit keywords as a color
// property value. resolveLightDarkValues resolves a currentcolor inside a
// colour function.
func resolveColorProperty(node *html.Node, style *Style, styles map[*html.Node]*Style, property, value string) {
	// Rewrite the value before the inherit-resolution pass below so the
	// parent's computed `color` propagates here.
	if isInheritedCurrentColor(property, value) {
		value = "inherit"
		style.Set(property, value)
	}
	// Handle inherit keyword
	if isInheritKeyword(value) {
		// Look up parent's computed style
		if parent := styleParent(node); parent != nil {
			if parentStyle, ok := styles[parent]; ok {
				if parentVal, ok := parentStyle.Get(property); ok {
					style.Set(property, parentVal)
					return
				}
			}
		}
		// No parent or parent doesn't have the property: remove the inherit value
		// so the property falls back to its default
		delete(style.Properties, property)
	}
	// For other values (concrete colors, keywords), leave them as-is.
	// They are already in the style.Properties map from Set().
}

// applySVGUserAgentStyles applies svg.css's overflow rules
// (core/css/svg.css:48-54 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	svg:not(:root), symbol, image, marker, pattern, foreignObject {
//	  overflow: hidden }
//	svg:not(:root) { overflow-clip-margin: content-box; }
//
// Its `svg:root` sizing rule is applySVGPresentationalAttributes', below
// the width and height attributes it loses to. SVG tag names are
// lower-cased by the parser (foreignobject).
func applySVGUserAgentStyles(node *html.Node, style *Style) {
	switch node.TagName {
	case "svg":
		if isRootElement(node) {
			return
		}
		style.Set("overflow-clip-margin", "content-box")
	case "symbol", "image", "marker", "pattern", "foreignobject":
	default:
		return
	}
	style.Set("overflow", "hidden")
}

// stampInitialDisplay gives style display's initial value, inline, when it
// has no display. It is no UA rule: louis14's GetDisplay falls back to block
// for an unset display, so an element that takes the initial display needs
// it set explicitly (LOU-846 makes the fallback inline instead).
func stampInitialDisplay(style *Style) {
	if _, ok := style.Get("display"); !ok {
		style.Set("display", "inline")
	}
}

// isKnownHTMLElement reports whether the tag is an HTML element that does not
// take the CSS initial `display: inline` by default: html.css sets it a
// display, or louis14's UA branches above do. An element outside this set —
// a custom/unknown element (including the synthetic hooks WPT reference
// pages use), or one html.css leaves at the initial display (bdo :1812, bdi
// :1808, ins :1523, del/strike :1564, tt :1539, big :1556, nobr :1578; data,
// font, acronym, picture, rb, rbc, rtc, source, track in no rule; html.css sets
// `map { display: inline }`; core/html/resources/html.css @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) — takes inline rather than
// louis14's block fallback (LOU-846). Synthetic "::marker"/"first-letter"
// style nodes are handled by their own UA branches before this is consulted.
var knownHTMLElements = map[string]bool{
	"a": true, "abbr": true, "address": true, "area": true, "article": true,
	"aside": true, "audio": true, "b": true, "base": true, "blockquote": true, "body": true, "br": true, "button": true,
	"canvas": true, "caption": true, "cite": true, "code": true, "col": true,
	"colgroup": true, "datalist": true, "dd": true,
	"details": true, "dfn": true, "dialog": true, "div": true, "dl": true,
	"dt": true, "em": true, "embed": true, "fieldset": true, "figcaption": true,
	"figure": true, "footer": true, "form": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "head": true,
	"header": true, "hgroup": true, "hr": true, "html": true, "i": true,
	"iframe": true, "img": true, "input": true, "kbd": true,
	"label": true, "legend": true, "li": true, "link": true, "listing": true,
	"main": true, "mark": true, "menu": true, "meta": true,
	"meter": true, "nav": true, "noscript": true, "object": true, "ol": true,
	"optgroup": true, "option": true, "output": true, "p": true, "pre": true, "progress": true, "q": true, "rp": true,
	"rt": true, "ruby": true, "s": true, "samp": true, "script": true,
	"section": true, "select": true, "slot": true, "small": true,
	"span": true, "strong": true, "style": true, "sub": true,
	"summary": true, "sup": true, "table": true, "tbody": true, "td": true,
	"template": true, "textarea": true, "tfoot": true, "th": true,
	"thead": true, "time": true, "title": true, "tr": true, "u": true, "ul": true, "var": true, "video": true,
	"wbr": true, "xmp": true,
	// Obsolete-but-known HTML elements: these must NOT fall into the
	// unknown-element inline default — e.g. <center> is block and <dir>
	// gets list margins from the UA branch above. (font, big, strike, nobr
	// and acronym are left out: html.css sets them no display, so they are
	// inline; applet and keygen are unknown elements in Blink.)
	"center": true, "dir": true, "marquee": true,
	"plaintext": true, "noembed": true, "noframes": true, "basefont": true,
	"param": true, "frame": true, "frameset": true, "menuitem": true,
}

func isKnownHTMLElement(tag string) bool {
	return knownHTMLElements[tag]
}

// styleParent returns the node whose style node inherits from: its parent in
// the flat tree, the document node for the topmost element. Nil when node has
// none, being outside the flat tree. Mirrors ElementResolveContext's
// parent_element_ (core/css/resolver/element_resolve_context.cc:58-108 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which is
// LayoutTreeBuilderTraversal::ParentElement; the document node counts here
// for the style a fragment's root rules give it (syntheticRootStyle).
func styleParent(node *html.Node) *html.Node {
	return html.LayoutTreeBuilderTraversalParent(node)
}

// inheritanceParent returns the node whose style node inherits from and
// computes its font-size (and lh in its line-height) against, nil, for the
// initial style, for the root element. In a fragment parse (no <html>) it can
// be the document node, whose style stands for the root element's
// (syntheticRootStyle) to every element but that one, to which it would apply
// the em / % / rem of :root twice. Blink resolves documentElement against the
// initial style and leaves its root_element_style_ null
// (core/css/resolver/element_resolve_context.cc:109-113 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func inheritanceParent(node *html.Node) *html.Node {
	if isRootElement(node) {
		return nil
	}
	return styleParent(node)
}

// isRootElement reports whether n is the document's root element, the
// element :root matches: the first element child of the document, which,
// unlike an element named <document>, has no parent.
func isRootElement(n *html.Node) bool {
	return n.Parent != nil && n.Parent.TagName == "document" && n.Parent.Parent == nil && firstElementChild(n.Parent) == n
}

// firstElementChild returns n's first element child, or nil.
func firstElementChild(n *html.Node) *html.Node {
	for _, c := range n.Children {
		if c.Type == html.ElementNode {
			return c
		}
	}
	return nil
}

// inheritFontFamily gives style its parent's font-family when it declares
// none, or an `inherit` that is not resolved yet. The family is inherited before the size is computed: the size
// depends on whether the family is the generic monospace (convertFontSize).
func inheritFontFamily(style, parent *Style) {
	if parent == nil {
		return
	}
	if own, hasOwn := style.Get("font-family"); hasOwn && !isInheritKeyword(own) {
		return
	}
	if family, ok := parent.Get("font-family"); ok {
		style.Set("font-family", family)
	}
}

// ApplyInheritedProperties computes style's font-size against its parent
// (convertFontSize), then copies inheritable properties from the parent that
// style does not set.
func ApplyInheritedProperties(node *html.Node, style *Style, styles map[*html.Node]*Style) {
	parent := styleParent(node)
	if parent == nil {
		return
	}
	parentStyle := styles[parent]
	applyTextAlignValue(style, parentStyle, isRootElement(node))

	inheritFontFamily(style, parentStyle)

	// font-size computes against inheritanceParent's style (CSS Fonts 4 §2.5) — the
	// initial style for the root — so this runs before the nil-parent
	// early return below.
	convertFontSize(style, styles[inheritanceParent(node)])

	// No parent style → nothing more to inherit. The root <html> case (parent is
	// the non-element document) reaches here after resolving its own font-relative
	// font-size above; its remaining values come from ComputeStyle's defaults.
	if parentStyle == nil {
		return
	}

	// CSS Custom Properties (--*) inherit by default (CSS Custom Properties §2.2).
	inheritCustomProperties(style, parentStyle)

	for prop := range inheritableProperties {
		if _, hasOwn := style.Get(prop); !hasOwn {
			// Track that writing-mode was inherited, not explicitly set.
			if inheritProperty(style, parentStyle, prop) && prop == "writing-mode" {
				style.Set("_writing-mode-inherited", "true")
			}
		}
	}
}

// applyTextAlignValue finishes the computed value of text-align, against
// parent, the style inherited from (nil: the initial style). The values that
// depend on the parent mirror Blink's TextAlign::ApplyValue
// (core/css/properties/longhands/longhands_custom.cc:9819 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :10015 @
// feb46ee808abee961e9321277b70b55697d3f8ad):
//   - match-parent and -webkit-match-parent compute to the parent's value, with
//     start and end made left or right by the parent's direction; on the
//     document element (isRoot), to start.
//   - -internal-center, from html.css's `th` rule (HTML 15.3.4), computes to the
//     parent's value if that is not the initial `start`, else to center. So
//     `text-align: end` on a table reaches its th cells.
func applyTextAlignValue(style, parent *Style, isRoot bool) {
	value, ok := style.Get("text-align")
	if !ok {
		return
	}
	keyword := asciiToLower(value)
	switch keyword {
	case "-internal-center":
	case "match-parent", "-webkit-match-parent":
		if isRoot {
			style.Set("text-align", "start")
			return
		}
	default:
		return
	}
	if parent == nil {
		parent = NewStyle()
	}
	computed, ok := parent.Get("text-align")
	if !ok {
		computed = nonDefaultInitialValues["text-align"]
	}
	left, right := "left", "right"
	if parent.GetDirection() == DirectionRTL {
		left, right = right, left
	}
	switch parentKeyword := asciiToLower(computed); {
	case keyword == "-internal-center":
		// -internal-center on the parent too is a th inside a th, built
		// without the cascade having computed the outer one.
		if parentKeyword == "start" || parentKeyword == "-internal-center" {
			computed = "center"
		}
	case parentKeyword == "start":
		computed = left
	case parentKeyword == "end":
		computed = right
	}
	style.Set("text-align", computed)
}

// ApplyInheritedFrom copies inheritable CSS properties from a parent style to
// a child style when the child hasn't explicitly set them, and the parent's
// document's colour schemes. This is used during
// intrinsic sizing when css.ComputeStyle is called standalone (without the full
// document style tree) and inherited properties like font-family are missing.
func ApplyInheritedFrom(child, parent *Style) {
	if child == nil || parent == nil {
		return
	}
	child.documentColorSchemes = parent.documentColorSchemes
	for prop := range inheritableProperties {
		if _, hasOwn := child.Get(prop); !hasOwn {
			inheritProperty(child, parent, prop)
		}
	}
}

// InheritAppliedTextDecorationsFrom copies the parent's accumulated
// text-decoration vector onto an anonymous box's style. text-decoration is
// not a CSS-inheritable property — it propagates via the cascade's
// decorating-box rule (CSS Text Decor 3 §2.1), which
// ResolveAppliedTextDecorations applies only to DOM-tree nodes during the
// cascade phase. Anonymous boxes (block-in-inline wrappers, blockification,
// table wrappers, ruby wrappers, inside ::marker boxes) are created
// post-cascade by the layout-tree builder, so they never go through that
// resolver. Without this explicit copy, descendant text inside an anonymous
// box would see an empty vector and miss its splitting box's decoration —
// the LOU-151 bug observed on `text-decoration-subelements-005`.
//
// Mirrors Blink's builder.SetBaseTextDecorationData(
// parent_style.AppliedTextDecorationData()) in
// StyleResolver::CreateAnonymousStyleBuilderWithDisplay
// (core/css/resolver/style_resolver.cc:3612 @
// 5992657f556bcd9d207a4aca187488462f027cab). Called by
// CreateAnonymousStyleWithDisplay, and by resolveMarkerStyle for an inside
// ::marker (the author ::marker cascade path does not go through the
// builder). Companion to
// the cascade-time method ResolveAppliedTextDecorations in style.go.
func (s *Style) InheritAppliedTextDecorationsFrom(parent *Style) {
	if len(parent.AppliedTextDecorations) > 0 {
		s.AppliedTextDecorations = append([]AppliedTextDecoration(nil), parent.AppliedTextDecorations...)
	}
}

// Cascade ranks of the author-level origins and transitions, in increasing
// priority (CSS Cascade 5 §6.4: author normal < style attribute normal <
// animations < author important < style attribute important < transitions;
// CascadePriority with is_inline_style, and CascadeOrigin's kAuthor <
// kAnimation < kAuthor important < kTransition, cascade_origin.h:15-27 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). 0 is below them all (the UA
// and presentational attributes).
const (
	cascadeRankPresentationalHint int8 = iota
	cascadeRankAuthorNormal
	cascadeRankInlineNormal
	cascadeRankAnimation
	cascadeRankAuthorImportant
	cascadeRankInlineImportant
	cascadeRankTransition
)

// cascadePosition orders two declarations of the cascade: by rank, then by
// the order they were applied in (later wins).
type cascadePosition struct {
	rank int8
	seq  int32
}

func (p cascadePosition) after(q cascadePosition) bool {
	return p.rank > q.rank || (p.rank == q.rank && p.seq > q.seq)
}

// setCascadePosition records the cascade position property was set at, for the
// properties resolveDirectionAwareProperties compares: the logical
// longhands' storage keys and the physical longhands they map onto. A var()
// shorthand's pending longhands are positioned like any longhand.
func (s *Style) setCascadePosition(property string, rank int8) {
	if !tracksCascadePosition(property) {
		return
	}
	if s.cascadePositions == nil {
		s.cascadePositions = make(map[string]cascadePosition)
	}
	s.cascadeSeq++
	s.cascadePositions[property] = cascadePosition{rank, s.cascadeSeq}
}

// tracksCascadePosition reports whether resolveDirectionAwareProperties
// compares property's cascade position: a logical longhand's storage key or
// a physical longhand one maps onto.
func tracksCascadePosition(property string) bool {
	return logicalLonghandStorageKeys[property] != "" || directionAwareTargets[property]
}

// directionAwareTargets are the physical longhands the logical ones map onto.
// Any one writing mode reaches all four sides and both sizes.
var directionAwareTargets = func() map[string]bool {
	m := make(map[string]bool)
	for _, p := range logicalLonghands {
		m[physicalLonghandFor(p.name, "horizontal-tb", false)] = true
	}
	return m
}()

// physicalSidesFor returns the physical sides the flow-relative ones are on
// for a writing-mode and direction (CSS Logical Properties 1 §4).
func physicalSidesFor(wm string, rtl bool) (inlineStart, inlineEnd, blockStart, blockEnd string) {
	switch wm {
	case "vertical-rl", "sideways-rl":
		inlineStart, inlineEnd, blockStart, blockEnd = "top", "bottom", "right", "left"
	case "vertical-lr":
		inlineStart, inlineEnd, blockStart, blockEnd = "top", "bottom", "left", "right"
	case "sideways-lr":
		inlineStart, inlineEnd, blockStart, blockEnd = "bottom", "top", "left", "right"
	default:
		inlineStart, inlineEnd, blockStart, blockEnd = "left", "right", "top", "bottom"
	}
	if rtl {
		inlineStart, inlineEnd = inlineEnd, inlineStart
	}
	return
}

// physicalLonghandFor maps a logical longhand onto its physical longhand for
// a writing-mode and direction (CSSProperty::ResolveDirectionAwareProperty @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func physicalLonghandFor(logical, wm string, rtl bool) string {
	horizontal := wm == "" || wm == "horizontal-tb"
	for _, size := range []string{"inline-size", "block-size"} {
		if prefix, ok := strings.CutSuffix(logical, size); ok {
			if (size == "inline-size") == horizontal {
				return prefix + "width"
			}
			return prefix + "height"
		}
	}
	is, ie, bs, be := physicalSidesFor(wm, rtl)
	for _, edge := range []struct{ name, side string }{
		{"-inline-start", is}, {"-inline-end", ie}, {"-block-start", bs}, {"-block-end", be},
	} {
		family, suffix, ok := strings.Cut(logical, edge.name)
		if !ok {
			continue
		}
		if family == "inset" {
			return edge.side
		}
		return family + "-" + edge.side + suffix
	}
	return ""
}

// resolveDirectionAwareProperty returns the physical longhand that a logical
// one is for the element's writing-mode and direction.
func (s *Style) resolveDirectionAwareProperty(logical string) string {
	wm, _ := s.Get("writing-mode")
	dir, _ := s.Get("direction")
	return physicalLonghandFor(logical, wm, dir == "rtl")
}

// resolveDirectionAwareProperties maps each logical longhand onto its
// physical longhand for the element's computed writing-mode and direction,
// where it wins unless the physical longhand was declared later in
// cascade order, as if the logical declaration had been applied to the
// physical longhand where it cascaded (StyleCascade resolving
// direction-aware properties @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// `initial` and `unset` (these longhands are not inherited) give the
// physical longhand its initial value; `inherit` is carried onto it (and
// recorded as the physical longhand's explicit inheritance), and the result
// reports that, for applyStylesToNode to resolve (resolveInheritKeywords).
// The storage keys are dropped.
func resolveDirectionAwareProperties(style *Style) (carriedInherit bool) {
	for key := range style.Properties {
		logical := logicalLonghandStorageKeys[key]
		if logical == "" {
			continue
		}
		value := style.Properties[key]
		delete(style.Properties, key)
		physical := style.resolveDirectionAwareProperty(logical)
		// A physical longhand declared later wins with no value too: one that
		// `unset`, or a substitution that is invalid, took away.
		if position, declared := style.cascadePositions[physical]; declared && !style.cascadePositions[key].after(position) {
			continue
		}
		kw, _ := cssWideKeyword(value)
		// The logical declaration is now the physical longhand's cascaded
		// value: so is whether that value is an explicit `inherit`.
		style.setExplicitInheritance(physical, kw == "inherit")
		switch kw {
		case "initial", "unset":
			if init, ok := nonDefaultInitialValues[physical]; ok {
				style.Set(physical, init)
			} else {
				delete(style.Properties, physical)
			}
		default:
			style.Set(physical, value)
			carriedInherit = carriedInherit || kw == "inherit"
		}
	}
	return carriedInherit
}

// pendingSubstitutionKeys are the storage keys that hold a pending
// substitution when property, a shorthand, is declared with a value to
// substitute: those its expansion sets. nil when property is a longhand. The
// `transition` that louis14 stores as one value is no shorthand here.
// Mirrors CSSPropertyParser::ParseValueStart adding a
// CSSPendingSubstitutionValue for each longhand
// (core/css/parser/css_property_parser.cc:216-242 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func pendingSubstitutionKeys(property string) []string {
	if property == "all" {
		return allShorthandKeys
	}
	if shorthandLonghands[property] == nil && storedWholeShorthandLonghands[property] == nil {
		return nil
	}
	if property == "border-radius" { // held whole when it is one value
		return append(declarationKeys(property), property)
	}
	return declarationKeys(property)
}

// allShorthandKeys are the storage keys of the longhands `all` sets.
var allShorthandKeys = func() []string {
	var keys []string
	for property := range cssLonghandProperties {
		if allShorthandCovers(property) {
			keys = append(keys, storageKey(property))
		}
	}
	return keys
}()

// pendingSubstitutionPrefix starts a longhand value that is a pending
// substitution of its shorthand's value. U+0000 cannot begin a declared
// value. It reads as a var(), which every check of a declared value lets
// through until it is substituted; some (normalizeAndValidateFontFamily) look
// for neither env() nor attr().
const pendingSubstitutionPrefix = "\x00pending-substitution:var("

// pendingSubstitutionValue is a longhand's value when its shorthand's
// declared value contains a substitution function: the shorthand and that
// value, substituted and parsed at computed-value time. The longhand takes
// part in the cascade at the shorthand's own priority and source position, so
// a later or higher-priority declaration of the longhand overrides it
// (CSSPendingSubstitutionValue, css_pending_substitution_value.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func pendingSubstitutionValue(shorthand, value string) string {
	return pendingSubstitutionPrefix + shorthand + "\x00" + value
}

// parsePendingSubstitution splits a pendingSubstitutionValue into its
// shorthand and declared value.
func parsePendingSubstitution(v string) (shorthand, value string, ok bool) {
	rest, ok := strings.CutPrefix(v, pendingSubstitutionPrefix)
	if !ok {
		return "", "", false
	}
	return strings.Cut(rest, "\x00")
}

// substitutionLookup is a style with the computed custom properties of an
// element whose cascaded ones are in style and that inherits from parent, for
// its substituteVarAndEnv.
func substitutionLookup(style, parent *Style) *Style {
	lookup := NewStyle()
	cascade := newStyleCascade(style, parent, nil)
	for _, from := range []*Style{parent, style} {
		if from == nil {
			continue
		}
		for name := range from.Properties {
			if !isCustomProperty(name) {
				continue
			}
			if computed := cascade.lookupAndApply(name); computed.set {
				lookup.Properties[name] = computed.value
			}
		}
	}
	return lookup
}

// computedLengthProperties are the properties whose <length> components
// compute to absolute px at style build, with the rounding Blink's converter
// applies (nil = unrounded): outline-offset through ConvertOutlineOffset,
// outline-width through ConvertBorderWidth → ClampLineWidth, tab-size through
// ConvertLengthOrTabSpaces (core/css/resolver/style_builder_converter.cc
// :2004-2015, :1974-2002, :1965-1972, :2182-2194), text-indent through
// TextIndent::ApplyValue → ConvertToLength
// (core/css/properties/longhands/longhands_custom.cc:10267-10292),
// text-underline-offset through ConvertTextUnderlineOffset →
// ConvertLengthOrAuto (style_builder_converter.cc:3259-3263) and
// border-spacing's -webkit-border-{horizontal,vertical}-spacing longhands
// through ConvertComputedLength (style_builder_converter.h:478-482;
// converters named in core/css/css_properties.json5), all @
// 5992657f556bcd9d207a4aca187488462f027cab. The four border-*-width longhands
// name outline-width's ConvertBorderWidth too (css_properties.json5:2476,
// :2643, :2719, :2846 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var computedLengthProperties = []struct {
	property string
	round    func(float64) float64
}{
	{"outline-offset", convertOutlineOffset},
	{"outline-width", ClampLineWidth},
	{"border-top-width", ClampLineWidth},
	{"border-right-width", ClampLineWidth},
	{"border-bottom-width", ClampLineWidth},
	{"border-left-width", ClampLineWidth},
	{"tab-size", func(px float64) float64 { return math.Max(px, 0) }},
	{"text-indent", nil},
	{"text-underline-offset", nil},
	{"border-spacing", nil},
	// ConvertSpacing (core/css/resolver/style_builder_converter.cc:2805-2813
	// @ feb46ee808abee961e9321277b70b55697d3f8ad; :2785 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a child inherits the
	// lengths, and the percentage for its own font size.
	{"letter-spacing", nil},
	{"word-spacing", nil},
}

// absolutizeComputedLengths rewrites each <length> component of the
// computedLengthProperties to its absolute px computed value against the
// element's own (final) font and viewport, so an inheriting child (by default
// or through `inherit`) copies the parent's length instead of re-resolving em
// / ex / ch against its own font (WPT css-ui/outline-008, outline-010).
// Keywords, bare numbers (a tab-size space count, whose math functions
// computeLonghandValues resolves first, or a unitless 0), unitless math
// functions (a <number>) and percentages — bare or inside a math function —
// stay as declared: a percentage resolves at use time (text-indent against the
// containing block, text-underline-offset against the element's own 1em). The
// computed white-space and text-wrap are written beside their longhands here
// too. Each value rewritten is kept beside its computed one, for a style with
// another font to compute again (lengthForFont). Idempotent.
func absolutizeComputedLengths(style *Style) {
	// First, so that a <number> math function is not taken for a length.
	computeLonghandValues(style)
	materializeWrappingShorthands(style)
	for _, p := range computedLengthProperties {
		val, ok := style.Get(p.property)
		if !ok {
			continue
		}
		if computed, changed := computeLengthComponents(style, val, p.round); changed {
			style.keepDeclaredLength(p.property, declaredLength{val, computed})
			style.Set(p.property, computed)
		}
	}
}

// declaredLength is an element's own value from before the cascade rewrote it
// to the value computed against the element's or its parent's font, and that
// computed value: one of the computedLengthProperties
// (absolutizeComputedLengths), font-size (convertFontSize), a relative
// font-weight (convertRelativeFontWeight) or line-height
// (absolutizeLineHeight).
type declaredLength struct{ declared, computed string }

// keepDeclaredLength records length for property; a value that computes to
// itself needs no entry unless it replaces one. The map is shared with the
// style's clones, so a change replaces it.
func (s *Style) keepDeclaredLength(property string, length declaredLength) {
	old, kept := s.declaredLengths[property]
	if kept && old == length || !kept && length.declared == length.computed {
		return
	}
	lengths := make(map[string]declaredLength, len(s.declaredLengths)+1)
	maps.Copy(lengths, s.declaredLengths)
	lengths[property] = length
	s.declaredLengths = lengths
}

// computeLengthComponents rewrites each space-separated <length> component of
// val to px against style, rounded by round (nil = unrounded), reporting
// whether any component changed.
func computeLengthComponents(style *Style, val string, round func(float64) float64) (string, bool) {
	if isPxLiteral(val) { // the common case: inherited, or written as computed
		if round == nil {
			return val, false
		}
		if px, err := strconv.ParseFloat(strings.TrimSuffix(val, "px"), 64); err == nil && formatPx(round(px)) == val {
			return val, false
		}
	}
	parts := splitShorthandParts(val)
	changed := false
	for i, part := range parts {
		// No units: a keyword, a bare number or a unitless math function.
		units := dimensionUnits(part)
		if len(units) == 0 {
			continue
		}
		if slices.Contains(units, "%") {
			// A percentage resolves at use time; compute only the length
			// terms of a math function around it.
			if s := computeMathLengthTerms(style, part); s != part {
				parts[i], changed = s, true
			}
			continue
		}
		px, ok := style.GetLengthForVal(part)
		if !ok {
			continue
		}
		if round != nil {
			px = round(px)
		}
		if s := formatPx(px); s != part {
			parts[i], changed = s, true
		}
	}
	if !changed {
		return val, false
	}
	return strings.Join(parts, " "), true
}

// convertOutlineOffset rounds a computed outline-offset: magnitudes in (0,1)
// round away from zero to ±1, larger magnitudes truncate toward zero. Mirrors
// StyleBuilderConverter::ConvertOutlineOffset
// (core/css/resolver/style_builder_converter.cc:2004-2015 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func convertOutlineOffset(px float64) float64 {
	abs := math.Abs(px)
	switch {
	case abs > 0 && abs < 1:
		abs = 1
	default:
		abs = math.Floor(abs)
	}
	if px < 0 {
		return -abs
	}
	return abs
}

// isPxLiteral reports whether val is a single px <dimension> — a length that is
// already its own computed value. A function, or a second component beside the
// dimension, still has to be computed.
func isPxLiteral(val string) bool {
	v := strings.Trim(val, cssWhitespace)
	if strings.ContainsAny(v, cssWhitespace+"(") {
		return false
	}
	units := dimensionUnits(v)
	return len(units) == 1 && units[0] == "px"
}

// resolveStyle computes the style of the element node from the computed styles
// of its ancestors, complete with what it inherits, its font, its computed
// lengths and the values of its animations and transitions: its base style,
// or, when something animates it, its cascade applied again with those values.
// frame is node's own. This is node's style recalc: its running animations
// and transitions are updated. Mirrors StyleResolver::ResolveStyle
// (core/css/resolver/style_resolver.cc:1367-1494 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *styleResolver) resolveStyle(node *html.Node, frame *styleScopeFrame) *Style {
	r.stats.elementsStyled++
	parentStyle := r.styles[inheritanceParent(node)]
	declarations := r.collectDeclarations(node, frame)
	mayTransition := r.runsTransitions && declarations.mayTransition()
	var again *collectedDeclarations
	if mayTransition || declarations.layers.declaresAnimation() {
		again = declarations.copy()
	}

	declarations.apply(parentStyle, nil)
	style := r.finishStyle(&declarations, r.styles)
	if again != nil {
		style = r.applyAnimatedStyle(node, &declarations, again, style, mayTransition)
	} else {
		displayNone := style.GetDisplay() == DisplayNone
		calculateAnimationUpdate(node, nil, r.timeline, displayNone)
		recordDisplayedStyle(node, displayNone, displayNone)
	}
	if !r.runsTransitions {
		return style
	}
	if !node.HasDisplayedStyle {
		clearUndisplayedStyle(node)
		return style
	}
	node.ComputedStyle = style
	return style
}

// applyAnimatedStyle updates the animations and transitions of the element
// node, and returns its style with their values: base, its base style, when
// there are none, and else again, the copy of its declarations, applied with
// them. declarations are those base was applied from. Mirrors
// StyleResolver::ApplyAnimatedStyle (core/css/resolver/
// style_resolver.cc:2565-2671 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *styleResolver) applyAnimatedStyle(node *html.Node, declarations, again *collectedDeclarations, base *Style, mayTransition bool) *Style {
	baseDisplayNone := base.GetDisplay() == DisplayNone
	anims, localTimes := calculateAnimationUpdate(node, declarations.resolveAnimations(), r.timeline, baseDisplayNone)
	cascade := declarations.layers.cascade
	active := newActiveInterpolations(cascade, anims, localTimes, declarations.importantProps)
	adjustedBase := base
	if r.runsTransitions && node.TagName == "img" && node.LayoutDisposition == html.LayoutDispositionFallbackContent {
		// The caller adjusts this style once every style is resolved
		// (AdjustImageFallbackHostStylesInTree), and what the next recalc
		// compares with must be adjusted like the one it compares. Blink
		// adjusts in the element's style resolution (Element::AdjustStyle,
		// core/dom/element.cc:4970 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		adjusted := *base
		adjusted.Properties = maps.Clone(base.Properties)
		adjustedBase = &adjusted
		AdjustHostStyle(node, adjustedBase)
	}
	active.setBase(adjustedBase)

	apply := func(copied *collectedDeclarations) *Style {
		copied.apply(r.styles[inheritanceParent(node)], active)
		return r.finishStyle(copied, r.styles)
	}
	style := base
	if active.mayChangeDisplay(again.layers.style.Properties["display"]) {
		// An element that is not displayed has no transitions, so its display
		// must be known ahead of the application that has their values.
		ahead := again
		if mayTransition {
			ahead = again.copy()
		}
		style = apply(ahead)
	}
	recordDisplayedStyle(node, baseDisplayNone, style.GetDisplay() == DisplayNone)
	if mayTransition && node.HasDisplayedStyle {
		active.transitions = r.updateTransitions(node, adjustedBase, active.properties)
	}

	if !active.isEmpty() {
		r.stats.stylesAnimated++
		if style == base || active.transitions != nil {
			style = apply(again)
		}
		style.keepBaseComputedStyle(adjustedBase, active.transitions)
	}
	style.currentAnimations |= active.currentAnimations
	return style
}

// resolveBaseStyle computes the style of the element node without its
// animations and transitions, inheriting from parentStyles, and leaves node as
// it is. @container rules and node's scope read the finished styles. It is for
// a node whose style this recalc has resolved. Mirrors
// StyleResolver::ResolveBaseStyle (core/css/resolver/style_resolver.cc:
// 1496-1511 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// CSSAnimations::EnsureAfterChangeStyle calls.
func (r *styleResolver) resolveBaseStyle(node *html.Node, frame *styleScopeFrame, parentStyles map[*html.Node]*Style) *Style {
	parentStyle := parentStyles[inheritanceParent(node)]
	declarations := r.collectDeclarations(node, frame)
	declarations.apply(parentStyle, nil)
	return r.finishStyle(&declarations, parentStyles)
}

// finishStyle returns the style with the declarations applied, complete with
// what it inherits from styles, the ancestors' computed ones, its font and
// its computed lengths.
func (r *styleResolver) finishStyle(declarations *collectedDeclarations, styles map[*html.Node]*Style) *Style {
	node, style := declarations.layers.node, declarations.takeStyle()
	parent := styleParent(node)
	style.fontSelector = r.fontSelector
	style.resolver = r
	style.scopeFrame = declarations.collector.frame
	style.BaseDir = r.baseDir
	style.documentColorSchemes = r.colorSchemes
	resolveInheritValues(node, style, styles)
	ApplyInheritedProperties(node, style, styles)
	resolveComputedTimeDeclarations(node, style, styles)
	// The element's font properties are final here (@container rules
	// included, cascaded with the rest), so build its font
	// (UpdateFont), then compute line-height against it, then record the lh
	// size (UpdateLineHeight) — Blink's StyleCascade::Apply order
	// (style_cascade.cc:310-315 @ 5992657f556bcd9d207a4aca187488462f027cab).
	// line-height computes to an absolute length unless it is `normal` or a
	// bare number (CSS 2.1 §10.8.1), so descendants inherit the length rather
	// than re-resolving em / % / ex / ch / ic / cap against their own font.
	// Mirrors Blink's StyleBuilderConverter::ConvertLineHeight
	// (style_builder_converter.cc:2212 @ same SHA): lengths and calc() become
	// Length::Fixed, a percentage is taken of the element's computed font-size,
	// and only a number is kept as a multiplier. Blink applies line-height while
	// CSSToLengthConversionData's LineHeightSize still holds the parent's, so lh
	// here resolves against the parent's line-height.
	applyFontAndLineHeight(style, styles[inheritanceParent(node)])
	// The font is final here (@container rules included), so compute the
	// computedLengthProperties' lengths against it.
	absolutizeComputedLengths(style)
	// transform and transform-origin compute their lengths to absolute
	// values at the same point (StyleBuilderConverter).
	style.applyTransformConversions()
	// StyleAdjuster's display adjustments (blockification against the
	// layout parent, float / out-of-flow / root blockification, unboxing
	// rules, orthogonal inline → inline-block) run once the cascade is
	// complete, before text decorations are applied: Blink's
	// AdjustComputedStyle order (style_adjuster.cc:1196-1199 vs :1278 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	AdjustComputedStyle(node, style, LayoutParentStyle(parent, styles))
	if html.IsTextButton(node) || html.IsRangeInput(node) || html.IsTextField(node) {
		adjustInputStyle(node, style, declarations.authorLook.hasBackgroundOrBorder())
	}
	adjustSliderStyle(node, style, styles)
	adjustInnerEditorStyle(node, style, styles)
	// CSS Text Decor 3 §2: accumulate AppliedTextDecorations from parent.
	// Must run AFTER longhand resolution so this element's contribution sees
	// final text-decoration-line/style/color/thickness values. Mirrors
	// Blink's StyleBuilder append-to-inherited-vector at SHA
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f (applied_text_decoration.h:18-50).
	style.ResolveAppliedTextDecorations(styles[parent], node)
	return style
}

// applyStylesToNode recursively applies styles to a node and its children
//
// frame is the parent element's styleScopeFrame (nil at the root); node's
// own frame chains to it (Blink creates a StyleScopeFrame per element in
// style recalc).
func (r *styleResolver) applyStylesToNode(node *html.Node, frame *styleScopeFrame) {
	if node.Type == html.ElementNode && node.TagName != "document" {
		frame = newStyleScopeFrame(node, frame)
		r.styles[node] = r.resolveStyle(node, frame)
	}

	// Always traverse the flat tree children (parent is already computed, so
	// top-down order is maintained). What is not in the flat tree, a host's
	// child without a slot or the fallback content of a slot in use, gets no
	// style (Element::RecalcStyle, core/dom/element.cc:5284-5294 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, goes on to the shadow root of
	// a host and the assigned nodes of a slot).
	for _, child := range html.FlatTreeTraversalChildrenOf(node) {
		r.applyStylesToNode(child, frame)
		if child.TagName != "html" && isRootElement(child) {
			if style := r.syntheticRootStyle(r.styles[child]); style != nil {
				r.styles[node] = style
			}
		}
	}
}

// syntheticRootStyle returns the style of the document node in a fragment
// parse, from that of the root element; nil when it would hold nothing.
//
// When the HTML parser doesn't create implicit <html>/<body> elements (common
// for fragment-style HTML and WPT test files), elements appear as direct
// children of doc.Root. The first of them matches :root, and what the :root
// rules give it (font-size, font-family, etc.) has to reach the others, its
// siblings, as it would reach the children of an <html>. So doc.Root gets a
// style with the inheritable properties of the first one's, and the siblings
// inherit from it (ApplyInheritedProperties). The first one's style is
// finished by then, animations and transitions included: its siblings
// inherit the values those have reached.
//
// Only the fragment case: when the parser DID create a real <html> element it is
// the :root and inheritance propagates from it normally — synthesizing a doc.Root
// style there is unnecessary and would wrongly add a styles[document] entry for the
// non-element document root (regression guard: TestApplyStylesToDocument).
//
// Blink stores a ComputedStyle on Element only — a non-element Document never gets
// one (Node::GetComputedStyle guards IsElementNode, node.cc:3771; the document's
// sole style is the viewport style on the LayoutView object, document.cc:3233, not
// the Document node), and style recalc roots at documentElement/<html>. This
// synthetic doc.Root style is a louis14-only accommodation for the no-<html>
// fragment parse, which has no Blink analog (Blink always synthesizes <html>;
// fragments target a DocumentFragment). Verified @ Chromium main
// 9ef004e13d28eed9671f6275685da42b8b08a610.
func (r *styleResolver) syntheticRootStyle(rootElementStyle *Style) *Style {
	style := NewStyle()
	for prop := range inheritableProperties {
		// CSS Writing Modes §7.1: writing-mode's initial value is horizontal-tb.
		// Don't propagate from :root to synthetic doc root — otherwise every
		// descendant inherits it and the parentIsVertical guard blocks transforms.
		if prop == "writing-mode" {
			continue
		}
		if val, ok := rootElementStyle.Get(prop); ok {
			style.Set(prop, val)
		}
	}
	// Also propagate CSS custom properties (--*) which inherit by default
	inheritCustomProperties(style, rootElementStyle)
	if len(style.Properties) == 0 {
		return nil
	}
	style.ViewportWidth = r.viewport.unitsWidth
	style.ViewportHeight = r.viewport.unitsHeight
	style.BaseDir = r.baseDir
	style.documentColorSchemes = r.colorSchemes
	// rem resolves against :root's computed font-size below doc.Root,
	// and rex / rch / ric / rcap against its font.
	style.remFontSize = rootElementStyle.remFontSize
	style.rootFont = rootElementStyle.rootFont
	// The synthetic root is a style like any other: build its font
	// so its own metrics (and lh size) are set too.
	style.UpdateFont(r.fontSelector)
	style.UpdateLineHeight()
	return style
}

// applyDeclarationPass applies the declarations of one importance from a
// declaration block (a rule's or a style attribute's):
// `all` first, since parseDeclarations keeps only the declarations after it,
// then the rest. The normal pass leaves the properties importantProps holds;
// the important pass adds what it sets to importantProps, an `all` every
// longhand it covers. allowed, when non-nil, filters the properties (a
// pseudo-element's applicable set); apply applies one declaration. The
// declarations go in source order (block.Order).
func applyDeclarationPass(style *Style, block *DeclarationResult, important bool, importantProps map[string]bool, allowed func(string) bool, apply func(property, value string)) {
	decls, declImportant := block.Declarations, block.Important
	takes := func(p string) bool {
		return declImportant[p] == important && (allowed == nil || allowed(p))
	}
	if v, ok := decls["all"]; ok && takes("all") {
		switch {
		case important:
			apply("all", v)
			importantProps["all"] = true
			for p := range cssLonghandProperties {
				if allShorthandCovers(p) {
					importantProps[p] = true
				}
			}
			for p := range logicalLonghandStorageKeys {
				importantProps[p] = true
			}
		case !importantProps["all"]:
			// `all` sets every longhand it covers; restore the important ones.
			kept := make(map[string]*string, len(importantProps))
			for p := range importantProps {
				if v, ok := style.Properties[p]; ok {
					kept[p] = &v
				} else {
					kept[p] = nil
				}
			}
			apply("all", v)
			for p, v := range kept {
				if v != nil {
					style.Properties[p] = *v
				} else {
					delete(style.Properties, p)
				}
			}
		}
	}
	for _, p := range block.Order {
		if p == "all" || !takes(p) || (!important && importantProps[p]) {
			continue
		}
		apply(p, decls[p])
		if important {
			importantProps[p] = true
		}
	}
}

// resolveComputedTimeDeclarations resolves what waits for the element's
// inherited values: logical size and box properties onto their physical
// side for the computed writing-mode and direction, and any `inherit` a
// logical declaration carried onto a physical property.
func resolveComputedTimeDeclarations(node *html.Node, style *Style, styles map[*html.Node]*Style) {
	if resolveDirectionAwareProperties(style) {
		resolveInheritKeywords(node, style, styles)
	}
}

// evaluateContainerQuery reports whether every level of cq's chain matches
// (EvaluateAndAddContainerQueries, element_rule_collector.cc:288-316 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): each level finds its own
// container, the first candidate being first.
func evaluateContainerQuery(first *html.Node, cq *ContainerQuery, styles map[*html.Node]*Style) bool {
	for ; cq != nil; cq = cq.Parent {
		if !evaluateContainerQueryLevel(first, cq, styles) {
			return false
		}
	}
	return true
}

// evaluateContainerQueryLevel walks up the flat tree from first to find a
// matching container and evaluates size conditions.
func evaluateContainerQueryLevel(first *html.Node, cq *ContainerQuery, styles map[*html.Node]*Style) bool {
	ancestor := first
	for ancestor != nil {
		ancestorStyle, ok := styles[ancestor]
		if !ok {
			ancestor = styleParent(ancestor)
			continue
		}

		containerType, _ := ancestorStyle.Get("container-type")
		if containerType != "inline-size" && containerType != "size" {
			ancestor = styleParent(ancestor)
			continue
		}

		// Check container name if specified
		if cq.Name != "" {
			containerName, _ := ancestorStyle.Get("container-name")
			if containerName != cq.Name {
				ancestor = styleParent(ancestor)
				continue
			}
		}

		// Found a matching container — evaluate conditions against its width
		widthStr, _ := ancestorStyle.Get("width")
		containerWidth, ok := ParseLength(widthStr)
		// Blink queries the container's laid-out size
		// (ContainerQueryEvaluator::SizeContainerChanged,
		// core/css/container_query_evaluator.cc:362-377, called from layout,
		// core/layout/block_node.cc:501-505 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Here the style stands
		// in for it, and a math function with a percentage, which a blended
		// width can be, is estimated as GetLength estimates it.
		if !ok && IsMathFunctionWithPercent(widthStr) {
			containerWidth, _ = ancestorStyle.GetLengthForVal(widthStr)
		}

		for _, cond := range cq.Conditions {
			condValue, _ := ParseLength(cond.Value)
			switch cond.Feature {
			case "min-width":
				if containerWidth < condValue {
					return false
				}
			case "max-width":
				if containerWidth > condValue {
					return false
				}
			case "width":
				if containerWidth != condValue {
					return false
				}
			}
		}
		return true
	}
	return false
}

// setFormBorder sets individual border properties for form element UA styles.
// style.Set() doesn't expand shorthands, so we must set each property individually.
func setFormBorder(style *Style, width, borderStyle, color string) {
	for _, side := range physicalSides {
		if _, ok := style.Get("border-" + side + "-width"); !ok {
			style.Set("border-"+side+"-width", width)
		}
		if _, ok := style.Get("border-" + side + "-style"); !ok {
			style.Set("border-"+side+"-style", borderStyle)
		}
		if _, ok := style.Get("border-" + side + "-color"); !ok {
			style.Set("border-"+side+"-color", color)
		}
	}
}

// setFormPadding sets individual padding properties for form element UA styles.
func setFormPadding(style *Style, top, right, bottom, left string) {
	if _, ok := style.Get("padding-top"); !ok {
		style.Set("padding-top", top)
	}
	if _, ok := style.Get("padding-right"); !ok {
		style.Set("padding-right", right)
	}
	if _, ok := style.Get("padding-bottom"); !ok {
		style.Set("padding-bottom", bottom)
	}
	if _, ok := style.Get("padding-left"); !ok {
		style.Set("padding-left", left)
	}
}

// pxValue appends "px" to s, stripping any existing "px" suffix first so that
// attribute values like "100px" don't become "100pxpx".
func pxValue(s string) string {
	return strings.TrimSuffix(s, "px") + "px"
}

// addHTMLLengthToStyle maps a dimension attribute value to property as px,
// or % for a percentage; a relative ('*') or unparsable value adds nothing
// (HTMLElement::AddHTMLLengthToStyle with percentages and zero allowed,
// core/html/html_element.cc:3811-3834; ParseDimensionValue @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func addHTMLLengthToStyle(style *Style, property, value string) {
	d, ok := html.ParseDimensionValue(value)
	if !ok || d.Type == html.HTMLDimensionRelative {
		return
	}
	unit := "px"
	if d.Type == html.HTMLDimensionPercentage {
		unit = "%"
	}
	style.Set(property, strconv.FormatFloat(d.Value, 'g', -1, 64)+unit)
}

// applyAlignmentAttributeToStyle maps the align attribute of embedded content
// to float and vertical-align, ASCII case-insensitively
// (HTMLElement::ApplyAlignmentAttributeToStyle, core/html/html_element.cc:1136
// @ feb46ee808abee961e9321277b70b55697d3f8ad). louis14 lays
// -webkit-baseline-middle out as baseline.
func applyAlignmentAttributeToStyle(style *Style, value string) {
	verticalAlign := ""
	switch v := asciiToLower(value); v {
	case "left", "right":
		style.Set("float", v)
		verticalAlign = "top"
	case "top":
		verticalAlign = "top"
	case "middle", "center":
		verticalAlign = "-webkit-baseline-middle"
	case "bottom":
		verticalAlign = "baseline"
	case "texttop":
		verticalAlign = "text-top"
	case "absmiddle", "abscenter":
		verticalAlign = "middle"
	case "absbottom":
		verticalAlign = "bottom"
	}
	if verticalAlign != "" {
		style.Set("vertical-align", verticalAlign)
	}
}

// applyAspectRatioToStyle sets the presentational hint
// `aspect-ratio: auto w / h` (HTMLElement::ApplyAspectRatioToStyle,
// core/html/html_element.cc:1082-1098 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func applyAspectRatioToStyle(style *Style, w, h float64) {
	style.Set("aspect-ratio", "auto "+strconv.FormatFloat(w, 'g', -1, 64)+" / "+strconv.FormatFloat(h, 'g', -1, 64))
}

// applyPresentationalAttributes maps HTML presentational attributes to CSS properties.
// These have lower priority than author CSS — they're applied before stylesheet rules
// and inline styles, so CSS can override them.
func applyPresentationalAttributes(node *html.Node, style *Style) {
	if node.Type != html.ElementNode {
		return
	}

	// bgcolor → background-color (on table, tr, td, th, body)
	if val, ok := node.GetAttribute("bgcolor"); ok {
		style.Set("background-color", val)
	}

	// width attribute → CSS width (on table, td, th, img, etc.)
	// Per HTML spec (2022+), canvas and video width/height attributes set
	// intrinsic dimensions and aspect-ratio, NOT CSS width/height. This lets
	// CSS height override the attribute height and have the width transfer
	// through the aspect ratio correctly.
	if val, ok := node.GetAttribute("width"); ok && respectsHeightAndWidthAttributes(node) {
		switch node.TagName {
		case "img", "iframe", "embed", "object", "hr":
			addHTMLLengthToStyle(style, "width", val)
		case "table", "td", "th", "col", "colgroup", "input":
			if strings.HasSuffix(val, "%") {
				style.Set("width", val)
			} else {
				// Numeric value = pixels
				style.Set("width", pxValue(val))
			}
		}
	}

	// height attribute → CSS height.
	// Per HTML spec (2024), canvas and video height attributes do NOT map to CSS
	// height directly — they define the element's intrinsic coordinate space height
	// and establish a CSS aspect-ratio when paired with the width attribute.
	// Excluding canvas/video from the height→CSS height mapping ensures that
	// CSS Containment (contain:size) can correctly use the intrinsic aspect ratio
	// to determine block-size from an author-set inline-size.
	if val, ok := node.GetAttribute("height"); ok && respectsHeightAndWidthAttributes(node) {
		switch node.TagName {
		case "img", "iframe", "embed", "object":
			addHTMLLengthToStyle(style, "height", val)
		case "table", "td", "th", "tr", "input":
			if strings.HasSuffix(val, "%") {
				style.Set("height", val)
			} else {
				style.Set("height", pxValue(val))
			}
		}
	}

	// canvas, img and video: width+height attributes → the presentational
	// hint `aspect-ratio: auto w / h`, so a natural ratio (e.g. under
	// object-view-box) still wins and a size-contained element, whose
	// natural ratio is ignored, falls back to it.
	wVal, wOk := node.GetAttribute("width")
	hVal, hOk := node.GetAttribute("height")
	if wOk && hOk {
		switch node.TagName {
		case "canvas":
			// HTMLCanvasElement::CollectStyleForPresentationAttribute →
			// ApplyIntegerAspectRatioToStyle (core/html/canvas/
			// html_canvas_element.cc:1426-1440, core/html/html_element.cc:
			// 1069-1080 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): both
			// attributes non-negative integers.
			w, wOk := html.ParseHTMLNonNegativeInteger(wVal)
			h, hOk := html.ParseHTMLNonNegativeInteger(hVal)
			if wOk && hOk {
				applyAspectRatioToStyle(style, float64(w), float64(h))
			}
		case "img", "video":
			// HTMLImageElement / HTMLVideoElement::
			// CollectStyleForPresentationAttribute → ApplyAspectRatioToStyle
			// (html_image_element.cc:183-198, html_video_element.cc:312-330,
			// html_element.cc:1056-1067): both attributes absolute dimension
			// values.
			w, wOk := html.ParseDimensionValue(wVal)
			h, hOk := html.ParseDimensionValue(hVal)
			if wOk && hOk && w.IsAbsolute() && h.IsAbsolute() {
				applyAspectRatioToStyle(style, w.Value, h.Value)
			}
		}
	}

	// align → text-align (on td, th, tr, div, p, etc.)
	if val, ok := node.GetAttribute("align"); ok {
		switch val {
		case "left", "center", "right", "justify":
			switch node.TagName {
			case "td", "th", "tr", "div", "p", "h1", "h2", "h3", "h4", "h5", "h6", "table":
				style.Set("text-align", val)
			}
		}
		// table align="center" → auto margins
		if val == "center" && node.TagName == "table" {
			style.Set("margin-left", "auto")
			style.Set("margin-right", "auto")
		}
		// CollectStyleForPresentationAttribute of HTMLImageElement
		// (core/html/html_image_element.cc:183), HTMLIFrameElement
		// (html_iframe_element.cc:146) and HTMLPlugInElement, for <embed> and
		// <object> (html_plugin_element.cc:532), all @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
		switch node.TagName {
		case "img", "iframe", "embed", "object":
			applyAlignmentAttributeToStyle(style, val)
		}
	}

	// <iframe frameborder>: a value that is zero as a loose integer, or is
	// no integer, takes the border away
	// (HTMLIFrameElement::CollectStyleForPresentationAttribute, core/html/
	// html_iframe_element.cc:182 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	if val, ok := node.GetAttribute("frameborder"); ok && node.TagName == "iframe" {
		if n, ok := html.ParseHTMLInteger(val); !ok || n == 0 {
			expandShorthand(style, "border-width", "0px")
		}
	}

	// <br clear> → clear: "all" is "both", any other value is parsed as
	// the clear keyword. Mirrors Blink's
	// HTMLBRElement::CollectStyleForPresentationAttribute
	// (html/html_br_element.cc:41-60 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if val, ok := node.GetAttribute("clear"); ok && node.TagName == "br" {
		switch val = asciiToLower(val); val {
		case "all":
			style.Set("clear", "both")
		case "none", "left", "right", "both", "inline-start", "inline-end":
			style.Set("clear", val)
		}
	}

	// valign → vertical-align (on td, th, tr)
	if val, ok := node.GetAttribute("valign"); ok {
		switch node.TagName {
		case "td", "th", "tr":
			style.Set("vertical-align", val)
		}
	}

	// border attribute on table → border-width on cells
	if val, ok := node.GetAttribute("border"); ok {
		if node.TagName == "table" {
			style.Set("border-width", pxValue(val))
			style.Set("border-style", "outset")
		}
	}

	// cellspacing on table → border-spacing
	if val, ok := node.GetAttribute("cellspacing"); ok {
		if node.TagName == "table" {
			style.Set("border-spacing", pxValue(val))
		}
	}

	// <center> element → text-align: center + auto margins for block children
	if node.TagName == "center" {
		style.Set("text-align", "center")
	}

	// A cell takes its padding from its table: the cellpadding attribute,
	// else 1px (html.css leaves td and th without one for this); none when
	// it is 0. Mirrors HTMLTableCellElement::
	// AdditionalPresentationAttributeStyle (html_table_cell_element.cc:
	// 126-130) returning HTMLTableElement::CreateSharedCellStyle's padding
	// (html_table_element.cc:589-592 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if node.TagName == "td" || node.TagName == "th" {
		if table := parentTable(node); table != nil {
			if padding := tableCellPadding(table); padding != 0 {
				expandShorthand(style, "padding", formatPx(float64(padding)))
			}
		}
	}

	applyTableRulesStyle(node, style)

	// colspan attribute — stored for table layout (not a CSS property,
	// but we note it here so table layout can read it from the style)
	if val, ok := node.GetAttribute("colspan"); ok {
		if node.TagName == "td" || node.TagName == "th" {
			style.Set("-x-colspan", val)
		}
	}

	// color attribute → color (on font etc.; an hr's colours its line)
	if val, ok := node.GetAttribute("color"); ok && node.TagName != "hr" {
		style.Set("color", val)
	}

	if node.TagName == "hr" {
		applyHRPresentationalAttributes(node, style)
	}

	// <font size="N"> → font-size
	if node.TagName == "font" {
		if val, ok := node.GetAttribute("size"); ok {
			if fontSize := fontSizeFromHTMLSize(val); fontSize != "" {
				style.Set("font-size", fontSize)
			}
		}
		if val, ok := node.GetAttribute("face"); ok {
			style.Set("font-family", val)
		}
	}

	// HTML5 list counter presentational hints (HTML §6.4.6, §6.4.7):
	//
	// <ol reversed>   → counter-reset: reversed(list-item)
	//   CSS counter-reset for list-item uses the CSS Lists auto-initial algorithm
	//   (CountUsage / computeReversedCounterInitial) to count items in scope,
	//   matching Blink's list rendering. The `start` attribute is IGNORED for
	//   the CSS counter when `reversed` is present — the CSS spec mandates
	//   the auto-initial computation, not the HTML `start` value.
	//
	// <ol start="N">  → counter-reset: list-item N   (no reversed attribute)
	//   The `start` attribute sets the list-item counter to an explicit N.
	//   Overrides any UA stylesheet value; CSS can further override it.
	//
	// <li value="N">  → counter-set: list-item N
	//   The `value` attribute jumps the counter to N at this item.
	//
	// These presentational hints run before author CSS, so author `counter-reset`
	// rules override them. Only applied to the specific elements; not inherited.
	// They are HTML elements' hints (and html.css's list rules), so an element
	// of another namespace with the same tag name gets none.
	tagName := node.TagName
	if node.NamespaceURI() != html.XHTMLNamespaceURI {
		tagName = ""
	}
	switch tagName {
	case "ol":
		_, hasReversed := node.GetAttribute("reversed")
		startVal, hasStart := node.GetAttribute("start")
		if hasReversed {
			if n, err := strconv.Atoi(startVal); hasStart && err == nil {
				// reversed + start=N: the first item shows N counting
				// down. Each reversed list item applies its implicit -1,
				// so the scope resets to N+1 (HTML ordinal-value;
				// li-value-reversed-017).
				style.Set("counter-reset", "reversed(list-item) "+strconv.Itoa(n+1))
			} else {
				// reversed(list-item) without explicit integer: let the CSS
				// auto-initial algorithm compute the initial value from the
				// scope.
				style.Set("counter-reset", "reversed(list-item)")
			}
		} else if hasStart {
			if n, err := strconv.Atoi(startVal); err == nil {
				// HTML's ordinal semantics: the FIRST item shows N. Each
				// list item applies its implicit +1 increment, so the
				// scope resets to N-1 (a plain <ol> resets to 0 and its
				// first item shows 1). Mirrors Blink ListItemOrdinal's
				// start handling @ 4883d11f.
				style.Set("counter-reset", "list-item "+strconv.Itoa(n-1))
			}
		} else {
			// Plain <ol> without reversed or start: UA default counter-reset: list-item 0.
			// This establishes the initial scope for list-item counters.
			style.Set("counter-reset", "list-item 0")
		}
	case "ul", "menu":
		// <ul> and <menu> also get UA counter-reset: list-item 0 to establish scope.
		// They participate in the same list-item counter namespace as <ol>.
		style.Set("counter-reset", "list-item 0")
	case "li":
		if val, ok := node.GetAttribute("value"); ok {
			if _, err := strconv.Atoi(val); err == nil {
				style.Set("counter-set", "list-item "+val)
			}
		}
	}

	// <img> border attribute
	if node.TagName == "img" {
		if val, ok := node.GetAttribute("border"); ok {
			style.Set("border-width", pxValue(val))
			style.Set("border-style", "solid")
		}
	}

	// SVG presentation attributes per SVG 1.1 §6.4 / SVG 2 §6.4. For
	// every SVG element these attribute spellings are equivalent to
	// the matching CSS property — they participate in the cascade as
	// non-specific author-level declarations (specificity 0), which
	// is exactly the slot applyPresentationalAttributes fills: it
	// runs before any stylesheet rule, so a later CSS rule with any
	// non-zero specificity wins.
	//
	// Mirrors Blink's per-element CollectPresentationAttribute
	// implementations in core/svg/svg_*_element.cc — every shape /
	// container / text element opts every paint and stroke property
	// in. Reading them here for all element types is a small
	// over-trigger (non-SVG elements never reach an SVG painter), but
	// it keeps the wiring in one place and matches the way Blink
	// treats these attributes as plain CSS property maps once
	// CollectPresentationAttribute has fired.
	applySVGPresentationalAttributes(node, style)
}

// applySVGPresentationalAttributes maps SVG presentation attributes
// to their CSS-property equivalents. Per SVG 1.1 §6.4, these have
// specificity 0 — so they apply only when no stylesheet rule sets
// the same property. The function is called from
// applyPresentationalAttributes before stylesheet matching, so the
// cascade's normal "later origin wins" rule handles the precedence
// correctly.
func applySVGPresentationalAttributes(node *html.Node, style *Style) {
	// Map of attribute name → CSS property name. SVG attribute names
	// are camelCase / lowercase per the HTML tokenizer; we match
	// against the lowercased forms only since HTML tokenizes them
	// that way. Mirrors the property list from
	// core/svg/svg_animated_paint_properties.cc + the per-element
	// CollectPresentationAttribute calls.
	svgPresentationAttrs := []string{
		"fill",
		"fill-opacity",
		"fill-rule",
		"stroke",
		"stroke-opacity",
		"stroke-width",
		"stroke-linecap",
		"stroke-linejoin",
		"stroke-miterlimit",
		"stroke-dasharray",
		"stroke-dashoffset",
		"opacity",
		"color",
		// CSS Inherited-property attributes carried as SVG presentation
		// attributes per SVG 1.1 §6.4 / SVG 2 §11.7. `visibility` on a
		// shape/container/text controls whether the element renders; the
		// cascade must surface it so the paint walk sees the right
		// computed value. Without `visibility`, an SVG
		// `<text visibility="hidden">` keeps its default `visible` style
		// and the HTML text fragment still paints over the filter result
		// (svg-visibility-hidden-element-with-filter-003).
		"visibility",
		"clip-rule",
		"clip-path",
		"shape-rendering",
		"vector-effect",
		"mask",
		"mask-type",
		"stop-color",
		"stop-opacity",
		// Phase 7: filter on SVG shapes / containers + flood-color /
		// flood-opacity / color-interpolation-filters on the filter
		// primitive `<feFlood>` (and equivalents). These are SVG
		// presentation attributes per SVG Filter Effects 1 §6.4.
		"filter",
		"flood-color",
		"flood-opacity",
		"color-interpolation-filters",
	}
	// SVGTextContentElement::CollectStyleForPresentationAttribute
	// (core/svg/svg_text_content_element.cc:276-303 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): xml:space sets the
	// longhands of `white-space: pre` or `nowrap`.
	if space, ok := node.GetAttribute("xml:space"); ok && node.IsSVGElement() &&
		(node.TagName == "text" || node.TagName == "tspan" || node.TagName == "textpath") {
		collapse := WhiteSpaceCollapseCollapse
		if space == "preserve" {
			collapse = WhiteSpaceCollapsePreserve
		}
		if _, exists := style.Get("white-space-collapse"); !exists {
			style.Set("white-space-collapse", string(collapse))
		}
		if _, exists := style.Get("text-wrap-mode"); !exists {
			style.Set("text-wrap-mode", string(TextWrapModeNowrap))
		}
	}
	for _, attr := range svgPresentationAttrs {
		if val, ok := node.GetAttribute(attr); ok {
			// The value is parsed as a declaration's is, so a keyword
			// property drops one outside its keywords
			// (AddPropertyToPresentationAttributeStyle,
			// core/svg/svg_element.cc:547-592 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			if keywordPropertyValues[attr] != nil {
				if val, ok = validateDeclaredLonghand(attr, val); !ok {
					continue
				}
			}
			// Only set if no value yet — preserves the user-agent
			// stylesheet default in cases where both UA and the
			// attribute would otherwise tie. Author CSS later in
			// the cascade overrides this freely.
			if _, exists := style.Get(attr); !exists {
				style.Set(attr, val)
			}
		}
	}

	// The font presentation attributes of an SVG element, text-anchor,
	// direction, unicode-bidi, writing-mode and display
	// (CssPropertyIdForSVGAttributeName, core/svg/svg_element.cc:318-393 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink reads every
	// presentation attribute on an SVG element only; the list above does
	// not yet. Most of these properties are inherited, so an HTML ancestor's
	// attribute would reach the SVG text below it. They are parsed in SVG
	// attribute mode, where a bare number is a length in user units
	// (AddPropertyToPresentationAttributeStyle's kSVGAttributeMode), so a
	// numeric font-size is px. font-variant, a shorthand, is not mapped yet.
	if node.NamespaceURI() == html.SVGNamespaceURI {
		for _, attr := range []string{
			"font-family", "font-size", "font-stretch", "font-style", "font-weight", "text-anchor",
			"direction", "unicode-bidi", "writing-mode",
		} {
			val, ok := node.GetAttribute(attr)
			if !ok {
				continue
			}
			if attr == "font-size" {
				if _, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
					if val, ok = svgLengthAttrToCSS(val, false); !ok {
						continue
					}
				}
			}
			if val, ok = validateDeclaredLonghand(attr, val); !ok {
				continue
			}
			if _, exists := style.Get(attr); !exists {
				style.Set(attr, val)
			}
		}
		// display is one too, but the user agent's value or the initial one is
		// set already, and the attribute comes before both.
		if val, ok := node.GetAttribute("display"); ok && IsValidDisplayValue(val) {
			style.Set("display", val)
		}
	}

	// SVG geometry presentation attributes. width/height on an <svg> map to
	// the CSS width/height used values (Blink
	// SVGSVGElement::CollectStyleForPresentationAttribute) so the replaced-box
	// sizing in ComputeReplacedSize sees them as explicit CSS lengths. This is
	// what makes height="0" produce a 0-height box: routing it through the
	// natural-size path instead would be lost, because louis14's inline-svg
	// NaturalSizingInfo treats a 0 width/height as no natural size and falls
	// back to the CSS 2.1 §10.3.2 300x150 default.
	// Unlike the paint attributes above these are meaningful ONLY on <svg> —
	// width/height on <img>/<td>/<div> carry legacy HTML semantics that are not
	// CSS lengths — so gate on the tag.
	//
	// An <image>'s x, y, width and height map to the CSS x, y, width and
	// height properties (SVGImageElement binds its x_/y_/width_/height_
	// SVGAnimatedLengths to CSSPropertyID::kX/kY/kWidth/kHeight,
	// svg_image_element.cc:41-64 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
	// which LayoutSVGImage::UpdateBoundingBox reads; x and y may be negative.
	// A <rect> binds the same four (svg_rect_element.cc:32-56), which
	// LayoutSVGRect::UpdateShapeFromElement reads (layout_svg_rect.cc:70-95),
	// and so does a <foreignObject> (svg_foreign_object_element.cc:33-60),
	// which LayoutSVGForeignObject::UpdateSVGLayout reads.
	// A <rect>'s rx / ry map too in Blink, but louis14 has no rx / ry
	// properties and reads them from the attributes. All are SVG elements:
	// an HTML-namespace <image> or <rect> keeps its attributes.
	var geometryAttrs []string
	switch {
	case node.NamespaceURI() != html.SVGNamespaceURI:
	case node.TagName == "svg":
		geometryAttrs = []string{"width", "height"}
	case node.TagName == "image", node.TagName == "rect", node.TagName == "foreignobject":
		geometryAttrs = []string{"x", "y", "width", "height"}
	case node.TagName == "use":
		// Its width and height are no properties (SVGUseElement::
		// CollectExtraStyleForPresentationAttribute, core/svg/
		// svg_use_element.cc:696-702 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		geometryAttrs = []string{"x", "y"}
	}
	for _, attr := range geometryAttrs {
		val, ok := node.GetAttribute(attr)
		if !ok {
			continue
		}
		cssLen, ok := svgLengthAttrToCSS(val, attr == "x" || attr == "y")
		if !ok {
			continue
		}
		if _, exists := style.Get(attr); !exists {
			style.Set(attr, cssLen)
		}
	}

	// svg.css's `svg:root { width: 100%; height: 100% }` (core/css/svg.css:
	// 56-59 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the document
	// element of an SVG document fills the view. A UA rule, it loses to the
	// width and height attributes above and to any author declaration, so
	// it fills in what neither set.
	if node.TagName == "svg" && node.NamespaceURI() == html.SVGNamespaceURI && isRootElement(node) {
		for _, prop := range []string{"width", "height"} {
			if _, exists := style.Get(prop); !exists {
				style.Set(prop, "100%")
			}
		}
	}
}

// parentTable is HTMLTablePartElement::FindParentTable
// (core/html/html_table_part_element.cc:102-107 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): n's nearest <table> ancestor,
// or nil.
func parentTable(n *html.Node) *html.Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.TagName == "table" {
			return p
		}
	}
	return nil
}

// tableCellPadding is HTMLTableElement's padding_: 1 without a cellpadding
// attribute or with an empty one, else its value parsed loosely as an int,
// 0 when it does not parse (past a signed 32-bit int too) or is negative,
// at most 65535 (html_table_element.cc:64, :457-464 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func tableCellPadding(table *html.Node) uint32 {
	v, ok := table.GetAttribute("cellpadding")
	if !ok || v == "" {
		return 1
	}
	padding, _ := html.ParseHTMLNonNegativeInteger(v)
	if padding > math.MaxInt32 {
		return 0
	}
	return min(padding, math.MaxUint16)
}

// tableRules is HTMLTableElement's rules_attr_ (html_table_element.cc:
// 444-455): table's rules attribute, lower-cased, when it is one of none,
// groups, rows, cols or all.
func tableRules(table *html.Node) (string, bool) {
	v, ok := table.GetAttribute("rules")
	if !ok {
		return "", false
	}
	switch v = asciiToLower(strings.TrimSpace(v)); v {
	case "none", "groups", "rows", "cols", "all":
		return v, true
	}
	return "", false
}

// physicalSides are the four physical box sides, in border-shorthand
// order; rowRuleSides and columnRuleSides are the sides a row and a column
// rule are drawn on.
var (
	physicalSides   = []string{"top", "right", "bottom", "left"}
	rowRuleSides    = []string{"top", "bottom"}
	columnRuleSides = []string{"left", "right"}
)

// hasTableFrame is HTMLTableElement's frame_attr_: a frame attribute that
// GetBordersFromFrameAttributeValue accepts (html_table_element.cc:
// 282-311).
func hasTableFrame(table *html.Node) bool {
	v, ok := table.GetAttribute("frame")
	if !ok {
		return false
	}
	switch asciiToLower(strings.TrimSpace(v)) {
	case "above", "below", "hsides", "vsides", "lhs", "rhs", "box", "border", "void":
		return true
	}
	return false
}

// applyTableRulesStyle applies the presentational hints of a <table
// rules> (core/html/html_table_element.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//   - the table collapses its borders (:373-379) and, with no border or
//     frame attribute, hides its own border so it wins border-conflict
//     resolution (AdditionalPresentationAttributeStyle, :488-501);
//   - rules=groups gives each thead / tbody / tfoot thin solid top and
//     bottom borders and each colgroup thin solid left and right ones
//     (AdditionalGroupStyle, :612-643, through the section and colgroup
//     AdditionalPresentationAttributeStyle);
//   - rows, cols and all give each cell borders that take their colour
//     from the row (CreateSharedCellStyle, :536-595, by GetCellBorders,
//     :515-534).
func applyTableRulesStyle(node *html.Node, style *Style) {
	switch node.TagName {
	case "table", "thead", "tbody", "tfoot", "colgroup", "td", "th":
	default:
		return
	}
	// A border-width keyword is stored as its px value, as declared ones
	// are (borderWidthKeyword).
	thin, _ := borderWidthKeyword("thin")
	setSides := func(sides []string, width, borderStyle string) {
		for _, side := range sides {
			style.Set("border-"+side+"-width", width)
			style.Set("border-"+side+"-style", borderStyle)
		}
	}
	if node.TagName == "table" {
		if _, ok := tableRules(node); ok {
			style.Set("border-collapse", "collapse")
			_, bordered := node.GetAttribute("border")
			if !bordered && !hasTableFrame(node) {
				for _, side := range physicalSides {
					style.Set("border-"+side+"-style", "hidden")
				}
			}
		}
		return
	}
	table := parentTable(node)
	if table == nil {
		return
	}
	rules, ok := tableRules(table)
	if !ok {
		return
	}
	switch node.TagName {
	case "thead", "tbody", "tfoot":
		if rules == "groups" {
			setSides(rowRuleSides, thin, "solid")
		}
	case "colgroup":
		if rules == "groups" {
			setSides(columnRuleSides, thin, "solid")
		}
	case "td", "th":
		switch rules {
		case "rows":
			setSides(rowRuleSides, thin, "solid")
		case "cols":
			setSides(columnRuleSides, thin, "solid")
		case "all":
			setSides(physicalSides, "1px", "solid")
		default:
			return
		}
		for _, side := range physicalSides {
			style.Set("border-"+side+"-color", "inherit")
		}
	}
}

// svgLengthAttrToCSS converts an SVG geometry presentation-attribute value
// (width/height; x/y with negativeOK) to a CSS length string: an SVG <length> or <percentage>, a bare number being
// a user unit, equivalent to CSS px (so "0" -> "0px", "120" -> "120px",
// "100%" -> "100%"). Mirrors SVGSVGElement::CollectStyleForPresentationAttribute
// mapping the attribute's SVGLength to the CSS width/height
// (svg_svg_element.cc:189-205 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Negative
// values (unless negativeOK), non-finite or non-numeric ones are rejected (a negative or infinite
// width/height is an SVG error → the box falls back to its default sizing).
// strconv.ParseFloat accepts "Inf"/"Infinity" and "NaN", so explicit
// math.IsInf / math.IsNaN guards keep them from becoming "+Infpx" / "NaNpx".
func svgLengthAttrToCSS(val string, negativeOK bool) (string, bool) {
	s := strings.TrimSpace(val)
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		if (n < 0 && !negativeOK) || math.IsInf(n, 0) || math.IsNaN(n) {
			return "", false
		}
		return strconv.FormatFloat(n, 'f', -1, 64) + "px", true
	}
	lower := strings.ToLower(s)
	if (strings.HasPrefix(s, "-") && !negativeOK) || strings.Contains(lower, "inf") || strings.Contains(lower, "nan") {
		return "", false
	}
	if v, ok := validateCSSLength(s); ok {
		return v, true
	}
	return validateCSSPercentage(s)
}

// fontSizeFromHTMLSize converts HTML <font size="N"> to CSS font-size.
func fontSizeFromHTMLSize(size string) string {
	switch size {
	case "1":
		return "x-small"
	case "2":
		return "small"
	case "3":
		return "medium"
	case "4":
		return "large"
	case "5":
		return "x-large"
	case "6":
		return "xx-large"
	case "7":
		return "xxx-large"
	}
	return ""
}

// absolutizeLineHeight rewrites style's line-height to its computed length in
// px, resolving lh against parent's line-height (1.2em fallback with no
// parent) and ex / ch / ic / cap against the element's own font metrics, which
// Style.UpdateFont filled just before (Blink CSSToLengthConversionData::
// FontSizes::Ex / Ch / Ic / Cap, core/css/css_to_length_conversion_data.cc
// :95/117/139/169 @ 5992657f556bcd9d207a4aca187488462f027cab; unmeasured
// metrics take the unit fallbacks). It leaves alone the values that compute
// to themselves: `normal`, a bare number (or a unitless calc()) and plain px.
// A declared value is kept beside the computed one (ResolveFirstLineFont).
func absolutizeLineHeight(s *Style, parent *Style) {
	val, ok := s.Get("line-height")
	if !ok {
		return
	}
	v := strings.TrimSpace(val)
	if v == "" || strings.EqualFold(v, "normal") {
		return
	}
	if _, err := strconv.ParseFloat(v, 64); err == nil {
		return
	}
	units := dimensionUnits(v)
	parentLh := 0.0
	for _, unit := range units {
		if unit == "lh" && parent != nil && parentLh == 0 {
			parentLh = parent.GetLineHeight()
		}
	}
	if isUnitlessMath(v) { // a number
		return
	}
	isMath := IsMathFunction(v)
	if !isMath && len(units) == 1 && units[0] == "px" {
		return
	}
	if px, ok := computedLineHeightPx(s, v, isMath, parentLh); ok {
		computed := fmt.Sprintf("%.6gpx", px)
		s.keepDeclaredLength("line-height", declaredLength{val, computed})
		s.Set("line-height", computed)
	}
}

// computedLineHeightPx resolves a length / percentage / calc() line-height to
// px, with lh taken as parentLh.
func computedLineHeightPx(s *Style, v string, isMath bool, parentLh float64) (float64, bool) {
	ctx := s.cssToLengthConversionData()
	ctx.lhSize = parentLh
	if isMath {
		ctx.percentBase = ctx.fontSize
		return EvalMathFunction(v, ctx)
	}
	if pct, ok := ParsePercentage(v); ok {
		return pct / 100.0 * ctx.fontSize, true
	}
	return parseLengthFullWithCh(v, ctx)
}

// fontSizeConversionData returns the context s's font-size resolves against:
// the parent's font for em / ex / ch / ic / cap and percentages, the parent's
// line-height for lh, the parent's root font-size for rem, and s's viewport.
// With no parent (the root element) the parent is the initial style, whose
// font s's font selector builds, and there is no root, so the root's own rem
// is the initial size — StyleResolver sets InitialStyleForElement() as the
// parent style when there is none (core/css/resolver/style_resolver.cc:
// 1995-2000 @ 5992657f556bcd9d207a4aca187488462f027cab). Mirrors
// StyleResolverState::FontSizeConversionData →
// UnzoomedLengthConversionData(ParentStyle()->GetFontSizeStyle())
// (core/css/resolver/style_resolver_state.cc:264-266, :242-262) and the root
// case of FontSizes (core/css/css_to_length_conversion_data.cc:84-93, with
// root_element_style_ null for documentElement,
// core/css/resolver/element_resolve_context.cc:109-113), all @
// 5992657f556bcd9d207a4aca187488462f027cab.
func fontSizeConversionData(s, parent *Style) calcContext {
	if parent == nil {
		parent = initialStyleForElement(s.fontSelector)
	}
	ctx := parent.cssToLengthConversionData()
	ctx.lhSize = parent.GetLineHeight()
	ctx.percentBase = ctx.fontSize
	ctx.viewportWidth, ctx.viewportHeight = s.ViewportWidth, s.ViewportHeight
	// The writing mode is the element's own (StyleBuilder().GetWritingMode(),
	// style_resolver_state.cc:235 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
	// which it inherits when it declares none: inheritance runs after
	// font-size is computed.
	if _, declared := s.Get("writing-mode"); declared {
		ctx.verticalWritingMode = IsVerticalWritingMode(s)
	}
	return ctx
}

// convertFontSize computes s's font-size to px, the specified size of
// Blink's FontDescription, against parent (nil for the root element: the
// initial style), and records the root font-size s's own rem lengths use: its
// own size for the root, else the parent's. s's font-family must be final,
// inherited or declared: the size follows whether it is the generic monospace.
//
// The size is the declared value's (convertFontSizeValue), or the parent's
// with its keyword when s declares none, and then
// FontBuilder::UpdateSpecifiedSize's of it (updateSpecifiedSize), as
// FontBuilder::CreateFont runs it once the family is known
// (core/css/resolver/font_builder.cc:657-685 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :656-684 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A declared value that
// convertFontSizeValue gives no size for sets none, so the parent's stays:
// FontBuilder::SetSize returns before it writes a negative size (:273-290,
// :272-289), and a value that is no font-size never reaches the builder,
// because Blink's parser drops the declaration (ConsumeFontSize,
// core/css/properties/css_parsing_utils.cc:6179-6194 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :6217-6232 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14's parser keeps it, so,
// unlike Blink, a declaration it beat in the cascade is lost: the parent's
// size stays. A font-size louis14 cannot compute yet (such as one with a
// function of unportedMathFunctions or an if()) is the parent's size too,
// which is louis14's gap, not Blink's behaviour.
//
// A declared value is kept beside the size it computed to, for a first line to
// compute again (ResolveFirstLineFont).
//
// It runs again at the font step (applyFontAndLineHeight), where a late
// font-size or font-family write takes effect, so it keeps the size it
// converted beside the text it wrote (Style.fontSize) and computes from that
// until font-size is written again: the result is the same however often it
// runs.
func convertFontSize(s, parent *Style) {
	parentSize, parentIsMonospace, parentText := initialFontDescriptionSize, false, ""
	if parent != nil {
		parentSize, parentIsMonospace = parent.getSize(), parent.IsMonospaceFamily()
		parentText, _ = parent.Get("font-size")
	}
	var size fontDescriptionSize
	isSet := false
	text, declared := s.Get("font-size")
	own := text // the declared value the size is computed from
	switch {
	// An `inherit` that is not resolved yet (the animations' underlying
	// style) is the parent's size too.
	case !declared || isInheritKeyword(text):
	case text == s.fontSize.source:
		size, isSet, own = s.fontSize.size, true, s.lengthForFont("font-size", text)
	default:
		size, isSet = convertFontSizeValue(s, parent, text, parentSize)
	}
	if !isSet {
		size, text = parentSize, parentText
	}
	specified := updateSpecifiedSize(size, s.IsMonospaceFamily(), parentIsMonospace)
	// A px literal that is the specified size already stays as written.
	if px, ok := ParseLength(text); !ok || !isPxLiteral(text) || px != specified {
		text = fmt.Sprintf("%.6gpx", specified)
	}
	s.setComputedFontSize(size, text)
	if declared {
		s.keepDeclaredLength("font-size", declaredLength{own, text})
	}
	if parent == nil {
		s.remFontSize = optionalFloat{value: s.GetFontSize(), ok: true}
	} else {
		// The root's font goes down with its size: an animation reads
		// rex / rch / ric / rcap before the font step.
		s.remFontSize, s.rootFont = parent.remFontSize, parent.rootFont
	}
}

// computeMathLengthTerms rewrites each non-percentage <dimension> term of the
// math function v to px against style, leaving percentages, numbers and
// operators in place — calc(10% + 2em) at a 10px font becomes
// calc(10% + 20px), as Blink's ConvertToLength resolves a mixed math
// expression's lengths through CssToLengthConversionData and keeps the
// percentage (CSSMathExpressionNode, applied by TextIndent::ApplyValue,
// core/css/properties/longhands/longhands_custom.cc:10267-10292 @
// 5992657f556bcd9d207a4aca187488462f027cab). Anything else (a bare
// percentage) is returned unchanged.
func computeMathLengthTerms(style *Style, v string) string {
	if !IsMathFunction(v) {
		return v
	}
	return absolutizeLengths(style, v, func(string) bool { return true })
}

// absolutizeLengths returns value with the lengths in it that have a unit
// which include accepts, also those in a function, computed to px against
// style.
func absolutizeLengths(style *Style, value string, include func(unit string) bool) string {
	var absolute strings.Builder
	written := 0
	tokenizer := NewCSSTokenizer(value)
	for token := tokenizer.TokenizeSingle(); !token.IsEOF(); token = tokenizer.TokenizeSingle() {
		if token.GetType() != DimensionToken || !include(asciiToLower(token.Value())) {
			continue
		}
		if px, ok := style.GetLengthForVal(tokenizer.input[token.start:token.end]); ok {
			absolute.WriteString(tokenizer.input[written:token.start])
			absolute.WriteString(formatPx(px))
			written = token.end
		}
	}
	return absolute.String() + tokenizer.input[written:]
}

// isUnitlessMath reports whether v is a math function with no <dimension> or
// <percentage> term — a <number>, e.g. calc(2*4).
func isUnitlessMath(v string) bool {
	return IsMathFunction(v) && len(dimensionUnits(v)) == 0
}

// dimensionUnits returns the unit (or "%") of each <dimension> /
// <percentage> token in a CSS value, e.g. ["em", "px"] for
// "calc(1em + 10PX)", lower-cased since unit names match
// case-insensitively. Function names are not dimensions.
func dimensionUnits(val string) []string {
	var units []string
	for _, tok := range tokenizeCalc(val) {
		num := strings.TrimPrefix(tok, "-")
		if unit := strings.TrimLeft(num, "0123456789."); unit != "" && len(unit) < len(num) {
			units = append(units, asciiToLower(unit))
		}
	}
	return units
}

// applyFocusVisibleUserAgentStyles applies html.css's :focus-visible rules
// (core/html/resources/html.css:1584-1586 and :1613-1640 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) to a focus-visible element:
// `outline: auto 1px -webkit-focus-ring-color`, none for html, body, embed,
// iframe and object, 2px offset for checkboxes and radios (the form
// controls' 0 offset is the initial value). Types compare case-insensitively,
// as the rules' [type="..." i] selectors do.
func applyFocusVisibleUserAgentStyles(node *html.Node, style *Style) {
	switch node.TagName {
	case "html", "body", "embed", "iframe", "object":
		return // outline: none, the initial value
	}
	style.Set("outline-style", "auto")
	style.Set("outline-width", "1px")
	style.Set("outline-color", "-webkit-focus-ring-color")
	if node.TagName == "input" {
		if t := html.InputTypeName(node); t == "checkbox" || t == "radio" {
			style.Set("outline-offset", "2px")
		}
	}
}

// unicodeBidiForDirAuto is the unicode-bidi the dir=auto hint gives node:
// plaintext for an input of type search, tel, url or email, else isolate
// (UnicodeBidiAttributeForDirAuto, core/html/html_element.cc:295-315 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func unicodeBidiForDirAuto(node *html.Node) string {
	if node.TagName == "input" {
		switch html.InputTypeName(node) {
		case "search", "tel", "url", "email":
			return "plaintext"
		}
	}
	return "isolate"
}

// applyHiddenPresentationalHint maps the hidden attribute of an HTML element:
// display: none, or content-visibility: hidden for until-found
// (HTMLElement::CollectStyleForPresentationAttribute,
// core/html/html_element.cc:419-428 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A hidden <embed> keeps its box,
// at no size (HTMLEmbedElement's override, core/html/html_embed_element.cc:
// 81-93 @ same SHA). It reports whether node has the attribute. `revert`
// passes over the hint, so it is applied after the snapshot `revert` goes to.
func applyHiddenPresentationalHint(node *html.Node, style *Style) bool {
	if !node.IsHTMLElement() {
		return false
	}
	value, ok := node.GetAttribute("hidden")
	if !ok {
		return false
	}
	switch {
	case node.TagName == "embed":
		style.Set("width", "0px")
		style.Set("height", "0px")
	case asciiToLower(value) == html.HiddenUntilFound:
		style.Set("content-visibility", "hidden")
	default:
		style.Set("display", "none")
	}
	return true
}

// applyLanguagePresentationalHint maps the language attributes of an HTML or
// SVG element to -webkit-locale: xml:lang, else lang, "" being no language
// (HTMLElement::CollectStyleForPresentationAttribute,
// core/html/html_element.cc:446-451; SVGElement's, core/svg/svg_element.cc:
// 596-602; Element::MapLanguageAttributeToLocale, core/dom/element.cc:12549;
// all @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An attribute named
// xml:lang is taken for the namespaced one, which the HTML parser gives only
// to foreign elements.
func applyLanguagePresentationalHint(node *html.Node, style *Style) {
	switch node.NamespaceURI() {
	case html.XHTMLNamespaceURI, html.SVGNamespaceURI:
	default:
		return
	}
	language, ok := node.GetAttribute("xml:lang")
	if !ok {
		if language, ok = node.GetAttribute("lang"); !ok {
			return
		}
	}
	if language == "" {
		style.Set("-webkit-locale", "auto")
	} else {
		style.Set("-webkit-locale", serializeString(language))
	}
}

// applyDirPresentationalHint maps the dir attribute as a presentational
// hint. On an HTML element (HTMLElement::CollectStyleForPresentationAttribute,
// core/html/html_element.cc:424-445 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): ltr|rtl set direction (their
// isolate comes from the UA rules, applyUABidiRendering); an invalid value
// sets direction ltr on <body> only; auto sets unicode-bidi
// (UnicodeBidiAttributeForDirAuto, :295-315) except where the UA rules do
// (uaSetsDirAutoBidi). On a MathML element only ltr|rtl set direction
// (MathMLElement::CollectStyleForPresentationAttribute, core/mathml/
// mathml_element.cc:35-38, 87-91 @ a9f50e52); other namespaces map nothing.
// As a presentational hint, author CSS overrides it.
//
// An HTML element in the auto state (hasDirectionAuto: dir="auto", or a
// <bdi> with no valid dir, whether or not it has the attribute) also gets
// its directionality as direction: the first strong character among the
// descendants (L → ltr; R or AL → rtl), else ltr (elementDirectionality,
// matcher.go; StyleResolver::MatchPresentationalHints,
// core/css/resolver/style_resolver.cc:1255-1263 @ a9f50e52).
func applyDirPresentationalHint(node *html.Node, dir dirAttribute, style *Style) {
	if node.Type != html.ElementNode {
		return
	}
	switch node.NamespaceURI() {
	case html.XHTMLNamespaceURI:
		switch {
		case dir.value == "ltr" || dir.value == "rtl":
			style.Set("direction", dir.value)
		case hasDirectionAuto(node, dir.value):
			style.Set("direction", string(textButtonOrElementDirectionality(node)))
			if dir.value == "auto" && !uaSetsDirAutoBidi(node.TagName) {
				style.Set("unicode-bidi", unicodeBidiForDirAuto(node))
			}
		case dir.present && node.TagName == "body":
			style.Set("direction", "ltr")
		}
	case html.MathMLNamespaceURI:
		if dir.value == "ltr" || dir.value == "rtl" {
			style.Set("direction", dir.value)
		}
	}
}
