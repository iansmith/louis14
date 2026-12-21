package images

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"reflect"
	"testing"

	"louis14/pkg/skia/skcms"
)

// Blink, Skia and png crate behavior named in this file is that of the
// revisions color_profile.go cites (Chromium
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and what it pins).

const cssColorSupport = "../visualtest/testdata/wpt-css3/css-color/support/"

// swappedICC is css-color's v2 matrix/TRC profile: sRGB with the red and
// green colorants exchanged.
func swappedICC(t *testing.T) []byte {
	t.Helper()
	icc, err := os.ReadFile(cssColorSupport + "swapped.icc")
	if err != nil {
		t.Fatalf("reading swapped.icc: %v", err)
	}
	return icc
}

// Colors of the fixtures: red is the tagged images' stored color, green
// what a red-green swapping profile turns it into.
var (
	red   = color.NRGBA{0x99, 0, 0, 0xff}
	green = color.NRGBA{0, 0x99, 0, 0xff}
)

// solidImage returns a size x size image of c.
func solidImage(c color.NRGBA, size int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return img
}

// solidPNG encodes a 4x4 image of c.
func solidPNG(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, solidImage(c, 4)); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// insertAt returns data with parts spliced in at offset off.
func insertAt(data []byte, off int, parts ...[]byte) []byte {
	out := append([]byte{}, data[:off]...)
	for _, p := range parts {
		out = append(out, p...)
	}
	return append(out, data[off:]...)
}

// pngChunk serializes one PNG chunk.
func pngChunk(typ string, payload []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))
	out = append(out, typ...)
	out = append(out, payload...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[4:]))
}

// withPNGChunks inserts chunks after the IHDR chunk of a PNG.
func withPNGChunks(pngData []byte, chunks ...[]byte) []byte {
	return insertAt(pngData, len(pngSignature)+12+13, chunks...)
}

func iccpChunk(icc []byte) []byte {
	var z bytes.Buffer
	w, _ := zlib.NewWriterLevel(&z, zlib.BestSpeed)
	w.Write(icc)
	w.Close()
	return pngChunk("iCCP", append([]byte("p\x00\x00"), z.Bytes()...))
}

func gamaChunk(gamma uint32) []byte {
	return pngChunk("gAMA", binary.BigEndian.AppendUint32(nil, gamma))
}

// chrmChunk takes white, red, green and blue (x, y) pairs scaled by 100000.
func chrmChunk(v [8]uint32) []byte { return pngChunk("cHRM", chrmPayload(v)) }

func chrmPayload(v [8]uint32) []byte {
	var p []byte
	for _, x := range v {
		p = binary.BigEndian.AppendUint32(p, x)
	}
	return p
}

// srgbCHRM is the sRGB white point and primaries; swappedCHRM exchanges the
// red and green primaries.
var (
	srgbCHRM    = [8]uint32{31270, 32900, 64000, 33000, 30000, 60000, 15000, 6000}
	swappedCHRM = [8]uint32{31270, 32900, 30000, 60000, 64000, 33000, 15000, 6000}
)

// decodedPixel decodes data through DecodeImageBytes and returns the
// non-premultiplied 8-bit color that every one of its pixels must have.
func decodedPixel(t *testing.T, data []byte) color.NRGBA {
	t.Helper()
	img, err := DecodeImageBytes(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	b := img.Bounds()
	first := color.NRGBAModel.Convert(img.At(b.Min.X, b.Min.Y)).(color.NRGBA)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA); c != first {
				t.Fatalf("pixel (%d,%d) is %v, pixel (0,0) is %v", x, y, c, first)
			}
		}
	}
	return first
}

func near(a, b color.NRGBA, tol int) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) <= tol && int(y)-int(x) <= tol }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && a.A == b.A
}

