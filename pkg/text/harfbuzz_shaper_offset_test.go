package text

import (
	"slices"
	"testing"
)

func advancesOf(glyphs []ShapeResultGlyph) []float64 {
	advances := make([]float64, len(glyphs))
	for i, g := range glyphs {
		advances[i] = g.Advance
	}
	return advances
}

// foldXOffsets moves a spacing glyph's x offset into the advances of a
// committed run, keeping every glyph's place and the run's width.
func TestFoldXOffsets(t *testing.T) {
	g := func(advance, offset float64) ShapeResultGlyph {
		return ShapeResultGlyph{Glyph: 5, Advance: advance, xOffset: offset}
	}
	for _, tc := range []struct {
		name   string
		glyphs []ShapeResultGlyph
		want   []float64
	}{
		// A kern-table pair: half the kern on each glyph, the second as an
		// offset. The first glyph takes the whole kern.
		{"pair", []ShapeResultGlyph{g(7, 0), g(22, -1)}, []float64{6, 23}},
		// A mark between the two: the offset goes to the spacing glyph
		// before the mark.
		{"mark between", []ShapeResultGlyph{g(7, 0), g(0, -3), g(22, -1)}, []float64{6, 0, 23}},
		// A run's first spacing glyph and a mark keep their advances.
		{"first glyph", []ShapeResultGlyph{g(22, -1), g(21, 0)}, []float64{22, 21}},
		{"first after a mark", []ShapeResultGlyph{g(0, 0), g(22, -1)}, []float64{0, 22}},
		{"mark", []ShapeResultGlyph{g(22, 0), g(0, -5)}, []float64{22, 0}},
		// A fold that would leave a spacing glyph without an advance is
		// not made: such a glyph would read as a mark.
		{"as wide as the glyph before", []ShapeResultGlyph{g(3, 0), g(22, -3)}, []float64{3, 22}},
		{"wider than the glyph", []ShapeResultGlyph{g(7, 0), g(2, 3)}, []float64{7, 2}},
	} {
		foldXOffsets(tc.glyphs)
		if got := advancesOf(tc.glyphs); !slices.Equal(got, tc.want) {
			t.Errorf("%s: advances %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Only the glyphs a font keeps are folded among themselves: an offset next
// to a glyph that goes on to the next font, whatever its id (here a glyph
// in a cluster with a .notdef, harfbuzz_shaper.cc:732-738 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), leaves the kept glyphs' width
// as HarfBuzz gave it.
func TestExtractShapeResultsFoldsOffsetsWithinCommittedRuns(t *testing.T) {
	const text = "abcd"
	glyphs := []ShapeResultGlyph{
		{Glyph: 5, CharacterIndex: 0, Advance: 7},
		{Glyph: 6, CharacterIndex: 1, Advance: 4},
		{Glyph: 0, CharacterIndex: 1, Advance: 0},
		{Glyph: 7, CharacterIndex: 2, Advance: 22, xOffset: -1},
		{Glyph: 8, CharacterIndex: 3, Advance: 20, xOffset: -2},
	}
	s := harfBuzzShaper{text: text}
	var queue []reshapeQueueItem
	queued := false
	result := &ShapeResult{}
	s.extractShapeResults(&queue, &queued, reshapeQueueItem{kReshapeQueueRange, 0, 4}, FontDataForRangeSet{fontPath: "A1"}, glyphs, false, kIntermediate, result)

	if len(result.Runs) != 2 {
		t.Fatalf("%d runs, want 2: %+v", len(result.Runs), result.Runs)
	}
	// "a" alone; then "cd": c's offset has no kept glyph before it, d's
	// goes into c's advance.
	if got, want := advancesOf(result.Runs[1].Glyphs), []float64{20, 22}; !slices.Equal(got, want) {
		t.Errorf("advances of %q = %v, want %v", text[2:], got, want)
	}
	if got := result.Width; got != 7+22+20 {
		t.Errorf("width %v, want %v", got, 7+22+20)
	}
}

// A right-to-left shape carries no offsets: HarfBuzz puts a kerning offset
// on the later glyph of a pair in text order, whose partner is then after
// it on the line and in its own box more often than not, so paint finds
// the offset again.
func TestRightToLeftShapeCarriesNoOffsets(t *testing.T) {
	const path, text = "../../fonts/LiberationSerif-Regular.ttf", "水 ABCDEF"
	shape := horizontalGlyphShaper(32, nil).shape
	carried := func(rtl bool) (n int) {
		glyphs, ok := shape(path, text, rtl)
		if !ok {
			t.Fatalf("cannot shape with %s", path)
		}
		for _, g := range glyphs {
			if g.xOffset != 0 {
				n++
			}
		}
		return n
	}
	if carried(false) == 0 {
		t.Fatalf("%q carries no offset left to right: the test needs a text that does", text)
	}
	if n := carried(true); n != 0 {
		t.Errorf("%d glyphs carry an offset right to left, want none", n)
	}
}
