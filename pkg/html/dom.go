package html

import (
	"fmt"
	"image"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode/utf16"

	"louis14/pkg/cc/input"
	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
)

type Node struct {
	Type NodeType
	// TagName is the element's type identity, which every check for a
	// built-in element compares, as Blink's Element::HasTagName compares a
	// qualified name (core/dom/element.h:689 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :729 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). For an element of the XHTML,
	// SVG or MathML namespace it is the local name. For one of any other
	// namespace, the null one included, it is "{namespace}local", which no
	// built-in name equals. SetNamespaceURI, the one writer of the namespace,
	// keeps this form; read the name itself with LocalName.
	TagName    string
	Attributes map[string]string
	Text       string
	RawText    string // Original text with whitespace preserved (for pre-wrap contexts)
	Children   []*Node
	Parent     *Node // Phase 2: Support proper tree structure

	// NestedDocument is the content document of an <iframe> / <object>
	// (HTMLFrameOwnerElement's content frame, exposed as contentDocument /
	// contentWindow). Loaded once and re-used across layout passes; see
	// pkg/layout openFrameOwnerURL.
	NestedDocument *Document

	// CanvasBitmap is a <canvas>'s output bitmap, CanvasSize() pixels of
	// non-premultiplied RGBA; nil while the canvas is clear (transparent
	// black). The analog of HTMLCanvasElement's CanvasResourceProvider
	// (core/html/canvas/html_canvas_element.cc @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	CanvasBitmap *image.NRGBA

	// LinkStyle is the sheet a <link rel=stylesheet> loaded, or nil (not a
	// stylesheet link, or the fetch failed). Mirrors HTMLLinkElement::
	// GetLinkStyle() (core/html/html_link_element.cc:310 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); Document.
	// UpdateActiveStyleSheets collects it in tree order.
	LinkStyle *StylesheetSource

	// styleSheetBase is the base URL a <style>'s sheet was made with, kept
	// once the document's has changed. See base_element.go.
	styleSheetBase *string

	// IsFocused is true when this element is the document's currently focused
	// element. Mirrors Blink's per-Element focus bit, maintained by the focus
	// pathway (Document::SetFocusedElement). Consulted by the CSS matcher for
	// :focus and :focus-within. In louis14 it is set by the JS
	// Element.focus() binding in pkg/js/dom.go and cleared on the previously
	// focused element.
	IsFocused bool

	// IsPopoverOpen is whether the element is a popover that is showing: what
	// :popover-open matches (HTMLElement::popoverOpen,
	// core/html/html_element.cc:1383-1387 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). The Popover API sets it
	// (pkg/js/html_element_popover.go).
	IsPopoverOpen bool

	// FocusVisibleSuppressed is true while this element holds focus from
	// focus({focusVisible: false}), which forces :focus-visible off. Stands in
	// for Blink's Document::GetFocusOptions as
	// SelectorChecker::MatchesFocusVisiblePseudoClass reads it
	// (core/css/selector_checker.cc:3846-3852 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Cleared when focus moves.
	FocusVisibleSuppressed bool

	// HasFocusWithin is true when this element OR any of its descendants has
	// IsFocused set. Mirrors Blink's per-Element HasFocusWithin() bit
	// (Element::HasFocusWithin), updated by SetFocusedElement walking up from
	// the new focused element and walking up from the old one to clear. Lets
	// :focus-within evaluate O(1) during selector matching.
	HasFocusWithin bool

	// ScrollOffset is the scroll offset a script requested for this element
	// through Element.scrollLeft / scrollTop, in CSSOM View scroll-offset
	// coordinates (0 is the initial position; leftward/upward overflow
	// scrolls through negative values). Mirrors the persistent
	// PaintLayerScrollableArea::scroll_offset_ (paint/
	// paint_layer_scrollable_area.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which outlives relayout.
	// The scroll bindings store the offset layout clamped the request to
	// when they can run layout (js.Engine.SetLayoutUpdater), the request
	// otherwise; layout clamps it again to the element's current scroll
	// range (pkg/layout PaintLayerScrollableArea.ClampScrollOffset) when
	// it applies the scroll translation, as Blink re-clamps after an
	// overflow change (ClampScrollOffsetAfterOverflowChange).
	ScrollOffset ScrollOffset

	// SnapContainerData is what a scroll of this element may snap to, and
	// what it is snapped to; nil if it is no scroll container with a
	// scroll-snap-type. Layout writes it, and clears it when the element is
	// one no more (Document.SnapContainers). Mirrors
	// PaintLayerScrollableAreaRareData::snap_container_data_ (core/paint/
	// paint_layer_scrollable_area.h @
	// feb46ee808abee961e9321277b70b55697d3f8ad), which outlives layout too.
	SnapContainerData *input.SnapContainerData

	// MarkerAnimatedStyle holds property values a Web Animation targeting
	// this element's ::marker pseudo-element (Element.animate with
	// {pseudoElement: '::marker'}) has sampled at the current time. Written
	// by the JS animate() binding in pkg/js/dom.go; consumed by the layout
	// tree builder's marker style resolution, which applies the values
	// through the ::marker allowed-property filter — the louis14 analog of
	// Blink adding CSSProperty::kValidForMarker to the cascade filter when
	// applying animation interpolations to a kPseudoIdMarker style
	// (StyleResolver::ApplyAnimatedStyle, style_resolver.cc:2626-2636 @
	// 43cee02dc59fdad798675a735737510ecf0c9064). Values are stored
	// UNFILTERED (Blink filters at style application, not at animation
	// creation); nil when no marker animation is active.
	MarkerAnimatedStyle map[string]string

	// LayoutDisposition is how an <img> appears in the layout: as its image
	// (primary content) or as its alt-text fallback content. Meaningful only
	// for img elements. Mirrors Blink's per-element
	// HTMLImageElement::layout_disposition_ (html_image_element.h:209-223 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520); the zero value is Blink's
	// initial kPrimaryContent. Set before the style cascade by the layout
	// engine's disposition pass (the ResetLayoutDisposition analog), because
	// the disposition drives both style adjustment and the layout object type.
	LayoutDisposition LayoutDisposition

	// checkedness, dirtyCheckedness and indeterminate are an <input>'s
	// HTMLInputElement::is_checked_, dirty_checkedness_ and
	// is_indeterminate_; checkedness means nothing until it is dirty. See
	// input_element.go.
	checkedness      bool
	dirtyCheckedness bool
	indeterminate    bool
	// parserForm is the form owner the parser gave an <input>, which need not
	// be an ancestor, and parserInputs, on a <form>, the inputs it was given
	// to. Removing one without the other, or setting the form attribute,
	// clears parserForm. A clone has neither.
	parserForm   *Node
	parserInputs []*Node

	// bestFit is the image an <img>'s source selection chose; nil until it
	// runs. See SetBestFitURLAndDPRFromImageCandidate.
	bestFit *bestFitImage

	// correspondingElement is the element an instance in a <use> element's
	// shadow tree was copied from; see CorrespondingElement.
	correspondingElement *Node

	// IsFallbackImage marks the broken-image icon <img> synthesized inside
	// an alt-text fallback tree; it shows the broken-image resource instead
	// of loading a source. Mirrors HTMLImageElement::is_fallback_image_
	// (SetIsFallbackImage, html_image_element.h:150, used by
	// AttachLayoutTree → LayoutImageResource::UseBrokenImage,
	// html_image_element.cc:546-551 @ d4ecdfed88f962439247c2ad36b8fe47805b1520).
	IsFallbackImage bool

	// namespaceURI is the element's namespace, read through NamespaceURI().
	// Unset means the XHTML namespace: the HTML parser's InsertHTMLElement
	// path, JS createElement and the synthetic html/head/body all create
	// HTML elements, so only the HTML parser's foreign-content path (<svg>,
	// <math> and their descendants), the XML parser and JS createElementNS
	// (SetNamespaceURI) set it, the null namespace as nullNamespace. Mirrors
	// Blink Element::tag_name_'s namespace (Element::namespaceURI,
	// core/dom/element.h:701 @ d4ecdfed88f962439247c2ad36b8fe47805b1520).
	namespaceURI string

	// prefix is the element's namespace prefix, "" when it has none; see
	// LocalName. Mirrors the prefix of Blink's Element::tag_name_
	// (core/dom/element.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	prefix string

	// xmlnsDeclarations is true on an element the XML parser made, whose
	// xmlns and xmlns:* attributes are namespace declarations. An HTML
	// element's are attributes in no namespace.
	xmlnsDeclarations bool

	// attributeNamespaces holds, by qualified name, the attribute namespaces
	// the XML parser and scripts recorded; see AttributeNamespace. Nil when
	// there are none.
	attributeNamespaces map[string]string

	// ElementAnimations is the element's running CSS animations, maintained
	// by style resolution in pkg/css; nil when the element has none. Mirrors
	// Blink Element::GetElementAnimations (core/dom/element.h:1711 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520). CloneNode does not copy it:
	// a clone has not been styled yet.
	ElementAnimations *ElementAnimations

	// HasDisplayedStyle is true when the element's latest document style
	// recalc left it displayed: its display is not none and no ancestor's
	// is. It stands in for Blink's previous computed style in
	// CSSAnimations::CalculateAnimationUpdate (old_style, read from
	// Element::GetComputedStyle at core/animation/css/css_animations.cc:1838
	// and tested for display != none at :1864-1866 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520); Blink keeps a computed
	// style only for elements that need a layout object
	// (Element::ShouldStoreComputedStyle, core/dom/element.cc:5508 @ the same
	// SHA). Maintained by style resolution in pkg/css; CloneNode does not
	// copy it.
	HasDisplayedStyle bool

	// ComputedStyle is the style the element's latest document style recalc
	// computed, kept while the element is displayed: the old style the next
	// recalc starts CSS transitions from. Mirrors Blink
	// Element::GetComputedStyle(), read as old_style by
	// CSSAnimations::CalculateTransitionUpdate
	// (core/animation/css/css_animations.cc:1737, :2954-2960 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Typed any to keep pkg/html
	// from importing pkg/css; the concrete type is *css.Style. Maintained by
	// style resolution in pkg/css; CloneNode does not copy it.
	ComputedStyle any

	// PopoverData is the state of an element that is a popover, nil until the
	// Popover API needs it. CloneNode does not copy it.
	PopoverData *PopoverData

	// topLayerDocument is the document whose top layer the element is in, nil
	// for one in none (IsInTopLayer). CloneNode does not copy it.
	topLayerDocument *Document

	// pseudoElements holds the element's pseudo-elements by pseudo id; see
	// GetPseudoElement.
	pseudoElements map[string]*Node

	// shadowRoot is, on an element, the shadow root attached to it
	// (ElementRareData's shadow root, read by Element::GetShadowRoot,
	// core/dom/element.h:1097 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and, on
	// a ShadowRootNode, the ShadowRoot the node is; nil on any other node.
	// Read it through GetShadowRoot and AsShadowRoot.
	shadowRoot *ShadowRoot
	// templateContent is, on a <template>, its contents; see
	// TemplateContent.
	templateContent *Node

	// templateHost is, on the contents of a <template>, that element
	// (TemplateContentDocumentFragment::Host,
	// core/dom/template_content_document_fragment.h:43 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	templateHost *Node

	// detachedFrom is, on the root of a tree that is in no document, the
	// document the tree belongs to; see NodeDocument.
	detachedFrom *Node

	// treeScope is the tree scope n is the root node of: set on
	// Document.Root and on a ShadowRootNode only. Every other node finds its
	// scope by climbing to its root (Node.TreeScope), where Blink caches
	// Node::tree_scope_ on each node (core/dom/node.h:1437 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	treeScope *TreeScope

	// flatTreeNodeData is the node's place in the flat tree as a slot's
	// assigned node, written by slot assignment; nil on a node that was
	// never assigned. Blink keeps it in NodeRareData
	// (Node::GetFlatTreeNodeData, core/dom/node.cc:1786-1791 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). CloneNode does not copy it.
	flatTreeNodeData *FlatTreeNodeData

	// slot holds, on a <slot> that slot assignment has visited, the
	// members of HTMLSlotElement; nil on any other node. Read it through
	// AssignedNodes and FlatTreeTraversalChildrenOf. CloneNode does not copy
	// it.
	slot *htmlSlotElement
}

