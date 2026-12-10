package visualtest

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"louis14/pkg/text"
)

// isAhemX reports whether img holds Ahem's 40px "X" at the origin: a filled
// em square, so the midpoints of its edges are ink, which they are not for
// an "X" in any other font.
func isAhemX(img image.Image) bool {
	black := color.RGBA{0, 0, 0, 255}
	for _, p := range [][2]int{{20, 2}, {2, 20}, {37, 20}, {20, 37}} {
		if color.RGBAModel.Convert(img.At(p[0], p[1])) != black {
			return false
		}
	}
	return true
}

// fontFaceFilesDir returns a directory holding ahem.ttf (Ahem), other.ttf
// (another font) and garbage.ttf (not a font).
func fontFaceFilesDir(t *testing.T) string {
	t.Helper()
	ahem, err := os.ReadFile(text.DefaultFontConfig().Ahem)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.ReadFile(text.DefaultFontConfig().Bold)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range map[string][]byte{"ahem.ttf": ahem, "other.ttf": other, "garbage.ttf": []byte("this is not a font file")} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// A family's face is the font file its current @font-face rule names: when
// a script replaces the rule, or a later document gives the same family
// another file, layout and paint use the new file. Blink's FontFace owns
// its font data and the FontFaceCache is keyed by the rule
// (ScopedStyleResolver::AddFontFaceRules,
// third_party/blink/renderer/core/css/resolver/scoped_style_resolver.cc:83-105;
// StyleEngine::RemoveFontFaceRules, core/css/style_engine.cc:1112-1125 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRenderHTMLToFileWithBase_FontFaceFileReplaced(t *testing.T) {
	dir := fontFaceFilesDir(t)
	page := func(family, file, script string) string {
		body := `<!DOCTYPE html><style id="s">@font-face { font-family: ` + family + `; src: url(` + file + `) }</style>` +
			`<style>html, body, p { margin: 0 } p { font: 40px/1 ` + family + ` }</style><p>X</p>`
		if script != "" {
			body += `<script>` + script + `</script>`
		}
		return body
	}
	// replace swaps the family's rule for one naming file.
	replace := func(family, file string) string {
		return `document.getElementById("s").remove(); var s = document.createElement("style"); ` +
			`s.textContent = "@font-face { font-family: ` + family + `; src: url(` + file + `) }"; document.head.appendChild(s)`
	}

	t.Run("replaced by script", func(t *testing.T) {
		if img := renderWithBase(t, dir, 100, 100, page("ReplacedFaceA", "ahem.ttf", replace("ReplacedFaceA", "other.ttf"))); isAhemX(img) {
			t.Errorf("Ahem replaced by another file: the X still paints as Ahem's square")
		}
		if img := renderWithBase(t, dir, 100, 100, page("ReplacedFaceB", "other.ttf", replace("ReplacedFaceB", "ahem.ttf"))); !isAhemX(img) {
			t.Errorf("another file replaced by Ahem: the X does not paint as Ahem's square")
		}
	})

	t.Run("two documents", func(t *testing.T) {
		if img := renderWithBase(t, dir, 100, 100, page("TwoDocumentFaceA", "ahem.ttf", "")); !isAhemX(img) {
			t.Fatalf("first document, Ahem: the X does not paint as Ahem's square")
		}
		if img := renderWithBase(t, dir, 100, 100, page("TwoDocumentFaceA", "other.ttf", "")); isAhemX(img) {
			t.Errorf("second document gives the family another file: the X still paints as Ahem's square")
		}
		if img := renderWithBase(t, dir, 100, 100, page("TwoDocumentFaceB", "other.ttf", "")); isAhemX(img) {
			t.Fatalf("first document, another file: the X paints as Ahem's square")
		}
		if img := renderWithBase(t, dir, 100, 100, page("TwoDocumentFaceB", "ahem.ttf", "")); !isAhemX(img) {
			t.Errorf("second document gives the family Ahem: the X does not paint as Ahem's square")
		}
	})
}

// A later @font-face of the family that cannot serve the text — its file is
// not a font, or its unicode-range holds other characters — leaves the
// earlier face in use: CSSSegmentedFontFace::GetFontData skips a face that
// is not IsValid, and SegmentedFontData::FontDataForCharacter takes the
// first face containing the character (core/css/css_segmented_font_face.cc:
// 127-129, platform/fonts/segmented_font_data.cc:33-40 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRenderHTMLToFileWithBase_LaterFontFaceNotForTheText(t *testing.T) {
	dir := fontFaceFilesDir(t)
	page := func(family, laterFace string) string {
		return `<!DOCTYPE html><style>@font-face { font-family: ` + family + `; src: url(ahem.ttf) } ` +
			`@font-face { font-family: ` + family + `; ` + laterFace + ` } ` +
			`html, body, p { margin: 0 } p { font: 40px/1 ` + family + ` }</style><p>X</p>`
	}
	for _, c := range []struct{ name, family, laterFace string }{
		{"file is not a font", "LaterFaceNotAFont", `src: url(garbage.ttf)`},
		{"unicode-range without the X", "LaterFaceOtherRange", `src: url(other.ttf); unicode-range: U+41`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if img := renderWithBase(t, dir, 100, 100, page(c.family, c.laterFace)); !isAhemX(img) {
				t.Errorf("the X does not paint as Ahem's square")
			}
		})
	}
}
