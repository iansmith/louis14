package layout

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"louis14/pkg/css"

	"louis14/pkg/text"
)

// baseEmHeightFromSubLine returns the em height of the items of a ruby base
// sub-line: how far they reach from the baseline toward line-over and
// line-under, EXCLUDING the line-height half-leading.
//
// Sister to `computeLineMetricsEx` in `inline_layout.go`; drops the strut
// (`lineStyle`) because the strut doesn't apply to ruby sub-lines.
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
func baseEmHeightFromSubLine(
	line *LineInfo,
	lineBox rubyLineBoxMetrics,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
) (over, under float64, hasHeight bool) {
	if line == nil {
		return 0, 0, false
	}
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item != nil && r.Item.Type == InlineItemAtomicInline {
			// The base's em height includes its atomic inlines
			// (ComputeLogicalLineEmHeight over the base line items,
			// ruby_utils.cc:955-975, :1137-1138 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); over annotations
			// sit on its line-over side, which is the block-end in flipped
			// lines, and under ones on the other.
			if blockStart, blockEnd, ok := atomicInlineEmHeight(r, wdm, rubyBaseAtomicInlineBlockOffset(r, lineBox, wdm, centralBaseline)); ok {
				itemOver, itemUnder := wdm.lineToBlock(blockStart, blockEnd)
				// United into a zero FontHeight, so a side that ends short
				// of the baseline counts as zero (`FontHeight height;`,
				// ruby_utils.cc:956; platform/fonts/font_height.h:18).
				over, under = max(over, itemOver), max(under, itemUnder)
				hasHeight = hasHeight || blockStart+blockEnd != 0
			}
			continue
		}
		if r.Item == nil || r.Item.Type != InlineItemText || r.Item.Style == nil {
			continue
		}
		style := r.EffectiveStyle()
		fontSize, _, _, _, _ := fontPropsFromStyle(style)
		// CSS Fonts 4 §6.1: base font ascent for annotation placement uses the
		// native (non-overridden) ascent. The override grows the line box's
		// strut on the line-over side, and annotationBlockStart places the
		// annotation from that grown line. Using overridden baseFontAsc here would
		// double-count the override delta and push the annotation into the base.
		// Annotations sit on the base's em height on their side of it
		// (text.EmHeightAscent over, EmHeightDescent under), in every
		// writing mode.
		fontPath := resolveFontPath(style, fonts)
		over = max(over, text.EmHeightAscent(fontSize, fontPath, centralBaseline))
		under = max(under, EmHeightDescent(fontSize, fontPath, centralBaseline))
		// A text item's em height is its font's normalized ascent and
		// descent, which are zero only at font-size 0.
		hasHeight = hasHeight || fontSize > 0
	}
	return over, under, hasHeight
}

// EmHeightDescent is how far below the baseline an under ruby annotation
// sits: the line-under counterpart of text.EmHeightAscent, the base's em
// height descent. ComputeEmHeight caps the run font's normalized typo descent,
// rounded up, at the primary font's descent and moves the height to the
// integer text top (core/layout/inline/ruby_utils.cc:90-107 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which moves it only on the
// central baseline, where the ascent Height() / 2 can be a half pixel.
func EmHeightDescent(fontSize float64, fontPath string, centralBaseline bool) float64 {
	descent, normDescent := emHeightDescents(fontSize, fontPath, centralBaseline)
	return min(math.Ceil(normDescent), descent) + descent - math.Ceil(descent)
}

// emHeightDescents returns the primary font's descent and normalized typo
// descent for the alphabetic or central baseline: the line-under counterpart
// of text's emHeightAscents, with the same Height() / 2 on the central
// baseline.
func emHeightDescents(fontSize float64, fontPath string, centralBaseline bool) (descent, normDescent float64) {
	descent = text.FontDescentFromFont(fontSize, fontPath, nil)
	if !centralBaseline {
		_, normDescent = text.NormalizedTypoAscentAndDescent(fontSize, fontPath)
		return descent, normDescent
	}
	_, normDescent = text.CentralNormalizedTypoAscentAndDescent(fontSize)
	return (text.FontAscentFromFont(fontSize, fontPath, nil) + descent) / 2, normDescent
}

