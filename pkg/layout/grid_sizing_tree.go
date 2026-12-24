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
	items                []*gridItem
	oofChildren          []*LayoutInputNode
	colTracks, rowTracks []css.GridTrack
	// colSets and colSizing are the columns' initialized sets and the items
	// measured for them (initializeTrackSizes). A column pass sizes a copy
	// of the sets, so that every pass and constraint starts from the same
	// ones and measures nothing again.
	colSets   []gridSet
	colSizing []*gridSizingItem
	// layoutData outlives the tree: it is what the grid's items and
	// fragments are placed from.
	layoutData *gridTrackGeometry
}

// gridSizingTree is the placed grids that are sized together, in preorder.
// Layout and the intrinsic inline size computation both size one, so
// implicit tracks take part in each. Mirrors Blink's GridSizingTree
// (grid_sizing_tree.h:95-248 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :82-212 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's has a node
// per subgrid after its root; louis14 has no subgrid yet, so a tree holds
// its root only.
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

// buildGridSizingTree places the grid's items. The grid's available size,
// set before, resolves repeat(auto-fill/auto-fit): Indefinite gives one
// repetition. ignoreChildren places no items, as Blink's
// BuildGridSizingTreeIgnoringChildren. Mirrors BuildGridSizingTree
// (grid_layout_utils.cc:1037-1066, ignoring children :1069-1085 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :814-843, :846-862 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (gla *GridLayoutAlgorithm) buildGridSizingTree(ignoreChildren bool) gridSizingTree {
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

	var tree gridSizingTree
	tree.addToPreorderTraversal(&gridSizingNode{
		items: items, oofChildren: oofChildren,
		colTracks: colTracks, rowTracks: rowTracks,
		layoutData: &gridTrackGeometry{lines: lines},
	})
	return tree
}
