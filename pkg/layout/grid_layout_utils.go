package layout

import (
	"cmp"
	"math"
	"strings"

	"louis14/pkg/css"
)

// gridTrackBaselines holds one axis's shared baselines, per track: the
// major group's (aligned to the track's start) and the minor group's
// (aligned to its end), unset as -Inf. Mirrors the major/minor baselines of
// Blink's GridLayoutData (SetMajorBaseline / SetMinorBaseline /
// ResetBaselines; core/layout/grid/grid_data.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), keyed by track since every
// louis14 set is one track.
type gridTrackBaselines struct {
	major, minor []float64
}

func newGridTrackBaselines(trackCount int) *gridTrackBaselines {
	b := &gridTrackBaselines{major: make([]float64, trackCount), minor: make([]float64, trackCount)}
	for i := range b.major {
		b.major[i], b.minor[i] = math.Inf(-1), math.Inf(-1)
	}
	return b
}

// trackBaseline is the shared baseline an item aligns to: its start-most
// track's major baseline, or its end-most track's minor one ("a box
// spanning multiple shared alignment contexts participates in its
// start-most/end-most one"). Mirrors GetTrackBaseline
// (grid/grid_layout_utils.cc:26-39 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *gridTrackBaselines) trackBaseline(item *gridItem, forColumns bool) float64 {
	start, end := item.span(forColumns)
	if item.axis(forColumns).baselineGroup == BaselineGroupMajor {
		return b.major[start]
	}
	return b.minor[end-1]
}

// hasTrackBaseline reports whether an item's shared baseline is set.
func (b *gridTrackBaselines) hasTrackBaseline(item *gridItem, forColumns bool) bool {
	return b != nil && !math.IsInf(b.trackBaseline(item, forColumns), -1)
}

// setTrackBaseline raises the item's shared baseline to baseline. Mirrors
// SetTrackBaseline (grid_layout_utils.cc:50-64) with the max that
// GridLayoutData::SetMajorBaseline / SetMinorBaseline keep.
func (b *gridTrackBaselines) setTrackBaseline(item *gridItem, forColumns bool, baseline float64) {
	start, end := item.span(forColumns)
	if item.axis(forColumns).baselineGroup == BaselineGroupMajor {
		b.major[start] = math.Max(b.major[start], baseline)
	} else {
		b.minor[end-1] = math.Max(b.minor[end-1], baseline)
	}
}

// raisedTo is, per track, the greater of the baselines of b and of other;
// either may be nil.
func (b *gridTrackBaselines) raisedTo(other *gridTrackBaselines) *gridTrackBaselines {
	if b == nil || other == nil {
		return cmp.Or(b, other)
	}
	raised := newGridTrackBaselines(len(b.major))
	for i := range raised.major {
		raised.major[i], raised.minor[i] = max(b.major[i], other.major[i]), max(b.minor[i], other.minor[i])
	}
	return raised
}

// gridBaselineFragment is a grid item's fragment read in its baseline
// writing direction for one axis: Blink's LogicalBoxFragment(
// BaselineWritingDirection(direction), fragment) (logical_box_fragment.h:
// 33-78 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type gridBaselineFragment struct {
	item *gridItem
	wd   WritingDirectionMode
	// own: wd is the item's own writing mode, so its fragment's baselines
	// can be read (LogicalBoxFragment::IsWritingModeEqual).
	own bool
	// result is the layout read; without one, the fragment is only a
	// border box size long in wd, with no baselines of its own.
	result *LayoutResult
	size   float64
	// margins are the item's margins in the grid's writing direction, for
	// its baseline margin (GetExtraMarginForBaseline).
	margins LogicalEdges
	// subgridExtraMargin is what the item's own grid, a subgrid, adds to
	// that margin on the item's baseline side (subgridExtraMargins).
	subgridExtraMargin float64
}

