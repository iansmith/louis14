package js

import (
	"slices"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/layout"
	urlpkg "louis14/pkg/url"

	"github.com/dop251/goja"
)

// Scrolling an element into view: Element.scrollIntoView,
// Element.scrollIntoViewIfNeeded and focus(). Mirrors
// core/scroll/scroll_into_view_util.cc and scroll_alignment.cc as they are
// at feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159, the release
// louis14 is compared with); citations below without a SHA are to that one.
//
// Blink maps the target's rect into each scroller's own coordinates.
// louis14's boxes are all in page coordinates, with every scroll offset
// applied, so a rect and the scrollports around it compare directly, across
// frames too. They are also untransformed: a transform between the target
// and a scroller is not taken into account. Neither are scroll-margin,
// scroll-padding and scroll-snap-align. A scroll is immediate: smooth
// behavior and the promise the methods return are not modeled.

// scrollAlignmentBehavior is how one axis of a rect is brought into a
// scrollport. Mirrors mojom ScrollAlignment::Behavior, whose left and top,
// and right and bottom, are one value each here: an alignment is always for a
// known axis.
type scrollAlignmentBehavior uint8

const (
	noScroll scrollAlignmentBehavior = iota
	scrollToCenter
	scrollToClosestEdge
	scrollToLeftOrTop
	scrollToRightOrBottom
)

// scrollAlignment picks the behavior by how much of the rect is in view.
// Mirrors mojom ScrollAlignment.
type scrollAlignment struct {
	rectVisible, rectHidden, rectPartial scrollAlignmentBehavior
}

// The alignments of ScrollAlignment (core/scroll/scroll_alignment.cc:51-125).
var (
	centerIfNeeded      = scrollAlignment{noScroll, scrollToCenter, scrollToClosestEdge}
	toEdgeIfNeeded      = scrollAlignment{noScroll, scrollToClosestEdge, scrollToClosestEdge}
	centerAlways        = scrollAlignment{scrollToCenter, scrollToCenter, scrollToCenter}
	leftOrTopAlways     = scrollAlignment{scrollToLeftOrTop, scrollToLeftOrTop, scrollToLeftOrTop}
	rightOrBottomAlways = scrollAlignment{scrollToRightOrBottom, scrollToRightOrBottom, scrollToRightOrBottom}
)

// scrollIntoViewParams mirrors mojom ScrollIntoViewParams.
type scrollIntoViewParams struct {
	alignX, alignY scrollAlignment
	// nearestContainer is container: "nearest" (see scrollRectToVisible).
	nearestContainer bool
	// includeSelf lets the target scroll itself when it is a scroller.
	includeSelf bool
}

// scrollIntoViewOptions is the ScrollIntoViewOptions dictionary
// (core/frame/scroll_into_view_options.idl:1-7) without behavior.
type scrollIntoViewOptions struct{ block, inline, container string }

// scrollIntoViewArgument reads scrollIntoView's argument, `optional
// (ScrollIntoViewOptions or boolean) arg = {}` (core/dom/element.idl:155). A
// boolean, which any other primitive converts to, is block start or end with
// inline nearest (Element::scrollIntoView, core/dom/element.cc:2356-2380). A bad
// enum value is thrown: in Blink it rejects the Promise<ScrollResult> that the
// scroll methods return, and none of louis14's returns one yet.
func scrollIntoViewArgument(vm *goja.Runtime, arg goja.Value) scrollIntoViewOptions {
	options := scrollIntoViewOptions{block: "auto", inline: "auto", container: "all"}
	if goja.IsUndefined(arg) || goja.IsNull(arg) {
		return options
	}
	dictionary, ok := arg.(*goja.Object)
	if !ok {
		options.block, options.inline = "end", "nearest"
		if arg.ToBoolean() {
			options.block = "start"
		}
		return options
	}
	enum := func(member, enumeration, value string, values ...string) string {
		v := dictionary.Get(member)
		if v == nil || goja.IsUndefined(v) {
			return value
		}
		s := v.String()
		if slices.Contains(values, s) {
			return s
		}
		panic(vm.NewTypeError("Failed to execute 'scrollIntoView' on 'Element': Failed to read the '" + member +
			"' property from 'ScrollIntoViewOptions': The provided value '" + s + "' is not a valid enum value of type " + enumeration + "."))
	}
	position := func(member string) string {
		return enum(member, "ScrollLogicalPosition", "auto", "start", "center", "end", "nearest", "auto")
	}
	// The inherited dictionary's member first, then in lexicographical order.
	enum("behavior", "ScrollBehavior", "auto", "auto", "instant", "smooth")
	options.block = position("block")
	options.container = enum("container", "ScrollContainer", "all", "all", "nearest")
	options.inline = position("inline")
	return options
}

// createScrollIntoViewParams mirrors CreateScrollIntoViewParams for options
// (core/scroll/scroll_into_view_util.cc:781-816). "auto" is block start,
// inline nearest (ResolveAutoAlignment, :558-573).
func createScrollIntoViewParams(options scrollIntoViewOptions, style *css.Style) scrollIntoViewParams {
	if options.block == "auto" {
		options.block = "start"
	}
	if options.inline == "auto" {
		options.inline = "nearest"
	}
	writingDirection := layout.NewWritingDirectionMode(style)
	return scrollIntoViewParams{
		alignX:           resolveToPhysicalAlignment(options, true, writingDirection),
		alignY:           resolveToPhysicalAlignment(options, false, writingDirection),
		nearestContainer: options.container == "nearest",
	}
}

