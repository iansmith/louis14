package layout

import (
	"iter"
	"slices"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/layout/svg"
)

// LayoutInputNode is louis14's single layout-tree node type. It wraps a
// DOM node or an anonymous box; layout algorithms operate on these, never
// on *html.Node directly. The layout tree is built from the DOM by
// LayoutTreeBuilder before layout begins.
//
// Architecture note — deliberate two-tier collapse vs Blink's three-tier
// model. Blink splits this role across LayoutInputNode (input-side cursor),
// LayoutObject (abstract base of the layout tree), and LayoutBox (concrete
// persistent box with caches and a fragment list). The split exists for
// C++ value-vs-pointer ergonomics, Oilpan GC integration, and a deep
// inheritance hierarchy — none of which apply in Go, where pointer
// semantics + GC + interfaces collapse the model into one tier without
// loss of expressiveness.
//
// Consequences for the rest of the codebase:
//   - *LayoutInputNode pointers are persistent across Layout() calls and
//     serve as the stable identity that Blink uses *LayoutBox for (break
//     tokens resume by node identity; a column box's break token names
//     the multicol node itself, as Blink's does).
//   - Where Blink keys a map by *LayoutBox (e.g., FragmentedOofData's
//     multicols-with-pending-OOFs map), louis14 keys it by
//     *LayoutInputNode. Same identity, one fewer indirection.
//   - The downstream paint-tree type is Box (types.go); the Box pointer
//     on this struct is the layout-tree → paint-tree link.
type LayoutInputNode struct {
	// layoutResults are the results of the box's last layout, one per
	// fragment (LayoutBox::layout_results_; layout_box.go).
	layoutResults []*LayoutResult

	// DOMNode is the underlying DOM node, or nil for anonymous boxes.
	DOMNode *html.Node

	// style is the computed style for this node.
	// For anonymous boxes, this is a synthesized style inheriting from the parent.
	style *css.Style

	// collapsedBorderSourceStyle is a collapsed-border table cell's own
	// computed style, kept when table layout swaps style for a clone that
	// carries the cell's resolved border share (applyCollapsedCellBorders),
	// so a later layout of the table resolves borders from the source again.
	collapsedBorderSourceStyle *css.Style

	// collapsedTableBorder caches a border-collapse:collapse table's own
	// border, TableBorder() (collapsedTableBorder).
	collapsedTableBorder *PhysicalEdges

	// children are the layout children (pre-filtered, may include anonymous wrappers).
	children []*LayoutInputNode

	// parent is the node whose children list holds this node in the
	// persistent layout tree; nil for the root and for nodes outside it
	// (an outside ::marker, per-layout anonymous wrappers built by
	// flex/grid/table layout). Mirrors LayoutObject::parent_
	// (layout_object.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// Written only by adoptChildren, so parent's children list always
	// holds this node, at siblingIndex. A multicol's children keep it as
	// their parent: Blink has no flow thread at this SHA and lays columns
	// out on the multicol node.
	parent *LayoutInputNode
	// siblingIndex is this node's index in parent's children list, written
	// with parent by adoptChildren, so NextSibling starts at the node
	// instead of searching for it, as Blink's LayoutObject::next_ link
	// does.
	siblingIndex int

	// hasHorizontalScrollbar / hasVerticalScrollbar record that an
	// overflow:auto axis of this scroll container needs its scrollbar,
	// as its last layout found; frozenHorizontalScrollbar /
	// frozenVerticalScrollbar hold that while layoutElement lays the box out
	// again. Mirrors the scrollbar state of Blink's PaintLayerScrollableArea
	// (HasHorizontalScrollbar / HasVerticalScrollbar and the
	// FreezeScrollbarsScope, core/paint/paint_layer_scrollable_area.cc:
	// 1918-1966, :3012- @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
	// overflow:scroll scrollbars are not recorded here (computeScrollbarsForNode
	// reads them from style).
	hasHorizontalScrollbar, hasVerticalScrollbar       bool
	frozenHorizontalScrollbar, frozenVerticalScrollbar bool

	// layoutView is the view of this document, set on the document
	// element's node by layoutRootInView (LayoutView); nil on other nodes.
	layoutView *LayoutView

	// intrinsicLogicalWidthsDirty is set on a box's ancestors when its
	// overflow:auto scrollbars change, so layoutElement checks whether
	// their inline size changed with it. Mirrors LayoutBox::
	// IntrinsicLogicalWidthsDirty as SetIntrinsicLogicalWidthsDirty marks
	// it up the containing chain (layout_object.cc; set from
	// PaintLayerScrollableArea::UpdateAfterLayout, core/paint/
	// paint_layer_scrollable_area.cc:1080-1094 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Follows parent links, so
	// per-layout anonymous wrappers outside the persistent tree end it.
	intrinsicLogicalWidthsDirty bool

	// isAnonymous is true for generated anonymous boxes (CSS 2.1 §9.2.1.1).
	isAnonymous bool

	// isTextCombine is true for the anonymous inline-block that holds
	// text-combine-upright: all text (Blink's LayoutTextCombine). See
	// LayoutTreeBuilder.wrapCombinedText.
	isTextCombine bool

	// isFieldsetContainer is true for a <fieldset> laid out as a fieldset
	// container: its children are the rendered legend (if any) followed by
	// the anonymous fieldset content box. Set by buildFieldsetChildren.
	// Mirrors LayoutObject::IsFieldset() for a LayoutFieldset
	// (layout_object.h:865, forms/layout_fieldset.h:44-47 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	isFieldsetContainer bool

	// isBlockInInline marks the anonymous block that wraps block-level
	// children of an inline box, which stays a child of that inline.
	// Mirrors LayoutObject::IsBlockInInline (layout_object.h:1393 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	isBlockInInline bool

	// inlineSegmentAfter is set on the pseudo-children blockInInlineChildren
	// makes for the runs of lines of an inline formatting context with
	// block-in-inline items: the wrapper the run follows (nil for the first
	// run, which is marked by isInlineSegment).
	isInlineSegment    bool
	inlineSegmentAfter *LayoutInputNode
	// blockInInlineChildrenCache is blockInInlineChildren's result, kept so
	// break tokens can name the pseudo-children across layouts.
	blockInInlineChildrenCache []*LayoutInputNode

	// Box is the layout Box produced for this node by fragmentToBox.
	// Nil until layout is complete. Set only for element nodes (not text, not anonymous).
	// Provides the LayoutInputNode→Box direction of the bidirectional link used
	// by BuildPaintTree for DOM-ordered traversal.
	Box *Box

	// markerNode is the ::marker pseudo-element LayoutInputNode for a
	// list-item node. Set during layout tree building by
	// createMarkerPseudoElement for BOTH inside and outside markers; mirrors
	// Blink's pseudo-element child reached via
	// LayoutListItem::Marker()/PseudoElementLayoutObject(kPseudoIdMarker).
	// For an inside marker the same node is also prepended into the list
	// item's inline children; for an outside marker it is reachable only
	// through ListMarkerBlockNodeIfListItem (the carry/claim protocol owns
	// its placement). Nil when no marker is generated.
	markerNode *LayoutInputNode

	// MarkerCategory is the ListStyleCategory of this ::marker node's
	// originating list item (CategoryNone for image markers). Meaningful only
	// on a marker node. Mirrors the category dispatch in Blink ListMarker.
	MarkerCategory ListStyleCategory

	// MarkerIsOutside is true when this ::marker node's originating list item
	// has list-style-position: outside (the default). Read off the
	// originating item, never off the ::marker (CSS Pseudo-4 §4.4).
	// Meaningful only on a marker node.
	MarkerIsOutside bool

	// MarkerTextTyp is the MarkerTextType of this ::marker node's resolved
	// text (MarkerNotText for image / content:none markers). Meaningful only
	// on a marker node. Mirrors Blink ListMarker::marker_text_type_.
	MarkerTextTyp MarkerTextType

	// isListMarkerImage is true for the image box of a list-style-image
	// marker, Blink's LayoutListMarkerImage (LayoutObject::IsListMarkerImage,
	// core/layout/list/layout_list_marker_image.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	isListMarkerImage bool

	// isMarkerNode is true for the synthetic ::marker pseudo-element node.
	// Lets the ::first-letter walk and inline collection identify and skip
	// the marker box (docs/plan-css-pseudo.md Phases 3-4).
	isMarkerNode bool

	// markerContentIsGenerated is true when this ::marker node's text came
	// from an author-specified `::marker { content }` (generated content)
	// rather than from the resolved list-style-type. Meaningful only on a
	// marker node. Used during Phase 2/3/4 transition to feed the legacy
	// paint path with exactly its historical inputs.
	markerContentIsGenerated bool

	// FirstLineStyle is the computed ::first-line pseudo-element style.
	// Set during layout tree building for block containers with matching
	// ::first-line rules. Applied to inline items on the first formatted line.
	FirstLineStyle *css.Style

	// DOMIndex is a pre-order index in the DOM tree, used to ensure correct
	// paint ordering when out-of-flow children propagate to ancestor boxes.
	DOMIndex int

	// SVGRoot is non-nil for an inline <svg> element after layout. It owns
	// the SVG coordinate system (viewBox / preserveAspectRatio /
	// localToBorderBoxTransform) and the SVG layout subtree below the
	// <svg> box. Set by SVGRootAlgorithm.Layout(). Mirrors how Blink
	// painters reach the SVG root via LayoutSVGRoot from the layout box
	// (To<LayoutSVGRoot>(layout_box_)) — louis14's collapsed layout-tree
	// model puts that pointer on the LayoutInputNode that produces the
	// <svg> box. Typed as `any` here to avoid an import cycle
	// (pkg/layout/svg imports pkg/geometry; pkg/layout imports
	// pkg/layout/svg). Callers in pkg/render cast to *svg.SVGRoot.
	SVGRoot any

	// TreeScopeSVGResources, on a document element's node, is the
	// document's id map for url() references (treeScopeSVGResources):
	// Blink's TreeScope::getElementById, with the resource each first
	// element provides.
	TreeScopeSVGResources *svg.SVGResourceRegistry

	// topLayerChildren, on a document element's node, is the boxes of the
	// document's top layer, in its order: children of the LayoutView in Blink
	// (LayoutTreeBuilderForElement::ParentLayoutObject,
	// core/dom/layout_tree_builder.cc:85-88 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which the document element's
	// node stands in for. They have no Parent; topLayerDocumentElement links
	// each to that node.
	topLayerChildren        []*LayoutInputNode
	topLayerDocumentElement *LayoutInputNode
}

