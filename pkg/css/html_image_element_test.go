package css

import (
	"testing"

	"louis14/pkg/html"
)

// SelectSourceURL chooses among a parent <picture>'s <source> siblings
// before the <img>, else from the <img>'s srcset and src
// (HTMLImageElement::SelectSourceURL, FindBestFitImageFromPictureParent).
func TestSelectSourceURL(t *testing.T) {
	for _, tc := range []struct {
		name, body, url string
		ratio           float32
	}{
		{"src alone", `<img src="a.png">`, "a.png", 1},
		{"no source at all", `<img>`, "", 1},
		{"srcset density", `<img src="a.png" srcset="b.png 2x, c.png 1x">`, "c.png", 1},
		{"srcset width with sizes", `<img srcset="a.png 100w, b.png 400w" sizes="200px">`, "b.png", 0.5},
		{"srcset width, default 100vw", `<img srcset="a.png 400w, b.png 800w">`, "b.png", 1},
		{"source before img", `<picture><source srcset="s.png"><img src="a.png"></picture>`, "s.png", 1},
		{"source after img", `<picture><img src="a.png"><source srcset="s.png"></picture>`, "a.png", 1},
		{"source outside picture", `<div><source srcset="s.png"><img src="a.png"></div>`, "a.png", 1},
		{"img not a child of picture", `<picture><source srcset="s.png"><span><img src="a.png"></span></picture>`, "a.png", 1},
		{"source without srcset", `<picture><source src="s.png"><source srcset=""><img src="a.png"></picture>`, "a.png", 1},
		{"first matching source wins", `<picture><source srcset="s.png"><source srcset="t.png"><img src="a.png"></picture>`, "s.png", 1},
		{"unsupported type", `<picture><source srcset="s.xyz" type="image/xyz"><source srcset="t.png" type=" image/png ; q=1"><img></picture>`, "t.png", 1},
		// The type has to be one louis14 can decode, or the <img>'s own image
		// would be lost.
		{"undecodable webp", `<picture><source srcset="s.webp" type="image/webp"><img src="a.png">`, "a.png", 1},
		{"undecodable avif", `<picture><source srcset="s.avif" type="image/avif"><img src="a.png">`, "a.png", 1},
		{"undecodable bmp", `<picture><source srcset="s.bmp" type="image/bmp"><img src="a.png">`, "a.png", 1},
		{"undecodable icon", `<picture><source srcset="s.ico" type="image/x-icon"><img src="a.png">`, "a.png", 1},
		{"jpeg type", `<picture><source srcset="s.jpg" type="IMAGE/JPEG"><img>`, "s.jpg", 1},
		{"svg type", `<picture><source srcset="s.svg" type="image/svg+xml"><img></picture>`, "s.svg", 1},
		{"non-image type", `<picture><source srcset="s.html" type="text/html"><img src="a.png"></picture>`, "a.png", 1},
		{"empty type", `<picture><source srcset="s.png" type=""><img></picture>`, "s.png", 1},
		{"media does not match", `<picture><source srcset="s.png" media="(min-width: 900px)"><img src="a.png"></picture>`, "a.png", 1},
		{"media matches", `<picture><source srcset="s.png" media="(max-width: 900px)"><img src="a.png"></picture>`, "s.png", 1},
		{"empty media", `<picture><source srcset="s.png" media=""><img></picture>`, "s.png", 1},
		{"source with no usable candidate", `<picture><source srcset="s.png 1q"><img src="a.png"></picture>`, "a.png", 1},
		{"denser data: candidate costs no download", `<img srcset="a.png 1x, data:,x 2x">`, "data:,x", 0.5},
		{"source sizes", `<picture><source srcset="s.png 100w, t.png 200w" sizes="100px"><img sizes="10px"></picture>`, "s.png", 1},
	} {
		doc, err := html.Parse(`<!DOCTYPE html><body>` + tc.body)
		if err != nil {
			t.Fatal(err)
		}
		img := elementsByTag(doc, "img")[0]
		SelectSourceURL(doc, img, 800, 600)
		if img.ImageSourceURL() != tc.url || img.ImageDevicePixelRatio() != tc.ratio {
			t.Errorf("%s: got %q ratio %v, want %q ratio %v", tc.name,
				img.ImageSourceURL(), img.ImageDevicePixelRatio(), tc.url, tc.ratio)
		}
	}
}
