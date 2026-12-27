package layout

import (
	"math"
	"slices"

	"louis14/pkg/css"
)

// gridLayoutSubtree is what a subgrid is given by the grid it takes tracks
// from, in its constraint space: its node of that grid's sizing tree, whose
// items reach the nodes of its own subgrids. While the tree is sized the
// tracks are not final, and the subgrid's intrinsic inline size comes from the
// node's sizing items. Mirrors GridLayoutSubtree (grid_subtree.h:46 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and, before the tracks are final,
// GridSizingSubtree (grid_sizing_tree.h:250 @ the same commit).
type gridLayoutSubtree struct {
	node  *gridSizingNode
	stage gridSubtreeStage
	// needsMinMaxSizes is set when the subgrid's intrinsic inline size was
	// asked for when it has none (minMaxSizes)
	// (needs_to_compute_min_max_sizes in
	// CalculateInitialFragmentGeometryForSubgrid, grid_layout_utils.cc:1130 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :901 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	needsMinMaxSizes bool
}

type gridSubtreeStage uint8

const (
	// gridSubtreeBuilding: the tree is not complete, or its tracks are being
	// reset, so the subgrid has no intrinsic sizes.
	gridSubtreeBuilding gridSubtreeStage = iota
	gridSubtreeSizing
	gridSubtreeFinal
)

// isBeingSized reports whether subtree is a subgrid's whose tree has no final
// tracks yet.
func (subtree *gridLayoutSubtree) isBeingSized() bool {
	return subtree != nil && subtree.stage != gridSubtreeFinal
}

// subgridMeasure keys the layout of a subgrid as a grid of its own by all that
// it depends on: the space has no subgrid's subtree, so no tracks of the parent.
type subgridMeasure struct {
	node  *LayoutInputNode
	space ConstraintSpace
}

// subgridCaches is what a LayoutContext keeps of the subgrids laid out with it.
type subgridCaches struct {
	// measures are the layouts of subgrids that a grid takes baselines from
	// while it computes them (keepSubgridMeasures); nil otherwise.
	measures map[subgridMeasure]*LayoutResult
	// minMaxSizes are the intrinsic sizes of subgrids (intrinsicSizes).
	minMaxSizes map[*LayoutInputNode]*subgridMinMaxSizesCache
}

// keepSubgridMeasures starts a scope in which the measures of subgrids
// (layoutSubgridForBaseline) are kept, unless one is open, and returns the
// function that ends it. A subgrid in a measured subgrid is measured again for
// each of the grids around it, mostly in the same space, which would double the
// layouts at every level. Stands in for the measure cache that Blink has on the
// box and keeps until the box needs layout (LayoutBox::measure_cache_,
// layout_box.h:1332, filled and cleared at layout_box.cc:2595-2616 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); here they last while no box stores
// a layout (dropSubgridMeasures).
//
// The layouts still double where an item is laid out to size its rows and again
// in them: at every other level for ordinary grids in subgrids that take their
// rows from their parent, and at every level for stretched items of ordinary
// grids in auto rows.
func (ctx *LayoutContext) keepSubgridMeasures() func() {
	if ctx.subgrids.measures != nil {
		return func() {}
	}
	ctx.subgrids.measures = map[subgridMeasure]*LayoutResult{}
	return func() { ctx.subgrids.measures = nil }
}

// dropSubgridMeasures drops the measures kept so far when the layout that
// follows stores its results, scrollbars included, on the boxes that they were
// measured from, and returns the function to call after it.
func (ctx *LayoutContext) dropSubgridMeasures() func() {
	if ctx.subgrids.measures == nil || ctx.LayoutSideEffectsDisabled() {
		return func() {}
	}
	kept := ctx.subgrids.measures
	clear(kept)
	ctx.subgrids.measures = nil
	return func() { ctx.subgrids.measures = kept }
}

// subgriddedAreaInParent is the area of its parent grid whose tracks and
// lines the subgrid takes, in the subgrid's own columns and rows; an axis with
// tracks of its own is not definite. Mirrors SubgriddedAreaInParent
// (grid_layout_utils.cc:838-857 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :620-639 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (item *gridItem) subgriddedAreaInParent() subgridArea {
	area := subgridArea{
		columns: gridSpan{start: item.colStart, end: item.colEnd, definite: item.columns.isSubgridded},
		rows:    gridSpan{start: item.rowStart, end: item.rowEnd, definite: item.rows.isSubgridded},
	}
	if !item.isParallelWithGrid() {
		area.columns, area.rows = area.rows, area.columns
	}
	return area
}

// isSubgridded reports whether node takes its tracks in the axis from its
// parent grid.
func (node *gridSizingNode) isSubgridded(forColumns bool) bool {
	return node.layoutData.lines.isSubgridded(forColumns)
}

// tracks is the grid's collection of tracks in one axis.
func (g *gridTrackGeometry) tracks(forColumns bool) *gridLayoutTrackCollection {
	if forColumns {
		return &g.columns
	}
	return &g.rows
}

func (node *gridSizingNode) tracks(forColumns bool) *gridLayoutTrackCollection {
	return node.layoutData.tracks(forColumns)
}

// forEachSubgrid calls f for each subgrid among node's own items (ForEachSubgrid,
// grid_layout_utils.h:286-334 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :226-263 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) forEachSubgrid(f func(item *gridItem, subgrid *gridSizingNode)) {
	if !node.hasSubgrids() {
		return
	}
	for _, item := range node.items {
		if item.subgrid != nil {
			f(item, item.subgrid)
		}
	}
}

// relativeDirection is the axis of the subgrid that runs along the grid's
// columns (forColumns) or rows (RelativeDirectionInSubgrid,
// grid_item.h:235-240 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (item *gridItem) relativeDirection(forColumns bool) bool {
	return forColumns == item.isParallelWithGrid()
}

// owner is the grid that a subgridded item is an item of, the item there, and
// whether that grid's columns are the axis that runs along the columns
// (forColumns) or rows of the grid the item was added to
// (appendSubgriddedItems).
func (item *gridItem) owner(forColumns bool) (node *gridSizingNode, ownItem *gridItem, ownColumns bool) {
	return item.parent, item.ownItem, forColumns != item.ownItem.wdm.IsOrthogonalTo(item.wdm)
}

// ownerOf is owner for a sizing item of node, which may be its own.
func (node *gridSizingNode) ownerOf(item *gridItem, forColumns bool) (owner *gridSizingNode, ownItem *gridItem, ownColumns bool) {
	if item.ownItem == nil {
		return node, item, forColumns
	}
	return item.owner(forColumns)
}

// takeOwnLayout gives a subgridded item the layout of the item it stands for.
func (item *gridItem) takeOwnLayout() {
	if own := item.ownItem; own != nil {
		item.result, item.margins = own.result, LogicalToLogical(own.margins, own.wdm, item.wdm)
	}
}

// layoutSubtree is what the item's constraint space holds at stage when it is
// a subgrid.
func (item *gridItem) layoutSubtree(stage gridSubtreeStage) *gridLayoutSubtree {
	if item.subgrid == nil {
		return nil
	}
	return &gridLayoutSubtree{node: item.subgrid, stage: stage}
}

// itemsForSizing is the items that size node's tracks in one axis.
func (node *gridSizingNode) itemsForSizing(forColumns bool) []*gridItem {
	if !node.hasSubgrids() {
		return node.items
	}
	var items []*gridItem
	for _, item := range node.sizingItems {
		if item.axis(forColumns).isConsideredForSizing {
			items = append(items, item)
		}
	}
	return items
}

// buildSubgrids builds the nodes of the subgrids among node's items, and the
// list of the items that size node's tracks. The subgrids need sizes for the
// automatic repetitions of the axes that are their own, so the tracks of a
// fixed size are resolved before. Mirrors the second half of
// BuildGridSizingSubtree (grid_layout_utils.cc:928-1010 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :706-788 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) buildSubgrids(tree *gridSizingTree, node *gridSizingNode) {
	if !slices.ContainsFunc(node.items, (*gridItem).isSubgrid) {
		return
	}
	node.initializeTrackCollection(true, gridTrackSize.definiteSize)
	node.initializeTrackCollection(false, gridTrackSize.definiteSize)
	for _, item := range node.items {
		if !item.isSubgrid() {
			continue
		}
		subgrid := NewGridLayoutAlgorithm(gla.ctx, item.node, ConstraintSpace{})
		item.subgrid = &gridSizingNode{algorithm: subgrid, parent: node, item: item}
		item.subgrid.updateGeometry(gridSubtreeBuilding)
		subgrid.buildGridSizingSubtree(tree, item.subgrid, false)
	}
	node.appendSubgriddedItems()
}

