package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
	"math"
	"slices"
	"strings"
)

// ComputeMinMaxSizes computes the intrinsic min-content and max-content
// inline sizes for a layout node. Returns content-box values (excludes the
// node's own border+padding). Callers convert to border-box when needed.
//
// Mirrors Blink's ComputeMinMaxSizes (layout_box.h).
func ComputeMinMaxSizes(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace) MinMaxSizes {
	return computeMinMaxSizesImpl(ctx, node, space, minMaxSizesInput{})
}

// minMaxSizesInput is what a box's parent tells the measurement of the box
// about the formatting context they share.
type minMaxSizesInput struct {
	// The max-content inline sizes of the floats beside an anonymous block,
	// which its parent has met before it. Mirrors
	// MinMaxSizesInput::float_left_inline_size and float_right_inline_size
	// (core/layout/layout_input_node.h:33-55 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	floatLeftInlineSize, floatRightInlineSize float64

	// isInColumnBfc means the box's content lives in a multicol container's
	// column formatting context, so valid column-span:all children are NOT
	// column content and must be excluded from the measurement. Blink threads
	// this bit as ConstraintSpace::IsInColumnBfc(), set by
	// CreateConstraintSpaceForMinMax (column_layout_algorithm.cc:1896-1904 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and inherited by non-new-FC
	// descendant spaces. Louis14's ConstraintSpace has no such field (out of
	// scope for LOU-364), so it is threaded here, with the same propagation
	// rules.
	isInColumnBfc bool
}

// computeMinMaxSizesImpl is ComputeMinMaxSizes with an input.
func computeMinMaxSizesImpl(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace, input minMaxSizesInput) MinMaxSizes {
	style := node.Style()
	if style == nil {
		return MinMaxSizes{}
	}
	geom := NodeFragmentGeometry(node, style, space.WritingDirection)
	measured, contentSizes := lazyContentSizes(ctx, node, space, geom, input)
	return computeMinMaxSizesOfGeometry(ctx, node, space, geom, measured, contentSizes, false)
}

// computeMinMaxSizesOfGeometry is computeMinMaxSizesImpl over the border,
// padding and scrollbar geom its caller adds back to the content-box sizes.
// measured and contentSizes are the box's sizes from lazyContentSizes.
// appliedAspectRatio tells that the caller has replaced contentSizes with
// those the box's preferred aspect ratio transfers from a stretched
// block-size; a transfer from the box's own block-size is found here.
func computeMinMaxSizesOfGeometry(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace, geom FragmentGeometry, measured, contentSizes func() MinMaxSizes, appliedAspectRatio bool) MinMaxSizes {
	style := node.Style()
	wdm := space.WritingDirection

	// A replaced box contributes its replaced size, which accounts for its
	// lengths, aspect ratio and size containment itself
	// (ComputeMinAndMaxContentContribution, length_utils.cc:468-469 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :470-471 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). A form control, which
	// Blink does not lay out as LayoutReplaced, takes the other boxes' path
	// under a percentage inline-size: its content sizes answer for that
	// (contentMinimumInlineSize).
	if node.IsReplaced() {
		// A textarea's sizes here hold its scrollbar, which the caller adds
		// again with geom. Take it out of the contribution; under a
		// percentage inline-size, out of the content sizes, so that the min
		// and max lengths, which already resolve without it, lose nothing
		// (CalculateMinMaxSizesIgnoringChildren, length_utils.cc:1917-1924 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :1923-1930 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		withoutScrollbar := func(sizes MinMaxSizes) MinMaxSizes {
			if node.DOMNode.HasHTMLTagName("textarea") {
				scrollbar := geom.Scrollbar.InlineSum()
				sizes.MinContent = max(0, sizes.MinContent-scrollbar)
				sizes.MaxContent = max(0, sizes.MaxContent-scrollbar)
			}
			return sizes
		}
		if compressesAsReplaced(node.DOMNode) || !hasPercentLogicalWidth(style, wdm) {
			return withoutScrollbar(ComputeMinAndMaxContentContributionForReplaced(ctx, node, space))
		}
		withScrollbar := contentSizes
		contentSizes = func() MinMaxSizes { return withoutScrollbar(withScrollbar()) }
	}

	// A percentage min or max inline-size does not resolve: a child's
	// contribution has no percentage resolution inline-size
	// (MinMaxConstraintSpaceBuilder::SetPercentageResolutionBlockSize,
	// constraint_space_builder.h:743-745 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :764-766, used at
	// block_layout_algorithm.cc:443-447, @
	// feb46ee808abee961e9321277b70b55697d3f8ad). Nor does a `stretch` one, as
	// the available inline-size is indefinite too (the DCHECK of
	// ComputeMinAndMaxContentContributionInternal, length_utils.cc:397 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	space.PercentageResolutionSize.InlineSize = layoutunit.IndefiniteSize
	space.AvailableSize.InlineSize = layoutunit.IndefiniteSize

	// A resolvable main length is the contribution, clamped by the min and
	// max lengths; content sizes are measured only when a min or max length
	// needs them (ComputeMinAndMaxContentContributionInternal,
	// length_utils.cc:396-455 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// A percentage main length does not resolve: CSS Sizing 3 §5.1 treats
	// it as auto for intrinsic sizing.
	if !hasPercentLogicalWidth(style, wdm) {
		if explicitInlineLU, ok := ResolveInlineSize(style, wdm, space, geom); ok {
			explicitInline := explicitInlineLU.Float64()
			result := MinMaxSizes{MinContent: explicitInline, MaxContent: explicitInline}
			applyMinMaxInlineSizes(ctx, node, wdm, space, geom, &result, contentSizes)
			return result
		}
	}

	// Compute intrinsic sizes based on children (content-box).
	result := contentSizes()

	// The content sizes the min and max lengths resolve intrinsic keywords
	// against (min_max_sizes_func(kContent)).
	content := result

	applyMinMaxInlineSizes(ctx, node, wdm, space, geom, &result, func() MinMaxSizes { return content })

	// A box whose inline-size its preferred aspect ratio transfers
	// contributes no less than the automatic minimum that gives the box
	// (ComputeMinAndMaxContentContributionInternal, length_utils.cc:428-433 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :430-435 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	if !appliedAspectRatio && !node.IsReplaced() && isUsableAspectRatio(style.GetAspectRatio()) {
		_, appliedAspectRatio = resolveRatioBlockSize(style, wdm, space, geom)
	}
	if appliedAspectRatio && mayHaveAutomaticMinInlineSize(style, wdm) {
		result.Encompass(ratioAutomaticMinInlineSize(ctx, node, wdm, space, geom, measured, contentSizes))
	}
	return result
}

// lazyContentSizes returns two sizes of a box over space, each computed at
// most once and only when called. measured is its measureNodeContentMinMax;
// keyword is the content sizes its min-content and max-content lengths resolve
// against (min_max_sizes_func(kContent)): a replaced box's natural ones, else
// the measured ones, or those its preferred aspect ratio transfers.
func lazyContentSizes(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace, geom FragmentGeometry, input minMaxSizesInput) (measured, keyword func() MinMaxSizes) {
	style := node.Style()
	wdm := space.WritingDirection
	measured = lazyOnce(func() MinMaxSizes {
		// Size containment is applied by the measurement itself.
		return measureNodeContentMinMax(node, ctx, style, wdm, space, input)
	})
	keyword = lazyOnce(func() MinMaxSizes {
		if node.IsReplaced() {
			return computeContentMinMaxSizes(ctx, node, space)
		}
		sizes := measured()
		transferAspectRatioSizes(style, wdm, space, geom, &sizes)
		return sizes
	})
	return measured, keyword
}

// transferAspectRatioSizes replaces or clamps a non-replaced box's content
// sizes with those its preferred aspect ratio transfers from its block-size,
// min-block-size and max-block-size. This mirrors Blink's
// BlockNode::ComputeMinMaxSizes (block_node.cc:1025-1042 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :1022-1039 @
// feb46ee808abee961e9321277b70b55697d3f8ad), which accounts for aspect-ratio
// before the min and max inline constraints apply.
func transferAspectRatioSizes(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry, sizes *MinMaxSizes) {
	if !isUsableAspectRatio(style.GetAspectRatio()) {
		return
	}
	if blockSize, ok := resolveRatioBlockSize(style, wdm, space, geom); ok {
		inline := transferBlockContentSize(style, wdm, geom, blockSize)
		*sizes = MinMaxSizes{MinContent: inline, MaxContent: inline}
	}
	clampToRatioTransferredLimits(style, wdm, space, geom, sizes)
}

// replacedContentSizes are the content-box min-content and max-content inline
// sizes of a replaced box in space, its inline lengths ignored
// (BlockNode::ComputeMinMaxSizes, block_node.cc:1023-1026 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :1020-1023 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A control under a percentage
// inline-size takes its min-content from contentMinimumInlineSize.
func replacedContentSizes(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace, geom FragmentGeometry) MinMaxSizes {
	size := ComputeReplacedSize(ctx, node, space, ReplacedSizeModeIgnoreInlineLengths)
	sizes := singleMinMaxSize(max(0, size.InlineSize-geom.InlineBorderPadding()))
	if minSize, ok := contentMinimumInlineSize(node, space.WritingDirection, geom); ok {
		sizes.MinContent = minSize
	}
	return sizes
}

// resolveRatioBlockSize is the content-box block-size a box's preferred
// aspect ratio transfers from: its own, or the one its parent fixed
// (BlockNode::ComputeMinMaxSizes over its IntrinsicFragmentGeometry,
// block_node.cc:1029-1043 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :1026-1040 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func resolveRatioBlockSize(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry) (float64, bool) {
	return explicitContentBlockSize(
		resolveInitialBorderBoxBlockSize(style, wdm, space, geom, logicalBlockSizeValue(style, wdm)),
		geom.BlockBorderPadding())
}

// transferBlockContentSize is the content-box inline-size a box's preferred
// aspect ratio transfers from a content-box block-size.
func transferBlockContentSize(style *css.Style, wdm WritingDirectionMode, geom FragmentGeometry, blockSize float64) float64 {
	return ratioContentSize(style, wdm, geom, style.GetAspectRatio(), true, blockSize+geom.BlockBorderPadding())
}

// clampToRatioTransferredLimits holds a non-replaced box's content-box inline
// sizes to the limits its preferred aspect ratio transfers from
// min-block-size and max-block-size, the minimum winning
// (ComputeMinMaxInlineSizesFromAspectRatio, length_utils.cc:736-757 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :739-758 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func clampToRatioTransferredLimits(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry, sizes *MinMaxSizes) {
	if !isUsableAspectRatio(style.GetAspectRatio()) {
		return
	}
	if maxBlock, ok := ResolveMaxBlockSize(style, wdm, space, geom); ok {
		sizes.Constrain(transferBlockContentSize(style, wdm, geom, maxBlock.Float64()))
	}
	if minBlock := ResolveMinBlockSize(style, wdm, space, geom).Float64(); minBlock > 0 {
		sizes.Encompass(transferBlockContentSize(style, wdm, geom, minBlock))
	}
}

// isUsableAspectRatio reports whether ar is set with both terms positive.
func isUsableAspectRatio(ar css.AspectRatio) bool {
	return ar.IsSet && ar.Width > 0 && ar.Height > 0
}

