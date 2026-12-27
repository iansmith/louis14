package layout

import (
	"cmp"
	"math"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
	"louis14/pkg/text"
	"maps"
	"slices"
	"sort"
	"strings"
)

// atomicInlineBaseline returns the baseline (distance from the border-box
// block-start) a non-replaced atomic inline exports to its line box, and
// whether it has one (if not, the caller synthesizes one). A baseline of 0
// is a real one. The line-box ascent computation and the atomic inline's
// placement both read it, so the two always agree.
//
// Mirrors LogicalBoxFragment::BaselineMetrics (logical_box_fragment.cc:
// 14-36 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for baseline-source
// auto: a fragment that uses its last baseline for an inline baseline (a
// block laid out as an inline-block) exports it, any other its first; one
// of the former that is a block-axis scroll container synthesizes from the
// block-end margin edge (ForceInlineBaselineSynthesis,
// physical_box_fragment.h:167-173). A fragment whose writing mode is not
// the line's has no baseline in it (FirstBaseline / LastBaseline are
// nullopt unless IsWritingModeEqual, logical_box_fragment.h:28-31, :42-70).
func atomicInlineBaseline(r *InlineItemResult, wdm WritingDirectionMode) (float64, bool) {
	res := r.LayoutResult
	if r.Item.Style != nil && NewWritingDirectionMode(r.Item.Style).WM != wdm.WM {
		return 0, false
	}
	if !res.UseLastBaselineForInlineBaseline {
		return res.Baseline, res.HasBaseline
	}
	if r.Item.Style != nil && forceInlineBaselineSynthesis(r.Item.Style, r.Item.Node) {
		return 0, false
	}
	return res.LastBaseline, res.HasLastBaseline
}

// atomicInlineAscent returns the distance from an inline-level box's
// border-box block-start to the line's baseline, where the box is placed
// (blink::LogicalLineBuilder::PlaceLayoutResult's line_top), from its
// atomicInlineBaselineMetrics.
func atomicInlineAscent(r *InlineItemResult, blockSize float64, wdm WritingDirectionMode, central bool) float64 {
	marginOver, _ := wdm.lineToBlock(r.Margins.BlockStart, r.Margins.BlockEnd)
	over := atomicInlineBaselineMetrics(r, blockSize, wdm, central).Ascent - marginOver
	ascent, _ := wdm.lineToBlock(over, blockSize-over)
	return ascent
}

// atomicInlineBaselineMetrics is the extent of an inline-level box's margin
// box on the line-over and line-under sides of the line's baseline: around
// the baseline the box exports (replaced elements export none), else around
// one synthesized for it. The line's metrics and the box's placement both
// read it, so the two agree. Mirrors LogicalBoxFragment::BaselineMetrics
// (logical_box_fragment.cc:14-83 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which does not ask for the box's
// display: a form control is an atomic inline with display:inline too.
func atomicInlineBaselineMetrics(r *InlineItemResult, blockSize float64, wdm WritingDirectionMode, central bool) text.FontHeight {
	if r.Item.Node == nil || !IsReplacedElement(r.Item.Node) {
		if b, ok := atomicInlineBaseline(r, wdm); ok {
			return lineRelativeFontHeight(wdm, r.Margins.BlockStart+b, blockSize-b+r.Margins.BlockEnd)
		}
	}
	return synthesizedBaselineMetrics(r, blockSize, wdm, central)
}

// synthesizedBaselineMetrics is the extent of an inline-level box's margin box
// around the baseline synthesized for it when it exports none, off the edge
// its style names (LogicalBoxFragment::BaselineMetrics,
// layout/logical_box_fragment.cc:45-83 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the margin box by default (CSS
// 2.1 §10.8.1), the content box for a <button> (InlineBlockBaselineEdge, set
// by HTMLButtonElement::AdjustStyle). An alphabetic baseline runs along that
// box's line-under edge, a central one through its middle (CSS Writing Modes
// 3 §4.3); the edges between it and the margin box are added on their own
// line sides. The content box is the fragment's resolved border, scrollbar
// and padding in, and empty when they are larger than the box (a block-axis
// scrollbar thicker than it).
func synthesizedBaselineMetrics(r *InlineItemResult, blockSize float64, wdm WritingDirectionMode, central bool) text.FontHeight {
	size := blockSize
	outer := lineRelativeFontHeight(wdm, r.Margins.BlockStart, r.Margins.BlockEnd)
	edge := "margin-box"
	if r.Item.Style != nil {
		edge = r.Item.Style.InlineBlockBaselineEdge()
	}
	switch edge {
	case "margin-box":
		size += outer.LineHeight()
		outer = text.FontHeight{}
	case "content-box":
		start, end := contentBoxBlockInsets(r, wdm)
		size = max(0, size-start-end)
		outer.AddLeading(lineRelativeFontHeight(wdm, start, end))
	}
	under := 0.0
	if central {
		// LayoutUnit's operator/ truncates toward zero.
		under = layoutunit.FromFloat64Round(size).DivInt(2).Float64()
	}
	outer.AddLeading(text.FontHeight{Ascent: size - under, Descent: under})
	return outer
}

// contentBoxBlockInsets returns the atomic inline's border + scrollbar +
// padding at its block-start and block-end in the line's writing mode, from
// the fragment's resolved box data (percentages already resolved).
func contentBoxBlockInsets(r *InlineItemResult, wdm WritingDirectionMode) (start, end float64) {
	if r.LayoutResult == nil || r.LayoutResult.Fragment == nil || r.LayoutResult.Fragment.BoxData == nil {
		return 0, 0
	}
	bd := r.LayoutResult.Fragment.BoxData
	b, sb, pd := ToLogicalEdges(bd.Border, wdm), ToLogicalEdges(bd.Scrollbar, wdm), ToLogicalEdges(bd.Padding, wdm)
	return b.BlockStart + sb.BlockStart + pd.BlockStart, b.BlockEnd + sb.BlockEnd + pd.BlockEnd
}

// isCSSWhitespaceOnly reports whether s holds nothing but collapsible white
// space (text.IsCollapsibleSpace), the empty string included. It is asked
// of collected text content, where a line's leading and trailing
// collapsible spaces are removed: a no-break space, U+3000 or any other
// Unicode space is content. Whether a text node needs a box at all is
// containsOnlyWhitespaceOrEmpty's question.
func isCSSWhitespaceOnly(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return !text.IsCollapsibleSpace(r) }) < 0
}

// hasOnlyInlineChildren returns true if the block container's children are
// all inline-level (text nodes, display:inline, display:inline-block, etc.).
// When true, the container should use an inline formatting context.
//
// CSS 2.1 §9.2.1.1: block containers have either all block-level or all
// inline-level children. After anonymous block box generation by the layout
// tree builder, this is always a clean split.
func hasOnlyInlineChildren(node *LayoutInputNode) bool {
	hasContent := false
	for _, child := range node.Children() {
		if child.IsText() {
			// Text of only ASCII white space needs no box
			// (containsOnlyWhitespaceOrEmpty); U+00A0 (non-breaking space)
			// or any other space counts as visible content.
			// Under white-space: pre/pre-wrap/break-spaces, space/tab
			// characters are NEVER collapsed (CSS Text 3 §16.6.1
			// white-space-collapse: preserve) — a text node consisting
			// SOLELY of tabs/spaces still counts as content there, even
			// though the same text would collapse away under `normal`
			// (LOU-344's active-selection-063.html: a `white-space: pre`
			// div containing only `\t` characters was wrongly classified
			// as having no inline content, routing it into the
			// block-children path where it produced no fragment at all —
			// not just a sizing quirk, a missing box).
			text := child.TextContent()
			ws := css.WhiteSpaceNormal
			if childStyle := child.Style(); childStyle != nil {
				ws = childStyle.GetWhiteSpace()
			}
			if ws.ShouldPreserveWhiteSpaces() {
				if text != "" {
					hasContent = true
				}
			} else if whiteSpacePreservesBreaks(ws) && strings.Contains(text, "\n") {
				// pre-line preserves line BREAKS (but collapses other
				// whitespace) — a text node consisting solely of "\n"
				// still produces a real forced line break and must count
				// as content, even though ShouldPreserveWhiteSpaces
				// is false for pre-line.
				hasContent = true
			} else if !containsOnlyWhitespaceOrEmpty(text) {
				hasContent = true
			}
			continue
		}
		if !child.IsElement() && !child.IsAnonymous() {
			continue
		}
		style := child.Style()
		if style == nil {
			continue
		}
		// Out-of-flow elements (abs-pos, fixed) don't participate in normal flow.
		// They must not affect the formatting context determination.
		pos := style.GetPosition()
		if pos == css.PositionAbsolute || pos == css.PositionFixed {
			continue
		}
		// Floats are allowed in both inline and block formatting contexts.
		if style.IsFloating() {
			continue
		}
		display := style.GetDisplay()
		if display != css.DisplayInline && display != css.DisplayInlineBlock &&
			display != css.DisplayInlineFlex && display != css.DisplayInlineGrid &&
			display != css.DisplayInlineTable &&
			display != css.DisplayInlineListItem &&
			// css-ruby Phase 2 (LOU-155): `display: ruby` and
			// `display: ruby-text` are inline-level — they're the
			// inline ruby column root and annotation element
			// respectively. Without these here, a block container
			// whose only child is a `<ruby>` falls into the
			// block-children layout path and each ruby internal
			// (rb/rt) gets its own per-element block layout, which
			// is wrong: ruby is a single inline atom that owns its
			// own inline formatting context (mirrors Blink
			// `Style.IsOriginalDisplayInlineType` + the inline-IFC entry in
			// LayoutBlockFlow). Vetted against Chromium main @
			// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
			display != css.DisplayRuby && display != css.DisplayRubyText {
			return false // Block-level child found.
		}
		hasContent = true
	}
	return hasContent
}

// inlineOOFCandidate builds an out-of-flow candidate for an OOF item in a
// line at the given static offset within the containing block's content
// box, its edges from its justify-self / align-self against its line
// item's container direction (justify-items and align-items do not apply in
// inline layout). A center or end block edge is resolved against the line
// box by moveToLineBoxBlockEdge once the line's block size is known.
// Mirrors FragmentBuilder::AddOutOfFlowInlineChildCandidate
// (fragment_builder.cc:545-585 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func inlineOOFCandidate(item *InlineItem, lineWDM WritingDirectionMode, inlineOffset, blockOffset float64, inlineContainer *html.Node) OutOfFlowCandidate {
	inlineEdge, blockEdge := StaticEdgeStart, StaticEdgeStart
	isFixed := false
	if style := item.Style; style != nil {
		isFixed = style.GetPosition() == css.PositionFixed
		oofWDM := NewWritingDirectionMode(style)
		containerWDM := oofContainerWritingDirection(item, lineWDM)
		inlineEdge = InlineStaticPositionEdge(style, nil, oofWDM, containerWDM)
		// Blink's edge is of the line, line-left to line-right: an RTL
		// container's start is the line's end (should_swap_inline_axis,
		// core/layout/block_layout_algorithm_utils.cc:254-265 @ a9f50e52,
		// which leaves self-start and self-end as they are). Here it is
		// the block's.
		position, _ := resolvedSelfAlignment(true, nil, style)
		isSelfEdge := position == "self-start" || position == "self-end"
		if (containerWDM.IsRTL() && !isSelfEdge) != lineWDM.IsRTL() {
			switch inlineEdge {
			case StaticEdgeStart:
				inlineEdge = StaticEdgeEnd
			case StaticEdgeEnd:
				inlineEdge = StaticEdgeStart
			}
		}
		blockEdge = BlockStaticPositionEdge(style, nil, oofWDM, containerWDM)
	}
	return OutOfFlowCandidate{
		Node: item.LayoutNode,
		StaticPosition: LogicalStaticPosition{
			Offset:     LogicalOffset{InlineOffset: inlineOffset, BlockOffset: blockOffset},
			InlineEdge: inlineEdge,
			BlockEdge:  blockEdge,
		},
		IsFixedPosition: isFixed,
		InlineContainer: inlineContainer,
	}
}

// oofContainerWritingDirection is the writing direction an out-of-flow line
// item's alignment resolves against: an inline-level one's own direction
// (its bidi level) in the line's writing mode, a block-level one's block
// container's (lineWDM). Mirrors LogicalLineBuilder's
// LogicalLineItem::OutOfFlowPositioned container direction
// (inline/logical_line_builder.cc:312-322 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func oofContainerWritingDirection(item *InlineItem, lineWDM WritingDirectionMode) WritingDirectionMode {
	if item.Style == nil || !item.Style.IsOriginalDisplayInlineType() {
		return lineWDM
	}
	return WritingDirectionMode{WM: lineWDM.WM, Dir: item.Direction()}
}

// moveToLineBoxBlockEdge moves an in-line candidate's static block offset
// to the middle or end of its line box (lineBoxBlockSize) for a center or
// end block edge: its alignment container is a zero-thickness line in the
// block direction across the line box (fragment_builder.cc:565-578 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func moveToLineBoxBlockEdge(c OutOfFlowCandidate, lineBoxBlockSize float64) OutOfFlowCandidate {
	switch c.StaticPosition.BlockEdge {
	case StaticEdgeCenter:
		c.StaticPosition.Offset.BlockOffset += lineBoxBlockSize / 2
	case StaticEdgeEnd:
		c.StaticPosition.Offset.BlockOffset += lineBoxBlockSize
	}
	return c
}

// computeLineBoundsBFC returns the line box's start/end BFC inline coordinates
// given the block's content bounds and float exclusion offsets.
// floatStart is the BFC inline coordinate of the right edge of the leftmost
// active float; floatEnd is the distance consumed from the BFC container's
// inline-end edge.
func computeLineBoundsBFC(bfcInlineOrigin, contentInlineSize, bfcContainerInlineSize, floatStart, floatEnd float64) (lineStartBFC, lineEndBFC float64) {
	lineStartBFC = bfcInlineOrigin
	lineEndBFC = bfcInlineOrigin + contentInlineSize
	if floatStart > 0 && floatStart > lineStartBFC {
		lineStartBFC = floatStart
	}
	if floatEnd > 0 {
		if rightEdge := bfcContainerInlineSize - floatEnd; rightEdge < lineEndBFC {
			lineEndBFC = rightEdge
		}
	}
	return
}

// lineOpportunity is a layout opportunity for a line, in BFC coordinates: the
// inline extent the floats leave the line from blockStart to blockEnd (Blink's
// LayoutOpportunity, exclusions/layout_opportunity.h @ a9f50e52).
type lineOpportunity struct {
	blockStart, blockEnd   float64
	inlineStart, inlineEnd float64
}

func (o lineOpportunity) inlineSize() float64 { return max(o.inlineEnd-o.inlineStart, 0) }

// lineOpportunities goes through the layout opportunities a line that has
// inlineStart to inlineEnd available can be broken at again. It keeps its place
// between them, so that a line does not go through the floats above and beside
// each opportunity once more.
//
// Mirrors the order ExclusionSpaceInternal::IterateAllLayoutOpportunities
// visits them in (exclusions/exclusion_space.cc:698 @ feb46ee8): at each block
// offset where floats end, the areas that later floats close off where they
// narrow them, each longer and narrower than the one before, then the one that
// never ends, unless floats of the two sides close that off as well. One floats
// leave no inline size is an opportunity too; only an area lying wholly outside
// the available size is not (Intersects, exclusions/exclusion_space.cc:102-109
// @ feb46ee8).
type lineOpportunities struct {
	inlineStart, inlineEnd float64

	space *ExclusionSpace
	// last is the opportunity next returned last.
	last lineOpportunity
	// blockStart is where the opportunities it has come to start. beside are
	// the floats that start there or before and end after it; below the ones
	// that start after it, by block offset, of which free takes the first swept
	// into account. rest is what each of below and all after it
	// leave of the inline extent.
	blockStart    float64
	beside, below []Exclusion
	rest          []floatFreeExtent
	swept         int
	free          floatFreeExtent
	// above is the inline extent the floats beside the opportunities that
	// started before these left.
	above floatFreeExtent
}

// floatFreeExtent is the inline extent floats leave between them.
type floatFreeExtent struct{ left, right float64 }

// noFloatsExtent is what no floats leave.
var noFloatsExtent = floatFreeExtent{math.Inf(-1), math.Inf(1)}

// beside returns what e leaves of f.
func (f floatFreeExtent) beside(e Exclusion) floatFreeExtent {
	switch e.Side {
	case ExclusionInlineStart:
		f.left = max(f.left, e.InlineOffset+e.InlineSize)
	case ExclusionInlineEnd:
		f.right = min(f.right, e.InlineOffset)
	}
	return f
}

// within reports whether f reaches no further than o on either side.
func (f floatFreeExtent) within(o floatFreeExtent) bool {
	return f.left >= o.left && f.right <= o.right
}

// next returns the opportunity in space after o, or the first one from
// o.blockStart on where o has no block size. ok is false after the last.
func (l *lineOpportunities) next(space *ExclusionSpace, o lineOpportunity) (_ lineOpportunity, ok bool) {
	restart := l.space != space || o.blockStart < l.blockStart
	if restart {
		l.reset(space)
	}
	if restart || l.last != o {
		l.startAt(o.blockStart)
		// These are the first the line goes through.
		l.above = floatFreeExtent{math.Inf(1), math.Inf(-1)}
	}
	blockStart, blockEnd := o.blockStart, o.blockEnd
	for {
		for !math.IsInf(blockEnd, 1) {
			blockEnd = l.sweep(blockStart, blockEnd)
			if l.free.left > l.free.right || l.free.within(l.above) {
				// Closed off, or from here on the same as the ones above,
				// which reach as far down (is_closed_off and
				// is_same_as_previous in DerivedGeometry::Add,
				// exclusions/exclusion_space.cc:570-594 @ feb46ee8).
				break
			}
			if !math.IsInf(blockEnd, 1) && (l.free.right < l.inlineStart || l.free.left > l.inlineEnd) {
				continue
			}
			start := max(l.free.left, l.inlineStart)
			l.last = lineOpportunity{blockStart, blockEnd, start, max(min(l.free.right, l.inlineEnd), start)}
			return l.last, true
		}
		blockStart = l.nextBlockEnd()
		if math.IsInf(blockStart, 1) {
			return lineOpportunity{}, false
		}
		blockEnd = blockStart
		l.startAt(blockStart)
	}
}

// reset goes back to before the first float in space.
func (l *lineOpportunities) reset(space *ExclusionSpace) {
	l.space, l.beside = space, nil
	countLineWork(len(space.exclusions))
	l.below = make([]Exclusion, 0, len(space.exclusions))
	for _, e := range space.exclusions {
		// One that takes up no inline space does not count
		// (DerivedGeometry::Add, exclusions/exclusion_space.cc:355-356 @
		// feb46ee8, :337-338 @ a9f50e52).
		if e.InlineSize >= layoutunit.Epsilon {
			l.below = append(l.below, e)
		}
	}
	slices.SortStableFunc(l.below, func(a, b Exclusion) int { return cmp.Compare(a.BlockOffset, b.BlockOffset) })
	l.rest = make([]floatFreeExtent, len(l.below))
	rest := noFloatsExtent
	for i, e := range slices.Backward(l.below) {
		rest = rest.beside(e)
		l.rest[i] = rest
	}
}

// startAt moves on to the opportunities that start at blockStart.
func (l *lineOpportunities) startAt(blockStart float64) {
	l.blockStart = blockStart
	above := noFloatsExtent
	for _, e := range l.beside {
		above = above.beside(e)
	}
	ended := func(e Exclusion) bool { return e.BlockEnd() <= blockStart }
	countLineWork(len(l.beside))
	l.beside = slices.DeleteFunc(l.beside, ended)
	for len(l.below) > 0 && l.below[0].BlockOffset <= blockStart {
		countLineWork(1)
		above = above.beside(l.below[0])
		if !ended(l.below[0]) {
			l.beside = append(l.beside, l.below[0])
		}
		l.below, l.rest = l.below[1:], l.rest[1:]
	}
	l.above = above
	l.swept, l.free = 0, noFloatsExtent
	for _, e := range l.beside {
		l.free = l.free.beside(e)
	}
}

// sweep takes the floats below into free, down to the first that
// narrows the area from blockStart to beyond blockEnd, and returns where that
// one closes it off.
func (l *lineOpportunities) sweep(blockStart, blockEnd float64) float64 {
	for ; l.swept < len(l.below); l.swept++ {
		if l.free.within(l.rest[l.swept]) {
			break
		}
		countLineWork(1)
		e := l.below[l.swept]
		if e.BlockEnd() <= blockStart {
			continue
		}
		free := l.free.beside(e)
		if e.BlockOffset > blockEnd && free != l.free {
			return e.BlockOffset
		}
		l.free = free
	}
	return math.Inf(1)
}

// nextBlockEnd returns the first block offset where one of the floats that have
// not ended ends.
func (l *lineOpportunities) nextBlockEnd() float64 {
	next := math.Inf(1)
	for _, e := range l.beside {
		countLineWork(1)
		next = min(next, e.BlockEnd())
	}
	for _, e := range l.below {
		if e.BlockOffset >= next {
			break
		}
		countLineWork(1)
		next = min(next, e.BlockEnd())
	}
	return next
}

// lineBreakStrategy decides where the lines of a paragraph of text-wrap-style:
// balance end, before the first of them is created: at points, or where they fit
// in balancedWidth, or, with neither, where they fit in their opportunities.
// Mirrors LineBreakStrategy (inline/inline_layout_algorithm.cc:59-223 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and
// feb46ee808abee961e9321277b70b55697d3f8ad) and the ScoreLineBreakContext it
// has (inline/score_line_break_context.h:28-95 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type lineBreakStrategy struct {
	bla *BlockLayoutAlgorithm
	lb  *LineBreaker
	// opportunities finds those of a space.
	opportunities lineOpportunities
	// isUndecided is whether the first line is still to be created
	// (initiate_balancing_).
	isUndecided bool
	// isScoreSuspended is whether the scores were tried and are not to be in
	// another opportunity (is_suspended_). Blink does not set it if there are
	// more lines than it balances, but then the first line stays where it is.
	isScoreSuspended bool

	// points are the ends of the lines to come. areGreedy is whether they were
	// not chosen by their scores (scoreLineBreaker.greedyBreakPoints). isFirstUsed
	// is whether the first point was used in an opportunity; in another one, no
	// point is a greedy line any more.
	points                 []lineBreakPoint
	areGreedy, isFirstUsed bool
	balancedWidth          float64
}

// canDecide reports whether prepare may still decide where the lines end.
func (s *lineBreakStrategy) canDecide() bool {
	return s.isUndecided && (s.canScore() || !s.lb.itemsData.isBisectLineBreakDisabled)
}

// canScore reports whether scoreLineBreaker may still decide it.
func (s *lineBreakStrategy) canScore() bool {
	return !s.lb.itemsData.isScoreLineBreakDisabled && !s.isScoreSuspended
}

// prepare decides where the lines end, if the first can start in space at
// current, or in the opportunity there where current has no block size. space has
// all of the floats that start the paragraph (LineBreakStrategy::Prepare and
// Balance, inline/inline_layout_algorithm.cc:101-116 and :140-188 @ feb46ee8).
func (s *lineBreakStrategy) prepare(space *ExclusionSpace, current lineOpportunity) {
	// More than two are like three (newLineWidths).
	var opportunities []lineOpportunity
	if current.blockStart != current.blockEnd {
		opportunities = append(opportunities, current)
	}
	for len(opportunities) < 3 {
		o, ok := s.opportunities.next(space, current)
		if !ok {
			break
		}
		opportunities = append(opportunities, o)
		current = o
	}

	if s.canScore() {
		hasOutsideMarker := s.bla.containerBuilder.GetUnpositionedListMarker().IsValid()
		if widths, ok := newLineWidths(s.lb, opportunities, hasOutsideMarker); ok {
			s.isScoreSuspended = true
			s.points, s.areGreedy = scoreLineBreaker{s.lb, widths, s.bla.lineClamp.linesUntilClamp()}.balanceBreakPoints()
			if !s.areGreedy {
				return
			}
		}
	}
	// "Exclusions and negative inline sizes are not supported."
	// (LineBreakStrategy::Balance, inline/inline_layout_algorithm.cc:174-187 @ feb46ee8)
	if s.lb.itemsData.isBisectLineBreakDisabled || len(opportunities) != 1 || opportunities[0].inlineSize() <= 0 {
		return
	}
	availableWidth := layoutunit.FromFloat64Round(opportunities[0].inlineSize())
	s.balancedWidth = paragraphLineBreaker{s.lb, s.bla.lineClamp.linesUntilClamp()}.attemptParagraphBalancing(availableWidth).Float64()
	if s.balancedWidth > 0 {
		s.points = nil
	}
}

// setUpLineBreaker makes the breaker end the next line where it is decided to
// (LineBreakStrategy::SetupLineBreaker, inline/inline_layout_algorithm.cc:118-131
// @ feb46ee8; LineInfoList::Get, inline/line_info_list.h:93-110 @ feb46ee8, which
// has each line once). A greedy line is broken in its opportunityOf instead, unless
// it is empty.
func (s *lineBreakStrategy) setUpLineBreaker() {
	if s.isFirstUsed {
		if s.areGreedy {
			s.points = nil
		}
		for i := range s.points {
			s.points[i].isGreedy = false
		}
	}
	s.lb.overrideAvailableWidth = s.balancedWidth
	if len(s.points) == 0 {
		return
	}
	s.isFirstUsed = true
	if first := &s.points[0]; !first.isGreedy || first.isEmpty {
		s.lb.setBreakAt(first)
	}
}

// isPastFirstLine reports whether the next line is not the first formatted one
// even if only floats are before it: it was not the first one of the breaker
// that made it.
func (s *lineBreakStrategy) isPastFirstLine() bool {
	return !s.isUndecided && s.isLineGreedy()
}

// isLineGreedy reports whether the next line ends where a greedy one does.
func (s *lineBreakStrategy) isLineGreedy() bool {
	return len(s.points) > 0 && s.points[0].isGreedy
}

