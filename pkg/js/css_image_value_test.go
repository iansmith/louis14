package js

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"louis14/pkg/geometry"
	"louis14/pkg/html"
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

// cssImageValuePixels names the recording of TestCSSImageValuePixels and the
// directory with its images.
const cssImageValuePixels = "css_image_value_pixels"

// cssImageValueFetcher finds a file of that directory at any URL with its
// name.
var cssImageValueFetcher = images.BytesFetcher(stdnet.RequestResource(func(uri string) ([]byte, error) {
	uri, _, _ = strings.Cut(uri, "?")
	return os.ReadFile(filepath.Join("testdata", "chrome159", cssImageValuePixels, filepath.Base(uri)))
}))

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
	const name = cssImageValuePixels
	const otherOrigin = "http://other.test:8000"
	doc := parseHTMLAt(t, testPageURL, "")
	doc.Scripts = append(doc.Scripts, `var other = "`+otherOrigin+`/dir/";`+readChrome159File(t, name+".js")+keepChrome159Canvas+`
		// The page waits for the cases the script paints after 1500 ms.
		document.documentElement.className = "reftest-wait";
		setTimeout(function() { document.documentElement.className = ""; }, 1600);
		run(keepCanvas);`)

	engine := New()
	engine.SetImageFetcher(cssImageValueFetcher)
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

// expectCanvasPainted reports an error unless the canvas #c of doc has a paint
// at its first pixel.
func expectCanvasPainted(t *testing.T, doc *html.Document) {
	t.Helper()
	if bitmap := doc.Root.ElementByID("c").CanvasBitmap; bitmap == nil || bitmap.Pix[3] == 0 {
		t.Error("the canvas is empty, Chrome 159 paints the image")
	}
}

// An image a script set has loaded when the load event is dispatched,
// wherever the page names computedStyleMap: in a script, or only in an event
// handler content attribute. Chrome 159 painted the image of each of these
// pages in every one of four runs: the canvas was tainted after it, or, for
// the frames, a screenshot showed it.
func TestCSSImageValueInEventHandler(t *testing.T) {
	const target = `<div id="x"></div><canvas id="c"></canvas>`
	const draw = `document.getElementById('c').getContext('2d').drawImage(
		document.getElementById('x').computedStyleMap().get('background-image'), 0, 0);`
	const drawInAFrame = `requestAnimationFrame(function() { requestAnimationFrame(function() { ` + draw + ` }); });`
	for _, c := range []struct{ name, body, script string }{
		{"script", `<body>` + target, `window.onload = function() { ` + draw + ` };`},
		{"body", `<body onload="` + draw + `">` + target, ""},
		{"body, two frames later", `<body onload="` + drawInAFrame + `">` + target, ""},
		{"img, 300 ms later", `<body>` + target + `<img src="noSize.svg" onload="setTimeout(function() { ` + draw + ` }, 300)">`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := parseHTMLAt(t, testPageURL, `<html`+waiting+`>`+c.body)
			doc.Scripts = append(doc.Scripts, `
				setTimeout(function() { document.documentElement.className = ""; }, 400);
				document.getElementById("x").style.backgroundImage = "url(plain.png)";`+c.script)
			engine := New()
			engine.SetImageFetcher(cssImageValueFetcher)
			setTestLayout(engine, doc)
			if err := engine.Execute(doc); err != nil {
				t.Fatal(err)
			}
			expectCanvasPainted(t, doc)
		})
	}
}

// The image of an element in a frame is the one the frame's document loaded,
// also for the page's script, and also when the frame has no script. Chrome
// 159 taints the canvas with it.
func TestCSSImageValueOfAnElementInAFrame(t *testing.T) {
	for _, c := range []struct{ name, child string }{
		{"a frame without script", `<div id=x style='background-image: url(plain.png)'></div>`},
		{"a frame with script", `<div id=x></div><script>document.getElementById('x').style.backgroundImage = 'url(plain.png)';</script>`},
		{"a style rule", `<style>#x { background-image: url(plain.png) }</style><div id=x></div>`},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := parseHTMLAt(t, testPageURL, `<html`+waiting+`><body><iframe id="frame" srcdoc="`+c.child+`"></iframe><canvas id="c"></canvas><script>
				setTimeout(function() {
					document.getElementById("c").getContext("2d").drawImage(
						document.getElementById("frame").contentDocument.getElementById("x").computedStyleMap().get("background-image"), 0, 0);
					document.documentElement.className = "";
				}, 100);</script>`)
			first, newEngine := firstLayout(doc, nil)
			engine := New()
			engine.SetImageFetcher(cssImageValueFetcher)
			if _, err := engine.ExecuteWithLayout(doc, first, newEngine); err != nil {
				t.Fatal(err)
			}
			expectCanvasPainted(t, doc)
		})
	}
}