// ratioContentSize is the content-box size, in the axis toInline names, that
// the preferred aspect ratio ar (physical width / height) transfers from the
// border-box size of the other axis. The ratio is turned into wdm's logical
// axes (ComputedStyle::LogicalAspectRatio, computed_style.h:2618-2621 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :2629-2632 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and relates the border boxes
// where box-sizing applies to it (boxSizingForAspectRatio).
func ratioContentSize(style *css.Style, wdm WritingDirectionMode, geom FragmentGeometry, ar css.AspectRatio, toInline bool, otherBorderBox float64) float64 {
	bp := geom.BorderBoxPadding()
	ratio := logicalAspectRatio(ar.Width, ar.Height, wdm)
	borderBox := boxSizingForAspectRatio(style)
	if toInline {
		return InlineSizeFromAspectRatio(bp, ratio, borderBox, otherBorderBox) - bp.InlineSum()
	}
	return BlockSizeFromAspectRatio(bp, ratio, borderBox, otherBorderBox) - bp.BlockSum()
}

// hasAutoMinInlineSize reports whether the min inline-size is auto.
func hasAutoMinInlineSize(style *css.Style, wdm WritingDirectionMode) bool {
	return isAutoSizeValue(style, "min-"+logicalInlineSizeProperty(wdm))
}

// automaticMinContainedSize is the content-box content size that an automatic
// minimum takes, in the inline axis (forInline) or the block axis, of a box
// that container-type or content-visibility: hidden contains there: its
// contain-intrinsic length, else 0. contained is false for any other box, one
// with `contain` included, whose measured content size accounts for it.
//
// ComputedStyle::EffectiveContainment (computed_style.h:1674-1701 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) adds these to `contain` for
// every use of containment. louis14's css.Style.HasSizeContainment does not
// yet, and its block-size half (sizeContainedIntrinsicBlockSize) passes over
// a box with an aspect ratio. Once both are right, this function goes, and with
// it the containment in ResolveMinBlockSizeWithIntrinsic.
func automaticMinContainedSize(style *css.Style, wdm WritingDirectionMode, forInline bool) (size float64, contained bool) {
	visibility, _ := style.Get("content-visibility")
	containerType, _ := style.Get("container-type")
	contained = strings.EqualFold(strings.TrimSpace(visibility), "hidden") ||
		slices.Contains(strings.Fields(strings.ToLower(containerType)), "size") ||
		forInline && isContainerForSizeContainerQueries(style)
	if !contained {
		return 0, false
	}
	switch style.GetDisplay() {
	case css.DisplayTable, css.DisplayInlineTable, css.DisplayTableCell:
		// Not eligible, as in css.isEligibleForSizeContainment
		// (LayoutTable::IsEligibleForSizeContainment,
		// table/layout_table.h:208-211 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return 0, false
	}
	if forInline == wdm.IsHorizontal() {
		size, _ = style.ContainIntrinsicWidth()
	} else {
		size, _ = style.ContainIntrinsicHeight()
	}
	return truncateLength(size), true
}

// mayHaveAutomaticMinInlineSize reports whether style's min inline-size is
// auto and its overflow leaves the box the automatic minimum an aspect-ratio
// gives (css-sizing-4 #aspect-ratio-minimum): one that does not scroll along
// the inline axis (ComputeInlineSizeForFragmentInternal, length_utils.cc:
// 574-577), and for an out-of-flow box a visible one, so not clip either
// (ComputeOofInlineDimensions, absolute_utils.cc:679-694 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func mayHaveAutomaticMinInlineSize(style *css.Style, wdm WritingDirectionMode) bool {
	if !hasAutoMinInlineSize(style, wdm) {
		return false
	}
	if style.HasOutOfFlowPosition() {
		if wdm.IsVertical() {
			return style.GetOverflowY() == css.OverflowVisible
		}
		return style.GetOverflowX() == css.OverflowVisible
	}
	return !isOverflowValueScrollableAlong(style, wdm.IsHorizontal())
}

// mayHaveAutomaticMinBlockSize reports whether a box whose block-size comes
// from its aspect-ratio has an automatic minimum block-size
// (css-sizing-4 #aspect-ratio-minimum): its block-size is auto or names a
// content-based size, its min block-size is auto and it does not scroll along
// the block axis (ComputeBlockSizeForFragmentInternal, length_utils.cc:
// 845-864 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :847-866 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func mayHaveAutomaticMinBlockSize(style *css.Style, wdm WritingDirectionMode) bool {
	prop := logicalBlockSizeProperty(wdm)
	return (isAutoSizeValue(style, prop) || hasSizeKeyword(style, prop)) &&
		isAutoSizeValue(style, minBlockProperty(wdm)) &&
		!isOverflowValueScrollableAlong(style, !wdm.IsHorizontal())
}

// ratioAutomaticMinInlineSize is the content-box automatic minimum inline-size
// of a box with a preferred aspect ratio: its content's min-content, no more
// than its max inline-size (css-sizing-4 #aspect-ratio-minimum). measured and
// contentSizes are lazyContentSizes', and whether the box has the minimum at
// all is the caller's to decide.
func ratioAutomaticMinInlineSize(ctx *LayoutContext, node *LayoutInputNode, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry, measured, contentSizes func() MinMaxSizes) float64 {
	size, contained := automaticMinContainedSize(node.Style(), wdm, true)
	if !contained {
		size = measured().MinContent
	}
	floor := singleMinMaxSize(size)
	applyMinMaxInlineSizes(ctx, node, wdm, space, geom, &floor, contentSizes)
	return floor.MinContent
}

// flexItemContribution is the content-box min/max-content contribution of a
// flex item whose inline axis is the container's. stretchAvailable is the
// container's content cross size for an item that stretches to it (a
// single-line row container's), else Indefinite. Mirrors
// ComputeMinAndMaxContentContribution as
// FlexLayoutAlgorithm::ComputeMinMaxSizeOfRowContainer calls it
// (flex/flex_layout_algorithm.cc:2843-2844), over the space of
// BuildSpaceForIntrinsicInlineSize (:672-683), where such an item's auto
// block-size is stretch-explicit (@ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :2963-2966, :693-704 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// It also returns the item's keyword sizes over space, which the
// contribution's own steps share: lazyContentSizes, except for an item that
// takes its inline-size from a stretched block-size.
func flexItemContribution(ctx *LayoutContext, child *LayoutInputNode, space ConstraintSpace, geom FragmentGeometry, stretchAvailable float64) (MinMaxSizes, func() MinMaxSizes) {
	style := child.Style()
	wdm := space.WritingDirection
	measured, contentSizes := lazyContentSizes(ctx, child, space, geom, minMaxSizesInput{})

	stretched := stretchAvailable != Indefinite
	if child.IsReplaced() {
		replacedSpace := space
		if stretched {
			// ComputeReplacedSize takes the margins off the available size.
			replacedSpace.BlockAutoBehavior = AutoSizeBehaviorStretchExplicit
			replacedSpace.AvailableSize.BlockSize = layoutunit.FromFloat64Round(stretchAvailable)
		}
		return ComputeMinMaxSizes(ctx, child, replacedSpace), contentSizes
	}

	// A stretched ratio box's content sizes are the ones its stretched
	// block-size transfers, whatever its own inline-size
	// (BlockNode::ComputeMinMaxSizes, block_node.cc:1029-1043 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :1026-1040 @
	// feb46ee808abee961e9321277b70b55697d3f8ad), so a min-content,
	// max-content or fit-content min or max inline-size resolves to it.
	fromStretch := false
	if stretched && isUsableAspectRatio(style.GetAspectRatio()) {
		_, hasBlock := resolveRatioBlockSize(style, wdm, space, geom)
		fromStretch = !hasBlock
	}
	if fromStretch {
		// The item's own percentage min and max block-sizes resolve against
		// the container's cross size.
		own := space
		own.PercentageResolutionSize.BlockSize = layoutunit.FromFloat64Round(stretchAvailable)
		margins := ResolveMargins(style, wdm, 0)
		borderBoxBlock := clampDefiniteBorderBoxBlock(style, wdm, own, geom,
			max(geom.BlockBorderPadding(), stretchAvailable-margins.BlockSum()))
		transferred := singleMinMaxSize(ratioContentSize(style, wdm, geom, style.GetAspectRatio(), true, borderBoxBlock))
		contentSizes = func() MinMaxSizes { return transferred }
	}

	sizes := computeMinMaxSizesOfGeometry(ctx, child, space, geom, measured, contentSizes, fromStretch)
	// A min-content or max-content inline-size is that content size for
	// both contributions (ResolveInlineLengthInternal,
	// length_utils.cc:117-147 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	inlineVal, _ := style.Get(logicalInlineSizeProperty(wdm))
	switch strings.TrimSpace(inlineVal) {
	case "min-content":
		sizes.MaxContent = sizes.MinContent
	case "max-content":
		sizes.MinContent = sizes.MaxContent
	}
	return sizes, contentSizes
}

// fitContentMode is Blink's FitContentMode (length_utils.h:68-73 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): how a fit-content min or max
// length resolves when the available inline-size is indefinite.
type fitContentMode int

const (
	// fitContentModeNormal: min-content for the min length, max-content
	// for the max length.
	fitContentModeNormal fitContentMode = iota
	// fitContentModeMinContribution: min-content.
	fitContentModeMinContribution
	// fitContentModeMaxContribution: max-content.
	fitContentModeMaxContribution
)

// applyMinMaxInlineSizes clamps sizes, a box's min/max-content contribution
// from its main length or content, by its min and max inline lengths, the
// min winning. A fit-content min or max length is resolved twice: as
// min-content for the min-content contribution and as max-content for the
// max-content contribution (csswg-drafts#10721). contentSizes, the box's
// content min/max-content sizes, is called only when a min or max length
// needs it. Mirrors the tail of ComputeMinAndMaxContentContributionInternal
// (length_utils.cc:436-453 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// A contribution is measured with no available inline-size, whatever space
// has (e.g. CreateCellInlineConstraint, table/table_layout_algorithm_types.cc:156
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a stretch limit does not
// apply to it.
func applyMinMaxInlineSizes(ctx *LayoutContext, node *LayoutInputNode, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry, sizes *MinMaxSizes, contentSizes func() MinMaxSizes) {
	style := node.Style()
	minProp, maxProp := "min-width", "max-width"
	if wdm.IsVertical() {
		minProp, maxProp = "min-height", "max-height"
	}
	limitSpace := space
	limitSpace.AvailableSize.InlineSize = layoutunit.IndefiniteSize
	content := lazyOnce(contentSizes)
	resolve := func(mode fitContentMode) MinMaxSizes {
		return computeMinMaxInlineSizes(style, wdm, limitSpace, geom, minProp, maxProp, content, mode, Indefinite, false)
	}
	if isFitContentKeyword(style, minProp) || isFitContentKeyword(style, maxProp) {
		minSizes := resolve(fitContentModeMinContribution)
		maxSizes := resolve(fitContentModeMaxContribution)
		sizes.MinContent = minSizes.ClampSizeToMinAndMax(sizes.MinContent)
		sizes.MaxContent = maxSizes.ClampSizeToMinAndMax(sizes.MaxContent)
	} else {
		minMax := resolve(fitContentModeNormal)
		sizes.Constrain(minMax.MaxContent)
		sizes.Encompass(minMax.MinContent)
	}
	// A table never shrinks below its min-intrinsic size
	// (length_utils.cc:793-796 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
	// :795-798 @ feb46ee808abee961e9321277b70b55697d3f8ad), the content
	// min-content no aspect ratio transfers into (block_node.cc:1030 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :1027 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). computeMinMaxInlineSizes
	// floors on content, so resolve above tells it this is no table.
	if node.IsTable() {
		intrinsic := content
		if isUsableAspectRatio(style.GetAspectRatio()) {
			intrinsic = func() MinMaxSizes {
				return measureNodeContentMinMax(node, ctx, style, wdm, space, minMaxSizesInput{})
			}
		}
		sizes.Encompass(intrinsic().MinContent)
	}
}