// opportunityOf returns the room that the next line is broken for and aligned in,
// which is o but for a greedy line. Blink moves that to the line-left edge of its
// opportunity (InlineLayoutAlgorithm::Layout, inline/inline_layout_algorithm.cc:
// 1238-1244 @ feb46ee8), but keeps the width that it was broken for
// (LineBreaker::ComputeLineLocation, inline/line_breaker.cc:1164-1170 @ feb46ee8).
func (s *lineBreakStrategy) opportunityOf(o lineOpportunity, wdm WritingDirectionMode) lineOpportunity {
	if !s.isLineGreedy() {
		return o
	}
	width := s.points[0].greedyWidth
	if wdm.IsRTL() {
		o.inlineStart += o.inlineSize() - width
	}
	o.inlineEnd = o.inlineStart + width
	return o
}

// didCreateLine goes on to the next line (LineBreakStrategy::DidCreateLine,
// inline/inline_layout_algorithm.cc:133-137 @ feb46ee8).
func (s *lineBreakStrategy) didCreateLine() {
	s.isUndecided, s.isFirstUsed = false, false
	if len(s.points) > 0 {
		s.points = s.points[1:]
	}
}

// layoutInlineChildren handles inline formatting context for a block container.
// It collects inline content, breaks it into lines, and adds line box fragments
// to the builder. Break tokens of floats that broke before or inside go to
// context (parallel flows the block resumes in the next fragmentainer).
//
// Ported from Blink's InlineLayoutAlgorithm (inline_layout_algorithm.h).
func (bla *BlockLayoutAlgorithm) layoutInlineChildren(
	wdm WritingDirectionMode,
	contentInlineSize float64,
	exclusionSpace *ExclusionSpace,
	bfcBlockOrigin float64,
	bfcInlineOrigin float64,
	bfcContainerInlineSize float64,
	startItemIndex int,
	startTextOffset int,
	segment inlineSegment,
	context *InlineChildLayoutContext,
) (blockSizeUsed float64, updatedES *ExclusionSpace, firstBaselineOffset float64, lastBaselineOffset float64, hasLineBaseline bool, inlineBreakToken *InlineBreakToken) {
	itemsData, baseDir := bla.prepareInlineItems(wdm)
	// The node of this inline formatting context's break tokens: the run of
	// lines, or the block whose children are all inline (louis14 has no
	// InlineNode).
	inlineNode := segment.node
	if inlineNode == nil {
		inlineNode = bla.node
	}
	if len(itemsData.Items) == 0 {
		return segment.blockStart, exclusionSpace, 0, 0, false, nil
	}
	applyTextFit := shouldApplyTextFit(bla.style, itemsData)
	var perBlockScale ParagraphScale
	if applyTextFit && !bla.isMeasuringTextFit {
		perBlockScale = bla.measurePerBlockScale()
	}

	// Phase 1d: Map each OOF item to its innermost positioned-inline
	// ancestor (DOM node), so the OOF candidate can carry the inline CB
	// reference (CSS 2.1 §10.1.4 / CSS Position 3 §def-cb). Built once
	// up front because the line-breaker emits OpenTag/CloseTag once per
	// inline item — not per line a span spans across — so a per-line
	// stack would miss spans that wrap across multiple lines.
	positionedInlineMap, atomicInlineContainers := bla.inlineItemsCache.positionedInlineMap, bla.inlineItemsCache.atomicInlineContainers
	textOffsets := bla.inlineItemsCache.textOffsets

	// Phase 1c: Lay out inline floats (compute their size only). Positioning
	// is deferred until line breaking so that floats declared after a forced
	// break (e.g. after <br>) are placed at the block-start of the post-break
	// line rather than at the container's top. CSS 2.1 §9.5.1 rule 5: "The
	// outer top of a floating box may not be higher than the top of any line
	// box containing a box generated by an element earlier in the source
	// document." Mirrors Blink's LineBreaker::HandleFloat + InlineLayoutAlgorithm::
	// PlaceFloatingObjects which stamps the float with the current line's
	// BFC block-offset (inline_layout_algorithm.cc:835-917).
	if exclusionSpace == nil {
		exclusionSpace = &ExclusionSpace{}
	}
	// The floats not yet positioned, measured once per layout (cached on
	// the prepared inline items, LOU-510).
	floats, initialLetterAdjust := bla.inlineFloats(contentInlineSize, bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize)
	pendingFloats := maps.Clone(floats)

	// placeFloat positions a pending float at the top of the current line
	// (floatOriginBFC), or below the floats in es. Returns the new
	// exclusion-space pointer and whether the float was placed here (it was not
	// when it broke before).
	placeFloat := func(pf *pendingFloat, floatOriginBFC float64, es *ExclusionSpace) (*ExclusionSpace, bool) {
		pf.setOrigin(floatOriginBFC, initialLetterAdjust, es)
		return bla.placeInlineFloat(pf.item, pf.itemIndex, pf.unpositioned, es, bfcBlockOrigin, bfcInlineOrigin, context)
	}

	// Phase 2: Create line breaker.
	fonts := bla.ctx.FontConfig

	lineSpace := bla.newLineSpace(contentInlineSize, exclusionSpace)
	lb := NewLineBreaker(itemsData, bla.ctx, lineSpace, fonts, LineBreakerContent)
	lb.containerInlineSize = contentInlineSize
	lb.baseDirection = baseDir
	lb.hasFirstLineStyle = bla.node.FirstLineStyle != nil
	// Resume cursor from incoming break token. Mirrors Blink's
	// `InlineBreakToken::start_` which carries both item-index AND
	// text-offset. Restore when EITHER advances past 0 — a single-text-
	// item IFC (e.g. `<div>xx xx<br/>xx xx<br/>xx xx</div>`) keeps
	// startItemIndex=0 while startTextOffset advances line-by-line, so
	// gating on `startItemIndex > 0` alone loses the resume point and
	// makes each subsequent column re-start at the beginning.
	// See findings §F4.
	after := segment.after()
	if after != nil && startItemIndex == 0 && startTextOffset == 0 {
		// The run starts right after its block-in-inline item.
		index, ok := bla.inlineItemsCache.blockInInline[after]
		startItemIndex = index + 1
		if !ok || startItemIndex >= len(itemsData.Items) {
			return segment.blockStart, exclusionSpace, 0, 0, false, nil
		}
	}
	if (startItemIndex > 0 || startTextOffset > 0) && startItemIndex < len(itemsData.Items) {
		lb.currentItemIndex = startItemIndex
		if startTextOffset > itemsData.Items[startItemIndex].StartOffset {
			lb.currentTextOffset = startTextOffset
		} else {
			lb.currentTextOffset = itemsData.Items[startItemIndex].StartOffset
		}
		lb.isForcedBreak = lb.followsForcedBreak()
	}

	// Get text-align from the container's style.
	textAlign := "start"
	textAlignLast := "auto"
	if bla.style != nil {
		if ta, ok := bla.style.Get("text-align"); ok {
			textAlign = ta
		}
		textAlignLast = bla.style.GetTextAlignLast()
		// Flex containers: emulate justify-content as text-align for inline content.
		display := bla.style.GetDisplay()
		if display == css.DisplayFlex || display == css.DisplayInlineFlex {
			jc := bla.style.GetJustifyContent()
			switch jc {
			case css.JustifyContentCenter:
				textAlign = "center"
			case css.JustifyContentFlexEnd, css.JustifyContentRight:
				textAlign = "right"
			}
		}
	}

	// Whether overflowing lines are truncated for 'text-overflow' is fixed
	// for the block (LayoutBlockFlow::ShouldTruncateOverflowingText).
	shouldTruncateOverflowingText := bla.node.ShouldTruncateOverflowingText()
	// containerWraps: only a container that wraps moves a line that
	// overflows the opportunity beside floats to the next one, below them
	// (InlineLayoutAlgorithm::Layout, inline/inline_layout_algorithm.cc:
	// 1330-1336 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a nowrap line
	// stays beside the floats and overflows.
	containerWraps := shouldAutoWrap(bla.style)
	// CSS Text §8.1: a percentage of text-indent is of the block's inline-size,
	// in a calc() too.
	lb.textIndent = textIndentOf(bla.node, contentInlineSize, false)

	// Phase 3: Break into lines and create line box fragments.
	// blockOffset starts at initialLetterAdjust so the paragraph text is shifted
	// down past a raised initial letter (LOU-289 part 3); 0 in the common case.
	// A raised initial letter shifts only the inline formatting context's
	// first run of lines.
	blockOffset := segment.blockStart
	// lineOpportunityAt is the widest opportunity space has at the current
	// block offset, of no known block-end.
	lineOpportunityAt := func(space *ExclusionSpace) lineOpportunity {
		block := bfcBlockOrigin + blockOffset
		floatStart, floatEnd := space.FindAvailableInlineSize(block, 0, bfcContainerInlineSize)
		start, end := computeLineBoundsBFC(bfcInlineOrigin, contentInlineSize, bfcContainerInlineSize, floatStart, floatEnd)
		return lineOpportunity{block, block, start, end}
	}
	// opportunity is the layout opportunity of the line being broken (Blink's
	// LineBreaker::line_opportunity_, core/layout/inline/line_breaker.h:358 @
	// a9f50e52, :369 @ feb46ee8).
	var opportunity lineOpportunity
	// retryOpportunity is the opportunity of the next pass, when the same
	// line is broken again in another one.
	var retryOpportunity *lineOpportunity
	// opportunities are the ones after it.
	opportunities := lineOpportunities{inlineStart: bfcInlineOrigin, inlineEnd: bfcInlineOrigin + contentInlineSize}
	// retryAfterFloats is lb.afterLeadingFloats of the next pass.
	retryAfterFloats := false
	var line LineInfo
	strategy := lineBreakStrategy{bla: bla, lb: lb, opportunities: opportunities}
	lb.floatContext = &inlineFloatContext{
		shouldPush: func(item *InlineItem, position float64) bool {
			pf, ok := pendingFloats[item]
			if !ok {
				return false
			}
			lineTopBFC := bfcBlockOrigin + blockOffset
			canFitFloat := position+pf.marginBoxInlineSize <= opportunity.inlineSize()-lb.appliedTextIndent+layoutunit.Epsilon
			clearType := pf.unpositioned.ClearType()
			isMovedByClearance := clearType != css.ClearNone &&
				exclusionSpace.ClearanceOffset(clearType, layoutunit.FromFloat64Round(lineTopBFC), wdm).Float64() > lineTopBFC
			return !canFitFloat || lastFloatBlockStart(exclusionSpace) > lineTopBFC || isMovedByClearance
		},
		position: func(item *InlineItem) (*ExclusionSpace, bool) {
			pf, ok := pendingFloats[item]
			if !ok {
				return nil, false
			}
			before := exclusionSpace
			exclusionSpace, _ = placeFloat(pf, bfcBlockOrigin+blockOffset, exclusionSpace)
			lb.space.ExclusionSpace = exclusionSpace
			opportunity = lineOpportunityAt(exclusionSpace) // UpdateLineOpportunity
			delete(pendingFloats, item)
			return before, true
		},
		rewind: func(before *ExclusionSpace, item *InlineItem) {
			exclusionSpace = before
			lb.space.ExclusionSpace = before
			opportunity = lineOpportunityAt(before)
			from := floats[item].itemIndex
			kept := context.lineFloats[:0]
			for _, f := range context.lineFloats {
				if f.start.ItemIndex < from {
					kept = append(kept, f)
				} else {
					fi := itemsData.Items[f.start.ItemIndex]
					pendingFloats[fi] = floats[fi]
				}
			}
			context.lineFloats = kept
		},
		available: func() float64 {
			// Below 0 where the indent alone does not fit (position_ starts at
			// applied_text_indent_, inline/line_breaker.cc:879 @ a9f50e52,
			// :883 @ feb46ee8).
			return strategy.opportunityOf(opportunity, wdm).inlineSize() - lb.appliedTextIndent
		},
		floatOffset: func() float64 {
			// The opportunity is in offsets from the block's inline-start.
			if line.BaseDirection != wdm.Dir {
				return bfcInlineOrigin + contentInlineSize - opportunity.inlineEnd
			}
			return opportunity.inlineStart - bfcInlineOrigin
		},
	}
	// The first formatted line is the first line of the inline formatting
	// context, never one after a block-in-inline, nor one after a line in an
	// earlier fragmentainer (LineBreaker::is_first_formatted_line_ and
	// InlineBreakToken::IsPastFirstFormattedLine, inline/line_breaker.cc:
	// 478-482 and :4716 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :484-488
	// and :4784-4785 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	isFirstLine := after == nil && !lb.isPastNonEmptyItem()
	if isFirstLine {
		blockOffset += initialLetterAdjust
	}
	// Only a whole paragraph is balanced, not what is left of it in the next
	// fragmentainer (inline/inline_layout_algorithm.cc:70-73 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	strategy.isUndecided = isFirstLine && lb.currentItemIndex == 0 && lb.currentTextOffset == 0 &&
		bla.style != nil && bla.style.GetTextWrapStyle() == css.TextWrapStyleBalance
	// besideLeadingFloats returns space with the floats that start the paragraph
	// and are not placed yet. Blink positions them all before the first line
	// (InlineLayoutAlgorithm::PositionLeadingFloats, inline/
	// inline_layout_algorithm.cc:1732-1780 @ a9f50e52, :1745-1801 @ feb46ee8); here
	// the line breaker places those that are on the line.
	besideLeadingFloats := func(space *ExclusionSpace) *ExclusionSpace {
		if len(pendingFloats) == 0 {
			return space
		}
		for _, item := range itemsData.Items {
			if !lb.isEmptyItem(item, item.EndOffset) {
				break
			}
			if pf, ok := pendingFloats[item]; ok {
				pf.setOrigin(bfcBlockOrigin+blockOffset, initialLetterAdjust, space)
				PositionFloat(pf.unpositioned, &space)
			}
		}
		return space
	}
	firstLineAscent := -1.0 // the first line's ascent, for the list marker; -1 means not yet set
	// Whether an in-flow child placed so far left a breakpoint before the
	// next line, giving it container separation (Blink
	// BlockLayoutAlgorithm::has_break_opportunity_before_next_child_,
	// block_layout_algorithm.cc:311, :2767-2772 @ a9f50e522efa).
	hasBreakOpportunityBeforeNextChild := segment.hasBreakOpportunityBefore
	// The inline child the lines are, as the block's child for break
	// decisions (Blink's InlineNode).
	inlineChild := segment.node
	if inlineChild == nil {
		inlineChild = &LayoutInputNode{isInlineSegment: true}
	}

	// openInlineStack tracks inline spans opened on prior lines that are
	// still open at the start of the current line. Passed into createLineBoxEx
	// so spans that wrap multiple lines emit a fragment per line. Mirrors
	// Blink's persistent InlineLayoutStateStack across
	// NGInlineLayoutAlgorithm iterations: its box states see every open and
	// close tag item in logical order. Here the stack follows the items
	// between one line's start and the next (advanceOpenInlineStack), so it
	// is right whatever became of the line between: reordered for bidi,
	// skipped as an empty line box, or broken again below a float.
	// openInlineStackEnd is the item index the stack is current to.
	openInlineStack := rebuildOpenInlineStack(itemsData.Items[:lb.currentItemIndex])
	openInlineStackEnd := lb.currentItemIndex

	// lineStartBlockOffset is where the line being laid out started, before
	// any float pushed it down (Blink's child BFC block-offset, vs the line
	// box BFC block-offset; block_layout_algorithm.cc:2597-2617 @
	// a9f50e522efa). It survives the restart that re-breaks a line below a
	// float (the `continue` after placing pending floats).
	lineStartBlockOffset := blockOffset
	inLineHeightQuirksMode := nodeDocument(bla.node).InLineHeightQuirksMode()

	for {
		// quirk is the line's line-height quirk, nil without it.
		var quirk *lineHeightQuirk
		if inLineHeightQuirksMode {
			quirk = bla.newLineHeightQuirk(wdm, isFirstLine)
		}
		// Floats positioned in the previous iteration are kept: the floats
		// of a kept line, and leading floats that pushed the line being
		// re-broken below them, which stay in this fragmentainer when that
		// line is broken before (widows-orphans-020).
		bla.commitLineFloats(context, bfcBlockOrigin, bfcInlineOrigin)
		// Save item index and text offset at the start of this line iteration,
		// before NextLine advances the line breaker. Both are needed for inline
		// break tokens so the next column resumes at exactly this line's start
		// (item index alone is insufficient when a text item spans multiple lines).
		lineStartIdx := lb.currentItemIndex
		lineStartTextOffset := lb.currentTextOffset
		if lineStartIdx < openInlineStackEnd {
			openInlineStack = rebuildOpenInlineStack(itemsData.Items[:lineStartIdx])
		} else {
			openInlineStack = advanceOpenInlineStack(openInlineStack, itemsData.Items[openInlineStackEnd:lineStartIdx])
		}
		openInlineStackEnd = lineStartIdx
		// A line that breaks before takes the floats placed with it along:
		// they are re-encountered when the line is laid out again in the
		// next fragmentainer. In Blink they belong to the discarded line,
		// whose exclusion space is not committed and whose floats are not
		// added (block_layout_algorithm.cc:2634-2736 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); their fragments and
		// break info wait in context.lineFloats until the line is kept.
		lineStartExclusionSpace := exclusionSpace
		breakBeforeLine := func(token *InlineBreakToken) {
			exclusionSpace = lineStartExclusionSpace
			context.lineFloats = context.lineFloats[:0]
			inlineBreakToken = token
		}

		// CSS 2.1 §9.5: account for floats when computing available inline size.
		// FindAvailableInlineSize returns the space consumed by left/right floats
		// at the current block position. The exclusion space uses BFC-relative
		// coordinates, so we add bfcBlockOrigin to translate local offsets.
		//
		// For non-BFC blocks whose content area is at a non-zero BFC inline
		// position (e.g., blocks with negative margins or explicit width that
		// differs from the BFC container), we compute the intersection of the
		// block's content area and the float-free region in BFC coordinates,
		// then convert to local coordinates.
		if retryOpportunity != nil {
			opportunity, retryOpportunity = *retryOpportunity, nil
		} else {
			opportunity = lineOpportunityAt(exclusionSpace)
		}
		// passOpportunity is the one the pass started with; opportunity
		// narrows with the floats the line places.
		passOpportunity := opportunity
		lb.afterLeadingFloats, retryAfterFloats = retryAfterFloats, false

		if strategy.canDecide() {
			strategy.prepare(besideLeadingFloats(exclusionSpace), opportunity)
		}
		strategy.setUpLineBreaker()
		lb.setLineOpportunity(strategy.opportunityOf(opportunity, wdm).inlineSize(), isFirstLine && !strategy.isPastFirstLine())
		// Each line breaks against the exclusion space current at it, as
		// Blink constructs each line's LineBreaker with it
		// (inline/line_breaker.cc:492 @ a9f50e522efa).
		lb.space.ExclusionSpace = exclusionSpace

		if !lb.NextLine(&line) {
			break
		}
		// A block-in-inline line ends this run of lines: the block is the
		// containing block's next in-flow child (see blockInInlineChildren).
		if line.IsBlockInInline {
			break
		}
		if quirk != nil {
			quirk.setLineItems(lb)
		}

		// A relayout breaks before the predetermined line, before anything is
		// laid out for it: a line of nothing but floats or out-of-flow boxes
		// in front of it goes along, and so do the floats that start it.
		// Mirrors the early-break branch of BlockLayoutAlgorithm::Layout
		// (block_layout_algorithm.cc:1074-1089 @ a9f50e522efa):
		// AddBreakBeforeChild with perfect appeal, then
		// ConsumeRemainingFragmentainerSpace (the caller's
		// setBreakingSize). No space shortage is propagated.
		if bla.space.HasKnownFragmentainerBlockSize() &&
			bla.earlyBreak != nil && IsEarlyBreakTarget(bla.earlyBreak, bla.containerBuilder, nil) {
			bla.containerBuilder.ClampBreakAppeal(bla.earlyBreak.GetBreakAppeal())
			breakBeforeLine(createInlineBreakToken(inlineNode, lineStartIdx, lineStartTextOffset))
			break
		}

		leading, leadingSpace := lb.leadingFloats(&line, exclusionSpace)
		// retry breaks what follows the floats that start the line again in
		// another opportunity, undoing any float placed among it.
		retry := func(o lineOpportunity) {
			retryAfterFloats = lb.afterLeadingFloats
			if leading > 0 {
				retryAfterFloats = lb.resultCanBreakAfter(&line, leading-1)
			}
			lb.rewindForRetry(&line, leading)
			retryOpportunity = &o
			if o.blockStart != passOpportunity.blockStart {
				blockOffset = o.blockStart - bfcBlockOrigin
			}
		}
		line.TextAlign = textAlign

		// CSS Text §9.7: text-align-last controls alignment of the last line
		// of a block, or any line immediately before a forced break.
		if line.IsLastLine || line.HasForcedBreak {
			switch textAlignLast {
			case "auto":
				if textAlign == "justify" {
					line.TextAlign = "start"
				}
			case "start", "end", "left", "right", "center", "justify":
				line.TextAlign = textAlignLast
			}
		}

		// effectiveWDM has the line's own direction, which can differ from
		// the block's under unicode-bidi: plaintext.
		effectiveWDM := wdm
		effectiveWDM.Dir = line.BaseDirection
		// The line box goes in the opportunity left once the line's floats
		// are positioned (the line breaker's final line_opportunity_,
		// UpdateLineOpportunity, inline/line_breaker.cc:3844-3857 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		finalOpportunity := passOpportunity
		if slices.ContainsFunc(line.Results, func(r InlineItemResult) bool { return r.PositionedFloat }) {
			finalOpportunity = opportunity
		}
		alignOpportunity := strategy.opportunityOf(finalOpportunity, wdm)
		lineInlineOffset := alignOpportunity.inlineStart - bfcInlineOrigin
		lineWidth := alignOpportunity.inlineSize()
		lineAvailableInline := lineWidth - lb.appliedTextIndent
		// The text-indent is at the line's own start edge, so it moves the
		// line only where that is the block's start edge too
		// (InlineLayoutAlgorithm::CreateLine, inline/
		// inline_layout_algorithm.cc:479-486 @ a9f50e52, :492-496 @
		// feb46ee8: it is in the line-left offset of an LTR line only).
		if line.BaseDirection == wdm.Dir {
			lineInlineOffset += lb.appliedTextIndent
		}
		// lineBoxInlineOffset is the inline offset in the block of the line
		// box, inlineSize wide, that text-align moves by offsetForTextAlign
		// (SetBfcLineOffset, the same lines). The line box lays out
		// line-left to line-right, so in an RTL block its inline offset is
		// from the other edge of the line's available width.
		lineBoxInlineOffset := func(offsetForTextAlign, inlineSize float64) float64 {
			if wdm.IsRTL() {
				return lineInlineOffset + lineAvailableInline - offsetForTextAlign - inlineSize
			}
			return lineInlineOffset + offsetForTextAlign
		}

		empty := lineHasOnlyOutOfFlow(&line, itemsData, wdm, lineSpace.PercentageResolutionInlineSize, inLineHeightQuirksMode)
		// A line with the outside marker makes a line box where it is the
		// block's last, and a root editable element has a line even if it is
		// empty (LineBreaker::NextLine, core/layout/inline/line_breaker.cc:
		// 951-954, :983-988 @ feb46ee808abee961e9321277b70b55697d3f8ad). In
		// no-quirks mode louis14 does not have this yet.
		if empty && quirk != nil {
			if quirk.outsideMarker != nil && line.IsLastLine {
				empty = false
			} else if html.IsRootEditableElement(bla.node.DOMNode) {
				empty = false
				quirk.hasLineEvenIfEmpty = true
			}
		}
		// An overflowing empty line is broken again as well, where something
		// comes after it to put on a line. Unlike Blink, one with an
		// out-of-flow box ahead of its floats stays, or the box would be on no
		// line.
		emptyAgain := empty && line.HasOverflow &&
			!slices.ContainsFunc(line.Results[:leading], func(r InlineItemResult) bool { return r.Item.Type == InlineItemOutOfFlow }) &&
			lb.hasContentAhead()

		// CSS 2.1 §9.5: a line that overflows beside floats is broken again
		// at the next opportunity, where it may have more room
		// (InlineLayoutAlgorithm::Layout, inline/inline_layout_algorithm.cc:
		// 1330-1361 @ a9f50e52, :1343-1374 @ feb46ee8). The opportunities
		// are those beside the floats that start the line, which Blink
		// positions first (PositionLeadingFloats); the line overflows the
		// room left by all the floats on it, as LineBreaker.
		// availableWidthToFit measures it. A float that starts the line and
		// did not fit at its top may reach into it: the line moves on from
		// an opportunity it is taller than, too (:1470-1477 @ feb46ee8).
		current := passOpportunity
		next := func() (lineOpportunity, bool) {
			return opportunities.next(leadingSpace, current)
		}
		if emptyAgain || !empty && len(line.Results) > 0 {
			if current.blockEnd == current.blockStart {
				current, _ = next()
				if current.blockStart != passOpportunity.blockStart ||
					// A line of a decided end stays in an opportunity too narrow
					// for it, whose edge can be that of a float further down.
					len(strategy.points) > 0 && current.inlineStart != finalOpportunity.inlineStart {
					// Blink breaks the line only now, in its first opportunity.
					strategy.isFirstUsed = false
					retry(current)
					continue
				}
			}
			if containerWraps && line.HasOverflow && current.inlineSize() < contentInlineSize {
				if o, ok := next(); ok {
					if lb.afterLeadingFloats {
						// In Blink the line is all of the floats before it, which
						// it can break after, and so the first one is created.
						strategy.didCreateLine()
					}
					retry(o)
					continue
				}
				// The last opportunity: "Just let the line to overflow in
				// that case."
			}
		}

		// CSS 2.1 §9.4.2: a line that holds no in-flow content is an empty
		// line. Its line box has the box fragments of the inline boxes on
		// it and nothing else, and it takes no space: it is no first line,
		// it has no baseline and what follows starts where it does
		// (LineInfo::IsEmptyLine; InlineLayoutAlgorithm::CreateLine returns
		// after CreateBoxFragments, inline/inline_layout_algorithm.cc:567-572
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :576-581 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		if empty {
			// Also where the line was broken again further down
			// (BlockLayoutAlgorithm::ComputeInflowPosition,
			// block_layout_algorithm.cc:2895-2898 @ a9f50e52, :2942-2945 @
			// feb46ee8).
			blockOffset = lineStartBlockOffset
			// The base items of a ruby without ruby-text are this line's
			// own (forEachLineItemResult); a column with ruby-text never
			// reaches here, as it makes lineHasOnlyOutOfFlow false.
			emptyLine := line
			emptyLine.Results = make([]InlineItemResult, 0, len(line.Results))
			forEachLineItemResult(line.Results, func(r *InlineItemResult) bool {
				emptyLine.Results = append(emptyLine.Results, *r)
				return true
			})
			if quirk != nil {
				ReorderLineVisual(emptyLine.Results, line.BaseDirection.level())
			}
			lineFragment, _, _, lineOffsetForTextAlign, _ := createLineBoxEx(
				itemsData, &emptyLine, effectiveWDM, lineAvailableInline, fonts, wdm.UsesCentralBaselineWithStyle(bla.style), quirk,
				bla.containerBuilder.ChildAvailableSize(), bla.style, openInlineStack, nil, isFirstLine, atomicInlineContainers, nil, true, textOffsets,
			)
			lineBoxInlineSize := ToLogicalSize(geomSizeToOld(lineFragment.Size), wdm.WM).InlineSize
			lineOffset := LogicalOffset{InlineOffset: lineBoxInlineOffset(lineOffsetForTextAlign, lineBoxInlineSize), BlockOffset: blockOffset}
			// position is how far the item is from the line-left edge of the line
			// box. Only under the line-height quirk does an item of an empty line
			// have an inline size, a margin.
			position := 0.0
			for i := range emptyLine.Results {
				r := &emptyLine.Results[i]
				if r.Item.Type == InlineItemOutOfFlow && r.Item.LayoutNode != nil {
					// A block-level box is at the block's inline start, wherever
					// text-align puts the line.
					offset := 0.0
					if r.Item.Style != nil && r.Item.Style.IsOriginalDisplayInlineType() {
						offset = lineBoxInlineOffset(lineOffsetForTextAlign+position, 0)
					}
					bla.containerBuilder.AddOutOfFlowCandidate(inlineOOFCandidate(
						r.Item, wdm, offset, blockOffset, positionedInlineMap[r.Item],
					))
				} else if r.Item.Type == InlineItemFloat {
					if pf, ok := pendingFloats[r.Item]; ok {
						exclusionSpace, _ = placeFloat(pf, bfcBlockOrigin+blockOffset, exclusionSpace)
						delete(pendingFloats, r.Item)
					}
				}
				if quirk != nil {
					position += r.InlineSize
				}
			}
			// Blink keeps the line box of every empty line
			// (InlineLayoutAlgorithm::Layout,
			// core/layout/inline/inline_layout_algorithm.cc:1500-1505 @
			// feb46ee808abee961e9321277b70b55697d3f8ad; :1487-1492 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			bla.containerBuilder.AddChild(lineFragment, lineOffset)
			strategy.didCreateLine()
			// An empty line does not count for a line clamp
			// (InlineLayoutAlgorithm::Layout, inline/inline_layout_algorithm.cc:
			// 1517-1532 @ feb46ee808abee961e9321277b70b55697d3f8ad).
			bla.lineClamp.saveClampedOffset(blockOffset)
			// An overflowing line that is not broken again takes no space:
			// the next line must still see how the line before it ended
			// (text-indent's each-line and hanging). One that was broken again
			// and is still here is at the last opportunity, and counts as the
			// line before the next one.
			if line.HasOverflow && !emptyAgain {
				lb.keepPreviousForcedBreak()
			}
			continue
		}

		// CSS Pseudo-Elements §3: Apply ::first-line styles to items on the
		// first formatted line. We override item styles after line breaking so
		// that color, text-decoration, background, etc. take effect at paint
		// time. Font properties that affect WHERE the line breaks (font-size,
		// letter-spacing, word-spacing) were already fed into the breaker above
		// via lb.useFirstLineStyle (WI-1), so the break position and the paint
		// metrics agree on the first-line font. The line's height, which can
		// send it below floats, is the first line's too: Blink's line has
		// these styles from the start (LineBreaker::use_first_line_style_,
		// core/layout/inline/line_breaker.cc:481-485 @ a9f50e52, :487-491 @
		// feb46ee8).
		isFirstLineForBox := isFirstLine && bla.node.FirstLineStyle != nil
		if isFirstLineForBox {
			applyFirstLineStyles(&line, bla.node.FirstLineStyle, bla.style, openInlineStack, fonts)
		}

		if len(line.Results) > 0 {
			if applyTextFit && !bla.isMeasuringTextFit {
				LineFitter{bla.style.GetTextFit(), itemsData, &line, alignOpportunity.inlineSize(), lb.appliedTextIndent}.Fit(perBlockScale)
			}
			if !math.IsInf(current.blockEnd, 1) {
				lineStyle := bla.style
				if isFirstLine && bla.node.FirstLineStyle != nil {
					lineStyle = mergeFirstLineStyle(bla.style, bla.node.FirstLineStyle, fonts)
				}
				centralBaseline := wdm.UsesCentralBaselineWithStyle(bla.style)
				ascent, descent, baselineShifts := computeLineMetricsEx(&line, wdm, fonts, centralBaseline, quirk, lineStyle, openInlineStack, bla.containerBuilder.ChildAvailableSize().InlineSize)
				// "Also include the ruby annotations so that they don't
				// intersect with any floats" (:1399-1420 @ a9f50e52,
				// :1412-1433 @ feb46ee8).
				growLineForAnnotations(&line, wdm, fonts, centralBaseline, quirk, baselineShifts, &ascent, &descent)
				if layoutunit.FromFloat64Round(ascent+descent).Float64() > layoutunit.FromFloat64Round(current.blockEnd-current.blockStart).Float64() {
					if o, ok := next(); ok {
						retry(o)
						continue
					}
				}
			}
		}

		// Save isFirstLine before mutation so we can forward it to
		// createLineBoxEx (which uses it to stamp multi-line block
		// decorating-box metadata per CSS Text Decor 4 §3.6).
		isFirstLineForCreate := isFirstLine
		isFirstLine = false
		strategy.didCreateLine()

		// Collect out-of-flow candidates from inline items on this line.
		// The floats on the line were positioned by the line breaker, or
		// pushed after the line (positioned below, once its height is known).
		inlinePos := 0.0
		// floatsAfterLine are the floats pushed after this line, positioned
		// at its block-end once its height is known.
		var floatsAfterLine []*pendingFloat
		// The line's OOF candidates are added once the line box is built:
		// they wait for its block offset (an outside list marker can push
		// the line down) and block size (moveToLineBoxBlockEdge), so their
		// block offsets are queued relative to the line. Block-level abspos
		// children that appear AFTER in-flow content on this line sit on
		// the next line, at the line box's block-end; those BEFORE any
		// in-flow content at its block-start. Mirrors Blink's
		// InlineLayoutAlgorithm::PlaceOutOfFlowObjects
		// (inline_layout_algorithm.cc:760-855 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		var queuedLineOOF, blockLevelOOFOnLine []OutOfFlowCandidate
		lineRelative := func(c OutOfFlowCandidate) OutOfFlowCandidate {
			c.StaticPosition.Offset.BlockOffset -= blockOffset
			return c
		}
		addLineOOF := func(c OutOfFlowCandidate) { queuedLineOOF = append(queuedLineOOF, lineRelative(c)) }
		// The OOF candidates' static positions follow the line's visual order
		// (after bidi reordering), walked from the line's start side: the
		// inline offset is the extent of the items before an OOF, and a
		// block-level OOF goes to the next line only after inline content.
		// Blink places them after reordering, walking visually and, for an
		// RTL line, again in reverse (PlaceOutOfFlowObjects,
		// inline_layout_algorithm.cc:760-855 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		//
		// The line's last item in logical order: a <br> ending the line
		// adds any clearance after it (addAnyClearanceAfterLine).
		var lastLogicalItem *InlineItem
		if n := len(line.Results); n > 0 {
			lastLogicalItem = line.Results[n-1].Item
		}
		// The inline-box tags that count as content before a block-level
		// OOF, taken in logical order before reordering: an open tag with an
		// inline-start margin, border or padding, and a box empty on the line
		// (its close tag right after its open tag). An empirical rule matching
		// Chrome 157 (TestOOFBlockLevelAfterInlineBoxTags), not yet traced to
		// Blink: LOU-1066. Under the line-height quirk it is Blink's rule: an
		// open tag that is not empty (InlineLayoutStateStack::OnOpenTag,
		// core/layout/inline/inline_box_state.cc:374-377 @
		// feb46ee808abee961e9321277b70b55697d3f8ad), and a box empty on the line.
		var inflowTags map[*InlineItem]bool
		for i, r := range line.Results {
			if !r.isInlineBoxTag() {
				continue
			}
			hasEdge := r.InlineSize != 0
			if quirk != nil {
				hasEdge = r.Item.Type == InlineItemOpenTag && !isEmptyTagItem(r.Item, wdm.WM, lineSpace.PercentageResolutionInlineSize)
			}
			isEmptyBox := r.Item.Type == InlineItemCloseTag && i > 0 && line.Results[i-1].Item.Type == InlineItemOpenTag
			if hasEdge || isEmptyBox {
				if inflowTags == nil {
					inflowTags = map[*InlineItem]bool{}
				}
				inflowTags[r.Item] = true
			}
		}
		// The line is justified in logical order (InlineLayoutAlgorithm::
		// ApplyTextAlign, inline/inline_layout_algorithm.cc:949-976 @
		// feb46ee808abee961e9321277b70b55697d3f8ad), and then its ruby
		// columns are placed.
		if line.TextAlign == "justify" {
			space := lineAvailableInline - line.widthForAlignment()
			_, line.isJustified = ApplyJustification(space, JustificationTargetNormal, &line, itemsData.TextContent)
		}
		if len(line.RubyColumns) > 0 {
			line.alignRubyColumns(itemsData.TextContent, textAlign, itemsData.isBidiEnabled(), lineWidth)
		}
		// Reorder line results from logical to visual order (UAX#9 L2)
		// before positioning. Mirrors Blink's BidiReorder step in
		// InlineLayoutAlgorithm::CreateLine.
		ReorderLineVisual(line.Results, line.BaseDirection.level())
		line.reorderRubyBases()
		expandRubyBases(line.Results)
		// In visual order, as PlaceFloatingObjects goes through line_box after
		// BidiReorder: right to left, the last float pushed is placed first
		// (inline/inline_layout_algorithm.cc:875-886 @ a9f50e52, :886-897 @
		// feb46ee8).
		for _, r := range line.Results {
			if r.Item.Type != InlineItemFloat {
				continue
			}
			// The line breaker positioned the floats that fit
			// (LineBreaker.handleFloat); those it pushed after the
			// line are positioned at its block-end below.
			if pf, ok := pendingFloats[r.Item]; ok && !r.PositionedFloat && r.HasUnpositionedFloats {
				floatsAfterLine = append(floatsAfterLine, pf)
			}
		}
		hasInflowOnLine := false
		for i := range line.Results {
			r := line.Results[i]
			if line.BaseDirection == DirectionRTL {
				r = line.Results[len(line.Results)-1-i]
			}
			// CSS Ruby: an OOF descendant of a ruby element is collected into the
			// column's base/annotation sub-LineInfo, not the outer line.Results, so
			// surface it here (with its inline CB from positionedInlineMap) before
			// the column advances the inline cursor below — otherwise it is dropped.
			if r.RubyColumn != nil {
				surfaceRubyColumnOOFCandidates(r.RubyColumn, wdm, inlinePos+r.RubyColumn.lineLeftMargin(line.BaseDirection), blockOffset, positionedInlineMap, addLineOOF)
			}
			if r.Item.Type == InlineItemOutOfFlow && r.Item.LayoutNode != nil {
				oofStyle := r.Item.Style
				inlineLevel := oofStyle != nil && oofStyle.IsOriginalDisplayInlineType()
				if inlineLevel {
					addLineOOF(inlineOOFCandidate(r.Item, wdm, inlinePos, blockOffset, positionedInlineMap[r.Item]))
				} else if !hasInflowOnLine {
					// No in-flow content precedes this block-level OOF on the line:
					// its block-flow position starts at the current block cursor.
					addLineOOF(inlineOOFCandidate(r.Item, wdm, 0, blockOffset, positionedInlineMap[r.Item]))
				} else {
					blockLevelOOFOnLine = append(blockLevelOOFOnLine, lineRelative(inlineOOFCandidate(
						r.Item, wdm, 0, blockOffset, positionedInlineMap[r.Item],
					)))
				}
			} else if inflowTags[r.Item] || (r.Item.Type != InlineItemOpenTag && r.Item.Type != InlineItemCloseTag && r.Item.Type != InlineItemFloat) {
				// An item with an in-flow fragment (not a float) means a
				// block-level OOF after it captures its static position at the
				// line's block-end (LogicalLineItem::HasInFlowFragment,
				// logical_line_item.h:162-166 @
				// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); an inline box's
				// tag counts only as inflowTags says (empirical).
				hasInflowOnLine = true
			}
			inlinePos += r.textFitScale.apply(r.InlineSize)
		}
		// Determine if the line uses central baseline. This depends on the
		// container's writing mode and text-orientation. text-orientation:
		// sideways causes vertical modes to use alphabetic baseline.
		centralBaseline := wdm.UsesCentralBaselineWithStyle(bla.style)
		// The available size inline-level relative offsets resolve against:
		// the inline formatting context's, the block's child available size
		// (ComputeRelativeOffsetForInline reads space.AvailableSize,
		// relative_utils.cc:100-124 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
		// as for a float or block-in-inline (adoptIntoInlineBoxes).
		relativeAvailableSize := bla.containerBuilder.ChildAvailableSize()
		// createLineBoxEx gives the first line's root inline box the
		// ::first-line style, so the line's strut and what is aligned to it
		// take the first line's font and line-height: a larger one grows the
		// line (WPT first-line-line-height-001) and a smaller one shrinks it
		// (-002, whose reference gives the first line a block of its own).
		// See InlineLayoutStateStack.OnBeginPlaceItems. The line's text items
		// carry the ::first-line styles via their per-result EffectiveStyle
		// (set by applyFirstLineStyles).
		var firstLineBgStyle *css.Style
		if isFirstLineForBox {
			firstLineBgStyle = bla.node.FirstLineStyle
		}
		// GetLineClampState (inline/inline_layout_algorithm.cc:353-376 @
		// feb46ee808abee961e9321277b70b55697d3f8ad, :336-359 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and what CreateLine does by
		// it (:446-467 @ feb46ee8). The last line before a line clamp gets an
		// ellipsis (kLineClampEllipsis). So does one in a block that truncates
		// overflowing text (kTextOverflowEllipsis) if, without the spaces that
		// hang, it overflows its opportunity (LineInfo::HasOverflow,
		// inline/line_info.h:176-177 @ feb46ee8, :182-183 @ a9f50e52).
		var truncator *LineTruncator
		isLastBeforeClamp := bla.lineClamp.isAtClampPoint()
		if isLastBeforeClamp || shouldTruncateOverflowingText &&
			line.Width-line.nonOverflowingHangWidth() > lineAvailableInline+offsetToFitEpsilon {
			truncator = NewLineTruncator(mergeFirstLineStyle(bla.style, firstLineBgStyle, fonts), lineAvailableInline, line.BaseDirection, fonts)
			truncator.isEllipsisCausedByLineClamp = isLastBeforeClamp
		}
		lineFragment, lineHeight, lineAscent, lineOffsetForTextAlign, lineOOFCandidates := createLineBoxEx(
			itemsData, &line, effectiveWDM, lineAvailableInline, fonts, centralBaseline, quirk, relativeAvailableSize, bla.style, openInlineStack, firstLineBgStyle, isFirstLineForCreate, atomicInlineContainers, truncator, false, textOffsets,
		)
		clearanceAfterLine, lineStatus := addAnyClearanceAfterLine(
			lb.space, lastLogicalItem, bfcBlockOrigin+blockOffset+lineHeight)
		// The break-between value and container separation of a break
		// before this line (BreakBeforeChildIfNeeded's inputs, below). A
		// line pushed down by floats is separated from the container
		// (Blink HandleInflow, block_layout_algorithm.cc:2616-2626 @
		// a9f50e522efa). Not ported: the container's own IsPushedByFloats
		// exception (louis14 has no builder flag).
		breakBetween := CalculateBreakBetweenValue(inlineChild, nil, bla.containerBuilder)
		hasContainerSeparation := hasBreakOpportunityBeforeNextChild || blockOffset > lineStartBlockOffset

		// A forced break between the previous in-flow child (a
		// block-in-inline, whose break-after the builder holds) and this
		// line breaks before the line, given container separation. Mirrors
		// BreakBeforeChildIfNeeded's forced-break branch for an inline child
		// (block_layout_algorithm.cc:3144-3170 with
		// CalculateBreakBetweenValue, fragmentation_utils.cc:133-136 @
		// a9f50e522efa).
		if bla.space.HasBlockFragmentation && hasBreakOpportunityBeforeNextChild &&
			IsForcedBreakValue(bla.space, breakBetween) {
			breakBeforeLine(createInlineBreakToken(inlineNode, lineStartIdx, lineStartTextOffset))
			inlineBreakToken.IsForcedBreak = true
			break
		}

		// Block fragmentation: check if this line fits in the current fragmentainer.
		// Mirrors Blink's BlockLayoutAlgorithm::BreakBeforeChildIfNeeded for a
		// line box child (block_layout_algorithm.cc:3144-3289 @ a9f50e522efa).
		// Only check when we have a real (non-indefinite) fragmentainer block-size and
		// this is NOT the initial balancing pass (which runs unconstrained to measure
		// total content height).
		//
		// The line aborted (a <br> needing clearance past the
		// fragmentainer): there is no fragment to move past, so break
		// before it, without considering orphans and widows, and retry it
		// in the next fragmentainer. Mirrors BlockLayoutAlgorithm::
		// BreakBeforeChildIfNeeded for a non-success line result
		// (block_layout_algorithm.cc:3176-3181, :3187-3204, :3279-3289) with
		// MovePastBreakpoint's abort branch (fragmentation_utils.cc:
		// 1077-1084) and CalculateSpaceShortage's indefinite shortage for
		// an aborted result (:1037-1040) @ a9f50e522efa; AttemptSoftBreak
		// always succeeds here (see breakBeforeLine).
		if lineStatus != LayoutResultSuccess {
			bla.containerBuilder.SetBreakAppeal(CalculateBreakAppealBeforeWithStatus(
				bla.space, lineStatus, breakBetween, hasContainerSeparation,
				IsBreakableAtStartOfResumedContainerWithFirstForNode(bla.space, lineFragment.IsFirstForNode())))
			breakBeforeLine(createInlineBreakToken(inlineNode, lineStartIdx, lineStartTextOffset))
			break
		}

		if bla.space.HasKnownFragmentainerBlockSize() {
			// blockOffset is content-relative: measure the boundary and the
			// "no progress yet" guard from the content edge's fragmentainer
			// offset, so the container's own block-start border/padding both
			// consumes fragmentainer space and counts as progress on a first
			// fragment (and, being cleared on a continuation, does not). Blink
			// reaches BreakBeforeChildIfNeeded for line boxes through
			// FinishInflow (block_layout_algorithm.cc:2634 @ a9f50e522efa)
			// with the same content-edge origin as block children
			// (FragmentainerOffsetAtBfc + bfc_block_offset, :3156-3158); the
			// guard is MovePastBreakpoint's refuse_break_before, space_left >=
			// fragmentainer_block_size (fragmentation_utils.cc:1169-1171).
			fragEnd := bla.fragmentainerCapacityForChildren() - bla.fragmentainerOffsetForChildren
			// shortage is how much more space would let this line fit here.
			shortage := blockOffset + lineHeight - fragEnd
			if shortage > 0 && bla.fragmentainerOffsetForChildren+blockOffset > 0 {
				// This line overflows: MovePastBreakpoint failed. Before
				// breaking, honor orphans and widows (or detect violations);
				// breakBeforeLine reports whether to break before this line
				// or to keep laying out lines past the fragmentainer end.
				// Per Blink: shortage is the minimum additional space needed
				// to fit the overflowing line (per-break-point), not the
				// cumulative overflow across all fragmentainers.
				// The appeal of breaking before this line: last resort
				// without container separation, so the parent prefers a
				// break before this block when it has one. Blink
				// BreakBeforeChildIfNeeded → CalculateBreakAppealBefore,
				// whose break-between for an inline child is the joined
				// value (fragmentation_utils.cc:133-136, :235-266), recorded
				// by BreakBeforeChild (:944-1014) @ a9f50e522efa. A line
				// carries no break-before of its own; a block-in-inline's
				// arrives through the builder's previous break-after.
				appealBefore := CalculateBreakAppealBeforeWithStatus(
					bla.space, LayoutResultSuccess, breakBetween, hasContainerSeparation,
					IsBreakableAtStartOfResumedContainerWithFirstForNode(bla.space, lineFragment.IsFirstForNode()))
				if bla.breakBeforeLine(&appealBefore, shortage) {
					bla.containerBuilder.SetBreakAppeal(appealBefore)
					// Breaking before the line reports how much more
					// space it needed (BreakBeforeChild →
					// PropagateSpaceShortage, fragmentation_utils.cc:
					// 944-968 @ a9f50e522efa).
					if bla.space.BlockFragmentationType == FragmentColumn {
						bla.containerBuilder.PropagateSpaceShortage(shortage)
					}
					breakBeforeLine(createInlineBreakToken(inlineNode, lineStartIdx, lineStartTextOffset))
					break
				}
			} else if shortage > 0 && bla.space.BlockFragmentationType == FragmentColumn {
				// A line that does not fit is moved past anyway when breaking
				// before it would make no progress (the first line in the
				// fragmentainer). Report the space shortage so column balancing
				// can stretch to fit the unbreakable line. Mirrors
				// MovePastBreakpoint's move-past branch → PropagateSpaceShortage
				// (fragmentation_utils.cc:1232-1243, :995-1014 @ a9f50e522efa),
				// reached for line boxes through BlockLayoutAlgorithm::
				// BreakBeforeChildIfNeeded (block_layout_algorithm.cc:3178-3181).
				bla.containerBuilder.PropagateSpaceShortage(shortage)
			}
		}

		// The first line box claims a pending outside list marker; a marker
		// taller than the line pushes the line, and so every later line,
		// down. Placed after the line's break check and before it is added,
		// as Blink's PositionOrPropagateListMarker adjusts the line's
		// offset after BreakBeforeChildIfNeeded (block_layout_algorithm.cc:
		// 2634, :2720-2724 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if firstLineAscent < 0 {
			var contentPush float64
			if lineAscent > 0 {
				contentPush = bla.placeListMarkerAtFirstLine(lineAscent, blockOffset)
				blockOffset += contentPush
			}
			firstLineAscent = lineAscent + contentPush
		}
		// Track the first and last lines' baseline offsets from the content
		// area start: the block offset of the line + the line's ascent.
		// Every line box with content gives one, even at 0
		// (PropagateBaselineFromLineBox, block_layout_algorithm.cc:3700-3730
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, skips only empty line
		// boxes, which do not reach here, and lines past a line clamp: the
		// caller drops both offsets where all of the lines are).
		if !hasLineBaseline {
			firstBaselineOffset = blockOffset + lineAscent
		}
		if !bla.lineClamp.isPastClampPoint() {
			lastBaselineOffset = blockOffset + lineAscent
		}
		hasLineBaseline = true

		// text-align moves the line box.
		lineBoxInlineSize := ToLogicalSize(geomSizeToOld(lineFragment.Size), wdm.WM).InlineSize
		if applyTextFit && bla.isMeasuringTextFit {
			bla.textFitMeasure.addLine(itemsData, &line, lineBoxInlineSize, contentInlineSize)
		}
		lineOffset := LogicalOffset{
			InlineOffset: lineBoxInlineOffset(lineOffsetForTextAlign, lineBoxInlineSize),
			BlockOffset:  blockOffset,
		}
		// The line is kept: its floats go in with it, before it.
		bla.commitLineFloats(context, bfcBlockOrigin, bfcInlineOrigin)
		bla.containerBuilder.AddChild(lineFragment, lineOffset)
		if bla.space.HasBlockFragmentation {
			// Count the line for orphans / widows; an empty one is not
			// counted and does not reach here.
			// Mirrors FragmentBuilder::PropagateFromFragment
			// (fragment_builder.cc:487-492 @ a9f50e522efa).
			bla.containerBuilder.SetLineCount(bla.containerBuilder.LineCount() + 1)
		}
		// Blink AddResult → PropagateBreakInfo (box_fragment_builder.cc:
		// 227-229, :479-489 @ a9f50e522efa): a line box records no
		// BlockSizeForFragmentation, so it contributes its own block-size
		// (fragmentation_utils.cc:1545-1583), not its glyphs' overhang.
		bla.containerBuilder.PropagateChildBlockSizeForFragmentation(&LayoutResult{Fragment: lineFragment}, lineOffset)
		if bla.space.HasBlockFragmentation && !hasBreakOpportunityBeforeNextChild {
			hasBreakOpportunityBeforeNextChild = HasBreakOpportunityBeforeNextChild(wdm, lineFragment, nil)
		}

		for _, c := range queuedLineOOF {
			// An inline-level one is as far from the line box's start as
			// what comes before it on the line, a block-level one at the
			// block's own start.
			if style := c.Node.Style(); style != nil && style.IsOriginalDisplayInlineType() {
				offset := c.StaticPosition.Offset.InlineOffset
				if line.BaseDirection != wdm.Dir {
					offset = lineBoxInlineSize - offset
				}
				c.StaticPosition.Offset.InlineOffset = lineOffset.InlineOffset + offset
			}
			c.StaticPosition.Offset.BlockOffset += blockOffset
			bla.containerBuilder.AddOutOfFlowCandidate(moveToLineBoxBlockEdge(c, lineHeight))
		}

		// Propagate OOF candidates collected from atomic inline children
		// (e.g. abs-pos descendants of inline-blocks) to the parent block.
		// Adjust static positions by the line's offset within the block.
		for _, cand := range lineOOFCandidates {
			adj := cand
			adj.StaticPosition.Offset.InlineOffset += lineInlineOffset
			adj.StaticPosition.Offset.BlockOffset += blockOffset
			bla.containerBuilder.AddOutOfFlowCandidate(adj)
		}

		// Block-level OOF candidates after in-flow content: at the line
		// box's block-end, as if they had started a block-flow line below.
		for _, c := range blockLevelOOFOnLine {
			c.StaticPosition.Offset.BlockOffset += blockOffset + lineHeight
			bla.containerBuilder.AddOutOfFlowCandidate(moveToLineBoxBlockEdge(c, lineHeight))
		}

		// During the initial column-balancing pass, a line box is an
		// unbreakable piece of content: line boxes are monolithic
		// (PhysicalFragment::IsMonolithic, physical_fragment.cc:586-596 @
		// a9f50e522efa; a block-in-inline is the block's own in-flow child
		// here, never inside a line), so
		// ShouldAvoidBreakInside holds and BreakBeforeChildIfNeeded floors
		// the column block-size at the line's block-size
		// (fragmentation_utils.cc:1110-1118, CalculateUnbreakableBlockSize
		// :979-992). During that pass the fragmentainer block-offset is
		// never negative, so the unbreakable size is the line's own.
		if bla.space.IsInitialColumnBalancingPass {
			bla.containerBuilder.PropagateTallestUnbreakableBlockSize(lineHeight)
		}

		// A <br> clear's clearance goes after the line, pushing what follows
		// (and the container's block-end) past the floats. Blink
		// ComputeInflowPosition (block_layout_algorithm.cc:2955-2980 @
		// a9f50e522efa); louis14 folds annotation overflow into lineHeight,
		// so there is no AnnotationOverflow to take the max with.
		// Floats pushed after the line start at its block-end
		// (InlineLayoutAlgorithm::PlaceFloatingObjects,
		// inline/inline_layout_algorithm.cc:864-886 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		for _, pf := range floatsAfterLine {
			exclusionSpace, _ = placeFloat(pf, bfcBlockOrigin+blockOffset+lineHeight, exclusionSpace)
			delete(pendingFloats, pf.item)
		}

		blockOffset += lineHeight + clearanceAfterLine
		lineStartBlockOffset = blockOffset
		bla.lineClamp.updateAfterLine(blockOffset)
	}
	// Floats of the last iteration that broke no line (a line of
	// out-of-flow content only, the end of the content) are kept.
	bla.commitLineFloats(context, bfcBlockOrigin, bfcInlineOrigin)

	return blockOffset, exclusionSpace, firstBaselineOffset, lastBaselineOffset, hasLineBaseline, inlineBreakToken
}