// resolveToPhysicalAlignment is the alignment of one physical axis for the
// logical positions of options. Mirrors ResolveToPhysicalAlignment
// (core/scroll/scroll_into_view_util.cc:711-765).
func resolveToPhysicalAlignment(options scrollIntoViewOptions, horizontalAxis bool, writingDirection layout.WritingDirectionMode) scrollAlignment {
	// startIsRightOrBottom is whether the axis runs from right to left or
	// from bottom to top.
	alignment, startIsRightOrBottom := options.block, writingDirection.IsFlippedBlocks()
	if horizontalAxis == writingDirection.IsHorizontal() {
		alignment = options.inline
		startIsRightOrBottom = writingDirection.IsRTL() != (writingDirection.WM == layout.WritingModeSidewaysLR)
	}
	switch {
	case alignment == "center":
		return centerAlways
	case alignment == "nearest":
		return toEdgeIfNeeded
	case (alignment == "start") == startIsRightOrBottom:
		return rightOrBottomAlways
	}
	return leftOrTopAlways
}

// scrollDeltaToExpose is how far a scrollport must scroll along one axis for
// a rect to be aligned in it: the scrollport spans visibleStart to
// visibleEnd, the rect start to end. Mirrors one axis of
// CalculateScrollAlignment and GetScrollOffsetToExpose
// (core/scroll/scroll_into_view_util.cc:536-556, :818-925).
func scrollDeltaToExpose(alignment scrollAlignment, visibleStart, visibleEnd, start, end float64) float64 {
	// The visible rect is at least one LayoutUnit.
	visibleEnd = max(visibleEnd, visibleStart+layoutunit.Epsilon)
	behavior := alignment.rectHidden
	switch {
	case start >= visibleStart && end <= visibleEnd, start <= visibleStart && end >= visibleEnd:
		behavior = alignment.rectVisible // inside the scrollport or filling it
	case start < visibleEnd && end > visibleStart:
		behavior = alignment.rectPartial
	}
	switch behavior {
	case noScroll:
		return 0
	case scrollToCenter:
		return (start + end - visibleStart - visibleEnd) / 2
	case scrollToRightOrBottom:
		return end - visibleEnd
	case scrollToClosestEdge:
		size, visibleSize := end-start, visibleEnd-visibleStart
		if (end > visibleEnd && size < visibleSize) || (end < visibleEnd && size > visibleSize) {
			return end - visibleEnd
		}
	}
	return start - visibleStart
}

// scrollRectToVisible scrolls start and the boxes around it, frames' owners
// included, so that rect, in page coordinates, comes into view: each scroller
// aligns the rect as the scrollers inside it left it. boxes is the node to box
// index of the layout start is from. Mirrors ScrollRectToVisible and
// PerformBubblingScrollIntoViewWithResult
// (core/scroll/scroll_into_view_util.cc:592-650, :316-498).
//
// Blink's container: "nearest" stops once a scroller among the target's
// layout ancestors has been scrolled. Every scroller of the containing block
// chain is one, so here it stops at the first; a frame without one scrolls
// its own view, and the scroll never leaves the frame.
//
// The offsets are stored in the nodes, clamped, and the next layout applies
// them; boxes does not change. scrolled is whether any offset did.
func scrollRectToVisible(boxes map[*html.Node]*layout.Box, start *layout.Box, rect geometry.RectF, params scrollIntoViewParams) (scrolled bool) {
	for box := start; box != nil; box = scrollParent(boxes, box) {
		// AdjustRectToNotEmpty (:277-284).
		if rect.Size.Width <= 0 {
			rect.Size.Width = 1
		}
		if rect.Size.Height <= 0 {
			rect.Size.Height = 1
		}
		view := isViewBox(box)
		if (view || box.IsScrollContainer()) && (params.includeSelf || box != start) {
			var offset html.ScrollOffset
			offset, rect = scrollIntoView(boxes, box, rect, params)
			// A box with no node, the anonymous content box of a scrolling
			// fieldset, has nowhere to keep its offset yet. The scrollers
			// around it scroll as if it had.
			if box.Node != nil {
				box.Node.ScrollOffset = offset
				scrolled = scrolled || offset != box.ScrollOffset
			}
			if params.nearestContainer {
				return scrolled
			}
		}
		if isFixedToFrame(box) || (view && params.nearestContainer) {
			return scrolled
		}
	}
	return scrolled
}

