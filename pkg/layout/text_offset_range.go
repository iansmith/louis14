package layout

import (
	"strings"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// TextOffsetRange is a part of a text, from the byte offset Start to End
// (TextOffsetRange, core/layout/inline/text_offset_range.h:15 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
//
// A text fragment has the range of its text (FragmentItem::TextOffset,
// fragment_item.h:450-452, same SHA). Blink's is in the text content of the
// inline formatting context, which an OffsetMapping leads to from the DOM.
// louis14 has no OffsetMapping, so its ranges are in the text of the
// fragment's text node as laid out: that node's part of the text content,
// transformed and with collapsible white space collapsed, soft hyphens kept.
type TextOffsetRange struct {
	Start, End int
}

// nodeTextOffsets gives, for each item of a text node, where its text starts
// in the node's text as laid out.
type nodeTextOffsets map[*InlineItem]int

// newNodeTextOffsets returns the offsets of the items of data, which are in
// text order. A break opportunity the builder generates is no part of the
// node's text.
func newNodeTextOffsets(data *InlineItemsData) nodeTextOffsets {
	offsets := nodeTextOffsets{}
	ends := map[*html.Node]int{}
	for _, item := range data.Items {
		if item.Node == nil || item.Node.Type != html.TextNode || item.isGeneratedForLineBreak {
			continue
		}
		offsets[item] = ends[item.Node]
		ends[item.Node] += item.EndOffset - item.StartOffset
	}
	return offsets
}

// of returns the range, in the text of item's node, of the text content from
// start to end, a part of item's.
func (m nodeTextOffsets) of(item *InlineItem, start, end int) TextOffsetRange {
	base := m[item] - item.StartOffset
	return TextOffsetRange{base + start, base + end}
}

// shownText returns what a text fragment shows of laid, its text as laid
// out: a soft hyphen (U+00AD) does not show itself (CSS Text 3 §5.2).
func shownText(laid string) string {
	return strings.ReplaceAll(laid, string(text.SoftHyphen), "")
}

// laidOffset returns the offset in laid of the offset k in shownText(laid),
// where one fragment ends and the next starts: the soft hyphens there go
// with the one that ends, and those before all else with the first.
func laidOffset(laid string, k int) int {
	if k == 0 {
		return 0
	}
	i := 0
	for {
		j := strings.IndexRune(laid[i:], text.SoftHyphen)
		if j < 0 || k < j {
			return min(i+k, len(laid))
		}
		k -= j
		i += j + utf8.RuneLen(text.SoftHyphen)
	}
}

// setTextRange gives f, a text fragment, its part of laid, whose range is r:
// what shows shownText(laid) from the offset from to to.
func (f *PhysicalFragment) setTextRange(r TextOffsetRange, laid string, from, to int) {
	start, end := laidOffset(laid, from), laidOffset(laid, to)
	f.TextOffset = TextOffsetRange{r.Start + start, r.Start + end}
	f.laidText = laid[start:end]
}

// ShownTextOffset returns the offset, in what a text box shows, of offset in
// its node's text as laid out: the soft hyphens the box has before it show
// nothing.
func (b *Box) ShownTextOffset(offset int) int {
	return len(shownText(b.laidText[:max(0, min(offset-b.TextOffset.Start, len(b.laidText)))]))
}

// unshownTextItem returns the line box item of a fragment of a text that
// shows nothing: soft hyphens alone, an empty hyphen string, or a forced
// line break. It has its range and its place, so that the caret can be on
// it, as on Blink's (LogicalLineBuilder::PlaceControlItem,
// core/layout/inline/logical_line_builder.cc:409-450 @
// feb46ee808abee961e9321277b70b55697d3f8ad), but no inline size, and it is
// not one of the line box's children, so nothing paints, measures or hits it
// (Box.FragmentItems). It is of item's node and level; fragment says which
// text or hyphen it is.
func unshownTextItem(fragment PhysicalFragment, item *InlineItem, style *css.Style, wdm WritingDirectionMode, blockSize float64, offset, relativeOffset LogicalOffset) LogicalLineItem {
	fragment.Type = FragmentText
	fragment.BidiLevel, fragment.Node = item.BidiLevel, textFragmentNode(item.Node)
	fragment.Style, fragment.WritingDirection = style, wdm
	fragment.showsNothing = true
	fragment.Size = oldSizeToGeom(ToPhysicalSize(LogicalSize{BlockSize: blockSize}, wdm.WM))
	return LogicalLineItem{Fragment: &fragment, Offset: offset, RelativeOffset: relativeOffset}
}

// unshownFragment is a fragment of a line box that shows nothing, before the
// child of that index.
type unshownFragment struct {
	before int
	link   ChildLink
}

// unshownBox is the box of an unshownFragment, placed relative to the line
// box.
type unshownBox struct {
	before int
	box    *Box
}

// FragmentItems returns the boxes of the fragment items of b in visual order:
// its children and, among those of a line box, the text fragments that show
// nothing. The caller owns the boxes of the latter, made for this call.
func (b *Box) FragmentItems() []*Box {
	if len(b.unshown) == 0 {
		return b.Children
	}
	items := make([]*Box, 0, len(b.Children)+len(b.unshown))
	next := 0
	for i := 0; i <= len(b.Children); i++ {
		for ; next < len(b.unshown) && (b.unshown[next].before <= i || i == len(b.Children)); next++ {
			item := *b.unshown[next].box
			shiftBox(&item, b.X, b.Y)
			item.Parent = b
			item.IsHiddenForPaint = b.IsHiddenForPaint
			items = append(items, &item)
		}
		if i < len(b.Children) {
			items = append(items, b.Children[i])
		}
	}
	return items
}
