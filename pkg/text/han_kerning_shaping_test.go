package text

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"unicode"

	"louis14/pkg/css"
	"louis14/pkg/geometry"

	"mazarin/textshape"
)

// The tests in this file are of HanKerning in the shaper (HarfBuzzShaper::
// ShapeSegment, fonts/shaping/harfbuzz_shaper.cc:893-1086 @
// feb46ee808abee961e9321277b70b55697d3f8ad): what is halved is what Chrome
// 159.0.8154.59 halves, measured with the same fonts.

// hanKernedShape is a text to shape, or the part between the two "|" of it.
type hanKernedShape struct {
	text        string
	fonts       []simpleFontData
	description FontDescription
	trim        css.TextSpacingTrim
	direction   geometry.Direction
	options     ShapeOptions
}

// shape returns the result, and the whole text.
func (s hanKernedShape) shape() (*ShapeResult, string) {
	before, rest, isPart := strings.Cut(s.text, "|")
	text, start, end := s.text, 0, len(s.text)
	if isPart {
		part, after, _ := strings.Cut(rest, "|")
		text, start, end = before+part+after, len(before), len(before)+len(part)
	}
	var fonts []*fontData
	for _, font := range s.fonts {
		fonts = append(fonts, simpleFontDataOf(font.platformData.fontPath))
	}
	description := s.description
	description.Size = testFontSize
	shaper := NewHarfBuzzShaper(text)
	segments := shaper.segments(description.Orientation, start, end)
	return shaper.ShapeSegments(&Font{fontFallbackList: listOf(fonts...), textSpacingTrim: s.trim}, description, s.direction, start, end, segments, s.options), text
}

func (s hanKernedShape) halved(t *testing.T) string {
	t.Helper()
	result, text := s.shape()
	checkConsistency(t, result)
	return halvedCharacters(result, text, testFontSize)
}

// halvedCharacters returns the characters of result, which is of text in a font
// of size, each with a "*" after it if it is half an em long, and with its length
// if that is neither half an em nor one: but not that of an ASCII character,
// which is what its font has.
func halvedCharacters(result *ShapeResult, text string, size float64) string {
	var b strings.Builder
	for _, cluster := range result.Clusters() {
		b.WriteString(text[cluster.Start:cluster.End])
		switch {
		case text[cluster.Start] <= unicode.MaxASCII:
		case nearlyEqual(cluster.Advance, size/2):
			b.WriteByte('*')
		case !nearlyEqual(cluster.Advance, size):
			fmt.Fprintf(&b, "<%.4g>", cluster.Advance)
		}
	}
	return b.String()
}

func (s hanKernedShape) check(t *testing.T, want string) {
	t.Helper()
	if got := s.halved(t); got != want {
		t.Errorf("%q, %+v, %q, %+v: %s, want %s", s.text, s.description, s.trim, s.options, got, want)
	}
}

// Each full-width pair, at each value of the property and in each direction of
// the line.
func TestHarfBuzzShaper_HanKerningPairs(t *testing.T) {
	font := []simpleFontData{notoCJKData(t, "halt", testFontSize)}
	for _, orientation := range allOrientations {
		for _, want := range []string{
			"国（国", "国）*）国", "（（*国", "国）（*国", "国、「*国", "国。*」国", "国・（*国", "国：（*国", "「『*国",
			"国」*。国", "国）国（国", "国　（*国", "国）*）", "（国", "国。*。国", "国（「*国", "国）*、*。国",
		} {
			shape := hanKernedShape{text: strings.ReplaceAll(want, "*", ""), fonts: font}
			shape.description.Orientation = orientation
			for _, trim := range []css.TextSpacingTrim{"", css.TextSpacingTrimNormal, css.TextSpacingTrimSpaceFirst, css.TextSpacingTrimTrimStart} {
				shape.trim = trim
				shape.check(t, want)
			}
			shape.direction = geometry.DirectionRTL
			shape.check(t, want)
			shape.trim = css.TextSpacingTrimSpaceAll
			shape.check(t, shape.text)
		}
	}
}

// The first and the last character of the shaped range: they are halved by the
// character beside the range, but not by the one before a line, or whatever they
// are when the options say so.
func TestHarfBuzzShaper_HanKerningRange(t *testing.T) {
	font := []simpleFontData{notoCJKData(t, "halt", testFontSize)}
	for _, orientation := range allOrientations {
		for _, tc := range []struct {
			text    string
			options ShapeOptions
			want    string
		}{
			{"国）|（国|", ShapeOptions{}, "（*国"},
			{"国）|（国|", ShapeOptions{IsLineStart: true}, "（国"},
			{"|国）|）国", ShapeOptions{}, "国）*"},
			{"|国）|（国", ShapeOptions{}, "国）"},
			{"（国）", ShapeOptions{}, "（国）"},
			{"（国）", ShapeOptions{HanKerningStart: true}, "（*国）"},
			{"（国）", ShapeOptions{HanKerningEnd: true}, "（国）*"},
			{"国|（国）|国", ShapeOptions{IsLineStart: true, HanKerningStart: true, HanKerningEnd: true}, "（*国）*"},
			// More characters before the range than HarfBuzz has as context.
			{"国国国国国国国）|（国国国国国国）（国）|）国国国国国国国", ShapeOptions{}, "（*国国国国国国）（*国）*"},
		} {
			hanKernedShape{
				text: tc.text, fonts: font, options: tc.options, description: FontDescription{Orientation: orientation},
			}.check(t, tc.want)
		}
	}
}

