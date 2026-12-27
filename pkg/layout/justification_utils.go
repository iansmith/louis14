package layout

import (
	"slices"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/text"
)

// Ports core/layout/inline/justification_utils.{h,cc} @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159). The line numbers
// below are that commit's.

// JustificationTarget is blink::JustificationTarget
// (justification_utils.h:17-22): what a line is being justified as. kSvgText is
// not ported.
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

const (
	// textCombineItemMarker is the character combined text is justified as: a
	// Hiragana letter (kTextCombineItemMarker, :20).
	textCombineItemMarker = 'あ'
	// baseShorterRubyMarker is the character a ruby column wider than its base
	// is justified as (kBaseShorterRubyMarker, :21).
	baseShorterRubyMarker = text.ObjectReplacementCharacter
)

// textJustify is the text-justify value of r (GetTextJustify, :29-36).
func (r *InlineItemResult) textJustify() css.TextJustify {
	if r.Item.Style == nil {
		return css.TextJustifyNone
	}
	return r.Item.Style.GetTextJustify()
}

// justificationMarker is the character the atomic inline r is justified as
// (:73-76, :137-140).
func (r *InlineItemResult) justificationMarker() rune {
	if r.Item.LayoutNode != nil && r.Item.LayoutNode.IsTextCombine() {
		return textCombineItemMarker
	}
	return text.ObjectReplacementCharacter
}

// setupItemJustificationOpportunity counts the opportunities of r before
// endOffset (SetupItemJustificationOpportunity, :38-78).
func setupItemJustificationOpportunity(r *InlineItemResult, textContent string, endOffset int, baseDirection Direction, setup *text.ExpansionSetup) {
	if r.TextStart >= endOffset || r.hasOnlyPreWrapTrailingSpaces {
		return
	}
	switch method := r.textJustify(); {
	case r.shapeResult != nil:
		setup.CountText(method, textContent[r.TextStart:min(r.TextEnd, endOffset)], geometry.Direction(baseDirection))
	case r.RubyColumn != nil:
		base := r.RubyColumn.BaseLine
		if r.RubyColumn.InlineSize > base.Width {
			// Don't justify base-shorter rubies.
			setup.CountCharacter(method, baseShorterRubyMarker)
			return
		}
		setupJustificationOpportunity(base.Results, textContent, endOffset, base.BaseDirection, setup)
	case r.Item.Type == InlineItemAtomicInline:
		setup.CountCharacter(method, r.justificationMarker())
	}
}

// setupJustificationOpportunity counts the opportunities of results, a line in
// logical order, from its line-left end (SetupJustificationOpportunity,
// :81-112). The hyphen's count too, though justifyResults gives it none.
func setupJustificationOpportunity(results []InlineItemResult, textContent string, endOffset int, baseDirection Direction, setup *text.ExpansionSetup) {
	if len(results) == 0 {
		return
	}
	last := &results[len(results)-1]
	countHyphen := func() {
		if last.hyphen.text != "" {
			setup.CountText(last.textJustify(), last.hyphen.text, geometry.Direction(baseDirection))
		}
	}
	if baseDirection == DirectionRTL {
		countHyphen()
		for i := len(results) - 1; i >= 0; i-- {
			setupItemJustificationOpportunity(&results[i], textContent, endOffset, baseDirection, setup)
		}
		return
	}
	for i := range results {
		setupItemJustificationOpportunity(&results[i], textContent, endOffset, baseDirection, setup)
	}
	countHyphen()
}

// justifyResults widens results by the expansions spacing was set up with, and
// returns the space on the right of the last glyph: zero if the last result is
// an atomic inline (JustifyResults, :114-179). A text gets a shape result of
// its own: the one it had can be shared with the paragraph or another line.
func justifyResults(spacing *text.ShapeResultSpacing, results []InlineItemResult) (lastGlyphSpacing float64) {
	for i := range results {
		r := &results[i]
		if r.hasOnlyPreWrapTrailingSpaces {
			break
		}
		method := r.textJustify()
		switch {
		case r.shapeResult != nil:
			countLineWork(r.TextEnd - r.TextStart)
			result := r.shapeResult.CreateShapeResult()
			lastGlyphSpacing = result.ApplyExpansion(method, spacing, 0)
			size := result.SnappedWidth().Float64()
			if r.textFitScale != nil && r.hasFixedSpacing() {
				// LineFitter shaped the text again and left its size as it is.
				size = result.Width
			}
			r.InlineSize = size + r.hyphen.inlineSize
			r.shapeResult = result.View()
		case r.Item.Type == InlineItemAtomicInline:
			lastGlyphSpacing = 0
			before, after := spacing.ComputeCharacterExpansion(method, r.justificationMarker())
			r.InlineSize += before + after
			r.spacingBefore = layoutunit.FromFloat64Trunc(before).Float64()
		case r.RubyColumn != nil:
			column := r.RubyColumn
			base := column.BaseLine
			if column.InlineSize == base.Width {
				lastGlyphSpacing = justifyResults(spacing, base.Results)
				base.Width = base.computeWidth()
				column.InlineSize = max(column.InlineSize, base.Width)
				r.InlineSize = column.resultInlineSize()
				column.lastBaseGlyphSpacing = layoutunit.FromFloat64Trunc(lastGlyphSpacing).Float64()
				continue
			}
			lastGlyphSpacing = 0
			// A base-shorter ruby after a character of a cursive script can
			// have space before it, which moves the ruby and does not widen its
			// annotation. The space after it goes to the next item.
			before, _ := spacing.ComputeCharacterExpansion(method, baseShorterRubyMarker)
			r.spacingBefore = layoutunit.FromFloat64Trunc(before).Float64()
			r.growRubyColumn(r.spacingBefore)
		}
	}
	return lastGlyphSpacing
}

