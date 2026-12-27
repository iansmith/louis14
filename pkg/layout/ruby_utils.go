package layout

import (
	"cmp"
	"math"
	"slices"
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
// lineBox is the line box the base's atomic inlines are aligned in. The
// result's hasHeight reports whether any item has an em height at all, which
// is what PlaceLines' `!em_height.LineHeight()` asks (ruby_utils.cc:1139 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func baseEmHeightFromSubLine(
	line *LineInfo,
	lineBox rubyLineBoxMetrics,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
) (emHeight rubyBaseEmHeight) {
	if line == nil {
		return emHeight
	}
	for i := range line.Results {
		r := &line.Results[i]
		if r.RubyColumn != nil {
			// The base items of a ruby column in the base are items of the
			// line too, inside the outer column's base range
			// (LogicalLineBuilder::PlaceRubyColumn hands the line box to
			// HandleItemResults for the base, logical_line_builder.cc:598-600
			// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			emHeight.unite(baseEmHeightFromSubLine(r.RubyColumn.BaseLine, lineBox, wdm, fonts, centralBaseline))
			continue
		}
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
				emHeight.unite(rubyBaseEmHeight{
					FontHeight: text.FontHeight{Ascent: itemOver, Descent: itemUnder},
					hasHeight:  blockStart+blockEnd != 0,
				})
			}
			continue
		}
		if r.Item == nil || !r.Item.hasTextFragment() || r.Item.Style == nil {
			continue
		}
		style := r.EffectiveStyle()
		fontSize, _, _, _, _ := fontPropsFromStyle(style)
		// Annotations sit on the base's em height on their side of it
		// (text.EmHeightAscent over, EmHeightDescent under), in every
		// writing mode: the normalized typo ascent and descent, which
		// ascent-override and descent-override leave alone, within the
		// primary font's ascent and descent, which they set (ComputeEmHeight,
		// core/layout/inline/ruby_utils.cc:82-107 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		fontPath := resolvePrimaryFontPath(style, fonts)
		var usedFonts []string // not read on the central baseline
		if !centralBaseline {
			usedFonts = r.usedFonts()
		}
		// A text item's em height is its font's normalized ascent and
		// descent, which are zero only at font-size 0.
		emHeight.unite(rubyBaseEmHeight{
			FontHeight: text.FontHeight{
				Ascent:  text.EmHeightAscent(fontSize, fontPath, fonts.Registry, centralBaseline, usedFonts...),
				Descent: EmHeightDescent(fontSize, fontPath, fonts.Registry, centralBaseline, usedFonts...),
			},
			hasHeight: fontSize > 0,
		})
	}
	return emHeight
}

// EmHeightDescent is how far below the baseline an under ruby annotation
// sits: the line-under counterpart of text.EmHeightAscent, the base's em
// height descent. ComputeEmHeight caps the run font's normalized typo descent,
// rounded up, at the primary font's descent and moves the height to the
// integer text top (core/layout/inline/ruby_utils.cc:90-107 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which moves it only on the
// central baseline, where the ascent Height() / 2 can be a half pixel.
func EmHeightDescent(fontSize float64, fontPath string, reg *text.FontRegistry, centralBaseline bool, usedFonts ...string) float64 {
	descent, normDescent := emHeightDescents(fontSize, fontPath, reg, centralBaseline, usedFonts)
	return min(math.Ceil(normDescent), descent) + descent - math.Ceil(descent)
}

// emHeightDescents returns the primary font's descent, and the normalized
// typo descent of the fonts the text is set in, for the alphabetic or
// central baseline: the line-under counterpart of text's emHeightAscents,
// with the same Height() / 2 on the central baseline.
func emHeightDescents(fontSize float64, fontPath string, reg *text.FontRegistry, centralBaseline bool, usedFonts []string) (descent, normDescent float64) {
	_, descent = FixedAscentAndDescent(fontSize, fontPath, reg, centralBaseline)
	if !centralBaseline {
		return descent, text.NormalizedTypoHeight(fontSize, fontPath, usedFonts).Descent
	}
	_, normDescent = text.CentralNormalizedTypoAscentAndDescent(fontSize)
	return descent, normDescent
}

// FixedAscentAndDescent is a font's FontMetrics::FixedAscent(baseline) and
// FixedDescent(baseline) (platform/fonts/font_metrics.h:130-138 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): its integer ascent and descent
// on the alphabetic baseline, and half its height each on the central one
// (FloatAscentInternal, font_metrics.cc:157-158 @ the same SHA), which is a
// half pixel for an odd height. The line box splits an odd height in whole
// pixels instead (lineRelativeAscentDescent).
func FixedAscentAndDescent(fontSize float64, fontPath string, reg *text.FontRegistry, centralBaseline bool) (ascent, descent float64) {
	ascent = text.FontAscentFromFont(fontSize, fontPath, reg)
	descent = text.FontDescentFromFont(fontSize, fontPath, reg)
	if centralBaseline {
		half := (ascent + descent) / 2
		return half, half
	}
	return ascent, descent
}

