package layout

import (
	"strings"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/text"
)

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
	// spacingBefore is the space justification put on the line-left side of an
	// atomic inline or a ruby column; InlineSize includes it (InlineItemResult::
	// spacing_before, set by justifyResults).
	spacingBefore float64
	// TextStart and TextEnd are the portion of text used (may be a
	// sub-range of the InlineItem if broken mid-item).
	TextStart int
	TextEnd   int
	// shapeResult is the shape result of the text from TextStart to TextEnd,
	// with its letter-spacing and word-spacing and, once the line is justified,
	// its expansion, without its hyphen; nil on a line that is broken quickly to
	// size its block to min-content
	// (InlineItemResult::shape_result, core/layout/inline/
	// inline_item_result.h:130 @ a9f50e52 and @ feb46ee8).
	shapeResult *text.ShapeResultView
	// isStartOfParagraph is set on the first text of a line that starts a
	// paragraph, whatever is before it on the line: LineInfo::
	// IsStartOfParagraph with the is_first_text of LineFitter::FitLine (core/
	// layout/inline/line_info.h:60 and text_fit_utils.cc:480-520 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	isStartOfParagraph bool
	// InlineSize is the measured inline size of this result.
	InlineSize float64
	// textFitScale is how text-fit scales the text; InlineSize does not have it
	// (InlineItemResult::text_fit_scale, core/layout/inline/
	// inline_item_result.h:156 @ a9f50e52 and @ feb46ee8).
	textFitScale *TextFitScale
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
	// rubyBaseBlockShift is, under the line-height quirk, how far the line moves
	// a top- or bottom-aligned atomic inline of a ruby base toward the block-end
	// from the baseline of its ruby column (computeLineMetricsEx). Nil for any
	// other.
	rubyBaseBlockShift *float64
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

// markStartOfParagraph sets isStartOfParagraph on the first text of the line.
func (line *LineInfo) markStartOfParagraph() {
	for i := range line.Results {
		if r := &line.Results[i]; r.Item.Type == InlineItemText && r.TextStart < r.TextEnd {
			r.isStartOfParagraph = true
			return
		}
	}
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

// usedFonts are the fonts the text of r is set in, which its line metrics and
// em height are taken from (ShapeResultView::UsedFonts, platform/fonts/shaping/
// shape_result_view.cc:383 @ a9f50e52, :397 @ feb46ee8); tabs and line breaks
// have none.
func (r *InlineItemResult) usedFonts() []text.UsedFont {
	if r.shapeResult == nil || r.Item.isTab() {
		return nil
	}
	return r.shapeResult.UsedFonts()
}

// scaledUsedFonts are usedFonts at the sizes text-fit sets them in, where the
// shape result of r keeps the unscaled ones (TextFitScale.FontScale).
func (r *InlineItemResult) scaledUsedFonts() []text.UsedFont {
	fonts := r.usedFonts()
	if r.textFitScale != nil {
		for i := range fonts {
			fonts[i].FontSize *= r.textFitScale.FontScale
		}
	}
	return fonts
}

// primaryUsedFont is the primary font of style (resolvePrimaryFontPath) at its
// size, as text.ShapeResult.UsedFonts has the fonts of a text.
func primaryUsedFont(style *css.Style, fonts text.FontConfig) text.UsedFont {
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	return text.UsedFont{FontPath: resolvePrimaryFontPath(style, fonts), FontSize: fontSize}
}

// fragmentShapeResult is the shape result the text fragment of r keeps: r's,
// without the soft hyphens, which a fragment does not show (shown is its text),
// at offsets from 0.
// Blink's fragment has r's ShapeResultView itself, at the offsets of the text
// content (LogicalLineItem::shape_result, core/layout/inline/
// logical_line_item.h:233 @ a9f50e52 and @ feb46ee8); louis14's fragments have
// their own text (TextContent).
func (r *InlineItemResult) fragmentShapeResult(textContent, shown string, fonts text.FontConfig) *text.ShapeResult {
	start, end := r.TextStart, r.TextEnd
	segments := []text.ShapeResultViewSegment{{Result: text.CreateEmptyShapeResult(r.shapeResult)}}
	for start < end {
		n := strings.IndexRune(textContent[start:end], text.SoftHyphen)
		if n < 0 {
			n = end - start
		}
		if n > 0 {
			segments = append(segments, text.ShapeResultViewSegment{Result: r.shapeResult, StartIndex: start, EndIndex: start + n})
		}
		start += n + utf8.RuneLen(text.SoftHyphen)
	}
	return coverText(text.NewShapeResultView(segments...).CreateShapeResult(), shown, r.EffectiveStyle(), fonts)
}

// shapeResultPart is the part of result, that of a text fragment, for content,
// the text from offset start of the fragment's, at offsets from 0.
func shapeResultPart(result *text.ShapeResult, content string, start int, style *css.Style, fonts text.FontConfig) *text.ShapeResult {
	if result == nil || start == 0 && len(content) == result.NumCharacters() {
		return result
	}
	part := result.SubRange(start, start+len(content)).CopyAdjustedOffset(0)
	return coverText(part, content, style, fonts)
}

// coverText makes the runs of result, the shape result of content cut out of
// that of a longer text, hold all characters of content, for paint, which
// draws a fragment from a result that does not as a string (shapeResultCovers
// in pkg/render). The characters of a glyph that belongs to the text before
// content, as the last ones of a ligature over a tag, have no run; they join
// the one beside them, or have one without glyphs if content has no others.
// No Blink analog: a fragment is painted from its result, which "may not
// contain all characters of the text" (TextFragmentPaintInfo::shape_result,
// platform/fonts/text_fragment_paint_info.h:32-34 @
// feb46ee808abee961e9321277b70b55697d3f8ad). It goes away with the last text
// that paint draws as a string (shapeResultToDraw in pkg/render): such a text
// takes its fonts from the runs (fontRuns), which must hold all of it.
func coverText(result *text.ShapeResult, content string, style *css.Style, fonts text.FontConfig) *text.ShapeResult {
	if content == "" {
		return result
	}
	if len(result.Runs) == 0 {
		font := primaryUsedFont(style, fonts)
		result.Runs = []text.ShapeResultRun{{
			FontPath:      font.FontPath,
			FontSize:      font.FontSize,
			NumCharacters: len(content),
			RTL:           result.Direction() == geometry.DirectionRTL,
		}}
		return result
	}
	covered := 0
	for i := range result.Runs {
		run := &result.Runs[i]
		if i == 0 {
			run.NumCharacters += run.StartIndex
			run.StartIndex = 0
		} else {
			result.Runs[i-1].NumCharacters += run.StartIndex - covered
		}
		covered = run.EndIndex()
	}
	result.Runs[len(result.Runs)-1].NumCharacters += len(content) - covered
	return result
}

// widthInResult is the inline size of the text from offset start to end in
// result, by the positions of its characters, whether the edges are safe to
// break or not (ShapeResult::CachedWidth, platform/fonts/shaping/
// shape_result.cc:2364 @ a9f50e52, :2649 @ feb46ee8).
func widthInResult(result *text.ShapeResult, start, end int) float64 {
	result.EnsurePositionData()
	return result.CachedWidth(start, end).Float64()
}