// appendSubgriddedItems adds the items of node's subgrids, at any depth, to
// the items that size node's tracks: built again in node's axes, with their
// lines translated to node's tracks. The list grows while it is walked, so an
// added item that is a subgrid itself has its items added too. Mirrors
// GridNode::AppendSubgriddedItems (grid_layout_utils.h:378-432) and
// AdjustSubgriddedItemSpan (grid_node.cc:139-177 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) appendSubgriddedItems() {
	wdm := node.algorithm.space.WritingDirection
	node.sizingItems = slices.Clone(node.items)
	for i := 0; i < len(node.sizingItems); i++ {
		subgridItem := node.sizingItems[i]
		if !subgridItem.columns.mustConsiderGridItems && !subgridItem.rows.mustConsiderGridItems {
			continue
		}
		context := gridItemContext{
			container: subgridItem.style, containerWDM: subgridItem.itemWDM, rootWDM: wdm,
			centralBaseline: subgridItem.itemWDM.UsesCentralBaselineWithStyle(subgridItem.style),
			considerColumns: subgridItem.columns.mustConsiderGridItems,
			considerRows:    subgridItem.rows.mustConsiderGridItems,
		}
		subgrid := subgridItem.subgrid
		for _, ownItem := range subgrid.items {
			item := node.algorithm.newGridItem(ownItem.node, ownItem.style, context)
			item.ownItem, item.parent, item.subgrid = ownItem, subgrid, ownItem.subgrid
			item.colStart, item.colEnd = subgridItem.adjustSubgriddedItemSpan(ownItem, true)
			item.rowStart, item.rowEnd = subgridItem.adjustSubgriddedItemSpan(ownItem, false)
			node.sizingItems = append(node.sizingItems, item)
		}
	}
}

// adjustSubgriddedItemSpan is the span of an item of the subgrid in one axis
// of the grid that the subgrid is placed in, in that grid's tracks when the
// subgrid takes its tracks from it there.
func (item *gridItem) adjustSubgriddedItemSpan(ownItem *gridItem, forColumns bool) (start, end int) {
	start, end = ownItem.span(item.relativeDirection(forColumns))
	axis := item.axis(forColumns)
	if !axis.mustConsiderGridItems {
		return start, end
	}
	areaStart, areaEnd := item.span(forColumns)
	if axis.isOppositeDirection {
		size := areaEnd - areaStart
		start, end = size-end, size-start
	}
	return areaStart + start, areaStart + end
}

// definiteSize is the size of a track that has a fixed one whatever its items,
// while the grid sizing tree is built.
func (s gridTrackSize) definiteSize() (float64, bool) {
	return s.min.length, s.hasFixedMin() && s.hasFixedMax() && s.min.length >= s.max.length
}

// initializeTrackCollection resets node's tracks in one axis to what is known
// before they are sized: the gutter, the tracks that knownSize gives a size
// (the others are NaN) and, in a subgridded axis, the extra margins. Mirrors
// InitializeTrackCollection and CacheDefiniteSetsGeometry
// (grid_layout_utils.cc:1214-1234, grid_track_collection.cc:1051-1092 @
// feb46ee808abee961e9321277b70b55697d3f8ad; grid_layout_utils.cc:987-1007 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) initializeTrackCollection(forColumns bool, knownSize func(gridTrackSize) (float64, bool)) {
	if node.isSubgridded(forColumns) {
		node.inheritTracks(forColumns)
		return
	}
	collection := node.tracks(forColumns)
	node.buildSets(forColumns)
	collection.sizes = make([]float64, len(collection.trackSizes))
	for i, trackSize := range collection.trackSizes {
		size, known := knownSize(trackSize)
		if !known {
			size = math.NaN()
		}
		collection.sizes[i] = size
	}
	collection.setOffsets(0, collection.gap)
}

// buildSets resolves node's own tracks in one axis, and their gutter, against
// the available size as it is now known; setTemplates returns them. Tracks that
// are all of a fixed size are not laid out again when the subgrid is measured,
// and so keep the offsets they have (completeTrackSizes). Mirrors
// GridSizingTrackCollection::BuildSets (grid_track_collection.cc:1120-1135 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) buildSets(forColumns bool) {
	gla, collection := node.algorithm, node.tracks(forColumns)
	*node.setsAvailableSize.axis(forColumns) = gla.availableSize(forColumns)
	templates, available := node.setTemplates(forColumns)
	collection.gap = resolveGap(gla.style, gapProperty(forColumns), available)
	collection.trackSizes = newGridTrackSizes(templates, available)
	if !collection.hasNonDefiniteTrack() {
		collection.resetGutterKeepingOffsets()
	}
}

// inheritTracks takes node's tracks in a subgridded axis from its parent, with
// what is known of them. Mirrors CreateSubgridTrackCollection
// (grid_layout_utils.cc:1151-1180 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :922-952 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) inheritTracks(forColumns bool) {
	parentTracks := node.parent.tracks(node.item.relativeDirection(forColumns))
	*node.tracks(forColumns) = parentTracks.createSubgridTrackCollection(node.trackSpanInParent(forColumns, parentTracks))
}

// trackSpanInParent is where node takes its tracks in a subgridded axis from
// in parentTracks, its parent's.
func (node *gridSizingNode) trackSpanInParent(forColumns bool, parentTracks *gridLayoutTrackCollection) subgridTrackSpan {
	gla, item := node.algorithm, node.item
	inParentColumns := item.relativeDirection(forColumns)
	wdm := gla.space.WritingDirection
	margins, edges := ResolveMargins(gla.style, wdm, gla.space.PercentageResolutionInlineSize), node.geometry.BorderBoxPadding()
	span := subgridTrackSpan{isOppositeDirection: item.axis(inParentColumns).isOppositeDirection}
	span.begin, span.end = item.span(inParentColumns)
	if forColumns {
		span.outerStart = margins.InlineStart + edges.InlineStart
		span.outerEnd = margins.InlineEnd + edges.InlineEnd
	} else {
		span.outerStart = margins.BlockStart + edges.BlockStart
		span.outerEnd = margins.BlockEnd + edges.BlockEnd
	}
	// The `normal` gap of a subgrid is its parent's gutter (CalculateGutterSize,
	// grid_track_sizing_algorithm.cc:156-177 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	span.gutter = parentTracks.gutterSize
	if gap, ok := gla.style.ResolveGap(gapProperty(forColumns), gla.availableSize(forColumns)); ok {
		span.gutter = truncateLength(gap)
	}
	return span
}

// definiteAreaSize is the size of the area of an item of a grid with
// subgrids in one axis, Indefinite while it spans a track of an unknown size.
func (g *gridTrackGeometry) definiteAreaSize(item *gridItem, forColumns bool) float64 {
	size := g.tracks(forColumns).subgridAreaSize(item.span(forColumns))
	if math.IsNaN(size) {
		return Indefinite
	}
	return size
}

// subgridArea is definiteAreaSize in both axes.
func (g *gridTrackGeometry) subgridArea(item *gridItem) LogicalSize {
	return LogicalSize{InlineSize: g.definiteAreaSize(item, true), BlockSize: g.definiteAreaSize(item, false)}
}

// subgridSpaceBuilder starts the constraint space of the subgrid item in area.
// Its size is fixed to its area, less its margins, in a subgridded axis, and
// in the other one follows the rules of any item; its available inline size is
// without its margins, as a fixed or shrink-to-fit size is taken from it. stage
// is what the subgrid is told of its tracks. Mirrors
// CreateConstraintSpaceForLayout (grid_layout_algorithm.cc:1457-1505 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1410-1458 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) subgridSpaceBuilder(item *gridItem, area LogicalSize, unavailableBlockSize float64, stage gridSubtreeStage) *ConstraintSpaceBuilder {
	item.margins = ResolveMargins(item.style, gla.space.WritingDirection, max(0, area.InlineSize))

	available := area
	if area.InlineSize != Indefinite {
		available.InlineSize = max(0, area.InlineSize-item.margins.InlineStart-item.margins.InlineEnd)
	}
	stretchBlock := item.rows.isSubgridded || gla.shouldStretchBlock(item)
	if area.BlockSize != Indefinite {
		area.BlockSize = max(0, area.BlockSize-unavailableBlockSize)
		available.BlockSize = area.BlockSize
		if stretchBlock {
			available.BlockSize = max(0, area.BlockSize-item.margins.BlockStart-item.margins.BlockEnd)
		}
	}
	b := gla.itemSpaceBuilder(item, available, area, stretchBlock).
		SetPercentageResolutionInlineSize(max(0, area.InlineSize)).
		SetIsFixedBlockSize(stretchBlock && area.BlockSize != Indefinite).
		SetGridLayoutSubtree(item.layoutSubtree(stage))
	if item.columns.isSubgridded {
		b.SetIsFixedInlineSize(area.InlineSize != Indefinite)
	} else if area.InlineSize == Indefinite {
		// Nothing to stretch to: an auto inline size is the min-content size
		// (ComputeInlineSizeForFragmentInternal, length_utils.cc:555-558 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		b.SetIsFixedInlineSize(false).SetInlineAutoBehavior(AutoSizeBehaviorFitContent)
	}
	if area.BlockSize == Indefinite && !item.isParallelWithGrid() {
		// The same for an orthogonal item, which gets no fallback for the
		// indefinite size either (CreateConstraintSpace's
		// adjust_inline_size_if_needed, :1417 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		fallback := b.space.OrthogonalFallbackInlineSize
		b.SetOrthogonalFallbackInlineSize(0).SetAvailableSize(available).SetOrthogonalFallbackInlineSize(fallback)
	}
	return b
}

