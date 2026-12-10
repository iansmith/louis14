package layout

import (
	"math"

	"louis14/pkg/text"
)

// baseFontAscentFromSubLine returns the maximum natural font ascent across
// all text items in a sub-line, EXCLUDING the line-height half-leading.
//
// Sister to `computeLineMetricsEx` in `inline_layout.go`; drops the strut
// `parentStyle` because the strut doesn't apply to ruby sub-lines.
//
// Mirrors Blink's `ComputeLogicalLineEmHeight(base_line_items,
// BaseIndexList())` used at `core/layout/inline/ruby_utils.cc:1137-1138 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b` for one column's base items —
// the base-font reference against which ruby annotation block-axis position
// is measured. RubyBlockPositionCalculator.PlaceLines unites the columns.
//
// Unlike `computeLineMetricsEx`, this does NOT include line-height
// leading. That distinction is load-bearing for ruby annotation Y under
// tall line-heights: the annotation sits adjacent to the base text's
// natural glyph cell, NOT adjacent to the line-height-inflated bbox.
// Using sub-line ascent (with leading) here would compound with the
// pre-LOU-161 `+= annoAsc` line-growth pattern to pin annotations at
// line-box top. See LOU-161 findings.md "Ruby annotation Y-positioning
// bug" section.
//
// lineBox is the line box the base's atomic inlines are aligned in. hasHeight
// reports whether any item has an em height at all, which is what
// PlaceLines' `!em_height.LineHeight()` asks (ruby_utils.cc:1139 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func baseFontAscentFromSubLine(
	line *LineInfo,
	lineBox rubyLineBoxMetrics,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
) (maxAscent float64, hasHeight bool) {
	if line == nil {
		return 0, false
	}
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item != nil && r.Item.Type == InlineItemAtomicInline {
			// The base's em height includes its atomic inlines
			// (ComputeLogicalLineEmHeight over the base line items,
			// ruby_utils.cc:955-975, :1137-1138 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); annotations sit on
			// its line-over side, which is the block-end in flipped lines.
			if blockStart, blockEnd, ok := atomicInlineEmHeight(r, wdm, rubyBaseAtomicInlineBlockOffset(r, lineBox, wdm, centralBaseline)); ok {
				over := blockStart
				if wdm.IsFlippedLines() {
					over = blockEnd
				}
				// United into a zero FontHeight, so a side that ends short
				// of the baseline counts as zero (`FontHeight height;`,
				// ruby_utils.cc:956; platform/fonts/font_height.h:18).
				maxAscent = max(maxAscent, over)
				hasHeight = hasHeight || blockStart+blockEnd != 0
			}
			continue
		}
		if r.Item == nil || r.Item.Type != InlineItemText || r.Item.Style == nil {
			continue
		}
		// CSS Writing Modes 3 §9.1.1: text-combine-upright: all in a vertical
		// writing mode renders the combined text as a 1em upright unit. It
		// behaves like an orthogonal atomic inline from the ruby block-axis
		// perspective — it does not contribute to the base font ascent used
		// to place over-side annotations. Mirrors the zero contribution of a
		// LayoutResult=nil atomic inline in computeLineMetricsEx at
		// core/layout/inline/inline_layout_algorithm.cc @
		// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		if wdm.IsVertical() && r.Item.Style.GetTextCombineUpright() {
			continue
		}
		fontSize, _, _, _, _ := fontPropsFromStyle(r.Item.Style)
		// CSS Fonts 4 §6.1: base font ascent for annotation placement uses the
		// native (non-overridden) ascent. The override grows the line box's
		// strut on the line-over side, and annotationBlockStart places the
		// annotation from that grown line. Using overridden baseFontAsc here would
		// double-count the override delta and push the annotation into the base.
		// Annotations sit on the base's em height on its line-over side
		// (text.EmHeightAscent), in every writing mode.
		asc := text.EmHeightAscent(fontSize, resolveFontPath(r.Item.Style, fonts), centralBaseline)
		if asc > maxAscent {
			maxAscent = asc
		}
		// A text item's em height is its font's normalized ascent and
		// descent, which are zero only at font-size 0.
		hasHeight = hasHeight || fontSize > 0
	}
	return maxAscent, hasHeight
}

