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

	// rubyColumnOf[i] is the index of the item that opens the outermost
	// ruby column item i is in, -1 for none (see rubyColumnHolding). Built
	// on first use.
	rubyColumnOf []int

	// breakIterators are the break iterators over itemsData.TextContent,
	// one for each locale and strictness asked for (see breakIterator). A
	// ruby sub-line breaker uses its root's.
	breakIterators map[breakIteratorCacheKey]*text.LazyLineBreakIterator
	// breakSettings holds newLineBreakSettings' answers.
	breakSettings map[*css.Style]lineBreakSettings
	// overrideBreakAnywhere is set for the rest of a line on which text with
	// overflow-wrap may break at any character (see
	// breakAnywhereAfterOverflow). Blink's
	// LineBreaker::override_break_anywhere_ (core/layout/inline/
	// line_breaker.h:391 @ a9f50e52, :402 @ feb46ee8).
	overrideBreakAnywhere bool
	// disablePhrase is set for the rest of a line that overflowed with
	// word-break: auto-phrase, which is broken again as text of word-break:
	// normal (see NextLine): "Disable `LineBreakType::kPhrase` even if
	// specified by the CSS." Blink's LineBreaker::disable_phrase_
	// (core/layout/inline/line_breaker.h:393-394 @ a9f50e52, :404-405 @
	// feb46ee8). Set it with setDisablePhrase.
	disablePhrase bool
	// lineStartItem is the index of the item the line being broken starts at
	// (NextLine).
	lineStartItem int
	// breakAnywhereWaits is set where the line being broken would have
	// broken at any character, and did not because the phrases come first
	// (breakAnywhereWaitsForPhrase): NextLine breaks it again. phraseChecked
	// is set for the line broken again where the iterator did not break
	// between phrases: nothing holds overflow-wrap back on it.
	breakAnywhereWaits bool
	phraseChecked      bool
	// breakableAfterRubyColumn holds the answers after a ruby column that
	// startsAfterBreakOpportunity built an iterator for, under the key
	// rubyColumnBreakKey describes.
	breakableAfterRubyColumn map[rubyColumnBreakKey]bool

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

// autoWrapsAt reports whether the line may break at offset, a boundary
// after a breakable character: the style after the item holding the character
// wraps, or a close tag that follows it at offset turns wrapping on:
// HandleCloseTag then asks the iterator for its own result, except after a
// breakable space (inline/line_breaker.cc:4061-4062 @ a9f50e52, :4130-4131 @
// feb46ee8). An open tag that turns it on adds no opportunity: HandleOpenTag
// means to give the text before it one, but asks IsPreviousItemOfType after
// MoveToNextOf, which sees the tag itself (:3988-3996 and :4635-4638 @
// a9f50e52, :4057-4066 and :4704-4707 @ feb46ee8). Blink's iterator is set for
// the style the tag turns to; the caller here sets it for the style of the text
// before.
func (lb *LineBreaker) autoWrapsAt(offset int) bool {
	return lb.autoWrapsAfterItemAt(lb.itemIndexAt(offset-1), offset, offset)
}

// autoWrapsAfterItemAt is autoWrapsAt for the item i whose text holds the
// character before offset, -1 when there is none. afterControls is the offset
// after the bidi controls at offset that no item has.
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
// phrases (NextLine), and the next line with them.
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
	// resultBreakAnywhereIfOverflow is break_anywhere_if_overflow_ as the
	// text results of the style have it (LineBreaker::AddItem,
	// core/layout/inline/line_breaker.cc:591 @ a9f50e52, :595 @ feb46ee8):
	// it differs from breakAnywhereIfOverflow in a style that breaks between
	// phrases, in layout (newLineBreakSettings).
	resultBreakAnywhereIfOverflow bool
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
// hyphen of the soft hyphen at its end.
func (s lineBreakSettings) endsInSoftHyphen(segment string) bool {
	return s.softHyphen && strings.HasSuffix(segment, string(text.SoftHyphen))
}

