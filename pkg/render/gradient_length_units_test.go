package render

import (
	"image"
	"image/color"
	"math"
	"testing"

	"louis14/pkg/css"
)

// Gradient lengths are any <length>, resolved through the element's
// CSSToLengthConversionData: stops by CSSGradientValue::AddStops
// (core/css/css_gradient_value.cc:695-720), positions by PositionFromValue
// (:839-902) and radii by ResolveRadius (:1826-1842), @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b (LOU-1326).

// paintGradient paints grad over a 100x100 image as an element's background.
func paintGradient(grad string, style *css.Style) *image.RGBA {
	target := image.NewRGBA(image.Rect(0, 0, 100, 100))
	NewRendererForImage(target).drawGradient(grad, 0, 0, 100, 100, style)
	return target
}

// gradientUnitsStyle is a 20px element with a 10px "0" in an 800x600 viewport.
func gradientUnitsStyle() *css.Style {
	style := css.NewStyle()
	style.Set("font-size", "20px")
	style.SetZeroWidth(10)
	style.ViewportWidth, style.ViewportHeight = 800, 600
	return style
}

func TestGradientStopLengthUnits(t *testing.T) {
	for _, tc := range []struct {
		pos  string
		want []float64
	}{
		{"2em", []float64{40}},
		{"-1em", []float64{-20}},
		{"4EM", []float64{80}},
		{"2rem", []float64{32}},
		{"2ch", []float64{20}},
		{"1in", []float64{96}},
		{"72pt", []float64{96}},
		{"6pc", []float64{96}},
		{"10vw", []float64{80}},
		{"10vh", []float64{60}},
		// Two positions make two stops.
		{"1em 3em", []float64{20, 60}},
		{"calc(1em + 1px) calc(2em)", []float64{21, 40}},
		{"5px calc(2em)", []float64{5, 40}},
	} {
		stops := parseColorStops("green "+tc.pos, gradientUnitsStyle())
		if len(stops) != len(tc.want) {
			t.Errorf("%q: %d stops, want %d", tc.pos, len(stops), len(tc.want))
			continue
		}
		resolveStopPositions(stops, 100, gradientUnitsStyle())
		for i, want := range tc.want {
			if math.Abs(stops[i].pos-want) > 0.01 {
				t.Errorf("%q: stop %d at %v, want %v", tc.pos, i, stops[i].pos, want)
			}
		}
	}
}

// A position that is not a <length-percentage> louis14 can resolve leaves the
// stop unpositioned. The container units are among them: css reads them as
// viewport units, wrongly inside a query container
// (css-images/radial-gradient-container-relative-units-001..004).
func TestGradientStopRejectsNonLengths(t *testing.T) {
	for _, pos := range []string{"2foo", "5", "2dppx", "96dpi", "5 ex", "10cqw", "10CQMIN"} {
		stops := parseColorStops("green "+pos, gradientUnitsStyle())
		if len(stops) != 1 || stops[0].posIsSet {
			t.Errorf("%q: got %+v, want one stop with no position", pos, stops)
		}
	}
}

// The tokenizer reads every CSS white space alike, wherever one appears.
func TestGradientWhiteSpace(t *testing.T) {
	style := gradientUnitsStyle()

	_, stops, ok, _ := parseLinearGradient("linear-gradient(to right, green\n1em\t3em, red 0)", style)
	if !ok || len(stops) != 3 || stops[0].pos != 20 || stops[1].pos != 60 {
		t.Errorf("linear: ok=%v stops %+v, want green at 20 and 60, then red", ok, stops)
	}

	cx, cy, rx, ry, _, ok, _ := parseRadialGradient(
		"radial-gradient(circle closest-side\r\n  at\f30px 40px, green, red)", 200, 100, style)
	if !ok || cx != 30 || cy != 40 || rx != 30 || ry != 30 {
		t.Errorf("radial: ok=%v centre (%v,%v) radii (%v,%v), want (30,40) and (30,30)", ok, cx, cy, rx, ry)
	}

	cx, cy, fromDeg, _, ok, _ := parseConicGradient(
		"conic-gradient(from\n90deg\nat\n30px 40px, green, red)", 200, 100, style)
	if !ok || cx != 30 || cy != 40 || fromDeg != 90 {
		t.Errorf("conic: ok=%v centre (%v,%v) from %v, want (30,40) from 90", ok, cx, cy, fromDeg)
	}
}

// A computed line-height of 0 makes 1lh zero.
func TestGradientZeroLineHeight(t *testing.T) {
	style := gradientUnitsStyle()
	style.Set("line-height", "0px")
	img := paintGradient("linear-gradient(to right, red 1lh, green 0)", style)
	if got, want := img.RGBAAt(10, 50), (color.RGBA{0, 128, 0, 255}); got != want {
		t.Errorf("pixel (10,50) = %v, want %v", got, want)
	}
}

