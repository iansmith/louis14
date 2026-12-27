package text

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"

	"github.com/go-text/typesetting/language"

	"mazarin/textshape"
)

// fakeFonts shapes one glyph per character: glyph 0 for a character that is
// not in the font's string, outside the face's unicode-range, or of a font
// it does not know; else the character's code. Every glyph advances by the
// number its font's name ends with.
type fakeFonts struct {
	coverage map[string]string
	// shaped lists each stretch handed to shapeRange, as "font:text".
	shaped []string
}

func (f *fakeFonts) advance(fontPath string) float64 { return float64(fontPath[len(fontPath)-1] - '0') }

func (f *fakeFonts) shapeRange(text string) shapeRangeFunc {
	return func(font FontDataForRangeSet, start, end int, direction textshape.Direction, _ language.Script, _ variationSelectorMode, _ []FontFeatureRange) []ShapeResultGlyph {
		f.shaped = append(f.shaped, font.fontPath+":"+text[start:end])
		var glyphs []ShapeResultGlyph
		for i, c := range text[start:end] {
			g := ShapeResultGlyph{CharacterIndex: start + i, Advance: f.advance(font.fontPath)}
			if font.Contains(c) && strings.ContainsRune(f.coverage[font.fontPath], c) {
				g.Glyph = uint32(c)
			}
			glyphs = append(glyphs, g)
		}
		if isBackward(direction) {
			slices.Reverse(glyphs)
		}
		return glyphs
	}
}

// shape shapes text, one segment, with the fonts of list in direction.
func (f *fakeFonts) shape(text string, list *FontFallbackList, direction geometry.Direction) *ShapeResult {
	result := newShapeResult(0, len(text), direction)
	rc := &rangeContext{font: &Font{fontFallbackList: list}, textDirection: direction, end: len(text), shapeRange: f.shapeRange(text)}
	NewHarfBuzzShaper(text).shapeSegment(rc, RunSegmenterRange{End: len(text), Script: language.Latin}, result)
	return result
}

// listOf is a FontFallbackList of the given fonts, with no family left to
// scan: system fallback follows.
func listOf(fonts ...*fontData) *FontFallbackList {
	return &FontFallbackList{fc: DefaultFontConfig(), fontList: fonts, familyIndex: kCAllFamiliesScanned}
}

type runSummary struct {
	font  string
	text  string
	width float64
}

func summarize(text string, r *ShapeResult) []runSummary {
	var out []runSummary
	for _, run := range r.Runs {
		out = append(out, runSummary{run.FontPath, text[run.StartIndex:run.EndIndex()], run.Width})
	}
	return out
}

// The stretches a font has no glyph for are shaped again with the next
// font, each run of the result in the font that shaped it, sorted by text
// offset; the width is the sum of the runs
// (HarfBuzzShaper::ShapeSegment and ExtractShapeResults,
// platform/fonts/shaping/harfbuzz_shaper.cc:982-1141, :627-787 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestShapeSegmentReshapesNotdefWithNextFont(t *testing.T) {
	fonts := &fakeFonts{coverage: map[string]string{"A1": "abc", "B2": "xyz"}}
	const text = "abxyc"
	result := fonts.shape(text, listOf(simpleFontDataOf("A1"), simpleFontDataOf("B2")), geometry.DirectionLTR)

	want := []runSummary{{"A1", "ab", 2}, {"B2", "xy", 4}, {"A1", "c", 1}}
	if got := summarize(text, result); !reflect.DeepEqual(got, want) {
		t.Errorf("runs = %v, want %v", got, want)
	}
	if result.Width != 7 {
		t.Errorf("Width = %v, want 7, the sum of the runs", result.Width)
	}
	if want := []string{"A1:abxyc", "B2:xy"}; !reflect.DeepEqual(fonts.shaped, want) {
		t.Errorf("shaped %v, want %v", fonts.shaped, want)
	}
}

// Every stretch left unshaped by one font is queued behind a single mark
// for the next font, so the next font shapes all of them before a third
// font is asked for (font_cycle_queued, QueueCharacters,
// harfbuzz_shaper.cc:450-469 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestShapeSegmentQueuesOneNextFontMarkPerPass(t *testing.T) {
	fonts := &fakeFonts{coverage: map[string]string{"A1": "a", "B2": "x", "C3": "m"}}
	const text = "xamax"
	result := fonts.shape(text, listOf(simpleFontDataOf("A1"), simpleFontDataOf("B2"), simpleFontDataOf("C3")), geometry.DirectionLTR)

	if want := []string{"A1:xamax", "B2:x", "B2:m", "B2:x", "C3:m"}; !reflect.DeepEqual(fonts.shaped, want) {
		t.Errorf("shaped %v, want %v", fonts.shaped, want)
	}
	want := []runSummary{{"B2", "x", 2}, {"A1", "a", 1}, {"C3", "m", 3}, {"A1", "a", 1}, {"B2", "x", 2}}
	if got := summarize(text, result); !reflect.DeepEqual(got, want) {
		t.Errorf("runs = %v, want %v", got, want)
	}
}

