package layout

import (
	"math"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
)

// PaintLayerScrollableArea is the scroll range of a scroll container
// fragment: its scroll origin and the minimum/maximum scroll offsets derived
// from its scrollable overflow. Mirrors the parts of Blink's
// PaintLayerScrollableArea (core/paint/paint_layer_scrollable_area.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) that position scrolled
// contents.
//
// Blink keeps the area on the LayoutBox's PaintLayer and lets it outlive
// layout; louis14 keeps the persistent scroll offset on the element
// (html.Node.ScrollOffset) and builds the area from the fragment each time
// fragmentToBox converts it, which re-clamps the offset against the new
// overflow as ClampScrollOffsetAfterOverflowChange does (paint_layer_
// scrollable_area.cc:1209-1245 @ a9f50e522efa). It lives in pkg/layout,
// not pkg/render (louis14's core/paint), because the scroll translation is
// applied while fragments become the absolutely positioned box tree, which
// precedes sticky offsetting and paint.
//
// The LayoutView's area (newLayoutViewScrollableArea) has no fragment:
// louis14 builds no view fragment, so the view's scrollable overflow and
// client size are given, and its scroll offset is kept on the Document
// node (html.Document.Root), the LayoutView's node.
//
// Not ported: scrollbars as widgets (including the viewport's), snapping
// of the viewport, scroll anchoring and the root scroller.
type PaintLayerScrollableArea struct {
	// fragment is the scroll container's fragment; nil for the LayoutView.
	fragment *PhysicalFragment
	// overflowRect is overflow_rect_: the scrollable overflow in border-box
	// space, grown to at least the client size.
	overflowRect geometry.PhysicalRect
	// scrollOriginX/Y is scroll_origin_: the position of the initial scroll
	// offset (0,0) within the scrollable overflow, measured from its
	// left/top edge — nonzero when content overflows leftward or upward.
	scrollOriginX, scrollOriginY float64
	clientWidth, clientHeight    float64
}

// IsScrollContainer reports whether f is a scroll container
// (PhysicalFragment::IsScrollContainer, core/layout/physical_fragment.h:409-411
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (f *PhysicalFragment) IsScrollContainer() bool {
	return f.IsCSSBox() && f.Style != nil && isScrollContainerObject(f.Style, f.Node, f.LayoutNode)
}

// NewPaintLayerScrollableArea returns the scrollable area of fragment, or
// nil if fragment is not a scroll container (only a scroll container has
// one, LayoutBox::GetScrollableArea). The viewport-defining element is not:
// the LayoutView scrolls its contents (newLayoutViewScrollableArea).
func NewPaintLayerScrollableArea(fragment *PhysicalFragment) *PaintLayerScrollableArea {
	if fragment == nil || !fragment.IsScrollContainer() {
		return nil
	}
	a := &PaintLayerScrollableArea{fragment: fragment}
	a.updateScrollDimensions()
	return a
}

// borderScrollbarOutsets returns the physical border plus scrollbar gutter
// on each side (BorderOutsets() + ComputeScrollbars()).
func (a *PaintLayerScrollableArea) borderScrollbarOutsets() (border, scrollbar PhysicalEdges) {
	if bd := a.fragment.BoxData; bd != nil {
		return bd.Border, bd.Scrollbar
	}
	return PhysicalEdges{}, PhysicalEdges{}
}

// updateScrollDimensions mirrors PaintLayerScrollableArea::
// UpdateScrollDimensions (paint_layer_scrollable_area.cc:940-954 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the overflow rect is the
// box's scrollable overflow united with the client size at the overflow's
// offset, then the scroll origin follows from it.
func (a *PaintLayerScrollableArea) updateScrollDimensions() {
	border, scrollbar := a.borderScrollbarOutsets()
	size := a.fragment.Size
	// LayoutContentRect(kExcludeScrollbars), paint_layer_scrollable_area.cc:
	// 653-667 @ a9f50e522efa.
	a.clientWidth = max(0, size.WidthF64()-border.Left-border.Right-scrollbar.Left-scrollbar.Right)
	a.clientHeight = max(0, size.HeightF64()-border.Top-border.Bottom-scrollbar.Top-scrollbar.Bottom)
	a.setScrollableOverflow(a.fragment.ScrollableOverflow(), border, scrollbar)
}

