package layout

import (
	"cmp"
	"iter"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/layout/svg"
	"louis14/pkg/text"
)

// LayoutTreeBuilder constructs the layout tree from a DOM tree and
// computed styles. It wraps each DOM node in a LayoutInputNode, pre-filters
// display:none children, and (in Phase 1) generates anonymous block boxes.
//
// Mirrors Blink's LayoutTreeBuilderForNG.
type LayoutTreeBuilder struct {
	styles         map[*html.Node]*css.Style
	stylesheets    []*css.Stylesheet
	viewportWidth  float64
	viewportHeight float64

	// counterStyleMaps holds the author counter style map of each tree
	// scope, made on first use (findCounterStyle).
	counterStyleMaps *css.TreeScopeCounterStyleMaps

	// listItemOrdinals holds, for each display: contents list whose items
	// calcListItemOrdinalValue numbers, the ordinals of all its items,
	// calculated when the first one is asked for.
	listItemOrdinals map[*html.Node]listItemOrdinals

	// listItemTraversals counts the calls of listItemTraversalChildren, so
	// a test can bound the work of numbering a display: contents list.
	listItemTraversals int

	// fontConfig resolves font-family → font path for measuring the scaled
	// initial-letter font (CSS Inline Layout 3 §7.5.1). Zero-value is safe:
	// initial-letter sizing falls back to the cap-unit heuristic when no
	// usable font path / measured metric is available.
	fontConfig text.FontConfig

	// counterCtx is the Blink-faithful CountersAttachmentContext used
	// to resolve counter() / counters() in content and ::marker text.
	// One context is threaded through the single pre-order traversal
	// in buildNode, with EnterObject called after style resolution and
	// LeaveObject after recursing into children. See
	// pkg/css/counters_attachment_context.go.
	counterCtx *css.CountersAttachmentContext

	// hasScrollButtonRules: some rule names a ::scroll-button(), so an
	// element may have buttons and is asked (css.HasScrollButtonStyle).
	// Set by BuildLayoutTree.
	hasScrollButtonRules bool

	// topLayer holds the boxes of the elements rendered in the top layer and
	// of their ::backdrop pseudo-elements, which are the LayoutView's children
	// and not their DOM parent's, until the tree is built.
	topLayer map[*html.Node]*LayoutInputNode

	quoteDepth int // nesting depth for open-quote/close-quote

	// quoteDepthSaved is the stack of saved depths used to implement
	// CSS Contain 1 §3.3 style-containment for quotes. On entering a
	// style-contained element we push the current quoteDepth; on
	// leaving we restore it. This matches Blink's effect (the
	// contained subtree's quote nesting cannot escape the boundary)
	// without porting the full StyleContainmentScopeTree from
	// third_party/blink/renderer/core/css/style_containment_scope.cc
	// @ 4883d11fef — that tree exists for dynamic invalidation; for
	// our static layout pass, save/restore is sufficient because we
	// process quotes in document order in a single traversal.
	quoteDepthSaved []int
}

// BuildLayoutTree creates the layout tree rooted at the given DOM node.
func (b *LayoutTreeBuilder) BuildLayoutTree(root *html.Node) *LayoutInputNode {
	if b.counterCtx == nil {
		b.counterCtx = css.NewCountersAttachmentContext()
	}
	b.hasScrollButtonRules = css.HasScrollButtonRules(b.stylesheets)
	if scope := root.TreeScope(); scope != nil && !b.hasScrollButtonRules {
		b.hasScrollButtonRules = css.HasScrollButtonRules(css.ShadowTreeStylesheets(scope.GetDocument()))
	}
	b.topLayer = make(map[*html.Node]*LayoutInputNode)
	tree := b.buildNode(root)
	// The document element stays the first child of the LayoutView in the top
	// layer too.
	b.updateBackdrop(root, b.styles[root], nil)
	tree.topLayerChildren = b.topLayerInOrder(root)
	for _, child := range tree.topLayerChildren {
		child.topLayerDocumentElement = tree
	}
	for _, subtree := range append([]*LayoutInputNode{tree}, tree.topLayerChildren...) {
		b.normalizeTableSubtrees(subtree)
		b.normalizeRubySubtrees(subtree)
		b.wrapCombinedText(subtree)
		linkLayoutParents(subtree)
	}
	assignDOMIndices(tree)
	return tree
}

// topLayerInOrder returns the boxes built for the top layer in the order of
// the document's list, which is their order in the LayoutView: a box goes in
// before that of the next element in the list that has one
// (LayoutTreeBuilderForElement::NextLayoutObject, core/dom/
// layout_tree_builder.cc:70-81, and LayoutTreeBuilderTraversal::
// NextInTopLayer, core/dom/layout_tree_builder_traversal.cc:672-694 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *LayoutTreeBuilder) topLayerInOrder(root *html.Node) []*LayoutInputNode {
	if len(b.topLayer) == 0 {
		return nil
	}
	var boxes []*LayoutInputNode
	for _, element := range root.GetDocument().TopLayerElements() {
		boxes = appendNode(boxes, b.topLayer[element])
	}
	return boxes
}

// wrapCombinedText puts each run of text-combine-upright: all text in the
// subtree of node in an anonymous inline-block, the box Blink calls a
// LayoutTextCombine: the vertical line the text sits on places one atomic
// inline, and the text is set horizontally inside it (CSS Writing Modes 3
// §9.1). Consecutive text children share one box, and the text takes the
// box's style. Mirrors LayoutObject::AddChild (core/layout/
// layout_object.cc:722-751) and LayoutTextCombine::CreateAnonymous
// (core/layout/layout_text_combine.cc:31-44 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Blink wraps as each LayoutText is added; louis14 builds children slices
// bottom-up, so it wraps in one walk once the tree is built, which also
// reaches the text of pseudo-elements and ::first-letter. Text that is only
// collapsible white space is left unwrapped: Blink creates no layout object
// for most of it (Text::TextLayoutObjectIsNeeded, core/dom/text.cc:294-323),
// and louis14, which keeps it until white space is collapsed, cannot tell
// here which of it Blink keeps.
//
// Not ported: fitting text wider than the box into it, with a compressed
// font or a horizontal scale (InlineNode::AdjustFontForTextCombineUprightAll,
// core/layout/inline/inline_node.cc:2414-2460), and the box's own
// decorations and emphasis marks (TextCombinePainter, core/paint/
// text_combine_painter.cc).
func (b *LayoutTreeBuilder) wrapCombinedText(node *LayoutInputNode) {
	// An outside ::marker hangs off its list item, not among its children.
	if marker := node.ListMarkerBlockNodeIfListItem(); marker != nil {
		b.wrapCombinedText(marker)
	}
	if node.style == nil || node.isTextCombine || css.IsHorizontalTypographicMode(node.style) {
		for _, child := range node.children {
			b.wrapCombinedText(child)
		}
		return
	}
	// children is node's new list of children, nil until one is wrapped.
	var combine *LayoutInputNode
	var children []*LayoutInputNode
	for i, child := range node.children {
		switch {
		case !shouldBeTextCombineChild(node.style, child):
			b.wrapCombinedText(child)
			combine = nil
		case combine != nil:
			combine.addCombinedText(child)
			continue
		case !child.IsText() || !containsOnlyWhitespaceOrEmpty(child.DOMNode.Text):
			if children == nil {
				children = append(make([]*LayoutInputNode, 0, len(node.children)), node.children[:i]...)
			}
			combine = b.createAnonymousTextCombine(child.style)
			combine.addCombinedText(child)
			child = combine
		}
		if children != nil {
			children = append(children, child)
		}
	}
	if children != nil {
		node.children = children
	}
}

// addCombinedText puts child, text of the run n holds, in the box n. Text
// takes the box's style (LayoutObject::AddChild, layout_object.cc:726-729 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a <br> or <wbr>, an element
// here, keeps its inline style.
func (n *LayoutInputNode) addCombinedText(child *LayoutInputNode) {
	if child.IsText() {
		child.style = n.style
	}
	n.children = append(n.children, child)
}

// shouldBeTextCombineChild reports whether child, a child of a box of
// parentStyle in a vertical typographic mode, is text a LayoutTextCombine
// holds: text-combine-upright: all text in a vertical typographic mode
// itself. Mirrors LayoutTextCombine::ShouldBeParentOf (core/layout/
// layout_text_combine.h:142-149 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
// wrapCombinedText makes the parent's half of the test in
// LayoutObject::AddChild (layout_object.cc:730). A <br> and a <wbr> are
// LayoutTexts in Blink and elements here; they are text of the run too, and
// CollectInlines sets them as Blink does inside the box.
func shouldBeTextCombineChild(parentStyle *css.Style, child *LayoutInputNode) bool {
	if !child.IsText() && (child.DOMNode == nil || !isLineBreakElement(child.DOMNode)) {
		return false
	}
	return child.style != nil && child.style.GetTextCombineUpright() &&
		(child.style == parentStyle || !css.IsHorizontalTypographicMode(child.style))
}

// createAnonymousTextCombine returns the anonymous box for combined text of
// textStyle. Mirrors LayoutTextCombine::CreateAnonymous
// (layout_text_combine.cc:31-44 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *LayoutTreeBuilder) createAnonymousTextCombine(textStyle *css.Style) *LayoutInputNode {
	style := css.CreateAnonymousStyleWithDisplay(textStyle, string(css.DisplayInlineBlock))
	fontSize, _, _, _, _ := fontPropsFromStyle(textStyle)
	fontPath := resolvePrimaryFontPath(textStyle, b.fontConfig)
	ascent, descent := lineRelativeAscentDescent(fontSize, fontPath, b.fontConfig.Registry, false)
	css.AdjustStyleForTextCombine(style, ascent+descent)
	return &LayoutInputNode{style: style, isAnonymous: true, isTextCombine: true}
}

// isLineBreakElement reports whether node is a <br> or a <wbr>: elements
// here, LayoutTexts in Blink (LayoutBR, LayoutWordBreak).
func isLineBreakElement(node *html.Node) bool {
	return node.TagName == "br" || node.TagName == "wbr"
}

// layoutObjectDisplay returns the display of the layout object node makes.
// louis14 picks the layout algorithm from display, so an element that makes
// its own kind of object, whatever its computed style, gets that kind's
// display.
//
// A <br> or <wbr> always makes a text-like LayoutBR or LayoutWordBreak, so
// one blockified as a flex item still lays out as a line break inside the
// surrounding text run (HTMLBRElement::CreateLayoutObject, core/html/
// html_br_element.cc:64-68, and HTMLWBRElement::CreateLayoutObject,
// html_wbr_element.cc:41-43).
//
// A replaced element, a form control or a fieldset is never a table column:
// a form control with an appearance computes to inline-block
// (LayoutTheme::AdjustStyle, core/layout/layout_theme.cc:296-309) and the
// others make a block-level box of their own (HTMLImageElement::
// CreateLayoutObject, core/html/html_image_element.cc:517;
// HTMLButtonElement::CreateLayoutObject, core/html/forms/
// html_button_element.cc:59-74; HTMLFieldSetElement::CreateLayoutObject,
// core/html/forms/html_field_set_element.cc:223-225).
//
// A <foreignObject> always makes a LayoutSVGForeignObject, a block
// (SVGForeignObjectElement::CreateLayoutObject, core/svg/
// svg_foreign_object_element.cc:86-107). All @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func layoutObjectDisplay(node *html.Node, style *css.Style) css.DisplayType {
	display := style.GetDisplay()
	switch {
	case isLineBreakElement(node):
		return css.DisplayInline
	case node.HasSVGTagName("foreignobject"):
		return css.DisplayBlock
	case html.IsTextButton(node) || html.IsTextField(node):
		return css.TextButtonLayoutDisplay(display)
	case html.IsRangeInput(node):
		return css.RangeInputLayoutDisplay(display)
	case !isTableColumnDisplay(display):
		return display
	case isThemedFormControl(node, style):
		return css.DisplayInlineBlock
	case html.IsReplacedOrFormControl(node) || node.HasHTMLTagName("fieldset"):
		return css.DisplayBlock
	}
	return display
}

// layoutObjectStyle returns style with node's layoutObjectDisplay.
func layoutObjectStyle(node *html.Node, style *css.Style) *css.Style {
	display := layoutObjectDisplay(node, style)
	if display == style.GetDisplay() {
		return style
	}
	style = style.Clone()
	style.Set("display", string(display))
	return style
}

// withoutSizingProperties returns the style of a <foreignObject> without its
// sizing properties: the box is the one the SVG layout gives it
// (SVGRootAlgorithm.foreignObjectLayout), which Blink's layout takes as it is
// (ComputeInlineSizeForFragment and ComputeInitialBlockSizeForFragment return
// the constraint space's fixed size, core/layout/length_utils.cc:601-607,
// 929-938 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and louis14's still
// limits.
func withoutSizingProperties(style *css.Style) *css.Style {
	style = style.Clone()
	for _, property := range []string{"width", "height", "min-width", "min-height", "max-width", "max-height"} {
		delete(style.Properties, property)
	}
	return style
}

// isThemedFormControl reports whether node is a form control that the theme
// draws: one of the elements whose `appearance: auto` has an effect, but for
// an image or file <input>, and whose appearance is not none.
func isThemedFormControl(node *html.Node, style *css.Style) bool {
	if node.NamespaceURI() != html.XHTMLNamespaceURI {
		return false
	}
	switch node.TagName {
	case "input":
		if t := html.InputTypeName(node); t == "image" || t == "file" {
			return false
		}
	case "button", "select", "textarea", "meter", "progress":
	default:
		return false
	}
	return style.HasAppearance()
}

// canHaveGeneratedChildren reports whether node's box can have a ::before,
// ::after or ::first-letter: an input button's and a text field's cannot.
// Mirrors CanHaveGeneratedChildren (core/layout/generated_children.h:18-35 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Not ported:
// textareas and menu lists, which are replaced here.
func canHaveGeneratedChildren(node *html.Node) bool {
	return takesLayoutChildren(node) && !html.IsTextButton(node) && !html.IsTextField(node)
}

// canHaveFirstLine reports whether ::first-line rules apply to the box of node
// with style: it is a block container, and not an input button or a text field,
// which are TextControlElements. Mirrors LayoutObject::CanHaveFirstLineOrLetter
// (core/layout/layout_object.cc:4842-4854 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func canHaveFirstLine(node *html.Node, style *css.Style) bool {
	return isBlockContainerStyle(style) && !html.IsTextButton(node) && !html.IsTextField(node)
}

// isTextLayoutObjectNeeded reports whether text, a child of parent whose box
// has parentStyle, makes a layout object. An empty text makes none, and
// neither does white space as the whole label of an input button unless its
// breaks are preserved. Mirrors Text::TextLayoutObjectIsNeeded
// (core/dom/text.cc:279-325 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the
// white space it leaves out elsewhere is dropped later here.
func isTextLayoutObjectNeeded(text, parent *html.Node, parentStyle *css.Style) bool {
	if text.Text == "" && text.RawText == "" {
		return false
	}
	return !html.IsTextButton(parent) || !containsOnlyWhitespaceOrEmpty(text.Text) ||
		whiteSpacePreservesBreaks(parentStyle.GetWhiteSpace())
}

// canHaveChildren reports whether a layout object with parentStyle can have any
// child (LayoutObject::CanHaveChildren, core/layout/layout_object.h:531, and
// LayoutTableColumn's, core/layout/table/layout_table_column.h:106 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a table column cannot.
func canHaveChildren(parentStyle *css.Style) bool {
	return parentStyle == nil || parentStyle.GetDisplay() != css.DisplayTableColumn
}

// isChildAllowed reports whether a layout object with display childDisplay
// can be a child of one with parentStyle: a table column has no children and
// a column group only columns. A child that is not allowed makes no layout
// object, so it does not count either. Mirrors LayoutTableColumn::
// CanHaveChildren and IsChildAllowed (core/layout/table/
// layout_table_column.cc:118-129 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isChildAllowed(parentStyle *css.Style, childDisplay css.DisplayType) bool {
	if parentStyle != nil && parentStyle.GetDisplay() == css.DisplayTableColumnGroup {
		return childDisplay == css.DisplayTableColumn
	}
	return canHaveChildren(parentStyle)
}

// adjustPseudoElementStyle runs StyleAdjuster on a pseudo-element's style, with
// the computed style of its layout parent, and reports whether its layout
// object can be a child of the one with layoutParentObjectStyle.
func adjustPseudoElementStyle(pseudoStyle, layoutParentStyle, layoutParentObjectStyle *css.Style) bool {
	css.AdjustComputedStyle(nil, pseudoStyle, layoutParentStyle)
	return isChildAllowed(layoutParentObjectStyle, pseudoStyle.GetDisplay())
}

// layoutParentObjectStyle returns the style of the layout object, which may
// not be built yet, that the children of element parent are in. A display:
// contents element has none: it is that of the nearest ancestor with another
// display. nil if there is no such ancestor.
func (b *LayoutTreeBuilder) layoutParentObjectStyle(parent *html.Node) *css.Style {
	for ; parent != nil; parent = html.LayoutTreeBuilderTraversalParent(parent) {
		style := b.styles[parent]
		if style == nil {
			break
		}
		if style.GetDisplay() != css.DisplayContents {
			return layoutObjectStyle(parent, style)
		}
	}
	return nil
}

// linkLayoutParents sets every node's parent link once the tree's children
// lists are final (the normalize passes above rewrite them). no Blink
// analog: Blink's LayoutObject::AddChild links parent and siblings as the
// tree is built; louis14 builds children slices bottom-up and links after.
func linkLayoutParents(n *LayoutInputNode) {
	n.adoptChildren()
	for _, c := range n.children {
		linkLayoutParents(c)
	}
}

// normalizeTableSubtrees walks the built layout tree and applies the
// downward half of CSS 2.1 §17.2.1 anonymous-table-box generation (rules
// 1-2: wrap misparented children of a table / row-group / row) inside every
// real table / inline-table subtree. The upward half (rule 3, "generate
// missing parents": a table part outside its table level gets an anonymous
// table, as Blink LayoutObject::AddChild does at layout_object.cc:715-728 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520) runs earlier, per child list in
// buildNode (generateMissingTableParents), which also fills each anonymous
// table it creates, so this pass only fixes up authored tables. It walks the
// whole tree: wrapAnonymousTableBoxes stops at a table's cells and
// captions, and tables nested in them need fixing up too.
func (b *LayoutTreeBuilder) normalizeTableSubtrees(node *LayoutInputNode) {
	if node == nil {
		return
	}
	if s := node.Style(); s != nil && !node.IsAnonymous() {
		switch s.GetDisplay() {
		case css.DisplayTable, css.DisplayInlineTable:
			node.children = b.wrapAnonymousTableBoxes(node.children, s)
		}
	}
	for _, c := range node.children {
		b.normalizeTableSubtrees(c)
	}
}

// normalizeRubySubtrees walks the built layout tree and generates, for
// each `display: block ruby` element, the `LayoutRubyAsBlock` two-box
// structure: the principal box stays block-level (its display is rewritten
// in place to `block`) and its original children move under a single
// anonymous child whose display is `ruby`. Mirrors Blink
// `core/layout/layout_ruby_as_block.{h,cc}` @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. Inlinification of a ruby's
// children (css-ruby-1 #anon-gen-inlinize) is already in their computed
// styles (css.AdjustStyleForDisplay).
func (b *LayoutTreeBuilder) normalizeRubySubtrees(node *LayoutInputNode) {
	if node == nil {
		return
	}
	if s := node.Style(); s != nil && s.GetDisplay() == css.DisplayBlockRuby {
		b.wrapBlockRubyAsTwoBox(node)
	}
	for _, c := range node.children {
		b.normalizeRubySubtrees(c)
	}
}

// wrapBlockRubyAsTwoBox rewrites a `display: block ruby` node into
// Blink's `LayoutRubyAsBlock` two-box model: the principal box keeps
// the element identity but is now `display: block`, and the original
// in-flow children move under a single new anonymous child whose
// display is `ruby`. Border/padding/margin remain on the principal
// block; the anonymous inline ruby gets the anonymous-box style built
// from the principal box (inherited properties such as text-align and font,
// plus unicode-bidi and applied decorations) via
// CreateAnonymousStyleWithDisplay, as Blink's LayoutRubyAsBlock::AddChild
// does (core/layout/layout_ruby_as_block.cc:28 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func (b *LayoutTreeBuilder) wrapBlockRubyAsTwoBox(node *LayoutInputNode) {
	if node == nil || node.style == nil {
		return
	}
	// Rewrite the principal box's display to `block`. Cloning avoids
	// mutating a Style that other layout-tree branches might share
	// (e.g. when the same DOM element is referenced from a
	// pseudo-element style cache).
	principal := node.style.Clone()
	principal.Set("display", "block")
	node.style = principal

	// Original children become the children of a single anonymous
	// inline `display:ruby` box.
	anon := &LayoutInputNode{
		style:       css.CreateAnonymousStyleWithDisplay(node.style, string(css.DisplayRuby)),
		children:    node.children,
		isAnonymous: true,
	}
	node.children = []*LayoutInputNode{anon}
}

