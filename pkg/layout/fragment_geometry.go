package layout

import (
	"math"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
)

// FragmentGeometry holds the resolved box model edges for an element.
// Computed once before the layout algorithm runs.
//
// Ported from Blink's FragmentGeometry.
type FragmentGeometry struct {
	Border    LogicalEdges
	Scrollbar LogicalEdges // classic scrollbar reservation per CSS Overflow §3.3
	Padding   LogicalEdges

	// BorderBoxSize is the resolved border-box size. InlineSize is always
	// definite. BlockSize is Indefinite when auto (layout determines it).
	// Populated by CalculateInitialFragmentGeometry; zero when computed via
	// the lightweight ComputeFragmentGeometry (which only resolves edges).
	BorderBoxSize LogicalSize

	// hasAutomaticMinBlockSize is whether the box's aspect-ratio gave it
	// BorderBoxSize.BlockSize and its content may grow that
	// (automaticMinBlockSize).
	hasAutomaticMinBlockSize bool
}

// BorderBoxPadding returns the total border + scrollbar + padding on each
// logical side. This is the inset from border-box to content-box per
// CSS Overflow §3.3 (scrollbars sit between the border and padding edges).
// Matches Blink's BorderScrollbarPadding().
func (fg FragmentGeometry) BorderBoxPadding() LogicalEdges {
	return LogicalEdges{
		InlineStart: fg.Border.InlineStart + fg.Scrollbar.InlineStart + fg.Padding.InlineStart,
		InlineEnd:   fg.Border.InlineEnd + fg.Scrollbar.InlineEnd + fg.Padding.InlineEnd,
		BlockStart:  fg.Border.BlockStart + fg.Scrollbar.BlockStart + fg.Padding.BlockStart,
		BlockEnd:    fg.Border.BlockEnd + fg.Scrollbar.BlockEnd + fg.Padding.BlockEnd,
	}
}

// InlineBorderPadding returns the total inline-direction border + scrollbar
// + padding (i.e., the inset from border-box to content-box on the inline
// axis). Matches Blink's BorderScrollbarPadding().InlineSum().
func (fg FragmentGeometry) InlineBorderPadding() float64 {
	return fg.Border.InlineStart + fg.Border.InlineEnd +
		fg.Scrollbar.InlineStart + fg.Scrollbar.InlineEnd +
		fg.Padding.InlineStart + fg.Padding.InlineEnd
}

// BlockBorderPadding returns the total block-direction border + scrollbar
// + padding (i.e., the inset from border-box to content-box on the block
// axis). Matches Blink's BorderScrollbarPadding().BlockSum().
func (fg FragmentGeometry) BlockBorderPadding() float64 {
	return fg.Border.BlockStart + fg.Border.BlockEnd +
		fg.Scrollbar.BlockStart + fg.Scrollbar.BlockEnd +
		fg.Padding.BlockStart + fg.Padding.BlockEnd
}

// InlineScrollbarSum returns the inline-direction scrollbar reservation.
func (fg FragmentGeometry) InlineScrollbarSum() float64 {
	return fg.Scrollbar.InlineStart + fg.Scrollbar.InlineEnd
}

// BlockScrollbarSum returns the block-direction scrollbar reservation.
func (fg FragmentGeometry) BlockScrollbarSum() float64 {
	return fg.Scrollbar.BlockStart + fg.Scrollbar.BlockEnd
}

// borderPadding is fg without its scrollbars: the border and padding a
// box's own lengths resolve against (Blink's border_padding, as against
// border_scrollbar_padding; CalculateInitialFragmentGeometry,
// core/layout/length_utils.cc:1699-1700 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (fg FragmentGeometry) borderPadding() FragmentGeometry {
	fg.Scrollbar = LogicalEdges{}
	return fg
}

// ClearBorderScrollbarPaddingBlockStart drops the block-start edge, for a
// fragment that does not carry it. Mirrors Blink's BoxFragmentBuilder::
// ClearBorderScrollbarPaddingBlockStart (box_fragment_builder.h:307-312 @
// a9f50e522efa).
func (fg *FragmentGeometry) ClearBorderScrollbarPaddingBlockStart() {
	fg.Border.BlockStart, fg.Scrollbar.BlockStart, fg.Padding.BlockStart = 0, 0, 0
}

// ClearBorderScrollbarPaddingBlockEnd drops the block-end edge, for a
// fragment that does not carry it (box_fragment_builder.h:307-312 @
// a9f50e522efa).
func (fg *FragmentGeometry) ClearBorderScrollbarPaddingBlockEnd() {
	fg.Border.BlockEnd, fg.Scrollbar.BlockEnd, fg.Padding.BlockEnd = 0, 0, 0
}

// ComputeFragmentGeometry resolves border, padding (percentageBase as for
// ComputePadding) and the style-only scrollbar reservation from a CSS style
// into logical edges for the given writing direction, ignoring the node
// (no collapsed-table branch; see NodeFragmentGeometry).
func ComputeFragmentGeometry(style *css.Style, wdm WritingDirectionMode, percentageBase ...float64) FragmentGeometry {
	if style == nil {
		return FragmentGeometry{}
	}

	return FragmentGeometry{
		Border:    ComputeBorders(nil, style, wdm),
		Scrollbar: ComputeScrollbarLogicalEdges(style, wdm),
		Padding:   ComputePadding(nil, style, wdm, percentageBase...),
	}
}

// ComputeScrollbarLogicalEdges is computeScrollbarsForNode for a caller
// that has only the style: the overflow:scroll scrollbars and the
// scrollbar-gutter reservation, as logical edges in wdm, the box's writing
// direction. It misses the node's overflow:auto scrollbars and cannot tell
// the viewport-defining element.
func ComputeScrollbarLogicalEdges(style *css.Style, wdm WritingDirectionMode) LogicalEdges {
	return computeScrollbarsForNode(nil, style, wdm)
}

// NodeFragmentGeometry is ComputeFragmentGeometry for node's box, with
// node's scrollbars (computeScrollbarsForNode) instead of the style-only
// overflow:scroll reservation — Blink's ComputeBorders / ComputePadding /
// ComputeScrollbars of a node (length_utils.cc:1487-1549 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Use it wherever the node is
// known. A border-collapse:collapse table's edges follow ComputeBorders and
// ComputePadding's table branches.
func NodeFragmentGeometry(node *LayoutInputNode, style *css.Style, wdm WritingDirectionMode, percentageBase ...float64) FragmentGeometry {
	return FragmentGeometry{
		Border:    ComputeBorders(node, style, wdm),
		Padding:   ComputePadding(node, style, wdm, percentageBase...),
		Scrollbar: computeScrollbarsForNode(node, style, wdm),
	}
}

// ComputeBorders is node's border widths in wdm: a border-collapse:collapse
// table's are its own half of the outer collapsed edges, TableBorder().
// Mirrors ComputeBorders' table branch (length_utils.cc:1487-1499 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ComputeBorders(node *LayoutInputNode, style *css.Style, wdm WritingDirectionMode) LogicalEdges {
	if border, ok := collapsedTableBorder(node, style); ok {
		return ToLogicalEdges(border, wdm)
	}
	if style == nil {
		return LogicalEdges{}
	}
	return ToLogicalEdges(physicalEdges(style.GetBorderWidth()), wdm)
}