// Each tagged image must come out of the decoder converted to sRGB the way
// Chrome shows it (SkPngRustCodec's CreateColorProfile picks the profile,
// ImageDecoder::UpdateSkImageColorSpaceAndTransform and Skia convert it).
func TestTaggedImagesAreConvertedToSRGB(t *testing.T) {
	icc := swappedICC(t)
	gray := color.NRGBA{128, 128, 128, 0xff}
	// 128/255 read as linear light is 188 in sRGB.
	lightGray := color.NRGBA{188, 188, 188, 0xff}

	wptPNG, err := os.ReadFile(cssColorSupport + "swap-990000-iCCP.png")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		data []byte
		want color.NRGBA
		tol  int
	}{
		{"WPT swap-990000-iCCP.png", wptPNG, green, 0},
		{"iCCP", withPNGChunks(solidPNG(t, red), iccpChunk(icc)), green, 0},
		{"iCCP with translucent pixels", withPNGChunks(solidPNG(t, color.NRGBA{0x99, 0, 0, 0x80}), iccpChunk(icc)), color.NRGBA{0, 0x99, 0, 0x80}, 0},
		{"iCCP wins over sRGB", withPNGChunks(solidPNG(t, red), pngChunk("sRGB", []byte{0}), iccpChunk(icc)), green, 0},
		{"gAMA 1.0 alone", withPNGChunks(solidPNG(t, gray), gamaChunk(100000)), lightGray, 0},
		// (153/255)^2.2 in linear light is 154 in sRGB.
		{"cHRM with gAMA", withPNGChunks(solidPNG(t, red), chrmChunk(swappedCHRM), gamaChunk(45455)), color.NRGBA{0, 154, 0, 0xff}, 1},
		// A chunk of the wrong length is skipped, so the next kind applies.
		{"sRGB of the wrong length gives way to gAMA", withPNGChunks(solidPNG(t, gray), pngChunk("sRGB", []byte{0, 0}), gamaChunk(100000)), lightGray, 0},
		{"gAMA of the wrong length gives way to the next", withPNGChunks(solidPNG(t, gray), pngChunk("gAMA", []byte{0, 0, 0xb1, 0x8f, 0}), gamaChunk(100000)), lightGray, 0},
		{"cICP linear Rec.709", withPNGChunks(solidPNG(t, gray), pngChunk("cICP", []byte{1, 8, 0, 1})), lightGray, 0},
		{"cICP wins over iCCP", withPNGChunks(solidPNG(t, gray), iccpChunk(icc), pngChunk("cICP", []byte{1, 8, 0, 1})), lightGray, 0},
		{"unusable cICP falls back to iCCP", withPNGChunks(solidPNG(t, red), pngChunk("cICP", []byte{1, 8, 0, 0}), iccpChunk(icc)), green, 0},
		// skcms_Parse does not invert the colorants, and a transform to sRGB
		// needs only the destination's inverse: with all three colorants
		// set to sRGB's blue, every channel lands in blue.
		{"singular colorants still convert", withPNGChunks(solidPNG(t, red), iccpChunk(aliasTag(t, aliasTag(t, icc, "gXYZ", "bXYZ"), "rXYZ", "bXYZ"))), color.NRGBA{0, 0, 0x99, 0xff}, 1},
		{"unparsable iCCP falls back to gAMA", withPNGChunks(solidPNG(t, gray), iccpChunk(icc[:200]), gamaChunk(100000)), lightGray, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := decodedPixel(t, tc.data); !near(got, tc.want, tc.tol) {
				t.Errorf("got %v, want %v (±%d)", got, tc.want, tc.tol)
			}
		})
	}
}