// computeMinMaxInlineSizes resolves a box's min and max inline lengths,
// minProp and maxProp (content-box; an unset max is +Inf), max floored at
// min. Mirrors ComputeMinMaxInlineSizes (length_utils.cc:758-799 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :760-801 @
// feb46ee808abee961e9321277b70b55697d3f8ad). available is the content-box
// size a fit-content min or max length shrinks to (:122-147), Indefinite in
// an intrinsic contribution, where mode decides instead. A table never
// shrinks below its min-intrinsic size, its content min-content (:793-796 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :795-798 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
// Not ported here: the aspect-ratio transfer (louis14 transfers it into the content
// sizes, transferAspectRatioSizes), LOU-827.
func computeMinMaxInlineSizes(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry, minProp, maxProp string, content func() MinMaxSizes, mode fitContentMode, available float64, isTable bool) MinMaxSizes {
	resolve := func(prop string, isMin bool) (float64, bool) {
		if available != Indefinite && isFitContentKeyword(style, prop) {
			return content().ShrinkToFit(available), true
		}
		return resolveIntrinsicInlineLength(style, prop, content, mode, isMin)
	}
	minSize, ok := resolve(minProp, true)
	if !ok {
		minSize = ResolveMinInlineSize(style, wdm, space, geom).Float64()
	}
	maxSize, ok := resolve(maxProp, false)
	if !ok {
		maxSize = math.Inf(1)
		if v, hasMax := ResolveMaxInlineSize(style, wdm, space, geom); hasMax {
			maxSize = v.Float64()
		}
	}
	if isTable {
		minSize = max(minSize, content().MinContent)
	}
	return MinMaxSizes{MinContent: minSize, MaxContent: max(maxSize, minSize)}
}

// resolveIntrinsicInlineLength resolves prop when it is a content-based
// sizing keyword, against the box's content sizes with the available
// inline-size indefinite: the keyword cases of ResolveInlineLengthInternal
// (length_utils.cc:110-147 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). isMin
// selects the min length's fit-content resolution in fitContentModeNormal.
func resolveIntrinsicInlineLength(style *css.Style, prop string, content func() MinMaxSizes, mode fitContentMode, isMin bool) (float64, bool) {
	v, ok := style.Get(prop)
	if !ok {
		return 0, false
	}
	switch strings.TrimSpace(v) {
	case "min-content":
		return content().MinContent, true
	case "max-content":
		return content().MaxContent, true
	case "fit-content":
		if mode == fitContentModeMinContribution || (mode == fitContentModeNormal && isMin) {
			return content().MinContent, true
		}
		return content().MaxContent, true
	}
	return 0, false
}

// isFitContentKeyword reports whether prop is the fit-content keyword
// (Length::HasFitContent, length_utils.cc:438-439).
func isFitContentKeyword(style *css.Style, prop string) bool {
	v, _ := style.Get(prop)
	return strings.TrimSpace(v) == "fit-content"
}

// measuresAsMulticol reports whether node is a multicol container for
// intrinsic sizing: multicol containers exist only on block-container
// displays — mirror layoutElement's dispatch (block_layout.go), which routes
// to MulticolLayoutAlgorithm only from its block-display cases (flex/grid/
// table displays with column-* properties are NOT multicol containers).
func measuresAsMulticol(node *LayoutInputNode, style *css.Style) bool {
	switch style.GetDisplay() {
	case css.DisplayBlock, css.DisplayFlowRoot, css.DisplayListItem,
		css.DisplayInlineBlock, css.DisplayInlineListItem:
		return shouldBeMulticol(node, style)
	}
	return false
}

// handlesSizeContainmentItself reports whether node's intrinsic-size
// algorithm applies size containment inside itself, still adding what does
// not come from the children: grid (its fixed tracks and gaps,
// measureGridMinMax) and multicol (the column formula, measureMulticolMinMax;
// ColumnLayoutAlgorithm::ComputeMinMaxSizes, column_layout_algorithm.cc:
// 433-495 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func handlesSizeContainmentItself(node *LayoutInputNode, style *css.Style) bool {
	d := style.GetDisplay()
	return d == css.DisplayGrid || d == css.DisplayInlineGrid || measuresAsMulticol(node, style)
}

// measureNodeContentMinMax measures the content-based min/max intrinsic sizes
// of a node (ignoring its own declared inline-size, min-width, and max-width).
// A range input or text field under a percentage inline-size takes its
// min-content from contentMinimumInlineSize, whatever the measure, size
// containment included (BlockNode::ComputeMinMaxSizes, block_node.cc:1070-1081
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func measureNodeContentMinMax(node *LayoutInputNode, ctx *LayoutContext, style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, input minMaxSizesInput) MinMaxSizes {
	sizes := computeMinMaxSizesWithAlgorithm(node, ctx, style, wdm, space, input)
	if node.IsSlider() || html.IsTextField(node.DOMNode) {
		if minSize, ok := contentMinimumInlineSize(node, wdm, NodeFragmentGeometry(node, style, wdm)); ok {
			sizes.MinContent = minSize
		}
	}
	return sizes
}

// computeMinMaxSizesWithAlgorithm measures node with the algorithm it is laid
// out with, or ignoring its children where its style says so.
// Single dispatch point for the per-display-type measurement, shared by
// computeMinMaxSizesImpl, computeContentMinMaxSizes, and the fit-content()
// evaluation. Mirrors Blink's ComputeMinMaxSizesWithAlgorithm dispatch to the
// display type's layout algorithm (flex, grid, multicol, block/inline).
func computeMinMaxSizesWithAlgorithm(node *LayoutInputNode, ctx *LayoutContext, style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, input minMaxSizesInput) MinMaxSizes {
	// Size containment: a contain-intrinsic inline length is the intrinsic
	// size whatever the algorithm (CalculateMinMaxSizesIgnoringChildren,
	// length_utils.cc:1904-1915; GridLayoutAlgorithm::ComputeMinMaxSizes,
	// grid_layout_algorithm.cc:257-269; ColumnLayoutAlgorithm::
	// ComputeMinMaxSizes, column_layout_algorithm.cc:433-441 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Without one the algorithm
	// ignores the children (length_utils.cc:1929-1934), except where it
	// handles containment itself (handlesSizeContainmentItself). A subgrid whose
	// grid is being sized is measured by its columns even so
	// (ComputeSubgridMinMaxSizes, grid_layout_algorithm.cc:337-345 @
	// feb46ee808abee961e9321277b70b55697d3f8ad, reads no override).
	override, hasLength, contained := overrideIntrinsicContentInlineSize(style, wdm)
	if hasLength && !space.GridLayoutSubtree.isBeingSized() {
		return MinMaxSizes{MinContent: override, MaxContent: override}
	}
	// A default size does not come from the children either (length_utils.cc:
	// 1917-1926 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if size, ok := defaultIntrinsicContentInlineSize(node, ctx.FontConfig); ok {
		return singleMinMaxSize(size)
	}
	if contained && !handlesSizeContainmentItself(node, style) {
		return MinMaxSizes{}
	}
	// A fieldset container measures its legend and content box
	// (ComputeMinMaxSizesWithAlgorithm dispatches as layout does).
	if node.IsFieldsetContainer() {
		return measureFieldsetMinMax(node, ctx, space)
	}
	// A table measures its columns (TableLayoutAlgorithm::
	// ComputeMinMaxSizes).
	if node.IsTable() {
		return NewTableLayoutAlgorithm(ctx, node, space).ComputeMinMaxSizes()
	}
	display := style.GetDisplay()
	if measuresAsMulticol(node, style) {
		return measureMulticolMinMax(node, ctx, space)
	}
	if display == css.DisplayFlex || display == css.DisplayInlineFlex {
		// Flex containers: use flex-specific min/max computation.
		return measureFlexMinMax(node, ctx, space)
	} else if display == css.DisplayGrid || display == css.DisplayInlineGrid {
		// Grid containers: track-template sum plus item contributions.
		// Without this dispatch, a grid would fall through to
		// measureBlockMinMax, which uses a zero-available-block constraint
		// space when queried at min-content width — that wrong space causes
		// orthogonal children to be laid out in a single overflow column
		// (50px) instead of their correct block-size (100px).
		return measureGridMinMax(node, ctx, space)
	} else if hasOnlyInlineChildren(node) {
		// Inline formatting context: measure via line breaker.
		return measureInlineMinMax(node, ctx, space, input)
	}
	// Block formatting context: take max of children's sizes.
	return measureBlockMinMax(node, ctx, space, input)
}

// measureMulticolMinMax computes the intrinsic min/max inline sizes of a
// multi-column container (content-box; callers add border+padding). Mirrors
// ColumnLayoutAlgorithm::ComputeMinMaxSizes (column_layout_algorithm.cc:433-498
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//  1. min/max of one column's content, spanners skipped (cla.cc:443-449);
//  2. column-width non-auto: min may SHRINK to column-width, max is raised
//     to it (cla.cc:458-471, per the 2016 css-sizing-3 WD #multicol-intrinsic
//     rules — the only spec text, still followed by every engine);
//  3. multiply to container values with inter-column gaps (cla.cc:473-488):
//     min ×= count + gaps only when column-width is auto; max always;
//  4. encompass column-span:all descendants (cla.cc:490-494).
//
// The SPECIFIED column-count is used (auto counts as 1), not the used count
// resolved against available inline size (cla.cc:475-476).
func measureMulticolMinMax(node *LayoutInputNode, ctx *LayoutContext, space ConstraintSpace) MinMaxSizes {
	style := node.Style()

	// 1. Column content min/max, excluding spanners. Under size
	// containment the content counts as empty (the inner
	// BlockLayoutAlgorithm::ComputeMinMaxSizes stops at
	// CalculateMinMaxSizesIgnoringChildren, length_utils.cc:1929-1934); the
	// column formula below still applies.
	// A contain-intrinsic inline length never reaches here: it is the
	// whole intrinsic size (measureNodeContentMinMax).
	contained := style.ShouldApplySizeContainment() || style.ShouldApplyInlineSizeContainment()
	var result MinMaxSizes
	switch {
	case contained:
	case hasOnlyInlineChildren(node):
		result = measureInlineMinMax(node, ctx, space, minMaxSizesInput{})
	default:
		result = measureBlockMinMax(node, ctx, space, minMaxSizesInput{isInColumnBfc: true})
	}

	// 2. column-width min/max rules (cla.cc:458-471).
	colWidth := columnWidth(style) // 0 means auto
	hasAutoColumnWidth := colWidth == 0
	if !hasAutoColumnWidth {
		result.MinContent = math.Min(result.MinContent, colWidth)
		result.MaxContent = math.Max(result.MaxContent, colWidth)
		result.MaxContent = math.Max(result.MaxContent, result.MinContent)
	}

	// 3. Convert column values to container values (cla.cc:473-488).
	count := style.GetColumnCount() // 0 means auto
	if count < 1 {
		count = 1
	}
	// cla.cc:477 ResolveColumnGapForMulticol(Style(), LayoutUnit()):
	// percentage gaps resolve against a zero base during intrinsic sizing.
	gap := columnGapForMulticol(style, 0)
	gapExtra := gap * float64(count-1)
	// column-count (and therefore column-gap) is ignored for min-content when
	// column-width is specified (cla.cc:480-486).
	if hasAutoColumnWidth {
		result.MinContent = result.MinContent*float64(count) + gapExtra
	}
	result.MaxContent = result.MaxContent*float64(count) + gapExtra

	// 4. Spanners aren't part of the count multiplication above; encompass
	// their contributions now (cla.cc:490-494), except under inline-size
	// containment (cla.cc:493). The multicol's own
	// resolved block-size rides along so spanner percentage block-sizes can
	// resolve (Blink: SetAvailableBlockSize(ChildAvailableSize().block_size),
	// cla.cc:544).
	if contained {
		return result
	}
	spanners := ComputeSpannersMinMaxSizes(node, ctx, space, resolveNodeBlockSizeForPercent(node, space))
	result.MinContent = math.Max(result.MinContent, spanners.MinContent)
	result.MaxContent = math.Max(result.MaxContent, spanners.MaxContent)
	return result
}