// assignDOMIndices assigns a monotonically increasing pre-order index to each
// LayoutInputNode. This ensures correct paint ordering when out-of-flow
// children propagate to ancestor boxes (CSS 2.1 Appendix E tree order).
func assignDOMIndices(root *LayoutInputNode) {
	index := 0
	var walk func(n *LayoutInputNode)
	walk = func(n *LayoutInputNode) {
		n.DOMIndex = index
		index++
		for child := range n.childrenAndTopLayer() {
			walk(child)
		}
	}
	walk(root)
}

// takesLayoutChildren reports whether node's box can have children from the
// document. An HTML <iframe> takes none: LayoutReplaced::CanHaveChildren is
// false (core/layout/layout_replaced.h:70-73). LayoutMedia takes only its own
// controls, text track container and interstitials (LayoutMedia::
// IsChildAllowed, core/layout/layout_media.cc:55-94), so an <audio> or <video>
// takes none either. Both @ feb46ee808abee961e9321277b70b55697d3f8ad. Such a
// box has no ::before, ::after or ::marker for the same reason.
//
// Not ported: <canvas>, which takes none either (layout_html_canvas.h:98-102 @
// the same). Focus and the loading of a frame in its fallback content still
// go by boxes here.
func takesLayoutChildren(node *html.Node) bool {
	if !node.IsHTMLElement() {
		return true
	}
	switch node.TagName {
	case "audio", "video", "iframe":
		return false
	}
	return true
}

// buildNode recursively wraps a DOM node and its children.
func (b *LayoutTreeBuilder) buildNode(node *html.Node) *LayoutInputNode {
	style := b.styles[node]
	if style != nil {
		style = layoutObjectStyle(node, style)
		if node.HasSVGTagName("foreignobject") {
			style = withoutSizingProperties(style)
		}
	}

	lin := &LayoutInputNode{
		DOMNode: node,
		style:   style,
	}

	// Text nodes are leaf nodes — no children to process.
	if node.Type == html.TextNode {
		return lin
	}

	// CSS Lists 3 §counter-properties: enter the counter scope for
	// this element. EnterObject resolves the element's counter-reset
	// and counter-increment directives via the Blink-faithful
	// CountersAttachmentContext (see pkg/css/counters_attachment_context.go).
	// Pre-order traversal: must run BEFORE recursing into children so
	// the children see this element's counter directives in scope.
	// LeaveObject is invoked after children are built (below).
	//
	// CSS Contain 1 §3.3 style containment: the contained element's
	// own counter directives apply to the OUTER scope (so ::before /
	// ::after can read them), then a sentinel is pushed before
	// descending into real descendants. Quote nesting depth is
	// save/restored across the boundary so changes inside don't leak
	// out. Counter sentinel push/pop lives in EnterObject /
	// LeaveObject; quote save/restore lives here because quotes are
	// emitted by the layout-tree builder (open-quote / close-quote
	// resolution in createPseudoElement), not by the counter context.
	if style != nil {
		// For reversed(name) counter-resets without an explicit integer,
		// compute the auto-count initial value before EnterObject so the
		// counter context can use it. Mirrors Blink CounterNode::CountUsage()
		// in counter_node.cc @ 4883d11fef.
		b.precomputeReversedCounterInitials(node, style)
		// CSS Lists 3 §6.1 implicit list-item decrement for reversed counters.
		// When the list-item counter this element updates is reversed and it is
		// display:list-item, apply an implicit counter-increment: list-item -1
		// UNLESS:
		//   (a) the element has an explicit counter-increment on list-item
		//       (Blink DetermineCounterTypeAndValue: explicit replaces implicit), OR
		//   (b) the element has counter-reset: reversed(list-item) WITHOUT an
		//       explicit integer (auto-count form). In that case, computeReversedCounterInitial
		//       computed initial = -(sum + last) where "last" already encodes the -1
		//       that this element WOULD contribute as a list-item. The auto-initial
		//       is chosen so the element reads the right value directly; applying -1
		//       again would double-count it. Counters with an explicit integer initial
		//       (e.g. reversed(list-item) 10) DO get the -1 applied.
		//
		// The implicit step is applied via UpdateCounterValue inside EnterObject,
		// after the element's own directives and before any style-containment
		// boundary, so a style-contained list item still steps the outer list.
		var listItemStep func()
		if disp := style.GetDisplay(); disp == css.DisplayListItem || disp == css.DisplayInlineListItem {
			listItemStep = func() { b.applyImplicitListItemStep(node, style) }
		}
		b.counterCtx.EnterObject(node, style, listItemStep)
		defer b.counterCtx.LeaveObject(node, style)

		if style.ShouldApplyStyleContainment() {
			b.quoteDepthSaved = append(b.quoteDepthSaved, b.quoteDepth)
			defer func() {
				n := len(b.quoteDepthSaved)
				b.quoteDepth = b.quoteDepthSaved[n-1]
				b.quoteDepthSaved = b.quoteDepthSaved[:n-1]
			}()
		}
	}

	if !takesLayoutChildren(node) {
		return lin
	}

	// Build layout children, filtering out display:none and non-layout nodes.
	var rawChildren []*LayoutInputNode

	// CSS Pseudo-4 §4.2: generate the ::marker pseudo-element for every
	// list item. An inside marker is inserted as the first in-flow child
	// (before ::before, per CSS Pseudo-4 ordering: marker, before,
	// children, after). An outside marker is NOT an in-flow child — it is
	// reachable only through lin.markerNode / ListMarkerBlockNodeIfListItem,
	// and the block layout algorithm's UnpositionedListMarker carry/claim
	// protocol owns its placement (Blink BlockNode::
	// ListMarkerBlockNodeIfListItem feeding BlockLayoutAlgorithm,
	// bla.cc:319-327 @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	if style != nil && style.IsListItemDisplay() {
		if markerNode := b.createMarkerPseudoElement(node, style); markerNode != nil {
			lin.markerNode = markerNode
			if !markerNode.MarkerIsOutside {
				rawChildren = append(rawChildren, markerNode)
			}
		}
	}

	// CSS 2.1 §12.1: Generate ::before pseudo-element.
	if beforeNode := b.createPseudoElement(node, style, b.styles[node], style, "before"); beforeNode != nil {
		rawChildren = append(rawChildren, unboxPseudoIfContents(beforeNode)...)
	}

	// An <img> showing fallback content lays out its alt-text shadow tree
	// where DOM children go (HTMLImageElement::SetLayoutDisposition builds
	// it on kFallbackContent, html_image_element.cc:1153-1162 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520).
	if style != nil && node.TagName == "img" && node.LayoutDisposition == html.LayoutDispositionFallbackContent {
		rawChildren = append(rawChildren, b.createAltTextShadowTree(node, style))
	}

	// A list-box <select> has one manually-assigned slot that takes only
	// option / optgroup / hr / span / div children; any other child is not
	// in the flat tree and gets no layout object
	// (ListBoxSelectType::ManuallyAssignSlots, select_type.cc:2002-2033 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A menulist slots every
	// child into its picker (MenuListSelectType::ManuallyAssignSlots,
	// :668-729), so it is not filtered here. The two predicates are ORed
	// exactly as Blink does at :2022-2023 (the customizable set subsumes
	// the base set).
	isListBoxSelect := node.TagName == "select" && node.NamespaceURI() == html.XHTMLNamespaceURI &&
		!node.UsesMenuList()

	// The children are those of the flat tree: a shadow host's shadow tree,
	// a slot's assigned nodes (Element::AttachLayoutTree,
	// core/dom/element.cc:4706-4718, and HTMLSlotElement::
	// AttachLayoutTreeForSlotChildren, core/html/html_slot_element.cc:
	// 410-414, both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	filter := newSVGChildFilter(node, computedStyleResolver(b.styles))
	for _, child := range html.FlatTreeTraversalChildrenOf(node) {
		if isListBoxSelect && !html.CanAssignToSelectSlot(child) && !html.CanAssignToCustomizableSelectSlot(child) {
			continue
		}
		switch child.Type {
		case html.TextNode:
			if !isChildAllowed(style, css.DisplayInline) || !isTextLayoutObjectNeeded(child, node, style) {
				continue
			}
			// Other text nodes participate in layout (whitespace handled later).
			rawChildren = append(rawChildren, &LayoutInputNode{
				DOMNode: child,
				style:   style, // text inherits parent's style
			})

		case html.ElementNode:
			childStyle := b.layoutChildStyle(&filter, node, child)
			if childStyle == nil {
				continue
			}
			// CSS Display 3 §3.2 `display: contents`: the element generates
			// no box; its children participate in layout as if they were
			// direct children of its parent. Inherited properties on the
			// contents element still propagate to children — that already
			// happened during the style cascade (children's computed styles
			// were resolved with the contents element as DOM parent). Here
			// we simply expand the contents element's own children into the
			// current layout-child list, recursing through nested contents.
			// ::before/::after on the contents element are also generated;
			// see expandContentsChildren. Mirrors Blink's
			// LayoutObjectIsNeeded() returning false for display:contents
			// (core/dom/element.cc:4226-4229 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			if childStyle.GetDisplay() == css.DisplayContents {
				// Elements that cannot unbox already computed to
				// display:none (css.AdjustStyleForHTMLElement /
				// AdjustStyleForSvgElement).
				rawChildren = append(rawChildren, b.expandContentsChildren(child, style)...)
				continue
			}
			rawChildren = b.appendElementWithSiblingPseudoElements(rawChildren, child, childStyle, style)

		default:
			// Skip comment nodes, doctype, etc.
			continue
		}
	}

	// CSS 2.1 §12.1: Generate ::after pseudo-element.
	if afterNode := b.createPseudoElement(node, style, b.styles[node], style, "after"); afterNode != nil {
		rawChildren = append(rawChildren, unboxPseudoIfContents(afterNode)...)
	}

	// CSS 2.1 §17.2.1 rule 3: wrap misparented table parts in an anonymous
	// table before block-in-inline wrapping and anonymous-block generation
	// classify the children, so they see a block-level table (or an
	// inline-level inline-table) as Blink's AddChild produces.
	rawChildren = b.generateMissingTableParents(rawChildren, style)

	// A block-level box inside an inline box becomes block-in-inline
	// (LayoutInline::AddChildAsBlockInInline).
	b.wrapBlockInInlineChildren(rawChildren, style)

	// CSS 2.1 §12.2: Apply ::first-letter pseudo-element styling.
	rawChildren = b.applyFirstLetterSplit(rawChildren, node, style)

	// CSS Pseudo-Elements §3: Compute ::first-line pseudo-element style.
	b.computeFirstLineStyle(lin, node, style)

	// CSS 2.1 §9.2.1.1: If a block container has both inline-level and
	// block-level children, generate anonymous block boxes around consecutive
	// runs of inline-level children.
	// A fieldset container holds its rendered legend and an anonymous
	// fieldset content box with the rest (LayoutFieldset::AddChild,
	// layout_fieldset.cc:32-56 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if IsFieldsetContainerElement(node, style) {
		lin.children = b.buildFieldsetChildren(lin, rawChildren)
	} else if html.IsRangeInput(node) {
		// A flex box, but an inline ::before or ::after is blockified only by
		// the computed display (createPseudoElement). One left inline gets an
		// anonymous block (LayoutBlock::AddChild, core/layout/
		// layout_block.cc:210-226 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		lin.children = b.wrapInlineRuns(rawChildren, style)
	} else {
		lin.children = b.maybeWrapAnonymousBlocks(rawChildren, style)
	}

	// Also style the descendant blocks that start with this block's first line.
	if lin.FirstLineStyle != nil {
		b.propagateFirstLineToFirstInFlowBlock(lin, node)
	}

	return lin
}

// propagateFirstLineToFirstInFlowBlock resolves the ::first-line rules of
// origin for the blocks that start with its first formatted line, each with its
// own style as the inheritance parent; block is origin's box or one of those. A
// block with rules of its own keeps them and ends the walk, so the nearest
// rules win, and only a block container takes them or hands them on. Blink
// walks the other way, from a block up LayoutBlock::FirstLineStyleParentBlock
// to the first with rules (LayoutObject::FirstLineStyleWithoutFallback,
// core/layout/layout_object.cc:4894-4920 @
// feb46ee808abee961e9321277b70b55697d3f8ad; core/layout/layout_block.cc:454-484
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *LayoutTreeBuilder) propagateFirstLineToFirstInFlowBlock(block *LayoutInputNode, origin *html.Node) {
	for _, child := range block.children {
		if child == nil {
			continue
		}
		// Skip out-of-flow / floats — they don't host the first formatted
		// line of the ancestor's block-flow.
		if isOutOfFlowOrFloat(child) {
			continue
		}
		// Whitespace-only text between block siblings is normally collapsed
		// out before paint (CSS 2.1 §9.2.2.1). It does not consume the first
		// formatted line. Skip it for first-line propagation so we keep
		// walking to the actual first in-flow block child.
		if child.IsText() {
			if containsOnlyWhitespaceOrEmpty(child.TextContent()) {
				continue
			}
			// Non-whitespace inline content lives directly in this block:
			// the first line is this block's responsibility, no further
			// propagation needed.
			return
		}
		s := child.Style()
		if s == nil {
			continue
		}
		if !isBlockLevel(child) {
			// Inline-level element in this block-flow: the first line is
			// in this block container's own inline-layout pass.
			return
		}
		// Only the FIRST in-flow block child can carry the ancestor's
		// first formatted line.
		if child.FirstLineStyle == nil && canHaveFirstLine(child.DOMNode, s) {
			child.FirstLineStyle = b.resolveFirstLineStyle(origin, s)
			b.propagateFirstLineToFirstInFlowBlock(child, origin)
		}
		return
	}
}

// resolveFirstLineStyle computes node's ::first-line rules with parentStyle as
// the inheritance parent: node's own style, or that of a block which takes the
// rules from it.
func (b *LayoutTreeBuilder) resolveFirstLineStyle(node *html.Node, parentStyle *css.Style) *css.Style {
	return css.ComputePseudoElementStyle(
		node, "first-line", b.stylesheets,
		b.viewportWidth, b.viewportHeight, parentStyle,
	)
}

// unboxPseudoIfContents implements CSS Display 3 §3 for pseudo-elements:
// if a generated ::before / ::after pseudo has computed `display: contents`,
// its own box is suppressed and its content participates in layout as if
// directly attached to the originating element's effective parent. The
// children have already been resolved against the pseudo's style by
// createPseudoElement, so we can simply expose them.
//
// Tested by display-contents-before-after-002.html (the pseudo has
// `display: contents; border: 100px solid red`; the border must NOT be
// rendered) and display-contents-before-after-003.html (flex item
// membership of the pseudo's text content).
func unboxPseudoIfContents(pseudo *LayoutInputNode) []*LayoutInputNode {
	if pseudo == nil {
		return nil
	}
	if pseudo.style != nil && pseudo.style.GetDisplay() == css.DisplayContents {
		return pseudo.children
	}
	return []*LayoutInputNode{pseudo}
}

// expandContentsChildren returns the layout-tree children produced by a
// `display: contents` element. Per CSS Display 3 §3.2 the contents element
// itself generates no box; its DOM children participate in layout as if
// they were direct children of the contents element's parent. Its
// `::before` and `::after` pseudo-elements DO generate boxes, and they
// appear as the contents element's first and last children in the
// effective layout tree (CSS Display 3 §3 — the contents element is
// "replaced in the box tree by its contents (including pseudo-elements
// such as `::before` and `::after`)").
//
// Inherited properties on the contents element still propagate: text
// children use the contents element's computed style as their style
// source (just as they would if a box existed for it), and element
// children already had their computed styles resolved against the
// contents element as their DOM parent during the cascade — so
// `b.buildNode(elementChild)` produces the right computed style without
// any extra plumbing.
//
// Nested `display: contents` elements expand recursively. Display:none
// children are filtered out, matching the main buildNode loop.
//
// Counter / quote scopes: the contents element participates in the
// counter scope tree (the CountersAttachmentContext tracks it as a
// "display:contents" node so RemoveStaleCounters can walk through it,
// see pkg/css/counters_attachment_context.go). We Enter/Leave the
// scope around its expansion so any `counter-reset` / `counter-increment`
// on the contents element is honored by its ::before/::after content().
//
// Mirrors Blink's behavior in `LayoutTreeBuilderForElement` where a
// display:contents element is not given a LayoutObject; its children
// (and its pseudo-elements) are attached to the grandparent. See
// third_party/blink/renderer/core/dom/layout_tree_builder.cc and
// third_party/blink/renderer/core/dom/element.cc::LayoutObjectIsNeeded
// at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
//
// layoutParentStyle is the style of the box the expanded children attach
// to (Blink's AttachContext::parent): the nearest ancestor that is not
// display:contents. Text children whose contents-element style differs
// from it in an inherited property get an anonymous inline wrapper; see
// createTextLayoutObjectForDisplayContents.
func (b *LayoutTreeBuilder) expandContentsChildren(contents *html.Node, layoutParentStyle *css.Style) []*LayoutInputNode {
	contentsStyle := b.styles[contents]
	var out []*LayoutInputNode

	// Make the contents element known to the counter context, which skips
	// it when it looks for a counter's layout parent. Its own counter
	// properties do nothing: it has no box (EnterObject).
	if contentsStyle != nil {
		b.counterCtx.EnterObject(contents, contentsStyle, nil)
		defer b.counterCtx.LeaveObject(contents, contentsStyle)
	}

	// CSS 2.1 §12.1 / CSS Display 3 §3: generate ::before for the contents
	// element. The pseudo-element belongs to the contents element and lives
	// at the contents element's slot in the effective box tree.
	if beforeNode := b.createPseudoElement(contents, contentsStyle, layoutParentStyle, layoutParentStyle, "before"); beforeNode != nil {
		out = append(out, unboxPseudoIfContents(beforeNode)...)
	}

	filter := newSVGChildFilter(contents, computedStyleResolver(b.styles))
	for _, child := range html.FlatTreeTraversalChildrenOf(contents) {
		switch child.Type {
		case html.TextNode:
			if !isChildAllowed(layoutParentStyle, css.DisplayInline) {
				continue
			}
			out = append(out, createTextLayoutObjectForDisplayContents(child, contentsStyle, layoutParentStyle))
		case html.ElementNode:
			childStyle := b.layoutChildStyle(&filter, contents, child)
			if childStyle == nil {
				continue
			}
			if childStyle.GetDisplay() == css.DisplayContents {
				// Elements that cannot unbox already computed to
				// display:none (css.AdjustStyleForHTMLElement /
				// AdjustStyleForSvgElement).
				out = append(out, b.expandContentsChildren(child, layoutParentStyle)...)
				continue
			}
			out = b.appendElementWithSiblingPseudoElements(out, child, childStyle, layoutParentStyle)
		default:
			// Skip comment nodes, doctype, etc.
			continue
		}
	}

	// CSS 2.1 §12.1: generate ::after for the contents element.
	if afterNode := b.createPseudoElement(contents, contentsStyle, layoutParentStyle, layoutParentStyle, "after"); afterNode != nil {
		out = append(out, unboxPseudoIfContents(afterNode)...)
	}

	return out
}

// isSVGChildAllowed reports whether child, when it is an SVG element, can have
// a layout object under its flat-tree parent. One other than <svg> needs an SVG
// parent (SVGElement::LayoutObjectIsNeeded, core/svg/svg_element.cc:873-880 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) that takes SVG children. A child
// that is not allowed has no layout object, and neither does its content.
func isSVGChildAllowed(parent, child *html.Node) bool {
	return !child.IsSVGElement() || child.TagName == "svg" ||
		(parent.IsSVGElement() && svg.TakesSVGChildren(parent.TagName))
}

// layoutChildStyle returns the style of the element child, the next one of
// parent in the flat tree, or nil if neither it nor its content has a layout
// object there: conditional processing or its parent leaves it out
// (allowsChildNode, isSVGChildAllowed), or it is display: none. A display:
// contents child has none itself, but its children may: its style is returned.
func (b *LayoutTreeBuilder) layoutChildStyle(filter *svg.ChildFilter, parent, child *html.Node) *css.Style {
	allowed := allowsChildNode(filter, child) && isSVGChildAllowed(parent, child)
	if style := b.styles[child]; allowed && style != nil && style.GetDisplay() != css.DisplayNone {
		return style
	}
	return nil
}

// layoutElementChildren yields the element children of parent in the flat tree
// that layoutChildStyle does not leave out, with their styles, for what counts
// elements without building them.
func (b *LayoutTreeBuilder) layoutElementChildren(parent *html.Node) iter.Seq2[*html.Node, *css.Style] {
	return func(yield func(*html.Node, *css.Style) bool) {
		if !takesLayoutChildren(parent) {
			return
		}
		filter := newSVGChildFilter(parent, computedStyleResolver(b.styles))
		for _, child := range html.FlatTreeTraversalChildrenOf(parent) {
			if child.Type != html.ElementNode {
				continue
			}
			if style := b.layoutChildStyle(&filter, parent, child); style != nil && !yield(child, style) {
				return
			}
		}
	}
}