// annotationEmHeightFromSubLine returns the largest em height of the text
// items in a ruby annotation sub-line, measured from the baseline toward
// the block-start (ascent) and the block-end (descent), which are line-under
// and line-over in flipped lines (vertical-lr), without line-height leading.
// It sizes the annotation's contribution to the line and places its
// baseline.
//
// Each item's em height is Blink's ComputeEmHeight (core/layout/inline/
// ruby_utils.cc:82-107 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the
// normalized typo ascent and descent of the fonts the run is drawn in,
// each rounded up and capped at the primary font's height
// (GetFloatFontHeight, platform/fonts/font_metrics.h:131-158): the fonts
// of the run's shape result (usedFontPaths).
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
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item != nil && r.Item.Type == InlineItemAtomicInline {
			// atomicInlineEmHeight is measured toward the block edges, as
			// this function's result is used (see lineToBlock below). The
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
		style := r.EffectiveStyle()
		fontSize, _, _, _, _ := fontPropsFromStyle(style)
		primaryPath := resolvePrimaryFontPath(style, fonts)
		runPaths := []string{""} // the run's fonts are not read on the central baseline
		if !centralBaseline {
			runPaths = usedFontPaths(style, fonts, textContent, r.TextStart, r.TextEnd)
			if len(runPaths) == 0 {
				// A run without text has its primary font's em height.
				runPaths = []string{primaryPath}
			}
		}
		for _, runPath := range runPaths {
			a, d := wdm.lineToBlock(computeEmHeight(fontSize, runPath, primaryPath, fonts.Registry, centralBaseline))
			ascent, descent = max(ascent, a), max(descent, d)
		}
	}
	return ascent, descent
}

