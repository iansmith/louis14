package svg

import (
	"strings"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	texts "louis14/pkg/text"
)

// Every Blink reference in this file is under core/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// SVGText is the layout node for an SVG `<text>` element. Mirrors Blink's
// LayoutSVGText (layout/svg/layout_svg_text.h), the root of an inline
// formatting context: the text of its text nodes and of the <tspan> and <a>
// elements in it is one line, cut into fragments that the x, y, dx and dy
// attributes position (SvgTextLayoutAttributesBuilder,
// SvgTextLayoutAlgorithm).
//
// Left out: painting a rotate, <textPath> (a
// <text> with one in it is not an SVGText, NewSVGText), baseline-shift and
// the bidi text chunks (InlineNode::FindSvgTextChunks,
// layout/inline/inline_node.cc:1166-1211).
//
// Like SVGShape, SVGText owns geometry only; pkg/render/svg_text_painter.go
// holds the DrawContext and does the glyph rasterization.
type SVGText struct {
	// TagName is always "text" — kept for parity with SVGShape/
	// SVGContainer's TagName field (debug logging, painter dispatch
	// symmetry).
	TagName string

	// Element holds a reference to the original SVG element adapter,
	// same role as SVGShape.Element.
	Element ElementAdapter

	// Style is the computed style of the <text> element, nil when the tree
	// has no style resolver. Each fragment has the style of its own text.
	Style *css.Style

	// TextContent is the text of the element's inline formatting context,
	// its white space collapsed (InlineNodeData::text_content).
	TextContent string

	// Fragments are the runs of TextContent in order, each drawn in one
	// style from one position: Blink's text FragmentItems. NewSVGText cuts
	// them and Layout positions them.
	Fragments []SVGTextFragment

	// Viewport is the size of the nearest SVG viewport, the reference box
	// of the element's CSS transform for transform-box: view-box.
	Viewport geometry.SizeF

	// nodeData is the character data the positioning attributes resolve to
	// (InlineNodeData::svg_node_data_).
	nodeData *SvgInlineNodeData

	// box is the object bounding box, which Layout sets.
	box geometry.RectF
	// transform is the parsed `transform` attribute.
	transform geometry.AffineTransform
}

// SVGTextFragment is one run of an SVGText's text: Blink's text
// FragmentItem with its SVG fragment data (the item result
// LineBreaker::SplitTextIntoSegments makes, positioned by
// SvgTextLayoutAlgorithm::WriteBackToFragmentItems).
type SVGTextFragment struct {
	// Text is the fragment's text, the bytes [StartOffset, EndOffset) of
	// the SVGText's TextContent.
	Text        string
	StartOffset int
	EndOffset   int

	// Element is the parent element of the fragment's text node, the
	// originating element of its highlight pseudo-elements.
	Element ElementAdapter

	// Style is the style of the fragment's text: its parent element's. A
	// text whose parent is display:contents has in Blink an anonymous style
	// inheriting from it (LayoutTreeBuilderForText::CreateLayoutObject,
	// dom/layout_tree_builder.cc:176-190); here it has the parent's style
	// itself, of which a text painter reads inherited properties only.
	Style *css.Style

	// TextNode identifies the fragment's text node (SVGChildNode.DOMNode),
	// and NodeOffsets maps the fragment to it: entry k is the offset in
	// the node's data of byte k of Text, and the last entry, at len(Text),
	// is where the fragment ends in that data. The data is the node's Text,
	// or its RawText when the style preserves white space.
	TextNode    any
	NodeOffsets []int

	// InlineSize, Ascent and Descent are the advance of the text shaped on
	// its own, with its letter-spacing and word-spacing, and the height of
	// its font above and below the baseline. X and Y are the start of its baseline in user units, and Angle its
	// rotation in degrees, which is not painted yet. SVGText.Layout sets
	// them all.
	InlineSize      float64
	Ascent, Descent float64
	X, Y            float64
	Angle           float64

	// LengthAdjustScale is how much lengthAdjust="spacingAndGlyphs"
	// stretches the fragment along the line from its start, 1 when it does
	// not (TextFragmentRareData::length_adjust_scale). InlineSize has it.
	LengthAdjustScale float64
}

