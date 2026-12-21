package visualtest

import (
	"image/color"
	"net/url"
	"testing"
)

// LOU-1222 (fecolormatrix-special-value): drawImage of an <img> whose image
// is SVG draws the SVG document as the <img> itself paints it, an
// SVGImageForContainer, filters included (ImageElementBase::
// GetSourceImageForCanvas, core/html/canvas/image_element_base.cc:71-87 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The image has no natural size,
// so its concrete object size is the default object size, the canvas's.
func TestCanvasDrawImage_SVGImageWithFilter(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg">` +
		`<filter id="f" color-interpolation-filters="sRGB"><feColorMatrix type="matrix" values="0 0 0 0 0  0 0 0 0 1  0 0 0 0 0  0 0 0 1 0"/></filter>` +
		`<rect width="100%" height="100%" fill="red" filter="url(#f)"/></svg>`
	img := renderWithBase(t, "", 100, 60, `<!DOCTYPE html><html class="reftest-wait"><body style="margin:0">
<canvas width="40" height="30"></canvas>
<script>
var img = new Image();
img.onload = function() {
  document.querySelector("canvas").getContext("2d").drawImage(img, 0, 0);
  document.documentElement.classList.remove("reftest-wait");
};
img.src = "data:image/svg+xml,`+url.PathEscape(svg)+`";
</script>`)
	lime := color.RGBA{0, 255, 0, 255}
	assertPixel(t, img, 1, 1, lime, "the filtered SVG image")
	assertPixel(t, img, 38, 28, lime, "the image fills the canvas")
	assertPixel(t, img, 41, 15, color.RGBA{255, 255, 255, 255}, "past the canvas")
}