// baselineFragment is the item's layout (item.result) read in its baseline
// writing direction for the columns (forColumns) or rows.
func (item *gridItem) baselineFragment(forColumns bool) gridBaselineFragment {
	return item.baselineFragmentOf(forColumns, item.result, item.margins)
}

func (item *gridItem) baselineFragmentOf(forColumns bool, result *LayoutResult, margins LogicalEdges) gridBaselineFragment {
	a := item.axis(forColumns)
	return gridBaselineFragment{item: item, wd: WritingDirectionMode{WM: a.baselineWritingMode, Dir: item.wdm.Dir},
		own: a.hasOwnBaselines, result: result, margins: margins,
		subgridExtraMargin: item.subgridExtraMarginForBaseline(forColumns)}
}

// subgridExtraMarginForBaseline is what the item's own grid, a subgrid, adds
// to its margin on its baseline side; 0 for an item of the grid itself
// (the subgridded items in GetExtraMarginForBaseline,
// grid_layout_utils.cc:144-163 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (item *gridItem) subgridExtraMarginForBaseline(forColumns bool) float64 {
	if item.ownItem == nil {
		return 0
	}
	owner, own, ownColumns := item.owner(forColumns)
	begin, end := own.span(ownColumns)
	// Blink reads the item's group in the axis of the grid being sized, which
	// in an orthogonal subgrid is the item's other axis.
	if own.axis(forColumns).baselineGroup == BaselineGroupMajor {
		return owner.tracks(ownColumns).startExtraMargin(begin)
	}
	return owner.tracks(ownColumns).endExtraMargin(end)
}

// synthesizedBaselineFragment is a border box size long in the item's
// baseline writing direction, without a layout: its baselines are
// synthesized.
func (item *gridItem) synthesizedBaselineFragment(forColumns bool, size float64, margins LogicalEdges) gridBaselineFragment {
	f := item.baselineFragmentOf(forColumns, nil, margins)
	f.size = size
	return f
}

// containerFragment is result, a layout of the item (item.result, or its
// fragment in one fragmentainer), read in the grid's writing direction:
// LogicalBoxFragment(container_writing_direction, fragment), as
// PlaceGridItems reads it (grid_layout_algorithm.cc:1846-1849 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (item *gridItem) containerFragment(result *LayoutResult) gridBaselineFragment {
	return gridBaselineFragment{item: item, wd: item.wdm, own: item.itemWDM.WM == item.wdm.WM, result: result, margins: item.margins}
}

// blockSize is the fragment's size along the baseline writing direction's
// block axis.
func (f gridBaselineFragment) blockSize() float64 {
	if f.result == nil {
		return f.size
	}
	return NewLogicalFragment(f.wd, f.result.Fragment).BlockSize()
}

// baseline is the fragment's first (or last) baseline, or not ok when it
// has none in this writing mode: a fragment has baselines only in its own
// writing mode, and a scroll container's are clamped to its block size.
// Mirrors LogicalBoxFragment::FirstBaseline / LastBaseline. Last baselines
// are read only when a first exists; a result without a last baseline
// gives its first.
func (f gridBaselineFragment) baseline(isLast bool) (float64, bool) {
	r := f.result
	if r == nil || !f.own || !r.HasBaseline {
		return 0, false
	}
	b := r.Baseline
	if isLast && r.HasLastBaseline {
		b = r.LastBaseline
	}
	if f.item.node != nil && isScrollContainerBox(f.item.style, f.item.node.DOMNode) {
		b = math.Max(0, math.Min(b, f.blockSize()))
	}
	return b, true
}

// logicalBaseline is the item's baseline measured from its block-start
// edge, or for a last baseline from its block-end edge, synthesized from the
// border box when it has none. Mirrors GetLogicalBaseline
// (grid_layout_utils.cc:41-48) with FirstBaselineOrSynthesize /
// LastBaselineOrSynthesize and SynthesizedBaseline (logical_box_fragment.h:
// 33-78 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (f gridBaselineFragment) logicalBaseline(isLast bool) float64 {
	if isLast {
		return f.blockSize() - f.baselineOrSynthesize(f.item.centralBaseline, true)
	}
	return f.baselineOrSynthesize(f.item.centralBaseline, false)
}