// The options are for the edges of the range, not for those of the segments in
// it, nor for those of the parts that a fallback font shapes: the Latin font
// shapes the A, and has none of the other characters.
func TestHarfBuzzShaper_HanKerningParts(t *testing.T) {
	halt := notoCJKData(t, "halt", testFontSize)
	latin := fontDataAt(bundled("LiberationSerif-Regular.ttf"), testFontSize)
	all := ShapeOptions{IsLineStart: true, HanKerningStart: true, HanKerningEnd: true}
	const text = "（国）あ）A（国（国）"
	for _, tc := range []struct {
		fonts   []simpleFontData
		options ShapeOptions
		want    string
	}{
		{[]simpleFontData{halt}, ShapeOptions{}, "（国）あ）A（国（国）"},
		{[]simpleFontData{latin, halt}, all, "（*国）あ）A（国（国）*"},
	} {
		hanKernedShape{text: text, fonts: tc.fonts, options: tc.options}.check(t, tc.want)
	}
}

// A pair with one character in the first font and the other in the next one:
// the first font keeps its type of a character for the fonts after it
// (HanKerning::PrepareFallback). The first font has no 漢; Blink's
// text-spacing-trim-fallback-002.html has it so. Nor has it the full-width colon:
// a （ after that stays full-width, as the first font shapes it.
func TestHarfBuzzShaper_HanKerningFallback(t *testing.T) {
	first, next := notoCJKData(t, "halt-min", testFontSize), notoCJKData(t, "halt", testFontSize)
	for _, want := range []string{"国）*）（*（*国", "国。*」国", "国、「*国", "国）（*国：（国"} {
		hanKernedShape{text: strings.ReplaceAll(want, "*", ""), fonts: []simpleFontData{first, next}}.check(t, want)
	}
	// The offsets in the queue are those of the whole text.
	hanKernedShape{text: "国国）|（国。」国、|「国", fonts: []simpleFontData{first, next}}.check(t, "（*国。*」国、")
}

// The author's features go before the property's: the ones that set the widths
// themselves turn it off, in both directions of the line, and chws, which these
// fonts do not have, does not.
func TestHarfBuzzShaper_HanKerningOwnFeatures(t *testing.T) {
	font := []simpleFontData{notoCJKData(t, "halt", testFontSize)}
	const text = "国）（国（"
	for _, tc := range []struct {
		orientation css.FontOrientation
		feature     textshape.FontFeature
		want        string
	}{
		{css.FontOrientationHorizontal, ff("halt", 1), "国）*（*国（*"},
		{css.FontOrientationHorizontal, ff("halt", 0), "国）（*国（"},
		{css.FontOrientationHorizontal, ff("palt", 0), "国）（*国（"},
		{css.FontOrientationHorizontal, ff("chws", 0), "国）（*国（"},
		{css.FontOrientationHorizontal, ff("chws", 1), "国）（*国（"},
		{css.FontOrientationHorizontal, ff("kern", 0), "国）（*国（"},
		// It does nothing in a horizontal line but to turn the property off.
		{css.FontOrientationHorizontal, ff("vhal", 1), "国）（国（"},
		{css.FontOrientationVerticalUpright, ff("vhal", 1), "国）*（*国（*"},
		{css.FontOrientationVerticalUpright, ff("vhal", 0), "国）（*国（"},
		{css.FontOrientationVerticalUpright, ff("vchw", 0), "国）（*国（"},
		{css.FontOrientationVerticalUpright, ff("halt", 1), "国）（国（"},
		{css.FontOrientationVerticalMixed, ff("vhal", 1), "国）*（*国（*"},
	} {
		features := []textshape.FontFeature{tc.feature}
		hanKernedShape{text: text, fonts: font, description: FontDescription{Orientation: tc.orientation, Features: features}}.check(t, tc.want)
		if features[0] != tc.feature {
			t.Errorf("the caller's feature is now %+v", features[0])
		}
	}
}