// annotationEmHeightFromSubLine returns the em height of the items of a
// ruby annotation sub-line, line-relative and without line-height leading:
// ComputeLogicalLineEmHeight(*annotation_items) (ruby_utils.cc:955-961 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It sizes the annotation's
// contribution to its ruby line and places its baseline.
//
// Each item's em height is Blink's ComputeEmHeight (core/layout/inline/
// ruby_utils.cc:82-107 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the
// normalized typo ascent and descent of the fonts the run is drawn in,
// each rounded up and capped at the primary font's height
// (GetFloatFontHeight, platform/fonts/font_metrics.h:131-158): the fonts
// of the run's shape result.
func annotationEmHeightFromSubLine(
	line *LineInfo,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
) (emHeight text.FontHeight) {
	if line == nil {
		return emHeight
	}
	for i := range line.Results {
		r := &line.Results[i]
		if r.RubyColumn != nil {
			// The base items of a ruby column in an annotation line are
			// items of that line: PlaceRubyAnnotation builds it with a full
			// CreateLine, whose PlaceRubyColumn adds the base to it
			// (logical_line_builder.cc:598-600, :665-666 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			emHeight.Unite(annotationEmHeightFromSubLine(r.RubyColumn.BaseLine, wdm, fonts, centralBaseline))
			continue
		}
		if r.Item != nil && r.Item.Type == InlineItemAtomicInline {
			// atomicInlineEmHeight is measured toward the block edges, which
			// are line-under and line-over in flipped lines. The heights are
			// united into a zero FontHeight, so a side that ends short of the
			// baseline counts as zero (`FontHeight height;` in
			// ComputeLogicalLineEmHeight, ruby_utils.cc:956 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; FontHeight() is zero,
			// not Empty(), platform/fonts/font_height.h:18-25).
			if blockStart, blockEnd, ok := atomicInlineEmHeight(r, wdm, rubyAnnotationAtomicInlineBlockOffset(r, wdm, centralBaseline)); ok {
				emHeight.Unite(lineRelativeFontHeight(wdm, blockStart, blockEnd))
			}
			continue
		}
		if r.Item == nil || !r.Item.hasTextFragment() || r.Item.Style == nil {
			continue
		}
		style := r.EffectiveStyle()
		fontSize, _, _, _, _ := fontPropsFromStyle(style)
		primaryPath := resolvePrimaryFontPath(style, fonts)
		runPaths := []string{""} // the run's fonts are not read on the central baseline
		if !centralBaseline {
			runPaths = r.usedFonts()
			if len(runPaths) == 0 {
				// A run without text has its primary font's em height.
				runPaths = []string{primaryPath}
			}
		}
		for _, runPath := range runPaths {
			ascent, descent := computeEmHeight(fontSize, runPath, primaryPath, fonts.Registry, centralBaseline)
			emHeight.Unite(text.FontHeight{Ascent: ascent, Descent: descent})
		}
	}
	return emHeight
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
	ascent, height := textFragmentMetrics(style, fonts, wdm, centralBaseline)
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
// sides: Blink's line_box_metrics.
func (m rubyLineBoxMetrics) lineRelative(wdm WritingDirectionMode) text.FontHeight {
	return lineRelativeFontHeight(wdm, m.ascent, m.descent)
}

// lineRelativeFontHeight is the line-relative height of extents measured
// toward a line's block-start and block-end: over is the block-end in
// flipped lines (vertical-lr), else the block-start.
func lineRelativeFontHeight(wdm WritingDirectionMode, blockStart, blockEnd float64) text.FontHeight {
	over, under := wdm.lineToBlock(blockStart, blockEnd)
	return text.FontHeight{Ascent: over, Descent: under}
}

// verticalAlignLengthShift is the baseline_shift of a box with style's
// vertical-align length or percentage, toward line-under (blink::
// InlineLayoutStateStack::ApplyBaselineShift, inline_box_state.cc:1306-1314 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); 0 for a keyword.
func verticalAlignLengthShift(style *css.Style) float64 {
	if style == nil {
		return 0
	}
	return -style.GetVerticalAlignOffset()
}

// lineShiftToBlock converts a shift toward line-under to one toward the
// block-end: the sign flips in flipped lines, whose line-under side is the
// block-start. Blink keeps the line's offsets line-relative and converts them
// at the end (FragmentItemsBuilder::ConvertToPhysical's
// line_converter, fragment_items_builder.cc:377-419, with ToLineWritingMode,
// platform/text/writing_mode.h:76-79 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func lineShiftToBlock(wdm WritingDirectionMode, shift float64) float64 {
	if wdm.IsFlippedLines() {
		return -shift
	}
	return shift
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
// createLineBoxEx aligns an atomic inline in its line. Both the box's
// placement and its em height read this, so the annotation sits on the box
// where it is.
func rubyBaseAtomicInlineBlockOffset(r *InlineItemResult, lineBox rubyLineBoxMetrics, wdm WritingDirectionMode, centralBaseline bool) float64 {
	if r.LayoutResult == nil || r.LayoutResult.Fragment == nil {
		return 0
	}
	blockSize := NewLogicalFragment(wdm, r.LayoutResult.Fragment).BlockSize()
	top := atomicInlineLineTop(r, blockSize, lineBox.ascent+lineBox.descent, lineBox.ascent, wdm, centralBaseline)
	return top + lineShiftToBlock(wdm, verticalAlignLengthShift(r.Item.Style)) - lineBox.ascent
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
	ascent := atomicInlineAscent(r, blockSize, wdm, centralBaseline)
	return lineShiftToBlock(wdm, verticalAlignLengthShift(r.Item.Style)) - ascent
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
// paint paths (drawTextEmphasis, drawVerticalEmphasisMarks) so paint never
// exceeds the layout outset.
func EmphasisMarkFontSize(baseFontSize float64) float64 {
	return math.Round(baseFontSize * 0.5)
}

// EmphasisMarkAscentAndDescent returns the ascent and descent of the
// text-emphasis mark of text set in font at fontSize: the normalized typo
// ascent and descent of the font that has the mark's glyph, at the mark's
// size, or zero when the mark has no font (Font::EmphasisMarkAscent /
// EmphasisMarkDescent, platform/fonts/font.cc:259-281 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, with TextEmphasisAsRuby stable).
// Their sum is Font::EmphasisMarkHeight (:283-294). Layout
// (emphasisMarkOutsetsFromLine) and paint (drawTextEmphasis,
// drawVerticalEmphasisMarks) share them.
func EmphasisMarkAscentAndDescent(font *text.Font, mark string, fontSize float64) (ascent, descent float64) {
	markFontPath := font.EmphasisMarkFontPath(mark, fontSize)
	if markFontPath == "" {
		return 0, 0
	}
	return text.NormalizedTypoAscentAndDescent(EmphasisMarkFontSize(fontSize), markFontPath)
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
// line-height leading, same basis as baseEmHeightFromSubLine), moved by the
// item's annotation metrics (textEmphasisAnnotationMetrics), + the mark's
// em height: that of the font that has the mark's glyph
// (EmphasisMarkAscentAndDescent), in every writing mode.
//
// The items are those of the line box: the line's own and those of the base
// of each ruby column, to any depth (LogicalLineBuilder::PlaceRubyColumn
// adds them to it, logical_line_builder.cc:598-600 @ the same SHA), not
// those of annotation lines. rbpc holds the line's ruby columns, grouped
// and placed, with their layout annotation metrics.
//
// The results are line-relative: over is block-end in vertical-lr; the
// caller grows the matching sides (growLineSides).
func emphasisMarkOutsetsFromLine(
	line *LineInfo,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
	rbpc *RubyBlockPositionCalculator,
) (over, under float64) {
	if line == nil {
		return 0, 0
	}
	isHorizontal := !wdm.IsVertical()
	var handleItemResults func(results []InlineItemResult, matchedColumn *LogicalRubyColumn)
	handleItemResults = func(results []InlineItemResult, matchedColumn *LogicalRubyColumn) {
		for i := range results {
			r := &results[i]
			if r.RubyColumn != nil {
				if r.RubyColumn.BaseLine != nil {
					handleItemResults(r.RubyColumn.BaseLine.Results, rbpc.matchedColumn(matchedColumn, r.RubyColumn))
				}
				continue
			}
			if r.Item == nil || !r.Item.hasTextFragment() {
				continue
			}
			style := r.EffectiveStyle()
			if style == nil {
				continue
			}
			mark := style.GetTextEmphasisMark(isHorizontal)
			if mark == "" {
				continue
			}
			fit := r.textFitScale
			style = fit.scaledFontStyle(style)
			fontSize, _, _, _, _ := fontPropsFromStyle(style)
			font := resolveFont(style, fonts)
			fontPath := font.FontPathForCharacter(' ')
			var base text.FontHeight
			base.Ascent, base.Descent = lineRelativeAscentDescent(fontSize, fontPath, fonts.Registry, centralBaseline)
			base = fit.applyToFont(base, centralBaseline)
			markAsc, markDesc := EmphasisMarkAscentAndDescent(font, mark, fontSize)
			markHeight := markAsc + markDesc
			// InlineBoxState::ComputeEmphasisMarkOutsets
			// (inline_box_state.cc:208-223 @
			// feb46ee808abee961e9321277b70b55697d3f8ad).
			markHeight = scaleLength(markHeight, fit.PaintScale())
			// ComputeAnnotationOverflow puts the mark past the item's edge
			// on its side moved by the item's annotation ascent or descent
			// (ruby_utils.cc:775-780 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): toward the baseline
			// by the em-height adjustment of that edge, or out to the
			// annotation of the item's ruby column.
			annotationMetrics := textEmphasisAnnotationMetrics(r, wdm, fonts, matchedColumn)
			if TextEmphasisLineLogicalOver(style, isHorizontal, wdm.WM == WritingModeSidewaysLR) {
				over = max(over, base.Ascent+annotationMetrics.Ascent+markHeight)
			} else {
				under = max(under, base.Descent+annotationMetrics.Descent+markHeight)
			}
		}
	}
	handleItemResults(line.Results, nil)
	return over, under
}

// matchedColumn is the column whose annotation the text-emphasis marks of
// the items of rubyColumn's base are placed past, given outer, the one for
// the items around rubyColumn: SetTextEmphasisAnnotationMetrics's
// matched_column for them (ruby_utils.cc:911-918 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	for (const auto& column : column_list) {
//	  if (column->start_index <= idx &&
//	      idx < column->start_index + column->size) {
//	    matched_column = column.Get();
//	    break;
//	  }
//	}
//
// The list is in creation order, in which a column comes before the columns
// in its base and its base range holds theirs
// (logicalRubyColumnBuilder.placeRubyColumn), so the first match is the
// outermost column around the item that has an annotation: outer if there
// is one, else rubyColumn's first. For text in a ruby in a ruby base that
// is the outer ruby's column, whose own annotation is beyond the inner
// one's. Ported as written.
func (rbpc *RubyBlockPositionCalculator) matchedColumn(outer *LogicalRubyColumn, rubyColumn *InlineItemResultRubyColumn) *LogicalRubyColumn {
	if outer != nil {
		return outer
	}
	return rbpc.logicalColumn(rubyColumn, 0)
}

// textEmphasisAnnotationMetrics is PhysicalFragment.AnnotationMetrics for a
// text item of the given style: zero without a text-emphasis mark, else
// what blink::SetTextEmphasisAnnotationMetrics stores on the item
// (ruby_utils.cc:898-946 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	const LayoutUnit over_initial = -used_font.FixedAscent(font_baseline);
//	const LayoutUnit under_initial = used_font.FixedDescent(font_baseline);
//	std::tie(over, under) = AdjustTextOverUnderOffsetsForEmHeight(
//	    over, under, font_baseline, used_font, *item.shape_result);
//	if (matched_column) {
//	  if (matched_column->layout_annotation_metrics.ascent)
//	    over = -matched_column->layout_annotation_metrics.ascent;
//	  if (matched_column->layout_annotation_metrics.descent)
//	    under = matched_column->layout_annotation_metrics.descent;
//	}
//	item.annotation_metrics = {over_initial - over, under - under_initial};
//
// So an edge moves toward the baseline by its em-height adjustment
// (text.EmHeightOverAdjustment, EmHeightUnderAdjustment), or out to where
// the annotations of matchedColumn end on that side. matchedColumn is the
// ruby column the item is a base item of
// (RubyBlockPositionCalculator.matchedColumn), nil for none.
//
// The baseline is the item's own (style->GetFontBaseline(), :920), which
// is the alphabetic one for sideways text in a line on the central
// baseline; paint asks the same of the fragment's style. wdm is the line's,
// which says whether the style has a mark. The
// edges are adjusted for the fonts of the item's shape result (:51-72).
func textEmphasisAnnotationMetrics(r *InlineItemResult, wdm WritingDirectionMode, fonts text.FontConfig, matchedColumn *LogicalRubyColumn) text.FontHeight {
	style := r.EffectiveStyle()
	if style == nil || style.GetTextEmphasisMark(!wdm.IsVertical()) == "" {
		return text.FontHeight{}
	}
	centralBaseline := NewWritingDirectionMode(style).UsesCentralBaselineWithStyle(style)
	style = r.textFitScale.scaledFontStyle(style)
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	fontPath := resolvePrimaryFontPath(style, fonts)
	adjustments := r.textFitScale.emHeightAdjustments(fontSize, fontPath, fonts.Registry, centralBaseline, r.usedFonts())
	metrics := text.FontHeight{Ascent: -adjustments.Ascent, Descent: -adjustments.Descent}
	if matchedColumn != nil {
		// text-fit does not scale the base of a ruby column.
		ascent, descent := FixedAscentAndDescent(fontSize, fontPath, fonts.Registry, centralBaseline)
		if layout := matchedColumn.layoutAnnotationMetrics; layout.Ascent != 0 {
			metrics.Ascent = layout.Ascent - ascent
		}
		if layout := matchedColumn.layoutAnnotationMetrics; layout.Descent != 0 {
			metrics.Descent = layout.Descent - descent
		}
	}
	return metrics
}

// EmHeightUnderAdjustment is the line-under counterpart of
// text.EmHeightOverAdjustment: how far an emphasized text item's under edge
// moves toward the baseline before its emphasis mark is placed, the primary
// font's descent less the greatest normalized typo descent of usedFonts (of
// the primary font when there are none), floored and never negative
// (AdjustTextOverUnderOffsetsForEmHeight, core/layout/inline/
// ruby_utils.cc:36-79 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b: the
// primary descent is the line height less the primary ascent, :47-48).
// Blink stores it as the item's negated annotation descent
// (SetTextEmphasisAnnotationMetrics, :898-941), which
// TextPainter::SetEmphasisMark (core/paint/text_painter.cc:531-532) and
// ComputeAnnotationOverflow (ruby_utils.cc:779-780) both apply.
func EmHeightUnderAdjustment(fontSize float64, fontPath string, reg *text.FontRegistry, centralBaseline bool, usedFonts ...string) float64 {
	descent, normDescent := emHeightDescents(fontSize, fontPath, reg, centralBaseline, usedFonts)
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

// RubyLevel is blink::RubyBlockPositionCalculator::RubyLevel
// (third_party/blink/renderer/core/layout/inline/ruby_utils.h:137-145 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a ruby base or annotation
// level.
//
//	The base -> []
//	The first annotation over the base -> [1]
//	The second annotation under the base -> [-2]
//	The first annotation under the first annotation over the base -> [1, -1]
type RubyLevel []int32

// rubyBaseEmHeight is the em height of the base items of a ruby column where
// they are on the line, line-relative, and whether any of them has one: what
// ComputeLogicalLineEmHeight(base_line_items, BaseIndexList()) unites for
// the column's base range, and PlaceLines' `!em_height.LineHeight()`
// (ruby_utils.cc:1112-1116, :1137-1141 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). See baseEmHeightFromSubLine.
type rubyBaseEmHeight struct {
	text.FontHeight
	hasHeight bool
}

// unite grows the em height to hold other's.
func (h *rubyBaseEmHeight) unite(other rubyBaseEmHeight) {
	h.Unite(other.FontHeight)
	h.hasHeight = h.hasHeight || other.hasHeight
}

// LogicalRubyColumn is blink::LogicalRubyColumn
// (third_party/blink/renderer/core/layout/inline/inline_box_state.h:395-429
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): one annotation line of a ruby
// column with the range of line items that is its base.
//
// Blink's holds the annotation's LogicalLineItems (annotation_items). louis14
// places ruby lines before it emits any item, so a column names its
// annotation line (column, annotationIndex) and carries what
// RubyBlockPositionCalculator reads from the items: baseEmHeight,
// annotationEmHeight and annotationBox. Not ported: base_insets (the emitter
// aligns the base itself, emitRubyColumnFragments) and state_stack other
// than its RubyColumnList().
type LogicalRubyColumn struct {
	// startIndex is the index of the column's first base item among the
	// items of its line, and size the number of base items: start_index and
	// size. They order and nest the columns of a line; see
	// logicalRubyColumnBuilder for what counts as an item.
	startIndex, size int

	// rubyPosition is the side of the base the annotation is on:
	// ruby_position.
	rubyPosition RubyPosition

	// rubyAnnotationLine is the annotation line.
	rubyAnnotationLine

	// baseEmHeight is the em height of the base items. It is set for the
	// columns of the line itself, which a first-level ruby line reads, and
	// left zero for the columns of an annotation line, which are never on
	// one.
	baseEmHeight rubyBaseEmHeight

	// annotationEmHeight is ComputeLogicalLineEmHeight(*annotation_items),
	// line-relative.
	annotationEmHeight text.FontHeight

	// annotationBox is what the annotation adds to its ruby line's metrics
	// in place of annotationEmHeight when its ruby text box has block-axis
	// margins, borders or padding (annotationBoxBlockAxisMetrics), else nil.
	annotationBox *text.FontHeight

	// annotationMetrics is the height of the ruby annotations in this
	// column, with those nested in its annotation line: annotation_metrics,
	// which HandleRubyLine sets. At the pin only the TextEmphasisWithRuby
	// branch of InlineLayoutAlgorithm::CreateLine reads it, which the stable
	// TextEmphasisAsRuby flag shadows (inline_layout_algorithm.cc:419-428 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	annotationMetrics text.FontHeight

	// layoutAnnotationMetrics is layout_annotation_metrics: how far the
	// column's annotation, and those of the rubies in it, reach from the
	// base baseline once the ruby lines are placed, or zero on a side with
	// none. Text-emphasis marks on the column's base are placed past it
	// (UpdateColumnLayoutAnnotationMetrics, textEmphasisAnnotationMetrics).
	layoutAnnotationMetrics text.FontHeight

	// rubyColumnList is the columns of the rubies in the annotation line:
	// RubyColumnList().
	rubyColumnList []*LogicalRubyColumn

	// rubyLine is the ruby line GroupLines put the annotation on, nil
	// before. No Blink analog: AccumulateColumnOffsets searches ruby_lines_
	// for the column (ruby_utils.cc:1203-1210 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and PlaceLines moves the
	// annotation's items; louis14 emits them afterwards and asks
	// (emitRubyColumnFragments).
	rubyLine *rubyLine
}

// endIndex is LogicalRubyColumn::EndIndex().
func (c *LogicalRubyColumn) endIndex() int {
	return c.startIndex + c.size
}

// logicalRubyColumnBuilder creates the LogicalRubyColumns of a line from its
// results: the part of blink::LogicalLineBuilder that RubyBlockPositionCalculator
// depends on (HandleItemResults, PlaceRubyColumn and PlaceRubyAnnotation,
// third_party/blink/renderer/core/layout/inline/logical_line_builder.cc:
// 289-309, :550-675 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink
// creates the columns while it adds the line's items to the line box;
// louis14 emits fragments after the ruby lines are placed
// (emitRubyColumnFragments), so this walks the results first, counting the
// items Blink would have added.
//
// The count is of results, not of Blink's line items, and only its order
// matters: HandleRubyLine compares a column's end with the next column's
// start.
type logicalRubyColumnBuilder struct {
	// The line's context for measuring em heights.
	lineBoxMetrics  rubyLineBoxMetrics
	wdm             WritingDirectionMode
	fonts           text.FontConfig
	centralBaseline bool
}

// rubyLineItems stands for a LogicalLineItems that HandleItemResults fills
// and the box state stack that holds its ruby columns: the line box, or the
// line of one annotation.
type rubyLineItems struct {
	// size is line_box.size().
	size int
	// columnList is box_states_->RubyColumnList() of the line box, or
	// LogicalRubyColumn::RubyColumnList() of an annotation line.
	columnList []*LogicalRubyColumn
	// isAnnotation is set for the line of an annotation.
	isAnnotation bool
	// baselineShift is how far vertical-align has moved the result of the
	// line that is being added toward the line-under side, with all that is
	// in it. The line box only.
	baselineShift float64
}

// build returns the ruby columns of line in creation order
// (InlineLayoutStateStack::RubyColumnList()), and the base em height of each
// ruby column of the line that has no annotation, which PlaceLines holds on
// the over side. baselineShifts is computeLineMetricsEx's.
func (b *logicalRubyColumnBuilder) build(line *LineInfo, baselineShifts lineBaselineShifts) (columnList []*LogicalRubyColumn, unannotated []rubyBaseEmHeight) {
	var lineBox rubyLineItems
	for i := range line.Results {
		rubyColumn := line.Results[i].RubyColumn
		if rubyColumn == nil {
			lineBox.size++
			continue
		}
		// The em height of a base item is measured where the item is
		// (ComputeEmHeight moves it by the item's block offset,
		// ruby_utils.cc:106-107 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
		// so a column lowered by an enclosing inline box reaches less far
		// over the line's baseline and further under it. The shift is
		// toward the block-end, which is line-over in flipped lines.
		lineBox.baselineShift = baselineShifts.result(i)
		if b.wdm.IsFlippedLines() {
			lineBox.baselineShift = -lineBox.baselineShift
		}
		if len(rubyColumn.AnnotationLines) == 0 {
			unannotated = append(unannotated, b.baseEmHeight(rubyColumn, lineBox.baselineShift))
		}
		b.placeRubyColumn(rubyColumn, &lineBox)
	}
	return lineBox.columnList, unannotated
}

// handleItemResults is LogicalLineBuilder::HandleItemResults for the results
// of a ruby base or annotation line (logical_line_builder.cc:289-309 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a ruby column is placed, and
// every other result counts as one item of the line.
func (b *logicalRubyColumnBuilder) handleItemResults(results []InlineItemResult, lineBox *rubyLineItems) {
	for i := range results {
		if rubyColumn := results[i].RubyColumn; rubyColumn != nil {
			b.placeRubyColumn(rubyColumn, lineBox)
		} else {
			lineBox.size++
		}
	}
}

// placeRubyColumn is the part of LogicalLineBuilder::PlaceRubyColumn that
// sets up the LogicalRubyColumns (logical_line_builder.cc:587-632 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	// Set up LogicalRubyColumns. This should be done before consuming the base
//	// InlineItemResults because it might contain ruby columns, and annotation
//	// level detection depends on the LogicalRubyColumn creation order.
//	wtf_size_t start_index = line_box.size();
//	wtf_size_t ruby_column_start_index = box_states_->RubyColumnList().size();
//	for (const RubyPosition position : ruby_column.position_list) {
//	  LogicalRubyColumn& logical_column = box_states_->CreateRubyColumn();
//	  logical_column.start_index = start_index;
//	  logical_column.ruby_position = position;
//	}
//	box = HandleItemResults(line_info, *ruby_column.base_line.MutableResults(),
//	                        &line_box, /* main_line_helper */ nullptr, box);
//	...
//	wtf_size_t column_base_size = line_box.size() - start_index;
//	for (wtf_size_t i = 0; i < ruby_column.annotation_line_list.size(); ++i) {
//	  ...
//	  logical_column.size = column_base_size;
//	  PlaceRubyAnnotation(item_result, line_available_size, i,
//	                      ruby_column.annotation_line_list[i], logical_column);
//	}
//
// A column in the base is therefore created after its outer column, in the
// same list, with a base range inside the outer one's. A column without an
// annotation creates nothing itself.
//
// Blink's base line starts and ends with a kRubyLinePlaceholder result
// (inline_items_builder.cc:1631, :1604; LineBreaker::AddRubyColumnResult
// reads the first, line_breaker.cc:3628-3632), each of which is a line item
// (logical_line_builder.cc:297-309). louis14's sub-line breaker skips
// placeholders, so they are counted here: a base range is never empty, and
// that of a column in a base is strictly inside the outer one's.
func (b *logicalRubyColumnBuilder) placeRubyColumn(rubyColumn *InlineItemResultRubyColumn, lineBox *rubyLineItems) {
	startIndex := lineBox.size
	rubyColumnStartIndex := len(lineBox.columnList)
	for i, position := range rubyColumn.PositionList {
		lineBox.columnList = append(lineBox.columnList, &LogicalRubyColumn{
			startIndex:         startIndex,
			rubyPosition:       position,
			rubyAnnotationLine: rubyAnnotationLine{rubyColumn, i},
		})
	}

	lineBox.size++
	if rubyColumn.BaseLine != nil {
		b.handleItemResults(rubyColumn.BaseLine.Results, lineBox)
	}
	lineBox.size++
	columnBaseSize := lineBox.size - startIndex

	if len(rubyColumn.AnnotationLines) == 0 {
		return
	}
	var baseEmHeight rubyBaseEmHeight
	if !lineBox.isAnnotation {
		baseEmHeight = b.baseEmHeight(rubyColumn, lineBox.baselineShift)
	}
	for i, annotationLine := range rubyColumn.AnnotationLines {
		logicalColumn := lineBox.columnList[rubyColumnStartIndex+i]
		logicalColumn.size = columnBaseSize
		logicalColumn.baseEmHeight = baseEmHeight
		b.placeRubyAnnotation(annotationLine, logicalColumn)
	}
}

// placeRubyAnnotation is the part of LogicalLineBuilder::PlaceRubyAnnotation
// that RubyBlockPositionCalculator depends on (logical_line_builder.cc:
// 637-675 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the annotation line
// is built as a line of its own, with its own box state stack, so the
// columns of the rubies in it are in logicalColumn's list. Its items are
// measured here, since louis14 does not keep them.
func (b *logicalRubyColumnBuilder) placeRubyAnnotation(annotationLine *LineInfo, logicalColumn *LogicalRubyColumn) {
	if annotationLine == nil {
		return
	}
	logicalColumn.annotationEmHeight = annotationEmHeightFromSubLine(annotationLine, b.wdm, b.fonts, b.centralBaseline)
	if blockStart, blockEnd, isBox := annotationBoxBlockAxisMetrics(annotationLine, b.wdm, b.fonts, b.centralBaseline); isBox {
		box := lineRelativeFontHeight(b.wdm, blockStart, blockEnd)
		logicalColumn.annotationBox = &box
	}
	annotationItems := rubyLineItems{isAnnotation: true}
	b.handleItemResults(annotationLine.Results, &annotationItems)
	logicalColumn.rubyColumnList = annotationItems.columnList
}

// baseEmHeight is the em height of the base items of rubyColumn, a column
// of the line box that vertical-align has moved by baselineShift toward the
// line-under side.
func (b *logicalRubyColumnBuilder) baseEmHeight(rubyColumn *InlineItemResultRubyColumn, baselineShift float64) rubyBaseEmHeight {
	emHeight := baseEmHeightFromSubLine(rubyColumn.BaseLine, b.lineBoxMetrics, b.wdm, b.fonts, b.centralBaseline)
	emHeight.Move(baselineShift)
	return emHeight
}

// RubyBlockPositionCalculator calculates the block positions of the ruby
// annotation lines of a line. It ports blink::RubyBlockPositionCalculator
// (third_party/blink/renderer/core/layout/inline/ruby_utils.h:132-281 and
// ruby_utils.cc:977-1429 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// GroupLines puts every annotation on the ruby line of its level, and
// PlaceLines stacks the ruby lines outward from the base.
//
// PlaceLines is the pin's sorted path (ruby_utils.cc:1096-1154). Its tree
// path (BuildTree, ComputeRelativeOffsets and ComputeOffsetsFromBase,
// :1080-1094, :1230-1333) is behind the experimental TreeRubyPlacement flag
// at the pin (platform/runtime_enabled_features.json5:6435-6436) and is not
// ported. The LOU-1230 drift survey read Chromium main @
// d85b62fe427715eaf0a067df0e56517aa2148861 (2026-12-21) as having dropped
// the flag and the sorted path (ruby_utils.cc:1120-1130 there); not
// verified again for LOU-1235. The two agree for every level of length one
// and differ for the annotations of an annotation line. A rubyLine carries
// its level so the tree can be built from the same lines.
type RubyBlockPositionCalculator struct {
	// rubyLines is ruby_lines_: in creation order after GroupLines, the
	// base level first, and from the lowest to the highest after PlaceLines.
	rubyLines []*rubyLine

	// annotationMetrics is annotation_metrics_: the annotation distance
	// from the base baseline on each side.
	annotationMetrics text.FontHeight

	// columnOfAnnotation is the column GroupLines grouped for each
	// annotation line (logicalColumn). No Blink analog: Blink's line
	// builder holds the LogicalRubyColumn while it adds the column's items;
	// louis14 emits them after the ruby lines are placed and asks.
	columnOfAnnotation map[rubyAnnotationLine]*LogicalRubyColumn
}

// rubyAnnotationLine names column.AnnotationLines[annotationIndex].
type rubyAnnotationLine struct {
	column          *InlineItemResultRubyColumn
	annotationIndex int
}

// rubyLine is blink::RubyBlockPositionCalculator::RubyLine (ruby_utils.h:
// 147-208; ruby_utils.cc:1338-1422 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the ruby annotations of one
// annotation level.
//
// Not ported: base_index_list_, the indexes of the base items of a
// first-level line. PlaceLines unites the base em heights of the line's
// columns instead (baseEmHeight), each of which is the em height of the
// column's base range.
type rubyLine struct {
	// level is level_.
	level RubyLevel

	// columnList is column_list_.
	columnList []*LogicalRubyColumn

	// metrics is metrics_: the metrics of the line's annotations united
	// around their shared baseline, line-relative (updateMetrics).
	metrics text.FontHeight

	// start is how far from the base baseline, on the line's side, the
	// ruby line starts: PlaceLines' `offset` when it reaches the line, as a
	// distance. It is the em height of the base items for a first-level
	// line, and the far edge of the line before for any other. Blink keeps
	// the line's baseline (offset_), which is past it by the line's metrics
	// on the base's side: offset().
	start float64
}

// isBaseLevel is RubyLine::IsBaseLevel().
func (l *rubyLine) isBaseLevel() bool {
	return len(l.level) == 0
}

// isFirstOverLevel is RubyLine::IsFirstOverLevel().
func (l *rubyLine) isFirstOverLevel() bool {
	return len(l.level) == 1 && l.level[0] == 1
}

// isFirstUnderLevel is RubyLine::IsFirstUnderLevel().
func (l *rubyLine) isFirstUnderLevel() bool {
	return len(l.level) == 1 && l.level[0] == -1
}

// compare orders ruby lines as RubyLine::operator< does (ruby_utils.cc:
// 1356-1367 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which "defines
// lines below are smaller than lines above": the levels are compared at the
// first entry they differ in, an entry past the end of a level counting as
// 0. The result is negative when l is below another.
func (l *rubyLine) compare(another *rubyLine) int {
	level1, level2 := l.level, another.level
	i := 0
	for i < len(level1) && i < len(level2) && level1[i] == level2[i] {
		i++
	}
	var value1, value2 int32
	if i < len(level1) {
		value1 = level1[i]
	}
	if i < len(level2) {
		value2 = level2[i]
	}
	return cmp.Compare(value1, value2)
}

// updateMetrics is RubyLine::UpdateMetrics (ruby_utils.cc:1385-1404 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the em heights of the
// annotation items of every column of the line, united. An annotation whose
// ruby text box has block-axis margins counts as that box with its margins
// (annotationBoxBlockAxisMetrics).
func (l *rubyLine) updateMetrics() text.FontHeight {
	l.metrics = text.FontHeight{}
	for _, column := range l.columnList {
		if column.annotationBox == nil {
			l.metrics.Unite(column.annotationEmHeight)
		} else {
			l.metrics.Unite(*column.annotationBox)
		}
	}
	return l.metrics
}

// baseEmHeight is the em height of the base items of the line's columns:
// ComputeLogicalLineEmHeight(base_line_items, BaseIndexList()) for a
// first-level line, whose index list holds the base range of each of its
// columns (RubyLine::MaybeRecordBaseIndexes, ruby_utils.cc:1374-1383 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (l *rubyLine) baseEmHeight() rubyBaseEmHeight {
	var emHeight rubyBaseEmHeight
	for _, column := range l.columnList {
		emHeight.unite(column.baseEmHeight)
	}
	return emHeight
}

// side is the side of the base the ruby line is stacked on: under for a
// level that starts negative, as [-2] and [-1 1] do, else over. An
// annotation of an annotation line is on its outermost line's side whatever
// its own ruby-position.
func (l *rubyLine) side() RubyPosition {
	if !l.isBaseLevel() && l.level[0] < 0 {
		return RubyPositionUnder
	}
	return RubyPositionOver
}

// offset is RubyLine::Offset(): the ruby line's baseline from the base
// baseline, negative on the line-over side. PlaceLines (ruby_utils.cc:
// 1123-1127, :1147-1151 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	offset += metrics.ascent;   // under
//	ruby_line->SetOffset(offset);
//	offset -= metrics.descent;  // over
//	ruby_line->SetOffset(offset);
//
// The emitter places a ruby line from start and metrics, which give the
// same baseline (emitRubyColumnFragments); text-emphasis marks are placed
// from this (accumulateColumnOffsets).
func (l *rubyLine) offset() float64 {
	switch {
	case l.isBaseLevel():
		return 0
	case l.side() == RubyPositionUnder:
		return l.start + l.metrics.Ascent
	default:
		return -l.start - l.metrics.Descent
	}
}

// annotationDepth is blink::RubyBlockPositionCalculator::AnnotationDepth
// (ruby_utils.h:212-222 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the
// maximum number of over and under annotations attached to the current
// level. Only handleRubyLine uses it.
type annotationDepth struct {
	column *LogicalRubyColumn
	// overDepth is the nesting level on the "over" side, zero or positive.
	overDepth int32
	// underDepth is the nesting level on the "under" side, zero or negative.
	underDepth int32
}

// GroupLines groups all LogicalRubyColumns linked from columnList with the
// same level: blink::RubyBlockPositionCalculator::GroupLines
// (ruby_utils.cc:979-983 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A
// calculator is for one line, as Blink's is; grouping again starts it anew.
func (rbpc *RubyBlockPositionCalculator) GroupLines(columnList []*LogicalRubyColumn) *RubyBlockPositionCalculator {
	*rbpc = RubyBlockPositionCalculator{columnOfAnnotation: make(map[rubyAnnotationLine]*LogicalRubyColumn, len(columnList))}
	rbpc.handleRubyLine(rbpc.ensureRubyLine(RubyLevel{}), columnList)
	return rbpc
}

// handleRubyLine is blink::RubyBlockPositionCalculator::HandleRubyLine
// (ruby_utils.cc:985-1058 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): it
// puts the columns of columnList, the ruby columns of the line whose level
// is currentRubyLine's, on the lines of the levels next to it, and returns
// the maximum metrics of their annotations.
//
// A column stays open while the next column starts inside its base, so a
// column in its base, which is created after it, is closed first and gets
// the lower level: the inner annotation is next to the base and the outer
// one beyond it.
//
// When a column ends before the next one starts, Blink closes every open
// column, not only the "parent ruby columns which are not parents of the
// next column" its comment names: should_close_column captures depth_stack
// by copy (`[=]`, :1016-1020), so it asks about column i however many
// columns the loop has popped:
//
//	auto should_close_column = [=]() {
//	  const LogicalRubyColumn* column = depth_stack.back().column;
//	  return i + 1 >= column_list.size() ||
//	         column->EndIndex() <= column_list[i + 1]->start_index;
//	};
//	while (!depth_stack.empty() && should_close_column()) {
//
// So an outer column's level counts the columns of its base up to the first
// one that is followed by a sibling, and a later sibling is grouped as if
// it were outside it: with an under column and then an over one in the base
// of an over column, the outer annotation and the second inner one are both
// on [1]. Ported as written.
//
// A column whose annotation line is absent has no annotation height
// (`if (closing_depth.column->annotation_items)`, :1031-1036): its
// annotationEmHeight is zero.
func (rbpc *RubyBlockPositionCalculator) handleRubyLine(currentRubyLine *rubyLine, columnList []*LogicalRubyColumn) text.FontHeight {
	if len(columnList) == 0 {
		return text.FontHeight{}
	}

	createLevelAndUpdateDepth := func(current RubyLevel, currentDepth annotationDepth) (RubyLevel, annotationDepth) {
		depth := currentDepth
		newLevel := make(RubyLevel, len(current), len(current)+1)
		copy(newLevel, current)
		if depth.column.rubyPosition == RubyPositionUnder {
			depth.underDepth--
			newLevel = append(newLevel, depth.underDepth)
		} else {
			depth.overDepth++
			newLevel = append(newLevel, depth.overDepth)
		}
		return newLevel, depth
	}

	var depthStack []annotationDepth
	currentLevel := currentRubyLine.level
	var maxAnnotationMetrics text.FontHeight
	for i := range columnList {
		// Push depth values with zeros.  Actual depths are fixed on closing
		// this ruby column.
		depthStack = append(depthStack, annotationDepth{column: columnList[i]})

		// Close this ruby column and parent ruby columns which are not
		// parents of the next column. (All of them: see above.)
		shouldCloseColumn := i+1 >= len(columnList) || columnList[i].endIndex() <= columnList[i+1].startIndex
		for len(depthStack) > 0 && shouldCloseColumn {
			annotationLevel, closingDepth := createLevelAndUpdateDepth(currentLevel, depthStack[len(depthStack)-1])
			annotationLine := rbpc.ensureRubyLine(annotationLevel)
			annotationLine.columnList = append(annotationLine.columnList, closingDepth.column)
			closingDepth.column.rubyLine = annotationLine
			rbpc.columnOfAnnotation[closingDepth.column.rubyAnnotationLine] = closingDepth.column
			closingMetrics := rbpc.handleRubyLine(annotationLine, closingDepth.column.rubyColumnList)
			// annotation_line.MaybeRecordBaseIndexes(*closing_depth.column):
			// see rubyLine.baseEmHeight.

			annotationHeight := closingDepth.column.annotationEmHeight.LineHeight()
			if closingDepth.column.rubyPosition == RubyPositionOver {
				closingMetrics.Ascent += annotationHeight
			} else {
				closingMetrics.Descent += annotationHeight
			}
			closingDepth.column.annotationMetrics = closingMetrics
			maxAnnotationMetrics.Unite(closingMetrics)

			depthStack = depthStack[:len(depthStack)-1]
			if len(depthStack) > 0 {
				parentDepth := &depthStack[len(depthStack)-1]
				parentDepth.overDepth = max(parentDepth.overDepth, closingDepth.overDepth)
				parentDepth.underDepth = min(parentDepth.underDepth, closingDepth.underDepth)
			}
		}
	}
	return maxAnnotationMetrics
}

// ensureRubyLine is blink::RubyBlockPositionCalculator::EnsureRubyLine
// (ruby_utils.cc:1060-1072 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the
// ruby line of the level, made if there is none. A linear search, "because
// ruby_lines_ typically has only two items".
func (rbpc *RubyBlockPositionCalculator) ensureRubyLine(level RubyLevel) *rubyLine {
	for _, line := range rbpc.rubyLines {
		if slices.Equal(line.level, level) {
			return line
		}
	}
	line := &rubyLine{level: level}
	rbpc.rubyLines = append(rbpc.rubyLines, line)
	return line
}

// PlaceLines sets where the ruby lines are in the block direction. It must
// be called after GroupLines. It ports the sorted path of
// blink::RubyBlockPositionCalculator::PlaceLines (ruby_utils.cc:1096-1154 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	// Place "under" annotations from the base level to the lowest one.
//	FontHeight em_height = ComputeLogicalLineEmHeight(
//	    base_line_items, (**first_under_iterator).BaseIndexList());
//	if (!em_height.LineHeight()) em_height = line_box_metrics;
//	LayoutUnit offset = em_height.descent;
//	for (auto& ruby_line : base::Reversed(lines_before_base)) {
//	  FontHeight metrics = ruby_line->UpdateMetrics();
//	  offset += metrics.ascent;
//	  ruby_line->MoveInBlockDirection(offset);
//	  ruby_line->SetOffset(offset);
//	  offset += metrics.descent;
//	}
//	annotation_metrics_.descent = offset;
//
//	// Place "over" annotations from the base level to the highest one.
//	FontHeight em_height = ComputeLogicalLineEmHeight(
//	    base_line_items, (**first_over_iterator).BaseIndexList());
//	if (!em_height.LineHeight()) em_height = line_box_metrics;
//	LayoutUnit offset = -em_height.ascent;
//	for (auto& ruby_line : /* the lines after the base */) {
//	  FontHeight metrics = ruby_line->UpdateMetrics();
//	  offset -= metrics.descent;
//	  ruby_line->MoveInBlockDirection(offset);
//	  ruby_line->SetOffset(offset);
//	  offset -= metrics.ascent;
//	}
//	annotation_metrics_.ascent = -offset;
//
// lineBoxMetrics is line_box_metrics, line-relative
// (rubyLineBoxMetrics.lineRelative). The annotation items are not moved
// here (MoveInBlockDirection): the emitter places them from the ruby line
// (emitRubyColumnFragments). Each line keeps where it starts instead of its
// baseline, and `offset` runs as a distance from the base baseline on both
// sides (rubyLine.start, rubyLine.offset).
//
// unannotated holds the base em height of each ruby column of the line that
// has no annotation. Blink has no column for one. louis14 holds its base's
// em height on the line-over side: a stand-in for placing the base's top-
// and bottom-aligned items against the line box
// (TestRubyBaseLine_TopBottomAlignedIsNotCountedTwice).
func (rbpc *RubyBlockPositionCalculator) PlaceLines(unannotated []rubyBaseEmHeight, lineBoxMetrics text.FontHeight) *RubyBlockPositionCalculator {
	rbpc.annotationMetrics = text.FontHeight{}

	// Sort the ruby lines from the lowest to the highest.
	slices.SortFunc(rbpc.rubyLines, (*rubyLine).compare)
	baseIndex := slices.IndexFunc(rbpc.rubyLines, (*rubyLine).isBaseLevel)
	if baseIndex < 0 {
		// Not grouped: nothing to place. Blink checks instead
		// (`DCHECK(!ruby_lines_.empty())`, `CHECK_NE(base_iterator,
		// ruby_lines_.end())`, ruby_utils.cc:1077, :1105 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return rbpc
	}

	// Place "under" annotations from the base level to the lowest one.
	if linesBeforeBase := rbpc.rubyLines[:baseIndex]; len(linesBeforeBase) > 0 {
		var emHeight rubyBaseEmHeight
		if i := slices.IndexFunc(linesBeforeBase, (*rubyLine).isFirstUnderLevel); i >= 0 {
			emHeight = linesBeforeBase[i].baseEmHeight()
		}
		if !emHeight.hasHeight {
			emHeight.Descent = lineBoxMetrics.Descent
		}
		offset := emHeight.Descent
		for i := len(linesBeforeBase) - 1; i >= 0; i-- {
			offset = linesBeforeBase[i].place(offset)
		}
		rbpc.annotationMetrics.Descent = offset
	}

	// Place "over" annotations from the base level to the highest one.
	if linesAfterBase := rbpc.rubyLines[baseIndex+1:]; len(linesAfterBase) > 0 || len(unannotated) > 0 {
		var emHeight rubyBaseEmHeight
		if i := slices.IndexFunc(linesAfterBase, (*rubyLine).isFirstOverLevel); i >= 0 {
			emHeight = linesAfterBase[i].baseEmHeight()
		}
		for _, base := range unannotated {
			emHeight.unite(base)
		}
		if !emHeight.hasHeight {
			emHeight.Ascent = lineBoxMetrics.Ascent
		}
		offset := emHeight.Ascent
		for _, line := range linesAfterBase {
			offset = line.place(offset)
		}
		rbpc.annotationMetrics.Ascent = offset
	}
	return rbpc
}

// place puts the ruby line where PlaceLines' offset has got to, start from
// the base baseline on the line's side, and returns the offset past it.
func (l *rubyLine) place(start float64) float64 {
	l.start = start
	return start + l.updateMetrics().LineHeight()
}

// AnnotationMetrics returns how far the line's annotations reach past the
// base baseline on the line-over side (ascent) and the line-under side
// (descent), or zero on a side with no annotation
// (blink::RubyBlockPositionCalculator::AnnotationMetrics; ruby_utils.cc:
// 1129, :1153 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It must be called
// after PlaceLines.
func (rbpc *RubyBlockPositionCalculator) AnnotationMetrics() (ascent, descent float64) {
	return rbpc.annotationMetrics.Ascent, rbpc.annotationMetrics.Descent
}

// logicalColumn is the column GroupLines grouped for the annotation line
// column.AnnotationLines[annotationIndex], or nil if it was not given one.
func (rbpc *RubyBlockPositionCalculator) logicalColumn(column *InlineItemResultRubyColumn, annotationIndex int) *LogicalRubyColumn {
	return rbpc.columnOfAnnotation[rubyAnnotationLine{column, annotationIndex}]
}

// UpdateColumnLayoutAnnotationMetrics sets layoutAnnotationMetrics on the
// columns of columnList, the ruby columns of the line. It must be called
// after PlaceLines. It ports blink::RubyBlockPositionCalculator::
// UpdateColumnLayoutAnnotationMetrics (ruby_utils.cc:1174-1196 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	LayoutUnit min_offset = LayoutUnit::Max();
//	LayoutUnit max_offset = LayoutUnit::Min();
//	AccumulateColumnOffsets(column, min_offset, max_offset);
//	FontHeight new_metrics;
//	if (min_offset != LayoutUnit::Max()) new_metrics.ascent = -min_offset;
//	if (max_offset != LayoutUnit::Min()) new_metrics.descent = max_offset;
//	column.layout_annotation_metrics = new_metrics;
//
// Only the columns of the line get metrics: those of the rubies in an
// annotation line are read for their outer column and keep zero themselves,
// so a mark on the base of a ruby in ruby text is placed as if it had no
// annotation. Ported as written.
func (rbpc *RubyBlockPositionCalculator) UpdateColumnLayoutAnnotationMetrics(columnList []*LogicalRubyColumn) {
	for _, column := range columnList {
		minOffset, maxOffset := math.Inf(1), math.Inf(-1)
		column.accumulateColumnOffsets(&minOffset, &maxOffset)
		column.layoutAnnotationMetrics = text.FontHeight{}
		if !math.IsInf(minOffset, 1) {
			column.layoutAnnotationMetrics.Ascent = -minOffset
		}
		if !math.IsInf(maxOffset, -1) {
			column.layoutAnnotationMetrics.Descent = maxOffset
		}
	}
}

// accumulateColumnOffsets is blink::RubyBlockPositionCalculator::
// AccumulateColumnOffsets (ruby_utils.cc:1198-1228 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): it lowers minOffset to the
// over edge of the column's annotation where its ruby line is on the over
// side, or raises maxOffset to its under edge where it is on the under
// side, and does the same for the rubies in the annotation. Both are
// offsets from the base baseline, negative toward line-over.
//
//	FontHeight metrics = ComputeLogicalLineEmHeight(*column.annotation_items);
//	if (!level.empty() && level[0] > 0) {
//	  min_offset = std::min(min_offset, -metrics.ascent);
//	} else if (!level.empty() && level[0] < 0) {
//	  max_offset = std::max(max_offset, metrics.descent);
//	}
//
// Blink measures the annotation's items where PlaceLines moved them, which
// is their em height moved by the ruby line's offset (ComputeEmHeight moves
// each by its block offset, :106-107), united into a zero height (:956).
// It is the annotation's own em height, not its ruby line's: a ruby line
// holds annotations of every font size on one baseline.
func (c *LogicalRubyColumn) accumulateColumnOffsets(minOffset, maxOffset *float64) {
	if c.rubyLine != nil && !c.rubyLine.isBaseLevel() && c.column != nil && c.column.AnnotationLines[c.annotationIndex] != nil {
		var metrics text.FontHeight
		placed := c.annotationEmHeight
		placed.Move(c.rubyLine.offset())
		metrics.Unite(placed)
		if c.rubyLine.side() == RubyPositionOver {
			*minOffset = min(*minOffset, -metrics.Ascent)
		} else {
			*maxOffset = max(*maxOffset, metrics.Descent)
		}
	}
	for _, subColumn := range c.rubyColumnList {
		subColumn.accumulateColumnOffsets(minOffset, maxOffset)
	}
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
// A column has one base sub-line and at most one annotation sub-line.
// A ruby column inside it, which collectInlinesRecursive opens for every
// inline ruby, is skipped whole by recursion (`ruby_utils.cc:250-253 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b`): its landmarks are found when
// the sub-line breaker reaches it.
//
// Mirrors Blink's `ParseRubyInInlineItems(items, start)` at
// `core/layout/inline/ruby_utils.cc:228-256 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b`.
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
				spaceOverhang += lb.shapedTextOf(previous.Item, spaceStart, previous.TextEnd).size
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
	textStyle := lb.styleOf(textItem)
	if textStyle.GetTextEmphasisMark(wdm.IsHorizontal()) == "" {
		return false
	}
	emphasisOver := TextEmphasisLineLogicalOver(textStyle, wdm.IsHorizontal(), wdm.WM == WritingModeSidewaysLR)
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
	if lb.styleOf(previous.Item).GetFontSize() > rubyStyle.GetFontSize() {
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
// text about to be added after it, that of item from offset start to end,
// itemInlineSize wide, and
// returns the overhang taken, which the caller takes off the line's
// position. It ports blink::CommitPendingEndOverhang (third_party/blink/
// renderer/core/layout/inline/ruby_utils.cc:504-627 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Under `ruby-overhang: auto` only the first text after the column is
// overhung, by at most half its width; under `spaces` the white space after
// the column is, as far as the pending overhang reaches. The overhang taken
// narrows the column's result (InlineItemResultRubyColumn.
// baseInlineEndMargin). A control item, a tab here, is not overhung under
// `auto` (:541) and is white space under `spaces` (:574-576). As in
// getOverhang, the Han-kerning allowance of `spaces` (:599-609) is not
// ported.
func (lb *LineBreaker) commitPendingEndOverhang(item *InlineItem, start, end int, itemInlineSize float64, line *LineInfo) float64 {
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
	if !spaces && (hasPreviousTextOrControl || item.Type == InlineItemControl) {
		return 0
	}
	if item.Style == nil || columnBaseLineStyle.GetFontSize() < lb.styleOf(item).GetFontSize() {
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
		content := lb.itemsData.TextContent[start:end]
		leadingSpaces := content[:len(content)-len(strings.TrimLeftFunc(content, isSpaceForRubyOverhang))]
		if item.Type == InlineItemControl || len(leadingSpaces) == len(content) {
			endOverhang = min(columnResult.PendingEndOverhang, itemInlineSize)
			columnResult.PendingEndOverhang -= endOverhang
		} else {
			endOverhang = min(columnResult.PendingEndOverhang, lb.shapedTextOf(item, start, start+len(leadingSpaces)).size)
			columnResult.PendingEndOverhang = 0
		}
		column.EndOverhang += endOverhang
	}
	column.baseInlineEndMargin -= endOverhang
	columnResult.InlineSize -= endOverhang
	return endOverhang
}
