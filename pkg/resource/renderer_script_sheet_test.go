package resource

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"louis14/pkg/js"
)

// fontFileFetcher serves one font file for every URL ending in .ttf.
type fontFileFetcher struct{ font []byte }

func (f fontFileFetcher) Fetch(uri string) ([]byte, string, error) {
	if strings.HasSuffix(uri, ".ttf") {
		return f.font, "font/ttf", nil
	}
	return nil, "", fmt.Errorf("no resource %q", uri)
}

// The pass that follows the scripts paints with the @font-face rules of the
// sheets active after them: a sheet a script turns on brings its faces with
// it (ScopedStyleResolver::AppendActiveStyleSheets → AddFontFaceRules,
// third_party/blink/renderer/core/css/resolver/scoped_style_resolver.cc:83-105,
// :114-141 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The page must paint
// as the page whose sheet was active from the start, and not as the page
// without the sheet.
func TestRenderUsesFontFacesOfSheetsActiveAfterScripts(t *testing.T) {
	ahem, err := os.ReadFile(filepath.Join("..", "..", "fonts", "Ahem.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	render := func(t *testing.T, sheet string) *image.RGBA {
		t.Helper()
		renderer := NewLouis14Renderer(fontFileFetcher{ahem})
		renderer.SetJSEngine(js.New())
		target := image.NewRGBA(image.Rect(0, 0, 200, 100))
		err := renderer.Render(`<!DOCTYPE html>`+sheet+`<style>html, body, p { margin: 0 } p { font: 40px/1 ScriptFace }</style><p>X</p>
<script>document.getElementById("s").media = "all"</script>`, target)
		if err != nil {
			t.Fatal(err)
		}
		return target
	}
	const face = `@font-face { font-family: ScriptFace; src: url(ScriptFace.ttf) }`
	// The script-activated page first: nothing an earlier render registered
	// can stand in for what it fails to register.
	got := render(t, `<style id="s" media="print">`+face+`</style>`)
	want := render(t, `<style id="s">`+face+`</style>`)
	without := render(t, `<style id="s"></style>`)
	if bytes.Equal(want.Pix, without.Pix) {
		t.Fatal("the face paints nothing: the page does not exercise it")
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Errorf("a sheet a script turned on did not paint as one active from the start (as the page without it: %v)", bytes.Equal(got.Pix, without.Pix))
	}
}