// updateGeometry computes the space, the fragment geometry and the available
// size of the subgrid node from what is known of its area in its parent.
// Mirrors CalculateInitialFragmentGeometryForSubgrid
// (grid_layout_utils.cc:1098-1149 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :875-920 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) updateGeometry(stage gridSubtreeStage) {
	node.updateGeometryInArea(node.parent.layoutData.subgridArea(node.item), stage)
}

// updateGeometryInArea is updateGeometry in area, in the parent grid's axes.
func (node *gridSizingNode) updateGeometryInArea(area LogicalSize, stage gridSubtreeStage) {
	gla := node.algorithm
	gla.space = node.parent.algorithm.subgridSpaceBuilder(node.item, area, 0, stage).Build()
	subtree, isIndefiniteLength := gla.space.GridLayoutSubtree, gla.isInlineSizeIndefiniteLength()
	if isIndefiniteLength {
		// Its min size alone may read the intrinsic sizes: to compute them
		// sizes the subgrid's own tracks again.
		subtree.stage = gridSubtreeBuilding
	}
	geom := gla.calculateInitialFragmentGeometry()
	if isIndefiniteLength {
		subtree.stage, subtree.needsMinMaxSizes = stage, false
		geom.BorderBoxSize.InlineSize = gla.minInlineSize(geom) + geom.InlineBorderPadding()
	}
	// An intrinsic geometry, without an inline size, when the size depends on
	// tracks that are not known yet.
	inlineSize := max(0, geom.BorderBoxSize.InlineSize-geom.InlineBorderPadding())
	if subtree.needsMinMaxSizes || gla.space.AvailableSize.InlineSize.Float64() == Indefinite &&
		!isIndefiniteLength && !gla.hasDefiniteInlineSize(geom) {
		inlineSize, geom = Indefinite, gla.intrinsicGeometry(geom)
	}
	node.geometry = geom
	gla.setGridAvailableSize(geom, inlineSize)
	if node.layoutData != nil {
		node.setExplicitBlockSize(geom)
	}
}

// setExplicitBlockSize gives the subgrid's rows its available block size, which
// under size containment is that of its row definitions when geom has none (the
// constructor of GridLayoutAlgorithm, grid_layout_algorithm.cc:43-57 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) setExplicitBlockSize(geom FragmentGeometry) {
	gla := node.algorithm
	if gla.gridAvailableSize.BlockSize == Indefinite && gla.style.ShouldApplySizeContainment() {
		gla.gridAvailableSize.BlockSize = gla.clampBlockSize(gla.computeIntrinsicBlockSizeIgnoringChildren(node), gla.space.WritingDirection, geom)
	}
	node.layoutData.explicitBlockSize = gla.gridAvailableSize.BlockSize
}

// isInlineSizeIndefiniteLength reports whether the subgrid's inline size is a
// percentage, or `stretch`, of a size that is not known. Blink takes that for a
// size of -1, which its min size raises, and not for one that depends on the
// tracks (ResolveInlineLengthInternal and
// ComputeInlineSizeForFragmentInternal, length_utils.cc:47-76, :520-600 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) isInlineSizeIndefiniteLength() bool {
	prop := logicalInlineSizeProperty(gla.space.WritingDirection)
	value, _ := gla.style.Get(prop)
	return !gla.space.IsFixedInlineSize && (isIndefinitePercentageInlineLength(value, gla.space) ||
		isStretch(gla.style, prop) && isIndefiniteAvailableSize(gla.space.AvailableSize.InlineSize.Float64()))
}

// minInlineSize is the subgrid's min inline size, content-box.
func (gla *GridLayoutAlgorithm) minInlineSize(geom FragmentGeometry) float64 {
	wdm := gla.space.WritingDirection
	prop := logicalInlineSizeProperty(wdm)
	return max(0, computeMinMaxInlineSizes(gla.style, wdm, gla.space, geom, "min-"+prop, "max-"+prop,
		gla.space.GridLayoutSubtree.minMaxSizes, fitContentModeNormal, Indefinite, false).MinContent)
}

// hasDefiniteInlineSize reports whether the grid's inline size is a length
// that resolves without an available size.
func (gla *GridLayoutAlgorithm) hasDefiniteInlineSize(geom FragmentGeometry) bool {
	_, ok := ResolveInlineSize(gla.style, gla.space.WritingDirection, gla.space, geom)
	return ok
}

// intrinsicGeometry is what the subgrid is measured with, given its initial
// geometry: without an inline size (the caller's), and so with the whole
// scrollbar, which is otherwise clamped to a box that is narrower, and without a
// block size that is the inline size transferred through its aspect-ratio
// (CalculateInitialFragmentGeometry with is_intrinsic, grid_node.cc:188, :211 @
// feb46ee808abee961e9321277b70b55697d3f8ad; length_utils.cc:1710-1737 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) intrinsicGeometry(geom FragmentGeometry) FragmentGeometry {
	wdm := gla.space.WritingDirection
	geom.Scrollbar = gla.currentScrollbars()
	if geom.BorderBoxSize.BlockSize != Indefinite && gla.style.GetAspectRatio().IsSet &&
		resolveInitialBorderBoxBlockSize(gla.style, wdm, gla.space, geom.borderPadding(), logicalBlockSizeValue(gla.style, wdm)) == Indefinite {
		geom.BorderBoxSize.BlockSize = Indefinite
	}
	return geom
}

// calculateInitialFragmentGeometry is the grid's initial geometry. A subgrid
// fills its area in a subgridded axis: a size its style gives it there, or a
// limit to one, does not apply (ComputeInlineSizeForFragment and
// ComputeBlockSizeForFragment return the available size of a fixed axis,
// length_utils.cc:606-608, :909-916 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) calculateInitialFragmentGeometry() FragmentGeometry {
	geom := CalculateInitialFragmentGeometry(gla.ctx, gla.node, gla.style, gla.space.WritingDirection, gla.space)
	if subtree := gla.space.GridLayoutSubtree; subtree != nil {
		area := subtree.node.item.subgriddedAreaInParent()
		if area.columns.definite && gla.space.IsFixedInlineSize {
			geom.BorderBoxSize.InlineSize = gla.space.AvailableSize.InlineSize.Float64()
		}
		if area.rows.definite {
			geom.BorderBoxSize.BlockSize = Indefinite
			if gla.space.IsFixedBlockSize {
				geom.BorderBoxSize.BlockSize = gla.space.AvailableSize.BlockSize.Float64()
			}
		}
	}
	return geom
}

// initializeTracks resets the tracks of node and of its subgrids along one
// axis of node to what is known before they are sized, updating the geometry of
// the subgrids to it, without their intrinsic sizes
// (InitializeTrackSizesForEachSubgrid, grid_layout_utils.h:434-449 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Mirrors InitializeTrackSizes
// (grid_layout_algorithm.cc:1054-1127 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1038-1111 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), where a track is known when its
// growth limit is (CacheInitializedSetsGeometry, grid_track_collection.cc:1072 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) initializeTracks(forColumns bool) {
	node.initializeTrackCollection(forColumns, gridTrackSize.initialGrowthLimit)
	*node.initialSetsAvailableSize.axis(forColumns) = *node.setsAvailableSize.axis(forColumns)
	if !node.isSubgridded(forColumns) {
		if !node.tracks(forColumns).hasNonDefiniteTrack() {
			node.finalizeTracks(forColumns)
		} else if node.parent != nil {
			node.root().hasIndefiniteStandaloneAxis = true
		}
		*node.baselines(forColumns) = nil
	}
	node.forEachSubgrid(func(item *gridItem, subgrid *gridSizingNode) {
		subgrid.updateGeometry(gridSubtreeBuilding)
		subgrid.initializeTracks(item.relativeDirection(forColumns))
	})
}

// setTemplates is node's own tracks in one axis and the available size that
// their sets were last built with (buildSets).
func (node *gridSizingNode) setTemplates(forColumns bool) ([]css.GridTrack, float64) {
	available := *node.setsAvailableSize.axis(forColumns)
	if forColumns {
		return node.colTracks, available
	}
	return node.rowTracks, available
}

