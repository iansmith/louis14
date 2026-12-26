package graphics

import (
	"image"
	"image/color"
	"math"
)

// This file ports Skia's SkImageShader as Chrome 159 runs it on the CPU for
// a canvas pattern: a premultiplied 8-bit tile, repeated or cut off (decal)
// on each axis, sampled with SkFilterMode::kLinear and no mipmaps. That is
// the sampling the 2D context's default state asks for: imageSmoothingEnabled
// is true and imageSmoothingQuality "low"
// (CanvasRenderingContext2DState::UpdateFilterQuality,
// modules/canvas/canvas2d/canvas_rendering_context_2d_state.cc:802 @
// feb46ee808abee961e9321277b70b55697d3f8ad), which
// PaintFlags::FilterQualityToSkSamplingOptions (cc/paint/paint_flags.cc:172
// there) turns into SkSamplingOptions(SkFilterMode::kLinear,
// SkMipmapMode::kNone).
//
// Skia has two samplers and the choice shows in the pixels:
//
//   - a pattern repeating on both axes takes the legacy SkBitmapProcState
//     (sk_bitmap_proc_state.go): fixed point, 4-bit filter weights;
//   - every other repetition, and a matrix the legacy sampler refuses, takes
//     the raster pipeline: float32 arithmetic, exact bilinear weights.
//
// A tile one pixel wide or high is not repeated on that axis but clamped
// (optimizeTileMode), so a pattern repeating on both axes over a 1xN tile
// has two tile modes and takes the pipeline too. A 1x1 tile is clamped on
// both, and where the legacy sampler refuses its matrix Skia filters it in
// one stage (bilerp_clamp_8888, :728). That stage is not ported: its four
// taps are the one texel, as they are in the stages below.
//
// The pipeline stages are the high precision ones of
// src/opts/SkRasterPipeline_opts.h. The low precision set has no repeat and
// no bilinear stage (SK_RASTER_PIPELINE_OPS_LOWP,
// src/core/SkRasterPipelineOpList.h), so only a nearest sample of a tile
// that repeats on neither axis runs there, and it reads the same texels.
//
// The values were measured on Chrome 159 for arm64, whose pipeline fuses each
// multiply-add (mad is vfmaq_f32, src/opts/SkRasterPipeline_opts.h:240).
// An x86-64 Chrome picks its stages by CPU and may round differently; the
// tests' expectations are the arm64 ones.
//
// Citations are src/shaders/SkImageShader.cpp @ skia
// 0426edc17189413179d678b2cb18ba27d97a364b (the revision Chrome 159 builds)
// unless another file is named; "opts" is src/opts/SkRasterPipeline_opts.h
// there.

// skImageShader is an SkImageShader with its local matrix, set up for one
// draw with an identity CTM.
type skImageShader struct {
	tile                 *image.RGBA
	tileModeX, tileModeY skTileMode
	// legacy is the SkBitmapProcState context, nil when the raster pipeline
	// draws.
	legacy *skBitmapProcState
	// inv maps device pixel centres to tile coordinates (the pipeline's
	// matrix stage); nearest says tweak_sampling turned the filter off.
	inv     skMatrix
	nearest bool
}

// newSkImageShader mirrors the choice SkBlitter::Choose makes for an image
// shader paint: SkImageShader::onMakeContext (:216) when the legacy sampler
// can serve it, otherwise SkImageShader::appendStages (:490). There is no
// shader when the local matrix has no inverse: SkBlitter::Choose
// (src/core/SkBlitter.cpp:762) then draws nothing.
func newSkImageShader(tile *image.RGBA, repeatX, repeatY bool, local skMatrix) *skImageShader {
	// MatrixRec::totalInverse (src/shaders/SkShaderBase.h:119): the inverse
	// of the CTM times the local matrix.
	inv, ok := local.invert()
	if !ok {
		return nil
	}
	b := tile.Bounds()
	s := &skImageShader{
		tile:      tile,
		tileModeX: optimizeTileMode(patternTileMode(repeatX), b.Dx()),
		tileModeY: optimizeTileMode(patternTileMode(repeatY), b.Dy()),
		inv:       inv,
	}

	// onMakeContext (:216): the legacy sampler takes one tile mode for both
	// axes, and no decal (for clamp, see skBitmapProcState).
	if s.tileModeX == s.tileModeY && s.tileModeX != skTileModeDecal &&
		b.Dx() <= 32767 && b.Dy() <= 32767 && legacyShaderCanHandle(inv) {
		s.legacy = newSkBitmapProcState(tile, inv)
		return s
	}
	// tweak_sampling (:476): a whole-pixel translate needs no filter.
	s.nearest = inv.isTranslate() &&
		inv.transX == float32(saturateToInt32(inv.transX)) &&
		inv.transY == float32(saturateToInt32(inv.transY))
	return s
}