// ComputeSpannersMinMaxSizes recursively walks a multicol container's descendants
// and returns the largest column-span:all contribution (margin-box min/max).
// Mirrors ColumnLayoutAlgorithm::ComputeSpannersMinMaxSizes
// (column_layout_algorithm.cc:523-549 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// children establishing a new formatting context are skipped — spanners must
// participate in the multicol's own formatting context, so a column-span:all
// inside e.g. a flow-root is regular column content — and non-spanner block
// children are searched recursively. The recursion gate is
// shouldPreventColumnSpannerDescendants (a superset of Blink's literal
// CreatesNewFormattingContext check): Blink's walk additionally relies on
// IsColumnSpanAll()'s tree validity, which the extra conditions (nested
// spanner, table internals, transforms) reproduce here.
//
// nodeBlockSize is the multicol's resolved content block-size (or Indefinite)
// for spanner percentage block-size resolution — Blink's
// SetAvailableBlockSize(ChildAvailableSize().block_size) at cla.cc:544.
func ComputeSpannersMinMaxSizes(searchParent *LayoutInputNode, ctx *LayoutContext, space ConstraintSpace, nodeBlockSize float64) MinMaxSizes {
	var result MinMaxSizes
	for _, child := range searchParent.Children() {
		if child.IsText() {
			continue
		}
		childStyle := child.Style()
		if childStyle == nil {
			continue
		}
		var childResult MinMaxSizes
		if isColumnSpanAll(child) {
			// The spanner's contribution is its margin-box min/max — the
			// ComputeMinAndMaxContentContribution call at cla.cc:543-546,
			// with a new-FC space (spanners establish formatting contexts).
			childWDM := NewWritingDirectionMode(childStyle)
			// Spanners establish an independent formatting context, so use a
			// new-FC space. The multicol's definite block-size (nodeBlockSize)
			// lets the spanner's percentage block-size and aspect-ratio
			// transfer resolve against it (cla.cc:544).
			childSpace := buildParallelChildMinMaxSpace(space, childWDM, ctx, nodeBlockSize, true)
			childMM := ComputeMinMaxSizes(ctx, child, childSpace)
			childGeom := NodeFragmentGeometry(child, childStyle, childWDM)
			extra := childGeom.InlineBorderPadding() +
				ResolveMargins(childStyle, childWDM, 0).InlineSum()
			childResult = MinMaxSizes{
				MinContent: childMM.MinContent + extra,
				MaxContent: childMM.MaxContent + extra,
			}
		} else {
			if shouldPreventColumnSpannerDescendants(child) {
				continue
			}
			childResult = ComputeSpannersMinMaxSizes(child, ctx, space, nodeBlockSize)
		}
		result.MinContent = math.Max(result.MinContent, childResult.MinContent)
		result.MaxContent = math.Max(result.MaxContent, childResult.MaxContent)
	}
	return result
}

// measureInlineMinMax computes min/max content sizes for a node with
// only inline-level children by running the line breaker in both modes.
func measureInlineMinMax(node *LayoutInputNode, ctx *LayoutContext, space ConstraintSpace, input minMaxSizesInput) MinMaxSizes {
	fonts := ctx.FontConfig
	wdm := space.WritingDirection
	itemsData := prepareInlineSizing(node, fonts, wdm.Dir)
	if len(itemsData.Items) == 0 {
		return MinMaxSizes{}
	}

	availBlock, blockForPct := nodeChildBlockSizes(node, space)

	// Nowrap runs stay whole in min-content too: the line breaker never
	// breaks text whose style does not wrap (auto_wrap_).

	minAvailBlock := Indefinite
	if blockForPct != Indefinite {
		minAvailBlock = blockForPct
	}
	// The lines' percentage resolution size: the container's inline size,
	// and its block size or Indefinite.
	linePercentageSize := LogicalSize{InlineSize: space.PercentageResolutionInlineSize, BlockSize: blockForPct}
	lineSpace := func(availableInline float64) ConstraintSpace {
		return NewConstraintSpaceBuilder(wdm, wdm, false).
			SetInlineAutoBehavior(AutoSizeBehaviorStretchImplicit).
			SetAvailableSize(LogicalSize{InlineSize: availableInline, BlockSize: minAvailBlock}).
			SetPercentageResolutionInlineSize(space.PercentageResolutionInlineSize).
			SetPercentageResolutionSize(linePercentageSize).
			Build()
	}
	// The orthogonal sizes layoutInlineChildren gives its lines
	// (orthogonalChildBlockSizes), so an atomic is sized against what it is
	// laid out against: computed on the first atomic that needs them.
	orthogonal := newLazyOrthogonalSizes(ctx, node, wdm, space)
	// CSS Text §8.1: text-indent contributes to the intrinsic inline-size of
	// the lines that have it. For intrinsic sizing, percentage components
	// resolve to zero (LineBreaker::PrepareNextLine, core/layout/inline/
	// line_breaker.cc:849-856 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
	// :853-860 @ feb46ee808abee961e9321277b70b55697d3f8ad). Length and calc()
	// length portions contribute their resolved value. A line's width starts
	// with it (LineInfo::ComputeWidth, inline/line_info.cc:418-425 @ same
	// SHAs), and so do the positions of its tabs.
	indent := textIndentOf(node, 0, true)
	minSpace := lineSpace(0)
	minLB := NewLineBreaker(itemsData, ctx, minSpace, fonts, LineBreakerMinContent)
	minLB.orthogonalSizes = orthogonal
	minLB.textIndent = indent
	// Every line is measured in the ::first-line style: one LineBreaker
	// measures them all, and Blink's keeps the items_data_ it is made with
	// (PrepareNextLine, inline/line_breaker.cc:810-836 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :813-840 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	minLB.useFirstLineStyle = node.FirstLineStyle != nil
	var minContent float64
	var line LineInfo
	// The max-content of each block-in-inline, measured with its min.
	blockInInlineMax := map[*InlineItem]float64{}
	for isFirstLine := true; ; isFirstLine = false {
		minLB.setLineIndent(isFirstLine)
		lineIndent := minLB.appliedTextIndent
		minLB.availableWidth = -lineIndent
		if !minLB.NextLine(&line) {
			break
		}
		if line.IsBlockInInline {
			// A block-in-inline line contributes the block's own
			// min-content (LineBreaker::HandleBlockInInline →
			// ComputeMinMaxContentSizeForBlockChild, inline/
			// line_breaker.cc:3293-3296 @ a9f50e522efa).
			min, max := childInlineContribution(ctx, line.Results[0].Item.LayoutNode, space, availBlock, blockForPct, minMaxSizesInput{})
			blockInInlineMax[line.Results[0].Item] = max
			minContent = math.Max(minContent, min+lineIndent)
			continue
		}
		minContent = math.Max(minContent, line.Width+lineIndent)
		// A float's min-content contribution is a lower bound
		// (inline_node.cc:2273-2276 @ d4ecdfed88f962439247c2ad36b8fe47805b1520).
		for _, f := range lineFloats(ctx, &line, space, availBlock, blockForPct) {
			if f.min > minContent {
				minContent = f.min
			}
		}
	}

	// Max-content: never wrap.
	maxSpace := lineSpace(1e9)
	maxLB := NewLineBreaker(itemsData, ctx, maxSpace, fonts, LineBreakerMaxContent)
	maxLB.orthogonalSizes = orthogonal
	maxLB.textIndent = indent
	maxLB.useFirstLineStyle = minLB.useFirstLineStyle
	var maxContent float64
	maxSizeOfLines := newFloatsMaxSize(node.Style().GetDirection(), input)
	for isFirstLine := true; ; isFirstLine = false {
		maxLB.setLineIndent(isFirstLine)
		lineIndent := maxLB.appliedTextIndent
		if !maxLB.NextLine(&line) {
			break
		}
		if line.IsBlockInInline {
			maxContent = math.Max(maxContent, blockInInlineMax[line.Results[0].Item]+lineIndent)
			continue
		}
		maxContent = maxSizeOfLines.computeMaxSizeForLine(lineFloats(ctx, &line, space, availBlock, blockForPct), line.Width+lineIndent, maxContent)
	}

	// A negative inline-end margin or text-indent can make min > max: the
	// max-content encompasses the min-content. Mirrors
	// InlineNode::ComputeMinMaxSizes (inline/inline_node.cc:2353-2354 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	return MinMaxSizes{MinContent: minContent, MaxContent: max(minContent, maxContent)}
}

// flushFloatRowForClear ends the current float row when a float clears: a
// cleared float cannot sit beside earlier floats on its cleared sides, so the
// row counts towards maxContent and those sides' trackers reset. Mirrors the
// clearance block of BlockLayoutAlgorithm::ComputeMinMaxSizes
// (block_layout_algorithm.cc:439-451 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func flushFloatRowForClear(clearType css.ClearType, floatLeftInlineSize, floatRightInlineSize, maxContent *float64) {
	if clearType == css.ClearNone {
		return
	}
	*maxContent = math.Max(*maxContent, *floatLeftInlineSize+*floatRightInlineSize)
	if clearType == css.ClearBoth || clearType == css.ClearLeft {
		*floatLeftInlineSize = 0
	}
	if clearType == css.ClearBoth || clearType == css.ClearRight {
		*floatRightInlineSize = 0
	}
}

// inlineFloat is one float placed on a line during intrinsic sizing.
type inlineFloat struct {
	style    *css.Style
	min, max float64 // min/max-content contributions, margins included
}

// lineFloats returns the min/max-content contributions of the floats the
// line breaker placed on line, in order. Mirrors the kFloating branch of
// Blink's ComputeContentSize loop (inline_node.cc:2243-2280 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520), which measures each float as a
// new formatting context with its inline margins.
func lineFloats(ctx *LayoutContext, line *LineInfo, space ConstraintSpace, availBlock, blockForPct float64) []inlineFloat {
	var floats []inlineFloat
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item.Type != InlineItemFloat || r.Item.LayoutNode == nil || r.Item.LayoutNode.Style() == nil {
			continue
		}
		min, max := childInlineContribution(ctx, r.Item.LayoutNode, space, availBlock, blockForPct, minMaxSizesInput{})
		floats = append(floats, inlineFloat{style: r.Item.LayoutNode.Style(), min: min, max: max})
	}
	return floats
}

// floatsMaxSize computes the max-content size of lines with floats. Port of
// FloatsMaxSize (core/layout/inline/inline_node.cc:1990-2046 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type floatsMaxSize struct {
	cbDirection css.Direction
	// The sum of the floats beside the next line that has a float itself.
	floatsInlineSize float64
}