// growRubyBase makes the base line of the ruby column of r wider by size, and the
// column with it.
func (r *InlineItemResult) growRubyBase(size float64) {
	r.RubyColumn.BaseLine.Width += size
	r.growRubyColumn(size)
}

// growRubyColumn makes the ruby column of r wider by size: the column and its
// result, which is less wide by the overhang (resultInlineSize).
func (r *InlineItemResult) growRubyColumn(size float64) {
	r.RubyColumn.InlineSize += size
	r.InlineSize += size
}

// resultsWidth is how far results move the position on their line.
func resultsWidth(results []InlineItemResult) (width float64) {
	for i := range results {
		width += results[i].scaledAdvance()
	}
	return width
}

// computeWidth is the inline size of the results of line, which is not where
// they end if a ruby annotation overhangs the text beside it: the overhang moved
// only the position (LineInfo::ComputeWidth, core/layout/inline/line_info.cc:
// 418-425 @ a9f50e52 and @ feb46ee8; LineBreaker::AddRubyColumnResult,
// line_breaker.cc:3612-3636 @ a9f50e52).
func (line *LineInfo) computeWidth() (width float64) {
	for i := range line.Results {
		width += line.Results[i].computedInlineSize()
	}
	return width
}

// computedInlineSize is what r adds to computeWidth: the size of a ruby column
// with its overhang, else scaledAdvance (Blink's InlineItemResult::inline_size).
func (r *InlineItemResult) computedInlineSize() float64 {
	if r.RubyColumn != nil {
		return r.RubyColumn.InlineSize
	}
	return r.scaledAdvance()
}

// applyJustificationInternal spreads space over the opportunities of line and,
// for a ruby line, the inset on each side of it, which it returns; ok is false
// where nothing can be justified. With apply false it only computes the inset
// (ApplyJustificationInternal, :238-311). The results of line are in logical
// order: justification comes before the bidi reorder.
//
//   - A ruby line without an opportunity is centred; another is not justified.
//   - A ruby line is inset by half the expansion of one opportunity, a ruby
//     text line by no more than a full-width ruby character, on each side.
func applyJustificationInternal(space float64, target JustificationTarget, line *LineInfo, textContent string, apply bool) (inset float64, ok bool) {
	// Empty lines should align to start.
	if !line.HasContent || len(line.Results) == 0 || space <= 0 {
		return 0, false
	}
	// Justify the end of visible text, ignoring preserved trailing spaces.
	endOffset := line.endOffsetForJustify
	if endOffset <= line.textStart() {
		return 0, false
	}
	lineText := textContent[:endOffset]
	spacing := text.NewShapeResultSpacing(lineText, false)
	divide := func(expansion float64) {
		setup := text.NewExpansionSetup(expansion, spacing)
		setupJustificationOpportunity(line.Results, lineText, endOffset, line.BaseDirection, setup)
		setup.Finish()
	}
	divide(space)
	isRuby := target == JustificationTargetRubyText || target == JustificationTargetRubyBase
	if !spacing.HasExpansion() {
		return half(space), isRuby
	}

	if isRuby {
		inset = layoutunit.FromFloat64Trunc(space / float64(spacing.ExpansionOpportunityCount()+1)).Float64()
		if target == JustificationTargetRubyText && line.LineStyle != nil {
			inset = min(layoutunit.FromFloat64Trunc(2*line.LineStyle.GetFontSize()).Float64(), inset)
		}
	}
	if apply {
		if isRuby {
			divide(space - inset)
		}
		size := resultsWidth(line.Results)
		justifyResults(spacing, line.Results)
		line.Width += resultsWidth(line.Results) - size
	}
	return half(inset), true
}

