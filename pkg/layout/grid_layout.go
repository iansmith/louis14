package layout

import (
	"math"
	"slices"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
)

// GridLayoutAlgorithm implements the CSS Grid Layout Module Level 1.
// It resolves grid tracks, places items, sizes tracks, and positions items.
type GridLayoutAlgorithm struct {
	ctx   *LayoutContext
	node  *LayoutInputNode
	style *css.Style
	space ConstraintSpace

	// gridAvailableSize is the content-box size the tracks are sized in,
	// Indefinite in an axis without one, and gridMinAvailableBlockSize the
	// definite min block size, which auto rows stretch into without one
	// (grid_available_size_ and grid_min_available_size_,
	// grid_layout_algorithm.h:259-260 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :238-239 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Set by computeGridGeometry
	// and ComputeMinMaxSizes.
	gridAvailableSize         LogicalSize
	gridMinAvailableBlockSize float64
}

// NewGridLayoutAlgorithm creates a grid layout algorithm for the given node.
func NewGridLayoutAlgorithm(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace) *GridLayoutAlgorithm {
	return &GridLayoutAlgorithm{
		ctx:   ctx,
		node:  node,
		style: node.Style(),
		space: space,
	}
}

// gridItem represents a grid item with its placement info and layout result.
type gridItem struct {
	node     *LayoutInputNode
	style    *css.Style
	colStart int // 0-indexed column start (-1 if auto)
	colEnd   int // 0-indexed column end (exclusive, -1 if auto)
	rowStart int // 0-indexed row start (-1 if auto)
	rowEnd   int // 0-indexed row end (exclusive, -1 if auto)
	// Span counts requested by the item via `grid-column/row: span N` when the
	// start is auto. Auto-placement (CSS Grid 2 §8.5) consumes these to size
	// the item as it slots into the grid. Default 1 when the item declared no
	// span (or when the span resolved into explicit start/end already).
	colSpan int
	rowSpan int
	result  *LayoutResult
	// availableBlockSize is the available and percentage block size result
	// was laid out with at the item's columns (the grid's definite content
	// block size, or Indefinite), or fallbackSizeLayout; an item laid out in
	// its grid area (itemAreaSpaceBuilder) does not read it.
	availableBlockSize float64
	// measuredInlineSize is the size of the columns result was laid out at
	// (what stands in for it in layoutItemAtFallbackSize);
	// NaN for a layout that was not at a size of its columns.
	measuredInlineSize float64
	wdm                WritingDirectionMode
	margins            LogicalEdges
	// columns and rows are the item's alignment in each axis
	// (gridItemAxisData), resolved when the item is collected.
	columns, rows gridItemAxisData
	// itemWDM is the item's own writing direction (wdm is the grid's).
	itemWDM WritingDirectionMode
	// subgrid is the item's own grid when it is a subgrid, else nil.
	subgrid *gridSizingNode
	// ownItem is set for an item of a subgrid that takes part in sizing the
	// tracks of a grid above it (GridItemData::is_subgridded_to_parent_grid):
	// the item as its own grid, parent, holds it. The lines and axis data here
	// are in the tracks and axes of the grid being sized.
	ownItem *gridItem
	parent  *gridSizingNode
	// centralBaseline: the item's own grid has a central font baseline, not an
	// alphabetic one (GridItemData::parent_grid_font_baseline), for a
	// synthesized baseline.
	centralBaseline bool
	// isSizingDependentOnBlockSize: the item's contribution to the columns of
	// the grid being sized was measured in the block size of its area
	// (GridItemData::is_sizing_dependent_on_block_size, grid_item.h:280 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	isSizingDependentOnBlockSize bool
}

// Layout performs CSS Grid layout: it sizes and places the grid, or resumes
// one from its break token, then sizes this fragment. Mirrors
// GridLayoutAlgorithm::LayoutInternal (grid_layout_algorithm.cc:68-260 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :66-255 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: the scroll
// container's inflow bounds and gap decorations.
func (gla *GridLayoutAlgorithm) Layout() *LayoutResult {
	wdm := gla.space.WritingDirection
	geom := gla.calculateInitialFragmentGeometry()
	previousToken := gla.space.BreakToken
	// builderGeom is this fragment's geometry: fragmentation clears the
	// block-start edges of a resumed fragment and the block-end edges of one
	// that breaks. geom stays the box's declared geometry.
	builderGeom := geom
	builder := NewBoxFragmentBuilder(wdm)
	builder.SetLayoutNode(gla.node)
	builder.SetConstraintSpace(&gla.space)
	builder.SetInitialFragmentGeometry(&builderGeom)
	cloneBoxStartDecorations := SetupFragmentBuilderForFragmentation(gla.space, gla.node, previousToken, builder)
	if gla.node.IsMonolithic(gla.space.IsOrthogonalWritingModeRoot) {
		builder.SetIsMonolithic(true)
	}
	builder.SetChildAvailableSize(CalculateChildAvailableSize(gla.space, gla.node, geom))

	// Resolve container sizes.
	contentInlineSize := max(0, geom.BorderBoxSize.InlineSize-geom.InlineBorderPadding())
	explicitBlockSize, hasExplicitBlock := explicitContentBlockSize(geom.BorderBoxSize.BlockSize, geom.BlockBorderPadding())

	// A grid resumed after a break takes its items, its tracks and what the
	// fragments before placed from its break token: nothing is sized again
	// (:76-95, :117-133 @ feb46ee808abee961e9321277b70b55697d3f8ad; :74-93,
	// :115-131 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The token's data
	// is copied, as this fragment moves rows and items again.
	involved := InvolvedInBlockFragmentation(gla.space)
	resumed := previousToken.IsBreakInside()
	var data *GridBreakTokenData
	if resumed {
		data = previousToken.GridData.cloneForResume()
	} else {
		data = gla.computeGridGeometry(geom, contentInlineSize, hasExplicitBlock, explicitBlockSize)
	}
	previousOffsetInStitchedContainer := data.OffsetInStitchedContainer

	// In a fragmentation context the first fragment only records where the
	// items go; every fragment then places the part of them it holds
	// (:114-159 @ feb46ee808abee961e9321277b70b55697d3f8ad; :112-157 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if involved {
		if !resumed {
			data.RowOffsetAdjustments = make([]float64, len(data.GridLayoutSubtree.rows.offsets)+1)
			gla.PlaceGridItems(builder, geom, data, true)
			// Every fragment lays its items out again: their unfragmented
			// layouts are not read past this point, and the break token
			// that carries the items need not keep them alive.
			for _, item := range data.GridItems {
				item.result = nil
			}
		}
		gla.PlaceGridItemsForFragmentation(builder, geom, data)
	} else {
		gla.PlaceGridItems(builder, geom, data, false)
	}

	// The block size of all the fragments together
	// (ComputeBlockSizeForFragment, :165-167 @
	// feb46ee808abee961e9321277b70b55697d3f8ad): the explicit one, else the
	// intrinsic one, which rows expanded or pushed to the next fragmentainer
	// have grown; clamped by min/max, intrinsic keywords there resolving
	// against the intrinsic block size. Under size containment the intrinsic
	// block size is computeGridGeometry's; the generic
	// sizeContainedIntrinsicBlockSize would zero even fixed row tracks.
	// louis14 keeps both sizes content-box; the block edges, those cloned
	// by the fragments before included (Blink adds them to the intrinsic
	// block size, :89-94), are added here.
	intrinsicBlockSize := data.IntrinsicBlockSize
	finalBlockSize := intrinsicBlockSize
	// A subgrid in subgridded rows is as tall as those, which fill its area
	// (:199-212 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	if subtree := gla.space.GridLayoutSubtree; subtree == nil || !subtree.node.isSubgridded(false) {
		if hasExplicitBlock {
			finalBlockSize = explicitBlockSize
		}
		finalBlockSize = gla.clampBlockSizeAround(finalBlockSize, intrinsicBlockSize, wdm, geom)
	}
	fragmentsBorderPadding := geom.BlockBorderPadding()
	if cloneBoxStartDecorations {
		fragmentsBorderPadding += clonedEdgesOfPreviousFragments(previousToken, geom.BlockBorderPadding())
	}

	// This fragment's share of it (FinishFragmentation, :214-219 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :213-218 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with the inputs
	// BlockLayoutAlgorithm passes. The intrinsic block size it reads is,
	// with a known fragmentainer block size, what this fragment took of the
	// stitched grid plus its block-end edges (:189-197 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :187-195 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	fragmentBlockSize := finalBlockSize + fragmentsBorderPadding
	fragmentContentBlockSize := finalBlockSize
	var finish FinishFragmentationResult
	if involved {
		finishIntrinsicBlockSize := intrinsicBlockSize + fragmentsBorderPadding
		if gla.space.HasKnownFragmentainerBlockSize() {
			finishIntrinsicBlockSize = data.OffsetInStitchedContainer - previousOffsetInStitchedContainer +
				builder.BorderScrollbarPadding().BlockEnd
		}
		spaceLeft := float64(Indefinite)
		if !gla.space.IsInitialColumnBalancingPass {
			spaceLeft = FragmentainerSpaceLeft(builder, false)
		}
		finish = FinishFragmentation(FinishFragmentationInput{
			SpaceLeft:                             spaceLeft,
			FragmentainerCapacity:                 FragmentainerCapacity(builder, false),
			HasBlockFragmentation:                 gla.space.HasBlockFragmentation,
			IsColumnFragmentation:                 gla.space.BlockFragmentationType == FragmentColumn,
			IsInitialColumnBalancingPass:          gla.space.IsInitialColumnBalancingPass,
			PreviousBreakToken:                    previousToken,
			FragmentsTotalBlockSize:               fragmentBlockSize,
			IntrinsicBlockSize:                    finishIntrinsicBlockSize,
			TrailingBorderPadding:                 builder.BorderScrollbarPadding().BlockEnd,
			BlockStartBorderPadding:               geom.BorderBoxPadding().BlockStart,
			PreventBreakBeforeBlockEndDecorations: builder.ShouldCloneBoxEndDecorations(),
			FoundColumnSpanner:                    builder.FoundColumnSpanner(),
			ShouldBreakInside:                     builder.ShouldBreakInside(),
			HasInflowChildBreakInside:             builder.HasInflowChildBreakInside(),
			IsKnownToFitInFragmentainer:           builder.IsKnownToFitInFragmentainer(),
			ShouldCloneBoxEndDecorations:          builder.ShouldCloneBoxEndDecorations(),
			HasEarlyBreak:                         builder.HasEarlyBreak(),
			HasNonVisibleBlockOverflow:            clipsBlockAxisOverflow(gla.style, gla.node.DOMNode, wdm),
		})
		if finish.DisableFragmentation {
			// LayoutAlgorithm::RelayoutWithoutFragmentation
			// (layout_algorithm.h:283-291 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			return NewGridLayoutAlgorithm(gla.ctx, gla.node, gla.space.CloneWithoutFragmentation()).Layout()
		}
		fragmentBlockSize = finish.FragmentBlockSize
		if !finish.IncludeBlockEnd {
			builderGeom.ClearBorderScrollbarPaddingBlockEnd()
		}
		if finish.ClampAppealToLastResort {
			builder.ClampBreakAppeal(BreakAppealLastResort)
		}
		fragmentContentBlockSize = max(0, fragmentBlockSize-builderGeom.BlockBorderPadding())
	}
	// This fragment breaks: one of its items did, items are left for the
	// next fragmentainer, the grid is taller than the space left, or
	// monolithic content overflows the fragmentainer
	// (BoxFragmentBuilder::ShouldBreak in :2362-2364 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; DidBreakSelf and
	// ShouldBreakInside, :2611-2615 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, the latter counting
	// monolithic overflow, box_fragment_builder.h:485-505 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which in louis14 is
	// FinishFragmentation's result and not the builder's).
	shouldBreak := involved && (builder.ShouldBreakInside() || finish.DidBreakSelf || finish.MonolithicOverflow > 0)

	// The grid's own break-before and break-after are those of its first
	// and last rows (:229-232 @ feb46ee808abee961e9321277b70b55697d3f8ad;
	// :228-231 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if gla.space.ShouldPropagateChildBreakValues() {
		builder.SetInitialBreakBefore(data.RowBreakBetween[0])
		builder.SetPreviousBreakAfter(data.RowBreakBetween[len(data.RowBreakBetween)-1])
	}

	builder.SetSize(LogicalSize{
		InlineSize: geom.BorderBoxSize.InlineSize,
		BlockSize:  fragmentBlockSize,
	})
	builder.SetIntrinsicBlockSize(intrinsicBlockSize)
	builder.SetBoxData(&PhysicalBoxData{
		Margin:    ToPhysicalEdges(ResolveMargins(gla.style, wdm, gla.space.AvailableSize.InlineSize.Float64()), wdm),
		Border:    ToPhysicalEdges(builderGeom.Border, wdm),
		Padding:   ToPhysicalEdges(builderGeom.Padding, wdm),
		Scrollbar: ToPhysicalEdges(builderGeom.Scrollbar, wdm),
	})

	// The padding box of the stitched grid, in its content-box coordinates;
	// the containing block of the out-of-flow descendants this grid contains
	// unless they are placed within a grid area.
	paddingBox := gridArea{
		offset: LogicalOffset{InlineOffset: -geom.Padding.InlineStart, BlockOffset: -geom.Padding.BlockStart},
		size: LogicalSize{
			InlineSize: max(0, geom.BorderBoxSize.InlineSize-geom.Border.InlineSum()-geom.InlineScrollbarSum()),
			BlockSize:  finalBlockSize + geom.Padding.BlockSum(),
		},
	}
	tracks := data.GridLayoutSubtree
	if len(data.OofChildren) > 0 {
		gla.PlaceOutOfFlowItems(builder, geom, data, paddingBox,
			LogicalSize{InlineSize: contentInlineSize, BlockSize: finalBlockSize}, !shouldBreak)
	}

	// Lay out the out-of-flow children. Mirrors the OutOfFlowLayoutPart
	// run of Blink's BoxFragmentBuilder::HandleOofsAndSpecialDescendants
	// (box_fragment_builder.cc:660-671, called at the end of
	// GridLayoutAlgorithm::Layout @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
	// with a candidate placed within a grid area contained by that area
	// (GetContainingBlockInfo, out_of_flow_layout_part.cc:798-834, :902-906
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// The part works on this fragment's padding box. In a fragmentation
	// context it hands the candidates on to the fragmentainer, where the
	// grid area is not read: such a box is contained by the padding box.
	var propagatedOOF []OutOfFlowCandidate
	if builder.NeedsOutOfFlowLayoutPart() {
		fragmentPaddingBoxSize := LogicalSize{
			InlineSize: paddingBox.size.InlineSize,
			BlockSize:  fragmentContentBlockSize + builderGeom.Padding.BlockSum(),
		}
		part := NewOutOfFlowLayoutPart(gla.ctx, builder, gla.space, fragmentPaddingBoxSize, builderGeom.Padding,
			previousConsumedContentBlockSize(gla.space, geom.BorderBoxPadding().BlockStart))
		part.gridAreaContainingBlock = func(candidate OutOfFlowCandidate) (LogicalSize, LogicalOffset, bool) {
			style := candidate.Node.Style()
			if !isPlacedWithinGridArea(style) {
				return LogicalSize{}, LogicalOffset{}, false
			}
			area := tracks.ComputeOutOfFlowItemContainingRect(style, paddingBox)
			return area.size, area.offset, true
		}
		propagatedOOF = part.Run()
	}

	result := builder.Build()
	if len(propagatedOOF) > 0 {
		result.PropagatedOOFCandidates = propagatedOOF
	}

	// The outgoing break token (BoxFragmentBuilder::ToBoxFragment →
	// BlockBreakToken::Create, box_fragment_builder.cc:707-711 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), carrying the grid's data
	// for the next fragment (SetBreakTokenData, :243-252 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :242-251 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink sets the data in a
	// space with block fragmentation; louis14 on every token, so that a
	// grid resumed from a break inside always finds it.
	if shouldBreak {
		consumed := finish.ConsumedBlockSize
		if !gla.space.HasBlockFragmentation {
			consumed = previouslyConsumedBlockSize(previousToken) + fragmentBlockSize
		}
		token := &BlockBreakToken{
			Node:               gla.node,
			ConsumedBlockSize:  layoutunit.FromFloat64Round(consumed),
			SequenceNumber:     sequenceNumberAfter(previousToken),
			ChildBreakTokens:   builder.ChildBreakTokens(),
			HasSeenAllChildren: builder.HasSeenAllChildren(),
			IsAtBlockEnd:       finish.IsAtBlockEnd,
			MonolithicOverflow: finish.MonolithicOverflow,
			GridData:           data,
		}
		result.BreakToken = token
		if finish.DidBreakSelf {
			result.DidBreakSelf = true
			result.MinSpaceShortage = MinPositiveSpaceShortage(result.MinSpaceShortage, finish.SpaceShortage)
		}
	}
	builder.AdjustSpaceShortageForBreakAvoidRoot(gla.ctx, result)
	return result
}

