package skia

import (
	"os"
	"testing"

	"louis14/pkg/skia/skcms"
)

func TestMakeRGBSnapsToNamedSpaces(t *testing.T) {
	nearSRGB := skcms.SRGBTransferFunction
	nearSRGB.G += 0.0005
	gamut := namedGamutSRGB
	gamut[0][0] += 0.005
	if cs := MakeRGB(nearSRGB, gamut); cs != MakeSRGB() {
		t.Errorf("a space close to sRGB must be the sRGB singleton, got %+v", cs)
	}
	if cs := MakeRGB(nearSRGB, namedGamutDisplayP3); cs.TransferFn != skcms.SRGBTransferFunction || cs == MakeSRGB() {
		t.Errorf("Display P3 must keep its gamut and snap its curve, got %+v", cs)
	}
	if cs := MakeRGB(skcms.TransferFunction{G: 2.2004, A: 1}, namedGamutSRGB); cs.TransferFn != namedTransferFn2Dot2 {
		t.Errorf("a 2.2 gamma must snap, got %+v", cs.TransferFn)
	}
	if cs := MakeRGB(skcms.TransferFunction{G: 1.0004, A: 1}, gamut); cs.ToXYZD50 != namedGamutSRGB {
		t.Errorf("a linear space close to sRGB's gamut must take the sRGB gamut, got %+v", cs)
	}
	if cs := MakeRGB(skcms.TransferFunction{G: 2, A: -1}, namedGamutSRGB); cs != nil {
		t.Errorf("an invalid transfer function has no color space, got %+v", cs)
	}
}

func TestMakeCICP(t *testing.T) {
	if cs := MakeCICP(1, 13); cs != MakeSRGB() {
		t.Errorf("BT.709 primaries with the sRGB curve is sRGB, got %+v", cs)
	}
	if cs := MakeCICP(12, 13); cs == nil || cs.ToXYZD50 != namedGamutDisplayP3 {
		t.Errorf("code 12 is Display P3, got %+v", cs)
	}
	for _, c := range [][2]uint8{{0, 13}, {2, 13}, {3, 13}, {13, 13}, {1, 0}, {1, 2}, {1, 9}, {1, 12}, {1, 19}} {
		if cs := MakeCICP(c[0], c[1]); cs != nil {
			t.Errorf("codes %v have no color space, got %+v", c, cs)
		}
	}
	if cs := CICPGetSkColorSpace(skcms.CICP{ColorPrimaries: 1, TransferCharacteristics: 1, VideoFullRangeFlag: 1}, true); cs != MakeSRGB() {
		t.Errorf("BT.709 read with the sRGB curve is sRGB, got %+v", cs)
	}
	for _, c := range []skcms.CICP{
		{ColorPrimaries: 1, TransferCharacteristics: 13, MatrixCoefficients: 1, VideoFullRangeFlag: 1},
		{ColorPrimaries: 1, TransferCharacteristics: 13},
	} {
		if cs := CICPGetSkColorSpace(c, true); cs != nil {
			t.Errorf("%+v: only full-range RGB has a color space, got %+v", c, cs)
		}
	}
}

// Make keeps a profile's gamut and reads table curves close to sRGB's as
// sRGB; a profile that is approximately sRGB is sRGB itself.
func TestMakeFromProfile(t *testing.T) {
	icc, err := os.ReadFile("../visualtest/testdata/wpt-css3/css-color/support/swapped.icc")
	if err != nil {
		t.Fatal(err)
	}
	p, err := skcms.Parse(icc)
	if err != nil {
		t.Fatal(err)
	}
	cs := Make(p)
	if cs == nil || cs.TransferFn != skcms.SRGBTransferFunction || cs.ToXYZD50 != p.ToXYZD50 || cs == MakeSRGB() {
		t.Fatalf("got %+v", cs)
	}
	if cs := Make(skcms.NewProfile(skcms.SRGBTransferFunction, namedGamutSRGB)); cs != MakeSRGB() {
		t.Errorf("an sRGB profile must be the sRGB singleton, got %+v", cs)
	}
	if cs := Make(skcms.NewProfile(skcms.SRGBTransferFunction, skcms.Matrix3x3{})); cs != nil {
		t.Errorf("a singular gamut has no color space, got %+v", cs)
	}
	perChannel := skcms.NewProfile(skcms.TransferFunction{G: 1.8, A: 1}, namedGamutDisplayP3)
	perChannel.TRC[1].Parametric.G = 2.6
	if cs := Make(perChannel); cs != nil {
		t.Errorf("curves that differ per channel have no color space, got %+v", cs)
	}
}

func TestColorSpaceXformSteps(t *testing.T) {
	convert := func(src *ColorSpace, in [3]uint8) [3]uint8 {
		t.Helper()
		steps, ok := NewColorSpaceXformSteps(src, MakeSRGB())
		if !ok {
			t.Fatalf("no steps from %+v", src)
		}
		return steps.Apply8(in)
	}
	steps, _ := NewColorSpaceXformSteps(MakeSRGB(), MakeSRGB())
	if in := [3]uint8{200, 100, 50}; !steps.IsNoop() || steps.Apply8(in) != in {
		t.Errorf("sRGB to sRGB must be a no-op, got %v for %v", steps.Apply8(in), in)
	}
	// Linear light 128/255 is 188 in sRGB.
	if out := convert(MakeRGB(skcms.IdentityTransferFunction, namedGamutSRGB), [3]uint8{128, 128, 128}); out != [3]uint8{188, 188, 188} {
		t.Errorf("linear gray: got %v", out)
	}
	// Display P3's red is outside sRGB: it clamps to sRGB red.
	if out := convert(MakeRGB(skcms.SRGBTransferFunction, namedGamutDisplayP3), [3]uint8{255, 0, 0}); out != [3]uint8{255, 0, 0} {
		t.Errorf("P3 red: got %v", out)
	}
	// A same-curve gamut change keeps the neutral axis.
	for v := 0; v < 256; v += 5 {
		in := [3]uint8{uint8(v), uint8(v), uint8(v)}
		if out := convert(MakeRGB(skcms.SRGBTransferFunction, namedGamutDisplayP3), in); out != in {
			t.Errorf("P3 gray %v became %v", in, out)
		}
	}
	pq := MakeRGB(namedTransferFnPQ, namedGamutRec2020)
	if _, ok := NewColorSpaceXformSteps(pq, MakeSRGB()); ok {
		t.Error("PQ is not converted by this port")
	}
	// A PQ color space's profile says so in its CICP, as curves cannot.
	want := skcms.CICP{ColorPrimaries: 9, TransferCharacteristics: skcms.CICPTransferPQ, VideoFullRangeFlag: 1}
	if p := pq.ToProfile(); !p.HasCICP || p.CICP != want {
		t.Errorf("PQ profile CICP = %+v (has %v), want %+v", p.CICP, p.HasCICP, want)
	}
}
