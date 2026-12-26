package graphics

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"louis14/pkg/geometry"
)

// ImagePattern mirrors Blink's ImagePattern
// (platform/graphics/image_pattern.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159): a tile image and the
// axes it repeats on. The tile is a copy taken when the pattern is made, so
// later changes to the source do not show, as PaintImageForCurrentFrame gives
// Blink a snapshot (ImagePattern::ImagePattern, image_pattern.cc:23).
//
// At a9f50e522efa9005e6ec765a9a785c74f5c2c86b the constructor
// (image_pattern.cc:19) has no RespectImageOrientationEnum and never orients
// the tile. The Chrome 159 form is the one ported: the caller hands in the
// image already oriented, by the rule drawImage uses.
type ImagePattern struct {
	// tile holds premultiplied 8-bit pixels, the form Skia samples; nil for
	// an image without pixels.
	tile       *image.RGBA
	repeatMode RepeatMode
}

// CreateImagePattern mirrors Pattern::CreateImagePattern
// (platform/graphics/pattern.cc:39 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func CreateImagePattern(tileImage image.Image, repeatMode RepeatMode) *ImagePattern {
	p := &ImagePattern{repeatMode: repeatMode}
	if tileImage == nil || tileImage.Bounds().Empty() {
		return p
	}
	b := tileImage.Bounds()
	p.tile = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	if src, ok := tileImage.(*image.NRGBA); ok {
		// Premultiply as Skia does (SkPremultiplyARGBInline: each channel
		// times alpha over 255, rounded).
		for y := range b.Dy() {
			s := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):]
			d := p.tile.Pix[p.tile.PixOffset(0, y):]
			for i := 0; i < 4*b.Dx(); i += 4 {
				a := uint32(s[i+3])
				d[i] = uint8((uint32(s[i])*a + 127) / 255)
				d[i+1] = uint8((uint32(s[i+1])*a + 127) / 255)
				d[i+2] = uint8((uint32(s[i+2])*a + 127) / 255)
				d[i+3] = s[i+3]
			}
		}
		return p
	}
	draw.Draw(p.tile, p.tile.Bounds(), tileImage, b.Min, draw.Src)
	return p
}

// hlineStackBuffer is HLINE_STACK_BUFFER (src/core/SkScan_Antihair.cpp:29 @
// skia 0426edc17189413179d678b2cb18ba27d97a364b): the longest run of
// partly covered pixels the scan converter hands the blitter at once.
const hlineStackBuffer = 100

// FillRectPattern fills r with the pattern under localMatrix, the pattern's
// transform (CanvasStyle::ApplyToFlags,
// modules/canvas/canvas2d/canvas_style.cc:127 @
// feb46ee808abee961e9321277b70b55697d3f8ad, which hands
// Pattern::ApplyToFlags the transform as an SkMatrix, and
// ImagePattern::CreateShader, image_pattern.cc:38).
//
// The colours come from the port of Skia's image shader, asked span by span
// as Skia's anti-aliased rect fill asks (antifilldot8 and do_scanline,
// src/core/SkScan_Antihair.cpp:657 and :631 @ skia
// 0426edc17189413179d678b2cb18ba27d97a364b): a partly covered edge column is
// a span of one pixel, the columns between them one span, cut every
// hlineStackBuffer pixels in a partly covered row. Coverage and blending are
// the canvas bitmap's own, FillRect's (pixelSpan, overlap, blendSourceOver).
func FillRectPattern(dst *image.NRGBA, r geometry.RectF, p *ImagePattern, localMatrix geometry.AffineTransform) {
	if p.tile == nil {
		// ImagePattern::CreateShader: a transparent colour.
		return
	}
	shader := newSkImageShader(p.tile, p.repeatMode.IsRepeatX(), p.repeatMode.IsRepeatY(), skMatrixFromAffine(localMatrix))
	if shader == nil {
		return
	}
	x0, y0, x1, y1 := pixelSpan(dst.Bounds(), r)
	if x0 >= x1 {
		return
	}
	colors := make([]color.RGBA, x1-x0)
	coverX := make([]float64, x1-x0)
	for x := x0; x < x1; x++ {
		coverX[x-x0] = overlap(float64(x), r.X(), r.Right())
	}
	// The whole columns, between the partly covered edge columns.
	inner0, inner1 := x0, x1
	if coverX[0] < 1 {
		inner0++
	}
	if inner1 > inner0 && coverX[x1-1-x0] < 1 {
		inner1--
	}
	for y := y0; y < y1; y++ {
		cy := overlap(float64(y), r.Y(), r.Bottom())
		if cy <= 0 {
			continue
		}
		chunk := inner1 - inner0
		if cy < 1 {
			chunk = hlineStackBuffer
		}
		for x := x0; x < inner0; x++ {
			shader.shadeSpan(x, y, colors[x-x0:x-x0+1])
		}
		for x := inner0; x < inner1; x += chunk {
			shader.shadeSpan(x, y, colors[x-x0:min(x+chunk, inner1)-x0])
		}
		for x := inner1; x < x1; x++ {
			shader.shadeSpan(x, y, colors[x-x0:x-x0+1])
		}
		for x := x0; x < x1; x++ {
			if cov := cy * coverX[x-x0]; cov > 0 {
				blendSourceOver(dst, x, y, skUnpremultiply(colors[x-x0]), cov)
			}
		}
	}
}

// skUnpremultiply is the unpremultiplied form of a premultiplied 8-bit pixel
// as Skia reads it back for getImageData on arm64 (rgbA_to_CCCA and
// unpremul_simulating_RP, src/opts/SkSwizzler_opts.inc:159 and :153 @ skia
// 0426edc17189413179d678b2cb18ba27d97a364b): float32 arithmetic, rounded
// half to even.
func skUnpremultiply(c color.RGBA) color.NRGBA {
	if c.A == 0 {
		return color.NRGBA{}
	}
	if c.A == 255 {
		return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
	}
	const inv255 = float32(1 / 255.0)
	reciprocalA := 1 / float32(float32(c.A)*inv255)
	channel := func(v uint8) uint8 {
		normalized := float32(float32(v) * inv255)
		answer := float32(float32(normalized*reciprocalA) * 255)
		return uint8(math.RoundToEven(float64(min(255, answer))))
	}
	return color.NRGBA{R: channel(c.R), G: channel(c.G), B: channel(c.B), A: c.A}
}