// newSets is newGridSets for node's own tracks in one axis, which remember the
// sizing functions and gutter they were initialized with when those are others:
// a percentage track is auto, and a percentage gutter 0, until the available
// size is known.
func (node *gridSizingNode) newSets(forColumns bool) []gridSet {
	templates, available := node.setTemplates(forColumns)
	sets := newGridSets(templates, available)
	if initial := *node.initialSetsAvailableSize.axis(forColumns); initial != available {
		gutter := resolveGap(node.algorithm.style, gapProperty(forColumns), initial)
		initialSets := make([]initialGridSet, len(sets))
		for i, trackSize := range newGridTrackSizes(templates, initial) {
			initialSets[i] = initialGridSet{trackSize, gutter}
			sets[i].initial = &initialSets[i]
		}
	}
	return sets
}

// axis is the size along the columns (forColumns) or rows.
func (s *LogicalSize) axis(forColumns bool) *float64 {
	if forColumns {
		return &s.InlineSize
	}
	return &s.BlockSize
}

// finalizeTracks computes the offsets of node's own tracks in one axis from
// their sizes, aligned in the available size, or in their own when that is
// indefinite.
func (node *gridSizingNode) finalizeTracks(forColumns bool) {
	gla, tracks := node.algorithm, node.tracks(forColumns)
	available := gla.availableSize(forColumns)
	if available == Indefinite {
		available = tracks.calculateSetSpanSize(0, len(tracks.sizes))
	}
	contentAlign, _ := gla.style.Get(contentAlignmentProperty(forColumns))
	tracks.finalizeSetsGeometry(available, contentAlign)
}

// completeTrackSizes sizes the tracks of node, and then those of its
// subgrids, along one axis of node. Tracks of a fixed size keep their geometry
// from initializeTracks, their alignment in the available size known there
// included, and so do the tracks of a subgrid that takes no others from its
// parent. needsAdditionalPass, nil in a last pass, is set when the final rows
// of a grid change the area that a column contribution of one of its own items
// was measured in. Mirrors CompleteTrackSizingAlgorithm
// (grid_layout_algorithm.cc:1207-1270 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1191-1261 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) completeTrackSizes(forColumns bool, constraint gridSizingConstraint, needsAdditionalPass *bool) {
	switch {
	case !node.tracks(forColumns).hasNonDefiniteTrack():
	case node.isSubgridded(forColumns):
		node.inheritTracks(forColumns)
	default:
		sizes := node.computeUsedTrackSizes(forColumns, constraint)
		checkItems := !forColumns && needsAdditionalPass != nil && !*needsAdditionalPass
		var areas []float64
		if checkItems {
			areas = node.blockSizeDependentAreas()
		}
		node.tracks(forColumns).sizes = sizes
		node.finalizeTracks(forColumns)
		if checkItems {
			*needsAdditionalPass = !slices.Equal(areas, node.blockSizeDependentAreas())
		}
	}
	node.forEachSubgrid(func(item *gridItem, subgrid *gridSizingNode) {
		subgrid.updateGeometry(gridSubtreeSizing)
		subgrid.completeTrackSizes(item.relativeDirection(forColumns), constraint, needsAdditionalPass)
	})
}

// blockSizeDependentAreas is the block size of the area of each of node's own
// items whose contribution to node's columns depends on it, Indefinite when it
// is unknown. As in Blink, an item of a subgrid counts only where it sizes the
// subgrid's own columns (BlockSizeDependentGridItems,
// grid_layout_algorithm.cc:1131-1160 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) blockSizeDependentAreas() []float64 {
	var areas []float64
	for _, item := range node.items {
		if item.isSizingDependentOnBlockSize {
			areas = append(areas, node.layoutData.definiteAreaSize(item, false))
		}
	}
	return areas
}

// computeUsedTrackSizes is the sizes of node's own tracks in one axis, from
// the items of node and of its subgrids. The rows size for layout under every
// constraint (computeRowSizes). Mirrors ComputeUsedTrackSizes
// (grid_layout_algorithm.cc:1180-1205 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) computeUsedTrackSizes(forColumns bool, constraint gridSizingConstraint) []float64 {
	gla := node.algorithm
	minAvailable := gla.gridMinAvailableBlockSize
	if forColumns {
		minAvailable = 0
	}
	node.buildSets(forColumns)
	sets := node.newSets(forColumns)
	node.accommodateSubgridExtraMargins(sets, forColumns)
	items := node.measureSizingItems(sets, forColumns, constraint)
	if !forColumns {
		constraint = gridSizingLayout
	}
	return sizeTracks(sets, gla.availableSize(forColumns), minAvailable, node.tracks(forColumns).gap, items, constraint,
		gla.stretchesAutoTracks(contentAlignmentProperty(forColumns)))
}

// accommodateSubgridExtraMargins raises the base sizes of the intrinsic
// tracks that a subgrid spans to its margin, border and padding there, which
// an empty subgrid has too. Mirrors AccommodateSubgridExtraMargins
// (grid_layout_utils.cc:1356 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) accommodateSubgridExtraMargins(sets []gridSet, forColumns bool) {
	a := &gridTrackSizingAlgorithm{sets: sets}
	raise := func(set int, size float64) {
		if s := &sets[set]; s.trackSize.hasIntrinsicMin() && s.baseSize < size {
			s.increaseBaseSize(size)
		}
	}
	for _, item := range node.sizingItems {
		axis := item.axis(forColumns)
		if !axis.mustConsiderGridItems {
			continue
		}
		begin, end := item.span(forColumns)
		if !a.spansIntrinsic(&gridSizingItem{start: begin, end: end}) {
			continue
		}
		extra := item.subgrid.tracks(item.relativeDirection(forColumns)).extra
		if axis.isOppositeDirection {
			extra.start, extra.end = extra.end, extra.start
		}
		if end-begin == 1 {
			raise(begin, extra.start+extra.end)
		} else {
			raise(begin, extra.start)
			raise(end-1, extra.end)
		}
	}
}

// measureSizingItems measures the items that size node's own tracks in one
// axis: an item in its inline axis by its min-content and max-content sizes, in
// its block axis by its block size at the size of its columns, and a subgridded
// one with the extra margins of its own grid. Mirrors
// ContributionSizeForGridItem (grid_layout_algorithm.cc:582-821 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :577-814 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) measureSizingItems(sets []gridSet, forColumns bool, constraint gridSizingConstraint) []*gridSizingItem {
	gla := node.algorithm
	wdm := gla.space.WritingDirection
	items := node.itemsForSizing(forColumns)
	if forColumns && constraint == gridSizingMinContent ||
		(!forColumns || constraint == gridSizingLayout) && gla.availableSize(forColumns) != Indefinite {
		// The flexible tracks share a free space that is known, or none
		// (ExpandFlexibleTracks, grid_track_sizing_algorithm.cc:1238-1251 @
		// feb46ee808abee961e9321277b70b55697d3f8ad): the items that span no
		// intrinsic track are not measured, which would size the tracks of a
		// subgrid again.
		setTrackSpanProperties(items, sets, forColumns)
		items = slices.DeleteFunc(slices.Clone(items), func(item *gridItem) bool {
			return !item.axis(forColumns).spansIntrinsicTrack
		})
	}
	var measured []*gridSizingItem
	if forColumns {
		baselinesOf := func() (*gridTrackBaselines, map[*gridItem]gridBaselineFragment) {
			return node.layoutData.colBaselines, node.colFragments
		}
		measured = gla.columnSizingItems(sets, items, baselinesOf, func(item *gridItem) (gridColumnMeasure, float64) {
			switch {
			case !item.isParallelWithGrid():
				if item.subgrid == nil {
					item.isSizingDependentOnBlockSize = true
					node.root().hasBlockSizeDependentItem = true
				}
				blockSize, margins := node.blockMeasure(item, true, constraint)
				return func() (float64, float64) {
					size := blockSize() + margins.InlineSum()
					return size, size
				}, blockContributionEdges(item, wdm, margins).InlineSum()
			case item.subgrid != nil:
				around := inlineContributionEdges(item)
				return func() (float64, float64) {
					return around.contributions(gla.ownMinMaxSizes(item))
				}, around.withoutScrollbar
			}
			return node.ordinaryColumnContribution(item).measured()
		})
	} else {
		measured = gla.rowSizingItems(sets, items, func(item *gridItem) (gridBlockMeasure, LogicalEdges) {
			return node.blockMeasure(item, false, constraint)
		}, func() *gridTrackBaselines { return node.layoutData.rowBaselines })
	}
	for _, it := range measured {
		if it.item.ownItem == nil {
			continue
		}
		owner, own, ownColumns := it.item.owner(forColumns)
		begin, end := own.span(ownColumns)
		tracks := owner.tracks(ownColumns)
		it.extraMargin = tracks.startExtraMargin(begin) + tracks.endExtraMargin(end)
		it.minimumSize = max(0, it.minimumSize+it.extraMargin)
	}
	return measured
}