// A font with the feature chws, or vchw in a vertical line, kerns the pairs
// inside a run itself. It is on unless the value is space-all or the author sets
// the widths (FontFeatureRange::FromFontDescription, fonts/shaping/
// font_features.cc:197-228 @ feb46ee808abee961e9321277b70b55697d3f8ad). The
// feature of these fonts halves every full-width punctuation mark.
func TestHarfBuzzShaper_ContextualSpacing(t *testing.T) {
	horizontal, vertical := contextualSpacingData(t, "palt", "chws"), contextualSpacingData(t, "vpal", "vchw")
	const text, byFont, plain = "国）（国（", "国）*（*国（*", "国）（国（"
	for _, tc := range []struct {
		orientation css.FontOrientation
		trim        css.TextSpacingTrim
		features    []textshape.FontFeature
		want        string
	}{
		{css.FontOrientationHorizontal, "", nil, byFont},
		{css.FontOrientationHorizontal, css.TextSpacingTrimTrimStart, nil, byFont},
		{css.FontOrientationHorizontal, css.TextSpacingTrimSpaceAll, nil, plain},
		{css.FontOrientationHorizontal, css.TextSpacingTrimSpaceAll, []textshape.FontFeature{ff("chws", 1)}, byFont},
		{css.FontOrientationHorizontal, "", []textshape.FontFeature{ff("liga", 0)}, byFont},
		{css.FontOrientationHorizontal, "", []textshape.FontFeature{ff("chws", 0)}, plain},
		{css.FontOrientationHorizontal, "", []textshape.FontFeature{ff("halt", 0)}, byFont},
		// halt alone halves them: with chws too there would be nothing left.
		{css.FontOrientationHorizontal, "", []textshape.FontFeature{ff("halt", 1)}, byFont},
		{css.FontOrientationVerticalRotated, "", nil, byFont},
		{css.FontOrientationVerticalUpright, "", nil, byFont},
		{css.FontOrientationVerticalMixed, "", nil, byFont},
		{css.FontOrientationVerticalUpright, css.TextSpacingTrimSpaceAll, nil, plain},
		{css.FontOrientationVerticalUpright, "", []textshape.FontFeature{ff("vchw", 0)}, plain},
		{css.FontOrientationVerticalUpright, "", []textshape.FontFeature{ff("vhal", 1)}, byFont},
	} {
		font := vertical
		if tc.orientation == css.FontOrientationHorizontal || tc.orientation == css.FontOrientationVerticalRotated {
			font = horizontal
		}
		hanKernedShape{text: text, fonts: []simpleFontData{font}, trim: tc.trim, description: FontDescription{
			Orientation: tc.orientation, Features: tc.features,
		}}.check(t, tc.want)
	}
}

// A character shaped alone with the features of AppendHanKerningFeatures is as
// wide as in the result, whether HanKerning or the font halved it there.
func TestShapeResult_AppendHanKerningFeatures(t *testing.T) {
	halt := notoCJKData(t, "halt", testFontSize)
	chws, vchw := contextualSpacingData(t, "palt", "chws"), contextualSpacingData(t, "vpal", "vchw")
	const text, trimmed, byFont = "国）（国（", "国）（*国（", "国）*（*国（*"
	for _, tc := range []struct {
		orientation css.FontOrientation
		font        simpleFontData
		features    []textshape.FontFeature
		want        string
	}{
		{css.FontOrientationHorizontal, halt, nil, trimmed},
		{css.FontOrientationHorizontal, chws, nil, byFont},
		{css.FontOrientationHorizontal, chws, []textshape.FontFeature{ff("chws", 1)}, byFont},
		{css.FontOrientationVerticalUpright, halt, nil, trimmed},
		{css.FontOrientationVerticalUpright, vchw, nil, byFont},
		{css.FontOrientationVerticalUpright, vchw, []textshape.FontFeature{ff("vchw", 1)}, byFont},
	} {
		shape := hanKernedShape{text: text, fonts: []simpleFontData{tc.font}, description: FontDescription{Orientation: tc.orientation, Features: tc.features}}
		shape.check(t, tc.want)
		result, _ := shape.shape()
		var alone strings.Builder
		for offset, c := range text {
			shape.text = string(c)
			shape.description.Features = result.AppendHanKerningFeatures(tc.features, shape.text, offset, false, tc.orientation == css.FontOrientationHorizontal)
			alone.WriteString(shape.halved(t))
		}
		if alone.String() != tc.want {
			t.Errorf("orientation %v, %+v: alone %s, want %s", tc.orientation, tc.features, alone.String(), tc.want)
		}
	}
}