// annotationEmHeightFromSubLine returns the largest em height of the text
// items in a ruby annotation sub-line, measured from the baseline toward
// line-over (ascent) and line-under (descent), without line-height leading.
// It sizes the annotation's contribution to the line and places its
// baseline.
//
// Each item's em height is Blink's ComputeEmHeight (core/layout/inline/
// ruby_utils.cc:82-107 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the
// normalized typo ascent and descent of the fonts the run is drawn in,
// each rounded up and capped at the primary font's height
// (GetFloatFontHeight, platform/fonts/font_metrics.h:131-158). louis14
// draws a run in one font (resolveFontPathForRun), so that font is the
// run's used font.
func annotationEmHeightFromSubLine(
	line *LineInfo,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
	textContent string,
) (ascent, descent float64) {
	if line == nil {
		return 0, 0
	}
	sidewaysVLR := wdm.IsFlippedLines() && !centralBaseline
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item != nil && r.Item.Type == InlineItemAtomicInline {
			// atomicInlineEmHeight is measured toward the block edges, as
			// this function's result is used (see sidewaysVLR below). The
			// heights are united into a zero FontHeight, so a side that ends
			// short of the baseline counts as zero (`FontHeight height;` in
			// ComputeLogicalLineEmHeight, ruby_utils.cc:956 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; FontHeight() is zero,
			// not Empty(), platform/fonts/font_height.h:18-25).
			if blockStart, blockEnd, ok := atomicInlineEmHeight(r, wdm, rubyAnnotationAtomicInlineBlockOffset(r, wdm, centralBaseline)); ok {
				ascent, descent = max(ascent, blockStart), max(descent, blockEnd)
			}
			continue
		}
		if r.Item == nil || r.Item.Type != InlineItemText || r.Item.Style == nil {
			continue
		}
		// CSS Writing Modes 3 §9.1.1: text-combine-upright: all in a vertical
		// writing mode renders as an orthogonal 1em upright unit. It does not
		// contribute to the annotation em-height used for over-side block
		// positioning; its block contribution is like a nil LayoutResult
		// atomic inline (zero). Mirrors the zero contribution of
		// LayoutResult=nil atomic inlines in ruby_utils.cc ComputeEmHeight @
		// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		if wdm.IsVertical() && r.Item.Style.GetTextCombineUpright() {
			continue
		}
		fontSize, _, _, _, _ := fontPropsFromStyle(r.Item.Style)
		var runPath string // unused on the central baseline
		if !centralBaseline {
			runPath = resolveFontPathForRun(r.Item.Style, fonts, textContent, r.TextStart, r.TextEnd)
		}
		a, d := computeEmHeight(fontSize, runPath, resolvePrimaryFontPath(r.Item.Style, fonts), fonts.Registry, centralBaseline)
		if sidewaysVLR {
			a, d = d, a
		}
		ascent, descent = max(ascent, a), max(descent, d)
	}
	return ascent, descent
}

// atomicInlineEmHeight is blink::ComputeEmHeight's height for an atomic
// inline (third_party/blink/renderer/core/layout/inline/ruby_utils.cc:109-128
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the extent of its scrollable
// overflow on each side of the baseline of its line, `FontHeight(
// -overflow.offset.block_offset - line_item.BlockOffset(),
// overflow.BlockEndOffset() + line_item.BlockOffset())` (:125-127).
// blockOffset is that BlockOffset(): the offset of the box's border box from
// the baseline, which placeAtomicInline places it at. The extents are
// measured toward the line's block-start and block-end, and either can be
// negative. ok is false for a box with no inline size, which Blink skips,
// and for one that was not laid out.
//
// Blink converts the overflow rect in the box's own writing mode
// (ToLineWritingMode(style.GetWritingMode())); louis14 converts it in the
// line's, which differs only for an orthogonal atomic inline.
func atomicInlineEmHeight(r *InlineItemResult, wdm WritingDirectionMode, blockOffset float64) (blockStart, blockEnd float64, ok bool) {
	if r.LayoutResult == nil || r.LayoutResult.Fragment == nil {
		return 0, 0, false
	}
	frag := NewLogicalFragment(wdm, r.LayoutResult.Fragment)
	if frag.InlineSize() == 0 {
		return 0, 0, false
	}
	overflowStart, overflowEnd := frag.BlockScrollableOverflow()
	return -overflowStart - blockOffset, overflowEnd + blockOffset, true
}

