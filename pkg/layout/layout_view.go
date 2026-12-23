package layout

import (
	"math"
	"slices"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
	"louis14/pkg/text"

	"golang.org/x/text/unicode/bidi"
)

// ScrollbarMode mirrors mojom::blink::ScrollbarMode, the three answers of
// LayoutView::CalculateScrollbarModes (core/layout/layout_view.cc:650-780 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ScrollbarMode int

const (
	ScrollbarModeAuto ScrollbarMode = iota
	ScrollbarModeAlwaysOff
	ScrollbarModeAlwaysOn
)

// LayoutView is the part of blink::LayoutView (core/layout/layout_view.{h,cc}
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) louis14 keeps for one
// document: the viewport's size and the scrollbars and scrollbar gutters
// the view reserves in it. The view is not a box in louis14's tree;
// layoutRootInView builds one per document layout and records it on the
// document element's layout node (LayoutInputNode.LayoutView) for the
// boxes the view contains and for the view's painter.
type LayoutView struct {
	// size is the viewport: the frame view's size, scrollbars included
	// (LayoutView::InitialContainingBlockSize, layout_view.cc:380-383).
	size PhysicalSize
	// heightIsAuto is set when size.Height is a placeholder: the render's
	// target is as tall as the document (LayoutContext.
	// ViewportHeightIsAuto). Such a view has no bottom edge, so it
	// reserves nothing there (ComputeScrollbars), and the document never
	// overflows it vertically (updateAfterLayout). No Blink analog.
	heightIsAuto bool
	// style is the viewport's propagated style
	// (StyleResolver::PropagateStyleToViewport).
	style css.ViewportStyle
	// placeVerticalScrollbarOnLeft is LayoutView::
	// ShouldPlaceBlockDirectionScrollbarOnLogicalLeft (layout_view.cc:
	// 299-316): false for the outermost main frame (louis14 has no
	// PlaceRTLScrollbarsOnLeftSideInMainFrame setting), else the body's
	// direction.
	placeVerticalScrollbarOnLeft bool
	// hideScrollbars is the page's hide-scrollbars setting
	// (LayoutContext.HideScrollbars).
	hideScrollbars bool
	// horizontalMode and verticalMode are the scrollbar modes
	// (calculateScrollbarModes).
	horizontalMode, verticalMode ScrollbarMode
	// hasHorizontalScrollbar and hasVerticalScrollbar are the view's
	// scrollbars: the always-on ones, and the auto ones updateAfterLayout
	// found needed.
	hasHorizontalScrollbar, hasVerticalScrollbar bool
	// scrollBox is the view's box, which carries its scroll offset and
	// range (updateScrollBox; NodeBoxes keys it by the Document node).
	scrollBox *Box
	// fonts is the font configuration the document was laid out with.
	fonts text.FontConfig
}

// LayoutView returns the view of the document n is the document element
// of, as its last layout built it; nil for any other node or before layout.
func (n *LayoutInputNode) LayoutView() *LayoutView {
	if n == nil {
		return nil
	}
	return n.layoutView
}

// PrimaryFontHeight is the height of the primary font of style, one of an
// element in v's document: ComputedStyle::GetFont()->PrimaryFont()->
// GetFontMetrics().Height(), its ascent and descent without the line gap
// (platform/fonts/font_metrics.h:126 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (v *LayoutView) PrimaryFontHeight(style *css.Style) float64 {
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	ascent, descent := lineRelativeAscentDescent(fontSize, resolvePrimaryFontPath(style, v.fonts), v.fonts.Registry, false)
	return ascent + descent
}

// FontHeight is the ascent and descent of the primary font of style in lines
// with the writing direction wdm, toward their block-start and block-end; with
// leading, those the inline box of style takes up in them
// (InlineBoxState::ComputeTextMetrics, core/layout/inline/inline_box_state.cc:
// 109 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (v *LayoutView) FontHeight(style *css.Style, wdm WritingDirectionMode, leading bool) text.FontHeight {
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	fontPath, isCentral := resolvePrimaryFontPath(style, v.fonts), wdm.UsesCentralBaselineWithStyle(style)
	var height text.FontHeight
	if leading {
		height.Ascent, height.Descent = leadingAscentDescent(fontSize, fontPath, style.GetLineHeight(), v.fonts.Registry, wdm, isCentral)
	} else {
		height.Ascent, height.Descent = blockAscentDescent(fontSize, fontPath, v.fonts.Registry, wdm, isCentral)
	}
	return height
}

