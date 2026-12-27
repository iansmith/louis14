package text

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/text/fontselection"

	"mazarin/textshape"
)

// The tests of this file are for font-variant-caps in HarfBuzzShaper::
// ShapeSegment (platform/fonts/shaping/harfbuzz_shaper.cc:893-1089 @
// feb46ee808abee961e9321277b70b55697d3f8ad).

// capsRun is an expected run: it ends before the character end and starts where
// the one before it ends, and its glyphs are those of the text shaped when that
// is shaped alone at size with features. clusters are the characters the
// glyphs belong to; nil when each has one.
type capsRun struct {
	end      int
	size     float64
	shaped   string
	features string
	clusters []int
}

// tags returns the features whose tags are in s, four letters each.
func tags(s string) []textshape.FontFeature {
	var features []textshape.FontFeature
	for ; s != ""; s = s[4:] {
		features = append(features, ff(s[:4], 1))
	}
	return features
}

// runClusters returns the characters of text the glyphs of run belong to.
func runClusters(text string, run *ShapeResultRun) []int {
	var clusters []int
	for _, g := range run.Glyphs {
		clusters = append(clusters, characterOffset(text, g.CharacterIndex))
	}
	return clusters
}

// checkCapsRuns shapes the characters start to end of text and reports the
// runs that are not those of want.
func checkCapsRuns(t *testing.T, font *Font, description FontDescription, text string, start, end int, want []capsRun) {
	t.Helper()
	startIndex, endIndex := byteOffset(text, start), byteOffset(text, end)
	result := NewHarfBuzzShaper(text).Shape(font, description, geometry.DirectionLTR, startIndex, endIndex)
	if result.StartIndex() != startIndex || result.EndIndex() != endIndex {
		t.Errorf("the result of %d to %d is of %d to %d", startIndex, endIndex, result.StartIndex(), result.EndIndex())
	}
	checkConsistency(t, result)
	if len(result.Runs) != len(want) {
		t.Errorf("runs = %v, want %d", shapedRuns(text, result), len(want))
		return
	}
	for i, w := range want {
		run := &result.Runs[i]
		if gotStart, gotEnd := characterOffset(text, run.StartIndex), characterOffset(text, run.EndIndex()); gotStart != start || gotEnd != w.end {
			t.Errorf("run %d has characters %d to %d, want %d to %d", i, gotStart, gotEnd, start, w.end)
		}
		if run.FontSize != w.size {
			t.Errorf("run %d has size %v, want %v", i, run.FontSize, w.size)
		}
		clusters := w.clusters
		if clusters == nil {
			for c := start; c < w.end; c++ {
				clusters = append(clusters, c)
			}
		}
		if got := runClusters(text, run); !slices.Equal(got, clusters) {
			t.Errorf("run %d has glyphs for the characters %v, want %v", i, got, clusters)
		}
		alone := NewHarfBuzzShaper(w.shaped).Shape(font.withVariantCaps(FontVariantCapsNormal, false), FontDescription{Size: w.size, Features: tags(w.features), Orientation: description.Orientation}, geometry.DirectionLTR, 0, len(w.shaped))
		var got []testGlyph
		for _, g := range run.Glyphs {
			got = append(got, testGlyphOf(g))
		}
		if want := visualGlyphs(alone); !reflect.DeepEqual(got, want) {
			t.Errorf("run %d has the glyphs %v, want those of %q at %v with %q: %v", i, got, w.shaped, w.size, w.features, want)
		}
		start = w.end
	}
}

// checkCaps is checkCapsRuns for the whole of text.
func checkCaps(t *testing.T, font *Font, description FontDescription, text string, want []capsRun) {
	t.Helper()
	checkCapsRuns(t, font, description, text, 0, utf8.RuneCountInString(text), want)
}

