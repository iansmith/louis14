// Package skia ports the parts of Skia that sit between Blink's image
// decoders and its rasterizer when an image has a color profile:
// SkColorSpace, which decides whether a profile is a color space Skia can
// tag an image with, and SkColorSpaceXformSteps, which converts tagged
// pixels to the destination color space.
//
// Ported from Skia d19e557ac3175dc4f9e52d86dd1476c4dfe06a3e, the revision
// Chromium a9f50e522efa9005e6ec765a9a785c74f5c2c86b pins in DEPS. Line
// numbers are those of the named Skia file at that revision.
package skia

import (
	"math"

	"louis14/pkg/skia/skcms"
)

// ColorSpace is SkColorSpace (include/core/SkColorSpace.h): a transfer
// function and a gamut, as the matrix to XYZ D50. Skia compares color
// spaces by hashes of the two; ColorSpace values are compared directly.
type ColorSpace struct {
	TransferFn skcms.TransferFunction
	ToXYZD50   skcms.Matrix3x3
}

// SkNamedTransferFn (include/core/SkColorSpace.h:133-194). Its kSRGB and
// kLinear are skcms.SRGBTransferFunction and skcms.IdentityTransferFunction.
var (
	namedTransferFn2Dot2  = skcms.TransferFunction{G: 2.2, A: 1}
	namedTransferFnRec709 = skcms.TransferFunction{G: 2.4, A: 1}
	namedTransferFnPQ     = skcms.TransferFunction{G: -5, A: 203}
	namedTransferFnHLG    = skcms.TransferFunction{G: -6, A: 203, B: 1000, C: 1.2}
)

// SkNamedGamut (include/core/SkColorSpace.h:234-264). kSRGB is written
// there as 16.16 fixed-point numbers, which are the floats of skcms's sRGB
// profile.
var (
	namedGamutSRGB      = skcms.SRGBProfile().ToXYZD50
	namedGamutDisplayP3 = skcms.Matrix3x3{
		{0.515102, 0.291965, 0.157153},
		{0.241182, 0.692236, 0.0665819},
		{-0.00104941, 0.0418818, 0.784378},
	}
	namedGamutRec2020 = skcms.Matrix3x3{
		{0.673459, 0.165661, 0.125100},
		{0.279033, 0.675338, 0.0456288},
		{-0.00193139, 0.0299794, 0.797162},
	}
)

var (
	srgb       = &ColorSpace{skcms.SRGBTransferFunction, namedGamutSRGB}
	srgbLinear = &ColorSpace{skcms.IdentityTransferFunction, namedGamutSRGB}
)

// MakeSRGB is SkColorSpace::MakeSRGB.
func MakeSRGB() *ColorSpace { return srgb }

// HasSRGBishTransferFn reports whether the transfer function is of the
// parametric kind (SkColorSpace::isNumericalTransferFn), not PQ or HLG.
func (cs *ColorSpace) HasSRGBishTransferFn() bool {
	return cs.TransferFn.Type() == skcms.TFTypeSRGBish
}

// transferFnAlmostEqual and colorSpaceAlmostEqual are the tolerances of
// src/core/SkColorSpacePriv.h:21-29.
func transferFnAlmostEqual(a, b float32) bool { return math.Abs(float64(a-b)) < 0.001 }
func colorSpaceAlmostEqual(a, b float32) bool { return math.Abs(float64(a-b)) < 0.01 }

// xyzAlmostEqual is xyz_almost_equal (src/core/SkColorSpace.cpp:18-28).
func xyzAlmostEqual(a, b *skcms.Matrix3x3) bool {
	for r := range a {
		for c := range a[r] {
			if !colorSpaceAlmostEqual(a[r][c], b[r][c]) {
				return false
			}
		}
	}
	return true
}

// isAlmostSRGB, isAlmost2Dot2 and isAlmostLinear are
// src/core/SkColorSpacePriv.h:31-63.
func isAlmostSRGB(c *skcms.TransferFunction) bool {
	s := &skcms.SRGBTransferFunction
	return transferFnAlmostEqual(s.A, c.A) && transferFnAlmostEqual(s.B, c.B) &&
		transferFnAlmostEqual(s.C, c.C) && transferFnAlmostEqual(s.D, c.D) &&
		transferFnAlmostEqual(s.E, c.E) && transferFnAlmostEqual(s.F, c.F) &&
		transferFnAlmostEqual(s.G, c.G)
}

func isAlmost2Dot2(c *skcms.TransferFunction) bool {
	return transferFnAlmostEqual(1, c.A) && transferFnAlmostEqual(0, c.B) &&
		transferFnAlmostEqual(0, c.E) && transferFnAlmostEqual(2.2, c.G) && c.D <= 0
}