// Style returns the computed style for this node.
func (n *LayoutInputNode) Style() *css.Style {
	return n.style
}

// Children returns the layout children.
func (n *LayoutInputNode) Children() []*LayoutInputNode {
	return n.children
}

// adoptChildren makes n the layout parent of each of its children. Call it
// wherever a persistent children list is finalized.
func (n *LayoutInputNode) adoptChildren() {
	for i, c := range n.children {
		c.parent = n
		c.siblingIndex = i
	}
}

// NextSibling returns the next block-level sibling in the layout tree, or
// nil. Text siblings are skipped, as Blink's BlockNode::NextBlockSibling
// skips the inline (text) LayoutObjects left among block children
// (block_node.cc:1120-1143, block_node.h:88-89, layout_input_node.cc:185-188
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) NextSibling() *LayoutInputNode {
	if n.parent == nil {
		return nil
	}
	for _, next := range n.parent.children[n.siblingIndex+1:] {
		if !next.IsText() {
			return next
		}
	}
	return nil
}

// IsFixedContainer reports whether this box is a containing block for
// fixed-position (and so all positioned) descendants: layout or paint
// containment, a transform-related property (transform, preserve-3d,
// backface-visibility:hidden, will-change of one), a filter or
// backdrop-filter. Mirrors Blink's LayoutObject::ComputeIsFixedContainer
// (layout_object.cc:1849-1900 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// including its exclusion of the document element's filter and
// backdrop-filter (:1854-1863), which offsetParent sees. The exclusion
// covers their will-change hints, which HasNonInitialFilter and
// HasNonInitialBackdropFilter include (computed_style.h:2192-2201). A
// <foreignObject> is one too (:1866-1871). Not ported: view-transition roots
// and text controls (the fieldset content box is handled below).
func (n *LayoutInputNode) IsFixedContainer() bool {
	style := n.Style()
	if style == nil {
		return false
	}
	// crbug.com/1153042: the anonymous content box of a fixed-container
	// <fieldset> is a fixed container too (layout_object.cc:1875-1880).
	if n.IsAnonymousFieldsetContentBox() && n.parent.IsFixedContainer() {
		return true
	}
	if n.DOMNode.HasSVGTagName("foreignobject") {
		return true
	}
	return style.ShouldApplyLayoutContainment() || style.ShouldApplyPaintContainment() ||
		style.HasTransform() ||
		(!n.IsDocumentElement() && (style.HasNonInitialFilter() || style.HasNonInitialBackdropFilter())) ||
		style.WillChangeEstablishesFixedContainingBlock() ||
		style.GetTransformStyle() == css.TransformStylePreserve3D ||
		// Blink's HasTransformRelatedProperty treats
		// backface-visibility:hidden as CB-establishing (CSS Transforms L2
		// §11; WPT backface-visibility-hidden-003).
		style.GetBackfaceVisibility() == css.BackfaceVisibilityHidden
}

