package layout

import (
	"math"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
)

// ComputeBlockSizeForFragment returns the border-box block size of a box
// whose content is intrinsicContentBlockSize tall, and the block size of
// the content box that leaves. The box's own block lengths size the border
// box against border and padding alone, so a box shorter than its
// block-axis scrollbar is not grown by it: the scrollbar stays whole, the
// content box is empty, and the border box is smaller than border,
// scrollbar and padding together.
//
// Mirrors blink::ComputeBlockSizeForFragment (core/layout/length_utils.cc:
// 900-926 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) as BlockLayout-
// Algorithm::FinishLayout calls it, with BorderPadding() and an intrinsic
// size that includes border, scrollbar and padding: the size resolution of
// ComputeBlockSizeForFragmentInternal (:805-896: ResolveMainBlockLength
// :876-878, ComputeMinMaxBlockSizes :884-887, ClampSizeToMinAndMax :895).
// The declared block size is the one CalculateInitialFragmentGeometry
// resolved (geom.BorderBoxSize.BlockSize). Not here, decided by the caller
// first: a fixed block size (:909-916), a table cell (:918-919), a
// restricted table-cell child (:817-821).
func ComputeBlockSizeForFragment(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry, intrinsicContentBlockSize float64) (borderBoxBlockSize, contentBlockSize float64) {
	borderPadding := geom.borderPadding()
	blockScrollbar := geom.BlockScrollbarSum()
	// The sizes below are border-box sizes less border and padding: the
	// content box together with the scrollbar.
	intrinsicSize := intrinsicContentBlockSize + blockScrollbar
	size := intrinsicSize
	if geom.BorderBoxSize.BlockSize != Indefinite {
		size = max(0, geom.BorderBoxSize.BlockSize-borderPadding.BlockBorderPadding())
	}
	// CSS 2.1 §10.7: max first, then min, so min wins over a smaller max
	// (MinMaxSizes::ClampSizeToMinAndMax). The intrinsic keywords are the
	// intrinsic size.
	if maxSize, ok := ResolveMaxBlockSizeWithIntrinsic(style, wdm, space, borderPadding, intrinsicSize); ok {
		size = min(size, maxSize)
	}
	size = max(size, ResolveMinBlockSizeWithIntrinsic(style, wdm, space, borderPadding, intrinsicSize))
	return size + borderPadding.BlockBorderPadding(), max(0, size-blockScrollbar)
}

// CalculateChildAvailableSize returns the content-box size a box offers its
// children as available size: its border-box size shrunk by border,
// scrollbar and padding (an Indefinite block-size stays Indefinite). An
// anonymous space, or an anonymous block with an indefinite block-size,
// passes its own available block-size through. Mirrors Blink's
// CalculateChildAvailableSize (length_utils.cc:1773-1788 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func CalculateChildAvailableSize(space ConstraintSpace, node *LayoutInputNode, geom FragmentGeometry) LogicalSize {
	size := LogicalSize{
		InlineSize: max(0, geom.BorderBoxSize.InlineSize-geom.InlineBorderPadding()),
		BlockSize:  Indefinite,
	}
	if geom.BorderBoxSize.BlockSize != Indefinite {
		size.BlockSize = max(0, geom.BorderBoxSize.BlockSize-geom.BlockBorderPadding())
	}
	size.BlockSize = anonymousChildAvailableBlockSize(space, node, size.BlockSize)
	return size
}

// anonymousChildAvailableBlockSize is CalculateChildAvailableSize's
// anonymous step: an anonymous space, or an anonymous block whose child
// available block-size is indefinite, passes its own available block-size
// through (length_utils.cc:1781-1785 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func anonymousChildAvailableBlockSize(space ConstraintSpace, node *LayoutInputNode, blockSize float64) float64 {
	if space.IsAnonymous || (node != nil && node.IsAnonymous() && blockSize == Indefinite) {
		return space.AvailableSize.BlockSize.Float64()
	}
	return blockSize
}

// nodeDocument returns the document node is laid out in: that of its DOM
// node, or of the nearest ancestor that has one (an anonymous box has
// none). The result may be nil; html.Document's compatibility-mode readers
// take a nil document as one in no-quirks mode. Blink's
// LayoutInputNode::GetDocument (layout_input_node.h:208 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func nodeDocument(node *LayoutInputNode) *html.Document {
	for n := node; n != nil; n = n.parent {
		if n.DOMNode != nil {
			return n.DOMNode.GetDocument()
		}
	}
	return nil
}

// isInlineLevel reports whether node is an inline-level box: an inline box
// or an atomic inline. Floats and out-of-flow boxes are blockified, so
// never inline-level. BlockNode::IsInlineLevel (block_node.cc:1348-1350 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1321-1323 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which reads
// LayoutObject::IsInline (layout_object.h:1377-1380 @ a9f50e52).
func isInlineLevel(node *LayoutInputNode) bool {
	style := node.Style()
	return style != nil && (style.IsAtomicInlineDisplay() || IsLayoutInline(style, node.DOMNode))
}

// isQuirkyAndFillsViewport reports whether node fills the viewport: the
// box of the document element or of a <body>, in a quirks-mode document,
// that is not out of flow, floating or inline-level
// (https://quirks.spec.whatwg.org/#the-body-element-fills-the-html-element-quirk).
// Mirrors BlockNode::IsQuirkyAndFillsViewport (core/layout/block_node.h:
// 160-174 @ feb46ee808abee961e9321277b70b55697d3f8ad, :164-178 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); LayoutObject::IsBody is any
// HTML <body> (core/layout/layout_object.h:1050-1053 @ a9f50e52). The
// element test comes first here: it is the cheap one.
func isQuirkyAndFillsViewport(node *LayoutInputNode) bool {
	if node == nil || node.IsAnonymous() ||
		!(node.IsDocumentElement() || node.DOMNode.HasHTMLTagName("body")) {
		return false
	}
	if node.IsFloatingOrOutOfFlowPositioned() || isInlineLevel(node) {
		return false
	}
	return nodeDocument(node).InQuirksMode()
}

