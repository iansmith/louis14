package text

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"

	"mazarin/textshape"

	"github.com/go-text/typesetting/language"
)

// setSubpixelPositioning sets the setting for the rest of the test.
func setSubpixelPositioning(t *testing.T, on bool) {
	t.Helper()
	before := SubpixelPositioning()
	t.Cleanup(func() { SetSubpixelPositioning(before) })
	SetSubpixelPositioning(on)
}

// roundedGlyphs is glyphs with advances and offsets in whole pixels.
func roundedGlyphs(glyphs []testGlyph) []testGlyph {
	rounded := slices.Clone(glyphs)
	for i := range rounded {
		g := &rounded[i]
		g.advance, g.offsetX, g.offsetY = math.Round(g.advance), math.Round(g.offsetX), math.Round(g.offsetY)
	}
	return rounded
}

// inBothSettings returns the glyphs shape gives with subpixel positioning and
// without it.
func inBothSettings(t *testing.T, shape func() []testGlyph) (on, off []testGlyph) {
	t.Helper()
	setSubpixelPositioning(t, true)
	on = shape()
	setSubpixelPositioning(t, false)
	off = shape()
	if len(on) == 0 || slices.Equal(on, roundedGlyphs(on)) {
		t.Fatalf("test premise: with subpixel positioning no position is fractional: %+v", on)
	}
	return on, off
}

// advancesOf is the advance of each glyph of result.
func advancesOf(result *ShapeResult) []float64 {
	var advances []float64
	for _, g := range visualGlyphs(result) {
		advances = append(advances, g.advance)
	}
	return advances
}

// Without subpixel positioning a glyph advances by its own width in whole
// pixels plus the kerning, rounded again. The advances are those of Chrome
// 159.0.8154.59, which has no subpixel positioning on Linux at a device scale
// of 1. At 20.4px and 13.3px the glyphs are those of a font opened at 20px and
// 13px.
func TestShape_WholePixelAdvances(t *testing.T) {
	useOwnFontSlots(t)
	setSubpixelPositioning(t, false)
	const serif, atkinson = "LiberationSerif-Regular.ttf", "AtkinsonHyperlegible-Regular.ttf"
	for _, tc := range []struct {
		font string
		size float64
		text string
		want []float64
	}{
		{serif, 16, "AVATAR To", []float64{10, 10, 10, 9, 12, 11, 4, 9, 8}},
		{serif, 16, "World", []float64{14, 8, 5, 4, 8}},
		{serif, 20.4, "AVATAR To", []float64{11, 11, 12, 10, 14, 13, 5, 11, 10}},
		{serif, 20.4, "World", []float64{17, 10, 7, 6, 10}},
		{serif, 13.3, "AVATAR To", []float64{7, 7, 8, 7, 9, 9, 3, 7, 7}},
		{serif, 13.3, "World", []float64{11, 7, 4, 4, 7}},
		{serif, 40, "AVATAR To", []float64{24, 24, 25, 21, 29, 27, 9, 21, 20}},
		{atkinson, 17, "AVATAR To", []float64{10, 9, 10, 8, 11, 11, 5, 8, 9}},
		{serif, 20.6, "10", []float64{11, 11}},
		{atkinson, 20.4, "AVATAR To", []float64{12, 11, 12, 10, 13, 12, 6, 9, 11}},
	} {
		var width float64
		for _, advance := range tc.want {
			width += advance
		}
		font := DefaultFontConfig().NewFontForPath(bundled(tc.font))
		result := font.Shape(tc.text, nil, tc.size, nil)
		if got := advancesOf(result); !slices.Equal(got, tc.want) || result.Width != width {
			t.Errorf("%s %vpx %q: advances %v, width %v, want %v, width %v", tc.font, tc.size, tc.text, got, result.Width, tc.want, width)
		}
		if got, _ := MeasureText(tc.text, tc.size, bundled(tc.font), nil); got.Float64() != width {
			t.Errorf("%s %vpx %q: MeasureText gives %v, want %v", tc.font, tc.size, tc.text, got.Float64(), width)
		}
		cumulative, ok := ShapeAdvances(tc.text, tc.size, bundled(tc.font), nil)
		if got := cumulative.SnappedWidth(0, len(tc.text)).Float64(); !ok || got != width {
			t.Errorf("%s %vpx %q: ShapeAdvances gives %v, want %v", tc.font, tc.size, tc.text, got, width)
		}
	}
}

