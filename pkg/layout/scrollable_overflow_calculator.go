package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
)

// ScrollableOverflowCalculator determines a fragment's scrollable overflow
// (also known as layout overflow), CSS Overflow 3 §2.2
// (https://drafts.csswg.org/css-overflow-3/#scrollable), in the fragment's
// border-box physical coordinate space. Mirrors Blink's
// ScrollableOverflowCalculator (core/layout/scrollable_overflow_calculator.h:
// 22-100, .cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); BoxFragmentBuilder.
// Build runs it (updateScrollableOverflow) and stores the result on the
// fragment, as PhysicalBoxFragment::Create does (physical_box_fragment.cc:
// 213-240 @ a9f50e522efa).
//
// Not ported (louis14 has no model for them yet):
//   - inflow bounds (BoxFragmentBuilder::inflow_bounds_,
//     box_fragment_builder.cc:283-369 @ a9f50e522efa): a scroll
//     container's in-flow children plus its end padding do not extend
//     the overflow, so Result takes no inflow bounds.
//   - is_view_ on the calculator itself: louis14 builds no view fragment.
//     The view's fixed-position children are left out where louis14 keeps
//     them, in the document element's fragment (updateScrollableOverflow).
//   - IsOverscrollAreaParent (scrolls_all_directions_),
//     LayoutTextCombine, IsHiddenForPaint, ::view-transition children,
//     AddTableSelfRect (collapsed borders), and the out-of-flow clip clamp
//     under block fragmentation (scrollable_overflow_calculator.cc:302-333
//     @ a9f50e522efa), which walks the containing-block chain louis14
//     fragments do not carry.
type ScrollableOverflowCalculator struct {
	writingDirection  WritingDirectionMode
	isScrollContainer bool
	hasLeftOverflow   bool
	hasTopOverflow    bool

	paddingRect        geometry.PhysicalRect
	scrollableOverflow geometry.PhysicalRect
}

// NewScrollableOverflowCalculator starts the calculation for a fragment of
// node with the given physical borders, scrollbar gutters, padding and
// border-box size; the overflow starts as the padding rect. isCSSBox is
// false for a fragmentainer, which is never a scroll container. Mirrors
// ScrollableOverflowCalculator's constructor (scrollable_overflow_
// calculator.cc:71-101 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func NewScrollableOverflowCalculator(node *LayoutInputNode, isCSSBox bool, borders, scrollbar PhysicalEdges, size geometry.PhysicalSize, writingDirection WritingDirectionMode) ScrollableOverflowCalculator {
	c := ScrollableOverflowCalculator{writingDirection: writingDirection}
	if isCSSBox && node != nil {
		c.isScrollContainer = isScrollContainerBox(node.Style(), node.DOMNode)
		if d := node.Style().GetDisplay(); d == css.DisplayFlex || d == css.DisplayInlineFlex {
			c.hasLeftOverflow, c.hasTopOverflow = flexHasLeftTopOverflow(node.Style(), writingDirection)
		} else {
			c.hasLeftOverflow = hasLeftOverflow(writingDirection)
			c.hasTopOverflow = hasTopOverflow(writingDirection)
		}
	}
	left := borders.Left + scrollbar.Left
	top := borders.Top + scrollbar.Top
	c.paddingRect = geometry.PhysicalRect{
		Offset: geometry.PhysicalOffsetFromF64Round(left, top),
		Size: geometry.PhysicalSizeFromF64Round(
			max(0, size.WidthF64()-left-borders.Right-scrollbar.Right),
			max(0, size.HeightF64()-top-borders.Bottom-scrollbar.Bottom)),
	}
	c.scrollableOverflow = c.paddingRect
	return c
}

// Result returns the scrollable overflow gathered so far. Mirrors
// ScrollableOverflowCalculator::Result (scrollable_overflow_calculator.cc:
// 103-120 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) without inflow
// bounds (see the type doc).
func (c *ScrollableOverflowCalculator) Result() geometry.PhysicalRect {
	return c.scrollableOverflow
}

// AddChild adds the scrollable overflow of child, placed at offset from this
// fragment's border-box origin. A line box contributes as Blink's fragment
// items do (louis14 keeps line boxes and their runs as child fragments
// rather than a flat item list). Mirrors ScrollableOverflowCalculator::
// AddChild (scrollable_overflow_calculator.h:44-52 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *ScrollableOverflowCalculator) AddChild(child *PhysicalFragment, offset geometry.PhysicalOffset) {
	switch child.Type {
	case FragmentLineBox:
		c.addLineBoxItems(child, offset)
	case FragmentText:
		c.addOverflow(geometry.PhysicalRect{Offset: offset, Size: child.Size}, false)
	default:
		overflow := c.scrollableOverflowForPropagation(child)
		overflow.Offset = overflow.Offset.Add(offset)
		c.addOverflow(overflow, child.IsFragmentainerBox())
	}
}

