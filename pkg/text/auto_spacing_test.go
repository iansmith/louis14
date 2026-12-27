package text

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/ @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159) unless another commit
// is named.

func TestGetEastAsianSpacingType(t *testing.T) {
	for want, characters := range map[EastAsianSpacingType][]rune{
		EastAsianSpacingWide: {'国', 'あ', '한', 0x20000, 0x3013,
			// The first and the last of some of the ranges.
			0x02C7, 0x1100, 0x11FF, 0x3005, 0x3007, 0x3041, 0x3096, 0x30FC, 0x30FF, 0x4E00, 0xA48C, 0xAC00, 0xD7A3, 0x33479,
			0x1B155}, // KATAKANA LETTER SMALL KO, of Blink's sampling.
		EastAsianSpacingNarrow: {'A', 'z', '0', '1', 'א', 0x0301,
			0x00B5}, // MICRO SIGN, of Blink's sampling.
		EastAsianSpacingConditional: {'!', '#', '%', '&', ',', '.', ':', ';', '?', '@', '\\',
			0x11F43}, // KAWI DANDA, of Blink's sampling.
		EastAsianSpacingOther: {' ', '"', '\'', '*', '/', '(', '+', '$', 0x00B7, 0x2026, '。', '“', 0x30FB, 0xFFFC,
			0x3004, 0x3008, 0x3040, 0x3097, 0x3100, 0xA48D, 0xD7A4, 0x3347A, unicode.MaxRune,
			'Ａ', 0xFF76, // full and half width
			0x3030}, // WAVY DASH, of Blink's sampling.
	} {
		for _, c := range characters {
			if got := GetEastAsianSpacingType(c); got != want {
				t.Errorf("GetEastAsianSpacingType(%U) = %v, want %v", c, got, want)
			}
		}
	}
}

// TestGetEastAsianSpacingType_AllCharacters has the numbers of characters a
// separate program found by the rules of SetEastAsianSpacing
// (text/character_property_data_generator.cc:169-270) in the data files of
// Unicode 17.0.0. The check of MayNeedEastAsianSpacing is Blink's
// (text/character_test.cc:77-80 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestGetEastAsianSpacingType_AllCharacters(t *testing.T) {
	var counts [EastAsianSpacingWide + 1]int
	for c := rune(0); c <= unicode.MaxRune; c++ {
		spacingType := GetEastAsianSpacingType(c)
		counts[spacingType]++
		if spacingType == EastAsianSpacingWide && !MayNeedEastAsianSpacing(c) {
			t.Errorf("%U is wide, and MayNeedEastAsianSpacing is false", c)
		}
	}
	for spacingType, want := range map[EastAsianSpacingType]int{
		EastAsianSpacingNarrow: 24484, EastAsianSpacingConditional: 581, EastAsianSpacingWide: 124351,
	} {
		if counts[spacingType] != want {
			t.Errorf("%d characters of type %v, want %d", counts[spacingType], spacingType, want)
		}
	}
}

func TestMayNeedEastAsianSpacing(t *testing.T) {
	for c, want := range map[rune]bool{
		'a': false, 0x02C6: false, 0x02C7: true, 0x11FF: true, 0x1200: false, 0x200B: false,
		0x3004: false, 0x3005: true, '国': true, 0xFFFB: true, 0xFFFC: false, 0xFFFD: true, 0x20000: true,
	} {
		if got := MayNeedEastAsianSpacing(c); got != want {
			t.Errorf("MayNeedEastAsianSpacing(%U) = %v, want %v", c, got, want)
		}
	}
}

