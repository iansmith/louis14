package text

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// The cases of this file that name no other source are those of
// platform/fonts/shaping/shape_result_test.cc and harfbuzz_shaper_test.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. Their offsets count UTF-16 code
// units, which here are the text's characters; byteOffset turns them into
// the byte offsets of louis14.

var bothDirections = []geometry.Direction{geometry.DirectionLTR, geometry.DirectionRTL}

var allOrientations = []css.FontOrientation{
	css.FontOrientationHorizontal, css.FontOrientationVerticalRotated,
	css.FontOrientationVerticalMixed, css.FontOrientationVerticalUpright,
}

const testFontSize = 16

// byteOffset is the byte offset of text's n-th character.
func byteOffset(text string, n int) int { return runeIndexToByteOffsets(text)[n] }

// characterOffset is byteOffset's inverse, -1 for an offset inside a
// character.
func characterOffset(text string, offset int) int {
	return slices.Index(runeIndexToByteOffsets(text), offset)
}

func latinFont() *Font {
	return DefaultFontConfig().NewFontForPath(bundled("LiberationSerif-Regular.ttf"))
}

// ligatureFont has the ligatures "ff" and "ffi".
func ligatureFont() *Font {
	return DefaultFontConfig().NewFontForPath(bundled("NotoSerif-Regular.ttf"))
}

func arabicFont(t *testing.T) *Font {
	t.Helper()
	return wptFont(t, "LOU1303-Arabic", "Scheherazade-Regular.woff")
}

// wptFont is the font of a file of the WPT fonts directory.
func wptFont(t *testing.T, family, file string) *Font {
	t.Helper()
	return registeredFont(t, family, file, func(url string) ([]byte, error) {
		return os.ReadFile("../visualtest/testdata/wpt-css3/fonts/" + url)
	})
}

// registeredFont is the font of an @font-face face of the file fetch reads.
func registeredFont(t *testing.T, family, file string, fetch func(url string) ([]byte, error)) *Font {
	t.Helper()
	fr := NewFontRegistry()
	return configWithRegistry(fr).NewFontForPath(registerTestFace(t, fr, family, file, fetch))
}

// shapeText shapes the characters start to end of text; all with end < 0.
func shapeText(font *Font, text string, direction geometry.Direction, start, end int) *ShapeResult {
	if end < 0 {
		end = len([]rune(text))
	}
	return NewHarfBuzzShaper(text).Shape(font, FontDescription{Size: testFontSize}, direction, byteOffset(text, start), byteOffset(text, end))
}

type testGlyph struct {
	glyph                     uint32
	advance, offsetX, offsetY float64
}

func testGlyphOf(g ShapeResultGlyph) testGlyph {
	return testGlyph{g.Glyph, g.Advance, g.OffsetX, g.OffsetY}
}

// visualGlyphs is the glyphs of a result or a view from left to right.
func visualGlyphs(r ShapeResultSource) []testGlyph {
	var glyphs []testGlyph
	for i := range r.numParts() {
		for _, g := range r.part(i).glyphs {
			glyphs = append(glyphs, testGlyphOf(g))
		}
	}
	return glyphs
}

// checkConsistency is ShapeResult::CheckConsistency (shape_result.cc:2062 @
// feb46ee808abee961e9321277b70b55697d3f8ad), plus the order of the glyphs.
func checkConsistency(t *testing.T, r *ShapeResult) {
	t.Helper()
	if len(r.Runs) == 0 {
		if r.NumCharacters() != 0 || r.NumGlyphs() != 0 {
			t.Errorf("no runs, but %d characters and %d glyphs", r.NumCharacters(), r.NumGlyphs())
		}
		return
	}
	last, width := r.StartIndex(), 0.0
	for i := range r.Runs {
		run := &r.Runs[i]
		if run.StartIndex < last {
			t.Errorf("run %d starts at %d, before the end %d of the run before", i, run.StartIndex, last)
		}
		last = run.EndIndex()
		width += run.Width
		if got := sumAdvances(run.Glyphs); !nearlyEqual(got, run.Width) {
			t.Errorf("run %d: width %v, want the glyphs' %v", i, run.Width, got)
		}
		glyphs := slices.Clone(run.Glyphs)
		if run.RTL {
			slices.Reverse(glyphs)
		}
		if !slices.IsSortedFunc(glyphs, func(a, b ShapeResultGlyph) int { return a.CharacterIndex - b.CharacterIndex }) {
			t.Errorf("run %d: the character indexes of %+v are not in order", i, run.Glyphs)
		}
		for _, g := range glyphs {
			if g.CharacterIndex < run.StartIndex || g.CharacterIndex >= run.EndIndex() {
				t.Errorf("run %d: glyph of character %d outside %d-%d", i, g.CharacterIndex, run.StartIndex, run.EndIndex())
			}
		}
	}
	if last > r.EndIndex() {
		t.Errorf("the runs end at %d, after the result's end %d", last, r.EndIndex())
	}
	if !nearlyEqual(width, r.Width) {
		t.Errorf("width %v, want the runs' %v", r.Width, width)
	}
}

func nearlyEqual(a, b float64) bool { return a-b < 1e-6 && b-a < 1e-6 }

