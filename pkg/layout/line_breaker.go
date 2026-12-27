package layout

import (
	"math"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/text"
)

// isBreakableSpaceOrOtherSeparator reports whether r, ending a run of text,
// is left out of the text that has to fit the line: a space, tab or LF,
// which the line then drops where white space collapses, or the other
// space separator (U+3000), which hangs. Mirrors ShapingLineBreaker's
// IsBreakableSpace, which FindNonHangableEnd walks back over
// (platform/fonts/shaping/shaping_line_breaker.cc:37-40 and :69-82 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the same set but for LF is
// IsBreakableSpaceOrOtherSeparator, core/layout/inline/line_breaker.cc:
// 190-192 @ same SHA).
func isBreakableSpaceOrOtherSeparator(r rune) bool {
	return text.IsBreakableSpace(r) || text.IsOtherSpaceSeparator(r)
}

// cssPreservesWhitespace returns true when the style's white-space value
// mandates that spaces at line start and end must not be stripped.
// CSS 2.1 §16.6.1: 'pre' and 'pre-wrap' preserve all whitespace verbatim.
// CSS Text 4: 'break-spaces' also preserves all spaces (including at line
// edges) — spaces always occupy width and are never discarded.
func cssPreservesWhitespace(style *css.Style) bool {
	if style == nil {
		return false
	}
	ws := style.GetWhiteSpace()
	return ws == css.WhiteSpacePre || ws == css.WhiteSpacePreWrap || ws == css.WhiteSpaceBreakSpaces
}

// LineBreakerMode controls line breaking behavior.
// Ported from Blink's LineBreakerMode.
type LineBreakerMode int

const (
	// LineBreakerContent performs normal line breaking for layout.
	LineBreakerContent LineBreakerMode = iota
	// LineBreakerMinContent breaks at every opportunity (for min-content sizing).
	LineBreakerMinContent
	// LineBreakerMaxContent never wraps (for max-content sizing).
	LineBreakerMaxContent
)

// LineBreaker consumes an InlineItemsData and produces lines one at a time.
// Each call to NextLine() fills a LineInfo with the items for one line.
//
// Ported from Blink's LineBreaker (line_breaker.h).
type LineBreaker struct {
	itemsData *InlineItemsData
	ctx       *LayoutContext
	space     ConstraintSpace
	// baseDirection is the base direction of a line whose items have no
	// bidi level (computeBaseDirection): the first paragraph's
	// (InlineNode::BaseDirection, core/layout/inline/inline_node.h:107 @
	// a9f50e52), which layoutInlineChildren sets, or the block's.
	baseDirection Direction
	fonts         text.FontConfig
	mode          LineBreakerMode
	// afterLeadingFloats is set when the line being broken is broken again at
	// another opportunity, after floats that start it, which are not among its
	// results then: it may break after them (resultCanBreakAfter).
	afterLeadingFloats bool
	// parent is the breaker a ruby sub-line breaker serves (Blink's
	// parent_breaker_); nil for a root breaker.
	parent *LineBreaker
	// disableTrailingWhitespaceCollapsing leaves the trailing collapsible
	// space on the line, for the line that holds this sub-line to remove
	// (Blink's disable_trailing_whitespace_collapsing_, set for a ruby base
	// line: inline/line_breaker.cc:3350-3352, :3555-3556 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	disableTrailingWhitespaceCollapsing bool
	// maybeHaveEndOverhang is set once a ruby column on the line has a
	// pending end overhang for the next text to commit (Blink's
	// maybe_have_end_overhang_, inline/line_breaker.cc:1378-1384,
	// :3617-3620 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	maybeHaveEndOverhang bool
	// containerInlineSize is the container's content inline size, the
	// available inline size its atomics are laid out at (Blink's
	// LayoutAtomicInline lays out in the container's space). The line's
	// availableWidth (floats, text-indent, balance) shapes only the line.
	containerInlineSize float64
	// orthogonalSizes, set by measureInlineMinMax for intrinsic sizing,
	// lazily gives the container's orthogonal available and fallback block
	// sizes; it takes precedence over the space's (layout sets those).
	orthogonalSizes *lazyOrthogonalSizes
	availableWidth  float64

	// Current position in the item list.
	currentItemIndex int
	// Current byte offset in TextContent.
	currentTextOffset int
	// lineStartOffset is where the line's text starts in the text content.
	lineStartOffset int
	// reshapedLineStart is the last start of a line that shapeLineAt shaped
	// again.
	reshapedLineStart reshapedLineStart
	// lineStartMarksEnd is where the combining marks that start the line end.
	lineStartMarksEnd int
	// Current inline position on the line being built.
	position float64
	// Whether we've finished all items.
	done bool
	// state is the state of the line being broken (LineBreaker::state_,
	// core/layout/inline/line_breaker.h:338 @ a9f50e52, :343 @ feb46ee8).
	state lineBreakState
	// known is what the breaker knows about the results on the line.
	known knownResults

	// useFirstLineStyle: the line is broken from the items' firstLineItem (the
	// choice of items_data_, core/layout/inline/line_breaker.cc:481-485 @
	// a9f50e52, :487-491 @ feb46ee8). In a block with a ::first-line style,
	// layout sets it for the first formatted line, and measureInlineMinMax for
	// every line.
	useFirstLineStyle bool

	// atomicLayouts holds the layouts of the atomic inlines, which a line
	// that is broken again (retryAfterOverflow) or that gives its end to the
	// next one (rewind) comes to again: the constraint space of each is the
	// same on every line. A ruby sub-line breaker uses its root's. In Blink
	// the layout cache of the box answers (BlockNode::Layout, core/layout/
	// block_node.cc:433 @ a9f50e52, :435 @ feb46ee8).
	atomicLayouts map[*InlineItem]*LayoutResult

	// beforeLastControl is the index of the item that the last bidi control
	// at the end of the text comes after, -1 where the text ends with none
	// of the controls the builder wrote.
	beforeLastControl int

	// wrapAfter[i] is what the current style, once item i is handled, says
	// about wrapping; computed when autoWrapAfterItem is first asked.
	wrapAfter []currentWrap

	// rubyColumnClosing maps a text offset to the ruby column that closes
	// there (see rubyColumnClosingAt). Built on first use.
	rubyColumnClosing map[int]RubyItemIndexes

	// breakIterators are the break iterators over itemsData.TextContent,
	// one for each locale and strictness asked for (see breakIterator). A
	// ruby sub-line breaker uses its root's.
	breakIterators map[breakIteratorCacheKey]*text.LazyLineBreakIterator
	// breakSettings holds newLineBreakSettings' answers.
	breakSettings map[*css.Style]lineBreakSettings
	// overrideBreakAnywhere is set for the rest of a line on which text with
	// overflow-wrap may break at any character (see
	// retryAfterOverflow). Blink's
	// LineBreaker::override_break_anywhere_ (core/layout/inline/
	// line_breaker.h:391 @ a9f50e52, :402 @ feb46ee8).
	overrideBreakAnywhere bool
	// disablePhrase is set for the rest of a line that overflowed with
	// word-break: auto-phrase, which is broken again as text of word-break:
	// normal (handleOverflow): "Disable `LineBreakType::kPhrase` even if
	// specified by the CSS." Blink's LineBreaker::disable_phrase_
	// (core/layout/inline/line_breaker.h:393-394 @ a9f50e52, :404-405 @
	// feb46ee8). Set it with setDisablePhrase.
	disablePhrase bool
	// lineStartItem is the index of the item the line being broken starts at
	// (NextLine).
	lineStartItem int
	// trailingWhitespace is what the line being broken ends in. Blink's
	// LineBreaker::trailing_whitespace_.
	trailingWhitespace whitespaceState
	// hyphenEnd is one past the index of the result of the line that ends
	// with a hyphen, 0 for none. Blink's LineBreaker::hyphen_index_.
	hyphenEnd int
	// breakableAfterRubyColumn holds the answers after a ruby column that
	// startsAfterBreakOpportunity built an iterator for, under the key
	// rubyColumnBreakKey describes.
	breakableAfterRubyColumn map[rubyColumnBreakKey]bool

	// appliedTextIndent is the text-indent of the line being broken. Positions
	// on the line are without it, Blink's position_ starts at it (LineBreaker::
	// applied_text_indent_, inline/line_breaker.cc:876-879 @ a9f50e52, :880-883 @
	// feb46ee8).
	appliedTextIndent float64

	// isScoring is whether scoreLineBreaker breaks these lines, which needs
	// disableScoreLineBreak of them, and counts a line of only floats that its
	// text-indent leaves no room beside as Blink does (endsAfterIndent). A text
	// that collapses at the start of such a line has an empty result, and one
	// whose end is trimmed keeps its CanBreakAfter, for its candidates.
	isScoring bool
	// textIndent is the text-indent of the first formatted line, and
	// hasFirstLineStyle whether it has a ::first-line style
	// (setLineOpportunity).
	textIndent        float64
	hasFirstLineStyle bool

	// opportunityWidth is the inline size of the line opportunity, less the
	// text-indent. overrideAvailableWidth, where it is not 0, is the one to
	// break the next line at instead, which is still aligned in the
	// opportunity: set it before setLineOpportunity (LineBreaker::
	// override_available_width_, core/layout/inline/line_breaker.cc:571-575 @
	// feb46ee8, :564-568 @ a9f50e52).
	opportunityWidth       float64
	overrideAvailableWidth float64
	// disableBisectLineBreak is set by a line that rules out balancing the
	// paragraph by bisection: one that overflows (LineBreaker::
	// disable_bisect_line_break_, core/layout/inline/line_breaker.cc:871, :4335
	// and :4371 @ feb46ee8, :867, :4266 and :4302 @ a9f50e52).
	disableBisectLineBreak bool
	// disableScoreLineBreak is set, where isScoring, by a line that rules out
	// balancing the paragraph by scores: one that overflows or is broken more than once, has
	// spaces that each take a place in it (break-spaces), or an inline box whose
	// edges are on every line (LineBreaker::disable_score_line_break_, core/
	// layout/inline/line_breaker.cc:713, :870, :4048, :4333, :4369 and :4697 @
	// feb46ee8, :709, :866, :3979, :4264, :4300 and :4628 @ a9f50e52).
	disableScoreLineBreak bool
	// breakAt, where it is not nil, is where the next line ends, however wide
	// it gets (setBreakAt).
	breakAt *lineBreakPoint

	// floatContext positions the floats of the line being broken; nil when
	// the breaker only sizes (min/max-content).
	floatContext *inlineFloatContext
}

// rubyColumnBreakKey is the offset startsAfterBreakOpportunity was asked at,
// where a ruby column closes or past the bidi controls after it, and whether
// the line may break at any character (overrideBreakAnywhere). The answers
// are dropped where the line stops breaking between phrases
// (setDisablePhrase).
type rubyColumnBreakKey struct {
	offset        int
	breakAnywhere bool
}

// shouldAutoWrap reports whether style lets its lines wrap: Blink's
// ComputedStyle::ShouldWrapLine (text-wrap-mode is not nowrap;
// core/style/computed_style.h:2345-2347 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which white-space: nowrap
// and pre set. louis14 parses no text-wrap-mode longhand, so it reads
// white-space and the text-wrap shorthand.
func shouldAutoWrap(style *css.Style) bool {
	if style == nil {
		return true
	}
	if ws := style.GetWhiteSpace(); ws == css.WhiteSpaceNowrap || ws == css.WhiteSpacePre {
		return false
	}
	return style.GetTextWrap() != "nowrap"
}

// currentWrap is what a line breaker's current style says about wrapping.
type currentWrap struct {
	// autoWrap is auto_wrap_.
	autoWrap bool
	// onlyAfterSpace is ComputedStyle::ShouldBreakOnlyAfterWhiteSpace
	// (core/style/computed_style.h:2354-2357 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), less line-break:
	// after-white-space, which louis14 does not parse.
	onlyAfterSpace bool
	// style is the current style itself.
	style *css.Style
}

func currentWrapOf(style *css.Style) currentWrap {
	wrap := shouldAutoWrap(style)
	return currentWrap{autoWrap: wrap, onlyAfterSpace: wrap && cssPreservesWhitespace(style), style: style}
}

// wrapAfterItem returns the current style's wrapping once item i is handled.
// Blink sets it from the current style (SetCurrentStyleForce,
// inline/line_breaker.cc:4549-4553 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which a text item and an open
// tag set to their own style and a close tag returns to its parent's
// (HandleText; HandleOpenTag :3988; HandleCloseTag :4023); other items leave
// it. The line starts at the container's style (:553, :869). louis14 rewinds
// by item index, so the sequence is computed once over the items rather than
// tracked as the breaker goes.
func (lb *LineBreaker) wrapAfterItem(i int) currentWrap {
	if lb.wrapAfter == nil {
		items := lb.itemsData.Items
		lb.wrapAfter = make([]currentWrap, len(items))
		current := lb.itemsData.ContainerStyle
		var open []*css.Style
		for j, item := range items {
			switch item.Type {
			case InlineItemText, InlineItemOpenTag:
				if item.Type == InlineItemOpenTag {
					open = append(open, current)
				}
				if item.Style != nil {
					current = item.Style
				}
			case InlineItemCloseTag:
				if n := len(open); n > 0 {
					current = open[n-1]
					open = open[:n-1]
				}
			}
			lb.wrapAfter[j] = currentWrapOf(current)
		}
	}
	if i < 0 || i >= len(lb.wrapAfter) {
		return currentWrapOf(lb.itemsData.ContainerStyle)
	}
	return lb.wrapAfter[i]
}

// autoWrapAfterItem reports auto_wrap_ once item i is handled; never in
// combine text, which should not cause a line break (disallow_auto_wrap_,
// inline/line_breaker.cc:527-528 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (lb *LineBreaker) autoWrapAfterItem(i int) bool {
	return !lb.itemsData.IsTextCombine && lb.wrapAfterItem(i).autoWrap
}

// itemIndexAt returns the index of the item whose text holds offset, or -1.
func (lb *LineBreaker) itemIndexAt(offset int) int {
	items := lb.itemsData.Items
	i := sort.Search(len(items), func(j int) bool { return items[j].EndOffset > offset })
	if i < len(items) && items[i].StartOffset <= offset {
		return i
	}
	return -1
}

// autoWrapsAfterItemAt reports whether the line may break at offset, a boundary
// after a breakable character: the style after item i, whose text holds the
// character (-1 when there is none), wraps, or a close tag that follows it at offset turns wrapping on:
// HandleCloseTag then asks the iterator for its own result, except after a
// breakable space (inline/line_breaker.cc:4061-4062 @ a9f50e52, :4130-4131 @
// feb46ee8). An open tag that turns it on adds no opportunity: HandleOpenTag
// means to give the text before it one, but asks IsPreviousItemOfType after
// MoveToNextOf, which sees the tag itself (:3988-3996 and :4635-4638 @
// a9f50e52, :4057-4066 and :4704-4707 @ feb46ee8). Blink's iterator is set for
// the style the tag turns to; the caller here sets it for the style of the text
// before. afterControls is the offset after the bidi controls at offset that no
// item has.
func (lb *LineBreaker) autoWrapsAfterItemAt(i, offset, afterControls int) bool {
	if i < 0 || lb.autoWrapAfterItem(i) {
		return true
	}
	last, _ := utf8.DecodeLastRuneInString(lb.itemsData.TextContent[:offset])
	if text.IsBreakableSpace(last) {
		return false
	}
	items := lb.itemsData.Items
	for j := i + 1; j < len(items) && items[j].StartOffset <= afterControls; j++ {
		switch items[j].Type {
		case InlineItemOpenTag:
		case InlineItemCloseTag:
			if !lb.autoWrapAfterItem(j-1) && lb.autoWrapAfterItem(j) {
				return true
			}
		default:
			return false
		}
	}
	return false
}

// inlineFloatContext is what the line breaker positions its line's floats
// with: Blink's LineBreaker holds the exclusion space and the line
// opportunity itself (inline/line_breaker.cc:3673-3890 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14's inline layout owns
// them, so layoutInlineChildren hands them in as closures.
type inlineFloatContext struct {
	// shouldPush is ShouldPushFloatAfterLine for item's float with position
	// the inline size of the content before it on the line.
	shouldPush func(item *InlineItem, position float64) bool
	// position positions item's float at the line's block-start and
	// returns the exclusion space before it; ok is false when item has no
	// float to position.
	position func(item *InlineItem) (before *ExclusionSpace, ok bool)
	// rewind returns the exclusion space to before, undoing the floats
	// positioned from item's on.
	rewind func(before *ExclusionSpace, item *InlineItem)
	// available is the line's available width in the current exclusion
	// space (the line opportunity, less text-indent).
	available func() float64
	// floatOffset is what the floats take off the line at the side its base
	// direction starts on:
	// ComputeFloatOffset (inline/line_breaker.cc:674-694 @ a9f50e52, :678-698 @
	// feb46ee8).
	floatOffset func() float64
}

// styleOf is the style that item has on the line being broken.
func (lb *LineBreaker) styleOf(item *InlineItem) *css.Style {
	return item.onLine(lb.useFirstLineStyle).Style
}

// NewLineBreaker creates a line breaker for the given inline content.
func NewLineBreaker(
	itemsData *InlineItemsData,
	ctx *LayoutContext,
	space ConstraintSpace,
	fonts text.FontConfig,
	mode LineBreakerMode,
) *LineBreaker {
	availableWidth := space.AvailableSize.InlineSize.Float64()
	if mode == LineBreakerMaxContent {
		availableWidth = 1e9 // effectively unlimited
	}

	return &LineBreaker{
		itemsData:      itemsData,
		ctx:            ctx,
		space:          space,
		fonts:          fonts,
		mode:           mode,
		availableWidth: availableWidth,
		// layoutInlineChildren sets the size that is not rounded.
		containerInlineSize: space.AvailableSize.InlineSize.Float64(),
		baseDirection:       space.WritingDirection.Dir,
		beforeLastControl:   itemBeforeLastControl(itemsData),
	}
}

// probe returns a breaker of the same lines from the start of the text, beside
// no floats. It shares what is the same for every breaker of them: the layouts
// of the atomic inlines, the break iterators and where the text wraps.
func (lb *LineBreaker) probe() *LineBreaker {
	if lb.atomicLayouts == nil {
		lb.atomicLayouts = map[*InlineItem]*LayoutResult{}
	}
	if lb.breakIterators == nil {
		lb.breakIterators = map[breakIteratorCacheKey]*text.LazyLineBreakIterator{}
	}
	lb.wrapAfterItem(0) // computes wrapAfter
	space := lb.space
	space.ExclusionSpace = &ExclusionSpace{}
	probe := NewLineBreaker(lb.itemsData, lb.ctx, space, lb.fonts, lb.mode)
	probe.containerInlineSize = lb.containerInlineSize
	probe.baseDirection = lb.baseDirection
	probe.textIndent = lb.textIndent
	probe.hasFirstLineStyle = lb.hasFirstLineStyle
	probe.atomicLayouts = lb.atomicLayouts
	probe.breakIterators = lb.breakIterators
	probe.wrapAfter = lb.wrapAfter
	return probe
}

// setBreakAt makes the next line end at point, whatever its inline size
// (LineBreaker::SetBreakAt, core/layout/inline/line_breaker.cc:570-573 @
// a9f50e52, :577-580 @ feb46ee8). Like overrideAvailableWidth, it is to be set
// before setLineOpportunity.
//
// A point at the start of the text, after floats, does not end the line, which
// is of infinite width all the same: BreakLine and BreakText see no point in one
// of text offset 0 (LineBreakPoint::operator bool, core/layout/inline/
// line_break_point.h:32 @ a9f50e52). Blink's text does not have the spaces that
// start the paragraph, but it has a <wbr> before them, and preserved spaces. A
// greedy line is not broken again in Blink, and ends there.
func (lb *LineBreaker) setBreakAt(point *lineBreakPoint) {
	offset := point.offset.TextOffset
	if point.isGreedy || offset > lb.itemsData.startOfText() || !isCSSWhitespaceOnly(lb.itemsData.TextContent[:offset]) {
		lb.breakAt = point
	}
	lb.overrideAvailableWidth = layoutunit.MaxValue.Float64()
}

// setLineOpportunity sets the inline size there is for the next line, which its
// text-indent takes from, and the style it is broken in. Only the first
// formatted line is indented and has the ::first-line style, whose font decides
// where it breaks (the constructor of LineBreaker and PrepareNextLine,
// core/layout/inline/line_breaker.cc:484-489 and :880-883 @ feb46ee8, :478-482
// and :876-879 @ a9f50e52).
func (lb *LineBreaker) setLineOpportunity(inlineSize float64, isFirstLine bool) {
	lb.appliedTextIndent = 0
	if isFirstLine {
		lb.appliedTextIndent = lb.textIndent
	}
	lb.updateAvailableWidth(inlineSize - lb.appliedTextIndent)
	lb.useFirstLineStyle = isFirstLine && lb.hasFirstLineStyle
}

// updateAvailableWidth sets the available width of a line whose opportunity,
// less its text-indent, is opportunityWidth (LineBreaker::UpdateAvailableWidth,
// core/layout/inline/line_breaker.cc:431-457 @ feb46ee8, :426-452 @ a9f50e52).
func (lb *LineBreaker) updateAvailableWidth(opportunityWidth float64) {
	lb.opportunityWidth = opportunityWidth
	lb.availableWidth = opportunityWidth
	if lb.overrideAvailableWidth > 0 {
		lb.availableWidth = lb.overrideAvailableWidth - lb.appliedTextIndent
	}
}

// itemBeforeLastControl returns the index of the item that the last bidi
// control at the end of the text comes after (InlineItem.bidiControlAfter),
// -1 where there is no such control or text follows it.
func itemBeforeLastControl(itemsData *InlineItemsData) int {
	for i := len(itemsData.Items) - 1; i >= 0; i-- {
		item := itemsData.Items[i]
		if item.bidiControlAfter {
			return i
		}
		if item.EndOffset > item.StartOffset {
			break
		}
	}
	return -1
}

// breakIteratorKey is what a LazyLineBreakIterator computes its table of
// UAX #14 breaks for: changing either drops the table.
type breakIteratorKey struct {
	locale     string
	strictness text.LineBreakStrictness
}

// breakIteratorCacheKey is what the line breaker keeps a break iterator for:
// its breakIteratorKey, and whether it breaks between phrases, which are other
// rules too (LazyLineBreakIterator.SetBreakType drops the table to and from
// text.LineBreakPhrase). A line that overflows is broken again without the
// phrases (handleOverflow), and the next line with them.
type breakIteratorCacheKey struct {
	breakIteratorKey
	isPhrase bool
}

