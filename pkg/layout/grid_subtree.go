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
	// asked for while its tree was being built, when it has none
	// (needs_to_compute_min_max_sizes in
	// CalculateInitialFragmentGeometryForSubgrid, grid_layout_utils.cc:1127 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :904 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	needsMinMaxSizes bool
}

type gridSubtreeStage uint8

const (
	gridSubtreeBuilding gridSubtreeStage = iota
	gridSubtreeSizing
	gridSubtreeFinal
)

// subgriddedAreaInParent is the area of its parent grid whose tracks and
// lines the subgrid takes, in the subgrid's own columns and rows; an axis with
// tracks of its own is not definite. Mirrors SubgriddedAreaInParent
// (grid_layout_utils.cc:838-858 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :620-640 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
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

// tracks is node's collection of tracks in one axis.
func (node *gridSizingNode) tracks(forColumns bool) *gridLayoutTrackCollection {
	if forColumns {
		return &node.layoutData.columns
	}
	return &node.layoutData.rows
}

// forEachSubgrid calls f for each subgrid among node's own items (ForEachSubgrid,
// grid_layout_utils.h:286-343 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :226-257 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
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
// grid_node.h @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (item *gridItem) relativeDirection(forColumns bool) bool {
	return forColumns == item.isParallelWithGrid()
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
	node.initializeTrackCollection(true)
	node.initializeTrackCollection(false)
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
// GridNode::AppendSubgriddedItems (as grid_layout_utils.h:378-437 and
// AdjustSubgriddedItemSpan, grid_node.cc:139-176 @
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

// initializeTrackCollection resets node's tracks in one axis to what is known
// before they are sized: the gutter, the tracks of a fixed size (the others
// are NaN) and, in a subgridded axis, the extra margins. Mirrors
// InitializeTrackCollection and CacheDefiniteSetsGeometry
// (grid_layout_utils.cc:1214-1243, grid_track_collection.cc:1019 @
// feb46ee808abee961e9321277b70b55697d3f8ad; grid_layout_utils.cc:987-1016 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) initializeTrackCollection(forColumns bool) {
	if node.isSubgridded(forColumns) {
		node.inheritTracks(forColumns)
		return
	}
	gla := node.algorithm
	collection, templates := node.tracks(forColumns), node.rowTracks
	available, gap := gla.gridAvailableSize.BlockSize, "row-gap"
	if forColumns {
		templates, available, gap = node.colTracks, gla.gridAvailableSize.InlineSize, "column-gap"
	}
	*collection = gridLayoutTrackCollection{gap: resolveGap(gla.style, gap, available), sizes: make([]float64, len(templates))}
	for i, template := range templates {
		collection.sizes[i] = math.NaN()
		if size := newGridTrackSize(template, available); size.hasFixedMin() && size.hasFixedMax() && size.min.length >= size.max.length {
			collection.sizes[i] = size.min.length
		}
	}
}

// inheritTracks takes node's tracks in a subgridded axis from its parent, with
// what is known of them. Mirrors CreateSubgridTrackCollection
// (grid_layout_utils.cc:1151-1180 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :922-951 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) inheritTracks(forColumns bool) {
	gla, item := node.algorithm, node.item
	inParentColumns := item.relativeDirection(forColumns)
	parentTracks := node.parent.tracks(inParentColumns)

	wdm := gla.space.WritingDirection
	margins, edges := ResolveMargins(gla.style, wdm, gla.space.PercentageResolutionInlineSize), node.geometry.BorderBoxPadding()
	span := subgridTrackSpan{isOppositeDirection: item.axis(inParentColumns).isOppositeDirection}
	span.begin, span.end = item.span(inParentColumns)
	property, available := "row-gap", gla.gridAvailableSize.BlockSize
	if forColumns {
		property, available = "column-gap", gla.gridAvailableSize.InlineSize
		span.outerStart = margins.InlineStart + edges.InlineStart
		span.outerEnd = margins.InlineEnd + edges.InlineEnd
	} else {
		span.outerStart = margins.BlockStart + edges.BlockStart
		span.outerEnd = margins.BlockEnd + edges.BlockEnd
	}
	// The `normal` gap of a subgrid is its parent's gutter (CalculateGutterSize,
	// grid_track_sizing_algorithm.cc @ feb46ee808abee961e9321277b70b55697d3f8ad).
	span.gutter = parentTracks.gutter()
	if _, ok := gla.style.ResolveGap(property, available); ok {
		span.gutter = resolveGap(gla.style, property, available)
	}
	*node.tracks(forColumns) = parentTracks.createSubgridTrackCollection(span)
}

