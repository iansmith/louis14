package layout

import (
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/text"

	"github.com/go-text/typesetting/language"
)

// This file is the part of Blink's InlineNode that segments the text of an
// inline formatting context and shapes it, before any line is broken: each
// text item gets the glyphs of its characters, shaped together with those of
// the items beside it. Mirrors core/layout/inline/inline_node.cc. The line
// numbers below are of
// feb46ee808abee961e9321277b70b55697d3f8ad and, after a slash, of
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. Offsets are bytes.

// zeroWidthNonJoiner is uchar::kZeroWidthNonJoiner, which
// InlineNode::ShapeText looks for (:1644/:1656).
const zeroWidthNonJoiner = "\u200C"

// ensureItemsShaped segments and shapes the text of data, the items of bla's
// node from collectInlineItems, unless that is done already: the end of
// InlineNode::PrepareLayout. Blink has the results before it breaks a line.
// Here the line breaker shapes the text it measures itself, and making them for
// every layout would cost about 5% of it for nothing; collectInlineItems is to
// call this once the line breaker reads them.
func (bla *BlockLayoutAlgorithm) ensureItemsShaped(data *InlineItemsData) {
	if data.shaped {
		return
	}
	data.shaped = true
	data.segmentText()
	data.shapeTextIncludingFirstLine(bla.node, bla.ctx.FontConfig)
}

// segmentText finds where the script, the orientation or the choice of fonts
// change in the text of data, whose items have their bidi levels already
// (InlineNode::SegmentText, :1203/:1213, after its SegmentBidiRuns).
func (data *InlineItemsData) segmentText() {
	data.segmentScriptRuns()
	data.segmentItemsFontOrientation()
	if data.segments != nil {
		data.segments.ComputeItemIndex(data.Items)
	}
}

// segmentScriptRuns segments the text by script and emoji. The orientation is
// segmented apart, because it may vary by item (InlineNode::SegmentScriptRuns,
// :1213/:1223).
func (data *InlineItemsData) segmentScriptRuns() {
	content := data.TextContent
	if content == "" {
		return
	}
	if !data.hasNonORC16BitCharacters() && !data.isBidiEnabled() {
		data.setSegmentData(segmentData{script: language.Latin})
		return
	}
	segmenter := text.NewRunSegmenter(content, css.FontOrientationHorizontal)
	first, _ := segmenter.Consume()
	if first.End == len(content) {
		data.setSegmentData(newSegmentData(first))
		return
	}
	data.segments = &InlineItemSegments{}
	data.segments.ComputeSegments(segmenter, first)
}

// setSegmentData gives every text item d (InlineItem::SetSegmentData,
// inline_item.cc:187 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (data *InlineItemsData) setSegmentData(d segmentData) {
	for _, item := range data.Items {
		if item.Type == InlineItemText {
			item.segmentData = d
		}
	}
}

// hasNonORC16BitCharacters reports whether the text has a character that is
// not Latin-1, U+FFFC not counted (InlineNodeData::HasNonOrc16BitCharacters,
// inline_node_data.h:23 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (data *InlineItemsData) hasNonORC16BitCharacters() bool {
	return strings.ContainsFunc(data.TextContent, func(c rune) bool {
		return c > unicode.MaxLatin1 && c != objectReplacementCharacter
	})
}

// isBidiEnabled reports whether any of the text is not left to right at the
// lowest level (InlineNodeData::is_bidi_enabled_, inline_node_data.h:76 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which Blink sets from the text and
// the styles before it resolves the levels).
func (data *InlineItemsData) isBidiEnabled() bool {
	for _, item := range data.Items {
		if item.BidiLevel != 0 {
			return true
		}
	}
	return false
}

// segmentItemsFontOrientation gives the characters of the items in mixed
// vertical text their orientation (InlineNode::SegmentFontOrientation,
// :1279/:1289). segmentFontOrientation, which has Blink's name, does this for
// the text of one fragment, to paint it.
func (data *InlineItemsData) segmentItemsFontOrientation() {
	if data.ContainerStyle == nil || css.IsHorizontalTypographicMode(data.ContainerStyle) {
		return
	}
	segment := 0
	for _, item := range data.Items {
		if !item.hasCharactersToShape() || item.Style == nil || item.Style.ComputeFontOrientation() != css.FontOrientationVerticalMixed {
			continue
		}
		if data.segments == nil {
			data.segments = &InlineItemSegments{segments: []inlineItemSegment{{len(data.TextContent), item.segmentData}}}
		}
		segment = data.segments.AppendMixedFontOrientation(data.TextContent, item.StartOffset, item.EndOffset, segment)
	}
}

