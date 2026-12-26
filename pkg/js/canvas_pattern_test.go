package js

import (
	"image"
	"strings"
	"testing"

	"louis14/pkg/geometry"
	"louis14/pkg/images"
	"louis14/pkg/render"
	"louis14/pkg/text"
)

// CanvasPattern and CanvasRenderingContext2D.createPattern as Chrome 159
// has them (modules/canvas/canvas2d/canvas_pattern.cc and
// canvas_2d_recorder_context.cc:2480 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the interface object, the
// repetitions, the image sources and the order of the failures, fillStyle
// reading back the pattern it was given, and setTransform's dictionary.
func TestCanvasPattern(t *testing.T) { runChrome159Scenario(t, "canvas_pattern") }

// The pixels a pattern fills a 12x10 canvas with, against the bytes
// getImageData gave in Chrome 159 for the same script
// (testdata/chrome159/canvas_pattern_pixels.js, .html and .txt): each
// repetition under the identity, a translation by a fraction, a scale up, a
// scale down, a rotation and a general matrix, over a rect of whole pixels
// and one that covers pixels in part; then sources that are a canvas, a PNG
// and an SVG image, a source changed after the pattern was made, matrices
// that cannot be inverted, and patterns over what the canvas already holds.
//
// A case whose pattern alone covers whole pixels must have Chrome's bytes.
// One whose rect covers pixels in part (the "/part" cases; the "/whole" case
// beside each holds the same pattern to the exact bytes), or whose pattern
// goes over what the canvas held, is held to 1 in each premultiplied
// channel: there the canvas's coverage and blending decide the byte, and
// the canvas (a plain colour's fillRect too) blends unpremultiplied pixels
// by the exact coverage where Skia blends premultiplied ones by a coverage
// of 8 bits. The allowance goes when FillRect blends as Skia does.
//
// An SVG image must be asked for under the canvas's size.
func TestCanvasPatternPixels(t *testing.T) {
	const name = "canvas_pattern_pixels"
	cases := readChrome159Canvases(t, name)

	doc := parseHTMLAt(t, scenarioDocumentURL, readChrome159File(t, name+".html"))
	doc.Scripts = append(doc.Scripts, readChrome159File(t, name+".js")+keepChrome159Canvas+`
		window.onload = function() { run(keepCanvas); };`)
	engine := New()
	var defaultObjectSizes []geometry.SizeF
	draw := render.SVGImageForCanvas(text.DefaultFontConfig())
	engine.SetSVGImageForCanvas(func(svg *images.SVGImage, defaultObjectSize geometry.SizeF) image.Image {
		defaultObjectSizes = append(defaultObjectSizes, defaultObjectSize)
		return draw(svg, defaultObjectSize)
	})
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	for _, size := range defaultObjectSizes {
		if want := (geometry.SizeF{Width: 12, Height: 10}); size != want {
			t.Errorf("an SVG image was asked for under the default object size %v, the canvas's is %v", size, want)
		}
	}
	if len(defaultObjectSizes) != 2 {
		t.Errorf("the SVG image was asked for %d times, by 2 patterns", len(defaultObjectSizes))
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tolerance := 0
			if strings.HasSuffix(c.name, "/part") || c.name == "over" || c.name == "translucent-over" {
				tolerance = 1
			}
			c.compare(t, doc, tolerance)
		})
	}
}

// The text of a colour as fillStyle gives it back: #rrggbb when opaque, and
// otherwise as CSS serializes it. An alpha of 99.9% that Blink's parser does
// not round to 8 bits is opaque here (eightBitAlpha).
func TestCanvasFillStyleSerialization(t *testing.T) {
	runChrome159Scenario(t, "canvas_fill_style",
		" = rgba(1, 2, 3, 1)", " = #010203",
		" = rgba(71, 112, 133, 1)", " = #477085")
}
