package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/html"
	textpkg "louis14/pkg/text"
	"louis14/pkg/wtf"
	"strings"
	"unicode/utf8"
)

// InlineItemType identifies the kind of inline content.
// Ported from Blink's InlineItem::Type enum.
type InlineItemType int

const (
	// InlineItemText is a text run (shaped, measurable).
	InlineItemText InlineItemType = iota
	// InlineItemOpenTag marks the start of an inline element (span, em, etc.).
	InlineItemOpenTag
	// InlineItemCloseTag marks the end of an inline element.
	InlineItemCloseTag
	// InlineItemAtomicInline is a replaced element or inline-block.
	InlineItemAtomicInline
	// InlineItemFloat is a float within inline content.
	InlineItemFloat
	// InlineItemControl is a control character: a forced line break, the
	// zero-width space of a break opportunity or a run of preserved tabs
	// (InlineItem.TextType and controlCharacter tell which).
	InlineItemControl
	// InlineItemOutOfFlow is an absolutely or fixed positioned element
	// within inline content. It is not part of the normal flow but its
	// static position is determined by its position in the inline sequence.
	// Ported from Blink's InlineItem::kOutOfFlowPositioned.
	InlineItemOutOfFlow

	// InlineItemOpenRubyColumn marks the start of a ruby column. Emitted
	// at item-collection time when entering a `display: ruby` element and
	// (per CSS Ruby §2 box generation) reopened after every `</rt>` so
	// successive base/annotation pairs ("ruby columns") fall out of a flat
	// `<rb><rb><rt><rt>` child list. Ported from Blink's
	// InlineItem::kOpenRubyColumn (`core/layout/inline/inline_items_builder.cc:1550-1595,1682-1697`,
	// Chromium main @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	InlineItemOpenRubyColumn
	// InlineItemCloseRubyColumn closes a ruby column. Emitted on `</rt>`
	// (inside a ruby) and on `</ruby>`. Almost-empty trailing columns
	// produced by the "reopen after </rt>" rule are stripped at `</ruby>`
	// (`inline_items_builder.cc:1617-1628`). Ported from Blink's
	// InlineItem::kCloseRubyColumn.
	InlineItemCloseRubyColumn
	// InlineItemRubyLinePlaceholder is a zero-width placeholder emitted
	// inside a ruby column to mark the start of a base or annotation
	// sub-line. The line breaker uses these to anchor sub-LineInfo
	// construction. Ported from Blink's InlineItem::kRubyLinePlaceholder
	// (`core/layout/inline/inline_items_builder.cc:1550-1595`).
	InlineItemRubyLinePlaceholder
	// InlineItemBlockInInline is the anonymous block-in-inline wrapper of an
	// inline box's block children (LayoutInputNode.IsBlockInInline). The
	// line breaker gives it a line of its own. Ported from Blink's
	// InlineItem::kBlockInInline (inline/inline_item.h:36 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	InlineItemBlockInInline
)

// TextItemType tells control items apart. Ported from Blink's TextItemType
// (inline/text_item_type.h:11-30 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TextItemType int

const (
	// TextItemNormal is any item that is not a control character.
	TextItemNormal TextItemType = iota
	// TextItemForcedLineBreak is a preserved newline or a <br>.
	TextItemForcedLineBreak
	// TextItemFlowControl is another control: the zero-width space of a
	// break opportunity (a <wbr>'s or a generated one) or a run of tabs.
	TextItemFlowControl
)

// InlineItem is a segment of inline content within a formatting context.
// Items reference ranges within InlineItemsData.TextContent.
//
// Ported from Blink's InlineItem (inline_item.h).
type InlineItem struct {
	Type InlineItemType
	// TextType is the kind of control an InlineItemControl is.
	TextType TextItemType
	// controlCharacter is what the text of a TextItemFlowControl is made of:
	// a tab or zeroWidthSpace. Blink reads it from the text content.
	controlCharacter rune
	// isGeneratedForLineBreak marks a break opportunity that no <wbr> made
	// (InlineItem::IsGeneratedForLineBreak, inline/inline_item.h:239 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	isGeneratedForLineBreak bool

	// StartOffset and EndOffset are byte offsets into TextContent.
	StartOffset int
	EndOffset   int

	// Node is the DOM node that produced this item.
	// Used by the renderer (via PhysicalFragment.Node) for style/tag lookup.
	Node *html.Node
	// LayoutNode is the layout tree node for atomic inlines that need
	// recursive layout. Nil for text items.
	LayoutNode *LayoutInputNode
	// DOMIndex is the element's pre-order DOM index (LayoutInputNode.DOMIndex)
	// on an OpenTag item: the tree order its inline paint layer sorts by in
	// a stacking context's z-order lists.
	DOMIndex int
	// Style is the computed style for this item's content.
	Style *css.Style

	// endCollapsibleNewline says that the collapsible space ending a text
	// item stands for white space holding a newline, which the segment break
	// rules may still remove (InlineItem::IsEndCollapsibleNewline, Blink
	// inline/inline_item.h:244 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	endCollapsibleNewline bool
	// endNotCollapsible says that a space ending a text item is not
	// collapsible although its style collapses: the one a <br> is set as in
	// combined text (CollapseType::kNotCollapsible, inline/inline_item.h:307
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	endNotCollapsible bool

	// BidiLevel is the resolved bidirectional embedding level (0 = LTR).
	BidiLevel int

	// ParagraphLevel is the bidi paragraph base embedding level (0 = LTR,
	// 1 = RTL). For unicode-bidi: plaintext, paragraphs separated by
	// forced breaks may have different base levels (UAX#9 P2/P3).
	ParagraphLevel int

	// EnclosingPaintGroup points to the OpenTag item of the nearest enclosing
	// non-atomic inline with a self-painting layer (see IsInlinePaintGroup).
	// Nil when no such ancestor exists. For the group
	// inline's own Open/CloseTag items this is the next-OUTER group, so nested
	// groups chain. The louis14 analog of Blink's
	// LayoutObject::PaintingLayer (layout_object.cc:1218 @
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f) walking the layout-tree parent
	// chain to the nearest self-painting layer: louis14's flat per-line
	// fragment lists lose that ancestry, so it is recorded here at
	// item-collection time and stamped onto fragments
	// (PhysicalFragment.PaintGroup).
	EnclosingPaintGroup *InlineItem

	// inAnonymousInline marks the items of an anonymous inline box (the
	// display:contents text wrapper, block ruby's inline ruby) and of its
	// contents. They take no ::first-line style: Blink's
	// LayoutObject::FirstLineStyleWithoutFallback returns null for an
	// anonymous LayoutInline (layout_object.cc:4384 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and descendants inherit that
	// null via Parent() (:4324-4328, :4398-4400). Set at collection time;
	// the flat item list loses the layout-tree parent chain.
	inAnonymousInline bool

	// bidiControlAfter is set when the builder wrote a bidi control right
	// after the item (appendOpaque). In Blink the control is an item of its own
	// (InlineItem::kBidiControl, core/layout/inline/inline_item.h:43 @
	// a9f50e52); StripBidiControls, which removes it here, sets it.
	bidiControlAfter bool

	// bidiControlOnLine is set when bidi controls follow the item's result on
	// Blink's line, and bidiControlLevel is the lowest of their levels
	// (setBidiControlLevels).
	bidiControlOnLine bool
	bidiControlLevel  int

	// startsWithBidiControl is set on a text that starts with a bidi control
	// character of its own, after any spaces, which is not in the text louis14 lays
	// out.
	// StripBidiControls sets it: strippedControls does not tell the control from
	// one of the builder's, or of an empty text, at the same offset.
	startsWithBidiControl bool

	// rubyLinePlaceholderLevel is set on an InlineItemOpenRubyColumn with an
	// annotation: the bidi level of the InlineItemRubyLinePlaceholder between
	// the base and the annotation, which ends the base on Blink's line
	// (InlineItem::kRubyLinePlaceholder, core/layout/inline/
	// inline_items_builder.cc:1600 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	// setBidiControlLevels sets it.
	rubyLinePlaceholderLevel int

	// bidiControlNext is set when the next character after the item in Blink's
	// text is a bidi control that is an item of its own there, right after the
	// item or after others without characters. StripBidiControls sets it.
	bidiControlNext bool

	// collapsedTextAfter is set when a text whose characters all collapsed
	// away comes right after the item. In Blink it is an item of its own,
	// without characters (HandleEmptyText, core/layout/inline/
	// line_breaker.cc:2034 @ a9f50e52, :2075 @ feb46ee8).
	collapsedTextAfter bool

	// withoutLayoutText is set on a text of white space that has no LayoutText,
	// and so no item, in Blink (textLayoutObjectIsNeeded).
	withoutLayoutText bool

	// TextShapeResult is the shape result of a text item's characters, with
	// the offsets of TextContent. The item's neighbours were shaped with it, so
	// it may start or end inside a ligature, whose glyph the item with the
	// first character has. nil for another item and for a text of no
	// characters (InlineItem::TextShapeResult, inline/inline_item.h:113 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	TextShapeResult *textpkg.ShapeResult
	// segmentData is the script, orientation and choice of fonts of a text
	// item, valid when its InlineItemsData has no segments
	// (InlineItem::segment_data_, inline/inline_item.h:310 @ same SHA).
	segmentData segmentData

	// firstLineItem is the item as the block's first formatted line has it,
	// with the same characters of the same text: another Style and, if that
	// changes the font, another TextShapeResult. nil when the block's
	// ::first-line changes nothing. Blink has it at the same index of
	// first_line_items_ (InlineItemsData.firstLineItems).
	firstLineItem *InlineItem
}

