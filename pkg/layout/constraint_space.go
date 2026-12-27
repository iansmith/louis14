package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
)

// ConstraintSpace is the immutable input from parent to child during layout.
// It carries all constraints in the CHILD's writing mode — the parent handles
// the conversion when constructing it.
//
// Ported from Blink's ConstraintSpace (constraint_space.h).
type ConstraintSpace struct {
	// AvailableSize is the space available for the child's margin box,
	// in the child's logical coordinates.
	// InlineSize is always definite. BlockSize may be Indefinite.
	AvailableSize geometry.LogicalSize

	// PercentageResolutionSize is the size used for resolving percentage lengths.
	// Typically the containing block's content size in the child's writing mode.
	PercentageResolutionSize geometry.LogicalSize

	// ReplacedChildPercentageResolutionBlockSize, when
	// HasReplacedChildPercentageResolutionBlockSize, is the block size the
	// replaced children of this space's inline content (or anonymous
	// block) resolve percentages against, where it differs from
	// PercentageResolutionSize's: a fixed-height table cell's height.
	// Mirrors Blink's ConstraintSpace::
	// ReplacedChildPercentageResolutionBlockSize (constraint_space.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	ReplacedChildPercentageResolutionBlockSize    float64
	HasReplacedChildPercentageResolutionBlockSize bool

	// WritingDirection is the child's writing direction mode.
	WritingDirection WritingDirectionMode

	// IsNewFormattingContext is true if this child establishes a new BFC.
	// When true, the child gets a fresh ExclusionSpace and margins don't
	// collapse across the boundary.
	IsNewFormattingContext bool

	// IsOrthogonalWritingModeRoot is true when the child has a different
	// inline axis than the parent. This is set automatically by the builder.
	IsOrthogonalWritingModeRoot bool

	// IsFixedInlineSize is true when the inline-size is predetermined
	// (e.g., from an explicit CSS width in HTB). The layout algorithm
	// should use AvailableSize.InlineSize as the exact content inline-size.
	IsFixedInlineSize bool

	// IsFixedBlockSize is true when the block-size is predetermined.
	IsFixedBlockSize bool

	// ExclusionSpace tracks floats that the child must flow around.
	// Nil means no floats to avoid (or new BFC).
	ExclusionSpace *ExclusionSpace

	// BfcBlockOffset is this child's block-start position relative to the
	// BFC origin. Non-BFC children use this to translate local block offsets
	// to BFC-relative coordinates when querying the ExclusionSpace.
	// Mirrors Blink's BfcOffset concept.
	BfcBlockOffset layoutunit.LayoutUnit

	// BfcInlineOffset is this child's content-area inline-start position
	// relative to the BFC origin. Non-BFC children use this to translate
	// float exclusion inline offsets to local coordinates when computing
	// line box positions. Per CSS 2.1 §9.5, non-BFC block boxes flow as
	// if floats don't exist, but their line boxes shorten around floats.
	BfcInlineOffset layoutunit.LayoutUnit

	// BfcContainerInlineSize is the BFC container's content inline-size.
	// Used by non-BFC children to correctly query the ExclusionSpace
	// with the BFC's inline-size rather than the child's own inline-size.
	BfcContainerInlineSize layoutunit.LayoutUnit

	// IsInsideFlexibleBox is true when this child is a direct flex item.
	// Used by §4.5 to compute the automatic minimum size (min-content instead of 0
	// for min-width:auto), and by ResolveBlockSize to suppress percentage resolution
	// on the first layout pass before the cross-size is determined.
	IsInsideFlexibleBox bool

	// InlineAutoBehavior and BlockAutoBehavior are the behaviours of an
	// auto inline-size and block-size: stretch to the available space or
	// fit-content. The parent decides them; both start at fit-content.
	// Mirrors Blink's ConstraintSpace::InlineAutoBehavior / BlockAutoBehavior
	// (constraint_space.h:462-468 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// CalculateInitialFragmentGeometry reads InlineAutoBehavior for a
	// parallel box and BlockAutoBehavior for may_apply_aspect_ratio only;
	// an auto block-size is not stretched from it (parents fix the
	// block-size instead).
	InlineAutoBehavior AutoSizeBehavior
	BlockAutoBehavior  AutoSizeBehavior

	// IsAnonymous marks a space whose fragment is anonymous, such as a
	// column of a multicol: its inline-size is the available inline-size,
	// its block-size is its content's, and its children see its available
	// and percentage-resolution block-sizes. Mirrors Blink's
	// ConstraintSpace::IsAnonymous (constraint_space.h:398-401 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	IsAnonymous bool

	// IsFixedBlockSizeIndefinite is true when IsFixedBlockSize is true but the
	// block-size comes from the first-pass flex layout rather than a real definite size.
	// Children should treat percentage block-sizes as auto (resolve to 0) on this pass.
	IsFixedBlockSizeIndefinite bool

	// IsBlockSizeOverride is true when the parent algorithm (e.g., flex) has
	// determined the block-size and it should take priority over the child's
	// explicit CSS block-size property. Per CSS Flexbox §9.5, the flex-resolved
	// main size IS the item's used main size. This bypasses
	// CalculateInitialFragmentGeometry's ResolveBlockSize call, which matters
	// for sideways-lr items where the CSS block property is 'width'.
	//
	// Mirrors Blink's ConstraintSpace::IsBlockSizeOverride flag.
	IsBlockSizeOverride bool

	// IsRestrictedBlockSizeTableCell: this table cell's block size is
	// restricted (its table has a specified block size, or it has a fixed
	// one). Mirrors ConstraintSpace::IsRestrictedBlockSizeTableCell
	// (constraint_space.h:622-626 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	IsRestrictedBlockSizeTableCell bool

	// IsRestrictedBlockSizeTableCellChild: this box is a scrollable
	// percentage-sized child of a restricted table cell, sized to its min
	// block size. Mirrors ConstraintSpace::
	// IsRestrictedBlockSizeTableCellChild (constraint_space.h:481).
	IsRestrictedBlockSizeTableCellChild bool

	// TableCellAlignmentBaseline is the row baseline a baseline-aligned
	// table cell aligns its content to, when HasTableCellAlignmentBaseline.
	// Mirrors ConstraintSpace::TableCellAlignmentBaseline (constraint_space.h
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	TableCellAlignmentBaseline    float64
	HasTableCellAlignmentBaseline bool

	// IsContentSuggestionLayout is true when this layout is performed for §4.5
	// content size suggestion. The element's own explicit CSS block-size must
	// be ignored — only content determines the block-size.
	IsContentSuggestionLayout bool

	// BaselineAlgorithm selects how the box computes its baselines:
	// BaselineAlgorithmTypeInlineBlock when it is laid out for an
	// inline-block's baseline, which tables do not contribute to. Mirrors
	// ConstraintSpace::GetBaselineAlgorithmType (constraint_space.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	BaselineAlgorithm BaselineAlgorithmType

	// OrthogonalFallbackInlineSize is the ICB size used when an orthogonal
	// child would otherwise get Indefinite as its available inline-size.
	// Per CSS Writing Modes §10.3.2, when the parent's block-size is indefinite,
	// an orthogonal child falls back to the ICB size.
	OrthogonalFallbackInlineSize float64

	// OrthogonalFallbackBlockSize is the block-size from the nearest ancestor
	// scroller (overflow != visible) that has a constrained block-size. Per CSS
	// Writing Modes §10.3.2, when the parent's block-size is indefinite, an
	// orthogonal child's available inline-size is determined by walking up the
	// ancestor chain to find the nearest scroller with a definite block-size.
	// This field propagates that value down the constraint space chain.
	// A value of 0 means no scroller ancestor was found (use ICB fallback).
	OrthogonalFallbackBlockSize float64

	// OrthogonalAvailableBlock is the pre-resolved available block-size that
	// orthogonal children of the inline formatting context should use as their
	// (axis-swapped) inline-size. It is computed by the parent block layout
	// via computeOrthogonalAvailableBlock (§10.3.2 ancestor walk with ICB cap),
	// and propagated into the line breaker's space so handleAtomicInline gives
	// orthogonal atomic-inline roots the same available block-size as the
	// block-child path (block_layout.go:368-370). Zero means "use the
	// constraint space's AvailableSize.BlockSize" (parallel child default).
	OrthogonalAvailableBlock float64
	// HasOrthogonalAvailableBlock: OrthogonalAvailableBlock is set, a
	// definite 0 included. layoutInlineChildren sets both on its line space
	// from orthogonalChildBlockSizes.
	HasOrthogonalAvailableBlock bool

	// PercentageResolutionInlineSize is the containing block's inline-size
	// used for resolving percentage margins and padding (CSS 2.1 §8.3, §8.4).
	// Unlike PercentageResolutionSize, this value is NEVER axis-swapped for
	// orthogonal children — it always stores the CB's inline-size in the
	// parent's coordinate system. CSS Writing Modes 3 §7.2 clarifies that
	// percentage margins/padding always resolve against the CB's inline-size.
	PercentageResolutionInlineSize float64

	// IsRootElement is true when this constraint space is for the document root element.
	// Used to identify the root for OOF resolution (absolute/fixed positioning against
	// the ICB): louis14 has no LayoutView fragment, so the root stands in for it.
	IsRootElement bool

	// --- Fragmentation ---

	// HasBlockFragmentation is true inside a fragmentation context (multicol, print).
	// When false (the default), block layout behavior is unchanged.
	HasBlockFragmentation bool

	// FragmentainerBlockSize is the block-size of the current fragmentainer
	// (column height). Indefinite if unconstrained.
	FragmentainerBlockSize float64

	// FragmentainerOffset is the block offset from fragmentainer start to
	// this constraint space's start. Used to compute remaining space.
	FragmentainerOffset float64

	// IsAtFragmentainerStart is true when this space's block-start edge is at
	// (or before) the start of the fragmentainer — set when FragmentainerOffset
	// <= 0, and for floats when the block-start margin edge is (float margins
	// are unbreakable, so a positive margin does not move a float off the
	// start). Mirrors Blink's ConstraintSpace::IsAtFragmentainerStart
	// (constraint_space.h:349-357 @ a9f50e522efa).
	IsAtFragmentainerStart bool

	// BlockFragmentationType distinguishes column vs page fragmentation.
	BlockFragmentationType FragmentationType

	// PropagateChildBreakValues is the bit read by
	// ShouldPropagateChildBreakValues. Mirrors Blink's
	// ConstraintSpace::RareData::propagate_child_break_values
	// (constraint_space.h:918 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
	// set through ConstraintSpaceBuilder::SetShouldPropagateChildBreakValues.
	PropagateChildBreakValues bool

	// RequiresContentBeforeBreaking: the parent's builder still required
	// content before breaking when this child was laid out (a node that must
	// stay in the current fragmentainer, with nothing placed yet), so the
	// child's first piece of content stays too. Mirrors Blink's
	// ConstraintSpace::RequiresContentBeforeBreaking (constraint_space.h:
	// 556-558 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), set by
	// SetupSpaceBuilderForFragmentation.
	RequiresContentBeforeBreaking bool

	// BreakToken is the incoming break token for resuming layout.
	BreakToken *BlockBreakToken

	// IsInitialColumnBalancingPass is true during the special measurement pass
	// that determines balanced column height. Content must flow freely (no
	// available block-size constraint) so that total block-size can be tallied.
	// Mirrors Blink's ConstraintSpace::IsInitialColumnBalancingPass().
	IsInitialColumnBalancingPass bool

	// IsInsideBalancedColumns is true when this space is inside a balanced
	// column context. Used for nested multicol: inner columns should also
	// balance, and shortage propagates outward to the outer column algorithm.
	// Mirrors Blink's ConstraintSpace::IsInsideBalancedColumns().
	IsInsideBalancedColumns bool

	// ColumnSpannerDescendantsBlocked is true when some ancestor between this
	// element and the multicol container would prevent column-span:all from
	// being valid. Mirrors Blink's ShouldPreventColumnSpannerDescendants()
	// check propagated via constraint space so we don't need parent pointers.
	// Set by BlockLayoutAlgorithm when the current block creates a new BFC,
	// is a non-block-flow element, or has a transform.
	ColumnSpannerDescendantsBlocked bool

	// ColumnSpannerPath is the rest of the path to a column spanner found
	// by the enclosing multicol's balancing pass, when this node is on it:
	// its Box is the child of this node that leads to the spanner. Nil when
	// this node is not on a spanner path. Blink carries it in
	// LayoutAlgorithmParams::column_spanner_path and steps it down with
	// FollowColumnSpannerPath (fragmentation_utils.h:560-570 @
	// a9f50e522efa); louis14 has no params struct, so it rides on the space.
	ColumnSpannerPath *ColumnSpannerPath

	// EarlyBreak is the predetermined breakpoint in or before this node's
	// children: the parent re-lays out to break earlier and the break goes
	// inside this node (EnterEarlyBreakInChild). Blink carries it in
	// LayoutAlgorithmParams::early_break (layout_algorithm.h:37 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, set by LayoutBlockChild,
	// block_layout_algorithm.cc:109-122); louis14 has no params struct, so
	// it rides on the space like ColumnSpannerPath.
	EarlyBreak *EarlyBreak

	// IsPastBreak is true when there is a preceding break in the current
	// fragmentainer (typically in a parallel flow), so a column spanner
	// found now must wait until the fragmentainers before it are done.
	// Mirrors Blink's ConstraintSpace::IsPastBreak (constraint_space.h:578-580
	// @ a9f50e522efa).
	IsPastBreak bool

	// MinBreakAppeal is the lowest break appeal that is acceptable in this
	// fragmentation context. Read by CalculateBreakAppealBefore +
	// IsBreakableAtStartOfResumedContainer; defaults to LastResort (any break
	// is acceptable). Mirrors Blink's ConstraintSpace::MinBreakAppeal().
	MinBreakAppeal BreakAppeal

	// ShouldIgnoreForcedBreaks is set on inner constraint spaces where forced
	// breaks should NOT trigger fragmentainer breaks (e.g. inside a row of an
	// inline-table layout). Mirrors Blink's
	// ConstraintSpace::ShouldIgnoreForcedBreaks().
	ShouldIgnoreForcedBreaks bool

	// IsInsideBreakAvoid: an ancestor in this fragmentation context has
	// break-inside:avoid. Mirrors Blink's ConstraintSpace::IsInsideBreakAvoid
	// (constraint_space.h:375-377 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
	// set by SetupSpaceBuilderForFragmentation. Its Blink reader, the
	// break-inside:avoid root space-shortage reset in ToBoxFragment
	// (box_fragment_builder.cc:713-740), is not ported yet.
	IsInsideBreakAvoid bool

	// IsBlockFragmentationForcedOff is set on a node that participates in
	// block fragmentation but was relaid out with fragmentation disabled
	// because it clips block-axis overflow (CloneWithoutFragmentation).
	// Mirrors Blink's ConstraintSpace::IsBlockFragmentationForcedOff
	// (constraint_space.h:501-505 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	IsBlockFragmentationForcedOff bool

	// --- Tables (single-pass sizing) ---

	// TableSectionData carries the immutable, finalized row/section
	// sizing vector from the table algorithm into its section and row
	// sub-spaces. Nil outside of a table subtree. Mirrors Blink's
	// ConstraintSpace::TableSectionData() which returns the threaded
	// TableConstraintSpaceData pointer.
	//
	// Populated by refactor-b checkpoint 2+; the legacy build-then-mutate
	// table path ignores this field.
	TableSectionData *TableConstraintSpaceData

	// TableSectionIndex is the index of the current section within
	// TableSectionData.Sections, or -1 when not layout-ing a section.
	// Mirrors Blink's TableSectionIndex accessor.
	TableSectionIndex int

	// GridLayoutSubtree is set for a subgrid: its node of the sizing tree of
	// the grid it takes tracks from. Mirrors ConstraintSpace::
	// GetGridLayoutSubtree (constraint_space.h:797-799 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	GridLayoutSubtree *gridLayoutSubtree

	// IgnoreMarginsForStretch are the sides whose margins a `stretch` size
	// does not take off the available size. Mirrors ConstraintSpace::
	// IgnoreMarginsForStretch (constraint_space.h:805-810 @
	// feb46ee808abee961e9321277b70b55697d3f8ad), which block layout sets on
	// the block sides where the child's margin may collapse with its parent's.
	//
	// It has a second use here. Several of louis14's parents (block layout for
	// an in-flow box, grid, out-of-flow layout) hand a child an available size
	// its margins are already taken off, where Blink's hand it the whole one;
	// they set the sides they took off, so that no margin counts twice.
	IgnoreMarginsForStretch geometry.LogicalBoxSides

	// LineClampData is the line clamping that a block goes on with from the
	// clamped box around it. Mirrors ConstraintSpace::GetLineClampData.
	LineClampData lineClampData
}