// Namespace URIs an element can carry (HTML §2.1.3 "Namespaces"). Mirror
// Blink's html_names::xhtmlNamespaceURI, svg_names::kNamespaceURI and
// mathml_names::kNamespaceURI.
const (
	XHTMLNamespaceURI  = "http://www.w3.org/1999/xhtml"
	SVGNamespaceURI    = "http://www.w3.org/2000/svg"
	MathMLNamespaceURI = "http://www.w3.org/1998/Math/MathML"
)

// nullNamespace is what Node.namespaceURI holds for the null namespace,
// which unset, meaning XHTML, cannot stand for. No namespace name holds NUL.
const nullNamespace = "\x00"

// SetNamespaceURI sets the namespace an element is created in, "" for none,
// as Document::createElementNS builds the element's QualifiedName from its
// namespace argument (core/dom/document.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and gives TagName the form that
// goes with it.
func (n *Node) SetNamespaceURI(ns string) {
	local := n.LocalName()
	switch ns {
	case XHTMLNamespaceURI:
		ns = ""
	case "":
		ns = nullNamespace
	}
	n.namespaceURI = ns
	n.TagName = n.tagNameNamespace() + local
}

// tagNameNamespace is what TagName writes before the local name.
func (n *Node) tagNameNamespace() string {
	switch ns := n.NamespaceURI(); ns {
	case XHTMLNamespaceURI, SVGNamespaceURI, MathMLNamespaceURI:
		return ""
	default:
		return "{" + ns + "}"
	}
}

// LocalName is the element's name without its prefix or namespace: TagName
// less the namespace it may carry (Element::localName, core/dom/element.h:711
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :751 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (n *Node) LocalName() string {
	return strings.TrimPrefix(n.TagName, n.tagNameNamespace())
}

// AdjustedLocalName is n's local name as the parser created it, which XML
// serialization writes and a script reads: an SVG element's name has the case
// of the "adjust SVG tag name" table.
func (n *Node) AdjustedLocalName() string {
	if n.namespaceURI == SVGNamespaceURI {
		if name, ok := svgTagNameCase[n.TagName]; ok {
			return name
		}
	}
	return n.LocalName()
}

// NamespaceURI returns the element's namespace URI; XHTMLNamespaceURI when
// none was set and "" for the null namespace. Mirrors Blink
// Element::namespaceURI (core/dom/element.h:701 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
func (n *Node) NamespaceURI() string {
	switch n.namespaceURI {
	case "":
		return XHTMLNamespaceURI
	case nullNamespace:
		return ""
	}
	return n.namespaceURI
}

// SetPrefix sets the namespace prefix of an element being created.
func (n *Node) SetPrefix(prefix string) {
	n.prefix = prefix
}

// QualifiedName is the element's local name after its prefix and a colon,
// if it has one (Element::nodeName, core/dom/element.cc:4191 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :4275 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (n *Node) QualifiedName() string {
	return joinQualifiedName(n.prefix, n.LocalName())
}

// AdjustedQualifiedName is QualifiedName with AdjustedLocalName.
func (n *Node) AdjustedQualifiedName() string {
	return joinQualifiedName(n.prefix, n.AdjustedLocalName())
}

func joinQualifiedName(prefix, local string) string {
	if prefix == "" {
		return local
	}
	return prefix + ":" + local
}

// SplitQualifiedName splits "p:l" into the prefix p and the local name l. A
// name with no colon, or with nothing on one side of it, has no prefix.
func SplitQualifiedName(name string) (prefix, local string) {
	prefix, local, ok := strings.Cut(name, ":")
	if !ok || prefix == "" || local == "" {
		return "", name
	}
	return prefix, local
}

// HasValidNamespaceForElements reports whether createElementNS may make an
// element with this prefix and local name in namespace, "" for none: a prefix
// needs a namespace, and the reserved prefixes xml and xmlns and the XMLNS
// namespace go only with each other (Document::HasValidNamespaceForElements,
// core/dom/document.cc:1778 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1885
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func HasValidNamespaceForElements(prefix, local, namespace string) bool {
	switch {
	case prefix != "" && namespace == "":
		return false
	case prefix == "xml" && namespace != xmlNamespaceURI:
		return false
	case prefix == xmlnsAttribute || prefix == "" && local == xmlnsAttribute:
		return namespace == xmlnsNamespaceURI
	}
	return namespace != xmlnsNamespaceURI
}

// ScrollOffset is a scroll offset in CSSOM View coordinates: how far the
// scrolled contents have moved from their initial position, in CSS px.
// Mirrors Blink's ScrollOffset (core/scroll/scroll_types.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, a gfx::Vector2dF).
type ScrollOffset struct {
	X, Y float64
}

// Rounded returns o in whole pixels, half a pixel rounded up on either side of
// zero. Every offset a scrollable area stores is rounded so, as Chrome's
// default is with FractionalScrollOffsets off (ScrollableArea::
// ScrollOffsetChanged, core/scroll/scrollable_area.cc:612-623), and so are the
// ones script gives before they are snapped (SnapScrollOffsetToPhysicalPixels,
// core/scroll/scroll_types.h:215-218; louis14 has no device scale factor, so a
// physical pixel is a CSS pixel). Mirrors gfx::ToRoundedVector2d (ui/gfx/
// geometry/vector2d_conversions.cc:20-26, all @
// feb46ee808abee961e9321277b70b55697d3f8ad). NaN and the infinities pass
// through.
func (o ScrollOffset) Rounded() ScrollOffset {
	return ScrollOffset{X: math.Floor(o.X + 0.5), Y: math.Floor(o.Y + 0.5)}
}

// LayoutDisposition mirrors Blink's HTMLImageElement::LayoutDisposition
// (html_image_element.h:209-223 @ d4ecdfed88f962439247c2ad36b8fe47805b1520).
// kCollapsed and kImageReplacement are not ported: louis14 has no
// resource-error taxonomy (ResourceError::ShouldCollapseInitiator) and no
// image-replacement feature.
type LayoutDisposition uint8

