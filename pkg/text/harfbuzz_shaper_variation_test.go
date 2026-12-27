package text

import (
	"os"
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"

	"github.com/go-text/typesetting/language"

	"mazarin/textshape"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b unless another SHA is given.

// The fonts of css-fonts/variation-sequences.html and
// font-variant-emoji-3.html.
const (
	monoEmojiFont             = "NotoEmoji-Regular_subset.ttf"
	colorEmojiFont            = "NotoColorEmoji-Regular_subset.ttf"
	emojiFontWithBaseCharOnly = "NotoEmoji-Regular_without-cmap14-subset.ttf"
	cjkFontWithVs             = "NotoSansJP-Regular_with-cmap14-subset.ttf"
	cjkFontWithBaseCharOnly   = "MPLUS1-Regular_without-cmap14-subset.ttf"
	mathFontWithVs            = "STIXTwoMath-Regular_with-cmap14-subset.ttf"
	mathFontWithBaseCharOnly  = "NotoSansMath-Regular_without-cmap14-subset.ttf"
)

const (
	shakingFace = "\U0001FAE8" // Emoji_Presentation
	infoSource  = "\u2139"     // an emoji with text presentation by default
	mugwort     = "\u8279"
	emptySet    = "\u2205"
	vs15        = string(rune(variationSelector15))
	vs16        = string(rune(variationSelector16))
)

func fetchVariationSequenceFont(url string) ([]byte, error) {
	return os.ReadFile("../visualtest/testdata/wpt-css3/css-fonts/resources/vs/" + url)
}

// variationSequenceFonts registers files as @font-face families of their own
// names and returns the font-family list of them, their paths and the config.
func variationSequenceFonts(t *testing.T, files ...string) (family string, paths []string, fc FontConfig) {
	t.Helper()
	fr := NewFontRegistry()
	for i, file := range files {
		paths = append(paths, registerTestFace(t, fr, file, file, fetchVariationSequenceFont))
		if i > 0 {
			family += ", "
		}
		family += `"` + file + `"`
	}
	return family, paths, configWithRegistry(fr)
}

// The property gives way to a selector in the text, and leaves the priority
// of normal and unicode as it is (ApplyFontVariantEmojiOnFallbackPriority,
// fonts/shaping/harfbuzz_shaper.cc:186-200 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestApplyFontVariantEmojiOnFallbackPriority(t *testing.T) {
	for _, priority := range []FontFallbackPriority{FontFallbackPriorityText, FontFallbackPriorityEmojiText, FontFallbackPriorityEmojiEmoji} {
		for variantEmoji, want := range map[css.FontVariantEmoji]FontFallbackPriority{
			css.FontVariantEmojiNormal:  priority,
			css.FontVariantEmojiText:    FontFallbackPriorityText,
			css.FontVariantEmojiEmoji:   FontFallbackPriorityEmojiEmoji,
			css.FontVariantEmojiUnicode: priority,
		} {
			if got := applyFontVariantEmojiOnFallbackPriority(priority, variantEmoji); got != want {
				t.Errorf("priority %v with %v = %v, want %v", priority, variantEmoji, got, want)
			}
		}
	}
	for _, priority := range []FontFallbackPriority{FontFallbackPriorityEmojiTextWithVs, FontFallbackPriorityEmojiEmojiWithVs} {
		for _, variantEmoji := range []css.FontVariantEmoji{css.FontVariantEmojiText, css.FontVariantEmojiEmoji} {
			if got := applyFontVariantEmojiOnFallbackPriority(priority, variantEmoji); got != priority {
				t.Errorf("priority %v with %v = %v, want it unchanged", priority, variantEmoji, got)
			}
		}
	}
}