// onLine is the item as a line has it, the first formatted one or another.
func (item *InlineItem) onLine(isFirstFormattedLine bool) *InlineItem {
	if isFirstFormattedLine && item.firstLineItem != nil {
		return item.firstLineItem
	}
	return item
}

// Direction is the item's resolved bidi direction, from its BidiLevel.
// Mirrors Blink's InlineItem::Direction (inline/inline_item.h:163 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (item *InlineItem) Direction() Direction {
	return DirectionFromLevel(item.BidiLevel)
}

// IsInlinePaintGroup reports whether a non-atomic inline (display: inline |
// ruby | ruby-text, non-replaced — the boxes Blink models as LayoutInline)
// gets its own self-painting PaintLayer, so that all of its fragments, text
// and inline-contained floats paint inside ONE layer and the element's
// effects (opacity, filter, clip-path, mask, blend mode, backdrop-filter)
// apply once to the whole element rather than per line fragment.
// Atomic inlines (IsTransformableBox true) produce a single box and take the
// ordinary paint-layer path in buildPaintSubtree.
//
// Mirrors LayoutInline::LayerTypeRequired (layout_inline.cc:759-765 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	IsRelPositioned() || IsStickyPositioned() || CreatesGroup() ||
//	ShouldCompositeForCurrentAnimations() || ShouldApplyPaintContainment()
//
// CreatesGroup is ComputedStyle::HasGroupingProperty(HasReflection())
// (layout_object.h:2724-2728 @ a9f50e52). ShouldCompositeForCurrentAnimations
// is css.Style's: a current animation of opacity, a transform-related
// property, filter or backdrop-filter.
// ShouldApplyPaintContainment is always false for a LayoutInline: only
// LayoutBox overrides IsEligibleForPaintOrLayoutContainment (layout_box.h:1178;
// the LayoutObject default is false, layout_object.h:621-624 @ a9f50e52).
// css.Style.ShouldApplyPaintContainment cannot tell, as it does not know the
// box is a non-atomic inline.
func IsInlinePaintGroup(s *css.Style, node *html.Node) bool {
	if s == nil || IsTransformableBox(s, node) {
		return false
	}
	p := s.GetPosition()
	return p == css.PositionRelative || p == css.PositionSticky ||
		s.HasGroupingProperty(s.HasBoxReflect()) || s.ShouldCompositeForCurrentAnimations()
}

// annotatePaintGroups walks the flat item sequence once, maintaining the
// open stack of paint-group inlines, and stamps EnclosingPaintGroup on every
// item. CloseTag pops before stamping so a group's own Open/CloseTags point
// to the next-outer group (groups nest exclusively).
func annotatePaintGroups(data *InlineItemsData) {
	var stack []*InlineItem
	top := func() *InlineItem {
		if n := len(stack); n > 0 {
			return stack[n-1]
		}
		return nil
	}
	for _, item := range data.Items {
		switch item.Type {
		case InlineItemOpenTag:
			item.EnclosingPaintGroup = top()
			if IsInlinePaintGroup(item.Style, item.Node) {
				stack = append(stack, item)
			}
		case InlineItemCloseTag:
			if n := len(stack); n > 0 && stack[n-1].Node == item.Node {
				stack = stack[:n-1]
			}
			item.EnclosingPaintGroup = top()
		default:
			item.EnclosingPaintGroup = top()
		}
	}
}

// InlineItemsData is the pre-layout representation of all inline content
// in a block container. The DOM tree is flattened into a single text string
// and a sequence of items referencing ranges within it.
//
// Ported from Blink's InlineItemsData (inline_items_data.h).
type InlineItemsData struct {
	// ContainerStyle is the style of the block container the items were
	// collected from: the line's style, which the line breaker's current
	// style starts at (Blink's LineInfo::LineStyle).
	ContainerStyle *css.Style

	// TextContent is the concatenated text of all inline content.
	// Text nodes are whitespace-collapsed per CSS white-space.
	// Atomic inlines are represented as U+FFFC (object replacement).
	TextContent string

	// Items is the ordered sequence of inline items.
	Items []*InlineItem

	// RuneLevels holds the resolved bidi level for each rune in TextContent.
	// Populated by ResolveBidiLevels, stripped by StripBidiControls.
	RuneLevels []int

	// ParagraphLevels holds the paragraph base level for each rune.
	// For plaintext mode, different paragraphs separated by forced breaks
	// may have different base levels.
	ParagraphLevels []int

	// IsTextCombine is true for the items of a box of combined text
	// (LayoutInputNode.IsTextCombine): its text is one line, so a forced
	// break in it is set as a space and the line breaker never wraps it.
	// Mirrors InlineItemsBuilder's is_text_combine_ (core/layout/inline/
	// inline_items_builder.cc:37 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	IsTextCombine bool

	// isBisectLineBreakDisabled is set by what ParagraphLineBreaker does not
	// balance (paragraphLineBreaker): the lines are of more than one logical
	// paragraph, or are not all as wide. Mirrors InlineItemsBuilder's
	// is_bisect_line_break_disabled_, set at a forced break, a block-in-inline,
	// a float and an initial letter box, which is a float here (core/layout/
	// inline/inline_items_builder.cc:344, :1330, :1342 and :1786 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :349, :1336, :1348 and :1780 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	isBisectLineBreakDisabled bool

	// isScoreLineBreakDisabled is set by what ScoreLineBreaker does not balance
	// (scoreLineBreaker): the width of a line does not add up from its parts,
	// or the first line has other widths. Mirrors InlineItemsBuilder's
	// is_score_line_break_disabled_, set at a tab, a ruby column and an initial
	// letter box, and what the items for ::first-line set (core/layout/inline/
	// inline_items_builder.cc:1126, :1602, :1632, :1733 and :1787 and
	// inline_node.cc:1884 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
	// inline_items_builder.cc:1131, :1598, :1628, :1727 and :1781 and
	// inline_node.cc:1854 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	isScoreLineBreakDisabled bool

	// hasFloats is whether one of the items is a float (InlineItemsData::
	// has_floats_, set at inline_items_builder.cc:1339 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1345 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	hasFloats bool

	// opaqueToCollapsing holds, in ascending order, the TextContent byte
	// offsets of the bidi controls the builder wrote (appendOpaque) while the
	// items were collected: Blink's kOpaqueToCollapsing AppendOpaque items,
	// which whitespace collapsing looks past (lastCollapsibleSpace). Valid
	// only during collection; StripBidiControls removes the controls.
	opaqueToCollapsing []int

	// bidiContext is the stack of open bidi contexts: Blink's
	// InlineItemsBuilder bidi_context_ (core/layout/inline/
	// inline_items_builder.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// Valid only during collection.
	bidiContext []bidiContext

	// lastTransformedCharacters holds the last character of the transformed
	// text of each text seen so far. It has two readers in layout_text.go:
	// LayoutText::PreviousCharacter (previousCharacter), which asks whether
	// a text after it goes on with a word (wtf.ShouldUseLetterSentinel), and
	// endsWithWhitespace, which asks whether it is ASCII white space. For a
	// text of another inline formatting context it may be another character
	// (lastTransformedCharacter), which must answer both as the last
	// character does. Valid only during collection.
	lastTransformedCharacters map[*LayoutInputNode]rune

	// shaper shapes the text of Items again, where a line breaks at a place
	// that is not safe to break at. nil before shapeText.
	shaper *itemShaper

	// strippedControls is the text with the bidi controls that
	// StripBidiControls removed, nil if there were none.
	strippedControls *strippedBidiControls

	// segments is where script, orientation or the choice of fonts change in
	// TextContent. nil when they do not: InlineItem.segmentData has them then
	// (InlineItemsData::segments, inline/inline_items_data.h:40 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	segments *InlineItemSegments

	// firstLineItems is the items as the first formatted line has them, one
	// for each of Items, or nil when the block's ::first-line changes nothing
	// (InlineNodeData::first_line_items_, inline/inline_node_data.h:119 @
	// same SHA).
	firstLineItems *InlineItemsData

	// offsetMap maps an offset of the block's text to one of TextContent, in
	// firstLineItems whose text the ::first-line's text-transform changed the
	// length of (InlineItemsData::OffsetMap, inline/inline_items_data.h:71 @
	// same SHA).
	offsetMap wtf.TextOffsetMap
}