// lineBreakSettings is how the lines of text in one style break: what
// LineBreaker::SetCurrentStyleForce sets on break_iterator_ and beside it
// (core/layout/inline/line_breaker.cc:4547-4633 @ a9f50e52).
type lineBreakSettings struct {
	breakIteratorKey
	breakType  text.LineBreakType
	breakSpace text.BreakSpaceType
	// softHyphen is off under hyphens: none. hyphenation is Blink's
	// hyphenation_: where words are hyphenated under hyphens: auto, within
	// the style's limits, and nil where they are not. The limits are set on
	// this value; the dictionary behind it is shared.
	softHyphen  bool
	hyphenation *text.Hyphenation
	// breakAnywhereIfOverflow lets a line that would overflow break at any
	// character (Blink's break_anywhere_if_overflow_).
	breakAnywhereIfOverflow bool
}

// withoutHangingSpaces returns the part of segment, which ends at a break
// opportunity, that has to fit for the line to end there: the text up to
// ShapeLine's non_hangable_run_end. Under white-space: break-spaces no space
// hangs, whatever it follows, and that is all of segment
// (is_break_after_any_space, platform/fonts/shaping/shaping_line_breaker.cc:
// 383-388 and :485-488 @ a9f50e52, :403-408 and :505-508 @ feb46ee8).
func (s lineBreakSettings) withoutHangingSpaces(segment string) string {
	if s.breakSpace == text.BreakAfterEverySpace {
		return segment
	}
	return strings.TrimRightFunc(segment, isBreakableSpaceOrOtherSeparator)
}

// withoutBreakableSpaces returns the part of segment, which ends at a break
// opportunity, that has a size in min-content: U+3000 does.
func (s lineBreakSettings) withoutBreakableSpaces(segment string) string {
	if s.breakSpace == text.BreakAfterEverySpace {
		return segment
	}
	return strings.TrimRightFunc(segment, text.IsBreakableSpace)
}

// endsInSoftHyphen reports whether a line that ends after segment shows the
// hyphen of the soft hyphen at its end, whatever hyphens is: under none a line
// ends there only where it may at any character
// (ShapingLineBreaker::SetBreakOffset, platform/fonts/shaping/
// shaping_line_breaker.cc:210-224 @ a9f50e52, :214-228 @ feb46ee8).
func endsInSoftHyphen(segment string) bool {
	return strings.HasSuffix(segment, string(text.SoftHyphen))
}

// endsWordsBeforeSpaces reports whether the break opportunity after a word is
// before its spaces, which then start the next line when they do not fit: with
// hyphenation it is the end Hyphenate finds for the word (word_end,
// platform/fonts/shaping/shaping_line_breaker.cc:147-149 @ a9f50e52, :150-152 @
// feb46ee8). Only under break-spaces: spaces that hang go on the line all the
// same (handleTrailingSpaces).
func (s lineBreakSettings) endsWordsBeforeSpaces() bool {
	return s.hyphenation != nil && s.breakSpace == text.BreakAfterEverySpace
}

// newBreakIterator returns a break iterator over content with settings.
func newBreakIterator(content string, settings lineBreakSettings) *text.LazyLineBreakIterator {
	it := text.NewLazyLineBreakIterator(content, settings.locale, settings.breakType)
	it.SetStrictness(settings.strictness)
	it.SetBreakSpace(settings.breakSpace)
	it.EnableSoftHyphen(settings.softHyphen)
	return it
}

// lineBreakSettingsFor returns the settings of text in style, for this
// breaker's mode.
//
// Not ported: the line-clamp ellipsis, which turns break_anywhere_if_
// overflow_ off (line_breaker.cc:4577-4579, :4596 @ a9f50e52).
func (lb *LineBreaker) lineBreakSettingsFor(style *css.Style) lineBreakSettings {
	settings, ok := lb.breakSettings[style]
	if !ok {
		settings = lb.newLineBreakSettings(style)
		if lb.breakSettings == nil {
			lb.breakSettings = map[*css.Style]lineBreakSettings{}
		}
		lb.breakSettings[style] = settings
	}
	if lb.overrideBreakAnywhere && settings.breakAnywhereIfOverflow {
		settings.breakType = text.LineBreakBreakCharacter
	}
	return settings
}

// newLineBreakSettings is lineBreakSettingsFor for a line that has not been
// broken again at any character. It reads disablePhrase, whose setter drops
// what lineBreakSettingsFor keeps of its answers.
func (lb *LineBreaker) newLineBreakSettings(style *css.Style) lineBreakSettings {
	lineBreak, wordBreak, overflowWrap, hyphens := "auto", "normal", "normal", "manual"
	settings := lineBreakSettings{breakType: text.LineBreakNormal, breakSpace: text.BreakAfterSpaceRun}
	if style != nil {
		settings.locale = style.Locale()
		lineBreak = style.GetLineBreak()
		wordBreak = style.GetWordBreak()
		overflowWrap = style.GetOverflowWrap()
		hyphens = style.GetHyphens()
		if style.GetWhiteSpace() == css.WhiteSpaceBreakSpaces {
			settings.breakSpace = text.BreakAfterEverySpace
		}
	}
	if lineBreak == "anywhere" {
		settings.breakType = text.LineBreakBreakCharacter
	} else {
		// StrictnessFromLineBreak (line_breaker.cc:57-71 @ a9f50e52).
		switch lineBreak {
		case "normal":
			settings.strictness = text.LineBreakStrictnessNormal
		case "strict":
			settings.strictness = text.LineBreakStrictnessStrict
		case "loose":
			settings.strictness = text.LineBreakStrictnessLoose
		}
		switch wordBreak {
		case "break-all":
			settings.breakType = text.LineBreakBreakAll
		case "break-word":
			settings.breakAnywhereIfOverflow = true
		case "keep-all":
			settings.breakType = text.LineBreakKeepAll
		case "auto-phrase":
			// SetCurrentStyleForce, line_breaker.cc:4585-4594 @ a9f50e52,
			// :4654-4663 @ feb46ee8.
			if !lb.disablePhrase {
				settings.breakType = text.LineBreakPhrase
				hyphens = "none"
			}
		}
		if !settings.breakAnywhereIfOverflow {
			// overflow-wrap: anywhere affects both layout and min-content,
			// break-word layout only.
			settings.breakAnywhereIfOverflow = overflowWrap == "anywhere" ||
				(overflowWrap == "break-word" && lb.mode == LineBreakerContent)
		}
		if settings.breakAnywhereIfOverflow && lb.mode == LineBreakerMinContent {
			settings.breakType = text.LineBreakBreakCharacter
		}
	}
	settings.softHyphen = hyphens != "none"
	if hyphens == "auto" {
		// ComputedStyle::GetHyphenationWithLimits
		// (core/style/computed_style.cc:1796-1804 @ a9f50e52, :1805-1813 @
		// feb46ee8).
		if hyphenation := text.GetHyphenation(settings.locale); hyphenation != nil {
			limits := style.GetHyphenateLimitChars()
			hyphenation.SetLimits(limits.MinBeforeChars(), limits.MinAfterChars(), limits.MinWordChars())
			settings.hyphenation = hyphenation
		}
	}
	return settings
}

// breakIterator returns the break iterator over the text content, set for
// settings. It is good until the next call: take what is needed from it
// before asking for another.
//
// Blink holds one break_iterator_ over the node's text (line_breaker.cc:495
// @ a9f50e52) and restarts it at each line's start (:550). Here an iterator
// stays at start offset 0, since moving it runs the UAX #14 rules over the
// rest of the text again, and there is one for each locale and strictness,
// and for the breaks between phrases, for the same reason: their setters
// drop the table of breaks. The other settings are cheap, and set on every
// call, the line's start among them: the phrases of a line are those of the
// text from there, as Blink's iterator starts with the line
// (break_iterator_.SetStartOffset in the constructor of LineBreaker,
// core/layout/inline/line_breaker.cc:550 @ a9f50e52, :557 @ feb46ee8).
//
// Sizing to min-content or max-content, Blink has one LineBreaker for all
// the lines (ComputeContentSize, core/layout/inline/inline_node.cc:2001 @
// a9f50e52, :1979 @ feb46ee8), whose iterator starts with the text, but for
// the words LineBreaker::HandleTextForFastMinContent sizes, where it starts
// with each (line_breaker.cc:1922 @ a9f50e52, :1963 @ feb46ee8). Here it
// starts with each line then too, and for phrases with each word
// (handleTextForFastMinContent).
func (lb *LineBreaker) breakIterator(settings lineBreakSettings) *text.LazyLineBreakIterator {
	root := lb.root()
	key := breakIteratorCacheKey{settings.breakIteratorKey, settings.breakType == text.LineBreakPhrase}
	it := root.breakIterators[key]
	if it == nil {
		it = newBreakIterator(root.itemsData.TextContent, settings)
		if root.breakIterators == nil {
			root.breakIterators = map[breakIteratorCacheKey]*text.LazyLineBreakIterator{}
		}
		root.breakIterators[key] = it
	} else {
		it.SetBreakType(settings.breakType)
		it.SetBreakSpace(settings.breakSpace)
		it.EnableSoftHyphen(settings.softHyphen)
	}
	it.SetPhraseStartOffset(lb.lineStartOffset)
	return it
}

// nextBreakOpportunity returns the first break opportunity it gives after
// the character at start and before textEnd, and textEnd when there is
// none. A space run stays with the text before it, as the opportunity
// comes after the run (BreakAfterSpaceRun), unless settings end words before
// their spaces. That is not for min-content, which HandleTextForFastMinContent
// sizes from the iterator's opportunities (core/layout/inline/line_breaker.cc:
// 1924-1925 @ a9f50e52, :1965-1966 @ feb46ee8).
func (lb *LineBreaker) nextBreakOpportunity(it *text.LazyLineBreakIterator, settings lineBreakSettings, start, textEnd int) int {
	content := lb.itemsData.TextContent
	_, size := utf8.DecodeRuneInString(content[start:])
	if start+size >= textEnd {
		return textEnd
	}
	// LineBreakBreakCharacter does not look at the length.
	end := min(it.NextBreakOpportunityUpTo(start+size, textEnd), textEnd)
	if end < textEnd && lb.joinsMarksAtLineStart(end, settings) {
		end = min(it.NextBreakOpportunityUpTo(end+1, textEnd), textEnd)
	}
	if settings.endsWordsBeforeSpaces() && lb.mode != LineBreakerMinContent {
		word := strings.TrimRightFunc(content[start+size:end], isBreakableSpaceOrOtherSeparator)
		end = start + size + len(word)
	}
	return end
}

// joinsMarksAtLineStart reports whether the text before offset is only
// combining marks that start the line, and the line may not break after them.
// Blink's iterator starts with the line (break_iterator_.SetStartOffset,
// core/layout/inline/line_breaker.cc:550 @ a9f50e52, :557 @ feb46ee8), where
// marks stand for an alphabetic (UAX #14 LB10); the one here starts with the
// text, and joins them to the character before the line.
func (lb *LineBreaker) joinsMarksAtLineStart(offset int, settings lineBreakSettings) bool {
	content := lb.itemsData.TextContent
	if lb.lineStartOffset == 0 || offset <= lb.lineStartOffset || offset > lb.lineStartMarksEnd || settings.breakType == text.LineBreakBreakCharacter {
		return false
	}
	before := lastBreakContext(content[lb.lineStartOffset:offset])
	return !newBreakIterator(before+firstBreakContext(content[offset:]), settings).IsBreakable(len(before))
}

// isLineEdgeItem reports whether an item of type t takes its place at the end
// of a line that is in its trailing spaces (LineBreakState::kTrailing,
// core/layout/inline/line_breaker.h:171 @ a9f50e52, :176 @ feb46ee8), and has
// no text on the line itself: tags, floats and controls.
func isLineEdgeItem(t InlineItemType) bool {
	return t == InlineItemOpenTag || t == InlineItemCloseTag || t == InlineItemFloat || t == InlineItemControl
}

// startsAfterBreakOpportunity reports whether there is a line-break
// opportunity immediately before the given byte offset into the shared
// InlineItemsData.TextContent (or the offset is the start of the text). The
// caller negates this to detect a continuation: a word glued across an item
// boundary with no break between.
//
// It is Blink's break_iterator_.IsBreakable over the one text_content_
// (ComputeCanBreakAfter, core/layout/inline/line_breaker.cc:270-275 @
// a9f50e52; CanBreakAfter, line_breaker.cc:1210-1248 @ a9f50e52): the
// answer comes from the characters around the offset, with no regard to
// which InlineItem or DOM element produced them, zero-width
// OpenTag/CloseTag items included. The iterator is set for the style of the
// text before the offset, the current style when Blink asks. The exceptions
// are whether that style wraps (autoWrapsAfterItemAt), a ruby column that closes at
// the offset (rubyColumnClosingAt), an atomic inline on either side of the
// offset, where the line may always break, and a soft hyphen before it,
// where a line does not end.
func (lb *LineBreaker) startsAfterBreakOpportunity(textStart int) bool {
	countLineWork(1)
	if textStart <= 0 {
		return true
	}
	after := lb.itemsData.TextContent[textStart:]
	afterControls := textStart
	if lb.mode == LineBreakerMinContent {
		// HandleTextForFastMinContent asks at the end of the text item, before
		// the bidi controls that follow it (core/layout/inline/
		// line_breaker.cc:1924-1949 @ a9f50e52, :1965-1990 @ feb46ee8).
		// Only the passes for the content sizes meet them
		// (prepareInlineSizing); a layout has them stripped.
		textStart = lb.beforeBidiControls(textStart)
		if textStart == 0 {
			return true
		}
	}
	var style *css.Style
	i := lb.itemIndexAt(textStart - 1)
	if i >= 0 {
		style = lb.itemsData.Items[i].Style
		if lb.itemsData.Items[i].isBreakOpportunity() {
			return true
		}
	}
	if !lb.autoWrapsAfterItemAt(i, textStart, afterControls) {
		return false
	}
	content := lb.itemsData.TextContent
	column, inColumn := lb.rubyColumnClosingAt(textStart)
	if !(inColumn && column.HasAnnotation()) {
		// The line may break after an atomic inline whatever follows it
		// (CanBreakAfterAtomicInline, line_breaker.cc:1168-1187 @
		// a9f50e52), where the style at the atomic inline itself wraps:
		// in a span that does not, the iterator is asked at the close tag
		// (HandleCloseTag, line_breaker.cc:4061-4062 @ a9f50e52). And it
		// may break before one whatever the text before it ends with
		// (CanBreakAfter, line_breaker.cc:1232-1248 @ a9f50e52). One that
		// ends a ruby annotation is not on the
		// line: the column's base text is asked about, below. Not ported:
		// the sticky images quirk, and a text combine, which is asked as
		// text.
		if i >= 0 && lb.itemsData.Items[i].Type == InlineItemAtomicInline && lb.autoWrapAfterItem(i) {
			return true
		}
		if j := lb.itemIndexAt(textStart); j >= 0 && lb.itemsData.Items[j].Type == InlineItemAtomicInline && (i < 0 || lb.autoWrapAfterItem(i)) {
			return true
		}
	}
	settings := lb.lineBreakSettingsFor(style)
	// A tag that turns auto_wrap_ on asks at its own place, before the control
	// a ruby column's start or end wrote (ComputeCanBreakAfter in HandleOpenTag
	// and HandleCloseTag, line_breaker.cc:3992-3997, :4061-4062 @ a9f50e52,
	// :4061-4066, :4130-4131 @ feb46ee8).
	atTag := i >= 0 && !lb.autoWrapAfterItem(i)
	if !inColumn && atTag && lb.opensRubyColumnAfter(i, afterControls) {
		_, size := utf8.DecodeLastRuneInString(content[:textStart])
		return newBreakIterator(content[textStart-size:textStart]+string(firstStrongIsolate), settings).IsBreakable(size)
	}
	if !inColumn {
		if lb.joinsMarksAtLineStart(textStart, settings) {
			return false
		}
		it := lb.breakIterator(settings)
		// HandleBidiControlItem asks again after the control an element's
		// start or end wrote (line_breaker.cc:3034-3081 @ feb46ee8;
		// :3000-3041 @ a9f50e52 does so only at an element's end).
		return it.IsBreakable(textStart) ||
			(afterControls > textStart && !lb.isRubyColumnControl(afterControls) && it.IsBreakable(afterControls))
	}
	// afterControls, not textStart: the text after the break starts there.
	key := rubyColumnBreakKey{afterControls, lb.overrideBreakAnywhere}
	if breakable, ok := lb.breakableAfterRubyColumn[key]; ok {
		return breakable
	}
	// What the iterator is asked about: the text before the break, and the
	// text after the column.
	var before string
	var breakAt int
	if column.HasAnnotation() {
		// CanBreakAfterRubyColumn: the break after a column with ruby-text
		// is asked in the base text followed by the text after the column,
		// whatever its annotation ends with; an empty base has no character
		// to break after (line_breaker.cc:3640-3665 @ a9f50e52). A ruby
		// nested in the base is not looked into: its annotation text ends
		// the span.
		at, empty := lb.rubyBaseTextEnd(column)
		if empty {
			return false
		}
		before = content[lb.itemsData.Items[column.ColumnStart].EndOffset:at]
		// The control that ends an element or a column without ruby-text in
		// the base is base text in Blink. StripBidiControls removed it.
		for j := column.BaseEnd - 1; j > column.ColumnStart && lb.itemsData.Items[j].EndOffset == at; j-- {
			if lb.itemsData.Items[j].bidiControlAfter {
				before += string(popDirectionalIsolate)
				break
			}
		}
		breakAt = len(before)
	} else {
		// A column without ruby-text is laid out as items of the line
		// (HandleRuby, line_breaker.cc:3328-3331 @ a9f50e52). Blink asks
		// whether the line may break after its last text item past the
		// bidi control the column close wrote (CanBreakAfter and
		// IgnorableBidiControlLength, :1223-1228, :1303-1320 @ a9f50e52;
		// :1238-1263, :1339-1356 @ feb46ee8). louis14 strips the controls
		// from TextContent (StripBidiControls), so the control is put back
		// for the question: class CM, it joins the character before it, and
		// after a space stands for an alphabetic (UAX #14 LB9, LB10).
		// Min-content asks before the control, as above.
		_, size := utf8.DecodeLastRuneInString(content[:textStart])
		before = content[textStart-size:textStart] + string(popDirectionalIsolate)
		breakAt = len(before)
		if lb.mode == LineBreakerMinContent || atTag {
			breakAt = size
		}
	}
	// The character after the break decides, with the few after it that a
	// rule may look ahead to: Blink gives its iterator all the text after
	// the column.
	breakable := newBreakIterator(before+firstBreakContext(after), settings).IsBreakable(breakAt)
	if lb.breakableAfterRubyColumn == nil {
		lb.breakableAfterRubyColumn = map[rubyColumnBreakKey]bool{}
	}
	lb.breakableAfterRubyColumn[key] = breakable
	return breakable
}

// breakContext is how many characters on either side of an offset the rules of
// UAX #14 are given when only a part of the text is asked about.
const breakContext = 4

