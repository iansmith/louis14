package layout

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// This file ports the part of Blink's inline box state stack that sizes a
// line box and applies vertical-align:
// third_party/blink/renderer/core/layout/inline/inline_box_state.{h,cc} @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. Everything here is
// line-relative, as in Blink: an ascent reaches toward the line-over side, a
// descent toward the line-under side, and a positive shift moves toward
// line-under. computeLineMetricsEx drives the stack and maps the result onto
// the line's block-start and block-end.

// PendingPositions is a box whose vertical-align waits for the size of an
// ancestor: its items in the line, and its metrics. Mirrors
// blink::PendingPositions (core/layout/inline/inline_box_state.h:34-39 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type PendingPositions struct {
	fragmentStart, fragmentEnd int
	metrics                    text.FontHeight
	verticalAlign              css.VerticalAlign
}

// InlineBoxState is the state of one open inline box while a line's items
// are placed. Mirrors blink::InlineBoxState (inline_box_state.h:45-170 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); only the fields line sizing and
// vertical-align need are ported.
type InlineBoxState struct {
	// fragmentStart is the index in the line's items of the box's first
	// item: its placeholder, when it has one.
	fragmentStart int
	style         *css.Style
	// node is the element the box is for; nil for the line box and an
	// atomic inline's state. See OnCloseTagOf.
	node *html.Node
	// metrics is the union of the box's own text metrics and its children's
	// that are aligned in it (:71).
	metrics text.FontHeight
	// textMetrics is the box's primary font's height with the leading its
	// line-height adds; textTop is the offset from the baseline of that
	// font's top without the leading (:75-79).
	textMetrics text.FontHeight
	textTop     float64
	// pendingDescendants are the descendants whose vertical-align needs the
	// size of this box (:95).
	pendingDescendants []PendingPositions
	// needsBoxFragment: the box creates a box fragment (:98), so it has a
	// BoxData entry. See InlineLayoutStateStack.shouldCreateBoxFragment.
	needsBoxFragment bool
	// extraPlaceholders is the stack's extraPlaceholders before the box's own
	// placeholder. See itemCount.
	extraPlaceholders int

	// isAtomicInline marks the state LogicalLineBuilder::PlaceAtomicInline
	// opens around an atomic inline: it has no placeholder and no BoxData.
	isAtomicInline bool
	// isTextCombine marks an atomic inline's state whose box holds combined
	// text (LayoutInputNode.IsTextCombine).
	isTextCombine bool
	// includeUsedFonts: the line-height textMetrics have is normal, so each
	// font a text in the box is set in counts (include_used_fonts). Set only
	// under the line-height quirk.
	includeUsedFonts bool
	// textFitScale is the text-fit scale by which vertical-align moves the box
	// and what is in it (InlineBoxState::text_fit_scale).
	textFitScale *TextFitScale
	// placeholderScale is the text-fit scale of the box's placeholder
	// (AddBoxFragmentPlaceholder's text_scale, inline_box_state.cc:496 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). It differs from textFitScale
	// only where rebuildTextFitScales changes that.
	placeholderScale *TextFitScale
	// textMetricsScale is the text-fit scale of textMetrics and textTop, by
	// which the text in the box is placed.
	textMetricsScale *TextFitScale
}

// inlineBoxData records an inline box that creates a box fragment, for
// MetricsForTopAndBottomAlign: its placeholder's index and its style. Mirrors
// blink::InlineLayoutStateStack::BoxData (inline_box_state.h:317-362 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose placeholder size, borders
// and padding louis14 derives from the style where they are read
// (boxFragmentPlaceholder).
type inlineBoxData struct {
	fragmentStart int
	style         *css.Style
	textFitScale  *TextFitScale
}

// InlineLayoutStateStack is the stack of the inline boxes open at the item
// being placed; the line box itself is at the bottom. Mirrors
// blink::InlineLayoutStateStack (inline_box_state.h:172-395 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type InlineLayoutStateStack struct {
	stack       []InlineBoxState
	boxDataList []inlineBoxData

	// lineBox holds, for each item of the line in logical order, how far
	// vertical-align has moved it from its baseline-aligned place.
	//
	// no Blink analog: Blink's LogicalLineItems hold each item's block
	// offset and ApplyBaselineShift moves them in place
	// (LogicalLineItems::MoveInBlockDirection, core/layout/inline/
	// logical_line_item.cc:130-135 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// louis14 builds the line's items after this pass, in visual order
	// (createLineBoxEx), so the offsets are kept here until then.
	lineBox []float64
	// extraPlaceholders counts the placeholders in lineBox that Blink does not
	// add (OnOpenTag). It is 0 without the line-height quirk.
	extraPlaceholders int

	wdm             WritingDirectionMode
	fonts           text.FontConfig
	centralBaseline bool
	// percentageBase resolves an inline box's percentage padding.
	percentageBase float64
	// quirk: the line has the line-height quirk, so a box has text metrics
	// only once something on the line needs them
	// (https://quirks.spec.whatwg.org/#the-line-height-calculation-quirk).
	// Mirrors LogicalLineBuilder::quirks_mode_ (core/layout/inline/
	// logical_line_builder.cc:144, :237, :372, :392, :440 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	quirk *lineHeightQuirk
}

// lineHeightQuirk is what a line needs to know under the line-height quirk; a
// line without the quirk has none.
type lineHeightQuirk struct {
	// useFirstLineStyle: the line has a ::first-line style (LineInfo::
	// UseFirstLineStyle, core/layout/inline/line_info.h:68 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	useFirstLineStyle bool
	// outsideMarker is the style of the outside list marker on the line, whose
	// item louis14's lines do not have.
	outsideMarker *css.Style
	// hasLineEvenIfEmpty: nothing on the line creates a line box, but its block
	// has one all the same (LineInfo::HasLineEvenIfEmpty,
	// core/layout/inline/line_info.h:88 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	hasLineEvenIfEmpty bool
	// itemsData.Items[startItem:endItem] are the items on the line. A text that
	// collapsed away is on it too, but louis14 has no result for it, where Blink
	// has an empty one (LineBreaker::HandleEmptyText,
	// core/layout/inline/line_breaker.cc:2075-2083 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). With such results these fields
	// would not be needed.
	itemsData          *InlineItemsData
	startItem, endItem int
	// reopenedBoxes are the open tags of the inline boxes that are open at
	// startItem, but closed before the line breaker's line starts, outermost first.
	reopenedBoxes []*InlineItem
	// boxFragmentItems are the open tags of the block's inline boxes that
	// create a box fragment (InlineLayoutStateStack.boxFragmentItems).
	boxFragmentItems map[*InlineItem]bool
}