// grayICC is a minimal gray profile: a kTRC curve of the given gamma
// (8.8 fixed point) and the D50 illuminant.
func grayICC(gamma uint16) []byte {
	icc := make([]byte, 132+12+14)
	binary.BigEndian.PutUint32(icc[0:], uint32(len(icc)))
	binary.BigEndian.PutUint32(icc[8:], 0x02000000)
	copy(icc[12:], "mntrGRAYXYZ ")
	copy(icc[36:], "acsp")
	for i, v := range []uint32{0xf6d6, 0x10000, 0xd32d} {
		binary.BigEndian.PutUint32(icc[68+4*i:], v)
	}
	binary.BigEndian.PutUint32(icc[128:], 1)
	copy(icc[132:], "kTRC")
	binary.BigEndian.PutUint32(icc[136:], 144)
	binary.BigEndian.PutUint32(icc[140:], 14)
	copy(icc[144:], "curv")
	binary.BigEndian.PutUint32(icc[152:], 1)
	binary.BigEndian.PutUint16(icc[156:], gamma)
	return icc
}

// A gray profile applies to a grayscale image only (SkPngCodecBase::
// isCompatibleColorProfileAndType, JPEGImageDecoder).
func TestGrayProfiles(t *testing.T) {
	linear := grayICC(0x0100)
	gray := image.NewGray(image.Rect(0, 0, 4, 4))
	draw.Draw(gray, gray.Bounds(), image.NewUniform(color.Gray{128}), image.Point{}, draw.Src)
	var grayPNG, grayJPEG bytes.Buffer
	if err := png.Encode(&grayPNG, gray); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&grayJPEG, gray, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	// 128/255 read as linear light is 188 in sRGB; the gray profile's
	// gamut is the D50 white point, neutral to within a step.
	want := color.NRGBA{188, 188, 188, 0xff}
	if got := decodedPixel(t, withPNGChunks(grayPNG.Bytes(), iccpChunk(linear))); !near(got, want, 1) {
		t.Errorf("gray PNG: got %v, want %v", got, want)
	}
	if got := decodedPixel(t, withJPEGSegments(grayJPEG.Bytes(), iccAPP2(1, 1, linear))); !near(got, want, 1) {
		t.Errorf("gray JPEG: got %v, want %v", got, want)
	}
	t.Run("on an RGB PNG", func(t *testing.T) {
		requireUnconverted(t, withPNGChunks(solidPNG(t, red), iccpChunk(linear)))
	})
	t.Run("on a color JPEG", func(t *testing.T) {
		requireUnconverted(t, withJPEGSegments(solidJPEG(t, red), iccAPP2(1, 1, linear)))
	})
}

