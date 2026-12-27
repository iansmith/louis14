package render

import (
	"math"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/text"
)

// caretShape is the shape a caret paints in. Mirrors Blink's CaretShape
// (core/layout/inline/caret_rect.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type caretShape int

const (
	caretShapeBar caretShape = iota
	caretShapeBlock
	caretShapeUnderscore
)

// barCaretWidth is LocalFrameView::BarCaretWidth at device scale 1
// (core/frame/local_frame_view.cc:5024-5027 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const barCaretWidth = 1.0

// frameCaret is the caret to paint: the box whose foreground paints it, its
// rect in absolute coordinates, its color and its shape. Mirrors what
// Blink's CaretDisplayItemClient keeps (layout_block_, local_rect_, color_,
// core/editing/caret_display_item_client.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type frameCaret struct {
	block      *layout.Box
	x, y, w, h float64
	color      css.Color
	shape      caretShape
}

// SetFocusedElement supplies the document's focused element, which decides
// whether the caret at a collapsed selection paints (FrameCaret::
// ShouldShowCaret, core/editing/frame_caret.cc:308-337 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) SetFocusedElement(focused *html.Node) {
	r.focusedElement = focused
}

// updateFrameCaret computes the caret for this paint, or none. Blink paints
// the caret whenever FrameCaret::ShouldShowCaret holds; a static snapshot is
// the first frame after focus, when FrameCaret::StartBlinkCaret has made it
// visible (frame_caret.cc:162-184), so caret-animation does not matter here.
func (r *Renderer) updateFrameCaret() {
	r.caret = nil
	sel := r.selectionRange
	if sel == nil || sel.StartContainer != sel.EndContainer || sel.StartOffset != sel.EndOffset {
		return
	}
	if !r.shouldShowCaret(sel) {
		return
	}
	node, offset := canonicalCaretPosition(sel.StartContainer, sel.StartOffset)
	if node.Type == html.TextNode {
		r.caret = r.caretAtTextOffset(node, offset)
	} else {
		r.caret = r.caretInEmptyBlock(node)
	}
}

// shouldShowCaret mirrors FrameCaret::ShouldShowCaret (frame_caret.cc:
// 308-337) for louis14's static document: the caret is in editable content
// and the focused element contains it (FrameSelection::SelectionHasFocus).
// Caret browsing is not supported.
//
// A position in a <textarea> shows its caret while the control itself is
// focused (frame_selection.cc:753-756 @
// feb46ee808abee961e9321277b70b55697d3f8ad), readonly included but not
// disabled (EnclosingCaretNavigableTextControl, editing_utilities.cc:
// 1910-1920 @ feb46ee808abee961e9321277b70b55697d3f8ad). Other text controls
// do not render their value yet.
func (r *Renderer) shouldShowCaret(sel *html.Range) bool {
	if control := sel.TextControl; control != nil {
		return control == r.focusedElement && control.HasHTMLTagName("textarea") &&
			html.SupportsFocus(control, false, false)
	}
	node := sel.StartContainer
	return html.IsEditable(node) && r.focusedElement != nil && r.focusedElement.Contains(node)
}

// selectionCaretShape is the shape of the selection's caret on a node of this style.
// caret-shape applies in editable content; the inner editor of a readonly
// text control is not, and gets a bar (CaretDisplayItemClient::
// UpdateStyleAndLayoutIfNeeded, core/editing/caret_display_item_client.cc:
// 250-257 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *Renderer) selectionCaretShape(style *css.Style) caretShape {
	if control := r.selectionRange.TextControl; control != nil {
		if _, readonly := control.GetAttribute("readonly"); readonly {
			return caretShapeBar
		}
	}
	return caretShapeFromStyle(style)
}

// canonicalCaretPosition resolves a caret position in an element to a text
// position, as VisiblePosition canonicalization does before
// LocalCaretRectOfPosition: the end of the text before the offset, else the
// start of the text after it (core/editing/visible_position.cc,
// MostBackwardCaretPosition / MostForwardCaretPosition @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A position with no text on
// either side stays in its element (an empty block). Stand-in: louis14 has
// no VisiblePosition; this covers a caret beside text and in an empty
// element.
func canonicalCaretPosition(container *html.Node, offset int) (*html.Node, int) {
	if container.Type == html.TextNode {
		return container, html.UTF16OffsetToByteOffset(container.Text, offset)
	}
	if offset > 0 && offset <= len(container.Children) {
		if t := lastTextNode(container.Children[offset-1]); t != nil {
			return t, len(t.Text)
		}
	}
	for _, c := range container.Children[min(offset, len(container.Children)):] {
		if t := firstTextNode(c); t != nil {
			return t, 0
		}
	}
	return container, offset
}