// AutoSizeBehavior is the behaviour of the 'auto' keyword on a main size.
// Mirrors Blink's AutoSizeBehavior (constraint_space.h:69-81 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), in Blink's order: the zero
// value is fit-content, so a ConstraintSpace struct literal is fit-content
// while NewConstraintSpaceBuilder defaults to stretch (see there).
type AutoSizeBehavior uint8

const (
	// AutoSizeBehaviorFitContent shrinks to fit within the available space
	// (kFitContent).
	AutoSizeBehaviorFitContent AutoSizeBehavior = iota
	// AutoSizeBehaviorStretchImplicit stretches to the available space — a
	// "weak" stretch an aspect-ratio with a definite opposite size may
	// override (kStretchImplicit).
	AutoSizeBehaviorStretchImplicit
	// AutoSizeBehaviorStretchExplicit always stretches to the available
	// space, even with an aspect-ratio (kStretchExplicit).
	AutoSizeBehaviorStretchExplicit
)

// FragmentationType distinguishes types of block fragmentation.
type FragmentationType int

const (
	FragmentNone FragmentationType = iota
	FragmentColumn
	FragmentPage
)

// Indefinite is the sentinel value for an unconstrained block-size.
// Matches Blink's kIndefiniteSize.
const Indefinite float64 = -1