// TestSimpleFontData_TextAutoSpaceInlineSize: an eighth of the inline size of
// 水, and of the font size without that glyph
// (SimpleFontData::TextAutoSpaceInlineSize, fonts/simple_font_data.cc:476, and
// Font::TextAutoSpaceInlineSize, fonts/font.cc:358).
func TestSimpleFontData_TextAutoSpaceInlineSize(t *testing.T) {
	fr := NewFontRegistry()
	face := func(file string) string {
		return registerTestFace(t, fr, "LOU1519-"+file, file, fetchCSSValuesResource)
	}
	halfWidth, zeroWidth, without := face("IcTestHalfWidth.woff2"), face("IcTestZeroWidth.woff2"), face("ExTest.woff")
	config := configWithRegistry(fr)
	selector := NewCSSFontSelector(config)
	for _, tc := range []struct {
		name, path  string
		orientation css.FontOrientation
		want        float64
	}{
		{"half width", halfWidth, css.FontOrientationHorizontal, 1.25},
		{"half width, mixed", halfWidth, css.FontOrientationVerticalMixed, 1.25},
		{"half width, upright", halfWidth, css.FontOrientationVerticalUpright, 2.5},
		{"zero width", zeroWidth, css.FontOrientationHorizontal, 0},
		{"no glyph", without, css.FontOrientationHorizontal, 2.5},
		{"no glyph, upright", without, css.FontOrientationVerticalUpright, 2.5},
	} {
		if got := selector.simpleFontData(tc.path, 20, tc.orientation).TextAutoSpaceInlineSize(); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
		if got := config.NewFontForPath(tc.path).TextAutoSpaceInlineSize(FontDescription{Size: 20, Orientation: tc.orientation}); got != tc.want {
			t.Errorf("%s: the Font's is %v, want %v", tc.name, got, tc.want)
		}
	}
}

const ltr, rtl = geometry.DirectionLTR, geometry.DirectionRTL

func ahemFont() *Font {
	fc := DefaultFontConfig()
	return fc.NewFontForPath(fc.Ahem)
}

// ahemResult is the result of text at 10px, 10px for each character.
func ahemResult(text string, direction geometry.Direction) *ShapeResult {
	return NewHarfBuzzShaper(text).Shape(ahemFont(), FontDescription{Size: 10}, direction, 0, len(text))
}

// visualAdvances is the advances of visualGlyphs.
func visualAdvances(r ShapeResultSource) []float64 {
	var advances []float64
	for _, g := range visualGlyphs(r) {
		advances = append(advances, g.advance)
	}
	return advances
}

// checkPositions reports characters of text, all of r's, that do not start at
// want, and a width that is not the last of want.
func checkPositions(t *testing.T, name string, r *ShapeResult, text string, want ...float64) {
	t.Helper()
	var got []float64
	for i := range text {
		got = append(got, r.CachedPositionForOffset(i).Float64())
	}
	if got = append(got, r.Width); !slices.EqualFunc(got, want, nearlyEqual) {
		t.Errorf("%s: positions and width %v, want %v", name, got, want)
	}
	checkConsistency(t, r)
}

// checkFlags reports offsets of r that are not as wanted: want has those with
// an auto-spacing before them.
func checkFlags(t *testing.T, name string, r *ShapeResult, want ...int) {
	t.Helper()
	var before []int
	for offset := r.StartIndex() - 1; offset <= r.EndIndex()+1; offset++ {
		if r.HasAutoSpacingBefore(offset) {
			before = append(before, offset)
		}
		if r.HasAutoSpacingBefore(offset) != r.HasAutoSpacingAfter(offset-1) {
			t.Errorf("%s: HasAutoSpacingBefore(%d) is not HasAutoSpacingAfter(%d)", name, offset, offset-1)
		}
	}
	if !slices.Equal(before, want) {
		t.Errorf("%s: auto-spacing before %v, want %v", name, before, want)
	}
}