// rubyLineBoxMetrics is the line box of the line a ruby column is on, before
// annotations grow it: blink::InlineLayoutAlgorithm::CreateLine's
// line_box_metrics, the root inline box's metrics
// (third_party/blink/renderer/core/layout/inline/inline_layout_algorithm.cc:
// 402 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's is a FontHeight
// around the baseline in line-relative terms; louis14 keeps its line metrics
// toward the block-start (ascent) and block-end (descent), which are the
// other way round in flipped lines.
type rubyLineBoxMetrics struct {
	ascent, descent float64
}

// overSide is the line box's extent on its line-over side: the block-end in
// flipped lines (vertical-lr), else the block-start.
func (m rubyLineBoxMetrics) overSide(wdm WritingDirectionMode) float64 {
	if wdm.IsFlippedLines() {
		return m.descent
	}
	return m.ascent
}

// rubyBaseAtomicInlineBlockOffset is the block offset from the line's
// baseline of the border box of r, an atomic inline of a ruby base line:
// blink::LogicalLineItem::BlockOffset() once the line is built, which is
// line_top = margins.line_over - metrics.ascent
// (blink::LogicalLineBuilder::PlaceLayoutResult,
// third_party/blink/renderer/core/layout/inline/logical_line_builder.cc:
// 506-528 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) moved by the box's
// vertical-align (blink::InlineLayoutStateStack::ApplyBaselineShift,
// inline_box_state.cc:1141-1354). The box is aligned in lineBox as
// createLineBoxEx aligns an atomic inline in its line, and like one is kept
// below the line box's block-start. Both the box's placement and its em
// height read this, so the annotation sits on the box where it is.
func rubyBaseAtomicInlineBlockOffset(r *InlineItemResult, lineBox rubyLineBoxMetrics, wdm WritingDirectionMode, centralBaseline bool) float64 {
	if r.LayoutResult == nil || r.LayoutResult.Fragment == nil {
		return 0
	}
	blockSize := NewLogicalFragment(wdm, r.LayoutResult.Fragment).BlockSize()
	top := atomicInlineLineTop(r, blockSize, lineBox.ascent+lineBox.descent, lineBox.ascent, wdm, centralBaseline)
	if r.Item.Style != nil {
		top -= r.Item.Style.GetVerticalAlignOffset()
	}
	return max(top, 0) - lineBox.ascent
}

// rubyAnnotationAtomicInlineBlockOffset is rubyBaseAtomicInlineBlockOffset
// for an atomic inline of a ruby annotation line. An annotation line is its
// own line in Blink; louis14 keeps only its baseline, so the box sits on that
// baseline whatever its vertical-align keyword, shifted by a vertical-align
// length.
func rubyAnnotationAtomicInlineBlockOffset(r *InlineItemResult, wdm WritingDirectionMode, centralBaseline bool) float64 {
	if r.LayoutResult == nil || r.LayoutResult.Fragment == nil {
		return 0
	}
	blockSize := NewLogicalFragment(wdm, r.LayoutResult.Fragment).BlockSize()
	ascent, _ := atomicInlineAscent(r, blockSize, wdm, centralBaseline)
	offset := -ascent
	if r.Item.Style != nil {
		offset -= r.Item.Style.GetVerticalAlignOffset()
	}
	return offset
}

