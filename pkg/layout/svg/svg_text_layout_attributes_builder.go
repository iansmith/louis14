package svg

import (
	"unicode/utf8"

	"louis14/pkg/css"
)

// Every Blink reference in this file is under core/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; a bare `:N` is
// layout/svg/svg_text_layout_attributes_builder.cc.

// SVGInlineItemType is the kind of an SVGInlineItem, named as pkg/layout's
// InlineItemType names Blink's InlineItem::Type.
type SVGInlineItemType int

const (
	// SVGInlineItemText is a run of the text content.
	SVGInlineItemText SVGInlineItemType = iota
	// SVGInlineItemOpenTag marks the start of an inline element that has a
	// layout object.
	SVGInlineItemOpenTag
	// SVGInlineItemCloseTag marks its end.
	SVGInlineItemCloseTag
)

// SVGInlineItem is the input of SvgTextLayoutAttributesBuilder.Build: what
// it reads of an inline item of the SVG text's inline formatting context
// (Blink's InlineItem: its type, layout object and offsets).
//
// no Blink analog as a type: Blink's SVG text is an ordinary InlineNode
// with ordinary InlineItems. louis14's layout.InlineItem cannot be used
// here, and not through an interface either: pkg/layout imports this
// package, its InlineItem exposes fields rather than methods, and its items
// come from LayoutInputNodes, which SVG text content never becomes (the SVG
// tree is built from ElementAdapters). The fields the two share have the
// same names.
type SVGInlineItem struct {
	Type SVGInlineItemType

	// Element is, on an open or close tag, the element the tag is of
	// (Blink's item.GetLayoutObject()). On a text item it is the element
	// the text takes its style from; the builder does not read it.
	Element ElementAdapter

	// Style is the computed style of Element, nil when the tree has no
	// style resolver.
	Style *css.Style

	// StartOffset and EndOffset are byte offsets into the text content. A
	// tag item is empty.
	StartOffset int
	EndOffset   int
}

// layoutAttributesIterator iterates over the x, y, dx, dy and rotate
// attributes of one text positioning element (<text> or <tspan>). Mirrors
// LayoutAttributesIterator (:43-112). The lists are those of
// SVGTextPositioningElement (svg/svg_text_positioning_element.cc:33-55): x
// and dx are lengths along the width, y and dy along the height, rotate is
// numbers. They are resolved to user units here, once, where Blink resolves
// the value it reads.
type layoutAttributesIterator struct {
	x, y, dx, dy, rotate []float64
	// consumed is how many addressable characters of this element are
	// handled.
	consumed int
}

func newLayoutAttributesIterator(elt ElementAdapter, style *css.Style, lengthCtx SVGLengthContext) layoutAttributesIterator {
	lengths := func(name string, mode SVGLengthMode) []float64 {
		value, _ := elt.Attribute(name)
		return ParseSVGLengthList(value, mode, lengthCtx, style)
	}
	rotate, _ := elt.Attribute("rotate")
	return layoutAttributesIterator{
		x:      lengths("x", LengthModeWidth),
		y:      lengths("y", LengthModeHeight),
		dx:     lengths("dx", LengthModeWidth),
		dy:     lengths("dy", LengthModeHeight),
		rotate: ParseSVGNumberList(rotate),
	}
}

// matchedOrLastRotate is the rotate of the current character: the list's
// value for it, its last value once the list is used up, and the empty
// value when the list is empty (:84-93).
func (it *layoutAttributesIterator) matchedOrLastRotate() float64 {
	if len(it.rotate) == 0 {
		return svgCharacterDataEmptyValue()
	}
	return it.rotate[min(it.consumed, len(it.rotate)-1)]
}

// layoutAttributesStack is the stack of the text positioning elements
// around the current character, the <text> at the bottom. Mirrors
// LayoutAttributesStack (:116-208).
type layoutAttributesStack []layoutAttributesIterator

func (s *layoutAttributesStack) push(it layoutAttributesIterator) { *s = append(*s, it) }
func (s *layoutAttributesStack) pop()                             { *s = (*s)[:len(*s)-1] }

