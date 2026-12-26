package js

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"louis14/pkg/geometry"
	"louis14/pkg/images"
	"louis14/pkg/render"
	"louis14/pkg/text"
	stdnet "louis14/std/net"
)

// What drawImage and createPattern do with a CSSImageValue and with the
// style values that are none, in the order Chrome 159 reports the failures
// (Canvas2DRecorderContext::drawImage and ::createPattern, modules/canvas/
// canvas2d/canvas_2d_recorder_context.cc:2053 and :2486 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCSSImageValueSource(t *testing.T) { runChrome159Scenario(t, "css_image_value_source") }

// cssImageValuePixelDifferences are the cases that do not paint as in Chrome,
// for a reason every image source has, not only a CSSImageValue.
var cssImageValuePixelDifferences = map[string]string{
	"size from-image drawImage scaled":      scaledSVGPixels,
	"otherSize from-image drawImage scaled": scaledSVGPixels,
	"dataSVG from-image drawImage scaled":   scaledSVGPixels,
	"new data":                              "a base64 data: URL with a fragment does not decode (std/net.DecodeDataURL)",
}

const scaledSVGPixels = "an SVG image is drawn at its natural size and its pixels scaled, in Blink the drawing is scaled"

// The pixels drawImage and createPattern paint for a CSSImageValue, against
// Chrome 159's (testdata/chrome159/css_image_value_pixels.js and .txt):
// images of the page's origin and of another one, with an EXIF orientation,
// under each image-orientation of the canvas; SVG images with and without a
// natural size; broken and missing images; and an image at each moment of
// its load, of elements that are rendered and that are not.
//
// Chrome lets no script read a canvas such a value was drawn on
// (CSSStyleImageValue::WouldTaintOrigin, core/css/cssom/
// css_style_image_value.h:33 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// so the bytes were read from screenshots (testdata/chrome159/README.md).
func TestCSSImageValuePixels(t *testing.T) {
	const name = "css_image_value_pixels"
	const otherOrigin = "http://other.test:8000"
	doc := parseHTMLAt(t, testPageURL, "")
	doc.Scripts = append(doc.Scripts, `var other = "`+otherOrigin+`/dir/";`+readChrome159File(t, name+".js")+keepChrome159Canvas+`
		// The page waits for the cases the script paints after 1500 ms.
		document.documentElement.className = "reftest-wait";
		setTimeout(function() { document.documentElement.className = ""; }, 1600);
		run(keepCanvas);`)

	engine := New()
	engine.SetImageFetcher(images.BytesFetcher(stdnet.RequestResource(func(uri string) ([]byte, error) {
		uri, _, _ = strings.Cut(uri, "?")
		return os.ReadFile(filepath.Join("testdata", "chrome159", name, filepath.Base(uri)))
	})))
	draw := render.SVGImageForCanvas(text.DefaultFontConfig())
	engine.SetSVGImageForCanvas(func(svg *images.SVGImage, size geometry.SizeF) image.Image {
		if want := (geometry.SizeF{Width: 4, Height: 3}); size != want {
			t.Errorf("an SVG image was asked for under the default object size %v, its natural size is %v", size, want)
		}
		return draw(svg, size)
	})
	setTestLayout(engine, doc)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	for _, c := range readChrome159Canvases(t, name) {
		t.Run(c.name, func(t *testing.T) {
			if reason, isKnown := cssImageValuePixelDifferences[c.name]; isKnown {
				if len(c.differences(t, doc, 0)) == 0 {
					t.Errorf("the case is Chrome's now, without the difference %q", reason)
				}
				return
			}
			tolerance := 0
			if strings.HasSuffix(c.name, " scaled") {
				// Skia samples a scaled bitmap at sixteenths of a pixel,
				// rounded down, graphics.SampleBilinear at the point
				// itself: up to 3 levels in these images.
				tolerance = 3
			}
			c.compare(t, doc, tolerance)
		})
	}
}
