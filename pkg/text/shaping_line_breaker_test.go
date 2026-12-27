package text

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
)

// The cases of this file that name Blink's are those of
// platform/fonts/shaping/shaping_line_breaker_test.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159), with byte offsets.
// The others name the lines of shaping_line_breaker.cc, or of
// shaping_line_breaker.h where they say so, @ the same commit they are for.

// breakerFontSize is the font size of Blink's fixture
// (ShapingLineBreakerTest::SetUp, shaping_line_breaker_test.cc:85).
const breakerFontSize = 12

var breakerDescription = FontDescription{Size: breakerFontSize}

// breakerCall is a call of a breaker's shape function.
type breakerCall struct {
	start, end int
	options    ShapeOptions
}

var (
	lineStartOptions = ShapeOptions{IsLineStart: true}
	halfStartOptions = ShapeOptions{IsLineStart: true, HanKerningStart: true}
	halfEndOptions   = ShapeOptions{HanKerningEnd: true}
)

// testBreaker is a breaker that records the calls of its shape function.
type testBreaker struct {
	*ShapingLineBreaker
	t      *testing.T
	result *ShapeResult
	calls  []breakerCall
}

// newTestBreaker returns a breaker of shape's result of start to end.
func newTestBreaker(t *testing.T, shape func(start, end int) *ShapeResult, iterator *LazyLineBreakIterator, hyphenation *Hyphenation, start, end int) *testBreaker {
	return newTestBreakerOfResult(t, shape(start, end), iterator, hyphenation, latinFont(), withoutOptions(shape))
}

// newTestBreakerOfResult returns a breaker of result, whose text is set in font.
func newTestBreakerOfResult(t *testing.T, result *ShapeResult, iterator *LazyLineBreakIterator, hyphenation *Hyphenation, font *Font, shape shapeFunc) *testBreaker {
	b := &testBreaker{t: t, result: result}
	b.ShapingLineBreaker = NewShapingLineBreaker(result, iterator, hyphenation, font, breakerDescription, func(start, end int, options ShapeOptions) *ShapeResult {
		b.calls = append(b.calls, breakerCall{start, end, options})
		return shape(start, end, options)
	})
	return b
}

// shapeFunc is the shape function of a breaker.
type shapeFunc = func(start, end int, options ShapeOptions) *ShapeResult

// withoutOptions is shape for a text that the options change nothing of.
func withoutOptions(shape func(start, end int) *ShapeResult) shapeFunc {
	return func(start, end int, _ ShapeOptions) *ShapeResult { return shape(start, end) }
}

// line is ShapeLine where it must give a line. It leaves the calls of the
// shape function for this line in b.calls.
func (b *testBreaker) line(start int, available layoutunit.LayoutUnit) (*ShapeResultView, ShapingLineBreakerResult) {
	b.t.Helper()
	b.calls = nil
	var result ShapingLineBreakerResult
	line := b.ShapeLine(start, available, &result)
	if line == nil {
		b.t.Fatalf("ShapeLine(%d, %v) gave no line", start, available.Float64())
	}
	return line, result
}

// lineAt is ShapeLineAt, which always gives a line.
func (b *testBreaker) lineAt(start, end int) *ShapeResultView {
	b.t.Helper()
	b.calls = nil
	line := b.ShapeLineAt(start, end)
	if line == nil {
		b.t.Fatalf("ShapeLineAt(%d, %d) gave no line", start, end)
	}
	return line
}

// checkLine reports a line from start that is not as wanted: the result, the
// width of the line, and the ranges the breaker shaped for it.
func (b *testBreaker) checkLine(name string, start int, available layoutunit.LayoutUnit, want ShapingLineBreakerResult, width float64, calls []breakerCall) *ShapeResultView {
	b.t.Helper()
	line, got := b.line(start, available)
	if got != want {
		b.t.Errorf("%s: result %+v, want %+v", name, got, want)
	}
	b.checkView(name, line, start, got.BreakOffset, width, calls)
	return line
}

func (b *testBreaker) checkView(name string, line *ShapeResultView, start, end int, width float64, calls []breakerCall) {
	b.t.Helper()
	if line.StartIndex() != start || line.EndIndex() != end || !nearlyEqual(line.Width(), width) {
		b.t.Errorf("%s: line %d-%d of width %v, want %d-%d of width %v", name, line.StartIndex(), line.EndIndex(), line.Width(), start, end, width)
	}
	if !slices.Equal(b.calls, calls) {
		b.t.Errorf("%s: shaped %+v, want %+v", name, b.calls, calls)
	}
}

// checkGlyphs reports a line whose glyphs are not those of want.
func (b *testBreaker) checkGlyphs(name string, line *ShapeResultView, want *ShapeResult) {
	b.t.Helper()
	if got, want := visualGlyphs(line), visualGlyphs(want); !reflect.DeepEqual(got, want) {
		b.t.Errorf("%s: glyphs %v, want %v", name, got, want)
	}
}

// fontShaper is the shape function of text set in font.
func fontShaper(font *Font, text string, direction geometry.Direction) func(start, end int) *ShapeResult {
	shape := optionsShaper(font, text, direction)
	return func(start, end int) *ShapeResult { return shape(start, end, ShapeOptions{}) }
}

// optionsShaper is fontShaper with the options.
func optionsShaper(font *Font, text string, direction geometry.Direction) shapeFunc {
	shaper := NewHarfBuzzShaper(text)
	return func(start, end int, options ShapeOptions) *ShapeResult {
		return shaper.ShapeSegments(font, breakerDescription, direction, start, end, shaper.segments(breakerDescription.Orientation, start, end), options)
	}
}

// latinBreaker is the breaker of Blink's cases: of text to end in a Latin
// font, left to right; of all the text with end 0.
func latinBreaker(t *testing.T, text string, breakType LineBreakType, end int) (*testBreaker, func(start, end int) *ShapeResult) {
	if end == 0 {
		end = len(text)
	}
	shape := fontShaper(latinFont(), text, geometry.DirectionLTR)
	return newTestBreaker(t, shape, NewLazyLineBreakIterator(text, "en-US", breakType), nil, 0, end), shape
}

func naskhFont(t *testing.T) *Font {
	t.Helper()
	return wptFont(t, "LOU1497-Naskh", "noto/NotoNaskhArabic-regular.woff2")
}

// resultOfRun is the shape result of one run, whose glyphs are in logical
// order.
func resultOfRun(run ShapeResultRun, direction geometry.Direction) *ShapeResult {
	if direction == geometry.DirectionRTL {
		run.RTL = true
		slices.Reverse(run.Glyphs)
	}
	result := newShapeResult(run.StartIndex, run.NumCharacters, direction)
	result.insertRun(run)
	return result
}

// stickyShaper is a shape function whose glyphs depend on what is shaped
// with them, as kerning and joining make them: a glyph of advance 10 for
// each character, but a sticky character (a capital or a space) right after
// another in the shaped range is unsafe to break before and 1 narrower, and
// the one before it 2 narrower. So "CDE" has the advances 8, 7 and 9, and
// "C", "D" and "E" shaped alone 10 each. A combining mark is a glyph without
// advance in the cluster of the character before it.
func stickyShaper(text string, direction geometry.Direction) func(start, end int) *ShapeResult {
	return func(start, end int) *ShapeResult {
		run := ShapeResultRun{FontPath: "sticky", StartIndex: start, NumCharacters: end - start}
		base, baseIsSticky := -1, false
		for i, c := range text[start:end] {
			if unicode.Is(unicode.Mn, c) && base >= 0 {
				run.Glyphs = append(run.Glyphs, ShapeResultGlyph{Glyph: uint32(c), CharacterIndex: run.Glyphs[base].CharacterIndex})
				continue
			}
			glyph := ShapeResultGlyph{Glyph: uint32(c), CharacterIndex: start + i, Advance: 10}
			sticky := unicode.IsUpper(c) || c == ' '
			if sticky && baseIsSticky {
				run.Glyphs[base].Advance -= 2
				glyph.Advance--
				glyph.unsafeToBreakBefore = true
			}
			base, baseIsSticky = len(run.Glyphs), sticky
			run.Glyphs = append(run.Glyphs, glyph)
		}
		return resultOfRun(run, direction)
	}
}

// stickyBreaker is a breaker of start to end of text shaped by stickyShaper;
// of all the text with end 0.
func stickyBreaker(t *testing.T, text string, direction geometry.Direction, iterator *LazyLineBreakIterator, hyphenation *Hyphenation, start, end int) *testBreaker {
	if end == 0 {
		end = len(text)
	}
	return newTestBreaker(t, stickyShaper(text, direction), iterator, hyphenation, start, end)
}