// newLineHeightQuirk is the line-height quirk of the next line of the block, in
// a document that has it (Document::InLineHeightQuirksMode,
// core/dom/document.h:1128 @ feb46ee808abee961e9321277b70b55697d3f8ad).
//
// prepareInlineItems must have run.
func (bla *BlockLayoutAlgorithm) newLineHeightQuirk(wdm WritingDirectionMode, isFirstLine bool) *lineHeightQuirk {
	c := bla.inlineItemsCache
	if c.boxFragmentItems == nil {
		states := InlineLayoutStateStack{
			wdm: wdm, fonts: bla.ctx.FontConfig,
			centralBaseline: wdm.UsesCentralBaselineWithStyle(bla.style),
		}
		c.boxFragmentItems = states.boxFragmentItems(c.data)
	}
	quirk := &lineHeightQuirk{boxFragmentItems: c.boxFragmentItems}
	if isFirstLine {
		quirk.useFirstLineStyle = bla.node.FirstLineStyle != nil
		if marker := bla.node.ListMarkerBlockNodeIfListItem(); marker != nil {
			quirk.outsideMarker = marker.Style()
		}
	}
	return quirk
}

// setLineItems records the items of the line that lb has just broken.
func (quirk *lineHeightQuirk) setLineItems(lb *LineBreaker) {
	data := lb.itemsData
	items := data.Items
	quirk.itemsData, quirk.startItem, quirk.endItem = data, lb.lineStartItem, lb.currentItemIndex
	if quirk.startItem == len(items) || lb.lineStartOffset <= items[quirk.startItem].StartOffset {
		quirk.startItem = data.bidiControlsAfterForcedBreak(quirk.startItem)
	}
	if quirk.endItem < len(items) && lb.isInsideItem(items[quirk.endItem]) {
		quirk.endItem++
	}
	quirk.endItem = data.bidiControlsAfterForcedBreak(quirk.endItem)

	quirk.reopenedBoxes = nil
	if quirk.startItem < lb.lineStartItem {
		open := rebuildOpenInlineStack(items[:quirk.startItem])
		stillOpen := advanceOpenInlineStack(open, items[quirk.startItem:lb.lineStartItem])
		quirk.reopenedBoxes = open[len(stillOpen):]
	}
}

// bidiControlsAfterForcedBreak is where the line starts in Blink that starts at
// data.Items[lineStart] here: at the first text of nothing but bidi control
// characters after a forced break. That text is empty or collapsible spaces here,
// and the line breaker takes it with the break, with the close tags and the
// collapsed text around it (LineBreaker::HandleForcedLineBreak, core/layout/
// inline/line_breaker.cc:2948-2966 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (data *InlineItemsData) bidiControlsAfterForcedBreak(lineStart int) int {
	start := lineStart
	for i, item := range slices.Backward(data.Items[:lineStart]) {
		switch {
		case item.TextType == TextItemForcedLineBreak:
			return start
		case data.hasOnlyBidiControls(item):
			start = i
		case item.Type == InlineItemCloseTag, data.isCollapsedText(item):
		default:
			return lineStart
		}
	}
	return lineStart
}

// itemAfter is the index in items of the item after r, which may be a ruby
// column.
func itemAfter(items []*InlineItem, r *InlineItemResult) int {
	if r.Item.Type == InlineItemOpenRubyColumn {
		return ParseRubyInInlineItems(items, r.ItemIndex).ColumnEnd + 1
	}
	return r.ItemIndex + 1
}

// findTextScale is the text-fit scale of the first text from startItem on that
// is directly in an inline box, and none without one: in the innermost box open
// at startItem for nesting level 0, in its parent for 1, and so on, and in the box
// that startItem opens for -1. Mirrors
// blink::FindTextScale (core/layout/inline/inline_item_result.cc:116-142 @
// feb46ee808abee961e9321277b70b55697d3f8ad), in whose results a ruby column is
// one item. All text of a line has the same scale.
func (quirk *lineHeightQuirk) findTextScale(line *LineInfo, startItem, nestingLevel int) *TextFitScale {
	if line.textFitScale == nil {
		return nil
	}
	data := quirk.itemsData
	for i := startItem; i < quirk.endItem; i++ {
		isText := false
		switch data.Items[i].Type {
		case InlineItemOpenRubyColumn:
			i = ParseRubyInInlineItems(data.Items, i).ColumnEnd
		case InlineItemOpenTag:
			nestingLevel++
		case InlineItemCloseTag:
			if nestingLevel == 0 {
				return nil
			}
			nestingLevel--
		case InlineItemText:
			isText = data.isInBlinkItems(i)
		}
		if nestingLevel == 0 && (isText || i < quirk.endItem && data.hasEmptyTextAfter(i)) {
			return line.textScale()
		}
	}
	return nil
}

// hasEmptyTextAfter reports whether Blink has a text without characters right
// after item i: one that collapsed away (InlineItem.collapsedTextAfter) and has
// a LayoutText (Text::TextLayoutObjectIsNeeded, core/dom/text.cc:319-364 @
// feb46ee808abee961e9321277b70b55697d3f8ad; textLayoutObjectIsNeeded here).
func (data *InlineItemsData) hasEmptyTextAfter(i int) bool {
	item := data.Items[i]
	if !item.collapsedTextAfter {
		return false
	}
	switch item.Type {
	case InlineItemText, InlineItemBlockInInline:
		return false // It is white space after white space or a block.
	case InlineItemFloat, InlineItemOutOfFlow:
		// It depends on what is before the box.
		parent, next := item.LayoutNode.parent, item.LayoutNode.siblingIndex+1
		if parent == nil || next >= len(parent.children) {
			return false
		}
		text := parent.children[next]
		return text.IsText() && data.textLayoutObjectIsNeeded(text)
	}
	return true
}

// textScale is the text-fit scale of the text on the line, which is not the
// line's where letter- or word-spacing stays unscaled
// (fitLineWithFixedSpacing). On a line without results of text it is the line's.
func (line *LineInfo) textScale() *TextFitScale {
	for i := range line.Results {
		if r := &line.Results[i]; r.Item.Type == InlineItemText {
			return r.textFitScale
		}
	}
	return line.textFitScale
}