// ComputePadding is node's padding in wdm; a border-collapse:collapse
// table has none (length_utils.cc:1518-1541 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An optional percentageBase
// (containing block inline-size) resolves percentage padding; an indefinite
// (negative) base resolves it against 0, keeping a calc()'s length, as
// Blink clamps MarginPaddingPercentageResolutionSize (:1527-1541). Without
// one, a percentage or calc() with a percentage is dropped.
func ComputePadding(node *LayoutInputNode, style *css.Style, wdm WritingDirectionMode, percentageBase ...float64) LogicalEdges {
	if _, ok := collapsedTableBorder(node, style); ok || style == nil {
		return LogicalEdges{}
	}
	var p css.BoxEdge
	if len(percentageBase) > 0 {
		p = style.GetPaddingForWidth(max(0, percentageBase[0]))
	} else {
		p = style.GetPadding()
	}
	return ToLogicalEdges(lengthEdges(p), wdm)
}

// computeScrollbarsForNode is node's scrollbars and scrollbar gutters
// (computeScrollbarsInternal) as logical edges in wdm, the box's writing
// direction. Mirrors ComputeScrollbarsForNonAnonymous →
// LayoutBox::ComputeLogicalScrollbars (core/layout/length_utils.cc:
// 1543-1549, core/layout/layout_box.h:697-705 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): none unless the style makes
// a scroll container or has a scrollbar-gutter. node may be nil
// (ComputeScrollbarLogicalEdges).
func computeScrollbarsForNode(node *LayoutInputNode, style *css.Style, wdm WritingDirectionMode) LogicalEdges {
	if style == nil || (!style.IsScrollContainer() && style.IsScrollbarGutterAuto()) {
		return LogicalEdges{}
	}
	return ToLogicalEdges(computeScrollbarsInternal(node, style, wdm, IncludeScrollbarGutter), wdm)
}

// classicScrollbarWidth returns the per-edge width of the classic scrollbar
// a box with style has: css.ScrollbarThickness of its scrollbar-width.
// Louis14 has classic scrollbars only, never overlay ones.
func classicScrollbarWidth(style *css.Style) float64 {
	return css.ScrollbarThickness(style.GetScrollbarWidth())
}

// placeVerticalScrollbarOnLeft mirrors Blink's
// LayoutBox::ShouldPlaceVerticalScrollbarOnLeft →
// ComputedStyle::ShouldPlaceBlockDirectionScrollbarOnLogicalLeft
// (core/style/computed_style.h:2369-2371 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the vertical scrollbar goes on
// the physical left only for an RTL horizontal writing mode — vertical-rl
// keeps it on the right.
func placeVerticalScrollbarOnLeft(wdm WritingDirectionMode) bool {
	return wdm.IsRTL() && !wdm.IsVertical()
}

// IsIntrinsicKeyword returns true if val is a CSS intrinsic sizing keyword:
// min-content, max-content, fit-content, -webkit-min-content, -webkit-max-content,
// -webkit-fill-available, -moz-min-content, -moz-max-content, -moz-fit-content.
func IsIntrinsicKeyword(val string) bool {
	switch val {
	case "min-content", "max-content", "fit-content",
		"-webkit-min-content", "-webkit-max-content", "-webkit-fill-available",
		"-moz-min-content", "-moz-max-content", "-moz-fit-content":
		return true
	}
	return false
}

// isBareSizingKeyword reports whether val is an unprefixed intrinsic sizing
// keyword, the ones flex layout limits its items by.
func isBareSizingKeyword(val string) bool {
	switch val {
	case "min-content", "max-content", "fit-content":
		return true
	}
	return false
}

// isAutoSizeValue reports whether the computed value of the sizing property
// prop is auto: it holds no length, no percentage (on its own or in a math
// function) and no intrinsic keyword. The cascade keeps `AUTO` and an invalid
// value as written; Blink's parser matches keywords whatever their case and
// drops a declaration it cannot parse (CssValueKeywordID and
// CSSPropertyParser::ParseValue, css/parser/css_property_parser.cc:388-406,
// :75-98 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :432-450, :75-98 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isAutoSizeValue(style *css.Style, prop string) bool {
	if _, ok := style.GetLength(prop); ok {
		return false
	}
	if _, ok := style.GetPercentage(prop); ok {
		return false
	}
	v, _ := style.Get(prop)
	v = strings.ToLower(strings.TrimSpace(v))
	return !IsIntrinsicKeyword(v) && !css.IsMathFunctionWithPercent(v)
}

// hasKeywordBlockLimit reports whether the min- or max-block-size is an
// intrinsic sizing keyword.
func hasKeywordBlockLimit(style *css.Style, wdm WritingDirectionMode) bool {
	minBlock, _ := style.Get(minBlockProperty(wdm))
	maxBlock, _ := style.Get(maxBlockProperty(wdm))
	return IsIntrinsicKeyword(minBlock) || IsIntrinsicKeyword(maxBlock)
}

// ResolveIntrinsicInlineSize resolves an intrinsic sizing keyword for inline-size
// given pre-computed MinMaxSizes. Returns the content-box inline-size.
func ResolveIntrinsicInlineSize(keyword string, minMax MinMaxSizes, available float64) float64 {
	switch keyword {
	case "min-content", "-webkit-min-content", "-moz-min-content":
		return minMax.MinContent
	case "max-content", "-webkit-max-content", "-moz-max-content":
		return minMax.MaxContent
	case "fit-content", "-moz-fit-content", "-webkit-fill-available":
		return minMax.ShrinkToFit(available)
	}
	return 0
}

// ResolveIntrinsicBlockSize resolves an intrinsic sizing keyword for block-size
// given the element's intrinsic (content) block-size. On the block axis,
// min-content / max-content / fit-content all collapse to the content-derived
// block-size — there is no inline wrapping/breaking to differentiate them.
// Returns the content-box block-size.
//
// Mirrors Blink's ComputeMinMaxSizes block-axis treatment: the keyword resolves
// against the natural block-axis content size (what auto block-size produces).
func ResolveIntrinsicBlockSize(keyword string, intrinsicBlockSize float64) float64 {
	switch keyword {
	case "min-content", "-webkit-min-content", "-moz-min-content",
		"max-content", "-webkit-max-content", "-moz-max-content",
		"fit-content", "-moz-fit-content", "-webkit-fill-available":
		return intrinsicBlockSize
	}
	return 0
}

// minBlockProperty returns the CSS property name controlling min-block-size
// for the given writing mode.
func minBlockProperty(wdm WritingDirectionMode) string {
	if wdm.IsVertical() {
		return "min-width"
	}
	return "min-height"
}

// maxBlockProperty returns the CSS property name controlling max-block-size
// for the given writing mode.
func maxBlockProperty(wdm WritingDirectionMode) string {
	if wdm.IsVertical() {
		return "max-width"
	}
	return "max-height"
}

// ResolveMinBlockSizeWithIntrinsic resolves min-block-size including the
// intrinsic sizing keywords (min-content / max-content / fit-content), which
// the length-only ResolveMinBlockSize cannot handle. intrinsicBlockSize is the
// element's natural block-axis content size (content-box). Returns the
// content-box min-block-size as a float64 — callers already work in float64
// from this point on (post-layout sizing).
//
// Intrinsic keywords resolve directly to the content's intrinsic block-size
// regardless of box-sizing: the keyword measures actual content, not a
// user-declared length that needs border-box conversion.
func ResolveMinBlockSizeWithIntrinsic(
	style *css.Style, wdm WritingDirectionMode, space ConstraintSpace,
	geom FragmentGeometry, intrinsicBlockSize float64,
) float64 {
	if style == nil {
		return 0
	}
	if v, ok := style.Get(minBlockProperty(wdm)); ok && IsIntrinsicKeyword(v) {
		return ResolveIntrinsicBlockSize(v, contentBasedBlockSize(style, wdm, geom, intrinsicBlockSize))
	}
	if geom.hasAutomaticMinBlockSize {
		if size, _, contained := automaticMinContainedSize(style, wdm, false); contained {
			intrinsicBlockSize = size
		} else if size, _, contained := overrideIntrinsicContentBlockSize(style, wdm); contained {
			intrinsicBlockSize = size
		}
		return automaticMinBlockSize(style, wdm, space, geom, intrinsicBlockSize)
	}
	return ResolveMinBlockSize(style, wdm, space, geom).Float64()
}