func newFloatsMaxSize(cbDirection css.Direction, input minMaxSizesInput) *floatsMaxSize {
	return &floatsMaxSize{cbDirection: cbDirection, floatsInlineSize: input.floatLeftInlineSize + input.floatRightInlineSize}
}

// computeMaxSizeForLine folds one max-content line into maxInlineSize: the
// line's floats sit beside its content, so their max-content sizes add to
// the line width, except that a float clearing the previous float's side
// starts a new row. The floats before the inline content count only with the
// first line that has a float.
func (m *floatsMaxSize) computeMaxSizeForLine(floats []inlineFloat, lineInlineSize, maxInlineSize float64) float64 {
	if len(floats) == 0 {
		return math.Max(maxInlineSize, lineInlineSize)
	}
	previous := css.FloatNone
	for _, f := range floats {
		clear := f.style.Clear(m.cbDirection)
		if (previous == css.FloatLeft && (clear == css.ClearBoth || clear == css.ClearLeft)) ||
			(previous == css.FloatRight && (clear == css.ClearBoth || clear == css.ClearRight)) {
			maxInlineSize = math.Max(maxInlineSize, lineInlineSize+m.floatsInlineSize)
			m.floatsInlineSize = 0
		}
		// A negative margin that moves the float outside the content area
		// must not affect the content size.
		m.floatsInlineSize += math.Max(f.max, 0)
		previous = f.style.Floating(m.cbDirection)
	}
	maxInlineSize = math.Max(maxInlineSize, lineInlineSize+m.floatsInlineSize)
	m.floatsInlineSize = 0
	return maxInlineSize
}

// contentMinimumInlineSize is the content-box min-content size a percentage
// inline-size gives a text control, <select>, file input or range input in
// place of its content's: the percentage resolved against zero, which a
// calc() can leave above zero. A percentage max inline-size gives none.
// Mirrors Blink's ContentMinimumInlineSize (block_node.cc:269-315, applied
// at :1079 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :271-317 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Its ApplyControlFixedSize
// always holds here, louis14 having no field-sizing, and its horizontal
// <marquee> arm has no louis14 layout to serve.
func contentMinimumInlineSize(node *LayoutInputNode, wdm WritingDirectionMode, geom FragmentGeometry) (float64, bool) {
	style, domNode := node.Style(), node.DOMNode
	if domNode == nil || !hasPercentLogicalWidth(style, wdm) {
		return 0, false
	}
	inputType := ""
	if domNode.TagName == "input" {
		inputType = html.InputTypeName(domNode)
	}
	if !html.IsTextControl(domNode) && domNode.TagName != "select" && inputType != "file" && inputType != "range" {
		return 0, false
	}
	size, _ := style.ResolveLengthPercentage(logicalInlineSizeProperty(wdm), 0)
	return applyBoxSizingInline(style, geom, max(0, size)), true
}

// computeContentMinMaxSizes is like ComputeMinMaxSizes but does NOT
// short-circuit on an explicit inline-size. Used by flex §4.5 to compute
// the content-based minimum size independent of the CSS width property.
func computeContentMinMaxSizes(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace) MinMaxSizes {
	style := node.Style()
	if style == nil {
		return MinMaxSizes{}
	}
	wdm := space.WritingDirection
	geom := NodeFragmentGeometry(node, style, wdm)

	if node.IsReplaced() {
		// A replaced box's own min/max-content size is its intrinsic
		// fragment geometry's inline-size, size containment included (BlockNode::ComputeMinMaxSizes,
		// block_node.cc:1020-1027; CalculateInitialFragmentGeometry with
		// is_intrinsic, length_utils.cc:1702-1706 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return replacedContentSizes(ctx, node, space, replacedFragmentGeometry(style, wdm, space))
	}

	// CSS Contain 1 §4.2: size containment treats the element as if it had
	// no in-flow content; measureNodeContentMinMax applies it (grid and
	// multicol keep their tracks / column formula), and the min-width /
	// max-width clamps below still apply.
	result := measureNodeContentMinMax(node, ctx, style, wdm, space, minMaxSizesInput{})

	// Apply the min/max inline-size constraints (but NOT the explicit
	// inline-size).
	content := result
	applyMinMaxInlineSizes(ctx, node, wdm, space, geom, &result, func() MinMaxSizes { return content })
	return result
}

