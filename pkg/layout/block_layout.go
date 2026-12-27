package layout

import (
	"cmp"
	"math"
	"strings"
	"sync/atomic"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// BlockLayoutAlgorithm implements the block formatting context layout.
// It positions block-level children sequentially in the block direction,
// handling margin collapsing, auto sizing, floats, and clear.
//
// Ported from Blink's BlockLayoutAlgorithm.
type BlockLayoutAlgorithm struct {
	ctx   *LayoutContext
	node  *LayoutInputNode
	style *css.Style
	space ConstraintSpace

	// replacedChildPercentage memoizes replacedChildPercentageBlockSize.
	replacedChildPercentage *replacedChildPercentage

	// fragmentainerOffsetForChildren is the fragmentainer offset of this
	// block's content edge — the origin every child block offset, line
	// offset and float offset is measured from. bla.space.FragmentainerOffset
	// is the block's own border edge (Blink ConstraintSpace::
	// FragmentainerOffset(), constraint_space.h:335-346 @ a9f50e522efa), so
	// children sit one block-start border+scrollbar+padding further in.
	// Mirrors Blink's LayoutAlgorithm::FragmentainerOffsetForChildren()
	// (layout_algorithm.h:164-166) as consumed by BreakBeforeChildIfNeeded
	// and CreateConstraintSpaceForChild, whose BFC block offsets are past
	// the container's BorderScrollbarPadding() (block_layout_algorithm.cc:
	// 3156-3158, :3620-3633). Set once in Layout() from the fragment
	// geometry; meaningful only when HasBlockFragmentation.
	//
	// The block-start edge counts only on the first fragment: Layout()
	// clears it from the fragment geometry on a slice-mode continuation
	// (Blink ClearBorderScrollbarPaddingBlockStart, fragmentation_utils.cc:
	// 504-510), so a resumed fragment has consumed nothing before its first
	// child and MovePastBreakpoint's refuse_break_before (:1169-1171) holds
	// again — counting a repeated edge re-pushes the first child from every
	// column and never terminates. A box-decoration-break:clone box repeats
	// the edge on every fragment, so FragmentainerOffset(is_for_children)
	// pulls the offset back by it (fragmentation_utils.h:205-235) and
	// children measure against fragmentainerCapacityForChildren, which
	// excludes the cloned edges: a child at the content edge is again at
	// the fragmentainer start.
	fragmentainerOffsetForChildren float64

	// containerBuilder is the builder of the fragment being laid out,
	// created in Layout(). Mirrors Blink's LayoutAlgorithm::
	// container_builder_ (layout_algorithm.h:299 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which Blink's
	// FragmentainerCapacity / FragmentainerOffset / FragmentainerSpaceLeft
	// read (fragmentation_utils.h:153-257). The only access path to the
	// builder: Layout and its helpers read the field.
	containerBuilder *BoxFragmentBuilder

	// boxType is the type of fragment this algorithm produces. A column box
	// (fragmentainer) is sized by its multicol, not by FinishFragmentation.
	// Mirrors Blink's LayoutAlgorithm::SetBoxType (column_layout_algorithm.cc:
	// 945, :1639 @ a9f50e522efa).
	boxType BoxType

	// earlyBreak, when set, is where to break: this algorithm is the
	// relayout of a block that found a better breakpoint than where it ran
	// out of space (a line for orphans / widows, or a child block, before
	// or inside it), or this block's parent is such a relayout and the
	// breakpoint is inside this block (ConstraintSpace.EarlyBreak). Mirrors
	// Blink's LayoutAlgorithm::early_break_ (layout_algorithm.h:295-297 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	earlyBreak *EarlyBreak

	// relayoutSpaceShortage is the space shortage the pass that found
	// earlyBreak detected. Breaking earlier, the relayout does not run out
	// of space, so it repeats that shortage. Mirrors LayoutAlgorithm::
	// SetupRelayoutData's kRelayoutForEarlyBreak branch (layout_algorithm.h:
	// 210-216 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	relayoutSpaceShortage float64

	// firstOverflowingLine is the line box index at which the inline
	// content ran out of fragmentainer space (0: none yet). That is where
	// the break goes, unless widows require an earlier one. Mirrors Blink's
	// BlockLayoutAlgorithm::first_overflowing_line_ (block_layout_algorithm.h:
	// 550-553 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	firstOverflowingLine int

	// fitAllLines is set when as many lines as fit are to stay in this
	// fragment (no earlier break for widows): there are enough widows for
	// the next fragment, or the orphans / widows request cannot be met.
	// Mirrors Blink's BlockLayoutAlgorithm::fit_all_lines_
	// (block_layout_algorithm.h:555-559).
	fitAllLines bool

	// isMeasuringTextFit is set on the copy of a block that finds out the
	// scale text-fit: consistent gives its lines, which are not scaled in it
	// (measurePerBlockScale). Mirrors BlockLayoutAlgorithm::
	// is_measuring_text_fit_ (block_layout_algorithm.cc:651 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	isMeasuringTextFit bool

	// textFitMeasure is what the copy measured, nil before it ran.
	textFitMeasure *textFitMeasure

	// inlineItemsCache holds this block's prepared inline items once
	// prepareInlineItems has run.
	inlineItemsCache *inlineItems

	// lineClamp is the line clamping at the place that the layout has come to
	// (BlockLayoutAlgorithm::line_clamp_data_).
	lineClamp blockLineClampData
}

// NewBlockLayoutAlgorithm creates a block layout algorithm for the given
// layout node with the given constraint space.
func NewBlockLayoutAlgorithm(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace) *BlockLayoutAlgorithm {
	return &BlockLayoutAlgorithm{
		ctx:        ctx,
		node:       node,
		style:      node.Style(),
		space:      space,
		earlyBreak: space.EarlyBreak,
		lineClamp:  blockLineClampData{lineClampData: space.LineClampData},
	}
}

// SetBoxType sets the type of fragment this algorithm produces. Mirrors
// Blink's LayoutAlgorithm::SetBoxType.
func (bla *BlockLayoutAlgorithm) SetBoxType(t BoxType) {
	bla.boxType = t
}

// childAvailableBlockSize is the block size this block offers its children,
// block-level ones and lines alike, before the anonymous-block step of
// CalculateChildAvailableSize (anonymousChildAvailableBlockSize): its own
// content block size when it has one (explicitBlockSize), else indefinite.
// geom is the block's initial fragment geometry.
//
// A box that fills the viewport has a block size before its children are
// laid out, clamped by its min and max block sizes: the intrinsic size of
// CalculateInitialFragmentGeometry's ComputeInitialBlockSizeForFragment
// (length_utils.cc:1743-1746 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :1739-1742 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The box is sized
// by its content all the same (clampIntrinsicBlockSizeToFillViewport).
//
// An anonymous space (a fragmentainer's) gives its children its available
// block-size (CalculateChildAvailableSize, length_utils.cc:1781-1785 @
// a9f50e522efa; CreateConstraintSpaceForFragmentainer sets IsAnonymous,
// fragmentation_utils.cc:1393 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (bla *BlockLayoutAlgorithm) childAvailableBlockSize(wdm WritingDirectionMode, geom FragmentGeometry, explicitBlockSize float64, hasExplicitBlock bool) float64 {
	if bla.space.IsAnonymous {
		return bla.space.AvailableSize.BlockSize.Float64()
	}
	if hasExplicitBlock {
		return explicitBlockSize
	}
	if defaultBlockSize := calculateDefaultBlockSize(bla.space, bla.node, bla.style, wdm, geom); defaultBlockSize != Indefinite {
		_, available := ComputeBlockSizeForFragment(bla.style, wdm, bla.space, geom, defaultBlockSize-geom.BlockBorderPadding())
		return available
	}
	return Indefinite
}

// childPercResolutionBlockSize returns the block size this block's
// children resolve their percentages against, given the block size it
// offers them (childAvailableBlock). An anonymous space (a column box,
// whose own block-size is the fragmentainer's, not the containing block's
// CSS height) passes its own percentage-resolution block-size on: the
// dedicated one the multicol passes in (CreateConstraintSpaceForFragmentainer,
// fragmentation_utils.cc:1388, :1393 @ a9f50e522efa). So does an anonymous
// block (a block-in-inline split, say), so that the percentages reach the
// real containing block (isAnonymousBlockFlow). Any other block gives its
// child available block size, and when that is indefinite, its own
// percentage-resolution block-size if it passes it through: in a
// quirks-mode document, most auto-height boxes
// (https://quirks.spec.whatwg.org/#the-percentage-height-calculation-quirk).
// A table cell's child (isTableCellChild) never does.
//
// Mirrors blink::CalculateChildPercentageSize and AdjustChildPercentageSize
// (core/layout/length_utils.cc:1816-1834, :1800-1811 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1810-1828, :1794-1805 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). ConstraintSpace::
// IsTableCellChild (set in CreateConstraintSpaceForChild,
// block_layout_algorithm.cc:3520-3521 @ feb46ee8) is read off the tree here.
func childPercResolutionBlockSize(bla *BlockLayoutAlgorithm, childAvailableBlock float64) float64 {
	spacePercentageBlockSize := bla.space.PercentageResolutionSize.BlockSize.Float64()
	if bla.space.IsAnonymous {
		return spacePercentageBlockSize
	}
	if childAvailableBlock != Indefinite {
		return childAvailableBlock
	}
	if bla.space.IsBlockSizeIndefinite() || bla.node == nil {
		return Indefinite
	}
	if isAnonymousBlockFlow(bla.node) ||
		(!isTableCellChild(bla.node) && useParentPercentageResolutionBlockSizeForChildren(bla.node)) {
		return spacePercentageBlockSize
	}
	// Otherwise an auto block-size gives children an indefinite percentage
	// block-size.
	return Indefinite
}

// isAnonymousBlockFlow reports whether n is an anonymous block, which a
// fieldset's anonymous content box, a flow root, is not. Mirrors
// LayoutObject::IsAnonymousBlockFlow (core/layout/layout_object.h:1382-1386 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1334-1338 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isAnonymousBlockFlow(n *LayoutInputNode) bool {
	return n.IsAnonymous() && n.Style() != nil && n.Style().GetDisplay() == css.DisplayBlock
}

// marginsIgnoredForStretch are the block sides of child, in this block's
// writing direction, whose margins a `stretch` size leaves alone: those that
// may collapse with this block's. An anonymous block passes on its own. geom
// is this block's geometry. Mirrors the end of
// BlockLayoutAlgorithm::CreateConstraintSpaceForChild
// (block_layout_algorithm.cc:3711-3737 @
// feb46ee808abee961e9321277b70b55697d3f8ad); its inline children are laid out
// in this block's own space here.
func (bla *BlockLayoutAlgorithm) marginsIgnoredForStretch(child *LayoutInputNode, geom FragmentGeometry) geometry.LogicalBoxSides {
	if bla.space.IsNewFormattingContext {
		return geometry.LogicalBoxSides{}
	}
	if bla.node != nil && isAnonymousBlockFlow(bla.node) {
		own := bla.space.IgnoreMarginsForStretch
		return geometry.LogicalBoxSides{BlockStart: own.BlockStart, BlockEnd: own.BlockEnd}
	}
	prop := logicalBlockSizeProperty(bla.space.WritingDirection)
	if !isAnonymousBlockFlow(child) &&
		!isStretch(child.Style(), prop) && !isStretch(child.Style(), "min-"+prop) && !isStretch(child.Style(), "max-"+prop) {
		return geometry.LogicalBoxSides{}
	}
	return geometry.LogicalBoxSides{
		BlockStart: geom.Border.BlockStart+geom.Padding.BlockStart == 0,
		BlockEnd:   geom.Border.BlockEnd+geom.Padding.BlockEnd == 0,
	}
}

// calculateQuirkyBodyMarginBlockSum returns the block margins of a <body>
// that fills the viewport, as they collapse: what its border box leaves of
// the available block size. endMarginStrut is the strut at the end of the
// children. While every margin so far adjoins the body's block-start
// (bfcBlockOffsetUnresolved) it collapses with the body's block-start
// margin, and the block-end margin is added whole. Once the body's offset
// is resolved, blockStartStrut, the strut that collapsed up through its
// block-start, moved it together with its block-start margin, and the
// block-end margin joins endMarginStrut. No sum (false) for a box that is
// not such a body, has a block size, or is a new formatting context: those
// keep their own margins.
//
// Mirrors BlockLayoutAlgorithm::CalculateQuirkyBodyMarginBlockSum
// (core/layout/block_layout_algorithm.cc:3919-3944 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :3850-3875 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink reads the offset the body
// moved by off the BFC offsets, which hold the margins of the body's earlier
// siblings too; the space does not carry their strut here, so a displayed
// <head> with a block-end margin is not counted. Quirky margins
// (HasMarginBlockEndQuirk) are not ported.
func (bla *BlockLayoutAlgorithm) calculateQuirkyBodyMarginBlockSum(wdm WritingDirectionMode, endMarginStrut, blockStartStrut MarginStrut, bfcBlockOffsetUnresolved bool) (float64, bool) {
	if bla.space.IsNewFormattingContext || !isQuirkyAndFillsViewport(bla.node) || !hasAutoLogicalHeight(bla.style) {
		return 0, false
	}
	margins := ResolveMargins(bla.style, wdm, bla.space.AvailableSize.InlineSize.Float64())
	if bfcBlockOffsetUnresolved {
		endMarginStrut.Append(margins.BlockStart)
		return endMarginStrut.Resolve() + margins.BlockEnd, true
	}
	blockStartStrut.Append(margins.BlockStart)
	endMarginStrut.Append(margins.BlockEnd)
	return blockStartStrut.Resolve() + endMarginStrut.Resolve(), true
}

// isTableCellChild reports whether node is laid out by a table cell's block
// layout as its child, ConstraintSpace::IsTableCellChild: the flag is set
// in BlockLayoutAlgorithm::CreateConstraintSpaceForChild
// (block_layout_algorithm.cc:3520-3521 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :3465-3466 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which builds the space of the
// cell's in-flow block-level children alone: a float and an atomic inline
// keep the quirk.
func isTableCellChild(node *LayoutInputNode) bool {
	return node.parent != nil && node.parent.style != nil &&
		node.parent.style.GetDisplay() == css.DisplayTableCell &&
		!node.IsFloatingOrOutOfFlowPositioned() && !isInlineLevel(node)
}

// replacedChildPercentageBlockSize is the block size this block's replaced
// children resolve percentages against where it differs from the other
// children's: a table cell with a fixed block size gives its own height,
// in the measure and the final layout alike, so its replaced descendants
// keep one size across both; an anonymous block passes on its parent's.
// Mirrors Blink's CalculateReplacedChildPercentageSize (length_utils.cc:
// 1830-1867 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Its last step
// (:1864-1866), the quirks-mode pass-through of the space's replaced
// percentage size, is the other children's here: only an anonymous block
// and a line are given a replaced size of their own, and they are the
// first case. Computed once per algorithm, as Blink's
// replaced_child_percentage_size_ is.
func (bla *BlockLayoutAlgorithm) replacedChildPercentageBlockSize() (float64, bool) {
	if bla.replacedChildPercentage == nil {
		v, ok := computeReplacedChildPercentageBlockSize(bla)
		bla.replacedChildPercentage = &replacedChildPercentage{blockSize: v, ok: ok}
	}
	return bla.replacedChildPercentage.blockSize, bla.replacedChildPercentage.ok
}

// replacedChildPercentage memoizes replacedChildPercentageBlockSize.
type replacedChildPercentage struct {
	blockSize float64
	ok        bool
}

// percentageBlockSizeForChild is the block size child, an in-flow child or
// a float, resolves its percentages against: the replaced percentage size
// for a replaced child, where this block has one of its own
// (replacedChildPercentageBlockSize), else childPercentageBlockSize, the
// one of its other children (childPercResolutionBlockSize). Mirrors
// BlockLayoutAlgorithm::PercentageSizeForChild
// (core/layout/block_layout_algorithm.h:217-220 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (bla *BlockLayoutAlgorithm) percentageBlockSizeForChild(child *LayoutInputNode, childPercentageBlockSize float64) float64 {
	if child.IsReplaced() {
		if replacedBlock, ok := bla.replacedChildPercentageBlockSize(); ok {
			return replacedBlock
		}
	}
	return childPercentageBlockSize
}

func computeReplacedChildPercentageBlockSize(bla *BlockLayoutAlgorithm) (float64, bool) {
	if bla.space.IsAnonymous || (bla.node != nil && bla.node.isAnonymous) {
		return bla.space.ReplacedChildPercentageResolutionBlockSize, bla.space.HasReplacedChildPercentageResolutionBlockSize
	}
	if bla.space.TableSectionData != nil && bla.style.GetDisplay() == css.DisplayTableCell {
		wdm := bla.space.WritingDirection
		if _, isFixed := bla.style.GetLength(logicalBlockSizeProperty(wdm)); isFixed {
			// The cell's own block size, clamped by its min/max block
			// sizes (ComputeBlockSizeForFragmentInternal, length_utils.cc:
			// 1851-1858), less its border, scrollbar and padding.
			geom := ComputeFragmentGeometry(bla.style, wdm)
			if content, ok := ResolveBlockSize(bla.style, wdm, ConstraintSpace{}, geom); ok {
				size := content.Float64()
				if maxSize, hasMax := ResolveMaxBlockSize(bla.style, wdm, ConstraintSpace{}, geom); hasMax {
					size = min(size, maxSize.Float64())
				}
				size = max(size, ResolveMinBlockSize(bla.style, wdm, ConstraintSpace{}, geom).Float64())
				return max(0, size-geom.BlockScrollbarSum()), true
			}
		}
	}
	return 0, false
}

// isOverflowAutoOrScrollInBlockDirection reports whether style's overflow
// along its block axis is auto or scroll (Blink's
// OverflowBlockDirection() == kAuto || kScroll).
func isOverflowAutoOrScrollInBlockDirection(style *css.Style, wdm WritingDirectionMode) bool {
	ov := style.GetOverflowY()
	if wdm.IsVertical() {
		ov = style.GetOverflowX()
	}
	return ov == css.OverflowAuto || ov == css.OverflowScroll
}

// previouslyConsumedBlockSize is the border-box block-size earlier fragments
// of a box consumed: Blink's previously_consumed_block_size, read from a
// break-inside token only (fragmentation_utils.cc:553-555 @ a9f50e522efa).
func previouslyConsumedBlockSize(incomingBreakToken *BlockBreakToken) float64 {
	if !incomingBreakToken.IsBreakInside() {
		return 0
	}
	return incomingBreakToken.ConsumedBlockSize.Float64()
}

// previousConsumedContentBlockSize is the content block-size the earlier
// fragments of a box laid out in space consumed: the consumed block-size
// less the declared block-start border, scrollbar and padding
// (declaredBlockStart, taken before a continuation clears its block-start
// edge from the fragment geometry).
func previousConsumedContentBlockSize(space ConstraintSpace, declaredBlockStart float64) float64 {
	return max(0, previouslyConsumedBlockSize(space.BreakToken)-declaredBlockStart)
}

