package layout

import (
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text"

	"github.com/go-text/typesetting/language"
)

// segmentEnds is where the ranges end (ToEndOffsetList, core/layout/inline/
// inline_node_test.cc:141 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func segmentEnds(ranges []text.RunSegmenterRange) []int {
	var ends []int
	for _, r := range ranges {
		ends = append(ends, r.End)
	}
	return ends
}

// segment is what the tests check of a segment.
type segment struct {
	end         int
	script      language.Script
	orientation text.RenderOrientation
}

// segmentsOf returns the segments of content.
func segmentsOf(segments *InlineItemSegments, content string) []segment {
	var all []segment
	for _, r := range segments.Ranges(0, len(content), 0) {
		all = append(all, segment{r.End, r.Script, r.RenderOrientation})
	}
	return all
}

// TestInlineItemSegments_Ranges is InlineNodeTest.SegmentRanges (core/layout/
// inline/inline_node_test.cc:1386-1431 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Its offsets 0, 1, 2, 3, 7, 8, 9,
// 10 and 12 are 0, 3, 4, 5, 9, 12, 13, 14 and 16 in bytes.
func TestInlineItemSegments_Ranges(t *testing.T) {
	data := collectShapedItems(t, notoSerifFonts(t), "", "\u306Forange\u304C<span>text</span>")
	if data.segments == nil {
		t.Fatal("the text has no segments")
	}
	// The items are the first text, the open tag, the second text and the
	// close tag; Blink's test names the open tag, which is where the second
	// text starts too.
	for _, c := range []struct {
		start, end, item int
		want             []int
	}{
		// The full text: the end of every segment.
		{0, 16, 0, []int{3, 9, 12, 16}},
		// Within a segment, from the first item.
		{0, 3, 0, []int{3}},
		{4, 5, 0, []int{5}},
		{9, 12, 0, []int{12}},
		// Across segments.
		{0, 12, 0, []int{3, 9, 12}},
		{4, 12, 0, []int{9, 12}},
		{4, 14, 0, []int{9, 12, 14}},
		{9, 14, 0, []int{12, 14}},
		// From the second item.
		{12, 13, 1, []int{13}},
		{12, 14, 1, []int{14}},
		{13, 16, 1, []int{16}},
		{13, 16, 2, []int{16}},
	} {
		if got := segmentEnds(data.segments.Ranges(c.start, c.end, c.item)); !slices.Equal(got, c.want) {
			t.Errorf("ranges of %d to %d from item %d end at %v, want %v", c.start, c.end, c.item, got, c.want)
		}
	}
}

// TestSegmentText checks what the segments of a text are: none where one
// script, orientation and font choice hold for all of it, which its text
// items have then (InlineNode::SegmentScriptRuns and SegmentFontOrientation,
// core/layout/inline/inline_node.cc:1213 and :1279 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1223 and :1289 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSegmentText(t *testing.T) {
	const keep, rotate = text.OrientationKeep, text.OrientationRotateSideways
	const vertical = "writing-mode:vertical-rl;"
	fonts := notoSerifFonts(t)
	for _, c := range []struct {
		name, style, content string
		want                 []segment
		item                 language.Script // of the text items, where there are no segments
	}{
		{"Latin", "", "ab<i>cd</i>", nil, language.Latin},
		{"Latin beside an atomic inline", "", `ab<b style="display:inline-block"></b>cd`, nil, language.Latin},
		{"one other script", "", "\u3042<i>\u3044</i>", nil, language.Hiragana},
		{"two scripts", "", "a<i>\u3042</i>", []segment{{1, language.Latin, keep}, {4, language.Hiragana, keep}}, 0},
		{"a script across items", "", "a<i>b\u3042</i>\u3044", []segment{{2, language.Latin, keep}, {8, language.Hiragana, keep}}, 0},
		{"vertical mixed Latin", vertical, "ab", []segment{{2, language.Latin, rotate}}, 0},
		{"vertical upright", vertical + "text-orientation:upright", "ab", nil, language.Latin},
		{"vertical mixed, two scripts", vertical, "a\u3042b", []segment{{1, language.Latin, rotate}, {4, language.Hiragana, keep}, {5, language.Latin, rotate}}, 0},
		// Every mixed item is cut from the text around it, with the orientation
		// it has just given the segment (PopulateItemsFromFontOrientation sets
		// it before Split copies it). An item that is not mixed has no use for
		// the one it is left with.
		{"vertical mixed, two items", vertical, "ab<i>cd</i>", []segment{{2, language.Latin, rotate}, {4, language.Latin, rotate}}, 0},
		{"vertical, a sideways item", vertical, `ab<i style="text-orientation:sideways">cd</i>ef`,
			[]segment{{2, language.Latin, rotate}, {4, language.Latin, rotate}, {6, language.Latin, rotate}}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := collectShapedItems(t, fonts, c.style, c.content)
			if c.want == nil {
				if data.segments != nil {
					t.Fatalf("segments %v, want none", segmentsOf(data.segments, data.TextContent))
				}
				for _, item := range textItems(data) {
					if item.segmentData.script != c.item {
						t.Errorf("text item at %d has script %v, want %v", item.StartOffset, item.segmentData.script, c.item)
					}
				}
				return
			}
			if data.segments == nil {
				t.Fatal("no segments")
			}
			if got := segmentsOf(data.segments, data.TextContent); !slices.Equal(got, c.want) {
				t.Errorf("segments %v, want %v", got, c.want)
			}
		})
	}
}

// TestInlineItemSegments_AppendMixedFontOrientation: a range that starts and
// ends inside segments cuts both (InlineItemSegments::
// PopulateItemsFromFontOrientation and Split, core/layout/inline/
// inline_item_segment.cc:182-223 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :191-232 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestInlineItemSegments_AppendMixedFontOrientation(t *testing.T) {
	const content = "ab\u3042\u3044cd" // bytes 0-2, 2-8, 8-10
	segmenter := text.NewRunSegmenter(content, css.FontOrientationHorizontal)
	first, ok := segmenter.Consume()
	if !ok {
		t.Fatal("no script run")
	}
	var segments InlineItemSegments
	segments.ComputeSegments(segmenter, first)
	next := segments.AppendMixedFontOrientation(content, 1, 5, 0)
	if next != 3 {
		t.Errorf("the next segment is %d, want 3", next)
	}
	segments.ComputeItemIndex([]*InlineItem{{Type: InlineItemText, EndOffset: len(content)}})
	const keep, rotate = text.OrientationKeep, text.OrientationRotateSideways
	want := []segment{
		{1, language.Latin, keep}, {2, language.Latin, rotate},
		{5, language.Hiragana, keep}, {8, language.Hiragana, keep}, {10, language.Latin, keep},
	}
	if got := segmentsOf(&segments, content); !slices.Equal(got, want) {
		t.Errorf("segments %v, want %v", got, want)
	}
}
