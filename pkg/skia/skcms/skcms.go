// Package skcms is a port of the part of skcms (Skia's color management
// module, third_party/skia/modules/skcms) that Blink's image decoders use
// to read ICC profiles and convert pixels between matrix/TRC color spaces.
//
// Ported from modules/skcms/skcms.cc and src/Transform_inl.h @ Skia
// d19e557ac3175dc4f9e52d86dd1476c4dfe06a3e, the revision Chromium
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b pins in DEPS. Line numbers in
// this package's comments are skcms.cc's at that revision unless a file is
// named.
//
// Limits of the port (see Parse): profiles that carry an A2B lookup table,
// CMYK profiles, and the PQ and HLG transfer functions are reported as
// ErrUnsupported instead of converted, and a B2A lookup table is not
// validated beyond its type.
//
// Arithmetic is float32 like skcms's, and every product that feeds a sum is
// rounded first (an explicit float32 conversion) so that the compiler does
// not fuse it into a multiply-add on arm64: results are the same on every
// platform, and are those of skcms's baseline (non-FMA) build.
package skcms

import (
	"encoding/binary"
	"errors"
	"math"
)

// TransferFunction is skcms_TransferFunction: for x >= D it is
// (A*x + B)^G + E, below D it is C*x + F.
type TransferFunction struct {
	G, A, B, C, D, E, F float32
}

// Curve is skcms_Curve: a table of TableEntries big-endian 16-bit samples
// when TableEntries is non-zero, else Parametric. (skcms's 8-bit tables
// exist only inside A2B tags, which this port does not read.)
type Curve struct {
	TableEntries uint32
	Table16      []byte
	Parametric   TransferFunction
}

// Matrix3x3 is skcms_Matrix3x3, row-major.
type Matrix3x3 [3][3]float32

// CICP is skcms_CICP, an ICC profile's cicp tag.
type CICP struct {
	ColorPrimaries          uint8
	TransferCharacteristics uint8
	MatrixCoefficients      uint8
	VideoFullRangeFlag      uint8
}

// ICCProfile is the part of skcms_ICCProfile a matrix/TRC profile fills.
type ICCProfile struct {
	DataColorSpace uint32
	PCS            uint32

	HasTRC bool
	TRC    [3]Curve

	HasToXYZD50 bool
	ToXYZD50    Matrix3x3

	HasCICP bool
	CICP    CICP
}

// ICC signatures (skcms_public.h and skcms.cc:351-382).
const (
	SignatureCMYK = 0x434D594B
	SignatureGray = 0x47524159
	SignatureRGB  = 0x52474220
	SignatureLab  = 0x4C616220
	SignatureXYZ  = 0x58595A20

	signatureACSP = 0x61637370
	signatureRTRC = 0x72545243
	signatureGTRC = 0x67545243
	signatureBTRC = 0x62545243
	signatureKTRC = 0x6B545243
	signatureRXYZ = 0x7258595A
	signatureGXYZ = 0x6758595A
	signatureBXYZ = 0x6258595A
	signatureA2B0 = 0x41324230
	signatureB2A0 = 0x42324130
	signatureMFT1 = 0x6d667431
	signatureMFT2 = 0x6d667432
	signatureMBA  = 0x6d424120
	signatureCICP = 0x63696370
	signatureCurv = 0x63757276
	signaturePara = 0x70617261
)

// CICPTransferPQ and CICPTransferHLG are the ITU-T H.273
// TransferCharacteristics codes of the two HDR transfer functions
// (kTransferCicpIdPQ and kTransferCicpIdHLG, skcms.cc:2664-2665).
const (
	CICPTransferPQ  = 16
	CICPTransferHLG = 18
)

// TFType is skcms_TFType.
type TFType int

const (
	TFTypeInvalid TFType = iota
	TFTypeSRGBish
	TFTypePQish
	TFTypeHLGish
	TFTypeHLGinvish
	TFTypePQ
	TFTypeHLG
)

func isFinite(x float32) bool { return x*0 == 0 }

// Type is skcms_TransferFunction_getType (classify, skcms.cc:141-197): a
// negative G marks one of the HDR kinds.
func (tf *TransferFunction) Type() TFType {
	if tf.G < 0 {
		if tf.G < -128 {
			return TFTypeInvalid
		}
		enumG := -int(tf.G)
		if float32(-enumG) != tf.G {
			return TFTypeInvalid
		}
		switch TFType(enumG) {
		case TFTypePQish, TFTypeHLGish, TFTypeHLGinvish:
			return TFType(enumG)
		case TFTypePQ:
			if tf.B != 0 || tf.C != 0 || tf.D != 0 || tf.E != 0 || tf.F != 0 {
				return TFTypeInvalid
			}
			return TFTypePQ
		case TFTypeHLG:
			if tf.D != 0 || tf.E != 0 || tf.F != 0 {
				return TFTypeInvalid
			}
			return TFTypeHLG
		}
		return TFTypeInvalid
	}
	if isFinite(tf.A+tf.B+tf.C+tf.D+tf.E+tf.F+tf.G) &&
		tf.A >= 0 && tf.C >= 0 && tf.D >= 0 && tf.G >= 0 &&
		float32(tf.A*tf.D)+tf.B >= 0 {
		return TFTypeSRGBish
	}
	return TFTypeInvalid
}