// computeGridGeometry places the grid's items, sizes its tracks and lays
// the items out in their final grid areas: all that a grid computes once,
// whatever the number of its fragments. The result holds the items, the
// track geometry, the rows' intrinsic block size (content-box; Blink's
// includes the border and padding) and the out-of-flow children. Mirrors
// GridLayoutAlgorithm::ComputeGridGeometry (grid_layout_algorithm.cc:358-530
// @ feb46ee808abee961e9321277b70b55697d3f8ad; :350-506 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 also lays the items out
// here, which Blink's PlaceGridItems does (:1610 and :1849 at those
// commits), so that PlaceGridItems only positions them.
func (gla *GridLayoutAlgorithm) computeGridGeometry(geom FragmentGeometry, contentInlineSize float64, hasExplicitBlock bool, explicitBlockSize float64) *GridBreakTokenData {
	wdm := gla.space.WritingDirection
	gla.setGridAvailableSize(geom, contentInlineSize)
	if subtree := gla.space.GridLayoutSubtree; subtree != nil {
		return subtree.gridGeometry(gla)
	}

	tree := gla.buildGridSizingTree(false)
	root := tree.at(0)
	// Layout keeps one column in a grid with no column at all, as before
	// buildGridSizingTree stopped synthesizing one for its intrinsic size.
	// Blink has none there; dropping it from layout is out of this scope.
	if len(root.colTracks) == 0 {
		root.colTracks = gla.extendTracks(root.colTracks, 1, gla.implicitTrack(true))
	}
	layoutData := root.layoutData
	columns, rows := &layoutData.columns, &layoutData.rows

	// Size containment sizes only the container as if empty: its columns
	// and rows still size from its items. With an indefinite block size, the
	// block size its contained one resolves to is the rows' available size
	// from the start (GridLayoutAlgorithm's constructor,
	// grid_layout_algorithm.cc:41-55 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if !hasExplicitBlock {
		explicitBlockSize = Indefinite
	}
	containedIntrinsicBlockSize := Indefinite
	if gla.style != nil && gla.style.ShouldApplySizeContainment() {
		containedIntrinsicBlockSize = gla.computeIntrinsicBlockSizeIgnoringChildren(root)
		if !hasExplicitBlock {
			gla.gridAvailableSize.BlockSize = gla.clampBlockSize(containedIntrinsicBlockSize, wdm, geom)
		}
	}

	if root.hasSubgrids() {
		return gla.computeGridGeometryWithSubgrids(&tree, geom, explicitBlockSize, containedIntrinsicBlockSize)
	}

	// The first pass (:433-439 @ feb46ee808abee961e9321277b70b55697d3f8ad;
	// :425-431 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Between the two
	// axes the items are laid out at their columns, for the rows to size
	// from.
	rowContribution := gla.layoutRowContribution(layoutData)
	gla.initializeTrackSizes(root, true)
	gla.initializeTrackSizes(root, false)
	gla.completeColumnSizing(root, root.colSizing, gridSizingLayout)
	gla.layoutItemsAtColumns(root)
	gla.completeRowSizing(root, rowContribution)

	// The rows' intrinsic block size is their first pass's span
	// (CalculateIntrinsicBlockSize after the first pass, :433-435), and the
	// block size it resolves to is what the rows are aligned in and sized
	// again in (:443-477 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	rowsIntrinsicBlockSize, resolvedBlockSize := gla.resolveBlockSizes(rows, geom, explicitBlockSize, containedIntrinsicBlockSize)

	// The additional pass (:443-487 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), when the block size is a new
	// one and the rows depend on the available size
	// (NeedsAdditionalLayoutPass, grid_layout_utils.cc), or, whatever the
	// block size, when the column contribution of an item that depends on its
	// rows (gridItemDependsOnRows) changes against the first-pass ones
	// (MayChangeBlockSizeDependentGridItemContributions, :1146-1162): the
	// columns are sized again against those rows, then the rows again, at
	// the resolved block size (:480-487).
	hasNewBlockSize := gla.resolvesToNewBlockSize(geom, resolvedBlockSize)
	needsAdditionalPass := hasNewBlockSize && gla.rowsDependOnAvailableSize(root.rowTracks)
	if sizing := gla.remeasureBlockSizeDependentItems(root.colSizing, rows); sizing != nil {
		if gla.completeColumnSizing(root, sizing, gridSizingLayout) {
			gla.layoutItemsAtColumns(root)
			needsAdditionalPass = true
		}
	}
	if needsAdditionalPass {
		gla.gridAvailableSize.BlockSize = resolvedBlockSize
		// Without a new block size the row gap is resolved already.
		if hasNewBlockSize {
			gla.initializeTrackSizes(root, false)
		}
		gla.completeRowSizing(root, rowContribution)
	}
	// The rows were last sized in the block size gridAvailableSize holds.
	if InvolvedInBlockFragmentation(gla.space) {
		rows.trackSizes = newGridTrackSizes(root.rowTracks, gla.gridAvailableSize.BlockSize)
	}

	// Re-layout items that have percentage heights or need stretching, in
	// their grid area.
	for _, item := range root.items {
		gla.layoutInItemArea(item, layoutData)
	}

	// The tracks' offsets, once their sizes are final. Rows align in the
	// resolved block size (:461-477 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as the columns in the
	// inline size.
	justifyContent, _ := gla.style.Get("justify-content")
	alignContent, _ := gla.style.Get("align-content")
	columns.finalizeSetsGeometry(contentInlineSize, justifyContent)
	rows.finalizeSetsGeometry(resolvedBlockSize, alignContent)
	// The tracks' shared baselines, from the items' final layout
	// (CompleteFinalBaselineAlignment, :1381 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :1334-1340 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	root.computeBaselines(true)
	root.computeBaselines(false)

	return &GridBreakTokenData{
		GridItems:          root.items,
		GridLayoutSubtree:  layoutData,
		IntrinsicBlockSize: rowsIntrinsicBlockSize,
		OofChildren:        root.oofChildren,
	}
}

// resolveBlockSizes is the grid's intrinsic block size, that of its rows
// unless containedIntrinsicBlockSize gives one, and the block size it resolves
// to: explicitBlockSize if there is one, clamped. Each is Indefinite when there
// is none.
func (gla *GridLayoutAlgorithm) resolveBlockSizes(rows *gridLayoutTrackCollection, geom FragmentGeometry, explicitBlockSize, containedIntrinsicBlockSize float64) (intrinsic, resolved float64) {
	intrinsic = containedIntrinsicBlockSize
	if intrinsic == Indefinite {
		intrinsic = rows.calculateSetSpanSize(0, len(rows.sizes))
	}
	resolved = explicitBlockSize
	if resolved == Indefinite {
		resolved = intrinsic
	}
	return intrinsic, gla.clampBlockSizeAround(resolved, intrinsic, gla.space.WritingDirection, geom)
}

// availableSize is the size the grid's tracks are sized in, in one axis.
func (gla *GridLayoutAlgorithm) availableSize(forColumns bool) float64 {
	return *gla.gridAvailableSize.axis(forColumns)
}

// gapProperty is the property that sets the gutter of the columns (forColumns)
// or rows, and contentAlignmentProperty the one that aligns the tracks.
func gapProperty(forColumns bool) string {
	if forColumns {
		return "column-gap"
	}
	return "row-gap"
}

func contentAlignmentProperty(forColumns bool) string {
	if forColumns {
		return "justify-content"
	}
	return "align-content"
}

// setGridAvailableSize sets the size the grid's tracks are sized in: the
// content-box inline size, and the block size of geom, Indefinite when it has
// none.
func (gla *GridLayoutAlgorithm) setGridAvailableSize(geom FragmentGeometry, contentInlineSize float64) {
	gla.gridAvailableSize = LogicalSize{InlineSize: contentInlineSize, BlockSize: Indefinite}
	if blockSize, ok := explicitContentBlockSize(geom.BorderBoxSize.BlockSize, geom.BlockBorderPadding()); ok {
		gla.gridAvailableSize.BlockSize = blockSize
	}
	gla.setMinAvailableBlockSize(geom)
}

// setMinAvailableBlockSize sets the least block size the grid's rows fill: its
// min block size, content-box.
func (gla *GridLayoutAlgorithm) setMinAvailableBlockSize(geom FragmentGeometry) {
	gla.gridMinAvailableBlockSize = max(0, ResolveMinBlockSize(gla.style, gla.space.WritingDirection, gla.space, geom).Float64())
}

