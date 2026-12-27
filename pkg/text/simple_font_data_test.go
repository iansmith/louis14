package text

import (
	"fmt"
	"os"
	"testing"

	"louis14/pkg/css"
)

// TestGlyphForCharacter (LOU-425): GlyphForCharacter reports whether a font's
// character-to-glyph mapping has a glyph for a character, as Blink's
// SimpleFontData::GlyphForCharacter does through HarfBuzz
// (platform/fonts/simple_font_data.cc:252 @
// 5992657f556bcd9d207a4aca187488462f027cab) — the presence bit behind
// zero_glyph_ (ch) and the IdeographicAdvanceWidth optional (ic). Modelled on
// FontTest.IdeographicFullWidthAhem / IdeographicFullWidthCjkNarrow
// (platform/fonts/font_test.cc:109/:127 @ the same SHA); ExTest.woff stands in
// for Blink's 水-less Ahem.woff, because louis14's Ahem.ttf maps 水. Expected
// presence comes from an independent go-text cmap probe of each font, not
// from louis14 output. A font that fails to open has no glyph (Blink's
// PlatformGlyphInit zeroes zero_glyph_ for a typeface with no glyphs,
// simple_font_data.cc:230-234).
func TestGlyphForCharacter(t *testing.T) {
	fr := NewFontRegistry()
	exTest := registerTestFace(t, fr, "LOU425-Glyph-ExTest", "ExTest.woff", fetchCSSValuesResource)
	zeroW := registerTestFace(t, fr, "LOU425-Glyph-ZeroW", "ChTestZeroWidthZero.woff", fetchCSSValuesResource)
	halfW := registerTestFace(t, fr, "LOU425-Glyph-IcHalf", "IcTestHalfWidth.woff2", fetchCSSValuesResource)
	serif := DefaultFontConfig().resolveBuiltinFamily("serif", false, false)

	for _, tc := range []struct {
		name    string
		path    string
		c       rune
		present bool
	}{
		{"ExTest '0'", exTest, kDigitZero, false},
		{"ChTestZeroWidthZero '0' (zero advance)", zeroW, kDigitZero, true},
		{"Ahem.ttf '0'", "../../fonts/Ahem.ttf", kDigitZero, true},
		{"ExTest 水", exTest, kCjkWater, false},
		{"serif (LiberationSerif) 水", serif, kCjkWater, false},
		{"IcTestHalfWidth 水", halfW, kCjkWater, true},
		{"unopenable font '0'", "/nonexistent/LOU425-missing.ttf", kDigitZero, false},
	} {
		if got := GlyphForCharacter(tc.path, 20, tc.c) != 0; got != tc.present {
			t.Errorf("%s: glyph present = %v, want %v", tc.name, got, tc.present)
		}
	}
}

