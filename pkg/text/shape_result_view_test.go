package text

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
)

// The cases of this file are those of
// platform/fonts/shaping/shape_result_view_test.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, with byte offsets.

const viewText = "Test run with multiple words and breaking opportunities."

// checkView reports a view that is not as the result want, which starts at
// start.
func checkView(t *testing.T, view *ShapeResultView, want *ShapeResult, start int) {
	t.Helper()
	if view.StartIndex() != start || view.NumCharacters() != want.NumCharacters() || view.EndIndex() != start+want.NumCharacters() {
		t.Errorf("view %d-%d of %d characters, want %d characters from %d", view.StartIndex(), view.EndIndex(), view.NumCharacters(), want.NumCharacters(), start)
	}
	if view.NumGlyphs() != want.NumGlyphs() || !nearlyEqual(view.Width(), want.Width) || view.Direction() != want.Direction() {
		t.Errorf("view of %d glyphs, width %v, direction %v, want %d, %v and %v", view.NumGlyphs(), view.Width(), view.Direction(), want.NumGlyphs(), want.Width, want.Direction())
	}
	if got, want := visualGlyphs(view), visualGlyphs(want); !reflect.DeepEqual(got, want) {
		t.Errorf("glyphs %v, want %v", got, want)
	}
	if got, want := view.UsedFonts(), want.UsedFonts(); len(got) != len(want) {
		t.Errorf("fonts %v, want %v", got, want)
	}
	created := view.CreateShapeResult()
	checkConsistency(t, created)
	if got, want := allGlyphs(created), allGlyphs(want); created.StartIndex() != start || !slices.Equal(got, want) {
		t.Errorf("CreateShapeResult: from %d, glyphs %+v, want from %d, %+v", created.StartIndex(), got, start, want)
	}
}

// allGlyphs is the glyphs of the result from left to right, with their
// offsets and break data.
func allGlyphs(r *ShapeResult) (glyphs []ShapeResultGlyph) {
	for i := range r.Runs {
		glyphs = append(glyphs, r.visualRun(i).Glyphs...)
	}
	return glyphs
}

// LatinSingleView and ArabicSingleView.
func TestShapeResultViewSingle(t *testing.T) {
	const arabic = "\u0639\u0631\u0628\u0649 \u0646\u0635"
	arab := arabicFont(t)
	for _, tc := range []struct {
		font      *Font
		text      string
		direction geometry.Direction
		views     [][2]int
	}{
		{latinFont(), viewText, geometry.DirectionLTR, [][2]int{{0, 22}, {14, 41}, {33, 56}}},
		{arab, arabic, geometry.DirectionRTL, [][2]int{{0, 4}, {4, 7}}},
	} {
		result := shapeText(tc.font, tc.text, tc.direction, 0, -1)
		for _, r := range tc.views {
			start, end := byteOffset(tc.text, r[0]), byteOffset(tc.text, r[1])
			view := NewShapeResultView(ShapeResultViewSegment{result, start, end})
			if got, want := view.NumGlyphs(), r[1]-r[0]; got != want {
				t.Errorf("%+q %v: %d glyphs, want %d", tc.text, r, got, want)
			}
			checkView(t, view, result.SubRange(start, end), start)
		}
		checkView(t, result.View(), result, 0)
	}

	// The first word is the word shaped by itself.
	first := NewShapeResultView(ShapeResultViewSegment{shapeText(arab, arabic, geometry.DirectionRTL, 0, -1), 0, 8})
	if got, want := visualGlyphs(first), visualGlyphs(shapeText(arab, arabic[:8], geometry.DirectionRTL, 0, -1)); !reflect.DeepEqual(got, want) {
		t.Errorf("first word: glyphs %v, want %v", got, want)
	}
}