// checkCopyOf reports a result that is not the characters start to end of
// text's result whole.
func checkCopyOf(t *testing.T, got, whole *ShapeResult, start, end int) {
	t.Helper()
	checkConsistency(t, got)
	if got.NumCharacters() != end-start || got.Direction() != whole.Direction() {
		t.Errorf("%d-%d: %d characters, direction %v, want %d and %v", start, end, got.NumCharacters(), got.Direction(), end-start, whole.Direction())
	}
	var want []testGlyph
	for i := range whole.Runs {
		for _, g := range whole.visualRun(i).Glyphs {
			if g.CharacterIndex >= start && g.CharacterIndex < end {
				want = append(want, testGlyphOf(g))
			}
		}
	}
	if glyphs := visualGlyphs(got); !reflect.DeepEqual(glyphs, want) {
		t.Errorf("%d-%d: glyphs %v, want %v", start, end, glyphs, want)
	}
}

// composed is a result with the runs of the whole results of texts one after
// the other. CopyRange would merge them.
func composed(font *Font, direction geometry.Direction, texts ...string) *ShapeResult {
	result := newShapeResult(0, 0, direction)
	for _, text := range texts {
		part := shapeText(font, text, direction, 0, -1)
		for i := range part.Runs {
			run, _ := part.Runs[i].createSubRun(part.Runs[i].StartIndex, part.Runs[i].EndIndex(), result.EndIndex())
			result.Runs = append(result.Runs, run)
		}
		result.Width += part.Width
		result.numCharacters += part.numCharacters
		result.hasVerticalOffsets = result.hasVerticalOffsets || part.hasVerticalOffsets
	}
	return result
}

// ShapeResultTest.CopyRange*: CopyRanges gives each range what SubRange
// gives, in results of one run and of several, whether or not the ranges
// touch.
func TestShapeResultCopyRanges(t *testing.T) {
	const latin = "Testing ShapeResultIterator::CopyRange"
	const arabic = "\u0628\u064A\u0629\u0628\u064A\u0629\u0628\u064A\u0629\u0628\u064A\u0629\u0628\u064A\u0629"
	type ranges [][2]int
	latinRanges := ranges{{0, 10}, {10, 20}, {20, 30}, {30, 38}}
	arabicRanges := ranges{{0, 4}, {4, 7}, {7, 10}, {10, 15}}
	arab := arabicFont(t)
	for _, tc := range []struct {
		name   string
		text   string
		result *ShapeResult
		runs   int
		ranges ranges
	}{
		{"CopyRangeLatin", latin, shapeText(latinFont(), latin, geometry.DirectionLTR, 0, -1), 1, latinRanges},
		{"CopyRangeLatinMultiRun", latin, composed(latinFont(), geometry.DirectionLTR, "Testing ShapeR", "esultIterator", "::CopyRange"), 3, latinRanges},
		{"CopyRangeLatinMultiRunWithHoles", latin, composed(latinFont(), geometry.DirectionLTR, "Testing ShapeR", "esultIterator", "::CopyRange"), 3, ranges{{4, 17}, {20, 23}, {25, 31}}},
		{"CopyRangeArabic", arabic, shapeText(arab, arabic, geometry.DirectionRTL, 0, -1), 1, arabicRanges},
		{"CopyRangeArabicMultiRun", arabic, composed(arab, geometry.DirectionRTL, arabic[:4], arabic[4:18], arabic[18:]), 3, arabicRanges},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkConsistency(t, tc.result)
			if got := len(tc.result.Runs); got != tc.runs {
				t.Errorf("%d runs, want %d", got, tc.runs)
			}
			if tc.result.NumCharacters() != len(tc.text) {
				t.Fatalf("%d characters, want %d", tc.result.NumCharacters(), len(tc.text))
			}
			var shapeRanges []ShapeRange
			for _, r := range tc.ranges {
				shapeRanges = append(shapeRanges, ShapeRange{byteOffset(tc.text, r[0]), byteOffset(tc.text, r[1]), newShapeResult(0, 0, tc.result.Direction())})
			}
			tc.result.CopyRanges(shapeRanges)
			for _, r := range shapeRanges {
				checkCopyOf(t, r.Target, tc.result, r.Start, r.End)
				sub := tc.result.SubRange(r.Start, r.End)
				checkCopyOf(t, sub, tc.result, r.Start, r.End)
				if !reflect.DeepEqual(r.Target, sub) {
					t.Errorf("%d-%d: CopyRanges gives %+v, SubRange %+v", r.Start, r.End, r.Target, sub)
				}
			}
		})
	}
}

// CopyAdjustedOffset gives the result of the same characters at another place
// in the text, and leaves the result it copies as it was.
func TestShapeResultCopyAdjustedOffset(t *testing.T) {
	arab := arabicFont(t)
	for _, tc := range copyRangeTexts {
		whole := shapeText(arab, tc.text, tc.direction, 0, -1)
		for _, start := range []int{0, 3, 7} {
			moved := whole.CopyAdjustedOffset(start)
			if moved.StartIndex() != start || moved.EndIndex() != start+len(tc.text) {
				t.Errorf("%q moved to %d: characters %d to %d", tc.text, start, moved.StartIndex(), moved.EndIndex())
			}
			if len(moved.Runs) == 0 || moved.Runs[0].StartIndex != start || !reflect.DeepEqual(moved.Runs[0].Glyphs, copyGlyphs(whole.Runs[0].Glyphs, start)) {
				t.Errorf("%q moved to %d: runs %+v", tc.text, start, moved.Runs)
			}
			if back := moved.CopyAdjustedOffset(0); !reflect.DeepEqual(back, whole) {
				t.Errorf("%q moved to %d and back: %+v, want %+v", tc.text, start, back, whole)
			}
		}
	}
}