// bidiContext is one open bidi embedding, override or isolate: the control
// that opened it, the one that closes it, and the box that owns it (nil for
// the block container). Mirrors Blink's InlineItemsBuilder::BidiContext.
type bidiContext struct {
	node        *LayoutInputNode
	enter, exit rune
}

// CollectInlines performs a depth-first scan of the layout subtree rooted at
// the given block container, flattening inline content into an InlineItemsData.
//
// This is Phase 1a of Blink's inline pre-layout pipeline.
func CollectInlines(node *LayoutInputNode) *InlineItemsData {
	data := &InlineItemsData{ContainerStyle: node.Style(), IsTextCombine: node.IsTextCombine()}
	var b strings.Builder
	data.enterBlock(&b, node.Style())
	collectInlinesRecursive(node, data, &b, true, nil)
	data.exitBlock(&b)
	data.opaqueToCollapsing = nil // collection-only
	data.bidiContext = nil
	data.lastTransformedCharacters = nil
	data.TextContent = b.String()
	annotatePaintGroups(data)
	return data
}

// collectInlinesRecursive walks the layout tree depth-first, appending items.
// rubyState is non-nil when this call is recursing inside a `<ruby>`
// element; collectInlinesRecursive consults it to suppress forced
// breaks inside `<rt>` and to handle the per-`<rt>` column close/reopen.
// See ruby_inline_items.go.
func collectInlinesRecursive(
	node *LayoutInputNode,
	data *InlineItemsData,
	text *strings.Builder,
	isRoot bool,
	rubyState *rubyCollectState,
) {
	for _, child := range node.Children() {
		if child.IsText() {
			// Use the text child's own style if set — for ordinary text
			// children this equals node.Style(), but text children pulled
			// up out of a `display: contents` element carry the contents
			// element's style here so inherited text properties (color,
			// font, line-height, white-space) still apply per CSS Display
			// 3 §3.2 — even when the immediate layout-parent (`node`) has
			// a different value (e.g. an enclosing `.red` span around a
			// contents div with `color: black`).
			textStyle := child.Style()
			if textStyle == nil {
				textStyle = node.Style()
			}
			collectTextNode(child, textStyle, data, text, rubyState)
			continue
		}

		// Anonymous inline boxes (no DOMNode) are accepted alongside real
		// element nodes. The only anonymous inline currently produced is the
		// `display:ruby` wrapper that `wrapBlockRubyAsTwoBox` generates as
		// the sole child of a `display:block ruby` principal box (mirrors
		// Blink's `LayoutRubyAsBlock` which creates an anonymous LayoutInline
		// with `display:ruby` as the IFC child — see
		// `core/layout/layout_ruby_as_block.cc` at SHA
		// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). That anonymous box must
		// still emit the open/close ruby column items so the line breaker
		// runs handleRuby on it just as it would on a real `<ruby>` element.
		if !child.IsElement() && !child.IsAnonymous() {
			continue
		}

		childStyle := child.Style()
		if childStyle == nil {
			continue
		}

		if child.IsBlockInInline() {
			appendBlockInInline(child, data, text)
			continue
		}

		// Out-of-flow elements (abs-pos, fixed) are not part of the inline
		// flow, but their static position is recorded during line layout.
		// Ported from Blink's InlineItem::kOutOfFlowPositioned.
		pos := childStyle.GetPosition()
		if pos == css.PositionAbsolute || pos == css.PositionFixed {
			offset := text.Len()
			data.Items = append(data.Items, &InlineItem{
				Type:        InlineItemOutOfFlow,
				StartOffset: offset,
				EndOffset:   offset,
				Node:        child.DOMNode,
				LayoutNode:  child,
				Style:       childStyle,
			})
			continue
		}

		display := childStyle.GetDisplay()

		// <br> elements always produce a forced line break, regardless of
		// CSS display. In Blink, HTMLBRElement always creates a LayoutBR
		// (a LayoutText subclass), so the `display` property cannot turn
		// <br> into an atomic inline-block. Mirror that here by classifying
		// <br> as a control break before the float/atomic branches.
		if child.DOMNode != nil && child.DOMNode.TagName == "br" {
			// CSS Ruby box-fixup: a `<br>` inside a ruby base/annotation is
			// removed entirely — no forced break and no space. WPT
			// ruby-line-break-suppression-001 renders `<ruby>a<br>b</ruby>`
			// as "ab", not "a b". A `<br>` contributes no character of its
			// own, so suppression drops it; a preserved `\n` (which IS a
			// character) is instead rewritten to a space in collectTextNode.
			// (Blink emits a space here — inline_items_builder.cc:800-802 @
			// 4883d11fef — but the WPT references match Gecko's drop-entirely
			// behavior, which is what our 0%-diff contract requires.)
			if rubyForcedBreakSuppressed(rubyState) {
				continue
			}
			if !data.IsTextCombine {
				data.appendForcedBreakCollapseWhitespace(text, child.DOMNode, childStyle)
				continue
			}
			// Combined text ignores a forced break: the <br> is set as a
			// space of the box's text, which is not collapsible
			// (inline_items_builder.cc:834-836 and :297-309 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			start := text.Len()
			text.WriteByte(' ')
			data.Items = append(data.Items, &InlineItem{Type: InlineItemText, StartOffset: start, EndOffset: text.Len(), Node: child.DOMNode, Style: node.Style(), endNotCollapsible: true})
			continue
		}

		// A <wbr> is a LayoutText too: a break opportunity, or a character
		// of combined text (InlineItemsBuilder::AppendText, core/layout/
		// inline/inline_items_builder.cc:610-622 @ a9f50e52, :613-625 @
		// feb46ee8).
		if child.DOMNode != nil && child.DOMNode.TagName == "wbr" {
			if data.IsTextCombine {
				start := text.Len()
				text.WriteRune(zeroWidthSpace)
				data.appendTextItem(text, start, child.DOMNode, node.Style())
			} else {
				data.appendBreakOpportunity(text, child.DOMNode, childStyle)
			}
			continue
		}

		// Floats within inline content.
		if childStyle.IsFloating() {
			data.isBisectLineBreakDisabled = true
			data.hasFloats = true
			if childStyle.GetInitialLetter().Set {
				data.isScoreLineBreakDisabled = true
			}
			offset := text.Len()
			data.Items = append(data.Items, &InlineItem{
				Type:        InlineItemFloat,
				StartOffset: offset,
				EndOffset:   offset,
				Node:        child.DOMNode,
				LayoutNode:  child,
				Style:       childStyle,
			})
			continue
		}

		// Block-level or atomic inline elements (inline-block, replaced,
		// inline-table, inline flow-root list-item). A pure `display: inline
		// list-item` is NOT atomic — Blink's LayoutInlineListItem derives
		// from LayoutInline (layout_inline_list_item.h @ 4883d11f), a true
		// inline box whose border and content fragment across lines; it
		// takes the open/close-tag path below. Only the `inline flow-root
		// list-item` variant is an atomic inline block container.
		// `inline-grid` (and `grid` when it appears as an
		// inline-formatting-context child) is also atomic per CSS Display 3
		// §2.2 — its principal box is a grid container that participates in
		// the line box as a single replaced-like inline.
		if display == css.DisplayBlock || display == css.DisplayFlex ||
			display == css.DisplayTable || display == css.DisplayGrid ||
			display == css.DisplayInlineBlock || display == css.DisplayInlineFlex ||
			display == css.DisplayInlineGrid ||
			display == css.DisplayInlineTable ||
			(display == css.DisplayInlineListItem && !childStyle.IsInlineBoxListItem()) {
			// Atomic inline — represented as U+FFFC.
			offset := text.Len()
			text.WriteRune(textpkg.ObjectReplacementCharacter)
			data.Items = append(data.Items, &InlineItem{
				Type:        InlineItemAtomicInline,
				StartOffset: offset,
				EndOffset:   text.Len(),
				Node:        child.DOMNode,
				LayoutNode:  child,
				Style:       childStyle,
			})
			continue
		}

		// Replaced elements (img, canvas, etc.) are atomic, and so is a
		// <button>: Blink creates a LayoutBlockFlow for it whatever its
		// display (html_button_element.cc:59-74 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which is atomic
		// inline-level when inline.
		if html.IsReplacedOrFormControl(child.DOMNode) {
			offset := text.Len()
			text.WriteRune(textpkg.ObjectReplacementCharacter)
			data.Items = append(data.Items, &InlineItem{
				Type:        InlineItemAtomicInline,
				StartOffset: offset,
				EndOffset:   text.Len(),
				Node:        child.DOMNode,
				LayoutNode:  child,
				Style:       childStyle,
			})
			continue
		}

		// CSS Writing Modes §7.3: An inline element whose writing mode is
		// orthogonal to its parent's (one is vertical, the other horizontal)
		// is promoted to an atomic inline — laid out in its own writing mode
		// and treated like display:inline-block in the parent's line.
		// Mirrors Blink's LayoutObject::IsAtomicInlineLevel() for orthogonal roots.
		if node.Style() != nil {
			parentWDM := NewWritingDirectionMode(node.Style())
			childWDM := NewWritingDirectionMode(childStyle)
			if childWDM.IsOrthogonalTo(parentWDM) {
				offset := text.Len()
				text.WriteRune(textpkg.ObjectReplacementCharacter)
				data.Items = append(data.Items, &InlineItem{
					Type:        InlineItemAtomicInline,
					StartOffset: offset,
					EndOffset:   text.Len(),
					Node:        child.DOMNode,
					LayoutNode:  child,
					Style:       childStyle,
				})
				continue
			}
		}

		// Inline element (span, em, a, etc.) — emit open/close tags.

		// CSS Writing Modes §2.2: Inject Unicode bidi control characters
		// for elements with unicode-bidi set. This follows Blink's approach
		// in InlineItemsBuilder::EnterInline: control chars are inserted
		// into TextContent so the UAX#9 algorithm (run by
		// ResolveBidiLevels) handles embedding/isolation correctly.
		data.enterInline(text, child, childStyle)

		// CSS Ruby — when entering a `<rt>` inside an enclosing
		// `<ruby>`, emit an annotation sub-line placeholder BEFORE the
		// `<rt>`'s OpenTag so ParseRubyInInlineItems can use it as the
		// boundary between the column's base content and the
		// annotation. Mirrors Blink
		// `core/layout/inline/inline_items_builder.cc:1550-1595`
		// (`IsInlineRubyText()` branch, @ 4883d11fef).
		if rubyState != nil && rubyState.hasColumn && childStyle.IsInlineRubyText() {
			emitRubyAnnotationPlaceholder(data, text, childStyle, child.DOMNode)
		}

		openOffset := text.Len()
		openTag := &InlineItem{
			Type:        InlineItemOpenTag,
			StartOffset: openOffset,
			EndOffset:   openOffset,
			Node:        child.DOMNode,
			DOMIndex:    child.DOMIndex,
			Style:       childStyle,
		}
		data.Items = append(data.Items, openTag)

		// CSS Ruby — `<rb>`/`<rbc>`/`<rtc>` are plain inlines per
		// Phase 1's UA stylesheet and stay transparent here;
		// ParseRubyInInlineItems treats their OpenTag/CloseTag pairs
		// as non-column-boundary items.
		var childRubyState *rubyCollectState
		switch {
		case childStyle.IsInlineRuby():
			childRubyState = &rubyCollectState{
				rubyStyle: childStyle,
				rubyNode:  child.DOMNode,
			}
			// Carry forced-break suppression depth from any enclosing
			// `<rt>` into the nested ruby — descendants of `<rt>`
			// continue to suppress `<br>`/`\n` regardless of how
			// many ruby boundaries they cross. Without this carry, a
			// `<ruby>` nested inside an outer `<rt>` resets the
			// counter to 0 and forced breaks in its subtree fire
			// when they shouldn't.
			if rubyState != nil {
				childRubyState.textNestingLevel = rubyState.textNestingLevel
			}
			// Entering the ruby column itself suppresses forced breaks in
			// its base content (not only inside `<rt>`). Mirrors Blink
			// `inline_items_builder.cc:1587-1588` @ 4883d11fef, where
			// IsInlineRuby increments ruby_text_nesting_level_ under the
			// kDisableForcedBreakInRubyColumn gate.
			childRubyState.textNestingLevel++
			childRubyState.hasColumn = true
			data.isScoreLineBreakDisabled = true
			childRubyState.currentColumnCheckpoint = openRubyColumn(
				data, text, childStyle, child.DOMNode, true, /* isPrimaryBase */
			)
		case rubyState != nil && rubyState.hasColumn && childStyle.IsInlineRubyText():
			rubyState.textNestingLevel++
			childRubyState = rubyState
		default:
			childRubyState = rubyState
			// Standalone ruby-family element (not wrapped in an enclosing
			// `<ruby>`): cascade.go gives `<rb>`/`<rbc>`/`<rtc>` and orphan
			// `<rt>` plain `display:inline`, but per CSS Ruby box-fixup they
			// form anonymous ruby bases, so forced breaks inside their
			// content are suppressed like inside a real ruby base. A
			// whitespace-only ruby box does not form a base (WPT
			// ruby-line-break-suppression-004), so gate on real content.
			// No direct Blink analog: Blink relies on parser/box-fixup to
			// assign ruby display types; louis14 detects these by tag here.
			if rubyState == nil && child.DOMNode != nil &&
				isRubyFamilyTag(child.DOMNode.TagName) &&
				rubyStandaloneFormsBase(child.DOMNode) {
				childRubyState = &rubyCollectState{textNestingLevel: 1}
			}
		}

		collectInlinesRecursive(child, data, text, false, childRubyState)

		if rubyState != nil && rubyState.hasColumn && childStyle.IsInlineRubyText() {
			rubyState.textNestingLevel--
		}

		// A ruby's last column closes before the ruby's own CloseTag, so
		// the tag is an item of the line the ruby is on, not of the
		// column: the ruby's inline box closes there, and what follows the
		// ruby is outside it. Mirrors the order of
		// blink::InlineItemsBuilderTemplate::ExitInline (core/layout/
		// inline/inline_items_builder.cc:1653-1671 the column, :1711 the
		// kCloseTag @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if childStyle.IsInlineRuby() {
			closeOrStripRubyColumn(
				data, text,
				data.movedCheckpoint(childRubyState.currentColumnCheckpoint),
				childStyle, child.DOMNode,
			)
		}

		closeOffset := text.Len()
		data.Items = append(data.Items, &InlineItem{
			Type:        InlineItemCloseTag,
			StartOffset: closeOffset,
			EndOffset:   closeOffset,
			Node:        child.DOMNode,
			Style:       childStyle,
		})
		if child.IsAnonymous() {
			// Walk back to this box's OpenTag by identity: collectTextNode
			// may have dropped earlier items, so an index taken before the
			// recursion is not stable.
			for i := len(data.Items) - 1; i >= 0; i-- {
				data.Items[i].inAnonymousInline = true
				if data.Items[i] == openTag {
					break
				}
			}
		}

		// An `<rt>`'s CloseTag belongs to the column its annotation closes:
		// the column closes after it, and the next one opens (ExitInline,
		// inline_items_builder.cc:1711-1738 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if rubyState != nil && rubyState.hasColumn && childStyle.IsInlineRubyText() {
			closeOrStripRubyColumn(
				data, text,
				data.movedCheckpoint(rubyState.currentColumnCheckpoint),
				rubyState.rubyStyle, rubyState.rubyNode,
			)
			rubyState.currentColumnCheckpoint = openRubyColumn(
				data, text, rubyState.rubyStyle, rubyState.rubyNode, false, /* isPrimaryBase */
			)
		}

		// Close the bidi contexts the element opened.
		data.exitBidiContext(text, child)

		continue
	}
}