// libertineFont has smcp and c2sc, but not pcap, c2pc, unic or titl.
func libertineFont(t *testing.T) *Font {
	t.Helper()
	return registeredFont(t, "LOU1313-Libertine", "LinLibertine_Re-4.7.5.woff", fetchCSSFontsFont)
}

// fancyFont has all the features of font-variant-caps.
func fancyFont(t *testing.T) *Font {
	t.Helper()
	return registeredFont(t, "LOU1313-Fancy", "FontWithFancyFeatures.otf", fetchCSSFontsFont)
}

// fancyText has a letter for each of smcp, c2sc, pcap, c2pc, unic and titl, in
// this order, which that feature alone changes in fancyFont.
const fancyText = "JKLMNO"

func fetchCSSFontsFont(url string) ([]byte, error) {
	return os.ReadFile("../visualtest/testdata/wpt-css3/css-fonts/support/fonts/" + url)
}

// exoWebFont is Exo, which has c2sc and smcp in GSUB for Latin and not for
// Greek, and in morx and feat small capitals for the small letters only.
func exoWebFont(t *testing.T) *Font {
	t.Helper()
	return registeredFont(t, "LOU1313-Exo", "Exo-DemiBold.otf", fetchCSSFontsFont)
}

// exoWithoutGSUB is the file of Exo with Apple's tables alone.
func exoWithoutGSUB(t *testing.T) []byte {
	t.Helper()
	data, err := fetchCSSFontsFont("Exo-DemiBold.otf")
	if err != nil {
		t.Fatal(err)
	}
	fontFrom(t, data, []byte("GSUB"))[0] = 'X' // no reader knows the table by that name
	return data
}

// exoAATFont is exoWithoutGSUB as a font of the system, which is not decoded as
// a web font is (decodeWebFont).
func exoAATFont(t *testing.T) *Font {
	t.Helper()
	const family = "LOU1313ExoAAT"
	if err := registerFontBuffer(getLayout(), family, textshape.VariantRegular, exoWithoutGSUB(t)); err != nil {
		t.Fatal(err)
	}
	return DefaultFontConfig().NewFontForPath(family + "-Regular.otf")
}