// IsAbsoluteContainer reports whether this box is a containing block for
// absolutely positioned descendants: a fixed container, a non-static
// position, or will-change: position (CSS Will Change §2.2). Mirrors Blink's
// LayoutObject::ComputeIsAbsoluteContainer (layout_object.cc:1902-1912 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) IsAbsoluteContainer() bool {
	style := n.Style()
	if style == nil {
		return false
	}
	return n.IsFixedContainer() || style.GetPosition() != css.PositionStatic ||
		style.HasWillChangeProperty("position") ||
		// crbug.com/1153042: the anonymous content box of an
		// absolute-container <fieldset> is one too (layout_object.cc:
		// 1908-1911).
		(n.IsAnonymousFieldsetContentBox() && n.parent.IsAbsoluteContainer())
}

// IsBlockInInline reports whether n is the anonymous block-in-inline
// wrapper of an inline box's block children (LayoutObject::IsBlockInInline,
// layout_object.h:1393 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) IsBlockInInline() bool {
	return n.isBlockInInline
}

// containsBlockInInline reports whether n's inline formatting context holds
// a block-in-inline: a wrapper among the children of n's inline boxes, at
// any depth.
func containsBlockInInline(n *LayoutInputNode) bool {
	for _, c := range n.children {
		if c.isBlockInInline || (isInlineBox(c) && containsBlockInInline(c)) {
			return true
		}
	}
	return false
}