// lastNonEmptyItemIsBlockInInline reports whether the last item with text
// content is a block-in-inline.
func lastNonEmptyItemIsBlockInInline(data *InlineItemsData) bool {
	item := lastNonEmptyItem(data)
	return item != nil && item.Type == InlineItemBlockInInline
}

// appendBlockInInline appends the block-in-inline item for wrapper. Before
// and after it is like around a forced break: a collapsible space ending
// the preceding text is removed, and one starting the following text
// collapses (collectTextNode). The item reads as U+FFFC in the text
// content. Mirrors InlineItemsBuilder::AppendBlockInInline
// (inline/inline_items_builder.cc:1307-1330 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func appendBlockInInline(wrapper *LayoutInputNode, data *InlineItemsData, text *strings.Builder) {
	data.isBisectLineBreakDisabled = true
	removeTrailingCollapsibleSpace(data, text)
	offset := text.Len()
	text.WriteRune(textpkg.ObjectReplacementCharacter)
	data.Items = append(data.Items, &InlineItem{
		Type:        InlineItemBlockInInline,
		StartOffset: offset,
		EndOffset:   text.Len(),
		LayoutNode:  wrapper,
		Style:       wrapper.Style(),
	})
}

// zeroWidthSpace is the text of a break opportunity.
const zeroWidthSpace = '\u200B'

