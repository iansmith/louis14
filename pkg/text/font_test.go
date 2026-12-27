package text

import (
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

func runFonts(r *ShapeResult) []string {
	var fonts []string
	for _, run := range r.Runs {
		fonts = append(fonts, run.FontPath)
	}
	return fonts
}

// wantShapedFonts checks the fonts of the runs, and the used fonts, of "1"
// and c shaped in f, the font of family.
func wantShapedFonts(t *testing.T, f *Font, family string, c rune, want ...string) {
	t.Helper()
	r := f.Shape("1"+string(c), nil, 20, nil)
	if got := runFonts(r); !slices.Equal(got, want) {
		t.Errorf("font-family: %s, %U: run fonts = %v, want %v", family, c, got, want)
	}
	var used []UsedFont
	for _, path := range want {
		used = append(used, UsedFont{FontPath: path, FontSize: 20})
	}
	if got := r.UsedFonts(); !slices.Equal(got, used) {
		t.Errorf("font-family: %s, %U: UsedFonts = %v, want %v", family, c, got, used)
	}
}

// Text the primary font has every glyph for is one run, as wide as
// MeasureText has it.
func TestFontShapeSingleRunMatchesMeasureText(t *testing.T) {
	fc := DefaultFontConfig()
	f := newTestFont(fc, "serif")
	const s = "Hello, world"
	r := f.Shape(s, nil, 20, nil)
	if len(r.Runs) != 1 || r.Runs[0].FontPath != f.PrimaryFontPath() || r.Runs[0].NumCharacters != len(s) {
		t.Fatalf("runs = %+v, want one run of the primary font over the text", r.Runs)
	}
	want, _ := MeasureText(s, 20, f.PrimaryFontPath(), nil)
	if got := f.MeasureText(s, 20, nil); got != want {
		t.Errorf("Font.MeasureText = %v, want MeasureText's %v", got, want)
	}
	cum, ok := ShapeAdvances(s, 20, f.PrimaryFontPath(), nil)
	if !ok {
		t.Fatal("ShapeAdvances failed")
	}
	got := f.ShapeAdvances(s, nil, 20, nil)
	for i := range cum.Start {
		if got.Start[i] != cum.Start[i] || got.End[i] != cum.End[i] {
			t.Fatalf("position %d = %v/%v, want %v/%v", i, got.Start[i], got.End[i], cum.Start[i], cum.End[i])
		}
	}
}

// A run mixing Latin with a character only the fallback font covers
// measures the fallback font's advance for it, not .notdef's: the
// character's run is in the fallback font of its script, where one font for
// the whole text gave it Ahem's .notdef (HarfBuzzShaper::ShapeSegment,
// platform/fonts/shaping/harfbuzz_shaper.cc:982-1141 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFontShapeFallsBackPerCharacter(t *testing.T) {
	fc := DefaultFontConfig()
	serif := bundled("LiberationSerif-Regular.ttf")
	const alpha = "\u03B1"
	if GlyphForCharacter(fc.Ahem, 20, '\u03B1') != 0 || GlyphForCharacter(serif, 20, '\u03B1') == 0 {
		t.Fatal("test premise: U+03B1 is in Liberation Serif and not in Ahem")
	}
	f := fc.NewFontForPath(fc.Ahem)
	const s = "X" + alpha + "X"
	r := f.Shape(s, nil, 20, nil)
	if got, want := runFonts(r), []string{fc.Ahem, serif, fc.Ahem}; !slices.Equal(got, want) {
		t.Fatalf("run fonts = %v, want %v", got, want)
	}
	fallback, _ := MeasureText(alpha, 20, serif, nil)
	notdef, _ := MeasureText(alpha, 20, fc.Ahem, nil)
	if fallback == notdef {
		t.Fatal("test premise: Liberation Serif's alpha and Ahem's .notdef advance differently")
	}
	if want := fallback.Float64() + 40; r.Width != want {
		t.Errorf("Width = %v, want %v: two Ahem glyphs and Liberation Serif's alpha (Ahem's .notdef would make it %v)", r.Width, want, notdef.Float64()+40)
	}
	if got := f.MeasureText(s, 20, nil).Float64(); got != r.Width {
		t.Errorf("MeasureText = %v, want the shape result's width %v", got, r.Width)
	}
	if got := f.ShapeAdvances(s, nil, 20, nil).SnappedWidth(1, 1+len(alpha)).Float64(); got != fallback.Float64() {
		t.Errorf("width of the fallback character within the text = %v, want %v", got, fallback.Float64())
	}
}