// blockInInlineChildren returns the in-flow children BlockLayoutAlgorithm
// walks for an inline formatting context with block-in-inline items: the
// block-in-inline wrappers in document order, each preceded and the last
// followed by a pseudo-child standing for the run of lines around it. The
// list is built once, so break tokens can name its pseudo-children.
// Blink's BlockLayoutAlgorithm has the InlineNode as its child and lays out
// the block-in-inline line, whose result carries the block's, as an in-flow
// child (HandleInflow; BoxFragmentBuilder::AddResult propagates from the
// block-in-inline result, box_fragment_builder.cc:180-235 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the pseudo-children are the
// louis14 seam for its per-run inline layout.
func (n *LayoutInputNode) blockInInlineChildren() []*LayoutInputNode {
	if n.blockInInlineChildrenCache != nil {
		return n.blockInInlineChildrenCache
	}
	children := []*LayoutInputNode{{isInlineSegment: true}}
	var walk func(*LayoutInputNode)
	walk = func(parent *LayoutInputNode) {
		for _, c := range parent.children {
			if c.isBlockInInline {
				children = append(children, c, &LayoutInputNode{isInlineSegment: true, inlineSegmentAfter: c})
			} else if isInlineBox(c) {
				walk(c)
			}
		}
	}
	walk(n)
	n.blockInInlineChildrenCache = children
	return children
}