// isLayoutBlock reports whether node's box is a LayoutBlock: a block
// container, a flex or grid container or a table. An inline box, a
// replaced box, a table row and a row group are LayoutBoxes that are not
// (a table column has no box here).
func isLayoutBlock(node *LayoutInputNode) bool {
	style := node.Style()
	if style == nil || node.IsText() || node.IsReplaced() || IsLayoutInline(style, node.DOMNode) {
		return false
	}
	switch style.GetDisplay() {
	case css.DisplayNone, css.DisplayContents,
		css.DisplayTableRow, css.DisplayTableRowGroup, css.DisplayTableHeaderGroup,
		css.DisplayTableFooterGroup:
		return false
	}
	return true
}

// hasAutoLogicalHeight reports whether style's block size is auto
// (ComputedStyle::LogicalHeight().IsAuto(), style/computed_style.h:1277-1279
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :1330-1332 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasAutoLogicalHeight(style *css.Style) bool {
	return isAutoSizeValue(style, logicalBlockSizeProperty(NewWritingDirectionMode(style)))
}

// calculateDefaultBlockSize is the border-box block size of a box that
// fills the viewport, before its children are laid out: the available block
// size less its own margins, and no less than border, scrollbar and
// padding. Its children resolve their block percentages against it.
// Indefinite for every other box, and for a fragment that resumes after a
// break. Mirrors blink::CalculateDefaultBlockSize (core/layout/
// length_utils.cc:1662-1675 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :1658-1671 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); as there, an
// indefinite available size is not told apart, and leaves border, scrollbar
// and padding.
func calculateDefaultBlockSize(space ConstraintSpace, node *LayoutInputNode, style *css.Style, wdm WritingDirectionMode, geom FragmentGeometry) float64 {
	if !isQuirkyAndFillsViewport(node) || space.BreakToken.IsBreakInside() {
		return Indefinite
	}
	margins := ResolveMargins(style, wdm, space.AvailableSize.InlineSize.Float64())
	return max(space.AvailableSize.BlockSize.Float64()-margins.BlockSum(), 0, geom.BlockBorderPadding())
}

// clampIntrinsicBlockSizeToFillViewport is the quirks-mode step of
// blink::ClampIntrinsicBlockSize (core/layout/length_utils.cc:1893-1905 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1887-1899 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the content of an auto-height
// box that fills the viewport is at least the available block size less
// the box's margins, where that size is definite
// (https://quirks.spec.whatwg.org/#the-html-element-fills-the-viewport-quirk,
// #the-body-element-fills-the-html-element-quirk). marginBlockSum is what
// BlockLayoutAlgorithm::CalculateQuirkyBodyMarginBlockSum gave, the margins
// of a <body> as they collapse; without one (hasMarginBlockSum false) the
// box's own margins are summed. intrinsicContentBlockSize and the result
// are content-box sizes, where Blink's include border, scrollbar and
// padding. The caller applies size containment first (:1885-1891 @
// feb46ee8), which the quirk does not override. Block layout alone calls
// this and calculateDefaultBlockSize: an <html> or <body> that is a flex or
// grid container, a fieldset, a multicol or a table does not fill the
// viewport yet.
func clampIntrinsicBlockSizeToFillViewport(space ConstraintSpace, node *LayoutInputNode, style *css.Style, wdm WritingDirectionMode, geom FragmentGeometry, intrinsicContentBlockSize, marginBlockSum float64, hasMarginBlockSum bool) float64 {
	if space.BreakToken.IsBreakInside() || !isQuirkyAndFillsViewport(node) ||
		!hasAutoLogicalHeight(style) || space.AvailableSize.BlockSize.Float64() == Indefinite {
		return intrinsicContentBlockSize
	}
	if !hasMarginBlockSum {
		marginBlockSum = ResolveMargins(style, wdm, space.AvailableSize.InlineSize.Float64()).BlockSum()
	}
	borderBox := max(0, space.AvailableSize.BlockSize.Float64()-marginBlockSum)
	return max(intrinsicContentBlockSize, borderBox-geom.BlockBorderPadding())
}

// css.Style returns a length's float value; the layout algorithms take it as
// a LayoutUnit (truncateLength), as Blink's length_utils converts
// ComputedStyle's. What is summed against a truncated size has to be
// truncated too, or content that fits exactly no longer does.

// resolveGap is css.Style.ResolveGap as a LayoutUnit, 0 when normal (ResolveColumnGapLength
// and ResolveRowGapLength, length_utils.cc:1348-1368 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func resolveGap(style *css.Style, prop string, base float64) float64 {
	gap, _ := style.ResolveGap(prop, base)
	return truncateLength(gap)
}

// columnGapForMulticol and rowGapForMulticol are the gaps between a
// multicol's columns and between its column rows, 1em when normal
// (ResolveColumnGapForMulticol and ResolveRowGapForMulticol,
// length_utils.cc:1356-1374 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func columnGapForMulticol(style *css.Style, base float64) float64 {
	return truncateLength(style.GetColumnGapMulticolWithBase(base))
}

func rowGapForMulticol(style *css.Style, base float64) float64 {
	return truncateLength(style.GetRowGapMulticolWithBase(base))
}

// columnWidth is column-width, 0 when auto (ResolveUsedColumnCount,
// length_utils.cc:1311-1321 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func columnWidth(style *css.Style) float64 {
	return truncateLength(style.GetColumnWidth())
}

// ColumnInlineProgression is the inline offset from one column of a
// multicol container with style to the next: the used column inline-size
// plus the column gap, both resolved against availableSize (the multicol's
// content inline-size). Mirrors Blink's ColumnInlineProgression
// (length_utils.cc:1400-1404 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ColumnInlineProgression(style *css.Style, availableSize float64) float64 {
	gap := columnGapForMulticol(style, availableSize)
	_, columnInlineSize := resolveColumnCount(availableSize, style.GetColumnCount(), columnWidth(style), gap)
	return columnInlineSize + gap
}

// ReplacedSizeMode selects which lengths ComputeReplacedSize ignores.
// Mirrors Blink's ReplacedSizeMode (length_utils.h:384-388 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ReplacedSizeMode int