// scrollIntoView returns the offset that aligns rect in scroller, a scroll
// container's box or a view's, and the part of rect in the scrollport at that
// offset. Mirrors PaintLayerScrollableArea::ScrollIntoView
// (core/paint/paint_layer_scrollable_area.cc:2548-2615) and, for the page's
// view, RootFrameViewport::ScrollIntoView
// (core/frame/root_frame_viewport.cc:378-419).
func scrollIntoView(boxes map[*html.Node]*layout.Box, scroller *layout.Box, rect geometry.RectF, params scrollIntoViewParams) (html.ScrollOffset, geometry.RectF) {
	scrollport := scrollportOf(boxes, scroller)
	oldX, oldY := layout.ScrolledContentOffset(scroller.ScrollOffset)
	offset := scroller.ClampAndRoundScrollOffset(html.ScrollOffset{
		X: oldX + scrollDeltaToExpose(params.alignX, scrollport.X(), scrollport.Right(), rect.X(), rect.Right()),
		Y: oldY + scrollDeltaToExpose(params.alignY, scrollport.Y(), scrollport.Bottom(), rect.Y(), rect.Bottom()),
	})
	newX, newY := layout.ScrolledContentOffset(offset)
	rect.Origin.X -= newX - oldX
	rect.Origin.Y -= newY - oldY
	if isViewBox(scroller) && scrollParent(boxes, scroller) == nil {
		return offset, rect
	}
	left, top := max(rect.X(), scrollport.X()), max(rect.Y(), scrollport.Y())
	right, bottom := min(rect.Right(), scrollport.Right()), min(rect.Bottom(), scrollport.Bottom())
	if right <= left || bottom <= top {
		if scrollport.IsEmpty() {
			// PhysicalRect::Intersect (core/layout/geometry/physical_rect.cc:116)
			// makes it the scroller's origin.
			origin := borderBoxRect(scroller).Origin
			if isViewBox(scroller) { // which has no place of its own
				origin = scrollport.Origin
			}
			return offset, geometry.RectF{Origin: origin}
		}
		// Clipped away entirely: the outer scrollers show where it is.
		return offset, rect
	}
	return offset, geometry.NewRectF(left, top, right-left, bottom-top)
}

// scrollportOf returns the rect scroller's contents are visible in, its
// scrollbars left out (LayoutContentRect), in page coordinates.
func scrollportOf(boxes map[*html.Node]*layout.Box, scroller *layout.Box) geometry.RectF {
	if isViewBox(scroller) {
		root := rootBox(boxes, scroller)
		if root == nil {
			return borderBoxRect(scroller)
		}
		view, _ := root.ViewScrollport()
		return geometry.NewRectF(view.Offset.X, view.Offset.Y, view.Size.Width, view.Size.Height)
	}
	return insetBorderBoxRect(scroller, scroller.Border, scroller.Scrollbar)
}

// rootBox is the box of the document element of view, a view's box. A script
// can put an element before it in the document, so it need not be the first.
func rootBox(boxes map[*html.Node]*layout.Box, view *layout.Box) *layout.Box {
	for _, child := range view.Node.Children {
		if box := boxes[child]; box != nil && box.FrameView() == view {
			return box
		}
	}
	return nil
}

func borderBoxRect(box *layout.Box) geometry.RectF {
	return geometry.NewRectF(box.X, box.Y, box.Width, box.Height)
}

// insetBorderBoxRect is box's border box less the edges.
func insetBorderBoxRect(box *layout.Box, edges ...css.BoxEdge) geometry.RectF {
	rect := borderBoxRect(box)
	for _, edge := range edges {
		rect.Origin.X += edge.Left
		rect.Origin.Y += edge.Top
		rect.Size.Width -= edge.Left + edge.Right
		rect.Size.Height -= edge.Top + edge.Bottom
	}
	rect.Size.Width, rect.Size.Height = max(rect.Size.Width, 0), max(rect.Size.Height, 0)
	return rect
}

// contentBoxRect is box's content box.
func contentBoxRect(box *layout.Box) geometry.RectF {
	return insetBorderBoxRect(box, box.Border, box.Padding, box.Scrollbar)
}

// isViewBox reports whether box is a LayoutView's box, whose node is the
// Document node.
func isViewBox(box *layout.Box) bool {
	return box.Node != nil && box.Node.TagName == "document"
}

// isFixedToFrame reports whether box is fixed to the view it is in. Mirrors
// IsFixedToFrame (core/scroll/scroll_into_view_util.cc:227-232).
func isFixedToFrame(box *layout.Box) bool {
	return box.Position == css.PositionFixed && box.OutOfFlowContainer == nil
}

// scrollParent is the box whose contents box scrolls with: its containing
// block, the view for the document element, and for a view the box of the
// frame's owner, nil at the page's. Mirrors GetScrollParent
// (core/scroll/scroll_into_view_util.cc:238-275).
func scrollParent(boxes map[*html.Node]*layout.Box, box *layout.Box) *layout.Box {
	if isViewBox(box) {
		if root := rootBox(boxes, box); root != nil {
			return root.Parent
		}
		return nil
	}
	// A box whose container is the view is a child of the document
	// element's box.
	inView := (box.Position == css.PositionAbsolute || box.Position == css.PositionFixed) && box.OutOfFlowContainer == nil
	for ; box != nil; box = box.Parent {
		if view := box.FrameView(); view != nil {
			return view
		}
		if !inView {
			return box.Parent
		}
	}
	return nil
}

// scrollTarget is what of an element is scrolled into view.
type scrollTarget struct {
	box   *layout.Box // Blink's EnclosingBox: where the scroll starts
	rect  geometry.RectF
	style *css.Style
}

// enclosingBox is the box of node or else of the nearest element around it that
// has one, or nil. Mirrors LayoutObject::EnclosingBox.
func enclosingBox(boxes map[*html.Node]*layout.Box, node *html.Node) *layout.Box {
	for n := node; n != nil; n = html.LayoutTreeBuilderTraversalParent(n) {
		if box := boxes[n]; box != nil && box.LayoutNode != nil && !layout.IsLayoutInline(box.Style, n) {
			return box
		}
	}
	return nil
}