// IsInline reports whether n stands for an inline formatting context as a
// child of its block: the pseudo-child of a run of lines. Mirrors
// LayoutInputNode::IsInline (layout_input_node.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for the InlineNode.
func (n *LayoutInputNode) IsInline() bool {
	return n.isInlineSegment
}

// IsButtonOrInputButton reports whether this node is a <button> or a
// button-type <input>. Mirrors LayoutObject::IsButtonOrInputButton /
// IsInputButton (layout_object.cc:538-549 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) IsButtonOrInputButton() bool {
	if n == nil || n.DOMNode == nil || n.DOMNode.Type != html.ElementNode {
		return false
	}
	switch n.DOMNode.TagName {
	case "button":
		return true
	case "input":
		return html.IsTextButton(n.DOMNode) || html.InputTypeName(n.DOMNode) == "image"
	}
	return false
}

// IsReplaced reports whether the node is laid out as a replaced box (its
// element is replaced, html.IsReplacedElement). Mirrors Blink's
// LayoutInputNode::IsReplaced (layout_input_node.h:77 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) IsReplaced() bool {
	return n != nil && n.DOMNode != nil && IsReplacedElement(n.DOMNode)
}

// IsSemiReplaced reports whether the node is an <img> or a form control
// other than <fieldset>. Mirrors LayoutBox::IsSemiReplaced (layout_box.cc:
// 3203-3212 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) IsSemiReplaced() bool {
	if n == nil || n.DOMNode == nil {
		return false
	}
	tag := n.DOMNode.TagName
	return tag == "img" || tag == "output" || html.IsSemiReplacedElementTag(tag)
}

// Parent returns the node's parent in the layout input tree, which keeps
// elements the box tree has no box for (a table's row groups), as Blink's
// LayoutObject tree does (LayoutObject::Parent).
func (n *LayoutInputNode) Parent() *LayoutInputNode {
	return n.parent
}

// childrenAndTopLayer yields the children of n and, for a document element, the
// boxes of the top layer: every child in the layout tree, for a walk of all of it.
func (n *LayoutInputNode) childrenAndTopLayer() iter.Seq[*LayoutInputNode] {
	return func(yield func(*LayoutInputNode) bool) {
		for _, children := range [][]*LayoutInputNode{n.children, n.topLayerChildren} {
			for _, child := range children {
				if !yield(child) {
					return
				}
			}
		}
	}
}

// layoutRoot returns the child of the LayoutView n is in: the document element's
// node or the box of the top layer.
func (n *LayoutInputNode) layoutRoot() *LayoutInputNode {
	for n.parent != nil {
		n = n.parent
	}
	return n
}

// HoldsForLayoutView reports whether child, whose fragment is in n's, is a
// child of the LayoutView and not contained by n: a box of the top layer, or a
// fixed-position one inside it. n is the document element, whose fragment
// stands in for the view's (topLayerChildren).
func (n *LayoutInputNode) HoldsForLayoutView(child *LayoutInputNode) bool {
	return n != nil && len(n.topLayerChildren) > 0 && child != nil && child.layoutRoot().topLayerDocumentElement == n
}

// IsTable reports whether the node is a table box (display: table or
// inline-table). Mirrors Blink's LayoutInputNode::IsTable
// (layout_input_node.h:123 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) IsTable() bool {
	return n != nil && n.Style() != nil && isTableDisplay(n.Style().GetDisplay())
}

// isTableDisplay reports whether d makes a table box: table or inline-table.
func isTableDisplay(d css.DisplayType) bool {
	return d == css.DisplayTable || d == css.DisplayInlineTable
}

// IsAnonymous returns true for generated anonymous boxes.
func (n *LayoutInputNode) IsAnonymous() bool {
	return n.isAnonymous
}

