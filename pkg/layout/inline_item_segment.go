package layout

import (
	"slices"
	"sort"

	"louis14/pkg/geometry"
	"louis14/pkg/text"

	"github.com/go-text/typesetting/language"
)

// segmentData is what of a run of text HarfBuzz and the choice of fonts need:
// its script, whether its characters stand upright or rotated in vertical
// text, and whether they are emoji. Blink packs the three into an unsigned
// (InlineItemSegment::PackSegmentData, core/layout/inline/
// inline_item_segment.cc:56-69 @ feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); like those, two of them are
// compared as one value.
type segmentData struct {
	script               language.Script
	renderOrientation    text.RenderOrientation
	fontFallbackPriority text.FontFallbackPriority
}

func newSegmentData(r text.RunSegmenterRange) segmentData {
	return segmentData{r.Script, r.RenderOrientation, r.FontFallbackPriority}
}

// toRunSegmenterRange is the characters from start to before end with d
// (InlineItem::CreateRunSegmenterRange, core/layout/inline/inline_item.h:257
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d segmentData) toRunSegmenterRange(start, end int) text.RunSegmenterRange {
	return text.RunSegmenterRange{
		Start: start, End: end,
		Script: d.script, RenderOrientation: d.renderOrientation, FontFallbackPriority: d.fontFallbackPriority,
	}
}

// inlineItemSegment is a run of InlineItemsData.TextContent of one
// segmentData. It starts where the one before it ends (InlineItemSegment,
// core/layout/inline/inline_item_segment.h:38 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type inlineItemSegment struct {
	endOffset int
	segmentData
}

// InlineItemSegments is where the script, the orientation or the choice of
// fonts change in a text, whatever the items are. Mirrors InlineItemSegments
// (core/layout/inline/inline_item_segment.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad; the lines below are of that SHA,
// and, where a second number follows, of
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Offsets are bytes.
type InlineItemSegments struct {
	segments []inlineItemSegment
	// itemsToSegments is the segment each item starts in.
	itemsToSegments []int
}

// Ranges returns the segments of the characters from start to before end,
// the first and the last cut to them. itemIndex is an item that start is in
// or after (:122, :131).
func (s *InlineItemSegments) Ranges(start, end, itemIndex int) []text.RunSegmenterRange {
	index := s.itemsToSegments[itemIndex]
	index += sort.Search(len(s.segments)-index, func(i int) bool { return s.segments[index+i].endOffset > start })
	var ranges []text.RunSegmenterRange
	for ; start < end; index++ {
		segment := s.segments[index]
		rangeEnd := min(end, segment.endOffset)
		ranges = append(ranges, segment.toRunSegmenterRange(start, rangeEnd))
		start = rangeEnd
	}
	return ranges
}

// ComputeSegments makes the segments those of segmenter, which has returned
// the first already (:153, :162).
func (s *InlineItemSegments) ComputeSegments(segmenter *text.RunSegmenter, first text.RunSegmenterRange) {
	s.segments = s.segments[:0]
	for r, ok := first, true; ok; r, ok = segmenter.Consume() {
		s.segments = append(s.segments, inlineItemSegment{r.End, newSegmentData(r)})
	}
}

// AppendMixedFontOrientation gives the characters of content from start to
// before end the orientation each has in mixed vertical text. segmentIndex is
// a segment at or before start; the result is that of the next call, for
// characters after these (:162, :171).
func (s *InlineItemSegments) AppendMixedFontOrientation(content string, start, end, segmentIndex int) int {
	for _, run := range text.OrientationRuns(content[start:end]) {
		segmentIndex = s.populateItemsFromFontOrientation(start+run.Start, start+run.End, run.Orientation, segmentIndex)
	}
	return segmentIndex
}

// populateItemsFromFontOrientation sets the orientation of the characters
// from start to before end, cutting the segments they start and end in
// (PopulateItemsFromFontOrientation, :182, :191).
func (s *InlineItemSegments) populateItemsFromFontOrientation(start, end int, orientation text.RenderOrientation, index int) int {
	for start >= s.segments[index].endOffset {
		index++
	}
	if start != s.offsetForSegment(index) {
		s.split(index, start)
		index++
	}
	for ; ; index++ {
		segment := &s.segments[index]
		segment.renderOrientation = orientation
		if end < segment.endOffset {
			s.split(index, end)
			return index + 1
		}
		if end == segment.endOffset {
			return index + 1
		}
	}
}

// offsetForSegment is where the segment at index starts (OffsetForSegment,
// :107).
func (s *InlineItemSegments) offsetForSegment(index int) int {
	if index == 0 {
		return 0
	}
	return s.segments[index-1].endOffset
}

// split cuts the segment at index in two at offset (Split, :216, :225).
func (s *InlineItemSegments) split(index, offset int) {
	s.segments = slices.Insert(s.segments, index+1, s.segments[index])
	s.segments[index].endOffset = offset
}

// withOffsets returns s for a text to which mapOffset maps the offsets
// (Clone and AdjustOffsets, :100 and :225, :100 and :234).
func (s *InlineItemSegments) withOffsets(mapOffset func(int) int) *InlineItemSegments {
	adjusted := &InlineItemSegments{segments: slices.Clone(s.segments), itemsToSegments: s.itemsToSegments}
	for i := range adjusted.segments {
		adjusted.segments[i].endOffset = mapOffset(adjusted.segments[i].endOffset)
	}
	return adjusted
}

// ComputeItemIndex finds the segment each item starts in, for Ranges (:231,
// :240).
func (s *InlineItemSegments) ComputeItemIndex(items []*InlineItem) {
	s.itemsToSegments = make([]int, len(items))
	segment := 0
	for i, item := range items {
		for segment < len(s.segments) && item.StartOffset >= s.segments[segment].endOffset {
			segment++
		}
		s.itemsToSegments[i] = segment
	}
}

// ShapeText shapes the characters from start to before end of shaper's text,
// each segment of them with its script, orientation and choice of fonts, into
// one result. itemIndex is as for Ranges (:246, :255).
func (s *InlineItemSegments) ShapeText(shaper *text.HarfBuzzShaper, font *text.Font, description text.FontDescription, direction geometry.Direction, start, end, itemIndex int) *text.ShapeResult {
	return shaper.ShapeSegments(font, description, direction, start, end, s.Ranges(start, end, itemIndex))
}