const (
	ReplacedSizeModeNormal ReplacedSizeMode = iota
	// ReplacedSizeModeIgnoreInlineLengths is used for the min/max-content
	// size.
	ReplacedSizeModeIgnoreInlineLengths
	// ReplacedSizeModeIgnoreBlockLengths is used for the "intrinsic"
	// block-size.
	ReplacedSizeModeIgnoreBlockLengths
)

// replacedLengthKind classifies a sizing property value the way Blink's
// ResolveInlineLengthInternal / ResolveBlockLengthInternal switch on
// Length::GetType (length_utils.cc:29-286 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The cascade has already
// unprefixed the keywords and turned `stretch` into 100%
// (normalizeVendorPrefixedValue), so stretch is reached only as the
// auto_length.
type replacedLengthKind int

const (
	replacedLengthAuto replacedLengthKind = iota
	replacedLengthNone
	replacedLengthSpecified // fixed, percent or calc
	replacedLengthMinContent
	replacedLengthMaxContent
	replacedLengthFitContent
	replacedLengthStretch
)

func classifyReplacedLength(val string) replacedLengthKind {
	switch strings.TrimSpace(val) {
	case "", "auto":
		return replacedLengthAuto
	case "none":
		return replacedLengthNone
	case "min-content":
		return replacedLengthMinContent
	case "max-content":
		return replacedLengthMaxContent
	case "fit-content":
		return replacedLengthFitContent
	}
	if css.IsFitContentFunction(val) {
		// fit-content(<length-percentage>) clamps by the min/max-content
		// sizes, which are equal for a replaced box: it resolves like
		// fit-content.
		return replacedLengthFitContent
	}
	return replacedLengthSpecified
}

// replacedLengthLayoutMax is Blink's LayoutUnit::Max(): an unbounded max.
var replacedLengthLayoutMax = math.Inf(1)

// ClampSizeToMinAndMax clamps size to [MinContent, MaxContent], the minimum
// winning. Mirrors Blink's MinMaxSizes::ClampSizeToMinAndMax
// (min_max_sizes.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (mm MinMaxSizes) ClampSizeToMinAndMax(size float64) float64 {
	return max(mm.MinContent, min(size, mm.MaxContent))
}

// Encompass raises both sizes to at least value. Mirrors Blink's
// MinMaxSizes::Encompass (min_max_sizes.h:32-35 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (mm *MinMaxSizes) Encompass(value float64) {
	mm.MinContent = max(mm.MinContent, value)
	mm.MaxContent = max(mm.MaxContent, value)
}

// Constrain lowers both sizes to at most value. Mirrors Blink's
// MinMaxSizes::Constrain (min_max_sizes.h:38-41 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (mm *MinMaxSizes) Constrain(value float64) {
	mm.MinContent = min(mm.MinContent, value)
	mm.MaxContent = min(mm.MaxContent, value)
}

// isIndefiniteInlineSize reports whether an available inline-size is
// Blink's kIndefiniteSize: negative, or the saturated LayoutUnit a
// louis14 max-content measurement width (1e9) is stored as.
func isIndefiniteInlineSize(v float64) bool {
	return v < 0 || v >= layoutunit.MaxValue.Float64()
}

type replacedLengthType int

const (
	replacedLengthTypeMin replacedLengthType = iota
	replacedLengthTypeMain
	replacedLengthTypeMax
)

// replacedLengthResolver resolves the sizing properties of a replaced box,
// all border-box, in the box's writing mode. Mirrors the
// ResolveMain/Min/MaxInlineLength and ResolveMain/Min/MaxBlockLength
// helpers (length_utils.h:111-250 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) over louis14's content-box
// Resolve*Size helpers.
//
// Stretch subtracts the box's margins from the available size, as Blink
// does: the parents of a replaced box pass a margin-inclusive available
// inline-size (the block container's child space, the line's atomic
// inline, a grid area), although louis14's block container passes its
// other children a margin-free one.
type replacedLengthResolver struct {
	style   *css.Style
	wdm     WritingDirectionMode
	space   ConstraintSpace
	geom    FragmentGeometry
	bp      LogicalEdges
	margins LogicalEdges
}

func newReplacedLengthResolver(style *css.Style, space ConstraintSpace) replacedLengthResolver {
	wdm := space.WritingDirection
	geom := replacedFragmentGeometry(style, wdm, space)
	return replacedLengthResolver{
		style:   style,
		wdm:     wdm,
		space:   space,
		geom:    geom,
		bp:      geom.BorderBoxPadding(),
		margins: ResolveMargins(style, wdm, space.PercentageResolutionInlineSize),
	}
}

func (r replacedLengthResolver) inlineProperty(kind string) string {
	if r.wdm.IsVertical() {
		return kind + "height"
	}
	return kind + "width"
}

// kind is the classified value of prop, an auto value taking autoKind.
func (r replacedLengthResolver) kind(prop string, autoKind replacedLengthKind) replacedLengthKind {
	v, _ := r.style.Get(prop)
	if kind := classifyReplacedLength(v); kind != replacedLengthAuto {
		return kind
	}
	return autoKind
}

// stretchInline is ResolveInlineLengthInternal's kStretch case
// (length_utils.cc:46-65 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r replacedLengthResolver) stretchInline() float64 {
	available := r.space.AvailableSize.InlineSize.Float64()
	if isIndefiniteInlineSize(available) {
		return Indefinite
	}
	return max(r.bp.InlineSum(), available-r.margins.InlineSum())
}

