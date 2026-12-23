package text

import (
	"slices"
	"sort"
	"sync"

	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"

	"github.com/go-text/typesetting/language"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b unless another commit is named.

// ShapeResultGlyph is one glyph of a ShapeResultRun: Blink's
// HarfBuzzRunGlyphData with its glyph id (shaping/shape_result_run.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ShapeResultGlyph struct {
	// Glyph is the glyph id in the run's font, 0 for .notdef.
	Glyph uint32
	// unsafeToBreakBefore is set when text broken before the glyph has to be
	// shaped again (HarfBuzzRunGlyphData::unsafe_to_break_before). Shaping
	// sets it to HarfBuzz's flag, computeGlyphPositions to the final value.
	unsafeToBreakBefore bool
	// CharacterIndex is the byte offset, in the shaped text, of the
	// cluster the glyph belongs to.
	CharacterIndex int
	// Advance is the glyph's advance along the line in unsnapped pixels.
	Advance float64
	// OffsetX and OffsetY are where the glyph is drawn from its origin, the
	// sum of the advances before it: HarfBuzzRunGlyphData's offset, with y
	// down. In a horizontal shape they are the font's GPOS offsets, which
	// mazarin applies itself when it draws the text. In an upright vertical
	// shape they are minus the glyph's vertical origin
	// (HarfBuzzGetGlyphVerticalOrigin, shaping/harfbuzz_face.cc:271-291), so
	// OffsetY is the distance down the line from the top of the glyph's cell
	// to its baseline.
	OffsetX, OffsetY float64
}

// ShapeResultRun is a stretch of text shaped with one font: Blink's
// ShapeResultRun (shaping/shape_result_run.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Offsets are byte offsets of
// the shaped text, where Blink counts UTF-16 code units, and a glyph's
// CharacterIndex is one of the text, where Blink's is one of the run.
type ShapeResultRun struct {
	// FontPath is the font the run's glyphs belong to (font_data_).
	FontPath string
	// StartIndex and NumCharacters are the run's text (start_index_,
	// num_characters_).
	StartIndex, NumCharacters int
	// RTL is the run's direction (hb_direction_): its glyphs are in
	// descending cluster order.
	RTL bool
	// Glyphs are in visual order, as HarfBuzz returned them.
	Glyphs []ShapeResultGlyph
	// Width is the sum of the glyph advances (width_).
	Width float64

	script         language.Script          // script_
	canvasRotation canvasRotationInVertical // canvas_rotation_
}

// EndIndex is the byte offset after the run's text.
func (r *ShapeResultRun) EndIndex() int { return r.StartIndex + r.NumCharacters }

// ShapeResult is the result of shaping a text with a Font: runs, each in
// the font that had glyphs for its characters. Blink's ShapeResult
// (shaping/shape_result.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// The result of Font.Shape may hold runs of both directions, one for each
// DirectionRun; Blink's never does. The functions that take a position or
// look for a place to break are for a result of one direction, that of
// HarfBuzzShaper.Shape.
type ShapeResult struct {
	// Runs are sorted by StartIndex. Blink keeps the runs of a
	// right-to-left result in visual order (ShapeResult::InsertRun,
	// shape_result.cc:1582), which is this order backwards (visualRun).
	Runs []ShapeResultRun
	// Width is the sum of the runs' widths (shape_result.h:482-485).
	Width float64

	startIndex         int                // start_index_
	numCharacters      int                // num_characters_
	direction          geometry.Direction // direction_
	hasVerticalOffsets bool               // has_vertical_offsets_
	// characterPosition is what EnsurePositionData computed, an entry for
	// each character in visual order (character_position_).
	characterPosition []shapeResultCharacterData
}

// newShapeResult returns a result without runs for numCharacters bytes of
// text from startIndex.
func newShapeResult(startIndex, numCharacters int, direction geometry.Direction) *ShapeResult {
	return &ShapeResult{startIndex: startIndex, numCharacters: numCharacters, direction: direction}
}

// computeGlyphPositions sets the run's width and whether each of its glyphs
// is safe to break before, and returns whether a glyph has a vertical offset
// (ShapeResult::ComputeGlyphPositions and SafeToBreakBefore, shaping/
// shape_result.cc:1704 and :1502 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the first glyph of the run in
// reading order is, a glyph of the same cluster as the one before it is not,
// and any other is if HarfBuzz says so.
func (r *ShapeResultRun) computeGlyphPositions() (hasVerticalOffsets bool) {
	// LOU-1303: not implemented yet.
	return
}

// insertRun adds run, whose glyphs are as the shaper returned them, keeping
// the runs sorted by their start (ShapeResult::InsertRun, shaping/
// shape_result.cc:1770 and :1801 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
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