func firstTextNode(n *html.Node) *html.Node {
	if n.Type == html.TextNode {
		return n
	}
	for _, c := range n.Children {
		if t := firstTextNode(c); t != nil {
			return t
		}
	}
	return nil
}

func lastTextNode(n *html.Node) *html.Node {
	if n.Type == html.TextNode {
		return n
	}
	for i := len(n.Children) - 1; i >= 0; i-- {
		if t := lastTextNode(n.Children[i]); t != nil {
			return t
		}
	}
	return nil
}

// caretAtTextOffset returns the caret at byte offset in text node t.
// Mirrors ComputeLocalCaretRectAtTextOffset and
// ComputeLogicalCaretRectAtTextOffset (core/layout/inline/caret_rect.cc:
// 180-290 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), in the text fragment
// layout.ComputeInlineCaretPosition gives. The fragments' ranges are in the
// text as text-transform made it, so the offset goes through the offset map
// of the transform first, and in the fragment back to the start of the
// character the map put it in (characterStart). louis14 lacks an
// OffsetMapping, so collapsed white space shifts the offset.
func (r *Renderer) caretAtTextOffset(t *html.Node, offset int) *frameCaret {
	// The box of the text control, or of the root editable element, holds
	// every text box of its text.
	container := r.selectionRange.TextControl
	if container == nil {
		container = html.RootEditableElementOf(t)
	}
	root := r.nodeBoxIndex[container]
	if root == nil {
		return nil
	}
	textOffset := transformedTextOffset(transformOffsetMap(layoutViewOf(root), t), offset)
	// The DOM's text has its white space collapsed, and the text laid out may
	// keep it: the end of the one is still the end of the other.
	if offset == len(t.Text) {
		textOffset = max(textOffset, layout.LastTextOffset(root, t))
	}
	tb, next := layout.ComputeInlineCaretPosition(root, t, textOffset)
	if tb == nil {
		return nil
	}
	block := caretBlockOf(tb)
	if block == nil {
		return nil
	}

	layer := newPaintLayer(tb)
	fontID := r.fontIDForLayer(layer)
	if fontID < 0 {
		return nil
	}
	shape := r.selectionCaretShape(tb.Style)
	vertical := tb.IsVerticalText
	rtl := layer.isRightToLeft()
	// An offset inside a grapheme is moved to its end: Blink's canonical
	// position is never inside one (InRenderedText, core/editing/
	// visible_units.cc:524-547 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	clusterEnds := text.GraphemeClusterEnds(tb.Text)
	local := adjustOffsetMidCluster(clusterEnds, characterStart(tb.Text, tb.ShownTextOffset(textOffset)), adjustMidClusterToEnd)

	// The caret's inline position, and its block extent: the text
	// fragment's own (cursor_block_size, core/layout/inline/caret_rect.cc:189
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	inlineLen := layer.decorationInlineSize()
	blockStart, blockSize := crossAxisOriginExtent(tb, vertical)
	var caretLeft float64
	switch {
	case local >= len(tb.Text):
		// The end of the text is where the fragment ends, whatever
		// justification or a tab made of its width.
		if !rtl {
			caretLeft = inlineLen
		}
	case local == 0:
		// The start is the fragment's other end, which in right-to-left text
		// is past what justification widened a space by.
		if rtl {
			caretLeft = inlineLen
		}
	case r.shapeResultToDraw(layer) != nil:
		// Between characters the caret is where the glyphs drawn have it
		// (FragmentItem::CaretInlinePositionForOffset, core/layout/inline/
		// fragment_item.cc:1099-1130 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), at the text's text-fit
		// scale. The width of a block or underscore caret, below, is not
		// scaled (characterWidthAtOffset).
		caretLeft = tb.TextFitScale.ScalePosition(tb.TextShapeResult.CaretPositionForOffset(local, clusterEnds))
	default:
		// Text that is drawn as strings.
		caretLeft = tb.TextFitScale.ScalePosition(r.measureTextPart(layer.textPart(0, local), fontID))
		if rtl {
			caretLeft = inlineLen - caretLeft
		}
	}

	inlineSize := barCaretWidth
	inlineOffset := caretLeft - barCaretWidth/2
	if shape != caretShapeBar {
		// ComputeNextCharacterLogicalRect (caret_rect.cc:68-155): the next
		// character's width; past the box's last character, the next text
		// box's first character, else 1ch.
		inlineSize = 0
		if local < len(tb.Text) {
			inlineSize = r.characterWidthAtOffset(layer, local, fontID)
		} else if next != nil && next.Text != "" {
			nextLayer := newPaintLayer(next)
			if nextFont := r.fontIDForLayer(nextLayer); nextFont >= 0 {
				inlineSize = r.characterWidthAtOffset(nextLayer, 0, nextFont)
			}
			blockStart, blockSize = crossAxisOriginExtent(next, vertical)
		}
		if inlineSize == 0 {
			inlineSize = r.measureTextStr("0", fontID, layer.featureInputs())
		}
		inlineOffset = caretLeft
		if rtl {
			inlineOffset = caretLeft - inlineSize
		}
	}
	caretBlockSize := blockSize
	if shape == caretShapeUnderscore {
		caretBlockSize = barCaretWidth
		if !isFlippedLinesWritingMode(tb) {
			blockStart += blockSize - barCaretWidth
		}
	}

	// ComputeLocalCaretRectAtTextOffset rounds the caret's inline position
	// to a pixel, keeping it no further start than its line box
	// (ClampAndRound, caret_rect.cc:58-65, :255-288).
	lineStart := 0.0
	if line := tb.Parent; line != nil {
		switch {
		case !vertical:
			lineStart = line.X - tb.X
		case tb.IsSidewaysLR:
			// The inline axis runs bottom to top.
			lineStart = (tb.Y + tb.Height) - (line.Y + line.Height)
		default:
			lineStart = line.Y - tb.Y
		}
	}
	inlineOffset = math.Round(math.Max(inlineOffset, math.Ceil(lineStart)))

	c := &frameCaret{block: block, shape: shape, color: caretColor(tb.Style, shape)}
	switch {
	case !vertical:
		c.x, c.y, c.w, c.h = tb.X+inlineOffset, blockStart, inlineSize, caretBlockSize
	case tb.IsSidewaysLR:
		// The inline axis runs bottom to top.
		c.x, c.y, c.w, c.h = blockStart, tb.Y+tb.Height-inlineOffset-inlineSize, caretBlockSize, inlineSize
	default:
		c.x, c.y, c.w, c.h = blockStart, tb.Y+inlineOffset, caretBlockSize, inlineSize
	}
	return c
}

