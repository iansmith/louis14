package css

import (
	"slices"
	"testing"

	"louis14/pkg/html"
)

// TestOfTypeSelectorsCompareExpandedNames: an element's type is its local
// name and namespace, never its prefix (NthIndexData::NthOfTypeIndex,
// core/dom/nth_index_cache.cc:316 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// WPT selectors/of-type-selectors.xhtml).
func TestOfTypeSelectorsCompareExpandedNames(t *testing.T) {
	doc, err := html.ParseDocument(`<div xmlns="http://www.w3.org/1999/xhtml" xmlns:html="http://www.w3.org/1999/xhtml"><p>0</p><p>1</p><html:p>2</html:p><p xmlns="http://www.example.com/ns">3</p><p xmlns="">4</p></div>`,
		"application/xhtml+xml", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	children := doc.Root.Children[0].Children
	for _, tc := range []struct {
		selector string
		want     []int
	}{
		{"*|*:first-of-type", []int{0, 3, 4}},
		{"*|*:nth-of-type(1)", []int{0, 3, 4}},
		{"*|*:nth-of-type(3)", []int{2}},
		{"*|*:last-of-type", []int{2, 3, 4}},
		{"*|*:nth-last-of-type(3)", []int{0}},
		{"*|*:only-of-type", []int{3, 4}},
		// A type selector matches the local name.
		{"p:nth-child(3)", []int{2}},
	} {
		selector := ParseSelector(tc.selector)
		var got []int
		for i, c := range children {
			if MatchesSelector(c, selector) {
				got = append(got, i)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s matches %v, want %v", tc.selector, got, tc.want)
		}
	}
}