// automaticMinBlockSize is the content-box automatic minimum block-size of a
// box whose block-size comes from its aspect-ratio: intrinsicBlockSize, the
// size its content gives it, no more than its max-block-size (css-sizing-4
// #aspect-ratio-minimum). Size containment is the caller's to apply. Mirrors the
// auto_min_length of MinIntrinsic that ComputeBlockSizeForFragmentInternal
// passes to ComputeMinMaxBlockSizes (length_utils.cc:884-887 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func automaticMinBlockSize(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry, intrinsicBlockSize float64) float64 {
	if maxBlock, ok := ResolveMaxBlockSizeWithIntrinsic(style, wdm, space, geom, intrinsicBlockSize); ok {
		return min(intrinsicBlockSize, maxBlock)
	}
	return intrinsicBlockSize
}

// contentBasedBlockSize is the content-box size a min-content, max-content
// or fit-content block length names: the one an aspect-ratio gives the box
// from its inline-size, else intrinsicBlockSize or what the box's containment
// makes of it (keywordContainedBlockSize). Mirrors BlockSizeFunc's
// SizeType::kContent (ComputeBlockSizeForFragmentInternal, length_utils.cc:
// 867-874 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func contentBasedBlockSize(style *css.Style, wdm WritingDirectionMode, geom FragmentGeometry, intrinsicBlockSize float64) float64 {
	ratio := style.GetAspectRatio()
	if !isUsableAspectRatio(ratio) {
		if size, contained := keywordContainedBlockSize(style, wdm); contained {
			return size
		}
		return intrinsicBlockSize
	}
	return ratioContentSize(style, wdm, geom.borderPadding(), ratio, false, geom.BorderBoxSize.InlineSize) - geom.BlockScrollbarSum()
}

// ResolveMaxBlockSizeWithIntrinsic resolves max-block-size including the
// intrinsic sizing keywords. Returns (content-box value, true) when the
// property is set; (0, false) when unset / "none". See
// ResolveMinBlockSizeWithIntrinsic for box-sizing rationale.
func ResolveMaxBlockSizeWithIntrinsic(
	style *css.Style, wdm WritingDirectionMode, space ConstraintSpace,
	geom FragmentGeometry, intrinsicBlockSize float64,
) (float64, bool) {
	if style == nil {
		return 0, false
	}
	if v, ok := style.Get(maxBlockProperty(wdm)); ok && IsIntrinsicKeyword(v) {
		return ResolveIntrinsicBlockSize(v, contentBasedBlockSize(style, wdm, geom, intrinsicBlockSize)), true
	}
	if maxLU, ok := ResolveMaxBlockSize(style, wdm, space, geom); ok {
		return maxLU.Float64(), true
	}
	return 0, false
}

// MinMaxSizes holds the intrinsic min-content and max-content inline sizes
// for a layout node. Used for shrink-to-fit width computation.
//
// Mirrors Blink's MinMaxSizes (min_max_sizes.h).
type MinMaxSizes struct {
	MinContent float64 // smallest inline-size without overflow
	MaxContent float64 // largest inline-size without wrapping
}

// ShrinkToFit computes shrink-to-fit width per CSS 2.1 §10.3.5:
//
//	min(max(minContent, available), maxContent)
func (mm MinMaxSizes) ShrinkToFit(available float64) float64 {
	result := mm.MaxContent
	if result > available {
		result = available
	}
	if result < mm.MinContent {
		result = mm.MinContent
	}
	return result
}

// ResolveMargins resolves CSS margins into logical edges.
// containingBlockInlineSize is needed for percentage margin resolution
// (CSS 2.1 §8.3: percentages resolve against containing block's inline-size).
func ResolveMargins(style *css.Style, wdm WritingDirectionMode, containingBlockInlineSize float64) LogicalEdges {
	if style == nil {
		return LogicalEdges{}
	}

	// A percentage of an indefinite inline-size is a percentage of zero
	// (ComputePhysicalMargins, length_utils.h:465-481 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :466-482 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	return ToLogicalEdges(lengthEdges(style.GetAllMarginsForWidth(max(0, containingBlockInlineSize))), wdm)
}

// resolveInlineAutoMargins resolves a laid-out box's `auto` inline margins
// against the free space left in availableInlineSize by its inline size and
// non-auto margins (ResolveMargins resolves `auto` to 0). The margins are
// read in the container's writing direction wdm. Mirrors Blink
// ResolveInlineAutoMargins (length_utils.cc:1551-1570 @ d4ecdfed88f9). Used
// for multicol spanner placement and table caption placement (Blink
// LayoutCaption, table_layout_algorithm.cc:107 @ d4ecdfed88f9).
func resolveInlineAutoMargins(style *css.Style, wdm WritingDirectionMode, availableInlineSize, inlineSize float64, margins LogicalEdges) LogicalEdges {
	if style == nil {
		return margins
	}
	autoStart, autoEnd, _, _ := PhysicalAutoMarginsToLogical(style.GetMargin(), wdm)
	availableSpace := availableInlineSize - inlineSize - margins.InlineSum()
	switch {
	case autoStart && autoEnd:
		margins.InlineStart = max(0, availableSpace/2)
		margins.InlineEnd = availableInlineSize - inlineSize - margins.InlineStart
	case autoStart:
		margins.InlineStart = max(0, availableSpace)
	case autoEnd:
		margins.InlineEnd = availableInlineSize - inlineSize - margins.InlineStart
	}
	return margins
}

// truncateLength is a resolved fixed, percentage or calc() length cut to
// LayoutUnit precision, as every such length is before layout uses it:
// Blink's Length holds a float, and LayoutUnit(float) truncates it toward
// zero, saturates, and makes NaN 0. The float32 step also absorbs float64
// noise (8.2em at 50px is 409.99999999999994 here and 410 in float).
// Mirrors MinimumValueForLength (platform/geometry/length_functions.h:52-60,
// length_functions.cc:60-86) and FixedPoint(float)
// (platform/geometry/layout_unit.h:127-128, :98-100) @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, same lines @
// feb46ee808abee961e9321277b70b55697d3f8ad.
func truncateLength(v float64) float64 {
	f := float64(float32(v))
	if math.IsNaN(f) {
		return 0
	}
	f = max(layoutunit.MinValue.Float64(), min(f, layoutunit.MaxValue.Float64()))
	return layoutunit.FromFloat64Trunc(f).Float64()
}

// lengthEdges is physicalEdges of margin or padding lengths, each cut by
// truncateLength (ComputePhysicalMargins and ComputePadding,
// length_utils.cc:1443-1457, :1514-1541 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func lengthEdges(e css.BoxEdge) PhysicalEdges {
	return PhysicalEdges{
		Top:    truncateLength(e.Top),
		Right:  truncateLength(e.Right),
		Bottom: truncateLength(e.Bottom),
		Left:   truncateLength(e.Left),
	}
}

// applyBoxSizingInline converts a user-declared inline size into a content-box
// inline size, honoring box-sizing and scrollbar reservation. Per CSS Overflow
// §3.3 the classic scrollbar reduces the content area without enlarging the
// border-box, so for content-box sizing the scrollbar reservation steals from
// the declared content (matching Blink). declared is cut to LayoutUnit
// precision first: box-sizing works on the length's LayoutUnit
// (ResolveInlineLengthInternal and ResolveBlockLengthInternal,
// length_utils.cc:79-107, :221-246 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func applyBoxSizingInline(style *css.Style, geom FragmentGeometry, declared float64) float64 {
	declared = truncateLength(declared)
	if style.GetBoxSizing() == "border-box" {
		declared -= geom.InlineBorderPadding()
	} else {
		declared -= geom.InlineScrollbarSum()
	}
	if declared < 0 {
		declared = 0
	}
	return declared
}