// scrollTargetOf returns node's scroll target in a layout, or false when node
// has no layout object. Mirrors Node::BoundingBoxForScrollIntoView
// (core/dom/node.cc:1414-1420).
func (ctx *domContext) scrollTargetOf(boxes map[*html.Node]*layout.Box, node *html.Node) (scrollTarget, bool) {
	if ctx.isInHiddenContents(boxes, node) {
		return scrollTarget{}, false
	}
	return layoutTargetOf(boxes, node)
}

// layoutTargetOf is scrollTargetOf without the check for contents that Blink
// does not render (hidesContents).
func layoutTargetOf(boxes map[*html.Node]*layout.Box, node *html.Node) (scrollTarget, bool) {
	container := enclosingBox(boxes, node)
	if container == nil {
		return scrollTarget{}, false
	}
	if container.Node == node {
		// The union of the border boxes.
		rect := borderBoxRect(container)
		for _, fragment := range fragmentsOf(container)[1:] {
			rect = rect.UnionEvenIfEmpty(borderBoxRect(fragment))
		}
		return scrollTarget{box: container, rect: rect, style: container.Style}, true
	}

	// An inline, or a box louis14 makes no box for (a table section, an SVG
	// child): look for its layout object in the block around it.
	object := findLayoutObject(container.LayoutNode, node)
	if object == nil {
		return scrollTarget{}, false
	}
	target := scrollTarget{box: container, style: object.Style()}
	if node.NamespaceURI() == html.SVGNamespaceURI {
		// Not the child's own bounding box: the whole <svg>.
		target.rect = borderBoxRect(container)
		return target, true
	}
	target.rect = outlineRect(fragmentsOf(container), object)
	return target, true
}

// fragmentsOf returns box, the first fragment of its element, and the
// element's other fragments, when it breaks across columns.
func fragmentsOf(box *layout.Box) []*layout.Box {
	fragments := []*layout.Box{box}
	root := box
	for root.Parent != nil {
		root = root.Parent
	}
	var walk func(parent *layout.Box)
	walk = func(parent *layout.Box) {
		for _, child := range parent.Children {
			if child != box && child.LayoutNode == box.LayoutNode {
				fragments = append(fragments, child)
			}
			walk(child)
		}
	}
	walk(root)
	return fragments
}

// findLayoutObject returns the layout object of node below parent, or nil.
func findLayoutObject(parent *layout.LayoutInputNode, node *html.Node) *layout.LayoutInputNode {
	for _, child := range parent.Children() {
		if child.DOMNode == node && !child.IsAnonymous() && !child.IsText() {
			return child
		}
		if found := findLayoutObject(child, node); found != nil {
			return found
		}
	}
	return nil
}

// outlineRect is the union of the rects object, a layout object with no box of
// its own in containers, the fragments of its enclosing box, has in them: those
// of its lines, and of the text and boxes in it. Mirrors the union of
// LayoutInline's OutlineRects(kIncludeBlockInkOverflow), which leaves
// out-of-flow boxes, and what a box that clips its overflow holds, out.
//
// An object with nothing to see is a point, as in LayoutInline::
// AbsoluteBoundingBoxRectHandlingEmptyInline and AnchorPhysicalLocation
// (core/layout/layout_inline.cc:544-555, :521-542): that of its first box. In
// Blink an empty inline and a <br> always have a place in their line. Layout
// here makes no box for a <br>, and one for an empty inline only if it paints
// or contains something of its own (inlineBoxPaintsOrContains). Without a box
// the object stands at the next box in its block, or where the block's content
// starts, until LOU-1352 finds its place in the line.
func outlineRect(containers []*layout.Box, object *layout.LayoutInputNode) geometry.RectF {
	places := placesAround(containers[0].LayoutNode, object)
	var rect geometry.RectF
	var first, next *layout.Box
	var walk func(parent *layout.Box)
	walk = func(parent *layout.Box) {
		for _, child := range parent.Children {
			if child.Position == css.PositionAbsolute || child.Position == css.PositionFixed {
				continue
			}
			node := child.Node // of a text box, the element the text is in
			if child.TextNode != nil {
				node = child.TextNode
			}
			place := places[node]
			switch {
			case place == insideObject:
				rect = rect.Union(borderBoxRect(child))
				if first == nil {
					first = child
				}
			case place == afterObject && next == nil:
				next = child
			}
			if place != insideObject || !child.HasNonVisibleOverflow() {
				walk(child)
			}
		}
	}
	for _, container := range containers {
		walk(container)
	}
	if !rect.IsEmpty() {
		return rect
	}
	if first == nil {
		first = next
	}
	if first == nil {
		return contentStart(containers[0])
	}
	return geometry.NewRectF(first.X, first.Y, 0, 0)
}

// objectPlace is where a node's layout object is in tree order, relative to
// another one.
type objectPlace uint8

const (
	beforeObject objectPlace = iota // or around it
	insideObject                    // or the object itself
	afterObject
)

