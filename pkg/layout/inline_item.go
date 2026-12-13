package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/html"
	textpkg "louis14/pkg/text"
	"strings"
	"unicode"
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
	// InlineItemControl is a control character (forced line break, tab).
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

// InlineItem is a segment of inline content within a formatting context.
// Items reference ranges within InlineItemsData.TextContent.
//
// Ported from Blink's InlineItem (inline_item.h).
type InlineItem struct {
	Type InlineItemType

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

	// opaqueToCollapsing holds, in ascending order, the TextContent byte
	// offsets of the bidi controls injectBidiControlChars wrote while the
	// items were collected: Blink's kOpaqueToCollapsing AppendOpaque items,
	// which whitespace collapsing looks past (lastCollapsibleSpace). Valid
	// only during collection; StripBidiControls removes the controls.
	opaqueToCollapsing []int
}

// CollectInlines performs a depth-first scan of the layout subtree rooted at
// the given block container, flattening inline content into an InlineItemsData.
//
// This is Phase 1a of Blink's inline pre-layout pipeline.
func CollectInlines(node *LayoutInputNode) *InlineItemsData {
	data := &InlineItemsData{ContainerStyle: node.Style(), IsTextCombine: node.IsTextCombine()}
	var b strings.Builder
	collectInlinesRecursive(node, data, &b, true, nil)
	data.opaqueToCollapsing = nil // collection-only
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
			collectTextNode(child.DOMNode, textStyle, data, text, rubyState)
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
			br := &InlineItem{Type: InlineItemControl, StartOffset: text.Len(), Node: child.DOMNode, Style: childStyle}
			if data.IsTextCombine {
				// Combined text ignores a forced break: the <br> is set
				// as a space of the box's text (inline_items_builder.cc:
				// 834-836 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
				br.Type, br.Style = InlineItemText, node.Style()
				text.WriteByte(' ')
			} else {
				text.WriteByte('\n')
			}
			br.EndOffset = text.Len()
			data.Items = append(data.Items, br)
			continue
		}

		// Floats within inline content.
		if childStyle.IsFloating() {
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
			text.WriteRune('\uFFFC')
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
			text.WriteRune('\uFFFC')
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
				text.WriteRune('\uFFFC')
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
		// in InlineItemsBuilder::InsertBidiOverride/InsertBidiIsolate:
		// control chars are inserted into TextContent so the UAX#9 algorithm
		// (run by ResolveBidiLevels) handles embedding/isolation correctly.
		injectBidiControlChars(childStyle, data, text, true /* isOpen */)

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
				childRubyState.currentColumnCheckpoint,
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
				rubyState.currentColumnCheckpoint,
				rubyState.rubyStyle, rubyState.rubyNode,
			)
			rubyState.currentColumnCheckpoint = openRubyColumn(
				data, text, rubyState.rubyStyle, rubyState.rubyNode, false, /* isPrimaryBase */
			)
		}

		// Inject closing bidi control characters.
		injectBidiControlChars(childStyle, data, text, false /* isOpen */)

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
	removeTrailingCollapsibleSpace(data, text)
	offset := text.Len()
	text.WriteRune('\uFFFC')
	data.Items = append(data.Items, &InlineItem{
		Type:        InlineItemBlockInInline,
		StartOffset: offset,
		EndOffset:   text.Len(),
		LayoutNode:  wrapper,
		Style:       wrapper.Style(),
	})
}

// appendOpaque writes a bidi control the builder injects and records it as
// opaque to whitespace collapsing, like Blink's AppendOpaque kBidiControl
// items (core/layout/inline/inline_items_builder.cc:1356-1370 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (data *InlineItemsData) appendOpaque(text *strings.Builder, r rune) {
	data.opaqueToCollapsing = append(data.opaqueToCollapsing, text.Len())
	text.WriteRune(r)
}

