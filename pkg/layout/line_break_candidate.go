package layout

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/text"
)

// lineBreakPoint is where a line ends: the next one starts at offset, and the
// text of this one ends at end, before the spaces that hang or collapse there.
// Mirrors LineBreakPoint (core/layout/inline/line_break_point.h:19-56 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// isGreedy is whether the line is one that scoreLineBreaker broke to score the
// others by, which Blink uses as it is (LineInfoList::Get, core/layout/inline/
// line_info_list.h:93-110 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// It is broken again greedily, for greedyWidth, the inline size it was broken for,
// which it is aligned in. isEmpty is whether nothing on it makes a line box, as on
// a line of only floats: that one ends at offset, since the floats it broke after
// need not be on it when it is broken again (LineBreaker.afterLeadingFloats).
type lineBreakPoint struct {
	offset, end InlineItemTextIndex
	hyphenated  bool
	isGreedy    bool
	greedyWidth float64
	isEmpty     bool
}

// lineBreakCandidate is an opportunity to end a line at. posNoBreak is where the
// next word starts if the line goes on, posIfBreak where the line ends if it
// does not, both from the start of the paragraph's first line, as if all of it
// was on one. Mirrors LineBreakCandidate (core/layout/inline/
// line_break_candidate.h:24-57 @ feb46ee808abee961e9321277b70b55697d3f8ad).
type lineBreakCandidate struct {
	lineBreakPoint
	posNoBreak, posIfBreak float32
	penalty                float32
}

// lineBreakCandidateContext collects the candidates of consecutive lines: the
// places the lines may end at, with the start of the first line and the end of
// the last as sentinels. Mirrors LineBreakCandidateContext (core/layout/inline/
// line_break_candidate.{h,cc}; the citations below are of line_break_candidate.cc
// @ feb46ee808abee961e9321277b70b55697d3f8ad, and of line_breaker.cc for
// LineBreaker::AppendCandidates).
//
// Not mirrored: the candidate at a bidi control (AppendLine's default case,
// :138-162), which is no item here, so lines around an element with dir can
// differ.
type lineBreakCandidateContext struct {
	candidates []lineBreakCandidate
	// midWord is State::kMidWord: the line can not break at position, and what
	// comes next changes the last candidate.
	midWord  bool
	position float32
	// lastItem and lastEndOffset are the last item seen and where its text ends.
	lastItem      *InlineItem
	lastEndOffset int
	// startOfText is InlineItemsData.startOfText.
	startOfText   int
	hyphenPenalty float32
	// autoWrap is whether the style of the last text seen wraps, and before the
	// first one that of the place lb has come to: LineBreaker's auto_wrap_, which
	// AppendCandidates sets after it reads it.
	autoWrap bool
}

// newLineBreakCandidateContext returns the context for the lines that lb broke
// (EnsureFirstSentinel, :170-178). firstLine is the first of them.
func newLineBreakCandidateContext(lb *LineBreaker, firstLine *LineInfo, hyphenPenalty float32) *lineBreakCandidateContext {
	first := &firstLine.Results[0]
	start := InlineItemTextIndex{first.ItemIndex, first.TextStart}
	return &lineBreakCandidateContext{
		candidates:    []lineBreakCandidate{{lineBreakPoint: lineBreakPoint{offset: start, end: start}}},
		startOfText:   lb.itemsData.startOfText(),
		hyphenPenalty: hyphenPenalty,
		autoWrap:      lb.autoWrapAfterItem(lb.currentItemIndex - 1),
	}
}

// append adds a candidate, or changes the last one in the middle of a word
// (:30-74). midWord is whether the line can not break there either.
func (c *lineBreakCandidateContext) append(midWord bool, candidate lineBreakCandidate) {
	if c.midWord {
		c.candidates[len(c.candidates)-1] = candidate
	} else {
		c.candidates = append(c.candidates, candidate)
	}
	c.position = candidate.posNoBreak
	c.midWord = midWord
}

// appendTrailingSpaces moves the start of the next line, if it breaks at the
// last candidate, past spaces up to offset, which end at position (:82-94).
func (c *lineBreakCandidateContext) appendTrailingSpaces(midWord bool, offset InlineItemTextIndex, position float32) {
	last := &c.candidates[len(c.candidates)-1]
	last.offset, last.posNoBreak = offset, position
	c.position = position
	c.midWord = midWord
}