// TestShapeResultCopyMappedOffsets: taking the bidi controls out of the result of
// a text that has them leaves the shapes the letters have beside them. A mark
// after a control, which HarfBuzz puts in one cluster with it, stays.
func TestShapeResultCopyMappedOffsets(t *testing.T) {
	arab := arabicFont(t)
	without := strings.NewReplacer("\u202A", "", "\u202B", "", "\u202C", "", "\u2066", "", "\u2069", "").Replace
	for _, tc := range []struct {
		text      string
		direction geometry.Direction
		starts    []int // of the clusters, in logical order
	}{
		{"A\u202AB\u202CC", geometry.DirectionLTR, []int{0, 1, 2}},
		{"\u202AAB\u202C", geometry.DirectionLTR, []int{0, 1}},
		{"A\u2066\u0301B", geometry.DirectionLTR, []int{0, 1, 3}},
		{"\u0648\u202B\u0628\u202C\u062A", geometry.DirectionRTL, []int{0, 2, 4}},
		{"\u65E5\u2066Hello\u2069\u65E5", geometry.DirectionLTR, []int{0, 3, 4, 5, 6, 7, 8}},
	} {
		whole := shapeText(arab, tc.text, tc.direction, 0, -1)
		mapped := whole.CopyMappedOffsets(func(offset int) int { return len(without(tc.text[:offset])) })
		checkConsistency(t, mapped)
		if want := len(without(tc.text)); mapped.StartIndex() != 0 || mapped.EndIndex() != want || !nearlyEqual(mapped.Width, whole.Width) {
			t.Errorf("%q: characters %d to %d, %v wide, want 0 to %d, %v wide",
				tc.text, mapped.StartIndex(), mapped.EndIndex(), mapped.Width, want, whole.Width)
		}
		end := 0
		for _, run := range mapped.Runs {
			if run.StartIndex != end {
				t.Errorf("%q: a run from %d, want %d", tc.text, run.StartIndex, end)
			}
			end = run.EndIndex()
		}
		var starts []int
		for _, cluster := range mapped.Clusters() {
			starts = append(starts, cluster.Start)
		}
		if end != mapped.EndIndex() || !slices.Equal(starts, tc.starts) {
			t.Errorf("%q: runs to %d with clusters at %v, want to %d at %v", tc.text, end, starts, mapped.EndIndex(), tc.starts)
		}
	}
}

// copyRangeTexts are ShapeResultCopyRangeTest's texts, with the number of
// runs of each.
var copyRangeTexts = []struct {
	text      string
	direction geometry.Direction
	runs      int
}{
	{"ABC", geometry.DirectionLTR, 1},
	{"\u0648\u0644\u064A", geometry.DirectionRTL, 1},
	{"\u65E5Hello\u65E5\u65E5", geometry.DirectionLTR, 3},
	{"\u0648\u0644\u064A AB \u0628\u062A", geometry.DirectionRTL, 3},
}

// ShapeResultCopyRangeTest.Split: a result cut anywhere and copied together
// again is the result. The number of runs is not in Blink's test: a run cut in
// two is joined, except in a right-to-left result of several runs
// (copyRangeFrom).
func TestShapeResultCopyRangeSplit(t *testing.T) {
	arab := arabicFont(t)
	for _, tc := range copyRangeTexts {
		result := shapeText(arab, tc.text, tc.direction, 0, -1)
		checkConsistency(t, result)
		length := len([]rune(tc.text))
		for cut := 1; cut < length; cut++ {
			at := byteOffset(tc.text, cut)
			whole := newShapeResult(0, 0, tc.direction)
			result.CopyRange(0, at, whole)
			checkCopyOf(t, whole, result, 0, at)
			result.CopyRange(at, len(tc.text), whole)
			checkCopyOf(t, whole, result, 0, len(tc.text))
			want := len(result.Runs)
			atRunStart := slices.ContainsFunc(result.Runs, func(run ShapeResultRun) bool { return run.StartIndex == at })
			if result.isRTL() && want > 1 && !atRunStart {
				want++
			}
			if got := len(whole.Runs); got != want {
				t.Errorf("%+q cut at %d: %d runs, want %d", tc.text, cut, got, want)
			}
		}
	}
}

// ShapeResultCopyRangeTest.ShapeRange: the same for ranges of a text shaped
// one by one.
func TestShapeResultCopyRangeOfShapedRanges(t *testing.T) {
	arab := arabicFont(t)
	for _, tc := range copyRangeTexts {
		result := shapeText(arab, tc.text, tc.direction, 0, -1)
		if len(result.Runs) != tc.runs {
			t.Errorf("%+q: %d runs, want %d: %+v", tc.text, len(result.Runs), tc.runs, result.Runs)
		}
		length := len([]rune(tc.text))
		for cut := 1; cut < length; cut++ {
			at := byteOffset(tc.text, cut)
			first := shapeText(arab, tc.text, tc.direction, 0, cut)
			second := shapeText(arab, tc.text, tc.direction, cut, length)
			if first.StartIndex() != 0 || first.EndIndex() != at || second.StartIndex() != at || second.EndIndex() != len(tc.text) {
				t.Errorf("%+q cut at %d: %d-%d and %d-%d", tc.text, cut, first.StartIndex(), first.EndIndex(), second.StartIndex(), second.EndIndex())
			}
			whole := newShapeResult(0, 0, tc.direction)
			first.CopyRange(0, at, whole)
			second.CopyRange(at, len(tc.text), whole)
			checkConsistency(t, whole)
			if whole.NumCharacters() != len(tc.text) || !nearlyEqual(whole.Width, first.Width+second.Width) {
				t.Errorf("%+q cut at %d: %d characters and width %v, want %d and %v", tc.text, cut, whole.NumCharacters(), whole.Width, len(tc.text), first.Width+second.Width)
			}
		}
	}
}