// css-fonts/variation-sequences.html: the first font of the list that has
// the sequence, else the first that has the base character: the second pass
// over the list ignores the selectors (kReshapeQueueReset,
// fonts/shaping/harfbuzz_shaper.cc:940-950 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestShapeVariationSequences(t *testing.T) {
	for _, tc := range []struct {
		fonts []string
		text  string
		want  int
	}{
		{[]string{colorEmojiFont, emojiFontWithBaseCharOnly, monoEmojiFont}, shakingFace + vs15, 1},
		{[]string{colorEmojiFont, monoEmojiFont, emojiFontWithBaseCharOnly}, shakingFace + vs15, 1},
		{[]string{monoEmojiFont, emojiFontWithBaseCharOnly, colorEmojiFont}, shakingFace + vs16, 2},
		{[]string{monoEmojiFont, colorEmojiFont}, shakingFace, 0},
		{[]string{cjkFontWithBaseCharOnly, cjkFontWithVs}, mugwort, 0},
		{[]string{cjkFontWithBaseCharOnly, cjkFontWithVs}, mugwort + "\uFE00", 1},
		{[]string{cjkFontWithBaseCharOnly, cjkFontWithVs}, mugwort + "\U000E0102", 1},
		{[]string{cjkFontWithVs, cjkFontWithBaseCharOnly}, mugwort + "\uFE01", 0},
		{[]string{mathFontWithBaseCharOnly, mathFontWithVs}, emptySet + "\uFE00", 1},
		{[]string{mathFontWithBaseCharOnly, mathFontWithVs}, emptySet, 0},
		// No font has the sequence.
		{[]string{mathFontWithBaseCharOnly, cjkFontWithBaseCharOnly}, mugwort + "\U000E0103", 1},
		{[]string{cjkFontWithBaseCharOnly, mathFontWithBaseCharOnly}, mugwort + "\uFE00", 0},
	} {
		family, paths, fc := variationSequenceFonts(t, tc.fonts...)
		for _, direction := range bothDirections {
			r := shapeText(newTestFont(fc, family), tc.text, direction, 0, -1)
			if got, want := runFonts(r), []string{paths[tc.want]}; !slices.Equal(got, want) {
				t.Errorf("%+q in %v, direction %v: fonts %v, want %v", tc.text, tc.fonts, direction, got, want)
			}
			if slices.Contains(glyphIDs(r), kUnmatchedVsGlyphId) || slices.Contains(glyphIDs(r), 0) {
				t.Errorf("%+q in %v: glyphs %v", tc.text, tc.fonts, glyphIDs(r))
			}
		}
	}
}

// css-fonts/font-variant-emoji-3.html and -4.html.
func TestShapeFontVariantEmoji(t *testing.T) {
	for _, tc := range []struct {
		variantEmoji css.FontVariantEmoji
		text         string
		want         string // "" is the first of the list
	}{
		{css.FontVariantEmojiNormal, shakingFace, ""},
		{css.FontVariantEmojiEmoji, shakingFace, colorEmojiFont},
		{css.FontVariantEmojiEmoji, infoSource, colorEmojiFont},
		{css.FontVariantEmojiText, shakingFace, monoEmojiFont},
		{css.FontVariantEmojiUnicode, shakingFace, colorEmojiFont},
		{css.FontVariantEmojiUnicode, infoSource, monoEmojiFont},
		// A selector in the text is before the property.
		{css.FontVariantEmojiEmoji, shakingFace + vs15, monoEmojiFont},
		{css.FontVariantEmojiText, shakingFace + vs16, colorEmojiFont},
		{css.FontVariantEmojiUnicode, shakingFace + vs15, monoEmojiFont},
		{css.FontVariantEmojiUnicode, infoSource + vs16, colorEmojiFont},
	} {
		for _, files := range [][]string{{monoEmojiFont, colorEmojiFont}, {colorEmojiFont, monoEmojiFont}} {
			family, paths, fc := variationSequenceFonts(t, files...)
			want := paths[0]
			if tc.want != "" {
				want = paths[slices.Index(files, tc.want)]
			}
			r := shapeText(newTestFont(fc, family).WithVariantEmoji(tc.variantEmoji), tc.text, geometry.DirectionLTR, 0, -1)
			if got := runFonts(r); !slices.Equal(got, []string{want}) {
				t.Errorf("%+q with %v in %v: fonts %v, want %v", tc.text, tc.variantEmoji, files, got, want)
			}
		}
	}
}

// Emoji the list has in the other presentation alone come from the system's
// colour emoji font; with text, from the list
// (HarfBuzzShaperTest.SystemEmojiVS16 and FontVariantEmojiSystemFallback,
// fonts/shaping/harfbuzz_shaper_test.cc:829-900).
func TestShapeEmojiPresentationSystemFallback(t *testing.T) {
	system := bundled("NotoColorEmoji-Regular.ttf")
	family, paths, fc := variationSequenceFonts(t, monoEmojiFont)
	serif := bundled("LiberationSerif-Regular.ttf")
	for _, tc := range []struct {
		family       string
		variantEmoji css.FontVariantEmoji
		text         string
		want         []string
	}{
		{family, css.FontVariantEmojiNormal, shakingFace + vs16, []string{system}},
		{family, css.FontVariantEmojiNormal, shakingFace, []string{paths[0]}},
		{family, css.FontVariantEmojiEmoji, shakingFace, []string{system}},
		{family, css.FontVariantEmojiText, shakingFace, []string{paths[0]}},
		{family, css.FontVariantEmojiUnicode, shakingFace, []string{system}},
		{family, css.FontVariantEmojiUnicode, infoSource, []string{paths[0]}},
		// css-fonts/font-variant-emoji-5.html: keycaps.
		{"serif", css.FontVariantEmojiEmoji, "X3\u20E3X", []string{serif, system, serif}},
		{"serif", css.FontVariantEmojiNormal, "X4\uFE0F\u20E3X", []string{serif, system, serif}},
		// Letters stay in their font, whatever the property; a digit is an
		// emoji character.
		{"serif", css.FontVariantEmojiEmoji, "a b", []string{serif}},
		{"serif", css.FontVariantEmojiEmoji, "a1b", []string{serif, system, serif}},
		{"serif", css.FontVariantEmojiText, "a1b", []string{serif}},
		{"serif", css.FontVariantEmojiUnicode, "a1b", []string{serif}},
	} {
		r := shapeText(newTestFont(fc, tc.family).WithVariantEmoji(tc.variantEmoji), tc.text, geometry.DirectionLTR, 0, -1)
		if got := runFonts(r); !slices.Equal(got, tc.want) {
			t.Errorf("%+q with %v in %s: fonts %v, want %v", tc.text, tc.variantEmoji, tc.family, got, tc.want)
		}
	}
}