// AddItem adds an item to the line and returns its index.
//
// no Blink analog: stands in for LogicalLineItems::AddChild (see lineBox).
func (s *InlineLayoutStateStack) AddItem() int {
	s.lineBox = append(s.lineBox, 0)
	return len(s.lineBox) - 1
}

// MoveInBlockDirection moves the items [start, end) by delta. Mirrors
// blink::LogicalLineItems::MoveInBlockDirection (logical_line_item.cc:130-135
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *InlineLayoutStateStack) MoveInBlockDirection(delta float64, start, end int) {
	for i := start; i < end; i++ {
		s.lineBox[i] += delta
	}
}

// current is the innermost open box.
func (s *InlineLayoutStateStack) current() *InlineBoxState {
	return &s.stack[len(s.stack)-1]
}

// fontHeight is a style's primary font's ascent and descent around the
// line's baseline (FontMetrics::GetFontHeight).
func (s *InlineLayoutStateStack) fontHeight(style *css.Style) text.FontHeight {
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	ascent, descent := lineRelativeAscentDescent(fontSize, resolvePrimaryFontPath(style, s.fonts), s.fonts.Registry, s.centralBaseline)
	return text.FontHeight{Ascent: ascent, Descent: descent}
}

// ComputeTextMetrics sets the box's text metrics from style: its primary
// font's height, with the leading its line-height adds, and unites them into
// the box's metrics. Mirrors blink::InlineBoxState::ComputeTextMetrics
// (core/layout/inline/inline_box_state.cc:109-163 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with the text-fit scale of the
// text it is for. Not ported: SVG text and emphasis mark outsets (louis14 grows
// the line for emphasis marks in createLineBoxEx).
//
// The line-height is style's and the font is font's. They differ when an item
// in the box gives the box its metrics: style is then the item's, and font the
// box's.
func (s *InlineLayoutStateStack) ComputeTextMetrics(box *InlineBoxState, style, font *css.Style, scale *TextFitScale) {
	box.textMetrics, box.textTop = s.scaledTextMetricsOf(style, font, scale)
	box.textMetricsScale = scale
	box.metrics.Unite(box.textMetrics)
	box.includeUsedFonts = s.quirk != nil && style.IsLineHeightNormal()
}

// EnsureTextMetrics is ComputeTextMetrics for a box that has no text metrics
// yet. Mirrors blink::InlineBoxState::EnsureTextMetrics (core/layout/inline/
// inline_box_state.h:136-139 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *InlineLayoutStateStack) EnsureTextMetrics(box *InlineBoxState, style, font *css.Style, scale *TextFitScale) {
	if style != nil && font != nil && box.textMetrics.IsEmpty() {
		s.ComputeTextMetrics(box, style, font, scale)
	}
}

// HasMetrics reports whether anything has given the box metrics, or will.
// Mirrors blink::InlineBoxState::HasMetrics (inline_box_state.h:125-127 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (box *InlineBoxState) HasMetrics() bool {
	return !box.metrics.IsEmpty() || len(box.pendingDescendants) > 0
}

// textMetricsOf is what ComputeTextMetrics computes for a style: the text
// metrics, and the top of the font without the leading (text_top).
func (s *InlineLayoutStateStack) textMetricsOf(style *css.Style) (textMetrics text.FontHeight, textTop float64) {
	return s.scaledTextMetricsOf(style, style, nil)
}

// scaledFontHeight is fontHeight at a text-fit scale.
func (s *InlineLayoutStateStack) scaledFontHeight(style *css.Style, scale *TextFitScale) text.FontHeight {
	return scale.applyToFont(s.fontHeight(scale.scaledFontStyle(style)), s.centralBaseline)
}

// scaledLineHeight is the line-height of style at a text-fit scale, for text in
// the font of the style font: a normal line-height is that font's, and a number
// is times its size (ComputedStyle::ComputedLineHeightAsFixed,
// core/style/computed_style.cc:2460-2477 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A length or a percentage is not
// scaled (inline_box_state.cc:142-147, same SHA).
func scaledLineHeight(style, font *css.Style, scale *TextFitScale) float64 {
	if (style == font && scale == nil) || isLineHeightFixed(style) {
		return style.GetLineHeight()
	}
	if style != font {
		lineHeight, _ := style.Get("line-height")
		style = font.Clone()
		style.Set("line-height", cmp.Or(lineHeight, "normal"))
	}
	if scale == nil {
		return style.GetLineHeight()
	}
	return scaleLength(scale.scaledFontStyle(style).GetLineHeight(), scale.Scale)
}

// isLineHeightFixed reports that the line-height of style does not depend on
// its font size: a length, or a percentage, whose computed value is one
// (Length::IsFixed).
func isLineHeightFixed(style *css.Style) bool {
	if style.IsLineHeightNormal() {
		return false
	}
	value, _ := style.Get("line-height")
	_, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return err != nil
}

// scaledTextMetricsOf is textMetricsOf at a text-fit scale, for the line-height
// of style in the font of font.
func (s *InlineLayoutStateStack) scaledTextMetricsOf(style, font *css.Style, scale *TextFitScale) (textMetrics text.FontHeight, textTop float64) {
	textMetrics = s.scaledFontHeight(font, scale)
	textTop = -textMetrics.Ascent
	over, under := calculateLeadingSpace(scaledLineHeight(style, font, scale), textMetrics.LineHeight())
	textMetrics.AddLeading(text.FontHeight{Ascent: over, Descent: under})
	return textMetrics, textTop
}

// AccumulateUsedFonts unites into the innermost open box the height of each
// font a text of style is set in, at the text-fit scale of the text: for a text
// under line-height: normal. Mirrors InlineBoxState::AccumulateUsedFonts
// (inline_box_state.cc:245-262 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :248-264 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), where the scale is of
// the font with its leading: that can differ from ComputeTextMetrics's by the
// rounding, also for the primary font.
func (s *InlineLayoutStateStack) AccumulateUsedFonts(style *css.Style, usedFonts []string, scale *TextFitScale) {
	fontSize, _, _, _, _ := fontPropsFromStyle(scale.scaledFontStyle(style))
	for _, font := range usedFonts {
		s.current().metrics.Unite(scale.applyToFont(s.usedFontMetrics(fontSize, font), false))
	}
}

