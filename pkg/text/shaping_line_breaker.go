package text

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"louis14/pkg/geometry/layoutunit"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/shaping/ @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159) unless another commit
// is named; a line number without a file is one of shaping_line_breaker.cc.
//
// Offsets are UTF-8 bytes here and UTF-16 units in Blink. Where Blink steps
// by one unit (offset - 1, offset + 1), this file steps by one character, so
// no offset is inside one.

// ShapeOptions is what the shaper is told about the edges of a range: that it
// starts a line, and whether to halve its first or last character, whatever they
// are, which have to be full-width punctuation then (ShapeOptions, shape_options.h:15-19 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ShapeOptions struct {
	IsLineStart     bool
	HanKerningStart bool
	HanKerningEnd   bool
}

// ShapingLineBreakerResult is the details of the result of ShapeLine
// (ShapingLineBreaker::Result, shaping_line_breaker.h:47-67).
type ShapingLineBreakerResult struct {
	// BreakOffset is the resulting break offset.
	BreakOffset int
	// HasTrailingSpaces says that the line has trailing spaces only.
	HasTrailingSpaces bool
	// IsOverflow says that no break opportunity fits. When it is false, the
	// line is at most as wide as the available space, but for:
	//
	//   - a line of trailing spaces (:454-466);
	//   - one whose start was shaped again: it can be shaped whole without a
	//     check (:511-526), or checked against the space less what its start
	//     grew by (:322-326 with :552-556);
	//   - one shaped whole to halve both its start and its end: the space has
	//     what halving the start gave, and the line has it too (:322-326 with
	//     :365-368), in Chrome 159 too;
	//   - one with an auto-spacing at the end of the breaker's result, which
	//     stays in the line and is not counted (:337-343 with :378-391);
	//   - a right-to-left one that ends at an auto-spacing: it can be one
	//     character too wide, in Chrome 159 too (fitsWithoutAutoSpacingRTL).
	//
	// Any line can also be wider by less than one LayoutUnit: the breaker
	// compares the difference of two positions, each rounded up.
	IsOverflow bool
	// IsHyphenated says that the break is hyphenated, by the dictionary or by
	// a soft hyphen. The line has no glyph for the hyphen, and adding one may
	// overflow the available space.
	IsHyphenated bool
}

// ShapingLineBreaker shapes a line of text by finding the ideal break position
// as given by the available space and the shape result of the whole text. From
// there it scans back to a valid break opportunity. Unless that is at a
// safe-to-break boundary, the start or the end of the line is shaped again for
// what the break changes (ShapingLineBreaker, shaping_line_breaker.h:26-170).
type ShapingLineBreaker struct {
	result        *ShapeResult
	breakIterator *LazyLineBreakIterator
	hyphenation   *Hyphenation
	// font and description are Blink's font_, for the width of the
	// auto-spacing in result. The text-spacing-trim of font is Blink's
	// text_spacing_trim_ (shaping_line_breaker.h:81), which the line breaker
	// sets from the same style as font_ (core/layout/inline/
	// line_breaker.cc:1666-1669 and :1687).
	font        *Font
	description FontDescription
	// spacingWidth is what textAutoSpaceInlineSize returns, once
	// hasSpacingWidth is set.
	spacingWidth    float64
	hasSpacingWidth bool
	// shape is Blink's virtual Shape (shaping_line_breaker.h:92-94): the
	// shape result of start to end of the text, shaped by itself.
	shape func(start, end int, options ShapeOptions) *ShapeResult

	lineStart               int
	dontReshapeEndIfAtSpace bool
	noResultIfOverflow      bool
	isAfterForcedBreak      bool
}

// NewShapingLineBreaker returns a breaker of result, the shape result of a
// range of breakIterator's text. hyphenation may be nil. font and description
// are what the text is set in
// (ShapingLineBreaker::ShapingLineBreaker, shaping_line_breaker.h:41-44).
func NewShapingLineBreaker(result *ShapeResult, breakIterator *LazyLineBreakIterator, hyphenation *Hyphenation, font *Font, description FontDescription, shape func(start, end int, options ShapeOptions) *ShapeResult) *ShapingLineBreaker {
	return &ShapingLineBreaker{result: result, breakIterator: breakIterator, hyphenation: hyphenation, font: font, description: description, shape: shape}
}