// ShapeResultCopyRangeIntoLatin, IntoArabicThaiHanLatin, AcrossRuns and
// ContextMultiRuns, and SubRange.
func TestShapeResultCopyRange(t *testing.T) {
	const mixed = "\u0628\u064A\u0629\u0E20\u65E5\u62E5b"
	for _, tc := range []struct {
		name, text string
		direction  geometry.Direction
		ranges     [][2]int
	}{
		{"IntoLatin", "Testing ShapeResult::createSubRun", geometry.DirectionLTR, [][2]int{{0, 10}, {10, 20}, {20, 33}}},
		{"IntoArabicThaiHanLatin", mixed, geometry.DirectionLTR, [][2]int{{0, 4}, {4, 6}, {6, 7}}},
		{"AcrossRuns", "\u65E5Hello\u65E5\u65E5", geometry.DirectionLTR, [][2]int{{5, 7}}},
		{"AcrossRunsRTL", "\u65E5Hello\u65E5\u65E5", geometry.DirectionRTL, [][2]int{{5, 7}}},
		{"ContextMultiRuns", "Hello\u65E5\u65E5\u65E5\u65E5", geometry.DirectionLTR, [][2]int{{2, 4}, {5, 9}}},
		{"ContextMultiRunsRTL", "Hello\u65E5\u65E5\u65E5\u65E5", geometry.DirectionRTL, [][2]int{{2, 4}, {5, 9}}},
		{"SubRange", "Hello world", geometry.DirectionRTL, [][2]int{{4, 7}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := shapeText(latinFont(), tc.text, tc.direction, 0, -1)
			for _, r := range tc.ranges {
				start, end := byteOffset(tc.text, r[0]), byteOffset(tc.text, r[1])
				sub := result.SubRange(start, end)
				checkCopyOf(t, sub, result, start, end)
				if sub.StartIndex() != start || sub.EndIndex() != end {
					t.Errorf("SubRange(%d, %d) is %d-%d", start, end, sub.StartIndex(), sub.EndIndex())
				}
			}
		})
	}
}

// GlyphDataRangeTest: the glyphs of a range of characters.
func TestFindGlyphDataRange(t *testing.T) {
	glyphs := func(indexes ...int) (glyphs []ShapeResultGlyph) {
		for _, index := range indexes {
			glyphs = append(glyphs, ShapeResultGlyph{Glyph: 1, CharacterIndex: index})
		}
		return glyphs
	}
	arabic := glyphs(6, 3, 3, 3, 0, 0, 0)
	hebrew := shapeText(latinFont(), "\u05E9\u05B0", geometry.DirectionRTL, 0, -1).Runs
	if len(hebrew) != 1 || len(hebrew[0].Glyphs) != 2 {
		t.Fatalf("test premise: a letter and a point are 2 glyphs of one run, got %+v", hebrew)
	}
	for _, tc := range []struct {
		name           string
		glyphs         []ShapeResultGlyph
		rtl            bool
		start, end     int
		wantFrom, want int
	}{
		{"Arabic", arabic, true, 0, 1, 4, 7},
		{"Arabic", arabic, true, 2, 5, 1, 4},
		{"Arabic", arabic, true, 4, 7, 0, 1},
		{"Hebrew", hebrew[0].Glyphs, true, 0, 2, 0, 2},
		{"Latin", glyphs(0, 1, 1, 3), false, 1, 3, 1, 3},
		{"Latin", glyphs(0, 1, 1, 3), false, 2, 3, 3, 3},
	} {
		if got, want := findGlyphDataRange(tc.glyphs, tc.rtl, tc.start, tc.end), tc.glyphs[tc.wantFrom:tc.want]; !slices.Equal(got, want) {
			t.Errorf("%s %d-%d: %+v, want %+v", tc.name, tc.start, tc.end, got, want)
		}
	}
}

// checkSafeToBreak compares the offsets it is safe to break at from each
// offset on, and back from it, with those wanted.
func checkSafeToBreak(t *testing.T, name, text string, result *ShapeResult, next, previous []int) {
	t.Helper()
	result.EnsurePositionData()
	for n, want := range next {
		offset := byteOffset(text, n)
		if got := characterOffset(text, result.NextSafeToBreakOffset(offset)); got != want {
			t.Errorf("%s: NextSafeToBreakOffset(%d) = %d, want %d", name, n, got, want)
		}
		if got := characterOffset(text, result.CachedNextSafeToBreakOffset(offset)); got != want {
			t.Errorf("%s: CachedNextSafeToBreakOffset(%d) = %d, want %d", name, n, got, want)
		}
	}
	for n, want := range previous {
		offset := byteOffset(text, n)
		if got := characterOffset(text, result.PreviousSafeToBreakOffset(offset)); got != want {
			t.Errorf("%s: PreviousSafeToBreakOffset(%d) = %d, want %d", name, n, got, want)
		}
		if got := characterOffset(text, result.CachedPreviousSafeToBreakOffset(offset)); got != want {
			t.Errorf("%s: CachedPreviousSafeToBreakOffset(%d) = %d, want %d", name, n, got, want)
		}
	}
}