// setScrollableOverflow is the tail of UpdateScrollDimensions: the overflow
// rect is overflow united with the client size at the overflow's offset,
// then the scroll origin follows from it.
func (a *PaintLayerScrollableArea) setScrollableOverflow(overflow geometry.PhysicalRect, border, scrollbar PhysicalEdges) {
	client := geometry.PhysicalRect{
		Offset: overflow.Offset,
		Size:   geometry.PhysicalSizeFromF64Round(a.clientWidth, a.clientHeight),
	}
	a.overflowRect = overflow.UniteEvenIfEmpty(client)
	a.updateScrollOrigin(border, scrollbar)
}

// newLayoutViewScrollableArea returns the LayoutView's scrollable area: a
// client rect of viewContent's size (the view has no border; scrollbars
// are the scrollbars and gutters it reserves) over the view's scrollable
// overflow — louis14's
// stand-in for UpdateScrollDimensions on the view's own fragment
// (paint_layer_scrollable_area.cc:940-954 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose ScrollableOverflowRect
// is LayoutView::DocumentRect (layout/layout_view.cc:801-804).
func newLayoutViewScrollableArea(viewContent PhysicalRect, scrollbars PhysicalEdges, overflow geometry.PhysicalRect) *PaintLayerScrollableArea {
	a := &PaintLayerScrollableArea{clientWidth: viewContent.Size.Width, clientHeight: viewContent.Size.Height}
	a.setScrollableOverflow(overflow, PhysicalEdges{}, scrollbars)
	return a
}

// updateScrollOrigin mirrors PaintLayerScrollableArea::UpdateScrollOrigin
// (paint_layer_scrollable_area.cc:927-938 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the floored distance from the
// overflow rect's left/top to the padding box, plus the left/top scrollbar
// (LayoutBox::OriginAdjustmentForScrollbars, layout_box.cc:1766-1773 @
// a9f50e522efa).
func (a *PaintLayerScrollableArea) updateScrollOrigin(border, scrollbar PhysicalEdges) {
	left := a.overflowRect.Offset.LeftF64() - border.Left
	top := a.overflowRect.Offset.TopF64() - border.Top
	a.scrollOriginX = math.Floor(-left) + math.Trunc(scrollbar.Left)
	a.scrollOriginY = math.Floor(-top) + math.Trunc(scrollbar.Top)
}

// scrollableAxes mirrors PaintLayerScrollableArea::ScrollableAxes
// (paint_layer_scrollable_area.cc:2484-2508 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the LayoutView always
// scrolls both axes; another box scrolls an axis whose overflow value is
// scrollable.
func (a *PaintLayerScrollableArea) scrollableAxes() (horizontal, vertical bool) {
	if a.fragment == nil {
		return true, true
	}
	return a.fragment.Style.IsOverflowValueScrollableX(), a.fragment.Style.IsOverflowValueScrollableY()
}

// clampNonScrollableAxesOffsets zeroes the offset on an axis that cannot
// scroll. Mirrors PaintLayerScrollableArea::ClampNonScrollableAxesOffsets
// (paint_layer_scrollable_area.cc:3750-3760 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *PaintLayerScrollableArea) clampNonScrollableAxesOffsets(x, y float64) (float64, float64) {
	horizontal, vertical := a.scrollableAxes()
	if !horizontal {
		x = 0
	}
	if !vertical {
		y = 0
	}
	return x, y
}

// computeScrollableSize mirrors PaintLayerScrollableArea::
// ComputeScrollableSize (paint_layer_scrollable_area.cc:3714-3748 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the pixel-snapped contents
// size (at least the visible size) minus the visible (client) size.
func (a *PaintLayerScrollableArea) computeScrollableSize() (float64, float64) {
	visibleW, visibleH := math.Round(a.clientWidth), math.Round(a.clientHeight)
	contentsW := max(math.Round(a.overflowRect.Size.WidthF64()), visibleW)
	contentsH := max(math.Round(a.overflowRect.Size.HeightF64()), visibleH)
	return contentsW - visibleW, contentsH - visibleH
}