// A face restricted by unicode-range serves its characters only; the rest
// of the text is in the next family's font (the range set of
// HarfBuzzShaper::ShapeRange, harfbuzz_shaper.cc:1117-1119 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFontShapeUnicodeRangeFace(t *testing.T) {
	fr := NewFontRegistry()
	amp := mustRegister(t, fr, css.FontFaceRule{Family: "lou1126-amp", UnicodeRanges: []css.UnicodeRange{{From: 0x26, To: 0x26}}}, "ahem.ttf", selectionFetcher(t))
	fc := DefaultFontConfig()
	fc.Registry = fr
	if err := fr.ApplyTo(getLayout()); err != nil {
		t.Fatal(err)
	}
	serif := bundled("LiberationSerif-Regular.ttf")
	f := newTestFont(fc, "lou1126-amp, serif")
	r := f.Shape("a&b", nil, 20, nil)
	if got := runFonts(r); len(got) != 3 || got[0] != serif || got[1] != amp || got[2] != serif {
		t.Fatalf("run fonts = %v, want serif, the U+26 face, serif", got)
	}
	a, _ := MeasureText("a", 20, serif, nil)
	b, _ := MeasureText("b", 20, serif, nil)
	if want := a.Float64() + 20 + b.Float64(); r.Width != want {
		t.Errorf("Width = %v, want %v", r.Width, want)
	}
}

// A character no font has is .notdef of the first font tried, as wide as
// that font's .notdef — what shaping with the one font gave.
func TestFontShapeNotdefInFirstFont(t *testing.T) {
	fc := DefaultFontConfig()
	f := newTestFont(fc, "serif")
	const s = "a" + string(noFontCharacter) + "b"
	r := f.Shape(s, nil, 20, nil)
	for _, run := range r.Runs {
		if run.FontPath != f.PrimaryFontPath() {
			t.Fatalf("run fonts = %v, want the primary font throughout", runFonts(r))
		}
	}
	want, _ := MeasureText(s, 20, f.PrimaryFontPath(), nil)
	if got := f.MeasureText(s, 20, nil); got != want {
		t.Errorf("MeasureText = %v, want %v", got, want)
	}
}

// Upright vertical text advances by each run's font's vertical advances;
// with one font that is MeasureTextVerticalFromFont.
func TestFontMeasureTextVertical(t *testing.T) {
	fc := DefaultFontConfig()
	f := newTestFont(fc, "serif")
	want, _ := MeasureTextVerticalFromFont("abc", 20, f.PrimaryFontPath())
	if got := f.MeasureTextVertical("abc", 20, nil); got != want {
		t.Errorf("serif: MeasureTextVertical = %v, want %v", got, want)
	}
	ahem := fc.NewFontForPath(fc.Ahem)
	wantAhem, _ := MeasureTextVerticalFromFont("XX", 20, fc.Ahem)
	serif, _ := MeasureTextVerticalFromFont("\u03B1", 20, bundled("LiberationSerif-Regular.ttf"))
	if got := ahem.MeasureTextVertical("X\u03B1X", 20, nil); got != wantAhem.Add(serif) {
		t.Errorf("Ahem with a fallback character: MeasureTextVertical = %v, want %v", got, wantAhem.Add(serif))
	}
}