// columnContributionMeasure keys the contribution of an ordinary item to the
// columns of a grid by the grid's space.
type columnContributionMeasure struct {
	item  *gridItem
	space ConstraintSpace
}

// ordinaryColumnContribution is columnContribution for a sizing item of node.
// While the tree is only measured (gridSizingTree.minMaxSizes) it is measured
// once per space for all passes and constraints, so that grids nested in
// subgrids are not measured twice as often at every other level. The subtree is
// no part of the space: it is a new one for every pass, and an ordinary item's
// contribution does not read it. Blink keeps the sizes on the item's box
// (LayoutBox::intrinsic_logical_widths_ and min_max_sizes_cache_,
// layout_box.h:1329-1330 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) ordinaryColumnContribution(item *gridItem) gridColumnContribution {
	kept := node.root().columnContributions
	if kept == nil {
		return node.algorithm.columnContribution(item, Indefinite)
	}
	key := columnContributionMeasure{item, node.algorithm.space}
	key.space.GridLayoutSubtree = nil
	c, ok := kept[key]
	if !ok {
		c = node.algorithm.columnContribution(item, Indefinite)
		kept[key] = c
	}
	return c
}

// blockMeasure is blockContribution as a measure: a subgrid's runs when it is
// called, and the margins are those of its space (subgridSpaceBuilder).
func (node *gridSizingNode) blockMeasure(item *gridItem, forColumns bool, constraint gridSizingConstraint) (blockSize gridBlockMeasure, margins LogicalEdges) {
	if item.subgrid == nil {
		size, margins := node.blockContribution(item, forColumns, constraint)
		return measuredBlockSize(size), margins
	}
	own := item.subgrid.item
	return func() float64 {
		size, _ := node.blockContribution(item, forColumns, constraint)
		return size
	}, LogicalToLogical(own.margins, own.wdm, item.wdm)
}

// blockContribution is the block size of a sizing item of node whose block
// axis runs along node's columns (forColumns) or rows, and its margins in
// node's writing direction. A subgridded item is measured by its own grid.
func (node *gridSizingNode) blockContribution(item *gridItem, forColumns bool, constraint gridSizingConstraint) (blockSize float64, margins LogicalEdges) {
	if item.subgrid == nil && item.hasUntranslatedAutoBehaviors() {
		if result := node.measureInSizedGrid(item, forColumns); result != nil {
			fragment := NewLogicalFragment(item.itemWDM, result.Fragment)
			return fragment.BlockSize(), item.margins
		}
	}
	owner, own, ownColumns := node.ownerOf(item, forColumns)
	gla := owner.algorithm
	switch {
	case own.subgrid != nil:
		blockSize = own.subgrid.subgridBlockSize(constraint)
	case ownColumns:
		rows := owner.layoutData.definiteAreaSize(own, false)
		blockSize, own.result = orthogonalFlowRootMeasure(gla.ctx, own.node, own.itemWDM, gla.space, rows, rows, gla.space.OrthogonalFallbackBlockSize)
		own.margins, own.measuredInlineSize = ResolveMargins(own.style, own.wdm, 0), math.NaN()
	default:
		inlineSize := owner.layoutData.columns.calculateSetSpanSize(own.colStart, own.colEnd)
		if math.IsNaN(inlineSize) {
			gla.layoutItemAtFallbackSize(own, node.fallbackInlineSize(item, forColumns))
		} else {
			// The layout in the rows' definite size stands in for the measure
			// where it is the same (layoutRowContribution).
			rowsSize := owner.layoutData.explicitBlockSize
			if rowsSize != Indefinite && gridItemDependsOnPercentageBlockSize(own.node, gla.space.WritingDirection) {
				rowsSize = Indefinite
			}
			gla.layoutAtColumns(own, inlineSize, rowsSize)
		}
		blockSize = NewLogicalFragment(gla.space.WritingDirection, own.result.Fragment).BlockSize()
	}
	item.takeOwnLayout()
	return blockSize, item.margins
}

// fallbackInlineSize is the size of the area that a sizing item of node, whose
// block axis runs along node's columns (forColumns) or rows, is measured in
// while its own columns are not known: its max-content contribution, which as in
// Blink counts the shim of the baseline synthesized for that size, although
// that is a shim along the other axis (the fallback space of
// BlockContributionSize, grid_layout_algorithm.cc:698-707 with MaxContentSize,
// :663-667 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) fallbackInlineSize(item *gridItem, forColumns bool) float64 {
	owner, own, _ := node.ownerOf(item, forColumns)
	size := owner.ordinaryColumnContribution(own).maxContent
	baselines := node.layoutData.rowBaselines
	if forColumns {
		baselines = node.layoutData.colBaselines
	}
	borderBox := size - ResolveMargins(own.style, own.wdm, 0).InlineSum()
	fragment := item.baselineFragmentOf(forColumns, nil, ResolveMargins(item.style, item.wdm, 0))
	_, shim := baselines.synthesizedBaselineShims(fragment, forColumns, borderBox, borderBox)
	return max(0, size+shim)
}

// fallbackSizeLayout is the availableBlockSize of a layout by
// layoutItemAtFallbackSize, which no layout at an item's columns has.
const fallbackSizeLayout = Indefinite - 1

// layoutItemAtFallbackSize lays an item out whose columns are not known yet,
// its inline size fixed to inlineSize (fallbackInlineSize) less its margins,
// unless it was laid out so already. No percentage resolves against that: only
// opt_fixed_inline_size is set, the grid area stays indefinite
// (CreateConstraintSpaceForMeasure, grid_layout_algorithm.cc:1507-1547 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (gla *GridLayoutAlgorithm) layoutItemAtFallbackSize(item *gridItem, inlineSize float64) {
	if item.isLaidOutAt(inlineSize, fallbackSizeLayout) {
		return
	}
	item.margins = ResolveMargins(item.style, item.wdm, 0)
	item.measuredInlineSize, item.availableBlockSize = inlineSize, fallbackSizeLayout
	available := LogicalSize{InlineSize: max(0, inlineSize-item.margins.InlineSum()), BlockSize: Indefinite}
	item.result = gla.layoutForMeasure(item.node,
		gla.itemSpaceBuilder(item, available, LogicalSize{InlineSize: Indefinite, BlockSize: Indefinite}, false).
			SetPercentageResolutionInlineSize(0).SetIsFixedInlineSize(true).Build())
}

// hasUntranslatedAutoBehaviors reports whether the item, of a subgrid whose
// columns run along the rows of the grid being sized, stretches in only one of
// its own grid's axes, or is a subgrid in only one. Blink measures every item
// in the axes of the grid being sized, but gives it the auto behaviours of its
// columns and rows in its own grid, which are the other axes then: an item that
// stretches in its columns and is baseline-aligned in its rows is measured the
// other way round (CreateConstraintSpace, grid_layout_algorithm.cc:1443-1444 @
// feb46ee808abee961e9321277b70b55697d3f8ad, with the item of
// LookupSubgriddedItemData), and a subgrid's size is fixed in the wrong axis
// (CreateConstraintSpaceForLayout, :1485-1499). The item's final layout, by its
// own grid, has them right.
func (item *gridItem) hasUntranslatedAutoBehaviors() bool {
	own := item.ownItem
	return own != nil && own.wdm.IsOrthogonalTo(item.wdm) &&
		(own.columns.autoBehavior != own.rows.autoBehavior || own.columns.isSubgridded != own.rows.isSubgridded)
}

// measureInSizedGrid lays an item with untranslated auto behaviours out for
// sizing the columns (forColumns) or rows of node, in what is known of its area
// across them. It is nil when that is nothing: neither behaviour matters then.
// The layout is only the sizing item's, not the item's own.
func (node *gridSizingNode) measureInSizedGrid(item *gridItem, forColumns bool) *LayoutResult {
	area := node.sizedArea(item)
	if *area.axis(!forColumns) == Indefinite {
		return nil
	}
	*area.axis(forColumns) = Indefinite
	node.layoutInSizedGrid(item, area)
	return item.result
}

// sizedArea is the area of a sizing item of node in node's axes, as its own
// grid has it.
func (node *gridSizingNode) sizedArea(item *gridItem) LogicalSize {
	area := LogicalSize{}
	owner, own, ownColumns := node.ownerOf(item, true)
	area.InlineSize = owner.layoutData.definiteAreaSize(own, ownColumns)
	area.BlockSize = owner.layoutData.definiteAreaSize(own, !ownColumns)
	return area
}