// caretInEmptyBlock returns the caret in an empty editable element or
// <textarea>.
// Mirrors LayoutBlock::LocalCaretRect → LocalCaretRectForEmptyElement
// (core/layout/layout_block.cc:508-526, layout_box_model_object.cc:842-971
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), for a block without in-flow
// content (hasInFlowContent). text-indent and ::first-line are not applied.
func (r *Renderer) caretInEmptyBlock(element *html.Node) *frameCaret {
	eb := r.nodeBoxIndex[element]
	if eb == nil || eb.Style == nil || hasInFlowContent(eb) {
		return nil
	}
	layer := newPaintLayer(eb)
	fontID := r.fontIDForLayer(layer)
	if fontID < 0 {
		return nil
	}
	ascent, descent := r.fontAscentAndDescent(layer, layer.FontSize)
	fontHeight := ascent + descent
	shape := r.selectionCaretShape(eb.Style)
	inlineSize := barCaretWidth
	if shape == caretShapeBlock || shape == caretShapeUnderscore {
		inlineSize = r.measureTextStr("0", fontID, layer.featureInputs())
	}
	caretBlockSize := fontHeight
	if shape == caretShapeUnderscore {
		caretBlockSize = barCaretWidth
	}

	vertical := css.IsVerticalWritingMode(eb.Style)
	inlineLen := eb.Width
	inlineStartBP := eb.Border.Left + eb.Padding.Left
	inlineEndBP := eb.Border.Right + eb.Padding.Right
	blockStartBP := eb.Border.Top + eb.Padding.Top
	if vertical {
		inlineLen = eb.Height
		inlineStartBP = eb.Border.Top + eb.Padding.Top
		inlineEndBP = eb.Border.Bottom + eb.Padding.Bottom
		blockStartBP = eb.Border.Left + eb.Padding.Left
	}

	maxX := inlineLen - inlineEndBP
	x := inlineStartBP
	ltr := eb.Style.GetDirection() != css.DirectionRTL
	alignment, _ := eb.Style.Get("text-align")
	switch {
	case alignment == "center" || alignment == "-webkit-center":
		x = (x + maxX) / 2
	case alignment == "right" || alignment == "-webkit-right",
		(alignment == "start" || alignment == "justify" || alignment == "") && !ltr,
		alignment == "end" && ltr:
		x = maxX - inlineSize
	}
	x = math.Min(x, math.Max(maxX-inlineSize, 0))

	lineHeight := eb.Style.GetLineHeight()
	blockOffset := blockStartBP + (lineHeight-fontHeight)/2
	if shape == caretShapeUnderscore {
		blockOffset += fontHeight
	}

	c := &frameCaret{block: eb, shape: shape, color: caretColor(eb.Style, shape)}
	if vertical {
		c.x, c.y, c.w, c.h = eb.X+blockOffset, eb.Y+x, caretBlockSize, inlineSize
	} else {
		c.x, c.y, c.w, c.h = eb.X+x, eb.Y+blockOffset, inlineSize, caretBlockSize
	}
	return c
}