// Rect is the box of the fragment: its inline size by its font's ascent
// and descent around its baseline, as WriteBackToFragmentItems makes it
// (layout/svg/svg_text_layout_algorithm.cc:837-844). Blink also unites the
// glyphs' ink bounds for the object bounding box
// (FragmentItem::ObjectBoundingBox, layout/inline/fragment_item.cc:401-432),
// which louis14 does not measure.
func (f *SVGTextFragment) Rect() geometry.RectF {
	return geometry.NewRectF(f.X, f.Y-f.Ascent, f.InlineSize, f.Ascent+f.Descent)
}

// SVGTextMeasurer measures text for SVGText.Layout.
//
// no Blink analog: LayoutSVGText shapes its text through its own
// InlineNode. louis14's SVG tree does not reach a shaper, and the only
// measure that agrees with where the rasterizer puts each glyph is the
// painter's (the Renderer's, on its DrawContext and its open fonts), so
// the painter is the measurer and lays the text out before it paints.
type SVGTextMeasurer interface {
	// Advance is the inline size of text shaped on its own in style's
	// font, with style's letter-spacing and word-spacing.
	Advance(text string, style *css.Style) float64
	// FontHeight is the ascent and descent of style's primary font.
	FontHeight(style *css.Style) (ascent, descent float64)
}

// NewSVGText builds the SVGText of the `<text>` element elt: the text
// content and inline items of its inline formatting context
// (svgInlineItemsBuilder), the character data its positioning attributes
// resolve to against lengthCtx (SvgTextLayoutAttributesBuilder), and its
// fragments. Mirrors what InlineNode::CollectInlines
// (layout/inline/inline_node.cc:1126-1158) and the line breaker do for a
// LayoutSVGText. The fragments have no position until Layout.
//
// It returns nil for a nil elt, and for a <text> with a <textPath> in it.
// no Blink analog: <textPath> is not ported, and the caller keeps the
// container with nothing to paint that such a <text> has always been.
func NewSVGText(elt ElementAdapter, lengthCtx SVGLengthContext, styleResolver StyleResolver) *SVGText {
	if elt == nil {
		return nil
	}
	var style *css.Style
	if styleResolver != nil {
		style = styleResolver(elt)
	}
	builder := svgInlineItemsBuilder{styleResolver: styleResolver}
	var previousInFlow svgPreviousInFlow
	if !builder.collectInlines(elt, style, elt.TagName(), &previousInFlow) {
		return nil
	}
	builder.exitBlock()
	textContent := builder.text.String()

	attributes := NewSvgTextLayoutAttributesBuilder(elt, style, lengthCtx)
	attributes.Build(textContent, builder.items)
	nodeData := attributes.CreateSvgInlineNodeData()

	transformAttr, _ := elt.Attribute("transform")
	return &SVGText{
		TagName:     elt.TagName(),
		Element:     elt,
		Style:       style,
		TextContent: textContent,
		Fragments:   splitTextIntoSegments(textContent, builder.items, builder.sources, nodeData),
		Viewport:    lengthCtx.ViewportSize(),
		nodeData:    nodeData,
		transform:   ParseSVGTransform(transformAttr),
	}
}

// svgTextSource is where a text item's text comes from: its text node, and
// for each byte of the item its offset in the node's data, with the offset
// the item ends at last (SVGTextFragment.NodeOffsets).
type svgTextSource struct {
	node    any
	offsets []int
}

// svgPreviousInFlow is the layout object before a node among those of its
// layout parent, as far as a white-space-only text node asks
// (Node::AttachContext::previous_in_flow).
type svgPreviousInFlow int

const (
	// svgNoPreviousInFlow: the node is the first in its parent.
	svgNoPreviousInFlow svgPreviousInFlow = iota
	// svgPreviousInFlowText and svgPreviousInFlowTextEndingWithWhiteSpace:
	// a text.
	svgPreviousInFlowText
	svgPreviousInFlowTextEndingWithWhiteSpace
	// svgPreviousInFlowInline: a <tspan> or <a>.
	svgPreviousInFlowInline
)

