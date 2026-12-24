package visualtest

import (
	"image/color"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// The base URL of a frame's document: its own URL, then its <base>; a srcdoc
// document falls back to its parent's base (Document::UpdateBaseURL and
// Document::FallbackBaseURL, core/dom/document.cc:5107 and :5157 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
//
// Image names carry a per-run nonce: the image cache is process-global.
func TestRender_BaseURL(t *testing.T) {
	green := color.RGBA{0, 128, 0, 255}
	nonce := strconv.FormatInt(time.Now().UnixNano(), 36)
	const style = `<!doctype html><style>html,body{margin:0}img,iframe,div{display:block}iframe{border:0;width:100px;height:100px}div{width:40px;height:40px}</style>`

	// files writes content, and a green PNG at each of pngs, into a new
	// directory.
	files := func(t *testing.T, content map[string]string, pngs ...string) string {
		t.Helper()
		dir := t.TempDir()
		for name, data := range content {
			writeTestFile(t, filepath.Join(dir, name), data)
		}
		for _, name := range pngs {
			writeSolidPNG(t, filepath.Join(dir, name), green)
		}
		return dir
	}

	t.Run("frame sheets load", func(t *testing.T) {
		dir := files(t, map[string]string{
			"sub/frame.html": style + `<link rel="stylesheet" href="link.css"><style>@import "import.css";</style><div id="a"></div><div id="b"></div>`,
			"sub/link.css":   `#a { background: green }`,
			"sub/import.css": `#b { background: green }`,
		})
		img := renderWithBase(t, dir, 200, 200, style+`<iframe src="sub/frame.html"></iframe>`)
		assertPixel(t, img, 20, 20, green, "the frame's <link> sheet")
		assertPixel(t, img, 20, 60, green, "the frame's @import sheet")
	})

	t.Run("base in a frame", func(t *testing.T) {
		name := "frame-base-" + nonce + ".png"
		dir := files(t, map[string]string{
			"sub/frame.html": style + `<base href="../assets/"><link rel="stylesheet" href="s.css"><img src="` + name + `"><div></div>`,
			"assets/s.css":   `div { background: green }`,
		}, "assets/"+name)
		img := renderWithBase(t, dir, 200, 200, style+`<iframe src="sub/frame.html"></iframe>`)
		assertPixel(t, img, 20, 20, green, "<img> under the frame's <base>")
		assertPixel(t, img, 20, 60, green, "<link> under the frame's <base>")
	})

	t.Run("srcdoc takes the parent's base", func(t *testing.T) {
		name := "srcdoc-" + nonce + ".png"
		dir := files(t, nil, "support/"+name)
		img := renderWithBase(t, dir, 200, 200, style+`<base href="support/"><iframe srcdoc="<style>html,body{margin:0}img{display:block}</style><img src=`+name+`>"></iframe>`)
		assertPixel(t, img, 20, 20, green, "<img> in srcdoc")
	})

	t.Run("img and iframe under a base", func(t *testing.T) {
		name := "top-base-" + nonce + ".png"
		dir := files(t, map[string]string{
			"support/frame.html": style + `<img src="` + name + `">`,
		}, "support/"+name)
		img := renderWithBase(t, dir, 200, 200, style+`<base href="support/"><img src="`+name+`"><iframe src="frame.html"></iframe>`)
		assertPixel(t, img, 20, 20, green, "<img>")
		assertPixel(t, img, 20, 60, green, "<iframe>")
	})
}