// caretShapeFromStyle mirrors GetCaretShapeFromComputedStyle
// (caret_rect.cc:386-404).
func caretShapeFromStyle(style *css.Style) caretShape {
	if style == nil {
		return caretShapeBar
	}
	switch v, _ := style.Get("caret-shape"); v {
	case "block":
		return caretShapeBlock
	case "underscore":
		return caretShapeUnderscore
	}
	return caretShapeBar
}

// caretColor resolves caret-color on the caret's node (auto is
// currentColor); a block caret with an auto caret-color is drawn at alpha
// 0.5 (CaretDisplayItemClient::UpdateStyleAndLayoutIfNeeded,
// caret_display_item_client.cc:218-261).
func caretColor(style *css.Style, shape caretShape) css.Color {
	c := style.VisitedDependentColor("caret-color")
	if v, ok := style.Get("caret-color"); shape == caretShapeBlock && (!ok || v == "auto") {
		c.A = c.A / 2
	}
	return c
}

// paintFrameCaret paints the caret if layer's box is the caret's block and
// the phase slot matches its shape: a block caret before the block's
// contents (it sits under the character it covers), a bar or underscore
// caret after them. Mirrors BoxFragmentPainter::PaintInternal's
// PaintCaretsIfNeeded calls (core/paint/box_fragment_painter.cc:755-783)
// and CaretDisplayItemClient::PaintCaret (caret_display_item_client.cc:
// 377-398), a pixel-snapped FillRect.
func (r *Renderer) paintFrameCaret(layer *PaintLayer, beforeContents bool) {
	c := r.caret
	if c == nil || layer.Box != c.block || (c.shape == caretShapeBlock) != beforeContents {
		return
	}
	// A character with much negative letter spacing gives the caret a negative
	// inline size, which snaps to 0 (gfx::Size, ui/gfx/geometry/size.h:28-29 @
	// feb46ee808abee961e9321277b70b55697d3f8ad): nothing is painted.
	rect := geometry.ToPixelSnappedRect(toLayoutRect(c.x, c.y, c.w, c.h))
	if rect.Empty() {
		return
	}
	r.setColor(c.color)
	r.dc.DrawRectangle(float64(rect.Min.X), float64(rect.Min.Y), float64(rect.Dx()), float64(rect.Dy()))
	r.dc.Fill()
}

// caretBlockOf returns the block box whose foreground paints a caret in
// text box tb: the nearest ancestor that is neither a line box nor an
// inline box (FrameSelection::GetCaretLayoutBlock, the caret's containing
// LayoutBlock).
func caretBlockOf(tb *layout.Box) *layout.Box {
	for b := tb.Parent; b != nil; b = b.Parent {
		if b.Style == nil || b.Style.GetDisplay() == css.DisplayInline {
			continue
		}
		return b
	}
	return nil
}

// isFlippedLinesWritingMode mirrors blink::IsFlippedLinesWritingMode
// (platform/text/writing_mode.h): lines stack toward the line-over side in
// vertical-lr and sideways-lr.
func isFlippedLinesWritingMode(tb *layout.Box) bool {
	return tb.IsWritingModeVerticalLR || tb.IsSidewaysLR
}

// characterWidthAtOffset is the width of the grapheme cluster at byte offset in
// the text of layer, with the spacing after it, in the font and with the
// letter-spacing of the style, not as text-fit scales them. Mirrors
// ComputeCharacterWidthAtOffset (core/layout/inline/caret_rect.cc:77-87 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) characterWidthAtOffset(layer *PaintLayer, offset int, fontID int32) float64 {
	box := layer.Box
	character := layer.textPart(offset, offset+text.LengthOfGraphemeCluster(box.Text, offset))
	width := r.measureTextPart(character, fontID)
	if divided := box.TextFitScale.StyleLetterSpacing(box.Style) - layer.LetterSpacing; divided != 0 {
		str := character.visualText(character.Box.Text)
		// None after a character of a cursive script.
		if _, spacing := character.spacingOf(str); spacing(0, len(str)) != 0 {
			width += divided
		}
	}
	return width
}
