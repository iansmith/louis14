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

	"mazarin/textshape"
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
	// fontsByStyle holds fontFor's Fonts.
	fontsByStyle map[*css.Style]*text.Font
	mode         LineBreakerMode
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
	// availableWidth (balance, nowrap, floats, text-indent) shapes only the
	// line opportunity.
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

	// useFirstLineStyle, when true, makes the breaker measure text with the
	// ::first-line-merged style (firstLineStyle merged over each item's base
	// style) instead of the base style alone — so the first formatted line
	// breaks at the correct character count when ::first-line changes
	// font-size/letter-spacing/word-spacing. The caller sets this true before
	// breaking the first formatted line and false afterward, mirroring Blink's
	// `LineBreaker::use_first_line_style_` lifecycle (set in the ctor
	// `core/layout/inline/line_breaker.cc:467` when
	// `is_first_formatted_line_ && node.UseFirstLineStyleItemsData()`, cleared
	// in `PrepareNextLine` `:800` @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	// louis14 measures width on the fly, so the flag + on-the-fly font swap is
	// the faithful analog of Blink's pre-shaped first_line_items_.
	useFirstLineStyle bool
	// firstLineStyle is the ::first-line pseudo-element style to merge over the
	// base item style when useFirstLineStyle is set. Nil when the block has no
	// ::first-line rule.
	firstLineStyle *css.Style
	// firstLineItemStyles is the ::first-line style of the first
	// firstLineItemsVisited items of itemsData, which
	// firstLineStyleResolver has visited: Blink's first-line items data
	// (`node.ItemsData(use_first_line_style_)`, core/layout/inline/
	// line_breaker.cc:485 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
	// resolved as far as the first line has reached. Sub-line breakers read
	// their parent's (:815-822). The count is kept apart from the map so
	// that the walk ends even if an item were listed twice.
	firstLineItemStyles    map[*InlineItem]*css.Style
	firstLineItemsVisited  int
	firstLineStyleResolver *firstLineStyleResolver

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

// measuringStyle returns the style the breaker should measure item with. On
// the first formatted line (useFirstLineStyle set) it returns the item's
// ::first-line style — the one inline_layout.go applies to the line's
// metrics and paint (applyFirstLineStyles; both come from
// firstLineStyleResolver), so breaking, metrics, and paint all agree on the
// first-line font. On every other line, and for an item inside an anonymous
// inline (which takes no ::first-line style, see
// InlineItem.inAnonymousInline), it returns the base item style unchanged.
// Mirrors Blink routing all first-line measurement through its first-line
// items data (see LineBreaker.firstLineItemStyles).
func (lb *LineBreaker) measuringStyle(item *InlineItem) *css.Style {
	if !lb.useFirstLineStyle || lb.firstLineStyle == nil || item.inAnonymousInline {
		return item.Style
	}
	// A sub-line breaker's items are a range of its parent's.
	root := lb
	for root.parent != nil {
		root = root.parent
	}
	if root.firstLineStyleResolver == nil {
		root.firstLineStyleResolver = newFirstLineStyleResolver(lb.firstLineStyle, root.itemsData.ContainerStyle, lb.fonts)
		root.firstLineItemStyles = map[*InlineItem]*css.Style{}
	}
	// Resolve the items up to item: the first line reads only its own.
	items := root.itemsData.Items
	for {
		if style, ok := root.firstLineItemStyles[item]; ok {
			return style
		}
		if root.firstLineItemsVisited >= len(items) {
			return item.Style
		}
		next := items[root.firstLineItemsVisited]
		root.firstLineItemsVisited++
		root.firstLineItemStyles[next] = root.firstLineStyleResolver.visit(next)
	}
}

// measurementOrientation is how the glyphs of text in style, in writing
// direction wdm, stand, which selects the advances it is measured with
// (measureRun). A line that is not vertical, or is in a sideways writing
// mode, is horizontal typography, as is a vertical one under
// text-orientation: sideways.
func measurementOrientation(style *css.Style, wdm WritingDirectionMode) css.FontOrientation {
	if style == nil || !wdm.IsVertical() || wdm.IsSideways() {
		return css.FontOrientationHorizontal
	}
	return css.VerticalFontOrientation(style)
}

