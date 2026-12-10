package layout

import "louis14/pkg/css"

// Sub-line breaking and the LineBreaker.handleRuby column handler.
// Together these implement Phase 2 of plan-css-ruby.md.
//
// Vetted against Chromium main @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.

// rubyBaseLineStyle returns the line style of a ruby column's base line: the
// style its ruby-align is read from. Blink uses the line breaker's current
// style where the column opens, the ruby's
// (`base_line.OverrideLineStyle(*current_style_)`,
// blink::LineBreaker::AddRubyColumnResult, third_party/blink/renderer/core/
// layout/inline/line_breaker.cc:3583 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which the column-open item
// carries.
//
// no Blink analog for the second step: when the ruby's ruby-align is the
// initial value, the style of the first inline box in the base (an <rb>)
// that sets another one is used instead. Blink ignores ruby-align on <rb>;
// css-ruby/ruby-align-001a.html, which Chrome fails, expects it to count.
func rubyBaseLineStyle(columnOpenItem *InlineItem, baseLine *LineInfo) *css.Style {
	var rubyStyle *css.Style
	if columnOpenItem != nil {
		rubyStyle = columnOpenItem.Style
	}
	if rubyStyle != nil && rubyStyle.GetRubyAlign() != css.RubyAlignSpaceAround {
		return rubyStyle
	}
	if baseLine != nil {
		for _, r := range baseLine.Results {
			if r.Item == nil || r.Item.Type != InlineItemOpenTag || r.Item.Style == nil {
				continue
			}
			if r.Item.Style.GetRubyAlign() != css.RubyAlignSpaceAround {
				return r.Item.Style
			}
		}
	}
	return rubyStyle
}

// CreateSubLineInfo runs line breaking over a sub-range of items in
// LineBreakerMaxContent mode and returns a freshly-built LineInfo for
// that range. Used by handleRuby to build the base and annotation
// sub-LineInfos of a ruby column without affecting the outer
// LineBreaker's state.
//
// The sub-range is `items[startIdx:endIdx]`; the same TextContent /
// RuneLevels / ParagraphLevels are shared (so existing offsets in the
// items remain valid). The sub-LineBreaker uses MaxContent mode so
// sub-lines never wrap — ruby columns are atomic inlines from the
// outer line's perspective.
//
// Mirrors Blink's `CreateSubLineInfo` near `LineBreaker::HandleRuby`
// in `core/layout/inline/line_breaker.cc`.
func (lb *LineBreaker) CreateSubLineInfo(startIdx, endIdx int) *LineInfo {
	if startIdx < 0 || endIdx > len(lb.itemsData.Items) || startIdx >= endIdx {
		return &LineInfo{}
	}
	subData := &InlineItemsData{
		ContainerStyle:  lb.itemsData.ContainerStyle,
		TextContent:     lb.itemsData.TextContent,
		Items:           lb.itemsData.Items[startIdx:endIdx],
		RuneLevels:      lb.itemsData.RuneLevels,
		ParagraphLevels: lb.itemsData.ParagraphLevels,
	}
	subLB := NewLineBreaker(subData, lb.ctx, lb.space, lb.fonts, LineBreakerMaxContent)
	subLB.parent = lb
	sub := &LineInfo{}
	subLB.NextLine(sub)
	return sub
}

// capTextCombineSubLineWidth caps the width of a sub-line to 1em if it
// contains any items with text-combine-upright: all in a vertical writing mode.
// Mirrors Blink's inline_layout_algorithm.cc:~1270 constraint.
func capTextCombineSubLineWidth(subLine *LineInfo, columnOpenStyle *css.Style, isVerticalMode bool) {
	if !isVerticalMode || subLine == nil {
		return
	}
	// Check if any result item has text-combine-upright: all.
	hasTextCombine := false
	for _, r := range subLine.Results {
		if r.Item != nil && r.Item.Style != nil && r.Item.Style.GetTextCombineUpright() {
			hasTextCombine = true
			break
		}
	}
	if !hasTextCombine {
		return
	}
	// Cap the width to 1em (parent font-size).
	oneEm := columnOpenStyle.GetFontSize()
	if subLine.Width > oneEm {
		subLine.Width = oneEm
	}
}