// textAutoSpaceInlineSize is the width of an auto-spacing in result. It is
// kept, as Font.TextAutoSpaceInlineSize shapes a character each time.
func (b *ShapingLineBreaker) textAutoSpaceInlineSize() float64 {
	if !b.hasSpacingWidth {
		b.spacingWidth, b.hasSpacingWidth = b.font.TextAutoSpaceInlineSize(b.description), true
	}
	return b.spacingWidth
}

// SetLineStart sets the start of the current line (shaping_line_breaker.h:70).
func (b *ShapingLineBreaker) SetLineStart(offset int) { b.lineStart = offset }

// SetDontReshapeEndIfAtSpace disables shaping the line end again when it is at
// a breakable space, even if it is not safe to break there
// (shaping_line_breaker.h:74).
func (b *ShapingLineBreaker) SetDontReshapeEndIfAtSpace() { b.dontReshapeEndIfAtSpace = true }

// NoResultIfOverflow says whether SetNoResultIfOverflow was called
// (shaping_line_breaker.h:78).
func (b *ShapingLineBreaker) NoResultIfOverflow() bool { return b.noResultIfOverflow }

// SetNoResultIfOverflow lets ShapeLine give no line when the line overflows,
// for callers that do not need one then (shaping_line_breaker.h:79). An
// overflow that only shaping the line end again shows still gives a line
// (:587), so callers check IsOverflow, not the line.
func (b *ShapingLineBreaker) SetNoResultIfOverflow() { b.noResultIfOverflow = true }

// SetIsAfterForcedBreak says whether the current line follows a forced break
// (shaping_line_breaker.h:80).
func (b *ShapingLineBreaker) SetIsAfterForcedBreak(value bool) { b.isAfterForcedBreak = value }

// breakOpportunity is a break opportunity offset and its properties
// (ShapingLineBreaker::BreakOpportunity, shaping_line_breaker.h:111-126).
type breakOpportunity struct {
	offset int
	// nonHangableRunEnd is the start of the spaces before offset, when
	// hasNonHangableRunEnd.
	nonHangableRunEnd    int
	hasNonHangableRunEnd bool
	isHyphenated         bool
}

// flipRtl turns a logical advance into a visual one, or back: the breaker
// computes with visual positions (FlipRtl, :33-36).
func flipRtl(rtl bool, value layoutunit.LayoutUnit) layoutunit.LayoutUnit {
	if rtl {
		return layoutunit.Zero.Sub(value)
	}
	return value
}

// IsBreakableSpaceOrOtherSeparator reports whether c, ending a run of text, is
// left out of the text that has to fit the line: a space, tab or LF, which the
// line then drops where white space collapses, or U+3000, which hangs. It is
// the IsBreakableSpace of shaping_line_breaker.cc (:38-41), wider than the
// iterator's, and but for LF the IsBreakableSpaceOrOtherSeparator of core/
// layout/inline/line_breaker.cc (:190-192 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsBreakableSpaceOrOtherSeparator(c rune) bool {
	return IsBreakableSpace(c) || IsOtherSpaceSeparator(c)
}

// characterAt is the character of text at offset, and 0 outside of the text,
// as Blink's String::operator[].
func characterAt(text string, offset int) rune {
	if offset < 0 || offset >= len(text) {
		return 0
	}
	c, _ := utf8.DecodeRuneInString(text[offset:])
	return c
}

// characterBefore is the character of text before offset and where it
// starts: Blink's text[offset - 1]. It is 0 where there is none.
func characterBefore(text string, offset int) (c rune, start int) {
	if offset <= 0 || offset > len(text) {
		return 0, 0
	}
	c, size := utf8.DecodeLastRuneInString(text[:offset])
	return c, offset - size
}

// utf16Length is the length of text in UTF-16 units, which the limits of a
// Hyphenation count.
func utf16Length(text string) int {
	length := 0
	for _, c := range text {
		length += utf16.RuneLen(c)
	}
	return length
}

// isAllSpaces is IsAllSpaces (:43-46).
func isAllSpaces(text string, start, end int) bool {
	for _, c := range text[start:end] {
		if !IsBreakableSpaceOrOtherSeparator(c) {
			return false
		}
	}
	return true
}

// shouldHyphenate is ShouldHyphenate (:48-61).
func shouldHyphenate(text string, wordStart, wordEnd, lineStart int) bool {
	// If this is the first word in this line, allow to hyphenate. Otherwise
	// the word will overflow.
	if wordStart <= lineStart {
		return true
	}
	// Do not hyphenate the last word in a paragraph, except when it's a
	// single word paragraph.
	if isAllSpaces(text, wordEnd, len(text)) {
		return isAllSpaces(text, 0, wordStart)
	}
	return true
}