// MinimumScrollOffset mirrors PaintLayerScrollableArea::
// MinimumScrollOffsetInt (paint_layer_scrollable_area.cc:640-642 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *PaintLayerScrollableArea) MinimumScrollOffset() html.ScrollOffset {
	x, y := a.clampNonScrollableAxesOffsets(-a.scrollOriginX, -a.scrollOriginY)
	return html.ScrollOffset{X: x, Y: y}
}

// MaximumScrollOffset mirrors PaintLayerScrollableArea::
// MaximumScrollOffsetInt (paint_layer_scrollable_area.cc:644-647 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *PaintLayerScrollableArea) MaximumScrollOffset() html.ScrollOffset {
	w, h := a.computeScrollableSize()
	x, y := a.clampNonScrollableAxesOffsets(-a.scrollOriginX+w, -a.scrollOriginY+h)
	return html.ScrollOffset{X: x, Y: y}
}

// ClampScrollOffset clamps offset into [MinimumScrollOffset,
// MaximumScrollOffset]. Mirrors ScrollableArea::ClampScrollOffset
// (scroll/scrollable_area.cc:1029-1035 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (a *PaintLayerScrollableArea) ClampScrollOffset(offset html.ScrollOffset) html.ScrollOffset {
	return clampScrollOffset(offset, a.MinimumScrollOffset(), a.MaximumScrollOffset())
}

// ClampAndRoundScrollOffset returns offset as the box's scrollable area stores
// it: clamped into the scroll range, then in whole pixels
// (html.ScrollOffset.Rounded).
func (b *Box) ClampAndRoundScrollOffset(offset html.ScrollOffset) html.ScrollOffset {
	return clampScrollOffset(offset, b.MinimumScrollOffset, b.MaximumScrollOffset).Rounded()
}

func clampScrollOffset(offset, lo, hi html.ScrollOffset) html.ScrollOffset {
	return html.ScrollOffset{
		X: max(min(offset.X, hi.X), lo.X),
		Y: max(min(offset.Y, hi.Y), lo.Y),
	}
}

// ScrolledContentOffset returns how far contents are translated by
// scrolling at the clamped scroll offset: the offset floored. Mirrors
// LayoutBox::ScrolledContentOffset (layout_box.cc:1781-1787 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); fragmentToBox subtracts it
// from the contents' paint offset, the effect of the ScrollTranslation
// paint property node (-ScrollPosition) combined with the ScrollOrigin
// already in the contents' paint offset.
func ScrolledContentOffset(offset html.ScrollOffset) (dx, dy float64) {
	return math.Floor(offset.X), math.Floor(offset.Y)
}

// applyScrollableArea records fragment's scroll state on box — the
// element's requested scroll offset clamped to the scroll range, the range
// itself (the scrollbar painter positions the thumb from them) and which
// scrollbars exist — and returns the scrolled content offset. Zero for a
// non-scroll-container, which has no scrollbars.
func applyScrollableArea(fragment *PhysicalFragment, box *Box) (dx, dy float64) {
	area := NewPaintLayerScrollableArea(fragment)
	if area == nil {
		return 0, 0
	}
	var requested html.ScrollOffset
	if fragment.Node != nil {
		requested = fragment.Node.ScrollOffset
	}
	box.HasHorizontalScrollbar, box.HasVerticalScrollbar = scrollbarExistence(fragment.LayoutNode, fragment.Style)
	area.applyTo(box, requested)
	area.snapAfterLayout(box)
	return ScrolledContentOffset(box.ScrollOffset)
}

// applyTo records the area's scroll range on box with the requested offset
// clamped into it, and returns the scrolled content offset.
func (a *PaintLayerScrollableArea) applyTo(box *Box, requested html.ScrollOffset) (dx, dy float64) {
	box.ScrollSize = PhysicalSize{
		Width:  a.overflowRect.Size.WidthF64(),
		Height: a.overflowRect.Size.HeightF64(),
	}
	box.MinimumScrollOffset = a.MinimumScrollOffset()
	box.MaximumScrollOffset = a.MaximumScrollOffset()
	box.ScrollOffset = a.ClampScrollOffset(requested)
	return ScrolledContentOffset(box.ScrollOffset)
}