// createTextLayoutObjectForDisplayContents returns the layout node for a
// text child of a display:contents element. The text takes the contents
// element's style (its DOM parent's). When that style differs from the
// layout parent's in an inherited property, the text is wrapped in an
// anonymous inline box carrying the contents element's inherited
// properties, and the text takes the wrapper's style: "the layout code
// expects the LayoutObject parent of text nodes to have the same inherited
// properties". Mirrors Blink's LayoutTreeBuilderForText::CreateLayoutObject
// with CreateInlineWrapperStyleForDisplayContentsIfNeeded and
// CreateInlineWrapperForDisplayContentsIfNeeded
// (core/dom/layout_tree_builder.cc:151-203 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Collapsible-whitespace-only text is left unwrapped. Blink creates no
// layout object at all for most such text (Text::TextLayoutObjectIsNeeded,
// core/dom/text.cc:294-323 @ a9f50e52), but louis14 keeps it for
// whitespace collapsing later and cannot evaluate that function's
// previous-in-flow test here. Leaving it bare keeps the flex/grid/table
// whitespace-dropping rules, which look for text nodes, working. The text
// still carries the contents element's style; only ::first-line on such a
// space differs from Blink.
func createTextLayoutObjectForDisplayContents(textNode *html.Node, contentsStyle, layoutParentStyle *css.Style) *LayoutInputNode {
	text := &LayoutInputNode{DOMNode: textNode, style: contentsStyle}
	if contentsStyle == nil || layoutParentStyle == nil || containsOnlyWhitespaceOrEmpty(textNode.Text) {
		return text
	}
	wrapperStyle := css.CreateInheritedDisplayContentsStyleIfNeeded(contentsStyle, layoutParentStyle)
	if wrapperStyle == nil {
		return text
	}
	text.style = wrapperStyle
	return &LayoutInputNode{
		style:       wrapperStyle,
		children:    []*LayoutInputNode{text},
		isAnonymous: true,
	}
}

// joinsTextRun reports whether a non-text child of a flex or grid
// container joins the surrounding run of text in one anonymous block item:
// a <br> (Blink's LayoutBR is a LayoutText subclass), an anonymous inline
// box such as the display:contents text wrapper, or the box of combined text
// (wrapCombinedText), which Blink creates inside that block. Every other element child
// was blockified by css.AdjustStyleForDisplay. Mirrors Blink's
// LayoutBlock::AddChild, which puts any inline child of a block with block
// children into the preceding anonymous block flow or a new one
// (core/layout/layout_block.cc:210-227 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func joinsTextRun(child *LayoutInputNode) bool {
	if child.DOMNode != nil && child.DOMNode.TagName == "br" {
		return true
	}
	if child.IsTextCombine() {
		return true
	}
	return child.IsAnonymous() && child.Style() != nil && child.Style().GetDisplay() == css.DisplayInline
}

// isProperTableChild reports whether a child is a proper table child per
// CSS 2.1 §17.2.1: a caption, a row group, a column or a column group.
func isProperTableChild(c *LayoutInputNode) bool {
	s := c.Style()
	if s == nil {
		return false
	}
	switch s.GetDisplay() {
	case css.DisplayTableCaption, css.DisplayTableRowGroup,
		css.DisplayTableHeaderGroup, css.DisplayTableFooterGroup,
		css.DisplayTableColumn, css.DisplayTableColumnGroup:
		return true
	}
	return false
}

// isProperRowGroupChild reports whether a child is a proper row-group child
// per CSS 2.1 §17.2.1 (only table-row).
func isProperRowGroupChild(c *LayoutInputNode) bool {
	s := c.Style()
	if s == nil {
		return false
	}
	return s.GetDisplay() == css.DisplayTableRow
}

// isProperRowChild reports whether a child is a proper row child per
// CSS 2.1 §17.2.1 (only table-cell).
func isProperRowChild(c *LayoutInputNode) bool {
	s := c.Style()
	if s == nil {
		return false
	}
	return s.GetDisplay() == css.DisplayTableCell
}

// wrapAnonymousTableBoxes applies CSS 2.1 §17.2.1 anonymous table-box
// generation to a parent's children. Mirrors Blink's
// LayoutTable::AddChild / LayoutTableSection::AddChild /
// LayoutTableRow::AddChild: runs of stray children collapse into a single
// anonymous wrapper (one wrapper per run, not one per child), and the
// wrapper's children are recursively wrapped for the next table level so
// e.g. a bare block directly inside a <table> becomes
// anon-row-group → anon-row → anon-cell → <block>.
//
// Whitespace-only stray runs are discarded: text between table-internal
// boxes is not content (CSS 2.1 §17.2.1 "Anonymous table objects" note).
func (b *LayoutTreeBuilder) wrapAnonymousTableBoxes(
	children []*LayoutInputNode, parentStyle *css.Style,
) []*LayoutInputNode {
	if parentStyle == nil || len(children) == 0 {
		return children
	}

	var accepts func(*LayoutInputNode) bool
	var wrapperDisplay css.DisplayType
	switch parentStyle.GetDisplay() {
	case css.DisplayTable, css.DisplayInlineTable:
		accepts = isProperTableChild
		wrapperDisplay = css.DisplayTableRowGroup
	case css.DisplayTableRowGroup, css.DisplayTableHeaderGroup,
		css.DisplayTableFooterGroup:
		accepts = isProperRowGroupChild
		wrapperDisplay = css.DisplayTableRow
	case css.DisplayTableRow:
		accepts = isProperRowChild
		wrapperDisplay = css.DisplayTableCell
	default:
		return children
	}

	var result []*LayoutInputNode
	var stray []*LayoutInputNode

	flush := func() {
		if len(stray) == 0 {
			return
		}
		// Drop whitespace-only stray runs (non-content text between table
		// elements). Non-text or non-whitespace content must generate boxes.
		allWS := true
		for _, c := range stray {
			if !c.IsText() || !containsOnlyWhitespaceOrEmpty(c.TextContent()) {
				allWS = false
				break
			}
		}
		if allWS {
			stray = nil
			return
		}
		wrapperStyle := css.CreateAnonymousStyleWithDisplay(parentStyle, string(wrapperDisplay))
		// Recurse so the wrapper's own level is normalized too. A cell is no
		// table level but a block container, whose children are normalized
		// as in buildNode: table parts get a table of their own
		// (LayoutTableRow::AddChild adds the child to the cell through
		// LayoutObject::AddChild, core/layout/table/layout_table_row.cc:
		// 108-111 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		wrapperChildren := b.wrapAnonymousTableBoxes(stray, wrapperStyle)
		wrapperChildren = b.generateMissingTableParents(wrapperChildren, wrapperStyle)
		b.wrapBlockInInlineChildren(wrapperChildren, wrapperStyle)
		wrapperChildren = b.maybeWrapAnonymousBlocks(wrapperChildren, wrapperStyle)
		result = append(result, &LayoutInputNode{
			style:       wrapperStyle,
			children:    wrapperChildren,
			isAnonymous: true,
		})
		stray = nil
	}

	for _, child := range children {
		if accepts(child) {
			flush()
			// Recurse through authored descendants too, so a real
			// <tbody> gets its <tr>s normalized and real <tr>s get
			// their cells normalized: normalizeTableSubtrees acts on
			// tables only.
			if cs := child.Style(); cs != nil {
				child.children = b.wrapAnonymousTableBoxes(child.children, cs)
			}
			result = append(result, child)
		} else {
			stray = append(stray, child)
		}
	}
	flush()
	return result
}

// isTablePartDisplay reports whether d is a table-internal display: cell,
// column, column group, row, row-group (incl. header/footer groups) or
// caption. Mirrors Blink LayoutObject::IsTablePart (core/layout/
// layout_object.h:1050-1054 @ d4ecdfed88f962439247c2ad36b8fe47805b1520).
func isTablePartDisplay(d css.DisplayType) bool {
	switch d {
	case css.DisplayTableCell, css.DisplayTableRow, css.DisplayTableRowGroup,
		css.DisplayTableHeaderGroup, css.DisplayTableFooterGroup,
		css.DisplayTableColumn, css.DisplayTableColumnGroup,
		css.DisplayTableCaption:
		return true
	}
	return false
}

// isTableColumnDisplay reports whether d makes a table column or column
// group, Blink's LayoutTableColumn.
func isTableColumnDisplay(d css.DisplayType) bool {
	return d == css.DisplayTableColumn || d == css.DisplayTableColumnGroup
}

// requiresAnonymousTableWrappers reports whether child is a table part that
// needs an anonymous table generated around it (CSS 2.1 §17.2.1 rule 3). The
// caller has already excluded the parents that place their own children (see
// generateMissingTableParents) and blockifying parents.
// Floated and absolutely positioned table parts are excluded because Blink
// blockifies them at style time (style_adjuster.cc:1174-1178 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520), so they are never table parts.
// Mirrors Blink LayoutObject::RequiresAnonymousTableWrappers
// (layout_object.cc:600-621 @ d4ecdfed88f962439247c2ad36b8fe47805b1520).
func requiresAnonymousTableWrappers(child *LayoutInputNode) bool {
	if child.IsText() || child.Style() == nil || isOutOfFlowOrFloat(child) {
		return false
	}
	return isTablePartDisplay(child.Style().GetDisplay())
}

// anonymousTableDisplayFor returns the display of the anonymous table
// generated inside parent: inline-table when parent is an inline box (or a
// ruby box, which inlinifies its children), table otherwise. Mirrors Blink
// LayoutTable::CreateAnonymousWithParent
// (core/layout/table/layout_table.cc:36-51, display chosen at :43 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520). `display: block ruby` counts:
// its children move under an anonymous `display: ruby` box
// (wrapBlockRubyAsTwoBox), like Blink's LayoutRubyAsBlock.
func anonymousTableDisplayFor(parent *css.Style) string {
	switch parent.GetDisplay() {
	case css.DisplayInline, css.DisplayRuby, css.DisplayRubyText, css.DisplayBlockRuby:
		return string(css.DisplayInlineTable)
	}
	if parent.IsInlineBoxListItem() {
		return string(css.DisplayInlineTable)
	}
	return string(css.DisplayTable)
}

// generateMissingTableParents applies CSS 2.1 §17.2.1 rule 3 ("generate
// missing parents") to a box's child list: each run of consecutive table
// parts whose parent is not the matching table level is wrapped in one
// anonymous table (or inline-table), which wrapAnonymousTableBoxes then
// fills down to row-group and row.
//
// Mirrors Blink LayoutObject::AddChild (layout_object.cc:715-728 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520): a table part reuses the
// previous sibling when that is an anonymous table, otherwise it gets a new
// one from LayoutTable::CreateAnonymousWithParent; table->AddChild then
// builds the section and row (layout_table.cc:234-266). Collapsible
// whitespace-only text after a table part produces no box in Blink
// (Text::TextLayoutObjectIsNeeded, core/dom/text.cc:279-323: the previous
// in-flow box is not inline), so it neither renders nor splits the run;
// with preserved breaks (white-space: pre / pre-wrap / pre-line /
// break-spaces) it does produce a box, which ends the run. The white-space
// read is the text's own style (Blink passes the style of the text's
// flat-tree parent, text.cc:339-348), which differs from parentStyle for
// text under a display:contents element.
//
// Parents that place their own children are left alone: table, row-group
// and row (Blink's LayoutTable / LayoutTableSection / LayoutTableRow
// AddChild overrides; see wrapAnonymousTableBoxes), column group, whose
// children are all columns (isChildAllowed), and flex / grid containers,
// whose children Blink blockifies so they are not table parts.
func (b *LayoutTreeBuilder) generateMissingTableParents(
	children []*LayoutInputNode, parentStyle *css.Style,
) []*LayoutInputNode {
	if parentStyle == nil || parentStyle.BlockifiesChildren() {
		return children
	}
	switch parentStyle.GetDisplay() {
	case css.DisplayTable, css.DisplayInlineTable, css.DisplayTableRowGroup,
		css.DisplayTableHeaderGroup, css.DisplayTableFooterGroup, css.DisplayTableRow,
		css.DisplayTableColumnGroup:
		return children
	}
	if !slices.ContainsFunc(children, requiresAnonymousTableWrappers) {
		return children
	}

	result := make([]*LayoutInputNode, 0, len(children))
	var table *LayoutInputNode // open anonymous table: the last node emitted
	var run []*LayoutInputNode
	prevInFlowIsTablePart := false
	closeRun := func() {
		if table != nil {
			table.children = b.wrapAnonymousTableBoxes(run, table.style)
			table, run = nil, nil
		}
	}
	for _, child := range children {
		switch {
		case requiresAnonymousTableWrappers(child):
			if table == nil {
				table = &LayoutInputNode{
					style: css.CreateAnonymousStyleWithDisplay(
						parentStyle, anonymousTableDisplayFor(parentStyle)),
					isAnonymous: true,
				}
				result = append(result, table)
			}
			run = append(run, child)
			prevInFlowIsTablePart = true
		case prevInFlowIsTablePart && isCollapsibleWhitespaceText(child, parentStyle):
			// No box for this text (see above).
		default:
			closeRun()
			result = append(result, child)
			if !isOutOfFlowOrFloat(child) {
				prevInFlowIsTablePart = false
			}
		}
	}
	closeRun()
	return result
}

// isBlockLevel returns true if the child is a block-level box.
// Floats and out-of-flow boxes are not: wrapInlineRuns says which of them an
// anonymous block takes in.
func isBlockLevel(child *LayoutInputNode) bool {
	if child.IsText() {
		return false
	}
	s := child.Style()
	if s == nil {
		return false
	}
	// Floats and abs/fixed positioned elements are not block-level for
	// the purpose of anonymous block generation (CSS 2.1 §9.2.1.1).
	if s.IsFloating() {
		return false
	}
	pos := s.GetPosition()
	if pos == css.PositionAbsolute || pos == css.PositionFixed {
		return false
	}
	d := s.GetDisplay()
	switch d {
	case css.DisplayBlock, css.DisplayFlex, css.DisplayTable,
		css.DisplayListItem, css.DisplayFlowRoot, css.DisplayGrid,
		css.DisplayBlockRuby:
		return true
	}
	return false
}

// isOutOfFlowOrFloat returns true for children that are out-of-flow
// (absolute/fixed positioned) or floated. These are neutral for the
// purpose of inline/block content classification.
func isOutOfFlowOrFloat(child *LayoutInputNode) bool {
	if child.IsText() {
		return false
	}
	s := child.Style()
	if s == nil {
		return false
	}
	if s.IsFloating() {
		return true
	}
	pos := s.GetPosition()
	return pos == css.PositionAbsolute || pos == css.PositionFixed
}

// maybeWrapAnonymousBlocks checks if children contain mixed inline/block
// content and wraps inline runs in anonymous block boxes if needed.
func (b *LayoutTreeBuilder) maybeWrapAnonymousBlocks(children []*LayoutInputNode, parentStyle *css.Style) []*LayoutInputNode {
	if parentStyle == nil || len(children) == 0 {
		return children
	}

	// Don't generate anonymous blocks inside inline containers or table internals.
	// Only block containers do this.
	if !isBlockContainerStyle(parentStyle) {
		return children
	}
	return b.wrapInlineRuns(children, parentStyle)
}

// wrapInlineRuns wraps the inline runs of children in anonymous block boxes
// if there are block-level children among them.
func (b *LayoutTreeBuilder) wrapInlineRuns(children []*LayoutInputNode, parentStyle *css.Style) []*LayoutInputNode {
	// Check if there are any block-level and inline-level children.
	// Floats and abs-pos are neutral — they don't trigger wrapping.
	hasBlock := false
	hasInline := false
	for _, child := range children {
		if isOutOfFlowOrFloat(child) {
			continue // neutral for classification
		}
		if isBlockLevel(child) {
			hasBlock = true
		} else if child.IsText() {
			if !containsOnlyWhitespaceOrEmpty(child.TextContent()) {
				hasInline = true
			}
		} else {
			hasInline = true
		}
		if hasBlock && hasInline {
			break
		}
	}

	// No mixed content — no wrapping needed.
	if !hasBlock || !hasInline {
		return children
	}

	// Mixed content: wrap consecutive inline runs in anonymous blocks.
	// Floats and out-of-flow boxes are part of the run they are in or before.
	var result []*LayoutInputNode
	var inlineRun []*LayoutInputNode

	flushInlineRun := func() {
		if len(inlineRun) == 0 {
			return
		}
		// CSS 2.1 §9.2.2.1: If an anonymous block box contains only
		// whitespace (and possibly floats/abs-pos), discard the whitespace.
		if isWhitespaceOnly(inlineRun) {
			// Move floats/abs-pos out of the discarded run — they still
			// need to participate in layout.
			result = appendOutOfFlowAndFloats(result, inlineRun)
			inlineRun = nil
			return
		}
		// A run that starts the parent takes all of its floats and
		// out-of-flow boxes into the anonymous block
		// (LayoutBlockFlow::MakeChildrenNonInline wraps the run that
		// GetInlineRun finds, which they start:
		// core/layout/layout_block_flow.cc:446-524 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		if len(result) > 0 {
			first := lastFloatOrOutOfFlowBeforeInline(inlineRun, parentStyle)
			result = appendOutOfFlowAndFloats(result, inlineRun[:first])
			inlineRun = inlineRun[first:]
		}
		// The builder copies the parent's unicode-bidi (Blink
		// SetUnicodeBidi, style_resolver.cc:3611 @ 5992657f556b), so a
		// plaintext/bidi-override/isolate-override block keeps applying to
		// each inline-run chunk wrapped here (CSS Writing Modes §2.2).
		anonStyle := css.CreateAnonymousStyleWithDisplay(parentStyle, string(css.DisplayBlock))
		anonBlock := &LayoutInputNode{
			style:       anonStyle,
			children:    inlineRun,
			isAnonymous: true,
		}
		result = append(result, anonBlock)
		inlineRun = nil
	}

	for _, child := range children {
		if isBlockLevel(child) {
			flushInlineRun()
			result = append(result, child)
		} else {
			inlineRun = append(inlineRun, child)
		}
	}
	flushInlineRun()

	return result
}

// lastFloatOrOutOfFlowBeforeInline returns the index in run, the children of a
// block after a block-level one, of the first child that the anonymous block
// of the run has: the last float or out-of-flow box before the first
// inline-level child, or 0 where there is none.
//
// LayoutBlockFlow::AddChild leaves such a box among the block children, and
// makes the anonymous block for the first inline-level child
// (core/layout/layout_block_flow.cc:217-295 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
// ReparentPrecedingFloatingOrOutOfFlow (:117-125 @ the same) then moves the box
// before the new block into it. In spite of its name it moves one box: that
// box's next sibling, from which its loop goes on, is the new block, which
// ends the loop. White space that Blink has no LayoutText for is no
// inline-level child.
func lastFloatOrOutOfFlowBeforeInline(run []*LayoutInputNode, parentStyle *css.Style) int {
	last := 0
	for i, child := range run {
		if isOutOfFlowOrFloat(child) {
			last = i
		} else if !isCollapsibleWhitespaceText(child, parentStyle) {
			break
		}
	}
	return last
}

// isCollapsibleWhitespaceText reports whether child, of a box of parentStyle,
// is a text of nothing but white space whose line breaks are not preserved.
func isCollapsibleWhitespaceText(child *LayoutInputNode, parentStyle *css.Style) bool {
	return child.IsText() &&
		!whiteSpacePreservesBreaks(cmp.Or(child.Style(), parentStyle).GetWhiteSpace()) &&
		containsOnlyWhitespaceOrEmpty(child.TextContent())
}

// appendElementWithSiblingPseudoElements appends to nodes the layout node
// of the boxed element child and those of its ::scroll-marker-group and
// ::scroll-button() pseudo-elements, whose boxes are siblings of the
// element's: the group when scroll-marker-group is `before`, the element,
// its buttons, and the group when `after` (NextLayoutSiblingInBoxTreeOrder
// and its kBoxTreeOrder, core/dom/layout_tree_builder_traversal.cc:500-576;
// their parent is the element's layout parent,
// LayoutTreeBuilderTraversal::ParentLayoutObject, :81-106 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The root element's are its
// children instead and are not built (LOU-1116), nor are those of a
// display: contents element. layoutParentStyle is the style of the box they
// go in; a child that box does not allow adds nothing.
// The box of an element rendered in the top layer goes there instead
// (LayoutTreeBuilderForElement::ParentLayoutObject, core/dom/
// layout_tree_builder.cc:85-88 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// and into any place that could hold some box.
func (b *LayoutTreeBuilder) appendElementWithSiblingPseudoElements(nodes []*LayoutInputNode, child *html.Node, childStyle, layoutParentStyle *css.Style) []*LayoutInputNode {
	inTopLayer := childStyle.IsRenderedInTopLayer()
	if inTopLayer {
		// csswg-drafts#6939 (LayoutTreeBuilderForElement::CreateLayoutObject,
		// core/dom/layout_tree_builder.cc:112-119 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if !canHaveChildren(layoutParentStyle) {
			return nodes
		}
	} else if !isChildAllowed(layoutParentStyle, layoutObjectDisplay(child, childStyle)) {
		return nodes
	}
	// A group needs a scroll container (ComputedStyle::
	// CanGeneratePseudoElement, core/style/computed_style.h:2537-2542).
	groupPosition := ""
	if childStyle.IsScrollContainer() {
		groupPosition = childStyle.ScrollMarkerGroupPosition()
	}
	if groupPosition == "before" {
		nodes = appendNode(nodes, b.createScrollMarkerGroup(child, childStyle, layoutParentStyle))
	}
	if box := b.buildNode(child); inTopLayer {
		b.topLayer[child] = box
	} else {
		nodes = append(nodes, box)
	}
	b.updateBackdrop(child, childStyle, layoutParentStyle)
	if b.hasScrollButtonRules && css.HasScrollButtonStyle(child, b.stylesheets, b.viewportWidth, b.viewportHeight) {
		for _, button := range css.ScrollButtonPseudoElements {
			nodes = append(nodes, unboxPseudoIfContents(b.createPseudoElement(child, childStyle, layoutParentStyle, layoutParentStyle, button))...)
		}
	}
	if groupPosition == "after" {
		nodes = appendNode(nodes, b.createScrollMarkerGroup(child, childStyle, layoutParentStyle))
	}
	return nodes
}