// layoutInSizedGrid gives a sizing item of node, whose tracks are final if it
// is a subgrid, a layout in area by node, with its auto behaviours in its own grid
// (hasUntranslatedAutoBehaviors). It is a measure only: layoutAtColumns lays
// the item out again.
func (node *gridSizingNode) layoutInSizedGrid(item *gridItem, area LogicalSize) {
	gla, measured := node.algorithm, *item
	if own := item.ownItem; own != nil {
		measured.columns.autoBehavior, measured.rows.autoBehavior = own.columns.autoBehavior, own.rows.autoBehavior
		measured.columns.isSubgridded, measured.rows.isSubgridded = own.columns.isSubgridded, own.rows.isSubgridded
	}
	item.result = gla.layoutForMeasure(item.node, gla.subgridSpaceBuilder(&measured, area, 0, gridSubtreeFinal).Build())
	item.margins, item.measuredInlineSize = measured.margins, math.NaN()
}

// subgridBlockSize is the border-box block size that the subgrid node, whose
// rows are its own, contributes to its parent's tracks: its rows sized in an
// area that is not known along them, unless its style gives it a size. As in
// Blink, the items count under size containment too. Mirrors
// ComputeBlockSizeForSubgrid (grid_layout_algorithm.cc:564-578 @
// feb46ee808abee961e9321277b70b55697d3f8ad) in the space of
// CreateConstraintSpaceForMeasure (:1507-1547).
func (node *gridSizingNode) subgridBlockSize(constraint gridSizingConstraint) float64 {
	area := node.parent.layoutData.subgridArea(node.item)
	*area.axis(!node.item.isParallelWithGrid()) = Indefinite
	defer node.updateGeometry(gridSubtreeSizing)
	node.updateGeometryInArea(area, gridSubtreeSizing)

	gla, geom := node.algorithm, node.geometry
	intrinsic := node.intrinsicSizes(false, constraint, constraint).MaxContent
	size, ok := explicitContentBlockSize(geom.BorderBoxSize.BlockSize, geom.BlockBorderPadding())
	if !ok {
		size = intrinsic
	}
	return gla.clampBlockSizeAround(size, intrinsic, gla.space.WritingDirection, geom) + geom.BlockBorderPadding()
}

// layoutAtColumns lays an item out in inlineSize, the size of its columns, and
// an available block size of blockSize, unless it was already.
func (gla *GridLayoutAlgorithm) layoutAtColumns(item *gridItem, inlineSize, blockSize float64) {
	if !item.isLaidOutAt(inlineSize, blockSize) {
		gla.layoutItemAtColumns(item, inlineSize, blockSize)
	}
}

// isLaidOutAt reports whether the item's result was laid out at inlineSize and
// blockSize, its measuredInlineSize and availableBlockSize.
func (item *gridItem) isLaidOutAt(inlineSize, blockSize float64) bool {
	return item.result != nil && item.measuredInlineSize == inlineSize && item.availableBlockSize == blockSize
}

// layoutItems lays the items of node out that are not subgrids: at the size of
// their columns, and in their grid area when they size from its block size.
func (node *gridSizingNode) layoutItems() {
	gla := node.algorithm
	for _, item := range node.items {
		if item.subgrid != nil {
			continue
		}
		gla.layoutAtColumns(item, node.layoutData.columns.calculateSetSpanSize(item.colStart, item.colEnd), node.layoutData.explicitBlockSize)
		gla.layoutInItemArea(item, node.layoutData)
	}
}

// layoutSubgrids lays the subgrids of node out in its tracks, which are final.
func (node *gridSizingNode) layoutSubgrids(gla *GridLayoutAlgorithm) {
	node.forEachSubgrid(func(item *gridItem, _ *gridSizingNode) {
		item.result = layoutElement(gla.ctx, item.node, gla.itemSpaceBuilderForLayout(item, node.layoutData, 0).Build())
	})
}

// computeBaselines computes the shared baselines of node in one axis: from its
// items' layouts, or in a subgridded axis from its parent's baselines
// (ComputeOrRecreateBaselines of ComputeBaselineAlignment,
// grid_layout_algorithm.cc:1293-1343 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) computeBaselines(forColumns bool) {
	if node.isSubgridded(forColumns) {
		node.inheritBaselines(forColumns)
		return
	}
	*node.baselines(forColumns) = node.finalItemBaselines(node.itemsForSizing(forColumns), forColumns)
}

// finalItemBaselines is the shared baselines of sizing items of node in one
// axis, from their final layouts.
func (node *gridSizingNode) finalItemBaselines(items []*gridItem, forColumns bool) *gridTrackBaselines {
	for _, item := range items {
		if item.axis(forColumns).isBaselineSpecified() && item.hasUntranslatedAutoBehaviors() {
			node.layoutInSizedGrid(item, node.sizedArea(item))
		} else {
			item.takeOwnLayout()
		}
	}
	return computeLaidOutItemBaselines(items, forColumns, len(node.tracks(forColumns).sizes))
}

// resolveBaselinesInStandaloneAxes raises the shared baselines that node has
// from the sizing of its tracks, in the axes that are its own, to those of its
// subgrids, whose own are resolved and which are laid out with them. Mirrors the grid's part of
// ResolveBaselinesInStandaloneAxes (grid_layout_algorithm.cc:1345-1379 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) resolveBaselinesInStandaloneAxes() {
	for _, forColumns := range []bool{true, false} {
		if node.isSubgridded(forColumns) {
			continue
		}
		var subgrids []*gridItem
		for _, item := range node.itemsForSizing(forColumns) {
			if item.subgrid != nil && item.axis(forColumns).isBaselineSpecified() {
				subgrids = append(subgrids, item)
			}
		}
		baselines := node.baselines(forColumns)
		*baselines = (*baselines).raisedTo(node.finalItemBaselines(subgrids, forColumns))
	}
}

// layoutInFinalArea gives the item of the subgrid node its layout in its area,
// at what the shared baselines of the tree are so far.
func (node *gridSizingNode) layoutInFinalArea() {
	gla := node.parent.algorithm
	node.item.result = gla.layoutForMeasure(node.item.node, gla.itemSpaceBuilderForLayout(node.item, node.parent.layoutData, 0).Build())
}

// baselines is where node's shared baselines in one axis are.
func (node *gridSizingNode) baselines(forColumns bool) **gridTrackBaselines {
	if forColumns {
		return &node.layoutData.colBaselines
	}
	return &node.layoutData.rowBaselines
}

// inheritBaselines takes node's shared baselines in a subgridded axis from its
// parent.
func (node *gridSizingNode) inheritBaselines(forColumns bool) {
	inParentColumns := node.item.relativeDirection(forColumns)
	parentTracks := node.parent.tracks(inParentColumns)
	span := node.trackSpanInParent(forColumns, parentTracks)
	*node.baselines(forColumns) = (*node.parent.baselines(inParentColumns)).createSubgridBaselines(span, span.gutter-parentTracks.gutterSize)
}

// computeSizingBaselines computes the shared baselines of node, and then of
// its subgrids, along one axis of node before its tracks are sized, from
// layouts of the items at what is known of the other axis
// (ComputeBaselineAlignment with a track direction, and
// ComputeGridItemBaselines, grid_layout_algorithm.cc:958-1052 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :951-1036 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) computeSizingBaselines(forColumns bool, constraint gridSizingConstraint) {
	if node.isSubgridded(forColumns) {
		node.inheritBaselines(forColumns)
	} else if items := node.itemsForSizing(forColumns); slices.ContainsFunc(items, func(item *gridItem) bool { return item.axis(forColumns).isBaselineSpecified() }) {
		templates, _ := node.setTemplates(forColumns)
		gla, sets := node.algorithm, newGridSets(templates, *node.initialSetsAvailableSize.axis(forColumns))
		setTrackSpanProperties(items, sets, forColumns)
		if forColumns {
			node.layoutData.colBaselines, node.colFragments = gla.columnBaselines(items, len(sets), node.columnMeasureFragment)
		} else {
			for _, item := range items {
				if item.rows.isBaselineSpecified() {
					node.measureRowBaseline(item, constraint)
				}
			}
			node.layoutData.rowBaselines = computeLaidOutItemBaselines(items, false, len(sets))
		}
	}
	node.forEachSubgrid(func(item *gridItem, subgrid *gridSizingNode) {
		subgrid.updateGeometry(gridSubtreeSizing)
		subgrid.computeSizingBaselines(item.relativeDirection(forColumns), constraint)
	})
}

// columnMeasureFragment is GridLayoutAlgorithm.columnMeasureFragment for a
// sizing item of node, which may be a subgrid.
func (node *gridSizingNode) columnMeasureFragment(item *gridItem) (gridBaselineFragment, bool) {
	if item.subgrid == nil {
		if !item.isParallelWithGrid() && item.hasUntranslatedAutoBehaviors() {
			if result := node.measureInSizedGrid(item, true); result != nil {
				return item.baselineFragmentOf(true, result, item.margins), true
			}
		}
		return node.algorithm.columnMeasureFragment(item, node.sizedArea(item).BlockSize)
	}
	result, margins := node.layoutSubgridForBaseline(item, true)
	if result == nil {
		return gridBaselineFragment{}, false
	}
	if item.isParallelWithGrid() {
		size := NewLogicalFragment(item.wdm, result.Fragment).InlineSize()
		return item.synthesizedBaselineFragment(true, size, margins), true
	}
	return item.baselineFragmentOf(true, result, margins), true
}