// HarfBuzz makes a space character the font has no glyph for from the glyph of
// U+0020 and a width of its own: a part of the em, the width of a digit or of a
// full stop, or half that of U+0020. It is rounded as any glyph's. The widths are
// Chrome 159's.
func TestShape_WholePixelFallbackSpaces(t *testing.T) {
	useOwnFontSlots(t)
	setSubpixelPositioning(t, false)
	const spaces = "\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u202f\u205f\u3000"
	fontPath := bundled("AtkinsonHyperlegible-Regular.ttf")
	font := DefaultFontConfig().NewFontForPath(fontPath)
	for _, tc := range []struct {
		size float64
		want []float64
	}{
		{16, []float64{8, 16, 8, 16, 5, 4, 3, 10, 3, 3, 1, 2, 4, 16}},
		{17, []float64{9, 17, 9, 17, 6, 4, 3, 11, 3, 3, 1, 3, 4, 17}},
		{18, []float64{9, 18, 9, 18, 6, 5, 3, 12, 4, 4, 1, 3, 4, 18}},
		{20, []float64{10, 20, 10, 20, 7, 5, 3, 13, 4, 4, 1, 3, 4, 20}},
		{20.4, []float64{10, 20, 10, 20, 7, 5, 3, 13, 4, 4, 1, 3, 5, 20}},
		{24, []float64{12, 24, 12, 24, 8, 6, 4, 16, 5, 5, 2, 4, 5, 24}},
	} {
		for i, c := range []rune(spaces) {
			// After "é" the space's index among the characters is not its byte
			// offset.
			got := advancesOf(font.Shape("é"+string(c), nil, tc.size, nil))
			if len(got) != 2 || got[1] != tc.want[i] {
				t.Errorf("%vpx %U: advances %v, want %v for the space", tc.size, c, got, tc.want[i])
			}
		}
	}
}

// Small capitals are whole pixels wide without subpixel positioning, those of a
// font without them at the size they are drawn at. Each time the setting changes
// they are shaped anew. The widths are Chrome 159's.
func TestShape_WholePixelSmallCaps(t *testing.T) {
	useOwnFontSlots(t)
	const text = "AVATAR avatar To"
	synthesized, own := latinFont(), libertineFont(t)
	for _, tc := range []struct {
		name string
		font *Font
		size float64
		want []float64
	}{
		{"synthesized", synthesized, 16, []float64{10, 10, 10, 9, 12, 11, 4, 7, 7, 7, 6, 8, 7, 4, 10, 8}},
		{"synthesized", synthesized, 17, []float64{10, 10, 10, 9, 12, 11, 4, 7, 7, 8, 6, 9, 8, 4, 10, 9}},
		{"synthesized", synthesized, 20.4, []float64{11, 11, 12, 10, 14, 13, 5, 8, 8, 8, 8, 10, 9, 5, 12, 10}},
		{"the font's", own, 16, []float64{9, 8, 10, 8, 11, 9, 4, 8, 8, 8, 7, 9, 8, 4, 8, 9}},
		{"the font's", own, 17, []float64{10, 9, 11, 9, 12, 10, 4, 9, 8, 9, 7, 10, 9, 4, 9, 10}},
		{"the font's", own, 20.4, []float64{12, 11, 13, 11, 14, 12, 5, 11, 10, 11, 9, 12, 10, 5, 11, 11}},
	} {
		description := FontDescription{Size: tc.size, VariantCaps: FontVariantCapsSmallCaps}
		for range 2 {
			_, off := inBothSettings(t, func() []testGlyph {
				return visualGlyphs(NewHarfBuzzShaper(text).Shape(tc.font, description, geometry.DirectionLTR, 0, len(text)))
			})
			var got []float64
			for _, g := range off {
				got = append(got, g.advance)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s, %vpx: advances %v, want %v", tc.name, tc.size, got, tc.want)
			}
		}
	}
}

// The widths of a text follow the setting each time it changes: what was
// measured with the other value is not used.
func TestSetSubpixelPositioning_BothWays(t *testing.T) {
	const text, size, fractional, whole = "World", 16, 39.609375, 39
	font, fontPath := latinFont(), latinFont().PrimaryFontPath()
	for _, on := range []bool{true, false, true, false, true} {
		setSubpixelPositioning(t, on)
		if SubpixelPositioning() != on {
			t.Errorf("SubpixelPositioning() = %v after SetSubpixelPositioning(%v)", SubpixelPositioning(), on)
		}
		want := float64(fractional)
		if !on {
			want = whole
		}
		measured, _ := MeasureText(text, size, fontPath, nil)
		for name, got := range map[string]float64{
			"Shape": font.Shape(text, nil, size, nil).Width, "Font.MeasureText": font.MeasureText(text, size, nil).Float64(), "MeasureText": measured.Float64(),
		} {
			if got != want {
				t.Errorf("subpixel positioning %v: %s gives %v, want %v", on, name, got, want)
			}
		}
	}
}