// hasCharactersToShape reports whether item is a text item with characters.
func (item *InlineItem) hasCharactersToShape() bool {
	return item.Type == InlineItemText && item.StartOffset < item.EndOffset
}

// shapeTextIncludingFirstLine shapes the text items of node's data, and those
// of its first line if they differ (InlineNode::ShapeTextIncludingFirstLine,
// :1857/:1887).
func (data *InlineItemsData) shapeTextIncludingFirstLine(node *LayoutInputNode, fonts text.FontConfig) {
	data.shapeText(fonts)
	data.shapeTextForFirstLineIfNeeded(node, fonts)
}

// itemShaper shapes ranges of the text of an InlineItemsData. It is the part
// of Blink's ReusingTextShaper (:205/:205) that shapes; results of an earlier
// layout are not reused, and there is no NGShapeCache.
type itemShaper struct {
	data   *InlineItemsData
	shaper *text.HarfBuzzShaper
	fonts  text.FontConfig
	// styleFonts is the Font of each style, which a ComputedStyle holds.
	styleFonts map[*css.Style]styleFont
}

// styleFont is a Font and the part of its FontDescription that a shaper
// takes.
type styleFont struct {
	font        *text.Font
	description text.FontDescription
}

func (s *itemShaper) fontOf(style *css.Style) styleFont {
	f, ok := s.styleFonts[style]
	if !ok {
		f.font = resolveFont(style, s.fonts)
		f.description.Size, _, _, _, _ = fontPropsFromStyle(style)
		if style != nil {
			f.description.Features = text.GetFontFeatures(style)
			f.description.Orientation = style.ComputeFontOrientation()
		}
		s.styleFonts[style] = f
	}
	return f
}

// shape shapes the characters from the start of the item at index to before
// end with that item's font, direction and segments, in the context of the
// whole text (ReusingTextShaper::Reshape, :298/:298).
func (s *itemShaper) shape(index, end int) *text.ShapeResult {
	item := s.data.Items[index]
	f := s.fontOf(item.Style)
	direction := geometry.Direction(item.Direction())
	if segments := s.data.segments; segments != nil {
		return segments.ShapeText(s.shaper, f.font, f.description, direction, item.StartOffset, end, index)
	}
	return s.shaper.ShapeSegments(f.font, f.description, direction, item.StartOffset, end,
		[]text.RunSegmenterRange{item.segmentData.toRunSegmenterRange(item.StartOffset, end)})
}

// shapeText sets the TextShapeResult of each text item, nil where it has no
// characters: the transform of a first line can take them away. The items that
// nothing between them keeps apart are shaped as one text, so that letters
// kern and join over the tags of inline boxes, and the result is then cut to
// the items (InlineNode::ShapeText, :1541/:1551).
//
// Not here: reusing the results of an earlier layout, the options of Han
// kerning, text-autospace, and the spaces that stand for a symbol marker.
func (data *InlineItemsData) shapeText(fonts text.FontConfig) {
	shaper := itemShaper{
		data: data, shaper: text.NewHarfBuzzShaper(data.TextContent), fonts: fonts,
		styleFonts: map[*css.Style]styleFont{},
	}
	for _, item := range data.Items {
		item.TextShapeResult = nil
	}
	var ranges []text.ShapeRange
	for index := 0; index < len(data.Items); {
		start := data.Items[index]
		if !start.hasCharactersToShape() {
			index++
			continue
		}
		endIndex, endOffset := data.endOfTextShapedWith(index)
		result := shaper.shape(index, endOffset)
		// Blink adds letter-spacing and word-spacing to the result here
		// (ShapeResult::ApplySpacing, :1716-1726). In louis14 the results are
		// without spacing, which the line breaker adds as it measures.

		if endOffset == start.EndOffset {
			start.TextShapeResult = result
			index++
			continue
		}
		// A glyph of characters of two items, a ligature, goes to the item
		// with the first of them.
		ranges = ranges[:0]
		for ; index < endIndex; index++ {
			if item := data.Items[index]; item.hasCharactersToShape() {
				item.TextShapeResult = text.CreateEmptyShapeResult(result)
				ranges = append(ranges, text.ShapeRange{Start: item.StartOffset, End: item.EndOffset, Target: item.TextShapeResult})
			}
		}
		result.CopyRanges(ranges)
	}
}