// addLineBoxItems adds a line box placed at offset: its own rect (not
// adjusted for the scroll origin), then each run in it — text by its rect,
// boxes by their propagated overflow — at its position in this fragment.
// On a line with hanging white space, text and inline boxes (not atomic
// inlines) end where the line's rect does. Mirrors
// ScrollableOverflowCalculator::AddItemsInternal
// (scrollable_overflow_calculator.cc:126-182 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose items carry container-
// relative offsets with relative positioning applied.
func (c *ScrollableOverflowCalculator) addLineBoxItems(line *PhysicalFragment, offset geometry.PhysicalOffset) {
	lineRect := geometry.PhysicalRect{Offset: offset, Size: line.Size}
	if !lineRect.IsEmpty() {
		c.scrollableOverflow = c.scrollableOverflow.UniteEvenIfEmpty(lineRect)
	}
	for _, item := range line.Children {
		child := item.Fragment
		if child == nil {
			continue
		}
		childOffset := offset.Add(item.Offset)
		switch {
		case !line.HasHanging:
			c.AddChild(child, childOffset)
		case child.Type == FragmentText:
			c.addOverflow(c.adjustOverflowForHanging(lineRect, geometry.PhysicalRect{Offset: childOffset, Size: child.Size}), false)
		case child.IsInlineBox():
			overflow := c.scrollableOverflowForPropagation(child)
			overflow.Offset = overflow.Offset.Add(childOffset)
			c.addOverflow(c.adjustOverflowForHanging(lineRect, overflow), false)
		default:
			c.AddChild(child, childOffset)
		}
	}
}

// adjustOverflowForHanging ends overflow, a text or inline box's on a line
// with hanging white space, at the edges of the line's rect along the
// inline axis. Mirrors ScrollableOverflowCalculator::
// AdjustOverflowForHanging (scrollable_overflow_calculator.cc:196-212 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *ScrollableOverflowCalculator) adjustOverflowForHanging(lineRect, overflow geometry.PhysicalRect) geometry.PhysicalRect {
	if c.writingDirection.IsHorizontal() {
		left := layoutunit.Max(overflow.Offset.Left, lineRect.Offset.Left)
		right := layoutunit.Min(overflow.Right(), lineRect.Right())
		overflow.Offset.Left, overflow.Size.Width = left, right.Sub(left)
	} else {
		top := layoutunit.Max(overflow.Offset.Top, lineRect.Offset.Top)
		bottom := layoutunit.Min(overflow.Bottom(), lineRect.Bottom())
		overflow.Offset.Top, overflow.Size.Height = top, bottom.Sub(top)
	}
	return overflow
}

// addOverflow unites a child's overflow, first clamped to the scroll origin
// when this is a scroll container. An empty overflow is skipped unless it
// is a fragmentainer's (a column gap can overflow on its own). Mirrors
// ScrollableOverflowCalculator::AddOverflow (scrollable_overflow_
// calculator.h:72-81 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *ScrollableOverflowCalculator) addOverflow(childOverflow geometry.PhysicalRect, childIsFragmentainer bool) {
	if c.isScrollContainer {
		childOverflow = c.adjustOverflowForScrollOrigin(childOverflow)
	}
	if !childOverflow.IsEmpty() || childIsFragmentainer {
		c.scrollableOverflow = c.scrollableOverflow.UniteEvenIfEmpty(childOverflow)
	}
}

// adjustOverflowForScrollOrigin clips overflow that lies before the scroll
// origin: a scroll container cannot scroll to content left of its padding
// box unless it has left overflow (RTL / vertical-rl), nor above it unless
// it has top overflow. Mirrors ScrollableOverflowCalculator::
// AdjustOverflowForScrollOrigin (scrollable_overflow_calculator.cc:214-238
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), scrolls_all_directions_
// false.
func (c *ScrollableOverflowCalculator) adjustOverflowForScrollOrigin(overflow geometry.PhysicalRect) geometry.PhysicalRect {
	pr := c.paddingRect
	var left, right, top, bottom layoutunit.LayoutUnit
	if c.hasLeftOverflow {
		left = layoutunit.Min(pr.Right(), overflow.Offset.Left)
		right = layoutunit.Min(pr.Right(), overflow.Right())
	} else {
		left = layoutunit.Max(pr.Offset.Left, overflow.Offset.Left)
		right = layoutunit.Max(pr.Offset.Left, overflow.Right())
	}
	if c.hasTopOverflow {
		top = layoutunit.Min(pr.Bottom(), overflow.Offset.Top)
		bottom = layoutunit.Min(pr.Bottom(), overflow.Bottom())
	} else {
		top = layoutunit.Max(pr.Offset.Top, overflow.Offset.Top)
		bottom = layoutunit.Max(pr.Offset.Top, overflow.Bottom())
	}
	return geometry.PhysicalRect{
		Offset: geometry.PhysicalOffset{Left: left, Top: top},
		Size:   geometry.PhysicalSize{Width: right.Sub(left), Height: bottom.Sub(top)},
	}
}