// Layout performs block layout and returns the result.
func (bla *BlockLayoutAlgorithm) Layout() *LayoutResult {
	wdm := bla.space.WritingDirection
	geom := CalculateInitialFragmentGeometry(bla.ctx, bla.node, bla.style, wdm, bla.space)
	// The declared content block-size is the border box minus the full
	// edges, whatever this fragment carries.
	declaredBlockBorderPadding := geom.BlockBorderPadding()
	declaredBlockStart := geom.BorderBoxPadding().BlockStart
	bla.containerBuilder = NewBoxFragmentBuilder(wdm)
	bla.containerBuilder.SetLayoutNode(bla.node)
	bla.containerBuilder.SetConstraintSpace(&bla.space)
	bla.containerBuilder.SetInitialFragmentGeometry(&geom)
	bla.containerBuilder.SetBoxType(bla.boxType)
	// Fragmentation setup: monolithic / first-for-node, cloned decorations,
	// known to fit (then a first fragment requires content before
	// breaking), the slice continuation's cleared block-start edge, and the
	// initial balancing pass's edge floors (LayoutAlgorithm constructor →
	// SetupFragmentBuilderForFragmentation, layout_algorithm.h:91-95 @
	// a9f50e522efa). Blink runs it only with block fragmentation or a break
	// inside; without them it changes nothing here but the monolithic bit,
	// which a Blink builder has by default.
	shouldCloneBlockStart := SetupFragmentBuilderForFragmentation(bla.space, bla.node, bla.space.BreakToken, bla.containerBuilder)
	bla.fragmentainerOffsetForChildren = FragmentainerOffset(bla.containerBuilder, true) + geom.BorderBoxPadding().BlockStart
	bla.containerBuilder.PropagateSpaceShortage(bla.relayoutSpaceShortage)
	// A node on the spanner path keeps its breaks in its parent's flow, so
	// content after the spanner is not laid out before it
	// (block_layout_algorithm.cc:820-827 @ a9f50e522efa).
	if bla.space.ColumnSpannerPath != nil {
		bla.containerBuilder.SetShouldForceSameFragmentationFlow()
	}

	// CSS Lists §3 / Blink BlockLayoutAlgorithm constructor (bla.cc:319-327):
	// if this is a list item with an OUTSIDE marker, seed the
	// UnpositionedListMarker on the builder. The marker is laid out and placed
	// by the carry/claim protocol — claimed against the content's first
	// baseline once the first in-flow child with a baseline is known
	// (positionOrPropagateListMarker), or top-aligned when the list item
	// produced no line boxes (positionListMarkerWithoutLineBoxes). Skipped for
	// inside markers (ListMarkerOccupiesWholeLine) — those flow through the
	// inline path as ordinary inline-level boxes.
	// A column box (an anonymous space) leaves the marker to its multicol
	// container (ShouldPlaceUnpositionedListMarker, block_layout_algorithm.h:
	// 470-483 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 seeds
	// the marker only here and never propagates it, so the readers need no
	// gate of their own.
	if markerNode := bla.node.ListMarkerBlockNodeIfListItem(); markerNode != nil &&
		!bla.space.IsAnonymous && !markerNode.ListMarkerOccupiesWholeLine() {
		incoming := bla.space.BreakToken
		if incoming == nil || incoming.HasUnpositionedListMarker {
			bla.containerBuilder.SetUnpositionedListMarker(&UnpositionedListMarker{
				MarkerNode: markerNode,
				Item:       bla.node,
			})
		}
	}
	// LOU-365: tag monolithic boxes (scroll containers, size containment,
	// orthogonal writing-mode roots) so the parent-side break machinery
	// (ShouldAvoidBreakInside, CalculateUnbreakableBlockSize floor
	// propagation during column balancing) treats the box as a unit. Blink
	// reaches the same state from the opposite default: its fragment
	// builder starts monolithic (box_fragment_builder.h:789) and
	// SetupFragmentBuilderForFragmentation clears the bit only for nodes
	// that participate in fragmentation (fragmentation_utils.cc:399-425);
	// louis14's builder defaults to false, so the node predicate tags
	// explicitly — equivalent, because the space gate in the child walk
	// (see "Propagate fragmentation context" below) guarantees a monolithic
	// node never participates in fragmentation. All Blink cites @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
	//
	// This restores the pre-Cmt-5a unconditional contain:size clause: at
	// the pinned SHA, ShouldApplySizeContainment() IS in
	// LayoutBox::IsMonolithic (layout_box.cc:3661). The break-token
	// chaining bug the Cmt-5a narrowing worked around cannot recur — the
	// space gate means a monolithic box is laid out without fragmentation
	// and produces no break token to chain.
	//
	// The writing-mode-root clause is approximated with the space's
	// orthogonal flag: BLA cannot see its parent's writing mode, only
	// whether the parent flagged this space as an orthogonal root. A
	// parallel flip (e.g. vertical-rl child of vertical-lr parent) is
	// still laid out unfragmented via the parent's gate (which compares
	// full writing modes) but its fragment goes untagged, so it
	// contributes no balancing floor.
	// A column box (anonymous space) is never monolithic, though it is
	// laid out on the multicol node (fragmentation_utils.cc:422-423).
	if !bla.space.IsAnonymous && bla.node.IsMonolithic(bla.space.IsOrthogonalWritingModeRoot) {
		bla.containerBuilder.SetIsMonolithic(true)
	}
	contentInlineSize := geom.BorderBoxSize.InlineSize - geom.InlineBorderPadding()
	if contentInlineSize < 0 {
		contentInlineSize = 0
	}

	// Block-size: use geom if definite, else auto.
	explicitBlockSize, hasExplicitBlock := explicitContentBlockSize(geom.BorderBoxSize.BlockSize, declaredBlockBorderPadding)

	// fragmentsBorderPadding is the block border/padding of all fragments
	// up to this one: cloned decorations repeat in every fragment, so the
	// box's stitched block-size includes each copy. Mirrors Blink's
	// UpdateBorderPaddingForClonedBoxDecorations (box_fragment_builder.cc:
	// 88-99 @ a9f50e522efa).
	fragmentsBorderPadding := declaredBlockBorderPadding
	if shouldCloneBlockStart {
		fragmentsBorderPadding += clonedEdgesOfPreviousFragments(bla.space.BreakToken, declaredBlockBorderPadding)
	}
	// clearBlockEndIfExcluded clears an excluded block-end edge from geom,
	// so it neither sizes nor paints the fragment.
	clearBlockEndIfExcluded := func(shouldBreakInside, hasInflowChildBreakInside bool) {
		if !ShouldIncludeBlockEndBorderPadding(bla.space.BreakToken, shouldBreakInside,
			bla.containerBuilder.IsKnownToFitInFragmentainer(), bla.containerBuilder.ShouldCloneBoxEndDecorations(),
			bla.space.IsNewFormattingContext, hasInflowChildBreakInside) {
			bla.containerBuilder.ClearBorderScrollbarPaddingBlockEnd()
		}
	}
	// consumeRemainingFragmentainerSpace stretches a breaking fragment's
	// content to the fragmentainer end (less cloned end decorations).
	// Mirrors Blink's ConsumeRemainingFragmentainerSpace
	// (block_layout_algorithm.cc:3084-3095) over
	// FragmentainerSpaceLeftForChildren (layout_algorithm.h:168-170) @
	// a9f50e522efa; the content-relative cursor is measured from
	// fragmentainerOffsetForChildren.
	consumeRemainingFragmentainerSpace := func(intrinsic float64) float64 {
		capacity := bla.fragmentainerCapacityForChildren()
		if capacity == Indefinite {
			return intrinsic
		}
		return max(intrinsic, capacity-bla.fragmentainerOffsetForChildren)
	}
	previouslyConsumed := previouslyConsumedBlockSize(bla.space.BreakToken)
	// finishFragmentation sizes this fragment from its content block-size,
	// clearing an excluded block-end edge from geom first: FinishLayout's
	// intrinsic_block_size_ (the content plus the edges this fragment carries,
	// block_layout_algorithm.cc:1163-1165, :1352-1357) and
	// FragmentsTotalBlockSize (ComputeBlockSizeForFragment over the stitched
	// intrinsic size, :1401-1407), then FinishFragmentation, or
	// FinishFragmentationForFragmentainer for a column box (:3137-3138).
	// Every size is border-box, and so is the consumed block-size it
	// returns @ a9f50e522efa. Every box in a fragmentation context, a column
	// box included, goes through it (FinishLayout → FinalizeForFragmentation,
	// :1479-1480).
	finishFragmentation := func(contentBlockSize float64, shouldBreakInside, hasInflowChildBreakInside bool) FinishFragmentationResult {
		clearBlockEndIfExcluded(shouldBreakInside, hasInflowChildBreakInside)
		edges := geom.BorderBoxPadding()
		intrinsic := edges.BlockStart + contentBlockSize + edges.BlockEnd
		if bla.boxType == BoxTypeColumn {
			// A fragmentainer stitches in no consumed block-size (:1383-1399)
			// and, its space being anonymous, ComputeBlockSizeForFragment
			// returns the intrinsic size (length_utils.cc:921-922 @
			// a9f50e522efa).
			return FinishFragmentationForFragmentainer(bla.containerBuilder, intrinsic)
		}
		var total float64
		switch {
		case hasExplicitBlock && bla.space.IsBlockSizeOverride:
			// A size imposed by the parent is this fragment's own.
			total = previouslyConsumed + geom.BorderBoxSize.BlockSize
		case hasExplicitBlock:
			total = explicitBlockSize + fragmentsBorderPadding
			if geom.hasAutomaticMinBlockSize {
				// The box's lengths resolve against the edges of all
				// fragments, whichever of them this one carries.
				stitched := geom
				stitched.Border.BlockStart += fragmentsBorderPadding - geom.BlockBorderPadding()
				stitched.BorderBoxSize.BlockSize = total
				total, _ = ComputeBlockSizeForFragment(bla.style, wdm, bla.space, stitched,
					previouslyConsumed+intrinsic-fragmentsBorderPadding)
			}
		default:
			total = previouslyConsumed + intrinsic
			if maxBlock, ok := ResolveMaxBlockSizeWithIntrinsic(bla.style, wdm, bla.space, geom, contentBlockSize); ok {
				total = min(total, maxBlock+fragmentsBorderPadding)
			}
			total = max(total, ResolveMinBlockSizeWithIntrinsic(bla.style, wdm, bla.space, geom, contentBlockSize)+fragmentsBorderPadding)
		}
		// FragmentainerSpaceLeft(builder, is_for_children=false)
		// (fragmentation_utils.cc:550-551): a box cloning its block-end
		// decorations always has room for them plus 1px of content.
		spaceLeft := Indefinite
		if !bla.space.IsInitialColumnBalancingPass {
			spaceLeft = FragmentainerSpaceLeft(bla.containerBuilder, false)
		}
		res := FinishFragmentation(FinishFragmentationInput{
			SpaceLeft:                             spaceLeft,
			FragmentainerCapacity:                 FragmentainerCapacity(bla.containerBuilder, false),
			HasBlockFragmentation:                 bla.space.HasBlockFragmentation,
			IsColumnFragmentation:                 bla.space.BlockFragmentationType == FragmentColumn,
			IsInitialColumnBalancingPass:          bla.space.IsInitialColumnBalancingPass,
			PreviousBreakToken:                    bla.space.BreakToken,
			FragmentsTotalBlockSize:               total,
			IntrinsicBlockSize:                    intrinsic,
			TrailingBorderPadding:                 edges.BlockEnd,
			BlockStartBorderPadding:               declaredBlockStart,
			PreventBreakBeforeBlockEndDecorations: bla.containerBuilder.ShouldCloneBoxEndDecorations(),
			FoundColumnSpanner:                    bla.containerBuilder.FoundColumnSpanner(),
			ShouldBreakInside:                     shouldBreakInside,
			HasInflowChildBreakInside:             hasInflowChildBreakInside,
			IsKnownToFitInFragmentainer:           bla.containerBuilder.IsKnownToFitInFragmentainer(),
			ShouldCloneBoxEndDecorations:          bla.containerBuilder.ShouldCloneBoxEndDecorations(),
			HasEarlyBreak:                         bla.containerBuilder.HasEarlyBreak(),
			HasNonVisibleBlockOverflow:            clipsBlockAxisOverflow(bla.style, bla.node.DOMNode, wdm),
		})
		if !res.IncludeBlockEnd {
			bla.containerBuilder.ClearBorderScrollbarPaddingBlockEnd()
		}
		if res.ClampAppealToLastResort {
			bla.containerBuilder.ClampBreakAppeal(BreakAppealLastResort)
		}
		return res
	}
	// setBreakingSize sizes a fragment that breaks inside by
	// finishFragmentation.
	setBreakingSize := func(contentBlockSize float64) FinishFragmentationResult {
		res := finishFragmentation(contentBlockSize, true, true)
		bla.containerBuilder.SetSize(LogicalSize{InlineSize: geom.BorderBoxSize.InlineSize, BlockSize: res.FragmentBlockSize})
		return res
	}

	// Build child constraint space.
	childAvailableInline := contentInlineSize
	childAvailableBlock := bla.childAvailableBlockSize(wdm, geom, explicitBlockSize, hasExplicitBlock)
	// The builder's child available size, against which AddChild resolves
	// the children's relative offsets. BLA's own content sizes (replaced
	// and fragmentainer cases above) stand in for CalculateChildAvailableSize's
	// border-box shrink; the anonymous-block step is shared.
	bla.containerBuilder.SetChildAvailableSize(LogicalSize{
		InlineSize: contentInlineSize,
		BlockSize:  anonymousChildAvailableBlockSize(bla.space, bla.node, childAvailableBlock),
	})

	// Blink's child_percentage_size_. Only the spaces of block-level
	// children read it, so it waits for the first of them: in a
	// quirks-mode document it may take a walk to the document.
	childPercentageBlockSize := lazyOnce(func() float64 { return childPercResolutionBlockSize(bla, childAvailableBlock) })

	// §10.3.2: Compute the available block-size for orthogonal children.
	// This accounts for the parent's height/min-height/max-height constraints
	// and walks up to the nearest ancestor scroller or ICB when needed.
	orthogonalAvailableBlock, orthogonalFallbackBlock := orthogonalChildBlockSizes(
		bla.ctx, bla.style, wdm, bla.space, geom, hasExplicitBlock, explicitBlockSize)

	// Float exclusion tracking.
	// Inherit exclusion space from parent, or start fresh for new BFCs.
	// The builder owns the exclusion space while the children are laid out
	// (Blink's container_builder_ exclusion space, fragment_builder.h:
	// 148-151 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if es := bla.space.ExclusionSpace; es != nil && !bla.space.IsNewFormattingContext {
		bla.containerBuilder.SetExclusionSpace(es)
	} else {
		bla.containerBuilder.SetExclusionSpace(&ExclusionSpace{isEstimate: es != nil && es.isEstimate})
	}
	// Track whether this element owns any floats (added during its layout).
	// Used by auto-height-clear: only clear our own floats, not inherited ones.
	hasOwnFloats := bla.space.IsNewFormattingContext

	// BFC block origin: the block offset of this element's content box
	// relative to the BFC origin. For new BFC roots this is 0; for
	// non-BFC children it is the parent's BFC offset plus our position.
	// Used to translate local block positions to BFC-relative coordinates
	// when passing the exclusion space to children. An estimate until the
	// margins collapsing through the block-start are known
	// (expectBfcBlockOffset).
	bfcBlockOrigin := 0.0
	if !bla.space.IsNewFormattingContext {
		bfcBlockOrigin = bla.space.BfcBlockOffset.Float64() + geom.Border.BlockStart + geom.Padding.BlockStart
	}

	// BFC inline origin: the inline offset of this element's content box
	// relative to the BFC origin. Used to translate float exclusion inline
	// offsets to local coordinates for line box computation.
	bfcInlineOrigin := 0.0
	bfcContainerInlineSize := contentInlineSize
	if !bla.space.IsNewFormattingContext {
		bfcInlineOrigin = bla.space.BfcInlineOffset.Float64() + geom.Border.InlineStart + geom.Padding.InlineStart
		if !bla.space.BfcContainerInlineSize.IsZero() {
			bfcContainerInlineSize = bla.space.BfcContainerInlineSize.Float64()
		}
	}

	// Lay out children in the block direction.
	// CSS 2.1 §9.2.1.1: a block container has either all block-level or
	// all inline-level children.
	bla.lineClamp.setup(bla.node)
	blockCursor := 0.0 // current block position within content box
	var prevMarginStrut MarginStrut

	// Fragmentation state: the incoming break token to resume. Which
	// children resume, and with which child break token, is the
	// BlockChildIterator's call.
	incomingBreakToken := bla.space.BreakToken
	if incomingBreakToken != nil {
		blockCursor = 0 // We start at 0 in the new fragmentainer; consumed is tracked by the token.
		// Resumed after an unforced break that no column spanner caused:
		// margins adjoining the fragmentainer start are discarded. Mirrors
		// Blink BlockLayoutAlgorithm::Layout (block_layout_algorithm.cc:
		// 859-866 @ a9f50e522efa).
		if incomingBreakToken.IsBreakInside() && !incomingBreakToken.IsForcedBreak &&
			!incomingBreakToken.IsCausedByColumnSpanner {
			prevMarginStrut.DiscardMargins = true
		}
	}

	// The outgoing break state — child break tokens, whether a child broke
	// in this box's own flow, a forced break, space shortage, appeal — lives
	// on the builder (AddBreakBeforeChild, AddBreakToken, AddResult →
	// PropagateBreakInfo), as on Blink's container_builder_. The content
	// extent where an in-flow child break stopped the walk is the
	// consumed block-size of the outgoing token.
	var (
		pendingIntrinsicAtBreak     float64
		pendingHaveIntrinsicAtBreak bool
	)

	// CSS 2.1 §8.3.1: Parent-child top margin collapsing.
	// When a block has no block-start border/padding and isn't a new BFC,
	// the first child's margin propagates upward. A resumed fragment never
	// collapses through its block-start: margins generated inside it are
	// dealt with in this fragment (Blink rule C, block_layout_algorithm.cc:
	// 879-891 @ a9f50e522efa).
	canPropagateTop := !bla.space.IsNewFormattingContext &&
		geom.Border.BlockStart == 0 && geom.Padding.BlockStart == 0 &&
		!incomingBreakToken.IsBreakInside()
	firstNonEmptyChild := true
	// Blink PreviousInflowPosition::self_collapsing_child_had_clearance: the
	// last in-flow children are self-collapsing and one of them had clearance.
	selfCollapsingChildHadClearance := false
	// Whether a child placed so far left a breakpoint before the next one,
	// giving it container separation (Blink BlockLayoutAlgorithm::
	// has_break_opportunity_before_next_child_, block_layout_algorithm.cc:
	// 311, :2767-2772 @ a9f50e522efa). Unlike firstNonEmptyChild, a child
	// resumed in a parallel flow does not set it. A container pushed by
	// monolithic overflow from an earlier fragmentainer behaves as if there
	// were a perfect breakpoint before its first child (:868-876).
	hasBreakOpportunityBeforeNextChild := incomingBreakToken.HasMonolithicOverflow()
	// propagatedTopMargin is the strut that collapses up through this
	// block's block-start, as far as it is known. The parent moves the block
	// by it.
	var propagatedTopMargin MarginStrut
	// firstAdjoiningFloat is the first float that this block takes along when
	// the margins collapsing through its block-start move it: one of its own,
	// or one that its parent holds back for the same reason.
	initialExclusionSpace := bla.containerBuilder.GetExclusionSpace()
	firstAdjoiningFloat := initialExclusionSpace.firstAdjoining()
	// isBfcBlockOffsetUnresolved: every margin so far adjoins this block's
	// block-start (Blink's !container_builder_.BfcBlockOffset()).
	isBfcBlockOffsetUnresolved := func() bool { return firstNonEmptyChild && canPropagateTop }
	// expectBfcBlockOffset puts a block whose offset is unresolved, and the
	// floats that adjoin its block-start, where they are if strut is all that
	// collapses up through its block-start. Blink passes the strut down, and
	// lays a block with floats out again when it resolves elsewhere
	// (HandleFloat, NeedsAbortOnBfcBlockOffsetChange,
	// block_layout_algorithm.cc:1732-1738, :3839-3847 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1748-1754, :3908-3916 @
	// feb46ee808abee961e9321277b70b55697d3f8ad); here the floats move
	// instead, which is inexact for one that an earlier float held down or
	// aside.
	expectBfcBlockOffset := func(strut MarginStrut) {
		if !isBfcBlockOffsetUnresolved() {
			return
		}
		delta := strut.Resolve() - propagatedTopMargin.Resolve()
		propagatedTopMargin = strut
		if initialExclusionSpace.isOffsetForced {
			return
		}
		bfcBlockOrigin += delta
		bla.containerBuilder.SetExclusionSpace(
			bla.containerBuilder.GetExclusionSpace().offsetFrom(firstAdjoiningFloat, delta))
	}
	// resolveBfcBlockOffset settles the offset at strut (Blink's
	// ResolveBfcBlockOffset).
	resolveBfcBlockOffset := func(strut MarginStrut) {
		expectBfcBlockOffset(strut)
		firstNonEmptyChild = false
	}
	// nextBorderEdge is the offset in the content box past strut, the pending
	// margins, which move the block itself while its offset is unresolved
	// (Blink's NextBorderEdge, or ExpectedBfcBlockOffset).
	nextBorderEdge := func(strut MarginStrut) float64 {
		if isBfcBlockOffsetUnresolved() {
			expectBfcBlockOffset(strut)
			return blockCursor
		}
		return blockCursor + strut.Resolve()
	}

	var firstChildBaseline float64    // Baseline of the first in-flow block child (for propagation).
	var firstChildBlockOffset float64 // Block offset of the first in-flow block child.
	hasFirstChildBaseline := false
	var lastChildBaseline float64 // Baseline of the last in-flow block child.
	// inlineBlockBaseline: this box computes an inline-block's baselines
	// (BaselineAlgorithmType::kInlineBlock).
	inlineBlockBaseline := bla.space.BaselineAlgorithm == BaselineAlgorithmTypeInlineBlock
	var lastChildBlockOffset float64 // Block offset of the last in-flow block child.
	hasLastChildBaseline := false

	// An outermost inline <svg>'s DOM children (<rect>, <g>, <text>, ...)
	// are NOT ordinary CSS content — they belong exclusively to the SVG
	// layout tree SVGRootAlgorithm builds via svg.BuildSVGRoot (see
	// svg_root_algorithm.go), painted by the separate SVG paint walk
	// (pkg/render/svg_root_painter.go). SVGRootAlgorithm.Layout() calls
	// this BlockLayoutAlgorithm ONLY for the <svg> element's own OUTER
	// replaced-box sizing (byte-identical to pre-SVG-support behavior);
	// it must not also walk <svg>'s DOM children as HTML block/inline
	// content, or an element with visible content (e.g. <text>) gets a
	// second, unwanted "shadow" CSS box painted via the ordinary
	// drawText path — invisible for shapes like <rect> (no text content)
	// but very visible once <text> support landed (LOU-345): the text
	// rendered twice, once correctly via svgTextPainter (fill=lightgreen)
	// and once as plain black CSS text via this exact fallthrough.
	// Mirrors how openFrameOwnerURL below intercepts iframe/object
	// before the generic children-layout branches — <svg> needs the same
	// kind of interception since it establishes its own foreign content
	// model, not an HTML one. Blink's LayoutSVGRoot never generates
	// LayoutObjects for descendants via the HTML block/inline layout
	// path at all (core/layout/svg/layout_svg_root.h @ blob
	// f53f8184c42dcf29c57c84f832fd84773d38b9cf) — this mirrors that by
	// simply adding no children to the fragment, leaving the outer
	// sizing computed above untouched.
	// An inline formatting context lays out through the inline path,
	// unless it holds block-in-inline items: then its runs of lines and
	// block-in-inline wrappers are in-flow children of the block walk.
	isInlineFormattingContext := hasOnlyInlineChildren(bla.node)
	hasBlockInInline := isInlineFormattingContext && containsBlockInInline(bla.node)
	// hasBlockLevelChild: the block walk met an in-flow block-level child
	// (a block-in-inline wrapper included). Without one Blink's children
	// are inline, also when there is no in-flow child at all.
	hasBlockLevelChild := false
	isInlineSVGRoot := bla.node.DOMNode != nil && bla.node.DOMNode.TagName == "svg" && IsInlineSVG(bla.node)

	// Iframe/object with a document source: the frame's document takes the
	// place of this element's DOM children, and is laid out when this
	// document's layout is finished (updateStyleAndLayoutOfChildFrames).
	if isInlineSVGRoot || bla.node.DOMNode != nil && openFrameOwnerURL(bla.ctx, bla.node.DOMNode) != nil {
		// No children added: see above.
	} else if isInlineFormattingContext && !hasBlockInInline {
		// Inline formatting context: text nodes and inline-level children.
		// Resuming after a line break, the line breaker starts at the
		// incoming token's inline break token for this block's inline
		// formatting context (its item index and text offset: a
		// single-text-item IFC advances only the text offset), Blink's
		// InlineBreakToken::Start (inline/inline_break_token.h @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		inlineStartIdx := 0
		inlineStartTextOffset := 0
		if incomingBreakToken != nil {
			if tok := inlineLineBreakToken(incomingBreakToken.ChildBreakTokens); tok != nil && tok.Node == bla.node {
				inlineStartIdx, inlineStartTextOffset = tok.Start.ItemIndex, tok.Start.TextOffset
			}
		}
		// HasSeenAllChildren on the incoming token: a previous fragment of
		// this block self-fragmented (didBreakSelf) AFTER the IFC fully placed
		// all inline content (no overflow → no inline break token). The
		// remaining fragments are pure box continuation — empty area below the
		// last line. Skip the IFC entirely so the text is not re-laid at the
		// top of every continuation column. Driver:
		// multicol-span-all-children-height-001 — block1 (CSS height:100px,
		// one line of "block1" text) self-fragments at the 50px column
		// boundary; col1 must show empty 50px box continuation, not the text
		// repeated. Mirrors Blink's `InlineBreakToken::is_finished_` on the
		// block's child path.
		prevES := bla.containerBuilder.GetExclusionSpace()
		// Floats that broke in the previous fragmentainer resume first, in
		// their parallel flows, even when all the lines were placed before.
		var inlineContext InlineChildLayoutContext
		bla.containerBuilder.SetExclusionSpace(bla.resumeInlineFloats(wdm, contentInlineSize, prevES,
			bfcBlockOrigin+blockCursor, bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize, &inlineContext))
		var inlineAscent, lastBaselineOff float64
		var hasLineBaseline bool
		// Lines past a line clamp give no baseline
		// (PropagateBaselineFromLineBox, block_layout_algorithm.cc:3764-3791 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		givesBaseline := !bla.lineClamp.isPastClampPoint()
		var inlineBreakToken *InlineBreakToken
		if incomingBreakToken != nil && incomingBreakToken.HasSeenAllChildren {
			// Skip IFC; everything was placed in a prior fragment.
		} else {
			var es *ExclusionSpace
			blockCursor, es, inlineAscent, lastBaselineOff, hasLineBaseline, inlineBreakToken = bla.layoutInlineChildren(wdm, contentInlineSize, bla.containerBuilder.GetExclusionSpace(), bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize, inlineStartIdx, inlineStartTextOffset, inlineSegment{}, &inlineContext)
			bla.containerBuilder.SetExclusionSpace(es)
			// Widows moved the break earlier than where the lines ran out
			// of space: lay out again and break there
			// (FinalizeForFragmentation → kNeedsEarlierBreak →
			// RelayoutAndBreakEarlier, block_layout_algorithm.cc:3106-3127,
			// :617-626 @ a9f50e522efa).
			if earlyBreak := bla.lineEarlyBreak(); earlyBreak != nil {
				return bla.relayoutAndBreakEarlier(earlyBreak)
			}
			// Everything fit, but depending on what comes after, the best
			// place to break may be between two of the lines
			// (block_layout_algorithm.cc:3128-3134 @ a9f50e522efa).
			if bla.earlyBreak == nil && bla.space.HasBlockFragmentation &&
				inlineBreakToken == nil && bla.firstOverflowingLine == 0 {
				bla.UpdateEarlyBreakBetweenLines()
			}
		}
		if bla.containerBuilder.GetExclusionSpace() != prevES && bla.space.IsNewFormattingContext {
			hasOwnFloats = true
		}
		// Floats that broke before or inside continue in parallel flows
		// (block_layout_algorithm.cc:2666-2672 @ a9f50e522efa): with the
		// lines when they break too, else as the only continuation.
		if inlineBreakToken == nil {
			inlineContext.propagateTo(bla.containerBuilder)
		}
		// The inline formatting context lays out all its content at once
		// (BlockChildIterator's inline mode, block_child_iterator.cc:47-70
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		bla.containerBuilder.SetHasSeenAllChildren()
		// Shared guard: capture first baseline in layout order (mirrors Blink).
		if !hasFirstChildBaseline && hasLineBaseline && givesBaseline {
			firstChildBaseline = inlineAscent
			firstChildBlockOffset = 0
			hasFirstChildBaseline = true
		}
		// Track the last line's baseline offset for inline-block alignment.
		lastChildBaseline = lastBaselineOff
		lastChildBlockOffset = 0 // Already included in lastBaselineOff.
		hasLastChildBaseline = hasLineBaseline && givesBaseline
		// A line box is content: it resolves this block's BFC block-offset.
		// An empty line does not: margins collapse through it
		// (SetIsSelfCollapsing, inline/inline_layout_algorithm.cc:1487-1492
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1500-1505 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		if hasLineBaseline {
			firstNonEmptyChild = false
		}
		// The inline content ends the margins adjoining this block's
		// start, so a discarding strut (a resumed block) does not leak out
		// as its end margin strut. Mirrors Blink ComputeInflowPosition
		// replacing the strut with the inline child's end margin strut
		// (block_layout_algorithm.cc:2983 @ a9f50e522efa).
		prevMarginStrut = MarginStrut{}

		// Inline fragmentation: if the inline layout stopped mid-content due to
		// column overflow, build a partial fragment and return early with the
		// inline break token. Mirrors the block-children fragmentation path.
		if inlineBreakToken != nil {
			// A line break breaks this block inside, as an in-flow child
			// break (Blink AddBreakBeforeChild on the inline node,
			// box_fragment_builder.cc:121-143 @ a9f50e522efa); the fragment
			// stretches to the fragmentainer end (block_layout_algorithm.cc:
			// 3281-3288).
			finish := setBreakingSize(consumeRemainingFragmentainerSpace(blockCursor))
			if finish.DisableFragmentation {
				// kDisableFragmentation (block_layout_algorithm.cc:
				// 1485-1486, :652-654 @ a9f50e522efa).
				return bla.relayoutWithoutFragmentation()
			}
			// This block's break token: its floats continuing in parallel
			// flows, then the inline break token of the next line, last as
			// in Blink (box_fragment_builder.cc:156-160, :707-711 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 keeps a
			// forced line break on the block token too: a resumed block
			// keeps its leading margins after one.
			blockBreakToken := &BlockBreakToken{
				Node:              bla.node,
				ConsumedBlockSize: layoutunit.FromFloat64Round(previouslyConsumed + blockCursor),
				SequenceNumber:    sequenceNumberAfter(incomingBreakToken),
				IsForcedBreak:     inlineBreakToken.IsForcedBreak,
			}
			for _, tok := range inlineContext.ParallelFlowBreakTokens() {
				blockBreakToken.ChildBreakTokens = append(blockBreakToken.ChildBreakTokens, tok)
			}
			blockBreakToken.ChildBreakTokens = append(blockBreakToken.ChildBreakTokens, inlineBreakToken)
			if bla.space.HasBlockFragmentation {
				blockBreakToken.ConsumedBlockSize = layoutunit.FromFloat64Round(finish.ConsumedBlockSize)
				blockBreakToken.IsAtBlockEnd = finish.IsAtBlockEnd
				blockBreakToken.MonolithicOverflow = finish.MonolithicOverflow
			}
			bla.containerBuilder.SetIntrinsicBlockSize(blockCursor)
			bla.containerBuilder.SetNode(bla.node.DOMNode)
			bla.containerBuilder.SetStyle(bla.style)
			bla.containerBuilder.SetLayoutNode(bla.node)
			bla.containerBuilder.SetBoxData(&PhysicalBoxData{
				Border:    ToPhysicalEdges(geom.Border, wdm),
				Padding:   ToPhysicalEdges(geom.Padding, wdm),
				Scrollbar: ToPhysicalEdges(geom.Scrollbar, wdm),
			})
			result := bla.containerBuilder.Build()
			result.BreakToken = blockBreakToken
			bla.containerBuilder.AdjustSpaceShortageForBreakAvoidRoot(bla.ctx, result)
			result.PropagatedOOFCandidates = bla.containerBuilder.outOfFlowCandidates
			return result
		}
	} else {
		// Block formatting context: block-level children. An inline
		// formatting context with block-in-inline items lays out its runs of
		// lines and its block-in-inline wrappers as in-flow children.
		children := bla.node.Children()
		if hasBlockInInline {
			children = bla.node.blockInInlineChildren()
		}

		// The children to lay out, resuming the incoming break token
		// (block_layout_algorithm.cc:982 @ a9f50e522efa).
		childIterator := NewBlockChildIterator(children, incomingBreakToken)

		// addBreakBeforeChild breaks before child without placing it (the
		// builder's AddBreakBeforeChild), records the content extent at the
		// break, and ConsumeRemainingFragmentainerSpace
		// (block_layout_algorithm.cc:3084-3095 @ a9f50e522efa): the breaking
		// fragment occupies the rest of the fragmentainer, on every
		// break-before (forced :3167, soft :3287, early :1088) — a no-op
		// while the column height is unknown. The caller then stops the
		// child loop.
		addBreakBeforeChild := func(child *LayoutInputNode, appeal *BreakAppeal, isForced bool) {
			bla.containerBuilder.AddBreakBeforeChild(child, appeal, isForced)
			// The content placed before the break.
			pendingIntrinsicAtBreak = blockCursor
			pendingHaveIntrinsicAtBreak = true
			blockCursor = consumeRemainingFragmentainerSpace(blockCursor)
		}

		// A float of the inline formatting context that broke in the
		// previous fragmentainer resumes first, in its parallel flow.
		if hasBlockInInline {
			var inlineContext InlineChildLayoutContext
			bla.containerBuilder.SetExclusionSpace(bla.resumeInlineFloats(wdm, contentInlineSize, bla.containerBuilder.GetExclusionSpace(),
				bfcBlockOrigin+blockCursor, bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize, &inlineContext))
			inlineContext.propagateTo(bla.containerBuilder)
		}

		// Children's logical clear resolves against this block's direction
		// (child.Style().Clear(Style()), block_layout_algorithm.cc:2336 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		cbDirection := bla.style.GetDirection()

		// Text children are not block children: the iterator skips them
		// (they are laid out by inline layout in anonymous blocks).
		for entry := childIterator.NextChild(); !entry.AtEnd(); entry = childIterator.NextChild() {
			child := entry.Node

			// A run of lines of the inline formatting context, up to the
			// next block-in-inline. The lines are in-flow content: they end
			// the margins pending before them, unless they adjoin this
			// block's block-start, where those margins stay with the block;
			// a run of empty lines alone, which gives no baseline, leaves the
			// margins collapsing through. A line break inside the run breaks
			// this block inside, as an in-flow child break (Blink
			// HandleInflow on the InlineNode, block_layout_algorithm.cc:
			// 2597-2772 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			if child.isInlineSegment {
				startIdx, startTextOffset := 0, 0
				// A run resumed after a line break inside it starts at its
				// inline break token; one broken before starts afresh.
				if tok, ok := entry.Token.(*InlineBreakToken); ok {
					startIdx, startTextOffset = tok.Start.ItemIndex, tok.Start.TextOffset
				}
				lineTop := nextBorderEdge(prevMarginStrut)
				givesBaseline := !bla.lineClamp.isPastClampPoint()
				prevES := bla.containerBuilder.GetExclusionSpace()
				var inlineContext InlineChildLayoutContext
				end, es, ascent, lastBaselineOff, hasLineBaseline, lineBreakToken := bla.layoutInlineChildren(wdm, contentInlineSize, prevES, bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize, startIdx, startTextOffset, inlineSegment{
					blockStart:                lineTop,
					hasBreakOpportunityBefore: hasBreakOpportunityBeforeNextChild,
					node:                      child,
				}, &inlineContext)
				bla.containerBuilder.SetExclusionSpace(es)
				if es != prevES && bla.space.IsNewFormattingContext {
					hasOwnFloats = true
				}
				inlineContext.propagateTo(bla.containerBuilder)
				if earlyBreak := bla.lineEarlyBreak(); earlyBreak != nil {
					return bla.relayoutAndBreakEarlier(earlyBreak)
				}
				if hasLineBaseline || lineBreakToken != nil {
					resolveBfcBlockOffset(prevMarginStrut)
					prevMarginStrut = MarginStrut{}
					// No break opportunity follows zero-height lines
					// (HasBreakOpportunityBeforeNextChild,
					// core/layout/fragmentation_utils.cc:942-949 @
					// feb46ee808abee961e9321277b70b55697d3f8ad; :885-892 @
					// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
					if end > lineTop {
						hasBreakOpportunityBeforeNextChild = true
					}
					blockCursor = end
					if !hasFirstChildBaseline && hasLineBaseline && givesBaseline {
						firstChildBaseline = ascent
						firstChildBlockOffset = lineTop
						hasFirstChildBaseline = true
					}
					if hasLineBaseline && givesBaseline {
						lastChildBaseline = lastBaselineOff
						lastChildBlockOffset = 0
						hasLastChildBaseline = true
					}
				}
				if lineBreakToken != nil {
					bla.containerBuilder.AddBreakToken(lineBreakToken, false)
					if lineBreakToken.IsForcedBreak {
						bla.containerBuilder.SetHasForcedBreak()
					}
					pendingIntrinsicAtBreak = blockCursor
					pendingHaveIntrinsicAtBreak = true
					blockCursor = consumeRemainingFragmentainerSpace(blockCursor)
					break
				}
				continue
			}

			childStyle := child.Style()

			// Collect absolutely positioned elements for deferred layout.
			childPos := childStyle.GetPosition()
			if childPos == css.PositionAbsolute || childPos == css.PositionFixed {
				// The static position is past the pending margins, where the
				// next in-flow sibling's would be (CSS 2.1 §10.6.4). They
				// move this block instead while its offset is unresolved
				// (HandleOutOfFlowPositioned, block_layout_algorithm.cc:
				// 1656-1688 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
				// :1671-1703 @ feb46ee808abee961e9321277b70b55697d3f8ad).
				//
				// The static position is fragment-local: Blink records
				// previous_inflow_position.logical_block_offset with no
				// consumed block-size (block_layout_algorithm.cc:1654-1656 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is made
				// stitched only for a fragmentainer descendant, at its
				// containing block (AdjustFragmentainerDescendant).
				staticBlockOffset := nextBorderEdge(prevMarginStrut)

				// An inline-level one sits on a zero-width line there. A
				// block-level one sits on a zero-thickness line across the
				// content box, aligned by its justify-self (auto: this box's
				// justify-items) and align-self (align-items does not apply
				// in block layout); a center or end edge moves the static
				// point to the line's middle or end
				// (BlockLayoutAlgorithm::HandleOutOfFlowPositioned,
				// block_layout_algorithm.cc:1664-1716 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1679-1731 @
				// feb46ee808abee961e9321277b70b55697d3f8ad).
				staticInlineOffset := 0.0
				inlineEdge, blockEdge := StaticEdgeStart, StaticEdgeStart
				if childStyle.IsOriginalDisplayInlineType() {
					staticInlineOffset = calculateOutOfFlowStaticInlineLevelOffset(bla.style, wdm,
						bla.containerBuilder.GetExclusionSpace(), bfcInlineOrigin, bfcBlockOrigin+staticBlockOffset, contentInlineSize)
				} else {
					childWDM := NewWritingDirectionMode(childStyle)
					inlineEdge = InlineStaticPositionEdge(childStyle, bla.style, childWDM, wdm)
					blockEdge = BlockStaticPositionEdge(childStyle, nil, childWDM, wdm)
					switch inlineEdge {
					case StaticEdgeCenter:
						staticInlineOffset = contentInlineSize / 2
					case StaticEdgeEnd:
						staticInlineOffset = contentInlineSize
					}
				}

				bla.containerBuilder.AddOutOfFlowCandidate(OutOfFlowCandidate{
					Node: child,
					StaticPosition: LogicalStaticPosition{
						Offset:     LogicalOffset{InlineOffset: staticInlineOffset, BlockOffset: staticBlockOffset},
						InlineEdge: inlineEdge,
						BlockEdge:  blockEdge,
					},
					IsFixedPosition: childPos == css.PositionFixed,
				})
				continue
			}

			// Handle floats. A float that broke before or inside continues
			// in the next fragmentainer in a parallel flow: its token is
			// carried out, and the walk goes on (Blink HandleFloat,
			// block_layout_algorithm.cc:1792-1800; AddResult →
			// PropagateBreakInfo, fragment_builder.cc:455-464 @
			// a9f50e522efa). Only BFC roots extend auto block-size to clear
			// floats (CSS 2.1 §10.6.7); hasOwnFloats is already true for
			// BFC roots (initialized from IsNewFormattingContext).
			if childStyle.IsFloating() {
				floatOrigin := nextBorderEdge(prevMarginStrut)
				bla.handleFloat(child, entry.BlockToken(), incomingBreakToken, bfcBlockOrigin+floatOrigin,
					contentInlineSize, childAvailableBlock, bla.percentageBlockSizeForChild(child, childPercentageBlockSize()),
					bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize)
				continue
			}

			hasBlockLevelChild = true

			// The child is a column spanner. Mirrors Blink's spanner branch
			// (block_layout_algorithm.cc:1013-1070 @ a9f50e522efa), detected
			// as IsColumnSpanAll → IsValidColumnSpannerInTree →
			// IsSelfValidColumnSpanner + DoesAncestryAllowColumnSpanner
			// (layout_box.cc:2956-3030).
			if bla.isColumnSpannerChild(child) {
				// The content extent at the break.
				pendingIntrinsicAtBreak = blockCursor
				pendingHaveIntrinsicAtBreak = true
				if bla.space.IsPastBreak || bla.containerBuilder.HasInsertedChildBreak() {
					// Something broke inside, in a parallel flow. Finish
					// what comes before the spanner first: break before it
					// (forced) and note the spanner without a path
					// (:1025-1040).
					bla.containerBuilder.AddBreakBeforeChild(child, nil, true)
					bla.containerBuilder.SetHasColumnSpanner(true)
					break
				}
				// Establish the spanner path, and note whether nothing in
				// this resumed fragment precedes the spanner (:1042-1055).
				bla.containerBuilder.SetColumnSpannerPath(&ColumnSpannerPath{Box: child})
				bla.containerBuilder.SetIsEmptySpannerParent(len(bla.containerBuilder.children) == 0 && incomingBreakToken.IsBreakInside())
				// Resume in front of the first following sibling that is not
				// a spanner; the break is forced, so the sibling keeps its
				// block-start margin. With no such sibling, resume after all
				// the children (:1059-1068, :1150-1161).
				for sibling := childIterator.NextChild(); !sibling.AtEnd(); sibling = childIterator.NextChild() {
					if bla.isColumnSpannerChild(sibling.Node) {
						continue
					}
					bla.containerBuilder.AddBreakBeforeChild(sibling.Node, nil, true)
					break
				}
				break
			}

			// The child this relayout determined to break before: break
			// now and finish the fragment, as a soft break with perfect
			// appeal. Mirrors Blink BlockLayoutAlgorithm::Layout
			// (block_layout_algorithm.cc:1074-1090 @ a9f50e522efa). Not
			// ported: the abort to resolve the BFC block-offset first
			// (:1078-1084); louis14 places the break at the
			// margin-collapsed cursor.
			if bla.earlyBreak != nil && IsEarlyBreakTarget(bla.earlyBreak, bla.containerBuilder, child) {
				perfect := BreakAppealPerfect
				addBreakBeforeChild(child, &perfect, false)
				break
			}

			// Determine child's writing direction.
			childWDM := NewWritingDirectionMode(childStyle)

			// Resolve child's margins in the PARENT's logical coordinates.
			// CSS 2.1 §8.3: percentage margins resolve against the containing
			// block's inline-size. The logical mapping uses the parent's WDM
			// because the parent's block layout positions children in its own
			// coordinate system. Mirrors Blink's ComputeMargins which uses
			// ConstraintSpace().GetWritingDirection() (the parent's).
			childMargins := ResolveMargins(childStyle, wdm, childAvailableInline)
			// A resumed child's margins are truncated at the break, except
			// after a forced break. Mirrors Blink ComputeChildData (block_layout_algorithm.cc:
			// 2836-2847 @ a9f50e522efa).
			if childToken := entry.BlockToken(); childToken != nil {
				AdjustMarginsForFragmentation(childToken, &childMargins)
				if childToken.IsForcedBreak {
					prevMarginStrut = MarginStrut{}
				}
				// Every container pushed past monolithic overflow records it
				// in its token; only the outermost one is offset here
				// (block_layout_algorithm.cc:2848-2855). louis14 has no
				// paginated root, so Blink's IsPaginatedRoot() term is false.
				if childToken.HasMonolithicOverflow() && !incomingBreakToken.HasMonolithicOverflow() {
					blockCursor += childToken.MonolithicOverflow
				}
			}

			// For a child that is not placed because a break comes before it.
			cursorBeforeChild, strutBeforeChild, offsetWasUnresolved := blockCursor, prevMarginStrut, isBfcBlockOffsetUnresolved()

			// collapsedWithChild is the pending strut collapsed with the
			// child's block-start margin and childStrut, the margins that
			// collapse up through its block-start, or through all of a
			// self-collapsing child (Steps 1-3 below).
			collapsedWithChild := func(childStrut MarginStrut) MarginStrut {
				strut := prevMarginStrut
				strut.Append(childMargins.BlockStart)
				strut.AppendStrut(childStrut)
				return strut
			}

			// isPushedByFloats: the child has clearance, or was dropped below
			// a float (Blink's is_pushed_by_floats).
			isPushedByFloats := false
			// hadClearance: the child is self-collapsing and has clearance,
			// also if no float pushed it.
			hadClearance := false
			// Handle clear property (CSS 2.1 §9.5.2). applyClearance puts the
			// child's border edge at the end of the floats it clears, if its
			// margins, childStrut included, leave it above there. Clearance
			// separates the margins before the child from its own, which
			// settles this block's offset. Without clearance, `clear` changes
			// nothing. Asked again once the layout tells childStrut (HandleInflow,
			// FinishInflow and ApplyClearance, block_layout_algorithm.cc:
			// 2310-2339, :2447-2465, :188-196 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2327-2356,
			// :2465-2483, :160-168 @ feb46ee808abee961e9321277b70b55697d3f8ad).
			applyClearance := func(childStrut MarginStrut, isSelfCollapsing bool) {}
			clearType := childStyle.Clear(cbDirection)
			if clearType != css.ClearNone {
				// The child may clear floats that its margins would otherwise
				// take down with this block. It has clearance then, whatever
				// its margins are (HasClearancePastAdjoiningFloats,
				// block_layout_algorithm.cc:160-167 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :132-139 @
				// feb46ee808abee961e9321277b70b55697d3f8ad).
				clearsAdjoiningFloats := isBfcBlockOffsetUnresolved() &&
					bla.containerBuilder.GetExclusionSpace().clearsAnyFrom(firstAdjoiningFloat, clearType, wdm)
				if clearsAdjoiningFloats {
					resolveBfcBlockOffset(prevMarginStrut)
					prevMarginStrut = MarginStrut{}
				}
				expectBfcBlockOffset(MarginStrut{})
				unclearedCursor, unclearedStrut, wasFirstNonEmptyChild := blockCursor, prevMarginStrut, firstNonEmptyChild
				// Where this block is without the margins collapsing through it.
				// A forced offset has them in it already (Blink's
				// BfcBlockOffset() before they resolve it,
				// block_layout_algorithm.h:200-207, as FinishInflow uses it,
				// block_layout_algorithm.cc:2443-2454 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
				marginlessOrigin := bfcBlockOrigin
				if isBfcBlockOffsetUnresolved() {
					marginlessOrigin -= initialExclusionSpace.forcedShift
				}
				bfcCursor := marginlessOrigin + blockCursor
				clearance := bla.containerBuilder.GetExclusionSpace().ClearanceOffset(clearType, layoutunit.MinValue, wdm)
				// The start of this block's border box.
				bfcBorderEdge := marginlessOrigin - geom.Border.BlockStart - geom.Padding.BlockStart
				applyClearance = func(childStrut MarginStrut, isSelfCollapsing bool) {
					blockCursor, prevMarginStrut, firstNonEmptyChild = unclearedCursor, unclearedStrut, wasFirstNonEmptyChild
					margin := collapsedWithChild(childStrut).Resolve()
					borderEdge := layoutunit.FromFloat64Round(bfcCursor + margin)
					isPushedByFloats = clearsAdjoiningFloats || borderEdge.Less(clearance)
					if isPushedByFloats {
						borderEdge = clearance
					}
					// A self-collapsing child has clearance if its margins,
					// taken from the start of this block, do not reach past
					// the floats. It can be past them already, further down;
					// its margins are separated all the same.
					hadClearance = isSelfCollapsing &&
						(isPushedByFloats || layoutunit.FromFloat64Round(bfcBorderEdge+margin).Less(clearance))
					if isPushedByFloats || hadClearance {
						resolveBfcBlockOffset(prevMarginStrut)
						prevMarginStrut = MarginStrut{}
						// The child's margins, collapsed below, take it from
						// here to its border edge.
						blockCursor = borderEdge.Float64() - bfcBlockOrigin - collapsedWithChild(childStrut).Resolve()
					}
				}
				applyClearance(MarginStrut{}, false)
			}

			// Build constraint space for this child.
			// CSS Writing Modes §4.3: a block container with a different
			// writing-mode than its parent establishes a new BFC.
			isChildNewFC := createsFormattingContext(childStyle, child) ||
				wdm.WM != childWDM.WM

			// A child's border edge within this block's content box: a child
			// adjoining this block's block-start shares this block's border
			// edge, whose fragmentainer offset already resolves the margins
			// collapsing through it; any other child sits past the collapsed
			// strut. Every box's fragmentainer offset is its resolved border
			// edge, as in Blink (FragmentainerOffsetAtBfc + bfc_block_offset,
			// block_layout_algorithm.cc:3156-3158, :3619-3633 @ a9f50e522efa).
			var childBlockOffset float64
			borderEdgeAt := func(collapsed MarginStrut) float64 {
				if isBfcBlockOffsetUnresolved() {
					return blockCursor
				}
				if isChildNewFC {
					// A new FC propagates no margins; its edge is
					// childBlockOffset, which float drops move.
					return childBlockOffset
				}
				return blockCursor + collapsed.Resolve()
			}
			// childBlockOffset is the child's border edge in this block's
			// content box past the pending strut collapsed with its own
			// margin: Blink's child_bfc_offset_estimate, which a drop below
			// floats moves to the start of the layout opportunity that fits
			// (child_bfc_offset; block_layout_algorithm.cc:1854-1861,
			// :2228-2229 @ a9f50e522efa). A drop never re-adds the margin.
			childBlockOffset = nextBorderEdge(collapsedWithChild(MarginStrut{}))
			// childBfcBlockOffset is the offset a child in this formatting
			// context is laid out at. The child adds the margins that collapse
			// up through its own block-start.
			childBfcBlockOffset := bfcBlockOrigin + childBlockOffset

			isOrthogonal := wdm.IsOrthogonalTo(childWDM)
			// CSS 2.1 §9.5: a non-FC block box flows as if floats did not
			// exist, only its line boxes shorten. A new formatting context goes
			// to a layout opportunity.
			var opportunity newFCOpportunity
			var opportunities newFCOpportunities
			useOpportunity := func(o newFCOpportunity) {
				if o.blockOffset > opportunity.blockOffset {
					if isBfcBlockOffsetUnresolved() {
						// A child pushed down no longer collapses its margin
						// with this block's: the floats before it move back,
						// and the search starts again from there without the
						// margin (HandleNewFormattingContext's second layout at
						// non_adjoining_bfc_offset_estimate,
						// block_layout_algorithm.cc:1926-1991 @
						// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1943-2008 @
						// feb46ee808abee961e9321277b70b55697d3f8ad).
						resolveBfcBlockOffset(prevMarginStrut)
						if childMargins.BlockStart != 0 {
							opportunities.exclusionSpace = bla.containerBuilder.GetExclusionSpace()
							o = opportunities.find(bfcBlockOrigin+blockCursor, 0)
						}
					}
					childBlockOffset = o.blockOffset - bfcBlockOrigin
					isPushedByFloats = true
				}
				opportunity = o
			}
			if isChildNewFC {
				opportunities = newFCOpportunities{
					exclusionSpace:    bla.containerBuilder.GetExclusionSpace(),
					bfcInlineOrigin:   bfcInlineOrigin,
					contentInlineSize: contentInlineSize,
					style:             childStyle,
					wdm:               wdm,
					margins:           childMargins,
				}
				opportunity.blockOffset = childBfcBlockOffset
				useOpportunity(opportunities.find(opportunity.blockOffset, 0))
			}
			// A replaced child resolves its own margins out of the
			// available inline-size, as Blink's every child does
			// (ResolveInlineLengthInternal's kStretch, length_utils.cc:46-65
			// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14's other
			// children take a margin-free available inline-size, their
			// inline margins ignored for `stretch` (ignoredMargins).
			childInlineForSpace := func() float64 {
				available := childAvailableInline
				if isChildNewFC {
					available = opportunities.childAvailableInlineSize(opportunity)
				}
				if child.IsReplaced() {
					return available
				}
				return max(0, available-childMargins.InlineSum())
			}
			blockForChild := childAvailableBlock
			if isOrthogonal {
				blockForChild = orthogonalAvailableBlock
			}
			// newChildSpaceBuilder is shared by the initial layout and the
			// re-layouts below floats and at the resolved border edge:
			// borderEdgeOff is the child's border edge within this block's
			// content box with every margin collapsing through its
			// block-start resolved (its fragmentainer offset), and
			// childInlineForSpace is read at call time (each layout
			// opportunity changes it). Blink lays out each layout
			// opportunity through the same
			// CreateConstraintSpaceForChild (LayoutNewFormattingContext,
			// block_layout_algorithm.cc:2158-2163 @ a9f50e522efa), so the
			// re-layout keeps the fragmentation context and the resume token.
			//
			// Fragmentation context is propagated to children — except
			// monolithic ones. A monolithic non-inline child's constraint
			// space gets no fragmentainer block-size/offset/type at all:
			// it is laid out unfragmented, and if too tall to fit it
			// either overflows the fragmentainer or is pushed whole to the
			// next one (BreakBeforeChildIfNeeded), never sliced. Mirrors
			// Blink's SetupSpaceBuilderForFragmentation early return for
			// `child.IsMonolithic() && !child.IsInline()`
			// (fragmentation_utils.cc:321-345 @ a9f50e522efa). Inline
			// children never reach this walk (they are grouped into the
			// inline path), so the !IsInline half of Blink's condition is
			// structural here. The child's full block-size still reaches
			// the column balancer: its fragment is tagged IsMonolithic
			// (Layout() entry above), so the parent-side floor propagation
			// in BreakBeforeChildIfNeeded fires.
			childIsMonolithic := child.IsMonolithic(wdm.WM != childWDM.WM)
			// An anonymous block, or a parallel child the block container
			// stretches, stretches an auto inline-size; any other child
			// (replaced, table, form control) is fit-content. Mirrors Blink's
			// CreateConstraintSpaceForChild (block_layout_algorithm.cc:
			// 3428-3449 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
			// justify-self (:3430-3443) is not ported — louis14 does not align
			// block children by justify-self.
			childInlineAutoBehavior := AutoSizeBehaviorFitContent
			if child.IsAnonymous() || (!isOrthogonal && ShouldBlockContainerChildStretchAutoInlineSize(child)) {
				childInlineAutoBehavior = AutoSizeBehaviorStretchImplicit
			}
			// The floats that wait for this block's offset wait in the child
			// too: its margins may move them, and it has clearance past them
			// (Blink's SetAdjoiningObjectTypes in CreateConstraintSpaceForChild,
			// block_layout_algorithm.cc:3623-3626 @
			// feb46ee808abee961e9321277b70b55697d3f8ad, :3568-3571 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			//
			// childOffsetIsForced, childForcedShift and childIsEstimate: see
			// ExclusionSpace. A child adjoining this block's block-start is
			// at this block's forced offset, with the margins up to its own
			// border edge no longer inside it.
			childOffsetIsForced := false
			childForcedShift := 0.0
			hasClearInFlow := !isChildNewFC && clearType != css.ClearNone
			childIsEstimate := initialExclusionSpace.isEstimate || hasClearInFlow
			exclusionSpaceForChild := func() *ExclusionSpace {
				es := bla.containerBuilder.GetExclusionSpace()
				if !isBfcBlockOffsetUnresolved() {
					return es.forChild(es.count(), childOffsetIsForced, childForcedShift, childIsEstimate)
				}
				return es.forChild(firstAdjoiningFloat, initialExclusionSpace.isOffsetForced,
					initialExclusionSpace.forcedShift-propagatedTopMargin.Resolve(), childIsEstimate)
			}
			ignoredMargins := bla.marginsIgnoredForStretch(child, geom)
			if !child.IsReplaced() {
				ignoredMargins.InlineStart, ignoredMargins.InlineEnd = true, true
			}
			newChildSpaceBuilder := func(borderEdgeOff float64) *ConstraintSpaceBuilder {
				b := NewConstraintSpaceBuilder(wdm, childWDM, isChildNewFC).
					SetOrthogonalFallbackInlineSize(
						orthogonalFallbackSize(childWDM, bla.ctx)).
					SetOrthogonalFallbackBlockSize(orthogonalFallbackBlock).
					SetAvailableSize(LogicalSize{
						InlineSize: childInlineForSpace(),
						BlockSize:  blockForChild,
					}).
					SetPercentageResolutionSize(LogicalSize{
						InlineSize: contentInlineSize,
						BlockSize:  bla.percentageBlockSizeForChild(child, childPercentageBlockSize()),
					}).
					SetPercentageResolutionInlineSize(contentInlineSize).
					SetIgnoreMarginsForStretch(ignoredMargins).
					SetExclusionSpace(exclusionSpaceForChild())
				// An anonymous block carries the replaced percentage size to
				// its inline content (CreateConstraintSpaceForChild,
				// block_layout_algorithm.cc:3458-3463 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
				if child.IsAnonymous() {
					if replacedBlock, ok := bla.replacedChildPercentageBlockSize(); ok {
						b.SetReplacedChildPercentageResolutionBlockSize(replacedBlock)
					}
				}

				b.SetInlineAutoBehavior(childInlineAutoBehavior)
				// Children compute baselines as this box does
				// (CreateConstraintSpaceForChild, block_layout_algorithm.cc:
				// 3555 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
				b.SetBaselineAlgorithmType(bla.space.BaselineAlgorithm)

				// A scrollable percentage-height child of a restricted table
				// cell is sized to its min block size while the percentage
				// cannot resolve (CreateConstraintSpaceForChild,
				// block_layout_algorithm.cc:3474-3487 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
				if bla.space.TableSectionData != nil && bla.space.IsRestrictedBlockSizeTableCell &&
					childPercentageBlockSize() == Indefinite &&
					!child.IsSemiReplaced() && child.Style() != nil &&
					propertyHasPercent(child.Style(), logicalBlockSizeProperty(childWDM)) &&
					isOverflowAutoOrScrollInBlockDirection(child.Style(), childWDM) {
					b.SetIsRestrictedBlockSizeTableCellChild()
				}

				// For non-BFC children, propagate the BFC block and inline
				// offsets so they can correctly query the exclusion space in
				// their own layout.
				if !isChildNewFC {
					b.SetBfcBlockOffset(layoutunit.FromFloat64Round(childBfcBlockOffset))
					// The child's BFC inline offset = parent's BFC inline origin +
					// child's inline position. Per CSS 2.1 §9.5, non-BFC blocks
					// position as if floats don't exist, so use margin only.
					b.SetBfcInlineOffset(layoutunit.FromFloat64Round(bfcInlineOrigin + childMargins.InlineStart))
					b.SetBfcContainerInlineSize(layoutunit.FromFloat64Round(bfcContainerInlineSize))
					// block_layout_algorithm.cc:3627-3631 @
					// feb46ee808abee961e9321277b70b55697d3f8ad.
					b.SetLineClampData(bla.lineClamp.lineClampData)
				}

				// Pass child break token if resuming this specific child.
				// Blink passes it in LayoutAlgorithmParams whether or not the
				// space fragments, so a box relaid out with fragmentation
				// forced off still resumes its children (LayoutBlockChild,
				// block_layout_algorithm.cc:109-122 @ a9f50e522efa).
				if tok := entry.BlockToken(); tok != nil {
					b.SetBreakToken(tok)
				}
				// The early break inside the child, if the relayout breaks
				// there (LayoutBlockChild → EnterEarlyBreakInChild,
				// block_layout_algorithm.cc:109-122 @ a9f50e522efa).
				b.SetEarlyBreak(EnterEarlyBreakInChild(child, bla.earlyBreak))
				if !bla.space.HasBlockFragmentation || childIsMonolithic {
					return b
				}
				bla.setupSpaceBuilderForFragmentation(b, bla.fragmentainerOffsetForChildren+borderEdgeOff)

				// Propagate the "spanner descendants blocked" flag: set it when
				// any ancestor already blocks, or when the current block itself
				// would block — so descendants at any depth see the flag.
				// Mirrors Blink's ShouldPreventColumnSpannerDescendants walk in
				// DoesAncestryAllowColumnSpanner (layout_box.cc:2987-3001).
				// The multicol itself (the column box's node) is not one of
				// those ancestors.
				if bla.space.ColumnSpannerDescendantsBlocked ||
					(!bla.containerBuilder.IsFragmentainerBoxType() && shouldPreventColumnSpannerDescendants(bla.node)) {
					b.SetColumnSpannerDescendantsBlocked(true)
				}

				// A break already inserted in this fragmentainer (in a
				// parallel flow) holds back any spanner in the child too
				// (block_layout_algorithm.cc:3643-3650 @ a9f50e522efa).
				if bla.space.BlockFragmentationType == FragmentColumn &&
					(bla.space.IsPastBreak || bla.containerBuilder.HasInsertedChildBreak()) {
					b.SetIsPastBreak(true)
				}

				// Step the spanner path down to the child when the child is
				// the next node on it (FollowColumnSpannerPath,
				// fragmentation_utils.h:560-570 @ a9f50e522efa).
				if path := bla.space.ColumnSpannerPath; path != nil && path.Box == child {
					b.SetColumnSpannerPath(path.Child)
				}

				return b
			}
			newChildSpace := func(borderEdgeOff float64) ConstraintSpace {
				space := newChildSpaceBuilder(borderEdgeOff).Build()
				// A new formatting context shares no floats, but its layout
				// may be repeated too.
				if isChildNewFC && childIsEstimate {
					space.ExclusionSpace = &ExclusionSpace{isEstimate: true}
				}
				return space
			}

			// definiteInlineSize is the child's border-box inline size in the
			// current opportunity, if known without a layout. An orthogonal
			// child's inline size is not the one that has to fit.
			definiteInlineSize := func() (float64, bool) {
				if isOrthogonal {
					return 0, false
				}
				space := newChildSpace(childBlockOffset)
				if _, ok := ResolveInlineSize(childStyle, childWDM, space, NodeFragmentGeometry(child, childStyle, childWDM)); !ok {
					return 0, false
				}
				return CalculateInitialFragmentGeometry(bla.ctx, child, childStyle, childWDM, space).BorderBoxSize.InlineSize, true
			}
			// Blink lays a new formatting context out in every opportunity it
			// tries, and its layout cache saves the repeated work. Here nested
			// ones would multiply it at each level, so opportunities too narrow
			// for a definite inline size are passed over without a layout.
			if isChildNewFC && !opportunity.isWholeWidth() {
				if inlineSize, ok := definiteInlineSize(); ok {
					for {
						next, fits := opportunities.next(opportunity, inlineSize, 0)
						if fits {
							break
						}
						useOpportunity(next)
					}
				}
			}

			borderEdgeOff := borderEdgeAt(collapsedWithChild(MarginStrut{}))
			childSpace := newChildSpace(borderEdgeOff)

			// Recursively lay out the child.
			childResult := layoutElement(bla.ctx, child, childSpace)
			// A new formatting context passes no margins up; one that a float
			// drop moved stays there.
			if hasClearInFlow {
				childMargin := childResult.PropagatedTopMargin
				wasPushedByFloats := isPushedByFloats
				applyClearance(childMargin, false)
				// The child was laid out before its clearance took that margin
				// into account. If that moved it, and a float reaches down to
				// it here or there, lay it out again: its content may fit
				// elsewhere. Blink's child finds its clearance itself, and is
				// laid out again when it does (ResolveBfcBlockOffset,
				// block_layout_algorithm.cc:3851 @
				// feb46ee808abee961e9321277b70b55697d3f8ad, :3782 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
				// If this layout may itself be repeated, that is left to the
				// last one.
				resolvedEdge := nextBorderEdge(collapsedWithChild(childMargin))
				resolved := bfcBlockOrigin + resolvedEdge - childMargin.Resolve()
				// Any further layout of the child is at its final offset.
				childIsEstimate = initialExclusionSpace.isEstimate
				needsRelayout := childResult.ExclusionSpace != nil && childResult.ExclusionSpace.needsRelayout ||
					(wasPushedByFloats || isPushedByFloats) &&
						layoutunit.FromFloat64Round(resolved) != layoutunit.FromFloat64Round(childBfcBlockOffset) &&
						min(resolved, childBfcBlockOffset)+childMargin.Resolve() <
							bla.containerBuilder.GetExclusionSpace().ClearanceOffset(css.ClearBoth, layoutunit.MinValue, wdm).Float64()
				if needsRelayout && initialExclusionSpace.isEstimate {
					bla.containerBuilder.SetExclusionSpace(bla.containerBuilder.GetExclusionSpace().withNeedsRelayout())
				} else if needsRelayout {
					childBfcBlockOffset = resolved
					borderEdgeOff = resolvedEdge
					childResult = layoutElement(bla.ctx, child, newChildSpace(borderEdgeOff))
					applyClearance(childResult.PropagatedTopMargin, false)
				}
			}

			// Margins collapsing up through the child's block-start move its
			// border edge, which is known only now: lay it out once more at
			// the resolved edge, so its breaks are decided where it is
			// placed. Mirrors Blink aborting a fragmented child whose BFC
			// block offset resolves differently from the estimate and
			// re-laying it out at ForcedBfcBlockOffset
			// (block_layout_algorithm.cc:844-849, :2539-2580 @ a9f50e522efa).
			if bla.space.HasBlockFragmentation && !childIsMonolithic {
				if resolved := borderEdgeAt(collapsedWithChild(childResult.PropagatedTopMargin)); resolved != borderEdgeOff {
					childSpace = newChildSpace(resolved)
					childResult = layoutElement(bla.ctx, child, childSpace)
				}
			}

			// A new formatting context is laid out again at each layout
			// opportunity until it fits one: its size may depend on it.
			for isChildNewFC {
				childLogical := NewLogicalFragment(wdm, childResult.Fragment)
				next, fits := opportunities.next(opportunity, childLogical.InlineSize(), childLogical.BlockSize())
				if fits {
					break
				}
				prevAvailableInline, prevBorderEdge := childInlineForSpace(), borderEdgeOff
				useOpportunity(next)
				borderEdgeOff = borderEdgeAt(collapsedWithChild(MarginStrut{}))
				// Reuse the fragment where the opportunity does not change it:
				// breaks depend on the border edge, the rest on the available
				// inline size, or only on the child's own one if that is
				// definite. A replaced child resolves its own margins too.
				if borderEdgeOff == prevBorderEdge || !bla.space.HasBlockFragmentation || childIsMonolithic {
					if childInlineForSpace() == prevAvailableInline {
						continue
					}
					if inlineSize, ok := definiteInlineSize(); ok && !child.IsReplaced() && inlineSize == childLogical.InlineSize() {
						continue
					}
				}
				childSpace = newChildSpace(borderEdgeOff)
				childResult = layoutElement(bla.ctx, child, childSpace)
			}

			// LOU-365 (CodeRabbit 3514362226): supplement the child-side
			// builder tagging for writing-mode roots the child cannot see.
			// The space gate above compares full writing modes, but the
			// child-side tag only sees IsOrthogonalWritingModeRoot, so a
			// PARALLEL flip (e.g. vertical-rl parent, vertical-lr child)
			// came back untagged — no balancing floor, no
			// ShouldAvoidBreakInside. In Blink the fragment is monolithic
			// by construction (builder default true, cleared only when
			// fragmentation is set up — box_fragment_builder.h:789 @
			// a9f50e522efa); tagging the returned fragment from the parent,
			// which knows both writing modes, is the louis14 equivalent.
			// Idempotent for children the child-side tag already covered.
			if childIsMonolithic && childResult != nil && childResult.Fragment != nil {
				childResult.Fragment.IsMonolithic = true
			}

			// A block-in-inline sits inside its inline boxes: it moves with
			// their relative offsets, paints in their paint group, and its
			// out-of-flow descendants take an inline box that contains them
			// as their containing block.
			var blockInInlineRelativeOffset LogicalOffset
			if child.IsBlockInInline() {
				blockInInlineRelativeOffset = bla.adoptBlockInInlineResult(child, childResult)
			}

			// Step 1: Append child's block-start margin to the strut.
			// Step 2: Include any propagated top margin from the child
			// (recursive parent-child collapsing).
			// Step 3: Check if margins collapse through this element.
			// CSS 2.1 §8.3.1: margins collapse through a self-collapsing
			// child, which its own algorithm reports (LayoutResult::
			// IsSelfCollapsing). It is still placed, broken before and added
			// like any in-flow child; it only passes the margin strut through
			// (Blink FinishInflow / ComputeInflowPosition,
			// block_layout_algorithm.cc:2388, :2622-2653, :2732-2736,
			// :2894-2898 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			childLogical := NewLogicalFragment(wdm, childResult.Fragment)
			childBlockSize := childLogical.BlockSize()
			isSelfCollapsing := childResult.IsSelfCollapsing
			if !isSelfCollapsing {
				prevMarginStrut = collapsedWithChild(childResult.PropagatedTopMargin)
			} else {
				// The margins collapsing through the child's content join
				// the strut now, before the child is positioned and broken
				// before: Blink passes the strut into the child and positions
				// it by the EndMarginStrut it reads back
				// (PositionSelfCollapsingChildWithParentBfc,
				// block_layout_algorithm.cc:3066-3081 @ a9f50e522efa).
				applyClearance(childResult.EndMarginStrut, true)
				prevMarginStrut = collapsedWithChild(childResult.EndMarginStrut)
				// Its floats were placed where it was estimated to be, before
				// the margins after them were known. Lay it out again where
				// it resolves: the floats may fit elsewhere there. Mirrors
				// FinishInflow's relayout of a self-collapsing child with
				// adjoining objects at PositionSelfCollapsingChildWithParentBfc
				// (block_layout_algorithm.cc:2472-2489, :2535-2552,
				// :3066-3081 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
				// with this block's own BFC block-offset unresolved the
				// floats wait for it. No Blink analog for a forced offset: a
				// cleared child is estimated at its clearance, which the
				// margins inside it can undo; Blink's child has the forced
				// offset from the start (:3492-3496).
				if (!isBfcBlockOffsetUnresolved() || initialExclusionSpace.isOffsetForced) && !child.IsBlockInInline() {
					resolvedEdge := borderEdgeAt(prevMarginStrut)
					resolved := bfcBlockOrigin + resolvedEdge
					// Unless its offset was forced, the child moved its floats
					// by its margins instead of placing them there (see
					// expectBfcBlockOffset), also if it resolves where it was
					// estimated to be.
					movedFloats := !isBfcBlockOffsetUnresolved() && childResult.EndMarginStrut.Resolve() != 0
					// Its floats all move alike if no earlier float reaches
					// down to where they were tried, which negative margins
					// can take above both offsets.
					mayFitElsewhere := bla.space.HasBlockFragmentation || childResult.EndMarginStrut.NegativeMargin != 0 ||
						min(resolved, childBfcBlockOffset) < bla.containerBuilder.GetExclusionSpace().ClearanceOffset(css.ClearBoth, layoutunit.MinValue, wdm).Float64()
					if (resolved != childBfcBlockOffset || movedFloats) && mayFitElsewhere && hasFloatingDescendant(childResult.Fragment) {
						childForcedShift = resolved - childBfcBlockOffset
						childBfcBlockOffset = resolved
						childOffsetIsForced = true
						childResult = layoutElement(bla.ctx, child, newChildSpace(resolvedEdge))
						childLogical = NewLogicalFragment(wdm, childResult.Fragment)
						childBlockSize = childLogical.BlockSize()
					}
				}
			}

			// Whether to break before the child, asked for every in-flow
			// child after its layout (Blink HandleInflow /
			// HandleNewFormattingContext → BreakBeforeChildIfNeeded,
			// block_layout_algorithm.cc:2599-2660, :1993-2006 @
			// a9f50e522efa); a resumed child moves past.
			if bla.space.HasBlockFragmentation {

				// A child with clearance, or dropped below a float, is
				// separated from the container even when it is the first
				// child (Blink: IsPushedByFloats() in has_container_separation,
				// block_layout_algorithm.cc:1994-1997 and :2622-2625 @
				// a9f50e522efa).
				hasContainerSeparation := hasBreakOpportunityBeforeNextChild || isPushedByFloats
				// Steps 1-2 have collapsed the child's margins into the strut.
				fragOff := bla.fragmentainerOffsetForChildren + borderEdgeAt(prevMarginStrut)
				// The floats before the child decide whether its clearance
				// goes past the fragmentainer: the builder takes the child's
				// exclusion space only past this check.
				status, isForced := BreakBeforeChildIfNeeded(
					bla.space, child, childResult,
					fragOff, bla.fragmentainerCapacityForChildren(),
					hasContainerSeparation, bla.containerBuilder)

				if status == BreakStatusNeedsEarlierBreak {
					// A more appealing breakpoint was passed: report the
					// space shortage from where we would break here
					// (AttemptSoftBreak, fragmentation_utils.cc:1334-1340
					// @ a9f50e522efa), then lay out again and break there
					// (HandleInflow → kNeedsEarlierBreak → Abort →
					// HandleNonsuccessfulLayoutResult →
					// RelayoutAndBreakEarlier, block_layout_algorithm.cc:
					// 2004-2006, :1102-1105, :617-626).
					if bla.space.HasKnownFragmentainerBlockSize() {
						PropagateSpaceShortage(bla.space, childResult, fragOff, bla.fragmentainerCapacityForChildren(), bla.containerBuilder)
					}
					if bla.earlyBreak == nil {
						return bla.relayoutAndBreakEarlier(bla.containerBuilder.GetEarlyBreak())
					}
					// A relayout breaks at its target before running out of
					// space, so it never gets here (Blink DCHECKs
					// !early_break_, layout_algorithm.h:276); should it, break
					// before this child rather than relayout again.
					status = BreakStatusBrokeBefore
				}

				if status == BreakStatusBrokeBefore {
					// Break before this child without placing it, and finish
					// this fragment through the single post-loop exit, as
					// Blink's HandleInflow returns kSuccess on kBrokeBefore
					// (block_layout_algorithm.cc:2646-2659 @ a9f50e522efa) and
					// the child loop then stops (:1108-1115).
					// BreakBeforeChild → AddBreakBeforeChild: this block
					// breaks inside, so in slice mode it carries no block-end
					// edge, and FinishFragmentation decides its size, consumed
					// block-size and whether it is at its block end, the
					// pushed child then continuing in a parallel flow
					// (fragmentation_utils.cc:717-777).
					// A soft break before the child reports its space
					// shortage so the multicol balancing loop can stretch
					// (Blink BreakBeforeChild → PropagateSpaceShortage,
					// fragmentation_utils.cc:944-977 @ a9f50e522efa); a
					// forced break drops it.
					if !isForced && childResult != nil && childResult.Fragment != nil &&
						bla.space.FragmentainerBlockSize != Indefinite {
						bla.containerBuilder.PropagateSpaceShortage(CalculateSpaceShortage(bla.space, childResult, fragOff, bla.fragmentainerCapacityForChildren()))
					}
					// A child that is not placed leaves the position and the
					// pending margins as they were, its clearance undone (Blink's
					// previous_inflow_position, only updated past the break,
					// block_layout_algorithm.cc:2740 @
					// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
					blockCursor = cursorBeforeChild
					switch {
					case isBfcBlockOffsetUnresolved():
						// The child's margins place this block, below.
					case offsetWasUnresolved:
						// Used up: the child's position settled this block's
						// offset (ResolveBfcBlockOffset,
						// block_layout_algorithm.cc:3831-3832 @
						// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
						prevMarginStrut = MarginStrut{}
					case bla.space.HasKnownFragmentainerBlockSize():
						// The rest of the fragmentainer is taken up: only a
						// block that ends before its content has a next sibling
						// here, and no margin of the content reaches that
						// (FinishLayout, block_layout_algorithm.cc:1422-1438 @
						// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
						prevMarginStrut = MarginStrut{}
					default:
						prevMarginStrut = strutBeforeChild
					}
					// Records the restored position, then moves it to the end of
					// the fragmentainer. The appeal was set by
					// BreakBeforeChildIfNeeded.
					addBreakBeforeChild(child, nil, isForced)
					break
				}
			}

			// It is now safe to take over the child's exclusion space (Blink
			// HandleInflow, block_layout_algorithm.cc:2675-2677 @
			// a9f50e522efa); floats do not escape a new formatting context.
			// They move with the child to where the margins that collapsed up
			// through it, unknown at childBfcBlockOffset, put it. Its own
			// propagated margin is in the space it returns already.
			// This block's floats stay where it has them: the child knows them
			// only where they were when it was laid out.
			if isChildNewFC {
				if childResult.ExclusionSpace != nil && childResult.ExclusionSpace.needsRelayout {
					bla.containerBuilder.SetExclusionSpace(bla.containerBuilder.GetExclusionSpace().withNeedsRelayout())
				}
			} else if childResult.ExclusionSpace != nil {
				resolved := bfcBlockOrigin + borderEdgeAt(prevMarginStrut) - childResult.PropagatedTopMargin.Resolve()
				bla.containerBuilder.SetExclusionSpace(bla.containerBuilder.GetExclusionSpace().takeOverAdded(
					childResult.ExclusionSpace, resolved-childBfcBlockOffset))
			}

			// Step 4: Position child in the inline direction.
			// CSS 2.1 §9.5: a new formatting context sits in its layout
			// opportunity. Any other block sits at its margins as if floats
			// did not exist; its line boxes shorten around them instead.
			// CSS 2.1 §10.3.3: `auto` margins take the free space.
			var childInlineOffset float64
			if childInlineSize := childLogical.InlineSize(); isChildNewFC {
				childInlineOffset = opportunities.inlineOffset(opportunity, childInlineSize)
			} else {
				childInlineOffset = resolveInlineAutoMargins(childStyle, wdm, childAvailableInline, childInlineSize, childMargins).InlineStart
			}

			// The child's relative offset, plus its inline boxes' for a
			// block-in-inline.
			relativeOffset := bla.containerBuilder.relativeOffsetFor(childResult.Fragment).Add(blockInInlineRelativeOffset)

			// Step 5: Handle parent-child top margin collapsing.
			// CSS 2.1 §8.3.1: parent-child collapsing requires that the
			// child has no clearance and was not dropped below a float.
			// Step 6: Normal margin resolution: the child's border edge
			// (Blink LogicalFromBfcOffsets of child_bfc_offset,
			// block_layout_algorithm.cc:2016-2018 @ a9f50e522efa). A child
			// adjoining this block's block-start (whose BFC block-offset
			// Blink has not resolved yet) sits at 0 (CalculateLogicalOffset,
			// :571-592) and propagates the strut upward (the margin moves
			// outside the parent). A self-collapsing child sits where the
			// margins collapsed up to it resolve
			// (PositionSelfCollapsingChildWithParentBfc, :3066-3081),
			// propagates nothing and leaves the cursor where it was
			// (ComputeInflowPosition, :2894-2898).
			actualChildBlockOff := borderEdgeAt(prevMarginStrut)
			if !isSelfCollapsing {
				resolveBfcBlockOffset(prevMarginStrut)
			}
			childOffset := LogicalOffset{
				InlineOffset: childInlineOffset,
				BlockOffset:  actualChildBlockOff,
			}
			// Add the child and take over its break token, break info
			// (block-end for fragmentation, a break inside it, forced break,
			// shortage, appeal, a column spanner inside it) and break
			// values (Blink BoxFragmentBuilder::AddResult,
			// box_fragment_builder.cc:180-233 @ a9f50e522efa).
			bla.containerBuilder.AddResult(child, childResult, childOffset, relativeOffset)
			if !isSelfCollapsing {
				blockCursor = actualChildBlockOff + childBlockSize
			}

			// Inherit propagated OOF candidates from child.
			// Non-positioned children propagate their abspos descendants
			// upward for resolution by the containing block (this element
			// or a higher ancestor). Phase 25 Cmt-3: also fire when the
			// child carries FragmentedOofData (an OOF whose CB was promoted
			// inside it, deferred for outer-fragmentation-root drain).
			if len(childResult.PropagatedOOFCandidates) > 0 ||
				(childResult.Fragment != nil && childResult.Fragment.FragmentedOofData != nil) {
				bla.containerBuilder.PropagateOOFPositionedInfo(childResult, childStyle,
					LogicalOffset{InlineOffset: childInlineOffset, BlockOffset: actualChildBlockOff}, relativeOffset)
			}

			selfCollapsingChildHadClearance = isSelfCollapsing &&
				(hadClearance || selfCollapsingChildHadClearance)
			// A block-in-inline line counts toward orphans and widows, as a
			// line box (FragmentBuilder::PropagateFromFragment,
			// fragment_builder.cc:487-492 @ a9f50e522efa).
			if child.IsBlockInInline() && bla.space.HasBlockFragmentation {
				bla.containerBuilder.SetLineCount(bla.containerBuilder.LineCount() + 1)
			}
			// A child resumed in a parallel flow leaves no breakpoint before
			// the next sibling, so a forced break-before on that sibling does
			// not fire again (Blink HandleInflow, block_layout_algorithm.cc:
			// 2767-2772 @ a9f50e522efa).
			if bla.space.HasBlockFragmentation && !hasBreakOpportunityBeforeNextChild {
				hasBreakOpportunityBeforeNextChild = HasBreakOpportunityBeforeNextChild(wdm, childResult.Fragment, entry.BlockToken())
			}

			// CSS Inline §4.2: propagate the first in-flow block child's
			// first baseline as this container's first baseline.
			// CSS Align §9.1: orthogonal children don't contribute baselines
			// in the parent's writing mode, so skip them.
			// Shared guard: capture first baseline in layout order (mirrors Blink).
			// Nor does a child past a line clamp (PropagateBaselineFromBlockChild,
			// block_layout_algorithm.cc:3807-3847 @
			// feb46ee808abee961e9321277b70b55697d3f8ad).
			givesBaseline := !isOrthogonal && !bla.lineClamp.isPastClampPoint()
			if givesBaseline && !hasFirstChildBaseline && childResult.HasBaseline {
				firstChildBaseline = childResult.Baseline
				firstChildBlockOffset = actualChildBlockOff
				hasFirstChildBaseline = true
			}

			// CSS Lists §3 / Blink PositionOrPropagateListMarker: claim a
			// pending OUTSIDE marker against this block child's first baseline.
			// The marker is added as a content-relative child of the list-item
			// builder; if the marker's ascent is taller than the content's,
			// the content child is pushed down by contentPush instead (the
			// child fragment is re-offset inside positionOrPropagateListMarker).
			if !isOrthogonal {
				if contentPush := bla.positionOrPropagateListMarker(
					childResult.Fragment, childResult, actualChildBlockOff,
				); contentPush > 0 {
					blockCursor += contentPush
					if hasFirstChildBaseline && firstChildBlockOffset == actualChildBlockOff {
						firstChildBlockOffset += contentPush
					}
					if hasLastChildBaseline && lastChildBlockOffset == actualChildBlockOff {
						lastChildBlockOffset += contentPush
					}
					actualChildBlockOff += contentPush
				}
			}

			// The last in-flow block child's baseline becomes this box's
			// last baseline. Mirrors PropagateBaselineFromBlockChild
			// (block_layout_algorithm.cc:3738-3778 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
			// - A table gives an inline-block no baseline.
			// - When computing an inline-block's baseline, a child gives its
			//   last baseline only if its fragment uses its last baseline
			//   for an inline baseline (the blocks laid out in the
			//   inline-block do; a flex or grid container does not), its
			//   first otherwise.
			// - Such a child that is a block-axis scroll container gives its
			//   block-end margin edge (ForceInlineBaselineSynthesis).
			// CSS Align §9.1: orthogonal children don't contribute baselines.
			skipTable := child.IsTable() && inlineBlockBaseline
			if givesBaseline && !skipTable {
				childLastBL, hasChildLastBL := childResult.Baseline, childResult.HasBaseline
				if !inlineBlockBaseline || childResult.UseLastBaselineForInlineBaseline {
					childLastBL, hasChildLastBL = childResult.LastBaseline, childResult.HasLastBaseline
					// A flex or grid container that exported no last
					// baseline gives its first.
					if !hasChildLastBL && childStyle != nil {
						d := childStyle.GetDisplay()
						if d == css.DisplayFlex || d == css.DisplayGrid ||
							d == css.DisplayInlineFlex || d == css.DisplayInlineGrid {
							childLastBL, hasChildLastBL = childResult.Baseline, childResult.HasBaseline
						}
					}
				}
				if inlineBlockBaseline && childResult.UseLastBaselineForInlineBaseline &&
					childWDM.WM == wdm.WM && forceInlineBaselineSynthesis(childStyle, child.DOMNode) {
					childLastBL, hasChildLastBL = childBlockSize+childMargins.BlockEnd, true
				}
				if hasChildLastBL {
					lastChildBaseline = childLastBL
					lastChildBlockOffset = actualChildBlockOff
					hasLastChildBaseline = true
				}
			}

			// Reset margin strut to the child's block-end margin; a
			// self-collapsing child passes the strut through
			// (ComputeInflowPosition, block_layout_algorithm.cc:2894-2898 @
			// a9f50e522efa).
			if !isSelfCollapsing {
				prevMarginStrut = childResult.EndMarginStrut
			}
			prevMarginStrut.Append(childMargins.BlockEnd)

			// A child that broke inside before its block end applies no
			// trailing margin (ComputeInflowPosition,
			// block_layout_algorithm.cc:3014-3031 @ a9f50e522efa).
			if token := childResult.BreakToken; bla.space.HasBlockFragmentation &&
				token.IsBreakInside() && !token.IsAtBlockEnd {
				prevMarginStrut = MarginStrut{}
			}
			bla.lineClamp.updateAfterBlock(childResult, isChildNewFC, child.IsBlockInInline(), blockCursor)
			// A break in this box's own flow (AddResult → PropagateBreakInfo
			// decided) finishes the fragment: no more siblings are laid out
			// (block_layout_algorithm.cc:1108-1115 @ a9f50e522efa). A child
			// that broke only in a parallel flow leaves the walk going; a
			// child that did not break is never stopped here — whether it or
			// the next sibling fits was BreakBeforeChildIfNeeded's call.
			if bla.space.HasBlockFragmentation && bla.containerBuilder.HasInflowChildBreakInside() {
				pendingIntrinsicAtBreak = blockCursor
				pendingHaveIntrinsicAtBreak = true
				break
			}
		}

		// Past the child the walk stopped at (or at its end), no child is
		// left to start: all children are seen, even if parallel flows still
		// need more fragmentainers (block_layout_algorithm.cc:1150-1161 @
		// a9f50e522efa).
		if childIterator.NextChild().AtEnd() {
			bla.containerBuilder.SetHasSeenAllChildren()
		}
	}

	// A list item whose children are inline holds its marker in a line box,
	// also when nothing else is on the line: the marker is an inline item
	// that forces the last line to be non-empty (LineBreaker::BreakLine,
	// inline/line_breaker.cc:1153-1155 @
	// feb46ee808abee961e9321277b70b55697d3f8ad, :1138-1140 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 has no such line:
	// it places the marker without line boxes, here, as the content the
	// line is: it resolves this block's BFC block-offset and ends the
	// margins before it, as the lines of the inline path do, and size
	// containment and the end margin strut rule below see its block size, and
	// it counts for a line-clamp.
	// Not where in-flow content broke inside, as at the later call: a line
	// that holds a block-in-inline can break before this block has a
	// block-level child (FinishLayout, block_layout_algorithm.cc:1461-1471
	// @ feb46ee808abee961e9321277b70b55697d3f8ad, :1440-1450 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if !hasBlockLevelChild && !bla.containerBuilder.HasInflowChildBreakInside() && bla.positionListMarkerWithoutLineBoxes(&blockCursor) {
		resolveBfcBlockOffset(prevMarginStrut)
		prevMarginStrut = MarginStrut{}
		bla.lineClamp.updateAfterLine(blockCursor)
	}

	// The copy that measures a text-fit leaves this to the block it is a copy of.
	// Blink's hands its request for the relayout over to it (LayoutInlineChild,
	// block_layout_algorithm.cc:699-725 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	if bla.space.IsNewFormattingContext && !bla.isMeasuringTextFit && bla.lineClamp.shouldRelayoutWithNoForcedTruncate() {
		return bla.relayoutIgnoringLineClamp()
	}

	// CSS 2.1 §8.3.1: The bottom margin of an in-flow block box with a
	// 'height' of 'auto' collapses with its last child's bottom margin if
	// the box has no bottom border and no bottom padding. When block-size
	// is explicit (not auto), OR there is border/padding at block-end,
	// the trailing margin does NOT propagate out as EndMarginStrut.
	// trapsEndMargin is whether something other than the block-size keeps
	// the margin inside the box.
	trapsEndMargin := bla.space.IsNewFormattingContext || selfCollapsingChildHadClearance ||
		geom.Border.BlockEnd != 0 || geom.Padding.BlockEnd != 0
	canPropagateBottom := !hasExplicitBlock && !trapsEndMargin
	// contentSizesBox is whether the content block-size reaches the box's:
	// always when that is auto, and as its automatic minimum when it comes
	// from the aspect-ratio. Under any other explicit block-size blockCursor
	// lacks the trapped end margin and the floats, which Blink's
	// intrinsic_block_size_ always takes in (FinishLayout,
	// block_layout_algorithm.cc:1287-1357 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	contentSizesBox := !hasExplicitBlock || geom.hasAutomaticMinBlockSize

	// Gate A: a fragment that breaks inside adds no trailing margin.
	// A fragment interrupted by a spanner keeps its trailing margins and
	// float clearance, as any finished fragment does (Blink's FinishLayout
	// adds the end margin strut whether or not the box breaks,
	// block_layout_algorithm.cc:1298-1349 @ a9f50e522efa). So does any fragment
	// in the first balancing pass, where the margin counts toward the column
	// block-size to be found.
	breaksBeforeEnd := bla.space.HasKnownFragmentainerBlockSize() && bla.containerBuilder.HasInflowChildBreakInside() && !bla.containerBuilder.FoundColumnSpanner()
	if bla.lineClamp.isClamped {
		// The content of a block whose lines are clamped ends where the clamp
		// is, with no margins or floats (block_layout_algorithm.cc:1278-1287 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		blockCursor = bla.lineClamp.clampedOffset
		prevMarginStrut = MarginStrut{}
	} else if !breaksBeforeEnd && !isBfcBlockOffsetUnresolved() {
		// While this block's offset is unresolved the strut may still move the
		// block: whether it does depends on the block-size, below.
		//
		// The margin does not extend the box past the fragmentainer
		// (block_layout_algorithm.cc:1328-1346 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		endMargin := prevMarginStrut.Resolve()
		if bla.space.HasKnownFragmentainerBlockSize() {
			endMargin = AdjustedMarginAfterFinalChildFragment(bla.containerBuilder,
				bla.containerBuilder.BorderScrollbarPadding().BlockStart+blockCursor, endMargin)
		}
		// The strut is reset even when it resolves to nothing: a
		// discarding strut (DiscardMargins) must not leak out as the end
		// margin strut, or it would discard the next sibling's margin.
		if !canPropagateBottom {
			// A trapped margin extends the content height (CSS 2.1 §10.6.3,
			// §10.6.7).
			if bla.space.IsNewFormattingContext || trapsEndMargin && contentSizesBox {
				blockCursor += endMargin
			}
			prevMarginStrut = MarginStrut{} // consumed
		}
	}

	// Gate B (option-b step 6.4.a, plan §3.3.3): float-clearance
	// extension of the content block-size is suppressed on the broken path.
	// Same rationale as Gate A. Currently dormant.
	// CSS 2.1 §10.6.7: For elements that own floats (BFC roots or elements
	// that contain their own floats), the content block-size extends to clear them.
	// Elements that only inherit floats from a parent BFC do not extend.
	// clearedBlock (the content block offset past those floats) is also
	// computed when the content does not size the box: the table-cell vertical-align
	// below measures content extent including floats, as Blink's
	// intrinsic_block_size_ does for every new formatting context
	// (block_layout_algorithm.cc:1255-1261 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520).
	// A box that clamps its lines does not extend past its floats, also when it
	// is laid out without the clamp (:1296-1303 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	clearedBlock := blockCursor
	if !breaksBeforeEnd && hasOwnFloats && !bla.lineClamp.isLineClampContext() {
		bfcCursor := bfcBlockOrigin + blockCursor
		clearedBlockBfc := bla.containerBuilder.GetExclusionSpace().ClearanceOffset(css.ClearBoth, layoutunit.FromFloat64Round(bfcCursor), wdm).Float64()
		clearedBlock = max(blockCursor, clearedBlockBfc-bfcBlockOrigin)
		if contentSizesBox {
			blockCursor = clearedBlock
		}
	}
	// An empty button is as high as a line and has that line's baseline
	// (block_layout_algorithm.cc:1212-1230 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	if !breaksBeforeEnd && hasLineEvenIfEmpty(bla.node, bla.style) {
		blockCursor = max(blockCursor, emptyLineBlockSize(bla.style, incomingBreakToken))
		firstChildBaseline = baselineForEmptyLine(bla.style, wdm, bla.ctx.FontConfig, geom.Border.BlockStart+geom.Padding.BlockStart)
		lastChildBaseline = firstChildBaseline
		firstChildBlockOffset, lastChildBlockOffset = 0, 0
		hasFirstChildBaseline, hasLastChildBaseline = true, true
	}
	// Compute final block-size.
	intrinsicBlockSize := blockCursor
	// CSS Contain 1 §4.2: size containment — collapse intrinsic block-size to 0
	// when no explicit block-size is set (see contain_utils.go).
	// The content block-size before containment clamps it: what
	// AlignBlockContent aligns (Blink's unconstrained_intrinsic_block_size,
	// block_layout_algorithm.cc:1504 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	unconstrainedIntrinsicBlockSize := intrinsicBlockSize
	if size, ok := intrinsicBlockSizeIgnoringChildren(bla.node, wdm); ok {
		intrinsicBlockSize = size
	} else {
		intrinsicBlockSize = sizeContainedIntrinsicBlockSize(bla.style, hasExplicitBlock, intrinsicBlockSize)
	}
	// In a quirks-mode document the html and body boxes fill the viewport
	// (ClampIntrinsicBlockSize in FinishLayout, block_layout_algorithm.cc:
	// 1376-1380 @ feb46ee808abee961e9321277b70b55697d3f8ad, :1377-1381 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); size containment comes
	// first there.
	if !bla.style.ShouldApplySizeContainment() {
		marginBlockSum, hasMarginBlockSum := bla.calculateQuirkyBodyMarginBlockSum(
			wdm, prevMarginStrut, propagatedTopMargin, isBfcBlockOffsetUnresolved())
		intrinsicBlockSize = clampIntrinsicBlockSizeToFillViewport(
			bla.space, bla.node, bla.style, wdm, geom, intrinsicBlockSize, marginBlockSum, hasMarginBlockSum)
	}

	// CSS Lists §3 / Blink PositionListMarkerWithoutLineBoxes: if a list item
	// with a block-level child had no child with a baseline (one without
	// such a child placed its marker above, as its line), its still-pending
	// OUTSIDE marker is top-aligned at block offset 0 and contributes its
	// block-size to the list item's intrinsic block size. This MUST run before
	// builder.SetIntrinsicBlockSize / SetSize so the bump propagates (Blink
	// runs it from FinishLayout, before the builder is finalized).
	// Not when a child broke inside: the marker goes with the content of a
	// later fragment (block_layout_algorithm.cc:1440-1448 @ a9f50e522efa).
	// Blink places it after the end margin strut rule below
	// (BlockLayoutAlgorithm::FinishLayout, block_layout_algorithm.cc:
	// 1461-1471 @ feb46ee808abee961e9321277b70b55697d3f8ad, :1440-1450 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which reads the content
	// size without the marker: intrinsicBlockSizeBeforeMarker.
	intrinsicBlockSizeBeforeMarker := intrinsicBlockSize
	placedListMarker := !bla.containerBuilder.HasInflowChildBreakInside() &&
		bla.positionListMarkerWithoutLineBoxes(&intrinsicBlockSize)

	// A fragment that breaks — a child broke inside, or a child continues
	// in a parallel flow past this box's end — carries no block-end edge in
	// slice mode; nor does a fragment past the box's block end. Read after
	// canPropagateBottom, which needs the box's own edge. Mirrors Blink's
	// FinishFragmentation sides (block_layout_algorithm.cc:1351-1357;
	// fragmentation_utils.cc:527-545, :773-779 @ a9f50e522efa).
	shouldBreakInside := bla.containerBuilder.ShouldBreakInside()
	var finish FinishFragmentationResult
	// finalBlockSize is the content box's block size; fragmentBlockSize the
	// border box's, which is finalBlockSize plus border, scrollbar and
	// padding unless a branch below sets it.
	var finalBlockSize, fragmentBlockSize float64
	hasFragmentBlockSize := false
	if InvolvedInBlockFragmentation(bla.space) {
		// In a fragmentation context, or resuming after a break inside
		// (InvolvedInBlockFragmentation, block_layout_algorithm.cc:1479 @
		// a9f50e522efa), the stitched block-size (declared, or earlier
		// fragments plus this content, clamped by min/max) is
		// distributed by FinishFragmentation, which breaks the box itself
		// when the rest does not fit (fragmentation_utils.cc:547-822); a
		// column box takes its fragmentainer's block-size
		// (FinishFragmentationForFragmentainer, :823-866).
		// A new formatting context is broken by a float of its own that
		// broke before or inside, too (fragmentation_utils.cc:689-691 @
		// a9f50e522efa).
		wasBrokenByChild := bla.containerBuilder.HasInflowChildBreakInside() ||
			(bla.space.IsNewFormattingContext && bla.containerBuilder.GetExclusionSpace().HasFragmentainerBreak())
		finish = finishFragmentation(intrinsicBlockSize, shouldBreakInside, wasBrokenByChild)
		// The only breakpoint left is in the block-end edge, and a better
		// one was found earlier: lay out again and break there
		// (FinalizeForFragmentation → kNeedsEarlierBreak,
		// block_layout_algorithm.cc:1479-1484, :617-626 @ a9f50e522efa).
		// FinishFragmentation reported this box's space shortage to the
		// builder first (fragmentation_utils.cc:798-800), so the relayout
		// repeats it.
		if finish.NeedsEarlierBreak && bla.earlyBreak == nil {
			bla.containerBuilder.PropagateSpaceShortage(finish.SpaceShortage)
			return bla.relayoutAndBreakEarlier(bla.containerBuilder.GetEarlyBreak())
		}
		// A block-axis clipping box reached its end with content still
		// breaking inside: lay out again without fragmentation
		// (FinalizeForFragmentation → kDisableFragmentation →
		// RelayoutWithoutFragmentation, block_layout_algorithm.cc:1485-1486,
		// :652-654 @ a9f50e522efa).
		if finish.DisableFragmentation {
			return bla.relayoutWithoutFragmentation()
		}
		finalBlockSize = max(0, finish.FragmentBlockSize-geom.BlockBorderPadding())
	} else if bla.node.IsReplaced() {
		// A replaced box's block-size is the one ComputeReplacedSize
		// resolved, min/max constraints included: Blink lays it out at its
		// initial fragment geometry (ComputeReplacedSizeInternal,
		// length_utils.cc:1012-1229 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
		// so its content never resolves a min/max-content keyword again. The
		// border box is floored at border and padding, not at the scrollbar
		// too: a textarea shorter than its scrollbar keeps its height.
		finalBlockSize = explicitBlockSize
		fragmentBlockSize, hasFragmentBlockSize = max(geom.BorderBoxSize.BlockSize, geom.borderPadding().BlockBorderPadding()), true
		clearBlockEndIfExcluded(shouldBreakInside, bla.containerBuilder.HasInflowChildBreakInside())
	} else if bla.space.IsFixedBlockSize && (bla.space.IsFixedBlockSizeIndefinite || bla.space.IsBlockSizeOverride) {
		// A fixed block size that overrides the box's own (a table cell in
		// its final layout) ends at the available size, unclamped by the
		// box's min/max block sizes, even when its initial block size was
		// indefinite: ComputeInitialBlockSizeForFragment returned the
		// intrinsic size, ComputeBlockSizeForFragment returns the available
		// size (length_utils.cc:906-916, :929-940 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		finalBlockSize = max(0, bla.space.AvailableSize.BlockSize.Float64()-geom.BlockBorderPadding())
		clearBlockEndIfExcluded(shouldBreakInside, bla.containerBuilder.HasInflowChildBreakInside())
	} else if bla.space.IsRestrictedBlockSizeTableCellChild {
		// A scrollable percentage-height child of a restricted table cell
		// is its initial min block size (ComputeBlockSizeForFragment-
		// Internal, length_utils.cc:813-821 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		finalBlockSize = ResolveMinBlockSize(bla.style, wdm, bla.space, geom).Float64()
		clearBlockEndIfExcluded(shouldBreakInside, bla.containerBuilder.HasInflowChildBreakInside())
	} else if bla.space.TableSectionData != nil && !bla.space.IsFixedBlockSize {
		// A table cell measured without a fixed block size ends at its
		// intrinsic block size: its height, min-height and max-height do
		// not size it. The row reads the cell's fixed height itself
		// (ComputeMinimumRowBlockSize), then lays the cell out at the
		// row's size (ComputeBlockSizeForFragment, length_utils.cc:918-919
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the table-cell
		// signal is a non-nil TableSectionData, see FinalizeTableCellLayout
		// below).
		finalBlockSize = intrinsicBlockSize
		clearBlockEndIfExcluded(shouldBreakInside, bla.containerBuilder.HasInflowChildBreakInside())
	} else {
		// The declared block size, else the content's, clamped by min and
		// max: resolved against border and padding, so the border box may
		// be smaller than border, scrollbar and padding (BlockLayout-
		// Algorithm::FinishLayout's ComputeBlockSizeForFragment with
		// BorderPadding(), block_layout_algorithm.cc:1403-1406 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		fragmentBlockSize, finalBlockSize = ComputeBlockSizeForFragment(bla.style, wdm, bla.space, geom, intrinsicBlockSize)
		hasFragmentBlockSize = true
		clearBlockEndIfExcluded(shouldBreakInside, bla.containerBuilder.HasInflowChildBreakInside())
	}
	if !hasFragmentBlockSize {
		fragmentBlockSize = finalBlockSize + geom.BlockBorderPadding()
	}
	// Every margin so far adjoins this block's block-start. They move the
	// block if it has a block-size or a column spanner interrupted it, and
	// otherwise collapse through it: the parent places it (FinishLayout,
	// block_layout_algorithm.cc:1409-1420 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1430-1441 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	//
	// The margins that moved it stay its end margin strut where the block
	// is as tall as its content, with no block size of its own: a body
	// that fills the viewport. Any other size ends the collapsing (:1443-1459
	// @ feb46ee8, :1422-1438 @ a9f50e52). Blink's strut holds the block's
	// own block-start margin too, which the parent adds here.
	//
	// Both read the sizes before the marker of an item with a block-level
	// child is placed (one placed above, as a line, is content). Placing it
	// resolves the offset of a block that is still without a block-size,
	// after the rule: its margins stay
	// (BlockLayoutAlgorithm::PositionListMarkerWithoutLineBoxes,
	// :4001-4030 @ feb46ee8, :3932-3962 @ a9f50e52).
	logMargins := ResolveMargins(bla.style, wdm, bla.space.AvailableSize.InlineSize.Float64())
	if isBfcBlockOffsetUnresolved() {
		blockSizeBeforeMarker := fragmentBlockSize
		if placedListMarker && hasFragmentBlockSize {
			blockSizeBeforeMarker, _ = ComputeBlockSizeForFragment(bla.style, wdm, bla.space, geom, intrinsicBlockSizeBeforeMarker)
		}
		switch {
		case blockSizeBeforeMarker != 0 || bla.containerBuilder.FoundColumnSpanner():
			resolveBfcBlockOffset(prevMarginStrut)
			if canPropagateBottom && hasFragmentBlockSize &&
				layoutunit.FromFloat64Round(blockSizeBeforeMarker) == layoutunit.FromFloat64Round(intrinsicBlockSizeBeforeMarker+geom.BlockBorderPadding()) {
				prevMarginStrut.Append(logMargins.BlockStart)
			} else {
				prevMarginStrut = MarginStrut{}
			}
		case placedListMarker:
			resolveBfcBlockOffset(prevMarginStrut)
			prevMarginStrut.Append(logMargins.BlockStart)
		default:
			expectBfcBlockOffset(MarginStrut{})
		}
	}
	didBreakSelf := finish.DidBreakSelf
	selfBreakShortage := finish.SpaceShortage

	// Set the fragment size.
	bla.containerBuilder.SetSize(LogicalSize{
		InlineSize: contentInlineSize + geom.InlineBorderPadding(),
		BlockSize:  fragmentBlockSize,
	})

	bla.containerBuilder.SetIntrinsicBlockSize(intrinsicBlockSize)

	// Set first baseline: for flex align-items:baseline (uses first line).
	// CSS Inline §4.2: the first baseline of a block container is:
	//   1. The first line box's baseline (inline children), OR
	//   2. The first in-flow block child's propagated first baseline.
	if hasFirstChildBaseline {
		bla.containerBuilder.SetBaseline(geom.Border.BlockStart + geom.Padding.BlockStart +
			firstChildBlockOffset + firstChildBaseline)
	}
	// Set last baseline: for inline-block alignment §10.8.1 (uses last line box).
	// For inline children, lastChildBaseline is the last line's baseline offset.
	// For block children, it's the last child's propagated baseline. A
	// scroll container's block-end margin edge stands in for it only where
	// the box is an inline-block's (ForceInlineBaselineSynthesis, read by
	// the parent and by the atomic inline's baseline).
	if inlineBlockBaseline {
		// block_layout_algorithm.cc:1510-1513 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
		bla.containerBuilder.SetUseLastBaselineForInlineBaseline()
	}
	if hasLastChildBaseline {
		bla.containerBuilder.SetLastBaseline(geom.Border.BlockStart + geom.Padding.BlockStart +
			lastChildBlockOffset + lastChildBaseline)
	}

	// Set box data for the renderer.
	physBorder := ToPhysicalEdges(geom.Border, wdm)
	physPadding := ToPhysicalEdges(geom.Padding, wdm)
	physScrollbar := ToPhysicalEdges(geom.Scrollbar, wdm)
	physMargin := ToPhysicalEdges(logMargins, wdm)
	bla.containerBuilder.SetBoxData(&PhysicalBoxData{
		Margin:    physMargin,
		Border:    physBorder,
		Padding:   physPadding,
		Scrollbar: physScrollbar,
	})

	bla.containerBuilder.SetEndMarginStrut(prevMarginStrut)

	// Block-axis content alignment (align-content, the internal button
	// centering) for block containers other than table cells, after sizing
	// and before out-of-flow layout. Mirrors BlockLayoutAlgorithm::
	// FinishLayout's AlignBlockContent call (block_layout_algorithm.cc:
	// 1500-1506 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); Blink moves
	// children only for a new formatting context (MoveChildrenInDirection
	// DCHECKs is_new_fc_).
	if bla.space.IsNewFormattingContext && bla.space.TableSectionData == nil {
		includeBlockEnd := !InvolvedInBlockFragmentation(bla.space) || finish.IncludeBlockEnd
		AlignBlockContent(bla.style, bla.node, bla.space.BreakToken, finalBlockSize,
			unconstrainedIntrinsicBlockSize, includeBlockEnd, bla.containerBuilder)
	}

	// CSS 2.1 §17.5.4 — table-cell vertical-align within the cell's own
	// block-size. Mirrors Blink FinalizeTableCellLayout
	// (core/layout/table/table_layout_utils.cc:1575-1640 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
	// BlockLayoutAlgorithm::FinishLayout runs for every table cell
	// (core/layout/block_layout_algorithm.cc:1457-1458, gated on
	// ConstraintSpace::IsTableCell()): the free space between the cell's
	// block-size (e.g. an explicit `height` above its content) and its
	// intrinsic block-size moves the children by free/2 (middle) or free
	// (bottom); a baseline cell's children move to the row's alignment
	// baseline. louis14's IsTableCell() signal is a non-nil
	// TableSectionData, which only TableLayoutAlgorithm sets on a cell's
	// space. Table parts outside a table are wrapped in an anonymous table
	// at tree-build time (generateMissingTableParents), so a display
	// table-cell box reaching block layout without one is a layout root or a
	// box Blink blockifies, and gets no cell alignment.
	//
	// Table layout lays each cell out again at its final block size
	// (table_layout.go Phase 3), so this one shift is Blink's.
	//
	// The content extent includes the cell's own floats: a cell is a new
	// formatting context, whose Blink intrinsic block-size encloses its
	// floats even under an explicit height (intrinsicBlockSize already
	// does without one).
	cellContentBlockSize := intrinsicBlockSize
	if hasExplicitBlock {
		cellContentBlockSize = max(cellContentBlockSize, clearedBlock)
	}
	if bla.style.GetDisplay() == css.DisplayTableCell && bla.space.TableSectionData != nil {
		switch ComputeContentAlignmentForTableCell(bla.style) {
		case BlockContentAlignmentSafeCenter:
			if finalBlockSize > cellContentBlockSize {
				bla.containerBuilder.MoveChildrenInBlockDirection((finalBlockSize - cellContentBlockSize) / 2)
			}
		case BlockContentAlignmentSafeEnd:
			if finalBlockSize > cellContentBlockSize {
				bla.containerBuilder.MoveChildrenInBlockDirection(finalBlockSize - cellContentBlockSize)
			}
		case BlockContentAlignmentBaseline:
			// A baseline-aligned cell always has a baseline: the end of its
			// content when its content has none (or it has layout
			// containment); its in-flow content moves to the row's
			// alignment baseline (FinalizeTableCellLayout, table/
			// table_layout_utils.cc:1609-1628 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			if _, ok := bla.containerBuilder.Baseline(); !ok || bla.style.ShouldApplyLayoutContainment() {
				contentEnd := geom.Border.BlockStart + geom.Padding.BlockStart + cellContentBlockSize
				bla.containerBuilder.SetBaseline(contentEnd)
				bla.containerBuilder.SetLastBaseline(contentEnd)
			}
			if bla.space.HasTableCellAlignmentBaseline && len(bla.containerBuilder.children) > 0 {
				firstBaseline, _ := bla.containerBuilder.Baseline()
				bla.containerBuilder.MoveChildrenInBlockDirection(bla.space.TableCellAlignmentBaseline - firstBaseline)
			}
		}
	}

	// CSS 2.1 §10.6.4 / CSS-POSITION-3: Lay out out-of-flow children.
	propagatedOOF := resolveOutOfFlowCandidates(bla.ctx, bla.containerBuilder, bla.space, geom,
		LogicalSize{InlineSize: contentInlineSize, BlockSize: finalBlockSize}, previousConsumedContentBlockSize(bla.space, declaredBlockStart))

	result := bla.containerBuilder.Build()
	if !bla.space.IsNewFormattingContext {
		// block_layout_algorithm.cc:1541-1548 @
		// feb46ee808abee961e9321277b70b55697d3f8ad.
		result.LinesUntilClamp = bla.lineClamp.linesUntilClamp()
	}

	// Self-collapsing: this block's BFC block-offset is still unresolved at
	// the end of layout — a new formatting context or a fragment resumed
	// after a break inside resolves it at the start (a break-before token
	// only says where the box starts), a non-self-collapsing child, a line box or
	// clearance when placed, a non-zero border-box block-size (block-start
	// or block-end border/padding included) or a column spanner at the end.
	// Mirrors BlockLayoutAlgorithm::FinishLayout → SetIsSelfCollapsing
	// (block_layout_algorithm.cc:1406-1420, :1455-1462 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A replaced element is not
	// laid out by Blink's block algorithm and never self-collapses.
	result.IsSelfCollapsing = isBfcBlockOffsetUnresolved() && !bla.node.IsReplaced()

	// The outgoing break token, built from the builder's break state
	// (Blink BoxFragmentBuilder::ToBoxFragment → BlockBreakToken::Create,
	// box_fragment_builder.cc:707-711 @ a9f50e522efa), when a child broke
	// (in this flow or a parallel one), the box broke itself
	// (FinishFragmentation), or monolithic overflow is still to steer
	// clear of (ShouldBreakInside, box_fragment_builder.h:494-497). The
	// consumed block-size of an in-flow child break is the content extent
	// where the walk stopped.
	if shouldBreakInside || didBreakSelf || finish.MonolithicOverflow > 0 {
		var childBreakTokens []BreakToken
		var hasSeenAllChildren bool
		consumed := finalBlockSize
		if shouldBreakInside {
			childBreakTokens = bla.containerBuilder.ChildBreakTokens()
			hasSeenAllChildren = bla.containerBuilder.HasSeenAllChildren()
			if pendingHaveIntrinsicAtBreak {
				consumed = pendingIntrinsicAtBreak
			}
		} else if result.BreakToken != nil {
			// didBreakSelf alone (no children-loop break). Defensive
			// copy of any pre-existing BreakToken fields — pre-6.4.c
			// the line-2012 reader did the same.
			childBreakTokens = result.BreakToken.ChildBreakTokens
			hasSeenAllChildren = result.BreakToken.HasSeenAllChildren
		}
		// A box that breaks itself with no child broken has gone through
		// all its children, so the continuation lays none of them out
		// again (Blink SetHasSeenAllChildren once the child iterator is at
		// its end, block_layout_algorithm.cc:1150-1161 @ a9f50e522efa).
		// Driver: multicol-span-all-children-height-001, where a
		// one-line block taller than its column would otherwise repeat
		// its text in the next column.
		// So has one breaking only for monolithic overflow.
		if !shouldBreakInside {
			hasSeenAllChildren = true
		}
		consumedBlockSize := previouslyConsumed + consumed
		var isAtBlockEnd bool
		if bla.space.HasBlockFragmentation {
			// FinishFragmentation's border-box consumed block-size and
			// block-end decision (fragmentation_utils.cc:682-684, :717-771);
			// FinishFragmentationForFragmentainer never sets IsAtBlockEnd
			// (:823-866 @ a9f50e522efa).
			consumedBlockSize = finish.ConsumedBlockSize
			isAtBlockEnd = finish.IsAtBlockEnd
		}
		result.BreakToken = &BlockBreakToken{
			Node:                    bla.node,
			IsCausedByColumnSpanner: bla.containerBuilder.FoundColumnSpanner(),
			ConsumedBlockSize:       layoutunit.FromFloat64Round(consumedBlockSize),
			SequenceNumber:          sequenceNumberAfter(incomingBreakToken),
			ChildBreakTokens:        childBreakTokens,
			HasSeenAllChildren:      hasSeenAllChildren,
			IsAtBlockEnd:            isAtBlockEnd,
			MonolithicOverflow:      finish.MonolithicOverflow,
		}
		// Carry the unpositioned outside ::marker into the break token: a
		// continuation that resumes before any baseline-bearing child claims
		// the marker must re-seed it (Blink BlockBreakToken::
		// has_unpositioned_list_marker_).
		if bla.containerBuilder.GetUnpositionedListMarker().IsValid() {
			result.BreakToken.HasUnpositionedListMarker = true
		}
		if didBreakSelf {
			result.DidBreakSelf = true
			// LOU-365: surface the self-break shortage (Blink
			// FinishFragmentation → PropagateSpaceShortage,
			// fragmentation_utils.cc:798-800 @ a9f50e522efa).
			result.MinSpaceShortage = MinPositiveSpaceShortage(result.MinSpaceShortage, selfBreakShortage)
		}
		if shouldBreakInside {
			// Raise only: Build already recorded the accumulated value.
			if pendingIntrinsicAtBreak > max(NewLogicalFragment(wdm, result.Fragment).BlockSize(), result.BlockSizeForFragmentation) {
				result.BlockSizeForFragmentation = pendingIntrinsicAtBreak
			}
		}
	}

	bla.containerBuilder.AdjustSpaceShortageForBreakAvoidRoot(bla.ctx, result)

	// A fragment that did not break offers the best breakpoint found
	// inside it to its parent (UpdateEarlyBreakAtBlockChild), unless it is
	// known to fit: then any break inside it is a parallel flow, which
	// cannot help honor break avoidance after it. Mirrors LayoutResult's
	// constructor (layout_result.cc:265-274) and BoxFragmentBuilder::Build
	// (box_fragment_builder.cc:764-769 @ a9f50e522efa).
	if result.BreakToken == nil && bla.space.HasBlockFragmentation && !bla.containerBuilder.IsKnownToFitInFragmentainer() {
		result.EarlyBreak = bla.containerBuilder.GetEarlyBreak()
	}

	// Attach propagated OOF candidates for the parent to resolve.
	if len(propagatedOOF) > 0 {
		result.PropagatedOOFCandidates = propagatedOOF
	}

	// CSS 2.1 §8.3.1: Propagate first child's margin for parent-child collapsing.
	if !propagatedTopMargin.IsEmpty() {
		result.PropagatedTopMargin = propagatedTopMargin
	}

	return result
}