func isAlmostLinear(c *skcms.TransferFunction) bool {
	linearExp := transferFnAlmostEqual(1, c.A) && transferFnAlmostEqual(0, c.B) &&
		transferFnAlmostEqual(0, c.E) && transferFnAlmostEqual(1, c.G) && c.D <= 0
	linearFn := transferFnAlmostEqual(1, c.C) && transferFnAlmostEqual(0, c.F) && c.D >= 1
	return linearExp || linearFn
}

// MakeRGB is SkColorSpace::MakeRGB (src/core/SkColorSpace.cpp:136-159): a
// transfer function close to a named one snaps to it, and a color space
// close to sRGB is sRGB. It returns nil for an invalid transfer function.
func MakeRGB(transferFn skcms.TransferFunction, toXYZ skcms.Matrix3x3) *ColorSpace {
	if transferFn.Type() == skcms.TFTypeInvalid {
		return nil
	}
	switch {
	case isAlmostSRGB(&transferFn):
		if xyzAlmostEqual(&toXYZ, &namedGamutSRGB) {
			return MakeSRGB()
		}
		transferFn = skcms.SRGBTransferFunction
	case isAlmost2Dot2(&transferFn):
		transferFn = namedTransferFn2Dot2
	case isAlmostLinear(&transferFn):
		// A gamut close to sRGB's gives Skia's linear-sRGB singleton,
		// whose gamut is sRGB's exactly.
		if xyzAlmostEqual(&toXYZ, &namedGamutSRGB) {
			return srgbLinear
		}
		transferFn = skcms.IdentityTransferFunction
	}
	return &ColorSpace{transferFn, toXYZ}
}

// primaries is SkColorSpacePrimaries: the xy chromaticities of red, green,
// blue and white.
type primaries [8]float32

func (p primaries) toXYZD50() (skcms.Matrix3x3, bool) {
	return skcms.PrimariesToXYZD50(p[0], p[1], p[2], p[3], p[4], p[5], p[6], p[7])
}

var primariesRec601 = primaries{0.630, 0.340, 0.310, 0.595, 0.155, 0.070, 0.3127, 0.3290}

// cicpPrimaries is SkNamedPrimaries' cicp_table (src/core/SkColorSpace.cpp
// :38-50) over the constants of include/core/SkColorSpace.h:58-100, keyed
// by the ITU-T H.273 ColourPrimaries code. Three codes have a canned
// matrix.
var cicpPrimaries = map[uint8]struct {
	primaries primaries
	toXYZD50  *skcms.Matrix3x3
}{
	1:  {primaries{0.64, 0.33, 0.3, 0.6, 0.15, 0.06, 0.3127, 0.329}, &namedGamutSRGB},
	4:  {primaries: primaries{0.67, 0.33, 0.21, 0.71, 0.14, 0.08, 0.31, 0.316}},
	5:  {primaries: primaries{0.64, 0.33, 0.29, 0.60, 0.15, 0.06, 0.3127, 0.3290}},
	6:  {primaries: primariesRec601},
	7:  {primaries: primariesRec601},
	8:  {primaries: primaries{0.681, 0.319, 0.243, 0.692, 0.145, 0.049, 0.310, 0.316}},
	9:  {primaries{0.708, 0.292, 0.170, 0.797, 0.131, 0.046, 0.3127, 0.3290}, &namedGamutRec2020},
	10: {primaries: primaries{1, 0, 0, 1, 0, 0, 1.0 / 3.0, 1.0 / 3.0}},
	11: {primaries: primaries{0.680, 0.320, 0.265, 0.690, 0.150, 0.060, 0.314, 0.351}},
	12: {primaries{0.680, 0.320, 0.265, 0.690, 0.150, 0.060, 0.3127, 0.3290}, &namedGamutDisplayP3},
	22: {primaries: primaries{0.630, 0.340, 0.295, 0.605, 0.155, 0.077, 0.3127, 0.3290}},
}

// CICP codes Skia names (SkNamedPrimaries::CicpId and
// SkNamedTransferFn::CicpId, include/core/SkColorSpace.h:105-121, 199-217).
const (
	cicpPrimariesRec709      = 1
	cicpTransferRec709       = 1
	cicpTransferRec601       = 6
	cicpTransferIEC61966_2_4 = 11
	cicpTransferSRGB         = 13
	// cicpIDApplicationDefined is kCicpIdApplicationDefined: "unspecified".
	cicpIDApplicationDefined = 2
)