// placesAround returns the places relative to object of the nodes that have a
// layout object in container, which object is in. Those before it are left out.
func placesAround(container, object *layout.LayoutInputNode) map[*html.Node]objectPlace {
	places := map[*html.Node]objectPlace{}
	var walk func(parent *layout.LayoutInputNode, place objectPlace) objectPlace
	walk = func(parent *layout.LayoutInputNode, place objectPlace) objectPlace {
		for _, child := range parent.Children() {
			if child == object {
				places[child.DOMNode] = insideObject
				walk(child, insideObject)
				place = afterObject
				continue
			}
			if place != beforeObject && child.DOMNode != nil && !child.IsAnonymous() {
				places[child.DOMNode] = place
			}
			place = walk(child, place)
		}
		return place
	}
	walk(container, beforeObject)
	return places
}

// contentStart is the point where the lines of box start, in its content box as
// scrolled.
func contentStart(box *layout.Box) geometry.RectF {
	content := contentBoxRect(box)
	dx, dy := layout.ScrolledContentOffset(box.ScrollOffset)
	content.Origin.X -= dx
	content.Origin.Y -= dy
	return lineRelativeRect(content, box.Style, layout.LogicalOffset{}, layout.LogicalSize{})
}

// lineRelativeRect is the rect with the given offset and size in the lines of a
// box with style and the rect outer, in page coordinates: the offset is from
// the left side of the lines, as they read left to right, and the first of
// them, as in Blink's caret rects (core/layout/inline/caret_rect.cc:237).
func lineRelativeRect(outer geometry.RectF, style *css.Style, offset layout.LogicalOffset, size layout.LogicalSize) geometry.RectF {
	mode := layout.WritingDirectionMode{WM: layout.NewWritingDirectionMode(style).WM, Dir: layout.DirectionLTR}
	physicalSize := layout.ToPhysicalSize(size, mode.WM)
	converter := layout.NewConverter(mode, layout.PhysicalSize{Width: outer.Width(), Height: outer.Height()})
	at := converter.ToPhysicalOffset(offset, physicalSize)
	return geometry.NewRectF(outer.X()+at.X, outer.Y()+at.Y, physicalSize.Width, physicalSize.Height)
}

// scrollIntoView is Element.scrollIntoView (Element::scrollIntoViewWithOptions
// and ScrollIntoViewNoVisualUpdate, core/dom/element.cc:2382-2457): the
// element itself, when it is a scroller, does not scroll.
func (e *elementAccessor) scrollIntoView(options scrollIntoViewOptions) {
	if boxes, target, ok := e.ctx.updatedScrollTarget(e.node); ok {
		params := createScrollIntoViewParams(options, target.style)
		params.includeSelf = target.box.Node != e.node
		scrollRectToVisible(boxes, target.box, target.rect, params)
	}
}

// scrollIntoViewIfNeeded is Element.scrollIntoViewIfNeeded
// (core/dom/element.cc:2459-2481).
func (e *elementAccessor) scrollIntoViewIfNeeded(center bool) {
	alignment := toEdgeIfNeeded
	if center {
		alignment = centerIfNeeded
	}
	if boxes, target, ok := e.ctx.updatedScrollTarget(e.node); ok {
		scrollRectToVisible(boxes, target.box, target.rect, scrollIntoViewParams{alignX: alignment, alignY: alignment, includeSelf: true})
	}
}

// updatedScrollTarget brings layout up to date and returns its boxes and
// node's scroll target in it, or false when node has no layout object.
func (ctx *domContext) updatedScrollTarget(node *html.Node) (boxes map[*html.Node]*layout.Box, target scrollTarget, ok bool) {
	if ctx.updateLayout == nil {
		return nil, scrollTarget{}, false
	}
	boxes = ctx.updateLayout()
	target, ok = ctx.scrollTargetOf(boxes, node)
	return boxes, target, ok
}

// focusElement is Element::Focus (core/dom/element.cc:8727-8809, :8304-8390 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It does nothing for the focused
// element, and for one that is not focusable in the layout as it is before
// :focus matches; a <label> passes the focus on to its control
// (HTMLLabelElement::Focus, core/html/forms/html_label_element.cc:334-353,
// :310 @ a9f50e52) and a shadow host to an element in its tree
// (focusableArea).
func (ctx *domContext) focusElement(element *html.Node, suppressFocusVisible, preventScroll bool) {
	if ctx.doc.FocusedElement == element || element.TreeScope().GetDocument() == nil {
		return
	}
	var boxes map[*html.Node]*layout.Box
	if ctx.updateLayout != nil {
		boxes = ctx.updateLayout()
	}
	for !ctx.isFocusable(boxes, element) {
		if element.HasHTMLTagName("label") {
			element = labeledControl(element)
		} else {
			element = ctx.focusableArea(boxes, element)
		}
		if element == nil || element == ctx.doc.FocusedElement {
			return
		}
	}
	ctx.doc.FocusElement(element, suppressFocusVisible, true)
	if preventScroll {
		return
	}
	// HTMLAreaElement::UpdateSelectionOnFocus (core/html/html_area_element.cc:
	// 247-258) scrolls the image.
	if element.HasHTMLTagName("area") {
		element = areaImage(element)
	}
	if boxes, target, ok := ctx.updatedScrollTarget(element); ok {
		ctx.scrollFocusedElementIntoView(boxes, element, target)
	}
}

