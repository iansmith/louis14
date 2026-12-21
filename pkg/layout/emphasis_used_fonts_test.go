package layout

import (
	"strings"
	"testing"

	"louis14/pkg/html"
)

// The emphasis marks of a text sit past the em height of the fonts the text
// is set in, not of its primary font alone: Han text in a serif style is set
// in Noto Sans CJK SC, whose normalized typo ascent at 16px is more than
// Liberation Serif's ascent (AdjustTextOverUnderOffsetsForEmHeight,
// core/layout/inline/ruby_utils.cc:36-79 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestEmphasisAnnotationMetricsOfFallbackFont(t *testing.T) {
	const p = `<!doctype html><p style="font:16px serif;text-emphasis:filled">`
	// A justified ruby base is painted in pieces, each with the metrics of
	// the whole text.
	const justified = p + `<ruby style="ruby-align:space-between;ruby-position:under">ab 漢字<rt style="text-emphasis:none">a much longer annotation</rt></ruby>`
	for _, tc := range []struct {
		page, text string
		want       float64
	}{{p + "ab", "ab", -1}, {p + "漢字", "漢字", 0}, {justified, "漢字", 0}, {justified, "ab ", 0}} {
		doc, err := html.Parse(tc.page)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		var walk func(b *Box)
		walk = func(b *Box) {
			if b.Text == tc.text || b.Text == strings.TrimSpace(tc.text) {
				found = true
				if got := b.AnnotationMetrics.Ascent; got != tc.want {
					t.Errorf("%s: annotation ascent = %v, want %v", tc.text, got, tc.want)
				}
			}
			for _, c := range b.Children {
				walk(c)
			}
		}
		for _, b := range NewLayoutEngine(800, 600).Layout(doc) {
			walk(b)
		}
		if !found {
			t.Errorf("%s: no box for %q", tc.page, tc.text)
		}
	}
}