// ScrollPosition mirrors ScrollableArea::ScrollPosition
// (scroll/scrollable_area.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// the position of the scroll offset.
func (b *Box) ScrollPosition() html.ScrollOffset {
	return html.ScrollOffset(b.ScrollOffsetToPosition(b.ScrollOffset))
}

// ScrollOffsetToPosition mirrors ScrollableArea::ScrollOffsetToPosition
// (scroll/scrollable_area.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// the scroll offset measured from the overflow rect's left/top edge,
// ScrollOffset + ScrollOrigin. MinimumScrollOffset is −ScrollOrigin on every
// scrollable axis, and a scroll container never has a non-scrollable
// (overflow:clip) axis, so this is offset − MinimumScrollOffset. The offset
// itself for a box that is not a scroll container.
func (b *Box) ScrollOffsetToPosition(offset html.ScrollOffset) geometry.PointF {
	return geometry.PointF{X: offset.X - b.MinimumScrollOffset.X, Y: offset.Y - b.MinimumScrollOffset.Y}
}

// scrollPositionToOffset is the inverse of ScrollOffsetToPosition
// (PaintLayerScrollableArea::ScrollPositionToOffset, core/paint/
// paint_layer_scrollable_area.h:320-323 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (b *Box) scrollPositionToOffset(position geometry.PointF) html.ScrollOffset {
	return html.ScrollOffset{X: position.X + b.MinimumScrollOffset.X, Y: position.Y + b.MinimumScrollOffset.Y}
}

// scrollbarExistence reports which scrollbars the box has: an
// overflow:scroll axis always has its scrollbar, an overflow:auto axis
// when node's last layout found it needed (updateScrollbarsAfterLayout),
// any other axis never. The pair is PaintLayerScrollableArea::
// HasHorizontalScrollbar / HasVerticalScrollbar as
// ComputeScrollbarExistence leaves them (core/paint/
// paint_layer_scrollable_area.cc:1732-1849 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): kAlwaysOn for scroll,
// kAlwaysOff for hidden, clip and visible, overflow-dependent for auto; none
// for a box that never has scrollbars (neverHasScrollbars). A nil node (a
// style-only caller) has no auto scrollbars.
func scrollbarExistence(node *LayoutInputNode, style *css.Style) (horizontal, vertical bool) {
	exists := func(overflow css.OverflowType, autoScrollbar bool) bool {
		return overflow == css.OverflowScroll || (overflow == css.OverflowAuto && autoScrollbar)
	}
	horizontal = exists(style.GetOverflowX(), node != nil && node.hasHorizontalScrollbar)
	vertical = exists(style.GetOverflowY(), node != nil && node.hasVerticalScrollbar)
	if (horizontal || vertical) && neverHasScrollbars(node) {
		return false, false
	}
	return horizontal, vertical
}

// canHaveOverflowScrollbars reports whether node's box may have scrollbars
// for its overflow: not when it is the viewport-defining element, whose
// overflow — and so whose scrollbars — are the viewport's. Mirrors
// CanHaveOverflowScrollbars (core/paint/paint_layer_scrollable_area.cc:
// 1409-1411 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is also the
// term LayoutBlock::RespectsCSSOverflow adds (core/layout/layout_block.cc:
// 166-170, same SHA; :115-119 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// which respectsCSSOverflow, given a style and a DOM node, cannot test: that
// element is no scroll container and does not clip. A nil node (a
// style-only caller, an anonymous box) is not the viewport-defining element,
// and neither is one laid out in no view (without layoutRootInView): it has
// no viewport to give its overflow to.
func canHaveOverflowScrollbars(node *LayoutInputNode) bool {
	view := node.DocumentElement().LayoutView()
	return view == nil || node != view.viewportDefiningElement
}

