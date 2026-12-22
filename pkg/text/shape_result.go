package text

import (
	"slices"
	"sort"
	"sync"

	"louis14/pkg/geometry/layoutunit"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// ShapeResultGlyph is one glyph of a ShapeResultRun: Blink's
// HarfBuzzRunGlyphData with its glyph id (shaping/shape_result_run.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ShapeResultGlyph struct {
	// Glyph is the glyph id in the run's font, 0 for .notdef.
	Glyph uint32
	// CharacterIndex is the byte offset, in the shaped text, of the
	// cluster the glyph belongs to.
	CharacterIndex int
	// Advance is the glyph's advance along the line in unsnapped pixels.
	Advance float64
	// OffsetY is, for a glyph of an upright vertical shape, the distance
	// down the line from the top of the glyph's cell to its baseline: the
	// y of HarfBuzzRunGlyphData's offset, which is minus the glyph's
	// vertical origin (HarfBuzzGetGlyphVerticalOrigin, shaping/
	// harfbuzz_face.cc:271-291 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// 0 in a horizontal shape: louis14 keeps no
	// GPOS offsets, mazarin applies them when it draws the text.
	OffsetY float64
}

// ShapeResultRun is a stretch of text shaped with one font: Blink's
// ShapeResultRun (shaping/shape_result_run.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Offsets are byte offsets of
// the shaped text, where Blink counts UTF-16 code units.
type ShapeResultRun struct {
	// FontPath is the font the run's glyphs belong to (font_data_).
	FontPath string
	// StartIndex and NumCharacters are the run's text (start_index_,
	// num_characters_).
	StartIndex, NumCharacters int
	// RTL is the run's direction (direction_): its glyphs are in
	// descending cluster order.
	RTL bool
	// Glyphs are in visual order, as HarfBuzz returned them.
	Glyphs []ShapeResultGlyph
	// Width is the sum of the glyph advances (width_).
	Width float64
}

// EndIndex is the byte offset after the run's text.
func (r *ShapeResultRun) EndIndex() int { return r.StartIndex + r.NumCharacters }

// ShapeResult is the result of shaping a text with a Font: runs, each in
// the font that had glyphs for its characters. Blink's ShapeResult
// (shaping/shape_result.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ShapeResult struct {
	// Runs are sorted by StartIndex. Blink keeps the runs of a
	// right-to-left result in visual order (ShapeResult::InsertRun,
	// shape_result.cc:1582); louis14 reads results by text offset only.
	Runs []ShapeResultRun
	// Width is the sum of the runs' widths (shape_result.h:482-485).
	Width float64
}

// insertRun adds run, keeping the runs sorted by their start
// (ShapeResult::InsertRun, shape_result.cc:1582).
func (r *ShapeResult) insertRun(run ShapeResultRun) {
	for _, g := range run.Glyphs {
		run.Width += g.Advance
	}
	i := sort.Search(len(r.Runs), func(i int) bool { return r.Runs[i].StartIndex > run.StartIndex })
	r.Runs = append(r.Runs, ShapeResultRun{})
	copy(r.Runs[i+1:], r.Runs[i:])
	r.Runs[i] = run
	r.Width += run.Width
}

// SnappedWidth is the result's width as layout uses it
// (ShapeResult::SnappedWidth, shape_result.h:170).
func (r *ShapeResult) SnappedWidth() layoutunit.LayoutUnit { return shapeWidthSnap(r.Width) }

// UsedFonts returns the paths of the fonts the result's runs are set in,
// each once, in the order of their first run. Mirrors
// ShapeResultView::UsedFonts (shaping/shape_result_view.cc:383-391).
func (r *ShapeResult) UsedFonts() []string {
	var used []string
	for i := range r.Runs {
		if path := r.Runs[i].FontPath; !slices.Contains(used, path) {
			used = append(used, path)
		}
	}
	return used
}

// EmphasisMarkFontPath returns the path of the font a text-emphasis mark
// with this shape result is drawn in: that of the first run that has a
// glyph, "" without one (ShapeResult::EmphasisMarkGlyphData,
// shaping/shape_result.cc:957-969 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, whose GlyphData then has no
// font data).
func (r *ShapeResult) EmphasisMarkFontPath() string {
	for i := range r.Runs {
		if len(r.Runs[i].Glyphs) > 0 {
			return r.Runs[i].FontPath
		}
	}
	return ""
}