// addAnyClearanceAfterLine returns the clearance to add after a line laid
// out in lineSpace (whose exclusion space is the one at the line), whose
// last item (in logical order) is lastItem and whose block-end is at BFC
// block offset lineBfcBlockEnd: a <br> with clear pushes what follows past
// the floats it clears. The status is LayoutResultOutOfFragmentainerSpace
// when, under block fragmentation, that clearance has to go past a float
// continuing in the next fragmentainer; the line then breaks before.
// Mirrors Blink's InlineLayoutAlgorithm::AddAnyClearanceAfterLine
// (inline/inline_layout_algorithm.cc:1021-1065 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose false return aborts the
// line with kOutOfFragmentainerSpace (:1501-1503). Not ported: the
// text-box-trim TrimBlockEndBy adjustment of the line's content size.
func addAnyClearanceAfterLine(
	lineSpace ConstraintSpace, lastItem *InlineItem, lineBfcBlockEnd float64,
) (clearanceAfterLine float64, status EStatus) {
	if !isBRItem(lastItem) {
		return 0, LayoutResultSuccess
	}
	// Clearance only ever moves the offset down (Blink AdjustToClearance).
	cleared := lineSpace.ExclusionSpace.ClearanceOffset(lastItem.Style.Clear(lineSpace.Direction()),
		layoutunit.FromFloat64Round(lineBfcBlockEnd), lineSpace.WritingDirection).Float64()
	clearanceAfterLine = max(cleared-lineBfcBlockEnd, 0)
	if brNeedsClearancePastFragmentainer(lineSpace, lastItem) {
		return clearanceAfterLine, LayoutResultOutOfFragmentainerSpace
	}
	return clearanceAfterLine, LayoutResultSuccess
}

