package layout

import (
	"slices"
	"strings"

	"louis14/pkg/cc/input"
	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
)

// Line numbers without a file are of core/page/scrolling/snap_coordinator.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// snapProximityRatio is the part of the snapport a scroll may be moved by to
// snap with the strictness proximity (kProximityRatio, :42).
const snapProximityRatio = 1.0 / 3.0

// flipSnapAlignment swaps start and end (AdjustForRtlWritingMode, :44-52).
func flipSnapAlignment(align input.SnapAlignment) input.SnapAlignment {
	switch align {
	case input.SnapAlignmentStart:
		return input.SnapAlignmentEnd
	case input.SnapAlignmentEnd:
		return input.SnapAlignmentStart
	}
	return align
}

// physicalSnapType returns style's scroll-snap-type with its axis physical
// (GetPhysicalSnapType, :56-76).
func physicalSnapType(style *css.Style, wdm WritingDirectionMode) input.ScrollSnapType {
	snapType := style.GetScrollSnapType()
	switch {
	case snapType.Axis == input.SnapAxisInline && wdm.IsHorizontal(),
		snapType.Axis == input.SnapAxisBlock && !wdm.IsHorizontal():
		snapType.Axis = input.SnapAxisX
	case snapType.Axis == input.SnapAxisInline, snapType.Axis == input.SnapAxisBlock:
		snapType.Axis = input.SnapAxisY
	}
	return snapType
}

// newSnapContainerData returns the snap data of the scroll container a, nil
// if it does not snap. old is its data before this layout, or nil: an area
// snapped to stays so while it exists. Mirrors
// SnapCoordinator::UpdateSnapContainerData (:81-222).
func (a *PaintLayerScrollableArea) newSnapContainerData(old *input.SnapContainerData) *input.SnapContainerData {
	style, wdm := a.fragment.Style, a.fragment.WritingDirection
	snapType := physicalSnapType(style, wdm)
	if !snapType.Snaps {
		return nil
	}
	data := input.NewSnapContainerData(snapType)
	minimum, maximum := a.MinimumScrollOffset(), a.MaximumScrollOffset()
	data.MaxPosition = geometry.PointF{X: maximum.X - minimum.X, Y: maximum.Y - minimum.Y}

	snapport := a.overflowClipRect()
	padding := style.ScrollPadding()
	// The range of a scroll-padding calc() is not negative.
	resolve := func(length css.Length, extent geometry.LayoutUnit) geometry.LayoutUnit {
		return layoutunit.Max(layoutunit.Zero, length.MinimumValueForLength(extent))
	}
	snapport = snapport.Contract(geometry.PhysicalBoxStrut{
		Top:    resolve(padding.Top, snapport.Size.Height),
		Right:  resolve(padding.Right, snapport.Size.Width),
		Bottom: resolve(padding.Bottom, snapport.Size.Height),
		Left:   resolve(padding.Left, snapport.Size.Width),
	})
	data.Rect = clampedRectF(snapport)
	data.HasHorizontalWritingMode = wdm.IsHorizontal()
	if snapType.Strictness == input.SnapStrictnessProximity {
		data.ProximityRange = geometry.PointF{
			X: layoutunit.FromFloat64Trunc(snapport.Size.WidthF64() * snapProximityRatio).Float64(),
			Y: layoutunit.FromFloat64Trunc(snapport.Size.HeightF64() * snapProximityRatio).Float64(),
		}
	}

	var oldTargets input.TargetSnapAreaElementIDs
	if old != nil {
		oldTargets = old.TargetSnapAreaElementIDs
	}
	areas := a.collectSnapAreas()
	for i, area := range areas {
		area.index = i
		areaData := a.calculateSnapAreaData(area)
		if area.parent != nil {
			areaData.ParentSnapAreaOffset = i - area.parent.index
		}
		if oldTargets.X == areaData.ElementID {
			data.TargetSnapAreaElementIDs.X = oldTargets.X
		}
		if oldTargets.Y == areaData.ElementID {
			data.TargetSnapAreaElementIDs.Y = oldTargets.Y
		}
		data.SnapAreaList = append(data.SnapAreaList, areaData)
	}
	return data
}