// The font's "0" and 水, which ch and ic are the advances of, are as wide as in
// a text. FreeType scales a TrueType font whose head table asks for a whole
// number of pixels to the em (head.flags bit 3) from the rounded size
// (tt_size_reset, src/truetype/ttobjs.c:1319-1326 @
// a5877f48fff8dd6cf8d53c505ce055499376aee2), and any other from the size
// itself. The widths are Chrome 159's.
func TestGlyphAdvance_WholePixels(t *testing.T) {
	setSubpixelPositioning(t, false)
	for _, tc := range []struct {
		font string
		size float64
		c    rune
		want float64
	}{
		{"LiberationSans-Regular.ttf", 16, '0', 9},     // 8.90
		{"LiberationSerif-Regular.ttf", 20.4, '0', 10}, // 10.20
		{"LiberationSerif-Regular.ttf", 20.6, '0', 11}, // 10.30, and 10.50 at 21px
		{"AtkinsonHyperlegible-Regular.ttf", 20.6, '0', 14},
		{"NotoSansCJKjp-Regular.otf", 20.6, '0', 11}, // 11.43, and 11.66 at 21px
		{"NotoSansCJKjp-Regular.otf", 15.4, kCjkWater, 15},
	} {
		if g, got := glyphAdvance(bundled(tc.font), tc.size, tc.c); g == 0 || got != tc.want {
			t.Errorf("%s %vpx %c: glyph %d advances by %v, want %v", tc.font, tc.size, tc.c, g, got, tc.want)
		}
	}
}

// An instance of a variable font whose head table asks for a whole number of
// pixels to the em has that too. The widths are Chrome 159's.
func TestGlyphAdvance_WholePixelsOfClone(t *testing.T) {
	useOwnFontSlots(t)
	setSubpixelPositioning(t, false)
	_, varied := registerVariedFace(t, NewFontRegistry(), "LOU662-Varied", variedTestFont)
	for _, tc := range []struct {
		wght int
		size float64
		c    rune
		want float64
	}{
		{400, 20.4, 'a', 11}, // 11.50, and 11.28 at 20px
		{900, 20.6, 't', 9},
		{900, 20.4, 't', 8},
	} {
		if g, got := glyphAdvance(varied(tc.wght), tc.size, tc.c); g == 0 || got != tc.want {
			t.Errorf("wght %v, %vpx %c: glyph %d advances by %v, want %v", tc.wght, tc.size, tc.c, g, got, tc.want)
		}
	}
}

// A mark's offset is a whole number of pixels too. HarfBuzz subtracts the
// advances since the base from it, in Blink those of glyphs that are whole
// pixels wide.
func TestShape_WholePixelMarkOffset(t *testing.T) {
	useOwnFontSlots(t)
	fontPath := bundled("LiberationSerif-Regular.ttf")
	font := DefaultFontConfig().NewFontForPath(fontPath)
	corrected := 0
	for size := 10.0; size <= 30; size++ {
		on, off := inBothSettings(t, func() []testGlyph { return visualGlyphs(font.Shape("x\u0323", nil, size, nil)) })
		if len(on) != 2 || on[1].advance != 0 || on[1].offsetX == 0 {
			t.Fatalf("test premise: at %vpx the glyphs are %+v, want a base and a mark placed on it", size, on)
		}
		want := roundedGlyphs(on)
		want[1].offsetX = math.Round(on[1].offsetX + on[0].advance - math.Round(on[0].advance))
		if want[1].offsetX != math.Round(on[1].offsetX) {
			corrected++
		}
		if !slices.Equal(off, want) {
			t.Errorf("%vpx: %+v, want %+v", size, off, want)
		}
	}
	if corrected == 0 {
		t.Error("test premise: at no size does the rounding of the base's advance change the mark's offset")
	}
}

