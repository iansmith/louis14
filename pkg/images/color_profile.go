package images

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"runtime"
	"sync"

	"louis14/pkg/skia"
	"louis14/pkg/skia/skcms"
)

// Citations in this file are to Chromium
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, to Skia
// d19e557ac3175dc4f9e52d86dd1476c4dfe06a3e (the revision that Chromium
// commit pins), and to the png crate 0.18.1 that Chromium commit vendors
// in third_party/rust/chromium_crates_io/vendor/png-v0_18.
//
// This file converts a decoded image with an embedded color profile to
// sRGB, the color space louis14 paints in. It follows the path a tagged
// image takes through Chrome:
//
//  1. The decoder finds the embedded profile: SkPngRustCodec's
//     CreateColorProfile for PNG (pngColorProfile), JPEGImageDecoder for
//     JPEG (jpegColorProfile).
//  2. ImageDecoder::UpdateSkImageColorSpaceAndTransform picks the
//     SkColorSpace the decoded frame is tagged with and, when the profile
//     is not exactly that color space, a decode-time skcms transform into
//     it (skImageColorSpaceAndTransform).
//  3. Skia converts the tagged frame to the destination color space with
//     SkColorSpaceXformSteps before it is drawn.
//
// Limits, each leaving the image as stored (the behavior before this
// conversion existed):
//   - Profiles with an A2B lookup table, CMYK profiles, and the PQ and HLG
//     transfer functions (skcms.Parse, skia.NewColorSpaceXformSteps).
//   - WebP and other formats louis14 has no decoder for.
//
// Differences in the pixels that are converted:
//   - Chrome converts premultiplied 8-bit pixels and louis14 stores
//     non-premultiplied ones, so a translucent pixel's color is converted
//     from its non-premultiplied value: it can differ from Chrome's by one
//     step after premultiplication.
//   - 16-bit samples are reduced to 8 bits before any conversion, as for an
//     untagged image; Skia's decode-time transform (step 2, when it
//     applies) reads the 16-bit samples.
//   - The conversion runs once on the decoded image, like Chrome's
//     conversion of a decoded image for the raster color space, not on a
//     scaled copy.

// maxICCProfileSize bounds an inflated iCCP profile: a larger one is
// ignored. It is the png crate's default byte limit (Limits::default,
// png-v0_18/src/decoder/mod.rs:81-86), which SkPngRustCodec keeps
// (third_party/skia/rust/png/FFI.rs:583-584). The crate charges other
// chunks to the same budget; here it bounds the profile alone.
const maxICCProfileSize = 64 << 20

// colorProfile is blink::ColorProfile (platform/image-decoders/
// image_decoder.h): the parsed profile embedded in an image.
type colorProfile struct {
	profile *skcms.ICCProfile
}

// colorProfileTransform is blink::ColorProfileTransform (image_decoder.cc:
// 1063-1078): the source and destination of a decode-time skcms transform.
type colorProfileTransform struct {
	srcProfile, dstProfile *skcms.ICCProfile
}

// pngScaled converts a PNG fixed-point value (an integer scaled by 100000)
// as png_u32_into_f32 does (third_party/skia/rust/png/FFI.rs:962-968).
func pngScaled(v uint32) float32 { return float32(0.00001 * float32(v)) }

// pngColorChunks holds the color chunks of a PNG as the png crate hands
// them to SkPngRustCodec: for each kind the first well-formed chunk before
// the image data (png-v0_18/src/decoder/stream.rs: parse_chrm 1439,
// parse_gama 1484, parse_srgb 1509, parse_cicp 1532, parse_iccp 1685; a
// chunk with a format error is skipped, 1150-1161, and so is one whose
// length is not exactly its kind's, 1040-1088).
//
// A cICP chunk with a range flag above 1 or non-zero matrix coefficients
// is an error the crate does not skip (parse_cicp, 1554-1573), so the
// image fails to decode: errInvalidCICP.
type pngColorChunks struct {
	hasCICP              bool
	cicpPrimaries        uint8
	cicpTransfer         uint8
	cicpFullRange        bool
	seenICCP             bool
	icc                  []byte // nil when there is no usable iCCP chunk
	isSRGB               bool
	hasGAMA              bool
	gamma                float32
	hasCHRM              bool
	chrm                 [8]float32 // white, red, green, blue (x, y)
	colorTypeIsGrayscale bool
}

