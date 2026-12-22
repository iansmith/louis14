package layout

import (
	"strings"
	"testing"
)

// An <img> is laid out with the image its srcset or parent <picture> selects,
// at that candidate's density (LayoutImageResource::GetNaturalDimensions
// scales by HTMLImageElement::ImageDevicePixelRatio). The data: images are
// 60x60 (green) and 10x20.
func TestImageSourceSelectionSizesImage(t *testing.T) {
	images := strings.NewReplacer("BIG", fakeImageDataURL(60, 60), "SMALL", fakeImageDataURL(10, 20))
	for _, tc := range []struct {
		name, body    string
		width, height float64
	}{
		{"picture source", `<picture><source srcset="BIG"><img id="i"></picture>`, 60, 60},
		{"picture source over src", `<picture><source srcset="BIG"><img id="i" src="SMALL"></picture>`, 60, 60},
		{"2x candidate", `<img id="i" srcset="BIG 2x">`, 30, 30},
		{"width descriptor", `<img id="i" srcset="BIG 120w" sizes="30px">`, 15, 15},
		{"media falls back to src", `<picture><source srcset="BIG" media="(min-width: 9000px)"><img id="i" src="SMALL"></picture>`, 10, 20},
		{"sizes against the viewport", `<img id="i" srcset="BIG 400w" sizes="10vw">`, 12, 12},
	} {
		page := `<!DOCTYPE html><style>body{margin:0}img{display:block}</style><body>` + images.Replace(tc.body)
		box := findBoxByID(layoutRootTestHTML(t, page), "i")
		if box == nil {
			t.Fatalf("%s: no box for the img", tc.name)
		}
		if box.Width != tc.width || box.Height != tc.height {
			t.Errorf("%s: img is %vx%v, want %vx%v", tc.name, box.Width, box.Height, tc.width, tc.height)
		}
	}
}