// Direction returns the space's text direction. Mirrors
// ConstraintSpace::Direction (constraint_space.h:157 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (cs ConstraintSpace) Direction() css.Direction {
	return cs.WritingDirection.Direction()
}

// IsBlockSizeIndefinite returns true if the block-size is unconstrained.
// Mirrors Blink's ConstraintSpace::IsBlockSizeIndefinite() which checks
// PercentageResolutionSize.BlockSize, not AvailableSize.BlockSize.
// These are separate concepts: AvailableSize governs layout space,
// PercentageResolutionSize governs percentage-based child resolution.
func (cs ConstraintSpace) IsBlockSizeIndefinite() bool {
	return cs.PercentageResolutionSize.BlockSize.Float64() < 0
}

// HasKnownFragmentainerBlockSize reports whether the fragmentainer
// block-size is known: in a fragmentation context, outside the initial column
// balancing pass. Mirrors Blink's ConstraintSpace::
// HasKnownFragmentainerBlockSize (constraint_space.h:327-334 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink DCHECKs a definite size
// there; louis14 also leaves it Indefinite for an auto-height multicol row
// with no content (createConstraintSpaceForColumn), so that reads as unknown.
func (cs ConstraintSpace) HasKnownFragmentainerBlockSize() bool {
	return cs.HasBlockFragmentation && !cs.IsInitialColumnBalancingPass &&
		cs.FragmentainerBlockSize != Indefinite
}