// applyBoxSizingBlock is the block-direction counterpart of applyBoxSizingInline.
func applyBoxSizingBlock(style *css.Style, geom FragmentGeometry, declared float64) float64 {
	declared = truncateLength(declared)
	if style.GetBoxSizing() == "border-box" {
		declared -= geom.BlockBorderPadding()
	} else {
		declared -= geom.BlockScrollbarSum()
	}
	if declared < 0 {
		declared = 0
	}
	return declared
}

// minLengthPercentageBase is the percentage base of a min length: a
// percentage resolution size that is indefinite resolves the percentage
// against 0. Mirrors the kMin case of ResolveInlineLengthInternal
// (length_utils.cc:70-77) and ResolveBlockLengthInternal
// (length_utils.cc:207-213 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func minLengthPercentageBase(percentageResolutionSize layoutunit.LayoutUnit) layoutunit.LayoutUnit {
	if percentageResolutionSize.Float64() < 0 {
		return layoutunit.LayoutUnit{}
	}
	return percentageResolutionSize
}

// isIndefinitePercentageInlineLength reports whether val, a main or max
// inline length, has a percentage that cannot resolve, the percentage
// resolution inline-size being indefinite (an intrinsic sizing pass); such a
// length is indefinite. Mirrors the kMain/kMax case of
// ResolveInlineLengthInternal (length_utils.cc:70-74 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isIndefinitePercentageInlineLength(val string, space ConstraintSpace) bool {
	return space.PercentageResolutionSize.InlineSize.Float64() < 0 && valueHasPercent(val)
}

// ResolveInlineSize resolves the element's inline-size from CSS.
// Returns the content inline-size and whether it was explicitly set.
// If not explicit (auto), the caller should use the available inline-size.
//
// Returns LayoutUnit at the boundary (Phase 13e′). applyBoxSizingInline has
// cut the length to LayoutUnit precision (truncateLength), so the
// FromFloat64Round here only converts the type; it rounds only what a
// border width off the 1/64 grid leaves.
func ResolveInlineSize(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry) (layoutunit.LayoutUnit, bool) {
	if style == nil {
		return layoutunit.LayoutUnit{}, false
	}

	// Determine which CSS property controls inline-size.
	prop := "width"
	if wdm.IsVertical() {
		prop = "height"
	}

	val, ok := style.Get(prop)
	if !ok || val == "" || val == "auto" {
		return layoutunit.LayoutUnit{}, false
	}
	if isIndefinitePercentageInlineLength(val, space) {
		return layoutunit.LayoutUnit{}, false
	}

	// CSS Values 4 §10: math functions (calc/min/max/clamp) with a %
	// term: resolve against the containing block's inline-size. GetLength
	// alone resolves percentages with base=0, so calc(52px + 100% + 52px)
	// or max(50%, 100px) would lose the percentage term. Style.EvalMathWithBase
	// threads viewport/em/ch context so vw-with-% expressions like
	// calc(100vw + 50%) (css-values/vh-calc-support-pct) resolve correctly.
	if css.IsMathFunctionWithPercent(val) {
		if result, calcOK := style.EvalMathWithBase(val,
			space.PercentageResolutionSize.InlineSize.Float64(),
		); calcOK {
			return layoutunit.FromFloat64Round(applyBoxSizingInline(style, geom, result)), true
		}
	}

	// Check for explicit length (handles calc without percentages, px, em, etc.).
	if v, ok := style.GetLength(prop); ok {
		return layoutunit.FromFloat64Round(applyBoxSizingInline(style, geom, v)), true
	}

	// Check for percentage.
	if pct, ok := style.GetPercentage(prop); ok {
		result := layoutunit.ResolvePercent(
			space.PercentageResolutionSize.InlineSize, pct).Float64()
		return layoutunit.FromFloat64Round(applyBoxSizingInline(style, geom, result)), true
	}

	return layoutunit.LayoutUnit{}, false
}

// ResolveMinInlineSize resolves min-width/min-height as min-inline-size.
// Returns 0 if not set (CSS 2.1 §10.4: min-width defaults to 0).
//
// Returns LayoutUnit at the boundary (Phase 13e′.2); see ResolveInlineSize.
func ResolveMinInlineSize(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry) layoutunit.LayoutUnit {
	if style == nil {
		return layoutunit.LayoutUnit{}
	}
	prop := "min-width"
	if wdm.IsVertical() {
		prop = "min-height"
	}
	// Percentages resolve against the containing block's inline-size, or
	// against 0 when it is indefinite (minLengthPercentageBase). CSS Values
	// 4 §10: a math function with a % term (calc(50% - 3px), max(50%,
	// 100px), clamp(0px, 50%, 200px), ...) resolves through
	// ResolveLengthPercentage, which GetLength cannot do. Spaces inside a
	// flexible box are skipped — see ResolveMaxInlineSize.
	base := minLengthPercentageBase(space.PercentageResolutionSize.InlineSize)
	if val, ok := style.Get(prop); ok && css.IsMathFunctionWithPercent(val) &&
		!space.IsInsideFlexibleBox {
		if result, calcOK := style.ResolveLengthPercentage(prop, base.Float64()); calcOK {
			return layoutunit.FromFloat64Round(applyBoxSizingInline(style, geom, result))
		}
	}
	if v, ok := style.GetLength(prop); ok {
		return layoutunit.FromFloat64Round(applyBoxSizingInline(style, geom, v))
	}
	if pct, ok := style.GetPercentage(prop); ok {
		result := layoutunit.ResolvePercent(base, pct).Float64()
		return layoutunit.FromFloat64Round(applyBoxSizingInline(style, geom, result))
	}
	return layoutunit.LayoutUnit{}
}

// ResolveMaxInlineSize resolves max-width/max-height as max-inline-size.
// Returns (value, true) if set; (0, false) if "none" or not specified.
//
// Returns LayoutUnit at the boundary (Phase 13e′.2); see ResolveInlineSize.
func ResolveMaxInlineSize(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry) (layoutunit.LayoutUnit, bool) {
	if style == nil {
		return layoutunit.LayoutUnit{}, false
	}
	prop := "max-width"
	if wdm.IsVertical() {
		prop = "max-height"
	}
	val, ok := style.Get(prop)
	if !ok || val == "none" || val == "" {
		return layoutunit.LayoutUnit{}, false
	}
	if isIndefinitePercentageInlineLength(val, space) {
		return layoutunit.LayoutUnit{}, false
	}
	// CSS Values 4 §10: math functions with a % term need the
	// containing block's inline-size as the percent base. Mirrors
	// ResolveMinInlineSize above.
	//
	// Skip the spaces that lay out a flex item (IsInsideFlexibleBox): their
	// sizes come from an intermediate, possibly cyclic container size, and
	// limiting them here truncates the item (css-values/calc-rounding-002).
	// The spaces the flex algorithm resolves an item's limits in
	// (collectItems, stretchFlexItems) leave the flag unset, so those
	// percentages do count.
	if css.IsMathFunctionWithPercent(val) && !space.IsInsideFlexibleBox &&
		space.PercentageResolutionSize.InlineSize.Float64() > 0 {
		if result, calcOK := style.EvalMathWithBase(val,
			space.PercentageResolutionSize.InlineSize.Float64(),
		); calcOK {
			return layoutunit.FromFloat64Round(applyBoxSizingInline(style, geom, result)), true
		}
	}
	if v, ok := style.GetLength(prop); ok {
		return layoutunit.FromFloat64Round(applyBoxSizingInline(style, geom, v)), true
	}
	if pct, ok := style.GetPercentage(prop); ok {
		result := layoutunit.ResolvePercent(
			space.PercentageResolutionSize.InlineSize, pct).Float64()
		return layoutunit.FromFloat64Round(applyBoxSizingInline(style, geom, result)), true
	}
	return layoutunit.LayoutUnit{}, false
}

