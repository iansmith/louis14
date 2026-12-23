package text

import (
	"louis14/pkg/geometry"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/shaping/ @
// feb46ee808abee961e9321277b70b55697d3f8ad unless another commit is named.

// ShapeResultView is a part of one or more shape results that is used as if
// it was one: it refers to their glyphs and copies none. Mirrors
// ShapeResultView (shape_result_view.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ShapeResultView struct {
	parts              []runInfoPart // in visual order
	startIndex         int
	numCharacters      int
	width              float64
	direction          geometry.Direction
	hasVerticalOffsets bool
	// charIndexOffset is added to the parts' start indexes to give those of
	// the text (char_index_offset_).
	charIndexOffset int
}

// runInfoPart is a range of the glyphs of a run: ShapeResultView::RunInfoPart
// (shape_result_view.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type runInfoPart struct {
	run    *ShapeResultRun
	glyphs []ShapeResultGlyph // range_
	// startIndex is where the part starts in the view.
	startIndex int
	// offset is where the part starts in the run.
	offset        int
	numCharacters int
	width         float64
}

// shapeResultSource is a ShapeResult or a ShapeResultView, for the functions
// that are templates of ShapeResultType in Blink.
type shapeResultSource interface {
	StartIndex() int
	EndIndex() int
	Direction() geometry.Direction
	HasVerticalOffsets() bool
	// numParts and part give the runs or parts in visual order
	// (RunsOrParts); numParts is 0 without any.
	numParts() int
	part(i int) runInfoPart
	// startIndexOffsetForRun is added to a part's start index to give that
	// of the text (StartIndexOffsetForRun).
	startIndexOffsetForRun() int
}

func (r *ShapeResult) numParts() int               { return len(r.Runs) }
func (r *ShapeResult) startIndexOffsetForRun() int { return 0 }
func (r *ShapeResult) part(i int) runInfoPart {
	run := r.visualRun(i)
	return runInfoPart{run: run, glyphs: run.Glyphs, startIndex: run.StartIndex, numCharacters: run.NumCharacters, width: run.Width}
}

func (v *ShapeResultView) numParts() int               { return len(v.parts) }
func (v *ShapeResultView) startIndexOffsetForRun() int { return v.charIndexOffset }
func (v *ShapeResultView) part(i int) runInfoPart      { return v.parts[i] }

// ShapeResultViewSegment is the text from StartIndex to before EndIndex of a
// result or a view: ShapeResultView::Segment.
type ShapeResultViewSegment struct {
	Result               shapeResultSource // *ShapeResult or *ShapeResultView
	StartIndex, EndIndex int
}

// NewShapeResultView returns the view of segments, which there must be one of
// at least, one after the other (ShapeResultView::Create,
// shape_result_view.cc:303, and InitData::Populate). The view starts at the
// first segment's offset and its characters are numbered on from there; in a
// right-to-left view of several segments that numbering goes, as Blink's,
// from the last segment to the first.
func NewShapeResultView(segments ...ShapeResultViewSegment) *ShapeResultView {
	// LOU-1303: not implemented yet.
	return &ShapeResultView{}
}

// View returns the view of the whole result
// (ShapeResultView::Create(const ShapeResult*)).
func (r *ShapeResult) View() *ShapeResultView {
	// LOU-1303: not implemented yet.
	return &ShapeResultView{}
}

// computeStartEnd returns the text of the part, and false if segment
// has nothing of it (ShapeResultView::RunInfoPart::ComputeStart and
// ComputeStartEnd, shape_result_view.h:220-253 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *runInfoPart) computeStartEnd(segment ShapeResultViewSegment) (start, end int, ok bool) {
	// LOU-1303: not implemented yet.
	return
}

// populateRunInfoParts adds the parts of segment
// (ShapeResultView::PopulateRunInfoParts).
func (v *ShapeResultView) populateRunInfoParts(segment ShapeResultViewSegment) {
	// LOU-1303: not implemented yet.
}

func (v *ShapeResultView) isRTL() bool {
	// LOU-1303: not implemented yet.
	return false
}

// StartIndex is the byte offset the view's text starts at.
func (v *ShapeResultView) StartIndex() int {
	// LOU-1303: not implemented yet.
	return 0
}

// EndIndex is the byte offset after the view's text.
func (v *ShapeResultView) EndIndex() int {
	// LOU-1303: not implemented yet.
	return 0
}

// NumCharacters is the length of the view's text in bytes.
func (v *ShapeResultView) NumCharacters() int {
	// LOU-1303: not implemented yet.
	return 0
}

// Width is the sum of the advances of the view's glyphs.
func (v *ShapeResultView) Width() float64 {
	// LOU-1303: not implemented yet.
	return 0
}

// Direction is the direction of the view's runs.
func (v *ShapeResultView) Direction() geometry.Direction {
	// LOU-1303: not implemented yet.
	return 0
}

// HasVerticalOffsets reports whether a glyph of the view may be drawn off the
// baseline.
func (v *ShapeResultView) HasVerticalOffsets() bool {
	// LOU-1303: not implemented yet.
	return false
}

// NumGlyphs is the number of glyphs of the view (ShapeResultView::NumGlyphs).
func (v *ShapeResultView) NumGlyphs() (n int) {
	// LOU-1303: not implemented yet.
	return
}

// UsedFonts returns the paths of the fonts the view's text is set in, each
// once, from left to right (ShapeResultView::UsedFonts).
func (v *ShapeResultView) UsedFonts() []string {
	// LOU-1303: not implemented yet.
	return nil
}

// characterIndexOffset is added to the character index of the part's glyphs
// to give that of the view (ShapeResultView::
// CharacterIndexOffsetForGlyphData).
func (v *ShapeResultView) characterIndexOffset(p *runInfoPart) int {
	// LOU-1303: not implemented yet.
	return 0
}

// PreviousSafeToBreakOffset returns the last offset up to index where the
// text can be broken without shaping it again
// (ShapeResultView::PreviousSafeToBreakOffset).
func (v *ShapeResultView) PreviousSafeToBreakOffset(index int) int {
	// LOU-1303: not implemented yet.
	return 0
}

// CreateShapeResult returns a shape result of its own with the view's glyphs
// (ShapeResultView::CreateShapeResult).
func (v *ShapeResultView) CreateShapeResult() *ShapeResult {
	// LOU-1303: not implemented yet.
	return &ShapeResult{}
}
