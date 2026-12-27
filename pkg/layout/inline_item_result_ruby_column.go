package layout

import "louis14/pkg/css"

// RubyPosition is blink::RubyPosition: the side of its base a ruby annotation
// is on.
type RubyPosition int

const (
	RubyPositionOver RubyPosition = iota
	RubyPositionUnder
)

// rubyPositionOf is the side the annotations of a ruby with style go on.
func rubyPositionOf(style *css.Style) RubyPosition {
	if style != nil && style.IsRubyPositionUnder() {
		return RubyPositionUnder
	}
	return RubyPositionOver
}

// InlineItemResultRubyColumn is the per-column payload attached to the
// single InlineItemResult that the LineBreaker emits for a ruby column.
// It carries the base sub-LineInfo and one annotation sub-LineInfo per
// `<rt>` so the inline layout algorithm can lay out the base on the
// main baseline and stack annotations above/below.
//
// Ported from Blink's InlineItemResult::RubyColumn — declared in its
// own header `core/layout/inline/inline_item_result_ruby_column.h`
// rather than alongside the other ruby utilities in `ruby_utils.h`.
// Vetted against Chromium main @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
//
// A base or annotation line can hold ruby columns of its own, as results
// with their own RubyColumn: the sub-line breaker makes them
// (LineBreaker.handleRuby), RubyBlockPositionCalculator puts each
// annotation on the ruby line of its RubyLevel, and
// rubyColumnEmitter.emitRubyColumnFragments emits them.
type InlineItemResultRubyColumn struct {
	// BaseLine is the sub-LineInfo for the column's base content.
	BaseLine *LineInfo

	// AnnotationLines holds one sub-LineInfo per `<rt>` within the
	// column. Empty for a placeholder-only column (a `<ruby>` with no
	// `<rt>`), which the LineBreaker dispatch skips outright (mirrors
	// `line_breaker.cc:1082-1093`).
	AnnotationLines []*LineInfo

	// PositionList is the side of the base each annotation line is on,
	// parallel to AnnotationLines: InlineItemResultRubyColumn::position_list,
	// the ruby-position of the ruby the annotation belongs to
	// (LineBreaker::AddRubyColumnResult, line_breaker.cc:3599-3603 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	PositionList []RubyPosition

	// StartIndex is the index into InlineItemsData.Items of the
	// InlineItemOpenRubyColumn that opened this column. Used by
	// downstream consumers (UpdateRubyColumnInlinePositions,
	// RubyBlockPositionCalculator) to reconstruct column ordering.
	StartIndex int

	// InlineSize is the column's inline contribution to the line —
	// `max(BaseLine.Width, AnnotationLines[i].Width...)` (mirrors
	// `ruby_size = MaxLineWidth(base, annotations)` in
	// `line_breaker.cc:3278-3449` HandleRuby).
	InlineSize float64

	// EndOverhang is how far `ruby-overhang: spaces` has let the column's
	// annotation overhang the white space after it, which the next column's
	// start overhang must not reach into: InlineItemResultRubyColumn::
	// end_overhang (CommitPendingEndOverhang, ruby_utils.cc:621;
	// GetOverhang, :335-341, :430-432 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	EndOverhang float64

	// baseInlineStartMargin and baseInlineEndMargin are the overhang
	// applied on each side of the column, zero or negative: the
	// margins.inline_start of the base line's first ruby-line placeholder
	// and the margins.inline_end of its last (LineBreaker::
	// AddRubyColumnResult, line_breaker.cc:3622-3635;
	// CommitPendingEndOverhang, ruby_utils.cc:565, :625 @ same SHA), which
	// LogicalLineBuilder::HandleItemResults turns into the placeholders'
	// offset and size (logical_line_builder.cc:297-309). louis14's sub-line
	// emitter skips placeholders, and its line box is laid out from the
	// results' sizes where Blink moves position_, so the column carries
	// them: the column's InlineItemResult is resultInlineSize wide, and its
	// content starts baseInlineStartMargin before it.
	baseInlineStartMargin, baseInlineEndMargin float64

	// lastBaseGlyphSpacing is the space justification left on the right of the
	// base's last glyph, which the annotation is not centred over
	// (InlineItemResultRubyColumn::last_base_glyph_spacing, set by
	// justifyResults).
	lastBaseGlyphSpacing float64
	// baseInsets is the space ruby-align leaves on the left and the right of
	// the base in the column, for expandRubyBases (LogicalRubyColumn::
	// base_insets, set by PlaceRubyColumn, core/layout/inline/
	// logical_line_builder.cc:630-633 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	baseInsets struct{ left, right float64 }
}

// resultInlineSize is the inline size of the InlineItemResult of the column:
// less than the column's by the overhang applied on each side, and by that of
// the columns in the base where the base's width counts it (computeWidth).
func (c *InlineItemResultRubyColumn) resultInlineSize() float64 {
	counted := c.BaseLine.Width - resultsWidth(c.BaseLine.Results)
	return c.InlineSize + c.baseInlineStartMargin + c.baseInlineEndMargin - counted
}

// lineLeftMargin is the overhang margin on the column's line-left side in a
// line whose base direction is dir: how far, zero or negative, the column's
// content starts before the column's InlineItemResult.
func (c *InlineItemResultRubyColumn) lineLeftMargin(dir Direction) float64 {
	if dir == DirectionRTL {
		return c.baseInlineEndMargin
	}
	return c.baseInlineStartMargin
}
