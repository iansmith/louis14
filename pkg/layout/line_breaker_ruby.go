package layout

// Sub-line breaking and the LineBreaker.handleRuby column handler.
// Together these implement Phase 2 of plan-css-ruby.md.
//
// Vetted against Chromium main @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.

// CreateSubLineInfo runs line breaking over a sub-range of items in
// LineBreakerMaxContent mode and returns a freshly-built LineInfo for
// that range. Used by handleRuby to build the base and annotation
// sub-LineInfos of a ruby column without affecting the outer
// LineBreaker's state. disableTrailingWhitespaceCollapsing is Blink's
// parameter of the same name: a base line keeps its trailing space
// (line_breaker.cc:3350-3352, :3532-3567 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// The sub-range is `items[startIdx:endIdx]`; the same TextContent /
// RuneLevels / ParagraphLevels are shared (so existing offsets in the
// items remain valid). The sub-LineBreaker uses MaxContent mode so
// sub-lines never wrap — ruby columns are atomic inlines from the
// outer line's perspective.
//
// Mirrors Blink's `CreateSubLineInfo` near `LineBreaker::HandleRuby`
// in `core/layout/inline/line_breaker.cc`.
func (lb *LineBreaker) CreateSubLineInfo(startIdx, endIdx int, disableTrailingWhitespaceCollapsing bool) *LineInfo {
	if startIdx < 0 || endIdx > len(lb.itemsData.Items) || startIdx >= endIdx {
		return &LineInfo{}
	}
	subData := &InlineItemsData{
		ContainerStyle:  lb.itemsData.ContainerStyle,
		TextContent:     lb.itemsData.TextContent,
		Items:           lb.itemsData.Items[startIdx:endIdx],
		RuneLevels:      lb.itemsData.RuneLevels,
		ParagraphLevels: lb.itemsData.ParagraphLevels,
		shaper:          lb.itemsData.shaper,
	}
	subLB := NewLineBreaker(subData, lb.ctx, lb.space, lb.fonts, LineBreakerMaxContent)
	subLB.parent = lb
	// A sub-line is on the first formatted line when its column is
	// (LineBreaker::PrepareNextLine, core/layout/inline/line_breaker.cc:
	// 815-822 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	subLB.useFirstLineStyle = lb.useFirstLineStyle
	// Tabs go to the stops of the block (:3606-3612 @ feb46ee8, which is not in
	// a9f50e52).
	subLB.tabStopOffset = lb.position + lb.appliedTextIndent + lb.tabStopOffset
	subLB.disableTrailingWhitespaceCollapsing = disableTrailingWhitespaceCollapsing
	sub := &LineInfo{}
	subLB.NextLine(sub)
	sub.endTextOffset = len(lb.itemsData.TextContent)
	if endIdx < len(lb.itemsData.Items) {
		sub.endTextOffset = lb.itemsData.Items[endIdx].StartOffset
	}
	return sub
}

// maxLineWidth is the inline size of a ruby column: the widest of its base
// line and annotation lines. Mirrors Blink's MaxLineWidth
// (inline/line_breaker.cc:334-341 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func maxLineWidth(baseLine *LineInfo, annotationLines []*LineInfo) float64 {
	width := baseLine.Width
	for _, a := range annotationLines {
		width = max(width, a.Width)
	}
	return width
}