// handleRuby processes the InlineItemOpenRubyColumn currently at
// lb.currentItemIndex. It builds base + annotation sub-LineInfos,
// computes the column's inline size (= max of base/annotation
// widths), appends a single InlineItemResult of kind RubyColumn to
// the outer line, and advances currentItemIndex past the matching
// InlineItemCloseRubyColumn.
//
// Returns true if the column doesn't fit and the line should end
// before it (then the column is re-processed on the next line).
//
// Mirrors Blink's `LineBreaker::HandleRuby` at
// `core/layout/inline/line_breaker.cc:3278-3449`. Phase 2 implements
// the fits-in-line path; the proportional-break + `RubyBreakTokenData`
// branch at `:3372-3438` is deferred to Phase 7.
func (lb *LineBreaker) handleRuby(item *InlineItem, line *LineInfo) bool {
	idx := ParseRubyInInlineItems(lb.itemsData.Items, lb.currentItemIndex)

	// Build the base sub-LineInfo over (column-open, base-end).
	// The leading InlineItemRubyLinePlaceholder is silently skipped
	// by the sub-LineBreaker (no dispatch case = no-op + advance).
	//
	// Each sub-line takes its line style and text-align as
	// blink::LineBreaker::AddRubyColumnResult gives them
	// (OverrideLineStyle, SetIsRubyBase / SetIsRubyText, UpdateTextAlign,
	// line_breaker.cc:3582-3598 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the ruby's style for the
	// base line, and for an annotation line the style of the ruby-text box
	// (`annotation_object.Style()`), which its placeholder item carries.
	baseLine := lb.CreateSubLineInfo(idx.ColumnStart+1, idx.BaseEnd)
	baseLine.LineStyle = rubyBaseLineStyle(item, baseLine)
	baseLine.IsRubyBase = true
	baseLine.TextAlign = baseLine.GetTextAlign()

	var annotationLines []*LineInfo
	if idx.HasAnnotation() {
		annoLine := lb.CreateSubLineInfo(idx.AnnotationStart+1, idx.ColumnEnd)
		annoLine.LineStyle = lb.itemsData.Items[idx.AnnotationStart].Style
		annoLine.IsRubyText = true
		annoLine.TextAlign = annoLine.GetTextAlign()
		annotationLines = append(annotationLines, annoLine)
	}

	// Cap text-combine sub-line widths to 1em in vertical mode.
	// Mirrors Blink's inline_layout_algorithm.cc:~1270.
	isVerticalMode := lb.space.WritingDirection.UsesCentralBaseline()
	if item.Style != nil {
		capTextCombineSubLineWidth(baseLine, item.Style, isVerticalMode)
		for _, a := range annotationLines {
			capTextCombineSubLineWidth(a, item.Style, isVerticalMode)
		}
	}

	// rubySize = max(base.Width, annotations[i].Width...).
	rubySize := baseLine.Width
	for _, a := range annotationLines {
		if a.Width > rubySize {
			rubySize = a.Width
		}
	}

	// Check fit and break-before if needed. Mirrors the atomic-inline
	// fit check in handleAtomicInline. Phase 2 doesn't yet attempt
	// proportional-break inside the column (Phase 7). The
	// `mode != LineBreakerMaxContent` guard is for the OUTER mode:
	// the sub-LineBreakers built by CreateSubLineInfo always run in
	// MaxContent so they never reach this branch — they're a separate
	// LineBreaker instance, not this one.
	remaining := lb.availableWidth - lb.position
	if rubySize > remaining && len(line.Results) > 0 && lb.mode != LineBreakerMaxContent {
		return true
	}

	column := &InlineItemResultRubyColumn{
		BaseLine:        baseLine,
		AnnotationLines: annotationLines,
		StartIndex:      lb.currentItemIndex,
		InlineSize:      rubySize,
	}

	line.Results = append(line.Results, InlineItemResult{
		Item:          item,
		ItemIndex:     lb.currentItemIndex,
		InlineSize:    rubySize,
		RubyColumn:    column,
		CanBreakAfter: true,
	})
	line.HasContent = true
	line.RubyColumns = append(line.RubyColumns, column)
	lb.position += rubySize
	line.Width = lb.position

	// Advance currentItemIndex to the CloseRubyColumn. The outer
	// NextLine loop will increment past it.
	lb.currentItemIndex = idx.ColumnEnd
	return false
}