// inv255 is the float32 reciprocal by which Skia makes an 8-bit channel a
// fraction.
const inv255 = float32(1 / 255.0)

// skTileMode is SkTileMode without kMirror, which no pattern asks for.
type skTileMode uint8

const (
	skTileModeClamp skTileMode = iota
	skTileModeRepeat
	skTileModeDecal
)

// patternTileMode is the tile mode ImagePattern::CreateShader
// (platform/graphics/image_pattern.cc:45 @
// feb46ee808abee961e9321277b70b55697d3f8ad) gives an axis: repeat, or decal
// where the pattern does not repeat.
func patternTileMode(repeat bool) skTileMode {
	if repeat {
		return skTileModeRepeat
	}
	return skTileModeDecal
}

// optimizeTileMode mirrors optimize (:76), which the SkImageShader
// constructor (:103) runs on each axis: repeating a single pixel is clamping
// to it, while a decal still ends in transparent black.
func optimizeTileMode(mode skTileMode, dimension int) skTileMode {
	if mode != skTileModeDecal && dimension == 1 {
		return skTileModeClamp
	}
	return mode
}

// legacyShaderCanHandle mirrors legacy_shader_can_handle (:192): the fixed
// point of SkBitmapProcState must hold every tile coordinate the device can
// ask for. (Its other condition, an affine sample procedure, holds on arm64:
// S32_alpha_D32_filter_DXDY is the NEON one,
// src/opts/SkBitmapProcState_opts.h:546.)
func legacyShaderCanHandle(inv skMatrix) bool {
	const maxDevCoord = 32767
	maxFixed := float32(float32(math.MaxInt32) * 0.25)
	return inv.mapRectContained(maxDevCoord, maxDevCoord, maxFixed)
}

// saturateToInt32 is the float to int conversion of arm64, which C++'s (int)
// compiles to: out of range values saturate and NaN gives 0.
func saturateToInt32(v float32) int32 {
	switch {
	case v != v:
		return 0
	case v >= math.MaxInt32:
		return math.MaxInt32
	case v <= math.MinInt32:
		return math.MinInt32
	}
	return int32(v)
}

// shadeSpan gives the premultiplied 8-bit colours of len(colors) device
// pixels from (x, y) rightwards, as one call of the blitter into the shader.
// Only the legacy sampler's result depends on where the span starts.
func (s *skImageShader) shadeSpan(x, y int, colors []color.RGBA) {
	if s.legacy != nil {
		s.legacy.shadeSpan(x, y, colors)
		return
	}
	for i := range colors {
		colors[i] = s.pipelinePixel(x+i, y)
	}
}

// mad is the fused multiply-add of the arm64 pipeline (opts:240):
// f*m + a rounded once. The product of two float32 is exact in a float64;
// the sum is rounded to odd there, so that the final rounding to float32 is
// the one a single rounding of the exact value gives.
func mad(f, m, a float32) float32 {
	p := float64(f) * float64(m)
	s := p + float64(a)
	if math.IsNaN(s) || math.IsInf(s, 0) {
		return float32(s)
	}
	// TwoSum: e is the error of s.
	bb := s - p
	e := (p - (s - bb)) + (float64(a) - bb)
	if e != 0 {
		if bits := math.Float64bits(s); bits&1 == 0 {
			if (e > 0) == (s > 0) {
				bits++
			} else {
				bits--
			}
			s = math.Float64frombits(bits)
		}
	}
	return float32(s)
}