// ResolveMinBlockSize resolves min-height/min-width as min-block-size.
//
// Returns LayoutUnit at the boundary (Phase 13e′.3); see ResolveInlineSize.
func ResolveMinBlockSize(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry) layoutunit.LayoutUnit {
	if style == nil {
		return layoutunit.LayoutUnit{}
	}
	prop := "min-height"
	if wdm.IsVertical() {
		prop = "min-width"
	}
	// Percentages resolve against the containing block's block-size (not
	// inline-size), or against 0 when it is indefinite
	// (minLengthPercentageBase). Spaces inside a flexible box are skipped —
	// see ResolveMaxInlineSize.
	base := minLengthPercentageBase(space.PercentageResolutionSize.BlockSize)
	if val, ok := style.Get(prop); ok && css.IsMathFunctionWithPercent(val) &&
		!space.IsInsideFlexibleBox {
		if result, calcOK := style.ResolveLengthPercentage(prop, base.Float64()); calcOK {
			return layoutunit.FromFloat64Round(applyBoxSizingBlock(style, geom, result))
		}
	}
	if v, ok := style.GetLength(prop); ok {
		return layoutunit.FromFloat64Round(applyBoxSizingBlock(style, geom, v))
	}
	if pct, ok := style.GetPercentage(prop); ok {
		result := layoutunit.ResolvePercent(base, pct).Float64()
		return layoutunit.FromFloat64Round(applyBoxSizingBlock(style, geom, result))
	}
	return layoutunit.LayoutUnit{}
}

// ResolveMaxBlockSize resolves max-height/max-width as max-block-size.
// Returns (value, true) if set; (0, false) if "none" or not specified.
//
// Returns LayoutUnit at the boundary (Phase 13e′.3); see ResolveInlineSize.
func ResolveMaxBlockSize(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry) (layoutunit.LayoutUnit, bool) {
	if style == nil {
		return layoutunit.LayoutUnit{}, false
	}
	prop := "max-height"
	if wdm.IsVertical() {
		prop = "max-width"
	}
	val, ok := style.Get(prop)
	if !ok || val == "none" || val == "" {
		return layoutunit.LayoutUnit{}, false
	}
	// CSS Values 4 §10: math functions with a % term resolve against
	// the containing block's block-size for max-height. Mirrors
	// ResolveMinBlockSize. Spaces inside a flexible box are skipped — see
	// ResolveMaxInlineSize.
	if css.IsMathFunctionWithPercent(val) && !space.IsBlockSizeIndefinite() &&
		!space.IsInsideFlexibleBox {
		if result, calcOK := style.EvalMathWithBase(val,
			space.PercentageResolutionSize.BlockSize.Float64(),
		); calcOK {
			return layoutunit.FromFloat64Round(applyBoxSizingBlock(style, geom, result)), true
		}
	}
	if v, ok := style.GetLength(prop); ok {
		return layoutunit.FromFloat64Round(applyBoxSizingBlock(style, geom, v)), true
	}
	if pct, ok := style.GetPercentage(prop); ok && !space.IsBlockSizeIndefinite() {
		result := layoutunit.ResolvePercent(
			space.PercentageResolutionSize.BlockSize, pct).Float64()
		return layoutunit.FromFloat64Round(applyBoxSizingBlock(style, geom, result)), true
	}
	return layoutunit.LayoutUnit{}, false
}

// ResolveBlockSize resolves the element's block-size from CSS.
// Returns the content block-size and whether it was explicitly set.
//
// Returns LayoutUnit at the boundary (Phase 13e′); see ResolveInlineSize.
func ResolveBlockSize(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry) (layoutunit.LayoutUnit, bool) {
	if style == nil {
		return layoutunit.LayoutUnit{}, false
	}

	prop := logicalBlockSizeProperty(wdm)
	val, _ := style.Get(prop)

	// CSS Values 4 §10: math functions (calc/min/max/clamp) with a %
	// term: resolve against the containing block's block-size. GetLength
	// alone resolves percentages with base=0, so calc(100% - 16px) or
	// max(100%, 50px) would lose the percentage term. Against an indefinite
	// CB they are auto, like a bare percentage below.
	if css.IsMathFunctionWithPercent(val) {
		if space.IsBlockSizeIndefinite() {
			return layoutunit.LayoutUnit{}, false
		}
		if result, calcOK := style.EvalMathWithBase(val,
			space.PercentageResolutionSize.BlockSize.Float64(),
		); calcOK {
			return layoutunit.FromFloat64Round(applyBoxSizingBlock(style, geom, result)), true
		}
	}

	if v, ok := style.GetLength(prop); ok {
		return layoutunit.FromFloat64Round(applyBoxSizingBlock(style, geom, v)), true
	}

	if pct, ok := style.GetPercentage(prop); ok {
		if !space.IsBlockSizeIndefinite() {
			result := layoutunit.ResolvePercent(
				space.PercentageResolutionSize.BlockSize, pct).Float64()
			return layoutunit.FromFloat64Round(applyBoxSizingBlock(style, geom, result)), true
		}
		// Percentage against indefinite → auto.
		return layoutunit.LayoutUnit{}, false
	}

	return layoutunit.LayoutUnit{}, false
}

