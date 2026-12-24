// Package wtf holds ports of Blink's platform/wtf/text.
package wtf

// TextOffsetMapEntry is TextOffsetMap::Entry.
type TextOffsetMapEntry struct {
	Source, Target int
}

// TextOffsetMap is not implemented yet.
type TextOffsetMap struct {
	entries []TextOffsetMapEntry
}

func NewTextOffsetMap(length1 int, map12 *TextOffsetMap, length2 int, map23 *TextOffsetMap, length3 int) TextOffsetMap {
	return TextOffsetMap{}
}

func (m *TextOffsetMap) IsEmpty() bool                 { return true }
func (m *TextOffsetMap) Entries() []TextOffsetMapEntry { return nil }
func (m *TextOffsetMap) Clear()                        {}
func (m *TextOffsetMap) Append(source, target int)     {}
func (m *TextOffsetMap) MapOffset(offset int) int      { return offset }
func (m *TextOffsetMap) InverseMapOffset(offset int) int {
	return offset
}
func (m *TextOffsetMap) CreateLengthMap(oldLength, newLength int) []int { return nil }