// appendNode appends node to nodes unless it is nil.
func appendNode(nodes []*LayoutInputNode, node *LayoutInputNode) []*LayoutInputNode {
	if node == nil {
		return nodes
	}
	return append(nodes, node)
}

// updateBackdrop creates the box of the ::backdrop of node, puts it in the top
// layer and its pseudo-element in the document's list right before node. Only an
// element with a box rendered in the top layer has one
// (Element::CanGeneratePseudoElement, core/dom/element.cc:11900-11917 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and not when it is display: none
// (Element::AttachSucceedingPseudoElements, core/dom/element.cc:4899-4909,
// Element::SetAssociatedPseudoElement, :11413-11428 @
// feb46ee808abee961e9321277b70b55697d3f8ad;
// PseudoElementLayoutObjectIsNeeded, core/dom/pseudo_element.cc:826-866 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The box is empty: `content` makes
// none, and a list item has no ::marker (LayoutObject::
// CreateBlockFlowOrListItem, core/layout/layout_object.cc:446-459 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *LayoutTreeBuilder) updateBackdrop(node *html.Node, style, layoutParentStyle *css.Style) {
	if !style.IsRenderedInTopLayer() || style.GetDisplay() == css.DisplayNone {
		node.ClearPseudoElement(html.PseudoIDBackdrop)
		return
	}
	pseudoStyle := css.ComputePseudoElementStyle(
		node, html.PseudoIDBackdrop, b.stylesheets,
		b.viewportWidth, b.viewportHeight, style,
	)
	if pseudoStyle.GetDisplay() == css.DisplayNone {
		node.ClearPseudoElement(html.PseudoIDBackdrop)
		return
	}
	backdrop := node.EnsurePseudoElement(html.PseudoIDBackdrop)
	node.GetDocument().AddToTopLayer(backdrop, node)
	pseudoStyle = css.ApplyPseudoElementTransitions(node, html.PseudoIDBackdrop, pseudoStyle, style)
	css.AdjustComputedStyle(nil, pseudoStyle, layoutParentStyle)
	pseudoNode := b.newPseudoNode(html.PseudoIDBackdrop, node, pseudoStyle)
	b.topLayer[backdrop] = &LayoutInputNode{DOMNode: pseudoNode, style: pseudoStyle}
}

// newPseudoNode returns a DOM node for the box of a pseudo-element pseudoID,
// below parent, with its style in the styles map.
func (b *LayoutTreeBuilder) newPseudoNode(pseudoID string, parent *html.Node, style *css.Style) *html.Node {
	node := &html.Node{Type: html.ElementNode, TagName: "::" + pseudoID, Parent: parent}
	b.styles[node] = style
	return node
}

// createScrollMarkerGroup creates the layout node of node's
// ::scroll-marker-group, or nil when it is display: none
// (PseudoElementLayoutObjectIsNeeded, core/dom/pseudo_element.cc:826-866 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It holds the ::scroll-marker
// boxes of the scroller's content, which louis14 does not build (LOU-1116),
// so it is empty.
func (b *LayoutTreeBuilder) createScrollMarkerGroup(node *html.Node, style, layoutParentStyle *css.Style) *LayoutInputNode {
	pseudoStyle := css.ComputePseudoElementStyle(
		node, css.PseudoElementScrollMarkerGroup, b.stylesheets,
		b.viewportWidth, b.viewportHeight, style,
	)
	if pseudoStyle.GetDisplay() == css.DisplayNone {
		return nil
	}
	if !adjustPseudoElementStyle(pseudoStyle, layoutParentStyle, layoutParentStyle) {
		return nil
	}
	css.AdjustStyleForScrollMarkerGroup(pseudoStyle)
	// Its node's parent is its box's, as for a ::scroll-button()
	// (createPseudoElement).
	pseudoNode := b.newPseudoNode(css.PseudoElementScrollMarkerGroup, html.LayoutTreeBuilderTraversalParent(node), pseudoStyle)
	return &LayoutInputNode{DOMNode: pseudoNode, style: pseudoStyle}
}

// pseudoElementHasBox reports whether a ::before, ::after or
// ::scroll-button() with this style exists: it has content and is not
// display: none (Element::UpdatePseudoElement; PseudoElementLayoutObjectIsNeeded,
// core/dom/pseudo_element.cc:826-866 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func pseudoElementHasBox(pseudoStyle *css.Style) bool {
	contentValues, hasContent := pseudoStyle.GetContentValues()
	return hasContent && len(contentValues) > 0 && pseudoStyle.GetDisplay() != css.DisplayNone
}

// createPseudoElement creates a LayoutInputNode for a ::before, ::after or
// ::scroll-button() pseudo-element (one of css.ScrollButtonPseudoElements)
// if the element has matching CSS rules with content. Returns nil if no
// pseudo-element should be generated. layoutParentStyle is the computed style
// of the element whose box the pseudo-element's box goes in, past any display:
// contents, and layoutParentObjectStyle that of the box (layoutObjectStyle).
//
// Handles CSS 2.1 §12.2 content values: text strings, url() images,
// counter(), attr(), open-quote/close-quote. Also implements CSS 2.1 §9.7
// display blockification for floated pseudo-elements.
func (b *LayoutTreeBuilder) createPseudoElement(
	node *html.Node, parentStyle, layoutParentStyle, layoutParentObjectStyle *css.Style, pseudoType string,
) *LayoutInputNode {
	if node.Type != html.ElementNode || parentStyle == nil {
		return nil
	}
	if !canHaveGeneratedChildren(node) {
		node.ClearPseudoElement(pseudoType)
		return nil
	}

	// Compute the pseudo-element's style.
	pseudoStyle := css.ComputePseudoElementStyle(
		node, pseudoType, b.stylesheets,
		b.viewportWidth, b.viewportHeight, parentStyle,
	)

	if !pseudoElementHasBox(pseudoStyle) {
		// No box: the element has no such pseudo-element
		// (Element::UpdatePseudoElement).
		node.ClearPseudoElement(pseudoType)
		return nil
	}
	pseudoStyle = css.ApplyPseudoElementTransitions(node, pseudoType, pseudoStyle, parentStyle)
	contentValues, _ := pseudoStyle.GetContentValues()

	// CSS Lists 3: pseudo-elements participate in the counter scope.
	// We enter the pseudo's scope before resolving its content so any
	// counter() / counters() reads see the pseudo's own
	// counter-reset / counter-increment directives, and we leave the
	// scope afterward so resets on the pseudo don't leak to siblings.
	// We need to push EnterObject on a synthetic node that is the
	// SAME node we'll attach to the layout tree (so RemoveStaleCounters
	// can compare ancestry correctly via Parent links). The pseudoNode
	// is allocated below — defer the call until after pseudoNode exists.

	// StyleAdjuster runs on pseudo-element styles too, against the
	// originating element's layout parent (LayoutTreeBuilderTraversal::
	// LayoutParentElement skips display:contents, element_resolve_context.cc:
	// 107 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): floats blockify
	// (keeping list-item-ness, so a floated `display: list-item`
	// ::before/::after still generates its own ::marker below), flex / grid
	// items blockify, and math values compute to flow values.
	if !adjustPseudoElementStyle(pseudoStyle, layoutParentStyle, layoutParentObjectStyle) {
		return nil
	}
	if !isChildAllowed(pseudoStyle, css.DisplayInline) {
		// The content's objects are not added and do nothing
		// (PseudoElement::AttachLayoutTree, core/dom/pseudo_element.cc:
		// 652-684 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		contentValues = nil
	}

	pseudoNodeParent := node
	if css.IsScrollButtonPseudoElement(pseudoType) {
		// A ::scroll-button()'s box is a sibling of its originating
		// element's, and so is its node, which stands for its box's place
		// in the tree (the counter scopes, and the stacking context and
		// perspective it paints in).
		pseudoNodeParent = html.LayoutTreeBuilderTraversalParent(node)
	}
	pseudoNode := b.newPseudoNode(pseudoType, pseudoNodeParent, pseudoStyle)

	// Enter the pseudo-element's counter scope. The pseudo is treated
	// as a child of `node` in document order, so its counter-reset /
	// counter-increment apply to its own ::before / content reads and
	// then drop out of scope when we leave below. We pair this with
	// LeaveObject before returning the LayoutInputNode.
	isListItem := pseudoStyle != nil && pseudoStyle.IsListItemDisplay()
	var listItemStep func()
	if isListItem {
		listItemStep = func() { b.applyImplicitListItemStep(pseudoNode, pseudoStyle) }
	}
	b.counterCtx.EnterObject(pseudoNode, pseudoStyle, listItemStep)
	defer b.counterCtx.LeaveObject(pseudoNode, pseudoStyle)

	// A display:list-item pseudo-element is a real list item: it takes the
	// implicit list-item counter increment and generates its own ::marker
	// (CSS Lists 3 §declaring-a-list-item; WPT nested-marker.html). Its
	// marker is a nested pseudo-element, which resolveMarkerStyle styles
	// with `::before::marker` / `::after::marker` rules only.
	var pseudoMarker *LayoutInputNode
	if isListItem {
		pseudoMarker = b.createMarkerPseudoElement(pseudoNode, pseudoStyle)
	}

	// Build child nodes from content values. The pseudo's own computed
	// `quotes` wins (e.g. `::before { quotes: "«" "»" }`); when the pseudo
	// computation carries none, the originating element's inherited value
	// applies — same precedence as ::marker content resolution.
	quotes := b.quotesFor(quoteSourceStyle(pseudoStyle, parentStyle))

	// Build child nodes from content values.
	// Adjacent text-producing values (text, counter, attr, quote) are merged
	// into a single text node to match how real DOM elements concatenate text.
	// Only url() (replaced elements) forces a text flush.
	var children []*LayoutInputNode
	var pendingText strings.Builder

	flushText := func() {
		if pendingText.Len() > 0 {
			textNode := &html.Node{Type: html.TextNode, Text: pendingText.String()}
			textNode.Parent = pseudoNode
			children = append(children, &LayoutInputNode{
				DOMNode: textNode,
				style:   pseudoStyle,
			})
			pendingText.Reset()
		}
	}

	for _, cv := range contentValues {
		switch cv.Type {
		case "text":
			pendingText.WriteString(cv.Value)
		case "url":
			// Flush any accumulated text before the image.
			flushText()
			children = append(children, b.createSyntheticImage(cv.Value, pseudoNode))
		case "counter":
			// counter(name [, style]): innermost in-scope value.
			vals := b.counterCtx.GetCounterValues(pseudoNode, cv.Value, true)
			pendingText.WriteString(b.generateCounterText(vals, "", cv.Style, pseudoStyle.ContentTreeScope()))
		case "counters":
			// counters(name, sep [, style]): outermost..innermost values
			// joined by sep. If the counter is not in scope, CSS Lists 3
			// §counter-functions resolves it as if `counter-reset: <name> 0`
			// were set at the root, so GetCounterValues returns []int{0}
			// (LOU-144). The result is "0" formatted via cv.Style.
			vals := b.counterCtx.GetCounterValues(pseudoNode, cv.Value, false)
			pendingText.WriteString(b.generateCounterText(vals, cv.Separator, cv.Style, pseudoStyle.ContentTreeScope()))
		case "attr":
			// CSS Values 5 §11.5: read the named attribute; if absent use Fallback.
			// Legacy CSS2.1 form: attr(name) → empty string if absent.
			// New form: attr(name, fallback) → cv.Fallback if absent.
			attrVal, attrPresent := "", false
			if node.Attributes != nil {
				attrVal, attrPresent = node.Attributes[cv.Value]
			}
			if attrPresent {
				pendingText.WriteString(attrVal)
			} else if cv.Fallback != "" {
				pendingText.WriteString(cv.Fallback)
			}
		case "open-quote":
			pendingText.WriteString(b.emitOpenQuote(quotes))
		case "close-quote":
			pendingText.WriteString(b.emitCloseQuote(quotes))
		}
	}
	// Flush any remaining text.
	flushText()

	// Build the LayoutInputNode with the generated children.
	lin := &LayoutInputNode{
		DOMNode:  pseudoNode,
		style:    pseudoStyle,
		children: children,
	}
	// Attach the list-item pseudo's own ::marker: inside markers become the
	// first in-flow child; outside markers ride the carry/claim protocol
	// via lin.markerNode (same split as buildNode for real list items).
	if pseudoMarker != nil {
		lin.markerNode = pseudoMarker
		if !pseudoMarker.MarkerIsOutside {
			lin.children = append([]*LayoutInputNode{pseudoMarker}, lin.children...)
		}
	}
	return lin
}

// createSyntheticImage builds the synthetic inline <img> LayoutInputNode
// used for generated image content: ::before/::after content:url() and
// list-style-image markers. An empty src gives an image with no source.
func (b *LayoutTreeBuilder) createSyntheticImage(src string, parent *html.Node) *LayoutInputNode {
	imgNode, imgStyle := b.createSyntheticElement("img", map[string]string{"src": src}, parent)
	imgStyle.Set("display", "inline")
	return &LayoutInputNode{DOMNode: imgNode, style: imgStyle}
}

// createListMarkerImage builds the image box of a list-style-image marker,
// Blink's LayoutListMarkerImage, whose image resource is the list item's
// list-style-image (ListMarker::UpdateMarkerContentIfNeeded, core/layout/
// list/list_marker.cc:278-310 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// It returns nil for an image value louis14 cannot show: one that is neither
// a url() nor a gradient the gradient parser accepts (image-set(),
// cross-fade(), a malformed gradient). list-style-image is not validated when
// parsed, so a malformed value gets this far.
//
// A gradient (Blink's StyleGeneratedImage) has no source to load, so its box
// is an <img> with no src that paints the gradient as its background image.
// No Blink analog for that: Blink's ImagePainter draws any StyleImage into
// the replaced content box, louis14's image painting draws loaded sources
// only. The box has no border or padding, so the background covers exactly
// the content box, and the gradient's lengths and currentcolor resolve
// against the marker's font and color, which the box inherits.
func (b *LayoutTreeBuilder) createListMarkerImage(itemStyle *css.Style, markerNode *html.Node) *LayoutInputNode {
	value, _ := itemStyle.Get("list-style-image")
	value = strings.TrimSpace(value)
	var image *LayoutInputNode
	if src, ok := css.ParseURLValue(value); ok {
		image = b.createSyntheticImage(src, markerNode)
	} else if _, ok := css.GetGradient(value); ok {
		image = b.createSyntheticImage("", markerNode)
		image.style.Set("background-image", value)
	} else {
		return nil
	}
	image.isListMarkerImage = true
	return image
}

// createSyntheticElement creates an element that exists only in the layout
// tree (not the DOM) as a child of parent, with a fresh style carrying
// parent's inherited values, and registers that style in b.styles.
//
// CSS Cascade §6: a synthesized child (a generated <img> for content:url() /
// list-style-image, or an alt-text fallback element) must carry its parent's
// INHERITED property values (direction, color, font, etc.). Real DOM
// children get these from the cascade's ApplyInheritedProperties pass, but a
// synthetic node is built post-cascade and never goes through it — a fresh
// css.NewStyle() has only initial values. ApplyInheritedFrom fills only the
// inherited properties, so non-inherited values the caller sets afterwards
// are untouched. (Found while fixing LOU-337's content:url() marker image.)
// No Blink analog: louis14 synthesizes these nodes where Blink has pseudo
// elements or a UA shadow tree.
func (b *LayoutTreeBuilder) createSyntheticElement(tag string, attrs map[string]string, parent *html.Node) (*html.Node, *css.Style) {
	node := &html.Node{
		Type:       html.ElementNode,
		TagName:    tag,
		Attributes: attrs,
		Parent:     parent,
	}
	style := css.NewStyle()
	style.ViewportWidth = b.viewportWidth
	style.ViewportHeight = b.viewportHeight
	if parentStyle := b.styles[parent]; parentStyle != nil {
		css.ApplyInheritedFrom(style, parentStyle)
		// No caller changes a font property, so the synthetic element's
		// font is its parent's and so is the line spacing line-height:
		// normal computes to (Style.GetLineHeight).
		style.LineSpacing = parentStyle.LineSpacing
	}
	b.styles[node] = style
	return node, style
}

// createAltTextShadowTree builds the fallback content of an <img> whose
// layout disposition is fallback content:
//
//	span#alttext-container > [img#alttext-image (16x16 broken-image icon),
//	                          span#alttext > the alt text]
//
// Mirrors HTMLImageFallbackHelper::CreateAltTextShadowTree
// (html_image_fallback_helper.cc:216-242 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520), with the shadow elements' style
// callbacks css.AdjustAltTextContainerStyle / css.AdjustAltTextImageStyle
// (HTMLAltTextContainerElement / HTMLAltTextImageElement::AdjustStyle).
// Each element's text decorations are resolved before its callback, so
// ShowAsReplaced's decoration reset wins, as in Blink where AdjustStyle runs
// after the base decoration data is set (style_adjuster.cc:1278-1283 vs
// :1436-1438). The icon is a fallback image (html.Node.IsFallbackImage) with
// the broken-image resource's natural size but no pixels: louis14 has no
// copy of Blink's IDR_BROKENIMAGE, so only its 16x16 box is laid out.
func (b *LayoutTreeBuilder) createAltTextShadowTree(host *html.Node, hostStyle *css.Style) *LayoutInputNode {
	hostData := hostStyle.UAShadowHostData

	container, containerStyle := b.createSyntheticElement("span", map[string]string{"id": "alttext-container"}, host)
	containerStyle.Set("display", "inline")
	containerStyle.ResolveAppliedTextDecorations(hostStyle, container)
	css.AdjustAltTextContainerStyle(containerStyle, hostData)
	containerLIN := &LayoutInputNode{DOMNode: container, style: containerStyle}

	icon, iconStyle := b.createSyntheticElement("img", map[string]string{
		"id": "alttext-image", "width": "16", "height": "16", "align": "left",
	}, container)
	icon.IsFallbackImage = true
	iconStyle.Set("display", "inline")
	iconStyle.Set("width", "16px")
	iconStyle.Set("height", "16px")
	for _, side := range []string{"top", "right", "bottom", "left"} {
		iconStyle.Set("margin-"+side, "0px")
	}
	iconStyle.ResolveAppliedTextDecorations(containerStyle, icon)
	css.AdjustAltTextImageStyle(iconStyle, hostData)
	if iconStyle.GetDisplay() != css.DisplayNone {
		containerLIN.children = append(containerLIN.children, &LayoutInputNode{DOMNode: icon, style: iconStyle})
	}

	altSpan, altStyle := b.createSyntheticElement("span", map[string]string{"id": "alttext"}, container)
	altStyle.Set("display", "inline")
	altStyle.ResolveAppliedTextDecorations(containerStyle, altSpan)
	altText, _ := host.AltText()
	textNode := &html.Node{Type: html.TextNode, Text: altText, Parent: altSpan}
	containerLIN.children = append(containerLIN.children, &LayoutInputNode{
		DOMNode:  altSpan,
		style:    altStyle,
		children: []*LayoutInputNode{{DOMNode: textNode, style: altStyle}},
	})
	return containerLIN
}

// quoteSourceStyle picks the style whose `quotes` value governs generated
// content: the pseudo-element's (or marker's) own computed value wins; when
// it carries none, the originating element's inherited value applies.
func quoteSourceStyle(own, fallback *css.Style) *css.Style {
	if own != nil {
		if _, ok := own.Get("quotes"); ok {
			return own
		}
	}
	return fallback
}

// quotesFor returns the quote-pair strings governing open-quote/close-quote
// for the given style. When `quotes` is unset the default is Blink's
// BasicQuotesData — curly U+201C/U+201D/U+2018/U+2019 (layout_quote.cc:89-93
// @ Chromium 906a32d8634edf17db094507908f439bd9b52de5; the resolution order
// there is author `quotes` → locale table → basic pair, and louis14 models
// the locale step as the basic pair, which is exact for English). `auto`,
// the initial value, is an unset `quotes`: ComputedStyle::Quotes() is null
// for it (LayoutQuote::GetQuotesData, core/layout/layout_quote.cc:143-154 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *LayoutTreeBuilder) quotesFor(style *css.Style) []string {
	if style != nil {
		if q, ok := style.Get("quotes"); ok && !strings.EqualFold(strings.TrimSpace(q), "auto") {
			return b.parseQuotes(q)
		}
	}
	return []string{"\u201C", "\u201D", "\u2018", "\u2019"}
}