// What no font has a glyph for is committed as .notdef in the first font
// that was tried, once the iterator has nothing after it (kLast,
// harfbuzz_shaper.cc:1041-1043, :712-723; first_candidate_,
// font_fallback_iterator.cc:97-100, :159-164, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestShapeSegmentCommitsNotdefInFirstCandidate(t *testing.T) {
	fonts := &fakeFonts{coverage: map[string]string{"A1": "a", "B2": "b"}}
	// U+E000 is a private use character no bundled font has, so system
	// fallback finds nothing either.
	const text = "a\uE000b"
	result := fonts.shape(text, listOf(simpleFontDataOf("A1"), simpleFontDataOf("B2")), geometry.DirectionLTR)

	want := []runSummary{{"A1", "a", 1}, {"A1", "\uE000", 1}, {"B2", "b", 2}}
	if got := summarize(text, result); !reflect.DeepEqual(got, want) {
		t.Fatalf("runs = %v, want %v", got, want)
	}
	if g := result.Runs[1].Glyphs; len(g) != 1 || g[0].Glyph != 0 {
		t.Errorf("the unshaped character's glyphs = %+v, want one .notdef", g)
	}
}

// A face is used for the characters of its unicode-range only: the others
// are .notdef in it and fall through to the next font
// (FontFallbackIterator::Next, font_fallback_iterator.cc:198-229, and the
// range set passed to HarfBuzzShaper::ShapeRange, harfbuzz_shaper.cc:1117-1119,
// both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestShapeSegmentKeepsFaceToItsUnicodeRange(t *testing.T) {
	fonts := &fakeFonts{coverage: map[string]string{"A1": "a&b", "B2": "a&b"}}
	const text = "a&b"
	segmented := &fontData{segmented: true, faces: []FontDataForRangeSet{
		{fontPath: "A1", ranges: []css.UnicodeRange{{From: '&', To: '&'}}},
	}}
	result := fonts.shape(text, listOf(segmented, simpleFontDataOf("B2")), geometry.DirectionLTR)

	want := []runSummary{{"B2", "a", 2}, {"A1", "&", 1}, {"B2", "b", 2}}
	if got := summarize(text, result); !reflect.DeepEqual(got, want) {
		t.Errorf("runs = %v, want %v", got, want)
	}
}