// half is size divided by two as LayoutUnit /= 2 does it, through its float
// constructor, which truncates (platform/geometry/layout_unit.h:125-128,
// :795-798).
func half(size float64) float64 {
	return layoutunit.FromFloat64Trunc(size / 2).Float64()
}

// ApplyJustification widens the results of line, which is space narrower than
// it is to be, and its width. It returns the inset on each side of a ruby line;
// ok is false if the line was not justified, so the caller aligns it another
// way (ApplyJustification, :315-320).
func ApplyJustification(space float64, target JustificationTarget, line *LineInfo, textContent string) (inset float64, ok bool) {
	return applyJustificationInternal(space, target, line, textContent, true)
}

// ComputeRubyBaseInset is the space ruby-align leaves on each side of a ruby
// base line that is space narrower than its column; ok is false for an empty
// base (ComputeRubyBaseInset, :322-327).
func ComputeRubyBaseInset(space float64, baseLine *LineInfo, textContent string) (inset float64, ok bool) {
	return applyJustificationInternal(space, JustificationTargetRubyBase, baseLine, textContent, false)
}

// applyLeftAndRightExpansion widens the first and the last expandable item of
// line, a ruby base or annotation line from left to right, by left and right
// (ApplyLeftAndRightExpansion, :329-345).
func applyLeftAndRightExpansion(left, right float64, line *LineInfo) {
	for _, side := range []struct {
		expansion float64
		trailing  bool
	}{{left, false}, {right, true}} {
		if side.expansion != 0 && !line.applyEdgeExpansion(side.expansion, side.trailing) && !line.expandEmptyBoxLine(side.expansion, side.trailing) {
			line.addPlaceholder(line.edgeResult(0, side.trailing), side.expansion, side.trailing)
		}
	}
}

// edgeResult is the index of the n-th result of line from its left, or from its
// right if trailing.
func (line *LineInfo) edgeResult(n int, trailing bool) int {
	if trailing {
		return len(line.Results) - 1 - n
	}
	return n
}

// applyEdgeExpansion widens the first expandable item of line, or the last if
// trailing, and reports whether there is one: a text with glyphs or an atomic
// inline (ExpandableItemsFinder and ApplyLeftAndRightExpansion for one item,
// :181-236). The items of the base of a ruby column are items of the line, which
// widen the column.
func (line *LineInfo) applyEdgeExpansion(expansion float64, trailing bool) bool {
	for n := range line.Results {
		r := &line.Results[line.edgeResult(n, trailing)]
		switch {
		case r.RubyColumn != nil:
			if !r.RubyColumn.BaseLine.applyEdgeExpansion(expansion, trailing) {
				continue
			}
			r.growRubyBase(expansion)
			return true
		case r.shapeResult != nil && r.shapeResult.NumGlyphs() > 0:
			result := r.shapeResult.CreateShapeResult()
			if trailing {
				result.ApplyTrailingExpansion(expansion)
			} else {
				result.ApplyLeadingExpansion(expansion)
			}
			r.shapeResult = result.View()
		case r.LayoutResult != nil:
			if !trailing {
				r.spacingBefore += expansion
			}
		default:
			continue
		}
		r.InlineSize += expansion
		return true
	}
	return false
}

// expandEmptyBoxLine puts expansion at the left of the first inline box of line
// with nothing in it, or at the right of the last one if trailing. The boxes in
// the base of a ruby column are boxes of the line, which widen the column. It
// reports whether there is such a box.
//
// Blink widens a kRubyLinePlaceholder item when nothing else can be
// (ExpandableItemsFinder, :193-198, :214-216); LineBreaker.CreateSubLineInfo
// makes no results of those. Which one it takes is as measured in Chrome 159.
func (line *LineInfo) expandEmptyBoxLine(expansion float64, trailing bool) bool {
	for n := range line.Results {
		i := line.edgeResult(n, trailing)
		r := &line.Results[i]
		if r.RubyColumn != nil {
			if r.RubyColumn.BaseLine.expandEmptyBoxLine(expansion, trailing) {
				r.growRubyBase(expansion)
				return true
			}
			continue
		}
		if r.Item.Type == InlineItemOpenTag && i+1 < len(line.Results) && line.Results[i+1].Item.Type == InlineItemCloseTag {
			if trailing {
				i++
			}
			line.addPlaceholder(i, expansion, trailing)
			return true
		}
	}
	return false
}

// addPlaceholder adds a ruby line placeholder of the given size at the left of
// the i-th result of line, or at its right if trailing.
func (line *LineInfo) addPlaceholder(i int, size float64, trailing bool) {
	if trailing {
		i++
	}
	line.Results = slices.Insert(line.Results, i, InlineItemResult{
		Item:       &InlineItem{Type: InlineItemRubyLinePlaceholder},
		InlineSize: size,
	})
}