// ShapeLineLatin.
func TestShapingLineBreakerShapeLineLatin(t *testing.T) {
	b, shape := latinBreaker(t, viewText, LineBreakNormal, 0)
	whole := b.result.SnappedWidth()
	// "Test run with multiple", "Test run with", "Test run" and "Test".
	first4, first3 := shape(0, 22).SnappedWidth(), shape(0, 13).SnappedWidth()
	first2, first1 := shape(0, 8).SnappedWidth(), shape(0, 4).SnappedWidth()
	if !first4.Less(whole) || !first3.Less(first4) || !first2.Less(first3) || !first1.Less(first2) {
		t.Fatalf("widths %v, %v, %v, %v and %v do not grow with the text", first1, first2, first3, first4, whole)
	}
	pixel := layoutunit.New(1)
	for _, c := range []struct {
		available   layoutunit.LayoutUnit
		breakOffset int
		width       layoutunit.LayoutUnit
	}{
		// The entire string fits.
		{whole, 56, whole},
		// Breaks between words.
		{first4, 22, first4},
		{first4.Add(layoutunit.New(10)), 22, first4},
		{first4.Sub(pixel), 13, first3},
		{first3, 13, first3},
		{first3.Sub(pixel), 8, first2},
		{first2, 8, first2},
		{first2.Sub(pixel), 4, first1},
		{first1, 4, first1},
		// It cannot break earlier.
		{first1.Sub(pixel), 4, first1},
	} {
		line, result := b.line(0, c.available)
		if result.BreakOffset != c.breakOffset || line.SnappedWidth() != c.width {
			t.Errorf("available %v: break at %d, width %v, want %d and %v", c.available.Float64(), result.BreakOffset, line.SnappedWidth().Float64(), c.breakOffset, c.width.Float64())
		}
	}
}

// ShapeLineLatinMultiLine.
func TestShapingLineBreakerShapeLineLatinMultiLine(t *testing.T) {
	const text = "Line breaking test case."
	b, shape := latinBreaker(t, text, LineBreakNormal, 0)
	first, midThird := shape(0, 4).SnappedWidth(), shape(0, 16).SnappedWidth()
	for _, c := range []struct {
		start       int
		available   layoutunit.LayoutUnit
		breakOffset int
	}{
		{0, b.result.SnappedWidth().Sub(layoutunit.New(1)), 18},
		{0, first, 4},
		{0, midThird, 13},
		{13, midThird, 24},
	} {
		if _, result := b.line(c.start, c.available); result.BreakOffset != c.breakOffset {
			t.Errorf("from %d, available %v: break at %d, want %d", c.start, c.available.Float64(), result.BreakOffset, c.breakOffset)
		}
	}
}

// ShapeLineLatinBreakAll.
func TestShapingLineBreakerShapeLineLatinBreakAll(t *testing.T) {
	const text = "Testing break type-break all."
	b, shape := latinBreaker(t, text, LineBreakBreakAll, 0)
	midpoint := shape(0, 16).SnappedWidth()

	line, result := b.line(0, midpoint)
	if result.BreakOffset != 16 || line.SnappedWidth() != midpoint {
		t.Errorf("first line: break at %d, width %v, want 16 and %v", result.BreakOffset, line.SnappedWidth().Float64(), midpoint.Float64())
	}
	line, result = b.line(16, b.result.SnappedWidth())
	if result.BreakOffset != 29 || midpoint.Less(line.SnappedWidth()) {
		t.Errorf("second line: break at %d, width %v, want 29 and at most %v", result.BreakOffset, line.SnappedWidth().Float64(), midpoint.Float64())
	}
}

// ShapeLineZeroAvailableWidth.
func TestShapingLineBreakerShapeLineZeroAvailableWidth(t *testing.T) {
	const text = "Testing overflow line break."
	b, _ := latinBreaker(t, text, LineBreakNormal, 0)
	for _, c := range [][2]int{{0, 7}, {8, 16}, {17, 21}, {22, 28}} {
		if _, result := b.line(c[0], layoutunit.Zero); result.BreakOffset != c[1] {
			t.Errorf("from %d: break at %d, want %d", c[0], result.BreakOffset, c[1])
		}
	}
}

// ShapeLineRangeEndMidWord.
func TestShapingLineBreakerShapeLineRangeEndMidWord(t *testing.T) {
	b, _ := latinBreaker(t, "Mid word", LineBreakNormal, 2)
	line, result := b.line(0, layoutunit.MaxValue)
	if result.BreakOffset != 2 || line.Width() != b.result.Width {
		t.Errorf("break at %d, width %v, want 2 and %v", result.BreakOffset, line.Width(), b.result.Width)
	}
}

// ShapeLineWithLucidaFont, in the Latin font of these tests: a line that
// ends at spaces ends before them, whether they fit or not.
func TestShapingLineBreakerShapeLineBeforeSpace(t *testing.T) {
	//            012345678901234567890123456789012345
	const text = "Lorem ipsum, consexx porttitxx. xxx"
	b, shape := latinBreaker(t, text, LineBreakNormal, 35)
	segment1, segment2 := shape(13, 31), shape(13, 32)
	for _, available := range []layoutunit.LayoutUnit{segment1.SnappedWidth(), segment2.SnappedWidth()} {
		line, result := b.line(13, available)
		if result.BreakOffset != 31 || line.Width() != segment1.Width {
			t.Errorf("available %v: break at %d, width %v, want 31 and %v", available.Float64(), result.BreakOffset, line.Width(), segment1.Width)
		}
	}
}

// breakPositionsByNext is BreakPositionsByNext
// (shaping_line_breaker_test.cc:97-107): every break position
// nextBreakOpportunity gives, asked at each character of text.
func breakPositionsByNext(b *ShapingLineBreaker, text string) (positions []int) {
	for _, i := range runeIndexToByteOffsets(text) {
		next := b.nextBreakOpportunity(i, 0, len(text)).offset
		if len(positions) == 0 || positions[len(positions)-1] != next {
			positions = append(positions, next)
		}
	}
	return positions
}

// breakPositionsByPrevious is BreakPositionsByPrevious
// (shaping_line_breaker_test.cc:110-121).
func breakPositionsByPrevious(b *ShapingLineBreaker, text string) (positions []int) {
	offsets := runeIndexToByteOffsets(text)
	for _, i := range slices.Backward(offsets[1:]) {
		previous := b.previousBreakOpportunity(i, 0).offset
		if previous != 0 && (len(positions) == 0 || positions[len(positions)-1] != previous) {
			positions = append(positions, previous)
		}
	}
	slices.Reverse(positions)
	return positions
}

// BreakOpportunityTest, Next and Previous.
func TestShapingLineBreakerBreakOpportunity(t *testing.T) {
	for _, c := range []struct {
		text                   string
		want                   []int
		wantSoftHyphenDisabled []int
	}{
		{"x y z", []int{2, 4, 5}, nil},
		{"y\u00ADz", []int{3, 4}, []int{4}},
		{"\u00ADz", []int{2, 3}, []int{3}},
		{"y\u00AD", []int{3}, []int{3}},
		{"\u00AD\u00ADz", []int{4, 5}, []int{5}},
	} {
		iterator := NewLazyLineBreakIterator(c.text, "", LineBreakNormal)
		breaker := newTestBreaker(t, fontShaper(latinFont(), c.text, geometry.DirectionLTR), iterator, nil, 0, len(c.text)).ShapingLineBreaker
		check := func(name string, want []int) {
			if got := breakPositionsByNext(breaker, c.text); !slices.Equal(got, want) {
				t.Errorf("%q, %s: by next %v, want %v", c.text, name, got, want)
			}
			if got := breakPositionsByPrevious(breaker, c.text); !slices.Equal(got, want) {
				t.Errorf("%q, %s: by previous %v, want %v", c.text, name, got, want)
			}
		}
		check("soft hyphens enabled", c.want)
		if c.wantSoftHyphenDisabled != nil {
			iterator.EnableSoftHyphen(false)
			check("soft hyphens disabled", c.wantSoftHyphenDisabled)
		}
	}
}

// A break opportunity after spaces tells where the text before them ends
// (:186-191 and :205-210), stepping over whole characters (FindNonHangableEnd,
// :74-85), the ideographic space included (IsBreakableSpace, :38-41).
func TestShapingLineBreakerNonHangableRunEnd(t *testing.T) {
	for _, c := range []struct {
		text           string
		previous, next int
		offset, runEnd int
		hasRunEnd      bool
	}{
		{"ab  cd", 5, 2, 4, 2, true},
		{"ab\u3000\u3000cd", 9, 2, 8, 2, true},
		{"ab\u3000 cd", 7, 5, 6, 2, true},
		{"  ab", 3, 1, 2, 0, true},
		{"ab-cd", 4, 1, 3, 0, false},
	} {
		b := stickyBreaker(t, c.text, geometry.DirectionLTR, NewLazyLineBreakIterator(c.text, "", LineBreakNormal), nil, 0, 0)
		want := breakOpportunity{offset: c.offset, nonHangableRunEnd: c.runEnd, hasNonHangableRunEnd: c.hasRunEnd}
		if got := b.previousBreakOpportunity(c.previous, 0); got != want {
			t.Errorf("%q: previous of %d %+v, want %+v", c.text, c.previous, got, want)
		}
		if got := b.nextBreakOpportunity(c.next, 0, len(c.text)); got != want {
			t.Errorf("%q: next of %d %+v, want %+v", c.text, c.next, got, want)
		}
	}
}