// A result without runs, that of a character whose glyph belongs to a ligature
// that begins in the item before, ends at a safe offset whatever its direction.
func TestCachedPreviousSafeToBreakOffset_ResultWithoutRuns(t *testing.T) {
	const lamAlef = "لا"
	for _, tc := range []struct {
		name, text string
		font       *Font
		direction  geometry.Direction
	}{
		{"right to left", lamAlef, naskhFont(t), geometry.DirectionRTL},
		{"left to right", "ffi", ligatureFont(), geometry.DirectionLTR},
	} {
		whole := shapeText(tc.font, tc.text, tc.direction, 0, -1)
		second := byteOffset(tc.text, 1)
		result := whole.SubRange(second, len(tc.text))
		if len(result.Runs) != 0 {
			t.Fatalf("%s: test premise: the second character of %q has no glyph", tc.name, tc.text)
		}
		result.EnsurePositionData()
		if got := result.CachedPreviousSafeToBreakOffset(len(tc.text)); got != len(tc.text) {
			t.Errorf("%s: the safe offset at the end, %d, is %d", tc.name, len(tc.text), got)
		}
	}
}

// SafeToBreakLatinCommonLigatures, SafeToBreakPreviousLatinCommonLigatures,
// SafeToBreakU0635 and SafeToBreakArabicCommonLigatures; the first two also in
// a result copied together from two halves.
func TestShapeResultSafeToBreak(t *testing.T) {
	const ligatures = "ffi ff"
	next, previous := []int{0, 3, 3, 3, 4, 6, 6}, []int{0, 0, 0, 3, 4, 4, 6}
	result := shapeText(ligatureFont(), ligatures, geometry.DirectionLTR, 0, -1)
	if result.NumGlyphs() != 3 {
		t.Fatalf("test premise: %q is 3 glyphs, got %+v", ligatures, result.Runs)
	}
	checkSafeToBreak(t, "ligatures", ligatures, result, next, previous)
	copied := newShapeResult(0, 0, geometry.DirectionLTR)
	result.CopyRange(0, 3, copied)
	result.CopyRange(3, 6, copied)
	checkSafeToBreak(t, "copied ligatures", ligatures, copied, next, previous)

	const sads = "\u0635\u0635\u0635\u0635\u0635"
	checkSafeToBreak(t, "U+0635", sads, shapeText(arabicFont(t), sads, geometry.DirectionRTL, 0, -1), []int{0, 5, 5, 5, 5, 5}, []int{0, 0, 0, 0, 0, 5})

	const arabic = "\u0643\u0633\u0631 \u0627\u0644\u0627\u062E\u062A\u0628\u0627\u0631"
	checkSafeToBreak(t, "Arabic", arabic, shapeText(arabicFont(t), arabic, geometry.DirectionRTL, 0, -1),
		[]int{0, 3, 3, 3, 4, 5, 7, 7, 11, 11, 11, 11, 12}, []int{0, 0, 0, 3, 4, 5, 5, 7, 7, 7, 7, 11, 12})
}

// missingRunResult is CreateMissingRunResult: characters 6 and 7 of a result
// of characters 2 to 9 have no run.
func missingRunResult(direction geometry.Direction) *ShapeResult {
	result := newShapeResult(2, 8, direction)
	for _, r := range []struct {
		start, num int
		safe       []int // offsets of the run
	}{{2, 1, []int{0}}, {3, 3, []int{0, 1}}, {8, 2, []int{0}}} {
		run := ShapeResultRun{FontPath: "font", StartIndex: r.start, NumCharacters: r.num, RTL: direction == geometry.DirectionRTL, Width: float64(r.num)}
		for i := range r.num {
			run.Glyphs = append(run.Glyphs, ShapeResultGlyph{Glyph: 1, CharacterIndex: r.start + i, Advance: 1, unsafeToBreakBefore: !slices.Contains(r.safe, i)})
		}
		if run.RTL {
			slices.Reverse(run.Glyphs)
		}
		result.Runs = append(result.Runs, run)
		result.Width += run.Width
	}
	return result
}

// SafeToBreakMissingRun, CopyRangeMissingRun and ShapeResultViewMissingRun:
// characters without a run count.
func TestShapeResultMissingRun(t *testing.T) {
	for _, direction := range bothDirections {
		result := missingRunResult(direction)
		checkConsistency(t, result)
		if result.StartIndex() != 2 || result.EndIndex() != 10 {
			t.Errorf("result %d-%d, want 2-10", result.StartIndex(), result.EndIndex())
		}
		for i, want := range []int{2, 3, 4, 6, 8, 8, 8, 10} {
			if got := result.NextSafeToBreakOffset(2 + i); got != want {
				t.Errorf("%v: NextSafeToBreakOffset(%d) = %d, want %d", direction, 2+i, got, want)
			}
		}
		for i, want := range []int{2, 3, 4, 4, 6, 6, 8, 8} {
			if got := result.PreviousSafeToBreakOffset(2 + i); got != want {
				t.Errorf("%v: PreviousSafeToBreakOffset(%d) = %d, want %d", direction, 2+i, got, want)
			}
		}
		for _, r := range [][2]int{{5, 9}, {5, 7}, {7, 9}} {
			sub := result.SubRange(r[0], r[1])
			view := NewShapeResultView(ShapeResultViewSegment{result, r[0], r[1]})
			for name, got := range map[string][3]int{
				"SubRange": {sub.StartIndex(), sub.EndIndex(), sub.NumCharacters()},
				"view":     {view.StartIndex(), view.EndIndex(), view.NumCharacters()},
			} {
				if want := [3]int{r[0], r[1], r[1] - r[0]}; got != want {
					t.Errorf("%v: %s %v: start, end and characters %v, want %v", direction, name, r, got, want)
				}
			}
		}
	}
}