// definiteAreaSize is the size of the area of a subgrid of node in one axis,
// Indefinite while it spans a track of an unknown size.
func (node *gridSizingNode) definiteAreaSize(item *gridItem, forColumns bool) float64 {
	tracks := node.tracks(forColumns)
	if len(tracks.sizes) == 0 {
		return Indefinite
	}
	size := tracks.subgridAreaSize(item.span(forColumns))
	if math.IsNaN(size) {
		return Indefinite
	}
	return size
}

// subgridSpaceBuilder starts the constraint space of the subgrid item of node.
// Its size is fixed to its area, less its margins, in a subgridded axis, and
// in the other one follows the rules of any item. Mirrors
// CreateConstraintSpaceForLayout (grid_layout_algorithm.cc:1457-1547 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1410-1480 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) subgridSpaceBuilder(node *gridSizingNode, item *gridItem, unavailableBlockSize float64) *ConstraintSpaceBuilder {
	area := LogicalSize{InlineSize: node.definiteAreaSize(item, true), BlockSize: node.definiteAreaSize(item, false)}
	item.margins = ResolveMargins(item.style, gla.space.WritingDirection, max(0, area.InlineSize))

	available := area
	if item.columns.isSubgridded && area.InlineSize != Indefinite {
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
	b := gla.itemSpaceBuilder(item, available, area).
		SetPercentageResolutionInlineSize(max(0, area.InlineSize)).
		SetIsFixedBlockSize(stretchBlock && area.BlockSize != Indefinite)
	if item.columns.isSubgridded {
		b.SetIsFixedInlineSize(area.InlineSize != Indefinite)
	}
	return b
}

// updateGeometry computes the space, the fragment geometry and the available
// size of the subgrid node from what is known of its area in its parent.
// Mirrors CalculateInitialFragmentGeometryForSubgrid
// (grid_layout_utils.cc:1098-1149 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :875-920 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (node *gridSizingNode) updateGeometry(stage gridSubtreeStage) {
	subtree := &gridLayoutSubtree{node: node, stage: stage}
	gla := node.algorithm
	gla.space = node.parent.algorithm.subgridSpaceBuilder(node.parent, node.item, 0).SetGridLayoutSubtree(subtree).Build()
	geom := gla.calculateInitialFragmentGeometry()
	// An intrinsic geometry, without an inline size, when the size depends on
	// tracks that are not known yet.
	inlineSize := max(0, geom.BorderBoxSize.InlineSize-geom.InlineBorderPadding())
	if subtree.needsMinMaxSizes || gla.space.AvailableSize.InlineSize.Float64() == Indefinite && !gla.hasDefiniteInlineSize(geom) {
		inlineSize = Indefinite
	}
	node.geometry = geom
	gla.setGridAvailableSize(geom, inlineSize)
}

// hasDefiniteInlineSize reports whether the grid's inline size is a length
// that resolves without an available size.
func (gla *GridLayoutAlgorithm) hasDefiniteInlineSize(geom FragmentGeometry) bool {
	_, ok := ResolveInlineSize(gla.style, gla.space.WritingDirection, gla.space, geom)
	return ok
}

// calculateInitialFragmentGeometry is the grid's initial geometry. A subgrid
// fills its area in a subgridded axis: a size its style gives it there, or a
// limit to one, does not apply (ComputeInlineSizeForFragment and
// ComputeBlockSizeForFragment return the available size of a fixed axis,
// length_utils.cc:606-608, :921-932 @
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

// dropSubgridTemplate is a template without its `subgrid`, which gives an
// axis no explicit track (grid_track_collection.cc:137-143, :365-371 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func dropSubgridTemplate(tracks []css.GridTrack) []css.GridTrack {
	return slices.DeleteFunc(tracks, func(t css.GridTrack) bool { return t.IsSubgrid })
}
