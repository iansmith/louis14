package layout

import (
	"cmp"
	"slices"

	"louis14/pkg/css"
)

// gridSizingNode is one placed grid and what its sizing works on: its
// in-flow items with resolved lines, its out-of-flow children, its track
// lists extended over the implicit grid, and the layout data the sizing
// fills in. Mirrors GridSizingTree::GridTreeNode (grid_sizing_tree.h:99-118
// @ feb46ee808abee961e9321277b70b55697d3f8ad; :86-105 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose layout data also holds
// the tracks and sets that louis14 keeps here.
type gridSizingNode struct {
	// algorithm is the grid's own, with its space and available size.
	algorithm *GridLayoutAlgorithm
	// parent and item are, for a subgrid, the node of the grid that it takes
	// its tracks from and its item there, and geometry its fragment geometry
	// at what is known of its area.
	parent   *gridSizingNode
	item     *gridItem
	geometry FragmentGeometry

	// items are the grid's own items; sizingItems are those and the items of
	// its subgrids (appendSubgriddedItems), nil without a subgrid.
	items                []*gridItem
	sizingItems          []*gridItem
	oofChildren          []*LayoutInputNode
	colTracks, rowTracks []css.GridTrack
	// setsAvailableSize is, in a tree with subgrids, the available size that
	// the sets of each axis were last built with (buildSets).
	// initialSetsAvailableSize is the one that the tracks were initialized with
	// (initializeTracks).
	setsAvailableSize, initialSetsAvailableSize LogicalSize
	// colSets and colSizing are the columns' initialized sets and the items
	// measured for them (initializeTrackSizes). A column pass sizes a copy
	// of the sets, so that every pass and constraint starts from the same
	// ones and measures nothing again.
	colSets   []gridSet
	colSizing []*gridSizingItem
	// colFragments are the fragments that the columns' shared baselines were
	// last read from while a tree with subgrids is sized.
	colFragments map[*gridItem]gridBaselineFragment
	// hasBlockSizeDependentItem, hasIndefiniteStandaloneAxis and
	// hasDeferredSubgridBaseline are of the root, for its whole tree, and stay
	// set once they are: an item's contribution to columns depended on the size
	// of its rows, a subgrid had a track of its own of no fixed size, and a
	// subgrid's baseline was left out of its parent's while tracks were sized
	// (has_block_size_dependent_grid_item_,
	// has_subgrid_with_indefinite_standalone_axis_ and
	// has_deferred_subgrid_baseline_, grid_sizing_tree.h:182-208 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	hasBlockSizeDependentItem, hasIndefiniteStandaloneAxis, hasDeferredSubgridBaseline bool
	// minMaxCache is a subgrid's intrinsic size in the axis that has tracks of
	// its own, nil when it must be computed.
	minMaxCache *subgridMinMaxSizesCache
	// columnContributions are, on the root of a tree that is only measured, the
	// contributions of ordinary items to columns (ordinaryColumnContribution).
	columnContributions map[columnContributionMeasure]gridColumnContribution
	// layoutData outlives the tree: it is what the grid's items and
	// fragments are placed from.
	layoutData *gridTrackGeometry
}

// root is the root of node's sizing tree.
func (node *gridSizingNode) root() *gridSizingNode {
	for node.parent != nil {
		node = node.parent
	}
	return node
}

// hasSubgrids reports whether an item of node's is a subgrid.
func (node *gridSizingNode) hasSubgrids() bool { return node.sizingItems != nil }

// gridSizingTree is the placed grids that are sized together, in preorder.
// Layout and the intrinsic inline size computation both size one, so
// implicit tracks take part in each. Mirrors Blink's GridSizingTree
// (grid_sizing_tree.h:95-248 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :82-212 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): its root, then a node
// per subgrid.
type gridSizingTree struct {
	nodes []*gridSizingNode
}