// checkBreakOffset is CheckBreakOffset (:63-72), whose CHECKs stop Blink too.
func checkBreakOffset(offset, start, end int) {
	// It is critical to move the offset forward, or LineBreaker may keep
	// adding InlineItemResult until all the memory is consumed. The offset
	// must be within the given range, or LineBreaker will fail to sync item
	// with offset.
	if offset <= start || offset > end {
		panic(fmt.Sprintf("ShapingLineBreaker: break offset %d is not after %d and at most %d", offset, start, end))
	}
}

// findNonHangableEnd returns the start of the spaces that the one at
// candidate is in (FindNonHangableEnd, :74-85).
func findNonHangableEnd(text string, candidate int) int {
	return len(strings.TrimRightFunc(text[:candidate], IsBreakableSpaceOrOtherSeparator))
}

// text is ShapingLineBreaker::GetText (:89-91).
func (b *ShapingLineBreaker) text() string { return b.breakIterator.text }

// isStartOfWrappedLine says whether offset is the start of a line that is not
// the first one (ShapingLineBreaker::IsStartOfWrappedLine,
// shaping_line_breaker.h:105-107).
func (b *ShapingLineBreaker) isStartOfWrappedLine(offset int) bool {
	return offset != 0 && offset == b.lineStart && !b.isAfterForcedBreak
}

// edgeOffset is where the start of a line that is shaped again ends
// (ShapingLineBreaker::EdgeOffset, shaping_line_breaker.h:97-100).
type edgeOffset struct {
	offset int
	// hanKerning says that the line starts with an opening character that may
	// be halved.
	hanKerning bool
}

// lineStartOptions are the options that shape a line, or its start, up to
// firstSafe or before.
func (firstSafe edgeOffset) lineStartOptions() ShapeOptions {
	return ShapeOptions{IsLineStart: true, HanKerningStart: firstSafe.hanKerning}
}

// firstSafeOffset is ShapingLineBreaker::FirstSafeOffset (:93-111).
func (b *ShapingLineBreaker) firstSafeOffset(start int) edgeOffset {
	if !b.isStartOfWrappedLine(start) {
		// When it's not at the start of a wrapped line, disable reshaping.
		return edgeOffset{offset: start}
	}
	if b.font.TextSpacingTrim().ShouldTrimStartOfWrappedLine() && MaybeHanKerningOpen(characterAt(b.text(), start)) {
		// Shape the character again to halve it. That may not happen, if the
		// font has no features for it or the glyph is not full-width.
		next := b.breakIterator.endOfCharacterAt(start)
		if next < b.result.EndIndex() {
			next = b.result.CachedNextSafeToBreakOffset(next)
		}
		return edgeOffset{offset: next, hanKerning: true}
	}
	return edgeOffset{offset: b.result.CachedNextSafeToBreakOffset(start)}
}

// hyphenateWord returns where the word of wordStart to wordEnd is hyphenated
// before offset, or after it, as an offset in the word; 0 for nowhere
// (ShapingLineBreaker::Hyphenate, :113-143).
func (b *ShapingLineBreaker) hyphenateWord(offset, wordStart, wordEnd int, backwards bool) int {
	text := b.text()
	// The limits count UTF-16 units; the locations are byte offsets.
	word := text[wordStart:wordEnd]
	if utf16Length(word) < b.hyphenation.MinWordLength() {
		return 0
	}
	wordOffset := offset - wordStart
	if backwards {
		if utf16Length(text[wordStart:offset]) < b.hyphenation.MinPrefixLength() {
			return 0
		}
		return b.hyphenation.LastHyphenLocation(word, wordOffset+1)
	}
	if utf16Length(text[offset:wordEnd]) < b.hyphenation.MinSuffixLength() {
		return 0
	}
	return b.hyphenation.FirstHyphenLocation(word, max(wordOffset-1, 0))
}