// The features are for the characters of the whole string, wherever the shaper
// cuts it: at another script, font or unicode-range, with the few characters
// beside the part that it is given (withContext).
func TestShapeResult_AppendHanKerningFeaturesFarFromTheStart(t *testing.T) {
	fonts := []simpleFontData{notoCJKData(t, "halt", testFontSize)}
	for _, orientation := range []css.FontOrientation{css.FontOrientationHorizontal, css.FontOrientationVerticalUpright} {
		shape := hanKernedShape{text: "abcdefgh国）（国", fonts: fonts, description: FontDescription{Orientation: orientation}}
		want := shape.halved(t)
		if !strings.HasSuffix(want, "国）（*国") {
			t.Fatalf("orientation %v: %s", orientation, want)
		}
		result, _ := shape.shape()
		shape.description.Features = result.AppendHanKerningFeatures(nil, shape.text, 0, false, orientation == css.FontOrientationHorizontal)
		shape.trim = css.TextSpacingTrimSpaceAll
		shape.check(t, want)
	}
}

// A hidden character has no advance, which is not one that the font halved; the
// character it belongs to is halved on whichever side of it the hidden one is.
func TestShapeResult_AppendHanKerningFeaturesHiddenCharacter(t *testing.T) {
	font := contextualSpacingData(t, "palt", "chws")
	const text = "国）\u200d（国"
	for _, direction := range []geometry.Direction{geometry.DirectionLTR, geometry.DirectionRTL} {
		shape := hanKernedShape{text: text, fonts: []simpleFontData{font}, direction: direction}
		result, _ := shape.shape()
		if len(result.AppendHanKerningFeatures(nil, "）", strings.Index(text, "）"), false, true)) == 0 {
			t.Errorf("direction %v: the bracket is not halved: %s", direction, shape.halved(t))
		}

		shape.trim = css.TextSpacingTrimSpaceAll
		result, _ = shape.shape()
		for _, run := range result.Runs {
			font.markContextuallySpaced(run.Glyphs, true)
			for _, g := range run.Glyphs {
				if g.isHanKerned {
					t.Errorf("direction %v: full-width text has a halved glyph %+v", direction, g)
				}
			}
		}
	}
}

// A halved opening bracket loses the half before its ink, so its glyph moves
// back by half an em; a closing one loses the half after it.
func TestHarfBuzzShaper_HanKerningGlyphOffsets(t *testing.T) {
	font := []simpleFontData{notoCJKData(t, "halt", testFontSize)}
	const text = "（）"
	for _, orientation := range allOrientations {
		glyphs := func(options ShapeOptions) []testGlyph {
			result, _ := hanKernedShape{text: text, fonts: font, options: options, description: FontDescription{Orientation: orientation}}.shape()
			return visualGlyphs(result)
		}
		full, halved := glyphs(ShapeOptions{}), glyphs(ShapeOptions{HanKerningStart: true, HanKerningEnd: true})
		if len(full) != 2 || len(halved) != 2 {
			t.Fatalf("orientation %v: %d and %d glyphs", orientation, len(full), len(halved))
		}
		upright := orientation == css.FontOrientationVerticalUpright || orientation == css.FontOrientationVerticalMixed
		for i, back := range []float64{testFontSize / 2, 0} {
			want := full[i]
			want.advance -= testFontSize / 2
			if upright {
				want.offsetY -= back
			} else {
				want.offsetX -= back
			}
			got := halved[i]
			if got.glyph != want.glyph || !nearlyEqual(got.advance, want.advance) ||
				math.Abs(got.offsetX-want.offsetX) > 1.0/32 || math.Abs(got.offsetY-want.offsetY) > 1.0/32 {
				t.Errorf("orientation %v, glyph %d: %+v, want %+v", orientation, i, got, want)
			}
		}
	}
}

// A line that starts between two characters that kern has to be shaped again
// there (ShapeResult::AddUnsafeToBreak). A bullet is before a character that is
// not safe to break before.
func TestHarfBuzzShaper_HanKerningUnsafeToBreak(t *testing.T) {
	font := []simpleFontData{notoCJKData(t, "halt", testFontSize)}
	for _, tc := range []struct {
		text string
		trim css.TextSpacingTrim
		want string
	}{
		{"国）（国））国", css.TextSpacingTrimNormal, "国）•（国）•）国"},
		{"国）（国））国", css.TextSpacingTrimSpaceAll, "国）（国））国"},
		// The offsets are those of the whole text, in the parts of all segments.
		{"国国|（国）（国A国）（国|国", css.TextSpacingTrimNormal, "（国）•（国A国）•（国"},
	} {
		result, text := hanKernedShape{text: tc.text, fonts: font, trim: tc.trim}.shape()
		start := result.StartIndex()
		var unsafe []int
		for offset := range text[start:result.EndIndex()] {
			if offset > 0 && result.NextSafeToBreakOffset(start+offset) != start+offset {
				unsafe = append(unsafe, offset)
			}
		}
		if got := withLineBreaks(text[start:result.EndIndex()], unsafe); got != tc.want {
			t.Errorf("%q, %s: %s, want %s", tc.text, tc.trim, got, tc.want)
		}
	}
}