// resolveOutOfFlowCandidates runs the OutOfFlowLayoutPart of the block
// container builder lays out and returns the candidates it must propagate
// to an ancestor containing block. contentSize is the content-box size of
// the fragment and previousConsumedContent the content block-size its
// earlier fragments consumed. Shared by BlockLayoutAlgorithm and
// FieldsetLayoutAlgorithm, standing in for the OutOfFlowLayoutPart run of
// Blink's BoxFragmentBuilder::HandleOofsAndSpecialDescendants
// (box_fragment_builder.cc:660-671, called from block_layout_algorithm.cc
// and fieldset_layout_algorithm.cc:147 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func resolveOutOfFlowCandidates(ctx *LayoutContext, builder *BoxFragmentBuilder, space ConstraintSpace, geom FragmentGeometry, contentSize LogicalSize, previousConsumedContent float64) []OutOfFlowCandidate {
	if !builder.NeedsOutOfFlowLayoutPart() {
		return nil
	}
	paddingBoxSize := LogicalSize{
		InlineSize: contentSize.InlineSize + geom.Padding.InlineSum(),
		BlockSize:  contentSize.BlockSize + geom.Padding.BlockSum(),
	}
	return NewOutOfFlowLayoutPart(ctx, builder, space, paddingBoxSize, geom.Padding, previousConsumedContent).Run()
}