// hyphenate is the break opportunity before offset, or after it, with a
// hyphenation dictionary (ShapingLineBreaker::Hyphenate, :145-175).
func (b *ShapingLineBreaker) hyphenate(offset, start int, backwards bool) breakOpportunity {
	text := b.text()
	wordEnd := b.breakIterator.NextBreakOpportunity(offset)
	if wordEnd != offset {
		if c, space := characterBefore(text, wordEnd); IsBreakableSpaceOrOtherSeparator(c) {
			wordEnd = max(offset, findNonHangableEnd(text, space))
		}
	}
	if wordEnd == offset {
		return breakOpportunity{offset: wordEnd}
	}
	previousBreakOpportunity := b.breakIterator.PreviousBreakOpportunity(offset, start)
	wordStart := previousBreakOpportunity
	// Skip the leading spaces of this word because the break iterator breaks
	// before spaces.
	for wordStart < len(text) && IsBreakableSpace(characterAt(text, wordStart)) {
		wordStart = b.breakIterator.endOfCharacterAt(wordStart)
	}
	if offset >= wordStart && shouldHyphenate(text, previousBreakOpportunity, wordEnd, start) {
		if prefixLength := b.hyphenateWord(offset, wordStart, wordEnd, backwards); prefixLength != 0 {
			return breakOpportunity{offset: wordStart + prefixLength, isHyphenated: true}
		}
	}
	if backwards {
		return breakOpportunity{offset: previousBreakOpportunity}
	}
	return breakOpportunity{offset: wordEnd}
}

// atBreakOffset is the break opportunity at breakOffset without a dictionary
// (:186-192 and :206-211).
func (b *ShapingLineBreaker) atBreakOffset(breakOffset int) breakOpportunity {
	// If the break opportunity is preceded by trailing spaces, find the end
	// of non-hangable character (i.e., start of the space run), which may be
	// useful to avoid reshaping.
	text := b.text()
	if c, space := characterBefore(text, breakOffset); IsBreakableSpaceOrOtherSeparator(c) {
		return breakOpportunity{offset: breakOffset, nonHangableRunEnd: findNonHangableEnd(text, space), hasNonHangableRunEnd: true}
	}
	return breakOpportunity{offset: breakOffset}
}

// previousBreakOpportunity is the break opportunity at or before offset, and
// start when there is none after it
// (ShapingLineBreaker::PreviousBreakOpportunity, :177-193).
func (b *ShapingLineBreaker) previousBreakOpportunity(offset, start int) breakOpportunity {
	if b.hyphenation != nil {
		return b.hyphenate(offset, start, true)
	}
	return b.atBreakOffset(b.breakIterator.PreviousBreakOpportunity(offset, start))
}

// nextBreakOpportunity is the break opportunity at or after offset
// (ShapingLineBreaker::NextBreakOpportunity, :195-212). With a dictionary, or
// under LineBreakBreakCharacter (see NextBreakOpportunityUpTo), length does
// not bound the search, so the opportunity can be after it.
func (b *ShapingLineBreaker) nextBreakOpportunity(offset, start, length int) breakOpportunity {
	if b.hyphenation != nil {
		return b.hyphenate(offset, start, false)
	}
	return b.atBreakOffset(b.breakIterator.NextBreakOpportunityUpTo(offset, length))
}

// setBreakOffset is ShapingLineBreaker::SetBreakOffset (:214-228). Blink's
// form of an offset alone is that of an opportunity that is not hyphenated.
func setBreakOffset(opportunity breakOpportunity, text string, result *ShapingLineBreakerResult) {
	result.BreakOffset = opportunity.offset
	c, _ := characterBefore(text, opportunity.offset)
	result.IsHyphenated = opportunity.isHyphenated || c == SoftHyphen
}