// emitOpenQuote / emitCloseQuote step the builder's shared quote-nesting
// depth and return the quote string to append (possibly empty when the
// depth exceeds the available pairs). One state machine shared by
// ::before/::after content and ::marker content resolution.
func (b *LayoutTreeBuilder) emitOpenQuote(quotes []string) string {
	idx := b.quoteDepth * 2
	b.quoteDepth++
	if idx < len(quotes) {
		return quotes[idx]
	}
	return ""
}

func (b *LayoutTreeBuilder) emitCloseQuote(quotes []string) string {
	if b.quoteDepth > 0 {
		b.quoteDepth--
	}
	if idx := b.quoteDepth*2 + 1; idx < len(quotes) {
		return quotes[idx]
	}
	return ""
}

// buildMarkerContentChildren turns an author ::marker `content` value list into
// the marker box's child nodes: adjacent text-producing values (text, counters,
// quotes) merge into one text node, and a url() image flushes the pending text
// and appends a synthetic inline image — the same construction
// createPseudoElement uses for ::before/::after content. An empty result means
// no renderable content (content:none/normal), which the caller treats as a
// suppressed marker. Blink ListMarker::UpdateMarkerContentIfNeeded builds the
// same mixed text+image subtree for custom marker content.
//
// markerStyle styles the generated text node and (via its `quotes`) governs
// open-quote/close-quote (CSS Lists 3 §marker-properties; marker-quotes.html).
// node is the marker-bearing element (list-item DOM-sibling fallback for
// counter(list-item)); markerNode is the pseudo node in counter scope.
func (b *LayoutTreeBuilder) buildMarkerContentChildren(contentVals []css.ContentValue, node, markerNode *html.Node, markerStyle, itemStyle *css.Style) []*LayoutInputNode {
	if markerNode == nil {
		markerNode = node
	}
	quotes := b.quotesFor(quoteSourceStyle(markerStyle, itemStyle))

	var children []*LayoutInputNode
	var pending strings.Builder
	flush := func() {
		if pending.Len() > 0 {
			textNode := &html.Node{Type: html.TextNode, Text: pending.String(), Parent: markerNode}
			children = append(children, &LayoutInputNode{DOMNode: textNode, style: markerStyle})
			pending.Reset()
		}
	}

	for _, cv := range contentVals {
		switch cv.Type {
		case "text":
			pending.WriteString(cv.Value)
		case "url":
			// Image content (e.g. content: url(...)) replaces the marker with a
			// replaced inline image — no trailing space (unlike a list-style-image
			// marker). Mirrors createPseudoElement's url() arm.
			flush()
			children = append(children, b.createSyntheticImage(cv.Value, markerNode))
		case "open-quote":
			pending.WriteString(b.emitOpenQuote(quotes))
		case "close-quote":
			pending.WriteString(b.emitCloseQuote(quotes))
		case "counter":
			// Prefer the counter context when list-item has been explicitly
			// established (e.g. counter-reset: reversed(list-item) or
			// counter-reset: list-item N). Fall back to DOM-sibling counting
			// only when list-item is not in scope in the context, so that
			// normal (non-reversed, no explicit reset) lists still produce
			// correct values.
			var vals []int
			if cv.Value == "list-item" && !b.counterCtx.IsCounterInScope(markerNode, "list-item") {
				vals = []int{b.getListItemCounterValue(node)}
			} else {
				vals = b.counterCtx.GetCounterValues(markerNode, cv.Value, true)
			}
			pending.WriteString(b.generateCounterText(vals, "", cv.Style, markerStyle.ContentTreeScope()))
		case "counters":
			var vals []int
			if cv.Value == "list-item" && !b.counterCtx.IsCounterInScope(markerNode, "list-item") {
				vals = []int{b.getListItemCounterValue(node)}
			} else {
				vals = b.counterCtx.GetCounterValues(markerNode, cv.Value, false)
			}
			pending.WriteString(b.generateCounterText(vals, cv.Separator, cv.Style, markerStyle.ContentTreeScope()))
		}
	}
	flush()
	return children
}

// generateCounterText renders counter values (outermost first for
// counters(), a single one for counter()) in the counter style the function
// names, joined by the separator. Every value is joined, even with an empty
// separator: counter() passes a single value (GetCounterValues onlyLast), so
// the separator never decides how many levels are shown
// (LayoutCounter::GenerateCounterText, core/layout/layout_counter.cc:82-95 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). No style argument is 'decimal',
// and `none`, which CSS 2.1 allows there, generates no text
// (LayoutCounter::NullableCounterStyle, :103-113): each value is then the
// empty string, still joined by the separator (CounterTextFromStyleAndValue,
// :50-56). scope is the content's (findCounterStyle).
func (b *LayoutTreeBuilder) generateCounterText(values []int, sep, style string, scope *html.TreeScope) string {
	var counterStyle *css.CounterStyle
	if !strings.EqualFold(style, string(css.ListStyleTypeNone)) {
		counterStyle = b.findCounterStyle(style, scope)
	}
	var text strings.Builder
	for i, v := range values {
		if i > 0 {
			text.WriteString(sep)
		}
		if counterStyle != nil {
			text.WriteString(counterStyle.GenerateRepresentation(v))
		}
	}
	return text.String()
}

// findCounterStyle is the counter style a counter()/counters() function or
// a list-style-type names, 'decimal' when nothing defines the name: the name
// is looked up in scope, the tree scope of the declaration that gave it
// (css.Style.ListStyleTypeTreeScope and ContentTreeScope), and then in the
// scopes around it (StyleEngine::FindCounterStyleAcrossScopes,
// core/css/style_engine.cc:4749-4771 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *LayoutTreeBuilder) findCounterStyle(name string, scope *html.TreeScope) *css.CounterStyle {
	if b.counterStyleMaps == nil {
		b.counterStyleMaps = css.NewTreeScopeCounterStyleMaps(b.stylesheets, b.viewportWidth, b.viewportHeight)
	}
	return b.counterStyleMaps.FindCounterStyleAcrossScopes(name, scope)
}

// getListItemCounterValue returns the counter value for a list item by
// counting preceding list-item sibling elements in the flat tree. Mirrors
// the paint-time computeListItemIndex approach. Does NOT use the CSS
// counter stack (b.counters) — that stack is managed independently for
// counter() values in content and must not be modified by marker resolution.
func (b *LayoutTreeBuilder) getListItemCounterValue(node *html.Node) int {
	if node == nil {
		return 1
	}
	parent := html.LayoutTreeBuilderTraversalParent(node)
	if parent == nil {
		return 1
	}
	start := 1
	if val, ok := parent.GetAttribute("start"); ok {
		if n, err := strconv.Atoi(val); err == nil {
			start = n
		}
	}
	idx := start
	for sibling, siblingStyle := range b.layoutElementChildren(parent) {
		if sibling == node {
			break
		}
		// Every list-item display counts toward the ordinal — Blink's
		// ListItemOrdinal walks IsListItem() siblings, which covers inline
		// list items too (list_marker.cc:90-98 @ 4883d11f).
		if siblingStyle.IsListItemDisplay() {
			idx++
		}
	}
	return idx
}

// precomputeReversedCounterInitials inspects node's counter-reset for
// reversed(name) entries without an explicit integer, and for each one
// calls computeReversedCounterInitial to determine the auto-count initial
// value, storing it in the counter context via SetReversedCounterInitial.
// Must be called BEFORE counterCtx.EnterObject(node). Mirrors Blink's
// CounterNode::CountUsage() in counter_node.cc @ 4883d11fef.
func (b *LayoutTreeBuilder) precomputeReversedCounterInitials(node *html.Node, style *css.Style) {
	raw, ok := style.Get("counter-reset")
	if !ok {
		return
	}
	for _, tok := range css.ParseReversedCounterResets(raw) {
		initial := b.computeReversedCounterInitial(node, tok)
		b.counterCtx.SetReversedCounterInitial(node, tok, initial)
	}
}

// computeReversedCounterInitial scans the DOM scope of a reversed(name)
// counter-reset on resetNode and returns the auto-count initial value
// per CSS Lists 3 §4.1 "Instantiating Counters":
//
//	num = 0
//	lastNonZeroIncrementNegated = 0
//	for each el (in tree order) that increments or sets `name` in scope:
//	    incrementNegated = -el.counterIncrement(name)
//	                       or 1 if el is display:list-item and `name`
//	                       is list-item with no explicit counter-increment
//	    if incrementNegated != 0:
//	        lastNonZeroIncrementNegated = incrementNegated
//	    if el sets `name` with counter-set:
//	        num += el.counterSet(name)
//	        break
//	    num += incrementNegated
//	num += lastNonZeroIncrementNegated
//	return num
//
// The scope of resetNode is: resetNode itself (its explicit increments
// and ::before/::after pseudos, but NOT the implicit list-item decrement
// since that's applied to the resetNode at runtime via the auto-reversed
// path in buildNode), then its descendants (skipping subtrees that have
// a nested counter-reset for the same name), then its following siblings
// (with their descendants), stopping at a sibling counter-reset.
//
// Mirrors Blink CountersAttachmentContext::CalculateInitialValueForReversed
// in third_party/blink/renderer/core/css/counters_attachment_context.cc
// @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f, with one louis14 divergence:
// display:list-item (and display:inline-list-item) on any element induces
// the implicit list-item increment for the initial-value scan (Blink uses
// IsA<HTMLLIElement> strictly; louis14 follows the spec letter so
// <span class="li"> style="display:list-item" is counted —
// see counter-reset-reversed-list-item.html).
func (b *LayoutTreeBuilder) computeReversedCounterInitial(resetNode *html.Node, name string) int {
	initialValue := 0
	lastNonZeroIncrementNegated := 0

	// processStyle accumulates one visit's contribution. Returns true if
	// the walk should stop (counter-set for `name` encountered).
	//
	// listItemImplicit indicates whether this style's element induces the
	// implicit list-item +1 (display:list-item + counter `list-item`).
	// Only the element-level visit passes true; pseudo-element styles do
	// not get the implicit list-item bump (Blink: pseudo-elements are not
	// HTMLLIElement; louis14 mirrors by passing false for pseudos).
	processStyle := func(st *css.Style, listItemImplicit bool) bool {
		if st == nil {
			return false
		}
		incNeg := 0
		if v, found := counterIncrementValue(st, name); found {
			incNeg = -v
		} else if name == "list-item" && listItemImplicit {
			// Implicit list-item bump for display:list-item elements
			// without an explicit counter-increment (CSS Lists 3 §6.1).
			incNeg = 1
		}
		if incNeg != 0 {
			lastNonZeroIncrementNegated = incNeg
		}
		if sv, found := counterSetValue(st, name); found {
			initialValue += sv
			return true
		}
		initialValue += incNeg
		return false
	}

	// listItemImplicitOf reports whether `st` induces the list-item
	// implicit increment (display:list-item or display:inline-list-item).
	listItemImplicitOf := func(st *css.Style) bool {
		if st == nil {
			return false
		}
		d := st.GetDisplay()
		return d == css.DisplayListItem || d == css.DisplayInlineListItem
	}

	// visit handles one descendant or sibling element in pre-order: the
	// element itself, then its ::before pseudo, then its DOM children
	// (recursive), then its ::after pseudo. A descendant counter-reset
	// for the same name terminates that branch. skipListOwners drops nested
	// <ol>/<ul>/<menu> lists entirely (an <ol>'s list-item count over its
	// own descendants). Returns true if a hard stop (counter-set) was hit
	// and the entire walk must end.
	//
	// n and its style st come from layoutElementChildren, which leaves out
	// elements that generate no box: they do not participate in counter
	// scoping (CSS Lists 3 §counters-without-boxes).
	var visit func(n *html.Node, st *css.Style, skipListOwners bool) bool
	visit = func(n *html.Node, st *css.Style, skipListOwners bool) bool {
		// Nor do elements their layout parent allows no layout object.
		// display: contents makes none itself: its children are checked.
		if st.GetDisplay() != css.DisplayContents &&
			!isChildAllowed(b.layoutParentObjectStyle(html.LayoutTreeBuilderTraversalParent(n)), layoutObjectDisplay(n, st)) {
			return false
		}

		// A nested counter-reset of the same name terminates this branch
		// (Blink: NextSkippingChildren on IsReset where parent differs).
		if hasCounterReset(st, name) {
			return false
		}

		// An <ol>'s list-item count over its own descendants skips list
		// owners whole — nested <ol>/<ul>/<menu> lists and style-contained
		// elements, a contained <li> included: the legacy count walks
		// NextListItem, which skips IsListOwner subtrees with the owner
		// itself (ListItemOrdinal::InitialCounterForReversedOrderedList,
		// html/list_item_ordinal.cc:366-372; IsListOwner :21-36;
		// NextListItem :118-142 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		// So <ol reversed><li>A<li style=contain:style>B<li>C counts 2 and
		// numbers 2, 1, 0, as Chrome does.
		if skipListOwners && b.isSkippedByListItemCount(n, st) {
			return false
		}

		// Visit the element itself.
		if processStyle(st, listItemImplicitOf(st)) {
			return true
		}

		// Style containment cuts the counter off below the element: its
		// pseudo-elements and descendants increment a fresh counter instead
		// (EnterStyleContainmentScope after the element's own counters,
		// css/counters_attachment_context.cc:252-256; UpdateCounterValue
		// :622-627 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Outside an
		// <ol>'s list-item count, the element's own step above still counts.
		if st.ShouldApplyStyleContainment() {
			return false
		}

		// ::before pseudo-element (layout-tree child appearing before
		// real children).
		if ps := b.computePseudoStyleForScan(n, st, "before"); ps != nil {
			if processStyle(ps, false) {
				return true
			}
		}

		// The flat tree children, in order.
		for child, childStyle := range b.layoutElementChildren(n) {
			if visit(child, childStyle, skipListOwners) {
				return true
			}
		}

		// ::after pseudo-element.
		if ps := b.computePseudoStyleForScan(n, st, "after"); ps != nil {
			if processStyle(ps, false) {
				return true
			}
		}
		return false
	}

	// Phase 0: resetNode's OWN contribution. The CSS Lists 3 §counter-scope
	// rule says the scope "starts at the first element ... that
	// instantiates that counter" — so resetNode is in its own scope.
	// We process resetNode's explicit counter-increment AND counter-set
	// (counter-set on the resetNode itself stops the walk), but NOT the
	// implicit list-item bump (the runtime list-item decrement is applied
	// separately to the resetNode in buildNode and would double-count).
	resetSt := b.styles[resetNode]
	stopped := false
	if resetSt != nil {
		if v, found := counterIncrementValue(resetSt, name); found {
			incNeg := -v
			if incNeg != 0 {
				lastNonZeroIncrementNegated = incNeg
			}
			initialValue += incNeg
		}
		if sv, found := counterSetValue(resetSt, name); found {
			initialValue += sv
			stopped = true
		}
	}
	if !stopped {
		if ps := b.computePseudoStyleForScan(resetNode, resetSt, "before"); ps != nil {
			if processStyle(ps, false) {
				stopped = true
			}
		}
	}

	// Phase 1: resetNode's flat tree descendants in order. An <ol>'s
	// list-item count skips nested lists here only: Blink's ordered-list
	// count walks just these descendants, never the following siblings.
	if !stopped {
		skipListOwners := name == "list-item" && resetNode.TagName == "ol"
		for child, childStyle := range b.layoutElementChildren(resetNode) {
			if visit(child, childStyle, skipListOwners) {
				stopped = true
				break
			}
		}
	}

	// resetNode's ::after pseudo (after descendants, before following siblings).
	if !stopped {
		if ps := b.computePseudoStyleForScan(resetNode, resetSt, "after"); ps != nil {
			if processStyle(ps, false) {
				stopped = true
			}
		}
	}

	// Phase 2: resetNode's following siblings. A following sibling that
	// has a counter-reset for the same name at the SAME parent ends the
	// entire scope (per CSS Lists 3 §counter-scope: "it does not include
	// any elements in the scope of a counter with the same name created
	// by a counter-reset on a later sibling").
	if parent := html.LayoutTreeBuilderTraversalParent(resetNode); !stopped && parent != nil {
		seenReset := false
		for sib, sibSt := range b.layoutElementChildren(parent) {
			if sib == resetNode {
				seenReset = true
				continue
			}
			if !seenReset {
				continue
			}
			if hasCounterReset(sibSt, name) {
				break
			}
			if visit(sib, sibSt, false) {
				stopped = true
				break
			}
		}
	}

	// Final pass per the spec: add lastNonZeroIncrementNegated once.
	initialValue += lastNonZeroIncrementNegated
	return initialValue
}

// counterSetValue returns the set value for counter name from a style's
// counter-set property, and whether it was found. Mirrors Blink's
// CounterDirectives::SetValue accessor.
func counterSetValue(st *css.Style, name string) (int, bool) {
	if st == nil {
		return 0, false
	}
	raw, ok := st.Get("counter-set")
	if !ok {
		return 0, false
	}
	// counter-set default value is 0 when no integer follows the name
	// (CSS Lists 3 §propdef-counter-set).
	for _, tok := range tokenizeCounterSet(raw) {
		if tok.name == name {
			return tok.value, true
		}
	}
	return 0, false
}

// tokenizeCounterSet parses a counter-set value string into (name, value)
// pairs. Default value is 0 when no integer follows (CSS Lists 3
// §propdef-counter-set).
func tokenizeCounterSet(raw string) []counterNameValue {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "none" {
		return nil
	}
	parts := strings.Fields(raw)
	var out []counterNameValue
	for i := 0; i < len(parts); i++ {
		name := parts[i]
		val := 0
		if i+1 < len(parts) {
			if n, err := strconv.Atoi(parts[i+1]); err == nil {
				val = n
				i++
			}
		}
		out = append(out, counterNameValue{name: name, value: val})
	}
	return out
}

// computePseudoStyleForScan returns the computed pseudo-element style for
// n::pseudo if CSS rules match, or nil if no matching rules exist or n's
// layout parent allows it no layout object.
// Used by computeReversedCounterInitial to inspect pseudo-element
// directives during the reversed-counter scope scan.
func (b *LayoutTreeBuilder) computePseudoStyleForScan(n *html.Node, parentSt *css.Style, pseudo string) *css.Style {
	if parentSt == nil || !canHaveGeneratedChildren(n) {
		return nil
	}
	if !css.HasPseudoElementRules(n, pseudo, b.stylesheets, b.viewportWidth, b.viewportHeight) {
		return nil
	}
	style := css.ComputePseudoElementStyle(n, pseudo, b.stylesheets, b.viewportWidth, b.viewportHeight, parentSt)
	if !adjustPseudoElementStyle(style, css.LayoutParentStyle(n, b.styles), b.layoutParentObjectStyle(n)) {
		return nil
	}
	return style
}

// counterIncrementValue returns the increment value for counter name
// from a style, and whether it was found.
func counterIncrementValue(st *css.Style, name string) (int, bool) {
	raw, ok := st.Get("counter-increment")
	if !ok {
		return 0, false
	}
	for _, tok := range tokenizeCounterIncrement(raw) {
		if tok.name == name {
			return tok.value, true
		}
	}
	return 0, false
}

// hasCounterReset reports whether style has a counter-reset for name
// (either reversed or non-reversed).
func hasCounterReset(st *css.Style, name string) bool {
	if st == nil {
		return false
	}
	raw, ok := st.Get("counter-reset")
	if !ok {
		return false
	}
	for _, tok := range tokenizeCounterResets(raw) {
		if tok == name {
			return true
		}
	}
	return false
}

// counterNameValue pairs a counter name with its integer value.
type counterNameValue struct {
	name  string
	value int
}

// tokenizeCounterIncrement parses a counter-increment value string into
// (name, value) pairs. Default value is 1 when no integer follows.
// Matches the tokenization in pkg/css.parseCounterPropertyList.
func tokenizeCounterIncrement(raw string) []counterNameValue {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "none" {
		return nil
	}
	parts := strings.Fields(raw)
	var out []counterNameValue
	for i := 0; i < len(parts); i++ {
		name := parts[i]
		val := 1
		if i+1 < len(parts) {
			if n, err := strconv.Atoi(parts[i+1]); err == nil {
				val = n
				i++
			}
		}
		out = append(out, counterNameValue{name: name, value: val})
	}
	return out
}

// reversedCounterName returns the counter name inside a reversed(<name>)
// token of counter-reset, or the token itself.
func reversedCounterName(tok string) string {
	if strings.HasPrefix(strings.ToLower(tok), "reversed(") && strings.HasSuffix(tok, ")") {
		return strings.TrimSpace(tok[len("reversed(") : len(tok)-1])
	}
	return tok
}

// counterResetValue returns the integer counter-reset gives counter name in
// st, and whether it names the counter: 0 when no integer follows the name,
// which for reversed(name) is CounterDirectives::ResetValueInt64().value_or(0)
// (core/style/counter_directives.h:113-125 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func counterResetValue(st *css.Style, name string) (int, bool) {
	raw, ok := st.Get("counter-reset")
	if !ok {
		return 0, false
	}
	// Like counter-set: names, each with an optional integer, default 0.
	for _, tok := range tokenizeCounterSet(raw) {
		if reversedCounterName(tok.name) == name {
			return tok.value, true
		}
	}
	return 0, false
}