// annotationBoxBlockAxisMetrics returns, for a ruby annotation sub-line
// whose ruby text box has block-axis margins, borders or padding, what the
// annotation adds to its ruby line's metrics in place of the em height of
// its items: the box with its margins, as extents from the baseline toward
// the block-start and the block-end. RubyLine::UpdateMetrics (third_party/
// blink/renderer/core/layout/inline/ruby_utils.cc:1385-1404 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	const auto margins = column->state_stack.AnnotationBoxBlockAxisMargins();
//	if (!margins.has_value()) {
//	  metrics_.Unite(ComputeLogicalLineEmHeight(*column->annotation_items));
//	} else {
//	  ...
//	      metrics_.Unite({-item.BlockOffset() + margins->first,
//	                      item.BlockEndOffset() + margins->second});
//
// item being the box's fragment, and the margins present when the box's
// block-axis padding, borders or margins are not all zero
// (InlineLayoutStateStack::AnnotationBoxBlockAxisMargins,
// inline_box_state.cc:629-642, same SHA).
//
// Blink's box is box_data_list_[0], the first box of the line to close that
// needs a fragment, if it starts the line (:631); louis14 looks only at the
// ruby text's own box, whose open tag starts the annotation line. The two
// differ when a box inside the ruby text has margins, borders or padding.
// A percentage padding resolves against zero here, not the line's
// percentage base (LineBreaker.handleOpenTag).
func annotationBoxBlockAxisMetrics(line *LineInfo, wdm WritingDirectionMode, fonts text.FontConfig, centralBaseline bool) (blockStart, blockEnd float64, ok bool) {
	if line == nil || len(line.Results) == 0 {
		return 0, 0, false
	}
	r := &line.Results[0]
	style := r.EffectiveStyle()
	if r.Item == nil || r.Item.Type != InlineItemOpenTag || style == nil {
		return 0, 0, false
	}
	border := ComputeBorders(r.Item.LayoutNode, style, wdm)
	padding := ComputePadding(r.Item.LayoutNode, style, wdm)
	borderPaddingStart := border.BlockStart + padding.BlockStart
	borderPaddingEnd := border.BlockEnd + padding.BlockEnd
	if borderPaddingStart+borderPaddingEnd == 0 && r.Margins.BlockStart == 0 && r.Margins.BlockEnd == 0 {
		return 0, 0, false
	}
	// The box is its font box around the baseline, grown by its borders
	// and padding (InlineLayoutStateStack::AddBoxFragmentPlaceholder,
	// inline_box_state.cc:503-543, same SHA).
	_, ascent, height := textFragmentMetrics(style, fonts, wdm, centralBaseline)
	return ascent + borderPaddingStart + r.Margins.BlockStart, height - ascent + borderPaddingEnd + r.Margins.BlockEnd, true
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

// lineRelative is the line box's extent on its line-over and line-under
// sides: over is the block-end in flipped lines (vertical-lr), else the
// block-start.
func (m rubyLineBoxMetrics) lineRelative(wdm WritingDirectionMode) (over, under float64) {
	return wdm.lineToBlock(m.ascent, m.descent)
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
// rule shared by layout inflation (emphasisMarkOutsetsFromLine) and the render
// paint paths (drawTextEmphasis, drawSidewaysEmphasisMarks) so paint never
// exceeds the layout outset.
func EmphasisMarkFontSize(baseFontSize float64) float64 {
	return math.Round(baseFontSize * 0.5)
}

// emphasisMarkOutsetsFromLine returns how far from the baseline the
// text-emphasis marks on the line's text items reach, on the line-over and
// the line-under side, or 0 for a side no item has a mark on. Mirrors
// Blink's `InlineBoxState::ComputeEmphasisMarkOutsets` at
// `core/layout/inline/inline_box_state.cc:219-233`, whose outsets feed the
// same annotation-overflow line shift as ruby annotations
// (`ComputeAnnotationOverflow`, `core/layout/inline/ruby_utils.cc:770-781`),
// both `@ a9f50e522efa9005e6ec765a9a785c74f5c2c86b`.
//
// Per item, the reach = the item's natural font ascent or descent (no
// line-height leading, same basis as baseEmHeightFromSubLine) + the mark's
// em height. The mark height uses the same typo metrics as
// annotationEmHeightFromSubLine at half the base font size — the rt UA
// font-size is 50%, so the WPT text-emphasis-line-height refs' ruby
// annotation rows produce the identical number and the test/ref renders
// match exactly.
//
// The results are line-relative: over is block-end in vertical-lr; the
// caller grows the matching sides (growLineSides).
func emphasisMarkOutsetsFromLine(
	line *LineInfo,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
) (over, under float64) {
	if line == nil {
		return 0, 0
	}
	isHorizontal := !wdm.IsVertical()
	for _, r := range line.Results {
		if r.Item == nil || r.Item.Type != InlineItemText {
			continue
		}
		style := r.EffectiveStyle()
		if style == nil || style.GetTextEmphasisMark(isHorizontal) == "" {
			continue
		}
		fontSize, _, _, _, _ := fontPropsFromStyle(style)
		markFontSize := EmphasisMarkFontSize(fontSize)
		fontPath := resolveFontPath(style, fonts)
		baseAsc, baseDesc := lineRelativeAscentDescent(fontSize, fontPath, nil, centralBaseline)
		markHeight := markFontSize
		if !centralBaseline {
			markAsc, markDesc := text.NormalizedTypoAscentAndDescent(markFontSize, fontPath)
			markHeight = markAsc + markDesc
		}
		// ComputeAnnotationOverflow puts the mark past the item's edge on
		// its side moved by the item's annotation ascent or descent
		// (ruby_utils.cc:775-780 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which brings it toward
		// the baseline by the em-height adjustment of that edge.
		if TextEmphasisLineLogicalOver(style, r.Item.Node, isHorizontal, wdm.WM == WritingModeSidewaysLR) {
			baseAsc -= text.EmHeightOverAdjustment(fontSize, fontPath, centralBaseline)
			over = max(over, baseAsc+markHeight)
		} else {
			baseDesc -= EmHeightUnderAdjustment(fontSize, fontPath, centralBaseline)
			under = max(under, baseDesc+markHeight)
		}
	}
	return over, under
}

// EmHeightUnderAdjustment is the line-under counterpart of
// text.EmHeightOverAdjustment: how far an emphasized text item's under edge
// moves toward the baseline before its emphasis mark is placed, the primary
// font's descent less its normalized typo descent, floored and never
// negative (AdjustTextOverUnderOffsetsForEmHeight, core/layout/inline/
// ruby_utils.cc:36-79 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b: the
// primary descent is the line height less the primary ascent, :47-48).
// Blink stores it as the item's negated annotation descent
// (SetTextEmphasisAnnotationMetrics, :898-941), which
// TextPainter::SetEmphasisMark (core/paint/text_painter.cc:531-532) and
// ComputeAnnotationOverflow (ruby_utils.cc:779-780) both apply.
func EmHeightUnderAdjustment(fontSize float64, fontPath string, centralBaseline bool) float64 {
	descent, normDescent := emHeightDescents(fontSize, fontPath, centralBaseline)
	return math.Floor(math.Max(0, descent-normDescent))
}

// JustificationTarget is blink::JustificationTarget
// (third_party/blink/renderer/core/layout/inline/justification_utils.h:17-22
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): what a line is being justified
// as. kSvgText is not ported.
type JustificationTarget int

const (
	// JustificationTargetNormal justifies the line edge to edge.
	JustificationTargetNormal JustificationTarget = iota
	// JustificationTargetRubyBase justifies a ruby base line, inset on each
	// side.
	JustificationTargetRubyBase
	// JustificationTargetRubyText justifies a ruby annotation line, inset on
	// each side by at most one ruby-text em.
	JustificationTargetRubyText
)

// ApplyJustification computes how the justification opportunities of a ruby
// line share space: the inset on each side of the line and the expansion of
// each opportunity. It ports blink::ApplyJustificationInternal
// (third_party/blink/renderer/core/layout/inline/justification_utils.cc:
// 237-311 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). ok is false where
// Blink returns nullopt: nothing to justify, so the caller aligns the line
// another way.
//
//   - With no opportunity a ruby line is centred (`return space / 2`,
//     :282-287); a normal one is not justified.
//   - A ruby line is inset by half the expansion of one opportunity on each
//     side, `inset = space / (count + 1)` (:290-294); a ruby text line by no
//     more than a full-width ruby character on each side, `std::min(
//     LayoutUnit(2 * line_info.LineStyle().FontSize()), inset)` (:295-299).
//     The opportunities share `space - inset` (:300), and half the inset is
//     returned (:309).
//
// Blink writes the expansion into the line's shape results (JustifyResults);
// louis14 returns it per opportunity for the sub-line emitter to apply. The
// opportunities are the line's ASCII spaces (countJustifyOpportunities):
// Blink's ShapeResultSpacing also counts the gaps between CJK ideographs, and
// leaves out trailing spaces (EndOffsetForJustify), which louis14 does not.
func ApplyJustification(space float64, target JustificationTarget, line *LineInfo, textContent string) (inset, expansion float64, ok bool) {
	if space <= 0 {
		return 0, 0, false
	}
	isRuby := target == JustificationTargetRubyText || target == JustificationTargetRubyBase
	count := countJustifyOpportunities(line, textContent)
	if count == 0 {
		if isRuby {
			return space / 2, 0, true
		}
		return 0, 0, false
	}
	var fullInset float64
	if isRuby {
		fullInset = space / float64(count+1)
		if target == JustificationTargetRubyText && line.LineStyle != nil {
			fullInset = min(2*line.LineStyle.GetFontSize(), fullInset)
		}
	}
	return fullInset / 2, (space - fullInset) / float64(count), true
}

// ApplyRubyAlign aligns a ruby base or ruby text line narrower than
// availableLineSize: it returns the space to leave on the line's left and
// right and the expansion of each of its justification opportunities. It
// ports blink::ApplyRubyAlign (third_party/blink/renderer/core/layout/
// inline/ruby_utils.cc:629-718 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The ruby-align is the line style's and the text-align the line's
// (LineInfo.GetTextAlign): `start` and `center` place the line whole;
// `space-between` justifies it edge to edge; `space-around`, the initial
// value, justifies it with an inset if its text-align is justify, and else
// follows text-align. onStartEdge and onEndEdge say the line is at that edge
// of a justified outer line, where the inset moves to the other side
// (https://drafts.csswg.org/css-ruby/#line-edge).
func ApplyRubyAlign(availableLineSize float64, onStartEdge, onEndEdge bool, line *LineInfo, textContent string) (lineLeft, lineRight, expansion float64) {
	space := availableLineSize - line.Width
	if space <= 0 {
		return 0, 0, 0
	}
	rubyAlign := css.RubyAlignSpaceAround
	if line.LineStyle != nil {
		rubyAlign = line.LineStyle.GetRubyAlign()
	}
	textAlign := line.TextAlign
	isLTR := line.BaseDirection != DirectionRTL
	switch rubyAlign {
	case css.RubyAlignSpaceAround:
		// We respect the text-align value if ruby-align is the initial value.
	case css.RubyAlignSpaceBetween:
		onStartEdge, onEndEdge = true, true
		textAlign = "justify"
	case css.RubyAlignStart:
		if isLTR {
			return 0, space, 0
		}
		return space, 0, 0
	case css.RubyAlignCenter:
		return space / 2, space / 2, 0
	}

	// Handle `space-around` and `space-between`.
	if textAlign == "justify" {
		var target JustificationTarget
		switch {
		case onStartEdge && onEndEdge:
			// Switch to `space-between` if this needs to align both edges.
			target = JustificationTargetNormal
		case line.IsRubyBase:
			target = JustificationTargetRubyBase
		default:
			target = JustificationTargetRubyText
		}
		if inset, expansion, ok := ApplyJustification(space, target, line, textContent); ok {
			switch {
			case onStartEdge && !onEndEdge:
				return 0, inset * 2, expansion
			case !onStartEdge && onEndEdge:
				return inset * 2, 0, expansion
			}
			return inset, inset, expansion
		}
		switch {
		case onStartEdge && !onEndEdge:
			return 0, space, 0
		case !onStartEdge && onEndEdge:
			return space, 0, 0
		}
		return space / 2, space / 2, 0
	}

	switch textAlign {
	case "start":
		textAlign = "left"
		if !isLTR {
			textAlign = "right"
		}
	case "end":
		textAlign = "right"
		if !isLTR {
			textAlign = "left"
		}
	}
	switch textAlign {
	case "left", "-webkit-left":
		return 0, space, 0
	case "right", "-webkit-right":
		return space, 0, 0
	case "center", "-webkit-center":
		return space / 2, space / 2, 0
	}
	return 0, 0, 0
}

// RubyBlockPositionCalculator places the ruby annotation lines of a line in
// the block direction. It ports blink::RubyBlockPositionCalculator
// (third_party/blink/renderer/core/layout/inline/ruby_utils.h and
// ruby_utils.cc:980-1404 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for the
// two ruby lines next to the base: every over annotation of the line is at
// the first over level and every under annotation at the first under level.
// Deeper levels (GroupLines' RubyLevel partition) are not ported.
type RubyBlockPositionCalculator struct {
	over, under rubyLine
}

// rubyLine is blink::RubyBlockPositionCalculator::RubyLine for the first
// level on one side of the base (ruby_utils.h; ruby_utils.cc:1340-1420 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type rubyLine struct {
	// present is whether any column of the line has an annotation on this
	// side. Only AnnotationMetrics reads it, to report Blink's zero for a
	// side without one.
	present bool
	// baseEmHeight is how far the base items of the ruby line's columns
	// reach past the baseline on the ruby line's side: em_height.ascent
	// (over) or em_height.descent (under) in PlaceLines (ruby_utils.cc:
	// 1113-1118, :1137-1142).
	baseEmHeight float64
	// blockStart and blockEnd are the ruby line's metrics
	// (RubyLine::metrics_, UpdateMetrics, ruby_utils.cc:1385-1404): the em
	// heights of all its annotation items united around their shared
	// baseline, as extents toward the block-start and the block-end.
	blockStart, blockEnd float64
}

