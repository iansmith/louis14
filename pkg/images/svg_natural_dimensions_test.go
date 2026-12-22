package images

import (
	"image/color"
	"math"
	"testing"
)

// SVGImage::GetNaturalDimensions (svg_image.cc:238-264 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) over
// LayoutSVGRoot::UnscaledNaturalSizingInfo.
func TestSVGSizingInfoNaturalDimensions(t *testing.T) {
	for _, tc := range []struct {
		name         string
		svg          string
		w, h         float64
		hasW, hasH   bool
		ratioW, rati float64
	}{
		{"sized", `<svg width="16" height="8" viewBox="0 0 4 4">`, 16, 8, true, true, 16, 8},
		{"viewBox only", `<svg viewBox="0 0 16 8">`, 0, 0, false, false, 16, 8},
		{"width only + viewBox", `<svg width="10" viewBox="0 0 16 8">`, 10, 0, true, false, 16, 8},
		{"width only, par none", `<svg width="10" viewBox="0 0 16 8" preserveAspectRatio="none">`, 0, 0, false, false, 0, 0},
		{"sized, par none", `<svg width="16" height="8" preserveAspectRatio="none">`, 16, 8, true, true, 16, 8},
		{"nothing", `<svg>`, 0, 0, false, false, 0, 0},
	} {
		s := GetSVGSizingInfo([]byte(tc.svg + "</svg>"))
		w, h, hasW, hasH := s.NaturalSize()
		rw, rh := s.NaturalRatio()
		if w != tc.w || h != tc.h || hasW != tc.hasW || hasH != tc.hasH || rw != tc.ratioW || rh != tc.rati {
			t.Errorf("%s: size (%v,%v,%v,%v) ratio (%v,%v)", tc.name, w, h, hasW, hasH, rw, rh)
		}
	}
}

// The root's width and height are natural when they are absolute lengths,
// whatever their unit (SVGSVGElement::IntrinsicWidth,
// core/svg/svg_svg_element.cc:629-649 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), read from the attributes of
// exactly those names.
func TestSVGSizingInfoRootAttributes(t *testing.T) {
	approxEq := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	for _, tc := range []struct {
		name, root         string
		w, h               float64
		hasW, hasH         bool
		viewBoxW, viewBoxH float64
	}{
		{name: "points and picas", root: `width="72pt" height="2pc"`, w: 96, h: 32, hasW: true, hasH: true},
		{name: "inches and centimetres", root: `width="0.5in" height="2.54cm"`, w: 48, h: 96, hasW: true, hasH: true},
		{name: "millimetres and quarter millimetres", root: `width="25.4mm" height="101.6Q"`, w: 96, h: 96, hasW: true, hasH: true},
		{name: "upper case unit, sign, exponent, spaces", root: `width=" +1E1PX " height='.5in'`, w: 10, h: 48, hasW: true, hasH: true},
		{name: "percentages", root: `width="100%" height="50%"`},
		{name: "font relative", root: `width="10em" height="10ex"`},
		{name: "not a number", root: `width="auto" height="5 px"`},
		{name: "negative is zero", root: `width="-5" height="10"`, h: 10, hasW: true, hasH: true},
		{name: "past the float range", root: `width="1e307in" height="10"`, h: 10, hasH: true},
		{name: "names that only end in width", root: `stroke-width="3" data-height="4"`},
		{name: "width inside another value", root: `data-x="width='7' height='7'"`},
		{name: "sized beside stroke-width", root: `width="20" stroke-width="3" height="10"`, w: 20, h: 10, hasW: true, hasH: true},
		{name: "viewBox with commas", root: `viewBox="0,0,16,8"`, viewBoxW: 16, viewBoxH: 8},
		{name: "viewBox with a negative origin", root: `viewBox="-8 -4.5 16, 8"`, viewBoxW: 16, viewBoxH: 8},
		{name: "viewBox past the float range", root: `viewBox="0 0 1e999 8"`},
		{name: "viewBox with a negative size", root: `viewBox="0 0 -16 8"`},
	} {
		s := GetSVGSizingInfo([]byte(`<svg ` + tc.root + `></svg>`))
		if !approxEq(s.ExplicitWidth, tc.w) || !approxEq(s.ExplicitHeight, tc.h) ||
			s.HasExplicitWidth != tc.hasW || s.HasExplicitHeight != tc.hasH {
			t.Errorf("%s: size (%v,%v,%v,%v)", tc.name, s.ExplicitWidth, s.ExplicitHeight, s.HasExplicitWidth, s.HasExplicitHeight)
		}
		if s.ViewBoxWidth != tc.viewBoxW || s.ViewBoxHeight != tc.viewBoxH || s.HasViewBox != (tc.viewBoxW > 0) {
			t.Errorf("%s: viewBox (%v,%v,%v)", tc.name, s.ViewBoxWidth, s.ViewBoxHeight, s.HasViewBox)
		}
	}
}

