package js

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
	"louis14/pkg/layout"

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
// inline nearest (Element::scrollIntoView, core/dom/element.cc:2356-2380).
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
		// A box with no node, the anonymous content box of a scrolling
		// fieldset, has nowhere to keep an offset.
		if (view || (box.IsScrollContainer() && box.Node != nil)) && (params.includeSelf || box != start) {
			rect = scrollIntoView(boxes, box, rect, params)
			scrolled = scrolled || box.Node.ScrollOffset != box.ScrollOffset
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

// scrollIntoView scrolls scroller, a scroll container's box or a view's, to
// align rect in it, and returns the part of rect in the scrollport after
// that. Mirrors PaintLayerScrollableArea::ScrollIntoView
// (core/paint/paint_layer_scrollable_area.cc:2548-2615) and, for the page's
// view, RootFrameViewport::ScrollIntoView
// (core/frame/root_frame_viewport.cc:378-419).
func scrollIntoView(boxes map[*html.Node]*layout.Box, scroller *layout.Box, rect geometry.RectF, params scrollIntoViewParams) geometry.RectF {
	scrollport := scrollportOf(boxes, scroller)
	oldX, oldY := layout.ScrolledContentOffset(scroller.ScrollOffset)
	target := func(old, delta, lo, hi float64) float64 {
		return max(min(snapScrollOffsetToPhysicalPixels(old+delta), hi), lo)
	}
	offset := html.ScrollOffset{
		X: target(oldX, scrollDeltaToExpose(params.alignX, scrollport.X(), scrollport.Right(), rect.X(), rect.Right()),
			scroller.MinimumScrollOffset.X, scroller.MaximumScrollOffset.X),
		Y: target(oldY, scrollDeltaToExpose(params.alignY, scrollport.Y(), scrollport.Bottom(), rect.Y(), rect.Bottom()),
			scroller.MinimumScrollOffset.Y, scroller.MaximumScrollOffset.Y),
	}
	scroller.Node.ScrollOffset = offset
	newX, newY := layout.ScrolledContentOffset(offset)
	rect.Origin.X -= newX - oldX
	rect.Origin.Y -= newY - oldY
	if isViewBox(scroller) && scrollParent(boxes, scroller) == nil {
		return rect
	}
	left, top := max(rect.X(), scrollport.X()), max(rect.Y(), scrollport.Y())
	right, bottom := min(rect.Right(), scrollport.Right()), min(rect.Bottom(), scrollport.Bottom())
	if right <= left || bottom <= top {
		if scrollport.IsEmpty() {
			// PhysicalRect::Intersect (core/layout/geometry/physical_rect.cc:116).
			return geometry.NewRectF(scroller.X, scroller.Y, 0, 0)
		}
		// Clipped away entirely: the outer scrollers show where it is.
		return rect
	}
	return geometry.NewRectF(left, top, right-left, bottom-top)
}

// scrollportOf returns the rect scroller's contents are visible in, its
// scrollbars left out (LayoutContentRect), in page coordinates.
func scrollportOf(boxes map[*html.Node]*layout.Box, scroller *layout.Box) geometry.RectF {
	if isViewBox(scroller) {
		view, _ := boxes[documentElement(scroller.Node)].ViewScrollport()
		return geometry.NewRectF(view.Offset.X, view.Offset.Y, view.Size.Width, view.Size.Height)
	}
	return insetBorderBoxRect(scroller, scroller.Border, scroller.Scrollbar)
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
		return boxes[documentElement(box.Node)].Parent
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
	box       *layout.Box   // Blink's EnclosingBox: where the scroll starts
	fragments []*layout.Box // of box's element, box first
	rect      geometry.RectF
	style     *css.Style
	// isBox is whether the element's own layout object is box.
	isBox bool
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
// has no layout object. Mirrors LayoutObject::EnclosingBox and
// Node::BoundingBoxForScrollIntoView (core/dom/node.cc:1414-1420).
func scrollTargetOf(boxes map[*html.Node]*layout.Box, node *html.Node) (scrollTarget, bool) {
	container := enclosingBox(boxes, node)
	if container == nil {
		return scrollTarget{}, false
	}
	fragments := fragmentsOf(container)
	if container.Node == node {
		// The union of the border boxes.
		rect := borderBoxRect(container)
		for _, fragment := range fragments[1:] {
			rect = rect.UnionEvenIfEmpty(borderBoxRect(fragment))
		}
		return scrollTarget{box: container, fragments: fragments, rect: rect, style: container.Style, isBox: true}, true
	}

	// An inline, or a box louis14 makes no box for (a table section, an SVG
	// child): look for its layout object in the block around it.
	object := findLayoutObject(container.LayoutNode, node)
	if object == nil {
		return scrollTarget{}, false
	}
	target := scrollTarget{box: container, fragments: fragments, style: object.Style()}
	if node.NamespaceURI() == html.SVGNamespaceURI {
		// Not the child's own bounding box: the whole <svg>.
		target.rect = borderBoxRect(container)
		return target, true
	}
	l := newCaretLocator(boxes, node)
	switch {
	case isBreak(node):
		target.rect = l.lineBreakRect(node)
	case isInlineObject(object):
		target.rect = l.inlineBoundingBox(fragments, node)
	default:
		target.rect = l.outlineRect(fragments, node)
	}
	if target.rect == (geometry.RectF{}) {
		dx, dy := layout.ScrolledContentOffset(container.ScrollOffset)
		target.rect.Origin.X, target.rect.Origin.Y = container.X-dx, container.Y-dy
	}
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
	forEachBox(root.Children, func(b *layout.Box) {
		if b != box && b.LayoutNode == box.LayoutNode {
			fragments = append(fragments, b)
		}
	})
	return fragments
}

// forEachBox calls visit for boxes and all the boxes in them, in tree order.
func forEachBox(boxes []*layout.Box, visit func(*layout.Box)) {
	for _, box := range boxes {
		visit(box)
		forEachBox(box.Children, visit)
	}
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

// outlineRect is the union of the rects node, a descendant of the node of
// containers with no box of its own, has in them: its fragments, and the text
// and boxes in it. Mirrors the union of LayoutInline's
// OutlineRects(kIncludeBlockInkOverflow), which leaves out-of-flow boxes, and
// what a box that clips its overflow holds, out. That of an inline without
// content is not in it: louis14 only makes a box for one with edges
// (emptyInlineRect).
func (l *caretLocator) outlineRect(containers []*layout.Box, node *html.Node) geometry.RectF {
	var rect geometry.RectF
	var walk func(parent *layout.Box, inside bool)
	walk = func(parent *layout.Box, inside bool) {
		for _, child := range parent.Children {
			if child.Position == css.PositionAbsolute || child.Position == css.PositionFixed {
				continue
			}
			childInside := inside || isLayoutDescendant(child.Node, node)
			if childInside && child.Node != nil && !l.isEmptyInlineBox(child) {
				rect = rect.Union(borderBoxRect(child))
			}
			if !childInside || !child.HasNonVisibleOverflow() {
				walk(child, childInside)
			}
		}
	}
	for _, container := range containers {
		walk(container, false)
	}
	return rect
}

// isLayoutDescendant reports whether n is ancestor or below it in the flat
// tree.
func isLayoutDescendant(n, ancestor *html.Node) bool {
	for ; n != nil; n = html.LayoutTreeBuilderTraversalParent(n) {
		if n == ancestor {
			return true
		}
	}
	return false
}

// inlineBoundingBox is the rect of node, an inline whose container has the
// fragments containers, or a point for one with nothing to see: that of its
// first item. Mirrors LayoutInline::AbsoluteBoundingBoxRectHandlingEmptyInline
// and AnchorPhysicalLocation (core/layout/layout_inline.cc:544-555, :521-542).
func (l *caretLocator) inlineBoundingBox(containers []*layout.Box, node *html.Node) geometry.RectF {
	rect := l.outlineRect(containers, node)
	inline := l.inline(node)
	context := inline.context
	if context == nil {
		return rect
	}
	for i := inline.openTag; i < inline.closeTag; i++ {
		if tag := context.tags[i]; tag.isOpen && l.inline(tag.object.DOMNode).isEmptyInline() {
			rect = rect.Union(l.emptyInlineRect(context, tag.object.DOMNode))
		}
	}
	if !rect.IsEmpty() {
		return rect
	}
	if inline.isEmptyInline() {
		rect = l.emptyInlineRect(context, node)
	} else if leaf := context.leaves[context.tags[inline.openTag].leaf]; leaf.box != nil {
		rect = borderBoxRect(leaf.box)
	} else if leaf.kind == inlineBreak && leaf.line != nil {
		rect = l.breakRect(context, leaf)
	}
	return geometry.NewRectF(rect.X(), rect.Y(), 0, 0)
}

// isEmptyInlineBox reports whether box is that of an inline without content.
func (l *caretLocator) isEmptyInlineBox(box *layout.Box) bool {
	return len(l.inlineBoxes[box.Node]) > 0 && l.inline(box.Node).isEmptyInline()
}

// isInlineObject reports whether object is a LayoutInline.
func isInlineObject(object *layout.LayoutInputNode) bool {
	return object != nil && !object.IsAnonymous() && !object.IsText() && layout.IsLayoutInline(object.Style(), object.DOMNode)
}

// hasNextSibling reports whether a layout object, text included, follows object
// in its parent (LayoutObject::NextSibling).
func (l *caretLocator) hasNextSibling(object *layout.LayoutInputNode) bool {
	if object.Parent() == nil {
		return false
	}
	for _, sibling := range slices.Backward(object.Parent().Children()) {
		if sibling == object {
			return false
		}
		if !sibling.IsText() || l.objects[sibling.DOMNode] != nil {
			return true
		}
	}
	return false
}

// scrollIntoView is Element.scrollIntoView (Element::scrollIntoViewWithOptions
// and ScrollIntoViewNoVisualUpdate, core/dom/element.cc:2382-2457): the
// element itself, when it is a scroller, does not scroll.
func (e *elementAccessor) scrollIntoView(options scrollIntoViewOptions) {
	if boxes, target, ok := e.ctx.updatedScrollTarget(e.node); ok {
		params := createScrollIntoViewParams(options, target.style)
		params.includeSelf = !target.isBox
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
	target, ok = scrollTargetOf(boxes, node)
	return boxes, target, ok
}

// scrollFocusedElementIntoView scrolls for element having been focused.
// Mirrors the scrolling of Element::UpdateSelectionOnFocus
// (core/dom/element.cc:8993-9059) and its overrides for text controls
// (HTMLInputElement, core/html/forms/html_input_element.cc:362-391;
// HTMLTextAreaElement, html_text_area_element.cc:402-417): the caret is
// revealed in editable content and in a text control, any other element
// itself, and nothing for an element whose content is a frame. Blink does not
// get here for an element that is not focusable; louis14 focuses it all the
// same (FocusElement), without scrolling.
func (ctx *domContext) scrollFocusedElementIntoView(element *html.Node) {
	if !html.SupportsFocus(element) || html.IsInert(element) {
		return
	}
	boxes, target, ok := ctx.updatedScrollTarget(element)
	if !ok || target.style.GetVisibility() != "visible" { // Element::IsFocusableStyle
		return
	}
	params := scrollIntoViewParams{alignX: centerIfNeeded, alignY: centerIfNeeded, includeSelf: true}
	if !html.IsRootEditableElement(element) && !html.IsTextControl(element) {
		if ctx.isLayoutEmbeddedContent(element) {
			return
		}
		// A box partly in view stays where it is sideways.
		params.alignX.rectPartial = noScroll
		scrollRectToVisible(boxes, target.box, target.rect, params)
		return
	}
	if element.TagName == "input" && scrollRectToVisible(boxes, target.box, target.rect, params) {
		if boxes, target, ok = ctx.updatedScrollTarget(element); !ok {
			return
		}
	}
	// FrameSelection::RevealSelection with its default alignment
	// (core/editing/frame_selection.cc:1441-1478, frame_selection.h:317-319).
	if box, rect, ok := ctx.selectionRectToScroll(boxes, target, element); ok {
		scrollRectToVisible(boxes, box, rect, params)
	}
}

// isLayoutEmbeddedContent reports whether the layout object of element, which
// has been laid out, is a LayoutEmbeddedContent: a frame's or a plug-in's, and
// not the image or the fallback content of an <object> or <embed>
// (HTMLPlugInElement::CreateLayoutObject, core/html/html_plugin_element.cc:
// 351-367).
func (ctx *domContext) isLayoutEmbeddedContent(element *html.Node) bool {
	switch {
	case element.IsImageType():
		return false
	case element.HasHTMLTagName("object"):
		return !element.HasFallbackContent() || layout.CurrentContentDocument(element, ctx.doc.BaseDir) != nil
	}
	return element.HasHTMLTagName("iframe") || element.HasHTMLTagName("embed")
}

// selectionRectToScroll is the rect to reveal of the selection in element, editable
// content or a text control whose scroll target is target, and the box to
// scroll from; false when nothing shows of it. A caret is the one at the
// selection's place or, when the selection is outside element, at element's.
// Mirrors FrameSelection::ComputeRectToScroll and RevealSelection
// (core/editing/frame_selection.cc:1426-1478).
//
// The caret pkg/render paints has a simpler stand-in, canonicalCaretPosition.
func (ctx *domContext) selectionRectToScroll(boxes map[*html.Node]*layout.Box, target scrollTarget, element *html.Node) (*layout.Box, geometry.RectF, bool) {
	if element.TagName == "input" {
		l := &caretLocator{view: boxes[documentElement(element.NodeDocument())].LayoutNode.LayoutView()}
		return target.box, enclosingRect(l.innerEditorCaretRect(target.box)), true
	}
	l := newCaretLocator(boxes, element)
	start, end := l.visibleSelection(ctx.doc.Selection)
	if start.isNull() || l.rootEditableElementOf(start) != element {
		// Stands in for the selection that Element::UpdateSelectionOnFocus sets
		// (core/dom/element.cc:9020-9034); louis14's focus() leaves it as it is.
		start = l.canonicalPosition(l.editingPositionOf(element, 0))
		end = start
	}
	if start.isNull() {
		return nil, geometry.RectF{}, false
	}
	var rect geometry.RectF
	if l.isEquivalent(start, end) {
		rect = enclosingRect(l.localCaretRectOfPosition(start)) // AbsoluteCaretBounds
	} else {
		rect = l.absoluteSelectionBounds(ctx.doc.Selection, ctx.isLayoutEmbeddedContent)
	}
	return enclosingBox(boxes, start.anchor), rect, !rect.IsEmpty()
}

// enclosingRect is the smallest rect at whole pixels around rect.
func enclosingRect(rect geometry.RectF) geometry.RectF {
	r := geometry.ToEnclosingRect(rect)
	return geometry.NewRectF(float64(r.Min.X), float64(r.Min.Y), float64(r.Dx()), float64(r.Dy()))
}

// visibleSelection returns the canonical positions at the ends of selection,
// null when nothing shows of it or it is in another tree, and the same one for
// a caret. Mirrors
// ComputeVisibleSelection (core/editing/visible_selection.cc:67) and
// SelectionAdjuster::AdjustSelectionType (core/editing/selection_adjuster.cc:
// 849), but for not taking a selection that goes out of editable content back
// into it: absoluteSelectionBounds has the document's selection in any case.
func (l *caretLocator) visibleSelection(selection *html.Range) (start, end position) {
	if selection == nil || selection.TextControl != l.control {
		return position{}, position{}
	}
	start = l.canonicalPosition(l.boundaryPosition(selection.StartContainer, selection.StartOffset))
	if (&rangeAccessor{r: selection}).collapsed() {
		return start, start
	}
	end = l.canonicalPosition(l.boundaryPosition(selection.EndContainer, selection.EndOffset))
	if start.isNull() {
		start = end
	}
	if end.isNull() {
		end = start
	}
	if start.isNull() {
		return start, start
	}
	backwardEnd := l.mostBackwardCaretPosition(end, false)
	if l.isEquivalent(l.mostBackwardCaretPosition(start, false), backwardEnd) {
		return start, start
	}
	// The smallest range with the same content, but for an end that goes into
	// or out of editable content.
	forwardStart := l.mostForwardCaretPosition(start, false)
	if l.isEditable(backwardEnd.anchor) && l.canonicalPosition(forwardStart).isNull() {
		forwardStart = start
	}
	if l.isEditable(forwardStart.anchor) && l.canonicalPosition(backwardEnd).isNull() {
		backwardEnd = end
	}
	return forwardStart, backwardEnd
}

// boundaryPosition is the position at an end of a html.Range.
func (l *caretLocator) boundaryPosition(container *html.Node, offset int) position {
	if container.Type == html.TextNode {
		offset = html.UTF16OffsetToByteOffset(container.Text, offset)
	}
	return l.editingPositionOf(container, offset)
}

// caretLocator finds where the caret and the selection of an element that
// has taken focus show, by Blink's steps: a DOM position is made canonical
// (canonicalPosition), adjusted to one in a line (inlineAdjustedPosition),
// looked up among the line's items (inlineCaretPositionOf) and turned into a
// rect there (localCaretRectOfPosition), or else into one from the box
// (layoutObjectCaretRect).
//
// It walks the DOM tree, not the flat one, and knows neither user-select nor
// grapheme clusters: a character is a code point.
type caretLocator struct {
	boxes map[*html.Node]*layout.Box
	view  *layout.LayoutView
	root  *html.Node // the document element
	// control is the focused <textarea>, or nil. louis14 has no inner editor
	// element: the control and its children stand for that and its tree. A
	// text control that is not focused is seen from outside.
	control *html.Node
	// placeholder is the <br> after control's last line break, which makes
	// the empty line there, or nil
	// (TextControlElement::CreatePlaceholderBreakElement,
	// core/html/forms/text_control_element.cc:1045).
	placeholder     *html.Node
	controlChildren []*html.Node // and placeholder
	// firstLetterTexts has the text node that a text of the layout tree is a
	// part of, for the parts that a ::first-letter splits one into.
	firstLetterTexts map[*html.Node]*html.Node

	objects     map[*html.Node]*layout.LayoutInputNode
	fragments   map[*layout.LayoutInputNode][]*layout.Box
	texts       map[*html.Node][]*layout.Box // of a text node
	inlineBoxes map[*html.Node][]*layout.Box // an inline's own: one with edges has them

	inlineNodes map[*html.Node]inlineNode
	contexts    map[*layout.LayoutInputNode][]*inlineContext // of a block container
	indexes     map[*html.Node]int
	rendered    map[*html.Node]bool
}

// newCaretLocator returns a caretLocator for element in the layout that made
// boxes.
func newCaretLocator(boxes map[*html.Node]*layout.Box, element *html.Node) *caretLocator {
	l := &caretLocator{
		boxes:       boxes,
		root:        documentElement(element.NodeDocument()),
		objects:     map[*html.Node]*layout.LayoutInputNode{},
		fragments:   map[*layout.LayoutInputNode][]*layout.Box{},
		texts:       map[*html.Node][]*layout.Box{},
		inlineBoxes: map[*html.Node][]*layout.Box{},
		inlineNodes: map[*html.Node]inlineNode{},
		contexts:    map[*layout.LayoutInputNode][]*inlineContext{},
		indexes:     map[*html.Node]int{},
		rendered:    map[*html.Node]bool{},

		firstLetterTexts: map[*html.Node]*html.Node{},
	}
	rootBox := boxes[l.root]
	l.view = rootBox.LayoutNode.LayoutView()
	forEachBox([]*layout.Box{rootBox}, func(box *layout.Box) {
		switch {
		case box.Text != "":
			if node := textNodeOf(box); node != nil {
				l.texts[node] = append(l.texts[node], box)
			}
		case box.LayoutNode != nil:
			l.fragments[box.LayoutNode] = append(l.fragments[box.LayoutNode], box)
		case box.Node != nil && layout.IsLayoutInline(box.Style, box.Node):
			l.inlineBoxes[box.Node] = append(l.inlineBoxes[box.Node], box)
		}
	})
	l.objects[l.root] = rootBox.LayoutNode
	l.addObjects(rootBox.LayoutNode, nil)

	if element.HasHTMLTagName("textarea") {
		l.control = element
		l.controlChildren = element.Children
		if n := len(element.Children); n > 0 && preservesBreaks(l.objects[element].Style()) &&
			strings.HasSuffix(element.Children[n-1].Text, "\n") {
			l.placeholder = &html.Node{Type: html.ElementNode, TagName: "br", Parent: element}
			l.objects[l.placeholder] = l.objects[element]
			l.controlChildren = append(slices.Clone(element.Children), l.placeholder)
		}
	}
	return l
}

// addObjects adds the layout objects in parent to l.objects. previous is the
// one in flow before them; the one before what follows parent's is returned.
func (l *caretLocator) addObjects(parent, previous *layout.LayoutInputNode) *layout.LayoutInputNode {
	for i, object := range parent.Children() {
		if object.IsAnonymous() {
			previous = l.addObjects(object, previous)
			continue
		}
		node := object.DOMNode
		if isFirstLetter(node) {
			l.addFirstLetter(parent.Children(), i)
		}
		if node != nil && node.Type == html.TextNode && !textLayoutObjectIsNeeded(object, previous) {
			continue
		}
		if node != nil && l.objects[node] == nil {
			l.objects[node] = object
		}
		l.addObjects(object, nil)
		if !object.IsFloatingOrOutOfFlowPositioned() {
			previous = object
		}
	}
	return previous
}

// addFirstLetter adds the text node that the ::first-letter with an index in
// siblings is of. Layout splits it into up to three text nodes that are not in
// the document: the white space before the letter, the letter, and the rest
// (wrapFirstLetterInChildren). Blink has text fragments with their place in the
// node there (LayoutTextFragment, core/layout/layout_text_fragment.h:40).
func (l *caretLocator) addFirstLetter(siblings []*layout.LayoutInputNode, i int) {
	parent := siblings[i].DOMNode.Parent
	parts := slices.Clone(siblings[i].Children())
	isPart := func(object *layout.LayoutInputNode) bool {
		return object.IsText() && object.DOMNode != nil && object.DOMNode.Parent == parent && !slices.Contains(parent.Children, object.DOMNode)
	}
	if i > 0 && isPart(siblings[i-1]) {
		parts = slices.Insert(parts, 0, siblings[i-1])
	}
	if i+1 < len(siblings) && isPart(siblings[i+1]) {
		parts = append(parts, siblings[i+1])
	}
	var text, rawText string
	for _, part := range parts {
		text += part.DOMNode.Text
		rawText += part.DOMNode.RawText
	}
	whole := slices.IndexFunc(parent.Children, func(n *html.Node) bool {
		return n.Type == html.TextNode && (n.Text == text || rawText != "" && n.RawText == rawText)
	})
	if whole < 0 {
		return
	}
	node := parent.Children[whole]
	for _, part := range parts {
		l.firstLetterTexts[part.DOMNode] = node
		l.objects[node] = part
		l.texts[node] = append(l.texts[node], l.texts[part.DOMNode]...)
	}
}

// isFirstLetter reports whether n, which may be nil, is a ::first-letter.
func isFirstLetter(n *html.Node) bool { return n != nil && n.TagName == "::first-letter" }

// textLayoutObjectIsNeeded reports whether Blink makes a layout object for the
// text that object is for, after previous; louis14 also makes one for white
// space that does not show. Mirrors Text::TextLayoutObjectIsNeeded and
// CanHaveWhitespaceChildren (core/dom/text.cc:319, :294).
func textLayoutObjectIsNeeded(object, previous *layout.LayoutInputNode) bool {
	style := object.Style()
	if strings.Trim(object.DOMNode.Text, html.HTMLSpaces) != "" {
		return true
	}
	isAfterText := previous != nil && previous.IsText()
	isAfterSpace := isAfterText && strings.TrimRight(previous.DOMNode.Text, html.HTMLSpaces) != previous.DOMNode.Text
	parent := object.Parent()
	for parent.IsAnonymous() {
		parent = parent.Parent()
	}
	keepsBreaks := preservesBreaks(style)
	if isTableBox(parent) || isFlexOrGrid(parent) {
		return isAfterText && (keepsBreaks || !isAfterSpace)
	}
	switch {
	case keepsBreaks:
		return true
	case previous == nil:
		return isInlineObject(parent)
	case isAfterText:
		return !isAfterSpace
	}
	return !isBreak(previous.DOMNode) && (isInlineObject(previous) || isAtomicInlineObject(previous))
}

// parent is n's parent in the tree of positions.
func (l *caretLocator) parent(n *html.Node) *html.Node {
	if n == l.control {
		return nil
	}
	return n.Parent
}

func (l *caretLocator) children(n *html.Node) []*html.Node {
	if n == l.control {
		return l.controlChildren
	}
	return n.Children
}

func (l *caretLocator) childAt(n *html.Node, index int) *html.Node {
	if children := l.children(n); index < len(children) {
		return children[index]
	}
	return nil
}

// index is n's place among its parent's children.
func (l *caretLocator) index(n *html.Node) int {
	if _, ok := l.indexes[n]; !ok {
		for i, child := range l.children(l.parent(n)) {
			l.indexes[child] = i
		}
	}
	return l.indexes[n]
}

// contains reports whether n is ancestor or in it.
func (l *caretLocator) contains(ancestor, n *html.Node) bool {
	for ; n != nil; n = l.parent(n) {
		if n == ancestor {
			return true
		}
	}
	return false
}

func (l *caretLocator) isEditable(n *html.Node) bool {
	return l.rootEditableElement(n) != nil
}

// rootEditableElement mirrors RootEditableElement
// (core/editing/editing_utilities.cc:307).
func (l *caretLocator) rootEditableElement(n *html.Node) *html.Node {
	if l.control == nil || !l.contains(l.control, n) {
		return html.RootEditableElementOf(n)
	}
	_, disabled := l.control.GetAttribute("disabled")
	_, readOnly := l.control.GetAttribute("readonly")
	if disabled || readOnly {
		return nil
	}
	return l.control
}

func isBreak(n *html.Node) bool { return n.HasHTMLTagName("br") }

// isPseudoElement reports whether n, which may be nil, is a pseudo-element: the
// layout tree's are elements with its name.
func isPseudoElement(n *html.Node) bool {
	return n != nil && (n.IsPseudoElement() || strings.HasPrefix(n.TagName, "::"))
}

// isText reports whether n's layout object is a LayoutText, which a LayoutBR
// is too.
func isText(n *html.Node) bool { return n.Type == html.TextNode || isBreak(n) }

// isVisible reports whether n has a layout object with visibility: visible.
func (l *caretLocator) isVisible(n *html.Node) bool {
	object := l.objects[n]
	return object != nil && object.Style().GetVisibility() == "visible"
}

// isUserSelectContain reports whether a position cannot be inside n. Mirrors
// IsUserSelectContain (core/editing/editing_utilities.cc:218).
func (l *caretLocator) isUserSelectContain(n *html.Node) bool {
	return n != l.control && (html.IsTextControl(n) || n.HasHTMLTagName("select"))
}

// isDisplayInsideTable reports whether n is a <table> that has a layout object,
// whatever its display is. Mirrors IsDisplayInsideTable
// (core/editing/editing_utilities.cc:1260).
func (l *caretLocator) isDisplayInsideTable(n *html.Node) bool {
	return l.objects[n] != nil && n.HasHTMLTagName("table")
}

// isAtomicInline reports whether n's layout object is an atomic inline: one
// of its boxes is in a line.
func (l *caretLocator) isAtomicInline(n *html.Node) bool {
	object := l.objects[n]
	return object != nil && n != l.control && !isText(n) && isAtomicInlineObject(object) && len(l.fragments[object]) > 0
}

// isFloating reports whether object, not a text's, is a float.
func isFloating(object *layout.LayoutInputNode) bool {
	return object.Style().IsFloating() && !object.Style().HasOutOfFlowPosition()
}

// isAtomicInlineObject reports whether object, not a text's, is an atomic
// inline (LayoutObject::IsAtomicInlineLevel).
func isAtomicInlineObject(object *layout.LayoutInputNode) bool {
	return !isInlineObject(object) && !object.IsFloatingOrOutOfFlowPositioned() &&
		(object.Style().IsAtomicInlineDisplay() || object.Style().GetDisplay() == css.DisplayInline)
}

// isTableBox reports whether object is a table, a row or a row group.
func isTableBox(object *layout.LayoutInputNode) bool {
	switch object.Style().GetDisplay() {
	case css.DisplayTableRow, css.DisplayTableRowGroup, css.DisplayTableHeaderGroup, css.DisplayTableFooterGroup:
		return true
	}
	return object.IsTable()
}

// isFlexOrGrid reports whether object is a flex or a grid container.
func isFlexOrGrid(object *layout.LayoutInputNode) bool {
	switch object.Style().GetDisplay() {
	case css.DisplayFlex, css.DisplayInlineFlex, css.DisplayGrid, css.DisplayInlineGrid:
		return true
	}
	return false
}

// isLayoutBlock reports whether n's layout object is a LayoutBlock that is no
// table or part of one: a LayoutBlockFlow, a flex or a grid container.
func (l *caretLocator) isLayoutBlock(n *html.Node) bool {
	object := l.objects[n]
	switch {
	case object == nil || n.Type != html.ElementNode || isText(n) || isInlineObject(object) || isTableBox(object):
		return false
	case object.IsReplaced():
		return html.IsTextControl(n)
	}
	return true
}

// isLayoutBlockFlow reports whether n's layout object is a LayoutBlockFlow.
func (l *caretLocator) isLayoutBlockFlow(n *html.Node) bool {
	return l.isLayoutBlock(n) && (n == l.control || !isFlexOrGrid(l.objects[n]))
}

// blockSize is the size of n's box across its lines, 0 without a box.
func (l *caretLocator) blockSize(n *html.Node) (size float64) {
	object := l.objects[n]
	for _, box := range l.fragments[object] {
		if css.IsVerticalWritingMode(object.Style()) {
			size += box.Width
		} else {
			size += box.Height
		}
	}
	return size
}

// canContainRangeEndPoint mirrors Node::CanContainRangeEndPoint
// (core/dom/node.h:594) and its overrides. The focused control stands for its
// inner editor.
func (l *caretLocator) canContainRangeEndPoint(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return n.Type == html.TextNode
	}
	if n.NamespaceURI() != html.XHTMLNamespaceURI {
		return true
	}
	switch n.TagName {
	case "br", "img", "input", "iframe", "frame", "embed", "progress", "meter":
		return false
	case "textarea", "select":
		// HTMLFormControlElementWithState's
		// (core/html/forms/html_form_control_element_with_state.h:39).
		return !l.isUserSelectContain(n)
	case "hr":
		return len(n.Children) > 0
	case "object":
		return n.HasFallbackContent()
	}
	return true
}

// ignoresContent mirrors EditingIgnoresContent
// (core/editing/editing_utilities.cc:1905): a position is only before or after
// n.
func (l *caretLocator) ignoresContent(n *html.Node) bool {
	if !l.canContainRangeEndPoint(n) {
		return true
	}
	parent := l.parent(n)
	return len(l.children(n)) == 0 && parent != nil && l.isEditable(parent) && !l.isEditable(n)
}

// canHaveChildrenForEditing mirrors CanHaveChildrenForEditing
// (core/editing/editing_utilities.h:163).
func (l *caretLocator) canHaveChildrenForEditing(n *html.Node) bool {
	return n.Type != html.TextNode && l.canContainRangeEndPoint(n)
}

// lastOffsetForEditing mirrors EditingAlgorithm::LastOffsetForEditing
// (core/editing/editing_strategy.cc:61).
func (l *caretLocator) lastOffsetForEditing(n *html.Node) int {
	switch {
	case n.Type == html.TextNode:
		return len(n.Text)
	case len(l.children(n)) > 0:
		return len(l.children(n))
	case !l.ignoresContent(n):
		return 0
	}
	return 1
}

// positionAnchorType mirrors PositionAnchorType (core/editing/position.h:39).
type positionAnchorType int

const (
	offsetInAnchor positionAnchorType = iota
	beforeAnchor
	afterAnchor
	afterChildren
)

// position is a place in the DOM tree (PositionTemplate, core/editing/
// position.h), null without an anchor. offset, of an offsetInAnchor one,
// counts children, or the bytes of a text.
type position struct {
	anchor     *html.Node
	offset     int
	anchorType positionAnchorType
}

func (p position) isNull() bool { return p.anchor == nil }

// editingPositionOf mirrors PositionTemplate::EditingPositionOf
// (core/editing/position.cc:71).
func (l *caretLocator) editingPositionOf(anchor *html.Node, offset int) position {
	switch {
	case anchor.Type == html.TextNode || !l.ignoresContent(anchor):
		return position{anchor: anchor, offset: offset}
	case offset == 0:
		return position{anchor: anchor, anchorType: beforeAnchor}
	}
	return position{anchor: anchor, anchorType: afterAnchor}
}

// lastPositionInOrAfterNode mirrors PositionTemplate::LastPositionInOrAfterNode
// (core/editing/position.cc:547).
func (l *caretLocator) lastPositionInOrAfterNode(n *html.Node) position {
	switch {
	case n.Type == html.TextNode:
		return position{anchor: n, offset: len(n.Text)}
	case l.ignoresContent(n) && l.parent(n) != nil:
		return position{anchor: n, anchorType: afterAnchor}
	}
	return position{anchor: n, anchorType: afterChildren}
}

// computeEditingOffset mirrors PositionTemplate::ComputeEditingOffset
// (core/editing/position.cc:268).
func (l *caretLocator) computeEditingOffset(p position) int {
	switch p.anchorType {
	case beforeAnchor:
		return 0
	case offsetInAnchor:
		return p.offset
	}
	return l.lastOffsetForEditing(p.anchor)
}

// toOffsetInAnchor mirrors PositionTemplate::ToOffsetInAnchor
// (core/editing/position.cc:258).
func (l *caretLocator) toOffsetInAnchor(p position) position {
	switch parent := l.parent(p.anchor); {
	case p.anchorType == offsetInAnchor:
		return p
	case p.anchorType == afterChildren:
		return position{anchor: p.anchor, offset: len(l.children(p.anchor))}
	case parent == nil:
		return position{}
	case p.anchorType == beforeAnchor:
		return position{anchor: parent, offset: l.index(p.anchor)}
	default:
		return position{anchor: parent, offset: l.index(p.anchor) + 1}
	}
}

// isEquivalent mirrors PositionTemplate::IsEquivalent
// (core/editing/position.cc:421).
func (l *caretLocator) isEquivalent(p, q position) bool {
	if p.isNull() || q.isNull() || p.anchorType == q.anchorType {
		return p == q
	}
	return l.toOffsetInAnchor(p) == l.toOffsetInAnchor(q)
}

// containerNode mirrors PositionTemplate::ComputeContainerNode
// (core/editing/position.cc:177).
func (l *caretLocator) containerNode(p position) *html.Node {
	if p.anchorType == beforeAnchor || p.anchorType == afterAnchor {
		return l.parent(p.anchor)
	}
	return p.anchor
}

// atFirstEditingPosition mirrors PositionTemplate::AtFirstEditingPositionForNode
// (core/editing/position.cc:431).
func (l *caretLocator) atFirstEditingPosition(p position) bool {
	switch p.anchorType {
	case offsetInAnchor:
		return p.offset == 0
	case beforeAnchor:
		return true
	}
	return l.lastOffsetForEditing(p.anchor) == 0
}

// atLastEditingPosition mirrors PositionTemplate::AtLastEditingPositionForNode
// (core/editing/position.cc:451).
func (l *caretLocator) atLastEditingPosition(p position) bool {
	return p.anchorType == afterAnchor || p.anchorType == afterChildren ||
		p.offset >= l.lastOffsetForEditing(p.anchor)
}

// positionIterator steps through every position in tree order. Mirrors
// SlowPositionIteratorAlgorithm (core/editing/position_iterator.cc:155,232).
type positionIterator struct {
	l      *caretLocator
	anchor *html.Node
	// nodeAfter is the child of anchor the position is before, or nil when
	// it is at anchor's end or, in one that is not traversed, at offset.
	nodeAfter *html.Node
	offset    int
}

func (l *caretLocator) iteratorAt(p position) *positionIterator {
	it := &positionIterator{l: l, anchor: p.anchor, offset: l.computeEditingOffset(p)}
	if l.shouldTraverseChildren(p.anchor) {
		it.nodeAfter = l.childAt(p.anchor, it.offset)
		it.offset = 0
	}
	return it
}

func (l *caretLocator) shouldTraverseChildren(n *html.Node) bool {
	return len(l.children(n)) > 0 && !l.isUserSelectContain(n)
}

// selectableParentOf mirrors SelectableParentOf
// (core/editing/position_iterator.cc:53).
func (l *caretLocator) selectableParentOf(n *html.Node) *html.Node {
	if parent := l.parent(n); parent != nil && !l.isUserSelectContain(parent) {
		return parent
	}
	return nil
}

// lastOffset is the offset of the end of n, which is not traversed.
func (l *caretLocator) lastOffset(n *html.Node) int {
	if l.isUserSelectContain(n) {
		return 1
	}
	return l.lastOffsetForEditing(n)
}

// increment mirrors PositionIteratorAlgorithm::Increment
// (core/editing/position_iterator.cc:155).
func (it *positionIterator) increment() {
	l := it.l
	switch {
	case it.anchor == nil:
		return
	case it.nodeAfter != nil:
		it.anchor, it.nodeAfter, it.offset = it.nodeAfter, nil, 0
		if l.shouldTraverseChildren(it.anchor) {
			it.nodeAfter = l.childAt(it.anchor, 0)
		}
		return
	case l.objects[it.anchor] != nil && !l.shouldTraverseChildren(it.anchor) && it.offset < l.lastOffset(it.anchor):
		size := 1
		if it.anchor.Type == html.TextNode {
			_, size = utf8.DecodeRuneInString(it.anchor.Text[it.offset:])
		}
		it.offset += size
		return
	}
	child := it.anchor
	it.anchor, it.nodeAfter = l.selectableParentOf(child), nil
	if it.anchor != nil {
		it.offset = l.index(child) + 1
		it.nodeAfter = l.childAt(it.anchor, it.offset)
	}
}

// decrement mirrors PositionIteratorAlgorithm::Decrement
// (core/editing/position_iterator.cc:232).
func (it *positionIterator) decrement() {
	l := it.l
	if it.anchor == nil {
		return
	}
	enter := func(child *html.Node) { // at its end
		it.anchor, it.nodeAfter, it.offset = child, nil, 0
		if !l.shouldTraverseChildren(child) {
			it.offset = l.lastOffset(child)
		}
	}
	leave := func() { // to before the anchor
		it.nodeAfter, it.offset = it.anchor, 0
		it.anchor = l.selectableParentOf(it.anchor)
	}
	switch {
	case it.nodeAfter != nil:
		if i := l.index(it.nodeAfter); i > 0 {
			enter(l.childAt(it.anchor, i-1))
		} else {
			leave()
		}
	case l.shouldTraverseChildren(it.anchor):
		children := l.children(it.anchor)
		enter(children[len(children)-1])
	case it.offset > 0 && l.objects[it.anchor] != nil:
		size := 1
		if it.anchor.Type == html.TextNode {
			_, size = utf8.DecodeLastRuneInString(it.anchor.Text[:it.offset])
		}
		it.offset -= size
	default:
		leave()
	}
}

// position mirrors PositionIteratorAlgorithm::ComputePosition
// (core/editing/position_iterator.cc:115).
func (it *positionIterator) position() position {
	switch {
	case it.anchor == nil:
		return position{}
	case it.nodeAfter != nil:
		return position{anchor: it.anchor, offset: it.l.index(it.nodeAfter)}
	case it.l.shouldTraverseChildren(it.anchor):
		return it.l.lastPositionInOrAfterNode(it.anchor)
	case it.anchor.Type == html.TextNode:
		return position{anchor: it.anchor, offset: it.offset}
	case it.offset > 0:
		return position{anchor: it.anchor, anchorType: afterAnchor}
	}
	return position{anchor: it.anchor, anchorType: beforeAnchor}
}

// deprecatedPosition mirrors
// PositionIteratorAlgorithm::DeprecatedComputePosition
// (core/editing/position_iterator.cc:89).
func (it *positionIterator) deprecatedPosition() position {
	switch {
	case it.anchor == nil:
		return position{}
	case it.nodeAfter != nil && it.l.ignoresContent(it.anchor):
		return position{anchor: it.anchor, anchorType: beforeAnchor}
	case it.nodeAfter != nil:
		return position{anchor: it.anchor, offset: it.l.index(it.nodeAfter)}
	case len(it.l.children(it.anchor)) > 0:
		return it.l.lastPositionInOrAfterNode(it.anchor)
	}
	return it.l.editingPositionOf(it.anchor, it.offset)
}

// The four below mirror PositionIteratorAlgorithm::AtStart, AtEnd,
// AtStartOfNode and AtEndOfNode (core/editing/position_iterator.cc:343-392).

func (it *positionIterator) atStart() bool {
	return it.anchor == nil || it.l.parent(it.anchor) == nil && it.atStartOfNode()
}

func (it *positionIterator) atEnd() bool {
	return it.anchor == nil || it.l.parent(it.anchor) == nil && it.atEndOfNode()
}

func (it *positionIterator) atStartOfNode() bool {
	switch {
	case it.anchor == nil:
		return true
	case it.nodeAfter == nil:
		return !it.l.shouldTraverseChildren(it.anchor) && it.offset == 0
	}
	return it.l.index(it.nodeAfter) == 0
}

func (it *positionIterator) atEndOfNode() bool {
	return it.anchor == nil || it.nodeAfter == nil &&
		(len(it.l.children(it.anchor)) > 0 || it.offset >= it.l.lastOffsetForEditing(it.anchor))
}

// hasRenderedDescendants reports whether the box of n has anything in it to
// put a caret beside. Mirrors HasRenderedNonAnonymousDescendantsWithHeight
// (core/editing/visible_units.cc:439).
func (l *caretLocator) hasRenderedDescendants(n *html.Node) bool {
	rendered, known := l.rendered[n]
	if known {
		return rendered
	}
	defer func() { l.rendered[n] = rendered }()
	if l.isUserSelectContain(n) {
		rendered = true // its inner editor, or its button
		return rendered
	}
	if l.hasLineIfEmpty(n) {
		return false
	}
	var visit func(object *layout.LayoutInputNode) bool
	visit = func(object *layout.LayoutInputNode) bool {
		node := object.DOMNode
		if isPseudoElement(node) {
			return false
		}
		if whole := l.firstLetterTexts[node]; whole != nil && l.objects[whole] == object {
			node = whole // object is what follows the letter
		}
		if node != nil && !object.IsAnonymous() {
			switch {
			case isText(node):
				if l.hasNonCollapsedText(node) {
					return true
				}
			case isInlineObject(object):
				if len(object.Children()) == 0 && len(l.inlineBoxes[node]) > 0 {
					return true
				}
			case l.blockSize(node) > 0:
				return true
			}
		}
		return slices.ContainsFunc(object.Children(), visit)
	}
	rendered = slices.ContainsFunc(l.objects[n].Children(), visit) || n == l.control && l.placeholder != nil
	return rendered
}

// hasLineIfEmpty reports whether n is an editable block without content, which
// has a line all the same: a height, that louis14's layout does not give it.
// Mirrors LayoutBlock::HasLineIfEmpty (core/layout/layout_block.cc:361), and
// what HasRenderedNonAnonymousDescendantsWithHeight takes for empty.
func (l *caretLocator) hasLineIfEmpty(n *html.Node) bool {
	if l.rootEditableElement(n) != n || !l.isLayoutBlockFlow(n) {
		return false
	}
	contexts := l.contextsOf(l.objects[n])
	if len(contexts) == 0 {
		return len(l.objects[n].Children()) == 0
	}
	return len(contexts) == 1 && contexts[0].isWholeBlock && len(contexts[0].content) == 0 && !contexts[0].hasFloatsOrOutOfFlow
}

// endsAreVisuallyDistinct reports whether the places before and after n look
// different from those at its start and end. Mirrors
// EndsOfNodeAreVisuallyDistinctPositions (core/editing/visible_units.cc:561).
func (l *caretLocator) endsAreVisuallyDistinct(n *html.Node) bool {
	object := l.objects[n]
	switch {
	case object == nil || isText(n) || isInlineObject(object):
		return false
	case !l.isAtomicInline(n):
		return true
	case n.HasHTMLTagName("table") || !l.canHaveChildrenForEditing(n):
		return false
	}
	box := l.fragments[object][0]
	return box.Width > 0 && box.Height > 0 && !l.hasRenderedDescendants(n)
}

// enclosingVisualBoundary mirrors EnclosingVisualBoundary
// (core/editing/visible_units.cc:588).
func (l *caretLocator) enclosingVisualBoundary(n *html.Node) *html.Node {
	for n != nil && !l.endsAreVisuallyDistinct(n) {
		n = l.parent(n)
	}
	return n
}

// isStreamer mirrors IsStreamer (core/editing/visible_units.cc:598).
func (it *positionIterator) isStreamer() bool {
	return it.anchor == nil || len(it.l.children(it.anchor)) == 0 || it.l.ignoresContent(it.anchor) || it.atStartOfNode()
}

// skipsForCaret reports whether a caret cannot be at n, whatever is in it: it
// is not laid out, not visible, or an SVG element.
func (l *caretLocator) skipsForCaret(n *html.Node) bool {
	return n.IsSVGElement() && !n.HasSVGTagName("text") && !n.HasSVGTagName("foreignObject") || !l.isVisible(n)
}

// mostBackwardCaretPosition is the first of the positions that look the same
// as p. canCross is whether it may leave p's editable, or not editable,
// content. Mirrors MostBackwardCaretPosition
// (core/editing/visible_units.cc:693).
func (l *caretLocator) mostBackwardCaretPosition(p position, canCross bool) position {
	if p.isNull() {
		return p
	}
	startNode := p.anchor
	boundary := l.enclosingVisualBoundary(startNode)
	if p.anchorType == afterAnchor { // AdjustPositionForBackwardIteration, :662
		if l.isUserSelectContain(startNode) {
			p = l.toOffsetInAnchor(p)
		} else {
			p = l.editingPositionOf(startNode, l.caretMaxOffset(startNode))
		}
	}
	current := l.iteratorAt(p)
	lastVisible := *current
	lastNode, startEditable := startNode, l.isEditable(startNode)
	var writingMode *layout.WritingMode
	for ; !current.atStart(); current.decrement() {
		node := current.anchor
		boundaryCrossed := false
		if node != lastNode {
			if l.isEditable(node) != startEditable {
				if !canCross {
					break
				}
				boundaryCrossed = true
			}
			lastNode = node
		}
		if l.endsAreVisuallyDistinct(node) && node != boundary {
			return lastVisible.deprecatedPosition()
		}
		if l.skipsForCaret(node) {
			continue
		}
		object := l.objects[node]
		if mode := writingModeOf(object.Style()); writingMode == nil {
			writingMode = &mode
		} else if *writingMode != mode {
			return lastVisible.position()
		}
		if boundaryCrossed {
			lastVisible = *current
			break
		}
		if current.isStreamer() {
			lastVisible = *current
		}
		if l.endsAreVisuallyDistinct(node) && current.atStartOfNode() {
			return lastVisible.deprecatedPosition()
		}
		if l.ignoresContent(node) || l.isDisplayInsideTable(node) {
			if current.atEndOfNode() {
				return position{anchor: node, anchorType: afterAnchor}
			}
			continue
		}
		if node.Type != html.TextNode || !l.hasNonCollapsedText(node) {
			continue
		}
		if node != startNode {
			return position{anchor: node, offset: l.caretMaxOffset(node)}
		}
		if l.isAfterNonCollapsedCharacter(node, current.offset) {
			return current.position()
		}
	}
	return lastVisible.deprecatedPosition()
}

// mostForwardCaretPosition is the last of the positions that look the same as
// p (mostBackwardCaretPosition). Mirrors MostForwardCaretPosition
// (core/editing/visible_units.cc:880).
func (l *caretLocator) mostForwardCaretPosition(p position, canCross bool) position {
	if p.isNull() {
		return p
	}
	startNode := p.anchor
	boundary := l.enclosingVisualBoundary(startNode)
	if p.anchorType == afterAnchor {
		p = l.editingPositionOf(startNode, l.caretMaxOffset(startNode))
	}
	current := l.iteratorAt(p)
	lastVisible := *current
	lastNode, startEditable := startNode, l.isEditable(startNode)
	var writingMode *layout.WritingMode
	for ; !current.atEnd(); current.increment() {
		node := current.anchor
		boundaryCrossed := false
		if node != lastNode {
			if l.isEditable(node) != startEditable {
				if !canCross {
					break
				}
				boundaryCrossed = true
			}
			lastNode = node
		}
		if isBodyElement(node) && current.atEndOfNode() {
			break // not to the node after the body
		}
		if l.endsAreVisuallyDistinct(node) && node != boundary || boundary != nil && l.parent(boundary) == node {
			return lastVisible.deprecatedPosition()
		}
		if l.skipsForCaret(node) {
			continue
		}
		object := l.objects[node]
		if mode := writingModeOf(object.Style()); writingMode == nil {
			writingMode = &mode
		} else if *writingMode != mode {
			return lastVisible.position()
		}
		if boundaryCrossed {
			return current.deprecatedPosition()
		}
		if current.isStreamer() {
			lastVisible = *current
		}
		if l.ignoresContent(node) || l.isDisplayInsideTable(node) {
			if current.atStartOfNode() {
				return l.editingPositionOf(node, 0)
			}
			continue
		}
		if node.Type != html.TextNode || !l.hasNonCollapsedText(node) {
			continue
		}
		if node != startNode {
			return position{anchor: node, offset: l.caretMinOffset(node)}
		}
		if l.isBeforeNonCollapsedCharacter(node, current.offset) {
			return current.position()
		}
	}
	return lastVisible.deprecatedPosition()
}

// atEditingBoundary mirrors AtEditingBoundary
// (core/editing/visible_units.cc:1052).
func (l *caretLocator) atEditingBoundary(p position) bool {
	next := l.mostForwardCaretPosition(p, true)
	if l.atFirstEditingPosition(p) && !next.isNull() && !l.isEditable(next.anchor) {
		return true
	}
	prev := l.mostBackwardCaretPosition(p, true)
	if l.atLastEditingPosition(p) && !prev.isNull() && !l.isEditable(prev.anchor) {
		return true
	}
	return !next.isNull() && !l.isEditable(next.anchor) && !prev.isNull() && !l.isEditable(prev.anchor)
}

// isCandidate reports whether a caret can be at p. Mirrors
// IsVisuallyEquivalentCandidate (core/editing/visible_units.cc:1071).
func (l *caretLocator) isCandidate(p position) bool {
	node := p.anchor
	switch {
	case node == nil || !l.isVisible(node):
		return false
	case isBreak(node):
		return p.anchorType != afterAnchor && l.computeEditingOffset(p) == 0 && l.objects[l.parent(node)] != nil
	case node.Type == html.TextNode:
		return l.containsCaretOffset(node, p.offset)
	case node.IsSVGElement():
		return false
	case l.isDisplayInsideTable(node) || l.ignoresContent(node):
		return (l.atFirstEditingPosition(p) || l.atLastEditingPosition(p)) && l.objects[l.parent(node)] != nil
	case node == l.root || node.Type != html.ElementNode:
		return false
	case !l.isLayoutBlock(node):
		return l.isEditable(node) && l.atEditingBoundary(p)
	case l.blockSize(node) == 0 && !isBodyElement(node) && !l.hasLineIfEmpty(node):
		return false
	case !l.hasRenderedDescendants(node):
		return l.atFirstEditingPosition(p)
	}
	return l.isEditable(node) && l.atEditingBoundary(p)
}

// nextCandidate mirrors NextCandidateAlgorithm
// (core/editing/editing_utilities.cc:398).
func (l *caretLocator) nextCandidate(p position) position {
	it := l.iteratorAt(p)
	for it.increment(); !it.atEnd(); it.increment() {
		if candidate := it.position(); l.isCandidate(candidate) {
			return candidate
		}
	}
	return position{}
}

// previousCandidate mirrors PreviousCandidateAlgorithm
// (core/editing/editing_utilities.cc:491).
func (l *caretLocator) previousCandidate(p position) position {
	it := l.iteratorAt(p)
	for it.decrement(); !it.atStart(); it.decrement() {
		if candidate := it.position(); l.isCandidate(candidate) {
			return candidate
		}
	}
	return position{}
}

// canonicalizeCandidate mirrors CanonicalizeCandidate
// (core/editing/visible_units.cc:100).
func (l *caretLocator) canonicalizeCandidate(candidate position) position {
	if upstream := l.mostBackwardCaretPosition(candidate, false); l.isCandidate(upstream) {
		return upstream
	}
	return candidate
}

// enclosingBlockFlowElement mirrors EnclosingBlockFlowElement
// (core/editing/editing_utilities.cc:959).
func (l *caretLocator) enclosingBlockFlowElement(n *html.Node) *html.Node {
	for n != nil && !l.isLayoutBlockFlow(n) && !isBodyElement(n) {
		n = l.parent(n)
	}
	return n
}

// inSameBlock mirrors InSameBlock (core/editing/visible_units.cc:112).
func (l *caretLocator) inSameBlock(original, other *html.Node) bool {
	if original == nil {
		return false
	}
	if l.contains(original, other) && original != other {
		return true
	}
	block := l.enclosingBlockFlowElement(original)
	if l.isEditable(original) && l.isEditable(other) {
		return l.contains(block, other)
	}
	return block == l.enclosingBlockFlowElement(other)
}

// canonicalPosition is where a caret at p is: the first of the positions that
// look the same, or else the nearest one a caret can be at; null without any.
// Mirrors CanonicalPosition (core/editing/visible_units.cc:138).
func (l *caretLocator) canonicalPosition(p position) position {
	if p.isNull() {
		return p
	}
	if candidate := l.mostBackwardCaretPosition(p, false); l.isCandidate(candidate) {
		return candidate
	}
	if candidate := l.mostForwardCaretPosition(p, false); l.isCandidate(candidate) {
		return candidate
	}
	next := l.canonicalizeCandidate(l.nextCandidate(p))
	prev := l.canonicalizeCandidate(l.previousCandidate(p))

	node := l.containerNode(p)
	editingRoot := l.rootEditableElementOf(p)
	onlyBodyIsEditable := node != nil && node == l.root && !l.isEditable(node) && slices.ContainsFunc(node.Children, func(child *html.Node) bool {
		return isBodyElement(child) && l.isEditable(child)
	})
	if onlyBodyIsEditable || editingRoot != nil && editingRoot == l.root || p.anchor == l.root.Parent {
		if next.isNull() {
			return prev
		}
		return next
	}
	inRoot := func(candidate position) bool {
		return !candidate.isNull() && l.rootEditableElementOf(candidate) == editingRoot
	}
	switch inNext, inPrev := inRoot(next), inRoot(prev); {
	case inNext && inPrev:
		// The one in another block only if the other is not in this one.
		if l.inSameBlock(node, l.containerNode(prev)) && !l.inSameBlock(node, l.containerNode(next)) {
			return prev
		}
		return next
	case inNext:
		return next
	case inPrev:
		return prev
	case editingRoot != nil && l.isCandidate(p):
		return p
	}
	return position{}
}

// rootEditableElementOf mirrors RootEditableElementOf for a position
// (core/editing/editing_utilities.cc:372).
func (l *caretLocator) rootEditableElementOf(p position) *html.Node {
	container := l.containerNode(p)
	if container != nil && l.isDisplayInsideTable(container) {
		container = l.parent(container)
	}
	if container == nil {
		return nil
	}
	return l.rootEditableElement(container)
}

// inlineItemKind is the kind of an inlineItem.
type inlineItemKind int

const (
	inlineText inlineItemKind = iota
	inlineBreak
	inlineAtomic
	// inlineBoundary is what no line goes across: a block in the inline
	// content.
	inlineBoundary
)

// inlineItem is what a line has of one node: a leaf of the fragment items
// Blink keeps for its lines (FragmentItem, core/layout/inline/
// fragment_item.h:61). A line break, which has no box in louis14, is one too.
type inlineItem struct {
	node       *html.Node
	kind       inlineItemKind
	start, end int           // in the text content
	text       mappedTextBox // of an inlineText, its offsets in the text content
	box        *layout.Box   // nil for an inlineBreak or an inlineBoundary
	line       *layout.Box
	object     *layout.LayoutInputNode
	generated  bool // in a pseudo-element, which has no position
	// level is its bidi level, and paragraphLevel that of its line.
	level, paragraphLevel int
}

// inlineLine is a line of an inlineContext.
type inlineLine struct {
	leaves []int // the indexes of those in it
	// last is that of the last of them, or -1 if a float or an inline without
	// content is there.
	last int
	// isTruncated is whether text-overflow hides the end of the line, and so the
	// line break there. Mirrors LineTruncator::EllipsizeChild
	// (core/layout/inline/line_truncator.cc:526).
	isTruncated bool
}

func (i inlineItem) isLTR() bool {
	return layout.DirectionFromLevel(i.level) == layout.DirectionLTR
}

func (i inlineItem) isLineLTR() bool {
	return layout.DirectionFromLevel(i.paragraphLevel) == layout.DirectionLTR
}

// inlineContext is the inline content of a block container or of one of the
// anonymous blocks in it, in order. Stands in for InlineItemsData and
// OffsetMapping (core/layout/inline/offset_mapping.h:118).
type inlineContext struct {
	view      *layout.LayoutView
	container *layout.LayoutInputNode
	style     *css.Style // of the container
	// content is the text content: collapsed white space left out, "\n" for a
	// line break, and U+FFFC for a box.
	content []byte
	// leaves has all the items, and items those that are not generated.
	leaves, items []inlineItem
	tags          []inlineTag
	// bidi is content with the text of the generated items and the control
	// characters for the direction of the inlines: what the levels are of.
	// bidiIndexes has the place in it of each byte of content.
	bidi                       []rune
	bidiIndexes                []int
	bidiLevels, paragraphLevel []int // of each character of bidi
	// visual has the indexes of items, those of each line in visual order.
	visual               []int
	hasFloatsOrOutOfFlow bool
	lines                map[*layout.Box]*inlineLine // what lineOf returns, nil before
	// isWholeBlock is whether the container has no blocks in it
	// (LayoutObject::ChildrenInline).
	isWholeBlock bool
}

// inlineTag is the start or the end of an inline in an inlineContext, or a
// float. Stands in for the InlineItems kOpenTag, kCloseTag and kFloating.
type inlineTag struct {
	object *layout.LayoutInputNode
	isOpen bool
	leaf   int // the first of the leaves after it
	bidi   int // where in inlineContext.bidi
}

// inlineNode is a node in an inlineContext. offsets has the place in the text
// content of each byte of a text and of its end; of a box or a line break,
// those of its start and end; of an inline, that of its start; nil for a float
// and an out-of-flow box, which have none.
type inlineNode struct {
	context *inlineContext
	offsets []int
	// first and end are where its leaves are in context.leaves, and openTag and
	// closeTag where an inline's start and end are in context.tags.
	first, end        int
	openTag, closeTag int
}

// isEmptyInline reports whether n is an inline without an item in it.
func (n inlineNode) isEmptyInline() bool {
	return n.openTag < n.closeTag && n.context.tags[n.openTag].leaf == n.context.tags[n.closeTag].leaf
}

// inline returns n in the inline content it is in. Its context is nil when it
// is in none.
func (l *caretLocator) inline(n *html.Node) inlineNode {
	object := l.objects[n]
	if object == nil || n == l.control {
		return inlineNode{}
	}
	container := object.Parent()
	if n == l.placeholder {
		container = object
	}
	for container != nil && (container.IsAnonymous() || isInlineObject(container)) {
		container = container.Parent()
	}
	if container != nil {
		l.contextsOf(container)
	}
	return l.inlineNodes[n]
}

// contextsOf returns the inline contents of container, a block container.
func (l *caretLocator) contextsOf(container *layout.LayoutInputNode) []*inlineContext {
	if contexts, ok := l.contexts[container]; ok {
		return contexts
	}
	builder := inlineContextBuilder{l: l, container: container, inlines: map[*html.Node]bool{}}
	var findLines func(parent *layout.Box)
	findLines = func(parent *layout.Box) {
		for _, child := range parent.Children {
			switch {
			case child.IsLineBox:
				builder.lines = append(builder.lines, child)
			case child.IsColumnBox || child.Node == nil && child.LayoutNode == nil: // an anonymous block
				findLines(child)
			}
		}
	}
	for _, fragment := range l.fragments[container] {
		findLines(fragment)
	}

	hasBlocks := false
	var collectChildren func(parent *layout.LayoutInputNode)
	collectChildren = func(parent *layout.LayoutInputNode) {
		for _, child := range parent.Children() {
			switch node := child.DOMNode; {
			case child.IsAnonymous() && !child.IsBlockInInline(): // a block, or a part of a table
				hasBlocks = true
				builder.finish()
				collectChildren(child)
				builder.finish()
			case node == nil || isText(node) || isInlineObject(child) || child.IsBlockInInline() ||
				child.IsFloatingOrOutOfFlowPositioned() || l.isAtomicInline(node):
				builder.collect(child, false)
			default: // a block
				hasBlocks = true
				builder.finish()
			}
		}
	}
	collectChildren(container)
	if l.placeholder != nil && container == l.objects[l.control] {
		builder.leaves = append(builder.leaves, inlineLeaf{node: l.placeholder, object: container, kind: inlineBreak})
	}
	builder.finish()
	for _, context := range builder.contexts {
		context.isWholeBlock = !hasBlocks
	}
	l.contexts[container] = builder.contexts
	return builder.contexts
}

// inlineLeaf is a node of a block container's inline content, before it is
// known what of it shows.
type inlineLeaf struct {
	node   *html.Node
	object *layout.LayoutInputNode
	kind   inlineItemKind
	// generated is whether it is in a pseudo-element, which has no position.
	generated bool
	// text and offsets are what laidOutText returns for a text node. collapsed
	// says of each byte of text whether it is collapsed.
	text      string
	offsets   []int
	collapsed []bool
}

// inlineContextBuilder makes the inlineContexts of a block container from its
// layout objects and its line boxes, both of which it takes in order.
type inlineContextBuilder struct {
	l         *caretLocator
	container *layout.LayoutInputNode
	lines     []*layout.Box
	leaves    []inlineLeaf
	outOf     []*html.Node        // the floats and out-of-flow boxes among them
	inlines   map[*html.Node]bool // those among them
	tags      []inlineTag         // the inlines' starts and ends, as yet only with the leaf after each
	// bidiContexts are the control characters at the start and the end of the
	// inlines that the leaf reached is in, and of the block
	// (InlineItemsBuilder::bidi_context_).
	bidiContexts []bidiContext
	contexts     []*inlineContext

	line     int  // the line reached
	lineUsed bool // whether something is known to be in it
}

// bidiContext is what InlineBidiControls returns.
type bidiContext struct{ enter, exit []rune }

// collect adds object and what is in it to the leaves.
func (b *inlineContextBuilder) collect(object *layout.LayoutInputNode, generated bool) {
	node := object.DOMNode
	if isFirstLetter(node) && len(object.Children()) > 0 && b.l.firstLetterTexts[object.Children()[0].DOMNode] != nil {
		b.collect(object.Children()[0], generated)
		return
	}
	if whole := b.l.firstLetterTexts[node]; whole != nil {
		if n := len(b.leaves); n > 0 && b.leaves[n-1].node == whole {
			return // its boxes are among those of the part before
		}
		node = whole
	}
	generated = generated || isPseudoElement(node)
	leaf := inlineLeaf{node: node, object: object, generated: generated}
	switch {
	case object.IsMarkerNode() || object.IsText() && !generated && b.l.objects[node] == nil:
		return
	case object.IsBlockInInline():
		leaf.kind = inlineBoundary
	case object.IsText():
		leaf.kind = inlineText
		leaf.text, leaf.offsets = laidOutText(node, leaf.object.Style())
		leaf.collapsed = make([]bool, len(leaf.text))
	case node == nil:
		return
	case isBreak(node):
		leaf.kind = inlineBreak
	case object.IsFloatingOrOutOfFlowPositioned():
		b.outOf = append(b.outOf, node)
		if isFloating(object) {
			b.tags = append(b.tags, inlineTag{object: object, leaf: len(b.leaves)})
		}
		return
	case isInlineObject(object):
		b.inlines[node] = true
		b.tags = append(b.tags, inlineTag{object: object, isOpen: true, leaf: len(b.leaves)})
		for _, child := range object.Children() {
			b.collect(child, generated)
		}
		b.tags = append(b.tags, inlineTag{object: object, leaf: len(b.leaves)})
		return
	default:
		leaf.kind = inlineAtomic
	}
	b.leaves = append(b.leaves, leaf)
}

// finish makes an inlineContext of the leaves collected.
func (b *inlineContextBuilder) finish() {
	if len(b.leaves)+len(b.outOf)+len(b.tags) == 0 {
		return
	}
	b.collapseWhiteSpace()
	context := &inlineContext{view: b.l.view, container: b.container, style: b.container.Style(), hasFloatsOrOutOfFlow: len(b.outOf) > 0}
	b.enter(context, b.container.Style(), true)
	for i, leaf := range b.leaves {
		b.addTags(context, i)
		b.add(context, leaf)
		b.addBidi(context, leaf)
	}
	b.addTags(context, len(b.leaves))
	if b.lineUsed {
		b.endLine()
	}
	context.reorder()
	for _, node := range b.outOf {
		b.l.inlineNodes[node] = inlineNode{context: context}
	}
	b.contexts = append(b.contexts, context)
	b.leaves, b.outOf, b.tags, b.bidiContexts = nil, nil, nil, nil
	clear(b.inlines)
}

// addTags adds the starts and ends of inlines before the leaf with an index to
// context.
func (b *inlineContextBuilder) addTags(context *inlineContext, leaf int) {
	for ; len(b.tags) > 0 && b.tags[0].leaf == leaf; b.tags = b.tags[1:] {
		tag := b.tags[0]
		tag.leaf, tag.bidi = len(context.leaves), len(context.bidi)
		context.tags = append(context.tags, tag)
		if isFloating(tag.object) {
			context.bidi = append(context.bidi, '\uFFFC')
			continue
		}
		if tag.isOpen {
			b.l.inlineNodes[tag.object.DOMNode] = inlineNode{context: context, offsets: []int{len(context.content)}, openTag: len(context.tags) - 1}
			b.enter(context, tag.object.Style(), false)
			continue
		}
		inline := b.l.inlineNodes[tag.object.DOMNode]
		inline.closeTag = len(context.tags) - 1
		b.l.inlineNodes[tag.object.DOMNode] = inline
		last := len(b.bidiContexts) - 1
		context.bidi = append(context.bidi, b.bidiContexts[last].exit...)
		b.bidiContexts = b.bidiContexts[:last]
	}
}

// enter adds the control characters at the start of an inline with style, or
// of the block, to context.
func (b *inlineContextBuilder) enter(context *inlineContext, style *css.Style, isBlock bool) {
	enter, exit := layout.InlineBidiControls(style, isBlock)
	context.bidi = append(context.bidi, enter...)
	b.bidiContexts = append(b.bidiContexts, bidiContext{enter, exit})
}

// addBidi adds the content that add has added to context.bidi: that of leaf.
// At a line break all the inlines end and start again
// (InlineItemsBuilder::AppendForcedBreak,
// core/layout/inline/inline_items_builder.cc:1185).
func (b *inlineContextBuilder) addBidi(context *inlineContext, leaf inlineLeaf) {
	if leaf.generated && leaf.kind == inlineText {
		for len(context.bidiIndexes) < len(context.content) {
			context.bidiIndexes = append(context.bidiIndexes, len(context.bidi))
		}
		context.bidi = append(context.bidi, []rune(leaf.text)...)
		return
	}
	for _, char := range string(context.content[len(context.bidiIndexes):]) {
		if char == '\n' {
			for _, open := range slices.Backward(b.bidiContexts) {
				context.bidi = append(context.bidi, open.exit...)
			}
		}
		for range utf8.RuneLen(char) {
			context.bidiIndexes = append(context.bidiIndexes, len(context.bidi))
		}
		context.bidi = append(context.bidi, char)
		if char == '\n' {
			for _, open := range b.bidiContexts {
				context.bidi = append(context.bidi, open.enter...)
			}
		}
	}
}

// collapseWhiteSpace marks the white space that collapses: at the start and
// the end of the content, beside a line break, and after other white space.
// Mirrors InlineItemsBuilder (core/layout/inline/inline_items_builder.cc:602).
func (b *inlineContextBuilder) collapseWhiteSpace() {
	afterSpace := true
	var last *bool // the space before, if it collapses at the end of a line
	endLine := func() {
		if last != nil {
			*last = true
		}
		last, afterSpace = nil, true
	}
	for _, leaf := range b.leaves {
		switch {
		case leaf.kind == inlineBreak || leaf.kind == inlineBoundary:
			endLine()
		case leaf.kind == inlineAtomic || leaf.generated:
			last, afterSpace = nil, false
		default:
			for i := range leaf.collapsed {
				char := leaf.text[i]
				switch {
				case char == '\n' && preservesBreaks(leaf.object.Style()):
					endLine()
				case !isCollapsibleSpace(char, leaf.object.Style()):
					last, afterSpace = nil, false
				case afterSpace:
					leaf.collapsed[i] = true
				default:
					last, afterSpace = &leaf.collapsed[i], true
				}
			}
		}
	}
	endLine()
}

// isCollapsibleSpace reports whether char is white space that style collapses
// (ComputedStyle::IsCollapsibleWhiteSpace, core/style/computed_style.h:2343).
func isCollapsibleSpace(char byte, style *css.Style) bool {
	if !strings.ContainsRune(html.HTMLSpaces, rune(char)) {
		return false
	}
	switch style.GetWhiteSpaceCollapse() {
	case css.WhiteSpaceCollapseCollapse:
		return true
	case css.WhiteSpaceCollapsePreserveBreaks:
		return char != '\n'
	}
	return false
}

// reach takes the line that box is in to be the one reached, unless that is
// after it, and returns it.
func (b *inlineContextBuilder) reach(box *layout.Box) *layout.Box {
	line := lineBoxOf(box)
	if i := slices.Index(b.lines[min(b.line, len(b.lines)):], line); i >= 0 {
		b.line, b.lineUsed = b.line+i, true
	}
	return line
}

// endLine goes on to the next line, and returns the one it ends, nil when
// louis14 made none.
func (b *inlineContextBuilder) endLine() (line *layout.Box) {
	if b.line < len(b.lines) {
		line = b.lines[b.line]
	}
	b.line++
	b.lineUsed = false
	return line
}

// add adds what shows of leaf to context.
func (b *inlineContextBuilder) add(context *inlineContext, leaf inlineLeaf) {
	start := len(context.content)
	if leaf.node != nil {
		for parent := leaf.node.Parent; parent != nil && !b.lineUsed; parent = parent.Parent {
			if !b.inlines[parent] {
				break
			}
			// An inline with edges has a box in the line that it starts.
			if own := b.l.inlineBoxes[parent]; len(own) > 0 {
				b.reach(own[0])
			}
		}
	}
	item := inlineItem{node: leaf.node, object: leaf.object, kind: leaf.kind, start: start, generated: leaf.generated}
	switch {
	case leaf.kind == inlineBreak:
		context.content = append(context.content, '\n')
		item.line = b.endLine()
		if item.line == nil && leaf.node == b.l.placeholder && len(b.lines) > 0 {
			item.line = b.l.lineAfter(b.lines[len(b.lines)-1], b.container.Style())
		}
	case leaf.kind == inlineText && !leaf.generated:
		b.addText(context, leaf)
		return
	default:
		context.content = append(context.content, "\uFFFC"...)
		if leaf.kind == inlineBoundary {
			break
		}
		if leaf.kind == inlineText {
			for _, text := range logicalTextBoxes(b.l.texts[leaf.node]) {
				item.box, item.line = text.box, b.reach(text.box)
				context.leaves = append(context.leaves, item)
			}
			return
		}
		for _, box := range b.l.fragments[leaf.object] {
			item.box, item.line = box, b.reach(box)
		}
		if item.line == nil {
			return
		}
	}
	item.end = len(context.content)
	if leaf.node != nil && !leaf.generated {
		b.l.inlineNodes[leaf.node] = inlineNode{context: context, offsets: []int{item.start, item.end}, first: len(context.leaves), end: len(context.leaves) + 1}
	}
	context.leaves = append(context.leaves, item)
}

// addText adds the characters of leaf that are not collapsed, and an item for
// each of its boxes and preserved line breaks.
func (b *inlineContextBuilder) addText(context *inlineContext, leaf inlineLeaf) {
	text := leaf.text
	offsets := make([]int, 0, len(text)+1) // in the text content
	var breaks []int                       // where in text
	for i := range len(text) {
		offsets = append(offsets, len(context.content))
		switch {
		case leaf.collapsed[i]:
			continue
		case text[i] == '\n' && preservesBreaks(leaf.object.Style()):
			breaks = append(breaks, i)
			context.content = append(context.content, '\n')
		case isCollapsibleSpace(text[i], leaf.object.Style()):
			context.content = append(context.content, ' ')
		default:
			context.content = append(context.content, text[i])
		}
	}
	offsets = append(offsets, len(context.content))
	node := inlineNode{context: context, offsets: make([]int, 0, len(leaf.offsets)), first: len(context.leaves)}
	for _, offset := range leaf.offsets {
		node.offsets = append(node.offsets, offsets[offset])
	}
	addBreaks := func(end int) { // those before end
		for len(breaks) > 0 && breaks[0] < end {
			at := offsets[breaks[0]]
			context.leaves = append(context.leaves, inlineItem{node: leaf.node, object: leaf.object, kind: inlineBreak, start: at, end: at + 1, line: b.endLine()})
			breaks = breaks[1:]
		}
	}
	for _, mapped := range mapTextBoxes(b.l.texts[leaf.node], text) {
		addBreaks(mapped.end())
		for i, offset := range mapped.offsets {
			mapped.offsets[i] = offsets[offset]
		}
		object := leaf.object
		if part := b.l.objects[mapped.box.TextNode]; part != nil {
			object = part // of a first letter
		}
		context.leaves = append(context.leaves, inlineItem{
			node: leaf.node, object: object, kind: inlineText, start: mapped.start(), end: mapped.end(),
			text: mapped, box: mapped.box, line: b.reach(mapped.box),
		})
	}
	addBreaks(len(text))
	node.end = len(context.leaves)
	b.l.inlineNodes[leaf.node] = node
}

// reorder sets the levels of the leaves, and the items and their visual order.
// Stands in for InlineNode::SegmentBidiRuns and
// LogicalLineBuilder::BidiReorder (core/layout/inline/inline_node.cc:1323,
// logical_line_builder.cc:693).
func (c *inlineContext) reorder() {
	data := layout.InlineItemsData{TextContent: string(c.bidi)}
	if bidi, _ := c.style.Get("unicode-bidi"); bidi == "plaintext" {
		layout.ResolveBidiLevelsPlaintext(&data)
	} else {
		layout.ResolveBidiLevels(&data, layout.NewWritingDirectionMode(c.style).Dir)
	}
	c.bidiLevels, c.paragraphLevel = data.RuneLevels, data.ParagraphLevels
	// Blink has no levels for content that is all left to right (:1345), where
	// an isolate or an embedding raises them.
	isBidiEnabled := slices.Contains(c.paragraphLevel, 1) || layout.HasRightToLeft(c.bidi)
	if !isBidiEnabled {
		clear(c.bidiLevels)
	}
	for i := range c.leaves {
		leaf := &c.leaves[i]
		at := c.bidiIndexes[leaf.start]
		leaf.level, leaf.paragraphLevel = c.bidiLevels[at], c.paragraphLevel[at]
		switch leaf.kind {
		case inlineText:
			if isBidiEnabled {
				leaf.level = leaf.box.BidiLevel
			}
		case inlineBreak, inlineBoundary:
			leaf.level = leaf.paragraphLevel
		}
		if !leaf.generated {
			c.items = append(c.items, *leaf)
		}
	}
	for first := 0; first < len(c.items); {
		end := first + 1
		for end < len(c.items) && c.items[end].line == c.items[first].line {
			end++
		}
		for _, i := range visualOrder(c.items[first:end], c.items[first].paragraphLevel) {
			c.visual = append(c.visual, first+i)
		}
		first = end
	}
}

// lineOf returns the inlineLine of box, a line that has one of the leaves. Its
// last mirrors InlineCursor::MoveToLastLogicalLeaf
// (core/layout/inline/inline_cursor.cc:1107): the last in visual order, or the
// first in a right-to-left line.
func (c *inlineContext) lineOf(box *layout.Box) *inlineLine {
	if c.lines != nil {
		return c.lines[box]
	}
	type lineItems struct {
		items  []inlineItem
		leaves []int // the index of each, or -1
	}
	lines := map[*layout.Box]*lineItems{}
	add := func(line *layout.Box, item inlineItem, leaf int) {
		if lines[line] == nil {
			lines[line] = &lineItems{}
		}
		lines[line].items = append(lines[line].items, item)
		lines[line].leaves = append(lines[line].leaves, leaf)
	}
	c.lines = map[*layout.Box]*inlineLine{}
	for i := 0; i <= len(c.leaves); i++ {
		first, wrapped, end := c.tagsBefore(i)
		for tag := first; tag < end; tag++ {
			object := c.tags[tag].object
			isEmptyInline := c.tags[tag].isOpen && tag+1 < end && c.tags[tag+1].object == object
			if line := c.lineBeside(i, tag >= wrapped); line != nil && (isEmptyInline || isFloating(object)) {
				add(line, inlineItem{level: c.levelAt(c.tags[tag].bidi)}, -1)
			}
		}
		if i == len(c.leaves) || c.leaves[i].line == nil {
			continue
		}
		leaf := c.leaves[i]
		add(leaf.line, leaf, i)
		line := c.lines[leaf.line]
		if line == nil {
			line = &inlineLine{}
			c.lines[leaf.line] = line
		}
		line.leaves = append(line.leaves, i)
		line.isTruncated = line.isTruncated || leaf.box != nil && leaf.box.IsHiddenForPaint
	}
	for box, line := range c.lines {
		in, paragraphLevel := lines[box], c.leaves[line.leaves[0]].paragraphLevel
		order := visualOrder(in.items, paragraphLevel)
		last := order[len(order)-1]
		if layout.DirectionFromLevel(paragraphLevel) == layout.DirectionRTL {
			last = order[0]
		}
		line.last = in.leaves[last]
	}
	return c.lines[box]
}

// tagsBefore returns the indexes of the first of the tags between the leaf with
// an index and the one before, of the first of them that goes into the next line
// if that starts with the leaf, and of the one after the last. That is an inline
// that the leaf is in, unless a space follows, or the one before did not fit.
// Mirrors LineBreaker::RewindOverflow (core/layout/inline/line_breaker.cc:4393),
// which LineBreakState::kTrailing does not get to.
func (c *inlineContext) tagsBefore(leaf int) (first, wrapped, end int) {
	first, _ = slices.BinarySearchFunc(c.tags, leaf, func(tag inlineTag, leaf int) int { return tag.leaf - leaf })
	var open []int
	for end = first; end < len(c.tags) && c.tags[end].leaf == leaf; end++ {
		switch tag := c.tags[end]; {
		case tag.isOpen:
			open = append(open, end)
		case !isFloating(tag.object) && len(open) > 0:
			open = open[:len(open)-1]
		}
	}
	if len(open) == 0 || leaf == len(c.leaves) || leaf > 0 && c.hasOverflowingSpace(c.leaves[leaf-1]) || slices.Contains(c.bidi[c.tags[open[0]].bidi:c.bidiIndexes[c.leaves[leaf].start]], ' ') {
		return first, end, end
	}
	return first, open[0], end
}

// hasOverflowingSpace reports whether the space after item, the last in its
// line, is not within its block.
func (c *inlineContext) hasOverflowingSpace(item inlineItem) bool {
	if item.kind != inlineText || item.end >= len(c.content) || c.content[item.end] != ' ' {
		return false
	}
	mode, outer := writingModeOf(c.style), contentBoxRect(item.line.Parent)
	width := lineRelativeRect(outer, mode, borderBoxRect(item.line)).Width() + c.view.SpaceWidth(item.box.Style)
	return width > lineRelativeBounds(outer, mode).Width()
}

// lineBeside is the line of a tag that is before the leaf with an index: that of
// the leaf before the tag, if it is not wrapped. Nil if there are no leaves in
// the line.
func (c *inlineContext) lineBeside(leaf int, isWrapped bool) *layout.Box {
	hasPrevious := leaf > 0 && c.leaves[leaf-1].kind != inlineBreak && c.leaves[leaf-1].kind != inlineBoundary
	hasNext := leaf < len(c.leaves) && c.leaves[leaf].kind != inlineBoundary
	switch {
	case hasNext && (!hasPrevious || isWrapped):
		return c.leaves[leaf].line
	case hasPrevious:
		return c.leaves[leaf-1].line
	}
	return nil
}

// visualOrder returns the indexes of items, those of a line, from left to
// right.
func visualOrder(items []inlineItem, paragraphLevel int) []int {
	results := make([]layout.InlineItemResult, 0, len(items))
	for i, item := range items {
		results = append(results, layout.InlineItemResult{Item: &layout.InlineItem{BidiLevel: item.level}, ItemIndex: i})
	}
	layout.ReorderLineVisual(results, paragraphLevel)
	order := make([]int, 0, len(results))
	for _, result := range results {
		order = append(order, result.ItemIndex)
	}
	return order
}

// lineAfter is the line after last, the last line box of a block with style,
// for what Blink makes one for and louis14 does not: the placeholder, or an
// empty inline.
func (l *caretLocator) lineAfter(last *layout.Box, style *css.Style) *layout.Box {
	mode, outer := writingModeOf(style), scrolledContentRect(last.Parent)
	start := lineRelativeRect(outer, mode, l.caretRectForEmptyElement(outer, style, 0))
	before := lineRelativeRect(outer, mode, borderBoxRect(last))
	rect := physicalRect(outer, mode, geometry.NewRectF(start.X(), before.Bottom(), 0, before.Height()))
	return newLineBox(rect, last.Style, last.Parent)
}

// The functions below mirror those of LayoutText with the same names
// (core/layout/layout_text.cc:1183-1325), for a text node.

func (l *caretLocator) isBeforeNonCollapsedCharacter(n *html.Node, offset int) bool {
	offsets := l.inline(n).offsets
	return offset+1 < len(offsets) && offsets[offset] < offsets[offset+1]
}

func (l *caretLocator) isAfterNonCollapsedCharacter(n *html.Node, offset int) bool {
	return offset > 0 && l.isBeforeNonCollapsedCharacter(n, offset-1)
}

// hasNonCollapsedText is also true for a <br>.
func (l *caretLocator) hasNonCollapsedText(n *html.Node) bool {
	offsets := l.inline(n).offsets
	return len(offsets) > 0 && offsets[0] < offsets[len(offsets)-1]
}

func (l *caretLocator) caretMinOffset(n *html.Node) int {
	offsets := l.inline(n).offsets
	for offset := range len(offsets) - 1 {
		if offsets[offset] < offsets[offset+1] {
			return offset
		}
	}
	return 0
}

// caretMaxOffset mirrors CaretMaxOffset (core/editing/visible_units.cc:516):
// for a node other than a text, the last offset in it.
func (l *caretLocator) caretMaxOffset(n *html.Node) int {
	last := l.lastOffsetForEditing(n)
	if n.Type == html.TextNode {
		for offset := last; offset > 0; offset-- {
			if l.isAfterNonCollapsedCharacter(n, offset) {
				return offset
			}
		}
	}
	return last
}

func (l *caretLocator) containsCaretOffset(n *html.Node, offset int) bool {
	if offset < len(n.Text) && !utf8.RuneStart(n.Text[offset]) {
		return false
	}
	if l.isBeforeNonCollapsedCharacter(n, offset) {
		return true
	}
	node := l.inline(n)
	return l.isAfterNonCollapsedCharacter(n, offset) && node.context.content[node.offsets[offset]-1] != '\n'
}

// inlineAdjustedPosition is a position that looks the same as p and is a text's
// or beside something in a line; null without one. upstream is the affinity of
// p, and then that of the result: whether it is at the end of a line rather
// than at the start of the next. Mirrors ComputeInlineAdjustedPosition and,
// for the position in a block that is not empty,
// AdjustBlockFlowPositionToInline (core/editing/inline_box_position.cc:133,
// :94).
func (l *caretLocator) inlineAdjustedPosition(p position, upstream bool) (position, bool) {
	const maxRecursionDepth = 256 // kBlockFlowAdjustmentMaxRecursionDepth
	for range maxRecursionDepth {
		node := p.anchor
		if isText(node) {
			return p, upstream
		}
		if p.anchorType == beforeAnchor || p.anchorType == afterAnchor {
			if inline := l.inline(node); inline.context != nil {
				if inline.offsets == nil {
					return position{}, false
				}
				return p, upstream
			}
			if l.isAtomicInline(node) {
				return p, upstream
			}
		}
		if !l.isLayoutBlockFlow(node) || !l.canHaveChildrenForEditing(node) || !l.hasRenderedDescendants(node) {
			if l.isAtomicInline(node) {
				return p, upstream
			}
			return position{}, false
		}
		equivalent := l.visuallyEquivalent(p, l.mostForwardCaretPosition)
		if equivalent == p || l.objects[equivalent.anchor] == nil {
			equivalent = l.visuallyEquivalent(p, l.mostBackwardCaretPosition)
			if equivalent == p || l.objects[equivalent.anchor] == nil {
				return position{}, false
			}
		}
		p, upstream = equivalent, true
	}
	return position{}, false
}

// visuallyEquivalent takes most, mostForwardCaretPosition or
// mostBackwardCaretPosition, as far as it goes from p. Mirrors
// DownstreamVisuallyEquivalent and UpstreamVisuallyEquivalent
// (core/editing/inline_box_position.cc:48, :61).
func (l *caretLocator) visuallyEquivalent(p position, most func(position, bool) position) position {
	for {
		next := most(p, true)
		if l.isEquivalent(next, p) {
			return p
		}
		p = next
	}
}

// adjustForInlineCaretPosition mirrors AdjustForInlineCaretPosition
// (core/editing/local_caret_rect.cc:53).
func (l *caretLocator) adjustForInlineCaretPosition(p position) position {
	switch {
	case p.anchorType == afterChildren:
		return position{anchor: p.anchor, anchorType: afterAnchor}
	case p.anchorType != offsetInAnchor || isText(p.anchor) || p.offset > 0 || l.objects[p.anchor] == nil || l.isLayoutBlockFlow(p.anchor):
		return p
	}
	return position{anchor: p.anchor, anchorType: beforeAnchor}
}

// inlineCaretPositionType mirrors InlineCaretPositionType
// (core/layout/inline/inline_caret_position.h:29).
type inlineCaretPositionType int

const (
	beforeBox inlineCaretPositionType = iota
	afterBox
	atTextOffset
)

// inlineCaretPosition is a caret beside a box in a line, or at an offset in
// the text content in a text or a line break. Mirrors InlineCaretPosition
// (core/layout/inline/inline_caret_position.h:30).
type inlineCaretPosition struct {
	context      *inlineContext
	item         inlineItem
	positionType inlineCaretPositionType
	textOffset   int
}

// inlineCaretPositionOf returns the place of p in the lines, or false without
// one. Mirrors ComputeInlineCaretPosition for a position
// (core/layout/inline/inline_caret_position.cc:422).
func (l *caretLocator) inlineCaretPositionOf(p position, upstream bool) (inlineCaretPosition, bool) {
	inline := l.inline(p.anchor)
	if inline.context == nil {
		return inlineCaretPosition{}, false
	}
	beside := p.anchorType == beforeAnchor || p.anchorType == afterAnchor
	if beside && isInlineObject(l.objects[p.anchor]) {
		return l.caretPositionBesideInline(inline.context, p.anchor, p.anchorType == afterAnchor)
	}
	if !beside && p.anchor.Type != html.TextNode {
		return inlineCaretPosition{}, false // OffsetMapping::AcceptsPosition: in an empty inline-block
	}
	// Offset 0 for a node that has none in the text content.
	textOffset, text := 0, (*html.Node)(nil)
	switch {
	case len(inline.offsets) == 0:
	case p.anchorType == beforeAnchor:
		textOffset = inline.offsets[0]
	case p.anchorType == afterAnchor:
		textOffset = inline.offsets[len(inline.offsets)-1]
	case p.anchor.Type == html.TextNode:
		textOffset, text = inline.offsets[p.offset], p.anchor
	}
	return inline.context.caretPositionAt(textOffset, upstream, text)
}

// caretPositionBesideInline is the caret at the start or, when after, the end
// of node, an inline: beside its own box, or else at a side of its first or
// last item in visual order. Mirrors ComputeInlineCaretPositionBeforeInline
// and ComputeInlineCaretPositionAfterInline
// (core/layout/inline/inline_caret_position.cc:336, :293). Differences: the end
// of an inline whose own boxes are in several lines is at the first of them
// here, not at the last; and a caret beside such a box is not adjusted for the
// bidi order, for which louis14 lacks the box's level.
func (l *caretLocator) caretPositionBesideInline(context *inlineContext, node *html.Node, after bool) (caret inlineCaretPosition, ok bool) {
	if boxes := l.inlineBoxes[node]; len(boxes) > 0 {
		item := inlineItem{node: node, kind: inlineAtomic, box: boxes[0], line: lineBoxOf(boxes[0])}
		if context.style.GetDirection() == css.DirectionRTL {
			item.level, item.paragraphLevel = 1, 1
		}
		return context.caretAtSide(item, !after), true
	}
	for _, i := range context.visual {
		item := context.items[i]
		if item.kind == inlineBoundary || !l.contains(node, item.node) {
			continue
		}
		caret, ok = context.caretAtSide(item, after != (item.isLTR() == item.isLineLTR())), true
		if after != item.isLineLTR() {
			break // the first one
		}
	}
	if ok {
		caret = caret.adjustForBidi()
	}
	return caret, ok
}

// caretAtSide is the caret at the start or the end of item.
func (c *inlineContext) caretAtSide(item inlineItem, atStart bool) inlineCaretPosition {
	caret := inlineCaretPosition{context: c, item: item, positionType: afterBox, textOffset: item.end}
	if atStart {
		caret.positionType, caret.textOffset = beforeBox, item.start
	}
	if item.kind != inlineAtomic {
		caret.positionType = atTextOffset
	}
	return caret
}

// caretPositionAt returns the place of an offset in the text content, that in
// text if one is given, or false without one. Mirrors
// ComputeInlineCaretPosition (core/layout/inline/inline_caret_position.cc:
// 384).
func (c *inlineContext) caretPositionAt(offset int, upstream bool, text *html.Node) (candidate inlineCaretPosition, found bool) {
	// The part of text with the offset: what follows a ::first-letter at its
	// end (AssociatedLayoutObjectOf, core/layout/layout_object.cc:5773).
	var part *layout.LayoutInputNode
	for _, item := range c.items {
		if text != nil && item.node == text && (part == nil || item.start <= offset) {
			part = item.object
		}
	}
	first := max(slices.IndexFunc(c.visual, func(i int) bool { return part != nil && c.items[i].object == part }), 0)
	for _, i := range c.visual[first:] {
		caret, resolved, ok := c.resolve(i, offset, upstream)
		switch {
		case !ok:
		case resolved:
			candidate, found = caret, true
			if part == nil || caret.item.object == part {
				return candidate.adjustForBidi(), true
			}
		case !found || candidate.item.kind == inlineBreak && candidate.textOffset == candidate.item.end:
			candidate, found = caret, true // BetterCandidateBetween, :270
		}
	}
	if found {
		candidate = candidate.adjustForBidi()
	}
	return candidate, found
}

// adjustForBidi returns the caret that shows for this one, which is another
// where the direction of the line changes beside its item. Mirrors
// BidiAdjustment::AdjustForInlineCaretPositionResolution and what it calls
// (core/editing/bidi_adjustment.cc:743, :395-495). Blink's "forward" is to the
// other side of the item, and on from there; step is that direction.
func (p inlineCaretPosition) adjustForBidi() inlineCaretPosition {
	atStart := p.positionType == beforeBox || p.positionType == atTextOffset && p.textOffset == p.item.start
	atEnd := p.positionType == afterBox || p.positionType == atTextOffset && p.textOffset == p.item.end
	if !atStart && !atEnd {
		return p
	}
	step := -1
	if atStart == p.item.isLTR() {
		step = 1
	}

	var leaves []inlineItem // of the line, from left to right
	at := 0
	for _, i := range p.context.visual {
		item := p.context.items[i]
		if item.line != p.item.line || item.kind == inlineBoundary {
			continue
		}
		if item.start == p.item.start {
			at = len(leaves)
		}
		leaves = append(leaves, item)
		if item.text.truncated != nil { // what text-overflow leaves of it is a leaf after it
			item.text, _ = item.text.shown(item.isLineLTR())
			item.start, item.end = item.text.start(), item.text.end()
			leaves = append(leaves, item)
		}
	}
	// next is the leaf after or before one, -1 without one.
	next := func(i, step int, ignoreBreaks bool) int {
		for i += step; i >= 0 && i < len(leaves); i += step {
			if !ignoreBreaks || leaves[i].kind != inlineBreak {
				return i
			}
		}
		return -1
	}
	// runEnd is the last leaf from at on before one with a level below level.
	runEnd := func(step, level int, ignoreBreaks bool) int {
		last := at
		for i := next(at, step, ignoreBreaks); i >= 0 && leaves[i].level >= level; i = next(i, step, ignoreBreaks) {
			last = i
		}
		return last
	}
	// caretAt is the caret at the right or the left side of a leaf.
	caretAt := func(i int, right bool) inlineCaretPosition {
		return p.context.caretAtSide(leaves[i], leaves[i].isLTR() != right)
	}

	level := p.item.level
	if p.item.isLTR() == p.item.isLineLTR() {
		backward := next(at, -step, false)
		if backward < 0 {
			return p
		}
		// IsStartOfDifferentDirection, :472, :483: not the same for the two
		// directions.
		other := leaves[backward]
		if other.level > level || other.level == level && step < 0 || other.isLTR() == p.item.isLTR() && step > 0 {
			return p
		}
		forward := next(at, step, false)
		for forward >= 0 && leaves[forward].level > other.level {
			forward = next(forward, step, false)
		}
		if forward >= 0 && leaves[forward].level == other.level {
			return p
		}
		return caretAt(runEnd(-step, other.level, false), step < 0)
	}
	backward := next(at, -step, true)
	switch {
	case backward < 0 || leaves[backward].level < level: // to the other side of the run
		return caretAt(runEnd(step, level, true), step > 0)
	case leaves[backward].level == level:
		return p
	}
	return caretAt(runEnd(-step, level+1, true), step < 0)
}

// resolve looks for offset in the item with an index: ok is whether it is
// there, resolved whether a caret with that affinity is, rather than in the
// item before or after. Mirrors TryResolveInlineCaretPositionInTextFragment
// and TryResolveInlineCaretPositionByBoxFragmentSide
// (core/layout/inline/inline_caret_position.cc:92, :173).
func (c *inlineContext) resolve(index, offset int, upstream bool) (caret inlineCaretPosition, resolved, ok bool) {
	item := c.items[index]
	caret = inlineCaretPosition{context: c, item: item, positionType: atTextOffset, textOffset: offset}
	if upstream && item.kind == inlineText && offset == item.end+1 && c.content[item.end] == ' ' && c.hasSoftWrapAfter(index) {
		caret.textOffset-- // after the space a line ends with (NeedsTrailingSpace)
		return caret, true, true
	}
	if item.kind == inlineBoundary || offset < item.start || offset > item.end {
		return caret, false, false
	}
	if item.kind == inlineAtomic {
		caret.positionType = beforeBox
		if offset == item.end {
			caret.positionType = afterBox
		}
	}
	// CanResolveInlineCaretPositionBeforeFragment and ...AfterFragment, :49,
	// :70: not at the side of a soft wrap that the affinity is not for.
	resolved = offset > item.start && offset < item.end ||
		offset == item.start && (!upstream || index == 0 || !c.hasSoftWrapAfter(index-1)) ||
		offset == item.end && item.kind != inlineBreak && (upstream || !c.hasSoftWrapAfter(index))
	return caret, resolved, true
}

// hasSoftWrapAfter reports whether the item with an index is the last in a
// line that ends without a line break.
func (c *inlineContext) hasSoftWrapAfter(index int) bool {
	if index+1 >= len(c.items) || c.items[index].kind == inlineBreak || c.items[index].kind == inlineBoundary {
		return false
	}
	next := c.items[index+1]
	return next.kind != inlineBoundary && next.line != c.items[index].line
}

// isLastLine reports whether line ends with a line break or is the last one.
func (c *inlineContext) isLastLine(line *layout.Box) bool {
	last := -1
	for i, item := range c.items {
		if item.line == line {
			last = i
		}
	}
	return last < 0 || !c.hasSoftWrapAfter(last)
}

// caretWidth is the caret's size along the line
// (LocalFrameView::BarCaretWidth).
const caretWidth = 1

// writingModeOf is the writing mode of style.
func writingModeOf(style *css.Style) layout.WritingMode {
	return layout.NewWritingDirectionMode(style).WM
}

// lineConverter converts between a rect in the border box outer and the same
// as the box's lines have it: x along them from their left side, y across them
// from the first. Blink's caret rects use the direction kLtr too
// (core/layout/inline/caret_rect.cc:237).
func lineConverter(outer geometry.RectF, mode layout.WritingMode) layout.WritingModeConverter {
	return layout.NewConverter(layout.WritingDirectionMode{WM: mode, Dir: layout.DirectionLTR}, layout.PhysicalSize{Width: outer.Width(), Height: outer.Height()})
}

// lineRelativeRect is rect, in page coordinates, as the lines of a box with
// the border box outer have it (lineConverter).
func lineRelativeRect(outer geometry.RectF, mode layout.WritingMode, rect geometry.RectF) geometry.RectF {
	physical := layout.PhysicalSize{Width: rect.Width(), Height: rect.Height()}
	offset := lineConverter(outer, mode).ToLogicalOffset(layout.PhysicalOffset{X: rect.X() - outer.X(), Y: rect.Y() - outer.Y()}, physical)
	size := layout.ToLogicalSize(physical, mode)
	return geometry.NewRectF(offset.InlineOffset, offset.BlockOffset, size.InlineSize, size.BlockSize)
}

// physicalRect is rect, one that lineRelativeRect returns, in page
// coordinates.
func physicalRect(outer geometry.RectF, mode layout.WritingMode, rect geometry.RectF) geometry.RectF {
	size := layout.ToPhysicalSize(layout.LogicalSize{InlineSize: rect.Width(), BlockSize: rect.Height()}, mode)
	offset := lineConverter(outer, mode).ToPhysicalOffset(layout.LogicalOffset{InlineOffset: rect.X(), BlockOffset: rect.Y()}, size)
	return geometry.NewRectF(outer.X()+offset.X, outer.Y()+offset.Y, size.Width, size.Height)
}

// lineRelativeBounds is all of the border box outer (lineRelativeRect).
func lineRelativeBounds(outer geometry.RectF, mode layout.WritingMode) geometry.RectF {
	return lineRelativeRect(outer, mode, outer)
}

// lineRelativeEdges returns the sum of edges, those of a box, with InlineStart at
// the left side of its lines and BlockStart before the first of them.
func lineRelativeEdges(mode layout.WritingMode, edges ...css.BoxEdge) (sum layout.LogicalEdges) {
	for _, e := range edges {
		logical := layout.ToLogicalEdges(layout.PhysicalEdges{Top: e.Top, Right: e.Right, Bottom: e.Bottom, Left: e.Left},
			layout.WritingDirectionMode{WM: mode, Dir: layout.DirectionLTR})
		sum.InlineStart += logical.InlineStart
		sum.InlineEnd += logical.InlineEnd
		sum.BlockStart += logical.BlockStart
		sum.BlockEnd += logical.BlockEnd
	}
	return sum
}

// localCaretRectOfPosition is the rect of the caret at p, in page coordinates
// like all rects here; empty without one. Mirrors LocalCaretRectOfPosition
// (core/editing/local_caret_rect.cc:87).
func (l *caretLocator) localCaretRectOfPosition(p position) geometry.RectF {
	if l.objects[p.anchor] == nil {
		return geometry.RectF{}
	}
	if adjusted, upstream := l.inlineAdjustedPosition(p, false); !adjusted.isNull() {
		if caret, ok := l.inlineCaretPositionOf(l.adjustForInlineCaretPosition(adjusted), upstream); ok && caret.item.line != nil {
			return l.caretRectAt(caret)
		}
	}
	return l.layoutObjectCaretRect(p)
}

// caretRectAt is the rect of the caret at a place in the lines. Mirrors
// ComputeLocalCaretRect (core/layout/inline/caret_rect.cc:413).
func (l *caretLocator) caretRectAt(caret inlineCaretPosition) geometry.RectF {
	if caret.positionType == atTextOffset {
		return l.caretRectAtTextOffset(caret)
	}
	return caretRectByBoxSide(caret)
}

// caretRectByBoxSide is as tall as the line. Mirrors
// ComputeLocalCaretRectByBoxSide (core/layout/inline/caret_rect.cc:290).
func caretRectByBoxSide(caret inlineCaretPosition) geometry.RectF {
	box, line, mode := caret.item.box, borderBoxRect(caret.item.line), writingModeOf(caret.item.box.Style)
	rect := lineRelativeBounds(line, mode)
	side := lineRelativeRect(line, mode, borderBoxRect(box))
	rect.Origin.X = side.X()
	if caret.item.isLTR() != (caret.positionType == beforeBox) {
		rect.Origin.X = side.Right() - caretWidth
	}
	rect.Size.Width = caretWidth
	return physicalRect(line, mode, rect)
}

// caretRectAtTextOffset is as tall as the text's font, in its block, and at a
// whole pixel. Mirrors ComputeLocalCaretRectAtTextOffset
// (core/layout/inline/caret_rect.cc:221).
func (l *caretLocator) caretRectAtTextOffset(caret inlineCaretPosition) geometry.RectF {
	style, line := caret.context.style, borderBoxRect(caret.item.line)
	mode := writingModeOf(style)
	var rect geometry.RectF
	if caret.item.kind == inlineBreak {
		rect = lineRelativeRect(line, mode, l.breakRect(caret.context, caret.item))
		rect.Size.Width = caretWidth
	} else {
		before := caret.item.text.before(l.view, caret.textOffset)
		rect = lineRelativeRect(line, mode, caret.item.text.part(before, before))
		rect.Origin.X -= caretWidth / 2.0
		rect.Size.Width = caretWidth
	}
	rect = physicalRect(line, mode, rect)

	container := caret.item.line.Parent
	dx, dy := layout.ScrolledContentOffset(container.ScrollOffset)
	if css.IsVerticalWritingMode(style) {
		origin := container.Y - dy
		rect.Origin.Y = origin + clampAndRound(rect.Y()-origin, min(0, line.Y()-origin), max(container.Height, line.Bottom()-origin)-caretWidth)
		return rect
	}
	origin := container.X - dx
	left, right := line.X()-origin, line.Right()-origin
	if shouldAlignCaretRight(style, caret.context.isLastLine(caret.item.line)) {
		left = min(0, left)
	} else {
		right = max(container.Width, right)
	}
	rect.Origin.X = origin + clampAndRound(rect.X()-origin, left, right-caretWidth)
	return rect
}

// breakRect is the rect of item, a line break: at the end of its line, without
// a width, as tall as its font, and moved with the inlines that it is in.
func (l *caretLocator) breakRect(context *inlineContext, item inlineItem) geometry.RectF {
	line, mode := borderBoxRect(item.line), writingModeOf(context.style)
	content := lineRelativeBounds(contentBoxRect(item.line.Parent), mode).Size
	offset := relativeOffset(context.style, layout.LogicalSize{InlineSize: content.Width, BlockSize: content.Height}, inlineAncestors(item.object))
	rect := lineRelativeBounds(line, mode)
	if item.isLTR() {
		rect.Origin.X = rect.Right()
	}
	height := l.view.PrimaryFontHeight(item.object.Style())
	rect.Origin.X += offset.InlineOffset
	rect.Origin.Y += (rect.Height()-height)/2 + offset.BlockOffset
	rect.Size.Width, rect.Size.Height = 0, height
	return physicalRect(line, mode, rect)
}

// lineBreakRect is the rect of node, a <br>, or an empty one without a line.
func (l *caretLocator) lineBreakRect(node *html.Node) geometry.RectF {
	context := l.inline(node).context
	if context != nil {
		for _, leaf := range context.leaves {
			if leaf.node == node && leaf.line != nil {
				return l.breakRect(context, leaf)
			}
		}
	}
	return geometry.RectF{}
}

// shouldAlignCaretRight reports whether the text of a line in a block with
// style is at the right side. Mirrors ShouldAlignCaretRight
// (core/layout/inline/caret_rect.cc:48), with the block's direction for the
// line's.
func shouldAlignCaretRight(style *css.Style, isLastLine bool) bool {
	align, _ := style.Get("text-align")
	if last := style.GetTextAlignLast(); isLastLine && last != "auto" {
		align = last
	}
	switch align {
	case "right", "-webkit-right":
		return true
	case "left", "-webkit-left", "center", "-webkit-center", "-internal-center":
		return false
	case "end":
		return style.GetDirection() == css.DirectionLTR
	}
	return style.GetDirection() == css.DirectionRTL
}

// clampAndRound mirrors ClampAndRound (core/layout/inline/caret_rect.cc:69).
func clampAndRound(value, low, high float64) float64 {
	low, high = math.Ceil(low), math.Floor(high)
	if low >= high {
		return high
	}
	return math.Floor(min(max(value, low), high) + 0.5)
}

// layoutObjectCaretRect is the rect of the caret at p, which is not in a line:
// at a side of the box, or in an empty one. Mirrors LayoutObject::
// LocalCaretRect and its overrides: LayoutText's is only for one in a line,
// LayoutInline (core/layout/layout_inline.cc:258-292), LayoutBlock
// (core/layout/layout_block.cc:424) and LayoutBox
// (core/layout/layout_box.cc:3044-3090).
func (l *caretLocator) layoutObjectCaretRect(p position) geometry.RectF {
	node := p.anchor
	object := l.objects[node]
	style := object.Style()
	if isText(node) {
		if box := enclosingBox(l.boxes, node); box != nil && node.Parent.IsSVGElement() {
			// louis14 has no boxes in an <svg>, so the caret is at its start.
			rect := borderBoxRect(box)
			rect.Size.Width = caretWidth
			return rect
		}
		return geometry.RectF{}
	}
	first := slices.IndexFunc(object.Children(), func(child *layout.LayoutInputNode) bool {
		return !child.IsText() || l.objects[child.DOMNode] != nil
	})
	isEmpty := first < 0 || object.MarkerNode() != nil || isPseudoElement(object.Children()[first].DOMNode) ||
		l.firstLetterTexts[object.Children()[first].DOMNode] != nil // the white space before a ::first-letter
	if isInlineObject(object) {
		context := l.inline(node).context
		if !isEmpty || !l.inline(node).isEmptyInline() {
			return geometry.RectF{}
		}
		width := lineRelativeBounds(contentBoxRect(enclosingBox(l.boxes, node)), writingModeOf(context.style)).Width()
		return l.caretRectForEmptyElement(l.emptyInlineRect(context, node), style, 0, style.GetBorderWidth(), style.GetPaddingForWidth(width))
	}
	if len(l.fragments[object]) == 0 {
		return geometry.RectF{}
	}
	box := l.fragments[object][0]
	if isEmpty && l.isLayoutBlock(node) {
		return l.caretRectForEmptyElement(borderBoxRect(box), style, textIndentOffset(box), box.Border, box.Padding, box.Scrollbar)
	}

	mode, outer := writingModeOf(style), borderBoxRect(box)
	var edges layout.LogicalEdges
	if !l.ignoresContent(node) && !l.isDisplayInsideTable(node) {
		edges = lineRelativeEdges(mode, box.Border, box.Padding)
	}
	atRight := l.computeEditingOffset(p) > 0
	if style.GetDirection() == css.DirectionRTL {
		atRight = !atRight
	}
	left := edges.InlineStart
	if atRight {
		left = lineRelativeBounds(outer, mode).Width() - edges.InlineEnd - caretWidth
	}
	return physicalRect(outer, mode, geometry.NewRectF(left, edges.BlockStart, caretWidth, l.view.PrimaryFontHeight(style)))
}

// emptyInlineRect is the border box of node, an inline without content in
// context. louis14 has no box, or one in the wrong place, for what in Blink is an
// item of the line like any other: this puts it into the line.
func (l *caretLocator) emptyInlineRect(context *inlineContext, node *html.Node) geometry.RectF {
	inline := l.inline(node)
	open, end := inline.openTag, inline.closeTag
	object, leaf := context.tags[open].object, context.tags[open].leaf
	line, inLine := l.lineOfEmptyInline(context, open)
	if line == nil {
		return geometry.RectF{}
	}
	mode, outer := writingModeOf(context.style), borderBoxRect(line)
	content := lineRelativeRect(outer, mode, scrolledContentRect(line.Parent))
	size := layout.LogicalSize{InlineSize: content.Width(), BlockSize: content.Height()}

	// Along the line. The tags beside it are between the leaf before and the
	// one after.
	isLTR := context.style.GetDirection() == css.DirectionLTR
	firstTag, _, lastTag := context.tagsBefore(leaf)
	edges := func(from, to int) (sum float64) { // of tags
		for _, tag := range context.tags[from:to] {
			if isFloating(tag.object) {
				continue
			}
			style := tag.object.Style()
			inset := lineRelativeEdges(mode, style.GetAllMarginsForWidth(size.InlineSize), style.GetBorderWidth(), style.GetPaddingForWidth(size.InlineSize))
			if tag.isOpen == isLTR {
				sum += inset.InlineStart
			} else {
				sum += inset.InlineEnd
			}
		}
		return sum
	}
	before, width, after := edges(firstTag, open), edges(open, end+1), edges(end+1, lastTag)
	beside := func(item inlineItem) (left, right float64) { // its margin box
		var rect geometry.RectF
		if item.kind == inlineBreak {
			rect = lineRelativeRect(outer, mode, l.breakRect(context, item))
		} else {
			rect = lineRelativeRect(outer, mode, borderBoxRect(item.box))
		}
		path := inlineAncestors(item.object)
		if item.kind == inlineAtomic {
			path = append(path, item.object)
			margin := lineRelativeEdges(mode, item.box.Margin)
			rect.Origin.X -= margin.InlineStart
			rect.Size.Width += margin.InlineStart + margin.InlineEnd
		}
		offset := relativeOffset(context.style, size, path)
		return rect.X() - offset.InlineOffset, rect.Right() - offset.InlineOffset
	}
	at := slices.IndexFunc(inLine, func(i int) bool { return i >= leaf })
	if at < 0 {
		at = len(inLine)
	}
	items := make([]inlineItem, 0, len(inLine)+1)
	for _, i := range inLine {
		items = append(items, context.leaves[i])
	}
	paragraphLevel := 0
	if len(items) > 0 {
		paragraphLevel = items[0].paragraphLevel
	}
	items = slices.Insert(items, at, inlineItem{level: context.levelAt(context.tags[open].bidi)})
	order := visualOrder(items, paragraphLevel)
	place := slices.Index(order, at)
	left, right := -1, -1 // the items beside it
	if place > 0 {
		left = order[place-1]
	}
	if place+1 < len(order) {
		right = order[place+1]
	}
	var x float64
	switch {
	case left >= 0 && left == at-1:
		_, x = beside(items[left])
		x += before
	case right >= 0 && right == at-1:
		x, _ = beside(items[right])
		x -= before + width
	case right == at+1:
		x, _ = beside(items[right])
		x -= after + width
	case left >= 0:
		_, x = beside(items[left])
		if left == at+1 {
			x += after
		}
	case right >= 0:
		x, _ = beside(items[right])
		x -= width
	default: // alone in its line
		box, start := content, 0.0
		if own := lineRelativeBounds(outer, mode); own.Width() == before+width+after && !own.IsEmpty() { // layout's
			box = own
		} else {
			start = startOfAloneInLine(context.style, size.InlineSize, before+width+after, leaf == 0)
		}
		if x = box.X() + start + before; !isLTR {
			x = box.Right() - start - before - width
		}
	}
	style := object.Style()
	margin := lineRelativeEdges(mode, style.GetAllMarginsForWidth(size.InlineSize))
	inset := lineRelativeEdges(mode, style.GetBorderWidth(), style.GetPaddingForWidth(size.InlineSize))
	x += margin.InlineStart
	width -= margin.InlineStart + margin.InlineEnd

	path := append(inlineAncestors(object), object)
	offset := relativeOffset(context.style, size, path)
	metrics := l.view.FontHeight(style, layout.NewWritingDirectionMode(context.style), false)
	if isEmptyLine(line, mode) {
		metrics.Ascent, metrics.Descent = 0, 0
	}
	y := l.baselineOf(context, path, line, inLine, size) - metrics.Ascent - inset.BlockStart
	rect := geometry.NewRectF(x+offset.InlineOffset, y+offset.BlockOffset, width, metrics.Ascent+metrics.Descent+inset.BlockStart+inset.BlockEnd)
	return physicalRect(outer, mode, rect)
}

// startOfAloneInLine is where text-indent and text-align put what is alone in a
// line, from the start of the block with style and the content width.
func startOfAloneInLine(style *css.Style, available, width float64, isFirstLine bool) (start float64) {
	if isFirstLine {
		start = style.ResolveTextIndent(available)
	}
	free := available - start - width
	switch {
	case isCenterAligned(style):
		start += free / 2
	case shouldAlignCaretRight(style, true) == (style.GetDirection() == css.DirectionLTR):
		start += free
	}
	return start
}

// isCenterAligned reports whether text-align centers the lines of style.
func isCenterAligned(style *css.Style) bool {
	align, _ := style.Get("text-align")
	return align == "center" || align == "-webkit-center" || align == "-internal-center"
}

// levelAt is the bidi level of an inline without content whose start is at an
// index in bidi: that of what follows, but for the control characters that end
// an inline there or start one.
func (c *inlineContext) levelAt(index int) int {
	isExit := func(char rune) bool { return char == '\u202C' || char == '\u2069' }
	isEnter := func(char rune) bool { return isBidiControl(char) && !isExit(char) }
	paragraphLevel := 0
	switch {
	case index > 0:
		paragraphLevel = c.paragraphLevel[index-1]
	case c.style.GetDirection() == css.DirectionRTL:
		paragraphLevel = 1
	}
	switch {
	case index == len(c.bidi):
		return paragraphLevel
	case isEnter(c.bidi[index]):
		for i := index - 1; i >= 0 && c.bidi[i] != '\n'; i-- {
			if !isEnter(c.bidi[i]) && !isExit(c.bidi[i]) {
				return c.bidiLevels[i]
			}
		}
		return c.paragraphLevel[index]
	case isExit(c.bidi[index]):
		for i := index; i < len(c.bidi); i++ {
			if !isExit(c.bidi[i]) {
				return c.bidiLevels[i]
			}
		}
		return paragraphLevel
	}
	return c.bidiLevels[index]
}

// lineOfEmptyInline returns the line of the inline without content whose start
// is the tag with an index, and the indexes of the leaves in it.
func (l *caretLocator) lineOfEmptyInline(context *inlineContext, tag int) (line *layout.Box, inLine []int) {
	at := context.tags[tag].leaf
	_, wrapped, _ := context.tagsBefore(at)
	if line = context.lineBeside(at, tag >= wrapped); line == nil {
		if at > 0 && context.leaves[at-1].kind == inlineBreak && context.leaves[at-1].line != nil {
			return l.lineAfter(context.leaves[at-1].line, context.style), nil
		}
		return l.lineWithoutLeaves(context, tag), nil
	}
	return line, context.lineOf(line).leaves
}

// isEmptyLine reports whether line has only inlines without content or edges:
// Blink gives those no height (LineInfo::IsEmptyLine,
// InlineLayoutStateStack::AddBoxFragmentPlaceholder,
// core/layout/inline/inline_box_state.cc:494).
func isEmptyLine(line *layout.Box, mode layout.WritingMode) bool {
	return lineRelativeBounds(borderBoxRect(line), mode).Height() == 0
}

// lineWithoutLeaves is the line of the tag with an index, which has only inlines
// without content: layout's if they have edges, or else one that it does not
// make, without a height unless its block is editable
// (InlineLayoutAlgorithm::CreateLine, HasLineIfEmpty).
func (l *caretLocator) lineWithoutLeaves(context *inlineContext, tag int) *layout.Box {
	for _, other := range context.tags {
		if other.leaf == context.tags[tag].leaf {
			if boxes := l.inlineBoxes[other.object.DOMNode]; len(boxes) > 0 && lineBoxOf(boxes[0]) != nil {
				return lineBoxOf(boxes[0])
			}
		}
	}
	// The block it is in, an anonymous one if that has a box, and the box in
	// flow before it there.
	mode := writingModeOf(context.style)
	child, block := context.tags[tag].object, context.tags[tag].object.Parent()
	var previous *layout.Box
	for {
		siblings := block.Children()
		for i := slices.Index(siblings, child) - 1; i >= 0 && previous == nil; i-- {
			if boxes := l.fragments[siblings[i]]; len(boxes) > 0 && !siblings[i].IsFloatingOrOutOfFlowPositioned() {
				previous = boxes[len(boxes)-1]
			}
		}
		if len(l.fragments[block]) > 0 {
			break
		}
		if child, block = block, block.Parent(); block == nil {
			return nil
		}
	}
	box := l.fragments[block][0]
	if line := emptyLineAfter(box, previous); line != nil {
		return line
	}
	outer := scrolledContentRect(box)
	line := lineRelativeBounds(outer, mode)
	line.Size.Height = 0
	if previous != nil {
		line.Origin.Y = marginBoxBottom(previous, outer, mode)
	}
	node := context.container.DOMNode
	isEditableRoot := l.rootEditableElement(node) == node && context.isWholeBlock
	hasOutsideMarker := previous == nil && slices.ContainsFunc(box.Children, isOutsideMarkerBox) // InlineItem::kListMarker
	if isEditableRoot || hasOutsideMarker {
		line.Size.Height = context.style.GetLineHeight()
	}
	return newLineBox(physicalRect(outer, mode, line), context.style, box)
}

// emptyLineAfter is the line without anything in it that layout made in block
// after its child previous, or at its start when that is nil: one of inlines
// that only have edges. Nil if there is none before the next block.
func emptyLineAfter(block, previous *layout.Box) *layout.Box {
	children := block.Children
	if previous != nil {
		children = children[slices.Index(children, previous)+1:]
	}
	for _, child := range children {
		if child.Node == nil && !child.IsLineBox && len(child.Children) > 0 { // an anonymous block
			child = child.Children[0]
		}
		switch {
		case child.IsLineBox && len(child.Children) == 0:
			return child
		case child.IsLineBox || child.LayoutNode != nil && !child.LayoutNode.IsFloatingOrOutOfFlowPositioned() && !isPseudoElement(child.Node):
			return nil
		}
	}
	return nil
}

// isOutsideMarkerBox reports whether box is that of a list marker outside its
// list item: the one of a marker inside is in a line.
func isOutsideMarkerBox(box *layout.Box) bool {
	return box.Node != nil && box.Node.TagName == "::marker" && !box.IsLineBox
}

// newLineBox is a line that layout does not make.
func newLineBox(rect geometry.RectF, style *css.Style, parent *layout.Box) *layout.Box {
	return &layout.Box{X: rect.X(), Y: rect.Y(), Width: rect.Width(), Height: rect.Height(), Style: style, IsLineBox: true, Parent: parent}
}

// scrolledContentRect is the content box of box, where its scroll offset puts
// what is in it.
func scrolledContentRect(box *layout.Box) geometry.RectF {
	rect := contentBoxRect(box)
	dx, dy := layout.ScrolledContentOffset(box.ScrollOffset)
	rect.Origin.X -= dx
	rect.Origin.Y -= dy
	return rect
}

// inlineAncestors returns the inlines that object is in, the outermost first.
func inlineAncestors(object *layout.LayoutInputNode) (inlines []*layout.LayoutInputNode) {
	for parent := object.Parent(); parent != nil && isInlineObject(parent); parent = parent.Parent() {
		inlines = append(inlines, parent)
	}
	slices.Reverse(inlines)
	return inlines
}

// relativeOffset is how far position: relative moves something in the inlines
// path, in the lines of a block with style and the content size size.
func relativeOffset(style *css.Style, size layout.LogicalSize, path []*layout.LayoutInputNode) (sum layout.LogicalOffset) {
	mode := layout.NewWritingDirectionMode(style)
	for _, object := range path {
		sum = sum.Add(layout.ComputeRelativeOffsetForInline(mode, size, object.Style()))
	}
	return sum
}

// baselineOf is where line has the baseline of the last of path, an inline and
// those it is in: that of an item of the line, among inLine, with the
// vertical-align of the inlines that only one of the two is in; or else that of
// the block (InlineLayoutStateStack::ApplyBaselineShift).
func (l *caretLocator) baselineOf(context *inlineContext, path []*layout.LayoutInputNode, line *layout.Box, inLine []int, size layout.LogicalSize) float64 {
	wdm, mode, outer := layout.NewWritingDirectionMode(context.style), writingModeOf(context.style), borderBoxRect(line)
	shifts := func(path []*layout.LayoutInputNode) (sum float64, isInLine bool) { // isInLine: from the line's, not a baseline
		for _, object := range path {
			if align := object.Style().GetVerticalAlign(); align == css.VerticalAlignTop || align == css.VerticalAlignBottom {
				return 0, true
			}
			sum += l.view.BaselineShift(object.Style(), object.Parent().Style(), wdm)
		}
		return sum, false
	}

	bounds := lineRelativeBounds(outer, mode)
	baseline, shared := bounds.Y(), -1
	if !isEmptyLine(line, mode) {
		baseline += l.view.FontHeight(context.style, wdm, true).Ascent
	}
	for _, i := range inLine {
		leaf := context.leaves[i]
		ancestors := inlineAncestors(leaf.object)
		common := 0
		for common < min(len(path), len(ancestors)) && path[common] == ancestors[common] {
			common++
		}
		if leaf.kind == inlineBreak || common <= shared {
			continue
		}
		var ownBaseline float64
		if leaf.kind == inlineAtomic {
			ancestors = append(ancestors, leaf.object)
			ownBaseline = l.atomicBaseline(leaf.box, outer, wdm)
		} else {
			ownBaseline = l.textBaseline(leaf.box, outer, wdm)
		}
		shift, isInLine := shifts(ancestors[common:])
		if isInLine {
			continue
		}
		baseline, shared = ownBaseline-relativeOffset(context.style, size, ancestors).BlockOffset-shift, common
	}

	for _, object := range path[max(shared, 0):] {
		style := object.Style()
		switch metrics := l.view.FontHeight(style, wdm, true); style.GetVerticalAlign() {
		case css.VerticalAlignTop:
			baseline = bounds.Y() + metrics.Ascent
		case css.VerticalAlignBottom:
			baseline = bounds.Bottom() - metrics.Descent
		default:
			baseline += l.view.BaselineShift(style, object.Parent().Style(), wdm)
		}
	}
	return baseline
}

// textBaseline is the baseline of box, a text box in a line with the rect outer
// and the writing direction wdm.
func (l *caretLocator) textBaseline(box *layout.Box, outer geometry.RectF, wdm layout.WritingDirectionMode) float64 {
	return lineRelativeRect(outer, wdm.WM, borderBoxRect(box)).Y() + l.view.FontHeight(box.Style, wdm, false).Ascent
}

// atomicBaseline is the baseline of box, an atomic inline in a line with the
// rect outer: that of the last text in it, or else the end of its margin box.
func (l *caretLocator) atomicBaseline(box *layout.Box, outer geometry.RectF, wdm layout.WritingDirectionMode) float64 {
	var last *layout.Box
	if box.OverflowClipAxes == layout.NoOverflowClip {
		forEachBox(box.Children, func(child *layout.Box) {
			if child.Text != "" {
				last = child
			}
		})
	}
	if last != nil {
		return l.textBaseline(last, outer, wdm)
	}
	return marginBoxBottom(box, outer, wdm.WM)
}

// marginBoxBottom is the block-end of the margin box of box, relative to outer.
func marginBoxBottom(box *layout.Box, outer geometry.RectF, mode layout.WritingMode) float64 {
	return lineRelativeRect(outer, mode, borderBoxRect(box)).Bottom() + lineRelativeEdges(mode, box.Margin).BlockEnd
}

// textIndentOffset mirrors LayoutBlock::TextIndentOffset
// (core/layout/layout_block.cc:234).
func textIndentOffset(box *layout.Box) float64 {
	content := contentBoxRect(box)
	return box.Style.ResolveTextIndent(lineRelativeBounds(content, writingModeOf(box.Style)).Width())
}

// caretRectForEmptyElement is the caret in the first line that a box without
// content, with the border box outer and the given edges, would have. Mirrors
// LayoutBoxModelObject::LocalCaretRectForEmptyElement
// (core/layout/layout_box_model_object.cc:849-965).
func (l *caretLocator) caretRectForEmptyElement(outer geometry.RectF, style *css.Style, textIndent float64, edges ...css.BoxEdge) geometry.RectF {
	mode := writingModeOf(style)
	inset := lineRelativeEdges(mode, edges...)
	x, maxX := inset.InlineStart, lineRelativeBounds(outer, mode).Width()-inset.InlineEnd
	isLTR := style.GetDirection() == css.DirectionLTR
	if !isLTR {
		textIndent = -textIndent
	}
	switch {
	case isCenterAligned(style):
		x = (x + maxX + textIndent) / 2
	case shouldAlignCaretRight(style, false):
		x = maxX - caretWidth
		if !isLTR {
			x += textIndent
		}
	case isLTR:
		x += textIndent
	}
	x = min(x, max(maxX-caretWidth, 0))
	height := l.view.PrimaryFontHeight(style)
	return physicalRect(outer, mode, geometry.NewRectF(x, inset.BlockStart+(style.GetLineHeight()-height)/2, caretWidth, height))
}

// innerEditorCaretRect is the caret at the start of the inner editor of an
// <input> whose box is box: a line in the middle of it. louis14 lays out no
// text in an <input>.
func (l *caretLocator) innerEditorCaretRect(box *layout.Box) geometry.RectF {
	content, mode := contentBoxRect(box), writingModeOf(box.Style)
	rect := lineRelativeBounds(content, mode)
	rect.Origin.Y += (rect.Height() - box.Style.GetLineHeight()) / 2
	return l.caretRectForEmptyElement(physicalRect(content, mode, rect), box.Style, 0)
}

// lineBoxOf is the line box that box is in, or nil.
func lineBoxOf(box *layout.Box) *layout.Box {
	for box != nil && !box.IsLineBox {
		box = box.Parent
	}
	return box
}

// preservesBreaks reports whether style keeps the line breaks of a text
// (ComputedStyle::ShouldPreserveBreaks, core/style/computed_style.h:2337).
func preservesBreaks(style *css.Style) bool {
	return style.GetWhiteSpaceCollapse() != css.WhiteSpaceCollapseCollapse
}

// absoluteSelectionBounds is the rect around what selection selects in the whole
// document: characters and line breaks, as tall as their lines, and images and
// embedded content. Empty when it has none of them, as when it is a caret.
// Mirrors LayoutSelection::AbsoluteSelectionBounds
// (core/editing/layout_selection.cc:1002-1021).
func (l *caretLocator) absoluteSelectionBounds(selection *html.Range, isEmbeddedContent func(*html.Node) bool) geometry.RectF {
	var bounds geometry.RectF
	if selection == nil || (&rangeAccessor{r: selection}).collapsed() || !inOrder(selection) {
		return bounds
	}
	selected := l.selectionLeaves(selection, isEmbeddedContent)
	for i, node := range selected {
		bounds = bounds.Union(l.selectionVisualRect(node, selection, i == 0, i == len(selected)-1))
	}
	left, top := math.Floor(bounds.X()+0.5), math.Floor(bounds.Y()+0.5) // ToPixelSnappedRect
	return geometry.NewRectF(left, top, math.Floor(bounds.Right()+0.5)-left, math.Floor(bounds.Bottom()+0.5)-top)
}

// selectionLeaves returns the nodes in selection that show as selected, in the
// order of the flat tree. Mirrors CalcSelectionRangeAndSetSelectionState
// (core/editing/layout_selection.cc:882) and LayoutObject::CanBeSelectionLeaf
// (core/layout/layout_object.cc:5799).
func (l *caretLocator) selectionLeaves(selection *html.Range, isEmbeddedContent func(*html.Node) bool) (leaves []*html.Node) {
	var nodes []*html.Node // the document's, in order
	first, end := map[*html.Node]int{}, map[*html.Node]int{}
	var visit func(node *html.Node)
	visit = func(node *html.Node) {
		first[node] = len(nodes)
		nodes = append(nodes, node)
		if !node.HasHTMLTagName("select") {
			for _, child := range html.FlatTreeTraversalChildrenOf(node) {
				visit(child)
			}
		}
		end[node] = len(nodes)
	}
	visit(l.root)

	// indexOf is the index of the first node after a boundary, or of the text
	// that it is in.
	indexOf := func(container *html.Node, offset int) int {
		before, isAtChild := container, false
		if container.Type != html.TextNode && offset < len(container.Children) {
			before, isAtChild = container.Children[offset], true
		}
		for node := before; node != nil; node = node.Parent {
			index, ok := first[node]
			switch {
			case !ok: // not in the flat tree: at the node around it
			case node == container && !isAtChild && container.Type != html.TextNode:
				return end[node]
			default:
				return index
			}
		}
		return 0
	}
	from, to := indexOf(selection.StartContainer, selection.StartOffset), indexOf(selection.EndContainer, selection.EndOffset)
	if selection.EndContainer.Type == html.TextNode {
		to++
	}
	for i := from; i < min(to, len(nodes)); i++ {
		node := nodes[i]
		// LayoutMedia is a LayoutImage.
		isImage := html.CreatesLayoutImage(node) || node.HasHTMLTagName("video") || node.HasHTMLTagName("audio")
		if l.isVisible(node) && (isText(node) || isImage || isEmbeddedContent(node)) {
			leaves = append(leaves, node)
		}
	}
	return leaves
}

// selectionVisualRect is the rect of what selection selects of node, one of its
// leaves, the first or the last of them or neither. Mirrors
// SelectionRectForLayoutObject, LayoutText::LocalSelectionVisualRect,
// LayoutReplaced::LocalSelectionVisualRect and
// LayoutSelection::ComputeSelectionStatus (core/editing/layout_selection.cc:983,
// core/layout/layout_text.cc:1081, core/layout/layout_replaced.cc:545,
// core/editing/layout_selection.cc:699).
func (l *caretLocator) selectionVisualRect(node *html.Node, selection *html.Range, isFirst, isLast bool) geometry.RectF {
	inline := l.inline(node)
	if len(inline.offsets) == 0 {
		if boxes := l.fragments[l.objects[node]]; !isText(node) && len(boxes) > 0 {
			return visibleSelectionRect(boxes[0], borderBoxRect(boxes[0]))
		}
		return geometry.RectF{}
	}
	context := inline.context
	leaves := context.leaves[inline.first:inline.end]
	from, to := inline.offsets[0], inline.offsets[len(inline.offsets)-1]
	// A floating ::first-letter is in a block of its own. Blink compares the
	// offset of an end of the selection in its block with the offsets in the
	// block of each item, whichever that is (LayoutSelection::
	// ComputeSelectionStatus, core/editing/layout_selection.cc:699).
	letterEnd := floatingLetterEnd(leaves)
	inBlock := func(offsetInNode int) int {
		offset := inline.offsets[html.UTF16OffsetToByteOffset(node.Text, offsetInNode)]
		if offset >= letterEnd {
			return offset - letterEnd
		}
		return offset
	}
	if isText(node) && isFirst && node == selection.StartContainer {
		from = inBlock(selection.StartOffset)
	}
	if isText(node) && isLast && node == selection.EndContainer {
		to = inBlock(selection.EndOffset)
	}

	first := context.firstLine()
	var bounds, partRect geometry.RectF
	var part *layout.LayoutInputNode // that partRect is of: a ::first-letter is a text of its own
	for i, item := range leaves {
		if item.line == nil {
			continue
		}
		from, to := from, to
		if item.start >= letterEnd {
			from, to = from+letterEnd, to+letterEnd
		}
		isLineBreakSelected := context.isBeforeSoftLineBreak(inline.first+i) && (!isLast || item.end < to)
		rect, ok := l.selectionRectOfItem(context, item, max(from, item.start), min(to, item.end), isLineBreakSelected)
		if !ok {
			continue
		}
		// Blink takes the rects of all the lines from the first fragment of
		// their block.
		dx, dy := first.Parent.X-item.line.Parent.X, first.Parent.Y-item.line.Parent.Y
		rect = geometry.NewRectF(rect.X()+dx, rect.Y()+dy, rect.Width(), rect.Height())
		if item.object != part {
			if part != nil {
				bounds = bounds.Union(visibleSelectionRect(first, partRect))
			}
			part, partRect = item.object, geometry.RectF{}
		}
		partRect = partRect.Union(rect)
	}
	if part != nil {
		bounds = bounds.Union(visibleSelectionRect(first, partRect))
	}
	return bounds
}

// selectionRectOfItem is the rect of what is selected of item, from start to
// end in the text content, and of the soft line break after it if that is. Not
// ok if none of it shows. Mirrors InlineCursor::CurrentLocalSelectionRectForText
// and CurrentLocalSelectionRectForReplaced
// (core/layout/inline/inline_cursor.cc:520, :549).
func (l *caretLocator) selectionRectOfItem(context *inlineContext, item inlineItem, start, end int, isLineBreakSelected bool) (rect geometry.RectF, ok bool) {
	if start >= end {
		return geometry.RectF{}, false // nor its line break, which shows only after selected text
	}
	switch item.kind {
	case inlineText:
		shown, ok := item.text.shown(item.isLineLTR())
		if !ok {
			return geometry.RectF{}, false
		}
		start, end = min(max(start, shown.start()), shown.end()), min(max(end, shown.start()), shown.end())
		var space float64
		if isLineBreakSelected && !context.container.ShouldTruncateOverflowingText() {
			space = l.view.SpaceWidth(item.box.Style) // ExpandedSelectionRectForSoftLineBreakIfNeeded
		}
		return shown.selectionRect(l.view, start, end, space, item.isLineLTR()), true
	case inlineBreak:
		if context.lineOf(item.line).isTruncated {
			return geometry.RectF{}, false
		}
		var space float64
		if !l.isLastBreakInPage(item) {
			space = l.view.SpaceWidth(item.object.Style())
		}
		return context.besideLine(item, l.breakRect(context, item), space), true
	}
	return context.besideLine(item, borderBoxRect(item.box), 0), true
}

// floatingLetterEnd is where the ::first-letter of a text with leaves ends if it
// floats and more of the text follows, and 0 if not.
func floatingLetterEnd(leaves []inlineItem) int {
	end := 0
	for _, leaf := range leaves {
		switch {
		case leaf.line == nil:
		case isFirstLetter(leaf.line.Parent.Node):
			end = leaf.end
		default:
			return end
		}
	}
	return 0
}

// firstLine is the first line that has one of the leaves.
func (c *inlineContext) firstLine() *layout.Box {
	for _, leaf := range c.leaves {
		if leaf.line != nil {
			return leaf.line
		}
	}
	return nil
}

// besideLine is rect, that of item, as tall as the line and with extra at its
// end.
func (c *inlineContext) besideLine(item inlineItem, rect geometry.RectF, extra float64) geometry.RectF {
	line, mode := borderBoxRect(item.line), writingModeOf(c.style)
	return expandToLine(line, mode, lineRelativeRect(line, mode, rect), extra, item.isLineLTR())
}

// expandToLine is rect, which is relative to line, as tall as line and with
// extra at its end. Mirrors ExpandSelectionRectToLineHeight
// (core/layout/inline/inline_cursor.cc:58).
func expandToLine(line geometry.RectF, mode layout.WritingMode, rect geometry.RectF, extra float64, isLineLTR bool) geometry.RectF {
	if !isLineLTR {
		rect.Origin.X -= extra
	}
	bounds := lineRelativeBounds(line, mode)
	top, bottom := min(rect.Y(), bounds.Y()), max(rect.Bottom(), bounds.Bottom())
	return physicalRect(line, mode, geometry.NewRectF(rect.X(), top, rect.Width()+extra, bottom-top))
}

// isBeforeSoftLineBreak reports whether the leaf with an index is the last of
// its line, which ends without a line break: also the last line of a block, but
// for an inline-block. Mirrors InlineCursor::IsBeforeSoftLineBreak and
// IsLastLineInInlineBlock (core/layout/inline/inline_cursor.cc:368, :352).
func (c *inlineContext) isBeforeSoftLineBreak(index int) bool {
	item := c.leaves[index]
	if item.kind == inlineBreak || item.kind == inlineBoundary || item.isLTR() != item.isLineLTR() || c.lineOf(item.line).last != index {
		return false
	}
	isLastLine := !slices.ContainsFunc(c.leaves[index+1:], func(leaf inlineItem) bool { return leaf.line != nil })
	isInlineBlock := isAtomicInlineObject(c.container) && !isFlexOrGrid(c.container) // whose text is in an anonymous block
	return !isLastLine || !c.isWholeBlock || !isInlineBlock
}

// isLastBreakInPage reports whether nothing in the document is after item, a
// line break. Mirrors IsLastBRInPage (core/layout/inline/inline_cursor.cc:82).
func (l *caretLocator) isLastBreakInPage(item inlineItem) bool {
	if !isBreak(item.node) {
		return false
	}
	for object := item.object; object != nil; object = object.Parent() {
		if l.hasNextSibling(object) {
			return false
		}
	}
	return true
}

// visibleSelectionRect is what the boxes around box that clip their overflow
// leave of rect. Mirrors SelectionRectForLayoutObject
// (core/editing/layout_selection.cc:983-1000).
func visibleSelectionRect(box *layout.Box, rect geometry.RectF) geometry.RectF {
	left, top, right, bottom := rect.X(), rect.Y(), rect.Right(), rect.Bottom()
	for p := box.Parent; p != nil && !isViewBox(p); p = p.Parent {
		if p.OverflowClipAxes == layout.NoOverflowClip {
			continue
		}
		clip := insetBorderBoxRect(p, p.Border, p.Scrollbar)
		if p.OverflowClipAxes&layout.OverflowClipX != 0 {
			left, right = max(left, clip.X()), min(right, clip.Right())
		}
		if p.OverflowClipAxes&layout.OverflowClipY != 0 {
			top, bottom = max(top, clip.Y()), min(bottom, clip.Bottom())
		}
	}
	return geometry.NewRectF(left, top, max(right-left, 0), max(bottom-top, 0))
}

// textNodeOf is the text node that box shows, or nil when it is no text box or
// shows generated text. Layout does not record it in ruby (TextNode); there it
// is the first with the box's text in it, which can be the wrong one of two.
func textNodeOf(box *layout.Box) *html.Node {
	if box.Text == "" {
		return nil
	}
	if box.TextNode != nil {
		return box.TextNode
	}
	ruby := box.Node
	for ruby != nil && !ruby.HasHTMLTagName("ruby") {
		ruby = ruby.Parent
	}
	if ruby == nil {
		return nil
	}
	for _, child := range box.Node.Children {
		if child.Type == html.TextNode && strings.Contains(child.Text, box.Text) {
			return child
		}
	}
	return nil
}

// mappedTextBox is a text box with the place of its characters in the text of
// its node: offsets has the byte offset there of each byte of the box's text
// in logical order, a character's first for all of its bytes, and last that of
// the end of the box.
type mappedTextBox struct {
	textBox
	offsets []int
}

func (t mappedTextBox) start() int { return t.offsets[0] }
func (t mappedTextBox) end() int   { return t.offsets[len(t.offsets)-1] }

// before is how much of the box is before offset in its node's text, 0 to 1.
func (t mappedTextBox) before(view *layout.LayoutView, offset int) float64 {
	i, _ := slices.BinarySearch(t.offsets, offset)
	return advanceBefore(view, t.box, i)
}

// shown is the part of the box that shows: all of it, what text-overflow
// leaves of it, or false for nothing.
func (t mappedTextBox) shown(isLineLTR bool) (mappedTextBox, bool) {
	switch {
	case !t.box.IsHiddenForPaint:
		return t, true
	case t.truncated == nil:
		return t, false
	}
	size, offsets := len(t.truncated.Text), t.offsets[:len(t.truncated.Text)+1]
	if isLineLTR != (layout.DirectionFromLevel(t.box.BidiLevel) == layout.DirectionLTR) {
		offsets = t.offsets[len(t.offsets)-1-size:]
	}
	return mappedTextBox{textBox{box: t.truncated}, offsets}, true
}

// selectionRect is the rect of the characters from one offset to another, with
// extra after them, as tall as the line. Mirrors
// InlineCursor::CurrentLocalSelectionRectForText
// (core/layout/inline/inline_cursor.cc:520).
func (t mappedTextBox) selectionRect(view *layout.LayoutView, from, to int, extra float64, isLineLTR bool) geometry.RectF {
	mode, line := t.writingMode(), borderBoxRect(lineBoxOf(t.box))
	rect := lineRelativeRect(line, mode, t.part(t.before(view, from), t.before(view, to)))
	return expandToLine(line, mode, rect, extra, isLineLTR)
}

// part is the part of the box between two places along its line, each the
// fraction of the box before it.
func (t mappedTextBox) part(from, to float64) geometry.RectF {
	if layout.DirectionFromLevel(t.box.BidiLevel) == layout.DirectionRTL {
		from, to = 1-to, 1-from
	}
	mode, outer := t.writingMode(), borderBoxRect(t.box)
	rect := lineRelativeBounds(outer, mode)
	rect.Origin.X, rect.Size.Width = from*rect.Width(), (to-from)*rect.Width()
	return physicalRect(outer, mode, rect)
}

// writingMode is that of the text's line, or horizontal for one that
// text-combine-upright sets upright in a vertical one.
func (t mappedTextBox) writingMode() layout.WritingMode {
	if !t.box.IsVerticalText {
		return layout.WritingModeHorizontalTB
	}
	return writingModeOf(t.box.Style)
}

// laidOutText returns the text that layout takes for node, a text node with
// style: the page's source where its white space is preserved, not Text, in
// which the parser has made each run of white space one space. offsets has the
// place in it of each byte of Text and of its end. Blink's text nodes keep the
// source, so there both are one.
func laidOutText(node *html.Node, style *css.Style) (text string, offsets []int) {
	text = node.Text
	if preservesBreaks(style) && node.RawText != "" {
		text = node.RawText
	}
	isSource := text != node.Text
	offsets = make([]int, 0, len(node.Text)+1)
	at := 0
	for i := range len(node.Text) {
		offsets = append(offsets, at)
		at = min(at+1, len(text))
		if isSource && node.Text[i] == ' ' {
			at = len(text) - len(strings.TrimLeft(text[at:], html.HTMLSpaces))
		}
	}
	return text, append(offsets, len(text))
}

// textBox is a text box, and what text-overflow leaves of it if that is another.
type textBox struct {
	box       *layout.Box
	truncated *layout.Box // nil without one
}

// logicalTextBoxes returns boxes, those that show a text node, in the order of
// its text: layout has those of a line from left to right.
func logicalTextBoxes(boxes []*layout.Box) []textBox {
	texts := make([]textBox, 0, len(boxes))
	for first := 0; first < len(boxes); {
		line, start, maxLevel := lineBoxOf(boxes[first]), len(texts), 0
		end := first
		for ; end < len(boxes) && lineBoxOf(boxes[end]) == line && boxes[end].TextNode == boxes[first].TextNode; end++ {
			box := boxes[end]
			if n := len(texts); n > start && texts[n-1].truncated == nil && texts[n-1].box.IsHiddenForPaint && !box.IsHiddenForPaint {
				// LineTruncator puts it after the one it is of.
				texts[n-1].truncated = box
				continue
			}
			texts = append(texts, textBox{box: box})
			maxLevel = max(maxLevel, box.BidiLevel)
		}
		// The inverse of rule L2 of the bidi algorithm.
		inLine := texts[start:]
		for level := 1; level <= maxLevel; level++ {
			for i := 0; i < len(inLine); i++ {
				from := i
				for i < len(inLine) && inLine[i].box.BidiLevel >= level {
					i++
				}
				slices.Reverse(inLine[from:i])
			}
		}
		first = end
	}
	return texts
}

// mapTextBoxes returns boxes, those that show a text node, with the place of
// each in its text, as laidOutText returns it. Stands in for Blink's
// OffsetMapping (core/layout/inline/offset_mapping.h:118), which louis14 lacks, by
// following the text along the boxes: layout leaves out of them collapsed
// white space, line breaks, soft hyphens and bidi controls, and adds hyphens.
func mapTextBoxes(boxes []*layout.Box, nodeText string) []mappedTextBox {
	texts := make([]mappedTextBox, 0, len(boxes))
	offset := 0
	for _, shown := range logicalTextBoxes(boxes) {
		box := shown.box
		text := box.Text
		if layout.DirectionFromLevel(box.BidiLevel) == layout.DirectionRTL {
			text = layout.ReverseAndMirrorRunes(text)
		}
		keepsBreaks := preservesBreaks(box.Style)
		offsets := make([]int, 0, len(text)+1)
		for _, char := range text {
			var start int
			start, offset = findCharacter(nodeText, offset, char, keepsBreaks)
			for range utf8.RuneLen(char) {
				offsets = append(offsets, start)
			}
		}
		texts = append(texts, mappedTextBox{shown, append(offsets, offset)})
	}
	return texts
}

// isBidiControl reports whether char starts or ends an embedding, an override or
// an isolate.
func isBidiControl(char rune) bool {
	return char >= '\u202A' && char <= '\u202E' || char >= '\u2066' && char <= '\u2069'
}

// findCharacter returns where char, the next character of a text box, starts
// and ends in text, at or after offset. The two are the same for one that
// layout added.
func findCharacter(text string, offset int, char rune, preservesBreaks bool) (start, end int) {
	const softHyphen = '\u00AD'
	isHyphen := char == '-' || char == '\u2010'
	for {
		next, size := utf8.DecodeRuneInString(text[offset:]) // size 0 at the end
		isSpace := strings.ContainsRune(html.HTMLSpaces, next)
		switch {
		case next == char, char == ' ' && isSpace && !(preservesBreaks && next == '\n'), isHyphen && next == softHyphen:
			return offset, offset + size
		case isSpace, next == softHyphen, isBidiControl(next): // left out
			offset += size
		case char == ' ', isHyphen: // added
			return offset, offset
		default: // another by text-transform, or the end of the text
			return offset, offset + size
		}
	}
}

// advanceBefore is how much of the advance of text, a text box, is before the
// byte offset, 0 to 1: that of the clusters before it, each with the spacing
// after it, which the box has none of at its end. A right-to-left box has no
// glyphs (Box.TextShapeResult), so there it is that of the text before.
func advanceBefore(view *layout.LayoutView, text *layout.Box, offset int) float64 {
	if offset == 0 {
		return 0
	}
	var before, total float64
	if layout.DirectionFromLevel(text.BidiLevel) == layout.DirectionRTL {
		logical := layout.ReverseAndMirrorRunes(text.Text)
		total = view.TextWidth(logical, text.Style)
		before = view.TextWidth(logical[:offset], text.Style) + text.Style.GetLetterSpacing()
	} else if text.TextShapeResult != nil {
		letterSpacing, wordSpacing := text.Style.GetLetterSpacing(), text.Style.GetWordSpacing()
		for _, cluster := range text.TextShapeResult.Clusters() {
			total += cluster.Advance + letterSpacing
			if text.Text[cluster.Start] == ' ' {
				total += wordSpacing
			}
			if cluster.End <= offset {
				before = total
			}
		}
		total -= letterSpacing
	}
	if total <= 0 {
		return min(float64(offset)/float64(len(text.Text)), 1)
	}
	return min(before/total, 1)
}