// isFocusable reports whether element, which is connected, can take focus in
// the layout with boxes. Mirrors Element::IsFocusable (core/dom/element.cc:
// 9287-9296, :8853-8862 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// asks SupportsFocus and IsFocusableStyle, and the overrides of the latter.
func (ctx *domContext) isFocusable(boxes map[*html.Node]*layout.Box, element *html.Node) bool {
	supportsFocus := html.SupportsFocus(element, ctx.hasFocusEventListeners(element), ctx.isKeyboardFocusableScroller(boxes, element))
	switch {
	case element.HasHTMLTagName("audio"), element.HasHTMLTagName("video"):
		// HTMLMediaElement::IsFocusableState (core/html/media/
		// html_media_element.cc:790-796) asks for no style.
		return supportsFocus
	case element.HasHTMLTagName("area"):
		// HTMLAreaElement::IsFocusableStyle (core/html/html_area_element.cc:
		// 212-226): that of the image, and Element::tabIndex.
		image := areaImage(element)
		return supportsFocus && html.TabIndex(element) >= 0 && image != nil && ctx.isFocusableStyle(boxes, image)
	case element.HasHTMLTagName("object"), element.HasHTMLTagName("embed"):
		// HTMLPlugInElement::IsFocusableStyle (core/html/html_plugin_element.cc:
		// 644-656). Of what plugin_is_available_ says there is only a frame.
		supportsFocus = supportsFocus || ctx.isLayoutEmbeddedContent(boxes, element) &&
			element.GetObjectContentType() == html.ObjectContentTypeFrame &&
			(element.TagName == "object" || element.PlugInURL() != "")
	}
	return supportsFocus && ctx.isFocusableStyle(boxes, element)
}

// isFocusableStyle reports whether element is rendered and its style lets it
// take focus: it is visible and not inert. Mirrors Element::IsFocusableStyle
// (core/dom/element.cc:1002-1085, :933 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and ComputedStyle::IsFocusable.
// What is in a <canvas> has no layout object, but takes focus if it would have
// one and the canvas could. Without a layout only inertness is known.
func (ctx *domContext) isFocusableStyle(boxes map[*html.Node]*layout.Box, element *html.Node) bool {
	if html.IsInert(element) {
		return false
	}
	if ctx.updateLayout == nil {
		return true
	}
	target, ok := layoutTargetOf(boxes, element)
	if !ok || target.style.GetVisibility() != "visible" {
		return false
	}
	if !ctx.isInHiddenContents(boxes, element) {
		return !isNonRendered(element)
	}
	for n := html.FlatTreeTraversalParent(element); n != nil; n = html.FlatTreeTraversalParent(n) {
		if n.HasHTMLTagName("canvas") {
			canvas, ok := ctx.scrollTargetOf(boxes, n)
			return ok && canvas.style.GetVisibility() == "visible"
		}
	}
	return false
}

// isNonRendered reports whether an SVG element is, or is in, one that is never
// rendered itself. Mirrors SVGGraphicsElement::IsNonRendered (core/svg/
// svg_graphics_element.cc:87-99 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// which looks for a LayoutSVGHiddenContainer.
func isNonRendered(element *html.Node) bool {
	for ; element.IsSVGElement(); element = html.FlatTreeTraversalParent(element) {
		switch element.TagName {
		case "defs", "symbol", "marker", "clippath", "mask", "pattern", "lineargradient", "radialgradient", "filter":
			return true
		}
	}
	return false
}

// hasFocusEventListeners mirrors SVGElement::HasFocusEventListeners
// (core/svg/svg_element.cc:902-907 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The content attributes of these events are no listeners in louis14
// (eventHandlerContentAttributes).
func (ctx *domContext) hasFocusEventListeners(element *html.Node) bool {
	return slices.ContainsFunc([]string{"focusin", "focusout", "focus", "blur"}, func(typ string) bool {
		_, hasHandler := element.GetAttribute("on" + typ)
		return hasHandler || ctx.hasEventListeners(element, typ)
	})
}

// isKeyboardFocusableScroller reports whether element has a layout object that
// the user can scroll. Mirrors Element::CanBeKeyboardFocusableScroller
// (core/dom/element.cc:9135, :8701 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// and LayoutBox::IsUserScrollable (core/layout/layout_box_hot.cc:67-70, same
// SHA).
func (ctx *domContext) isKeyboardFocusableScroller(boxes map[*html.Node]*layout.Box, element *html.Node) bool {
	box := boxes[element]
	if box == nil || !box.IsScrollContainer() || ctx.isInHiddenContents(boxes, element) {
		return false
	}
	scrolls := func(overflow css.OverflowType) bool {
		return overflow == css.OverflowAuto || overflow == css.OverflowScroll
	}
	return box.MinimumScrollOffset.X != box.MaximumScrollOffset.X && scrolls(box.Style.GetOverflowX()) ||
		box.MinimumScrollOffset.Y != box.MaximumScrollOffset.Y && scrolls(box.Style.GetOverflowY())
}

// areaImage returns the image an <area> is of, or nil: the first in the
// document that uses the map the area is in. Mirrors
// HTMLAreaElement::ImageElement (core/html/html_area_element.cc:193-198) and
// HTMLMapElement::ImageElement and MatchesUseMap (core/html/html_map_element.cc:
// 61-83).
func areaImage(area *html.Node) *html.Node {
	mapElement := area.Parent
	for mapElement != nil && !mapElement.HasHTMLTagName("map") {
		mapElement = mapElement.Parent
	}
	if mapElement == nil {
		return nil
	}
	name, _ := mapElement.GetAttribute("name")
	name = strings.TrimPrefix(name, "#")
	id, _ := mapElement.GetAttribute("id")
	return firstMatch(area.TreeScope().GetDocument().Root, func(image *html.Node) bool {
		useMap, _ := image.GetAttribute("usemap")
		return image.HasHTMLTagName("img") && len(useMap) > 1 && (useMap[1:] == name || useMap[1:] == id)
	})
}

