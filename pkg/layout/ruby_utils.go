package layout

import (
	"math"

	"louis14/pkg/text"
)

// baseFontAscentFromSubLine returns the maximum natural font ascent across
// all text items in a sub-line, EXCLUDING the line-height half-leading.
//
// Sister to `computeLineMetricsEx` in `inline_layout.go`: same first four
// arg positions, drops the strut `parentStyle` because the strut doesn't
// apply to ruby sub-lines.
//
// Mirrors Blink's `ComputeLogicalLineEmHeight(base_line_items,
// BaseIndexList())` used at `core/layout/inline/ruby_utils.cc:981 @
// 574216cbb0c2b86a39c1d41ad85b2891a050b44c` — the base-font reference
// against which ruby annotation block-axis position is measured.
//
// Unlike `computeLineMetricsEx`, this does NOT include line-height
// leading. That distinction is load-bearing for ruby annotation Y under
// tall line-heights: the annotation sits adjacent to the base text's
// natural glyph cell, NOT adjacent to the line-height-inflated bbox.
// Using sub-line ascent (with leading) here would compound with the
// pre-LOU-161 `+= annoAsc` line-growth pattern to pin annotations at
// line-box top. See LOU-161 findings.md "Ruby annotation Y-positioning
// bug" section.
func baseFontAscentFromSubLine(
	line *LineInfo,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
) float64 {
	if line == nil {
		return 0
	}
	var maxAscent float64
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item != nil && r.Item.Type == InlineItemAtomicInline {
			// The base's em height includes its atomic inlines
			// (ComputeLogicalLineEmHeight over the base line items,
			// ruby_utils.cc:955-975, :1137-1138 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); annotations sit on
			// its line-over side, which is the block-end in flipped lines.
			if blockStart, blockEnd, ok := atomicInlineEmHeight(r, wdm, centralBaseline); ok {
				over := blockStart
				if wdm.IsFlippedLines() {
					over = blockEnd
				}
				maxAscent = max(maxAscent, over)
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
	}
	return maxAscent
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
			// this function's result is used (see sidewaysVLR below).
			if blockStart, blockEnd, ok := atomicInlineEmHeight(r, wdm, centralBaseline); ok {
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

// atomicInlineEmHeight is ComputeEmHeight's height for an atomic inline
// (third_party/blink/renderer/core/layout/inline/ruby_utils.cc:109-128 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the extent of its scrollable
// overflow on each side of the line's baseline, with the box sitting on its
// baseline. Blink reads the box's block offset in the line, which is
// -BaselineMetrics().ascent plus the line-over margin
// (LogicalLineBuilder::PlaceLayoutResult, logical_line_builder.cc:506-528),
// so the margins do not count. The extents are measured toward the line's
// block-start and block-end. ok is false for a box with no inline size,
// which Blink skips, and for one that was not laid out.
//
// Blink converts the overflow rect in the box's own writing mode
// (ToLineWritingMode(style.GetWritingMode())); louis14 converts it in the
// line's, which differs only for an orthogonal atomic inline.
func atomicInlineEmHeight(r *InlineItemResult, wdm WritingDirectionMode, centralBaseline bool) (blockStart, blockEnd float64, ok bool) {
	if r.LayoutResult == nil || r.LayoutResult.Fragment == nil {
		return 0, 0, false
	}
	frag := NewLogicalFragment(wdm, r.LayoutResult.Fragment)
	if frag.InlineSize() == 0 {
		return 0, 0, false
	}
	ascent, _ := atomicInlineAscent(r, frag.BlockSize(), wdm, centralBaseline)
	overflowStart, overflowEnd := frag.BlockScrollableOverflow()
	return ascent - overflowStart, overflowEnd - ascent, true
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

// RubyBlockPositionCalculator stacks annotation sub-lines above/below
// the base baseline of a ruby column on a line. Phase 2 supports the
// single-level case only — at most one annotation per column, all
// annotations on the "over" side (above the base). The full
// multi-level RubyLevel path model (`[1,-1]`, `[-2]`, ...) is Phase 11.
//
// Mirrors Blink's `RubyBlockPositionCalculator` in
// `core/layout/inline/ruby_utils.{h,cc}` (header `:128-244`, impls
// `:775-1037` @ 4883d11fef).
type RubyBlockPositionCalculator struct {
	// annotationAscent is the maximum block-axis height contributed
	// by any annotation sub-line on the line. Computed by PlaceLines;
	// returned by AnnotationMetrics so the outer line's height grows
	// to contain all annotations (mirrors
	// inline_layout_algorithm.cc:396-418 SetAnnotationBlockStartAdjustment).
	annotationAscent float64
}

// PlaceLines computes the block-axis offset of each annotation
// sub-line relative to the base baseline, given the outer line's
// font config and writing-direction context. Phase 2: all annotations
// stack ABOVE the base (default `ruby-position: over`); the
// per-annotation offset is the negative of the annotation's own
// height (sub-line ascent + descent), so the annotation sits with
// its baseline above the base baseline by its descent and its top
// extends further by its ascent.
//
// The maximum annotation height across the line is recorded for
// AnnotationMetrics so the outer line can grow its ascent
// accordingly.
//
// Phase 11 will replace `columns` with a `RubyLevel` partition built
// from Blink's GroupLines pre-pass; for Phase 2 we always treat the
// whole line as one over-level group.
func (rbpc *RubyBlockPositionCalculator) PlaceLines(
	columns []*InlineItemResultRubyColumn,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
	textContent string,
) {
	var maxAnno float64
	for _, col := range columns {
		for _, anno := range col.AnnotationLines {
			a, d := annotationEmHeightFromSubLine(anno, wdm, fonts, centralBaseline, textContent)
			if h := a + d; h > maxAnno {
				maxAnno = h
			}
		}
	}
	rbpc.annotationAscent = maxAnno
}

// AnnotationMetrics returns the additional ascent (above the base
// baseline) and descent (below) that the line box needs to contain
// all annotations on the line. Phase 2 always returns the over-side
// contribution as ascent and zero descent — `ruby-position: under`
// support is Phase 11.
//
// Mirrors Blink's `AnnotationMetrics` accessor on
// `RubyBlockPositionCalculator`.
func (rbpc *RubyBlockPositionCalculator) AnnotationMetrics() (ascent, descent float64) {
	return rbpc.annotationAscent, 0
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