// A font without the feature of the property: the letters are split by their
// case and the small capitals are capitals at 0.7 of the size, rounded
// (kSmallCapsFontSizeMultiplier and CreateScaledFontData, platform/fonts/
// simple_font_data.cc:67 and :311-319 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSmallCapsSynthesized(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		caps       FontVariantCaps
		size       float64
		locale     string
		want       []capsRun
	}{
		{name: "capitals only", text: "HELLO WORLD", caps: FontVariantCapsSmallCaps, size: 16,
			want: []capsRun{{11, 16, "HELLO WORLD", "", nil}}},
		{name: "both cases", text: "Hello", caps: FontVariantCapsSmallCaps, size: 16,
			want: []capsRun{{1, 16, "H", "", nil}, {5, 11, "ELLO", "", nil}}},
		{name: "20px", text: "Hello", caps: FontVariantCapsSmallCaps, size: 20,
			want: []capsRun{{1, 20, "H", "", nil}, {5, 14, "ELLO", "", nil}}},
		{name: "10px", text: "Hello", caps: FontVariantCapsSmallCaps, size: 10,
			want: []capsRun{{1, 10, "H", "", nil}, {5, 7, "ELLO", "", nil}}},
		{name: "characters without case", text: "a1 b", caps: FontVariantCapsSmallCaps, size: 16,
			want: []capsRun{{1, 11, "A", "", nil}, {3, 16, "1 ", "", nil}, {4, 11, "B", "", nil}}},
		{name: "all-small-caps", text: "Ab1", caps: FontVariantCapsAllSmallCaps, size: 16,
			want: []capsRun{{1, 11, "A", "", nil}, {2, 11, "B", "", nil}, {3, 11, "1", "", nil}}},
		{name: "petite-caps", text: "Ab1", caps: FontVariantCapsPetiteCaps, size: 16,
			want: []capsRun{{1, 16, "A", "", nil}, {2, 11, "B", "", nil}, {3, 16, "1", "", nil}}},
		{name: "all-petite-caps", text: "Ab1", caps: FontVariantCapsAllPetiteCaps, size: 16,
			want: []capsRun{{1, 11, "A", "", nil}, {2, 11, "B", "", nil}, {3, 11, "1", "", nil}}},
		{name: "unicase", text: "aB1", caps: FontVariantCapsUnicase, size: 16,
			want: []capsRun{{1, 16, "a", "", nil}, {3, 11, "B1", "", nil}}},
		// Not synthesized, so not split.
		{name: "titling-caps", text: "Ab1", caps: FontVariantCapsTitlingCaps, size: 16,
			want: []capsRun{{3, 16, "Ab1", "", nil}}},
		// A character that becomes two is the one of both glyphs, and the ones
		// after it keep their offsets.
		{name: "eszett", text: "aßbC", caps: FontVariantCapsSmallCaps, size: 16,
			want: []capsRun{{3, 11, "ASSB", "", []int{0, 1, 1, 2}}, {4, 16, "C", "", nil}}},
		// The two are shorter in UTF-8 than the one.
		{name: "ligature", text: "aﬁb", caps: FontVariantCapsSmallCaps, size: 16,
			want: []capsRun{{3, 11, "AFIB", "", []int{0, 1, 1, 2}}}},
		// The capital is as long in UTF-16 but not in UTF-8.
		{name: "dotless i", text: "aıbC", caps: FontVariantCapsSmallCaps, size: 16,
			want: []capsRun{{3, 11, "AIB", "", nil}, {4, 16, "C", "", nil}}},
		{name: "dotless i in Turkish", text: "aıiC", caps: FontVariantCapsSmallCaps, size: 16, locale: "tr",
			want: []capsRun{{3, 11, "AIİ", "", nil}, {4, 16, "C", "", nil}}},
		// Greek capitals lose the accents the small letters have.
		{name: "Greek", text: "άνΑ", caps: FontVariantCapsSmallCaps, size: 16, locale: "el",
			want: []capsRun{{2, 11, "ΑΝ", "", nil}, {3, 16, "Α", "", nil}}},
		{name: "Greek in no language", text: "άνΑ", caps: FontVariantCapsSmallCaps, size: 16,
			want: []capsRun{{2, 11, "ΆΝ", "", nil}, {3, 16, "Α", "", nil}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			font := DefaultFontConfig().WithLocale(tc.locale).NewFontForPath(latinFont().PrimaryFontPath())
			checkCaps(t, font.withVariantCaps(tc.caps, false), FontDescription{Size: tc.size}, tc.text, tc.want)
		})
	}
}

