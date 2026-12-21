package svg

// ResolvedTextLayoutAttributesIterator wraps the sparse list of
// SvgInlineNodeData.CharacterDataList so that it looks to hold a
// SvgCharacterData for every addressable index. Mirrors Blink's
// ResolvedTextLayoutAttributesIterator
// (core/layout/svg/resolved_text_layout_attributes_iterator.h:31-67 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ResolvedTextLayoutAttributesIterator struct {
	resolved []SvgResolvedCharacterData
	index    int
}

func NewResolvedTextLayoutAttributesIterator(resolved []SvgResolvedCharacterData) *ResolvedTextLayoutAttributesIterator {
	return &ResolvedTextLayoutAttributesIterator{resolved: resolved}
}

// AdvanceTo returns the data of the character at addressableIndex: its
// entry in the list, or a SvgCharacterData with nothing set when it has
// none. Successive calls must not go back to a smaller index.
func (it *ResolvedTextLayoutAttributesIterator) AdvanceTo(addressableIndex int) SvgCharacterData {
	for it.index < len(it.resolved) && it.resolved[it.index].Index < addressableIndex {
		it.index++
	}
	if it.index < len(it.resolved) && it.resolved[it.index].Index == addressableIndex {
		return it.resolved[it.index].Data
	}
	return NewSvgCharacterData()
}