// The stretches shapeRangeWith shapes one by one: a selector stays with the
// character before it, and a font without a unicode-range has one stretch.
func TestUnicodeRangeSpan(t *testing.T) {
	const text = "ABcdE\ufe0fFg\ufe0fH"
	upper := FontDataForRangeSet{fontPath: "A1", ranges: []css.UnicodeRange{{From: 'A', To: 'Z'}}}
	type span struct {
		end     int
		inRange bool
	}
	for _, tc := range []struct {
		name       string
		font       FontDataForRangeSet
		text       string
		start, end int
		want       []span
	}{
		// AB | cd | E VS16 F | g VS16 | H
		{"a font of A-Z", upper, text, 0, len(text), []span{{2, true}, {4, false}, {9, true}, {13, false}, {14, true}}},
		{"text[1:3]", upper, text, 1, 3, []span{{2, true}, {3, false}}},
		{"a font without a unicode-range", FontDataForRangeSet{fontPath: "A1"}, text, 1, 12, []span{{12, true}}},
		// A selector with no character before it is a character like any other.
		{"a selector first", upper, "\ufe0fAB", 0, 5, []span{{3, false}, {5, true}}},
		{"a byte that is not UTF-8", upper, "A\xffB", 0, 3, []span{{1, true}, {2, false}, {3, true}}},
		// Outside the contract, the end cuts VS16 after two of its bytes:
		// each is read as a character outside the range, and the spans
		// still stop at the end.
		{"an end inside a character", upper, "AB\ufe0f", 0, 4, []span{{2, true}, {4, false}}},
	} {
		var got []span
		for start := tc.start; start < tc.end; {
			var s span
			s.end, s.inRange = unicodeRangeSpan(tc.font, tc.text, start, tc.end)
			got, start = append(got, s), s.end
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: spans = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A right-to-left stretch's glyphs come in descending cluster order; the
// text of a slice of them is read from the other end (ComputeSlice,
// harfbuzz_shaper.cc:360-407 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestShapeSegmentRightToLeft(t *testing.T) {
	fonts := &fakeFonts{coverage: map[string]string{"A1": "ab", "B2": "xy"}}
	const text = "axyb"
	result := fonts.shape(text, listOf(simpleFontDataOf("A1"), simpleFontDataOf("B2")), geometry.DirectionRTL)

	want := []runSummary{{"A1", "a", 1}, {"B2", "xy", 4}, {"A1", "b", 1}}
	if got := summarize(text, result); !reflect.DeepEqual(got, want) {
		t.Errorf("runs = %v, want %v", got, want)
	}
	// Logical positions: a at 0, x at 1, y at 3, b at 5, end 6.
	if got, want := result.positionsForOffsets(len(text)), []float64{0, 1, 3, 5, 6}; !reflect.DeepEqual(got, want) {
		t.Errorf("positionsForOffsets = %v, want %v", got, want)
	}
}

// A cluster is .notdef when any of its glyphs is (harfbuzz_shaper.cc:732-738
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestExtractShapeResultsClusterWithOneNotdefGlyphIsNotdef(t *testing.T) {
	const text = "abc"
	glyphs := []ShapeResultGlyph{
		{Glyph: 5, CharacterIndex: 0, Advance: 1},
		{Glyph: 6, CharacterIndex: 1, Advance: 1},
		{Glyph: 0, CharacterIndex: 1, Advance: 1},
		{Glyph: 7, CharacterIndex: 2, Advance: 1},
	}
	rc := &rangeContext{end: len(text)}
	queued := false
	result := &ShapeResult{}
	stage := kIntermediate
	NewHarfBuzzShaper(text).extractShapeResults(rc, &queued, len(text), FontDataForRangeSet{fontPath: "A1"}, glyphs, language.Latin, canvasRotationRegular, &stage, result)
	queue := rc.reshapeQueue

	wantQueue := []reshapeQueueItem{{action: kReshapeQueueNextFont}, {kReshapeQueueRange, 1, 1}}
	if !reflect.DeepEqual(queue, wantQueue) {
		t.Errorf("queue = %+v, want %+v", queue, wantQueue)
	}
	if got, want := summarize(text, result), []runSummary{{"A1", "a", 1}, {"A1", "c", 1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("runs = %v, want %v", got, want)
	}
}

// The hint characters are those queued up to the next font mark; without a
// segmented font next, the first character with a script of its own ends
// the list (CollectFallbackHintChars, harfbuzz_shaper.cc:789-845 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCollectFallbackHintChars(t *testing.T) {
	s := NewHarfBuzzShaper("1 ab cd")
	queue := []reshapeQueueItem{{kReshapeQueueRange, 0, 4}, {action: kReshapeQueueNextFont}, {kReshapeQueueRange, 5, 2}}
	if got, ok := s.collectFallbackHintChars(queue, true, nil); !ok || string(got) != "1 ab" {
		t.Errorf("full hint list = %q, %v; want \"1 ab\", true", string(got), ok)
	}
	if got, ok := s.collectFallbackHintChars(queue, false, nil); !ok || string(got) != "1 a" {
		t.Errorf("short hint list = %q, %v; want \"1 a\", true", string(got), ok)
	}
	if _, ok := s.collectFallbackHintChars(nil, true, nil); ok {
		t.Error("an empty queue has hint characters")
	}
}

// A face with a unicode-range is shaped stretch by stretch, with .notdef
// glyphs for the characters between them. The glyphs of the whole range come
// back in the order of its direction.
func TestShapeRangeWithStretchesInOneDirection(t *testing.T) {
	shaper := glyphShaper{
		shapeItem: func(_ string, params textshape.ShapingParams) ([]ShapeResultGlyph, bool) {
			glyphs := make([]ShapeResultGlyph, params.ItemLength)
			for i := range glyphs {
				glyphs[i] = ShapeResultGlyph{Glyph: 1, CharacterIndex: params.ItemOffset + i, Advance: 1}
			}
			if isBackward(params.Direction) {
				slices.Reverse(glyphs)
			}
			return glyphs, true
		},
		unopenedAdvance: func(string, rune) float64 { return 1 },
	}
	font := FontDataForRangeSet{fontPath: "f1", ranges: []css.UnicodeRange{{From: 'A', To: 'z'}}}
	for _, text := range []string{"ab-XY", "--ab", "ab--XY-cd"} {
		for _, direction := range []textshape.Direction{textshape.LTR, textshape.RTL, textshape.TTB, textshape.BTT} {
			glyphs := shapeRangeWith(text, "en", nil, shaper, shaper, nil)(font, 0, len(text), direction, language.Latin, kUseSpecifiedVariationSelector, nil)
			if isBackward(direction) {
				slices.Reverse(glyphs)
			}
			for i, g := range glyphs {
				if g.CharacterIndex != i || (g.Glyph == 0) != (text[i] == '-') {
					t.Errorf("%q, direction %d: glyph %d in logical order is %+v", text, direction, i, g)
				}
			}
			if len(glyphs) != len(text) {
				t.Errorf("%q, direction %d: %d glyphs, want %d", text, direction, len(glyphs), len(text))
			}
		}
	}
}
