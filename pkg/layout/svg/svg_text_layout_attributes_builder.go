package svg

import (
	"strings"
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

// svgTextLengthContext is an element with a valid textLength that is open,
// and the index of its first addressable character. Mirrors
// SVGTextLengthContext (:21-29), with the attribute values
// SvgTextContentRange keeps.
type svgTextLengthContext struct {
	element      ElementAdapter
	startIndex   int
	textLength   float64
	lengthAdjust SVGLengthAdjustType
}

// camelCaseAttribute returns the attribute of elt whose name in SVG is
// name, which has capitals. no Blink analog: louis14's HTML parser keeps
// the name of an SVG element's attribute in lower case, where the HTML
// specification has it adjusted to the SVG name, so an inline <svg> has the
// one and an SVG document the other, as for viewBox (svg_root.go,
// svg_container.go). LOU-1304 is the parser's missing "adjust SVG
// attributes" step; this goes with it.
func camelCaseAttribute(elt ElementAdapter, name string) (string, bool) {
	if value, ok := elt.Attribute(name); ok {
		return value, true
	}
	return elt.Attribute(strings.ToLower(name))
}

// textLengthContext returns the text length context of elt starting at
// startIndex, and whether elt has a valid textLength: the attribute is a
// length above 0. Mirrors HasValidTextLength (:215-230); an attribute that
// does not parse is the 0 Blink's SVGLength holds then. textLength is a
// length along the width (SVGAnimatedTextLength,
// svg/svg_text_content_element.cc:66-72), and lengthAdjust is spacing
// unless it is exactly spacingAndGlyphs (:90-94 of that file;
// SVGEnumeration::SetValueAsString, svg/svg_enumeration.cc:51-59).
func (b *SvgTextLayoutAttributesBuilder) textLengthContext(elt ElementAdapter, style *css.Style, startIndex int) (svgTextLengthContext, bool) {
	value, ok := camelCaseAttribute(elt, "textLength")
	if !ok {
		return svgTextLengthContext{}, false
	}
	textLength, ok := svgLengthValue(strings.TrimSpace(value), LengthModeWidth, b.lengthCtx, style)
	if !ok || !(textLength > 0) {
		return svgTextLengthContext{}, false
	}
	context := svgTextLengthContext{element: elt, startIndex: startIndex, textLength: textLength}
	if adjust, _ := camelCaseAttribute(elt, "lengthAdjust"); adjust == "spacingAndGlyphs" {
		context.lengthAdjust = SVGLengthAdjustSpacingAndGlyphs
	}
	return context, true
}

// closeTextLength appends the range of the innermost open text length
// context, which ends before the character at addressableIndex, unless it
// holds no character (:294-302, :393-399).
func (b *SvgTextLayoutAttributesBuilder) closeTextLength(context svgTextLengthContext, addressableIndex int) {
	if context.startIndex == addressableIndex {
		return
	}
	b.textLengthRangeList = append(b.textLengthRangeList, SvgTextContentRange{
		StartIndex:   context.startIndex,
		EndIndex:     addressableIndex - 1,
		TextLength:   context.textLength,
		LengthAdjust: context.lengthAdjust,
	})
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
// Left out, with <textPath>: the text path range list and its branches of
// Build (:250-252, :267-273, :282-293, :315-316, :326-336, :343-355).
type SvgTextLayoutAttributesBuilder struct {
	// textElement, style and lengthCtx are the <text> element, its
	// computed style and the length context its attributes resolve in:
	// what Blink reads from block_flow_.
	textElement ElementAdapter
	style       *css.Style
	lengthCtx   SVGLengthContext

	// resolved and textLengthRangeList are the result of Build.
	resolved            []SvgResolvedCharacterData
	textLengthRangeList []SvgTextContentRange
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
// that has positioning attributes (LayoutObject::IsSVGTSpan, :265, :280)
// and, <textPath> not being laid out, the one that is a text content
// element with a textLength (HasValidTextLength asks any inline, :274).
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
	var textLengthStack []svgTextLengthContext
	addressableIndex := 0
	isFirstChar := true
	horizontal := b.style == nil || !css.IsVerticalWritingMode(b.style)

	attrStack.push(newLayoutAttributesIterator(b.textElement, b.style, b.lengthCtx))
	if context, ok := b.textLengthContext(b.textElement, b.style, addressableIndex); ok {
		textLengthStack = append(textLengthStack, context)
	}
	for _, item := range items {
		switch item.Type {
		case SVGInlineItemOpenTag:
			if isSVGTSpan(item) {
				attrStack.push(newLayoutAttributesIterator(item.Element, item.Style, b.lengthCtx))
				if context, ok := b.textLengthContext(item.Element, item.Style, addressableIndex); ok {
					textLengthStack = append(textLengthStack, context)
				}
			}
		case SVGInlineItemCloseTag:
			if isSVGTSpan(item) {
				attrStack.pop()
			}
			if last := len(textLengthStack) - 1; last >= 0 && textLengthStack[last].element == item.Element {
				b.closeTextLength(textLengthStack[last], addressableIndex)
				textLengthStack = textLengthStack[:last]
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
	// What is left is the <text>'s own.
	if len(textLengthStack) > 0 {
		b.closeTextLength(textLengthStack[0], addressableIndex)
	}
}

// CreateSvgInlineNodeData hands over the result of Build. Call it once,
// after Build (:404-410).
func (b *SvgTextLayoutAttributesBuilder) CreateSvgInlineNodeData() *SvgInlineNodeData {
	data := &SvgInlineNodeData{CharacterDataList: b.resolved, TextLengthRangeList: b.textLengthRangeList}
	b.resolved, b.textLengthRangeList = nil, nil
	return data
}

// IfcTextContentOffsetAt returns the byte offset in the text content of
// the character of the index-th entry of the resolved list. Call it after
// Build (:412-415).
func (b *SvgTextLayoutAttributesBuilder) IfcTextContentOffsetAt(index int) int {
	return b.ifcTextContentOffsets[index]
}
