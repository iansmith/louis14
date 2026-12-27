package text

import (
	"slices"
	"testing"
)

// RemoveOldest removes the value that was neither put nor got for the longest
// time.
func TestLRUCache(t *testing.T) {
	var c lruCache[string, int]
	if _, ok := c.RemoveOldest(); ok {
		t.Error("RemoveOldest of an empty cache: true")
	}
	c.Put("a", 1)
	c.Put("b", 2)
	c.Put("c", 3)
	if v, ok := c.Get("a"); !ok || v != 1 {
		t.Errorf(`Get("a") = %v, %v, want 1, true`, v, ok)
	}
	if got := slices.Collect(c.Values()); !slices.Equal(got, []int{1, 3, 2}) {
		t.Errorf("Values = %v, want the last used first: 1 3 2", got)
	}
	for i, want := range []int{2, 3, 1} {
		if v, ok := c.RemoveOldest(); !ok || v != want || c.Len() != 2-i {
			t.Errorf("RemoveOldest = %v, %v leaving %d, want %d, true leaving %d", v, ok, c.Len(), want, 2-i)
		}
	}
	if _, ok := c.Get("a"); ok {
		t.Error("a removed key is still found")
	}
}
