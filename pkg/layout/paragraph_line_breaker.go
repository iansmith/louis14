package layout

import (
	"unicode/utf16"

	"louis14/pkg/geometry/layoutunit"
)

// maxLinesForBalance is the most lines a paragraph can have to be balanced
// (kMaxLinesForBalance, core/layout/inline/score_line_break_context.h:17 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
const maxLinesForBalance = 6

// paragraphLineBreaker finds the inline size that balances the lines of a
// paragraph: the narrowest that breaks it into as many lines as the whole
// line opportunity does. Mirrors Blink's ParagraphLineBreaker
// (core/layout/inline/paragraph_line_breaker.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, the same lines at
// feb46ee808abee961e9321277b70b55697d3f8ad; the citations below are of it).
type paragraphLineBreaker struct {
	// lb is the breaker of the paragraph's lines, at their start. It is not
	// moved.
	lb *LineBreaker
	// linesUntilClamp is the number of lines that line-clamp leaves, 0 for no
	// clamp (lineClampData.linesUntilClamp).
	linesUntilClamp int
}

// attemptParagraphBalancing returns the inline size to break the lines at in an
// opportunity of availableWidth, or 0 for lines that stay as they are
// (AttemptParagraphBalancing, :145-231). Its caller has made sure that the
// bisection is not disabled. An effective zoom is always 1 here, and so the
// bisection's epsilon 1px.
//
// Where a clamp cuts the paragraph, the lines before it are balanced, up to where
// the last of them ends. Not ported: the room for the ellipsis (:158-187), which
// only the feature CSSLineClampLineBreakingEllipsis leaves, off in Chrome 159.
func (p paragraphLineBreaker) attemptParagraphBalancing(availableWidth layoutunit.LayoutUnit) layoutunit.LayoutUnit {
	maxLines := maxLinesForBalance
	isClamped := p.linesUntilClamp > 0 && p.linesUntilClamp <= maxLinesForBalance
	if isClamped {
		maxLines = p.linesUntilClamp
	} else if p.isLongerThan(maxLinesForBalance*2, availableWidth) {
		// "Because this is an estimate, allow it to be `max_lines * 2`."
		return layoutunit.LayoutUnit{}
	}
	lines := p.breakLines(availableWidth, maxLines, nil)
	if lines.status == lineBreakNotApplicable || lines.status == lineBreakMaxLinesExceeded && !isClamped ||
		lines.numLines <= 1 {
		return layoutunit.LayoutUnit{}
	}
	var stopAt *InlineItemTextIndex
	if lines.status == lineBreakMaxLinesExceeded {
		stopAt = &lines.end
	}

	// "Start the bisect with the minimum value at the average line width, with
	// 20% buffer for potential edge cases."
	averageWidth := lines.widthSum.DivInt(lines.numLines)
	lower := layoutunit.FromFloat64Round(float64(float32(averageWidth.Float64()) * .8))
	return p.bisectAvailableWidth(availableWidth, lower, layoutunit.New(1), lines.numLines, stopAt)
}

// isLongerThan estimates, without breaking lines, whether the text takes more
// than maxLines lines of availableWidth, if every character is as wide as a
// space of the primary font (EstimateNumLines, :126-140 and :194).
func (p paragraphLineBreaker) isLongerThan(maxLines int, availableWidth layoutunit.LayoutUnit) bool {
	data := p.lb.itemsData
	font := data.shaper.fontOf(data.ContainerStyle)
	primaryFont := p.lb.fonts.NewFontForPath(font.font.FontPathForCharacter(' '))
	spaceWidth := primaryFont.ShapeSpace(font.description).Width
	if spaceWidth <= 0 {
		return false // "Can't estimate without space glyph".
	}
	charsPerLine := int(availableWidth.Float64() / spaceWidth)
	if charsPerLine <= 0 {
		return true // "The width is too narrow, don't balance."
	}
	content := data.TextContent
	if data.strippedControls != nil {
		content = data.strippedControls.text // Blink's has the bidi controls.
	}
	length, maxLength := 0, maxLines*charsPerLine
	for _, r := range content {
		if length += utf16.RuneLen(r); length > maxLength {
			return true
		}
	}
	return false
}

// lineBreakStatus is how the lines of a paragraph were broken
// (LineBreakResults::Status, :46-50).
type lineBreakStatus int

const (
	lineBreakFinished lineBreakStatus = iota
	// lineBreakNotApplicable is a paragraph with a line that rules out balancing.
	lineBreakNotApplicable
	lineBreakMaxLinesExceeded
)

// lineBreakResults is the lines of a paragraph: how many there are, the sum of
// their widths and where the last ends (LineBreakResults, :25-122).
type lineBreakResults struct {
	status   lineBreakStatus
	numLines int
	widthSum layoutunit.LayoutUnit
	end      InlineItemTextIndex
}

// breakLines breaks the paragraph into at most maxLines lines of availableWidth,
// up to stopAt if it is not nil (LineBreakResults::BreakLines, :52-87).
func (p paragraphLineBreaker) breakLines(availableWidth layoutunit.LayoutUnit, maxLines int, stopAt *InlineItemTextIndex) (results lineBreakResults) {
	lb := p.lb.probe()
	var line LineInfo
	for results.numLines < maxLines {
		lb.setLineOpportunity(availableWidth.Float64(), !lb.isPastNonEmptyItem())
		if !lb.NextLine(&line) {
			return results
		}
		if lb.disableBisectLineBreak {
			results.status = lineBreakNotApplicable
			return results
		}
		results.numLines++
		results.widthSum = results.widthSum.Add(layoutunit.FromFloat64Round(lb.appliedTextIndent + line.Width))
		results.end = InlineItemTextIndex{lb.currentItemIndex, lb.currentTextOffset}
		if line.IsLastLine || stopAt != nil && compareItemTextIndex(results.end, *stopAt) >= 0 {
			return results
		}
	}
	results.status = lineBreakMaxLinesExceeded
	return results
}

// bisectAvailableWidth returns the narrowest width, up to epsilon more, between
// lower and upper that breaks the paragraph, up to stopAt if it is not nil, into
// at most numLines lines (LineBreakResults::BisectAvailableWidth, :89-115).
func (p paragraphLineBreaker) bisectAvailableWidth(upper, lower, epsilon layoutunit.LayoutUnit, numLines int, stopAt *InlineItemTextIndex) layoutunit.LayoutUnit {
	for lower.Add(epsilon).Less(upper) {
		middle := upper.Add(lower).DivInt(2)
		if p.breakLines(middle, numLines, stopAt).status == lineBreakFinished {
			upper = middle
		} else {
			lower = middle
		}
	}
	return upper
}