// Every pixel format the decoders produce converts: palettes, 16-bit
// samples, gray with alpha.
func TestTaggedImageFormats(t *testing.T) {
	gamma1 := gamaChunk(100000)
	for name, img := range map[string]image.Image{
		"paletted": &image.Paletted{Pix: make([]uint8, 16), Stride: 4, Rect: image.Rect(0, 0, 4, 4), Palette: color.Palette{color.NRGBA{128, 128, 128, 0xff}}},
		"gray":     &image.Gray{Pix: bytes.Repeat([]byte{128}, 16), Stride: 4, Rect: image.Rect(0, 0, 4, 4)},
		"gray16":   &image.Gray16{Pix: bytes.Repeat([]byte{128, 128}, 16), Stride: 8, Rect: image.Rect(0, 0, 4, 4)},
		"rgba64":   &image.RGBA64{Pix: bytes.Repeat([]byte{128, 128, 128, 128, 128, 128, 0xff, 0xff}, 16), Stride: 32, Rect: image.Rect(0, 0, 4, 4)},
		"nrgba64":  &image.NRGBA64{Pix: bytes.Repeat([]byte{128, 128, 128, 128, 128, 128, 0x80, 0x80}, 16), Stride: 32, Rect: image.Rect(0, 0, 4, 4)},
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				t.Fatal(err)
			}
			alpha := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA).A
			want := color.NRGBA{188, 188, 188, alpha}
			if got := decodedPixel(t, withPNGChunks(buf.Bytes(), gamma1)); got != want {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

// A linear image whose gamut is close to sRGB's is linear sRGB exactly
// (SkColorSpace::MakeRGB): no gamut matrix runs, so grays stay neutral.
func TestLinearNearSRGBGamutKeepsGraysNeutral(t *testing.T) {
	for v := 1; v < 256; v += 2 {
		c := color.NRGBA{uint8(v), uint8(v), uint8(v), 0xff}
		got := decodedPixel(t, withPNGChunks(solidPNG(t, c), chrmChunk(srgbCHRM), gamaChunk(100000)))
		if got.R != got.G || got.G != got.B {
			t.Fatalf("gray %d became %v", v, got)
		}
	}
}

// solidJPEG encodes an 8x8 image of c at full quality.
func solidJPEG(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, solidImage(c, 8), &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// iccAPP2 is one APP2 ICC_PROFILE segment carrying part index of count.
func iccAPP2(index, count byte, part []byte) []byte {
	payload := append([]byte("ICC_PROFILE\x00"), index, count)
	payload = append(payload, part...)
	seg := []byte{0xFF, 0xE2}
	seg = binary.BigEndian.AppendUint16(seg, uint16(len(payload)+2))
	return append(seg, payload...)
}

// withJPEGSegments inserts segments after the SOI marker.
func withJPEGSegments(jpegData []byte, segs ...[]byte) []byte {
	return insertAt(jpegData, 2, segs...)
}

// A JPEG's profile comes from its APP2 ICC_PROFILE segments, in any order
// (SkJpegMetadataDecoderImpl's read_metadata).
func TestTaggedJPEGIsConvertedToSRGB(t *testing.T) {
	icc := swappedICC(t)
	base := solidJPEG(t, red)
	half := len(icc) / 2
	for name, data := range map[string][]byte{
		"one segment":           withJPEGSegments(base, iccAPP2(1, 1, icc)),
		"two segments reversed": withJPEGSegments(base, iccAPP2(2, 2, icc[half:]), iccAPP2(1, 2, icc[:half])),
		// A marker without a length (RST0) and a fill byte.
		"after a standalone marker": withJPEGSegments(base, []byte{0xFF, 0xD0, 0xFF}, iccAPP2(1, 1, icc)),
	} {
		t.Run(name, func(t *testing.T) {
			// JPEG is lossy: allow the codec's own error on a flat color.
			if got := decodedPixel(t, data); !near(got, green, 3) {
				t.Errorf("got %v, want about %v", got, green)
			}
		})
	}
}

// plainDecode is the decode without any color management.
func plainDecode(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("plain decode: %v", err)
	}
	return img
}

func requireUnconverted(t *testing.T, data []byte) {
	t.Helper()
	got, err := DecodeImageBytes(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if want := plainDecode(t, data); !reflect.DeepEqual(got, want) {
		t.Errorf("image was changed: got %v, plain decode %v", got.At(0, 0), want.At(0, 0))
	}
}

// Images that are untagged, tagged sRGB, or tagged with information Chrome
// does not use must decode byte-identical to the plain decode.
func TestUntaggedAndSRGBImagesAreUnchanged(t *testing.T) {
	icc := swappedICC(t)
	for _, name := range []string{"009900.png", "009900-sRGB.png"} {
		data, err := os.ReadFile(cssColorSupport + name)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) { requireUnconverted(t, data) })
	}
	base := solidPNG(t, red)
	jpg := solidJPEG(t, red)
	for name, data := range map[string][]byte{
		"untagged PNG":                 base,
		"untagged JPEG":                jpg,
		"sRGB chunk":                   withPNGChunks(base, pngChunk("sRGB", []byte{0})),
		"sRGB wins over gAMA and cHRM": withPNGChunks(base, pngChunk("sRGB", []byte{0}), gamaChunk(100000), chrmChunk(swappedCHRM)),
		"neutral gAMA 45455":           withPNGChunks(base, gamaChunk(45455)),
		"neutral gAMA 45000":           withPNGChunks(base, gamaChunk(45000)),
		"gAMA zero":                    withPNGChunks(base, gamaChunk(0)),
		"gAMA of the wrong length":     withPNGChunks(base, pngChunk("gAMA", []byte{0, 1, 0x86, 0xa0, 0})),
		"cHRM of the wrong length":     withPNGChunks(base, pngChunk("cHRM", append(chrmPayload(swappedCHRM), 0)), gamaChunk(45455)),
		"cHRM without gAMA":            withPNGChunks(base, chrmChunk(swappedCHRM)),
		"cICP sRGB":                    withPNGChunks(base, pngChunk("cICP", []byte{1, 13, 0, 1})),
		"cICP PQ (not converted)":      withPNGChunks(base, pngChunk("cICP", []byte{9, 16, 0, 1})),
		"cICP HLG (not converted)":     withPNGChunks(base, pngChunk("cICP", []byte{9, 18, 0, 1})),
		// A limit of the port: the PQ function of a profile's cicp tag.
		"ICC with a narrow-range PQ cicp tag": withPNGChunks(base, iccpChunk(retagged(t, swappedICC(t), "lumi", "cicp", 'c', 'i', 'c', 'p', 0, 0, 0, 0, 9, 16, 0, 0))),
		"cICP narrow range":                   withPNGChunks(base, pngChunk("cICP", []byte{1, 8, 0, 0})),
		"cICP unknown primaries":              withPNGChunks(base, pngChunk("cICP", []byte{3, 8, 0, 1})),
		"cICP of the wrong length":            withPNGChunks(base, pngChunk("cICP", []byte{1, 8, 0})),
		"iCCP after IDAT":                     insertAt(base, len(base)-12, iccpChunk(icc)),
		"JPEG profile part out of range":      withJPEGSegments(jpg, iccAPP2(3, 2, icc)),
		"JPEG profile part count zero":        withJPEGSegments(jpg, iccAPP2(0, 0, icc)),
		"JPEG profile part missing":           withJPEGSegments(jpg, iccAPP2(1, 2, icc[:len(icc)/2])),
		"JPEG profile part duplicated":        withJPEGSegments(jpg, iccAPP2(1, 2, icc), iccAPP2(1, 2, icc)),
		"JPEG profile counts conflict":        withJPEGSegments(jpg, iccAPP2(1, 2, icc[:9]), iccAPP2(2, 3, icc[9:])),
	} {
		t.Run(name, func(t *testing.T) { requireUnconverted(t, data) })
	}
}