// newInlineUnpositionedFloat returns the UnpositionedFloat for a float of
// this block's inline formatting context, with its origin at the line's
// BFC block offset originBfcBlockOffset. Its available and percentage
// sizes are those of the space the block gives its inline content
// (newLineSpace at the content inline size), as LineBreaker::HandleFloat
// takes the line's AvailableSize() and PercentageResolutionSize()
// (inline/line_breaker.cc:3787-3796 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's
// ReplacedChildPercentageResolutionSize for a replaced float is not
// distinguished: louis14's line space has no separate replaced size.
// sizes is inlineFloatSizes' result.
func (bla *BlockLayoutAlgorithm) newInlineUnpositionedFloat(
	node *LayoutInputNode,
	token *BlockBreakToken,
	sizes inlineFloatSpaceSizes,
	originBfcBlockOffset, bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize float64,
) *UnpositionedFloat {
	return bla.newUnpositionedFloat(node, token, sizes.available, sizes.percentage,
		bfcInlineOrigin, originBfcBlockOffset, bfcBlockOrigin, bfcContainerInlineSize)
}

// inlineFloatSpaceSizes are the available and percentage sizes of the space
// the block gives its inline content, which its inline floats take.
type inlineFloatSpaceSizes struct {
	available, percentage LogicalSize
}

// inlineFloatSizes computes inlineFloatSpaceSizes once for a block's inline
// floats: newLineSpace at the content inline size (Blink's child available
// inline size, not the line's available width).
func (bla *BlockLayoutAlgorithm) inlineFloatSizes(contentInlineSize float64) inlineFloatSpaceSizes {
	lineSpace := bla.newLineSpace(contentInlineSize, nil)
	return inlineFloatSpaceSizes{
		available:  geomLogicalToOld(lineSpace.AvailableSize),
		percentage: geomLogicalToOld(lineSpace.PercentageResolutionSize),
	}
}

// placeInlineFloat positions a float of this block's inline formatting
// context through PositionFloat into the exclusion space, and keeps it in
// context for its line: commitLineFloats adds it to the block once the line
// is kept. Returns the new exclusion-space pointer and whether the float
// was placed (it was not when it broke before). Mirrors the
// positioning half of LineBreaker::HandleFloat and InlineLayoutAlgorithm::
// PlaceFloatingObjects (inline/line_breaker.cc:3815-3839, inline/
// inline_layout_algorithm.cc:875-903 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (bla *BlockLayoutAlgorithm) placeInlineFloat(
	item *InlineItem,
	itemIndex int,
	uf *UnpositionedFloat,
	es *ExclusionSpace,
	bfcBlockOrigin, bfcInlineOrigin float64,
	context *InlineChildLayoutContext,
) (*ExclusionSpace, bool) {
	positioned := PositionFloat(uf, &es)
	context.lineFloats = append(context.lineFloats, lineFloat{
		node:       uf.Node,
		start:      InlineItemTextIndex{ItemIndex: itemIndex, TextOffset: item.StartOffset},
		positioned: positioned,
	})
	return es, positioned.BreakBeforeToken == nil
}

// lastFloatBlockStart is the lowest block start of the floats in es, above
// which no later float goes, or -Inf without one
// (ExclusionSpace::LastFloatBlockStart, core/layout/exclusions/
// exclusion_space.h:195 @ a9f50e52; kept by Add, exclusion_space.cc:314-315 @
// a9f50e52, :332-333 @ feb46ee8).
func lastFloatBlockStart(es *ExclusionSpace) float64 {
	start := math.Inf(-1)
	if es != nil {
		for _, e := range es.exclusions {
			if !e.IsInitialLetter {
				start = max(start, e.BlockOffset)
			}
		}
	}
	return start
}

// commitLineFloats adds the floats positioned for the kept line to the
// block; a float that breaks before or inside leaves in context its break
// token wrapped in an inline break token at its item, to resume there in a
// parallel flow (InlineBreakToken::CreateForParallelBlockFlow, from
// LineBreaker::HandleFloat, inline/line_breaker.cc:3815-3839 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (bla *BlockLayoutAlgorithm) commitLineFloats(context *InlineChildLayoutContext, bfcBlockOrigin, bfcInlineOrigin float64) {
	for _, f := range context.lineFloats {
		item := bla.inlineItemsCache.data.Items[f.start.ItemIndex]
		if token := bla.commitPositionedFloat(f.node, item, f.positioned, bfcBlockOrigin, bfcInlineOrigin); token != nil {
			context.PropagateParallelFlowBreakToken(CreateInlineBreakTokenForParallelBlockFlow(bla.node, f.start, token))
		}
	}
	context.lineFloats = context.lineFloats[:0]
}

// resumeInlineFloats resumes, first in this fragment, each float of this
// block's inline formatting context that broke before or inside in the
// previous fragmentainer, in its parallel flow at bfcBlockOffset. Mirrors
// LineBreaker::NextLine on an IsInParallelBlockFlow break token, which
// handles the float with its break token on an empty line (inline/
// line_breaker.cc:893-912 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (bla *BlockLayoutAlgorithm) resumeInlineFloats(
	wdm WritingDirectionMode,
	contentInlineSize float64,
	es *ExclusionSpace,
	bfcBlockOffset, bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize float64,
	context *InlineChildLayoutContext,
) *ExclusionSpace {
	incoming := bla.space.BreakToken
	if incoming == nil || len(incoming.ChildBreakTokens) == 0 {
		return es
	}
	itemsData, _ := bla.prepareInlineItems(wdm)
	var floatSizes *inlineFloatSpaceSizes
	for _, t := range incoming.ChildBreakTokens {
		// A float continuation is an inline break token in a parallel
		// block flow, at the float's item.
		ibt, ok := t.(*InlineBreakToken)
		if !ok || !ibt.IsInParallelBlockFlow || ibt.Node != bla.node {
			continue
		}
		idx := ibt.Start.ItemIndex
		tok := ibt.GetBlockBreakToken()
		if idx < 0 || idx >= len(itemsData.Items) || tok == nil ||
			itemsData.Items[idx].Type != InlineItemFloat || itemsData.Items[idx].LayoutNode != tok.Node {
			continue
		}
		if es == nil {
			es = &ExclusionSpace{}
		}
		if floatSizes == nil {
			sizes := bla.inlineFloatSizes(contentInlineSize)
			floatSizes = &sizes
		}
		uf := bla.newInlineUnpositionedFloat(tok.Node, tok, *floatSizes, bfcBlockOffset,
			bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize)
		es, _ = bla.placeInlineFloat(itemsData.Items[idx], idx, uf, es, bfcBlockOrigin, bfcInlineOrigin, context)
	}
	// The resumed floats belong to no line.
	bla.commitLineFloats(context, bfcBlockOrigin, bfcInlineOrigin)
	return es
}

// inlineItems is the prepared inline formatting context of a
// BlockLayoutAlgorithm: collected once per layout and shared by every run of
// lines and block-in-inline child (Blink keeps it on the InlineNode,
// InlineNode::ItemsData), with what the runs and wrappers derive from the
// whole item list, so none of them rescans it (LOU-510).
type inlineItems struct {
	data    *InlineItemsData
	baseDir Direction

	// positionedInlineMap and atomicInlineContainers: BuildPositionedInlineMap
	// over all items (an item's entry depends only on the items before it).
	positionedInlineMap    map[*InlineItem]*html.Node
	atomicInlineContainers map[*InlineItem]AtomicInlineContainers
	// blockInInline maps each block-in-inline wrapper to its item index.
	blockInInline map[*LayoutInputNode]int
	// textOffsets gives where each item of a text node starts in its text.
	textOffsets nodeTextOffsets
	// boxFragmentItems are the open tags of the boxes that create a box
	// fragment, found on first use (newLineHeightQuirk).
	boxFragmentItems map[*InlineItem]bool

	// floats are the measured floats (inlineFloats, built on first use).
	floats              map[*InlineItem]*pendingFloat
	initialLetterAdjust float64
}

// pendingFloat is a float of the inline formatting context, measured (laid
// out without fragmentation) for its inline-size; positioning lays it out
// again with the fragmentainer when fragmented (LineBreaker::HandleFloat's
// UnpositionedFloat and ComputeMarginBoxInlineSizeForUnpositionedFloat,
// inline/line_breaker.cc:3787-3800, :3673-3684 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type pendingFloat struct {
	item                *InlineItem
	itemIndex           int
	unpositioned        *UnpositionedFloat
	marginBoxInlineSize float64
	isInitialLetter     bool
}

// setOrigin has the float positioned at the top of the current line
// (floatOriginBFC), or below the floats in es.
func (pf *pendingFloat) setOrigin(floatOriginBFC, initialLetterAdjust float64, es *ExclusionSpace) {
	// The initial-letter float is exempt from the block-start shift: the
	// surrounding text is pushed down by initialLetterAdjust (blockOffset
	// starts there) but the letter stays at the unshifted visual top.
	// (No-op for a drop initial letter, where initialLetterAdjust is 0.)
	if pf.isInitialLetter {
		floatOriginBFC -= initialLetterAdjust
	} else {
		floatOriginBFC = max(floatOriginBFC, lastFloatBlockStart(es))
	}
	pf.unpositioned.OriginBfcBlockOffset = floatOriginBFC
}

// prepareInlineItems collects this block's inline items, resolves their bidi
// levels and shapes their text, once per layout.
func (bla *BlockLayoutAlgorithm) prepareInlineItems(wdm WritingDirectionMode) (*InlineItemsData, Direction) {
	if c := bla.inlineItemsCache; c != nil {
		return c.data, c.baseDir
	}
	itemsData, baseDir := prepareInlineLayout(bla.node, bla.ctx.FontConfig, wdm.Dir)
	c := &inlineItems{data: itemsData, baseDir: baseDir, textOffsets: newNodeTextOffsets(itemsData)}
	c.positionedInlineMap, c.atomicInlineContainers = BuildPositionedInlineMap(itemsData.Items)
	for i, item := range itemsData.Items {
		if item.Type != InlineItemBlockInInline {
			continue
		}
		if c.blockInInline == nil {
			c.blockInInline = map[*LayoutInputNode]int{}
		}
		c.blockInInline[item.LayoutNode] = i
	}
	bla.inlineItemsCache = c
	return itemsData, baseDir
}

// inlineFloats returns the floats of this block's inline formatting
// context, measured on first use, and the block-start shift of the text
// for a raised initial letter. LOU-289 part 3: an initial-letter
// ::first-letter float (CSS Inline 3 §7.3) with `raise` / explicit-sink
// shifts the surrounding paragraph text DOWN by block_start_adjust =
// lineHeight*(size-sink), while the letter box itself stays at the block's
// visual top. Mirrors Blink LineInfo::SetInitialLetterBlockStartAdjustment
// (initial_letter_utils.cc:270-300 @ 4883d11fef). The drop case
// (sink==size) yields 0 → no shift. prepareInlineItems must have run.
func (bla *BlockLayoutAlgorithm) inlineFloats(contentInlineSize, bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize float64) (map[*InlineItem]*pendingFloat, float64) {
	c := bla.inlineItemsCache
	if c.floats != nil {
		return c.floats, c.initialLetterAdjust
	}
	c.floats = map[*InlineItem]*pendingFloat{}
	var floatSizes *inlineFloatSpaceSizes
	paraLineHeight := 0.0
	if bla.style != nil {
		paraLineHeight = bla.style.GetLineHeight()
	}
	for itemIndex, item := range c.data.Items {
		if item.Type != InlineItemFloat || item.LayoutNode == nil || item.Style == nil {
			continue
		}
		il := item.Style.GetInitialLetter()
		c.initialLetterAdjust = max(c.initialLetterAdjust, initialLetterTextShift(il, paraLineHeight))
		if floatSizes == nil {
			sizes := bla.inlineFloatSizes(contentInlineSize)
			floatSizes = &sizes
		}
		uf := bla.newInlineUnpositionedFloat(item.LayoutNode, nil, *floatSizes, 0,
			bfcBlockOrigin, bfcInlineOrigin, bfcContainerInlineSize)
		c.floats[item] = &pendingFloat{
			item:                item,
			itemIndex:           itemIndex,
			unpositioned:        uf,
			marginBoxInlineSize: ComputeMarginBoxInlineSizeForUnpositionedFloat(uf),
			isInitialLetter:     il.Set,
		}
	}
	return c.floats, c.initialLetterAdjust
}

// inlineSegment selects the run of lines layoutInlineChildren lays out: in
// an inline formatting context with block-in-inline items, the lines
// between two of them. no Blink analog: Blink's BlockLayoutAlgorithm lays
// out an inline formatting context one line at a time as in-flow children
// (HandleInflow on the InlineNode); louis14 lays out the lines up to the
// next block-in-inline in one call.
type inlineSegment struct {
	// blockStart is the content-box block offset of the first line.
	blockStart float64
	// hasBreakOpportunityBefore: an in-flow child before the run left a
	// breakpoint before the first line.
	hasBreakOpportunityBefore bool
	// node is the run's pseudo-child (blockInInlineChildren); nil when the
	// inline formatting context has no block-in-inline.
	node *LayoutInputNode
}

// after returns the block-in-inline wrapper the run follows; nil for the
// run that starts the inline formatting context.
func (s inlineSegment) after() *LayoutInputNode {
	if s.node == nil {
		return nil
	}
	return s.node.inlineSegmentAfter
}

// inlineItemIndex returns the index of the item of type typ generated by
// node, or -1.
func inlineItemIndex(items []*InlineItem, typ InlineItemType, node *LayoutInputNode) int {
	return slices.IndexFunc(items, func(item *InlineItem) bool {
		return item.Type == typ && item.LayoutNode == node
	})
}

// rebuildOpenInlineStack returns the inline boxes still open after items,
// outermost first: the boxes a line starting after items continues. Mirrors
// InlineLayoutStateStack rebuilding its box states from the items before
// the line (InlineLayoutStateStack::RebuildBoxStates called from
// InlineLayoutAlgorithm, inline/inline_layout_algorithm.cc:300 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func rebuildOpenInlineStack(items []*InlineItem) []*InlineItem {
	return advanceOpenInlineStack(nil, items)
}

// advanceOpenInlineStack returns open, the inline boxes open before items
// (outermost first), as they are after items: each open tag opens a box in
// the innermost one, and each close tag closes its box and any box still
// open inside it. It is rebuildOpenInlineStack continued from where a line
// started.
//
// no Blink analog: Blink's InlineLayoutStateStack lasts from line to line and
// is given every tag as its line is built (OnOpenTag, OnCloseTag); louis14
// builds a stack for each line (computeLineMetricsEx), from these. A close
// tag is matched to its box by node for the reason
// InlineLayoutStateStack.OnCloseTagOf gives.
func advanceOpenInlineStack(open, items []*InlineItem) []*InlineItem {
	for _, item := range items {
		switch item.Type {
		case InlineItemOpenTag:
			open = append(open, item)
		case InlineItemCloseTag:
			for i := len(open) - 1; i >= 0; i-- {
				if open[i].Node == item.Node {
					open = open[:i]
					break
				}
			}
		}
	}
	return open
}

// createInlineBreakToken returns the break token for breaking before the
// line that starts at item lineStartIdx / text offset lineStartTextOffset
// of the inline formatting context node. Mirrors InlineBreakToken::Create
// (inline/inline_break_token.cc:39-59 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as InlineLayoutAlgorithm
// creates it for the line after the last one placed.
func createInlineBreakToken(node *LayoutInputNode, lineStartIdx, lineStartTextOffset int) *InlineBreakToken {
	return &InlineBreakToken{Node: node, Start: InlineItemTextIndex{ItemIndex: lineStartIdx, TextOffset: lineStartTextOffset}}
}

// breakBeforeLine decides, for a line box that does not fit and may be
// broken before, whether to break before it (true) or to keep laying out
// lines past the fragmentainer end to find out where widows let the break
// go (false). It lowers *appealBefore when breaking here leaves too few
// lines before the break. Mirrors the line-box part of Blink's
// BlockLayoutAlgorithm::BreakBeforeChildIfNeeded (block_layout_algorithm.cc:
// 3187-3279 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); AttemptSoftBreak
// (:3281-3285) always succeeds: an inline formatting context records no
// earlier breakpoint while laying out its lines (UpdateEarlyBreakBetweenLines
// runs once they are all laid out; a block-in-inline is laid out by the
// block's child walk, not among the lines). Not
// ported: the BR clear=all status check and text-box-trim's
// fragmentainer-end exception.
func (bla *BlockLayoutAlgorithm) breakBeforeLine(appealBefore *BreakAppeal, shortage float64) bool {
	if bla.firstOverflowingLine == 0 && bla.space.BlockFragmentationType == FragmentColumn {
		// The first overflowing line reports its shortage before knowing
		// whether breaking here violates orphans / widows; the line finally
		// broken before reports its own as well (the caller).
		// PropagateSpaceShortage (fragmentation_utils.cc:995-1014).
		bla.containerBuilder.PropagateSpaceShortage(shortage)
	}
	lineCount := bla.containerBuilder.LineCount()
	if lineCount == 0 {
		return true
	}
	if bla.firstOverflowingLine == 0 {
		bla.firstOverflowingLine = lineCount
	}
	// Lines needed before the break: orphans. A resumed fragment has a
	// break before it too, so its leading lines are also the previous
	// fragment's widows.
	minimumLineCount := bla.style.GetOrphans()
	if isFirstFragment := bla.space.BreakToken == nil; !isFirstFragment {
		minimumLineCount = max(minimumLineCount, bla.style.GetWidows())
	}
	if lineCount < minimumLineCount {
		// Not enough orphans. Breaking before this block might do better,
		// which only the parent can tell: permit the break, but mark it.
		*appealBefore = min(*appealBefore, BreakAppealViolatingOrphansAndWidows)
	} else {
		// Enough lines before the break. Keep laying out lines until there
		// are enough after it for widows (empty lines do not count).
		widowsFound := lineCount - bla.firstOverflowingLine + 1
		if widowsFound < bla.style.GetWidows() {
			return false
		}
	}
	bla.fitAllLines = true
	return true
}

// lineEarlyBreak returns where to break instead, when the inline content
// overflowed at firstOverflowingLine but more lines were laid out (to
// honor widows): at the first overflowing line when there are enough widows
// after it, or else at the line that best balances orphans and widows.
// Mirrors the inline formatting context part of Blink's
// BlockLayoutAlgorithm::FinalizeForFragmentation (block_layout_algorithm.cc:
// 3106-3127 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (bla *BlockLayoutAlgorithm) lineEarlyBreak() *EarlyBreak {
	if bla.earlyBreak != nil || !bla.space.HasBlockFragmentation ||
		bla.firstOverflowingLine == 0 || bla.firstOverflowingLine >= bla.containerBuilder.LineCount() {
		return nil
	}
	lineNumber := bla.firstOverflowingLine
	if !bla.fitAllLines {
		// All the lines were laid out, so there will not be enough widows
		// unless the break goes earlier than where space ran out.
		lineCount := bla.containerBuilder.LineCount()
		lineNumber = max(lineCount-bla.style.GetWidows(), min(lineCount, bla.style.GetOrphans()))
	}
	return NewLineEarlyBreak(lineNumber, BreakAppealPerfect)
}

// UpdateEarlyBreakBetweenLines records the best place to break between two
// of this block's lines, when they all fit: the line that best honors
// orphans and widows, or, if they cannot both be honored, before the last
// line with ViolatingOrphansAndWidows appeal. A parent that later runs out
// of space at a worse breakpoint comes back to it. Mirrors Blink's
// BlockLayoutAlgorithm::UpdateEarlyBreakBetweenLines
// (block_layout_algorithm.cc:3291-3325 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (bla *BlockLayoutAlgorithm) UpdateEarlyBreakBetweenLines() {
	lineCount := bla.containerBuilder.LineCount()
	if lineCount < 2 {
		return
	}
	orphans, widows := bla.style.GetOrphans(), bla.style.GetWidows()
	lineNumber := max(lineCount-widows, min(lineCount-1, orphans))
	appeal := BreakAppealPerfect
	if lineNumber < orphans || lineCount-lineNumber < widows {
		// Too few lines for orphans and / or widows: breaking before the
		// last line fits as much as possible.
		lineNumber = lineCount - 1
		appeal = BreakAppealViolatingOrphansAndWidows
	}
	if bla.containerBuilder.HasEarlyBreak() && bla.containerBuilder.GetEarlyBreak().GetBreakAppeal() > appeal {
		return
	}
	bla.containerBuilder.SetEarlyBreak(NewLineEarlyBreak(lineNumber, appeal))
}

// newRelayout returns a fresh algorithm that lays this block out again in space.
func (bla *BlockLayoutAlgorithm) newRelayout(space ConstraintSpace) *BlockLayoutAlgorithm {
	relayout := NewBlockLayoutAlgorithm(bla.ctx, bla.node, space)
	relayout.SetBoxType(bla.boxType)
	return relayout
}

// relayoutAndBreakEarlier lays this block out again, breaking at
// earlyBreak. Mirrors Blink's LayoutAlgorithm::RelayoutAndBreakEarlier
// (layout_algorithm.h:272-281 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// a fresh algorithm with the same input, box type and the early break, which
// repeats the space shortage this pass's builder found (SetupRelayoutData,
// :200-224).
func (bla *BlockLayoutAlgorithm) relayoutAndBreakEarlier(earlyBreak *EarlyBreak) *LayoutResult {
	space := bla.space
	space.EarlyBreak = earlyBreak
	relayout := bla.newRelayout(space)
	relayout.relayoutSpaceShortage = bla.containerBuilder.minimalSpaceShortage
	return relayout.Layout()
}

// relayoutIgnoringLineClamp lays this block out again without its line clamp,
// as nothing comes after it. Mirrors BlockLayoutAlgorithm::
// RelayoutIgnoringLineClamp (core/layout/block_layout_algorithm.cc:769-772 @
// feb46ee808abee961e9321277b70b55697d3f8ad) with SetupRelayoutData (:320-321). A
// later relayout of the block goes on ignoring it (:342-345), as the space says
// so.
func (bla *BlockLayoutAlgorithm) relayoutIgnoringLineClamp() *LayoutResult {
	space := bla.space
	space.LineClampData.state = lineClampDontClamp
	return bla.newRelayout(space).Layout()
}