// height is the block size of the ruby line (metrics.ascent +
// metrics.descent in PlaceLines).
func (l *rubyLine) height() float64 {
	return l.blockStart + l.blockEnd
}

// PlaceLines computes where the annotations of the ruby columns on a line
// go: on the em height of their columns' base items, the over ones sharing
// one baseline and the under ones another. It ports
// blink::RubyBlockPositionCalculator::PlaceLines for the first level of each
// side (ruby_utils.cc:1108-1154 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	// under
//	FontHeight em_height = ComputeLogicalLineEmHeight(
//	    base_line_items, (**first_under_iterator).BaseIndexList());
//	if (!em_height.LineHeight()) em_height = line_box_metrics;
//	LayoutUnit offset = em_height.descent;
//	FontHeight metrics = ruby_line->UpdateMetrics();
//	offset += metrics.ascent;  // the ruby line's baseline
//	offset += metrics.descent;
//	annotation_metrics_.descent = offset;
//	// over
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
// line_box_metrics. An annotation whose box has block-axis margins, borders
// or padding counts as that box (annotationBoxBlockAxisMetrics).
//
// baselineShifts[i] is how far vertical-align has moved columns[i] toward
// the line-under side: the em height of a base item is measured where the
// item is (ComputeEmHeight moves it by the item's block offset,
// ruby_utils.cc:106-107), so a column lowered by an enclosing inline box
// reaches less far over the line's baseline and further under it.
func (rbpc *RubyBlockPositionCalculator) PlaceLines(
	columns []*InlineItemResultRubyColumn,
	baselineShifts []float64,
	lineBox rubyLineBoxMetrics,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
	textContent string,
) {
	*rbpc = RubyBlockPositionCalculator{}
	var overHasEmHeight, underHasEmHeight bool
	for i, col := range columns {
		over, under, hasHeight := baseEmHeightFromSubLine(col.BaseLine, lineBox, wdm, fonts, centralBaseline)
		if len(col.AnnotationLines) == 0 {
			// A column without an annotation still holds its base's em
			// height on the line-over side: a stand-in for placing the
			// base's top- and bottom-aligned items against the line box
			// (TestRubyBaseLine_TopBottomAlignedIsNotCountedTwice).
			rbpc.over.present = true
			rbpc.over.baseEmHeight = max(rbpc.over.baseEmHeight, over-baselineShifts[i])
			overHasEmHeight = overHasEmHeight || hasHeight
			continue
		}
		for j, anno := range col.AnnotationLines {
			line, baseEmHeight, hasEmHeight := &rbpc.over, over-baselineShifts[i], &overHasEmHeight
			if col.PositionList[j] == RubyPositionUnder {
				line, baseEmHeight, hasEmHeight = &rbpc.under, under+baselineShifts[i], &underHasEmHeight
			}
			line.present = true
			line.baseEmHeight = max(line.baseEmHeight, baseEmHeight)
			*hasEmHeight = *hasEmHeight || hasHeight
			blockStart, blockEnd, isBox := annotationBoxBlockAxisMetrics(anno, wdm, fonts, centralBaseline)
			if !isBox {
				blockStart, blockEnd = annotationEmHeightFromSubLine(anno, wdm, fonts, centralBaseline, textContent)
			}
			line.blockStart = max(line.blockStart, blockStart)
			line.blockEnd = max(line.blockEnd, blockEnd)
		}
	}
	lineOver, lineUnder := lineBox.lineRelative(wdm)
	if !overHasEmHeight {
		rbpc.over.baseEmHeight = lineOver
	}
	if !underHasEmHeight {
		rbpc.under.baseEmHeight = lineUnder
	}
}