// approxLog2 is log2f_ (skcms.cc:50-65) and approx_log2
// (Transform_inl.h:250-262), which are the same arithmetic.
func approxLog2(x float32) float32 {
	bits := int32(math.Float32bits(x))
	e := float32(float32(bits) * (1.0 / (1 << 23)))
	m := math.Float32frombits(uint32(bits&0x007fffff | 0x3f000000))
	return e - 124.225514990 - float32(1.498030302*m) - 1.725879990/(0.3520887068+m)
}

// exp2Bits is the float, not yet converted to an integer, whose bit
// pattern approximates 2^x: the shared core of exp2f_ and approx_exp2.
func exp2Bits(x float32) float32 {
	fract := x - float32(math.Floor(float64(x)))
	return float32((1 << 23) * (x + 121.274057500 - float32(1.490129070*fract) + 27.728023300/(4.84252568-fract)))
}

// InfinityBits is the bit pattern of +Inf, the ceiling of the bits both
// power approximations produce.
const InfinityBits = 0x7f800000

// powf is powf_ (skcms.cc:99-107) over exp2f_ (skcms.cc:71-96): the
// scalar power skcms uses outside its pixel pipeline.
func powf(x, y float32) float32 {
	if x <= 0 {
		return 0
	}
	if x == 1 {
		return 1
	}
	e := float32(approxLog2(x) * y)
	if e > 128 {
		return float32(math.Inf(1))
	} else if e < -127 {
		return 0
	}
	fbits := exp2Bits(e)
	if fbits >= math.MaxInt32 {
		return float32(math.Inf(1))
	} else if !(fbits >= 0) {
		return 0
	}
	return math.Float32frombits(uint32(int32(fbits)))
}

// approxPow is approx_pow (Transform_inl.h:280-283) over approx_exp2
// (Transform_inl.h:269-278): the power of skcms's pixel pipeline. x is
// never negative there (the callers strip the sign).
func approxPow(x, y float32) float32 {
	if x == 0 || x == 1 {
		return x
	}
	fbits := exp2Bits(float32(approxLog2(x) * y))
	// min_(max_(fbits, 0), FInfBits); a NaN, whose conversion C leaves
	// undefined, becomes 0 here.
	if !(fbits >= 0) {
		fbits = 0
	} else if fbits > InfinityBits {
		fbits = InfinityBits
	}
	return math.Float32frombits(uint32(int32(fbits)))
}

// Eval is skcms_TransferFunction_eval (skcms.cc:256-305) for the sRGBish
// kind; the HDR kinds, which this port does not convert, evaluate to 0
// like an invalid function.
func (tf *TransferFunction) Eval(x float32) float32 {
	if tf.Type() != TFTypeSRGBish {
		return 0
	}
	sign := float32(1)
	if x < 0 {
		sign = -1
	}
	x *= sign
	if x < tf.D {
		return sign * (float32(tf.C*x) + tf.F)
	}
	return sign * (powf(float32(tf.A*x)+tf.B, tf.G) + tf.E)
}

// clamp01 is max_(F0, min_(x, F1)) (Transform_inl.h:218-219), which maps
// a NaN to 0.
func clamp01(x float32) float32 {
	if !(x > 0) {
		return 0
	}
	return min(x, 1)
}

func minus1ULP(x float32) float32 {
	return math.Float32frombits(math.Float32bits(x) - 1)
}

// eval is eval_curve (skcms.cc:308-332) and the pipeline's table()
// (Transform_inl.h:610-630): a parametric curve, or a table sampled with
// linear interpolation.
func (c *Curve) eval(x float32) float32 {
	if c.TableEntries == 0 {
		return c.Parametric.Eval(x)
	}
	return c.table(x)
}

func (c *Curve) table(x float32) float32 {
	ix := float32(clamp01(x) * float32(c.TableEntries-1))
	lo := int(ix)
	hi := int(minus1ULP(ix + 1))
	t := ix - float32(lo)
	l := float32(float32(binary.BigEndian.Uint16(c.Table16[2*lo:])) * (1 / 65535.0))
	h := float32(float32(binary.BigEndian.Uint16(c.Table16[2*hi:])) * (1 / 65535.0))
	return l + float32((h-l)*t)
}

// areApproximateInverses is skcms_AreApproximateInverses over
// skcms_MaxRoundtripError (skcms.cc:334-348): the curve followed by invTF
// stays within 1/512 of the identity. It stops at the first sample that
// does not, which decides the same answer as the maximum.
func areApproximateInverses(curve *Curve, invTF *TransferFunction) bool {
	n := max(curve.TableEntries, 256)
	dx := 1 / float32(n-1)
	for i := uint32(0); i < n; i++ {
		x := float32(float32(i) * dx)
		y := curve.eval(x)
		if err := float32(math.Abs(float64(x - invTF.Eval(y)))); err >= 1/512.0 {
			return false
		}
	}
	return true
}