// advance moves every element of the stack to its next character
// (:132-137).
func (s layoutAttributesStack) advance() {
	for i := range s {
		s[i].consumed++
	}
}

// effective is the value for the current character in the list that
// listOf selects, from the innermost element whose list still has one;
// the empty value when none has. One element's list being used up hands
// over to an outer element at the index that one has consumed (X, Y, Dx
// and Dy, :142-161).
func (s layoutAttributesStack) effective(listOf func(*layoutAttributesIterator) []float64) float64 {
	for i := len(s) - 1; i >= 0; i-- {
		if list := listOf(&s[i]); s[i].consumed < len(list) {
			return list[s[i].consumed]
		}
	}
	return svgCharacterDataEmptyValue()
}

func (s layoutAttributesStack) x() float64 {
	return s.effective(func(it *layoutAttributesIterator) []float64 { return it.x })
}

func (s layoutAttributesStack) y() float64 {
	return s.effective(func(it *layoutAttributesIterator) []float64 { return it.y })
}

func (s layoutAttributesStack) dx() float64 {
	return s.effective(func(it *layoutAttributesIterator) []float64 { return it.dx })
}

func (s layoutAttributesStack) dy() float64 {
	return s.effective(func(it *layoutAttributesIterator) []float64 { return it.dy })
}

// matchedOrLastRotate is the rotate of the innermost element that has a
// rotate list (:163-171).
func (s layoutAttributesStack) matchedOrLastRotate() float64 {
	for i := len(s) - 1; i >= 0; i-- {
		if rotate := s[i].matchedOrLastRotate(); !isSvgCharacterDataEmptyValue(rotate) {
			return rotate
		}
	}
	return svgCharacterDataEmptyValue()
}

// shouldStartAnchoredChunk reports whether the current character starts an
// anchored chunk: an x or a y is in effect for it, from any element of the
// stack. This is the branch for a position outside a <textPath> (:184-187);
// the one inside (:189-203) comes with <textPath>.
func (s layoutAttributesStack) shouldStartAnchoredChunk() bool {
	return !isSvgCharacterDataEmptyValue(s.x()) || !isSvgCharacterDataEmptyValue(s.y())
}

// hasUpdated reports whether data holds anything (:210-213).
func hasUpdated(data SvgCharacterData) bool {
	return data.HasX() || data.HasY() || data.HasDx() || data.HasDy() || data.HasRotate() || data.AnchoredChunk
}

// SvgTextLayoutAttributesBuilder builds the list of <addressable character
// index, its attribute values> of one SVG <text>: step 3, "Resolve
// character positioning", of the SVG text layout algorithm
// (https://svgwg.org/svg2-draft/text.html#TextLayoutAlgorithm), run before
// layout so that the line breaker can use the result. An addressable
// character is one code point of the text content. Mirrors Blink's
// SvgTextLayoutAttributesBuilder
// (layout/svg/svg_text_layout_attributes_builder.h:30-70).
//
// Left out, with <textPath> and textLength: the text path and text length
// range lists and their branches of Build (:247-259, :267-277, :282-302,
// :315-316, :326-336, :343-355, :393-399).
type SvgTextLayoutAttributesBuilder struct {
	// textElement, style and lengthCtx are the <text> element, its
	// computed style and the length context its attributes resolve in:
	// what Blink reads from block_flow_.
	textElement ElementAdapter
	style       *css.Style
	lengthCtx   SVGLengthContext

	// resolved is the result of Build.
	resolved []SvgResolvedCharacterData
	// ifcTextContentOffsets holds, for each entry of resolved, the offset
	// of its character in the text content.
	ifcTextContentOffsets []int
}

// NewSvgTextLayoutAttributesBuilder returns a builder for the <text>
// element text, whose computed style is style (nil when the tree has no
// style resolver: horizontal, initial font) and whose lengths resolve in
// lengthCtx.
func NewSvgTextLayoutAttributesBuilder(text ElementAdapter, style *css.Style, lengthCtx SVGLengthContext) *SvgTextLayoutAttributesBuilder {
	return &SvgTextLayoutAttributesBuilder{textElement: text, style: style, lengthCtx: lengthCtx}
}

