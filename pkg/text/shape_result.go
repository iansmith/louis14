package text

import (
	"slices"
	"sort"
	"sync"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"

	"mazarin/textshape"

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
	// isHanKerned is set when HanKerning, or the font's own feature chws, halved
	// the glyph's character. No Blink analog: paint there never shapes a text
	// again (AppendHanKerningFeatures).
	isHanKerned bool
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
	// to its baseline. Where ApplyTextAutoSpacing puts a spacing before the
	// first character, the offset of its glyphs along the line is that spacing
	// instead, and the other one is 0; expansion before the glyph (spacingBefore)
	// is added to it. mazarin knows of neither.
	OffsetX, OffsetY float64
	// spacing is how much of Advance is space after the glyph: letter-spacing,
	// word-spacing and the expansion of a justified line. spacingBefore is how
	// much of it is expansion before the glyph. No Blink analog: nothing there
	// needs them apart.
	spacing, spacingBefore float64
}

// ShapeResultRun is a stretch of text shaped with one font: Blink's
// ShapeResultRun (shaping/shape_result_run.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Offsets are byte offsets of
// the shaped text, where Blink counts UTF-16 code units, and a glyph's
// CharacterIndex is one of the text, where Blink's is one of the run.
type ShapeResultRun struct {
	// FontPath is the font the run's glyphs belong to (font_data_).
	FontPath string
	// FontSize is the size to open FontPath at (font_data_'s): the style's, or a
	// smaller one for synthesized small capitals.
	FontSize float64
	// StartIndex and NumCharacters are the run's text (start_index_,
	// num_characters_).
	StartIndex, NumCharacters int
	// Glyphs are in visual order, as HarfBuzz returned them.
	Glyphs []ShapeResultGlyph
	// Width is the sum of the glyph advances (width_).
	Width float64
	// RTL is the run's direction (hb_direction_): its glyphs are in
	// descending cluster order.
	RTL bool

	canvasRotation canvasRotationInVertical // canvas_rotation_
	script         language.Script          // script_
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
	isAppliedSpacing   bool               // is_applied_spacing_
	// characterPosition is what EnsurePositionData computed, an entry for
	// each character in visual order (character_position_).
	characterPosition []shapeResultCharacterData
}

// newShapeResult returns a result without runs for numCharacters bytes of
// text from startIndex.
func newShapeResult(startIndex, numCharacters int, direction geometry.Direction) *ShapeResult {
	return &ShapeResult{startIndex: startIndex, numCharacters: numCharacters, direction: direction}
}

// CreateEmptyShapeResult returns a result of other's direction with no
// characters, to copy ranges of other to (ShapeResult::CreateEmpty, shaping/
// shape_result.h:141-143 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func CreateEmptyShapeResult(other ShapeResultSource) *ShapeResult {
	return newShapeResult(0, 0, other.Direction())
}

// computeGlyphPositions sets the run's width and whether each of its glyphs
// is safe to break before, and returns whether a glyph has a vertical offset
// (ShapeResult::ComputeGlyphPositions and SafeToBreakBefore, shaping/
// shape_result.cc:1704 and :1502 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the first glyph of the run in
// reading order is, a glyph of the same cluster as the one before it is not,
// and any other is if HarfBuzz says so.
func (r *ShapeResultRun) computeGlyphPositions() (hasVerticalOffsets bool) {
	hasVerticalOffsets = r.canvasRotation.isUpright()
	total := 0.0
	for i := range r.Glyphs {
		g := &r.Glyphs[i]
		before := i - 1
		if r.RTL {
			before = i + 1
		}
		if before < 0 || before >= len(r.Glyphs) {
			g.unsafeToBreakBefore = false
		} else if r.Glyphs[before].CharacterIndex == g.CharacterIndex {
			g.unsafeToBreakBefore = true
		}
		total += g.Advance
		hasVerticalOffsets = hasVerticalOffsets || g.OffsetY != 0
	}
	r.Width = max(0, total)
	return hasVerticalOffsets
}

// insertRun adds run, whose glyphs are as the shaper returned them, keeping
// the runs sorted by their start (ShapeResult::InsertRun, shaping/
// shape_result.cc:1770 and :1801 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) insertRun(run ShapeResultRun) {
	if run.computeGlyphPositions() {
		r.hasVerticalOffsets = true
	}
	i := sort.Search(len(r.Runs), func(i int) bool { return r.Runs[i].StartIndex > run.StartIndex })
	r.Runs = slices.Insert(r.Runs, i, run)
	r.Width += run.Width
}

// isCursiveScript reports whether letter-spacing does not part the letters of
// text of script (IsCursiveScript, shaping/shape_result.cc:1100 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isCursiveScript(script language.Script) bool {
	switch script {
	case language.Arabic, language.Hanifi_Rohingya, language.Mandaic, language.Mongolian,
		language.Nko, language.Phags_Pa, language.Syriac:
		return true
	}
	return false
}

