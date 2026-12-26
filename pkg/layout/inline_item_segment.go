package layout

import (
	"louis14/pkg/text"

	"github.com/go-text/typesetting/language"
)

type segmentData struct {
	script               language.Script
	renderOrientation    text.RenderOrientation
	fontFallbackPriority text.FontFallbackPriority
}

type InlineItemSegments struct{}

func (s *InlineItemSegments) Ranges(start, end, itemIndex int) []text.RunSegmenterRange { return nil }

func (s *InlineItemSegments) ComputeSegments(segmenter *text.RunSegmenter, first text.RunSegmenterRange) {
}

func (s *InlineItemSegments) ComputeItemIndex(items []*InlineItem) {}

func (s *InlineItemSegments) AppendMixedFontOrientation(content string, start, end, segmentIndex int) int {
	return segmentIndex
}
