package visualtest

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

// The fonts a page is laid out and painted with are the @font-face rules of
// the sheets active when it is laid out, not of the sheets active before
// its scripts ran: a sheet becoming active adds its faces to the document's
// font face cache (ScopedStyleResolver::AppendActiveStyleSheets →
// AddFontFaceRules,
// third_party/blink/renderer/core/css/resolver/scoped_style_resolver.cc:83-105,
// :114-141 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), in the active style
// update before each style recalc (StyleEngine::UpdateActiveStyleSheets,
// core/css/style_engine.cc:674).
//
// Each page sets one 40px "X" at the origin in a face served by Ahem, whose
// "X" is a filled em square; in any other font the midpoints of the square's
// edges are not ink.
func TestRenderHTMLToFileWithBase_FontFaceOfSheetScriptTurnsOn(t *testing.T) {
	ahem, err := os.ReadFile(filepath.Join("..", "..", "fonts", "Ahem.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	const (
		face  = `@font-face { font-family: ScriptFace; src: url(ScriptFace.ttf) }`
		usage = `<style>html, body, p { margin: 0 } p { font: 40px/1 ScriptFace }</style><p>X</p>`
	)
	cases := []struct {
		name string
		page string
	}{
		{"active from the start", `<style>` + face + `</style>` + usage},
		{"style media set by script", `<style id="s" media="print">` + face + `</style>` + usage +
			`<script>document.getElementById("s").media = "all"</script>`},
		{"link media set by script", `<link id="s" rel="stylesheet" media="print" href="face.css">` + usage +
			`<script>document.getElementById("s").media = "all"</script>`},
		{"link media set by its onload", `<link rel="stylesheet" media="print" href="face.css" onload="this.media = 'all'">` + usage},
		{"style inserted by script", usage +
			`<script>var s = document.createElement("style"); s.textContent = "` + face + `"; document.head.appendChild(s)</script>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, data := range map[string][]byte{"ScriptFace.ttf": ahem, "face.css": []byte(face)} {
				if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			img := renderWithBase(t, dir, 100, 100, `<!DOCTYPE html>`+tc.page)
			black := color.RGBA{0, 0, 0, 255}
			for _, p := range [][2]int{{20, 2}, {2, 20}, {37, 20}, {20, 37}} {
				assertPixel(t, img, p[0], p[1], black, "edge midpoint of the Ahem X")
			}
		})
	}
}
