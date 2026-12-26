package js

import (
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"louis14/pkg/html"
)

// keepChrome159Canvas defines keepCanvas(name, canvas) for a script whose
// run(record) paints each of its cases on a canvas of its own and hands it
// to record: the canvas stays in the document, not rendered, under the ID
// "case " + name, where chrome159Canvas.compare finds it.
const keepChrome159Canvas = `
	function keepCanvas(name, canvas) {
		canvas.id = "case " + name;
		canvas.style.display = "none";
		document.body.appendChild(canvas);
	}`

// chrome159Canvas is a canvas of testdata/chrome159/<name>.txt: a line
// "case=WxH:RGBA bytes in hex", unpremultiplied as getImageData gives them.
type chrome159Canvas struct {
	name          string
	width, height int
	pixels        []byte
}

// readChrome159Canvases reads the canvases of testdata/chrome159/<name>.txt.
func readChrome159Canvases(t *testing.T, name string) []chrome159Canvas {
	t.Helper()
	var canvases []chrome159Canvas
	for line := range strings.SplitSeq(strings.TrimRight(readChrome159File(t, name+".txt"), "\n"), "\n") {
		var c chrome159Canvas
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
		canvases = append(canvases, c)
	}
	return canvases
}

// compare holds the canvas keepChrome159Canvas left in doc for c to
// Chrome's pixels, each within tolerance (premultipliedDistance).
func (c chrome159Canvas) compare(t *testing.T, doc *html.Document, tolerance int) {
	t.Helper()
	differ := c.differences(t, doc, tolerance)
	for _, difference := range differ[:min(len(differ), 5)] {
		t.Error(difference)
	}
	if len(differ) > 5 {
		t.Errorf("%d pixels differ", len(differ))
	}
}

// differences returns a line for each pixel compare finds different.
func (c chrome159Canvas) differences(t *testing.T, doc *html.Document, tolerance int) []string {
	t.Helper()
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
	var differ []string
	for p := 0; p < len(c.pixels); p += 4 {
		g, w := [4]byte(got[p:p+4]), [4]byte(c.pixels[p:p+4])
		if g == w || tolerance > 0 && premultipliedDistance(g, w) <= tolerance {
			continue
		}
		differ = append(differ, fmt.Sprintf("pixel (%d, %d) = %v, Chrome 159 has %v", p/4%c.width, p/4/c.width, g, w))
	}
	return differ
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