// A font with the feature of the property, or with small-caps for petite-caps
// or unicase, is used with it at the full size (OpenTypeCapsSupport::
// FontFeatureToUse and DetermineFontSupport, platform/fonts/opentype/
// open_type_caps_support.cc:53 and :223 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSmallCapsFeatures(t *testing.T) {
	libertine, fancy := libertineFont(t), fancyFont(t)
	for _, tc := range []struct {
		name, text string
		font       *Font
		caps       FontVariantCaps
		want       []capsRun
	}{
		{"small-caps", "Hello", libertine, FontVariantCapsSmallCaps, []capsRun{{5, 16, "Hello", "smcp", nil}}},
		{"all-small-caps", "Hello", libertine, FontVariantCapsAllSmallCaps, []capsRun{{5, 16, "Hello", "c2scsmcp", nil}}},
		{"petite-caps falls back", "Hello1", libertine, FontVariantCapsPetiteCaps,
			[]capsRun{{1, 16, "H", "smcp", nil}, {5, 16, "ello", "smcp", nil}, {6, 16, "1", "smcp", nil}}},
		{"all-petite-caps falls back", "Hello1", libertine, FontVariantCapsAllPetiteCaps,
			[]capsRun{{1, 16, "H", "c2scsmcp", nil}, {5, 16, "ello", "c2scsmcp", nil}, {6, 16, "1", "c2scsmcp", nil}}},
		// B is made small, which smcp then makes a small capital.
		{"unicase falls back", "aB1", libertine, FontVariantCapsUnicase,
			[]capsRun{{1, 16, "a", "", nil}, {3, 16, "b1", "smcp", nil}}},
		{"titling-caps without titl", "Hello", libertine, FontVariantCapsTitlingCaps, []capsRun{{5, 16, "Hello", "", nil}}},
		{"small-caps of a font with all", fancyText, fancy, FontVariantCapsSmallCaps, []capsRun{{6, 16, fancyText, "smcp", nil}}},
		{"petite-caps", fancyText, fancy, FontVariantCapsPetiteCaps, []capsRun{{6, 16, fancyText, "pcap", nil}}},
		{"all-petite-caps", fancyText, fancy, FontVariantCapsAllPetiteCaps, []capsRun{{6, 16, fancyText, "c2pcpcap", nil}}},
		{"unicase", fancyText, fancy, FontVariantCapsUnicase, []capsRun{{6, 16, fancyText, "unic", nil}}},
		{"titling-caps", fancyText, fancy, FontVariantCapsTitlingCaps, []capsRun{{6, 16, fancyText, "titl", nil}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCaps(t, tc.font.withVariantCaps(tc.caps, false), FontDescription{Size: 16}, tc.text, tc.want)
		})
	}
}

// The test above is of no use with a feature that changes no glyph.
func TestSmallCapsFeatureFontsHaveTheFeatures(t *testing.T) {
	for _, tc := range []struct {
		font     *Font
		text     string
		features []string
	}{
		{libertineFont(t), "Hb", []string{"smcp", "c2scsmcp"}},
		{fancyFont(t), fancyText, []string{"pcap", "c2pcpcap", "unic", "titl"}},
		{exoWebFont(t), "A", []string{"c2scsmcp"}},
		{exoWebFont(t), "b", []string{"c2scsmcp"}},
		{exoAATFont(t), "b", []string{"smcp"}},
	} {
		glyphs := func(features string) []testGlyph {
			return visualGlyphs(NewHarfBuzzShaper(tc.text).Shape(tc.font, FontDescription{Size: 16, Features: tags(features)}, geometry.DirectionLTR, 0, len(tc.text)))
		}
		for _, features := range tc.features {
			if reflect.DeepEqual(glyphs(features), glyphs("")) {
				t.Errorf("%s changes no glyph of %q in %s", features, tc.text, tc.font.PrimaryFontPath())
			}
		}
	}
}

// Each script has its own features: Exo has c2sc for Latin and not for Greek,
// whose all-small-caps are synthesized.
func TestSmallCapsPerScript(t *testing.T) {
	checkCaps(t, exoWebFont(t).withVariantCaps(FontVariantCapsAllSmallCaps, false), FontDescription{Size: 16}, "AbΩ",
		[]capsRun{{2, 16, "Ab", "c2scsmcp", nil}, {3, 11, "Ω", "", nil}})
}

// A system font with morx and without GSUB has the small capitals its feat table
// names, in every script, and no other feature of the property
// (OpenTypeCapsSupport::GetFontFormat and SupportsAatFeature,
// platform/fonts/opentype/open_type_caps_support.cc:135-155 and :164-221 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSmallCapsOfAATFont(t *testing.T) {
	font := exoAATFont(t)
	for _, tc := range []struct {
		name string
		caps FontVariantCaps
		want []capsRun
	}{
		{"small-caps", FontVariantCapsSmallCaps, []capsRun{{2, 16, "Ab", "smcp", nil}}},
		{"all-small-caps without c2sc", FontVariantCapsAllSmallCaps, []capsRun{{1, 11, "A", "", nil}, {2, 11, "B", "", nil}}},
		{"petite-caps falls back", FontVariantCapsPetiteCaps, []capsRun{{1, 16, "A", "smcp", nil}, {2, 16, "b", "smcp", nil}}},
		{"titling-caps", FontVariantCapsTitlingCaps, []capsRun{{2, 16, "Ab", "", nil}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCaps(t, font.withVariantCaps(tc.caps, false), FontDescription{Size: 16}, "Ab", tc.want)
		})
	}
}