// svgInlineItemsBuilder collects the text content and the inline items of
// one <text>. Mirrors, for what an SVG text holds, Blink's
// InlineItemsBuilder (layout/inline/inline_items_builder.cc) under
// InlineNode::CollectInlinesInternal, together with the rules that decide
// which nodes of the <text> have a layout object at all.
type svgInlineItemsBuilder struct {
	styleResolver StyleResolver

	text  strings.Builder
	items []SVGInlineItem
	// sources is parallel to items: the source of each text item.
	sources []svgTextSource

	// lastTextItem is the index of the last text item plus one, 0 while
	// there is none: Blink's LastItemToCollapseWith, tags being opaque to
	// collapsing. endsWithCollapsibleSpace reports whether that item ends
	// with a collapsible space (InlineItem::EndCollapseType).
	lastTextItem             int
	endsWithCollapsibleSpace bool
}

// collectInlines appends the text and items of the children of elt, a
// <text> or an inline in one, whose text has the style style.
// layoutParent is the tag of the children's layout parent, which elt is
// unless it is display:contents, and previousInFlow is the layout object
// before the next child in that parent. It returns false when the subtree
// holds a <textPath> with a layout object.
//
// The children that take part are those a LayoutSVGText or LayoutSVGInline
// allows (IsChildAllowed, layout/svg/layout_svg_text.cc:96-101,
// layout_svg_inline.cc:37-60): text, and SVG inlines. Any other element has
// no layout object here, and neither has what is in it. The SVG inlines laid
// out are <tspan> and <a> (SVGAElement::CreateLayoutObject,
// svg/svg_a_element.cc:111-117).
func (b *svgInlineItemsBuilder) collectInlines(elt ElementAdapter, style *css.Style, layoutParent string, previousInFlow *svgPreviousInFlow) bool {
	for _, child := range elt.ChildNodes() {
		if child.Element == nil {
			b.appendText(child, elt, style, layoutParent != "text", previousInFlow)
			continue
		}
		tag := child.Element.TagName()
		var childStyle *css.Style
		if b.styleResolver != nil {
			childStyle = b.styleResolver(child.Element)
		}
		if childStyle != nil {
			switch childStyle.GetDisplay() {
			case css.DisplayNone:
				// No layout object, and none below it.
				continue
			case css.DisplayContents:
				// No layout object and so no items: its children are the
				// layout parent's (LayoutTreeBuilderTraversal::
				// LayoutParent, dom/layout_tree_builder_traversal.cc:
				// 65-80), and its positioning attributes are never read.
				if !b.collectInlines(child.Element, childStyle, layoutParent, previousInFlow) {
					return false
				}
				continue
			}
		}
		// elt may also be a display:contents <g>, <svg> or <use>.
		switch parentTag := elt.TagName(); tag {
		case "textpath":
			// SVGTextPathElement::LayoutObjectIsNeeded
			// (svg/svg_text_path_element.cc:118-124).
			if parentTag == "text" || parentTag == "a" {
				return false
			}
			continue
		case "tspan":
			// SVGTSpanElement::LayoutObjectIsNeeded
			// (svg/svg_tspan_element.cc:38-46).
			if parentTag != "text" && parentTag != "tspan" && parentTag != "a" {
				continue
			}
		case "a":
			// LayoutSVGInline::IsChildAllowed (layout_svg_inline.cc:44-47).
			if layoutParent == "a" {
				continue
			}
		default:
			continue
		}
		b.appendTag(SVGInlineItemOpenTag, child.Element, childStyle)
		var firstInInline svgPreviousInFlow
		if !b.collectInlines(child.Element, childStyle, tag, &firstInInline) {
			return false
		}
		b.appendTag(SVGInlineItemCloseTag, child.Element, childStyle)
		*previousInFlow = svgPreviousInFlowInline
	}
	return true
}

// appendTag appends the open or close tag item of the inline elt
// (InlineItemsBuilder::EnterInline and ExitInline).
func (b *svgInlineItemsBuilder) appendTag(itemType SVGInlineItemType, elt ElementAdapter, style *css.Style) {
	offset := b.text.Len()
	b.items = append(b.items, SVGInlineItem{Type: itemType, Element: elt, Style: style, StartOffset: offset, EndOffset: offset})
	b.sources = append(b.sources, svgTextSource{})
}