// ShouldPropagateChildBreakValues reports whether a box laid out in this
// space propagates its children's break-before / break-after values up
// through LayoutResult.InitialBreakBefore / FinalBreakAfter. Mirrors Blink's
// ConstraintSpace::ShouldPropagateChildBreakValues (constraint_space.h:618-620
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a dedicated bit, set in
// SetupSpaceBuilderForFragmentation (fragmentation_utils.cc:346; left unset
// for monolithic children, :336-338), CreateConstraintSpaceForFragmentainer
// (:1391; louis14 createConstraintSpaceForColumn) and the column-balancing
// space (column_layout_algorithm.cc:1850).
func (cs ConstraintSpace) ShouldPropagateChildBreakValues() bool {
	return cs.PropagateChildBreakValues
}

// CloneWithoutFragmentation returns a copy of this fragmentation space with
// block fragmentation disabled and IsBlockFragmentationForcedOff set; the
// rest of the fragmentation fields are kept, since as far as input is
// concerned the node still takes part in fragmentation. Mirrors Blink's
// ConstraintSpace::CloneWithoutFragmentation (constraint_space.h:143-153 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (cs ConstraintSpace) CloneWithoutFragmentation() ConstraintSpace {
	cs.HasBlockFragmentation = false
	cs.BlockFragmentationType = FragmentNone
	cs.IsBlockFragmentationForcedOff = true
	return cs
}

// ConstraintSpaceBuilder constructs a ConstraintSpace for a child element.
// It handles the writing-mode conversion automatically: when the child has
// an orthogonal writing mode, inline/block axes are swapped.
//
// Ported from Blink's ConstraintSpaceBuilder (constraint_space_builder.h).
type ConstraintSpaceBuilder struct {
	parentWDM WritingDirectionMode
	childWDM  WritingDirectionMode
	parallel  bool // true if parent and child share the same inline axis

	space ConstraintSpace
}

