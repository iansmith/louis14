package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// Line numbers without a file are of core/layout/column_layout_algorithm.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// columnPseudoElement is the ::column pseudo-element of one column. Mirrors
// ColumnPseudoElement (core/dom/column_pseudo_element.h @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type columnPseudoElement struct {
	// multicol is the box of the originating element.
	multicol *LayoutInputNode
	// index is the column's place among the container's columns.
	index int
	// rect is the column in the border box of the container's first fragment.
	rect  geometry.PhysicalRect
	style *css.Style
}

// layoutBoxOfElement returns the fieldset's box for a fieldset's anonymous
// content box, else n. Its DOMNode is LayoutInputNode::EnclosingDOMNode.
func layoutBoxOfElement(n *LayoutInputNode) *LayoutInputNode {
	if n.IsAnonymousFieldsetContentBox() {
		return n.Parent()
	}
	return n
}

// columnPseudoStyle returns the style of the ::column pseudo-elements of
// multicol, the box of an element, nil if no rule matches. As in Element::
// GetOrCreateColumnPseudoElementIfNeeded (core/dom/element.cc:9692-9715 @
// feb46ee808abee961e9321277b70b55697d3f8ad), the first layout of its columns
// computes it.
func (ctx *LayoutContext) columnPseudoStyle(multicol *LayoutInputNode) *css.Style {
	view := ctx.LayoutView
	if view == nil {
		return ctx.computeColumnPseudoStyle(multicol)
	}
	style, ok := view.columnPseudoStyles[multicol]
	if !ok {
		style = ctx.computeColumnPseudoStyle(multicol)
		if view.columnPseudoStyles == nil {
			view.columnPseudoStyles = map[*LayoutInputNode]*css.Style{}
		}
		view.columnPseudoStyles[multicol] = style
	}
	return style
}

func (ctx *LayoutContext) computeColumnPseudoStyle(multicol *LayoutInputNode) *css.Style {
	node := multicol.DOMNode
	// No selector names the ::column of a pseudo-element
	// (IsSimpleSelectorValidAfterPseudoElement,
	// core/css/parser/css_selector_parser.cc:1239-1254 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if node == nil || isPseudoElementNode(node) {
		return nil
	}
	doc := node.GetDocument()
	if doc == nil {
		return nil
	}
	const pseudo = "column"
	width, height := ctx.ViewportWidth, ctx.ViewportHeight
	stylesheets := css.ActiveDocumentStylesheets(doc, width, height)
	if !css.HasPseudoElementRules(node, pseudo, stylesheets, width, height) {
		return nil
	}
	return css.ComputePseudoElementStyleInContainers(node, pseudo, stylesheets, ctx.ComputedStyles, width, height)
}

// columnPseudoElement returns the ::column of the column with the given index
// at offset in the content box, nil if the multicol has none. blockSize is
// that of the row of columns. Mirrors LayoutLine (:1385-1402). As in Blink,
// the converter's outer size is the content box though the offset is from the
// border box; this shifts the rect in flipped writing directions. An auto
// block size stays Indefinite (-1) there, as in Blink.
func (mla *MulticolLayoutAlgorithm) columnPseudoElement(index int, offset LogicalOffset, blockSize float64) *columnPseudoElement {
	multicol := layoutBoxOfElement(mla.node)
	style := mla.ctx.columnPseudoStyle(multicol)
	if style == nil {
		return nil
	}
	start, wdm := mla.containerBuilder.BorderScrollbarPadding(), mla.space.WritingDirection
	offset = offset.Add(LogicalOffset{InlineOffset: start.InlineStart, BlockOffset: start.BlockStart})
	size := ToPhysicalSize(LogicalSize{InlineSize: mla.usedColWidth, BlockSize: blockSize}, wdm.WM)
	converter := NewConverter(wdm, ToPhysicalSize(LogicalSize{InlineSize: mla.contentInlineSize, BlockSize: mla.remainingContentBlockSize}, wdm.WM))
	physicalOffset := converter.ToPhysicalOffset(offset, size)
	return &columnPseudoElement{
		multicol: multicol,
		index:    index,
		rect: geometry.PhysicalRect{
			Offset: geometry.PhysicalOffsetFromF64Round(physicalOffset.X, physicalOffset.Y),
			Size:   oldSizeToGeom(size),
		},
		style: style,
	}
}