const (
	// LayoutDispositionPrimaryContent: displayed as a (possibly still
	// loading) image — Blink kPrimaryContent.
	LayoutDispositionPrimaryContent LayoutDisposition = iota
	// LayoutDispositionFallbackContent: the image is broken; the element
	// shows a broken-image icon and its alt text — Blink kFallbackContent.
	LayoutDispositionFallbackContent
)

type NodeType int

const (
	ElementNode NodeType = iota
	TextNode
	// DocumentFragmentNode is a script-created DocumentFragment
	// (Document::createDocumentFragment, core/dom/document.cc:1571 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It never enters a
	// document tree: inserting it inserts its children instead
	// (CollectChildrenAndRemoveFromOldParent, core/dom/container_node.cc:
	// 168-184 @ the same SHA).
	DocumentFragmentNode
	// PseudoElementNode is a pseudo-element of its Parent, the originating
	// element; see Node.GetPseudoElement.
	PseudoElementNode
	// ShadowRootNode is a shadow root's node; see ShadowRoot. Blink's
	// ShadowRoot is a DocumentFragment made with kCreateShadowRoot
	// (core/dom/shadow_root.cc:104-114 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	ShadowRootNode
)

// StylesheetSource is one CSS source attached to a Document: either an
// inline `<style>` block (Href is empty) or an external `<link rel=
// stylesheet>` (Href is the link's href attribute, used to derive the
// per-sheet BaseDir at CSS parse time). Mirrors Blink's
// `CSSStyleSheet::ParserOwnerURL` model where each sheet carries the
// URL it was fetched from so url() refs inside resolve against the
// sheet's own base, not the owning document's
// (core/css/css_style_sheet.h @ chromium-main d4ecdfed8).
//
// The parser records a <link> sheet's base in BaseURL; a <style>'s is the
// document's when the sheet is made (CreationBaseURL).
type StylesheetSource struct {
	Text string
	Href string // empty for <style> blocks; the link's href for external sheets
	// Owner is the <style> or <link> element the sheet belongs to (Blink's
	// StyleSheet::ownerNode); nil for a source no element owns.
	Owner *Node
	// Media is the owner's media attribute (HTMLStyleElement::media(),
	// HTMLLinkElement::Media()), the media query list the sheet applies
	// under; empty when the owner has none.
	Media string
	// BaseURL is the base of a <link>'s sheet; nil for a <style>'s. See
	// CreationBaseURL.
	BaseURL *string
}

// FrameSource identifies the document a frame owner loads: its src / data
// URL, as the element keeps it, without the HTML spaces around it (Location:
// FrameURL, PlugInURL), and completed (URL). Both are url.AboutSrcdocURL for
// an <iframe> with a srcdoc attribute, and Srcdoc is its text, which may be
// empty. A document script navigated the frame to has no Location
// (layout.LayoutEngine.NavigateFrame). Blink keeps the location as HTMLFrameElementBase::url_
// (SetLocation, core/html/html_frame_element_base.cc:220-224 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :205-209 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and navigates when src or
// srcdoc is set (ParseAttribute, :107-133 @ feb46ee8, :90-116 @ a9f50e52).
// louis14's layout compares the current source against the loaded one
// instead.
type FrameSource struct {
	Location string
	URL      string
	Srcdoc   string
	// Container is the owner's document while Location completes there to
	// what was loaded, or did when it was last set: a <base> that changes
	// what it completes to loads nothing. It is nil once the attribute is
	// set to what completes to another URL, or, with no Location here, set at
	// all (layout.FrameOwnerAttributeSet). With no Location and no Container,
	// the next layout pass replaces the document, whatever the owner names
	// (layout.ReloadFrameOwnerURL).
	Container *Document
}