// sameCurve reports whether two curves are the same tag data: profiles
// commonly point all three TRC tags at one curve.
func sameCurve(a, b *Curve) bool {
	if a.TableEntries != b.TableEntries {
		return false
	}
	if a.TableEntries == 0 {
		return a.Parametric == b.Parametric
	}
	return &a.Table16[0] == &b.Table16[0]
}

// TRCsAreApproximateInverse is skcms_TRCs_AreApproximateInverse
// (skcms.cc:1852-1861). A curve that repeats the one before it is not
// measured again.
func TRCsAreApproximateInverse(profile *ICCProfile, invTF *TransferFunction) bool {
	if profile == nil || !profile.HasTRC {
		return false
	}
	for i := range profile.TRC {
		if i > 0 && sameCurve(&profile.TRC[i], &profile.TRC[i-1]) {
			continue
		}
		if !areApproximateInverses(&profile.TRC[i], invTF) {
			return false
		}
	}
	return true
}

// Parse errors. ErrMalformed is a profile skcms_Parse rejects; a decoder
// treats the image as having no profile. ErrUnsupported is a profile
// skcms_Parse may accept and this port cannot read.
var (
	ErrMalformed   = errors.New("skcms: malformed ICC profile")
	ErrUnsupported = errors.New("skcms: unsupported ICC profile")
)

const (
	headerSize    = 132 // header_Layout, with the tag count
	tagEntrySize  = 12  // tag_Layout
	xyzTagSize    = 20  // XYZ_Layout
	curveHeader   = 12  // para_Layout and curv_Layout before their variable part
	cicpTagSize   = 12  // CICP_Layout
	maxTableEntry = 1 << 24
)

func readFixed(b []byte) float32 {
	return float32(float32(int32(binary.BigEndian.Uint32(b))) * (1.0 / 65536.0))
}

// tagData returns the bytes of the first tag with signature sig. Parse has
// already checked every tag entry: each is at least 4 bytes long and ends
// inside the profile.
func tagData(buf []byte, tagCount uint32, sig uint32) ([]byte, bool) {
	for i := uint32(0); i < tagCount; i++ {
		e := buf[headerSize+tagEntrySize*int(i):]
		if binary.BigEndian.Uint32(e) == sig {
			offset, size := binary.BigEndian.Uint32(e[4:]), binary.BigEndian.Uint32(e[8:])
			return buf[offset : uint64(offset)+uint64(size)], true
		}
	}
	return nil, false
}

// readTagXYZ is read_tag_xyz (skcms.cc:486-497).
func readTagXYZ(tag []byte) (x, y, z float32, ok bool) {
	if binary.BigEndian.Uint32(tag) != SignatureXYZ || len(tag) < xyzTagSize {
		return 0, 0, 0, false
	}
	return readFixed(tag[8:]), readFixed(tag[12:]), readFixed(tag[16:]), true
}

// readCurve is read_curve (skcms.cc:707-722) over read_curve_para
// (583-650) and read_curve_curv (662-703). Sizes are computed in 64 bits,
// so a count that wraps skcms's 32-bit sum is rejected one check earlier
// than its table-entry limit rejects it.
func readCurve(tag []byte) (Curve, bool) {
	var curve Curve
	if len(tag) < 4 {
		return curve, false
	}
	switch binary.BigEndian.Uint32(tag) {
	case signaturePara:
		if len(tag) < curveHeader {
			return curve, false
		}
		functionType := binary.BigEndian.Uint16(tag[8:])
		const kGAB, kGABC, kGABCD, kGABCDEF = 1, 2, 3, 4
		if functionType > kGABCDEF {
			return curve, false
		}
		curveBytes := [...]int{4, 12, 16, 20, 28}
		if len(tag) < curveHeader+curveBytes[functionType] {
			return curve, false
		}
		v := tag[curveHeader:]
		p := TransferFunction{A: 1, G: readFixed(v)}
		switch functionType {
		case kGAB:
			p.A, p.B = readFixed(v[4:]), readFixed(v[8:])
			if p.A == 0 {
				return curve, false
			}
			p.D = -p.B / p.A
		case kGABC:
			p.A, p.B, p.E = readFixed(v[4:]), readFixed(v[8:]), readFixed(v[12:])
			if p.A == 0 {
				return curve, false
			}
			p.D = -p.B / p.A
			p.F = p.E
		case kGABCD:
			p.A, p.B, p.C, p.D = readFixed(v[4:]), readFixed(v[8:]), readFixed(v[12:]), readFixed(v[16:])
		case kGABCDEF:
			p.A, p.B, p.C, p.D = readFixed(v[4:]), readFixed(v[8:]), readFixed(v[12:]), readFixed(v[16:])
			p.E, p.F = readFixed(v[20:]), readFixed(v[24:])
		}
		curve.Parametric = p
		return curve, p.Type() == TFTypeSRGBish
	case signatureCurv:
		if len(tag) < curveHeader {
			return curve, false
		}
		valueCount := binary.BigEndian.Uint32(tag[8:])
		if uint64(len(tag)) < curveHeader+uint64(valueCount)*2 {
			return curve, false
		}
		if valueCount < 2 {
			// An empty table is the identity, a single entry a gamma.
			curve.Parametric = TransferFunction{A: 1, G: 1}
			if valueCount == 1 {
				curve.Parametric.G = float32(float32(binary.BigEndian.Uint16(tag[curveHeader:])) * (1.0 / 256.0))
			}
			return curve, true
		}
		if valueCount > maxTableEntry {
			return curve, false
		}
		curve.TableEntries = valueCount
		curve.Table16 = tag[curveHeader : curveHeader+int(valueCount)*2]
		return curve, true
	}
	return curve, false
}

