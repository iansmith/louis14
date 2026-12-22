package svg

// SvgResolvedCharacterData is the data of the addressable character at
// Index, an index in code points into the text content of the SVG text's
// inline formatting context. Blink's std::pair<unsigned, SvgCharacterData>
// (core/layout/svg/svg_inline_node_data.h:45 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type SvgResolvedCharacterData struct {
	Index int
	Data  SvgCharacterData
}

// SVGLengthAdjustType is the value of the lengthAdjust attribute. Mirrors
// Blink's SVGLengthAdjustType (core/svg/svg_text_content_element.h:37-41 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without its unknown value,
// which only the DOM interface gives.
type SVGLengthAdjustType int

const (
	// SVGLengthAdjustSpacing, the initial value: only the gaps between
	// the characters change.
	SVGLengthAdjustSpacing SVGLengthAdjustType = iota
	// SVGLengthAdjustSpacingAndGlyphs: the glyphs are stretched too.
	SVGLengthAdjustSpacingAndGlyphs
)

// SvgTextContentRange is the range of addressable characters, StartIndex
// to EndIndex inclusive, of one element with a textLength. Mirrors Blink's
// SvgTextContentRange (core/layout/svg/svg_inline_node_data.h:16-27 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// TextLength and LengthAdjust stand for Blink's layout_object, from whose
// element Blink reads the two attributes where it uses them
// (SvgTextLayoutAlgorithm::ResolveTextLength, LineBreaker::
// ShouldCreateNewSvgSegment). SvgTextLayoutAttributesBuilder, which holds
// the length context, resolves them once.
type SvgTextContentRange struct {
	StartIndex int
	EndIndex   int

	// TextLength is the textLength attribute in user units, above 0.
	TextLength   float64
	LengthAdjust SVGLengthAdjustType
}

// SvgInlineNodeData is the SVG-specific data of an SVG text's inline
// formatting context. Mirrors Blink's SvgInlineNodeData
// (core/layout/svg/svg_inline_node_data.h:39-49 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Its text_path_range_list and
// chunk_offsets come with <textPath> and bidi text chunks.
type SvgInlineNodeData struct {
	// CharacterDataList is sparse and ordered by Index: it holds only the
	// characters that have some data. Read it through
	// ResolvedTextLayoutAttributesIterator.
	CharacterDataList []SvgResolvedCharacterData

	// TextLengthRangeList holds the ranges of the elements with a valid
	// textLength, in the order of their close tags: an element's
	// descendants are before it.
	TextLengthRangeList []SvgTextContentRange
}