// PreviousSafeToBreak: a view of a part of a right-to-left result that does
// not start with its text has the safe offsets of the result it makes.
func TestShapeResultViewPreviousSafeToBreak(t *testing.T) {
	const text = "\u0028\u05D1\u0029\u0020\u05D4\u05D1\u05DC\u0020\u05D0\u05DE\u05E8" +
		"\u0020\u05E2\u05DC\u0020" +
		"\u05D3\u05D1\u05E8\u05D9\u0020\u05D4\u05D1\u05DC\u05D9\u0020\u05D4" +
		"\u05E2\u05D5\u05DC\u05DD\u002C" +
		"\u0020\u05D5\u05E1\u05DE\u05DA\u0020\u05D4\u05B2\u05D1\u05B5\u05DC" +
		"\u0020\u05D0\u05DC\u0020\u05D4" +
		"\u05D1\u05DC\u05D9\u05DD\u0020\u05D5\u05D0\u05DD\u0020\u05DC\u05D0" +
		"\u0020\u05D9\u05DE\u05E6\u05D0" +
		"\u0020\u05DE\u05D4\u05E9\u05DE\u05D5\u05EA\u0020\u05E9\u05D4\u05DD" +
		"\u0020\u05E2\u05DC\u0020\u05DE" +
		"\u05E9\u05E7\u05DC\u0020\u05D0\u05E8\u05E5\u0020\u05E9\u05D9\u05E9" +
		"\u05EA\u05E0\u05D4\u0020\u05D7" +
		"\u05D5\u05E5\u0020\u05DE\u05B5\u05D7\u05B2\u05D3\u05B7\u05E8\u0020" +
		"\u05DE\u05B4\u05E9\u05B0\u05C1" +
		"\u05DB\u05B8\u05D1\u05B0\u05DA\u05B8\u0020\u0028\u05E9\u05DE\u05D5" +
		"\u05EA\u0020\u05D6\u05F3\u003A" +
		"\u05DB\u05F4\u05D7\u0029"
	result := shapeText(latinFont(), text, geometry.DirectionRTL, 51, 131)
	view := NewShapeResultView(ShapeResultViewSegment{result, byteOffset(text, 59), byteOffset(text, 118)})
	created := view.CreateShapeResult()
	created.EnsurePositionData()
	unsafe := 0
	for n := 118; n > 59; n-- {
		offset := byteOffset(text, n)
		want := result.PreviousSafeToBreakOffset(offset)
		if got := view.PreviousSafeToBreakOffset(offset); got != want {
			t.Errorf("view: PreviousSafeToBreakOffset(%d) = %d, want %d", offset, got, want)
		}
		if got := created.CachedPreviousSafeToBreakOffset(offset); got != want {
			t.Errorf("CreateShapeResult: CachedPreviousSafeToBreakOffset(%d) = %d, want %d", offset, got, want)
		}
		if want != offset {
			unsafe++
		}
	}
	if unsafe == 0 {
		t.Error("test premise: it is not safe to break at some offsets")
	}
}

// PreviousSafeOffsetInsideView.
func TestShapeResultViewPreviousSafeOffsetInsideView(t *testing.T) {
	const text = "Blah bla test something. "
	result := shapeText(latinFont(), text, geometry.DirectionLTR, 0, -1)
	for _, tc := range []struct{ start, end, offset, want int }{
		{9, 14, 14, 14},
		{9, 25, 24, 24},
	} {
		view := NewShapeResultView(ShapeResultViewSegment{result, tc.start, tc.end})
		if got := view.PreviousSafeToBreakOffset(tc.offset); got != tc.want {
			t.Errorf("view %d-%d: PreviousSafeToBreakOffset(%d) = %d, want %d", tc.start, tc.end, tc.offset, got, tc.want)
		}
	}
}