// isSVGTSpan reports whether a tag item is of a <tspan>, the one inline
// that has positioning attributes (LayoutObject::IsSVGTSpan, :265, :280).
func isSVGTSpan(item SVGInlineItem) bool {
	return item.Element != nil && item.Element.TagName() == "tspan"
}

// Build resolves the character data of the text content ifcTextContent,
// whose inline items are items. Mirrors SvgTextLayoutAttributesBuilder::
// Build (:244-402).
//
// Only an element with an open-tag item is read: a display:contents <tspan>
// has no layout object, so no item, and its attributes take no effect. The
// tag items must be balanced, as those of a tree are: a close tag pops what
// its open tag pushed.
func (b *SvgTextLayoutAttributesBuilder) Build(ifcTextContent string, items []SVGInlineItem) {
	var attrStack layoutAttributesStack
	addressableIndex := 0
	isFirstChar := true
	horizontal := b.style == nil || !css.IsVerticalWritingMode(b.style)

	attrStack.push(newLayoutAttributesIterator(b.textElement, b.style, b.lengthCtx))
	for _, item := range items {
		switch item.Type {
		case SVGInlineItemOpenTag:
			if isSVGTSpan(item) {
				attrStack.push(newLayoutAttributesIterator(item.Element, item.Style, b.lengthCtx))
			}
		case SVGInlineItemCloseTag:
			if isSVGTSpan(item) {
				attrStack.pop()
			}
		}
		if item.Type != SVGInlineItemText {
			continue
		}

		for offset := item.StartOffset; offset < item.EndOffset; {
			data := NewSvgCharacterData()

			// 1.6.1.1. If i < new_check_count, then set the "anchored
			// chunk" flag of result[index + j] to true. Else set the flag
			// to false.
			data.AnchoredChunk = attrStack.shouldStartAnchoredChunk()

			// 1.6.1.2. If i < length of x, then set resolve_x[index + j]
			// to x[i].
			data.X = attrStack.x()

			// 1.6.1.4. If i < length of y, then set resolve_y[index + j]
			// to y[i].
			data.Y = attrStack.y()

			// Not in the specification: the initial inline offset of the
			// current text position is 0 (:357-371).
			if isFirstChar {
				isFirstChar = false
				if horizontal {
					if !data.HasX() {
						data.X = 0
					}
				} else if !data.HasY() {
					data.Y = 0
				}
			}

			// 1.6.1.6. If i < length of dx, then set resolve_dx[index + j]
			// to dx[i].
			data.Dx = attrStack.dx()

			// 1.6.1.7. If i < length of dy, then set resolve_dy[index + j]
			// to dy[i].
			data.Dy = attrStack.dy()

			// 1.6.1.8. If i < length of rotate, then set the angle value
			// of result[index + j] to rotate[i]. Otherwise, if rotate is
			// not empty, then set result[index + j] to
			// result[index + j − 1].
			data.Rotate = attrStack.matchedOrLastRotate()

			if hasUpdated(data) {
				b.resolved = append(b.resolved, SvgResolvedCharacterData{Index: addressableIndex, Data: data})
				b.ifcTextContentOffsets = append(b.ifcTextContentOffsets, offset)
			}
			addressableIndex++
			attrStack.advance()
			_, size := utf8.DecodeRuneInString(ifcTextContent[offset:item.EndOffset])
			offset += size
		}
	}
}

// CreateSvgInlineNodeData hands over the result of Build. Call it once,
// after Build (:404-410).
func (b *SvgTextLayoutAttributesBuilder) CreateSvgInlineNodeData() *SvgInlineNodeData {
	data := &SvgInlineNodeData{CharacterDataList: b.resolved}
	b.resolved = nil
	return data
}

// IfcTextContentOffsetAt returns the byte offset in the text content of
// the character of the index-th entry of the resolved list. Call it after
// Build (:412-415).
func (b *SvgTextLayoutAttributesBuilder) IfcTextContentOffsetAt(index int) int {
	return b.ifcTextContentOffsets[index]
}
