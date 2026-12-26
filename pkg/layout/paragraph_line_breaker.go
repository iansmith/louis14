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
	// linesUntilClamp is the number of lines line-clamp leaves, 0 for no clamp
	// (LineClampData::LinesUntilClamp, core/layout/line_clamp_data.h:76 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	linesUntilClamp int
}

// attemptParagraphBalancing returns the inline size to break the lines at in an
// opportunity of availableWidth, or 0 for lines that stay as they are
// (AttemptParagraphBalancing, :145-231). Its caller has made sure that the
// bisection is not disabled. An effective zoom is always 1 here, and so the
// bisection's epsilon 1px.
//
// Not mirrored: Blink balances the lines before a clamp that cuts the paragraph,
// and leaves room for the ellipsis (:158-187). They stay as they are here, since
// a clamp is only a limit of the block size yet (FlexLayoutAlgorithm.Layout).
func (p paragraphLineBreaker) attemptParagraphBalancing(availableWidth layoutunit.LayoutUnit) layoutunit.LayoutUnit {
	maxLines := maxLinesForBalance
	if p.linesUntilClamp > 0 && p.linesUntilClamp <= maxLinesForBalance {
		maxLines = p.linesUntilClamp
	} else if p.isLongerThan(maxLinesForBalance*2, availableWidth) {
		// "Because this is an estimate, allow it to be `max_lines * 2`."
		return layoutunit.LayoutUnit{}
	}
	numLines, widthSum, finished := p.breakLines(availableWidth, maxLines)
	if !finished || numLines <= 1 {
		return layoutunit.LayoutUnit{}
	}

	// "Start the bisect with the minimum value at the average line width, with
	// 20% buffer for potential edge cases."
	averageWidth := widthSum.DivInt(numLines)
	lower := layoutunit.FromFloat64Round(float64(float32(averageWidth.Float64()) * .8))
	return p.bisectAvailableWidth(availableWidth, lower, layoutunit.New(1), numLines)
}

// isLongerThan estimates, without breaking lines, whether the text takes more
// than maxLines lines of availableWidth, if every character is as wide as a
// space (EstimateNumLines, :126-140).
func (p paragraphLineBreaker) isLongerThan(maxLines int, availableWidth layoutunit.LayoutUnit) bool {
	data := p.lb.itemsData
	spaceWidth := data.shaper.fontOf(data.ContainerStyle).shape(" ", 0).Width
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

// breakLines breaks the paragraph into at most maxLines lines of
// availableWidth. It returns how many there are, and the sum of their widths.
// finished is false for a paragraph with more lines, or with one that rules
// out balancing (LineBreakResults::BreakLines, :52-87).
func (p paragraphLineBreaker) breakLines(availableWidth layoutunit.LayoutUnit, maxLines int) (numLines int, widthSum layoutunit.LayoutUnit, finished bool) {
	lb := p.lb.probe()
	var line LineInfo
	for numLines < maxLines {
		lb.setLineOpportunity(availableWidth.Float64(), !lb.isPastNonEmptyItem())
		if !lb.NextLine(&line) {
			return numLines, widthSum, true
		}
		if lb.disableBisectLineBreak {
			return numLines, widthSum, false
		}
		numLines++
		widthSum = widthSum.Add(layoutunit.FromFloat64Round(lb.appliedTextIndent + line.Width))
		if line.IsLastLine {
			return numLines, widthSum, true
		}
	}
	return numLines, widthSum, false
}

// bisectAvailableWidth returns the narrowest width, up to epsilon more, between
// lower and upper that breaks the paragraph into at most numLines lines
// (LineBreakResults::BisectAvailableWidth, :89-115).
func (p paragraphLineBreaker) bisectAvailableWidth(upper, lower, epsilon layoutunit.LayoutUnit, numLines int) layoutunit.LayoutUnit {
	for lower.Add(epsilon).Less(upper) {
		middle := upper.Add(lower).DivInt(2)
		if _, _, finished := p.breakLines(middle, numLines); finished {
			upper = middle
		} else {
			lower = middle
		}
	}
	return upper
}