// IsCursiveScriptCharacter reports whether c is a letter of a script whose
// letters letter-spacing does not part.
func IsCursiveScriptCharacter(c rune) bool {
	// Below the Arabic block is likely a common case.
	return c >= 0x600 && isCursiveScript(language.LookupScript(c))
}

// applySpacingOrExpansion adds to the advance of the last glyph of each
// cluster, in visual order, what spacing has for it, and adds up the widths
// again: the expansion of a line of text-justify method, or without one the
// letter-spacing and word-spacing. The spacing's text has a glyph's character
// at its CharacterIndex plus textStartOffset. What goes before the character
// also moves the glyph. It returns what the last cluster has after it, and
// drops the position data: the Cached functions need EnsurePositionData again.
//
// A result, and a sub-range of it, is spaced only once; as in Blink, the result
// of a view (ShapeResultView.CreateShapeResult) does not keep that mark
// (ShapeResult::ApplySpacingOrExpansion, shaping/shape_result.cc:1116-1169 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) applySpacingOrExpansion(spacing *ShapeResultSpacing, method *css.TextJustify, textStartOffset int) (after float64) {
	if r.isAppliedSpacing {
		panic("text: spacing applied twice to a shape result")
	}
	r.isAppliedSpacing = true
	total := 0.0
	for i := range r.Runs {
		run := r.visualRun(i)
		cursive := isCursiveScript(run.script)
		for j := range run.Glyphs {
			if !run.isLastGlyphOfCluster(j) {
				continue
			}
			index := run.Glyphs[j].CharacterIndex + textStartOffset
			before := 0.0
			if method != nil {
				before, after = spacing.ComputeExpansion(*method, index)
			} else {
				after = spacing.ComputeSpacing(index, cursive)
			}
			run.addSpacingAfter(j, after)
			if before != 0 {
				r.addSpacingBefore(run, j, before)
			}
		}
		run.Width = sumAdvances(run.Glyphs)
		total += run.Width
	}
	r.Width = total
	r.characterPosition = nil
	return after
}

// isLastGlyphOfCluster reports whether glyph i is the rightmost of its cluster.
func (r *ShapeResultRun) isLastGlyphOfCluster(i int) bool {
	return i+1 == len(r.Glyphs) || r.Glyphs[i+1].CharacterIndex != r.Glyphs[i].CharacterIndex
}

// addSpacingAfter adds spacing to the advance of glyph i, after the glyph.
func (r *ShapeResultRun) addSpacingAfter(i int, spacing float64) {
	r.Glyphs[i].spacing += spacing
	r.Glyphs[i].Advance += spacing
}

// addSpacingBefore adds spacing to the advance of glyph i of run, before the
// glyph.
func (r *ShapeResult) addSpacingBefore(run *ShapeResultRun, i int, spacing float64) {
	g := &run.Glyphs[i]
	g.spacingBefore += spacing
	g.Advance += spacing
	if run.isHorizontal() {
		g.OffsetX += spacing
	} else {
		g.OffsetY += spacing
		r.hasVerticalOffsets = true
	}
}

// ApplySpacing adds the letter-spacing and word-spacing of spacing to the result
// (ShapeResult::ApplySpacing, shaping/shape_result.cc:1171-1179 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) ApplySpacing(spacing *ShapeResultSpacing, textStartOffset int) {
	r.applySpacingOrExpansion(spacing, nil, textStartOffset)
}

// ApplyExpansion adds the expansion of spacing for the result's characters, in a
// line of text-justify method, and returns what is after the last one
// (ShapeResult::ApplyExpansion, shaping/shape_result.cc:1181-1189 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) ApplyExpansion(method css.TextJustify, spacing *ShapeResultSpacing, textStartOffset int) (after float64) {
	return r.applySpacingOrExpansion(spacing, &method, textStartOffset)
}

// ApplyLeadingExpansion adds expansion at the left of the result, before its
// first glyph (ShapeResult::ApplyLeadingExpansion, shaping/shape_result.cc:
// 1191-1226 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) ApplyLeadingExpansion(expansion float64) {
	if expansion <= 0 {
		return
	}
	for i := range r.Runs {
		run := r.visualRun(i)
		for j := range run.Glyphs {
			if run.isLastGlyphOfCluster(j) {
				r.addSpacingBefore(run, j, expansion)
				r.widen(run, expansion)
				return
			}
		}
	}
}

// ApplyTrailingExpansion adds expansion at the right of the result, after its
// last glyph (ShapeResult::ApplyTrailingExpansion, shaping/shape_result.cc:
// 1228-1249 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) ApplyTrailingExpansion(expansion float64) {
	if expansion <= 0 {
		return
	}
	for i := len(r.Runs) - 1; i >= 0; i-- {
		if run := r.visualRun(i); len(run.Glyphs) > 0 {
			run.addSpacingAfter(len(run.Glyphs)-1, expansion)
			r.widen(run, expansion)
			return
		}
	}
}