// AnnotationMetrics returns how far the line's annotations reach past the
// base baseline on the line-over side (ascent) and the line-under side
// (descent): the base's em height and the ruby line beyond it, or zero on a
// side with no annotation (blink::RubyBlockPositionCalculator::
// AnnotationMetrics; annotation_metrics_.descent = offset and
// annotation_metrics_.ascent = -offset, ruby_utils.cc:1129, :1153 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (rbpc *RubyBlockPositionCalculator) AnnotationMetrics() (ascent, descent float64) {
	if rbpc.over.present {
		ascent = rbpc.over.baseEmHeight + rbpc.over.height()
	}
	if rbpc.under.present {
		descent = rbpc.under.baseEmHeight + rbpc.under.height()
	}
	return ascent, descent
}

// line is the ruby line of the given position.
func (rbpc *RubyBlockPositionCalculator) line(position RubyPosition) *rubyLine {
	if position == RubyPositionUnder {
		return &rbpc.under
	}
	return &rbpc.over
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

// AnnotationOverhang is how far a ruby annotation wider than its base may
// extend over the content before (Start) and after (End) its column:
// blink::AnnotationOverhang (third_party/blink/renderer/core/layout/inline/
// ruby_utils.h:44-47 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type AnnotationOverhang struct {
	Start, End float64
}