func (lb *LineBreaker) measurementOrientation(style *css.Style) css.FontOrientation {
	return measurementOrientation(style, lb.space.WritingDirection)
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
		// Callers that narrow the line (layoutInlineChildren) set the
		// container's content inline size explicitly.
		containerInlineSize: space.AvailableSize.InlineSize.Float64(),
		baseDirection:       space.WritingDirection.Dir,
		beforeLastControl:   itemBeforeLastControl(itemsData),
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
	// softHyphen is off under hyphens: none; autoHyphenate is hyphens:
	// auto in a language with a hyphenation dictionary (hyphenation_ is not
	// null: ComputedStyle::GetHyphenation, core/style/computed_style.cc:
	// 1786-1794 @ a9f50e52).
	softHyphen    bool
	autoHyphenate bool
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
	return s.autoHyphenate && s.breakSpace == text.BreakAfterEverySpace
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
	settings.autoHyphenate = hyphens == "auto" && text.HasHyphenation(settings.locale)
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
		// Only the min-content pass meets them: StripBidiControls comes
		// after it.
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
	line.AvailableWidth = lb.availableWidth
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

		// "If |state_| is overflow, break at the earliest break opportunity"
		// (:1045-1050 @ a9f50e52, :1060-1065 @ feb46ee8).
		if lb.state == lineBreakOverflow && lb.canBreakAfterLast(line) {
			lb.state = lineBreakTrailing
		}
		item := items[lb.currentItemIndex]
		// The line ends before an item that is not trailable, still in this
		// state (:1102-1105 @ a9f50e52, :1117-1120 @ feb46ee8).
		if lb.state == lineBreakTrailing && !isTrailableItemType(item.Type) {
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
	lb.finishLine(line)
	return true
}

// measureTextContent measures text width, stripping soft hyphens (U+00AD)
// which are zero-width when not at a break point.
func measureTextContent(content string, fontSize float64, font *text.Font, features []textshape.FontFeature, letterSpacing, wordSpacing float64, orientation css.FontOrientation) float64 {
	// Strip soft hyphens for measurement — they are invisible when not breaking.
	visible := shownText(content)
	if len(visible) == 0 {
		return 0
	}
	w := measureRun(font, visible, fontSize, features, orientation)
	if letterSpacing != 0 {
		rc := runeLen(visible)
		if rc > 1 {
			w += letterSpacing * float64(rc-1)
		}
	}
	if wordSpacing != 0 {
		w += wordSpacing * float64(strings.Count(visible, " "))
	}
	return w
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
		lb.position -= lb.commitPendingEndOverhang(item, content[start:end], lb.measureItemTextAt(item, shapedAt, start, end), line)
	}

	i := len(line.Results)
	r := lb.addItem(item, line, start, end)
	line.HasContent = true
	if !autoWrap {
		// Text whose style does not wrap is never broken inside. Overflow is
		// found at the next item.
		r.InlineSize = max(lb.measureItemTextAt(item, shapedAt, start, end), 0)
		lb.position += r.InlineSize
		lb.trailingWhitespace = whitespaceUnknown
		lb.moveToNextOf(r)
		return
	}

	settings := lb.lineBreakSettingsFor(item.Style)
	if lb.mode == LineBreakerMinContent && lb.parent == nil && lb.handleTextForFastMinContent(r, settings, shapedAt) {
		return
	}
	available := lb.availableWidthToFit() - lb.position
	fits := lb.breakText(line, i, shapedAt, available, available)
	lb.position += r.InlineSize
	lb.moveToNextOf(r)
	if fits {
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
			r.TextEnd, r.InlineSize = r.Item.EndOffset, availableWithHyphens+1
			r.hasOnlyPreWrapTrailingSpaces, r.mayBreakInside = false, false
			return false
		}
		r.TextEnd, r.InlineSize = shaped.end, max(shaped.size, 0)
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
// inline size without a hyphen. The text ends in a hyphen if hyphenated; no
// opportunity fits if overflow; and it is only spaces that hang, and do not
// fit, if trailingSpaces.
type shapedLine struct {
	end                                  int
	size                                 float64
	hyphenated, overflow, trailingSpaces bool
}

// shapeLine finds where to end the text of item that starts at offset start, at
// position on the line, for it to fit in available
// (ShapingLineBreaker::ShapeLine, platform/fonts/shaping/
// shaping_line_breaker.cc:265-605 @ a9f50e52, :269-631 @ feb46ee8). The spaces after the last word
// that fits hang, and are not part of the text. Where not even the first word
// fits, the text ends after it, or at its start if it may break anywhere
// instead (kNoResultIfOverflow).
//
// Blink finds the first character that does not fit in the shape of the whole
// item, and the opportunity before it; this measures word after word up to it.
func (lb *LineBreaker) shapeLine(item *InlineItem, settings lineBreakSettings, start int, position, available float64) shapedLine {
	content, textEnd := lb.itemsData.TextContent, item.EndOffset
	measure := func(end int) float64 {
		return lb.measureItemTextAt(item, position, start, end)
	}
	whole := func(size float64) shapedLine {
		return shapedLine{end: textEnd, size: size, hyphenated: endsInSoftHyphen(content[start:textEnd])}
	}
	letterSpacing := 0.0
	if style := lb.measuringStyle(item); style != nil {
		letterSpacing = style.GetLetterSpacing()
	}
	if lb.mode == LineBreakerMaxContent || letterSpacing < 0 {
		// Words narrower than nothing may make text fit again.
		if size := measure(textEnd); size <= available || lb.mode == LineBreakerMaxContent {
			return whole(size)
		}
	}

	it := lb.breakIterator(settings)
	used, wordStart, wordEnd := 0.0, start, start
	// fitsTo measures the text up to end, in the word that starts at
	// wordStart. Words shaped together may be narrower than apart.
	fitsTo := func(end int) (float64, bool) {
		countLineWork(1)
		size := used + lb.measureItemTextAt(item, position, wordStart, end)
		if wordStart > start {
			size += letterSpacing
		}
		if size > available && wordStart > start {
			size = measure(end)
		}
		return size, size <= available
	}
	for {
		wordEnd = lb.nextBreakOpportunity(it, settings, wordStart, textEnd)
		size, fits := fitsTo(wordEnd)
		if !fits {
			break
		}
		used, wordStart = size, wordEnd
		if wordEnd == textEnd {
			return whole(min(measure(textEnd), available))
		}
	}
	if settings.autoHyphenate {
		return lb.shapeLineWithHyphenation(item, start, wordStart, wordEnd, measure, func(end int) bool {
			_, fits := fitsTo(end)
			return fits
		}, settings)
	}

	// endAt ends the text at the opportunity, before the spaces that hang.
	firstRune := func() int {
		_, size := utf8.DecodeRuneInString(content[start:])
		return start + size
	}
	endAt := func(opportunity int) shapedLine {
		end := max(start+len(settings.withoutHangingSpaces(content[start:opportunity])), firstRune())
		return shapedLine{end: end, size: min(measure(end), available), hyphenated: endsInSoftHyphen(content[start:end])}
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
				if _, fits := fitsTo(wordStart + size); !fits {
					opportunity = wordStart
				}
			}
			if settings.withoutHangingSpaces(content[start:opportunity]) == "" {
				return shapedLine{end: opportunity, size: measure(opportunity), trailingSpaces: true}
			}
			return endAt(opportunity)
		}
		if _, fits := fitsTo(wordStart + len(word)); fits {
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
	shaped := whole(0)
	if wordEnd < textEnd {
		shaped = endAt(wordEnd)
	}
	shaped.size, shaped.overflow = measure(shaped.end), true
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
// the word, and keeps the spaces that fit: they do not hang
// (ShapingLineBreaker::Hyphenate, platform/fonts/shaping/
// shaping_line_breaker.cc:142-189 @ a9f50e52, :145-193 @ feb46ee8).
func (lb *LineBreaker) shapeLineWithHyphenation(item *InlineItem, start, wordStart, wordEnd int, measure func(end int) float64, fitsTo func(end int) bool, settings lineBreakSettings) shapedLine {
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
	at := func(end int, hyphenated bool) shapedLine {
		return shapedLine{end: end, size: measure(end), hyphenated: hyphenated || endsInSoftHyphen(content[start:end])}
	}
	if candidate >= wordStart+len(word) && candidate > start {
		return at(candidate, false)
	}
	var points []int
	if lb.shouldHyphenate(wordStart, wordStart+len(word), start) {
		points = hyphenLocations(word)
	}
	for i := len(points) - 1; i >= 0; i-- {
		if end := wordStart + points[i]; end <= candidate {
			return at(end, true)
		}
	}
	if wordStart > start {
		return at(wordStart, false)
	}
	if lb.noResultIfOverflow(settings) {
		return shapedLine{end: start}
	}
	shaped := at(min(max(wordStart+len(word), ends[0]), wordEnd), false)
	if len(points) > 0 && wordStart+points[0] < wordEnd {
		shaped = at(wordStart+points[0], true)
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
	r.InlineSize = max(lb.measureItemTextAt(r.Item, position, r.TextStart, end), 0)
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
		if settings.autoHyphenate {
			points := hyphenLocations(word)
			if firstOnly && len(points) > 0 {
				word, next = word[:points[0]], end+points[0]
				wordHyphen, canBreakAfter = lb.shapeHyphen(r.Item, start, next), true
				points = nil
			}
			for _, point := range points {
				size = max(size, lb.measureItemTextAt(r.Item, shapedAt, start, end+point)+lb.shapeHyphen(r.Item, start, end+point).advance())
				start = end + point
			}
		}
		wordEnd = end + len(word)
		wordSize := lb.measureItemTextAt(r.Item, shapedAt, start, wordEnd)
		if canBreakAfter && endsInSoftHyphen(word) {
			wordHyphen = lb.shapeHyphen(r.Item, start, wordEnd)
		}
		size = max(size, wordSize+wordHyphen.advance())
		r.keepsSize = start > r.TextStart
		end = next
	}
	r.TextEnd, r.InlineSize, r.hyphen = wordEnd, size, wordHyphen
	lb.trailingWhitespace = whitespaceNone
	if wordEnd != end {
		lb.trailingWhitespace = whitespaceCollapsed
		if cssPreservesWhitespace(r.Item.Style) {
			r.TextEnd, lb.trailingWhitespace = end, whitespacePreserved
			r.keepsSize = true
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
		var size float64
		if lb.mode != LineBreakerMinContent {
			size = lb.measureItemTextAt(item, lb.position, offset, end)
		}
		r := lb.addText(item, line, offset, end, size)
		r.hasOnlyPreWrapTrailingSpaces = true
		r.keepsSize = lb.mode == LineBreakerMinContent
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
		// The line does not break before an empty result, but after it where
		// it could after the one before (AddEmptyItem, core/layout/inline/
		// line_breaker.cc:600-616 @ a9f50e52, :604-620 @ feb46ee8).
		breaks := lb.canBreakAfterLast(line)
		r := lb.addText(item, line, offset, offset, 0)
		if breaks {
			last := &line.Results[n-1]
			last.CanBreakAfter, last.breakAfterKnown = false, true
			r.CanBreakAfter, r.breakAfterKnown = true, true
		}
	}
	lb.currentItemIndex++
	lb.state = lineBreakTrailing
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

// addText puts text item's [textStart, textEnd), of inline size size, on the
// line and returns its result.
func (lb *LineBreaker) addText(item *InlineItem, line *LineInfo, textStart, textEnd int, size float64) *InlineItemResult {
	r := lb.addItem(item, line, textStart, textEnd)
	r.InlineSize = size
	line.HasContent = true
	lb.position += size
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
// room, which layout does with this one.
func (lb *LineBreaker) endsAfterIndent(line *LineInfo) bool {
	return lb.indentOverflows(line) && slices.ContainsFunc(line.Results[:lb.rewindableOpenTagsStart(line)], func(r InlineItemResult) bool {
		return !lb.isEmptyResult(&r)
	})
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
// with. Only the min-content pass finds it in the text, which comes before
// StripBidiControls.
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

// hyphenLocations returns the byte offsets in word at which it may be
// hyphenated, in order (Hyphenation::HyphenLocations, platform/text/
// hyphenation.cc:53 @ a9f50e52, :54 @ feb46ee8).
// Uses simple English heuristics: common suffixes and double-consonant splits.
// Minimum 2 chars before break, 3 chars after.
func hyphenLocations(word string) []int {
	runes := []rune(strings.ToLower(word))
	n := len(runes)
	if n < 5 { // need at least 2+3
		return nil
	}

	isConsonant := func(r rune) bool {
		switch r {
		case 'b', 'c', 'd', 'f', 'g', 'h', 'j', 'k', 'l', 'm',
			'n', 'p', 'q', 'r', 's', 't', 'v', 'w', 'x', 'y', 'z':
			return true
		}
		return false
	}

	var points []int
	seen := make(map[int]bool)

	addPoint := func(pos int) {
		if pos >= 2 && pos <= n-3 && !seen[pos] {
			points = append(points, pos)
			seen[pos] = true
		}
	}

	// Common suffix patterns: break before the suffix.
	suffixes := []string{"tion", "sion", "ment", "ness", "ing", "ble", "ful", "less", "ous", "ive", "ize", "ise", "ent", "ant", "ance", "ence"}
	wordLower := string(runes)
	for _, suf := range suffixes {
		sufRunes := []rune(suf)
		pos := n - len(sufRunes)
		if pos >= 2 && strings.HasSuffix(wordLower, suf) {
			addPoint(pos)
		}
	}

	// Double consonants: break between them.
	for i := 2; i < n-3; i++ {
		if isConsonant(runes[i]) && runes[i] == runes[i+1] {
			addPoint(i + 1)
		}
	}

	slices.Sort(points)

	// From characters to bytes.
	char, next := 0, 0
	for offset := range word {
		if next < len(points) && points[next] == char {
			points[next] = offset
			next++
		}
		char++
	}
	return points[:next]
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
	lb.availableWidth = lb.floatContext.available()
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
		if !lb.isEmptyResult(&InlineItemResult{Item: item, TextStart: item.StartOffset, TextEnd: end}) {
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
		return r.InlineSize - lb.measureResultText(r, content[:len(content)-size]), true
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
			lb.availableWidth = lb.floatContext.available()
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

// trimResultText ends text result i of line at end, measured in the font
// handleText measured the result in.
func (lb *LineBreaker) trimResultText(line *LineInfo, i, end int) {
	r := &line.Results[i]
	size := lb.measureResultText(r, lb.itemsData.TextContent[r.TextStart:end]) + r.hyphen.advance()
	line.Width -= r.InlineSize - size
	r.TextEnd, r.InlineSize = end, size
	// The text ends elsewhere, and its flag is of the text that is left. A
	// close tag or an out-of-flow box after it keeps the opportunity it carried
	// when the line was broken: Blink moves can_break_after to it there
	// (HandleCloseTag, core/layout/inline/line_breaker.cc:4036-4043 @ a9f50e52,
	// :4105-4112 @ feb46ee8), and sets no can_break_after where it removes the
	// trailing space (RemoveTrailingCollapsibleSpace, :2564-2613 @ a9f50e52,
	// :2600-2649 @ feb46ee8). A ruby base line's results are its own
	// breaker's, whose items they index: lb sets no flag of theirs.
	if !line.IsRubyBase && i < lb.known.breaksEnd {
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

	// Cross-span kerning re-measures adjacent same-context text items as a
	// single shaped string and overrides per-item widths from the merged
	// shape's slices. Paint, however, reshapes each item separately — so
	// when measure-merged and paint-per-item produce different widths, the
	// items render squished or gapped.
	//
	// For pure-LTR text at paragraph base level 0 the difference is sub-
	// pixel kerning that's worth keeping (otherwise span-broken Latin
	// drifts ~1 px per boundary, e.g. `flexbox-order-only-flexitems`). For
	// any item above the paragraph base (level >= 1, i.e. bidi reordering
	// is in play) the per-item paint reshape produces structurally different
	// glyph positions from the merged-shape slice, and using the merged
	// widths makes items overlap or gap by many pixels (`bidi-normal-005`,
	// `bidi-unset-005/006` etc.).
	//
	// Blink solves this in general via `ShapeResult::CopyRange` so paint
	// reads from the merged shape (the F1c work in findings.md). Until that
	// lands, gate cross-span kerning on the LTR-paragraph-no-bidi case where
	// it's safe.
	lb.applyCrossSpanKerning(line)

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
		r.TextEnd = end
		r.InlineSize = min(lb.measureResultText(r, word), r.InlineSize)
		spaces.TextStart = end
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
				trailingItemWidth = min(max(r.InlineSize-lb.measureResultText(r, trimmed), 0), r.InlineSize)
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

// measureResultText measures content, a part of text result r's text, in
// the result's measuring style: soft hyphens stripped, letter- and
// word-spacing included.
func (lb *LineBreaker) measureResultText(r *InlineItemResult, content string) float64 {
	return lb.measureItemText(r.Item, content)
}

// measureItemText is measureResultText for text of item that is not yet a
// result of the line. It does not measure tabs (measureItemTextAt).
func (lb *LineBreaker) measureItemText(item *InlineItem, content string) float64 {
	return lb.measureInItemStyle(item, content, true)
}

// measureInItemStyle measures content in the style the line measures item in,
// with that style's letter- and word-spacing if spaced.
func (lb *LineBreaker) measureInItemStyle(item *InlineItem, content string, spaced bool) float64 {
	measureStyle := lb.measuringStyle(item)
	fontSize, _, _, _, _ := fontPropsFromStyle(measureStyle)
	letterSpacing, wordSpacing := 0.0, 0.0
	if spaced && measureStyle != nil {
		letterSpacing = measureStyle.GetLetterSpacing()
		wordSpacing = measureStyle.GetWordSpacing()
	}
	return measureTextContent(content, fontSize, lb.fontFor(measureStyle), text.GetFontFeatures(measureStyle), letterSpacing, wordSpacing, lb.measurementOrientation(item.Style))
}

// measureItemTextAt measures the text of item from offset start to end, where
// the text the line takes of item starts at position. Of a tab item one tab
// goes from there to its tab stop, which is measured from the edge of the
// block: position_ + ComputeFloatOffset() (LineBreaker::HandleControlItem,
// core/layout/inline/line_breaker.cc:2966-2971 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2999-3006 @
// feb46ee808abee961e9321277b70b55697d3f8ad). It is the leftmost of the whole
// item, which Blink shapes also for a line that starts inside it, and the
// others are as wide as the stops are apart (ShapeResult::
// CreateForTabulationCharacters, platform/fonts/shaping/shape_result.cc:
// 1897-1943, :2093-2139 @ same SHAs).
func (lb *LineBreaker) measureItemTextAt(item *InlineItem, position float64, start, end int) float64 {
	if !item.isTab() {
		return lb.measureItemText(item, lb.itemsData.TextContent[start:end]) + lb.letterSpacingBeforeControl(item, start, end)
	}
	blockStyle := lb.itemsData.ContainerStyle
	stops := tabStopsOf(lb.measuringStyle(item), blockStyle, lb.fontFor(blockStyle), lb.space.WritingDirection)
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

// letterSpacingBeforeControl returns the letter-spacing that measureTextContent
// leaves out of the text of item from offset start to end where a tab or a break
// opportunity follows it, and 0 elsewhere. Blink spaces every cluster, whatever
// follows it, but no zero-width character and no letter of a cursive script
// (ShapeResult::ApplySpacingOrExpansion, platform/fonts/shaping/
// shape_result.cc:992-1045 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :1116-1169 @ feb46ee808abee961e9321277b70b55697d3f8ad; ShapeResultSpacing::
// ComputeSpacing, shape_result_spacing.cc:103-139, :104-140 @ same SHAs).
// measureTextContent spaces every character but the last, so nothing is left
// out of a text with a character that gets no spacing. It still leaves the last
// one's out where an element ends the item.
func (lb *LineBreaker) letterSpacingBeforeControl(item *InlineItem, start, end int) float64 {
	content := lb.itemsData.TextContent
	if !endsBeforeControl(content, item, end) {
		return 0
	}
	return leftOutLetterSpacing(lb.measuringStyle(item), content[start:end])
}

// endsBeforeControl reports whether a text of item that ends at end has a tab
// or a break opportunity after it, at the item's end.
func endsBeforeControl(textContent string, item *InlineItem, end int) bool {
	next, _ := utf8.DecodeRuneInString(textContent[end:])
	return end == item.EndOffset && (next == '\t' || next == zeroWidthSpace)
}

// leftOutLetterSpacing returns the letter-spacing after the last character of
// content, a text in style, that measureTextContent leaves out of its size:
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
	lb.rewind(line, end)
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
// none.
func (lb *LineBreaker) followsCollapsedText(line *LineInfo, i int) bool {
	next := lb.itemAfterResults(line, i)
	if i == 0 || next == 0 {
		return false
	}
	before := lb.itemsData.Items[next-1]
	return before.collapsedTextAfter || line.Results[i-1].ItemIndex < next-1 && before.Type == InlineItemText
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

// applyCrossSpanKerning re-measures runs of adjacent text items that share
// the same shaping context as a single concatenated string, then assigns
// each item its context-aware advance. Items are considered compatible when
// they use the same font/weight/style/size, OpenType features,
// letter-spacing, and word-spacing, and are separated only by zero-edge
// open/close tags. The run is shaped with the items' shared feature list.
//
// A run ends before an item that kerns with no neighbor (canKernWithNeighbors).
func (lb *LineBreaker) applyCrossSpanKerning(line *LineInfo) {
	i := 0
	for i < len(line.Results) {
		if line.Results[i].Item.Type != InlineItemText || !lb.canKernWithNeighbors(&line.Results[i]) {
			i++
			continue
		}

		// Extend the run across compatible text items, tolerating
		// intervening zero-edge open/close tags.
		runStart := i
		runEnd := i + 1
		for runEnd < len(line.Results) {
			r := &line.Results[runEnd]
			switch r.Item.Type {
			case InlineItemOpenTag, InlineItemCloseTag:
				if r.InlineSize != 0 {
					goto runDone
				}
				// Spans that carry a non-normal unicode-bidi value
				// (embed/override/isolate/plaintext/isolate-override)
				// inject a Unicode bidi control character into the text
				// content at the span boundary. Blink models these as
				// `kBidiControl` items of length 1 between adjacent text
				// items, which break shape merging via the `else { break }`
				// path in `inline_node.cc:1660-1702`. We don't materialize
				// kBidiControl as an InlineItem, so the equivalent break
				// must be enforced here on the OpenTag/CloseTag for any
				// span whose `unicode-bidi` is non-normal.
				if isBidiBoundary(r.Item.Style) {
					goto runDone
				}
				runEnd++
				continue
			case InlineItemText:
				if r.TextEnd == r.TextStart || !canMergeShapingContext(line.Results[runStart].Item, r.Item) || !lb.canKernWithNeighbors(r) {
					goto runDone
				}
				runEnd++
				continue
			}
			goto runDone
		}
	runDone:

		// Collect indices of the text items in this run.
		var textIndices []int
		for j := runStart; j < runEnd; j++ {
			if line.Results[j].Item.Type == InlineItemText {
				textIndices = append(textIndices, j)
			}
		}

		if len(textIndices) < 2 {
			i = runEnd
			continue
		}

		// Cross-span merging is only safe when every item in the run is at
		// the paragraph base level (level 0, LTR). At level >= 1 the per-item
		// paint reshape produces glyph widths that don't match the merged-
		// shape slice, so applying merged widths to layout makes items render
		// at different positions than where their glyphs actually paint.
		// See the comment at the call site for the full rationale (F1c).
		allLevelZero := true
		for _, idx := range textIndices {
			if line.Results[idx].Item.BidiLevel != 0 {
				allLevelZero = false
				break
			}
		}
		if !allLevelZero {
			i = runEnd
			continue
		}

		// Concatenate text items in the run and shape once. Per-byte
		// cumulative advances let us slice each item's context-aware width,
		// including the advance adjustment applied to the LAST glyph of an
		// item by a kern pair that spans into the NEXT item.
		first := &line.Results[textIndices[0]]
		// Re-shape with the same font handleText measured with so the merged-
		// shape slices match the per-item widths — the ::first-line-merged
		// font on the first formatted line (WI-1).
		firstMeasureStyle := lb.measuringStyle(first.Item)
		fontSize, _, _, _, _ := fontPropsFromStyle(firstMeasureStyle)
		font := lb.fontFor(firstMeasureStyle)
		features := text.GetFontFeatures(firstMeasureStyle)
		letterSpacing, wordSpacing := 0.0, 0.0
		if firstMeasureStyle != nil {
			letterSpacing = firstMeasureStyle.GetLetterSpacing()
			wordSpacing = firstMeasureStyle.GetWordSpacing()
		}

		var combined strings.Builder
		itemRanges := make([][2]int, len(textIndices))
		itemRTL := make([]bool, len(textIndices))
		for k, idx := range textIndices {
			r := &line.Results[idx]
			content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
			start := combined.Len()
			combined.WriteString(content)
			itemRanges[k] = [2]int{start, combined.Len()}
			itemRTL[k] = r.Item.Direction() == DirectionRTL
		}

		// Build direction runs: collapse consecutive same-direction items into
		// one run so HarfBuzz can apply intra-run kerning across item boundaries.
		// Mirrors Blink's HarfBuzzShaper which segments by direction internally
		// and shapes each segment as a single buffer.
		var runs []text.DirectionRun
		for k := 0; k < len(itemRanges); k++ {
			runStartK := k
			for k+1 < len(itemRanges) && itemRTL[k+1] == itemRTL[runStartK] {
				k++
			}
			runs = append(runs, text.DirectionRun{
				Start: itemRanges[runStartK][0],
				End:   itemRanges[k][1],
				RTL:   itemRTL[runStartK],
			})
		}

		cum := font.ShapeAdvances(combined.String(), runs, fontSize, features)

		for k, idx := range textIndices {
			r := &line.Results[idx]
			rng := itemRanges[k]
			content := combined.String()[rng[0]:rng[1]]
			// Pair-of-positions snapped width: End[e] - Start[s], the
			// Blink ShapeResult::CachedWidth(start, end) analog.
			segmentWidth := cum.SnappedWidth(rng[0], rng[1]).Float64()

			if letterSpacing != 0 {
				rc := runeLen(content)
				if rc > 1 {
					segmentWidth += letterSpacing * float64(rc-1)
				}
				// Unlike measureTextContent, this spaces the soft hyphens too.
				r.softHyphenSpacing = letterSpacing * float64(rc-runeLen(shownText(content)))
			}
			if wordSpacing != 0 {
				segmentWidth += wordSpacing * float64(strings.Count(content, " "))
			}

			segmentWidth += lb.letterSpacingBeforeControl(r.Item, r.TextStart, r.TextEnd)

			segmentWidth += r.hyphen.advance()

			line.Width += segmentWidth - r.InlineSize
			r.InlineSize = segmentWidth
		}

		i = runEnd
	}
}

// canKernWithNeighbors reports whether the text of r may be measured together
// with the text beside it. Upright characters have no horizontal kerning.
func (lb *LineBreaker) canKernWithNeighbors(r *InlineItemResult) bool {
	return !r.keepsSize && !lb.hasUprightCharacter(r)
}

// hasUprightCharacter reports whether a character of r, a text item's
// result, is set upright.
func (lb *LineBreaker) hasUprightCharacter(r *InlineItemResult) bool {
	content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
	switch lb.measurementOrientation(r.Item.Style) {
	case css.FontOrientationVerticalUpright:
		return true
	case css.FontOrientationVerticalMixed:
		return strings.ContainsFunc(content, text.IsUprightInMixedVertical)
	}
	return false
}

// isBidiBoundary reports whether an InlineItem's style introduces a Unicode
// bidi control character at this span boundary. CSS Writing Modes §2.2:
// `unicode-bidi: embed/override/isolate/plaintext/isolate-override` inject
// LRE/RLE/LRO/RLO/RLI/LRI/FSI and matching PDF/PDI characters around the
// element's content. These act like Blink's `kBidiControl` items between
// adjacent text items: shape merging must not cross them.
func isBidiBoundary(style *css.Style) bool {
	if style == nil {
		return false
	}
	bidi, ok := style.Get("unicode-bidi")
	if !ok || bidi == "" || bidi == "normal" {
		return false
	}
	return true
}

// canMergeShapingContext reports whether two inline items share the same
// HarfBuzz shaping context and can therefore be measured together as one
// concatenated run. Items must have:
//
//   - matching font (size/weight/style/family/mono/ahem) and OpenType
//     feature list (text.GetFontFeatures),
//   - matching letter-spacing and word-spacing,
//   - matching CSS direction,
//   - and **the same resolved bidi level** (not just same parity).
//
// The bidi-level requirement mirrors Blink: after bidi resolution, every
// InlineItem has exactly one level (split by `InlineItem::SetBidiLevel` and
// by injected `kBidiControl` items at unicode-bidi:embed/override/isolate
// boundaries — see Blink `inline_node.cc:1660-1702`). Two items at levels
// 1 and 3 are both RTL parity but live in different embedding contexts and
// must shape as separate HarfBuzz buffers, exactly like ICU's
// `ubidi_getLogicalRun` returns runs of equal level.
//
// Pre-fix this predicate compared only direction parity, which let the
// embed boundary's level transition (1→3→1 in `<div dir=rtl>a <span style=
// "unicode-bidi:embed;direction:rtl">…</span> b</div>`) merge into a single
// shaping context — masking glyph positions that should differ from a single
// LRO-pre-ordered reference run.
func canMergeShapingContext(a, b *InlineItem) bool {
	if a.Style == nil || b.Style == nil {
		return a.Style == b.Style
	}
	if a.BidiLevel != b.BidiLevel {
		return false
	}
	if a.Style == b.Style {
		return true
	}
	aSize, aBold, aItalic, aMono, aAhem := fontPropsFromStyle(a.Style)
	bSize, bBold, bItalic, bMono, bAhem := fontPropsFromStyle(b.Style)
	if aSize != bSize || aBold != bBold || aItalic != bItalic || aMono != bMono || aAhem != bAhem {
		return false
	}
	// Two styles that ask for different weights, widths or slopes can get
	// different faces of one family (FontSelectionRequest is part of
	// Blink's FontDescription, which is what its shaper runs are split by).
	if a.Style.GetFontSelectionRequest() != b.Style.GetFontSelectionRequest() {
		return false
	}
	aFamily, _ := a.Style.Get("font-family")
	bFamily, _ := b.Style.Get("font-family")
	if aFamily != bFamily {
		return false
	}
	// The language chooses the font of a generic family.
	if a.Style.Locale() != b.Style.Locale() {
		return false
	}
	if a.Style.GetFontVariantEmoji() != b.Style.GetFontVariantEmoji() {
		return false
	}
	if a.Style.GetLetterSpacing() != b.Style.GetLetterSpacing() {
		return false
	}
	if a.Style.GetWordSpacing() != b.Style.GetWordSpacing() {
		return false
	}
	if a.Style.GetDirection() != b.Style.GetDirection() {
		return false
	}
	// Blink breaks the shape on Font inequality (ShouldBreakShapingBeforeText,
	// core/layout/inline/inline_node.cc:470-491 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a Font's description
	// carries its feature state — font-kerning, font-variant-*,
	// font-feature-settings. Two items shaped with different feature lists
	// cannot share one HarfBuzz buffer.
	return slices.Equal(text.GetFontFeatures(a.Style), text.GetFontFeatures(b.Style))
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

// textShapeResult is the shape result a text fragment of content keeps
// (PhysicalFragment.TextShapeResult): content shaped with the style's Font,
// right to left for an odd bidi level. Upright vertical text is shaped the
// same way: its glyphs advance otherwise, but each character is set in the
// same font, which is what paint reads the result for.
func textShapeResult(content string, style *css.Style, bidiLevel int, fonts text.FontConfig) *text.ShapeResult {
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	var runs []text.DirectionRun
	if DirectionFromLevel(bidiLevel) == DirectionRTL {
		runs = []text.DirectionRun{{Start: 0, End: len(content), RTL: true}}
	}
	return resolveFont(style, fonts).Shape(content, runs, fontSize, text.GetFontFeatures(style))
}

// fontFor is resolveFont for the breaker's font config, one Font for each
// style: the breaker measures a style's text many times, and a Font keeps
// what its measurements are cached by.
func (lb *LineBreaker) fontFor(style *css.Style) *text.Font {
	if font, ok := lb.fontsByStyle[style]; ok {
		return font
	}
	if lb.fontsByStyle == nil {
		lb.fontsByStyle = map[*css.Style]*text.Font{}
	}
	font := resolveFont(style, lb.fonts)
	lb.fontsByStyle[style] = font
	return font
}

// measureRun returns the advance of s shaped with font and the style's
// features: its width, or for upright glyphs the sum of their vertical
// advances. Mixed text is the sum of its rotated and upright runs, each
// shaped alone.
func measureRun(font *text.Font, s string, fontSize float64, features []textshape.FontFeature, orientation css.FontOrientation) float64 {
	switch orientation {
	case css.FontOrientationVerticalUpright:
		return font.MeasureTextVertical(s, fontSize, features).Float64()
	case css.FontOrientationVerticalMixed:
		if strings.ContainsFunc(s, text.IsUprightInMixedVertical) {
			width := 0.0
			for _, run := range text.OrientationRuns(s) {
				width += measureRun(font, s[run.Start:run.End], fontSize, features, glyphOrientation(run.Orientation))
			}
			return width
		}
	}
	return font.MeasureText(s, fontSize, features).Float64()
}

// textPositions returns, for the offset of each character of s and for its
// end, how wide the text before it is within s: measureRun of all of them
// from one shape result (ShapeResult::PositionForOffset, platform/fonts/
// shaping/shape_result.cc:695 @ a9f50e52, :815 @ feb46ee8).
func textPositions(font *text.Font, s string, fontSize float64, features []textshape.FontFeature, orientation css.FontOrientation) []float64 {
	positions := make([]float64, len(s)+1)
	if fontSize == 0 {
		return positions
	}
	switch orientation {
	case css.FontOrientationVerticalUpright:
		advances := font.UprightVerticalAdvances(s, fontSize, features)
		position, n := 0.0, 0
		for i := range s {
			positions[i] = position
			position += advances[n]
			n++
		}
		positions[len(s)] = position
		return positions
	case css.FontOrientationVerticalMixed:
		if strings.ContainsFunc(s, text.IsUprightInMixedVertical) {
			for _, run := range text.OrientationRuns(s) {
				start := positions[run.Start]
				for i, position := range textPositions(font, s[run.Start:run.End], fontSize, features, glyphOrientation(run.Orientation)) {
					positions[run.Start+i] = start + position
				}
			}
			return positions
		}
	}
	for i, position := range font.ShapeAdvances(s, nil, fontSize, features).End {
		positions[i] = position.Float64()
	}
	return positions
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

// usedFontPaths returns the paths of the fonts the text run
// textContent[startOff:endOff] of style is set in: the fonts of its shape
// result's runs (ShapeResultView::UsedFonts, platform/fonts/shaping/
// shape_result_view.cc:383-391 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// which the run's line metrics and em height are taken from. A run without
// text has none. Tabs, line breaks and soft hyphens are not shaped: Blink
// has the first two as control items outside the text's shape result, and
// a fragment's text has no soft hyphens (createLineBoxEx).
func usedFontPaths(style *css.Style, fonts text.FontConfig, textContent string, startOff, endOff int) []string {
	if startOff < 0 || endOff <= startOff || endOff > len(textContent) {
		return nil
	}
	return textShapeResult(unshapedCharacters.Replace(textContent[startOff:endOff]), style, 0, fonts).UsedFonts()
}

var unshapedCharacters = strings.NewReplacer("\t", "", "\n", "", string(text.SoftHyphen), "")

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
func tabStopsOf(style, blockStyle *css.Style, font *text.Font, wdm WritingDirectionMode) tabStops {
	interval, isLength := 8.0, false
	if style != nil {
		interval, isLength = style.GetTabSize()
	}
	letterSpacing, wordSpacing := 0.0, 0.0
	if blockStyle != nil {
		letterSpacing, wordSpacing = blockStyle.GetLetterSpacing(), blockStyle.GetWordSpacing()
	}
	fontSize, _, _, _, _ := fontPropsFromStyle(blockStyle)
	spaceWidth := measureRun(font, " ", fontSize, text.GetFontFeatures(blockStyle), measurementOrientation(blockStyle, wdm))
	if spaceWidth <= 0 {
		spaceWidth = fontSize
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
func tabStopInterval(r *InlineItemResult, blockStyle *css.Style, fonts text.FontConfig, wdm WritingDirectionMode) float64 {
	if !r.Item.isTab() {
		return 0
	}
	return max(tabStopsOf(r.EffectiveStyle(), blockStyle, resolveFont(blockStyle, fonts), wdm).interval, 0)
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