// CopyRangeNoRuns.
func TestShapeResultCopyRangeNoRuns(t *testing.T) {
	for _, direction := range bothDirections {
		result := newShapeResult(0, 2, direction)
		target := newShapeResult(0, 0, direction)
		result.CopyRanges([]ShapeRange{{0, 1, target}})
		for i, got := range []*ShapeResult{result.SubRange(0, 1), result.SubRange(1, 2), target} {
			start := i % 2
			if got.StartIndex() != start || got.EndIndex() != start+1 || got.NumCharacters() != 1 {
				t.Errorf("%v: %d-%d, %d characters, want %d-%d, 1", direction, got.StartIndex(), got.EndIndex(), got.NumCharacters(), start, start+1)
			}
		}
	}
}

// IsStartSafeToBreakData.
func TestShapeResultIsStartSafeToBreak(t *testing.T) {
	font := latinFont()
	for _, tc := range []struct {
		text       string
		start, end int
		want       bool
	}{
		{"XX", 0, 2, true},
		{"XX", 1, 2, true},  // no kerning between them
		{"AV", 1, 2, false}, // kerned
		{" \u06D7", 1, 2, false},
		{" \u06D7.", 1, 3, false},
	} {
		for _, direction := range bothDirections {
			result := shapeText(font, tc.text, direction, 0, -1).SubRange(byteOffset(tc.text, tc.start), byteOffset(tc.text, tc.end))
			if got := result.IsStartSafeToBreak(); got != tc.want {
				t.Errorf("%+q %d-%d %v: IsStartSafeToBreak = %v, want %v", tc.text, tc.start, tc.end, direction, got, tc.want)
			}
		}
	}
}

// AddUnsafeToBreakLtr, AddUnsafeToBreakRtl and AddUnsafeToBreakRange.
func TestShapeResultAddUnsafeToBreak(t *testing.T) {
	for _, tc := range []struct {
		text      string
		direction geometry.Direction
		start     int
		offsets   []int
	}{
		{"ABC\u3042DEFG", geometry.DirectionLTR, 0, []int{2, 5}},
		{"\u05D0\u05D1\u05D2\u05D3\u05D4\u05D5", geometry.DirectionRTL, 0, []int{2, 5}},
		{"0ABC\u3042DEFG", geometry.DirectionLTR, 1, []int{2, 5, 7}},
	} {
		result := shapeText(latinFont(), tc.text, tc.direction, tc.start, -1)
		var offsets []int
		for _, n := range tc.offsets {
			offset := byteOffset(tc.text, n)
			offsets = append(offsets, offset)
			if got := result.NextSafeToBreakOffset(offset); got != offset {
				t.Errorf("%+q: test premise: it is safe to break at %d, the next is %d", tc.text, offset, got)
			}
		}
		result.AddUnsafeToBreak(offsets)
		result.EnsurePositionData()
		for _, offset := range offsets {
			if got := result.NextSafeToBreakOffset(offset); got <= offset {
				t.Errorf("%+q: NextSafeToBreakOffset(%d) = %d, want a later one", tc.text, offset, got)
			}
			if got := result.CachedNextSafeToBreakOffset(offset); got <= offset {
				t.Errorf("%+q: CachedNextSafeToBreakOffset(%d) = %d, want a later one", tc.text, offset, got)
			}
		}
	}
}

// CachedOffsetPositionMapping*: the position of an offset leads back to the
// offset, in results of one font, of several, and of both directions.
func TestShapeResultCachedOffsetPositionMapping(t *testing.T) {
	arab := arabicFont(t)
	for _, tc := range []struct {
		text      string
		direction geometry.Direction
	}{
		{"Hello World!", geometry.DirectionLTR},
		{"XXXXXXXXXXXX", geometry.DirectionLTR},
		{"\u0628\u064A\u0629", geometry.DirectionRTL},
		{"\u0628\u064A\u0629\u0E20\u65E5b", geometry.DirectionLTR},
	} {
		result := shapeText(arab, tc.text, tc.direction, 0, -1)
		result.EnsurePositionData()
		for n := range len([]rune(tc.text)) + 1 {
			offset := byteOffset(tc.text, n)
			position := result.CachedPositionForOffset(offset)
			if got := result.CachedOffsetForPosition(position); got != offset {
				t.Errorf("%+q: offset %d is at %v, which is that of %d", tc.text, offset, position, got)
			}
		}
	}

	// Every boundary between equal letters is safe to break, and the
	// positions go up.
	const letters = "XXXXXXXXXXXX"
	result := shapeText(latinFont(), letters, geometry.DirectionLTR, 0, -1)
	result.EnsurePositionData()
	for i := range len(letters) {
		if next, previous := result.CachedNextSafeToBreakOffset(i), result.CachedPreviousSafeToBreakOffset(i); next != i || previous != i {
			t.Errorf("the safe offsets of %d are %d and %d", i, next, previous)
		}
		if a, b := result.CachedPositionForOffset(i), result.CachedPositionForOffset(i+1); !a.Less(b) {
			t.Errorf("offset %d is at %v, the next one at %v", i, a, b)
		}
	}
}