// TestSimpleFontData_IdeographicAdvanceWidth (LOU-425 review, LOU-424): the
// 水 (U+6C34) advance of a SimpleFontData is present exactly when the font has
// the 水 glyph — including a glyph whose advance is 0. Its inline size is that
// advance unless the orientation is upright, where it is the vertical advance
// IdeographicAdvanceHeight: for these fonts, which have no vmtx, the
// FontMetrics::Height() fallback. Mirrors SimpleFontData::
// IdeographicAdvanceWidth, IdeographicAdvanceHeight and IdeographicInlineSize
// (platform/fonts/simple_font_data.cc:437-447/:449-459/:461-475 @
// 5992657f556bcd9d207a4aca187488462f027cab), as exercised by
// FontTest.IdeographicFullWidthAhem / IdeographicFullWidthCjkNarrow
// (platform/fonts/font_test.cc:109/:127 @ the same SHA). Expected widths are
// the WPT fonts' designed widths (IcTestHalfWidth: 0.5em, IcTestZeroWidth: 0);
// ExTest has no 水 glyph.
func TestSimpleFontData_IdeographicAdvanceWidth(t *testing.T) {
	fr := NewFontRegistry()
	exTest := registerTestFace(t, fr, "LOU425-Ideo-ExTest", "ExTest.woff", fetchCSSValuesResource)
	halfW := registerTestFace(t, fr, "LOU425-Ideo-IcHalf", "IcTestHalfWidth.woff2", fetchCSSValuesResource)
	zeroW := registerTestFace(t, fr, "LOU425-Ideo-IcZero", "IcTestZeroWidth.woff2", fetchCSSValuesResource)
	sel := NewCSSFontSelector(configWithRegistry(fr))

	for _, tc := range []struct {
		name    string
		path    string
		want    float64 // advance at 20px
		present bool
	}{
		{"IcTestHalfWidth", halfW, 10, true},
		{"IcTestZeroWidth (zero-advance 水)", zeroW, 0, true},
		{"ExTest (no 水)", exTest, 0, false},
	} {
		for _, o := range []css.FontOrientation{css.FontOrientationHorizontal, css.FontOrientationVerticalMixed, css.FontOrientationVerticalUpright} {
			d := sel.simpleFontData(tc.path, 20, o)
			if w, ok := d.IdeographicAdvanceWidth(); w != tc.want || ok != tc.present {
				t.Errorf("%s, orientation %v: IdeographicAdvanceWidth = (%v, %v), want (%v, %v)", tc.name, o, w, ok, tc.want, tc.present)
			}
			wantInline := tc.want
			if o == css.FontOrientationVerticalUpright && tc.present {
				// No vmtx: the height fallback, OS/2 sTypo 819/-205 at upem
				// 1024 (USE_TYPO_METRICS) → 16 + 4 at 20px.
				wantInline = 20
			}
			if w, ok := d.IdeographicInlineSize(); w != wantInline || ok != tc.present {
				t.Errorf("%s, orientation %v: IdeographicInlineSize = (%v, %v), want (%v, %v)", tc.name, o, w, ok, wantInline, tc.present)
			}
		}
	}
}

// fetchAdobeTestFont is a FontFetcher over pkg/text/testdata/adobe-fonts,
// Blink's web_tests/external/wpt/fonts/adobe-fonts (BlinkWebTestsFontsTestDataPath,
// platform/testing/unit_test_helpers.cc:134-137 @
// 5992657f556bcd9d207a4aca187488462f027cab), vendored with its OFL LICENSE.
func fetchAdobeTestFont(url string) ([]byte, error) {
	return os.ReadFile("testdata/adobe-fonts/" + url)
}

// TestFontTest_IdeographicFullWidthUprightAhem (LOU-424): port of Blink's
// FontTest.IdeographicFullWidthUprightAhem (platform/fonts/font_test.cc:
// 141-147 @ 5992657f556bcd9d207a4aca187488462f027cab): a font with no 水
// glyph has no ideographic inline size. Blink's Ahem.woff has no 水; louis14's
// Ahem.ttf does, so ExTest.woff (no 水) stands in. Blink's test builds the
// font with the default orientation; the upright row also checks that the
// vertical branch keeps the presence gate.
func TestFontTest_IdeographicFullWidthUprightAhem(t *testing.T) {
	fr := NewFontRegistry()
	p := registerTestFace(t, fr, "LOU424-FT-NoWater", "ExTest.woff", fetchCSSValuesResource)
	sel := NewCSSFontSelector(configWithRegistry(fr))
	for _, o := range []css.FontOrientation{css.FontOrientationHorizontal, css.FontOrientationVerticalUpright} {
		if w, ok := sel.simpleFontData(p, 16, o).IdeographicInlineSize(); ok {
			t.Errorf("orientation %v: IdeographicInlineSize = (%v, true), want no value", o, w)
		}
	}
}