// widen makes run, and so the result, wider by the expansion of a glyph.
func (r *ShapeResult) widen(run *ShapeResultRun, expansion float64) {
	run.Width += expansion
	r.Width += expansion
	r.characterPosition = nil
}

// CreateForTabulationCharacters returns the shape result of length tabs from
// startIndex: one goes to its tab stop, first wide, which is the leftmost, and
// each of the others is as wide as the stops are apart, interval. Their glyph is
// the first one of space, the result of a space in the font of the tabs
// (ShapeResult::CreateForTabulationCharacters, shaping/shape_result.cc:1897-1943
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2093-2139 @
// feb46ee808abee961e9321277b70b55697d3f8ad, which works the widths out itself).
func CreateForTabulationCharacters(space *ShapeResult, direction geometry.Direction, first, interval float64, startIndex, length int) *ShapeResult {
	r := newShapeResult(startIndex, length, direction)
	run := ShapeResultRun{StartIndex: startIndex, NumCharacters: length, RTL: r.isRTL(), Glyphs: make([]ShapeResultGlyph, length), script: language.Common}
	glyph := uint32(0)
	if space.NumGlyphs() > 0 {
		run.FontPath, run.FontSize, glyph = space.Runs[0].FontPath, space.Runs[0].FontSize, space.Runs[0].Glyphs[0].Glyph
	}
	advance := inlineLayoutUnitFromFloatRound(first)
	for i := range run.Glyphs {
		if i == 1 {
			advance = inlineLayoutUnitFromFloatRound(interval)
		}
		index := startIndex + i
		if run.RTL {
			index = startIndex + length - 1 - i
		}
		run.Glyphs[i] = ShapeResultGlyph{Glyph: glyph, CharacterIndex: index, Advance: advance}
		run.Width += advance
	}
	r.Runs, r.Width = []ShapeResultRun{run}, run.Width
	return r
}

// SnappedWidth is the result's width as layout uses it
// (ShapeResult::SnappedWidth, shape_result.h:170).
func (r *ShapeResult) SnappedWidth() layoutunit.LayoutUnit { return shapeWidthSnap(r.Width) }

// UsedFont is a font text is set in: what the metrics of Blink's SimpleFontData
// (platform/fonts/simple_font_data.h @
// feb46ee808abee961e9321277b70b55697d3f8ad) are read from in louis14, a font and
// the size to open it at. Synthesized small capitals are in a font of their own,
// the text's at a smaller size.
type UsedFont struct {
	FontPath string
	FontSize float64
}

// UsedFonts returns the fonts the result's runs are set in, each once, in the
// order of their first run (ShapeResultView::UsedFonts, platform/fonts/shaping/
// shape_result_view.cc:397-406 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) UsedFonts() []UsedFont {
	var used []UsedFont
	for i := range r.Runs {
		used = appendUsedFont(used, &r.Runs[i])
	}
	return used
}

// appendUsedFont appends the font of run to used if it is not in it.
func appendUsedFont(used []UsedFont, run *ShapeResultRun) []UsedFont {
	font := UsedFont{FontPath: run.FontPath, FontSize: run.FontSize}
	if slices.Contains(used, font) {
		return used
	}
	return append(used, font)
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
	// Marks of text without caps are still drawn as strings, with the size-adjust of
	// the face. Only the path is read here, for which the size is all the same.
	path := f.shape(mark, nil, FontDescription{Size: fontSize, EmphasisMark: f.variantCaps != FontVariantCapsNormal}).EmphasisMarkFontPath()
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
// advances, Spacing and SpacingBefore how much of that is space on the right and
// on the left of the glyphs (ShapeResult.ApplySpacing and ApplyExpansion),
// OffsetY the first glyph's (ShapeResultGlyph.OffsetY), FontPath the run's the
// cluster is in.
type ShapeResultCluster struct {
	Start, End    int
	Advance       float64
	Spacing       float64
	SpacingBefore float64
	OffsetY       float64
	FontPath      string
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
		clusters = r.Runs[i].appendClusters(clusters)
	}
	return clusters
}

// appendClusters appends the run's clusters, in the text's order.
func (r *ShapeResultRun) appendClusters(clusters []ShapeResultCluster) []ShapeResultCluster {
	first := len(clusters)
	for j := range r.Glyphs {
		// A right-to-left run's glyphs are in descending cluster order.
		g := r.Glyphs[j]
		if r.RTL {
			g = r.Glyphs[len(r.Glyphs)-1-j]
		}
		if n := len(clusters); n > first {
			if clusters[n-1].Start == g.CharacterIndex {
				clusters[n-1].Advance += g.Advance
				clusters[n-1].Spacing += g.spacing
				clusters[n-1].SpacingBefore += g.spacingBefore
				continue
			}
			clusters[n-1].End = g.CharacterIndex
		}
		clusters = append(clusters, ShapeResultCluster{Start: g.CharacterIndex, End: r.EndIndex(), Advance: g.Advance, Spacing: g.spacing, SpacingBefore: g.spacingBefore, OffsetY: g.OffsetY, FontPath: r.FontPath})
	}
	return clusters
}