// endsWordsBeforeSpaces reports whether the break opportunity after a word is
// before its spaces, which then start the next line when they do not fit: with
// hyphenation it is the end Hyphenate finds for the word (word_end,
// platform/fonts/shaping/shaping_line_breaker.cc:147-149 @ a9f50e52, :150-152 @
// feb46ee8). Only under break-spaces: spaces that hang go on the line all the
// same (lineEndInSpaces).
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
	if lb.overrideBreakAnywhere && settings.resultBreakAnywhereIfOverflow {
		// A style that breaks between phrases too (SetCurrentStyleForce,
		// line_breaker.cc:4607-4609 @ a9f50e52, :4676-4678 @ feb46ee8).
		settings.breakAnywhereIfOverflow = true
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
		settings.resultBreakAnywhereIfOverflow = settings.breakAnywhereIfOverflow
		if settings.breakType == text.LineBreakPhrase && lb.mode == LineBreakerContent {
			// A line that overflows is broken again without the phrases
			// first, and only then at any character (HandleOverflow,
			// line_breaker.cc:4241-4255 @ a9f50e52, :4310-4324 @ feb46ee8).
			// The second is done in place here (breakAnywhereAfterOverflow),
			// so text that overflows in this style, where the iterator
			// breaks between phrases, waits for the first (NextLine). Its
			// results keep the flag for an overflow found in another style.
			settings.breakAnywhereIfOverflow = false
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
// starts with each line then too: with the first of the words
// addMinContentWords sizes, and not with the others.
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

// breakSegments cuts the text content from textStart to textEnd at the
// break opportunities inside it, or with firstOnly, at the first.
func (lb *LineBreaker) breakSegments(settings lineBreakSettings, textStart, textEnd int, firstOnly bool) []string {
	content := lb.itemsData.TextContent
	it := lb.breakIterator(settings)
	var segments []string
	for start := textStart; start < textEnd; {
		end := textEnd
		if !firstOnly || len(segments) == 0 {
			end = lb.nextBreakOpportunity(it, settings, start, textEnd)
		}
		segments = append(segments, content[start:end])
		start = end
	}
	return segments
}

// generatesBreakOpportunityAt reports whether the line may break after item,
// at offset, whatever its text and the text after it: item is a <wbr>, or
// offset ends the preserved spaces that start the text or follow a forced
// break, for which Blink generates an item like the <wbr>'s
// (ShouldInsertBreakOpportunityAfterLeadingPreservedSpaces, core/layout/
// inline/inline_items_builder.cc:1010-1056 @ feb46ee8).
func (lb *LineBreaker) generatesBreakOpportunityAt(item *InlineItem, offset int) bool {
	if item.TextType == TextItemFlowControl {
		return true
	}
	if item.Type != InlineItemText || item.Style == nil || !cssPreservesWhitespace(item.Style) || !shouldAutoWrap(item.Style) {
		return false
	}
	content := lb.itemsData.TextContent
	if offset < item.EndOffset && content[offset] == ' ' {
		return false
	}
	start := item.StartOffset
	return start < offset && strings.Trim(content[start:offset], " ") == "" && (start == 0 || content[start-1] == '\n')
}

// isLineEdgeItem reports whether an item of type t takes its place at the end
// of a line that is in its trailing spaces (LineBreakState::kTrailing,
// core/layout/inline/line_breaker.h:171 @ a9f50e52, :176 @ feb46ee8), and has
// no text itself: tags, floats and the <wbr>.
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
// are whether that style wraps (autoWrapsAt), a ruby column that closes at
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
		if lb.generatesBreakOpportunityAt(lb.itemsData.Items[i], textStart) {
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
	if strings.HasSuffix(content[:textStart], string(text.SoftHyphen)) {
		// A line that ends at a soft hyphen shows a hyphen, which only
		// breakTextAtSoftHyphen accounts for, inside a text item and at
		// its end. Blink breaks after a soft hyphen wherever the iterator
		// allows; here a line does not end after one that the next item's
		// text follows.
		return false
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

// closeTagBreaksBefore reports whether the line may break after the close
// tag before text item i for the breakable space the item starts with.
// Floats and out-of-flow boxes between them add no opportunity of their own.
func (lb *LineBreaker) closeTagBreaksBefore(i int) bool {
	items := lb.itemsData.Items
	closeTag := i - 1
	for closeTag > 0 && (items[closeTag].Type == InlineItemFloat || items[closeTag].Type == InlineItemOutOfFlow) {
		closeTag--
	}
	return closeTag > 0 && items[closeTag].Type == InlineItemCloseTag && lb.closeTagBreaksBeforeSpace(closeTag)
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
	// unbreakableEnd is the number of first results known to have no break
	// opportunity after them (canBreakAfterFirst).
	unbreakableEnd int
	// noBreak is where rewindToBreakOpportunity found no opportunity.
	noBreak noBreakOpportunity
	// gluedEnd is an offset in the text that no opportunity separates from
	// the first text on the line, 0 when none is known (gluedRunStartsLine),
	// and gluedResults the number of first results it was looked for after.
	gluedEnd     int
	gluedResults int
	// indentOnly is what indentOverflows found.
	indentOnly indentOnlyResults
	// breaksEnd is the number of first results whose CanBreakAfter is set
	// (resultCanBreakAfter).
	breaksEnd int
}

// indentOnlyResults says that the first end results on the line are nothing but
// spaces, box edges and floats, and whether one is a positioned float. ended is
// set when the result after them is something else.
type indentOnlyResults struct {
	end             int
	hasFloat, ended bool
}

// noBreakOpportunity is a search for an opportunity among the first end results
// that found none, and what else its answer depends on.
type noBreakOpportunity struct {
	end               int
	availableWidth    float64
	spacesBeforeFloat int
}

// reset forgets everything, for a line that starts or ends elsewhere.
func (k *knownResults) reset() {
	*k = knownResults{}
}

// cut forgets what is known about the results from n on, which change.
func (k *knownResults) cut(n int) {
	k.emptyEnd = min(k.emptyEnd, n)
	k.unbreakableEnd = min(k.unbreakableEnd, n)
	k.breaksEnd = min(k.breaksEnd, n)
	k.noBreak.end = min(k.noBreak.end, n)
	if n < k.gluedResults {
		k.gluedEnd, k.gluedResults = 0, 0
	}
	if n < k.indentOnly.end {
		k.indentOnly = indentOnlyResults{}
	} else if n == k.indentOnly.end {
		k.indentOnly.ended = false
	}
}

// setTrailingSpacesStart starts the line's trailing spaces at its end. The line
// can break there if canBreak.
func (lb *LineBreaker) setTrailingSpacesStart(line *LineInfo, canBreak bool) {
	// The opportunity at the old start, which the results after it carry on,
	// is gone.
	lb.known.cut(max(line.trailingSpacesStart-1, 0))
	line.trailingSpacesStart, line.canBreakInTrailingSpaces = len(line.Results), canBreak
}

// gluedRunStartsLine reports whether the unbreakable run containing
// textStart began at (or before) the line's own first non-marker text
// content — i.e. the glued word IS the line, with no earlier break
// opportunity to fall back to. Only then may an overflowing continuation
// be force-included in place (CSS Text 3 §4.1's overflowing unbreakable
// word); a glued word starting mid-line must instead end the line at an
// earlier opportunity (see breakTextAtWord's continuation comment).
//
// Marker items are skipped when locating the line's first content: an
// inside ::marker prefix ("1. ") is trailable furniture before the text
// (mirroring Blink's IsTrailableItemType, core/layout/inline/
// line_breaker.cc:226-231 @ a9f50e52, :227-232 @ feb46ee8, as
// rewindUnbreakableTail does), and its trailing space is a break opportunity,
// so a glued run right after a marker still starts the line for this
// purpose. A min-content line that can break in its trailing spaces ends
// there, whatever follows them.
func (lb *LineBreaker) gluedRunStartsLine(line *LineInfo, textStart int) bool {
	if line.trailingSpacesStart > 0 && line.canBreakInTrailingSpaces {
		return false
	}
	if lb.known.gluedEnd == 0 {
		i := slices.IndexFunc(line.Results, func(r InlineItemResult) bool {
			countLineWork(1)
			return r.TextEnd > r.TextStart && !isInsideMarkerItem(r.Item)
		})
		if i < 0 {
			return true
		}
		lb.known.gluedEnd, lb.known.gluedResults = line.Results[i].TextStart, i
	}
	// A tag or an out-of-flow box can have an opportunity that the text does
	// not: one asked for with the style there, or beside a bidi control. So can
	// a text, at a soft hyphen that fits with its hyphen.
	for ; lb.known.gluedResults < len(line.Results); lb.known.gluedResults++ {
		countLineWork(1)
		switch r := &line.Results[lb.known.gluedResults]; r.Item.Type {
		case InlineItemOpenTag, InlineItemCloseTag, InlineItemOutOfFlow:
			if lb.resultCanBreakAfter(line, lb.known.gluedResults) {
				return false
			}
		case InlineItemText:
			if !strings.Contains(lb.itemsData.TextContent[r.TextStart:r.TextEnd], string(text.SoftHyphen)) {
				continue
			}
			available := lb.availableWidth - lb.positionBefore(line, lb.known.gluedResults)
			if at, _ := lb.lastSoftHyphenThatFits(r, r.TextStart, r.TextEnd, available); at.isSoftHyph {
				return false
			}
		}
	}
	first := lb.known.gluedEnd
	if lb.lastBreakOpportunityAtOrBefore(textStart, first) > first {
		return false
	}
	lb.known.gluedEnd = textStart
	return true
}

// lastBreakOpportunityAtOrBefore returns the last offset at or before
// offset that starts after a break opportunity (startsAfterBreakOpportunity),
// or one no greater than stop when there is none after stop.
//
// A ruby column with ruby-text is stepped over whole: it is one result of
// the line, with no opportunity inside, and its text holds the
// annotation's, which is not on the line at all.
func (lb *LineBreaker) lastBreakOpportunityAtOrBefore(offset, stop int) int {
	for offset > stop && !lb.startsAfterBreakOpportunity(offset) {
		if column := lb.rubyColumnHolding(offset - 1); column >= 0 {
			offset = lb.itemsData.Items[column].StartOffset
			continue
		}
		_, size := utf8.DecodeLastRuneInString(lb.itemsData.TextContent[:offset])
		offset -= size
	}
	return offset
}

// rubyColumnHolding returns the index of the item that opens the outermost
// ruby column with ruby-text whose text holds offset, or -1.
func (lb *LineBreaker) rubyColumnHolding(offset int) int {
	if lb.rubyColumnOf == nil {
		items := lb.itemsData.Items
		lb.rubyColumnOf = make([]int, len(items))
		var open []int
		for j, item := range items {
			switch item.Type {
			case InlineItemOpenRubyColumn:
				// A column without ruby-text is items of the line.
				if lb.itemsData.opensAnnotatedColumn(j) {
					open = append(open, j)
				} else {
					open = append(open, -1)
				}
			case InlineItemCloseRubyColumn:
				if len(open) > 0 {
					open = open[:len(open)-1]
				}
			}
			lb.rubyColumnOf[j] = -1
			if k := slices.IndexFunc(open, func(column int) bool { return column >= 0 }); k >= 0 {
				lb.rubyColumnOf[j] = open[k]
			}
		}
	}
	if i := lb.itemIndexAt(offset); i >= 0 {
		return lb.rubyColumnOf[i]
	}
	return -1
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
// content has been consumed.
//
// A line of word-break: auto-phrase that overflows is broken again from its
// start as word-break: normal would break it: "If the phrase line break
// overflowed, retry with the normal line break" (LineBreaker::HandleOverflow,
// core/layout/inline/line_breaker.cc:4241-4247 @ a9f50e52, :4310-4316 @
// feb46ee8). Blink does so where HandleOverflow finds no opportunity to rewind
// to, in the middle of BreakLine, if the iterator breaks between phrases
// there; here the line is broken to its end first, and LineInfo.HasOverflow
// and overflowBreakTypeItem say what HandleOverflow found, and with what
// type. Until then the line does not break at any character for text of
// overflow-wrap that is on it already (breakAnywhereWaitsForPhrase):
// HandleOverflow asks for that second (:4249-4255 @ a9f50e52, :4318-4324 @
// feb46ee8). A line on which it waited, and which the iterator did not break
// between phrases where HandleOverflow found nothing, is broken again with
// nothing holding overflow-wrap back.
func (lb *LineBreaker) NextLine(line *LineInfo) bool {
	if lb.done {
		return false
	}
	// PrepareNextLine, :864-865 @ a9f50e52, :868-869 @ feb46ee8.
	lb.setDisablePhrase(false)
	lb.phraseChecked = false
	lb.lineStartItem = lb.currentItemIndex
	textOffset := lb.currentTextOffset
	for {
		lb.breakAnywhereWaits = false
		if !lb.breakLine(line) {
			return false
		}
		switch {
		case line.HasOverflow && lb.breakTypeAfterItem(lb.lineStartItem, line.overflowBreakTypeItem) == text.LineBreakPhrase:
			lb.setDisablePhrase(true)
		case lb.breakAnywhereWaits && len(line.Results) > 0:
			lb.phraseChecked = true
		default:
			return true
		}
		lb.retryAfterOverflow(line, lb.lineStartItem, textOffset)
	}
}

// breakTypeAfterItem is break_iterator_.BreakType() once item i of a line that
// starts at item first is handled: the type of the latest current style that
// wraps, looking from item i back to the style the line starts in (that after
// item first-1), since only such a style sets the iterator
// (LineBreaker::SetCurrentStyleForce, core/layout/inline/
// line_breaker.cc:4553-4615 @ a9f50e52, :4622-4684 @ feb46ee8; the
// constructor of LineBreaker, :553 @ a9f50e52, :560 @ feb46ee8). Until one
// does it is LineBreakType::kNormal (LazyLineBreakIterator,
// platform/text/text_break_iterator.h:125 @ a9f50e52, :126 @ feb46ee8).
func (lb *LineBreaker) breakTypeAfterItem(first, i int) text.LineBreakType {
	for ; i >= first-1; i-- {
		if lb.autoWrapAfterItem(i) {
			return lb.lineBreakSettingsFor(lb.wrapAfterItem(i).style).breakType
		}
	}
	return text.LineBreakNormal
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

// breakAnywhereWaitsForPhrase reports whether the line being broken, which
// would overflow and has text of overflow-wrap, must not break at any
// character yet: where HandleOverflow finds no opportunity it breaks the line
// again without the phrases if the iterator breaks between phrases there, and
// only otherwise for overflow-wrap (LineBreaker::HandleOverflow,
// core/layout/inline/line_breaker.cc:4241-4247 before :4249-4255 @ a9f50e52,
// :4310-4316 before :4318-4324 @ feb46ee8). The type the iterator has there
// is known only after the whole line is broken (overflows), so the break
// waits wherever a style that breaks between phrases was current on the
// line. This sets breakAnywhereWaits then, and NextLine breaks the line
// again, without the phrases or with phraseChecked. Min-content has no pass
// without the phrases (mode_ == LineBreakerMode::kContent).
func (lb *LineBreaker) breakAnywhereWaitsForPhrase() bool {
	if lb.mode != LineBreakerContent || lb.disablePhrase || lb.phraseChecked {
		return false
	}
	for i := min(lb.currentItemIndex, len(lb.itemsData.Items)-1); i >= lb.lineStartItem-1; i-- {
		if lb.autoWrapAfterItem(i) && lb.lineBreakSettingsFor(lb.wrapAfterItem(i).style).breakType == text.LineBreakPhrase {
			lb.breakAnywhereWaits = true
			return true
		}
	}
	return false
}

// retryAfterOverflow returns the breaker to the start of the line it has
// broken, the item at itemIndex and the text offset textOffset, undoing the
// floats the line positioned, for breakLine to break it again
// (LineBreaker::RetryAfterOverflow, core/layout/inline/line_breaker.cc:
// 4297-4320 @ a9f50e52, :4366-4389 @ feb46ee8). The line has results.
func (lb *LineBreaker) retryAfterOverflow(line *LineInfo, itemIndex, textOffset int) {
	lb.rewind(line, 0)
	// The first result may be of a later item than the line started at, and
	// its text start past the spaces finishLine trimmed.
	lb.currentItemIndex, lb.currentTextOffset = itemIndex, textOffset
}

// breakLine is NextLine for the line as its styles break it now, whether
// between phrases or not (LineBreaker::BreakLine, core/layout/inline/
// line_breaker.cc:1009 @ a9f50e52, :1024 @ feb46ee8, with the per-line resets
// of PrepareNextLine).
func (lb *LineBreaker) breakLine(line *LineInfo) bool {
	line.Results = line.Results[:0]
	line.trailingSpacesStart = 0
	line.canBreakInTrailingSpaces = false
	line.spacesBeforeFloat = 0
	line.rewoundTo = 0
	line.spacesOverflow = false
	line.HasOverflow = false
	line.continuesAtStart = false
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
	lb.overrideBreakAnywhere = false
	lb.maybeHaveEndOverhang = false
	// A line that sizes its block to min-content overflows: it ends at the
	// first opportunity, with no call of HandleOverflow (BreakLine,
	// core/layout/inline/line_breaker.cc:1012-1018 @ a9f50e52, :1027-1033 @
	// feb46ee8).
	lb.state = lineBreakContinue
	if lb.mode == LineBreakerMinContent {
		lb.state = lineBreakOverflow
	}

	// Process items until the line is full or we run out.
	for lb.currentItemIndex < len(lb.itemsData.Items) {
		item := lb.itemsData.Items[lb.currentItemIndex]

		// "If |state_| is overflow, break at the earliest break opportunity"
		// (BreakLine, :1045-1050 @ a9f50e52, :1060-1065 @ feb46ee8).
		if lb.state == lineBreakOverflow && lb.canBreakAfterLast(line) {
			lb.state = lineBreakTrailing
		}
		// The line ends before an item that is not trailable, still in this
		// state (BreakLine, :1102-1105 @ a9f50e52, :1117-1120 @ feb46ee8).
		if lb.state == lineBreakTrailing && !isTrailableItemType(item.Type) {
			lb.finishLine(line)
			return true
		}

		switch item.Type {
		case InlineItemText:
			if lb.state == lineBreakTrailing {
				// (HandleText, :1332-1335 @ a9f50e52, :1368-1371 @ feb46ee8.)
				lb.handleTrailingSpaces(item, line)
				if lb.state == lineBreakDone {
					return lb.endLine(line)
				}
			} else if lb.handleText(item, line) {
				// Line is complete (overflow handled).
				return lb.endLine(line)
			}
		case InlineItemControl:
			if item.TextType == TextItemFlowControl {
				// A <wbr> (HandleControlItem, core/layout/inline/
				// line_breaker.cc:3010-3020 @ feb46ee8).
				line.Results = append(line.Results, InlineItemResult{
					Item:      item,
					ItemIndex: lb.currentItemIndex,
					TextStart: item.StartOffset,
					TextEnd:   item.EndOffset,
				})
				break
			}
			if lb.state != lineBreakContinue || !lb.handleOverflowIfNeeded(line) {
				lb.handleControl(item, line)
			}
			return lb.endLine(line)
		case InlineItemOpenTag:
			lb.handleOpenTag(item, line)
		case InlineItemCloseTag:
			lb.handleCloseTag(item, line)
		case InlineItemAtomicInline:
			if lb.handleAtomicInline(item, line) {
				return lb.endLine(line)
			}
		case InlineItemFloat:
			lb.handleFloat(item, line)
		case InlineItemBlockInInline:
			lb.handleBlockInInline(item, line)
			lb.state = lineBreakDone
			return true
		case InlineItemOutOfFlow:
			// OOF items don't participate in line layout. Record them with
			// zero advance so their static inline position is captured
			// (HandleOutOfFlowPositioned and AddItem, core/layout/inline/
			// line_breaker.cc:3899-3925 and :575-593 @ a9f50e52; :3968-3994
			// and :582-597 @ feb46ee8). They are not trailable: a line that
			// is in its trailing spaces ends before them (BreakLine,
			// :1099-1105 @ a9f50e52, :1114-1120 @ feb46ee8), which the top of
			// the loop sees to. A min-content line that a negative margin
			// had go on (handleOpenTag) ends before them too, where Blink
			// rewinds it to its spaces once the text after them overflows
			// (HandleOverflow, :4091-4099 @ a9f50e52, :4160-4168 @
			// feb46ee8): louis14 has no such rewind in min-content.
			if lb.mode == LineBreakerMinContent && lb.endsInTrailingSpaces(line) {
				lb.finishLine(line)
				return true
			}
			line.Results = append(line.Results, InlineItemResult{
				Item:      item,
				ItemIndex: lb.currentItemIndex,
				TextStart: item.StartOffset,
				TextEnd:   item.StartOffset,
			})
		case InlineItemOpenRubyColumn:
			// CSS Ruby Phase 2: a ruby column is an atomic inline
			// unit. handleRuby builds the base + annotation
			// sub-LineInfos and emits a single InlineItemResult for
			// the column; advances currentItemIndex to the matching
			// CloseRubyColumn. Mirrors Blink
			// `line_breaker.cc:1082-1093` dispatch + `:3278-3449`
			// HandleRuby (@ 4883d11fef). See line_breaker_ruby.go.
			//
			// What is on the line already may not fit
			// (HandleOverflowIfNeeded in HandleRuby, :3480 @ a9f50e52,
			// :3531 @ feb46ee8).
			if ParseRubyInInlineItems(lb.itemsData.Items, lb.currentItemIndex).HasAnnotation() && lb.handleOverflowIfNeeded(line) || lb.handleRuby(item, line) {
				return lb.endLine(line)
			}
		case InlineItemCloseRubyColumn, InlineItemRubyLinePlaceholder:
			// Zero-width markers. handleRuby consumes everything
			// between open/close in the outer pass; in a
			// sub-LineBreaker over a column sub-range they're
			// end-of-range no-ops. Mirrors
			// `line_breaker.cc:1059-1060`.
		}

		lb.currentItemIndex++
	}

	// Still check overflow because the last item may have overflowed
	// (BreakLine, core/layout/inline/line_breaker.cc:1030-1034 @ a9f50e52,
	// :1045-1049 @ feb46ee8).
	if lb.state == lineBreakContinue && lb.handleOverflowIfNeeded(line) && lb.currentItemIndex < len(lb.itemsData.Items) {
		return lb.endLine(line)
	}

	// All items consumed.
	lb.done = true
	if len(line.Results) > 0 || line.Width > 0 {
		line.IsLastLine = true
		lb.finishLine(line)
		return true
	}
	return false
}

// measureTextContent measures text width, stripping soft hyphens (U+00AD)
// which are zero-width when not at a break point.
func measureTextContent(content string, fontSize float64, font *text.Font, features []textshape.FontFeature, letterSpacing, wordSpacing float64, orientation css.FontOrientation) float64 {
	// Strip soft hyphens for measurement — they are invisible when not breaking.
	visible := strings.ReplaceAll(content, string(text.SoftHyphen), "")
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

// handleText measures text and handles line breaking within text items.
// Returns true if the line should end after this item.
func (lb *LineBreaker) handleText(item *InlineItem, line *LineInfo) bool {
	textStart := item.StartOffset
	if lb.currentTextOffset > textStart {
		textStart = lb.currentTextOffset
	}
	textEnd := item.EndOffset
	content := lb.itemsData.TextContent[textStart:textEnd]

	if len(content) == 0 {
		return false
	}

	// CSS 2.1 §16.6.1: strip leading collapsible whitespace at the start of a line.
	// Skipped for white-space: pre / pre-wrap which preserve all whitespace.
	// The line is still "leading" until text or an atomic inline lands on it
	// (line.HasContent): open tags, floats and text-indent do not end it, so a
	// space just inside an inline box that starts the line is skipped too.
	// Mirrors Blink's LineBreaker::HandleText skipping leading spaces while
	// trailing_whitespace_ == WhitespaceState::kLeading
	// (inline/line_breaker.cc:1336-1351 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); HandleOpenTag (:3947-3998)
	// leaves that state alone.
	if !line.HasContent && !cssPreservesWhitespace(item.Style) {
		trimmed := strings.TrimLeftFunc(content, text.IsCollapsibleSpace)
		if len(trimmed) < len(content) {
			textStart += len(content) - len(trimmed)
			content = trimmed
			if len(content) == 0 {
				lb.currentTextOffset = textEnd
				return false
			}
		}
	}

	autoWrap := lb.autoWrapAfterItem(lb.currentItemIndex)
	first, firstSize := utf8.DecodeRuneInString(content)
	startsWithSpace := autoWrap && isBreakableSpaceOrOtherSeparator(first)

	// A min-content line whose trailing spaces end in U+3000 takes no text
	// but spaces that wrap, even where no break is allowed before it
	// (HandleTrailingSpaces, core/layout/inline/line_breaker.cc:2441-2456 @
	// a9f50e52, :2476-2491 @ feb46ee8).
	if lb.mode == LineBreakerMinContent && !startsWithSpace && lb.position > 0 && lb.endsInTrailingSpaces(line) && !line.canBreakInTrailingSpaces {
		if last, _ := utf8.DecodeLastRuneInString(lb.itemsData.TextContent[:textStart]); text.IsOtherSpaceSeparator(last) {
			return true
		}
	}

	// The item before may have overflowed the line, which ends before this
	// text. Spaces that wrap are trailable: they go on the line first
	// (HandleText, core/layout/inline/line_breaker.cc:1355-1372 @ a9f50e52,
	// :1391-1408 @ feb46ee8).
	if lb.mode == LineBreakerContent && line.spacesBeforeFloat == 0 && lb.position > lb.availableWidthToFit() && lb.state == lineBreakContinue {
		settings := lb.lineBreakSettingsFor(item.Style)
		hangs := startsWithSpace && settings.breakSpace != text.BreakAfterEverySpace
		trails := hangs && text.IsBreakableSpace(first)
		if lb.restIsTrailingSpaces(lb.currentItemIndex, textStart) {
			if !cssPreservesWhitespace(item.Style) {
				// The one space is skipped, and its item left empty
				// (HandleTrailingSpaces, :2447-2470 and :2525-2532 @ a9f50e52,
				// :2482-2505 and :2560-2567 @ feb46ee8).
				return lb.addWholeText(item, line, textStart, textEnd, 0)
			}
			return lb.handleTrailingSpacesBeforeOverflow(item, line)
		}
		if trails && lb.indentOverflows(line) {
			lb.handleTrailingSpaces(item, line)
			return true
		}
		position, results := lb.position, len(line.Results)
		if lb.handleOverflowIfNeeded(line) {
			if trails && lb.position == position && len(line.Results) == results {
				// "All items are trailable. Done without rewinding"
				// (RewindOverflow, :4412 @ a9f50e52, :4481 @ feb46ee8): the
				// line has these spaces already.
				lb.handleTrailingSpaces(item, line)
			}
			return true
		}
		if trails {
			// Blink takes a breakable space before HandleOverflow (HandleText,
			// :1363-1371 @ a9f50e52, :1399-1407 @ feb46ee8): the state
			// handleOverflowIfNeeded stored where it found nowhere to end the
			// line is not that of these spaces. Text that breaks anywhere
			// goes on to be broken, and reads it.
			lb.state = lineBreakContinue
			if !settings.breakAnywhereIfOverflow {
				line.spacesOverflow = !lb.edgesOverflowAfterSpaces(line)
				// The first call may only skip a collapsible space, with
				// U+3000 after it. Skipping it lets the line break after its
				// last result ("Make the last item breakable after, even if it
				// was nowrap", HandleTrailingSpaces, :2467-2470 @ a9f50e52,
				// :2502-2505 @ feb46ee8), so HandleOverflow, which follows,
				// leaves the line in its trailing items (:4284-4287 @
				// a9f50e52, :4353-4356 @ feb46ee8): the U+3000 hangs on it,
				// and the state it leaves stays.
				if !lb.handleTrailingSpacesBeforeOverflow(item, line) {
					return false
				}
				lb.handleTrailingSpaces(item, line)
				return lb.state == lineBreakDone
			}
		}
		if startsWithSpace && (lb.resultCanBreakAfter(line, len(line.Results)-1) || hangs && !trails && !settings.autoHyphenate) {
			lb.handleTrailingSpaces(item, line)
			return lb.state == lineBreakDone
		}
	}

	// Get font properties from style. On the first formatted line this is the
	// ::first-line-merged style so the line breaks at the first-line font's
	// glyph advances (WI-1).
	measureStyle := lb.measuringStyle(item)
	fontSize, _, _, _, _ := fontPropsFromStyle(measureStyle)
	font := lb.fontFor(measureStyle)
	features := text.GetFontFeatures(measureStyle)

	// CSS 2.1 §16.4: letter-spacing adds inter-character space.
	letterSpacing := 0.0
	if measureStyle != nil {
		letterSpacing = measureStyle.GetLetterSpacing()
	}

	// CSS 2.1 §16.4: word-spacing adds extra space between words.
	wordSpacing := 0.0
	if measureStyle != nil {
		wordSpacing = measureStyle.GetWordSpacing()
	}

	// Measure the full text segment. In vertical writing modes, use vertical
	// measurement where each upright glyph advances by its vertical advance.
	orientation := lb.measurementOrientation(item.Style)
	var fullWidth float64

	// CSS Text 3 §4.2: tab characters advance to the next tab stop.
	// Tab stops are at multiples of (tab-size × space-width) or (tab-size px).
	hasSoftHyphen := strings.Contains(content, string(text.SoftHyphen))
	if strings.Contains(content, "\t") && item.Style != nil {
		fullWidth = lb.measureTextWithTabs(item, lb.position, content, fontSize, font, features, letterSpacing, wordSpacing, orientation)
	} else if hasSoftHyphen {
		// Soft hyphens are zero-width — measure without them.
		fullWidth = measureTextContent(content, fontSize, font, features, letterSpacing, wordSpacing, orientation)
	} else {
		fullWidth = measureRun(font, content, fontSize, features, orientation)
		if letterSpacing != 0 {
			runeCount := runeLen(content)
			if runeCount > 1 {
				fullWidth += letterSpacing * float64(runeCount-1)
			}
		}
		if wordSpacing != 0 {
			fullWidth += wordSpacing * float64(strings.Count(content, " "))
		}
	}

	// A ruby column before this text may overhang it
	// (LineBreaker::HandleText, inline/line_breaker.cc:1378-1384 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if lb.maybeHaveEndOverhang {
		if overhang := lb.commitPendingEndOverhang(item, content, fullWidth, line); overhang != 0 {
			// The column is that much narrower.
			lb.position -= overhang
			column := len(line.Results) - 1
			for line.Results[column].RubyColumn == nil {
				column--
			}
			lb.known.cut(column)
		}
	}

	// Check if it fits.
	remaining := lb.availableWidth - lb.position
	if fullWidth <= remaining || lb.mode == LineBreakerMaxContent {
		// Fits — add the full text.
		return lb.addWholeText(item, line, textStart, textEnd, fullWidth)
	}

	settings := lb.lineBreakSettingsFor(item.Style)
	breakSpaces := autoWrap && settings.breakSpace == text.BreakAfterEverySpace

	if startsWithSpace && !breakSpaces && line.HasContent {
		if handled, lineEnds := lb.handleSpacesAfterFullLine(item, line, textStart, remaining, settings); handled {
			return lb.setStateAfterBreakText(item, line, lineEnds)
		}
	}

	// Text with hyphenation keeps only the spaces that fit. Where not one fits
	// beside the float that starts the line, the line overflows and ends after
	// the float, open tags with it, unless the spaces are trailable
	// (HandleOverflow and RewindOverflow, core/layout/inline/
	// line_breaker.cc:4069-4420 @ a9f50e52, :4138-4489 @ feb46ee8).
	if lb.mode == LineBreakerContent && startsWithSpace && !breakSpaces && !line.HasContent && settings.autoHyphenate {
		if lb.measureItemText(item, content[:firstSize]) > remaining && !lb.trailableFrom(line, textStart) {
			if end := trailingOpenTagsStart(line); end > 0 && line.Results[end-1].Item.Type == InlineItemFloat {
				if end < len(line.Results) {
					line.Width -= lb.rewind(line, end)
				}
				return true
			}
			line.spacesOverflow = true
		}
	}

	// The spaces that end the line do not have to fit: finishLine removes
	// the collapsible ones (CSS 2.1 §16.6.1), and U+3000 hangs where the
	// text wraps. If the text with them doesn't fit but the text without
	// does, the line ends in them.
	if lb.mode == LineBreakerContent && !breakSpaces {
		isTrailingSpace := text.IsCollapsibleSpace
		if autoWrap {
			isTrailingSpace = isBreakableSpaceOrOtherSeparator
		}
		stripped := strings.TrimRightFunc(content, isTrailingSpace)
		if len(stripped) < len(content) {
			var strippedWidth float64
			if strings.Contains(stripped, "\t") {
				strippedWidth = lb.measureItemTextFrom(item, lb.position, stripped)
			} else if hasSoftHyphen {
				strippedWidth = measureTextContent(stripped, fontSize, font, features, letterSpacing, wordSpacing, orientation)
			} else {
				strippedWidth = measureRun(font, stripped, fontSize, features, orientation)
				if letterSpacing != 0 {
					rc := runeLen(stripped)
					if rc > 1 {
						strippedWidth += letterSpacing * float64(rc-1)
					}
				}
				if wordSpacing != 0 {
					strippedWidth += wordSpacing * float64(strings.Count(stripped, " "))
				}
			}
			if strippedWidth <= remaining {
				end := textEnd
				if autoWrap {
					end = lb.lineEndInSpaces(item, textStart, textEnd, remaining, settings)
				}
				if end < textEnd {
					fullWidth = lb.measureItemTextFrom(item, lb.position, lb.itemsData.TextContent[textStart:end])
				}
				lb.addWholeText(item, line, textStart, end, fullWidth)
				return lb.setStateAfterBreakText(item, line, end < textEnd)
			}
		}
	}

	// Text whose style does not wrap is never broken inside: it goes on
	// the line whole, after the line ends at its last break opportunity if
	// it has one, else overflowing (HandleText, inline/line_breaker.cc:
	// 1478-1495; overflow found at the next item, :1355-1370, and handled
	// by HandleOverflow @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if !autoWrap {
		fits := lb.mode == LineBreakerContent && textEnd == item.EndOffset && lb.fitsAfterCloseTags(fullWidth)
		if !fits && line.HasContent && lb.rewindToBreakOpportunity(line) {
			return true
		}
		return lb.addWholeText(item, line, textStart, textEnd, fullWidth)
	}

	// A last space that wraps by itself overflows, but the tags after it may
	// make it fit ("If this is all trailable spaces, this item is trailable,
	// and next item maybe too", HandleText, inline/line_breaker.cc:1502-1506
	// @ feb46ee8).
	if breakSpaces && lb.mode == LineBreakerContent && content == " " && lb.fitsAfterTags(fullWidth) {
		return lb.addWholeText(item, line, textStart, textEnd, fullWidth)
	}

	// The break type of the text's style (SetCurrentStyleForce,
	// line_breaker.cc:4547-4633 @ a9f50e52): line-break: anywhere breaks at
	// every character (kBreakCharacter), as do overflow-wrap: anywhere and
	// word-break: break-word when sizing to min-content; word-break:
	// break-all breaks between letters and keeps the UAX #14 prohibitions
	// (kBreakAll). Those two fill the line segment by segment. Otherwise
	// the line breaks at the last opportunity that fits, and at any
	// character only when it would overflow (breakAnywhereIfOverflow).
	// What starts a min-content line is sized word by word at once.
	if lb.mode == LineBreakerMinContent && !line.HasContent && lb.position == 0 {
		return lb.addMinContentWords(item, line, textStart, textEnd, settings)
	}
	var lineEnds bool
	if settings.breakType == text.LineBreakBreakCharacter || settings.breakType == text.LineBreakBreakAll {
		if text.IsOtherSpaceSeparator(first) && lb.mode == LineBreakerContent && line.HasContent && !breakSpaces && !settings.autoHyphenate && lb.measureItemText(item, content[:firstSize]) > remaining {
			// The spaces hang (non_hangable_run_end, platform/fonts/shaping/
			// shaping_line_breaker.cc:377-431 @ a9f50e52).
			end := trailingSpacesEnd(lb.itemsData.TextContent[:textEnd], textStart, item.Style)
			if end == textEnd || lb.breakIterator(settings).IsBreakable(end) {
				lb.addWholeText(item, line, textStart, end, lb.measureItemText(item, lb.itemsData.TextContent[textStart:end]))
				return lb.setStateAfterBreakText(item, line, end < textEnd)
			}
		}
		lineEnds = lb.breakTextAtCharacter(item, textStart, textEnd, fontSize, font, features, line, remaining, settings)
	} else {
		lineEnds = lb.breakTextAtWord(item, content, textStart, textEnd, fontSize, font, features, line, remaining, settings)
	}
	if n := len(line.Results); lb.mode == LineBreakerMinContent && n > 0 && line.Results[n-1].Item == item && line.Results[n-1].TextEnd == lb.currentTextOffset {
		// Text before the line's start, where a negative margin took it, is
		// broken as in content mode, and its spaces count when it reaches
		// the item's end (position_ < indent in HandleTextForFastMinContent,
		// core/layout/inline/line_breaker.cc:1872-1876 @ a9f50e52, :1913-1917
		// @ feb46ee8).
		if lineEnds || remaining <= 0 {
			lb.excludeWordSpaces(line, &line.Results[n-1], settings)
		} else if lb.position <= 0 {
			return false
		}
		return lb.endMinContentWord(item, line)
	}
	if lineEnds && lb.mode == LineBreakerContent && !breakSpaces {
		lineEnds = lb.moveLineEndIntoSpaces(item, line, remaining, settings)
		lb.splitSpacesAfterHyphen(line, settings)
	}
	return lb.setStateAfterBreakText(item, line, lineEnds)
}

// splitSpacesAfterHyphen makes the spaces after the hyphen that ends the line's
// text a result of their own, as they are in Blink, where the text ends before
// them (non_hangable_run_end, platform/fonts/shaping/shaping_line_breaker.cc:
// 485-488 @ a9f50e52, :505-508 @ feb46ee8, and HandleTrailingSpaces,
// core/layout/inline/line_breaker.cc:2426-2534 @ a9f50e52, :2461-2569 @
// feb46ee8).
func (lb *LineBreaker) splitSpacesAfterHyphen(line *LineInfo, settings lineBreakSettings) {
	i := len(line.Results) - 1
	if i < 0 || !line.Results[i].HasHyphen {
		return
	}
	r := &line.Results[i]
	word := settings.withoutBreakableSpaces(lb.itemsData.TextContent[r.TextStart:r.TextEnd])
	end := r.TextStart + len(word)
	if end == r.TextEnd {
		return
	}
	lb.known.cut(i)
	spaces := *r
	spaces.TextStart, spaces.HasHyphen, spaces.hyphenInlineSize = end, false, 0
	r.TextEnd, r.InlineSize = end, lb.measureResultText(r, word)+r.hyphenInlineSize
	spaces.InlineSize -= r.InlineSize
	line.Results = append(line.Results, spaces)
}

// lineWork, where a test sets it, counts what laying out lines looks at:
// results of the line, characters and offsets in the text, and layout
// opportunities. No Blink analog: it shows how the work grows with the
// content, which the time a test takes does not show reliably.
var lineWork *int

func countLineWork(n int) {
	if lineWork != nil {
		*lineWork += n
	}
}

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

// overflowState is the state HandleOverflow leaves a line with no opportunity
// to rewind to: it takes its trailing items where it can break after the last
// result, and else ends at the first opportunity (core/layout/inline/
// line_breaker.cc:4284-4294 @ a9f50e52, :4353-4363 @ feb46ee8).
func (lb *LineBreaker) overflowState(line *LineInfo) lineBreakState {
	if lb.canBreakAfterLast(line) {
		return lineBreakTrailing
	}
	return lineBreakOverflow
}

// endLine finishes the line that the handler of an item ended, and reports
// true as breakLine does. The line is done. Blink is in kTrailing first where
// HandleOverflow rewound the line or BreakText broke the text, and reaches
// kDone in HandleTrailingSpaces; here the handlers that rewind and break put
// the spaces that end the line on it themselves (louis14 stand-ins:
// rewindToBreakOpportunity, moveLineEndIntoSpaces, handleSpacesAfterFullLine), so
// the line is done when they return.
func (lb *LineBreaker) endLine(line *LineInfo) bool {
	lb.state = lineBreakDone
	lb.finishLine(line)
	return true
}

// positionBefore returns the position before result i of the line.
func (lb *LineBreaker) positionBefore(line *LineInfo, i int) float64 {
	results := line.Results[i:]
	countLineWork(len(results))
	position := lb.position
	for j := range results {
		position -= results[j].advance()
	}
	return position
}

// setStateAfterBreakText sets the state where handleText broke the text of
// item and the line goes on (not lineEnds), and returns lineEnds. It is the
// louis14 stand-in for the end of HandleText, after BreakText
// (core/layout/inline/line_breaker.cc:1412-1472 @ a9f50e52, :1448-1508 @
// feb46ee8), told from the result handleText left on the line, as it does not
// have BreakText's status:
//   - spaces that hang, on a line that has overflowed, are its trailing spaces
//     ("Hanging trailing spaces may resolve the overflow", :1445-1457 @
//     a9f50e52, :1481-1493 @ feb46ee8), where they start with a breakable
//     space: only a break at one leaves a result of trailing spaces alone
//     (ShapeLine, platform/fonts/shaping/shaping_line_breaker.cc:433-439 @
//     a9f50e52, :453-459 @ feb46ee8), and U+3000 is none;
//   - "If we're seeking for the first break opportunity, update the state"
//     (:1459-1464 @ a9f50e52, :1495-1500 @ feb46ee8): text on a line that
//     has overflowed is an opportunity where it can break after;
//   - "If this is all trailable spaces, this item is trailable, and next item
//     maybe too. Don't go to |HandleOverflow()| yet" (:1466-1470 @ a9f50e52,
//     :1502-1506 @ feb46ee8): the state stays, unless the spaces hang past
//     the line's end, which makes them its trailing spaces as above;
//   - other text that overflows is HandleOverflow's, which has nothing to
//     rewind to where handleText left the text on the line (:1472 @ a9f50e52,
//     :1508 @ feb46ee8; overflowState).
func (lb *LineBreaker) setStateAfterBreakText(item *InlineItem, line *LineInfo, lineEnds bool) bool {
	n := len(line.Results)
	if lineEnds || lb.mode != LineBreakerContent || n == 0 {
		return lineEnds
	}
	r := &line.Results[n-1]
	if r.Item != item || r.TextEnd <= r.TextStart || !lb.autoWrapAfterItem(r.ItemIndex) {
		return false
	}
	before := lb.position - r.advance()
	available := lb.availableWidthToFit()
	content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
	settings := lb.lineBreakSettingsFor(item.Style)
	hangs := settings.breakSpace != text.BreakAfterEverySpace
	word := strings.TrimRightFunc(content, isBreakableSpaceOrOtherSeparator)
	first, _ := utf8.DecodeRuneInString(content)
	if lb.state == lineBreakOverflow && hangs && word == "" && text.IsBreakableSpace(first) && !settings.autoHyphenate {
		lb.state = lineBreakTrailing
	}
	// Asked only of text that hyphenates or does not fit: nothing else reads it.
	wordOverflows := hangs && word != content && (settings.autoHyphenate || lb.position > available) &&
		before+lb.measureResultText(r, word) > available
	if wordOverflows && settings.autoHyphenate && word != "" && lb.breaksAfterSpaces(settings, r.TextStart+len(word)) {
		// Hyphenated text breaks after its last word, whatever comes after
		// its spaces (NextBreakOpportunity, platform/fonts/shaping/
		// shaping_line_breaker.cc:173-209 @ a9f50e52, :178-212 @ feb46ee8).
		lb.state = lineBreakTrailing
	}
	if lb.state == lineBreakOverflow && lb.canBreakAfterLast(line) {
		lb.state = lineBreakTrailing
	}
	if lb.position <= available || lb.state != lineBreakContinue {
		return false
	}
	// Preserved spaces none of which fit leave the state as it is where they
	// are hyphenated or do not hang.
	switch {
	case lb.isBreakSpaces(r):
	case !hangs || word == content || wordOverflows,
		settings.autoHyphenate && !lb.breaksAfterSpaces(settings, r.TextStart+len(word)):
		lb.state = lb.overflowState(line)
	case !lb.hyphenatedSpacesOverflow(r, available-before):
		lb.state = lineBreakTrailing
	case !text.IsBreakableSpace(first) || !cssPreservesWhitespace(r.Item.Style):
		lb.state = lb.overflowState(line)
	}
	return false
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
// :1070-1074 @ feb46ee8); the item index is the caller's to advance; and
// can_break_after of the last result (:2467-2470 and :2512-2513 @ a9f50e52,
// :2502-2505 and :2547-2548 @ feb46ee8) is not set here but answered when
// asked for (canBreakAfterOf). has_only_bidi_trailing_spaces (:2496 @
// a9f50e52, :2531 @ feb46ee8) is set when the line is finished
// (splitTrailingBidiPreservedSpace). trailing_whitespace_ is not kept: the
// readers of the line's trailing spaces still derive them (hasTrailingSpaces).
func (lb *LineBreaker) handleTrailingSpaces(item *InlineItem, line *LineInfo) {
	content := lb.itemsData.TextContent
	offset := max(item.StartOffset, lb.currentTextOffset)
	if offset == item.EndOffset {
		return
	}
	if !lb.autoWrapAfterItem(lb.currentItemIndex) {
		lb.state = lineBreakDone
		return
	}
	first, _ := utf8.DecodeRuneInString(content[offset:])
	if !cssPreservesWhitespace(item.Style) && !text.IsOtherSpaceSeparator(first) {
		if first != ' ' {
			lb.state = lineBreakDone
			return
		}
		// "Skipping one whitespace removes all collapsible spaces because
		// collapsible spaces are collapsed to single space in
		// InlineItemBuilder."
		offset++
	} else if lb.lineBreakSettingsFor(item.Style).breakSpace != text.BreakAfterEverySpace {
		// "Find the end of the run of space characters in this item."
		end := trailingSpacesEnd(content[:item.EndOffset], offset, item.Style)
		if end == offset {
			lb.state = lineBreakDone
			return
		}
		var size float64
		if lb.mode != LineBreakerMinContent {
			size = lb.measureItemText(item, content[offset:end])
		}
		lb.addWholeText(item, line, offset, end, size)
		line.Results[len(line.Results)-1].hasOnlyPreWrapTrailingSpaces = true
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
		// AddEmptyItem.
		lb.addWholeText(item, line, offset, offset, 0)
	}
	lb.state = lineBreakTrailing
}

// handleTrailingSpacesBeforeOverflow takes the spaces text item starts with
// on a line that overflowed before it, and reports whether the line ends in
// the item. Where the spaces end the item the line goes on looking for what
// fits, and the next item sees the overflow (HandleText, core/layout/inline/
// line_breaker.cc:1363-1369 @ a9f50e52, :1399-1405 @ feb46ee8).
func (lb *LineBreaker) handleTrailingSpacesBeforeOverflow(item *InlineItem, line *LineInfo) (lineEnds bool) {
	lb.handleTrailingSpaces(item, line)
	if lb.state == lineBreakDone {
		return true
	}
	lb.state = lineBreakContinue
	return false
}

// isTrailableItemType reports whether items of a type can follow the end of a
// line (IsTrailableItemType, core/layout/inline/line_breaker.cc:226-231 @
// a9f50e52, :227-232 @ feb46ee8, and the order of BreakLine).
func isTrailableItemType(t InlineItemType) bool {
	return t == InlineItemText || isLineEdgeItem(t) || t == InlineItemCloseRubyColumn || t == InlineItemRubyLinePlaceholder || t == InlineItemBlockInInline
}

// addMinContentWords puts the words of text item from textStart on, which
// starts a min-content line, on the line as one result as wide as the widest:
// each could be a line. The last goes to the next line when more text
// continues it (HandleTextForFastMinContent, core/layout/inline/
// line_breaker.cc:1843-2036 @ a9f50e52, :1884-2077 @ feb46ee8). It reports
// whether the line ends in the item.
func (lb *LineBreaker) addMinContentWords(item *InlineItem, line *LineInfo, textStart, textEnd int, settings lineBreakSettings) (lineEnds bool) {
	content := lb.itemsData.TextContent
	canBreakAfter := lb.canBreakAfterMinContentWord(settings, textEnd)
	forcedBreakFollows := strings.HasPrefix(content[textEnd:], "\n")
	it := lb.breakIterator(settings)
	size, end := 0.0, textStart
	for end < textEnd {
		next := lb.nextBreakOpportunity(it, settings, end, textEnd)
		if next == textEnd && end > textStart && !canBreakAfter && !forcedBreakFollows {
			break
		}
		word := settings.withoutBreakableSpaces(content[end:next])
		wordSize := lb.measureItemText(item, word)
		if (next < textEnd || canBreakAfter) && settings.endsInSoftHyphen(word) {
			wordSize += lb.measureItemText(item, "-")
		}
		size = max(size, wordSize)
		end = next
	}
	lb.addWholeText(item, line, textStart, textStart+len(settings.withoutBreakableSpaces(content[textStart:end])), size)
	lb.currentTextOffset = end
	return lb.endMinContentWord(item, line)
}

// canBreakAfterMinContentWord reports whether a min-content line can break
// after the text that ends at end. It can after a soft hyphen, whose hyphen is
// in the size of the word (HandleTextForFastMinContent, core/layout/inline/
// line_breaker.cc:1965-2010 @ a9f50e52, :2006-2051 @ feb46ee8).
func (lb *LineBreaker) canBreakAfterMinContentWord(settings lineBreakSettings, end int) bool {
	content := lb.itemsData.TextContent
	if settings.endsInSoftHyphen(content[:end]) {
		return end == len(content) || lb.breakIterator(settings).IsBreakable(end)
	}
	return lb.startsAfterBreakOpportunity(end)
}

// endMinContentWord ends the min-content line's text at a word of text item,
// whose spaces are not in its size. Where it can break there, the line is in
// its trailing spaces from then on (LineBreakState::kTrailing, core/layout/
// inline/line_breaker.h:171 @ a9f50e52, :176 @ feb46ee8). It reports whether
// the line ends in the item.
func (lb *LineBreaker) endMinContentWord(item *InlineItem, line *LineInfo) (lineEnds bool) {
	end := lb.currentTextOffset
	if end == item.EndOffset && !lb.canBreakAfterMinContentWord(lb.lineBreakSettingsFor(item.Style), end) {
		return false
	}
	lb.setTrailingSpacesStart(line, true)
	if end == item.EndOffset {
		// HandleTextForFastMinContent, core/layout/inline/
		// line_breaker.cc:2014-2019 @ a9f50e52, :2055-2060 @ feb46ee8.
		lb.state = lineBreakTrailing
		return false
	}
	if first, _ := utf8.DecodeRuneInString(lb.itemsData.TextContent[end:]); text.IsOtherSpaceSeparator(first) {
		return lb.addMinContentTrailingSpaces(item, line, end)
	}
	return true
}

// excludeWordSpaces takes the breakable spaces that end r, a word on a
// min-content line, out of it: they hang or collapse
// (HandleTextForFastMinContent, core/layout/inline/line_breaker.cc:1954-1962 @
// a9f50e52, :1995-2003 @ feb46ee8).
func (lb *LineBreaker) excludeWordSpaces(line *LineInfo, r *InlineItemResult, settings lineBreakSettings) {
	word := settings.withoutBreakableSpaces(lb.itemsData.TextContent[r.TextStart:r.TextEnd])
	if len(word) == r.TextEnd-r.TextStart {
		return
	}
	size := lb.measureResultText(r, word) + r.hyphenInlineSize
	lb.known.cut(len(line.Results) - 1)
	lb.position -= r.InlineSize - size
	line.Width = lb.position
	r.InlineSize = size
	r.TextEnd = r.TextStart + len(word)
}

// moveLineEndIntoSpaces moves the end of the line, which is inside text item
// at a break opportunity, to where it is among the spaces there. It reports
// whether the line ends in the item: it goes on when they end the item
// (handleSpacesAfterFullLine).
//
// Not for min-content: HandleTextForFastMinContent takes every opportunity
// and leaves only breakable spaces, not U+3000, out of a word's size
// (core/layout/inline/line_breaker.cc:1843-2017 @ a9f50e52; :1884 on @
// feb46ee8).
func (lb *LineBreaker) moveLineEndIntoSpaces(item *InlineItem, line *LineInfo, remaining float64, settings lineBreakSettings) bool {
	if len(line.Results) == 0 {
		return true
	}
	r := &line.Results[len(line.Results)-1]
	if r.Item != item || r.TextEnd != lb.currentTextOffset {
		// The line ended before the item.
		return true
	}
	end := lb.lineEndInSpaces(item, r.TextStart, r.TextEnd, remaining, settings)
	if end == r.TextEnd {
		return true
	}
	content := lb.itemsData.TextContent
	added := lb.measureResultText(r, content[r.TextStart:end]) - lb.measureResultText(r, content[r.TextStart:r.TextEnd])
	lb.known.cut(len(line.Results) - 1)
	r.InlineSize += added
	lb.position += added
	line.Width = lb.position
	r.TextEnd = end
	lb.currentTextOffset = end
	return end < item.EndOffset
}

// handleSpacesAfterFullLine handles text item's spaces at start, where the
// line has content but no room left: they end the line when it is over in
// all but its spaces (LineBreakState::kTrailing), or when what is before them
// just fits. It reports whether it did, and then whether the line ends in
// the item.
//
// Stands in for HandleTrailingSpaces on a line whose text BreakText ended
// (core/layout/inline/line_breaker.cc:2518-2533 and :1331-1335 @ a9f50e52;
// :2553-2568 and :1367-1371 @ feb46ee8): handleText has the word and its
// spaces at once, and takes the spaces itself where Blink comes back for them
// in kTrailing.
func (lb *LineBreaker) handleSpacesAfterFullLine(item *InlineItem, line *LineInfo, start int, remaining float64, settings lineBreakSettings) (handled, lineEnds bool) {
	content := lb.itemsData.TextContent
	if lb.mode == LineBreakerMinContent {
		if remaining > 0 && !lb.endsInTrailingSpaces(line) {
			return false, false
		}
		// The first opportunity ends the line, and the spaces that hang there
		// have no size. A U+3000 no break is allowed before belongs to the
		// word, unless the line is in its trailing spaces already.
		end := start
		if !lb.startsAfterBreakOpportunity(start) && !lb.endsInTrailingSpaces(line) {
			first, size := utf8.DecodeRuneInString(content[start:])
			if text.IsOtherSpaceSeparator(first) {
				return false, false
			}
			// The space is a word of its own, with no size
			// (HandleTextForFastMinContent, core/layout/inline/
			// line_breaker.cc:1843-2017 @ a9f50e52, :1884-2058 @
			// feb46ee8): its result keeps open tags before it on the line.
			lb.addWholeText(item, line, start, start, 0)
			end += size
		}
		return true, lb.addMinContentTrailingSpaces(item, line, end)
	}
	spacesEnd := trailingSpacesEnd(content[:item.EndOffset], start, item.Style)
	var end int
	// With no opportunity to end at, the line is not in its trailing spaces
	// yet: this space is text on it (HandleText, core/layout/inline/
	// line_breaker.cc:1331-1335 and :1355-1372 @ a9f50e52, :1366-1370 and
	// :1391-1408 @ feb46ee8).
	trailing := remaining < 0 && lb.state != lineBreakOverflow
	switch {
	case remaining >= 0:
		first, size := utf8.DecodeRuneInString(content[start:])
		if settings.autoHyphenate && lb.measureItemText(item, content[start:start+size]) > remaining {
			// Text with hyphenation keeps the spaces that fit, and not one
			// does: the line overflows, and ends before the item if it can.
			if text.IsOtherSpaceSeparator(first) && lb.startsAfterBreakOpportunity(start) {
				lb.endLineBeforeItem(line, false)
				return true, true
			}
			afterCloseTag := line.Results[len(line.Results)-1].Item.Type == InlineItemCloseTag
			trails := lb.trailableFrom(line, start)
			// Where all that is past the opportunity is trailable the line is
			// done with it (RewindOverflow, :4412-4420 @ a9f50e52, :4481-4489
			// @ feb46ee8).
			addSpaces := func() {
				lb.addWholeText(item, line, start, spacesEnd, lb.measureItemText(item, content[start:spacesEnd]))
			}
			if trails && cssPreservesWhitespace(item.Style) && spacesEnd == item.EndOffset && line.spacesBeforeFloat == 0 {
				// The next item may be trailable too, so the line goes on
				// (HandleText, :1466-1470 @ a9f50e52, :1502-1506 @ feb46ee8).
				addSpaces()
				return true, false
			}
			if start == item.StartOffset && lb.closeTagBreaksBefore(lb.currentItemIndex) ||
				trails && lb.canBreakBeforeTrailingTags(line) ||
				!lb.canBreakBeforeTrailingTags(line) && lb.edgesOverflowAfterSpaces(line) {
				// Nothing moves to the next line (rewindOverflow): the
				// opportunity is right before the spaces, or before trailable
				// items they end.
				end = spacesEnd
				if next, _ := utf8.DecodeRuneInString(content[start+size:]); text.IsBreakableSpace(first) && text.IsOtherSpaceSeparator(next) &&
					cssPreservesWhitespace(item.Style) && !settings.breakAnywhereIfOverflow {
					// The text breaks after its one space, and the line is
					// done with that.
					end = start + size
				}
				trailing = true
				break
			} else if lb.rewindToBreakOpportunity(line) {
				return true, true
			}
			// Broken again at any character, the line ends before the item, or
			// after its trailable spaces (RetryAfterOverflow, :4249-4255 @
			// a9f50e52, :4318-4324 @ feb46ee8).
			breakAnywhere := settings
			breakAnywhere.breakType = text.LineBreakBreakCharacter
			if settings.breakAnywhereIfOverflow && (trails || !afterCloseTag || text.IsOtherSpaceSeparator(first)) && lb.breakIterator(breakAnywhere).IsBreakable(start) {
				if trails {
					addSpaces()
				} else {
					lb.endLineBeforeItem(line, false)
				}
				return true, true
			}
			line.spacesOverflow = true
		}
		// Spaces that text follows without an opportunity (U+3000 before "!")
		// do not end the line.
		if remaining > 0 || (spacesEnd < item.EndOffset && !lb.startsAfterBreakOpportunity(spacesEnd)) {
			return false, false
		}
		end = lb.lineEndInSpaces(item, start, start, remaining, settings)
	case lb.endsInHangingSpaces(line, settings),
		// The open tags overflow, and go with the spaces (rewindOverflow).
		lb.trailableFrom(line, start) && lb.canBreakBeforeTrailingTags(line),
		lb.edgesOverflowAfterSpaces(line):
		end = spacesEnd
	default:
		// More than spaces overflows.
		return false, false
	}
	if trailing && end < item.EndOffset && content[start:end] == " " && !cssPreservesWhitespace(item.Style) {
		// The one collapsible space is skipped without a result (:2458-2470 @
		// a9f50e52, :2493-2505 @ feb46ee8), so an open tag before it starts
		// the next line (rewindTrailingOpenTags).
		lb.currentTextOffset = end
		return true, true
	}
	lb.addWholeText(item, line, start, end, lb.measureItemText(item, content[start:end]))
	return true, end < item.EndOffset
}

// addMinContentTrailingSpaces ends a min-content line in the spaces of text
// item at start. The ones that hang get a result with no size; a collapsible
// space is skipped without one (HandleTrailingSpaces,
// core/layout/inline/line_breaker.cc:2458-2516 @ a9f50e52, :2493-2551 @
// feb46ee8). It reports whether the line ends in the item.
func (lb *LineBreaker) addMinContentTrailingSpaces(item *InlineItem, line *LineInfo, start int) (lineEnds bool) {
	content := lb.itemsData.TextContent
	end := trailingSpacesEnd(content[:item.EndOffset], start, item.Style)
	canBreak := true
	if first, _ := utf8.DecodeRuneInString(content[start:]); text.IsOtherSpaceSeparator(first) || cssPreservesWhitespace(item.Style) {
		lb.addWholeText(item, line, end, end, 0)
		next, _ := utf8.DecodeRuneInString(content[end:])
		canBreak = end < len(content) && !isBreakableSpaceOrOtherSeparator(next)
	}
	lb.setTrailingSpacesStart(line, canBreak)
	lb.currentTextOffset = end
	return end < item.EndOffset
}

// endsInTrailingSpaces reports whether only open and close tags follow the
// spaces addMinContentTrailingSpaces found, so that Blink's state would be
// kTrailing (core/layout/inline/line_breaker.h:171 @ a9f50e52, :176 @
// feb46ee8).
func (lb *LineBreaker) endsInTrailingSpaces(line *LineInfo) bool {
	if line.trailingSpacesStart == 0 {
		return false
	}
	return !slices.ContainsFunc(line.Results[line.trailingSpacesStart:], func(r InlineItemResult) bool {
		return r.Item.Type != InlineItemOpenTag && r.Item.Type != InlineItemCloseTag && r.Item.Type != InlineItemControl
	})
}

// canBreakBeforeTrailingTags reports whether the line can break somewhere in
// the tags and floats that end it (breakBeforeTrailingTags).
func (lb *LineBreaker) canBreakBeforeTrailingTags(line *LineInfo) bool {
	return lb.breakBeforeTrailingTags(line) > 0
}

// breakBeforeTrailingTags returns the number of results up to the last
// opportunity on the line, when only tags and floats follow it, else 0.
func (lb *LineBreaker) breakBeforeTrailingTags(line *LineInfo) int {
	for i := len(line.Results); i > 0; i-- {
		if lb.resultCanBreakAfter(line, i-1) {
			return i
		}
		if !isLineEdgeItem(line.Results[i-1].Item.Type) {
			return 0
		}
	}
	return 0
}

// trailableFrom reports whether the current item's text at start begins with a
// trailable space, and the open tags before it go with it. U+3000 hangs but is
// not trailable (IsBreakableSpace in RewindOverflow,
// core/layout/inline/line_breaker.cc:4344-4361 @ a9f50e52, :4413-4430 @
// feb46ee8).
func (lb *LineBreaker) trailableFrom(line *LineInfo, start int) bool {
	first, _ := utf8.DecodeRuneInString(lb.itemsData.TextContent[start:])
	return text.IsBreakableSpace(first) && lb.openTagsCloseAfterSpaces(line, start)
}

// openTagsCloseAfterSpaces reports whether the open tags that end the line, if
// any, are trailable with the current item's spaces at start: they are closed
// again before anything but spaces and floats (open_tag_count in
// RewindOverflow, core/layout/inline/line_breaker.cc:4324-4420 @ a9f50e52,
// :4393-4489 @ feb46ee8).
func (lb *LineBreaker) openTagsCloseAfterSpaces(line *LineInfo, start int) bool {
	open := len(line.Results) - trailingOpenTagsStart(line)
	for _, item := range lb.itemsData.Items[lb.currentItemIndex:] {
		if open == 0 {
			return true
		}
		switch item.Type {
		case InlineItemText:
			if strings.TrimLeftFunc(lb.itemsData.TextContent[max(start, item.StartOffset):item.EndOffset], text.IsBreakableSpace) != "" {
				return false
			}
		case InlineItemOpenTag:
			open++
		case InlineItemCloseTag:
			open--
		case InlineItemFloat:
		default:
			return false
		}
	}
	return open == 0
}

// endsInHangingSpaces reports whether the line is over in all but the spaces
// of its last text, whatever the tags and floats after it add: they do not
// change LineBreakState::kTrailing (core/layout/inline/line_breaker.h:171 @
// a9f50e52, :176 @ feb46ee8). A float that took the room of the spaces does
// count (spacesBeforeFloat).
func (lb *LineBreaker) endsInHangingSpaces(line *LineInfo, settings lineBreakSettings) bool {
	remaining := lb.availableWidth - lb.position
	i := len(line.Results) - 1
	for ; i >= 0; i-- {
		r := &line.Results[i]
		if t := r.Item.Type; !isLineEdgeItem(t) || t == InlineItemFloat && line.spacesBeforeFloat > 0 {
			break
		}
		remaining += r.advance()
	}
	if remaining >= 0 || i >= 0 && !lb.autoWrapAfterItem(line.Results[i].ItemIndex) {
		return false
	}
	hangWidth, _ := lb.computeTrailingSpaceWidth(line)
	return (remaining+hangWidth >= 0 || lb.endsInSpaces(line, i)) &&
		!(settings.autoHyphenate && lb.overflowsWithSpaces(line))
}

// edgesOverflowAfterSpaces reports whether the line's last text ends in spaces
// and only the tags and floats after it overflow: that text is broken again
// before its spaces, which hang with the ones that follow. An opportunity after
// it that fits is taken first (HandleOverflow, core/layout/inline/
// line_breaker.cc:4090-4174 @ a9f50e52, :4159-4243 @ feb46ee8).
func (lb *LineBreaker) edgesOverflowAfterSpaces(line *LineInfo) bool {
	available := lb.availableWidth - lb.position
	for i := len(line.Results) - 1; i >= 0; i-- {
		if available >= 0 && !closeTagTakesBreak(line, i) && lb.resultCanBreakAfter(line, i) {
			return false
		}
		r := &line.Results[i]
		available += r.advance()
		if !isLineEdgeItem(r.Item.Type) {
			return lb.hangsSpacesWithin(r, available)
		}
	}
	return false
}

// endsInSpaces reports whether result i is text that wraps and ends in spaces,
// with no opportunity on the line before it. Where that text overflows the line
// has nowhere to go back to, and is in its trailing spaces from there on
// (CanBreakAfterLast in HandleOverflow, core/layout/inline/
// line_breaker.cc:4284-4287 @ a9f50e52, :4353-4356 @ feb46ee8).
func (lb *LineBreaker) endsInSpaces(line *LineInfo, i int) bool {
	if i < 0 || line.spacesBeforeFloat > 0 {
		return false
	}
	r := &line.Results[i]
	if r.Item.Type != InlineItemText || r.TextEnd == r.TextStart || !lb.autoWrapAfterItem(r.ItemIndex) || lb.isBreakSpaces(r) {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(lb.itemsData.TextContent[:r.TextEnd])
	if !isBreakableSpaceOrOtherSeparator(last) {
		return false
	}
	return !lb.canBreakAfterFirst(line, i)
}

// isBreakSpaces reports whether text result r is all spaces that neither hang
// nor collapse, so that the line breaks after one that does not fit only once
// something after it does not fit either.
func (lb *LineBreaker) isBreakSpaces(r *InlineItemResult) bool {
	return lb.lineBreakSettingsFor(r.Item.Style).breakSpace == text.BreakAfterEverySpace &&
		strings.TrimLeftFunc(lb.itemsData.TextContent[r.TextStart:r.TextEnd], text.IsBreakableSpace) == ""
}

// canBreakAfterFirst reports whether there is a break opportunity after one of
// the first n results of the line.
func (lb *LineBreaker) canBreakAfterFirst(line *LineInfo, n int) bool {
	for lb.known.unbreakableEnd < n && !lb.resultCanBreakAfter(line, lb.known.unbreakableEnd) {
		lb.known.unbreakableEnd++
	}
	return lb.known.unbreakableEnd < n
}

// overflowsWithSpaces reports whether the line's last text is spaces none of
// which fit, though all before them did. Text with hyphenation keeps only the
// spaces that fit, so such a line overflows (kOverflow) where others hang the
// spaces (kTrailing, core/layout/inline/line_breaker.h:166 and :171 @ a9f50e52,
// :171 and :176 @ feb46ee8).
func (lb *LineBreaker) overflowsWithSpaces(line *LineInfo) bool {
	for i := len(line.Results) - 1; i >= 0; i-- {
		r := line.Results[i]
		if r.TextEnd == r.TextStart {
			continue
		}
		available := lb.availableWidth - (lb.position - r.InlineSize)
		return available >= 0 && lb.hyphenatedSpacesOverflow(&r, available)
	}
	return false
}

// trailingSpacesEnd returns the end of the spaces that end a line whose text
// ends at offset end of content. The whole run of spaces there hangs when
// white space is preserved or it starts with U+3000; else one collapsible
// space is skipped (LineBreaker::HandleTrailingSpaces,
// core/layout/inline/line_breaker.cc:2447-2516 @ a9f50e52; :2482-2551 @
// feb46ee8).
func trailingSpacesEnd(content string, end int, style *css.Style) int {
	rest := content[end:]
	first, size := utf8.DecodeRuneInString(rest)
	if text.IsOtherSpaceSeparator(first) || cssPreservesWhitespace(style) {
		return end + len(rest) - len(strings.TrimLeftFunc(rest, isBreakableSpaceOrOtherSeparator))
	}
	if text.IsBreakableSpace(first) {
		return end + size
	}
	return end
}

// lineEndInSpaces returns where the line ends whose last text is item's from
// start on, up to a break opportunity at end or the item's end, with
// remaining the width it has to fit: end itself, unless there is a run of
// spaces there. The spaces before the end that do not fit hang or collapse.
//
// ShapingLineBreaker::ShapeLine ends the text before the run
// (non_hangable_run_end, platform/fonts/shaping/shaping_line_breaker.cc:
// 377-431, :485-488 @ a9f50e52), or with hyphenation after the last of the
// spaces that fits, as a break opportunity Hyphenate returns has no
// non_hangable_run_end (:142-170, :173-209 @ a9f50e52; :145-175, :178-212 @
// feb46ee8). LineBreaker::HandleTrailingSpaces goes on from there
// (trailingSpacesEnd).
func (lb *LineBreaker) lineEndInSpaces(item *InlineItem, start, end int, remaining float64, settings lineBreakSettings) int {
	content := lb.itemsData.TextContent
	runStart := start + len(strings.TrimRightFunc(content[start:end], isBreakableSpaceOrOtherSeparator))
	rest := content[runStart:item.EndOffset]
	run := rest[:len(rest)-len(strings.TrimLeftFunc(rest, isBreakableSpaceOrOtherSeparator))]
	runEnd := runStart + len(run)
	if cssPreservesWhitespace(item.Style) || !strings.ContainsFunc(run, text.IsOtherSpaceSeparator) {
		return runEnd
	}
	fits := func(end int) bool { return lb.measureItemText(item, content[start:end]) <= remaining }

	textEnd := runStart
	if runStart == start {
		// The text is at least one character long (max(start + 1, ...)). A
		// run that does not fit and is all there is, is taken whole
		// (has_trailing_spaces).
		if !settings.autoHyphenate && !fits(runEnd) {
			return runEnd
		}
		_, size := utf8.DecodeRuneInString(run)
		textEnd += size
	}
	if settings.autoHyphenate {
		for textEnd < runEnd {
			_, size := utf8.DecodeRuneInString(content[textEnd:])
			if !fits(textEnd + size) {
				break
			}
			textEnd += size
		}
	}
	return trailingSpacesEnd(content[:runEnd], textEnd, item.Style)
}

// fitsAfterCloseTags reports whether the close tags that follow the current
// item bring the position back within the line, by negative end edges, after
// content of the given width. Content that does not fit is not checked when it
// is added, only at the next text, atomic inline or forced break or at the end
// of the items: tags, floats, out-of-flow boxes and other controls do not look
// (BreakLine and HandleText, core/layout/inline/line_breaker.cc:1024-1162 and
// :1391-1408 @ feb46ee8, :1009-1147 and :1355-1372 @ a9f50e52).
//
// louis14 looks no further than the close tags for text and atomic inlines
// that are no opportunity themselves: once the line has gone on past one, it
// has no HandleOverflow to go back to an earlier opportunity.
func (lb *LineBreaker) fitsAfterCloseTags(width float64) bool {
	return lb.fitsAfterItems(width, func(item *InlineItem) bool { return item.Type == InlineItemCloseTag })
}

// fitsAfterTags is fitsAfterCloseTags with every item that does not look, for
// a space that the line may break after.
func (lb *LineBreaker) fitsAfterTags(width float64) bool {
	return lb.fitsAfterItems(width, func(item *InlineItem) bool {
		return isNonVisibleInlineItem(item.Type) && item.TextType != TextItemForcedLineBreak
	})
}

// fitsAfterItems reports whether content of the given width fits the line once
// the edges of the tags after the current item are added, up to the first item
// that passes does not hold for.
func (lb *LineBreaker) fitsAfterItems(width float64, passes func(*InlineItem) bool) bool {
	position := lb.position + width
	for _, item := range lb.itemsData.Items[lb.currentItemIndex+1:] {
		if !passes(item) {
			break
		}
		edge := 0.0
		switch item.Type {
		case InlineItemOpenTag:
			_, edge = lb.openTagStartEdge(item)
		case InlineItemCloseTag:
			_, edge = lb.closeTagEndEdge(item)
		}
		position += edge
	}
	return position <= lb.availableWidthToFit()
}

// addWholeText puts text item's [textStart, textEnd) on the line whole, at
// width fullWidth. It returns false: the line goes on.
func (lb *LineBreaker) addWholeText(item *InlineItem, line *LineInfo, textStart, textEnd int, fullWidth float64) bool {
	line.Results = append(line.Results, InlineItemResult{
		Item:       item,
		ItemIndex:  lb.currentItemIndex,
		TextStart:  textStart,
		TextEnd:    textEnd,
		InlineSize: fullWidth,
	})
	line.HasContent = true
	lb.position += fullWidth
	line.Width = lb.position
	lb.currentTextOffset = textEnd
	return false
}

// isInsideMarkerItem reports whether an inline item belongs to an inside
// ::marker box — the synthetic "::marker" element's open/close tags or its
// text child. Inside markers glue to the item's following content: there is
// no soft wrap opportunity between a marker and the list item's first
// content (Blink sets can_break_after=false on the marker's results).
func isInsideMarkerItem(item *InlineItem) bool {
	if item == nil || item.Node == nil {
		return false
	}
	if item.Node.TagName == "::marker" {
		return true
	}
	return item.Node.Parent != nil && item.Node.Parent.TagName == "::marker"
}

// rewindUnbreakableTail moves a trailing inside list-marker box from the
// end of the current line to the next line.
//
// CSS Text 3 / Blink: there is no soft wrap opportunity between an inside
// marker and the item's following content. Blink's LineBreaker encodes this as
// can_break_after=false on the marker's results and rewinds to the last
// breakable result on overflow (line_breaker.cc RewindOverflow @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). louis14's greedy breaker has
// no general rewind; this implements the marker-scoped case: when the item
// after the marker cannot place anything on this line, the marker must wrap
// with it.
func (lb *LineBreaker) rewindUnbreakableTail(line *LineInfo) {
	// Only the marker box itself moves here. Open/close tags before it are
	// trailable after the soft wrap point (Blink IsTrailableItemType,
	// inline/line_breaker.cc:226-231 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); finishLine's
	// rewindTrailingOpenTags then moves any open tags left at the end of
	// the line to the next one, as Blink's RewindTrailingOpenTags does.
	i := len(line.Results)
	for i > 0 && isInsideMarkerItem(line.Results[i-1].Item) {
		i--
	}
	// Nothing marker-related at the tail, or the marker is the entire line
	// (rewinding would loop forever — accept the overflow instead).
	if i == 0 || i == len(line.Results) {
		return
	}
	// The marker was counted in line.Width.
	line.Width -= lb.rewind(line, i)
	if lb.position < 0 {
		lb.position = 0
		line.Width = 0
	}
}

// endLineBeforeItem ends the line before the text item that does not fit, at
// the last opportunity that leaves what fits: before the item, or earlier on
// the line where the item continues a word (isContinuation, xx</span>b) or
// what is before it does not fit without it. The results after the
// opportunity move to the next line, as in HandleOverflow's walk back
// (core/layout/inline/line_breaker.cc:4090-4102 @ a9f50e52, :4159-4171 @
// feb46ee8). With no opportunity on the line the glued run stays and
// overflows.
func (lb *LineBreaker) endLineBeforeItem(line *LineInfo, isContinuation bool) {
	if (isContinuation || lb.mode == LineBreakerContent) && lb.rewindToBreakOpportunity(line) {
		return
	}
	lb.rewindUnbreakableTail(line)
}

// availableWidthToFit is the inline size that still fits on the line: one
// LayoutUnit more than there is, for what rounding adds to a sum of sizes
// (LineBreaker::AvailableWidthToFit, core/layout/inline/line_breaker.h:308-310
// @ a9f50e52, :313-315 @ feb46ee8).
func (lb *LineBreaker) availableWidthToFit() float64 {
	return lb.availableWidth + layoutunit.Epsilon
}

// handleOverflowIfNeeded ends the line at an earlier opportunity when what is
// on it does not fit, unless only its trailing spaces do not
// (LineBreaker::HandleOverflowIfNeeded, core/layout/inline/
// line_breaker.cc:619-625 @ a9f50e52, :623-629 @ feb46ee8). It reports whether
// it did. Where the line has no opportunity to end at, it goes on in the state
// HandleOverflow leaves (overflowState).
func (lb *LineBreaker) handleOverflowIfNeeded(line *LineInfo) bool {
	if lb.mode != LineBreakerContent || lb.position <= lb.availableWidthToFit() {
		return false
	}
	if len(line.Results) == 0 {
		// "No break opportunities. Break at the earliest break opportunity"
		// (HandleOverflow, :4289-4294 @ a9f50e52, :4358-4363 @ feb46ee8).
		if lb.state == lineBreakContinue {
			lb.state = lineBreakOverflow
		}
		return false
	}
	if lb.endsAfterIndent(line) {
		return true
	}
	if line.spacesBeforeFloat > 0 || lb.state != lineBreakContinue {
		return false
	}
	if lb.rewindToFit(line, lb.position-lb.availableWidth) {
		return true
	}
	lb.state = lb.overflowState(line)
	return false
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
	known := &lb.known.indentOnly
	for ; !known.ended && known.end < len(line.Results); known.end++ {
		countLineWork(1)
		switch r := &line.Results[known.end]; r.Item.Type {
		case InlineItemFloat:
			known.hasFloat = known.hasFloat || r.PositionedFloat
		case InlineItemOpenTag, InlineItemCloseTag, InlineItemOutOfFlow:
		case InlineItemText:
			// U+3000 goes on the line only after a space that wraps.
			first, _ := utf8.DecodeRuneInString(lb.itemsData.TextContent[r.TextStart:r.TextEnd])
			if !lb.isEmptyResult(r) && !(text.IsBreakableSpace(first) && lb.isTrailableText(r, isBreakableSpaceOrOtherSeparator)) {
				known.ended = true
				return false
			}
		default:
			known.ended = true
			return false
		}
	}
	return !known.ended && known.hasFloat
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

// rewindToBreakOpportunity ends the line at its last break opportunity, after
// a result that can break after or inside a text result that can break
// again, moving the results after it to the next line. It reports false,
// changing nothing, when the line has no opportunity: what does not fit then
// overflows. The shortest break is the last resort where a float took the room
// of the spaces before it (break_before). Mirrors HandleOverflow's walk back
// (core/layout/inline/line_breaker.cc:4069-4160 @ a9f50e52, :4138-4229 @
// feb46ee8). A min-content line is over at any opportunity, however wide it is
// (BreakLine, :1014-1018 and :1047-1050 @ a9f50e52, :1029-1033 and :1062-1065 @
// feb46ee8).
func (lb *LineBreaker) rewindToBreakOpportunity(line *LineInfo) bool {
	widthToRewind := lb.position - lb.availableWidth
	breakBefore := 0
	noBreak := noBreakOpportunity{len(line.Results), lb.availableWidth, line.spacesBeforeFloat}
	searched := 0
	if known := lb.known.noBreak; known.availableWidth == noBreak.availableWidth && known.spacesBeforeFloat == noBreak.spacesBeforeFloat {
		searched = known.end
	}
	for i := len(line.Results); i > searched; i-- {
		if !closeTagTakesBreak(line, i-1) && lb.resultCanBreakAfter(line, i-1) {
			if lb.mode == LineBreakerMinContent || widthToRewind <= layoutunit.Epsilon {
				lb.rewindOverflow(line, i)
				return true
			}
			breakBefore = i
		}
		widthToRewind -= line.Results[i-1].advance()
		if lb.breakTextAtPreviousOpportunity(line, i-1, -widthToRewind) {
			return true
		}
	}
	if breakBefore > 0 {
		lb.rewindOverflow(line, breakBefore)
		return true
	}
	lb.known.noBreak = noBreak
	return false
}

// breakAfterLeadingFloats ends a line whose only opportunity is the one after
// the floats that start it, which the close tags after them carry on, where an
// inline box's edges make a line box of what is before it. It reports false,
// changing nothing, where there is none.
func (lb *LineBreaker) breakAfterLeadingFloats(line *LineInfo) bool {
	if lb.mode != LineBreakerContent {
		return false
	}
	i := 0
	if lb.canBreakAfterFirst(line, len(line.Results)) {
		for i = len(line.Results); !lb.resultCanBreakAfter(line, i-1); {
			i--
		}
	}
	if i == 0 && !lb.afterLeadingFloats || !slices.ContainsFunc(line.Results[:lb.trailableEnd(line, i)], func(r InlineItemResult) bool { return !lb.isEmptyResult(&r) }) {
		return false
	}
	lb.rewindOverflow(line, i)
	return true
}

// rewindToFit is rewindToBreakOpportunity where the results on the line are
// themselves too wide, by widthToRewind: an opportunity after the last one is
// no use, unless that is a ruby column, whose end is a result after it
// (closeTagTakesBreak), and the one to take leaves what fits. A close tag carries the
// opportunity of the result before it (HandleCloseTag, core/layout/inline/
// line_breaker.cc:4039-4045 @ a9f50e52, :4108-4114 @ feb46ee8).
func (lb *LineBreaker) rewindToFit(line *LineInfo, widthToRewind float64) bool {
	breakBefore := 0
	spacesOverflow := false
	for i := len(line.Results); i > 0; i-- {
		if (i < len(line.Results) || line.Results[i-1].RubyColumn != nil) && !closeTagTakesBreak(line, i-1) && lb.resultCanBreakAfter(line, i-1) {
			if widthToRewind <= 0 {
				lb.rewindOverflow(line, i)
				return true
			}
			breakBefore = i
		}
		r := &line.Results[i-1]
		hyphenatedSpaces := lb.isHyphenatedSpaces(r, isBreakableSpaceOrOtherSeparator)
		spacesOverflow = spacesOverflow || hyphenatedSpaces && widthToRewind > layoutunit.Epsilon
		widthToRewind -= r.advance()
		// Hyphenated spaces can break after the first, where they start within
		// the line (Hyphenate, platform/fonts/shaping/shaping_line_breaker.cc:
		// 142-170 @ a9f50e52, :145-175 @ feb46ee8).
		breaksInSpaces := hyphenatedSpaces && r.TextEnd-r.TextStart > 1 && widthToRewind <= layoutunit.Epsilon
		if breaksInSpaces && lb.hyphenatedSpacesOverflow(r, -widthToRewind) {
			if lb.isHyphenatedSpaces(r, text.IsBreakableSpace) {
				breakBefore = i
			}
			continue
		}
		if widthToRewind >= 0 {
			continue
		}
		if breaksInSpaces || lb.hangsSpacesWithin(r, -widthToRewind) || lb.isCollapsibleSpaceAndSeparators(r) ||
			!hyphenatedSpaces && r.Item.Type == InlineItemText && lb.isTrailableText(r, text.IsBreakableSpace) && lb.resultCanBreakAfter(line, i-1) {
			end := lb.trailingEnd(line, i)
			if end == len(line.Results) {
				return false
			}
			line.Width -= lb.rewind(line, end)
			return true
		}
		if lb.breakTextAtPreviousOpportunity(line, i-1, -widthToRewind) {
			return true
		}
	}
	if lb.breakAnywhereAfterOverflow(line) {
		return lb.rewindToFit(line, lb.position-lb.availableWidth)
	}
	line.spacesOverflow = line.spacesOverflow || spacesOverflow
	if breakBefore > 0 {
		lb.rewindOverflow(line, breakBefore)
		return true
	}
	return false
}

// breakAnywhereAfterOverflow makes text with overflow-wrap breakable at any
// character for the rest of the line, on which no opportunity leaves what
// fits. It reports false where that is so already, or the line has no such
// text. Blink breaks the line again from its start
// (LineBreaker::RetryAfterOverflow, core/layout/inline/line_breaker.cc:4249-4255
// and :4299-4320 @ a9f50e52, :4318-4324 and :4368-4389 @ feb46ee8), which ends
// where looking for an opportunity again does: all that is on it but the end
// fits.
func (lb *LineBreaker) breakAnywhereAfterOverflow(line *LineInfo) bool {
	if lb.overrideBreakAnywhere || !slices.ContainsFunc(line.Results, func(r InlineItemResult) bool {
		return r.Item.Type == InlineItemText && lb.autoWrapAfterItem(r.ItemIndex) && lb.lineBreakSettingsFor(r.Item.Style).resultBreakAnywhereIfOverflow
	}) {
		return false
	}
	// The phrases come first, and NextLine is told.
	if lb.breakAnywhereWaitsForPhrase() {
		return false
	}
	lb.overrideBreakAnywhere = true
	lb.known.reset()
	return true
}

// isHyphenatedSpaces reports whether r is a preserved space and more that is all
// isSpace, and is hyphenated.
func (lb *LineBreaker) isHyphenatedSpaces(r *InlineItemResult, isSpace func(rune) bool) bool {
	return r.Item.Type == InlineItemText && r.TextEnd > r.TextStart && cssPreservesWhitespace(r.Item.Style) &&
		text.IsBreakableSpace(rune(lb.itemsData.TextContent[r.TextStart])) &&
		lb.lineBreakSettingsFor(r.Item.Style).autoHyphenate && lb.isTrailableText(r, isSpace)
}

// hangsSpacesWithin reports whether r is text that ends in spaces and, broken
// again at the available width, ends before them: they hang.
func (lb *LineBreaker) hangsSpacesWithin(r *InlineItemResult, available float64) bool {
	if r.Item.Type != InlineItemText || !lb.autoWrapAfterItem(r.ItemIndex) || lb.lineBreakSettingsFor(r.Item.Style).breakSpace == text.BreakAfterEverySpace {
		return false
	}
	return lb.spacesPastWord(r, available) != ""
}

// spacesPastWord returns the spaces that end text result r, or "" unless what
// comes before them fits in available and is shorter than r.
func (lb *LineBreaker) spacesPastWord(r *InlineItemResult, available float64) string {
	content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
	word := strings.TrimRightFunc(content, isBreakableSpaceOrOtherSeparator)
	if word == "" || word == content || lb.measureResultText(r, word) > min(available, r.InlineSize-1) {
		return ""
	}
	return content[len(word):]
}

// rewindOverflow moves the results from newEnd on to the next line, except
// the trailable ones that come first: spaces, floats, close tags, and open
// tags closed again before anything else. Out-of-flow boxes, atomic inlines
// and ruby columns are not trailable (RewindOverflow and IsTrailableItemType,
// core/layout/inline/line_breaker.cc:4324-4420 and :226-231 @ a9f50e52;
// :4393-4489 and :227-232 @ feb46ee8).
func (lb *LineBreaker) rewindOverflow(line *LineInfo, newEnd int) {
	if end := lb.trailableEnd(line, newEnd); end < len(line.Results) {
		line.Width -= lb.rewind(line, end)
	}
}

// trailableEnd is where rewindOverflow ends the line.
func (lb *LineBreaker) trailableEnd(line *LineInfo, newEnd int) int {
	openTags := 0
	end := newEnd
loop:
	for ; end < len(line.Results); end++ {
		r := &line.Results[end]
		switch r.Item.Type {
		case InlineItemText:
			if !lb.isTrailableText(r, text.IsBreakableSpace) {
				if lb.isHyphenatedSpaces(r, isBreakableSpaceOrOtherSeparator) && (lb.lineBreakSettingsFor(r.Item.Style).breakAnywhereIfOverflow ||
					text.IsBreakableSpace(rune(lb.itemsData.TextContent[r.TextStart+1]))) {
					// U+3000 follows two spaces or more, or text that is not
					// measured until it is broken at any character: the line
					// goes on in its trailing spaces.
					return lb.trailingEnd(line, end)
				}
				break loop
			}
		case InlineItemOpenTag:
			if openTags == 0 {
				newEnd = end
			}
			openTags++
		case InlineItemCloseTag:
			openTags = max(openTags-1, 0)
		case InlineItemFloat:
		case InlineItemControl:
			if !lb.autoWrapAfterItem(r.ItemIndex) || lb.lineBreakSettingsFor(r.Item.Style).breakSpace == text.BreakAfterEverySpace {
				break loop
			}
		default:
			break loop
		}
	}
	if openTags > 0 {
		return newEnd
	}
	return end
}

// isTrailableText reports whether text result r wraps and is all isSpace, so
// that it can hang or collapse at the end of a line.
func (lb *LineBreaker) isTrailableText(r *InlineItemResult, isSpace func(rune) bool) bool {
	return lb.autoWrapAfterItem(r.ItemIndex) && lb.lineBreakSettingsFor(r.Item.Style).breakSpace != text.BreakAfterEverySpace &&
		strings.TrimLeftFunc(lb.itemsData.TextContent[r.TextStart:r.TextEnd], isSpace) == ""
}

// isCollapsibleSpaceAndSeparators reports whether text result r is only U+3000
// and collapsible spaces, ends in U+3000 and is not hyphenated: broken
// again, it ends the line where it is (HandleOverflow).
func (lb *LineBreaker) isCollapsibleSpaceAndSeparators(r *InlineItemResult) bool {
	content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
	return r.Item.Type == InlineItemText && strings.Contains(content, " ") && !strings.HasSuffix(content, " ") && !cssPreservesWhitespace(r.Item.Style) &&
		!lb.lineBreakSettingsFor(r.Item.Style).autoHyphenate && lb.isTrailableText(r, isBreakableSpaceOrOtherSeparator)
}

// trailingEnd returns the end of the results from start on that a line in its
// trailing spaces still takes: spaces that hang or collapse, U+3000 among them,
// tags and floats. It stops where LineBreakState::kTrailing does (BreakLine,
// core/layout/inline/line_breaker.cc:1009-1147 @ a9f50e52, :1024-1162 @
// feb46ee8).
func (lb *LineBreaker) trailingEnd(line *LineInfo, start int) int {
	end := start
	for ; end < len(line.Results); end++ {
		r := &line.Results[end]
		switch r.Item.Type {
		case InlineItemText:
			if !lb.isTrailableText(r, isBreakableSpaceOrOtherSeparator) {
				return end
			}
		default:
			if !isLineEdgeItem(r.Item.Type) {
				return end
			}
		}
	}
	return end
}

// breakTextAtPreviousOpportunity ends the line inside text result i, at its
// last break opportunity, when it has one: the results after it move to
// the next line and it keeps only the text before the opportunity. This is
// HandleOverflow re-breaking a text item that may break inside
// (inline/line_breaker.cc:4127-4160 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the text before the
// opportunity already fit, so the last opportunity is the one to take.
// available is the inline size there is for the result and what follows it.
func (lb *LineBreaker) breakTextAtPreviousOpportunity(line *LineInfo, i int, available float64) bool {
	countLineWork(1)
	r := &line.Results[i]
	if r.Item.Type != InlineItemText {
		return false
	}
	last, size := utf8.DecodeLastRuneInString(lb.itemsData.TextContent[:r.TextEnd])
	k := lb.lastBreakOpportunityAtOrBefore(r.TextEnd-size, r.TextStart)
	settings := lb.lineBreakSettingsFor(r.Item.Style)
	hangsSpaces := lb.mode == LineBreakerContent && settings.breakSpace != text.BreakAfterEverySpace
	if hangsSpaces {
		preserved := cssPreservesWhitespace(r.Item.Style)
		spaces := lb.spacesPastWord(r, available)
		allSpaces := !settings.autoHyphenate && line.spacesBeforeFloat <= i && lb.isTrailableText(r, isBreakableSpaceOrOtherSeparator)
		switch {
		case !settings.autoHyphenate && !text.IsBreakableSpace(last) &&
			(!preserved && spaces != "" && k > r.TextEnd-len(spaces) || preserved && spaces == "" && allSpaces && k > r.TextStart):
			// The spaces end in U+3000 and there is an opportunity before it:
			// the text gets shorter, by what is after the last one.
			hangsSpaces = false
		case spaces != "":
			// Broken again the text ends in the same spaces, which hang, and
			// so does the line (HandleOverflow, core/layout/inline/
			// line_breaker.cc:4131-4174 @ a9f50e52, :4200-4243 @ feb46ee8).
			// Text that does not wrap ends in them only where a float took
			// their room.
			if !lb.autoWrapAfterItem(r.ItemIndex) && line.spacesBeforeFloat <= i {
				return false
			}
			lb.endInTrailingSpaces(line, i)
			return true
		case allSpaces:
			// Nothing but spaces hangs whole, so it does not get shorter,
			// except a collapsible space with U+3000 after it.
			if !lb.isCollapsibleSpaceAndSeparators(r) {
				return false
			}
			lb.endInTrailingSpaces(line, i)
			return true
		}
	}
	hyphenated, hyphenWidth := lb.lastSoftHyphenThatFits(r, max(k, r.TextStart), r.TextEnd-size, available)
	if k <= r.TextStart && !hyphenated.isSoftHyph {
		return false
	}
	before := lb.position
	if i+1 < len(line.Results) {
		lb.rewind(line, i+1)
	}
	if hyphenated.isSoftHyph {
		k = hyphenated.byteOffset
	} else if hangsSpaces {
		// The text has to get shorter, so the width it is broken at is less
		// than its own (min_available_width,
		// core/layout/inline/line_breaker.cc:4131-4149 @ a9f50e52, :4200-4218 @
		// feb46ee8).
		available := min(lb.availableWidth-(lb.position-r.InlineSize), r.InlineSize-1)
		k = lb.lineEndInSpaces(r.Item, r.TextStart, k, available, settings)
	}
	lb.known.cut(i)
	lb.truncateTextResult(r, k)
	if hyphenated.isSoftHyph {
		r.HasHyphen, r.hyphenInlineSize = true, hyphenWidth
		r.InlineSize += hyphenWidth
		lb.position += hyphenWidth
	}
	lb.done = false
	line.IsLastLine = false
	line.Width -= before - lb.position
	return true
}

// lastSoftHyphenThatFits returns the last break point of text result r between
// from and to that follows a soft hyphen and leaves text that fits in
// available with the hyphen it shows, and the inline size of that hyphen. The
// break point is zero where there is none.
func (lb *LineBreaker) lastSoftHyphenThatFits(r *InlineItemResult, from, to int, available float64) (breakPoint, float64) {
	if from >= to || r.HasHyphen || !lb.autoWrapAfterItem(r.ItemIndex) || !lb.lineBreakSettingsFor(r.Item.Style).softHyphen {
		return breakPoint{}, 0
	}
	const hyphen = string(text.SoftHyphen)
	content := lb.itemsData.TextContent
	hyphenWidth := 0.0
	for {
		at := strings.LastIndex(content[from:to], hyphen)
		if at < 0 {
			return breakPoint{}, 0
		}
		if hyphenWidth == 0 {
			hyphenWidth = lb.measureResultText(r, "-")
		}
		end := from + at + len(hyphen)
		// The text gets shorter; its hyphen can take the room of what it lost
		// (available_width and available_width_with_hyphens in BreakText,
		// core/layout/inline/line_breaker.cc:1705-1720 @ a9f50e52, :1745-1761
		// @ feb46ee8).
		size := lb.measureResultText(r, content[r.TextStart:end])
		if size <= r.InlineSize-1 && size+hyphenWidth <= available {
			return breakPoint{byteOffset: end, isSoftHyph: true}, hyphenWidth
		}
		to = from + at
	}
}

// endInTrailingSpaces ends the line in the trailing spaces that result i starts.
func (lb *LineBreaker) endInTrailingSpaces(line *LineInfo, i int) {
	if end := lb.trailingEnd(line, i+1); end < len(line.Results) {
		line.Width -= lb.rewind(line, end)
	}
}

// truncateTextResult shortens text result r to end at offset end,
// re-measures it the way handleText measured it (soft hyphens stripped,
// letter- and word-spacing included), keeps the breaker's position in
// step, and resumes the next line at end.
func (lb *LineBreaker) truncateTextResult(r *InlineItemResult, end int) {
	w := lb.measureResultText(r, lb.itemsData.TextContent[r.TextStart:end])
	lb.position -= r.InlineSize - w
	r.TextEnd = end
	r.InlineSize = w
	lb.currentItemIndex = r.ItemIndex
	lb.currentTextOffset = end
}

// resultCanBreakAfter reports whether the line may break after result i, and
// sets CanBreakAfter of the results up to it, in order. Blink sets
// can_break_after (core/layout/inline/inline_item_result.h:165 @ feb46ee8 and
// @ a9f50e52) in the handler that appends each result. Here the results are
// still changed in place after they are appended (their ends, the start of the
// trailing spaces), so the flag of a result is set when it is first asked for,
// and while the line is being broken lb.known forgets it when that result or
// one before it changes (cut). finishLine asks for the last result of a line
// that is laid out, so each of its results has its flag.
func (lb *LineBreaker) resultCanBreakAfter(line *LineInfo, i int) bool {
	countLineWork(1)
	if i < 0 {
		// No result is before the first (handleText asks on a line that its
		// indent has filled): the answer is that of trailing spaces that start
		// there, canBreakAfterOf's first.
		return line.trailingSpacesStart == 0 && line.canBreakInTrailingSpaces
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
//   - the opportunity of a <wbr>: always (HandleControlItem, :2984 / :3018);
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
	if i+1 == line.trailingSpacesStart {
		return line.canBreakInTrailingSpaces
	}
	r := &line.Results[i]
	if r.ItemIndex <= lb.beforeLastControl && (r.Item.Type != InlineItemText || r.TextEnd == len(lb.itemsData.TextContent)) {
		// The end of the text is an opportunity, but comes only after the last
		// of the bidi controls there: the control has it
		// (HandleBidiControlItem, core/layout/inline/line_breaker.cc:3000-3041
		// @ a9f50e52, :3034-3081 @ feb46ee8), here with the item before it.
		if r.ItemIndex == lb.beforeLastControl {
			return lb.autoWrapAfterItem(r.ItemIndex)
		}
		if r.Item.Type == InlineItemText {
			return false
		}
	}
	if r.Item.bidiControlAfter && r.Item.bidiControlNext && (r.Item.Type != InlineItemText || r.TextEnd == r.Item.EndOffset) && lb.canBreakAtBidiControl(line, r, true) {
		return true
	}
	switch r.Item.Type {
	case InlineItemText:
		return r.TextEnd > r.TextStart && lb.startsAfterBreakOpportunity(r.TextEnd) &&
			(r.TextEnd < r.Item.EndOffset || !r.Item.bidiControlNext || lb.canBreakAtBidiControl(line, r, false))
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
			if strings.TrimLeftFunc(lineText, text.IsCollapsibleSpace) == "" {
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
		return r.Item.TextType == TextItemFlowControl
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
	// The iterator starts with the line.
	before := lastBreakContext(content[line.textStart():end])
	if strings.HasSuffix(before, string(text.SoftHyphen)) {
		return false
	}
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

// breakTextAtWord finds a break point within a text item.
// Returns true if the line should end.
func (lb *LineBreaker) breakTextAtWord(
	item *InlineItem,
	content string,
	textStart, textEnd int,
	fontSize float64,
	font *text.Font,
	features []textshape.FontFeature,
	line *LineInfo,
	remaining float64,
	settings lineBreakSettings,
) bool {
	// The text between the break opportunities of the item's style.
	firstOnly := lb.mode == LineBreakerMinContent && remaining <= 0
	words := lb.breakSegments(settings, textStart, textEnd, firstOnly)
	breakAnywhereIfOverflow := settings.breakAnywhereIfOverflow
	// The settings the text is broken again with once it would overflow
	// (Blink's override_break_anywhere_).
	breakAnywhere := settings
	breakAnywhere.breakType = text.LineBreakBreakCharacter

	// CSS 2.1 §16.4: letter-spacing. Use the ::first-line-merged style on the
	// first formatted line so spacing matches the breaking font (WI-1).
	measureStyle := lb.measuringStyle(item)
	letterSpacing := 0.0
	if measureStyle != nil {
		letterSpacing = measureStyle.GetLetterSpacing()
	}

	// Try to fit as many words as possible.
	fitted := 0
	usedWidth := 0.0

	// isContinuation is true when this item's first word continues a word
	// that started in a PRIOR item, i.e. there is NO break opportunity at
	// textStart (CSS Text/UAX#14): the break iterator over the shared
	// TextContent allows none there. Item/element boundaries
	// (e.g. adjacent unspaced <span>s) are invisible to break-opportunity
	// detection — mirroring Blink's break_iterator_ over one global
	// text_content_ rather than per-item independence (LOU-346).
	//
	// A continuation is force-included on overflow ONLY when the glued word
	// starts the line's own content (gluedRunStartsLine) — the unbreakable
	// word IS the line, so it overflows in place per CSS Text 3 §4.1,
	// exactly like the single-item unbreakable-first-word case below. When
	// the glued word starts MID-line (earlier break opportunities exist on
	// the line), its already-placed head moves to the next line as a unit:
	// endLineBeforeItem rewinds to the line's last break opportunity
	// (LOU-883). (Forcing inclusion here instead regressed
	// css-text-decor/text-emphasis-punctuation-1.html.)
	// Neither can the line break where its own text starts, after a ruby column
	// with an empty base: the iterator starts there (SetStartOffset, :550 @
	// a9f50e52, :557 @ feb46ee8).
	isContinuation := len(line.Results) > 0 && (textStart == line.textStart() || !lb.startsAfterBreakOpportunity(textStart))
	glueForcible := isContinuation && lb.gluedRunStartsLine(line, textStart) || line.continuesAtStart && lb.position == 0

	// If remaining space is effectively zero and the line already has content,
	// don't even try to fit the first word — end the line immediately.
	// This prevents a single-word text item from being force-added to an
	// already-full line (the fitted>0 guard only applies to subsequent words).
	// Keyed off placed CONTENT, not the results vector — a zero-width open
	// tag (e.g. the inside ::marker box's) must not end the line before the
	// line's first real content is even attempted, mirroring how Blink's one
	// global break_iterator_ is blind to item boundaries (LOU-358).
	// Exception: if this item's first word continues the word the line
	// STARTED with, there is no break opportunity anywhere on the line — the
	// word must stay regardless of overflow (CSS Text 3 §4.1), so fall
	// through to the word loop instead of ending the line.
	if remaining <= 0 && line.HasContent && !glueForcible {
		lb.endLineBeforeItem(line, isContinuation)
		return true
	}

	// CSS 2.1 §16.4: word-spacing adds extra space between words.
	wordSpacing := 0.0
	if measureStyle != nil {
		wordSpacing = measureStyle.GetWordSpacing()
	}

	orientation := lb.measurementOrientation(item.Style)

	// measureWord measures a word, stripping soft hyphens (zero-width).
	measureWord := func(word string) float64 {
		if strings.Contains(word, "\t") {
			return lb.measureTextWithTabs(item, lb.position+usedWidth, word, fontSize, font, features, letterSpacing, wordSpacing, orientation)
		}
		return measureTextContent(word, fontSize, font, features, letterSpacing, wordSpacing, orientation)
	}

	// Measure the visible hyphen character width (for soft-hyphen breaks).
	var hyphenWidth float64
	hasSoftHyphen := strings.Contains(content, string(text.SoftHyphen))
	if hasSoftHyphen && settings.softHyphen {
		hyphenWidth = measureRun(font, "-", fontSize, features, orientation)
	}

	// CSS Text 3 §5.2: hyphens:auto — find auto-hyphenation break points.
	// Only attempt when hyphens is "auto" and no soft hyphens are present.
	if settings.autoHyphenate && !hasSoftHyphen && remaining > 0 {
		if result := lb.tryAutoHyphenation(item, words, textStart, fontSize, font, features, line, remaining, letterSpacing, wordSpacing); result != nil {
			return *result
		}
	}

	// If hyphens:manual or hyphens:auto with soft hyphens present,
	// split at soft-hyphen positions as break opportunities.
	if hasSoftHyphen && settings.softHyphen {
		// After a soft hyphen the line can break before the text.
		glueForcible = glueForcible && !strings.HasSuffix(lb.itemsData.TextContent[:textStart], string(text.SoftHyphen))
		return lb.breakTextAtSoftHyphen(item, content, words, textStart, textEnd, fontSize, font, features, line, remaining, hyphenWidth, letterSpacing, wordSpacing, settings, isContinuation, glueForcible)
	}

	for i, word := range words {
		wordWidth := measureWord(word)
		if letterSpacing != 0 && i > 0 {
			wordWidth += letterSpacing
		}

		if i == 0 && usedWidth+wordWidth > remaining && measureWord(settings.withoutHangingSpaces(word)) > remaining && (!line.HasContent || glueForcible) && lb.breakAfterLeadingFloats(line) {
			return true
		}

		// If this is the first word of the line's CONTENT and it overflows,
		// and it may break anywhere then (overflow-wrap: break-word or
		// anywhere, word-break: break-word), break it at character
		// boundaries (kBreakCharacter on overflow — break_anywhere_if_overflow_,
		// line_breaker.cc:4596-4614 @ a9f50e52). Keyed off !line.HasContent,
		// not the results vector: a preceding zero-width open tag (the inside
		// ::marker box's, or any wrapper span's) must not suppress the break
		// (LOU-358).
		if fitted == 0 && !line.HasContent && usedWidth+wordWidth > remaining && breakAnywhereIfOverflow {
			return lb.breakTextAtCharacter(item, textStart, textEnd, fontSize, font, features, line, remaining, breakAnywhere)
		}

		// i==0 continuation case: this item's first word has no break
		// opportunity before it (isContinuation), so it cannot end the line
		// here even if it overflows — it must glue onto the word already on
		// the line, the same way an unbreakable first word on an empty line
		// is force-included below (CSS Text 3 §4.1). This composes across an
		// arbitrary run of adjacent unspaced items: each subsequent item's
		// isContinuation is independently re-derived from its own textStart.
		if i == 0 && glueForcible && usedWidth+wordWidth > remaining {
			// Under overflow-wrap:anywhere/break-word the glued word has
			// legal break opportunities INSIDE it, so force-including the
			// whole overflow is wrong — fill the remaining space at
			// character granularity instead, mirroring how Blink's
			// kBreakCharacter break type (core/layout/inline/
			// line_breaker.cc:4561 @ a9f50e52, :4630 @ feb46ee8) makes the
			// same global iterator yield per-character opportunities.
			// (word-break:break-all and min-content-mode anywhere never
			// reach this loop — handleText dispatches them to
			// breakTextAtCharacter earlier.) Spaces that hang fit, whatever
			// their width.
			if usedWidth+measureWord(settings.withoutHangingSpaces(word)) > remaining {
				if breakAnywhereIfOverflow {
					return lb.breakTextAtCharacter(item, textStart, textEnd, fontSize, font, features, line, remaining, breakAnywhere)
				}
				// Or text before it on the line does: the run may end
				// there.
				if lb.breakAnywhereAfterTextOverflow(line) {
					return lb.breakTextAtWord(item, content, textStart, textEnd, fontSize, font, features, line, remaining, settings)
				}
			}
			usedWidth += wordWidth
			fitted++
			if firstOnly {
				break
			}
			continue
		}

		if usedWidth+wordWidth > remaining && (fitted > 0 || line.HasContent) {
			// The spaces that end the line do not have to fit (CSS 2.1
			// §16.6.1: collapsible ones are removed; U+3000 hangs). If the
			// word fits without its trailing spaces, include it — it would
			// be the last word on the line. Of an item's words that are
			// only spaces just the first is included: it follows another
			// item's text; lineEndInSpaces settles the others.
			trimmed := settings.withoutHangingSpaces(word)
			if trimmed != word && (trimmed != "" || i == 0) {
				trimmedWidth := measureWord(trimmed)
				if letterSpacing != 0 && i > 0 {
					trimmedWidth += letterSpacing
				}
				if usedWidth+trimmedWidth <= remaining {
					// Fits without trailing whitespace — include it.
					usedWidth += wordWidth
					fitted++
					break // but line is full, stop fitting more words
				}
			}
			break
		}

		usedWidth += wordWidth
		fitted++

		if firstOnly {
			break
		}
	}

	if fitted == 0 {
		// Can't fit even the first word.
		if len(line.Results) == 0 {
			// The break-word/anywhere first-word-overflow case is handled by the
			// early dispatch above (before the word is force-fitted), so only the
			// non-breaking overflow-wrap:normal case reaches here: force the whole
			// word onto the empty line (it overflows, per CSS Text 3 §4.1).
			fitted = 1
			usedWidth = measureWord(words[0])
		} else {
			// End the line, retry this item on the next line.
			lb.endLineBeforeItem(line, isContinuation)
			return true
		}
	}

	// Compute the byte offset for the break point.
	fittedText := strings.Join(words[:fitted], "")
	breakOffset := textStart + len(fittedText)

	line.Results = append(line.Results, InlineItemResult{
		Item:       item,
		ItemIndex:  lb.currentItemIndex,
		TextStart:  textStart,
		TextEnd:    breakOffset,
		InlineSize: usedWidth,
	})
	line.HasContent = true
	lb.position += usedWidth
	line.Width = lb.position

	if fitted < len(words) {
		// More text remains — line is complete.
		lb.currentTextOffset = breakOffset
		return true
	}

	// All words fit.
	lb.currentTextOffset = textEnd
	return false
}

// breakTextAtSoftHyphen handles line breaking at soft hyphen (U+00AD) positions.
// CSS Text 3 §5.2: soft hyphens are break opportunities that display a visible
// hyphen when used as a break point.
func (lb *LineBreaker) breakTextAtSoftHyphen(
	item *InlineItem,
	content string,
	words []string,
	textStart, textEnd int,
	fontSize float64,
	font *text.Font,
	features []textshape.FontFeature,
	line *LineInfo,
	remaining float64,
	hyphenWidth float64,
	letterSpacing, wordSpacing float64,
	settings lineBreakSettings,
	isContinuation, glueForcible bool,
) bool {
	orientation := lb.measurementOrientation(item.Style)

	// The break points: the break opportunities inside the text, which is
	// where words, its segments, meet. One after a soft hyphen shows a
	// hyphen when taken.
	var breaks []breakPoint
	offset := 0
	for i, word := range words {
		offset += len(word)
		isSoftHyph := settings.endsInSoftHyphen(word)
		// The end of the text is a break point only for the hyphen it
		// shows there: whether the line may break after other text is the
		// next item's question.
		if i < len(words)-1 || isSoftHyph {
			// The hyphen of a soft hyphen that spaces follow is before them.
			isSoftHyph = isSoftHyph || settings.endsInSoftHyphen(settings.withoutBreakableSpaces(word))
			breaks = append(breaks, breakPoint{byteOffset: offset, isSoftHyph: isSoftHyph})
		}
	}

	// Try each break point, finding the last one that fits.
	bestBreak := -1
	bestIsShy := false
	bestWidth := 0.0

	for _, bp := range breaks {
		segment := content[:bp.byteOffset]
		segWidth := measureTextContent(segment, fontSize, font, features, letterSpacing, wordSpacing, orientation)

		// The spaces that end the line hang: the text before them is what
		// has to fit.
		totalWidth := segWidth
		if trimmed := settings.withoutHangingSpaces(segment); len(trimmed) < len(segment) {
			totalWidth = measureTextContent(trimmed, fontSize, font, features, letterSpacing, wordSpacing, orientation)
		}
		if bp.isSoftHyph {
			totalWidth += hyphenWidth
		}

		if totalWidth <= remaining {
			bestBreak = bp.byteOffset
			bestIsShy = bp.isSoftHyph
			bestWidth = segWidth
		} else {
			// Past remaining — stop searching.
			break
		}
	}

	if bestBreak <= 0 {
		// No break point fits.
		if !line.HasContent || glueForcible {
			if lb.breakAfterLeadingFloats(line) {
				return true
			}
			if settings.breakAnywhereIfOverflow {
				settings.breakType = text.LineBreakBreakCharacter
				return lb.breakTextAtCharacter(item, textStart, textEnd, fontSize, font, features, line, remaining, settings)
			}
			if glueForcible && lb.breakAnywhereAfterTextOverflow(line) {
				return lb.breakTextAtWord(item, content, textStart, textEnd, fontSize, font, features, line, remaining, settings)
			}
			// Force content onto the line — use the first break point.
			if len(breaks) > 0 {
				bp := breaks[0]
				if bp.isSoftHyph && lb.mode == LineBreakerContent && lb.softHyphenEndsText(textStart+bp.byteOffset) {
					return lb.addWholeText(item, line, textStart, textEnd,
						measureTextContent(content, fontSize, font, features, letterSpacing, wordSpacing, orientation))
				}
				if !bp.isSoftHyph {
					hyphenWidth = 0
				}
				totalWidth := measureTextContent(content[:bp.byteOffset], fontSize, font, features, letterSpacing, wordSpacing, orientation) + hyphenWidth
				line.Results = append(line.Results, InlineItemResult{
					Item:             item,
					ItemIndex:        lb.currentItemIndex,
					TextStart:        textStart,
					TextEnd:          textStart + bp.byteOffset,
					InlineSize:       totalWidth,
					HasHyphen:        bp.isSoftHyph,
					hyphenInlineSize: hyphenWidth,
				})
				line.HasContent = true
				lb.position += totalWidth
				line.Width = lb.position
				lb.currentTextOffset = textStart + bp.byteOffset
				return true
			}
			// No break points at all — force entire content.
			fullWidth := measureTextContent(content, fontSize, font, features, letterSpacing, wordSpacing, orientation)
			return lb.addWholeText(item, line, textStart, textEnd, fullWidth)
		}
		lb.endLineBeforeItem(line, isContinuation)
		return true
	}

	// Break at bestBreak.
	if !bestIsShy {
		hyphenWidth = 0
	}
	totalWidth := bestWidth + hyphenWidth

	line.Results = append(line.Results, InlineItemResult{
		Item:             item,
		ItemIndex:        lb.currentItemIndex,
		TextStart:        textStart,
		TextEnd:          textStart + bestBreak,
		InlineSize:       totalWidth,
		HasHyphen:        bestIsShy,
		hyphenInlineSize: hyphenWidth,
	})
	line.HasContent = true
	lb.position += totalWidth
	line.Width = lb.position
	lb.currentTextOffset = textStart + bestBreak
	// More text remains, or a soft hyphen ends the text: the line ends.
	return true
}

// softHyphenEndsText reports whether the block or a forced break follows the
// soft hyphen before offset: the line does not end at it, and shows no hyphen
// (BreakLine and HandleForcedLineBreak, core/layout/inline/line_breaker.cc:
// 1035-1037 and :2933-2935 @ a9f50e52, :1050-1052 and :2969-2971 @ feb46ee8).
// Only more soft hyphens, then spaces, can stand between them; the spaces can
// be before offset. A ruby column with ruby-text is content too, though it can
// be empty.
func (lb *LineBreaker) softHyphenEndsText(offset int) bool {
	content := lb.itemsData.TextContent
	isSpace := func(r rune) bool { return r != '\n' && text.IsBreakableSpace(r) }
	hyphenEnd := len(strings.TrimRightFunc(content[:offset], isSpace))
	after := strings.TrimLeft(content[hyphenEnd:], string(text.SoftHyphen))
	after = strings.TrimLeftFunc(after, isSpace)
	if after != "" && after[0] != '\n' {
		return false
	}
	end := len(content) - len(after)
	items := lb.itemsData.Items
	for i := sort.Search(len(items), func(j int) bool { return items[j].StartOffset >= offset }); i < len(items) && items[i].StartOffset <= end; i++ {
		if lb.itemsData.opensAnnotatedColumn(i) {
			return false
		}
	}
	return true
}

// breakPoint is a candidate line break position within text.
type breakPoint struct {
	byteOffset int  // offset in content where to break
	isSoftHyph bool // true if this break is at a soft hyphen
}

// tryAutoHyphenation attempts heuristic hyphenation for English text.
// CSS Text 3 §5.2: hyphens:auto — the UA may hyphenate words automatically.
// Returns nil if no auto-hyphenation was applied (caller should continue
// with normal word breaking), or a pointer to a bool result.
func (lb *LineBreaker) tryAutoHyphenation(
	item *InlineItem,
	words []string,
	textStart int,
	fontSize float64,
	font *text.Font,
	features []textshape.FontFeature,
	line *LineInfo,
	remaining float64,
	letterSpacing, wordSpacing float64,
) *bool {
	orientation := lb.measurementOrientation(item.Style)

	// Measure the visible hyphen.
	hyphenWidth := measureRun(font, "-", fontSize, features, orientation)

	// Try to hyphenate the word (a segment between break opportunities)
	// that doesn't fit.
	// Measure words to find which one overflows.
	usedWidth := 0.0
	fittedWords := 0
	overflowIdx := -1
	for i, word := range words {
		w := measureRun(font, word, fontSize, features, orientation)
		if letterSpacing != 0 {
			rc := runeLen(word)
			if rc > 1 {
				w += letterSpacing * float64(rc-1)
			}
			if i > 0 {
				w += letterSpacing
			}
		}
		if wordSpacing != 0 {
			w += wordSpacing * float64(strings.Count(word, " "))
		}
		if usedWidth+w > remaining {
			overflowIdx = i
			break
		}
		usedWidth += w
		fittedWords++
	}

	if overflowIdx < 0 {
		return nil // everything fits, no hyphenation needed
	}

	// Try to hyphenate the overflowing word.
	word := words[overflowIdx]
	// Strip trailing whitespace for hyphenation analysis.
	cleanWord := strings.TrimRightFunc(word, isBreakableSpaceOrOtherSeparator)
	hyphPoints := findAutoHyphenPoints(cleanWord)
	if len(hyphPoints) == 0 {
		return nil // no hyphenation points found
	}

	// Remaining space for the overflowing word.
	wordRemaining := remaining - usedWidth

	// Try each hyphenation point (they are rune offsets into cleanWord).
	bestRuneOffset := -1
	bestWidth := 0.0
	runes := []rune(cleanWord)
	for _, runeOff := range hyphPoints {
		prefix := string(runes[:runeOff])
		prefixWidth := measureRun(font, prefix, fontSize, features, orientation)
		if letterSpacing != 0 {
			rc := utf8.RuneCountInString(prefix)
			if rc > 1 {
				prefixWidth += letterSpacing * float64(rc-1)
			}
			if overflowIdx > 0 {
				prefixWidth += letterSpacing
			}
		}
		totalWidth := prefixWidth + hyphenWidth
		if totalWidth <= wordRemaining {
			bestRuneOffset = runeOff
			bestWidth = prefixWidth
		} else {
			break
		}
	}

	if bestRuneOffset < 0 {
		return nil // no hyphenation point fits
	}

	// Build the break: all fitted words + prefix of the overflowing word.
	prefix := string(runes[:bestRuneOffset])
	prefixBytes := len(prefix)

	// Compute byte offset of the break in content.
	var bytesBefore int
	for i := 0; i < overflowIdx; i++ {
		bytesBefore += len(words[i])
	}
	breakOffset := textStart + bytesBefore + prefixBytes
	totalInlineSize := usedWidth + bestWidth + hyphenWidth

	result := true
	line.Results = append(line.Results, InlineItemResult{
		Item:             item,
		ItemIndex:        lb.currentItemIndex,
		TextStart:        textStart,
		TextEnd:          breakOffset,
		InlineSize:       totalInlineSize,
		HasHyphen:        true,
		hyphenInlineSize: hyphenWidth,
	})
	lb.position += totalInlineSize
	line.Width = lb.position
	lb.currentTextOffset = breakOffset
	return &result
}

// findAutoHyphenPoints returns rune offsets where a word may be hyphenated.
// Uses simple English heuristics: common suffixes and double-consonant splits.
// Minimum 2 chars before break, 3 chars after.
func findAutoHyphenPoints(word string) []int {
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

	// Sort points.
	for i := 1; i < len(points); i++ {
		key := points[i]
		j := i - 1
		for j >= 0 && points[j] > key {
			points[j+1] = points[j]
			j--
		}
		points[j+1] = key
	}

	return points
}

// endLineBeforeText ends a line that has content before the text at
// textStart, which breaks with settings and does not fit after that
// content. Breaking at every character, or with an opportunity before the
// text, the line ends before it; else it ends at its last opportunity, as
// in breakTextAtWord. It reports false, leaving the line as it is, when the
// text continues a glued run that starts the line and no text of the run
// breaks anywhere then (breakAnywhereAfterTextOverflow): that overflows on it.
func (lb *LineBreaker) endLineBeforeText(line *LineInfo, textStart int, settings lineBreakSettings) bool {
	isContinuation := settings.breakType != text.LineBreakBreakCharacter && !lb.startsAfterBreakOpportunity(textStart)
	if isContinuation && lb.gluedRunStartsLine(line, textStart) {
		if lb.breakAnywhereAfterTextOverflow(line) {
			return lb.endLineBeforeText(line, textStart, settings)
		}
		return false
	}
	lb.endLineBeforeItem(line, isContinuation)
	return true
}

// breakAnywhereAfterTextOverflow is breakAnywhereAfterOverflow for text that
// does not fit and continues a glued run that starts the line: the run has no
// opportunity that leaves what fits, but text of the line may break anywhere
// then, for which HandleOverflow breaks the line again (core/layout/inline/
// line_breaker.cc:4249-4255 @ a9f50e52, :4318-4324 @ feb46ee8). Where it
// reports true the caller breaks the text again: the run may no longer be
// glued.
//
// louis14 stand-in: Blink keeps break_anywhere_if_overflow on every result, of
// the style current where the result was added (AddItem, :591 @ a9f50e52, :595
// @ feb46ee8), and HandleOverflow takes it from the current style and from
// each result it walks back over (:4088 and :4093 @ a9f50e52, :4157 and :4162
// @ feb46ee8). breakAnywhereAfterOverflow asks the styles of the text results
// of the line that wrap instead. A line where only a tag or a box has the flag
// is broken again by Blink alone, which should give the same line: only text
// of such a style breaks at any character then (SetCurrentStyle, :4607-4614 @
// a9f50e52, :4676-4683 @ feb46ee8).
//
// Only while the line looks for items that fit: for text that does not break
// anywhere itself, Blink calls HandleOverflow in that state alone, and adds
// the text up to its first opportunity once the line has overflowed
// (HandleText, :1459-1472 @ a9f50e52, :1495-1508 @ feb46ee8). In min-content
// there is nothing to break again: the text breaks anywhere from the start
// (SetCurrentStyle, :4610-4613 @ a9f50e52, :4679-4682 @ feb46ee8).
func (lb *LineBreaker) breakAnywhereAfterTextOverflow(line *LineInfo) bool {
	return lb.mode == LineBreakerContent && lb.state == lineBreakContinue && lb.breakAnywhereAfterOverflow(line)
}

// breakTextAtCharacter fills the line with text broken at the opportunities
// of settings, whose break type is text.LineBreakBreakAll (word-break:
// break-all, between letters but not where UAX #14 prohibits, as before a
// full stop) or text.LineBreakBreakCharacter (line-break: anywhere, and
// overflow-wrap: anywhere or break-word once the line would overflow: at
// every grapheme cluster boundary). Returns true if the line should end.
func (lb *LineBreaker) breakTextAtCharacter(
	item *InlineItem,
	textStart, textEnd int,
	fontSize float64,
	font *text.Font,
	features []textshape.FontFeature,
	line *LineInfo,
	remaining float64,
	settings lineBreakSettings,
) bool {
	// If remaining space is effectively zero and the line already has placed
	// CONTENT, end the line immediately. Keyed off line.HasContent — matching
	// breakTextAtWord's guards — so a zero-width marker/span open tag in
	// line.Results does not end the line before its first real content
	// (in-tree callers never reach here with remaining<=0 and an open tag,
	// but the keying must not drift from the placed-content model).
	if remaining <= 0 && line.HasContent && lb.endLineBeforeText(line, textStart, settings) {
		return true
	}

	// Taken after endLineBeforeText, which sets the shared iterator for
	// other text.
	it := lb.breakIterator(settings)
	content := lb.itemsData.TextContent

	// Use the ::first-line-merged style on the first formatted line so spacing
	// matches the breaking font (WI-1).
	letterSpacing := 0.0
	if measureStyle := lb.measuringStyle(item); measureStyle != nil {
		letterSpacing = measureStyle.GetLetterSpacing()
	}

	orientation := lb.measurementOrientation(item.Style)

	// Fit as many segments, the text between two break opportunities, as
	// possible within the remaining width. The first goes on the line even
	// when it overflows; sizing to min-content, the line ends after it.
	fitted := 0
	usedWidth := 0.0
	measureSegment := func(segment string) float64 {
		if strings.Contains(segment, "\t") {
			return lb.measureTextWithTabs(item, lb.position+usedWidth, segment, fontSize, font, features, letterSpacing, 0, orientation)
		}
		width := measureRun(font, segment, fontSize, features, orientation)
		if letterSpacing != 0 {
			// Between characters, not before the first of the text.
			width += letterSpacing * float64(runeLen(segment)-1)
			if fitted > 0 {
				width += letterSpacing
			}
		}
		return width
	}
	breakOffset := textStart
	for breakOffset < textEnd {
		end := lb.nextBreakOpportunity(it, settings, breakOffset, textEnd)
		segment := content[breakOffset:end]
		width := measureSegment(segment)

		// The spaces that end the line hang: the text before them is what
		// has to fit.
		fits := usedWidth+width <= remaining
		if !fits {
			if trimmed := settings.withoutHangingSpaces(segment); trimmed != segment {
				first, size := utf8.DecodeRuneInString(segment)
				if trimmed == "" {
					// All spaces: the first is the text (lineEndInSpaces).
					trimmed = segment[:size]
				}
				// A space that starts the text hangs whole, however little
				// room there is (has_trailing_spaces, platform/fonts/shaping/
				// shaping_line_breaker.cc:434-446 @ a9f50e52, :454-466 @ feb46ee8).
				fits = usedWidth+measureSegment(trimmed) <= remaining ||
					fitted == 0 && len(trimmed) == size && text.IsBreakableSpace(first)
			}
		}
		if !fits {
			if fitted > 0 {
				break
			}
			if line.HasContent {
				// The first segment does not fit after what is on the
				// line.
				if lb.endLineBeforeText(line, textStart, settings) {
					return true
				}
				it = lb.breakIterator(settings)
			}
		}

		usedWidth += width
		fitted++
		breakOffset = end

		if lb.mode == LineBreakerMinContent && remaining <= 0 {
			break
		}
	}

	// A word sized to min-content has the hyphen it shows.
	hyphenWidth := 0.0
	if lb.mode == LineBreakerMinContent && settings.endsInSoftHyphen(settings.withoutBreakableSpaces(content[textStart:breakOffset])) &&
		(breakOffset < textEnd || lb.canBreakAfterMinContentWord(settings, textEnd)) {
		hyphenWidth = lb.measureItemText(item, "-")
		usedWidth += hyphenWidth
	}
	line.Results = append(line.Results, InlineItemResult{
		Item:             item,
		ItemIndex:        lb.currentItemIndex,
		TextStart:        textStart,
		TextEnd:          breakOffset,
		InlineSize:       usedWidth,
		HasHyphen:        hyphenWidth > 0,
		hyphenInlineSize: hyphenWidth,
	})
	line.HasContent = true
	lb.position += usedWidth
	line.Width = lb.position

	if breakOffset < textEnd {
		// More text remains — line is complete.
		lb.currentTextOffset = breakOffset
		return true
	}

	// All of it fit.
	lb.currentTextOffset = textEnd
	return false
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
		line.HasForcedBreak = true
		lb.finishLine(line)
		return
	}
	line.Results = append(line.Results, InlineItemResult{
		Item:      item,
		ItemIndex: lb.currentItemIndex,
		TextStart: item.StartOffset,
		TextEnd:   item.EndOffset,
	})
	line.IsBlockInInline = true
	line.HasForcedBreak = true
	lb.currentItemIndex++
	lb.currentTextOffset = item.EndOffset
	if lb.currentItemIndex >= len(lb.itemsData.Items) {
		lb.done = true
		line.IsLastLine = true
	}
}

// handleControl handles control characters (forced line breaks).
func (lb *LineBreaker) handleControl(item *InlineItem, line *LineInfo) {
	// A <br> that needs clearance past a float continuing in the next
	// fragmentainer cannot be placed in this one. End the line before it
	// when anything precedes it, so that content is placed here; the BR
	// then gets a line of its own, which the inline layout breaks before
	// until the floats end. Mirrors Blink's LineBreaker::
	// HandleForcedLineBreak (inline/line_breaker.cc:2866-2903 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if len(line.Results) > 0 && brNeedsClearancePastFragmentainer(lb.space, item) {
		return
	}
	line.HasForcedBreak = true
	// The control item is a line item of its own (computeLineMetricsEx adds
	// it to the box it sits in, without metrics: the box's strut gives a
	// blank line its height, CSS 2.1 §10.8), and the trailing-space and
	// out-of-flow-only checks read it.
	line.Results = append(line.Results, InlineItemResult{
		Item:      item,
		ItemIndex: lb.currentItemIndex,
		TextStart: item.StartOffset,
		TextEnd:   item.EndOffset,
	})
	lb.currentItemIndex++
	lb.currentTextOffset = item.EndOffset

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
	wasPastStart := lb.position > 0
	// "Negative margins on open tags may bring the position back. Update
	// |state_| if that happens" (HandleOpenTag, core/layout/inline/
	// line_breaker.cc:3955-3964 @ a9f50e52, :4024-4033 @ feb46ee8).
	if available := lb.availableWidthToFit(); startEdge < 0 && lb.state == lineBreakTrailing && lb.position > available && lb.position+startEdge <= available {
		lb.state = lineBreakContinue
	}
	lb.position += startEdge
	if lb.mode == LineBreakerMinContent && wasPastStart && lb.position <= 0 {
		line.continuesAtStart = true
	}
	// The line's width follows the position, as for a close tag: an open
	// tag that ends a line (before a forced break, where
	// RewindTrailingOpenTags is skipped, inline/line_breaker.cc:2563-2568
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) keeps its start edge on
	// the line. A negative margin takes from it, also to below 0, which counts
	// when the line is aligned (ComputeLineLocation, :1149-1155 @ a9f50e52,
	// :1164-1170 @ feb46ee8; LineInfo::WidthForAlignment, inline/line_info.h:
	// 157-159 @ feb46ee8).
	line.Width = lb.position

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

	// The line's width follows the position, as for an open tag: a negative
	// end margin on a wrapper takes from the line's max-content size too.
	line.Width = lb.position

	line.Results = append(line.Results, InlineItemResult{
		Item:       item,
		ItemIndex:  lb.currentItemIndex,
		InlineSize: endEdge,
		Margins:    margins,
	})
}

// handleAtomicInline lays out an atomic inline element (inline-block, replaced).
// Returns true if the line should end.
func (lb *LineBreaker) handleAtomicInline(item *InlineItem, line *LineInfo) bool {
	// Resolve margins for the atomic inline.
	margins := LogicalEdges{}
	if item.Style != nil {
		margins = ResolveMargins(item.Style, lb.space.WritingDirection, lb.percentageMarginBase())
	}

	var inlineSize float64
	var result *LayoutResult

	childWDM := NewWritingDirectionMode(item.Style)

	if lb.handleOverflowIfNeeded(line) {
		return true
	}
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
		childSpace := csb.Build()

		result = layoutElement(lb.ctx, item.LayoutNode, childSpace)
		childLogical := NewLogicalFragment(lb.space.WritingDirection, result.Fragment)
		inlineSize = childLogical.InlineSize()
	}

	// Total inline size including margins.
	totalInlineSize := margins.InlineStart + inlineSize + margins.InlineEnd

	// Check if it fits.
	remaining := lb.availableWidth - lb.position
	// Break before the atom if it doesn't fit AND the line already has content.
	// In LineBreakerContent mode: normal wrap.
	// In LineBreakerMinContent mode: break at every opportunity so each atom
	// contributes independently to the min-content width.
	// In LineBreakerMaxContent mode: never break (place everything on one line).
	overflows := totalInlineSize > remaining && !(lb.mode == LineBreakerContent && lb.fitsAfterCloseTags(totalInlineSize))
	if overflows && line.HasContent && lb.mode != LineBreakerMaxContent {
		// Doesn't fit and line has content — end the line before it where
		// the line wraps there (an atomic inline has an opportunity before
		// it unless the style does not wrap, ComputeCanBreakAfter with
		// auto_wrap_ @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An
		// inside marker trailing the line must wrap with the atomic (same
		// no-break contract as the text path in breakTextAtWord).
		//
		// Where a bidi control comes between, the text before it ends at the
		// control, not at the atomic (TryGetAtomicInlineItemAfter,
		// line_breaker.cc:1278-1301 @ a9f50e52, :1314-1337 @ feb46ee8): the
		// opportunities on the line decide.
		before := lb.itemIndexAt(item.StartOffset - 1)
		atControl := before >= 0 && lb.itemsData.Items[before].bidiControlNext
		if !atControl && lb.autoWrapsAt(item.StartOffset) {
			lb.endLineBeforeItem(line, false)
			return true
		}
		// Otherwise at the line's last opportunity, else it overflows.
		if lb.rewindToBreakOpportunity(line) {
			return true
		}
	}

	if overflows && !line.HasContent && lb.breakAfterLeadingFloats(line) {
		return true
	}

	// Add inline-start margin.
	lb.position += margins.InlineStart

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
	lb.position += inlineSize

	// Add inline-end margin.
	lb.position += margins.InlineEnd
	line.Width = lb.position
	lb.currentTextOffset = item.EndOffset
	return false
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
	fits := lb.position <= lb.availableWidth
	lb.availableWidth = lb.floatContext.available()
	if fits && lb.position > lb.availableWidth && lb.wrapsBeforeLast(line) {
		line.spacesBeforeFloat = len(line.Results)
	}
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
// 116-151 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (lb *LineBreaker) isEmptyResult(r *InlineItemResult) bool {
	countLineWork(1)
	switch r.Item.Type {
	case InlineItemFloat, InlineItemOutOfFlow:
		return true
	case InlineItemText:
		return isCSSWhitespaceOnly(lb.itemsData.TextContent[r.TextStart:r.TextEnd]) && !cssPreservesWhitespace(r.Item.Style)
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
			if item.Type != InlineItemText || lb.currentTextOffset <= item.StartOffset {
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

// wrapsBeforeLast reports whether the style of the text before the line's
// last result, a float, wraps.
func (lb *LineBreaker) wrapsBeforeLast(line *LineInfo) bool {
	for i := len(line.Results) - 2; i >= 0; i-- {
		if r := &line.Results[i]; r.Item.Type == InlineItemText {
			return lb.autoWrapAfterItem(r.ItemIndex)
		}
	}
	return false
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
		if r.Item.Type != InlineItemText || r.TextEnd <= r.TextStart {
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

// isNonVisibleInlineItem reports whether an item type represents a non-visible
// inline boundary (structural tag, float, OOF, or control) that should be
// skipped when scanning for text to strip leading or trailing collapsible whitespace.
func isNonVisibleInlineItem(t InlineItemType) bool {
	return t == InlineItemOpenTag || t == InlineItemCloseTag ||
		t == InlineItemFloat || t == InlineItemOutOfFlow ||
		t == InlineItemControl
}

// removeTrailingCollapsibleSpace trims the collapsible white space that ends
// line, and reports whether it found the result that ends the line's text
// (false: every result was passed over, so a line that holds this one goes
// on looking before it).
//
// Floats, out-of-flow boxes and open/close tags are passed over. A text
// result trimmed to empty is too, so that "A " before a space-only text
// between two floats loses its space as well.
//
// A ruby column is searched through its base line, and takes its inline
// size again from the trimmed base and its annotations. Mirrors
// ComputeTrailingCollapsibleSpaceHelper's ruby-column branch and
// RemoveTrailingCollapsibleSpace's ancestor_ruby_columns loop
// (inline/line_breaker.cc:2674-2686, :2592-2610 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (lb *LineBreaker) removeTrailingCollapsibleSpace(line *LineInfo) bool {
	for i := len(line.Results) - 1; i >= 0; i-- {
		r := &line.Results[i]
		if r.RubyColumn != nil {
			base := r.RubyColumn.BaseLine
			found := lb.removeTrailingCollapsibleSpace(base)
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
		if r.Item.Type == InlineItemText {
			if r.TextEnd == r.TextStart {
				if i+1 == line.trailingSpacesStart {
					return true // Spaces that hang (addMinContentTrailingSpaces).
				}
				continue
			}
			if cssPreservesWhitespace(r.Item.Style) || lb.hangingSpacesStayWhole(r) {
				return true
			}
			if lb.endsInPreservedRun(line, i) {
				return true
			}
			content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
			trimmed := strings.TrimRightFunc(content, text.IsCollapsibleSpace)
			if len(trimmed) < len(content) && r.Item.Style != nil {
				lb.trimResultText(line, i, r.TextStart, r.TextStart+len(trimmed))
				if len(trimmed) == 0 {
					continue // trimmed to empty — keep scanning for more trailing space
				}
			}
			return true
		}
		if !isNonVisibleInlineItem(r.Item.Type) {
			return true // Atomic inline or other content — stop searching.
		}
	}
	return false
}

// hangingSpacesStayWhole reports whether r is spaces that hang
// (handleTrailingSpaces) and that the end of the line leaves as they are, a
// collapsible space that ends them too. HandleTrailingSpaces leaves kPreserved
// after them, and ComputeTrailingCollapsibleSpace then finds nothing to remove
// (core/layout/inline/line_breaker.cc:2514-2515 and :2651-2657 @ a9f50e52,
// :2549-2550 and :2687-2693 @ feb46ee8). The exception is a line that is done
// at text that collapses, right after the space that ends the spaces and their
// item: that sets kCollapsible (:2449-2455 @ a9f50e52, :2484-2490 @ feb46ee8),
// and the space is removed. trailing_whitespace_ is not kept, so the items
// after r tell: only tags and empty text are passed on the way to that text,
// as they are by a line in its trailing items.
func (lb *LineBreaker) hangingSpacesStayWhole(r *InlineItemResult) bool {
	if !r.hasOnlyPreWrapTrailingSpaces {
		return false
	}
	items := lb.itemsData.Items
	if r.TextEnd < r.Item.EndOffset || r.ItemIndex >= len(items) || items[r.ItemIndex] != r.Item {
		return true
	}
	for i := r.ItemIndex + 1; i < len(items); i++ {
		switch next := items[i]; {
		case next.Type == InlineItemOpenTag, next.Type == InlineItemCloseTag,
			next.Type == InlineItemText && next.EndOffset == next.StartOffset:
		case next.Type == InlineItemText && next.StartOffset == r.TextEnd && !cssPreservesWhitespace(next.Style) && lb.autoWrapAfterItem(i):
			first, _ := utf8.DecodeRuneInString(lb.itemsData.TextContent[next.StartOffset:next.EndOffset])
			return first == ' ' || text.IsOtherSpaceSeparator(first)
		default:
			return true
		}
	}
	return true
}

// trimResultText narrows text result i of line to the text from start to end,
// measured in the font handleText measured the result in.
func (lb *LineBreaker) trimResultText(line *LineInfo, i, start, end int) {
	r := &line.Results[i]
	size := lb.measureResultText(r, lb.itemsData.TextContent[start:end]) + r.hyphenInlineSize
	line.Width -= r.InlineSize - size
	r.TextStart, r.TextEnd, r.InlineSize = start, end, size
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
	// on, of the line as it was broken: removing the spaces at its ends
	// changes that of their text only (trimResultText). A line that only
	// sizes its block, or a ruby column, is not read after this: its breaker
	// asked for the flags it needed as it went (canBreakAfterLast).
	if lb.mode == LineBreakerContent {
		lb.resultCanBreakAfter(line, len(line.Results)-1)
	}

	// CSS 2.1 §16.6.1: strip leading collapsible whitespace at the start of the line.
	// Skip past floats, CloseTags, OpenTags, and OOF items to find the first actual
	// text — a line that begins with a float still strips leading whitespace from
	// the text that follows it (e.g., " B" after a float:right on a new column).
	// Skipped for white-space: pre / pre-wrap which preserve all whitespace.
	for i := 0; i < len(line.Results); i++ {
		r := &line.Results[i]
		if r.Item.Type == InlineItemText {
			if cssPreservesWhitespace(r.Item.Style) {
				break
			}
			content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
			trimmed := strings.TrimLeftFunc(content, text.IsCollapsibleSpace)
			if len(trimmed) < len(content) && r.Item.Style != nil {
				lb.trimResultText(line, i, r.TextEnd-len(trimmed), r.TextEnd)
			}
			break
		}
		if isNonVisibleInlineItem(r.Item.Type) {
			continue
		}
		break
	}

	if lb.mode == LineBreakerContent {
		line.overflowBreakTypeItem, line.HasOverflow = lb.overflows(line)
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
		hangs, _ = lb.hasTrailingSpaces(line)
		width := line.Width
		lb.removeTrailingCollapsibleSpace(line)
		if hangs || line.Width != width {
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

// overflows reports whether HandleOverflow left the line too wide. That is
// decided where text or an atomic inline follows what does not fit, or the line
// ends: a negative margin after overflowing text does not make up for it, and
// once the line is in its trailing spaces (LineBreakState::kTrailing) the tags
// that follow do not count (BreakLine and HandleText,
// core/layout/inline/line_breaker.cc:1024-1147 and :1391-1503 @ feb46ee8).
// It returns too the index of the item to look back from for the type the
// iterator had there (breakTypeItemAtOverflow).
func (lb *LineBreaker) overflows(line *LineInfo) (item int, overflows bool) {
	if lb.endsAfterIndent(line) {
		return 0, false
	}
	end := len(line.Results)
	if !line.HasForcedBreak && !line.IsLastLine {
		// These go to the next line (rewindTrailingOpenTags).
		end = lb.rewindableOpenTagsStart(line)
	} else if i := slices.IndexFunc(line.Results, func(r InlineItemResult) bool {
		return r.Item.Type == InlineItemControl && r.Item.TextType == TextItemForcedLineBreak
	}); i >= 0 {
		// HandleForcedLineBreak checks before the break: the close tags after
		// it do not count (:2892-2896 @ feb46ee8).
		end = i
	}
	position := lb.positionBefore(line, 0)
	trailing := false
	canBreak := lb.afterLeadingFloats && line.Results[0].Item.Type != InlineItemCloseTag
	available := lb.availableWidthToFitAt(line, 0)
	// called is the first result HandleOverflow is called at, -1 until one is
	// found, and calledAvailable the room there (AvailableWidthToFit, :4070 @
	// a9f50e52, :4139 @ feb46ee8): that call is the one that finds no
	// opportunity, as no other follows it (LineBreakState::kContinue is over).
	called, calledAvailable := -1, 0.0
	callAt := func(i int) {
		if called < 0 {
			called, calledAvailable = i, available
		}
	}
	// overflowsAt is what overflows returns where the line is found too wide
	// at result i: HandleOverflow is called there, unless it was before.
	overflowsAt := func(i int) (int, bool) {
		callAt(i)
		return lb.breakTypeItemAtOverflow(line, line.Results[called].ItemIndex, called, calledAvailable), true
	}
	for i := range line.Results[:end] {
		r := &line.Results[i]
		if r.PositionedFloat {
			available = lb.availableWidthToFitAt(line, i+1)
		}
		before := position
		position += r.advance()
		if called < 0 && !trailing && lb.callsHandleOverflow(r, before, position, available) {
			callAt(i)
		}
		switch {
		case trailing || isLineEdgeItem(r.Item.Type) || r.Item.Type == InlineItemOutOfFlow:
		case r.Item.Type == InlineItemText && r.TextEnd <= r.TextStart:
		case r.Item.Type != InlineItemText || !lb.autoWrapAfterItem(r.ItemIndex):
			if before > available {
				return overflowsAt(i)
			}
			canBreak = false
		case lb.lineBreakSettingsFor(r.Item.Style).breakSpace == text.BreakAfterEverySpace:
			// Its spaces take room, and it was broken where it could be; the
			// item after nothing but spaces may be trailable too (HandleText,
			// :1466-1470 @ a9f50e52, :1502-1506 @ feb46ee8).
			if before > available || position > available && !lb.isBreakSpaces(r) {
				return overflowsAt(i)
			}
			canBreak = false
		default:
			content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
			word := strings.TrimRightFunc(content, isBreakableSpaceOrOtherSeparator)
			if word != "" {
				if before > available || before+lb.measureResultText(r, word)+r.hyphenInlineSize > available {
					return overflowsAt(i)
				}
				// Broken again, the text ends before its spaces.
				canBreak = word != content
			}
			trailing = before <= available && position > available
		}
		// A close tag takes over the opportunity of the result before it
		// (closeTagTakesBreak), and one at the end of the line is no use,
		// unless a ruby column has it (rewindToFit). One where text that does
		// not wrap ends is the close tag's (closeTagTurnsWrappingOn).
		canBreak = canBreak || position <= available && (i+1 < end || r.RubyColumn != nil) && lb.autoWrapAfterItem(r.ItemIndex) && !closeTagTakesBreak(line, i) && lb.resultCanBreakAfter(line, i)
	}
	if (trailing || canBreak || position <= available) && !line.spacesOverflow {
		return 0, false
	}
	if called >= 0 {
		return overflowsAt(called)
	}
	return lb.breakTypeItemAtOverflow(line, lb.handleOverflowItemAfter(line, end), end, available), true
}

// callsHandleOverflow reports whether HandleOverflow is called at result r of
// a line in LineBreakState::kContinue, which r takes from the position before
// to position, with the room available: at text, where it starts past the
// room and is more than trailing spaces (HandleText, core/layout/inline/
// line_breaker.cc:1357-1370 @ a9f50e52, :1393-1406 @ feb46ee8); at a ruby
// column, where it ends past it (HandleOverflowIfNeeded after HandleRuby in
// BreakLine, :1126-1127 @ a9f50e52, :1141-1142 @ feb46ee8). An atomic inline
// is one only where it starts past the room (HandleAtomicInline, :3049-3055 @
// a9f50e52, :3088-3094 @ feb46ee8), which is where overflows finds the line
// too wide itself; that the breaker of a ruby column's line does not call it
// there in a style that does not wrap (parent_breaker_, :3052 @ a9f50e52,
// :3091 @ feb46ee8) is not told apart. handleOverflowItemAfter names the same
// items, past the results.
func (lb *LineBreaker) callsHandleOverflow(r *InlineItemResult, before, position, available float64) bool {
	switch {
	case r.Item.Type == InlineItemText:
		return r.TextEnd > r.TextStart && before > available && !lb.restIsTrailingSpaces(r.ItemIndex, r.TextStart)
	case r.RubyColumn != nil:
		return position > available
	}
	return false
}

// restIsTrailingSpaces reports whether text item i from offset start on is
// spaces that HandleText, on a line too wide, takes as trailing before it
// goes on to the next item without calling HandleOverflow: the text wraps,
// starts with a breakable space, and HandleTrailingSpaces reaches the item's
// end (HandleText, core/layout/inline/line_breaker.cc:1363-1368 @ a9f50e52,
// :1399-1404 @ feb46ee8; HandleTrailingSpaces, :2518-2533 @ a9f50e52,
// :2553-2568 @ feb46ee8). Spaces that break after every one are not taken
// (style.ShouldBreakSpaces, :2471 @ a9f50e52, :2506 @ feb46ee8).
func (lb *LineBreaker) restIsTrailingSpaces(i, start int) bool {
	item := lb.itemsData.Items[i]
	content := lb.itemsData.TextContent[:item.EndOffset]
	first, _ := utf8.DecodeRuneInString(content[start:])
	return text.IsBreakableSpace(first) && lb.autoWrapAfterItem(i) &&
		lb.lineBreakSettingsFor(item.Style).breakSpace != text.BreakAfterEverySpace &&
		trailingSpacesEnd(content, start, item.Style) == item.EndOffset
}

// handleOverflowItemAfter returns the index of the item HandleOverflow is
// called at when no result before result end of the line is one it is called
// at, and they are too wide: the next item that checks, which is text that is
// more than trailing spaces (HandleText, core/layout/inline/line_breaker.cc:
// 1357-1370 @ a9f50e52, :1393-1406 @ feb46ee8), a forced break or the block
// in inline that is one (HandleForcedLineBreak, :2859 @ a9f50e52, :2895 @
// feb46ee8), an atomic inline (HandleAtomicInline, :3049-3055 @ a9f50e52,
// :3088-3094 @ feb46ee8) or a ruby column (BreakLine, :1126-1127 @ a9f50e52,
// :1141-1142 @ feb46ee8), though the line ends before it; the tags before
// that item have set their styles by then (HandleOpenTag, :3988 @ a9f50e52,
// :4057 @ feb46ee8; HandleCloseTag, :4023 @ a9f50e52, :4092 @ feb46ee8).
// Where the content ends first, it is the last item (IsAtEnd in BreakLine,
// :1030-1032 @ a9f50e52, :1045-1047 @ feb46ee8). callsHandleOverflow names
// the same items, among the results. A ruby column of placeholders only or
// without ruby text is not told apart here, though Blink goes on to the items
// in it (:1115-1125 and HandleRuby, :3328-3331 @ a9f50e52; :1130-1140 and
// :3379-3382 @ feb46ee8).
func (lb *LineBreaker) handleOverflowItemAfter(line *LineInfo, end int) int {
	items := lb.itemsData.Items
	// The scan starts at item i, at offset of its text if the line has the
	// text before that.
	i, offset := len(items), 0
	switch {
	case end < len(line.Results):
		i = line.Results[end].ItemIndex
	case len(line.Results) > 0:
		last := &line.Results[len(line.Results)-1]
		if last.Item.Type == InlineItemText && last.TextEnd < last.Item.EndOffset {
			i, offset = last.ItemIndex, last.TextEnd
		} else {
			i = last.ItemIndex + 1
		}
	}
	for ; i < len(items); i++ {
		switch item := items[i]; item.Type {
		case InlineItemText:
			if start := max(item.StartOffset, offset); start < item.EndOffset && !lb.restIsTrailingSpaces(i, start) {
				return i
			}
		case InlineItemControl:
			if item.TextType == TextItemForcedLineBreak {
				return i
			}
		case InlineItemAtomicInline, InlineItemBlockInInline, InlineItemOpenRubyColumn:
			return i
		}
	}
	return len(items) - 1
}

// breakTypeItemAtOverflow returns the index of the item to look back from
// (breakTypeAfterItem) for break_iterator_.BreakType() where HandleOverflow,
// called at item with the first end results on the line and the room
// available, finds no opportunity (core/layout/inline/line_breaker.cc:4241 @
// a9f50e52, :4310 @ feb46ee8). That is item, unless its style does not wrap
// and the walk back tried to break text: for each text result that may break
// inside, is wider than 1px and starts within the room, it sets the style of
// the text, which wraps, and after BreakText found no break returns to the
// style it had, which sets nothing in the iterator if it does not wrap
// (:4128-4144, :4189 @ a9f50e52, :4197-4213, :4258 @ feb46ee8;
// SetCurrentStyleForce, :4553-4554 @ a9f50e52, :4622-4623 @ feb46ee8). The
// walk goes from the last result to the first, so the iterator keeps the type
// of the first such text. Text that wraps and is on the line before the call
// may break inside: BreakText found its end within the room
// (item_result->may_break_inside = !result.is_overflow, :1754 @ a9f50e52,
// :1795 @ feb46ee8), and never does of text that does not wrap (:1499 @
// a9f50e52, :1535 @ feb46ee8). Not followed: the walk back's Rewind to a ruby
// column that may break inside, which sets the style before the column
// (:4191-4211 @ a9f50e52, :4260-4280 @ feb46ee8).
func (lb *LineBreaker) breakTypeItemAtOverflow(line *LineInfo, item, end int, available float64) int {
	if lb.autoWrapAfterItem(item) {
		return item
	}
	position := lb.positionBefore(line, 0)
	for i := range line.Results[:end] {
		r := &line.Results[i]
		before := position
		position += r.advance()
		if r.Item.Type == InlineItemText && r.TextEnd > r.TextStart && r.InlineSize > 1 && before < available && lb.autoWrapAfterItem(r.ItemIndex) {
			return r.ItemIndex
		}
	}
	return item
}

// hyphenatedSpacesOverflow reports whether text result r is spaces none of which fit in
// available where the text is hyphenated: it keeps only the spaces that fit, so
// the line overflows (HandleOverflow) and does not hang them.
func (lb *LineBreaker) hyphenatedSpacesOverflow(r *InlineItemResult, available float64) bool {
	content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
	if !lb.lineBreakSettingsFor(r.Item.Style).autoHyphenate || strings.TrimLeftFunc(content, isBreakableSpaceOrOtherSeparator) != "" {
		return false
	}
	_, size := utf8.DecodeRuneInString(content)
	return lb.measureItemText(r.Item, content[:size]) > available
}

// breaksAfterSpaces reports whether the first break opportunity after the start
// of a run of spaces is in the run or at its end. Where text with hyphenation
// has none there (U+3000 before "!"), its spaces do not hang, and the line
// overflows (word_end in ShapingLineBreaker::Hyphenate, platform/fonts/shaping/
// shaping_line_breaker.cc:142-170 @ a9f50e52, :145-175 @ feb46ee8).
func (lb *LineBreaker) breaksAfterSpaces(settings lineBreakSettings, start int) bool {
	content := lb.itemsData.TextContent
	end := lb.breakIterator(settings).NextBreakOpportunity(start)
	return strings.TrimLeftFunc(content[start:end], isBreakableSpaceOrOtherSeparator) == ""
}

// availableWidthToFitAt is availableWidthToFit when the line had its first i
// results: before the floats after them took room from the line.
func (lb *LineBreaker) availableWidthToFitAt(line *LineInfo, i int) float64 {
	for ; i < len(line.Results); i++ {
		if r := &line.Results[i]; r.PositionedFloat {
			return r.availableWidthBeforePositionFloat + layoutunit.Epsilon
		}
	}
	return lb.availableWidthToFit()
}

// endsInPreservedRun reports whether text result i, with more of its item to
// come, ends in spaces that the line takes whole although they collapse: those
// from a U+3000 on. The text before them, one character at least, is broken off
// first (max(start + 1, ...), platform/fonts/shaping/
// shaping_line_breaker.cc:483-488 @ a9f50e52, :503-508 @ feb46ee8), unless
// nothing more fit on the line. Spaces that are the whole text and do not all
// fit are broken off at their first opportunity. With hyphenation they are taken one by one
// (lineEndInSpaces). Mirrors HandleTrailingSpaces (core/layout/inline/
// line_breaker.cc:2472-2485 @ a9f50e52, :2507-2520 @ feb46ee8).
func (lb *LineBreaker) endsInPreservedRun(line *LineInfo, i int) bool {
	r := &line.Results[i]
	if r.TextEnd >= r.Item.EndOffset || !lb.autoWrapAfterItem(r.ItemIndex) || lb.lineBreakSettingsFor(r.Item.Style).autoHyphenate {
		return false
	}
	content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
	word := strings.TrimRightFunc(content, isBreakableSpaceOrOtherSeparator)
	run := content[len(word):]
	if word == "" {
		switch position := lb.positionBefore(line, i); {
		case position > lb.availableWidth:
		case position+r.InlineSize > lb.availableWidth:
			// They do not all fit: broken off at the first opportunity.
			run = strings.TrimLeftFunc(run, text.IsOtherSpaceSeparator)
			run = strings.TrimLeftFunc(run, text.IsBreakableSpace)
		default:
			_, size := utf8.DecodeRuneInString(run)
			run = run[size:]
		}
	}
	first, _ := utf8.DecodeRuneInString(run)
	return text.IsOtherSpaceSeparator(first)
}

// hasTrailingSpaces reports whether the line ends in spaces that hang: ones
// that are preserved, or U+3000. It does not when the last of them is a
// collapsible space, which the end of the line removes
// (LineInfo::HasTrailingSpaces, set where trailing_whitespace_ is kPreserved,
// core/layout/inline/line_breaker.cc:976-981 @ a9f50e52, :991-996 @ feb46ee8;
// ComputeTrailingCollapsibleSpaceHelper, :2705-2783 @ feb46ee8). It reports
// found false where the line has nothing that tells, such as the base of an
// empty ruby column: what comes before that does.
func (lb *LineBreaker) hasTrailingSpaces(line *LineInfo) (hangs, found bool) {
	for i := len(line.Results) - 1; i >= 0; i-- {
		r := &line.Results[i]
		switch {
		case r.RubyColumn != nil:
			if hangs, found = lb.hasTrailingSpaces(r.RubyColumn.BaseLine); found {
				return hangs, true
			}
		case r.Item.Type == InlineItemText && r.TextEnd > r.TextStart:
			settings := lb.lineBreakSettingsFor(r.Item.Style)
			if i >= line.rewoundTo && r.TextEnd < r.Item.EndOffset && lb.autoWrapAfterItem(r.ItemIndex) &&
				settings.breakSpace == text.BreakAfterEverySpace && settings.breakType != text.LineBreakBreakCharacter {
				// Text broken inside has none (WhitespaceState::kNone in
				// BreakText, :1737-1750 @ a9f50e52, :1778-1791 @ feb46ee8),
				// and spaces that wrap one by one add none after it
				// (HandleTrailingSpaces). A line rewound to it looks again.
				return false, true
			}
			content := lb.itemsData.TextContent[r.TextStart:r.TextEnd]
			if last, size := utf8.DecodeLastRuneInString(content); text.IsBreakableSpace(last) && !cssPreservesWhitespace(r.Item.Style) {
				if r.TextEnd == r.Item.EndOffset && lb.position <= lb.availableWidth {
					return false, true
				}
				if r.TextEnd < r.Item.EndOffset && !settings.autoHyphenate {
					return lb.endsInPreservedRun(line, i), true
				}
				// Past the end of the line's text, a collapsible space keeps
				// the state that the U+3000 before it left
				// (HandleTrailingSpaces, :2458-2470 @ a9f50e52, :2493-2505 @
				// feb46ee8).
				if content = content[:len(content)-size]; content == "" {
					if lb.position-r.InlineSize <= lb.availableWidth {
						return false, true
					}
					continue
				}
				last, _ = utf8.DecodeLastRuneInString(content)
				return text.IsOtherSpaceSeparator(last), true
			} else if i >= line.rewoundTo && text.IsOtherSpaceSeparator(last) && !cssPreservesWhitespace(r.Item.Style) && r.TextEnd < r.Item.EndOffset &&
				lb.autoWrapAfterItem(r.ItemIndex) && !settings.autoHyphenate {
				// Broken inside, the text left kNone too (BreakText,
				// core/layout/inline/line_breaker.cc:1737-1750 @ a9f50e52,
				// :1778-1791 @ feb46ee8): only a U+3000 that HandleTrailingSpaces
				// took after that hangs.
				return lb.endsInPreservedRun(line, i), true
			} else {
				return text.IsBreakableSpace(last) || text.IsOtherSpaceSeparator(last), true
			}
		case r.Item.Type == InlineItemText, r.Item.Type == InlineItemControl, isNonVisibleInlineItem(r.Item.Type):
		default:
			return false, true
		}
	}
	return false, false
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
		if isNonVisibleInlineItem(r.Item.Type) || r.isEmptyText() {
			continue
		}
		if r.Item.Type != InlineItemText {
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
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 stand-in: a tab
// too. Blink's tab is a control item, which hangs whole; louis14 keeps
// tabs in the text.
func isHangingSpace(r rune) bool {
	return r == ' ' || r == '\t' || text.IsOtherSpaceSeparator(r)
}

// computeTrailingSpaceWidth returns the inline size of the white space that
// hangs at the end of line. Mirrors LineInfo::ComputeTrailingSpaceWidth
// (inline/line_info.cc:291-416 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b
// and feb46ee808abee961e9321277b70b55697d3f8ad), walking the results
// backwards:
//
//   - results opaque to white-space collapsing (tags, floats, out-of-flow
//     boxes, and ruby columns, whose open item InlineItemsBuilder::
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
				start := 0.0
				if strings.Contains(trimmed, "\t") {
					start = lb.positionBefore(line, i)
				}
				trailingItemWidth = min(max(r.InlineSize-lb.measureItemTextFrom(r.Item, start, trimmed), 0), r.InlineSize)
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
// word-spacing included. Tabs are measured as glyphs, not to their tab
// stops, as in every result the line breaker has broken.
func (lb *LineBreaker) measureResultText(r *InlineItemResult, content string) float64 {
	return lb.measureItemText(r.Item, content)
}

// measureItemText is measureResultText for text of item that is not yet a
// result of the line.
func (lb *LineBreaker) measureItemText(item *InlineItem, content string) float64 {
	return lb.measureItemContent(item, 0, content, false)
}

// measureItemTextFrom is measureItemText for text at start on the line, whose
// tabs go to their tab stops.
func (lb *LineBreaker) measureItemTextFrom(item *InlineItem, start float64, content string) float64 {
	return lb.measureItemContent(item, start, content, strings.Contains(content, "\t"))
}

func (lb *LineBreaker) measureItemContent(item *InlineItem, start float64, content string, tabs bool) float64 {
	measureStyle := lb.measuringStyle(item)
	fontSize, _, _, _, _ := fontPropsFromStyle(measureStyle)
	font := lb.fontFor(measureStyle)
	features := text.GetFontFeatures(measureStyle)
	letterSpacing, wordSpacing := 0.0, 0.0
	if measureStyle != nil {
		letterSpacing = measureStyle.GetLetterSpacing()
		wordSpacing = measureStyle.GetWordSpacing()
	}
	orientation := lb.measurementOrientation(item.Style)
	if tabs {
		return lb.measureTextWithTabs(item, start, content, fontSize, font, features, letterSpacing, wordSpacing, orientation)
	}
	return measureTextContent(content, fontSize, font, features, letterSpacing, wordSpacing, orientation)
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
	// The results that stay did not change.
	breaksEnd := min(lb.known.breaksEnd, end)
	line.Width -= lb.rewind(line, end)
	lb.known.breaksEnd = breaksEnd
}

// rewindableOpenTagsStart returns the number of results before the open tags
// that move to the next line: those that end the line, from the last one that
// starts a bidi context or follows text that collapsed away, or none where the
// line breaks at the control after the last tag. The control or the empty text
// is a result of Blink's line and ends the search (RewindTrailingOpenTags,
// core/layout/inline/line_breaker.cc:2536-2560 @ a9f50e52, :2571-2596 @
// feb46ee8); it stays on the line, and so do the tags before it.
func (lb *LineBreaker) rewindableOpenTagsStart(line *LineInfo) int {
	start := trailingOpenTagsStart(line)
	for end := len(line.Results); end > start; end-- {
		if lb.followsCollapsedText(line, end) ||
			end < len(line.Results) && lb.itemsData.Items[line.Results[end].ItemIndex-1].bidiControlAfter ||
			end == len(line.Results) && end != line.trailingSpacesStart && lb.resultCanBreakAfter(line, end-1) {
			return end
		}
	}
	return start
}

// followsCollapsedText reports whether the item before result i of the line,
// or before the place the line is at when i is their number, is text that
// collapsed away. Blink's line has an empty result for it (HandleEmptyText and
// HandleTrailingSpaces, core/layout/inline/line_breaker.cc:2034-2042 and
// :2525-2530 @ a9f50e52, :2075-2084 and :2560-2565 @ feb46ee8); here it has
// none.
func (lb *LineBreaker) followsCollapsedText(line *LineInfo, i int) bool {
	next := lb.currentItemIndex
	if i < len(line.Results) {
		next = line.Results[i].ItemIndex
	}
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

// rewind moves the line's results from index end on back to the item
// stream: they are removed, their inline sizes taken off the position, and
// the next line starts at the first of them. It returns the removed inline
// size; line.Width is the caller's to adjust. Mirrors LineBreaker::Rewind
// (inline/line_breaker.cc:4422-4483 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for whole items.
func (lb *LineBreaker) rewind(line *LineInfo, end int) float64 {
	first := line.Results[end]
	removed := 0.0
	for _, r := range line.Results[end:] {
		removed += r.advance()
	}
	lb.position -= removed
	lb.currentItemIndex = first.ItemIndex
	lb.currentTextOffset = first.Item.StartOffset
	// A text result can start inside its item (the item began on an
	// earlier line): resume at the result, not the item.
	if first.Item.Type == InlineItemText {
		lb.currentTextOffset = first.TextStart
	}
	lb.done = false
	line.IsLastLine = false
	lb.rewindFloats(line, end)
	line.Results = line.Results[:end]
	line.rewoundTo = end
	lb.known.reset()
	return removed
}

// hangsWithoutSize reports whether r is the preserved spaces that end a line
// sized to min-content: handleTrailingSpaces gave them no size, and measuring
// them again with the text beside them would give it back (HandleTrailingSpaces,
// core/layout/inline/line_breaker.cc:2498-2510 @ a9f50e52, :2533-2545 @
// feb46ee8).
func (lb *LineBreaker) hangsWithoutSize(r *InlineItemResult) bool {
	return r.hasOnlyPreWrapTrailingSpaces && lb.mode == LineBreakerMinContent
}

// applyCrossSpanKerning re-measures runs of adjacent text items that share
// the same shaping context as a single concatenated string, then assigns
// each item its context-aware advance. Items are considered compatible when
// they use the same font/weight/style/size, OpenType features,
// letter-spacing, and word-spacing, and are separated only by zero-edge
// open/close tags. The run is shaped with the items' shared feature list.
//
// Upright characters have no horizontal kerning, so a run ends before an item
// that holds one (hasUprightCharacter), and before spaces that hang without a
// size (hangsWithoutSize).
func (lb *LineBreaker) applyCrossSpanKerning(line *LineInfo) {
	i := 0
	for i < len(line.Results) {
		if line.Results[i].Item.Type != InlineItemText || lb.hasUprightCharacter(&line.Results[i]) || lb.hangsWithoutSize(&line.Results[i]) {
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
				if r.TextEnd == r.TextStart || !canMergeShapingContext(line.Results[runStart].Item, r.Item) || lb.hasUprightCharacter(r) || lb.hangsWithoutSize(r) {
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
			}
			if wordSpacing != 0 {
				segmentWidth += wordSpacing * float64(strings.Count(content, " "))
			}

			segmentWidth += r.hyphenInlineSize

			line.Width += segmentWidth - r.InlineSize
			r.InlineSize = segmentWidth
		}

		i = runEnd
	}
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

// measureTextWithTabs computes the inline size of text containing tab characters.
// CSS Text 3 §4.2: a tab character advances to the next tab stop, where tab
// stops are at multiples of (tab-size × space-width) or (tab-size in px) from
// the start of the line. The text, which is of item, starts at start.
func (lb *LineBreaker) measureTextWithTabs(
	item *InlineItem,
	start float64,
	content string,
	fontSize float64,
	font *text.Font,
	features []textshape.FontFeature,
	letterSpacing, wordSpacing float64,
	orientation css.FontOrientation,
) float64 {
	// Compute tab stop interval in pixels.
	tabSizeVal := 8.0
	tabSizeIsLength := false
	if item.Style != nil {
		tabSizeVal, tabSizeIsLength = item.Style.GetTabSize()
	}

	var tabStopPx float64
	if tabSizeIsLength {
		tabStopPx = tabSizeVal
	} else {
		// tab-size is a character count: interval = N × advance-of-space.
		spaceW := measureRun(font, " ", fontSize, features, orientation)
		if spaceW <= 0 {
			spaceW = fontSize
		}
		tabStopPx = tabSizeVal * spaceW
	}
	if tabStopPx <= 0 {
		tabStopPx = fontSize * 8
	}

	// Track position from the start of the line.
	pos := start
	segments := strings.Split(content, "\t")
	for i, seg := range segments {
		if len(seg) > 0 {
			segW := measureRun(font, seg, fontSize, features, orientation)
			if letterSpacing != 0 {
				rc := runeLen(seg)
				if rc > 1 {
					segW += letterSpacing * float64(rc-1)
				}
			}
			if wordSpacing != 0 {
				segW += wordSpacing * float64(strings.Count(seg, " "))
			}
			pos += segW
		}
		// After each segment except the last, advance to next tab stop.
		if i < len(segments)-1 {
			rem := math.Mod(pos, tabStopPx)
			if rem < 1e-9 {
				pos += tabStopPx
			} else {
				pos += tabStopPx - rem
			}
		}
	}
	// Return the width consumed by this text (difference from where we started).
	return pos - start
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
// out or sized against: the line's percentage resolution or available block
// size. An orthogonal atomic, which takes it as its available inline size,
// gets the container's orthogonal available block size instead, from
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
	if lb.space.PercentageResolutionSize.BlockSize.Float64() > 0 {
		availBlock = lb.space.PercentageResolutionSize.BlockSize.Float64()
	} else if lb.space.AvailableSize.BlockSize.Float64() >= 0 {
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