// Syriac, which no bundled font has, in a text not marked right-to-left:
// HarfBuzz shapes it right-to-left all the same, and every character is the
// first font's .notdef, as wide as shaping with the one font has it.
func TestFontShapeSyriacWithoutDirectionRun(t *testing.T) {
	fc := DefaultFontConfig()
	for _, s := range []string{"\u0710\u0720 ", "a\u0710\u0720 ", "\u0710\u0720b "} {
		f := fc.NewFontForPath(fc.Ahem)
		r := f.Shape(s, nil, 20, nil)
		for _, run := range r.Runs {
			if run.NumCharacters <= 0 || run.FontPath != fc.Ahem {
				t.Errorf("%q: run %+v, want runs of Ahem with text", s, run)
			}
		}
		want, _ := MeasureText(s, 20, fc.Ahem, nil)
		if got := f.MeasureText(s, 20, nil); got != want {
			t.Errorf("%q: MeasureText = %v, want %v", s, got, want)
		}
	}
}

// A character of a monospace text that the fixed font lacks is set in the
// standard font, which follows the families of every list
// (TestFontFallbackListEndsWithTheStandardFont): there is no fixed font to
// fall back to, as system fallback has no generic family
// (TestSystemFallbackHasNoGenericFamily). A list that ends in monospace has
// the same fonts as the lone monospace.
func TestFontShapeMonospaceFallsBackToTheStandardFont(t *testing.T) {
	mono, serif := bundled("LiberationMono-Regular.ttf"), bundled("LiberationSerif-Regular.ttf")
	for _, family := range []string{`monospace`, `Consolas, monospace`} {
		f := fontOfFamily(DefaultFontConfig(), family, fontselection.NormalRequest)
		for _, c := range []rune{'\u0237', '\u2016'} { // dotless j, double vertical line
			if GlyphForCharacter(mono, 20, c) != 0 || GlyphForCharacter(serif, 20, c) == 0 {
				t.Fatalf("test premise: %U is in Liberation Serif and not in Liberation Mono", c)
			}
			wantShapedFonts(t, f, family, c, mono, serif)
		}
	}
}

// FontConfig.Monospace is not a font of a font-family list: with a
// Latin-only face there, a family that is not installed still takes the
// standard font, and the generic monospace the fixed font, which has these
// characters.
func TestFontConfigMonospaceIsNotInTheFontList(t *testing.T) {
	fc := DefaultFontConfig()
	fc.Monospace = bundled("AtkinsonHyperlegibleMono-Regular.otf")
	mono, serif := bundled("LiberationMono-Regular.ttf"), bundled("LiberationSerif-Regular.ttf")
	for family, want := range map[string]string{`consolas`: serif, `monospace`: mono, `consolas, monospace`: mono} {
		f := fontOfFamily(fc, family, fontselection.NormalRequest)
		for _, c := range []rune{'\u05E9', '\u03B1', '\u0436'} { // Hebrew shin, Greek alpha, Cyrillic zhe
			if GlyphForCharacter(fc.Monospace, 20, c) != 0 || GlyphForCharacter(mono, 20, c) == 0 || GlyphForCharacter(serif, 20, c) == 0 {
				t.Fatalf("test premise: %U is in Liberation Mono and Serif and not in FontConfig.Monospace", c)
			}
			wantShapedFonts(t, f, family, c, want)
		}
	}
}

// Upright vertical text advances by the vertical advance of each
// character's own font.
func TestFontUprightVerticalAdvancesFallBackPerCharacter(t *testing.T) {
	fc := DefaultFontConfig()
	serif := bundled("LiberationSerif-Regular.ttf")
	const alpha = "\u03B1"
	got := fc.NewFontForPath(fc.Ahem).UprightVerticalAdvances("X"+alpha+"X", 20, nil)
	want := []float64{
		UprightVerticalAdvances("X", 20, fc.Ahem, nil)[0],
		UprightVerticalAdvances(alpha, 20, serif, nil)[0],
		UprightVerticalAdvances("X", 20, fc.Ahem, nil)[0],
	}
	if !slices.Equal(got, want) {
		t.Errorf("advances = %v, want %v: Ahem, Liberation Serif, Ahem", got, want)
	}
	clusters := fc.NewFontForPath(fc.Ahem).ShapeUprightVertical("X"+alpha+"X", 20, nil).Clusters()
	if wantClusters := []ShapeResultCluster{
		{Start: 0, End: 1, Advance: want[0], OffsetY: ascentFallback(fc.Ahem, 20), FontPath: fc.Ahem, FontSize: 20},
		{Start: 1, End: 3, Advance: want[1], OffsetY: ascentFallback(serif, 20), FontPath: serif, FontSize: 20},
		{Start: 3, End: 4, Advance: want[2], OffsetY: ascentFallback(fc.Ahem, 20), FontPath: fc.Ahem, FontSize: 20},
	}; !slices.Equal(clusters, wantClusters) {
		t.Errorf("clusters = %v, want %v: one for each character, in its own font's run", clusters, wantClusters)
	}
}