// CaretPositionForOffset returns where a caret before the character at offset
// stands, a distance from the left of the result: at the edge of a glyph
// sequence, or inside one that several graphemes share, as a ligature, at an
// even share of its advance for each of them before offset. The caret of an
// offset inside a grapheme is at the grapheme's start. graphemeEnds are the
// ends of the graphemes of the result's text, ascending (GraphemeClusterEnds).
//
// It is ShapeResult::CaretPositionForOffset, which calls PositionForOffset and
// ShapeResultRun::XPositionForOffset (shaping/shape_result.cc:855-861,
// :816-853, :262-413 @ feb46ee808abee961e9321277b70b55697d3f8ad), with
// AdjustMidCluster::kToStart.
func (r *ShapeResult) CaretPositionForOffset(offset int, graphemeEnds []int) float64 {
	return r.CaretPositionsForOffsets([]int{offset}, graphemeEnds)[0]
}

// CaretPositionsForOffsets returns the CaretPositionForOffset of each of
// offsets, which ascend, in one walk over the glyphs.
func (r *ShapeResult) CaretPositionsForOffsets(offsets, graphemeEnds []int) []float64 {
	positions := make([]float64, len(offsets))
	clusters := r.Clusters()
	// The advance of the clusters before those left in clusters.
	before := 0.0
	for i, offset := range offsets {
		for len(clusters) > 0 && clusters[0].End <= offset {
			before += clusters[0].Advance
			clusters = clusters[1:]
		}
		x := before
		if len(clusters) > 0 && clusters[0].Start < offset {
			// The graphemes that end inside the cluster are first to last,
			// those up to offset first to passed.
			c := clusters[0]
			first, _ := slices.BinarySearch(graphemeEnds, c.Start+1)
			passed, _ := slices.BinarySearch(graphemeEnds, offset+1)
			last, _ := slices.BinarySearch(graphemeEnds, c.End)
			x += c.Advance * float64(passed-first) / float64(last-first+1)
		}
		if r.isRTL() {
			x = r.Width - x
		}
		positions[i] = x
	}
	return positions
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

// Not ported, because louis14 has no use for them yet: the compact forms of
// glyphs and positions, the functions that compute a position without the
// position data but for CaretPositionForOffset, and ink bounds.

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
	// hasAutoSpacingAfter is set for the last byte of a character that has an
	// auto-spacing after it.
	hasAutoSpacingAfter bool
}

// setCachedData sets what recalcCharacterPositions computes, which is all but
// hasAutoSpacingAfter (ShapeResultCharacterData::SetCachedData, shaping/
// shape_result.h:88 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *shapeResultCharacterData) setCachedData(xPosition layoutunit.LayoutUnit, isClusterBase, safeToBreakBefore bool) {
	d.xPosition, d.isClusterBase, d.safeToBreakBefore = xPosition, isClusterBase, safeToBreakBefore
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
func (r *ShapeResult) HasVerticalOffsets() bool { return r.hasVerticalOffsets }

// NumGlyphs is the number of glyphs in the result (ShapeResult::NumGlyphs).
func (r *ShapeResult) NumGlyphs() (n int) {
	for i := range r.Runs {
		n += len(r.Runs[i].Glyphs)
	}
	return n
}

func (r *ShapeResult) isRTL() bool { return r.direction == geometry.DirectionRTL }

// visualRun returns the i-th run from the left: runs_[i] in Blink.
func (r *ShapeResult) visualRun(i int) *ShapeResultRun {
	if r.isRTL() {
		i = len(r.Runs) - 1 - i
	}
	return &r.Runs[i]
}

// findGlyphDataRange returns the glyphs, in visual order, of the characters
// from start to before end (GlyphDataRange::FindGlyphDataRange, shaping/
// glyph_data_range.cc:58-103 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func findGlyphDataRange(glyphs []ShapeResultGlyph, rtl bool, start, end int) []ShapeResultGlyph {
	n := len(glyphs)
	// before returns the number of glyphs of the characters before c.
	before := func(c int) int {
		if rtl {
			return n - sort.Search(n, func(i int) bool { return glyphs[i].CharacterIndex < c })
		}
		return sort.Search(n, func(i int) bool { return glyphs[i].CharacterIndex >= c })
	}
	from, to := before(start), before(end)
	if rtl {
		from, to = n-to, n-from
	}
	return glyphs[from:to:to]
}

// sumAdvances is the width of glyphs.
func sumAdvances(glyphs []ShapeResultGlyph) (width float64) {
	for i := range glyphs {
		width += glyphs[i].Advance
	}
	return width
}

// copyGlyphs returns a copy of glyphs with indexDiff added to their
// character indexes.
func copyGlyphs(glyphs []ShapeResultGlyph, indexDiff int) []ShapeResultGlyph {
	glyphs = slices.Clone(glyphs)
	for i := range glyphs {
		glyphs[i].CharacterIndex += indexDiff
	}
	return glyphs
}