// CachedPositionForOffsetLigatureNotMonospace: the offsets inside a cluster
// have the cluster's position.
func TestShapeResultCachedPositionForOffsetLigature(t *testing.T) {
	result := shapeText(ligatureFont(), "ffi", geometry.DirectionLTR, 0, -1)
	result.EnsurePositionData()
	for offset := range 3 {
		if got := result.CachedPositionForOffset(offset); got.Float64() != 0 {
			t.Errorf("offset %d is at %v, want 0", offset, got)
		}
	}
	if got := result.CachedPositionForOffset(3); got.Float64() <= 0 {
		t.Errorf("the end is at %v, want it after the ligature", got)
	}
	for offset := 1; offset < 3; offset++ {
		if got := result.CachedNextSafeToBreakOffset(offset); got != 3 {
			t.Errorf("CachedNextSafeToBreakOffset(%d) = %d, want 3", offset, got)
		}
	}
}

// CaretPositionForOffset: the end of the glyphs before the offset, and inside
// a ligature the ligature's advance shared out evenly among its graphemes.
func TestShapeResultCaretPositionForOffset(t *testing.T) {
	const ligature = "e\u0301ffix" // a cluster of two characters, "ffi", "x"
	for _, direction := range bothDirections {
		text := ligature
		if direction == geometry.DirectionRTL {
			text = "xiffe\u0301" // HarfBuzz forms Latin ligatures from left to right
		}
		result := shapeText(ligatureFont(), text, direction, 0, -1)
		ends := GraphemeClusterEnds(text)
		clusters := result.Clusters()
		if len(clusters) != 3 {
			t.Fatalf("test premise: %v has %d clusters, want 3", direction, len(clusters))
		}
		// The three letters of the ligature are clusters of one byte each.
		want := map[int]float64{len(text): result.Width}
		before := 0.0
		for _, c := range clusters {
			for i := c.Start; i < c.End; i++ {
				want[i] = before
				if text[c.Start:c.End] != "e\u0301" {
					want[i] += c.Advance * float64(i-c.Start) / 3
				}
			}
			before += c.Advance
		}
		for offset, x := range want {
			if direction == geometry.DirectionRTL {
				x = result.Width - x
			}
			if got := result.CaretPositionForOffset(offset, ends); !nearlyEqual(got, x) {
				t.Errorf("%v: offset %d is at %v, want %v", direction, offset, got, x)
			}
		}
	}
}

// CaretPositionForOffset walks the runs of the result, and takes the offsets
// of its text also when the result does not start with it.
func TestShapeResultCaretPositionForOffsetRuns(t *testing.T) {
	for _, tc := range []struct {
		direction geometry.Direction
		want      []float64
	}{
		{geometry.DirectionLTR, []float64{0, 1, 3, 7, 15}},
		{geometry.DirectionRTL, []float64{15, 14, 12, 8, 0}},
	} {
		result := advancesResult(tc.direction, "first", 3, 1, 2)
		advancesResult(tc.direction, "second", 5, 4, 8).CopyRange(5, 7, result)
		if len(result.Runs) != 2 {
			t.Fatalf("test premise: the result has %d runs, want 2", len(result.Runs))
		}
		for i, want := range tc.want {
			if got := result.CaretPositionForOffset(3+i, GraphemeClusterEnds("1234567")); got != want {
				t.Errorf("%v: offset %d is at %v, want %v", tc.direction, 3+i, got, want)
			}
		}
	}
}

// CachedWidth takes the offsets of the text, also in a result that does not
// start with it (ShapeResult::CachedWidth, shape_result.h:180-184).
func TestShapeResultCachedWidth(t *testing.T) {
	const text = "Hello world"
	for _, direction := range bothDirections {
		whole := shapeText(latinFont(), text, direction, 0, -1)
		part := whole.SubRange(4, 11)
		part.EnsurePositionData()
		var want float64
		if len(whole.Runs) != 1 {
			t.Fatalf("%d runs, want 1", len(whole.Runs))
		}
		for _, g := range whole.Runs[0].Glyphs {
			if g.CharacterIndex >= 5 && g.CharacterIndex < 8 {
				want += g.Advance
			}
		}
		if got := part.CachedWidth(5, 8).Float64(); got < want-1.0/32 || got > want+1.0/32 {
			t.Errorf("%v: CachedWidth(5, 8) = %v, want %v", direction, got, want)
		}
	}
}

// A copy or a view of a result with vertical offsets has them
// (has_vertical_offsets_).
func TestShapeResultCopyKeepsVerticalOffsets(t *testing.T) {
	const text = "\u05E9\u05B0"
	result := shapeText(latinFont(), text, geometry.DirectionRTL, 0, -1)
	result.hasVerticalOffsets = true
	copied := newShapeResult(0, 0, geometry.DirectionRTL)
	result.CopyRange(0, len(text), copied)
	if !copied.HasVerticalOffsets() || !NewShapeResultView(ShapeResultViewSegment{result, 0, len(text)}).HasVerticalOffsets() {
		t.Error("a copy or a view of a result with vertical offsets has none")
	}
}