// Parse is skcms_Parse (skcms_ParseWithA2BPriority with the priority
// {0, 1}, skcms.cc:1411-1561) for matrix/TRC profiles. The profile's
// tables alias buf.
//
// It returns ErrMalformed where skcms_Parse returns false. It returns
// ErrUnsupported, without validating it, for a profile with an A2B0 or
// A2B1 tag (skcms converts through that table in preference to the TRC
// and colorant tags) and for a CMYK profile.
//
// A B2A0 or B2A1 table serves only a destination profile, so a profile
// with one still converts as a source. skcms rejects the whole profile
// when the table is malformed (read_b2a, skcms.cc:1333-1349); this port
// checks only the table's type.
func Parse(buf []byte) (*ICCProfile, error) {
	if len(buf) < headerSize {
		return nil, ErrMalformed
	}
	size := binary.BigEndian.Uint32(buf[0:])
	version := binary.BigEndian.Uint32(buf[8:])
	p := &ICCProfile{
		DataColorSpace: binary.BigEndian.Uint32(buf[16:]),
		PCS:            binary.BigEndian.Uint32(buf[20:]),
	}
	signature := binary.BigEndian.Uint32(buf[36:])
	illuminantX, illuminantY, illuminantZ := readFixed(buf[68:]), readFixed(buf[72:]), readFixed(buf[76:])
	tagCount := binary.BigEndian.Uint32(buf[128:])

	// The signature, a size no larger than the buffer and large enough for
	// the tag table, and the major version.
	tagTableSize := uint64(tagCount) * tagEntrySize
	if signature != signatureACSP ||
		uint64(size) > uint64(len(buf)) ||
		uint64(size) < headerSize+tagTableSize ||
		version>>24 > 4 {
		return nil, ErrMalformed
	}
	buf = buf[:size]

	// The illuminant must be D50 white.
	abs := func(x float32) float32 { return float32(math.Abs(float64(x))) }
	if !(abs(illuminantX-0.9642) <= 0.0100) ||
		!(abs(illuminantY-1.0000) <= 0.0100) ||
		!(abs(illuminantZ-0.8249) <= 0.0100) {
		return nil, ErrMalformed
	}

	// Every tag is at least a type signature long and ends in the profile.
	for i := uint32(0); i < tagCount; i++ {
		e := buf[headerSize+tagEntrySize*int(i):]
		tagOffset, tagSize := binary.BigEndian.Uint32(e[4:]), binary.BigEndian.Uint32(e[8:])
		if tagSize < 4 || uint64(tagOffset)+uint64(tagSize) > uint64(size) {
			return nil, ErrMalformed
		}
	}

	if p.PCS != SignatureXYZ && p.PCS != SignatureLab {
		return nil, ErrMalformed
	}

	tag := func(sig uint32) ([]byte, bool) { return tagData(buf, tagCount, sig) }
	if kTRC, ok := tag(signatureKTRC); ok && p.DataColorSpace == SignatureGray {
		curve, ok := readCurve(kTRC)
		if !ok {
			return nil, ErrMalformed
		}
		p.TRC = [3]Curve{curve, curve, curve}
		p.HasTRC = true
		if p.PCS == SignatureXYZ {
			p.ToXYZD50[0][0], p.ToXYZD50[1][1], p.ToXYZD50[2][2] = illuminantX, illuminantY, illuminantZ
			p.HasToXYZD50 = true
		}
	} else {
		rTRC, okR := tag(signatureRTRC)
		gTRC, okG := tag(signatureGTRC)
		bTRC, okB := tag(signatureBTRC)
		if okR && okG && okB {
			for i, t := range [][]byte{rTRC, gTRC, bTRC} {
				if p.TRC[i], ok = readCurve(t); !ok {
					return nil, ErrMalformed
				}
			}
			p.HasTRC = true
		}
		rXYZ, okR := tag(signatureRXYZ)
		gXYZ, okG := tag(signatureGXYZ)
		bXYZ, okB := tag(signatureBXYZ)
		if okR && okG && okB {
			// read_to_XYZD50 (skcms.cc:568-573): one colorant per column.
			for col, t := range [][]byte{rXYZ, gXYZ, bXYZ} {
				x, y, z, ok := readTagXYZ(t)
				if !ok {
					return nil, ErrMalformed
				}
				p.ToXYZD50[0][col], p.ToXYZD50[1][col], p.ToXYZD50[2][col] = x, y, z
			}
			p.HasToXYZD50 = true
		}
	}

	for _, sig := range []uint32{signatureA2B0, signatureA2B0 + 1} {
		if _, ok := tag(sig); ok {
			return nil, ErrUnsupported
		}
	}
	// Only the first B2A tag present is read.
	b2a, ok := tag(signatureB2A0)
	if !ok {
		b2a, ok = tag(signatureB2A0 + 1)
	}
	if ok {
		if typ := binary.BigEndian.Uint32(b2a); typ != signatureMFT1 && typ != signatureMFT2 && typ != signatureMBA {
			return nil, ErrMalformed
		}
	}

	if cicp, ok := tag(signatureCICP); ok {
		// read_cicp (skcms.cc:1367-1379).
		if binary.BigEndian.Uint32(cicp) != signatureCICP || len(cicp) < cicpTagSize {
			return nil, ErrMalformed
		}
		p.CICP = CICP{cicp[8], cicp[9], cicp[10], cicp[11]}
		p.HasCICP = true
	}

	// usable_as_src (skcms.cc:1406-1409), without an A2B table.
	if !p.HasTRC || !p.HasToXYZD50 {
		return nil, ErrMalformed
	}
	if p.DataColorSpace == SignatureCMYK {
		return nil, ErrUnsupported
	}
	return p, nil
}

