package layout

import "louis14/pkg/css"

// InlineItemResult is the measured output of line breaking for one item
// within a line. Transient — produced by LineBreaker, consumed by
// InlineLayoutAlgorithm.
//
// Ported from Blink's InlineItemResult (inline_item_result.h).
type InlineItemResult struct {
	// Item is the source InlineItem.
	Item *InlineItem
	// ItemIndex is the index into InlineItemsData.Items.
	ItemIndex int
	// logicalIndex is the result's place in its line before ReorderLineVisual
	// put the line in visual order; zero on a line that was not reordered.
	// See logicalOrder.
	logicalIndex int
	// hasOnlyBidiTrailingSpaces is set on the spaces that end a line, which
	// are at the paragraph's level (InlineItemResult::
	// has_only_bidi_trailing_spaces, core/layout/inline/inline_item_result.h:177
	// @ feb46ee8).
	hasOnlyBidiTrailingSpaces bool
	// hasOnlyPreWrapTrailingSpaces is set on the preserved spaces
	// handleTrailingSpaces ends a line with, which hang
	// (InlineItemResult::has_only_pre_wrap_trailing_spaces,
	// core/layout/inline/inline_item_result.h:171 @ a9f50e52 and @ feb46ee8).
	hasOnlyPreWrapTrailingSpaces bool
	// keepsSize is set on text of a line sized to min-content whose InlineSize
	// is not the size of all its text: it is that of the widest of its words,
	// or leaves out the preserved spaces that end the line. Measuring the text
	// again beside its neighbours would lose that (LineBreaker::
	// HandleTextForFastMinContent and HandleTrailingSpaces,
	// core/layout/inline/line_breaker.cc:1990-2010 and :2498-2510 @ a9f50e52,
	// :2031-2051 and :2533-2545 @ feb46ee8).
	keepsSize bool
	// expansions is where justification widened the text, in the order it was
	// given out (LineInfo.justify); InlineSize includes it.
	expansions []textExpansion
	// TextStart and TextEnd are the portion of text used (may be a
	// sub-range of the InlineItem if broken mid-item).
	TextStart int
	TextEnd   int
	// InlineSize is the measured inline size of this result.
	InlineSize float64
	// LayoutResult is set for atomic inlines (inline-block, replaced).
	LayoutResult *LayoutResult
	// Margins holds the margins for open/close tags.
	Margins LogicalEdges
	// CanBreakAfter is whether the line can break after this result
	// (can_break_after, core/layout/inline/inline_item_result.h:165 @ feb46ee8
	// and @ a9f50e52). Every result of a line NextLine has returned to be
	// laid out (LineBreakerContent) has it. On a line that is being broken, or
	// that only sizes its block, only the results the line breaker has
	// answered for: read it with LineBreaker.resultCanBreakAfter there. The
	// results of the lines of a ruby column (RubyColumn.BaseLine,
	// AnnotationLines) do not have it: their own breaker made them, and it
	// does not wrap (LineBreakerMaxContent).
	CanBreakAfter bool
	// hyphen is the hyphen shown after text that was broken at a soft hyphen
	// (U+00AD) or auto-hyphenation point, whose inline size InlineSize includes
	// (InlineItemResult::hyphen, core/layout/inline/inline_item_result.h:135 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and feb46ee8).
	hyphen hyphenResult
	// justified is set on a text that justification widened, and on the parts
	// cut from it (cutJustifiedText): their InlineSize is what justification
	// made of it, with no letter-spacing to add after it.
	justified bool
	// softHyphenSpacing is the letter-spacing that InlineSize has for soft
	// hyphens, where the line's text was shaped as one (leftOutSpacing).
	softHyphenSpacing float64
	// hyphenated is set on text a hyphen was added to, and stays when the
	// hyphen is removed because the line goes on (restoreLastHyphen).
	// InlineItemResult::is_hyphenated beside hyphen (core/layout/inline/
	// inline_item_result.h:207 @ a9f50e52 and @ feb46ee8).
	hyphenated bool
	// breakAfterKnown is set where the line breaker has answered for
	// CanBreakAfter with more than the text after the result tells: at an
	// opportunity inside an item and in trailing spaces.
	breakAfterKnown bool
	// mayBreakInside is set on text that has more than one part to break
	// into: InlineItemResult::may_break_inside (core/layout/inline/
	// inline_item_result.h:161 @ a9f50e52 and @ feb46ee8).
	mayBreakInside bool
	// noShapeResult is set on text that overflows and was not measured, as
	// the line is broken again before it: an InlineItemResult of text with no
	// shape_result (LineBreaker::BreakText, core/layout/inline/
	// line_breaker.cc:1668-1672 @ a9f50e52, :1704-1708 @ feb46ee8, with
	// ShapingLineBreaker::kNoResultIfOverflow).
	noShapeResult bool
	// RubyColumn is non-nil when this result is a ruby column produced
	// by LineBreaker.handleRuby. Mirrors Blink's
	// InlineItemResult::RubyColumn
	// (`core/layout/inline/inline_item_result_ruby_column.h`).
	RubyColumn *InlineItemResultRubyColumn
	// PendingEndOverhang is, on a ruby column's result, the end overhang
	// the next text on the line may still take: InlineItemResult::
	// pending_end_overhang (LineBreaker::AddRubyColumnResult,
	// inline/line_breaker.cc:3617-3620; CommitPendingEndOverhang,
	// inline/ruby_utils.cc:504-627 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	PendingEndOverhang float64
	// PositionedFloat is set on a float the line breaker positioned on this
	// line, and ExclusionSpaceBeforePositionFloat is the exclusion space
	// before it, restored when the line rewinds past it. HasUnpositionedFloats
	// is set on a float pushed after the line, positioned at its block-end.
	// Mirror InlineItemResult::positioned_float,
	// exclusion_space_before_position_float and has_unpositioned_floats
	// (inline/inline_item_result.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	PositionedFloat                   bool
	ExclusionSpaceBeforePositionFloat *ExclusionSpace
	HasUnpositionedFloats             bool
	// availableWidthBeforePositionFloat is the line's available width before
	// PositionedFloat narrowed it: the room that the results before it had.
	availableWidthBeforePositionFloat float64
	// Style is a per-line style override. When non-nil, it replaces
	// Item.Style for THIS line only (the underlying InlineItem is shared
	// across lines and must not be mutated). Set by applyFirstLineStyles
	// for items that land on the first formatted line, so that the same
	// InlineItem appearing on a later line still uses its original style.
	// Mirrors Blink's FirstLineStyleIterator
	// (`core/css/first_line_style_iterator.cc`) which yields a per-fragment
	// style without mutating the source LayoutObject style.
	Style *css.Style
}

// EffectiveStyle returns the style that applies to this result. The per-line
// Style override (set by ::first-line application) wins over Item.Style; this
// preserves the shared InlineItem's original style for use on other lines.
func (r *InlineItemResult) EffectiveStyle() *css.Style {
	if r.Style != nil {
		return r.Style
	}
	if r.Item != nil {
		return r.Item.Style
	}
	return nil
}

// advance is how far the result moves the position: its inline size and, of an
// atomic inline, the margins too, which InlineSize leaves out (Blink's
// inline_size has them, HandleAtomicInline, core/layout/inline/
// line_breaker.cc:3150 @ a9f50e52, :3189 @ feb46ee8).
func (r *InlineItemResult) advance() float64 {
	if r.Item.Type != InlineItemAtomicInline {
		return r.InlineSize
	}
	return r.InlineSize + r.Margins.InlineStart + r.Margins.InlineEnd
}