// The paths of ShapeLine that a text of one font does not reach by itself,
// with the widths and the reshaped ranges worked out by hand from
// stickyShaper's rules. Right to left gives the same lines.
func TestShapingLineBreakerShapeLine(t *testing.T) {
	raw := func(px, less int64) layoutunit.LayoutUnit {
		return layoutunit.FromRaw(px*layoutunit.FixedPointDenominator - less)
	}
	type result = ShapingLineBreakerResult
	for _, c := range []struct {
		name                 string
		text                 string
		breakType            LineBreakType
		everySpace           bool // BreakAfterEverySpace
		rangeStart, rangeEnd int  // the breaker's result; all the text when both are 0
		start                int
		wrapped              bool // SetLineStart(start)
		afterForcedBreak     bool
		dontReshapeEnd       bool
		noResultIfOverflow   bool
		available            layoutunit.LayoutUnit
		want                 result
		width                float64
		calls                []breakerCall
	}{
		// "abcDEf" is 10, 10, 10, 8, 9 (unsafe), 10.
		{name: "a reshaped line end that does not fit moves the break back (:575-579)",
			text: "abcDEf", breakType: LineBreakBreakCharacter, available: layoutunit.New(38),
			want: result{BreakOffset: 3}, width: 30, calls: []breakerCall{{3, 4, ShapeOptions{}}}},
		{name: "a reshaped line end that fits exactly (:566-572)",
			text: "abcDEf", breakType: LineBreakBreakCharacter, available: layoutunit.New(40),
			want: result{BreakOffset: 4}, width: 40, calls: []breakerCall{{3, 4, ShapeOptions{}}}},
		{name: "a reshaped line end one unit too wide (:566-572)",
			text: "abcDEf", breakType: LineBreakBreakCharacter, available: raw(40, 1),
			want: result{BreakOffset: 3}, width: 30, calls: []breakerCall{{3, 4, ShapeOptions{}}}},
		// "É" is two bytes: 10, 10, 10, 8, 9 (unsafe), 10.
		{name: "the break moves back by a character, not by a byte (:577)",
			text: "abcÉEf", breakType: LineBreakBreakCharacter, available: layoutunit.New(38),
			want: result{BreakOffset: 3}, width: 30, calls: []breakerCall{{3, 5, ShapeOptions{}}}},

		// "abCDefgh" is 10, 10, 8, 9 (unsafe), 10, 10, 10, 10.
		{name: "the start of a wrapped line is reshaped (:310-327)",
			text: "abCDefgh", breakType: LineBreakBreakCharacter, start: 3, wrapped: true, available: layoutunit.New(30),
			want: result{BreakOffset: 6}, width: 30, calls: []breakerCall{{3, 4, lineStartOptions}}},
		{name: "the available space shrinks by what the reshaped start grew (:322-326)",
			text: "abCDefgh", breakType: LineBreakBreakCharacter, start: 3, wrapped: true, available: raw(30, 1),
			want: result{BreakOffset: 5}, width: 20, calls: []breakerCall{{3, 4, lineStartOptions}}},
		{name: "a break at the first safe offset reshapes the line whole (:513)",
			text: "abCDefgh", breakType: LineBreakBreakCharacter, start: 3, wrapped: true, available: layoutunit.New(15),
			want: result{BreakOffset: 4}, width: 10, calls: []breakerCall{{3, 4, lineStartOptions}, {3, 4, lineStartOptions}}},
		{name: "a start that is not the line's is not reshaped (:93-97)",
			text: "abCDefgh", breakType: LineBreakBreakCharacter, start: 3, available: layoutunit.New(29),
			want: result{BreakOffset: 6}, width: 29},
		{name: "a line start after a forced break is not reshaped (shaping_line_breaker.h:105-107)",
			text: "abCDefgh", breakType: LineBreakBreakCharacter, start: 3, wrapped: true, afterForcedBreak: true, available: layoutunit.New(29),
			want: result{BreakOffset: 6}, width: 29},

		// "abCDEf" is 10, 10, 8, 7 (unsafe), 9 (unsafe), 10.
		{name: "a break before the first safe offset reshapes the line whole (:511-526)",
			text: "abCDEf", breakType: LineBreakBreakCharacter, start: 3, wrapped: true, available: layoutunit.New(10),
			want: result{BreakOffset: 4}, width: 10, calls: []breakerCall{{3, 5, lineStartOptions}, {3, 4, lineStartOptions}}},
		{name: "no safe offset between the start and the break (:552-556)",
			text: "abCDEf", breakType: LineBreakBreakCharacter, start: 3, available: layoutunit.New(10),
			want: result{BreakOffset: 4}, width: 10, calls: []breakerCall{{3, 4, ShapeOptions{}}}},
		{name: "nothing fits: the line overflows (:587-600)",
			text: "abCDEf", breakType: LineBreakBreakCharacter, start: 3, available: layoutunit.New(9),
			want: result{BreakOffset: 4, IsOverflow: true}, width: 10, calls: []breakerCall{{3, 4, ShapeOptions{}}, {3, 4, ShapeOptions{}}}},
		// As in Blink: the line end is shaped by then.
		{name: "an overflow that only shaping the line end again shows gives a line with SetNoResultIfOverflow too (:587)",
			text: "abCDEf", breakType: LineBreakBreakCharacter, start: 3, noResultIfOverflow: true, available: layoutunit.New(9),
			want: result{BreakOffset: 4, IsOverflow: true}, width: 10, calls: []breakerCall{{3, 4, ShapeOptions{}}, {3, 4, ShapeOptions{}}}},

		// "zAB CdE FGh" is 10, 8, 7 (unsafe), 7 (unsafe), 9 (unsafe), 10, 8,
		// 7 (unsafe), 7 (unsafe), 9 (unsafe), 10.
		{name: "the reshaped line start is dropped when the break moves before its end (:552-556)",
			text: "zAB CdE FGh", start: 2, wrapped: true, available: layoutunit.New(43),
			want: result{BreakOffset: 3}, width: 10,
			calls: []breakerCall{{2, 5, lineStartOptions}, {6, 7, ShapeOptions{}}, {2, 3, ShapeOptions{}}}},

		// "abC De" is 10, 10, 8, 7 (unsafe), 9 (unsafe), 10.
		{name: "a break after a space ends the line before it, reshaped (:503-508)",
			text: "abC De", available: layoutunit.New(50),
			want: result{BreakOffset: 3}, width: 30, calls: []breakerCall{{2, 3, ShapeOptions{}}}},
		{name: "a candidate at a space takes the next opportunity (:423-433)",
			text: "abC De", available: layoutunit.New(30),
			want: result{BreakOffset: 3}, width: 30, calls: []breakerCall{{2, 3, ShapeOptions{}}}},
		{name: "a first word that does not fit overflows (:587-600)",
			text: "abC De", available: layoutunit.New(29),
			want: result{BreakOffset: 3, IsOverflow: true}, width: 30, calls: []breakerCall{{2, 3, ShapeOptions{}}, {2, 3, ShapeOptions{}}}},
		{name: "SetDontReshapeEndIfAtSpace keeps the end at a space as shaped (:497-501)",
			text: "abC De", dontReshapeEnd: true, available: layoutunit.New(50),
			want: result{BreakOffset: 3}, width: 28},
		{name: "breaking after every space keeps the space on the line (:402-406, :503-508)",
			text: "abC De", everySpace: true, available: layoutunit.New(50),
			want: result{BreakOffset: 4}, width: 37, calls: []breakerCall{{2, 4, ShapeOptions{}}}},

		// "ab   cd" is 10, 10, 8, 7 (unsafe), 9 (unsafe), 10, 10.
		{name: "a line of spaces only has trailing spaces (:454-466)",
			text: "ab   cd", start: 2,
			want: result{BreakOffset: 5, HasTrailingSpaces: true}, width: 24},
		{name: "ideographic spaces are trailing spaces too (:38-41, :454-466)",
			text: "\u3000\u3000あ",
			want: result{BreakOffset: 6, HasTrailingSpaces: true}, width: 20},
		{name: "a line before spaces only is one character of them (:503-508)",
			text: "\u3000\u3000あい", available: layoutunit.New(25),
			want: result{BreakOffset: 3}, width: 10},

		// The result is "defgh" of "abc defgh ij", and "abc  " of "abc  def".
		{name: "all that is left of the result fits (:378-391)",
			text: "abc defgh ij", rangeStart: 4, rangeEnd: 9, start: 6, available: layoutunit.New(100),
			want: result{BreakOffset: 9}, width: 30},
		{name: "an overflowing line ends where the result ends (:407-422, :472-492)",
			text: "abc defgh ij", rangeStart: 4, rangeEnd: 9, start: 6, available: layoutunit.New(15),
			want: result{BreakOffset: 9, IsOverflow: true}, width: 30},
		{name: "spaces at the end of the result hang (:472-492)",
			text: "abc  def", rangeEnd: 5, available: layoutunit.New(35),
			want: result{BreakOffset: 3}, width: 30},
		// "abC  " is 10, 10, 8, 7 (unsafe), 9 (unsafe).
		{name: "a line that ends where the result ends is not reshaped there (:478-483, :503-508)",
			text: "abC  def", rangeEnd: 5, available: layoutunit.New(35),
			want: result{BreakOffset: 3}, width: 28},
		// "abCDE" is 10, 10, 8, 7 (unsafe), 9 (unsafe).
		{name: "no safe offset from the reshaped start to the end of the result (:378-391, :685-687)",
			text: "abCDE", start: 3, wrapped: true, available: layoutunit.New(100),
			want: result{BreakOffset: 5}, width: 17, calls: []breakerCall{{3, 5, lineStartOptions}}},

		// No break is allowed between the ideographic space and ")".
		{name: "no opportunity at the candidate space nor before it: overflow (:434-447)",
			text: "ab\u3000)cd ef", available: layoutunit.New(25),
			want: result{BreakOffset: 8, IsOverflow: true}, width: 60},
		{name: "no opportunity at the candidate space: the previous one (:434-447)",
			text: "x ab\u3000)cd ef", available: layoutunit.New(45),
			want: result{BreakOffset: 1}, width: 10},
		{name: "the next opportunity is not looked for after the end of the result (:420-425)",
			text: "ab\u3000)cd ef", rangeEnd: 5, available: layoutunit.New(25),
			want: result{BreakOffset: 2}, width: 20},

		{name: "a break after a soft hyphen is hyphenated (:221-228)",
			text: "abc\u00ADdef ghi", available: layoutunit.New(65),
			want: result{BreakOffset: 5, IsHyphenated: true}, width: 40},
		{name: "a break elsewhere is not hyphenated",
			text: "abc\u00ADdef ghi", available: layoutunit.New(75),
			want: result{BreakOffset: 8}, width: 70},
		{name: "a result that fits and ends with a soft hyphen is hyphenated (:214-219, :284-300)",
			text: "ab\u00AD", available: layoutunit.MaxValue,
			want: result{BreakOffset: 4, IsHyphenated: true}, width: 30},
	} {
		for _, direction := range bothDirections {
			iterator := NewLazyLineBreakIterator(c.text, "", c.breakType)
			if c.everySpace {
				iterator.SetBreakSpace(BreakAfterEverySpace)
			}
			b := stickyBreaker(t, c.text, direction, iterator, nil, c.rangeStart, c.rangeEnd)
			if c.wrapped {
				b.SetLineStart(c.start)
			}
			if c.afterForcedBreak {
				b.SetIsAfterForcedBreak(true)
			}
			if c.dontReshapeEnd {
				b.SetDontReshapeEndIfAtSpace()
			}
			if c.noResultIfOverflow {
				b.SetNoResultIfOverflow()
			}
			b.checkLine(fmt.Sprintf("%s, %v", c.name, direction), c.start, c.available, c.want, c.width, c.calls)
		}
	}
}