// scrollableOverflowForPropagation is the overflow child contributes to its
// container, in child's border-box space: a non-CSS box (fragmentainer)
// passes its own scrollable overflow through; a CSS box contributes its
// border box, united with its own scrollable overflow unless it has layout
// containment, is an inline box, or clips both axes without
// overflow-clip-margin — clipped to its border box per clipped axis, or to
// the overflow-clip-margin rect — then mapped through its transform.
// Mirrors ScrollableOverflowCalculator::ScrollableOverflowForPropagation
// (scrollable_overflow_calculator.cc:240-300 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *ScrollableOverflowCalculator) scrollableOverflowForPropagation(child *PhysicalFragment) geometry.PhysicalRect {
	if !child.IsCSSBox() {
		return child.ScrollableOverflow()
	}
	overflow := geometry.PhysicalRect{Size: child.Size}
	// For a CSS box, a non-empty clip-axis set is exactly
	// HasNonVisibleOverflow, and both axes is ShouldClipOverflowAlongBothAxis.
	axes := child.GetOverflowClipAxes()
	applyClipMargin := child.ShouldApplyOverflowClipMargin()
	ignoreScrollableOverflow := child.ShouldApplyLayoutContainment() ||
		child.IsInlineBox() ||
		(axes == OverflowClipBothAxis && !applyClipMargin)
	if !ignoreScrollableOverflow {
		childOverflow := child.ScrollableOverflow()
		if axes != NoOverflowClip {
			if applyClipMargin {
				o := child.OverflowClipMarginOutsets()
				clipRect := geometry.PhysicalRect{Size: child.Size}.ExpandEdges(
					layoutunit.FromFloat64Round(o.Top), layoutunit.FromFloat64Round(o.Right),
					layoutunit.FromFloat64Round(o.Bottom), layoutunit.FromFloat64Round(o.Left))
				childOverflow = childOverflow.Intersect(clipRect)
			} else {
				if axes&OverflowClipX != 0 {
					childOverflow.Offset.Left = layoutunit.Zero
					childOverflow.Size.Width = child.Size.Width
				}
				if axes&OverflowClipY != 0 {
					childOverflow.Offset.Top = layoutunit.Zero
					childOverflow.Size.Height = child.Size.Height
				}
			}
		}
		overflow = overflow.UniteEvenIfEmpty(childOverflow)
	}
	if transform, ok := transformForChildFragment(child); ok {
		overflow = geometry.PhysicalRectEnclosingRect(transform.MapRect(overflow.ToRectF()))
	}
	return overflow
}

// transformForChildFragment returns the transform child's overflow is
// mapped through into its container: ComputedStyle::ApplyTransform about
// its transform-origin over its reference box (ComputeReferenceBox). Mirrors
// GetTransformForChildFragment (core/layout/transform_utils.cc:51-84 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for a container without
// `perspective`; the container's perspective is not applied and the result
// is flattened to 2D (AffineTransform::FromTransform), as the paint path's
// flat branch does.
func transformForChildFragment(child *PhysicalFragment) (geometry.AffineTransform, bool) {
	style := child.Style
	if style == nil || !IsTransformableBox(style, child.Node) || !style.HasTransform() {
		return geometry.AffineTransform{}, false
	}
	var m geometry.Transform
	style.ApplyTransform(&m, ComputeReferenceBox(child),
		css.IncludeTransformOperations, css.IncludeTransformOrigin, css.IncludeIndependentTransformProperties)
	return geometry.AffineTransformFromTransform(m), true
}

// hasTopOverflow reports whether a box in writingDirection scrolls upward
// from its scroll origin. Mirrors LayoutBox::HasTopOverflow
// (layout_box.cc:3222-3238 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasTopOverflow(wdm WritingDirectionMode) bool {
	switch wdm.WM {
	case WritingModeSidewaysLR:
		return wdm.IsLTR()
	case WritingModeVerticalLR, WritingModeVerticalRL, WritingModeSidewaysRL:
		return !wdm.IsLTR()
	}
	return false
}

// hasLeftOverflow reports whether a box in writingDirection scrolls leftward
// from its scroll origin. Mirrors LayoutBox::HasLeftOverflow
// (layout_box.cc:3240-3256 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasLeftOverflow(wdm WritingDirectionMode) bool {
	if wdm.IsHorizontal() {
		return wdm.IsRTL()
	}
	return wdm.IsFlippedBlocks()
}

