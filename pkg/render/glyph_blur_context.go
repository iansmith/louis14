package render

import (
	"image"
	"image/color"
	"image/draw"

	"mazarin/textshape"

	"louis14/pkg/geometry"
	"louis14/pkg/graphics"
)

// glyphBlurContext is the context a blurred text shadow is drawn on: it blurs
// each glyph drawn on it alone and puts it on the page in color, over those
// before it. Blink draws a shadow's blobs with the blur in the draw looper
// (CreateDrawLooper, core/paint/text_painter.cc:83-106 @
// feb46ee808abee961e9321277b70b55697d3f8ad), as a mask filter, which Skia
// applies to the mask of each glyph (graphics.BlurMask). So the word a tag
// divides has the shadow of the undivided one.
//
// It has no pixels of its own: the context it wraps is one of an empty image,
// for its graphics state.
type glyphBlurContext struct {
	textshape.DrawContext
	// tracker is the context that wraps this one, which has its matrix, from
	// the space glyphs are drawn in to that of page.
	tracker *trackingDrawContext
	page    textshape.DrawContext
	color   color.RGBA // premultiplied
	sigma   float64
}

// newGlyphBlurContext returns a glyphBlurContext that puts what is drawn on it
// on page, under the tracker the renderer's contexts have.
func newGlyphBlurContext(page textshape.DrawContext, c color.RGBA, sigma float64) textshape.DrawContext {
	tracker := page.NewChildContext(image.NewRGBA(image.Rectangle{})).(*trackingDrawContext)
	tracker.DrawContext = &glyphBlurContext{DrawContext: tracker.DrawContext, tracker: tracker, page: page, color: c, sigma: sigma}
	return tracker
}

// DrawGlyphs draws and blurs the glyphs one by one.
func (dc *glyphBlurContext) DrawGlyphs(fontID int32, glyphs []uint32, positions []textshape.Point) {
	for i := range min(len(glyphs), len(positions)) {
		ink := dc.TextLayout().GlyphBounds(fontID, glyphs[i])
		if ink.Width <= 0 || ink.Height <= 0 {
			continue
		}
		at := positions[i]
		dc.blur(geometry.NewRectF(at.X+ink.X, at.Y+ink.Y, ink.Width, ink.Height), func(coverage textshape.DrawContext) {
			coverage.DrawGlyphs(fontID, glyphs[i:i+1], positions[i:i+1])
		})
	}
}

// DrawText is DrawTextWithFeatures without features.
func (dc *glyphBlurContext) DrawText(s string, fontID int32, x, y float64) {
	dc.DrawTextWithFeatures(s, fontID, x, y, nil)
}

// DrawTextWithFeatures draws and blurs s as one: the text that is still
// painted as strings is not divided into its glyphs here.
func (dc *glyphBlurContext) DrawTextWithFeatures(s string, fontID int32, x, y float64, features []textshape.FontFeature) {
	metrics := dc.GetFontMetrics(fontID)
	ascent, descent := float64(metrics.Ascent)/64, float64(metrics.Descent)/64
	box := geometry.NewRectF(x, y-ascent, dc.MeasureTextWithFeatures(s, fontID, features), ascent+descent)
	// The string's height around its box is for glyphs that reach out of it.
	dc.blur(box.Outset(ascent+descent), func(coverage textshape.DrawContext) {
		coverage.DrawTextWithFeatures(s, fontID, x, y, features)
	})
}

// blur puts what drawInk draws within ink, a rect in dc's space, on the page,
// blurred, or as it is where a buffer for it would be too large.
func (dc *glyphBlurContext) blur(ink geometry.RectF, drawInk func(coverage textshape.DrawContext)) {
	toPage := deviceHomography(dc.tracker)
	bounds := drawContextTransform(dc.tracker).MapRect(ink)
	if !dc.reachesCanvas(bounds) {
		return
	}
	if !(bounds.Width()*bounds.Height() <= maxEffectBufferDimension*maxEffectBufferDimension) {
		dc.page.Push()
		defer dc.page.Pop()
		multiplyDCHomography(dc.page, toPage)
		dc.page.SetColor(dc.color)
		drawInk(dc.page)
		return
	}
	// Two pixels hold what hinting and the snapping of the pen move the ink
	// by. The buffer's origin is a whole pixel, so a glyph has the place in its
	// pixels it has without the blur.
	area := geometry.ToEnclosingRect(bounds).Inset(-2)
	buf := image.NewRGBA(image.Rect(0, 0, area.Dx(), area.Dy()))
	coverage := dc.page.NewChildContext(buf)
	coverage.Translate(float64(-area.Min.X), float64(-area.Min.Y))
	multiplyDCHomography(coverage, toPage)
	coverage.SetColor(color.Black)
	drawInk(coverage)

	mask := graphics.BlurMask(inkMask(buf), dc.sigma)
	if mask.Rect.Empty() {
		return
	}
	// shadow is transparent, so the color is only multiplied by the mask.
	shadow := image.NewRGBA(image.Rect(0, 0, mask.Rect.Dx(), mask.Rect.Dy()))
	draw.DrawMask(shadow, shadow.Rect, image.NewUniform(dc.color), image.Point{}, mask, mask.Rect.Min, draw.Over)
	dc.page.DrawImage(shadow, area.Min.X+mask.Rect.Min.X, area.Min.Y+mask.Rect.Min.Y)
}

// reachesCanvas reports whether the blur of ink within bounds, a rect in page's
// space, can put anything inside the clip of page.
func (dc *glyphBlurContext) reachesCanvas(bounds geometry.RectF) bool {
	// Skia's blur ends within three sigmas (graphics.BlurMask), and the rest is
	// for what hinting and the pixel grid move the ink by.
	blurred, ok := projectRectInFront(drawContextTransform(dc.page), bounds.Outset(3*dc.sigma+3))
	clip := dc.page.ClipBounds()
	return ok && blurred.X() < float64(clip.Max.X) && blurred.Right() > float64(clip.Min.X) &&
		blurred.Y() < float64(clip.Max.Y) && blurred.Bottom() > float64(clip.Min.Y)
}

// inkMask is the alpha of buf, cut to the pixels that have any.
func inkMask(buf *image.RGBA) *image.Alpha {
	mask := image.NewAlpha(buf.Rect)
	var ink image.Rectangle
	for y := buf.Rect.Min.Y; y < buf.Rect.Max.Y; y++ {
		row := buf.Pix[buf.PixOffset(buf.Rect.Min.X, y):][:4*buf.Rect.Dx()]
		alphas := mask.Pix[mask.PixOffset(buf.Rect.Min.X, y):][:buf.Rect.Dx()]
		first, last := -1, -1
		for x := range alphas {
			if alphas[x] = row[4*x+3]; alphas[x] != 0 {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		if first >= 0 {
			ink = ink.Union(image.Rect(buf.Rect.Min.X+first, y, buf.Rect.Min.X+last+1, y+1))
		}
	}
	return mask.SubImage(ink).(*image.Alpha)
}