func TestGradientLengthUnitsPaint(t *testing.T) {
	green := color.RGBA{0, 128, 0, 255}
	red := color.RGBA{255, 0, 0, 255}
	type probe struct {
		x, y int
		want color.RGBA
	}
	for _, tc := range []struct {
		name, grad string
		probes     []probe
	}{
		{"linear", "linear-gradient(to right, green 2em, red 1em)",
			[]probe{{30, 50, green}, {50, 50, red}}},
		{"repeating linear", "repeating-linear-gradient(to right, green 0 1em, red 1em 2em)",
			[]probe{{10, 50, green}, {30, 50, red}, {50, 50, green}}},
		{"radial calc stops", "radial-gradient(circle 100px at 0px 0px, green calc(1em + 10px), red 0px)",
			[]probe{{20, 0, green}, {40, 0, red}}},
		{"radial em stops", "radial-gradient(circle 100px at 0px 0px, green 2em, red 0px)",
			[]probe{{30, 0, green}, {50, 0, red}}},
		{"repeating radial", "repeating-radial-gradient(circle 100px at 0px 0px, green 0 1em, red 1em 2em)",
			[]probe{{10, 0, green}, {30, 0, red}, {50, 0, green}}},
		{"radial zero radius", "radial-gradient(circle 0em, green, red)",
			[]probe{{50, 50, red}}},
	} {
		target := paintGradient(tc.grad, gradientUnitsStyle())
		for _, p := range tc.probes {
			if got := target.RGBAAt(p.x, p.y); !approxColor(got, p.want, 8) {
				t.Errorf("%s: pixel (%d,%d) = %v, want %v", tc.name, p.x, p.y, got, p.want)
			}
		}
	}
}

func TestRadialGradientLengthSizes(t *testing.T) {
	for _, tc := range []struct {
		config string
		rx, ry float64
	}{
		{"circle 2em", 40, 40},
		{"2em", 40, 40},
		{"1em 3em", 20, 60},
		{"ellipse 2ch 1in", 20, 96},
		{"5vw 5vh", 40, 30},
		{"circle calc(1em + 5px)", 25, 25},
		{"calc(1em + 5px) calc(2em)", 25, 40},
		// A percentage radius is of the box's width, or height.
		{"50% 25%", 100, 25},
		{"ellipse 50px 0px", 50, 0},
		{"circle 0em", 0, 0},
		// With an unreadable second radius, a percentage still leaves the
		// default size (farthest-corner).
		{"50% 1foo", 141.42, 70.71},
		// A container unit is unreadable: louis14 has no query containers.
		{"50cqi 30px", 30, 30},
		{"calc(10cqw) 30px", 30, 30},
		// A declaration keeps its line breaks.
		{"circle\nclosest-side", 50, 50},
		{"50px\r\n25px", 50, 25},
		// The distance to a side is absolute, for a centre outside the box.
		{"circle closest-side at -1em 50%", 20, 20},
		{"closest-side at 250px 120px", 50, 20},
		{"closest-corner at -20px -10px", 28.28, 14.14},
	} {
		_, _, rx, ry, _, ok, _ := parseRadialGradient(
			"radial-gradient("+tc.config+", green, red)", 200, 100, gradientUnitsStyle())
		if !ok || math.Abs(rx-tc.rx) > 0.01 || math.Abs(ry-tc.ry) > 0.01 {
			t.Errorf("%q: ok=%v radii (%v,%v), want (%v,%v)", tc.config, ok, rx, ry, tc.rx, tc.ry)
		}
	}
}

func TestGradientLengthPositions(t *testing.T) {
	for _, tc := range []struct {
		position string
		x, y     float64
	}{
		{"2em 1em", 40, 20},
		{"0 0", 0, 0},
		{"1in bottom", 96, 100},
		{"left 2em", 0, 40},
		{"2em", 40, 50},
		{"calc(50% + 1em) 25%", 120, 25},
		// An unreadable container unit leaves its axis centred.
		{"50cqw 30px", 100, 30},
	} {
		radialX, radialY, _, _, _, radialOK, _ := parseRadialGradient(
			"radial-gradient(at "+tc.position+", green, red)", 200, 100, gradientUnitsStyle())
		conicX, conicY, _, _, conicOK, _ := parseConicGradient(
			"conic-gradient(at "+tc.position+", green, red)", 200, 100, gradientUnitsStyle())
		for _, got := range []struct {
			kind string
			x, y float64
			ok   bool
		}{{"radial", radialX, radialY, radialOK}, {"conic", conicX, conicY, conicOK}} {
			if !got.ok || math.Abs(got.x-tc.x) > 0.01 || math.Abs(got.y-tc.y) > 0.01 {
				t.Errorf("%s at %q: ok=%v centre (%v,%v), want (%v,%v)",
					got.kind, tc.position, got.ok, got.x, got.y, tc.x, tc.y)
			}
		}
	}
}