// TestApplyTextAutoSpacing: want has where each character starts, its right
// edge in a right-to-left result, and the width. The first case is
// InsertSpacing of third_party/blink/renderer/core/layout/inline/
// text_auto_space_test.cc:95 @ feb46ee808abee961e9321277b70b55697d3f8ad. Each
// text is split into runs where its script changes.
func TestApplyTextAutoSpacing(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		direction  geometry.Direction
		offsets    []OffsetWithSpacing
		want       []float64
	}{
		{"between runs", "AAAあああa", ltr, []OffsetWithSpacing{{3, 1.25}, {12, 1.25}}, []float64{0, 10, 20, 31.25, 41.25, 51.25, 62.5, 72.5}},
		{"different widths", "AAAあああa", ltr, []OffsetWithSpacing{{3, 1}, {12, 2}}, []float64{0, 10, 20, 31, 41, 51, 63, 73}},
		{"in one run", "国国国", ltr, []OffsetWithSpacing{{3, 1}, {6, 2}}, []float64{0, 11, 23, 33}},
		{"four bytes", "𠀀𠀀X𠀀", ltr, []OffsetWithSpacing{{8, 1}, {9, 2}}, []float64{0, 10, 21, 33, 43}},
		{"at the end", "国X", ltr, []OffsetWithSpacing{{3, 1}, {4, 2}}, []float64{0, 11, 23}},
		{"right to left, in one run", "国国国", rtl, []OffsetWithSpacing{{3, 1}, {6, 2}}, []float64{33, 23, 12, 33}},
		// At the end of a run Blink takes its visually last glyph, here the
		// first character's (fonts/shaping/shape_result.cc:1378-1381).
		{"right to left, between runs", "国国XX", rtl, []OffsetWithSpacing{{6, 1}}, []float64{41, 30, 20, 10, 41}},
		{"right to left, at the end", "国X", rtl, []OffsetWithSpacing{{4, 2}}, []float64{22, 12, 22}},
	} {
		r := ahemResult(tc.text, tc.direction)
		r.ApplyTextAutoSpacing(tc.offsets)
		checkPositions(t, tc.name, r, tc.text, tc.want...)
		var offsets []int
		for _, offset := range tc.offsets {
			offsets = append(offsets, offset.Offset)
		}
		checkFlags(t, tc.name, r, offsets...)
	}
}

// TestApplyTextAutoSpacing_OfRange: offsets are the text's, not the result's.
func TestApplyTextAutoSpacing_OfRange(t *testing.T) {
	for _, direction := range bothDirections {
		r := ahemResult("XX国国", direction).SubRange(1, 8)
		r.ApplyTextAutoSpacing([]OffsetWithSpacing{{2, 1}})
		checkFlags(t, fmt.Sprint(direction), r, 2)
		if r.Width != 31 {
			t.Errorf("direction %v: width %v, want 31", direction, r.Width)
		}
	}
}

// ligatureResult is a, a ligature of three characters, and b, 10px each.
func ligatureResult(direction geometry.Direction) *ShapeResult {
	return resultOfRun(ShapeResultRun{NumCharacters: 5, Glyphs: []ShapeResultGlyph{
		{Glyph: 1, CharacterIndex: 0, Advance: 10}, {Glyph: 2, CharacterIndex: 1, Advance: 10}, {Glyph: 3, CharacterIndex: 4, Advance: 10},
	}}, direction)
}

// TestApplyTextAutoSpacing_Ligature: an offset that a ligature covers is taken
// to its end (fonts/shaping/shape_result.cc:1348-1385).
func TestApplyTextAutoSpacing_Ligature(t *testing.T) {
	for _, offset := range []int{2, 3, 4} {
		for direction, want := range map[geometry.Direction][]float64{
			ltr: {10, 11, 10},
			// The glyph left of the ligature is b.
			rtl: {11, 10, 10},
		} {
			name := fmt.Sprintf("offset %d, direction %v", offset, direction)
			r := ligatureResult(direction)
			r.ApplyTextAutoSpacing([]OffsetWithSpacing{{offset, 1}})
			if got := visualAdvances(r); !slices.Equal(got, want) || r.Width != 31 {
				t.Errorf("%s: advances %v, width %v, want %v and 31", name, got, r.Width, want)
			}
			checkFlags(t, name, r, offset)
		}
	}

	// The font's own ligature, with an offset after it.
	r := shapeText(ligatureFont(), "ffi国", ltr, 0, -1)
	before := visualGlyphs(r)
	r.ApplyTextAutoSpacing([]OffsetWithSpacing{{3, 2}})
	after := visualGlyphs(r)
	if len(after) != 2 || !nearlyEqual(after[0].advance, before[0].advance+2) || after[1] != before[1] {
		t.Errorf("glyphs %v, want the first of %v wider by 2", after, before)
	}
}