// overflowClipRect returns the scrollport: the padding box less the
// scrollbars, in the border box (LayoutBox::OverflowClipRect).
func (a *PaintLayerScrollableArea) overflowClipRect() geometry.PhysicalRect {
	border, scrollbar := a.borderScrollbarOutsets()
	return geometry.PhysicalRect{
		Offset: geometry.PhysicalOffsetFromF64Round(border.Left+scrollbar.Left, border.Top+scrollbar.Top),
		Size:   geometry.PhysicalSizeFromF64Round(a.clientWidth, a.clientHeight),
	}
}

// snapArea is a box or a ::column pseudo-element with a scroll-snap-align
// below a scroll container. Mirrors SnapArea (core/layout/snap_area.h @
// feb46ee808abee961e9321277b70b55697d3f8ad); a scroll container takes both
// axes of its areas, as with SingleAxisScrollContainersForScrollSnap off,
// Chrome's default.
type snapArea struct {
	style *css.Style
	// elementID is the identity of the area's element, the same after another
	// layout.
	elementID      input.ElementID
	hasFocusWithin bool
	// domIndex is the place of the area's box in flat tree order, for a
	// ::column that of its multicol container.
	domIndex int
	// rect bounds the border boxes of the area's fragments, less those of 0 by
	// 0, in the scroll container's border box at its minimum scroll offset. It
	// is the zero rect if there are none.
	rect geometry.PhysicalRect
	// lastFragment is the last fragment of the area's box, nil for a ::column.
	lastFragment *PhysicalFragment
	// parent is the nearest snap area around this one in the container.
	parent *snapArea
	// index is the area's place in the container's SnapAreaList.
	index int
}

// snapAreaCollector collects the snap areas of a scroll container: the boxes
// and columns for which it is the nearest scroll container among their
// containing blocks. Blink's fragments carry their areas up as they are built
// and SnapCoordinator then maps each to the container; louis14 walks the
// container's fragments once they are complete, first for the geometry, then
// for the order of the areas.
type snapAreaCollector struct {
	// boxAreas maps each box that is a snap area to its area.
	boxAreas map[*LayoutInputNode]*snapArea
	// toContainer maps the border box of the first fragment of an element that
	// can have columns to the container's.
	toContainer map[*LayoutInputNode]geometry.AffineTransform
}

// collectSnapAreas returns the snap areas of the scroll container, in the
// order Blink's fragments carry them.
func (a *PaintLayerScrollableArea) collectSnapAreas() []*snapArea {
	c := snapAreaCollector{
		boxAreas:    map[*LayoutInputNode]*snapArea{},
		toContainer: map[*LayoutInputNode]geometry.AffineTransform{},
	}
	c.mapBoxes(a.fragment, geometry.Translate(a.scrollOriginX, a.scrollOriginY))
	return c.propagateSnapAreas(a.fragment)
}

// mayHoldSnapAreas reports whether there can be snap areas of the document
// below l: a frame's document has its own scroll containers.
func (l ChildLink) mayHoldSnapAreas() bool {
	return l.Fragment != nil && !l.Fragment.LayoutNode.IsDocumentElement()
}