func appendUnique(paths []string, path string) []string {
	// LOU-1303: not implemented yet.
	return nil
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

// Below, shape_result.cc is that of feb46ee808abee961e9321277b70b55697d3f8ad.
//
// Not ported, because louis14 has no use for them yet: the compact forms of
// glyphs and positions, the functions that compute a position without the
// position data, and ink bounds.

// shapeResultCharacterData is what is known of a character at a visual
// offset: ShapeResultCharacterData (shaping/shape_result.h:62-86 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type shapeResultCharacterData struct {
	xPosition layoutunit.LayoutUnit
	// isClusterBase is set for the first character of a cluster.
	isClusterBase bool
	// safeToBreakBefore is set for a character before which the text can be
	// broken without shaping it again.
	safeToBreakBefore bool
}

// StartIndex is the byte offset the result's text starts at.
func (r *ShapeResult) StartIndex() int { return r.startIndex }

// EndIndex is the byte offset after the result's text.
func (r *ShapeResult) EndIndex() int { return r.startIndex + r.numCharacters }

// NumCharacters is the length of the result's text in bytes.
func (r *ShapeResult) NumCharacters() int { return r.numCharacters }

// Direction is the direction of the result's runs.
func (r *ShapeResult) Direction() geometry.Direction { return r.direction }

// HasVerticalOffsets reports whether a glyph of the result may be drawn off
// the baseline.
func (r *ShapeResult) HasVerticalOffsets() bool {
	// LOU-1303: not implemented yet.
	return false
}

// NumGlyphs is the number of glyphs in the result (ShapeResult::NumGlyphs).
func (r *ShapeResult) NumGlyphs() (n int) {
	// LOU-1303: not implemented yet.
	return
}

func (r *ShapeResult) isRTL() bool { return r.direction == geometry.DirectionRTL }

// visualRun returns the i-th run from the left: runs_[i] in Blink.
func (r *ShapeResult) visualRun(i int) *ShapeResultRun {
	// LOU-1303: not implemented yet.
	return &ShapeResultRun{}
}

// findGlyphDataRange returns the glyphs, in visual order, of the characters
// from start to before end (GlyphDataRange::FindGlyphDataRange, shaping/
// glyph_data_range.cc:58-103 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func findGlyphDataRange(glyphs []ShapeResultGlyph, rtl bool, start, end int) []ShapeResultGlyph {
	// LOU-1303: not implemented yet.
	return nil
}

// sumAdvances is the width of glyphs.
func sumAdvances(glyphs []ShapeResultGlyph) (width float64) {
	// LOU-1303: not implemented yet.
	return
}

// copyGlyphs returns a copy of glyphs with indexDiff added to their
// character indexes.
func copyGlyphs(glyphs []ShapeResultGlyph, indexDiff int) []ShapeResultGlyph {
	// LOU-1303: not implemented yet.
	return nil
}

// createSubRun returns the part of the run for the characters from start to
// before end, moved by indexDiff; ok is false if they have no glyphs
// (ShapeResultRun::CreateSubRun, shaping/shape_result_run.h:139 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *ShapeResultRun) createSubRun(start, end, indexDiff int) (sub ShapeResultRun, ok bool) {
	// LOU-1303: not implemented yet.
	return
}

// mergeIfPossible adds other at the end of the run's text if one run can
// hold both, and reports whether it did (ShapeResultRun::MergeIfPossible and
// CanMerge, shaping/shape_result_run.h:168 and :200 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *ShapeResultRun) mergeIfPossible(other *ShapeResultRun) bool {
	// LOU-1303: not implemented yet.
	return false
}

// nextSafeToBreakOffset returns the first character of the run from offset
// on that is safe to break before, or the end of the run
// (ShapeResultRun::NextSafeToBreakOffset, shaping/shape_result.cc:139).
func (r *ShapeResultRun) nextSafeToBreakOffset(offset int) int {
	// LOU-1303: not implemented yet.
	return 0
}

// previousSafeToBreakOffset returns the last character of glyphs, of a run
// of the direction rtl, up to offset that is safe to break before; ok is
// false if there is none (ShapeResultRun::PreviousSafeToBreakOffset,
// shaping/shape_result.cc:168, and find_safe_break of ShapeResultView::
// RunInfoPart::PreviousSafeToBreakOffset, shaping/shape_result_view.cc:43 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func previousSafeToBreakOffset(glyphs []ShapeResultGlyph, rtl bool, offset int) (index int, ok bool) {
	// LOU-1303: not implemented yet.
	return
}

func (r *ShapeResultRun) previousSafeToBreakOffset(offset int) int {
	// LOU-1303: not implemented yet.
	return 0
}

// IsStartSafeToBreak reports whether the text before the result could be
// broken off without shaping the result's again
// (ShapeResult::IsStartSafeToBreak, shaping/shape_result.cc:592).
func (r *ShapeResult) IsStartSafeToBreak() bool {
	// LOU-1303: not implemented yet.
	return false
}