// firstBreakContext returns the characters s starts with, breakContext at most.
func firstBreakContext(s string) string {
	for i, n := 0, 0; i < len(s); n++ {
		if n == breakContext {
			return s[:i]
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return s
}

// lastBreakContext returns the characters s ends with, breakContext at most.
func lastBreakContext(s string) string {
	start := len(s)
	for n := 0; start > 0 && n < breakContext; n++ {
		_, size := utf8.DecodeLastRuneInString(s[:start])
		start -= size
	}
	return s[start:]
}

// opensRubyColumnAfter reports whether a ruby column opens at offset, with
// no text between it and item i.
func (lb *LineBreaker) opensRubyColumnAfter(i, offset int) bool {
	for _, item := range lb.itemsData.Items[i+1:] {
		switch item.Type {
		case InlineItemOpenTag, InlineItemCloseTag, InlineItemFloat, InlineItemOutOfFlow:
		default:
			return item.Type == InlineItemOpenRubyColumn && item.StartOffset <= offset
		}
	}
	return false
}

// closeTagBreaksBeforeSpace reports whether the line may break after close
// tag item i for the breakable space that comes next: where the style after
// the tag allows a break before a space, or where a space comes before the
// tag too, although the line may not break between two spaces of one text; and
// not where an open tag or a bidi control comes first (HandleCloseTag,
// core/layout/inline/line_breaker.cc:4046-4060 @ a9f50e52, :4115-4129 @ feb46ee8).
func (lb *LineBreaker) closeTagBreaksBeforeSpace(i int) bool {
	content, items := lb.itemsData.TextContent, lb.itemsData.Items
	offset := items[i].EndOffset
	// Blink's text has no collapsible space at its start
	// (AppendCollapseWhitespace, core/layout/inline/
	// inline_items_builder.cc:802 @ a9f50e52, :806 @ feb46ee8).
	if offset == 0 || offset >= len(content) || !isLineBreakerSpace(content[offset]) || !lb.autoWrapAfterItem(i-1) ||
		lb.wrapAfterItem(i).onlyAfterSpace && !isLineBreakerSpace(content[offset-1]) ||
		i+1 < len(items) && items[i+1].Type == InlineItemOpenTag {
		return false
	}
	return !items[i].bidiControlNext
}

// isLineBreakerSpace is the line breaker's own IsBreakableSpace, which leaves
// newlines out (core/layout/inline/line_breaker.cc:186-188 @ a9f50e52, :187-189
// @ feb46ee8).
func isLineBreakerSpace(c byte) bool { return c == ' ' || c == '\t' }

// beforeBidiControls returns the offset before the bidi controls that end
// right before offset and that no item has: those that an element's start or
// end wrote (appendOpaque), not those in its text.
func (lb *LineBreaker) beforeBidiControls(offset int) int {
	for offset > 0 {
		r, size := utf8.DecodeLastRuneInString(lb.itemsData.TextContent[:offset])
		if !isBidiControlChar(r) || lb.itemIndexAt(offset-1) >= 0 {
			break
		}
		offset -= size
	}
	return offset
}

// afterRubyColumnControls returns offset moved past the bidi controls that
// follow it and that the start or end of a ruby column wrote: the text Blink
// asks about after a column starts past them, at the next item with text that
// is not a column's (CanBreakAfterRubyColumn and IgnorableBidiControlLength,
// core/layout/inline/line_breaker.cc:3661-3663, :1303-1320 @ a9f50e52,
// :3718-3720, :1339-1356 @ feb46ee8).
func (lb *LineBreaker) afterRubyColumnControls(offset int) int {
	for content := lb.itemsData.TextContent; offset < len(content); {
		r, size := utf8.DecodeRuneInString(content[offset:])
		if !isBidiControlChar(r) || !lb.isRubyColumnControl(offset+size) {
			break
		}
		offset += size
	}
	return offset
}

// isRubyColumnControl reports whether the bidi control that ends at offset is
// the one the start or end of a ruby column wrote. Blink has it in the
// column's own item, not in a kBidiControl item (core/layout/inline/
// inline_items_builder.cc:1624 and :1669 @ a9f50e52, :1620 and :1665 @
// feb46ee8).
func (lb *LineBreaker) isRubyColumnControl(offset int) bool {
	items := lb.itemsData.Items
	_, size := utf8.DecodeLastRuneInString(lb.itemsData.TextContent[:offset])
	start := offset - size
	for i := sort.Search(len(items), func(j int) bool { return items[j].StartOffset >= start }); i < len(items) && items[i].StartOffset <= offset; i++ {
		// The control is before the item that opens a column, and after the
		// one that closes it (openRubyColumn, closeOrStripRubyColumn).
		if items[i].Type == InlineItemOpenRubyColumn && items[i].StartOffset == offset ||
			items[i].Type == InlineItemCloseRubyColumn && items[i].StartOffset == start {
			return true
		}
	}
	return false
}

// rubyBaseTextEnd returns the offset where the base text of column ends,
// and whether the base has no text.
func (lb *LineBreaker) rubyBaseTextEnd(column RubyItemIndexes) (at int, empty bool) {
	items := lb.itemsData.Items
	at = items[column.BaseEnd].StartOffset
	return at, at <= items[column.ColumnStart].EndOffset
}

// rubyColumnClosingAt returns the ruby column that closes at offset right
// after the character before offset, which is the column's last. ok is
// false when there is none, and when another column opens between the two:
// a line breaks before a column as if its opening control were not there
// (LineBreaker::CanBreakAfter, core/layout/inline/line_breaker.cc:1238-1261 @
// feb46ee8; a9f50e52 still asked past that control, :1223-1228).
func (lb *LineBreaker) rubyColumnClosingAt(offset int) (column RubyItemIndexes, ok bool) {
	if lb.rubyColumnClosing == nil {
		lb.rubyColumnClosing = map[int]RubyItemIndexes{}
		items := lb.itemsData.Items
		var open []int // the columns open at item j
		lastOpen, lastContent := -1, -1
		for j, item := range items {
			switch {
			case item.Type == InlineItemOpenRubyColumn:
				open = append(open, j)
				lastOpen = j
			case item.Type == InlineItemCloseRubyColumn && len(open) > 0:
				start := open[len(open)-1]
				open = open[:len(open)-1]
				if lastContent > lastOpen && items[lastContent].EndOffset == item.StartOffset {
					lb.rubyColumnClosing[item.StartOffset] = ParseRubyInInlineItems(items, start)
				}
			case item.EndOffset > item.StartOffset:
				lastContent = j
			}
		}
	}
	column, ok = lb.rubyColumnClosing[offset]
	return column, ok
}

// knownResults is what the breaker found out about the first results on the
// line, so that a line that keeps its items when they overflow does not look at
// all of them again for each one that follows. Blink keeps can_break_after on
// the results (core/layout/inline/inline_item_result.h:165 @ a9f50e52 and @
// feb46ee8); here it is set on them when it is first asked for (breaksEnd).
type knownResults struct {
	// emptyEnd is the number of first results that are known to be empty
	// (startsWithEmptyResults).
	emptyEnd int
	// breaksEnd is the number of first results whose CanBreakAfter is set
	// (resultCanBreakAfter).
	breaksEnd int
}

// reset forgets everything, for a line that starts or ends elsewhere.
func (k *knownResults) reset() {
	*k = knownResults{}
}

// cut forgets what is known about the results from n on, which change.
func (k *knownResults) cut(n int) {
	k.emptyEnd = min(k.emptyEnd, n)
	k.breaksEnd = min(k.breaksEnd, n)
}

// computeBaseDirection is the base direction of the next line: under
// unicode-bidi: plaintext that of its own paragraph, the text between two
// forced breaks (LineBreaker::ComputeBaseDirection, core/layout/inline/
// line_breaker.cc:641-675 @ feb46ee8, from the text; here the bidi algorithm
// already found it for each item). Where bidi is not resolved, for min/max
// sizes, it is the block's.
func (lb *LineBreaker) computeBaseDirection() Direction {
	if len(lb.itemsData.ParagraphLevels) > 0 && lb.currentItemIndex < len(lb.itemsData.Items) {
		return DirectionFromLevel(lb.itemsData.Items[lb.currentItemIndex].ParagraphLevel)
	}
	return lb.baseDirection
}

// NextLine produces the next line of content. Returns false when all
// content has been consumed (LineBreaker::NextLine, core/layout/inline/
// line_breaker.cc:893-1007 @ a9f50e52, :897-1022 @ feb46ee8).
func (lb *LineBreaker) NextLine(line *LineInfo) bool {
	if lb.done {
		return false
	}
	lb.prepareNextLine(line)
	return lb.breakLine(line)
}

// breaksSpacesAfterItem reports whether the style current once item i is handled
// wraps after every one of its spaces (ComputedStyle::ShouldBreakSpaces in
// LineBreaker::SetCurrentStyleForce, core/layout/inline/line_breaker.cc:
// 4626-4628 @ a9f50e52, :4695-4697 @ feb46ee8).
func (lb *LineBreaker) breaksSpacesAfterItem(i int) bool {
	return lb.autoWrapAfterItem(i) && lb.lineBreakSettingsFor(lb.wrapAfterItem(i).style).breakSpace == text.BreakAfterEverySpace
}

// currentBreakSettings is what break_iterator_ and break_anywhere_if_overflow_
// are set to once the items before currentItemIndex are handled: the settings
// of the latest current style that wraps, looking back to the style the line
// starts in, since only such a style sets them
// (LineBreaker::SetCurrentStyleForce, core/layout/inline/
// line_breaker.cc:4547-4633 @ a9f50e52, :4616-4702 @ feb46ee8; the
// constructor of LineBreaker, :553 @ a9f50e52, :560 @ feb46ee8). Until one
// does the type is LineBreakType::kNormal (LazyLineBreakIterator,
// platform/text/text_break_iterator.h:125 @ a9f50e52, :126 @ feb46ee8).
func (lb *LineBreaker) currentBreakSettings() lineBreakSettings {
	for i := lb.currentItemIndex - 1; i >= lb.lineStartItem-1; i-- {
		if lb.autoWrapAfterItem(i) {
			return lb.lineBreakSettingsFor(lb.wrapAfterItem(i).style)
		}
	}
	return lineBreakSettings{breakType: text.LineBreakNormal}
}

// setDisablePhrase sets disablePhrase, and drops what the breaker keeps that
// was computed with the other value.
func (lb *LineBreaker) setDisablePhrase(disablePhrase bool) {
	if lb.disablePhrase == disablePhrase {
		return
	}
	lb.disablePhrase = disablePhrase
	clear(lb.breakSettings)
	clear(lb.breakableAfterRubyColumn)
}

// prepareNextLine resets what is kept per line (LineBreaker::PrepareNextLine,
// core/layout/inline/line_breaker.cc:810-891 @ a9f50e52, :814-895 @ feb46ee8).
func (lb *LineBreaker) prepareNextLine(line *LineInfo) {
	line.Results = line.Results[:0]
	line.HasOverflow = false
	line.Width = 0
	line.HasForcedBreak = false
	line.HasContent = false
	line.IsLastLine = false
	line.HangWidth = 0
	line.endOffsetForJustify = len(lb.itemsData.TextContent)
	line.IsBlockInInline = false
	line.BaseDirection = lb.computeBaseDirection()
	// CSS Ruby Phase 2: reset the ruby-specific fields too so a
	// LineInfo reused across NextLine calls doesn't carry stale ruby
	// columns or sub-line role flags from the previous line.
	line.IsRubyBase = false
	line.IsRubyText = false
	line.LineStyle = nil
	line.RubyColumns = line.RubyColumns[:0]
	lb.position = 0
	lb.lineStartItem = lb.currentItemIndex
	previousStart := lb.lineStartOffset
	lb.lineStartOffset = lb.currentTextOffset
	if lb.currentItemIndex < len(lb.itemsData.Items) {
		lb.lineStartOffset = max(lb.lineStartOffset, lb.itemsData.Items[lb.currentItemIndex].StartOffset)
	}
	// The marks a line starts among end where they did for the last line.
	if lb.lineStartOffset < previousStart || lb.lineStartOffset >= lb.lineStartMarksEnd {
		lb.lineStartMarksEnd = lb.lineStartOffset
		for _, r := range lb.itemsData.TextContent[lb.lineStartOffset:] {
			countLineWork(1)
			if !text.IsLineBreakCombiningMark(r) {
				break
			}
			lb.lineStartMarksEnd += utf8.RuneLen(r)
		}
	}
	lb.known.reset()
	lb.setDisablePhrase(false)
	lb.overrideBreakAnywhere = false
	lb.disableBisectLineBreak = false
	lb.disableScoreLineBreak = lb.isScoring && lb.breaksSpacesAfterItem(lb.currentItemIndex-1)
	lb.maybeHaveEndOverhang = false
	lb.hyphenEnd = 0
	lb.trailingWhitespace = whitespaceLeading
}

// breakLine puts items on the line until it is full or they run out
// (LineBreaker::BreakLine, core/layout/inline/line_breaker.cc:1009-1147 @
// a9f50e52, :1024-1162 @ feb46ee8), and finishes it. Returns false when there
// was nothing left to put on it.
func (lb *LineBreaker) breakLine(line *LineInfo) bool {
	// A line that sizes its block to min-content overflows: it ends at the
	// first opportunity, with no call of HandleOverflow (:1012-1018 @
	// a9f50e52, :1027-1033 @ feb46ee8).
	lb.state = lineBreakContinue
	if lb.mode == LineBreakerMinContent {
		lb.state = lineBreakOverflow
	}
	items := lb.itemsData.Items
	for lb.state != lineBreakDone {
		if lb.currentItemIndex >= len(items) {
			// Still check overflow because the last item may have overflowed
			// (:1030-1034 @ a9f50e52, :1045-1049 @ feb46ee8).
			if lb.handleOverflowIfNeeded(line) && lb.currentItemIndex < len(items) {
				continue
			}
			lb.position -= lb.removeHyphen(line)
			lb.done = true
			if len(line.Results) == 0 {
				return false
			}
			break
		}
		// The line ends where it is told to (:1041-1042 @ a9f50e52,
		// :1056-1057 @ feb46ee8).
		if lb.breakAt != nil && compareItemTextIndex(InlineItemTextIndex{lb.currentItemIndex, lb.currentTextOffset}, lb.breakAt.offset) >= 0 {
			break
		}

		// "If |state_| is overflow, break at the earliest break opportunity"
		// (:1045-1050 @ a9f50e52, :1060-1065 @ feb46ee8).
		if lb.state == lineBreakOverflow && lb.canBreakAfterLast(line) {
			lb.state = lineBreakTrailing
		}
		item := items[lb.currentItemIndex]
		// The line ends before an item that is not trailable, still in this
		// state (:1102-1105 @ a9f50e52, :1117-1120 @ feb46ee8). A greedy line that
		// is broken again has all of the items that it had.
		if lb.state == lineBreakTrailing && !isTrailableItemType(item.Type) && !(lb.breakAt != nil && lb.breakAt.isGreedy) {
			break
		}

		switch item.Type {
		case InlineItemText:
			lb.handleText(item, line)
		case InlineItemControl:
			lb.handleControl(item, line)
		case InlineItemOpenTag:
			lb.handleOpenTag(item, line)
			lb.currentItemIndex++
		case InlineItemCloseTag:
			lb.handleCloseTag(item, line)
			lb.currentItemIndex++
		case InlineItemAtomicInline:
			lb.handleAtomicInline(item, line)
		case InlineItemFloat:
			lb.handleFloat(item, line)
			lb.currentItemIndex++
		case InlineItemBlockInInline:
			lb.handleBlockInInline(item, line)
		case InlineItemOutOfFlow:
			// OOF items don't participate in line layout. Record them with
			// zero advance so their static inline position is captured
			// (HandleOutOfFlowPositioned and AddItem, core/layout/inline/
			// line_breaker.cc:3899-3925 and :575-593 @ a9f50e52; :3968-3994
			// and :582-597 @ feb46ee8).
			lb.addItem(item, line, item.StartOffset, item.StartOffset)
			lb.currentItemIndex++
		case InlineItemOpenRubyColumn:
			// A ruby column with an annotation is one result (HandleRuby,
			// :3278-3449 @ 4883d11fef); of one without, only the items inside
			// are put on the line.
			if lb.handleRuby(item, line) {
				lb.handleOverflowIfNeeded(line)
			} else {
				lb.currentItemIndex++
			}
		default:
			// The close of a ruby column and a ruby line placeholder take no
			// room (:1059-1060 @ 4883d11fef).
			lb.currentItemIndex++
		}
	}
	// Negative margins take from the width, also to below 0, which counts when
	// the line is aligned (ComputeLineLocation, core/layout/inline/
	// line_breaker.cc:1149-1155 @ a9f50e52, :1164-1170 @ feb46ee8;
	// LineInfo::WidthForAlignment, line_info.h:157-159 @ feb46ee8).
	line.Width = lb.position
	if lb.overrideAvailableWidth > 0 {
		// "Clear the overridden available width so that `line_info` has the
		// original available width for aligning." (:983-988 @ a9f50e52,
		// :998-1003 @ feb46ee8).
		lb.overrideAvailableWidth, lb.breakAt = 0, nil
		lb.updateAvailableWidth(lb.opportunityWidth)
	}
	line.AvailableWidth = lb.availableWidth
	lb.finishLine(line)
	return true
}

// lineWork, where a test sets it, counts what laying out lines looks at:
// results of the line, characters and offsets in the text, and layout
// opportunities. No Blink analog: it shows how the work grows with the
// content, which the time a test takes does not show reliably.
var lineWork *int

// handleText puts the text of an item on the line, as much as fits
// (LineBreaker::HandleText, core/layout/inline/line_breaker.cc:1322-1504 @
// a9f50e52, :1358-1540 @ feb46ee8).
func (lb *LineBreaker) handleText(item *InlineItem, line *LineInfo) {
	if lb.state == lineBreakTrailing {
		lb.handleTrailingSpaces(item, line)
		return
	}
	content := lb.itemsData.TextContent
	start, end := max(item.StartOffset, lb.currentTextOffset), item.EndOffset

	// Skip leading collapsible spaces (CSS 2.1 §16.6.1). The line is still
	// "leading" until text or an atomic inline lands on it (line.HasContent):
	// open tags, floats and text-indent do not end it (HandleOpenTag leaves
	// trailing_whitespace_ == WhitespaceState::kLeading alone).
	if !line.HasContent && !cssPreservesWhitespace(item.Style) {
		start = end - len(strings.TrimLeftFunc(content[start:end], text.IsCollapsibleSpace))
	}
	if start == end {
		if lb.isScoring && lb.itemsData.isInBlinkItems(lb.currentItemIndex) {
			// HandleEmptyText, core/layout/inline/line_breaker.cc:2075-2083 @
			// feb46ee8, :2034-2042 @ a9f50e52.
			lb.addEmptyText(item, line, end)
		}
		lb.moveTo(lb.currentItemIndex+1, end)
		return
	}
	lb.currentTextOffset = start

	// Go on if the last trailable items overflowed: a breakable space is
	// trailable, and goes on the line before HandleOverflow.
	autoWrap := lb.autoWrapAfterItem(lb.currentItemIndex)
	if lb.state == lineBreakContinue && !lb.canFitOnLine() {
		if first, _ := utf8.DecodeRuneInString(content[start:]); autoWrap && text.IsBreakableSpace(first) {
			lb.handleTrailingSpaces(item, line)
			if lb.state != lineBreakDone {
				lb.state = lineBreakContinue
				return
			}
		}
		lb.handleOverflow(line)
		return
	}
	// Tabs are as wide as their place makes them here, and keep that width
	// where the line loses a hyphen or a ruby column overhangs them:
	// HandleControlItem shapes them before HandleText does either (inline/
	// line_breaker.cc:2966-2973 @ a9f50e52, :2999-3007 @ feb46ee8).
	shapedAt := lb.position
	lb.position -= lb.removeHyphen(line)

	// A ruby column before this text may overhang it.
	if lb.maybeHaveEndOverhang {
		lb.position -= lb.commitPendingEndOverhang(item, start, end, lb.shapeTextAt(item, shapedAt, start, end).size, line)
	}

	i := len(line.Results)
	r := lb.addItem(item, line, start, end)
	line.HasContent = true
	if !autoWrap {
		// Text whose style does not wrap is never broken inside. Overflow is
		// found at the next item.
		r.setText(lb.shapeTextAt(item, shapedAt, start, end))
		lb.position += r.InlineSize
		lb.trailingWhitespace = whitespaceUnknown
		lb.moveToNextOf(r)
		return
	}

	settings := lb.lineBreakSettingsFor(item.Style)
	if lb.mode == LineBreakerMinContent && lb.parent == nil && lb.handleTextForFastMinContent(r, settings, shapedAt) {
		return
	}
	var fits, breaksHere bool
	if lb.breakAt != nil {
		fits, breaksHere = true, lb.breakTextAt(line, i, shapedAt)
	} else {
		available := lb.availableWidthToFit() - lb.position
		fits = lb.breakText(line, i, shapedAt, available, available)
	}
	lb.position += r.InlineSize
	lb.moveToNextOf(r)
	if fits {
		if breaksHere {
			// "Only trailing spaces or trailing items can follow" (:1426-1435
			// @ a9f50e52, :1462-1471 @ feb46ee8).
			lb.state = lineBreakTrailing
		}
		if r.TextEnd < item.EndOffset {
			// The break point is found, and text follows.
			lb.handleTrailingSpaces(item, line)
		}
		return
	}
	if r.noShapeResult {
		lb.handleOverflow(line)
		return
	}
	if r.hasOnlyPreWrapTrailingSpaces {
		lb.state = lineBreakTrailing
		if last, _ := utf8.DecodeLastRuneInString(content[:r.TextEnd]); cssPreservesWhitespace(item.Style) && text.IsBreakableSpace(last) && (lb.parent == nil || i > 0) {
			// The spaces hang: handleTrailingSpaces puts them on the line.
			lb.rewind(line, i)
		}
		return
	}
	// "If we've already overflowed, just add everything until the next break
	// opportunity."
	if lb.state == lineBreakOverflow {
		if lb.canBreakAfterLast(line) {
			lb.state = lineBreakTrailing
		}
		return
	}
	// "If this is all trailable spaces, this item is trailable, and next item
	// maybe too."
	if strings.TrimLeftFunc(content[r.TextStart:r.TextEnd], text.IsBreakableSpace) == "" {
		return
	}
	lb.handleOverflow(line)
}

// moveTo makes the item at itemIndex the next to put on the line, from the
// text offset textOffset.
func (lb *LineBreaker) moveTo(itemIndex, textOffset int) {
	lb.currentItemIndex, lb.currentTextOffset = itemIndex, textOffset
}

// moveToNextOf makes what follows a result the next to put on the line
// (LineBreaker::MoveToNextOf(const InlineItemResult&), core/layout/inline/
// line_breaker.cc:4655-4674 @ a9f50e52, :4724-4743 @ feb46ee8).
func (lb *LineBreaker) moveToNextOf(r *InlineItemResult) {
	switch {
	case r.RubyColumn != nil:
		end := ParseRubyInInlineItems(lb.itemsData.Items, r.ItemIndex).ColumnEnd
		lb.moveTo(end+1, lb.itemsData.Items[end].EndOffset)
	case r.Item.hasTextFragment() && r.TextEnd < r.Item.EndOffset:
		lb.moveTo(r.ItemIndex, r.TextEnd)
	default:
		lb.moveTo(r.ItemIndex+1, r.Item.EndOffset)
	}
}

// addHyphen adds a hyphen after the text of result i, and returns how much
// wider that makes it (LineBreaker::AddHyphen, core/layout/inline/
// line_breaker.cc:732-765 @ a9f50e52, :736-769 @ feb46ee8).
func (lb *LineBreaker) addHyphen(line *LineInfo, i int) float64 {
	r := &line.Results[i]
	r.hyphen = lb.shapeHyphen(r.Item, r.TextStart, r.TextEnd)
	r.InlineSize += r.hyphen.advance()
	r.hyphenated = true
	lb.hyphenEnd = i + 1
	return r.hyphen.advance()
}

// removeHyphen takes the hyphen off the line, if it has one, and returns how
// much narrower that makes it (LineBreaker::RemoveHyphen, core/layout/inline/
// line_breaker.cc:771-780 @ a9f50e52, :775-784 @ feb46ee8).
func (lb *LineBreaker) removeHyphen(line *LineInfo) float64 {
	if lb.hyphenEnd == 0 {
		return 0
	}
	r := &line.Results[lb.hyphenEnd-1]
	size := r.hyphen.advance()
	r.InlineSize -= size
	r.hyphen = hyphenResult{}
	lb.hyphenEnd = 0
	return size
}

// restoreLastHyphen draws the hyphen again that the text ending the line had
// before more items were put after it (LineBreaker::RestoreLastHyphen,
// core/layout/inline/line_breaker.cc:784-799 @ a9f50e52, :788-803 @ feb46ee8).
func (lb *LineBreaker) restoreLastHyphen(line *LineInfo) {
	for i := len(line.Results) - 1; i >= 0; i-- {
		countLineWork(1)
		r := &line.Results[i]
		if r.hyphenated {
			lb.addHyphen(line, i)
			return
		}
		if r.Item.Type == InlineItemText || r.Item.Type == InlineItemAtomicInline {
			return
		}
	}
}

// breakTextAt ends the text of result i, which starts at position on the line,
// where breakAt has it end. It reports whether that is in this text or before
// it, so that only spaces follow on the line (LineBreaker::BreakTextAt, core/
// layout/inline/line_breaker.cc:1761-1792 @ a9f50e52, :1802-1833 @ feb46ee8).
func (lb *LineBreaker) breakTextAt(line *LineInfo, i int, position float64) bool {
	r := &line.Results[i]
	lb.known.cut(i)
	breaksHere := r.ItemIndex >= lb.breakAt.end.ItemIndex
	if breaksHere {
		// The end can be before the spaces that the line starts with.
		r.TextEnd = max(r.TextStart, lb.breakAt.end.TextOffset)
	}
	if r.TextStart < r.TextEnd {
		r.setText(lb.shapeTextAt(r.Item, position, r.TextStart, r.TextEnd))
		if lb.breakAt.hyphenated {
			lb.addHyphen(line, i)
		}
	}
	r.CanBreakAfter, r.breakAfterKnown = true, true
	lb.trailingWhitespace = whitespaceNone
	return breaksHere
}

// breakText ends the text of result i, which starts at position on the line,
// where it fits in available, and with its hyphen in availableWithHyphens
// (LineBreaker::BreakText, core/layout/inline/line_breaker.cc:1603-1759 @
// a9f50e52, :1639-1800 @ feb46ee8). It reports whether it fits.
func (lb *LineBreaker) breakText(line *LineInfo, i int, position, available, availableWithHyphens float64) bool {
	r := &line.Results[i]
	settings := lb.lineBreakSettingsFor(r.Item.Style)
	lb.known.cut(i)
	r.CanBreakAfter, r.breakAfterKnown = false, false
	r.hyphenated, r.hyphen = false, hyphenResult{}
	var shaped shapedLine
	for {
		shaped = lb.shapeLine(r.Item, settings, r.TextStart, position, max(available, 0))
		r.noShapeResult = shaped.end == r.TextStart
		if r.noShapeResult {
			r.shapeResult = nil
			r.TextEnd, r.InlineSize = r.Item.EndOffset, availableWithHyphens+1
			r.hasOnlyPreWrapTrailingSpaces, r.mayBreakInside = false, false
			return false
		}
		r.TextEnd = shaped.end
		r.setText(shaped.shapedText)
		if shaped.hyphenated {
			space := availableWithHyphens - r.InlineSize
			fits := !shaped.overflow && r.InlineSize <= available
			if hyphen := lb.addHyphen(line, i); fits && space >= 0 && hyphen > space {
				available -= hyphen
				lb.removeHyphen(line)
				r.hyphenated = false
				continue
			}
		}
		break
	}
	r.hasOnlyPreWrapTrailingSpaces = shaped.trailingSpaces
	lb.trailingWhitespace = whitespaceUnknown
	if r.TextEnd < r.Item.EndOffset {
		r.CanBreakAfter, r.breakAfterKnown = true, true
		if settings.breakType != text.LineBreakBreakCharacter {
			lb.trailingWhitespace = whitespaceNone
		}
	}
	r.mayBreakInside = !shaped.overflow
	return r.InlineSize <= availableWithHyphens
}

// shapedLine is what shapeLine found: where the text ends on the line, and its
// shape result, without a hyphen. The text ends in a hyphen if hyphenated; no
// opportunity fits if overflow; and it is only spaces that hang, and do not
// fit, if trailingSpaces.
type shapedLine struct {
	shapedText
	end                                  int
	hyphenated, overflow, trailingSpaces bool
}

// shapeLine finds where to end the text of item that starts at offset start, at
// position on the line, for it to fit in available
// (ShapingLineBreaker::ShapeLine, platform/fonts/shaping/
// shaping_line_breaker.cc:265-605 @ a9f50e52, :269-631 @ feb46ee8). The spaces
// after the last word that fits hang, and are not part of the text. Where not
// even the first word fits, the text ends after it, or at its start if it may
// break anywhere instead (kNoResultIfOverflow).
//
// Blink finds the first character that does not fit in the shape result of the
// whole item, and goes back from it to an opportunity that fits; this goes
// through the opportunities up to it.
func (lb *LineBreaker) shapeLine(item *InlineItem, settings lineBreakSettings, start int, position, available float64) shapedLine {
	content, textEnd := lb.itemsData.TextContent, item.EndOffset
	at := func(end int) shapedLine {
		return shapedLine{shapedText: lb.shapeTextAt(item, position, start, end), end: end, hyphenated: endsInSoftHyphen(content[start:end])}
	}
	style := lb.styleOf(item)
	if lb.mode == LineBreakerMaxContent || style != nil && style.GetLetterSpacing() < 0 {
		// Words narrower than nothing may make text fit again.
		if whole := at(textEnd); whole.size <= available || lb.mode == LineBreakerMaxContent {
			return whole
		}
	}

	it := lb.breakIterator(settings)
	wordStart, wordEnd := start, start
	fitsTo := func(end int) bool {
		countLineWork(1)
		return lb.textFits(item, position, start, end, available)
	}
	for previous, next := start, start; ; previous = next {
		next = lb.nextBreakOpportunity(it, settings, previous, textEnd)
		if fitsTo(next) {
			if next == textEnd {
				return at(textEnd)
			}
			wordStart = next
			continue
		}
		if previous == wordStart {
			wordEnd = next
		} else if word := settings.withoutHangingSpaces(content[previous:next]); word != "" && previous+len(word) < next && fitsTo(previous+len(word)) {
			wordStart, wordEnd = previous, next
		}
		// The text is wider if it ends inside a ligature over a space than if
		// it goes on, so a later opportunity may fit where this one does not.
		if next == textEnd || !lb.positionFits(item, start, next, available) {
			break
		}
	}
	if settings.hyphenation != nil {
		return lb.shapeLineWithHyphenation(start, wordStart, wordEnd, at, fitsTo, settings)
	}

	// endAt ends the text at the opportunity, before the spaces that hang.
	firstRune := func() int {
		_, size := utf8.DecodeRuneInString(content[start:])
		return start + size
	}
	endAt := func(opportunity int) shapedLine {
		return at(max(start+len(settings.withoutHangingSpaces(content[start:opportunity])), firstRune()))
	}
	if word := settings.withoutHangingSpaces(content[wordStart:wordEnd]); wordStart+len(word) < wordEnd {
		if word == "" {
			// "If we are in the middle of a trailing space sequence, … we
			// should look for breaking opportunities after the end of the
			// sequence": from the first space that does not fit, which may
			// itself follow an opportunity.
			opportunity := wordEnd
			if wordStart > start {
				_, size := utf8.DecodeRuneInString(content[wordStart:])
				if !fitsTo(wordStart + size) {
					opportunity = wordStart
				}
			}
			if settings.withoutHangingSpaces(content[start:opportunity]) == "" {
				spaces := at(opportunity)
				spaces.trailingSpaces = true
				return spaces
			}
			return endAt(opportunity)
		}
		if fitsTo(wordStart + len(word)) {
			return endAt(wordEnd)
		}
	}
	if settings.breakType == text.LineBreakBreakAll && wordStart > start {
		// Blink looks for the opportunity backwards, where word-break:
		// break-all has none after a combining mark that it finds forwards
		// (ShapingLineBreaker::PreviousBreakOpportunity, platform/fonts/shaping/
		// shaping_line_breaker.cc:173-189 @ a9f50e52, :177-193 @ feb46ee8).
		opportunity := it.PreviousBreakOpportunity(wordStart, start)
		if opportunity <= start {
			wordEnd = min(it.NextBreakOpportunityUpTo(wordStart, textEnd), textEnd)
		}
		wordStart = opportunity
	}
	if wordStart > start {
		return endAt(wordStart)
	}
	if lb.noResultIfOverflow(settings) {
		return shapedLine{end: start}
	}
	var shaped shapedLine
	if wordEnd < textEnd {
		shaped = endAt(wordEnd)
	} else {
		shaped = at(textEnd)
	}
	shaped.overflow = true
	return shaped
}

// noResultIfOverflow reports whether text that has no opportunity that fits is
// not to be shaped, for the line may be broken again at any character
// (kNoResultIfOverflow in LineBreaker::BreakText, core/layout/inline/
// line_breaker.cc:1668-1672 @ a9f50e52, :1704-1708 @ feb46ee8).
func (lb *LineBreaker) noResultIfOverflow(settings lineBreakSettings) bool {
	return settings.breakAnywhereIfOverflow && !lb.overrideBreakAnywhere && lb.mode != LineBreakerMinContent
}

// shapeLineWithHyphenation is shapeLine for text of hyphens: auto whose word
// from wordStart to wordEnd is the first not to fit. The text may end inside
// the word, and keeps the spaces that fit: they do not hang. The end is the
// last place the word may be hyphenated at that fits, or, for a line that
// overflows, the first that does not (both ShapingLineBreaker::Hyphenate,
// platform/fonts/shaping/shaping_line_breaker.cc:110-140 and :142-189 @
// a9f50e52, :113-143 and :145-193 @ feb46ee8).
func (lb *LineBreaker) shapeLineWithHyphenation(start, wordStart, wordEnd int, at func(end int) shapedLine, fitsTo func(end int) bool, settings lineBreakSettings) shapedLine {
	content := lb.itemsData.TextContent
	// The word ends at the next opportunity, in this item or not, before the
	// spaces there.
	word := content[wordStart:lb.breakIterator(settings).NextBreakOpportunity(wordEnd)]
	word = strings.TrimRightFunc(word, isBreakableSpaceOrOtherSeparator)
	// The first character that does not fit.
	var ends []int
	for offset, r := range content[wordStart:wordEnd] {
		ends = append(ends, wordStart+offset+utf8.RuneLen(r))
	}
	candidate := wordStart
	if n := sort.Search(len(ends), func(i int) bool { return !fitsTo(ends[i]) }); n > 0 {
		candidate = ends[n-1]
	}
	hyphenatedAt := func(end int) shapedLine {
		shaped := at(end)
		shaped.hyphenated = true
		return shaped
	}
	if candidate >= wordStart+len(word) && candidate > start {
		return at(candidate)
	}
	hyphenates := lb.shouldHyphenate(wordStart, wordStart+len(word), start)
	if hyphenates {
		if location := settings.hyphenation.LastHyphenLocation(word, candidate-wordStart+1); location > 0 {
			return hyphenatedAt(wordStart + location)
		}
	}
	if wordStart > start {
		return at(wordStart)
	}
	if lb.noResultIfOverflow(settings) {
		return shapedLine{end: start}
	}
	shaped := at(min(max(wordStart+len(word), ends[0]), wordEnd))
	if hyphenates {
		// The first location at or after the first character that does not
		// fit, which is never the line's first: FirstHyphenLocation looks
		// after an offset. A location at the item's end is no break inside it.
		location := settings.hyphenation.FirstHyphenLocation(word, max(candidate-wordStart-1, 0))
		if location > 0 && wordStart+location < wordEnd {
			shaped = hyphenatedAt(wordStart + location)
		}
	}
	shaped.overflow = true
	return shaped
}

// shouldHyphenate reports whether the word from wordStart to wordEnd may be
// hyphenated on a line whose text starts at lineStart: not the last word of a
// paragraph, unless it is the only one or the first on the line
// (ShouldHyphenate, platform/fonts/shaping/shaping_line_breaker.cc:47-60 @
// a9f50e52, :48-61 @ feb46ee8).
func (lb *LineBreaker) shouldHyphenate(wordStart, wordEnd, lineStart int) bool {
	content := lb.itemsData.TextContent
	allSpaces := func(s string) bool {
		return strings.TrimLeftFunc(s, isBreakableSpaceOrOtherSeparator) == ""
	}
	return wordStart <= lineStart || !allSpaces(content[wordEnd:]) || allSpaces(content[:wordStart])
}

// breakTextAtPreviousBreakOpportunity ends the text of result i at the last
// opportunity before its end, if it has one (LineBreaker::
// BreakTextAtPreviousBreakOpportunity, core/layout/inline/
// line_breaker.cc:1797-1829 @ a9f50e52, :1838-1870 @ feb46ee8).
//
// As in Blink, the text there is not shaped again, whether the end is safe to
// break or not.
func (lb *LineBreaker) breakTextAtPreviousBreakOpportunity(line *LineInfo, i int, position float64) bool {
	r := &line.Results[i]
	it := lb.breakIterator(lb.lineBreakSettingsFor(r.Item.Style))
	_, last := utf8.DecodeLastRuneInString(lb.itemsData.TextContent[:r.TextEnd])
	end := it.PreviousBreakOpportunity(r.TextEnd-last, r.TextStart)
	if end <= r.TextStart {
		return false
	}
	lb.known.cut(i)
	r.TextEnd = end
	if r.Item.isTab() {
		r.setText(lb.shapeTextAt(r.Item, position, r.TextStart, end))
	} else {
		r.setText(lb.shapedTextOf(r.Item, r.TextStart, end))
	}
	r.CanBreakAfter, r.breakAfterKnown = true, true
	return true
}

// handleTextForFastMinContent puts the text of r on a line that sizes its block
// to min-content, as wide as the widest word of it, or its first word if
// something is on the line already or the line is indented
// (LineBreaker::HandleTextForFastMinContent,
// core/layout/inline/line_breaker.cc:1843-2032 @ a9f50e52, :1884-2073 @
// feb46ee8). Text before the line's start, where a negative margin or
// text-indent took it, is broken as in content mode: it reports false. Tabs
// were shaped at shapedAt.
func (lb *LineBreaker) handleTextForFastMinContent(r *InlineItemResult, settings lineBreakSettings, shapedAt float64) bool {
	indent := lb.appliedTextIndent
	if indent < 0 || (indent == 0 && lb.position < 0) {
		return false
	}
	content, textEnd := lb.itemsData.TextContent, r.Item.EndOffset
	firstOnly := indent > 0 || lb.position > 0
	canBreakAfterItem := lb.canBreakAfterMinContentWord(settings, textEnd)
	forcedBreakFollows := strings.HasPrefix(content[textEnd:], "\n")
	it := lb.breakIterator(settings)
	// The words are not shaped again, whether their edges are safe to break or
	// not (FastMinTextContext::Add, :365 @ a9f50e52, :366 @ feb46ee8).
	sizeOf := func(start, end int) float64 {
		if r.Item.isTab() {
			return lb.tabsSize(r.Item, shapedAt, start, end)
		}
		return lb.cachedTextSize(r.Item, start, end)
	}
	size, wordHyphen, end, wordEnd, canBreakAfter := 0.0, hyphenResult{}, r.TextStart, r.TextStart, true
	for end < textEnd && !(firstOnly && end > r.TextStart) {
		it.SetPhraseStartOffset(end)
		next := lb.nextBreakOpportunity(it, settings, end, textEnd)
		if next == textEnd && !canBreakAfterItem {
			if end > r.TextStart && !forcedBreakFollows {
				break
			}
			canBreakAfter = false
		}
		word := settings.withoutBreakableSpaces(content[end:next])
		start := end
		wordHyphen = hyphenResult{}
		if h := settings.hyphenation; h != nil {
			if firstOnly {
				if location := h.FirstHyphenLocation(word, 0); location > 0 {
					word, next = word[:location], end+location
					wordHyphen, canBreakAfter = lb.shapeHyphen(r.Item, start, next), true
				}
			} else {
				// The parts of the word, from its start: the locations
				// are listed from the last
				// (FastMinTextContext::AddHyphenated, line_breaker.cc:
				// 379-410 @ a9f50e52, :380-411 @ feb46ee8).
				for _, location := range slices.Backward(h.HyphenLocations(word)) {
					size = max(size, sizeOf(start, end+location)+lb.shapeHyphen(r.Item, start, end+location).advance())
					start = end + location
				}
			}
		}
		wordEnd = end + len(word)
		wordSize := sizeOf(start, wordEnd)
		if canBreakAfter && endsInSoftHyphen(word) {
			wordHyphen = lb.shapeHyphen(r.Item, start, wordEnd)
		}
		size = max(size, wordSize+wordHyphen.advance())
		end = next
	}
	r.TextEnd, r.InlineSize, r.hyphen = wordEnd, size, wordHyphen
	lb.trailingWhitespace = whitespaceNone
	if wordEnd != end {
		lb.trailingWhitespace = whitespaceCollapsed
		if cssPreservesWhitespace(r.Item.Style) {
			r.TextEnd, lb.trailingWhitespace = end, whitespacePreserved
		}
	}
	r.CanBreakAfter, r.breakAfterKnown = canBreakAfter, true
	lb.position += size
	lb.state = lineBreakOverflow
	if canBreakAfter {
		lb.state = lineBreakTrailing
	}
	if end == textEnd {
		lb.moveTo(r.ItemIndex+1, end)
	} else {
		lb.currentTextOffset = end
	}
	return true
}

func countLineWork(n int) {
	if lineWork != nil {
		*lineWork += n
	}
}

// whitespaceState is what a line that is being broken ends in. Mirrors
// LineBreaker::WhitespaceState (core/layout/inline/line_breaker.h @
// feb46ee8).
type whitespaceState uint8

const (
	// whitespaceLeading: nothing but the start of the line.
	whitespaceLeading whitespaceState = iota
	// whitespaceNone: no white space.
	whitespaceNone
	// whitespaceUnknown: not known; the results tell.
	whitespaceUnknown
	// whitespaceCollapsible: a collapsible space the line still has.
	whitespaceCollapsible
	// whitespaceCollapsed: a collapsible space that was removed.
	whitespaceCollapsed
	// whitespacePreserved: preserved spaces, or U+3000, which hang.
	whitespacePreserved
)

// lineBreakState is the state of a line (LineBreakState, core/layout/inline/
// line_breaker.h:160-175 @ a9f50e52, :165-180 @ feb46ee8).
type lineBreakState int

const (
	// lineBreakDone has the line complete.
	lineBreakDone lineBreakState = iota
	// lineBreakOverflow has no opportunity on the line: it ends at the first.
	lineBreakOverflow
	// lineBreakTrailing takes only trailable items.
	lineBreakTrailing
	// lineBreakContinue looks for items to fit on the line.
	lineBreakContinue
)

// canBreakAfterLast reports whether the line can break after its last result
// (CanBreakAfterLast, core/layout/inline/line_breaker.cc:233-235 @ a9f50e52,
// :234-236 @ feb46ee8).
func (lb *LineBreaker) canBreakAfterLast(line *LineInfo) bool {
	n := len(line.Results)
	return n > 0 && lb.resultCanBreakAfter(line, n-1)
}

// handleTrailingSpaces takes the spaces text item goes on with on a line
// that is over in all but its trailing items, and sets the state: the line is
// done where the item goes on after them, and takes only trailable items
// where they end it (HandleTrailingSpaces, core/layout/inline/
// line_breaker.cc:2426-2534 @ a9f50e52, :2461-2569 @ feb46ee8). Its cases, in
// Blink's order:
//   - text that does not wrap is not trailing spaces: the line is done
//     (:2441-2444 @ a9f50e52, :2476-2479 @ feb46ee8);
//   - a collapsible space is skipped, and anything else in a style that
//     collapses but U+3000 has the line done (:2447-2462 @ a9f50e52,
//     :2482-2497 @ feb46ee8);
//   - preserved spaces and U+3000 that hang are a result of their own, which
//     has no size where the line sizes its block to min-content
//     (:2471-2514 @ a9f50e52, :2506-2549 @ feb46ee8);
//   - break-spaces spaces do not hang: nothing is taken, and the line is done
//     where the item goes on (:2471 @ a9f50e52, :2506 @ feb46ee8);
//   - spaces that end the item leave it as an empty result if it has none,
//     and the line goes on to the next trailable item (:2519-2533 @ a9f50e52,
//     :2554-2568 @ feb46ee8).
//
// louis14 differences: an item at its end changes nothing, where Blink never
// asks (HandleEmptyText takes an empty text, :1055-1059 @ a9f50e52,
// :1070-1074 @ feb46ee8). has_only_bidi_trailing_spaces (:2496 @
// a9f50e52, :2531 @ feb46ee8) is set when the line is finished
// (splitTrailingBidiPreservedSpace).
func (lb *LineBreaker) handleTrailingSpaces(item *InlineItem, line *LineInfo) {
	content := lb.itemsData.TextContent
	offset := max(item.StartOffset, lb.currentTextOffset)
	if offset == item.EndOffset {
		lb.currentItemIndex++
		return
	}
	if !lb.autoWrapAfterItem(lb.currentItemIndex) {
		lb.state = lineBreakDone
		return
	}
	first, _ := utf8.DecodeRuneInString(content[offset:])
	if !cssPreservesWhitespace(item.Style) && !text.IsOtherSpaceSeparator(first) {
		if first != ' ' {
			if offset > 0 && text.IsBreakableSpace(rune(content[offset-1])) {
				lb.trailingWhitespace = whitespaceCollapsible
			}
			lb.state = lineBreakDone
			return
		}
		// "Skipping one whitespace removes all collapsible spaces because
		// collapsible spaces are collapsed to single space in
		// InlineItemBuilder."
		offset++
		if lb.trailingWhitespace != whitespacePreserved {
			lb.trailingWhitespace = whitespaceCollapsed
		}
		if n := len(line.Results); n > 0 {
			line.Results[n-1].CanBreakAfter, line.Results[n-1].breakAfterKnown = true, true
		}
	} else if lb.lineBreakSettingsFor(item.Style).breakSpace != text.BreakAfterEverySpace {
		// "Find the end of the run of space characters in this item."
		end := item.EndOffset - len(strings.TrimLeftFunc(content[offset:item.EndOffset], isBreakableSpaceOrOtherSeparator))
		if end == offset {
			if last, _ := utf8.DecodeLastRuneInString(content[:offset]); isBreakableSpaceOrOtherSeparator(last) {
				lb.trailingWhitespace = whitespacePreserved
			}
			lb.state = lineBreakDone
			return
		}
		spaces := lb.shapeTextAt(item, lb.position, offset, end)
		if lb.mode == LineBreakerMinContent {
			spaces.size = 0
		}
		r := lb.addText(item, line, offset, end, spaces)
		r.hasOnlyPreWrapTrailingSpaces = true
		next, _ := utf8.DecodeRuneInString(content[end:])
		r.CanBreakAfter, r.breakAfterKnown = end < len(content) && !isBreakableSpaceOrOtherSeparator(next), true
		lb.trailingWhitespace = whitespacePreserved
		offset = end
	}
	lb.currentTextOffset = offset
	// "If non-space characters follow, the line is done. Otherwise keep
	// checking next items for the break point."
	if offset < item.EndOffset {
		lb.state = lineBreakDone
		return
	}
	if n := len(line.Results); n == 0 || line.Results[n-1].Item != item {
		lb.addEmptyText(item, line, offset)
	}
	lb.currentItemIndex++
	lb.state = lineBreakTrailing
}

// addEmptyText puts text item on the line without any of its text, which ends
// at offset. The line does not break before it, but after it where it could
// after the result before (LineBreaker::AddEmptyItem, core/layout/inline/
// line_breaker.cc:600-616 @ a9f50e52, :604-620 @ feb46ee8).
func (lb *LineBreaker) addEmptyText(item *InlineItem, line *LineInfo, offset int) {
	breaks := lb.canBreakAfterLast(line)
	r := lb.addText(item, line, offset, offset, shapedText{})
	if breaks {
		last := &line.Results[len(line.Results)-2]
		last.CanBreakAfter, last.breakAfterKnown = false, true
		r.CanBreakAfter, r.breakAfterKnown = true, true
	}
}

// isTrailableItemType reports whether items of a type can follow the end of a
// line (IsTrailableItemType, core/layout/inline/line_breaker.cc:226-231 @
// a9f50e52, :227-232 @ feb46ee8, and the order of BreakLine).
func isTrailableItemType(t InlineItemType) bool {
	return t == InlineItemText || isLineEdgeItem(t) || t == InlineItemCloseRubyColumn || t == InlineItemRubyLinePlaceholder || t == InlineItemBlockInInline
}

// canBreakAfterMinContentWord reports whether a min-content line can break
// after the text that ends at end. It can after a soft hyphen, whose hyphen is
// in the size of the word (HandleTextForFastMinContent, core/layout/inline/
// line_breaker.cc:1965-2010 @ a9f50e52, :2006-2051 @ feb46ee8).
func (lb *LineBreaker) canBreakAfterMinContentWord(settings lineBreakSettings, end int) bool {
	content := lb.itemsData.TextContent
	if endsInSoftHyphen(content[:end]) {
		return end == len(content) || lb.breakIterator(settings).IsBreakable(end)
	}
	return lb.startsAfterBreakOpportunity(end)
}

// addItem puts the current item, of which it has the text from textStart to
// textEnd, on the line and returns its result (LineBreaker::AddItem,
// core/layout/inline/line_breaker.cc:575-593 @ a9f50e52, :582-597 @ feb46ee8).
func (lb *LineBreaker) addItem(item *InlineItem, line *LineInfo, textStart, textEnd int) *InlineItemResult {
	line.Results = append(line.Results, InlineItemResult{
		Item:      item,
		ItemIndex: lb.currentItemIndex,
		TextStart: textStart,
		TextEnd:   textEnd,
	})
	return &line.Results[len(line.Results)-1]
}

// addText puts text item's [textStart, textEnd), whose shape is shaped, on the
// line and returns its result. Trailing spaces may be narrower than nothing
// (HandleTrailingSpaces, core/layout/inline/line_breaker.cc:2503 @ a9f50e52,
// :2538 @ feb46ee8).
func (lb *LineBreaker) addText(item *InlineItem, line *LineInfo, textStart, textEnd int, shaped shapedText) *InlineItemResult {
	r := lb.addItem(item, line, textStart, textEnd)
	r.shapeResult, r.InlineSize = shaped.result, shaped.size
	line.HasContent = true
	lb.position += r.InlineSize
	lb.currentTextOffset = textEnd
	return r
}

// availableWidthToFit is the inline size that still fits on the line: one
// LayoutUnit more than there is, for what rounding adds to a sum of sizes
// (LineBreaker::AvailableWidthToFit, core/layout/inline/line_breaker.h:308-310
// @ a9f50e52, :313-315 @ feb46ee8).
func (lb *LineBreaker) availableWidthToFit() float64 {
	return lb.availableWidth + layoutunit.Epsilon
}

// canFitOnLine reports whether what is on the line fits
// (LineBreaker::CanFitOnLine, core/layout/inline/line_breaker.h:171 @
// a9f50e52).
func (lb *LineBreaker) canFitOnLine() bool {
	return lb.position <= lb.availableWidthToFit()
}

// handleOverflowIfNeeded calls handleOverflow if the line overflows and that
// was not seen to yet, and reports whether it did
// (LineBreaker::HandleOverflowIfNeeded, core/layout/inline/
// line_breaker.cc:619-625 @ a9f50e52, :623-629 @ feb46ee8).
func (lb *LineBreaker) handleOverflowIfNeeded(line *LineInfo) bool {
	if lb.state != lineBreakContinue || lb.canFitOnLine() {
		return false
	}
	lb.handleOverflow(line)
	return true
}

// handleOverflow ends a line that overflows at the last break opportunity that
// fits. Without one it breaks the line again, between any words rather than
// phrases, and then at any character, where the style allows; and at last the
// line overflows, and ends at its first opportunity (LineBreaker::
// HandleOverflow, core/layout/inline/line_breaker.cc:4069-4295 @ a9f50e52,
// :4138-4364 @ feb46ee8).
func (lb *LineBreaker) handleOverflow(line *LineInfo) {
	hyphenEnd := lb.hyphenEnd
	lb.position -= lb.removeHyphen(line)
	available := lb.availableWidthToFit()
	widthToRewind := lb.position - available
	current := lb.currentBreakSettings()
	breakAnywhere := current.breakAnywhereIfOverflow
	breakBefore := 0

	for i := len(line.Results) - 1; i >= 0; i-- {
		countLineWork(1)
		r := &line.Results[i]
		breakAnywhere = breakAnywhere || lb.breaksAnywhereIfOverflowAt(r)
		if i < len(line.Results)-1 && !closeTagTakesBreak(line, i) && lb.resultCanBreakAfter(line, i) {
			// The last opportunity that fits, or else the first there is.
			if widthToRewind <= 0 {
				lb.position = available + widthToRewind
				lb.rewindOverflow(line, i+1)
				return
			}
			breakBefore = i + 1
		}

		widthToRewind -= r.advance()
		if widthToRewind >= 0 || r.Item.Type != InlineItemText || !r.mayBreakInside || r.TextStart == r.TextEnd {
			continue
		}
		// The text starts before the line is full: it may break inside, to
		// be at least 1px narrower than it is.
		position, itemAvailable := available+widthToRewind, -widthToRewind
		if r.InlineSize <= 1 {
			// As in Blink, the text cut off here is on no line where only
			// trailable items follow: rewindOverflow then rewinds nothing.
			if lb.breakTextAtPreviousBreakOpportunity(line, i, position) {
				lb.rewindOverflow(line, i+1)
				return
			}
			continue
		}
		before := *r
		lb.breakText(line, i, position, min(itemAvailable, r.InlineSize-1), itemAvailable)
		if r.InlineSize <= itemAvailable && r.TextEnd < before.TextEnd && lb.resultCanBreakAfter(line, i) {
			if i == len(line.Results)-1 {
				lb.position = position + r.InlineSize
				lb.moveToNextOf(r)
				lb.handleTrailingSpaces(r.Item, line)
				return
			}
			lb.state = lineBreakTrailing
			lb.rewind(line, i+1)
			return
		}
		lb.removeHyphen(line)
		*r = before
		// The break iterator keeps the type of this text where the current
		// style does not wrap (SetCurrentStyleForce, core/layout/inline/
		// line_breaker.cc:4554 @ a9f50e52, :4623 @ feb46ee8).
		if !lb.autoWrapAfterItem(lb.currentItemIndex - 1) {
			current = lb.lineBreakSettingsFor(r.Item.Style)
		}
		lb.known.cut(i)
	}

	// A text-indent that leaves no room beside a float does not apply here:
	// the line ends, and the next, below the float, has it.
	if widthToRewind > 0 && lb.endsAfterIndent(line) {
		lb.state = lineBreakDone
		return
	}
	if current.breakType == text.LineBreakPhrase && !lb.disablePhrase && lb.mode == LineBreakerContent {
		// "If the phrase line break overflowed, retry with the normal line
		// break."
		lb.setDisablePhrase(true)
		lb.retryAfterOverflow(line)
		return
	}
	if breakAnywhere && !lb.overrideBreakAnywhere && lb.mode != LineBreakerMinContent {
		lb.overrideBreakAnywhere = true
		lb.retryAfterOverflow(line)
		return
	}

	line.HasOverflow = true
	lb.disableBisectLineBreak, lb.disableScoreLineBreak = true, true
	if hyphenEnd > 0 {
		lb.position += lb.addHyphen(line, hyphenEnd-1)
	}
	if breakBefore > 0 {
		lb.rewindOverflow(line, breakBefore)
		return
	}
	lb.state = lineBreakOverflow
	if lb.canBreakAfterLast(line) {
		lb.state = lineBreakTrailing
	}
}

// breaksAnywhereIfOverflowAt is InlineItemResult::break_anywhere_if_overflow:
// whether the style current when r was put on the line lets a line break at
// any character rather than overflow (LineBreaker::AddItem, core/layout/
// inline/line_breaker.cc:575-593 @ a9f50e52, :582-597 @ feb46ee8).
func (lb *LineBreaker) breaksAnywhereIfOverflowAt(r *InlineItemResult) bool {
	i := r.ItemIndex
	if r.isInlineBoxTag() {
		i--
	}
	return lb.autoWrapAfterItem(i) && lb.lineBreakSettingsFor(lb.wrapAfterItem(i).style).breakAnywhereIfOverflow
}

// retryAfterOverflow returns to the start of the line, to break it again with
// other settings (LineBreaker::RetryAfterOverflow, core/layout/inline/
// line_breaker.cc:4297-4320 @ a9f50e52, :4366-4389 @ feb46ee8).
func (lb *LineBreaker) retryAfterOverflow(line *LineInfo) {
	lb.state = lineBreakContinue
	lb.disableBisectLineBreak, lb.disableScoreLineBreak = true, true
	lb.rewind(line, 0)
}

// rewindOverflow ends the line before result newEnd, or after the results from
// there on that are trailable: spaces that wrap, and the tags around them
// (LineBreaker::RewindOverflow, core/layout/inline/line_breaker.cc:4324-4420 @
// a9f50e52, :4393-4489 @ feb46ee8).
func (lb *LineBreaker) rewindOverflow(line *LineInfo, newEnd int) {
	openTags := 0
	for i := newEnd; i < len(line.Results); i++ {
		countLineWork(1)
		r := &line.Results[i]
		switch {
		case r.Item.Type == InlineItemText:
			if r.isEmptyText() || !r.noShapeResult && lb.isTrailableText(r, text.IsBreakableSpace) {
				continue
			}
			first, _ := utf8.DecodeRuneInString(lb.itemsData.TextContent[r.TextStart:r.TextEnd])
			if text.IsBreakableSpace(first) && lb.wrapsWithoutBreakingSpaces(r) {
				lb.state = lineBreakTrailing
				lb.rewind(line, i)
				return
			}
		case r.Item.Type == InlineItemControl:
			if lb.wrapsWithoutBreakingSpaces(r) {
				continue
			}
		case r.Item.Type == InlineItemOpenTag:
			if openTags == 0 {
				newEnd = i
			}
			openTags++
			continue
		case r.Item.Type == InlineItemCloseTag:
			if openTags > 0 {
				openTags--
			}
			continue
		case isTrailableItemType(r.Item.Type):
			continue
		}
		// The line ends before this result, or the open tags before it.
		if openTags > 0 {
			i = newEnd
		}
		lb.state = lineBreakDone
		lb.rewind(line, i)
		return
	}
	lb.state = lineBreakDone
	if openTags > 0 {
		lb.rewind(line, newEnd)
		return
	}
	// "All items are trailable. Done without rewinding."
	lb.trailingWhitespace = whitespaceUnknown
	lb.position = lb.positionAfter(line)
}

// positionAfter is where the results on the line end (LineInfo::ComputeWidth,
// core/layout/inline/line_info.cc:418-425 @ a9f50e52 and @ feb46ee8).
func (lb *LineBreaker) positionAfter(line *LineInfo) float64 {
	countLineWork(len(line.Results))
	position := 0.0
	for i := range line.Results {
		position += line.Results[i].advance()
	}
	return position
}

// rewind takes the results from newEnd on off the line, and the floats among
// them out of the exclusion space, for what they hold to be the next to put on
// a line (LineBreaker::Rewind, core/layout/inline/line_breaker.cc:4422-4487 @
// a9f50e52, :4491-4556 @ feb46ee8). Blink also goes past the empty text that
// comes next, which adds nothing to a line here (handleText).
func (lb *LineBreaker) rewind(line *LineInfo, newEnd int) {
	lb.done = false
	line.IsLastLine = false
	lb.rewindFloats(line, newEnd)
	line.Results = line.Results[:newEnd]
	if newEnd > 0 {
		lb.moveToNextOf(&line.Results[newEnd-1])
		lb.trailingWhitespace = whitespaceUnknown
	} else {
		lb.moveTo(lb.lineStartItem, lb.lineStartOffset)
		lb.trailingWhitespace = whitespaceLeading
		lb.maybeHaveEndOverhang = false
	}
	line.HasContent = false
	line.RubyColumns = line.RubyColumns[:0]
	for i := range line.Results {
		r := &line.Results[i]
		line.HasContent = line.HasContent || r.Item.hasTextFragment() || r.Item.Type == InlineItemAtomicInline || r.RubyColumn != nil
		if r.RubyColumn != nil {
			line.RubyColumns = append(line.RubyColumns, r.RubyColumn)
		}
	}
	lb.known.cut(newEnd)
	if lb.hyphenEnd > newEnd {
		lb.hyphenEnd = 0
	}
	if lb.hyphenEnd == 0 {
		lb.restoreLastHyphen(line)
	}
	lb.position = lb.positionAfter(line)
	line.Width = lb.position
}

// indentOverflows reports whether the text-indent alone does not fit beside
// the floats that start the line, which has nothing but spaces and box edges
// otherwise. Such a line ends as it is, without overflowing
// (HandleOverflow, core/layout/inline/line_breaker.cc:4216-4236 @ a9f50e52,
// :4285-4305 @ feb46ee8).
func (lb *LineBreaker) indentOverflows(line *LineInfo) bool {
	if lb.availableWidthToFit() >= 0 {
		return false
	}
	hasFloat := false
	for i := range line.Results {
		countLineWork(1)
		switch r := &line.Results[i]; r.Item.Type {
		case InlineItemFloat:
			hasFloat = hasFloat || r.PositionedFloat
		case InlineItemOpenTag, InlineItemCloseTag, InlineItemOutOfFlow:
		default:
			// U+3000 goes on the line only after a space that wraps.
			if !lb.isEmptyResult(r) && !(r.Item.hasTextFragment() && lb.isTrailableText(r, isBreakableSpaceOrOtherSeparator)) {
				return false
			}
		}
	}
	return hasFloat
}

// endsAfterIndent reports whether the line is over because of indentOverflows.
// The next one is not indented, unless this one is left empty: the next is
// then still the first formatted line and moves on to where there is more
// room, which layout does with this one. A scoreLineBreaker counts the empty
// line (isScoring).
func (lb *LineBreaker) endsAfterIndent(line *LineInfo) bool {
	return lb.indentOverflows(line) && (lb.isScoring || slices.ContainsFunc(line.Results[:lb.rewindableOpenTagsStart(line)], func(r InlineItemResult) bool {
		return !lb.isEmptyResult(&r)
	}))
}

// isTrailableText reports whether text result r wraps, starts with a breakable
// space and is all isSpace, so that it can hang or collapse at the end of a
// line.
func (lb *LineBreaker) isTrailableText(r *InlineItemResult, isSpace func(rune) bool) bool {
	content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
	first, _ := utf8.DecodeRuneInString(content)
	return text.IsBreakableSpace(first) && lb.wrapsWithoutBreakingSpaces(r) && strings.TrimLeftFunc(content, isSpace) == ""
}

// wrapsWithoutBreakingSpaces reports whether the style current when r was put
// on the line wraps, and lets spaces at the end of a line hang or collapse:
// ShouldWrapLine() && !ShouldBreakSpaces() of RewindOverflow.
func (lb *LineBreaker) wrapsWithoutBreakingSpaces(r *InlineItemResult) bool {
	return lb.autoWrapAfterItem(r.ItemIndex) &&
		lb.lineBreakSettingsFor(lb.wrapAfterItem(r.ItemIndex).style).breakSpace != text.BreakAfterEverySpace
}

// resultCanBreakAfter reports whether the line may break after result i, and
// sets CanBreakAfter of the results up to it, in order. Blink sets
// can_break_after (core/layout/inline/inline_item_result.h:165 @ feb46ee8 and
// @ a9f50e52) in the handler that appends each result. Here the results are
// still changed in place after they are appended (their ends), so the flag of a result is set when it is first asked for,
// and while the line is being broken lb.known forgets it when that result or
// one before it changes (cut). finishLine asks for the last result of a line
// that is laid out, so each of its results has its flag.
func (lb *LineBreaker) resultCanBreakAfter(line *LineInfo, i int) bool {
	countLineWork(1)
	if i < 0 {
		return false
	}
	for ; lb.known.breaksEnd <= i; lb.known.breaksEnd++ {
		countLineWork(1)
		line.Results[lb.known.breaksEnd].CanBreakAfter = lb.canBreakAfterOf(line, lb.known.breaksEnd)
	}
	return line.Results[i].CanBreakAfter
}

// canBreakAfterOf is the CanBreakAfter of result i of the line, once those of
// the results before it are set (resultCanBreakAfter). It answers as the
// handler that appends the result in Blink sets can_break_after
// (core/layout/inline/line_breaker.cc, lines @ a9f50e52 / @ feb46ee8):
//   - text: the break iterator's answer at its end, where the line wraps
//     (ComputeCanBreakAfter, :270-275 / :271-276), and the opportunity of
//     the line's trailing spaces at their end (HandleTrailingSpaces);
//   - an atomic inline: CanBreakAfterAtomicInline (:3158 / :3197);
//   - a float: where the line wraps and nothing before the float makes a
//     line box (HandleFloat, :3745-3749 / :3802-3806);
//   - a tab: as text, whose handler it goes to;
//   - the opportunity of a <wbr> or a generated one: always
//     (HandleControlItem, :2984 / :3018);
//   - a ruby column with ruby-text: where its base text allows it
//     (CanBreakAfterRubyColumn, :3640-3665 / :3697-3722, set at :3609-3610 /
//     :3666-3667);
//   - an out-of-flow box: the opportunity of the result before it
//     (HandleOutOfFlowPositioned, :3910-3921 / :3979-3990);
//   - a close tag: the opportunity of the result before it, or its own
//     before a space or where it turns wrapping on (HandleCloseTag,
//     :4036-4043, :4051-4056 and :4061-4062 / :4105-4112, :4120-4125 and
//     :4130-4131);
//   - an open tag: never, its opportunity belongs to the result before it
//     (HandleOpenTag, :3947-3998 / :4016-4067).
//
// louis14 stand-in: a close tag leaves the flag of the result before it set,
// where HandleCloseTag clears it (last->can_break_after = false, :4043 /
// :4112); closeTagTakesBreak answers that.
func (lb *LineBreaker) canBreakAfterOf(line *LineInfo, i int) bool {
	r := &line.Results[i]
	if r.breakAfterKnown && r.CanBreakAfter {
		return true
	}
	isText := r.Item.hasTextFragment()
	if r.ItemIndex <= lb.beforeLastControl && (!isText || r.TextEnd == len(lb.itemsData.TextContent)) {
		// The end of the text is an opportunity, but comes only after the last
		// of the bidi controls there: the control has it
		// (HandleBidiControlItem, core/layout/inline/line_breaker.cc:3000-3041
		// @ a9f50e52, :3034-3081 @ feb46ee8), here with the item before it.
		if r.ItemIndex == lb.beforeLastControl {
			return lb.autoWrapAfterItem(r.ItemIndex)
		}
		if isText && lb.elementControlFollows(r.ItemIndex) {
			return false
		}
	}
	if lb.bidiControlFollows(r.ItemIndex) && (!isText || r.TextEnd == r.Item.EndOffset) && lb.canBreakAtBidiControl(line, r, true) {
		return true
	}
	if r.breakAfterKnown {
		return false
	}
	if isText {
		return r.TextEnd > r.TextStart && lb.autoWrapAfterItem(r.ItemIndex) && lb.startsAfterBreakOpportunity(r.TextEnd) &&
			(r.TextEnd < r.Item.EndOffset || !r.Item.bidiControlNext || lb.canBreakAtBidiControl(line, r, false))
	}
	switch r.Item.Type {
	case InlineItemCloseTag, InlineItemOutOfFlow:
		if i == 0 {
			return lb.afterLeadingFloats
		}
		if r.Item.Type == InlineItemOutOfFlow && lb.followsCollapsedText(line, i) {
			// The text before the box is a result without an opportunity, so
			// the box asks the iterator itself, which starts with the line and
			// has no break there (break_iterator_.SetStartOffset, :550 @
			// a9f50e52, :557 @ feb46ee8). A space that starts the paragraph is
			// not in Blink's text (AppendCollapseWhitespace, core/layout/inline/
			// inline_items_builder.cc:885-889 @ a9f50e52, :889-893 @ feb46ee8).
			lineText := lb.itemsData.TextContent[line.textStart():r.TextEnd]
			if isCSSWhitespaceOnly(lineText) {
				return false
			}
			item := lb.itemsData.Items[r.ItemIndex-1]
			return lb.autoWrapAfterItem(r.ItemIndex-1) && lb.breakIterator(lb.lineBreakSettingsFor(item.Style)).IsBreakable(r.TextEnd)
		}
		// Both carry the opportunity of the result before them, which is set
		// by now. A ruby column keeps its own (closeTagTakesBreak), and a
		// close tag can have one itself.
		return line.Results[i-1].RubyColumn == nil && line.Results[i-1].CanBreakAfter ||
			r.Item.Type == InlineItemCloseTag && (lb.closeTagBreaksBeforeSpace(r.ItemIndex) || lb.closeTagTurnsWrappingOn(line, i))
	case InlineItemFloat:
		// "Allow to break after leading floats" (HandleFloat,
		// inline/line_breaker.cc:3802-3806 @ feb46ee8).
		return lb.autoWrapAfterItem(r.ItemIndex) && lb.startsWithEmptyResults(line, i)
	case InlineItemControl:
		return r.Item.isBreakOpportunity()
	case InlineItemAtomicInline:
		// CanBreakAfterAtomicInline: never where the line does not wrap
		// (inline/line_breaker.cc:1168-1173).
		return lb.startsAfterBreakOpportunity(r.TextEnd)
	case InlineItemOpenRubyColumn:
		if r.RubyColumn == nil || !lb.autoWrapAfterItem(r.ItemIndex) {
			return false
		}
		column := ParseRubyInInlineItems(lb.itemsData.Items, r.ItemIndex)
		if _, empty := lb.rubyBaseTextEnd(column); empty {
			// An empty base has no character to break after, only the end of
			// the text.
			after := lb.itemsData.TextContent[lb.itemsData.Items[column.ColumnEnd].EndOffset:]
			return strings.TrimLeftFunc(after, isBidiControlChar) == ""
		}
		end := lb.itemsData.Items[column.ColumnEnd].EndOffset
		if lb.mode == LineBreakerMinContent {
			// The text after the column starts past the control that ends
			// it; startsAfterBreakOpportunity moves back before it.
			end = lb.afterRubyColumnControls(end)
		}
		return lb.startsAfterBreakOpportunity(end)
	}
	return false
}

// closeTagTakesBreak reports whether the opportunity after result i of the line
// moves to the close tag that comes next (HandleCloseTag, core/layout/inline/
// line_breaker.cc:4039-4045 @ a9f50e52, :4108-4114 @ feb46ee8). That after a
// ruby column does not: the column's end is a result of its own, which has
// none, between the two (BreakLine, :1092-1097 @ a9f50e52, :1107-1112 @
// feb46ee8).
func closeTagTakesBreak(line *LineInfo, i int) bool {
	return i+1 < len(line.Results) && line.Results[i+1].Item.Type == InlineItemCloseTag && line.Results[i].RubyColumn == nil
}

// closeTagTurnsWrappingOn reports whether close tag result i ends the text that
// does not wrap, and the line may break where it is, which it may not after a
// space (HandleCloseTag, core/layout/inline/line_breaker.cc:4061-4062 @
// a9f50e52, :4130-4131 @ feb46ee8) or where its own text starts
// (break_iterator_.SetStartOffset, :550 @ a9f50e52, :557 @ feb46ee8).
//
// After a ruby column with ruby-text the character before the tag is the one
// that closes the column, not the base's.
func (lb *LineBreaker) closeTagTurnsWrappingOn(line *LineInfo, i int) bool {
	r := &line.Results[i]
	if lb.autoWrapAfterItem(r.ItemIndex-1) || !lb.autoWrapAfterItem(r.ItemIndex) {
		return false
	}
	offset := r.Item.EndOffset
	content := lb.itemsData.TextContent
	if offset <= line.textStart() || isLineBreakerSpace(content[offset-1]) {
		return false
	}
	if column, ok := lb.rubyColumnClosingAt(offset); ok && column.HasAnnotation() {
		before := lastBreakContext(content[line.textStart():offset]) + string(popDirectionalIsolate)
		return newBreakIterator(before+firstBreakContext(content[offset:]), lb.lineBreakSettingsFor(lb.wrapAfterItem(r.ItemIndex).style)).IsBreakable(len(before))
	}
	return lb.startsAfterBreakOpportunity(offset)
}

// bidiControlFollows reports whether a bidi control that is an item of its own
// in Blink comes right after item i: not the ones a ruby column starts and ends
// with. Only the passes for the content sizes find it in the text
// (prepareInlineSizing).
func (lb *LineBreaker) bidiControlFollows(i int) bool {
	item := lb.itemsData.Items[i]
	if item.bidiControlAfter {
		return item.bidiControlNext
	}
	start, end := item.EndOffset, lb.itemsData.startOfItem(i+1)
	return start < end && !lb.isRubyColumnControl(end)
}

// elementControlFollows reports whether a bidi control other than those a ruby
// column starts and ends with comes anywhere after item i. Text asks past those
// of ruby columns (CanBreakAfter and IgnorableBidiControlLength, core/layout/
// inline/line_breaker.cc:1223-1228 and :1303-1320 @ a9f50e52, :1238-1263 and
// :1339-1356 @ feb46ee8).
func (lb *LineBreaker) elementControlFollows(i int) bool {
	for ; i < len(lb.itemsData.Items); i++ {
		if lb.bidiControlFollows(i) {
			return true
		}
	}
	return false
}

// canBreakAtBidiControl reports whether the line may break after the bidi
// control that is the next character after result r, or else before it.
// Blink's text has the control (class CM: it joins the character before it, and
// after a space stands for an alphabetic, UAX #14 LB9 and LB10), as an item of
// its own with its own opportunity (HandleBidiControlItem, core/layout/inline/
// line_breaker.cc:3034-3081 @ feb46ee8; :3000-3041 @ a9f50e52 asks only at the
// end of an element). Here it is stripped (StripBidiControls), and put back for
// the question.
func (lb *LineBreaker) canBreakAtBidiControl(line *LineInfo, r *InlineItemResult, after bool) bool {
	i := r.ItemIndex
	wrap := lb.wrapAfterItem(i)
	if after && !wrap.autoWrap {
		return false
	}
	const control = string(popDirectionalIsolate)
	content, items := lb.itemsData.TextContent, lb.itemsData.Items
	end := items[i].EndOffset
	if next := lb.itemsData.startOfItem(i + 1); after && next > end {
		return lb.breakIterator(lb.lineBreakSettingsFor(wrap.style)).IsBreakable(next)
	}
	// The iterator starts with the line.
	before := lastBreakContext(content[line.textStart():end])
	breakAt := len(before)
	before += control
	if after {
		breakAt = len(before)
		// The next control: an item of its own, or the one a ruby column's
		// start or end wrote.
		for _, next := range items[i+1:] {
			if next.StartOffset < next.EndOffset {
				break
			}
			if next.bidiControlNext || next.Type == InlineItemOpenRubyColumn || next.Type == InlineItemCloseRubyColumn {
				before += control
				break
			}
		}
	}
	return newBreakIterator(before+firstBreakContext(content[end:]), lb.lineBreakSettingsFor(wrap.style)).IsBreakable(breakAt)
}

// handleBlockInInline gives a block-in-inline item a line of its own: with
// items already on the line, it ends the line before the item (a forced
// break); otherwise the line holds only the item and ends after it. The
// block itself is laid out by the containing BlockLayoutAlgorithm, which
// places it as an in-flow child, so the result carries no inline size in
// content mode; in min/max-content mode the caller measures the block.
// Mirrors LineBreaker::HandleBlockInInline (inline/line_breaker.cc:
// 3219-3301 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (lb *LineBreaker) handleBlockInInline(item *InlineItem, line *LineInfo) {
	if len(line.Results) > 0 {
		lb.handleForcedLineBreak(nil, line)
		return
	}
	lb.addItem(item, line, item.StartOffset, item.EndOffset)
	line.IsBlockInInline = true
	line.HasForcedBreak = true
	lb.state = lineBreakDone
	lb.moveTo(lb.currentItemIndex+1, item.EndOffset)
	if lb.currentItemIndex >= len(lb.itemsData.Items) {
		lb.done = true
		line.IsLastLine = true
	}
}

// handleControl handles a tab, a break opportunity and a forced line break
// (LineBreaker::HandleControlItem, core/layout/inline/line_breaker.cc:
// 2944-2998 @ a9f50e52, :2980-3032 @ feb46ee8).
func (lb *LineBreaker) handleControl(item *InlineItem, line *LineInfo) {
	switch {
	case item.isTab():
		lb.handleText(item, line)
	case item.isBreakOpportunity():
		// "<wbr> tag creates break opportunities regardless of auto_wrap."
		lb.addItem(item, line, item.StartOffset, item.EndOffset)
		lb.moveTo(lb.currentItemIndex+1, item.EndOffset)
	default:
		lb.handleForcedLineBreak(item, line)
	}
}

// handleForcedLineBreak ends the line after item, or at its end where item is
// nil: before a block-in-inline (LineBreaker::HandleForcedLineBreak,
// core/layout/inline/line_breaker.cc:2856-2940 @ a9f50e52, :2892-2976 @
// feb46ee8).
func (lb *LineBreaker) handleForcedLineBreak(item *InlineItem, line *LineInfo) {
	// "Check overflow, because the last item may have overflowed."
	if lb.handleOverflowIfNeeded(line) {
		return
	}
	if item != nil {
		// A <br> that needs clearance past a float continuing in the next
		// fragmentainer cannot be placed in this one. End the line before it
		// when anything precedes it, so that content is placed here; the BR
		// then gets a line of its own, which the inline layout breaks before
		// until the floats end. Mirrors Blink's LineBreaker::
		// HandleForcedLineBreak (inline/line_breaker.cc:2866-2903 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if len(line.Results) > 0 && brNeedsClearancePastFragmentainer(lb.space, item) {
			lb.state = lineBreakDone
			return
		}
		// The control item is a line item of its own (computeLineMetricsEx adds
		// it to the box it sits in, without metrics: the box's strut gives a
		// blank line its height, CSS 2.1 §10.8), and the trailing-space and
		// out-of-flow-only checks read it.
		lb.addItem(item, line, item.StartOffset, item.EndOffset)
		lb.moveTo(lb.currentItemIndex+1, item.EndOffset)

		// Include following close tags: an inline box that ends right after the
		// break ends on this line, with its inline-end margin, border and
		// padding, and is not open on the next. Mirrors
		// LineBreaker::HandleForcedLineBreak (inline/line_breaker.cc:2912-2930 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which also skips empty text
		// items there: collapsible spaces are empty after a line feed.
		for items := lb.itemsData.Items; lb.currentItemIndex < len(items); lb.currentItemIndex++ {
			next := items[lb.currentItemIndex]
			if next.Type == InlineItemCloseTag {
				lb.handleCloseTag(next, line)
			} else if next.Type != InlineItemText || cssPreservesWhitespace(next.Style) || !isCSSWhitespaceOnly(lb.itemsData.TextContent[next.StartOffset:next.EndOffset]) {
				break
			}
		}
	}
	lb.position -= lb.removeHyphen(line)
	line.HasForcedBreak = true
	lb.state = lineBreakDone
}