// flexHasLeftTopOverflow reports whether a flex container scrolls leftward
// / upward from its scroll origin: its overflow runs toward the physical
// sides that the main-start (reversed by *-reverse) and cross-start
// (reversed by wrap-reverse) map to. Mirrors LayoutFlexibleBox::
// HasLeftOverflow / HasTopOverflow and GetOverflowConverter
// (flex/layout_flexible_box.cc:17-54 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A side whose logical edge
// "overflows" converts to 1 in the physical edges.
func flexHasLeftTopOverflow(style *css.Style, wdm WritingDirectionMode) (left, top bool) {
	dir := style.GetFlexDirection()
	isDirectionReverse := dir == css.FlexDirectionRowReverse || dir == css.FlexDirectionColumnReverse
	isWrapReverse := style.GetFlexWrap() == css.FlexWrapWrapReverse
	// Overflow runs toward the logical end unless reversed.
	edges := LogicalEdges{InlineEnd: 1, BlockEnd: 1}
	reverseInline, reverseBlock := isDirectionReverse, isWrapReverse
	if dir == css.FlexDirectionColumn || dir == css.FlexDirectionColumnReverse {
		reverseInline, reverseBlock = isWrapReverse, isDirectionReverse
	}
	if reverseInline {
		edges.InlineStart, edges.InlineEnd = edges.InlineEnd, edges.InlineStart
	}
	if reverseBlock {
		edges.BlockStart, edges.BlockEnd = edges.BlockEnd, edges.BlockStart
	}
	physical := ToPhysicalEdges(edges, wdm)
	return physical.Left != 0, physical.Top != 0
}

// updateScrollableOverflow computes and records the fragment's scrollable
// overflow from its children, when it is a fragment of a node (not a line
// box or run) that is not replaced content (html.NeverScrolls;
// BoxFragmentBuilder::ShouldCalculateScrollableOverflow,
// box_fragment_builder.h:749-757 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; louis14 has no paginated
// root). louis14 child offsets are content-box relative where Blink's are
// border-box relative, so the content origin is added back; both have the
// relative offset applied (box_fragment_builder.cc:372-375 @ a9f50e522efa).
// Mirrors PhysicalBoxFragment::Create (physical_box_fragment.cc:213-240 @
// a9f50e522efa). Table layout calls it again after resizing a cell and
// shifting its content for vertical-align once built (no Blink analog:
// Blink's cell algorithm builds the final geometry once).
func (f *PhysicalFragment) updateScrollableOverflow() {
	// Only a box fragment records its own scrollable overflow (a line box's
	// is gathered by its container through addLineBoxItems).
	if f.Type != FragmentBox || f.LayoutNode == nil || (f.Node != nil && html.NeverScrolls(f.Node)) {
		return
	}
	var borders, scrollbar PhysicalEdges
	if bd := f.BoxData; bd != nil {
		borders, scrollbar = bd.Border, bd.Scrollbar
	}
	calculator := NewScrollableOverflowCalculator(f.LayoutNode, !f.IsFragmentainerBox(), borders, scrollbar, f.Size, f.WritingDirection)
	contentOrigin := f.contentOrigin()
	// The document element's fragment holds the LayoutView's children too: the
	// boxes of the top layer (HoldsForLayoutView), which
	// layoutViewScrollableOverflow adds to the view, and, unless the element
	// is a fixed container, the fixed-position ones, which do not scroll with
	// the document (is_view_, core/layout/scrollable_overflow_calculator.cc:83
	// and AddChild, .h:44-51 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	skipFixed := f.LayoutNode.IsDocumentElement() && !f.LayoutNode.IsFixedContainer()
	for _, child := range f.Children {
		if child.Fragment == nil || f.LayoutNode.HoldsForLayoutView(child.Fragment.LayoutNode) {
			continue
		}
		if skipFixed && child.Fragment.Style != nil && child.Fragment.Style.GetPosition() == css.PositionFixed {
			continue
		}
		calculator.AddChild(child.Fragment, contentOrigin.Add(child.Offset))
	}
	f.setScrollableOverflow(calculator.Result())
}

// contentOrigin returns the origin of f's content box in its border box, which
// the offsets of its children are relative to.
func (f *PhysicalFragment) contentOrigin() geometry.PhysicalOffset {
	if f.BoxData == nil {
		return geometry.PhysicalOffset{}
	}
	border, padding := f.BoxData.Border, f.BoxData.Padding
	return geometry.PhysicalOffsetFromF64Round(border.Left+padding.Left, border.Top+padding.Top)
}