// endOfTextShapedWith returns the index after the last item, and the offset
// after the last character, that are shaped as one with the text item at
// index: the scan for "an item that should trigger a shaping break" of
// InlineNode::ShapeText (:1623-1660/:1635-1672).
func (data *InlineItemsData) endOfTextShapedWith(index int) (endIndex, endOffset int) {
	start := data.Items[index]
	endOffset = start.EndOffset
	for endIndex = index + 1; endIndex < len(data.Items); endIndex++ {
		// Blink has the bidi control as an item, which ends the scan as any
		// item that is no text or tag does (:1657-1659/:1669-1671).
		if data.Items[endIndex-1].bidiControlAfter {
			return endIndex, endOffset
		}
		item := data.Items[endIndex]
		switch item.Type {
		case InlineItemText:
			if !item.hasCharactersToShape() {
				continue
			}
			if shouldBreakShapingBeforeText(item, start) {
				return endIndex, endOffset
			}
			// A U+200C that starts an item keeps its neighbours from kerning,
			// which HarfBuzz does not see to. Where white space is preserved,
			// Blink starts an item at every one (InlineItemsBuilder::
			// AppendPreserveWhitespace, inline_items_builder.cc:1134 @
			// feb46ee8, :1129 @ a9f50e52); CollectInlines does not.
			if strings.HasPrefix(data.TextContent[item.StartOffset:item.EndOffset], zeroWidthNonJoiner) {
				return endIndex, endOffset
			}
			endOffset = item.EndOffset
		case InlineItemOpenTag:
			if data.shouldBreakShapingBeforeBox(item) {
				return endIndex, endOffset
			}
		case InlineItemCloseTag:
			if data.shouldBreakShapingAfterBox(item) {
				return endIndex, endOffset
			}
		default:
			// A control character, an atomic inline, a float, an
			// out-of-flow box, a ruby column.
			return endIndex, endOffset
		}
	}
	return endIndex, endOffset
}

// shouldBreakShapingBeforeText reports whether item, a text item, is not
// shaped with start and the items between them (ShouldBreakShapingBeforeText,
// :472/:472).
//
// The bidi levels are compared as canMergeShapingContext does, where Blink
// compares only their directions.
func shouldBreakShapingBeforeText(item, start *InlineItem) bool {
	return item.BidiLevel != start.BidiLevel || item.segmentData != start.segmentData ||
		!equalFont(item.Style, start.Style)
}

// equalFont reports whether text in the two styles can be shaped as one
// (Font::operator==, platform/fonts/font.cc:79 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). canMergeShapingContext compares
// most of what Blink's Font has. It is stricter than Blink in that it compares
// the direction property, which is no part of a Font.
func equalFont(a, b *css.Style) bool {
	return a == b || canMergeShapingContext(&InlineItem{Style: a}, &InlineItem{Style: b}) && equalRestOfFontDescription(a, b)
}

// equalRestOfFontDescription compares what of Blink's FontDescription
// canMergeShapingContext leaves out (FontDescription::operator==, platform/
// fonts/font_description.cc:136-157 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In Chrome 159 a difference in any
// of those compared here ends the kerning of "A<span>V</span>". Not compared,
// so that a difference in them does not:
//
//   - font-palette, text-rendering and -webkit-font-smoothing, until pkg/css
//     inherits them. A Style has them only where they are set, so the text of
//     a block that sets one would differ from that of the boxes in it.
//   - whether the size came from a keyword and from which, which a Style does
//     not tell.
func equalRestOfFontDescription(a, b *css.Style) bool {
	return a.ComputeFontOrientation() == b.ComputeFontOrientation() &&
		a.GetFontSynthesis() == b.GetFontSynthesis() &&
		a.GetFontSizeAdjust() == b.GetFontSizeAdjust() &&
		a.GetFontOpticalSizing() == b.GetFontOpticalSizing() &&
		a.GetTextSpacingTrim() == b.GetTextSpacingTrim() &&
		a.GetFontLanguageOverride() == b.GetFontLanguageOverride() &&
		a.GetFontVariantAlternates() == b.GetFontVariantAlternates() &&
		slices.Equal(a.GetFontVariationSettings(), b.GetFontVariationSettings())
}

