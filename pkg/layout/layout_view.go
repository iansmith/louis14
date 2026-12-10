package layout

import (
	"math"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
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
	// horizontalMode and verticalMode are the scrollbar modes
	// (calculateScrollbarModes).
	horizontalMode, verticalMode ScrollbarMode
	// hasPropagatedOverflow says whether a ScrollbarModeAuto scrollbar may
	// appear when the document overflows: louis14 models it only when the
	// viewport-defining element's overflow is not visible on both axes. A
	// viewport whose overflow is auto on both axes because nothing set it
	// (visible propagates as auto, style_resolver.cc:3599-3611) gets no
	// scrollbar for a document that overflows it; Blink gives it one.
	hasPropagatedOverflow bool
	// hasHorizontalScrollbar and hasVerticalScrollbar are the view's
	// scrollbars: the always-on ones, and the auto ones updateAfterLayout
	// found needed.
	hasHorizontalScrollbar, hasVerticalScrollbar bool
}

// LayoutView returns the view of the document n is the document element
// of, as its last layout built it; nil for any other node or before layout.
func (n *LayoutInputNode) LayoutView() *LayoutView {
	if n == nil {
		return nil
	}
	return n.layoutView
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
		size:         PhysicalSize{Width: ctx.ViewportWidth, Height: ctx.ViewportHeight},
		heightIsAuto: ctx.ViewportHeightIsAuto,
		style:        PropagateStyleToViewport(root),
	}
	if !isOutermostMainFrame {
		if body := root.FirstBodyElement(); body != nil && body.Style() != nil {
			v.placeVerticalScrollbarOnLeft = placeVerticalScrollbarOnLeft(NewWritingDirectionMode(body.Style()))
		}
	}
	v.calculateScrollbarModes(ctx, root)
	v.hasHorizontalScrollbar = v.horizontalMode == ScrollbarModeAlwaysOn
	v.hasVerticalScrollbar = v.verticalMode == ScrollbarModeAlwaysOn
	return v
}

// calculateScrollbarModes sets the view's scrollbar modes from the
// viewport-defining element's overflow: always off for hidden and clip,
// always on for scroll, else auto. Mirrors LayoutView::
// CalculateScrollbarModes (core/layout/layout_view.cc:650-780 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the overflow is read at
// :724-757 and mapped at :759-777). A root <svg> embedded through an SVG
// image keeps both modes auto whatever its overflow (:741-746).
//
// Not ported: the frame owner's scrolling="no" (:702-707), a frameset body
// (:710-715; louis14's parser does not make the frameset the body),
// LocalFrameView::CanHaveScrollbars (:717-722), the
// IgnoreMainFrameOverflowHiddenQuirk setting (:761-766), and a root <svg>
// embedded through a frame (:748-754): louis14 parses every nested document
// as HTML, so its document element is never an <svg>.
func (v *LayoutView) calculateScrollbarModes(ctx *LayoutContext, root *LayoutInputNode) {
	v.horizontalMode, v.verticalMode = ScrollbarModeAuto, ScrollbarModeAuto
	viewport := root.ViewportDefiningElement()
	if viewport == nil || viewport.Style() == nil {
		return
	}
	// LayoutSVGRoot::IsEmbeddedThroughSVGImage: the document element <svg>
	// of an SVG image's document (ComputeReplacedSize tests the same).
	if !ctx.SVGRootContainerSize.IsEmpty() && IsInlineSVG(viewport) && viewport.IsDocumentElement() {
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
	v.hasPropagatedOverflow = !style.IsOverflowVisibleAlongBothAxes()
}

// ComputeScrollbars returns the scrollbars and scrollbar gutters the view
// reserves inside the viewport, computed as for any box from the
// viewport's style (LayoutBox::ComputeScrollbarsInternal, core/layout/
// layout_box.cc:1577-1630 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): each
// scrollbar the view has on its side, and the gutter the document
// element's scrollbar-gutter asks for. The view is not the
// viewport-defining element, so a stable gutter is always reserved
// (HasScrollbarGutters, :1551-1575): for the vertical scrollbar in a
// horizontal writing mode, the horizontal one in a vertical writing mode.
// The scrollbars are as thick as the document element's scrollbar-width
// makes them (style_resolver.cc:3650-3651).
//
// Not ported: painting the viewport's scrollbars — the reserved strips
// show the canvas.
func (v *LayoutView) ComputeScrollbars() PhysicalEdges {
	if v == nil || (v.style.ScrollbarGutter == "" && !v.hasHorizontalScrollbar && !v.hasVerticalScrollbar) {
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
	// The viewport's writing mode is the propagated one, the body's when
	// it propagates (style_resolver.cc:3437-3445); the direction only
	// chooses the vertical scrollbar's side (placeVerticalScrollbarOnLeft).
	if v.style.WritingMode != "" {
		boxStyle.Set("writing-mode", v.style.WritingMode)
	}
	wdm := WritingDirectionMode{WM: NewWritingDirectionMode(boxStyle).WM, Dir: DirectionLTR}
	if v.placeVerticalScrollbarOnLeft {
		wdm.Dir = DirectionRTL
	}
	scrollbars := computeScrollbarsInternal(nil, boxStyle, wdm, IncludeScrollbarGutter)
	if v.heightIsAuto {
		// The bottom edge is the placeholder height's, not the target's.
		scrollbars.Bottom = 0
	}
	return scrollbars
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
	sb := v.ComputeScrollbars()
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
// just done (layoutViewScrollableOverflow) — and reports whether one was
// added, in which case the document is laid out again inside it. An auto
// scrollbar is needed when the scroll size rounds above the client size
// (PaintLayerScrollableArea::ComputeScrollbarExistence with
// HasHorizontalOverflow / HasVerticalOverflow, core/paint/
// paint_layer_scrollable_area.cc:1732-1849, :1368-1390 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, run for the LayoutView from
// UpdateAfterLayout, :1021-1075). The overflow already holds the client
// rect, measured with the scrollbars the view has.
//
// Scrollbars are only added: once the document is laid out inside a
// scrollbar, it stays, as Blink's do during the relayout they cause.
// Another layout is asked for only when the rect the document is laid out
// in changed: a scrollbar that fills a gutter already reserved, or is as
// thick as `scrollbar-width: none`, moves nothing.
//
// louis14 limits: nothing is judged for a viewport-defining element whose
// overflow is visible on both axes (hasPropagatedOverflow), and no vertical
// scrollbar is judged for an auto-height view (heightIsAuto): its height is
// a placeholder the target does not have, and a target as tall as the
// document scrolls nowhere vertically.
func (v *LayoutView) updateAfterLayout(scrollableOverflow geometry.PhysicalRect) bool {
	if !v.hasPropagatedOverflow {
		return false
	}
	before := v.OverflowClipRect()
	client := before.Size
	if v.horizontalMode == ScrollbarModeAuto && !v.hasHorizontalScrollbar &&
		math.Round(scrollableOverflow.Size.WidthF64()) > math.Round(client.Width) {
		v.hasHorizontalScrollbar = true
	}
	if v.verticalMode == ScrollbarModeAuto && !v.hasVerticalScrollbar && !v.heightIsAuto &&
		math.Round(scrollableOverflow.Size.HeightF64()) > math.Round(client.Height) {
		v.hasVerticalScrollbar = true
	}
	return v.OverflowClipRect() != before
}

// layoutViewMaxLayouts bounds the layouts of one document while the view's
// auto scrollbars settle: one without them, one after the first appear,
// and one more because a scrollbar on one axis can make the other overflow.
const layoutViewMaxLayouts = 3