// TestApplyTextAutoSpacing_NextOffsetInRunBefore: right to left, a run that got
// a spacing also gets that of an offset before it. Blink's offset less the
// run's start wraps around then (fonts/shaping/shape_result.cc:1395-1397), and
// Chrome 159 draws Aあ国1, in a font with all four, with the 国 wider and not
// the A.
func TestApplyTextAutoSpacing_NextOffsetInRunBefore(t *testing.T) {
	r := newShapeResult(0, 8, rtl)
	for _, run := range []ShapeResultRun{
		{NumCharacters: 1, Glyphs: []ShapeResultGlyph{{Glyph: 1, Advance: 10}}},
		{StartIndex: 1, NumCharacters: 3, Glyphs: []ShapeResultGlyph{{Glyph: 2, CharacterIndex: 1, Advance: 10}}},
		{StartIndex: 4, NumCharacters: 4, Glyphs: []ShapeResultGlyph{{Glyph: 4, CharacterIndex: 7, Advance: 10}, {Glyph: 3, CharacterIndex: 4, Advance: 10}}},
	} {
		run.RTL = true
		r.insertRun(run)
	}
	r.ApplyTextAutoSpacing([]OffsetWithSpacing{{1, 1}, {7, 2}})
	if got, want := visualAdvances(r), []float64{12, 11, 10, 10}; !slices.Equal(got, want) || r.Width != 43 {
		t.Errorf("advances %v, width %v, want %v and 43", got, r.Width, want)
	}
	checkFlags(t, "", r, 1, 7)

	// An offset at the start is ignored there too.
	r = ahemResult("国国", rtl)
	r.ApplyTextAutoSpacing([]OffsetWithSpacing{{0, 1}, {3, 2}})
	checkFlags(t, "at the start", r, 3)
}

// TestApplyTextAutoSpacing_AtStart: left to right the glyphs of the first
// character move, and it has no flag; right to left the offset is ignored
// (fonts/shaping/shape_result.cc:1297-1338).
func TestApplyTextAutoSpacing_AtStart(t *testing.T) {
	atStart := []OffsetWithSpacing{{0, 2}}
	for _, tc := range []struct {
		name      string
		direction geometry.Direction
		rotation  canvasRotationInVertical
		want      []testGlyph
	}{
		// SetOffsetAt drops the offset the glyph had. Chrome 159 draws the
		// first upright glyph from its horizontal origin then.
		{"horizontal", ltr, canvasRotationRegular, []testGlyph{{1, 10, 2, 0}, {2, 2, 2, 0}, {3, 10, 3, 0}}},
		{"upright", ltr, canvasRotationUpright, []testGlyph{{1, 10, 0, 2}, {2, 2, 0, 2}, {3, 10, 3, 0}}},
		{"right to left", rtl, canvasRotationRegular, []testGlyph{{3, 10, 3, 0}, {2, 0, 4, 0}, {1, 10, 5, 0}}},
	} {
		r := resultOfRun(ShapeResultRun{NumCharacters: 2, canvasRotation: tc.rotation, Glyphs: []ShapeResultGlyph{
			{Glyph: 1, CharacterIndex: 0, Advance: 10, OffsetX: 5},
			{Glyph: 2, CharacterIndex: 0, OffsetX: 4}, // a mark
			{Glyph: 3, CharacterIndex: 1, Advance: 10, OffsetX: 3},
		}}, tc.direction)
		r.ApplyTextAutoSpacing(atStart)
		if got := visualGlyphs(r); !slices.Equal(got, tc.want) {
			t.Errorf("%s: glyphs %v, want %v", tc.name, got, tc.want)
		}
		if got := r.HasVerticalOffsets(); got != tc.rotation.isUpright() {
			t.Errorf("%s: vertical offsets %v", tc.name, got)
		}
		checkFlags(t, tc.name, r)
		checkConsistency(t, r)
	}

	r := ahemResult("国X", ltr)
	r.ApplyTextAutoSpacing([]OffsetWithSpacing{{0, 2}, {3, 1}})
	checkPositions(t, "at the start and after", r, "国X", 0, 13, 23)
	checkFlags(t, "at the start and after", r, 3)
}