// EmphasisMarkFontPath returns the path of the font f draws the
// text-emphasis mark of text of fontSize in: mark is shaped with f, left to
// right, so it is the first of f's fonts that has its glyph
// (Font::GetEmphasisMarkGlyphData, platform/fonts/font.cc:251-257;
// FontFallbackList::GetOrCreateEmphasisMarkShape,
// platform/fonts/font_fallback_list.cc:288-302; both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). No mark has no font.
//
// The answer is kept by what shapes the mark, where Blink keeps the last
// mark's shape result on the FontFallbackList (emphasis_mark_shape_),
// which louis14 makes anew for each Font.
func (f *Font) EmphasisMarkFontPath(mark string, fontSize float64) string {
	if mark == "" {
		return ""
	}
	key := emphasisMarkFontKey{f.cacheKeyID(), mark, fontSize}
	if path, ok := emphasisMarkFontPaths.Load(key); ok {
		return path.(string)
	}
	path := f.Shape(mark, nil, fontSize, nil).EmphasisMarkFontPath()
	emphasisMarkFontPaths.Store(key, path)
	return path
}

// emphasisMarkFontKey is what the font of a mark depends on: the Font's
// fonts, the mark and the size it is shaped at.
type emphasisMarkFontKey struct {
	fontKeyID uint32
	mark      string
	fontSize  float64
}

// emphasisMarkFontPaths holds Font.EmphasisMarkFontPath's answers.
var emphasisMarkFontPaths sync.Map

// ShapeResultCluster is a cluster of a shape result: the smallest group of
// characters and glyphs that shaping does not break down further. Start and
// End are byte offsets of the shaped text, Advance the sum of the glyphs'
// advances, OffsetY the first glyph's (ShapeResultGlyph.OffsetY).
type ShapeResultCluster struct {
	Start, End int
	Advance    float64
	OffsetY    float64
}

// Clusters returns the result's clusters in the text's order, whatever the
// runs' directions: the glyphs of one character index are a cluster, which
// ends where the run's next cluster starts, or the run. These are the
// clusters ShapeResult::ForEachGraphemeClusters hands its callback
// (shape_result.cc:872-955), which walks a right-to-left run in visual
// order and leaves out the clusters that do not advance.
func (r *ShapeResult) Clusters() []ShapeResultCluster {
	var clusters []ShapeResultCluster
	for i := range r.Runs {
		run := &r.Runs[i]
		first := len(clusters)
		for j := range run.Glyphs {
			// A right-to-left run's glyphs are in descending cluster order.
			g := run.Glyphs[j]
			if run.RTL {
				g = run.Glyphs[len(run.Glyphs)-1-j]
			}
			if n := len(clusters); n > first {
				if clusters[n-1].Start == g.CharacterIndex {
					clusters[n-1].Advance += g.Advance
					continue
				}
				clusters[n-1].End = g.CharacterIndex
			}
			clusters = append(clusters, ShapeResultCluster{Start: g.CharacterIndex, End: run.EndIndex(), Advance: g.Advance, OffsetY: g.OffsetY})
		}
	}
	return clusters
}

// positionsForOffsets returns, for each byte offset of a text of textLen
// bytes, the distance from the start of the text to the cluster the offset
// is in, in logical order: the advances before it by text offset, whatever
// the runs' directions. The last entry is the result's width. An offset
// inside a cluster has the cluster's position.
// (ShapeResult::PositionForOffset reads the same from its
// CharacterPositionData, shape_result.cc:1715-1764.)
func (r *ShapeResult) positionsForOffsets(textLen int) []float64 {
	cum := make([]float64, textLen+1)
	for i := range cum {
		cum[i] = -1
	}
	cum[0] = 0
	base := 0.0
	for i := range r.Runs {
		run := &r.Runs[i]
		// A right-to-left run's glyphs are in descending cluster order;
		// the stable sort restores logical order.
		glyphs := run.Glyphs
		if run.RTL {
			glyphs = append([]ShapeResultGlyph(nil), glyphs...)
			sort.SliceStable(glyphs, func(a, b int) bool { return glyphs[a].CharacterIndex < glyphs[b].CharacterIndex })
		}
		x := base
		for _, g := range glyphs {
			if c := g.CharacterIndex; c >= 0 && c <= textLen && cum[c] < 0 {
				cum[c] = x
			}
			x += g.Advance
		}
		base += run.Width
		if end := run.EndIndex(); end <= textLen {
			cum[end] = base
		}
	}
	cum[textLen] = base
	last := 0.0
	for i, v := range cum {
		if v < 0 {
			cum[i] = last
		} else {
			last = v
		}
	}
	return cum
}