// pngColorChunkLengths is the exact payload length of each fixed-length
// color chunk; a chunk of any other length is skipped.
var pngColorChunkLengths = map[string]int{"cICP": 4, "sRGB": 1, "gAMA": 4, "cHRM": 32}

// errInvalidCICP is the decode failure of a PNG whose cICP chunk the png
// crate rejects outright.
var errInvalidCICP = errors.New("png: invalid cICP chunk")

func readPNGColorChunks(data []byte) (pngColorChunks, error) {
	var c pngColorChunks
	seenPLTE := false
	for typ, payload := range pngChunksBeforeIDAT(data) {
		if n, fixed := pngColorChunkLengths[typ]; fixed && len(payload) != n {
			continue
		}
		switch typ {
		case "IHDR":
			// Color types 0 and 4 are grayscale, without and with alpha.
			c.colorTypeIsGrayscale = len(payload) >= 10 && payload[9]&^4 == 0
		case "PLTE":
			seenPLTE = true
		case "cICP":
			// Only the first chunk counts, and it must precede PLTE.
			if c.hasCICP || seenPLTE {
				continue
			}
			// A 0 or 1 range flag and RGB (0) matrix coefficients.
			if payload[3] > 1 || payload[2] != 0 {
				return c, errInvalidCICP
			}
			c.hasCICP = true
			c.cicpPrimaries, c.cicpTransfer, c.cicpFullRange = payload[0], payload[1], payload[3] == 1
		case "iCCP":
			// Only the first iCCP chunk counts, usable or not.
			if c.seenICCP {
				continue
			}
			c.seenICCP = true
			c.icc = inflateICCP(payload)
		case "sRGB":
			// A rendering intent 0..3.
			if payload[0] <= 3 {
				c.isSRGB = true
			}
		case "gAMA":
			if !c.hasGAMA && binary.BigEndian.Uint32(payload) != 0 {
				c.hasGAMA = true
				c.gamma = pngScaled(binary.BigEndian.Uint32(payload))
			}
		case "cHRM":
			if !c.hasCHRM {
				c.hasCHRM = true
				for i := range c.chrm {
					c.chrm[i] = pngScaled(binary.BigEndian.Uint32(payload[4*i:]))
				}
			}
		}
	}
	return c, nil
}

// inflateICCP returns the profile of an iCCP chunk, or nil: a keyword of 1
// to 80 bytes, a null, the compression method 0, then a zlib stream of at
// most maxICCProfileSize bytes (parse_iccp_raw, png-v0_18/src/decoder/
// stream.rs:1701-1741).
func inflateICCP(payload []byte) []byte {
	keywordLen := bytes.IndexByte(payload, 0)
	if keywordLen < 1 || keywordLen > 80 || len(payload) < keywordLen+2 || payload[keywordLen+1] != 0 {
		return nil
	}
	z, err := zlib.NewReader(bytes.NewReader(payload[keywordLen+2:]))
	if err != nil {
		return nil
	}
	defer z.Close()
	icc, err := io.ReadAll(io.LimitReader(z, maxICCProfileSize+1))
	if err != nil || len(icc) > maxICCProfileSize {
		return nil
	}
	return icc
}