// NewConstraintSpaceBuilder creates a builder for constructing a child's
// ConstraintSpace. The parent's writing direction and the child's writing
// direction are used to determine if axes need swapping.
func NewConstraintSpaceBuilder(parentWDM, childWDM WritingDirectionMode, isNewFC bool) *ConstraintSpaceBuilder {
	b := &ConstraintSpaceBuilder{
		parentWDM: parentWDM,
		childWDM:  childWDM,
		parallel:  !parentWDM.IsOrthogonalTo(childWDM),
	}
	b.space.WritingDirection = childWDM
	b.space.IsNewFormattingContext = isNewFC
	b.space.IsOrthogonalWritingModeRoot = !b.parallel
	// PercentageResolutionSize.BlockSize defaults to Indefinite so that
	// IsBlockSizeIndefinite() returns true until a definite percentage
	// resolution basis is explicitly configured. Mirrors Blink's
	// ConstraintSpaceBuilder default.
	b.space.PercentageResolutionSize = geometry.LogicalSize{
		BlockSize: layoutunit.IndefiniteSize,
	}
	// InlineAutoBehavior and BlockAutoBehavior keep their zero value,
	// fit-content, as Blink's builder does (constraint_space.h:1619-1621 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a stretching parent sets
	// them.
	// Default to "not inside a table section". Table layout calls
	// SetTableSectionIndex explicitly when threading sizing data.
	b.space.TableSectionIndex = -1
	return b
}

// SetAvailableSize sets the available size for the child.
// The size is in the PARENT's logical coordinates — the builder swaps
// inline/block when the child is orthogonal.
func (b *ConstraintSpaceBuilder) SetAvailableSize(size LogicalSize) *ConstraintSpaceBuilder {
	if b.parallel {
		b.space.AvailableSize = oldLogicalToGeom(size)
	} else {
		// Orthogonal: parent's inline becomes child's block, and vice versa.
		swapped := LogicalSize{
			InlineSize: size.BlockSize,
			BlockSize:  size.InlineSize,
		}
		// If parent's block-size was indefinite, the child's inline-size
		// becomes indefinite. Fall back to the ICB size per §10.3.2.
		if swapped.InlineSize == Indefinite &&
			b.space.OrthogonalFallbackInlineSize > 0 {
			swapped.InlineSize = b.space.OrthogonalFallbackInlineSize
		}
		b.space.AvailableSize = oldLogicalToGeom(swapped)
	}
	return b
}

// SetPercentageResolutionSize sets the percentage resolution base.
// The size is in the PARENT's logical coordinates.
func (b *ConstraintSpaceBuilder) SetPercentageResolutionSize(size LogicalSize) *ConstraintSpaceBuilder {
	if b.parallel {
		b.space.PercentageResolutionSize = oldLogicalToGeom(size)
	} else {
		b.space.PercentageResolutionSize = oldLogicalToGeom(LogicalSize{
			InlineSize: size.BlockSize,
			BlockSize:  size.InlineSize,
		})
	}
	return b
}

// SetReplacedChildPercentageResolutionBlockSize sets the block size the
// space's replaced children resolve percentages against
// (ConstraintSpaceBuilder::SetReplacedChildPercentageResolutionSize,
// constraint_space_builder.h:127-147 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which is parallel-only).
func (b *ConstraintSpaceBuilder) SetReplacedChildPercentageResolutionBlockSize(blockSize float64) *ConstraintSpaceBuilder {
	if b.parallel {
		b.space.ReplacedChildPercentageResolutionBlockSize = blockSize
		b.space.HasReplacedChildPercentageResolutionBlockSize = true
	}
	return b
}

// ReplacedChildPercentageResolutionSize is the percentage resolution size
// of the space's replaced children: PercentageResolutionSize with the
// replaced block size when one is set (ConstraintSpace::
// ReplacedChildPercentageResolutionSize).
func (s ConstraintSpace) ReplacedChildPercentageResolutionSize() geometry.LogicalSize {
	size := s.PercentageResolutionSize
	if s.HasReplacedChildPercentageResolutionBlockSize {
		size.BlockSize = layoutunit.FromFloat64Round(s.ReplacedChildPercentageResolutionBlockSize)
	}
	return size
}

// SetIsFixedInlineSize marks the inline-size as predetermined.
// For orthogonal children, "inline" from the parent's perspective becomes
// the child's block axis, so this sets IsFixedBlockSize in the child's space.
func (b *ConstraintSpaceBuilder) SetIsFixedInlineSize(fixed bool) *ConstraintSpaceBuilder {
	if b.parallel {
		b.space.IsFixedInlineSize = fixed
	} else {
		// Orthogonal: parent's inline axis = child's block axis.
		b.space.IsFixedBlockSize = fixed
	}
	return b
}

// SetIsFixedBlockSize marks the block-size as predetermined.
// For orthogonal children, "block" from the parent's perspective becomes
// the child's inline axis, so this sets IsFixedInlineSize in the child's space.
func (b *ConstraintSpaceBuilder) SetIsFixedBlockSize(fixed bool) *ConstraintSpaceBuilder {
	if b.parallel {
		b.space.IsFixedBlockSize = fixed
	} else {
		// Orthogonal: parent's block axis = child's inline axis.
		b.space.IsFixedInlineSize = fixed
	}
	return b
}