// appendOpaque writes a control the builder injects, a bidi control or a
// <wbr>'s zero-width space, and records it as opaque to whitespace
// collapsing, like Blink's AppendOpaque items (core/layout/inline/
// inline_items_builder.cc:1356-1370 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (data *InlineItemsData) appendOpaque(text *strings.Builder, r rune) {
	data.opaqueToCollapsing = append(data.opaqueToCollapsing, text.Len())
	text.WriteRune(r)
}

// movedCheckpoint returns cp with the column's text where it is now: taking
// back a collapsible space before the column moves the isolate that opens
// it, which ends where the column's open item starts.
func (data *InlineItemsData) movedCheckpoint(cp rubyColumnCheckpoint) rubyColumnCheckpoint {
	cp.textLen = data.Items[cp.itemsLen].StartOffset - utf8.RuneLen(leftToRightIsolate)
	return cp
}

// isBreakOpportunity reports whether item is the control of a <wbr> or of a
// generated break opportunity (AppendBreakOpportunity). It has no fragment and
// is opaque to whitespace collapsing.
func (item *InlineItem) isBreakOpportunity() bool {
	return item.controlCharacter == zeroWidthSpace
}

// isTab reports whether item is a run of preserved tabs.
func (item *InlineItem) isTab() bool { return item.controlCharacter == '\t' }

// hasTextFragment reports whether item becomes a text fragment with glyphs on
// the line: text, and of the controls only a tab, whose shape result the line
// breaker makes as for text. A forced line break and a break opportunity have
// none (LineBreaker::HandleControlItem and LogicalLineBuilder::
// PlaceControlItem, core/layout/inline/line_breaker.cc:2944-2998 and
// logical_line_builder.cc:404-445 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :2980-3032 and :409-450 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (item *InlineItem) hasTextFragment() bool {
	return item.Type == InlineItemText || item.isTab()
}

// fragmentItemType is the type of item for the code that places and measures
// the fragments of a line: InlineItemText for every item that
// hasTextFragment, else its own.
func (item *InlineItem) fragmentItemType() InlineItemType {
	if item.hasTextFragment() {
		return InlineItemText
	}
	return item.Type
}

// isOpaqueToCollapsing reports whether whitespace collapses across item as if it
// were not there: it has no text content, or is a break opportunity
// (InlineItem::kOpaqueToCollapsing, core/layout/inline/inline_item.h:58 @
// a9f50e52).
func (item *InlineItem) isOpaqueToCollapsing() bool {
	return item.StartOffset == item.EndOffset || item.isBreakOpportunity()
}

// isOpaqueForTextProcessing reports whether item is between two texts as if it
// were not there: it has no characters, as an item out of flow. The items of a
// ruby column have characters in Blink's text (InlineItem::
// IsOpaqueForTextProcessing, core/layout/inline/inline_item.h:103 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (item *InlineItem) isOpaqueForTextProcessing() bool {
	return item.StartOffset == item.EndOffset && item.Type != InlineItemOpenRubyColumn && item.Type != InlineItemCloseRubyColumn
}

// startOfText returns the offset after the collapsible spaces that start the
// paragraph. Blink's text does not have them (InlineItemsBuilder::
// AppendCollapseWhitespace, core/layout/inline/inline_items_builder.cc:885-889
// @ a9f50e52, :889-893 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (data *InlineItemsData) startOfText() int {
	for _, item := range data.Items {
		if item.isOpaqueToCollapsing() {
			continue
		}
		if item.Type != InlineItemText || cssPreservesWhitespace(item.Style) {
			return item.StartOffset
		}
		if rest := strings.TrimLeftFunc(data.TextContent[item.StartOffset:item.EndOffset], textpkg.IsCollapsibleSpace); rest != "" {
			return item.EndOffset - len(rest)
		}
	}
	return len(data.TextContent)
}

// isInBlinkItems reports whether item i is an item in Blink too. White space
// without a LayoutText is not, nor are the spaces that start the paragraph where
// their bidi level cut them off the rest of their text.
func (data *InlineItemsData) isInBlinkItems(i int) bool {
	item := data.Items[i]
	if item.withoutLayoutText {
		return false
	}
	if item.Type != InlineItemText || i+1 == len(data.Items) || item.EndOffset > data.startOfText() {
		return true
	}
	next := data.Items[i+1]
	return next.Type != InlineItemText || next.Node != item.Node
}

// placeInBlinkItems returns place without what Blink's items lack: the items
// that are only here, and the spaces that start the paragraph. Two places that
// are one in Blink become equal.
func (data *InlineItemsData) placeInBlinkItems(place InlineItemTextIndex) InlineItemTextIndex {
	for place.ItemIndex < len(data.Items) && !data.isInBlinkItems(place.ItemIndex) {
		place.ItemIndex++
	}
	place.TextOffset = max(place.TextOffset, data.startOfText())
	return place
}

// lastNonEmptyItem returns the last item with text content that is not opaque
// to whitespace collapsing, or nil.
func lastNonEmptyItem(data *InlineItemsData) *InlineItem {
	for i := len(data.Items) - 1; i >= 0; i-- {
		if item := data.Items[i]; !item.isOpaqueToCollapsing() {
			return item
		}
	}
	return nil
}