// tokenizeCounterResets parses a counter-reset value string and returns
// the counter names (stripping reversed() wrappers). Default value 0 is
// ignored — only the names matter for scope detection.
func tokenizeCounterResets(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "none" {
		return nil
	}
	parts := strings.Fields(raw)
	var out []string
	for i := 0; i < len(parts); i++ {
		tok := reversedCounterName(parts[i])
		// Skip integer tokens.
		if _, err := strconv.Atoi(tok); err == nil {
			continue
		}
		if tok != "" && tok != "none" {
			out = append(out, tok)
		}
		// Skip optional trailing integer.
		if i+1 < len(parts) {
			if _, err := strconv.Atoi(parts[i+1]); err == nil {
				i++
			}
		}
	}
	return out
}

// createMarkerPseudoElement creates a LayoutInputNode for a ::marker
// pseudo-element when the element is display:list-item with
// list-style-position: inside. Returns nil if no marker should be generated.
//
// Mirrors Blink's LayoutInsideListMarker creation in LayoutObject::CreateObject
// and MarkerText resolution in ListMarker::MarkerText.
func (b *LayoutTreeBuilder) createMarkerPseudoElement(node *html.Node, style *css.Style) *LayoutInputNode {
	if node == nil || style == nil {
		return nil
	}

	// Guard: every list-item display generates a ::marker box (Blink
	// ComputedStyle::IsDisplayListItem feeds ListMarker creation for both
	// LayoutListItem and LayoutInlineListItem, list_marker.cc:72-80 @
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). Placement — inside as the
	// first in-flow child vs outside via the carry/claim protocol — is
	// decided by MarkerShouldBeInside.
	if !style.IsListItemDisplay() {
		return nil
	}
	markerInside := style.MarkerShouldBeInside()

	markerStyle, hasContentProperty, contentValues := b.resolveMarkerStyle(node, style, markerInside)

	// Create a synthetic ::marker DOM node as the origin for the counter scope,
	// then enter that scope before resolving content. Per CSS Pseudo-4
	// pseudo-element ordering the ::marker comes before ::before / children /
	// ::after; Blink runs EnterObject for the marker as part of that traversal.
	// Paired with LeaveObject on return.
	markerNode := b.newPseudoNode("marker", node, markerStyle)
	b.counterCtx.EnterObject(markerNode, markerStyle, nil)
	defer b.counterCtx.LeaveObject(markerNode, markerStyle)

	children, category, generate := b.buildMarkerChildren(node, style, markerStyle, markerNode, hasContentProperty, contentValues)
	if !generate {
		return nil
	}

	// isMarkerNode lets the ::first-letter walk (and other consumers) skip this
	// generated subtree per CSS Pseudo-4 §3.3 — the originating list-item's own
	// marker is not part of first-letter consideration.
	return &LayoutInputNode{
		DOMNode:         markerNode,
		style:           markerStyle,
		isMarkerNode:    true,
		MarkerIsOutside: !markerInside,
		MarkerCategory:  category,
		children:        children,
	}
}

// resolveMarkerStyle builds the ::marker box's computed style and returns it
// with any author-set content (resolved later, inside the marker's counter
// scope). With author ::marker rules it computes the pseudo style and captures
// content values; otherwise it builds a default style carrying ONLY the list
// item's inherited properties (a li's border/margin/padding must not leak onto
// its marker — Blink ListMarker::UpdateMarkerContentIfNeeded, list_marker.cc:
// 320-323 @ 4883d11f) plus the UA ::marker defaults (text-transform:none,
// tabular-nums, unicode-bidi:isolate; see markerUADefaults). It then applies
// the position-driven display adjustment — outside markers become inline-block
// with white-space:pre (StyleAdjuster::AdjustStyleForMarker,
// style_adjuster.cc:479-515 @ 43cee02dc59fdad798675a735737510ecf0c9064) — and
// neutralizes letter-/word-spacing on symbol markers.
//
// The marker of a pseudo-element list item (::before/::after with
// display:list-item) is a nested pseudo-element. Blink resolves its style
// with the pseudo-element's as parent (PseudoElement::
// CustomStyleForLayoutObject, core/dom/pseudo_element.cc:385-391), matching
// rules on the element the pseudo-element belongs to
// (ElementResolveContext, core/css/resolver/element_resolve_context.cc:
// 98-105), both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, under the name
// css.NestedMarkerPseudoElement gives it (WPT nested-marker-styling and
// nested-marker).
func (b *LayoutTreeBuilder) resolveMarkerStyle(node *html.Node, style *css.Style, markerInside bool) (markerStyle *css.Style, hasContentProperty bool, contentValues []css.ContentValue) {
	originating, markerPseudo, addressable := node, "marker", true
	if listItemPseudo, ok := strings.CutPrefix(node.TagName, "::"); ok {
		originating = node.Parent
		markerPseudo, addressable = css.NestedMarkerPseudoElement(listItemPseudo)
	}
	if addressable && css.HasPseudoElementRules(originating, markerPseudo, b.stylesheets, b.viewportWidth, b.viewportHeight) {
		markerStyle = css.ComputePseudoElementStyle(originating, markerPseudo, b.stylesheets, b.viewportWidth, b.viewportHeight, style)
		// "Author declared content" (any value, incl. none/normal) must be
		// tracked separately from "content has renderable values". `content`
		// is non-inherited and never stamped by the ::marker UA defaults, so a
		// present key means the author wrote it. With content:none Blink hides
		// the marker entirely (ContentBehavesAsNormal()==false → no marker box,
		// list_marker.cc UpdateMarkerContentIfNeeded), so the list-style-type /
		// -image fallback in buildMarkerChildren must be suppressed — keying
		// only off renderable values (GetContentValues) would wrongly render
		// the bullet (WPT marker-content-019).
		if _, declared := markerStyle.Get("content"); declared {
			hasContentProperty = true
		}
		if cv, ok := markerStyle.GetContentValues(); ok {
			contentValues = cv
		}
	} else {
		markerStyle = css.CreateAnonymousStyleWithDisplay(style, "inline")
		css.ApplyMarkerUADefaults(markerStyle)
	}

	// Web Animations targeting the ::marker apply above the UA/author marker
	// cascade, filtered to ::marker-valid properties — Blink adds
	// CSSProperty::kValidForMarker to the cascade filter when applying
	// interpolations to a kPseudoIdMarker style (StyleResolver::
	// ApplyAnimatedStyle, style_resolver.cc:2626-2636 @ 43cee02d). The
	// position-driven adjustments below still run after, matching Blink's
	// resolver→StyleAdjuster order.
	if len(node.MarkerAnimatedStyle) > 0 {
		css.ApplyMarkerAnimatedStyle(markerStyle, node.MarkerAnimatedStyle)
	}

	if markerInside {
		markerStyle.Set("display", "inline")
		// CSS Text Decor 3 §2.1: an inside ::marker is a non-atomic inline that
		// accumulates the originating list item's text-decoration (so the marker
		// text is underlined/etc.). The marker style is built post-cascade and
		// never runs ResolveAppliedTextDecorations, so carry the originating
		// element's accumulated vector across explicitly — mirroring Blink, where
		// an inside marker inherits the decoration (StyleAdjuster sets
		// BaseTextDecorationData from the parent, style_adjuster.cc:1298-1299
		// @ 5992657f556bcd9d207a4aca187488462f027cab). The default path's
		// CreateAnonymousStyleWithDisplay already copied it; the author
		// ::marker cascade path did not. WPT
		// css-pseudo/marker-text-decoration-skip-ink.
		markerStyle.InheritAppliedTextDecorationsFrom(style)
	} else {
		markerStyle.Set("display", "inline-block")
		// "Do not break inside the marker, and honor the trailing spaces" —
		// the outside branch of AdjustStyleForMarker (style_adjuster.cc:502-507
		// @ 43cee02dc59fdad798675a735737510ecf0c9064). This is the ONLY source
		// of white-space:pre on markers; marker.css sets none, so inside
		// markers keep the inherited value.
		markerStyle.Set("white-space", "pre")
		// An outside marker is an atomic inline-block (AdjustStyleForMarker,
		// style_adjuster.cc:500), so StopPropagateTextDecorations
		// (style_adjuster.cc:387-394) is true and StyleAdjuster nulls its
		// BaseTextDecorationData (:1294-1296), all @
		// 5992657f556bcd9d207a4aca187488462f027cab. Drop the vector the
		// anonymous-style builder copied from the list item.
		markerStyle.AppliedTextDecorations = nil
	}

	// Letter-spacing / word-spacing must not affect a predefined SYMBOL marker
	// (disc/circle/square/disclosure). Blink draws these as shapes, not text, so
	// a text-spacing property cannot touch them — verified against the WPT
	// css-pseudo/marker-letter-spacing refs, which render the disc plain while
	// the numeric/string/content markers DO show spacing. louis14 renders the
	// symbol as the bullet glyph text "• "; without this it would pick up a
	// spurious letter-spacing unit on the suffix space.
	if !hasContentProperty && !generatesMarkerImage(style) &&
		GetListStyleCategory(style) == CategorySymbol {
		markerStyle.Set("letter-spacing", "normal")
		markerStyle.Set("word-spacing", "normal")
	}
	return markerStyle, hasContentProperty, contentValues
}

// buildMarkerChildren resolves the marker's content into the marker box's
// children and category. generate is false when no marker box should be
// produced (list-style-type:none, content:none, or an unpaintable image).
// Must be called within the marker's counter scope so counter() reads resolve
// against the marker origin. Mirrors Blink ListMarker::MarkerText /
// UpdateMarkerContentIfNeeded (list_marker.cc @ 4883d11f).
func (b *LayoutTreeBuilder) buildMarkerChildren(node *html.Node, style, markerStyle *css.Style, markerNode *html.Node, hasContentProperty bool, contentValues []css.ContentValue) (children []*LayoutInputNode, category ListStyleCategory, generate bool) {
	// Author ::marker `content` (CSS Lists 3 §content-property) replaces the
	// generated marker entirely — strings, images, counters and quotes in
	// document order — taking precedence over BOTH list-style-type and
	// list-style-image. content:none/normal leaves no renderable values, so the
	// marker box is suppressed and the list-style fallbacks below are skipped.
	// Mirrors Blink ListMarker::UpdateMarkerContentIfNeeded (custom content
	// overrides the list-style marker; list_marker.cc @ 4883d11f).
	if hasContentProperty {
		children = b.buildMarkerContentChildren(contentValues, node, markerNode, markerStyle, style)
		if len(children) == 0 {
			return nil, CategoryNone, false
		}
		return children, GetListStyleCategory(style), true
	}

	// Image marker: list-style-image takes precedence over list-style-type
	// (including `none`). The marker is the image (createListMarkerImage) and
	// a single trailing space (list_marker.cc:168-172 @ 4883d11f); an image
	// louis14 cannot show suppresses the marker.
	if generatesMarkerImage(style) {
		image := b.createListMarkerImage(style, markerNode)
		if image == nil {
			return nil, CategoryNone, false
		}
		spaceNode := &html.Node{Type: html.TextNode, Text: " ", Parent: markerNode}
		return []*LayoutInputNode{image, {DOMNode: spaceNode, style: markerStyle}}, CategoryNone, true
	}

	// Fall back to list-style-type (no author ::marker content was declared):
	// ListMarker::MarkerText with kWithPrefixSuffix
	// (core/layout/list/list_marker.cc:159-215 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	var markerContent string
	category = GetListStyleCategory(style)
	switch category {
	case CategoryNone:
		return nil, CategoryNone, false
	case CategoryStaticString:
		// The string is the marker text, verbatim, with no suffix.
		markerContent = string(style.GetListStyleType())
	case CategorySymbol:
		markerContent = symbolMarkerText(b.findCounterStyle(string(style.GetListStyleType()), style.ListStyleTypeTreeScope()))
	case CategoryLanguage:
		counterStyle := b.findCounterStyle(string(style.GetListStyleType()), style.ListStyleTypeTreeScope())
		markerContent = counterStyle.GenerateRepresentationWithPrefixAndSuffix(b.listItemOrdinal(node))
	}

	if markerContent == "" {
		return nil, CategoryNone, false
	}

	textNode := &html.Node{Type: html.TextNode, Text: markerContent, Parent: markerNode}
	return []*LayoutInputNode{{DOMNode: textNode, style: markerStyle}}, category, true
}

// applyImplicitListItemStep applies the implicit list-item counter step for
// a list item (real node or ::before/::after pseudo): +1, or -1 when the
// list-item counter it updates is reversed (CSS Lists 3 §6.1;
// IsCounterReversed — a fresh counter past a style-containment boundary
// never is). Suppressed
// when the element has an explicit counter-increment or counter-set on
// list-item — per HTML's ordinal-value algorithm (Blink
// ListItemOrdinal::CalcValue @ 4883d11f) a valued item takes exactly that
// number, and the implicit step runs after EnterObject applied the set, so
// it would otherwise override it. Also suppressed for the auto-count form
// of reversed(list-item), whose computed initial already encodes this
// item's contribution. Stale counter entries are removed first, as Blink
// ProcessCounter does — the implicit path bypasses ProcessCounter, so
// without it a sibling list's exited scope would be mutated.
func (b *LayoutTreeBuilder) applyImplicitListItemStep(node *html.Node, style *css.Style) {
	if _, ok := counterIncrementValue(style, "list-item"); ok {
		return
	}
	if _, ok := counterSetValue(style, "list-item"); ok {
		return
	}
	// Prune first: the direction is the counter this step updates, and a
	// stale entry left by an exited scope is not it.
	b.counterCtx.RemoveStaleCounters(node, "list-item")
	step := 1
	if b.counterCtx.IsCounterReversed("list-item") {
		if b.counterCtx.HasAutoReversedCounter(node, "list-item") {
			return
		}
		step = -1
	}
	b.counterCtx.UpdateCounterValue(node, "list-item", css.CounterIncrementType, step)
}

// isListElement reports whether n is an <ol>, <ul> or <menu>, the elements
// ListItemOrdinal::IsListOwner asks about (html/list_item_ordinal.cc:29-31 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isListElement(n *html.Node) bool {
	switch n.TagName {
	case "ol", "ul", "menu":
		return true
	}
	return false
}

// isListOwnerElement reports whether n is an <ol>, <ul> or <menu> that
// generates a box, whose items form their own list (ListItemOrdinal::
// IsListOwner, html/list_item_ordinal.cc:21-36 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; ListOwnerMustHaveCSSBox is
// stable). Style containment, which Blink also counts as a list owner, is
// handled by the callers' containment checks.
func (b *LayoutTreeBuilder) isListOwnerElement(n *html.Node) bool {
	if !isListElement(n) {
		return false
	}
	st := b.styles[n]
	if st == nil {
		return false
	}
	d := st.GetDisplay()
	return d != css.DisplayNone && d != css.DisplayContents
}

// enclosingList is ListItemOrdinal::EnclosingList (html/list_item_ordinal.cc:
// 84-115 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) with
// CSSListCounterAccounting off (experimental, platform/
// runtime_enabled_features.json5:1779): the nearest ancestor that is a list
// owner — a list element with a box or an element with style containment
// (IsListOwner, :21-36) — and, when there is none, the item's parent, which
// "acts as our list for purposes of determining what other list items
// should be numbered as part of the same list".
func (b *LayoutTreeBuilder) enclosingList(item *html.Node) *html.Node {
	var firstNode *html.Node
	for parent := html.FlatTreeTraversalParent(item); parent != nil; parent = html.FlatTreeTraversalParent(parent) {
		if b.isListOwnerElement(parent) {
			return parent
		}
		if st := b.styles[parent]; st != nil && st.ShouldApplyStyleContainment() {
			return parent
		}
		if firstNode == nil {
			firstNode = parent
		}
	}
	return firstNode
}

// listItemOrdinal returns the list-item counter value for a marker.
//
// Blink numbers markers with ListItemOrdinal, which walks the flat tree, and
// keeps the counters context for counter(list-item). louis14 numbers them from the
// counters context when list-item is in scope there (established by the
// list's counter-reset, e.g. reversed(list-item) or list-item N), and by
// counting flat tree siblings otherwise. The two agree while the counter's
// scope is the item's enclosing list. They part for a display: contents list with
// no list owner above it: it resets no counter (EnterObject skips it) yet
// EnclosingList still returns it, as the item's parent, so that case takes
// ListItemOrdinal's own path.
func (b *LayoutTreeBuilder) listItemOrdinal(node *html.Node) int {
	if list := b.enclosingList(node); list != nil && isListElement(list) && !b.isListOwnerElement(list) {
		return b.calcListItemOrdinalValue(list, node)
	}
	if b.counterCtx.IsCounterInScope(node, "list-item") {
		return b.counterCtx.GetCounterValues(node, "list-item", true)[0]
	}
	return b.getListItemCounterValue(node)
}

// listItemOrdinals are the ordinals of one list's items: by element, and by
// pseudo-element name ("before", "after") for the list's own ::before and
// ::after.
type listItemOrdinals struct {
	elements map[*html.Node]int
	pseudos  map[string]int
}

// calcListItemOrdinalValue is ListItemOrdinal::Value (html/
// list_item_ordinal.cc:273-279 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// for an item whose enclosing list is its parent, a display: contents list:
// the value CalcValue gave it, kept. Blink keeps it in the item's
// ListItemOrdinal (value_) and a reversed list's item count in the <ol>
// (HTMLOListElement::initial_counter_for_reversed_, html/
// html_olist_element.h:68-76); here both live for the build, per list, and
// the first item asked for calculates them all.
func (b *LayoutTreeBuilder) calcListItemOrdinalValue(list, item *html.Node) int {
	ordinals, ok := b.listItemOrdinals[list]
	if !ok {
		ordinals = b.calcListItemOrdinals(list)
		if b.listItemOrdinals == nil {
			b.listItemOrdinals = make(map[*html.Node]listItemOrdinals)
		}
		b.listItemOrdinals[list] = ordinals
	}
	if value, ok := ordinals.elements[item]; ok {
		return value
	}
	// The synthetic node createPseudoElement makes for the list's ::before
	// or ::after.
	return ordinals.pseudos[strings.TrimPrefix(item.TagName, "::")]
}

// calcListItemOrdinals is ListItemOrdinal::CalcValue (html/
// list_item_ordinal.cc:207-271 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// for every item of a display: contents list that is its items' enclosing
// list, with CSSListCounterAccounting and CSSCounterResetReversed off (both
// experimental, platform/runtime_enabled_features.json5:1779, :1632):
//   - the first item takes the list's initial counter, which only an <ol>
//     has (HTMLOListElement::InitialCounter and IsReversed, html/
//     html_olist_element.h:42-47, :56-61): its start, else the number of
//     its items when reversed, else 1 (:265-268);
//   - every later item takes the previous item's value plus its step
//     (:263-264, :270): 1, or -1 when the list is reversed (:232), or the
//     item's own counter-increment plus its counter-reset
//     (value_step = directives.CombinedValue(), :238-240);
//   - an item with counter-set takes that value (:235-237;
//     CounterDirectives::CombinedValue, core/style/
//     counter_directives.h:113-125), which is also how <li value> arrives
//     (pkg/css maps it to counter-set).
//
// The values run from the first item to the last instead of recursing
// through PreviousListItem (:148-191), whose previous item of the same list
// is here the previous sibling that is a list item, the list's own
// ::before and ::after included.
func (b *LayoutTreeBuilder) calcListItemOrdinals(list *html.Node) listItemOrdinals {
	step, value := 1, 0
	if list.TagName == "ol" {
		_, reversed := list.GetAttribute("reversed")
		initial, hasStart := 1, false
		if start, ok := list.GetAttribute("start"); ok {
			if n, err := strconv.Atoi(start); err == nil {
				initial, hasStart = n, true
			}
		}
		if reversed && !hasStart {
			initial = b.initialCounterForReversedOrderedList(list)
		}
		// The first item's base is one step before the initial counter.
		if reversed {
			step, value = -1, initial+1
		} else {
			value = initial - 1
		}
	}
	// base::saturated_cast<int> of an int64 sum (:270; CombinedValue).
	saturate := func(sum int) int { return max(math.MinInt32, min(math.MaxInt32, sum)) }
	ordinals := listItemOrdinals{elements: make(map[*html.Node]int), pseudos: make(map[string]int)}
	for _, child := range b.listItemTraversalChildren(list) {
		if !child.style.IsListItemDisplay() {
			continue
		}
		if set, ok := counterSetValue(child.style, "list-item"); ok {
			value = set
		} else {
			itemStep := step
			if increment, ok := counterIncrementValue(child.style, "list-item"); ok {
				reset, _ := counterResetValue(child.style, "list-item")
				itemStep = saturate(reset + increment)
			}
			value = saturate(value + itemStep)
		}
		if child.node != nil {
			ordinals.elements[child.node] = value
		} else {
			ordinals.pseudos[child.pseudo] = value
		}
	}
	return ordinals
}

// isSkippedByListItemCount reports whether counting the items of an <ol>
// leaves out element n with all it holds: a list owner (IsListOwner, html/
// list_item_ordinal.cc:21-36 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// or a table column or column group, in which no list item has a layout
// object (isChildAllowed) and so none has an ordinal (ListItemOrdinal::Get,
// :66-74 @ same SHA).
func (b *LayoutTreeBuilder) isSkippedByListItemCount(n *html.Node, style *css.Style) bool {
	return b.isListOwnerElement(n) ||
		style != nil && (style.ShouldApplyStyleContainment() || isTableColumnDisplay(layoutObjectDisplay(n, style)))
}