// Upright text is rounded once, from what the font's vertical metrics and its
// positioning give together, also where the positioning halves a glyph (vhal)
// or places a mark.
func TestShapeUprightVertical_WholePixels(t *testing.T) {
	useOwnFontSlots(t)
	halt := notoCJKFont(t, "halt").PrimaryFontPath()
	vhal := []textshape.FontFeature{{Tag: [4]byte{'v', 'h', 'a', 'l'}, Value: 1}}
	vpal := []textshape.FontFeature{{Tag: [4]byte{'v', 'p', 'a', 'l'}, Value: 1}}
	for _, tc := range []struct {
		name, fontPath, text string
		size                 float64
		features             []textshape.FontFeature
	}{
		{"vhal", halt, "国）（国", 17, vhal},
		{"vhal, between two sizes", halt, "国）（国", 17.3, vhal},
		{"vpal", halt, "国）（国", 17.3, vpal},
		{"a placed mark", bundled("LiberationSerif-Regular.ttf"), "x\u0323y", 17, nil},
		{"a placed mark, between two sizes", bundled("LiberationSerif-Regular.ttf"), "x\u0323y", 20.4, nil},
		{"a mark with an advance", bundled("NotoSansDevanagari-Regular.ttf"), "\u0915\u0902", 21, nil},
		{"a subscript consonant", bundled("NotoSansKhmer-Regular.ttf"), "\u1780\u17d2\u1781", 21, nil},
		{"spaces the font has no glyphs for", bundled("AtkinsonHyperlegible-Regular.ttf"), "\u2004\u2005\u2008\u2009\u202f", 17, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			font := DefaultFontConfig().NewFontForPath(tc.fontPath)
			on, off := inBothSettings(t, func() []testGlyph {
				return visualGlyphs(font.ShapeUprightVertical(tc.text, tc.size, tc.features))
			})
			if want := roundedGlyphs(on); !slices.Equal(off, want) {
				t.Errorf("%+v, want %+v", off, want)
			}
			var sum float64
			for _, advance := range UprightVerticalAdvances(tc.text, tc.size, tc.fontPath, tc.features) {
				sum += advance
			}
			if want := font.ShapeUprightVertical(tc.text, tc.size, tc.features).Width; sum != want {
				t.Errorf("UprightVerticalAdvances add up to %v, want %v", sum, want)
			}
		})
	}
}

// The .notdef glyphs louis14 makes itself, for a character outside the font's
// unicode-range or in a font that cannot be opened, are in whole pixels as
// those HarfBuzz gives.
func TestShapeRange_WholePixelNotdef(t *testing.T) {
	serif := bundled("LiberationSerif-Regular.ttf")
	const size = 17
	outside := FontDataForRangeSet{fontPath: serif, ranges: []css.UnicodeRange{{From: 'A', To: 'Z'}}}
	shape := shapeRangeWith("a", defaultLocale, nil, horizontalGlyphShaper(size, nil), uprightVerticalGlyphShaper(size, nil), nil)
	for _, tc := range []struct {
		name      string
		font      FontDataForRangeSet
		direction textshape.Direction
	}{
		{"outside the unicode-range", outside, textshape.LTR},
		{"outside the unicode-range, right to left", outside, textshape.RTL},
		{"outside the unicode-range, upright", outside, textshape.TTB},
		{"unopenable", FontDataForRangeSet{fontPath: "/nonexistent/LOU662-missing.ttf"}, textshape.LTR},
	} {
		t.Run(tc.name, func(t *testing.T) {
			on, off := inBothSettings(t, func() []testGlyph {
				var glyphs []testGlyph
				for _, g := range shape(tc.font, 0, 1, tc.direction, language.Latin, kUseSpecifiedVariationSelector, nil) {
					glyphs = append(glyphs, testGlyphOf(g))
				}
				return glyphs
			})
			if want := roundedGlyphs(on); !slices.Equal(off, want) {
				t.Errorf("%+v, want %+v", off, want)
			}
		})
	}
}

// Right-to-left text has whole pixels too, and its marks, which come before
// their base, no advance to make up for.
func TestShape_WholePixelsRightToLeft(t *testing.T) {
	font := latinFont()
	runs := []DirectionRun{{Start: 0, End: len("x\u0323y"), RTL: true}}
	on, off := inBothSettings(t, func() []testGlyph { return visualGlyphs(font.Shape("x\u0323y", runs, 17, nil)) })
	if want := roundedGlyphs(on); !slices.Equal(off, want) {
		t.Errorf("%+v, want %+v", off, want)
	}
}