type Document struct {
	Root          *Node
	Stylesheets   []StylesheetSource // Derived from <style>/<link rel=stylesheet> in tree order by UpdateActiveStyleSheets
	Scripts       []string           // JavaScript from <script> tags
	ViewportWidth int                // From <meta name="viewport" content="width=...">
	MIMEType      string             // The type the document was parsed as, in lower case; "" = not known
	// IsXML says the XML rules built the document, by its MIME type or,
	// without one, its <?xml prolog (Document::IsXMLDocument,
	// core/dom/document.h:628 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
	// :656 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	IsXML bool
	// compatibilityMode is what the document's doctype, or its absence,
	// asks for: read it with GetCompatibilityMode.
	compatibilityMode CompatibilityMode

	// BaseDir is the document's base directory for resolving relative
	// `url()` references inside CSS values, mirroring Blink's
	// `Document::BaseURL()` (the value captured into a `CSSParserContext`
	// at parse time, see `core/css/parser/css_parser_context.cc:76-78` @
	// chromium-main bf955d02bf0b0c67868b2e62359c0af199af9acc). Empty for
	// the top-level document (URLs resolve against the renderer's
	// basePath). For nested documents (iframe/object content) the layout
	// engine sets it to the path of the nested doc relative to the outer
	// document's BaseDir, so a moved-out node's URLs naturally re-resolve
	// against the outer base on the next cascade pass — louis14's
	// re-cascade-per-layout-pass pipeline obviates the explicit
	// `Element::DidMoveToNewDocument` hook Blink needs. The layout engine
	// also completes the document's <img src> and iframe/object src
	// against it where they are used (Document::CompleteURL,
	// third_party/blink/renderer/core/dom/document.cc:7553 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520).
	//
	// A <base href> overrides it; see base_element.go.
	BaseDir string

	// fallbackBaseURL is the base without a <base href>, and baseElementURL
	// the one the <base> elements give, nil for none
	// (Document::base_element_url_). See base_element.go.
	fallbackBaseURL string
	baseElementURL  *string

	// PrefersDarkColorScheme is whether the document's page prefers the dark
	// colour scheme, as the page of an SVG image does that a dark element
	// uses (Settings::GetPreferredColorScheme, which SVGImage::
	// SetPreferredColorScheme sets, core/svg/graphics/svg_image.cc:306-311 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	PrefersDarkColorScheme bool

	// Source is what a frame owner loaded this nested document from; zero
	// for a top-level document.
	Source FrameSource

	// securityOrigin is the document's origin (CommitSecurityOrigin).
	securityOrigin weborigin.SecurityOrigin

	// ParsedStylesheetsCache holds the per-document parse cache populated
	// lazily by css.ParseDocumentStylesheets. Each entry wraps a
	// StylesheetSource together with the ParserContext used to parse it,
	// so the 2-4 callers within a single layout pass (cascade, layout
	// tree builder for pseudo-elements, @font-face registration,
	// @counter-style collection) share one parse instead of repeating the
	// work.
	//
	// Typed as any to keep pkg/html from importing pkg/css. The concrete
	// type is []*css.StyleSheetContents.
	ParsedStylesheetsCache any

	// FocusedElement is the element currently holding document focus, or nil
	// if no element is focused. Mirrors Blink's Document::FocusedElement().
	// Maintained by SetFocusedElement (defined as a method on *Document
	// below), which also walks the ancestor chain to keep IsFocused /
	// HasFocusWithin bits coherent.
	FocusedElement *Node

	// SnapContainers are the nodes with SnapContainerData as the last layout
	// left them, those of nested documents included. The next layout looks
	// here for nodes that are no scroll container any more.
	SnapContainers []*Node

	// CSSResourceFetcher is the per-document fetcher used by pkg/css to
	// resolve `@import` targets at CSS-parse time. Mirrors Blink's
	// `Document::Fetcher()`, which `StyleRuleImport::NotifyFinished`
	// consults to load imported sheets
	// (third_party/blink/renderer/core/css/style_rule_import.cc:77-82 @
	// chromium-main d4ecdfed88f962439247c2ad36b8fe47805b1520). Set by
	// ParseWithFetcher; nil for parses that don't supply a fetcher
	// (in which case @import silently no-ops, matching pre-LOU-138-phase-6
	// behavior). Same shape as CSSFetcher; defined as a bare function
	// type here to avoid forward references that would constrain field
	// ordering.
	CSSResourceFetcher func(uri string) (string, error)

	// elementsNeedingShadowTree holds, for each element whose user-agent
	// shadow tree the next style pass makes, the function that makes it
	// and its place among them. See ScheduleShadowTreeCreation.
	elementsNeedingShadowTree   map[*Node]scheduledShadowTreeCreation
	nextShadowTreeCreationOrder int

	// Selection is the document's current DOM Selection/Range, or nil if
	// nothing is selected. Mirrors Blink's FrameSelection (owned by
	// LocalFrame; reached via Document::GetFrame()->Selection() —
	// third_party/blink/renderer/core/editing/frame_selection.h @ blob
	// 5011f9bab79cae12d0d7757103eac204e4aaf1b2), simplified to a single
	// Range since louis14 (like the DOM Selection API surface used by the
	// LOU-344 target tests) only ever needs one active range — no
	// multi-range selection support. Lives on *Document (alongside
	// FocusedElement) rather than on the JS engine so pkg/render's paint
	// pass can read it without importing pkg/js. Maintained by the
	// document.createRange/getSelection/addRange/removeAllRanges bindings
	// in pkg/js/dom_selection.go.
	Selection *Range

	// LiveRanges holds every script-created DOM Range (document.createRange
	// / new Range()) so node-removal mutations can apply the WHATWG DOM
	// §4.2.3 live-range boundary adjustments ("remove" steps 12-16) to
	// them. Mirrors Blink's Document::AttachRange registry consulted by
	// Document::NodeWillBeRemoved (core/dom/document.cc @ Chromium
	// 906a32d8634edf17db094507908f439bd9b52de5); the Selection Range above
	// gets the same adjustment without being registered here. Populated by
	// pkg/js/dom_selection.go's newRangeProxy.
	LiveRanges []*Range

	// TargetTextRanges holds the document's current ::target-text highlight
	// matches (LOU-349), or nil if window.location's hash/href has never
	// been assigned a `:~:text=` Text Fragment directive. Unlike Selection
	// above, this is a SLICE rather than a single *Range: a single
	// `:~:text=...&text=...` fragment can carry multiple independent
	// directives (target-text-003.html), and even one directive's match can
	// span several text nodes when it crosses an element boundary
	// (target-text-002.html's "ma<span>tch </span>me" — see
	// FindTextFragmentMatches's doc comment in text_fragment.go for why
	// that case already produces multiple Ranges). No Blink analog cited
	// for the field itself (Blink tracks text-fragment matches as
	// DocumentMarkers of type kTextFragment on TextFragmentAnchor, a
	// different storage model than louis14's flat Box/PaintLayer paint
	// pass) — populated by window.location's hash/href setters via
	// Engine.OnFragmentDirective (pkg/js/dom_location.go), consumed by
	// pkg/render's paint pass the same way Selection is.
	TargetTextRanges []*Range

	// CustomHighlights holds the document's registered CSS Custom Highlight
	// API highlights (LOU-354): name -> the Ranges most recently passed to
	// `CSS.highlights.set(name, new Highlight(...))`. Mirrors Blink's
	// HighlightRegistry (third_party/blink/renderer/core/highlight/
	// highlight_registry.h @ blob a859ec40274d3281ad59e450a2fcb776d0b54e3e),
	// simplified from its full Map-like interface (setForBinding/
	// clearForBinding/deleteForBinding/size/iteration) to just the
	// registration state every LOU-354 target test actually needs — each
	// target only ever calls .set() once per name (confirmed via grep; no
	// .delete()/.clear()/.has()/iteration). Populated by
	// pkg/js/dom_highlight.go's CSS.highlights.set binding; consumed by
	// pkg/render's paint pass the same way TargetTextRanges is.
	CustomHighlights map[string][]*Range

	// CustomHighlightOrder records highlight names in FIRST-registration
	// order (append-on-first-.set() only — a later .set() for an existing
	// name replaces CustomHighlights[name] without moving its position
	// here). Mirrors Blink's HighlightRegistryMap being an ordered map
	// (LinkedHashSet-backed) — the CSS Custom Highlight API's highlight
	// overlay stack (CSS Pseudo-4 §highlight-overlay-stack) paints
	// registered highlights bottom-to-top in this same registration order
	// when no explicit `priority` differentiates them (no LOU-354 target
	// test sets .priority).
	CustomHighlightOrder []string

	// AnimationClock is the document's animation time source, read by
	// document.timeline and by CSS animation sampling and advanced by the
	// script engine's event loop in pkg/js. Mirrors Blink
	// Document::GetAnimationClock / animation_clock_
	// (core/dom/document.h:1693, :3088 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520). The zero value reads time 0.
	AnimationClock AnimationClock

	// TimeOrigin is the wall-clock time, in ms since the Unix epoch, that
	// the document's time 0 stands for: performance.timeOrigin. The script
	// engine sets it once, when it first runs the document; 0 until then.
	// Mirrors Performance::time_origin_, fixed when the window's Performance
	// is made (Performance::timeOrigin, core/timing/performance.cc:349-356 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	TimeOrigin int64

	// timeline is the document's default animation timeline; see Timeline.
	timeline *DocumentTimeline

	// EnqueueMicrotask queues fn on the script engine's microtask queue; nil
	// when no script engine runs the document. Animations notify a finished
	// state through it (Animation.ScheduleAsyncFinish). Mirrors
	// ExecutionContext::GetAgent()->event_loop()->EnqueueMicrotask.
	EnqueueMicrotask func(fn func())

	// HasListenerType reports whether the document has an event listener for
	// eventType on any target; nil when no script engine runs the document,
	// which is none. CSS transitions queue an event only when it is true.
	// Mirrors Document::HasListenerType (core/dom/document.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	HasListenerType func(eventType string) bool

	// topLayerElements is the top layer, and topLayerElementsPendingRemoval
	// the elements of it that leave once their overlay computes to none
	// (Document, core/dom/document.h:3048-3073 @
	// feb46ee808abee961e9321277b70b55697d3f8ad); see top_layer.go.
	topLayerElements               []*Node
	topLayerElementsPendingRemoval []topLayerPendingRemoval

	// Popovers are the document's open popovers. The Popover API keeps them.
	Popovers DocumentPopovers

	// HidePopoversOnRemoval closes the open popovers in the subtree of
	// removed, which is being removed (HTMLElement::RemovedFrom,
	// core/html/html_element.cc:4068-4085 @
	// feb46ee808abee961e9321277b70b55697d3f8ad); nil while none is open.
	HidePopoversOnRemoval func(removed *Node)

	// animationFrameEvents is the queue EnqueueAnimationFrameEvent fills.
	animationFrameEvents []AnimationFrameEvent

	// transitionGeneration mirrors DocumentAnimations::transition_generation_
	// (core/animation/document_animations.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); see TransitionGeneration.
	transitionGeneration uint64
}

// AnimationFrameEvent is an event waiting for its animation frame: a
// TransitionEvent or an AnimationEvent. Blink queues Event objects
// (Document::EnqueueAnimationFrameEvent(Event*)).
type AnimationFrameEvent interface {
	// EventType is the event's type, such as "transitionend".
	EventType() string
	// EventTarget is the element the event is dispatched at.
	EventTarget() *Node
}

// TransitionEvent is a CSS transition event waiting for its frame: its type
// (transitionrun, transitionstart, transitionend, transitioncancel) and the
// TransitionEvent interface's attributes. Mirrors Blink TransitionEvent
// (core/events/transition_event.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// https://drafts.csswg.org/css-transitions-1/#interface-transitionevent.
type TransitionEvent struct {
	Type string
	// Target is the element the event is dispatched at: the originating
	// element for a pseudo-element's transition.
	Target *Node
	// PropertyName, ElapsedTime (seconds), PseudoElement and Animation are the
	// attributes propertyName, elapsedTime, pseudoElement and animation.
	PropertyName  string
	ElapsedTime   AnimationTimeDelta
	PseudoElement string
	Animation     *Animation
}

// EventType and EventTarget make a TransitionEvent an AnimationFrameEvent.
func (e *TransitionEvent) EventType() string  { return e.Type }
func (e *TransitionEvent) EventTarget() *Node { return e.Target }

// AnimationEvent is a CSS animation event waiting for its frame: its type
// (animationstart, animationiteration, animationend, animationcancel) and
// the AnimationEvent interface's attributes. Mirrors Blink AnimationEvent
// (core/events/animation_event.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// https://drafts.csswg.org/css-animations-1/#interface-animationevent.
type AnimationEvent struct {
	Type string
	// Target is the element the event is dispatched at: the originating
	// element for a pseudo-element's animation.
	Target *Node
	// AnimationName, ElapsedTime (seconds), PseudoElement and Animation are
	// the attributes animationName, elapsedTime, pseudoElement and animation.
	AnimationName string
	ElapsedTime   AnimationTimeDelta
	PseudoElement string
	Animation     *Animation
}

// EventType and EventTarget make an AnimationEvent an AnimationFrameEvent.
func (e *AnimationEvent) EventType() string  { return e.Type }
func (e *AnimationEvent) EventTarget() *Node { return e.Target }

// EnqueueAnimationFrameEvent mirrors Document::EnqueueAnimationFrameEvent
// (core/dom/document.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): event is
// dispatched in the next animation frame, before the frame's callbacks.
func (d *Document) EnqueueAnimationFrameEvent(event AnimationFrameEvent) {
	d.animationFrameEvents = append(d.animationFrameEvents, event)
}

// TakeAnimationFrameEvents returns the queued animation frame events in queue
// order and empties the queue, as ScriptedAnimationController::DispatchEvents
// takes event_queue_ (core/dom/scripted_animation_controller.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *Document) TakeAnimationFrameEvents() []AnimationFrameEvent {
	events := d.animationFrameEvents
	d.animationFrameEvents = nil
	return events
}

// HasAnimationFrameEvents reports whether an animation frame event is queued.
func (d *Document) HasAnimationFrameEvents() bool { return len(d.animationFrameEvents) > 0 }

