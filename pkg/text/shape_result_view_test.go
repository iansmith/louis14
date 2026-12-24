package text

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"louis14/pkg/geometry"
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