// labeledControl returns the control of a <label>, or nil. Mirrors
// HTMLLabelElement::Control (core/html/forms/html_label_element.cc:62-115).
// Form-associated custom elements are not supported.
func labeledControl(label *html.Node) *html.Node {
	id, ok := label.GetAttribute("for")
	if !ok {
		return firstMatch(label, isLabelable)
	}
	if control := label.TreeScope().GetElementByID(id); control != nil && isLabelable(control) {
		return control
	}
	return nil
}

// isLabelable mirrors HTMLElement::IsLabelable and its overrides.
func isLabelable(element *html.Node) bool {
	if element.NamespaceURI() != html.XHTMLNamespaceURI {
		return false
	}
	switch element.TagName {
	case "input":
		return html.InputTypeName(element) != "hidden"
	case "button", "meter", "output", "progress", "select", "textarea":
		return true
	}
	return false
}

// focusableArea returns the element that takes the focus for element, which is
// not focusable: for a shadow host that delegates focus, the focused element
// if that is in it, else the first in its tree with autofocus that is
// focusable, or else the first that is. Nil if there is none. Mirrors
// Element::GetFocusableArea and GetFocusDelegate (core/dom/element.cc:
// 8629-8705, :8216-8287 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and
// ContainerNode::GetAutofocusDelegate (core/dom/container_node.cc:1902-1929,
// :1873 @ a9f50e52).
func (ctx *domContext) focusableArea(boxes map[*html.Node]*layout.Box, element *html.Node) *html.Node {
	root := element.GetShadowRoot()
	if root == nil || !root.DelegatesFocus() {
		return nil
	}
	if focused := ctx.doc.FocusedElement; focused != nil && element.IsShadowIncludingInclusiveAncestorOf(focused) {
		return focused
	}
	var area *html.Node
	take := func(descendant *html.Node) bool {
		if area = descendant; !ctx.isFocusable(boxes, descendant) {
			area = ctx.focusableArea(boxes, descendant)
		}
		return area != nil
	}
	if !walkTree(root.RootNode(), func(descendant *html.Node) bool {
		_, autofocus := descendant.GetAttribute("autofocus")
		return autofocus && take(descendant)
	}) {
		walkTree(root.RootNode(), take)
	}
	return area
}

// firstMatch returns the first element in root's tree, in tree order, that
// matches, or nil.
func firstMatch(root *html.Node, matches func(*html.Node) bool) (match *html.Node) {
	walkTree(root, func(element *html.Node) bool {
		if matches(element) {
			match = element
		}
		return match != nil
	})
	return match
}

// scrollFocusedElementIntoView scrolls for element, whose scroll target in
// boxes is target, having been focused.
// Mirrors the scrolling of Element::UpdateSelectionOnFocus
// (core/dom/element.cc:8993-9059) and of HTMLInputElement's override
// (core/html/forms/html_input_element.cc:362-391): element itself is
// scrolled into view, then the caret in a text field, and nothing for an
// element whose content is a frame.
func (ctx *domContext) scrollFocusedElementIntoView(boxes map[*html.Node]*layout.Box, element *html.Node, target scrollTarget) {
	isTextField := html.IsTextField(element)
	if !isTextField && (html.IsTextControl(element) || html.IsRootEditableElement(element)) {
		// In a <textarea> and in editable content Blink reveals the caret or
		// the selection, not the element. LOU-1352 is to do that; until then
		// nothing is scrolled.
		return
	}
	params := scrollIntoViewParams{alignX: centerIfNeeded, alignY: centerIfNeeded, includeSelf: true}
	if !isTextField {
		if ctx.isLayoutEmbeddedContent(boxes, element) {
			return
		}
		// A box partly in view stays where it is sideways.
		params.alignX.rectPartial = noScroll
		scrollRectToVisible(boxes, target.box, target.rect, params)
		return
	}
	if scrollRectToVisible(boxes, target.box, target.rect, params) {
		var ok bool
		if boxes, target, ok = ctx.updatedScrollTarget(element); !ok {
			return
		}
	}
	// FrameSelection::RevealSelection with its default alignment
	// (core/editing/frame_selection.cc:1441-1478, frame_selection.h:317-319).
	// It scrolls from the box the caret is in, so the inner editor first.
	from := target.box
	if editor := boxes[html.InnerEditor(element)]; editor != nil {
		from = editor
	}
	scrollRectToVisible(boxes, from, innerEditorCaretRect(target.box), params)
}

// isLayoutEmbeddedContent reports whether the layout object of element, which
// has been laid out, is a LayoutEmbeddedContent: a frame's or a plug-in's, and
// not the image or the fallback content of an <object> or <embed>
// (HTMLPlugInElement::CreateLayoutObject, core/html/html_plugin_element.cc:
// 351-367).
func (ctx *domContext) isLayoutEmbeddedContent(boxes map[*html.Node]*layout.Box, element *html.Node) bool {
	switch {
	case element.IsImageType():
		return false
	case element.HasHTMLTagName("object"):
		return !element.HasFallbackContent() || layout.CurrentContentDocument(element, ctx.baseDirOf(boxes, element)) != nil
	}
	return element.HasHTMLTagName("iframe") || element.HasHTMLTagName("embed")
}

