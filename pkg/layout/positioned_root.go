package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// layoutRootInView lays out the document root node in ctx's viewport and
// places its border box in the view. The LayoutView is the root's parent
// box: the root is laid out in (buildRootConstraintSpace), and placed
// against (placeRootInView), the view's content box — the viewport less
// the scrollbar gutters the view reserves (LayoutViewScrollbars), which
// are recorded on ctx (layoutViewContentRect) for the boxes the view
// contains (NewOutOfFlowLayoutPart). The returned offset is from the
// viewport's origin. isOutermostMainFrame is false for a nested (iframe /
// object) document. Shared by the top-level and nested-document layouts.
func layoutRootInView(ctx *LayoutContext, root *LayoutInputNode, isOutermostMainFrame bool) (*LayoutResult, ConstraintSpace, PhysicalOffset) {
	rootStyle := root.Style()
	rootWDM := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	if rootStyle != nil {
		rootWDM = NewWritingDirectionMode(rootStyle)
	}
	ctx.LayoutViewScrollbars = LayoutViewScrollbars(root, isOutermostMainFrame)
	content := ctx.layoutViewContentRect()
	space := buildRootConstraintSpace(rootStyle, rootWDM, content.Size.Width, content.Size.Height)
	result := layoutElement(ctx, root, space)
	if result == nil || result.Fragment == nil {
		return result, space, PhysicalOffset{}
	}
	offset := placeRootInView(rootStyle, rootWDM, content.Size.Width, content.Size.Height, result.Fragment)
	return result, space, PhysicalOffset{X: content.Offset.X + offset.X, Y: content.Offset.Y + offset.Y}
}

// LayoutViewScrollbars returns the scrollbars and scrollbar gutters
// reserved by the LayoutView of the document whose document element is
// root; layout and the view's painter both read it. isOutermostMainFrame is
// false for a nested (iframe / object) document. They are those of a box
// whose style is the viewport's, as StyleResolver::PropagateStyleToViewport
// fills it (core/css/resolver/style_resolver.cc:3521-3651 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) — scrollbar-gutter and
// scrollbar-width from the document element (:3648-3651), the overflow of
// the viewport-defining element, never visible (:3521-3611), and the
// root's writing mode — computed as for any box
// (LayoutBox::ComputeScrollbarsInternal, core/layout/layout_box.cc:
// 1577-1630, same SHA):
//
//   - An `overflow: scroll` axis has an always-on scrollbar
//     (layoutViewAlwaysOnScrollbars).
//   - The view is not the viewport-defining element, so a stable gutter is
//     always reserved (HasScrollbarGutters, :1551-1575): for the vertical
//     scrollbar in a horizontal writing mode, the horizontal one in a
//     vertical writing mode.
//
// The vertical scrollbar is on the right for the outermost main frame
// whatever the root's direction, and follows the body's direction in a
// nested frame (LayoutView::ShouldPlaceBlockDirectionScrollbarOnLogicalLeft,
// core/layout/layout_view.cc:299-316, same SHA; louis14 has no
// PlaceRTLScrollbarsOnLeftSideInMainFrame setting).
//
// Not ported: the viewport's `auto` scrollbars, which depend on whether
// the document overflows the viewport, and painting the viewport's
// scrollbars — the reserved strips show the canvas.
func LayoutViewScrollbars(root *LayoutInputNode, isOutermostMainFrame bool) PhysicalEdges {
	rootStyle := root.Style()
	if rootStyle == nil {
		return PhysicalEdges{}
	}
	horizontalOn, verticalOn := layoutViewAlwaysOnScrollbars(root)
	if rootStyle.IsScrollbarGutterAuto() && !horizontalOn && !verticalOn {
		return PhysicalEdges{}
	}
	viewStyle := css.NewStyle()
	overflowKeyword := func(alwaysOn bool) string {
		if alwaysOn {
			return "scroll"
		}
		return "auto"
	}
	viewStyle.Set("overflow-x", overflowKeyword(horizontalOn))
	viewStyle.Set("overflow-y", overflowKeyword(verticalOn))
	for _, property := range []string{"scrollbar-gutter", "scrollbar-width"} {
		if v, ok := rootStyle.Get(property); ok {
			viewStyle.Set(property, v)
		}
	}
	// The direction only chooses the vertical scrollbar's side
	// (placeVerticalScrollbarOnLeft).
	viewWDM := WritingDirectionMode{WM: NewWritingDirectionMode(rootStyle).WM, Dir: DirectionLTR}
	if !isOutermostMainFrame {
		if body := root.FirstBodyElement(); body != nil && body.Style() != nil {
			viewWDM.Dir = NewWritingDirectionMode(body.Style()).Dir
		}
	}
	return computeScrollbarsInternal(nil, viewStyle, viewWDM, IncludeScrollbarGutter)
}

