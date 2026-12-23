package text

import (
	"reflect"
	"slices"
	"testing"

	"louis14/pkg/geometry"

	"github.com/go-text/typesetting/language"
)

// The advances and offsets of a ShapeResult are those HarfBuzz gives
// (ShapeResult::ComputeGlyphPositions, shape_result.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the glyphs that one font keeps
// have the advances and offsets they came with, also next to a glyph that
// goes on to the next font.
func TestExtractShapeResultsKeepsAdvancesAndOffsets(t *testing.T) {
	const text = "abcd"
	glyphs := []ShapeResultGlyph{
		{Glyph: 5, CharacterIndex: 0, Advance: 7},
		{Glyph: 6, CharacterIndex: 1, Advance: 4},
		{Glyph: 0, CharacterIndex: 1, Advance: 0},
		{Glyph: 7, CharacterIndex: 2, Advance: 22, OffsetX: -1},
		{Glyph: 8, CharacterIndex: 3, Advance: 20, OffsetX: -2},
	}
	want := slices.Clone(glyphs)
	queued := false
	result := newShapeResult(0, len(text), geometry.DirectionLTR)
	NewHarfBuzzShaper(text).extractShapeResults(&rangeContext{end: len(text)}, &queued, len(text), FontDataForRangeSet{fontPath: "A1"}, glyphs, language.Latin, canvasRotationRegular, kIntermediate, result)

	if len(result.Runs) != 2 {
		t.Fatalf("%d runs, want 2: %+v", len(result.Runs), result.Runs)
	}
	if got := result.Runs[0].Glyphs; !reflect.DeepEqual(got, want[:1]) {
		t.Errorf("glyphs of %q = %+v, want %+v", text[:1], got, want[:1])
	}
	if got := result.Runs[1].Glyphs; !reflect.DeepEqual(got, want[3:]) {
		t.Errorf("glyphs of %q = %+v, want %+v", text[2:], got, want[3:])
	}
	if got := result.Width; got != 7+22+20 {
		t.Errorf("width %v, want %v", got, 7+22+20)
	}
}

// HarfBuzz kerns text of a script that the font has no GPOS kerning for by
// the kern table, half of it as an x offset on the pair's later glyph. The
// offsets are kept in both directions.
func TestShapeRangeKeepsKerningOffsets(t *testing.T) {
	const text = "AVAVA"
	segments := []RunSegmenterRange{{End: len(text), Script: language.Han}}
	for _, direction := range []geometry.Direction{geometry.DirectionLTR, geometry.DirectionRTL} {
		result := NewHarfBuzzShaper(text).ShapeSegments(latinFont(), FontDescription{Size: testFontSize}, direction, 0, len(text), segments)
		if glyphs := visualGlyphs(result); !slices.ContainsFunc(glyphs, func(g testGlyph) bool { return g.offsetX != 0 }) {
			t.Errorf("direction %v: %q has no x offset: %+v", direction, text, glyphs)
		}
	}
}