// TestAutoSpacing_Copies: the flags are in the position data, which no copy
// takes (the constructor, CopyRangeInternal and SubRange, fonts/shaping/
// shape_result.cc:550, :1921 and :2014). The wider glyphs are copied, and the
// result copied from stays as it is.
func TestAutoSpacing_Copies(t *testing.T) {
	r := ahemResult("国X国", ltr)
	r.ApplyTextAutoSpacing([]OffsetWithSpacing{{3, 1}, {4, 2}})
	target := CreateEmptyShapeResult(r)
	r.CopyRange(0, 7, target)
	for name, c := range map[string]*ShapeResult{
		"SubRange": r.SubRange(0, 7), "CopyRange": target, "CreateShapeResult": r.View().CreateShapeResult(),
	} {
		c.EnsurePositionData()
		checkPositions(t, name, c, "国X国", 0, 11, 23, 33)
		checkFlags(t, name, c)
		c.ApplyTextAutoSpacing([]OffsetWithSpacing{{7, 4}})
		checkFlags(t, name+", spaced", c, 7)
	}
	checkPositions(t, "the original", r, "国X国", 0, 11, 23, 33)
	checkFlags(t, "the original", r, 3, 4)
}

// TestAutoSpacing_FlagsStay: computing the positions again leaves the flags
// (ShapeResultCharacterData::SetCachedData, fonts/shaping/shape_result.h:88).
func TestAutoSpacing_FlagsStay(t *testing.T) {
	r := ahemResult("国X国", ltr)
	r.ApplyTextAutoSpacing([]OffsetWithSpacing{{3, 1}})
	r.EnsurePositionData()
	r.ApplyTextAutoSpacing([]OffsetWithSpacing{{4, 2}})
	checkPositions(t, "twice", r, "国X国", 0, 11, 23, 33)
	checkFlags(t, "twice", r, 3, 4)
}

func TestUnapplyAutoSpacing(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		direction  geometry.Direction
		offset     OffsetWithSpacing
		start      int
		want       []float64 // the advances
	}{
		{"Latin", "AAAあああa", ltr, OffsetWithSpacing{3, 1.25}, 0, []float64{10, 10, 10}},
		{"from inside", "AAAあああa", ltr, OffsetWithSpacing{12, 1.25}, 6, []float64{10, 10}},
		{"right to left, between runs", "国国XX", rtl, OffsetWithSpacing{6, 1}, 0, []float64{10, 10}},
		// The spacing is in the glyph left of the break, and is taken from the
		// visually last one (fonts/shaping/shape_result.cc:1421-1433), which
		// gives the 75px and 115px lines of TestShapeLine_AutoSpacing.
		{"right to left, in a run", "国国国", rtl, OffsetWithSpacing{6, 1}, 0, []float64{10, 9}},
	} {
		r := ahemResult(tc.text, tc.direction)
		r.ApplyTextAutoSpacing([]OffsetWithSpacing{tc.offset})
		width := r.Width
		got := r.UnapplyAutoSpacing(tc.offset.Spacing, tc.start, tc.offset.Offset)
		advances := visualAdvances(got)
		if !slices.EqualFunc(advances, tc.want, nearlyEqual) || got.StartIndex() != tc.start || got.EndIndex() != tc.offset.Offset {
			t.Errorf("%s: advances %v of %d-%d, want %v of %d-%d", tc.name, advances, got.StartIndex(), got.EndIndex(), tc.want, tc.start, tc.offset.Offset)
		}
		checkConsistency(t, got)
		checkFlags(t, tc.name, r, tc.offset.Offset)
		if r.Width != width {
			t.Errorf("%s: the result is %v wide, and was %v", tc.name, r.Width, width)
		}
	}
}