// The png crate does not skip a cICP chunk with matrix coefficients or a
// range flag above 1 (parse_cicp), so Chrome shows a broken image.
func TestInvalidCICPFailsDecode(t *testing.T) {
	base := solidPNG(t, red)
	for name, payload := range map[string][]byte{
		"matrix coefficients": {1, 8, 1, 1},
		"range flag above 1":  {1, 8, 0, 2},
	} {
		if _, err := DecodeImageBytes(withPNGChunks(base, pngChunk("cICP", payload))); err == nil {
			t.Errorf("%s: the image decoded", name)
		}
	}
	// A second cICP chunk is skipped before it is read.
	requireUnconverted(t, withPNGChunks(base, pngChunk("cICP", []byte{1, 13, 0, 1}), pngChunk("cICP", []byte{1, 8, 1, 1})))
}

// A profile's B2A table serves only a destination, so the profile still
// converts through its curves and colorants (skcms usable_as_src).
func TestProfileWithB2ATableIsConverted(t *testing.T) {
	icc := retagged(t, swappedICC(t), "lumi", "B2A0", []byte("mft2")...)
	if got := decodedPixel(t, withPNGChunks(solidPNG(t, red), iccpChunk(icc))); got != green {
		t.Errorf("got %v, want %v", got, green)
	}
}

// retagged returns the profile with tag sig renamed to newSig and the
// start of its data replaced.
func retagged(t *testing.T, icc []byte, sig, newSig string, data ...byte) []byte {
	offset, _ := tagRange(t, icc, sig)
	out := patched(icc, int(offset), data...)
	copy(out[tagEntry(t, out, sig):], newSig)
	return out
}