// HanKerning's data of a font is the same in both settings: Blink reads it with
// HarfBuzzShaper::GetGlyphData, which does not round what HarfBuzz gives
// (platform/fonts/shaping/harfbuzz_shaper.cc:1197 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestHanKerningFontData_BothSettings(t *testing.T) {
	useOwnFontSlots(t)
	for _, fontPath := range []string{notoCJKFont(t, "halt").PrimaryFontPath(), kernedDotsFontPath(t)} {
		for _, size := range []float64{10.4, 11, 16, 17.3} {
			for _, isHorizontal := range []bool{true, false} {
				data := func(on bool) hanKerningFontData {
					setSubpixelPositioning(t, on)
					data, ok := newHanKerningFontData(fontDataAt(fontPath, size), "ja", isHorizontal)
					if !ok || !data.hasAlternateSpacing {
						t.Fatalf("test premise: no data of %s at %vpx", fontPath, size)
					}
					return data
				}
				if on, off := data(true), data(false); on != off {
					t.Errorf("%vpx, horizontal %v: %+v without subpixel positioning, %+v with", size, isHorizontal, off, on)
				}
			}
		}
	}
}

// A font's chws halves what it did with subpixel positioning, and nothing else,
// down to sizes where a whole pixel is most of a glyph.
func TestMarkContextuallySpaced_WholePixels(t *testing.T) {
	useOwnFontSlots(t)
	const text = "国）（国"
	chws := contextualSpacingData(t, "palt", "chws").platformData.fontPath
	font := DefaultFontConfig().NewFontForPath(chws)
	for _, size := range []float64{1.4, 2.4, 4.4, 10.4, 16, 17.3} {
		kerned := func(on bool) (kerned []bool) {
			setSubpixelPositioning(t, on)
			shaped := NewHarfBuzzShaper(text).Shape(font, FontDescription{Size: size}, geometry.DirectionLTR, 0, len(text))
			for _, run := range shaped.Runs {
				for _, g := range run.Glyphs {
					kerned = append(kerned, g.isHanKerned)
				}
			}
			return kerned
		}
		on, off := kerned(true), kerned(false)
		if size == 1.4 {
			// Half of a pixel's width is none, and a glyph without an advance
			// is not taken for a halved one.
			on = []bool{false, false, false, false}
		}
		if !slices.Equal(on, off) {
			t.Errorf("%vpx: halved %v without subpixel positioning, want %v", size, off, on)
		}
	}
}

// Without subpixel positioning the box of a glyph is that of the size its
// advance has: whole pixels to the em in a font whose head table asks for that
// (Skia has both from the one FreeType size), and the size itself in another.
func TestBoundsForGlyph_SizeOfTheAdvance(t *testing.T) {
	for _, tc := range []struct {
		font        string
		size, boxAt float64
	}{
		{"LiberationSerif-Regular.ttf", 200.4, 200},
		{"LiberationSerif-Regular.ttf", 199.6, 200},
		{"NotoSerif-Regular.ttf", 200.4, 200.4},
	} {
		box := func(on bool, size float64) textshape.RectF {
			setSubpixelPositioning(t, on)
			g, _ := glyphAdvance(bundled(tc.font), size, 'W')
			return fontDataAt(bundled(tc.font), size).BoundsForGlyph(g)
		}
		if box(true, tc.size) == box(true, 200) {
			t.Fatalf("test premise: %s has one box at %vpx and 200px", tc.font, tc.size)
		}
		if got, want := box(false, tc.size), box(true, tc.boxAt); got != want {
			t.Errorf("%s %vpx: the box is %+v, want %+v", tc.font, tc.size, got, want)
		}
	}
}

// A text whose font cannot be opened measures what the glyphs louis14 makes for it
// are wide.
func TestMeasureText_UnopenedFontWholePixels(t *testing.T) {
	const fontPath = "/nonexistent/LOU662.ttf"
	setSubpixelPositioning(t, false)
	for _, text := range []string{"abc", "aéb人"} {
		for _, size := range []float64{16, 17, 20.4} {
			shape := shapeRangeWith(text, defaultLocale, nil, horizontalGlyphShaper(size, nil), uprightVerticalGlyphShaper(size, nil), nil)
			want := sumAdvances(shape(FontDataForRangeSet{fontPath: fontPath}, 0, len(text), textshape.LTR, language.Latin, kUseSpecifiedVariationSelector, nil))
			if got, _ := MeasureText(text, size, fontPath, nil); got.Float64() != want {
				t.Errorf("%q %vpx: MeasureText gives %v, want the glyphs' %v", text, size, got.Float64(), want)
			}
		}
	}
}