// createSubRun returns the part of the run for the characters from start to
// before end, moved by indexDiff; ok is false if they have no glyphs
// (ShapeResultRun::CreateSubRun, shaping/shape_result_run.h:139 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *ShapeResultRun) createSubRun(start, end, indexDiff int) (sub ShapeResultRun, ok bool) {
	glyphs := findGlyphDataRange(r.Glyphs, r.RTL, start, end)
	if len(glyphs) == 0 {
		return ShapeResultRun{}, false
	}
	sub = *r
	sub.StartIndex, sub.NumCharacters = start+indexDiff, end-start
	sub.Glyphs = copyGlyphs(glyphs, indexDiff)
	sub.Width = sumAdvances(glyphs)
	return sub, true
}

// mergeIfPossible adds other at the end of the run's text if one run can
// hold both, and reports whether it did (ShapeResultRun::MergeIfPossible and
// CanMerge, shaping/shape_result_run.h:168 and :200 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *ShapeResultRun) mergeIfPossible(other *ShapeResultRun) bool {
	if r.EndIndex() != other.StartIndex || r.canvasRotation != other.canvasRotation ||
		r.FontPath != other.FontPath || r.FontSize != other.FontSize || r.RTL != other.RTL || r.script != other.script {
		return false
	}
	if r.RTL {
		r.Glyphs = slices.Concat(other.Glyphs, r.Glyphs)
	} else {
		r.Glyphs = append(r.Glyphs, other.Glyphs...)
	}
	r.NumCharacters += other.NumCharacters
	r.Width += other.Width
	return true
}

// nextSafeToBreakOffset returns the first character of the run from offset
// on that is safe to break before, or the end of the run
// (ShapeResultRun::NextSafeToBreakOffset, shaping/shape_result.cc:139 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResultRun) nextSafeToBreakOffset(offset int) int {
	at := func(i int) *ShapeResultGlyph {
		if r.RTL {
			i = len(r.Glyphs) - 1 - i
		}
		return &r.Glyphs[i]
	}
	// The glyphs are in the order of their characters: the first at offset or
	// after it needs no walk from the start of the run.
	first := sort.Search(len(r.Glyphs), func(i int) bool { return at(i).CharacterIndex >= offset })
	for i := first; i < len(r.Glyphs); i++ {
		if g := at(i); !g.unsafeToBreakBefore {
			return g.CharacterIndex
		}
	}
	return r.EndIndex()
}

// previousSafeToBreakOffset returns the last character of glyphs, of a run
// of the direction rtl, up to offset that is safe to break before; ok is
// false if there is none (ShapeResultRun::PreviousSafeToBreakOffset,
// shaping/shape_result.cc:168 @
// feb46ee808abee961e9321277b70b55697d3f8ad, and find_safe_break of
// ShapeResultView::RunInfoPart::PreviousSafeToBreakOffset,
// shaping/shape_result_view.cc:55 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func previousSafeToBreakOffset(glyphs []ShapeResultGlyph, rtl bool, offset int) (index int, ok bool) {
	at := func(i int) *ShapeResultGlyph {
		if !rtl {
			i = len(glyphs) - 1 - i
		}
		return &glyphs[i]
	}
	last := sort.Search(len(glyphs), func(i int) bool { return at(i).CharacterIndex <= offset })
	for i := last; i < len(glyphs); i++ {
		if g := at(i); !g.unsafeToBreakBefore {
			return g.CharacterIndex, true
		}
	}
	return 0, false
}

func (r *ShapeResultRun) previousSafeToBreakOffset(offset int) int {
	if offset >= r.EndIndex() {
		return r.EndIndex()
	}
	if index, ok := previousSafeToBreakOffset(r.Glyphs, r.RTL, offset); ok {
		return index
	}
	return r.StartIndex
}

// IsStartSafeToBreak reports whether the text before the result could be
// broken off without shaping the result's again
// (ShapeResult::IsStartSafeToBreak, shaping/shape_result.cc:592 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) IsStartSafeToBreak() bool {
	// Empty is likely a SubRange in the middle of a cluster or a ligature.
	if len(r.Runs) == 0 {
		return false
	}
	run := &r.Runs[0]
	first := &run.Glyphs[0]
	if run.RTL {
		first = &run.Glyphs[len(run.Glyphs)-1]
	}
	// If the glyph of the first character is missing, it is not safe.
	return !first.unsafeToBreakBefore && first.CharacterIndex == r.startIndex
}

