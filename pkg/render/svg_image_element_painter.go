package render

import (
	"image"
	"image/draw"
	"math"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/graphics"
	"louis14/pkg/layout/svg"

	"mazarin/textshape"
)

// paintSVGImageElement paints an SVG <image>. Mirrors Blink's
// SVGImagePainter::Paint (core/paint/svg_image_painter.cc:41-93 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an element with no image
// (LayoutImageResource::HasImage) paints nothing, its filter included; one
// with an image paints its content (PaintForeground) when it is visible,
// inside its transform (ScopedSVGTransformState, :73) and its paint state
// (ScopedSVGPaintState, :75-76): its filter, which runs whatever the
// visibility (ScopedSVGPaintState::ComputePaintBehavior, :47-53), its
// clip-path and its mask.
//
// Not ported: the cull rect test (:60-70), which only skips work, and the
// outline (:90-92).
func paintSVGImageElement(pctx *svgPaintContext, img *svg.SVGImage) {
	// Only shapes, paths, texts and <use> of them clip (DetermineClipStrategy,
	// core/layout/svg/layout_svg_resource_clipper.cc:54-100 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so an <image> in <clipPath>
	// content paints nothing.
	if img == nil || !img.HasImage() || pctx.clipPathContent {
		return
	}
	style := img.Style
	visible := styleIsVisible(style)
	hasFilter := style != nil && len(style.GetFilter()) > 0
	if !visible && !hasFilter {
		return
	}
	guard := pushScopedSVGTransform(pctx, svg.ElementTransform(img, style, img.Viewport), geometry.RectF{})
	defer guard.Close()

	// The filter is built inside the element's transform (as for a shape
	// or container: buildSVGElementFilter); its output is clipped and
	// masked (svgElementFilter.applyClipMask).
	if hasFilter && trySVGFilterDispatch(pctx, img, style, func(pctx *svgPaintContext) {
		if visible {
			paintSVGImageForeground(pctx, img)
		}
	}) {
		return
	}
	if !visible {
		return
	}

	// clip-path: url(#id) and mask: url(#id), resolved against the object
	// bounding box (SVGResources::ReferenceBoxForEffects), as for a shape.
	box := img.ObjectBoundingBox()
	if style != nil {
		if cp := style.GetClipPath(); cp != nil && cp.Type == css.ClipPathReference {
			pctx.dc.Push()
			defer pctx.dc.Pop()
			pctx.Renderer.applySVGClipPathOnSVGShape(pctx, box, cp.ReferenceID)
		}
	}
	if masker := lookupSVGElementMasker(pctx, style); masker != nil {
		paintSVGContentWithMask(pctx, masker, box, box, func(pctx *svgPaintContext) bool {
			paintSVGImageForeground(pctx, img)
			return true
		})
		return
	}
	paintSVGImageForeground(pctx, img)
}