// canContainFirstFormattedLine reports whether the first line of the block n
// can be a first formatted line: not for an anonymous block after in-flow
// content of its parent. An anonymous flex or grid item has no parent here and
// can. Mirrors LayoutBlockFlow::CanContainFirstFormattedLine
// (core/layout/layout_block_flow.cc:157-168 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (n *LayoutInputNode) canContainFirstFormattedLine() bool {
	if !n.IsAnonymous() || n.parent == nil || n.Style() == nil || n.Style().GetDisplay() != css.DisplayBlock {
		return true
	}
	// A details has its first summary apart from the block that holds the
	// rest of its content (the slots of HTMLDetailsElement).
	summaryApart := n.parent.DOMNode != nil && n.parent.DOMNode.HasHTMLTagName("details")
	for _, sibling := range n.parent.children[:n.siblingIndex] {
		switch {
		case summaryApart && !sibling.IsAnonymous() && sibling.DOMNode.HasHTMLTagName("summary"):
			summaryApart = false
		case !isOutOfFlowOrFloat(sibling) && !hasNoBlockBoxInBlink(sibling):
			return false
		}
	}
	return true
}

// hasNoBlockBoxInBlink reports whether n gets no block box in Blink, where
// pkg/css gives it one for want of the UA's rules: most such elements are
// `display: none` there (html.css), a map is inline, and the parser drops a
// colgroup or a frameset that is out of place. An anonymous box around nothing
// but those, as the table around the colgroup, is not there either.
func hasNoBlockBoxInBlink(n *LayoutInputNode) bool {
	if n.IsAnonymous() {
		return len(n.children) > 0 && !slices.ContainsFunc(n.children, func(c *LayoutInputNode) bool {
			return !hasNoBlockBoxInBlink(c)
		})
	}
	element := n.DOMNode
	if element == nil || !element.IsHTMLElement() {
		return false
	}
	switch element.TagName {
	case "area", "colgroup", "datalist", "frameset", "noembed", "noframes", "param", "source", "template", "track":
		return true
	case "map":
		return len(element.Children) == 0
	}
	hidden, ok := element.GetAttribute("hidden")
	return ok && !strings.EqualFold(hidden, "until-found")
}

// ShouldTruncateOverflowingText reports whether lines overflowing this block
// are truncated for 'text-overflow': the block (for an anonymous block, its
// parent block container) has non-visible overflow and a text-overflow
// other than clip. Mirrors LayoutBlockFlow::ShouldTruncateOverflowingText
// (layout_block_flow.cc:541-554 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
// the selection-focus and scrolled-snapshot runtime features are not ported.
func (n *LayoutInputNode) ShouldTruncateOverflowingText() bool {
	obj := n
	if n.IsAnonymous() {
		parent := n.Parent()
		if parent == nil || !isBlockContainerStyle(parent.Style()) {
			return false
		}
		obj = parent
	}
	style := obj.Style()
	return style != nil && hasNonVisibleOverflow(style, obj.DOMNode) &&
		style.GetTextOverflow() != css.TextOverflowClip
}

// IsElement returns true for element-like nodes (not text, not anonymous).
func (n *LayoutInputNode) IsElement() bool {
	return n.DOMNode != nil && n.DOMNode.Type == html.ElementNode
}

// IsFloatingOrOutOfFlowPositioned reports whether the node is a float or an
// absolutely / fixed positioned box. Mirrors Blink's
// LayoutInputNode::IsFloatingOrOutOfFlowPositioned (layout_input_node.h:
// 70-76 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) IsFloatingOrOutOfFlowPositioned() bool {
	style := n.Style()
	if style == nil {
		return false
	}
	return style.IsFloating() || style.HasOutOfFlowPosition()
}

// IsTextCombine reports whether n is the anonymous box of combined text.
// Mirrors LayoutObject::IsLayoutTextCombine.
func (n *LayoutInputNode) IsTextCombine() bool {
	return n != nil && n.isTextCombine
}

