package layout

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// The walk over a line's inline leaves that text-decoration-skip-spaces
// takes (TextFragmentPainter::Paint's is_first_text_on_line and
// is_last_text_on_line, core/paint/text_fragment_painter.cc:541-582 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink walks the line's fragment
// items at paint time (InlineCursor); louis14 keeps no such list, so layout
// walks the line's item results while it has them and stamps the answer on
// the text fragments.

// IsDecorationSkipSpace reports whether text-decoration-skip-spaces skips ch
// (IsDecorationSkipSpace, core/paint/text_fragment_painter.cc:125-130 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): ASCII space, or a Unicode space
// separator.
func IsDecorationSkipSpace(ch rune) bool {
	return text.IsASCIISpace(ch) || unicode.Is(unicode.Zs, ch)
}

func isAllDecorationSkipSpaces(s string) bool {
	return strings.TrimLeftFunc(s, IsDecorationSkipSpace) == ""
}

// inlineLeaf is an inline leaf of a line, one of its fragment items in Blink.
type inlineLeaf struct {
	node *html.Node
	// list is 0 for the line's own items. The items of each annotation line
	// are a list of their own, after them (FragmentItemsBuilder::AddLine,
	// core/layout/inline/fragment_items_builder.cc:119-180, same SHA).
	list int
	// skipped says that the walk passes over the leaf: a text of skip
	// spaces alone.
	skipped bool
	// pieces are the text fragments of the leaf, line-left first.
	pieces []*PhysicalFragment
	// hyphen are the fragments of the hyphen after the leaf's text, line-left
	// first, and hyphenLeft says that bidi reordering put it before the text.
	// A hyphen is generated text, which is no inline leaf
	// (InlineCursorPosition::IsInlineLeaf, core/layout/inline/
	// inline_cursor.cc:304-315 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	hyphen     []*PhysicalFragment
	hyphenLeft bool
}

// inlineBox is an inline box with items on the line.
type inlineBox struct {
	item *InlineItem
	// style is the box's on this line, its ::first-line style on the first.
	style *css.Style
}

type placedFragment struct {
	fragment     *PhysicalFragment
	inlineOffset float64
}

// lineCursor holds the inline leaves of one line, in the order Blink's cursor
// meets them.
type lineCursor struct {
	itemsData *InlineItemsData
	fonts     text.FontConfig
	placed    map[*InlineItemResult][]placedFragment
	boxes     map[*html.Node]inlineBox
	// hasBoxFragment memoizes boxHasFragment.
	hasBoxFragment map[*html.Node]bool
	leaves         []inlineLeaf
	annotations    []*LineInfo
}

// markTextOnLineEnds sets IsFirstTextOnLine and IsLastTextOnLine on the text
// fragments of lineBox. results are the line's, in visual order, and
// enteringSpanStack the inline boxes open at its start.
func markTextOnLineEnds(lineBox LogicalLineItems, results []InlineItemResult, enteringSpanStack []*InlineItem, itemsData *InlineItemsData, fonts text.FontConfig) {
	skips := slices.ContainsFunc(lineBox, func(child LogicalLineItem) bool {
		fragment := child.Fragment
		if fragment.Type != FragmentText || fragment.Style == nil {
			return false
		}
		skip := fragment.Style.GetTextDecorationSkipSpaces()
		return skip.SkipStart || skip.SkipEnd
	})
	c := lineCursor{itemsData: itemsData, fonts: fonts}
	if skips {
		c.placed = map[*InlineItemResult][]placedFragment{}
	}
	for _, child := range lineBox {
		r := child.Fragment.itemResult
		if r == nil {
			continue
		}
		child.Fragment.itemResult = nil
		// A truncated line holds a copy of an atomic inline's fragment.
		if r.LayoutResult != nil && r.LayoutResult.Fragment != nil {
			r.LayoutResult.Fragment.itemResult = nil
		}
		if skips {
			c.placed[r] = append(c.placed[r], placedFragment{child.Fragment, child.Offset.InlineOffset})
		}
	}
	if !skips {
		return
	}
	c.boxes = map[*html.Node]inlineBox{}
	c.hasBoxFragment = map[*html.Node]bool{}
	for _, item := range enteringSpanStack {
		if item != nil {
			c.boxes[item.Node] = inlineBox{item, item.Style}
		}
	}
	c.addResults(results, 0)
	for i := 0; i < len(c.annotations); i++ {
		c.addResults(c.annotations[i].Results, i+1)
	}
	c.markLineEnds()
}