// setLast makes item the last one seen, up to endOffset.
func (c *lineBreakCandidateContext) setLast(item *InlineItem, endOffset int) {
	c.lastItem, c.lastEndOffset = item, endOffset
}

// positionAfter is where the next item ends, if it is of the given size: it
// starts at a whole LayoutUnit (SnappedPosition, line_break_candidate.h:86-88).
func (c *lineBreakCandidateContext) positionAfter(size float64) float32 {
	return float32(layoutunit.FromFloat64Ceil(float64(c.position)).Float64() + size)
}

// appendLine adds the candidates of a line that lb has just broken, up to
// lineEnd in the text. It returns false for a line that has none: positions must
// not go back (AppendLine, :96-168).
func (c *lineBreakCandidateContext) appendLine(lb *LineBreaker, line *LineInfo, lineEnd int) bool {
	last := len(line.Results) - 1
	for last >= 0 && line.Results[last].Item.Type == InlineItemOutOfFlow {
		last--
	}
	for i := range line.Results {
		r := &line.Results[i]
		if r.advance() < 0 {
			return false
		}
		// The line can end after its last result, whether it says so or not.
		canBreakAfter := i == last || r.CanBreakAfter && !closeTagTakesBreak(line, i)
		switch r.Item.Type {
		case InlineItemOutOfFlow:
		case InlineItemText:
			c.appendText(lb, r, canBreakAfter, lineEnd)
		case InlineItemControl:
			c.appendTrailingSpaces(!canBreakAfter, InlineItemTextIndex{r.ItemIndex, r.TextEnd}, c.positionAfter(r.advance()))
			c.setLast(r.Item, r.TextEnd)
		default:
			offset := InlineItemTextIndex{r.ItemIndex + 1, r.Item.EndOffset}
			position := c.positionAfter(r.advance())
			candidate := lineBreakCandidate{lineBreakPoint{offset: offset, end: offset}, position, position, 0}
			if r.isInlineBoxTag() {
				// "Oopaque items such as open/close don't change
				// `pos_if_break`, similar to trailing spaces."
				last := c.candidates[len(c.candidates)-1]
				candidate.end, candidate.posIfBreak = last.end, last.posIfBreak
			}
			c.append(!canBreakAfter, candidate)
			c.setLast(r.Item, r.Item.EndOffset)
		}
	}
	return true
}

