package text

import (
	"louis14/pkg/geometry/layoutunit"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/shaping/ @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159) unless another commit
// is named.

// ShapeOptions is what a ShapingLineBreaker tells its shape function about the
// range (ShapeOptions, shape_options.h:15-19 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ShapeOptions struct {
	IsLineStart     bool
	HanKerningStart bool
	HanKerningEnd   bool
}

// ShapingLineBreakerResult is the details of the result of ShapeLine
// (ShapingLineBreaker::Result, shaping_line_breaker.h:47-67).
type ShapingLineBreakerResult struct {
	BreakOffset       int
	HasTrailingSpaces bool
	IsOverflow        bool
	IsHyphenated      bool
}

// ShapingLineBreaker is ShapingLineBreaker (shaping_line_breaker.h:36-170).
type ShapingLineBreaker struct{}

// breakOpportunity is ShapingLineBreaker::BreakOpportunity
// (shaping_line_breaker.h:111-126).
type breakOpportunity struct {
	offset               int
	nonHangableRunEnd    int
	hasNonHangableRunEnd bool
	isHyphenated         bool
}

func NewShapingLineBreaker(result *ShapeResult, breakIterator *LazyLineBreakIterator, hyphenation *Hyphenation, shape func(start, end int, options ShapeOptions) *ShapeResult) *ShapingLineBreaker {
	return &ShapingLineBreaker{}
}

func (b *ShapingLineBreaker) SetLineStart(offset int) {}

func (b *ShapingLineBreaker) SetDontReshapeEndIfAtSpace() {}

func (b *ShapingLineBreaker) NoResultIfOverflow() bool { return false }

func (b *ShapingLineBreaker) SetNoResultIfOverflow() {}

func (b *ShapingLineBreaker) SetIsAfterForcedBreak(value bool) {}

func (b *ShapingLineBreaker) ShapeLine(start int, availableSpace layoutunit.LayoutUnit, resultOut *ShapingLineBreakerResult) *ShapeResultView {
	return nil
}

func (b *ShapingLineBreaker) ShapeLineAt(start, end int) *ShapeResultView {
	return nil
}

func (b *ShapingLineBreaker) previousBreakOpportunity(offset, start int) breakOpportunity {
	return breakOpportunity{}
}

func (b *ShapingLineBreaker) nextBreakOpportunity(offset, start, length int) breakOpportunity {
	return breakOpportunity{}
}