// An image large enough to be converted on several goroutines comes out
// as each of its pixels converted alone.
func TestLargeImageConvertsEveryPixel(t *testing.T) {
	const w, h = 4 * minParallelPixels / 64, 64
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range m.Pix {
		m.Pix[i] = uint8(i * 2654435761 >> 13)
	}
	var pngData, jpegData bytes.Buffer
	if err := png.Encode(&pngData, m); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegData, m, nil); err != nil {
		t.Fatal(err)
	}
	icc := swappedICC(t)
	profile, err := skcms.Parse(icc)
	if err != nil {
		t.Fatal(err)
	}
	c := newSRGBConversion(&colorProfile{profile})
	for name, data := range map[string][]byte{
		"png":  withPNGChunks(pngData.Bytes(), iccpChunk(icc)),
		"jpeg": withJPEGSegments(jpegData.Bytes(), iccAPP2(1, 1, icc)),
	} {
		got, err := DecodeImageBytes(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		plain := plainDecode(t, data)
		run := colorRun{c: c}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				want := run.convertNRGBA(color.NRGBAModel.Convert(plain.At(x, y)).(color.NRGBA))
				if g := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA); g != want {
					t.Fatalf("%s (%d,%d): got %v, want %v", name, x, y, g, want)
				}
			}
		}
	}
}

// tagEntry returns the offset of sig's entry in the profile's tag table.
func tagEntry(t *testing.T, icc []byte, sig string) int {
	t.Helper()
	n := int(binary.BigEndian.Uint32(icc[128:132]))
	for i := 0; i < n; i++ {
		if e := 132 + 12*i; string(icc[e:e+4]) == sig {
			return e
		}
	}
	t.Fatalf("no %s tag", sig)
	return 0
}

// tagRange returns the offset and size of the profile's tag sig.
func tagRange(t *testing.T, icc []byte, sig string) (offset, size uint32) {
	e := tagEntry(t, icc, sig)
	return binary.BigEndian.Uint32(icc[e+4:]), binary.BigEndian.Uint32(icc[e+8:])
}

// putTag returns the profile with the offset and size of tag sig replaced.
func putTag(t *testing.T, icc []byte, sig string, offset, size uint32) []byte {
	out := append([]byte{}, icc...)
	e := tagEntry(t, out, sig)
	binary.BigEndian.PutUint32(out[e+4:], offset)
	binary.BigEndian.PutUint32(out[e+8:], size)
	return out
}

// aliasTag returns the profile with tag sig pointing at the data of tag to.
func aliasTag(t *testing.T, icc []byte, sig, to string) []byte {
	offset, size := tagRange(t, icc, to)
	return putTag(t, icc, sig, offset, size)
}

func patched(icc []byte, at int, b ...byte) []byte {
	out := append([]byte{}, icc...)
	copy(out[at:], b)
	return out
}