// computeIntrinsicBlockSizeIgnoringChildren is the grid's intrinsic block
// size as if empty, for size containment: its explicit rows sized with no
// items, plus gaps. Ignoring children, every auto-fit row is empty and
// collapses. Mirrors ComputeIntrinsicBlockSizeIgnoringChildren
// (grid_layout_algorithm.cc:532 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :508-530 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) computeIntrinsicBlockSizeIgnoringChildren(node *gridSizingNode) float64 {
	if node.parent != nil {
		// Only a subgrid takes its contain-intrinsic size here; other grids are
		// LOU-641's.
		size, ok := gla.style.ContainIntrinsicHeight()
		if gla.space.WritingDirection.IsVertical() {
			size, ok = gla.style.ContainIntrinsicWidth()
		}
		if ok {
			return truncateLength(size)
		}
	}
	if node.isSubgridded(false) {
		// The tree Blink builds for this has the grid alone, and Chrome 159
		// measures no rows in it: neither the inherited ones nor those of the
		// grid's template areas.
		return 0
	}
	explicitRows := node.rowTracks[:min(len(node.rowTracks), node.layoutData.lines.explicitRows)]
	explicitRows = collapseAutoFitEmptyTracks(slices.Clone(explicitRows), nil, false)
	rowGap := resolveGap(gla.style, "row-gap", gla.gridAvailableSize.BlockSize)
	return gridTracksSpanSize(explicitRows, gla.computeRowSizes(explicitRows, rowGap, nil, nil), rowGap)
}

// initializeTrackSizes resolves node's gap in one axis against the grid's
// available size and, for the columns, builds their sets and measures the
// items that size them: what every later column pass starts from. The rows'
// sets are built by each row pass (computeRowSizes), whose items are
// measured at the columns' sizes. Mirrors InitializeTrackSizes
// (grid_layout_algorithm.cc:1054-1127 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1038-1111 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) initializeTrackSizes(node *gridSizingNode, forColumns bool) {
	node.tracks(forColumns).gap = resolveGap(gla.style, gapProperty(forColumns), gla.availableSize(forColumns))
	if !forColumns {
		return
	}
	node.colSets = newGridSets(node.colTracks, gla.gridAvailableSize.InlineSize)
	node.colSizing = gla.columnSizingItems(node.colSets, node.items, func() (*gridTrackBaselines, map[*gridItem]gridBaselineFragment) {
		return gla.columnBaselines(node.items, len(node.colSets), func(item *gridItem) (gridBaselineFragment, bool) {
			return gla.columnMeasureFragment(item, Indefinite)
		})
	}, func(item *gridItem) (gridColumnMeasure, float64) {
		return gla.columnContribution(item, Indefinite).measured()
	})
}

// completeColumnSizing sizes node's columns under constraint over sizing,
// its measured items (node.colSizing, or those remeasured against its rows),
// and reports whether that changed them. With completeRowSizing, stands in
// for CompleteTrackSizingAlgorithm (grid_layout_algorithm.cc:1207-1270 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1191-1261 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which also computes the
// tracks' offsets on every pass: louis14's sizing does not read them, so
// computeGridGeometry computes them once.
func (gla *GridLayoutAlgorithm) completeColumnSizing(node *gridSizingNode, sizing []*gridSizingItem, constraint gridSizingConstraint) bool {
	columns := &node.layoutData.columns
	previous := columns.sizes
	columns.sizes = sizeTracks(slices.Clone(node.colSets), gla.gridAvailableSize.InlineSize, 0, columns.gap,
		sizing, constraint, gla.stretchesAutoTracks(contentAlignmentProperty(true)))
	return !slices.Equal(columns.sizes, previous)
}

// completeRowSizing sizes node's rows from its items' contributions, which
// contribution gives for the parallel ones.
func (gla *GridLayoutAlgorithm) completeRowSizing(node *gridSizingNode, contribution rowContributionFunc) {
	rows := &node.layoutData.rows
	rows.sizes = gla.computeRowSizes(node.rowTracks, rows.gap, node.items, contribution)
}

// ComputeMinMaxSizes computes the grid's min-content and max-content inline
// sizes, content-box: its columns sized by the track sizing algorithm under
// each constraint, plus gaps, the max encompassing the min. The grid sizing
// tree is built first, so placement and its implicit tracks take part,
// ignoring children under inline-size containment. Mirrors
// GridLayoutAlgorithm::ComputeMinMaxSizes (grid_layout_algorithm.cc:262-335
// @ feb46ee808abee961e9321277b70b55697d3f8ad; :257-330 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) ComputeMinMaxSizes() MinMaxSizes {
	if subtree := gla.space.GridLayoutSubtree; subtree != nil {
		return subtree.minMaxSizes()
	}
	contained := gla.style.ShouldApplySizeContainment() || gla.style.ShouldApplyInlineSizeContainment()
	gla.gridAvailableSize = LogicalSize{InlineSize: Indefinite, BlockSize: Indefinite}
	tree := gla.buildGridSizingTree(contained)
	root := tree.at(0)
	if root.hasSubgrids() {
		gla.setMinMaxAvailableBlockSize()
		return tree.minMaxSizes()
	}
	// The sets are built and the items measured once, then sized under
	// both constraints, so a nested grid is not measured twice per level.
	gla.initializeTrackSizes(root, true)

	// The rows are sized only when a column contribution depends on them, at
	// the grid's definite block size clamped by its min and max, or
	// indefinite.
	wdm := gla.space.WritingDirection
	dependsOnRows := hasBlockSizeDependentSizingItem(wdm, root.colSizing)
	if dependsOnRows {
		gla.setMinMaxAvailableBlockSize()
		gla.initializeTrackSizes(root, false)
	}

	measured := map[gridItemMeasure]float64{}
	computeTotalColumnSize := func(constraint gridSizingConstraint) float64 {
		gla.completeColumnSizing(root, root.colSizing, constraint)
		if dependsOnRows {
			gla.measureBlockSizeDependentColumns(root, constraint, measured)
		}
		columns := &root.layoutData.columns
		return gridTracksSpanSize(root.colTracks, columns.sizes, columns.gap)
	}
	maxContent := computeTotalColumnSize(gridSizingMaxContent)
	minContent := computeTotalColumnSize(gridSizingMinContent)
	return MinMaxSizes{MinContent: minContent, MaxContent: max(maxContent, minContent)}
}

// setMinMaxAvailableBlockSize sets the block size that the rows are sized in
// for the grid's intrinsic inline size: its definite one, clamped by its min
// and max.
func (gla *GridLayoutAlgorithm) setMinMaxAvailableBlockSize() {
	wdm := gla.space.WritingDirection
	geom := ComputeFragmentGeometry(gla.style, wdm, gla.space.PercentageResolutionInlineSize)
	if b, ok := ResolveBlockSize(gla.style, wdm, gla.space, geom); ok {
		gla.gridAvailableSize.BlockSize = gla.clampBlockSize(b.Float64(), wdm, geom)
	}
	gla.setMinAvailableBlockSize(geom)
}

// PlaceGridItems positions the laid-out items in their grid areas. Outside
// a fragmentation context (forFragmentation false) it adds them to the
// builder and sets the grid's baselines. In one, it only records each
// item's offset in the stitched grid (data.GridItemsPlacementData) and the
// row gaps (data.MainGaps), for PlaceGridItemsForFragmentation to place the
// part of them each fragment holds. Either way it joins the items'
// break-before and break-after values into the break value between every two
// rows (data.RowBreakBetween). forFragmentation and the fields of data stand
// in for Blink's optional out-parameters. Mirrors
// GridLayoutAlgorithm::PlaceGridItems (grid_layout_algorithm.cc:1549-1708 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1785-1947 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: the gap geometry of
// gap decorations, of which only the row gaps' offsets are kept
// (GridGapAccumulator, grid_gap_accumulator.cc:57-100 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (gla *GridLayoutAlgorithm) PlaceGridItems(builder *BoxFragmentBuilder, geom FragmentGeometry, data *GridBreakTokenData, forFragmentation bool) {
	wdm := gla.space.WritingDirection
	layoutData := data.GridLayoutSubtree
	items := data.GridItems
	numRows := len(layoutData.rows.offsets)
	// Blink allocates the break values only when the space propagates them
	// (:1563-1566 @ feb46ee808abee961e9321277b70b55697d3f8ad), which every
	// fragmentation space of a grid does; louis14 also allocates them for
	// a grid that is only resumed, as PlaceGridItemsForFragmentation reads
	// them.
	if forFragmentation || gla.space.ShouldPropagateChildBreakValues() {
		data.RowBreakBetween = make([]string, numRows+1)
		for i := range data.RowBreakBetween {
			data.RowBreakBetween[i] = "auto"
		}
	}
	baselines := newGridBaselineAccumulator(wdm.UsesCentralBaselineWithStyle(gla.style))
	// contentStart is where the content box starts in the border box, for
	// the baselines of a grid that does not fragment: the offsets given to
	// the builder are content-box relative.
	contentStart := geom.Border.BlockStart + geom.Padding.BlockStart
	// borderBoxStart is the same with the scrollbar: the recorded offsets
	// are, as Blink's, from the border-box block-start edge.
	borderBoxStart := geom.BorderBoxPadding().BlockStart
	// One gap before every row but the first, at the middle of its gutter.
	// Without a gutter there is no gap to suppress at a break, and none is
	// recorded.
	if forFragmentation {
		data.GridItemsPlacementData = make([]GridItemPlacementData, 0, len(items))
		if layoutData.rows.gutterSize > 0 && numRows > 1 {
			data.MainGaps = make([]MainGap, numRows-1)
			for i := range data.MainGaps {
				data.MainGaps[i].GapOffset = borderBoxStart + layoutData.rows.offsets[i+1] - layoutData.rows.gutterSize/2
			}
		}
	}

	for _, item := range items {
		itemInline, itemBlock := layoutData.itemAreaSize(item)

		// Item position = track offset + its alignment offset in the grid
		// area, margins included (grid_layout_algorithm.cc:1851-1877 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		margins := item.margins
		fragSize := ToLogicalSize(geomSizeToOld(item.result.Fragment.Size), wdm.WM)
		inlineBaselineOffset := layoutData.colBaselines.baselineOffset(item, true, itemInline, fragSize.InlineSize)
		blockBaselineOffset := layoutData.rowBaselines.baselineOffset(item, false, itemBlock, fragSize.BlockSize)
		inlineOffset := layoutData.columns.offsets[item.colStart] + AlignmentOffset(itemInline, fragSize.InlineSize,
			margins.InlineStart, margins.InlineEnd, inlineBaselineOffset, item.columns.alignmentEdge(), item.columns.overflowSafe())
		blockOffset := layoutData.rows.offsets[item.rowStart] + AlignmentOffset(itemBlock, fragSize.BlockSize,
			margins.BlockStart, margins.BlockEnd, blockBaselineOffset, item.rows.alignmentEdge(), item.rows.overflowSafe())

		offset := LogicalOffset{InlineOffset: inlineOffset, BlockOffset: blockOffset}
		// Grid is special in that %-based offsets resolve against the grid
		// area, so the relative offset is determined here instead of in the
		// builder (grid_layout_algorithm.cc:1879-1899 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		relativeOffset := ComputeRelativeOffsetForBoxFragment(item.result.Fragment, wdm,
			LogicalSize{InlineSize: itemInline, BlockSize: itemBlock})

		// In a fragmentation context only the placement is recorded
		// (:1654-1664 @ feb46ee808abee961e9321277b70b55697d3f8ad; :1893-1902
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if forFragmentation {
			data.GridItemsPlacementData = append(data.GridItemsPlacementData, GridItemPlacementData{
				Offset:         LogicalOffset{InlineOffset: inlineOffset, BlockOffset: borderBoxStart + blockOffset},
				RelativeOffset: relativeOffset,
				HasDescendantThatDependsOnPercentageBlockSize: gridItemHasDescendantThatDependsOnPercentageBlockSize(item.node, item.itemWDM),
			})
			// A gap an item spans is blocked: MainGap::HasBlockedRange,
			// which Blink sets with the gap's segment ranges
			// (MainGap::AddGapSegmentStateRange, main_gap.cc:20-29 @
			// feb46ee808abee961e9321277b70b55697d3f8ad).
			for row := item.rowStart + 1; row < item.rowEnd && row <= len(data.MainGaps); row++ {
				data.MainGaps[row-1].hasBlockedRange = true
			}
		} else {
			gla.addItemResult(builder, item, item.result, offset, relativeOffset)
			baselines.accumulate(item, item.result, contentStart+blockOffset)
		}

		// The break value before a row is the strongest of its items'
		// break-before and of the break-after of the items ending before it
		// (:1666-1678 @ feb46ee808abee961e9321277b70b55697d3f8ad; :1904-1916
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if data.RowBreakBetween != nil {
			itemBreakBefore := JoinFragmentainerBreakValues(item.style.GetBreakBefore(), item.result.InitialBreakBefore)
			itemBreakAfter := JoinFragmentainerBreakValues(item.style.GetBreakAfter(), item.result.FinalBreakAfter)
			data.RowBreakBetween[item.rowStart] = JoinFragmentainerBreakValues(data.RowBreakBetween[item.rowStart], itemBreakBefore)
			data.RowBreakBetween[item.rowEnd] = JoinFragmentainerBreakValues(data.RowBreakBetween[item.rowEnd], itemBreakAfter)
		}
	}

	if forFragmentation {
		return
	}

	// Propagate the baselines (:1700-1707 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :1939-1946 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), offsets from the grid's
	// border-box block-start edge.
	baselines.accumulateRows(contentStart, &layoutData.rows, layoutData.rowBaselines)
	setGridBaselines(builder, baselines)
}

