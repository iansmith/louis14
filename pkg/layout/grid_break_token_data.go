package layout

import "slices"

// GridItemPlacementData is where PlaceGridItems put an item of a grid that
// fragments: PlaceGridItemsForFragmentation lays the item out from it in
// each fragment. Mirrors Blink's GridItemPlacementData
// (core/layout/grid/grid_break_token_data.h:24-40 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :16-29 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type GridItemPlacementData struct {
	// Offset is the item's offset in the stitched grid, alignment included.
	// Its block offset is from the grid's border-box block-start edge, as
	// Blink's; its inline offset is from the content box, as every louis14
	// grid offset is.
	Offset LogicalOffset
	// RelativeOffset is the item's relative-positioning offset: its
	// percentages resolve against the grid area, so the grid computes it.
	// Blink carries the insets (relative_insets); louis14 the offset they
	// resolve to (ComputeRelativeOffsetForBoxFragment).
	RelativeOffset LogicalOffset
	// HasDescendantThatDependsOnPercentageBlockSize: see
	// gridItemHasDescendantThatDependsOnPercentageBlockSize.
	HasDescendantThatDependsOnPercentageBlockSize bool
}

// GridBreakTokenData is what a grid's break token carries for its next
// fragment: the grid as it was sized once, and how far fragmentation has
// moved its rows. Mirrors Blink's GridBreakTokenData
// (core/layout/grid/grid_break_token_data.h:42-138 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :31-124 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// louis14 differences: a token's data is never written after the token is
// built. Blink adjusts the shared row offsets in place (GridLayoutData is
// reached through the token); a resumed louis14 fragment works on a copy
// (cloneForResume), because the column balancer lays a fragment out from
// the same incoming token more than once.
type GridBreakTokenData struct {
	// GridItems are the items with their final unfragmented layout
	// (grid_items).
	GridItems []*gridItem
	// GridLayoutSubtree is the sized grid (grid_layout_subtree). Blink's is
	// the root of a subtree of layout data, one node per subgrid; louis14
	// has no subgrid yet and carries the grid's own data.
	GridLayoutSubtree *gridTrackGeometry
	// IntrinsicBlockSize is the stitched grid's intrinsic block size
	// (intrinsic_block_size), growing as rows expand or move to the next
	// fragmentainer. Blink's includes the border and padding; this is the
	// content box's, as louis14's grid sizes are.
	IntrinsicBlockSize float64
	// OffsetInStitchedContainer is how far into the stitched grid, from its
	// border-box block-start edge, the next fragment starts
	// (offset_in_stitched_container). It has no block-end padding and no
	// cloned box decorations in it.
	OffsetInStitchedContainer float64
	// GridItemsPlacementData is parallel to GridItems.
	GridItemsPlacementData []GridItemPlacementData
	// RowOffsetAdjustments[i] is how far row i was pushed down to start in
	// a later fragmentainer, one entry per row and one for the end
	// (row_offset_adjustments).
	RowOffsetAdjustments []float64
	// RowBreakBetween[i] is the break-between value at row line i: the
	// items' break-after before it joined with the break-before after it
	// (row_break_between).
	RowBreakBetween []string
	// OofChildren are the out-of-flow children whose static position is in
	// a later fragment (oof_children).
	OofChildren []*LayoutInputNode
	// MainGaps are the unfragmented grid's row gaps, offsets from the
	// grid's border-box block-start edge: MainGaps[i] is the gap after row
	// i. They stand in for the main gaps of Blink's full_gap_geometry and
	// for track_idx_to_set_idx, which maps gap i to the set before it
	// (GridGapAccumulator::GetRowGapToSetIndicesMap,
	// grid_gap_accumulator.cc:57-100 @
	// feb46ee808abee961e9321277b70b55697d3f8ad): louis14 has a set per
	// track, so that set is i.
	//
	// not ported: gap decorations. louis14's GapGeometry is built for
	// multicol only; a grid builds none, so the rest of full_gap_geometry
	// and column_gaps_segment_ranges_start_indices are left out, and a
	// gap's blocked flag is set without its segment ranges.
	MainGaps []MainGap
	// CumulativeGapOffsetAdjustment is how far suppressing row gaps at
	// fragmentainer breaks has pulled the later rows up (zero or negative;
	// cumulative_gap_offset_adjustment).
	CumulativeGapOffsetAdjustment float64
	// FirstUnprocessedRowGapIdx indexes MainGaps
	// (first_unprocessed_row_gap_idx).
	FirstUnprocessedRowGapIdx int
}

// cloneForResume copies what PlaceGridItemsForFragmentation writes: the item
// offsets, the row offset adjustments and the rows' offsets and sizes.
func (d *GridBreakTokenData) cloneForResume() *GridBreakTokenData {
	c := *d
	layoutData := *d.GridLayoutSubtree
	layoutData.rowOffsets = slices.Clone(layoutData.rowOffsets)
	layoutData.rowSizes = slices.Clone(layoutData.rowSizes)
	c.GridLayoutSubtree = &layoutData
	c.GridItemsPlacementData = slices.Clone(d.GridItemsPlacementData)
	c.RowOffsetAdjustments = slices.Clone(d.RowOffsetAdjustments)
	return &c
}