// brNeedsClearancePastFragmentainer reports whether item is a <br> whose
// clear needs clearance past the current fragmentainer, given the line's
// space (its exclusion space is the one at the line): the BR condition of
// Blink's LineBreaker::HandleForcedLineBreak and InlineLayoutAlgorithm::
// AddAnyClearanceAfterLine (inline/line_breaker.cc:2895-2898,
// inline/inline_layout_algorithm.cc:1058-1059 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The clear resolves against the
// block's direction, as AddAnyClearanceAfterLine does; HandleForcedLineBreak
// uses the line breaker's current_style_, which louis14 does not track
// (LOU-678).
func brNeedsClearancePastFragmentainer(space ConstraintSpace, item *InlineItem) bool {
	return space.HasBlockFragmentation && isBRItem(item) &&
		space.ExclusionSpace.NeedsClearancePastFragmentainer(item.Style.Clear(space.Direction()), space.WritingDirection)
}

// isBRItem reports whether item is the forced break of a <br> element
// (Blink's LayoutObject::IsBR on the item's layout object).
func isBRItem(item *InlineItem) bool {
	return item != nil && item.Type == InlineItemControl && item.Node != nil && item.Node.TagName == "br" && item.Style != nil
}

// openTagStartEdge returns the margins of an open tag's inline box and the size
// of its inline-start margin, border and padding. Mirrors
// ComputeOpenTagResult (inline/line_breaker.cc:3927-3945 @ a9f50e52, :3996-4014
// @ feb46ee8).
func (lb *LineBreaker) openTagStartEdge(item *InlineItem) (margins LogicalEdges, startEdge float64) {
	if item.Style == nil {
		return margins, 0
	}
	wdm := inlineBoxWritingDirection(item.Style, lb.space.WritingDirection.WM)
	base := lb.percentageMarginBase()
	margins = ResolveMargins(item.Style, wdm, base)
	border := ComputeBorders(item.LayoutNode, item.Style, wdm)
	padding := ComputePadding(item.LayoutNode, item.Style, wdm, base)
	return margins, margins.InlineStart + border.InlineStart + padding.InlineStart
}