// A web font has no feature of morx: Chrome's decoder leaves the table out
// (BlinkOTSContext::GetTableAction, platform/fonts/web_font_decoder.cc:125-179
// @ feb46ee808abee961e9321277b70b55697d3f8ad, and GetTableAction,
// src/ots.cc:553-571, OTS @ 46bea9879127d0ff1c6601b078e2ce98e83fcd33).
func TestSmallCapsOfWebFontWithMorx(t *testing.T) {
	font := registeredFont(t, "LOU1313-Exo-without-GSUB", "", func(string) ([]byte, error) { return exoWithoutGSUB(t), nil })
	checkCaps(t, font.withVariantCaps(FontVariantCapsSmallCaps, false), FontDescription{Size: 16}, "Ab",
		[]capsRun{{1, 16, "A", "", nil}, {2, 11, "B", "", nil}})
}

// The features of the property go before the style's
// (CapsFeatureSettingsScopedOverlay, harfbuzz_shaper.cc:801-862 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so font-feature-settings
// switches them off.
func TestSmallCapsFeatureBeforeOthers(t *testing.T) {
	checkCaps(t, libertineFont(t).withVariantCaps(FontVariantCapsSmallCaps, false), FontDescription{Size: 16, Features: []textshape.FontFeature{ff("smcp", 0)}},
		"Hello", []capsRun{{5, 16, "Hello", "", nil}})
}

// The features of the property go after those of the font-feature-settings
// descriptor of the font (ResolvedFeatures in ShapeRange, harfbuzz_shaper.cc:
// 328-339 @ feb46ee808abee961e9321277b70b55697d3f8ad), which so do not switch them
// off, and the style's after both.
func TestSmallCapsFeatureAfterDescriptor(t *testing.T) {
	face := func(family, file, descriptor string, fetch FontFetcher) *Font {
		fr := NewFontRegistry()
		mustRegister(t, fr, css.FontFaceRule{Family: family, FeatureSettings: descriptor}, file, fetch)
		return fontOfFamily(configWithRegistry(fr), family, fontselection.NormalRequest).withVariantCaps(FontVariantCapsSmallCaps, false)
	}
	libertine := face("LOU1313-smcp-0", "LinLibertine_Re-4.7.5.woff", `"smcp" 0`, fetchCSSFontsFont)
	checkCaps(t, libertine, FontDescription{Size: 16}, "Hello", []capsRun{{5, 16, "Hello", "smcp", nil}})
	checkCaps(t, libertine, FontDescription{Size: 16, Features: []textshape.FontFeature{ff("smcp", 0)}}, "Hello", []capsRun{{5, 16, "Hello", "", nil}})

	// Synthesized small capitals have the descriptor's features too.
	serif := face("LOU1313-kern-0", "LiberationSerif-Regular.ttf", `"kern" 0`, fetchTestFont)
	width := func(features ...textshape.FontFeature) float64 {
		return NewHarfBuzzShaper("av").Shape(serif, FontDescription{Size: 100, Features: features}, geometry.DirectionLTR, 0, len("av")).Width
	}
	plain := latinFont()
	kerned := plain.Shape("AV", nil, 70, nil).Width
	apart := plain.Shape("A", nil, 70, nil).Width + plain.Shape("V", nil, 70, nil).Width
	if got := width(); got != apart {
		t.Errorf("width of av = %v, want %v, without kerning", got, apart)
	}
	if got := width(ff("kern", 1)); got != kerned {
		t.Errorf("width of av with kern 1 = %v, want %v, with kerning", got, kerned)
	}
}

