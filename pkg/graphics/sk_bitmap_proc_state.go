package graphics

import (
	"image"
	"image/color"
)

// This file ports Skia's SkBitmapProcState, the fixed-point sampler behind
// the "legacy" image shader context. SkImageShader::onMakeContext
// (sk_image_shader.go) gives it a pattern with one tile mode on both axes
// that is not decal; the others go through the raster pipeline. It works in
// 32.32 fixed point from a float32 inverse matrix and filters with 4-bit
// weights, so its pixels differ from an exact bilinear filter, and Chrome's
// are these.
//
// Citations are src/core/SkBitmapProcState.cpp @ skia
// 0426edc17189413179d678b2cb18ba27d97a364b (the revision Chrome 159 builds)
// unless another file is named; "matrixProcs" is
// src/core/SkBitmapProcState_matrixProcs.cpp there.

// skFixed1 is SK_Fixed1, one in 16.16 fixed point (include/private/SkFixed.h).
const skFixed1 = 1 << 16

// skMaxS64FitsInFloat is SK_MaxS64FitsInFloat
// (include/private/SkFloatingPoint.h:72).
const skMaxS64FitsInFloat = int64(0x7fffff8000000000)

// scalarToFixed3232 mirrors SkScalarToFixed3232 (include/private/SkFixed.h:138
// and sk_float_saturate2int64, include/private/SkFloatingPoint.h:109): 32.32
// fixed point, saturated, NaN giving the largest value.
func scalarToFixed3232(x float32) int64 {
	v := float32(x * (65536.0 * 65536.0))
	if !(v < float32(skMaxS64FitsInFloat)) {
		return skMaxS64FitsInFloat
	}
	if !(v > float32(-skMaxS64FitsInFloat)) {
		return -skMaxS64FitsInFloat
	}
	return int64(v)
}

// fixed3232ToFixed and fixed3232ToInt are SkFixed3232ToFixed and
// SkFixed3232ToInt (include/private/SkFixed.h:137, :135).
func fixed3232ToFixed(x int64) int32 { return int32(x >> 16) }
func fixed3232ToInt(x int64) int32   { return int32(x >> 32) }

// fixed3232Saturate2Fixed mirrors sk_fixed3232_saturate2fixed
// (matrixProcs:198).
func fixed3232Saturate2Fixed(x int64) int32 {
	const maxHi, minHi = 32767, -32768
	if !(x>>32 < maxHi) {
		x = maxHi << 32
	}
	if !(x>>32 > minHi) {
		x = minHi << 32
	}
	return fixed3232ToFixed(x)
}

// skIntMod mirrors sk_int_mod (:345): x modulo n, never negative.
func skIntMod(x, n int32) int32 {
	if uint32(x) >= uint32(n) {
		if x < 0 {
			return n + ^(^x % n)
		}
		return x % n
	}
	return x
}

// repeatTile mirrors repeat (matrixProcs:274): the texel a unit coordinate in
// 16.16 falls in, of max+1.
func repeatTile(fx int32, max int32) uint32 {
	return (uint32(fx&0xFFFF) * uint32(max+1)) >> 16
}

// packRepeat mirrors pack<repeat, extract_low_bits_general> (matrixProcs:186,
// :164): the two texels to filter between and the 4-bit weight of the second.
func packRepeat(f int32, max int32, one int32) (v0, v1, w uint32) {
	v0 = repeatTile(f, max)
	w = ((uint32(f&0xFFFF) * uint32(max+1)) >> 12) & 0xF
	v1 = repeatTile(f+one, max) & 0x3FFF
	return v0, v1, w
}

// skShaderProc names the whole-span procedure
// SkBitmapProcState::chooseShaderProc32 (:549) picks, if any.
type skShaderProc uint8

const (
	skShaderProcNone skShaderProc = iota
	skShaderProcDoNothing
	skShaderProcConstX
	skShaderProcRepeatTranslate
)