// handleOpenTag processes the start of an inline element.
func (lb *LineBreaker) handleOpenTag(item *InlineItem, line *LineInfo) {
	if item.Style == nil {
		return
	}

	margins, startEdge := lb.openTagStartEdge(item)
	// "Negative margins on open tags may bring the position back. Update
	// |state_| if that happens" (HandleOpenTag, core/layout/inline/
	// line_breaker.cc:3955-3964 @ a9f50e52, :4024-4033 @ feb46ee8).
	if available := lb.availableWidthToFit(); startEdge < 0 && lb.state == lineBreakTrailing && lb.position > available && lb.position+startEdge <= available {
		lb.state = lineBreakContinue
	}
	lb.position += startEdge
	if lb.isScoring && (hasCloneBoxDecorationBreak(item.Style) || lb.breaksSpacesAfterItem(lb.currentItemIndex)) {
		lb.disableScoreLineBreak = true
	}
	line.Results = append(line.Results, InlineItemResult{
		Item:       item,
		ItemIndex:  lb.currentItemIndex,
		InlineSize: startEdge,
		Margins:    margins,
	})
}

// closeTagEndEdge returns the margins of a close tag's inline box and the
// size of its inline-end border, padding and margin. Mirrors
// ComputeInlineEndSize (inline/line_breaker.cc:245-253 @ a9f50e52, :246-254
// @ feb46ee8).
func (lb *LineBreaker) closeTagEndEdge(item *InlineItem) (margins LogicalEdges, endEdge float64) {
	if item.Style == nil {
		return margins, 0
	}
	wdm := inlineBoxWritingDirection(item.Style, lb.space.WritingDirection.WM)
	base := lb.percentageMarginBase()
	margins = ResolveMargins(item.Style, wdm, base)
	border := ComputeBorders(item.LayoutNode, item.Style, wdm)
	padding := ComputePadding(item.LayoutNode, item.Style, wdm, base)
	return margins, border.InlineEnd + padding.InlineEnd + margins.InlineEnd
}