// CalculateInitialFragmentGeometry computes the full FragmentGeometry including
// the resolved border-box size. This mirrors Blink's CalculateInitialFragmentGeometry
// and is used by block, flex, and table layout algorithms to resolve their own
// inline-size and block-size before layout begins.
func CalculateInitialFragmentGeometry(
	ctx *LayoutContext,
	node *LayoutInputNode,
	style *css.Style,
	wdm WritingDirectionMode,
	space ConstraintSpace,
) FragmentGeometry {
	// CSS Writing Modes 3 §7.2 + CSS 2.1 §8.3/§8.4: Percentage paddings
	// resolve against the containing block's inline-size. Use the dedicated
	// PercentageResolutionInlineSize which is never axis-swapped for
	// orthogonal children (unlike PercentageResolutionSize which gets
	// swapped and may put the CB's inline-size into the BlockSize field).
	// An anonymous fragment (a column box, laid out on the multicol node
	// itself) has no borders, padding or scrollbars (ComputeBorders,
	// ComputePadding, ComputeScrollbars, length_utils.cc:1487, :1518,
	// :1717), its inline-size is the available size (:606) and its
	// block-size is intrinsic (ComputeBlockSizeForFragment, :921 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): none of the node's own
	// sizing properties apply.
	if space.IsAnonymous {
		return FragmentGeometry{BorderBoxSize: LogicalSize{InlineSize: space.AvailableSize.InlineSize.Float64(), BlockSize: Indefinite}}
	}
	pctBase := space.PercentageResolutionInlineSize

	// A replaced box takes its border-box size from ComputeReplacedSize
	// (CalculateInitialFragmentGeometry, length_utils.cc:1701-1707 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 has no
	// is_intrinsic pass through here, so the mode is always kNormal.
	if node.IsReplaced() {
		geom := replacedFragmentGeometry(style, wdm, space)
		// A textarea is a block container in Blink, unlike the other boxes
		// louis14 sizes here.
		isTextarea := node.DOMNode.HasHTMLTagName("textarea")
		// louis14's grid stretches an item by fixing its size, which
		// ComputeReplacedSize takes as given. Blink's grid passes a stretch
		// auto behavior (grid_layout_algorithm.cc:1396-1397) and min and max
		// limit the stretched size (length_utils.cc:594-598 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the limits go on
		// before the other side follows through an aspect-ratio. Flex layout
		// has limited its items already.
		if isTextarea && !space.IsInsideFlexibleBox && (space.IsFixedInlineSize || space.IsFixedBlockSize) {
			inline, block := replacedMinMaxSizes(ctx, node, space)
			available := &space.AvailableSize
			if space.IsFixedInlineSize {
				available.InlineSize = layoutunit.FromFloat64Round(inline.ClampSizeToMinAndMax(available.InlineSize.Float64()))
			}
			if space.IsFixedBlockSize && !space.IsFixedBlockSizeIndefinite {
				available.BlockSize = layoutunit.FromFloat64Round(block.ClampSizeToMinAndMax(available.BlockSize.Float64()))
			}
		}
		geom.BorderBoxSize = ComputeReplacedSize(ctx, node, space, ReplacedSizeModeNormal)
		// Its scrollbar takes room from the content box of the border box
		// its size gives it.
		if isTextarea {
			geom.Scrollbar = computeScrollbarsForNode(node, style, wdm)
			fitInlineScrollbar(&geom)
		}
		return geom
	}

	geom := NodeFragmentGeometry(node, style, wdm, pctBase)
	// lengthGeom resolves the box's own lengths: against border and padding
	// alone, as Blink passes border_padding to ComputeInlineSizeForFragment
	// (CalculateInitialFragmentGeometry, length_utils.cc:1710-1713 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The inline scrollbar takes
	// its room out of the content box afterwards.
	lengthGeom := geom.borderPadding()
	inlineScrollbar := geom.InlineScrollbarSum()

	// An auto or keyword inline-size and keyword limits resolve against the
	// box's content sizes, not its explicit inline-size and not its
	// contribution, which an aspect ratio may hold to an automatic minimum the
	// box itself has not: min_max_sizes_func(kContent)
	// (ResolveInlineLengthInternal, length_utils.cc:110-114 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
	// feb46ee808abee961e9321277b70b55697d3f8ad), which
	// BlockNode::ComputeMinMaxSizes answers with the ratio's size for an
	// aspect-ratio box with a definite block size (block_node.cc:1030-1041
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :1027-1038 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). They are the sizes the
	// box's contribution is limited by (lazyContentSizes). Most boxes need
	// none, so this sets up nothing for them.
	var measuredSizes, ratioSizes func() MinMaxSizes
	ensureSizes := func() {
		if measuredSizes == nil {
			measuredSizes, ratioSizes = lazyContentSizes(ctx, node, space, geom, false)
		}
	}
	contentSizes := func() MinMaxSizes {
		ensureSizes()
		return ratioSizes()
	}
	// keywordSize is the content-box inline size a sizing keyword or
	// fit-content(<length-percentage>) names (CSS Sizing 3 §5.1), false for any
	// other value.
	keywordSize := func(val string) (float64, bool) {
		if IsIntrinsicKeyword(val) {
			available := max(0, space.AvailableSize.InlineSize.Float64()-geom.InlineBorderPadding())
			return ResolveIntrinsicInlineSize(val, contentSizes(), available), true
		}
		if css.IsFitContentFunction(val) {
			cbInline := space.PercentageResolutionSize.InlineSize.Float64()
			return ResolveFitContentInlineSize(val, style, contentSizes(), cbInline), true
		}
		return 0, false
	}

	// --- Resolve inline-size (produces border-box) ---
	var borderBoxInline float64
	inlineSizeIsAuto := false // true if inline-size was not explicitly set

	// Sizing keywords (min-content, max-content, fit-content) come before the
	// normal resolution path: ResolveInlineSize returns (0, false) for them.
	inlineProp := "width"
	if wdm.IsVertical() {
		inlineProp = "height"
	}
	inlineVal, _ := style.Get(inlineProp)

	if space.IsFixedInlineSize {
		// Parent (e.g. flex) predetermined the size: AvailableSize is the
		// border-box (ComputeInlineSizeForFragment, length_utils.cc:606-608
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		borderBoxInline = space.AvailableSize.InlineSize.Float64()
	} else if size, ok := keywordSize(inlineVal); ok {
		borderBoxInline = size + geom.InlineBorderPadding()
	} else if explicitInline, ok := ResolveInlineSize(style, wdm, space, lengthGeom); ok {
		borderBoxInline = explicitInline.Float64() + lengthGeom.InlineBorderPadding()
	} else if space.IsOrthogonalWritingModeRoot && !needsShrinkToFit(style) {
		// §7.3: block-level orthogonal auto inline-size fills available space
		// minus inline margins. Constrained by min/max inline-size.
		margins := ResolveMargins(style, wdm, pctBase)
		minMax := contentSizes()
		available := space.AvailableSize.InlineSize.Float64() - margins.InlineStart - margins.InlineEnd - geom.InlineBorderPadding()
		if available < 0 {
			available = 0
		}
		borderBoxInline = minMax.ShrinkToFit(available) + geom.InlineBorderPadding()
		inlineSizeIsAuto = true
	} else if space.InlineAutoBehavior == AutoSizeBehaviorFitContent && !isNonStretchableDisplay(style) {
		// The parent's space decides an auto inline-size: fit-content
		// shrinks to fit (floats, out-of-flow and atomic inline boxes, flex
		// items and the children a block container does not stretch), a
		// stretch fills the available space (ComputeInlineSizeForFragment-
		// Internal, length_utils.cc:556-569 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An aspect-ratio that
		// may apply (may_apply_aspect_ratio, :535-551) turns a
		// kStretchImplicit into a transfer from the block-size, below.
		//
		// A table's auto inline-size is not the space's to decide: Blink
		// returns TableNode::ComputeTableInlineSize for it before reading
		// the auto behaviour (ComputeInlineSizeForFragment, :610-612), and
		// louis14's TableLayoutAlgorithm sizes an auto-width table itself
		// from the available size this function leaves it.
		minMax := contentSizes()
		available := space.AvailableSize.InlineSize.Float64() - geom.InlineBorderPadding()
		if available < 0 {
			available = 0
		}
		borderBoxInline = minMax.ShrinkToFit(available) + geom.InlineBorderPadding()
		inlineSizeIsAuto = true
	} else {
		// Auto inline-size: fill available space.
		borderBoxInline = space.AvailableSize.InlineSize.Float64()
		inlineSizeIsAuto = true
	}

	// --- Resolve the block-size the box has before its aspect-ratio ---
	// A size the parent fixes comes first, then the box's own. A sizing keyword
	// of the box's own leaves it Indefinite, for the layout algorithm to
	// determine from the content.
	// Like the inline size it is resolved against border and padding alone
	// (ComputeInitialBlockSizeForFragment's border_padding, length_utils.cc:
	// 1741-1742 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	blockVal := logicalBlockSizeValue(style, wdm)
	borderBoxBlock := resolveInitialBorderBoxBlockSize(style, wdm, space, lengthGeom, blockVal)

	// CSS Sizing 4 §5.1: an auto inline-size takes its size from a definite
	// block-size and the aspect-ratio.
	ratio := style.GetAspectRatio()
	hasRatio := isUsableAspectRatio(ratio)
	hasAutomaticMinInlineSize := false
	if hasRatio && borderBoxBlock != Indefinite && !space.IsFixedInlineSize {
		fromRatio := inlineSizeIsAuto && mayTransferAspectRatioToInline(blockVal, space)
		if fromRatio {
			block := clampDefiniteBorderBoxBlock(style, wdm, space, lengthGeom, borderBoxBlock)
			borderBoxInline = ratioContentSize(style, wdm, lengthGeom, ratio, true, block) + lengthGeom.InlineBorderPadding()
		}
		hasAutomaticMinInlineSize = (fromRatio || hasSizeKeyword(style, inlineProp)) &&
			mayApplyAspectRatio(isAutoSizeValue(style, logicalBlockSizeProperty(wdm)), space) &&
			mayHaveAutomaticMinInlineSize(style, wdm)
	}

	// Apply min/max inline constraints (content-box comparison).
	// CSS 2.1 §10.4: Apply max first, then min. This ensures min wins when min > max.
	// contentInline is the content box less the inline scrollbar. The
	// border box is never narrower than border and padding, so
	// contentInline goes down to -inlineScrollbar: a box too narrow for
	// its scrollbar, which the clamp below then fits.
	contentInline := max(borderBoxInline-geom.InlineBorderPadding(), -inlineScrollbar)

	// Resolve max-inline-size first (so min can override it).
	maxInlineProp := "max-width"
	if wdm.IsVertical() {
		maxInlineProp = "max-height"
	}
	minInlineProp := "min-width"
	if wdm.IsVertical() {
		minInlineProp = "min-height"
	}
	// Blink returns a flex item's fixed inline size as it is
	// (ComputeInlineSizeForFragment, length_utils.cc:606-608 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :608-610 @
	// feb46ee808abee961e9321277b70b55697d3f8ad): flex layout has limited it
	// already, by lengths and by min-content, max-content and fit-content, an
	// aspect-ratio box's from its ratio. Limiting it again here would undo
	// that: a length max-width alone would cut down an item its larger keyword
	// min-width holds wider. Only a limit flex layout does not read is still
	// applied here.
	flexLimited := space.IsFixedInlineSize && space.IsInsideFlexibleBox
	for _, prop := range []string{minInlineProp, maxInlineProp} {
		val, _ := style.Get(prop)
		if css.IsFitContentFunction(val) || IsIntrinsicKeyword(val) && !isBareSizingKeyword(val) {
			flexLimited = false
		}
	}
	if !flexLimited {
		maxInlineVal, _ := style.Get(maxInlineProp)
		if limit, ok := keywordSize(maxInlineVal); ok {
			contentInline = min(contentInline, limit)
		} else if maxInline, ok := ResolveMaxInlineSize(style, wdm, space, lengthGeom); ok {
			contentInline = min(contentInline, maxInline.Float64()-inlineScrollbar)
		}

		// Resolve min-inline-size second (min wins over max per CSS 2.1 §10.4).
		minInline := ResolveMinInlineSize(style, wdm, space, lengthGeom).Float64() - inlineScrollbar
		minInlineVal, _ := style.Get(minInlineProp)
		if limit, ok := keywordSize(minInlineVal); ok {
			minInline = limit
		} else if hasAutomaticMinInlineSize {
			ensureSizes()
			minInline = ratioAutomaticMinInlineSize(ctx, node, wdm, space, geom, measuredSizes, ratioSizes)
		}
		contentInline = max(contentInline, minInline)
	}
	borderBoxInline = contentInline + geom.InlineBorderPadding()

	// --- Resolve block-size (produces border-box, or Indefinite) ---
	// CSS Sizing 4 §5.1: a block-size that is still open takes its size from
	// the inline-size and the aspect-ratio.
	// While a flex item's content size is measured its block size is
	// indefinite, so its ratio gives its content no percentage base
	// (ComputeInitialBlockSizeForFragment with
	// IsInitialBlockSizeIndefinite, length_utils.cc:929-941 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :931-943 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	if hasRatio && borderBoxBlock == Indefinite && !space.IsContentSuggestionLayout {
		borderBoxBlock = ratioContentSize(style, wdm, lengthGeom, ratio, false, borderBoxInline) + lengthGeom.BlockBorderPadding()
		geom.hasAutomaticMinBlockSize = mayHaveAutomaticMinBlockSize(style, wdm)
	}

	if hasRatio && borderBoxBlock != Indefinite && !parentFixesBlockSize(space) {
		// The ratio's size also is the one a min-content, max-content or
		// fit-content limit names, so those apply before the content is laid
		// out too (ComputeInitialBlockSizeForFragment, length_utils.cc:929-941
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		lengthGeom.BorderBoxSize = LogicalSize{InlineSize: borderBoxInline, BlockSize: borderBoxBlock}
		borderBoxBlock, _ = ComputeBlockSizeForFragment(style, wdm, space, lengthGeom, 0)
	} else {
		borderBoxBlock = clampDefiniteBorderBoxBlock(style, wdm, space, lengthGeom, borderBoxBlock)
	}

	geom.BorderBoxSize = LogicalSize{InlineSize: borderBoxInline, BlockSize: borderBoxBlock}
	// Blink fits the inline scrollbar before it resolves the block size;
	// louis14 does here, once the aspect-ratio transfers above have settled
	// the inline size. The block-axis scrollbar is left whole, as in Blink:
	// the algorithm resolves the final block size against border and padding
	// too (ComputeBlockSizeForFragment).
	fitInlineScrollbar(&geom)
	return geom
}