// A string painted for an upright shape result starts where that has its first
// glyph. Where the string's first glyph is another, as for a vowel sign the
// string puts before its consonant, that one's place says nothing.
func TestUprightVerticalOffsetX_FirstGlyph(t *testing.T) {
	setSubpixelPositioning(t, false)
	fontPath := bundled("NotoSansDevanagari-Regular.ttf")
	const size, consonant = 40, "\u0915"
	alone, ok := UprightVerticalOffsetX(consonant, fontPath, size, nil)
	if !ok || alone >= 0 {
		t.Errorf("a consonant: %v, %v, want an offset to the left", alone, ok)
	}
	if got, ok := UprightVerticalOffsetX(consonant+"\u093f", fontPath, size, nil); ok {
		t.Errorf("a vowel sign before its consonant: %v, want none", got)
	}
}

// A host's layout is on a glyph provider of its own, whose font IDs stand for
// other fonts, or none, in CurrentProvider. Text is shaped on it as on the
// package's own layout, in both settings.
func TestShape_LayoutOnHostProvider(t *testing.T) {
	const varied = "variable"
	serif := bundled("LiberationSerif-Regular.ttf")
	shapeUpright := func(font *Font, text string) *ShapeResult { return font.ShapeUprightVertical(text, 20.4, nil) }
	for _, tc := range []struct {
		name, fontPath, text string
		shape                func(font *Font, text string) *ShapeResult
	}{
		{"fallback spaces", bundled("AtkinsonHyperlegible-Regular.ttf"), "\u2002\u2004\u2005\u2006\u2007\u2008\u2009\u202f\u205f", func(font *Font, text string) *ShapeResult { return font.Shape(text, nil, 20.4, nil) }},
		{"upright mark", serif, "x\u0323y", shapeUpright},
		{"upright mark, variable font", varied, "x\u0323y", shapeUpright},
	} {
		for _, on := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, subpixel positioning %v", tc.name, on), func(t *testing.T) {
				setSubpixelPositioning(t, on)
				// shape gives tc's glyphs in slots of its own, after prepare.
				shape := func(prepare func(registry *FontRegistry)) []testGlyph {
					useOwnFontSlots(t)
					registry, fontPath := NewFontRegistry(), tc.fontPath
					if fontPath == varied {
						_, instance := registerVariedFace(t, registry, "LOU662-Host", variedTestFont)
						fontPath = instance(700)
					}
					prepare(registry)
					return visualGlyphs(tc.shape(DefaultFontConfig().NewFontForPath(fontPath), tc.text))
				}
				useHostProvider := func(registry *FontRegistry) {
					host := textshape.NewTextLayoutWithProvider(textshape.NewDirectGlyphProvider(defaultFontsDir()))
					if err := registry.ApplyTo(host); err != nil {
						t.Fatal(err)
					}
					SetTextLayout(host)
				}
				want := shape(func(*FontRegistry) {})
				if len(want) != utf8.RuneCountInString(tc.text) {
					t.Fatalf("test premise: the glyphs are %+v", want)
				}
				if got := shape(func(registry *FontRegistry) {
					openFont(bundled("NotoSansKhmer-Regular.ttf"), 20)
					useHostProvider(registry)
				}); !slices.Equal(got, want) {
					t.Errorf("with another font at the ID: %+v, want %+v", got, want)
				}
				if got := shape(useHostProvider); !slices.Equal(got, want) {
					t.Errorf("with no font at the ID: %+v, want %+v", got, want)
				}
			})
		}
	}
}

// Upright text on a host's layout has the font's vertical metrics when
// CurrentProvider has no slot left to tell what the font's positioning adds.
func TestShapeUprightVertical_HostProviderAndNoFreeSlot(t *testing.T) {
	useOwnFontSlots(t)
	fontPath := bundled("LiberationSerif-Regular.ttf")
	const text, size = "xy", 20
	font := DefaultFontConfig().NewFontForPath(fontPath)
	want := visualGlyphs(font.ShapeUprightVertical(text, size, nil))
	useOwnFontSlots(t)
	for size := range textshape.MaxFonts {
		openFont(bundled("Ahem.ttf"), float64(size+1))
	}
	SetTextLayout(textshape.NewTextLayoutWithProvider(textshape.NewDirectGlyphProvider(defaultFontsDir())))
	if got := visualGlyphs(font.ShapeUprightVertical(text, size, nil)); len(got) != 2 || !slices.Equal(got, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
}