// measureFlexMinMax computes min/max content inline sizes for a flex container.
//
// For flex-direction: row (main = inline):
//   - max-content = sum of items' max-content inline sizes + margins + border/padding
//   - min-content = same (nowrap); max of items' min-content (wrap)
//
// For flex-direction: column (main = block):
//   - max-content = max of items' max-content inline sizes (cross = inline)
//   - min-content = max of items' min-content inline sizes
func measureFlexMinMax(node *LayoutInputNode, ctx *LayoutContext, space ConstraintSpace) MinMaxSizes {
	// An orthogonal item is measured against the flex container's own
	// available and percentage block size (BuildSpaceForIntrinsicInlineSize,
	// flex_layout_algorithm.cc:672-683 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	flexChildAvail, flexChildPct := nodeChildBlockSizes(node, space)
	style := node.Style()
	wdm := space.WritingDirection

	flexDir := "row"
	if v, ok := style.Get("flex-direction"); ok {
		v = strings.TrimSpace(v)
		switch v {
		case "row", "row-reverse", "column", "column-reverse":
			flexDir = v
		}
	}
	isRow := flexDir == "row" || flexDir == "row-reverse"
	wrapMode := "nowrap"
	if v, ok := style.Get("flex-wrap"); ok {
		wrapMode = strings.TrimSpace(v)
	}
	canWrap := wrapMode == "wrap" || wrapMode == "wrap-reverse"

	// Resolve the container's definite cross-size for aspect-ratio transfer.
	// Only needed for row flex (cross = block-size). For column flex, the cross
	// IS the inline-size we're computing, so it's never definite here.
	containerGeom := NodeFragmentGeometry(node, style, wdm)
	var containerCrossContent float64
	var hasDefiniteCross bool
	if isRow {
		if bs, ok := ResolveBlockSize(style, wdm, space, containerGeom); ok {
			containerCrossContent = bs.Float64()
			hasDefiniteCross = true
		}
	}

	// The layout algorithm's own item rules: stretch and automatic minimum.
	fla := NewFlexLayoutAlgorithm(ctx, node, space)

	// Resolve main-axis gap for intrinsic sizing.
	// Percentages resolve against an indefinite base, 0.
	gapProp := "row-gap"
	if isRow {
		gapProp = "column-gap"
	}
	mainGap := resolveGap(style, gapProp, Indefinite)

	var sumMin, sumMax float64
	var maxMin, maxMax float64
	var itemCount int

	// Use the same anonymous flex item wrapping as the full layout path.
	// CSS Flexbox §4: bare text nodes in a flex container are wrapped in
	// anonymous block flex items. Without this, text-only flex containers
	// (e.g., <div style="display:inline-flex">Success!</div>) would compute
	// zero intrinsic size because text nodes are skipped.
	flexChildren := buildFlexChildren(node, style)

	for _, child := range flexChildren {
		childStyle := child.Style()
		if childStyle == nil {
			continue
		}
		if childStyle.GetDisplay() == css.DisplayNone {
			continue
		}
		// Skip OOF children — they are not flex items and do not
		// contribute to the container's intrinsic size or gap count.
		pos := childStyle.GetPosition()
		if pos == css.PositionAbsolute || pos == css.PositionFixed {
			continue
		}
		// CSS Flexbox §4.4: visibility:collapse items are not rendered and
		// do not contribute to the container's main-axis intrinsic size.
		if childStyle.GetVisibility() == "collapse" {
			continue
		}

		childWDM := NewWritingDirectionMode(childStyle)
		// The container's inline size is what is being computed, so an
		// item's percentage inline lengths cannot resolve: a percentage
		// max-width is none (MinMaxConstraintSpaceBuilder leaves the
		// percentage inline size indefinite; BuildSpaceForIntrinsicInlineSize,
		// flex/flex_layout_algorithm.cc:672-683 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :693-704 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		childPct := LogicalSize{InlineSize: Indefinite, BlockSize: Indefinite}
		// CSS Flexbox §9.8 / CSS Sizing 4 §3.4: when the row flex container has
		// a definite cross-size (height for row), propagate it as the percentage
		// resolution block-size so replaced items with aspect-ratio + height:100%
		// can transfer their percentage block-size through the ratio to give an
		// intrinsic inline contribution. Without this, an <img height: 100%>
		// inside <button height: 100px> measures with indefinite-base height,
		// falls back to natural width, and the button's intrinsic main-size is
		// wrong (it would use the img's natural width instead of the
		// height-transferred-via-ratio value).
		if isRow && hasDefiniteCross && containerCrossContent > 0 {
			childPct.BlockSize = containerCrossContent
		}
		childSpace := NewConstraintSpaceBuilder(wdm, childWDM, false).
			SetInlineAutoBehavior(AutoSizeBehaviorStretchImplicit).
			SetOrthogonalFallbackInlineSize(orthogonalFallbackSize(childWDM, ctx)).
			SetOrthogonalFallbackBlockSize(space.OrthogonalFallbackBlockSize).
			SetAvailableSize(geomLogicalToOld(space.AvailableSize)).
			SetPercentageResolutionSize(childPct).
			Build()

		// Item padding and margin percentages resolve against the flex
		// container's inline size, which is indefinite while the container
		// itself is being intrinsically sized — so they resolve against zero
		// (CSS Sizing 3 §min-percentage-contribution). Mirrors ComputePadding
		// and ComputePhysicalMargins on the flex-basis space, whose
		// percentage size is the container's (BuildSpaceForFlexBasis,
		// flex/flex_layout_algorithm.cc:685-697, used at :848-855 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		childGeom := NodeFragmentGeometry(child, childStyle, childWDM, Indefinite)
		childBP := childGeom.InlineBorderPadding()
		childMargins := ResolveMargins(childStyle, childWDM, 0)

		// Determine if this item will stretch in the cross axis, as layout
		// does (doesItemStretch).
		crossSize := logicalBlockSizeValue(childStyle, wdm)
		willStretch := isRow && hasDefiniteCross && fla.doesItemStretch(childStyle, isRow)

		// CSS Flexbox §9.8: When a stretched flex item's cross-size is definite,
		// descendants with percentage heights should resolve against it.
		// Rebuild the constraint space with the stretched cross-size as the
		// percentage resolution block-size.
		// A replaced item has no descendants: its own percentages keep
		// resolving against the container's cross size.
		// A wrapping container stretches nothing here
		// (BuildSpaceForIntrinsicInlineSize, flex/
		// flex_layout_algorithm.cc:672-683 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :693-704 @
		// feb46ee808abee961e9321277b70b55697d3f8ad), so a ratio item's own
		// percentage block lengths, which its ratio turns into its
		// contribution, keep the container's cross size as their base. Other
		// items pass the stretched size on to their descendants, as their
		// flex base size does.
		if willStretch && !child.IsReplaced() && !(canWrap && isUsableAspectRatio(childStyle.GetAspectRatio())) {
			crossContent := containerCrossContent - childGeom.BlockBorderPadding() - childMargins.BlockSum()
			if crossContent < 0 {
				crossContent = 0
			}
			childSpace = NewConstraintSpaceBuilder(wdm, childWDM, false).
				SetInlineAutoBehavior(AutoSizeBehaviorStretchImplicit).
				SetOrthogonalFallbackInlineSize(orthogonalFallbackSize(childWDM, ctx)).
				SetOrthogonalFallbackBlockSize(space.OrthogonalFallbackBlockSize).
				SetAvailableSize(LogicalSize{
					InlineSize: space.AvailableSize.InlineSize.Float64(),
					BlockSize:  crossContent,
				}).
				SetPercentageResolutionSize(LogicalSize{
					InlineSize: Indefinite,
					BlockSize:  crossContent,
				}).
				Build()
		}

		// A single-line row container stretches an item's auto block-size
		// before its contribution is taken.
		stretchAvailable := float64(Indefinite)
		if willStretch && !canWrap {
			stretchAvailable = containerCrossContent
		}

		// An orthogonal item that stretches to a definite cross-size takes
		// its inline contribution from its aspect ratio.
		transferred := false
		var childMin, childMax float64
		_, hasMainSize := ResolveBlockSize(childStyle, childWDM, childSpace, childGeom)
		if stretchAvailable != Indefinite && !hasMainSize && wdm.IsOrthogonalTo(childWDM) {
			// A replaced item's natural ratio wins over `auto && <ratio>`.
			ar := boxAspectRatio(ctx, child, childStyle)
			if isUsableAspectRatio(ar) {
				// The item is orthogonal: the container's cross axis is its
				// inline one, and the contribution is its block-size.
				crossContent := max(0, containerCrossContent-childGeom.InlineBorderPadding()-childMargins.InlineSum())
				childMin = itemRatioMainSize(childStyle, childWDM, childGeom, ar, false, crossContent) +
					childGeom.BlockBorderPadding() + childMargins.BlockSum()
				childMax = childMin
				transferred = true
			}
		}

		if !transferred {
			// CSS Flexbox §9.9.3 + Blink's conservative algorithm (csswg-drafts #8884):
			// For row flex, compute the items' intrinsic contributions, then
			// adjust based on whether the item can actually flex to reach them.
			if isRow && wdm.IsOrthogonalTo(childWDM) {
				// Orthogonal row-flex child: the parent's main-axis = child's
				// block-axis. Use measureOrthogonalChild, which lays out the
				// child and returns its block-size (+ parent-WDM inline margins)
				// as the contribution to the parent's inline/main axis.
				oMin, oMax := measureOrthogonalChild(child, childStyle, childWDM, wdm, ctx, space, flexChildAvail, flexChildPct)
				childMin = oMin
				childMax = oMax
			} else if isRow {
				outerExtra := childBP + childMargins.InlineSum()

				// The item's min/max-content contribution: its width or
				// content size, clamped by its min and max widths
				// (ComputeMinAndMaxContentContribution in
				// FlexLayoutAlgorithm::ComputeMinMaxSizeOfRowContainer,
				// flex/flex_layout_algorithm.cc:2843-2844 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :2963-2966 @
				// feb46ee808abee961e9321277b70b55697d3f8ad).
				contrib, contentSizes := flexItemContribution(ctx, child, childSpace, childGeom, stretchAvailable)
				minContrib := contrib.MinContent
				maxContrib := contrib.MaxContent

				// The base size and its limits are resolved with the main size
				// open, so `stretch` there is the content size or no limit
				// (BuildSpaceForFlexBasis, flex/flex_layout_algorithm.cc:
				// 706-718 @ feb46ee808abee961e9321277b70b55697d3f8ad).
				basisSpace := childSpace
				basisSpace.AvailableSize.InlineSize = layoutunit.IndefiniteSize
				flexBasis, basisIsContent := resolveFlexBasisForIntrinsic(
					childStyle, childWDM, basisSpace,
					childGeom, ctx, child)

				childMin = minContrib + outerExtra
				childMax = maxContrib + outerExtra

				// The conservative algorithm: an item with a definite basis
				// that can't flex to reach its contribution contributes its
				// hypothetical main size instead. A wrapping container takes
				// the min-content contribution as it is, each item being on
				// its own line there (the is_multi_line_ branch,
				// flex/flex_layout_algorithm.cc:2860-2863 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :2982-2985 @
				// feb46ee808abee961e9321277b70b55697d3f8ad).
				flexGrow := childStyle.GetFlexGrow()
				flexShrink := childStyle.GetFlexShrink()
				cantMove := func(size float64) bool {
					return !basisIsContent &&
						((flexGrow == 0 && flexBasis < size) || (flexShrink == 0 && flexBasis > size))
				}
				minIsHyp := !canWrap && cantMove(minContrib)
				maxIsHyp := cantMove(maxContrib)
				if minIsHyp || maxIsHyp {
					// Hypothetical main size = flex base size clamped by
					// min/max main, intrinsic keywords included, and where
					// min main is auto no less than the automatic minimum
					// size: Blink's intrinsic pass takes it from
					// ConstructAndAppendFlexItems, the layout algorithm's own
					// (flex/flex_layout_algorithm.cc:806, :1040, :2850-2897;
					// ShouldApplyAutoMinSize, :422-440 @
					// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :827, :1065, :2972-3019
					// and :431-459 @ feb46ee808abee961e9321277b70b55697d3f8ad).
					clamped := MinMaxSizes{MinContent: flexBasis, MaxContent: flexBasis}
					applyMinMaxInlineSizes(ctx, child, childWDM, childSpace, childGeom, &clamped, contentSizes)
					hyp := clamped.MaxContent
					if hasAutoMinInlineSize(childStyle, childWDM) {
						// The container's cross size is the item's only
						// where it stretches to it, or as the base of a
						// percentage.
						crossDefinite := hasDefiniteCross &&
							(stretchAvailable != Indefinite || strings.Contains(crossSize, "%"))
						fla.childPercentageSize = childPct
						hyp = max(hyp, fla.flexItemMinMain(child, childStyle, childWDM, childGeom, basisSpace,
							flexBasis, isRow, containerCrossContent, crossDefinite, Indefinite, 0, false))
					}
					if minIsHyp {
						childMin = hyp + outerExtra
					}
					if maxIsHyp {
						childMax = hyp + outerExtra
					}
				}
			} else {
				// Column flex: inline axis = cross axis. Item contributions
				// are just their intrinsic inline (cross) sizes.
				// For orthogonal children, the child's block-size maps to the
				// parent's inline-size, so we need measureOrthogonalChild.
				isOrthogonal := wdm.IsOrthogonalTo(childWDM)
				if isOrthogonal {
					oMin, oMax := measureOrthogonalChild(child, childStyle, childWDM, wdm, ctx, space, flexChildAvail, flexChildPct)
					childMin = oMin
					childMax = oMax
				} else {
					childMM, _ := flexItemContribution(ctx, child, childSpace, childGeom, Indefinite)
					childMin = childMM.MinContent + childBP + childMargins.InlineSum()
					childMax = childMM.MaxContent + childBP + childMargins.InlineSum()
				}
			}
		}

		sumMin += childMin
		sumMax += childMax
		if childMin > maxMin {
			maxMin = childMin
		}
		if childMax > maxMax {
			maxMax = childMax
		}
		itemCount++
	}

	// Add gaps between items: (N-1) * mainGap.
	totalGap := 0.0
	if itemCount > 1 && mainGap > 0 {
		totalGap = float64(itemCount-1) * mainGap
	}

	if isRow {
		if canWrap {
			// With wrapping, min-content = largest single item; max-content = sum + gaps.
			return MinMaxSizes{MinContent: maxMin, MaxContent: sumMax + totalGap}
		}
		return MinMaxSizes{MinContent: sumMin + totalGap, MaxContent: sumMax + totalGap}
	}
	// Column: inline = cross direction → max of items' inline sizes.
	return MinMaxSizes{MinContent: maxMin, MaxContent: maxMax}
}

// gridItemInlineContribution returns a grid item's min-content and max-content
// contributions to the container's inline (column) axis, including the item's
// margin, border, and padding, and those edges in the container's inline
// axis (percentages against 0, as the grid area is indefinite while columns
// size). Orthogonal items contribute their block-size
// (viewed in the container's logical coords); parallel items contribute their
// intrinsic inline sizes. Mirrors the MinContentSize / MaxContentSize /
// BlockContributionSize contributions of Blink's
// GridLayoutAlgorithm::ContributionSizeForGridItem
// (core/layout/grid/grid_layout_algorithm.cc:577 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// areaBlockSize is the block size of a parallel item's grid area, Indefinite
// while its rows are not sized (gridItemDependsOnRows).
//
// Used by columnSizingItems, which measures the items the column track
// sizing reads, for layout and for the grid's intrinsic inline size.
func gridItemInlineContribution(node *LayoutInputNode, cs *css.Style, containerWDM WritingDirectionMode, ctx *LayoutContext, space ConstraintSpace, areaBlockSize float64) (minContrib, maxContrib, edges float64) {
	childWDM := NewWritingDirectionMode(cs)
	if containerWDM.IsOrthogonalTo(childWDM) {
		// Orthogonal: block-size becomes inline contribution to parent.
		// measureOrthogonalChild already includes margins in its return value.
		// Measured against the item's grid area, whose rows are not sized
		// yet: indefinite (CreateConstraintSpaceForMeasure,
		// grid_layout_algorithm.cc:1460-1500); the additional column pass
		// measures it again against its rows.
		minContrib, maxContrib = measureOrthogonalChild(node, cs, childWDM, containerWDM, ctx, space, Indefinite, Indefinite)
		// edges, the auto minimum's floor, counts no scrollbar (see the
		// parallel case); the contribution, the item's layout block size,
		// does (BlockContributionSize).
		edges = ComputeBorders(node, cs, containerWDM).InlineSum() + ComputePadding(node, cs, containerWDM).InlineSum() +
			ResolveMargins(cs, containerWDM, 0).InlineSum()
		return minContrib, maxContrib, edges
	}
	// Parallel: compute intrinsic sizes in the child's writing mode, then add
	// border/padding and margins in the child's own writing mode. The
	// contribution counts the item's scrollbars (its min/max-content
	// sizes, ComputeScrollbarsForNonAnonymous); edges, the auto minimum's
	// floor, does not: CalculateIntrinsicMinimumContribution resolves the
	// min length, and ClampIntrinsicMinSize's min_clamp_size is, against
	// ComputeBorders + ComputePadding only (grid/grid_layout_utils.cc:
	// 537-538, grid/grid_layout_algorithm.cc:787-796 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	margins := ResolveMargins(cs, childWDM, 0)
	childGeom := NodeFragmentGeometry(node, cs, childWDM)
	childSpace := NewConstraintSpaceBuilder(containerWDM, childWDM, false).
		SetInlineAutoBehavior(AutoSizeBehaviorStretchImplicit).
		SetOrthogonalFallbackInlineSize(orthogonalFallbackSize(childWDM, ctx)).
		SetOrthogonalFallbackBlockSize(space.OrthogonalFallbackBlockSize).
		SetAvailableSize(LogicalSize{InlineSize: space.AvailableSize.InlineSize.Float64(), BlockSize: areaBlockSize}).
		SetPercentageResolutionSize(LogicalSize{InlineSize: Indefinite, BlockSize: areaBlockSize}).
		SetPercentageResolutionInlineSize(space.PercentageResolutionInlineSize).
		Build()
	mm := ComputeMinMaxSizes(ctx, node, childSpace)
	edges = childGeom.Border.InlineSum() + childGeom.Padding.InlineSum() + margins.InlineSum()
	contribEdges := childGeom.InlineBorderPadding() + margins.InlineSum()
	return mm.MinContent + contribEdges, mm.MaxContent + contribEdges, edges
}

