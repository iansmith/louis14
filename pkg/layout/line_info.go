package layout

import "louis14/pkg/css"

// LineInfo represents a complete line produced by the LineBreaker.
// Ported from Blink's LineInfo (line_info.h).
type LineInfo struct {
	// Results are the item results making up this line.
	Results []InlineItemResult
	// Width is the actual used width of the line content.
	Width float64
	// AvailableWidth is the space available for this line.
	AvailableWidth float64
	// TextAlign is the computed text-align for this line.
	TextAlign string
	// BaseDirection is the base direction of the line's bidi paragraph
	// (LineBreaker.computeBaseDirection).
	BaseDirection Direction
	// IsLastLine is true if this is the final line.
	IsLastLine bool
	// HasForcedBreak is true if the line ends with a forced break (BR, newline).
	HasForcedBreak bool
	// HasContent is true when at least one visible item (text or atomic inline)
	// has been committed to this line. Maintained incrementally by handleText,
	// breakTextAtWord, and handleAtomicInline so breakTextAtWord can test for
	// prior visible content in O(1) instead of scanning Results.
	// Mirrors Blink's LineInfo::HasContent().
	HasContent bool
	// trailingSpacesStart is the number of results before the line's trailing
	// spaces while it is sized to min-content, and 0 when it is not in them.
	trailingSpacesStart int
	// canBreakInTrailingSpaces is whether the line can break at
	// trailingSpacesStart, whatever the result before it is: Blink sets
	// can_break_after on the last result, "even if it was nowrap"
	// (HandleTrailingSpaces, core/layout/inline/line_breaker.cc:2467-2470,
	// :2512-2513 @ a9f50e52, :2502-2505, :2547-2548 @ feb46ee8).
	canBreakInTrailingSpaces bool
	// spacesBeforeFloat is the number of results up to a float that took the
	// room of the spaces before it, 0 without one. A break before that float
	// no longer fits, so HandleOverflow looks for an earlier one first
	// (width_to_rewind > 0, core/layout/inline/line_breaker.cc:4096-4102 @
	// a9f50e52, :4165-4171 @ feb46ee8).
	spacesBeforeFloat int
	// rewoundTo is the number of results the line was last rewound to, 0 if it
	// was not. What spaces those end in is found out again (Rewind leaves
	// trailing_whitespace_ at kUnknown, core/layout/inline/line_breaker.cc:4442
	// @ a9f50e52, :4511 @ feb46ee8).
	rewoundTo int
	// spacesOverflow is true when the spaces that end the line do not hang but
	// overflow it, with no opportunity to go back to
	// (nonOverflowingHangWidth).
	spacesOverflow bool
	// HasOverflow is true when the content does not fit the line, and no
	// opportunity to break lets it (LineInfo::HasOverflow, core/layout/inline/
	// line_info.h:182-183 @ a9f50e52, :176-177 @ feb46ee8). Set by finishLine.
	HasOverflow bool
	// overflowBreakTypeItem is the index of the item to look back from for the
	// type break_iterator_ had where HandleOverflow found no opportunity
	// (breakTypeAfterItem); meaningful only if HasOverflow.
	overflowBreakTypeItem int
	// continuesAtStart is true when a negative start edge took a min-content
	// line that was over back to its start, so that text goes on there
	// (HandleOpenTag, core/layout/inline/line_breaker.cc:3955-3964 @ a9f50e52,
	// :4024-4033 @ feb46ee8).
	continuesAtStart bool
	// HangWidth is the inline size of the white space hanging at the end
	// of the line: blink::LineInfo::HangWidth (inline/line_info.h:162 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), set by finishLine
	// (computeTrailingSpaceWidth). The line box is narrower by it
	// (createLineBoxEx).
	HangWidth float64

	// endOffsetForJustify is where in the text the part of the line that
	// justification expands ends: before the spaces that hang
	// (LineInfo::EndOffsetForJustify, core/layout/inline/line_info.h:221 @
	// a9f50e52, :215 @ feb46ee8).
	endOffsetForJustify int

	// LineStyle is the style a ruby base or ruby text line is aligned with:
	// blink::LineInfo::line_style_ as LineBreaker::AddRubyColumnResult
	// overrides it (third_party/blink/renderer/core/layout/inline/
	// line_breaker.cc:3583, :3596 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the ruby's style for a base
	// line and the ruby-text box's own for an annotation line. Set by
	// handleRuby; nil on any other line, whose alignment comes from the
	// block's style in inline layout.
	LineStyle *css.Style
	// IsRubyBase is true if this LineInfo is the sub-line of a ruby
	// column's base. Set by LineBreaker.CreateSubLineInfo when building
	// the column payload in handleRuby. Mirrors Blink's
	// LineInfo::SetIsRubyBase (line_info.h).
	IsRubyBase bool
	// IsRubyText is true if this LineInfo is the sub-line of a ruby
	// column's annotation (`<rt>`). Set by LineBreaker.CreateSubLineInfo.
	// Mirrors Blink's LineInfo::SetIsRubyText.
	IsRubyText bool
	// IsBlockInInline is true for the line that holds a block-in-inline
	// item, alone. Mirrors Blink's LineInfo::IsBlockInInline
	// (inline/line_info.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	IsBlockInInline bool

	// RubyColumns is the set of ruby columns on this (top-level) line —
	// the InlineItemResultRubyColumn payloads emitted by handleRuby for
	// this line, in order. Consumed by UpdateRubyColumnInlinePositions
	// + RubyBlockPositionCalculator during inline layout.
	RubyColumns []*InlineItemResultRubyColumn
}