// computeEmHeight is ComputeEmHeight's height for one text item drawn in
// runPath with primary font primaryPath: the run font's normalized typo
// ascent and descent (SimpleFontData::NormalizedTypoAscentAndDescent,
// platform/fonts/simple_font_data.cc:339-349 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), each rounded up and capped at
// the primary font's line-relative ascent and descent.
func computeEmHeight(fontSize float64, runPath, primaryPath string, reg *text.FontRegistry, centralBaseline bool) (ascent, descent float64) {
	if centralBaseline {
		ascent, descent = text.CentralNormalizedTypoAscentAndDescent(fontSize)
	} else {
		ascent, descent = text.NormalizedTypoAscentAndDescent(fontSize, runPath)
	}
	primaryAscent, primaryDescent := lineRelativeAscentDescent(fontSize, primaryPath, reg, centralBaseline)
	return min(math.Ceil(ascent), primaryAscent), min(math.Ceil(descent), primaryDescent)
}

// EmphasisMarkFontSize returns the font size for a text-emphasis mark glyph:
// half the base font size, rounded half away from zero, as Blink scales the
// mark glyph's font data to lroundf(computed size * 0.5)
// (SimpleFontData::EmphasisMarkFontData → CreateScaledFontData,
// kEmphasisMarkFontSizeMultiplier, platform/fonts/simple_font_data.cc:68 and
// :301-317 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Single source of the
// rule shared by layout inflation (emphasisMarkAscentFromLine) and the render
// paint paths (drawTextEmphasis, drawSidewaysEmphasisMarks) so paint never
// exceeds the layout outset.
func EmphasisMarkFontSize(baseFontSize float64) float64 {
	return math.Round(baseFontSize * 0.5)
}

// emphasisMarkAscentFromLine returns the line-box ascent needed to contain
// text-emphasis marks on the line's text items, or 0 when no item carries a
// mark. Mirrors Blink's `InlineBoxState::ComputeEmphasisMarkOutsets` at
// `core/layout/inline/inline_box_state.cc:216-229 @
// 028f13cd82591cc213686dbcd075eebe562e5615`, whose outsets feed the same
// annotation-overflow line shift as ruby annotations
// (`ComputeAnnotationOverflow`, `core/layout/inline/ruby_utils.cc:748-810`).
//
// Per item, needed ascent = the item's natural font ascent (no line-height
// leading, same basis as baseFontAscentFromSubLine) + the mark's em height.
// The mark height uses the same typo metrics as annotationEmHeightFromSubLine
// at half the base font size — the rt UA font-size is 50%, so the WPT
// text-emphasis-line-height refs' ruby annotation rows produce the identical
// number and the test/ref renders match exactly.
//
// The result is measured from the baseline toward line-over, which is
// block-end in vertical-lr; the caller grows that side (growLineOverSide).
//
// The over/under side is intentionally NOT consulted: louis14 paints
// emphasis-position:under with the over formula until ruby-position:under
// lands (see the TODO(Phase11) block in render.go drawTextEmphasis), and the
// ruby ascent inflation in createLineBoxEx is equally position-blind
// (AnnotationMetrics returns descent 0). Both stubs must flip together in
// Phase 11.
func emphasisMarkAscentFromLine(
	line *LineInfo,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
) float64 {
	if line == nil {
		return 0
	}
	isHorizontal := !wdm.IsVertical()
	var needed float64
	for _, r := range line.Results {
		if r.Item == nil || r.Item.Type != InlineItemText {
			continue
		}
		style := r.EffectiveStyle()
		if style == nil || style.GetTextEmphasisMark(isHorizontal) == "" {
			continue
		}
		// Same text-combine-upright carve-out as the sibling annotation
		// helpers above: a combined unit contributes no block-axis ascent.
		if wdm.IsVertical() && style.GetTextCombineUpright() {
			continue
		}
		fontSize, _, _, _, _ := fontPropsFromStyle(style)
		markFontSize := EmphasisMarkFontSize(fontSize)
		fontPath := resolveFontPath(style, fonts)
		baseAsc, _ := lineRelativeAscentDescent(fontSize, fontPath, nil, centralBaseline)
		markHeight := markFontSize
		if !centralBaseline {
			markAsc, markDesc := text.NormalizedTypoAscentAndDescent(markFontSize, fontPath)
			markHeight = markAsc + markDesc
		}
		// ComputeAnnotationOverflow puts the mark above the item's over edge
		// less its annotation ascent (ruby_utils.cc:775-776 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which lowers it by the
		// em-height adjustment.
		baseAsc -= text.EmHeightOverAdjustment(fontSize, fontPath, centralBaseline)
		if n := baseAsc + markHeight; n > needed {
			needed = n
		}
	}
	return needed
}