// handleCloseTag processes the end of an inline element.
func (lb *LineBreaker) handleCloseTag(item *InlineItem, line *LineInfo) {
	if item.Style == nil {
		return
	}

	margins, endEdge := lb.closeTagEndEdge(item)
	lb.position += endEdge

	line.Results = append(line.Results, InlineItemResult{
		Item:       item,
		ItemIndex:  lb.currentItemIndex,
		InlineSize: endEdge,
		Margins:    margins,
	})
}

// handleAtomicInline puts an atomic inline (inline-block, replaced) on the
// line, laid out or, in a sizing mode, measured (LineBreaker::
// HandleAtomicInline, core/layout/inline/line_breaker.cc:3042-3164 @ a9f50e52,
// :3081-3203 @ feb46ee8). Whether it fits is seen at the next item.
func (lb *LineBreaker) handleAtomicInline(item *InlineItem, line *LineInfo) {
	remaining := lb.availableWidthToFit() - lb.position
	overflowed := false
	if lb.state == lineBreakContinue && remaining < 0 && (lb.parent == nil || lb.autoWrapAfterItem(lb.currentItemIndex)) {
		itemIndex := lb.currentItemIndex
		lb.handleOverflow(line)
		if !line.HasOverflow || itemIndex != lb.currentItemIndex {
			return
		}
		overflowed = true
	}

	// "Compute margins before computing overflow, because even when the current
	// position is beyond the end, negative margins can bring this item back to
	// on the current line."
	margins := LogicalEdges{}
	if item.Style != nil {
		margins = ResolveMargins(item.Style, lb.space.WritingDirection, lb.percentageMarginBase())
	}
	if overflowed {
		if margins.InlineStart+margins.InlineEnd >= remaining {
			return
		}
		lb.state = lineBreakContinue
		line.HasOverflow = false
	}
	lb.position -= lb.removeHyphen(line)

	var inlineSize float64
	var result *LayoutResult
	childWDM := NewWritingDirectionMode(item.Style)
	if lb.isIntrinsicSizing() {
		// In sizing mode, the atomic contributes its min/max-content
		// contribution: Blink's ComputeMinAndMaxContentContribution
		// (LineBreaker, inline/line_breaker.cc:3182-3194 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which lays an
		// orthogonal child out for its block size.
		if lb.space.WritingDirection.IsOrthogonalTo(childWDM) {
			inlineSize = lb.orthogonalAtomicInlineContribution(item, childWDM)
		} else {
			csBuilder := NewConstraintSpaceBuilder(lb.space.WritingDirection, childWDM, true).
				SetOrthogonalFallbackInlineSize(
					orthogonalFallbackSize(childWDM, lb.ctx)).
				SetOrthogonalFallbackBlockSize(lb.orthogonalFallbackBlockSize()).
				SetAvailableSize(geomLogicalToOld(lb.space.AvailableSize)).
				SetPercentageResolutionInlineSize(lb.space.PercentageResolutionInlineSize)
			// Propagate percentage resolution block-size from parent so that
			// percentage-height replaced elements (e.g., img { height: 100% })
			// can resolve against their containing block's definite height.
			if pct := lb.atomicPercentageResolutionSize(item); pct.BlockSize.Float64() > 0 {
				csBuilder.SetPercentageResolutionSize(geomLogicalToOld(pct))
			}
			childMM := ComputeMinMaxSizes(lb.ctx, item.LayoutNode, csBuilder.Build())
			// ComputeMinMaxSizes returns content-box; convert to border-box
			// for the atomic inline's contribution to the line.
			childBP := NodeFragmentGeometry(item.LayoutNode, item.Style, childWDM).InlineBorderPadding()
			inlineSize = childMM.MaxContent + childBP
			if lb.mode == LineBreakerMinContent {
				inlineSize = childMM.MinContent + childBP
			}
		}
	} else {
		// Normal layout: lay out the atomic inline with shrink-to-fit.
		// Propagate the percentage resolution block-size from the parent's space
		// so that percentage-height children can resolve.
		availBlock := lb.atomicAvailableBlock(lb.space.WritingDirection.IsOrthogonalTo(childWDM))
		csb := NewConstraintSpaceBuilder(lb.space.WritingDirection, childWDM, true).
			SetOrthogonalFallbackInlineSize(
				orthogonalFallbackSize(childWDM, lb.ctx)).
			SetOrthogonalFallbackBlockSize(
				lb.space.OrthogonalFallbackBlockSize).
			// The container's content inline size, which a ruby sub-line
			// breaker shares (Blink's BlockNode::LayoutAtomicInline lays out
			// in the container's space).
			SetAvailableSize(LogicalSize{
				InlineSize: lb.root().containerInlineSize,
				BlockSize:  availBlock,
			}).
			SetPercentageResolutionInlineSize(lb.space.PercentageResolutionInlineSize).
			// The parent line's whole percentage resolution size, whatever
			// its block-size: BlockNode::LayoutAtomicInline
			// (block_node.cc:1477-1481 @ a9f50e522efa).
			SetPercentageResolutionSize(geomLogicalToOld(lb.atomicPercentageResolutionSize(item))).
			// An atomic inline computes an inline-block's baseline
			// (inline/line_breaker.cc:3110-3115 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 has no
			// baseline-source property, so baseline-source is always auto.
			SetBaselineAlgorithmType(BaselineAlgorithmTypeInlineBlock)

		atomicLayouts := &lb.root().atomicLayouts
		result = (*atomicLayouts)[item]
		if result == nil {
			result = layoutElement(lb.ctx, item.LayoutNode, csb.Build())
			if *atomicLayouts == nil {
				*atomicLayouts = make(map[*InlineItem]*LayoutResult)
			}
			(*atomicLayouts)[item] = result
		}
		childLogical := NewLogicalFragment(lb.space.WritingDirection, result.Fragment)
		inlineSize = childLogical.InlineSize()
	}

	line.Results = append(line.Results, InlineItemResult{
		Item:         item,
		ItemIndex:    lb.currentItemIndex,
		TextStart:    item.StartOffset,
		TextEnd:      item.EndOffset,
		InlineSize:   inlineSize,
		LayoutResult: result,
		Margins:      margins,
	})
	line.HasContent = true
	lb.trailingWhitespace = whitespaceNone
	lb.position += line.Results[len(line.Results)-1].advance()
	lb.moveTo(lb.currentItemIndex+1, item.EndOffset)
}

// handleFloat records a float item and, when the breaker lays out lines,
// positions it: unless it is pushed after the line (it does not fit beside
// the content before it, clearance moves it down, or an earlier float on
// the line was pushed), it goes into the exclusion space now and the rest
// of the line breaks against the narrower opportunity. A leading float, one
// with only empty items before it, is never pushed: the line starts beside
// it. Mirrors LineBreaker::HandleFloat, where leading_floats_ has the floats
// positioned already, with ShouldPushFloatAfterLine and UpdateLineOpportunity
// (inline/line_breaker.cc:3673-3857 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3730-3921 @ feb46ee8).
func (lb *LineBreaker) handleFloat(item *InlineItem, line *LineInfo) {
	line.Results = append(line.Results, InlineItemResult{
		Item:      item,
		ItemIndex: lb.currentItemIndex,
	})
	if lb.floatContext == nil {
		return
	}
	r := &line.Results[len(line.Results)-1]
	// Once one float is pushed, so are all that follow it.
	last := len(line.Results) - 2
	for last >= 0 && line.Results[last].Item.Type != InlineItemFloat {
		countLineWork(1)
		last--
	}
	push := last >= 0 && line.Results[last].HasUnpositionedFloats
	if !push && !lb.startsWithEmptyResults(line, len(line.Results)) {
		// Trailing spaces collapse when the line breaks at the float, so the
		// float fits if it fits without them (ShouldPushFloatAfterLine's
		// retry, inline/line_breaker.cc:3687-3696 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		push = lb.floatContext.shouldPush(item, lb.position+lb.floatAncestorInlineEndSize(lb.currentItemIndex+1)-lb.trailingCollapsibleSpaceWidth(line))
	}
	if push {
		r.HasUnpositionedFloats = true
		return
	}
	before, ok := lb.floatContext.position(item)
	if !ok {
		return
	}
	r.PositionedFloat = true
	r.ExclusionSpaceBeforePositionFloat = before
	r.availableWidthBeforePositionFloat = lb.availableWidth
	lb.updateAvailableWidth(lb.floatContext.available())
}

// leadingFloats returns the number of results up to the last float that
// starts the line, with nothing but empty items before it, and the exclusion
// space beside those floats; current is the space at the end of the line.
// Mirrors InlineLayoutAlgorithm::PositionLeadingFloats (inline/
// inline_layout_algorithm.cc:1732-1780 @ a9f50e52, :1745-1801 @ feb46ee8,
// which also stops at a ruby column).
func (lb *LineBreaker) leadingFloats(line *LineInfo, current *ExclusionSpace) (int, *ExclusionSpace) {
	leading := 0
	i := 0
	for ; i < len(line.Results) && lb.isEmptyResult(&line.Results[i]); i++ {
		if line.Results[i].PositionedFloat {
			leading = i + 1
		}
	}
	for _, r := range line.Results[i:] {
		if r.PositionedFloat {
			return leading, r.ExclusionSpaceBeforePositionFloat
		}
	}
	return leading, current
}

// startsWithEmptyResults reports whether the first n results of the line are all
// empty (isEmptyResult).
func (lb *LineBreaker) startsWithEmptyResults(line *LineInfo, n int) bool {
	for lb.known.emptyEnd < n && lb.isEmptyResult(&line.Results[lb.known.emptyEnd]) {
		lb.known.emptyEnd++
	}
	return lb.known.emptyEnd >= n
}

// isEmptyResult reports whether a result's item makes no line box. Mirrors
// InlineItem::IsEmptyItem (inline/inline_item.h:134, inline/inline_item.cc:
// 116-151 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and of a break
// opportunity whether it was generated (HandleControlItem, inline/
// line_breaker.cc:2979-2983 @ a9f50e52, :3013-3017 @ feb46ee8).
func (lb *LineBreaker) isEmptyResult(r *InlineItemResult) bool {
	countLineWork(1)
	switch r.Item.Type {
	case InlineItemFloat, InlineItemOutOfFlow:
		return true
	case InlineItemText:
		return isCSSWhitespaceOnly(lb.itemsData.TextContent[r.TextStart:r.TextEnd]) && !cssPreservesWhitespace(r.Item.Style)
	case InlineItemControl:
		return r.Item.isGeneratedForLineBreak
	case InlineItemOpenTag, InlineItemCloseTag:
		return r.Item.Style == nil || isInlineBoxEdgeEmpty(r.Item.Style, lb.space.WritingDirection.WM, lb.percentageMarginBase(), r.Item.Type == InlineItemOpenTag)
	}
	return false
}

