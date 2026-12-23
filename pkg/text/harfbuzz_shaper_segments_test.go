package text

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"

	"github.com/go-text/typesetting/language"

	"mazarin/textshape"
)

// The cases of this file that name no other source are those of
// platform/fonts/shaping/harfbuzz_shaper_test.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, with the offsets in characters.

// shapedRun is what RunInfoForTesting gives of a run.
type shapedRun struct {
	start, characters, glyphs int
	script                    language.Script
}

func shapedRuns(text string, r *ShapeResult) []shapedRun {
	var runs []shapedRun
	for _, run := range r.Runs {
		start := characterOffset(text, run.StartIndex)
		runs = append(runs, shapedRun{start, characterOffset(text, run.EndIndex()) - start, len(run.Glyphs), run.script})
	}
	return runs
}

// ResolveCandidateRuns*: a run of each script, the characters of no script
// with their neighbours.
func TestShaperResolveCandidateRuns(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		direction  geometry.Direction
		want       []shapedRun
	}{
		{"Latin", "ABC DEF.", geometry.DirectionLTR, []shapedRun{{0, 8, 8, language.Latin}}},
		{"LeadingCommon", "... test", geometry.DirectionLTR, []shapedRun{{0, 8, 8, language.Latin}}},
		{"ArabicThaiHanLatin", "\u0628\u064A\u0629\u0E20\u65E5b", geometry.DirectionLTR,
			[]shapedRun{{0, 3, 3, language.Arabic}, {3, 1, 1, language.Thai}, {4, 1, 1, language.Han}, {5, 1, 1, language.Latin}}},
		{"Arabic", "\u0628\u064A\u0629", geometry.DirectionRTL, []shapedRun{{0, 3, 3, language.Arabic}}},
	} {
		// Twice, as ResolveCandidateRunsArabicThaiHanLatinTwice.
		font, shaper := arabicFont(t), NewHarfBuzzShaper(tc.text)
		for range 2 {
			result := shaper.Shape(font, FontDescription{Size: testFontSize}, tc.direction, 0, len(tc.text))
			if got := shapedRuns(tc.text, result); !slices.Equal(got, tc.want) {
				t.Errorf("%s: runs %v, want %v", tc.name, got, tc.want)
			}
		}
	}
}

// ResolveCandidateRunsUnicodeVariants: a variation selector the font has
// not is drawn as a glyph without advance, in the run of its base.
func TestShaperResolveCandidateRunsUnicodeVariants(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		script     language.Script
	}{
		{"Standard Variants text style", "0\uFE0E", language.Common},
		{"Standard Variants emoji style", "\u203C\uFE0F", language.Common},
		{"Standard Variants of Ideograph", "\u4FAE\uFE00", language.Han},
		{"Ideographic Variants", "\u3402\U000E0100", language.Han},
		{"Not-defined Variants", "A\U000E01EF", language.Latin},
	} {
		r := shapeText(latinFont(), tc.text, geometry.DirectionLTR, 0, -1)
		if len(r.Runs) != 1 {
			t.Errorf("%s: %d runs, want 1", tc.name, len(r.Runs))
			continue
		}
		run := r.Runs[0]
		if run.StartIndex != 0 || run.script != tc.script {
			t.Errorf("%s: run starts at %d with script %v, want 0 and %v", tc.name, run.StartIndex, run.script, tc.script)
		}
		if n := len(run.Glyphs); n > 2 || n == 2 && run.Glyphs[1].Advance != 0 {
			t.Errorf("%s: glyphs %+v, want one with an advance", tc.name, run.Glyphs)
		}
	}
}

// ResolveCandidateRunsDevanagariCommon and …CommonLatinCommon.
func TestShaperResolveCandidateRunsDevanagari(t *testing.T) {
	for _, tc := range []struct {
		text    string
		maxRuns int
		latin   int // the first character of the Latin segment
	}{
		{"\u0915\u094D\u0930( )", 2, 6},
		{"\u0915\u094D\u0930 ab.", 3, 4},
	} {
		runs := shapedRuns(tc.text, shapeText(latinFont(), tc.text, geometry.DirectionLTR, 0, -1))
		if len(runs) == 0 || len(runs) > tc.maxRuns {
			t.Errorf("%q: runs %v, want 1 to %d", tc.text, runs, tc.maxRuns)
		}
		for _, run := range runs {
			want := language.Devanagari
			if run.start >= tc.latin {
				want = language.Latin
			}
			if run.script != want {
				t.Errorf("%q: run %v, want script %v", tc.text, run, want)
			}
		}
	}
}