// resolveInline is ResolveInlineLengthInternal (length_utils.cc:29-160 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for a replaced box: sizes is
// its MinMaxSizesFunc, autoKind the auto_length.
func (r replacedLengthResolver) resolveInline(prop string, lengthType replacedLengthType, autoKind replacedLengthKind, sizes func() float64) float64 {
	switch r.kind(prop, autoKind) {
	case replacedLengthStretch:
		return r.stretchInline()
	case replacedLengthSpecified:
		// The Resolve*InlineSize helpers apply ResolveInlineLengthInternal's
		// indefinite-percentage rule (length_utils.cc:66-77).
		var content layoutunit.LayoutUnit
		ok := true
		switch lengthType {
		case replacedLengthTypeMin:
			content = ResolveMinInlineSize(r.style, r.wdm, r.space, r.geom)
		case replacedLengthTypeMain:
			content, ok = ResolveInlineSize(r.style, r.wdm, r.space, r.geom)
		case replacedLengthTypeMax:
			content, ok = ResolveMaxInlineSize(r.style, r.wdm, r.space, r.geom)
		}
		if !ok {
			return Indefinite
		}
		return content.Float64() + r.bp.InlineSum()
	case replacedLengthMinContent, replacedLengthMaxContent:
		return sizes()
	case replacedLengthFitContent:
		if lengthType == replacedLengthTypeMain && isIndefiniteInlineSize(r.space.AvailableSize.InlineSize.Float64()) {
			return Indefinite
		}
		// min-content and max-content are both the replaced size, so
		// shrink-to-fit returns it whatever the available size.
		return sizes()
	case replacedLengthAuto:
		if lengthType == replacedLengthTypeMin {
			return r.bp.InlineSum()
		}
	}
	return Indefinite
}

// resolveBlock is ResolveBlockLengthInternal (length_utils.cc:162-286 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for a replaced box: blockSize
// is its BlockSizeFunc, autoKind the auto_length.
func (r replacedLengthResolver) resolveBlock(prop string, lengthType replacedLengthType, autoKind replacedLengthKind, blockSize func() float64) float64 {
	switch r.kind(prop, autoKind) {
	case replacedLengthStretch:
		available := r.space.AvailableSize.BlockSize.Float64()
		if available < 0 {
			if lengthType == replacedLengthTypeMain {
				return blockSize()
			}
			return Indefinite
		}
		return max(r.bp.BlockSum(), available-r.margins.BlockSum())
	case replacedLengthSpecified:
		var content layoutunit.LayoutUnit
		ok := true
		switch lengthType {
		case replacedLengthTypeMin:
			content = ResolveMinBlockSize(r.style, r.wdm, r.space, r.geom)
		case replacedLengthTypeMain:
			if content, ok = ResolveBlockSize(r.style, r.wdm, r.space, r.geom); !ok {
				// A percentage against an indefinite size behaves as
				// the content size.
				return blockSize()
			}
		case replacedLengthTypeMax:
			content, ok = ResolveMaxBlockSize(r.style, r.wdm, r.space, r.geom)
		}
		if !ok {
			return Indefinite
		}
		return content.Float64() + r.bp.BlockSum()
	case replacedLengthMinContent, replacedLengthMaxContent, replacedLengthFitContent:
		return blockSize()
	case replacedLengthAuto:
		if lengthType == replacedLengthTypeMin {
			return r.bp.BlockSum()
		}
	}
	return Indefinite
}

// minMaxInline is the border-box min/max inline-sizes, the max
// encompassing the min (ResolveMinInlineLength / ResolveMaxInlineLength,
// length_utils.h:111-141 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r replacedLengthResolver) minMaxInline(sizes func() float64) MinMaxSizes {
	mm := MinMaxSizes{
		MinContent: r.resolveInline(r.inlineProperty("min-"), replacedLengthTypeMin, replacedLengthAuto, sizes),
		MaxContent: r.resolveInline(r.inlineProperty("max-"), replacedLengthTypeMax, replacedLengthAuto, sizes),
	}
	return r.encompass(mm, r.bp.InlineSum())
}

// minMaxBlock is the border-box min/max block-sizes, the max encompassing
// the min (ResolveMinBlockLength / ResolveMaxBlockLength,
// length_utils.h:175-220 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Their percentages resolve against percentageResolutionBlockSize, the
// helpers' override_percentage_resolution_size.
func (r replacedLengthResolver) minMaxBlock(blockSize func() float64, percentageResolutionBlockSize layoutunit.LayoutUnit) MinMaxSizes {
	r.space.PercentageResolutionSize.BlockSize = percentageResolutionBlockSize
	mm := MinMaxSizes{
		MinContent: r.resolveBlock(minBlockProperty(r.wdm), replacedLengthTypeMin, replacedLengthAuto, blockSize),
		MaxContent: r.resolveBlock(maxBlockProperty(r.wdm), replacedLengthTypeMax, replacedLengthAuto, blockSize),
	}
	return r.encompass(mm, r.bp.BlockSum())
}

// encompass maps an indefinite min to bpSum and an indefinite max to
// unbounded, and makes the max encompass the min.
func (r replacedLengthResolver) encompass(mm MinMaxSizes, bpSum float64) MinMaxSizes {
	if mm.MinContent == Indefinite {
		mm.MinContent = bpSum
	}
	if mm.MaxContent == Indefinite {
		mm.MaxContent = replacedLengthLayoutMax
	}
	mm.MaxContent = max(mm.MinContent, mm.MaxContent)
	return mm
}

// replacedMinMaxSizes are the border-box min and max sizes of a replaced box
// laid out in space, its natural size standing in for a content-based limit.
// A box with an aspect-ratio takes its content size from the ratio, which is
// not modelled here, so its content-based limits do not apply.
func replacedMinMaxSizes(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace) (inline, block MinMaxSizes) {
	style := node.Style()
	r := newReplacedLengthResolver(style, space)
	natural := lazyOnce(func() LogicalSize {
		if style.GetAspectRatio().IsSet {
			return LogicalSize{InlineSize: Indefinite, BlockSize: Indefinite}
		}
		return newReplacedSizer(ctx, node, r).naturalSize
	})
	return r.minMaxInline(func() float64 { return natural().InlineSize }),
		r.minMaxBlock(func() float64 { return natural().BlockSize }, space.PercentageResolutionSize.BlockSize)
}

// InlineSizeFromAspectRatio is the border-box inline-size blockSize (also
// border-box) transfers through aspectRatio. Mirrors Blink's
// InlineSizeFromAspectRatio (length_utils.cc:288-299 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func InlineSizeFromAspectRatio(bp LogicalEdges, aspectRatio LogicalSize, borderBox bool, blockSize float64) float64 {
	if borderBox {
		return max(bp.InlineSum(), blockSize*aspectRatio.InlineSize/aspectRatio.BlockSize)
	}
	return (blockSize-bp.BlockSum())*aspectRatio.InlineSize/aspectRatio.BlockSize + bp.InlineSum()
}