// A profile skcms_Parse rejects is ignored: the image decodes as if it had
// none. Profile bytes are untrusted, so every size and offset is bounded.
func TestMalformedProfilesAreIgnored(t *testing.T) {
	icc := swappedICC(t)
	base := solidPNG(t, red)
	// rTRC, gTRC and bTRC share one curv tag.
	trcOffset, _ := tagRange(t, icc, "rTRC")
	trc := int(trcOffset)
	xyz, xyzSize := tagRange(t, icc, "rXYZ")
	oneMoreEntry := binary.BigEndian.AppendUint32(nil, binary.BigEndian.Uint32(icc[trc+8:])+1)
	cases := map[string][]byte{
		"empty":                        {},
		"shorter than the header":      icc[:131],
		"header only":                  icc[:132],
		"truncated in the tag table":   icc[:200],
		"truncated in the curve":       icc[:1000],
		"size field beyond the data":   patched(icc, 0, 0xff, 0xff, 0xff, 0xff),
		"size field below the tags":    patched(icc, 0, 0, 0, 0, 133),
		"wrong signature":              patched(icc, 36, 'x'),
		"major version 5":              patched(icc, 8, 5),
		"illuminant not D50":           patched(icc, 68, 0, 2),
		"PCS neither XYZ nor Lab":      patched(icc, 20, 'R', 'G', 'B', ' '),
		"tag count huge":               patched(icc, 128, 0xff, 0xff, 0xff, 0xff),
		"tag offset beyond the data":   putTag(t, icc, "rXYZ", 0xfffffff0, 20),
		"tag offset plus size wraps":   putTag(t, icc, "rXYZ", 0xffffffff, 0xffffffff),
		"tag smaller than a type":      putTag(t, icc, "rXYZ", xyz, 3),
		"XYZ tag too small":            putTag(t, icc, "rXYZ", xyz, xyzSize-4),
		"XYZ tag of the wrong type":    aliasTag(t, icc, "rXYZ", "rTRC"),
		"curve tag of the wrong type":  aliasTag(t, icc, "gTRC", "rXYZ"),
		"curve count beyond the tag":   patched(icc, trc+8, oneMoreEntry...),
		"curve count overflowing":      patched(icc, trc+8, 0xff, 0xff, 0xff, 0xff),
		"curve count 2^31":             patched(icc, trc+8, 0x80, 0, 0, 0),
		"parametric curve truncated":   putTag(t, patched(icc, trc, 'p', 'a', 'r', 'a', 0, 0, 0, 0, 0, 4), "rTRC", trcOffset, 20),
		"parametric curve bad type":    patched(icc, trc, 'p', 'a', 'r', 'a', 0, 0, 0, 0, 0, 5),
		"parametric curve with a zero": patched(icc, trc, 'p', 'a', 'r', 'a', 0, 0, 0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0),
		"no blue colorant":             patched(icc, tagEntry(t, icc, "bXYZ"), 'x'),
	}
	for name, profile := range cases {
		t.Run(name, func(t *testing.T) {
			requireUnconverted(t, withPNGChunks(base, iccpChunk(profile)))
		})
	}
	t.Run("iCCP that is not zlib", func(t *testing.T) {
		requireUnconverted(t, withPNGChunks(base, pngChunk("iCCP", []byte("p\x00\x00not zlib"))))
	})
	t.Run("iCCP without a name terminator", func(t *testing.T) {
		requireUnconverted(t, withPNGChunks(base, pngChunk("iCCP", []byte("name"))))
	})
	t.Run("iCCP with an unknown compression method", func(t *testing.T) {
		c := iccpChunk(icc)
		payload := append([]byte{}, c[8:len(c)-4]...)
		payload[2] = 1
		requireUnconverted(t, withPNGChunks(base, pngChunk("iCCP", payload)))
	})
	// skcms reads only the bytes the header's size field covers, so the
	// profile itself is usable: only the bound on its inflated size rejects it.
	t.Run("iCCP inflating beyond the bound", func(t *testing.T) {
		requireUnconverted(t, withPNGChunks(base, iccpChunk(append(append([]byte{}, icc...), make([]byte, maxICCProfileSize)...))))
	})
}

// No single corrupted byte of a profile may make the decoder panic or fail.
func TestCorruptedProfileBytesNeverPanic(t *testing.T) {
	icc := swappedICC(t)
	base := solidPNG(t, red)
	// The header, the tag table and the start of the first tags, then every
	// 37th byte of the rest.
	for i := 0; i < len(icc); i++ {
		if i >= 520 && i%37 != 0 {
			continue
		}
		for _, v := range []byte{0x00, 0x7f, 0x80, 0xff} {
			if _, err := DecodeImageBytes(withPNGChunks(base, iccpChunk(patched(icc, i, v)))); err != nil {
				t.Fatalf("byte %d = %#x: %v", i, v, err)
			}
		}
	}
}