// pngColorProfile returns the color profile of a PNG, or nil when it has
// none that applies. It is CreateColorProfile and the check that follows
// it in CreateEncodedInfo (third_party/skia/src/codec/SkPngRustCodec.cpp:
// 135-250): cICP first, then iCCP, then sRGB, then gAMA with or without
// cHRM.
func pngColorProfile(c *pngColorChunks) *colorProfile {
	// Narrow-range code points are not supported.
	if c.hasCICP && c.cicpFullRange {
		if cs := skia.MakeCICP(c.cicpPrimaries, c.cicpTransfer); cs != nil {
			return &colorProfile{cs.ToProfile()}
		}
	}

	if c.icc != nil {
		profile, err := skcms.Parse(c.icc)
		switch {
		case err == nil:
			// SkPngCodecBase::isCompatibleColorProfileAndType (third_party/
			// skia/src/codec/SkPngCodecBase.cpp:71-89): a gray profile
			// needs a gray image.
			if profile.DataColorSpace == skcms.SignatureGray && !c.colorTypeIsGrayscale {
				return nil
			}
			return &colorProfile{profile}
		case errors.Is(err, skcms.ErrUnsupported):
			return nil
		}
	}

	if c.isSRGB {
		return nil
	}

	// cHRM without gAMA is ignored: there is no gamma to apply it with.
	if !c.hasGAMA {
		return nil
	}
	var toXYZD50 skcms.Matrix3x3
	if c.hasCHRM {
		m, ok := skcms.PrimariesToXYZD50(c.chrm[2], c.chrm[3], c.chrm[4], c.chrm[5], c.chrm[6], c.chrm[7], c.chrm[0], c.chrm[1])
		if !ok {
			return nil
		}
		toXYZD50 = m
	} else {
		// A gamma alone is ignored when it is close to 1/2.2
		// (kPngGammaThreshold, libpng's PNG_GAMMA_THRESHOLD).
		const pngGammaThreshold = 0.05
		if tmp := float32(c.gamma * 2.2); 1-pngGammaThreshold < tmp && tmp < 1+pngGammaThreshold {
			return nil
		}
		toXYZD50 = skia.MakeSRGB().ToXYZD50
	}
	return &colorProfile{skcms.NewProfile(skcms.TransferFunction{G: 1 / c.gamma, A: 1}, toXYZD50)}
}

// jpegICCProfileData assembles the profile carried by a JPEG's APP2
// "ICC_PROFILE" segments, or returns nil. It is read_metadata as
// SkJpegMetadataDecoderImpl::getICCProfileData calls it (third_party/skia/
// src/codec/SkJpegMetadataDecoderImpl.cpp:292-420, 451-459): each segment names its part
// index and the part count; the parts may come in any order, and a
// missing, duplicated or inconsistent part voids the profile.
func jpegICCProfileData(data []byte) []byte {
	const (
		iccMarker  = 0xE2
		iccSig     = "ICC_PROFILE\x00"
		headerSize = len(iccSig) + 2
	)
	var parts [][]byte
	found := 0
	for marker, payload := range jpegSegments(data) {
		if marker != iccMarker || !bytes.HasPrefix(payload, []byte(iccSig)) || len(payload) <= headerSize {
			continue
		}
		partIndex, partCount := int(payload[len(iccSig)]), int(payload[len(iccSig)+1])
		if partCount == 0 || partIndex == 0 || partIndex > partCount {
			return nil
		}
		if parts == nil {
			parts = make([][]byte, partCount)
		}
		if partCount != len(parts) || parts[partIndex-1] != nil {
			return nil
		}
		parts[partIndex-1] = payload[headerSize:]
		if found++; found == len(parts) {
			return bytes.Join(parts, nil)
		}
	}
	return nil
}

// jpegColorProfile returns the color profile of a JPEG decoded as img, or
// nil. A profile whose data color space does not suit the JPEG's is
// dropped (JPEGImageDecoder, platform/image-decoders/jpeg/
// jpeg_image_decoder.cc:473-510):
// a grayscale JPEG takes a gray or RGB profile, a CMYK one a CMYK profile
// (which skcms.Parse does not read), any other an RGB profile.
func jpegColorProfile(data []byte, img image.Image) *colorProfile {
	icc := jpegICCProfileData(data)
	if icc == nil {
		return nil
	}
	profile, err := skcms.Parse(icc)
	if err != nil {
		return nil
	}
	switch img.(type) {
	case *image.CMYK:
		return nil
	case *image.Gray:
		if profile.DataColorSpace != skcms.SignatureGray && profile.DataColorSpace != skcms.SignatureRGB {
			return nil
		}
	default:
		if profile.DataColorSpace != skcms.SignatureRGB {
			return nil
		}
	}
	return &colorProfile{profile}
}