// BaselineShift is how far, toward the block-end, the vertical-align of an
// inline with style moves it from the baseline of the one around it, with
// parentStyle; 0 for top and bottom, which align it to the line. Mirrors
// InlineLayoutStateStack::ApplyBaselineShift (inline_box_state.cc:1165 @
// feb46ee808abee961e9321277b70b55697d3f8ad) for a box without boxes in it.
func (v *LayoutView) BaselineShift(style, parentStyle *css.Style, wdm WritingDirectionMode) float64 {
	switch style.GetVerticalAlign() {
	case css.VerticalAlignSub:
		return parentFontSize(parentStyle).DivInt(5).Add(layoutunit.New(1)).Float64()
	case css.VerticalAlignSuper:
		return -parentFontSize(parentStyle).DivInt(3).Add(layoutunit.New(1)).Float64()
	case css.VerticalAlignLength:
		return -style.GetVerticalAlignOffset()
	case css.VerticalAlignMiddle:
		own := v.FontHeight(style, wdm, true)
		state := InlineLayoutStateStack{fonts: v.fonts}
		return (own.Ascent-own.Descent)/2 - state.xHeight(parentStyle)/2
	case css.VerticalAlignTextTop:
		return v.FontHeight(style, wdm, true).Ascent - v.FontHeight(parentStyle, wdm, false).Ascent
	case css.VerticalAlignTextBottom:
		return v.FontHeight(parentStyle, wdm, false).Descent - v.FontHeight(style, wdm, true).Descent
	}
	return 0
}

// SpaceWidth is the width of a space in the font of style, without its
// letter-spacing and word-spacing (ComputedStyle::GetFont()->SpaceWidth()).
func (v *LayoutView) SpaceWidth(style *css.Style) float64 {
	return v.textWidth(" ", style, 0, 0)
}

// TextWidth is the width of s set in style, with its letter-spacing between
// the characters and its word-spacing.
func (v *LayoutView) TextWidth(s string, style *css.Style) float64 {
	return v.textWidth(s, style, style.GetLetterSpacing(), style.GetWordSpacing())
}

func (v *LayoutView) textWidth(s string, style *css.Style, letterSpacing, wordSpacing float64) float64 {
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	return measureTextContent(s, fontSize, resolveFont(style, v.fonts), text.GetFontFeatures(style), letterSpacing, wordSpacing,
		measurementOrientation(style, NewWritingDirectionMode(style)))
}

// InlineBidiControls returns the control characters that Blink puts into the
// text content around an inline with style, or, when isBlock, around all of a
// block's (InlineItemsBuilder::EnterInline and EnterBlock,
// core/layout/inline/inline_items_builder.cc:1543, :1488 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func InlineBidiControls(style *css.Style, isBlock bool) (enter, exit []rune) {
	var text strings.Builder
	var data InlineItemsData
	if isBlock {
		data.enterBlock(&text, style)
	} else {
		data.enterInline(&text, nil, style)
	}
	for _, context := range data.bidiContext {
		enter = append(enter, context.enter)
		exit = append([]rune{context.exit}, exit...)
	}
	return enter, exit
}

// HasRightToLeft reports whether text has a right-to-left character or a
// control character for one: whether, in a left-to-right block, Blink's
// BidiParagraph::IsUnidirectional (platform/text/bidi_paragraph.h:47 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) is false. Arabic digits count too,
// also where ICU takes text with them and no neutral character for all
// left-to-right.
func HasRightToLeft(text []rune) bool {
	return slices.ContainsFunc(text, func(char rune) bool {
		properties, _ := bidi.LookupRune(char)
		switch properties.Class() {
		case bidi.R, bidi.AL, bidi.AN, bidi.RLE, bidi.RLO, bidi.RLI:
			return true
		}
		return false
	})
}