// addToPreorderTraversal appends a node (AddToPreorderTraversal and
// SetSizingNodeData, grid_sizing_tree.cc:9, :19 @
// feb46ee808abee961e9321277b70b55697d3f8ad; the same lines @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *gridSizingTree) addToPreorderTraversal(node *gridSizingNode) {
	t.nodes = append(t.nodes, node)
}

// at is the node at index in preorder; 0 is the root.
func (t *gridSizingTree) at(index int) *gridSizingNode {
	return t.nodes[index]
}

// buildGridSizingTree places the grid's items, and those of its subgrids. The
// grid's available size, set before, resolves repeat(auto-fill/auto-fit):
// Indefinite gives one repetition. ignoreChildren places no items, as Blink's
// BuildGridSizingTreeIgnoringChildren. Mirrors BuildGridSizingTree
// (grid_layout_utils.cc:1037-1066, ignoring children :1069-1085 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :814-843, :846-862 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) buildGridSizingTree(ignoreChildren bool) gridSizingTree {
	var tree gridSizingTree
	gla.buildGridSizingSubtree(&tree, &gridSizingNode{algorithm: gla}, ignoreChildren)
	return tree
}

// buildGridSizingSubtree places the items of node, which is the root or a
// subgrid, and builds the nodes of its subgrids after it. Mirrors
// BuildGridSizingSubtree (grid_layout_utils.cc:862-1013 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :644-790 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) buildGridSizingSubtree(tree *gridSizingTree, node *gridSizingNode, ignoreChildren bool) {
	tree.addToPreorderTraversal(node)
	wdm := gla.space.WritingDirection
	// Parse grid template definitions with named lines.
	colTracks, colLineNames := gla.style.GetGridTemplateColumnsWithNames()
	rowTracks, rowLineNames := gla.style.GetGridTemplateRowsWithNames()
	available := gla.gridAvailableSize
	rowGap := resolveGap(gla.style, "row-gap", available.BlockSize)
	colGap := resolveGap(gla.style, "column-gap", available.InlineSize)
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

	context := gridItemContext{
		container: gla.style, containerWDM: wdm, rootWDM: wdm,
		centralBaseline: wdm.UsesCentralBaselineWithStyle(gla.style),
		considerColumns: true, considerRows: true,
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
		items = append(items, gla.newGridItem(child, childStyle, context))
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
	// A `subgrid` names lines only: it gives an axis no explicit track
	// (grid_track_collection.cc:137-143, :365-371 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	if gla.style.GetGridTemplateColumnsIsSubgrid() {
		colTracks = nil
	}
	if gla.style.GetGridTemplateRowsIsSubgrid() {
		rowTracks = nil
	}
	templateCols, templateRows := len(colTracks), len(rowTracks)
	colTracks = gla.expandAutoFillFit(colTracks, available.InlineSize, colGap)
	rowTracks = gla.expandAutoFillFit(rowTracks, available.BlockSize, rowGap)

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
		style: gla.style,
		// The template holds its auto repeat as one track.
		colAutoRepeatTracks: autoRepeatTracks(templateCols, len(colTracks)),
		rowAutoRepeatTracks: autoRepeatTracks(templateRows, len(rowTracks)),
		explicitCols:        explicitCols, explicitRows: explicitRows,
		colLineNames: colLineNames, rowLineNames: rowLineNames, namedAreas: namedAreas,
	}
	if node.parent != nil {
		// A subgridded axis has the parent's tracks that the subgrid spans, and
		// no other.
		lines.inheritLinesFromParent(&node.parent.layoutData.lines, node.item.subgriddedAreaInParent(), node.item.isParallelWithGrid())
		explicitCols, explicitRows = lines.explicitCols, lines.explicitRows
		if lines.isSubgridded(true) {
			colTracks = make([]css.GridTrack, explicitCols)
		}
		if lines.isSubgridded(false) {
			rowTracks = make([]css.GridTrack, explicitRows)
		}
	}
	for _, item := range items {
		gla.resolveItemPlacement(item, lines)
	}

	// Auto-place items that don't have explicit positions.
	// The explicit grid's tracks always exist, its areas' included.
	numCols := explicitCols
	numRows := explicitRows
	maxCols, maxRows := lines.maxTracks(true), lines.maxTracks(false)
	// First, compute grid dimensions from explicit placements.
	for _, item := range items {
		numCols = max(numCols, min(item.colEnd, maxCols))
		numRows = max(numRows, min(item.rowEnd, maxRows))
	}
	// Auto-placement needs a column to place into. An itemless grid gets
	// no implicit track, as Blink places no item there.
	if numCols == 0 && len(items) > 0 {
		numCols = 1
	}

	// Auto-placement: fill unplaced items into the grid.
	if minorIsColumns := autoFlow != "column"; lines.isSubgridded(minorIsColumns) {
		fitToSubgriddedMinorAxis(items, minorIsColumns, lines.explicitCount(minorIsColumns))
	}
	gla.autoPlace(items, &numCols, &numRows, maxCols, maxRows, autoFlow)
	numCols, numRows = min(numCols, maxCols), min(numRows, maxRows)
	for _, forColumns := range []bool{true, false} {
		if lines.isSubgridded(forColumns) {
			clampItemsToSubgrid(items, forColumns, lines.explicitCount(forColumns))
		}
	}

	// Extend track definitions to cover all rows/columns.
	colTracks = gla.extendTracks(colTracks, numCols, gla.implicitTrack(true))
	rowTracks = gla.extendTracks(rowTracks, numRows, gla.implicitTrack(false))

	// CSS Grid §7.2.2.1: auto-fit collapses empty tracks to 0px.
	colTracks = collapseAutoFitEmptyTracks(colTracks, items, true)
	rowTracks = collapseAutoFitEmptyTracks(rowTracks, items, false)

	node.items, node.oofChildren = items, oofChildren
	node.colTracks, node.rowTracks = colTracks, rowTracks
	node.layoutData = &gridTrackGeometry{lines: lines, explicitBlockSize: gla.gridAvailableSize.BlockSize}
	gla.buildSubgrids(tree, node)
}

