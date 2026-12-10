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

// A family's face is the font file its current @font-face rule names: when
// a script replaces the rule, or a later document gives the same family
// another file, layout and paint use the new file. Blink's FontFace owns
// its font data and the FontFaceCache is keyed by the rule
// (ScopedStyleResolver::AddFontFaceRules,
// third_party/blink/renderer/core/css/resolver/scoped_style_resolver.cc:83-105;
// StyleEngine::RemoveFontFaceRules, core/css/style_engine.cc:1112-1125 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRenderHTMLToFileWithBase_FontFaceFileReplaced(t *testing.T) {
	ahem, err := os.ReadFile(text.DefaultFontConfig().Ahem)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.ReadFile(text.DefaultFontConfig().Bold)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range map[string][]byte{"ahem.ttf": ahem, "other.ttf": other} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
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