// NextSafeToBreakOffset returns the first offset from index on where the
// text can be broken without shaping it again
// (ShapeResult::NextSafeToBreakOffset, shaping/shape_result.cc:621 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) NextSafeToBreakOffset(index int) int {
	for i := range r.Runs {
		run := r.visualRun(i)
		if index >= run.StartIndex {
			if index < run.EndIndex() {
				return run.nextSafeToBreakOffset(index)
			}
			if r.isRTL() {
				if i == 0 {
					return run.EndIndex()
				}
				return r.visualRun(i - 1).StartIndex
			}
		} else if !r.isRTL() {
			return run.StartIndex
		}
	}
	return r.EndIndex()
}

// PreviousSafeToBreakOffset returns the last offset up to index where the
// text can be broken without shaping it again
// (ShapeResult::PreviousSafeToBreakOffset, shaping/shape_result.cc:647 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) PreviousSafeToBreakOffset(index int) int {
	for i := len(r.Runs) - 1; i >= 0; i-- {
		run := r.visualRun(i)
		if index >= run.StartIndex {
			if index <= run.EndIndex() {
				return run.previousSafeToBreakOffset(index)
			}
			if !r.isRTL() {
				return run.EndIndex()
			}
		} else if r.isRTL() {
			if i == len(r.Runs)-1 {
				return run.StartIndex
			}
			return r.visualRun(i + 1).EndIndex()
		}
	}
	return r.startIndex
}

// AddUnsafeToBreak marks the characters at offsets, which are sorted, as not
// safe to break before (ShapeResult::AddUnsafeToBreak, shaping/
// shape_result.cc:674 and :707 @
// feb46ee808abee961e9321277b70b55697d3f8ad). It must be called before
// the position data is computed.
func (r *ShapeResult) AddUnsafeToBreak(offsets []int) {
	for i := range r.Runs {
		run := &r.Runs[i]
		if run.EndIndex() <= offsets[0] || run.StartIndex > offsets[len(offsets)-1] {
			continue
		}
		for j := range run.Glyphs {
			if _, found := slices.BinarySearch(offsets, run.Glyphs[j].CharacterIndex); found {
				run.Glyphs[j].unsafeToBreakBefore = true
			}
		}
	}
}

// AppendHanKerningFeatures returns features with those that halve the
// characters of str that are halved in the result, for str to be shaped again as
// a text of its own, for a horizontal line or for upright text of a vertical one:
// the characters beside it, which it lacks then, count as they did. str starts at
// offset start of the result's text; with visualOrder it is a right-to-left text
// turned around, which ends there. features is not changed.
//
// What a font without halt halved by its own feature chws stays full-width. No
// Blink analog: a stopgap for the texts that paint draws as strings.
func (r *ShapeResult) AppendHanKerningFeatures(features []textshape.FontFeature, str string, start int, visualOrder, isHorizontal bool) []textshape.FontFeature {
	own := len(features)
	features = slices.Clip(features)
	index := uint32(0)
	for i, c := range str {
		offset := start + i
		if visualOrder {
			offset = start - i - utf8.RuneLen(c)
		}
		if maybeHanKerningOpenOrCloseFast(c) && r.isHanKernedAt(offset) {
			features = append(features, textshape.FontFeature{Tag: alternateSpacingFeature(isHorizontal), Value: 1, Start: index, End: index + 1})
		}
		index++
	}
	if len(features) > own {
		// The author's chws would halve them once more.
		features = append(features, textshape.FontFeature{Tag: contextualSpacingFeature(isHorizontal), Value: 0})
	}
	return features
}

// isHanKernedAt reports whether the character at offset is halved.
func (r *ShapeResult) isHanKernedAt(offset int) bool {
	for i := range r.Runs {
		if run := &r.Runs[i]; offset < run.EndIndex() {
			return slices.ContainsFunc(findGlyphDataRange(run.Glyphs, run.RTL, offset, offset+1),
				func(g ShapeResultGlyph) bool { return g.isHanKerned })
		}
	}
	return false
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
// (ShapeResult::CopyRangeInternal, shaping/shape_result.cc:1921 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) CopyRange(start, end int, target *ShapeResult) {
	first := sort.Search(len(r.Runs), func(i int) bool { return r.Runs[i].EndIndex() > start })
	r.copyRangeFrom(first, start, end, target)
}

// CopyRanges copies ranges, which are in logical order and do not overlap
// (ShapeResult::CopyRanges, shaping/shape_result.cc:1885 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) CopyRanges(ranges []ShapeRange) {
	run := 0
	for _, rg := range ranges {
		run = r.copyRangeFrom(run, rg.Start, rg.End, rg.Target)
	}
}