// fitInlineScrollbar fits geom's inline scrollbar edges into its content box
// when the border box is too narrow for them: two edges (a scrollbar-gutter
// on both) share it, a single edge takes all of it. Mirrors the clamp in
// CalculateInitialFragmentGeometry (core/layout/length_utils.cc:1715-1737,
// the two-edge split :1726-1735 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which keeps the border box at
// the size border and padding alone give it (crbug.com/724255).
func fitInlineScrollbar(geom *FragmentGeometry) {
	content := geom.BorderBoxSize.InlineSize - geom.borderPadding().InlineBorderPadding()
	if geom.InlineScrollbarSum() <= content {
		return
	}
	content = max(0, content)
	scrollbar := &geom.Scrollbar
	switch {
	case scrollbar.InlineStart > 0 && scrollbar.InlineEnd > 0:
		scrollbar.InlineStart = content / 2
		scrollbar.InlineEnd = content - scrollbar.InlineStart
	case scrollbar.InlineEnd > 0:
		scrollbar.InlineEnd = content
	default:
		scrollbar.InlineStart = content
	}
}

// mayTransferAspectRatioToInline reports whether an auto inline-size takes
// its size from the aspect-ratio and the (definite) border-box block-size.
// A fit-content inline-size does: its min/max-content sizes are the
// transferred size (Blink's ComputeMinMaxSizes over the aspect-ratio). A
// stretching one does only when may_apply_aspect_ratio holds: the
// block-size is not auto, or the space stretches an auto block-size
// explicitly; kStretchExplicit always stretches. Mirrors
// ComputeInlineSizeForFragmentInternal (length_utils.cc:535-569 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// blockVal is the style's block-size value.
func mayTransferAspectRatioToInline(blockVal string, space ConstraintSpace) bool {
	switch space.InlineAutoBehavior {
	case AutoSizeBehaviorFitContent:
		return true
	case AutoSizeBehaviorStretchExplicit:
		return false
	}
	return mayApplyAspectRatio(blockVal == "" || blockVal == "auto", space)
}

// mayApplyAspectRatio is Blink's may_apply_aspect_ratio
// (ComputeInlineSizeForFragmentInternal, length_utils.cc:535-558 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): not where the block-size is auto
// and the parent alone fixed or implicitly stretched it.
func mayApplyAspectRatio(autoBlockSize bool, space ConstraintSpace) bool {
	return !autoBlockSize || space.BlockAutoBehavior == AutoSizeBehaviorStretchExplicit
}