// skImageColorSpaceAndTransform is ImageDecoder::
// UpdateSkImageColorSpaceAndTransform with ColorBehavior::kTag
// (platform/image-decoders/image_decoder.cc:1101-1183). It returns the color space
// the decoded frame is tagged with — the best SkColorSpace approximation
// of the profile — and, when the profile is not approximately that color
// space, the transform into it to apply while decoding. ok is false for a
// color space this port cannot convert (PQ or HLG).
func skImageColorSpaceAndTransform(embedded *colorProfile) (colorSpace *skia.ColorSpace, transform *colorProfileTransform, ok bool) {
	profile := embedded.profile

	// A profile's CICP data is preferred, and its color space is taken as
	// an exact representation of the profile.
	if profile.HasCICP {
		if cs := skia.CICPGetSkColorSpace(profile.CICP, true); cs != nil {
			return cs, nil, cs.HasSRGBishTransferFn()
		}
	}

	cs := skia.Make(profile)
	// A color space Skia does not support is transformed to a supported
	// one while decoding: keep the gamut, take the sRGB transfer function.
	if cs == nil && profile.HasToXYZD50 {
		withSRGB := *profile
		c := skcms.Curve{Parametric: skcms.SRGBTransferFunction}
		withSRGB.TRC, withSRGB.HasTRC = [3]skcms.Curve{c, c, c}, true
		cs = skia.Make(&withSRGB)
	}
	// Without an identifiable gamut, sRGB.
	if cs == nil {
		cs = skia.MakeSRGB()
	}
	if !cs.HasSRGBishTransferFn() {
		return nil, nil, false
	}

	dstProfile := cs.ToProfile()
	if skcms.ApproximatelyEqualProfiles(profile, dstProfile) {
		return cs, nil, true
	}
	return cs, &colorProfileTransform{srcProfile: profile, dstProfile: dstProfile}, true
}

// srgbConversion converts 8-bit non-premultiplied colors of a tagged image
// to sRGB: the decode-time skcms transform when there is one, stored as
// 8-bit like the decoded frame, then Skia's steps from the frame's color
// space to sRGB. It is not changed after newSRGBConversion returns.
type srgbConversion struct {
	transform *skcms.Transform
	steps     *skia.ColorSpaceXformSteps

	// The whole conversion per channel, when no stage mixes channels.
	channels *[3][256]uint8
}

// newSRGBConversion returns nil when the image's pixels are sRGB already
// or cannot be converted.
func newSRGBConversion(embedded *colorProfile) *srgbConversion {
	cs, xform, ok := skImageColorSpaceAndTransform(embedded)
	if !ok {
		return nil
	}
	c := &srgbConversion{}
	if xform != nil {
		// This fails only for what the port does not convert, a PQ or
		// HLG cicp tag, and the image is left as stored. (Blink and Skia
		// only assert skcms_Transform's result: jpeg_image_decoder.cc:
		// 1167-1170, SkCodec::applyColorXform, third_party/skia/src/
		// codec/SkCodec.cpp:884-890.)
		if c.transform, ok = skcms.NewTransform(xform.srcProfile, xform.dstProfile); !ok {
			return nil
		}
	}
	if c.steps, ok = skia.NewColorSpaceXformSteps(cs, skia.MakeSRGB()); !ok {
		return nil
	}
	if c.transform == nil && c.steps.IsNoop() {
		return nil
	}
	if (c.transform == nil || !c.transform.MixesChannels()) && !c.steps.MixesChannels() {
		c.channels = new([3][256]uint8)
		for v := range 256 {
			out := c.convertStages([3]uint8{uint8(v), uint8(v), uint8(v)})
			for ch := range c.channels {
				c.channels[ch][v] = out[ch]
			}
		}
	}
	return c
}

func (c *srgbConversion) convert(rgb [3]uint8) [3]uint8 {
	if c.channels != nil {
		return [3]uint8{c.channels[0][rgb[0]], c.channels[1][rgb[1]], c.channels[2][rgb[2]]}
	}
	return c.convertStages(rgb)
}

// convertStages is convert without the per-channel tables.
func (c *srgbConversion) convertStages(rgb [3]uint8) [3]uint8 {
	if c.transform != nil {
		rgb = c.transform.Apply8(rgb)
	}
	if !c.steps.IsNoop() {
		rgb = c.steps.Apply8(rgb)
	}
	return rgb
}

// colorRun converts colors one after another, remembering the last one:
// images are full of runs. Each goroutine uses its own.
type colorRun struct {
	c       *srgbConversion
	in, out [3]uint8
	has     bool
}

func (r *colorRun) convert(rgb [3]uint8) [3]uint8 {
	if !r.has || rgb != r.in {
		r.in, r.out, r.has = rgb, r.c.convert(rgb), true
	}
	return r.out
}