// A result whose start is not safe to break at, as one shaped in the context
// of the text before it: the start of a wrapped line is shaped again, also
// when the result fits (:286-291), and the start of the text never is
// (IsStartOfWrappedLine, shaping_line_breaker.h:105-107).
func TestShapingLineBreakerUnsafeResultStart(t *testing.T) {
	const text = "abcdef"
	for _, c := range []struct {
		name  string
		start int
		width float64
		calls []breakerCall
	}{
		{name: "the start of the text", start: 0, width: 60},
		{name: "the start of a wrapped line", start: 2, width: 40, calls: []breakerCall{{2, 3, lineStartOptions}}},
	} {
		for _, direction := range bothDirections {
			b := stickyBreaker(t, text, direction, NewLazyLineBreakIterator(text, "", LineBreakNormal), nil, c.start, 0)
			b.result.AddUnsafeToBreak([]int{c.start})
			b.SetLineStart(c.start)
			b.checkLine(fmt.Sprintf("%s, %v", c.name, direction), c.start, layoutunit.New(100), ShapingLineBreakerResult{BreakOffset: len(text)}, c.width, c.calls)
		}
	}
}

// trimFont is a font whose full-width punctuation can be halved, with trim.
func trimFont(t *testing.T, trim css.TextSpacingTrim) *Font {
	t.Helper()
	return notoCJKFont(t, "halt").WithTextSpacingTrim(trim)
}

// trimBreaker is a breaker of result, which shape gives for text in font, with
// the characters at offsets marked as unsafe to break before.
func trimBreaker(t *testing.T, font *Font, text string, result *ShapeResult, shape shapeFunc, offsets ...int) *testBreaker {
	if len(offsets) > 0 {
		result.AddUnsafeToBreak(offsets)
	}
	return newTestBreakerOfResult(t, result, NewLazyLineBreakIterator(text, "", LineBreakNormal), nil, font, shape)
}

// HanKerningCloseUnsafe: the closing punctuation the line can end with is not
// safe to break before. The font without it cannot halve it.
func TestShapingLineBreakerHanKerningCloseUnsafe(t *testing.T) {
	for _, font := range []*Font{latinFont(), trimFont(t, css.TextSpacingTrimNormal)} {
		for _, text := range []string{"x）あ", "x）"} {
			const start, end = 1, len("x）")
			shape := optionsShaper(font, text, geometry.DirectionLTR)
			result := shape(0, len(text), ShapeOptions{})
			result.AddUnsafeToBreak([]int{start})
			// Blink adds the offset to this one too, where it is the start.
			part := result.SubRange(start, len(text))
			part.AddUnsafeToBreak([]int{start})
			part.EnsurePositionData()
			available := part.CachedPositionForOffset(end - start).Sub(layoutunit.New(1))
			for _, result := range []*ShapeResult{result, part} {
				b := trimBreaker(t, font, text, result, shape)
				line, got := b.line(start, available)
				if got.BreakOffset != end || line.StartIndex() != start || line.EndIndex() != end || line.NumCharacters() != end-start {
					t.Errorf("%q, a result from %d: result %+v, line %d-%d of %d bytes, want %d-%d", text, result.StartIndex(), got, line.StartIndex(), line.EndIndex(), line.NumCharacters(), start, end)
				}
				if !slices.Contains(b.calls, breakerCall{start, end, halfEndOptions}) {
					t.Errorf("%q, a result from %d: shaped %+v, which does not try to halve the end", text, result.StartIndex(), b.calls)
				}
			}
		}
	}
}

// HanKerningEndAtUnsafeStart.
func TestShapingLineBreakerHanKerningEndAtUnsafeStart(t *testing.T) {
	font := trimFont(t, css.TextSpacingTrimNormal)
	for _, text := range []string{"。）", "。）国"} {
		const start, end = len("。"), len("。）")
		shape := optionsShaper(font, text, geometry.DirectionLTR)
		for _, lineStart := range []int{0, start} {
			b := trimBreaker(t, font, text, shape(0, len(text), ShapeOptions{}), shape)
			b.SetLineStart(lineStart)
			line, got := b.line(start, layoutunit.New(breakerFontSize/2))
			if want := (ShapingLineBreakerResult{BreakOffset: end}); got != want || line.NumCharacters() != end-start || line.Width() != breakerFontSize/2 {
				t.Errorf("%q, line start %d: result %+v, %d bytes of width %v, want %+v, %d and %v", text, lineStart, got, line.NumCharacters(), line.Width(), want, end-start, breakerFontSize/2)
			}
		}
	}
}