// Synthesized small capitals are shaped with the style's features.
func TestSmallCapsSynthesizedWithFeatures(t *testing.T) {
	font, noKerning := latinFont(), []textshape.FontFeature{ff("kern", 0)}
	got := NewHarfBuzzShaper("av").Shape(font.withVariantCaps(FontVariantCapsSmallCaps, false), FontDescription{Size: 100, Features: noKerning}, geometry.DirectionLTR, 0, len("av"))
	want, kerned := font.Shape("AV", nil, 70, noKerning).Width, font.Shape("AV", nil, 70, nil).Width
	if want == kerned {
		t.Fatalf("AV is not kerned: %v wide", want)
	}
	if got.Width != want {
		t.Errorf("width of av = %v, want %v, with kerning %v", got.Width, want, kerned)
	}
}

// font-synthesis-small-caps: none leaves a font without the feature alone,
// and has no effect on one with it (OpenTypeCapsSupport::
// SyntheticSmallCapsAllowed, open_type_caps_support.cc:280 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSmallCapsNoSynthesis(t *testing.T) {
	latin, libertine := latinFont(), libertineFont(t)
	for _, tc := range []struct {
		name, text string
		font       *Font
		caps       FontVariantCaps
		want       []capsRun
	}{
		{"without smcp", "Hello", latin, FontVariantCapsSmallCaps, []capsRun{{5, 16, "Hello", "", nil}}},
		{"all-small-caps without smcp", "Hello", latin, FontVariantCapsAllSmallCaps, []capsRun{{5, 16, "Hello", "", nil}}},
		{"with smcp", "Hello", libertine, FontVariantCapsSmallCaps, []capsRun{{5, 16, "Hello", "smcp", nil}}},
		{"petite-caps with smcp", "Hello", libertine, FontVariantCapsPetiteCaps, []capsRun{{5, 16, "Hello", "smcp", nil}}},
		// The text is not split and not changed: smcp for the whole of it.
		{"unicase with smcp", "aB1", libertine, FontVariantCapsUnicase, []capsRun{{3, 16, "aB1", "smcp", nil}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCaps(t, tc.font.withVariantCaps(tc.caps, true), FontDescription{Size: 16}, tc.text, tc.want)
		})
	}
}

// Letters of the same size are kerned, letters of two sizes are not: they
// are in two fonts.
func TestSmallCapsKerning(t *testing.T) {
	font := latinFont()
	caps := func(text string) float64 {
		return NewHarfBuzzShaper(text).Shape(font.withVariantCaps(FontVariantCapsSmallCaps, false), FontDescription{Size: 100}, geometry.DirectionLTR, 0, len(text)).Width
	}
	if got, want := caps("Av"), font.Shape("A", nil, 100, nil).Width+font.Shape("V", nil, 70, nil).Width; got != want {
		t.Errorf("width of Av = %v, want %v, A and a small V without kerning", got, want)
	}
	kerned := font.Shape("AV", nil, 70, nil).Width
	if apart := font.Shape("A", nil, 70, nil).Width + font.Shape("V", nil, 70, nil).Width; kerned >= apart {
		t.Fatalf("AV is not kerned: %v wide, %v apart", kerned, apart)
	}
	if got := caps("av"); got != kerned {
		t.Errorf("width of av = %v, want %v, small capitals with kerning", got, kerned)
	}
}

// Only what is in the range to shape is, though the text is split from the
// start of the segment (harfbuzz_shaper.cc:985-995 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSmallCapsOfRange(t *testing.T) {
	const text = "abCDßfgHi"
	font := latinFont()
	for _, tc := range []struct {
		start, end int
		want       []capsRun
	}{
		{1, 3, []capsRun{{2, 11, "B", "", nil}, {3, 16, "C", "", nil}}},
		{2, 4, []capsRun{{4, 16, "CD", "", nil}}},
		{5, 6, []capsRun{{6, 11, "F", "", nil}}},
		{4, 8, []capsRun{{7, 11, "SSFG", "", []int{4, 4, 5, 6}}, {8, 16, "H", "", nil}}},
		{8, 9, []capsRun{{9, 11, "I", "", nil}}},
	} {
		checkCapsRuns(t, font.withVariantCaps(FontVariantCapsSmallCaps, false), FontDescription{Size: 16}, text, tc.start, tc.end, tc.want)
	}
}