// autoRepeatTracks is how many tracks the auto repeat of a template that has
// one expanded to, given the template's tracks before and after; 0 without a
// template.
func autoRepeatTracks(before, after int) int {
	if before == 0 {
		return 0
	}
	return after - before + 1
}

// clampToSubgrid clamps the placed item to a subgridded axis of count tracks,
// keeping one track. Mirrors ClampGridItemsToFitSubgridArea
// (grid_placement.cc:354-397 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :348-391 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (item *gridItem) clampToSubgrid(forColumns bool, count int) {
	start, end := item.span(forColumns)
	item.setSpan(forColumns, min(max(start, 0), count-1), min(max(end, 1), count))
}

// clampItemsToSubgrid clamps the placed items to a subgridded axis, which has
// no implicit tracks.
func clampItemsToSubgrid(items []*gridItem, forColumns bool, count int) {
	for _, item := range items {
		item.clampToSubgrid(forColumns, count)
	}
}

// fitToSubgriddedMinorAxis prepares the items for auto-placement when its
// minor axis (the columns, or the rows of a column flow) is subgridded and has
// count tracks. The spans of the items to place there are limited to them
// (ClampMinorMaxToSubgridArea, grid_placement.cc:399-409 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :393-403 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the items that are only
// placed in the major axis are clamped to them (RunAutoPlacementAlgorithm,
// :52 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func fitToSubgriddedMinorAxis(items []*gridItem, minorIsColumns bool, count int) {
	for _, item := range items {
		minorStart, _ := item.span(minorIsColumns)
		majorStart, _ := item.span(!minorIsColumns)
		switch {
		case minorStart >= 0 && majorStart < 0:
			item.clampToSubgrid(minorIsColumns, count)
		case minorStart < 0 && minorIsColumns:
			item.colSpan = min(item.colSpan, count)
		case minorStart < 0:
			item.rowSpan = min(item.rowSpan, count)
		}
	}
}
