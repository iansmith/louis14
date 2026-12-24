package text

import (
	"louis14/pkg/css"

	"github.com/go-text/typesetting/language"
)

// RunSegmenterRange is a run of text of one script, orientation and
// FontFallbackPriority, a byte range. Mirrors RunSegmenter::RunSegmenterRange
// (platform/fonts/shaping/run_segmenter.h:32 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type RunSegmenterRange struct {
	Start, End           int
	Script               language.Script
	RenderOrientation    RenderOrientation
	FontFallbackPriority FontFallbackPriority
}

// RunSegmenter cuts text into the runs that can be shaped with one script,
// orientation and choice of fonts: it ends a run where a ScriptRunIterator, a
// SymbolsIterator or, in mixed vertical text, an OrientationIterator does.
// Mirrors RunSegmenter (platform/fonts/shaping/run_segmenter.h:27 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type RunSegmenter struct {
	size        int
	candidate   RunSegmenterRange
	script      ScriptRunIterator
	symbols     SymbolsIterator
	orientation *OrientationIterator // nil unless the text is mixed vertical

	// The ends of the runs the iterators are in, and that of the last range.
	scriptPosition      int
	symbolsPosition     int
	orientationPosition int
	lastSplit           int
}

// NewRunSegmenter returns a segmenter of text. Mirrors
// RunSegmenter::RunSegmenter (platform/fonts/shaping/run_segmenter.cc:17-26 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func NewRunSegmenter(text string, orientation css.FontOrientation) *RunSegmenter {
	s := &RunSegmenter{
		size:      len(text),
		candidate: RunSegmenterRange{RenderOrientation: OrientationKeep},
		symbols:   *NewSymbolsIterator(text),
	}
	s.script.init(text, &icuScriptDataInstance)
	if orientation == css.FontOrientationVerticalMixed {
		s.orientation = NewOrientationIterator(text)
	}
	return s
}

// Consume returns the next range; ok is false at the end of the text. Mirrors
// RunSegmenter::Consume (platform/fonts/shaping/run_segmenter.cc:43-72 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *RunSegmenter) Consume() (r RunSegmenterRange, ok bool) {
	if s.lastSplit == s.size {
		return RunSegmenterRange{}, false
	}

	consumeIteratorPastLastSplit(s, &s.script, &s.scriptPosition, &s.candidate.Script)
	consumeIteratorPastLastSplit(s, &s.symbols, &s.symbolsPosition, &s.candidate.FontFallbackPriority)
	split := min(s.scriptPosition, s.symbolsPosition)
	if s.orientation != nil {
		consumeIteratorPastLastSplit(s, s.orientation, &s.orientationPosition, &s.candidate.RenderOrientation)
		split = min(split, s.orientationPosition)
	}
	s.lastSplit = split

	s.candidate.Start, s.candidate.End = s.candidate.End, split
	return s.candidate, true
}

// consumeIteratorPastLastSplit moves it to its next run if the last range
// ended where its current run does. Mirrors
// RunSegmenter::ConsumeIteratorPastLastSplit
// (platform/fonts/shaping/run_segmenter.cc:29-39 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func consumeIteratorPastLastSplit[P any](s *RunSegmenter, it interface{ Consume() (int, P, bool) }, position *int, property *P) {
	for *position <= s.lastSplit && *position < s.size {
		limit, next, ok := it.Consume()
		if !ok {
			return
		}
		*position, *property = limit, next
	}
}