// Each font of the list is asked for the feature by itself, and its
// unicode-range is for the characters it is given: the capitals.
func TestSmallCapsPerFont(t *testing.T) {
	fr := NewFontRegistry()
	libertine := registerTestFace(t, fr, "LOU1313-smcp", "LinLibertine_Re-4.7.5.woff", fetchCSSFontsFont, css.UnicodeRange{From: 'a', To: 'm'})
	capitals := registerTestFace(t, fr, "LOU1313-capitals", "LiberationSerif-Regular.ttf", fetchTestFont, css.UnicodeRange{From: 'A', To: 'Z'})
	rest := registerTestFace(t, fr, "LOU1313-rest", "LiberationSans-Regular.ttf", fetchTestFont)
	font := fontOfFamily(configWithRegistry(fr), "LOU1313-smcp, LOU1313-capitals, LOU1313-rest", fontselection.NormalRequest)
	const text = "anBo1"
	result := NewHarfBuzzShaper(text).Shape(font.withVariantCaps(FontVariantCapsSmallCaps, false), FontDescription{Size: 16}, geometry.DirectionLTR, 0, len(text))
	type fontRun struct {
		text, path string
		size       float64
	}
	var got []fontRun
	for _, run := range result.Runs {
		got = append(got, fontRun{text[run.StartIndex:run.EndIndex()], run.FontPath, run.FontSize})
	}
	want := []fontRun{{"a", libertine, 16}, {"n", capitals, 11}, {"B", capitals, 16}, {"o", capitals, 11}, {"1", rest, 16}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("runs = %v, want %v", got, want)
	}
}

// Upright vertical text has small capitals of the smaller font's vertical
// advance.
func TestSmallCapsUprightVertical(t *testing.T) {
	description := FontDescription{Size: 20, Orientation: css.FontOrientationVerticalUpright}
	checkCaps(t, latinFont().withVariantCaps(FontVariantCapsSmallCaps, false), description, "Hßo", []capsRun{{1, 20, "H", "", nil}, {3, 14, "SSO", "", []int{1, 1, 2}}})
}

// Right-to-left text has its glyphs in visual order, last character first.
func TestSmallCapsRightToLeft(t *testing.T) {
	font := latinFont()
	const text = "Aßb"
	result := NewHarfBuzzShaper(text).Shape(font.withVariantCaps(FontVariantCapsSmallCaps, false), FontDescription{Size: 20}, geometry.DirectionRTL, 0, len(text))
	checkConsistency(t, result)
	if len(result.Runs) != 2 {
		t.Fatalf("runs = %v, want A and the small capitals", shapedRuns(text, result))
	}
	clusters := runClusters(text, &result.Runs[1])
	if want := []int{2, 1, 1}; !slices.Equal(clusters, want) || result.Runs[1].FontSize != 14 {
		t.Errorf("the small capitals are of the characters %v at %v, want %v at 14", clusters, result.Runs[1].FontSize, want)
	}
}