// neverHasScrollbars reports whether node's box has no scrollbars whatever
// its overflow: the early exit of PaintLayerScrollableArea::
// ComputeScrollbarExistence (core/paint/paint_layer_scrollable_area.cc:
// 1738-1747 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) —
// !CanHaveOverflowScrollbars, the hide-scrollbars setting, IsFieldset() or
// IsFrameSet(); a fieldset's anonymous content box scrolls for it. The
// exit's other terms are not node properties here: scrollbar-width: none
// is classicScrollbarWidth's zero, and louis14 has no visual viewport.
// IsFieldsetContainer is narrower than Blink's IsFieldset(): a
// fieldset whose display louis14 does not lay out as a fieldset container
// (inline, table and table parts; IsFieldsetContainerElement) keeps its
// scrollbars.
func neverHasScrollbars(node *LayoutInputNode) bool {
	return node.IsFieldsetContainer() || node.IsFrameSet() || !canHaveOverflowScrollbars(node) || hideScrollbars(node)
}

// hideScrollbars reports whether the page node is in has the
// hide-scrollbars setting (LayoutContext.HideScrollbars; Blink's
// GetFrame()->GetSettings()->GetHideScrollbars()), read off the view of
// node's document. False for a node outside a document being laid out.
func hideScrollbars(node *LayoutInputNode) bool {
	view := node.DocumentElement().LayoutView()
	return view != nil && view.hideScrollbars
}

// settleScrollbarsAfterLayout brings node's overflow:auto scrollbars up to
// date for result (updateScrollbarsAfterLayout, Blink's
// PaintLayerScrollableArea::UpdateAfterLayout) and returns the scrollbars
// and gutters the box then reserves (BlockNode::Layout's scrollbars_after,
// core/layout/block_node.cc:594 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). scrollbarsBefore are the ones
// result was laid out with. No Blink analog for the second judgment below.
//
// A scrollbar that appears or goes inside a gutter already reserved for it
// changes no edge, so the box is not laid out again, yet it changes the
// client size the other axis is judged against (HasHorizontalOverflow /
// HasVerticalOverflow). That axis is judged once more on the same result:
// with the edges unchanged another layout would produce this result
// again. One more judgment settles it: the gutter's scrollbar is decided
// from the other axis's, which did not change, or the edges would have.
//
// Divergence from Blink: PaintLayerScrollableArea::UpdateAfterLayout
// (core/paint/paint_layer_scrollable_area.cc:1021-1075, same SHA) runs
// once per layout and leaves the other axis as it was until the box's next
// layout; its auto scrollbars are not memoryless (the TODO in
// HasHorizontalOverflow, :1369-1376, crbug.com/625300). There a box laid
// out once ends without the scrollbar a box laid out twice gets. louis14
// takes the state Blink reaches on that next layout, so the result does
// not depend on how many times the container lays the box out.
func settleScrollbarsAfterLayout(node *LayoutInputNode, result *LayoutResult, minFinalBlockSize float64, wdm WritingDirectionMode, scrollbarsBefore LogicalEdges) LogicalEdges {
	style := node.Style()
	changed := updateScrollbarsAfterLayout(node, result, minFinalBlockSize, wdm)
	scrollbarsAfter := computeScrollbarsForNode(node, style, wdm)
	if changed && scrollbarsAfter == scrollbarsBefore &&
		updateScrollbarsAfterLayout(node, result, minFinalBlockSize, wdm) {
		scrollbarsAfter = computeScrollbarsForNode(node, style, wdm)
	}
	return scrollbarsAfter
}