// BlockSizeFromAspectRatio is the border-box block-size inlineSize (also
// border-box) transfers through aspectRatio. Mirrors Blink's
// BlockSizeFromAspectRatio (length_utils.cc:301-312 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func BlockSizeFromAspectRatio(bp LogicalEdges, aspectRatio LogicalSize, borderBox bool, inlineSize float64) float64 {
	if borderBox {
		return max(bp.BlockSum(), inlineSize*aspectRatio.BlockSize/aspectRatio.InlineSize)
	}
	return (inlineSize-bp.InlineSum())*aspectRatio.BlockSize/aspectRatio.InlineSize + bp.BlockSum()
}

// ComputeTransferredMinMaxInlineSizes transfers the block min/max sizes
// through aspectRatio. Mirrors Blink's ComputeTransferredMinMaxInlineSizes
// (length_utils.cc:695-715 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ComputeTransferredMinMaxInlineSizes(aspectRatio LogicalSize, blockMinMax MinMaxSizes, bp LogicalEdges, borderBox bool) MinMaxSizes {
	transferred := MinMaxSizes{MinContent: 0, MaxContent: replacedLengthLayoutMax}
	if blockMinMax.MinContent > 0 {
		transferred.MinContent = InlineSizeFromAspectRatio(bp, aspectRatio, borderBox, blockMinMax.MinContent)
	}
	if blockMinMax.MaxContent != replacedLengthLayoutMax {
		transferred.MaxContent = InlineSizeFromAspectRatio(bp, aspectRatio, borderBox, blockMinMax.MaxContent)
	}
	transferred.MaxContent = max(transferred.MaxContent, transferred.MinContent)
	return transferred
}

// ComputeTransferredMinMaxBlockSizes transfers the inline min/max sizes
// through aspectRatio. Mirrors Blink's ComputeTransferredMinMaxBlockSizes
// (length_utils.cc:717-736 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :719-738 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func ComputeTransferredMinMaxBlockSizes(aspectRatio LogicalSize, inlineMinMax MinMaxSizes, bp LogicalEdges, borderBox bool) MinMaxSizes {
	transferred := MinMaxSizes{MinContent: 0, MaxContent: replacedLengthLayoutMax}
	if inlineMinMax.MinContent > 0 {
		transferred.MinContent = BlockSizeFromAspectRatio(bp, aspectRatio, borderBox, inlineMinMax.MinContent)
	}
	if inlineMinMax.MaxContent != replacedLengthLayoutMax {
		transferred.MaxContent = BlockSizeFromAspectRatio(bp, aspectRatio, borderBox, inlineMinMax.MaxContent)
	}
	transferred.MaxContent = max(transferred.MaxContent, transferred.MinContent)
	return transferred
}

// logicalAspectRatio converts a physical width:height ratio to the logical
// inline:block ratio of wdm.
func logicalAspectRatio(width, height float64, wdm WritingDirectionMode) LogicalSize {
	if wdm.IsVertical() {
		return LogicalSize{InlineSize: height, BlockSize: width}
	}
	return LogicalSize{InlineSize: width, BlockSize: height}
}

// isEmptyAspectRatio is LogicalSize::IsEmpty for an aspect ratio.
func isEmptyAspectRatio(r LogicalSize) bool {
	return r.InlineSize <= 0 || r.BlockSize <= 0
}

// boxSizingForAspectRatio reports whether the aspect-ratio of style
// applies to the border box: only a bare `aspect-ratio: <ratio>` uses
// box-sizing. Mirrors ComputedStyle::BoxSizingForAspectRatio
// (computed_style.h:2623-2628 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func boxSizingForAspectRatio(style *css.Style) bool {
	if ar := style.GetAspectRatio(); !ar.IsSet || ar.Auto {
		return false
	}
	return style.GetBoxSizing() == "border-box"
}

// replacedPhysicalAspectRatio is the preferred aspect ratio (physical
// width / height) of a replaced box with natural sizing info: a bare
// `aspect-ratio: <ratio>`, else its natural ratio when no size containment
// applies, else the ratio of `auto && <ratio>`. Mirrors Blink's
// BlockNode::GetReplacedAspectRatio (block_node.cc:1329-1354 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func replacedPhysicalAspectRatio(style *css.Style, info NaturalSizingInfo) css.AspectRatio {
	ar := style.GetAspectRatio()
	if ar.IsSet && !ar.Auto {
		return ar
	}
	if !style.ShouldApplySizeContainment() && !style.ShouldApplyInlineSizeContainment() &&
		!info.AspectRatio.IsEmpty() {
		return css.AspectRatio{IsSet: true, Width: info.ratio(), Height: 1}
	}
	return ar
}

// replacedAspectRatio is replacedPhysicalAspectRatio as a logical size.
func replacedAspectRatio(style *css.Style, info NaturalSizingInfo, wdm WritingDirectionMode) LogicalSize {
	if ar := replacedPhysicalAspectRatio(style, info); ar.IsSet {
		return logicalAspectRatio(ar.Width, ar.Height, wdm)
	}
	return LogicalSize{}
}

// boxAspectRatio is the preferred aspect ratio (physical width / height) the
// layout algorithms size node with: a replaced box's from
// replacedPhysicalAspectRatio, where `auto && <ratio>` yields to a natural
// ratio; any other box's from its aspect-ratio <ratio> (`auto && <ratio>`
// included, as it has no natural ratio). Blink's algorithms read the
// replaced form through ComputeReplacedSize and the style form otherwise
// (e.g. FlexLayoutAlgorithm's BlockSizeFunc, flex_layout_algorithm.cc:894-910
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); this is the one accessor for
// callers that need the ratio itself.
func boxAspectRatio(ctx *LayoutContext, node *LayoutInputNode, style *css.Style) css.AspectRatio {
	if node != nil && node.IsReplaced() {
		return replacedPhysicalAspectRatio(style, GetNaturalSizingInfo(ctx, node))
	}
	return style.GetAspectRatio()
}