// mapBoxes fills in c for the boxes in f, whose border box toContainer maps
// to the container's. The boxes are mapped as LayoutBox::QuadsInAncestor does
// with kIgnoreScrollOffset (:338-343), with the limits of
// transformForChildFragment. A sticky box is where it is without sticking:
// louis14 moves it once fragments are boxes.
func (c *snapAreaCollector) mapBoxes(f *PhysicalFragment, toContainer geometry.AffineTransform) {
	if f.IsMulticolContainer || f.IsFieldsetContainer {
		box := layoutBoxOfElement(f.LayoutNode)
		if _, ok := c.toContainer[box]; !ok {
			c.toContainer[box] = toContainer
		}
	}
	contentOrigin := f.contentOrigin()
	for _, link := range f.Children {
		if !link.mayHoldSnapAreas() {
			continue
		}
		child := link.Fragment
		offset := contentOrigin.Add(link.Offset)
		childToContainer := toContainer.Compose(geometry.Translate(offset.LeftF64(), offset.TopF64()))
		if child.IsCSSBox() {
			if transform, ok := transformForChildFragment(child); ok {
				childToContainer = childToContainer.Compose(transform)
			}
		}
		if child.isSnapArea() {
			area := c.boxAreas[child.LayoutNode]
			if area == nil {
				node := child.LayoutNode.DOMNode
				area = &snapArea{
					style:          child.Style,
					elementID:      snapElementID(node),
					hasFocusWithin: node.HasFocusWithin,
					domIndex:       child.LayoutNode.DOMIndex,
				}
				c.boxAreas[child.LayoutNode] = area
			}
			area.uniteRect(geometry.PhysicalRect{Size: child.Size}, childToContainer)
			area.lastFragment = child
		}
		if !child.IsScrollContainer() {
			c.mapBoxes(child, childToContainer)
		}
	}
}

// uniteRect adds rect, which toContainer maps to the container's border box,
// to the area's rect (:363-366).
func (area *snapArea) uniteRect(rect geometry.PhysicalRect, toContainer geometry.AffineTransform) {
	// Not AffineTransform.MapRect, which unlike Blink's drops the other side
	// of a box without a width or a height.
	mapped := toContainer.ToTransform().MapRect(rect.ToRectF())
	area.rect = area.rect.UniteIfNonZero(geometry.PhysicalRectEnclosingRect(mapped))
}

// propagateSnapAreas returns the snap areas in f, each with its parent.
// Mirrors FragmentBuilder::PropagateSnapAreas and AddSnapAreaForColumn
// (core/layout/fragment_builder.cc:243-320 @
// feb46ee808abee961e9321277b70b55697d3f8ad) for the children of f.
func (c *snapAreaCollector) propagateSnapAreas(f *PhysicalFragment) []*snapArea {
	var areas []*snapArea
	for _, link := range f.Children {
		if !link.mayHoldSnapAreas() {
			continue
		}
		child := link.Fragment
		var childAreas []*snapArea
		if !child.IsScrollContainer() {
			childAreas = c.propagateSnapAreas(child)
		}
		// A box is an area once, with its last fragment.
		if own := c.boxAreas[child.LayoutNode]; own != nil && own.lastFragment == child {
			for _, area := range childAreas {
				if area.parent == nil {
					area.parent = own
				}
			}
			childAreas = slices.Insert(childAreas, 0, own)
		}
		if len(childAreas) > 0 {
			areas = slices.Insert(areas, snapAreaInsertionPosition(areas, childAreas[0]), childAreas...)
		}
		if column := child.columnPseudo; column != nil && column.style.GetScrollSnapAlign() != (input.ScrollSnapAlign{}) {
			areas = append(areas, c.newColumnSnapArea(column))
		}
	}
	return areas
}

// snapAreaInsertionPosition returns the place of area among areas in flat
// tree order: the end for a ::column, which has no box (get_insertion_pos in
// PropagateSnapAreas).
func snapAreaInsertionPosition(areas []*snapArea, area *snapArea) int {
	if area.lastFragment == nil {
		return len(areas)
	}
	for i := len(areas); i >= 1; i-- {
		if areas[i-1].domIndex < area.domIndex {
			return i
		}
	}
	return 0
}

// newColumnSnapArea returns the snap area of column (:344-361).
func (c *snapAreaCollector) newColumnSnapArea(column *columnPseudoElement) *snapArea {
	area := &snapArea{
		style:     column.style,
		elementID: pseudoElementID{parent: column.multicol.DOMNode, name: "::column", index: column.index},
		domIndex:  column.multicol.DOMIndex,
	}
	area.uniteRect(column.rect, c.toContainer[column.multicol])
	return area
}