// baselineOrSynthesize is the fragment's first (last) baseline from its
// block-start edge, synthesized from its border box when it has none.
// Mirrors LogicalBoxFragment::FirstBaselineOrSynthesize /
// LastBaselineOrSynthesize (logical_box_fragment.h:53-78 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (f gridBaselineFragment) baselineOrSynthesize(centralBaseline, isLast bool) float64 {
	if b, ok := f.baseline(isLast); ok {
		return b
	}
	return f.synthesizedLogicalBaseline(f.blockSize(), centralBaseline, false)
}

// synthesizedLogicalBaseline is the baseline synthesized for a border box
// blockSize long in the baseline writing direction: its block-end edge
// (block-start in flipped lines) for an alphabetic font baseline, its
// center for a central one, measured from the block-end edge for a last
// baseline. Mirrors GetSynthesizedLogicalBaseline
// (grid_layout_utils.cc:1088-1100) with LogicalBoxFragment::
// SynthesizedBaseline (logical_box_fragment.h:33-40 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (f gridBaselineFragment) synthesizedLogicalBaseline(blockSize float64, centralBaseline, isLast bool) float64 {
	b := SynthesizedBaseline(centralBaseline, f.wd.IsFlippedLines(), blockSize)
	if isLast {
		return blockSize - b
	}
	return b
}

// extraMarginForBaseline is the margin an item's baseline sits behind in
// its baseline writing direction: its block-start margin, or block-end for
// a last baseline. Mirrors GetExtraMarginForBaseline
// (grid_layout_algorithm.cc:540-559 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (f gridBaselineFragment) extraMarginForBaseline(forColumns bool) float64 {
	margins := LogicalToLogical(f.margins, f.item.wdm, f.wd)
	item := f.item
	if item.ownItem != nil {
		// See subgridExtraMarginForBaseline for the axis.
		item = item.ownItem
	}
	if item.axis(forColumns).alignment == AxisEdgeLastBaseline {
		return f.subgridExtraMargin + margins.BlockEnd
	}
	return f.subgridExtraMargin + margins.BlockStart
}

// baselineShim is how far a baseline-aligned item with baseline itemBaseline sits
// below its shared baseline, its baseline margin excluded: 0 when the
// shared baseline is unset or the item is not baseline-aligned. Mirrors
// CalculateBaselineShim (grid_layout_algorithm.cc:606-623 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *gridTrackBaselines) baselineShim(f gridBaselineFragment, forColumns bool, itemBaseline float64) float64 {
	if !f.item.axis(forColumns).isBaselineAligned() || !b.hasTrackBaseline(f.item, forColumns) {
		return 0
	}
	return b.trackBaseline(f.item, forColumns) - itemBaseline - f.extraMarginForBaseline(forColumns)
}

// synthesizedBaselineShims are the shims in the min-content and max-content
// contributions of a baseline-aligned item, whose border box is minSize and
// maxSize there: those of its synthesized baselines (MinOrMaxContentSize,
// grid_layout_algorithm.cc:651-661 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *gridTrackBaselines) synthesizedBaselineShims(f gridBaselineFragment, forColumns bool, minSize, maxSize float64) (minShim, maxShim float64) {
	isLast := f.item.axis(forColumns).alignment == AxisEdgeLastBaseline
	return b.baselineShim(f, forColumns, f.synthesizedLogicalBaseline(minSize, f.item.centralBaseline, isLast)),
		b.baselineShim(f, forColumns, f.synthesizedLogicalBaseline(maxSize, f.item.centralBaseline, isLast))
}