// measureGridMinMax computes a grid container's min/max-content inline
// sizes (GridLayoutAlgorithm.ComputeMinMaxSizes).
func measureGridMinMax(node *LayoutInputNode, ctx *LayoutContext, space ConstraintSpace) MinMaxSizes {
	style := node.Style()
	if style == nil {
		return MinMaxSizes{}
	}
	return NewGridLayoutAlgorithm(ctx, node, space).ComputeMinMaxSizes()
}

// resolveFlexBasisForIntrinsic resolves a flex item's flex-basis to a definite
// content-box value for use in the container's intrinsic sizing algorithm
// (CSS Flexbox §9.9.1). Returns the resolved basis and whether the basis is
// content-dependent (i.e., "content" keyword or "auto" with no explicit main size).
func resolveFlexBasisForIntrinsic(
	childStyle *css.Style,
	childWDM WritingDirectionMode,
	childSpace ConstraintSpace,
	childGeom FragmentGeometry,
	ctx *LayoutContext,
	child *LayoutInputNode,
) (float64, bool) {
	fbv := childStyle.GetFlexBasisValue()

	// The available main size is open here, against which `stretch` is the
	// content size.
	if fbv.IsContent || isStretch(childStyle, "flex-basis") {
		return 0, true
	}

	if fbv.IsAuto {
		if explicit, ok := ResolveInlineSize(childStyle, childWDM, childSpace, childGeom); ok {
			return explicit.Float64(), false
		}
		return 0, true
	}

	if fbv.IsPercent {
		return 0, true
	}
	basis := fbv.Length
	if fbv.IsCalc {
		resolved, ok := childStyle.EvalMathWithBase(fbv.CalcExpr, 0)
		if !ok {
			return 0, true
		}
		basis = resolved
	}
	// A length basis is a size under box-sizing, as a width is: the flex
	// base size is content-box, floored at zero
	// (ResolveInlineLengthInternal, length_utils.cc:104-107 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	return applyBoxSizingInline(childStyle, childGeom, basis), false
}

// measureBlockMinMax computes min/max content sizes for a node with
// block-level children by taking the maximum of each child's sizes.
//
// hasPercentLogicalWidth reports whether the node's logical inline-size
// is a percentage (including calc() expressions containing a % term).
// Mirrors Blink's Style().LogicalWidth().HasPercent() check.
func hasPercentLogicalWidth(style *css.Style, wdm WritingDirectionMode) bool {
	prop := "width"
	if wdm.IsVertical() {
		prop = "height"
	}
	return propertyHasPercent(style, prop)
}

// propertyHasPercent reports whether style's value for prop is a percentage
// (including calc() expressions containing a % term). Mirrors Blink's
// Length::HasPercent.
func propertyHasPercent(style *css.Style, prop string) bool {
	val, ok := style.Get(prop)
	return ok && valueHasPercent(val)
}

// hasPercentOrStretch reports whether the size property prop, or its min or
// max, depends on the size of the containing block: a percentage (or a math
// function with one) or `stretch` (Length::HasPercentOrStretch,
// platform/geometry/length.cc @ feb46ee808abee961e9321277b70b55697d3f8ad).
func hasPercentOrStretch(style *css.Style, prop string) bool {
	for _, p := range []string{prop, "min-" + prop, "max-" + prop} {
		if val, _ := style.Get(p); val == "stretch" || valueHasPercent(val) {
			return true
		}
	}
	return false
}

// valueHasPercent reports whether a <length-percentage> value is a
// percentage or a math function with a percentage term.
func valueHasPercent(val string) bool {
	val = strings.TrimSpace(val)
	if strings.HasSuffix(val, "%") {
		if _, ok := css.ParsePercentage(val); ok {
			return true
		}
	}
	if css.IsMathFunctionWithPercent(val) {
		return true
	}
	return false
}

// resolveNodeBlockSizeForPercent resolves a node's own definite content
// block-size for descendant percentage resolution during intrinsic sizing,
// or Indefinite when none. This allows children with percentage heights
// (e.g., img { height: 100% }) to resolve against the containing block's
// height. Shared by measureInlineMinMax, measureBlockMinMax, and the multicol
// spanner walk.
//
// The percentage resolution inline-size is passed to ComputeFragmentGeometry
// so percent padding (which resolves against the containing block's
// inline-size per CSS 2.1 §8.4) is subtracted from the node's resolved
// block-size when box-sizing:border-box. Without this, padding:100% on a
// border-box element under intrinsic sizing leaks into the resolved content
// block-size, miscomputing descendants' percentage heights.
func resolveNodeBlockSizeForPercent(node *LayoutInputNode, space ConstraintSpace) float64 {
	_, pct := nodeChildBlockSizes(node, space)
	return pct
}

// nodeChildBlockSizes returns a node's content block sizes for its
// children during intrinsic sizing: avail, what its min/max algorithm's
// ChildAvailableSize() carries to an orthogonal child — a block size fixed
// by the space, or its own definite one clamped by its min and max block
// sizes, Indefinite when auto (the orthogonal child then falls back to the
// ICB; CalculateInitialFragmentGeometry with is_intrinsic,
// length_utils.cc:1739-1744; ComputeInitialBlockSizeForFragment, :929-941)
// — and pct, the size descendants' percentages resolve against: avail when
// definite (PercentageSizeForChild from CalculateChildPercentageSize,
// :1810-1828 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), else the
// space's percentage block size, which can be an ancestor's.
func nodeChildBlockSizes(node *LayoutInputNode, space ConstraintSpace) (avail, pct float64) {
	nodeStyle := node.Style()
	if nodeStyle == nil {
		return Indefinite, Indefinite
	}
	wdm := space.WritingDirection
	nodeGeom := NodeFragmentGeometry(node, nodeStyle, wdm, space.PercentageResolutionInlineSize)
	fixed := float64(Indefinite)
	if space.IsFixedBlockSize && !space.IsFixedBlockSizeIndefinite &&
		space.AvailableSize.BlockSize.Float64() >= 0 {
		// Parent algorithm (OOF, flex) fixed the block-size via IsFixedBlockSize.
		// The fixed available block-size IS the node's used block-size and
		// supersedes the containing block's PercentageResolutionSize.BlockSize
		// for descendant percentage resolution. Without this, an abspos with
		// top/bottom-derived block-size would propagate the CB's height
		// (CSS 2.1 §10.5 says percentages resolve against the abspos's own
		// height once it is definite).
		fixed = max(0, space.AvailableSize.BlockSize.Float64()-nodeGeom.BlockBorderPadding())
	}
	avail = fixed
	if bs, ok := ResolveBlockSize(nodeStyle, wdm, space, nodeGeom); ok && avail == Indefinite {
		bp := nodeGeom.BlockBorderPadding()
		avail = clampDefiniteBorderBoxBlock(nodeStyle, wdm, space, nodeGeom, bs.Float64()+bp) - bp
	}
	if avail != Indefinite {
		return avail, avail
	}
	if pctBlock := space.PercentageResolutionSize.BlockSize.Float64(); pctBlock >= 0 {
		// Parent provided a definite block percentage resolution size
		// (e.g., from a flex item's explicit cross-size). Propagate it.
		// Zero is DEFINITE per the ConstraintSpace convention — the builder
		// defaults this field to Indefinite (-1) and IsBlockSizeIndefinite()
		// tests < 0 (constraint_space.go) — so a 0 here was explicitly
		// provided and percentage heights must resolve to 0 against it,
		// not fall back to intrinsic sizing.
		return Indefinite, pctBlock
	}
	return Indefinite, Indefinite
}

// buildParallelChildMinMaxSpace builds the constraint space for a parallel
// (non-orthogonal) child during intrinsic min/max measurement. Its
// percentage-resolution inline-size is indefinite, as Blink's
// MinMaxConstraintSpaceBuilder makes it (constraint_space_builder.h:722-764
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the child's percentage
// inline lengths resolve per ResolveInlineLengthInternal's indefinite rule.
// When the node has a definite content block-size, it is threaded as both
// the available and percentage-resolution block-size so percentage-height
// descendants (and aspect-ratio transfer) resolve against it
// (SetAvailableBlockSize, SetPercentageResolutionBlockSize,
// block_layout_algorithm.cc:459-464). isNewFC marks children that establish
// an independent formatting context (e.g. column-span:all spanners). Shared
// by measureBlockMinMax and the multicol spanner walk.
func buildParallelChildMinMaxSpace(space ConstraintSpace, childWDM WritingDirectionMode, ctx *LayoutContext, nodeBlockSize float64, isNewFC bool) ConstraintSpace {
	csBuilder := NewConstraintSpaceBuilder(space.WritingDirection, childWDM, isNewFC).
		SetInlineAutoBehavior(AutoSizeBehaviorStretchImplicit).
		SetOrthogonalFallbackInlineSize(orthogonalFallbackSize(childWDM, ctx)).
		SetOrthogonalFallbackBlockSize(space.OrthogonalFallbackBlockSize).
		SetAvailableSize(geomLogicalToOld(space.AvailableSize)).
		SetPercentageResolutionInlineSize(space.PercentageResolutionInlineSize).
		SetPercentageResolutionSize(LogicalSize{InlineSize: Indefinite, BlockSize: nodeBlockSize})
	if nodeBlockSize != Indefinite {
		// Definite block-size: also the available block-size.
		csBuilder.SetAvailableSize(LogicalSize{
			InlineSize: space.AvailableSize.InlineSize.Float64(),
			BlockSize:  nodeBlockSize,
		})
	}
	return csBuilder.Build()
}