// ShapeLine shapes a line of text from start by finding a valid and
// appropriate break opportunity based on the shaping results for the entire
// paragraph. It shapes the start and the end of the line again as needed, and
// gives no line only with SetNoResultIfOverflow
// (ShapingLineBreaker::ShapeLine, :230-631).
//
// Definitions:
//
//   - Candidate break opportunity: ideal point to break, disregarding line
//     breaking rules. May be in the middle of a word or inside a ligature.
//   - Valid break opportunity: a point where a break is allowed according to
//     the relevant breaking rules.
//   - Safe-to-break: a point where a break may occur without affecting the
//     rendering or metrics of the text. Breaking at a safe-to-break point does
//     not require reshaping.
//
// For example, take the string "Line breaking example", an available space of
// 100px and a mono-space font where each glyph is 10px wide. The candidate (or
// ideal) break opportunity would be at an offset of 10, as the break would
// happen at exactly 100px in that case. The previous valid break opportunity
// though is at an offset of 5. If we further assume that the font kerns with
// space, then even though it's a valid break opportunity, reshaping is
// required, as the combined width of the two segments "Line " and "breaking"
// may be different from "Line breaking".
func (b *ShapingLineBreaker) ShapeLine(start int, availableSpace layoutunit.LayoutUnit, resultOut *ShapingLineBreakerResult) *ShapeResultView {
	rtl := b.result.isRTL()
	rangeStart := b.result.StartIndex()
	rangeEnd := b.result.EndIndex()
	resultOut.IsOverflow = false
	resultOut.IsHyphenated = false
	resultOut.HasTrailingSpaces = false
	text := b.text()
	atRangeEnd := breakOpportunity{offset: rangeEnd}

	// Early return if it's obvious that breaking isn't necessary, before
	// EnsurePositionData (:284-300).
	if start == rangeStart && b.result.SnappedWidth().LessEqual(availableSpace) &&
		// Disable if the line start may be trimmed. See firstSafeOffset.
		!(b.isStartOfWrappedLine(start) && b.font.TextSpacingTrim().ShouldTrimStartOfWrappedLine()) &&
		// Disable if the line start needs reshape.
		b.result.IsStartSafeToBreak() {
		setBreakOffset(atRangeEnd, text, resultOut)
		return b.result.View()
	}

	// Line breaking performance relies on high-performance x-position to
	// character offset lookup. Ensure that the desired cache has been
	// computed (:304); ApplySpacing drops it.
	b.result.EnsurePositionData()

	// The start position in the original shape results.
	startPosition := b.result.CachedPositionForOffset(start - rangeStart)

	// If the start offset is not at a safe-to-break boundary, the content
	// between the start and the next safe-to-break boundary needs to be
	// reshaped (:310-327).
	var lineStartResult *ShapeResult
	firstSafe := b.firstSafeOffset(start)
	if firstSafe.offset != start {
		firstSafePosition := b.result.CachedPositionForOffset(firstSafe.offset - rangeStart)
		lineStartResult = b.shape(start, firstSafe.offset, firstSafe.lineStartOptions())
		// Adjust the available space to take the reshaping into account.
		oldWidth := flipRtl(rtl, firstSafePosition.Sub(startPosition))
		if diff := oldWidth.Sub(lineStartResult.SnappedWidth()); !diff.IsZero() {
			availableSpace = layoutunit.Max(availableSpace.Add(diff), layoutunit.Zero)
		}
	}

	// Find a candidate break opportunity by identifying the last offset
	// before exceeding the available space and the determine the closest
	// valid break preceding the candidate (:332-336).
	endPosition := startPosition.Add(flipRtl(rtl, availableSpace))
	candidateBreak := b.result.CachedOffsetForPosition(endPosition) + rangeStart
	// If there is an auto-spacing after candidateBreak's character, check
	// whether that fits without it (:337-343). Blink looks at the candidate
	// itself, which left to right is the last unit of a cluster; here it is
	// the first byte. AdjustOffsetForAutoSpacing has what differs right to left.
	if candidateBreak < rangeEnd && b.result.HasAutoSpacingBefore(b.result.clusterEnd(candidateBreak)) {
		candidateBreak = b.result.AdjustOffsetForAutoSpacing(text, b.textAutoSpaceInlineSize(), candidateBreak, endPosition)
	}

	// candidateBreak should be >= start, but rounding errors can chime in
	// when comparing floats. See ShapeLineZeroAvailableWidth. Blink does this
	// only after the block below (:393-395), which would then shape text
	// before the line.
	candidateBreak = max(candidateBreak, start)

	// Extend candidateBreak if the next character can fit by halving it at
	// the line end (:345-376).
	var lastSafe int
	var lineEndResult *ShapeResult
	if candidateBreak < rangeEnd && MaybeHanKerningClose(characterAt(text, candidateBreak)) && b.font.TextSpacingTrim().ShouldTrimEnd() {
		if adjusted := b.breakIterator.endOfCharacterAt(candidateBreak); b.breakIterator.IsBreakable(adjusted) {
			lastSafe = b.result.CachedPreviousSafeToBreakOffset(candidateBreak)
			var options ShapeOptions
			if lastSafe < firstSafe.offset {
				// The line is shaped whole.
				lastSafe = start
				if firstSafe.offset != start {
					options = firstSafe.lineStartOptions()
				}
			}
			options.HanKerningEnd = true
			lineEndResult = b.shape(lastSafe, adjusted, options)
			widthToLastSafe := flipRtl(rtl, b.result.CachedPositionForOffset(lastSafe-rangeStart).Sub(startPosition))
			// The space has what the start of the line shrank by, also when
			// lineEndResult has that start: see IsOverflow.
			if widthToLastSafe.Float64()+lineEndResult.Width <= availableSpace.Float64() {
				candidateBreak = adjusted
			} else {
				lineEndResult = nil
			}
		}
	}

	if candidateBreak >= rangeEnd {
		// The result does not have glyphs to fill the available space, and
		// thus unable to compute. Return the result up to rangeEnd (:378-391).
		setBreakOffset(atRangeEnd, text, resultOut)
		if lineEndResult != nil {
			return b.concatShapeResults(firstSafe.offset, lastSafe, lineStartResult, lineEndResult)
		}
		return b.shapeToEnd(start, lineStartResult, firstSafe.offset, rangeStart, rangeEnd)
	}

	// Blink's start + 1: no break is before it.
	afterStart := b.breakIterator.endOfCharacterAt(start)

	// If we are in the middle of a trailing space sequence, which are defined
	// by the UAX#14 spec as Break After (A) class, we should look for breaking
	// opportunities after the end of the sequence (:397-467).
	// https://www.unicode.org/reports/tr14/#BA
	var opportunity breakOpportunity
	isBreakAfterAnySpace := b.breakIterator.BreakSpace() == BreakAfterEverySpace
	usePreviousBreakOpportunity := !IsBreakableSpaceOrOtherSeparator(characterAt(text, candidateBreak)) || isBreakAfterAnySpace
	if usePreviousBreakOpportunity {
		opportunity = b.previousBreakOpportunity(candidateBreak, start)

		// Overflow if there are no break opportunity before candidateBreak.
		// Find the next break opportunity after the candidateBreak.
		resultOut.IsOverflow = opportunity.offset <= start
		if resultOut.IsOverflow {
			if b.noResultIfOverflow {
				return nil
			}
			// No need to scan past rangeEnd for a break opportunity.
			opportunity = b.nextBreakOpportunity(max(candidateBreak, afterStart), start, rangeEnd)
		}
	} else {
		opportunity = b.nextBreakOpportunity(max(candidateBreak, afterStart), start, rangeEnd)

		// If we were looking for a next break opportunity and found one that
		// is after candidateBreak but doesn't have a corresponding
		// non-hangable run that spans to at least candidateBreak, that would
		// be an overflow. However, there might still be break opportunities
		// before candidateBreak that we haven't checked, so we look for them
		// first.
		if opportunity.offset > candidateBreak &&
			(!opportunity.hasNonHangableRunEnd || opportunity.nonHangableRunEnd > candidateBreak) {
			previousOpportunity := b.previousBreakOpportunity(candidateBreak, start)
			if previousOpportunity.offset > start {
				opportunity = previousOpportunity
			} else {
				resultOut.IsOverflow = true
				if b.noResultIfOverflow {
					return nil
				}
			}
		}

		// We don't care whether this result contains only spaces if we are
		// breaking after any space. We shouldn't early return either in that
		// case.
		if opportunity.hasNonHangableRunEnd && opportunity.nonHangableRunEnd <= start {
			resultOut.HasTrailingSpaces = true
			resultOut.BreakOffset = min(rangeEnd, opportunity.offset)
			resultOut.IsHyphenated = false
			return NewShapeResultView(ShapeResultViewSegment{b.result, start, resultOut.BreakOffset})
		}
	}

	reshapeLineEnd := lineEndResult == nil
	// rangeEnd may not be a break opportunity, but this function cannot
	// measure beyond it (:472-492).
	if opportunity.offset >= rangeEnd {
		setBreakOffset(atRangeEnd, text, resultOut)
		if resultOut.IsOverflow {
			return b.shapeToEnd(start, lineStartResult, firstSafe.offset, rangeStart, rangeEnd)
		}
		opportunity.offset = rangeEnd
		// Avoid re-shape if at the end of the range.
		// eg. <span>abc</span>def ghi
		// then rangeEnd is at the end of the <span>, while break opportunity
		// is at the space.
		reshapeLineEnd = false
		if opportunity.hasNonHangableRunEnd && rangeEnd < opportunity.nonHangableRunEnd {
			opportunity.hasNonHangableRunEnd = false
		}
		if c, space := characterBefore(text, rangeEnd); IsBreakableSpaceOrOtherSeparator(c) {
			opportunity.nonHangableRunEnd = findNonHangableEnd(text, space)
			opportunity.hasNonHangableRunEnd = true
		}
	}

	// We may have options that imply avoiding re-shape.
	// Note: we must evaluate the need of re-shaping the end of the line,
	// before we consider the non-hangable-run-end (:497-501).
	if b.dontReshapeEndIfAtSpace && reshapeLineEnd {
		// If the actual offset is in a breakable-space sequence, we may need
		// to run the re-shape logic and consider the non-hangable-run-end.
		c, _ := characterBefore(text, opportunity.offset)
		reshapeLineEnd = !IsBreakableSpaceOrOtherSeparator(c)
	}

	// Use the non-hangable-run end as breaking offset (unless we break after
	// any space) (:503-509).
	if !isBreakAfterAnySpace && opportunity.hasNonHangableRunEnd {
		opportunity.offset = max(afterStart, opportunity.nonHangableRunEnd)
	}
	checkBreakOffset(opportunity.offset, start, rangeEnd)

	// If there are no safe-to-break between the start and the break
	// opportunity, reshape the whole range (:511-526).
	if firstSafe.offset >= opportunity.offset {
		setBreakOffset(opportunity, text, resultOut)
		checkBreakOffset(resultOut.BreakOffset, start, rangeEnd)
		if lineEndResult != nil {
			// It is the whole line, as no safe offset is before its end.
			return lineEndResult.View()
		}
		return b.shape(start, opportunity.offset, firstSafe.lineStartOptions()).View()
	}

	if reshapeLineEnd {
		// If the previous valid break opportunity is not at a safe-to-break
		// boundary reshape between the safe-to-break offset and the valid
		// break offset. If the resulting width exceeds the available space
		// the preceding boundary is tried until the available space is
		// sufficient (:530-603).
		for {
			if !isBreakAfterAnySpace && opportunity.hasNonHangableRunEnd {
				opportunity.offset = max(afterStart, opportunity.nonHangableRunEnd)
			}
			lastSafe = b.result.CachedPreviousSafeToBreakOffset(opportunity.offset)
			// No need to reshape the line end because this opportunity is
			// safe.
			if lastSafe == opportunity.offset {
				break
			}
			if lastSafe > opportunity.offset {
				// Blink's NOTREACHED (:546-549, crbug.com/1787026).
				panic(fmt.Sprintf("ShapingLineBreaker: safe offset %d is after the break opportunity %d", lastSafe, opportunity.offset))
			}

			// Moved the opportunity back enough to require reshaping the
			// whole line. Blink drops lineStartResult here (:555); see
			// concatShapeResults.
			if lastSafe < firstSafe.offset {
				lastSafe = start
			}

			// If previously determined to let it overflow, reshape the line
			// end.
			if resultOut.IsOverflow {
				lineEndResult = b.shape(lastSafe, opportunity.offset, ShapeOptions{})
				break
			}

			// Check if this opportunity can fit after reshaping the line end:
			// a width against a LayoutUnit, as Blink compares them (:566-572).
			safePosition := b.result.CachedPositionForOffset(lastSafe - rangeStart)
			lineEndResult = b.shape(lastSafe, opportunity.offset, ShapeOptions{})
			if lineEndResult.Width <= flipRtl(rtl, endPosition.Sub(safePosition)).Float64() {
				break
			}

			// Doesn't fit after the reshape. Try the previous break
			// opportunity.
			lineEndResult = nil
			_, before := characterBefore(text, opportunity.offset)
			opportunity = b.previousBreakOpportunity(before, start)
			if opportunity.offset > start {
				continue
			}

			// No suitable break opportunity, not exceeding the available
			// space, found. Any break opportunities beyond candidateBreak
			// won't fit either because the ShapeResult has the full context.
			// This line will overflow, but there are multiple choices to
			// break, because none can fit. The one after candidateBreak is
			// better for ligatures, but the one before is better for kernings.
			resultOut.IsOverflow = true
			opportunity = b.previousBreakOpportunity(candidateBreak, start)
			if opportunity.offset <= start {
				opportunity = b.nextBreakOpportunity(max(candidateBreak, afterStart), start, rangeEnd)
				if opportunity.offset >= rangeEnd {
					setBreakOffset(atRangeEnd, text, resultOut)
					return b.shapeToEnd(start, lineStartResult, firstSafe.offset, rangeStart, rangeEnd)
				}
			}
			// Loop once more to compute lastSafe for the new break
			// opportunity.
		}
	}

	if lineEndResult == nil {
		lastSafe = opportunity.offset
		// The line ends without the auto-spacing at its end (:608-614).
		if b.result.HasAutoSpacingBefore(lastSafe) {
			_, before := characterBefore(text, lastSafe)
			// Blink has no max, and DCHECKs (:620-625) that fail when firstSafe
			// is not safe, as the start of a line that is not shaped again.
			lastSafe = max(firstSafe.offset, b.result.CachedPreviousSafeToBreakOffset(before))
			lineEndResult = b.result.UnapplyAutoSpacing(b.textAutoSpaceInlineSize(), lastSafe, opportunity.offset)
		}
	}

	// It is critical to move forward, or callers may end up in an infinite
	// loop.
	checkBreakOffset(opportunity.offset, start, rangeEnd)
	setBreakOffset(opportunity, text, resultOut)

	// Create shape results for the line by copying from the re-shaped result
	// (if reshaping was needed) and the original shape results.
	return b.concatShapeResults(firstSafe.offset, lastSafe, lineStartResult, lineEndResult)
}