// setGridBaselines gives the builder the grid's first and last baselines,
// when it has them.
func setGridBaselines(builder *BoxFragmentBuilder, baselines *gridBaselineAccumulator) {
	if b, ok := baselines.firstBaseline(); ok {
		builder.SetBaseline(b)
	}
	if b, ok := baselines.lastBaseline(); ok {
		builder.SetLastBaseline(b)
	}
}

// gridItemFragment is the fragment of an item that PlaceGridItemsForFragmentation
// places in the grid's current fragment: Blink's ResultAndOffsets
// (grid_layout_algorithm.cc:1712-1726 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1951-1965 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type gridItemFragment struct {
	item   *gridItem
	result *LayoutResult
	// offset is from the fragment's border-box block-start edge and the
	// content box's inline-start edge.
	offset         LogicalOffset
	relativeOffset LogicalOffset
}

// PlaceGridItemsForFragmentation places, in the grid's current fragment,
// the part of the items that it holds: each item is laid out in a
// fragmentation space at its offset in this fragment, the rows whose items
// do not fit, or that a forced break precedes, are moved with all the rows
// after them to the next fragmentainer, and a row is expanded when one of
// its items grows as it fragments. data is the grid's working data: the
// offsets of its items and rows are adjusted, the intrinsic block size
// grows by what rows were expanded and moved, and the offset in the
// stitched grid advances past this fragment. Mirrors
// GridLayoutAlgorithm::PlaceGridItemsForFragmentation
// (grid_layout_algorithm.cc:1728-2351 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1967-2600 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), its lambdas kept as closures
// under their names. A pair of line ranges in this function's comments,
// (:a; :b), is in that file at those two commits, in that order. Offsets
// are, as there, from the grid's border-box
// block-start edge, in the stitched grid or (less
// data.OffsetInStitchedContainer) in this fragment. Not ported: gap
// decorations beyond the row gap suppressed at a break (PlaceGaps keeps
// only PlaceMainGaps); the out-of-flow children resumed from a break token
// (:1787-1801; :2074-2077), which out_of_flow_layout.go does not take; and
// SetMinBlockSizeShouldEncompassIntrinsicSize on the item's space
// (:1446-1449; :1399-1403), which louis14's constraint space does not carry:
// itemIntrinsicBlockSizeExceedsAvailable stands in for it.
func (gla *GridLayoutAlgorithm) PlaceGridItemsForFragmentation(builder *BoxFragmentBuilder, geom FragmentGeometry, data *GridBreakTokenData) {
	wdm := gla.space.WritingDirection
	layoutData := data.GridLayoutSubtree
	items := data.GridItems
	previousToken := gla.space.BreakToken
	isResumed := previousToken.IsBreakInside()
	borderBoxStart := geom.BorderBoxPadding().BlockStart

	// rowOffset is where a row starts in the stitched grid, once rows were
	// pushed to later fragmentainers and gaps suppressed.
	rowOffset := func(row int) float64 {
		return borderBoxStart + layoutData.rows.offsets[row] + data.RowOffsetAdjustments[row] + data.CumulativeGapOffsetAdjustment
	}

	// notFound is Blink's kNotFound: no row. It is above every row index.
	const notFound = math.MaxInt

	// The row expanded by the pass before; a row is expanded only once, and
	// then only rows after it (:1752-1756; :2039-2043).
	previousExpansionRowSetIndex := notFound
	isExpansionMakingProgress := func(rowSetIndex int) bool {
		return previousExpansionRowSetIndex == notFound || rowSetIndex > previousExpansionRowSetIndex
	}

	var (
		resultAndOffsets      []gridItemFragment
		baselines             *gridBaselineAccumulator
		hasSubsequentChildren bool
		maxRowExpansion       float64
		maxItemBlockEnd       float64
		expansionRowSetIndex  int
		breakpointRowSetIndex int
	)
	updateBreakpointRowSetIndex := func(rowSetIndex int) {
		breakpointRowSetIndex = min(breakpointRowSetIndex, rowSetIndex)
	}

	// The space left for the rows in this fragmentainer, from the grid
	// fragment's block-start edge less its cloned decorations
	// (:1773-1784; :2060-2071).
	fragmentainerSpace := FragmentainerSpaceLeft(builder, true)
	clonedBlockStartDecoration := 0.0
	if fragmentainerSpace != Indefinite {
		clonedBlockStartDecoration = ClonedBlockStartDecoration(builder)
		fragmentainerSpace -= clonedBlockStartDecoration
	}
	fragmentainerBlockSize := FragmentainerCapacity(builder, true)
	var childBreakTokens []BreakToken
	if previousToken != nil {
		childBreakTokens = previousToken.ChildBreakTokens
	}

	// PlaceItems lays out every item that starts or continues in this
	// fragment, and finds the first row that must go to the next
	// fragmentainer and the row to expand (:1803-2052; :2079-2307).
	placeItems := func() {
		// Reset our state.
		resultAndOffsets = resultAndOffsets[:0]
		baselines = newGridBaselineAccumulator(wdm.UsesCentralBaselineWithStyle(gla.style))
		maxRowExpansion = 0
		maxItemBlockEnd = 0
		expansionRowSetIndex = notFound
		breakpointRowSetIndex = notFound
		hasSubsequentChildren = false

		nextChildBreakToken := 0
		for i, item := range items {
			placement := &data.GridItemsPlacementData[i]
			// The item's break token: the child break tokens are in item
			// order, those of out-of-flow children among them.
			var breakToken *BlockBreakToken
			for ; nextChildBreakToken < len(childBreakTokens); nextChildBreakToken++ {
				childToken, ok := childBreakTokens[nextChildBreakToken].(*BlockBreakToken)
				if !ok || childToken.Node.Style().HasOutOfFlowPosition() {
					continue
				}
				if childToken.Node == item.node {
					breakToken = childToken
					nextChildBreakToken++
				}
				break
			}

			// A resumed item starts at the block-start of the fragment's
			// content; one that starts here, where the stitched grid has
			// it.
			childBlockOffset := placement.Offset.BlockOffset - data.OffsetInStitchedContainer + clonedBlockStartDecoration
			if breakToken.IsBreakInside() {
				childBlockOffset = builder.BorderScrollbarPadding().BlockStart
			}
			fragmentainerBlockOffset := FragmentainerOffset(builder, true) + childBlockOffset
			minBlockSizeShouldEncompassIntrinsicSize := MinBlockSizeShouldEncompassIntrinsicSize(item, gla.style,
				placement.HasDescendantThatDependsOnPercentageBlockSize, layoutData)

			// What the item's grid area lost, since the item last broke, to
			// rows that were pushed or expanded before it resumes.
			unavailableBlockSize := 0.0
			if isResumed && breakToken.IsBreakInside() {
				unavailableBlockSize = data.OffsetInStitchedContainer -
					(placement.Offset.BlockOffset + breakToken.ConsumedBlockSize.Float64())
			}

			// CreateConstraintSpaceForLayout with the child's block offset
			// (:1882-1886; :2149-2153): the item fragments in the grid's
			// fragmentainer unless it is monolithic (CreateConstraintSpace,
			// :1446-1453 @ feb46ee808abee961e9321277b70b55697d3f8ad;
			// :1399-1406 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
			// SetupSpaceBuilderForFragmentation's monolithic return,
			// fragmentation_utils.cc:336-339 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			spaceBuilder := gla.itemSpaceBuilderForLayout(item, layoutData, unavailableBlockSize)
			if gla.space.HasBlockFragmentation && !item.isMonolithic() {
				SetupSpaceBuilderForFragmentationFromBuilder(builder, fragmentainerBlockOffset, fragmentainerBlockSize, spaceBuilder)
				// A grid item is a formatting context of its own, so no
				// column-span:all box inside it spans the columns. Blink
				// never sets IsInColumnBfc on an item's space
				// (BlockLayoutAlgorithm sets it only for a child that does
				// not establish a formatting context,
				// block_layout_algorithm.cc:3635-3640 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14's
				// space carries the opposite flag.
				spaceBuilder.SetColumnSpannerDescendantsBlocked(true)
			}
			space := spaceBuilder.SetBreakToken(breakToken).Build()

			// Make the grid area relative to this fragment.
			itemRowSetIndex := item.rowStart
			gridAreaBlockOffset := rowOffset(itemRowSetIndex) - data.OffsetInStitchedContainer
			_, areaBlockSize := layoutData.itemAreaSize(item)
			gridAreaBlockEndOffset := gridAreaBlockOffset + areaBlockSize

			// An item past the fragmentainer waits for the next one; inside
			// balanced columns it still says how much taller the columns
			// would have to be for it. An item before this fragment that
			// did not break is finished (:1906-1932; :2171-2187).
			if fragmentainerSpace != Indefinite && gridAreaBlockOffset >= fragmentainerSpace {
				if gla.space.IsInsideBalancedColumns && !gla.space.IsInitialColumnBalancingPass {
					result := gla.layoutForMeasure(item.node, space)
					PropagateSpaceShortage(gla.space, result, fragmentainerBlockOffset, fragmentainerBlockSize, builder)
				}
				hasSubsequentChildren = true
				continue
			} else if gridAreaBlockOffset < 0 && breakToken == nil && isResumed {
				// isResumed as in Chrome 159 (:1920-1921 @
				// feb46ee808abee961e9321277b70b55697d3f8ad); the pin skips
				// the item in any fragment (:2186 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
				continue
			}

			// An item whose min block size encompasses its intrinsic size
			// is as tall as its fragmented content when that is past its
			// stretched size. Only where its grid area ends in this
			// fragmentainer, whether or not its row can still expand:
			// before that fragmentainer the item fills what is left of
			// this one either way.
			if minBlockSizeShouldEncompassIntrinsicSize && space.IsFixedBlockSize &&
				fragmentainerSpace != Indefinite && gridAreaBlockEndOffset <= fragmentainerSpace {
				autoSpace := spaceBuilder.SetIsFixedBlockSize(false).Build()
				if gla.itemIntrinsicBlockSizeExceedsAvailable(item, autoSpace) {
					space = autoSpace
				}
			}

			result := layoutElement(gla.ctx, item.node, space)
			resultAndOffsets = append(resultAndOffsets, gridItemFragment{
				item:           item,
				result:         result,
				offset:         LogicalOffset{InlineOffset: placement.Offset.InlineOffset, BlockOffset: childBlockOffset},
				relativeOffset: placement.RelativeOffset,
			})
			baselines.accumulate(item, result, childBlockOffset)

			// Breaking before a row is only possible when something of the
			// grid precedes it in this fragment (:1950-2006; :2205-2261).
			rowHasContainerSeparation := gridAreaBlockOffset > 0
			if rowHasContainerSeparation && itemRowSetIndex < breakpointRowSetIndex {
				breakBetween := data.RowBreakBetween[itemRowSetIndex]

				// The row may have a forced break, move it to the next
				// fragmentainer.
				if IsForcedBreakValue(gla.space, breakBetween) {
					builder.SetHasForcedBreak()
					updateBreakpointRowSetIndex(itemRowSetIndex)
					continue
				}

				builder.SetPreviousBreakAfter(breakBetween)
				appealBefore := CalculateBreakAppealBefore(gla.space, item.node, result, builder, rowHasContainerSeparation)
				// A resumed item is never broken before: the pre-check of
				// MovePastBreakpoint's child overload (fragmentation_utils.cc:
				// 1086-1100 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
				// louis14's MovePastBreakpoint leaves to its callers.
				movePast := !result.Fragment.IsFirstForNode() ||
					MovePastBreakpoint(gla.space, result, fragmentainerBlockOffset, fragmentainerBlockSize, appealBefore, nil)
				if !movePast {
					updateBreakpointRowSetIndex(itemRowSetIndex)
					PropagateSpaceShortage(gla.space, result, fragmentainerBlockOffset, fragmentainerBlockSize, builder)

					// With a break to avoid before this row, break before
					// the nearest row above that allows one and is not at
					// the start of the fragment.
					if IsAvoidBreakValue(gla.space, breakBetween) {
						for index := itemRowSetIndex - 1; index >= 0; index-- {
							if rowOffset(index)-data.OffsetInStitchedContainer <= 0 {
								break
							}
							if FragmentainerBreakPrecedence(data.RowBreakBetween[index]) == 0 {
								updateBreakpointRowSetIndex(index)
								break
							}
						}
					}
					continue
				}
			}

			// This item may want to expand due to fragmentation. Record how
			// much we should grow the row by (:2008-2045; :2265-2300). A
			// subgrid cannot, as its rows may be its parent's.
			fragmentBlockSize := NewLogicalFragment(wdm, result.Fragment).BlockSize()
			if gla.space.GridLayoutSubtree == nil &&
				minBlockSizeShouldEncompassIntrinsicSize &&
				itemRowSetIndex <= expansionRowSetIndex &&
				isExpansionMakingProgress(itemRowSetIndex) &&
				fragmentainerSpace != Indefinite &&
				gridAreaBlockEndOffset <= fragmentainerSpace {
				// Check if we've found a different row to expand.
				if expansionRowSetIndex != itemRowSetIndex {
					expansionRowSetIndex = itemRowSetIndex
					maxRowExpansion = 0
				}
				var itemExpansion float64
				if result.BreakToken != nil {
					// The item breaks and will expand the row into the
					// next fragmentainer, by an amount not known yet:
					// expand the row to the rest of the fragmentainer and an
					// epsilon more, so that the row's items are continued
					// there.
					itemExpansion = fragmentainerSpace - gridAreaBlockEndOffset + layoutunit.Epsilon
				} else {
					itemExpansion = fragmentBlockSize - gridAreaBlockEndOffset
				}
				maxRowExpansion = max(maxRowExpansion, itemExpansion)
			}

			// Keep track of the tallest item, in case it overflows the
			// fragmentainer with monolithic content.
			maxItemBlockEnd = max(maxItemBlockEnd, childBlockOffset+fragmentBlockSize)
		}
	}

	// AdjustItemOffsets moves the items of the rows at and after rowIndex
	// (of that row only with exactMatch) by delta (:2058-2068; :2313-2323).
	adjustItemOffsets := func(rowIndex int, delta float64, exactMatch bool) {
		for i, item := range items {
			if item.rowStart == rowIndex || (!exactMatch && item.rowStart > rowIndex) {
				data.GridItemsPlacementData[i].Offset.BlockOffset += delta
			}
		}
	}

	// ExpandRow grows the row found by PlaceItems and reports whether the
	// items are to be placed again (:2078-2092; :2333-2347).
	expandRow := func() bool {
		if maxRowExpansion == 0 {
			return false
		}
		data.IntrinsicBlockSize += maxRowExpansion
		adjustItemOffsets(expansionRowSetIndex+1, maxRowExpansion, false)
		layoutData.rows.adjustSetOffsets(expansionRowSetIndex+1, maxRowExpansion)
		previousExpansionRowSetIndex = expansionRowSetIndex
		return true
	}

	// ShiftBreakpointIntoNextFragmentainer moves the breakpoint row, and the
	// rows after it, to the start of the next fragmentainer; with no
	// fragmentainer block size yet (the initial column balancing pass, at a
	// forced break), this fragment ends at the breakpoint row instead
	// (:2097-2135; :2352-2390).
	shiftBreakpointIntoNextFragmentainer := func() bool {
		if breakpointRowSetIndex == notFound {
			return false
		}
		fragmentRelativeRowOffset := rowOffset(breakpointRowSetIndex) - data.OffsetInStitchedContainer
		// We may be within the initial column-balancing pass (where we have
		// an indefinite fragmentainer size), and have a forced break. Set
		// the fragmentainer space to the breakpoint row's offset.
		if fragmentainerSpace == Indefinite {
			fragmentainerSpace = fragmentRelativeRowOffset
			return true
		}
		rowOffsetDelta := fragmentainerSpace - fragmentRelativeRowOffset
		if rowOffsetDelta <= 0 {
			return false
		}
		data.IntrinsicBlockSize += rowOffsetDelta
		adjustItemOffsets(breakpointRowSetIndex, rowOffsetDelta, false)
		for row := breakpointRowSetIndex; row < len(data.RowOffsetAdjustments); row++ {
			data.RowOffsetAdjustments[row] += rowOffsetDelta
		}
		return true
	}

	// PlaceMainGaps finds the row gaps of this fragment and suppresses the
	// last one when it meets the fragmentainer's end: a gap is not carried
	// to the next fragmentainer, the rows after it start there
	// (:2144-2263; :2399-2510). Blink's fragment_main_gaps is read here for
	// its last gap only (lastGap).
	placeMainGaps := func() {
		if len(data.MainGaps) == 0 {
			return
		}
		halfRowGapSize := layoutData.rows.gutterSize / 2
		var lastGap *MainGap
		lastGapOffset := 0.0
		// The set before gap i is i (see GridBreakTokenData.MainGaps).
		currentProcessedGapSetIdx := 0
		for gapIndex := data.FirstUnprocessedRowGapIdx; gapIndex < len(data.MainGaps); gapIndex++ {
			gap := &data.MainGaps[gapIndex]
			currentProcessedGapSetIdx = gapIndex
			rowGapMidpoint := gap.GapOffset + data.CumulativeGapOffsetAdjustment +
				data.RowOffsetAdjustments[currentProcessedGapSetIdx] - data.OffsetInStitchedContainer
			if rowGapMidpoint-halfRowGapSize > fragmentainerSpace {
				if lastGap != nil {
					currentProcessedGapSetIdx = gapIndex - 1
				}
				break
			}
			lastGap, lastGapOffset = gap, rowGapMidpoint
			data.FirstUnprocessedRowGapIdx = gapIndex + 1
		}
		if lastGap == nil {
			return
		}

		// MaybeSuppressLastGap (:2162-2222; :2417-2469).
		rowSetIdxForGap := currentProcessedGapSetIdx
		lastGapEndOffset := lastGapOffset + halfRowGapSize
		nextRowOffset := rowOffset(rowSetIdxForGap+1) - data.OffsetInStitchedContainer
		if nextRowOffset < fragmentainerSpace && lastGapEndOffset < fragmentainerSpace {
			return
		}
		spilloverDelta := max(0, lastGapEndOffset-fragmentainerSpace)
		if spilloverDelta == 0 {
			return
		}
		targetRow := rowSetIdxForGap + 1
		suppressionAffectsSingleRow := false
		if lastGap.HasBlockedRange() {
			// An item spans the gap: only the row after the gap moves up,
			// growing by what the gap lost.
			suppressionAffectsSingleRow = true
			layoutData.rows.adjustSingleSetOffset(targetRow, -spilloverDelta)
		} else {
			data.CumulativeGapOffsetAdjustment -= spilloverDelta
			data.IntrinsicBlockSize -= spilloverDelta
		}
		adjustItemOffsets(targetRow, -spilloverDelta, suppressionAffectsSingleRow)
	}

	// PlaceGaps (:2265-2307; :2512-2554).
	placeGaps := func() {
		if fragmentainerSpace == Indefinite {
			return
		}
		placeMainGaps()
	}

	// The driver (:2309-2350; :2556-2599).
	placeItems()

	// See if we need to expand any rows, and if so re-run `PlaceItems()`. We
	// track the previous row we expanded, so this loop should eventually
	// break.
	for expandRow() {
		placeItems()
	}

	// See if we need to take a row break-point, and if needed re-run
	// `PlaceItems()`. We only need to do this once.
	if shiftBreakpointIntoNextFragmentainer() {
		placeItems()
	} else if fragmentainerSpace != Indefinite {
		// Encompass any fragmentainer overflow (caused by monolithic
		// content) that hasn't been accounted for. We want this to
		// contribute to the grid container fragment size, and it is also
		// needed to shift any breakpoints all the way into the next
		// fragmentainer.
		fragmentainerSpace = max(fragmentainerSpace, maxItemBlockEnd-clonedBlockStartDecoration)
	}

	placeGaps()

	if hasSubsequentChildren {
		builder.SetHasSubsequentChildren()
	}

	// Add all the results into the builder. The builder takes block offsets
	// from the fragment's content box.
	fragmentContentStart := builder.BorderScrollbarPadding().BlockStart
	for _, f := range resultAndOffsets {
		offset := LogicalOffset{InlineOffset: f.offset.InlineOffset, BlockOffset: f.offset.BlockOffset - fragmentContentStart}
		gla.addItemResult(builder, f.item, f.result, offset, f.relativeOffset)
	}

	// Propagate the baselines.
	setGridBaselines(builder, baselines)

	if fragmentainerSpace != Indefinite {
		data.OffsetInStitchedContainer += fragmentainerSpace
	}
}

