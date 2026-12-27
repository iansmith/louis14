package layout

import (
	"strconv"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// Box represents a CSS box in the fragment tree.
// This is the output of layout — an immutable positioned fragment
// with physical coordinates for painting.
type Box struct {
	Node   *html.Node
	Style  *css.Style
	X, Y   float64
	Width  float64
	Height float64

	// PaintGroup identifies the inline paint group this box must composite
	// inside (copied from PhysicalFragment.PaintGroup by fragmentToBox).
	// Nil for boxes outside any group. See InlineItem.EnclosingPaintGroup.
	PaintGroup *InlineItem

	Margin    css.BoxEdge
	Padding   css.BoxEdge
	Border    css.BoxEdge
	Scrollbar css.BoxEdge

	Children []*Box
	Parent   *Box

	Position css.PositionType
	ZIndex   int

	// OutOfFlowContainer is, for an absolutely or fixed positioned box, the
	// element whose containing block layout placed it against, or nil for
	// the initial containing block: Blink's
	// LayoutObject::ContainerForAbsolutePosition / ContainerForFixedPosition
	// (core/layout/layout_object.cc:1752-1767 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as layout resolved it.
	OutOfFlowContainer *html.Node

	// Content for replaced elements and pseudo-elements.
	ImagePath     string
	PseudoContent string

	// Text holds the rendered text content for inline text boxes.
	Text string

	// IsHiddenForPaint marks a box the line truncator hid (and every box
	// under it): it keeps its geometry but paints nothing. Copied from
	// PhysicalFragment.IsHiddenForPaint by fragmentToBox.
	IsHiddenForPaint bool

	// IsEllipsis marks the text box of a text-overflow ellipsis. Copied
	// from PhysicalFragment.IsEllipsis by fragmentToBox.
	IsEllipsis bool

	// HyphenOf marks the text box of a hyphen. Copied from
	// PhysicalFragment.HyphenOf by fragmentToBox.
	HyphenOf *html.Node
	// HyphenIsLineLeft is a hyphen's text box's, copied with HyphenOf.
	HyphenIsLineLeft bool

	// TextNode and BidiLevel are a text box's source DOM text node and
	// resolved bidi level, copied from its PhysicalFragment by
	// fragmentToBox. Text is in logical order whatever the level, as
	// FragmentItem::Text is (core/layout/inline/fragment_item.h:460 @
	// feb46ee808abee961e9321277b70b55697d3f8ad); TextShapeResult has the
	// glyphs in visual order.
	TextNode  *html.Node
	BidiLevel int

	// TextOffset is the range of a text box's text in that of TextNode as
	// laid out, copied from its PhysicalFragment by fragmentToBox.
	TextOffset TextOffsetRange
	// laidText is a text box's PhysicalFragment.laidText (ShownTextOffset).
	laidText string
	// IsInlineBox marks the box of a non-atomic inline box's fragment,
	// copied from PhysicalFragment.IsInlineBox.
	IsInlineBox bool
	// IsLineBreak marks the box of a text's forced line break, copied from
	// PhysicalFragment.IsLineBreak.
	IsLineBreak bool
	// HasSoftWrapToNextLine is a line box's, copied from its
	// PhysicalFragment.
	HasSoftWrapToNextLine bool
	// HasForcedBreak is a line box's, copied from its PhysicalFragment.
	HasForcedBreak bool
	// unshown are a line box's fragments that show nothing, which are no
	// children of it (FragmentItems).
	unshown []unshownBox

	// TextShapeResult is a text box's shape result, its
	// PhysicalFragment's: the runs of Text, each with the font its stretch
	// of Text is set in.
	TextShapeResult *text.ShapeResult
	// TextFitScale is how text-fit scales the text, its PhysicalFragment's.
	TextFitScale *TextFitScale

	// AnnotationMetrics is PhysicalFragment.AnnotationMetrics, copied by
	// fragmentToBox: where an emphasized text box's marks go.
	AnnotationMetrics text.FontHeight

	// IsVerticalText is true when text should be rendered vertically
	// (writing-mode is vertical-rl, vertical-lr, sideways-rl, or sideways-lr).
	IsVerticalText bool

	// IsSidewaysLR is true for sideways-lr writing mode, where inline direction
	// is bottom-to-top (characters drawn from bottom to top within the fragment).
	IsSidewaysLR bool

	// IsSidewaysRL is true for sideways-rl writing mode, where the entire text
	// line is rotated 90° CW (like horizontal text read by tilting head right).
	IsSidewaysRL bool

	// IsWritingModeVerticalLR is true when the CSS writing-mode property is
	// vertical-lr AND text-orientation is mixed (so IsSidewaysRL is also set).
	// This flag distinguishes vertical-lr from vertical-rl in the sideways
	// rotation path, where both write modes set IsSidewaysRL=true for mixed
	// text-orientation. Decoration painters use this to place the underline on
	// the correct physical side (right for vertical-lr, left for vertical-rl).
	IsWritingModeVerticalLR bool

	// Inline fragment tracking.
	IsFirstFragment bool
	IsLastFragment  bool

	// Line boxes for inline formatting contexts.
	LineBoxes []*LineBox

	// LayoutNode is the LayoutInputNode that produced this box.
	// Nil for anonymous boxes, text fragments, and line boxes.
	// Provides the Box→LayoutInputNode direction of the bidirectional link
	// used by BuildPaintTree to walk children in DOM tree order.
	LayoutNode *LayoutInputNode

	// IsBlockInInline marks the anonymous block-in-inline wrapper's box
	// (LayoutInputNode.IsBlockInInline): its layout parent is an inline box.
	IsBlockInInline bool

	// DOMIndex is a pre-order index in the DOM tree, used to ensure correct
	// paint ordering when out-of-flow children propagate to ancestor boxes.
	DOMIndex int

	// ClipContentToBorderBox forces the paint layer to clip children to
	// this box's border-box regardless of the computed `overflow` style.
	// Carried from the producing PhysicalFragment (see layout_result.go).
	// Used by CSS Tables 3 §5.4.1 rowspan-over-collapsed-row clipping.
	ClipContentToBorderBox bool

	// GapGeometry carries the column-rule / row-rule geometry for multicol
	// containers, forwarded from PhysicalFragment.GapGeometry at paint time.
	// Nil for non-multicol fragments or when no gap rules apply.
	GapGeometry *GapGeometry

	// ScrollOffset is a scroll container's scroll offset, clamped to
	// [MinimumScrollOffset, MaximumScrollOffset]; its contents are already
	// translated by it. Forwarded by fragmentToBox from
	// PaintLayerScrollableArea; all zero for other boxes. The scrollbar
	// painter reads them to position the thumb (Blink's Scrollbar::
	// CurrentPos / Maximum, which are the offset and maximum relative to
	// the minimum).
	ScrollOffset        html.ScrollOffset
	MinimumScrollOffset html.ScrollOffset
	MaximumScrollOffset html.ScrollOffset
	// HasHorizontalScrollbar / HasVerticalScrollbar report which scrollbars
	// a scroll container has (PaintLayerScrollableArea::
	// HasHorizontalScrollbar / HasVerticalScrollbar; scrollbarExistence).
	// Scrollbar also holds the scrollbar-gutter reservation, which is
	// empty where no scrollbar exists. False for other boxes.
	HasHorizontalScrollbar, HasVerticalScrollbar bool
	// ScrollSize is a scroll container's PhysicalBoxFragment::ScrollSize:
	// PaintLayerScrollableArea::ScrollWidth/ScrollHeight, the size of the
	// overflow rect (paint_layer_scrollable_area.cc:884-890 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Zero for other boxes.
	// Local-attachment backgrounds are sized to it.
	ScrollSize PhysicalSize

	// IsColumnBox marks this Box as a multicol column fragmentainer
	// (forwarded from PhysicalFragment.BoxType == BoxTypeColumn).
	// Mirrors Blink PhysicalFragment::IsColumnBox. Read by the
	// column-rule painter (P20.4) to derive rule extents from the
	// actual placed column fragments rather than from the multicol
	// container's full content area, and reserved for future paint-
	// time fragmentainer behaviour. Default false on all other boxes.
	IsColumnBox bool

	// IsLineBox marks a line box fragment's box (Blink's
	// PhysicalLineBoxFragment, kFragmentLineBox), the parent of the text and
	// inline boxes on that line.
	IsLineBox bool

	// IsEmptyLineBox forwards PhysicalFragment.IsEmptyLineBox
	// (PhysicalLineBoxFragment::IsEmptyLineBox, core/layout/inline/
	// physical_line_box_fragment.h:49 @
	// feb46ee808abee961e9321277b70b55697d3f8ad and @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the line box of an empty
	// line, one without in-flow content.
	IsEmptyLineBox bool

	// BaseDirection forwards PhysicalFragment.BaseDirection.
	BaseDirection Direction

	// IsMulticolContainer forwards PhysicalFragment.IsMulticolContainer
	// (Blink's LayoutObject::IsMulticolContainer): the paint layer paints
	// column rules for it.
	IsMulticolContainer bool

	// OverflowClipAxes forwards PhysicalFragment.GetOverflowClipAxes: the
	// axes along which this box clips its overflow, as layout decided it.
	// Mirrors Blink's painters reading LayoutObject::GetOverflowClipAxes
	// (layout_object.h:2058-2069 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	OverflowClipAxes OverflowClipAxes

	// IsFieldsetContainer / IsRenderedLegend forward PhysicalFragment.
	// IsFieldsetContainer and IsRenderedLegend for the fieldset painter
	// (legend cutout in the border).
	IsFieldsetContainer bool
	IsRenderedLegend    bool

	// AppliedTextDecorations is an optional per-fragment override of the
	// style-carried decoration vector (LOU-149 Phase 4). Set only for text
	// fragments that participate in a multi-fragment decorating box; the
	// paint layer reads this in preference to Style.GetAppliedTextDecorations
	// when non-nil. Forwarded from PhysicalFragment.AppliedTextDecorations.
	AppliedTextDecorations []css.AppliedTextDecoration

	// IsFirstTextOnLine and IsLastTextOnLine are forwarded from
	// PhysicalFragment.
	IsFirstTextOnLine, IsLastTextOnLine bool

	// HasCollapsedBorders is forwarded from PhysicalFragment.HasCollapsedBorders.
	HasCollapsedBorders bool
	// TableGridRect is forwarded from PhysicalFragment.TableGridRect.
	TableGridRect *PhysicalRect

	// TableCollapsedBorders / TableCollapsedBordersGeometry are a collapsed
	// table's resolved borders and their grid lines, forwarded from
	// PhysicalFragment for pkg/render's TablePainter.
	TableCollapsedBorders         *TableBorders
	TableCollapsedBordersGeometry *CollapsedTableBordersGeometry
}

// IsOwnPaintGroupFragment reports whether the box is one of an inline paint
// group's own fragments (its box fragments and text), stamped with the
// group's own item rather than an enclosing one.
func (b *Box) IsOwnPaintGroupFragment() bool {
	return b.PaintGroup != nil && b.Node != nil && b.PaintGroup.Node == b.Node
}

// HasNonVisibleOverflow mirrors LayoutObject::HasNonVisibleOverflow: some
// axis's overflow is not visible, or paint containment applies, on a CSS
// box that respects overflow. Its fragment's overflow clip axes are set
// exactly then (computeOverflowClipAxes), so it reads them, keeping the
// fragment's CSS-box check.
func (b *Box) HasNonVisibleOverflow() bool {
	return b.OverflowClipAxes != NoOverflowClip
}

// CreatesStackingContext returns true if this box establishes a new
// stacking context per CSS 2.1 Appendix E / CSS Compositing §2.
//
// Stacking contexts are created by:
// - Positioned elements with an explicit integer z-index (not auto)
// - Elements with opacity < 1
func (b *Box) CreatesStackingContext() bool {
	if b.Style == nil {
		return false
	}
	// Text-run boxes (LayoutNode == nil with Text set — the discriminator
	// pkg/render's paint-tree builder uses for text fragments) borrow their
	// element's Style, so every style-driven branch below would misfire on
	// them: the element's box applies opacity/filter/transform ONCE and a
	// text-run stacking context would compound the effect (opacity 0.5
	// painted at 0.25 — WPT first-letter-opacity-float-001.html). Blink:
	// PaintLayers exist only on LayoutBoxModelObject (core/paint/
	// paint_layer.h @ 906a32d8634edf17db094507908f439bd9b52de5); LayoutText
	// never owns one and never establishes a stacking context.
	if b.LayoutNode == nil && b.Text != "" {
		return false
	}
	// The document element forces a stacking context, its document's root
	// one (StyleAdjuster::AdjustComputedStyle, style_adjuster.cc:1263-1269
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a nested (iframe)
	// document's content paints atomically. The top-level document
	// element is the paint tree's root layer, the root stacking context
	// already; it is not reported here because the paint tree's z-order
	// re-homing (reparentZList) would then lift negative/positive-z
	// descendants out of non-stacking scroll containers whose clip louis14
	// applies by layer nesting (Blink clips them through the clip property
	// tree instead).
	if b.Parent != nil && b.LayoutNode != nil && b.LayoutNode.IsDocumentElement() {
		return true
	}
	// Positioned + explicit z-index.
	if b.Position != css.PositionStatic && b.Style.HasExplicitZIndex() {
		return true
	}
	// CSS Flexbox §4.3: flex items with explicit z-index create stacking contexts
	// even when position is static.
	if b.Style.HasExplicitZIndex() && b.Parent != nil && b.Parent.Style != nil {
		parentDisplay := b.Parent.Style.GetDisplay()
		if parentDisplay == css.DisplayFlex || parentDisplay == css.DisplayInlineFlex {
			return true
		}
	}
	// opacity < 1.
	if opacity, ok := b.Style.Get("opacity"); ok {
		if o, err := strconv.ParseFloat(opacity, 64); err == nil && o < 1.0 {
			return true
		}
	}
	// CSS Transforms: elements with a transform create a stacking context.
	// Per CSS Transforms Level 2 §3, individual transform properties
	// (translate, rotate, scale) also create a stacking context.
	//
	// Gated on IsTransformableBox per CSS Transforms Level 1 §3
	// ("transformable element"): non-replaced inline-level boxes
	// (`display: inline | ruby | ruby-text`) silently no-op on transform
	// at paint time, so they MUST NOT create a stacking context either
	// — otherwise the element gets spuriously hoisted into a z-list and
	// reorders paint even though its transform is ignored.
	//
	// Mirrors the `!object.IsBox()` short-circuit of Blink's
	// NeedsTransform at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f —
	// paint_property_tree_builder.cc:1310 (function spans :1299-:1319).
	// Non-atomic inline LayoutObjects (LayoutInline) are not boxes;
	// transforms never reach paint-property-tree creation for them.
	// (NeedsTransform has other branches — backface-visibility:hidden,
	// transform animations, preserve-3d — that louis14's stacking-
	// context decision doesn't yet model; separate gap.) An earlier
	// version of louis14 cited computed_style.cc:1319
	// HasPropertyThatCreatesStackingContext as the Blink gate; that was
	// incorrect at the pinned SHA — that function returns true for
	// kTransform/kTranslate/kRotate/kScale unconditionally and is not a
	// transformability check.
	if IsTransformableBox(b.Style, b.Node) {
		if b.Style.HasTransform() {
			return true
		}
	}
	// CSS Filters: elements with a filter create a stacking context.
	if filters := b.Style.GetFilter(); len(filters) > 0 {
		return true
	}
	// CSS backdrop-filter: elements with a backdrop-filter create a stacking context.
	if filters := b.Style.GetBackdropFilter(); len(filters) > 0 {
		return true
	}
	// CSS mix-blend-mode: elements with non-normal blend mode create a stacking context.
	if b.Style.HasBlendMode() {
		return true
	}
	// CSS Masking Level 1 §3.1: a computed clip-path other than 'none'
	// creates a stacking context (and, in Blink, a PaintLayer). HasClipPath
	// uses a raw lookup, so shapes GetClipPath does not model still count.
	if b.Style.HasClipPath() {
		return true
	}
	// CSS Masking Level 1 §6.1: a computed mask/mask-image other than 'none'
	// creates a stacking context.
	if b.Style.HasMask() {
		return true
	}
	// CSS Containment: layout and paint containment create a stacking context.
	if b.Style.ShouldApplyLayoutContainment() || b.Style.ShouldApplyPaintContainment() {
		return true
	}
	// CSS Compositing Level 1 §2: isolation: isolate creates a stacking context.
	if b.Style.HasIsolation() {
		return true
	}
	// CSS Transforms L2 §10: `preserve-3d` on `transform-style` or `hidden`
	// on `backface-visibility` makes the element form a stacking context.
	// Blink keeps the SPECIFIED transform-style here (not
	// UsedTransformStyle3D): CalculateIsStackingContextWithoutContainment,
	// computed_style.cc:2910-2919 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
	if b.Style.GetTransformStyle() == css.TransformStylePreserve3D {
		return true
	}
	if b.Style.GetBackfaceVisibility() == css.BackfaceVisibilityHidden {
		return true
	}
	// CSS Will Change Level 1 §2.2: will-change of certain properties creates
	// a stacking context (same properties that create one when actually set).
	// Mirrors Blink's willChangeStackingContextSet at computed_style.cc:1319
	// and the HasPropertyThatCreatesStackingContext helper
	// (4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	//
	// The allowsZIndex gate is Blink's AllowsZIndex (style_adjuster.cc:
	// 1246-1251 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): only positioned
	// boxes and flex or grid items have it set, so a static-position box
	// that is neither does NOT establish a stacking context with
	// `will-change: z-index`.
	allowsZIndex := b.Position != css.PositionStatic || b.layoutParentStyleForcesZIndexToCreateStackingContext()
	if b.Style.WillChangeCreatesStackingContext(allowsZIndex) {
		return true
	}
	// A current animation that is a compositing reason
	// (CalculateIsStackingContextWithoutContainment, computed_style.cc:
	// 2941-2945 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	return b.Style.ShouldCompositeForCurrentAnimations()
}

// Preserves3D reports whether this box's children share its 3D rendering
// context: the used transform-style is preserve-3d and the box honours
// transform-related properties (a LayoutBox, not a LayoutInline). Mirrors
// Blink's LayoutObject::Preserves3D (core/layout/layout_object.h:1582-1586 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); HasTransformRelatedProperty
// is implied by ComputedStyle::Preserves3D for a box, and SVG children are
// not layout.Boxes.
func (b *Box) Preserves3D() bool {
	return b.Style != nil && b.Style.Preserves3D() && IsTransformableBox(b.Style, b.Node)
}

// layoutParentStyleForcesZIndexToCreateStackingContext reports whether the
// box's layout parent is a flex or grid container, whose items z-index
// applies to. Mirrors Blink's
// LayoutParentStyleForcesZIndexToCreateStackingContext
// (style_adjuster.cc:392-398 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
// louis14 has no -webkit-box or grid-lanes display.
func (b *Box) layoutParentStyleForcesZIndexToCreateStackingContext() bool {
	if b.Parent == nil || b.Parent.Style == nil {
		return false
	}
	switch b.Parent.Style.GetDisplay() {
	case css.DisplayFlex, css.DisplayInlineFlex, css.DisplayGrid, css.DisplayInlineGrid:
		return true
	}
	return false
}

// IsFlexItem returns true if this box is a child of a flex container.
func (b *Box) IsFlexItem() bool {
	if b.Parent == nil || b.Parent.Style == nil {
		return false
	}
	d := b.Parent.Style.GetDisplay()
	return d == css.DisplayFlex || d == css.DisplayInlineFlex
}

// LineBox represents a line in an inline formatting context.
type LineBox struct {
	Y      float64
	Height float64
	Boxes  []*Box
}