// baseDirOf is the BaseDir of the document element, which has been laid out,
// is in: a frame's, or ctx's.
func (ctx *domContext) baseDirOf(boxes map[*html.Node]*layout.Box, element *html.Node) string {
	if box := boxes[element]; box != nil && box.Style != nil {
		return box.Style.BaseDir
	}
	return ctx.doc.BaseDir
}

// isInHiddenContents reports whether node, or the frame it is in, is among
// contents that have no layout objects (hidesContents).
func (ctx *domContext) isInHiddenContents(boxes map[*html.Node]*layout.Box, node *html.Node) bool {
	for node != nil {
		parent := html.LayoutTreeBuilderTraversalParent(node)
		if parent != nil && ctx.hidesContents(boxes, parent) {
			return true
		}
		if view := boxes[node]; parent == nil && view != nil && isViewBox(view) {
			if owner := scrollParent(boxes, view); owner != nil {
				parent = owner.Node
			}
		}
		node = parent
	}
	return false
}

// hidesContents reports whether the children of element have no layout objects
// in Blink: those of a replaced element (LayoutReplaced::CanHaveChildren,
// core/layout/layout_replaced.h:70), of a text control and of a drop-down
// <select>. An <object> shows its own when its image is broken
// (HTMLObjectElement::RenderFallbackContent, core/html/html_object_element.cc:
// 298). Layout here makes none either for an <iframe> or a media element, but
// makes boxes for those in a <canvas>.
func (ctx *domContext) hidesContents(boxes map[*html.Node]*layout.Box, element *html.Node) bool {
	switch {
	case !html.IsReplacedElement(element) || element.TagName == "svg":
		return false
	case element.TagName == "select":
		return element.UsesMenuList()
	case element.TagName == "object" && element.IsImageType():
		return images.ImageIsPotentiallyAvailable(urlpkg.CompleteURL(element.PlugInURL(), ctx.baseDirOf(boxes, element)), ctx.engine.imageFetcher)
	case element.TagName == "object":
		return ctx.isLayoutEmbeddedContent(boxes, element)
	}
	return true
}

// innerEditorCaretRect is the caret at the start of the text field whose box is
// box, at whole pixels: before its text, or without one in the middle of the
// content box, where its line would be, as tall as the font. It is 1px wide
// (LocalFrameView::BarCaretWidth). Text against the direction of the field has
// it where the line starts (AdjustInlineCaretPositionForBidiText, core/editing/
// bidi_adjustment.cc:437-456 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// Mirrors LayoutBoxModelObject::
// LocalCaretRectForEmptyElement (core/layout/layout_box_model_object.cc:
// 849-965). Not ported: a selection that is not at the start of the text.
func innerEditorCaretRect(box *layout.Box) geometry.RectF {
	if editor := html.InnerEditor(box.Node); editor != nil && len(editor.Children) > 0 {
		if text, _ := layout.ComputeInlineCaretPosition(box, editor.Children[0], 0); text != nil {
			// The value is one line, all of it laid out, which the text at its
			// start starts.
			isRTL := text.Parent.BaseDirection == layout.DirectionRTL
			text = layout.LastLogicalLeaf(text.Parent.FragmentItems(), !isRTL, true)
			rect := geometry.NewRectF(text.X, text.Y, text.Width, text.Height)
			size := layout.ToLogicalSize(layout.PhysicalSize{Width: text.Width, Height: text.Height}, layout.NewWritingDirectionMode(text.Style).WM)
			var start layout.LogicalOffset
			if isRTL {
				start.InlineOffset = size.InlineSize
			}
			return wholePixelRect(lineRelativeRect(rect, text.Style, start, layout.LogicalSize{InlineSize: 1, BlockSize: size.BlockSize}))
		}
	}
	content, style := contentBoxRect(box), box.Style
	size := layout.ToLogicalSize(layout.PhysicalSize{Width: content.Width(), Height: content.Height()}, layout.NewWritingDirectionMode(style).WM)
	caret := layout.LogicalSize{InlineSize: 1, BlockSize: box.LayoutNode.DocumentElement().LayoutView().PrimaryFontHeight(style)}
	isLTR := style.GetDirection() == css.DirectionLTR
	maxOffset := max(size.InlineSize-caret.InlineSize, 0)
	var offset float64
	switch align, _ := style.Get("text-align"); align {
	case "left", "-webkit-left":
	case "center", "-webkit-center", "-internal-center":
		offset = min(size.InlineSize/2, maxOffset)
	case "right", "-webkit-right":
		offset = maxOffset
	case "end":
		if isLTR {
			offset = maxOffset
		}
	default:
		if !isLTR {
			offset = maxOffset
		}
	}
	return wholePixelRect(lineRelativeRect(content, style,
		layout.LogicalOffset{InlineOffset: offset, BlockOffset: (size.BlockSize - caret.BlockSize) / 2}, caret))
}

// wholePixelRect is the smallest rect at whole pixels around rect.
func wholePixelRect(rect geometry.RectF) geometry.RectF {
	r := geometry.ToEnclosingRect(rect)
	return geometry.NewRectF(float64(r.Min.X), float64(r.Min.Y), float64(r.Dx()), float64(r.Dy()))
}