// usedFontMetrics is the height of a font text is drawn in, with the leading of
// its own line spacing.
func (s *InlineLayoutStateStack) usedFontMetrics(fontSize float64, font string) text.FontHeight {
	ascent, descent := lineRelativeAscentDescent(fontSize, font, s.fonts.Registry, s.centralBaseline)
	over, under := calculateLeadingSpace(text.FontHeightFromFont(fontSize, font, s.fonts.Registry), ascent+descent)
	return text.FontHeight{Ascent: ascent + over, Descent: descent + under}
}

// TextTop is the offset from the baseline of the top of the box's font.
// Mirrors blink::InlineBoxState::TextTop (inline_box_state.cc:266-272 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *InlineLayoutStateStack) TextTop(box *InlineBoxState) float64 {
	if !box.textMetrics.IsEmpty() {
		return box.textTop
	}
	return -s.fontHeight(box.style).Ascent
}

// OnBeginPlaceItems starts a line: the line box's state, with the strut of
// lineStyle as its metrics, and above it the inline boxes that are still
// open from earlier lines (entering, outermost first), each with its own
// text metrics and a placeholder. Mirrors
// blink::InlineLayoutStateStack::OnBeginPlaceItems (inline_box_state.cc:
// 294-373 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); Blink keeps the stack
// between lines, louis14 rebuilds it from the boxes open where the line
// starts (advanceOpenInlineStack). It returns the index of each entering
// box's placeholder.
//
// Under the line-height quirk no box starts with text metrics (:307, :339 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
//
// lineStyle is the line's style (LineInfo::LineStyle): the block's, or its
// ::first-line style on the first line. The line box takes lineStyle, so a
// child's sub, super, middle, text-top and text-bottom are measured in the
// first line's font. Its strut is lineStyle's too (:355), also when
// ::first-line has the smaller computed line-height, so a first line can be
// shorter than the block's other lines.
// Not ported: the FirstLineTextMetrics rule (:356-368), which kept the
// block's strut then. Its runtime flag is off since Chromium
// d726ab7f7fc2dec8eb3d2ba3bfbff767c61952f5: CSS Pseudo 4 was changed to
// what Blink did before the flag, and WebKit does.
//
// lineScale is the line's text-fit scale. It scales the line box (:338 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and the placeholder of an entering
// box (:299). An entering box has its textFitScale and its metrics at it too,
// where Blink has them at another (rebuildTextFitScales).
func (s *InlineLayoutStateStack) OnBeginPlaceItems(lineStyle *css.Style, entering []*InlineItem, lineScale *TextFitScale) []int {
	s.stack = append(s.stack[:0], newInlineBoxState(lineStyle))
	s.stack[0].textFitScale = lineScale
	if lineStyle != nil && s.quirk == nil {
		// A "strut": https://drafts.csswg.org/css2/visudet.html#strut
		s.ComputeTextMetrics(&s.stack[0], lineStyle, lineStyle, lineScale)
	}
	placeholders := make([]int, len(entering))
	for i, item := range entering {
		// A box with no style has no tag on any line (LineBreaker.
		// handleOpenTag); it closes with its parent (OnCloseTagOf).
		var style *css.Style
		if item != nil {
			style = item.Style
		}
		box := s.OnOpenTag(style, item)
		box.textFitScale, box.placeholderScale = lineScale, lineScale
		if style != nil && s.quirk == nil {
			s.ComputeTextMetrics(box, style, style, lineScale)
			s.ShouldCreateBoxFragmentForChild(box)
		}
		placeholders[i] = box.fragmentStart
	}
	return placeholders
}

// rebuildTextFitScales gives the boxes that OnBeginPlaceItems opened the scale
// of their own text on the line. Mirrors
// blink::LogicalLineBuilder::RebuildBoxStates, which opens them anew on each
// line of a text-fit block (core/layout/inline/logical_line_builder.cc:797-820 @
// feb46ee808abee961e9321277b70b55697d3f8ad). louis14 does it under the
// line-height quirk alone.
func (s *InlineLayoutStateStack) rebuildTextFitScales(line *LineInfo) {
	entering := s.stack[1:]
	for i := range entering {
		entering[i].textFitScale = s.quirk.findTextScale(line, s.quirk.startItem, len(entering)-1-i)
	}
}

// OnOpenTag opens the inline box of item, if any, in the innermost open box:
// style is the box's on this line. The box has a placeholder for its box
// fragment as its first item. Mirrors
// blink::InlineLayoutStateStack::OnOpenTag (inline_box_state.cc:375-419 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink adds the placeholder only
// for a box that creates a box fragment. Without the line-height quirk louis14
// finds that out as the box's items are placed, so every box has one. Under the
// quirk extraPlaceholders counts those Blink does not add.
func (s *InlineLayoutStateStack) OnOpenTag(style *css.Style, item *InlineItem) *InlineBoxState {
	box := s.openBox(style)
	if item != nil {
		box.node = item.Node
	}
	if s.quirk != nil {
		box.needsBoxFragment = s.quirk.boxFragmentItems[item]
		if !box.needsBoxFragment {
			s.extraPlaceholders++
		}
	} else {
		box.needsBoxFragment = s.initialShouldCreateBoxFragment(style, box.node)
	}
	s.AddBoxFragmentPlaceholder(box)
	return box
}

// OnOpenAtomicInline opens the box state of an atomic inline: no
// placeholder, and no text metrics, since its metrics are its layout
// result's. Mirrors the OnOpenTag overload
// blink::LogicalLineBuilder::PlaceAtomicInline calls (inline_box_state.cc:
// 391-419, core/layout/inline/logical_line_builder.cc:466-504 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *InlineLayoutStateStack) OnOpenAtomicInline(style *css.Style) *InlineBoxState {
	// AppendAtomicInline, inline_items_builder.cc:1296-1303 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
	if s.quirk == nil && len(s.stack) > 1 {
		s.current().needsBoxFragment = true
	}
	parentScale := s.current().textFitScale
	box := s.openBox(style)
	box.isAtomicInline = true
	box.textFitScale = parentScale // inline_box_state.cc:395 @ feb46ee8
	return box
}