// adoptBlockInInlineResult takes the laid-out block-in-inline wrapper into the
// inline boxes around it (adoptIntoInlineBoxes) and returns their relative
// offset.
func (bla *BlockLayoutAlgorithm) adoptBlockInInlineResult(wrapper *LayoutInputNode, result *LayoutResult) LogicalOffset {
	bla.prepareInlineItems(bla.containerBuilder.wdm)
	c := bla.inlineItemsCache
	index, ok := c.blockInInline[wrapper]
	if !ok {
		return LogicalOffset{}
	}
	return bla.adoptIntoInlineBoxes(c.data.Items[index], result)
}

// adoptIntoInlineBoxes applies to result, the laid-out float or
// block-in-inline of item, what Blink applies to it on its line: the inline
// boxes around it paint it in their paint group, the innermost of them that
// contains an out-of-flow descendant becomes its inline containing block
// (InlineLayoutStateStack::BoxData::CreateBoxFragment propagating the child's
// result into the inline box fragment, inline/inline_box_state.cc:1066-1091),
// and their relative offsets move it (InlineLayoutStateStack::
// ApplyRelativePositioning, :940-984 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It returns the sum of those
// offsets for the caller to add the fragment with: in this block's logical
// coordinates, not the line-logical ones of ComputeRelativeOffsetForInline,
// since louis14 adds the fragment to the block and not to a line box.
func (bla *BlockLayoutAlgorithm) adoptIntoInlineBoxes(item *InlineItem, result *LayoutResult) LogicalOffset {
	if result.Fragment != nil {
		result.Fragment.PaintGroup = item.EnclosingPaintGroup
	}
	containers := bla.inlineItemsCache.atomicInlineContainers[item]
	for i := range result.PropagatedOOFCandidates {
		if cand := &result.PropagatedOOFCandidates[i]; cand.InlineContainer == nil {
			cand.InlineContainer = containers.For(*cand)
		}
	}
	var offset LogicalOffset
	for _, box := range containers {
		offset = offset.Add(ComputeRelativeOffset(box.Style, bla.containerBuilder.wdm, bla.containerBuilder.ChildAvailableSize()))
	}
	return offset
}