// lastCollapsibleSpace returns the byte offset of a collapsible space that
// ends text's content, looking past the bidi controls injected after it
// (data.opaqueToCollapsing): the last item with content is a text item whose
// white-space collapses and which ends in a space. Mirrors InlineItemsBuilder's
// LastItemToCollapseWith, which skips kOpaqueToCollapsing items, and that
// item's end collapse type (core/layout/inline/inline_items_builder.cc:216-226
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a preserved space's item, and a
// <br>'s in combined text, keep the default kNotCollapsible
// (inline_item.h:307 @ same SHA).
func lastCollapsibleSpace(data *InlineItemsData, text string) (int, bool) {
	end := len(text)
	for k := len(data.opaqueToCollapsing) - 1; k >= 0 && end > 0; k-- {
		_, size := utf8.DecodeLastRuneInString(text[:end])
		if data.opaqueToCollapsing[k] != end-size {
			break
		}
		end -= size
	}
	item := lastNonEmptyItem(data)
	if end == 0 || text[end-1] != ' ' || item == nil || item.EndOffset != end || item.Type != InlineItemText || item.endNotCollapsible {
		return 0, false
	}
	if item.Style != nil && item.Style.GetWhiteSpace().ShouldPreserveWhiteSpaces() {
		return 0, false
	}
	return end - 1, true
}

// removeTrailingCollapsibleSpace drops a collapsible space that ends the
// text content, past any injected bidi controls, shifting the offsets
// after it (InlineItemsBuilder::RemoveTrailingCollapsibleSpaceIfExists and
// RemoveTrailingCollapsibleSpace,
// core/layout/inline/inline_items_builder.cc:1382-1425 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func removeTrailingCollapsibleSpace(data *InlineItemsData, text *strings.Builder) {
	s := text.String()
	at, ok := lastCollapsibleSpace(data, s)
	if !ok {
		return
	}
	text.Reset()
	text.WriteString(s[:at])
	text.WriteString(s[at+1:])
	for _, item := range data.Items {
		if item.StartOffset > at {
			item.StartOffset--
		}
		if item.EndOffset > at {
			item.EndOffset--
		}
	}
	for k, off := range data.opaqueToCollapsing {
		if off > at {
			data.opaqueToCollapsing[k] = off - 1
		}
	}
}

// shouldRemoveNewline says whether a collapsible newline between before and
// after is removed rather than made a space: beside a ZERO WIDTH SPACE
// (ShouldRemoveNewline, core/layout/inline/inline_items_builder.cc:104-163 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, whose East Asian Width rules are
// compiled out).
func shouldRemoveNewline(before, after string) bool {
	zwsp := string(zeroWidthSpace)
	return strings.HasSuffix(before, zwsp) || strings.HasPrefix(after, zwsp)
}

// forcedBreaksToSpaces rewrites the newlines of text whose forced breaks are
// suppressed to spaces.
var forcedBreaksToSpaces = strings.NewReplacer("\n", " ", "\r", " ")

// collectTextNode adds a text node's content to the inline items,
// performing CSS white-space collapsing.
// rubyState is non-nil when this text node is inside a `<ruby>`;
// preserved `\n` forced breaks are rewritten to spaces while inside a ruby
// column (rubyForcedBreakSuppressed) or a box of combined text
// (InlineItemsData.IsTextCombine).
func collectTextNode(
	layoutText *LayoutInputNode,
	parentStyle *css.Style,
	data *InlineItemsData,
	text *strings.Builder,
	rubyState *rubyCollectState,
) {
	node := layoutText.DOMNode
	if len(node.Text) == 0 {
		return
	}

	// Determine white-space handling.
	whiteSpace := css.WhiteSpaceNormal
	if parentStyle != nil {
		whiteSpace = parentStyle.GetWhiteSpace()
	}

	preserveNewlines := whiteSpacePreservesBreaks(whiteSpace)
	collapseSpaces := !whiteSpace.ShouldPreserveWhiteSpaces()

	// Read the source, as Blink's InlineItemsBuilder does: the parser makes
	// spaces of the newlines of node.Text, which preserved white space keeps
	// and the segment break rules of collapsible newlines look for.
	content := originalText(node)
	// The parser also makes a space of a form feed written as itself, which
	// CSS does not collapse; keep doing so where newlines collapse. One
	// written as a character reference is in node.Text too.
	if node.RawText != "" && !preserveNewlines && !strings.Contains(node.Text, "\f") {
		content = strings.ReplaceAll(content, "\f", " ")
	}

	startOffset := text.Len()

	// The items hold the text as text-transform makes it, so that it is
	// measured, broken and painted transformed: Blink's inline items are
	// built from LayoutText::TransformedText (InlineItemsBuilder,
	// core/layout/inline/inline_items_builder.cc:625-640 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	content = data.transformLayoutText(layoutText, parentStyle, content)

	// A ruby column and combined text do not break at a preserved newline:
	// it is set as a space here, so the white-space branches below never
	// emit an InlineItemControl for it (rubyForcedBreakSuppressed has the
	// ruby gate; Blink's should_not_preserve_newline holds both,
	// core/layout/inline/inline_items_builder.cc:676-682 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :678-684 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Where spaces are preserved
	// too, Blink does this after the transform (InlineItemsBuilder::
	// AppendPreserveWhitespace, :1086-1110 @ feb46ee8; :1081-1105 @
	// a9f50e52), so text-transform never sees the space: under full-width
	// it stays U+0020. Where newlines collapse they stay newlines here, for
	// the segment break rules.
	if preserveNewlines && (data.IsTextCombine || rubyForcedBreakSuppressed(rubyState)) {
		content = forcedBreaksToSpaces.Replace(content)
	}

	// Whether the text of this node ends in a space standing for a newline.
	endCollapsibleNewline := false

	if !collapseSpaces {
		data.appendPreserveWhitespace(text, node, parentStyle, content)
		return
	}

	// A node of only ASCII white space is one collapsible space, its
	// form feeds and vertical tabs included. Blink makes no LayoutText
	// for most such text (Text::TextLayoutObjectIsNeeded,
	// core/dom/text.cc:294-323 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a form feed in it
	// is not content; louis14 keeps the node and cannot tell here
	// which of it Blink keeps (after inline content that does not end
	// in white space, where Blink would shape the form feed). Where
	// breaks are preserved Blink always makes the LayoutText.
	if !preserveNewlines && containsOnlyWhitespaceOrEmpty(content) {
		if strings.Contains(content, "\n") {
			content = "\n"
		} else {
			content = " "
		}
	}

	// Collapse whitespace per CSS 2.1 §16.6.1 and CSS Text 3 §4.1,
	// a run of white space at a time, as InlineItemsBuilder::
	// AppendCollapseWhitespace does (core/layout/inline/
	// inline_items_builder.cc:802-1002 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// - Sequences of spaces/tabs collapse to a single space.
	// - Newlines collapse to a space (unless preserve-newlines), or to
	//   nothing where the segment break rules remove them.
	inRun := func(r rune) bool {
		return textpkg.IsCollapsibleSpace(r) && !(preserveNewlines && r == '\n')
	}
	for rest := content; rest != ""; {
		atStart := len(rest) == len(content)
		if rest[0] == '\n' && preserveNewlines {
			// Forced line break.
			if text.Len() > startOffset {
				data.appendTextItem(text, startOffset, node, parentStyle)
			}
			data.appendForcedBreakCollapseWhitespace(text, node, parentStyle)
			startOffset = text.Len()
			rest = rest[1:]
			continue
		}

		after := strings.TrimLeftFunc(rest, inRun)
		run := rest[:len(rest)-len(after)]
		// Only a line feed is a segment break, a carriage return is not
		// (MoveToEndOfCollapsibleSpaces, inline_items_builder.cc:201-214
		// @ a9f50e52).
		newline := !preserveNewlines && strings.Contains(run, "\n")

		// What starts the node meets the end of the text before it.
		collapsed := false
		if atStart {
			// Check if the text so far ends with a space. After a
			// block-in-inline is like after a forced break: a leading
			// space collapses (InlineItemsBuilder::AppendBlockInInline
			// sets the item's end collapse type to collapsible,
			// inline/inline_items_builder.cc:1314-1316 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			s := text.String()
			at, endsInSpace := lastCollapsibleSpace(data, s)
			collapsed = endsInSpace || lastNonEmptyItemIsBlockInInline(data)
			last := lastNonEmptyItem(data)
			switch {
			case endsInSpace && (newline || last.endCollapsibleNewline) && shouldRemoveNewline(s[:at], after):
				// A newline in that space or in this run takes the space
				// with it where the segment break rules remove it.
				removeTrailingCollapsibleSpace(data, text)
				startOffset = text.Len()
			case run != "" && collapsed && !shouldAutoWrap(last.Style) && shouldAutoWrap(parentStyle):
				// The space that stays does not wrap, the ones that
				// collapse into it do: "collapsed spaces are zero advance
				// width, invisible, but retain their soft wrap opportunity"
				// (inline_items_builder.cc:861-882 @ a9f50e52, :865-886 @
				// feb46ee808abee961e9321277b70b55697d3f8ad).
				data.appendGeneratedBreakOpportunity(text, node, parentStyle)
				startOffset = text.Len()
			}
		}

		switch {
		case run == "":
			// Text up to the next white space.
			n := strings.IndexFunc(rest, textpkg.IsCollapsibleSpace)
			if n < 0 {
				n = len(rest)
			}
			text.WriteString(rest[:n])
			rest = rest[n:]
			continue
		case newline && shouldRemoveNewline(text.String(), after):
		case !collapsed:
			text.WriteByte(' ')
			endCollapsibleNewline = newline && after == ""
		}
		rest = after
	}

	if text.Len() > startOffset {
		item := data.appendTextItem(text, startOffset, node, parentStyle)
		item.endCollapsibleNewline = endCollapsibleNewline
		item.withoutLayoutText = !data.textLayoutObjectIsNeeded(layoutText)
	} else if n := len(data.Items); n > 0 && content != "" {
		data.Items[n-1].collapsedTextAfter = true
	}
}