// NextSafeToBreakOffset returns the first offset from index on where the
// text can be broken without shaping it again
// (ShapeResult::NextSafeToBreakOffset, shaping/shape_result.cc:621).
func (r *ShapeResult) NextSafeToBreakOffset(index int) int {
	// LOU-1303: not implemented yet.
	return 0
}

// PreviousSafeToBreakOffset returns the last offset up to index where the
// text can be broken without shaping it again
// (ShapeResult::PreviousSafeToBreakOffset, shaping/shape_result.cc:647).
func (r *ShapeResult) PreviousSafeToBreakOffset(index int) int {
	// LOU-1303: not implemented yet.
	return 0
}

// AddUnsafeToBreak marks the characters at offsets, which are sorted, as not
// safe to break before (ShapeResult::AddUnsafeToBreak, shaping/
// shape_result.cc:674 and :707). It must be called before the position data
// is computed.
func (r *ShapeResult) AddUnsafeToBreak(offsets []int) {
	// LOU-1303: not implemented yet.
}

// ShapeRange is a range of characters to copy, and the result to copy it to:
// ShapeResult::ShapeRange (shaping/shape_result.h:277-288 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ShapeRange struct {
	Start, End int
	Target     *ShapeResult
}

// CopyRange adds the glyphs of the characters from start to before end at
// the end of target. An empty target takes the characters' offsets; else
// they are renumbered to follow those of target
// (ShapeResult::CopyRangeInternal, shaping/shape_result.cc:1921).
func (r *ShapeResult) CopyRange(start, end int, target *ShapeResult) {
	// LOU-1303: not implemented yet.
}

// CopyRanges copies ranges, which are in logical order and do not overlap
// (ShapeResult::CopyRanges, shaping/shape_result.cc:1885).
func (r *ShapeResult) CopyRanges(ranges []ShapeRange) {
	// LOU-1303: not implemented yet.
}

// copyRangeFrom is CopyRange, looking at the runs from runIndex on. It
// returns the run the range ends in.
//
// Blink adds the runs of a right-to-left result from the last character on,
// to put them before those of target (ReorderRtlRuns); here both are in
// logical order whatever the direction. Only the run Blink adds first may be
// merged, with the last of target's.
func (r *ShapeResult) copyRangeFrom(runIndex, start, end int, target *ShapeResult) int {
	// LOU-1303: not implemented yet.
	return 0
}

// SubRange returns the result of the characters from start to before end
// (ShapeResult::SubRange, shaping/shape_result.cc:2014).
func (r *ShapeResult) SubRange(start, end int) *ShapeResult {
	// LOU-1303: not implemented yet.
	return &ShapeResult{}
}

// EnsurePositionData computes what the functions named Cached read
// (ShapeResult::EnsurePositionData and ComputePositionData, shaping/
// shape_result.cc:2505 and :2294).
func (r *ShapeResult) EnsurePositionData() {
	// LOU-1303: not implemented yet.
}

// CachedOffsetForPosition returns the offset from the start of the result of
// the character at x (ShapeResult::CachedOffsetForPosition, shaping/
// shape_result.cc:2541). Blink returns the offset nearest to x among those
// of one position, which can be inside a cluster; here that could be inside
// the UTF-8 form of a character, so it is the cluster's start.
func (r *ShapeResult) CachedOffsetForPosition(x layoutunit.LayoutUnit) int {
	// LOU-1303: not implemented yet.
	return 0
}

// logicalOffset is the offset of the character boundary at a visual offset.
func (r *ShapeResult) logicalOffset(visual int) int {
	// LOU-1303: not implemented yet.
	return 0
}

// CachedPositionForOffset returns the position of the start of the character
// at offset from the start of the result: its right edge in a right-to-left
// result (ShapeResult::CachedPositionForOffset, shaping/
// shape_result.cc:2607).
func (r *ShapeResult) CachedPositionForOffset(offset int) layoutunit.LayoutUnit {
	// LOU-1303: not implemented yet.
	return layoutunit.LayoutUnit{}
}

// CachedWidth returns the width of the characters from the byte offset start
// to before end (ShapeResult::CachedWidth, shaping/shape_result.cc:2649).
func (r *ShapeResult) CachedWidth(start, end int) layoutunit.LayoutUnit {
	// LOU-1303: not implemented yet.
	return layoutunit.LayoutUnit{}
}

// CachedNextSafeToBreakOffset is NextSafeToBreakOffset by the position data
// (ShapeResult::CachedNextSafeToBreakOffset, shaping/shape_result.cc:2660).
func (r *ShapeResult) CachedNextSafeToBreakOffset(offset int) int {
	// LOU-1303: not implemented yet.
	return 0
}

// CachedPreviousSafeToBreakOffset is PreviousSafeToBreakOffset by the
// position data (ShapeResult::CachedPreviousSafeToBreakOffset, shaping/
// shape_result.cc:2686).
func (r *ShapeResult) CachedPreviousSafeToBreakOffset(offset int) int {
	// LOU-1303: not implemented yet.
	return 0
}