// isSpaceForRubyOverhang reports the characters `ruby-overhang: spaces` lets
// an annotation overhang: the space separators (IsSpaceForRubyOverhang,
// ruby_utils.cc:32-34 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isSpaceForRubyOverhang(r rune) bool {
	return unicode.Is(unicode.Zs, r)
}

// isInlineBoxTag reports an inline box's open or close tag item, which the
// overhang functions look through.
func isInlineBoxTag(item *InlineItem) bool {
	return item.Type == InlineItemOpenTag || item.Type == InlineItemCloseTag
}

// ComputeRubyBaseInset is the space ruby-align leaves on each side of a ruby
// base line that is `space` narrower than its column, or ok false for an
// empty base: blink::ComputeRubyBaseInset (third_party/blink/renderer/core/
// layout/inline/justification_utils.cc:321-326 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which is
// ApplyJustificationInternal for kRubyBase without applying it; that returns
// nullopt for an empty line (:242-245).
func ComputeRubyBaseInset(space float64, baseLine *LineInfo, textContent string) (inset float64, ok bool) {
	if !baseLine.HasContent {
		return 0, false
	}
	inset, _, ok = ApplyJustification(space, JustificationTargetRubyBase, baseLine, textContent)
	return inset, ok
}

// findPreviousRubyIndex returns the index of the ruby column before
// results[index] with nothing but text, controls and tags between them, or
// -1: FindPreviousRubyIndex (ruby_utils.cc:205-224 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func findPreviousRubyIndex(results []InlineItemResult, index int) int {
	for i := index - 1; i >= 0; i-- {
		if results[i].RubyColumn != nil {
			return i
		}
		switch results[i].Item.Type {
		case InlineItemOpenTag, InlineItemCloseTag, InlineItemCloseRubyColumn,
			InlineItemOpenRubyColumn, InlineItemRubyLinePlaceholder,
			InlineItemText, InlineItemControl:
		default:
			return -1
		}
	}
	return -1
}