// skBitmapProcState is SkBitmapProcState for a premultiplied 8-bit tile
// repeated on both axes, or a single pixel clamped on both
// (optimizeTileMode), at full paint alpha.
//
// Skia's clamping procedures are not ported: with one texel they and the
// repeating ones give that texel. Every coordinate tiles to 0, a filter's
// weights add up to one, dividing the matrix by the tile's size (:221, which
// clamping skips) divides by one, and the one procedure that paints nothing
// (:556) needs a translation of more than 2^30, which legacyShaderCanHandle
// refuses.
type skBitmapProcState struct {
	tile          *image.RGBA
	width, height int32
	inv           skMatrix
	bilerp        bool
	invSx, invKy  int64
	// filterOneX and filterOneY are fFilterOneX and fFilterOneY: one texel in
	// unit coordinates for the filtering procedures, and the integer
	// translation once setupForTranslate has run.
	filterOneX, filterOneY int32
	shaderProc             skShaderProc
}

// newSkBitmapProcState mirrors SkBitmapProcState::init (:190) and chooseProcs
// (:263) for linear sampling without mipmaps.
func newSkBitmapProcState(tile *image.RGBA, inv skMatrix) *skBitmapProcState {
	b := tile.Bounds()
	s := &skBitmapProcState{tile: tile, width: int32(b.Dx()), height: int32(b.Dy()), inv: inv}

	// just_trans_integral (:176).
	integralTranslate := func(m skMatrix) bool {
		const tol = 1.0 / 256
		near := func(v float32) bool {
			d := v - floor32(v+0.5)
			return max(d, -d) <= tol
		}
		return m.isTranslate() && near(m.transX) && near(m.transY)
	}
	integral := integralTranslate(s.inv)
	if !integral {
		// The procedures tile in unit coordinates (:211).
		s.inv.postIDiv(int(s.width), int(s.height))
		// A matrix whose scale is within 1/32768 of one becomes a translate
		// (matrix_only_scale_translate :157, just_trans_general :163).
		if s.inv.typeMask&^skTranslateMask == skScaleMask {
			if forward, ok := s.inv.invert(); ok {
				const tol = 1.0 / 32768
				near := func(v float32) bool { return max(v-1, 1-v) <= tol }
				if near(forward.scaleX) && near(forward.scaleY) {
					s.inv = skTranslate(-forward.transX, -forward.transY)
				}
			}
		}
		integral = integralTranslate(s.inv)
	}
	// valid_for_filtering (:185): no filtering of a tile wider or taller than
	// 16383, nor of an integral translate.
	s.bilerp = (s.width|s.height)&^0x3FFF == 0 && !integral

	s.invSx = scalarToFixed3232(s.inv.scaleX)
	s.invKy = scalarToFixed3232(s.inv.skewY)

	// SkBitmapProcState::chooseMatrixProc (matrixProcs:512).
	if !s.inv.isTranslate() || s.bilerp {
		s.filterOneX = skFixed1 / s.width
		s.filterOneY = skFixed1 / s.height
	}

	// SkBitmapProcState::chooseShaderProc32 (:549).
	switch {
	case s.width == 1 && s.inv.isScaleTranslate():
		s.shaderProc = skShaderProcConstX
		if !s.bilerp && s.inv.isTranslate() && !s.setupForTranslate() {
			s.shaderProc = skShaderProcDoNothing
		}
	case s.inv.isTranslate() && !s.bilerp:
		s.shaderProc = skShaderProcRepeatTranslate
		if !s.setupForTranslate() {
			s.shaderProc = skShaderProcDoNothing
		}
	}
	return s
}