// The width is that of the positions, also when the advances of a run add up
// to less than zero (ComputePositionData, shape_result.cc:2294 @
// feb46ee808abee961e9321277b70b55697d3f8ad, sets width_). No Blink case.
func TestShapeResultEnsurePositionDataSetsWidth(t *testing.T) {
	result := newShapeResult(0, 2, geometry.DirectionLTR)
	for i, advance := range []float64{10, -2} {
		result.insertRun(ShapeResultRun{StartIndex: i, NumCharacters: 1, Glyphs: []ShapeResultGlyph{{Glyph: 1, CharacterIndex: i, Advance: advance}}})
	}
	result.EnsurePositionData()
	if result.Width != 8 {
		t.Errorf("width %v, want 8", result.Width)
	}
}

// Text copied to a result that has position data gets its own. No Blink case.
func TestShapeResultCopyRangeAfterPositionData(t *testing.T) {
	const text = "Hello world"
	for _, direction := range bothDirections {
		whole := shapeText(latinFont(), text, direction, 0, -1)
		target := newShapeResult(0, 0, direction)
		whole.CopyRange(0, 5, target)
		target.EnsurePositionData()
		whole.CopyRange(5, len(text), target)
		target.EnsurePositionData()
		whole.EnsurePositionData()
		if !slices.Equal(target.characterPosition, whole.characterPosition) {
			t.Errorf("direction %v: position data of %d characters differs from that of the whole", direction, len(target.characterPosition))
		}
	}
}

// A range is limited to the text of the result, also when that does not start
// at 0, and one outside of it is empty. No Blink case.
func TestShapeResultRangeLimitedToText(t *testing.T) {
	const text = "hello world"
	for _, direction := range bothDirections {
		result := shapeText(latinFont(), text, direction, 2, 8)
		for _, tc := range []struct{ start, end, wantStart, wantEnd int }{
			{0, 11, 2, 8}, {0, 4, 2, 4}, {5, 11, 5, 8}, {9, 11, 9, 9}, {0, 1, 2, 2},
		} {
			sub := result.SubRange(tc.start, tc.end)
			if sub.StartIndex() != tc.wantStart {
				t.Errorf("direction %v: SubRange %d-%d starts at %d, want %d", direction, tc.start, tc.end, sub.StartIndex(), tc.wantStart)
			}
			checkCopyOf(t, sub, result, tc.wantStart, tc.wantEnd)
			checkView(t, NewShapeResultView(ShapeResultViewSegment{result, tc.start, tc.end}), sub, tc.wantStart)
		}
		view := NewShapeResultView(ShapeResultViewSegment{result, 3, 5}, ShapeResultViewSegment{result, 9, 11})
		checkView(t, view, result.SubRange(3, 5), 3)
	}
}

// One run of a range at most is merged with one of the target (should_merge of
// ShapeResult::CopyRangeInternal, shape_result.cc:1948 @
// feb46ee808abee961e9321277b70b55697d3f8ad); right to left, none here
// (copyRangeFrom). No Blink case.
func TestShapeResultCopyRangeMergesOneRun(t *testing.T) {
	for _, tc := range []struct {
		direction geometry.Direction
		runs      int
	}{
		{geometry.DirectionLTR, 2},
		{geometry.DirectionRTL, 3},
	} {
		source := composed(latinFont(), tc.direction, "abcd", "ef")
		target := source.SubRange(0, 2)
		source.CopyRange(2, 6, target)
		checkCopyOf(t, target, source, 0, 6)
		if got := len(target.Runs); got != tc.runs {
			t.Errorf("direction %v: %d runs, want %d", tc.direction, got, tc.runs)
		}
	}
}

// The runs of a result keep their sizes where it is copied, and runs of two
// sizes are not merged (ShapeResultRun::CanMerge compares font_data_,
// shaping/shape_result_run.h:200 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestShapeResultRunSize(t *testing.T) {
	font := latinFont()
	const text = "AbA"
	result := NewHarfBuzzShaper(text).Shape(font.withVariantCaps(FontVariantCapsSmallCaps, false), FontDescription{Size: 20}, geometry.DirectionLTR, 0, len(text))
	sizes := func(r *ShapeResult) (sizes []float64) {
		for _, run := range r.Runs {
			sizes = append(sizes, run.FontSize)
		}
		return sizes
	}
	want := []float64{20, 14, 20}
	if got := sizes(result); !slices.Equal(got, want) {
		t.Fatalf("sizes = %v, want %v", got, want)
	}
	copied := CreateEmptyShapeResult(result)
	for i := range len(text) {
		result.CopyRange(i, i+1, copied)
	}
	if got := sizes(copied); !slices.Equal(got, want) {
		t.Errorf("sizes of the copy = %v, want %v", got, want)
	}
	if got := sizes(result.View().CreateShapeResult()); !slices.Equal(got, want) {
		t.Errorf("sizes of the result of a view = %v, want %v", got, want)
	}
	tabs := CreateForTabulationCharacters(font.Shape(" ", nil, 20, nil), geometry.DirectionLTR, 10, 10, 0, 1)
	if got := sizes(tabs); !slices.Equal(got, []float64{20}) {
		t.Errorf("size of a tab = %v, want 20", got)
	}
}