// LatinMultiRun, LatinCompositeView and MixedScriptsCompositeView: a view of
// several segments is as wide as the copy of them, with the same glyphs.
func TestShapeResultViewComposite(t *testing.T) {
	font := latinFont()
	hello := composed(font, geometry.DirectionLTR, "hello", " w", "orld", "!")
	if got, want := visualGlyphs(hello), visualGlyphs(shapeText(font, "hello world!", geometry.DirectionLTR, 0, -1)); !reflect.DeepEqual(got, want) {
		t.Errorf("composed result: glyphs %v, want %v", got, want)
	}
	single := shapeText(font, viewText, geometry.DirectionLTR, 0, -1)
	const mixedA, mixedB = "Test with multiple \u5B57\u4F53 ", "and \u672C\u66F8."
	mixed := []*ShapeResult{shapeText(font, mixedA, geometry.DirectionLTR, 0, -1), shapeText(font, mixedB, geometry.DirectionLTR, 0, -1)}
	for _, tc := range []struct {
		name     string
		segments []ShapeResultViewSegment
		start    int
		glyphs   int
	}{
		{"LatinMultiRun", []ShapeResultViewSegment{{hello, 0, 8}, {hello, 7, 8}, {hello, 10, 11}, {hello, 5, 8}, {hello, 9, 12}}, 0, 16},
		{"LatinCompositeView", []ShapeResultViewSegment{{single, 14, 23}, {single, 33, 55}, {single, 4, 5}, {single, 0, 4}}, 14, 36},
		{"MixedScriptsCompositeView", []ShapeResultViewSegment{{mixed[0], 0, len(mixedA)}, {mixed[1], 0, len(mixedB)}}, 0, 29},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copied := newShapeResult(0, 0, tc.segments[0].Result.Direction())
			for _, s := range tc.segments {
				s.Result.(*ShapeResult).CopyRange(s.StartIndex, s.EndIndex, copied)
			}
			view := NewShapeResultView(tc.segments...)
			if got := view.NumGlyphs(); got != tc.glyphs {
				t.Errorf("%d glyphs, want %d", got, tc.glyphs)
			}
			checkView(t, view, copied, tc.start)
		})
	}
}

// A right-to-left view of two segments has the first segment's glyphs on the
// right, and its characters are numbered from the first segment on: the view
// of all the text in two segments is as the text's result. No Blink case.
func TestShapeResultViewCompositeRightToLeft(t *testing.T) {
	const hebrew = "\u05D0\u05D1 \u05D2\u05D3"
	result := shapeText(latinFont(), hebrew, geometry.DirectionRTL, 0, -1)
	view := NewShapeResultView(ShapeResultViewSegment{result, 0, 5}, ShapeResultViewSegment{result, 5, len(hebrew)})
	checkView(t, view, result, 0)
}

// A view of a view of two segments, the second of which starts further on in
// its run than in the view, has the glyphs of both. No Blink case.
func TestShapeResultViewOfCompositeView(t *testing.T) {
	for _, direction := range bothDirections {
		result1 := shapeText(latinFont(), "abcdefgh", direction, 0, -1)
		result2 := shapeText(latinFont(), "12345678901234567890", direction, 0, -1)
		want := newShapeResult(0, 0, direction)
		result1.CopyRange(0, 3, want)
		result2.CopyRange(10, 15, want)
		view := NewShapeResultView(ShapeResultViewSegment{result1, 0, 3}, ShapeResultViewSegment{result2, 10, 15})
		checkView(t, view, want, 0)
		checkView(t, NewShapeResultView(ShapeResultViewSegment{view, 0, 8}), want, 0)
		checkView(t, NewShapeResultView(ShapeResultViewSegment{view, 2, 6}), want.SubRange(2, 6), 2)
	}
}

