package graphics

import (
	"image"
	"math"
)

// This file ports Skia's SkMaskBlurFilter, the blur of a coverage mask that
// Skia's CPU raster gives each glyph of a text drawn with a blur mask filter,
// as Blink draws the blurred shadows of text. It is not the blur of a filter
// effect (pkg/graphics/filters), which blurs a layer.
//
// Citations are src/core/SkMaskBlurFilter.cpp @ skia
// 0426edc17189413179d678b2cb18ba27d97a364b (the revision Chrome 159 builds)
// unless another file is named.

const (
	// skMaskBlurMaxSigma is the largest sigma of a mask blur
	// (SkMaskBlurFilter::SkMaskBlurFilter, :255-261).
	skMaskBlurMaxSigma = 135
	// skMaskBlurNoWindowSigma is the sigma below which a mask is not blurred
	// (kNoWindowSigma, SkMaskBlurFilter::hasNoBlur, :263-275).
	skMaskBlurNoWindowSigma = 1.0 / 3
	// skGaussGoodEnough is the factor at which a Gaussian kernel ends
	// (kGoodEnough, src/core/SkGaussFilter.cpp).
	skGaussGoodEnough = 1.0 / 100
)

// BlurMask returns mask blurred by a Gaussian of sigma, in a mask larger by
// what the blur spreads it (SkMaskBlurFilter::blur, :966-1065).
func BlurMask(mask *image.Alpha, sigma float64) *image.Alpha {
	if !(sigma >= skMaskBlurNoWindowSigma) || mask.Rect.Empty() {
		return mask
	}
	w, h := mask.Rect.Dx(), mask.Rect.Dy()
	if sigma < 2 {
		// Down the columns, then along the rows (small_blur, :881-962).
		g := newSkGaussFilter(sigma)
		border := len(g) - 1
		dst := image.NewAlpha(mask.Rect.Inset(-border))
		tmp := make([]uint8, w*dst.Rect.Dy())
		for x := range w {
			g.blur(tmp[x:], w, mask.Pix[x:], mask.Stride, h)
		}
		for y := range dst.Rect.Dy() {
			g.blur(dst.Pix[y*dst.Stride:], 1, tmp[y*w:], 1, w)
		}
		return dst
	}
	// Along the rows, then down the columns.
	plan := newSkPlanGauss(min(sigma, skMaskBlurMaxSigma))
	dst := image.NewAlpha(mask.Rect.Inset(-plan.border))
	tmpW := dst.Rect.Dx()
	tmp := make([]uint8, tmpW*h)
	for y := range h {
		plan.blur(tmp[y*tmpW:], 1, mask.Pix[y*mask.Stride:], 1, w)
	}
	for x := range tmpW {
		plan.blur(dst.Pix[x:], dst.Stride, tmp[x:], tmpW, h)
	}
	return dst
}

// skPlanGauss blurs a line by three box blurs in one pass (PlanGauss,
// :26-237): of a window of the size the SVG specification gives a Gaussian, or,
// where that is even, two of it and one a pixel larger.
type skPlanGauss struct {
	// rings are of a box each, of its size less one: the values that are still
	// to fall out of its sum.
	rings  [3][]uint32
	border int
	weight uint64 // 1 over the product of the boxes' sizes, in 32.32
}

func newSkPlanGauss(sigma float64) skPlanGauss {
	window := max(1, int(math.Floor(sigma*3*math.Sqrt(2*math.Pi)/4+0.5)))
	last := window - 1
	plan := skPlanGauss{border: 3 * ((window - 1) / 2)}
	divisor := window * window * window
	if window%2 == 0 {
		last = window
		plan.border = 3*(window/2) - 1
		divisor += window * window
	}
	plan.rings = [3][]uint32{make([]uint32, window-1), make([]uint32, window-1), make([]uint32, last)}
	plan.weight = uint64(math.Round(1 / float64(divisor) * (1 << 32)))
	return plan
}

// blur sets the n+2*border values of dst, dstStep apart, to the n of src,
// srcStep apart, blurred (PlanGauss::Scan::blur, :111-197). Skia fills the end
// of dst from the right; the kernel is symmetric, so going on past the end of
// src gives the same.
func (p *skPlanGauss) blur(dst []uint8, dstStep int, src []uint8, srcStep, n int) {
	for _, ring := range p.rings {
		clear(ring)
	}
	var cursors [3]int
	var sums [3]uint32
	for i := range n + 2*p.border {
		var value uint32
		if i < n {
			value = uint32(src[i*srcStep])
		}
		var entering [3]uint32
		for pass := range sums {
			entering[pass] = value
			sums[pass] += value
			value = sums[pass]
		}
		dst[i*dstStep] = uint8((p.weight*uint64(value) + 1<<31) >> 32)
		for pass, ring := range p.rings {
			at := cursors[pass]
			sums[pass] -= ring[at]
			ring[at] = entering[pass]
			if cursors[pass]++; cursors[pass] == len(ring) {
				cursors[pass] = 0
			}
		}
	}
}

// skGaussFilter is the kernel of a blur of a sigma below 2, from its middle
// outward, in 0.16 fixed point (SkGaussFilter, src/core/SkGaussFilter.cpp;
// prepareGauss, :894-899).
type skGaussFilter []uint32

// newSkGaussFilter is the discrete Gaussian of the variance t = sigma²,
// besselI_n(t)/e^t for the pixel n from the middle, up to the last factor
// above skGaussGoodEnough, normalized (calculate_bessel_factors and normalize,
// src/core/SkGaussFilter.cpp).
func newSkGaussFilter(sigma float64) skGaussFilter {
	t := sigma * sigma
	// bessel is besselI_order(t) for an order of 0 or 1.
	bessel := func(order int) float64 {
		sum := 1.0
		if order == 1 {
			sum = t / 2
		}
		factor := sum
		for k := 1; factor > 1.0/1000000; k++ {
			factor *= t * t / 4 / float64(k*(k+order))
			sum += factor
		}
		return sum
	}
	b := []float64{bessel(0), bessel(1)}
	smallest := skGaussGoodEnough * math.Exp(t)
	for n := 1; b[n] > smallest; n++ {
		b = append(b, b[n-1]-2*float64(n)/t*b[n])
	}
	b = b[:len(b)-1]
	sum := b[0]
	for _, v := range b[1:] {
		sum += 2 * v
	}
	filter := make(skGaussFilter, len(b))
	for i, v := range b {
		filter[i] = uint32(math.Round(v / sum * (1 << 16)))
	}
	return filter
}

// blur sets the n+2*(len(g)-1) values of dst, dstStep apart, to the n of src,
// srcStep apart, blurred, summing in 8.8 fixed point (direct_blur_y, :846-879;
// blur_y_radius_1, :698-710, and those after it).
func (g skGaussFilter) blur(dst []uint8, dstStep int, src []uint8, srcStep, n int) {
	border := len(g) - 1
	for i := range n + 2*border {
		sum := uint32(1 << 7)
		for j := max(0, i-2*border); j <= min(i, n-1); j++ {
			distance := i - border - j
			sum += uint32(src[j*srcStep]) << 8 * g[max(distance, -distance)] >> 16
		}
		dst[i*dstStep] = uint8(sum >> 8)
	}
}
