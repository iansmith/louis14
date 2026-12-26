package js

import (
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"louis14/pkg/geometry"
	"louis14/pkg/graphics"
	"louis14/pkg/images"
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
// pkg/js cannot draw an SVG document (render.SVGImageForCanvas does, for
// the engine a renderer makes), so the engine here is given the SVG image's
// pixels as Chrome draws them: what is tested for that source is that the
// pattern asks for the image under the canvas's size and tiles what it
// gets.
func TestCanvasPatternPixels(t *testing.T) {
	read := func(ext string) string {
		data, err := os.ReadFile(filepath.Join("testdata", "chrome159", "canvas_pattern_pixels"+ext))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	type wanted struct {
		name          string
		width, height int
		pixels        []byte
	}
	var cases []wanted
	for line := range strings.SplitSeq(strings.TrimRight(read(".txt"), "\n"), "\n") {
		var c wanted
		name, rest, _ := strings.Cut(line, "=")
		size, pixels, _ := strings.Cut(rest, ":")
		c.name = name
		if _, err := fmt.Sscanf(size, "%dx%d", &c.width, &c.height); err != nil {
			t.Fatalf("%s: size %q: %v", name, size, err)
		}
		var err error
		if c.pixels, err = hex.DecodeString(pixels); err != nil || len(c.pixels) != 4*c.width*c.height {
			t.Fatalf("%s: %d bytes of pixels for %s: %v", name, len(c.pixels), size, err)
		}
		cases = append(cases, c)
	}

	doc := parseHTMLAt(t, scenarioDocumentURL, read(".html"))
	// The script's run() paints each case on a canvas of its own, which
	// Chrome read back with getImageData (the script's record()).
	doc.Scripts = append(doc.Scripts, read(".js")+`
		window.onload = function() {
			run(function(name, canvas) {
				canvas.id = "case " + name;
				document.body.appendChild(canvas);
			});
		};`)
	engine := New()
	var defaultObjectSizes []geometry.SizeF
	engine.SetSVGImageForCanvas(func(_ *images.SVGImage, defaultObjectSize geometry.SizeF) image.Image {
		defaultObjectSizes = append(defaultObjectSizes, defaultObjectSize)
		// The image of canvas_pattern_pixels.html: 4x3, its left half
		// rgb(40, 30, 0) and its right half rgb(220, 210, 200).
		drawn := image.NewNRGBA(image.Rect(0, 0, 4, 3))
		graphics.FillRect(drawn, geometry.NewRectF(0, 0, 2, 3), color.NRGBA{R: 40, G: 30, B: 0, A: 255})
		graphics.FillRect(drawn, geometry.NewRectF(2, 0, 2, 3), color.NRGBA{R: 220, G: 210, B: 200, A: 255})
		return drawn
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
			canvas := doc.Root.ElementByID("case " + c.name)
			if canvas == nil {
				t.Fatal("the case did not run")
			}
			if w, h := canvas.CanvasSize(); w != c.width || h != c.height {
				t.Fatalf("the canvas is %dx%d, in Chrome 159 %dx%d", w, h, c.width, c.height)
			}
			// A canvas nothing was drawn on has no bitmap: transparent.
			got := make([]byte, len(c.pixels))
			if bitmap := canvas.CanvasBitmap; bitmap != nil {
				got = bitmap.Pix
			}
			blended := strings.HasSuffix(c.name, "/part") || c.name == "over" || c.name == "translucent-over"
			differ := 0
			for p := 0; p < len(c.pixels); p += 4 {
				g, w := [4]byte(got[p:p+4]), [4]byte(c.pixels[p:p+4])
				if g == w || blended && premultipliedDistance(g, w) <= 1 {
					continue
				}
				if differ++; differ <= 5 {
					t.Errorf("pixel (%d, %d) = %v, Chrome 159 has %v", p/4%c.width, p/4/c.width, g, w)
				}
			}
			if differ > 5 {
				t.Errorf("%d pixels differ", differ)
			}
		})
	}
}

// premultipliedDistance is the largest difference between the channels of two
// unpremultiplied RGBA pixels once each is premultiplied, the form a canvas
// holds its pixels in in Chrome.
func premultipliedDistance(a, b [4]byte) int {
	premultiplied := func(p [4]byte, channel int) int {
		if channel == 3 {
			return int(p[3])
		}
		return (int(p[channel])*int(p[3]) + 127) / 255
	}
	distance := 0
	for channel := range 4 {
		d := premultiplied(a, channel) - premultiplied(b, channel)
		distance = max(distance, d, -d)
	}
	return distance
}