// SetExclusionSpace sets the float exclusion space.
// For new formatting contexts, this should be nil (fresh exclusion space).
func (b *ConstraintSpaceBuilder) SetExclusionSpace(es *ExclusionSpace) *ConstraintSpaceBuilder {
	if !b.space.IsNewFormattingContext {
		b.space.ExclusionSpace = es
	}
	return b
}

// SetBfcBlockOffset sets the child's block-start position relative to the
// BFC origin. Used by non-BFC children to correctly query the ExclusionSpace.
func (b *ConstraintSpaceBuilder) SetBfcBlockOffset(v layoutunit.LayoutUnit) *ConstraintSpaceBuilder {
	b.space.BfcBlockOffset = v
	return b
}

// SetBfcInlineOffset sets the child's content-area inline-start position
// relative to the BFC origin. Used by non-BFC children for float-line
// interaction in the inline layout.
func (b *ConstraintSpaceBuilder) SetBfcInlineOffset(v layoutunit.LayoutUnit) *ConstraintSpaceBuilder {
	b.space.BfcInlineOffset = v
	return b
}

// SetBfcContainerInlineSize sets the BFC container's content inline-size.
// Used by non-BFC children to correctly query the ExclusionSpace.
func (b *ConstraintSpaceBuilder) SetBfcContainerInlineSize(v layoutunit.LayoutUnit) *ConstraintSpaceBuilder {
	b.space.BfcContainerInlineSize = v
	return b
}

// SetIsInsideFlexibleBox marks the child as a direct flex item.
func (b *ConstraintSpaceBuilder) SetIsInsideFlexibleBox(v bool) *ConstraintSpaceBuilder {
	b.space.IsInsideFlexibleBox = v
	return b
}

// SetInlineAutoBehavior sets the behaviour of an auto size along the
// parent's inline axis: the child's inline axis, or its block axis when it
// is orthogonal. Mirrors Blink's ConstraintSpaceBuilder::SetInlineAutoBehavior
// (constraint_space_builder.h:272-280 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *ConstraintSpaceBuilder) SetInlineAutoBehavior(v AutoSizeBehavior) *ConstraintSpaceBuilder {
	if b.parallel {
		b.space.InlineAutoBehavior = v
	} else {
		b.space.BlockAutoBehavior = v
	}
	return b
}

// SetBlockAutoBehavior sets the behaviour of an auto size along the
// parent's block axis. Mirrors Blink's
// ConstraintSpaceBuilder::SetBlockAutoBehavior
// (constraint_space_builder.h:282-290 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *ConstraintSpaceBuilder) SetBlockAutoBehavior(v AutoSizeBehavior) *ConstraintSpaceBuilder {
	if b.parallel {
		b.space.BlockAutoBehavior = v
	} else {
		b.space.InlineAutoBehavior = v
	}
	return b
}

// SetIgnoreMarginsForStretch sets the sides, logical in the parent's writing
// direction, whose margins `stretch` leaves alone. Mirrors Blink's
// ConstraintSpaceBuilder::SetIgnoreMarginsForStretch
// (constraint_space_builder.h:415-431 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (b *ConstraintSpaceBuilder) SetIgnoreMarginsForStretch(sides geometry.LogicalBoxSides) *ConstraintSpaceBuilder {
	b.space.IgnoreMarginsForStretch = sides.ToPhysical(b.parentWDM.toGeom()).ToLogical(b.childWDM.toGeom())
	return b
}

// SetIsAnonymous marks the space anonymous. Mirrors Blink's
// ConstraintSpaceBuilder::SetIsAnonymous (constraint_space_builder.h:377 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *ConstraintSpaceBuilder) SetIsAnonymous(v bool) *ConstraintSpaceBuilder {
	b.space.IsAnonymous = v
	return b
}

// SetIsFixedBlockSizeIndefinite marks this as a first-pass flex layout where
// the block-size is nominally fixed but children should treat % block-sizes as auto.
func (b *ConstraintSpaceBuilder) SetIsFixedBlockSizeIndefinite(v bool) *ConstraintSpaceBuilder {
	b.space.IsFixedBlockSizeIndefinite = v
	return b
}

// SetIsBlockSizeOverride marks the fixed block-size as authoritative,
// overriding the child's own CSS block-size property. Used by flex column
// layout where the flex-resolved main size IS the used main size (§9.5).
// When true, CalculateInitialFragmentGeometry uses AvailableSize.BlockSize
// directly as the border-box block-size instead of re-deriving it from CSS.
//
// Mirrors Blink's ConstraintSpaceBuilder::SetIsBlockSizeOverride.
func (b *ConstraintSpaceBuilder) SetIsBlockSizeOverride(v bool) *ConstraintSpaceBuilder {
	b.space.IsBlockSizeOverride = v
	return b
}

// SetIsRestrictedBlockSizeTableCell mirrors ConstraintSpaceBuilder::
// SetIsRestrictedBlockSizeTableCell (constraint_space_builder.h:363 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *ConstraintSpaceBuilder) SetIsRestrictedBlockSizeTableCell(v bool) *ConstraintSpaceBuilder {
	b.space.IsRestrictedBlockSizeTableCell = v
	return b
}

// SetTableCellAlignmentBaseline mirrors ConstraintSpaceBuilder::
// SetTableCellAlignmentBaseline (constraint_space_builder.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *ConstraintSpaceBuilder) SetTableCellAlignmentBaseline(v float64) *ConstraintSpaceBuilder {
	b.space.TableCellAlignmentBaseline, b.space.HasTableCellAlignmentBaseline = v, true
	return b
}