// mapper mirrors SkBitmapProcStateAutoMapper (src/core/SkBitmapProcState.h:152):
// the 32.32 texture coordinate of the centre of device pixel (x, y), moved
// back by half a texel when filtering and by one unit of 16.16 otherwise, and
// the same point as a float.
func (s *skBitmapProcState) mapper(x, y int) (fx, fy int64, ptX, ptY float32) {
	px, py := s.inv.mapPoint(float32(x)+0.5, float32(y)+0.5)
	biasX, biasY := int32(1), int32(1)
	if s.bilerp {
		biasX, biasY = s.filterOneX>>1, s.filterOneY>>1
	}
	fx = int64(uint64(scalarToFixed3232(px)) - uint64(int64(biasX)<<16))
	fy = int64(uint64(scalarToFixed3232(py)) - uint64(int64(biasY)<<16))
	return fx, fy, px - float32(biasX)/skFixed1, py - float32(biasY)/skFixed1
}

// setupForTranslate mirrors SkBitmapProcState::setupForTranslate (:526).
func (s *skBitmapProcState) setupForTranslate() bool {
	fx, fy, ptX, ptY := s.mapper(0, 0)
	const tooBig = 1 << 30
	if max(ptX, -ptX) > tooBig || max(ptY, -ptY) > tooBig {
		return false
	}
	s.filterOneX, s.filterOneY = fixed3232ToInt(fx), fixed3232ToInt(fy)
	return true
}

func (s *skBitmapProcState) texel(x, y int32) color.RGBA {
	b := s.tile.Bounds()
	return s.tile.RGBAAt(b.Min.X+int(x), b.Min.Y+int(y))
}

// maxCount mirrors SkBitmapProcState::maxCountForBufferSize (:680) for the
// 128 words BitmapProcShaderContext::shadeSpan
// (src/shaders/SkBitmapProcShader.cpp:45) gives the coordinates.
func (s *skBitmapProcState) maxCount() int {
	size := 128 * 4
	if s.inv.isScaleTranslate() {
		size = (size - 4) >> 1
	} else {
		size >>= 2
	}
	if s.bilerp {
		size >>= 1
	}
	return size
}

// shadeSpan mirrors BitmapProcShaderContext::shadeSpan
// (src/shaders/SkBitmapProcShader.cpp:38): the premultiplied colours of
// len(colors) device pixels from (x, y) rightwards. The coordinate of each
// pixel is the span's first one plus a multiple of the fixed-point step, and
// starts again every maxCount pixels, so the result depends on where a span
// starts.
func (s *skBitmapProcState) shadeSpan(x, y int, colors []color.RGBA) {
	switch s.shaderProc {
	case skShaderProcDoNothing:
		clear(colors)
		return
	case skShaderProcConstX:
		s.constX(x, y, colors)
		return
	case skShaderProcRepeatTranslate:
		// Repeat_S32_D32_nofilter_trans_shaderproc (:365).
		ix := skIntMod(s.filterOneX+int32(x), s.width)
		iy := skIntMod(s.filterOneY+int32(y), s.height)
		for i := range colors {
			colors[i] = s.texel(ix, iy)
			if ix++; ix == s.width {
				ix = 0
			}
		}
		return
	}
	for n := s.maxCount(); len(colors) > 0; {
		c := min(n, len(colors))
		s.sample(x, y, colors[:c])
		x += c
		colors = colors[c:]
	}
}