// addResults appends the leaves of results to list, and queues the annotation
// lines of the ruby columns among them.
func (c *lineCursor) addResults(results []InlineItemResult, list int) {
	for i := range results {
		r := &results[i]
		switch r.Item.Type {
		case InlineItemOpenTag:
			c.boxes[r.Item.Node] = inlineBox{r.Item, r.EffectiveStyle()}
		case InlineItemOpenRubyColumn:
			// The base's items are items of this line.
			if column := r.RubyColumn; column != nil {
				c.addResults(column.BaseLine.Results, list)
				c.annotations = append(c.annotations, column.AnnotationLines...)
			}
		default:
			c.addLeaf(r, list)
		}
	}
}

// addLeaf appends the inline leaf r makes, if it makes one
// (InlineCursorPosition::IsInlineLeaf, core/layout/inline/
// inline_cursor.cc:303-314; LogicalLineBuilder::HandleItemResults,
// logical_line_builder.cc:200-353; same SHA).
func (c *lineCursor) addLeaf(r *InlineItemResult, list int) {
	leaf := inlineLeaf{node: r.Item.Node, list: list, hyphenLeft: r.hyphenLeft()}
	isText := r.Item.Type == InlineItemText
	source := ""
	if isText || r.Item.Type == InlineItemControl {
		source = c.itemsData.TextContent[r.TextStart:r.TextEnd]
	}
	// The hyphen's fragments are no part of the leaf's.
	placed := c.placed[r][:0]
	for _, p := range c.placed[r] {
		if p.fragment.HyphenOf != nil {
			leaf.hyphen = append(leaf.hyphen, p.fragment)
		} else {
			placed = append(placed, p)
		}
	}
	if len(placed) == 0 {
		// A text item with nothing to draw is a leaf all the same: a <wbr>'s
		// zero width space, a soft hyphen the line does not break at. Of the
		// other controls, a newline is a skip space, and a generated break
		// opportunity is no item (PlaceControlItem,
		// logical_line_builder.cc:404-445, same SHA).
		isWbr := r.Item.isBreakOpportunity() && !r.Item.isGeneratedForLineBreak
		if (isText || isWbr) && !isAllDecorationSkipSpaces(source) {
			c.leaves = append(c.leaves, leaf)
		}
		return
	}
	// The pieces of justified or mixed-orientation text are one fragment item
	// in Blink.
	slices.SortStableFunc(placed, func(a, b placedFragment) int { return cmp.Compare(a.inlineOffset, b.inlineOffset) })
	// A soft hyphen is not drawn, but it is text of the item.
	leaf.skipped = !strings.ContainsRune(source, text.SoftHyphen)
	shown := false
	for _, p := range placed {
		if p.fragment.IsHiddenForPaint {
			continue
		}
		shown = true
		if p.fragment.Type != FragmentText {
			leaf.skipped = false // an atomic inline
			continue
		}
		leaf.pieces = append(leaf.pieces, p.fragment)
		leaf.skipped = leaf.skipped && isAllDecorationSkipSpaces(p.fragment.TextContent)
	}
	if shown {
		c.leaves = append(c.leaves, leaf)
	}
}

// markLineEnds stamps each text fragment with whether the walk from it to
// line-left, and to line-right, passes over all it meets.
func (c *lineCursor) markLineEnds() {
	for i, leaf := range c.leaves {
		if len(leaf.pieces) == 0 && len(leaf.hyphen) == 0 {
			continue
		}
		first, last := c.walkEnds(i, -1), c.walkEnds(i, 1)
		stampLineEnds(leaf.pieces, first, last)
		// The walk from the hyphen meets the text it follows.
		stampLineEnds(leaf.hyphen, first && (leaf.hyphenLeft || leaf.skipped), last && (!leaf.hyphenLeft || leaf.skipped))
	}
}

// stampLineEnds stamps the fragments of one fragment item, line-left first:
// first and last tell whether the walk from the item to line-left, and to
// line-right, passes over all it meets.
func stampLineEnds(fragments []*PhysicalFragment, first, last bool) {
	for _, f := range fragments {
		f.IsFirstTextOnLine = first
		first = first && isAllDecorationSkipSpaces(f.TextContent)
	}
	for _, f := range slices.Backward(fragments) {
		f.IsLastTextOnLine = last
		last = last && isAllDecorationSkipSpaces(f.TextContent)
	}
}

// walkEnds reports whether the walk from leaf i in direction step, -1 or 1,
// finds no leaf that ends it (MoveToPreviousInlineLeaf and
// MoveToNextInlineLeaf, core/layout/inline/inline_cursor.cc:1174-1260, same
// SHA). From the line's own items it goes on into the annotations'; from an
// annotation's it stays in that list.
func (c *lineCursor) walkEnds(i, step int) bool {
	from := c.leaves[i]
	for j := i + step; j >= 0 && j < len(c.leaves); j += step {
		if from.list != 0 && c.leaves[j].list != from.list {
			break
		}
		if !c.leaves[j].skipped {
			return c.outOfScope(i, j)
		}
	}
	return true
}