// PropagateStyleToViewport runs StyleResolver::PropagateStyleToViewport
// for the document whose document element is root: the body's style takes
// part unless propagation is stopped on the root or the body
// (style_resolver.cc:3423-3429 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// css.PropagateStyleToViewport does the rest).
func PropagateStyleToViewport(root *LayoutInputNode) css.ViewportStyle {
	var bodyStyle *css.Style
	if body := root.FirstBodyElement(); !ShouldStopBodyPropagation(root) && !ShouldStopBodyPropagation(body) {
		bodyStyle = body.Style()
	}
	return css.PropagateStyleToViewport(root.Style(), bodyStyle)
}

// newLayoutView builds the view of the document whose document element is
// root, in ctx's viewport, with the scrollbars it has before layout: the
// always-on ones. isOutermostMainFrame is false for a nested (iframe /
// object) document.
func newLayoutView(ctx *LayoutContext, root *LayoutInputNode, isOutermostMainFrame bool) *LayoutView {
	v := &LayoutView{
		size:           PhysicalSize{Width: ctx.ViewportWidth, Height: ctx.ViewportHeight},
		heightIsAuto:   ctx.ViewportHeightIsAuto,
		hideScrollbars: ctx.HideScrollbars,
		style:          PropagateStyleToViewport(root),
		fonts:          ctx.FontConfig,
	}
	if !isOutermostMainFrame {
		if body := root.FirstBodyElement(); body != nil && body.Style() != nil {
			v.placeVerticalScrollbarOnLeft = placeVerticalScrollbarOnLeft(NewWritingDirectionMode(body.Style()))
		}
	}
	v.calculateScrollbarModes(ctx, root)
	v.hasHorizontalScrollbar = v.horizontalMode == ScrollbarModeAlwaysOn && !v.hideScrollbars
	v.hasVerticalScrollbar = v.verticalMode == ScrollbarModeAlwaysOn && !v.hideScrollbars
	return v
}

// calculateScrollbarModes sets the view's scrollbar modes: always off for
// a frame view that cannot have scrollbars, else from the viewport-defining
// element's overflow — always off for hidden and clip, always on for
// scroll, else auto, which is what `visible` is to the viewport
// (StyleResolver::PropagateStyleToViewport, style_resolver.cc:3599-3611).
// Mirrors LayoutView::CalculateScrollbarModes (core/layout/layout_view.cc:
// 650-780 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the frame owner's
// scrolling="no" (:702-707) and LocalFrameView::CanHaveScrollbars
// (:717-722) are ctx.FrameViewCannotHaveScrollbars; the overflow is read
// at :724-757 and mapped at :759-777.
//
// Not ported: a frameset body (:710-715; louis14's parser does not make
// the frameset the body), the IgnoreMainFrameOverflowHiddenQuirk setting
// (:761-766), and the root <svg> exits (:741-754): an SVG image's frame
// view cannot have scrollbars at all, so the first is never reached, and
// louis14 parses every nested document as HTML, so a frame's document
// element is never an <svg>.
func (v *LayoutView) calculateScrollbarModes(ctx *LayoutContext, root *LayoutInputNode) {
	if ctx.FrameViewCannotHaveScrollbars {
		v.horizontalMode, v.verticalMode = ScrollbarModeAlwaysOff, ScrollbarModeAlwaysOff
		return
	}
	v.horizontalMode, v.verticalMode = ScrollbarModeAuto, ScrollbarModeAuto
	viewport := root.ViewportDefiningElement()
	if viewport == nil || viewport.Style() == nil {
		return
	}
	mode := func(overflow css.OverflowType) ScrollbarMode {
		switch overflow {
		case css.OverflowHidden, css.OverflowClip:
			return ScrollbarModeAlwaysOff
		case css.OverflowScroll:
			return ScrollbarModeAlwaysOn
		}
		return ScrollbarModeAuto
	}
	style := viewport.Style()
	v.horizontalMode = mode(style.GetOverflowX())
	v.verticalMode = mode(style.GetOverflowY())
}