// SRGBTransferFunction is skcms_sRGB_TransferFunction,
// SRGBInverseTransferFunction skcms_sRGB_Inverse_TransferFunction and
// IdentityTransferFunction skcms_Identity_TransferFunction
// (skcms.cc:1760-1773).
var (
	SRGBTransferFunction        = TransferFunction{G: 2.4, A: float32(1 / 1.055), B: float32(0.055 / 1.055), C: float32(1 / 12.92), D: 0.04045}
	SRGBInverseTransferFunction = TransferFunction{G: 0.416666657, A: 1.137283325, B: -0.0, C: 12.920000076, D: 0.003130805, E: -0.054969788, F: -0.0}
	IdentityTransferFunction    = TransferFunction{G: 1, A: 1}
)

// NewProfile is skcms_Init, skcms_SetTransferFunction and skcms_SetXYZD50
// (skcms_public.h:474-492): an RGB profile with one parametric curve.
func NewProfile(tf TransferFunction, toXYZD50 Matrix3x3) *ICCProfile {
	c := Curve{Parametric: tf}
	return &ICCProfile{
		DataColorSpace: SignatureRGB,
		PCS:            SignatureXYZ,
		HasTRC:         true,
		TRC:            [3]Curve{c, c, c},
		HasToXYZD50:    true,
		ToXYZD50:       toXYZD50,
	}
}

var (
	srgbProfile = NewProfile(SRGBTransferFunction, Matrix3x3{
		{0.436065674, 0.385147095, 0.143066406},
		{0.222488403, 0.716873169, 0.060607910},
		{0.013916016, 0.097076416, 0.714096069},
	})
	xyzD50Profile = NewProfile(IdentityTransferFunction, Matrix3x3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}})
)

// SRGBProfile is skcms_sRGB_profile (skcms.cc:1564-1660): the canonical
// transfer function and XYZD50 gamut matrix. Callers must not modify it.
func SRGBProfile() *ICCProfile { return srgbProfile }

// random252Bytes is skcms_252_random_bytes (skcms.cc:1775-1792).
var random252Bytes = [252]uint8{
	8, 179, 128, 204, 253, 38, 134, 184, 68, 102, 32, 138, 99, 39, 169, 215,
	119, 26, 3, 223, 95, 239, 52, 132, 114, 74, 81, 234, 97, 116, 244, 205, 30,
	154, 173, 12, 51, 159, 122, 153, 61, 226, 236, 178, 229, 55, 181, 220, 191,
	194, 160, 126, 168, 82, 131, 18, 180, 245, 163, 22, 246, 69, 235, 252, 57,
	108, 14, 6, 152, 240, 255, 171, 242, 20, 227, 177, 238, 96, 85, 16, 211,
	70, 200, 149, 155, 146, 127, 145, 100, 151, 109, 19, 165, 208, 195, 164,
	137, 254, 182, 248, 64, 201, 45, 209, 5, 147, 207, 210, 113, 162, 83, 225,
	9, 31, 15, 231, 115, 37, 58, 53, 24, 49, 197, 56, 120, 172, 48, 21, 214,
	129, 111, 11, 50, 187, 196, 34, 60, 103, 71, 144, 47, 203, 77, 80, 232,
	140, 222, 250, 206, 166, 247, 139, 249, 221, 72, 106, 27, 199, 117, 54,
	219, 135, 118, 40, 79, 41, 251, 46, 93, 212, 92, 233, 148, 28, 121, 63,
	123, 158, 105, 59, 29, 42, 143, 23, 0, 107, 176, 87, 104, 183, 156, 193,
	189, 90, 188, 65, 190, 17, 198, 7, 186, 161, 1, 124, 78, 125, 170, 133,
	174, 218, 67, 157, 75, 101, 89, 217, 62, 33, 141, 228, 25, 35, 91, 230, 4,
	2, 13, 73, 86, 167, 237, 84, 243, 44, 185, 66, 130, 110, 150, 142, 216, 88,
	112, 36, 224, 136, 202, 76, 94, 98, 175, 213,
}

