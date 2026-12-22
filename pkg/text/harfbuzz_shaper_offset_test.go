package text

import (
	"slices"
	"testing"

	"mazarin/textshape"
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

func TestPlacesSingleGlyphs(t *testing.T) {
	feature := func(tag string, value uint32) textshape.FontFeature {
		return textshape.FontFeature{Tag: [4]byte([]byte(tag)), Value: value}
	}
	for _, tc := range []struct {
		name     string
		features []textshape.FontFeature
		want     bool
	}{
		{"none", nil, false},
		{"kerning off", []textshape.FontFeature{feature("kern", 0)}, false},
		{"palt", []textshape.FontFeature{feature("smcp", 1), feature("palt", 1)}, true},
		{"halt off", []textshape.FontFeature{feature("halt", 0)}, false},
		{"palt on then off", []textshape.FontFeature{feature("palt", 1), feature("palt", 0)}, false},
		{"palt off, halt on", []textshape.FontFeature{feature("halt", 1), feature("palt", 0)}, true},
	} {
		if got := placesSingleGlyphs(tc.features); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