// layoutViewAlwaysOnScrollbars reports which of the view's scrollbars are
// always on: those of the axes where the viewport-defining element's
// overflow is scroll. Mirrors the kAlwaysOn half of LayoutView::
// CalculateScrollbarModes (core/layout/layout_view.cc:650-780 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; overflow read from
// Document::ViewportDefiningElement at :724-757, kAlwaysOn at :774-777).
// Not ported: the frame owner's scrolling="no" (:702-707), a frameset
// body (:710-715; louis14's parser does not make the frameset the body)
// and LocalFrameView::CanHaveScrollbars (:717-722).
func layoutViewAlwaysOnScrollbars(root *LayoutInputNode) (horizontal, vertical bool) {
	viewport := root.ViewportDefiningElement()
	if viewport == nil || viewport.Style() == nil {
		return false, false
	}
	style := viewport.Style()
	return style.GetOverflowX() == css.OverflowScroll, style.GetOverflowY() == css.OverflowScroll
}

// layoutViewContentRect is the LayoutView's content box in the viewport:
// the viewport less the view's scrollbar gutters. The view has no border
// or padding, so it is its padding box too — what the root element is laid
// out in and the containing block of the absolutely and fixed positioned
// boxes the view contains (OutOfFlowLayoutPart's constructor shrinks both
// by the view's border_scrollbar, out_of_flow_layout_part.cc:566-576,
// :598-611 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The initial
// containing block the orthogonal-flow fallback reads stays the whole
// viewport (LayoutView::InitialContainingBlockSize, layout_view.cc:380-383).
func (ctx *LayoutContext) layoutViewContentRect() PhysicalRect {
	sb := ctx.LayoutViewScrollbars
	return PhysicalRect{
		Offset: PhysicalOffset{X: sb.Left, Y: sb.Top},
		Size: PhysicalSize{
			Width:  max(0, ctx.ViewportWidth-sb.Left-sb.Right),
			Height: max(0, ctx.ViewportHeight-sb.Top-sb.Bottom),
		},
	}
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
// view's content box, the viewport less the view's scrollbar gutters
// (layoutRootInView), and so is the initial containing block below.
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
// viewContent (layoutViewContentRect) united with the overflow its root
// fragment, placed at rootOffset, propagates — clamped to the view's
// scroll origin, as for any scroll container, with the view in the root's
// writing direction rootWDM (StyleResolver::PropagateStyleToViewport). The
// view itself is a scroll container with no border or padding.
//
// Not ported: is_view_ — Blink's view leaves its fixed-position children
// out (scrollable_overflow_calculator.cc @ a9f50e522efa); louis14's lie
// inside the root fragment and count through it.
func layoutViewScrollableOverflow(root *PhysicalFragment, rootOffset PhysicalOffset, rootWDM WritingDirectionMode, viewContent PhysicalRect) geometry.PhysicalRect {
	view := geometry.PhysicalRect{
		Offset: geometry.PhysicalOffsetFromF64Round(viewContent.Offset.X, viewContent.Offset.Y),
		Size:   geometry.PhysicalSizeFromF64Round(viewContent.Size.Width, viewContent.Size.Height),
	}
	c := ScrollableOverflowCalculator{
		writingDirection:   rootWDM,
		isScrollContainer:  true,
		hasLeftOverflow:    hasLeftOverflow(rootWDM),
		hasTopOverflow:     hasTopOverflow(rootWDM),
		paddingRect:        view,
		scrollableOverflow: view,
	}
	c.AddChild(root, geometry.PhysicalOffsetFromF64Round(rootOffset.X, rootOffset.Y))
	return c.Result()
}