// createSubgridBaselines are the shared baselines of a subgrid in a
// subgridded axis: those of its parent grid (b) for the tracks in span, less
// what the subgrid puts between the track's edge and its own track. delta is
// the difference between the two gutters. nil when b is. Mirrors
// CreateSubgridBaselines (grid_track_collection.cc:881-944,
// grid_layout_utils.cc:1182-1212 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (b *gridTrackBaselines) createSubgridBaselines(span subgridTrackSpan, delta float64) *gridTrackBaselines {
	if b == nil {
		return nil
	}
	n := span.end - span.begin
	sub := newGridTrackBaselines(n)
	for i := range n {
		majorAdjust, minorAdjust, track := delta/2, delta/2, span.begin+i
		if i == 0 {
			majorAdjust = span.outerStart
		}
		if i == n-1 {
			minorAdjust = span.outerEnd
		}
		if span.isOppositeDirection {
			track = span.end - i - 1
			sub.minor[i], sub.major[i] = b.major[track]-minorAdjust, b.minor[track]-majorAdjust
		} else {
			sub.major[i], sub.minor[i] = b.major[track]-majorAdjust, b.minor[track]-minorAdjust
		}
	}
	return sub
}

// computeLaidOutItemBaselines is computeGridItemBaselines from the items'
// current layouts.
func computeLaidOutItemBaselines(items []*gridItem, forColumns bool, trackCount int) *gridTrackBaselines {
	return computeGridItemBaselines(items, forColumns, trackCount, func(item *gridItem) (gridBaselineFragment, bool) {
		return item.baselineFragment(forColumns), item.result != nil
	})
}

// computeGridItemBaselines is one axis's shared baselines from the items'
// fragments (fragment: their final layout, or a measure layout while the
// tracks are sized; not ok to skip an item): each baseline-aligned item's
// logical baseline plus its start margin (end margin for a last baseline)
// in its baseline writing direction, after its alignment fallback is
// decided. Mirrors ComputeGridItemBaselines (grid_layout_algorithm.cc:
// 951-1036) with GetExtraMarginForBaseline (:540-559) and StoreItemBaseline
// (grid_layout_utils.cc:66-84 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// nil when no item is baseline-aligned in the axis
// (GridLayoutData::HasBaselines).
func computeGridItemBaselines(items []*gridItem, forColumns bool, trackCount int, fragment func(*gridItem) (gridBaselineFragment, bool)) *gridTrackBaselines {
	var b *gridTrackBaselines
	for _, item := range items {
		if !item.axis(forColumns).isBaselineSpecified() {
			continue
		}
		f, ok := fragment(item)
		if !ok {
			continue
		}
		_, hasBaseline := f.baseline(false)
		item.setAlignmentFallback(forColumns, !hasBaseline)
		a := item.axis(forColumns)
		if !a.isBaselineAligned() {
			continue
		}
		if b == nil {
			b = newGridTrackBaselines(trackCount)
		}
		isLast := a.alignment == AxisEdgeLastBaseline
		b.setTrackBaseline(item, forColumns, f.extraMarginForBaseline(forColumns)+f.logicalBaseline(isLast))
	}
	return b
}

// baselineOffset is a baseline-aligned item's offset in its grid area of
// areaSize: its shared baseline less its own, from the area's start for
// the major group, or placed back from the area's end for the minor group;
// 0 for an item that is not baseline-aligned or has no shared baseline. Mirrors
// ComputeBaselineOffset (grid_layout_utils.cc:86-113 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *gridTrackBaselines) baselineOffset(item *gridItem, forColumns bool, areaSize, itemSize float64) float64 {
	a := item.axis(forColumns)
	if !a.isBaselineAligned() || !b.hasTrackBaseline(item, forColumns) {
		return 0
	}
	delta := b.trackBaseline(item, forColumns) -
		item.baselineFragment(forColumns).logicalBaseline(a.alignment == AxisEdgeLastBaseline)
	if a.baselineGroup == BaselineGroupMajor {
		return delta
	}
	return areaSize - delta - itemSize
}