// The result made of a view of the inside of a ligature has no glyph and is
// not safe to break before, as the SubRange. No Blink case.
func TestShapeResultViewInsideLigature(t *testing.T) {
	const text = "ffi"
	result := shapeText(ligatureFont(), text, geometry.DirectionLTR, 0, -1)
	if result.NumGlyphs() != 1 {
		t.Fatalf("%d glyphs for %q, want a ligature", result.NumGlyphs(), text)
	}
	view := NewShapeResultView(ShapeResultViewSegment{result, 1, 3})
	created := view.CreateShapeResult()
	if created.NumCharacters() != 2 || len(created.Runs) != 0 {
		t.Fatalf("%d characters in %d runs, want 2 and none", created.NumCharacters(), len(created.Runs))
	}
	if created.IsStartSafeToBreak() {
		t.Error("the inside of a ligature is safe to break before")
	}
}

// TrimEndOfView: a view of a view.
func TestShapeResultViewOfView(t *testing.T) {
	for _, direction := range bothDirections {
		result := shapeText(latinFont(), "12345678901234567890", direction, 0, -1)
		view1 := NewShapeResultView(ShapeResultViewSegment{result, 5, 20})
		checkView(t, view1, result.SubRange(5, 20), 5)
		view2 := NewShapeResultView(ShapeResultViewSegment{view1, 5, 19})
		checkView(t, view2, result.SubRange(5, 19), 5)
		view3 := NewShapeResultView(ShapeResultViewSegment{view1, 7, math.MaxInt})
		checkView(t, view3, result.SubRange(7, 20), 7)
	}
}

// advancesResult is a result of one run of the font at fontPath, from the
// character start on: one glyph for each character, with the advances given,
// which are in the order of the characters.
func advancesResult(direction geometry.Direction, fontPath string, start int, advances ...float64) *ShapeResult {
	result := newShapeResult(start, len(advances), direction)
	run := ShapeResultRun{FontPath: fontPath, StartIndex: start, NumCharacters: len(advances), RTL: direction == geometry.DirectionRTL}
	for i, advance := range advances {
		run.Glyphs = append(run.Glyphs, ShapeResultGlyph{Glyph: uint32(100 + start + i), CharacterIndex: start + i, Advance: advance})
		run.Width += advance
	}
	if run.RTL {
		slices.Reverse(run.Glyphs)
	}
	result.Runs = append(result.Runs, run)
	result.Width = run.Width
	return result
}

// seenGlyph is what a GlyphCallback is given for a glyph.
type seenGlyph struct {
	characterIndex int
	glyph          uint32
	totalAdvance   float64
	fontPath       string
}

// glyphRecorder returns a callback that appends its glyphs to seen.
func glyphRecorder(t *testing.T, seen *[]seenGlyph) GlyphCallback {
	return func(characterIndex int, glyph uint32, offsetX, offsetY, totalAdvance float64, isHorizontal bool, run *ShapeResultRun) {
		if offsetX != 0 || offsetY != 0 || !isHorizontal {
			t.Errorf("glyph of character %d: offset (%v, %v), horizontal %v, want none and true", characterIndex, offsetX, offsetY, isHorizontal)
		}
		*seen = append(*seen, seenGlyph{characterIndex, glyph, totalAdvance, run.FontPath})
	}
}

// glyphWalk is a call of ForEachGlyph or of ForEachGlyphInRange that lacks
// its callback.
type glyphWalk func(GlyphCallback) float64

// everyGlyph is view's ForEachGlyph from initialAdvance.
func everyGlyph(view *ShapeResultView, initialAdvance float64) glyphWalk {
	return func(callback GlyphCallback) float64 { return view.ForEachGlyph(initialAdvance, callback) }
}

// glyphsInRange is view's ForEachGlyphInRange for [from, to) from initialAdvance.
func glyphsInRange(view *ShapeResultView, initialAdvance float64, from, to int) glyphWalk {
	return func(callback GlyphCallback) float64 {
		return view.ForEachGlyphInRange(initialAdvance, from, to, callback)
	}
}