// Floats are handled specially: multiple same-side floats placed side-by-side
// contribute their SUMMED inline sizes to max-content (since at max-content
// width, all floats fit beside each other). Min-content = max single float
// inline size (floats can always stack when width is insufficient).
//
// input.isInColumnBfc excludes valid column-span:all children from the
// measurement — set when measuring a multicol container's column content,
// whose spanners are encompassed separately (measureMulticolMinMax). Mirrors
// BlockLayoutAlgorithm::ComputeMinMaxSizes skipping `child.IsColumnSpanAll()
// && GetConstraintSpace().IsInColumnBfc()` (block_layout_algorithm.cc:418-419
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The bit propagates to child
// contribution measurements unless the child prevents spanner descendants
// (new FC, nested spanner, table internals, transforms — the same ancestry
// gate layout-time spanner detection uses), matching Blink's constraint-space
// inheritance + IsColumnSpanAll tree validity.
func measureBlockMinMax(node *LayoutInputNode, ctx *LayoutContext, space ConstraintSpace, input minMaxSizesInput) MinMaxSizes {
	var result MinMaxSizes

	// Children's logical float and clear resolve against this block's
	// direction (child_style.Clear(Style()), child_style.Floating(Style()),
	// block_layout_algorithm.cc:430, :507 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	cbDirection := node.Style().GetDirection()

	availBlockSize, nodeBlockSize := nodeChildBlockSizes(node, space)

	// Accumulate float inline sizes by side for max-content computation.
	// Mirrors Blink's NGBlockLayoutAlgorithm::ComputeMinMaxSizes: at max-content
	// width, same-side floats are placed side-by-side, so their total inline
	// size = sum of individual sizes. The floats before an anonymous block count
	// too (block_layout_algorithm.cc:394-395 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	floatStartMaxSum := input.floatLeftInlineSize // inline-start (left) floats
	floatEndMaxSum := input.floatRightInlineSize  // inline-end (right) floats

	for _, child := range node.Children() {
		if child.IsText() {
			continue
		}
		childStyle := child.Style()
		if childStyle == nil {
			continue
		}

		// Out-of-flow children (position:absolute or position:fixed) are
		// removed from the normal flow and must NOT contribute to min/max
		// intrinsic sizing. CSS 2.1 §9.3: positioned elements don't
		// participate in the flow. Mirrors Blink's LayoutBox::ComputeIntrinsicLogicalWidths
		// which skips out-of-flow children.
		childPos := childStyle.GetPosition()
		if childPos == css.PositionAbsolute || childPos == css.PositionFixed {
			continue
		}

		// Valid column-span:all children of a multicol container are not
		// column content (block_layout_algorithm.cc:418-419, see doc comment).
		if input.isInColumnBfc && isColumnSpanAll(child) {
			continue
		}

		// Propagate the column-BFC bit so spanners nested in non-FC
		// wrappers are excluded at every depth, mirroring Blink's
		// constraint-space inheritance of is_in_column_bfc. The bit dies
		// where the child could not host a valid spanner descendant
		// (shouldPreventColumnSpannerDescendants: new FC, spanner itself,
		// table internals, transforms — layout_box.cc:3003 analogue).
		childInput := minMaxSizesInput{isInColumnBfc: input.isInColumnBfc && !shouldPreventColumnSpannerDescendants(child)}
		if isAnonymousBlockFlow(child) {
			// The floats of the open row are beside its lines
			// (block_layout_algorithm.cc:436-441 @
			// feb46ee808abee961e9321277b70b55697d3f8ad).
			childInput.floatLeftInlineSize = floatStartMaxSum
			childInput.floatRightInlineSize = floatEndMaxSum
		}
		childMin, childMax := childInlineContribution(ctx, child, space, availBlockSize, nodeBlockSize, childInput)
		result.MinContent = math.Max(result.MinContent, childMin)

		floatType := childStyle.Floating(cbDirection)
		if floatType != css.FloatNone {
			flushFloatRowForClear(childStyle.Clear(cbDirection), &floatStartMaxSum, &floatEndMaxSum, &result.MaxContent)

			// A float that negative margins move outside the content area does
			// not affect the content size (block_layout_algorithm.cc:487-495 @
			// feb46ee808abee961e9321277b70b55697d3f8ad).
			floatInlineSize := math.Max(childMax, 0)
			if floatType == css.FloatLeft {
				floatStartMaxSum += floatInlineSize
			} else {
				floatEndMaxSum += floatInlineSize
			}
			continue
		}

		// Any other child ends the open float row
		// (block_layout_algorithm.cc:540-545 @
		// feb46ee808abee961e9321277b70b55697d3f8ad). Not ported: before that, a
		// new formatting context goes beside the floats (child_is_new_fc,
		// :499-524), so with one this max-content size is too small.
		flushFloatRowForClear(css.ClearBoth, &floatStartMaxSum, &floatEndMaxSum, &result.MaxContent)
		result.MaxContent = math.Max(result.MaxContent, childMax)
	}

	// Incorporate accumulated float sizes into max-content.
	// Start-side and end-side floats are on opposite sides, so they add.
	// Multiple same-side floats are placed side-by-side → sum.
	flushFloatRowForClear(css.ClearBoth, &floatStartMaxSum, &floatEndMaxSum, &result.MaxContent)

	return result
}

// childInlineContribution returns child's min/max-content contribution to
// its parent's inline size. An orthogonal child is laid out and its
// block-size taken (Blink's NGOrthogonalWritingModeRootInlineSize); a
// parallel child contributes its content sizes plus inline border, padding
// and margins. nodeBlockSize is the parent's definite block-size, so the
// child can resolve percentage heights against it (e.g. img { height: 100% }
// inside a div with height: 100px). Mirrors
// ComputeMinAndMaxContentContribution plus the ComputeMarginsFor inline sum
// that Blink's block and inline min/max algorithms add to it.
func childInlineContribution(ctx *LayoutContext, child *LayoutInputNode, space ConstraintSpace, availBlockSize, nodeBlockSize float64, input minMaxSizesInput) (min, max float64) {
	childStyle := child.Style()
	parentWDM := space.WritingDirection
	childWDM := NewWritingDirectionMode(childStyle)
	if parentWDM.IsOrthogonalTo(childWDM) {
		// The block's own available and percentage block size
		// (MinMaxConstraintSpaceBuilder with ChildAvailableSize() and
		// PercentageSizeForChild(), block_layout_algorithm.cc:459-462 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return measureOrthogonalChild(child, childStyle, childWDM, parentWDM, ctx, space, availBlockSize, nodeBlockSize)
	}
	childSpace := buildParallelChildMinMaxSpace(space, childWDM, ctx, nodeBlockSize, false)
	childMM := computeMinMaxSizesImpl(ctx, child, childSpace, input)
	extra := NodeFragmentGeometry(child, childStyle, childWDM).InlineBorderPadding() +
		ResolveMargins(childStyle, childWDM, 0).InlineSum()
	return childMM.MinContent + extra, childMM.MaxContent + extra
}

// measureOrthogonalChild returns an orthogonal child's min-content and
// max-content contribution to its parent's inline size, margins included
// (resolved against 0, as percentage margins are while sizing). They are
// equal: its block size laid out once (orthogonalFlowRootContribution).
func measureOrthogonalChild(
	child *LayoutInputNode,
	childStyle *css.Style,
	childWDM, parentWDM WritingDirectionMode,
	ctx *LayoutContext,
	space ConstraintSpace,
	availBlock, pctBlock float64,
) (minContrib, maxContrib float64) {
	contribution := orthogonalFlowRootContribution(ctx, child, childWDM, space,
		availBlock, pctBlock, space.OrthogonalFallbackBlockSize)
	contribution += ResolveMargins(childStyle, parentWDM, 0).InlineSum()
	return contribution, contribution
}

// orthogonalFlowRootContribution is an orthogonal flow root's min-content
// and max-content contribution to its parent's inline size, which are
// equal: its border-box block size, laid out once in a space built from
// the parent's (BlockNode::ComputeMinMaxSizes for an orthogonal flow root,
// block_node.cc:981-1008; MinMaxConstraintSpaceBuilder, as LineBreaker and
// GridLayoutAlgorithm's BlockContributionSize build it, inline/
// line_breaker.cc:3182-3194, grid_layout_algorithm.cc:662-715 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). availBlock, the parent's
// available block size, is the child's available inline size (the
// orthogonal fallback when indefinite); fallbackBlock the orthogonal
// fallback block size its descendants inherit. Only the parent's percentage
// block size carries over, as the child's percentage inline size. Margins
// are not included. The layout stores nothing on the box, and its result is
// cached per space, which also detects cycles: on one, the orthogonal
// fallback size stands in.
func orthogonalFlowRootContribution(ctx *LayoutContext, node *LayoutInputNode, childWDM WritingDirectionMode, parentSpace ConstraintSpace, availBlock, pctBlock, fallbackBlock float64) float64 {
	contribution, _ := orthogonalFlowRootMeasure(ctx, node, childWDM, parentSpace, availBlock, pctBlock, fallbackBlock)
	return contribution
}

// orthogonalFlowRootMeasure is orthogonalFlowRootContribution with the
// layout it was measured from (nil on a cycle, when the orthogonal fallback
// size stands in), so a grid can read the item's baselines from it as
// BlockContributionSize does (grid_layout_algorithm.cc:705-714 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func orthogonalFlowRootMeasure(ctx *LayoutContext, node *LayoutInputNode, childWDM WritingDirectionMode, parentSpace ConstraintSpace, availBlock, pctBlock, fallbackBlock float64) (float64, *LayoutResult) {
	fallback := orthogonalFallbackSize(childWDM, ctx)
	if ctx.IsOrthogonalComputing(node) {
		return fallback, nil
	}
	key := orthogonalContributionSpace{availBlock, fallback, fallbackBlock, pctBlock}
	if c, ok := ctx.orthogonalContributions[node]; ok && c.space == key {
		return c.contribution, c.result
	}
	space := NewConstraintSpaceBuilder(parentSpace.WritingDirection, childWDM, true).
		SetOrthogonalFallbackInlineSize(fallback).
		SetOrthogonalFallbackBlockSize(fallbackBlock).
		SetAvailableSize(LogicalSize{InlineSize: Indefinite, BlockSize: availBlock}).
		// MinMaxConstraintSpaceBuilder::SetPercentageResolutionBlockSize,
		// constraint_space_builder.h:743-745 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. The percentage inline
		// size is indefinite in the parent's writing mode, so the child's
		// percentage padding and margins resolve against 0 (ComputePadding,
		// length_utils.cc:1527-1541 @ same SHA): the builder's
		// PercentageResolutionInlineSize.
		SetPercentageResolutionSize(LogicalSize{InlineSize: Indefinite, BlockSize: pctBlock}).
		Build()
	ctx.SetOrthogonalComputing(node, true)
	enableSideEffects := ctx.DisableLayoutSideEffects()
	result := layoutElement(ctx, node, space)
	enableSideEffects()
	ctx.SetOrthogonalComputing(node, false)
	contribution := NewLogicalFragment(parentSpace.WritingDirection, result.Fragment).InlineSize()
	if ctx.orthogonalContributions == nil {
		ctx.orthogonalContributions = map[*LayoutInputNode]orthogonalContribution{}
	}
	ctx.orthogonalContributions[node] = orthogonalContribution{key, contribution, result}
	return contribution, result
}

// intrinsicContainerBlockGeometry is a container's geometry while it is
// intrinsically sized: its edges and its initial border-box block size
// (resolveInitialBorderBoxBlockSize, which needs no inline size) clamped by
// min/max-block-size as CalculateInitialFragmentGeometry clamps it, with its
// definite content block size if it has one.
func intrinsicContainerBlockGeometry(node *LayoutInputNode, wdm WritingDirectionMode, space ConstraintSpace) (geom FragmentGeometry, explicit float64, has bool) {
	style := node.Style()
	geom = NodeFragmentGeometry(node, style, wdm, space.PercentageResolutionInlineSize)
	geom.BorderBoxSize.BlockSize = clampDefiniteBorderBoxBlock(style, wdm, space, geom,
		resolveInitialBorderBoxBlockSize(style, wdm, space, geom, logicalBlockSizeValue(style, wdm)))
	explicit, has = explicitContentBlockSize(geom.BorderBoxSize.BlockSize, geom.BlockBorderPadding())
	return geom, explicit, has
}

// lazyOrthogonalSizes computes a container's orthogonal available and
// fallback block sizes (orthogonalChildBlockSizes) once, on first use.
type lazyOrthogonalSizes struct {
	ctx                 *LayoutContext
	node                *LayoutInputNode
	wdm                 WritingDirectionMode
	space               ConstraintSpace
	done                bool
	available, fallback float64
}

func newLazyOrthogonalSizes(ctx *LayoutContext, node *LayoutInputNode, wdm WritingDirectionMode, space ConstraintSpace) *lazyOrthogonalSizes {
	return &lazyOrthogonalSizes{ctx: ctx, node: node, wdm: wdm, space: space}
}

func (l *lazyOrthogonalSizes) compute() {
	if !l.done {
		geom, explicit, has := intrinsicContainerBlockGeometry(l.node, l.wdm, l.space)
		l.available, l.fallback = orthogonalChildBlockSizes(l.ctx, l.node.Style(), l.wdm, l.space, geom, has, explicit)
		l.done = true
	}
}

// Available is the available block size an orthogonal atomic takes as its
// available inline size.
func (l *lazyOrthogonalSizes) Available() float64 {
	l.compute()
	return l.available
}

// Fallback is the fallback block size an atomic's descendants inherit.
func (l *lazyOrthogonalSizes) Fallback() float64 {
	l.compute()
	return l.fallback
}
