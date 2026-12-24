package layout

import (
	"cmp"
	"math"
	"slices"

	"louis14/pkg/css"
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
	// block size, or Indefinite); an item laid out in its grid area
	// (itemAreaSpaceBuilder) does not read it.
	availableBlockSize float64
	wdm                WritingDirectionMode
	margins            LogicalEdges
	// columns and rows are the item's alignment in each axis
	// (gridItemAxisData), resolved when the item is collected.
	columns, rows gridItemAxisData
	// itemWDM is the item's own writing direction (wdm is the grid's).
	itemWDM WritingDirectionMode
}

// Layout performs CSS Grid layout: it sizes and places the grid, or resumes
// one from its break token, then sizes this fragment. Mirrors
// GridLayoutAlgorithm::LayoutInternal (grid_layout_algorithm.cc:68-260 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :66-255 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: subgrids, the
// scroll container's inflow bounds and gap decorations.
func (gla *GridLayoutAlgorithm) Layout() *LayoutResult {
	wdm := gla.space.WritingDirection
	geom := CalculateInitialFragmentGeometry(gla.ctx, gla.node, gla.style, wdm, gla.space)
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
			data.RowOffsetAdjustments = make([]float64, len(data.GridLayoutSubtree.rowOffsets)+1)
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
	if hasExplicitBlock {
		finalBlockSize = explicitBlockSize
	}
	finalBlockSize = gla.clampBlockSizeAround(finalBlockSize, intrinsicBlockSize, wdm, geom)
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
		InlineSize: contentInlineSize + geom.InlineBorderPadding(),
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
			InlineSize: contentInlineSize + geom.Padding.InlineSum(),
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
	sizeContained := gla.style != nil && gla.style.ShouldApplySizeContainment()

	rowBlockBase := float64(Indefinite)
	if hasExplicitBlock {
		rowBlockBase = explicitBlockSize
	}
	rowGap := resolveGap(gla.style, "row-gap", rowBlockBase)
	colGap := resolveGap(gla.style, "column-gap", contentInlineSize)
	tree := gla.buildGridSizingTree(contentInlineSize, explicitBlockSize, false)
	items := tree.items
	colTracks, rowTracks := tree.colTracks, tree.rowTracks
	numCols, numRows := tree.numCols, tree.numRows
	// Layout keeps one column in a grid with no column at all, as before
	// buildGridSizingTree stopped synthesizing one for its intrinsic size.
	// Blink has none there; dropping it from layout is out of this scope.
	if numCols == 0 {
		numCols = 1
		colTracks = gla.extendTracks(colTracks, 1, gla.autoColumnTrack())
	}

	// --- Track sizing: columns ---
	// Size containment sizes only the container as if empty: its columns
	// still size from its items, as GridLayoutAlgorithm::Layout builds the
	// sizing tree with its children (grid_layout_algorithm.cc:416-422 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	colSets := newGridSets(colTracks, columnAvailable(contentInlineSize))
	colSizing := gla.columnSizingItems(colSets, items)
	colSizes := gla.sizeColumns(slices.Clone(colSets), contentInlineSize, colGap, colSizing, gridSizingLayout)

	// --- Layout items to determine row intrinsic sizes ---
	// First pass: layout items with resolved column sizes to get natural heights.
	gla.layoutItemsAtColumns(items, colSizes, colGap, rowBlockBase)

	// --- Track sizing: rows ---
	// Rows run the track sizing algorithm at the grid's available block
	// size, indefinite without one; a definite min block size is what auto
	// rows stretch into then (CompleteTrackSizingAlgorithm(kForRows,
	// kLayout), grid_layout_algorithm.cc:429-430 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Size containment sizes only
	// the container's intrinsic block size (below), not its rows.
	rowAvailable := rowBlockBase
	rowMinAvailable := max(0, ResolveMinBlockSize(gla.style, wdm, gla.space, geom).Float64())

	// Under size containment the intrinsic block size is the grid's as if
	// empty: its explicit rows sized with no items, plus gaps; with an
	// indefinite block size, the block size it resolves to is the rows'
	// available size from the start (GridLayoutAlgorithm's constructor,
	// grid_layout_algorithm.cc:41-55; ComputeIntrinsicBlockSizeIgnoringChildren,
	// :508-530 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Ignoring
	// children, every auto-fit row is empty and collapses.
	containedIntrinsicBlockSize := 0.0
	if sizeContained {
		explicitRows := collapseAutoFitEmptyTracks(slices.Clone(rowTracks[:min(len(rowTracks), tree.lines.explicitRows)]), nil, false)
		emptyRows := gla.computeRowSizes(explicitRows, rowAvailable, rowMinAvailable, rowGap, nil, nil)
		containedIntrinsicBlockSize = gridTracksSpanSize(explicitRows, emptyRows, rowGap)
		if !hasExplicitBlock {
			// A percentage row gap resolves against that contained size
			// (grid_available_size_).
			rowAvailable = gla.clampBlockSize(containedIntrinsicBlockSize, wdm, geom)
			rowGap = resolveGap(gla.style, "row-gap", rowAvailable)
		}
	}
	// The first pass (CompleteTrackSizingAlgorithm(kForRows, kLayout),
	// grid_layout_algorithm.cc:429-430 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	rowSizes := gla.computeRowSizes(rowTracks, rowAvailable, rowMinAvailable, rowGap, items,
		gla.layoutRowContribution(colSizes, colGap, hasExplicitBlock))
	// rowsSizedAt is the available size the rows were last sized at, which
	// their track sizes resolved against.
	rowsSizedAt := rowAvailable
	// The rows' intrinsic block size is their first pass's span
	// (CalculateIntrinsicBlockSize after the first pass, :432-433), and the
	// block size it resolves to is what the rows are aligned in and sized
	// again in (:443-473).
	rowsIntrinsicBlockSize := gla.totalTrackSize(rowSizes, rowGap)
	if sizeContained {
		rowsIntrinsicBlockSize = containedIntrinsicBlockSize
	}
	resolvedBlockSize := gla.clampBlockSizeAround(rowsIntrinsicBlockSize, rowsIntrinsicBlockSize, wdm, geom)
	if hasExplicitBlock {
		resolvedBlockSize = gla.clampBlockSizeAround(explicitBlockSize, rowsIntrinsicBlockSize, wdm, geom)
	}
	// The additional pass (:443-490), with an indefinite block size, when
	// the rows depend on the available size (NeedsAdditionalLayoutPass,
	// grid_layout_utils.cc), or, whatever the block size, when an
	// orthogonal item's column contribution changes against its first-pass
	// rows (MayChangeBlockSizeDependentGridItemContributions, :1146-1162):
	// the columns are sized again against those rows, then the rows again,
	// at the resolved block size (:478-484).
	needsAdditionalPass := rowAvailable == Indefinite && gla.rowsDependOnAvailableSize(rowTracks)
	if sizing := gla.remeasureBlockSizeDependentItems(colSizing, rowSizes, rowGap); sizing != nil {
		if rerun := gla.sizeColumns(slices.Clone(colSets), contentInlineSize, colGap, sizing, gridSizingLayout); !slices.Equal(rerun, colSizes) {
			colSizes = rerun
			gla.layoutItemsAtColumns(items, colSizes, colGap, rowBlockBase)
			needsAdditionalPass = true
		}
	}
	if needsAdditionalPass {
		if rowAvailable == Indefinite {
			rowGap = resolveGap(gla.style, "row-gap", resolvedBlockSize)
		}
		rowSizes = gla.computeRowSizes(rowTracks, resolvedBlockSize, rowMinAvailable, rowGap, items,
			gla.layoutRowContribution(colSizes, colGap, hasExplicitBlock))
		rowsSizedAt = resolvedBlockSize
	}

	layoutData := &gridTrackGeometry{
		colSizes: colSizes, rowSizes: rowSizes,
		lines:  tree.lines,
		colGap: colGap, rowGap: rowGap,
		explicitBlockSize: rowBlockBase,
	}
	// Only a grid that fragments reads the rows' track sizes
	// (MinBlockSizeShouldEncompassIntrinsicSize).
	if InvolvedInBlockFragmentation(gla.space) {
		layoutData.rowTrackSizes = make([]gridTrackSize, len(rowTracks))
		for i, t := range rowTracks {
			layoutData.rowTrackSizes[i] = newGridTrackSize(t, columnAvailable(rowsSizedAt))
		}
	}

	// Re-layout items that have percentage heights or need stretching, in
	// their grid area.
	for _, item := range items {
		if b := gla.itemAreaSpaceBuilder(item, layoutData, 0); b != nil {
			item.result = layoutElement(gla.ctx, item.node, b.Build())
		}
	}

	// --- Track offsets ---
	// Compute content-distribution offsets (justify-content, align-content).
	justifyContent := "start"
	if v, ok := gla.style.Get("justify-content"); ok && v != "" {
		justifyContent = v
	}
	alignContent := "start"
	if v, ok := gla.style.Get("align-content"); ok && v != "" {
		alignContent = v
	}

	layoutData.colOffsets = gla.computeTrackOffsets(colSizes, colGap, contentInlineSize, justifyContent, numCols)
	// Rows align in the resolved block size (:458-473), as the columns in
	// the inline size: negative free space is not clamped (an unsafe
	// alignment by default).
	layoutData.rowOffsets = gla.computeTrackOffsets(rowSizes, rowGap, resolvedBlockSize, alignContent, numRows)
	// The gutter between two rows, content distribution included
	// (GridLayoutTrackCollection::GutterSize, grid_track_collection.h:269 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): computeTrackOffsets puts the
	// same one between every two rows.
	if numRows > 1 && len(rowSizes) > 0 {
		layoutData.rowGutterSize = layoutData.rowOffsets[1] - layoutData.rowOffsets[0] - rowSizes[0]
	}

	// The shared baselines from the items' final layout
	// (CompleteFinalBaselineAlignment, grid_layout_algorithm.cc:1334-1340 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	layoutData.colBaselines = gla.computeGridItemBaselines(items, true, numCols)
	layoutData.rowBaselines = gla.computeGridItemBaselines(items, false, numRows)

	return &GridBreakTokenData{
		GridItems:          items,
		GridLayoutSubtree:  layoutData,
		IntrinsicBlockSize: rowsIntrinsicBlockSize,
		OofChildren:        tree.oofChildren,
	}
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
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: subgrids and the
// gap geometry of gap decorations, of which only the row gaps' offsets are
// kept (GridGapAccumulator, grid_gap_accumulator.cc:57-100 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (gla *GridLayoutAlgorithm) PlaceGridItems(builder *BoxFragmentBuilder, geom FragmentGeometry, data *GridBreakTokenData, forFragmentation bool) {
	wdm := gla.space.WritingDirection
	layoutData := data.GridLayoutSubtree
	items := data.GridItems
	numRows := len(layoutData.rowOffsets)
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
		if layoutData.rowGutterSize > 0 && numRows > 1 {
			data.MainGaps = make([]MainGap, numRows-1)
			for i := range data.MainGaps {
				data.MainGaps[i].GapOffset = borderBoxStart + layoutData.rowOffsets[i+1] - layoutData.rowGutterSize/2
			}
		}
	}

	for _, item := range items {
		itemInline := gla.spannedSize(layoutData.colSizes, item.colStart, item.colEnd, layoutData.colGap)
		itemBlock := gla.spannedSize(layoutData.rowSizes, item.rowStart, item.rowEnd, layoutData.rowGap)

		// Item position = track offset + its alignment offset in the grid
		// area, margins included (grid_layout_algorithm.cc:1851-1877 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		margins := item.margins
		fragSize := ToLogicalSize(geomSizeToOld(item.result.Fragment.Size), wdm.WM)
		inlineBaselineOffset := layoutData.colBaselines.baselineOffset(item, true, itemInline, fragSize.InlineSize)
		blockBaselineOffset := layoutData.rowBaselines.baselineOffset(item, false, itemBlock, fragSize.BlockSize)
		inlineOffset := layoutData.colOffsets[item.colStart] + AlignmentOffset(itemInline, fragSize.InlineSize,
			margins.InlineStart, margins.InlineEnd, inlineBaselineOffset, item.columns.alignmentEdge(), item.columns.overflowSafe())
		blockOffset := layoutData.rowOffsets[item.rowStart] + AlignmentOffset(itemBlock, fragSize.BlockSize,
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
			builder.AddResult(item.node, item.result, offset, relativeOffset)
			baselines.accumulate(item, item.result, contentStart+blockOffset)
			builder.PropagateOOFPositionedInfo(item.result, item.style, offset, relativeOffset)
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
	baselines.accumulateRows(contentStart, layoutData.rowOffsets, layoutData.rowSizes, layoutData.rowBaselines)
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
// data.OffsetInStitchedContainer) in this fragment. Not ported: subgrids;
// gap decorations beyond the row gap suppressed at a break (PlaceGaps keeps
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
		return borderBoxStart + layoutData.rowOffsets[row] + data.RowOffsetAdjustments[row] + data.CumulativeGapOffsetAdjustment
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
			gridAreaBlockEndOffset := gridAreaBlockOffset +
				gla.spannedSize(layoutData.rowSizes, item.rowStart, item.rowEnd, layoutData.rowGap)

			// An item past the fragmentainer waits for the next one; inside
			// balanced columns it still says how much taller the columns
			// would have to be for it. An item before this fragment that
			// did not break is finished (:1906-1932; :2171-2187).
			if fragmentainerSpace != Indefinite && gridAreaBlockOffset >= fragmentainerSpace {
				if gla.space.IsInsideBalancedColumns && !gla.space.IsInitialColumnBalancingPass {
					enableSideEffects := gla.ctx.DisableLayoutSideEffects()
					result := layoutElement(gla.ctx, item.node, space)
					enableSideEffects()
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
			// much we should grow the row by (:2010-2045; :2265-2300). The
			// subgrid condition is always met: louis14 has no subgrid.
			fragmentBlockSize := NewLogicalFragment(wdm, result.Fragment).BlockSize()
			if minBlockSizeShouldEncompassIntrinsicSize &&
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
		layoutData.adjustSetOffsets(expansionRowSetIndex+1, maxRowExpansion)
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
		halfRowGapSize := layoutData.rowGutterSize / 2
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
			layoutData.adjustSingleSetOffset(targetRow, -spilloverDelta)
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
		builder.AddResult(f.item.node, f.result, offset, f.relativeOffset)
		builder.PropagateOOFPositionedInfo(f.result, f.item.style, offset, f.relativeOffset)
	}

	// Propagate the baselines.
	setGridBaselines(builder, baselines)

	if fragmentainerSpace != Indefinite {
		data.OffsetInStitchedContainer += fragmentainerSpace
	}
}

// gridSizingTree is a placed grid: its in-flow items with resolved lines,
// its out-of-flow children, and its track lists extended over the implicit
// grid. Layout and the intrinsic inline size computation both size it, so
// implicit tracks take part in each. Mirrors Blink's GridSizingTree, which
// GridLayoutAlgorithm::ComputeMinMaxSizes builds, running placement, before
// sizing columns (layout/grid/grid_layout_algorithm.cc:279-284 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as Layout does.
type gridSizingTree struct {
	items                []*gridItem
	oofChildren          []*LayoutInputNode
	colTracks, rowTracks []css.GridTrack
	numCols, numRows     int
	// lines resolves placement longhands against the explicit grid.
	lines gridLineResolver
}

// buildGridSizingTree places the grid's items. contentInlineSize and
// explicitBlockSize resolve repeat(auto-fill/auto-fit); a size of 0 or
// Indefinite gives one repetition. ignoreChildren places no items, as
// Blink's BuildGridSizingTreeIgnoringChildren.
func (gla *GridLayoutAlgorithm) buildGridSizingTree(contentInlineSize, explicitBlockSize float64, ignoreChildren bool) gridSizingTree {
	wdm := gla.space.WritingDirection
	// Parse grid template definitions with named lines.
	colTracks, colLineNames := gla.style.GetGridTemplateColumnsWithNames()
	rowTracks, rowLineNames := gla.style.GetGridTemplateRowsWithNames()
	blockBase := float64(Indefinite)
	if explicitBlockSize > 0 {
		blockBase = explicitBlockSize
	}
	rowGap := resolveGap(gla.style, "row-gap", blockBase)
	colGap := resolveGap(gla.style, "column-gap", contentInlineSize)
	autoFlow := gla.style.GetGridAutoFlow()

	// Parse grid-template-areas for named area placement.
	namedAreas := gla.style.GetGridTemplateAreas()

	// Build list of grid children (skip OOF and whitespace-only text nodes).
	// CSS Grid §6.1: contiguous runs of non-whitespace text directly inside
	// the grid container are wrapped into anonymous block-level grid items so
	// that they can be placed by the auto-placement algorithm. Mirrors the
	// flex container's buildFlexChildren behaviour (CSS Flexbox §4).
	var gridChildren []*LayoutInputNode
	if !ignoreChildren {
		gridChildren = buildGridChildren(gla.node, gla.style)
	}

	var items []*gridItem
	// oofChildren are the out-of-flow children, placed once the grid's
	// geometry is known (PlaceOutOfFlowItems).
	var oofChildren []*LayoutInputNode
	for _, child := range gridChildren {
		// Anonymous wrappers created by buildGridChildren have a style,
		// but original children that lost theirs (e.g. broken DOM) are
		// skipped defensively.
		childStyle := child.Style()
		if childStyle == nil {
			continue
		}
		pos := childStyle.GetPosition()
		if pos == css.PositionAbsolute || pos == css.PositionFixed {
			oofChildren = append(oofChildren, child)
			continue
		}
		if childStyle.GetDisplay() == css.DisplayNone {
			continue
		}
		childWDM := NewWritingDirectionMode(childStyle)
		items = append(items, &gridItem{
			node:     child,
			style:    childStyle,
			wdm:      wdm,
			colStart: -1,
			colEnd:   -1,
			rowStart: -1,
			rowEnd:   -1,
			colSpan:  1,
			rowSpan:  1,
			itemWDM:  childWDM,
			columns:  newGridItemAxisData(true, gla.style, wdm, childStyle, childWDM, gla.replacedHasNaturalSize(child, wdm, true)),
			rows:     newGridItemAxisData(false, gla.style, wdm, childStyle, childWDM, gla.replacedHasNaturalSize(child, wdm, false)),
		})
	}
	// Placement, and every pass after it, take the items in order-modified
	// document order: a stable sort by `order` when any item has a
	// non-initial one (GridNode::ConstructGridItems,
	// GridItems::SortByOrderProperty; grid/grid_node.cc:95-112,
	// grid/grid_item.cc:470-478 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if slices.ContainsFunc(items, func(item *gridItem) bool { return item.style.GetOrder() != 0 }) {
		slices.SortStableFunc(items, func(a, b *gridItem) int { return cmp.Compare(a.style.GetOrder(), b.style.GetOrder()) })
	}

	// Handle auto-fill/auto-fit BEFORE placement: repeat(auto-fill, …) /
	// repeat(auto-fit, …) is resolved against the container's free space
	// at layout time (CSS Grid 2 §7.2.2.1). Auto-placement and explicit
	// line resolution both depend on the final row and column counts, so we expand
	// the sentinels in both axes. Both axes expand auto-fill; when the available
	// size is indefinite, the repetition count resolves to 1 per CSS Grid 2 §7.2.2.1.
	colTracks = gla.expandAutoFillFit(colTracks, contentInlineSize, colGap)
	rowTracks = gla.expandAutoFillFit(rowTracks, explicitBlockSize, rowGap)

	// Resolve explicit placements from grid-column/grid-row/grid-area.
	// The explicit grid is as large as its template areas too
	// (GridLineResolver::ExplicitGridColumnCount / RowCount,
	// grid_line_resolver.cc:525-555 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	explicitCols, explicitRows := len(colTracks), len(rowTracks)
	for _, area := range namedAreas {
		explicitCols, explicitRows = max(explicitCols, area.ColEnd-1), max(explicitRows, area.RowEnd-1)
	}
	explicitCols, explicitRows = min(explicitCols, css.GridMaxTracks), min(explicitRows, css.GridMaxTracks)
	lines := gridLineResolver{
		explicitCols: explicitCols, explicitRows: explicitRows,
		colLineNames: colLineNames, rowLineNames: rowLineNames, namedAreas: namedAreas,
	}
	for _, item := range items {
		gla.resolveItemPlacement(item, lines)
	}

	// Auto-place items that don't have explicit positions.
	// The explicit grid's tracks always exist, its areas' included.
	numCols := explicitCols
	numRows := explicitRows
	// First, compute grid dimensions from explicit placements.
	for _, item := range items {
		if item.colEnd >= 0 && item.colEnd > numCols {
			numCols = item.colEnd
		}
		if item.rowEnd >= 0 && item.rowEnd > numRows {
			numRows = item.rowEnd
		}
	}
	// Auto-placement needs a column to place into. An itemless grid gets
	// no implicit track, as Blink places no item there.
	if numCols == 0 && len(items) > 0 {
		numCols = 1
	}

	// Auto-placement: fill unplaced items into the grid.
	gla.autoPlace(items, &numCols, &numRows, autoFlow)

	// Extend track definitions to cover all rows/columns.
	autoColTrack := gla.autoColumnTrack()
	autoRowTrack := css.GridTrack{Auto: true}
	if t := gla.style.GetGridAutoRows(); t != nil {
		autoRowTrack = *t
	}
	colTracks = gla.extendTracks(colTracks, numCols, autoColTrack)
	rowTracks = gla.extendTracks(rowTracks, numRows, autoRowTrack)

	// CSS Grid §7.2.2.1: auto-fit collapses empty tracks to 0px.
	colTracks = collapseAutoFitEmptyTracks(colTracks, items, true)
	rowTracks = collapseAutoFitEmptyTracks(rowTracks, items, false)

	return gridSizingTree{
		items: items, oofChildren: oofChildren,
		colTracks: colTracks, rowTracks: rowTracks,
		numCols: numCols, numRows: numRows,
		lines: lines,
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

// autoPlace fills unplaced items into the grid using auto-placement.
func (gla *GridLayoutAlgorithm) autoPlace(items []*gridItem, numCols, numRows *int, autoFlow string) {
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
			for c := 0; c < *numCols+1; c++ {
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
					if item.colEnd > *numCols {
						*numCols = item.colEnd
					}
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
					if item.rowEnd > *numRows {
						*numRows = item.rowEnd
					}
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
		if autoSize.Size > 0 || autoSize.Fr > 0 || autoSize.MinContent || autoSize.MaxContent {
			tracks = append(tracks, autoSize)
		} else {
			tracks = append(tracks, css.GridTrack{Auto: true})
		}
	}
	return tracks
}

// expandAutoFillFit expands auto-fill/auto-fit tracks based on available space.
// The repetitions are counted with the track sizes as LayoutUnits
// (CalculateAutomaticRepetitions, grid_layout_utils.cc:185 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) expandAutoFillFit(tracks []css.GridTrack, availableSize, gap float64) []css.GridTrack {
	if len(tracks) == 0 {
		return tracks
	}

	var result []css.GridTrack
	for _, t := range tracks {
		if (t.AutoFill || t.AutoFit) && len(t.AutoTemplate) > 0 {
			// Calculate template total size.
			templateSize := 0.0
			for _, at := range t.AutoTemplate {
				if at.Size > 0 {
					templateSize += truncateLength(at.Size)
				} else if at.MinSize > 0 {
					templateSize += truncateLength(at.MinSize)
				}
			}
			if templateSize <= 0 {
				templateSize = 1 // prevent division by zero
			}

			// Calculate how many repetitions fit.
			templateWithGap := templateSize + gap*float64(len(t.AutoTemplate)-1)
			reps := int(math.Floor((availableSize + gap) / (templateWithGap + gap)))
			if reps < 1 {
				reps = 1
			}

			for i := 0; i < reps; i++ {
				for _, at := range t.AutoTemplate {
					at.AutoFitExpanded = t.AutoFit
					result = append(result, at)
				}
			}
		} else {
			result = append(result, t)
		}
	}
	return result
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

// autoColumnTrack is the sizing function of an implicit column:
// grid-auto-columns, or auto.
func (gla *GridLayoutAlgorithm) autoColumnTrack() css.GridTrack {
	if t := gla.style.GetGridAutoColumns(); t != nil {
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

// spannedSize returns the total size of tracks from start to end (exclusive), including gaps.
func (gla *GridLayoutAlgorithm) spannedSize(sizes []float64, start, end int, gap float64) float64 {
	total := 0.0
	for i := start; i < end && i < len(sizes); i++ {
		total += sizes[i]
		if i > start {
			total += gap
		}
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

// totalTrackSize returns the total size of all tracks including gaps.
func (gla *GridLayoutAlgorithm) totalTrackSize(sizes []float64, gap float64) float64 {
	total := 0.0
	for i, s := range sizes {
		total += s
		if i > 0 {
			total += gap
		}
	}
	return total
}

// computeTrackOffsets computes the starting offset for each track. A
// position alignment applies negative free space too (unsafe by default);
// space-between, -around and -evenly distribute only non-negative free
// space, and are start-aligned with their gaps otherwise
// (ComputeFirstSetGeometry, grid_track_sizing_algorithm.cc:221-261 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) computeTrackOffsets(sizes []float64, gap, containerSize float64, contentAlign string, n int) []float64 {
	offsets := make([]float64, n)
	totalSize := gla.totalTrackSize(sizes, gap)
	freeSpace := containerSize - totalSize

	startOffset := 0.0
	adjustedGap := gap

	switch contentAlign {
	case "center":
		startOffset = freeSpace / 2
	case "end", "flex-end":
		startOffset = freeSpace
	case "space-between":
		if n > 1 && freeSpace >= 0 {
			adjustedGap = gap + freeSpace/float64(n-1)
		}
	case "space-around":
		if n > 0 && freeSpace >= 0 {
			extra := freeSpace / float64(n)
			startOffset = extra / 2
			adjustedGap = gap + extra
		}
	case "space-evenly":
		if freeSpace >= 0 {
			extra := freeSpace / float64(n+1)
			startOffset = extra
			adjustedGap = gap + extra
		}
	}

	offset := startOffset
	for i := 0; i < n; i++ {
		offsets[i] = offset
		if i < len(sizes) {
			offset += sizes[i]
		}
		offset += adjustedGap
	}
	return offsets
}

// gridItemInlineAutoBehavior is the behaviour of a grid item's auto
// size along the grid's inline axis: its column_auto_behavior
// (kStretchExplicit for `stretch`, kStretchImplicit for `normal`) when it
// stretches, fit-content otherwise (a replaced item under `normal`
// included). Mirrors the auto_behavior AxisEdgeFromItemPosition sets
// (grid_item.cc:48, :120-141 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func gridItemInlineAutoBehavior(item *gridItem, stretchInline bool) AutoSizeBehavior {
	if stretchInline {
		return item.columns.autoBehavior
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
// is a non-auto size property there.
func (gla *GridLayoutAlgorithm) implicitStretchYieldsToAspectRatio(item *gridItem, forColumns bool) bool {
	if item.axis(forColumns).autoBehavior != AutoSizeBehaviorStretchImplicit || !boxAspectRatio(gla.ctx, item.node, item.style).IsSet {
		return false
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

// gridTrackGeometry is the laid-out grid: each track's offset (content-box
// relative) and size, per axis, and the names that resolve grid lines.
// Stands in for Blink's GridLayoutData (with the GridPlacementData that
// ComputeOutOfFlowItemContainingRect reads), which a grid's break token
// keeps in its GridLayoutSubtree: louis14 has one track per set, a size per
// track where Blink derives it from two set offsets, and no subtree, as it
// has no subgrid.
type gridTrackGeometry struct {
	colOffsets, colSizes []float64
	rowOffsets, rowSizes []float64
	lines                gridLineResolver
	// colGap and rowGap are the resolved gaps, which a spanning item's
	// grid area includes.
	colGap, rowGap float64
	// rowGutterSize is the distance between two rows: the row gap and the
	// space align-content distributes between them
	// (GridLayoutTrackCollection::GutterSize, grid_track_collection.h:269 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	rowGutterSize float64
	// rowTrackSizes are the rows' track sizing functions, as they resolved
	// at the block size the rows were sized at (TrackSpanProperties in
	// Blink, grid_track_collection.h:35 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Set for a grid in a
	// fragmentation context only.
	rowTrackSizes []gridTrackSize
	// colBaselines and rowBaselines are the tracks' shared baselines.
	colBaselines, rowBaselines *gridTrackBaselines
	// explicitBlockSize is the grid's definite content block size, or
	// Indefinite.
	explicitBlockSize float64
}

// adjustSingleSetOffset moves the start of a row by delta, and with it the
// end of the row before: that one grows by delta and the moved one shrinks
// by it. row may be the line after the last row. Mirrors
// GridLayoutTrackCollection::AdjustSingleSetOffset
// (grid_track_collection.cc:559-563 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), where a set's size is the
// distance between two set offsets.
func (g *gridTrackGeometry) adjustSingleSetOffset(row int, delta float64) {
	if row > 0 {
		g.rowSizes[row-1] += delta
	}
	if row < len(g.rowOffsets) {
		g.rowOffsets[row] += delta
		g.rowSizes[row] -= delta
	}
}

// adjustSetOffsets moves the rows at and after row by delta: the row before
// it grows by delta. Mirrors GridLayoutTrackCollection::AdjustSetOffsets
// (grid_track_collection.cc:565-571 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (g *gridTrackGeometry) adjustSetOffsets(row int, delta float64) {
	if row > 0 {
		g.rowSizes[row-1] += delta
	}
	for i := row; i < len(g.rowOffsets); i++ {
		g.rowOffsets[i] += delta
	}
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
// / TrackEndOffset (grid_layout_algorithm.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func trackStartOffset(offsets, sizes []float64, line int) float64 {
	if line < len(offsets) {
		return offsets[line]
	}
	return trackEndOffset(offsets, sizes, line)
}

func trackEndOffset(offsets, sizes []float64, line int) float64 {
	if line == 0 {
		return offsets[0]
	}
	size := 0.0
	if line-1 < len(sizes) {
		size = sizes[line-1]
	}
	return offsets[line-1] + size
}

// ComputeOutOfFlowItemContainingRect returns the grid area an out-of-flow
// box is placed in: the padding box with each non-auto grid line's edge
// moved to that line. Mirrors GridLayoutAlgorithm::
// ComputeOutOfFlowItemContainingRect (grid_layout_algorithm.cc:2742-2791 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (g gridTrackGeometry) ComputeOutOfFlowItemContainingRect(style *css.Style, paddingBox gridArea) gridArea {
	colStart, colEnd := g.outOfFlowLines(style, true, len(g.colOffsets))
	rowStart, rowEnd := g.outOfFlowLines(style, false, len(g.rowOffsets))
	inlineStart, inlineEnd := paddingBox.offset.InlineOffset, paddingBox.offset.InlineOffset+paddingBox.size.InlineSize
	blockStart, blockEnd := paddingBox.offset.BlockOffset, paddingBox.offset.BlockOffset+paddingBox.size.BlockSize
	if len(g.colOffsets) > 0 {
		if colStart >= 0 {
			inlineStart = trackStartOffset(g.colOffsets, g.colSizes, colStart)
		}
		if colEnd >= 0 {
			inlineEnd = trackEndOffset(g.colOffsets, g.colSizes, colEnd)
		}
	}
	if len(g.rowOffsets) > 0 {
		if rowStart >= 0 {
			blockStart = trackStartOffset(g.rowOffsets, g.rowSizes, rowStart)
		}
		if rowEnd >= 0 {
			blockEnd = trackEndOffset(g.rowOffsets, g.rowSizes, rowEnd)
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
		inlineEdge, _, _ := axisEdgeFromItemPosition(true, false, true, gla.style, wdm, style, childWDM)
		blockEdge, _, _ := axisEdgeFromItemPosition(false, false, true, gla.style, wdm, style, childWDM)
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
// block size, intrinsic keywords there resolving against intrinsic.
func (gla *GridLayoutAlgorithm) clampBlockSizeAround(size, intrinsic float64, wdm WritingDirectionMode, geom FragmentGeometry) float64 {
	size = max(size, ResolveMinBlockSizeWithIntrinsic(gla.style, wdm, gla.space, geom, intrinsic))
	if maxBlock, hasMax := ResolveMaxBlockSizeWithIntrinsic(gla.style, wdm, gla.space, geom, intrinsic); hasMax {
		size = min(size, maxBlock)
	}
	return size
}

// clampBlockSize is the content block size an indefinite grid resolves to
// from its intrinsic block size (ComputeBlockSizeForFragment).
func (gla *GridLayoutAlgorithm) clampBlockSize(intrinsic float64, wdm WritingDirectionMode, geom FragmentGeometry) float64 {
	return gla.clampBlockSizeAround(intrinsic, intrinsic, wdm, geom)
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

// layoutItemsAtColumns lays each in-flow item out at its columns' size, its
// first pass (item.result, item.margins), whose block sizes the rows size
// from. blockSize is the grid's definite content block size, or Indefinite.
func (gla *GridLayoutAlgorithm) layoutItemsAtColumns(items []*gridItem, colSizes []float64, colGap, blockSize float64) {
	for _, item := range items {
		item.result, item.margins = gla.layoutItemAtColumns(item, colSizes, colGap, blockSize)
		item.availableBlockSize = blockSize
	}
}

// layoutItemAtColumns lays an in-flow item out at its columns' size, with
// blockSize (the grid's definite content block size, or Indefinite) as its
// available and percentage block size, and returns the result and its
// margins. The first pass and the row contributions' measures share it.
func (gla *GridLayoutAlgorithm) layoutItemAtColumns(item *gridItem, colSizes []float64, colGap, blockSize float64) (*LayoutResult, LogicalEdges) {
	// Compute the inline size available to this item (sum of spanned columns + gaps).
	itemInline := gla.spannedSize(colSizes, item.colStart, item.colEnd, colGap)
	size := LogicalSize{InlineSize: itemInline, BlockSize: blockSize}
	return layoutElement(gla.ctx, item.node, gla.itemSpaceBuilder(item, size, size).Build()),
		ResolveMargins(item.style, gla.space.WritingDirection, itemInline)
}

// itemSpaceBuilder starts an in-flow item's constraint space: its grid
// area's inline size is available.InlineSize, and available.BlockSize and
// percentage what its block size and percentages resolve against. Mirrors
// GridLayoutAlgorithm::CreateConstraintSpace (grid_layout_algorithm.cc:
// 1405-1455 @ feb46ee808abee961e9321277b70b55697d3f8ad; :1358-1408 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); its fragmentation setup is the
// caller's (PlaceGridItemsForFragmentation).
func (gla *GridLayoutAlgorithm) itemSpaceBuilder(item *gridItem, available, percentage LogicalSize) *ConstraintSpaceBuilder {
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
		SetInlineAutoBehavior(gridItemInlineAutoBehavior(item, stretchInline)).
		SetOrthogonalFallbackInlineSize(orthogonalFallbackSize(childWDM, gla.ctx)).
		SetOrthogonalFallbackBlockSize(gla.space.OrthogonalFallbackBlockSize).
		SetAvailableSize(available).
		SetPercentageResolutionSize(percentage).
		SetPercentageResolutionInlineSize(available.InlineSize).
		SetIsFixedInlineSize(stretchInline && !gla.implicitStretchYieldsToAspectRatio(item, true))
}

// itemAreaSpaceBuilder starts the constraint space of an item laid out in
// its final grid area: one whose block size is a percentage or stretches.
// It is nil for any other item, which keeps its layout at its columns'
// size. unavailableBlockSize is what the area lost to the fragments before
// (CreateConstraintSpaceForLayout's unavailable_block_size,
// grid_layout_algorithm.cc:1480-1483 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1433-1436 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) itemAreaSpaceBuilder(item *gridItem, layoutData *gridTrackGeometry, unavailableBlockSize float64) *ConstraintSpaceBuilder {
	wdm := gla.space.WritingDirection
	itemBlock := gla.spannedSize(layoutData.rowSizes, item.rowStart, item.rowEnd, layoutData.rowGap)
	// The item needs its full block size when that is a percentage or it
	// stretches: its rows auto behaviour stretches and its size in the
	// grid's block axis is auto (stretch applies only to auto sizes). The
	// logical block-size CSS property is "height" in HTB and "width" in
	// vertical modes.
	blockSizeProp := logicalBlockSizeProperty(wdm)
	blockSize, _ := item.style.Get(blockSizeProp)
	stretchBlock := item.rows.stretches() && (blockSize == "" || blockSize == "auto") &&
		!gla.implicitStretchYieldsToAspectRatio(item, false)
	if !(stretchBlock || propertyHasPercent(item.style, blockSizeProp)) || itemBlock <= 0 {
		return nil
	}
	itemInline := gla.spannedSize(layoutData.colSizes, item.colStart, item.colEnd, layoutData.colGap)
	availBlock := max(0, itemBlock-unavailableBlockSize-item.margins.BlockStart-item.margins.BlockEnd)
	// For orthogonal items, availBlock becomes the child's available InlineSize
	// (after axis swap in NewConstraintSpaceBuilder). Use the grid container's
	// explicit block-size when available so the child's inline is capped to the
	// visible row height. Without this, an overflowing auto row (row > container)
	// gives the child too much inline space, causing incorrect line-wrapping.
	reLayoutBlock := availBlock
	if wdm.IsOrthogonalTo(NewWritingDirectionMode(item.style)) &&
		layoutData.explicitBlockSize != Indefinite && layoutData.explicitBlockSize < availBlock {
		reLayoutBlock = layoutData.explicitBlockSize
	}
	// The grid area, with the item's inline auto behaviour (fit-content
	// unless it stretches): the item sizes itself, as on the first pass.
	return gla.itemSpaceBuilder(item,
		LogicalSize{InlineSize: itemInline, BlockSize: reLayoutBlock},
		LogicalSize{InlineSize: itemInline, BlockSize: availBlock}).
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
	enableSideEffects := gla.ctx.DisableLayoutSideEffects()
	result := layoutElement(gla.ctx, item.node, autoSpace)
	enableSideEffects()
	if token := result.BreakToken; token.IsBreakInside() && !token.IsAtBlockEnd {
		return true
	}
	// Compared in layout units, which the sizes Blink compares are: a
	// difference that rounds away is none.
	consumed := layoutunit.FromFloat64Round(previouslyConsumedBlockSize(autoSpace.BreakToken))
	blockSize := layoutunit.FromFloat64Round(NewLogicalFragment(gla.space.WritingDirection, result.Fragment).BlockSize())
	return autoSpace.AvailableSize.BlockSize.Less(consumed.Add(blockSize))
}

// itemSpaceBuilderForLayout starts the constraint space an item's final
// layout has: in its grid area (itemAreaSpaceBuilder), else at its columns'
// size as on the first pass, where unavailableBlockSize is not read: that
// item does not size from its area's block size.
func (gla *GridLayoutAlgorithm) itemSpaceBuilderForLayout(item *gridItem, layoutData *gridTrackGeometry, unavailableBlockSize float64) *ConstraintSpaceBuilder {
	if b := gla.itemAreaSpaceBuilder(item, layoutData, unavailableBlockSize); b != nil {
		return b
	}
	size := LogicalSize{
		InlineSize: gla.spannedSize(layoutData.colSizes, item.colStart, item.colEnd, layoutData.colGap),
		BlockSize:  item.availableBlockSize,
	}
	return gla.itemSpaceBuilder(item, size, size)
}