// TestFontTest_IdeographicFullWidthUprightCjkNoVmtx (LOU-424): port of Blink's
// FontTest.IdeographicFullWidthUprightCjkNoVmtx (platform/fonts/font_test.cc:
// 150-161 @ 5992657f556bcd9d207a4aca187488462f027cab): a font with the 水
// glyph and no vmtx synthesizes the upright advance as
// GetFontMetrics().Height(). Blink's mplus-1p-regular.woff is not in the
// repo; IcTestHalfWidth.woff2 (水 present, no vhea/vmtx, 0.5em wide) stands
// in, since its width differs from its Height.
func TestFontTest_IdeographicFullWidthUprightCjkNoVmtx(t *testing.T) {
	fr := NewFontRegistry()
	p := registerTestFace(t, fr, "LOU424-FT-NoVmtx", "IcTestHalfWidth.woff2", fetchCSSValuesResource)
	sel := NewCSSFontSelector(configWithRegistry(fr))
	// GetFontMetrics().Height() at 16px: OS/2 sTypo 819/-205 at upem 1024
	// (USE_TYPO_METRICS) → 12.8 + 3.2 → 13 + 3.
	const height = 16.0
	if w, _ := sel.simpleFontData(p, 16, css.FontOrientationHorizontal).IdeographicAdvanceWidth(); w == height {
		t.Fatalf("fixture: IcTestHalfWidth width %v equals its Height; the test could not tell them apart", w)
	}
	w, ok := sel.simpleFontData(p, 16, css.FontOrientationVerticalUpright).IdeographicInlineSize()
	if !ok {
		t.Fatal("upright IdeographicInlineSize has no value, want one")
	}
	if w != height {
		t.Errorf("upright IdeographicInlineSize = %v, want FontMetrics Height %v", w, height)
	}
}

// TestFontTest_IdeographicFullWidthUprightCjkVmtx (LOU-424): port of Blink's
// FontTest.IdeographicFullWidthUprightCjkVmtx (platform/fonts/font_test.cc:
// 163-173 @ 5992657f556bcd9d207a4aca187488462f027cab), with the same font,
// adobe-fonts/CSSHWOrientationTest.otf: upright, the ideographic inline size
// is 水's vmtx advance (1000 of 1000 units, so 16 at 16px), not its
// horizontal half-width advance (500 units, 8 — Blink's
// IdeographicFullWidthCjkNarrow, :127-138).
func TestFontTest_IdeographicFullWidthUprightCjkVmtx(t *testing.T) {
	fr := NewFontRegistry()
	p := registerTestFace(t, fr, "CSSHWOrientationTest", "CSSHWOrientationTest.otf", fetchAdobeTestFont)
	sel := NewCSSFontSelector(configWithRegistry(fr))
	if w, ok := sel.simpleFontData(p, 16, css.FontOrientationHorizontal).IdeographicInlineSize(); !ok || w != 8 {
		t.Fatalf("fixture: horizontal IdeographicInlineSize = (%v, %v), want (8, true)", w, ok)
	}
	w, ok := sel.simpleFontData(p, 16, css.FontOrientationVerticalUpright).IdeographicInlineSize()
	if !ok {
		t.Fatal("upright IdeographicInlineSize has no value, want one")
	}
	if w != 16 {
		t.Errorf("upright IdeographicInlineSize = %v, want 16", w)
	}
}