// Two fonts of one font file in different content languages fall back to
// different fonts, so they do not share cached shaping results.
func TestFontCacheKeyIDByLocale(t *testing.T) {
	font := func(locale string) *Font {
		return DefaultFontConfig().WithLocale(locale).NewFontForPath(bundled("LiberationSans-Regular.ttf"))
	}
	if font("ja").cacheKeyID() == font("en").cacheKeyID() {
		t.Error("the fonts of ja and en text have one cache key")
	}
	if font("").cacheKeyID() != font("en").cacheKeyID() {
		t.Error("the fonts of text without a language and of en text, which fall back alike, have two cache keys")
	}
}

// Two fonts that differ in font-variant-caps, or in whether small capitals may
// be synthesized, shape differently, so they do not share cached shaping results.
func TestFontCacheKeyIDByVariantCaps(t *testing.T) {
	font := func() *Font { return DefaultFontConfig().NewFontForPath(bundled("LiberationSans-Regular.ttf")) }
	styled := func(caps, synthesis string) uint32 {
		return font().WithStyle(styleWith("font-variant-caps", caps, "font-synthesis-small-caps", synthesis)).cacheKeyID()
	}
	ids := map[uint32]string{}
	for _, caps := range []string{"small-caps", "all-small-caps", "petite-caps", "all-petite-caps", "unicase", "titling-caps"} {
		for _, synthesis := range []string{"auto", "none"} {
			id := styled(caps, synthesis)
			if other, ok := ids[id]; ok {
				t.Errorf("the fonts of %s, synthesis %s, and of %s have one cache key", caps, synthesis, other)
			}
			ids[id] = caps + ", synthesis " + synthesis
		}
	}
	normal := font().cacheKeyID()
	if other, ok := ids[normal]; ok {
		t.Errorf("the fonts of no property and of %s have one cache key", other)
	}
	if styled("normal", "auto") != normal || styled("normal", "none") != normal {
		t.Error("a font without the property and one with normal have two cache keys")
	}
}

// Two fonts that differ in font-variant-emoji alone choose different fonts
// for an emoji, so they do not share cached shaping results.
func TestFontCacheKeyIDByVariantEmoji(t *testing.T) {
	font := func() *Font { return DefaultFontConfig().NewFontForPath(bundled("LiberationSans-Regular.ttf")) }
	ids := map[uint32]css.FontVariantEmoji{}
	for _, v := range []css.FontVariantEmoji{css.FontVariantEmojiNormal, css.FontVariantEmojiText, css.FontVariantEmojiEmoji, css.FontVariantEmojiUnicode} {
		id := font().WithVariantEmoji(v).cacheKeyID()
		if other, ok := ids[id]; ok {
			t.Errorf("the fonts of font-variant-emoji %v and %v have one cache key", v, other)
		}
		ids[id] = v
	}
	f := font()
	normal := f.cacheKeyID()
	if f.WithVariantEmoji(css.FontVariantEmojiEmoji).cacheKeyID() == normal {
		t.Error("WithVariantEmoji kept the cache key of the font it was made from")
	}
	if f.cacheKeyID() != normal || font().cacheKeyID() != normal || font().WithVariantEmoji(css.FontVariantEmojiNormal).cacheKeyID() != normal {
		t.Error("a font without the property and one with normal have two cache keys")
	}
}
