package text

import (
	"math"
	"slices"
	"sort"

	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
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

// ShapeResultSource is a ShapeResult or a ShapeResultView, for the functions
// that are templates of ShapeResultType in Blink.
type ShapeResultSource interface {
	StartIndex() int
	EndIndex() int
	Direction() geometry.Direction
	HasVerticalOffsets() bool
	PreviousSafeToBreakOffset(index int) int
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
	Result               ShapeResultSource // *ShapeResult or *ShapeResultView
	StartIndex, EndIndex int
}

// textRange limits start and end to the text of source, not to that of its
// parts, which may miss characters. A range outside of the text becomes an
// empty one; Blink's callers never give one.
func textRange(source ShapeResultSource, start, end int) (int, int) {
	start = max(start, source.StartIndex())
	return start, max(start, min(end, source.EndIndex()))
}

// NewShapeResultView returns the view of segments, which there must be one of
// at least, one after the other (ShapeResultView::Create,
// shape_result_view.cc:303, and InitData::Populate). The view starts at the
// first segment's offset and its characters are numbered on from there.
//
// Unlike here, Blink numbers those of a right-to-left view from the last
// segment to the first, since it adds the parts in visual order. Then the runs
// of CreateShapeResult are not in the order of their text, which those of a
// ShapeResult must be.
func NewShapeResultView(segments ...ShapeResultViewSegment) *ShapeResultView {
	first := segments[0]
	v := &ShapeResultView{direction: first.Result.Direction()}
	start, _ := textRange(first.Result, first.StartIndex, first.EndIndex)
	if v.isRTL() {
		v.startIndex = start
	} else {
		v.charIndexOffset = start
	}
	for _, segment := range segments {
		v.hasVerticalOffsets = v.hasVerticalOffsets || segment.Result.HasVerticalOffsets()
		v.populateRunInfoParts(segment)
	}
	if v.isRTL() {
		slices.Reverse(v.parts)
	}
	return v
}

// View returns the view of the whole result
// (ShapeResultView::Create(const ShapeResult*)).
func (r *ShapeResult) View() *ShapeResultView {
	return NewShapeResultView(ShapeResultViewSegment{r, 0, math.MaxInt})
}

// computeStartEnd returns the text of the part, and false if segment
// has nothing of it (ShapeResultView::RunInfoPart::ComputeStart and
// ComputeStartEnd, shape_result_view.h:220-253 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink also keeps start
// from being before the part's offset in its run, so that an unsigned
// difference does not wrap; ints need no such limit.
func (p *runInfoPart) computeStartEnd(segment ShapeResultViewSegment) (start, end int, ok bool) {
	start = p.startIndex + segment.Result.startIndexOffsetForRun()
	end = start + p.numCharacters
	return start, end, p.numCharacters > 0 && start < segment.EndIndex && segment.StartIndex < end
}

// populateRunInfoParts adds the text of segment and its parts, in logical
// order (ShapeResultView::PopulateRunInfoParts). Blink looks at every part of
// the result; here it is those of the segment, as a paragraph of many runs
// makes a view for each of its lines.
func (v *ShapeResultView) populateRunInfoParts(segment ShapeResultViewSegment) {
	start, end := textRange(segment.Result, segment.StartIndex, segment.EndIndex)
	indexDiff := v.startIndex + v.numCharacters - start
	v.numCharacters += end - start

	n := segment.Result.numParts()
	part := func(i int) runInfoPart {
		if v.isRTL() {
			i = n - 1 - i
		}
		return segment.Result.part(i)
	}
	first := sort.Search(n, func(i int) bool {
		p := part(i)
		_, partEnd, _ := p.computeStartEnd(segment)
		return segment.StartIndex < partEnd
	})
	for i := first; i < n; i++ {
		p := part(i)
		partStart, partEnd, ok := p.computeStartEnd(segment)
		if partStart >= segment.EndIndex {
			break
		}
		if !ok {
			continue
		}
		rangeStart := max(start, partStart)
		rangeEnd := min(end, partEnd)
		p.startIndex = rangeStart + indexDiff
		p.offset += rangeStart - partStart
		p.numCharacters = rangeEnd - rangeStart
		if rangeStart != partStart || rangeEnd != partEnd {
			from := p.run.StartIndex + p.offset
			p.glyphs = findGlyphDataRange(p.glyphs, p.run.RTL, from, from+p.numCharacters)
			p.width = sumAdvances(p.glyphs)
		}
		v.width += p.width
		v.parts = append(v.parts, p)
	}
}

func (v *ShapeResultView) isRTL() bool { return v.direction == geometry.DirectionRTL }

// StartIndex is the byte offset the view's text starts at.
func (v *ShapeResultView) StartIndex() int { return v.startIndex + v.charIndexOffset }

// EndIndex is the byte offset after the view's text.
func (v *ShapeResultView) EndIndex() int { return v.StartIndex() + v.numCharacters }

// NumCharacters is the length of the view's text in bytes.
func (v *ShapeResultView) NumCharacters() int { return v.numCharacters }

// Width is the sum of the advances of the view's glyphs.
func (v *ShapeResultView) Width() float64 { return v.width }

// SnappedWidth is the view's width as layout uses it
// (ShapeResultView::SnappedWidth, shape_result_view.h:124 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (v *ShapeResultView) SnappedWidth() layoutunit.LayoutUnit { return shapeWidthSnap(v.width) }

// Direction is the direction of the view's runs.
func (v *ShapeResultView) Direction() geometry.Direction { return v.direction }

// HasVerticalOffsets reports whether a glyph of the view may be drawn off the
// baseline.
func (v *ShapeResultView) HasVerticalOffsets() bool { return v.hasVerticalOffsets }

// NumGlyphs is the number of glyphs of the view (ShapeResultView::NumGlyphs).
func (v *ShapeResultView) NumGlyphs() (n int) {
	for i := range v.parts {
		n += len(v.parts[i].glyphs)
	}
	return n
}

// UsedFonts returns the paths of the fonts the view's text is set in, each
// once, from left to right (ShapeResultView::UsedFonts).
func (v *ShapeResultView) UsedFonts() []string {
	var used []string
	for i := range v.parts {
		used = appendUnique(used, v.parts[i].run.FontPath)
	}
	return used
}

// characterIndexOffset is added to the character index of the part's glyphs
// to give that of the view (ShapeResultView::
// CharacterIndexOffsetForGlyphData).
func (v *ShapeResultView) characterIndexOffset(p *runInfoPart) int {
	return p.startIndex + v.charIndexOffset - p.offset - p.run.StartIndex
}

// PreviousSafeToBreakOffset returns the last offset up to index where the
// text can be broken without shaping it again
// (ShapeResultView::PreviousSafeToBreakOffset).
func (v *ShapeResultView) PreviousSafeToBreakOffset(index int) int {
	for i := len(v.parts) - 1; i >= 0; i-- {
		p := &v.parts[i]
		start := p.startIndex + v.charIndexOffset
		end := start + p.numCharacters
		if index >= start {
			if index < end {
				diff := v.characterIndexOffset(p)
				if safe, ok := previousSafeToBreakOffset(p.glyphs, p.run.RTL, index-diff); ok {
					return safe + diff
				}
				return start
			}
			if index == end || !v.isRTL() {
				return end
			}
		} else if v.isRTL() {
			if i == len(v.parts)-1 {
				return p.startIndex
			}
			previous := &v.parts[i+1]
			return previous.startIndex + previous.numCharacters
		}
	}
	return v.StartIndex()
}

// CreateShapeResult returns a shape result of its own with the view's glyphs
// (ShapeResultView::CreateShapeResult).
func (v *ShapeResultView) CreateShapeResult() *ShapeResult {
	result := newShapeResult(v.StartIndex(), v.numCharacters, v.direction)
	result.hasVerticalOffsets = v.hasVerticalOffsets
	result.Width = v.width
	result.Runs = make([]ShapeResultRun, 0, len(v.parts))
	for i := range v.parts {
		p := &v.parts[i]
		if len(p.glyphs) == 0 {
			continue // as SubRange, which has no such run either
		}
		run := *p.run
		run.StartIndex = p.startIndex + v.charIndexOffset
		run.NumCharacters = p.numCharacters
		run.Width = p.width
		run.Glyphs = copyGlyphs(p.glyphs, v.characterIndexOffset(p))
		result.Runs = append(result.Runs, run)
	}
	if v.isRTL() {
		slices.Reverse(result.Runs)
	}
	return result
}

// GlyphCallback is called by ForEachGlyph for a glyph: the offset of its
// character in the view's text, the glyph and its own offset, the sum of
// the advances before it, whether its run is horizontal, and its run
// (GlyphCallback, shape_result.h:119-126). The run stands for the canvas
// rotation and the font data of Blink's callback.
type GlyphCallback func(characterIndex int, glyph uint32, offsetX, offsetY, totalAdvance float64, isHorizontal bool, run *ShapeResultRun)

// inlineLayoutUnitFromFloatRound rounds v to a 65536th, the unit of Blink's
// InlineLayoutUnit, a FixedPoint<16, int64_t> (FixedPoint::FromFloatRound,
// platform/geometry/layout_unit.h:146-148 and :475 @
// feb46ee808abee961e9321277b70b55697d3f8ad). louis14 keeps advances in
// float64 and has no such type.
func inlineLayoutUnitFromFloatRound(v float64) float64 {
	const fixedPointDenominator = 1 << 16
	return math.Round(v*fixedPointDenominator) / fixedPointDenominator
}

// isHorizontal is ShapeResultRun::IsHorizontal (shape_result_run.h:100-102):
// whether HarfBuzz shaped the run along a line, which it did unless the run
// is upright in vertical text (RangeContext::HarfBuzzDirection).
func (r *ShapeResultRun) isHorizontal() bool { return !r.canvasRotation.isUpright() }

// ForEachGlyph calls callback for every glyph of the view from left to
// right, and returns initialAdvance plus their advances
// (ShapeResultView::ForEachGlyph, shape_result_view.cc:456-470, and its
// ForEachGlyphImpl, :433-453, which is that of a range without the tests
// of the range).
func (v *ShapeResultView) ForEachGlyph(initialAdvance float64, callback GlyphCallback) float64 {
	return v.ForEachGlyphInRange(initialAdvance, math.MinInt, math.MaxInt, callback)
}

// ForEachGlyphInRange calls callback for the glyphs of the view whose
// characters are in [from, to), offsets of the view's text, each with the
// advances of the glyphs before it in the view, and returns initialAdvance
// plus the advances of the glyphs it passed: in each part it stops at the
// first glyph after the range in the run's reading order
// (ShapeResultView::ForEachGlyph with a range, shape_result_view.cc:521-536,
// and its ForEachGlyphImpl, :473-519). Blink's index_offset is left out:
// neither function there reads it.
func (v *ShapeResultView) ForEachGlyphInRange(initialAdvance float64, from, to int, callback GlyphCallback) float64 {
	totalAdvance := initialAdvance
	for i := range v.parts {
		p := &v.parts[i]
		totalAdvance = inlineLayoutUnitFromFloatRound(totalAdvance)
		isHorizontal := p.run.isHorizontal()
		characterIndexOffset := v.characterIndexOffset(p)
		for j := range p.glyphs {
			g := &p.glyphs[j]
			characterIndex := g.CharacterIndex + characterIndexOffset
			// The glyphs of a right-to-left run are from its last character
			// to its first.
			if p.run.RTL {
				if characterIndex < from {
					break
				}
			} else if characterIndex >= to {
				break
			}
			if characterIndex >= from && characterIndex < to {
				callback(characterIndex, g.Glyph, g.OffsetX, g.OffsetY, totalAdvance, isHorizontal, p.run)
			}
			totalAdvance += g.Advance
		}
	}
	return totalAdvance
}

// ExpandRangeToIncludePartialGlyphs returns the characters from to to,
// offsets of the view's text, grown to the whole of every glyph sequence they
// cut (ShapeResultView::ExpandRangeToIncludePartialGlyphs,
// shape_result_view.cc:799-807 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (v *ShapeResultView) ExpandRangeToIncludePartialGlyphs(from, to int) (int, int) {
	for i := range v.parts {
		p := &v.parts[i]
		from, to = p.run.expandRangeToIncludePartialGlyphs(v.characterIndexOffset(p), from, to)
	}
	return from, to
}

// expandRangeToIncludePartialGlyphs is ExpandRangeToIncludePartialGlyphs for
// one run, to whose character indexes offset is added to give those of the
// range (ShapeResultRun::ExpandRangeToIncludePartialGlyphs,
// shaping/shape_result_run.h:209-248 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *ShapeResultRun) expandRangeToIncludePartialGlyphs(offset, from, to int) (int, int) {
	for _, c := range r.appendClusters(nil) {
		if start, end := c.Start+offset, c.End+offset; end > from && start < to {
			from, to = min(from, start), max(to, end)
		}
	}
	return from, to
}