// measureRowBaseline lays a sizing item of node out for the rows' baselines. A
// subgrid whose tracks are not all known has none yet.
func (node *gridSizingNode) measureRowBaseline(item *gridItem, constraint gridSizingConstraint) {
	area := node.sizedArea(item)
	switch {
	case item.subgrid != nil:
		item.result, item.margins = node.layoutSubgridForBaseline(item, false)
	case item.isParallelWithGrid() && area.InlineSize != Indefinite:
		// The layout its contribution is measured by.
		node.blockContribution(item, false, constraint)
	default:
		// Its inline size is not known, as the rows of an orthogonal item and
		// the columns of a parallel one are not: it is the min-content size
		// (subgridSpaceBuilder), not the final one.
		area.BlockSize = Indefinite
		node.layoutInSizedGrid(item, area)
	}
}

// layoutSubgridForBaseline lays the subgrid that a sizing item of node stands
// for out in what is known of its area across the axis that is sized (the
// columns of node, forColumns, or its rows), and returns its margins in node's
// writing direction. Like Blink's, the space has no subgrid's subtree, so the
// subgrid is laid out as a grid of its own, with implicit tracks for the ones it
// takes from its parent. The layout is nil when not all tracks of the subgrid,
// or of a subgrid in it, are known (HasUnresolvedGeometry in
// ComputeGridItemBaselines, grid_layout_algorithm.cc:958-1052, with
// CreateConstraintSpaceForMeasure, :1507-1547 @
// feb46ee808abee961e9321277b70b55697d3f8ad). keepSubgridMeasures keeps it.
func (node *gridSizingNode) layoutSubgridForBaseline(item *gridItem, forColumns bool) (*LayoutResult, LogicalEdges) {
	owner, own, ownColumns := node.ownerOf(item, forColumns)
	if own.subgrid.hasUnresolvedGeometry() {
		node.root().hasDeferredSubgridBaseline = true
		return nil, LogicalEdges{}
	}
	area := owner.layoutData.subgridArea(own)
	*area.axis(ownColumns) = Indefinite
	gla := owner.algorithm
	space := gla.subgridSpaceBuilder(own, area, 0, gridSubtreeSizing).SetGridLayoutSubtree(nil).Build()
	key := subgridMeasure{own.node, space}
	result, cached := gla.ctx.subgrids.measures[key]
	if !cached {
		result = gla.layoutForMeasure(own.node, space)
		gla.ctx.subgrids.measures[key] = result
	}
	return result, LogicalToLogical(own.margins, own.wdm, item.wdm)
}

// hasUnresolvedGeometry reports whether a track of node, or of a subgrid in
// it, has no known size yet. Mirrors GridLayoutTree::GridTreeNode's
// has_unresolved_geometry (grid_data.h:329, grid_sizing_tree.cc:78-127 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) hasUnresolvedGeometry() bool {
	return slices.ContainsFunc(node.layoutData.columns.sizes, math.IsNaN) ||
		slices.ContainsFunc(node.layoutData.rows.sizes, math.IsNaN) ||
		slices.ContainsFunc(node.items, func(item *gridItem) bool {
			return item.subgrid != nil && item.subgrid.hasUnresolvedGeometry()
		})
}

// hasBaselines reports whether an item of any grid of the tree is
// baseline-aligned.
func (t *gridSizingTree) hasBaselines() bool {
	return slices.ContainsFunc(t.nodes, func(node *gridSizingNode) bool {
		return slices.ContainsFunc(node.items, (*gridItem).isBaselineSpecified)
	})
}

// completeTrackSizes sizes the tracks of the whole tree along one axis of its
// root. Mirrors CompleteTrackSizingAlgorithm for the sizing tree
// (grid_layout_algorithm.cc:1207-1270 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1191-1261 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *gridSizingTree) completeTrackSizes(forColumns bool, constraint gridSizingConstraint, needsAdditionalPass *bool) {
	root := t.at(0)
	root.validateMinMaxSizesCache(forColumns)
	if t.hasBaselines() {
		stopKeeping := root.algorithm.ctx.keepSubgridMeasures()
		root.computeSizingBaselines(forColumns, constraint)
		stopKeeping()
	}
	root.completeTrackSizes(forColumns, constraint, needsAdditionalPass)
}

// resizeTracks initializes the tracks of the whole tree along one axis of its
// root again and sizes them, in a last pass.
func (t *gridSizingTree) resizeTracks(forColumns bool, constraint gridSizingConstraint) {
	t.at(0).initializeTracks(forColumns)
	t.completeTrackSizes(forColumns, constraint, nil)
}

// columnSubtreeNeedsAdditionalPass reports whether a contribution to columns
// may have been measured in rows of a subgrid that had no size yet
// (grid_layout_algorithm.cc:300-302, :496-506 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (t *gridSizingTree) columnSubtreeNeedsAdditionalPass() bool {
	root := t.at(0)
	return root.hasBlockSizeDependentItem && root.hasIndefiniteStandaloneAxis
}

// completeFinalBaselineAlignment computes the shared baselines of every grid
// of the tree from the final layouts, a grid before its subgrids. A subgrid is
// read as it is with the baselines from sizing, its own final ones not being
// known yet. Where sizing had to leave a subgrid's baseline out, those are
// completed first, from the innermost subgrid outwards. Mirrors
// CompleteFinalBaselineAlignment and the condition for
// ResolveBaselinesInStandaloneAxes (grid_layout_algorithm.cc:1381, :508-522 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (t *gridSizingTree) completeFinalBaselineAlignment() {
	for _, node := range slices.Backward(t.nodes) {
		if t.at(0).hasDeferredSubgridBaseline {
			node.resolveBaselinesInStandaloneAxes()
		}
		if node.parent != nil && node.item.isBaselineSpecified() {
			node.layoutInFinalArea()
		}
	}
	for _, node := range t.nodes {
		node.computeBaselines(true)
		node.computeBaselines(false)
	}
}

// computeGridGeometryWithSubgrids is computeGridGeometry for a grid with
// subgrids, whose tracks are sized together. explicitBlockSize and
// containedIntrinsicBlockSize, the latter under size containment, are
// Indefinite when there is none.
func (gla *GridLayoutAlgorithm) computeGridGeometryWithSubgrids(tree *gridSizingTree, geom FragmentGeometry, explicitBlockSize, containedIntrinsicBlockSize float64) *GridBreakTokenData {
	root := tree.at(0)
	root.initializeTracks(true)
	root.initializeTracks(false)
	needsAdditionalPass := false
	tree.completeTrackSizes(true, gridSizingLayout, &needsAdditionalPass)
	tree.completeTrackSizes(false, gridSizingLayout, &needsAdditionalPass)

	intrinsicBlockSize, resolvedBlockSize := gla.resolveBlockSizes(root.tracks(false), geom, explicitBlockSize, containedIntrinsicBlockSize)

	// The additional passes (grid_layout_algorithm.cc:443-506 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	hasNewBlockSize := gla.resolvesToNewBlockSize(geom, resolvedBlockSize)
	gla.gridAvailableSize.BlockSize = resolvedBlockSize
	if needsAdditionalPass || hasNewBlockSize && gla.rowsDependOnAvailableSize(root.rowTracks) {
		tree.resizeTracks(true, gridSizingLayout)
		tree.resizeTracks(false, gridSizingLayout)
	} else {
		if hasNewBlockSize {
			root.finalizeTracks(false)
		}
		if tree.columnSubtreeNeedsAdditionalPass() {
			tree.resizeTracks(true, gridSizingLayout)
		}
	}

	for _, node := range tree.nodes {
		node.layoutItems()
	}
	tree.completeFinalBaselineAlignment()
	root.layoutSubgrids(gla)
	return &GridBreakTokenData{
		GridItems:          root.items,
		GridLayoutSubtree:  root.layoutData,
		IntrinsicBlockSize: intrinsicBlockSize,
		OofChildren:        root.oofChildren,
	}
}

// gridGeometry is the geometry of the subgrid whose final tracks subtree
// holds, its own subgrids laid out by gla, its layout's algorithm. The items
// and the rows are copied: fragmentation writes them, and a subgrid may be laid
// out more than once. Mirrors the subtree's branch of ComputeGridGeometry
// (grid_layout_algorithm.cc:401-425 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (subtree *gridLayoutSubtree) gridGeometry(gla *GridLayoutAlgorithm) *GridBreakTokenData {
	node := *subtree.node
	layoutData := *node.layoutData
	layoutData.rows = layoutData.rows.clone()
	node.layoutData, node.items = &layoutData, slices.Clone(node.items)
	for i, item := range node.items {
		clone := *item
		clone.resolveFinalFallback(true, layoutData.colBaselines)
		clone.resolveFinalFallback(false, layoutData.rowBaselines)
		node.items[i] = &clone
	}
	node.layoutSubgrids(gla)
	intrinsicBlockSize := layoutData.rows.calculateSetSpanSize(0, len(layoutData.rows.sizes))
	if gla.style.ShouldApplySizeContainment() {
		intrinsicBlockSize = node.algorithm.computeIntrinsicBlockSizeIgnoringChildren(&node)
	}
	return &GridBreakTokenData{
		GridItems:          node.items,
		GridLayoutSubtree:  &layoutData,
		IntrinsicBlockSize: intrinsicBlockSize,
		OofChildren:        node.oofChildren,
	}
}