// gridBaselineAccumulator collects a grid container's first and last
// baselines while its items are placed: its first (last) row's major or
// minor shared baseline, else the first-baseline-or-synthesized (last) of
// the start-most (end-most) item. Mirrors GridBaselineAccumulator
// (grid/grid_baseline_accumulator.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); offsets are from the grid's
// border-box block-start edge.
type gridBaselineAccumulator struct {
	centralBaseline             bool
	firstRow, lastRow           int // rows with content, -1 when none
	firstMajor, firstMinor      *gridSetBaseline
	lastMajor, lastMinor        *gridSetBaseline
	firstFallbackItem           *gridItem
	lastFallbackItem            *gridItem
	firstFallback, lastFallback float64
}

type gridSetBaseline struct {
	row      int
	baseline float64
}

func newGridBaselineAccumulator(centralBaseline bool) *gridBaselineAccumulator {
	return &gridBaselineAccumulator{centralBaseline: centralBaseline, firstRow: -1, lastRow: -1}
}

// accumulate records a placed item whose fragment (result's) starts
// blockOffset below the grid fragment's block-start edge
// (GridBaselineAccumulator::Accumulate).
func (a *gridBaselineAccumulator) accumulate(item *gridItem, result *LayoutResult, blockOffset float64) {
	f := item.containerFragment(result)
	if a.firstFallbackItem == nil || item.startsBefore(a.firstFallbackItem) {
		a.firstFallbackItem, a.firstFallback = item, blockOffset+f.baselineOrSynthesize(a.centralBaseline, false)
	}
	if a.lastFallbackItem == nil || item.endsAfter(a.lastFallbackItem) {
		a.lastFallbackItem, a.lastFallback = item, blockOffset+f.baselineOrSynthesize(a.centralBaseline, true)
	}
	if a.firstRow < 0 || item.rowStart < a.firstRow {
		a.firstRow = item.rowStart
	}
	if a.lastRow < 0 || item.rowEnd-1 > a.lastRow {
		a.lastRow = item.rowEnd - 1
	}
}

// accumulateRows records the rows' shared baselines, row i starting at
// contentStart+rows.offsets[i] and rows.sizes[i] long
// (GridBaselineAccumulator::AccumulateRows).
func (a *gridBaselineAccumulator) accumulateRows(contentStart float64, rows *gridLayoutTrackCollection, b *gridTrackBaselines) {
	if b == nil {
		return
	}
	for i := range rows.offsets {
		start := contentStart + rows.offsets[i]
		if major := b.major[i]; !math.IsInf(major, -1) {
			sb := &gridSetBaseline{i, start + major}
			if a.firstMajor == nil {
				a.firstMajor = sb
			}
			a.lastMajor = sb
		}
		if minor := b.minor[i]; !math.IsInf(minor, -1) {
			sb := &gridSetBaseline{i, start + rows.sizes[i] - minor}
			if a.firstMinor == nil {
				a.firstMinor = sb
			}
			a.lastMinor = sb
		}
	}
}

// firstBaseline is the grid's first baseline, or not ok without items.
func (a *gridBaselineAccumulator) firstBaseline() (float64, bool) {
	switch {
	case a.firstMajor != nil && a.firstMajor.row == a.firstRow:
		return a.firstMajor.baseline, true
	case a.firstMinor != nil && a.firstMinor.row == a.firstRow:
		return a.firstMinor.baseline, true
	case a.firstFallbackItem != nil:
		return a.firstFallback, true
	}
	return 0, false
}

// lastBaseline is the grid's last baseline, or not ok without items.
func (a *gridBaselineAccumulator) lastBaseline() (float64, bool) {
	switch {
	case a.lastMinor != nil && a.lastMinor.row == a.lastRow:
		return a.lastMinor.baseline, true
	case a.lastMajor != nil && a.lastMajor.row == a.lastRow:
		return a.lastMajor.baseline, true
	case a.lastFallbackItem != nil:
		return a.lastFallback, true
	}
	return 0, false
}