// checkForEachGlyph reports glyphs or an advance of walk that are not as
// wanted.
func checkForEachGlyph(t *testing.T, name string, walk glyphWalk, want []seenGlyph, wantAdvance float64) {
	t.Helper()
	var seen []seenGlyph
	advance := walk(glyphRecorder(t, &seen))
	if !slices.Equal(seen, want) {
		t.Errorf("%s: glyphs %+v, want %+v", name, seen, want)
	}
	if advance != wantAdvance {
		t.Errorf("%s: advance %v, want %v", name, advance, wantAdvance)
	}
}

// ForEachGlyph gives every glyph from left to right with the advances before
// it; with a range, the glyphs of the range where they stand in the whole
// view, and the advance up to where it stopped: at the first glyph past the
// range in the reading order of the run (ShapeResultView::ForEachGlyph and
// ForEachGlyphImpl, shape_result_view.cc:433-536 @
// feb46ee808abee961e9321277b70b55697d3f8ad). No Blink case.
func TestShapeResultViewForEachGlyph(t *testing.T) {
	ltr := advancesResult(geometry.DirectionLTR, "font", 0, 10, 20, 30, 40).View()
	all := []seenGlyph{{0, 100, 0, "font"}, {1, 101, 10, "font"}, {2, 102, 30, "font"}, {3, 103, 60, "font"}}
	checkForEachGlyph(t, "ltr", everyGlyph(ltr, 0), all, 100)
	checkForEachGlyph(t, "ltr [0,4)", glyphsInRange(ltr, 0, 0, 4), all, 100)
	checkForEachGlyph(t, "ltr [1,3)", glyphsInRange(ltr, 0, 1, 3), all[1:3], 60)
	checkForEachGlyph(t, "ltr [2,2)", glyphsInRange(ltr, 0, 2, 2), nil, 30)
	checkForEachGlyph(t, "ltr from 5", everyGlyph(ltr, 5),
		[]seenGlyph{{0, 100, 5, "font"}, {1, 101, 15, "font"}, {2, 102, 35, "font"}, {3, 103, 65, "font"}}, 105)
	checkForEachGlyph(t, "ltr [1,3) from 5", glyphsInRange(ltr, 5, 1, 3), []seenGlyph{{1, 101, 15, "font"}, {2, 102, 35, "font"}}, 65)

	// The glyphs of a right-to-left run are from its last character to its
	// first.
	rtl := advancesResult(geometry.DirectionRTL, "font", 0, 10, 20, 30, 40).View()
	allRTL := []seenGlyph{{3, 103, 0, "font"}, {2, 102, 40, "font"}, {1, 101, 70, "font"}, {0, 100, 90, "font"}}
	checkForEachGlyph(t, "rtl", everyGlyph(rtl, 0), allRTL, 100)
	checkForEachGlyph(t, "rtl [0,4)", glyphsInRange(rtl, 0, 0, 4), allRTL, 100)
	checkForEachGlyph(t, "rtl [1,3)", glyphsInRange(rtl, 0, 1, 3), allRTL[1:3], 90)
	checkForEachGlyph(t, "rtl [2,4)", glyphsInRange(rtl, 0, 2, 4), allRTL[:2], 70)
}

