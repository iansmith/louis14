package js

import (
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
	"louis14/pkg/layout"
)

// CSSOM View's client attributes (Element.clientLeft, clientTop, clientWidth,
// clientHeight), mirroring Element::clientLeft … clientHeight
// (core/dom/element.cc:2537-2750 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Each brings layout up to date
// and reads 0 for an element without a LayoutBox. Not ported: the
// effective-zoom adjustment (louis14 does not model CSS zoom), and the
// viewport's size for a document element without a box (display: none), which
// reads 0.

// clientInt is Element.clientLeft, clientTop, clientWidth or clientHeight.
func (e *elementAccessor) clientInt(name string) int {
	boxes, box := e.offsetLayout()
	if !isLayoutBox(box) {
		box = nil
	}
	var x, y float64
	switch name {
	case "clientLeft", "clientTop":
		if box != nil {
			x, y, _, _ = physicalClientRect(box)
		}
	default:
		x, y = e.clientSize(boxes, box)
	}
	v := x
	if name == "clientTop" || name == "clientHeight" {
		v = y
	}
	return int(layoutunit.FromFloat64Round(v).Round())
}

// clientSize is the size Element::clientWidth and clientHeight round: the
// viewport's less its scrollbars for the viewport's scroll element, a table's
// whole border box, and else the client rect's.
func (e *elementAccessor) clientSize(boxes map[*html.Node]*layout.Box, box *layout.Box) (width, height float64) {
	if root := e.viewportScrollElementRoot(); root != nil {
		if rootBox := boxes[root]; rootBox != nil {
			if view := rootBox.LayoutNode.LayoutView(); view != nil {
				// LayoutView::GetLayoutSize(kExcludeScrollbars)
				// (layout_view.cc:806-827 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): gutters are not
				// scrollbars.
				size, bars := view.Size(), view.ComputeScrollbars(layout.ExcludeScrollbarGutter)
				return max(0, size.Width-bars.Left-bars.Right), max(0, size.Height-bars.Top-bars.Bottom)
			}
		}
	}
	switch {
	case box == nil:
		return 0, 0
	case box.LayoutNode.IsTable():
		width, height, _ = stitchedSize(box)
		return width, height
	}
	_, _, width, height = physicalClientRect(box)
	return width, height
}

// viewportScrollElementRoot returns the document element of the element's
// document when the element is that document's viewport scroll element, and
// else nil: the document element, in quirks mode the body (Element::
// IsViewportScrollElement, element.cc:2654-2659 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (e *elementAccessor) viewportScrollElementRoot() *html.Node {
	doc := e.ctx.documentOf(e.node)
	root := documentElement(doc.Root)
	scroller := root
	if doc.InQuirksMode() {
		scroller = documentBody(root)
	}
	if e.node != scroller {
		return nil
	}
	return root
}

// documentBody is Document::body (core/dom/document.cc:4047 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for the document element root:
// its first body or frameset child.
func documentBody(root *html.Node) *html.Node {
	if root == nil || root.TagName != "html" {
		return nil
	}
	for _, c := range root.Children {
		if c.Type == html.ElementNode && (c.TagName == "body" || c.TagName == "frameset") {
			return c
		}
	}
	return nil
}

// isLayoutBox reports whether an element's box is a LayoutBox: not an inline
// box (LayoutObject::IsBox, core/layout/layout_object.h:841 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isLayoutBox(box *layout.Box) bool {
	return box != nil && box.LayoutNode != nil && !layout.IsLayoutInline(box.Style, box.Node)
}

// physicalClientRect mirrors Element::PhysicalClientRect (element.cc:
// 2550-2571 @ feb46ee808abee961e9321277b70b55697d3f8ad), relative to the
// border box: the padding box less the scrollbars (LayoutBox::
// PhysicalPaddingBoxRect, layout_box.cc:3879-3882 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and for a text field, which clips
// its text at the content box in the inline axis, the content box's extent in
// that axis.
func physicalClientRect(box *layout.Box) (left, top, width, height float64) {
	w, h, end := stitchedSize(box)
	border, bar := box.Border, box.Scrollbar
	// The block-end edge of a box split over fragmentainers is that of its
	// last fragment that is not overflow only (FragmentForEdge, layout_box.cc:
	// 482-504 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if end != nil && end.BoxData != nil {
		switch wm := end.WritingDirection; {
		case wm.IsHorizontal():
			border.Bottom, bar.Bottom = end.BoxData.Border.Bottom, end.BoxData.Scrollbar.Bottom
		case wm.IsFlippedBlocks():
			border.Left, bar.Left = end.BoxData.Border.Left, end.BoxData.Scrollbar.Left
		default:
			border.Right, bar.Right = end.BoxData.Border.Right, end.BoxData.Scrollbar.Right
		}
	}
	left, top = border.Left+bar.Left, border.Top+bar.Top
	right, bottom := border.Right+bar.Right, border.Bottom+bar.Bottom
	if node := box.Node; node.TagName == "input" && html.IsTextControl(node) {
		if layout.NewWritingDirectionMode(box.Style).IsHorizontal() {
			left, right = left+box.Padding.Left, right+box.Padding.Right
		} else {
			top, bottom = top+box.Padding.Top, bottom+box.Padding.Bottom
		}
	}
	return left, top, max(0, w-left-right), max(0, h-top-bottom)
}

// stitchedSize is the border-box size of a box as one piece
// (LayoutBox::StitchedSize, layout_box.cc:3760-3827 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): split over fragmentainers, the
// inline size of its first fragment and the block sizes consumed up to end,
// its last fragment that is not overflow only. end is nil for a box in one
// piece. Unlike layout.BoxTotalBlockSize, which mirrors another Blink
// function, this finds that fragment by its break token, not its block size.
func stitchedSize(box *layout.Box) (width, height float64, end *layout.PhysicalFragment) {
	results := box.LayoutNode.GetLayoutResults()
	if len(results) < 2 {
		return box.Width, box.Height, nil
	}
	first := results[0].Fragment
	width, height = first.Size.Width.Float64(), first.Size.Height.Float64()
	horizontal := first.WritingDirection.IsHorizontal()
	var consumed float64
	for _, r := range results {
		end = r.Fragment
		if horizontal {
			height = consumed + r.Fragment.Size.Height.Float64()
		} else {
			width = consumed + r.Fragment.Size.Width.Float64()
		}
		// A fragment past the box's block end holds only its overflow.
		if r.BreakToken == nil || r.BreakToken.IsAtBlockEnd {
			break
		}
		consumed = r.BreakToken.ConsumedBlockSize.Float64()
	}
	return width, height, end
}
