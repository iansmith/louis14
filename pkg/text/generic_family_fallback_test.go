package text

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// fontOfFamily returns fc's Font of a font-family value as layout and paint
// make it: with what css.Style says of the family.
func fontOfFamily(fc FontConfig, family string, request fontselection.FontSelectionRequest) *Font {
	style := styleWith("font-family", family)
	return fc.NewFont(family, request, style.IsMonospaceFamily(), style.IsAhemFamily(), true, css.FontSynthesisStyleAuto)
}

// listFonts returns the files of the fonts of the list, to its end.
func listFonts(l *FontFallbackList) []string {
	var files []string
	for i := 0; ; i++ {
		data := l.FontDataAt(i)
		if data == nil {
			return files
		}
		files = append(files, filepath.Base(data.faces[0].fontPath))
	}
}

// After the families of font-family the list has the standard font, for
// every list: the lone generic monospace has it as a list that ends in
// monospace has (FontFallbackList::GetFontData,
// platform/fonts/font_fallback_list.cc:179-187 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :181-189 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Which fonts a list has is the
// matching of its names; FontDescription::IsMonospace() is the default font
// size alone (LOU-1176).
func TestFontFallbackListEndsWithTheStandardFont(t *testing.T) {
	want := []string{"LiberationMono-Regular.ttf", "LiberationSerif-Regular.ttf"}
	for _, family := range []string{`monospace`, `MONOSPACE`, `Consolas, monospace`, `monospace, Consolas`, `"monospace"`} {
		if got := listFonts(fontOfFamily(DefaultFontConfig(), family, fontselection.NormalRequest).fontFallbackList); !slices.Equal(got, want) {
			t.Errorf("font-family: %s: fonts = %v, want %v", family, got, want)
		}
	}
}

// System fallback has no generic family: Blink asks fontconfig for a font
// that has the character with the description's locale alone
// (FontCache::PlatformFallbackFontForCharacter,
// platform/fonts/linux/font_cache_linux.cc:68-114 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :66-94 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a monospace text has the font
// a serif one has, in its own face.
func TestSystemFallbackHasNoGenericFamily(t *testing.T) {
	for _, locale := range []string{"", "ja"} {
		fc := DefaultFontConfig().WithLocale(locale)
		serif := fontOfFamily(fc, `serif`, weightOf(700)).fontFallbackList
		for _, family := range []string{`monospace`, `Consolas, monospace`} {
			l := fontOfFamily(fc, family, weightOf(700)).fontFallbackList
			for _, c := range []rune{'a', '\u03B1', '\u2192', '\u25CF', '\u4EBA', '\uFF0C'} {
				want := serif.fallbackFontForCharacter(c, FontFallbackPriorityText)
				if got := l.fallbackFontForCharacter(c, FontFallbackPriorityText); got != want {
					t.Errorf("locale %q, font-family: %s: fallback for %U = %q, want the serif list's %q", locale, family, c, got, want)
				}
			}
		}
	}
}

// The last resort font is that of the description's generic family, which
// is the last generic keyword of font-family: a quoted name is a family,
// no keyword (StyleBuilderConverterBase::ConvertFontFamily,
// core/css/resolver/style_builder_converter.cc:508-581 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :505-578 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; GetFallbackFontFamily,
// platform/fonts/alternate_font_family.h:107-124 at both;
// FontCache::GetLastResortFallbackFont,
// platform/fonts/skia/font_cache_skia.cc:148-174 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :146-172 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Without one, and for a generic
// family no bundled font stands for, it is "Sans".
func TestLastResortFallbackFontFollowsTheGenericFamily(t *testing.T) {
	for _, tc := range []struct{ family, want string }{
		{`monospace`, "LiberationMono-Regular.ttf"},
		{`MonoSpace`, "LiberationMono-Regular.ttf"},
		{`Consolas, monospace`, "LiberationMono-Regular.ttf"},
		{`monospace, Arial`, "LiberationMono-Regular.ttf"},
		{`monospace, "serif"`, "LiberationMono-Regular.ttf"},
		{`monospace, serif`, "LiberationSerif-Regular.ttf"},
		{`serif`, "LiberationSerif-Regular.ttf"},
		{`Arial, serif , "Some Face"`, "LiberationSerif-Regular.ttf"},
		{`serif, sans-serif`, "LiberationSans-Regular.ttf"},
		{`serif, cursive`, "LiberationSans-Regular.ttf"},
		{`fantasy`, "LiberationSans-Regular.ttf"},
		{`serif, -webkit-body`, "LiberationSans-Regular.ttf"},
		{`"monospace"`, "LiberationSans-Regular.ttf"},
		{`'serif'`, "LiberationSans-Regular.ttf"},
		// U+017F folds to s in Unicode, not in ASCII.
		{"mono\u017Fpace", "LiberationSans-Regular.ttf"},
		{`Courier New`, "LiberationSans-Regular.ttf"},
		{`Arial`, "LiberationSans-Regular.ttf"},
		{``, "LiberationSans-Regular.ttf"},
	} {
		l := fontOfFamily(DefaultFontConfig(), tc.family, fontselection.NormalRequest).fontFallbackList
		if got := filepath.Base(l.getLastResortFallbackFont()); got != tc.want {
			t.Errorf("font-family: %s: last resort font = %s, want %s", tc.family, got, tc.want)
		}
	}
	if got, want := fontOfFamily(DefaultFontConfig(), `monospace`, weightOf(700)).fontFallbackList.getLastResortFallbackFont(), bundled("LiberationMono-Bold.ttf"); got != want {
		t.Errorf("bold monospace: last resort font = %q, want %q", got, want)
	}
}