// The first font whose glyph is unmatched keeps the character for the second
// pass, which starts at the first font of the list again, ignores the
// selectors and commits .notdef at its end (ShapeSegment and ChangeStageToVs,
// fonts/shaping/harfbuzz_shaper.cc:931-972, :438-452 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestShapeSegmentSecondPassIgnoresVariationSelectors(t *testing.T) {
	const text = "x"
	list := listOf(simpleFontDataOf("A1"), simpleFontDataOf("B2"))
	type shape struct {
		font string
		mode variationSelectorMode
	}
	var shapes []shape
	rc := &rangeContext{
		font: (&Font{fontFallbackList: list}).WithVariantEmoji(css.FontVariantEmojiEmoji), end: len(text),
		shapeRange: func(font FontDataForRangeSet, start, _ int, _ textshape.Direction, _ language.Script, mode variationSelectorMode, _ []FontFeatureRange) []ShapeResultGlyph {
			shapes = append(shapes, shape{font.fontPath, mode})
			glyph := ShapeResultGlyph{CharacterIndex: start, Advance: 1}
			if font.fontPath == "B2" {
				glyph.Glyph = kUnmatchedVsGlyphId
				if mode == kIgnoreVariationSelector {
					glyph.Glyph = 7
				}
			}
			return []ShapeResultGlyph{glyph}
		},
	}
	result := newShapeResult(0, len(text), geometry.DirectionLTR)
	NewHarfBuzzShaper(text).shapeSegment(rc, RunSegmenterRange{End: len(text), Script: language.Latin}, result)

	if got := runFonts(result); !slices.Equal(got, []string{"B2"}) {
		t.Errorf("fonts = %v, want B2 in the second pass", got)
	}
	n := len(shapes)
	first := []shape{{"A1", kForceVariationSelector16}, {"B2", kForceVariationSelector16}}
	second := []shape{{"A1", kIgnoreVariationSelector}, {"B2", kIgnoreVariationSelector}}
	if n < 4 || !slices.Equal(shapes[:2], first) || !slices.Equal(shapes[n-2:], second) {
		t.Errorf("shaped with %v, want %v first and %v last", shapes, first, second)
	}
}

// A selector takes part in the range of the character before it: Blink's
// range check is on the base character (harfbuzz_face.cc:97-100).
func TestShapeVariationSequenceInUnicodeRange(t *testing.T) {
	fr := NewFontRegistry()
	path := registerTestFace(t, fr, "ranged", cjkFontWithVs, fetchVariationSequenceFont, css.UnicodeRange{From: 0x8279, To: 0x8279})
	registerTestFace(t, fr, "base", cjkFontWithBaseCharOnly, fetchVariationSequenceFont)
	r := shapeText(newTestFont(configWithRegistry(fr), "base, ranged"), mugwort+"\uFE01", geometry.DirectionLTR, 0, -1)
	if got := runFonts(r); !slices.Equal(got, []string{path}) {
		t.Errorf("fonts = %v, want the ranged face", got)
	}
}

// A character the font may not be used for has one .notdef glyph, whether or
// not a selector follows: HarfBuzz hides the selector, a default ignorable.
func TestShapeOutOfRangeVariationSequenceHasOneNotdef(t *testing.T) {
	_, paths, fc := variationSequenceFonts(t, cjkFontWithVs)
	shaper := horizontalGlyphShaper(20, nil)
	text := mugwort + "\uFE00" + mugwort + "\U000E0102"
	for _, r := range []css.UnicodeRange{{From: 'A', To: 'Z'}, {From: 0xFE00, To: 0xFE0F}} {
		font := FontDataForRangeSet{fontPath: paths[0], ranges: []css.UnicodeRange{r}}
		for direction, want := range map[textshape.Direction][]int{textshape.LTR: {0, 6}, textshape.RTL: {6, 0}} {
			var got []int
			for _, g := range shapeRangeWith(text, defaultLocale, fc.Registry, shaper, shaper, nil)(font, 0, len(text), direction, language.Han, kUseSpecifiedVariationSelector, nil) {
				if g.Glyph != 0 {
					t.Errorf("range %v, direction %v: glyph %+v is not .notdef", r, direction, g)
				}
				got = append(got, g.CharacterIndex)
			}
			if !slices.Equal(got, want) {
				t.Errorf("range %v, direction %v: glyphs of the characters at %v, want %v", r, direction, got, want)
			}
		}
	}
}