// getOverhang returns how far the annotation of a ruby column rubySize wide
// may overhang the content beside it, the column being about to become
// line.Results[rubyIndex]. It ports blink::GetOverhang (third_party/blink/
// renderer/core/layout/inline/ruby_utils.cc:259-435 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// With the initial `ruby-overhang: auto` each side overhangs by the base's
// inset, at most half an em of the annotation that sets the column's width.
// With `spaces` the start overhangs the white space before the column and
// the end the whole inset, which CommitPendingEndOverhang then limits to the
// white space after it.
//
// Not ported: the Han-kerning allowance of `spaces` (CanTrimHanKerningClose,
// Character::MaybeHanKerningMiddle, :401-420), because louis14 has no
// text-spacing-trim.
func (lb *LineBreaker) getOverhang(rubySize float64, baseLine *LineInfo, annotationLines []*LineInfo, line *LineInfo, rubyIndex int) AnnotationOverhang {
	var overhang AnnotationOverhang
	baseLineStyle := baseLine.LineStyle
	rubyAlign := baseLineStyle.GetRubyAlign()
	if rubyAlign == css.RubyAlignSpaceBetween {
		return overhang
	}
	var halfWidthOfAnnotationFont float64
	for _, annotationLine := range annotationLines {
		if annotationLine.Width == rubySize && annotationLine.LineStyle != nil {
			halfWidthOfAnnotationFont = annotationLine.LineStyle.GetFontSize() / 2
			break
		}
	}
	if halfWidthOfAnnotationFont == 0 {
		return overhang
	}
	space := rubySize - baseLine.Width
	if space <= 0 {
		return overhang
	}

	textContent := lb.itemsData.TextContent
	rubyBaseInset, hasInset := ComputeRubyBaseInset(space, baseLine, textContent)
	if !baseLineStyle.IsRubyOverhangSpaces() {
		if rubyAlign == css.RubyAlignStart {
			overhang.End = min(space, halfWidthOfAnnotationFont)
			return overhang
		}
		if !hasInset {
			return overhang
		}
		overhang.Start = min(rubyBaseInset, halfWidthOfAnnotationFont)
		overhang.End = overhang.Start
		return overhang
	}

	// `ruby-overhang: spaces` from here.
	if rubyIndex == 0 {
		if !hasInset {
			return overhang
		}
		overhang.End = rubyBaseInset
		if rubyAlign == css.RubyAlignStart {
			overhang.End = min(space, halfWidthOfAnnotationFont)
		}
		return overhang
	}

	results := line.Results
	// Find a previous item other than an inline box's tag.
	previousIndex := rubyIndex - 1
	for isInlineBoxTag(results[previousIndex].Item) && previousIndex > 0 {
		previousIndex--
	}

	// A previous ruby column's end overhang must not be overlapped.
	var previousRubyOverhangEnd float64
	if i := findPreviousRubyIndex(results, rubyIndex); i >= 0 {
		previousRubyOverhangEnd = results[i].RubyColumn.EndOverhang
	}

	// The white space before the column: whole control and all-space text
	// items, and the trailing spaces of the first item that has other text.
	var spaceOverhang, previousItemInlineSizeSum float64
scan:
	for ; previousIndex >= 0; previousIndex-- {
		previous := &results[previousIndex]
		previousItemInlineSizeSum += previous.InlineSize
		switch previous.Item.Type {
		case InlineItemControl:
			spaceOverhang += previous.InlineSize
		case InlineItemText:
			spaceStart := previous.TextEnd
			for spaceStart > previous.TextStart {
				r, size := utf8.DecodeLastRuneInString(textContent[previous.TextStart:spaceStart])
				if !isSpaceForRubyOverhang(r) {
					break
				}
				spaceStart -= size
			}
			if spaceStart == previous.TextEnd {
				break scan
			}
			if spaceStart > previous.TextStart {
				spaceOverhang += lb.measureResultText(previous, textContent[spaceStart:previous.TextEnd])
				break scan
			}
			spaceOverhang += previous.InlineSize
		default:
			break scan
		}
	}

	if !hasInset {
		return overhang
	}
	if rubyAlign == css.RubyAlignStart {
		overhang.End = min(space, rubyBaseInset*2)
		return overhang
	}
	overhang.Start = min(rubyBaseInset, spaceOverhang)
	overhang.Start = min(previousItemInlineSizeSum-previousRubyOverhangEnd, overhang.Start)
	overhang.End = rubyBaseInset
	return overhang
}

// hasTextEmphasisOnRubySide reports whether the text of textItem carries
// emphasis marks on the side the ruby of rubyStyle puts its annotation,
// where an annotation must not overhang it (the TextEmphasisWithRuby checks
// of CanApplyStartOverhang and CommitPendingEndOverhang, ruby_utils.cc:
// 480-484, :547-551 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (lb *LineBreaker) hasTextEmphasisOnRubySide(textItem *InlineItem, rubyStyle *css.Style) bool {
	wdm := lb.space.WritingDirection
	textStyle := lb.measuringStyle(textItem)
	if textStyle.GetTextEmphasisMark(wdm.IsHorizontal()) == "" {
		return false
	}
	emphasisOver := TextEmphasisLineLogicalOver(textStyle, textItem.Node, wdm.IsHorizontal(), wdm.WM == WritingModeSidewaysLR)
	return emphasisOver != rubyStyle.IsRubyPositionUnder()
}