// resolveItemPlacement resolves an item's lines from its placement
// longhands (gridLineResolver): a definite axis gets its lines, an
// indefinite one its span size for auto-placement.
func (gla *GridLayoutAlgorithm) resolveItemPlacement(item *gridItem, r gridLineResolver) {
	if col := r.resolve(item.style, true); col.definite {
		item.colStart, item.colEnd = col.start, col.end
	} else {
		item.colSpan = col.size
	}
	if row := r.resolve(item.style, false); row.definite {
		item.rowStart, item.rowEnd = row.start, row.end
	} else {
		item.rowSpan = row.size
	}
}

// autoPlace fills unplaced items into the grid using auto-placement, which
// may add tracks up to maxCols and maxRows.
func (gla *GridLayoutAlgorithm) autoPlace(items []*gridItem, numCols, numRows *int, maxCols, maxRows int, autoFlow string) {
	// Build occupancy grid.
	occupied := make(map[[2]int]bool)
	for _, item := range items {
		if item.colStart >= 0 && item.colEnd >= 0 && item.rowStart >= 0 && item.rowEnd >= 0 {
			for r := item.rowStart; r < item.rowEnd; r++ {
				for c := item.colStart; c < item.colEnd; c++ {
					occupied[[2]int{r, c}] = true
				}
			}
		}
	}

	cursor := [2]int{0, 0} // {row, col}
	isColumnFlow := autoFlow == "column"

	for _, item := range items {
		if item.colStart >= 0 && item.colEnd >= 0 && item.rowStart >= 0 && item.rowEnd >= 0 {
			continue // already placed
		}

		// Determine span sizes. When the item has an explicit range, that
		// dominates; otherwise honour the requested span from
		// `grid-{column,row}: span N` recorded at placement-resolution time.
		colSpan := item.colSpan
		rowSpan := item.rowSpan
		if item.colEnd > item.colStart && item.colStart >= 0 {
			colSpan = item.colEnd - item.colStart
		}
		if item.rowEnd > item.rowStart && item.rowStart >= 0 {
			rowSpan = item.rowEnd - item.rowStart
		}
		if colSpan < 1 {
			colSpan = 1
		}
		if rowSpan < 1 {
			rowSpan = 1
		}

		// If item has a fixed row but no column (or vice versa), handle partial placement.
		if item.rowStart >= 0 && item.rowEnd >= 0 && item.colStart < 0 {
			// Row is fixed, find first available column.
			for c := 0; ; c++ {
				fits := true
				for dr := 0; dr < rowSpan; dr++ {
					for dc := 0; dc < colSpan; dc++ {
						if occupied[[2]int{item.rowStart + dr, c + dc}] {
							fits = false
							break
						}
					}
					if !fits {
						break
					}
				}
				if fits {
					item.colStart = c
					item.colEnd = c + colSpan
					*numCols = max(*numCols, min(item.colEnd, maxCols))
					break
				}
			}
			// Mark as occupied.
			for r := item.rowStart; r < item.rowEnd; r++ {
				for c := item.colStart; c < item.colEnd; c++ {
					occupied[[2]int{r, c}] = true
				}
			}
			continue
		}

		if item.colStart >= 0 && item.colEnd >= 0 && item.rowStart < 0 {
			// Column is fixed, find first available row.
			for r := 0; ; r++ {
				fits := true
				for dr := 0; dr < rowSpan; dr++ {
					for dc := 0; dc < colSpan; dc++ {
						if occupied[[2]int{r + dr, item.colStart + dc}] {
							fits = false
							break
						}
					}
					if !fits {
						break
					}
				}
				if fits {
					item.rowStart = r
					item.rowEnd = r + rowSpan
					*numRows = max(*numRows, min(item.rowEnd, maxRows))
					break
				}
			}
			for r := item.rowStart; r < item.rowEnd; r++ {
				for c := item.colStart; c < item.colEnd; c++ {
					occupied[[2]int{r, c}] = true
				}
			}
			continue
		}

		// Fully auto-placed item.
		if isColumnFlow {
			gla.placeItemColumnFlow(item, colSpan, rowSpan, &cursor, numCols, numRows, occupied)
		} else {
			gla.placeItemRowFlow(item, colSpan, rowSpan, &cursor, numCols, numRows, occupied)
		}
	}
}

func (gla *GridLayoutAlgorithm) placeItemRowFlow(item *gridItem, colSpan, rowSpan int, cursor *[2]int, numCols, numRows *int, occupied map[[2]int]bool) {
	// If no explicit columns, expand to fit items (prevent infinite loop).
	if *numCols < colSpan {
		*numCols = colSpan
	}
	for {
		r, c := cursor[0], cursor[1]
		if c+colSpan > *numCols {
			// Wrap to next row.
			cursor[0]++
			cursor[1] = 0
			continue
		}
		// Check if space is available.
		fits := true
		for dr := 0; dr < rowSpan; dr++ {
			for dc := 0; dc < colSpan; dc++ {
				if occupied[[2]int{r + dr, c + dc}] {
					fits = false
					break
				}
			}
			if !fits {
				break
			}
		}
		if fits {
			item.colStart = c
			item.colEnd = c + colSpan
			item.rowStart = r
			item.rowEnd = r + rowSpan
			if item.rowEnd > *numRows {
				*numRows = item.rowEnd
			}
			for dr := 0; dr < rowSpan; dr++ {
				for dc := 0; dc < colSpan; dc++ {
					occupied[[2]int{r + dr, c + dc}] = true
				}
			}
			cursor[1] = c + colSpan
			return
		}
		cursor[1]++
	}
}