// ShapeLatinSegment.
func TestShaperShapeLatinSegment(t *testing.T) {
	const text = "Hello World!"
	font := latinFont()
	total := 0.0
	for _, r := range [][2]int{{0, 6}, {6, 11}, {11, 12}} {
		start, end := r[0], r[1]
		got := shapeText(font, text, geometry.DirectionLTR, start, end)
		if want := []shapedRun{{start, end - start, end - start, language.Latin}}; !slices.Equal(shapedRuns(text, got), want) {
			t.Errorf("%d-%d: runs %v, want %v", start, end, shapedRuns(text, got), want)
		}
		if reference := shapeText(font, text[start:end], geometry.DirectionLTR, 0, -1); math.Abs(reference.Width-got.Width) > 1 {
			t.Errorf("%d-%d: width %v, want %v", start, end, got.Width, reference.Width)
		}
		total += got.Width
	}
	if combined := shapeText(font, text, geometry.DirectionLTR, 0, -1); math.Abs(combined.Width-total) > 1 {
		t.Errorf("the ranges are %v wide, the text %v", total, combined.Width)
	}
}

// ShapeArabicWithContext: letters shaped one by one join as in the text.
func TestShaperShapeArabicWithContext(t *testing.T) {
	font := arabicFont(t)
	const text = "\u0647\u064A"
	first := shapeText(font, text, geometry.DirectionRTL, 0, 1)
	second := shapeText(font, text, geometry.DirectionRTL, 1, 2)
	want := visualGlyphs(shapeText(font, text, geometry.DirectionRTL, 0, -1))
	if got := append(visualGlyphs(second), visualGlyphs(first)...); !reflect.DeepEqual(got, want) {
		t.Errorf("letters shaped one by one: glyphs %v, want %v", got, want)
	}
	if alone := visualGlyphs(shapeText(font, "\u064A", geometry.DirectionRTL, 0, -1)); reflect.DeepEqual(alone, visualGlyphs(second)) {
		t.Error("the second letter has the same glyph without the first: the font does not join them")
	}
}

// The five characters on each side of a range are its context, no matter how
// the text goes on (hb_buffer_t::CONTEXT_LENGTH). No Blink case.
func TestWithContext(t *testing.T) {
	const text = "ab\u00E9defg\u65E5ijklmno"
	for _, tc := range []struct {
		start, end int
		want       string
		offset     int
	}{
		{7, 8, "\u00E9defg\u65E5ijklm", 5},
		{0, 2, "ab\u00E9defg", 0},
		{12, 15, "\u65E5ijklmno", 5},
		{0, 15, text, 0},
	} {
		params, textStart := withContext(text, byteOffset(text, tc.start), byteOffset(text, tc.end))
		if params.Text != tc.want || params.ItemOffset != tc.offset || params.ItemLength != tc.end-tc.start {
			t.Errorf("%d-%d: item %d+%d of %q, want %d+%d of %q", tc.start, tc.end,
				params.ItemOffset, params.ItemLength, params.Text, tc.offset, tc.end-tc.start, tc.want)
		}
		if want := byteOffset(text, tc.start-tc.offset); textStart != want {
			t.Errorf("%d-%d: the context starts at %d, want %d", tc.start, tc.end, textStart, want)
		}
	}
}