// isSnapArea reports whether f is a box a scroll may snap to: one with a
// scroll-snap-align that is no inline box. Mirrors
// PhysicalFragment::IsSnapArea (core/layout/physical_fragment.h:219-223 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (f *PhysicalFragment) isSnapArea() bool {
	return f.IsCSSBox() && f.Node != nil && f.Style != nil &&
		f.LayoutNode != nil && !f.LayoutNode.IsAnonymous() && !f.IsInlineBox() &&
		f.Style.GetScrollSnapAlign() != input.ScrollSnapAlign{}
}

// calculateSnapAreaData mirrors SnapCoordinator::CalculateSnapAreaData
// (:325-397).
func (a *PaintLayerScrollableArea) calculateSnapAreaData(area *snapArea) input.SnapAreaData {
	margin := area.style.ScrollMarginStrut()
	rect := area.rect.ExpandEdges(margin.Top, margin.Right, margin.Bottom, margin.Left)
	return input.SnapAreaData{
		ScrollSnapAlign: physicalSnapAlign(area.style, a.fragment, rect.Size),
		Rect:            clampedRectF(rect),
		SnapStop:        area.style.ScrollSnapStop(),
		HasFocusWithin:  area.hasFocusWithin,
		ElementID:       area.elementID,
	}
}

// clampedRectF returns r as a RectF, a negative size being 0 as in gfx::SizeF
// (ui/gfx/geometry/size_f.h:30-31 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// A negative scroll-margin or a large scroll-padding can give one.
func clampedRectF(r geometry.PhysicalRect) geometry.RectF {
	rect := r.ToRectF()
	rect.Size.Width, rect.Size.Height = max(0, rect.Size.Width), max(0, rect.Size.Height)
	return rect
}

// physicalSnapAlign returns the scroll-snap-align of an area with areaStyle
// and areaSize: Inline on the x axis and Block on the y axis, start being
// left or top. The container's writing mode decides the axes and the sides,
// but an area larger than the container has its own sides. Mirrors
// GetPhysicalAlignment (:277-322).
func physicalSnapAlign(areaStyle *css.Style, container *PhysicalFragment, areaSize geometry.PhysicalSize) input.ScrollSnapAlign {
	align, wdm := areaStyle.GetScrollSnapAlign(), container.WritingDirection
	areaWDM := NewWritingDirectionMode(areaStyle)
	flipX, flipY := hasLeftOverflow(wdm), hasTopOverflow(wdm)
	if areaSize.WidthF64() > container.Size.WidthF64() {
		flipX = hasLeftOverflow(areaWDM)
	}
	if areaSize.HeightF64() > container.Size.HeightF64() {
		flipY = hasTopOverflow(areaWDM)
	}
	if !wdm.IsHorizontal() {
		align.Inline, align.Block = align.Block, align.Inline
	}
	if flipX {
		align.Inline = flipSnapAlignment(align.Inline)
	}
	if flipY {
		align.Block = flipSnapAlignment(align.Block)
	}
	return align
}

// pseudoElementID identifies a pseudo-element, whose node every layout
// creates anew.
type pseudoElementID struct {
	parent *html.Node
	name   string
	// index tells the ::column pseudo-elements of an element apart.
	index int
}

// isPseudoElementNode reports whether node is one that the layout tree builder
// made for the box of a pseudo-element.
func isPseudoElementNode(node *html.Node) bool {
	return strings.HasPrefix(node.TagName, "::")
}

// snapElementID returns the identity of node as a snap area, the same after
// another layout. Mirrors CompositorElementIdFromDOMNodeId.
func snapElementID(node *html.Node) input.ElementID {
	if isPseudoElementNode(node) {
		return pseudoElementID{parent: node.Parent, name: node.TagName}
	}
	return node
}