// RubyBlockPositionCalculator places the ruby annotation lines of a line in
// the block direction. It ports blink::RubyBlockPositionCalculator
// (third_party/blink/renderer/core/layout/inline/ruby_utils.h and
// ruby_utils.cc:980-1404 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for one
// ruby line on the over side: every annotation of the line is at the first
// over level. Under annotations and deeper levels (GroupLines' RubyLevel
// partition) are not ported.
type RubyBlockPositionCalculator struct {
	// baseEmHeightOver is how far the base items of the line's ruby columns
	// reach past the baseline on the line-over side: em_height.ascent in
	// PlaceLines (ruby_utils.cc:1137-1142).
	baseEmHeightOver float64
	// rubyLineBlockStart and rubyLineBlockEnd are the ruby line's metrics
	// (RubyLine::metrics_, UpdateMetrics, ruby_utils.cc:1385-1404): the em
	// heights of all the line's annotation items united around their shared
	// baseline, as extents toward the block-start and the block-end.
	rubyLineBlockStart, rubyLineBlockEnd float64
}

// PlaceLines computes where the over annotations of the ruby columns on a
// line go: on the em height of the columns' base items, sharing one baseline.
// It ports the over half of blink::RubyBlockPositionCalculator::PlaceLines
// (ruby_utils.cc:1132-1154 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	FontHeight em_height = ComputeLogicalLineEmHeight(
//	    base_line_items, (**first_over_iterator).BaseIndexList());
//	if (!em_height.LineHeight()) em_height = line_box_metrics;
//	LayoutUnit offset = -em_height.ascent;
//	FontHeight metrics = ruby_line->UpdateMetrics();
//	offset -= metrics.descent;  // the ruby line's baseline
//	offset -= metrics.ascent;
//	annotation_metrics_.ascent = -offset;
//
// BaseIndexList holds the base items of every column of the level
// (MaybeRecordBaseIndexes, :1374-1383), and UpdateMetrics unites the em
// heights of every column's annotation items (:1385-1404). lineBox is
// line_box_metrics. AnnotationBlockAxisMargins (:1389-1401, the margins of a
// ruby-text box) is not ported.
func (rbpc *RubyBlockPositionCalculator) PlaceLines(
	columns []*InlineItemResultRubyColumn,
	lineBox rubyLineBoxMetrics,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
	textContent string,
) {
	*rbpc = RubyBlockPositionCalculator{}
	hasEmHeight := false
	for _, col := range columns {
		over, hasHeight := baseFontAscentFromSubLine(col.BaseLine, lineBox, wdm, fonts, centralBaseline)
		rbpc.baseEmHeightOver = max(rbpc.baseEmHeightOver, over)
		hasEmHeight = hasEmHeight || hasHeight
		for _, anno := range col.AnnotationLines {
			blockStart, blockEnd := annotationEmHeightFromSubLine(anno, wdm, fonts, centralBaseline, textContent)
			rbpc.rubyLineBlockStart = max(rbpc.rubyLineBlockStart, blockStart)
			rbpc.rubyLineBlockEnd = max(rbpc.rubyLineBlockEnd, blockEnd)
		}
	}
	if !hasEmHeight {
		rbpc.baseEmHeightOver = lineBox.overSide(wdm)
	}
}

// AnnotationMetrics returns how far the line's annotations reach past the
// base baseline: on the line-over side (ascent) the base's em height and the
// ruby line above it, blink::RubyBlockPositionCalculator::AnnotationMetrics
// (annotation_metrics_.ascent = -offset, ruby_utils.cc:1153 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). descent is always zero: under
// annotations are not ported.
func (rbpc *RubyBlockPositionCalculator) AnnotationMetrics() (ascent, descent float64) {
	return rbpc.baseEmHeightOver + rbpc.rubyLineHeight(), 0
}