// copyRangeFrom is CopyRange, looking at the runs from runIndex on. It
// returns the run the range ends in.
//
// Blink adds the runs of a right-to-left result from the last character on,
// to put them before those of target (ReorderRtlRuns); here both are in
// logical order whatever the direction. Blink merges only the run it adds
// first, and only with the last of target's in visual order. Left to right
// they are the first run of the range and the last of target. Right to left
// they are the last run of the range and the first of target, which touch
// only if the range is in one run and target has one.
func (r *ShapeResult) copyRangeFrom(runIndex, start, end int, target *ShapeResult) int {
	start, end = textRange(r, start, end)
	indexDiff := 0
	if target.numCharacters == 0 {
		target.startIndex = start
	} else {
		indexDiff = target.EndIndex() - start
	}
	target.numCharacters += end - start
	target.characterPosition = nil
	target.isAppliedSpacing = target.isAppliedSpacing || r.isAppliedSpacing

	shouldMerge := len(target.Runs) != 0
	for ; runIndex < len(r.Runs); runIndex++ {
		run := &r.Runs[runIndex]
		if run.StartIndex >= end {
			break
		}
		if run.EndIndex() <= start {
			continue
		}
		if r.isRTL() && runIndex+1 < len(r.Runs) && r.Runs[runIndex+1].StartIndex < end {
			shouldMerge = false
		}
		if sub, ok := run.createSubRun(max(start, run.StartIndex), min(end, run.EndIndex()), indexDiff); ok {
			target.hasVerticalOffsets = target.hasVerticalOffsets || r.hasVerticalOffsets
			target.Width += sub.Width
			if !shouldMerge || !target.visualRun(len(target.Runs)-1).mergeIfPossible(&sub) {
				target.Runs = append(target.Runs, sub)
			}
		}
		shouldMerge = false
		if end <= run.EndIndex() {
			break
		}
	}
	return runIndex
}

// SubRange returns the result of the characters from start to before end
// (ShapeResult::SubRange, shaping/shape_result.cc:2014 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) SubRange(start, end int) *ShapeResult {
	sub := newShapeResult(0, 0, r.direction)
	r.CopyRange(start, end, sub)
	return sub
}

// CopyAdjustedOffset returns a copy of the result whose characters start at
// startIndex (ShapeResult::CopyAdjustedOffset, shaping/shape_result.cc:2021 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) CopyAdjustedOffset(startIndex int) *ShapeResult {
	adjusted := *r
	delta := startIndex - r.startIndex
	adjusted.startIndex, adjusted.characterPosition = startIndex, nil
	adjusted.Runs = slices.Clone(r.Runs)
	for i := range adjusted.Runs {
		run := &adjusted.Runs[i]
		run.StartIndex += delta
		run.Glyphs = copyGlyphs(run.Glyphs, delta)
	}
	return &adjusted
}

// CopyMappedOffsets returns a copy of the result for a text without some of its
// characters: mapOffset returns the offset there of a character, or of the next
// one left if it is gone. The glyphs of a cluster that has no character left go
// with it. No Blink analog: its text keeps the bidi controls.
func (r *ShapeResult) CopyMappedOffsets(mapOffset func(offset int) int) *ShapeResult {
	mapped := *r
	mapped.startIndex, mapped.characterPosition = mapOffset(r.startIndex), nil
	mapped.numCharacters = mapOffset(r.EndIndex()) - mapped.startIndex
	mapped.Runs, mapped.Width = nil, 0
	var gone []int // the clusters without a character left
	for _, cluster := range r.Clusters() {
		if mapOffset(cluster.Start) == mapOffset(cluster.End) {
			gone = append(gone, cluster.Start)
		}
	}
	for _, run := range r.Runs {
		run.Glyphs = slices.DeleteFunc(slices.Clone(run.Glyphs), func(g ShapeResultGlyph) bool {
			_, found := slices.BinarySearch(gone, g.CharacterIndex)
			return found
		})
		if len(run.Glyphs) == 0 {
			continue
		}
		for i := range run.Glyphs {
			run.Glyphs[i].CharacterIndex = mapOffset(run.Glyphs[i].CharacterIndex)
		}
		end := mapOffset(run.EndIndex())
		run.StartIndex = mapOffset(run.StartIndex)
		run.NumCharacters = end - run.StartIndex
		mapped.insertRun(run)
	}
	return &mapped
}

// EnsurePositionData computes what the functions named Cached read, Width too
// (ShapeResult::EnsurePositionData and ComputePositionData, shaping/
// shape_result.cc:2505 and :2294 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) EnsurePositionData() {
	if r.characterPosition != nil {
		return
	}
	r.characterPosition = make([]shapeResultCharacterData, r.numCharacters)
	r.recalcCharacterPositions()
}

// recalcCharacterPositions computes the position data again
// (ShapeResult::RecalcCharacterPositions, shaping/shape_result.cc:2528 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) recalcCharacterPositions() {
	data := r.characterPosition
	total := 0.0
	next := 0 // the first visual offset without data
	var lastX layoutunit.LayoutUnit
	// Characters without a glyph are where the one before them in logical
	// order is: the last in a left-to-right result, else the next.
	fillTo := func(end int) {
		x := lastX
		if r.isRTL() {
			x = layoutunit.FromFloat64Ceil(total)
		}
		for ; next < end; next++ {
			data[next].setCachedData(x, false, false)
		}
	}
	for i := range r.Runs {
		run := r.visualRun(i)
		for j := range run.Glyphs {
			g := &run.Glyphs[j]
			index := g.CharacterIndex - r.startIndex
			index = r.visualIndex(index)
			// The glyphs of a cluster after its first change nothing.
			if next <= index {
				fillTo(index)
				lastX = layoutunit.FromFloat64Ceil(total)
				data[index].setCachedData(lastX, true, !g.unsafeToBreakBefore)
				next = index + 1
			}
			total += g.Advance
		}
	}
	fillTo(r.numCharacters)
	// CachedOffsetForPosition compares positions with the width. That of a run
	// whose advances add up to less than zero is not their sum.
	r.Width = total
}