// snapAfterLayout brings the snap data on the container's node up to date
// and, if it changed, scrolls box to the snap position. Mirrors
// LocalFrameView::ExecutePendingSnapUpdates
// (core/frame/local_frame_view.cc:6024), which every forced layout ends with
// (Document::UpdateStyleAndLayout, core/dom/document.cc:3222), and
// ScrollableArea::SnapAfterLayout (core/scroll/scrollable_area.cc:1282 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (a *PaintLayerScrollableArea) snapAfterLayout(box *Box) {
	node := a.fragment.Node
	if node == nil {
		return
	}
	old, data := node.SnapContainerData, a.newSnapContainerData(node.SnapContainerData)
	node.SnapContainerData = data
	if data == nil {
		return
	}
	updateFocusDataForSnapAreas(old, data)
	if data.Equal(old) {
		return
	}
	position := box.ScrollOffsetToPosition(box.ScrollOffset)
	if offset, ok := box.SnapOffsetAndSetTarget(input.CreateForTargetElement(position)); ok {
		box.ScrollOffset = offset
		node.ScrollOffset = offset
	}
}

// updateFocusDataForSnapAreas gives the areas of old, a container's data
// before a layout or nil, the focus of those of data, its data now, so that a
// change of the focus alone is no change of the data. Blink does so as the
// focus changes (PaintLayerScrollableArea::UpdateFocusDataForSnapAreas,
// core/paint/paint_layer_scrollable_area.cc:2068-2093, from
// Element::SetHasFocusWithinUpToAncestor, core/dom/element.cc:9455 @
// feb46ee808abee961e9321277b70b55697d3f8ad). If the areas are not the same
// ones the data differs anyway.
func updateFocusDataForSnapAreas(old, data *input.SnapContainerData) {
	if old == nil || len(old.SnapAreaList) != len(data.SnapAreaList) {
		return
	}
	for i := range old.SnapAreaList {
		old.SnapAreaList[i].HasFocusWithin = data.SnapAreaList[i].HasFocusWithin
	}
}

// updateSnapContainers brings doc.SnapContainers up to date after a layout
// with boxes, and clears the snap data of a node that has no scroll container
// in it: Blink's data is the scrollable area's, which ends with the
// LayoutObject or its overflow clip (PaintLayer::UpdateScrollableArea,
// core/paint/paint_layer.cc:907 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func updateSnapContainers(doc *html.Document, boxes map[*html.Node]*Box) {
	for _, node := range doc.SnapContainers {
		if box := boxes[node]; box == nil || !box.IsScrollContainer() {
			node.SnapContainerData = nil
		}
	}
	doc.SnapContainers = nil
	for node := range boxes {
		if node.SnapContainerData != nil {
			doc.SnapContainers = append(doc.SnapContainers, node)
		}
	}
}

// SnapOffsetAndSetTarget returns the scroll offset strategy snaps the box
// to, and records what it snaps to. ok is false if it does not snap. Mirrors
// PaintLayerScrollableArea::GetSnapPositionAndSetTarget
// (core/paint/paint_layer_scrollable_area.cc:2124 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The offset is one a scrollable
// area stores: in range and whole pixels.
func (b *Box) SnapOffsetAndSetTarget(strategy input.SnapSelectionStrategy) (offset html.ScrollOffset, ok bool) {
	if b.Node == nil {
		return html.ScrollOffset{}, false
	}
	data := b.Node.SnapContainerData
	if data == nil || len(data.SnapAreaList) == 0 {
		return html.ScrollOffset{}, false
	}
	snap := data.FindSnapPosition(strategy)
	data.TargetSnapAreaElementIDs = snap.TargetElementIDs
	if !snap.Found {
		return html.ScrollOffset{}, false
	}
	return b.ClampAndRoundScrollOffset(b.scrollPositionToOffset(snap.Position)), true
}