// TransitionGeneration mirrors DocumentAnimations::TransitionGeneration()
// (core/animation/document_animations.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the generation the transitions
// a style change starts are created with.
func (d *Document) TransitionGeneration() uint64 { return d.transitionGeneration }

// IncrementTransitionGeneration mirrors
// DocumentAnimations::IncrementTrasitionGeneration()
// (core/animation/document_animations.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *Document) IncrementTransitionGeneration() { d.transitionGeneration++ }

// Range is a simplified DOM Range: a pair of boundary points
// (startContainer, startOffset) / (endContainer, endOffset). Mirrors
// Blink's Range boundary-point model (core/dom/range.h) — for an element
// container, offset is a child index; for a text container, offset is a
// UTF-16 character offset, per DOM §5.4 "boundary points".
type Range struct {
	StartContainer *Node
	StartOffset    int
	EndContainer   *Node
	EndOffset      int

	// Static is set for a StaticRange, and nil for a live range. IsValid reports
	// whether the range's boundary points are, as the tree is now, positions of
	// one tree, start first; a range that is not valid is not painted
	// (StaticRange::IsValid, core/dom/static_range.cc:66-88 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is asked through an
	// interface because what orders two positions in the tree is in pkg/js.
	Static interface{ IsValid() bool }

	// TextControl is the text control whose inner editor holds the range,
	// or nil for a range in the document's tree. The range of an <input> is
	// in its inner editor (InnerEditor). A <textarea> has none in louis14:
	// a range select() makes covers its own children instead, and this field
	// records that it stands for a position in the control's UA shadow tree.
	// The Selection API reports both at the host (DomSelection::
	// ShadowAdjustedNode, core/editing/dom_selection.cc:906-934 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	TextControl *Node
}

// UTF16OffsetToByteOffset converts a Range UTF-16 code-unit offset (this
// type's StartOffset/EndOffset, per DOM §5.4 above) into the equivalent
// UTF-8 byte offset into text — text is always a Go string (UTF-8), e.g.
// a Node.Text, while a Range offset into a text container counts UTF-16
// code units. They only coincide for all-ASCII/BMP-single-unit text,
// where every rune is both 1 UTF-16 unit and (for ASCII) 1 byte; outside
// that (e.g. ∫ U+222B, a single UTF-16 unit but 3 UTF-8 bytes), using the
// raw offset as a byte index slices mid-rune and corrupts the string.
// Lives next to Range (rather than in a caller package, e.g. pkg/render)
// so every consumer of a Range text-container offset converts through
// the same function instead of re-deriving the UTF-16/UTF-8 distinction
// per call site. utf16Offset is clamped to text's UTF-16 length so an
// out-of-range Range offset (disallowed on a live Range by the DOM spec,
// but defended against here) degrades to "select to end" rather than
// panicking or returning an invalid index.
//
// No Blink analog cited: Blink's core/editing/position.h works in UTF-16
// natively throughout (WTF::String is UTF-16), so this conversion has no
// equivalent step there — it exists purely because louis14's Node.Text is
// a Go (UTF-8) string while the DOM Range contract above is UTF-16.
func UTF16OffsetToByteOffset(text string, utf16Offset int) int {
	if utf16Offset <= 0 {
		return 0
	}
	units := 0
	for byteIdx, r := range text {
		if units >= utf16Offset {
			return byteIdx
		}
		// utf16.RuneLen returns 2 for runes needing a surrogate pair
		// (outside the Basic Multilingual Plane), 1 for every BMP rune
		// (all of ASCII and ∫ U+222B included), -1 only for values that
		// cannot be UTF-16 encoded at all (unpaired surrogates) — which
		// cannot occur here since r came from ranging over a valid Go
		// string, so the -1 case is unreachable and not special-cased.
		units += utf16.RuneLen(r)
	}
	return len(text)
}

// IsSVGDocument reports whether d is an SVG document, which its MIME type
// decides and not its root element (Document::IsSVGDocument;
// DocumentInit::ComputeDocumentType, core/dom/document_init.cc:154-219 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *Document) IsSVGDocument() bool {
	return d.MIMEType == "image/svg+xml"
}

// CompatibilityMode is Document::CompatibilityMode (core/dom/document.h:1116
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :1096 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink lists kQuirksMode first
// and starts a document at kNoQuirksMode (compatibility_mode_, :2836 @
// feb46ee8, :2773 @ a9f50e52); here NoQuirksMode comes first so that it is
// the zero value, and a document nothing has set a mode on (NewDocument, an
// XML document) is in no-quirks mode as it is in Blink.
type CompatibilityMode uint8

const (
	NoQuirksMode CompatibilityMode = iota
	LimitedQuirksMode
	QuirksMode
)

func (m CompatibilityMode) String() string {
	switch m {
	case NoQuirksMode:
		return "NoQuirksMode"
	case LimitedQuirksMode:
		return "LimitedQuirksMode"
	case QuirksMode:
		return "QuirksMode"
	}
	return fmt.Sprintf("CompatibilityMode(%d)", uint8(m))
}

// SetCompatibilityMode is Document::SetCompatibilityMode (core/dom/
// document.cc:1214 @ feb46ee808abee961e9321277b70b55697d3f8ad, :1201 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which the HTML tree builder
// calls for the doctype or for its absence.
func (d *Document) SetCompatibilityMode(mode CompatibilityMode) {
	d.compatibilityMode = mode
}

// IsSrcdocDocument reports whether d is the document of an <iframe srcdoc>
// (Document::IsSrcdocDocument, core/dom/document.h:677 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :651 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), one loaded from about:srcdoc
// (DocumentLoader::loading_srcdoc_, core/loader/document_loader.cc:616 @
// feb46ee8).
func (d *Document) IsSrcdocDocument() bool {
	return d.Source.URL == urlpkg.AboutSrcdocURL
}

// GetCompatibilityMode is Document::GetCompatibilityMode (core/dom/
// document.h:1119 @ feb46ee808abee961e9321277b70b55697d3f8ad, :1099 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An <iframe srcdoc> document is
// in no-quirks mode whatever its doctype: HTMLDocument's constructor locks
// the mode of one (LockCompatibilityMode, core/html/html_document.cc:71-74 @
// a9f50e52), and SetCompatibilityMode then changes nothing. louis14 learns
// that a document is a srcdoc one only after parsing it (Document.Source), so
// the lock is applied where the mode is read: the parser must not ask for the
// mode while it parses, it would see a srcdoc document unlocked. A nil
// document, such as that of a node in no document, is in no-quirks mode.
func (d *Document) GetCompatibilityMode() CompatibilityMode {
	if d == nil || d.IsSrcdocDocument() {
		return NoQuirksMode
	}
	return d.compatibilityMode
}

// InQuirksMode is Document::InQuirksMode (core/dom/document.h:1123 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1103 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *Document) InQuirksMode() bool { return d.GetCompatibilityMode() == QuirksMode }

// InLimitedQuirksMode is Document::InLimitedQuirksMode (document.h:1124 @
// feb46ee8, :1104 @ a9f50e52).
func (d *Document) InLimitedQuirksMode() bool {
	return d.GetCompatibilityMode() == LimitedQuirksMode
}

// InNoQuirksMode is Document::InNoQuirksMode (document.h:1127 @ feb46ee8,
// :1107 @ a9f50e52).
func (d *Document) InNoQuirksMode() bool { return d.GetCompatibilityMode() == NoQuirksMode }

// InLineHeightQuirksMode is Document::InLineHeightQuirksMode (document.h:1128
// @ feb46ee8, :1108 @ a9f50e52): the line-height quirk applies in quirks and
// in limited-quirks mode.
func (d *Document) InLineHeightQuirksMode() bool { return !d.InNoQuirksMode() }

func NewDocument() *Document {
	d := &Document{
		Root: &Node{
			Type:     ElementNode,
			TagName:  "document",
			Children: make([]*Node, 0),
		},
		Stylesheets: make([]StylesheetSource, 0),
		Scripts:     make([]string, 0),
	}
	// Make Root the root node of the document's tree scope, so that
	// Node.TreeScope finds it from any node of the tree.
	d.TreeScope()
	return d
}

// IsHTMLElement reports whether n is an element in the HTML namespace
// (Node::IsHTMLElement, core/dom/node.h:414-416 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) IsHTMLElement() bool {
	return n.Type == ElementNode && n.NamespaceURI() == XHTMLNamespaceURI
}

