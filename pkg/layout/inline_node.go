package layout

import (
	"slices"
	"sort"
	"strings"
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

// prepareInlineLayout makes the inline items of node, resolves their bidi
// levels, and segments and shapes their text, which gives everything a line is
// broken from (InlineNode::PrepareLayout, :648/:663). It returns the items
// and the base direction of the text.
func prepareInlineLayout(node *LayoutInputNode, fonts text.FontConfig, dir Direction) (*InlineItemsData, Direction) {
	return collectAndShapeInlines(node, fonts, dir, false)
}

// prepareInlineSizing is prepareInlineLayout for the min-content and
// max-content sizes of node. No Blink analog: its one text keeps the bidi
// controls. Here only this one does, because HandleTextForFastMinContent asks
// for a break before the controls that follow a text item (core/layout/inline/
// line_breaker.cc:1924-1949 @ a9f50e52, :1965-1990 @ feb46ee8).
func prepareInlineSizing(node *LayoutInputNode, fonts text.FontConfig, dir Direction) *InlineItemsData {
	data, _ := collectAndShapeInlines(node, fonts, dir, true)
	return data
}

// collectAndShapeInlines is prepareInlineLayout, with the bidi controls left in
// the text if keepBidiControls.
func collectAndShapeInlines(node *LayoutInputNode, fonts text.FontConfig, dir Direction, keepBidiControls bool) (*InlineItemsData, Direction) {
	// The marker of a list item inside its box is a layout child of the list
	// item, so its text is among the items.
	data := CollectInlines(node)
	if len(data.Items) == 0 {
		return data, dir
	}
	dir = data.resolveBidiLevels(node.Style(), dir)
	rubyAnnotations := data.rubyAnnotationRanges()
	if !keepBidiControls {
		StripBidiControls(data)
	}
	SplitItemsAtLevelBoundaries(data)
	data.segmentText()
	data.shapeTextIncludingFirstLine(node, fonts, rubyAnnotations)
	return data, dir
}

// resolveBidiLevels resolves the bidi levels of data, the items of a block of
// the given style and direction, and returns the base direction (the part of
// InlineNode::SegmentBidiRuns, :1323/:1333, before it cuts the items).
//
// Per CSS Writing Modes §2.2, when the block container has unicode-bidi:
// plaintext, each bidi paragraph (separated by forced breaks) determines its
// base direction from its first strong character (UAX#9 P2/P3), as Blink's
// BidiParagraph does with UBIDI_DEFAULT_LTR.
func (data *InlineItemsData) resolveBidiLevels(blockStyle *css.Style, dir Direction) Direction {
	bidi := ""
	if blockStyle != nil {
		bidi, _ = blockStyle.Get("unicode-bidi")
	}
	if bidi == "plaintext" {
		ResolveBidiLevelsPlaintext(data)
		// The direction of the first paragraph (InlineNode::BaseDirection,
		// :1343/:1353).
		dir = DirectionLTR
		if levels := data.ParagraphLevels; len(levels) > 0 {
			dir = DirectionFromLevel(levels[0])
		}
	} else {
		ResolveBidiLevels(data, dir)
	}
	return dir
}

// segmentText finds where the script, the orientation or the choice of fonts
// change in the text of data, whose items have their bidi levels already
// (InlineNode::SegmentText, :1203/:1213, after its SegmentBidiRuns).
func (data *InlineItemsData) segmentText() {
	data.segmentScriptRuns()
	data.segmentFontOrientation()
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
		// Also for text of only punctuation, whose script is Common: many
		// fonts have the glyphs of a language for Latin, and not for a script
		// that they do not know.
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

// hasNonORC16BitCharacters reports whether the text has a character that does
// not segment as Latin-1 text does: any but a Latin letter up to Extended-B,
// general punctuation such as dashes, quotes and ellipsis, and U+FFFC
// (IsNonOrc16BitCharacter, inline_items_builder.cc:218 @
// feb46ee808abee961e9321277b70b55697d3f8ad; any above Latin-1 but U+FFFC at
// :228 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (data *InlineItemsData) hasNonORC16BitCharacters() bool {
	return strings.ContainsFunc(data.TextContent, func(c rune) bool {
		return c >= 0x250 && (c < 0x2010 || c > 0x2027) && c != objectReplacementCharacter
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

// segmentFontOrientation gives the characters of the items in mixed vertical
// text their orientation (InlineNode::SegmentFontOrientation, :1279/:1289).
func (data *InlineItemsData) segmentFontOrientation() {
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
// :1857/:1887). rubyAnnotations are data's rubyAnnotationRanges.
func (data *InlineItemsData) shapeTextIncludingFirstLine(node *LayoutInputNode, fonts text.FontConfig, rubyAnnotations []TextOffsetRange) {
	data.shaper = data.newItemShaper(fonts, rubyAnnotations)
	data.shapeText(data.shaper)
	data.shapeTextForFirstLineIfNeeded(node, fonts)
}

// itemShaper shapes ranges of the text of an InlineItemsData. It is the part
// of Blink's ReusingTextShaper (:205/:205) that shapes; results of an earlier
// layout are not reused, and there is no NGShapeCache.
type itemShaper struct {
	// shaper is of the text with the bidi controls, which are part of the
	// context of the characters beside them: letters do not join over the start
	// of an isolate.
	shaper   *text.HarfBuzzShaper
	controls *strippedBidiControls
	segments *InlineItemSegments
	fonts    text.FontConfig
	// rubyAnnotations are the parts of contentWithControls that text-autospace
	// passes over.
	rubyAnnotations []TextOffsetRange
	// content is the text, and textStart the offset in it where Blink's text
	// starts, which does not have the spaces that collapse there.
	content   string
	textStart int
	// wordSpacingAnywhere is whether the text may start with a space that has
	// word-spacing (allow_word_spacing_anywhere, :1553/:1564).
	wordSpacingAnywhere bool
	// styleFonts is the Font of each style, which a ComputedStyle holds.
	styleFonts map[*css.Style]styleFont
	// autoSpaceSizes is the width of a gap in each style that has had one.
	autoSpaceSizes map[*css.Style]float64
}

func (data *InlineItemsData) newItemShaper(fonts text.FontConfig, rubyAnnotations []TextOffsetRange) *itemShaper {
	s := &itemShaper{
		controls: data.strippedControls, rubyAnnotations: rubyAnnotations, segments: data.segments, fonts: fonts,
		content: data.TextContent, wordSpacingAnywhere: cssPreservesWhitespace(data.ContainerStyle),
		styleFonts: map[*css.Style]styleFont{},
	}
	s.shaper = text.NewHarfBuzzShaper(s.contentWithControls())
	return s
}

// styleFont is a Font, the part of its FontDescription that a shaper takes, and
// the spacing in it.
type styleFont struct {
	font                       *text.Font
	description                text.FontDescription
	letterSpacing, wordSpacing float64
}

// newStyleFont is the font of style, and the features, size, orientation,
// text-spacing-trim and spacing it shapes text with.
func newStyleFont(style *css.Style, fonts text.FontConfig) styleFont {
	f := styleFont{font: resolveFont(style, fonts)}
	f.description.Size, _, _, _, _ = fontPropsFromStyle(style)
	if style != nil {
		f.description.Features = text.GetFontFeatures(style)
		f.description.Orientation = style.ComputeFontOrientation()
		f.description.TextSpacingTrim = style.GetTextSpacingTrim()
		f.letterSpacing, f.wordSpacing = style.GetLetterSpacing(), style.GetWordSpacing()
	}
	return f
}

// shape shapes content, a text of its own at bidiLevel, without spacing.
func (f styleFont) shape(content string, bidiLevel int) *text.ShapeResult {
	return text.NewHarfBuzzShaper(content).Shape(f.font, f.description, geometry.Direction(DirectionFromLevel(bidiLevel)), 0, len(content))
}

// fontOf is newStyleFont of style, made once.
func (s *itemShaper) fontOf(style *css.Style) styleFont {
	f, ok := s.styleFonts[style]
	if !ok {
		f = newStyleFont(style, s.fonts)
		s.styleFonts[style] = f
	}
	return f
}

// contentWithControls is content with the bidi controls, the text as Blink has
// it.
func (s *itemShaper) contentWithControls() string {
	if s.controls == nil {
		return s.content
	}
	return s.controls.text
}

// offsetWithControls returns the offset in contentWithControls of the character
// at offset in content.
func (s *itemShaper) offsetWithControls(offset int) int {
	if s.controls == nil {
		return offset
	}
	return s.controls.offsetWithControls(offset)
}

// endWithControls returns the offset in contentWithControls after the character
// that ends at end in content, before the controls that follow it.
func (s *itemShaper) endWithControls(end int) int { return s.offsetWithControls(end-1) + 1 }

// offsetWithoutControls is the reverse of offsetWithControls.
func (s *itemShaper) offsetWithoutControls(offset int) int {
	if s.controls == nil {
		return offset
	}
	return s.controls.offsetWithoutControls(offset)
}

// shape shapes the characters from start to before end with the font,
// direction and segments of item, which has the first of them, in the context
// of the whole text, each segment of them with its script, orientation and
// choice of fonts, into one result with item's letter-spacing and word-spacing
// (ReusingTextShaper::Reshape, :298/:298; InlineItemSegments::ShapeText,
// inline_item_segment.cc:246/:255; ShapeResult::ApplySpacing, which Blink calls
// after it in InlineNode::ShapeText, :1708/:1720, and LineBreaker::ShapeText,
// line_breaker.cc:2101 @ feb46ee808abee961e9321277b70b55697d3f8ad, :2060 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). itemIndex is the index of item or
// of one before it.
func (s *itemShaper) shape(item *InlineItem, itemIndex, start, end int, options text.ShapeOptions) *text.ShapeResult {
	result := s.shapeUnspaced(item, itemIndex, start, end, options)
	f := s.fontOf(item.Style)
	textStart := min(s.textStart, start)
	spacing := text.NewShapeResultSpacing(s.content[textStart:], s.wordSpacingAnywhere)
	if spacing.SetSpacing(f.letterSpacing, f.wordSpacing) {
		result.ApplySpacing(spacing, -textStart)
	}
	return result
}

// shapeUnspaced is shape without the spacing.
func (s *itemShaper) shapeUnspaced(item *InlineItem, itemIndex, start, end int, options text.ShapeOptions) *text.ShapeResult {
	var segments []text.RunSegmenterRange
	if s.segments != nil {
		segments = s.segments.Ranges(start, end, itemIndex)
	} else {
		segments = []text.RunSegmenterRange{item.segmentData.toRunSegmenterRange(start, end)}
	}
	shapeStart, shapeEnd := s.offsetWithControls(start), s.endWithControls(end)
	if s.controls != nil {
		for i := range segments {
			segments[i].Start, segments[i].End = s.controls.offsetWithControls(segments[i].Start), shapeEnd
			if i > 0 {
				segments[i-1].End = segments[i].Start
			}
		}
	}
	f := s.fontOf(item.Style)
	result := s.shaper.ShapeSegments(f.font, f.description, geometry.Direction(item.Direction()), shapeStart, shapeEnd, segments, options)
	switch {
	case shapeStart == start && shapeEnd == end:
		return result
	case shapeEnd-shapeStart == end-start:
		return result.CopyAdjustedOffset(start)
	}
	// The controls that are characters of the text are shaped with it, as in
	// Blink, whose text keeps them.
	return result.CopyMappedOffsets(s.controls.offsetWithoutControls)
}

// paragraphStartOptions are the options of a text in style that starts a
// paragraph with the character at start (InlineNode::ShapeText, :1578-1590 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *itemShaper) paragraphStartOptions(style *css.Style, start int) text.ShapeOptions {
	options := text.ShapeOptions{IsLineStart: true}
	if s.fontOf(style).description.TextSpacingTrim.ShouldTrimStartOfParagraph() {
		first, _ := utf8.DecodeRuneInString(s.content[start:])
		options.HanKerningStart = text.MaybeHanKerningOpen(first)
	}
	return options
}

// hasControlsBetween reports whether there are bidi controls from start, where
// a paragraph starts, to the character at offset in content.
func (s *itemShaper) hasControlsBetween(start, offset int) bool {
	return s.offsetWithControls(offset)-s.endWithControls(start) > offset-start
}

// shapeText sets the TextShapeResult of each text item, nil where it has no
// characters: the transform of a first line can take them away. The items that
// nothing between them keeps apart are shaped as one text, so that letters
// kern and join over the tags of inline boxes, and the result is then cut to
// the items (InlineNode::ShapeText, :1541/:1551).
//
// Not here: reusing the results of an earlier layout, and the spaces that stand
// for a symbol marker.
func (data *InlineItemsData) shapeText(shaper *itemShaper) {
	for _, item := range data.Items {
		item.TextShapeResult = nil
	}
	var ranges []text.ShapeRange
	atTextStart, atParagraphStart := true, true
	// isNextStartOfParagraph is set while the next text starts a paragraph for
	// text-spacing-trim, the one that starts at paragraphStart. Unlike for
	// atParagraphStart, no break opportunity or bidi control may be before it.
	isNextStartOfParagraph, paragraphStart := true, 0
	for index := 0; index < len(data.Items); {
		start := data.Items[index]
		if !start.hasCharactersToShape() {
			if !start.isOpaqueToCollapsing() {
				atTextStart, atParagraphStart = false, start.TextType == TextItemForcedLineBreak
			}
			if !start.isOpaqueForTextProcessing() {
				isNextStartOfParagraph, paragraphStart = start.TextType == TextItemForcedLineBreak, start.EndOffset
			}
			index++
			continue
		}
		endIndex, endOffset := data.endOfTextShapedWith(index)
		// Blink's text does not have the spaces that start a paragraph
		// (InlineItemsBuilder::AppendCollapseWhitespace, inline_items_builder.cc:
		// 802-890 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :806-894 @
		// feb46ee808abee961e9321277b70b55697d3f8ad). Here no line has them, but
		// they would be part of a cluster with a U+200D that follows, so they
		// are shaped apart.
		textStart := start.StartOffset
		if atParagraphStart {
			textStart = data.endOfLeadingSpaces(index, endIndex)
			atParagraphStart = textStart == endOffset
			if atTextStart {
				shaper.textStart, atTextStart = textStart, atParagraphStart
			}
		}
		var options text.ShapeOptions
		if isNextStartOfParagraph && textStart < endOffset {
			if !shaper.hasControlsBetween(paragraphStart, textStart) {
				options = shaper.paragraphStartOptions(start.Style, textStart)
			}
			isNextStartOfParagraph = false
		}
		var result *text.ShapeResult
		if textStart == start.StartOffset || textStart == endOffset {
			result = shaper.shape(start, index, start.StartOffset, endOffset, options)
		} else {
			result = shaper.shape(start, index, start.StartOffset, textStart, text.ShapeOptions{})
			shaper.shape(start, index, textStart, endOffset, options).CopyRange(textStart, endOffset, result)
		}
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
	newTextAutoSpace(data).applyIfNeeded(data, shaper)
}

// endOfLeadingSpaces is the offset after the collapsible spaces that the text
// of the items from index to before endIndex starts with.
func (data *InlineItemsData) endOfLeadingSpaces(index, endIndex int) int {
	end := data.Items[index].StartOffset
	for _, item := range data.Items[index:endIndex] {
		if !item.hasCharactersToShape() {
			continue
		}
		if cssPreservesWhitespace(item.Style) {
			break
		}
		rest := strings.TrimLeftFunc(data.TextContent[item.StartOffset:item.EndOffset], text.IsCollapsibleSpace)
		end = item.EndOffset - len(rest)
		if rest != "" {
			break
		}
	}
	return end
}

// endOfTextShapedWith returns the index after the last item, and the offset
// after the last character, that are shaped as one with the text item at
// index: the scan for "an item that should trigger a shaping break" of
// InlineNode::ShapeText (:1623-1660/:1635-1672).
func (data *InlineItemsData) endOfTextShapedWith(index int) (endIndex, endOffset int) {
	start := data.Items[index]
	endOffset = start.EndOffset
	for endIndex = index + 1; endIndex < len(data.Items); endIndex++ {
		// Blink has a bidi control as an item, which ends the scan as any item
		// that is no text or tag does (:1657-1659/:1669-1671). The tags of a
		// box with a unicode-bidi have one beside them, so they stop it even
		// where the text on their sides has one direction.
		if data.hasBidiControlAfter(endIndex - 1) {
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
// :472/:472). Their bidi levels may differ if their directions do not.
func shouldBreakShapingBeforeText(item, start *InlineItem) bool {
	return item.Direction() != start.Direction() || item.segmentData != start.segmentData ||
		!equalFont(item.Style, start.Style)
}

// equalFont reports whether text in the two styles can be shaped as one
// (Font::operator==, platform/fonts/font.cc:79, and FontDescription::
// operator==, platform/fonts/font_description.cc:136-157, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In Chrome 159 a difference in any
// of what is compared here ends the kerning of "A<span>V</span>". Not
// compared, so that a difference in them does not:
//
//   - font-palette, text-rendering and -webkit-font-smoothing, until pkg/css
//     inherits them. A Style has them only where they are set, so the text of
//     a block that sets one would differ from that of the boxes in it.
//   - whether the size came from a keyword and from which, which a Style does
//     not tell.
func equalFont(a, b *css.Style) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	aFamily, _ := a.Get("font-family")
	bFamily, _ := b.Get("font-family")
	return aFamily == bFamily &&
		a.GetUsedFontSize() == b.GetUsedFontSize() &&
		a.GetFontSelectionRequest() == b.GetFontSelectionRequest() &&
		a.Locale() == b.Locale() &&
		a.GetLetterSpacing() == b.GetLetterSpacing() &&
		a.GetWordSpacing() == b.GetWordSpacing() &&
		a.ComputeFontOrientation() == b.ComputeFontOrientation() &&
		a.GetFontSynthesis() == b.GetFontSynthesis() &&
		a.GetFontSizeAdjust() == b.GetFontSizeAdjust() &&
		a.GetFontOpticalSizing() == b.GetFontOpticalSizing() &&
		a.GetTextSpacingTrim() == b.GetTextSpacingTrim() &&
		a.GetFontLanguageOverride() == b.GetFontLanguageOverride() &&
		a.GetFontVariantAlternates() == b.GetFontVariantAlternates() &&
		a.GetFontVariantEmoji() == b.GetFontVariantEmoji() &&
		slices.Equal(a.GetFontVariationSettings(), b.GetFontVariationSettings()) &&
		// font-kerning, font-variant-* and font-feature-settings.
		slices.Equal(text.GetFontFeatures(a), text.GetFontFeatures(b))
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
		TextContent:      data.TextContent,
		ContainerStyle:   firstLineStyle,
		IsTextCombine:    data.IsTextCombine,
		segments:         data.segments,
		strippedControls: data.strippedControls,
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
	sameText := first.TextContent == data.TextContent
	sameFont := equalFont(firstLineStyle, blockStyle)
	if !sameText {
		first.strippedControls = data.strippedControls.withOffsets(first)
		first.shapeText(first.newItemShaper(fonts, data.shaper.rubyAnnotationsIn(first)))
	} else if !sameFont {
		first.shapeText(data.shaper)
	}
	data.firstLineItems = first
	data.isScoreLineBreakDisabled = true

	// The first line is broken from the items of the block, whose offsets are
	// those of the block's text.
	onBlockText := first
	if !sameText {
		// LOU-1403 replaces this: Blink breaks the first line from
		// first_line_items_. Until then the breaker measures the block's text
		// in the styles of the first line.
		onBlockText = &InlineItemsData{
			TextContent: data.TextContent, ContainerStyle: firstLineStyle, IsTextCombine: data.IsTextCombine,
			segments: data.segments, strippedControls: data.strippedControls, Items: make([]*InlineItem, len(data.Items)),
		}
		for i, item := range data.Items {
			copied := *item
			copied.Style = first.Items[i].Style
			onBlockText.Items[i] = &copied
		}
		if !sameFont {
			onBlockText.shapeText(data.shaper)
		}
	}
	for i, item := range data.Items {
		item.firstLineItem = onBlockText.Items[i]
	}
}

// withOffsets returns c for the text of first, the items of the first line of the
// text that c is of.
func (c *strippedBidiControls) withOffsets(first *InlineItemsData) *strippedBidiControls {
	if c == nil {
		return nil
	}
	adjusted := &strippedBidiControls{offsets: make([]int, len(c.offsets))}
	var content strings.Builder
	content.Grow(len(first.TextContent) + len(c.offsets)*bidiControlSize)
	last := 0
	for i, offset := range c.offsets {
		mapped := first.mapOffset(offset)
		control := offset + i*bidiControlSize
		content.WriteString(first.TextContent[last:mapped])
		content.WriteString(c.text[control : control+bidiControlSize])
		adjusted.offsets[i], last = mapped, mapped
	}
	content.WriteString(first.TextContent[last:])
	adjusted.text = content.String()
	return adjusted
}

// rubyAnnotationsIn returns the rubyAnnotations for the text of first, the items
// of the first line of the text of s.
func (s *itemShaper) rubyAnnotationsIn(first *InlineItemsData) []TextOffsetRange {
	mapOffset := func(offset int) int {
		withoutControls := s.offsetWithoutControls(offset)
		return first.mapOffset(withoutControls) + offset - withoutControls
	}
	ranges := slices.Clone(s.rubyAnnotations)
	for i, r := range ranges {
		ranges[i] = TextOffsetRange{mapOffset(r.Start), mapOffset(r.End)}
	}
	return ranges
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
