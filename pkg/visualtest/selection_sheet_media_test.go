package visualtest

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// A ::selection rule paints only from an active sheet: the highlight's
// style is resolved against the sheets whose media attribute matches
// (StyleEngine::RuleSetForSheet,
// third_party/blink/renderer/core/css/style_engine.cc:1016-1022 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, returns no rule set for a
// sheet whose media does not match).
func TestRenderHTMLToFile_SelectionStyleFromActiveSheetsOnly(t *testing.T) {
	page := func(media string) string {
		return `<!DOCTYPE html><style media="` + media + `">::selection { background-color: rgb(255, 0, 0); color: rgb(255, 0, 0) }</style>
<p id="t">selected text</p>
<script>getSelection().selectAllChildren(document.getElementById("t"))</script>`
	}
	// redPixels counts the pure-red pixels of the page rendered at 200x100.
	redPixels := func(t *testing.T, media string) int {
		t.Helper()
		out := filepath.Join(t.TempDir(), "out.png")
		if err := RenderHTMLToFile(page(media), out, 200, 100); err != nil {
			t.Fatalf("RenderHTMLToFile: %v", err)
		}
		f, err := os.Open(out)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		red := color.RGBA{255, 0, 0, 255}
		n := 0
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				if color.RGBAModel.Convert(img.At(x, y)) == red {
					n++
				}
			}
		}
		return n
	}

	if n := redPixels(t, "screen"); n == 0 {
		t.Fatalf("media=screen: the ::selection rule painted no red pixel; the page does not exercise the highlight")
	}
	if n := redPixels(t, "print"); n != 0 {
		t.Errorf("media=print: %d red pixels painted from an inactive sheet's ::selection rule, want 0", n)
	}
}