// outOfScope reports whether the cursor over leaf i never gets to leaf j.
// Inside an inline box fragment it holds that box's items alone
// (InlineCursor::CursorForDescendants, inline_cursor.cc:256, same SHA), so it
// does not get past the innermost box around leaf i with a fragment.
//
// Only a box that leaves out a leaf from i to j is asked for its fragment:
// boxHasFragment reads all that the box holds, and a box running through many
// lines holds all of each line but its first and last.
func (c *lineCursor) outOfScope(i, j int) bool {
	from := c.leaves[i]
	between := c.leaves[min(i, j) : max(i, j)+1]
	for n := from.node; n != nil; n = html.LayoutTreeBuilderTraversalParent(n) {
		box, ok := c.boxes[n]
		if !ok {
			continue
		}
		if !slices.ContainsFunc(between, func(leaf inlineLeaf) bool {
			return leaf.list != from.list || !isInLayoutSubtree(leaf.node, n)
		}) {
			return false // nor does a box around this one leave any out
		}
		has, known := c.hasBoxFragment[n]
		if !known {
			has = c.boxHasFragment(box)
			c.hasBoxFragment[n] = has
		}
		if has {
			return true
		}
	}
	return false
}

// isInLayoutSubtree reports whether node is root or a box inside it.
func isInLayoutSubtree(node, root *html.Node) bool {
	for n := node; n != nil; n = html.LayoutTreeBuilderTraversalParent(n) {
		if n == root {
			return true
		}
	}
	return false
}

// boxHasFragment reports whether Blink gives box a box fragment: where
// louis14 makes one, and where Blink makes one and louis14, with nothing of
// it to paint, does not. Those are for its padding, margin or anchor name
// (LayoutInline::ComputeInitialShouldCreateBoxFragment,
// core/layout/layout_inline.cc:179-227), a block or an atomic inline in it
// (InlineItemsBuilder's AppendBlockInInline and AppendAtomicInline), or an
// inline in it with a margin, a vertical-align or a font of another height,
// as a ruby annotation has (BoxInfo::ShouldCreateBoxFragmentForChild),
// core/layout/inline/inline_items_builder.cc:256-281 and :1285-1337, @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. Blink compares the fonts'
// ascents and descents (GetFontHeight, :249), this their sums.
func (c *lineCursor) boxHasFragment(box inlineBox) bool {
	if inlineBoxPaintsOrContains(box.style, box.item.Node) ||
		hasMargin(box.style) || hasPadding(box.style) || hasAnchorName(box.style) {
		return true
	}
	open := itemIndex(c.itemsData.Items, box.item)
	if open < 0 {
		return false
	}
	view := &LayoutView{fonts: c.fonts}
	height := view.PrimaryFontHeight(box.item.Style)
	depth := 0
	for _, item := range c.itemsData.Items[open+1:] {
		switch item.Type {
		case InlineItemOpenTag:
			if depth == 0 && item.Style != nil && (hasMargin(item.Style) ||
				item.Style.GetVerticalAlign() != css.VerticalAlignBaseline ||
				view.PrimaryFontHeight(item.Style) != height) {
				return true
			}
			depth++
		case InlineItemCloseTag:
			if depth == 0 {
				return false
			}
			depth--
		case InlineItemAtomicInline, InlineItemBlockInInline:
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

// itemIndex is slices.Index, looking first from where item's text starts: the
// items are in the order of their text. Were one out of order, the second
// search finds item all the same.
func itemIndex(items []*InlineItem, item *InlineItem) int {
	from, _ := slices.BinarySearchFunc(items, item.StartOffset, func(other *InlineItem, offset int) int {
		return cmp.Compare(other.StartOffset, offset)
	})
	if i := slices.Index(items[from:], item); i >= 0 {
		return from + i
	}
	return slices.Index(items, item)
}

// hasAnchorName reports an anchor-name other than none, the
// style.AnchorName() that LayoutInline::ComputeInitialShouldCreateBoxFragment
// reads (core/layout/layout_inline.cc:195 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasAnchorName(style *css.Style) bool {
	name, ok := style.Get("anchor-name")
	return ok && !strings.EqualFold(name, "none")
}

// hasMargin reports that a margin of style is non-zero, a percentage
// included, or auto, on some side (ComputedStyle::MayHaveMargin, which the
// SetMargin* setters set, core/style/computed_style.h:3344-3373 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasMargin(style *css.Style) bool {
	margin := style.GetMargin()
	// Any percentage base but zero tells a zero percentage from another.
	return margin.AutoTop || margin.AutoRight || margin.AutoBottom || margin.AutoLeft ||
		style.GetAllMarginsForWidth(100) != (css.BoxEdge{})
}

// hasPadding is hasMargin for padding (MayHavePadding,
// core/style/computed_style.h:3423-3453, same SHA).
func hasPadding(style *css.Style) bool {
	return style.GetPaddingForWidth(100) != (css.BoxEdge{})
}