// isASCIISpace mirrors WTF's IsASCIISpace: space, tab, LF, VT, FF and CR.
func isASCIISpace(c byte) bool {
	return c == ' ' || (c >= '\t' && c <= '\r')
}

// svgTextLayoutObjectIsNeeded reports whether the text node whose data is
// data has a layout object under a <text>. Mirrors
// Text::TextLayoutObjectIsNeeded (dom/text.cc:279-324) for a parent that is
// a LayoutSVGText or an SVG inline, and SVGLayoutSupport::
// IsLayoutableTextNode, which those parents ask (layout/svg/
// svg_layout_support.cc:322-327): the text is not empty.
func svgTextLayoutObjectIsNeeded(data string, whiteSpace css.WhiteSpace, parentIsInline bool, previousInFlow svgPreviousInFlow) bool {
	if data == "" {
		return false
	}
	for i := 0; i < len(data); i++ {
		if !isASCIISpace(data[i]) {
			return true
		}
	}
	switch whiteSpace {
	case css.WhiteSpacePreWrap, css.WhiteSpaceBreakSpaces:
		// pre-wrap in SVG never makes a layout object.
		return false
	case css.WhiteSpacePre, css.WhiteSpacePreLine:
		// A style that preserves breaks always does.
		return true
	}
	switch previousInFlow {
	case svgNoPreviousInFlow:
		return parentIsInline
	case svgPreviousInFlowTextEndingWithWhiteSpace:
		return false
	}
	return true
}

// appendText appends the text of the text node child, a child of the
// element parent with the style style, as one text item. Mirrors
// LayoutSVGInlineText's constructor, which makes tab, LF and CR spaces
// (layout/svg/layout_svg_inline_text.cc:43-55), and then
// InlineItemsBuilder::AppendCollapseWhitespace (layout/inline/
// inline_items_builder.cc:802-960): of a run of collapsible spaces one
// space stays, and none at the start of the text or after an item that
// ends with a collapsible space, whatever tags lie between. After the
// replacement the collapsible characters are the spaces, and there is no
// segment break left to transform. A text whose style preserves white
// space keeps all of it (AppendPreserveWhitespace).
func (b *svgInlineItemsBuilder) appendText(child SVGChildNode, parent ElementAdapter, style *css.Style, parentIsInline bool, previousInFlow *svgPreviousInFlow) {
	whiteSpace := css.WhiteSpaceNormal
	if style != nil {
		whiteSpace = style.GetWhiteSpace()
	}
	preserve := whiteSpace.ShouldPreserveWhiteSpaces()
	data := child.Text
	// nodeOffset is the offset in the node's data of the byte i of data.
	nodeOffset := func(i int) int { return i }
	if preserve && child.RawText != "" {
		data = child.RawText
		collapsed := offsetsInCollapsedText(data, child.Text)
		nodeOffset = func(i int) int { return collapsed[i] }
	}
	if !svgTextLayoutObjectIsNeeded(data, whiteSpace, parentIsInline, *previousInFlow) {
		return
	}
	*previousInFlow = svgPreviousInFlowText
	if isASCIISpace(data[len(data)-1]) {
		*previousInFlow = svgPreviousInFlowTextEndingWithWhiteSpace
	}

	start := b.text.Len()
	offsets := make([]int, 0, len(data)+1)
	// collapse reports whether a space at this point collapses away.
	collapse := b.lastTextItem == 0 || b.endsWithCollapsibleSpace
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c == '\t' || c == '\n' || c == '\r' {
			c = ' '
		}
		if c == ' ' && !preserve {
			if collapse {
				continue
			}
			collapse = true
		} else {
			collapse = false
		}
		b.text.WriteByte(c)
		offsets = append(offsets, nodeOffset(i))
	}
	if b.text.Len() == start {
		return
	}
	offsets = append(offsets, nodeOffset(len(data)))
	b.items = append(b.items, SVGInlineItem{Type: SVGInlineItemText, Element: parent, Style: style, StartOffset: start, EndOffset: b.text.Len()})
	b.sources = append(b.sources, svgTextSource{node: child.DOMNode, offsets: offsets})
	b.lastTextItem = len(b.items)
	b.endsWithCollapsibleSpace = collapse
}