// ComputeScrollbars returns what the view reserves inside the viewport,
// computed as for any box from the viewport's style (LayoutBox::
// ComputeScrollbarsInternal, core/layout/layout_box.cc:1577-1630 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): each scrollbar the view has
// on its side and, with IncludeScrollbarGutter, the gutter the document
// element's scrollbar-gutter asks for; with ExcludeScrollbarGutter only
// the scrollbars that exist, which is what the view paints. The view is
// not the viewport-defining element, so a stable gutter is always reserved
// (HasScrollbarGutters, :1551-1575): for the vertical scrollbar in a
// horizontal writing mode, the horizontal one in a vertical writing mode.
// The scrollbars are as thick as the document element's scrollbar-width
// makes them (style_resolver.cc:3650-3651).
func (v *LayoutView) ComputeScrollbars(includeScrollbarGutter ShouldIncludeScrollbarGutter) PhysicalEdges {
	if v == nil || !v.hasHorizontalScrollbar && !v.hasVerticalScrollbar &&
		(v.style.ScrollbarGutter == "" || includeScrollbarGutter == ExcludeScrollbarGutter) {
		return PhysicalEdges{}
	}
	// The view as a box: a scrollbar that exists is an `overflow: scroll`
	// one to scrollbarExistence, which has no node to ask about an auto one.
	boxStyle := css.NewStyle()
	overflow := func(hasScrollbar bool) string {
		if hasScrollbar {
			return "scroll"
		}
		return "auto"
	}
	boxStyle.Set("overflow-x", overflow(v.hasHorizontalScrollbar))
	boxStyle.Set("overflow-y", overflow(v.hasVerticalScrollbar))
	if v.style.ScrollbarGutter != "" {
		boxStyle.Set("scrollbar-gutter", v.style.ScrollbarGutter)
	}
	if v.style.ScrollbarWidth != "" {
		boxStyle.Set("scrollbar-width", v.style.ScrollbarWidth)
	}
	// The gutter goes by the view's writing mode; the direction only
	// chooses the vertical scrollbar's side (placeVerticalScrollbarOnLeft).
	wdm := WritingDirectionMode{WM: v.WritingDirection().WM, Dir: DirectionLTR}
	if v.placeVerticalScrollbarOnLeft {
		wdm.Dir = DirectionRTL
	}
	scrollbars := computeScrollbarsInternal(nil, boxStyle, wdm, includeScrollbarGutter)
	if v.heightIsAuto {
		// The bottom edge is the placeholder height's, not the target's.
		scrollbars.Bottom = 0
	}
	return scrollbars
}

// WritingDirection returns the view's writing direction: the writing mode
// and direction propagated to the viewport, the body's when it propagates
// and else the document element's (StyleResolver::PropagateStyleToViewport,
// style_resolver.cc:3437-3445 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (v *LayoutView) WritingDirection() WritingDirectionMode {
	style := css.NewStyle()
	if v.style.WritingMode != "" {
		style.Set("writing-mode", v.style.WritingMode)
	}
	if v.style.Direction != "" {
		style.Set("direction", v.style.Direction)
	}
	return NewWritingDirectionMode(style)
}

// updateScrollBox builds the view's box for the layout just done — the
// root's fragment at rootOffset, plus rootRelative when relatively
// positioned, laid out in rootWDM — with the scroll range of the view's
// scrollable area and the requested scroll offset clamped to it, and
// returns the scrolled content offset. document is the Document node, the
// LayoutView's node.
func (v *LayoutView) updateScrollBox(document *html.Node, requested html.ScrollOffset, root *PhysicalFragment, rootOffset, rootRelative PhysicalOffset, rootWDM WritingDirectionMode) (dx, dy float64) {
	v.scrollBox = &Box{Node: document, Width: v.size.Width, Height: v.size.Height}
	area := newLayoutViewScrollableArea(v.OverflowClipRect(), v.ComputeScrollbars(IncludeScrollbarGutter),
		layoutViewScrollableOverflow(v, root, rootOffset, rootRelative, rootWDM))
	return area.applyTo(v.scrollBox, requested)
}

// ScrollBox returns the box that carries the view's scroll offset and
// range.
func (v *LayoutView) ScrollBox() *Box {
	return v.scrollBox
}

// Size returns the viewport's size, scrollbars included.
func (v *LayoutView) Size() PhysicalSize {
	return v.size
}