// paintSVGImageForeground draws the image into the object bounding box,
// fitted by preserveAspectRatio and sampled as image-rendering asks.
// Mirrors SVGImagePainter::PaintForeground (svg_image_painter.cc:95-150 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): GraphicsContext::DrawImage of
// the source rect into the destination rect, sampling clamped to the source
// rect (Image::kClampImageToSourceRect, the default). The bitmap comes
// already oriented from the image resource, so the oriented source rect
// needs no mapping back (:108-121).
//
// The whole image is brought to its size on the device first — a bitmap
// scaled with the image-rendering interpolation (scaleImageClamped, as the
// other image painters do), an SVG image laid out and drawn at that size —
// and then drawn through dc's matrix, which maps it onto the device with at
// most a rotation or skew left; the draw is clipped to the destination when
// the source rect is not the whole image.
func paintSVGImageForeground(pctx *svgPaintContext, img *svg.SVGImage) {
	imageViewportSize := computeSVGImageViewportSize(img)
	if imageViewportSize.IsEmpty() || img.ImageResource == nil {
		return
	}
	bitmap, svgImage := img.ImageResource.Image()
	if bitmap != nil && bitmap.Bounds().Min != (image.Point{}) {
		// The draw context maps source coordinates from (0,0).
		b := bitmap.Bounds()
		rebased := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rebased, rebased.Bounds(), bitmap, b.Min, draw.Src)
		bitmap = rebased
	}
	// srcSize is the image's size (Image::SizeAsFloat): a bitmap's pixels;
	// an SVG image's container size (SVGImageForContainer).
	var srcSize geometry.SizeF
	switch {
	case svgImage != nil:
		srcSize = imageViewportSize
	case bitmap != nil:
		srcSize = geometry.SizeF{Width: float64(bitmap.Bounds().Dx()), Height: float64(bitmap.Bounds().Dy())}
	}
	if srcSize.IsEmpty() {
		return
	}
	destRect, srcRect := img.PreserveAspectRatio.TransformRect(
		img.ObjectBoundingBox(), geometry.RectF{Size: srcSize})
	if srcRect.IsEmpty() || destRect.IsEmpty() {
		return
	}
	// full is where the whole image lands when srcRect lands on destRect;
	// w × h its size on the device.
	scaleX, scaleY := destRect.Width()/srcRect.Width(), destRect.Height()/srcRect.Height()
	full := geometry.NewRectF(
		destRect.X()-srcRect.X()*scaleX, destRect.Y()-srcRect.Y()*scaleY,
		srcSize.Width*scaleX, srcSize.Height*scaleY)
	deviceX, deviceY := drawContextScale(pctx.dc)
	w := max(int(math.Round(full.Width()*deviceX)), 1)
	h := max(int(math.Round(full.Height()*deviceY)), 1)

	dc := pctx.dc
	if svgImage != nil {
		if !effectBufferUsable(w, h) {
			return
		}
		if bitmap = pctx.Renderer.svgImageForContainer(svgImage, imageViewportSize, w, h); bitmap == nil {
			return
		}
	} else if b := bitmap.Bounds(); !effectBufferUsable(w, h) {
		// Too large to scale up front: the draw context's matrix scales it.
		w, h = b.Dx(), b.Dy()
	} else if w != b.Dx() || h != b.Dy() {
		var imageRendering string
		if img.Style != nil {
			imageRendering, _ = img.Style.Get("image-rendering")
		}
		clamp := image.Rect(
			int(math.Floor(srcRect.X())), int(math.Floor(srcRect.Y())),
			int(math.Ceil(srcRect.Right())), int(math.Ceil(srcRect.Bottom()))).Intersect(image.Rect(0, 0, b.Dx(), b.Dy()))
		bitmap = scaleImageClamped(bitmap, b.Dx(), b.Dy(), w, h, imageRendering, clamp)
	}

	dc.Push()
	defer dc.Pop()
	if srcRect != (geometry.RectF{Size: srcSize}) {
		dc.ClearPath()
		dc.DrawRectangle(destRect.X(), destRect.Y(), destRect.Width(), destRect.Height())
		clipPath(dc, graphics.AntiAliased, textshape.ClipOpIntersect)
	}
	dc.MultiplyMatrix(full.Width()/float64(w), 0, 0, full.Height()/float64(h), full.X(), full.Y())
	dc.DrawImage(bitmap, 0, 0)
}

// computeSVGImageViewportSize is the size the image is laid out for: the
// object bounding box, or, with preserveAspectRatio="none", the concrete
// object size of the image's natural dimensions in it, so that the image
// scales non-uniformly; empty for a broken image then. Mirrors
// SVGImagePainter::ComputeImageViewportSize (svg_image_painter.cc:152-181 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func computeSVGImageViewportSize(img *svg.SVGImage) geometry.SizeF {
	defaultObjectSize := img.ObjectBoundingBox().Size
	if img.PreserveAspectRatio.Align != svg.AlignNone || img.ImageResource == nil {
		return defaultObjectSize
	}
	if img.ImageResource.ErrorOccurred() {
		return geometry.SizeF{}
	}
	return img.ImageResource.ConcreteObjectSize(defaultObjectSize)
}

// drawContextScale is the scale dc's device matrix applies along the x and
// y axes; 1 for a projective matrix.
func drawContextScale(dc textshape.DrawContext) (sx, sy float64) {
	m, ok := drawContextAffine(dc)
	if !ok {
		return 1, 1
	}
	a := geometry.AffineTransformFromTransform(m)
	return math.Hypot(a.A, a.B), math.Hypot(a.C, a.D)
}