// canApplyStartOverhang reports whether the column about to become
// line.Results[rubyIndex], whose ruby has rubyStyle, may overhang the item
// before it by *startOverhang, which it limits to half that item under
// `ruby-overhang: auto`. It ports blink::CanApplyStartOverhang (third_party/
// blink/renderer/core/layout/inline/ruby_utils.cc:446-502 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). As in getOverhang, the
// Han-kerning cases of `spaces` (:491-494) are not ported.
func (lb *LineBreaker) canApplyStartOverhang(line *LineInfo, rubyIndex int, rubyStyle *css.Style, startOverhang *float64) bool {
	if *startOverhang <= 0 {
		return false
	}
	// It takes the ruby item and the previous item.
	if rubyIndex < 1 {
		return false
	}
	results := line.Results
	previousIndex := rubyIndex - 1
	for isInlineBoxTag(results[previousIndex].Item) && previousIndex > 0 {
		previousIndex--
	}
	previous := &results[previousIndex]
	spaces := rubyStyle.IsRubyOverhangSpaces()
	if spaces && previous.Item.Type == InlineItemControl {
		return true
	}
	if previous.Item.Type != InlineItemText || previous.Item.Style == nil {
		return false
	}
	if lb.measuringStyle(previous.Item).GetFontSize() > rubyStyle.GetFontSize() {
		return false
	}
	if lb.hasTextEmphasisOnRubySide(previous.Item, rubyStyle) {
		return false
	}
	if spaces {
		r, _ := utf8.DecodeLastRuneInString(lb.itemsData.TextContent[previous.TextStart:previous.TextEnd])
		return isSpaceForRubyOverhang(r)
	}
	*startOverhang = min(*startOverhang, previous.InlineSize/2)
	return true
}

// commitPendingEndOverhang lets the last ruby column on line overhang the
// text about to be added after it, content of item, itemInlineSize wide, and
// returns the overhang taken, which the caller takes off the line's
// position. It ports blink::CommitPendingEndOverhang (third_party/blink/
// renderer/core/layout/inline/ruby_utils.cc:504-627 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Under `ruby-overhang: auto` only the first text after the column is
// overhung, by at most half its width; under `spaces` the white space after
// the column is, as far as the pending overhang reaches. The overhang taken
// narrows the column's result (InlineItemResultRubyColumn.
// baseInlineEndMargin). Blink also calls this for control items (:520,
// :541, :574-576), which louis14's line breaker handles apart from text and
// ends the line with; those cases are not ported. As in getOverhang, the
// Han-kerning allowance of `spaces` (:599-609) is not ported.
func (lb *LineBreaker) commitPendingEndOverhang(item *InlineItem, content string, itemInlineSize float64, line *LineInfo) float64 {
	results := line.Results
	i := len(results) - 1
	hasPreviousTextOrControl := false
	for ; i >= 0 && results[i].RubyColumn == nil; i-- {
		switch results[i].Item.Type {
		case InlineItemText, InlineItemControl:
			// Consecutive spaces.
			hasPreviousTextOrControl = true
		case InlineItemOpenTag, InlineItemCloseTag, InlineItemCloseRubyColumn,
			InlineItemOpenRubyColumn, InlineItemRubyLinePlaceholder:
		default:
			return 0
		}
	}
	if i < 0 {
		return 0
	}
	columnResult := &results[i]
	column := columnResult.RubyColumn
	if columnResult.PendingEndOverhang <= 0 {
		return 0
	}
	columnBaseLineStyle := column.BaseLine.LineStyle
	spaces := columnBaseLineStyle.IsRubyOverhangSpaces()
	if !spaces && hasPreviousTextOrControl {
		return 0
	}
	if item.Style == nil || columnBaseLineStyle.GetFontSize() < lb.measuringStyle(item).GetFontSize() {
		return 0
	}
	if lb.hasTextEmphasisOnRubySide(item, columnBaseLineStyle) {
		return 0
	}

	var endOverhang float64
	if !spaces {
		endOverhang = min(columnResult.PendingEndOverhang, itemInlineSize/2)
		columnResult.PendingEndOverhang = 0
	} else {
		leadingSpaces := content[:len(content)-len(strings.TrimLeftFunc(content, isSpaceForRubyOverhang))]
		if len(leadingSpaces) == len(content) {
			endOverhang = min(columnResult.PendingEndOverhang, itemInlineSize)
			columnResult.PendingEndOverhang -= endOverhang
		} else {
			endOverhang = min(columnResult.PendingEndOverhang, lb.measureItemText(item, leadingSpaces))
			columnResult.PendingEndOverhang = 0
		}
		column.EndOverhang += endOverhang
	}
	column.baseInlineEndMargin -= endOverhang
	columnResult.InlineSize -= endOverhang
	return endOverhang
}