// lastNonEmptyItem returns the last item with text content, or nil.
func lastNonEmptyItem(data *InlineItemsData) *InlineItem {
	for i := len(data.Items) - 1; i >= 0; i-- {
		if item := data.Items[i]; item.StartOffset != item.EndOffset {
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
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a preserved space's item keeps
// the default kNotCollapsible (inline_item.h:307 @ same SHA).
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
	if end == 0 || text[end-1] != ' ' || item == nil || item.EndOffset != end || item.Type != InlineItemText {
		return 0, false
	}
	if item.Style != nil && whiteSpacePreservesWhitespace(item.Style.GetWhiteSpace()) {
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

// isAllVerticalScript reports whether content consists entirely of runes from
// scripts natively written vertically (Mongolian, Phags-Pa) plus ASCII
// whitespace. Used to decide whether to collapse text-orientation values to
// `sideways` for this run — see collectTextNode.
func isAllVerticalScript(content string) bool {
	sawVerticalScript := false
	for _, r := range content {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		if !textpkg.IsVerticalScriptCharacter(r) {
			return false
		}
		sawVerticalScript = true
	}
	return sawVerticalScript
}

// applyCollectionTextTransform applies measurable text-transform values at
// collection time via the shared css.ApplyMeasurableTextTransform mapping.
func applyCollectionTextTransform(content string, style *css.Style) string {
	if style == nil {
		return content
	}
	return css.ApplyMeasurableTextTransform(content, style.GetTextTransform())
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
	node *html.Node,
	parentStyle *css.Style,
	data *InlineItemsData,
	text *strings.Builder,
	rubyState *rubyCollectState,
) {
	content := node.Text
	if len(content) == 0 {
		return
	}

	// CSS 2.1 §16.6.1 `pre-line`: collapse runs of spaces/tabs into a
	// single space but PRESERVE source-text newlines. The HTML parser
	// collapses newlines into spaces in node.Text (per HTML 13.2.5.34
	// "After head" insertion mode whitespace handling), so we have to
	// substitute node.RawText to see the original newlines. The
	// per-rune collapseSpaces loop below then handles the
	// space-collapse + newline-as-control-break decisions correctly.
	// Mirrors Blink's InlineItemsBuilder which always reads from the
	// pre-collapse text storage (`text_content_` is built from the
	// original source) and applies CSS white-space rules at item-
	// collection time. See core/layout/inline/inline_items_builder.cc
	// at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	whiteSpaceHint := "normal"
	if parentStyle != nil {
		if ws, ok := parentStyle.Get("white-space"); ok {
			whiteSpaceHint = ws
		}
	}
	if whiteSpaceHint == "pre-line" && node.RawText != "" {
		content = node.RawText
	}

	// CSS Ruby — forced breaks inside `<rt>` (or any descendant) are
	// rewritten to spaces at item-collection time so the existing
	// whitespace-handling branches below never emit InlineItemControl
	// for these newlines. Mirrors Blink
	// `core/layout/inline/inline_items_builder.cc:74,1068`
	// (`kDisableForcedBreakInRubyColumn` gate, @ 4883d11fef). The
	// RawText override (for `white-space: pre`/`pre-wrap`) is applied
	// at its use site below.
	// Combined text does not preserve a newline either (:389-391, :679-685,
	// :1102-1106 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	suppressForcedBreaks := data.IsTextCombine || rubyForcedBreakSuppressed(rubyState)
	if suppressForcedBreaks {
		content = forcedBreaksToSpaces.Replace(content)
	}

	// CSS Writing Modes §5.1 interop: for scripts natively written vertically
	// (Mongolian, Phags-Pa) the font's vertical metrics equal its horizontal
	// metrics, so `mixed`, `upright`, and `sideways` produce the same visual.
	// We mirror Blink's font-driven convergence at the style level by treating
	// all-vertical-script text runs as text-orientation: sideways — downstream
	// baseline selection, measurement, and painting then take the unified path.
	if parentStyle != nil && isAllVerticalScript(content) {
		if to, _ := parentStyle.Get("text-orientation"); to != "sideways" {
			clone := parentStyle.Clone()
			clone.Set("text-orientation", "sideways")
			// The font's orientation changed, so re-build it, as Blink's
			// ComputedStyleBuilder::UpdateFontOrientation does
			// (core/style/computed_style.cc:3274-3287 @
			// 5992657f556bcd9d207a4aca187488462f027cab).
			clone.UpdateFont(nil)
			parentStyle = clone
		}
	}

	// Determine white-space handling.
	whiteSpace := "normal"
	if parentStyle != nil {
		if ws, ok := parentStyle.Get("white-space"); ok {
			whiteSpace = ws
		}
	}

	preserveNewlines := whiteSpace == "pre" || whiteSpace == "pre-wrap" || whiteSpace == "pre-line" || whiteSpace == "break-spaces"
	collapseSpaces := whiteSpace == "normal" || whiteSpace == "nowrap" || whiteSpace == "pre-line"

	startOffset := text.Len()

	// CSS Text 3 §2.1: text-transform applies at item-collection time so
	// MEASUREMENT sees the transformed text — Blink transforms in
	// InlineItemsBuilder (core/layout/inline/inline_items_builder.cc
	// TransformText path @ 4883d11f), not at paint. Applied after the final
	// text source is chosen (node.Text vs node.RawText) so preserved-
	// whitespace runs are transformed too. The paint-time
	// applyTextTransform in pkg/render is idempotent for these values.
	content = applyCollectionTextTransform(content, parentStyle)

	if !collapseSpaces {
		// Preserve whitespace as-is (white-space: pre / pre-wrap).
		// Use RawText which preserves the original whitespace from the HTML
		// source (node.Text may have been collapsed during HTML parsing).
		preservedContent := content
		if node.RawText != "" {
			preservedContent = node.RawText
			if suppressForcedBreaks {
				preservedContent = forcedBreaksToSpaces.Replace(preservedContent)
			}
		}
		preservedContent = applyCollectionTextTransform(preservedContent, parentStyle)
		// CSS 2.1 §16.6: newlines in preserved-whitespace content cause forced
		// line breaks. Split on '\n' and emit InlineItemControl for each break,
		// mirroring Blink's inline_items_builder.cc::AppendText and the
		// collapseSpaces path's newline handling.
		for _, seg := range strings.SplitAfter(preservedContent, "\n") {
			if strings.HasSuffix(seg, "\n") {
				// Emit any text before the newline.
				before := seg[:len(seg)-1]
				if len(before) > 0 {
					segStart := text.Len()
					text.WriteString(before)
					data.Items = append(data.Items, &InlineItem{
						Type:        InlineItemText,
						StartOffset: segStart,
						EndOffset:   text.Len(),
						Node:        node,
						Style:       parentStyle,
					})
				}
				// Emit control item for the forced break.
				brOffset := text.Len()
				text.WriteRune('\n')
				data.Items = append(data.Items, &InlineItem{
					Type:        InlineItemControl,
					StartOffset: brOffset,
					EndOffset:   text.Len(),
					Node:        node,
					Style:       parentStyle,
				})
				startOffset = text.Len()
			} else if len(seg) > 0 {
				// Segment after the last newline (or entire content if no newline).
				text.WriteString(seg)
			}
		}
	} else {
		// Collapse whitespace per CSS 2.1 §16.6.1.
		// - Sequences of spaces/tabs collapse to a single space.
		// - Newlines collapse to a space (unless preserve-newlines).
		prevSpace := false
		// Check if the text so far ends with a space. After a
		// block-in-inline is like after a forced break: a leading space
		// collapses (InlineItemsBuilder::AppendBlockInInline sets the
		// item's end collapse type to collapsible,
		// inline/inline_items_builder.cc:1314-1316 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if text.Len() > 0 {
			_, prevSpace = lastCollapsibleSpace(data, text.String())
			prevSpace = prevSpace || lastNonEmptyItemIsBlockInInline(data)
		}

		for _, r := range content {
			if r == '\n' && preserveNewlines {
				// Forced line break.
				endOffset := text.Len()
				if endOffset > startOffset {
					data.Items = append(data.Items, &InlineItem{
						Type:        InlineItemText,
						StartOffset: startOffset,
						EndOffset:   endOffset,
						Node:        node,
						Style:       parentStyle,
					})
				}
				// Emit control item for forced break.
				brOffset := text.Len()
				text.WriteRune('\n')
				data.Items = append(data.Items, &InlineItem{
					Type:        InlineItemControl,
					StartOffset: brOffset,
					EndOffset:   text.Len(),
					Node:        node,
					Style:       parentStyle,
				})
				startOffset = text.Len()
				prevSpace = false
				continue
			}

			if r != '\u00A0' && unicode.IsSpace(r) {
				if !prevSpace {
					text.WriteRune(' ')
					prevSpace = true
				}
				continue
			}

			text.WriteRune(r)
			prevSpace = false
		}
	}

	endOffset := text.Len()
	if endOffset > startOffset {
		data.Items = append(data.Items, &InlineItem{
			Type:        InlineItemText,
			StartOffset: startOffset,
			EndOffset:   endOffset,
			Node:        node,
			Style:       parentStyle,
		})
	}
}

// injectBidiControlChars writes Unicode bidi control characters into the text
// buffer for an element with CSS unicode-bidi set. This implements the same
// logic as Blink's InlineItemsBuilder::InsertBidiOverride and InsertBidiIsolate.
//
// At the opening tag, directional embedding/override/isolate characters are
// written. At the closing tag, the corresponding terminator (PDF or PDI) is
// written. The existing ResolveBidiLevels (UAX#9 algorithm) then processes
// these characters to compute correct bidi levels for all inline items.
//
// Control character mapping per CSS Writing Modes §2.2:
//
//	unicode-bidi    direction  open            close
//	embed           ltr        LRE (U+202A)    PDF (U+202C)
//	embed           rtl        RLE (U+202B)    PDF (U+202C)
//	isolate         ltr        LRI (U+2066)    PDI (U+2069)
//	isolate         rtl        RLI (U+2067)    PDI (U+2069)
//	bidi-override   ltr        LRO (U+202D)    PDF (U+202C)
//	bidi-override   rtl        RLO (U+202E)    PDF (U+202C)
//	isolate-override ltr       LRI + LRO       PDF + PDI
//	isolate-override rtl       RLI + RLO       PDF + PDI
//	plaintext        —         FSI (U+2068)    PDI (U+2069)
func injectBidiControlChars(style *css.Style, data *InlineItemsData, text *strings.Builder, isOpen bool) {
	if style == nil {
		return
	}
	bidiVal, hasBidi := style.Get("unicode-bidi")
	if !hasBidi || bidiVal == "" || bidiVal == "normal" {
		return
	}

	dir := style.GetDirection()
	isRTL := dir == css.DirectionRTL

	if isOpen {
		switch bidiVal {
		case "embed":
			if isRTL {
				data.appendOpaque(text, '\u202B') // RLE
			} else {
				data.appendOpaque(text, '\u202A') // LRE
			}
		case "isolate":
			if isRTL {
				data.appendOpaque(text, '\u2067') // RLI
			} else {
				data.appendOpaque(text, '\u2066') // LRI
			}
		case "bidi-override":
			if isRTL {
				data.appendOpaque(text, '\u202E') // RLO
			} else {
				data.appendOpaque(text, '\u202D') // LRO
			}
		case "isolate-override":
			if isRTL {
				data.appendOpaque(text, '\u2067') // RLI
				data.appendOpaque(text, '\u202E') // RLO
			} else {
				data.appendOpaque(text, '\u2066') // LRI
				data.appendOpaque(text, '\u202D') // LRO
			}
		case "plaintext":
			data.appendOpaque(text, '\u2068') // FSI
		}
	} else {
		// Close tag: emit terminator(s).
		switch bidiVal {
		case "embed", "bidi-override":
			data.appendOpaque(text, '\u202C') // PDF
		case "isolate":
			data.appendOpaque(text, '\u2069') // PDI
		case "isolate-override":
			data.appendOpaque(text, '\u202C') // PDF
			data.appendOpaque(text, '\u2069') // PDI
		case "plaintext":
			data.appendOpaque(text, '\u2069') // PDI
		}
	}
}

// injectBlockBidiControls prepends/appends Unicode bidi control characters
// for a block container's own unicode-bidi property. This implements the
// block-level counterpart to the inline-level injectBidiControlChars.
//
// CSS Writing Modes §2.2 specifies that when a block container has
// unicode-bidi set to bidi-override, isolate-override, or plaintext,
// it should affect the bidi resolution of its inline content by injecting
// the corresponding control characters around the block's text content.
//
// For block containers, embed and isolate do NOT inject control characters
// into the block's own inline content. These values only affect how the
// block interacts with surrounding inline content (which is not applicable
// for block-level elements). Only bidi-override, isolate-override, and
// plaintext cause injection at the block level.
//
// This mirrors Blink's InlineItemsBuilder which checks the block container's
// own unicode-bidi/direction before processing child inline items.
func injectBlockBidiControls(style *css.Style, data *InlineItemsData) {
	if style == nil {
		return
	}
	bidiVal, hasBidi := style.Get("unicode-bidi")
	if !hasBidi || bidiVal == "" || bidiVal == "normal" {
		return
	}

	dir := style.GetDirection()
	isRTL := dir == css.DirectionRTL

	// Determine opening and closing control characters.
	// Only bidi-override, isolate-override, and plaintext are relevant
	// for block containers. embed and isolate on blocks don't inject
	// controls into the block's own inline content.
	var openChars, closeChars []rune
	switch bidiVal {
	case "bidi-override":
		if isRTL {
			openChars = []rune{'\u202E'} // RLO
		} else {
			openChars = []rune{'\u202D'} // LRO
		}
		closeChars = []rune{'\u202C'} // PDF
	case "isolate-override":
		if isRTL {
			openChars = []rune{'\u2067', '\u202E'} // RLI + RLO
		} else {
			openChars = []rune{'\u2066', '\u202D'} // LRI + LRO
		}
		closeChars = []rune{'\u202C', '\u2069'} // PDF + PDI
	default:
		// embed, isolate, normal, and plaintext do not inject control
		// characters at block level. For plaintext specifically, the
		// block itself is the paragraph — wrapping its content in FSI/PDI
		// would defeat UAX#9 P2/P3 first-strong-character detection
		// (the isolate would hide the strong character from P2/P3).
		// ResolveBidiLevelsPlaintext handles auto-direction per paragraph
		// directly on the unwrapped content, matching Blink's call of ICU
		// with UBIDI_DEFAULT_LTR on each paragraph.
		return
	}

	if len(openChars) == 0 {
		return
	}

	// Build the prefix string and compute its byte length.
	var prefix string
	for _, r := range openChars {
		prefix += string(r)
	}
	var suffix string
	for _, r := range closeChars {
		suffix += string(r)
	}
	prefixLen := len(prefix)

	// Shift all existing item offsets by the prefix length.
	for _, item := range data.Items {
		item.StartOffset += prefixLen
		item.EndOffset += prefixLen
	}

	// Prepend prefix and append suffix to TextContent.
	data.TextContent = prefix + data.TextContent + suffix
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