// ShapeVerticalUpright, …UprightIdeograph and ShapeVerticalMixed: ranges
// copied together are as long as the whole.
func TestShaperShapeVertical(t *testing.T) {
	const mixed, ideographs = "\u65E5\u65E5\u65E5lllll", "\u65E5\u65E6\u65E0\u65D3\u65D0"
	for _, tc := range []struct {
		name, text  string
		orientation css.FontOrientation
		rotations   []canvasRotationInVertical
	}{
		{"Upright", mixed, css.FontOrientationVerticalUpright, []canvasRotationInVertical{canvasRotationUpright, canvasRotationUpright}},
		{"UprightIdeograph", ideographs, css.FontOrientationVerticalUpright, []canvasRotationInVertical{canvasRotationUpright}},
		{"Mixed", mixed, css.FontOrientationVerticalMixed, []canvasRotationInVertical{canvasRotationUpright, canvasRotationRegular}},
		{"Rotated", mixed, css.FontOrientationVerticalRotated, []canvasRotationInVertical{canvasRotationRegular, canvasRotationRegular}},
	} {
		description := FontDescription{Size: testFontSize, Orientation: tc.orientation}
		shaper, cut := NewHarfBuzzShaper(tc.text), byteOffset(tc.text, 3)
		result := shaper.Shape(latinFont(), description, geometry.DirectionLTR, 0, len(tc.text))
		var rotations []canvasRotationInVertical
		for _, run := range result.Runs {
			rotations = append(rotations, run.canvasRotation)
		}
		if !slices.Equal(rotations, tc.rotations) {
			t.Errorf("%s: canvas rotations %v, want %v", tc.name, rotations, tc.rotations)
		}
		composite := newShapeResult(0, 0, geometry.DirectionLTR)
		result.CopyRange(0, cut, composite)
		result.CopyRange(cut, len(tc.text), composite)
		if !nearlyEqual(composite.Width, result.Width) {
			t.Errorf("%s: the copied ranges are %v long, the whole %v", tc.name, composite.Width, result.Width)
		}
		shaped := newShapeResult(0, 0, geometry.DirectionLTR)
		for _, r := range [][2]int{{0, cut}, {cut, len(tc.text)}} {
			shaper.Shape(latinFont(), description, geometry.DirectionLTR, r[0], r[1]).CopyRange(r[0], r[1], shaped)
		}
		if math.Abs(shaped.Width-result.Width) > 0.1 {
			t.Errorf("%s: the shaped ranges are %v long, the whole %v", tc.name, shaped.Width, result.Width)
		}
	}
}

// MissingGlyph, and U+00AD, which has no glyph to show.
func TestShaperMissingGlyph(t *testing.T) {
	for _, text := range []string{"\uFFF0", "\uFFF0Hello", "\u00AD"} {
		r := shapeText(latinFont(), text, geometry.DirectionLTR, 0, -1)
		checkConsistency(t, r)
		if r.StartIndex() != 0 || r.EndIndex() != len(text) {
			t.Errorf("%q: result of %d-%d, want 0-%d", text, r.StartIndex(), r.EndIndex(), len(text))
		}
	}
}

// ZeroWidthSpace and UnorderedClusterIndex.
func TestShaperConsistentResults(t *testing.T) {
	for _, text := range []string{"\u200B\u200B\u0627\u0631\u062F\u0648\u200B\u200B", "\u1DDE\uA74A"} {
		for _, direction := range bothDirections {
			r := shapeText(arabicFont(t), text, direction, 0, -1)
			checkConsistency(t, r)
			if len(r.Runs) == 0 {
				t.Errorf("%q: no runs", text)
			}
		}
	}
}

// IdeographicSpace: it is in the font of the text around it.
func TestShaperIdeographicSpace(t *testing.T) {
	font := DefaultFontConfig().WithLocale("ja").NewFontForPath(bundled("LiberationSerif-Regular.ttf"))
	r := shapeText(font, "\u3001\u3000", geometry.DirectionLTR, 0, -1)
	if got := runFonts(r); len(got) != 1 {
		t.Errorf("run fonts %v, want one", got)
	}
}

// ShapeResultCopyRangeSegmentGlyphBoundingBox, of which louis14 has the
// width only.
func TestShaperCopyRangesHaveWidthOfWhole(t *testing.T) {
	const text = "THello worldL"
	for _, direction := range bothDirections {
		whole := shapeText(latinFont(), text, direction, 0, -1)
		composite := newShapeResult(0, 0, direction)
		whole.CopyRange(0, 6, composite)
		whole.CopyRange(6, len(text), composite)
		if whole.Width == 0 || !nearlyEqual(composite.Width, whole.Width) {
			t.Errorf("direction %v: width %v, want %v", direction, composite.Width, whole.Width)
		}
	}
}