// CachedOffsetForPosition returns the offset from the start of the result of
// the character at x (ShapeResult::CachedOffsetForPosition, shaping/
// shape_result.cc:2541 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Blink returns the offset
// nearest to x among those of one position, which can be inside a cluster;
// here that could be inside the UTF-8 form of a character, so it is the
// cluster's start.
func (r *ShapeResult) CachedOffsetForPosition(x layoutunit.LayoutUnit) int {
	length := r.numCharacters
	if x.Raw() <= 0 {
		return r.logicalOffset(0)
	}
	if x.Float64() >= r.Width {
		return r.logicalOffset(length)
	}
	data := r.characterPosition
	// The last visual offset at or before x; the first is at 0.
	i := sort.Search(length, func(i int) bool { return x.Less(data[i].xPosition) }) - 1
	if !r.isRTL() {
		for i > 0 && !data[i].isClusterBase {
			i--
		}
		return i
	}
	if data[i].xPosition == x {
		// The border belongs to the logical next character.
		for i > 0 && !data[i-1].isClusterBase {
			i--
		}
		return length - i
	}
	return length - i - 1
}

// logicalOffset is the offset of the character boundary at a visual offset.
func (r *ShapeResult) logicalOffset(visual int) int {
	if r.isRTL() {
		return r.numCharacters - visual
	}
	return visual
}

// visualIndex is the index in characterPosition of the byte at an offset from
// the start of the result.
func (r *ShapeResult) visualIndex(offset int) int {
	if r.isRTL() {
		return r.numCharacters - offset - 1
	}
	return offset
}

// CachedPositionForOffset returns the position of the start of the character
// at offset from the start of the result: its right edge in a right-to-left
// result (ShapeResult::CachedPositionForOffset, shaping/
// shape_result.cc:2607 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) CachedPositionForOffset(offset int) layoutunit.LayoutUnit {
	data := r.characterPosition
	visual := offset
	if r.isRTL() {
		if offset >= r.numCharacters {
			return layoutunit.LayoutUnit{}
		}
		// The left edge of the character to the right of the cluster.
		visual = r.visualIndex(offset)
		for visual < len(data) && !data[visual].isClusterBase {
			visual++
		}
		visual++
	}
	if visual < len(data) {
		return data[visual].xPosition
	}
	return layoutunit.FromFloat64Ceil(r.Width)
}

// CachedWidth returns the width of the characters from the byte offset start
// to before end (ShapeResult::CachedWidth, shaping/shape_result.cc:2649 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) CachedWidth(start, end int) layoutunit.LayoutUnit {
	startPosition := r.CachedPositionForOffset(start - r.startIndex)
	endPosition := r.CachedPositionForOffset(end - r.startIndex)
	if r.isRTL() {
		return startPosition.Sub(endPosition)
	}
	return endPosition.Sub(startPosition)
}

// CachedNextSafeToBreakOffset is NextSafeToBreakOffset by the position data
// (ShapeResult::CachedNextSafeToBreakOffset, shaping/shape_result.cc:2660 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) CachedNextSafeToBreakOffset(offset int) int {
	if r.isRTL() {
		return r.NextSafeToBreakOffset(offset)
	}
	for i := offset - r.startIndex; i < r.numCharacters; i++ {
		if r.characterPosition[i].safeToBreakBefore {
			return r.startIndex + i
		}
	}
	return r.EndIndex()
}

// CachedPreviousSafeToBreakOffset is PreviousSafeToBreakOffset by the
// position data (ShapeResult::CachedPreviousSafeToBreakOffset, shaping/
// shape_result.cc:2686 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
//
// Blink says that the end of the result is always safe for a left-to-right one
// only: a right-to-left one without runs, the last characters of a ligature
// over a tag, has no safe offset but its start there. It matters to no caller,
// as the line breaker takes a result up to its end as it is
// (ShapingLineBreaker::ShapeToEnd, shaping/shaping_line_breaker.cc:659-694 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (r *ShapeResult) CachedPreviousSafeToBreakOffset(offset int) int {
	if offset >= r.EndIndex() {
		return r.EndIndex()
	}
	if r.isRTL() {
		return r.PreviousSafeToBreakOffset(offset)
	}
	for i := offset - r.startIndex; i >= 0; i-- {
		if r.characterPosition[i].safeToBreakBefore {
			return r.startIndex + i
		}
	}
	return r.startIndex
}
