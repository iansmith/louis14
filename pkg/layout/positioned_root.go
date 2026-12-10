package layout

import (
	"cmp"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// layoutRootInView lays out the document root node in ctx's viewport and
// places its border box in the view. The LayoutView is the root's parent
// box: the root is laid out in (buildRootConstraintSpace), and placed
// against (placeRootInView), the view's content box — the viewport less
// the scrollbars and scrollbar gutters the view reserves
// (LayoutView.OverflowClipRect). The view is recorded on ctx and on root
// for the boxes the view contains (NewOutOfFlowLayoutPart) and the view's
// painter. When the layout shows the view needs an auto scrollbar
// (LayoutView.updateAfterLayout), the root is laid out again inside it.
// The returned offset is from the viewport's origin, without the root's
// relative offset (rootRelativeOffset). isOutermostMainFrame is false for
// a nested (iframe / object) document. Shared by the top-level and
// nested-document layouts.
func layoutRootInView(ctx *LayoutContext, root *LayoutInputNode, isOutermostMainFrame bool) (*LayoutResult, ConstraintSpace, PhysicalOffset) {
	view := newLayoutView(ctx, root, isOutermostMainFrame)
	ctx.LayoutView, root.layoutView = view, view
	root.style = layoutStyleForElement(root.style, view)
	rootStyle := root.Style()
	rootWDM := NewWritingDirectionMode(rootStyle)
	for layouts := 1; ; layouts++ {
		content := view.OverflowClipRect()
		space := buildRootConstraintSpace(rootStyle, rootWDM, content.Size.Width, content.Size.Height)
		result := layoutElement(ctx, root, space)
		if result == nil || result.Fragment == nil {
			return result, space, PhysicalOffset{}
		}
		offset := placeRootInView(rootStyle, rootWDM, content.Size.Width, content.Size.Height, result.Fragment)
		offset = PhysicalOffset{X: content.Offset.X + offset.X, Y: content.Offset.Y + offset.Y}
		if layouts == layoutViewMaxLayouts {
			return result, space, offset
		}
		if !view.updateAfterLayout(layoutViewScrollableOverflow(view, result.Fragment, offset, rootRelativeOffset(result, space), rootWDM, root.ViewportDefiningElement())) {
			return result, space, offset
		}
	}
}

// layoutStyleForElement returns the style the document element is laid out
// with: its computed style, with the writing mode and direction propagated
// to the viewport view when they differ — the body's, unless propagation
// is stopped, so the root box and the view it sits in run the way the body
// does. Mirrors HTMLHtmlElement::LayoutStyleForElement with
// NeedsLayoutStylePropagation and CreateLayoutStyle (core/html/
// html_html_element.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the
// file is not in louis14's Blink cache, so no line numbers). The computed
// style the cascade keeps is not changed. Not ported: CreateLayoutStyle's
// UpdateFontOrientation.
func layoutStyleForElement(style *css.Style, view *LayoutView) *css.Style {
	if style == nil {
		return nil
	}
	propagated := view.WritingDirection()
	if NewWritingDirectionMode(style) == propagated {
		return style
	}
	layoutStyle := style.Clone()
	layoutStyle.Set("writing-mode", cmp.Or(view.style.WritingMode, "horizontal-tb"))
	layoutStyle.Set("direction", cmp.Or(view.style.Direction, "ltr"))
	return layoutStyle
}

// rootRelativeOffset is the shift of a position:relative root: the
// LayoutView applies it when it adds the root against the initial
// containing block, as any parent does (BoxFragmentBuilder::AddChild,
// box_fragment_builder.cc:255-267 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). space is the root's
// constraint space.
func rootRelativeOffset(result *LayoutResult, space ConstraintSpace) PhysicalOffset {
	wdm := space.WritingDirection
	return NewConverter(wdm, PhysicalSize{}).ToPhysicalOffset(
		ComputeRelativeOffsetForBoxFragment(result.Fragment, wdm, geomLogicalToOld(space.PercentageResolutionSize)), PhysicalSize{})
}

// layoutViewContentRect is the content box of ctx's LayoutView in the
// viewport (LayoutView.OverflowClipRect), or the whole viewport when no
// view was built (an algorithm run without layoutRootInView).
func (ctx *LayoutContext) layoutViewContentRect() PhysicalRect {
	if ctx.LayoutView == nil {
		return PhysicalRect{Size: PhysicalSize{Width: ctx.ViewportWidth, Height: ctx.ViewportHeight}}
	}
	return ctx.LayoutView.OverflowClipRect()
}

// rootIsOutOfFlow reports whether the root is `position:absolute` /
// `position:fixed`: the view lays it out as an out-of-flow child against the
// ICB rather than as its in-flow block child.
func rootIsOutOfFlow(rootStyle *css.Style) bool {
	if rootStyle == nil {
		return false
	}
	return rootStyle.HasOutOfFlowPosition()
}

// rootIsFloating reports whether the view handles the root as a float:
// LayoutBox::ShouldBeHandledAsFloating (layout_box.cc:938-943 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) — floating and not out of flow.
func rootIsFloating(rootStyle *css.Style) bool {
	return rootStyle != nil && rootStyle.IsFloating() && !rootIsOutOfFlow(rootStyle)
}

// buildRootConstraintSpace builds the constraint space for the document root
// element given the size the view offers it: vpWidth x vpHeight is the
// view's content box, the viewport less the view's scrollbars and
// scrollbar gutters (layoutRootInView), and so is the initial containing
// block below.
//
// An in-flow root is laid out as the LayoutView's block layout lays out its
// single block child: the view is fixed at the initial containing block size
// (LayoutView::LayoutRoot, layout_view.cc:848-909 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the root's available and
// percentage-resolution sizes are the ICB, its auto inline-size stretches to
// the ICB less its margins (or, for a floating root, shrinks to fit, as
// CreateConstraintSpaceForFloat leaves the fit-content default:
// floats_utils.cc:64-104), and its auto block-size is its content's — the
// root establishes a new formatting context (LayoutBlockFlow::
// CreatesNewFormattingContext's IsDocumentElement, layout_block_flow_hot.cc:
// 18-21), so nothing collapses through it. louis14 children take a
// margin-free available inline-size (BlockLayoutAlgorithm's child space), so
// the root's non-auto inline margins are taken off here. rootOffsetInView
// places it.
//
// For positioned roots the viewport IS the containing block (ICB), and the
// root runs through the same IMCB sizing logic used by OutOfFlowLayoutPart:
// when both insets on an axis are specified and the root's size is auto, the
// constraint space is fixed-size on that axis to stretch the root to the
// inset-modified CB (viewport − start − end). This mirrors Blink, where
// LayoutView hands `<html>` to OutOfFlowLayoutPart and the generic OOF
// resolver handles IMCB stretch-fit uniformly.
func buildRootConstraintSpace(
	rootStyle *css.Style,
	rootWDM WritingDirectionMode,
	vpWidth, vpHeight float64,
) ConstraintSpace {
	var rootInlineSize, rootBlockSize float64
	if rootWDM.IsHorizontal() {
		rootInlineSize = vpWidth
		rootBlockSize = vpHeight
	} else {
		rootInlineSize = vpHeight
		rootBlockSize = vpWidth
	}

	if !rootIsOutOfFlow(rootStyle) {
		margins := ResolveMargins(rootStyle, rootWDM, rootInlineSize)
		// A floating root is the view's float: its space keeps the
		// builder's fit-content inline auto behavior, so an auto
		// inline-size shrinks to fit (CreateConstraintSpaceForFloat,
		// floats_utils.cc:64-104 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		inlineAuto := AutoSizeBehaviorStretchImplicit
		if rootIsFloating(rootStyle) {
			inlineAuto = AutoSizeBehaviorFitContent
		}
		return NewConstraintSpaceBuilder(rootWDM, rootWDM, true).
			SetInlineAutoBehavior(inlineAuto).
			SetIsRootElement(true).
			SetAvailableSize(LogicalSize{
				InlineSize: max(0, rootInlineSize-margins.InlineSum()),
				BlockSize:  rootBlockSize,
			}).
			SetPercentageResolutionSize(LogicalSize{
				InlineSize: rootInlineSize,
				BlockSize:  rootBlockSize,
			}).
			SetPercentageResolutionInlineSize(rootInlineSize).
			Build()
	}

	cbLogical := LogicalSize{InlineSize: rootInlineSize, BlockSize: rootBlockSize}

	imcb, useFixedInline, useFixedBlock, availInline, availBlock :=
		computePositionedRootIMCB(rootStyle, rootWDM, cbLogical, vpWidth, vpHeight)
	_ = imcb // imcb is consumed by resolvePositionedRootOffset via the same inputs

	csb := NewConstraintSpaceBuilder(rootWDM, rootWDM, true).
		SetIsRootElement(true).
		SetAvailableSize(LogicalSize{InlineSize: availInline, BlockSize: availBlock}).
		SetPercentageResolutionSize(cbLogical).
		SetPercentageResolutionInlineSize(cbLogical.InlineSize)
	if useFixedInline {
		csb.SetIsFixedInlineSize(true)
	}
	if useFixedBlock {
		csb.SetIsFixedBlockSize(true)
	}
	return csb.Build()
}

// rootOffsetInView returns the logical offset of an in-flow root's border
// box within the LayoutView (the ICB, icb in the root's writing mode), given
// the root's laid-out border-box inline-size.
//
// A non-floating root is the view's single new-formatting-context child:
// its block-start margin, and its inline-start margin with `auto` inline
// margins resolved against the ICB (LayoutNewFormattingContext →
// ResolveInlineAutoMargins, block_layout_algorithm.cc:2063, :2209-2213,
// length_utils.cc:1551-1570 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The view has no border or padding, and the root is its first child, so no
// margin collapses into the view.
//
// A floating root (rootIsFloating) is the view's float, placed as
// PositionFloat places it in an opportunity with no exclusions
// (floatBorderBoxInlineOffset): margin box at the line-left edge, or ending
// at the line-right edge, with auto margins zero. The view's direction is
// the root's, which LayoutView propagates from the document element.
func rootOffsetInView(rootStyle *css.Style, rootWDM WritingDirectionMode, icb LogicalSize, borderBoxInlineSize float64) LogicalOffset {
	margins := ResolveMargins(rootStyle, rootWDM, icb.InlineSize)
	if !rootIsFloating(rootStyle) {
		margins = resolveInlineAutoMargins(rootStyle, rootWDM, icb.InlineSize, borderBoxInlineSize, margins)
		return LogicalOffset{InlineOffset: margins.InlineStart, BlockOffset: margins.BlockStart}
	}
	// The view holds nothing else, so no exclusion narrows the opportunity.
	side := PhysicalFloatToExclusionSide(rootStyle.Floating(rootWDM.Direction()), rootWDM)
	return LogicalOffset{
		InlineOffset: floatBorderBoxInlineOffset(side, icb.InlineSize, 0, 0, margins, borderBoxInlineSize),
		BlockOffset:  margins.BlockStart,
	}
}

// placeRootInView returns the physical offset of the root's border box in
// the view's vpWidth x vpHeight content box after layout produced fragment: by the
// IMCB math for a positioned root (resolvePositionedRootOffset), otherwise
// at rootOffsetInView converted against the ICB — so a vertical-rl root
// sits at the ICB's right (block-start) edge.
func placeRootInView(rootStyle *css.Style, rootWDM WritingDirectionMode, vpWidth, vpHeight float64, fragment *PhysicalFragment) PhysicalOffset {
	if rootIsOutOfFlow(rootStyle) {
		x, y := resolvePositionedRootOffset(rootStyle, rootWDM, vpWidth, vpHeight, fragment)
		return PhysicalOffset{X: x, Y: y}
	}
	icbPhys := PhysicalSize{Width: vpWidth, Height: vpHeight}
	offset := rootOffsetInView(rootStyle, rootWDM, ToLogicalSize(icbPhys, rootWDM.WM),
		NewLogicalFragment(rootWDM, fragment).InlineSize())
	return NewConverter(rootWDM, icbPhys).ToPhysicalOffset(offset, geomSizeToOld(fragment.Size))
}

// computePositionedRootIMCB runs the IMCB sizing step for a positioned root
// against the viewport (ICB). Returns the IMCB, whether each axis is
// pre-sized to IMCB (fixed available-size), and the resulting logical
// available size.
//
// Shared between buildRootConstraintSpace (pre-layout) and
// resolvePositionedRootOffset (post-layout), so both paths see the same IMCB.
func computePositionedRootIMCB(
	rootStyle *css.Style,
	rootWDM WritingDirectionMode,
	cbLogical LogicalSize,
	vpWidth, vpHeight float64,
) (imcb InsetModifiedContainingBlock, useFixedInline, useFixedBlock bool, availInline, availBlock float64) {
	cbPhys := PhysicalSize{Width: vpWidth, Height: vpHeight}
	wdm := rootWDM

	// Physical insets resolved against the viewport, converted to logical.
	physOffset := rootStyle.GetPositionOffsetResolved(cbPhys.Width, cbPhys.Height)
	insets := PhysicalInsetsToLogical(physOffset, wdm)
	oofInsets := insets.AsOofInsets()

	// Root's margins (percentages resolve against CB inline-size) and auto flags.
	rootMargins := ResolveMargins(rootStyle, wdm, cbLogical.InlineSize)
	rawMargin := rootStyle.GetMargin()
	autoInlineStart, autoInlineEnd, autoBlockStart, autoBlockEnd :=
		PhysicalAutoMarginsToLogical(rawMargin, wdm)

	// Root's border + padding. Root is its own child → parallel WDM. The
	// root reserves no scrollbar-gutter of its own: it is the
	// viewport-defining element, or its overflow is visible
	// (hasScrollbarGutters).
	rootGeom := ComputeFragmentGeometry(rootStyle, wdm)
	rootGeom.Scrollbar = ToLogicalEdges(computeScrollbarsInternal(nil, rootStyle, wdm, ExcludeScrollbarGutter), wdm)
	rootBPInline := rootGeom.InlineBorderPadding()
	rootBPBlock := rootGeom.BlockBorderPadding()

	// Static position is (0, 0) with BiasStart — the root has no normal-flow
	// placement in its CB. CB's padding is zero (viewport has no padding).
	imcb = ComputeInsetModifiedContainingBlock(isTableDisplay(rootStyle.GetDisplay()),
		cbLogical,
		ComputeAlignment(rootStyle),
		oofInsets,
		0, 0,
		BiasStart, BiasStart,
		false, // align-self direction defaults to block
		wdm, wdm,
	)

	// An auto size fits within the IMCB (ComputeOofInlineDimensions /
	// ComputeOofBlockDimensions, absolute_utils.cc:619-705, :755-874 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	availInline = imcb.InlineSize()
	availBlock = imcb.BlockSize()

	stretchable := !isNonStretchableDisplay(rootStyle)

	if stretchable && insets.HasInlineStart && insets.HasInlineEnd &&
		isAutoSizeInDirection(rootStyle, wdm, true) {
		mStart := rootMargins.InlineStart
		mEnd := rootMargins.InlineEnd
		if autoInlineStart {
			mStart = 0
		}
		if autoInlineEnd {
			mEnd = 0
		}
		contentInline := imcb.InlineSize() - mStart - mEnd - rootBPInline
		if contentInline < 0 {
			contentInline = 0
		}
		availInline = contentInline + rootBPInline
		useFixedInline = true
	}

	if stretchable && insets.HasBlockStart && insets.HasBlockEnd &&
		isAutoSizeInDirection(rootStyle, wdm, false) {
		mStart := rootMargins.BlockStart
		mEnd := rootMargins.BlockEnd
		if autoBlockStart {
			mStart = 0
		}
		if autoBlockEnd {
			mEnd = 0
		}
		contentBlock := imcb.BlockSize() - mStart - mEnd - rootBPBlock
		if contentBlock < 0 {
			contentBlock = 0
		}
		availBlock = contentBlock + rootBPBlock
		useFixedBlock = true
	}

	return
}

// resolvePositionedRootOffset returns the physical (x, y) position of a
// positioned root's border-box within the viewport, after layout has produced
// `fragment`. Uses the same IMCB the constraint-space builder used, then
// applies ComputeMargins (auto-margin centering / absorption) and
// ComputeInsets (bias / default-overflow resolution) to get the logical
// inset-start + margin-start, converted to physical via a viewport-sized
// WritingModeConverter.
func resolvePositionedRootOffset(
	rootStyle *css.Style,
	rootWDM WritingDirectionMode,
	vpWidth, vpHeight float64,
	fragment *PhysicalFragment,
) (float64, float64) {
	cbLogical := LogicalSize{
		InlineSize: vpWidth,
		BlockSize:  vpHeight,
	}
	if !rootWDM.IsHorizontal() {
		cbLogical = LogicalSize{InlineSize: vpHeight, BlockSize: vpWidth}
	}

	imcb, _, _, _, _ := computePositionedRootIMCB(rootStyle, rootWDM, cbLogical, vpWidth, vpHeight)

	wdm := rootWDM
	rawMargin := rootStyle.GetMargin()
	rootMargins := ResolveMargins(rootStyle, wdm, cbLogical.InlineSize)
	autoInlineStart, autoInlineEnd, autoBlockStart, autoBlockEnd :=
		PhysicalAutoMarginsToLogical(rawMargin, wdm)

	rootLogical := NewLogicalFragment(wdm, fragment)
	usedInline := rootLogical.InlineSize()
	usedBlock := rootLogical.BlockSize()

	// Inline axis: start-dominance picks direction-start in LTR, end in RTL.
	isStartDominantInline := !wdm.IsRTL()
	marginStartI, marginEndI, appliedAutoI := ComputeMargins(
		imcb.InlineSize(),
		rootMargins.InlineStart, rootMargins.InlineEnd,
		autoInlineStart, autoInlineEnd,
		usedInline, imcb.HasAutoInlineInset,
		isStartDominantInline,
	)
	insetStartI, _ := ComputeInsets(
		cbLogical.InlineSize,
		imcb.InlineStart, imcb.InlineEnd,
		imcb.InlineInsetBias,
		imcb.InlineHasDefaultAlignmentOverflow,
		imcb.InlineDefaultInsetBias, imcb.HasInlineDefaultInsetBias,
		imcb.InlineSafeInsetBias, imcb.HasInlineSafeInsetBias,
		marginStartI, marginEndI, usedInline, appliedAutoI,
	)

	marginStartB, marginEndB, appliedAutoB := ComputeMargins(
		imcb.BlockSize(),
		rootMargins.BlockStart, rootMargins.BlockEnd,
		autoBlockStart, autoBlockEnd,
		usedBlock, imcb.HasAutoBlockInset,
		true, // block axis is always start-dominant
	)
	insetStartB, _ := ComputeInsets(
		cbLogical.BlockSize,
		imcb.BlockStart, imcb.BlockEnd,
		imcb.BlockInsetBias,
		imcb.BlockHasDefaultAlignmentOverflow,
		imcb.BlockDefaultInsetBias, imcb.HasBlockDefaultInsetBias,
		imcb.BlockSafeInsetBias, imcb.HasBlockSafeInsetBias,
		marginStartB, marginEndB, usedBlock, appliedAutoB,
	)

	conv := NewConverter(wdm, PhysicalSize{Width: vpWidth, Height: vpHeight})
	phys := conv.ToPhysicalOffset(LogicalOffset{
		InlineOffset: insetStartI + marginStartI,
		BlockOffset:  insetStartB + marginStartB,
	}, geomSizeToOld(fragment.Size))
	return phys.X, phys.Y
}

// layoutViewScrollableOverflow returns the LayoutView's scrollable
// overflow (LayoutView::DocumentRect, layout/layout_view.cc:801-804 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the view's padding rect
// (LayoutView.OverflowClipRect) united with the overflow its root fragment
// propagates and with the view's inflow bounds — both clamped to the
// view's scroll origin, as for any scroll container, which the view's own
// writing direction sets (LayoutView.WritingDirection). The view itself is
// a scroll container with no border or padding. The root, laid out in
// rootWDM, sits at rootOffset, plus rootRelative when relatively
// positioned.
//
// The inflow bounds are the margin box of the view's in-flow child, the
// root, at its offset without relative positioning: a scroll container's
// in-flow children extend its scrollable overflow by their margins
// (BoxFragmentBuilder::AddChild, box_fragment_builder.cc:283-369, and
// ScrollableOverflowCalculator::Result, scrollable_overflow_calculator.cc:
// 103-120, both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A negative
// margin on the side the view scrolls towards shrinks the bounds by at most
// the root's size; one on the other side counts as zero (:319-346).
// louis14 ports inflow bounds for the view only: every other scroll
// container's overflow still ends at its children's border boxes
// (ScrollableOverflowCalculator's type doc).
//
// The view's fixed-position children are not in it (Blink's is_view_):
// louis14 keeps them in the root fragment, whose own scrollable overflow
// leaves them out (updateScrollableOverflow).
//
// louis14 stand-in: viewport is the viewport-defining element, which
// louis14 still lays out as a scroll container (Blink's is not one: its
// overflow is the viewport's, LayoutObject::IsScrollContainer). Its
// contents' overflow therefore stops at its own border box instead of
// propagating to the view, so it is added here from the element's own
// fragment — the root's, or the body's among the root's children — when
// the view judges its auto scrollbars (layoutRootInView); nil leaves it
// out.
func layoutViewScrollableOverflow(layoutView *LayoutView, root *PhysicalFragment, rootOffset, rootRelative PhysicalOffset, rootWDM WritingDirectionMode, viewport *LayoutInputNode) geometry.PhysicalRect {
	viewContent := layoutView.OverflowClipRect()
	viewWDM := layoutView.WritingDirection()
	view := geometry.PhysicalRect{
		Offset: geometry.PhysicalOffsetFromF64Round(viewContent.Offset.X, viewContent.Offset.Y),
		Size:   geometry.PhysicalSizeFromF64Round(viewContent.Size.Width, viewContent.Size.Height),
	}
	c := ScrollableOverflowCalculator{
		writingDirection:   viewWDM,
		isScrollContainer:  true,
		hasLeftOverflow:    hasLeftOverflow(viewWDM),
		hasTopOverflow:     hasTopOverflow(viewWDM),
		paddingRect:        view,
		scrollableOverflow: view,
	}
	offset := geometry.PhysicalOffsetFromF64Round(rootOffset.X+rootRelative.X, rootOffset.Y+rootRelative.Y)
	c.AddChild(root, offset)
	if frag, fragOffset, ok := viewportDefiningFragment(root, viewport); ok && isScrollContainerBox(frag.Style, frag.Node) {
		contents := frag.ScrollableOverflow()
		contents.Offset = contents.Offset.Add(offset).Add(fragOffset)
		c.addOverflow(contents, false)
	}
	if !rootIsOutOfFlow(root.Style) {
		inlineSize := ToLogicalSize(viewContent.Size, rootWDM.WM).InlineSize
		margins := ToPhysicalEdges(ResolveMargins(root.Style, rootWDM, inlineSize), rootWDM)
		width, height := root.Size.WidthF64(), root.Size.HeightF64()
		if c.hasLeftOverflow {
			margins.Left, margins.Right = max(margins.Left, -width), max(margins.Right, 0)
		} else {
			margins.Left, margins.Right = max(margins.Left, 0), max(margins.Right, -width)
		}
		if c.hasTopOverflow {
			margins.Top, margins.Bottom = max(margins.Top, -height), max(margins.Bottom, 0)
		} else {
			margins.Top, margins.Bottom = max(margins.Top, 0), max(margins.Bottom, -height)
		}
		inflowBounds := geometry.PhysicalRect{
			Offset: geometry.PhysicalOffsetFromF64Round(rootOffset.X-margins.Left, rootOffset.Y-margins.Top),
			Size:   geometry.PhysicalSizeFromF64Round(width+margins.Left+margins.Right, height+margins.Top+margins.Bottom),
		}
		c.scrollableOverflow = c.scrollableOverflow.UniteEvenIfEmpty(c.adjustOverflowForScrollOrigin(inflowBounds))
	}
	return c.Result()
}

// viewportDefiningFragment finds the fragment of the viewport-defining
// element viewport in the document element's fragment root, with its
// offset in root: root itself, or the body among root's children.
func viewportDefiningFragment(root *PhysicalFragment, viewport *LayoutInputNode) (*PhysicalFragment, geometry.PhysicalOffset, bool) {
	if viewport == nil {
		return nil, geometry.PhysicalOffset{}, false
	}
	if root.LayoutNode == viewport {
		return root, geometry.PhysicalOffset{}, true
	}
	for _, child := range root.Children {
		if child.Fragment != nil && child.Fragment.LayoutNode == viewport {
			return child.Fragment, child.Offset, true
		}
	}
	return nil, geometry.PhysicalOffset{}, false
}