// initialCounterForReversedOrderedList is ListItemOrdinal::
// InitialCounterForReversedOrderedList (html/list_item_ordinal.cc:359-369 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) with CSSListCounterAccounting
// off: the number of list items NextListItem (:118-145) finds below the
// list, at any depth, a list owner skipped with all it holds.
func (b *LayoutTreeBuilder) initialCounterForReversedOrderedList(list *html.Node) int {
	count := 0
	var visit func(parent *html.Node)
	visit = func(parent *html.Node) {
		for _, child := range b.listItemTraversalChildren(parent) {
			if child.node != nil && b.isSkippedByListItemCount(child.node, child.style) {
				continue
			}
			if child.style.IsListItemDisplay() {
				count++
			}
			if child.node != nil {
				visit(child.node)
			}
		}
	}
	visit(list)
	return count
}

// listItemTraversalChild is one child of an element in the order
// LayoutTreeBuilderTraversal walks them: an element (node set), or the
// element's own ::before or ::after (pseudo set).
type listItemTraversalChild struct {
	node   *html.Node
	pseudo string
	style  *css.Style
}

// listItemTraversalChildren returns parent's ::before, its element children
// and its ::after, leaving out those that have no box and so no ordinal
// (ListItemOrdinal::Get, html/list_item_ordinal.cc:66-74 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *LayoutTreeBuilder) listItemTraversalChildren(parent *html.Node) []listItemTraversalChild {
	b.listItemTraversals++
	parentStyle := b.styles[parent]
	var children []listItemTraversalChild
	addPseudo := func(pseudo string) {
		if style := b.computePseudoStyleForScan(parent, parentStyle, pseudo); style != nil && pseudoElementHasBox(style) {
			children = append(children, listItemTraversalChild{pseudo: pseudo, style: style})
		}
	}
	addPseudo("before")
	for child, style := range b.layoutElementChildren(parent) {
		children = append(children, listItemTraversalChild{node: child, style: style})
	}
	addPseudo("after")
	return children
}

// isBlockContainer returns true for display types that are block containers
// (can have block-level or inline-level children that trigger anonymous blocks).
func isBlockContainer(d css.DisplayType) bool {
	switch d {
	case css.DisplayBlock, css.DisplayListItem, css.DisplayFlowRoot,
		css.DisplayInlineBlock,
		css.DisplayTableCell, css.DisplayTableCaption:
		return true
	}
	return false
}

// isBlockContainerStyle is isBlockContainer with the raw display value in
// hand: `inline flow-root list-item` folds into DisplayInlineListItem in
// GetDisplay() but IS a block container (its children get anonymous-block
// treatment), while a pure `inline list-item` is a true inline box and is
// not. Mirrors Blink's kInlineFlowRootListItem vs kInlineListItem split.
func isBlockContainerStyle(st *css.Style) bool {
	if st == nil {
		return false
	}
	d := st.GetDisplay()
	return isBlockContainer(d) || (d == css.DisplayInlineListItem && !st.IsInlineBoxListItem())
}

// appendOutOfFlowAndFloats appends the floats and out-of-flow boxes of run to
// dst: they stay direct children of the block container rather than sit in an
// anonymous block. The rest of run is white space, which is discarded.
func appendOutOfFlowAndFloats(dst, run []*LayoutInputNode) []*LayoutInputNode {
	for _, n := range run {
		if isOutOfFlowOrFloat(n) {
			dst = append(dst, n)
		}
	}
	return dst
}

// isWhitespaceOnly returns true if the run contains only whitespace text nodes
// (and possibly floats/abs-pos). CSS 2.1 §9.2.2.1: whitespace-only anonymous
// blocks between block-level boxes are not rendered.
func isWhitespaceOnly(run []*LayoutInputNode) bool {
	for _, child := range run {
		if isOutOfFlowOrFloat(child) {
			continue // neutral — ignore for whitespace check
		}
		if !child.IsText() {
			return false
		}
		if !containsOnlyWhitespaceOrEmpty(child.TextContent()) {
			return false
		}
	}
	return true
}

// containsOnlyWhitespaceOrEmpty reports whether s is empty or ASCII white
// space throughout (text.IsASCIISpace): text that needs no box of its own
// where white space between boxes is dropped. A no-break space, U+3000 or
// any other Unicode space is content. Mirrors the
// ContainsOnlyWhitespaceOrEmpty that Text::TextLayoutObjectIsNeeded asks
// (core/dom/text.cc:294-295 and core/dom/character_data.cc:185-187 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Collected text content is
// isCSSWhitespaceOnly's.
func containsOnlyWhitespaceOrEmpty(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return !text.IsASCIISpace(r) }) < 0
}

// isInlineBox reports whether node is a non-atomic inline box (Blink's
// LayoutInline) whose block-level children become block-in-inline.
func isInlineBox(node *LayoutInputNode) bool {
	if node.IsText() || node.IsAnonymous() || node.DOMNode == nil || html.IsReplacedOrFormControl(node.DOMNode) {
		return false
	}
	s := node.Style()
	if s == nil {
		return false
	}
	// A `display: inline list-item` box is a LayoutInline too
	// (LayoutInlineListItem, layout_inline_list_item.h @ a9f50e522efa).
	d := s.GetDisplay()
	return d == css.DisplayInline || (d == css.DisplayInlineListItem && s.IsInlineBoxListItem())
}

// wrapBlockInInlineChildren gives every inline box among children (and,
// recursively, among their inline descendants) block-in-inline wrappers
// for its block-level children. The inline is not split: each run of
// consecutive block-level children goes into one anonymous block that
// stays a child of the inline, and any inline-level, floating or
// out-of-flow child ends the run. The wrapper inherits from the inline,
// except for its direction, which comes from the containing block.
// Mirrors LayoutInline::AddChildAsBlockInInline and
// CreateAnonymousContainerForBlockChildren (layout_inline.cc:320-375 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *LayoutTreeBuilder) wrapBlockInInlineChildren(children []*LayoutInputNode, containingBlockStyle *css.Style) {
	if containingBlockStyle == nil || !isBlockContainerStyle(containingBlockStyle) {
		return
	}
	for _, child := range children {
		addBlockInInlineWrappers(child, containingBlockStyle)
	}
}

func addBlockInInlineWrappers(inline *LayoutInputNode, containingBlockStyle *css.Style) {
	if !isInlineBox(inline) {
		return
	}
	var out []*LayoutInputNode
	var wrapper *LayoutInputNode
	for _, child := range inline.children {
		if isBlockLevel(child) {
			if wrapper == nil {
				style := css.CreateAnonymousStyleWithDisplay(inline.Style(), string(css.DisplayBlock))
				style.Set("direction", string(containingBlockStyle.GetDirection()))
				wrapper = &LayoutInputNode{style: style, isAnonymous: true, isBlockInInline: true}
				out = append(out, wrapper)
			}
			wrapper.children = append(wrapper.children, child)
			continue
		}
		wrapper = nil
		addBlockInInlineWrappers(child, containingBlockStyle)
		out = append(out, child)
	}
	inline.children = out
}

// computeFirstLineStyle checks if a block container has matching ::first-line
// rules and, if so, computes the pseudo-element style and stores it on the
// LayoutInputNode. The style is later applied to inline items on the first
// formatted line during inline layout.
func (b *LayoutTreeBuilder) computeFirstLineStyle(lin *LayoutInputNode, node *html.Node, parentStyle *css.Style) {
	if node == nil || node.Type != html.ElementNode {
		return
	}
	if parentStyle == nil || !canHaveFirstLine(node, parentStyle) {
		return
	}
	if !css.HasFirstLineRules(node, b.stylesheets, b.viewportWidth, b.viewportHeight) {
		return
	}

	lin.FirstLineStyle = b.resolveFirstLineStyle(node, parentStyle)
}

// isFirstLetterContainer returns true for display types whose first
// formatted line can host a ::first-letter pseudo-element. Per CSS
// Pseudo-4 §3.3 this is "block container" plus the inline-level
// formatting-context-establishing variants (inline-block, inline
// list-item / inline flow-root list-item) — Blink's
// FirstLetterPseudoElement::FirstLetterTextLayoutObject treats these
// identically because each starts its own first-line. Narrower than
// isBlockContainer (which also gates anonymous block generation), so we
// keep it local to the first-letter machinery.
func isFirstLetterContainer(d css.DisplayType) bool {
	if isBlockContainer(d) {
		return true
	}
	return d == css.DisplayInlineListItem
}

// applyFirstLetterSplit implements CSS 2.1 §12.2 ::first-letter pseudo-element.
// If a block container has matching ::first-letter rules, the first letter of
// the first inline text is wrapped in a synthetic inline span with that style.
func (b *LayoutTreeBuilder) applyFirstLetterSplit(
	children []*LayoutInputNode, node *html.Node, parentStyle *css.Style,
) []*LayoutInputNode {
	if node == nil || node.Type != html.ElementNode {
		return children
	}
	if parentStyle == nil || !isFirstLetterContainer(parentStyle.GetDisplay()) || !canHaveGeneratedChildren(node) {
		return children
	}
	if !css.HasFirstLetterRules(node, b.stylesheets, b.viewportWidth, b.viewportHeight) {
		return children
	}

	// Find and split the first non-whitespace character in the inline content.
	// We only look at direct text children or text inside inline children.
	// Pass node and parentStyle so walkFirstLetter can compute the correct
	// pseudo-element style based on the actual containing element's style,
	// not just the originating block's style (mirrors Blink's
	// FirstLetterPseudoElement::StyleForFirstLetter). Break preservation is
	// decided per text node inside the walk (see firstLetterScanSource).
	return b.splitFirstLetter(children, node, parentStyle)
}

// initialLetterBlockStartMargin returns the drop block-start margin for an
// initial-letter float (horizontal text): max(0, lineHeight*size - bigAscent -
// paraLineDescent), where bigAscent is the scaled letter's ascent and
// paraLineDescent is the paragraph font descent plus half-leading.
//
// This is the letter's absolute block position for BOTH drop and `raise`: for
// raise the surrounding text is shifted DOWN and the letter placed UP by the same
// block-start-adjust lineHeight*(size-sink) (handled in inline layout, LOU-289
// part 3), and those two cancel so the letter's own margin is the unchanged drop
// offset. Mirrors Blink ComputeInitialLetterBoxBlockOffset
// (initial_letter_utils.cc:24-105 @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func initialLetterBlockStartMargin(size, lineHeight, bigAscent, paraLineDescent float64) float64 {
	off := lineHeight*size - bigAscent - paraLineDescent
	if off < 0 {
		return 0
	}
	return off
}

// initialLetterTextShift returns the block-start-adjust by which an
// initial-letter float's surrounding paragraph text is shifted down (and the
// letter itself raised to the visual top): lineHeight*(ceil(size) - sink) for
// `raise`, otherwise 0. Only the `raise` keyword is modelled — bare-number / drop
// and explicit-sink produce no shift (matching pre-LOU-289 behavior).
//
// Gating on Raise and using ceil(size) (not the raw float) is required: for a
// bare fractional size like `2.5`, GetInitialLetter sets Sink = floor(size) = 2,
// so a naive lineHeight*(size-sink) would shift a plain drop by half a line.
// Blink ceils size to an integer and treats the bare-number sink as size (no
// shift). Mirrors Blink ComputeInitialLetterBoxBlockOffset's block_start_adjust
// (initial_letter_utils.cc:38-69 @ 4883d11fef).
func initialLetterTextShift(il css.InitialLetterValue, lineHeight float64) float64 {
	if !il.Raise {
		return 0
	}
	shift := lineHeight * (math.Ceil(il.Size) - float64(il.Sink))
	if shift < 0 {
		return 0
	}
	return shift
}

// applyInitialLetter mutates the ::first-letter style `flStyle` into an
// initial-letter box when it declares the `initial-letter` property
// (CSS Inline Layout 3 §7.3). The box is realised as an inline-start float
// whose font is scaled so its cap-height spans <size> line-boxes, and which is
// dropped (its block-start offset) so the surrounding lines flow around it.
//
// This mirrors the two Blink steps, faithfully ported into our model:
//
//   - Font scaling — StyleResolver::ComputeInitialLetterFont
//     (style_resolver.cc:3658-3695 @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f):
//     desired_cap_height = line_height * (size - 1) + cap_height_of_para
//     adjusted_font_size = desired_cap_height * font_size / cap_height
//     The big and paragraph fonts share a family here, so cap_height scales
//     linearly with size: cap_height/font_size == cap_height_of_para/para_size.
//     We therefore use the paragraph's measured cap-ratio rather than
//     re-measuring the big font, which is exact for a single family.
//
//   - Block-position offset — ComputeInitialLetterBoxBlockOffset
//     (initial_letter_utils.cc:22-105 @ 4883d11fef): for the drop case
//     (size >= sink, horizontal text)
//     block_offset = line_height * size - big_ascent - para_line_descent
//     where para_line_descent is the paragraph font descent plus its half-
//     leading (CalculateLeadingSpace + AddLeading in line_utils.h). The float
//     carries this as a block-start margin.
//
// Reusing CapHeight (pkg/css/style.go) per the project rule: no hardcoded cap
// ratio — the cap-unit 0.7em heuristic is used only when CapHeight is unmeasured.
func (b *LayoutTreeBuilder) applyInitialLetter(flStyle, parentStyle *css.Style) {
	if flStyle == nil || parentStyle == nil {
		return
	}
	il := flStyle.GetInitialLetter()
	if !il.Set {
		return
	}

	paraFontSize := parentStyle.GetFontSize()
	lineHeight := parentStyle.GetLineHeight()
	if paraFontSize <= 0 || lineHeight <= 0 {
		return
	}

	// Paragraph cap-height: prefer the measured OS/2 sCapHeight (Style.CapHeight,
	// set by the cascade's Style.UpdateFont). Fall back to the spec's 0.7em
	// heuristic only when unmeasured.
	paraCap := parentStyle.CapHeight
	if paraCap <= 0 {
		paraCap = 0.7 * paraFontSize
	}

	// ComputeInitialLetterFont: scale so the big font's cap-height spans
	// (size-1) line-boxes plus one paragraph cap-height.
	desiredCapHeight := lineHeight*(il.Size-1) + paraCap
	capRatio := paraCap / paraFontSize
	adjustedFontSize := desiredCapHeight / capRatio
	if adjustedFontSize <= 0 {
		return
	}

	// The big initial-letter font ascent, measured at the adjusted size.
	bigFontPath := resolveFontPath(flStyle, b.fontConfig)
	bigAscent := text.FontAscentFromFont(adjustedFontSize, bigFontPath, nil)
	if bigAscent <= 0 {
		bigAscent = capRatio * adjustedFontSize
	}

	// Paragraph line descent = font descent + half-leading on the descent side
	// (CalculateLeadingSpace → AddLeading). Half-leading is split from the
	// difference between the computed line-height and the font's em-height.
	paraFontPath := resolveFontPath(parentStyle, b.fontConfig)
	paraAscent := text.FontAscentFromFont(paraFontSize, paraFontPath, nil)
	paraDescent := text.FontDescentFromFont(paraFontSize, paraFontPath, nil)
	_, descLeading := calculateLeadingSpace(lineHeight, paraAscent+paraDescent)
	paraLineDescent := paraDescent + descLeading

	// Block-start margin (horizontal text) = the drop offset, the letter's
	// absolute block position for both drop and `raise`. For raise, inline layout
	// shifts the surrounding text down and the letter up by equal-and-opposite
	// block-start-adjust (LOU-289 part 3, inline_layout.go), so the letter's own
	// margin stays the drop offset. Mirrors Blink ComputeInitialLetterBoxBlockOffset
	// (initial_letter_utils.cc:24-105 @ 4883d11fef).
	blockOffset := initialLetterBlockStartMargin(il.Size, lineHeight, bigAscent, paraLineDescent)

	// Realise the initial-letter box as an inline-start float. font-size and
	// line-height are overridden (CSS Inline Layout 3 §7.5.1 — the author's
	// font-size/line-height on ::first-letter do not apply to the box); the
	// float hugs the scaled glyph (line-height == 1em of the adjusted font).
	floatSide := "left"
	if parentStyle.GetDirection() == css.DirectionRTL {
		floatSide = "right"
	}
	fontSizePx := pixels(adjustedFontSize)
	flStyle.Set("float", floatSide)
	flStyle.Set("font-size", fontSizePx)
	flStyle.Set("line-height", fontSizePx)
	flStyle.Set("margin-top", pixels(blockOffset))
	// The cascade built flStyle's font at the author's ::first-letter size;
	// re-build it at the initial-letter size so the used size and metrics
	// follow. Blink likewise gives the initial-letter text a new Font at the
	// adjusted size with the same FontSelector (StyleForInitialLetterText,
	// core/css/resolver/style_resolver.cc:3996 @
	// 5992657f556bcd9d207a4aca187488462f027cab).
	flStyle.UpdateFont(nil)
	flStyle.UpdateLineHeight()
}

// whiteSpacePreservesBreaks reports whether the given white-space value
// preserves newline characters. Mirrors Blink's ShouldPreserveBreaks @
// 4883d11fef which is true for pre, pre-wrap, pre-line and break-spaces.
func whiteSpacePreservesBreaks(ws css.WhiteSpace) bool {
	switch ws {
	case css.WhiteSpacePre, css.WhiteSpacePreWrap, css.WhiteSpacePreLine, css.WhiteSpaceBreakSpaces:
		return true
	}
	return false
}

// isFirstLetterPunctuation reports whether r is a punctuation character that
// should be included in the ::first-letter pseudo-element per CSS Pseudo-4 §3.2.
// Mirrors Blink's IsPunctuationForFirstLetter (Po/Ps/Pe/Pi/Pf only — Pd and Pc
// are deliberately excluded). Blink reference: third_party/blink/renderer/
// core/dom/first_letter_pseudo_element.cc @ Chromium 4883d11fef.
func isFirstLetterPunctuation(r rune) bool {
	return unicode.Is(unicode.Po, r) ||
		unicode.Is(unicode.Ps, r) ||
		unicode.Is(unicode.Pe, r) ||
		unicode.Is(unicode.Pi, r) ||
		unicode.Is(unicode.Pf, r)
}

// firstLetterPunctuationState tracks the cross-text-node accumulation state
// used by Blink's FirstLetterPseudoElement::FirstLetterLength @ 4883d11fef:
//
//   - firstLetterPunctNotSeen:  initial; leading spaces and leading punctuation
//     may both be skipped/consumed.
//   - firstLetterPunctSeen:     only punctuation has been found so far in
//     earlier text nodes; subsequent leading spaces are no longer allowed
//     but more leading punctuation may still be accumulated.
//   - firstLetterPunctDisallow: a typographic letter unit has been found;
//     further leading punctuation in later text nodes is rejected.
type firstLetterPunctuationState int

const (
	firstLetterPunctNotSeen firstLetterPunctuationState = iota
	firstLetterPunctSeen
	firstLetterPunctDisallow
)

// isFirstLetterSpace reports whether r is whitespace skipped by the
// ::first-letter algorithm. Mirrors Blink's IsSpaceForFirstLetter at
// 4883d11fef: ASCII space/tab and U+00A0 NO-BREAK SPACE are always
// treated as skippable spaces; LF/CR are skippable only when not
// preserving line breaks (i.e. with white-space: normal/nowrap, not
// pre/pre-wrap/pre-line). When preserveBreaks is true, leading LF/CR
// is NOT a skippable space and instead terminates first-letter
// discovery via isFirstLetterNewline.
func isFirstLetterSpace(r rune, preserveBreaks bool) bool {
	switch r {
	case ' ', '\t', ' ':
		return true
	case '\n', '\r':
		return !preserveBreaks
	}
	return false
}

// isFirstLetterNewline reports whether r is a line-break character.
// Mirrors Blink's IsNewLine — used to terminate first-letter discovery
// when the leading non-space character is a newline (e.g. white-space:
// pre with a leading "\n").
func isFirstLetterNewline(r rune) bool {
	return r == '\n' || r == '\r'
}