// TestAdjustOffsetForAutoSpacing: the offset moves over its cluster, whole, if
// that fits without the spacing after it (fonts/shaping/
// shape_result.cc:1437-1475).
func TestAdjustOffsetForAutoSpacing(t *testing.T) {
	for _, tc := range []struct {
		name, text               string
		direction                geometry.Direction
		spaced, offset, position int
		want                     int
	}{
		{"fits", "国国X", ltr, 6, 3, 20, 6},
		{"does not fit", "国国X", ltr, 6, 3, 19, 3},
		{"four bytes", "𠀀𠀀X", ltr, 8, 4, 20, 8},
		{"with a mark", "国国\u0301X", ltr, 8, 3, 20, 8},
		{"fits at the end", "国X", ltr, 4, 3, 20, 4},
		{"does not fit at the end", "国X", ltr, 4, 3, 19, 3},
		// The third 国 is at 10 to 20, and does not fit after 20. Blink reads
		// the fourth character from the left, at 30; see the function.
		{"right to left", "国国国X", rtl, 9, 6, 20, 9},
		// It has no position for one after the last.
		{"right to left, at the end", "国X", rtl, 4, 3, 12, 3},
		{"right to left, two UTF-16 units", "𠀀𠀀𠀀X", rtl, 12, 8, 20, 8},
	} {
		r := ahemResult(tc.text, tc.direction)
		r.ApplyTextAutoSpacing([]OffsetWithSpacing{{tc.spaced, 1}})
		if got := r.AdjustOffsetForAutoSpacing(tc.text, 1, tc.offset, layoutunit.FromFloat64Ceil(float64(tc.position))); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

// autoSpacedBreaker is a breaker, at every cluster, of text in Ahem 40px with
// 5px between ideographs and Latin letters. As Blink's LineBreaker::ShapeText,
// its shape function adds no auto-spacing.
func autoSpacedBreaker(text string, direction geometry.Direction) *ShapingLineBreaker {
	font, description := ahemFont(), FontDescription{Size: 40}
	shaper := NewHarfBuzzShaper(text)
	shape := func(start, end int, _ ShapeOptions) *ShapeResult {
		return shaper.Shape(font, description, direction, start, end)
	}
	var offsets []OffsetWithSpacing
	last := rune(0)
	for i, c := range text {
		if unicode.Is(unicode.Mn, c) {
			continue
		}
		if last != 0 && (last == 'X') != (c == 'X') {
			offsets = append(offsets, OffsetWithSpacing{i, 5})
		}
		last = c
	}
	result := shape(0, len(text), ShapeOptions{})
	if len(offsets) > 0 {
		result.ApplyTextAutoSpacing(offsets)
	}
	return NewShapingLineBreaker(result, NewLazyLineBreakIterator(text, "en-US", LineBreakBreakCharacter), nil, font, description, shape)
}

// TestShapeLine_AutoSpacing: a line that ends at an auto-spacing ends without
// it, and has the character before it if that fits so
// (fonts/shaping/shaping_line_breaker.cc:337-343 and :605-615).
//
// The lines are those of Chrome 159 at line-break: anywhere, each its number
// of characters and its width; the right-to-left ones under unicode-bidi:
// bidi-override. Chrome lets lines of the latter overflow, and takes the
// spacing from the wrong glyph (AdjustOffsetForAutoSpacing and
// UnapplyAutoSpacing have the reasons).
func TestShapeLine_AutoSpacing(t *testing.T) {
	type lines map[int]string // by available width
	oneUnit := lines{40: "1:40 1:40 1:40 1:40 1:40 1:40", 80: "2:80 2:80 1:40 1:40", 85: "2:80 2:80 2:85", 120: "3:120 2:85 1:40", 130: "3:120 3:130", 160: "4:160 2:85", 205: "5:205 1:40", 250: "6:250"}
	oneUnitRTL := lines{40: "1:45 1:40 2:75 1:40 1:40", 80: "1:45 3:115 1:40 1:40", 85: "2:85 3:120 1:40", 125: "4:160 2:85", 165: "5:205 1:40", 250: "6:250"}
	for _, tc := range []struct {
		text      string
		direction geometry.Direction
		lines     lines
	}{
		{"国国国国X国", ltr, oneUnit},
		{"𠀀𠀀𠀀𠀀X𠀀", ltr, oneUnit},
		{"XXXX国X", ltr, oneUnit},
		{"国国国国\u0301X国", ltr, lines{40: "1:40 1:40 1:40 2:40 1:40 1:40", 80: "2:80 3:80 1:40 1:40", 85: "2:80 3:80 2:85", 120: "3:120 3:85 1:40", 130: "3:120 4:130", 160: "5:160 2:85", 205: "6:205 1:40", 250: "7:250"}},
		{"国国国国X国", rtl, oneUnitRTL},
		{"XXXX国X", rtl, oneUnitRTL},
		{"𠀀𠀀𠀀𠀀X𠀀", rtl, lines{40: "1:45 1:40 1:40 2:80 1:40", 80: "1:45 2:80 2:80 1:40", 85: "2:85 3:120 1:40", 125: "3:125 3:125", 165: "5:205 1:40", 250: "6:250"}},
		{"国国国国\u0301X国", rtl, lines{40: "1:45 1:40 1:40 3:80 1:40", 80: "1:45 2:80 3:80 1:40", 85: "2:85 4:120 1:40", 125: "3:125 4:125", 165: "6:205 1:40", 250: "7:250"}},
		{"国\u0301国\u0301国\u0301国\u0301X国", rtl, lines{40: "2:45 2:40 2:40 3:80 1:40", 80: "2:45 4:80 3:80 1:40", 85: "4:85 5:120 1:40", 125: "6:125 4:125", 165: "9:205 1:40", 250: "10:250"}},
		{"XX国国国国国国", rtl, lines{40: "1:45 1:35 1:40 1:40 1:40 1:40 1:40 1:40", 80: "1:45 2:80 2:80 2:80 1:40", 85: "2:80 2:80 2:80 2:80", 120: "2:80 3:120 3:120", 125: "3:125 3:120 2:80", 160: "3:125 4:160 1:40", 165: "4:165 4:160", 205: "5:205 3:120", 245: "6:245 2:80", 285: "7:285 1:40"}},
		{"𠀀𠀀𠀀𠀀𠀀𠀀", rtl, lines{40: "1:40 1:40 1:40 1:40 1:40 1:40", 80: "2:80 2:80 2:80", 120: "3:120 3:120", 160: "4:160 2:80", 200: "5:200 1:40"}},
		{"XX𠀀𠀀𠀀𠀀X𠀀", rtl, lines{40: "1:45 1:35 1:45 1:40 1:40 2:80 1:40", 80: "1:45 1:35 1:45 2:80 2:80 1:40", 85: "2:80 2:85 3:120 1:40", 125: "2:80 3:125 3:125", 130: "3:130 4:160 1:40", 170: "4:170 4:165", 210: "5:210 3:125", 250: "7:290 1:40"}},
	} {
		for available, want := range tc.lines {
			breaker := autoSpacedBreaker(tc.text, tc.direction)
			var got []string
			for start := 0; start < len(tc.text); {
				breaker.SetLineStart(start)
				var result ShapingLineBreakerResult
				line := breaker.ShapeLine(start, layoutunit.FromFloat64Ceil(float64(available)), &result)
				if line.StartIndex() != start || line.EndIndex() != result.BreakOffset {
					t.Errorf("%s, direction %v, %dpx: line %d-%d, want %d-%d", tc.text, tc.direction, available, line.StartIndex(), line.EndIndex(), start, result.BreakOffset)
				}
				got = append(got, fmt.Sprintf("%d:%v", utf8.RuneCountInString(tc.text[start:result.BreakOffset]), line.Width()))
				start = result.BreakOffset
			}
			if got := strings.Join(got, " "); got != want {
				t.Errorf("%s, direction %v, %dpx: lines %s, want %s", tc.text, tc.direction, available, got, want)
			}
		}
	}
}

// TestShapeLine_AutoSpacingBeforeLineStart: the safe offset before the last
// character can be before a line start that was not shaped again. The line has
// its own text only; Blink has DCHECKs there
// (fonts/shaping/shaping_line_breaker.cc:609-611 and :620-625).
func TestShapeLine_AutoSpacingBeforeLineStart(t *testing.T) {
	const text = "XX国国"
	result := resultOfRun(ShapeResultRun{NumCharacters: len(text), Glyphs: []ShapeResultGlyph{
		{Glyph: 1, CharacterIndex: 0, Advance: 40}, {Glyph: 2, CharacterIndex: 1, Advance: 40, unsafeToBreakBefore: true},
		{Glyph: 3, CharacterIndex: 2, Advance: 40}, {Glyph: 4, CharacterIndex: 5, Advance: 40},
	}}, ltr)
	result.ApplyTextAutoSpacing([]OffsetWithSpacing{{2, 5}})
	breaker := NewShapingLineBreaker(result, NewLazyLineBreakIterator(text, "en-US", LineBreakBreakCharacter), nil, ahemFont(), FontDescription{Size: 40}, nil)
	var out ShapingLineBreakerResult
	line := breaker.ShapeLine(1, layoutunit.FromFloat64Ceil(45), &out)
	if out.BreakOffset != 2 || line.StartIndex() != 1 || line.EndIndex() != 2 || line.Width() != 40 {
		t.Errorf("break %d, line %d-%d of width %v, want 2, 1-2 and 40", out.BreakOffset, line.StartIndex(), line.EndIndex(), line.Width())
	}
}