// Full-width punctuation is halved at the start of a wrapped line and at the end
// of a line that would not have room for it otherwise (:93-111, :284-388,
// :511-526). The lines are those of the pages in Chrome 159 with the same
// widths, in units of the font size, and with the same characters unsafe to
// break before, by a font that kerns them.
func TestShapingLineBreakerHanKerning(t *testing.T) {
	const (
		normal     = css.TextSpacingTrimNormal
		spaceFirst = css.TextSpacingTrimSpaceFirst
		trimStart  = css.TextSpacingTrimTrimStart
		spaceAll   = css.TextSpacingTrimSpaceAll
		c          = len("国")
	)
	halfBoth := ShapeOptions{IsLineStart: true, HanKerningStart: true, HanKerningEnd: true}
	for _, tc := range []struct {
		name  string
		text  string
		trims []css.TextSpacingTrim
		// The offsets are of characters.
		start      int
		wrapped    bool // a line starts at start, after another one
		afterForce bool // that is after a forced break
		part       bool // the breaker has the result from start on only
		unsafe     []int
		available  float64
		want       string
		overflow   bool
		calls      []breakerCall
	}{
		{name: "end", text: "国国国）国", trims: []css.TextSpacingTrim{normal, spaceFirst, trimStart},
			available: 3.5, want: "国国国）*", calls: []breakerCall{{3 * c, 4 * c, halfEndOptions}}},
		{name: "end, too wide by a pixel", text: "国国国）国", trims: []css.TextSpacingTrim{normal, spaceFirst, trimStart},
			available: 3.5 - 1.0/breakerFontSize, want: "国国", calls: []breakerCall{{3 * c, 4 * c, halfEndOptions}}},
		{name: "end that fits as it is", text: "国国国）国", trims: []css.TextSpacingTrim{normal}, available: 4, want: "国国国）"},
		{name: "end, space-all", text: "国国国）国", trims: []css.TextSpacingTrim{spaceAll}, available: 3.5, want: "国国"},
		{name: "no end after a full stop", text: "国国国。国", trims: []css.TextSpacingTrim{normal}, available: 3.5, want: "国国"},
		{name: "no end after an opening one", text: "国国国（国", trims: []css.TextSpacingTrim{normal}, available: 3.5, want: "国国国"},
		{name: "end of the text", text: "国国国）", trims: []css.TextSpacingTrim{normal},
			available: 3.5, want: "国国国）*", calls: []breakerCall{{3 * c, 4 * c, halfEndOptions}}},
		{name: "end where no break is allowed", text: "国国国）、国", trims: []css.TextSpacingTrim{normal}, available: 3.5, want: "国国"},
		{name: "end after another closing one", text: "国国国））国", trims: []css.TextSpacingTrim{normal},
			available: 4, want: "国国国）*）*", calls: []breakerCall{{3 * c, 5 * c, halfEndOptions}}},

		{name: "start", text: "国（国国国国", trims: []css.TextSpacingTrim{spaceFirst, trimStart}, start: 1, wrapped: true,
			available: 3.5, want: "（*国国国", calls: []breakerCall{{1 * c, 2 * c, halfStartOptions}}},
		{name: "start, too wide by a pixel", text: "国（国国国国", trims: []css.TextSpacingTrim{spaceFirst, trimStart}, start: 1, wrapped: true,
			available: 3.5 - 1.0/breakerFontSize, want: "（*国国", calls: []breakerCall{{1 * c, 2 * c, halfStartOptions}}},
		{name: "start, normal", text: "国（国国国国", trims: []css.TextSpacingTrim{normal, spaceAll}, start: 1, wrapped: true,
			available: 3.5, want: "（国国"},
		{name: "start after a forced break", text: "国（国国国国", trims: []css.TextSpacingTrim{spaceFirst, trimStart}, start: 1, wrapped: true, afterForce: true,
			available: 3.5, want: "（国国"},
		{name: "start of an item in the line", text: "国（国国国国", trims: []css.TextSpacingTrim{spaceFirst, trimStart}, start: 1,
			available: 3.5, want: "（国国"},
		{name: "start, to the end of the text", text: "国（国国国", trims: []css.TextSpacingTrim{trimStart}, start: 1, wrapped: true,
			available: 3.5, want: "（*国国国", calls: []breakerCall{{1 * c, 2 * c, halfStartOptions}}},
		{name: "start of a result that fits", text: "国（国", trims: []css.TextSpacingTrim{trimStart}, start: 1, wrapped: true, part: true,
			available: 9, want: "（*国", calls: []breakerCall{{1 * c, 2 * c, halfStartOptions}}},
		{name: "start, the only character", text: "国（", trims: []css.TextSpacingTrim{trimStart}, start: 1, wrapped: true, part: true,
			available: 0.5, want: "（*", calls: []breakerCall{{1 * c, 2 * c, halfStartOptions}}},
		{name: "start, two of them", text: "国（（国国", trims: []css.TextSpacingTrim{trimStart}, start: 1, wrapped: true,
			available: 2, want: "（*（*国", calls: []breakerCall{{1 * c, 3 * c, halfStartOptions}}},

		{name: "start and end", text: "国（国国）国国", trims: []css.TextSpacingTrim{trimStart}, start: 1, wrapped: true,
			available: 3, want: "（*国国）*", calls: []breakerCall{{1 * c, 2 * c, halfStartOptions}, {4 * c, 5 * c, halfEndOptions}}},
		{name: "end, shaped from the start on", text: "国（国）国国", trims: []css.TextSpacingTrim{normal}, start: 1, wrapped: true, unsafe: []int{1, 2, 3},
			available: 2.5, want: "（国）*", calls: []breakerCall{{1 * c, 4 * c, lineStartOptions}, {1 * c, 4 * c, ShapeOptions{IsLineStart: true, HanKerningEnd: true}}}},
		// The end is held against the space that halving the start left, though
		// it is shaped with the start here: the line is too wide.
		{name: "start and end, shaped as one", text: "国（国）国国", trims: []css.TextSpacingTrim{trimStart}, start: 1, wrapped: true, unsafe: []int{2, 3},
			available: 1.5, want: "（*国）*", calls: []breakerCall{{1 * c, 4 * c, halfStartOptions}, {1 * c, 4 * c, halfBoth}}},
		{name: "start and end, shaped as one, to the end of the text", text: "国（国）", trims: []css.TextSpacingTrim{trimStart}, start: 1, wrapped: true, unsafe: []int{2, 3},
			available: 1.5, want: "（*国）*", calls: []breakerCall{{1 * c, 4 * c, halfStartOptions}, {1 * c, 4 * c, halfBoth}}},
		// The start of a paragraph is not halved again with the end, so the
		// line has no room for it.
		{name: "the start of the paragraph and the end, shaped as one", text: "（国）国国", trims: []css.TextSpacingTrim{trimStart}, unsafe: []int{1, 2},
			available: 2.25, want: "（*国）", overflow: true, calls: []breakerCall{{0, 3 * c, halfEndOptions}}},
	} {
		for _, trim := range tc.trims {
			t.Run(fmt.Sprintf("%s/%s", tc.name, trim), func(t *testing.T) {
				font := trimFont(t, trim)
				shape := optionsShaper(font, tc.text, geometry.DirectionLTR)
				start, from := tc.start*c, 0
				if tc.part {
					from = start
				}
				result := shape(from, len(tc.text), ShapeOptions{IsLineStart: from == 0, HanKerningStart: from == 0 && trim == trimStart && strings.HasPrefix(tc.text, "（")})
				unsafe := make([]int, len(tc.unsafe))
				for i, character := range tc.unsafe {
					unsafe[i] = character * c
				}
				b := trimBreaker(t, font, tc.text, result, shape, unsafe...)
				if tc.wrapped {
					b.SetLineStart(start)
					b.SetIsAfterForcedBreak(tc.afterForce)
				}
				line, got := b.line(start, layoutunit.FromFloat64Floor(tc.available*breakerFontSize))
				if halved := halvedCharacters(line.CreateShapeResult(), tc.text, breakerFontSize); halved != tc.want {
					t.Errorf("line %s, want %s", halved, tc.want)
				}
				end := start + len(strings.ReplaceAll(tc.want, "*", ""))
				if want := (ShapingLineBreakerResult{BreakOffset: end, IsOverflow: tc.overflow}); got != want {
					t.Errorf("result %+v, want %+v", got, want)
				}
				if !slices.Equal(b.calls, tc.calls) {
					t.Errorf("shaped %+v, want %+v", b.calls, tc.calls)
				}
			})
		}
	}
}

// ShapeLineAt halves the start of a wrapped line, and not the end (:696-728).
func TestShapingLineBreakerHanKerningShapeLineAt(t *testing.T) {
	const text = "国（国国）国"
	const c = len("国")
	for _, tc := range []struct {
		trim   css.TextSpacingTrim
		unsafe []int
		want   string
		calls  []breakerCall
	}{
		{css.TextSpacingTrimTrimStart, nil, "（*国国）", []breakerCall{{c, 2 * c, halfStartOptions}}},
		{css.TextSpacingTrimSpaceFirst, []int{2 * c, 3 * c, 4 * c, 5 * c}, "（*国国）", []breakerCall{{c, 5 * c, halfStartOptions}}},
		{css.TextSpacingTrimNormal, nil, "（国国）", nil},
	} {
		font := trimFont(t, tc.trim)
		shape := optionsShaper(font, text, geometry.DirectionLTR)
		b := trimBreaker(t, font, text, shape(0, len(text), ShapeOptions{}), shape, tc.unsafe...)
		b.SetLineStart(c)
		if got := halvedCharacters(b.lineAt(c, 5*c).CreateShapeResult(), text, breakerFontSize); got != tc.want || !slices.Equal(b.calls, tc.calls) {
			t.Errorf("%s: line %s, shaped %+v, want %s and %+v", tc.trim, got, b.calls, tc.want, tc.calls)
		}
	}
}