func (gla *GridLayoutAlgorithm) placeItemColumnFlow(item *gridItem, colSpan, rowSpan int, cursor *[2]int, numCols, numRows *int, occupied map[[2]int]bool) {
	// If no explicit rows, expand to fit items (prevent infinite loop).
	if *numRows < rowSpan {
		*numRows = rowSpan
	}
	for {
		r, c := cursor[0], cursor[1]
		if r+rowSpan > *numRows {
			// Wrap to next column.
			cursor[1]++
			cursor[0] = 0
			continue
		}
		fits := true
		for dr := 0; dr < rowSpan; dr++ {
			for dc := 0; dc < colSpan; dc++ {
				if occupied[[2]int{r + dr, c + dc}] {
					fits = false
					break
				}
			}
			if !fits {
				break
			}
		}
		if fits {
			item.colStart = c
			item.colEnd = c + colSpan
			item.rowStart = r
			item.rowEnd = r + rowSpan
			if item.rowEnd > *numRows {
				*numRows = item.rowEnd
			}
			if item.colEnd > *numCols {
				*numCols = item.colEnd
			}
			for dr := 0; dr < rowSpan; dr++ {
				for dc := 0; dc < colSpan; dc++ {
					occupied[[2]int{r + dr, c + dc}] = true
				}
			}
			cursor[0] = r + rowSpan
			return
		}
		cursor[0]++
	}
}

// extendTracks extends the track list to cover at least n tracks.
func (gla *GridLayoutAlgorithm) extendTracks(tracks []css.GridTrack, n int, autoSize css.GridTrack) []css.GridTrack {
	for len(tracks) < n {
		if autoSize.Size > 0 || autoSize.Fr > 0 || autoSize.MinContent || autoSize.MaxContent || autoSize.IsSubgrid {
			tracks = append(tracks, autoSize)
		} else {
			tracks = append(tracks, css.GridTrack{Auto: true})
		}
	}
	return tracks
}

// expandAutoFillFit expands the auto-fill or auto-fit repeater of tracks, if
// there is one, as often as it fits availableSize beside the other tracks, at
// least once. Mirrors CalculateAutomaticRepetitions (grid_layout_utils.cc:185
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), except that an indefinite
// size gives one repetition, not those that fill the min or fit the max size.
func (gla *GridLayoutAlgorithm) expandAutoFillFit(tracks []css.GridTrack, availableSize, gap float64) []css.GridTrack {
	isAutoRepeater := func(t css.GridTrack) bool { return (t.AutoFill || t.AutoFit) && len(t.AutoTemplate) > 0 }
	at := slices.IndexFunc(tracks, isAutoRepeater)
	if at < 0 {
		return tracks
	}
	repeater := tracks[at]

	// The gutter after every track counts, the last one's is taken off.
	autoRepeaterSize, nonAutoSize := 0.0, -gap
	for _, t := range repeater.AutoTemplate {
		autoRepeaterSize += max(1, fixedTrackBreadth(t, availableSize)) + gap
	}
	for i, t := range tracks {
		if i != at {
			nonAutoSize += fixedTrackBreadth(t, availableSize) + gap
		}
	}
	repetitions := 1
	if availableSize != Indefinite {
		repetitions = max(1, int(math.Floor((availableSize-nonAutoSize)/autoRepeaterSize)))
	}

	result := slices.Clone(tracks[:at])
	for range repetitions {
		for _, t := range repeater.AutoTemplate {
			t.AutoFitExpanded = repeater.AutoFit
			result = append(result, t)
		}
	}
	return append(result, tracks[at+1:]...)
}

// fixedTrackBreadth is the size a track counts with when repetitions are
// fitted: the larger of its fixed min and max breadths, 0 without one.
func fixedTrackBreadth(t css.GridTrack, availableSize float64) float64 {
	size, breadth := newGridTrackSize(t, availableSize), 0.0
	if size.hasFixedMin() {
		breadth = size.min.length
	}
	if size.hasFixedMax() {
		breadth = max(breadth, size.max.length)
	}
	return breadth
}

// collapseAutoFitEmptyTracks zeros out auto-fit-expanded tracks that contain
// no items (CSS Grid §7.2.2.1).
func collapseAutoFitEmptyTracks(tracks []css.GridTrack, items []*gridItem, isColumn bool) []css.GridTrack {
	for i := range tracks {
		if !tracks[i].AutoFitExpanded {
			continue
		}
		occupied := false
		for _, item := range items {
			if start, end := item.span(isColumn); start <= i && i < end {
				occupied = true
				break
			}
		}
		if !occupied {
			tracks[i] = css.GridTrack{Size: 0, AutoFitExpanded: true}
		}
	}
	return tracks
}

// implicitTrack is the sizing function of a track the template does not
// size: grid-auto-columns or grid-auto-rows, or auto. A `subgrid` in an axis
// that has tracks of its own sizes them all: as auto, but with a fit-content
// limit of zero (newGridSets), whatever the grid-auto-* property says
// (grid_track_collection.cc:137-143, :224-227, :1189-1197 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (gla *GridLayoutAlgorithm) implicitTrack(forColumns bool) css.GridTrack {
	isSubgrid, size := gla.style.GetGridTemplateRowsIsSubgrid, gla.style.GetGridAutoRows
	if forColumns {
		isSubgrid, size = gla.style.GetGridTemplateColumnsIsSubgrid, gla.style.GetGridAutoColumns
	}
	if isSubgrid() {
		return css.GridTrack{Auto: true, IsSubgrid: true}
	}
	if t := size(); t != nil {
		return *t
	}
	return css.GridTrack{Auto: true}
}

// gridTrackIsFixed reports whether t is a plain length, a collapsed auto-fit
// track included: no intrinsic, flexible, percentage or minmax() part.
func gridTrackIsFixed(t css.GridTrack) bool {
	return !t.Auto && t.Fr == 0 && t.Percent == 0 && !t.IsMinMax && !t.MinContent && !t.MaxContent && !t.IsFitContent
}

// gridTrackIsCollapsed reports whether t is an auto-fit track that
// collapsed for holding no item (collapseAutoFitEmptyTracks).
func gridTrackIsCollapsed(t css.GridTrack) bool {
	return t.AutoFitExpanded && gridTrackIsFixed(t) && t.Size == 0
}

// gridTracksSpanSize is the size the tracks span: their sizes, and a gap
// between each pair of tracks that are not collapsed auto-fit tracks, whose
// gutters collapse too (CSS Grid 2 §7.2.2.1).
func gridTracksSpanSize(tracks []css.GridTrack, sizes []float64, gap float64) float64 {
	total, separated := 0.0, 0
	for i, t := range tracks {
		total += sizes[i]
		if !gridTrackIsCollapsed(t) {
			separated++
		}
	}
	if separated > 1 {
		total += gap * float64(separated-1)
	}
	return total
}

// buildGridChildren implements CSS Grid §6.1 anonymous grid-item wrapping.
//
// Each contiguous run of text nodes (with display:none being transparent and
// position:absolute/fixed interrupting the run) is grouped into a single
// anonymous block-level grid item so that the run participates in
// auto-placement. Mirrors the flex container's buildFlexChildren (CSS
// Flexbox §4) so the two layout modes follow the same wrapping rules.
func buildGridChildren(node *LayoutInputNode, parentStyle *css.Style) []*LayoutInputNode {
	var result []*LayoutInputNode
	var textRun []*LayoutInputNode

	flushTextRun := func() {
		if len(textRun) == 0 {
			return
		}
		// Per CSS Grid §6.1 (which defers to Flexbox §4): a sequence of
		// child text content that is only collapsible white space is not
		// rendered, so we don't wrap whitespace-only runs.
		hasContent := false
		for _, n := range textRun {
			if n.IsText() {
				if !containsOnlyWhitespaceOrEmpty(n.TextContent()) {
					hasContent = true
					break
				}
			} else {
				hasContent = true
				break
			}
		}
		if hasContent {
			anonStyle := css.CreateAnonymousStyleWithDisplay(parentStyle, string(css.DisplayBlock))
			result = append(result, &LayoutInputNode{
				style:       anonStyle,
				children:    textRun,
				isAnonymous: true,
			})
		}
		textRun = nil
	}

	for _, child := range node.Children() {
		if child.IsText() {
			textRun = append(textRun, child)
			continue
		}
		childStyle := child.Style()
		if childStyle == nil {
			flushTextRun()
			continue
		}
		// display:none is transparent — don't interrupt the text run.
		if childStyle.GetDisplay() == css.DisplayNone {
			continue
		}
		// OOF children interrupt text runs (Blink behaviour).
		pos := childStyle.GetPosition()
		if pos == css.PositionAbsolute || pos == css.PositionFixed {
			flushTextRun()
			result = append(result, child)
			continue
		}
		// <br> and anonymous inlines join surrounding text (joinsTextRun),
		// so the contiguous run wrapping picks them up.
		if joinsTextRun(child) {
			textRun = append(textRun, child)
			continue
		}
		flushTextRun()
		result = append(result, child)
	}
	flushTextRun()
	return result
}

// isAnonymousWhitespaceOnly checks if an anonymous node wraps only whitespace.
func isAnonymousWhitespaceOnly(n *LayoutInputNode) bool {
	for _, c := range n.Children() {
		if c.IsText() {
			if !containsOnlyWhitespaceOrEmpty(c.TextContent()) {
				return false
			}
		} else {
			return false
		}
	}
	return true
}

// gridItemAutoBehavior is the behaviour of a grid item's auto size along
// axis, its columns or its rows: that axis's auto_behavior (kStretchExplicit
// for `stretch`, kStretchImplicit for `normal`) when it stretches there,
// fit-content otherwise (a replaced item under `normal` included). Mirrors
// the auto_behavior AxisEdgeFromItemPosition sets (grid_item.cc:48, :120-141
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func gridItemAutoBehavior(axis gridItemAxisData, stretch bool) AutoSizeBehavior {
	if stretch {
		return axis.autoBehavior
	}
	return AutoSizeBehaviorFitContent
}

// implicitStretchYieldsToAspectRatio reports whether an item's implicit
// (`normal`) stretch in an axis gives way to its aspect-ratio: Blink
// resolves an auto size under kStretchImplicit as fit-content, not stretch,
// when the item has an aspect-ratio and a definite size in the other axis
// (may_apply_aspect_ratio in ComputeBlockSizeForFragmentInternal and
// ComputeInlineSizeForFragmentInternal, length_utils.cc:535-569, :820-845 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The grid then must not fix
// that size, so the ratio transfers it. A definite size in the other axis
// is a non-auto size property there, or for a parallel item's rows the
// inline size it stretches to. A fit-content inline size is not: it takes the
// ratio's size from the stretched block size.
func (gla *GridLayoutAlgorithm) implicitStretchYieldsToAspectRatio(item *gridItem, forColumns bool) bool {
	if item.axis(forColumns).autoBehavior != AutoSizeBehaviorStretchImplicit || !boxAspectRatio(gla.ctx, item.node, item.style).IsSet {
		return false
	}
	if !forColumns && item.isParallelWithGrid() && item.columns.stretches() {
		return true
	}
	// The size in the other axis: the block size for the columns, the
	// inline size for the rows.
	other := logicalInlineSizeProperty(gla.space.WritingDirection)
	if forColumns {
		other = logicalBlockSizeProperty(gla.space.WritingDirection)
	}
	v, _ := item.style.Get(other)
	return v != "" && v != "auto"
}

// shouldStretchInline returns true when the grid item should be stretched
// to its track's inline-size: when its columns auto behaviour stretches
// (gridItemAxisData; a replaced item under `normal`, auto margins and every
// non-stretch alignment are fit-content) AND it has no explicit inline-size,
// as CSS Box Alignment 3 §6.1 has stretch apply only to auto sizes.
func (gla *GridLayoutAlgorithm) shouldStretchInline(item *gridItem, wdm WritingDirectionMode) bool {
	return item.columns.stretches() && isAutoOrUnsetInline(item.style, wdm)
}

// stretchFixesInlineSize reports whether the item's stretched size is fixed:
// that of an item with an aspect ratio may yield to the ratio.
func (gla *GridLayoutAlgorithm) stretchFixesInlineSize(item *gridItem) bool {
	return gla.shouldStretchInline(item, gla.space.WritingDirection) && !gla.implicitStretchYieldsToAspectRatio(item, true)
}

// shouldStretchBlock is shouldStretchInline for the grid's block axis: the
// item's rows auto behaviour stretches and its size there is auto (stretch
// applies only to auto sizes).
func (gla *GridLayoutAlgorithm) shouldStretchBlock(item *gridItem) bool {
	blockSize, _ := item.style.Get(logicalBlockSizeProperty(gla.space.WritingDirection))
	return item.rows.stretches() && (blockSize == "" || blockSize == "auto") &&
		!gla.implicitStretchYieldsToAspectRatio(item, false)
}

