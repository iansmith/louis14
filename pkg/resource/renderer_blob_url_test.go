package resource

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"louis14/pkg/js"
)

// An image a script points at a blob: URL is laid out and painted from the
// blob the document registered: the passes that follow the scripts load
// images through the script engine's fetcher (js.Engine.ImageFetcher), where
// the URL resolves as it does for the script's own request
// (PublicURLManager::Resolve, core/fileapi/public_url_manager.cc:234 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :202 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The page must paint as the one
// whose image has the blob's bytes as a data: URL.
func TestRenderDrawsAnImageOfABlobURL(t *testing.T) {
	green := image.NewRGBA(image.Rect(0, 0, 20, 20))
	draw.Draw(green, green.Bounds(), image.NewUniform(color.RGBA{G: 128, A: 255}), image.Point{}, draw.Src)
	var file bytes.Buffer
	if err := png.Encode(&file, green); err != nil {
		t.Fatal(err)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(file.Bytes())
	render := func(t *testing.T, body string) *image.RGBA {
		t.Helper()
		renderer := NewLouis14Renderer(fontFileFetcher{})
		renderer.SetJSEngine(js.New())
		target := image.NewRGBA(image.Rect(0, 0, 60, 60))
		if err := renderer.Render(`<!DOCTYPE html><style>html, body { margin: 0 } img { display: block }</style>`+body, target); err != nil {
			t.Fatal(err)
		}
		return target
	}
	for _, c := range []struct{ name, body, set string }{
		{"img", `<img id="i"%s>`, `document.getElementById("i").src = url;`},
		// No element's image loader has asked for this one before layout does.
		{"background-image", `<div id="i" style="width: 40px; height: 40px;%s"></div>`, `document.getElementById("i").style.backgroundImage = "url(" + url + ")";`},
	} {
		t.Run(c.name, func(t *testing.T) {
			static := map[string]string{"img": ` src="` + dataURL + `"`, "background-image": ` background-image: url(` + dataURL + `)`}[c.name]
			want := render(t, fmt.Sprintf(c.body, static)+`<script>document.title = "data"</script>`)
			without := render(t, fmt.Sprintf(c.body, "")+`<script>document.title = "none"</script>`)
			if bytes.Equal(want.Pix, without.Pix) {
				t.Fatal("the image paints nothing: the page does not exercise it")
			}
			got := render(t, fmt.Sprintf(c.body, "")+`<script>
fetch("`+dataURL+`").then(response => response.blob()).then(blob => {
  const url = URL.createObjectURL(blob);
  `+c.set+`
});
</script>`)
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("an image of a blob: URL did not paint as the image itself (as the page without an image: %v)", bytes.Equal(got.Pix, without.Pix))
			}
		})
	}
}
