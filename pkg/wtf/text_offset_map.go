// Package wtf holds ports of Blink's platform/wtf/text.
package wtf

import (
	"slices"
	"sort"
)

// TextOffsetMapEntry is TextOffsetMap::Entry (platform/wtf/text/
// text_offset_map.h @ feb46ee808abee961e9321277b70b55697d3f8ad; the same
// type @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the offsets, in the
// source and in the transformed text, of the end of a piece whose length the
// transform changed.
type TextOffsetMapEntry struct {
	Source, Target int
}

// TextOffsetMap is Blink's TextOffsetMap (platform/wtf/text/
// text_offset_map.cc:28-171 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// the same lines @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the
// places where a transform of a text changed its length, so that an offset
// in one text can be mapped to the other.
//
// Blink counts UTF-16 code units. The texts here are UTF-8 and the offsets
// are bytes, so an entry stands at every piece whose length in bytes
// changed. An offset mapped from the inside of such a piece can fall in the
// middle of a character of the other text: the one who maps it holds that
// text and moves the offset back to the start of the character.
type TextOffsetMap struct {
	entries []TextOffsetMapEntry
}

// NewTextOffsetMap is the constructor of TextOffsetMap that composes two
// maps (text_offset_map.cc:28-77 @ feb46ee8): map12 is the map of a
// transform of a text of length1 to one of length2, and map23 that of a
// transform of the result to a text of length3.
func NewTextOffsetMap(length1 int, map12 *TextOffsetMap, length2 int, map23 *TextOffsetMap, length3 int) TextOffsetMap {
	if map12.IsEmpty() {
		return TextOffsetMap{entries: slices.Clone(map23.entries)}
	}
	if map23.IsEmpty() {
		return TextOffsetMap{entries: slices.Clone(map12.entries)}
	}

	lengthMap12 := map12.CreateLengthMap(length1, length2)
	lengthMap := map23.CreateLengthMap(length2, length3)
	index12 := 0
	for index23, length := range lengthMap {
		sum := 0
		isStartingAtMiddle := length > 0 && lengthMap12[index12] == 0
		for range length {
			sum += lengthMap12[index12]
			index12++
		}
		lengthMap[index23] = sum
		if isStartingAtMiddle {
			lengthMap[index23] = 0
			lengthMap[index23-1] += sum
		}
	}

	var merged TextOffsetMap
	sourceIndex := 0
	for destIndex := 0; destIndex < len(lengthMap); destIndex++ {
		sourceLength := lengthMap[destIndex]
		sourceIndex += sourceLength
		destLength := 1
		if sourceLength == 1 {
			for destIndex+1 < len(lengthMap) && lengthMap[destIndex+1] == 0 {
				destIndex++
				destLength++
			}
		}
		if sourceLength != destLength {
			merged.Append(sourceIndex, destIndex+1)
		}
	}
	return merged
}

// IsEmpty is TextOffsetMap::IsEmpty. A nil map is empty.
func (m *TextOffsetMap) IsEmpty() bool { return m == nil || len(m.entries) == 0 }

// Entries is TextOffsetMap::Entries.
func (m *TextOffsetMap) Entries() []TextOffsetMapEntry {
	if m == nil {
		return nil
	}
	return m.entries
}

// Clear is TextOffsetMap::Clear.
func (m *TextOffsetMap) Clear() { m.entries = m.entries[:0] }

// Append is TextOffsetMap::Append(source, target)
// (text_offset_map.cc:78-82 @ feb46ee8).
func (m *TextOffsetMap) Append(source, target int) {
	m.entries = append(m.entries, TextOffsetMapEntry{Source: source, Target: target})
}

// CreateLengthMap is TextOffsetMap::CreateLengthMap
// (text_offset_map.cc:100-143 @ feb46ee8): one element for each unit of the
// transformed text, holding how many units of the source it stands for. An
// empty map gives no elements.
//
// In bytes a piece of the transformed text between two entries can be
// empty, which Blink's UTF-16 maps never have (its
// CHECK_GE(new_chunk_length, 1)): the bytes of the source of such a piece
// go to the element before it.
func (m *TextOffsetMap) CreateLengthMap(oldLength, newLength int) []int {
	if m.IsEmpty() {
		return nil
	}
	lengthMap := make([]int, 0, newLength)
	oldOffset, newOffset := 0, 0
	for _, entry := range m.entries {
		oldChunkLength := entry.Source - oldOffset
		newChunkLength := entry.Target - newOffset
		switch {
		case oldChunkLength < newChunkLength:
			for i := range newChunkLength {
				if i < oldChunkLength {
					lengthMap = append(lengthMap, 1)
				} else {
					lengthMap = append(lengthMap, 0)
				}
			}
		case newChunkLength == 0:
			if len(lengthMap) > 0 {
				lengthMap[len(lengthMap)-1] += oldChunkLength
			}
		case oldChunkLength > newChunkLength:
			for range newChunkLength - 1 {
				lengthMap = append(lengthMap, 1)
			}
			lengthMap = append(lengthMap, 1+oldChunkLength-newChunkLength)
		default:
			for range newChunkLength {
				lengthMap = append(lengthMap, 1)
			}
		}
		oldOffset, newOffset = entry.Source, entry.Target
	}
	for ; newOffset < newLength; newOffset++ {
		lengthMap = append(lengthMap, 1)
	}
	return lengthMap
}

// MapOffset is TextOffsetMap::MapOffset (text_offset_map.cc:145-157 @
// feb46ee8): the offset in the transformed text of an offset in the source.
func (m *TextOffsetMap) MapOffset(offset int) int {
	entries := m.Entries()
	i := sort.Search(len(entries), func(i int) bool { return entries[i].Source > offset })
	if i == 0 {
		return offset
	}
	last := entries[i-1]
	return offset + last.Target - last.Source
}

// InverseMapOffset is TextOffsetMap::InverseMapOffset
// (text_offset_map.cc:159-171 @ feb46ee8): the offset in the source of an
// offset in the transformed text.
func (m *TextOffsetMap) InverseMapOffset(offset int) int {
	entries := m.Entries()
	i := sort.Search(len(entries), func(i int) bool { return entries[i].Target > offset })
	if i == 0 {
		return offset
	}
	last := entries[i-1]
	return offset + last.Source - last.Target
}