// relayoutWithoutFragmentation lays this block out again with block
// fragmentation disabled, letting clipped child content overflow past the
// fragmentation line instead of breaking: a block-axis clipping box reached
// its end with content still breaking inside it. Mirrors Blink's
// LayoutAlgorithm::RelayoutWithoutFragmentation (layout_algorithm.h:283-291
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) → Relayout (:227-265): a fresh
// algorithm over ConstraintSpace::CloneWithoutFragmentation, with the same
// break token, box type and early break (which rides on the space).
func (bla *BlockLayoutAlgorithm) relayoutWithoutFragmentation() *LayoutResult {
	return bla.newRelayout(bla.space.CloneWithoutFragmentation()).Layout()
}

// firstLineAllowedProperties lists the CSS properties that ::first-line is
// allowed to override. Per CSS Pseudo-Elements Level 4 §3.2.1 the spec
// allow-list covers font/color/background/decoration/spacing/transform/
// vertical-align. Blink (and Firefox) additionally honor `opacity` on
// ::first-line — see `core/style/computed_style.cc::ApplyFirstLineStyle`
// @ 4883d11fef and the WPT test css-pseudo/first-line-opacity-001.html
// which depends on it.
var firstLineAllowedProperties = []string{
	// Font properties (CSS Pseudo-Elements 4 §7.1.1: all font-* properties
	// apply to ::first-line, including the four font-synthesis-* longhands
	// from CSS Fonts 4 §6.6).
	"font-family", "font-size", "font-style", "font-weight",
	"font-variant", "font-stretch", "font",
	"font-variant-caps", "font-variant-ligatures", "font-variant-numeric",
	"font-variant-emoji",
	"font-feature-settings", "font-optical-sizing", "font-size-adjust",
	"font-synthesis-weight", "font-synthesis-style",
	"font-synthesis-small-caps", "font-synthesis-position",
	// Color and background
	"color", "background", "background-color", "background-image",
	"background-repeat", "background-position", "background-attachment",
	"background-size", "background-origin", "background-clip",
	// Text decoration
	"text-decoration", "text-decoration-color", "text-decoration-line",
	"text-decoration-style",
	// Spacing and line
	"letter-spacing", "word-spacing", "line-height",
	// Text transform
	"text-transform",
	// Vertical align (for inline)
	"vertical-align",
	// Blink/Firefox extension: opacity on ::first-line. CSS Pseudo 4 omits
	// it from the allow-list, but every shipping engine honors it.
	"opacity",
	// Blink extension: `valid_for_first_line: true` on ruby-position
	// (core/css/css_properties.json5:7794-7803 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	"ruby-position",
}

// mergeFirstLineStyle returns base with the allowed ::first-line properties
// from firstLine merged in. Returns base unchanged when firstLine is nil or
// declares no allowed properties. Mirrors Blink's
// ComputedStyle::ApplyFirstLineStyle but only for properties in the spec
// allow-list — anything outside (margin, padding, etc.) stays at base.
//
// fonts drives re-resolution of the merged style's cached font-relative
// metrics. base.Clone() copies base's UsedFontSize / ChWidth / XHeight /
// CapHeight / IcWidth / LhSize, which GetUsedFontSize and the ch/ex/ic/cap/lh
// unit resolvers read in preference to the raw Properties. When the merge
// overrides font-size or line-height, those caches go stale (the base font's
// size wins over the overridden Properties), so we re-build the merged font
// and lh size — the same Style.UpdateFont / UpdateLineHeight step the cascade
// runs for every element (StyleResolverState::UpdateFont / UpdateLineHeight,
// core/css/resolver/style_resolver_state.cc:553/565 @
// 5992657f556bcd9d207a4aca187488462f027cab). Blink's ::first-line
// ComputedStyle is itself a fully resolved style; this re-resolution is the
// louis14 analog.
//
// base is the block container's style; firstLineStyleResolver merges the
// styles of the elements in it.
func mergeFirstLineStyle(base, firstLine *css.Style, fonts text.FontConfig) *css.Style {
	return mergeFirstLineStyleExcept(base, firstLine, firstLine, nil, nil, fonts)
}

// mergeFirstLineStyleExcept is mergeFirstLineStyle with a per-property skip set.
// A property listed in `skip` is left at its `base` value rather than taking the
// ::first-line value. The skip set carries the allowed properties that the
// originating element specified directly — CSS Pseudo-4 §3.2.1: the ::first-line
// box "behaves similar to that of an inline-level element", so its inherited
// properties reach descendants only via inheritance and a descendant's own
// specified value wins. Mirrors Blink's StyleResolver::StyleForFirstLineStyle,
// which re-resolves each descendant with the ::first-line rules folded into the
// cascade so a directly-specified declaration outranks the inherited
// ::first-line value (core/css/resolver/style_resolver.cc +
// core/style/computed_style.cc::ApplyFirstLineStyle @ 4883d11fef).
//
// font-size and font-weight are not copied but computed below parent, the
// first-line style of the element's parent, as the element declares them
// (declared) or inherits them, and a declared line-height follows the font
// (css.Style.ResolveFirstLineFont).
func mergeFirstLineStyleExcept(base, firstLine, parent *css.Style, skip, declared map[string]bool, fonts text.FontConfig) *css.Style {
	if base == nil || firstLine == nil {
		return base
	}
	hasOverride := false
	for _, prop := range firstLineAllowedProperties {
		if skip[prop] {
			continue
		}
		if val, ok := firstLine.Properties[prop]; ok && val != "" {
			hasOverride = true
			break
		}
	}
	if !hasOverride {
		return base
	}
	merged := base.Clone()
	for _, prop := range firstLineAllowedProperties {
		if skip[prop] || isFirstLineComputedProperty(prop) {
			continue
		}
		if val, ok := firstLine.Properties[prop]; ok && val != "" {
			merged.Properties[prop] = val
		}
	}
	merged.ResolveFirstLineFont(parent, declared, text.NewCSSFontSelector(fonts))
	return merged
}

// isFirstLineComputedProperty reports whether a first-line style computes
// property at each element (css.Style.ResolveFirstLineFont) instead of
// copying it from the ::first-line style.
func isFirstLineComputedProperty(property string) bool {
	return property == "font-size" || property == "font-weight"
}

// firstLineDeclaredProps returns the ::first-line-allowed properties the
// element declares itself, including ones the ::first-line style does not set
// (a font-weight declared here must not take the parent's). Primary source is
// Style.CascadedProps, the cascade's record of the element's own declarations,
// which distinguishes a declared value from an inherited one even when the two
// are textually identical
// (first-line-change-inline-color.html: span declares the same green it
// would inherit). Mirrors Blink re-resolving each first-line inline with
// kPseudoIdFirstLineInherited so its own matched declarations re-apply over
// the inherited ::first-line values (LayoutObject::
// FirstLineStyleWithoutFallback, layout_object.cc:4386-4404 @ Chromium
// 906a32d8634edf17db094507908f439bd9b52de5).
//
// Styles built outside the element cascade (anonymous boxes, pseudo-element
// styles, hand-assembled styles) have nil CascadedProps. For those the result
// is what the LOU-179 value comparison below reports
// (firstLineDirectlySpecified, only properties the ::first-line style sets),
// plus font-size, font-weight and line-height where the value differs from
// parent's: ResolveFirstLineFont computes such a value again, whether or not
// the ::first-line style sets the property.
func firstLineDeclaredProps(elem, parent, firstLine *css.Style) map[string]bool {
	if elem == nil || firstLine == nil {
		return nil
	}
	var declared map[string]bool
	if elem.CascadedProps == nil {
		declared = firstLineDirectlySpecified(elem, parent, firstLine)
	}
	for _, prop := range firstLineAllowedProperties {
		own := elem.CascadedProps[prop]
		if elem.CascadedProps == nil && parent != nil && (isFirstLineComputedProperty(prop) || prop == "line-height") {
			own = elem.Properties[prop] != "" && elem.Properties[prop] != parent.Properties[prop]
		}
		if !own {
			continue
		}
		if declared == nil {
			declared = make(map[string]bool)
		}
		declared[prop] = true
	}
	return declared
}

// firstLineDirectlySpecified is the value-comparison fallback used when
// Style.CascadedProps is unavailable (see firstLineDeclaredProps): a property
// counts as directly specified when the element's computed value differs from
// the value it inherits from its nearest ancestor element (`parent`). Only
// properties the ::first-line style would actually override are reported, so
// the caller's skip set stays minimal.
func firstLineDirectlySpecified(elem, parent, firstLine *css.Style) map[string]bool {
	if elem == nil || parent == nil || firstLine == nil {
		return nil
	}
	var specified map[string]bool
	for _, prop := range firstLineAllowedProperties {
		flVal, ok := firstLine.Properties[prop]
		if !ok || flVal == "" {
			continue // ::first-line does not override this property
		}
		if elem.Properties[prop] == parent.Properties[prop] {
			continue // inherited, not directly specified — ::first-line may apply
		}
		if specified == nil {
			specified = make(map[string]bool)
		}
		specified[prop] = true
	}
	return specified
}

// applyFirstLineStyles stores ::first-line pseudo-element overrides as a
// per-result Style on each item on the given line. Only the allowed subset of
// properties is applied. The underlying InlineItem is shared across lines and
// MUST NOT be mutated — the same InlineItem appearing on a later line keeps
// its original style. Mirrors Blink's FirstLineStyleIterator
// (`core/css/first_line_style_iterator.cc`), which yields a per-fragment
// first-line style without mutating the LayoutObject's stored style.
func applyFirstLineStyles(line *LineInfo, firstLineStyle, containerStyle *css.Style, openInlineStack []*InlineItem, fonts text.FontConfig) {
	if firstLineStyle == nil {
		return
	}
	// The resolver is seeded from openInlineStack (inline elements still
	// open from prior content) over the container style, then tracks the
	// line's open and close tags.
	resolver := newFirstLineStyleResolver(firstLineStyle, containerStyle, fonts)
	for _, open := range openInlineStack {
		if open != nil && open.Style != nil {
			resolver.open(open.Style)
		}
	}
	var apply func(results []InlineItemResult)
	apply = func(results []InlineItemResult) {
		for i := range results {
			r := &results[i]
			if r.Item == nil {
				continue
			}
			style := resolver.visit(r.Item)
			// A ruby column's result does not carry its ruby's style: the
			// ruby's open and close tags do.
			if r.Item.Type != InlineItemOpenRubyColumn && style != r.Item.Style {
				r.Style = style
			}
			// The base and annotation lines of a ruby column are on the
			// first line with it; they inherit through the frames open at
			// the column.
			if column := r.RubyColumn; column != nil {
				if column.BaseLine != nil {
					apply(column.BaseLine.Results)
				}
				for _, anno := range column.AnnotationLines {
					if anno != nil {
						apply(anno.Results)
					}
				}
			}
		}
	}
	apply(line.Results)
}

// firstLineStyleResolver gives the items of a first formatted line their
// ::first-line styles, visited in document order.
//
// CSS Pseudo-4 §3.2.1: the ::first-line box behaves like an inline-level
// element, so its properties reach descendants only via INHERITANCE.
// Blink models this by re-resolving every inline on the first line with
// its parent's first-line style as the inheritance parent
// (StyleRequest(kPseudoIdFirstLineInherited, parent_first_line_style),
// LayoutObject::FirstLineStyleWithoutFallback, core/layout/
// layout_object.cc:4384-4407 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Two consequences the frame stack mirrors:
//
//   - an element's own cascaded declaration outranks the inherited
//     ::first-line value (firstLineDeclaredProps / Style.CascadedProps), and
//     a relative font-size or font-weight computes against the parent's
//     first-line style;
//   - once an element declares a property, its whole inline subtree
//     inherits THAT value, not the ::first-line value — the property is
//     "blocked" for every nested descendant
//     (first-line-change-inline-color-nested.html).
type firstLineStyleResolver struct {
	firstLineStyle *css.Style
	fonts          text.FontConfig
	stack          []firstLineFrame
}

// firstLineFrame is one open element of a firstLineStyleResolver.
type firstLineFrame struct {
	style *css.Style
	// firstLine is the element's first-line style, which its children
	// inherit from.
	firstLine *css.Style
	// blocked is the properties declared from the container down to this
	// element; it is the skip set of the element's items.
	blocked map[string]bool
	// merged memoizes mergeFirstLineStyleExcept per base style other than
	// the element's own: the merge clones + re-resolves font metrics.
	merged map[*css.Style]*css.Style
}

// newFirstLineStyleResolver starts at the block container with
// containerStyle, whose ::first-line style is firstLineStyle.
func newFirstLineStyleResolver(firstLineStyle, containerStyle *css.Style, fonts text.FontConfig) *firstLineStyleResolver {
	return &firstLineStyleResolver{
		firstLineStyle: firstLineStyle,
		fonts:          fonts,
		stack: []firstLineFrame{{style: containerStyle,
			firstLine: mergeFirstLineStyle(containerStyle, firstLineStyle, fonts)}},
	}
}

// open opens the frame of an inline box with style.
//
// vertical-align and the background are blocked for every inline box, as if
// declared: they are not inherited, so the ::first-line's values never reach
// an inline box on the line. The box's first-line style takes from its
// parent's only what it inherits, and its text takes the box's
// (blink::LayoutObject::FirstLineStyleWithoutFallback, core/layout/
// layout_object.cc:4384-4407 and :4324-4328 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a background declared
// `inherit` is taken by inheritFirstLineBackground. The other non-inherited
// ::first-line properties (text-decoration, opacity) are still merged into
// the styles of the boxes, which louis14 paints them from.
func (f *firstLineStyleResolver) open(style *css.Style) {
	top := f.stack[len(f.stack)-1]
	blocked := top.blocked
	declared := firstLineDeclaredProps(style, top.style, f.firstLineStyle)
	if len(declared) > 0 || !blocked["vertical-align"] {
		// Copy-on-extend: frames share the parent's blocked map unless
		// this element adds to it (the map doubles as a merge-cache key).
		blocked = make(map[string]bool, len(top.blocked)+len(declared)+1)
		for p := range top.blocked {
			blocked[p] = true
		}
		for p := range declared {
			// A computed property is not kept from the element that
			// declares it: its descendants compute their own.
			if !isFirstLineComputedProperty(p) {
				blocked[p] = true
			}
		}
		for _, p := range firstLineAllowedProperties {
			if p == "vertical-align" || strings.HasPrefix(p, "background") {
				blocked[p] = true
			}
		}
	}
	firstLine := mergeFirstLineStyleExcept(style, f.firstLineStyle, top.firstLine, blocked, declared, f.fonts)
	parent := top.firstLine
	if len(f.stack) == 1 {
		// The parent is the ::first-line box, which does not inherit the
		// container's background.
		parent = f.firstLineStyle
	}
	firstLine = inheritFirstLineBackground(style, firstLine, parent)
	f.stack = append(f.stack, firstLineFrame{style: style, firstLine: firstLine, blocked: blocked})
}

// inheritFirstLineBackground returns firstLine, the first-line style of an
// inline box with style, with the background properties that style declares
// `inherit` taken from parent, its parent's first-line style.
//
// Blink resolves the box's style again against parent
// (kPseudoIdFirstLineInherited: LayoutObject::FirstLineStyleWithoutFallback,
// core/layout/layout_object.cc:4389-4408, and
// Element::StyleForPseudoElement, core/dom/element.cc:11252-11265, @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which gives `inherit` parent's
// value. Reading the keyword that the cascade recorded stands in for that.
func inheritFirstLineBackground(style, firstLine, parent *css.Style) *css.Style {
	for _, p := range firstLineAllowedProperties {
		if !strings.HasPrefix(p, "background") || !style.InheritsExplicitly(p) {
			continue
		}
		if firstLine == style {
			firstLine = style.Clone()
		}
		if value, ok := parent.Properties[p]; ok {
			firstLine.Properties[p] = value
		} else {
			delete(firstLine.Properties, p)
		}
	}
	return firstLine
}

// visit takes the next item in document order, opens or closes its frame,
// and returns its first-line style. A text item, an open or close tag and a
// ruby column's open item (which carries its ruby's style) take the
// ::first-line style; any other item keeps its own.
func (f *firstLineStyleResolver) visit(item *InlineItem) *css.Style {
	if item.Style == nil || item.inAnonymousInline {
		// Items in an anonymous inline take no ::first-line style (see
		// InlineItem.inAnonymousInline). Its Open/CloseTag pair is skipped
		// together, so the frame stack stays balanced.
		return item.Style
	}
	// An open tag pushes its frame FIRST so the element's own item (and its
	// text/close items) all see the same blocked set — the element's own
	// declarations keep their base values through the skip.
	if item.Type == InlineItemOpenTag {
		f.open(item.Style)
	}
	style := item.Style
	switch item.fragmentItemType() {
	case InlineItemText, InlineItemOpenTag, InlineItemCloseTag, InlineItemOpenRubyColumn:
		top := &f.stack[len(f.stack)-1]
		if item.Style == top.style {
			style = top.firstLine
			break
		}
		merged, ok := top.merged[item.Style]
		if !ok {
			// A style below the frame's element with no open tag of its
			// own inherits the element's font.
			merged = mergeFirstLineStyleExcept(item.Style, f.firstLineStyle, top.firstLine, top.blocked, nil, f.fonts)
			if top.merged == nil {
				top.merged = make(map[*css.Style]*css.Style, 1)
			}
			top.merged[item.Style] = merged
		}
		style = merged
	}
	if item.Type == InlineItemCloseTag && len(f.stack) > 1 {
		f.stack = f.stack[:len(f.stack)-1]
	}
	return style
}

// hasVisibleInlinePaint returns true if an inline element's style has
// visible paint properties: non-transparent background, visible border,
// or a non-none outline.
//
// Outline is included because CSS outline does not affect layout but IS painted
// by the renderer from the PaintLayer built for the span's box fragment. Without
// including outline here, a span with only `outline:` and no background/border
// never emits a box fragment from createLineBoxEx — so no PaintLayer is built
// and the outline is silently dropped. Mirrors Blink's decision to generate
// inline box fragments for any element with visible paint (including outline).
func hasVisibleInlinePaint(style *css.Style) bool {
	if style == nil {
		return false
	}
	// ComputedStyle::HasBoxDecorationBackground, reached from
	// LayoutInline::ComputeInitialShouldCreateBoxFragment
	// (core/layout/layout_inline.cc:179-193 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Text runs never paint these
	// (BoxFragmentPainter / InlineBoxFragmentPainter do), so the inline needs
	// its box fragment.
	if hasBoxDecorationBackground(style) {
		return true
	}
	// Outline: GetOutlineWidth returns 0 when outline-style is "none", so a
	// positive width implies a non-none style. The span must emit a fragment
	// so the renderer can build a PaintLayer and call drawOutline.
	return style.GetOutlineWidth() > 0
}

// inlineBoxPaintsOrContains reports that an inline box gets a box fragment
// on each of its lines whatever it holds: it has something of its own to
// paint, is the containing block of positioned descendants, or has a
// self-painting layer. These are the tests of
// LayoutInline::ComputeInitialShouldCreateBoxFragment
// (core/layout/layout_inline.cc:179-227 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) that louis14 emits an inline box
// fragment on; padding and margins alone do not get one.
func inlineBoxPaintsOrContains(style *css.Style, node *html.Node) bool {
	return hasVisibleInlinePaint(style) || inlineEstablishesContainingBlock(style) ||
		IsInlinePaintGroup(style, node)
}

// createLineBox positions items within a line and produces a line box fragment.
// This is the backward-compatible wrapper; uses wdm.UsesCentralBaseline().
//
// Ported from Blink's InlineLayoutAlgorithm::CreateLine and PlaceItems.
func createLineBox(
	itemsData *InlineItemsData,
	line *LineInfo,
	wdm WritingDirectionMode,
	availableInline float64,
	fonts text.FontConfig,
) (*PhysicalFragment, float64, float64) {
	frag, h, a, _, _ := createLineBoxEx(itemsData, line, wdm, availableInline, fonts, wdm.UsesCentralBaseline(), nil, LogicalSize{}, nil, nil, nil, true, nil, nil, false, nil)
	return frag, h, a
}