// handleFloat lays out and positions a float child of this block
// formatting context (CSS 2.1 §9.5) through PositionFloat into the builder's
// exclusion space, and adds it unless it breaks before. A float that breaks
// before or inside continues in the next fragmentainer in a parallel flow:
// its token joins the builder's child break tokens, and the walk goes on.
// originBfcBlockOffset is the next border edge after the preceding in-flow
// content. availableBlock and percentageBlock are the block sizes this block
// gives its in-flow children (childAvailableBlockSize,
// percentageBlockSizeForChild), where Blink passes ChildAvailableSize() and
// PercentageSizeForChild(child) (:1779-1783 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1761-1765 @ a9f50e52). Mirrors
// Blink's BlockLayoutAlgorithm::HandleFloat
// (block_layout_algorithm.cc:1722-1822 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (bla *BlockLayoutAlgorithm) handleFloat(
	child *LayoutInputNode,
	childBreakToken *BlockBreakToken,
	incomingBreakToken *BlockBreakToken,
	originBfcBlockOffset float64,
	contentInlineSize float64,
	availableBlock float64,
	percentageBlock float64,
	bfcBlockOrigin float64,
	bfcInlineOrigin float64,
	bfcContainerInlineSize float64,
) {
	space := bla.space
	if childBreakToken != nil {
		// Move past monolithic content inside the float overflowing from a
		// previous fragmentainer, less any such overflow of the parent
		// flow: floats establish a parallel flow (:1740-1746).
		originBfcBlockOffset += childBreakToken.MonolithicOverflow
		if incomingBreakToken != nil {
			originBfcBlockOffset -= incomingBreakToken.MonolithicOverflow
		}
	}

	if space.HasBlockFragmentation {
		// A forced break after the preceding block breaks before the
		// float: break-before cannot be specified on floats (:1748-1759).
		if IsForcedBreakValue(space, bla.containerBuilder.JoinedBreakBetweenValue("auto")) {
			bla.containerBuilder.AddBreakBeforeChild(child, nil, true)
			return
		}
	}

	uf := bla.newUnpositionedFloat(child, childBreakToken,
		LogicalSize{InlineSize: contentInlineSize, BlockSize: availableBlock},
		LogicalSize{InlineSize: contentInlineSize, BlockSize: percentageBlock},
		bfcInlineOrigin, originBfcBlockOffset, bfcBlockOrigin, bfcContainerInlineSize)
	es, breakToken := bla.addPositionedFloat(uf, bla.containerBuilder.GetExclusionSpace(), bfcBlockOrigin, bfcInlineOrigin)
	bla.containerBuilder.SetExclusionSpace(es)
	// A break before the float (:1792-1800), or inside it (AddResult →
	// FragmentBuilder::PropagateFromFragment, fragment_builder.cc:455-464).
	if breakToken != nil {
		bla.containerBuilder.AddBreakToken(breakToken, true)
	}
}