// A view that starts inside its result has its first glyph at the initial
// advance, and its characters keep the offsets they have in the text
// (ShapeResultView::CharacterIndexOffsetForGlyphData,
// shape_result_view.cc:83-86 @ feb46ee808abee961e9321277b70b55697d3f8ad). No
// Blink case.
func TestShapeResultViewForEachGlyphInsideResult(t *testing.T) {
	for _, direction := range bothDirections {
		result := advancesResult(direction, "font", 0, 10, 20, 30, 40)
		view := NewShapeResultView(ShapeResultViewSegment{result, 2, 4})
		if view.StartIndex() != 2 || view.EndIndex() != 4 {
			t.Fatalf("%v: view %d-%d, want 2-4", direction, view.StartIndex(), view.EndIndex())
		}
		// Left to right the last character's glyph is after the other's
		// advance; right to left it is the first glyph, and the walk stops
		// at the next.
		name := "ltr"
		want := []seenGlyph{{2, 102, 0, "font"}, {3, 103, 30, "font"}}
		last, lastAdvance := want[1:], 70.0
		if direction == geometry.DirectionRTL {
			name = "rtl"
			want = []seenGlyph{{3, 103, 0, "font"}, {2, 102, 40, "font"}}
			last, lastAdvance = want[:1], 40
		}
		checkForEachGlyph(t, name, everyGlyph(view, 0), want, 70)
		checkForEachGlyph(t, name+" [2,4)", glyphsInRange(view, 0, 2, 4), want, 70)
		checkForEachGlyph(t, name+" [3,4)", glyphsInRange(view, 0, 3, 4), last, lastAdvance)
	}
}

// The characters of a view of two segments are numbered on from the first
// segment's, whatever their offsets in the segments' own results, and the
// advances run on from one part to the next, each part's glyphs in its own
// run's font. No Blink case.
func TestShapeResultViewForEachGlyphComposite(t *testing.T) {
	first := advancesResult(geometry.DirectionLTR, "first", 0, 10, 20, 30, 40)
	second := advancesResult(geometry.DirectionLTR, "second", 10, 1, 2, 4, 8)
	view := NewShapeResultView(ShapeResultViewSegment{first, 1, 3}, ShapeResultViewSegment{second, 11, 14})
	if view.StartIndex() != 1 || view.EndIndex() != 6 {
		t.Fatalf("view %d-%d, want 1-6", view.StartIndex(), view.EndIndex())
	}
	all := []seenGlyph{{1, 101, 0, "first"}, {2, 102, 20, "first"}, {3, 111, 50, "second"}, {4, 112, 52, "second"}, {5, 113, 56, "second"}}
	checkForEachGlyph(t, "all", everyGlyph(view, 0), all, 64)
	checkForEachGlyph(t, "[2,5)", glyphsInRange(view, 0, 2, 5), all[1:4], 56)
	checkForEachGlyph(t, "[4,6)", glyphsInRange(view, 0, 4, 6), all[3:], 64)
}

// A glyph's own offset and its run reach the callback, and an initial
// advance is rounded as an InlineLayoutUnit is, to a 65536th
// (ForEachGlyphImpl's InlineLayoutUnit::FromFloatRound,
// shape_result_view.cc:439 @ feb46ee808abee961e9321277b70b55697d3f8ad). No
// Blink case.
func TestShapeResultViewForEachGlyphOffsets(t *testing.T) {
	result := advancesResult(geometry.DirectionLTR, "font", 0, 10, 20)
	result.Runs[0].Glyphs[1].OffsetX, result.Runs[0].Glyphs[1].OffsetY = 1.5, -3
	type offsetGlyph struct {
		characterIndex   int
		offsetX, offsetY float64
		totalAdvance     float64
		isHorizontal     bool
		run              *ShapeResultRun
	}
	run := &result.Runs[0]
	want := []offsetGlyph{{0, 0, 0, 0.25, true, run}, {1, 1.5, -3, 10.25, true, run}}
	// A third of a 65536th more than a quarter.
	const initialAdvance = 0.25 + 1.0/65536/3
	view := result.View()
	for name, walk := range map[string]glyphWalk{
		"ForEachGlyph":        everyGlyph(view, initialAdvance),
		"ForEachGlyphInRange": glyphsInRange(view, initialAdvance, 0, 2),
	} {
		var seen []offsetGlyph
		advance := walk(func(characterIndex int, glyph uint32, offsetX, offsetY, totalAdvance float64, isHorizontal bool, run *ShapeResultRun) {
			seen = append(seen, offsetGlyph{characterIndex, offsetX, offsetY, totalAdvance, isHorizontal, run})
		})
		if !slices.Equal(seen, want) {
			t.Errorf("%s: glyphs %+v, want %+v", name, seen, want)
		}
		if advance != 30.25 {
			t.Errorf("%s: advance %v, want 30.25", name, advance)
		}
	}
}