// ApproximatelyEqualProfiles is skcms_ApproximatelyEqualProfiles
// (skcms.cc:1794-1850): both profiles map 84 fixed RGB triples to within
// one 8-bit step of the same XYZD50 values. (Its test for byte-identical
// profile structs is here the test for the same pointer; identical values
// pass the comparison anyway.)
func ApproximatelyEqualProfiles(a, b *ICCProfile) bool {
	if a == b {
		return true
	}
	ta, okA := NewTransform(a, xyzD50Profile)
	tb, okB := NewTransform(b, xyzD50Profile)
	if !okA || !okB {
		return false
	}
	for i := 0; i < len(random252Bytes); i += 3 {
		da := ta.Apply8([3]uint8(random252Bytes[i : i+3]))
		db := tb.Apply8([3]uint8(random252Bytes[i : i+3]))
		for c := range da {
			if d := int(da[c]) - int(db[c]); d > 1 || d < -1 {
				return false
			}
		}
	}
	return true
}

// adaptToXYZD50 is skcms_AdaptToXYZD50 (skcms.cc:1879-1918): the Bradford
// adaptation from the white point (wx, wy) to D50.
func adaptToXYZD50(wx, wy float32) (Matrix3x3, bool) {
	if !isZeroToOne(wx) || !isZeroToOne(wy) {
		return Matrix3x3{}, false
	}
	wXYZ := [3]float32{wx / wy, 1, (1 - wx - wy) / wy}
	wXYZD50 := [3]float32{0.96422, 1.0, 0.82521}
	xyzToLMS := Matrix3x3{
		{0.8951, 0.2664, -0.1614},
		{-0.7502, 1.7135, 0.0367},
		{0.0389, -0.0685, 1.0296},
	}
	lmsToXYZ := Matrix3x3{
		{0.9869929, -0.1470543, 0.1599627},
		{0.4323053, 0.5183603, 0.0492912},
		{-0.0085287, 0.0400428, 0.9684867},
	}
	srcCone := mvMul(&xyzToLMS, wXYZ)
	dstCone := mvMul(&xyzToLMS, wXYZD50)
	m := Matrix3x3{
		{dstCone[0] / srcCone[0], 0, 0},
		{0, dstCone[1] / srcCone[1], 0},
		{0, 0, dstCone[2] / srcCone[2]},
	}
	m = Concat(&m, &xyzToLMS)
	return Concat(&lmsToXYZ, &m), true
}

func isZeroToOne(x float32) bool { return 0 <= x && x <= 1 }

func mvMul(m *Matrix3x3, v [3]float32) [3]float32 {
	var dst [3]float32
	for row := range dst {
		dst[row] = float32(m[row][0]*v[0]) + float32(m[row][1]*v[1]) + float32(m[row][2]*v[2])
	}
	return dst
}

// PrimariesToXYZD50 is skcms_PrimariesToXYZD50 (skcms.cc:1920-1962).
func PrimariesToXYZD50(rx, ry, gx, gy, bx, by, wx, wy float32) (Matrix3x3, bool) {
	for _, v := range []float32{rx, ry, gx, gy, bx, by, wx, wy} {
		if !isZeroToOne(v) {
			return Matrix3x3{}, false
		}
	}
	primaries := Matrix3x3{
		{rx, gx, bx},
		{ry, gy, by},
		{1 - rx - ry, 1 - gx - gy, 1 - bx - by},
	}
	primariesInv, ok := primaries.Invert()
	if !ok {
		return Matrix3x3{}, false
	}
	wXYZ := [3]float32{wx / wy, 1, (1 - wx - wy) / wy}
	xyz := mvMul(&primariesInv, wXYZ)
	toXYZ := Matrix3x3{{xyz[0], 0, 0}, {0, xyz[1], 0}, {0, 0, xyz[2]}}
	toXYZ = Concat(&primaries, &toXYZ)
	dxToD50, ok := adaptToXYZD50(wx, wy)
	if !ok {
		return Matrix3x3{}, false
	}
	return Concat(&dxToD50, &toXYZ), true
}