// replacedIntrinsicSize is the content-box natural size of a replaced box
// with natural sizing info, each axis reported only when it has one. A
// size-contained axis takes its override (contain-intrinsic-size), else 0.
// Mirrors Blink's LayoutInputNode::IntrinsicSize and GetOverrideIntrinsicSize
// (layout_input_node.cc:153-183, :236-253 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// A default size (info.IsDefaultSize) differs: a contained axis without a
// length keeps it, and a length is a content size, to which the box's
// scrollbar is added. Mirrors CalculateMinMaxSizesIgnoringChildren and
// CalculateIntrinsicBlockSizeIgnoringChildren (length_utils.cc:1904-1967 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose override precedes the
// default size and is added to border_scrollbar_padding.
func replacedIntrinsicSize(style *css.Style, info NaturalSizingInfo, wdm WritingDirectionMode) (inline float64, hasInline bool, block float64, hasBlock bool) {
	w, hasW := info.Size.Width, info.HasWidth
	h, hasH := info.Size.Height, info.HasHeight
	inlineScrollbar, blockScrollbar := info.Scrollbar.Width, info.Scrollbar.Height
	if wdm.IsVertical() {
		w, hasW, h, hasH = h, hasH, w, hasW
		inlineScrollbar, blockScrollbar = blockScrollbar, inlineScrollbar
	}
	if size, hasLength, contained := overrideIntrinsicContentInlineSize(style, wdm); contained && (hasLength || !info.IsDefaultSize) {
		w, hasW = size+inlineScrollbar, true
	}
	if size, hasLength, contained := overrideIntrinsicContentBlockSize(style, wdm); contained && (hasLength || !info.IsDefaultSize) {
		h, hasH = size+blockScrollbar, true
	}
	return w, hasW, h, hasH
}

// overrideIntrinsicContentInlineSize is the intrinsic content inline-size an
// inline-size-contained box takes: its contain-intrinsic inline length, else
// 0. hasLength is whether it has that length, which every algorithm takes
// whole; contained is false when inline-size containment does not apply.
// Mirrors LayoutBox::OverrideIntrinsicContentInlineSize (layout_box.cc:
// 1271-1302 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), indefinite without
// a length, its pixels truncated to LayoutUnit (:1299, :1333), together with
// GetOverrideIntrinsicSize's zero for a contained
// axis without one; the inline axis is width in a horizontal writing mode
// (ComputedStyle::ContainIntrinsicInlineSize). louis14 wires it into
// replaced sizing and the intrinsic inline sizes (measureNodeContentMinMax);
// LOU-641 tracks the non-replaced block-size path.
func overrideIntrinsicContentInlineSize(style *css.Style, wdm WritingDirectionMode) (size float64, hasLength, contained bool) {
	if !style.ShouldApplySizeContainment() && !style.ShouldApplyInlineSizeContainment() {
		return 0, false, false
	}
	if wdm.IsVertical() {
		size, hasLength = style.ContainIntrinsicHeight()
	} else {
		size, hasLength = style.ContainIntrinsicWidth()
	}
	return truncateLength(size), hasLength, true
}

// overrideIntrinsicContentBlockSize is overrideIntrinsicContentInlineSize
// for the block axis, contained under full size containment
// (LayoutBox::OverrideIntrinsicContentBlockSize, layout_box.cc:1305-1336).
func overrideIntrinsicContentBlockSize(style *css.Style, wdm WritingDirectionMode) (size float64, hasLength, contained bool) {
	if !style.ShouldApplySizeContainment() {
		return 0, false, false
	}
	if wdm.IsVertical() {
		size, hasLength = style.ContainIntrinsicWidth()
	} else {
		size, hasLength = style.ContainIntrinsicHeight()
	}
	return truncateLength(size), hasLength, true
}

// replacedDefaultNaturalSize is the 300x150 default natural size, logical.
// Mirrors Blink's ComputeDefaultNaturalSize (length_utils.cc:946-951 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); zoom is not modelled.
func replacedDefaultNaturalSize(wdm WritingDirectionMode) LogicalSize {
	return logicalAspectRatio(300, 150, wdm)
}

// computeNormalizedNaturalSize returns the border-box natural size,
// reflecting a single natural size through the aspect ratio and coercing
// the natural block-size to the ratio; ok is false when there is only a
// ratio. Mirrors Blink's ComputeNormalizedNaturalSize (length_utils.cc:
// 964-1008 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func computeNormalizedNaturalSize(style *css.Style, info NaturalSizingInfo, wdm WritingDirectionMode, bp LogicalEdges, borderBox bool, aspectRatio LogicalSize) (LogicalSize, bool) {
	inline, hasInline, block, hasBlock := replacedIntrinsicSize(style, info, wdm)
	noRatio := isEmptyAspectRatio(aspectRatio)
	if hasInline {
		inline += bp.InlineSum()
	} else if noRatio {
		inline, hasInline = replacedDefaultNaturalSize(wdm).InlineSize+bp.InlineSum(), true
	}
	if hasBlock {
		block += bp.BlockSum()
	} else if noRatio {
		block, hasBlock = replacedDefaultNaturalSize(wdm).BlockSize+bp.BlockSum(), true
	}
	if !hasInline && hasBlock {
		inline, hasInline = InlineSizeFromAspectRatio(bp, aspectRatio, borderBox, block), true
	}
	if hasInline && (!hasBlock || !noRatio) {
		block, hasBlock = BlockSizeFromAspectRatio(bp, aspectRatio, borderBox, inline), true
	}
	if hasInline && hasBlock {
		return LogicalSize{InlineSize: inline, BlockSize: block}, true
	}
	return LogicalSize{}, false
}

// replacedFragmentGeometry is the border and padding a replaced box's size
// is resolved against, with no scrollbar: only a scroll container reserves
// one (ComputeScrollbarsForNonAnonymous, length_utils.cc:1543-1550 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The one replaced box here that
// can be one, a textarea (html.NeverScrolls), gets its scrollbar from
// CalculateInitialFragmentGeometry, inside the resolved border box.
func replacedFragmentGeometry(style *css.Style, wdm WritingDirectionMode, space ConstraintSpace) FragmentGeometry {
	geom := ComputeFragmentGeometry(style, wdm, space.PercentageResolutionInlineSize)
	geom.Scrollbar = LogicalEdges{}
	return geom
}