// createLineBoxEx positions items within a line and produces a line box fragment.
// The centralBaseline flag determines whether to use central (vertical) or
// alphabetic (horizontal/sideways) baseline alignment.
//
// enteringSpanStack carries inline spans that were opened on prior lines and
// remain open at the start of this line — mirrors Blink's
// InlineLayoutStateStack persistence across NGInlineLayoutAlgorithm iterations;
// the caller keeps it (advanceOpenInlineStack). CSS 2.1 §9.2.1.1 / §10.8.1:
// each line a span appears on produces its own fragment (first-line gets
// inline-start border/padding, last-line gets inline-end, middle lines get
// neither), and positioned inlines need a fragment per line so descendant
// abspos children can derive their inline containing block from the union.
//
// On an empty line (isEmptyLine: lineHasOnlyOutOfFlow) the line box holds
// inline box fragments alone, and neither it nor they have a block size.
func createLineBoxEx(
	itemsData *InlineItemsData,
	line *LineInfo,
	wdm WritingDirectionMode,
	availableInline float64,
	fonts text.FontConfig,
	centralBaseline bool,
	quirk *lineHeightQuirk,
	relativeAvailableSize LogicalSize,
	parentStyle *css.Style,
	enteringSpanStack []*InlineItem,
	firstLineStyle *css.Style,
	isFirstLine bool,
	atomicInlineContainers map[*InlineItem]AtomicInlineContainers,
	truncator *LineTruncator,
	isEmptyLine bool,
	textOffsets nodeTextOffsets,
) (*PhysicalFragment, float64, float64, float64, []OutOfFlowCandidate) { // returns (fragment, lineHeight, maxAscent, lineOffsetForTextAlign, oofCandidates)
	// Step 1: Compute line height from font metrics of all items.
	//
	// The line's style is the block's, or its ::first-line style on the
	// first line (blink::LineInfo::LineStyle, which
	// InlineLayoutStateStack::OnBeginPlaceItems gives the line box,
	// core/layout/inline/inline_box_state.cc:301,337-340 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	lineStyle := parentStyle
	if firstLineStyle != nil {
		lineStyle = mergeFirstLineStyle(parentStyle, firstLineStyle, fonts)
	}
	maxAscent, maxDescent, baselineShifts := computeLineMetricsEx(line, wdm, fonts, centralBaseline, quirk, lineStyle, enteringSpanStack, relativeAvailableSize.InlineSize)
	var lineOOFCandidates []OutOfFlowCandidate

	rbpc, rubyLineBox := growLineForAnnotations(line, wdm, fonts, centralBaseline, quirk, baselineShifts, &maxAscent, &maxDescent)

	lineHeight := maxAscent + maxDescent
	if isEmptyLine {
		maxAscent, maxDescent, lineHeight = 0, 0, 0
	} else if lineHeight <= 0 && parentStyle == nil {
		// No style context at all — use UA-default font metrics so the line box
		// has a visible height. When parentStyle is non-nil the strut height was
		// computed from the element's own font-size; a zero result is correct
		// (e.g. font-size:0 produces zero-height line boxes per spec). Mirrors
		// Blink's CSSToLengthConversionData / FontSizes contract: em-based
		// lengths resolve against the element's own computed font-size, not the
		// inherited value. Blink SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		maxAscent = 16 * 0.8
		maxDescent = 16 * 0.2
		lineHeight = maxAscent + maxDescent
	}

	// Step 2: Compute text-align offset.
	alignOffset := computeTextAlignOffset(line, availableInline, wdm)
	if line.BaseDirection == DirectionRTL {
		// Spaces that hang off the line-left edge are placed before the
		// line's offset (AdjustLineOffsetForHanging, inline/
		// inline_layout_algorithm.cc:303-311 @ a9f50e52, :315-323 @
		// feb46ee8).
		alignOffset -= line.HangWidth
	}

	// Step 3: Build line box fragment with positioned children.
	// Use LTR direction for the line box's internal coordinate system.
	// Items are already in visual order (after bidi reordering in
	// ReorderLineVisual), so they should be placed in increasing inline
	// offset order. The RTL line box builder would flip all child positions,
	// reversing the visual order. Instead, text-align handles RTL alignment
	// by offsetting the starting inline position (computeTextAlignOffset
	// returns 'slack' for RTL start alignment, pushing items toward the
	// inline end).
	//
	// This applies to all writing modes — both horizontal and vertical.
	// In vertical modes with direction:rtl, the inline axis is physical Y.
	// text-align:start pushes items to the bottom (inline-start for RTL),
	// which maps correctly via the parent block's ToPhysicalOffset.
	lineWDM := wdm
	lineWDM.Dir = DirectionLTR
	lineBuilder := NewLineBoxFragmentBuilder(lineWDM)
	lineBuilder.SetSize(LogicalSize{
		InlineSize: availableInline,
		BlockSize:  lineHeight,
	})
	// The line box's children, added to lineBuilder once the line is
	// truncated. Mirrors InlineLayoutAlgorithm::CreateLine's line_box.
	var lineBox LogicalLineItems

	// LOU-149 Phase 4: pre-compute per-text-fragment decorating-box metadata
	// for any decoration on this line. Returns nil when no fragment carries
	// AppliedTextDecorations (the common case). Consumed by the text-fragment
	// construction below; paint_layer reads Box.AppliedTextDecorations in
	// preference to Style.GetAppliedTextDecorations() when non-nil.
	decoratingBoxMetadata := computeDecoratingBoxMetadataPerLine(line, alignOffset, enteringSpanStack, isFirstLine, baselineShifts, lineStyle)

	// CSS Pseudo 4 §3.2: the ::first-line background paints behind the first
	// formatted line. Emit BEFORE inline span backgrounds and text fragments so
	// it lands at the bottom of the line's paint stack. Per the spec, the
	// generated ::first-line box "behaves similar to that of an inline-level
	// element" (the assertion the first-line-line-height WPT reftests check by
	// modelling ::first-line as a `<span>`): so its background covers the
	// line's CONTENT inline extent (line.Width starting at the text-align
	// offset) at the first-line font box (CSS 2.1 §10.6.1: inline content
	// area is font-derived, not line-height), anchored at the baseline like the
	// inline span-background pre-pass below — the genuine WPT references model
	// ::first-line as an inline `<span>`, so this band must match that span's
	// geometry exactly. Mirrors Blink's
	// `LineBoxFragmentPainter::PaintBackgroundBorderShadow`
	// (`core/paint/inline_box_fragment_painter.cc` @ 4883d11fef), whose
	// `line_style_` is the ::first-line-aware style.
	// LOU-305: opacity on ::first-line is GROUP opacity over the whole first
	// line (CSS Color 3 §3.2), exactly like element opacity. ::first-line has no
	// DOM node, so mirror Blink's anonymous inline wrapper for ::first-line
	// (LayoutBlockFlow::NeedsAnonymousInlineWrapper, computed_style.cc:369 @
	// 4883d11f) with a synthetic node-less paint group: the band and every
	// first-line text/atomic fragment route into it so the alpha is composited
	// ONCE around them all, instead of each fragment double-blending its own
	// copy.
	var flGroup *InlineItem
	if firstLineStyle != nil && firstLineStyle.GetOpacity() < 1 {
		flGroup = &InlineItem{Style: firstLineStyle}
	}
	// flPaintGroup prefers a real enclosing opacity group; first-line fragments
	// with none fall back to the synthetic group (nil when no ::first-line
	// opacity applies). The band always routes straight to flGroup.
	//
	// KNOWN LIMITATION (LOU-310): when enc != nil it is returned unchanged, so a
	// first-line fragment already inside a real inline opacity group (e.g. a
	// nested opacity span on the first line) routes to that group and ESCAPES
	// flGroup — the ::first-line alpha is not applied to that subtree. A correct
	// fix must nest enc inside flGroup per first line without polluting the
	// shared (cross-line) enclosing group; deferred as a heavy lift. Not a
	// regression: pre-LOU-305 that case double-blended too.
	//
	// enc takes precedence only when an OPACITY group encloses the fragment:
	// when every enclosing paint group exists for another reason (relative
	// position, filter, clip-path, ...; LOU-718), first-line fragments go to
	// flGroup, as before those inlines were paint groups, so the
	// ::first-line opacity still applies to them. They then skip those
	// inlines' own layers on the first line (LOU-310).
	flPaintGroup := func(enc *InlineItem) *InlineItem {
		if flGroup == nil {
			return enc
		}
		for g := enc; g != nil; g = g.EnclosingPaintGroup {
			if g.Style.GetOpacity() < 1 {
				return enc
			}
		}
		return flGroup
	}
	lineScale, boxScales := line.textFitScale, baselineShifts.boxScales
	if firstLineStyle != nil && hasVisibleInlinePaint(firstLineStyle) {
		// The geometry of an inline box (see the Step 3a pre-pass below): its
		// font's height, on the baseline.
		flAscent, flTextHeight := scaledTextFragmentMetrics(firstLineStyle, fonts, wdm, centralBaseline, lineScale)
		bgFrag := &PhysicalFragment{
			Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
				InlineSize: line.Width,
				BlockSize:  flTextHeight,
			}, wdm.WM)),
			Type:             FragmentBox,
			Style:            firstLineStyle,
			WritingDirection: wdm,
			PaintGroup:       flGroup,
		}
		lineBox.AddChild(LogicalLineItem{
			Fragment:   bgFrag,
			Offset:     LogicalOffset{InlineOffset: alignOffset, BlockOffset: maxAscent - flAscent},
			InlineSize: line.Width,
		})
	}

	// Step 3a: Pre-pass — generate background/border fragments for inline spans.
	// These are added FIRST so they paint behind content (CSS 2.1 Appendix E).
	// Inline backgrounds may extend outside the line box (border/padding bleed).
	//
	// The inline-start border/padding appears only on the line with the
	// inline's OpenTag and the inline-end border/padding only on the line
	// with its CloseTag (Blink BoxData has_line_left_edge /
	// has_line_right_edge, inline/inline_box_state.cc:560-585, :1057-1058 @
	// a9f50e522efa).
	//
	// A span that wraps multiple lines produces one fragment per line: the
	// first line carries IS border/padding, the last line carries IE border/
	// padding, and middle lines carry neither. Span state entering this line
	// comes from enteringSpanStack (spans opened on prior lines, still open).
	// Any span still in the stack at end-of-line has its fragment on this
	// line emitted with isLastFragment=false (no IE edges). Mirrors Blink's
	// InlineLayoutStateStack persistence across NGInlineLayoutAlgorithm
	// iterations. The caller's advanceOpenInlineStack says which boxes the
	// next line starts in.
	//
	// pendingBg buffers the inline box fragments produced by emit below so
	// each is added to the line box before the first of its items on the line
	// (the positioning loop flushes them). The line box paints in insertion
	// order, as Blink's BoxFragmentPainter::PaintInlineItems paints fragment
	// items in order (core/paint/box_fragment_painter.cc:1984-2016 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an inline box's decorations
	// paint after the line's earlier text and before its own content
	// (InlineBoxFragmentPainter::Paint, own background first, then
	// descendants). line.Results is in visual order, so a fragment goes before
	// the leftmost of its items, as Blink's box item precedes its descendant
	// items whatever the bidi order. Ties are broken by the order the boxes
	// open in: ancestor inline backgrounds paint behind descendant ones.
	type pendingBgFrag struct {
		frag           *PhysicalFragment
		offset         LogicalOffset
		relativeOffset LogicalOffset
		seq            int
		itemIndex      int
	}
	var pendingBg []pendingBgFrag
	order := logicalOrder(line.Results)
	// relativeOffsets is, for each of line.Results, the sum of the relative
	// offsets of the inline boxes it is in: every line item inside an inline
	// box moves by that box's relative offset. Mirrors Blink's
	// InlineLayoutStateStack::ApplyRelativePositioning
	// (inline/inline_box_state.cc:961-973 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	relativeOffsets := make([]LogicalOffset, len(line.Results))
	{
		type spanEntry struct {
			// itemIndex is the line.Results index the span's fragment is
			// added at.
			itemIndex       int
			item            *InlineItem
			style           *css.Style
			node            *html.Node
			isFirstFragment bool
			isLastFragment  bool
			// baselineShift is how far vertical-align moves the span's box
			// fragment from the baseline (lineBaselineShifts).
			baselineShift float64
			// textFitScale is the text-fit scale of the span's font box.
			textFitScale *TextFitScale
			// openSeq is the span's place in lineInlineBoxes: ancestors
			// before descendants, earlier siblings first.
			openSeq int
			// cumulativeRelativeOffset is this span's relative offset plus
			// all open ancestor spans' (ApplyRelativePositioning).
			cumulativeRelativeOffset LogicalOffset
		}
		emit := func(span spanEntry, fragStart, fragEnd float64) {
			// Emit a fragment when there is something to paint OR when the span
			// establishes a containing block for positioned descendants.
			// Positioned inlines (relative/sticky), filtered inlines, and
			// inlines with will-change of a CB-establishing property all need
			// a fragment per line so descendant abspos children can derive
			// their inline containing block from the union of these rects
			// (CSS 2.1 §10.1.4 / CSS Position 3 §def-cb). The fragment is
			// also what the span's relative offset shifts. An inline with a
			// self-painting layer (IsInlinePaintGroup) always gets its box
			// fragments: they are what its layer's reference boxes
			// (PhysicalLinesBoundingBox, the clip-path reference box) are
			// built from. Mirrors LayoutInline::ComputeInitialShouldCreateBoxFragment
			// (layout_inline.cc:211-216 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
			// whose first term is HasSelfPaintingLayer().
			if !inlineBoxPaintsOrContains(span.style, span.node) {
				return
			}
			// Padding resolves against the containing block's inline size,
			// as the line breaker resolved it (percentageMarginBase).
			boxWDM := inlineBoxWritingDirection(span.style, wdm.WM)
			geom := ComputeFragmentGeometry(span.style, boxWDM, relativeAvailableSize.InlineSize)
			if !span.isFirstFragment {
				geom.Border.InlineStart = 0
				geom.Padding.InlineStart = 0
			}
			if !span.isLastFragment {
				geom.Border.InlineEnd = 0
				geom.Padding.InlineEnd = 0
			}
			// Fragment inline extent:
			// - First-fragment: border-box starts at margin end (border IS included)
			// - Non-first: no IS border/padding, border-box start = content start
			// - Last-fragment: border-box right = content_end + IE border + padding
			// - Non-last: border-box right = content_end
			spanInlineSize := fragEnd - fragStart
			if spanInlineSize < 0 {
				spanInlineSize = 0
			}
			blockOverhang := geom.Border.BlockStart + geom.Padding.BlockStart
			// An inline box is as high as its font, whatever the line height
			// (CSS 2.1 §10.6.1), between its borders and padding, and sits on
			// its baseline, where its text is
			// (InlineLayoutStateStack::AddBoxFragmentPlaceholder,
			// inline/inline_box_state.cc:503-544 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). vertical-align moves it
			// with its content: its placeholder is the first of the items
			// InlineLayoutStateStack::ApplyBaselineShift moves.
			spanAscent, spanTextHeight := scaledTextFragmentMetrics(span.style, fonts, wdm, centralBaseline, span.textFitScale)
			spanBlockSize := blockOverhang + spanTextHeight + geom.Padding.BlockEnd + geom.Border.BlockEnd
			spanBlockOffset := maxAscent - spanAscent + span.baselineShift - blockOverhang
			if isEmptyLine {
				// A box on an empty line has no block size, borders and
				// padding or not, and starts at the baseline
				// (AddBoxFragmentPlaceholder, inline/inline_box_state.cc:
				// 514-536 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, from
				// :506 @ feb46ee808abee961e9321277b70b55697d3f8ad).
				spanBlockSize, spanBlockOffset = 0, span.baselineShift
			}
			// Inline span background fragments must paint in flow order (behind
			// text), not via the z-index paint step which would paint ON TOP of
			// text. Reset the copy's position to static for paint purposes.
			bgStyle := span.style
			if span.style.GetPosition() != css.PositionStatic {
				bgStyle = span.style.CloneInFlowFragment()
			}
			bgFrag := &PhysicalFragment{
				Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
					InlineSize: spanInlineSize,
					BlockSize:  spanBlockSize,
				}, wdm.WM)),
				Type:             FragmentBox,
				Style:            bgStyle,
				Node:             span.node,
				WritingDirection: boxWDM,
				BoxData: &PhysicalBoxData{
					Border:    ToPhysicalEdges(geom.Border, boxWDM),
					Padding:   ToPhysicalEdges(geom.Padding, boxWDM),
					Scrollbar: ToPhysicalEdges(geom.Scrollbar, boxWDM),
				},
			}
			// The group span's own background fragments belong to the group
			// they DEFINE; non-group spans composite inside their nearest
			// enclosing group (nil outside any group). Keyed on the
			// InlineItem so paint groups nest via EnclosingPaintGroup.
			if span.item != nil {
				if IsInlinePaintGroup(span.item.Style, span.node) {
					bgFrag.PaintGroup = span.item
				} else {
					bgFrag.PaintGroup = span.item.EnclosingPaintGroup
				}
			}
			pendingBg = append(pendingBg, pendingBgFrag{
				frag: bgFrag,
				offset: LogicalOffset{
					InlineOffset: fragStart,
					BlockOffset:  spanBlockOffset,
				},
				// CSS 2.1 §9.4.3: an inline box moves by its own and its
				// ancestor boxes' relative offsets (ApplyRelativePositioning,
				// inline/inline_box_state.cc:975-977 @ a9f50e522efa).
				// Sticky is scroll-time, not layout-time — leave zero.
				relativeOffset: span.cumulativeRelativeOffset,
				seq:            span.openSeq,
				itemIndex:      span.itemIndex,
			})
		}

		// Add the boxes' runs (visualRuns): a box the bidi reordering splits
		// has more than one.
		positions := make([]float64, len(line.Results)+1)
		positions[0] = alignOffset
		for i := range line.Results {
			r := &line.Results[i]
			positions[i+1] = positions[i] + r.scaledAdvance()
		}
		boxes := lineInlineBoxes(line.Results, order, len(enteringSpanStack))
		var spans []spanEntry
		var open []int
		for k, box := range boxes {
			for len(open) > 0 && boxes[open[len(open)-1]].end <= box.start-1 {
				open = open[:len(open)-1]
			}
			span := spanEntry{openSeq: k}
			if box.openTag >= 0 {
				i := order[box.openTag]
				span.item = line.Results[i].Item
				// CSS Pseudo 4 §3.2: ::first-line style overrides apply to
				// inline spans (and their backgrounds) on the first line.
				span.style = line.Results[i].EffectiveStyle()
				span.baselineShift = baselineShifts.result(i)
				span.textFitScale = boxTextFitScale(boxScales, i)
			} else if item := enteringSpanStack[k]; item != nil {
				span.item, span.style = item, item.Style
				span.baselineShift = baselineShifts.enteringBox(k)
				span.textFitScale = lineScale
			}
			if len(open) > 0 {
				span.cumulativeRelativeOffset = spans[open[len(open)-1]].cumulativeRelativeOffset
			}
			if span.style != nil {
				span.node = span.item.Node
				span.cumulativeRelativeOffset = span.cumulativeRelativeOffset.Add(
					ComputeRelativeOffsetForInline(wdm, relativeAvailableSize, span.style))
			}
			spans = append(spans, span)
			open = append(open, k)
			for _, i := range order[box.start:box.end] {
				relativeOffsets[i] = span.cumulativeRelativeOffset
			}
			if span.style == nil || !inlineBoxPaintsOrContains(span.style, span.node) {
				continue
			}
			ltr := !inlineBoxWritingDirection(span.style, wdm.WM).IsRTL()
			for _, run := range box.visualRuns(line.Results, order, positions, ltr) {
				span.itemIndex = run.place
				span.isFirstFragment, span.isLastFragment = run.hasOpenTag, run.hasCloseTag
				emit(span, run.left, run.right)
			}
		}

		// Flush order: item index, then open order (lowest openSeq first,
		// ancestor-first; the fragments of one span share it).
		sort.SliceStable(pendingBg, func(a, b int) bool {
			if pendingBg[a].itemIndex != pendingBg[b].itemIndex {
				return pendingBg[a].itemIndex < pendingBg[b].itemIndex
			}
			return pendingBg[a].seq < pendingBg[b].seq
		})
	}
	// flushInlineBoxFragments adds the buffered inline box fragments whose
	// item index is at or before line.Results index upTo.
	flushInlineBoxFragments := func(upTo int) {
		for len(pendingBg) > 0 && pendingBg[0].itemIndex <= upTo {
			p := pendingBg[0]
			pendingBg = pendingBg[1:]
			lineBox.AddChild(LogicalLineItem{Fragment: p.frag, Offset: p.offset, RelativeOffset: p.relativeOffset})
		}
	}

	// Position each item within the line: on the line's baseline (maxAscent
	// from the line's block-start), moved by its vertical-align shift
	// (baselineShifts, from computeLineMetricsEx).
	inlinePos := alignOffset
	for i := range line.Results {
		flushInlineBoxFragments(i)
		r := &line.Results[i]
		relativeOffset := relativeOffsets[i]
		// CSS Pseudo 4 §3.2: ::first-line style overrides apply to font/
		// color/vertical-align on this line; consult EffectiveStyle() so a
		// shared InlineItem also appearing on later lines still uses its
		// original style there.
		rStyle := r.EffectiveStyle()
		switch r.Item.fragmentItemType() {
		case InlineItemText:
			scale := r.textFitScale
			if r.TextStart == r.TextEnd || isEmptyLine {
				inlinePos += scale.apply(r.InlineSize)
				continue
			}

			ascent, textHeight := scaledTextFragmentMetrics(rStyle, fonts, wdm, centralBaseline, boxTextFitScale(boxScales, i))

			// The text fragment's baseline sits at the line's maxAscent
			// (LogicalLineBuilder places it at its box's text_top,
			// logical_line_builder.cc:210-240 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), moved with its box
			// by the vertical-align of the inline boxes it is in. The block
			// container's own vertical-align is not one of them: the line box
			// is not aligned (CSS 2.1 §10.8.1; a flex item or table cell).
			blockPos := maxAscent - ascent + baselineShifts.result(i)

			parentNode := textFragmentNode(r.Item.Node)

			// CSS 2.1 §9.4.3: text moves by the relative offsets of the
			// inline boxes enclosing it (relativeOffset). The block container
			// is not one of them: its own parent shifts it.
			textRelativeOffset := relativeOffset
			// A text item of the line is the base of no ruby column with an
			// annotation (emitRubyColumnFragments emits those).
			annotationMetrics := textEmphasisAnnotationMetrics(r, wdm, fonts, nil)
			emitSegment := func(segment orientationSegment, bidiLevel int, tds []css.AppliedTextDecoration, size, offset float64) *PhysicalFragment {
				inlineSize := scale.apply(segment.size)
				frag := &PhysicalFragment{
					Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
						InlineSize: inlineSize,
						BlockSize:  textHeight,
					}, wdm.WM)),
					Type:              FragmentText,
					TextContent:       segment.text,
					TextShapeResult:   segment.shapeResult,
					TextFitScale:      scale,
					TextNode:          r.Item.Node,
					BidiLevel:         bidiLevel,
					Node:              parentNode,
					Style:             segment.style,
					WritingDirection:  wdm,
					PaintGroup:        flPaintGroup(r.Item.EnclosingPaintGroup),
					AnnotationMetrics: annotationMetrics,
					itemResult:        r,
				}
				// LOU-149 Phase 4: stamp per-fragment decorating-box metadata so
				// the painter draws a continuous line across bidi-split, line-
				// wrapped, and nested-inline fragments instead of restarting at
				// each fragment boundary.
				frag.AppliedTextDecorations = segment.decorations(tds, size)

				lineBox.AddChild(LogicalLineItem{
					Fragment:       frag,
					InlineItem:     r.Item,
					Offset:         LogicalOffset{InlineOffset: offset + scale.apply(segment.offset), BlockOffset: blockPos},
					RelativeOffset: textRelativeOffset,
					InlineSize:     inlineSize,
				})
				return frag
			}
			decorations := decoratingBoxMetadata[r.Item]

			// addUnshown adds a fragment of the text that shows nothing.
			addUnshown := func(fragment PhysicalFragment, offset float64) {
				lineBox = append(lineBox, unshownTextItem(fragment, r.Item, rStyle, wdm, textHeight,
					LogicalOffset{InlineOffset: offset, BlockOffset: blockPos}, textRelativeOffset))
			}
			emitHyphen := func() {
				if !r.hyphen.added {
					return
				}
				level := r.hyphenBidiLevel(rStyle)
				offset, size := r.hyphenOffset(), r.hyphen.inlineSize
				if r.hyphen.text == "" {
					addUnshown(PhysicalFragment{HyphenOf: r.Item.Node}, inlinePos+scale.apply(offset))
					return
				}
				tds := r.partDecorations(decorations, rStyle, offset, size)
				hyphenStyle := unspacedStyle(rStyle)
				shapeResult := textShapeResult(r.hyphen.text, hyphenStyle, level, fonts)
				for _, segment := range segmentFontOrientation(r.hyphen.text, size, hyphenStyle, shapeResult, level, fonts) {
					frag := emitSegment(segment, level, tds, size, inlinePos+scale.apply(offset))
					frag.TextNode, frag.HyphenOf, frag.HyphenIsLineLeft = nil, r.Item.Node, r.hyphenLeft()
					frag.TextFitScale = scale.ofHyphen()
				}
			}
			// A line's fragments are in visual order.
			if r.hyphenLeft() {
				emitHyphen()
			}
			// CSS Text 3 §5.2: a soft hyphen (U+00AD) does not show itself;
			// where the line breaks at it, the hyphen follows.
			laid := itemsData.TextContent[r.TextStart:r.TextEnd]
			offsets := textOffsets.of(r.Item, r.TextStart, r.TextEnd)
			textOffset, textSize := r.textSpan()
			textPos := inlinePos + scale.apply(textOffset)
			if content := shownText(laid); content == "" {
				addUnshown(PhysicalFragment{TextNode: r.Item.Node, TextOffset: offsets}, textPos)
			} else {
				tds := r.partDecorations(decorations, rStyle, textOffset, textSize)
				shapeResult := r.fragmentShapeResult(itemsData.TextContent, content, fonts)
				for _, segment := range segmentFontOrientation(content, textSize, rStyle, shapeResult, r.Item.BidiLevel, fonts) {
					frag := emitSegment(segment, r.Item.BidiLevel, tds, textSize, textPos)
					frag.setTextRange(offsets, laid, segment.start, segment.start+len(segment.text))
				}
			}
			if !r.hyphenLeft() {
				emitHyphen()
			}

		case InlineItemOpenRubyColumn:
			// CSS Ruby Phase 2: paint the base + annotation sub-line
			// glyphs at the column's current inline position. The
			// outer line's metrics already include the
			// annotation contribution on each side (RubyBlockPositionCalculator
			// adjusted it above in Step 1). See inline_layout_ruby.go.
			if r.RubyColumn != nil {
				// The line's annotations of one level are one ruby line and
				// share one baseline. The first level of a side sits on the
				// em height of the base items of its ruby columns, measured
				// from the baseline without line-height leading, and each
				// further level on the one before
				// (RubyBlockPositionCalculator.PlaceLines).
				// The inline boxes the column is in move its base by their
				// vertical-align; the annotation is on its ruby line, which
				// PlaceLines put past every column's moved base.
				baseBlockBaseline := maxAscent + baselineShifts.result(i)
				rubyColumnEmitter{
					rbpc:            &rbpc,
					lineHeight:      lineHeight,
					maxAscent:       maxAscent,
					textContent:     itemsData.TextContent,
					textOffsets:     textOffsets,
					wdm:             wdm,
					fonts:           fonts,
					centralBaseline: centralBaseline,
					lineBox:         &lineBox,
					decorations:     decoratingBoxMetadata,
					atomicInlines: subLineAtomicInlines{
						lineBox:               rubyLineBox,
						relativeAvailableSize: relativeAvailableSize,
						containers:            atomicInlineContainers,
						oofCandidates:         &lineOOFCandidates,
					},
				}.emitRubyColumnFragments(
					r.RubyColumn,
					inlinePos+r.RubyColumn.lineLeftMargin(line.BaseDirection),
					r.spacingBefore,
					subLinePlacement{
						blockBaseline:  baseBlockBaseline,
						atomicBaseline: baseBlockBaseline,
						isBaseLine:     true,
					},
					relativeOffset,
					nil,
				)
			}
			inlinePos += r.InlineSize
			continue
		case InlineItemAtomicInline:
			// Apply inline-start margin before the child. For RTL items
			// (odd BidiLevel) that have been visually reversed by BIDI
			// reordering, InlineStart is the physical-right side of the item.
			// In visual (left-to-right) placement order, the physical-right is
			// the trailing side, so InlineEnd comes first (leading gap) and
			// InlineStart comes last (trailing gap).
			itemIsRTL := r.Item.Direction() == DirectionRTL
			if itemIsRTL {
				inlinePos += r.Margins.InlineEnd
			} else {
				inlinePos += r.Margins.InlineStart
			}
			if r.LayoutResult != nil {
				childLogical := NewLogicalFragment(wdm, r.LayoutResult.Fragment)
				blockSize := childLogical.BlockSize()
				// The atomic inline's baseline sits at the line's maxAscent
				// (blink::LogicalLineBuilder::PlaceLayoutResult's line_top =
				// margins.line_over - metrics.ascent, logical_line_builder.cc:
				// 506-528 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), moved by
				// its own vertical-align and that of the inline boxes it is in
				// (InlineLayoutStateStack::ApplyBaselineShift). CSS 2.1 §10.8.1.
				ascent := atomicInlineAscent(r, blockSize, wdm, centralBaseline)
				blockPos := maxAscent - ascent + baselineShifts.result(i)
				// Justification's space before the box comes after its
				// margin (LogicalLineBuilder::PlaceAtomicInline, inline/
				// logical_line_builder.cc:487-489 @
				// feb46ee808abee961e9321277b70b55697d3f8ad).
				offset := LogicalOffset{InlineOffset: inlinePos + r.spacingBefore, BlockOffset: blockPos}
				// Atomic inlines composite inside the paint group of their
				// nearest enclosing group inline, like text runs and floats.
				// On a ::first-line with group opacity, the synthetic first-line
				// group is that enclosing group (LOU-305).
				r.LayoutResult.Fragment.PaintGroup = flPaintGroup(r.Item.EnclosingPaintGroup)
				r.LayoutResult.Fragment.itemResult = r
				// CSS 2.1 §9.4.3: an atomic inline moves by its own relative
				// offset (PlaceRelativePositionedItems, inline/
				// inline_layout_algorithm.cc:225-235 @ a9f50e522efa) and its
				// enclosing inline boxes'. Sticky is scroll-time, not
				// layout-time.
				atomicRelativeOffset := relativeOffset.Add(
					ComputeRelativeOffsetForInline(wdm, relativeAvailableSize, r.Item.Style))
				lineBox.AddChild(LogicalLineItem{
					Fragment:       r.LayoutResult.Fragment,
					InlineItem:     r.Item,
					LayoutResult:   r.LayoutResult,
					Offset:         offset,
					RelativeOffset: atomicRelativeOffset,
					InlineSize:     r.InlineSize,
				})
				propagateAtomicInlineOOFCandidates(r, wdm, offset.Add(atomicRelativeOffset),
					atomicInlineContainers, &lineOOFCandidates)
			}
			// Advance past content + trailing margin, skip default advance.
			// For RTL items, InlineStart is the trailing (physical-right) gap.
			if itemIsRTL {
				inlinePos += r.InlineSize + r.Margins.InlineStart
			} else {
				inlinePos += r.InlineSize + r.Margins.InlineEnd
			}
			continue

		case InlineItemFloat:
			// Floats are positioned by the parent block formatting context.
			continue

		case InlineItemControl:
			// A forced break or a break opportunity: nothing to position.
			// A forced break has a fragment that shows nothing
			// (PlaceControlItem, logical_line_builder.cc:409-450 @
			// feb46ee808abee961e9321277b70b55697d3f8ad). That of a <br> is
			// only for the ellipsis that may go next to it.
			item := r.Item
			if item.TextType == TextItemForcedLineBreak && item.Node != nil && (item.Node.Type == html.TextNode || truncator != nil) {
				fragment := PhysicalFragment{IsLineBreak: true}
				if item.Node.Type == html.TextNode {
					fragment.TextNode, fragment.TextOffset = item.Node, textOffsets.of(item, item.StartOffset, item.EndOffset)
				}
				ascent, textHeight := scaledTextFragmentMetrics(rStyle, fonts, wdm, centralBaseline, boxTextFitScale(boxScales, i))
				lineBreak := unshownTextItem(fragment, item, rStyle, wdm, textHeight, LogicalOffset{InlineOffset: inlinePos, BlockOffset: maxAscent - ascent + baselineShifts.result(i)}, relativeOffset)
				lineBreak.InlineItem = item
				lineBox = append(lineBox, lineBreak)
			}
			continue
		}

		inlinePos += r.textFitScale.apply(r.InlineSize)
	}
	flushInlineBoxFragments(len(line.Results))

	// Truncate the line for 'text-overflow' (InlineLayoutAlgorithm::
	// CreateLine, inline/inline_layout_algorithm.cc:447-457 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// The line box is as wide as its content (ComputeInlinePositions'
	// extent, inline/inline_layout_algorithm.cc:380, :622 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the text-align offset
	// moves the line box, not its children (:479-486): the children are
	// placed relative to the line box's start, and the caller adds
	// lineOffset to the line box's offset.
	inlineSize := max(inlinePos-alignOffset, 0)
	// Hanging white space is outside the line box: the box is narrower by
	// it, and in an RTL line, where it hangs off the line-left edge, the
	// box starts after it (InlineLayoutAlgorithm::CreateLine, :378-387,
	// with AdjustLineOffsetForHanging, :303-311, same SHA).
	lineOffset := alignOffset
	if line.HangWidth != 0 {
		inlineSize = max(inlineSize-line.HangWidth, 0)
		if line.BaseDirection == DirectionRTL {
			lineOffset += line.HangWidth
		}
		lineBuilder.SetHangInlineSize(line.HangWidth)
	}
	if truncator != nil {
		inlineSize = truncator.TruncateLine(inlineSize, &lineBox, LineBoxPlacement{
			LineOffsetForTextAlign: alignOffset,
			MaxAscent:              maxAscent,
			WritingDirection:       wdm,
			CentralBaseline:        centralBaseline,
			PaintGroup:             flPaintGroup(nil),
		})
	}
	lineBuilder.SetInlineSize(inlineSize)
	markTextOnLineEnds(lineBox, line.Results, enteringSpanStack, itemsData, fonts)
	// The items that show nothing are no children of the line box; each that
	// is of a text, so not a <br>, is kept with the number of children before it.
	type unshownItem struct {
		before int
		item   LogicalLineItem
	}
	var unshown []unshownItem
	children := 0
	for _, c := range lineBox {
		c.Offset.InlineOffset -= lineOffset
		if c.Fragment.showsNothing {
			if !isBRItem(c.InlineItem) {
				unshown = append(unshown, unshownItem{children, c})
			}
			continue
		}
		children++
		lineBuilder.AddChildWithRelativeOffset(c.Fragment, c.Offset, c.RelativeOffset)
	}

	result := lineBuilder.Build()
	result.Fragment.IsEmptyLineBox = isEmptyLine
	result.Fragment.BaseDirection = line.BaseDirection
	result.Fragment.HasSoftWrapToNextLine = !line.IsLastLine && !line.HasForcedBreak
	result.Fragment.HasForcedBreak = line.HasForcedBreak && slices.ContainsFunc(line.Results, func(r InlineItemResult) bool {
		return r.Item.TextType == TextItemForcedLineBreak
	})
	conv := NewConverter(lineWDM, geomSizeToOld(result.Fragment.Size))
	for _, u := range unshown {
		offset := conv.ToPhysicalOffset(u.item.Offset.Add(u.item.RelativeOffset), geomSizeToOld(u.item.Fragment.Size))
		result.Fragment.unshown = append(result.Fragment.unshown, unshownFragment{u.before, ChildLink{
			Offset:   geometry.PhysicalOffsetFromF64Round(offset.X, offset.Y),
			Fragment: u.item.Fragment,
		}})
	}
	return result.Fragment, lineHeight, maxAscent, lineOffset, lineOOFCandidates
}