// shouldBreakShapingBeforeBox reports whether the start edge of an inline
// box, whose open tag item is, keeps the text on its sides apart
// (ShouldBreakShapingBeforeBox, :494/:494).
func (data *InlineItemsData) shouldBreakShapingBeforeBox(item *InlineItem) bool {
	return data.shouldBreakShapingAtBoxEdge(item, true)
}

// shouldBreakShapingAfterBox is shouldBreakShapingBeforeBox for the end edge
// and the close tag (ShouldBreakShapingAfterBox, :512/:512).
func (data *InlineItemsData) shouldBreakShapingAfterBox(item *InlineItem) bool {
	return data.shouldBreakShapingAtBoxEdge(item, false)
}

func (data *InlineItemsData) shouldBreakShapingAtBoxEdge(item *InlineItem, isStart bool) bool {
	style := item.Style
	if style == nil {
		return false
	}
	// https://drafts.csswg.org/css-text-3/#boundary-shaping. Blink asks
	// whether the lengths are zero, so a percentage is not, whatever it is
	// of: percentageBase is so large that only a tiny one rounds to zero.
	const percentageBase = 1 << 20
	return style.GetVerticalAlign() != css.VerticalAlignBaseline ||
		!isInlineBoxEdgeEmpty(style, NewWritingDirectionMode(data.ContainerStyle).WM, percentageBase, isStart)
}

// shapeTextForFirstLineIfNeeded makes firstLineItems, the items with the
// styles of node's ::first-line and, if that changes the font or the text,
// shaped again (InlineNode::ShapeTextForFirstLineIfNeeded, :1787/:1799).
func (data *InlineItemsData) shapeTextForFirstLineIfNeeded(node *LayoutInputNode, fonts text.FontConfig) {
	blockStyle := data.ContainerStyle
	firstLineStyle := mergeFirstLineStyle(blockStyle, node.FirstLineStyle, fonts)
	if firstLineStyle == blockStyle {
		return
	}

	first := &InlineItemsData{
		TextContent:    data.TextContent,
		ContainerStyle: firstLineStyle,
		IsTextCombine:  data.IsTextCombine,
		segments:       data.segments,
	}
	if firstLineStyle.GetTextTransform() != blockStyle.GetTextTransform() {
		// As in Blink, the transform is of the text as the block has it, with
		// the block's own transform.
		first.TextContent = firstLineStyle.ApplyTextTransform(data.TextContent, ' ', &first.offsetMap)
	}

	styles := newFirstLineStyleResolver(node.FirstLineStyle, blockStyle, fonts)
	first.Items = make([]*InlineItem, len(data.Items))
	for i, item := range data.Items {
		copied := *item
		copied.Style = styles.visit(item)
		copied.StartOffset = first.mapOffset(item.StartOffset)
		copied.EndOffset = first.mapOffset(item.EndOffset)
		first.Items[i] = &copied
	}
	if !first.offsetMap.IsEmpty() && data.segments != nil {
		first.segments = data.segments.withOffsets(first.mapOffset)
	}

	// The styles of the inline boxes differ from those of the first line in no
	// more than the block's does (FirstLineNeedsReshape, :554/:554).
	if first.TextContent != data.TextContent || !equalFont(firstLineStyle, blockStyle) {
		first.shapeText(fonts)
	}
	data.firstLineItems = first
}

// mapOffset is the offset in the text of data, the items of a first line, of
// an offset in the text of the block. A UTF-8 offset inside a piece that the
// transform changed can map to the inside of a character or past the piece;
// it moves back to the start of the character or the end of the piece.
func (data *InlineItemsData) mapOffset(offset int) int {
	mapped := data.offsetMap.MapOffset(offset)
	entries := data.offsetMap.Entries()
	if next := sort.Search(len(entries), func(i int) bool { return entries[i].Source > offset }); next < len(entries) {
		mapped = min(mapped, entries[next].Target)
	}
	for mapped < len(data.TextContent) && !utf8.RuneStart(data.TextContent[mapped]) {
		mapped--
	}
	return mapped
}
