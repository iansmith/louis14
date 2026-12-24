package wtf

import (
	"slices"
	"testing"
)

func entries(pairs ...[2]int) []TextOffsetMapEntry {
	var out []TextOffsetMapEntry
	for _, p := range pairs {
		out = append(out, TextOffsetMapEntry{Source: p[0], Target: p[1]})
	}
	return out
}

func mapOf(pairs ...[2]int) *TextOffsetMap {
	m := &TextOffsetMap{}
	for _, p := range pairs {
		m.Append(p[0], p[1])
	}
	return m
}

// TestTextOffsetMap_MergeConstructor is TextOffsetMapTest.MergeConstructor
// (platform/wtf/text/text_offset_map_test.cc:15-75 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The data has no unit: it holds
// for offsets in bytes as it does for Blink's UTF-16 ones.
func TestTextOffsetMap_MergeConstructor(t *testing.T) {
	tests := []struct {
		length1  int
		map12    *TextOffsetMap
		length2  int
		map23    *TextOffsetMap
		length3  int
		expected []TextOffsetMapEntry
	}{
		{3, mapOf(), 3, mapOf(), 3, entries()},
		{3, mapOf([2]int{1, 2}), 4, mapOf(), 4, entries([2]int{1, 2})},
		{7, mapOf([2]int{1, 2}, [2]int{3, 3}, [2]int{5, 4}), 6, mapOf(), 6, entries([2]int{1, 2}, [2]int{3, 3}, [2]int{5, 4})},
		{3, mapOf(), 3, mapOf([2]int{1, 2}), 4, entries([2]int{1, 2})},
		{7, mapOf(), 7, mapOf([2]int{1, 2}, [2]int{3, 3}, [2]int{5, 4}), 6, entries([2]int{1, 2}, [2]int{3, 3}, [2]int{5, 4})},
		// "abc" -> "aabc" -> "aaabc"
		{3, mapOf([2]int{1, 2}), 4, mapOf([2]int{2, 3}), 5, entries([2]int{1, 3})},
		// "abc" -> "aabc" -> "abc"
		{3, mapOf([2]int{1, 2}), 4, mapOf([2]int{2, 1}), 3, entries()},
		// "abcde" -> "aabbcdee" -> "aabbcddee"
		{5, mapOf([2]int{1, 2}, [2]int{2, 4}, [2]int{4, 7}), 8, mapOf([2]int{5, 6}), 9,
			entries([2]int{1, 2}, [2]int{2, 4}, [2]int{3, 6}, [2]int{4, 8})},
		// "abcde" -> "abde" -> "aabdde"
		{5, mapOf([2]int{3, 2}), 4, mapOf([2]int{1, 2}, [2]int{3, 5}), 6, entries([2]int{1, 2}, [2]int{3, 3}, [2]int{4, 5})},
		// crbug.com/1520775: "ABabCDcdE" -> "ABbCDdE" -> "ABCDE"
		{9, mapOf([2]int{3, 2}, [2]int{7, 5}), 7, mapOf([2]int{3, 2}, [2]int{6, 4}), 5, entries([2]int{4, 2}, [2]int{8, 4})},
		// "ABC" -> "AaBCc" -> "AbaBCdc"
		{3, mapOf([2]int{1, 2}, [2]int{3, 5}), 5, mapOf([2]int{1, 2}, [2]int{4, 6}), 7, entries([2]int{1, 3}, [2]int{3, 7})},
		// crbug.com/379254069: "A" -> "Aab" -> "Ab"
		{1, mapOf([2]int{1, 3}), 3, mapOf([2]int{2, 1}), 2, entries([2]int{1, 2})},
		// crbug.com/396666438: "ABcD" -> "ABbcD" -> "ABbD"
		{4, mapOf([2]int{2, 3}), 5, mapOf([2]int{4, 3}), 4, entries([2]int{3, 2}, [2]int{3, 3})},
	}
	for i, tt := range tests {
		merged := NewTextOffsetMap(tt.length1, tt.map12, tt.length2, tt.map23, tt.length3)
		if !slices.Equal(merged.Entries(), tt.expected) {
			t.Errorf("case %d: %v then %v: got %v, want %v", i, tt.map12.Entries(), tt.map23.Entries(), merged.Entries(), tt.expected)
		}
	}
}

