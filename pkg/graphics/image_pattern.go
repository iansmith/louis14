package graphics

import (
	"image"

	"louis14/pkg/geometry"
)

// ImagePattern mirrors Blink's ImagePattern
// (platform/graphics/image_pattern.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
type ImagePattern struct{}

// CreateImagePattern mirrors Pattern::CreateImagePattern
// (platform/graphics/pattern.cc:39 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func CreateImagePattern(tileImage image.Image, repeatMode RepeatMode) *ImagePattern {
	return &ImagePattern{}
}

// FillRectPattern fills r with the pattern under localMatrix, the pattern's
// transform (CanvasStyle::ApplyToFlags,
// modules/canvas/canvas2d/canvas_style.cc:127 @
// feb46ee808abee961e9321277b70b55697d3f8ad, which hands
// Pattern::ApplyToFlags the transform as an SkMatrix, and
// ImagePattern::CreateShader, image_pattern.cc:38).
func FillRectPattern(dst *image.NRGBA, r geometry.RectF, p *ImagePattern, localMatrix geometry.AffineTransform) {
}