// rubyLineHeight is the block size of the line's ruby line
// (metrics.ascent + metrics.descent in PlaceLines).
func (rbpc *RubyBlockPositionCalculator) rubyLineHeight() float64 {
	return rbpc.rubyLineBlockStart + rbpc.rubyLineBlockEnd
}

// UpdateRubyColumnInlinePositions resolves each ruby column's
// inline-axis position on the outer line (the position where the
// base sub-line and annotation sub-lines will be laid out).
//
// Phase 2 keeps this simple: the inline position is the running sum
// of preceding non-ruby-column results' InlineSize on the same line,
// computed up front so M6's createLineBoxEx can pick up per-column
// offsets without re-traversing. Returned slice is parallel to
// line.RubyColumns.
//
// Mirrors Blink's `UpdateRubyColumnInlinePositions` at
// `core/layout/inline/ruby_utils.cc:720-748` @ 4883d11fef. Phase 2's
// version is a straight running-sum walk; Blink's version is the
// same shape (the more elaborate overhang adjustments belong to
// Phase 5's `ruby-align`/`ruby-overhang` work).
func UpdateRubyColumnInlinePositions(line *LineInfo) []float64 {
	if len(line.RubyColumns) == 0 {
		return nil
	}
	positions := make([]float64, 0, len(line.RubyColumns))
	var inlinePos float64
	for i := range line.Results {
		r := &line.Results[i]
		if r.RubyColumn != nil {
			positions = append(positions, inlinePos)
		}
		inlinePos += r.InlineSize
	}
	return positions
}

// RubyItemIndexes pinpoints the four item-stream landmarks of a ruby
// column: the column-open, the base/annotation boundary, the start of
// annotation content, and the column-close. The LineBreaker uses
// these ranges to build base and annotation sub-LineInfos when
// processing a column (see LineBreaker.handleRuby in line_breaker.go).
//
// Mirrors Blink's `RubyItemIndexes` in
// `core/layout/inline/ruby_utils.cc:147-176`. Vetted against Chromium
// main @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
type RubyItemIndexes struct {
	// ColumnStart is the index of the InlineItemOpenRubyColumn that
	// opens this column.
	ColumnStart int
	// BaseEnd is the index just past the last base item in the
	// column. For a column with an annotation, BaseEnd ==
	// AnnotationStart and points at the InlineItemRubyLinePlaceholder
	// that opens the annotation sub-line. For a column without an
	// annotation, BaseEnd == ColumnEnd.
	BaseEnd int
	// AnnotationStart is the index of the InlineItemRubyLinePlaceholder
	// that marks the start of the annotation sub-line, or equals
	// ColumnEnd if the column has no annotation.
	AnnotationStart int
	// ColumnEnd is the index of the InlineItemCloseRubyColumn that
	// closes this column.
	ColumnEnd int
}

// HasAnnotation reports whether the column has an annotation sub-line.
//
// Sentinel encoding: `AnnotationStart == ColumnEnd` is the "no annotation"
// sentinel; when an annotation exists, `AnnotationStart` is set to the
// index of the annotation placeholder and is strictly less than
// `ColumnEnd`. A bare `<ruby>X</ruby>` with no `<rt>` parses with
// AnnotationStart == ColumnEnd, leaving the annotation sub-LineInfo
// empty in handleRuby.
//
// Mirrors Blink's sentinel-encoding pattern for
// RubyItemIndexes.annotation_start at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f. Blink initialises the
// field to `kNotFound` at core/layout/inline/ruby_utils.cc:151
// (`RubyItemIndexes indexes = {start_item_index, kNotFound,
// kNotFound, kNotFound};` inside ParseRubyInInlineItems at
// :147-:176) and assigns it only when an annotation kOpenTag is
// encountered at :169 inside the `IsInlineRubyText()` branch. Blink's
// RubyItemIndexes has no `HasAnnotation` accessor; the equivalent
// "no annotation" test is the type check `Items()[base_end_index]->
// Type() == InlineItem::kCloseRubyColumn` at core/layout/inline/
// line_breaker.cc:3292 (pinned SHA). Blink uses `kNotFound` as the
// sentinel; louis14 uses `ColumnEnd`; both encode "placeholder was
// not emitted".
//
// IMPORTANT: this predicate tests whether the annotation EXISTS
// (placeholder emitted), NOT whether the annotation has CONTENT.
// A degenerate `[Open, BasePH, AnnoPH, Close]` shape — annotation
// placeholder immediately before the column close — returns true
// (the annotation exists; it just has zero content). Do NOT tighten
// to `AnnotationStart+1 < ColumnEnd` — that would silently diverge
// from Blink's `annotation_start != kNotFound` semantics. See
// ruby_utils_test.go::TestHasAnnotation_AdjacentPlaceholderBeforeClose_HasAnnotationTrue
// for the invariant lock.
func (r RubyItemIndexes) HasAnnotation() bool {
	return r.AnnotationStart < r.ColumnEnd
}

