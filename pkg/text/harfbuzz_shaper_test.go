package text

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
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

func (f *fakeFonts) shapeRange(text string, rtl bool) shapeRangeFunc {
	return func(font FontDataForRangeSet, start, end int) ([]ShapeResultGlyph, bool) {
		f.shaped = append(f.shaped, font.fontPath+":"+text[start:end])
		var glyphs []ShapeResultGlyph
		for i, c := range text[start:end] {
			g := ShapeResultGlyph{CharacterIndex: start + i, Advance: f.advance(font.fontPath)}
			if font.Contains(c) && strings.ContainsRune(f.coverage[font.fontPath], c) {
				g.Glyph = uint32(c)
			}
			glyphs = append(glyphs, g)
		}
		if rtl {
			for i, j := 0, len(glyphs)-1; i < j; i, j = i+1, j-1 {
				glyphs[i], glyphs[j] = glyphs[j], glyphs[i]
			}
		}
		return glyphs, rtl
	}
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
	result := &ShapeResult{}
	s := harfBuzzShaper{text: text, shapeRange: fonts.shapeRange(text, false)}
	s.shapeSegment(0, len(text), newFontFallbackIterator(listOf(simpleFontDataOf("A1"), simpleFontDataOf("B2"))), result)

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
	result := &ShapeResult{}
	s := harfBuzzShaper{text: text, shapeRange: fonts.shapeRange(text, false)}
	s.shapeSegment(0, len(text), newFontFallbackIterator(listOf(simpleFontDataOf("A1"), simpleFontDataOf("B2"), simpleFontDataOf("C3"))), result)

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
	result := &ShapeResult{}
	s := harfBuzzShaper{text: text, shapeRange: fonts.shapeRange(text, false)}
	s.shapeSegment(0, len(text), newFontFallbackIterator(listOf(simpleFontDataOf("A1"), simpleFontDataOf("B2"))), result)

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
	result := &ShapeResult{}
	s := harfBuzzShaper{text: text, shapeRange: fonts.shapeRange(text, false)}
	s.shapeSegment(0, len(text), newFontFallbackIterator(listOf(segmented, simpleFontDataOf("B2"))), result)

	want := []runSummary{{"B2", "a", 2}, {"A1", "&", 1}, {"B2", "b", 2}}
	if got := summarize(text, result); !reflect.DeepEqual(got, want) {
		t.Errorf("runs = %v, want %v", got, want)
	}
}

// A right-to-left stretch's glyphs come in descending cluster order; the
// text of a slice of them is read from the other end (ComputeSlice,
// harfbuzz_shaper.cc:360-407 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestShapeSegmentRightToLeft(t *testing.T) {
	fonts := &fakeFonts{coverage: map[string]string{"A1": "ab", "B2": "xy"}}
	const text = "axyb"
	result := &ShapeResult{}
	s := harfBuzzShaper{text: text, shapeRange: fonts.shapeRange(text, true)}
	s.shapeSegment(0, len(text), newFontFallbackIterator(listOf(simpleFontDataOf("A1"), simpleFontDataOf("B2"))), result)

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
	s := harfBuzzShaper{text: text}
	var queue []reshapeQueueItem
	queued := false
	result := &ShapeResult{}
	s.extractShapeResults(&queue, &queued, reshapeQueueItem{kReshapeQueueRange, 0, 3}, FontDataForRangeSet{fontPath: "A1"}, glyphs, false, kIntermediate, result)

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
	s := harfBuzzShaper{text: "1 ab cd"}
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

// A face with a unicode-range is shaped stretch by stretch, and HarfBuzz
// guesses each stretch's direction on its own. The glyphs of the whole
// range still come back with their clusters running one way, the way the
// returned flag says.
func TestShapeRangeWithStretchesOfBothDirections(t *testing.T) {
	// Upper case stands for a script HarfBuzz shapes right to left.
	shaper := glyphShaper{
		shape: func(_, text string, _ bool) ([]ShapeResultGlyph, bool) {
			glyphs := make([]ShapeResultGlyph, len(text))
			for i := range text {
				glyphs[i] = ShapeResultGlyph{Glyph: uint32(text[i]), CharacterIndex: i, Advance: 1}
			}
			if text == strings.ToUpper(text) {
				slices.Reverse(glyphs)
			}
			return glyphs, true
		},
		unopenedAdvance: func(string, rune) float64 { return 1 },
	}
	font := FontDataForRangeSet{fontPath: "f1", ranges: []css.UnicodeRange{{From: 'A', To: 'z'}}}
	for _, text := range []string{"ab-XY", "XY-ab", "ab-XY-cd"} {
		glyphs, backward := shapeRangeWith(text, false, shaper)(font, 0, len(text))
		var clusters []int
		for _, g := range glyphs {
			clusters = append(clusters, g.CharacterIndex)
		}
		if backward {
			slices.Reverse(clusters)
		}
		want := make([]int, len(text))
		for i := range want {
			want[i] = i
		}
		if !reflect.DeepEqual(clusters, want) {
			t.Errorf("%q: clusters in logical order = %v (backward %t), want %v", text, clusters, backward, want)
		}
	}
}