// startsBefore orders items by row start, then column start (the
// accumulator's StartsBefore).
func (item *gridItem) startsBefore(other *gridItem) bool {
	if item.rowStart != other.rowStart {
		return item.rowStart < other.rowStart
	}
	return item.colStart < other.colStart
}

// endsAfter orders items by row end, then column end, preferring the later
// item on a tie (the accumulator's EndsAfter).
func (item *gridItem) endsAfter(other *gridItem) bool {
	if item.rowEnd != other.rowEnd {
		return item.rowEnd > other.rowEnd
	}
	return item.colEnd >= other.colEnd
}

// AlignmentOffsetForOutOfFlow sets a grid out-of-flow child's static
// position edges from its alignment in each axis, moving the static point
// to the containing area's middle or end for center or end alignment.
// Mirrors AlignmentOffsetForOutOfFlow (grid/grid_layout_utils.cc:466-503 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func AlignmentOffsetForOutOfFlow(inlineAxisEdge, blockAxisEdge AxisEdge, containerSize LogicalSize, staticPosition *LogicalStaticPosition) {
	staticPosition.InlineEdge = staticEdgeAlong(inlineAxisEdge, containerSize.InlineSize, &staticPosition.Offset.InlineOffset)
	staticPosition.BlockEdge = staticEdgeAlong(blockAxisEdge, containerSize.BlockSize, &staticPosition.Offset.BlockOffset)
}

// staticEdgeAlong is edge's static-position edge, moving offset to the
// middle or end of an area size long for a center or end edge.
func staticEdgeAlong(edge AxisEdge, size float64, offset *float64) StaticPositionEdge {
	staticEdge := staticEdgeOfAxisEdge(edge)
	switch staticEdge {
	case StaticEdgeCenter:
		*offset += size / 2
	case StaticEdgeEnd:
		*offset += size
	}
	return staticEdge
}

