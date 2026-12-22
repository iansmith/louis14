package graphics

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"
	"sort"

	"louis14/pkg/geometry"
)

// This file mirrors Blink's Gradient (platform/graphics/gradient.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159; the lines cited are
// the same at a9f50e522efa9005e6ec765a9a785c74f5c2c86b unless noted) for the
// one gradient a canvas createLinearGradient makes: LinearGradient with
// SpreadMethod::kPad, PremultipliedAlpha::kUnpremultiplied and
// DegenerateHandling::kDisallow.

// degenerateThreshold is SkGradientBaseShader::kDegenerateThreshold
// (SkGradientBaseShader.h:73 @ skia 0426edc17189413179d678b2cb18ba27d97a364b,
// the revision Chrome 159 builds).
const degenerateThreshold = 1.0 / (1 << 15)

// Gradient is a linear gradient: its two points and its colour stops.
type Gradient struct {
	p0, p1 geometry.PointF
	stops  []colorStop
}

// colorStop is Gradient::ColorStop.
type colorStop struct {
	stop  float32
	color color.NRGBA
}

// CreateLinearGradient mirrors Gradient::CreateLinear (gradient.cc:536; :538
// at a9f50e52).
func CreateLinearGradient(p0, p1 geometry.PointF) *Gradient {
	return &Gradient{p0: p0, p1: p1}
}

// AddColorStop mirrors Gradient::AddColorStop (gradient.cc:63-76).
func (g *Gradient) AddColorStop(value float64, c color.NRGBA) {
	g.stops = append(g.stops, colorStop{stop: float32(value), color: c})
}

// fillStops mirrors Gradient::SortStopsIfNecessary (gradient.cc:84-94) and
// Gradient::FillSkiaStops (:131-204): the stops in offset order, equal
// offsets in the order added, with stops at both 0 and 1. No stops is
// transparent black.
func (g *Gradient) fillStops() []colorStop {
	if len(g.stops) == 0 {
		return []colorStop{{}}
	}
	slices.SortStableFunc(g.stops, func(a, b colorStop) int { return cmp.Compare(a.stop, b.stop) })
	stops := make([]colorStop, 0, len(g.stops)+2)
	if first := g.stops[0]; first.stop > 0 {
		stops = append(stops, colorStop{0, first.color})
	}
	stops = append(stops, g.stops...)
	if last := stops[len(stops)-1]; last.stop < 1 {
		stops = append(stops, colorStop{1, last.color})
	}
	return stops
}

// colorAtPosition is the colour of stops (as fillStops orders them) at t:
// the first and last colours pad outside them, and between two stops the
// unpremultiplied channels interpolate. Where stops share an offset, the
// last added applies from it on.
func colorAtPosition(stops []colorStop, t float64) color.NRGBA {
	i := sort.Search(len(stops), func(i int) bool { return float64(stops[i].stop) > t })
	switch i {
	case len(stops):
		return stops[len(stops)-1].color
	case 0:
		return stops[0].color
	}
	a, b := stops[i-1], stops[i]
	f := (t - float64(a.stop)) / float64(b.stop-a.stop)
	mix := func(from, to uint8) uint8 {
		return uint8(math.Round(float64(from) + (float64(to)-float64(from))*f))
	}
	return color.NRGBA{R: mix(a.color.R, b.color.R), G: mix(a.color.G, b.color.G), B: mix(a.color.B, b.color.B), A: mix(a.color.A, b.color.A)}
}

// FillRectGradient fills r with g, source-over, anti-aliased by area
// coverage: each pixel takes the gradient's colour where its centre projects
// onto the line from p0 to p1. A zero-length gradient paints nothing
// (LinearGradient::CreateShader, DegenerateHandling::kDisallow,
// gradient.cc:390-399; :392-401 at a9f50e52).
func FillRectGradient(dst *image.NRGBA, r geometry.RectF, g *Gradient) {
	if g.p0 == g.p1 {
		return
	}
	stops := g.fillStops()
	dx, dy := g.p1.X-g.p0.X, g.p1.Y-g.p0.Y
	length2 := dx*dx + dy*dy
	// A gradient too short to interpolate is its last colour
	// (SkShaders::LinearGradient, SkLinearGradient.cpp:96-102, and
	// SkGradientBaseShader::MakeDegenerateGradient with kClamp,
	// SkGradientBaseShader.cpp:1106-1123, at the same Skia revision).
	if length2 <= degenerateThreshold*degenerateThreshold {
		FillRect(dst, r, stops[len(stops)-1].color)
		return
	}
	// Neighbouring pixels often share t (a row of a vertical gradient).
	last, c := math.NaN(), color.NRGBA{}
	forEachCoveredPixel(dst, r, func(x, y int, cov float64) {
		if t := ((float64(x)+0.5-g.p0.X)*dx + (float64(y)+0.5-g.p0.Y)*dy) / length2; t != last {
			last, c = t, colorAtPosition(stops, t)
		}
		blendSourceOver(dst, x, y, c, cov)
	})
}