// SetIsRestrictedBlockSizeTableCellChild mirrors ConstraintSpaceBuilder::
// SetIsRestrictedBlockSizeTableCellChild (constraint_space_builder.h:518).
func (b *ConstraintSpaceBuilder) SetIsRestrictedBlockSizeTableCellChild() *ConstraintSpaceBuilder {
	b.space.IsRestrictedBlockSizeTableCellChild = true
	return b
}

// BaselineAlgorithmType mirrors Blink's BaselineAlgorithmType
// (constraint_space.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type BaselineAlgorithmType uint8

const (
	// BaselineAlgorithmTypeDefault computes the first and last baselines.
	BaselineAlgorithmTypeDefault BaselineAlgorithmType = iota
	// BaselineAlgorithmTypeInlineBlock computes the baseline of an
	// inline-block (atomic inline).
	BaselineAlgorithmTypeInlineBlock
)

// SetBaselineAlgorithmType mirrors ConstraintSpaceBuilder::
// SetBaselineAlgorithmType.
func (b *ConstraintSpaceBuilder) SetBaselineAlgorithmType(t BaselineAlgorithmType) *ConstraintSpaceBuilder {
	b.space.BaselineAlgorithm = t
	return b
}

// SetIsContentSuggestionLayout marks this layout as a §4.5 content size
// suggestion pass — the element's own explicit block-size is suppressed.
func (b *ConstraintSpaceBuilder) SetIsContentSuggestionLayout(v bool) *ConstraintSpaceBuilder {
	b.space.IsContentSuggestionLayout = v
	return b
}

// SetOrthogonalFallbackInlineSize sets the ICB fallback for orthogonal children.
// This must be called BEFORE SetAvailableSize, as the fallback is applied during
// the available-size swap.
func (b *ConstraintSpaceBuilder) SetOrthogonalFallbackInlineSize(v float64) *ConstraintSpaceBuilder {
	b.space.OrthogonalFallbackInlineSize = v
	return b
}

// SetOrthogonalFallbackBlockSize propagates the nearest ancestor scroller's
// block-size constraint down for orthogonal children per §10.3.2.
func (b *ConstraintSpaceBuilder) SetOrthogonalFallbackBlockSize(v float64) *ConstraintSpaceBuilder {
	b.space.OrthogonalFallbackBlockSize = v
	return b
}

// SetPercentageResolutionInlineSize sets the containing block's inline-size
// for percentage margin/padding resolution. This value is NOT axis-swapped —
// it is always the CB's inline-size regardless of whether the child is
// orthogonal to the parent.
func (b *ConstraintSpaceBuilder) SetPercentageResolutionInlineSize(v float64) *ConstraintSpaceBuilder {
	b.space.PercentageResolutionInlineSize = v
	return b
}

// SetIsRootElement marks this constraint space as belonging to the document root.
func (b *ConstraintSpaceBuilder) SetIsRootElement(v bool) *ConstraintSpaceBuilder {
	b.space.IsRootElement = v
	return b
}

// SetHasBlockFragmentation enables block fragmentation for this child.
func (b *ConstraintSpaceBuilder) SetHasBlockFragmentation(v bool) *ConstraintSpaceBuilder {
	b.space.HasBlockFragmentation = v
	return b
}

// SetShouldPropagateChildBreakValues sets the bit read by
// ConstraintSpace.ShouldPropagateChildBreakValues. Mirrors Blink's
// ConstraintSpaceBuilder::SetShouldPropagateChildBreakValues
// (constraint_space_builder.h:348-357 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: Blink's
// parent-space constructor also inherits the bit from the parent space
// (:57-58); louis14's NewConstraintSpaceBuilder takes no parent space, so
// every fragmentation site sets it explicitly.
func (b *ConstraintSpaceBuilder) SetShouldPropagateChildBreakValues(v bool) *ConstraintSpaceBuilder {
	b.space.PropagateChildBreakValues = v
	return b
}

// SetFragmentainerBlockSize sets the fragmentainer's block-size.
func (b *ConstraintSpaceBuilder) SetFragmentainerBlockSize(v float64) *ConstraintSpaceBuilder {
	b.space.FragmentainerBlockSize = v
	return b
}

// SetFragmentainerOffset sets the offset from fragmentainer start.
func (b *ConstraintSpaceBuilder) SetFragmentainerOffset(v float64) *ConstraintSpaceBuilder {
	b.space.FragmentainerOffset = v
	return b
}

// SetIsAtFragmentainerStart marks the space as starting at the fragmentainer
// start. Mirrors Blink's ConstraintSpaceBuilder::SetIsAtFragmentainerStart
// (constraint_space_builder.h:211 @ a9f50e522efa).
func (b *ConstraintSpaceBuilder) SetIsAtFragmentainerStart(v bool) *ConstraintSpaceBuilder {
	b.space.IsAtFragmentainerStart = v
	return b
}

// SetBlockFragmentationType sets the type of block fragmentation.
func (b *ConstraintSpaceBuilder) SetBlockFragmentationType(v FragmentationType) *ConstraintSpaceBuilder {
	b.space.BlockFragmentationType = v
	return b
}