// replacedSizer holds what ComputeReplacedSizeInternal reads whatever its
// mode: the resolver, the aspect ratio and the normalized natural size.
type replacedSizer struct {
	r              replacedLengthResolver
	borderBox      bool
	aspectRatio    LogicalSize
	noRatio        bool
	naturalSize    LogicalSize
	hasNaturalSize bool
	// node is the replaced box, for its document's compatibility mode.
	node *LayoutInputNode
}

// ComputeReplacedSize returns the border-box size of a replaced box laid
// out in space. Mirrors Blink's ComputeReplacedSize (length_utils.cc:
// 1232-1275 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), but for the zoom of
// a document element's percentage lengths (:1259-1272). The border and
// padding are the box's own (replacedFragmentGeometry).
func ComputeReplacedSize(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace, mode ReplacedSizeMode) LogicalSize {
	style := node.Style()
	r := newReplacedLengthResolver(style, space)
	// An SVG image's document element takes its container size
	// (length_utils.cc:1238-1249 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if ctx != nil && !ctx.SVGRootContainerSize.IsEmpty() &&
		IsInlineSVG(node) && node.IsDocumentElement() {
		size := ToLogicalSize(geomSizeToOld(ctx.SVGRootContainerSize), r.wdm.WM)
		size.InlineSize += r.bp.InlineSum()
		size.BlockSize += r.bp.BlockSum()
		return size
	}
	// :1251-1257, same SHA.
	if ctx != nil && ctx.SVGRootFillsFrame && IsInlineSVG(node) && node.IsDocumentElement() {
		frame := ToLogicalSize(PhysicalSize{Width: ctx.ViewportWidth, Height: ctx.ViewportHeight}, r.wdm.WM)
		return LogicalSize{InlineSize: space.AvailableSize.InlineSize.Float64(), BlockSize: frame.BlockSize}
	}
	return newReplacedSizer(ctx, node, r).computeReplacedSizeInternal(mode)
}

// newReplacedSizer is r with node's aspect ratio and natural size.
func newReplacedSizer(ctx *LayoutContext, node *LayoutInputNode, r replacedLengthResolver) replacedSizer {
	style := node.Style()
	info := GetNaturalSizingInfo(ctx, node)
	s := replacedSizer{r: r, borderBox: boxSizingForAspectRatio(style), node: node}
	s.aspectRatio = replacedAspectRatio(style, info, r.wdm)
	s.noRatio = isEmptyAspectRatio(s.aspectRatio)
	s.naturalSize, s.hasNaturalSize = computeNormalizedNaturalSize(style, info, r.wdm, r.bp, s.borderBox, s.aspectRatio)
	return s
}

// lazyOnce memoizes f: ComputeReplacedSizeInternal's size functions, and
// the content sizes of applyMinMaxInlineSizes, may be read by the min, max
// and main lengths alike.
func lazyOnce[T any](f func() T) func() T {
	var v T
	done := false
	return func() T {
		if !done {
			v, done = f(), true
		}
		return v
	}
}