// A break before the first safe offset has the line shaped whole, without the
// reshaped line start. When that does not fit either, the overflowing line
// breaks after the first safe offset again and needs the reshaped line start
// back: Blink's DCHECKs at :620-625 and :653 say that no text is missing.
func TestShapingLineBreakerOverflowAfterBreakBeforeFirstSafe(t *testing.T) {
	const text = "ab-cd-ef"
	for _, direction := range bothDirections {
		// "b-c" is a ligature of advance 10, unsafe to break before and
		// inside, and its characters without the others are 20 each. The
		// second hyphen is 4 narrower before an "e", which is unsafe to
		// break before. All the other advances are 10.
		shape := func(start, end int) *ShapeResult {
			run := ShapeResultRun{FontPath: "ligature", StartIndex: start, NumCharacters: end - start}
			hasLigature := start <= 1 && end >= 4
			for i := start; i < end; i++ {
				glyph := ShapeResultGlyph{Glyph: uint32(text[i]), CharacterIndex: i, Advance: 10}
				switch {
				case i == 1 && hasLigature:
					glyph.unsafeToBreakBefore = i > start
				case (i == 2 || i == 3) && hasLigature:
					glyph.Advance = 0
					glyph.unsafeToBreakBefore = true
				case i >= 1 && i <= 3:
					glyph.Advance = 20
				case i == 5 && end > 6:
					glyph.Advance = 6
				case i == 6:
					glyph.unsafeToBreakBefore = i > start
				}
				run.Glyphs = append(run.Glyphs, glyph)
			}
			return resultOfRun(run, direction)
		}
		b := newTestBreaker(t, shape, NewLazyLineBreakIterator(text, "", LineBreakNormal), nil, 0, len(text))
		b.SetLineStart(1)
		b.checkLine(fmt.Sprint(direction), 1, layoutunit.New(28), ShapingLineBreakerResult{BreakOffset: 6, IsOverflow: true}, 30, []breakerCall{
			{1, 4, lineStartOptions},
			{5, 6, ShapeOptions{}}, // 30 wide
			{1, 3, ShapeOptions{}}, // 40 wide
			{5, 6, ShapeOptions{}},
		})
	}
}

// A result that fits whole is returned before anything is looked up in it
// (:284-300 come before EnsurePositionData, :304).
func TestShapingLineBreakerWholeResult(t *testing.T) {
	const text = "abC De"
	for _, direction := range bothDirections {
		b := stickyBreaker(t, text, direction, NewLazyLineBreakIterator(text, "", LineBreakNormal), nil, 0, 0)
		b.checkLine(fmt.Sprint(direction), 0, b.result.SnappedWidth(), ShapingLineBreakerResult{BreakOffset: 6}, 54, nil)
		if b.result.characterPosition != nil {
			t.Errorf("%v: position data computed for a result that fits whole", direction)
		}
	}
}

// With SetNoResultIfOverflow a line that overflows is not shaped, at both
// places that find the overflow before the line end is shaped again
// (:413-418 and :442-445).
func TestShapingLineBreakerNoResultIfOverflow(t *testing.T) {
	for _, c := range []struct {
		text      string
		breakType LineBreakType
		start     int
		available int
	}{
		{"abcdef ghi", LineBreakNormal, 0, 30},
		{"ab\u3000)cd ef", LineBreakNormal, 0, 25},
	} {
		for _, direction := range bothDirections {
			b := stickyBreaker(t, c.text, direction, NewLazyLineBreakIterator(c.text, "", c.breakType), nil, 0, 0)
			if b.NoResultIfOverflow() {
				t.Errorf("%q: NoResultIfOverflow is set from the start", c.text)
			}
			b.SetNoResultIfOverflow()
			var result ShapingLineBreakerResult
			line := b.ShapeLine(c.start, layoutunit.New(c.available), &result)
			if line != nil || !result.IsOverflow || !b.NoResultIfOverflow() {
				t.Errorf("%q, %v: line %v, overflow %v, NoResultIfOverflow %v, want no line, true and true", c.text, direction, line, result.IsOverflow, b.NoResultIfOverflow())
			}
			// A line that does not overflow is shaped all the same.
			if _, result := b.line(c.start, layoutunit.MaxValue); result.BreakOffset != len(c.text) || result.IsOverflow {
				t.Errorf("%q, %v: with all the space, result %+v", c.text, direction, result)
			}
		}
	}
}

// ShapeLineAt (:696-728).
func TestShapingLineBreakerShapeLineAt(t *testing.T) {
	for _, c := range []struct {
		name           string
		text           string
		start, end     int
		wrapped        bool
		dontReshapeEnd bool
		width          float64
		calls          []breakerCall
	}{
		// "aBCdEFg" is 10, 8, 9 (unsafe), 10, 8, 9 (unsafe), 10.
		{name: "safe at both ends", text: "aBCdEFg", end: 3, width: 27},
		{name: "unsafe end", text: "aBCdEFg", end: 2, width: 20, calls: []breakerCall{{1, 2, ShapeOptions{}}}},
		{name: "unsafe start that is not the line's", text: "aBCdEFg", start: 2, end: 4, width: 19},
		{name: "unsafe start and end", text: "aBCdEFg", start: 2, end: 5, wrapped: true, width: 30,
			calls: []breakerCall{{2, 3, lineStartOptions}, {4, 5, ShapeOptions{}}}},
		{name: "no safe offset inside", text: "aBCdEFg", start: 2, end: 3, wrapped: true, width: 10,
			calls: []breakerCall{{2, 3, lineStartOptions}}},
		// "abCDEf" is 10, 10, 8, 7 (unsafe), 9 (unsafe), 10.
		{name: "no safe offset before the end (:707-710)", text: "abCDEf", start: 3, end: 4, wrapped: true, width: 10,
			calls: []breakerCall{{3, 4, lineStartOptions}}},
		{name: "no safe offset from a start that is not the line's to the end (:720)", text: "abCDEf", start: 3, end: 4, width: 10,
			calls: []breakerCall{{3, 4, ShapeOptions{}}}},
		// "abC De" is 10, 10, 8, 7 (unsafe), 9 (unsafe), 10.
		{name: "end at a space", text: "abC De", end: 4, width: 37, calls: []breakerCall{{2, 4, ShapeOptions{}}}},
		{name: "end at a space, not to be reshaped", text: "abC De", end: 4, dontReshapeEnd: true, width: 35},
		{name: "end not at a space, with SetDontReshapeEndIfAtSpace", text: "abC De", end: 3, dontReshapeEnd: true, width: 30,
			calls: []breakerCall{{2, 3, ShapeOptions{}}}},
	} {
		for _, direction := range bothDirections {
			b := stickyBreaker(t, c.text, direction, NewLazyLineBreakIterator(c.text, "", LineBreakNormal), nil, 0, 0)
			if c.wrapped {
				b.SetLineStart(c.start)
			}
			if c.dontReshapeEnd {
				b.SetDontReshapeEndIfAtSpace()
			}
			b.checkView(fmt.Sprintf("%s, %v", c.name, direction), b.lineAt(c.start, c.end), c.start, c.end, c.width, c.calls)
		}
	}
}

// Kerning makes offsets unsafe in a real font: the line's ends are shaped
// again, and the line is what shaping it alone gives.
func TestShapingLineBreakerKerning(t *testing.T) {
	const text = "AVAVA To We office"
	b, shape := latinBreaker(t, text, LineBreakNormal, 0)
	if previous, next := b.result.PreviousSafeToBreakOffset(6), b.result.NextSafeToBreakOffset(9); previous != 0 || next != 11 {
		t.Fatalf("safe offsets %d before 6 and %d after 9, want 0 and 11: the font does not kern as this test needs", previous, next)
	}
	line := b.lineAt(0, 6)
	alone := shape(0, 6)
	b.checkView("AVAVA", line, 0, 6, alone.Width, []breakerCall{{0, 6, ShapeOptions{}}})
	b.checkGlyphs("AVAVA", line, alone)

	whole := shape(0, len(text))
	whole.EnsurePositionData()
	b.SetLineStart(9)
	b.checkLine("We office", 9, layoutunit.MaxValue, ShapingLineBreakerResult{BreakOffset: 18},
		shape(9, 11).Width+whole.CachedWidth(11, 18).Float64(), []breakerCall{{9, 11, lineStartOptions}})
}

// Arabic letters join, so a break between two of them changes both: the
// first line is as its letters in their forms at a line end, and the second
// starts with a letter shaped as the first of its line.
func TestShapingLineBreakerArabicJoining(t *testing.T) {
	const (
		text = "عائلة" // 5 letters of 2 bytes
		// The first four letters as they join without the fifth: initial
		// ain, final alef, initial yeh with hamza, final lam.
		reference = "\uFECB\uFE8E\uFE8B\uFEE0"
	)
	font := naskhFont(t)
	shape := fontShaper(font, text, geometry.DirectionRTL)
	b := newTestBreaker(t, shape, NewLazyLineBreakIterator(text, "ar", LineBreakBreakCharacter), nil, 0, len(text))
	if previous, next := b.result.PreviousSafeToBreakOffset(8), b.result.NextSafeToBreakOffset(8); previous != 4 || next != 10 {
		t.Fatalf("safe offsets %d before 8 and %d after it, want 4 and 10: the font does not join as this test needs", previous, next)
	}
	want := fontShaper(font, reference, geometry.DirectionRTL)(0, len(reference))

	line := b.checkLine("first line", 0, want.SnappedWidth(), ShapingLineBreakerResult{BreakOffset: 8}, want.Width, []breakerCall{{4, 8, ShapeOptions{}}})
	b.checkGlyphs("first line, against the reference", line, want)
	b.checkGlyphs("first line, against the line shaped alone", line, shape(0, 8))

	b.SetLineStart(8)
	last := shape(8, 10)
	line = b.checkLine("second line", 8, layoutunit.MaxValue, ShapingLineBreakerResult{BreakOffset: 10}, last.Width, []breakerCall{{8, 10, lineStartOptions}})
	b.checkGlyphs("second line", line, last)
}