// replacedHasNaturalSize reports whether the grid item node is a replaced
// element with a positive natural size in the requested axis (inlineAxis=true
// for the grid's inline axis, false for the block axis). Used to suppress the
// default `normal` stretch for replaced items per CSS Box Alignment §6.1.
func (gla *GridLayoutAlgorithm) replacedHasNaturalSize(node *LayoutInputNode, wdm WritingDirectionMode, inlineAxis bool) bool {
	if node == nil || node.DOMNode == nil || !IsReplacedElement(node.DOMNode) {
		return false
	}
	// Form controls (the semi-replaced elements: input, textarea, select,
	// button) are replaced for rendering but, unlike media/embedded content,
	// behave as NON-replaced for box alignment: Blink's
	// LayoutObject::IsReplaced() returns false for them, so their default
	// `normal` self-alignment resolves to stretch (kStretchImplicit) and they
	// fill the grid area — see WPT stretch-grid-item-{checkbox,radio}-input.
	if html.IsSemiReplacedElementTag(node.DOMNode.TagName) {
		return false
	}
	info := GetNaturalSizingInfo(gla.ctx, node)
	// NaturalSizingInfo holds PHYSICAL dimensions. The inline axis maps to the
	// physical width in horizontal writing modes and the physical height in
	// vertical writing modes (and vice-versa for the block axis).
	if inlineAxis == wdm.IsVertical() {
		return info.HasHeight
	}
	return info.HasWidth
}

// gridArea is a rectangle in the grid container's content-box coordinates.
type gridArea struct {
	offset LogicalOffset
	size   LogicalSize
}

// gridTrackGeometry is the laid-out grid: the tracks of each axis, their
// shared baselines, and the names that resolve grid lines. Stands in for
// Blink's GridLayoutData (grid_data.h:70 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :68 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with the GridPlacementData that
// ComputeOutOfFlowItemContainingRect reads. Blink's are the nodes of a
// GridLayoutSubtree; here a subgrid's hangs off its gridSizingNode.
type gridTrackGeometry struct {
	columns, rows gridLayoutTrackCollection
	lines         gridLineResolver
	// colBaselines and rowBaselines are the tracks' shared baselines.
	colBaselines, rowBaselines *gridTrackBaselines
	// explicitBlockSize is the grid's definite content block size, or
	// Indefinite.
	explicitBlockSize float64
}

// itemAreaSize is the size of an item's grid area.
func (g *gridTrackGeometry) itemAreaSize(item *gridItem) (inlineSize, blockSize float64) {
	if item.subgrid != nil {
		return g.columns.subgridAreaSize(item.colStart, item.colEnd), g.rows.subgridAreaSize(item.rowStart, item.rowEnd)
	}
	return g.columns.calculateSetSpanSize(item.colStart, item.colEnd), g.rows.calculateSetSpanSize(item.rowStart, item.rowEnd)
}

// isPlacedWithinGridArea reports whether an out-of-flow box has a
// non-auto grid placement, so its containing block (when it is the grid) is
// the grid area. Mirrors IsPlacedWithinGridOrGridLanesArea
// (out_of_flow_layout_part.cc:798-807 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isPlacedWithinGridArea(style *css.Style) bool {
	if style == nil {
		return false
	}
	colStart, colEnd := placementLonghands(style, true)
	rowStart, rowEnd := placementLonghands(style, false)
	return !colStart.Auto || !colEnd.Auto || !rowStart.Auto || !rowEnd.Auto
}

// trackStartOffset is the offset of grid line `line` used as a start edge:
// the start of the track after it. trackEndOffset is the line used as an
// end edge: the end of the track before it. Mirror Blink's TrackStartOffset
// and TrackEndOffset (grid_layout_utils.cc:546, :574 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :415, :443 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func trackStartOffset(tracks *gridLayoutTrackCollection, line int) float64 {
	if line < len(tracks.offsets) {
		return tracks.offsets[line]
	}
	return trackEndOffset(tracks, line)
}

func trackEndOffset(tracks *gridLayoutTrackCollection, line int) float64 {
	if line == 0 {
		return tracks.offsets[0]
	}
	size := 0.0
	if line-1 < len(tracks.sizes) {
		size = tracks.sizes[line-1]
	}
	return tracks.offsets[line-1] + size
}

// ComputeOutOfFlowItemContainingRect returns the grid area an out-of-flow
// box is placed in: the padding box with each non-auto grid line's edge
// moved to that line. Mirrors GridLayoutAlgorithm::
// ComputeOutOfFlowItemContainingRect (grid_layout_algorithm.cc:2742-2791 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (g gridTrackGeometry) ComputeOutOfFlowItemContainingRect(style *css.Style, paddingBox gridArea) gridArea {
	colStart, colEnd := g.outOfFlowLines(style, true, len(g.columns.offsets))
	rowStart, rowEnd := g.outOfFlowLines(style, false, len(g.rows.offsets))
	inlineStart, inlineEnd := paddingBox.offset.InlineOffset, paddingBox.offset.InlineOffset+paddingBox.size.InlineSize
	blockStart, blockEnd := paddingBox.offset.BlockOffset, paddingBox.offset.BlockOffset+paddingBox.size.BlockSize
	if len(g.columns.offsets) > 0 {
		if colStart >= 0 {
			inlineStart = trackStartOffset(&g.columns, colStart)
		}
		if colEnd >= 0 {
			inlineEnd = trackEndOffset(&g.columns, colEnd)
		}
	}
	if len(g.rows.offsets) > 0 {
		if rowStart >= 0 {
			blockStart = trackStartOffset(&g.rows, rowStart)
		}
		if rowEnd >= 0 {
			blockEnd = trackEndOffset(&g.rows, rowEnd)
		}
	}
	return gridArea{
		offset: LogicalOffset{InlineOffset: inlineStart, BlockOffset: blockStart},
		size:   LogicalSize{InlineSize: max(0, inlineEnd-inlineStart), BlockSize: max(0, blockEnd-blockStart)},
	}
}

// PlaceOutOfFlowItems adds the grid's out-of-flow children as candidates.
// When the grid is their containing block the static position is in their
// grid area (the padding box when not placed); otherwise it is in the
// content box (contentSize) as this fragment has it. It is aligned there by
// the child's justify-self / align-self (auto: the grid's justify-items /
// align-items). paddingBox and contentSize are those of the stitched grid.
// A fragment that breaks (shouldProcessBlockEnd false) leaves a child whose
// static position is past the fragmentainer in data.OofChildren, for a
// later fragment; data.OofChildren holds the children still to place.
// Mirrors GridLayoutAlgorithm::PlaceOutOfFlowItems (grid_layout_algorithm.
// cc:2353-2429 @ feb46ee808abee961e9321277b70b55697d3f8ad; :2602-2680 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 159 asks
// IsFixedContainer for a fixed-position child (:2370); the pin asks
// IsAbsoluteContainer for it too (:2621).
func (gla *GridLayoutAlgorithm) PlaceOutOfFlowItems(builder *BoxFragmentBuilder, geom FragmentGeometry, data *GridBreakTokenData, paddingBox gridArea, contentSize LogicalSize, shouldProcessBlockEnd bool) {
	isAbsoluteContainer := gla.node.IsAbsoluteContainer()
	isFixedContainer := gla.node.IsFixedContainer()
	wdm := gla.space.WritingDirection
	tracks := data.GridLayoutSubtree
	oofChildren := data.OofChildren
	data.OofChildren = nil
	// A static position is computed in the stitched grid's content box.
	// borderBoxShift moves it to this fragment's border box, as Blink has it
	// (:2414 @ feb46ee808abee961e9321277b70b55697d3f8ad); contentBoxShift
	// to this fragment's content box, as the builder takes it. For a grid
	// that does not fragment borderBoxShift is its block-start border,
	// scrollbar and padding, and contentBoxShift is 0.
	//
	// clearedBlockStart is the block-start border, scrollbar and padding
	// this fragment does not have: all of it in a resumed fragment that
	// does not clone its decorations, else 0.
	consumed := previouslyConsumedBlockSize(gla.space.BreakToken)
	clearedBlockStart := geom.BorderBoxPadding().BlockStart - builder.BorderScrollbarPadding().BlockStart
	borderBoxShift := geom.BorderBoxPadding().BlockStart - consumed
	contentBoxShift := clearedBlockStart - consumed
	// Where a child the grid does not contain has its static position: the
	// stitched border box shrunk by this fragment's border, scrollbar and
	// padding, so it takes in the block-start edge the fragment cleared
	// (:2376-2377, :2402-2404 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	defaultArea := gridArea{offset: LogicalOffset{BlockOffset: -clearedBlockStart}, size: contentSize}
	defaultArea.size.BlockSize += clearedBlockStart
	for _, child := range oofChildren {
		style := child.Style()
		isFixed := style.GetPosition() == css.PositionFixed
		area := defaultArea
		if (isAbsoluteContainer && !isFixed) || (isFixedContainer && isFixed) {
			area = tracks.ComputeOutOfFlowItemContainingRect(style, paddingBox)
		}
		staticPosition := LogicalStaticPosition{Offset: area.offset}
		childWDM := NewWritingDirectionMode(style)
		inlineEdge, _, _ := axisEdgeFromItemPosition(true, false, true, gla.style, wdm, style, childWDM, wdm)
		blockEdge, _, _ := axisEdgeFromItemPosition(false, false, true, gla.style, wdm, style, childWDM, wdm)
		AlignmentOffsetForOutOfFlow(inlineEdge, blockEdge, area.size, &staticPosition)
		// A static position past this fragmentainer belongs to a later
		// fragment.
		if !shouldProcessBlockEnd && staticPosition.Offset.BlockOffset+borderBoxShift > FragmentainerCapacity(builder, true) {
			data.OofChildren = append(data.OofChildren, child)
			continue
		}
		staticPosition.Offset.BlockOffset += contentBoxShift
		builder.AddOutOfFlowCandidate(OutOfFlowCandidate{
			Node:            child,
			StaticPosition:  staticPosition,
			IsFixedPosition: isFixed,
		})
	}
}

// outOfFlowLines resolves an out-of-flow box's lines in one axis to 0-based
// indices, -1 for the padding edge: a line is kept when its longhand is not
// auto and it lies within the grid; a line before the grid is the padding
// edge, the other line kept. Mirrors
// GridPlacement::ResolveOutOfFlowItemGridLines (core/layout/grid/
// grid_placement.cc:659-703 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (g gridTrackGeometry) outOfFlowLines(style *css.Style, columns bool, trackCount int) (start, end int) {
	start, end = -1, -1
	initial, final := placementLonghands(style, columns)
	span := g.lines.resolveLines(initial, final, columns)
	if !span.definite {
		return start, end
	}
	if !initial.Auto && span.start >= 0 && span.start <= trackCount {
		start = span.start
	}
	if !final.Auto && span.end >= 0 && span.end <= trackCount {
		end = span.end
	}
	return start, end
}

// clampBlockSizeAround clamps a content block size by the grid's min/max
// block size, intrinsic keywords there resolving against intrinsic. The
// minimum wins over a smaller maximum (MinMaxSizes::ClampSizeToMinAndMax).
func (gla *GridLayoutAlgorithm) clampBlockSizeAround(size, intrinsic float64, wdm WritingDirectionMode, geom FragmentGeometry) float64 {
	if maxBlock, hasMax := ResolveMaxBlockSizeWithIntrinsic(gla.style, wdm, gla.space, geom, intrinsic); hasMax {
		size = min(size, maxBlock)
	}
	return max(size, ResolveMinBlockSizeWithIntrinsic(gla.style, wdm, gla.space, geom, intrinsic))
}

// clampBlockSize is the content block size an indefinite grid resolves to
// from its intrinsic block size (ComputeBlockSizeForFragment).
func (gla *GridLayoutAlgorithm) clampBlockSize(intrinsic float64, wdm WritingDirectionMode, geom FragmentGeometry) float64 {
	return gla.clampBlockSizeAround(intrinsic, intrinsic, wdm, geom)
}

// resolvesToNewBlockSize reports whether resolvedBlockSize, which the first
// pass's rows gave the grid, is not the available block size they were sized
// in: that was indefinite, or one from an aspect ratio that the rows outgrow
// (applies_auto_min_size, grid_layout_algorithm.cc:446-477 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) resolvesToNewBlockSize(geom FragmentGeometry, resolvedBlockSize float64) bool {
	return gla.gridAvailableSize.BlockSize == Indefinite ||
		geom.hasAutomaticMinBlockSize && gla.gridAvailableSize.BlockSize != resolvedBlockSize
}

// rowsDependOnAvailableSize reports whether the rows resolve differently
// once the block size is definite: a flexible or percentage row, or a
// percentage row gap (NeedsAdditionalLayoutPass, grid_layout_utils.cc;
// IsDependentOnAvailableSize, grid_track_collection.cc:1133-1137,
// 1191-1195 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: the
// flex-item case of an initial block size forced indefinite.
func (gla *GridLayoutAlgorithm) rowsDependOnAvailableSize(tracks []css.GridTrack) bool {
	if propertyHasPercent(gla.style, "row-gap") {
		return true
	}
	for _, t := range tracks {
		if t.Fr > 0 || t.MaxFr > 0 || t.Percent > 0 {
			return true
		}
	}
	return false
}