// OverflowClipRect returns the view's overflow clip rect relative to the
// viewport's origin: the viewport less the view's scrollbars and scrollbar
// gutters (LayoutView::OverflowClipRectInternal → ExcludeScrollbars,
// core/layout/layout_view.cc:613-639 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The view has no border or
// padding, so this is its content and padding box too — what the root
// element is laid out in and the containing block of the absolutely and
// fixed positioned boxes the view contains (OutOfFlowLayoutPart's
// constructor shrinks both by the view's border_scrollbar,
// out_of_flow_layout_part.cc:566-576, :598-611, same SHA). The initial
// containing block the orthogonal-flow fallback reads stays the whole
// viewport (LayoutView::InitialContainingBlockSize, layout_view.cc:380-383).
func (v *LayoutView) OverflowClipRect() PhysicalRect {
	sb := v.ComputeScrollbars(IncludeScrollbarGutter)
	return PhysicalRect{
		Offset: PhysicalOffset{X: sb.Left, Y: sb.Top},
		Size: PhysicalSize{
			Width:  max(0, v.size.Width-sb.Left-sb.Right),
			Height: max(0, v.size.Height-sb.Top-sb.Bottom),
		},
	}
}

// updateAfterLayout gives the view the auto scrollbars the document's
// scrollableOverflow needs — the view's scrollable overflow for the layout
// just done (layoutViewScrollableOverflow) — and reports whether the rect
// the document is laid out in changed, in which case the document is laid
// out again. An auto scrollbar is needed when the scroll size rounds above
// the view's size less the other axis's scrollbar, if the view has one: a
// gutter reserved for a scrollbar that is not there is not taken off
// (PaintLayerScrollableArea::ComputeScrollbarExistence with
// HasHorizontalOverflow / HasVerticalOverflow, core/paint/
// paint_layer_scrollable_area.cc:1732-1849, :1368-1390 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, run for the LayoutView from
// UpdateAfterLayout, :1021-1075). None is added along an axis the view has
// no size across: nothing of the document is visible there
// (VisibleContentRect(kIncludeScrollbars), :1836-1848).
//
// Scrollbars are only added: once the document is laid out inside a
// scrollbar, it stays, as Blink's do during the relayout they cause. A
// scrollbar that fills a gutter already reserved, or is as thick as
// `scrollbar-width: none`, moves nothing and asks for no layout.
//
// Not ported: HasHorizontalOverflow's client_width hack for a vertical
// scrollbar added in the same relayout (:1377-1378), which Blink's later
// layouts undo; this judgment is memoryless.
//
// None is added under the hide-scrollbars setting (ComputeScrollbarExistence's
// first exit, :1738-1747), which newLayoutView applies to the always-on
// ones.
//
// louis14 limit: no vertical scrollbar is judged for an auto-height view
// (heightIsAuto): its height is a placeholder the target does not have, and
// a target as tall as the document scrolls nowhere vertically.
func (v *LayoutView) updateAfterLayout(scrollableOverflow geometry.PhysicalRect) bool {
	if v.hideScrollbars {
		return false
	}
	before := v.OverflowClipRect()
	// A scrollbar that changes the content box means a relayout, and the next
	// call judges the new overflow. One that lands in a gutter already
	// reserved changes nothing in layout, so the same overflow is judged
	// again here against the client size it has just shrunk.
	for added := true; added && v.OverflowClipRect() == before; {
		added = false
		scrollbars := v.ComputeScrollbars(ExcludeScrollbarGutter)
		clientWidth := v.size.Width - scrollbars.Left - scrollbars.Right
		clientHeight := v.size.Height - scrollbars.Top - scrollbars.Bottom
		if v.horizontalMode == ScrollbarModeAuto && !v.hasHorizontalScrollbar && v.size.Height != 0 &&
			math.Round(scrollableOverflow.Size.WidthF64()) > math.Round(clientWidth) {
			v.hasHorizontalScrollbar, added = true, true
		}
		if v.verticalMode == ScrollbarModeAuto && !v.hasVerticalScrollbar && !v.heightIsAuto && v.size.Width != 0 &&
			math.Round(scrollableOverflow.Size.HeightF64()) > math.Round(clientHeight) {
			v.hasVerticalScrollbar, added = true, true
		}
	}
	return v.OverflowClipRect() != before
}

// layoutViewMaxLayouts bounds the layouts of one document while the view's
// auto scrollbars settle: one without them, one after the first appear,
// and one more because a scrollbar on one axis can make the other overflow.
const layoutViewMaxLayouts = 3