const (
	// The bidi controls LRI, RLI, FSI and PDI.
	leftToRightIsolate    = '\u2066'
	rightToLeftIsolate    = '\u2067'
	firstStrongIsolate    = '\u2068'
	popDirectionalIsolate = '\u2069'
)

// bidiControls returns the controls that open and close a box's bidi
// contexts for its unicode-bidi and direction, outermost first, per the CSS
// Writing Modes §2.4 injection table (Blink's EnterInline, core/layout/
// inline/inline_items_builder.cc:1546-1585 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	unicode-bidi      ltr        rtl        close
//	embed             LRE        RLE        PDF
//	isolate           LRI        RLI        PDI
//	bidi-override     LRO        RLO        PDF
//	isolate-override  FSI+LRO    FSI+RLO    PDF+PDI
//	plaintext         FSI        FSI        PDI
func bidiControls(style *css.Style) []bidiContext {
	v, _ := style.Get("unicode-bidi")
	if v == "" || v == "normal" {
		return nil
	}
	rtl := style.GetDirection() == css.DirectionRTL
	pick := func(ltr, r rune) rune {
		if rtl {
			return r
		}
		return ltr
	}
	override := bidiContext{enter: pick('\u202D', '\u202E'), exit: '\u202C'}                                 // LRO/RLO … PDF
	isolate := bidiContext{enter: pick(leftToRightIsolate, rightToLeftIsolate), exit: popDirectionalIsolate} // LRI/RLI … PDI
	firstStrong := bidiContext{enter: firstStrongIsolate, exit: popDirectionalIsolate}                       // FSI … PDI
	switch v {
	case "plaintext":
		return []bidiContext{firstStrong}
	case "embed":
		return []bidiContext{{enter: pick('\u202A', '\u202B'), exit: '\u202C'}} // LRE/RLE … PDF
	case "isolate":
		return []bidiContext{isolate}
	case "bidi-override":
		return []bidiContext{override}
	case "isolate-override":
		return []bidiContext{firstStrong, override}
	}
	return nil
}

// enterInline opens the bidi contexts of an inline box (Blink's
// InlineItemsBuilder::EnterInline).
func (data *InlineItemsData) enterInline(text *strings.Builder, node *LayoutInputNode, style *css.Style) {
	if style == nil {
		return
	}
	for _, c := range bidiControls(style) {
		data.enterBidiContext(text, node, c.enter, c.exit)
	}
}

// enterBlock opens the block container's own bidi context. Only an override
// needs one: the block's direction is the paragraph level, and embed,
// isolate and plaintext are handled there (Blink's
// InlineItemsBuilder::EnterBlock, inline_items_builder.cc:1492-1535 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (data *InlineItemsData) enterBlock(text *strings.Builder, style *css.Style) {
	if style == nil {
		return
	}
	if v, _ := style.Get("unicode-bidi"); v == "bidi-override" || v == "isolate-override" {
		controls := bidiControls(style)
		override := controls[len(controls)-1] // LRO/RLO … PDF
		data.enterBidiContext(text, nil, override.enter, override.exit)
	}
}

// exitBlock closes the block container: its bidi context, then the collapsible
// space that ends its text (InlineItemsBuilder::ExitBlock, core/layout/inline/
// inline_items_builder.cc:1639-1646 @ a9f50e52, :1635-1642 @ feb46ee8).
func (data *InlineItemsData) exitBlock(text *strings.Builder) {
	data.exitBidiContext(text, nil)
	removeTrailingCollapsibleSpace(data, text)
}

// enterBidiContext writes enter and pushes its context (Blink's
// InlineItemsBuilder::EnterBidiContext, inline_items_builder.cc:1471-1479).
func (data *InlineItemsData) enterBidiContext(text *strings.Builder, node *LayoutInputNode, enter, exit rune) {
	data.appendOpaque(text, enter)
	data.bidiContext = append(data.bidiContext, bidiContext{node: node, enter: enter, exit: exit})
}

// exitBidiContext closes the contexts node opened (Blink's
// InlineItemsBuilder::Exit, inline_items_builder.cc:1744-1749).
func (data *InlineItemsData) exitBidiContext(text *strings.Builder, node *LayoutInputNode) {
	for n := len(data.bidiContext); n > 0 && data.bidiContext[n-1].node == node; n-- {
		data.appendOpaque(text, data.bidiContext[n-1].exit)
		data.bidiContext = data.bidiContext[:n-1]
	}
}

// appendForcedBreak appends a forced line break. A forced break is a UAX#9
// paragraph separator, which ends every embedding, so the open bidi
// contexts are closed before it and reopened after it
// (InlineItemsBuilder::AppendForcedBreak, inline_items_builder.cc:1180-1216
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// https://drafts.csswg.org/css-writing-modes-3/#bidi-embedding-breaks).
func (data *InlineItemsData) appendForcedBreak(text *strings.Builder, node *html.Node, style *css.Style) {
	data.isBisectLineBreakDisabled = true
	for i := len(data.bidiContext) - 1; i >= 0; i-- {
		data.appendOpaque(text, data.bidiContext[i].exit)
	}
	start := text.Len()
	text.WriteByte('\n')
	data.Items = append(data.Items, &InlineItem{Type: InlineItemControl, TextType: TextItemForcedLineBreak, StartOffset: start, EndOffset: text.Len(), Node: node, Style: style})
	for _, c := range data.bidiContext {
		data.appendOpaque(text, c.enter)
	}
}

// appendTextItem appends the text item of the content of text from start on.
func (data *InlineItemsData) appendTextItem(text *strings.Builder, start int, node *html.Node, style *css.Style) *InlineItem {
	item := &InlineItem{Type: InlineItemText, StartOffset: start, EndOffset: text.Len(), Node: node, Style: style}
	data.Items = append(data.Items, item)
	return item
}

// appendFlowControl appends the control item of the content of text from start
// on, which is made of c.
func (data *InlineItemsData) appendFlowControl(text *strings.Builder, start int, c rune, node *html.Node, style *css.Style) *InlineItem {
	item := data.appendTextItem(text, start, node, style)
	item.Type, item.TextType, item.controlCharacter = InlineItemControl, TextItemFlowControl, c
	return item
}