// concatShapeResults is the line of lineStartResult, the breaker's result
// from firstSafe to lastSafe, and lineEndResult, where each is there
// (ShapingLineBreaker::ConcatShapeResults, :632-655).
func (b *ShapingLineBreaker) concatShapeResults(firstSafe, lastSafe int, lineStartResult, lineEndResult *ShapeResult) *ShapeResultView {
	segments := make([]ShapeResultViewSegment, 0, 3)
	// A line shaped whole has its start in lineEndResult. Blink drops
	// lineStartResult in ShapeLine (:370, :555), and does not have it back when
	// the line overflows and breaks after firstSafe again: the text before
	// firstSafe is then missing, against its DCHECKs (:620-625, :653).
	if lineStartResult != nil && lastSafe >= firstSafe {
		segments = append(segments, ShapeResultViewSegment{lineStartResult, 0, math.MaxInt})
	}
	if lastSafe > firstSafe {
		segments = append(segments, ShapeResultViewSegment{b.result, firstSafe, lastSafe})
	}
	if lineEndResult != nil {
		segments = append(segments, ShapeResultViewSegment{lineEndResult, lastSafe, math.MaxInt})
	}
	return NewShapeResultView(segments...)
}

// shapeToEnd shapes from start to the end of the breaker's result. If start
// is safe to break, it is the subset of the result
// (ShapingLineBreaker::ShapeToEnd, :659-694).
func (b *ShapingLineBreaker) shapeToEnd(start int, lineStartResult *ShapeResult, firstSafe, rangeStart, rangeEnd int) *ShapeResultView {
	// If start is safe-to-break, no reshape is needed.
	if lineStartResult == nil {
		// If start is at the start of the range the entire result object may
		// be reused, which avoids the sub-range logic and bounds computation.
		if start == rangeStart {
			return b.result.View()
		}
		return NewShapeResultView(ShapeResultViewSegment{b.result, start, rangeEnd})
	}

	// If no safe-to-break offset is found in range, reshape the entire range.
	if firstSafe >= rangeEnd {
		return NewShapeResultView(ShapeResultViewSegment{lineStartResult, start, rangeEnd})
	}

	// Otherwise reshape to firstSafe, then copy the rest.
	return NewShapeResultView(
		ShapeResultViewSegment{lineStartResult, 0, math.MaxInt},
		ShapeResultViewSegment{b.result, firstSafe, rangeEnd})
}