// Words of right-to-left text break as those of left-to-right text do: the
// available space is measured from the right (FlipRtl, :33-36, :307-308 and
// :332-336).
func TestShapingLineBreakerRightToLeftWords(t *testing.T) {
	for _, c := range []struct {
		name                string
		text                string
		font                *Font
		firstWord, twoWords int // the offsets after the first and the second word
		afterTwoWords       int // the offset of the third word
	}{
		{"Hebrew", "שלום עולם טוב", latinFont(), 8, 17, 18},
		{"Arabic", "عائلة كبيرة جدا", naskhFont(t), 10, 21, 22},
	} {
		shape := fontShaper(c.font, c.text, geometry.DirectionRTL)
		b := newTestBreaker(t, shape, NewLazyLineBreakIterator(c.text, "", LineBreakNormal), nil, 0, len(c.text))
		if len(b.result.Runs) != 1 || !b.result.Runs[0].RTL {
			t.Fatalf("%s: %d runs, want one from right to left", c.name, len(b.result.Runs))
		}
		two := shape(0, c.twoWords)
		whole := shape(0, len(c.text))
		whole.EnsurePositionData()
		first := whole.CachedWidth(0, c.firstWord).Float64()
		pixel := layoutunit.New(1)

		b.checkLine(c.name+", all fits", 0, b.result.SnappedWidth(), ShapingLineBreakerResult{BreakOffset: len(c.text)}, whole.Width, nil)
		for name, available := range map[string]layoutunit.LayoutUnit{
			", two words fit":           two.SnappedWidth(),
			", one pixel less than all": b.result.SnappedWidth().Sub(pixel),
		} {
			line := b.checkLine(c.name+name, 0, available, ShapingLineBreakerResult{BreakOffset: c.twoWords}, two.Width, nil)
			b.checkGlyphs(c.name+name, line, two)
		}
		b.checkLine(c.name+", one pixel less than two words", 0, two.SnappedWidth().Sub(pixel), ShapingLineBreakerResult{BreakOffset: c.firstWord}, first, nil)
		b.checkLine(c.name+", no space", 0, layoutunit.Zero, ShapingLineBreakerResult{BreakOffset: c.firstWord, IsOverflow: true}, first, nil)
		// The second line starts at the third word.
		b.SetLineStart(c.afterTwoWords)
		b.checkLine(c.name+", last word", c.afterTwoWords, layoutunit.MaxValue, ShapingLineBreakerResult{BreakOffset: len(c.text)},
			whole.CachedWidth(c.afterTwoWords, len(c.text)).Float64(), nil)
	}
}

// ShapeLine with a hyphenation dictionary: a word that does not fit breaks
// at its last hyphenation point that does (Hyphenate, :113-175), unless the
// rules of ShouldHyphenate (:48-61) keep it whole. Each character is 10 wide.
func TestShapingLineBreakerHyphenation(t *testing.T) {
	type result = ShapingLineBreakerResult
	for _, c := range []struct {
		locale    string
		text      string
		start     int
		available int
		want      result
		width     float64
	}{
		// ex-am-ple hy-phen-a-tion break-ing
		{"en-us", "example hyphenation breaking", 0, 150, result{BreakOffset: 15, IsHyphenated: true}, 150},
		{"en-us", "example hyphenation breaking", 0, 149, result{BreakOffset: 14, IsHyphenated: true}, 140},
		{"en-us", "example hyphenation breaking", 0, 139, result{BreakOffset: 10, IsHyphenated: true}, 100},
		// One letter is less than the shortest prefix: the break before the
		// word, which the hyphenation path does not move before the space.
		{"en-us", "example hyphenation breaking", 0, 99, result{BreakOffset: 8}, 80},
		{"en-us", "example hyphenation breaking", 0, 79, result{BreakOffset: 7}, 70},
		{"en-us", "example hyphenation breaking", 0, 70, result{BreakOffset: 7}, 70},
		{"en-us", "example hyphenation breaking", 0, 69, result{BreakOffset: 4, IsHyphenated: true}, 40},
		// Overflow takes the first hyphenation point.
		{"en-us", "example hyphenation breaking", 0, 0, result{BreakOffset: 2, IsOverflow: true, IsHyphenated: true}, 20},
		// The last word of a paragraph is not hyphenated, unless it is the
		// first one too.
		{"en-us", "example hyphenation", 0, 150, result{BreakOffset: 8}, 80},
		{"en-us", "example hyphenation   ", 0, 150, result{BreakOffset: 8}, 80},
		{"en-us", "hyphenation", 0, 75, result{BreakOffset: 7, IsHyphenated: true}, 70},
		{"en-us", " hyphenation", 0, 85, result{BreakOffset: 8, IsHyphenated: true}, 80},
		// The first word of a line is hyphenated wherever the line starts.
		{"en-us", "example hyphenation", 8, 75, result{BreakOffset: 15, IsHyphenated: true}, 70},
		// Bü-cher-re-gal: "ü" is two bytes.
		{"de", "Bücherregal", 0, 85, result{BreakOffset: 9, IsHyphenated: true}, 80},
		{"de", "Bücherregal", 0, 79, result{BreakOffset: 7, IsHyphenated: true}, 60},
		{"de", "Bücherregal", 0, 25, result{BreakOffset: 3, IsHyphenated: true}, 20},
	} {
		for _, direction := range bothDirections {
			b := stickyBreaker(t, c.text, direction, NewLazyLineBreakIterator(c.text, c.locale, LineBreakNormal), hyphenationOf(t, c.locale), 0, 0)
			b.checkLine(fmt.Sprintf("%q from %d, available %d, %v", c.text, c.start, c.available, direction), c.start, layoutunit.New(c.available), c.want, c.width, nil)
		}
	}
}

// The break opportunities with a hyphenation dictionary
// (PreviousBreakOpportunity and NextBreakOpportunity, :177-212, through
// Hyphenate, :113-175): they never tell where the text before spaces ends.
func TestShapingLineBreakerHyphenationOpportunity(t *testing.T) {
	const (
		english = "hyphenation breaking test" // hy-phen-a-tion break-ing
		german  = "Größenänderung"            // Grö-ßen-än-de-rung, 17 bytes
	)
	for _, c := range []struct {
		locale, text string
		previous     bool
		offset       int
		want         int
		hyphenated   bool
	}{
		{"en-us", english, true, 7, 7, true},
		{"en-us", english, true, 5, 2, true},
		// Before the shortest prefix: the break before the word.
		{"en-us", english, true, 1, 0, false},
		{"en-us", english, false, 1, 2, true},
		{"en-us", english, false, 3, 6, true},
		// After the last hyphenation point: the end of the word.
		{"en-us", english, false, 8, 11, false},
		// At the end of the word, and at its start.
		{"en-us", english, false, 11, 11, false},
		{"en-us", english, true, 12, 12, false},
		{"en-us", english, true, 17, 17, true},
		// Less than the shortest suffix is left.
		{"en-us", english, false, 19, 20, false},
		{"de", german, true, 10, 8, true},
		{"de", german, true, 8, 8, true},
		{"de", german, true, 6, 4, true},
		{"de", german, false, 4, 4, true},
		{"de", german, false, 6, 8, true},
	} {
		b := stickyBreaker(t, c.text, geometry.DirectionLTR, NewLazyLineBreakIterator(c.text, c.locale, LineBreakNormal), hyphenationOf(t, c.locale), 0, 0)
		name, got := "next", b.nextBreakOpportunity(c.offset, 0, len(c.text))
		if c.previous {
			name, got = "previous", b.previousBreakOpportunity(c.offset, 0)
		}
		if want := (breakOpportunity{offset: c.want, isHyphenated: c.hyphenated}); got != want {
			t.Errorf("%q: %s of %d %+v, want %+v", c.text, name, c.offset, got, want)
		}
	}
}