// NotifyNodeDetached must be called by DOM mutation paths (JS removeChild,
// replaceChild, replaceWith, etc.) after a subtree has been removed from
// the document tree. If the document's focused element is anywhere inside
// the removed subtree, focus is cleared — this matches Blink's behavior
// in Document::NodeChildrenWillBeRemoved/NodeWillBeRemoved, which blur
// the focused element when its ancestor chain breaks. Cheap: the walk is
// bounded by the removed subtree, and skipped entirely when no element
// is currently focused.
func (d *Document) NotifyNodeDetached(removed *Node) {
	if d == nil || removed == nil {
		return
	}
	// The callers detach a subtree in ways that do not all go through
	// Node.RemoveChild (innerHTML, replaceChildren), so the removal steps
	// of the subtree's elements run here as well.
	removed.RemovedFromFlatTree()
	// Document::RemoveFocusedElementOfSubtree (core/dom/document.cc:5742 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the focused element may be
	// in a shadow tree of the removed subtree.
	if d.FocusedElement != nil && removed.IsShadowIncludingInclusiveAncestorOf(d.FocusedElement) {
		d.SetFocusedElement(nil)
	}
	// d is the document of the script that removes the subtree, which may
	// not be the one the subtree is in: a frame's, say.
	if document := removed.GetDocument(); document != nil {
		if document.HidePopoversOnRemoval != nil {
			document.HidePopoversOnRemoval(removed)
		}
		document.removeSubtreeFromTopLayer(removed)
	}
	// WHATWG DOM §4.2.3 "remove" steps 12-16: live ranges whose boundary
	// points live inside the removed subtree collapse to (parent, index of
	// removed node); boundary points in the parent after the removed child
	// shift back by one. Mirrors Blink Document::NodeWillBeRemoved's Range
	// fixup (core/dom/document.cc @ Chromium
	// 906a32d8634edf17db094507908f439bd9b52de5). Without this, e.g.
	// first-letter-of-html-root-refcrash.html's selectAllChildren range
	// keeps a stale end offset across document.body.remove() and
	// surroundContents swallows content appended after the removal.
	parent := removed.Parent
	if parent == nil {
		return
	}
	idx := removed.IndexInParent()
	if idx < 0 {
		return
	}
	d.forEachLiveRange(func(r *Range) { adjustRangeForRemoval(r, removed, parent, idx) })
}

// clearScrollState puts n and its descendants, leaving the document, back at
// their initial scroll position, with nothing they are snapped to. In Blink
// both are the scrollable area's, which goes with the LayoutObject, and the
// offset it saves on the element is reset (Element::RemovedFrom,
// core/dom/element.cc:4726 @ feb46ee808abee961e9321277b70b55697d3f8ad). An
// element that only loses its LayoutObject keeps the offset.
func (n *Node) clearScrollState() {
	n.ScrollOffset = ScrollOffset{}
	n.SnapContainerData = nil
	n.ForEachShadowIncludingChild((*Node).clearScrollState)
}

// forEachLiveRange calls fn with the selection's range, when there is one,
// and with every script-created range, each once: Selection#addRange stores
// the same *Range pointer a createRange proxy registered in LiveRanges.
func (d *Document) forEachLiveRange(fn func(*Range)) {
	if d.Selection != nil {
		fn(d.Selection)
	}
	for _, r := range d.LiveRanges {
		if r != d.Selection {
			fn(r)
		}
	}
}

// GetDocument returns the document n belongs to, whether or not n is in it.
// NodeDocument gives its root node, which for a <template>'s contents is the
// content itself; here they take their <template>'s for the inert template
// document, which is an HTMLDocument only if that one is
// (Document::EnsureTemplateDocument, core/dom/document.cc:9059-9083 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :9260-9284 @
// feb46ee808abee961e9321277b70b55697d3f8ad). nil when NodeDocument is.
// Mirrors Node::GetDocument (core/dom/node.h:796 @ a9f50e52, :784 @
// feb46ee8).
func (n *Node) GetDocument() *Document {
	root := n.NodeDocument()
	for root != nil && root.templateHost != nil {
		root = root.templateHost.NodeDocument()
	}
	if root == nil {
		return nil
	}
	return root.treeScope.document
}

// RemoveChildren removes all of node's children. Mirrors
// ContainerNode::RemoveChildren (core/dom/container_node.cc:1105-1125 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose
// Document::NodeChildrenWillBeRemoved (core/dom/document.cc:6319-6338)
// moves every live-range boundary inside node to (node, 0). Running each
// child's removal steps (NotifyNodeDetached) last child first, while the
// children are still attached, gives that result: each child is the last
// one when its turn comes.
func (d *Document) RemoveChildren(node *Node) {
	for i := len(node.Children) - 1; i >= 0; i-- {
		d.NotifyNodeDetached(node.Children[i])
	}
	document := node.NodeDocument()
	removed := node.Children
	for _, c := range removed {
		c.Parent = nil
		c.detachedFrom = document
	}
	node.Children = nil
	childrenRemoved(node, removed...)
	// Once all are out, so that a button rejoining its group cannot uncheck
	// one that is also leaving.
	for _, c := range removed {
		c.partParserForms()
	}
}

// SetTextContent replaces all of node's children with one text node holding
// text, or with nothing when text is empty (DOM "string replace all", as
// Node::setTextContent does for an element).
func (d *Document) SetTextContent(node *Node, text string) {
	d.RemoveChildren(node)
	if text != "" {
		node.AppendText(text)
	}
}

// NotifyNodeInserted must be called by DOM mutation paths after inserted has
// become a child of its parent: a live range's boundary points in the parent
// after it move up by one (DOM "insert", the live range steps). In Blink a
// boundary point is the child before it, so its offset follows
// (RangeBoundaryPoint::EnsureOffsetIsValid, core/dom/
// range_boundary_point.h:106-116 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *Document) NotifyNodeInserted(inserted *Node) {
	if d == nil || d.Selection == nil && len(d.LiveRanges) == 0 {
		return
	}
	parent, idx := inserted.Parent, inserted.IndexInParent()
	if idx < 0 {
		return
	}
	d.forEachLiveRange(func(r *Range) { adjustRangeForInsertion(r, parent, idx) })
}

// adjustRangeForInsertion moves the boundary points of r that are in parent
// after its new child idx up by one.
func adjustRangeForInsertion(r *Range, parent *Node, idx int) {
	if r.StartContainer == parent && r.StartOffset > idx {
		r.StartOffset++
	}
	if r.EndContainer == parent && r.EndOffset > idx {
		r.EndOffset++
	}
}

// adjustRangeForRemoval applies the DOM §4.2.3 boundary-point adjustments
// for the removal of `removed` (child idx of parent) to one live Range.
func adjustRangeForRemoval(r *Range, removed, parent *Node, idx int) {
	if r == nil {
		return
	}
	if r.TextControl != nil && removed.IsShadowIncludingInclusiveAncestorOf(r.TextControl) {
		// The range leaves the control with it: it is no longer in the
		// control's inner editor, and collapses to where the removed node
		// was, whether the control is in removed's own tree or in a shadow
		// tree of it. Only the document's selection has a text control.
		r.TextControl = nil
		r.StartContainer, r.StartOffset = parent, idx
		r.EndContainer, r.EndOffset = parent, idx
		return
	}
	// Any other boundary point in a shadow tree of the removed subtree
	// stays where it is: Range::NodeWillBeRemoved climbs parentNode(), which
	// stops at a shadow root (BoundaryNodeWillBeRemoved, core/dom/range.cc:
	// 1470-1484 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if r.StartContainer != nil && removed.Contains(r.StartContainer) {
		r.StartContainer = parent
		r.StartOffset = idx
	} else if r.StartContainer == parent && r.StartOffset > idx {
		r.StartOffset--
	}
	if r.EndContainer != nil && removed.Contains(r.EndContainer) {
		r.EndContainer = parent
		r.EndOffset = idx
	} else if r.EndContainer == parent && r.EndOffset > idx {
		r.EndOffset--
	}
}

// SetFocusedElement makes node the document's currently focused element,
// or clears focus if node is nil. Mirrors Blink's
// Document::SetFocusedElement: the old focused element and all its
// ancestors get their IsFocused / HasFocusWithin bits cleared, then the
// new focused element and all its ancestors get them set. Per Selectors 4
// §9.4 :focus-within propagates up regardless of containing block, so the
// walk uses the DOM parent chain. The synthetic "document" root node
// itself is not marked.
//
// A non-element node is ignored (matching the spec: only elements can be
// focused).
func (d *Document) SetFocusedElement(node *Node) {
	if node != nil && node.Type != ElementNode {
		return
	}
	if d.FocusedElement == node {
		return
	}
	if old := d.FocusedElement; old != nil {
		old.IsFocused = false
		old.FocusVisibleSuppressed = false
		for a := old; a != nil && a.TagName != "document"; a = a.Parent {
			a.HasFocusWithin = false
		}
	}
	d.FocusedElement = node
	if node != nil {
		node.IsFocused = true
		for a := node; a != nil && a.TagName != "document"; a = a.Parent {
			a.HasFocusWithin = true
		}
	}
}

func (n *Node) GetAttribute(name string) (string, bool) {
	if n.Attributes == nil {
		return "", false
	}
	val, ok := n.Attributes[name]
	return val, ok
}

// AddChild adds a child node and sets up the parent relationship. A shadow
// root's node is never a child and is not added: see InsertBefore.
func (n *Node) AddChild(child *Node) {
	if child.IsShadowRoot() {
		return
	}
	child.Parent = n
	n.Children = append(n.Children, child)
	childrenAdded(n, child)
}

// AppendText creates a text node and adds it as a child
func (n *Node) AppendText(text string) {
	if text == "" {
		return
	}
	textNode := &Node{
		Type:   TextNode,
		Text:   text,
		Parent: n,
	}
	n.Children = append(n.Children, textNode)
	childrenAdded(n, textNode)
}