// handleRuby processes the InlineItemOpenRubyColumn currently at
// lb.currentItemIndex. It builds base + annotation sub-LineInfos,
// computes the column's inline size (= max of base/annotation
// widths), appends a single InlineItemResult of kind RubyColumn to
// the outer line, and advances currentItemIndex past the matching
// InlineItemCloseRubyColumn.
//
// Returns false, with nothing done, for a column without ruby-text: its items
// are the line's.
//
// LineBreaker::HandleRuby, core/layout/inline/line_breaker.cc:3314-3486
// @ a9f50e52, :3365-3537 @ feb46ee8.
// Blink also breaks inside a column that does not fit (RubyBreakTokenData);
// here a column stays whole.
func (lb *LineBreaker) handleRuby(item *InlineItem, line *LineInfo) bool {
	idx := ParseRubyInInlineItems(lb.itemsData.Items, lb.currentItemIndex)
	if !idx.HasAnnotation() {
		// No ruby-text: the column needs no result of its own, and its
		// items are the line's (LineBreaker::HandleRuby, line_breaker.cc
		// :3328-3331 @ a9f50e52).
		return false
	}

	// Build the base sub-LineInfo over (column-open, base-end).
	// The leading InlineItemRubyLinePlaceholder is silently skipped
	// by the sub-LineBreaker (no dispatch case = no-op + advance).
	//
	// Each sub-line takes its line style and text-align as
	// blink::LineBreaker::AddRubyColumnResult gives them
	// (OverrideLineStyle, SetIsRubyBase / SetIsRubyText, UpdateTextAlign,
	// line_breaker.cc:3582-3598 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the ruby's style for the
	// base line (`*current_style_` where the column opens, :3583, which the
	// column-open item carries; an <rb> or other box inside the base is not
	// consulted), and for an annotation line the style of the ruby-text box
	// (`annotation_object.Style()`), which its placeholder item carries.
	baseLine := lb.CreateSubLineInfo(idx.ColumnStart+1, idx.BaseEnd, true)
	rubyStyle := lb.styleOf(item)
	baseLine.LineStyle = rubyStyle
	baseLine.IsRubyBase = true
	baseLine.TextAlign = baseLine.GetTextAlign()

	annoLine := lb.CreateSubLineInfo(idx.AnnotationStart+1, idx.ColumnEnd, false)
	annoLine.LineStyle = lb.itemsData.Items[idx.AnnotationStart].Style
	annoLine.IsRubyText = true
	annoLine.TextAlign = annoLine.GetTextAlign()
	annotationLines := []*LineInfo{annoLine}
	// The annotation is on the side its ruby's ruby-position names, in the
	// ruby's first-line style on the first line (line_breaker.cc:3600-3603 @
	// a9f50e52, :3657-3660 @ feb46ee8).
	positionList := []RubyPosition{rubyPositionOf(rubyStyle)}

	rubySize := maxLineWidth(baseLine, annotationLines)

	// The annotation may overhang the text beside the column
	// (LineBreaker::HandleRuby, line_breaker.cc:3369-3376 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	rubyIndex := len(line.Results)
	overhang := lb.getOverhang(rubySize, baseLine, annotationLines, line, rubyIndex)
	if !lb.canApplyStartOverhang(line, rubyIndex, rubyStyle, &overhang.Start) {
		overhang.Start = 0
	}

	// The start overhang is applied now and the end overhang is left for
	// the next text to take (LineBreaker::AddRubyColumnResult,
	// line_breaker.cc:3612-3636 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
	// narrowing the column's result (InlineItemResultRubyColumn.
	// baseInlineStartMargin).
	column := &InlineItemResultRubyColumn{
		BaseLine:              baseLine,
		AnnotationLines:       annotationLines,
		PositionList:          positionList,
		StartIndex:            lb.currentItemIndex,
		InlineSize:            rubySize,
		baseInlineStartMargin: -overhang.Start,
	}

	// The result's text is the base's and the annotation's (text_offset,
	// line_breaker.cc:3607 @ a9f50e52, :3664 @ feb46ee8).
	resultSize := column.resultInlineSize(rubySize)
	line.Results = append(line.Results, InlineItemResult{
		Item:               item,
		ItemIndex:          lb.currentItemIndex,
		TextStart:          item.StartOffset,
		TextEnd:            lb.itemsData.Items[idx.ColumnEnd].StartOffset,
		InlineSize:         resultSize,
		RubyColumn:         column,
		PendingEndOverhang: overhang.End,
	})
	if overhang.End > 0 {
		lb.maybeHaveEndOverhang = true
	}
	line.HasContent = true
	line.RubyColumns = append(line.RubyColumns, column)
	lb.position += resultSize
	lb.trailingWhitespace = whitespaceUnknown

	lb.moveTo(idx.ColumnEnd+1, lb.itemsData.Items[idx.ColumnEnd].EndOffset)
	return true
}