// firstInLiberationSans is a character that, of the fonts of system fallback,
// Liberation Sans is the first to have: U+263F MERCURY.
const firstInLiberationSans = '\u263F'

// Liberation Sans is a font of system fallback, as every installed font is
// in fontconfig's sorted set (gfx::CachedFontSet,
// ui/gfx/font_fallback_linux.cc:454-479 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a character no font before it has
// is drawn whatever the last resort font of the list is.
func TestSystemFallbackHasLiberationSans(t *testing.T) {
	sans := bundled("LiberationSans-Regular.ttf")
	for _, family := range []string{`serif`, `monospace`, `Consolas, monospace`, `Arial`, `"Some Face"`} {
		f := fontOfFamily(DefaultFontConfig(), family, fontselection.NormalRequest)
		if got := f.fontFallbackList.fallbackFontForCharacter(firstInLiberationSans, FontFallbackPriorityText); got != sans {
			t.Errorf("font-family: %s: fallback for %U = %q, want Liberation Sans", family, firstInLiberationSans, got)
		}
		r := f.Shape(string(firstInLiberationSans), nil, 20, nil)
		if got, want := runFonts(r), []string{sans}; !slices.Equal(got, want) {
			t.Errorf("font-family: %s: run fonts = %v, want %v", family, got, want)
		}
		if ids := glyphIDs(r); slices.Contains(ids, 0) {
			t.Errorf("font-family: %s: %U is .notdef", family, firstInLiberationSans)
		}
	}
}

// DejaVu Sans is a font of system fallback too, for every character it has, of
// whatever script. It comes after Liberation Sans, and a character with emoji
// presentation has the colour emoji font.
func TestSystemFallbackHasDejaVuSans(t *testing.T) {
	dejaVu := bundled("DejaVuSans.ttf")
	const umbrellaWithRain = '\u2614'
	for _, c := range []rune{firstInLiberationSans, umbrellaWithRain} {
		if GlyphForCharacter(dejaVu, 16, c) == 0 {
			t.Fatalf("test premise: %s has a glyph for %U", dejaVu, c)
		}
	}
	checkFallbackFonts(t, "", string(firstInLiberationSans), bundled("LiberationSans-Regular.ttf"), bundled("LiberationSans-Bold.ttf"))
	checkFallbackFonts(t, "", "\u1681\u1401", dejaVu, bundled("DejaVuSans-Bold.ttf")) // Ogham, Canadian Aboriginal
	r := newTestFont(DefaultFontConfig(), "serif").Shape(string(umbrellaWithRain), nil, 20, nil)
	if got, want := runFonts(r), []string{bundled("NotoColorEmoji-Regular.ttf")}; !slices.Equal(got, want) {
		t.Errorf("run fonts of %U = %v, want %v", umbrellaWithRain, got, want)
	}
}

// The font of a row need not be in the checkout: fonts/ is not in the
// repository. System fallback goes on to the next font that has the character,
// as fontconfig's set has only the fonts that are installed. The fonts are
// looked for beside the program (defaultFontsDir), so the test runs itself again
// next to a directory without the files of DejaVu Sans.
func TestSystemFallbackWithoutDejaVuSans(t *testing.T) {
	const childEnv = "LOUIS14_WITHOUT_DEJAVU_SANS_CHILD"
	if os.Getenv(childEnv) != "" {
		kufi, kufiBold := bundled("NotoKufiArabic-Regular.ttf"), bundled("NotoKufiArabic-Bold.ttf")
		for _, locale := range []string{"", "en", "ar", "ur"} {
			checkFallbackFonts(t, locale, "\u0627\u06C3\u06D2", kufi, kufiBold)
		}
		emoji := bundled("NotoColorEmoji-Regular.ttf")
		checkFallbackFonts(t, "", "\U0001F600", emoji, emoji)
		checkFallbackFonts(t, "", "\u1681", "", "") // Ogham, which no other font has
		return
	}

	root := t.TempDir()
	program, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"bin", "fonts"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	copied := filepath.Join(root, "bin", "text.test")
	if err := os.WriteFile(copied, program, 0o755); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(defaultFontsDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasPrefix(file.Name(), "DejaVuSans") {
			continue
		}
		if err := os.Symlink(bundled(file.Name()), filepath.Join(root, "fonts", file.Name())); err != nil {
			t.Fatal(err)
		}
	}
	child := exec.Command(copied, "-test.run=^"+t.Name()+"$")
	child.Env = append(os.Environ(), childEnv+"=1")
	if out, err := child.CombinedOutput(); err != nil {
		t.Errorf("without DejaVu Sans: %v\n%s", err, out)
	}
}
