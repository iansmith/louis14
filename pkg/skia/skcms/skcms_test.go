package skcms

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"testing"
)

const swappedICCPath = "../../visualtest/testdata/wpt-css3/css-color/support/swapped.icc"

func readSwappedICC(t testing.TB) []byte {
	t.Helper()
	icc, err := os.ReadFile(swappedICCPath)
	if err != nil {
		t.Fatal(err)
	}
	return icc
}

func near(a, b, tol float32) bool { return math.Abs(float64(a-b)) <= float64(tol) }

// css-color's swapped.icc is sRGB with the red and green colorants
// exchanged and one shared 1024-entry curve.
func TestParseMatrixTRCProfile(t *testing.T) {
	p, err := Parse(readSwappedICC(t))
	if err != nil {
		t.Fatal(err)
	}
	if p.DataColorSpace != SignatureRGB || p.PCS != SignatureXYZ || !p.HasTRC || !p.HasToXYZD50 || p.HasCICP {
		t.Fatalf("unexpected profile %+v", p)
	}
	srgb := SRGBProfile().ToXYZD50
	for row := range srgb {
		for col, from := range []int{1, 0, 2} {
			if !near(p.ToXYZD50[row][col], srgb[row][from], 1e-4) {
				t.Errorf("toXYZD50[%d][%d] = %v, want sRGB's column %d (%v)", row, col, p.ToXYZD50[row][col], from, srgb[row][from])
			}
		}
	}
	for i, c := range p.TRC {
		if c.TableEntries != 1024 || len(c.Table16) != 2048 {
			t.Errorf("TRC[%d]: %d entries, %d bytes", i, c.TableEntries, len(c.Table16))
		}
	}
	if !TRCsAreApproximateInverse(p, &SRGBInverseTransferFunction) {
		t.Error("the curves should be approximately sRGB's")
	}
	if ApproximatelyEqualProfiles(p, SRGBProfile()) {
		t.Error("a profile with swapped colorants is not approximately sRGB")
	}
}

// A profile skcms would convert through a lookup table is reported as
// unsupported, not as malformed and not as a matrix profile.
func TestParseReportsLookupTableProfilesUnsupported(t *testing.T) {
	icc := readSwappedICC(t)
	// The entry of the unused "lumi" tag, to rename.
	lumi := bytes.Index(icc[:132+12*binary.BigEndian.Uint32(icc[128:])], []byte("lumi"))
	if lumi < 0 {
		t.Fatal("no lumi tag")
	}
	for _, sig := range []string{"A2B0", "A2B1"} {
		out := append([]byte{}, icc...)
		copy(out[lumi:], sig)
		if _, err := Parse(out); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: got %v, want ErrUnsupported", sig, err)
		}
	}
	// A B2A table does not stop a source profile; one of a type that is
	// not a lookup table is malformed.
	b2a := append([]byte{}, icc...)
	copy(b2a[lumi:], "B2A0")
	if _, err := Parse(b2a); !errors.Is(err, ErrMalformed) {
		t.Errorf("B2A0 of an XYZ type: got %v, want ErrMalformed", err)
	}
	copy(b2a[binary.BigEndian.Uint32(b2a[lumi+4:]):], "mBA ")
	if _, err := Parse(b2a); err != nil {
		t.Errorf("B2A0: got %v", err)
	}
	cmyk := append([]byte{}, icc...)
	copy(cmyk[16:], "CMYK")
	if _, err := Parse(cmyk); !errors.Is(err, ErrUnsupported) {
		t.Errorf("CMYK: got %v, want ErrUnsupported", err)
	}
}