// firstLetterLength returns the byte position and length of the leading
// typographic letter unit in text per CSS Pseudo-4 §3.2 and updates the
// cross-text-node punctuation state. The unit is: optional leading whitespace,
// then optional leading punctuation grapheme clusters, then one
// non-punctuation grapheme cluster (the letter), then trailing punctuation
// grapheme clusters.
//
// state threads Blink's Punctuation across text nodes (see
// firstLetterPunctuationState). preserveBreaks is whether the parent's
// white-space property preserves line breaks (pre / pre-wrap / pre-line /
// break-spaces) — when true, leading LF/CR is NOT skippable and instead
// terminates the search.
//
// Returns (skipped, length, newState):
//
//   - When (length > 0) and newState == firstLetterPunctSeen: only leading
//     punctuation was found in this text node; the walker should remember
//     this node as a candidate "punctuation host" and continue scanning the
//     next text node carrying the new state.
//   - When (length > 0) and newState == firstLetterPunctDisallow: the
//     letter was found in this text node; the walker should wrap here (or
//     wrap the earlier "punctuation host" if one was recorded).
//   - When length == 0 and newState == firstLetterPunctDisallow: the leading
//     non-space char was a newline or post-punctuation space; first-letter
//     does not apply for this originating block.
//   - When length == 0 and newState == state (unchanged): the text node was
//     all whitespace; the walker should continue without recording anything.
//
// Mirrors Blink's FirstLetterPseudoElement::FirstLetterLength at Chromium
// 4883d11fef. Each punctuation character and the letter is one extended
// grapheme cluster (LengthOfGraphemeCluster, first_letter_pseudo_element.cc:
// 120, :143, :153 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func firstLetterLength(s string, state firstLetterPunctuationState, preserveBreaks bool) (skipped, length int, newState firstLetterPunctuationState) {
	newState = state
	textLen := len(s)
	if textLen == 0 {
		return 0, 0, newState
	}

	pos := 0
	// Account for leading whitespace only when we haven't started accumulating
	// punctuation from a previous text node. Once punctuation has been seen,
	// intervening spaces break the first-letter unit (Blink kSeen semantics).
	if newState == firstLetterPunctNotSeen {
		for pos < textLen {
			r, sz := utf8.DecodeRuneInString(s[pos:])
			if !isFirstLetterSpace(r, preserveBreaks) {
				break
			}
			pos += sz
		}
		if pos == textLen {
			// All whitespace: leave state unchanged so the walker keeps
			// scanning subsequent text nodes.
			return 0, 0, newState
		}
	}
	skipped = pos

	// Accumulate leading punctuation grapheme clusters.
	punctStart := pos
	for pos < textLen {
		r, _ := utf8.DecodeRuneInString(s[pos:])
		if !isFirstLetterPunctuation(r) {
			break
		}
		pos += text.LengthOfGraphemeCluster(s, pos)
	}

	if pos == textLen {
		if pos > punctStart {
			// Text ends at allowed leading punctuation. Signal continuation;
			// the walker may find the letter in a subsequent text node.
			newState = firstLetterPunctSeen
			return skipped, pos - skipped, newState
		}
		// Only whitespace in the original kNotSeen path is handled above;
		// in the kSeen path we get here only when the text node is empty.
		return 0, 0, newState
	}

	// From here on, no further leading punctuation will be allowed in later
	// text nodes (kDisallow). If the next char is a space or newline, the
	// first-letter unit is broken.
	newState = firstLetterPunctDisallow
	r, _ := utf8.DecodeRuneInString(s[pos:])
	if isFirstLetterSpace(r, preserveBreaks) || isFirstLetterNewline(r) {
		return 0, 0, newState
	}

	// Consume one grapheme cluster as the letter.
	pos += text.LengthOfGraphemeCluster(s, pos)

	// Consume trailing punctuation grapheme clusters within this text node.
	for pos < textLen {
		r, _ := utf8.DecodeRuneInString(s[pos:])
		if !isFirstLetterPunctuation(r) {
			break
		}
		pos += text.LengthOfGraphemeCluster(s, pos)
	}

	return skipped, pos - skipped, newState
}

// firstLetterPunctHost records a text node that has accumulated leading
// punctuation but no letter yet — Blink's `punctuation_text` in
// FirstLetterPseudoElement::FirstLetterTextLayoutObject @ 4883d11fef.
// When a subsequent text node provides the letter, the ::first-letter wrap
// is applied to THIS earlier punctuation host (covering its punctuation
// portion only). The parentSlice + index let the walker rewrite the
// host's enclosing children slice; descendChildren records the chain of
// ancestor children-slice owners that need their children replaced when
// the wrap is applied in a nested descendant.
type firstLetterPunctHost struct {
	// child is the text LayoutInputNode that contains leading punctuation.
	child *LayoutInputNode
	// text is child.TextContent() at the time of recording.
	text string
	// skipped is the byte offset of the first punctuation rune.
	skipped int
	// length is the byte count of the leading punctuation grapheme clusters
	// (covering the entire first-letter span on this node).
	length int
	// parentNode is the DOM host for the synthetic ::first-letter wrapper
	// when wrapping at this site.
	parentNode *html.Node
	// parentStyle is the computed style of the element containing this text node.
	// The ::first-letter pseudo-element inherits from this style, not the
	// originating block's style (mirrors Blink FirstLetterPseudoElement::StyleForFirstLetter).
	parentStyle *css.Style
	// owner is the children slice that directly contains `child`; index is
	// child's position within owner. ancestors records the descend chain so
	// the walker can update each parent's children pointer when the wrap
	// rewrites the host's slice. Each entry stores (parent node, the index
	// of the child whose .children needs replacing at unwind time).
	owner     []*LayoutInputNode
	index     int
	ancestors []firstLetterAncestor
	// fromRaw records whether `text` was taken from the DOM node's RawText
	// (preserved-white-space context) — the wrap must then re-stamp RawText
	// slices on the split nodes (see firstLetterScanSource).
	fromRaw bool
}

// firstLetterAncestor records one rung in the descend chain from the
// originating block down to a punctuation host. When the wrap is applied
// to the host, the owner slice is rewritten; each ancestor's child .children
// pointer must be updated to refer to the rewritten owner.
type firstLetterAncestor struct {
	// parent is the LayoutInputNode whose .children should be replaced with
	// `rewritten` once the wrap is applied below.
	parent *LayoutInputNode
}

// splitFirstLetter walks children to find the first letter unit and wraps
// it in a synthetic inline span with the first-letter style.
//
// Mirrors Blink's FirstLetterPseudoElement::FirstLetterTextLayoutObject at
// Chromium 4883d11fef. The walker:
//
//   - Skips ::marker generated content per CSS Pseudo-4 §3.3 — the
//     originating element's own marker AND any descendant element's
//     marker are excluded from first-letter consideration.
//   - Skips out-of-flow (abs/fixed) and floated siblings (they are not
//     part of the first formatted line of this block).
//   - Stops at element children that establish a new formatting context
//     (inline-block, inline flow-root list-item, flex, grid, table-cell,
//     etc.) — the originating block's first-letter neither descends into
//     them nor continues past them.
//   - Recursively descends into all other element children, block- AND
//     inline-level, including empty-inline chains and nested block
//     list-items.
//   - Threads Blink's Punctuation state across text nodes so a leading
//     punctuation in one node (e.g. `<span>"</span>abc`) is the wrap
//     site once the letter is located in a subsequent node.
//
// When the letter is found inside a descendant, the wrap is applied to
// that descendant's child list (mutated in place) — not pulled out to the
// originating block. That matches the spec: the first-letter pseudo styles
// the letter at its lowest containing inline.
//
// Returns the (possibly modified) `children` slice for the originating block.
func (b *LayoutTreeBuilder) splitFirstLetter(
	children []*LayoutInputNode, originatingBlockNode *html.Node, parentStyle *css.Style,
) []*LayoutInputNode {
	state := firstLetterPunctNotSeen
	var pendingHost *firstLetterPunctHost
	newChildren, _, _ := b.walkFirstLetter(children, originatingBlockNode, originatingBlockNode, parentStyle, state, &pendingHost, nil)
	return newChildren
}

// firstLetterScanSource returns the text the ::first-letter scan must inspect
// for this text child, whether line breaks are preserved for it, and whether
// the returned string came from the DOM node's RawText.
//
// Mirrors Blink FirstLetterPseudoElement::FirstLetterTextLayoutObject
// (first_letter_pseudo_element.cc:270-273 @ Chromium
// 906a32d8634edf17db094507908f439bd9b52de5), which scans
// layout_text->OriginalText() with preserve_breaks derived from the TEXT's
// own style — not the originating block's. louis14's parser collapses
// whitespace into html.Node.Text and keeps the original in RawText; for
// break-preserving white-space the inline pipeline consumes RawText
// (inline_item.go), so the scan must inspect that same string or a leading
// newline is invisible to firstLetterLength. For collapsing white-space the
// pipeline consumes the collapsed Text, so the scan does too — the wrap's
// slice offsets always index the string the pipeline will actually lay out.
func firstLetterScanSource(child *LayoutInputNode, style *css.Style) (text string, preserveBreaks, fromRaw bool) {
	text = child.TextContent()
	if style == nil {
		return text, false, false
	}
	preserveBreaks = whiteSpacePreservesBreaks(style.GetWhiteSpace())
	if preserveBreaks && child.DOMNode != nil && child.DOMNode.RawText != "" {
		return child.DOMNode.RawText, true, true
	}
	return text, preserveBreaks, false
}

// walkFirstLetter implements the recursive tree walk. Returns the
// (possibly modified) children slice, a bool indicating whether the
// first-letter wrap was applied somewhere in the subtree rooted at these
// children, and the updated punctuation state for the caller to continue
// scanning later siblings. Once `applied` flips to true, the walk
// short-circuits and the wrap is committed.
//
// The walk is pre-order over the layout subtree, mirroring Blink's
// FirstLetterPseudoElement::FirstLetterTextLayoutObject which uses
// NextInPreOrder. Block-level descendants are NOT skipped — the first
// letter may sit arbitrarily deep, possibly inside nested block list-items
// (see css-pseudo first-letter-exclude-block-child-marker, where the
// originating `<li>`'s first letter is the 'i' inside its block `<span>`
// list-item child, after that span's own ::marker is skipped).
//
// pendingHost is a pointer into the call chain so a nested descendant can
// see a sibling's earlier kSeen punctuation node and apply the wrap there
// even when the letter is discovered deep in another subtree.
//
// parentStyle is the style of the element at this level in the tree walk.
// When the first letter is found, the ::first-letter pseudo-element inherits
// from the element that actually contains the letter text, not from the
// originating block (mirrors Blink FirstLetterPseudoElement::StyleForFirstLetter).
// originatingBlockNode is the block element on which ::first-letter was declared.
func (b *LayoutTreeBuilder) walkFirstLetter(
	children []*LayoutInputNode, originatingBlockNode *html.Node, parentNode *html.Node, parentStyle *css.Style,
	state firstLetterPunctuationState,
	pendingHost **firstLetterPunctHost, ancestors []firstLetterAncestor,
) (newChildren []*LayoutInputNode, applied bool, newState firstLetterPunctuationState) {
	for i, child := range children {
		// Skip ::marker generated content per CSS Pseudo-4 §3.3 — the
		// originating element's own marker AND any descendant element's
		// marker are excluded from first-letter consideration.
		if child.IsMarkerNode() {
			continue
		}
		// Skip out-of-flow (abs/fixed) and floated children — they don't
		// participate in the parent block's first formatted line.
		if isOutOfFlowOrFloat(child) {
			continue
		}
		// Stop at element children that establish a new formatting context
		// (inline-block, inline flow-root list-item, flex, grid,
		// table-cell, etc.). Such atomic inline-level boxes occupy the
		// first-letter slot: their content is its own first formatted
		// line, and the originating block's first-letter does NOT
		// descend into them OR continue past them. CSS Pseudo-4 §3.3 /
		// Blink FirstLetterTextLayoutObject — see WPT
		// first-letter-exclude-inline-child-marker groups 3–6 where
		// `<ibi>` / `<ibo>` (display: inline flow-root list-item) block
		// the `<li>`'s ::first-letter from reaching either the inner
		// "item" text or the following "after" text.
		//
		// Text children share the parent's style, so the IsElement()
		// guard is essential: an `<ibi>` parent's text child would
		// otherwise look like a flow-root child of itself and be
		// skipped, defeating ibi::first-letter on its own content.
		if child.IsElement() && child.Style() != nil && child.Style().EstablishesNewFormattingContext() {
			return children, true, firstLetterPunctDisallow // consume the slot without wrapping
		}
		// A block-level button does not accept the first-letter
		// (FirstInFlowInlineDescendantForFirstLetter, core/dom/
		// first_letter_pseudo_element.cc:200-203 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if child.IsButtonOrInputButton() {
			return children, true, firstLetterPunctDisallow
		}

		if child.IsText() {
			// The ::first-letter pseudo-element inherits from the element
			// that contains the text, not from the originating block.
			// Use the text node's computed style as the inheritance parent.
			// The same style drives the scan source and break preservation
			// (Blink derives preserve_breaks from the text's own style —
			// first_letter_pseudo_element.cc:272 @ 906a32d8).
			textStyle := child.Style()
			if textStyle == nil {
				textStyle = parentStyle
			}
			text, preserveBreaks, fromRaw := firstLetterScanSource(child, textStyle)
			idx, letterLen, ns := firstLetterLength(text, state, preserveBreaks)
			state = ns
			if letterLen == 0 {
				if state == firstLetterPunctDisallow {
					// Leading non-space char was newline / post-punctuation
					// space — no first-letter for this originating block.
					return children, true, state
				}
				continue
			}
			if state == firstLetterPunctSeen {
				// Only leading punctuation found here; remember as the
				// wrap candidate and continue searching subsequent text
				// nodes for the letter.
				if *pendingHost == nil {
					ancs := make([]firstLetterAncestor, len(ancestors))
					copy(ancs, ancestors)
					*pendingHost = &firstLetterPunctHost{
						child:       child,
						text:        text,
						skipped:     idx,
						length:      letterLen,
						parentNode:  parentNode,
						parentStyle: textStyle,
						owner:       children,
						index:       i,
						ancestors:   ancs,
						fromRaw:     fromRaw,
					}
				}
				continue
			}
			// state == kDisallow with letterLen > 0 — the letter is in
			// THIS text node. If we previously recorded a punctuation
			// host in an earlier text node, wrap there instead so the
			// pseudo styles only the leading punctuation.
			if host := *pendingHost; host != nil {
				newOwner := b.wrapFirstLetterInChildren(host.owner, host.index, host.child, host.text, host.skipped, host.length, host.parentNode, host.parentStyle, originatingBlockNode, host.fromRaw)
				// Propagate the rewritten owner up through the descend
				// chain so each ancestor's .children pointer matches.
				for _, a := range host.ancestors {
					a.parent.children = newOwner
				}
				_ = newOwner
				return children, true, firstLetterPunctDisallow
			}
			result := b.wrapFirstLetterInChildren(children, i, child, text, idx, letterLen, parentNode, textStyle, originatingBlockNode, fromRaw)
			return result, true, firstLetterPunctDisallow
		}

		// Element or anonymous container — recurse into its children
		// (block-level OR inline-level). If the wrap is applied, the
		// child's children slice has been replaced in place; we return
		// the parent slice unchanged.
		if child.IsElement() || child.IsAnonymous() {
			descAnc := append(ancestors[:len(ancestors):len(ancestors)], firstLetterAncestor{parent: child})
			childStyle := child.Style()
			grandchildren, didApply, ns := b.walkFirstLetter(child.children, originatingBlockNode, b.firstLetterHostNode(child, parentNode), childStyle, state, pendingHost, descAnc)
			state = ns
			if didApply {
				child.children = grandchildren
				return children, true, state
			}
		}
	}
	return children, false, state
}

// firstLetterHostNode returns the DOM node that should host the synthetic
// ::first-letter wrapper when the letter is found at this point in the
// walk. For element nodes it is the element itself; for anonymous nodes
// we fall back to the original parent so the synthetic node still has a
// stable parent pointer.
func (b *LayoutTreeBuilder) firstLetterHostNode(child *LayoutInputNode, fallback *html.Node) *html.Node {
	if child != nil && child.DOMNode != nil && child.DOMNode.Type == html.ElementNode {
		return child.DOMNode
	}
	return fallback
}

// wrapFirstLetterInChildren replaces the text child at index i with the
// leading-whitespace prefix (if any), the synthetic ::first-letter span,
// and the trailing text. Returns the new children slice.
// parentStyle is the computed style of the element containing the text.
// originatingBlockNode is the element on which ::first-letter was declared.
// The ::first-letter pseudo inherits from parentStyle (the containing element),
// not from the originating block's style (mirrors Blink).
//
// fromRaw is true when `text` (and thus idx/letterLen) index the DOM node's
// RawText (preserved-white-space context — see firstLetterScanSource); the
// synthesized prefix/letter/rest nodes then carry RawText slices so the
// inline pipeline's RawText substitution still sees the preserved newlines
// and indentation.
func (b *LayoutTreeBuilder) wrapFirstLetterInChildren(
	children []*LayoutInputNode, i int, child *LayoutInputNode,
	text string, idx, letterLen int,
	parentNode *html.Node, parentStyle *css.Style, originatingBlockNode *html.Node,
	fromRaw bool,
) []*LayoutInputNode {
	// Compute the ::first-letter pseudo-element style using the containing
	// element's style (parentStyle), not the originating block's style.
	// However, we need the originating block's style for initial-letter sizing.
	originatingStyle := b.styles[originatingBlockNode]
	if originatingStyle == nil {
		originatingStyle = parentStyle
	}
	flStyle := css.ComputePseudoElementStyle(
		originatingBlockNode, "first-letter", b.stylesheets,
		b.viewportWidth, b.viewportHeight, parentStyle,
	)

	// Apply initial-letter transformation if needed.
	// Use the originating block's style for line-height/font-size sizing context.
	b.applyInitialLetter(flStyle, originatingStyle)

	// The ::first-letter's layout parent is the box that holds its text
	// (FirstLetterPseudoElement::CustomStyleForLayoutObject resolves the
	// style with that box's style as the StyleRequest's parent override,
	// core/dom/first_letter_pseudo_element.cc:432-443 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so inside a ruby it is
	// inlinified and does not float.
	if parentStyle != nil && parentStyle.InlinifiesChildren() {
		css.AdjustStyleForDisplay(nil, flStyle, parentStyle)
	}

	letterEnd := idx + letterLen
	letter := text[idx:letterEnd]
	rest := text[letterEnd:]

	newTextDOMNode := func(s string) *html.Node {
		n := &html.Node{Type: html.TextNode, Text: s, Parent: parentNode}
		if fromRaw {
			n.RawText = s
		}
		return n
	}

	letterDOMNode := newTextDOMNode(letter)
	flSpanDOM := b.newPseudoNode("first-letter", parentNode, flStyle)

	flSpan := &LayoutInputNode{
		DOMNode: flSpanDOM,
		style:   flStyle,
		children: []*LayoutInputNode{{
			DOMNode: letterDOMNode,
			style:   flStyle,
		}},
	}

	result := make([]*LayoutInputNode, 0, len(children)+2)
	result = append(result, children[:i]...)

	if idx > 0 {
		result = append(result, &LayoutInputNode{
			DOMNode: newTextDOMNode(text[:idx]),
			style:   child.style,
		})
	}

	result = append(result, flSpan)

	if rest != "" {
		result = append(result, &LayoutInputNode{
			DOMNode: newTextDOMNode(rest),
			style:   child.style,
		})
	}

	result = append(result, children[i+1:]...)
	return result
}

// (Phase 1, LOU-css-lists): the ad-hoc counter-reset / counter-increment
// stack handling (processCounterReset / processCounterIncrement /
// getCounterValue / b.counters) has been replaced by the Blink-faithful
// css.CountersAttachmentContext threaded through buildNode. See
// pkg/css/counters_attachment_context.go.

// parseQuotes parses the CSS quotes property value into a list of quote strings.
// Format: "open1" "close1" "open2" "close2" ...
func (b *LayoutTreeBuilder) parseQuotes(val string) []string {
	var quotes []string
	val = strings.TrimSpace(val)
	for len(val) > 0 {
		val = strings.TrimSpace(val)
		if len(val) == 0 {
			break
		}
		if val[0] == '"' || val[0] == '\'' {
			quote := val[0]
			end := 1
			for end < len(val) && val[end] != quote {
				if val[end] == '\\' && end+1 < len(val) {
					end += 2
				} else {
					end++
				}
			}
			if end < len(val) {
				text := val[1:end]
				// Handle CSS escape sequences for quote characters.
				text = b.unescapeQuoteText(text)
				quotes = append(quotes, text)
				val = val[end+1:]
			} else {
				break
			}
		} else {
			// Skip non-quote tokens.
			idx := strings.IndexByte(val, ' ')
			if idx < 0 {
				break
			}
			val = val[idx:]
		}
	}
	return quotes
}

// unescapeQuoteText handles common CSS escape sequences in quote strings.
func (b *LayoutTreeBuilder) unescapeQuoteText(text string) string {
	if !strings.Contains(text, "\\") {
		return text
	}
	var result strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == '\\' && i+1 < len(text) {
			// Try to parse a hex escape: \XXXX
			hexStart := i + 1
			hexEnd := hexStart
			for hexEnd < len(text) && hexEnd < hexStart+6 &&
				((text[hexEnd] >= '0' && text[hexEnd] <= '9') ||
					(text[hexEnd] >= 'a' && text[hexEnd] <= 'f') ||
					(text[hexEnd] >= 'A' && text[hexEnd] <= 'F')) {
				hexEnd++
			}
			if hexEnd > hexStart {
				if codepoint, err := strconv.ParseInt(text[hexStart:hexEnd], 16, 32); err == nil {
					result.WriteRune(rune(codepoint))
					i = hexEnd - 1
					// Skip optional trailing space after hex escape.
					if i+1 < len(text) && text[i+1] == ' ' {
						i++
					}
					continue
				}
			}
			// Simple escape: skip the backslash.
			i++
			result.WriteByte(text[i])
		} else {
			result.WriteByte(text[i])
		}
	}
	return result.String()
}