// appendBreakOpportunity appends a zero-width space after which the line can
// end, and which is opaque to whitespace collapsing (InlineItemsBuilder::
// AppendBreakOpportunity, core/layout/inline/inline_items_builder.cc:1228-1236
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1233-1241 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (data *InlineItemsData) appendBreakOpportunity(text *strings.Builder, node *html.Node, style *css.Style) *InlineItem {
	start := text.Len()
	data.appendOpaque(text, zeroWidthSpace)
	return data.appendFlowControl(text, start, zeroWidthSpace, node, style)
}

// appendGeneratedBreakOpportunity appends a break opportunity that no element
// stands for (InlineItemsBuilder::AppendGeneratedBreakOpportunity, core/layout/
// inline/inline_items_builder.cc:329-339 @ a9f50e52, :334-344 @ feb46ee8).
// Blink returns for SVG text, whose items this builder does not make.
func (data *InlineItemsData) appendGeneratedBreakOpportunity(text *strings.Builder, node *html.Node, style *css.Style) {
	data.appendBreakOpportunity(text, node, style).isGeneratedForLineBreak = true
}

// appendPreserveWhitespace appends the items of content, whose white space is
// preserved: a newline is a forced break, a run of tabs a control item, and the
// rest is text. The line can end after the spaces that begin it
// (InlineItemsBuilder::AppendPreserveWhitespace, core/layout/inline/
// inline_items_builder.cc:1058-1154 @ a9f50e52, :1063-1159 @ feb46ee8). A
// carriage return and a form feed, which are control items in Blink, stay part
// of the text.
func (data *InlineItemsData) appendPreserveWhitespace(text *strings.Builder, node *html.Node, style *css.Style, content string) {
	for rest := content; rest != ""; {
		start := text.Len()
		if data.shouldInsertBreakOpportunityAfterLeadingPreservedSpaces(text.String(), rest, style) {
			after := strings.TrimLeft(rest, " ")
			text.WriteString(rest[:len(rest)-len(after)])
			data.appendTextItem(text, start, node, style)
			data.appendGeneratedBreakOpportunity(text, node, style)
			rest = after
			continue
		}
		switch rest[0] {
		case '\n':
			data.appendForcedBreak(text, node, style)
			rest = rest[1:]
		case '\t':
			after := strings.TrimLeft(rest, "\t")
			text.WriteString(rest[:len(rest)-len(after)])
			data.appendFlowControl(text, start, '\t', node, style)
			data.isScoreLineBreakDisabled = true
			rest = after
		default:
			n := strings.IndexAny(rest, "\n\t")
			if n < 0 {
				n = len(rest)
			}
			text.WriteString(rest[:n])
			data.appendTextItem(text, start, node, style)
			rest = rest[n:]
		}
	}
}

// shouldInsertBreakOpportunityAfterLeadingPreservedSpaces reports whether rest,
// preserved text to add after s, starts with the spaces that begin the text or
// a line after a forced break, and can wrap (InlineItemsBuilder::
// ShouldInsertBreakOpportunityAfterLeadingPreservedSpaces, core/layout/inline/
// inline_items_builder.cc:1006-1029 @ a9f50e52, :1011-1034 @ feb46ee8).
func (data *InlineItemsData) shouldInsertBreakOpportunityAfterLeadingPreservedSpaces(s, rest string, style *css.Style) bool {
	return !data.IsTextCombine && shouldAutoWrap(style) && rest[0] == ' ' &&
		(s == "" || s[len(s)-1] == '\n')
}

// appendForcedBreakCollapseWhitespace appends a forced line break after
// removing the collapsible space before it (InlineItemsBuilder::
// AppendForcedBreakCollapseWhitespace, core/layout/inline/
// inline_items_builder.cc:1218-1225 @ a9f50e52, :1223-1230 @ feb46ee8).
func (data *InlineItemsData) appendForcedBreakCollapseWhitespace(text *strings.Builder, node *html.Node, style *css.Style) {
	removeTrailingCollapsibleSpace(data, text)
	data.appendForcedBreak(text, node, style)
}

// IsReplacedElement returns true for elements that are replaced
// (have intrinsic dimensions, laid out as atomic inlines). Delegates to
// html.IsReplacedElement, so an <img> showing fallback content (a
// LayoutBlockFlow in Blink) is not replaced.
//
// Callers MUST guard with `node != nil` before invoking. This function
// dereferences `node.TagName` without a nil check by design: it encodes
// the louis14 analog of Blink's "LayoutObject is never null" invariant.
// Blink dispatches `LayoutObject::IsReplaced()` on a real LayoutObject
// so the nil case is unreachable in its type system; louis14 uses
// *html.Node, which IS nilable for anonymous boxes (no DOM element),
// so callers carry the same guarantee explicitly. Every production
// caller follows the pattern `node != nil && IsReplacedElement(node)`
// — see e.g. pkg/layout/inline_layout.go, flex_layout.go,
// block_layout.go, out_of_flow_layout.go, inline_item.go itself
// (including IsTransformableBox below), and
// pkg/render/paint_layer.go's transform-collection branch.
//
// Do NOT "fix" the lack of a nil case by adding `if node == nil {
// return false }` here — that would diverge from both Blink's shape
// (which has no such guard because it doesn't need one) and the
// established louis14 caller-side convention.
func IsReplacedElement(node *html.Node) bool {
	return html.IsReplacedElement(node)
}

// IsTransformableBox reports whether the given box accepts CSS
// transform / translate / rotate / scale per CSS Transforms Level 1
// §3 "transformable element"
// (https://www.w3.org/TR/css-transforms-1/#transformable-element):
//
//	"...all elements whose layout is governed by the CSS box model
//	 except for non-replaced inline boxes, table-column boxes, and
//	 table-column-group boxes..."
//
// Returns false for non-replaced inline-level boxes (`display: inline`,
// `display: ruby`, `display: ruby-text`). Returns true for everything
// else, including atomic inline-level boxes (`inline-block`,
// `inline-flex`, `inline-grid`, `inline-table`, `inline-list-item`) and
// replaced inline elements (img, video, etc. — atomic inlines per
// CSS Display 3 §2.2 even though their computed `display` may still
// resolve to `inline`). Ruby and ruby-text fall under "non-replaced
// inline boxes" because they generate inline-level boxes (Blink models
// them via LayoutInline).
//
// louis14's GetDisplay() doesn't currently recognize `display:
// table-column` / `display: table-column-group` as distinct display
// values — they fall through to the default. Those would also need
// to be gated here per the spec when louis14 grows native column
// support.
//
// Mirrors the `!object.IsBox()` short-circuit of Blink's `NeedsTransform`
// at
// third_party/blink/renderer/core/paint/paint_property_tree_builder.cc:1310
// (function spans :1299-:1319) at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
// This is ONE of NeedsTransform's five branches — backface-visibility:hidden,
// transform animations, and preserve-3d also create paint-property
// transform nodes in Blink, and louis14 doesn't yet model those
// pathways into stacking-context creation (separate gap, not in
// LOU-156's scope). An earlier version of louis14 cited
// `LayoutObject::HasTransformRelatedProperty()` as the gate; that
// was incorrect at the pinned SHA — that method is a style-flag
// query, not a transformability gate. SVG elements are handled by
// their own paint paths (svg_*painter.go) and don't reach this
// predicate.
//
// The `node != nil` guard mirrors louis14's caller-side analog to
// Blink's "LayoutObject is never null" type-system invariant — see
// IsReplacedElement above. Anonymous inline boxes (Node==nil, no DOM
// element) fall through to `return false`, matching Blink's outcome
// for LayoutInline.
func IsTransformableBox(s *css.Style, node *html.Node) bool {
	if s == nil {
		return true
	}
	switch s.GetDisplay() {
	case css.DisplayInline, css.DisplayRuby, css.DisplayRubyText:
		if html.IsReplacedOrFormControl(node) {
			return true
		}
		return false
	}
	return true
}