// TestFontHeightFromFont_BlinkLineSpacing pins line-height: normal to
// Blink's line spacing: lroundf(ascent) + lroundf(descent) +
// lroundf(line_gap), each term rounded on its own
// (SimpleFontData::PlatformInit, platform/fonts/simple_font_data.cc:168-176
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the ascent and descent
// already rounded by FontMetrics::AscentDescentWithHacks (font_metrics.cc:
// 116-118, same SHA) and the line gap SkFontMetrics::fLeading, the hhea
// line gap for a font without USE_TYPO_METRICS (SkScalerContext_FreeType::
// generateFontMetrics, src/ports/SkFontHost_FreeType.cpp:1603-1611 @ skia
// d19e557ac3175dc4f9e52d86dd1476c4dfe06a3e). Expected values come from an
// independent read of each font's tables, not from louis14 output:
//
//   - LiberationSerif-Regular: upem 2048, hhea 1825/-443, line gap 87, no
//     USE_TYPO_METRICS. 16px: 14.26 + 3.46 + 0.68 → 14 + 3 + 1 = 18 (Chrome's
//     line box, LOU-464); 20px: 17.82 + 4.33 + 0.85 → 18 + 4 + 1 = 23.
//   - Ahem: upem 1000, hhea 800/-200, line gap 0. 16px: 12.8 + 3.2 → 13 + 3 = 16.
func TestFontHeightFromFont_BlinkLineSpacing(t *testing.T) {
	serif := DefaultFontConfig().resolveBuiltinFamily("serif", false, false)
	for _, tc := range []struct {
		name string
		path string
		size float64
		want float64
	}{
		{"LiberationSerif 16px", serif, 16, 18},
		{"LiberationSerif 20px", serif, 20, 23},
		{"Ahem 16px (no line gap)", "../../fonts/Ahem.ttf", 16, 16},
	} {
		if got := FontHeightFromFont(tc.size, tc.path, nil); got != tc.want {
			t.Errorf("%s: FontHeightFromFont = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestNormalizedTypoAscentAndDescent pins the em-height metrics ruby
// annotations and text-emphasis marks use: OS/2 sTypoAscender and
// -sTypoDescender scaled so they sum to the font size, the ascent rounded
// to a LayoutUnit (1/64 px) and the descent the rest
// (SimpleFontData::NormalizedTypoAscentAndDescent /
// TrySetNormalizedTypoAscentAndDescent, platform/fonts/simple_font_data.cc:
// 339-415 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). They come from the
// OS/2 table whatever ascent and descent the font metrics use. Expected
// values come from an independent read of each font's OS/2 table:
//
//   - LiberationSerif-Regular: sTypo 1420/-442. 16px: 16 x 1420/1862 =
//     12.2019 -> 781/64 = 12.203125, descent 16 - 12.203125 = 3.796875;
//     8px: 6.1010 -> 390/64 = 6.09375, descent 1.90625.
//   - Ahem: sTypo 800/-200. 16px: 12.8 -> 819/64 = 12.796875, descent
//     3.203125.
func TestNormalizedTypoAscentAndDescent(t *testing.T) {
	serif := DefaultFontConfig().resolveBuiltinFamily("serif", false, false)
	for _, tc := range []struct {
		name      string
		path      string
		size      float64
		asc, desc float64
	}{
		{"LiberationSerif 16px", serif, 16, 12.203125, 3.796875},
		{"LiberationSerif 8px", serif, 8, 6.09375, 1.90625},
		{"Ahem 16px", "../../fonts/Ahem.ttf", 16, 12.796875, 3.203125},
	} {
		if a, d := NormalizedTypoAscentAndDescent(tc.size, tc.path); a != tc.asc || d != tc.desc {
			t.Errorf("%s: NormalizedTypoAscentAndDescent = %v/%v, want %v/%v", tc.name, a, d, tc.asc, tc.desc)
		}
	}
}

// TestEmHeightOverAdjustment pins how far an emphasized text item's over edge
// moves toward the baseline before its emphasis mark is placed: Blink's
// AdjustTextOverUnderOffsetsForEmHeight takes floor(max(0, ascent -
// normalized typo ascent)) for the item's baseline (core/layout/inline/
// ruby_utils.cc:36-79 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// SetTextEmphasisAnnotationMetrics stores as the negated annotation ascent
// (:898-941) and TextPainter::SetEmphasisMark adds back (core/paint/
// text_painter.cc:529, same SHA; TextEmphasisAsRuby is stable). On the
// central baseline the ascent is Height() / 2 (font_metrics.cc:157-158) and
// the normalized ascent em - em / 2 (simple_font_data.cc:346-348). Expected
// values come from the font tables with LOU-920's hhea metrics (mazarin
// #125); Liberation Serif: hhea 1825/-443, sTypo 1420/-442, upem 2048.
//
//   - 16px: round(14.26) = 14 - 12.203125 = 1.797 -> 1
//   - 13px: 12 - 9.921875 -> 2; 32px: 29 - 24.40625 -> 4
//   - central 20px: (18 + 4) / 2 = 11 - (20 - 10) -> 1
//   - Ahem 16px: 13 - 12.796875 -> 0
func TestEmHeightOverAdjustment(t *testing.T) {
	serif := DefaultFontConfig().resolveBuiltinFamily("serif", false, false)
	for _, tc := range []struct {
		name    string
		path    string
		size    float64
		central bool
		want    float64
	}{
		{"LiberationSerif 10px", serif, 10, false, 1},
		{"LiberationSerif 13px", serif, 13, false, 2},
		{"LiberationSerif 16px", serif, 16, false, 1},
		{"LiberationSerif 20px", serif, 20, false, 2},
		{"LiberationSerif 24px", serif, 24, false, 2},
		{"LiberationSerif 32px", serif, 32, false, 4},
		{"LiberationSerif 20px central", serif, 20, true, 1},
		{"Ahem 16px", "../../fonts/Ahem.ttf", 16, false, 0},
	} {
		if got := EmHeightOverAdjustment(tc.size, tc.path, nil, tc.central); got != tc.want {
			t.Errorf("%s: EmHeightOverAdjustment = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// ShapeSpace is the space glyph of the font, whatever the caps, the features and
// the orientation are, and what was shaped before it: a space among small
// capitals is one, at 0.7 of the size, and one of upright vertical text is as
// long as a line is high.
func TestFont_ShapeSpace(t *testing.T) {
	path := bundled("LiberationSerif-Regular.ttf")
	glyph := uint32(GlyphForCharacter(path, 17, ' '))
	if glyph == 0 {
		t.Fatal("test premise: the font has no space")
	}
	for subpixel, width := range map[bool]float64{true: 4.25, false: 4} { // a quarter of an em
		for _, spaceFirst := range []bool{true, false} {
			t.Run(fmt.Sprintf("subpixel positioning %v, space first %v", subpixel, spaceFirst), func(t *testing.T) {
				t.Cleanup(SetSubpixelPositioning(subpixel))
				font := DefaultFontConfig().NewFontForPath(path).withVariantCaps(FontVariantCapsUnicase, false)
				for _, orientation := range []css.FontOrientation{css.FontOrientationHorizontal, css.FontOrientationVerticalUpright} {
					description := FontDescription{Size: 17, Features: tags("smcpc2scvert"), Orientation: orientation}
					for _, space := range []bool{spaceFirst, !spaceFirst, spaceFirst} {
						if !space {
							checkCaps(t, font, description, " ", []capsRun{{1, 12, " ", "smcpc2scvert", nil}})
							if got := font.MeasureText(" ", 17, nil).Float64(); got != 3 {
								t.Errorf("a space among small capitals is %v wide, want 3", got)
							}
							continue
						}
						got := font.ShapeSpace(description)
						checkConsistency(t, got)
						if len(got.Runs) != 1 || len(got.Runs[0].Glyphs) != 1 {
							t.Fatalf("runs %+v, want one of one glyph", got.Runs)
						}
						if run := got.Runs[0]; run.FontPath != path || run.FontSize != 17 || run.Glyphs[0].Glyph != glyph || got.Width != width {
							t.Errorf("glyph %d of %s at %v, %v wide; want %d of %s at 17, %v wide", run.Glyphs[0].Glyph, run.FontPath, run.FontSize, got.Width, glyph, path, width)
						}
					}
				}
			})
		}
	}
}

// ShapeSpace takes the first font of the list that has a glyph for the space,
// where FontPathForCharacter names one without (FontFallbackList::
// PrimarySimpleFontDataForTabSize, platform/fonts/font_fallback_list.h:104-113 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A space of a font without one is
// as wide as its .notdef, here an em.
func TestFont_ShapeSpaceOfFirstFontWithSpace(t *testing.T) {
	fr := NewFontRegistry()
	fancy := registerTestFace(t, fr, "LOU1313-Fancy", "FontWithFancyFeatures.otf", fetchCSSFontsFont)
	font := newTestFont(configWithRegistry(fr), "LOU1313-Fancy, Liberation Serif")
	if got := font.FontPathForCharacter(' '); got != fancy || GlyphForCharacter(got, 16, ' ') != 0 {
		t.Fatalf("test premise: the primary font is %s, want %s, without a space", got, fancy)
	}
	got := font.ShapeSpace(FontDescription{Size: 16})
	if path := bundled("LiberationSerif-Regular.ttf"); got.Runs[0].FontPath != path || got.Width != 4 {
		t.Errorf("a space of %s, %v wide; want one of %s, 4 wide", got.Runs[0].FontPath, got.Width, path)
	}
}

// The space of a font that cannot be opened has the width that all its
// characters are taken to have.
func TestFont_ShapeSpaceOfUnopenedFont(t *testing.T) {
	font := DefaultFontConfig().NewFontForPath("LOU1313-NoSuchFont.ttf")
	if got, want := font.ShapeSpace(FontDescription{Size: 20}).Width, 20*unopenedAdvanceRatio; got != want {
		t.Errorf("the space is %v wide, want %v", got, want)
	}
}