// AppendTextWithRaw creates a text node with both normalized and raw text preserved.
// rawText is the original text before whitespace normalization.
func (n *Node) AppendTextWithRaw(text, rawText string) {
	if text == "" {
		return
	}
	textNode := &Node{
		Type:    TextNode,
		Text:    text,
		RawText: rawText,
		Parent:  n,
	}
	n.Children = append(n.Children, textNode)
	childrenAdded(n, textNode)
}

// RemoveChild removes the given child from this node's children list,
// clears its parent pointer, and returns the removed child.
// Returns nil if child is not found.
func (n *Node) RemoveChild(child *Node) *Node {
	for i, c := range n.Children {
		if c == child {
			child.RemovedFromFlatTree()
			n.Children = append(n.Children[:i], n.Children[i+1:]...)
			child.Parent = nil
			child.detachedFrom = n.NodeDocument()
			child.partParserForms()
			childrenRemoved(n, child)
			return child
		}
	}
	return nil
}

// InsertBefore inserts newChild before refChild in this node's children.
// If refChild is nil, appends newChild at the end.
// If newChild already has a parent, it is removed from that parent first.
//
// A shadow root's node is never a child (ContainerNode::InsertBeforeCommon
// asserts !new_child.IsShadowRoot(), core/dom/container_node.cc:578 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so it is not inserted. Script
// inserting a shadow root inserts the root's children, as for any
// DocumentFragment (Node.IsDocumentFragment), which is for the caller to do
// (CollectChildrenAndRemoveFromOldParent, :168-184 @ the same SHA).
func (n *Node) InsertBefore(newChild, refChild *Node) *Node {
	if newChild.IsShadowRoot() {
		return newChild
	}
	// Remove from old parent if re-parenting
	if newChild.Parent != nil {
		newChild.Parent.RemoveChild(newChild)
	}

	if refChild == nil {
		n.AddChild(newChild)
		return newChild
	}

	for i, c := range n.Children {
		if c == refChild {
			// Insert at position i
			n.Children = append(n.Children, nil)
			copy(n.Children[i+1:], n.Children[i:])
			n.Children[i] = newChild
			newChild.Parent = n
			childrenAdded(n, newChild)
			return newChild
		}
	}

	// refChild not found — append
	n.AddChild(newChild)
	return newChild
}

// CloneNode returns a copy of the node. If deep is true, all descendants
// are cloned recursively. The clone has no parent. A text node's clone has
// both of its texts: Blink copies the node's one data string
// (CharacterData::Clone, core/dom/character_data.cc:247-252 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// The clone of a shadow host gets a shadow root only when the host's is
// clonable; see cloneShadowRootTo. A shadow root's own node is not clonable
// and gives nil: Node::cloneNode throws NotSupportedError for it
// (core/dom/node.cc:1350-1358 @ the same SHA).
func (n *Node) CloneNode(deep bool) *Node {
	if n.IsShadowRoot() {
		return nil
	}
	clone := &Node{
		Type:                n.Type,
		TagName:             n.TagName,
		Text:                n.Text,
		RawText:             n.RawText,
		namespaceURI:        n.namespaceURI,
		prefix:              n.prefix,
		xmlnsDeclarations:   n.xmlnsDeclarations,
		LinkStyle:           n.LinkStyle,
		attributeNamespaces: maps.Clone(n.attributeNamespaces),
		// HTMLInputElement::CloneNonAttributePropertiesFrom
		// (core/html/forms/html_input_element.cc:1260 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1273 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		checkedness:      n.checkedness,
		dirtyCheckedness: n.dirtyCheckedness,
		indeterminate:    n.indeterminate,
	}
	if n.Attributes != nil {
		clone.Attributes = make(map[string]string, len(n.Attributes))
		for k, v := range n.Attributes {
			clone.Attributes[k] = v
		}
	}
	if deep {
		clone.Children = make([]*Node, len(n.Children))
		for i, child := range n.Children {
			childClone := child.CloneNode(true)
			childClone.Parent = clone
			clone.Children[i] = childClone
		}
	} else {
		clone.Children = make([]*Node, 0)
	}
	if deep && n.templateContent != nil {
		// HTMLTemplateElement::CloneNonAttributePropertiesFrom
		// (core/html/html_template_element.cc:84-95 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		clone.setTemplateContent(n.templateContent.CloneNode(true))
	}
	n.cloneShadowRootTo(clone)
	return clone
}

// cloneShadowRootTo gives clone, a copy of n, a copy of n's shadow root when
// that root is clonable and an author's: a root with the same mode and
// members and a deep clone of the shadow tree, whether or not n's own
// children were cloned. Mirrors step 6 of Element::Clone
// (core/dom/element.cc:1144-1213 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// which goes through AttachShadowRootInternal; a clone has just been made,
// so its children have no flat-tree state to leave behind.
func (n *Node) cloneShadowRootTo(clone *Node) {
	root := n.GetShadowRoot()
	if root == nil || !root.clonable || root.IsUserAgent() {
		return
	}
	cloned := newShadowRoot(clone, root.mode, root.slotAssignmentMode)
	cloned.delegatesFocus = root.delegatesFocus
	cloned.serializable = root.serializable
	cloned.clonable = true
	cloned.isDeclarativeShadowRoot = root.isDeclarativeShadowRoot
	for _, child := range root.rootNode.Children {
		cloned.rootNode.AddChild(child.CloneNode(true))
	}
}

// Contains returns true if other is a descendant of n (or n itself).
func (n *Node) Contains(other *Node) bool {
	if n == other {
		return true
	}
	for _, child := range n.Children {
		if child.Contains(other) {
			return true
		}
	}
	return false
}

// IndexInParent returns the index of this node among its parent's children,
// or -1 if it has no parent.
func (n *Node) IndexInParent() int {
	if n.Parent == nil {
		return -1
	}
	for i, c := range n.Parent.Children {
		if c == n {
			return i
		}
	}
	return -1
}

// Serialize returns the innerHTML of this node — the serialized HTML of
// all child nodes, but not the node's own tags.
func (n *Node) Serialize() string {
	var sb strings.Builder
	for _, child := range n.ContentContainer().Children {
		serializeNode(&sb, child)
	}
	return sb.String()
}

// SerializeOuter returns the outerHTML of this node — the node's own tags
// plus all descendants.
func (n *Node) SerializeOuter() string {
	var sb strings.Builder
	serializeNode(&sb, n)
	return sb.String()
}

// sortedAttributeNames returns the names of n's attributes in the order a
// serialization writes them: by name, since Node.Attributes keeps no source
// order.
func sortedAttributeNames(n *Node) []string {
	return slices.Sorted(maps.Keys(n.Attributes))
}

func serializeNode(sb *strings.Builder, n *Node) {
	if n.Type == TextNode {
		if n.Parent != nil && isRawTextSerializationParent(n.Parent.TagName) {
			sb.WriteString(n.Text)
			return
		}
		sb.WriteString(escapeHTML(n.Text))
		return
	}

	// MarkupFormatter::AppendStartTagOpen writes the prefix and local name
	// (core/editing/serializers/markup_formatter.cc:347-356 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	name := n.QualifiedName()
	sb.WriteByte('<')
	sb.WriteString(name)

	for _, k := range sortedAttributeNames(n) {
		sb.WriteByte(' ')
		sb.WriteString(k)
		sb.WriteString(`="`)
		sb.WriteString(escapeAttr(n.Attributes[k]))
		sb.WriteByte('"')
	}

	// Only an HTML element can have no end tag (ElementCannotHaveEndTag,
	// core/editing/editing_utilities.cc:1520 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1543 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	if n.NamespaceURI() == XHTMLNamespaceURI && isVoidElement(n.TagName) {
		sb.WriteString(">")
		return
	}

	sb.WriteByte('>')
	for _, child := range n.ContentContainer().Children {
		serializeNode(sb, child)
	}
	sb.WriteString("</")
	sb.WriteString(name)
	sb.WriteByte('>')
}

// isRawTextSerializationParent reports whether text children of tag
// serialize unescaped. Mirrors MarkupFormatter::EntityMaskForText
// (core/editing/serializers/markup_formatter.cc:394-426 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which returns
// kEntityMaskInCdata for these parents, <noscript> among them when
// scripting is enabled: the parser reads its content as raw text
// (Parser.isTextOnlyElement).
func isRawTextSerializationParent(tag string) bool {
	switch tag {
	case "script", "style", "xmp", "iframe", "plaintext", "noembed", "noframes", "noscript":
		return true
	}
	return false
}