// ApplySpacing drops a result's position data: the breaker computes it again
// (:304 and :700) and breaks by the spaced widths.
func TestShapingLineBreakerAfterApplySpacing(t *testing.T) {
	const text = "abcdef"
	for _, direction := range bothDirections {
		// spaced is a breaker of a result that lost its position data.
		spaced := func() *testBreaker {
			b := stickyBreaker(t, text, direction, NewLazyLineBreakIterator(text, "", LineBreakBreakCharacter), nil, 0, 0)
			b.result.EnsurePositionData()
			b.result.ApplySpacing(testSpacing(t, text, false), 0)
			return b
		}
		b := spaced()
		if want := 6 * (10.0 + testLetterSpacing); b.result.Width != want {
			t.Fatalf("%v: spaced width %v, want %v", direction, b.result.Width, want)
		}
		// 40 is four letters without spacing and three with it.
		b.checkLine(fmt.Sprint(direction), 0, layoutunit.New(40), ShapingLineBreakerResult{BreakOffset: 3}, 39, nil)

		b = spaced()
		b.checkView(fmt.Sprint(direction), b.lineAt(1, 3), 1, 3, 26, nil)
	}
}

// A line fits by the difference of two positions, each rounded up to a
// LayoutUnit, so it can be wider than the available space by less than one.
func TestShapingLineBreakerFitsByRoundedPositions(t *testing.T) {
	const text = "ab"
	b := stickyBreaker(t, text, geometry.DirectionLTR, NewLazyLineBreakIterator(text, "", LineBreakBreakAll), nil, 0, 0)
	spacing := NewShapeResultSpacing(text, false)
	spacing.SetSpacing(1.0/128, 0)
	b.result.ApplySpacing(spacing, 0)
	// In LayoutUnits of 1/64: "ab" is 1281 and "a" 640.5, rounded up to 641,
	// so "b" counts as 640, which is 10 pixels, and fits.
	line := b.checkLine("b", 1, layoutunit.New(10), ShapingLineBreakerResult{BreakOffset: 2}, 10+1.0/128, nil)
	if got, want := line.SnappedWidth(), layoutunit.FromRaw(641); got != want {
		t.Errorf("snapped width %v, want %v", got.Float64(), want.Float64())
	}
}

// What holds for every line ShapeLine gives, checked over random texts,
// break rules, ranges and available widths:
//   - the break is after the start, not after the end of the result, and
//     not inside a character or between a letter and its combining mark;
//   - the line is the text from the start to the break, so that the lines
//     of repeated calls cover the result without gaps;
//   - the ranges it shapes again are inside the line's part of the result;
//   - a line of trailing spaces is spaces only;
//   - a line fits the available width, unless it is marked as overflow or
//     as trailing spaces, or its start was shaped again (see
//     ShapingLineBreakerResult.IsOverflow).
//
// ShapeLineAt's line of the same range is held to the second and the third.
func TestShapingLineBreakerInvariants(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	english := hyphenationOf(t, "en-us")
	sticky := func(_ *Font, text string, direction geometry.Direction) shapeFunc {
		return withoutOptions(stickyShaper(text, direction))
	}
	punctuation := []string{"国", "国", "（", "「", "）", "」", "。", "、", "・", "a", " ", "\u3000"}
	rightToLeft := []geometry.Direction{geometry.DirectionRTL}
	font := latinFont()
	for _, source := range []struct {
		name       string
		tokens     []string
		directions []geometry.Direction
		font       *Font
		shaper     func(*Font, string, geometry.Direction) shapeFunc
		rounds     int
	}{
		{"sticky", []string{"a", "b", "C", "D", "E", " ", " ", "é", "a\u0301", "\u00AD", "-", "あ", "\u3000", ")", "example", "hyphenation"},
			bothDirections, font, sticky, 3000},
		{"Latin", []string{"A", "V", "T", "o", "W", "e", "f", "i", " ", " ", "é", "\u00AD", "-", "office", "hyphenation"},
			[]geometry.Direction{geometry.DirectionLTR}, font, optionsShaper, 200},
		{"Hebrew", []string{"ש", "ל", "ו", "ם", "ע", "ט", "ב", " ", " "}, rightToLeft, font, optionsShaper, 100},
		{"Arabic", []string{"ع", "ا", "ئ", "ل", "ة", "ك", "ب", "ي", "ر", "ج", "د", " ", " "}, rightToLeft, naskhFont(t), optionsShaper, 200},
		{"punctuation", punctuation, bothDirections, trimFont(t, css.TextSpacingTrimNormal), optionsShaper, 1000},
		{"punctuation, trim-start", punctuation, bothDirections, trimFont(t, css.TextSpacingTrimTrimStart), optionsShaper, 1000},
	} {
		for round := range source.rounds {
			var builder strings.Builder
			boundaries := []int{0}
			for range 1 + random.IntN(12) {
				builder.WriteString(source.tokens[random.IntN(len(source.tokens))])
				boundaries = append(boundaries, builder.Len())
			}
			text := builder.String()
			direction := source.directions[random.IntN(len(source.directions))]
			breakType := []LineBreakType{LineBreakNormal, LineBreakBreakAll, LineBreakBreakCharacter}[random.IntN(3)]
			iterator := NewLazyLineBreakIterator(text, "en", breakType)
			if random.IntN(4) == 0 {
				iterator.SetBreakSpace(BreakAfterEverySpace)
			}
			if random.IntN(6) == 0 {
				iterator.EnableSoftHyphen(false)
			}
			var hyphenation *Hyphenation
			if random.IntN(3) == 0 {
				hyphenation = english
			}
			rangeStart, rangeEnd := 0, len(text)
			if random.IntN(3) == 0 {
				i := random.IntN(len(boundaries) - 1)
				rangeStart, rangeEnd = boundaries[i], boundaries[i+1+random.IntN(len(boundaries)-1-i)]
			}
			wrapped, afterForcedBreak, dontReshapeEnd := random.IntN(2) == 0, random.IntN(8) == 0, random.IntN(4) == 0
			name := fmt.Sprintf("%s round %d: %q %d-%d, %v, break type %v, break space %v, soft hyphens %v, dictionary %v, wrapped %v, after forced break %v, no reshape at space %v",
				source.name, round, text, rangeStart, rangeEnd, direction, breakType, iterator.BreakSpace(), iterator.IsSoftHyphenEnabled(), hyphenation != nil, wrapped, afterForcedBreak, dontReshapeEnd)

			// isBoundary reports an offset that cuts no character and no
			// letter from its mark.
			isBoundary := func(offset int) bool {
				if offset == len(text) {
					return true
				}
				c, _ := utf8.DecodeRuneInString(text[offset:])
				return utf8.RuneStart(text[offset]) && !unicode.Is(unicode.Mn, c)
			}
			shapeRange := source.shaper(source.font, text, direction)
			result := shapeRange(rangeStart, rangeEnd, ShapeOptions{})
			start, startReshaped := rangeStart, false
			breaker := NewShapingLineBreaker(result, iterator, hyphenation, source.font, breakerDescription, func(from, to int, options ShapeOptions) *ShapeResult {
				if from < start || to > rangeEnd || from >= to || !isBoundary(from) || !isBoundary(to) {
					t.Fatalf("%s: line from %d: shapes %d-%d", name, start, from, to)
				}
				startReshaped = startReshaped || options.IsLineStart
				return shapeRange(from, to, options)
			})
			if afterForcedBreak {
				breaker.SetIsAfterForcedBreak(true)
			}
			if dontReshapeEnd {
				breaker.SetDontReshapeEndIfAtSpace()
			}
			for start < rangeEnd {
				if wrapped {
					breaker.SetLineStart(start)
				}
				available := layoutunit.FromRaw(random.Int64N(int64(result.SnappedWidth().Raw()) + 5*layoutunit.FixedPointDenominator))
				startReshaped = false
				var out ShapingLineBreakerResult
				line := breaker.ShapeLine(start, available, &out)
				at := fmt.Sprintf("%s: line from %d, available %v: %+v", name, start, available.Float64(), out)
				if line == nil {
					t.Fatalf("%s: no line", at)
				}
				if out.BreakOffset <= start || out.BreakOffset > rangeEnd || !isBoundary(out.BreakOffset) {
					t.Fatalf("%s: break not after the start, after the end %d, or inside a cluster", at, rangeEnd)
				}
				if line.StartIndex() != start || line.EndIndex() != out.BreakOffset || line.NumCharacters() != out.BreakOffset-start {
					t.Fatalf("%s: line %d-%d of %d bytes", at, line.StartIndex(), line.EndIndex(), line.NumCharacters())
				}
				if out.HasTrailingSpaces && strings.ContainsFunc(text[start:out.BreakOffset], func(c rune) bool { return !IsBreakableSpace(c) && !IsOtherSpaceSeparator(c) }) {
					t.Fatalf("%s: trailing spaces, but %q", at, text[start:out.BreakOffset])
				}
				if !out.IsOverflow && !out.HasTrailingSpaces && !startReshaped && line.Width() > available.Float64() {
					t.Fatalf("%s: width %v does not fit", at, line.Width())
				}
				if line := breaker.ShapeLineAt(start, out.BreakOffset); line.StartIndex() != start || line.EndIndex() != out.BreakOffset || line.NumCharacters() != out.BreakOffset-start {
					t.Fatalf("%s: ShapeLineAt gives %d-%d of %d bytes", at, line.StartIndex(), line.EndIndex(), line.NumCharacters())
				}
				start = out.BreakOffset
			}
		}
	}
}