// IsText returns true for text nodes.
func (n *LayoutInputNode) IsText() bool {
	return n.DOMNode != nil && n.DOMNode.Type == html.TextNode
}

// TagName returns the element's tag name, or "" for text/anonymous nodes.
func (n *LayoutInputNode) TagName() string {
	if n.DOMNode != nil {
		return n.DOMNode.TagName
	}
	return ""
}

// TextContent returns the text content for text nodes, or "".
func (n *LayoutInputNode) TextContent() string {
	if n.DOMNode != nil {
		return n.DOMNode.Text
	}
	return ""
}

// IsListItem returns true when this node establishes a list item — either
// `display: list-item` (block-level) or `display: inline list-item`
// (inline-level). Mirrors Blink's BlockNode::IsListItem() /
// ComputedStyle::IsDisplayListItem().
func (n *LayoutInputNode) IsListItem() bool {
	return n.style != nil && n.style.IsListItemDisplay()
}

// ListMarkerBlockNodeIfListItem returns the ::marker pseudo-element
// LayoutInputNode for an OUTSIDE marker on a list-item node, or nil otherwise.
//
// Mirrors Blink's BlockNode::ListMarkerBlockNodeIfListItem, which returns the
// LayoutOutsideListMarker so the block layout algorithm can carry it as an
// UnpositionedListMarker and claim it against the content baseline.
//
// Only OUTSIDE markers are returned here: an inside marker flows through the
// inline path as the first in-flow inline item (Phase 3) and is not subject
// to the carry/claim protocol — exactly the LayoutInsideListMarker vs
// LayoutOutsideListMarker split. Returns nil for inside markers and for
// non-list-items.
func (n *LayoutInputNode) ListMarkerBlockNodeIfListItem() *LayoutInputNode {
	if n == nil || n.markerNode == nil {
		return nil
	}
	if !n.markerNode.MarkerIsOutside {
		return nil
	}
	return n.markerNode
}

// MarkerNode returns the ::marker pseudo-element LayoutInputNode for a
// list-item node (inside or outside), or nil. Mirrors Blink
// LayoutListItem::Marker().
func (n *LayoutInputNode) MarkerNode() *LayoutInputNode {
	if n == nil {
		return nil
	}
	return n.markerNode
}

// IsListMarkerImage reports whether this node is the image box of a
// list-style-image marker (LayoutObject::IsListMarkerImage,
// core/layout/layout_object.h:905 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) IsListMarkerImage() bool {
	return n.isListMarkerImage
}

// IsMarkerNode reports whether this node is the synthetic ::marker
// pseudo-element. Used by the ::first-letter walk and inline collection to
// identify and skip the marker box.
func (n *LayoutInputNode) IsMarkerNode() bool {
	return n != nil && n.isMarkerNode
}

// ListMarkerOccupiesWholeLine returns true when list-style-position:inside
// causes the marker to occupy the first line of content (inside marker).
// Mirrors Blink's BlockNode::ListMarkerOccupiesWholeLine().
// Always false for outside markers (the common case).
func (n *LayoutInputNode) ListMarkerOccupiesWholeLine() bool {
	if n.style == nil {
		return false
	}
	return n.style.GetListStylePosition() == "inside"
}

// hasUnsplittableScrollingOverflow reports whether this node is a scroll
// container — overflow scroll/auto/hidden on either axis (clip and visible
// are NOT scroll containers). Any scrollable container is treated as
// monolithic: fragmenting scrollbars is only workable in non-interactive
// media, and louis14 renders screen media only, so Blink's Printing()
// escape hatch is omitted.
//
// Mirrors LayoutBox::HasUnsplittableScrollingOverflow
// (layout_box.cc:3639-3649 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) hasUnsplittableScrollingOverflow() bool {
	// A box that does not respect CSS overflow (a fieldset container, a
	// table row or row group, respectsCSSOverflow) is never a scroll
	// container: LayoutObject::IsScrollContainer.
	return isScrollContainerBox(n.style, n.DOMNode)
}