func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func escapeAttr(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func isVoidElement(tag string) bool {
	switch tag {
	case "br", "hr", "img", "input", "meta", "link", "area", "base",
		"col", "embed", "param", "source", "track", "wbr":
		return true
	}
	return false
}

// IsReplacedElementTag reports whether the given HTML tag name names a
// replaced element — one with intrinsic dimensions whose rendering is
// not directly controlled by CSS. Replaced elements are laid out as
// atomic inlines (CSS Display 3 §2.2) regardless of computed
// `display`, and they act as boundaries for several propagating
// effects (e.g. CSS Text Decor 4 §1.3 text-decoration propagation,
// which does NOT cross into an atomic-inline subtree).
//
// Single source of truth for the replaced tag list. A caller that has the
// element should ask IsReplacedElement instead, which also accounts for an
// <img> showing fallback content.
//
// <button> is not replaced: Blink lays it out as a LayoutBlockFlow (or a
// flex / grid container for those displays) holding its content
// (HTMLButtonElement::CreateLayoutObject, html_button_element.cc:59-74 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It stays a semi-replaced
// form control (IsSemiReplacedElementTag).
func IsReplacedElementTag(tag string) bool {
	switch tag {
	case "img", "video", "canvas", "svg", "iframe", "embed", "object",
		"input", "textarea", "select":
		return true
	}
	return false
}

// IsReplacedElement reports whether the element n is laid out as a replaced
// element: its tag is replaced (IsReplacedElementTag) and it is no <img>
// showing fallback content, no input button, no range input and no text field.
// A fallback <img> gets a LayoutBlockFlow rather than a LayoutImage
// (HTMLImageElement::CreateLayoutObject, html_image_element.cc:517-543 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520), so it is an ordinary block
// container holding its alt text. An <input> of type button, submit or reset
// (IsTextButton) gets a LayoutBlockFlow holding its label
// (BaseButtonInputType::CreateLayoutObject, core/html/forms/
// base_button_input_type.cc:86-89), and one of type range a LayoutFlexibleBox
// holding its slider (RangeInputType::CreateLayoutObject, range_input_type.cc:
// 293-296, both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A text field
// (IsTextField) gets a LayoutTextControlSingleLine, a LayoutBlockFlow holding
// its inner editor (TextFieldInputType::CreateLayoutObject,
// text_field_input_type.cc:455-458 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
//
// An HTML <audio> is replaced too (a LayoutMedia). Outside HTML only the SVG
// <svg> is replaced (LayoutSVGRoot): an SVG or MathML element named img is no
// HTMLImageElement, and an svg of another namespace is no SVGSVGElement.
func IsReplacedElement(n *Node) bool {
	if n.NamespaceURI() != XHTMLNamespaceURI || n.TagName == "svg" {
		return n.HasSVGTagName("svg")
	}
	return (IsReplacedElementTag(n.TagName) || n.TagName == "audio") &&
		!(n.TagName == "img" && n.LayoutDisposition == LayoutDispositionFallbackContent) &&
		!IsTextButton(n) && !IsRangeInput(n) && !IsTextField(n)
}

// NeverScrolls reports whether n's box is no scroll container whatever its
// overflow: that of a replaced element, but for a textarea. Blink asks
// IsLayoutReplaced() (LayoutObject::IsScrollContainer, core/layout/
// layout_object.h:1550-1561 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :1590-1601 @ feb46ee808abee961e9321277b70b55697d3f8ad), which a textarea's
// box is not: LayoutTextControlMultiLine is a block container (core/layout/
// forms/layout_text_control_multi_line.h:13 @ both). louis14 counts a
// textarea as replaced for its sizing (IsReplacedElement).
func NeverScrolls(n *Node) bool {
	return IsReplacedElement(n) && !n.HasHTMLTagName("textarea")
}

// HasHTMLTagName reports whether n is the HTML element named tag, in the
// HTML namespace (Node::HasTagName with an HTML qualified name).
func (n *Node) HasHTMLTagName(tag string) bool {
	return n != nil && n.TagName == tag && n.IsHTMLElement()
}

// HiddenUntilFound is the keyword of the hidden attribute, matched ASCII case
// insensitively, that hides an element's contents, not the element itself,
// until they are found (keywords::kUntilFound, core/html/html_element.cc:419-428 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
const HiddenUntilFound = "until-found"

// TakesLayoutChildren reports whether n's box can have children from the
// document. An HTML <iframe> takes none: LayoutReplaced::CanHaveChildren is
// false (core/layout/layout_replaced.h:70-73). LayoutMedia takes only its own
// controls, text track container and interstitials (LayoutMedia::
// IsChildAllowed, core/layout/layout_media.cc:55-94), so an <audio> or <video>
// takes none either. Both @ feb46ee808abee961e9321277b70b55697d3f8ad. Such a
// box has no ::before, ::after or ::marker for the same reason.
//
// Not ported: <canvas>, which takes none either (core/layout/
// layout_html_canvas.h:98-102 @ the same). An element in its fallback content
// is focusable, and louis14 decides that by whether it has a box.
func (n *Node) TakesLayoutChildren() bool {
	if !n.IsHTMLElement() {
		return true
	}
	switch n.TagName {
	case "audio", "video", "iframe":
		return false
	}
	return true
}

// HasSVGTagName reports whether n is the SVG element named tag
// (Element::HasTagName with an SVG qualified name, core/dom/element.h:698 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :738 @
// feb46ee808abee961e9321277b70b55697d3f8ad; see Node.TagName).
func (n *Node) HasSVGTagName(tag string) bool {
	return n.IsSVGElement() && n.TagName == tag
}

// ImageSourceURL returns the URL an element's ImageLoader loads: <img> the
// image its source selection chose, else src; <object> data, <embed> src,
// <video> poster. Mirrors Element::ImageSourceURL (src;
// core/dom/element.cc:4222-4224) and its overrides
// HTMLObjectElement::ImageSourceURL (data; html_object_element.cc:282-284),
// HTMLVideoElement::ImageSourceURL (poster; core/html/media/
// html_video_element.cc:386-392), all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and
// HTMLImageElement::ImageSourceURL (html_image_element.cc:257 @ feb46ee8).
// louis14 has no default poster (default_poster_url_).
func (n *Node) ImageSourceURL() string {
	attr := "src"
	switch n.TagName {
	case "img":
		if n.bestFit != nil && n.bestFit.url != "" {
			return n.bestFit.url
		}
	case "object":
		attr = "data"
	case "video":
		attr = "poster"
	}
	v, _ := n.GetAttribute(attr)
	return v
}

// HasFallbackContent reports whether an <object> has content to show in place
// of its data: anything but white space and <param>s. Mirrors
// HTMLObjectElement::HasFallbackContent (core/html/html_object_element.cc:
// 140-153 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) HasFallbackContent() bool {
	return slices.ContainsFunc(n.Children, func(child *Node) bool {
		if child.Type == TextNode {
			return !isHTMLSpaceOnly(child.Text)
		}
		return !child.HasHTMLTagName("param")
	})
}

// FrameURL returns a frame element's url_ when no srcdoc stands before it:
// the src attribute stripped of leading and trailing HTML spaces
// (HTMLFrameElementBase::ParseAttribute kSrcAttr,
// core/html/html_frame_element_base.cc:131-133 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :114-116 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). PlugInURL is the same for a
// plug-in element.
func (n *Node) FrameURL() string {
	src, _ := n.GetAttribute("src")
	return stripLeadingAndTrailingHTMLSpaces(src)
}

// stripLeadingAndTrailingHTMLSpaces trims HTML ASCII whitespace. Mirrors
// WTF's StripLeadingAndTrailingHtmlSpaces.
func stripLeadingAndTrailingHTMLSpaces(s string) string {
	return strings.Trim(s, " \t\n\f\r")
}

// AltText returns the text an <img> represents when its image is not shown,
// and whether there is any: the alt attribute when present (even empty),
// else the title attribute. Mirrors HTMLImageElement::AltText
// (html_image_element.cc:434-443 @ d4ecdfed88f962439247c2ad36b8fe47805b1520);
// set=false is Blink's null String (neither attribute present).
func (n *Node) AltText() (text string, set bool) {
	if alt, ok := n.GetAttribute("alt"); ok {
		return alt, true
	}
	return n.GetAttribute("title")
}

// IsSemiReplacedElementTag returns true for form control elements that have
// intrinsic sizes but are NOT fully replaced: they must stretch when positioned
// absolutely with explicit insets and auto width/height (CSS Position §10.3.7).
// Per https://github.com/w3c/csswg-drafts/issues/6789, form controls are
// semi-replaced: they differ from fully-replaced elements (img, video, etc.)
// which never stretch. Mirrors Blink's exclusion of form controls from
// LayoutReplaced (they are LayoutButton, LayoutTextControl, LayoutFlexibleBox).
func IsSemiReplacedElementTag(tag string) bool {
	switch tag {
	case "input", "textarea", "select", "button":
		return true
	}
	return false
}

// IsReplacedOrFormControl reports whether n is a replaced element or a
// semi-replaced form control. Either kind is an atomic inline-level box
// whatever its display, never stretches an auto inline-size in a block
// container, and establishes a new formatting context. A <button> (a
// LayoutBlockFlow, html_button_element.cc:59-74 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), an input button, a range input and
// a text field are the form controls louis14 does not also lay out as replaced.
func IsReplacedOrFormControl(n *Node) bool {
	return n != nil && n.Type == ElementNode && (IsReplacedElement(n) || IsSemiReplacedElementTag(n.TagName))
}