func (s *InlineLayoutStateStack) openBox(style *css.Style) *InlineBoxState {
	s.stack = append(s.stack, newInlineBoxState(style))
	box := s.current()
	box.fragmentStart = len(s.lineBox)
	box.extraPlaceholders = s.extraPlaceholders
	return box
}

// newInlineBoxState is the state of a box of style that has no metrics yet.
func newInlineBoxState(style *css.Style) InlineBoxState {
	return InlineBoxState{style: style, metrics: text.EmptyFontHeight(), textMetrics: text.EmptyFontHeight()}
}

// initialShouldCreateBoxFragment reports that an inline box of this style
// creates a box fragment whatever it holds: it paints something of its own,
// is a containing block or a paint layer, or may have padding or a margin.
// Mirrors blink::LayoutInline::ComputeInitialShouldCreateBoxFragment
// (core/layout/layout_inline.cc:179-227 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with the tests createLineBoxEx
// emits a box fragment on (inlineBoxPaintsOrContains).
func (s *InlineLayoutStateStack) initialShouldCreateBoxFragment(style *css.Style, node *html.Node) bool {
	if style == nil {
		return false
	}
	if inlineBoxPaintsOrContains(style, node) {
		return true
	}
	return hasBoxEdge(style.GetPadding()) || hasBoxEdge(style.GetMargin())
}

// hasBoxEdge reports that a margin or padding is non-zero on some side
// (ComputedStyle::MayHaveMargin / MayHavePadding).
func hasBoxEdge(e css.BoxEdge) bool {
	return e.Top != 0 || e.Right != 0 || e.Bottom != 0 || e.Left != 0
}

// isTopOrBottomAligned reports that style's vertical-align is top or bottom:
// the values that align a box to the line box, or to the nearest ancestor
// that has one of them, instead of to its parent.
func isTopOrBottomAligned(style *css.Style) bool {
	if style == nil {
		return false
	}
	va := style.GetVerticalAlign()
	return va == css.VerticalAlignTop || va == css.VerticalAlignBottom
}

// ShouldCreateBoxFragmentForChild makes the parent of the just-opened box
// child create a box fragment when the child may sit elsewhere than the
// parent's own content: it has a margin, a vertical-align, or other text
// metrics. Mirrors blink::InlineItemsBuilder::BoxInfo::
// ShouldCreateBoxFragmentForChild (inline_items_builder.cc:253-277 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which Blink applies when the
// inline items are collected (:1606-1618). louis14 does so under the
// line-height quirk alone (boxFragmentItems); without it, this is applied to the
// boxes of the line being placed, and compares the text metrics with their
// leading.
func (s *InlineLayoutStateStack) ShouldCreateBoxFragmentForChild(child *InlineBoxState) {
	parentIndex := len(s.stack) - 2
	if s.quirk != nil || parentIndex < 1 || child.style == nil {
		return // The parent is the line box, or has its flag.
	}
	parent := &s.stack[parentIndex]
	if parent.needsBoxFragment {
		return
	}
	if hasBoxEdge(child.style.GetMargin()) ||
		child.style.GetVerticalAlign() != css.VerticalAlignBaseline ||
		child.textMetrics != parent.textMetrics {
		parent.needsBoxFragment = true
	}
}

// boxFragmentItems returns the open tags of the inline boxes in data that create
// a box fragment, with their items for ::first-line. That is for their style, for
// what is directly in them on any line, or since they hold nothing but empty
// items and collapsible spaces. Mirrors blink::InlineItemsBuilder's
// BoxInfo::ShouldCreateBoxFragmentForChild, AppendAtomicInline,
// AppendBlockInInline, EnterInline and ExitInline (core/layout/inline/
// inline_items_builder.cc:249-283, :1302-1309, :1324-1331, :1605-1615 and
// :1672-1700 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *InlineLayoutStateStack) boxFragmentItems(data *InlineItemsData) map[*InlineItem]bool {
	type inlineBox struct {
		openTag *InlineItem
		// nonEmptyBefore is nonEmpty where the box starts: the box is empty when
		// it is the same where the box ends.
		nonEmptyBefore int
	}
	var open []inlineBox
	nonEmpty := 0 // the number of items so far that are not empty
	items := map[*InlineItem]bool{}
	addInnermost := func() {
		if len(open) == 0 {
			return
		}
		item := open[len(open)-1].openTag
		items[item] = true
		if item.firstLineItem != nil {
			items[item.firstLineItem] = true
		}
	}
	closeBoxes := func(from int) {
		for len(open) > from {
			if nonEmpty == open[len(open)-1].nonEmptyBefore {
				addInnermost()
			}
			open = open[:len(open)-1]
		}
	}
	for _, item := range data.Items {
		switch item.Type {
		case InlineItemOpenTag:
			if item.Style == nil {
				continue
			}
			if len(open) > 0 {
				if parent := open[len(open)-1].openTag; !items[parent] && s.shouldCreateBoxFragmentForChildItem(parent, item) {
					addInnermost()
				}
			}
			if !isEmptyTagItem(item, s.wdm.WM, unknownPercentageBase) {
				nonEmpty++
			}
			open = append(open, inlineBox{openTag: item, nonEmptyBefore: nonEmpty})
			if computeInitialShouldCreateBoxFragment(item) {
				addInnermost()
			}
		case InlineItemCloseTag:
			// Matched by node for the reason OnCloseTagOf gives.
			for i := len(open) - 1; i >= 0; i-- {
				if open[i].openTag.Node == item.Node {
					closeBoxes(i)
					if !isEmptyTagItem(item, s.wdm.WM, unknownPercentageBase) {
						nonEmpty++
					}
					break
				}
			}
		case InlineItemAtomicInline, InlineItemBlockInInline:
			addInnermost()
			nonEmpty++
		case InlineItemControl:
			nonEmpty++
		case InlineItemText:
			if item.startsWithBidiControl || item.StartOffset < item.EndOffset && !data.isCollapsibleSpaceOnly(item) {
				nonEmpty++
			}
		}
	}
	closeBoxes(0)
	return items
}

// computeInitialShouldCreateBoxFragment reports that the inline box that item
// opens creates a box fragment whatever it holds. Mirrors
// blink::LayoutInline::ComputeInitialShouldCreateBoxFragment
// (core/layout/layout_inline.cc:185-236 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Read under the line-height quirk
// alone; without it louis14 has initialShouldCreateBoxFragment, which knows fewer
// of the conditions.
func computeInitialShouldCreateBoxFragment(item *InlineItem) bool {
	return inlineBoxPaintsOrContains(item.Style, item.Node) || hasMargin(item.Style) || hasPadding(item.Style) ||
		hasTextBoxTrim(item.Style) || hasAnchorName(item.Style) || canBeHitTestTargetPseudoNode(item.Node)
}