// offsetsInCollapsedText returns, for each byte of raw, a text as it was
// written, and for its end, the offset in collapsed, the same text after the
// parser made runs of white space one space. The two are equal when the
// parser left the text alone or a script set it. The offsets of a selection
// are into collapsed. No Blink analog: its text nodes keep the text as it was
// written.
func offsetsInCollapsedText(raw, collapsed string) []int {
	offsets := make([]int, 0, len(raw)+1)
	next := 0
	for i := 0; i < len(raw); i++ {
		if i > 0 && isASCIISpace(raw[i]) && isASCIISpace(raw[i-1]) &&
			(next >= len(collapsed) || !isASCIISpace(collapsed[next])) {
			offsets = append(offsets, offsets[i-1])
			continue
		}
		offsets = append(offsets, min(next, len(collapsed)))
		next++
	}
	return append(offsets, len(collapsed))
}

// exitBlock removes the collapsible space the text ends with, if it does.
// Mirrors InlineItemsBuilder::ExitBlock's
// RemoveTrailingCollapsibleSpaceIfExists (inline_items_builder.cc:
// 1385-1392, :1640-1646). An item it leaves empty is not addressable and is
// dropped.
func (b *svgInlineItemsBuilder) exitBlock() {
	if b.lastTextItem == 0 || !b.endsWithCollapsibleSpace {
		return
	}
	text := b.text.String()
	text = text[:len(text)-1]
	b.text.Reset()
	b.text.WriteString(text)

	last := b.lastTextItem - 1
	item, source := &b.items[last], &b.sources[last]
	item.EndOffset--
	source.offsets = source.offsets[:len(source.offsets)-1]
	// The tags after the item are at the end of the text.
	for i := last + 1; i < len(b.items); i++ {
		b.items[i].StartOffset, b.items[i].EndOffset = len(text), len(text)
	}
	if item.StartOffset == item.EndOffset {
		b.items = append(b.items[:last], b.items[last+1:]...)
		b.sources = append(b.sources[:last], b.sources[last+1:]...)
	}
	b.endsWithCollapsibleSpace = false
}

// splitTextIntoSegments cuts the text items of an SVG text into fragments:
// one for each item, and within an item a new one before every character
// that has an x, y, dx or dy, and before every character of an element with
// a textLength that adjusts the spacing only. Mirrors LineBreaker::
// SplitTextIntoSegments and ShouldCreateNewSvgSegment (layout/inline/
// line_breaker.cc:1512-1601), with the test of LineBreaker's constructor
// for whether any item needs cutting (:501-514).
//
// Blink cuts between glyphs, of the shape result of the whole item. No
// shape result exists here, so every grapheme cluster counts as a glyph, and
// a fragment is shaped on its own (SVGText.Layout), without the kerning and
// the joined letter forms across the cut that a view of the whole item's
// shape result has. For the same reason a rotate, which cuts in Blink, does
// not here: no fragment is painted rotated, so the cut would only spoil the
// shaping.
func splitTextIntoSegments(textContent string, items []SVGInlineItem, sources []svgTextSource, nodeData *SvgInlineNodeData) []SVGTextFragment {
	charDataList := nodeData.CharacterDataList
	needsSVGSegmentation := len(nodeData.TextLengthRangeList) > 0 ||
		!(len(charDataList) == 0 || (len(charDataList) == 1 && charDataList[0].Index == 0))
	// inTextLengthSpacing reports whether the addressable character at
	// index is in a textLength range whose glyphs keep their size.
	inTextLengthSpacing := func(index int) bool {
		for _, textLengthRange := range nodeData.TextLengthRangeList {
			if textLengthRange.LengthAdjust != SVGLengthAdjustSpacingAndGlyphs &&
				textLengthRange.StartIndex <= index && index <= textLengthRange.EndIndex {
				return true
			}
		}
		return false
	}
	resolvedIterator := NewResolvedTextLayoutAttributesIterator(charDataList)
	// svgAddressableOffset is the index of the addressable character after
	// the one being looked at.
	svgAddressableOffset := 0

	var fragments []SVGTextFragment
	for i, item := range items {
		if item.Type != SVGInlineItemText {
			continue
		}
		addFragment := func(start, end int) {
			offsets := sources[i].offsets
			fragments = append(fragments, SVGTextFragment{
				Text:        textContent[start:end],
				StartOffset: start,
				EndOffset:   end,
				Element:     item.Element,
				Style:       item.Style,
				TextNode:    sources[i].node,
				NodeOffsets: offsets[start-item.StartOffset : end-item.StartOffset+1 : end-item.StartOffset+1],
			})
		}
		if !needsSVGSegmentation {
			addFragment(item.StartOffset, item.EndOffset)
			continue
		}
		segmentStart := item.StartOffset
		for offset := item.StartOffset; offset < item.EndOffset; {
			clusterEnd := offset + texts.LengthOfGraphemeCluster(textContent[:item.EndOffset], offset)
			shouldSplit := clusterEnd == item.EndOffset
			for offset < clusterEnd {
				_, size := utf8.DecodeRuneInString(textContent[offset:clusterEnd])
				offset += size
				svgAddressableOffset++
				charData := resolvedIterator.AdvanceTo(svgAddressableOffset)
				shouldSplit = shouldSplit || inTextLengthSpacing(svgAddressableOffset) ||
					charData.HasX() || charData.HasY() || charData.HasDx() || charData.HasDy()
			}
			if shouldSplit {
				addFragment(segmentStart, offset)
				segmentStart = offset
			}
		}
	}
	return fragments
}