// gridItemHasDescendantThatDependsOnPercentageBlockSize reports whether a
// child of node's lays out against node's percentage resolution block size.
// Stands in for LayoutResult::HasDescendantThatDependsOnPercentageBlockSize,
// which louis14's layout results do not carry. Every citation below is @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b unless it names another commit.
//
// Blink sets the flag as children are added to the item's fragment
// (FragmentBuilder::PropagateFromLayoutResultAndFragment,
// fragment_builder.cc:411-434), for an in-flow or floating child whose
// block size, or its min or max, is a percentage (PhysicalFragment::
// DependsOnPercentageBlockSize, physical_fragment.cc:742-775), and for a
// relatively positioned child with a percentage inset in the block axis. An
// inline box, a ruby or a ruby text one included (IsLayoutInline), passes
// the question on to its own children (:744-746). A box that passes its
// percentage size on, an anonymous block or, in a quirks-mode document, one
// of auto block size, answers for its children as well as for its own min
// and max block size (:762-765,
// useParentPercentageResolutionBlockSizeForChildren): a block child is
// asked gridItemDependsOnPercentageBlockSize. The child's block size is its
// own writing mode's (ComputedStyle::LogicalHeight, :768-770); the insets
// are those of node's block axis (fragment_builder.cc:421-433).
//
// The insets of an inline box are read as a block's are. A relatively
// positioned one has a box fragment (LayoutInline::
// ComputeInitialShouldCreateBoxFragment, layout_inline.cc:220-227 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :211-218), and its line, or the
// inline box it is in, propagates from that fragment with the same function
// (LineBoxFragmentBuilder::PropagateChildrenDataFromLineItems,
// inline/line_box_fragment_builder.cc:63-77; InlineLayoutStateStack::BoxData::
// CreateBoxFragment, inline/inline_box_state.cc:1096-1109 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1083-1090). A <br> and a <wbr>
// are elements here and text in Blink (isLineBreakElement), with no fragment
// to propagate from, so their style is not read.
//
// The item's own layout has a say too: a grid resets the flag
// (GridLayoutAlgorithm::Layout, grid_layout_algorithm.cc:187 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :185), a column flex container
// sets it for an item's percentage flex-basis (FlexLayoutAlgorithm,
// flex_layout_algorithm.cc:947-950, :1339-1340), and a fieldset for its own
// percentage block size, which its anonymous content box takes
// (FieldsetLayoutAlgorithm::Layout, forms/fieldset_layout_algorithm.cc:
// 150-157).
//
// Not gridItemDependsOnPercentageBlockSize: that one asks of the item
// itself, its own percentage block size included, and of its children
// through this one where it passes its size on, to tell whether its
// first-pass layout can stand for its row contribution; this one asks of
// the item's children (and, for a fieldset, of the size its content box
// takes), to tell whether the item may grow as it fragments
// (MinBlockSizeShouldEncompassIntrinsicSize).
func gridItemHasDescendantThatDependsOnPercentageBlockSize(node *LayoutInputNode, wdm WritingDirectionMode) bool {
	nodeStyle := node.Style()
	isColumnFlex := false
	if node.IsFieldsetContainer() {
		// A fieldset is laid out as one whatever its display, which its
		// content box carries.
		if gridItemHasPercentageSize(nodeStyle, logicalBlockSizeProperty(NewWritingDirectionMode(nodeStyle))) {
			return true
		}
	} else {
		switch nodeStyle.GetDisplay() {
		case css.DisplayGrid, css.DisplayInlineGrid:
			return false
		case css.DisplayFlex, css.DisplayInlineFlex:
			isColumnFlex = resolvedIsColumnFlexDirection(nodeStyle)
		}
	}
	insetStart, insetEnd := "top", "bottom"
	if wdm.IsVertical() {
		insetStart, insetEnd = "left", "right"
	}
	for _, child := range node.Children() {
		style := child.Style()
		if child.IsText() || style == nil || style.HasOutOfFlowPosition() ||
			(child.DOMNode != nil && isLineBreakElement(child.DOMNode)) {
			continue
		}
		// Checked before the recursion: an inline box's insets are its
		// own. An anonymous box is not positioned.
		if style.GetPosition() == css.PositionRelative &&
			(propertyHasPercent(style, insetStart) || propertyHasPercent(style, insetEnd)) {
			return true
		}
		if IsLayoutInline(style, child.DOMNode) {
			if gridItemHasDescendantThatDependsOnPercentageBlockSize(child, wdm) {
				return true
			}
		} else if gridItemDependsOnPercentageBlockSize(child, NewWritingDirectionMode(style)) ||
			(isColumnFlex && propertyHasPercent(style, "flex-basis")) {
			return true
		}
	}
	return false
}

// resolvedIsColumnFlexDirection reports whether a flex container of this
// style lays its items out in a column. Mirrors ComputedStyle::
// ResolvedIsColumnFlexDirection (core/style/computed_style.h:1102-1108 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) with the flex algorithm's own
// reading of the direction, which needs nothing but the style.
func resolvedIsColumnFlexDirection(style *css.Style) bool {
	return strings.HasPrefix((&FlexLayoutAlgorithm{style: style}).getFlexDirection(), "column")
}