// updateScrollbarsAfterLayout decides node's overflow:auto scrollbars from
// result's scrollable overflow and reports whether they changed. An auto
// axis needs its scrollbar when the scroll size rounds above the box less
// its border and the other axis's existing scrollbar — an empty
// scrollbar-gutter counts as room — and the scrollport has extent in the
// other axis; when both axes are auto and the overflow fits the scrollport
// with the scrollbars included, neither is needed. A frozen scrollbar
// keeps its state. A change marks the ancestors' intrinsic inline sizes
// dirty for their relayout check.
// minFinalBlockSize is a lower bound on the box's final border-box block
// size when it is larger than the one laid out here (0 otherwise).
// Mirrors PaintLayerScrollableArea::UpdateAfterLayout /
// ComputeScrollbarExistence / HasHorizontalOverflow / HasVerticalOverflow
// / TryRemovingAutoScrollbars (core/paint/paint_layer_scrollable_area.cc:
// 1021-1075, :1732-1847, :1368-1389, :1851-1890 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). HasHorizontalOverflow's
// allowance for a vertical scrollbar added during a relayout is omitted:
// its NeedsRelayout flag has no setter at that SHA, so it never applies.
// A box that never has scrollbars (neverHasScrollbars) records none:
// ComputeScrollbarExistence answers for it before reading the overflow.
func updateScrollbarsAfterLayout(node *LayoutInputNode, result *LayoutResult, minFinalBlockSize float64, wdm WritingDirectionMode) bool {
	style := node.Style()
	if result == nil || result.Status != LayoutResultSuccess || style == nil {
		return false
	}
	thickness := classicScrollbarWidth(style)
	if thickness == 0 {
		return false
	}
	autoX, autoY := style.GetOverflowX() == css.OverflowAuto, style.GetOverflowY() == css.OverflowAuto
	if (!autoX && !autoY) || neverHasScrollbars(node) {
		return false
	}
	a := NewPaintLayerScrollableArea(result.Fragment)
	if a == nil {
		return false
	}
	// The scrollport with the scrollbars and gutters: the border box less
	// its border, not below zero (LayoutContentRect(kIncludeScrollbars),
	// paint_layer_scrollable_area.cc:653-667 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An auto scrollbar is not
	// added while the box shows none of its contents in the other axis.
	border, _ := a.borderScrollbarOutsets()
	size := result.Fragment.Size
	portWidth := max(0, size.WidthF64()-border.Left-border.Right)
	portHeight := max(0, size.HeightF64()-border.Top-border.Bottom)
	// A box whose block size will grow after this layout (a table cell the
	// table stretches to at least its content) is judged at that size.
	if grow := minFinalBlockSize - NewLogicalFragment(wdm, result.Fragment).BlockSize(); grow > 0 {
		if wdm.IsVertical() {
			portWidth += grow
		} else {
			portHeight += grow
		}
	}
	// HasHorizontalOverflow / HasVerticalOverflow: the scroll size against
	// the scrollport less the other axis's scrollbar, if it exists. The
	// scrollbar's whole thickness is taken off, without a floor: in a box
	// narrower than a vertical scrollbar the client width is negative, and
	// the horizontal scrollbar appears with the vertical one.
	needsHorizontal, needsVertical := scrollbarExistence(node, style)
	clientWidth, clientHeight := portWidth, portHeight
	if needsVertical {
		clientWidth -= thickness
	}
	if needsHorizontal {
		clientHeight -= thickness
	}
	scrollWidth, scrollHeight := a.overflowRect.Size.WidthF64(), a.overflowRect.Size.HeightF64()
	if autoX {
		needsHorizontal = math.Round(scrollWidth) > math.Round(clientWidth) && portHeight > 0
	}
	if autoY {
		needsVertical = math.Round(scrollHeight) > math.Round(clientHeight) && portWidth > 0
	}
	frozenH, frozenV := node.frozenHorizontalScrollbar, node.frozenVerticalScrollbar
	if autoX && autoY && !frozenH && !frozenV && (needsHorizontal || needsVertical) &&
		scrollWidth <= portWidth && scrollHeight <= portHeight {
		needsHorizontal, needsVertical = false, false
	}
	changed := false
	if autoX && !frozenH && needsHorizontal != node.hasHorizontalScrollbar {
		node.hasHorizontalScrollbar, changed = needsHorizontal, true
	}
	if autoY && !frozenV && needsVertical != node.hasVerticalScrollbar {
		node.hasVerticalScrollbar, changed = needsVertical, true
	}
	if changed {
		for p := node.parent; p != nil; p = p.parent {
			p.intrinsicLogicalWidthsDirty = true
		}
	}
	return changed
}