// atomicInlineLineTop is the block offset of an atomic inline's border box in
// a ruby sub-line's line box, before any vertical-align length shift: the
// line-over or line-under edge for vertical-align top / bottom, the line's
// middle for middle, and otherwise its baseline on the line's (maxAscent from
// the line's block-start). The baseline case is blink::LogicalLineBuilder::
// PlaceLayoutResult's line_top = margins.line_over - metrics.ascent
// (third_party/blink/renderer/core/layout/inline/logical_line_builder.cc:
// 506-528 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). CSS 2.1 §10.8.1.
//
// no Blink analog for the rest: Blink applies an atomic inline's
// vertical-align in a ruby base as anywhere else
// (InlineLayoutStateStack::ApplyBaselineShift, which createLineBoxEx's own
// items go through). The ruby sub-line emitter does not run the box state
// stack yet (css-ruby decision log S25), so it aligns the atomic inlines of
// a ruby base or annotation with this.
func atomicInlineLineTop(r *InlineItemResult, blockSize, lineHeight, maxAscent float64, wdm WritingDirectionMode, centralBaseline bool) float64 {
	va := atomicInlineVerticalAlign(r.Item)
	// top / bottom align to the line-over / line-under edge, mapped to
	// block sides as for text.
	atBlockStart, atBlockEnd := lineToBlockSides(wdm, va == css.VerticalAlignTop, va == css.VerticalAlignBottom)
	switch {
	case atBlockStart:
		// The margin box's block-start edge on the line box's; the border
		// box starts after the block-start margin.
		return r.Margins.BlockStart
	case atBlockEnd:
		// The margin box's block-end edge on the line box's.
		return lineHeight - blockSize - r.Margins.BlockEnd
	case va == css.VerticalAlignMiddle:
		// The margin box centred in the line box.
		marginBoxSize := blockSize + r.Margins.BlockStart + r.Margins.BlockEnd
		return (lineHeight-marginBoxSize)/2 + r.Margins.BlockStart
	default:
		// The atomic inline's baseline sits at the line's maxAscent.
		ascent := atomicInlineAscent(r, blockSize, wdm, centralBaseline)
		return maxAscent - ascent
	}
}

// atomicInlineVerticalAlign is the vertical-align that places an atomic
// inline on its line: its style's, except for the box of combined text,
// which the `middle` of its style (css.AdjustStyleForCombinedText) does not
// move. Mirrors the LayoutTextCombine test of
// InlineLayoutStateStack::ApplyBaselineShift (core/layout/inline/
// inline_box_state.cc:1219-1225 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// for the atomic inlines louis14 does not place through the box state stack.
func atomicInlineVerticalAlign(item *InlineItem) css.VerticalAlign {
	if item.Style == nil || item.LayoutNode.IsTextCombine() {
		return css.VerticalAlignBaseline
	}
	return item.Style.GetVerticalAlign()
}

// propagateAtomicInlineOOFCandidates appends to out the out-of-flow
// descendants an atomic inline's layout left for an ancestor: abs/fixed
// children of the inline-block that need to reach the nearest positioned
// ancestor (or the root), shifted by offset (the atomic inline's offset in
// the line, relative offset included) and its border + padding. Mirrors
// Blink's line box builder propagating the atomic inline's result
// (blink::FragmentBuilder::PropagateOOFPositionedInfo,
// third_party/blink/renderer/core/layout/fragment_builder.cc:762 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 keeps the line
// builder's forced-LTR coordinates out of it.
func propagateAtomicInlineOOFCandidates(r *InlineItemResult, wdm WritingDirectionMode, offset LogicalOffset, containers map[*InlineItem]AtomicInlineContainers, out *[]OutOfFlowCandidate) {
	if len(r.LayoutResult.PropagatedOOFCandidates) == 0 || r.Item.Style == nil {
		return
	}
	childGeom := ComputeFragmentGeometry(r.Item.Style, wdm)
	offset.InlineOffset += childGeom.Border.InlineStart + childGeom.Padding.InlineStart
	offset.BlockOffset += childGeom.Border.BlockStart + childGeom.Padding.BlockStart
	for _, cand := range r.LayoutResult.PropagatedOOFCandidates {
		adj := cand
		if adj.InlineContainer == nil {
			adj.InlineContainer = containers[r.Item].For(adj)
		}
		adj.StaticPosition.Offset = adj.StaticPosition.Offset.Add(offset)
		*out = append(*out, adj)
	}
}

// lineRelativeAscentDescent returns a font's ascent and descent measured from
// the baseline toward the line-over and line-under edges. On the alphabetic
// baseline these are the font's integer ascent and descent; on the central
// baseline Blink splits FontMetrics::Height() as Height() - Height() / 2 on
// the line-over side and Height() / 2 on the line-under side
// (FontMetrics::IntAscentInternal, platform/fonts/font_metrics.cc:193-194 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the split InlineBoxState::
// ComputeTextMetrics uses for both the line box and the text fragment
// (core/layout/inline/inline_box_state.cc:130-136 @ same SHA).
func lineRelativeAscentDescent(fontSize float64, fontPath string, reg *text.FontRegistry, centralBaseline bool) (ascent, descent float64) {
	ascent = text.FontAscentFromFont(fontSize, fontPath, reg)
	descent = text.FontDescentFromFont(fontSize, fontPath, reg)
	if centralBaseline {
		height := ascent + descent
		descent = CentralBaselineUnderSide(height)
		ascent = height - descent
	}
	return ascent, descent
}

// blockAscentDescent is lineRelativeAscentDescent measured toward the line's
// block-start and block-end edges instead (WritingDirectionMode.lineToBlock).
func blockAscentDescent(fontSize float64, fontPath string, reg *text.FontRegistry, wdm WritingDirectionMode, centralBaseline bool) (ascent, descent float64) {
	return wdm.lineToBlock(lineRelativeAscentDescent(fontSize, fontPath, reg, centralBaseline))
}

// leadingAscentDescent is blockAscentDescent plus the leading lineHeight
// adds around the font's height (FontHeight::AddLeading with
// CalculateLeadingSpace, core/layout/inline/inline_box_state.cc:148-150 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the half-leading can be
// negative.
func leadingAscentDescent(fontSize float64, fontPath string, lineHeight float64, reg *text.FontRegistry, wdm WritingDirectionMode, centralBaseline bool) (ascent, descent float64) {
	ascent, descent = blockAscentDescent(fontSize, fontPath, reg, wdm, centralBaseline)
	ascLeading, descLeading := blockLeadingSpace(lineHeight, ascent+descent, wdm)
	return ascent + ascLeading, descent + descLeading
}

// CentralBaselineUnderSide is the part of a font box of the given height on
// the line-under side of the central baseline: Height() / 2 in integer
// arithmetic (FontMetrics::Descent / IntAscentInternal,
// platform/fonts/font_metrics.cc:193-194 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In vertical text the line-under
// side is the physical left, so it is also the central baseline's offset from
// a text fragment's left edge.
func CentralBaselineUnderSide(height float64) float64 {
	return math.Floor(height / 2)
}

// textMetricsWithUsedFonts is the height that a text set in usedFonts gives its
// box: the text metrics of its style, and under line-height: normal those of
// each other font it is drawn in, with the leading of its own line spacing
// (InlineBoxState::AccumulateUsedFonts, core/layout/inline/
// inline_box_state.cc:248-264, called per text item by LogicalLineBuilder,
// logical_line_builder.cc:239-240 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// CSS Pseudo 4 §3.2.1: font-size and line-height are first-line allowed, so
// style is the effective one of the text on its line.
func (s *InlineLayoutStateStack) textMetricsWithUsedFonts(style *css.Style, usedFonts []string) text.FontHeight {
	if style == nil {
		return s.fontHeight(style)
	}
	metrics, _ := s.textMetricsOf(style)
	if !style.IsLineHeightNormal() {
		return metrics
	}
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	primaryPath := resolvePrimaryFontPath(style, s.fonts)
	for _, font := range usedFonts {
		if font == primaryPath {
			continue
		}
		metrics.Unite(s.usedFontMetrics(fontSize, font))
	}
	return metrics
}

// growLineForAnnotations grows a line's metrics (computeLineMetricsEx's) to
// hold its ruby annotations and text-emphasis marks. The line's height is
// then what Blink calls its total block size, with the overflow of the
// annotations (LineInfo::ComputeTotalBlockSize, inline/line_info.cc:536-544 @
// a9f50e52, :525-533 @ feb46ee8). It returns where the ruby lines are, and the
// line box before it grew: Blink's line_box_metrics, which ruby lines are
// placed against and the atomic inlines of a ruby base are aligned in
// (rubyBaseAtomicInlineBlockOffset).
func growLineForAnnotations(line *LineInfo, wdm WritingDirectionMode, fonts text.FontConfig, centralBaseline bool, quirk *lineHeightQuirk, baselineShifts lineBaselineShifts, maxAscent, maxDescent *float64) (rbpc RubyBlockPositionCalculator, lineBox rubyLineBoxMetrics) {
	lineBox = rubyLineBoxMetrics{ascent: *maxAscent, descent: *maxDescent}

	// Grow the line to hold its ruby annotations: the over ones are stacked
	// on the line-over side of the base, level by level, and the
	// `ruby-position: under` ones on the line-under side
	// (blink::InlineLayoutAlgorithm::CreateLine, core/layout/inline/
	// inline_layout_algorithm.cc:409-435 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
	//
	//	RubyBlockPositionCalculator calculator;
	//	calculator.GroupLines(column_list)
	//	    .PlaceLines(*line_box, line_box_metrics)
	//	    .AddLinesTo(*line_container);
	//	annotation_metrics = calculator.AnnotationMetrics();
	//
	// The builder makes the columns of the ones in line.Results, in the
	// line's logical order.
	if len(line.RubyColumns) > 0 {
		builder := logicalRubyColumnBuilder{
			lineBoxMetrics:  lineBox,
			wdm:             wdm,
			fonts:           fonts,
			centralBaseline: centralBaseline,
			lineHeightQuirk: quirk != nil,
		}
		columnList, unannotated := builder.build(line, baselineShifts)
		annoAsc, annoDesc := rbpc.GroupLines(columnList).PlaceLines(unannotated, lineBox.lineRelative(wdm)).AnnotationMetrics()
		// Where each column's annotations end, for the text-emphasis marks
		// on its base (`calculator.UpdateColumnLayoutAnnotationMetrics(
		// column_list)`, inline_layout_algorithm.cc:418-420, same SHA).
		rbpc.UpdateColumnLayoutAnnotationMetrics(columnList)

		// Mirror Blink's `ComputeAnnotationOverflow` at
		// `core/layout/inline/ruby_utils.cc:748-810 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b`: the annotations
		// occupy existing half-leading first; the line grows only
		// by the amount they overflow the side they are on.
		// Under tall line-heights, the annotation fits inside the
		// natural leading and the line does not grow at all.
		//
		// annoAsc is measured from the baseline: the em height of the
		// base items of the line's first-level over ruby columns plus
		// the ruby lines above it (PlaceLines). If it exceeds the
		// line-over side, grow that side by the deficit (growLineSides:
		// maxAscent, or maxDescent in vertical-lr). annoDesc is the same
		// on the line-under side, where Blink carries the deficit to the
		// next line or the end of the block as the line's block-end
		// annotation overflow (InlineLayoutAlgorithm::
		// SetAnnotationOverflow, inline_layout_algorithm.cc:981-1016,
		// same SHA); louis14 grows the line box on both sides.
		growLineSides(annoAsc, annoDesc, wdm, maxAscent, maxDescent)
	}

	// CSS Text Decor 3 §3.4: text-emphasis marks occupy block-axis space
	// like ruby annotations — the line grows only by the amount the mark
	// overflows the existing half-leading, the same rule as the ruby block
	// above, on the side the marks are on — see emphasisMarkOutsetsFromLine.
	emphasisOver, emphasisUnder := emphasisMarkOutsetsFromLine(line, wdm, fonts, centralBaseline, &rbpc)
	growLineSides(emphasisOver, emphasisUnder, wdm, maxAscent, maxDescent)
	return rbpc, lineBox
}

// growLineSides grows the line's metrics so that over fits between the
// baseline and its line-over edge and under between the baseline and its
// line-under edge. louis14 measures maxAscent from the line's block-start,
// which is line-over except in the flipped-lines mode (vertical-lr), where
// line-over is block-end and maxDescent holds it; Blink maps annotation
// overflow the same way (InlineLayoutAlgorithm, core/layout/inline/
// inline_layout_algorithm.cc:981-992 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// A reach of 0 is a side with no annotation and no mark, which keeps its
// metric even where that is negative (a side that ends short of the
// baseline, as under `line-height: 0`): Blink reports overflow only on a
// side that has an annotation or a mark (has_over_annotation,
// has_under_annotation, has_over_emphasis, has_under_emphasis in
// ComputeAnnotationOverflow, core/layout/inline/ruby_utils.cc:731-734, set at :777-781
// and :816-825 and read at :850-857, same SHA).
func growLineSides(over, under float64, wdm WritingDirectionMode, maxAscent, maxDescent *float64) {
	blockStart, blockEnd := wdm.lineToBlock(over, under)
	if blockStart != 0 {
		*maxAscent = max(*maxAscent, blockStart)
	}
	if blockEnd != 0 {
		*maxDescent = max(*maxDescent, blockEnd)
	}
}

// annotationBlockStart is the block-start offset within the line of a ruby
// line annotationHeight tall that starts start past the baseline (maxAscent
// from the line's block-start) on its side of the base (rubyLine.start: the
// em height of the base for the first level of a side): kept inside the line
// box. The line-over side is the block-start and the line-under side the
// block-end, except in vertical-lr, where they are the other way round.
func annotationBlockStart(maxAscent, start, annotationHeight, lineHeight float64, side RubyPosition, wdm WritingDirectionMode) float64 {
	if wdm.IsFlippedLines() != (side == RubyPositionUnder) {
		return math.Min(maxAscent+start, math.Max(0, lineHeight-annotationHeight))
	}
	return math.Max(0, maxAscent-start-annotationHeight)
}

// textFragmentMetrics returns the distance from a text fragment's block-start
// edge to the baseline, and its block size. Blink sizes a
// text fragment from the primary font's integer metrics rather than the em
// box: text_top = -ascent, text_height = ascent + descent
// (InlineBoxState::ComputeTextMetrics, core/layout/inline/inline_box_state.cc:
// 130-136 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; placed by
// LogicalLineBuilder, logical_line_builder.cc:262-266 @ same SHA). This box
// (ascent + descent around the baseline) is the "font box" that inline
// background bands also use, and it has the font face's ascent-override and
// descent-override: paint puts the baseline at the same ascent
// (Renderer.fontAscentAndDescent).
func textFragmentMetrics(style *css.Style, fonts text.FontConfig, wdm WritingDirectionMode, centralBaseline bool) (ascent, height float64) {
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	ascent, descent := blockAscentDescent(fontSize, resolvePrimaryFontPath(style, fonts), fonts.Registry, wdm, centralBaseline)
	return ascent, ascent + descent
}

// lineBaselineShifts is how far vertical-align moves a line's items in the
// block direction, toward the block-end, from where they sit on the line's
// baseline: results by line.Results index, and entering by the index of an
// inline box that is open from an earlier line, for its box fragment.
type lineBaselineShifts struct {
	results, entering []float64
	// boxScales is LineInfo.boxTextFitScales. Under the line-height quirk an open
	// tag has findTextScale's scale instead, and a text or a control its box's
	// textMetricsScale. Nil on a line that is not scaled.
	boxScales []*TextFitScale
	// textFit is where the baselines are painted, on a line text-fit scales.
	textFit *textFitBaselines
}

// result is the shift of line.Results[i].
func (s lineBaselineShifts) result(i int) float64 {
	if i < len(s.results) {
		return s.results[i]
	}
	return 0
}

// enteringBox is the shift of the box fragment of the i-th inline box open
// from an earlier line.
func (s lineBaselineShifts) enteringBox(i int) float64 {
	if i < len(s.entering) {
		return s.entering[i]
	}
	return 0
}

