package text

import (
	"os"
	"testing"
)

// A registered face is identified by its bytes, not by its family name: two
// @font-face rules that give one family different font files, in one
// document after another or in two documents of one process, each get the
// face their own file holds. No Blink analog for the name: a Blink FontFace
// owns its font data and the FontFaceCache is keyed by the rule
// (ScopedStyleResolver::AddFontFaceRules,
// third_party/blink/renderer/core/css/resolver/scoped_style_resolver.cc:83-105
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14's GlyphProvider keys
// its buffers and its opened fonts by (family, variant).
func TestRegisterFontFaceIdentifiesFaceByBytes(t *testing.T) {
	ahem, err := os.ReadFile(DefaultFontConfig().Ahem)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.ReadFile(DefaultFontConfig().Bold)
	if err != nil {
		t.Fatal(err)
	}
	fetcher := func(url string) ([]byte, error) {
		if url == "ahem.ttf" {
			return ahem, nil
		}
		return other, nil
	}
	// width is the advance of a 40px "X" in the font at path.
	width := func(path string) float64 {
		w, _ := MeasureText("X", 40, path, nil)
		return w.Float64()
	}
	register := func(t *testing.T, family, url string) string {
		t.Helper()
		registry := NewFontRegistry()
		path, err := registry.RegisterFontFace(family, url, "", "normal", "normal", fetcher)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	otherWidth := width(DefaultFontConfig().Bold)
	if otherWidth == 40 {
		t.Fatal("the second font's X is 40px wide like Ahem's: the test cannot tell the faces apart")
	}

	for _, order := range [][2]string{{"ahem.ttf", "other.ttf"}, {"other.ttf", "ahem.ttf"}} {
		family := "IdentityFace-" + order[0]
		want := map[string]float64{"ahem.ttf": 40, "other.ttf": otherWidth}
		firstPath := register(t, family, order[0])
		if got := width(firstPath); got != want[order[0]] {
			t.Fatalf("%s: X is %vpx wide, want %v", order[0], got, want[order[0]])
		}
		secondPath := register(t, family, order[1])
		if got := width(secondPath); got != want[order[1]] {
			t.Errorf("%s registered after %s under the same family: X is %vpx wide, want %v", order[1], order[0], got, want[order[1]])
		}
		// The first document's face is still its own.
		if got := width(firstPath); got != want[order[0]] {
			t.Errorf("%s after %s was registered under the same family: X is %vpx wide, want %v", order[0], order[1], got, want[order[0]])
		}
	}
}