// widthForAlignment is the line's inline size without the spaces that hang at
// its end (LineInfo::WidthForAlignment, core/layout/inline/line_info.h:157-158
// @ a9f50e52 and feb46ee8).
func (line *LineInfo) widthForAlignment() float64 {
	return line.Width - line.HangWidth
}

// nonOverflowingHangWidth returns the part of the line's width that does not
// make it overflow its opportunity: the spaces that hang, except where
// HandleOverflow found no opportunity before them (LineInfo::SetHasOverflow,
// core/layout/inline/line_breaker.cc:4258 @ a9f50e52, :4327 @ feb46ee8).
func (line *LineInfo) nonOverflowingHangWidth() float64 {
	if line.spacesOverflow {
		return 0
	}
	return line.HangWidth
}

// GetTextAlign is blink::LineInfo::GetTextAlign for a ruby line
// (third_party/blink/renderer/core/layout/inline/line_info.cc:109-125 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a ruby base is justified, and
// so is ruby text whose ruby-align is space-between, or space-around with a
// text-align of start (the initial value) or justify; otherwise the line
// style's text-align applies. A ruby line is one whole line, so that is the
// last-line value (ComputedStyle::GetTextAlign(is_last_line),
// core/style/computed_style.cc:1824-1855): text-align-last, or for `auto`
// text-align with justify falling back to start. handleRuby stores the
// result in TextAlign, as LineInfo::UpdateTextAlign does (line_info.cc:
// 275-276). Lines that are not ruby lines get TextAlign from the block's
// style in inline layout and do not call this.
func (line *LineInfo) GetTextAlign() string {
	if line.IsRubyBase {
		return "justify"
	}
	textAlign, textAlignLast := "start", "auto"
	rubyAlign := css.RubyAlignSpaceAround
	if line.LineStyle != nil {
		if ta, ok := line.LineStyle.Get("text-align"); ok {
			textAlign = ta
		}
		textAlignLast = line.LineStyle.GetTextAlignLast()
		rubyAlign = line.LineStyle.GetRubyAlign()
	}
	if line.IsRubyText {
		if (rubyAlign == css.RubyAlignSpaceAround && (textAlign == "start" || textAlign == "justify")) ||
			rubyAlign == css.RubyAlignSpaceBetween {
			return "justify"
		}
	}
	switch {
	case textAlignLast != "auto":
		return textAlignLast
	case textAlign == "justify":
		return "start"
	}
	return textAlign
}

// textStart returns the offset the line's first result starts at.
func (line *LineInfo) textStart() int {
	if first := &line.Results[0]; first.Item.Type == InlineItemText {
		return first.TextStart
	}
	return line.Results[0].Item.StartOffset
}