// Invert is skcms_Matrix3x3_invert (skcms.cc:1965-2020), in double
// precision like the original.
func (src *Matrix3x3) Invert() (Matrix3x3, bool) {
	a00, a01, a02 := float64(src[0][0]), float64(src[1][0]), float64(src[2][0])
	a10, a11, a12 := float64(src[0][1]), float64(src[1][1]), float64(src[2][1])
	a20, a21, a22 := float64(src[0][2]), float64(src[1][2]), float64(src[2][2])

	// The float64 conversions keep each product a separate rounding.
	b0 := float64(a00*a11) - float64(a01*a10)
	b1 := float64(a00*a12) - float64(a02*a10)
	b2 := float64(a01*a12) - float64(a02*a11)
	b3, b4, b5 := a20, a21, a22

	determinant := float64(b0*b5) - float64(b1*b4) + float64(b2*b3)
	if determinant == 0 {
		return Matrix3x3{}, false
	}
	invdet := 1.0 / determinant
	if invdet > math.MaxFloat32 || invdet < -math.MaxFloat32 || !isFinite(float32(invdet)) {
		return Matrix3x3{}, false
	}
	b0 *= invdet
	b1 *= invdet
	b2 *= invdet
	b3 *= invdet
	b4 *= invdet
	b5 *= invdet

	var dst Matrix3x3
	dst[0][0] = float32(float64(a11*b5) - float64(a12*b4))
	dst[1][0] = float32(float64(a02*b4) - float64(a01*b5))
	dst[2][0] = float32(b2)
	dst[0][1] = float32(float64(a12*b3) - float64(a10*b5))
	dst[1][1] = float32(float64(a00*b5) - float64(a02*b3))
	dst[2][1] = float32(-b1)
	dst[0][2] = float32(float64(a10*b4) - float64(a11*b3))
	dst[1][2] = float32(float64(a01*b3) - float64(a00*b4))
	dst[2][2] = float32(b0)
	for r := range dst {
		for c := range dst[r] {
			if !isFinite(dst[r][c]) {
				return Matrix3x3{}, false
			}
		}
	}
	return dst, true
}

// Concat is skcms_Matrix3x3_concat (skcms.cc:2022-2031): A·B.
func Concat(a, b *Matrix3x3) Matrix3x3 {
	var m Matrix3x3
	for r := range m {
		for c := range m[r] {
			m[r][c] = float32(a[r][0]*b[0][c]) + float32(a[r][1]*b[1][c]) + float32(a[r][2]*b[2][c])
		}
	}
	return m
}

// Invert is skcms_TransferFunction_invert (skcms.cc:2036-2143) for the
// sRGBish kind; it reports false for the others.
func (src *TransferFunction) Invert() (TransferFunction, bool) {
	if src.Type() != TFTypeSRGBish {
		return TransferFunction{}, false
	}
	var inv TransferFunction

	// The new threshold: y at x = d, from either side. A function whose
	// two pieces do not meet there is discontinuous.
	dL := float32(src.C*src.D) + src.F
	dR := powf(float32(src.A*src.D)+src.B, src.G) + src.E
	if float32(math.Abs(float64(dL-dR))) > 1/512.0 {
		return TransferFunction{}, false
	}
	inv.D = dL

	// With d = 0 the linear section is a point: c, d and f stay zero.
	if inv.D > 0 {
		inv.C = 1.0 / src.C
		inv.F = -src.F / src.C
	}

	k := powf(src.A, -src.G) // (1/a)^g
	inv.G = 1.0 / src.G
	inv.A = k
	inv.B = float32(-k * src.E)
	inv.E = -src.B / src.A

	if inv.A < 0 {
		return TransferFunction{}, false
	}
	// An ad+b gone slightly negative can be rescued.
	if float32(inv.A*inv.D)+inv.B < 0 {
		inv.B = float32(-inv.A * inv.D)
	}
	if inv.Type() != TFTypeSRGBish {
		return TransferFunction{}, false
	}

	// Keep inv(src(1)) == 1 by adjusting e or f of the inverse, whichever
	// segment holds src(1).
	s := src.Eval(1.0)
	if !isFinite(s) {
		return TransferFunction{}, false
	}
	sign := float32(1)
	if s < 0 {
		sign = -1
	}
	s *= sign
	if s < inv.D {
		inv.F = 1.0 - float32(float32(sign*inv.C)*s)
	} else {
		inv.E = 1.0 - float32(sign*powf(float32(inv.A*s)+inv.B, inv.G))
	}
	return inv, inv.Type() == TFTypeSRGBish
}

// curveOp is one channel's stage in a Transform: select_curve_op
// (skcms.cc:2547-2585).
type curveOp struct {
	kind  uint8
	tf    TransferFunction
	curve *Curve
}

const (
	opNone  uint8 = iota
	opGamma       // gamma_r/g/b: |x|^G
	opTF          // tf_r/g/b: the sRGBish function
	opTable       // table_r/g/b
)