// shouldCreateBoxFragmentForChildItem is ShouldCreateBoxFragmentForChild for the
// open tags of two boxes. The font heights are the items' own, with no
// ::first-line style and no text-fit scale (BoxInfo::text_metrics,
// inline_items_builder.cc:244 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *InlineLayoutStateStack) shouldCreateBoxFragmentForChildItem(parent, child *InlineItem) bool {
	return hasMargin(child.Style) ||
		child.Style.GetVerticalAlign() != css.VerticalAlignBaseline ||
		s.fontHeight(child.Style) != s.fontHeight(parent.Style) ||
		hasTextBoxTrim(child.Style)
}

// canBeHitTestTargetPseudoNode reports that node is a pseudo-element whose
// inline box always creates a box fragment. Mirrors
// CanBeHitTestTargetPseudoNodeStyle (core/layout/layout_inline.cc:63-76 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func canBeHitTestTargetPseudoNode(node *html.Node) bool {
	if node == nil {
		return false
	}
	switch node.TagName {
	case "::before", "::checkmark", "::after", "::expand-icon", "::picker-icon", "::interest-button", "::first-letter":
		return true
	}
	return false
}

// hasTextBoxTrim reports a text-box-trim other than none, from the property
// itself or its shorthand text-box, which louis14 does not expand. It trims
// nothing.
func hasTextBoxTrim(style *css.Style) bool {
	trim, _ := style.Get("text-box-trim")
	textBox, _ := style.Get("text-box")
	return trim != "" && trim != "none" ||
		textBox != "" && textBox != "normal" && !strings.Contains(textBox, "none")
}

// isCollapsibleSpaceOnly reports whether a text item is one collapsible space.
// Mirrors InlineItem::IsCollapsibleSpaceOnly (core/layout/inline/
// inline_item.h:221-224 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (data *InlineItemsData) isCollapsibleSpaceOnly(item *InlineItem) bool {
	return data.TextContent[item.StartOffset:item.EndOffset] == " " && !item.endNotCollapsible && !cssPreservesWhitespace(item.Style)
}

// AddBoxFragmentPlaceholder adds the placeholder for the box's box
// fragment, the first of the box's items. Mirrors
// blink::InlineLayoutStateStack::AddBoxFragmentPlaceholder
// (inline_box_state.cc:503-544 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
// the placeholder's rect is boxFragmentPlaceholder's.
func (s *InlineLayoutStateStack) AddBoxFragmentPlaceholder(box *InlineBoxState) {
	s.AddItem()
}

// boxFragmentPlaceholder is the rect AddBoxFragmentPlaceholder gives the
// placeholder of a box of this style, before any shift: the height of its
// font, without the leading of line-height, extended by the box's block
// borders and padding (inline_box_state.cc:514-541 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It also returns the box's block
// padding (BoxData::padding).
func (s *InlineLayoutStateStack) boxFragmentPlaceholder(style *css.Style, scale *TextFitScale) (blockOffset, blockSize, paddingOver, paddingUnder float64) {
	metrics := s.scaledFontHeight(style, scale)
	geom := ComputeFragmentGeometry(style, s.wdm, s.percentageBase)
	// lineToBlockSides is its own inverse.
	borderOver, borderUnder := lineToBlockSides(s.wdm, geom.Border.BlockStart, geom.Border.BlockEnd)
	paddingOver, paddingUnder = lineToBlockSides(s.wdm, geom.Padding.BlockStart, geom.Padding.BlockEnd)
	blockOffset = -metrics.Ascent - (borderOver + paddingOver)
	blockSize = metrics.LineHeight() + borderOver + borderUnder + paddingOver + paddingUnder
	return blockOffset, blockSize, paddingOver, paddingUnder
}

// AddBoxData records a closing box that creates a box fragment. Mirrors
// blink::InlineLayoutStateStack::AddBoxData (inline_box_state.cc:547-585 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), for what
// MetricsForTopAndBottomAlign reads. A box that holds nothing but its
// placeholder has its fragment made at once, and none recorded (:557-630 @
// feb46ee808abee961e9321277b70b55697d3f8ad); louis14 does so under the
// line-height quirk alone.
func (s *InlineLayoutStateStack) AddBoxData(box *InlineBoxState) {
	if s.quirk != nil && s.itemCount(box) == 1 {
		return
	}
	s.boxDataList = append(s.boxDataList, inlineBoxData{fragmentStart: box.fragmentStart, style: box.style, textFitScale: box.placeholderScale})
}

// itemCount is how many items the innermost open box has on the line in Blink,
// its placeholder included. Under the line-height quirk a box without a box
// fragment can have none: its text on the line may have collapsed away.
func (s *InlineLayoutStateStack) itemCount(box *InlineBoxState) int {
	return len(s.lineBox) - box.fragmentStart - (s.extraPlaceholders - box.extraPlaceholders)
}

// OnCloseTag closes the innermost open box. Mirrors
// blink::InlineLayoutStateStack::OnCloseTag (inline_box_state.cc:421-433 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *InlineLayoutStateStack) OnCloseTag() {
	s.EndBoxState(len(s.stack) - 1)
	s.stack = s.stack[:len(s.stack)-1]
}

// OnCloseTagOf closes the open inline box of node, and with it any box
// opened inside it that is still open.
//
// no Blink analog: in Blink the box a close tag closes is always the
// innermost one (OnCloseTag DCHECKs it). In louis14 a box with no style has
// neither tag on the line (LineBreaker.handleOpenTag / handleCloseTag) but
// can be open where a line starts. So a close tag is matched to its box by
// node, and one with no open box is ignored.
func (s *InlineLayoutStateStack) OnCloseTagOf(node *html.Node) {
	if i := s.openBoxIndex(node); i > 0 {
		for len(s.stack) > i {
			s.OnCloseTag()
		}
	}
}