// layoutItemsAtColumns lays each of node's in-flow items out at its columns'
// size, its first pass (item.result, item.margins), whose block sizes the
// rows size from.
func (gla *GridLayoutAlgorithm) layoutItemsAtColumns(node *gridSizingNode) {
	for _, item := range node.items {
		gla.layoutItemAtColumns(item, node.layoutData.columns.calculateSetSpanSize(item.colStart, item.colEnd), node.layoutData.explicitBlockSize)
	}
}

// layoutItemAtColumns gives an in-flow item its layout in columns itemInline
// long, with blockSize (the grid's definite content block size, or Indefinite)
// as its available and percentage block size. The first pass and the row
// contributions share it.
func (gla *GridLayoutAlgorithm) layoutItemAtColumns(item *gridItem, itemInline, blockSize float64) {
	size := LogicalSize{InlineSize: itemInline, BlockSize: blockSize}
	item.measuredInlineSize, item.availableBlockSize = itemInline, blockSize
	resumeKeeping := gla.ctx.dropSubgridMeasures()
	item.result = layoutElement(gla.ctx, item.node, gla.itemColumnsSpaceBuilder(item, size).Build())
	resumeKeeping()
	item.margins = ResolveMargins(item.style, gla.space.WritingDirection, itemInline)
}

// addItemResult adds an item's result at its place to the builder. The
// fragment records the margins the grid resolved against the grid area: the
// item's own layout may have seen less than that (itemAvailableInlineSize).
func (gla *GridLayoutAlgorithm) addItemResult(builder *BoxFragmentBuilder, item *gridItem, result *LayoutResult, offset, relativeOffset LogicalOffset) {
	setFragmentMargins(result.Fragment, item.margins, gla.space.WritingDirection)
	builder.AddResult(item.node, result, offset, relativeOffset)
	builder.PropagateOOFPositionedInfo(result, item.style, offset, relativeOffset)
}

// itemColumnsSpaceBuilder is itemSpaceBuilder for an item in area, whose block
// size the item's block margins are not taken off.
func (gla *GridLayoutAlgorithm) itemColumnsSpaceBuilder(item *gridItem, area LogicalSize) *ConstraintSpaceBuilder {
	return gla.itemSpaceBuilder(item, LogicalSize{InlineSize: gla.itemAvailableInlineSize(item, area.InlineSize), BlockSize: area.BlockSize}, area, false)
}

// itemAvailableInlineSize is the available inline size of an item in columns
// itemInline long: without its margins, as a stretched or shrink-to-fit size is
// taken from it. Blink's space has the whole area, and
// ResolveInlineLengthInternal takes the margins off it (length_utils.cc:46-64
// and :143-146 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as louis14's
// replacedLengthResolver does for a replaced box.
func (gla *GridLayoutAlgorithm) itemAvailableInlineSize(item *gridItem, itemInline float64) float64 {
	wdm := gla.space.WritingDirection
	if itemInline == Indefinite || !gla.itemInlineMarginsOff(item) {
		return itemInline
	}
	return max(0, itemInline-ResolveMargins(item.style, wdm, itemInline).InlineSum())
}

// itemSpaceBuilder starts an in-flow item's constraint space: available is
// the room for it, without its inline margins (itemAvailableInlineSize) and,
// with blockMarginsOff, its block ones, which `stretch` then ignores, and
// percentage what its percentages resolve against: the grid area. Mirrors
// GridLayoutAlgorithm::CreateConstraintSpace (grid_layout_algorithm.cc:1405-1455 @ feb46ee808abee961e9321277b70b55697d3f8ad; :1358-1408 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); its fragmentation setup is the
// caller's (PlaceGridItemsForFragmentation).
func (gla *GridLayoutAlgorithm) itemSpaceBuilder(item *gridItem, available, percentage LogicalSize, blockMarginsOff bool) *ConstraintSpaceBuilder {
	wdm := gla.space.WritingDirection
	// CSS Box Alignment 3 §6.1: stretch only applies when the box has
	// no explicit size in the relevant axis. A grid item with an
	// explicit inline-size (e.g. width:100px) must NOT be stretched to
	// the track size — Blink mirrors this by only setting
	// kFixedInlineSize when justify-self resolves to stretch AND the
	// item's inline-size is auto. Without this guard, a flex container
	// child of a grid with `width:100px` gets force-resized to the
	// track width, breaking the grid-container-as-flex-item tests.
	stretchInline := gla.shouldStretchInline(item, wdm)
	childWDM := NewWritingDirectionMode(item.style)
	inlineMarginsOff := gla.itemInlineMarginsOff(item)
	// Use NewConstraintSpaceBuilder so orthogonal items (e.g. writing-mode:
	// vertical-rl inside a horizontal grid) get axis-swapped spaces.
	// For orthogonal items: the grid's inline (column width) becomes the child's
	// block; the grid's block (row height) becomes the child's inline.
	// The available block size lets orthogonal children know the grid
	// height when sizing their content (enabling correct line-wrapping).
	// Mirrors Blink's GridLayoutAlgorithm::CreateConstraintSpaceForLayout.
	// A non-stretched item is laid out in its grid area with its fit-content
	// inline auto behaviour, its inline size not fixed: it shrinks to fit
	// itself, border, padding and margins included (CreateConstraintSpace
	// passes column_auto_behavior and fixes no inline size,
	// grid_layout_algorithm.cc:1358-1409; ComputeInlineSizeForFragment,
	// length_utils.cc:559-568 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	return NewConstraintSpaceBuilder(wdm, childWDM, true).
		SetInlineAutoBehavior(gridItemAutoBehavior(item.columns, stretchInline)).
		SetOrthogonalFallbackInlineSize(orthogonalFallbackSize(childWDM, gla.ctx)).
		SetOrthogonalFallbackBlockSize(gla.space.OrthogonalFallbackBlockSize).
		SetAvailableSize(available).
		SetPercentageResolutionSize(percentage).
		SetPercentageResolutionInlineSize(percentage.InlineSize).
		SetIgnoreMarginsForStretch(geometry.LogicalBoxSides{
			InlineStart: inlineMarginsOff, InlineEnd: inlineMarginsOff,
			BlockStart: blockMarginsOff, BlockEnd: blockMarginsOff,
		}).
		SetIsFixedInlineSize(gla.stretchFixesInlineSize(item))
}

// itemInlineMarginsOff reports whether an item's available inline size is
// without its inline margins: every item's but a replaced one's with no fixed
// size, which takes them off itself.
func (gla *GridLayoutAlgorithm) itemInlineMarginsOff(item *gridItem) bool {
	return !item.node.IsReplaced() || gla.stretchFixesInlineSize(item)
}

// itemAreaSpaceBuilder starts the constraint space of an item laid out in
// its final grid area: one that stretches, or whose block size, or its min or
// max, is a percentage or `stretch`.
// It is nil for any other item, which keeps its layout at its columns'
// size. unavailableBlockSize is what the area lost to the fragments before
// (CreateConstraintSpaceForLayout's unavailable_block_size,
// grid_layout_algorithm.cc:1480-1483 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1433-1436 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) itemAreaSpaceBuilder(item *gridItem, layoutData *gridTrackGeometry, unavailableBlockSize float64) *ConstraintSpaceBuilder {
	wdm := gla.space.WritingDirection
	itemBlock := layoutData.rows.calculateSetSpanSize(item.rowStart, item.rowEnd)
	stretchBlock := gla.shouldStretchBlock(item)
	if !(stretchBlock || hasPercentOrStretch(item.style, logicalBlockSizeProperty(wdm))) {
		return nil
	}
	// An area of no block size is as definite as any other. Only the items of
	// a subgrid are laid out in one: those of other grids keep the layout they
	// had before subgrids.
	if itemBlock < 0 || itemBlock == 0 && gla.space.GridLayoutSubtree == nil {
		return nil
	}
	itemInline := layoutData.columns.calculateSetSpanSize(item.colStart, item.colEnd)
	// Percentages resolve against the whole area. The available block size is
	// without the item's margins, as the available inline size is.
	areaBlock := max(0, itemBlock-unavailableBlockSize)
	availBlock := areaBlock
	blockMarginsOff := stretchBlock || !item.node.IsReplaced()
	if blockMarginsOff {
		availBlock = max(0, areaBlock-item.margins.BlockSum())
	}
	// For orthogonal items, availBlock becomes the child's available InlineSize
	// (after axis swap in NewConstraintSpaceBuilder). Use the grid container's
	// explicit block-size when available so the child's inline is capped to the
	// visible row height. Without this, an overflowing auto row (row > container)
	// gives the child too much inline space, causing incorrect line-wrapping.
	// Blink has no such cap, and a subgrid, whose block size is always its
	// area's, gets none here either.
	reLayoutBlock := availBlock
	if gla.space.GridLayoutSubtree == nil && wdm.IsOrthogonalTo(NewWritingDirectionMode(item.style)) &&
		layoutData.explicitBlockSize != Indefinite && layoutData.explicitBlockSize < availBlock {
		reLayoutBlock = layoutData.explicitBlockSize
	}
	// The grid area, with the item's inline auto behaviour (fit-content
	// unless it stretches): the item sizes itself, as on the first pass.
	return gla.itemSpaceBuilder(item,
		LogicalSize{InlineSize: gla.itemAvailableInlineSize(item, itemInline), BlockSize: reLayoutBlock},
		LogicalSize{InlineSize: itemInline, BlockSize: areaBlock}, blockMarginsOff).
		SetBlockAutoBehavior(gridItemAutoBehavior(item.rows, stretchBlock)).
		SetIsFixedBlockSize(stretchBlock)
}

// itemIntrinsicBlockSizeExceedsAvailable reports whether the item, laid out
// in autoSpace, the space of its stretched layout without the fixed block
// size, is taller in all its fragments than the block size it stretches to.
//
// Stands in for ConstraintSpace::MinBlockSizeShouldEncompassIntrinsicSize,
// which louis14's constraint space does not carry. With it Blink sizes the
// stretched item in one layout, to the larger of its stretched and its
// intrinsic size, the consumed block size counted in the intrinsic one
// (ComputeBlockSizeForFragmentInternal's min_max.Encompass,
// length_utils.cc:892-895 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :890-893 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; BlockLayoutAlgorithm::
// FinishLayout, block_layout_algorithm.cc:1395-1403 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Here the layout in autoSpace
// gives the larger when this is true, and the stretched layout when not.
// That is one more layout of the item on each pass that places it, twice
// the work for each fragmented grid nested in another.
//
// An item that breaks inside is past the size it stretches to, its area
// ending in this fragmentainer: its content consumes the rest of the
// fragmentainer (ConsumeRemainingFragmentainerSpace, :3084-3095 of the
// same file and commit). Not covered: an item of a definite block size
// that clones its decorations, which is not stretched.
func (gla *GridLayoutAlgorithm) itemIntrinsicBlockSizeExceedsAvailable(item *gridItem, autoSpace ConstraintSpace) bool {
	result := gla.layoutForMeasure(item.node, autoSpace)
	if token := result.BreakToken; token.IsBreakInside() && !token.IsAtBlockEnd {
		return true
	}
	// Compared in layout units, which the sizes Blink compares are: a
	// difference that rounds away is none.
	consumed := layoutunit.FromFloat64Round(previouslyConsumedBlockSize(autoSpace.BreakToken))
	blockSize := layoutunit.FromFloat64Round(NewLogicalFragment(gla.space.WritingDirection, result.Fragment).BlockSize())
	return autoSpace.AvailableSize.BlockSize.Less(consumed.Add(blockSize))
}

// layoutInItemArea lays an item that sizes from its grid area out again in it
// (itemAreaSpaceBuilder).
func (gla *GridLayoutAlgorithm) layoutInItemArea(item *gridItem, layoutData *gridTrackGeometry) {
	if b := gla.itemAreaSpaceBuilder(item, layoutData, 0); b != nil {
		item.result = layoutElement(gla.ctx, item.node, b.Build())
	}
}

// layoutForMeasure lays an item out in space, storing nothing on its box.
func (gla *GridLayoutAlgorithm) layoutForMeasure(node *LayoutInputNode, space ConstraintSpace) *LayoutResult {
	enableSideEffects := gla.ctx.DisableLayoutSideEffects()
	defer enableSideEffects()
	return layoutElement(gla.ctx, node, space)
}

// itemSpaceBuilderForLayout starts the constraint space an item's final
// layout has: in its grid area (itemAreaSpaceBuilder), else at its columns'
// size as on the first pass, where unavailableBlockSize is not read: that
// item does not size from its area's block size.
func (gla *GridLayoutAlgorithm) itemSpaceBuilderForLayout(item *gridItem, layoutData *gridTrackGeometry, unavailableBlockSize float64) *ConstraintSpaceBuilder {
	if item.subgrid != nil {
		return gla.subgridSpaceBuilder(item, layoutData.subgridArea(item), unavailableBlockSize, gridSubtreeFinal)
	}
	if b := gla.itemAreaSpaceBuilder(item, layoutData, unavailableBlockSize); b != nil {
		return b
	}
	size := LogicalSize{
		InlineSize: layoutData.columns.calculateSetSpanSize(item.colStart, item.colEnd),
		BlockSize:  item.availableBlockSize,
	}
	return gla.itemColumnsSpaceBuilder(item, size)
}