// The small font is 0.7 of the style's computed size: neither its
// font-size-adjust nor the face's size-adjust is applied to it
// (SimpleFontData::CreateScaledFontData, simple_font_data.cc:311-319 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSmallCapsSizeOfAdjustedFont(t *testing.T) {
	small := func(font *Font, size float64) (advance, opened float64) {
		t.Helper()
		result := NewHarfBuzzShaper("Xx").Shape(font.withVariantCaps(FontVariantCapsSmallCaps, false), FontDescription{Size: size}, geometry.DirectionLTR, 0, 2)
		if len(result.Runs) != 2 {
			t.Fatalf("runs = %v, want X and the small capital", shapedRuns("Xx", result))
		}
		run := &result.Runs[1]
		return run.Width, EffectiveFontSize(run.FontPath, run.FontSize)
	}
	// Ahem's glyphs are as wide as the font size.
	fr := NewFontRegistry()
	font := configWithRegistry(fr).NewFontForPath(sizeAdjustFace(t, fr, "size-adjust: 150%;"))
	if advance, opened := small(font, 20); advance != 14 || opened != 14 {
		t.Errorf("size-adjust: the small capital is %v wide in a font of %v, want 14", advance, opened)
	}

	// Ahem's x-height is 0.8: 0.4 halves the size of the style.
	registerTestFace(t, fr, "LOU1313-Ahem", "Ahem.ttf", fetchTestFont)
	fc := configWithRegistry(fr)
	style := styleWithBuiltFontAt(fc, "20px", "LOU1313-Ahem", "0.4")
	if got := style.GetUsedFontSize(); got != 10 {
		t.Fatalf("the adjusted size = %v, want 10", got)
	}
	if advance, opened := small(fontOfStyle(fc, style), 10); advance != 14 || opened != 14 {
		t.Errorf("font-size-adjust: the small capital is %v wide in a font of %v, want 14", advance, opened)
	}
}

// The small font keeps the variation position of the font, and a font without
// size-adjust its path.
func TestWithoutSizeAdjust(t *testing.T) {
	fr := NewFontRegistry()
	path := sizeAdjustFace(t, fr, "size-adjust: 150%;")
	const position = variedPathSeparator + "77676874" + "700"
	unadjusted := withoutSizeAdjust(path)
	if unadjusted == path {
		t.Errorf("path = %q, still with the size-adjust descriptor", path)
	}
	if got := withoutSizeAdjust(path + position); got != unadjusted+position {
		t.Errorf("path = %q, want %q", got, unadjusted+position)
	}
	latin := latinFont().PrimaryFontPath()
	if got := withoutSizeAdjust(latin + position); got != latin+position {
		t.Errorf("path = %q, want %q", got, latin+position)
	}
}

// A synthesized small capital of an emphasis mark is as large as the mark
// (ShapeResult::EmphasisMarkGlyphData, shape_result.cc:1081-1093 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and neither result is taken for the
// other's: nothing that one Font shapes at one size as text and as a mark is
// shared, whichever comes first.
func TestSmallCapsOfEmphasisMark(t *testing.T) {
	for _, subpixel := range []bool{true, false} {
		for _, markFirst := range []bool{true, false} {
			t.Run(fmt.Sprintf("subpixel positioning %v, mark first %v", subpixel, markFirst), func(t *testing.T) {
				t.Cleanup(SetSubpixelPositioning(subpixel))
				font := DefaultFontConfig().NewFontForPath(bundled("LiberationSerif-Regular.ttf")).withVariantCaps(FontVariantCapsSmallCaps, false)
				for _, mark := range []bool{markFirst, !markFirst, markFirst} {
					for _, orientation := range []css.FontOrientation{css.FontOrientationHorizontal, css.FontOrientationVerticalUpright} {
						size := 13.0 // lroundf(19 * 0.7)
						if mark {
							size = 19
						}
						checkCaps(t, font, FontDescription{Size: 19, Orientation: orientation, EmphasisMark: mark}, "Ab", []capsRun{{1, 19, "A", "", nil}, {2, size, "B", "", nil}})
					}
					// The cached width is that of text.
					if got, want := font.MeasureText("b", 19, nil), font.withVariantCaps(FontVariantCapsNormal, false).MeasureText("B", 13, nil); got != want {
						t.Errorf("b is %v wide as text, want %v", got, want)
					}
				}
			})
		}
	}
}