// computeReplacedSizeInternal mirrors Blink's ComputeReplacedSizeInternal
// (length_utils.cc:1012-1229 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s replacedSizer) computeReplacedSizeInternal(mode ReplacedSizeMode) LogicalSize {
	r, bp, space := s.r, s.r.bp, s.r.space

	blockSizeFunc := lazyOnce(func() float64 {
		if s.noRatio {
			return s.naturalSize.BlockSize
		}
		if mode == ReplacedSizeModeNormal {
			return s.computeReplacedSizeInternal(ReplacedSizeModeIgnoreBlockLengths).BlockSize
		}
		if s.hasNaturalSize {
			return s.naturalSize.BlockSize
		}
		return Indefinite
	})

	blockMinMax := MinMaxSizes{MinContent: 0, MaxContent: replacedLengthLayoutMax}
	replacedBlock, hasReplacedBlock := 0.0, false
	if mode != ReplacedSizeModeIgnoreBlockLengths {
		// In a quirks-mode document the min and max block-sizes of a
		// replaced box that is not out-of-flow resolve their percentages
		// against the available block-size, not the percentage-resolution
		// one, which the quirk passes through auto-height boxes
		// (length_utils.cc:1050-1059 @
		// feb46ee808abee961e9321277b70b55697d3f8ad; :1048-1057 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		minMaxPercentageResolutionBlockSize := space.PercentageResolutionSize.BlockSize
		if !r.style.HasOutOfFlowPosition() && nodeDocument(s.node).InQuirksMode() {
			minMaxPercentageResolutionBlockSize = space.AvailableSize.BlockSize
		}
		blockMinMax = r.minMaxBlock(blockSizeFunc, minMaxPercentageResolutionBlockSize)
		if space.IsFixedBlockSize && !space.IsFixedBlockSizeIndefinite {
			replacedBlock, hasReplacedBlock = space.AvailableSize.BlockSize.Float64(), true
		} else {
			autoBlock := replacedLengthFitContent
			if space.BlockAutoBehavior != AutoSizeBehaviorFitContent {
				autoBlock = replacedLengthStretch
			}
			if blockSize := r.resolveBlock(logicalBlockSizeProperty(r.wdm), replacedLengthTypeMain, autoBlock, blockSizeFunc); blockSize != Indefinite {
				replacedBlock, hasReplacedBlock = blockMinMax.ClampSizeToMinAndMax(blockSize), true
			}
		}
	}

	transferredMinMax := MinMaxSizes{MinContent: 0, MaxContent: replacedLengthLayoutMax}
	if !s.noRatio {
		transferredMinMax = ComputeTransferredMinMaxInlineSizes(s.aspectRatio, blockMinMax, bp, s.borderBox)
	}

	minMaxSizesFunc := lazyOnce(func() float64 {
		switch {
		case s.noRatio:
			return s.naturalSize.InlineSize
		case hasReplacedBlock:
			return InlineSizeFromAspectRatio(bp, s.aspectRatio, s.borderBox, replacedBlock)
		case s.hasNaturalSize:
			if mode == ReplacedSizeModeNormal {
				return s.computeReplacedSizeInternal(ReplacedSizeModeIgnoreInlineLengths).InlineSize
			}
			return s.naturalSize.InlineSize
		}
		return Indefinite
	})

	var inlineMinMax MinMaxSizes
	replacedInline, hasReplacedInline := 0.0, false
	if mode == ReplacedSizeModeIgnoreInlineLengths {
		inlineMinMax = transferredMinMax
	} else {
		inlineMinMax = r.minMaxInline(minMaxSizesFunc)
		if space.IsFixedInlineSize {
			replacedInline, hasReplacedInline = space.AvailableSize.InlineSize.Float64(), true
		} else {
			autoInline := replacedLengthFitContent
			if space.InlineAutoBehavior != AutoSizeBehaviorFitContent {
				autoInline = replacedLengthStretch
			}
			if inlineSize := r.resolveInline(r.inlineProperty(""), replacedLengthTypeMain, autoInline, minMaxSizesFunc); inlineSize != Indefinite {
				replacedInline, hasReplacedInline = inlineMinMax.ClampSizeToMinAndMax(inlineSize), true
			}
		}

		// Transfer the block min/max sizes if the main size did not
		// resolve (css-sizing-4 aspect-ratio size transfers).
		if !hasReplacedInline {
			inlineMinMax.MinContent = max(inlineMinMax.MinContent, min(transferredMinMax.MinContent, inlineMinMax.MaxContent))
			inlineMinMax.MaxContent = min(inlineMinMax.MaxContent, transferredMinMax.MaxContent)
		}
	}

	if hasReplacedInline && hasReplacedBlock {
		return LogicalSize{InlineSize: replacedInline, BlockSize: replacedBlock}
	}

	stretchFit := func() float64 {
		if !isIndefiniteInlineSize(space.AvailableSize.InlineSize.Float64()) {
			return r.stretchInline()
		}
		// All browsers use the default natural size for a percentage.
		if propertyHasPercent(r.style, r.inlineProperty("")) {
			return replacedDefaultNaturalSize(r.wdm).InlineSize + bp.InlineSum()
		}
		return bp.InlineSum()
	}

	// Only an aspect-ratio and no sizes: stretch.
	if !s.hasNaturalSize && !hasReplacedInline && !hasReplacedBlock {
		replacedInline, hasReplacedInline = inlineMinMax.ClampSizeToMinAndMax(stretchFit()), true
	}

	if hasReplacedInline {
		if s.noRatio {
			replacedBlock = s.naturalSize.BlockSize
		} else {
			replacedBlock = BlockSizeFromAspectRatio(bp, s.aspectRatio, s.borderBox, replacedInline)
		}
		return LogicalSize{InlineSize: replacedInline, BlockSize: blockMinMax.ClampSizeToMinAndMax(replacedBlock)}
	}

	if hasReplacedBlock {
		if s.noRatio {
			replacedInline = s.naturalSize.InlineSize
		} else {
			replacedInline = InlineSizeFromAspectRatio(bp, s.aspectRatio, s.borderBox, replacedBlock)
		}
		return LogicalSize{InlineSize: inlineMinMax.ClampSizeToMinAndMax(replacedInline), BlockSize: replacedBlock}
	}

	return LogicalSize{
		InlineSize: inlineMinMax.ClampSizeToMinAndMax(s.naturalSize.InlineSize),
		BlockSize:  blockMinMax.ClampSizeToMinAndMax(s.naturalSize.BlockSize),
	}
}

// ComputeMinAndMaxContentContributionForReplaced is the content-box
// min/max-content contribution of a replaced box: its replaced size, the
// min-content contribution of a percentage (max-)inline-size being its
// min-inline-size. An intrinsic pass has an indefinite available and
// percentage-resolution inline-size, and sizes an auto inline-size
// fit-content (a block container never stretches a replaced child); the
// space is made so here because not every louis14 intrinsic space carries
// them (buildParallelChildMinMaxSpace carries the indefinite percentage
// size only). Mirrors Blink's ComputeMinAndMaxContentContributionForReplaced
// (length_utils.cc:314-355 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ComputeMinAndMaxContentContributionForReplaced(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace) MinMaxSizes {
	space.AvailableSize.InlineSize = layoutunit.IndefiniteSize
	space.PercentageResolutionSize.InlineSize = layoutunit.IndefiniteSize
	space.InlineAutoBehavior = AutoSizeBehaviorFitContent
	style := node.Style()
	r := newReplacedLengthResolver(style, space)
	size := ComputeReplacedSize(ctx, node, space, ReplacedSizeModeNormal).InlineSize
	result := MinMaxSizes{MinContent: size, MaxContent: size}
	// A form control keeps its size under a percentage max inline-size.
	// Blink lays none out as LayoutReplaced (LayoutInputNode::IsReplaced,
	// layout_input_node.h:77 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
	// :95 @ feb46ee808abee961e9321277b70b55697d3f8ad), so theirs is the
	// contribution of any other box (ComputeMinAndMaxContentContribution,
	// length_utils.cc:458-480 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :460-480 @
	// feb46ee808abee961e9321277b70b55697d3f8ad), where a percentage that
	// does not resolve compresses nothing.
	if compressesAsReplaced(node.DOMNode) && (propertyHasPercent(style, r.inlineProperty("")) || propertyHasPercent(style, r.inlineProperty("max-"))) {
		result.MinContent = r.resolveInline(r.inlineProperty("min-"), replacedLengthTypeMin, replacedLengthAuto,
			func() float64 { return r.bp.InlineSum() })
		if result.MinContent == Indefinite {
			result.MinContent = r.bp.InlineSum()
		}
	}
	return MinMaxSizes{
		MinContent: max(0, result.MinContent-r.bp.InlineSum()),
		MaxContent: max(0, result.MaxContent-r.bp.InlineSum()),
	}
}
