package render

import (
	"slices"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/layout"
	"louis14/pkg/text"
)

// emphasisMarkMiddles returns where the emphasis marks of the text that info
// and layer paint have their middles: distances along the line from the
// line-left edge of info.box. str is layer's text (drawnText), of the primary
// font fontID.
func (r *Renderer) emphasisMarkMiddles(layer *PaintLayer, info textFragmentPaintInfo, str string, fontID int32) []float64 {
	if info.shapeResult == nil {
		return r.stringEmphasisMarkMiddles(layer, str, fontID)
	}
	s := info.box.Text
	// With a glyph for each character both ways of counting agree.
	is8Bit := info.shapeResult.NumGlyphs() != utf8.RuneCountInString(s) && isTextContent8Bit(info.box)
	return emphasisMarkMiddles(info.shapeResult, s, is8Bit, info.from, info.to)
}

// stringEmphasisMarkMiddles is emphasisMarkMiddles for a text painted as
// strings: the marks are where its strings are drawn.
func (r *Renderer) stringEmphasisMarkMiddles(layer *PaintLayer, str string, fontID int32) (middles []float64) {
	inline := 0.0
	add := func(ch rune, advance, step float64) {
		if canReceiveTextEmphasis(ch) {
			middles = append(middles, inline+advance/2)
		}
		inline += step
	}
	if layer.IsVerticalText && !layer.isSideways() {
		for _, c := range uprightVerticalClusters(layer, str, r.fontOfLayer(layer)) {
			ch, _ := utf8.DecodeRuneInString(c.text)
			add(ch, c.advance, c.advance)
		}
		return middles
	}
	for _, ch := range str {
		advance := r.measureTextStr(string(ch), fontID, layer.featureInputs())
		step := advance
		// Sideways text is drawn without letter- or word-spacing, so the
		// marks are placed without it, or they would drift off the glyphs.
		if !layer.isSideways() {
			step = r.measureSegmentAdvance(string(ch), fontID, layer)
		}
		add(ch, advance, step)
	}
	return middles
}

// isTextContent8Bit reports whether Blink has the text of the inline
// formatting context that the text box tb is in, its InlineNodeData's
// text_content, in 8 bits a character: all of it is Latin-1, and it was not
// segmented by script, orientation or bidi level (InlineNode::
// SegmentScriptRuns, SegmentFontOrientation and SegmentBidiRuns, core/layout/
// inline/inline_node.cc:1246, :1282 and :1323-1335, which call Ensure16Bit).
// An atomic inline and a ruby column put characters into it that are not
// Latin-1 (InlineItemsBuilderTemplate::AppendAtomicInline, core/layout/inline/
// inline_items_builder.cc:1298, and :1594 for the column's isolate); all @
// feb46ee808abee961e9321277b70b55697d3f8ad. A float, an out-of-flow box and a
// list marker outside put none.
//
// no Blink analog: louis14 has all text in UTF-8, so this reads it off the
// lines of the block. A <wbr>, a bidi isolate in left-to-right text and a block
// in an inline are not seen there, though they put such characters in too, and
// neither are the lines of the block in another fragmentainer.
func isTextContent8Bit(tb *layout.Box) bool {
	if !css.IsHorizontalTypographicMode(tb.Style) || !isLatin1LeftToRight(tb) {
		return false
	}
	block := caretBlockOf(tb)
	if block == nil || isRuby(block) || block.Style.GetDirection() == css.DirectionRTL {
		return false
	}
	return !slices.ContainsFunc(block.Children, func(line *layout.Box) bool {
		return line.IsLineBox && !areInlineItems8Bit(line.Children)
	})
}

// areInlineItems8Bit is isTextContent8Bit for the boxes in a line or in an
// inline box.
func areInlineItems8Bit(items []*layout.Box) bool {
	for _, item := range items {
		switch {
		case item.IsEllipsis || item.HyphenOf != nil:
			// Generated after the text was segmented.
		case isTextFragment(item):
			if !isLatin1LeftToRight(item) {
				return false
			}
		case isFloat(item) || isOutOfFlow(item):
		case !isInlineBoxFragment(item) || isRuby(item) || !areInlineItems8Bit(item.Children):
			return false
		}
	}
	return true
}

// isLatin1LeftToRight reports whether the text of the text box tb is all
// Latin-1 and in left-to-right order.
func isLatin1LeftToRight(tb *layout.Box) bool {
	return tb.BidiLevel == 0 && text.Is8Bit(tb.Text)
}

// isRuby reports whether box is of a ruby or of its annotation.
func isRuby(box *layout.Box) bool {
	switch box.Style.GetDisplay() {
	case css.DisplayRuby, css.DisplayBlockRuby, css.DisplayRubyText:
		return true
	}
	return false
}
