package html

import (
	"slices"
	"testing"
)

// The cases are those of NamesMap::Set's state table
// (core/dom/names_map.cc:52-90 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestNamesMap(t *testing.T) {
	for _, tc := range []struct {
		source, key string
		want        []string
	}{
		{"a", "a", []string{"a"}},
		{" a , b ", "b", []string{"b"}},
		{"a:x", "a", []string{"x"}},
		{"a:x", "x", nil},
		{"a : x", "a", []string{"x"}},
		{"a:x, a:y, a", "a", []string{"x", "y", "a"}},
		{"a b", "a", nil},
		{"a:x y, b", "a", nil},
		{"a:x y, b", "b", []string{"b"}},
		{"a::x, b", "a", nil},
		{"a:x:y, b", "a", nil},
		{":x, b", "b", []string{"b"}},
		{"a:, b", "a", nil},
		{"", "", nil},
	} {
		if got := NewNamesMap(tc.source).Get(tc.key); !slices.Equal(got, tc.want) {
			t.Errorf("exportparts=%q: %q is exported as %q, want %q", tc.source, tc.key, got, tc.want)
		}
	}
}