// isEmptyItem is isEmptyResult for the part of an item before textEnd.
func (lb *LineBreaker) isEmptyItem(item *InlineItem, textEnd int) bool {
	return lb.isEmptyResult(&InlineItemResult{Item: item, TextStart: item.StartOffset, TextEnd: textEnd})
}

// isPastNonEmptyItem reports whether an item before the place the line breaker
// is at makes a line box: a line before it is not empty
// (LineInfo::IsEmptyLine, core/layout/inline/line_info.h:84 @ a9f50e52 and
// feb46ee8).
func (lb *LineBreaker) isPastNonEmptyItem() bool {
	for i, item := range lb.itemsData.Items[:min(lb.currentItemIndex+1, len(lb.itemsData.Items))] {
		end := item.EndOffset
		if i == lb.currentItemIndex {
			if !item.hasTextFragment() || lb.currentTextOffset <= item.StartOffset {
				break
			}
			end = lb.currentTextOffset
		}
		if !lb.isEmptyItem(item, end) {
			return true
		}
	}
	return false
}

// floatAncestorInlineEndSize is the size of the end edges of the inline
// boxes that close after a float with nothing between, which it needs room
// for. itemIndex is the item after the float. Mirrors
// ComputeFloatAncestorInlineEndSize (inline/line_breaker.cc:288-310 @
// a9f50e52, :289-311 @ feb46ee8).
func (lb *LineBreaker) floatAncestorInlineEndSize(itemIndex int) float64 {
	size := 0.0
	for _, item := range lb.itemsData.Items[itemIndex:] {
		switch item.Type {
		case InlineItemCloseTag:
			_, endEdge := lb.closeTagEndEdge(item)
			size += endEdge
		case InlineItemFloat, InlineItemOutOfFlow:
		default:
			return size
		}
	}
	return size
}

// trailingCollapsibleSpaceWidth is the width the line would lose if it
// broke here and the collapsible space that ends its last text collapsed.
// Mirrors LineBreaker::TrailingCollapsibleSpaceWidth with
// ComputeTrailingCollapsibleSpaceHelper (inline/line_breaker.cc:2616-2725
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the search skips results
// that hold no text and stops at the last one that does. A ruby column is
// searched through its base line, and loses what its inline size would
// (:2632-2645): nothing where an annotation is as wide as the base.
func (lb *LineBreaker) trailingCollapsibleSpaceWidth(line *LineInfo) float64 {
	width, _ := lb.trailingCollapsibleSpaceWidthIn(line)
	return width
}

// trailingCollapsibleSpaceWidthIn is trailingCollapsibleSpaceWidth for line
// or a ruby base line in it; found is false if no result of the line
// decided it.
func (lb *LineBreaker) trailingCollapsibleSpaceWidthIn(line *LineInfo) (width float64, found bool) {
	for i := len(line.Results) - 1; i >= 0; i-- {
		r := &line.Results[i]
		if c := r.RubyColumn; c != nil {
			baseDiff, found := lb.trailingCollapsibleSpaceWidthIn(c.BaseLine)
			if !found {
				continue
			}
			newWidth := c.BaseLine.Width - baseDiff
			for _, a := range c.AnnotationLines {
				newWidth = max(newWidth, a.Width)
			}
			return r.InlineSize - c.resultInlineSize(newWidth), true
		}
		if !r.Item.hasTextFragment() || r.TextEnd <= r.TextStart {
			if r.Item.Type == InlineItemAtomicInline {
				return 0, true
			}
			continue
		}
		content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
		last, size := utf8.DecodeLastRuneInString(content)
		if !text.IsCollapsibleSpace(last) || cssPreservesWhitespace(r.Item.Style) {
			return 0, true
		}
		return r.InlineSize - lb.truncateLineEnd(r, r.TextEnd-size).size, true
	}
	return 0, false
}

// rewindFloats undoes the floats the line breaker positioned among
// results[end:], before they are removed from the line: the exclusion space
// returns to before the first of them and the line's available width with
// it. Mirrors LineBreaker::RewindFloats (inline/line_breaker.cc:3860-3890 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (lb *LineBreaker) rewindFloats(line *LineInfo, end int) {
	if lb.floatContext == nil {
		return
	}
	for _, r := range line.Results[end:] {
		if r.PositionedFloat {
			lb.floatContext.rewind(r.ExclusionSpaceBeforePositionFloat, r.Item)
			lb.updateAvailableWidth(lb.floatContext.available())
			return
		}
	}
}

// isNonVisibleInlineItem reports whether an item is a non-visible inline
// boundary (structural tag, float, out-of-flow box, forced break or break
// opportunity) that is passed over in the search for the text that ends a line.
func isNonVisibleInlineItem(item *InlineItem) bool {
	switch item.Type {
	case InlineItemOpenTag, InlineItemCloseTag, InlineItemFloat, InlineItemOutOfFlow:
		return true
	case InlineItemControl:
		return !item.isTab()
	}
	return false
}

// removeTrailingCollapsibleSpace removes the collapsible space that ends the
// line, if the line ends in one, and leaves in trailingWhitespace what the
// line ends in. Mirrors RemoveTrailingCollapsibleSpace and
// ComputeTrailingCollapsibleSpace (core/layout/inline/line_breaker.cc:
// 2564-2613, :2651-2666 @ a9f50e52, :2600-2649, :2687-2702 @ feb46ee8).
func (lb *LineBreaker) removeTrailingCollapsibleSpace(line *LineInfo) {
	if lb.trailingWhitespace != whitespaceUnknown && lb.trailingWhitespace != whitespaceCollapsible {
		return
	}
	lb.trailingWhitespace = whitespaceNone
	lb.removeTrailingCollapsibleSpaceIn(line)
}

// removeTrailingCollapsibleSpaceIn is removeTrailingCollapsibleSpace for
// line, which may be the base line of a ruby column. It reports whether it
// found the result that ends the line's text (false: every result was passed
// over, so a line that holds this one goes on looking before it).
//
// Floats, out-of-flow boxes, open and close tags, break opportunities, forced
// breaks and empty text are passed over. A tab is preserved white space.
//
// A ruby column takes its inline size again from the trimmed base and its
// annotations. Mirrors ComputeTrailingCollapsibleSpaceHelper and
// RemoveTrailingCollapsibleSpace's ancestor_ruby_columns loop
// (core/layout/inline/line_breaker.cc:2669-2747, :2591-2604 @ a9f50e52,
// :2705-2783, :2627-2640 @ feb46ee8).
func (lb *LineBreaker) removeTrailingCollapsibleSpaceIn(line *LineInfo) bool {
	for i := len(line.Results) - 1; i >= 0; i-- {
		r := &line.Results[i]
		if r.RubyColumn != nil {
			base := r.RubyColumn.BaseLine
			found := lb.removeTrailingCollapsibleSpaceIn(base)
			newWidth := maxLineWidth(base, r.RubyColumn.AnnotationLines)
			newSize := r.RubyColumn.resultInlineSize(newWidth)
			line.Width -= r.InlineSize - newSize
			r.InlineSize = newSize
			r.RubyColumn.InlineSize = newWidth
			if found {
				return true
			}
			continue
		}
		if r.Item.hasTextFragment() {
			if r.TextEnd == r.TextStart {
				continue
			}
			content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
			last, _ := utf8.DecodeLastRuneInString(content)
			if text.IsOtherSpaceSeparator(last) || text.IsBreakableSpace(last) && cssPreservesWhitespace(r.Item.Style) {
				lb.trailingWhitespace = whitespacePreserved
				return true
			}
			if !text.IsBreakableSpace(last) || r.noShapeResult {
				return true
			}
			trimmed := strings.TrimRightFunc(content, text.IsCollapsibleSpace)
			lb.trimResultText(line, i, r.TextStart+len(trimmed))
			lb.trailingWhitespace = whitespaceCollapsed
			return true
		}
		if !isNonVisibleInlineItem(r.Item) {
			return true
		}
	}
	return false
}

// trimResultText ends text result i of line at end.
func (lb *LineBreaker) trimResultText(line *LineInfo, i, end int) {
	r := &line.Results[i]
	text := lb.truncateLineEnd(r, end)
	size := text.size + r.hyphen.advance()
	line.Width -= r.InlineSize - size
	r.TextEnd, r.shapeResult, r.InlineSize = end, text.result, size
	// The text ends elsewhere, and its flag is of the text that is left. A
	// close tag or an out-of-flow box after it keeps the opportunity it carried
	// when the line was broken: Blink moves can_break_after to it there
	// (HandleCloseTag, core/layout/inline/line_breaker.cc:4036-4043 @ a9f50e52,
	// :4105-4112 @ feb46ee8), and sets no can_break_after where it removes the
	// trailing space (RemoveTrailingCollapsibleSpace, :2564-2613 @ a9f50e52,
	// :2600-2649 @ feb46ee8). A ruby base line's results are its own
	// breaker's, whose items they index: lb sets no flag of theirs. A line that is
	// scored keeps the flag as Blink does, which ends its candidate there.
	if !line.IsRubyBase && !lb.isScoring && i < lb.known.breaksEnd {
		r.CanBreakAfter = lb.canBreakAfterOf(line, i)
	}
}

// finishLine applies trailing whitespace trimming and sets final line properties.
func (lb *LineBreaker) finishLine(line *LineInfo) {
	// Every result of a line that is laid out has its CanBreakAfter from here
	// on, of the line as it was broken: removing the spaces at its end
	// changes that of their text only (trimResultText). A line that only
	// sizes its block, or a ruby column, is not read after this: its breaker
	// asked for the flags it needed as it went (canBreakAfterLast).
	if lb.mode == LineBreakerContent {
		lb.resultCanBreakAfter(line, len(line.Results)-1)
	}

	// Wrap before trailing open tags, except after a forced break, and before
	// looking at the trailing spaces (RemoveTrailingCollapsibleSpace,
	// inline/line_breaker.cc:2564-2569 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2600-2605 @ feb46ee8). A ruby
	// sub-breaker lays out one line of its column only, so a rewound item would
	// be dropped: it does not rewind.
	if !line.HasForcedBreak && lb.parent == nil {
		lb.rewindTrailingOpenTags(line)
	}

	// A ruby base line keeps its trailing space: the line that holds the
	// column removes it, and only where the column ends that line
	// (disable_trailing_whitespace_collapsing_, inline/line_breaker.cc:920-927
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	hangs := false
	if !lb.disableTrailingWhitespaceCollapsing {
		lb.removeTrailingCollapsibleSpace(line)
		hangs = lb.trailingWhitespace == whitespacePreserved
		if hangs || lb.trailingWhitespace == whitespaceCollapsed {
			lb.splitTrailingBidiPreservedSpace(line)
		}
	}

	// Mark as last line if we've consumed all items.
	if lb.currentItemIndex >= len(lb.itemsData.Items) {
		line.IsLastLine = true
	}

	// LineInfo::UpdateTextAlign's hang width (inline/line_info.cc:273-285
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Layout only: the
	// intrinsic size passes build no line boxes.
	if lb.mode == LineBreakerContent && hangs {
		line.HangWidth, line.endOffsetForJustify = lb.computeTrailingSpaceWidth(line)
	}

	// Sizes stop at 0: a line narrower than that takes nothing from the floats
	// beside it (FloatsMaxSize::ComputeMaxSizeForLine, inline/inline_node.cc:
	// 2124, :2155 @ a9f50e52, :2104, :2133 @ feb46ee8).
	if lb.mode != LineBreakerContent && lb.parent == nil {
		line.Width = max(line.Width, 0)
	}
}

// splitTrailingBidiPreservedSpace marks the results that are only spaces at the
// end of the line, and splits the spaces off the text before them where its
// level is not the paragraph's: UAX#9 L1 resets them to it
// (LineBreaker::SplitTrailingBidiPreservedSpace, core/layout/inline/
// line_breaker.cc:2758-2853 @ a9f50e52, :2794-2889 @ feb46ee8).
func (lb *LineBreaker) splitTrailingBidiPreservedSpace(line *LineInfo) {
	if lb.mode != LineBreakerContent {
		return
	}
	for i := len(line.Results) - 1; i >= 0; i-- {
		r := &line.Results[i]
		if isNonVisibleInlineItem(r.Item) || r.isEmptyText() {
			continue
		}
		if !r.Item.hasTextFragment() {
			return
		}
		word := strings.TrimRightFunc(lb.itemsData.TextContent[r.TextStart:r.TextEnd], isBidiTrailingSpace)
		if word == "" {
			r.hasOnlyBidiTrailingSpaces = true
			continue
		}
		end := r.TextStart + len(word)
		if end == r.TextEnd || r.Item.BidiLevel == r.Item.ParagraphLevel {
			return
		}
		spaces := *r
		// Neither part is shaped again.
		r.TextEnd = end
		text := lb.textOf(r.Item, r.TextStart, end, subView(r.shapeResult, r.TextStart, end))
		r.shapeResult, r.InlineSize = text.result, min(text.size, r.InlineSize)
		spaces.TextStart = end
		spaces.shapeResult = subView(spaces.shapeResult, end, spaces.TextEnd)
		spaces.InlineSize -= r.InlineSize
		spaces.hasOnlyBidiTrailingSpaces = true
		// The spaces end where the text did, and keep its opportunity: a
		// text answers for its own end here. Blink's spaces have no
		// can_break_after (core/layout/inline/line_breaker.cc:2837-2842 @
		// a9f50e52, :2873-2878 @ feb46ee8).
		if i < lb.known.breaksEnd {
			r.CanBreakAfter = lb.canBreakAfterOf(line, i)
			lb.known.breaksEnd++
		}
		line.Results = slices.Insert(line.Results, i+1, spaces)
		return
	}
}

// isHangingSpace reports whether r hangs at the end of a line: a space or
// the other space separator, U+3000 (line_info.cc's IsHangingSpace, :17-19
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isHangingSpace(r rune) bool {
	return r == ' ' || text.IsOtherSpaceSeparator(r)
}

// computeTrailingSpaceWidth returns the inline size of the white space that
// hangs at the end of line. Mirrors LineInfo::ComputeTrailingSpaceWidth
// (inline/line_info.cc:291-416 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b
// and feb46ee808abee961e9321277b70b55697d3f8ad), walking the results
// backwards:
//
//   - results opaque to white-space collapsing (tags, floats, out-of-flow
//     boxes, break opportunities, and ruby columns, whose open item InlineItemsBuilder::
//     EnterInline appends with AppendOpaque,
//     inline/inline_items_builder.cc:1597 @ a9f50e52, :1593 @ feb46ee8) are
//     passed over; a control item or a text result that is all spaces hangs
//     whole and the walk goes on; a text result that ends in spaces hangs by
//     them and ends the walk; anything else ends it.
//   - collapsible white space always hangs (louis14's finishLine has
//     already taken the collapsible spaces off the line; what is left is the
//     other space separators).
//   - preserved white space on a wrapping line (pre-wrap) hangs; at the
//     end of the last line or before a forced break it hangs conditionally,
//     by the part of it that overflows the line only.
//   - preserved white space that does not wrap (pre) and break-spaces do
//     not hang.
//
// It reads the line and changes nothing in it. endOffset is where the text
// before that white space ends (end_offset_out).
func (lb *LineBreaker) computeTrailingSpaceWidth(line *LineInfo) (trailingSpacesWidth float64, endOffset int) {
	if len(line.Results) == 0 {
		return 0, 0
	}
	for i := len(line.Results) - 1; i >= 0; i-- {
		r := &line.Results[i]
		trailingItemWidth, willContinue := 0.0, false
		endOffset := r.TextEnd
		switch r.Item.Type {
		case InlineItemOpenTag, InlineItemCloseTag, InlineItemFloat, InlineItemOutOfFlow, InlineItemOpenRubyColumn:
			continue
		case InlineItemControl:
			if r.Item.isBreakOpportunity() {
				continue
			}
			trailingItemWidth, willContinue = r.InlineSize, true
		case InlineItemText:
			if r.TextEnd <= r.TextStart {
				continue
			}
			content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
			switch trimmed := strings.TrimRightFunc(content, isHangingSpace); {
			case len(trimmed) == len(content):
			case trimmed == "":
				trailingItemWidth, willContinue = r.InlineSize, true
				endOffset = r.TextStart
			default:
				endOffset = r.TextStart + len(trimmed)
				trailingItemWidth = min(max(r.InlineSize-lb.truncateLineEnd(r, endOffset).size, 0), r.InlineSize)
			}
		}
		if trailingItemWidth != 0 {
			switch r.Item.Style.GetWhiteSpace() {
			case css.WhiteSpacePreWrap:
				if trailingSpacesWidth == 0 && (line.HasForcedBreak || line.IsLastLine) {
					actualHangWidth := max(min(trailingItemWidth, line.Width-lb.availableWidth), 0)
					if actualHangWidth != trailingItemWidth {
						willContinue = false
					}
					trailingSpacesWidth += actualHangWidth
				} else {
					trailingSpacesWidth += trailingItemWidth
				}
			case css.WhiteSpacePre, css.WhiteSpaceBreakSpaces:
				if willContinue {
					endOffset = r.TextEnd
				}
				willContinue = false
			default:
				trailingSpacesWidth += trailingItemWidth
			}
		}
		if !willContinue {
			return trailingSpacesWidth, endOffset
		}
	}
	// Only trailing spaces.
	return trailingSpacesWidth, line.textStart()
}

// shapedText is the shape result of a text on a line, nil for tabs, and its
// inline size, spacing included.
type shapedText struct {
	result *text.ShapeResultView
	size   float64
}

// setText gives r the shape result and the inline size of its text, which is
// not less than 0 (SnappedWidth().ClampNegativeToZero(), core/layout/inline/
// line_breaker.cc:1481-1497 @ a9f50e52, :1517-1533 @ feb46ee8).
func (r *InlineItemResult) setText(text shapedText) {
	r.shapeResult, r.InlineSize = text.result, max(text.size, 0)
}

// subView is the part of view from offset start to end.
func subView(view *text.ShapeResultView, start, end int) *text.ShapeResultView {
	return text.NewShapeResultView(text.ShapeResultViewSegment{Result: view, StartIndex: start, EndIndex: end})
}

// reshapedLineStart is the text of item from offset start to end, shaped on
// its own because the line starts where the item's shape result is not safe to
// break.
type reshapedLineStart struct {
	item       *InlineItem
	start, end int
	result     *text.ShapeResult
}

// firstSafeOffset is the first offset from start on that result, of an item, is
// safe to break at, or start itself if it is not the start of a wrapped line
// (ShapingLineBreaker::FirstSafeOffset, platform/fonts/shaping/
// shaping_line_breaker.cc:90-108 @ a9f50e52, :93-111 @ feb46ee8). A line after
// a forced break starts with an item that is shaped without what is before it,
// so it needs no exception.
func (lb *LineBreaker) firstSafeOffset(result *text.ShapeResult, start int) int {
	if start == 0 || start != lb.lineStartOffset {
		return start
	}
	return result.CachedNextSafeToBreakOffset(start)
}

// lineStartResult is the text of item, as the line has it, from start to the
// first safe offset, or to limit if that is before it. The result is nil if
// there is no text to shape again.
func (lb *LineBreaker) lineStartResult(item *InlineItem, start, limit int) (firstSafe int, result *text.ShapeResult) {
	firstSafe = min(lb.firstSafeOffset(item.TextShapeResult, start), limit)
	if firstSafe == start {
		return start, nil
	}
	s := &lb.reshapedLineStart
	if s.item != item || s.start != start || s.end != firstSafe {
		*s = reshapedLineStart{item: item, start: start, end: firstSafe, result: lb.itemsData.shaper.shape(item, 0, start, firstSafe)}
	}
	return firstSafe, s.result
}

// shapeLineAt is the shape result of the text of item from offset start to
// end: the item's result, but for an edge of the line that it is not safe to
// break at, which is shaped on its own (ShapingLineBreaker::ShapeLineAt,
// platform/fonts/shaping/shaping_line_breaker.cc:670-702 @ a9f50e52, :696-728
// @ feb46ee8). S5 replaces this.
//
// Blink leaves an end after a space as it is where the text is aligned to the
// start (SetDontReshapeEndIfAtSpace, core/layout/inline/line_breaker.cc:
// 1655-1659 @ a9f50e52, :1691-1695 @ feb46ee8); here every end is exact.
func (lb *LineBreaker) shapeLineAt(item *InlineItem, start, end int) *text.ShapeResultView {
	item = item.onLine(lb.useFirstLineStyle)
	result := item.TextShapeResult
	result.EnsurePositionData()
	firstSafe, lineStart := lb.lineStartResult(item, start, end)
	if lineStart != nil && firstSafe == end {
		return lineStart.View()
	}
	lastSafe := max(result.CachedPreviousSafeToBreakOffset(end), firstSafe)
	segments := make([]text.ShapeResultViewSegment, 0, 3)
	if lineStart != nil {
		segments = append(segments, text.ShapeResultViewSegment{Result: lineStart, StartIndex: start, EndIndex: firstSafe})
	}
	if firstSafe < lastSafe || lastSafe == end {
		segments = append(segments, text.ShapeResultViewSegment{Result: result, StartIndex: firstSafe, EndIndex: lastSafe})
	}
	if lastSafe < end {
		lineEnd := lb.itemsData.shaper.shape(item, 0, lastSafe, end)
		segments = append(segments, text.ShapeResultViewSegment{Result: lineEnd, StartIndex: lastSafe, EndIndex: end})
	}
	return text.NewShapeResultView(segments...)
}

// truncateLineEnd is the text of r up to the offset end, inside it, where it
// is shaped again if it is not safe to break there
// (LineBreaker::TruncateLineEndResult, core/layout/inline/line_breaker.cc:
// 2371-2405 @ a9f50e52, :2406-2440 @ feb46ee8).
func (lb *LineBreaker) truncateLineEnd(r *InlineItemResult, end int) shapedText {
	if r.shapeResult == nil {
		return shapedText{}
	}
	item := r.Item.onLine(lb.useFirstLineStyle)
	item.TextShapeResult.EnsurePositionData()
	lastSafe := item.TextShapeResult.CachedPreviousSafeToBreakOffset(end)
	var result *text.ShapeResultView
	if lastSafe <= r.TextStart || end <= lastSafe {
		result = subView(r.shapeResult, r.TextStart, end)
	} else {
		result = text.NewShapeResultView(
			text.ShapeResultViewSegment{Result: r.shapeResult, StartIndex: r.TextStart, EndIndex: lastSafe},
			text.ShapeResultViewSegment{Result: lb.itemsData.shaper.shape(item, 0, lastSafe, end), StartIndex: lastSafe, EndIndex: end})
	}
	return lb.textOf(r.Item, r.TextStart, end, result)
}