// ParseRubyInInlineItems walks the item stream starting at `start`
// (which must point at an InlineItemOpenRubyColumn) and returns the
// four landmark indexes that delimit the column's base and annotation
// content. The walk recurses across the OpenTag/CloseTag pairs of
// `<rb>`/`<rbc>`/`<rtc>` and the `<rt>` element itself; it never
// looks past the matching CloseRubyColumn.
//
// Phase 2 expects exactly one base sub-line and at most one
// annotation sub-line per column (the multi-`<rt>` and nested-ruby
// cases land in later phases). The parser is structured to recurse
// into nested columns for forward compatibility — see Blink's own
// recursive case at `ruby_utils.cc:169-172` — but Phase 2 callers
// will never trigger it because collectInlinesRecursive doesn't yet
// emit nested columns.
//
// Mirrors Blink's `ParseRubyInInlineItems(items, start)` at
// `core/layout/inline/ruby_utils.cc:147-176`. Vetted against Chromium
// main @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func ParseRubyInInlineItems(items []*InlineItem, start int) RubyItemIndexes {
	if start < 0 || start >= len(items) ||
		items[start].Type != InlineItemOpenRubyColumn {
		// Defensive: not a column open. Return a zero range so
		// downstream code skips this without further item access.
		return RubyItemIndexes{
			ColumnStart:     start,
			BaseEnd:         start,
			AnnotationStart: start,
			ColumnEnd:       start,
		}
	}

	idx := RubyItemIndexes{ColumnStart: start}
	// The first placeholder (immediately after the column open) marks
	// the start of the base sub-line. We've already consumed it by
	// starting the scan at start+2 below.
	sawAnnotationPlaceholder := false
	depth := 1
	i := start + 1
	for i < len(items) {
		switch items[i].Type {
		case InlineItemOpenRubyColumn:
			// Nested column — recurse to find its close, then resume
			// after it. Phase 2 doesn't produce these, but the parser
			// handles them so Phase 3+ work doesn't need to retouch
			// this file. Mirrors `ruby_utils.cc:169-172`.
			inner := ParseRubyInInlineItems(items, i)
			i = inner.ColumnEnd + 1
			continue
		case InlineItemCloseRubyColumn:
			depth--
			if depth == 0 {
				idx.ColumnEnd = i
				if !sawAnnotationPlaceholder {
					// No annotation in this column — base ends at the
					// column close, and AnnotationStart collapses to
					// the same index so HasAnnotation() == false.
					idx.BaseEnd = i
					idx.AnnotationStart = i
				}
				return idx
			}
		case InlineItemRubyLinePlaceholder:
			// The first placeholder (right after the column open) is
			// the base anchor; the second is the annotation anchor.
			// Skipping start+1 in the loop's initial step already
			// consumed the first one, so any placeholder we see here
			// at depth 1 is the annotation boundary.
			if !sawAnnotationPlaceholder && i > start+1 {
				idx.BaseEnd = i
				idx.AnnotationStart = i
				sawAnnotationPlaceholder = true
			}
		}
		i++
	}

	// Unclosed column (malformed item stream). Return what we have
	// with ColumnEnd pinned to len(items) so callers can advance past
	// it without infinite-looping.
	idx.ColumnEnd = len(items)
	if !sawAnnotationPlaceholder {
		idx.BaseEnd = idx.ColumnEnd
		idx.AnnotationStart = idx.ColumnEnd
	}
	return idx
}