// resolveFitContentArgInline resolves the argument of a fit-content(<L>) value
// against the containing block's inline-size. Returns (resolvedPx, true) on
// success; (0, false) if the argument cannot be resolved (e.g. a percentage
// against an indefinite CB — caller should treat as max-content).
//
// Mirrors Blink's length_utils.cc ResolveInlineLengthInternal kFitContent branch
// @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func resolveFitContentArgInline(argStr string, style *css.Style, cbInlineSize float64) (float64, bool) {
	// A math function (calc / min / max / clamp) with percentage terms
	if css.IsMathFunctionWithPercent(argStr) {
		if result, ok := style.EvalMathWithBase(argStr, cbInlineSize); ok {
			return truncateLength(result), true
		}
		return 0, false
	}
	// Plain length (px, em, rem, vw, etc.)
	if v, ok := style.GetLengthForVal(argStr); ok {
		return truncateLength(v), true
	}
	// Percentage
	if pct, ok := css.ParsePercentage(argStr); ok {
		if cbInlineSize <= 0 {
			// Indefinite CB: percentage is unresolvable → treat as max-content.
			return 0, false
		}
		return truncateLength(pct / 100.0 * cbInlineSize), true
	}
	return 0, false
}

// ResolveFitContentInlineSize applies the CSS Sizing 3 §5.1.5 formula to a
// fit-content(<length-percentage>) value on the inline axis:
//
//	min(max-content, max(min-content, resolved-arg))
//
// When the argument is unresolvable (e.g. percentage against indefinite CB),
// returns max-content per CSS Sizing 3 §5.1.5 (treat as if arg ≥ max-content).
func ResolveFitContentInlineSize(fitContentVal string, style *css.Style, minMax MinMaxSizes, cbInlineSize float64) float64 {
	argStr, ok := css.ParseFitContentArg(fitContentVal)
	if !ok {
		// Malformed — fall back to shrink-to-fit (bare fit-content behaviour).
		return minMax.ShrinkToFit(cbInlineSize)
	}
	resolved, argOK := resolveFitContentArgInline(argStr, style, cbInlineSize)
	if !argOK {
		// Unresolvable percentage against indefinite CB → clamp to max-content.
		return minMax.MaxContent
	}
	// min(max-content, max(min-content, resolved))
	result := resolved
	if result < minMax.MinContent {
		result = minMax.MinContent
	}
	if result > minMax.MaxContent {
		result = minMax.MaxContent
	}
	return result
}

// resolveInitialBorderBoxBlockSize is the border-box block size
// CalculateInitialFragmentGeometry starts from, before aspect-ratio, or
// Indefinite: the element's own block size, or one its parent fixed
// (an override, a fixed block size such as an abspos box's from its
// insets). It needs no inline size, so intrinsic sizing can use it too
// (measureInlineMinMax, measureBlockMinMax).
// blockVal is the element's block-size value (logicalBlockSizeValue).
func resolveInitialBorderBoxBlockSize(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry, blockVal string) float64 {
	var borderBoxBlock float64 = Indefinite
	if parentFixesBlockSize(space) && !space.IsContentSuggestionLayout {
		// Parent algorithm (e.g., flex column) has determined the block-size
		// authoritatively: it overrides the box's own block-size
		// (ComputeBlockSizeForFragment, length_utils.cc:909-916 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		// Critical for sideways-lr: the CSS block property is 'width', and
		// without this override, the item's explicit width would replace the
		// flex-resolved size.
		borderBoxBlock = space.AvailableSize.BlockSize.Float64()
	} else if IsIntrinsicKeyword(blockVal) || css.IsFitContentFunction(blockVal) {
		// Treat as auto — layout will determine block-size from content.
		// fit-content(<L>) on the block axis resolves against the natural content
		// block-size (same as min-content/max-content/fit-content bare keyword).
		// The clamping is applied post-layout via ResolveMinBlockSizeWithIntrinsic /
		// ResolveMaxBlockSizeWithIntrinsic when the result feeds min/max-block-size.
	} else if space.IsContentSuggestionLayout {
		// §4.5 content suggestion: ignore the element's own explicit CSS
		// block-size — only content determines the size.
	} else if explicitBlock, ok := ResolveBlockSize(style, wdm, space, geom); ok {
		// CSS Tables: browsers (Blink, WebKit, Gecko) treat table/inline-table
		// height as border-box — the specified height already includes borders.
		// Per Blink's TableLayoutAlgorithm, table height is resolved with
		// kIncludingBorderPadding (border-box semantics).
		// Blink's UA sheet applies `box-sizing: border-box` to <table> elements
		// at the cascade level (element-name gated, not display-gated).
		// louis14 mirrors this in cascade.go:454-460, so all real tables have
		// border-box applied before author rules. For display:table divs or
		// content-box tables, box-sizing determines the semantic.
		borderBoxBlock = explicitBlock.Float64() + geom.BlockBorderPadding()
	} else if space.IsFixedBlockSize && !space.IsFixedBlockSizeIndefinite {
		// Parent (e.g. flex) has fixed the block-size. Check for max-block-size keywords
		// that override the fixed constraint (e.g. max-height: min-content).
		// Those of a box with an aspect ratio name the ratio's size, which
		// needs no content (contentBasedBlockSize).
		maxProp := "max-height"
		if wdm.IsVertical() {
			maxProp = "max-width"
		}
		useFixed := true
		if v, ok := style.Get(maxProp); ok && v != "" && v != "none" && !isUsableAspectRatio(style.GetAspectRatio()) {
			if _, resolved := ResolveMaxBlockSize(style, wdm, space, geom); !resolved {
				useFixed = false
			}
		}
		if useFixed {
			borderBoxBlock = space.AvailableSize.BlockSize.Float64()
		}
	}
	return borderBoxBlock
}

// parentFixesBlockSize reports whether the parent algorithm has determined the
// box's definite block-size whatever its own is, as flex layout does its
// items' main size: Blink's ConstraintSpace::IsFixedBlockSize less
// IsInitialBlockSizeIndefinite.
func parentFixesBlockSize(space ConstraintSpace) bool {
	return space.IsBlockSizeOverride && space.IsFixedBlockSize && !space.IsFixedBlockSizeIndefinite
}

// logicalBlockSizeProperty is the physical property that is the block
// size: height, or width in a vertical writing mode.
func logicalBlockSizeProperty(wdm WritingDirectionMode) string {
	if wdm.IsVertical() {
		return "width"
	}
	return "height"
}

// logicalInlineSizeProperty is the physical property that is the inline
// size: width, or height in a vertical writing mode.
func logicalInlineSizeProperty(wdm WritingDirectionMode) string {
	if wdm.IsVertical() {
		return "height"
	}
	return "width"
}

// logicalBlockSizeValue is the element's block-size property value.
func logicalBlockSizeValue(style *css.Style, wdm WritingDirectionMode) string {
	v, _ := style.Get(logicalBlockSizeProperty(wdm))
	return v
}

// clampDefiniteBorderBoxBlock clamps a definite border-box block size by
// min/max-block-size, max first so min wins (CSS 2.1 §10.7); Indefinite
// stays Indefinite. One the parent has fixed it has limited already
// (ComputeBlockSizeForFragment, length_utils.cc:909-916 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func clampDefiniteBorderBoxBlock(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry, borderBoxBlock float64) float64 {
	if borderBoxBlock == Indefinite || parentFixesBlockSize(space) {
		return borderBoxBlock
	}
	contentBlock := max(0, borderBoxBlock-geom.BlockBorderPadding())
	if maxBlockLU, ok := ResolveMaxBlockSize(style, wdm, space, geom); ok {
		contentBlock = min(contentBlock, maxBlockLU.Float64())
	}
	contentBlock = max(contentBlock, ResolveMinBlockSize(style, wdm, space, geom).Float64())
	return contentBlock + geom.BlockBorderPadding()
}
