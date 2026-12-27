package render

import (
	"louis14/pkg/layout"
	"louis14/pkg/text"
)

// textFragmentPaintInfo is a text fragment, or a part of one, to paint: a
// range of the characters of the fragment's shape result
// (TextFragmentPaintInfo, platform/fonts/text_fragment_paint_info.h:17-39 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Every part and every shadow of a
// fragment is painted from its one result, from the fragment's one origin, so
// a glyph is at the same place in all of them.
type textFragmentPaintInfo struct {
	// box is the one whose origin the glyphs are placed from: the whole
	// fragment's, but for a part painted as strings.
	box *layout.Box
	// shapeResult is nil for a fragment that is painted as strings
	// (shapeResultToDraw). A part of it is a text of its own then, that of
	// its layer (highlightPainter.rangeLayer) and with that layer's box
	// (highlightPainter.drawRange), and from and to say nothing.
	shapeResult *text.ShapeResultView
	// from and to are the range to paint.
	from, to int
}

// textFragmentPaintInfo returns the paint info of the whole of layer's text
// fragment.
func (r *Renderer) textFragmentPaintInfo(layer *PaintLayer) textFragmentPaintInfo {
	return textFragmentPaintInfo{box: layer.Box, shapeResult: r.shapeResultToDraw(layer), to: len(layer.Box.Text)}
}

// slice returns the info of the characters from from to to
// (TextFragmentPaintInfo::Slice, platform/fonts/text_fragment_paint_info.h:20 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A glyph is in the slice that has
// the first of its characters.
func (info textFragmentPaintInfo) slice(from, to int) textFragmentPaintInfo {
	info.from, info.to = from, to
	return info
}

// sliceWithPartialGlyphs is the slice from from to to with every glyph that
// has a character in it, for a caller that clips it to the characters
// (ShapeResultView::ExpandRangeToIncludePartialGlyphs,
// platform/fonts/shaping/shape_result_view.cc:799-807 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (info textFragmentPaintInfo) sliceWithPartialGlyphs(from, to int) textFragmentPaintInfo {
	if info.shapeResult != nil {
		from, to = info.shapeResult.ExpandRangeToIncludePartialGlyphs(from, to)
	}
	return info.slice(from, to)
}