// cicpTransferFns is SkNamedTransferFn's cicp_table (src/core/
// SkColorSpace.cpp:93-107), keyed by the H.273 TransferCharacteristics
// code. Skia defines Rec.709 and the functions that share its curve as a
// pure 2.4 gamma.
var cicpTransferFns = map[uint8]skcms.TransferFunction{
	cicpTransferRec709:       namedTransferFnRec709,
	4:                        namedTransferFn2Dot2,
	5:                        {G: 2.8, A: 1},
	cicpTransferRec601:       namedTransferFnRec709,
	7:                        {G: 2.222222222222, A: 0.899626676224, B: 0.100373323776, C: 0.25, D: 0.091286342118},
	8:                        skcms.IdentityTransferFunction,
	cicpTransferIEC61966_2_4: namedTransferFnRec709,
	cicpTransferSRGB:         skcms.SRGBTransferFunction,
	14:                       namedTransferFnRec709,
	15:                       namedTransferFnRec709,
	skcms.CICPTransferPQ:     namedTransferFnPQ,
	17:                       {G: 2.6, A: 1.034080527699},
	skcms.CICPTransferHLG:    namedTransferFnHLG,
}

// cicpToXYZD50 is SkNamedPrimaries::GetCicp (src/core/SkColorSpace.cpp:
// 55-69).
func cicpToXYZD50(code uint8) (skcms.Matrix3x3, bool) {
	e, ok := cicpPrimaries[code]
	if !ok {
		return skcms.Matrix3x3{}, false
	}
	if e.toXYZD50 != nil {
		return *e.toXYZD50, true
	}
	return e.primaries.toXYZD50()
}

// MakeCICP is SkColorSpace::MakeCICP (src/core/SkColorSpace.cpp:161-174):
// nil for a code Skia has no entry for.
func MakeCICP(colorPrimaries, transferCharacteristics uint8) *ColorSpace {
	trfn, ok := cicpTransferFns[transferCharacteristics]
	if !ok {
		return nil
	}
	toXYZD50, ok := cicpToXYZD50(colorPrimaries)
	if !ok {
		return nil
	}
	return MakeRGB(trfn, toXYZD50)
}

// CICPGetSkColorSpace is skia::CICPGetSkColorSpace (skia/ext/cicp.cc:9-39
// @ Chromium a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the color space of
// full-range RGB code points, with the Rec.709 family read as sRGB when
// preferSRGBTrfn is set.
func CICPGetSkColorSpace(c skcms.CICP, preferSRGBTrfn bool) *ColorSpace {
	if c.MatrixCoefficients != 0 || c.VideoFullRangeFlag != 1 {
		return nil
	}
	transfer := c.TransferCharacteristics
	if preferSRGBTrfn {
		switch transfer {
		case cicpTransferRec709, cicpTransferRec601, cicpTransferIEC61966_2_4:
			transfer = cicpTransferSRGB
		}
	}
	return MakeCICP(c.ColorPrimaries, transfer)
}

// Make is SkColorSpace::Make(const skcms_ICCProfile&) (src/core/
// SkColorSpace.cpp:331-407): the color space of a profile, or nil when
// Skia cannot represent it — no invertible gamut, or curves that are
// tables or differ per channel and are not close to sRGB's.
func Make(profile *skcms.ICCProfile) *ColorSpace {
	useCICP := profile.HasCICP &&
		profile.CICP.MatrixCoefficients == 0 &&
		profile.CICP.VideoFullRangeFlag == 1
	if useCICP &&
		profile.CICP.ColorPrimaries == cicpPrimariesRec709 &&
		profile.CICP.TransferCharacteristics == cicpTransferIEC61966_2_4 {
		return MakeSRGB()
	} else if skcms.ApproximatelyEqualProfiles(profile, skcms.SRGBProfile()) {
		return MakeSRGB()
	}

	var toXYZD50 skcms.Matrix3x3
	hasSetToXYZD50 := false
	if useCICP {
		if m, ok := cicpToXYZD50(profile.CICP.ColorPrimaries); ok {
			toXYZD50, hasSetToXYZD50 = m, true
		} else if profile.CICP.ColorPrimaries != cicpIDApplicationDefined {
			return nil
		}
	}
	if profile.HasToXYZD50 && !hasSetToXYZD50 {
		if _, ok := profile.ToXYZD50.Invert(); ok {
			toXYZD50, hasSetToXYZD50 = profile.ToXYZD50, true
		}
	}
	if !hasSetToXYZD50 {
		return nil
	}

	var trfn skcms.TransferFunction
	hasSetTrfn := false
	if useCICP {
		if tf, ok := cicpTransferFns[profile.CICP.TransferCharacteristics]; ok {
			trfn, hasSetTrfn = tf, true
		} else if profile.CICP.TransferCharacteristics != cicpIDApplicationDefined {
			return nil
		}
	}
	if profile.HasTRC && !hasSetTrfn {
		trc := &profile.TRC
		if trc[0].TableEntries == 0 && trc[1].TableEntries == 0 && trc[2].TableEntries == 0 &&
			trc[0].Parametric == trc[1].Parametric && trc[0].Parametric == trc[2].Parametric {
			trfn, hasSetTrfn = trc[0].Parametric, true
		} else if skcms.TRCsAreApproximateInverse(profile, &skcms.SRGBInverseTransferFunction) {
			trfn, hasSetTrfn = skcms.SRGBTransferFunction, true
		}
	}
	if !hasSetTrfn {
		return nil
	}
	return MakeRGB(trfn, toXYZD50)
}