// resolveFinalFallback decides the alignment fallback of a subgrid's item in
// one axis for its placement, given the axis's final shared baselines. Blink
// constructs the items anew for a subgrid's layout, so an item that fell back
// while the tracks were sized is placed against the shared baseline of the
// others all the same. Unlike Blink, which then places an item without a shared
// baseline from LayoutUnit::Min(), off the page, that item falls back.
func (item *gridItem) resolveFinalFallback(forColumns bool, baselines *gridTrackBaselines) {
	d := item.axisPtr(forColumns)
	d.hasFallback = false
	if d.isBaselineSpecified() && !baselines.hasTrackBaseline(item, forColumns) {
		d.fallBack()
	}
}

// minMaxSizes is the intrinsic inline size, content-box, of the subgrid that
// subtree is given to: of its final columns, or of its own columns sized under
// each constraint. While the tree is built it has none, nor while the tracks of
// a subgridded axis are sized, which needsMinMaxSizes records. Mirrors
// ComputeSubgridMinMaxSizes and the subtree's branch of
// ComputeMinMaxSizes (grid_layout_algorithm.cc:337, :278-282 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (subtree *gridLayoutSubtree) minMaxSizes() MinMaxSizes {
	node := subtree.node
	switch {
	case subtree.stage == gridSubtreeFinal:
		columns := &node.layoutData.columns
		size := columns.calculateSetSpanSize(0, len(columns.sizes))
		return MinMaxSizes{MinContent: size, MaxContent: size}
	case subtree.stage == gridSubtreeBuilding || node.isSubgridded(true):
		subtree.needsMinMaxSizes = true
		return MinMaxSizes{}
	}
	return node.intrinsicSizes(true, gridSizingMinContent, gridSizingMaxContent)
}

// subgridMinMaxSizesCache is the intrinsic size of a subgrid in its standalone
// axis: its min-content and max-content inline sizes when its columns are its
// own, its block size as both when its rows are. It is kept from pass to pass
// while the tracks it takes from its parent in the other axis, copied in
// subgriddedTracks, are the same. The shared baselines are no part of that, so
// a size computed before they are known stays without their shims, as in
// Chrome. Mirrors SubgridMinMaxSizesCache (subgrid_min_max_sizes_cache.h:13-44 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
//
// Blink keeps it on the box until the box needs layout (layout_grid.h:51-53,
// layout_object_inlines.h:60 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and
// louis14 on the LayoutContext: from the measure of a grid around the subgrid to
// its layout. A box also needs layout when its scrollbars have changed
// (BlockNode::Layout, block_node.cc:634 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the size is kept with the
// scrollbars it was computed with. That it is kept shows in the layout: the
// subgrid's own tracks are not built again, so they stay without the gutter that
// buildSets gives them.
type subgridMinMaxSizesCache struct {
	sizes            MinMaxSizes
	subgriddedTracks gridLayoutTrackCollection
	scrollbars       LogicalEdges
}

// cachedMinMaxSizes is the intrinsic size kept of the subgrid node, or nil.
func (node *gridSizingNode) cachedMinMaxSizes() *subgridMinMaxSizesCache {
	cache := node.algorithm.ctx.subgrids.minMaxSizes[node.algorithm.node]
	if cache == nil || cache.scrollbars != node.algorithm.currentScrollbars() {
		return nil
	}
	return cache
}

// currentScrollbars are the scrollbars that the grid has at this point of the
// layout.
func (gla *GridLayoutAlgorithm) currentScrollbars() LogicalEdges {
	return computeScrollbarsForNode(gla.node, gla.style, gla.space.WritingDirection)
}

// intrinsicSizes is the content-box size of the subgrid node in its own axis,
// its columns or rows, sized under each constraint without an available inline
// size. Mirrors GridNode::ComputeSubgridMinMaxSizes and
// ComputeSubgridIntrinsicBlockSize (grid_node.cc:179-228 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (node *gridSizingNode) intrinsicSizes(forColumns bool, minConstraint, maxConstraint gridSizingConstraint) MinMaxSizes {
	gla := node.algorithm
	cache := node.cachedMinMaxSizes()
	if cache == nil {
		available, minAvailable := gla.gridAvailableSize, gla.gridMinAvailableBlockSize
		geom := gla.intrinsicGeometry(node.geometry)
		gla.setGridAvailableSize(geom, Indefinite)
		node.setExplicitBlockSize(geom)
		defer func() {
			gla.gridAvailableSize, gla.gridMinAvailableBlockSize = available, minAvailable
			node.layoutData.explicitBlockSize = available.BlockSize
		}()
		templates, _ := node.setTemplates(forColumns)
		size := func(constraint gridSizingConstraint) float64 {
			return gridTracksSpanSize(templates, node.computeUsedTrackSizes(forColumns, constraint), node.tracks(forColumns).gap)
		}
		sizes := MinMaxSizes{MaxContent: size(maxConstraint)}
		sizes.MinContent = sizes.MaxContent
		if minConstraint != maxConstraint {
			sizes.MinContent = size(minConstraint)
		}
		cache = &subgridMinMaxSizesCache{sizes: sizes, subgriddedTracks: *node.tracks(!forColumns), scrollbars: geom.Scrollbar}
		if gla.ctx.subgrids.minMaxSizes == nil {
			gla.ctx.subgrids.minMaxSizes = map[*LayoutInputNode]*subgridMinMaxSizesCache{}
		}
		gla.ctx.subgrids.minMaxSizes[gla.node] = cache
	}
	return cache.sizes
}

// validateMinMaxSizesCache drops the cached intrinsic sizes of the subgrids in
// node, and of node itself, along one axis of node, when they may have changed:
// those of a subgrid in it did, or the tracks it takes from its parent. It
// reports whether they may have; a subgrid without cached sizes says no, unless
// one in it says yes, and leaves those of the grid around it. Mirrors
// ValidateMinMaxSizesCache (grid_layout_utils.cc:1245-1285 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :1018-1055 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and
// ShouldInvalidateSubgridMinMaxSizesCacheFor (layout_grid.cc:136-140 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) validateMinMaxSizesCache(forColumns bool) bool {
	invalid := false
	node.forEachSubgrid(func(item *gridItem, subgrid *gridSizingNode) {
		if subgrid.validateMinMaxSizesCache(item.relativeDirection(forColumns)) {
			invalid = true
		}
	})
	if node.isSubgridded(forColumns) || !node.isSubgridded(!forColumns) {
		return invalid
	}
	if cache := node.cachedMinMaxSizes(); !invalid && cache != nil {
		invalid = !node.tracks(!forColumns).equal(&cache.subgriddedTracks)
	}
	if invalid {
		delete(node.algorithm.ctx.subgrids.minMaxSizes, node.algorithm.node)
	}
	return invalid
}

// minMaxSizes is ComputeMinMaxSizes for a grid with subgrids. The rows are
// sized when an item's column contribution depends on them, and the columns
// then again when the rows changed what it was measured in
// (grid_layout_algorithm.cc:292-318 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (t *gridSizingTree) minMaxSizes() MinMaxSizes {
	root := t.at(0)
	enableSideEffects := root.algorithm.ctx.DisableLayoutSideEffects()
	defer enableSideEffects()
	root.columnContributions = map[columnContributionMeasure]gridColumnContribution{}
	size := func(constraint gridSizingConstraint) float64 {
		root.initializeTracks(true)
		root.initializeTracks(false)
		needsAdditionalPass := false
		t.completeTrackSizes(true, constraint, &needsAdditionalPass)
		columnSubtree := t.columnSubtreeNeedsAdditionalPass()
		if needsAdditionalPass || root.hasBlockSizeDependentItem {
			t.completeTrackSizes(false, constraint, &needsAdditionalPass)
			if needsAdditionalPass || columnSubtree {
				t.resizeTracks(true, constraint)
			}
		}
		columns := &root.layoutData.columns
		return gridTracksSpanSize(root.colTracks, columns.sizes, columns.gap)
	}
	maxContent, minContent := size(gridSizingMaxContent), size(gridSizingMinContent)
	return MinMaxSizes{MinContent: minContent, MaxContent: max(maxContent, minContent)}
}