// openBoxIndex returns the index in the stack of the open inline box of node,
// or 0, the line box's, when it has none.
func (s *InlineLayoutStateStack) openBoxIndex(node *html.Node) int {
	for i := len(s.stack) - 1; i > 0; i-- {
		if s.stack[i].node == node {
			return i
		}
	}
	return 0
}

// OnEndPlaceItems ends the line: every box still open, innermost first, and
// then the line box, which aligns the descendants that waited for it.
// Mirrors blink::InlineLayoutStateStack::OnEndPlaceItems
// (inline_box_state.cc:435-457 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *InlineLayoutStateStack) OnEndPlaceItems() {
	for i := len(s.stack) - 1; i >= 0; i-- {
		s.EndBoxState(i)
	}
}

// EndBoxState applies the box's vertical-align and unites its metrics into
// its parent's, unless its position waits for an ancestor. Mirrors
// blink::InlineLayoutStateStack::EndBoxState (inline_box_state.cc:459-479 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *InlineLayoutStateStack) EndBoxState(stackIndex int) {
	box := &s.stack[stackIndex]
	if s.shouldCreateBoxFragment(stackIndex) {
		s.AddBoxData(box)
	}
	positionPending := s.ApplyBaselineShift(stackIndex)
	// We are done here if there is no parent box.
	if stackIndex == 0 {
		return
	}
	// Unite the metrics to the parent box.
	if !positionPending {
		s.stack[stackIndex-1].metrics.Unite(box.metrics)
	}
}

// shouldCreateBoxFragment reports that the closing box creates a box
// fragment: its style or a child asks for one (needsBoxFragment), or it holds
// nothing but empty items (InlineItemsBuilder::ExitInline,
// inline_items_builder.cc:1676-1696 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The line box and an atomic
// inline's state never do.
//
// Under the line-height quirk needsBoxFragment has it all (boxFragmentItems).
// Without the quirk louis14 takes a box as empty only when it holds nothing at
// all.
func (s *InlineLayoutStateStack) shouldCreateBoxFragment(stackIndex int) bool {
	box := &s.stack[stackIndex]
	if stackIndex == 0 || box.isAtomicInline || box.style == nil {
		return false
	}
	return box.needsBoxFragment || s.quirk == nil && s.itemCount(box) == 1
}

// ApplyBaselineShift applies the vertical-align of the box at stackIndex:
// it first aligns the descendants that waited for this box's size, then
// moves the box and its items by its own shift, or queues the box on the
// ancestor whose size its vertical-align needs. It reports whether the box's
// position is pending. Mirrors
// blink::InlineLayoutStateStack::ApplyBaselineShift (inline_box_state.cc:
// 1141-1354 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: the
// block-in-inline line wrapper (louis14 does not build its line here), SVG
// text's baseline-shift, and -webkit-baseline-middle (no css.VerticalAlign
// value).
func (s *InlineLayoutStateStack) ApplyBaselineShift(stackIndex int) (positionPending bool) {
	box := &s.stack[stackIndex]

	// Some 'vertical-align' values require the size of their parents. Align
	// all such descendant boxes that require the size of this box; they are
	// queued in pendingDescendants.
	var baselineShift float64
	if len(box.pendingDescendants) > 0 {
		hasTopOrBottom := false
		for i := range box.pendingDescendants {
			child := &box.pendingDescendants[i]
			if child.metrics.IsEmpty() {
				child.metrics = text.FontHeight{}
			}
			switch child.verticalAlign {
			case css.VerticalAlignTextTop:
				baselineShift = child.metrics.Ascent + s.TextTop(box)
			case css.VerticalAlignTextBottom:
				// The parent's font is taken without the text-fit scale
				// (inline_box_state.cc:1167-1172 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
				baselineShift = s.fontHeight(box.style).Descent - child.metrics.Descent
			default: // top, bottom
				hasTopOrBottom = true
				continue
			}
			child.metrics.Move(baselineShift)
			box.metrics.Unite(child.metrics)
			s.MoveInBlockDirection(baselineShift, child.fragmentStart, child.fragmentEnd)
		}
		// `top` and `bottom` need to be applied after all other values are
		// applied, because they align to the maximum metrics, but the maximum
		// metrics may depend on other pending descendants for this box.
		if hasTopOrBottom {
			maxMetrics := s.MetricsForTopAndBottomAlign(box)
			for i := range box.pendingDescendants {
				child := &box.pendingDescendants[i]
				switch child.verticalAlign {
				case css.VerticalAlignTop:
					baselineShift = child.metrics.Ascent - maxMetrics.Ascent
				case css.VerticalAlignBottom:
					baselineShift = maxMetrics.Descent - child.metrics.Descent
				default: // text-top, text-bottom
					continue
				}
				child.metrics.Move(baselineShift)
				box.metrics.Unite(child.metrics)
				s.MoveInBlockDirection(baselineShift, child.fragmentStart, child.fragmentEnd)
			}
		}
		box.pendingDescendants = nil
	}

	if box.style == nil {
		return false
	}
	verticalAlign := box.style.GetVerticalAlign()
	if verticalAlign == css.VerticalAlignBaseline {
		return false
	}

	if box.isTextCombine {
		// Text content in text-combine-upright:all is layout in horizontally,
		// so we don't need to move text combine box (:1219-1225): its
		// style's vertical-align: middle (css.AdjustStyleForCombinedText)
		// does not move it on the line.
		return false
	}

	// Check if there are any fragments to move.
	fragmentEnd := len(s.lineBox)
	if s.itemCount(box) == 0 {
		return false
	}

	// 'vertical-align' aligns boxes relative to themselves, to their parent
	// boxes, or to the line box, depends on the value.
	// If this box doesn't have a parent; i.e., this box is a line box,
	// 'vertical-align' has no effect.
	if stackIndex == 0 {
		return false
	}
	parentBox := &s.stack[stackIndex-1]

	switch verticalAlign {
	case css.VerticalAlignSub:
		baselineShift = parentFontSize(parentBox).DivInt(5).Add(layoutunit.New(1)).Float64()
	case css.VerticalAlignSuper:
		baselineShift = -parentFontSize(parentBox).DivInt(3).Add(layoutunit.New(1)).Float64()
	case css.VerticalAlignLength:
		// 'Percentages: refer to the 'line-height' of the element itself'.
		// https://www.w3.org/TR/CSS22/visudet.html#propdef-vertical-align
		baselineShift = -box.style.GetVerticalAlignOffset()
		if value, _ := box.style.Get("vertical-align"); strings.Contains(value, "%") && !isLineHeightFixed(box.style) {
			baselineShift = box.textFitScale.apply(baselineShift)
		}
	case css.VerticalAlignMiddle:
		// A box without metrics is centred on its baseline: the sides of an
		// empty FontHeight are the same (FontHeight::Empty,
		// platform/fonts/font_height.h:23-25 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		baselineShift = 0
		if !box.metrics.IsEmpty() {
			baselineShift = layoutunit.FromFloat64Round(box.metrics.Ascent - box.metrics.Descent).DivInt(2).Float64()
		}
		baselineShift -= layoutunit.FromFloat64Round(s.xHeight(parentBox.style) / 2).Float64()
	case css.VerticalAlignTop, css.VerticalAlignBottom:
		ancestor := s.topOrBottomAlignedAncestor(stackIndex)
		ancestor.pendingDescendants = append(ancestor.pendingDescendants,
			PendingPositions{box.fragmentStart, fragmentEnd, box.metrics, verticalAlign})
		return true
	default:
		// Other values (text-top, text-bottom) require the layout size of
		// the parent box.
		parentBox.pendingDescendants = append(parentBox.pendingDescendants,
			PendingPositions{box.fragmentStart, fragmentEnd, box.metrics, verticalAlign})
		return true
	}
	if !box.metrics.IsEmpty() {
		box.metrics.Move(baselineShift)
	}
	s.MoveInBlockDirection(baselineShift, box.fragmentStart, fragmentEnd)
	return false
}