// sample runs the matrix procedure and the sample procedure chooseProcs
// picks, for one buffer of coordinates.
func (s *skBitmapProcState) sample(x, y int, colors []color.RGBA) {
	fx, fy, _, _ := s.mapper(x, y)
	maxX, maxY := s.width-1, s.height-1
	switch {
	case s.inv.isScaleTranslate() && s.bilerp:
		// filter_scale (matrixProcs:205), S32_alpha_D32_filter_DX
		// (src/opts/SkBitmapProcState_opts.h:517).
		y0, y1, wy := packRepeat(fixed3232Saturate2Fixed(fy), maxY, s.filterOneY)
		for i := range colors {
			x0, x1, wx := packRepeat(fixed3232Saturate2Fixed(fx), maxX, s.filterOneX)
			colors[i] = s.filter(wx, wy, x0, x1, y0, y1)
			fx += s.invSx
		}
	case s.inv.isScaleTranslate():
		// nofilter_scale (matrixProcs:88), S32_alpha_D32_nofilter_DX (:84).
		// Its branch for a tile one pixel wide, and repeatx_nofilter_trans
		// (matrixProcs:411) for a translate, are never asked:
		// chooseShaderProc32 takes both before a sample procedure runs.
		iy := int32(repeatTile(fixed3232ToFixed(fy), maxY))
		for i := range colors {
			colors[i] = s.texel(int32(repeatTile(fixed3232ToFixed(fx), maxX)), iy)
			fx += s.invSx
		}
	case s.bilerp:
		// filter_affine (matrixProcs:244), S32_alpha_D32_filter_DXDY
		// (src/opts/SkBitmapProcState_opts.h:546).
		for i := range colors {
			y0, y1, wy := packRepeat(fixed3232ToFixed(fy), maxY, s.filterOneY)
			x0, x1, wx := packRepeat(fixed3232ToFixed(fx), maxX, s.filterOneX)
			colors[i] = s.filter(wx, wy, x0, x1, y0, y1)
			fy += s.invKy
			fx += s.invSx
		}
	default:
		// nofilter_affine (matrixProcs:134), S32_alpha_D32_nofilter_DXDY
		// (:128).
		for i := range colors {
			colors[i] = s.texel(int32(repeatTile(fixed3232ToFixed(fx), maxX)), int32(repeatTile(fixed3232ToFixed(fy), maxY)))
			fx += s.invSx
			fy += s.invKy
		}
	}
}

// filter mirrors filter_and_scale_by_alpha
// (src/opts/SkBitmapProcState_opts.h:438, the NEON form; the portable one at
// :479 gives the same values): a bilinear filter of four texels with weights
// in sixteenths, each channel truncated.
func (s *skBitmapProcState) filter(wx, wy uint32, x0, x1, y0, y1 uint32) color.RGBA {
	a00, a01 := s.texel(int32(x0), int32(y0)), s.texel(int32(x1), int32(y0))
	a10, a11 := s.texel(int32(x0), int32(y1)), s.texel(int32(x1), int32(y1))
	mix := func(c00, c01, c10, c11 uint8) uint8 {
		left := uint32(c00)*(16-wy) + uint32(c10)*wy
		right := uint32(c01)*(16-wy) + uint32(c11)*wy
		return uint8((left*(16-wx) + right*wx) >> 8)
	}
	return color.RGBA{
		R: mix(a00.R, a01.R, a10.R, a11.R),
		G: mix(a00.G, a01.G, a10.G, a11.G),
		B: mix(a00.B, a01.B, a10.B, a11.B),
		A: mix(a00.A, a01.A, a10.A, a11.A),
	}
}

// constX mirrors S32_D32_constX_shaderproc (:418), the procedure for a tile
// one pixel wide: one colour for the whole span.
func (s *skBitmapProcState) constX(x, y int, colors []color.RGBA) {
	var c color.RGBA
	if s.bilerp {
		_, fy, _, _ := s.mapper(x, y)
		y0, y1, wy := packRepeat(fixed3232Saturate2Fixed(fy), s.height-1, s.filterOneY)
		// filter_32_alpha (:393).
		c0, c1 := s.texel(0, int32(y0)), s.texel(0, int32(y1))
		mix := func(a, b uint8) uint8 { return uint8((uint32(a)*(256-16*wy) + uint32(b)*16*wy) >> 8) }
		c = color.RGBA{R: mix(c0.R, c1.R), G: mix(c0.G, c1.G), B: mix(c0.B, c1.B), A: mix(c0.A, c1.A)}
	} else {
		yTemp := s.filterOneY + int32(y)
		if !s.inv.isTranslate() {
			_, fy, _, _ := s.mapper(x, y)
			yTemp = fixed3232ToInt(fy * int64(s.height))
		}
		c = s.texel(0, skIntMod(yTemp, s.height))
	}
	for i := range colors {
		colors[i] = c
	}
}