// ShapeLineAt is the line of start to end, which is after start, with its
// start and its end shaped again as needed (ShapingLineBreaker::ShapeLineAt,
// :696-728).
func (b *ShapingLineBreaker) ShapeLineAt(start, end int) *ShapeResultView {
	b.result.EnsurePositionData()
	firstSafe := b.firstSafeOffset(start)
	var lineStartResult *ShapeResult
	if firstSafe.offset != start {
		options := firstSafe.lineStartOptions()
		if firstSafe.offset >= end {
			// There is no safe-to-break, reshape the whole range.
			return b.shape(start, end, options).View()
		}
		lineStartResult = b.shape(start, firstSafe.offset, options)
	}

	var lastSafe int
	var lineEndResult *ShapeResult
	if c, _ := characterBefore(b.text(), end); b.dontReshapeEndIfAtSpace && IsBreakableSpaceOrOtherSeparator(c) {
		lastSafe = end
	} else {
		// A start that is not safe and not the line's can have no safe offset
		// between it and end: the line is then shaped whole, as in ShapeLine
		// (:552-556). Blink has a DCHECK here (:720).
		lastSafe = max(firstSafe.offset, b.result.CachedPreviousSafeToBreakOffset(end))
		if lastSafe != end {
			lineEndResult = b.shape(lastSafe, end, ShapeOptions{})
		}
	}

	return b.concatShapeResults(firstSafe.offset, lastSafe, lineStartResult, lineEndResult)
}