// pipelinePixel runs the shader's stages for the device pixel (x, y).
func (s *skImageShader) pipelinePixel(x, y int) color.RGBA {
	// seed_shader (opts:2402): the pixel's centre.
	r, g := float32(x)+0.5, float32(y)+0.5
	// SkRasterPipeline::appendMatrix (src/core/SkRasterPipeline.cpp:307)
	// picks the stage by the matrix's type.
	m := s.inv
	switch {
	case m.typeMask == 0:
	case m.typeMask == skTranslateMask:
		// matrix_translate (opts:3774).
		r, g = r+m.transX, g+m.transY
	case m.isScaleTranslate():
		// matrix_scale_translate (opts:3778).
		r, g = mad(r, m.scaleX, m.transX), mad(g, m.scaleY, m.transY)
	default:
		// matrix_2x3 (opts:3782).
		r, g = mad(r, m.scaleX, mad(g, m.skewX, m.transX)), mad(r, m.skewY, mad(g, m.scaleY, m.transY))
	}

	if s.nearest {
		c := s.gather(r, g)
		return color.RGBA{R: toUnorm255(c[0]), G: toUnorm255(c[1]), B: toUnorm255(c[2]), A: toUnorm255(c[3])}
	}

	// bilinear_setup (opts:4075), save_xy (opts:4024).
	fx, fy := fract32(r+0.5), fract32(g+0.5)
	var d [4]float32
	// sample (:751) for bilinear_nx/ny, px/ny, nx/py, px/py (:788).
	for _, k := range [4][2]float32{{-1, -1}, {+1, -1}, {-1, +1}, {+1, +1}} {
		// bilinear_x, bilinear_y (opts:4055, :4065).
		scaleX, scaleY := fx, fy
		if k[0] < 0 {
			scaleX = 1 - fx
		}
		if k[1] < 0 {
			scaleY = 1 - fy
		}
		c := s.gather(r+k[0]*0.5, g+k[1]*0.5)
		// accumulate (opts:4038).
		scale := float32(scaleX * scaleY)
		for i := range d {
			d[i] = mad(scale, c[i], d[i])
		}
	}
	return color.RGBA{R: toUnorm255(d[0]), G: toUnorm255(d[1]), B: toUnorm255(d[2]), A: toUnorm255(d[3])}
}

// fract32 is fract (opts:1708).
func fract32(v float32) float32 { return v - floor32(v) }

// floor32 is floorf.
func floor32(v float32) float32 { return float32(math.Floor(float64(v))) }

// toUnorm255 is to_unorm(v, 255) (opts:2371): scale, clamp, round half to
// even. NEON's max and min pass a NaN on and its conversion makes it 0.
func toUnorm255(v float32) uint8 {
	v = mad(v, 255, 0)
	if v != v {
		return 0
	}
	return uint8(math.RoundToEven(float64(min(max(0, v), 255))))
}

// gather runs the tiling stages, gather_8888 and check_decal_mask (the
// append_tiling_and_gather lambda, :540) at the tile coordinate (x, y): the
// premultiplied texel as four floats in [0, 1], or zeros outside a cut off
// tile.
func (s *skImageShader) gather(x, y float32) [4]float32 {
	b := s.tile.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	inside := true
	// decal_x, decal_y, decal_x_and_y (opts:3720, :3726, :3732). The
	// inclusive edge is the far one for a nearest sample
	// (MipLevelHelper::allocAndInit, :467) and stays 0 otherwise.
	var edgeX, edgeY float32
	if s.nearest {
		edgeX, edgeY = w, h
	}
	// A clamped axis has no stage: ix_and_ptr below clamps.
	switch s.tileModeX {
	case skTileModeRepeat:
		x = exclusiveRepeat(x, w)
	case skTileModeDecal:
		inside = inside && ((0 < x && x < w) || x == edgeX)
	}
	switch s.tileModeY {
	case skTileModeRepeat:
		y = exclusiveRepeat(y, h)
	case skTileModeDecal:
		inside = inside && ((0 < y && y < h) || y == edgeY)
	}
	if !inside {
		return [4]float32{}
	}
	// ix_and_ptr (opts:2349): clamp into the tile; a nearest sample at an
	// integer takes the texel before it.
	ix, iy := gatherIndex(x, w, s.nearest), gatherIndex(y, h, s.nearest)
	c := s.tile.RGBAAt(b.Min.X+ix, b.Min.Y+iy)
	// from_8888 (opts:2128).
	return [4]float32{float32(c.R) * inv255, float32(c.G) * inv255, float32(c.B) * inv255, float32(c.A) * inv255}
}

// exclusiveRepeat is exclusive_repeat (opts:3669), with the tile's size and
// its float32 reciprocal as MipLevelHelper::allocAndInit (:418) sets them.
// Neither product is fused: the subtraction is not written as a mad.
func exclusiveRepeat(v, scale float32) float32 {
	invScale := 1 / scale
	return v - float32(floor32(float32(v*invScale))*scale)
}

// gatherIndex is one axis of ix_and_ptr (opts:2349): clamp_ex (opts:2193)
// to the open interval (0, limit), one unit in the last place down for a
// nearest sample, then truncation.
func gatherIndex(v, limit float32, roundDownAtInteger bool) int {
	const smallest = 0x1p-126 // std::numeric_limits<float>::min()
	inclusive := math.Float32frombits(math.Float32bits(limit) - 1)
	if v != v {
		// NEON's max and min pass a NaN on, and its truncation makes it 0.
		return 0
	}
	v = min(max(smallest, v), inclusive)
	if roundDownAtInteger {
		v = math.Float32frombits(math.Float32bits(v) - 1)
	}
	return int(v)
}