// useParentPercentageResolutionBlockSizeForChildren reports whether node's
// children resolve their percentage block sizes against what node's parent
// gives it. An anonymous block, inline-block or flow-root does, unless it
// is a fieldset's content box in a document that is not in quirks mode; an
// anonymous box of another display, as a table part, is like a box that is
// not anonymous. A box that is not anonymous does only in a quirks-mode
// document, when its block size is auto and it does not fill the viewport
// (https://quirks.spec.whatwg.org/#the-percentage-height-calculation-quirk),
// unless it is replaced, a table cell, out of flow, or a flex or grid
// container. Mirrors BlockNode::UseParentPercentageResolutionBlockSizeForChildren
// (core/layout/block_node.cc:1280-1330 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1253-1303 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: the thumb of an
// <input type=range> (:1313-1325 @ feb46ee8), which louis14 does not lay
// out as a box of the page, and layout-custom boxes, which it does not
// have. The document is read last: it is the only test that walks the tree.
func useParentPercentageResolutionBlockSizeForChildren(node *LayoutInputNode) bool {
	if !isLayoutBlock(node) {
		return false
	}
	style := node.Style()
	if node.IsAnonymous() {
		switch style.GetDisplay() {
		case css.DisplayBlock, css.DisplayInlineBlock, css.DisplayFlowRoot:
			return !node.IsAnonymousFieldsetContentBox() || nodeDocument(node).InQuirksMode()
		}
		return false
	}
	if style.HasOutOfFlowPosition() {
		return false
	}
	switch style.GetDisplay() {
	case css.DisplayTableCell, css.DisplayFlex, css.DisplayInlineFlex, css.DisplayGrid, css.DisplayInlineGrid:
		return false
	}
	return hasAutoLogicalHeight(style) && nodeDocument(node).InQuirksMode() && !isQuirkyAndFillsViewport(node)
}

// hasAutoOrContentOrIntrinsicBlockSize reports whether style's block size
// is auto or an intrinsic keyword: LogicalHeight().HasAutoOrContentOrIntrinsic()
// (grid_layout_utils.cc:1486, :1515 @
// feb46ee808abee961e9321277b70b55697d3f8ad; grid_layout_algorithm.cc:2020,
// :2036 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasAutoOrContentOrIntrinsicBlockSize(style *css.Style, wdm WritingDirectionMode) bool {
	prop := logicalBlockSizeProperty(wdm)
	v, _ := style.Get(prop)
	return isAutoSizeValue(style, prop) || IsIntrinsicKeyword(v)
}

// MinBlockSizeShouldEncompassIntrinsicSize reports whether a fragmented
// grid item's block size should grow to its fragmented content when that
// is taller than its grid area, so that its row is expanded for it. Mirrors
// MinBlockSizeShouldEncompassIntrinsicSize (grid_layout_utils.cc:1457-1516
// @ feb46ee808abee961e9321277b70b55697d3f8ad; the lambda
// MinBlockSizeShouldEncompassIntrinsicSize of GridLayoutAlgorithm::
// PlaceGridItemsForFragmentation, grid_layout_algorithm.cc:1994-2037 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). layoutData.rows is Blink's
// opt_row_track_collection, which louis14's one caller always has; a row's
// track size stands in for its range's TrackSpanProperties (set from the
// track sizes in grid_track_collection.cc:1121-1143 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), every louis14 range holding one
// track.
func MinBlockSizeShouldEncompassIntrinsicSize(item *gridItem, containerStyle *css.Style, hasDescendantThatDependsOnPercentageBlockSize bool, layoutData *gridTrackGeometry) bool {
	if hasDescendantThatDependsOnPercentageBlockSize {
		return false
	}
	if item.isMonolithic() {
		return false
	}
	// A definite block size is the item's size, unless every fragment adds
	// its own cloned decorations to it.
	if !hasAutoOrContentOrIntrinsicBlockSize(item.style, item.wdm) && !hasCloneBoxDecorationBreak(item.style) {
		return false
	}
	if item.rowEnd-item.rowStart > 1 {
		return false
	}
	row := layoutData.rows.trackSizes[item.rowStart]
	// A fixed maximum track with no intrinsic sizing function does not grow.
	if row.hasFixedMax() && !row.hasIntrinsicMin() && !row.hasIntrinsicMax() {
		return false
	}
	return !row.hasFixedMin() || hasAutoOrContentOrIntrinsicBlockSize(containerStyle, item.wdm)
}

// isMonolithic reports whether the item cannot fragment, as the grid's
// child. Mirrors LayoutInputNode::IsMonolithic on a grid item
// (layout_input_node.h:175-180 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (item *gridItem) isMonolithic() bool {
	return item.node.IsMonolithic(item.wdm.WM != item.itemWDM.WM)
}