// TestTextOffsetMap_CreateLengthMap is TextOffsetMapTest.CreateLengthMap
// (text_offset_map_test.cc:77-103 @ the same SHA) in this package's unit:
// one element for each byte of the transformed text, holding how many bytes
// of the source it stands for. Blink's values, in UTF-16 units, are in the
// comments.
func TestTextOffsetMap_CreateLengthMap(t *testing.T) {
	tests := []struct {
		locale, source, expected string
		expectedMap              []int
	}{
		{"", "", "", nil},
		{"", "z", "Z", nil},
		// Blink: {2, 2}. "i" is one byte and U+0307 two.
		{"lt", "i\u0307i\u0307", "II", []int{3, 3}},
		// Blink: {1, 2, 1, 1, 2, 1}.
		{"lt", "zi\u0307zzi\u0307z", "ZIZZIZ", []int{1, 3, 1, 1, 3, 1}},
		// Blink: {2, 1, 0, 2}. U+00DF and "SS" are both two bytes.
		{"lt", "i\u0307\u00dfi\u0307", "ISSI", []int{3, 1, 1, 3}},
		// Blink: {1, 0, 1, 0}. No length changes in bytes, so no map.
		{"lt", "\u00df\u00df", "SSSS", nil},
		// Blink: {1, 0, 2, 1, 0}.
		{"lt", "\u00dfi\u0307\u00df", "SSISS", []int{1, 1, 3, 1, 1}},
		// U+FB01 is three bytes and "FI" two.
		{"", "a\ufb01b", "AFIB", []int{1, 1, 2, 1}},
		// U+0149 is two bytes and U+02BC "N" three.
		{"", "a\u0149b", "A\u02bcNB", []int{1, 1, 1, 0, 1}},
	}
	for _, tt := range tests {
		var offsetMap TextOffsetMap
		transformed := NewCaseMap(NewCaseMapLocale(tt.locale)).ToUpper(tt.source, &offsetMap)
		if transformed != tt.expected {
			t.Errorf("ToUpper(%q, %q) = %q, want %q", tt.source, tt.locale, transformed, tt.expected)
			continue
		}
		got := offsetMap.CreateLengthMap(len(tt.source), len(transformed))
		if !slices.Equal(got, tt.expectedMap) {
			t.Errorf("CreateLengthMap of %q -> %q = %v, want %v", tt.source, transformed, got, tt.expectedMap)
		}
	}
}

// TestTextOffsetMap_CreateLengthMapCombiningMark is
// TextOffsetMapTest.CreateLengthMapCombiningMark (text_offset_map_test.cc:
// 105-114 @ the same SHA).
func TestTextOffsetMap_CreateLengthMapCombiningMark(t *testing.T) {
	var offsetMap TextOffsetMap
	offsetMap.Append(1000, 1)
	lengthMap := offsetMap.CreateLengthMap(1000, 1)
	if len(lengthMap) != 1 || lengthMap[0] != 1000 {
		t.Errorf("length map = %v, want [1000]", lengthMap)
	}
}

// TestTextOffsetMap_CreateLengthMapEmptyChunk: in bytes a chunk of the
// transformed text can be empty where Blink's CHECK_GE(new_chunk_length, 1)
// holds in UTF-16 (a mapping that changes the length, directly followed by a
// removed character). Its source bytes go to the element before it.
func TestTextOffsetMap_CreateLengthMapEmptyChunk(t *testing.T) {
	// Entries (2, 3) then (4, 3): a byte is added, then a chunk of the
	// transformed text is empty.
	m := mapOf([2]int{2, 3}, [2]int{4, 3})
	got := m.CreateLengthMap(5, 4)
	want := []int{1, 1, 2, 1}
	if !slices.Equal(got, want) {
		t.Errorf("length map = %v, want %v", got, want)
	}
}

// TestTextOffsetMap_MapOffset is TextOffsetMapTest.MapOffset
// (text_offset_map_test.cc:116-130 @ the same SHA), with the inverse.
func TestTextOffsetMap_MapOffset(t *testing.T) {
	var m TextOffsetMap
	if got := m.MapOffset(0); got != 0 {
		t.Errorf("empty MapOffset(0) = %d", got)
	}
	if got := m.MapOffset(10); got != 10 {
		t.Errorf("empty MapOffset(10) = %d", got)
	}
	m.Append(3, 4)
	m.Append(5, 7)
	for offset, want := range []int{0, 1, 2, 4, 5, 7, 8} {
		if got := m.MapOffset(offset); got != want {
			t.Errorf("MapOffset(%d) = %d, want %d", offset, got, want)
		}
	}
	for _, tt := range [][2]int{{0, 0}, {2, 2}, {4, 3}, {5, 4}, {7, 5}, {8, 6}} {
		if got := m.InverseMapOffset(tt[0]); got != tt[1] {
			t.Errorf("InverseMapOffset(%d) = %d, want %d", tt[0], got, tt[1])
		}
	}
}

func TestTextOffsetMap_Clear(t *testing.T) {
	m := mapOf([2]int{1, 2})
	if m.IsEmpty() {
		t.Fatal("a map with an entry is empty")
	}
	m.Clear()
	if !m.IsEmpty() || len(m.Entries()) != 0 {
		t.Errorf("after Clear: %v", m.Entries())
	}
}