// cicpPrimariesFromMatrix is SkNamedPrimaries::GetCicpFromMatrix
// (src/core/SkColorSpace.cpp:71-82): the code whose primaries give m.
func cicpPrimariesFromMatrix(m *skcms.Matrix3x3) (uint8, bool) {
	// In code order, as Skia's table is: Rec.601 (6) and SMPTE ST 240
	// (7) share primaries.
	for code := 0; code < 256; code++ {
		e, ok := cicpPrimaries[uint8(code)]
		if !ok {
			continue
		}
		if entryM, ok := e.primaries.toXYZD50(); ok && xyzAlmostEqual(m, &entryM) {
			return uint8(code), true
		}
	}
	return 0, false
}

// ToProfile is SkColorSpace::toProfile (src/core/SkColorSpace.cpp:296-329):
// the transfer function and gamut, and for PQ and HLG, which a profile's
// curves cannot hold, the CICP code points.
func (cs *ColorSpace) ToProfile() *skcms.ICCProfile {
	profile := skcms.NewProfile(cs.TransferFn, cs.ToXYZD50)
	switch cs.TransferFn.Type() {
	case skcms.TFTypePQ, skcms.TFTypePQish:
		profile.HasCICP = true
		profile.CICP.TransferCharacteristics = skcms.CICPTransferPQ
	case skcms.TFTypeHLG, skcms.TFTypeHLGish:
		profile.HasCICP = true
		profile.CICP.TransferCharacteristics = skcms.CICPTransferHLG
	}
	if profile.HasCICP {
		profile.CICP.MatrixCoefficients = 0
		profile.CICP.VideoFullRangeFlag = 1
		profile.CICP.ColorPrimaries = cicpIDApplicationDefined
		if code, ok := cicpPrimariesFromMatrix(&cs.ToXYZD50); ok {
			profile.CICP.ColorPrimaries = code
		}
	}
	return profile
}

// ColorSpaceXformSteps is SkColorSpaceXformSteps (src/core/
// SkColorSpaceXformSteps.cpp:41-211) between two color spaces with sRGBish
// transfer functions, for non-premultiplied pixels: linearize, change
// gamut, encode.
type ColorSpaceXformSteps struct {
	linearize, gamutTransform, encode bool
	dstTFInv                          skcms.TransferFunction
	srcToDst                          skcms.Matrix3x3
	// linear is the linearize stage for each 8-bit value: the load and
	// the source transfer function.
	linear [256]float32
}

// NewColorSpaceXformSteps reports false when either transfer function is
// not sRGBish (PQ and HLG take steps this port lacks).
func NewColorSpaceXformSteps(src, dst *ColorSpace) (*ColorSpaceXformSteps, bool) {
	s := &ColorSpaceXformSteps{}
	if !src.HasSRGBishTransferFn() || !dst.HasSRGBishTransferFn() {
		return nil, false
	}
	// Equal spaces come out of the rules below with no step.
	s.linearize = src.TransferFn != skcms.IdentityTransferFunction
	s.encode = dst.TransferFn != skcms.IdentityTransferFunction
	if s.encode {
		// SkColorSpace::computeLazyDstFields (src/core/SkColorSpace.cpp:
		// 204-223) falls back to sRGB for what it cannot invert.
		inv, ok := dst.TransferFn.Invert()
		if !ok {
			inv = skcms.SRGBInverseTransferFunction
		}
		s.dstTFInv = inv
	}
	s.gamutTransform = src.ToXYZD50 != dst.ToXYZD50
	if s.gamutTransform {
		fromXYZD50, ok := dst.ToXYZD50.Invert()
		if !ok {
			fromXYZD50, _ = skcms.SRGBProfile().ToXYZD50.Invert()
		}
		s.srcToDst = skcms.Concat(&fromXYZD50, &src.ToXYZD50)
	}
	if s.linearize && !s.gamutTransform && s.encode && src.TransferFn == dst.TransferFn {
		s.linearize, s.encode = false, false
	}
	for i := range s.linear {
		// The raster pipeline's load_8888 is skcms's: v * (1/255).
		s.linear[i] = skcms.Load8(uint8(i))
		if s.linearize {
			s.linear[i] = applyTransferFunction(&src.TransferFn, s.linear[i])
		}
	}
	return s, true
}