// Text without a character after U+00FF is one Latin segment, whatever
// stands in it (HarfBuzzShaper::Shape, harfbuzz_shaper.cc:1091-1136 @
// feb46ee808abee961e9321277b70b55697d3f8ad); a range has the segments of the
// whole text up to its end. No Blink case.
func TestShaperSegments(t *testing.T) {
	const mixed = "ab \u65E5\u672C \u05D0"
	latin := RunSegmenterRange{Start: 0, End: 3, Script: language.Latin}
	han := RunSegmenterRange{Start: 3, End: 10, Script: language.Han}
	hebrew := RunSegmenterRange{Start: 10, End: 12, Script: language.Hebrew}
	for _, tc := range []struct {
		text       string
		start, end int
		want       []RunSegmenterRange
	}{
		{"12 \u00A9", 0, 5, []RunSegmenterRange{{Start: 0, End: 5, Script: language.Latin}}},
		{"12 \u00A9", 1, 2, []RunSegmenterRange{{Start: 1, End: 2, Script: language.Latin}}},
		{mixed, 0, len(mixed), []RunSegmenterRange{latin, han, hebrew}},
		{mixed, 1, 2, []RunSegmenterRange{latin}},
		{mixed, 3, 10, []RunSegmenterRange{latin, han}},
		{mixed, 9, 12, []RunSegmenterRange{latin, han, hebrew}},
	} {
		if got := NewHarfBuzzShaper(tc.text).segments(css.FontOrientationHorizontal, tc.start, tc.end); !slices.Equal(got, tc.want) {
			t.Errorf("%q %d-%d: segments %+v, want %+v", tc.text, tc.start, tc.end, got, tc.want)
		}
	}
}

// RangeContext::HarfBuzzDirection, and the direction of the script for the
// callers that know no bidi level. No Blink case.
func TestHarfBuzzDirection(t *testing.T) {
	for _, tc := range []struct {
		direction geometry.Direction
		ofScript  bool
		rotation  canvasRotationInVertical
		script    language.Script
		want      textshape.Direction
	}{
		{geometry.DirectionLTR, false, canvasRotationRegular, language.Arabic, textshape.LTR},
		{geometry.DirectionLTR, true, canvasRotationRegular, language.Arabic, textshape.RTL},
		{geometry.DirectionLTR, true, canvasRotationRegular, language.Latin, textshape.LTR},
		{geometry.DirectionRTL, false, canvasRotationRegular, language.Latin, textshape.RTL},
		{geometry.DirectionLTR, true, canvasRotationUpright, language.Arabic, textshape.TTB},
		{geometry.DirectionRTL, false, canvasRotationUpright, language.Latin, textshape.BTT},
	} {
		rc := &rangeContext{textDirection: tc.direction, directionOfScript: tc.ofScript}
		if got := rc.harfBuzzDirection(tc.rotation, tc.script); got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}

// In a text with a right-to-left run a left-to-right run is shaped from left
// to right whatever its script: here digits, whose script is that of the
// Hebrew before them. No Blink case.
func TestShapeDirectionRunsOfMixedText(t *testing.T) {
	const hebrew, digits = "\u05D0 ", "1(2)7"
	const text = hebrew + digits
	runs := []DirectionRun{{End: len(hebrew), RTL: true}, {Start: len(hebrew), End: len(text)}}
	got := latinFont().Shape(text, runs, testFontSize, nil).SubRange(len(hebrew), len(text))
	if want := shapeText(latinFont(), digits, geometry.DirectionLTR, 0, -1); !reflect.DeepEqual(visualGlyphs(got), visualGlyphs(want)) {
		t.Errorf("glyphs %v, want %v", visualGlyphs(got), visualGlyphs(want))
	}
}

// SplitUntilNextCaseChange. No Blink case.
func TestSplitUntilNextCaseChange(t *testing.T) {
	const text = "xxabCDe"
	queue := []reshapeQueueItem{{action: kReshapeQueueNextFont}}
	item := reshapeQueueItem{kReshapeQueueRange, 2, 5}
	if got := splitUntilNextCaseChange(text, &queue, &item); got != SmallCapsUppercaseNeeded {
		t.Errorf("behavior of %q is %v, want %v", "ab", got, SmallCapsUppercaseNeeded)
	}
	if want := (reshapeQueueItem{kReshapeQueueRange, 2, 2}); item != want {
		t.Errorf("item %+v, want %+v", item, want)
	}
	if want := []reshapeQueueItem{{kReshapeQueueRange, 4, 3}, {action: kReshapeQueueNextFont}}; !slices.Equal(queue, want) {
		t.Errorf("queue %+v, want %+v", queue, want)
	}

	item, queue = reshapeQueueItem{kReshapeQueueRange, 4, 2}, nil
	if got := splitUntilNextCaseChange(text, &queue, &item); got != SmallCapsSameCase {
		t.Errorf("behavior of %q is %v, want %v", "CD", got, SmallCapsSameCase)
	}
	if want := (reshapeQueueItem{kReshapeQueueRange, 4, 2}); item != want || len(queue) != 0 {
		t.Errorf("item %+v and queue %+v, want %+v and none", item, queue, want)
	}
}