// topOrBottomAlignedAncestor is the box of the stack below stackIndex that a
// top- or bottom-aligned box there is aligned in: "'top' and 'bottom' require
// the layout size of the nearest ancestor that has 'top' or 'bottom', or the
// line box if none" (ApplyBaselineShift, inline_box_state.cc:1353-1365 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *InlineLayoutStateStack) topOrBottomAlignedAncestor(stackIndex int) *InlineBoxState {
	ancestorIndex := stackIndex - 1
	for ancestorIndex > 0 && !isTopOrBottomAligned(s.stack[ancestorIndex].style) {
		ancestorIndex--
	}
	return &s.stack[ancestorIndex]
}

// parentFontSize is a box's computed font size as a LayoutUnit
// (ComputedStyle::ComputedFontSizeAsFixed), at the box's text-fit scale, which
// sub and super shift by a LayoutUnit fraction of (inline_box_state.cc:
// 1309-1325 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func parentFontSize(box *InlineBoxState) layoutunit.LayoutUnit {
	fontSize, _, _, _, _ := fontPropsFromStyle(box.style)
	return layoutunit.FromFloat64Round(box.textFitScale.apply(layoutunit.FromFloat64Round(fontSize).Float64()))
}

// xHeight is the x-height of a style's primary font (FontMetrics::XHeight),
// which vertical-align: middle centres a box on half of
// (inline_box_state.cc:1322-1329).
func (s *InlineLayoutStateStack) xHeight(style *css.Style) float64 {
	if style != nil && style.XHeight > 0 {
		return style.XHeight
	}
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	return text.FontXHeightFromFont(fontSize, resolvePrimaryFontPath(style, s.fonts))
}

// MetricsForTopAndBottomAlign is the height box's top- and bottom-aligned
// descendants are aligned to: the bounds of its "aligned subtree", the
// descendants that are neither, extended at the far edge when a top- or
// bottom-aligned descendant is taller. Mirrors
// blink::InlineLayoutStateStack::MetricsForTopAndBottomAlign
// (inline_box_state.cc:1379-1438 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *InlineLayoutStateStack) MetricsForTopAndBottomAlign(box *InlineBoxState) text.FontHeight {
	// metrics is the bounds of "aligned subtree", that is, bounds of
	// descendants that are not 'vertical-align: top' nor 'bottom'.
	// https://drafts.csswg.org/css2/visudet.html#propdef-vertical-align
	metrics := box.metrics

	// BoxData contains inline boxes to be created later. Take them into
	// account.
	for i := range s.boxDataList {
		boxData := &s.boxDataList[i]
		// Except when the box has `vertical-align: top` or `bottom`.
		if isTopOrBottomAligned(boxData.style) {
			continue
		}
		// The placeholder's block offset is the top position when the
		// baseline is at 0.
		blockOffset, blockSize, paddingOver, paddingUnder := s.boxFragmentPlaceholder(boxData.style, boxData.textFitScale)
		boxAscent := -(blockOffset + s.lineBox[boxData.fragmentStart])
		boxMetrics := text.FontHeight{Ascent: boxAscent, Descent: blockSize - boxAscent}
		// The top/bottom of inline boxes should not include their paddings.
		boxMetrics.Ascent -= paddingOver
		boxMetrics.Descent -= paddingUnder
		// Include the line-height property. The inline box has the height
		// of the font metrics without the line-height included, and the
		// line-height is not scaled by text-fit (inline_box_state.cc:1435 @
		// feb46ee808abee961e9321277b70b55697d3f8ad). No-quirks mode still
		// scales it, unlike Blink.
		lineHeightScale := boxData.textFitScale
		if s.quirk != nil {
			lineHeightScale = nil
		}
		over, under := calculateLeadingSpace(scaledLineHeight(boxData.style, boxData.style, lineHeightScale), boxMetrics.LineHeight())
		boxMetrics.AddLeading(text.FontHeight{Ascent: over, Descent: under})
		metrics.Unite(boxMetrics)
	}

	if metrics.IsEmpty() {
		metrics = text.FontHeight{}
	}

	// If the height of a box that has 'vertical-align: top' or 'bottom'
	// exceeds the height of the "aligned subtree", align the edge to the
	// "aligned subtree" and extend the other edge.
	maxMetrics := metrics
	for _, child := range box.pendingDescendants {
		if child.metrics.LineHeight() <= maxMetrics.LineHeight() {
			continue
		}
		switch child.verticalAlign {
		case css.VerticalAlignTop:
			maxMetrics = text.FontHeight{Ascent: metrics.Ascent, Descent: child.metrics.LineHeight() - metrics.Ascent}
		case css.VerticalAlignBottom:
			maxMetrics = text.FontHeight{Ascent: child.metrics.LineHeight() - metrics.Descent, Descent: metrics.Descent}
		}
	}
	return maxMetrics
}
