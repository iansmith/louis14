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

// SvgInlineNodeData is the SVG-specific data of an SVG text's inline
// formatting context. Mirrors Blink's SvgInlineNodeData
// (core/layout/svg/svg_inline_node_data.h:39-49 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Its text_length_range_list,
// text_path_range_list and chunk_offsets, and the SvgTextContentRange they
// hold (:16-27 of the same file), come with textLength, <textPath> and bidi
// text chunks.
type SvgInlineNodeData struct {
	// CharacterDataList is sparse and ordered by Index: it holds only the
	// characters that have some data. Read it through
	// ResolvedTextLayoutAttributesIterator.
	CharacterDataList []SvgResolvedCharacterData
}