// textOf is the text of item, no tab, from offset start to end, whose shape
// result is result. Its size is the snapped width (LineBreaker::BreakText,
// core/layout/inline/line_breaker.cc:1703 @ a9f50e52, :1744 @ feb46ee8) and the
// spacing, which Blink has in the result (ShapeResult::ApplySpacing,
// platform/fonts/shaping/shape_result.cc:1047 @ a9f50e52, :1171 @ feb46ee8).
func (lb *LineBreaker) textOf(item *InlineItem, start, end int, result *text.ShapeResultView) shapedText {
	return shapedText{result, result.SnappedWidth().Float64() + lb.spacingOf(item, start, end)}
}

// shapedTextOf is the text of item, no tab, from offset start to end as the
// item's shape result has it, whether the edges are safe to break or not.
func (lb *LineBreaker) shapedTextOf(item *InlineItem, start, end int) shapedText {
	return lb.textOf(item, start, end, text.NewShapeResultView(text.ShapeResultViewSegment{
		Result: item.onLine(lb.useFirstLineStyle).TextShapeResult, StartIndex: start, EndIndex: end}))
}

// cachedTextSize is the size of the text of item, no tab, from offset start to
// end, by the positions of the characters in the item's shape result
// (ShapeResult::CachedWidth, platform/fonts/shaping/shape_result.cc:2364 @
// a9f50e52, :2649 @ feb46ee8).
func (lb *LineBreaker) cachedTextSize(item *InlineItem, start, end int) float64 {
	return lb.positionedResultOf(item).CachedWidth(start, end).Float64() + lb.spacingOf(item, start, end)
}

// positionedResultOf is the shape result of item, no tab, as the line has it,
// with the position data its Cached functions read.
func (lb *LineBreaker) positionedResultOf(item *InlineItem) *text.ShapeResult {
	result := item.onLine(lb.useFirstLineStyle).TextShapeResult
	result.EnsurePositionData()
	return result
}

// spacingOf is the spacing the line gives the text of item from offset start
// to end.
func (lb *LineBreaker) spacingOf(item *InlineItem, start, end int) float64 {
	return textSpacing(lb.styleOf(item), lb.itemsData.TextContent[start:end]) + lb.lastLetterSpacing(item, start, end)
}

// textSpacing is the letter-spacing and word-spacing of content, a text in
// style: every character but the last is spaced, and soft hyphens are not. S4
// replaces this.
func textSpacing(style *css.Style, content string) float64 {
	if style == nil {
		return 0
	}
	spacing := 0.0
	if letterSpacing := style.GetLetterSpacing(); letterSpacing != 0 {
		spacing += letterSpacing * float64(max(runeLen(content)-strings.Count(content, string(text.SoftHyphen))-1, 0))
	}
	if wordSpacing := style.GetWordSpacing(); wordSpacing != 0 {
		spacing += wordSpacing * float64(strings.Count(content, " "))
	}
	return spacing
}

// textFits reports whether the text of item from offset start to end, at
// position on the line, is no wider than available.
func (lb *LineBreaker) textFits(item *InlineItem, position float64, start, end int, available float64) bool {
	if !item.isTab() {
		// Between offsets that are safe to break at, the shape of the line
		// is only rounded otherwise, up to 1/64 px at each edge.
		const rounding = 1.0 / 32
		result := lb.positionedResultOf(item)
		if lb.firstSafeOffset(result, start) == start && result.CachedPreviousSafeToBreakOffset(end) == end {
			if room := available - lb.cachedTextSize(item, start, end); math.Abs(room) > rounding {
				return room > 0
			}
		}
	}
	return lb.shapeTextAt(item, position, start, end).size <= available
}

// positionFits reports whether the offset end of item, no less than start, is
// within available of start in the item's shape result, where the line's text
// starts at start. The text may still not fit, for it is shaped again if end is
// not safe to break at (the candidate_break of ShapingLineBreaker::ShapeLine,
// platform/fonts/shaping/shaping_line_breaker.cc:303-332 @ a9f50e52, :307-336 @
// feb46ee8, which is ShapeResult::CachedOffsetForPosition: not here, where the
// result is without spacing). S5 replaces this.
func (lb *LineBreaker) positionFits(item *InlineItem, start, end int, available float64) bool {
	if item.isTab() {
		return false
	}
	result := lb.positionedResultOf(item)
	if firstSafe, lineStart := lb.lineStartResult(item.onLine(lb.useFirstLineStyle), start, item.EndOffset); lineStart != nil {
		available += result.CachedWidth(start, firstSafe).Float64() - lineStart.SnappedWidth().Float64()
	}
	return lb.cachedTextSize(item, start, end) <= available
}

// shapeTextAt is the text of item from offset start to end, where the text the
// line takes of item starts at position, which only tabs depend on.
func (lb *LineBreaker) shapeTextAt(item *InlineItem, position float64, start, end int) shapedText {
	if item.isTab() {
		return shapedText{size: lb.tabsSize(item, position, start, end)}
	}
	return lb.textOf(item, start, end, lb.shapeLineAt(item, start, end))
}

// tabsSize is the inline size of the tabs of item from offset start to end,
// where the text the line takes of item starts at position. One tab goes from
// there to its tab stop, which is measured from the edge of the block:
// position_ + ComputeFloatOffset() (LineBreaker::HandleControlItem,
// core/layout/inline/line_breaker.cc:2966-2971 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2999-3006 @
// feb46ee808abee961e9321277b70b55697d3f8ad). It is the leftmost of the whole
// item, which Blink shapes also for a line that starts inside it, and the
// others are as wide as the stops are apart (ShapeResult::
// CreateForTabulationCharacters, platform/fonts/shaping/shape_result.cc:
// 1897-1943, :2093-2139 @ same SHAs).
func (lb *LineBreaker) tabsSize(item *InlineItem, position float64, start, end int) float64 {
	blockStyle := lb.itemsData.ContainerStyle
	stops := tabStopsOf(lb.styleOf(item), blockStyle, lb.itemsData.shaper.fontOf(blockStyle))
	direction := lb.baseDirection
	if len(lb.itemsData.ParagraphLevels) > 0 {
		direction = DirectionFromLevel(item.BidiLevel)
	}
	if direction == DirectionLTR && start > item.StartOffset || direction == DirectionRTL && end < item.EndOffset {
		return float64(end-start) * stops.interval
	}
	position += lb.appliedTextIndent
	if lb.floatContext != nil {
		position += lb.floatContext.floatOffset()
	}
	return stops.tabsWidth(position, end-start)
}

// lastLetterSpacing returns the letter-spacing that textSpacing
// leaves out of the text of item from offset start to end where a tab, a break
// opportunity or a soft hyphen follows its last letter, and 0 elsewhere. Blink
// spaces every cluster, whatever follows it, but no zero-width character and no
// letter of a cursive script (ShapeResult::ApplySpacingOrExpansion,
// platform/fonts/shaping/shape_result.cc:992-1045 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1116-1169 @
// feb46ee808abee961e9321277b70b55697d3f8ad; ShapeResultSpacing::
// ComputeSpacing, shape_result_spacing.cc:103-139, :104-140 @ same SHAs).
// textSpacing spaces every character but the last, so nothing is left
// out of a text with a character that gets no spacing. It still leaves the last
// one's out where an element ends the item.
func (lb *LineBreaker) lastLetterSpacing(item *InlineItem, start, end int) float64 {
	content := lb.itemsData.TextContent
	if !hasLastLetterSpacing(content, item, end) {
		return 0
	}
	return leftOutLetterSpacing(lb.styleOf(item), content[start:end])
}

// hasLastLetterSpacing reports whether the size of a text of item that ends at end
// has the letter-spacing after its last letter: whether the text ends in a soft
// hyphen, or at the item's end with a tab or a break opportunity after it,
// also behind the bidi control of a box, which only the text of
// prepareInlineSizing has.
func hasLastLetterSpacing(textContent string, item *InlineItem, end int) bool {
	if end != item.EndOffset || endsInSoftHyphen(textContent[:end]) {
		return endsInSoftHyphen(textContent[:end])
	}
	next, _ := utf8.DecodeRuneInString(strings.TrimLeftFunc(textContent[end:], isBidiControlChar))
	return next == '\t' || next == zeroWidthSpace
}

// leftOutLetterSpacing returns the letter-spacing after the last character of
// content, a text in style, that textSpacing leaves out of its size:
// the letter-spacing, or 0 where a character of content gets none.
func leftOutLetterSpacing(style *css.Style, content string) float64 {
	if style == nil || style.GetLetterSpacing() == 0 {
		return 0
	}
	visible := shownText(content)
	unspaced := func(c rune) bool { return text.TreatAsZeroWidthSpace(c) || text.IsCursiveScriptCharacter(c) }
	if visible == "" || strings.ContainsFunc(visible, unspaced) || len(text.GraphemeClusterEnds(visible)) < runeLen(visible) {
		return 0
	}
	return style.GetLetterSpacing()
}

// rewindTrailingOpenTags removes the open tags at the end of line, moving
// them, and so their inline boxes' start edges, to the next line: open tags
// are trailable while breaking because they are ambiguous, but a line
// never ends with them. If every result is an open tag nothing moves.
// Mirrors LineBreaker::RewindTrailingOpenTags (inline/line_breaker.cc:
// 2536-2560 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2571-2596 @
// feb46ee8).
func (lb *LineBreaker) rewindTrailingOpenTags(line *LineInfo) {
	end := lb.rewindableOpenTagsStart(line)
	if end == 0 || end == len(line.Results) {
		return
	}
	// The next line starts at the tags, not at the collapsed space before them.
	tag := &line.Results[end]
	next, offset := tag.ItemIndex, tag.Item.StartOffset
	lb.rewind(line, end)
	lb.moveTo(next, offset)
}

// rewindableOpenTagsStart returns the number of results before the open tags
// that move to the next line: those that end the line, from the last one that
// starts a bidi context or follows text that collapsed away. The control or the
// empty text is a result of Blink's line and ends the search
// (RewindTrailingOpenTags, core/layout/inline/line_breaker.cc:2536-2560 @
// a9f50e52, :2571-2596 @ feb46ee8); it stays on the line, and so do the tags
// before it.
func (lb *LineBreaker) rewindableOpenTagsStart(line *LineInfo) int {
	start := trailingOpenTagsStart(line)
	for end := len(line.Results); end > start; end-- {
		next := lb.itemAfterResults(line, end)
		if lb.followsCollapsedText(line, end) || lb.bidiControlFollows(next-1) {
			return end
		}
	}
	return start
}

// itemAfterResults returns the index of the item of result i of the line, or
// of the item the line is at where i is their number.
func (lb *LineBreaker) itemAfterResults(line *LineInfo, i int) int {
	if i < len(line.Results) {
		return line.Results[i].ItemIndex
	}
	return lb.currentItemIndex
}

// followsCollapsedText reports whether the item before result i of the line,
// or before the place the line is at when i is their number, is text that
// collapsed away. Blink's line has an empty result for it (HandleEmptyText and
// HandleTrailingSpaces, core/layout/inline/line_breaker.cc:2034-2042 and
// :2525-2530 @ a9f50e52, :2075-2084 and :2560-2565 @ feb46ee8); here it has
// none, but for the text that starts a line that isScoring.
func (lb *LineBreaker) followsCollapsedText(line *LineInfo, i int) bool {
	next := lb.itemAfterResults(line, i)
	if i == 0 || next == 0 {
		return false
	}
	before := lb.itemsData.Items[next-1]
	return before.collapsedTextAfter || line.Results[i-1].ItemIndex < next-1 && before.Type == InlineItemText && lb.itemsData.isInBlinkItems(next-1)
}

// trailingOpenTagsStart returns the number of results before the open tags
// that end the line.
func trailingOpenTagsStart(line *LineInfo) int {
	end := len(line.Results)
	for end > 0 && line.Results[end-1].Item.Type == InlineItemOpenTag {
		end--
	}
	return end
}

// runeLen returns the number of Unicode code points in a string.
func runeLen(s string) int {
	return utf8.RuneCountInString(s)
}

// fontPropsFromStyle extracts font rendering properties from a CSS style.
// Returns the *used* font-size (post-`font-size-adjust`) so the text shaper
// rasterizes glyphs at the visually-adjusted size per CSS Fonts 5 §1.7.
// Box geometry (em margins, line-height) stays on the specified size — only
// the glyph rendering scales.
func fontPropsFromStyle(style *css.Style) (fontSize float64, bold, italic, mono, ahem bool) {
	if style == nil {
		return 16, false, false, false, false
	}
	fontSize = style.GetUsedFontSize()
	// GetUsedFontSize already returns 16.0 when font-size is not set.
	// Only clamp NEGATIVE values (invalid) — do NOT clamp 0, which means the
	// author explicitly set font-size:0 (e.g. to collapse whitespace between
	// inline-block items) or font-size-adjust:0 (CSS Fonts 5 §1.7).
	// Clamping 0→16 would make space characters visible even when the author
	// intended zero-width spaces.
	if fontSize < 0 {
		fontSize = 16
	}
	bold = style.GetFontWeight() == css.FontWeightBold
	italic = style.GetFontStyle() == css.FontStyleItalic
	mono = style.IsMonospaceFamily()
	ahem = style.IsAhemFamily()
	return
}

// resolveFontPath returns the font file path for a given CSS style,
// using the font config to resolve the CSS font-family to a system font.
func resolveFontPath(style *css.Style, fonts text.FontConfig) string {
	return resolveFont(style, fonts).PrimaryFontPath()
}

// resolveFont returns the Font text of the given style is shaped and
// measured with: its font-family list resolved against the font config, so
// that each character is measured in the first font that has a glyph for
// it (text.Font). Text without a style has the config's regular font.
func resolveFont(style *css.Style, fonts text.FontConfig) *text.Font {
	if style == nil {
		return fonts.NewFontForPath(fonts.Regular)
	}
	request := style.GetFontSelectionRequest()
	mono := style.IsMonospaceFamily()
	ahem := style.IsAhemFamily()
	family, _ := style.Get("font-family")
	synth := style.GetFontSynthesis()
	return fonts.WithFontSizeAdjust(style.GetFontSizeAdjust(), style.GetFontSize(), style.UsedFontSize, style.ComputeFontOrientation()).WithLocale(style.Locale()).NewFont(family, request, mono, ahem, synth.Weight, synth.Style).
		WithVariantEmoji(style.GetFontVariantEmoji())
}

// textShapeResult is the shape result of content, a text that no item has, in
// style, right to left for an odd bidi level: an ellipsis, a hyphen, or tabs.
func textShapeResult(content string, style *css.Style, bidiLevel int, fonts text.FontConfig) *text.ShapeResult {
	return newStyleFont(style, fonts).shape(content, bidiLevel)
}

// resolvePrimaryFontPath returns the path of the style's primary font
// ("first available font" per CSS Fonts 3 §5.4), whose metrics size the
// CSS 2.1 §10.8.1 strut and every inline box's text metrics. Unlike
// resolveFontPath, it skips @font-face faces whose unicode-range excludes
// U+0020 (SPACE), the reference character for primary-font determination
// (text.FontConfig.FontPathForStrut). This matches Blink's
// FontFallbackList::DeterminePrimaryFont
// (third_party/blink/renderer/platform/fonts/font_fallback_list.cc @
// SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func resolvePrimaryFontPath(style *css.Style, fonts text.FontConfig) string {
	return resolveFont(style, fonts).FontPathForCharacter(' ')
}

// tabStops are the stops that the tabs of a text go to: interval apart from the
// edge of the block, 0 for tabs of no width. spaceWidth is the width of a space
// of the text's font.
type tabStops struct{ interval, spaceWidth float64 }

// tabStopsOf returns the tab stops of text of style in a block of blockStyle,
// whose font is font: the text's tab-size spaces of the block's font apart
// (InlineNode::FontForTab, core/layout/inline/inline_node.cc:2394-2402 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2380-2388 @
// feb46ee808abee961e9321277b70b55697d3f8ad), their spacing included, or the
// length it is (TabSize::GetPixelSize, platform/text/tab_size.h:24-33, :23-29 @
// same SHAs; the block's font is behind the flag TabSizeAncestor and the
// spacing behind TabSizeWithSpacing at the first). Where that is 0 they are the
// letter spacing apart (Font::TabWidthInternal, platform/fonts/font.cc:303-317,
// :365-379 @ same SHAs).
func tabStopsOf(style, blockStyle *css.Style, font styleFont) tabStops {
	interval, isLength := 8.0, false
	if style != nil {
		interval, isLength = style.GetTabSize()
	}
	letterSpacing, wordSpacing := 0.0, 0.0
	if blockStyle != nil {
		letterSpacing, wordSpacing = blockStyle.GetLetterSpacing(), blockStyle.GetWordSpacing()
	}
	spaceWidth := font.shape(" ", 0).SnappedWidth().Float64()
	if spaceWidth <= 0 {
		spaceWidth = font.description.Size
	}
	if !isLength {
		interval *= spaceWidth + letterSpacing + wordSpacing
	}
	if interval == 0 {
		interval = letterSpacing
	}
	return tabStops{interval: interval, spaceWidth: spaceWidth}
}

// tabStopInterval returns PhysicalFragment.TabStopInterval of the fragments of
// r in a block of blockStyle.
func tabStopInterval(r *InlineItemResult, blockStyle *css.Style, fonts text.FontConfig) float64 {
	if !r.Item.isTab() {
		return 0
	}
	return max(tabStopsOf(r.EffectiveStyle(), blockStyle, newStyleFont(blockStyle, fonts)).interval, 0)
}

// tabsWidth returns the inline size of n tabs that start at start on the line:
// one goes to the next tab stop (CSS Text 3 §4.2; Font::TabWidth,
// platform/fonts/font.cc:319-340 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :381-402 @ feb46ee808abee961e9321277b70b55697d3f8ad), or to the one after it
// where it would be narrower than half a space, and the others are as wide as
// the stops are apart (ShapeResult::CreateForTabulationCharacters,
// platform/fonts/shaping/shape_result.cc:1897-1943, :2093-2139 @ same SHAs).
func (s tabStops) tabsWidth(start float64, n int) float64 {
	if n == 0 || s.interval == 0 {
		return 0
	}
	past := math.Mod(start, s.interval)
	if past < 0 {
		// Before the edge of the block.
		past += s.interval
	}
	first := s.interval - past
	if first < s.spaceWidth/2 {
		first += s.interval
	}
	return first + float64(n-1)*s.interval
}

// orthogonalFallbackBlockSize is the fallback block size an atomic's
// descendants inherit: the lazily computed one while sizing, else the
// space's.
func (lb *LineBreaker) orthogonalFallbackBlockSize() float64 {
	if l := lb.root().orthogonalSizes; l != nil {
		return l.Fallback()
	}
	return lb.space.OrthogonalFallbackBlockSize
}

// isIntrinsicSizing reports whether this line breaking computes intrinsic
// sizes: the root breaker's mode decides, since a ruby sub-line breaker runs
// in max-content mode during layout too (LineBreaker, inline/
// line_breaker.cc:3092-3096 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (lb *LineBreaker) isIntrinsicSizing() bool {
	root := lb.root()
	return root.mode == LineBreakerMinContent || root.mode == LineBreakerMaxContent
}

// root is the breaker a ruby sub-line breaker ultimately serves, or lb.
func (lb *LineBreaker) root() *LineBreaker {
	root := lb
	for root.parent != nil {
		root = root.parent
	}
	return root
}

// percentageMarginBase is what an inline item's percentage margins and
// padding resolve against: Blink's MarginPaddingPercentageResolutionSize,
// the containing block's inline size (ComputeLineMarginsForSelf /
// ComputeLinePadding, length_utils.h:544-589 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), not the line's available
// width, which a float narrows and white-space:nowrap makes unbounded. It
// is zero while computing intrinsic sizes, as cyclic percentages are in
// intrinsic size contributions (CSS Sizing 3 §5.2.1). A ruby sub-line
// breaker shares its parent's constraint space (LineBreaker, inline/
// line_breaker.cc:3066-3067 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (lb *LineBreaker) percentageMarginBase() float64 {
	if lb.isIntrinsicSizing() {
		return 0
	}
	return max(0, lb.space.PercentageResolutionInlineSize)
}

// atomicAvailableBlock is the available block size an atomic inline is laid
// out or sized against: the line's available block size, whatever its
// percentage resolution size (BlockNode::LayoutAtomicInline,
// core/layout/block_node.cc:1504 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :1477 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An orthogonal atomic,
// which takes it as its available inline size, gets the container's
// orthogonal available block size instead, from
// computeOrthogonalAvailableBlock (the container's definite block size, else
// its min/max or the nearest scroller, capped at the ICB: Blink's orthogonal
// fallback, ConstraintSpaceBuilder::AdjustInlineSizeIfNeeded,
// constraint_space_builder.h:83-110; SetOrthogonalFallbackInlineSizeIfNeeded,
// block_node.cc:1469 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): while
// sizing, the lazy orthogonalSizes measureInlineMinMax sets, which takes
// precedence; in layout, the line space's OrthogonalAvailableBlock when
// HasOrthogonalAvailableBlock. One rule for sizing and layout.
func (lb *LineBreaker) atomicAvailableBlock(orthogonal bool) float64 {
	if orthogonal {
		if l := lb.root().orthogonalSizes; l != nil {
			return l.Available()
		}
	}
	availBlock := Indefinite
	if lb.space.AvailableSize.BlockSize.Float64() >= 0 {
		availBlock = lb.space.AvailableSize.BlockSize.Float64()
	}
	if orthogonal && lb.space.HasOrthogonalAvailableBlock {
		availBlock = lb.space.OrthogonalAvailableBlock
	}
	return availBlock
}

// atomicPercentageResolutionSize is the percentage resolution size an
// atomic inline is laid out with: the line's replaced one for a replaced
// element (BlockNode::LayoutAtomicInline, block_node.cc:1477-1481 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (lb *LineBreaker) atomicPercentageResolutionSize(item *InlineItem) geometry.LogicalSize {
	if item.LayoutNode != nil && item.LayoutNode.IsReplaced() {
		return lb.space.ReplacedChildPercentageResolutionSize()
	}
	return lb.space.PercentageResolutionSize
}

// orthogonalAtomicInlineContribution is an orthogonal atomic inline's
// min-content and max-content contribution to the line, which are equal
// (orthogonalFlowRootContribution), at the available inline size
// atomicAvailableBlock gives it.
func (lb *LineBreaker) orthogonalAtomicInlineContribution(item *InlineItem, childWDM WritingDirectionMode) float64 {
	return orthogonalFlowRootContribution(lb.ctx, item.LayoutNode, childWDM, lb.space,
		lb.atomicAvailableBlock(true), lb.space.PercentageResolutionSize.BlockSize.Float64(), lb.orthogonalFallbackBlockSize())
}