// IsMonolithic reports whether this node must never be fragmented across
// column/page boundaries. A monolithic child is laid out without
// fragmentainer constraints and moved past break points as a unit; if it is
// too tall to fit anywhere it overflows the fragmentainer (multicol) rather
// than being sliced.
//
// Mirrors LayoutBox::IsMonolithic (layout_box.cc:3651-3666 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The isWritingModeRoot argument
// stands in for Blink's `Parent() && IsWritingModeRoot()` clause: the caller
// supplies the parent-vs-child writing-mode comparison, in-flow callers from
// the parent space's writing mode, the out-of-flow caller from Parent().
//
// Clauses louis14 cannot express yet are omitted (same Blink cite):
// IsInline (callers gate inline children separately, as Blink does at
// fragmentation_utils.cc:336-339), IsSemiReplaced, IsOverscrollContainer,
// fixed-positioned while printing, IsFrameSet, line-clamp, and
// scroll-marker-group.
func (n *LayoutInputNode) IsMonolithic(isWritingModeRoot bool) bool {
	if isWritingModeRoot {
		return true
	}
	if n.style == nil {
		return false
	}
	return n.hasUnsplittableScrollingOverflow() || n.style.ShouldApplySizeContainment()
}

// IsFieldsetContainer reports whether this node is a <fieldset> laid out by
// FieldsetLayoutAlgorithm. Mirrors LayoutInputNode::IsFieldsetContainer
// (layout_input_node.h:105 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) IsFieldsetContainer() bool {
	return n != nil && n.isFieldsetContainer
}

// IsFrameSet reports whether this node is a <frameset>'s box. Mirrors
// LayoutObject::IsFrameSet (core/layout/layout_object.h:873-876 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), true for the LayoutFrameSet
// an HTMLFrameSetElement — an HTML-namespace frameset — creates. Its
// style is always display: block (css.AdjustStyleForHTMLElement). louis14
// has no frameset layout: the box is laid out as a block.
//
// Not checked against Blink: whether HTMLFrameSetElement::CreateLayoutObject
// makes a LayoutFrameSet only when the style's content behaves as normal
// (html_frame_set_element.cc is not in the local Blink copy).
func (n *LayoutInputNode) IsFrameSet() bool {
	return n != nil && n.DOMNode != nil && n.DOMNode.Type == html.ElementNode && n.DOMNode.TagName == "frameset" &&
		n.DOMNode.NamespaceURI() == html.XHTMLNamespaceURI
}

// GetRenderedLegend returns the fieldset's rendered legend, or nil. The
// rendered legend is always the first child (LayoutFieldset::AddChild).
// Mirrors BlockNode::GetRenderedLegend (block_node.cc:1190-1195 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) GetRenderedLegend() *LayoutInputNode {
	if !n.IsFieldsetContainer() || len(n.children) == 0 {
		return nil
	}
	if first := n.children[0]; !first.isAnonymous {
		return first
	}
	return nil
}

// GetFieldsetContent returns the fieldset's anonymous content box. Mirrors
// BlockNode::GetFieldsetContent (block_node.cc:1197-1202) and
// LayoutFieldset::FindAnonymousFieldsetContentBox (layout_fieldset.cc:16-30
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) GetFieldsetContent() *LayoutInputNode {
	if !n.IsFieldsetContainer() || len(n.children) == 0 {
		return nil
	}
	if last := n.children[len(n.children)-1]; last.isAnonymous {
		return last
	}
	return nil
}

// IsRenderedLegend reports whether this node is the rendered legend of its
// parent fieldset. Mirrors LayoutObject::IsRenderedLegend
// (layout_object.h:1663-1670, layout_object.cc:880-892 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) IsRenderedLegend() bool {
	return n != nil && n.parent.GetRenderedLegend() == n
}

// IsAnonymousFieldsetContentBox reports whether this node is the anonymous
// content box of a fieldset (Blink: IsAnonymous() && Parent()->IsFieldset()).
func (n *LayoutInputNode) IsAnonymousFieldsetContentBox() bool {
	return n != nil && n.isAnonymous && n.parent.IsFieldsetContainer()
}