// clusteredResult is a result of one run for text: a glyph for each of starts,
// the offsets in the text of the characters of the glyphs, with the advances
// given, both in the order of the characters.
func clusteredResult(direction geometry.Direction, text string, starts []int, advances ...float64) *ShapeResult {
	result := advancesResult(direction, "font", 0, advances...)
	run := &result.Runs[0]
	run.NumCharacters, result.numCharacters = len(text), len(text)
	for i := range run.Glyphs {
		run.Glyphs[i].CharacterIndex = starts[run.Glyphs[i].CharacterIndex]
	}
	return result
}

// ForEachGraphemeClusters gives the clusters whose character is in the range,
// from left to right, with the graphemes each stands for. Text of 8 bits a
// character has one for every glyph. The first cluster after a ligature out of
// the range counts from the ligature's second character on, as every glyph out
// of the range moves the start by one character (ShapeResultView::
// ForEachGraphemeClusters, shape_result_view.cc:541-633 @
// feb46ee808abee961e9321277b70b55697d3f8ad). No Blink case.
func TestShapeResultViewForEachGraphemeClusters(t *testing.T) {
	type cluster struct {
		characterIndex int
		advanceSoFar   float64
		graphemes      int
		advance        float64
	}
	const (
		ltr = geometry.DirectionLTR
		rtl = geometry.DirectionRTL
	)
	office := []int{0, 1, 4, 5} // o, ffi, c, e
	// Two bytes each: a letter, a ligature of two, a letter with a mark.
	const arabic = "\u0628\u0644\u0627\u062f\u0651"
	for _, tc := range []struct {
		name, text string
		direction  geometry.Direction
		starts     []int
		advances   []float64
		is8Bit     bool
		from, to   int
		want       []cluster
	}{
		{"a ligature", "office", ltr, office, []float64{23, 40, 20, 21}, false, 0, 6,
			[]cluster{{0, 0, 1, 23}, {1, 23, 3, 40}, {4, 63, 1, 20}, {5, 83, 1, 21}}},
		{"a ligature, 8 bits", "office", ltr, office, []float64{23, 40, 20, 21}, true, 0, 6,
			[]cluster{{0, 0, 1, 23}, {1, 23, 1, 40}, {4, 63, 1, 20}, {5, 83, 1, 21}}},
		{"before a ligature", "office", ltr, office, []float64{23, 40, 20, 21}, false, 0, 1,
			[]cluster{{0, 0, 1, 23}}},
		{"after a ligature", "office", ltr, office, []float64{23, 40, 20, 21}, false, 4, 6,
			[]cluster{{4, 63, 3, 20}, {5, 83, 1, 21}}},
		{"after a ligature, 8 bits", "office", ltr, office, []float64{23, 40, 20, 21}, true, 4, 6,
			[]cluster{{4, 63, 1, 20}, {5, 83, 1, 21}}},
		{"a cluster of two glyphs", "e\u0301x", ltr, []int{0, 0, 3}, []float64{18, 2, 20}, false, 0, 4,
			[]cluster{{0, 0, 1, 20}, {3, 20, 1, 20}}},
		{"right to left", arabic, rtl, []int{0, 2, 6, 6}, []float64{12, 26, 17, 0}, false, 0, 10,
			[]cluster{{6, 0, 1, 17}, {2, 17, 2, 26}, {0, 43, 1, 12}}},
		{"right to left, a part", arabic, rtl, []int{0, 2, 6, 6}, []float64{12, 26, 17, 0}, false, 2, 6,
			[]cluster{{2, 17, 2, 26}}},
		{"right to left, past a ligature", arabic, rtl, []int{0, 2, 6, 6}, []float64{12, 26, 17, 0}, false, 0, 2,
			[]cluster{{0, 43, 2, 12}}},
	} {
		var got []cluster
		view := clusteredResult(tc.direction, tc.text, tc.starts, tc.advances...).View()
		advance := view.ForEachGraphemeClusters(tc.text, tc.is8Bit, 5, tc.from, tc.to, func(characterIndex int, advanceSoFar float64, graphemes int, advance float64) {
			got = append(got, cluster{characterIndex, advanceSoFar - 5, graphemes, advance})
		})
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: clusters %v, want %v", tc.name, got, tc.want)
		}
		if want := 5 + view.Width(); advance != want {
			t.Errorf("%s: advance %v, want %v", tc.name, advance, want)
		}
	}
}