// checkHalfBlueRaster decodes svg and checks for a 96x48 raster, blue on its
// left half and right on its right.
func checkHalfBlueRaster(t *testing.T, name, svg string, right color.RGBA) {
	t.Helper()
	img, err := DecodeImageBytes([]byte(svg))
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	if b := img.Bounds(); b.Dx() != 96 || b.Dy() != 48 {
		t.Errorf("%s: raster %dx%d, want 96x48", name, b.Dx(), b.Dy())
		return
	}
	for _, p := range []struct {
		x    int
		want color.RGBA
	}{{40, color.RGBA{B: 255, A: 255}}, {60, right}} {
		if got := color.RGBAModel.Convert(img.At(p.x, 24)); got != p.want {
			t.Errorf("%s: pixel (%d,24) = %v, want %v", name, p.x, got, p.want)
		}
	}
}

// The raster decoding reads the same root size and viewBox: each of these is
// 96x48 with its left half blue.
func TestRasterizeSVGRootSize(t *testing.T) {
	for _, tc := range []struct{ name, root string }{
		{"inches", `width="1in" height="0.5in"`},
		{"picas", `width="6pc" height="3pc"`},
		{"viewBox with commas", `width="96" height="48" viewBox="0,0,8,4"`},
	} {
		checkHalfBlueRaster(t, tc.name, `<svg xmlns="http://www.w3.org/2000/svg" `+tc.root+
			`><rect width="50%" height="100%" fill="blue"/></svg>`, color.RGBA{})
	}
}

// Whatever precedes the root <svg>, the raster decoding reads and rewrites the
// root: each of these is 96x48, blue on the left of its lime background.
func TestRasterizeSVGAfterProlog(t *testing.T) {
	for _, tc := range []struct{ name, prolog string }{
		{"XML declaration", `<?xml version="1.0"?>`},
		{"doctype", `<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">`},
		{"comment holding a >", `<!-- a > b -->`},
	} {
		checkHalfBlueRaster(t, tc.name, tc.prolog+
			`<svg xmlns="http://www.w3.org/2000/svg" width="96" height="48" style="background: lime">`+
			`<rect width="50%" height="100%" fill="blue"/></svg>`, color.RGBA{G: 255, A: 255})
	}
}

// Each side of the raster is bounded whatever size the document names, keeping
// its proportions: 2000cm x 1cm is 75591x38 CSS px, and 1e30 is past the range
// of an int.
func TestRasterizeSVGBoundsTheRaster(t *testing.T) {
	for _, tc := range []struct {
		root string
		w, h int
	}{
		{`width="2000cm" height="1cm"`, 8192, 4},
		{`width="1e30" height="1e26"`, 8192, 1},
	} {
		img, err := DecodeImageBytes([]byte(`<svg xmlns="http://www.w3.org/2000/svg" ` + tc.root +
			`><rect width="100%" height="100%" fill="blue"/></svg>`))
		if err != nil {
			t.Errorf("%s: %v", tc.root, err)
			continue
		}
		if b := img.Bounds(); b.Dx() != tc.w || b.Dy() != tc.h {
			t.Errorf("%s: raster %dx%d, want %dx%d", tc.root, b.Dx(), b.Dy(), tc.w, tc.h)
		}
	}
}

// A background value holding a double quote cannot be written into a fill
// attribute: it paints nothing, and the document it came from still decodes.
func TestRasterizeSVGQuotedRootBackground(t *testing.T) {
	checkHalfBlueRaster(t, "quoted url", `<svg xmlns="http://www.w3.org/2000/svg" width="96" height="48" `+
		`style='background: url("a.png") green'>`+
		`<rect width="50%" height="100%" fill="blue"/></svg>`, color.RGBA{})
}