// placeListMarkerAtFirstLine places the unpositioned outside list marker,
// if any, against the first line box, whose top is at firstLineTop and whose
// ascent is firstLineAscent, and returns by how much the line must go down:
// when the marker's ascent is taller than the line's (an image marker on a
// text line) the content is pushed instead of the marker. The inline layout
// adds the push to the first line's offset, and so to every later line's.
// LOU-337 / css-pseudo marker-content-012. Mirrors BlockLayoutAlgorithm::
// PositionOrPropagateListMarker applying UnpositionedListMarker::AddToBox's
// content adjust to the child's offset (block_layout_algorithm.cc:
// 2720-2724, :3878-3920; unpositioned_list_marker.cc:81-123 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (bla *BlockLayoutAlgorithm) placeListMarkerAtFirstLine(firstLineAscent, firstLineTop float64) float64 {
	marker := bla.containerBuilder.GetUnpositionedListMarker()
	if !marker.IsValid() {
		return 0
	}
	markerResult := marker.Layout(bla.ctx, bla.space)
	if markerResult == nil {
		return 0
	}
	contentPush := marker.AddToBox(bla.ctx, markerResult, firstLineAscent, firstLineTop, bla.containerBuilder)
	bla.containerBuilder.ClearUnpositionedListMarker()
	return contentPush
}