// Layout measures the fragments with measurer and positions them
// (SvgTextLayoutAlgorithm), and sets the object bounding box. The painter
// calls it before it reads the box or a fragment's position
// (SVGTextMeasurer).
func (t *SVGText) Layout(measurer SVGTextMeasurer) {
	for i := range t.Fragments {
		f := &t.Fragments[i]
		f.InlineSize = measurer.Advance(f.Text, f.Style)
		f.Ascent, f.Descent = measurer.FontHeight(f.Style)
		// The algorithm does not write to a fragment without text.
		f.LengthAdjustScale = 1
	}
	t.box = NewSvgTextLayoutAlgorithm(t.nodeData).Layout(t.Fragments)
}

// ObjectBoundingBox returns the union of the fragments' boxes, as
// LayoutSVGText::ObjectBoundingBox unites its text items' boxes
// (layout/svg/layout_svg_text.cc:285-310). It is empty until Layout.
func (t *SVGText) ObjectBoundingBox() geometry.RectF {
	return t.box
}

// StrokeBoundingBox is the object bounding box outset by the stroke width
// when the text has a stroke, and empty when that box is. Mirrors
// LayoutSVGText::StrokeBoundingBox and SVGLayoutSupport::
// ExtendTextBBoxWithStroke (layout_svg_text.cc:312-319,
// svg_layout_support.cc:253-268).
func (t *SVGText) StrokeBoundingBox() geometry.RectF {
	if t.box.IsEmpty() {
		return geometry.RectF{}
	}
	if t.Style == nil || t.Style.GetStroke().Kind == css.SVGPaintNone {
		return t.box
	}
	return t.box.Outset(t.Style.GetStrokeWidth())
}

// LocalTransform returns the parsed `transform` attribute; a specified CSS
// transform replaces it at paint time (ElementTransform).
func (t *SVGText) LocalTransform() geometry.AffineTransform {
	return t.transform
}

// UpdateSVGLayout is a no-op, mirroring SVGShape's Phase-2-era
// UpdateSVGLayout: the fragments were cut at construction time, and they
// are positioned when the painter brings a measurer (Layout).
func (t *SVGText) UpdateSVGLayout(info SVGLayoutInfo) SVGLayoutResult {
	return SVGLayoutResult{}
}

// Paint is a no-op — pkg/render/svg_text_painter.go drives the actual
// glyph rasterization, same split as SVGShape.Paint.
func (t *SVGText) Paint(ctx *SVGPaintContext) {
	// Intentionally empty; see doc comment above.
}