// SnappedWidth is the width rounded up to a layout unit, as that of the
// view's result is.
func TestShapeResultViewSnappedWidth(t *testing.T) {
	for _, direction := range bothDirections {
		result := advancesResult(direction, "a", 0, 10.01, 5)
		if got, want := result.View().SnappedWidth(), result.SnappedWidth(); got != want || got != layoutunit.FromRaw(15*layoutunit.FixedPointDenominator+1) {
			t.Errorf("%v: whole view %v, want the result's %v, 15 and a unit", direction, got.Float64(), want.Float64())
		}
		part := NewShapeResultView(ShapeResultViewSegment{Result: result, StartIndex: 0, EndIndex: 1})
		if got, want := part.SnappedWidth(), layoutunit.FromRaw(10*layoutunit.FixedPointDenominator+1); got != want {
			t.Errorf("%v: view of the first character %v, want %v", direction, got.Float64(), want.Float64())
		}
	}
}

// ExpandRangeToIncludePartialGlyphs: a range that starts or ends inside a
// ligature takes in the whole ligature.
func TestShapeResultViewExpandRangeToIncludePartialGlyphs(t *testing.T) {
	const marks = "abc\u0E35\u0E35\u0E35\u0E35"
	for _, tc := range []struct {
		name, text string
		direction  geometry.Direction
		ranges     [][4]int // from, to, wantFrom, wantTo
	}{
		{"left to right", "efficient", geometry.DirectionLTR,
			[][4]int{{0, 1, 0, 1}, {0, 2, 0, 4}, {3, 4, 1, 4}, {4, 6, 4, 6}, {6, 7, 6, 7}, {0, 9, 0, 9}}},
		{"right to left", "tneiciffe", geometry.DirectionRTL,
			[][4]int{{0, 1, 0, 1}, {0, 2, 0, 2}, {3, 4, 3, 4}, {4, 6, 4, 8}, {6, 7, 5, 8}, {0, 9, 0, 9}}},
		{"combining marks", marks, geometry.DirectionLTR,
			[][4]int{{0, len(marks), 0, len(marks)}}},
	} {
		// The view starts inside its result, and the result inside its text.
		prefix, padding := "xyz", "pq"
		result := shapeText(ligatureFont(), prefix+padding+tc.text+padding, tc.direction, len(prefix), -1)
		start := len(prefix) + len(padding)
		for name, base := range map[string]struct {
			view  *ShapeResultView
			start int
		}{
			"whole": {shapeText(ligatureFont(), tc.text, tc.direction, 0, -1).View(), 0},
			"part":  {NewShapeResultView(ShapeResultViewSegment{result, start, start + len(tc.text)}), start},
		} {
			for _, r := range tc.ranges {
				from, to := base.view.ExpandRangeToIncludePartialGlyphs(base.start+r[0], base.start+r[1])
				if from != base.start+r[2] || to != base.start+r[3] {
					t.Errorf("%s, %s view: range %d-%d becomes %d-%d, want %d-%d", tc.name, name, r[0], r[1], from-base.start, to-base.start, r[2], r[3])
				}
			}
		}
	}
}