// IsNoop reports whether the steps leave pixels unchanged.
func (s *ColorSpaceXformSteps) IsNoop() bool {
	return !s.linearize && !s.gamutTransform && !s.encode
}

// MixesChannels reports whether an output channel depends on more than
// its own input channel.
func (s *ColorSpaceXformSteps) MixesChannels() bool { return s.gamutTransform }

// mad is the raster pipeline's fused multiply-add f*m + a, as its AVX2 and
// arm64 builds compute it (src/opts/SkRasterPipeline_opts.h).
func mad(f, m, a float32) float32 {
	return float32(math.FMA(float64(f), float64(m), float64(a)))
}

// approxPowf is approx_powf over approx_log2 and approx_pow2
// (src/opts/SkRasterPipeline_opts.h:1611-1646). It is skcms's
// approximation with fused multiply-adds and a rounded, not truncated,
// result.
func approxPowf(x, y float32) float32 {
	if x == 0 || x == 1 {
		return x
	}
	bits := math.Float32bits(x)
	e := float32(float32(bits) * (1.0 / (1 << 23)))
	m := math.Float32frombits(bits&0x007fffff | 0x3f000000)
	log2 := mad(-m, 1.498030302, e-124.225514990) - 1.725879990/(0.3520887068+m)

	p := float32(log2 * y)
	f := p - float32(math.Floor(float64(p)))
	approx := mad(-f, 1.490129070, p+121.274057500)
	approx += 27.728023300 / (4.84252568 - f)
	approx = float32(approx * (1 << 23))
	if !(approx >= 0) {
		approx = 0
	} else if approx > skcms.InfinityBits {
		approx = skcms.InfinityBits
	}
	return math.Float32frombits(uint32(math.RoundToEven(float64(approx))))
}

// applyTransferFunction is the stage SkRasterPipeline::
// appendTransferFunction (src/core/SkRasterPipeline.cpp) picks for
// an sRGBish function — gamma_ for a pure power, else parametric
// (src/opts/SkRasterPipeline_opts.h:3000-3023).
func applyTransferFunction(tf *skcms.TransferFunction, v float32) float32 {
	bits := math.Float32bits(v)
	sign := bits & 0x80000000
	v = math.Float32frombits(bits ^ sign)
	var r float32
	switch {
	case tf.A == 1 && tf.B == 0 && tf.C == 0 && tf.D == 0 && tf.E == 0 && tf.F == 0:
		r = approxPowf(v, tf.G)
	case v <= tf.D:
		r = mad(tf.C, v, tf.F)
	default:
		r = approxPowf(mad(tf.A, v, tf.B), tf.G) + tf.E
	}
	return math.Float32frombits(sign | math.Float32bits(r))
}

// Apply8 converts one non-premultiplied 8-bit color as the raster pipeline
// does from a load to a store (SkColorSpaceXformSteps::apply(
// SkRasterPipeline*), src/core/SkColorSpaceXformSteps.cpp:267-275; the
// load_8888, matrix_3x3 and store_8888 stages are
// src/opts/SkRasterPipeline_opts.h's).
func (s *ColorSpaceXformSteps) Apply8(in [3]uint8) [3]uint8 {
	rgb := [3]float32{s.linear[in[0]], s.linear[in[1]], s.linear[in[2]]}
	if s.gamutTransform {
		m := &s.srcToDst
		r, g, b := rgb[0], rgb[1], rgb[2]
		for i := range rgb {
			rgb[i] = mad(r, m[i][0], mad(g, m[i][1], float32(b*m[i][2])))
		}
	}
	var out [3]uint8
	for i, v := range rgb {
		if s.encode {
			v = applyTransferFunction(&s.dstTFInv, v)
		}
		out[i] = toUnorm8(v)
	}
	return out
}

// toUnorm8 is the raster pipeline's to_unorm(v, 255) (src/opts/
// SkRasterPipeline_opts.h:2269-2275): clamp, then round to nearest.
func toUnorm8(v float32) uint8 {
	v = float32(v * 255)
	if !(v > 0) {
		return 0
	}
	return uint8(math.RoundToEven(float64(min(v, 255))))
}
