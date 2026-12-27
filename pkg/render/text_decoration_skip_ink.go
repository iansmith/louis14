package render

import (
	"sort"
	"unicode"

	"louis14/pkg/css"
)

// glyphExtent describes one glyph's inline extent in the same frame as the
// decoration line — for horizontal text it is the glyph's [x, x+width]
// projection on the X axis; for vertical text it is the glyph's [y, y+height]
// projection on the Y axis. The skip-ink helper is axis-agnostic; the caller
// builds the extents from whichever axis the decoration line lives on.
type glyphExtent struct {
	Start float64 // inline-axis coord of the glyph's leading edge
	End   float64 // inline-axis coord of the glyph's trailing edge
}

// inkSegment is one painted sub-segment of the decoration line after
// skip-ink culling. Returned segments are disjoint and sorted by Start.
type inkSegment struct {
	Start float64
	End   float64
}

// decorationBandCrossesGlyphs reports whether a decoration line whose
// bounds run from boundsTop to boundsBottom across the line crosses glyph
// ink running from glyphTop to glyphBottom there, so skip-ink applies.
// TextPainter::ClipDecorationLine looks for intercepts in the bounds inset
// decorationClipInset across the line, ignoring intersections thinner than
// that.
func decorationBandCrossesGlyphs(boundsTop, boundsBottom, glyphTop, glyphBottom float64) bool {
	return boundsBottom-decorationClipInset > glyphTop && boundsTop+decorationClipInset < glyphBottom
}

// decorationClipInset is how far ClipDecorationLine insets a decoration
// line's bounds across the line before finding intercepts
// (core/paint/text_painter.cc:589-590 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const decorationClipInset = 0.5

// decorationClipMaxDilation is kDecorationClipMaxDilation, the cap on
// skip-ink's dilation of a glyph intercept (core/paint/text_painter.cc:46 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const decorationClipMaxDilation = 13

// skipInkSegments returns the sub-segments of the decoration line that
// REMAIN after skip-ink removes the glyph extents.
//
// Inputs:
//   - start, end:  the decoration line's inline-axis range (start < end).
//   - thickness:   the decoration line's stroke thickness; each glyph extent
//     is dilated by it, at most decorationClipMaxDilation, on
//     both sides. Pass 0 for no dilation.
//   - glyphs:      glyph extents on the same inline axis. May be empty or
//     in any order.
//
// Returns the list of [start, end) sub-segments in increasing order.
//
// Mirrors TextPainter::ClipDecorationLine (core/paint/text_painter.cc:
// 574-622 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): each glyph intercept
// is dilated by min(thickness, decorationClipMaxDilation) on both sides
// and clipped out, so the line keeps the complement of the merged
// intervals.
func skipInkSegments(start, end, thickness float64, glyphs []glyphExtent) []inkSegment {
	if end <= start {
		return nil
	}
	if len(glyphs) == 0 {
		return []inkSegment{{Start: start, End: end}}
	}

	// Dilate each glyph extent on both sides, clamp to the decoration
	// line's range, drop empty or out-of-range intervals.
	inflate := min(thickness, decorationClipMaxDilation)
	intervals := make([]inkSegment, 0, len(glyphs))
	for _, g := range glyphs {
		s := g.Start - inflate
		e := g.End + inflate
		if e <= start || s >= end {
			continue
		}
		if s < start {
			s = start
		}
		if e > end {
			e = end
		}
		if e <= s {
			continue
		}
		intervals = append(intervals, inkSegment{Start: s, End: e})
	}
	if len(intervals) == 0 {
		return []inkSegment{{Start: start, End: end}}
	}

	// Sort and merge overlapping / touching intervals so the complement
	// is straightforward.
	sort.Slice(intervals, func(i, j int) bool { return intervals[i].Start < intervals[j].Start })
	merged := intervals[:0]
	cur := intervals[0]
	for _, iv := range intervals[1:] {
		if iv.Start <= cur.End {
			if iv.End > cur.End {
				cur.End = iv.End
			}
			continue
		}
		merged = append(merged, cur)
		cur = iv
	}
	merged = append(merged, cur)

	// Compute the complement on [start, end).
	out := make([]inkSegment, 0, len(merged)+1)
	cursor := start
	for _, iv := range merged {
		if iv.Start > cursor {
			out = append(out, inkSegment{Start: cursor, End: iv.Start})
		}
		if iv.End > cursor {
			cursor = iv.End
		}
	}
	if cursor < end {
		out = append(out, inkSegment{Start: cursor, End: end})
	}
	return out
}

// skipInkGlyphs returns the extents along the inline axis of each non-space
// glyph of str, layer's text, which starts at inlineStart, without the space at
// its sides, or nil when the text skips no ink. A decoration skips glyphs only:
// the spaces between words are text-decoration-skip-spaces' (CSS Text Decor 4
// §1.1.5).
//
// They stand in for the ink bounds Blink asks its glyphs for, which louis14 has
// none of yet: a cluster's ink is taken to fill its advance. That is so of
// Ahem alone, and on other fonts it skips too much (see drawTextDecoration), so
// text in those skips nothing.
func (r *Renderer) skipInkGlyphs(layer *PaintLayer, str string, fontID int32, inlineStart float64) []glyphExtent {
	if layer.TextDecorationSkipInk != css.TextDecorationSkipInkAuto || !layer.FontAhem {
		return nil
	}
	inlineStart += layer.segmentTextOffset
	var out []glyphExtent
	x := inlineStart
	for _, c := range layer.spacedClusters(str) {
		x += c.before
		cw := r.measureTextStr(c.text, fontID, c.inputs)
		if !unicode.IsSpace(c.first) {
			out = append(out, glyphExtent{Start: x, End: x + cw})
		}
		x += cw + c.spacing
	}
	if fit := layer.Box.TextFitScale; fit != nil {
		// The intercepts are of the text before it is scaled about its origin
		// (TextPainter::ClipDecorationLine, core/paint/text_painter.cc:574-622
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		factor := fit.Factor()
		for i := range out {
			out[i].Start = inlineStart + (out[i].Start-inlineStart)*factor
			out[i].End = inlineStart + (out[i].End-inlineStart)*factor
		}
	}
	return out
}