// newUnpositionedFloat returns the UnpositionedFloat for a float of this
// block's formatting context: its origin, this block's space, and this
// block's fragmentainer position.
func (bla *BlockLayoutAlgorithm) newUnpositionedFloat(
	child *LayoutInputNode,
	token *BlockBreakToken,
	availableSize, percentageSize LogicalSize,
	originBfcLineOffset, originBfcBlockOffset, expectedBfcBlockOffset, bfcContainerInlineSize float64,
) *UnpositionedFloat {
	return &UnpositionedFloat{
		Node:                     child,
		Token:                    token,
		AvailableSize:            availableSize,
		PercentageSize:           percentageSize,
		OriginBfcLineOffset:      originBfcLineOffset,
		OriginBfcBlockOffset:     originBfcBlockOffset,
		ParentSpace:              bla.space,
		FragmentainerBlockSize:   bla.fragmentainerCapacityForChildren(),
		FragmentainerBlockOffset: bla.fragmentainerOffsetForChildren,
		ExpectedBfcBlockOffset:   expectedBfcBlockOffset,
		BfcContainerInlineSize:   bfcContainerInlineSize,
		Ctx:                      bla.ctx,
	}
}

// addPositionedFloat positions uf through PositionFloat and adds it to
// this block at once (commitPositionedFloat): a float in a block flow
// (BlockLayoutAlgorithm::HandleFloat, block_layout_algorithm.cc:1761-1821 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It returns the updated
// exclusion space and the break token to resume the float with in the next
// fragmentainer (a parallel flow), if any; the caller collects the token.
func (bla *BlockLayoutAlgorithm) addPositionedFloat(
	uf *UnpositionedFloat,
	es *ExclusionSpace,
	bfcBlockOrigin, bfcInlineOrigin float64,
) (*ExclusionSpace, *BlockBreakToken) {
	positioned := PositionFloat(uf, &es)
	return es, bla.commitPositionedFloat(uf.Node, nil, positioned, bfcBlockOrigin, bfcInlineOrigin)
}

// commitPositionedFloat adds a positioned float to this block: its space
// shortage or unbreakable block-size when it breaks before, else what
// BoxFragmentBuilder::AddResult takes over from its layout result
// (block_layout_algorithm.cc:1821, box_fragment_builder.cc:180-233 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): its fragment, moved by its
// relative offset (AddChild, :255-267, :372-375), its out-of-flow descendants
// (PropagateOOFPositionedInfo) and its break info. It returns the break token
// to resume the float with in the next fragmentainer, if any.
//
// item is the inline item of a float of the inline formatting context, whose
// inline boxes move it too, and nil in a block flow. Such a float is
// committed with its line, once the line is kept (commitLineFloats).
func (bla *BlockLayoutAlgorithm) commitPositionedFloat(node *LayoutInputNode, item *InlineItem, positioned PositionedFloat, bfcBlockOrigin, bfcInlineOrigin float64) *BlockBreakToken {
	if positioned.MinimumSpaceShortage > 0 {
		bla.containerBuilder.PropagateSpaceShortage(positioned.MinimumSpaceShortage)
	} else if positioned.TallestUnbreakableBlockSize > 0 {
		bla.containerBuilder.PropagateTallestUnbreakableBlockSize(positioned.TallestUnbreakableBlockSize)
	}
	if positioned.BreakBeforeToken != nil {
		// The float goes to the next fragmentainer; siblings that fit may
		// still follow here (block_layout_algorithm.cc:1792-1800).
		return positioned.BreakBeforeToken
	}
	result := positioned.LayoutResult
	offset := LogicalOffset{
		InlineOffset: positioned.BfcLineOffset - bfcInlineOrigin,
		BlockOffset:  positioned.BfcBlockOffset - bfcBlockOrigin,
	}
	relativeOffset := bla.containerBuilder.relativeOffsetFor(result.Fragment)
	if item != nil {
		relativeOffset = relativeOffset.Add(bla.adoptIntoInlineBoxes(item, result))
	}
	// Not the builder's AddResult: it would collect the float's break token,
	// which the caller collects.
	bla.containerBuilder.AddChildWithRelativeOffset(result.Fragment, offset, relativeOffset)
	bla.containerBuilder.PropagateOOFPositionedInfo(result, node.Style(), offset, relativeOffset)
	if !bla.space.HasBlockFragmentation {
		return nil
	}
	bla.containerBuilder.PropagateBreakInfo(node, result, offset)
	return result.BreakToken
}

// layoutElement lays node out in space with the layout algorithm for its
// display type and records the result on the node. Mirrors BlockNode::Layout
// (block_node.cc:405-666) → DetermineAlgorithmAndRun, then FinishLayout's
// StoreResultInLayoutBox (:837-875, :916-937 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A box without style or with
// display:none generates no fragment and stores nothing.
//
// After layout the box's overflow:auto scrollbars are brought up to date
// (settleScrollbarsAfterLayout). When that changed the space its
// scrollbars take (it does not where a scrollbar-gutter already reserves
// it), or when a descendant's changed and so changed this box's inline
// size (a shrink-to-fit box around a box that gained a scrollbar), the box
// is laid out again with the scrollbars that appeared frozen, until they
// stop changing. Mirrors the relayout in BlockNode::Layout (block_node.cc:
// 552-644) with AddScrollbarFreeze (length_utils.cc:1969-1982, same SHA);
// it is skipped where Blink skips it: with layout side effects disabled
// and when resuming after a fragmentainer break. Divergence: louis14 has
// no measure cache slot, so a measure pass does not freeze both scrollbars
// at once.
func layoutElement(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace) *LayoutResult {
	style := node.Style()
	if style == nil || style.GetDisplay() == css.DisplayNone {
		return determineAlgorithmAndRun(ctx, node, space)
	}
	node.intrinsicLogicalWidthsDirty = false
	before := computeScrollbarsForNode(node, style, space.WritingDirection)
	result := layoutAndStore(ctx, node, space)
	if ctx.LayoutSideEffectsDisabled() || sequenceNumberAfter(space.BreakToken) > 0 {
		return result
	}
	// A table cell is laid out here at its final inline size but before the
	// table stretches its block size to the row; Blink decides its auto
	// scrollbars on the final layout (UpdateAfterLayout runs after each
	// layout). louis14 has no final-size cell layout yet (LOU-839), so a
	// cell is judged at the block size the table gives it at least: its
	// content's, border and padding included (table_layout.go's row
	// minimum). A row stretched further by another cell is LOU-918.
	wdm := space.WritingDirection
	isTableCell := space.TableSectionData != nil
	after := settleScrollbarsAfterLayout(node, result, minFinalBlockSize(isTableCell, result, style, wdm), wdm, before)
	if before == after &&
		(!node.intrinsicLogicalWidthsDirty || !inlineSizeChangedAfterLayout(ctx, node, style, space, result)) {
		return result
	}
	defer func() { node.frozenHorizontalScrollbar, node.frozenVerticalScrollbar = false, false }()
	for {
		addScrollbarFreeze(before, after, wdm, node)
		before = after
		result = layoutAndStore(ctx, node, space)
		after = settleScrollbarsAfterLayout(node, result, minFinalBlockSize(isTableCell, result, style, wdm), wdm, before)
		if after == before {
			return result
		}
	}
}

// minFinalBlockSize is a lower bound on the final border-box block size of
// a box laid out as result, when its block size grows after this layout: a
// table cell, which the table makes at least as tall as its content
// (cellContentBorderBoxBlockSize). 0 for any other box.
func minFinalBlockSize(isTableCell bool, result *LayoutResult, style *css.Style, wdm WritingDirectionMode) float64 {
	if !isTableCell {
		return 0
	}
	return cellContentBorderBoxBlockSize(result, style, wdm)
}

// cellContentBorderBoxBlockSize is a table cell's content block size lifted
// to its border box: result's content-box IntrinsicBlockSize plus the
// cell's block border and padding. Mirrors Blink's
// TableLayoutUtils::ComputeMinimumRowBlockSize comparand
// `border_box_block_size = intrinsic_block_size + border_padding`
// (SHA 4883d11fef).
func cellContentBorderBoxBlockSize(result *LayoutResult, style *css.Style, wdm WritingDirectionMode) float64 {
	if result == nil {
		return 0
	}
	size := result.IntrinsicBlockSize
	if style != nil {
		size += ComputeFragmentGeometry(style, wdm).BlockBorderPadding()
	}
	return size
}

// layoutAlgorithmRuns counts layoutAndStore's layout-algorithm runs, so a
// test can check that layout work grows as it should with the document
// (TestTableCellFinalLayoutNestedTablesStayLinear). No Blink analog.
var layoutAlgorithmRuns atomic.Int64

// layoutAndStore runs node's layout algorithm and stores the result on it.
func layoutAndStore(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace) *LayoutResult {
	layoutAlgorithmRuns.Add(1)
	result := determineAlgorithmAndRun(ctx, node, space)
	StoreResultInLayoutBox(ctx, node, result, space.BreakToken)
	return result
}

// inlineSizeChangedAfterLayout reports whether node's inline size, worked
// out again now, differs from the one result was laid out at — the
// inline_size_before comparison of BlockNode::Layout (block_node.cc:
// 588-601 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func inlineSizeChangedAfterLayout(ctx *LayoutContext, node *LayoutInputNode, style *css.Style, space ConstraintSpace, result *LayoutResult) bool {
	if result == nil || result.Fragment == nil {
		return false
	}
	wdm := space.WritingDirection
	geom := CalculateInitialFragmentGeometry(ctx, node, style, wdm, space)
	return geom.BorderBoxSize.InlineSize != NewLogicalFragment(wdm, result.Fragment).InlineSize()
}

// addScrollbarFreeze freezes node's scrollbars that appeared between before
// and after. Mirrors AddScrollbarFreeze (core/layout/length_utils.cc:
// 1969-1982 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func addScrollbarFreeze(before, after LogicalEdges, wdm WritingDirectionMode, node *LayoutInputNode) {
	b, a := ToPhysicalEdges(before, wdm), ToPhysicalEdges(after, wdm)
	node.frozenHorizontalScrollbar = node.frozenHorizontalScrollbar ||
		(b.Top == 0 && a.Top != 0) || (b.Bottom == 0 && a.Bottom != 0)
	node.frozenVerticalScrollbar = node.frozenVerticalScrollbar ||
		(b.Left == 0 && a.Left != 0) || (b.Right == 0 && a.Right != 0)
}

// determineAlgorithmAndRun dispatches to the layout algorithm for the
// element's display type. Mirrors DetermineAlgorithmAndRun
// (block_node.cc:156-188 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func determineAlgorithmAndRun(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace) *LayoutResult {
	style := node.Style()
	if style == nil {
		return emptyResult(space.WritingDirection)
	}

	// Inline <svg> routes through SVGRootAlgorithm before the display
	// switch. The algorithm delegates outer sizing to BlockLayoutAlgorithm
	// (byte-identical to pre-Phase-1 behavior) and additionally builds the
	// SVG layout subtree (viewBox / preserveAspectRatio /
	// localToBorderBoxTransform / SVGNode children) into node.SVGRoot.
	// Mirrors Blink's LayoutSVGRoot : LayoutReplaced — the <svg> remains a
	// CSS replaced-element box to its HTML parent and an SVG root to its
	// children. See pkg/layout/svg_root_algorithm.go.
	if IsInlineSVG(node) {
		return NewSVGRootAlgorithm(ctx, node, space).Layout()
	}

	display := style.GetDisplay()

	// A fieldset container is laid out by FieldsetLayoutAlgorithm whatever
	// its display; its anonymous content box carries the display type and
	// multicol. Mirrors DetermineAlgorithmAndRun's box.IsFieldset() branch
	// (block_node.cc:177-178 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if node.IsFieldsetContainer() {
		return NewFieldsetLayoutAlgorithm(ctx, node, space).Layout()
	}

	switch display {
	case css.DisplayNone:
		return emptyResult(space.WritingDirection)
	case css.DisplayBlock, css.DisplayFlowRoot, css.DisplayListItem,
		css.DisplayInlineBlock, css.DisplayInlineListItem:
		// DisplayInlineListItem (CSS Display L3 `display: inline list-item`) is
		// laid out by the block algorithm — it is an inline-level box that
		// internally is a list-item block-flow (the LayoutInlineListItem
		// analogue), shrink-to-fit sized and establishing its own FC, so the
		// UnpositionedListMarker carry/claim runs inside it just like a
		// block-level list item.
		if shouldBeMulticol(node, style) {
			return NewMulticolLayoutAlgorithm(ctx, node, space).Layout()
		}
		return NewBlockLayoutAlgorithm(ctx, node, space).Layout()
	case css.DisplayTable, css.DisplayInlineTable:
		return NewTableLayoutAlgorithm(ctx, node, space).Layout()
	case css.DisplayTableRow, css.DisplayTableRowGroup, css.DisplayTableHeaderGroup,
		css.DisplayTableFooterGroup, css.DisplayTableCell, css.DisplayTableCaption:
		// Table internals are laid out by their table's
		// TableLayoutAlgorithm: generateMissingTableParents wraps every
		// misparented one in an anonymous table at tree-build time. One
		// reaches here only as the layout root or as a floated,
		// absolutely positioned, flex or grid item — boxes Blink
		// blockifies (style_adjuster.cc:765-772, 1174-1178 @
		// d4ecdfed88f962439247c2ad36b8fe47805b1520) — so lay it out as a
		// block.
		return NewBlockLayoutAlgorithm(ctx, node, space).Layout()
	case css.DisplayFlex, css.DisplayInlineFlex:
		return NewFlexLayoutAlgorithm(ctx, node, space).Layout()
	case css.DisplayGrid, css.DisplayInlineGrid:
		return NewGridLayoutAlgorithm(ctx, node, space).Layout()
	default:
		// For now, treat unknown display types as block.
		return NewBlockLayoutAlgorithm(ctx, node, space).Layout()
	}
}

// calculateOutOfFlowStaticInlineLevelOffset returns the inline offset, in the
// content box of a block container of containerStyle, of the static position of
// an inline-level out-of-flow child: where a zero-width line would be at
// originBfcBlockOffset, or below it where floats leave no opportunity there,
// moved by text-align and text-indent. bfcInlineOrigin is the content box's.
//
// Mirrors Blink's CalculateOutOfFlowStaticInlineLevelOffset
// (block_layout_algorithm_utils.cc:121-162 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :126-167 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func calculateOutOfFlowStaticInlineLevelOffset(containerStyle *css.Style, wdm WritingDirectionMode, es *ExclusionSpace,
	bfcInlineOrigin, originBfcBlockOffset, childAvailableInlineSize float64) float64 {
	opportunity := newFCOpportunities{
		exclusionSpace: es, bfcInlineOrigin: bfcInlineOrigin, contentInlineSize: childAvailableInlineSize,
	}.find(originBfcBlockOffset, 0)
	inlineOffset := opportunity.startOffset

	// Align within the opportunity.
	opportunityInlineSize := max(childAvailableInlineSize-opportunity.startOffset-opportunity.endOffset, 0)
	textAlign, _ := containerStyle.Get("text-align")
	lineOffset := lineOffsetForTextAlign(cmp.Or(textAlign, "start"), wdm, opportunityInlineSize)
	if wdm.IsRTL() {
		lineOffset = opportunityInlineSize - lineOffset
	}
	inlineOffset += lineOffset

	indent := containerStyle.ResolveTextIndentLength(childAvailableInlineSize, false)
	if shouldApplyTextIndent(indent, containerStyle.GetTextIndentFlags(), true, false) {
		inlineOffset += indent
	}
	return inlineOffset
}

// newFCOpportunities finds the layout opportunities of a child that
// establishes a new formatting context, in the content box at
// [bfcInlineOrigin, bfcInlineOrigin+contentInlineSize]. It mirrors the loop of
// Blink's BlockLayoutAlgorithm::LayoutNewFormattingContext
// (block_layout_algorithm.cc:2080-2302 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :2063-2285 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type newFCOpportunities struct {
	exclusionSpace    *ExclusionSpace
	bfcInlineOrigin   float64
	contentInlineSize float64
	style             *css.Style           // The child's.
	wdm               WritingDirectionMode // The container's.
	margins           LogicalEdges         // The child's, `auto` as 0.
}

// newFCOpportunity is the widest opportunity at blockOffset, in BFC
// coordinates, that is at least blockExtent tall. Floats take startOffset and
// endOffset from the edges of the content box (FindLocalFloatOffsets).
type newFCOpportunity struct {
	blockOffset, blockExtent float64
	startOffset, endOffset   float64
}

// isWholeWidth reports whether no float narrows o.
func (o newFCOpportunity) isWholeWidth() bool {
	return o.startOffset == 0 && o.endOffset == 0
}

func (n newFCOpportunities) at(blockOffset, blockExtent float64) newFCOpportunity {
	o := newFCOpportunity{blockOffset: blockOffset, blockExtent: blockExtent}
	o.startOffset, o.endOffset = n.exclusionSpace.FindLocalFloatOffsets(blockOffset, blockExtent,
		n.bfcInlineOrigin, n.contentInlineSize, 0)
	return o
}

// find returns the first opportunity at or below blockOffset for a box at
// least minInlineSize wide.
func (n newFCOpportunities) find(blockOffset, minInlineSize float64) newFCOpportunity {
	return n.at(n.exclusionSpace.FindFloatPositionLocal(css.FloatLeft, minInlineSize, 0,
		n.contentInlineSize, blockOffset, n.bfcInlineOrigin, 0), 0)
}

// marginEdges returns where o puts the child's edges, from the inline-start
// edge of the content box. Beside floats the margins still count from the
// content box: one only matters where it reaches past the float, and a
// negative one never does.
// Mirrors block_layout_algorithm.cc:2139-2162 @ feb46ee808ab, :2122-2145 @
// a9f50e522efa.
func (n newFCOpportunities) marginEdges(o newFCOpportunity) (start, end float64) {
	if o.isWholeWidth() {
		return n.margins.InlineStart, n.contentInlineSize - n.margins.InlineEnd
	}
	return max(o.startOffset, n.margins.InlineStart),
		n.contentInlineSize - max(o.endOffset, n.margins.InlineEnd)
}

// childAvailableInlineSize is the child's available inline-size in o, its
// margins included (block_layout_algorithm.cc:2163-2173 @ feb46ee808ab,
// :2146-2156 @ a9f50e522efa).
func (n newFCOpportunities) childAvailableInlineSize(o newFCOpportunity) float64 {
	start, end := n.marginEdges(o)
	return max(0, max(0, end-start)+n.margins.InlineSum())
}

// inlineOffset is the offset in the content box of the child's border box,
// inlineSize wide, in o. `auto` margins share what is left of o
// (block_layout_algorithm.cc:2226-2258 @ feb46ee808ab, :2209-2241 @
// a9f50e522efa).
func (n newFCOpportunities) inlineOffset(o newFCOpportunity, inlineSize float64) float64 {
	start, _ := n.marginEdges(o)
	resolved := resolveInlineAutoMargins(n.style, n.wdm, n.childAvailableInlineSize(o), inlineSize, n.margins)
	return start + resolved.InlineStart - n.margins.InlineStart
}