func (r *colorRun) convertNRGBA(p color.NRGBA) color.NRGBA {
	out := r.convert([3]uint8{p.R, p.G, p.B})
	return color.NRGBA{out[0], out[1], out[2], p.A}
}

// minParallelPixels is the fewest pixels worth a goroutine of their own.
const minParallelPixels = 1 << 14

// parallelRange calls fn over [0, n) split into consecutive ranges, on
// several goroutines when n is at least twice minPerWorker.
func parallelRange(n, minPerWorker int, fn func(lo, hi int)) {
	workers := min(runtime.GOMAXPROCS(0), n/max(minPerWorker, 1))
	if workers <= 1 {
		fn(0, n)
		return
	}
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn(n*w/workers, n*(w+1)/workers)
		}()
	}
	wg.Wait()
}

// convertPix converts the colors of 4-byte pixels in place. The color
// bytes must not be premultiplied.
func (c *srgbConversion) convertPix(pix []uint8) {
	parallelRange(len(pix)/4, minParallelPixels, func(lo, hi int) {
		if t := c.channels; t != nil {
			for i := 4 * lo; i < 4*hi; i += 4 {
				pix[i], pix[i+1], pix[i+2] = t[0][pix[i]], t[1][pix[i+1]], t[2][pix[i+2]]
			}
			return
		}
		run := colorRun{c: c}
		for i := 4 * lo; i < 4*hi; i += 4 {
			out := run.convert([3]uint8(pix[i : i+3]))
			copy(pix[i:i+3], out[:])
		}
	})
}

// apply returns img converted to sRGB. img is a fresh decode, so it is
// converted in place where its pixel format allows; other formats give a
// new 8-bit image.
func (c *srgbConversion) apply(img image.Image) image.Image {
	switch m := img.(type) {
	case *image.NRGBA:
		c.convertPix(m.Pix)
		return m
	case *image.RGBA:
		// Premultiplied, which for an opaque image changes nothing.
		if m.Opaque() {
			c.convertPix(m.Pix)
			return m
		}
	case *image.Paletted:
		run := colorRun{c: c}
		for i, entry := range m.Palette {
			m.Palette[i] = run.convertNRGBA(color.NRGBAModel.Convert(entry).(color.NRGBA))
		}
		return m
	}

	// The 8-bit non-premultiplied color of a pixel, read without boxing
	// for the formats the JPEG and PNG decoders produce most.
	at := func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) }
	switch m := img.(type) {
	case *image.YCbCr:
		at = func(x, y int) color.NRGBA {
			p := m.YCbCrAt(x, y)
			r, g, b := color.YCbCrToRGB(p.Y, p.Cb, p.Cr)
			return color.NRGBA{r, g, b, 0xff}
		}
	case *image.Gray:
		at = func(x, y int) color.NRGBA {
			v := m.GrayAt(x, y).Y
			return color.NRGBA{v, v, v, 0xff}
		}
	}
	b := img.Bounds()
	out := image.NewNRGBA(b)
	parallelRange(b.Dy(), minParallelPixels/max(b.Dx(), 1), func(lo, hi int) {
		run := colorRun{c: c}
		for y := b.Min.Y + lo; y < b.Min.Y+hi; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				out.SetNRGBA(x, y, run.convertNRGBA(at(x, y)))
			}
		}
	})
	// An image that cannot have transparency stays an opaque type: with
	// full alpha the two formats hold the same bytes.
	if o, ok := img.(interface{ Opaque() bool }); ok && o.Opaque() {
		return &image.RGBA{Pix: out.Pix, Stride: out.Stride, Rect: out.Rect}
	}
	return out
}

// convertEmbeddedColorProfile returns img, decoded from data in the named
// format, converted to sRGB when data embeds a color profile that is not
// sRGB. An image without one is returned untouched. It fails where
// Chrome's decoder fails on the color data.
func convertEmbeddedColorProfile(img image.Image, format string, data []byte) (image.Image, error) {
	var profile *colorProfile
	switch format {
	case "png":
		chunks, err := readPNGColorChunks(data)
		if err != nil {
			return nil, err
		}
		profile = pngColorProfile(&chunks)
	case "jpeg":
		profile = jpegColorProfile(data, img)
	}
	if profile == nil {
		return img, nil
	}
	if c := newSRGBConversion(profile); c != nil {
		return c.apply(img), nil
	}
	return img, nil
}
