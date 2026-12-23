package js

import (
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
	if (right <= left || bottom <= top) && !scrollport.IsEmpty() {
		// Clipped away entirely: the outer scrollers show where it is.
		return rect
	}
	return geometry.NewRectF(left, top, max(right-left, 0), max(bottom-top, 0))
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

// isBlockLevel reports whether box is an element's box that is not in a line
// with what is beside it, one blockified included.
func isBlockLevel(box *layout.Box) bool {
	return box != nil && box.Style != nil && box.Style.GetDisplay() != css.DisplayInline &&
		!box.Style.IsAtomicInlineDisplay() && !layout.IsLayoutInline(box.Style, box.Node)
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

// scrollTargetOf returns node's scroll target in a layout, or false when node
// has no layout object. Mirrors LayoutObject::EnclosingBox and
// Node::BoundingBoxForScrollIntoView (core/dom/node.cc:1414-1420).
func scrollTargetOf(boxes map[*html.Node]*layout.Box, node *html.Node) (scrollTarget, bool) {
	var container *layout.Box
	for n := node; n != nil && container == nil; n = html.LayoutTreeBuilderTraversalParent(n) {
		if b := boxes[n]; b != nil && b.LayoutNode != nil && !layout.IsLayoutInline(b.Style, n) {
			container = b
		}
	}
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
	target.rect = outlineRect(fragments, node)
	if target.rect.IsEmpty() {
		target.rect.Origin.X, target.rect.Origin.Y = anchorPhysicalLocation(boxes, fragments, object)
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
// OutlineRects(kIncludeBlockInkOverflow)
// (LayoutInline::AbsoluteBoundingBoxRectHandlingEmptyInline,
// core/layout/layout_inline.cc:544-555), which leaves out-of-flow boxes, and
// what a box that clips its overflow holds, out.
func outlineRect(containers []*layout.Box, node *html.Node) geometry.RectF {
	var rect geometry.RectF
	var walk func(parent *layout.Box, inside bool)
	walk = func(parent *layout.Box, inside bool) {
		for _, child := range parent.Children {
			if child.Position == css.PositionAbsolute || child.Position == css.PositionFixed {
				continue
			}
			childInside := inside || isLayoutDescendant(child.Node, node)
			if childInside && !inside && child.LayoutNode != nil && child.Style.IsFloating() {
				continue // a float is not among the inline's items
			}
			if childInside && child.Node != nil {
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

// anchorPhysicalLocation is where object, an inline with no rects, is, in
// page coordinates: where the layout object after it is; with none after it,
// where the inline it ends is, else at the start of the block it is in.
// Mirrors LayoutInline::AnchorPhysicalLocation
// (core/layout/layout_inline.cc:521-542). A <br> has no box in louis14, so an
// inline before one is taken to be at the start of the block.
func anchorPhysicalLocation(boxes map[*html.Node]*layout.Box, containers []*layout.Box, object *layout.LayoutInputNode) (x, y float64) {
	if texts := textBoxesOf(containers, object.DOMNode); len(texts) > 0 {
		return texts[0].X, texts[0].Y
	}
	parent := object.Parent()
	if next := nextLayoutObject(object); next != nil {
		switch box := boxes[next.DOMNode]; {
		case next.IsText():
			if texts := textBoxesOf(containers, next.DOMNode); len(texts) > 0 {
				return texts[0].X, texts[0].Y
			}
		case isInlineObject(next):
			return anchorPhysicalLocation(boxes, containers, next)
		case box != nil:
			return box.X, box.Y
		}
	} else if isInlineObject(parent) {
		return anchorPhysicalLocation(boxes, containers, parent)
	}
	return containingBlockOrigin(containers[0], parent)
}

// isInlineObject reports whether object is a LayoutInline.
func isInlineObject(object *layout.LayoutInputNode) bool {
	return object != nil && !object.IsAnonymous() && !object.IsText() && layout.IsLayoutInline(object.Style(), object.DOMNode)
}

// nextLayoutObject is the layout object after object, text included
// (LayoutObject::NextSibling), or nil.
func nextLayoutObject(object *layout.LayoutInputNode) *layout.LayoutInputNode {
	if object.Parent() == nil {
		return nil
	}
	siblings := object.Parent().Children()
	if i := slices.Index(siblings, object) + 1; i < len(siblings) {
		return siblings[i]
	}
	return nil
}

// containingBlockOrigin is the scrolled origin of the block container that
// object, or the nearest block around it, makes: container's box, or that of
// an anonymous block in it. An anonymous block's box does not name its layout
// object, so it is found by its place among container's.
func containingBlockOrigin(container *layout.Box, object *layout.LayoutInputNode) (x, y float64) {
	for isInlineObject(object) {
		object = object.Parent()
	}
	if object != nil && object.IsAnonymous() && object.Parent() == container.LayoutNode {
		index := 0
		for _, sibling := range container.LayoutNode.Children() {
			if sibling == object {
				break
			}
			if sibling.IsAnonymous() {
				index++
			}
		}
		for _, child := range container.Children {
			if child.Node != nil || child.LayoutNode != nil || child.IsLineBox {
				continue
			}
			if index == 0 {
				return child.X, child.Y
			}
			index--
		}
	}
	dx, dy := layout.ScrolledContentOffset(container.ScrollOffset)
	return container.X - dx, container.Y - dy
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
	box, rect := selectionRectToScroll(boxes, target, element, ctx.doc.Selection)
	scrollRectToVisible(boxes, box, rect, params)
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

// selectionRectToScroll is the rect to reveal for selection in element, whose
// scroll target is target, and the box to scroll from: around the characters
// and images of a range, else the caret at its start. Mirrors
// FrameSelection::ComputeRectToScroll (core/editing/frame_selection.cc:
// 1426-1438).
func selectionRectToScroll(boxes map[*html.Node]*layout.Box, target scrollTarget, element *html.Node, selection *html.Range) (*layout.Box, geometry.RectF) {
	box, rect := caretRect(boxes, target, element, selection)
	if bounds := selectionBounds(target.fragments, selection); !bounds.IsEmpty() {
		rect = bounds
	}
	return box, rect
}

// caretRect is the rect of the caret at the start of selection, or at the
// start of element, whose scroll target is target, when the selection is
// outside it, and the box the caret is in. Stands in for
// FrameSelection::AbsoluteCaretBounds and, for a place in an element, the
// canonicalization of a VisiblePosition: the caret is beside the text or box
// next to it. The caret pkg/render paints has a simpler stand-in,
// canonicalCaretPosition, which looks at text only and goes to the end of the
// block before where this goes to the start of the one after.
func caretRect(boxes map[*html.Node]*layout.Box, target scrollTarget, element *html.Node, selection *html.Range) (*layout.Box, geometry.RectF) {
	node, offset := element, 0
	if selection != nil && isLayoutDescendant(selection.StartContainer, element) {
		node, offset = selection.StartContainer, selection.StartOffset
	}
	if node.Type == html.TextNode {
		if box, rect := caretInText(target.fragments, node, html.UTF16OffsetToByteOffset(node.Text, offset)); box != nil {
			return box, rect
		}
		node, offset = node.Parent, node.IndexInParent() // collapsed white space
	}
	for ; node != nil; node, offset = node.Parent, node.IndexInParent() {
		offset = min(offset, len(node.Children))
		// The end of what is before on the same line, else the start of what
		// is after, else the end of what is before.
		if offset > 0 && !isBlockLevel(boxes[node.Children[offset-1]]) {
			if box, rect := caretAtEdge(boxes, target.fragments, node.Children[offset-1], true); box != nil {
				return box, rect
			}
		}
		for _, child := range node.Children[offset:] {
			if box, rect := caretAtEdge(boxes, target.fragments, child, false); box != nil {
				return box, rect
			}
		}
		for _, child := range slices.Backward(node.Children[:offset]) {
			if box, rect := caretAtEdge(boxes, target.fragments, child, true); box != nil {
				return box, rect
			}
		}
		if node == element {
			break
		}
		if box := boxes[node]; isBlockLevel(box) {
			return box, caretInEmptyBlock(contentBoxRect(box), box.Style)
		}
	}

	line := target.rect
	if target.isBox {
		line = contentBoxRect(target.box)
	}
	if element.TagName == "input" && !css.IsVerticalWritingMode(target.style) {
		line.Origin.Y += (line.Height() - target.style.GetLineHeight()) / 2 // the inner editor is centered
	}
	return target.box, caretInEmptyBlock(line, target.style)
}

// caretWidth is the caret's size along the line.
const caretWidth = 1

// caretAtEdge is the caret at the start, or the end, of node, in one of
// containers, and the box it is in: beside node's text or, without any, its
// box; nil when it has neither.
func caretAtEdge(boxes map[*html.Node]*layout.Box, containers []*layout.Box, node *html.Node, end bool) (*layout.Box, geometry.RectF) {
	texts := textBoxesOf(containers, node)
	edge, at := 0.0, 0
	if end {
		edge, at = 1, len(texts)-1
	}
	if len(texts) > 0 {
		return texts[at].Parent, caretBeside(texts[at], edge)
	}
	box := boxes[node]
	switch {
	case box == nil || box.Parent == nil || layout.IsLayoutInline(box.Style, node):
		return nil, geometry.RectF{}
	case isBlockLevel(box) && len(box.Children) == 0 && !html.IsReplacedElement(node):
		return box, caretInEmptyBlock(contentBoxRect(box), box.Style)
	}
	return box.Parent, caretBeside(box, edge)
}

// caretBeside is the caret in box, a text box or an atomic one, with the
// fraction before of it before the caret. It is as tall as the box.
func caretBeside(box *layout.Box, before float64) geometry.RectF {
	rect := inlinePart(box, before, before)
	if box.IsVerticalText {
		rect.Size.Height = caretWidth
	} else {
		rect.Size.Width = caretWidth
	}
	return rect
}

// inlinePart is the part of box, a text box or an atomic one, between two
// places along its line, each the fraction of the box before it.
func inlinePart(box *layout.Box, from, to float64) geometry.RectF {
	if layout.DirectionFromLevel(box.BidiLevel) == layout.DirectionRTL {
		from, to = 1-to, 1-from
	}
	if box.IsVerticalText {
		return geometry.NewRectF(box.X, box.Y+from*box.Height, box.Width, (to-from)*box.Height)
	}
	return geometry.NewRectF(box.X+from*box.Width, box.Y, (to-from)*box.Width, box.Height)
}

// caretInEmptyBlock is the caret at the start of the first line of a block
// with the given content rect and style (LocalCaretRectForEmptyElement).
func caretInEmptyBlock(content geometry.RectF, style *css.Style) geometry.RectF {
	if css.IsVerticalWritingMode(style) {
		return geometry.NewRectF(content.X(), content.Y(), style.GetLineHeight(), caretWidth)
	}
	return geometry.NewRectF(content.X(), content.Y(), caretWidth, style.GetLineHeight())
}

// caretInText is the caret at the byte offset in node, a text node, and the
// box it is in; nil when no text box of containers shows node. Between two
// lines that nothing separates it is in the second.
func caretInText(containers []*layout.Box, node *html.Node, offset int) (*layout.Box, geometry.RectF) {
	texts := mapTextBoxes(textBoxesOf(containers, node), node)
	if len(texts) == 0 {
		return nil, geometry.RectF{}
	}
	text := texts[0]
	for _, next := range texts[1:] {
		if next.start() <= offset {
			text = next
		}
	}
	// An empty line has no text box: it is as many lines away from this one
	// as there are line breaks in between.
	lines := 0
	switch {
	case !preservesBreaks(text.box.Style):
	case offset < text.start():
		lines = -strings.Count(node.Text[offset:text.start()], "\n")
	case offset > text.end():
		lines = strings.Count(node.Text[text.end():offset], "\n")
	}
	if line := lineFrom(text.box, lines); lines != 0 && line != nil {
		return line, caretInEmptyBlock(borderBoxRect(line), text.box.Style)
	}
	return text.box.Parent, caretBeside(text.box, text.before(offset))
}

// lineFrom is the line box that many lines after the one text is in, or nil.
func lineFrom(text *layout.Box, lines int) *layout.Box {
	line := lineBoxOf(text)
	if line == nil || line.Parent == nil {
		return nil
	}
	siblings := line.Parent.Children
	if i := slices.Index(siblings, line) + lines; i >= 0 && i < len(siblings) && siblings[i].IsLineBox {
		return siblings[i]
	}
	return nil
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

// selectionBounds is the rect around the part of selection that containers
// show: its characters, as tall as their lines, and its replaced elements.
// Empty when it has none of either, as when it is a caret. Mirrors
// LayoutSelection::AbsoluteSelectionBounds
// (core/editing/layout_selection.cc:1002-1021).
func selectionBounds(containers []*layout.Box, selection *html.Range) geometry.RectF {
	var bounds geometry.RectF
	if selection == nil || (&rangeAccessor{r: selection}).collapsed() || !inOrder(selection) {
		return bounds
	}
	root, start := boundaryPath(selection.StartContainer, selection.StartOffset)
	_, end := boundaryPath(selection.EndContainer, selection.EndOffset)
	selected := func(node *html.Node) bool { // in part at least
		nodeRoot, path := boundaryPath(node, 0)
		return nodeRoot == root && slices.Compare(path, end) < 0 && (node == selection.StartContainer || slices.Compare(start, path) <= 0)
	}

	var nodes []*html.Node // the text nodes of texts, in order
	texts := map[*html.Node][]*layout.Box{}
	forEachBox(containers, func(box *layout.Box) {
		switch node := box.TextNode; {
		case box.Text != "" && node != nil:
			if texts[node] == nil {
				nodes = append(nodes, node)
			}
			texts[node] = append(texts[node], box)
		case box.Node != nil && html.IsReplacedElement(box.Node) && selected(box.Node):
			bounds = bounds.Union(borderBoxRect(box))
		}
	})
	for _, node := range nodes {
		if !selected(node) {
			continue
		}
		from, to := 0, len(node.Text)
		if node == selection.StartContainer {
			from = html.UTF16OffsetToByteOffset(node.Text, selection.StartOffset)
		}
		if node == selection.EndContainer {
			to = html.UTF16OffsetToByteOffset(node.Text, selection.EndOffset)
		}
		for _, text := range mapTextBoxes(texts[node], node) {
			bounds = bounds.Union(text.selectionRect(from, to))
		}
	}
	return bounds
}

// textBoxesOf returns the text boxes in containers, in order, that show text
// of node, a text node or an element.
func textBoxesOf(containers []*layout.Box, node *html.Node) (texts []*layout.Box) {
	forEachBox(containers, func(box *layout.Box) {
		if box.Text != "" && box.TextNode != nil && isLayoutDescendant(box.TextNode, node) {
			texts = append(texts, box)
		}
	})
	return texts
}

// mappedTextBox is a text box with the place of its characters in the text of
// its node: offsets has the byte offset there of each byte of the box's text
// in logical order, a character's first for all of its bytes, and last that of
// the end of the box.
type mappedTextBox struct {
	box     *layout.Box
	offsets []int
}

func (t mappedTextBox) start() int { return t.offsets[0] }
func (t mappedTextBox) end() int   { return t.offsets[len(t.offsets)-1] }

// before is how much of the box is before offset in its node's text, 0 to 1.
func (t mappedTextBox) before(offset int) float64 {
	i, _ := slices.BinarySearch(t.offsets, offset)
	return advanceBefore(t.box, i)
}

// selectionRect is the rect of the characters from one offset in the node's
// text to another, as tall as the line: empty without any. Mirrors
// InlineCursor::CurrentLocalSelectionRectForText.
func (t mappedTextBox) selectionRect(from, to int) geometry.RectF {
	if from >= t.end() || to <= t.start() {
		return geometry.RectF{}
	}
	rect := inlinePart(t.box, t.before(from), t.before(to))
	line := lineBoxOf(t.box)
	switch {
	case rect.IsEmpty() || line == nil:
		return rect
	case t.box.IsVerticalText:
		return rect.Union(geometry.NewRectF(line.X, rect.Y(), line.Width, rect.Height()))
	}
	return rect.Union(geometry.NewRectF(rect.X(), line.Y, rect.Width(), line.Height))
}

// mapTextBoxes returns boxes, those that show node, a text node, with the
// place of each in its text. Stands in for Blink's
// OffsetMapping (core/layout/inline/offset_mapping.h), which louis14 lacks, by
// following the text along the boxes: layout leaves out of them collapsed
// white space, line breaks and soft hyphens, and adds hyphens.
func mapTextBoxes(boxes []*layout.Box, node *html.Node) []mappedTextBox {
	var texts []mappedTextBox
	offset := 0
	for _, box := range boxes {
		if len(texts) > 0 && offset == len(node.Text) {
			break // the part of a truncated text that is left, a second time
		}
		text := box.Text
		if layout.DirectionFromLevel(box.BidiLevel) == layout.DirectionRTL {
			text = layout.ReverseAndMirrorRunes(text)
		}
		offsets := make([]int, 0, len(text)+1)
		for _, char := range text {
			var start int
			start, offset = findCharacter(node.Text, offset, char, preservesBreaks(box.Style))
			for range utf8.RuneLen(char) {
				offsets = append(offsets, start)
			}
		}
		texts = append(texts, mappedTextBox{box, append(offsets, offset)})
	}
	return texts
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
		case isSpace, next == softHyphen: // left out
			offset += size
		case char == ' ', isHyphen: // added
			return offset, offset
		default: // another by text-transform, or the end of the text
			return offset, offset + size
		}
	}
}

// advanceBefore is how much of the advance of text, a text box, is before the
// byte offset, 0 to 1: that of the clusters before it. A right-to-left box
// has no glyphs (Box.TextShapeResult), so there all characters count as
// equally wide.
func advanceBefore(text *layout.Box, offset int) float64 {
	var before, total float64
	if text.TextShapeResult != nil {
		for _, cluster := range text.TextShapeResult.Clusters() {
			total += cluster.Advance
			if cluster.End <= offset {
				before += cluster.Advance
			}
		}
	}
	if total <= 0 {
		return min(float64(offset)/float64(len(text.Text)), 1)
	}
	return before / total
}