// next reports whether the child's border box of the given size fits in o. If
// not, it returns the opportunity to try next.
func (n newFCOpportunities) next(o newFCOpportunity, inlineSize, blockSize float64) (newFCOpportunity, bool) {
	below := func(minInlineSize float64) newFCOpportunity {
		return n.find(n.exclusionSpace.nextBlockEnd(o.blockOffset), minInlineSize)
	}
	// Floats that start further down cut the opportunity short. Where the child
	// is taller, try the one beside the first float that narrows it, not
	// beside all of them: the child's height may change with its width
	// (block_layout_algorithm.cc:2197 @ feb46ee808ab, :2180 @ a9f50e522efa).
	end, childEnd := o.blockOffset+o.blockExtent, o.blockOffset+blockSize
	for exceeds(childEnd, end) {
		narrowedAt, _ := n.exclusionSpace.firstNarrowingBelow(o.blockOffset, end-o.blockOffset)
		if !exceeds(childEnd, narrowedAt) {
			break
		}
		// max: narrowedAt can lie less than a LayoutUnit above end.
		end = min(childEnd, n.exclusionSpace.nextBlockStart(max(end, narrowedAt)))
		taller := n.at(o.blockOffset, end-o.blockOffset)
		if taller.startOffset == o.startOffset && taller.endOffset == o.endOffset {
			continue // The float is outside the content box.
		}
		if !n.exclusionSpace.hasOpportunity(0, taller.blockOffset, taller.blockExtent, n.bfcInlineOrigin, n.contentInlineSize) {
			return below(0), false
		}
		return taller, false
	}
	if o.isWholeWidth() {
		return o, true
	}
	// The child must not reach into the floats after it; marginEdges keeps it
	// off those before it (block_layout_algorithm.cc:2260-2273 @ feb46ee808ab,
	// :2243-2256 @ a9f50e522efa).
	inlineEnd := n.inlineOffset(o, inlineSize) + inlineSize
	if exceeds(inlineSize, n.contentInlineSize-o.startOffset-o.endOffset) || (o.endOffset != 0 && exceeds(inlineEnd, n.contentInlineSize-o.endOffset)) {
		return below(inlineSize), false
	}
	return o, true
}

// emptyResult returns a zero-sized layout result.
func emptyResult(wdm WritingDirectionMode) *LayoutResult {
	builder := NewBoxFragmentBuilder(wdm)
	builder.SetSize(LogicalSize{})
	return builder.Build()
}

// createsFormattingContext returns true if the element establishes a new
// block formatting context (CSS 2.1 §9.4.1).
// The optional node parameter is used for the body element overflow
// propagation rule (CSS Overflow 3 §3.1).
func createsFormattingContext(style *css.Style, nodes ...*LayoutInputNode) bool {
	if style == nil {
		return false
	}

	// EstablishesNewFormattingContext handles flow-root (including variants
	// like `display: flow-root list-item` which GetDisplay() folds to
	// DisplayListItem, losing the flow-root bit), inline-block, table /
	// inline-table, table-cell, table-caption, flex/grid.
	if style.EstablishesNewFormattingContext() {
		return true
	}

	// A fieldset container always establishes a new formatting context
	// (LayoutFieldset::CreatesNewFormattingContext, forms/layout_fieldset.h:
	// 25-28 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if len(nodes) > 0 && nodes[0].IsFieldsetContainer() {
		return true
	}

	// Floats create a BFC.
	if style.IsFloating() {
		return true
	}

	// Absolutely/fixed positioned elements create a BFC.
	pos := style.GetPosition()
	if pos == css.PositionAbsolute || pos == css.PositionFixed {
		return true
	}

	// A scroll container creates a BFC; overflow: clip alone does not
	// (LayoutBlockFlow::CreatesNewFormattingContext,
	// layout_block_flow_hot.cc:18-31 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	// CSS Overflow 3 §3.1: The <body> element's overflow value is propagated
	// to the viewport (when <html> has overflow:visible), so the body element
	// itself does NOT establish a BFC from its overflow property.
	isBody := false
	if len(nodes) > 0 && nodes[0] != nil && nodes[0].DOMNode != nil {
		isBody = nodes[0].DOMNode.TagName == "body"
	}
	if !isBody && style.IsScrollContainer() {
		return true
	}

	// CSS Containment: layout and paint containment establish a BFC.
	if style.ShouldApplyLayoutContainment() || style.ShouldApplyPaintContainment() {
		return true
	}

	// align-content other than normal forces an independent formatting
	// context (CSS Align 3 §5.4), and a replaced element or form control
	// (a <button> block flow) always establishes one. Mirrors
	// LayoutBlockFlow::CreatesNewFormattingContext
	// (layout_block_flow_hot.cc:39-53 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if len(nodes) > 0 && nodes[0] != nil && html.IsReplacedOrFormControl(nodes[0].DOMNode) {
		return true
	}
	if v, ok := style.Properties["align-content"]; ok && strings.TrimSpace(v) != "normal" {
		return true
	}

	return false
}

// hasFloatingDescendant reports whether a float was laid out inside f (not
// past a float). For a self-collapsing f every such float is adjoining:
// Blink's PhysicalFragment::HasAdjoiningObjectDescendants
// (block_layout_algorithm.cc:2484-2486 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasFloatingDescendant(f *PhysicalFragment) bool {
	for _, c := range f.Children {
		if c.Fragment == nil {
			continue
		}
		if c.Fragment.IsFloating || hasFloatingDescendant(c.Fragment) {
			return true
		}
	}
	return false
}

// isColumnSpannerChild reports whether child is a column spanner laid out by
// the enclosing multicol: column-span:all on a valid spanner inside a column
// fragmentation context whose ancestry allows spanners. Mirrors Blink's
// IsColumnSpanAll() && IsInColumnBfc() && HasBlockFragmentation()
// (block_layout_algorithm.cc:1013-1014 @ a9f50e522efa). A column box is
// laid out on the multicol node itself, whose own formatting context does
// not block its spanners: Blink checks only the ancestors between the
// spanner and the multicol (LayoutBox::IsValidColumnSpannerInTree).
func (bla *BlockLayoutAlgorithm) isColumnSpannerChild(child *LayoutInputNode) bool {
	return bla.space.HasBlockFragmentation &&
		bla.space.BlockFragmentationType == FragmentColumn &&
		isColumnSpanAll(child) &&
		!bla.space.ColumnSpannerDescendantsBlocked &&
		(bla.containerBuilder.IsFragmentainerBoxType() || !shouldPreventColumnSpannerDescendants(bla.node))
}

// isColumnSpanAll reports whether n is a column-span:all box that may span
// columns on its own account. Mirrors the style half of Blink's
// LayoutObject::IsColumnSpanAll (layout_object.h:1752-1757 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with isSelfValidColumnSpanner
// standing in for IsValidColumnSpannerInTree.
func isColumnSpanAll(n *LayoutInputNode) bool {
	style := n.Style()
	return style != nil && style.GetColumnSpan() == "all" && isSelfValidColumnSpanner(style)
}

// isSelfValidColumnSpanner returns true when an element with column-span:all
// is a valid spanner candidate based on its own properties.
// Mirrors Blink's LayoutBox::IsSelfValidColumnSpanner (layout_box.cc:2968).
func isSelfValidColumnSpanner(style *css.Style) bool {
	if style == nil {
		return false
	}
	d := style.GetDisplay()
	// Inline and inline-level boxes cannot span columns. `inline list-item`
	// (DisplayInlineListItem) is inline-level too — it is laid out by the block
	// algorithm internally, but column-span:all is not valid on it.
	switch d {
	case css.DisplayInline, css.DisplayInlineBlock, css.DisplayInlineFlex,
		css.DisplayInlineGrid, css.DisplayInlineTable, css.DisplayInlineListItem:
		return false
	}
	// Floats cannot span columns.
	if style.IsFloating() {
		return false
	}
	// Out-of-flow positioned elements cannot span columns.
	pos := style.GetPosition()
	if pos == css.PositionAbsolute || pos == css.PositionFixed {
		return false
	}
	return true
}

// shouldPreventColumnSpannerDescendants returns true when a block node
// prevents its descendants from being column spanners.
// Mirrors Blink's LayoutBlockFlow::ShouldPreventColumnSpannerDescendants
// (layout_box.cc:3003). Called with the direct parent block of the candidate.
func shouldPreventColumnSpannerDescendants(node *LayoutInputNode) bool {
	if node == nil {
		return false
	}
	style := node.Style()
	if style == nil {
		return false
	}
	// Condition 1: the node is itself a column-span:all spanner — nested
	// spanners in the same multicol context are not allowed.
	if style.GetColumnSpan() == "all" {
		return true
	}
	// Condition 2: non-block-flow elements (table internals).
	// CSS table display types that are not the table box itself.
	if isTablePartDisplay(style.GetDisplay()) {
		return true
	}
	// Condition 4: elements creating a new block formatting context.
	if createsFormattingContext(style, node) {
		return true
	}
	// Condition 5: elements that can contain fixed-position objects
	// (transforms, will-change:transform, filter). Mirrors Blink's
	// CanContainFixedPositionObjects check in ShouldPreventColumnSpannerDescendants.
	if style.HasTransform() || len(style.GetFilter()) > 0 {
		return true
	}
	if v, ok := style.Get("will-change"); ok && v == "transform" {
		return true
	}
	return false
}

// needsShrinkToFit returns true if an element with auto inline-size should
// use shrink-to-fit sizing (CSS 2.1 §10.3.5). This applies to inline-block,
// floating, and absolutely positioned elements — NOT to regular block-level
// elements even if they establish a new formatting context.
// positionOrPropagateListMarker tries to claim a pending UnpositionedListMarker
// against a content child that has a baseline. Mirrors Blink's
// BlockLayoutAlgorithm::PositionOrPropagateListMarker
// (block_layout_algorithm.cc:3872-3924).
//
// contentBaseline is the content child's first baseline in the list item's
// CONTENT-box coordinates (childBlockOffset + childResult.Baseline);
// childBlockOffset is the child's block offset within the content box.
// Returns the amount the content child must be pushed down (>= 0, usually 0
// when the marker's font is no taller than the content's).
//
// If the child has no baseline the marker stays unpositioned for the next
// child (Blink: re-Set the marker on the builder and return).
func (bla *BlockLayoutAlgorithm) positionOrPropagateListMarker(
	child *PhysicalFragment, childResult *LayoutResult,
	childBlockOffset float64) float64 {
	marker := bla.containerBuilder.GetUnpositionedListMarker()
	if !marker.IsValid() {
		return 0
	}
	baseline, ok := marker.ContentAlignmentBaseline(child, childResult)
	if !ok {
		// No baseline on this child — keep the marker unpositioned and try the
		// next child (Blink leaves it set on the builder).
		return 0
	}
	markerResult := marker.Layout(bla.ctx, bla.space)
	if markerResult == nil {
		return 0
	}
	// baseline is the child fragment's first baseline RELATIVE TO THE CHILD
	// FRAGMENT (Blink's ContentAlignmentBaseline returns the line box ascent /
	// FirstBaseline, both fragment-relative). childBlockOffset is the child's
	// block offset within the list item's content box. AddToBox places the
	// marker at childBlockOffset + (baseline - markerAscent).
	contentPush := marker.AddToBox(bla.ctx, markerResult,
		baseline, childBlockOffset, bla.containerBuilder)
	if contentPush > 0 {
		// The marker's ascent is taller than the content's: Blink pushes the
		// content child down (*block_offset -= baseline_adjust). The content
		// child was already added to the builder, so re-offset it in place;
		// the marker was added at childBlockOffset (its block offset is correct
		// relative to the content's pre-push position, which is also where the
		// content's baseline now sits after the push).
		bla.containerBuilder.ShiftChildBlockOffset(child, contentPush)
	}
	bla.containerBuilder.ClearUnpositionedListMarker()
	return contentPush
}

// positionListMarkerWithoutLineBoxes places a still-pending marker when the
// list item produced no line boxes / no child with a baseline. The marker is
// top-aligned at block offset 0 and contributes to the intrinsic block size.
// Mirrors Blink's BlockLayoutAlgorithm::PositionListMarkerWithoutLineBoxes
// (block_layout_algorithm.cc:4001-4030 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :3932-3962 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). intrinsicBlockSize is updated in
// place — this MUST run before builder.SetIntrinsicBlockSize / SetSize so the
// marker's block-size contribution propagates. Reports whether it placed a
// marker: that resolves the list item's BFC block-offset, which the caller
// does.
func (bla *BlockLayoutAlgorithm) positionListMarkerWithoutLineBoxes(
	intrinsicBlockSize *float64) bool {
	marker := bla.containerBuilder.GetUnpositionedListMarker()
	if !marker.IsValid() {
		return false
	}
	markerResult := marker.Layout(bla.ctx, bla.space)
	if markerResult == nil {
		return false
	}
	marker.AddToBoxWithoutLineBoxes(bla.ctx, markerResult, bla.containerBuilder, intrinsicBlockSize)
	bla.containerBuilder.ClearUnpositionedListMarker()
	return true
}

// isAutoOrUnsetInline reports whether the style's inline-size property
// (`width` in horizontal writing modes, `height` in vertical) is `auto`,
// the empty string, or genuinely unset.
func isAutoOrUnsetInline(style *css.Style, wdm WritingDirectionMode) bool {
	if style == nil {
		return true
	}
	prop := "width"
	if wdm.IsVertical() {
		prop = "height"
	}
	v, ok := style.Get(prop)
	if !ok {
		return true
	}
	return v == "" || v == "auto"
}

func needsShrinkToFit(style *css.Style) bool {
	if style == nil {
		return false
	}
	d := style.GetDisplay()
	if d == css.DisplayInlineBlock || d == css.DisplayInlineFlex ||
		d == css.DisplayInlineGrid ||
		d == css.DisplayInlineTable || d == css.DisplayInlineListItem {
		return true
	}
	if style.IsFloating() {
		return true
	}
	pos := style.GetPosition()
	if pos == css.PositionAbsolute || pos == css.PositionFixed {
		return true
	}
	return false
}

// orthogonalFallbackSize returns the ICB size to use as the fallback
// inline-size for an orthogonal child, per CSS Writing Modes §10.3.2.
func orthogonalFallbackSize(childWDM WritingDirectionMode, ctx *LayoutContext) float64 {
	if childWDM.IsHorizontal() {
		return ctx.ViewportWidth
	}
	return ctx.ViewportHeight
}

// icbBlockSize returns the ICB (initial containing block) size in the
// parent's block direction. This is the upper bound for orthogonal child
// available inline-size.
func icbBlockSize(parentWDM WritingDirectionMode, ctx *LayoutContext) float64 {
	if parentWDM.IsHorizontal() {
		// HTB parent: block direction is vertical → ICB block = viewport height
		return ctx.ViewportHeight
	}
	// Vertical parent: block direction is horizontal → ICB block = viewport width
	return ctx.ViewportWidth
}

// explicitContentBlockSize is a box's definite content block size, from its
// initial border-box block size (Indefinite when auto) less its block border
// and padding, floored at 0.
func explicitContentBlockSize(borderBoxBlock, blockBorderPadding float64) (float64, bool) {
	if borderBoxBlock == Indefinite {
		return 0, false
	}
	return max(0, borderBoxBlock-blockBorderPadding), true
}

// orthogonalChildBlockSizes is what a block container gives its orthogonal
// children, the same in layout (block and inline children) and intrinsic
// sizing: the available block size an orthogonal child takes as its
// available inline size (§10.3.2: the container's definite block size, else
// its min/max or the nearest scroller, capped at the ICB; Blink's orthogonal
// fallback, SetOrthogonalFallbackInlineSizeIfNeeded, block_node.cc:1469 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the fallback block size its
// descendants inherit.
func orthogonalChildBlockSizes(ctx *LayoutContext, style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry, hasExplicitBlock bool, explicitBlockSize float64) (available, fallback float64) {
	// While columns are balanced their own block size is open, but not the
	// multicol container's, whose style and percentage size a column has
	// (SetOrthogonalFallbackInlineSize, space_utils.cc:33-80, and
	// CreateConstraintSpaceForBalancing, column_layout_algorithm.cc:
	// 1949-1968 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	if size := space.PercentageResolutionSize.BlockSize; !hasExplicitBlock && space.IsAnonymous && !size.IsIndefinite() {
		hasExplicitBlock, explicitBlockSize = true, size.Float64()
	}
	available = computeOrthogonalAvailableBlock(style, wdm, space, geom, ctx, hasExplicitBlock, explicitBlockSize)
	fallback = computeOrthogonalFallbackBlockForChildren(style, wdm, space, geom, ctx, hasExplicitBlock, explicitBlockSize)
	return available, fallback
}

// computeOrthogonalAvailableBlock computes the available block-size that
// should be used for orthogonal children per CSS Writing Modes §10.3.2.
//
// The algorithm considers:
//  1. If parent has definite height: use it, raised by min-height
//  2. If parent is a scroller with max-height: use max-height, raised by min-height
//  3. If parent has min-height (no overflow, no definite height): use min-height
//  4. Fall back to nearest ancestor scroller (via OrthogonalFallbackBlockSize) or ICB
//
// The result is capped at the ICB size.
func computeOrthogonalAvailableBlock(
	style *css.Style,
	wdm WritingDirectionMode,
	space ConstraintSpace,
	geom FragmentGeometry,
	ctx *LayoutContext,
	hasExplicitBlock bool,
	explicitBlockSize float64,
) float64 {
	icb := icbBlockSize(wdm, ctx)
	minBlock := ResolveMinBlockSize(style, wdm, space, geom).Float64()
	maxBlockLU, hasMax := ResolveMaxBlockSize(style, wdm, space, geom)
	maxBlock := maxBlockLU.Float64()
	isScroller := style.GetOverflowX() != css.OverflowVisible || style.GetOverflowY() != css.OverflowVisible

	if hasExplicitBlock {
		// Parent has definite height.
		// Apply min/max clamping per CSS 2.1 §10.4:
		// used = max(min-height, min(height, max-height))
		result := explicitBlockSize
		if hasMax && maxBlock < result {
			result = maxBlock
		}
		if minBlock > result {
			result = minBlock
		}
		return result
	}

	if isScroller {
		// Parent is a scroller (overflow != visible) without definite height.
		// Use max-height as the base constraint if available.
		var result float64
		if hasMax {
			result = maxBlock
		} else {
			result = icb
		}
		// Raise by min-height.
		if minBlock > result {
			result = minBlock
		}
		// Cap at ICB: the orthogonal child can't see more than the viewport.
		if result > icb {
			result = icb
		}
		return result
	}

	// Parent is not a scroller and has no definite height.
	// Per §7.3: use the tightest size constraint (max-height if present,
	// otherwise min-height), capped at ICB.
	if hasMax {
		result := maxBlock
		if minBlock > result {
			result = minBlock
		}
		if result > icb {
			result = icb
		}
		return result
	}
	if minBlock > 0 {
		result := minBlock
		if result > icb {
			result = icb
		}
		return result
	}

	// Fall back to ancestor scroller's constraint or ICB.
	if space.OrthogonalFallbackBlockSize > 0 {
		result := space.OrthogonalFallbackBlockSize
		if result > icb {
			result = icb
		}
		return result
	}

	return icb
}

// computeOrthogonalFallbackBlockForChildren computes the
// OrthogonalFallbackBlockSize value to propagate to children's constraint
// spaces. Per CSS Writing Modes §10.3.2, the nearest ancestor scroller
// (overflow != visible) with a constrained block-size overrides the ICB
// fallback for orthogonal descendants.
func computeOrthogonalFallbackBlockForChildren(
	style *css.Style,
	wdm WritingDirectionMode,
	space ConstraintSpace,
	geom FragmentGeometry,
	ctx *LayoutContext,
	hasExplicitBlock bool,
	explicitBlockSize float64,
) float64 {
	isScroller := style.GetOverflowX() != css.OverflowVisible || style.GetOverflowY() != css.OverflowVisible

	if isScroller {
		// This element is a scroller. Compute its effective block-size
		// constraint and propagate it to descendants.
		minBlock := ResolveMinBlockSize(style, wdm, space, geom).Float64()
		maxBlockLU, hasMax := ResolveMaxBlockSize(style, wdm, space, geom)
		maxBlock := maxBlockLU.Float64()
		icb := icbBlockSize(wdm, ctx)

		var result float64
		if hasExplicitBlock {
			result = explicitBlockSize
		} else if hasMax {
			result = maxBlock
		} else {
			result = icb
		}
		// Apply min-height.
		if minBlock > result {
			result = minBlock
		}
		// Cap at ICB.
		if result > icb {
			result = icb
		}
		return result
	}

	// Not a scroller: inherit the ancestor's fallback unchanged.
	return space.OrthogonalFallbackBlockSize
}

// setupSpaceBuilderForFragmentation copies this block's fragmentation context
// into a child's constraint-space builder at the given fragmentainer offset,
// with the capacity left to children (SetupSpaceBuilderForFragmentation,
// fragmentation_utils.cc:379-397 @ a9f50e522efa).
func (bla *BlockLayoutAlgorithm) setupSpaceBuilderForFragmentation(b *ConstraintSpaceBuilder, fragmentainerOffset float64) {
	SetupSpaceBuilderForFragmentationFromBuilder(bla.containerBuilder, fragmentainerOffset, bla.fragmentainerCapacityForChildren(), b)
}

// fragmentainerCapacityForChildren is the fragmentainer block-size available
// to this block's children: cloned box decorations shrink it, and it is never
// less than 1px; Indefinite when unknown. Mirrors Blink's
// LayoutAlgorithm::FragmentainerCapacityForChildren() (layout_algorithm.h:
// 160-162 @ a9f50e522efa).
func (bla *BlockLayoutAlgorithm) fragmentainerCapacityForChildren() float64 {
	return FragmentainerCapacity(bla.containerBuilder, true)
}

// hasLineEvenIfEmpty reports whether node, without a child, still has the
// height of a line. Mirrors HasLineEvenIfEmpty (core/layout/
// block_layout_algorithm.cc:51-99) over LayoutBlock::HasLineIfEmpty
// (layout_block.cc:361-368), both @ feb46ee808abee961e9321277b70b55697d3f8ad.
// Not ported: root editable elements, and a node whose inline children are
// all out of flow, which an input button or inner editor cannot have.
func hasLineEvenIfEmpty(node *LayoutInputNode, style *css.Style) bool {
	return len(node.children) == 0 && style.HasLineIfEmpty()
}

// emptyLineBlockSize is the block-size of the line hasLineEvenIfEmpty speaks
// of, which only a first fragment has. Mirrors BlockNode::EmptyLineBlockSize
// (core/layout/block_node.cc:1231-1237 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func emptyLineBlockSize(style *css.Style, breakToken *BlockBreakToken) float64 {
	if breakToken.IsBreakInside() {
		return 0
	}
	return style.GetLineHeight()
}

// baselineForEmptyLine is that line's baseline, from the content edge that is
// borderPaddingBlockStart into the box. The offset in the border box is a
// whole number. Mirrors BlockLayoutAlgorithm::BaselineForEmptyLine
// (core/layout/block_layout_algorithm.cc:3743-3761 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Unlike a line's
// (leadingAscentDescent), its half-leading is not rounded to a whole number.
func baselineForEmptyLine(style *css.Style, wdm WritingDirectionMode, fonts text.FontConfig, borderPaddingBlockStart float64) float64 {
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	ascent, descent := blockAscentDescent(fontSize, resolvePrimaryFontPath(style, fonts), fonts.Registry, wdm, wdm.UsesCentralBaselineWithStyle(style))
	leading := layoutunit.FromFloat64Trunc((style.GetLineHeight() - (ascent + descent)) / 2).Float64()
	return math.Trunc(borderPaddingBlockStart+ascent+leading) - borderPaddingBlockStart
}