// SetBreakToken sets the incoming break token for resuming layout.
func (b *ConstraintSpaceBuilder) SetBreakToken(t *BlockBreakToken) *ConstraintSpaceBuilder {
	b.space.BreakToken = t
	return b
}

// SetIsInitialColumnBalancingPass marks this as the measurement pass for
// balanced column height estimation. Content flows freely (no block-size limit).
func (b *ConstraintSpaceBuilder) SetIsInitialColumnBalancingPass(v bool) *ConstraintSpaceBuilder {
	b.space.IsInitialColumnBalancingPass = v
	return b
}

// SetIsInsideBalancedColumns marks this space as inside a balanced column
// context. Used for nested multicol shortage propagation.
func (b *ConstraintSpaceBuilder) SetIsInsideBalancedColumns(v bool) *ConstraintSpaceBuilder {
	b.space.IsInsideBalancedColumns = v
	return b
}

// SetColumnSpannerDescendantsBlocked marks that column-span:all on any
// descendant should be ignored because some ancestor prevents it.
func (b *ConstraintSpaceBuilder) SetColumnSpannerDescendantsBlocked(v bool) *ConstraintSpaceBuilder {
	b.space.ColumnSpannerDescendantsBlocked = v
	return b
}

// SetEarlyBreak sets the predetermined breakpoint for this node — see
// ConstraintSpace.EarlyBreak doc.
func (b *ConstraintSpaceBuilder) SetEarlyBreak(earlyBreak *EarlyBreak) *ConstraintSpaceBuilder {
	b.space.EarlyBreak = earlyBreak
	return b
}

// SetColumnSpannerPath sets the spanner path below this node — see
// ConstraintSpace.ColumnSpannerPath doc.
func (b *ConstraintSpaceBuilder) SetColumnSpannerPath(path *ColumnSpannerPath) *ConstraintSpaceBuilder {
	b.space.ColumnSpannerPath = path
	return b
}

// SetIsPastBreak marks a preceding break in the current fragmentainer — see
// ConstraintSpace.IsPastBreak doc.
func (b *ConstraintSpaceBuilder) SetIsPastBreak(v bool) *ConstraintSpaceBuilder {
	b.space.IsPastBreak = v
	return b
}

// SetMinBreakAppeal sets the lowest acceptable break appeal for this space.
// Mirrors Blink's ConstraintSpaceBuilder::SetMinBreakAppeal.
func (b *ConstraintSpaceBuilder) SetMinBreakAppeal(v BreakAppeal) *ConstraintSpaceBuilder {
	b.space.MinBreakAppeal = v
	return b
}

// SetRequiresContentBeforeBreaking mirrors Blink's
// ConstraintSpaceBuilder::SetRequiresContentBeforeBreaking
// (constraint_space_builder.h:318-323 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *ConstraintSpaceBuilder) SetRequiresContentBeforeBreaking(v bool) *ConstraintSpaceBuilder {
	b.space.RequiresContentBeforeBreaking = v
	return b
}

// SetIsInsideBreakAvoid mirrors Blink's
// ConstraintSpaceBuilder::SetIsInsideBreakAvoid (constraint_space_builder.h:
// 223-228 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *ConstraintSpaceBuilder) SetIsInsideBreakAvoid(v bool) *ConstraintSpaceBuilder {
	b.space.IsInsideBreakAvoid = v
	return b
}

// SetShouldIgnoreForcedBreaks mirrors Blink's
// ConstraintSpaceBuilder::SetShouldIgnoreForcedBreaks
// (constraint_space_builder.h:329-331 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *ConstraintSpaceBuilder) SetShouldIgnoreForcedBreaks() *ConstraintSpaceBuilder {
	b.space.ShouldIgnoreForcedBreaks = true
	return b
}

// SetTableSectionData threads the immutable table sizing data into the
// child's constraint space. Mirrors Blink's
// NGTableConstraintSpaceData pointer propagated via
// TableSectionConstraintSpaceBuilder when the table algorithm builds
// sub-spaces for sections / rows / cells
// (table_layout_algorithm.cc ~L979-1044).
func (b *ConstraintSpaceBuilder) SetTableSectionData(d *TableConstraintSpaceData) *ConstraintSpaceBuilder {
	b.space.TableSectionData = d
	return b
}

// SetGridLayoutSubtree gives a subgrid its node of its grid's sizing tree
// (ConstraintSpaceBuilder::SetGridLayoutSubtree,
// constraint_space_builder.h:628-632 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (b *ConstraintSpaceBuilder) SetGridLayoutSubtree(subtree *gridLayoutSubtree) *ConstraintSpaceBuilder {
	b.space.GridLayoutSubtree = subtree
	return b
}

// SetLineClampData gives a block the line clamping of its parent at its start.
// Mirrors ConstraintSpaceBuilder::SetLineClampData.
func (b *ConstraintSpaceBuilder) SetLineClampData(d lineClampData) *ConstraintSpaceBuilder {
	b.space.LineClampData = d
	return b
}

// SetTableSectionIndex identifies which section within TableSectionData
// this child belongs to, or -1 when outside the table subtree.
// Mirrors Blink's ConstraintSpace::TableSectionIndex accessor.
func (b *ConstraintSpaceBuilder) SetTableSectionIndex(i int) *ConstraintSpaceBuilder {
	b.space.TableSectionIndex = i
	return b
}

// Build returns the finished ConstraintSpace.
func (b *ConstraintSpaceBuilder) Build() ConstraintSpace {
	return b.space
}