// computeLineMetricsEx places a line's items in the block direction: it
// returns the line box's extent from its baseline toward the block-start
// (maxAscent) and the block-end (maxDescent), and how far vertical-align
// moves each item from the baseline (shifts). The line box height is
// maxAscent + maxDescent.
//
// It is the block-direction half of blink::LogicalLineBuilder::CreateLine
// (third_party/blink/renderer/core/layout/inline/logical_line_builder.cc:
// 61-198 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the item results are
// handled in logical order (HandleItemResults, :200-352) against the stack
// of open inline boxes (InlineLayoutStateStack), each box's metrics are
// united into its parent's when it closes, moved by its vertical-align, and
// the line box's metrics are what is left at the bottom of the stack
// (OnEndPlaceItems). CSS 2.1 §10.8.
//
// lineStyle is the root inline box's style, whose "strut" (CSS 2.1 §10.8.1)
// is the line's minimum: the block container's style, or its ::first-line
// style on the first line (InlineLayoutStateStack.OnBeginPlaceItems).
// enteringSpanStack are the inline boxes still open from earlier lines,
// outermost first. percentageBase resolves an inline box's percentage
// padding.
//
// Under line-height: normal each InlineItemText run unites the metrics of the
// fonts its text is set in.
//
// quirk is the line's line-height quirk (InlineLayoutStateStack.quirk).
func computeLineMetricsEx(line *LineInfo, wdm WritingDirectionMode, fonts text.FontConfig, centralBaseline bool, quirk *lineHeightQuirk, lineStyle *css.Style, enteringSpanStack []*InlineItem, percentageBase float64) (maxAscent, maxDescent float64, shifts lineBaselineShifts) {
	states := InlineLayoutStateStack{wdm: wdm, fonts: fonts, centralBaseline: centralBaseline, percentageBase: percentageBase, quirk: quirk}
	openBoxes := enteringSpanStack
	if quirk != nil && len(quirk.reopenedBoxes) > 0 {
		openBoxes = slices.Concat(openBoxes, quirk.reopenedBoxes)
	}
	enteringPlaceholders := states.OnBeginPlaceItems(lineStyle, openBoxes, line.textFitScale)[:len(enteringSpanStack)]
	if quirk != nil {
		states.rebuildTextFitScales(line)
		// "List items trigger strict line height, i.e. we make room for the
		// line box strut, for *every* line": in the innermost open box, and
		// not on a line with a ::first-line style, which is no list item's
		// (logical_line_builder.cc:144-155 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		if !quirk.useFirstLineStyle && lineStyle != nil && lineStyle.IsListItemDisplay() {
			box := states.current()
			states.ComputeTextMetrics(box, lineStyle, cmp.Or(box.style, lineStyle), quirk.findTextScale(line, quirk.startItem, 0))
		}
		// LogicalLineBuilder::PlaceListMarker (:683-691, same SHA).
		states.EnsureTextMetrics(&states.stack[0], quirk.outsideMarker, quirk.outsideMarker, nil)
	}
	boxScales := line.boxTextFitScales()
	// resultItems[i] is the index in the line's items of line.Results[i],
	// or -1 for a result that adds none.
	resultItems := make([]int, len(line.Results))
	for i := range resultItems {
		resultItems[i] = -1
	}

	// atomicInlineMetrics is atomicInlineBaselineMetrics of a laid-out atomic
	// inline, which blink::LogicalLineBuilder::PlaceLayoutResult unites into
	// its box state (logical_line_builder.cc:506-528 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); not ok without a layout.
	atomicInlineMetrics := func(r *InlineItemResult) (text.FontHeight, bool) {
		if r.LayoutResult == nil {
			return text.FontHeight{}, false
		}
		if quirk != nil && r.Item.LayoutNode.IsTextCombine() {
			// "The metrics should be as text instead of atomic inline box"
			// (PlaceAtomicInline, logical_line_builder.cc:487-495 @
			// feb46ee808abee961e9321277b70b55697d3f8ad): of its parent's
			// style, also on a line with a ::first-line style.
			if parent := r.Item.LayoutNode.Parent(); parent != nil && parent.Style() != nil {
				metrics, _ := states.textMetricsOf(parent.Style())
				return metrics, true
			}
		}
		blockSize := NewLogicalFragment(wdm, r.LayoutResult.Fragment).BlockSize()
		return atomicInlineBaselineMetrics(r, blockSize, wdm, centralBaseline), true
	}

	// tagHasTextMetrics reports whether an open or close tag gives its box the
	// text metrics of its style: every tag does ("even empty inlines influence
	// the line height"), but under the line-height quirk only one that is not
	// empty (LogicalLineBuilder::HandleOpenTag and HandleCloseTag, core/layout/
	// inline/logical_line_builder.cc:372, :392-397 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	tagHasTextMetrics := func(item *InlineItem) bool {
		return quirk == nil || !isEmptyTagItem(item, wdm.WM, percentageBase)
	}

	// ensureControlMetrics gives box, the one a control is in, its text metrics
	// under the line-height quirk, where nothing before the control has given
	// it any (LogicalLineBuilder::PlaceControlItem, logical_line_builder.cc:
	// 440-444 @ feb46ee808abee961e9321277b70b55697d3f8ad): the line-height is
	// the control's own. A control is a text in Blink, whose ::first-line style
	// is its parent's (LayoutObject::FirstLineStyleWithoutFallback,
	// core/layout/layout_object.cc:4860-4864, same SHA).
	ensureControlMetrics := func(box *InlineBoxState, r *InlineItemResult) {
		if quirk == nil || r.Item.isGeneratedForLineBreak || r.TextEnd <= r.TextStart || box.HasMetrics() {
			return
		}
		style := r.Item.Style
		if quirk.useFirstLineStyle {
			style = box.style
		}
		states.EnsureTextMetrics(box, style, box.style, nil)
	}

	// hasText reports whether r is a text with characters on Blink's line: the
	// standards path does not count those that StripBidiControls removed.
	hasText := func(r *InlineItemResult) bool {
		return r.TextEnd > r.TextStart || quirk != nil && r.hasOnlyBidiControls()
	}

	// alignedInBase are the line's top- and bottom-aligned atomic inlines in
	// ruby bases, under the quirk, as items of the line (InlineLayoutStateStack.
	// AddItem). columnItem is the item of the line's column that is handled.
	type alignedAtomicInline struct {
		result           *InlineItemResult
		item, columnItem int
	}
	var alignedInBase []alignedAtomicInline
	var columnItem int

	// handleRubyBase unites the item results of a ruby column's base line
	// into the box that is open where the column starts: Blink handles them
	// by re-entering the line's own HandleItemResults
	// (blink::LogicalLineBuilder::PlaceRubyColumn,
	// core/layout/inline/logical_line_builder.cc:598-600 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). So the base's inline
	// boxes, text and atomic inlines join the line box as any others do
	// (HandleOpenTag :355-370, the text branch of HandleItemResults
	// :210-240, PlaceLayoutResult :506-528), and so does a ruby nested in
	// the base (:289-291). The annotation lines are lines of their own and
	// do not.
	//
	// no Blink analog for what it leaves out: Blink opens the base's inline
	// boxes on the line's stack, so their vertical-align applies as
	// anywhere else. louis14's ruby sub-line emitter still puts the base's
	// text and inline boxes on the baseline, and
	// RubyBlockPositionCalculator.PlaceLines grows the line from the
	// baseline by the base's em height. So here a base inline box is not
	// shifted, and a top/bottom-aligned inline box or text run of a base
	// adds nothing to the line until the emitter aligns it (css-ruby
	// decision log S25). An atomic inline's own vertical-align: top / bottom
	// or length is applied by the emitter (rubyBaseAtomicInlineBlockOffset):
	// here a top/bottom one waits for the box it is aligned in, under the
	// quirk as an item of the line, and a length moves the metrics as it moves
	// the box (ApplyBaselineShift, inline_box_state.cc:1306-1314,
	// :1349-1352 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	//
	// boxes are the box the column is in and above it the inline boxes of the
	// bases that are open where base starts. What is in a box is united into
	// all of them, so that a control finds whether its own box has metrics.
	//
	// items are the items that the column is one of, under the line-height quirk.
	var handleRubyBase func(column *InlineItemResult, items []*InlineItem, boxes []*InlineBoxState)
	handleRubyBase = func(column *InlineItemResult, items []*InlineItem, boxes []*InlineBoxState) {
		if column.RubyColumn == nil || column.RubyColumn.BaseLine == nil {
			return
		}
		base := column.RubyColumn.BaseLine.Results
		unite := func(metrics text.FontHeight) {
			for _, box := range boxes {
				box.metrics.Unite(metrics)
			}
		}
		uniteTagMetrics := func(r *InlineItemResult) {
			if style := r.EffectiveStyle(); style != nil && tagHasTextMetrics(r.Item) {
				metrics, _ := states.textMetricsOf(style)
				unite(metrics)
			}
		}
		handleControl := func(r *InlineItemResult) {
			box := boxes[len(boxes)-1]
			ensureControlMetrics(box, r)
			unite(box.metrics)
		}
		var topBottomDepth int
		uniteText := func(style *css.Style, usedFonts []string) {
			if topBottomDepth == 0 && !isTopOrBottomAligned(style) {
				unite(states.textMetricsWithUsedFonts(style, usedFonts))
			}
		}
		// uniteTextsWithoutResult is placeItemsWithoutResult for the base.
		nextItem := 0
		uniteTextsWithoutResult := func(end int) {
			for ; nextItem < end; nextItem++ {
				if item := items[nextItem]; quirk.itemsData.hasOnlyBidiControls(item) {
					uniteText(item.onLine(quirk.useFirstLineStyle).Style, nil)
				}
			}
		}
		if quirk != nil {
			items = items[column.ItemIndex+1 : ParseRubyInInlineItems(items, column.ItemIndex).BaseEnd]
		}
		for _, j := range logicalOrder(base) {
			r := &base[j]
			if r.Item == nil {
				continue
			}
			if quirk != nil {
				uniteTextsWithoutResult(r.ItemIndex)
				nextItem = max(nextItem, itemAfter(items, r))
			}
			rStyle := r.EffectiveStyle()
			switch r.Item.fragmentItemType() {
			case InlineItemOpenTag:
				box := newInlineBoxState(rStyle)
				boxes = append(boxes, &box)
				if isTopOrBottomAligned(rStyle) {
					topBottomDepth++
				}
				if topBottomDepth == 0 {
					uniteTagMetrics(r)
				}
			case InlineItemCloseTag:
				if quirk != nil && topBottomDepth == 0 {
					uniteTagMetrics(r)
				}
				if isTopOrBottomAligned(rStyle) {
					topBottomDepth--
				}
				if len(boxes) > 1 {
					boxes = boxes[:len(boxes)-1]
				}
			case InlineItemControl:
				if topBottomDepth == 0 {
					handleControl(r)
				}
			case InlineItemText:
				if quirk != nil && topBottomDepth == 0 && r.Item.isTab() {
					handleControl(r)
					continue
				}
				if hasText(r) {
					uniteText(rStyle, r.usedFonts())
				}
			case InlineItemAtomicInline:
				metrics, ok := atomicInlineMetrics(r)
				switch {
				case !ok:
				case isTopOrBottomAligned(r.Item.Style):
					// No-quirks mode always takes the line box, unlike
					// Blink, as the emitter does.
					ancestor := &states.stack[0]
					start := len(states.lineBox)
					if quirk != nil {
						ancestor = states.topOrBottomAlignedAncestor(len(states.stack))
						alignedInBase = append(alignedInBase,
							alignedAtomicInline{r, states.AddItem(), columnItem})
					}
					ancestor.pendingDescendants = append(ancestor.pendingDescendants,
						PendingPositions{start, len(states.lineBox), metrics, r.Item.Style.GetVerticalAlign()})
				default:
					metrics.Move(verticalAlignLengthShift(r.Item.Style))
					unite(metrics)
				}
			case InlineItemOpenRubyColumn:
				handleRubyBase(r, items, boxes)
			}
		}
		uniteTextsWithoutResult(len(items))
	}

	// addText adds line.Results[i], a text or a control, which is placed by the
	// text metrics of its box. Under the quirk an earlier item may have given the
	// box these, at another scale than this text's.
	addText := func(i int) {
		if quirk != nil && boxScales != nil {
			boxScales[i] = states.current().textMetricsScale
		}
		resultItems[i] = states.AddItem()
	}

	closeTag := func(item *InlineItem, style *css.Style) {
		if quirk != nil && tagHasTextMetrics(item) {
			if i := states.openBoxIndex(item.Node); i > 0 {
				box := &states.stack[i]
				states.EnsureTextMetrics(box, style, box.style, nil)
			}
		}
		states.OnCloseTagOf(item.Node)
	}

	// placeItemsWithoutResult places the items from nextItem to end, which have no
	// result, under the line-height quirk: a text of nothing but bidi control
	// characters, the close tag of a reopened box, and the controls that the
	// builder wrote.
	var items []*InlineItem
	nextItem, endItem := 0, 0
	if quirk != nil {
		items, nextItem, endItem = quirk.itemsData.Items, quirk.startItem, quirk.endItem
	}
	placeItemsWithoutResult := func(end int) {
		for ; nextItem < min(end, endItem); nextItem++ {
			item := items[nextItem]
			switch {
			case quirk.itemsData.hasOnlyBidiControls(item):
				box := states.current()
				states.EnsureTextMetrics(box, item.onLine(quirk.useFirstLineStyle).Style, box.style, line.textScale())
				states.AddItem()
			case item.Type == InlineItemCloseTag:
				closeTag(item, item.Style)
			}
			if item.bidiControlOnLine {
				states.AddItem()
			}
		}
	}

	for _, i := range logicalOrder(line.Results) {
		r := &line.Results[i]
		if quirk != nil {
			placeItemsWithoutResult(r.ItemIndex)
			nextItem = max(nextItem, itemAfter(items, r))
		}
		rStyle := r.EffectiveStyle()
		switch r.Item.fragmentItemType() {
		case InlineItemOpenTag:
			// An inline box's metrics are its primary font's
			// (LogicalLineBuilder::HandleOpenTag →
			// InlineBoxState::ComputeTextMetrics, core/layout/inline/
			// logical_line_builder.cc:355-370, inline_box_state.cc:109-163 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			box := states.OnOpenTag(rStyle, r.Item)
			resultItems[i] = box.fragmentStart
			if quirk != nil && boxScales != nil {
				// LogicalLineBuilder::HandleItemResults (logical_line_builder.cc:281-283
				// @ feb46ee8).
				boxScales[i] = quirk.findTextScale(line, r.ItemIndex, -1)
			}
			scale := boxTextFitScale(boxScales, i)
			box.textFitScale, box.placeholderScale = scale, scale
			if rStyle != nil {
				if tagHasTextMetrics(r.Item) {
					states.ComputeTextMetrics(box, rStyle, rStyle, scale)
				}
				states.ShouldCreateBoxFragmentForChild(box)
			}

		case InlineItemCloseTag:
			closeTag(r.Item, rStyle)

		case InlineItemText:
			if !hasText(r) {
				break
			}
			switch {
			case quirk != nil && r.Item.isTab():
				ensureControlMetrics(states.current(), r)
			case quirk != nil:
				// logical_line_builder.cc:237-247 @ feb46ee8.
				box := states.current()
				states.EnsureTextMetrics(box, rStyle, box.style, r.textFitScale)
				if box.includeUsedFonts {
					states.AccumulateUsedFonts(rStyle, r.usedFonts(), r.textFitScale)
				}
			case line.textFitScale == nil:
				states.current().metrics.Unite(states.textMetricsWithUsedFonts(rStyle, r.usedFonts()))
			case !r.Item.isTab() && rStyle.IsLineHeightNormal():
				// Tabs are controls, which add no metrics of their own: here
				// theirs, not scaled, are not those of the box.
				states.AccumulateUsedFonts(rStyle, r.usedFonts(), r.textFitScale)
			}
			addText(i)

		case InlineItemControl:
			if r.Item.isGeneratedForLineBreak {
				break
			}
			// A forced break or a <wbr> adds no metrics of its own
			// (LogicalLineBuilder::PlaceControlItem, logical_line_builder.cc:
			// 404-445 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): it sits in
			// its box, whose metrics are its primary font's
			// (ComputeTextMetrics). So a blank line in white-space: pre
			// content has a text line's height (CSS 2.1 §10.8), and a first
			// line that ends in <br> has its ::first-line strut's.
			ensureControlMetrics(states.current(), r)
			addText(i)

		case InlineItemAtomicInline:
			// blink::LogicalLineBuilder::PlaceAtomicInline
			// (logical_line_builder.cc:466-504): the atomic inline is a box
			// of its own, so that its vertical-align applies to it.
			metrics, ok := atomicInlineMetrics(r)
			if !ok {
				break
			}
			box := states.OnOpenAtomicInline(r.Item.Style)
			box.isTextCombine = r.Item.LayoutNode.IsTextCombine()
			box.metrics.Unite(metrics)
			resultItems[i] = states.AddItem()
			states.OnCloseTag()

		case InlineItemFloat, InlineItemOutOfFlow:
			// An item with no extent, which keeps the box it is in from holding
			// its placeholder alone (AddBoxData; HandleItemResults,
			// logical_line_builder.cc:317-342 @ feb46ee8).
			if quirk != nil {
				states.AddItem()
			}

		case InlineItemOpenRubyColumn:
			// The column is one item of the line: the box it is in moves
			// its base and annotation together.
			columnItem = states.AddItem()
			resultItems[i] = columnItem
			handleRubyBase(r, items, []*InlineBoxState{states.current()})
		}
		if quirk != nil && r.isBeforeBidiControl() {
			// logical_line_builder.cc:342-343 @
			// feb46ee808abee961e9321277b70b55697d3f8ad.
			states.AddItem()
		}
	}
	placeItemsWithoutResult(endItem)
	states.OnEndPlaceItems()
	if quirk != nil && (len(line.RubyColumns) > 0 || quirk.hasLineEvenIfEmpty) {
		// An annotation is placed by the strut, which what is aligned to the
		// line's top or bottom has not seen. A line kept though it is empty has
		// the strut alone (InlineLayoutAlgorithm::
		// CreateLine, inline/inline_layout_algorithm.cc:404-412 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		states.EnsureTextMetrics(&states.stack[0], lineStyle, lineStyle, nil)
	}

	// A side nothing reaches is empty: no extent.
	root := states.stack[0].metrics
	maxAscent, maxDescent = wdm.lineToBlock(finiteOrZero(root.Ascent), finiteOrZero(root.Descent))

	blockShift := func(item int) float64 {
		if item < 0 {
			return 0
		}
		return lineShiftToBlock(wdm, states.lineBox[item])
	}
	for _, a := range alignedInBase {
		shift := blockShift(a.item) - blockShift(a.columnItem)
		a.result.rubyBaseBlockShift = &shift
	}
	shifts.results = make([]float64, len(resultItems))
	for i, item := range resultItems {
		shifts.results[i] = blockShift(item)
	}
	shifts.entering = make([]float64, len(enteringPlaceholders))
	for i, item := range enteringPlaceholders {
		shifts.entering[i] = blockShift(item)
	}
	shifts.boxScales = boxScales
	shifts.textFit = newTextFitBaselines(line, &states, boxScales, resultItems, enteringPlaceholders)
	return maxAscent, maxDescent, shifts
}

// finiteOrZero is v, or 0 for the negative infinity of an empty FontHeight
// side.
func finiteOrZero(v float64) float64 {
	if math.IsInf(v, -1) {
		return 0
	}
	return v
}

// computeTextAlignOffset computes the starting inline offset for text-align.
// CSS Text §7.1: "start" and "end" are direction-relative; "left" and "right"
// are physical and independent of direction. Mirrors Blink's
// InlineLayoutAlgorithm::ApplyTextAlign (inline/inline_layout_algorithm.cc:
// 938-964 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func computeTextAlignOffset(line *LineInfo, availableInline float64, wdm WritingDirectionMode) float64 {
	if line.isJustified {
		return 0
	}
	return lineOffsetForTextAlign(line.TextAlign, wdm, availableInline-line.widthForAlignment())
}

// lineOffsetForTextAlign returns the line-left offset that align gives a line
// with space left over. Space is negative for a line wider than its box, which
// stays at the start edge in LTR and spills out of the left edge in RTL,
// whatever its alignment. The RTL case is what makes a `direction:rtl; width:0`
// inline-block (the WPT outside-marker idiom) hang its content to the left.
// Mirrors Blink's LineOffsetForTextAlign (core/layout/length_utils.cc:1607-1653
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1611-1657 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func lineOffsetForTextAlign(align string, wdm WritingDirectionMode, space float64) float64 {
	isLTR := !wdm.IsRTL()
	if align == "justify" {
		// A line that cannot be justified falls back to start.
		align = "start"
	}
	switch align {
	case "start":
		if isLTR {
			align = "left"
		} else {
			align = "right"
		}
	case "end":
		if isLTR {
			align = "right"
		} else {
			align = "left"
		}
	}

	switch align {
	case "right", "-webkit-right":
		// In RTL, trailing spaces appear on the left of the line. Wide LTR
		// lines spill out of the right side even when right-aligned.
		if !isLTR || space > 0 {
			return space
		}
		return 0
	case "center", "-webkit-center":
		if isLTR || space > 0 {
			return max(space/2, 0)
		}
		// In RTL, wide lines spill out to the left, as for right.
		return space
	default: // "left", "-webkit-left", ""
		// Wide RTL lines still spill out to the left.
		if isLTR {
			return 0
		}
		return min(space, 0)
	}
}

// forEachLineItemResult calls fn for each result of results in order, until
// fn returns false, and reports whether it ran to the end. A ruby column
// without ruby-text is not passed to fn: its base sub-line's results are
// walked in its place, because Blink makes no column for such a ruby and its
// base items are ordinary items of the line (LineBreaker::HandleRuby returns
// false, then AddItem + MoveToNextOf, inline/line_breaker.cc:3328-3331,
// :1115-1131 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 still
// builds that column (LOU-721); this walk is its stand-in for the line's own
// items. A column with ruby-text is passed to fn itself.
func forEachLineItemResult(results []InlineItemResult, fn func(r *InlineItemResult) bool) bool {
	for i := range results {
		r := &results[i]
		if c := r.RubyColumn; c != nil && len(c.AnnotationLines) == 0 {
			if c.BaseLine != nil && !forEachLineItemResult(c.BaseLine.Results, fn) {
				return false
			}
			continue
		}
		if r.Item != nil && !fn(r) {
			return false
		}
	}
	return true
}

// lineHasOnlyOutOfFlow returns true if the given line contains no visible
// in-flow content — i.e., no atomic inlines, no ruby columns with ruby-text,
// no forced breaks, and no text with non-whitespace characters, counting the
// base items of a ruby without ruby-text as the line's own
// (forEachLineItemResult). Out-of-flow candidates (abs/fixed), floats (which
// are positioned separately in Phase 1c, not by line layout), and
// collapsible whitespace are ignored for this determination.
//
// Such a line is empty, but for what layoutInlineChildren knows of its block
// (Blink's LineInfo::IsEmptyLine, set by the line
// breaker when nothing on it creates a line box, inline/line_breaker.cc:972 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :987 @
// feb46ee808abee961e9321277b70b55697d3f8ad): it adds no space and has no
// baseline, which would otherwise move the "last in-flow line box" of an
// inline-block (CSS 2.1 §10.8.1) to a trailing empty line.
//
// The empty-line path in layoutInlineChildren relies on a true result never
// covering a column with ruby-text: it surfaces OOFs and places floats from
// the walked results only. percentageBase is the line breaker's inline-box
// margin/padding percentage base (percentageMarginBase).
func lineHasOnlyOutOfFlow(line *LineInfo, itemsData *InlineItemsData, wdm WritingDirectionMode, percentageBase float64, inLineHeightQuirksMode bool) bool {
	// Only under the line-height quirk can a tag with a width be empty.
	if !inLineHeightQuirksMode && line.Width > 0 {
		return false
	}
	// A forced break by itself does not create a line box: a <br> or
	// preserved newline does (its InlineItemControl below), the forced break
	// before a block-in-inline does not (LineBreaker::HandleBlockInInline →
	// HandleForcedLineBreak(nullptr), inline/line_breaker.cc:3226-3231 @
	// a9f50e522efa).
	//
	// emptyTagsWidth is the width of the tags that are empty all the same:
	// margins, under the line-height quirk.
	var emptyTagsWidth float64
	allEmpty := forEachLineItemResult(line.Results, func(r *InlineItemResult) bool {
		// A ruby column with ruby-text creates the line box, empty or not
		// (LineBreaker::HandleRuby sets column_result->
		// should_create_line_box, inline/line_breaker.cc:3608 @
		// a9f50e522efa).
		if r.RubyColumn != nil {
			return false
		}
		switch r.Item.fragmentItemType() {
		case InlineItemAtomicInline:
			return false
		case InlineItemControl:
			// The break opportunity the builder generated makes no line
			// box, a <wbr> does (LineBreaker::HandleControlItem,
			// inline/line_breaker.cc:2982-2983 @ a9f50e52, :3016-3017 @
			// feb46ee8).
			return r.Item.isGeneratedForLineBreak
		case InlineItemText:
			if r.TextEnd > r.TextStart && r.TextEnd <= len(itemsData.TextContent) {
				// Tabs do, also those of no width.
				content := itemsData.TextContent[r.TextStart:r.TextEnd]
				if r.Item.isTab() || !isCSSWhitespaceOnly(content) {
					return false
				}
			}
		case InlineItemOpenTag, InlineItemCloseTag:
			// An inline box edge with inline-axis border, padding or margin
			// creates the line box; one without does not, whatever its
			// background (LineBreaker::HandleOpenTag / HandleCloseTag
			// should_create_line_box from InlineItem::IsEmptyItem,
			// inline/line_breaker.cc:3947-4030, inline/inline_item.cc:
			// 32-67, :128-139 @ a9f50e522efa). Empty span with padding/
			// border is the canonical case (wpt-css2/linebox/empty-inline-002).
			if r.Item.Style != nil && !isEmptyTagItem(r.Item, wdm.WM, percentageBase) {
				return false
			}
			emptyTagsWidth += r.InlineSize
		}
		return true
	})
	width := line.Width
	if emptyTagsWidth != 0 {
		width = layoutunit.FromFloat64Round(width - emptyTagsWidth).Float64()
	}
	return allEmpty && width <= 0
}

// isEmptyTagItem reports whether an open or close tag makes no line box: its
// edge of the inline box has no inline-axis border, padding or margin, and
// under the line-height quirk a margin does not count
// (https://quirks.spec.whatwg.org/#the-line-height-calculation-quirk).
// Mirrors InlineItem::IsEmptyItem of a tag (IsInlineBoxStartEmpty /
// IsInlineBoxEndEmpty, core/layout/inline/inline_item.cc:28-68 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isEmptyTagItem(item *InlineItem, wm WritingMode, percentageBase float64) bool {
	hasBorderOrPadding, hasMargin := inlineBoxEdge(item.Style, wm, percentageBase, item.Type == InlineItemOpenTag)
	if hasBorderOrPadding {
		return false
	}
	return !hasMargin || item.Node != nil && item.Node.GetDocument().InLineHeightQuirksMode()
}

// isInlineBoxEdgeEmpty reports whether an inline box's start (or end) edge
// has no inline-axis border, padding or margin. Mirrors Blink's
// IsInlineBoxStartEmpty / IsInlineBoxEndEmpty (inline/inline_item.cc:32-67
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without the line-height quirk,
// which isEmptyTagItem adds: text is shaped apart at a margin in every mode
// (ShouldBreakShapingBeforeBox, inline/inline_node.cc:494-527 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isInlineBoxEdgeEmpty(style *css.Style, wm WritingMode, percentageBase float64, isStart bool) bool {
	hasBorderOrPadding, hasMargin := inlineBoxEdge(style, wm, percentageBase, isStart)
	return !hasBorderOrPadding && !hasMargin
}

// unknownPercentageBase is the percentageBase for asking inlineBoxEdge whether
// the lengths of a style are zero, as Blink does: a percentage is not, whatever
// it is of. The base is so large that only a tiny percentage rounds to zero.
const unknownPercentageBase = 1 << 20

// inlineBoxEdge reports what an inline box has on its start (or end) edge in
// the inline axis: a border or padding, and a margin.
func inlineBoxEdge(style *css.Style, wm WritingMode, percentageBase float64, isStart bool) (hasBorderOrPadding, hasMargin bool) {
	wdm := inlineBoxWritingDirection(style, wm)
	geom := ComputeFragmentGeometry(style, wdm, percentageBase)
	margins := ResolveMargins(style, wdm, percentageBase)
	if isStart {
		return geom.Border.InlineStart != 0 || geom.Padding.InlineStart != 0, margins.InlineStart != 0
	}
	return geom.Border.InlineEnd != 0 || geom.Padding.InlineEnd != 0, margins.InlineEnd != 0
}

// inlineBoxWritingDirection is the writing direction an inline box's inline
// edges are of: the writing mode wm of its line and the direction of its own
// style, which is neither the line's nor always its container's. Mirrors
// ComputeLineBorders / ComputeLinePadding / ComputeLineMarginsForSelf, which
// take the edges of the box's style (LineBreaker::ComputeOpenTagResult,
// core/layout/inline/line_breaker.cc:3996-4014 @ feb46ee8), and the swap in
// InlineLayoutStateStack::AddBoxData (inline_box_state.cc:595-600 @ feb46ee8).
func inlineBoxWritingDirection(style *css.Style, wm WritingMode) WritingDirectionMode {
	return WritingDirectionMode{WM: wm, Dir: NewWritingDirectionMode(style).Dir}
}

// newLineSpace is the constraint space of a block container's lines: the
// line's available inline size, the available and percentage resolution
// block sizes the container gives its block-level children too, its
// orthogonal sizes (orthogonalChildBlockSizes), and its exclusions.
//
// Blink builds a line's space as it builds a block child's:
// BlockLayoutAlgorithm::CreateConstraintSpaceForChild sets
// child_available_size and PercentageSizeForChild
// (core/layout/block_layout_algorithm.cc:3510-3511 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :3455-3456 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and an atomic inline or a float
// in the line takes both from it (BlockNode::LayoutAtomicInline,
// core/layout/block_node.cc:1504-1508 @ feb46ee8, :1477-1481 @ a9f50e52). So
// a block of auto block size gives its lines no block size to resolve a
// percentage against, unless it passes its own on
// (childPercResolutionBlockSize).
func (bla *BlockLayoutAlgorithm) newLineSpace(contentInlineSize float64, exclusionSpace *ExclusionSpace) ConstraintSpace {
	wdm := bla.space.WritingDirection
	geom := CalculateInitialFragmentGeometry(bla.ctx, bla.node, bla.style, wdm, bla.space)
	ownContentBlock, hasOwnBlock := explicitContentBlockSize(geom.BorderBoxSize.BlockSize, geom.BlockBorderPadding())
	childAvailableBlock := bla.childAvailableBlockSize(wdm, geom, ownContentBlock, hasOwnBlock)
	lineAvailBlock := anonymousChildAvailableBlockSize(bla.space, bla.node, childAvailableBlock)
	pctBlockSize := childPercResolutionBlockSize(bla, childAvailableBlock)

	orthogonalAvailableBlock, orthogonalFallbackBlock := orthogonalChildBlockSizes(bla.ctx, bla.style, wdm, bla.space, geom, hasOwnBlock, ownContentBlock)
	replacedBlock, hasReplacedBlock := bla.replacedChildPercentageBlockSize()

	return ConstraintSpace{
		// The line's replaced atomic inlines resolve against the replaced
		// percentage size (BlockNode::LayoutAtomicInline, block_node.cc:
		// 1477-1481 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		ReplacedChildPercentageResolutionBlockSize:    replacedBlock,
		HasReplacedChildPercentageResolutionBlockSize: hasReplacedBlock,
		AvailableSize:                  oldLogicalToGeom(LogicalSize{InlineSize: contentInlineSize, BlockSize: lineAvailBlock}),
		PercentageResolutionSize:       oldLogicalToGeom(LogicalSize{InlineSize: contentInlineSize, BlockSize: pctBlockSize}),
		PercentageResolutionInlineSize: contentInlineSize,
		WritingDirection:               wdm,
		// An inline child in a parallel flow stretches (Blink's
		// CreateConstraintSpaceForChild, block_layout_algorithm.cc:
		// 3422-3425 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		InlineAutoBehavior: AutoSizeBehaviorStretchImplicit,
		ExclusionSpace:     exclusionSpace,
		// The line breaker splits a line before a <br> that needs
		// clearance past the fragmentainer (LineBreaker::
		// HandleForcedLineBreak reads the line's space,
		// inline/line_breaker.cc:2895 @ a9f50e522efa).
		HasBlockFragmentation:        bla.space.HasBlockFragmentation,
		OrthogonalFallbackInlineSize: bla.space.OrthogonalFallbackInlineSize,
		OrthogonalFallbackBlockSize:  orthogonalFallbackBlock,
		OrthogonalAvailableBlock:     orthogonalAvailableBlock,
		HasOrthogonalAvailableBlock:  true,
	}
}