// appendText adds the candidates in the text of r, a result of a line that ends
// at lineEnd in the text (LineBreaker::AppendCandidates, line_breaker.cc:
// 2107-2360 @ feb46ee8, :2066-2319 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// A fully collapsed space (:2117-2125 @ feb46ee8) has an item here only where it
// starts the paragraph.
func (c *lineBreakCandidateContext) appendText(lb *LineBreaker, r *InlineItemResult, canBreakAfter bool, lineEnd int) {
	item, content := r.Item, lb.itemsData.TextContent
	at := func(offset int) InlineItemTextIndex { return InlineItemTextIndex{r.ItemIndex, offset} }
	// "Extend the end offset to the end of the item or the end of this line,
	// whichever earlier", for the spaces that the line breaker took off, and the
	// start to the last end.
	start, end := r.TextStart, max(r.TextEnd, min(item.EndOffset, lineEnd))
	if end <= c.startOfText {
		c.appendTrailingSpaces(c.midWord && !canBreakAfter, at(end), c.position)
		c.setLast(item, end)
		return
	}
	if c.lastItem != nil {
		if c.lastEndOffset >= end {
			return
		}
		start = max(c.lastEndOffset, c.startOfText)
	}
	positions := newTextPositions(lb, item, start, c.position)
	if textStart := end - len(strings.TrimLeftFunc(content[start:end], text.IsBreakableSpace)); c.lastItem != nil && textStart > start {
		start = textStart
		if start == end {
			c.appendTrailingSpaces(!canBreakAfter, at(end), positions.at(end))
			c.setLast(item, end)
			return
		}
		c.appendTrailingSpaces(!c.autoWrap, at(start), positions.at(start))
	}
	c.setLast(item, end)
	c.autoWrap = lb.autoWrapAfterItem(r.ItemIndex)

	settings := lb.lineBreakSettingsFor(item.Style)
	it := lb.breakIterator(settings)
	// One character more than there is tells an opportunity at the end from none.
	_, nextRuneLen := utf8.DecodeRuneInString(content[end:])
	// The size of a hyphen does not depend on where in the text it is.
	hyphenAdvance := sync.OnceValue(func() float32 {
		return float32(lb.shapeHyphen(item, start, end).inlineSize)
	})
	for start < end {
		next := end + 1
		if c.autoWrap {
			next = lb.nextBreakOpportunity(it, settings, start, end+nextRuneLen)
		}
		if next > end && !canBreakAfter {
			// The word goes on in the next item.
			position := positions.at(end)
			c.append(true, lineBreakCandidate{lineBreakPoint{offset: at(end), end: at(end)}, position, position, 0})
			return
		}
		next = min(next, end)
		// "Can't break at `next_offset` by higher level protocols. E.g.,
		// `<span>1 </span>2`."
		midWord := next == end && !canBreakAfter

		word := settings.withoutBreakableSpaces(content[start:next])
		wordEnd := start + len(word)
		if settings.hyphenation != nil {
			for _, location := range slices.Backward(settings.hyphenation.HyphenLocations(word)) {
				offset := at(start + location)
				position := positions.at(offset.TextOffset)
				c.append(false, lineBreakCandidate{lineBreakPoint{offset: offset, end: offset, hyphenated: true}, position, position + hyphenAdvance(), c.hyphenPenalty})
			}
		}

		candidate := lineBreakCandidate{lineBreakPoint{offset: at(next), end: at(wordEnd)}, positions.at(next), 0, 0}
		if midWord {
			candidate.posIfBreak = positions.at(wordEnd)
		} else {
			candidate.posIfBreak = positions.atLineEnd(start, wordEnd)
		}
		if wordEnd == r.TextEnd {
			candidate.hyphenated = r.hyphen.added
		} else {
			candidate.hyphenated = !midWord && endsInSoftHyphen(word)
		}
		if candidate.hyphenated {
			candidate.posIfBreak += hyphenAdvance()
			candidate.penalty = c.hyphenPenalty
		}
		c.append(midWord, candidate)
		start = next
	}
}

// textPositions tells where characters of an item are, by its shape result
// (ShapeResultWrapper of LineBreaker::AppendCandidates, line_breaker.cc:
// 2127-2172 @ feb46ee8). Blink's shape result has the spacing of every
// character, which is added here.
type textPositions struct {
	lb    *LineBreaker
	item  *InlineItem
	style *css.Style
	shape *text.ShapeResult
	// base is the position of the character at origin.
	origin int
	base   float32
}

func newTextPositions(lb *LineBreaker, item *InlineItem, origin int, base float32) textPositions {
	return textPositions{lb, item, lb.styleOf(item), lb.positionedResultOf(item), origin, base}
}

// spacingTo is the spacing of the text from origin to offset.
func (p *textPositions) spacingTo(offset int) float64 {
	content := p.lb.itemsData.TextContent[p.origin:offset]
	return textSpacing(p.style, content) + leftOutLetterSpacing(p.style, content)
}

// at is the position of the character at offset, not before origin.
func (p *textPositions) at(offset int) float32 {
	return p.base + float32(p.shape.CachedWidth(p.origin, offset).Float64()+p.spacingTo(offset))
}

// atLineEnd is the position of the end of a line that ends at offset in the word
// from wordStart on: the text is shaped again from where it is safe to.
func (p *textPositions) atLineEnd(wordStart, offset int) float32 {
	safe := max(p.shape.CachedPreviousSafeToBreakOffset(offset), wordStart)
	if safe >= offset {
		return p.at(offset)
	}
	end := p.lb.itemsData.shaper.shape(p.item.onLine(p.lb.useFirstLineStyle), 0, safe, offset)
	return p.at(safe) + float32(end.Width+p.spacingTo(offset)-p.spacingTo(safe))
}

// compareItemTextIndex orders places in the content (the comparison operators of
// InlineItemTextIndex, core/layout/inline/inline_item_text_index.h:19-33 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func compareItemTextIndex(a, b InlineItemTextIndex) int {
	return cmp.Or(cmp.Compare(a.ItemIndex, b.ItemIndex), cmp.Compare(a.TextOffset, b.TextOffset))
}