// selectCurveOp reports false for the HDR kinds: skcms gives PQish and
// HLGish curves their own stages, which this port lacks.
func selectCurveOp(curve *Curve) (curveOp, bool) {
	if curve.TableEntries != 0 {
		return curveOp{kind: opTable, curve: curve}, true
	}
	tf := curve.Parametric
	// tf_is_gamma (skcms.cc:2537-2540).
	if tf.G > 0 && tf.A == 1 && tf.B == 0 && tf.C == 0 && tf.D == 0 && tf.E == 0 && tf.F == 0 {
		if tf.G != 1 {
			return curveOp{kind: opGamma, tf: tf}, true
		}
		return curveOp{}, true
	}
	switch tf.Type() {
	case TFTypeInvalid:
		return curveOp{}, true
	case TFTypeSRGBish:
		return curveOp{kind: opTF, tf: tf}, true
	}
	return curveOp{}, false
}

// apply runs the stage: apply_gamma and apply_tf (Transform_inl.h:301-319)
// or table (610-630). The sign is peeled off and put back.
func (op *curveOp) apply(x float32) float32 {
	switch op.kind {
	case opNone:
		return x
	case opTable:
		return op.curve.table(x)
	}
	bits := math.Float32bits(x)
	sign := bits & 0x80000000
	x = math.Float32frombits(bits ^ sign)
	var v float32
	if op.kind == opGamma {
		v = approxPow(x, op.tf.G)
	} else if x < op.tf.D {
		v = float32(op.tf.C*x) + op.tf.F
	} else {
		v = approxPow(float32(op.tf.A*x)+op.tf.B, op.tf.G) + op.tf.E
	}
	return math.Float32frombits(sign | math.Float32bits(v))
}

// Transform is the program skcms_Transform (skcms.cc:2755-3139) builds
// between two matrix/TRC profiles, for 8-bit pixels: the load and the
// source curves, one matrix, the inverted destination curves, then a clamp
// to [0, 1] and the store.
type Transform struct {
	// src is the load and the source curve of each channel, for each
	// 8-bit value.
	src       [3][256]float32
	hasMatrix bool
	matrix    Matrix3x3
	dst       [3]curveOp
}

// NewTransform reports false where skcms_Transform returns false, and for
// a profile whose cicp tag names the PQ or HLG transfer function (skcms
// then uses those functions, skcms.cc:2664-2675, 2892-2898).
func NewTransform(src, dst *ICCProfile) (*Transform, bool) {
	t := &Transform{}
	for c := range t.src {
		for v := range t.src[c] {
			t.src[c][v] = Load8(uint8(v))
		}
	}
	// skcms adds no stage between a profile and itself.
	if src == dst {
		return t, true
	}
	for _, p := range []*ICCProfile{src, dst} {
		if p.HasCICP && (p.CICP.TransferCharacteristics == CICPTransferPQ || p.CICP.TransferCharacteristics == CICPTransferHLG) {
			return nil, false
		}
	}

	// prep_for_destination (skcms.cc:2702-2753): an invertible gamut and
	// three invertible parametric curves.
	if !dst.HasToXYZD50 || !dst.HasTRC {
		return nil, false
	}
	dstFromXYZ, ok := dst.ToXYZD50.Invert()
	if !ok {
		return nil, false
	}
	var dstCurves [3]Curve
	for i := range dstCurves {
		if dst.TRC[i].TableEntries != 0 {
			return nil, false
		}
		if dstCurves[i].Parametric, ok = dst.TRC[i].Parametric.Invert(); !ok {
			return nil, false
		}
	}

	if !src.HasTRC || !src.HasToXYZD50 {
		return nil, false
	}
	for c := range t.src {
		if src.TRC[c].TableEntries > maxTableEntry {
			return nil, false
		}
		op, ok := selectCurveOp(&src.TRC[c])
		if !ok {
			return nil, false
		}
		for v := range t.src[c] {
			t.src[c][v] = op.apply(t.src[c][v])
		}
	}
	if dst.ToXYZD50 != src.ToXYZD50 {
		t.hasMatrix = true
		t.matrix = Concat(&dstFromXYZ, &src.ToXYZD50)
	}
	for i := range t.dst {
		if t.dst[i], ok = selectCurveOp(&dstCurves[i]); !ok {
			return nil, false
		}
	}
	return t, true
}

// Load8 is a channel of load_8888 (Transform_inl.h:892-899).
func Load8(v uint8) float32 { return float32(float32(v) * (1 / 255.0)) }

// Apply8 converts one non-premultiplied 8-bit color: load_8888, the
// stages, the clamp (Transform_inl.h:1084-1125) and store_8888
// (1342-1347), whose rounding is to_fixed(v * 255).
func (t *Transform) Apply8(in [3]uint8) [3]uint8 {
	rgb := [3]float32{t.src[0][in[0]], t.src[1][in[1]], t.src[2][in[2]]}
	if t.hasMatrix {
		rgb = mvMul(&t.matrix, rgb)
	}
	var out [3]uint8
	for i, v := range rgb {
		out[i] = uint8(int32(float32(clamp01(t.dst[i].apply(v))*255) + 0.5))
	}
	return out
}

// MixesChannels reports whether an output channel depends on more than
// its own input channel.
func (t *Transform) MixesChannels() bool { return t.hasMatrix }