// The inverse of the sRGB transfer function is the constant skcms ships.
func TestTransferFunctionInvert(t *testing.T) {
	inv, ok := SRGBTransferFunction.Invert()
	if !ok {
		t.Fatal("sRGB must invert")
	}
	want := SRGBInverseTransferFunction
	got := [7]float32{inv.G, inv.A, inv.B, inv.C, inv.D, inv.E, inv.F}
	for i, w := range [7]float32{want.G, want.A, want.B, want.C, want.D, want.E, want.F} {
		if !near(got[i], w, 2e-3) {
			t.Errorf("parameter %d = %v, want %v", i, got[i], w)
		}
	}
	for _, tf := range []TransferFunction{
		{G: -5, A: 203},                  // PQ
		{G: 2, A: -1},                    // negative a
		{G: 2, A: 1, C: 1, D: 0.5, F: 1}, // the pieces do not meet at d
		{G: float32(math.NaN()), A: 1},
	} {
		if _, ok := tf.Invert(); ok {
			t.Errorf("%+v must not invert", tf)
		}
	}
}

func TestPrimariesToXYZD50(t *testing.T) {
	m, ok := PrimariesToXYZD50(0.64, 0.33, 0.30, 0.60, 0.15, 0.06, 0.3127, 0.3290)
	if !ok {
		t.Fatal("sRGB primaries must convert")
	}
	srgb := SRGBProfile().ToXYZD50
	for r := range m {
		for c := range m[r] {
			if !near(m[r][c], srgb[r][c], 1e-3) {
				t.Errorf("m[%d][%d] = %v, want %v", r, c, m[r][c], srgb[r][c])
			}
		}
	}
	if _, ok := PrimariesToXYZD50(1.5, 0.33, 0.30, 0.60, 0.15, 0.06, 0.3127, 0.3290); ok {
		t.Error("a chromaticity outside [0, 1] must be rejected")
	}
	if _, ok := PrimariesToXYZD50(0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3127, 0.3290); ok {
		t.Error("coincident primaries must be rejected")
	}
}

// A transform between two descriptions of the same space maps every 8-bit
// value to itself, through the curve, its inverse and the 8-bit store.
func TestTransformRoundTripsEightBitValues(t *testing.T) {
	src := NewProfile(SRGBTransferFunction, SRGBProfile().ToXYZD50)
	tr, ok := NewTransform(src, SRGBProfile())
	if !ok {
		t.Fatal("no transform")
	}
	for v := 0; v < 256; v++ {
		in := [3]uint8{uint8(v), uint8(255 - v), uint8(v / 2)}
		if out := tr.Apply8(in); out != in {
			t.Errorf("%v became %v", in, out)
		}
	}
}

func TestTransformAppliesCurvesAndGamut(t *testing.T) {
	p, err := Parse(readSwappedICC(t))
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := NewTransform(p, SRGBProfile())
	if !ok {
		t.Fatal("no transform")
	}
	if out := tr.Apply8([3]uint8{0x99, 0, 0x33}); out != [3]uint8{0, 0x99, 0x33} {
		t.Errorf("got %v, want red and green exchanged", out)
	}
	// Out-of-range and non-finite values are clamped, never indexed with.
	for _, v := range []float32{-1, 2, float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN())} {
		if c := p.TRC[0].table(v); !(c >= 0 && c <= 1) {
			t.Errorf("table(%v) = %v", v, c)
		}
		if c := clamp01(v); !(c >= 0 && c <= 1) {
			t.Errorf("clamp01(%v) = %v", v, c)
		}
	}
	// A table destination and a singular destination gamut have no inverse.
	if _, ok := NewTransform(SRGBProfile(), p); ok {
		t.Error("a table-curve profile cannot be a destination")
	}
	if _, ok := NewTransform(p, NewProfile(SRGBTransferFunction, Matrix3x3{})); ok {
		t.Error("a singular gamut cannot be a destination")
	}
}

// Whatever Parse accepts must be safe to build a transform from and run.
func FuzzParse(f *testing.F) {
	icc := readSwappedICC(f)
	f.Add(icc)
	f.Add(icc[:500])
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Parse(data)
		if err != nil {
			return
		}
		ApproximatelyEqualProfiles(p, SRGBProfile())
		TRCsAreApproximateInverse(p, &SRGBInverseTransferFunction)
		if tr, ok := NewTransform(p, SRGBProfile()); ok {
			tr.Apply8([3]uint8{0, 128, 255})
		}
	})
}
