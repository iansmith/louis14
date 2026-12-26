package js

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/graphics"
	"louis14/pkg/html"
	"louis14/pkg/images"

	"github.com/dop251/goja"
)

// This file ports the slice of Blink's canvas 2D API the louis14 corpus
// draws with (lines are at a9f50e522efa9005e6ec765a9a785c74f5c2c86b; where a
// citation gives two, the first is at Chrome 159's
// feb46ee808abee961e9321277b70b55697d3f8ad):
// HTMLCanvasElement's width / height / getContext
// (core/html/canvas/html_canvas_element.cc), and CanvasRenderingContext2D's
// fillStyle / fillRect / drawImage / createLinearGradient / createPattern /
// reset (modules/canvas/canvas2d/canvas_2d_recorder_context.cc). The context
// draws into the canvas's bitmap (html.Node.CanvasBitmap) through
// pkg/graphics; HTMLCanvasPainter paints that bitmap (pkg/render).

const canvasRenderingContext2DInterface = "CanvasRenderingContext2D"

// canvasRenderingContext2D is a <canvas>'s 2D context: the canvas and the
// drawing state (CanvasRenderingContext2DState) the corpus uses.
type canvasRenderingContext2D struct {
	canvas    *html.Node
	object    *goja.Object
	fillStyle canvasStyle
}

// canvasStyle is Blink's CanvasStyle: a gradient or a pattern when one is
// set, else a color.
type canvasStyle struct {
	color    css.Color
	gradient *canvasGradient
	pattern  *canvasPattern
}

// resetState restores the initial drawing state (Canvas2DRecorderContext::
// ResetState → the default CanvasRenderingContext2DState): fillStyle black.
func (c *canvasRenderingContext2D) resetState() {
	c.fillStyle = canvasStyle{color: css.Color{A: 1}}
}

// canvasGet answers the HTMLCanvasElement IDL attributes and operations of
// a <canvas>; ok is false for any other key.
func (e *elementAccessor) canvasGet(key string) (goja.Value, bool) {
	vm := e.ctx.vm
	switch key {
	case "width":
		w, _ := e.node.CanvasSize()
		return vm.ToValue(w), true
	case "height":
		_, h := e.node.CanvasSize()
		return vm.ToValue(h), true
	case "getContext":
		// HTMLCanvasElement::GetCanvasRenderingContext: "2d" creates the
		// canvas's one 2D context on first use and returns it after; other
		// context types are not supported (null).
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if call.Argument(0).String() != "2d" {
				return goja.Null()
			}
			return e.ctx.canvasContext2D(e.node).object
		}), true
	}
	return nil, false
}

// canvasSet sets a <canvas>'s width / height: setWidth / setHeight store an
// IDL unsigned long, the default above 0x7fffffff
// (SetUnsignedIntegralAttribute, html_canvas_element.cc:422-435); ok is
// false for any other key.
func (e *elementAccessor) canvasSet(key string, val goja.Value) bool {
	var def uint32
	switch key {
	case "width":
		def = html.DefaultCanvasWidth
	case "height":
		def = html.DefaultCanvasHeight
	default:
		return false
	}
	e.setAttribute(key, unsignedIntegralAttribute(val, def))
	return true
}

// resetCanvas mirrors Canvas2DRecorderContext::ResetInternal
// (canvas_2d_recorder_context.cc:864-871; :824 at a9f50e52): the canvas is
// cleared and its 2D context, if any, returns to the initial drawing state.
func (ctx *domContext) resetCanvas(canvas *html.Node) {
	canvas.CanvasBitmap = nil
	if c := ctx.canvasContexts[canvas]; c != nil {
		c.resetState()
	}
}

// canvasAttributeChanged resets a <canvas> whose width or height was
// assigned: the bitmap is cleared to the new size and the 2D context's
// state reset (HTMLCanvasElement::ParseAttribute → OnWidthOrHeightAssigned,
// html_canvas_element.cc:354-366, :805-830).
func (e *elementAccessor) canvasAttributeChanged(name string) {
	if name != "width" && name != "height" {
		return
	}
	e.ctx.resetCanvas(e.node)
}

// canvasContext2D returns canvas's 2D context, creating it on first use.
func (ctx *domContext) canvasContext2D(canvas *html.Node) *canvasRenderingContext2D {
	if c := ctx.canvasContexts[canvas]; c != nil {
		return c
	}
	if ctx.canvasContexts == nil {
		ctx.canvasContexts = make(map[*html.Node]*canvasRenderingContext2D)
	}
	c := &canvasRenderingContext2D{canvas: canvas}
	c.resetState()
	ctx.canvasContexts[canvas] = c
	vm := ctx.vm
	obj := vm.NewObject()
	c.object = obj
	_ = obj.Set("canvas", ctx.elementProxy(canvas))
	_ = obj.DefineAccessorProperty("fillStyle",
		vm.ToValue(func(goja.FunctionCall) goja.Value {
			// A gradient or pattern style reads back as the object itself
			// (CanvasStyleToV8).
			if g := c.fillStyle.gradient; g != nil {
				return g.object
			}
			if p := c.fillStyle.pattern; p != nil {
				return p.object
			}
			return vm.ToValue(serializeCanvasColor(c.fillStyle.color))
		}),
		vm.ToValue(func(call goja.FunctionCall) goja.Value {
			// setFillStyle (canvas_2d_recorder_context.cc:1066; :1037 at
			// a9f50e52): a CanvasGradient or a CanvasPattern becomes the
			// style, a string that parses as a CSS <color> replaces it,
			// anything else is ignored.
			v := call.Argument(0)
			if g := toCanvasGradient(v); g != nil {
				c.fillStyle = canvasStyle{gradient: g}
			} else if p := ctx.canvasPatternType.toImpl(v); p != nil {
				c.fillStyle = canvasStyle{pattern: p}
			} else if col, ok := ctx.parseCanvasColor(canvas, v.String()); ok {
				c.fillStyle = canvasStyle{color: col}
			}
			return goja.Undefined()
		}),
		goja.FLAG_FALSE, goja.FLAG_TRUE)
	_ = obj.Set("fillRect", func(call goja.FunctionCall) goja.Value {
		c.fillRect(call.Argument(0).ToFloat(), call.Argument(1).ToFloat(), call.Argument(2).ToFloat(), call.Argument(3).ToFloat())
		return goja.Undefined()
	})
	_ = obj.Set("drawImage", func(call goja.FunctionCall) goja.Value {
		c.drawImage(ctx, call)
		return goja.Undefined()
	})
	_ = obj.Set("createLinearGradient", ctx.createLinearGradient)
	_ = obj.Set("createPattern", newFunction(vm, "createPattern", 2, func(call goja.FunctionCall) goja.Value {
		return c.createPattern(ctx, call)
	}))
	_ = obj.Set("reset", func(goja.FunctionCall) goja.Value {
		ctx.resetCanvas(canvas)
		return goja.Undefined()
	})
	return c
}

// parseCanvasColor parses a canvas color string (a fillStyle or a gradient
// stop): a CSS <color>, with currentcolor resolving to the canvas element's
// computed color, or opaque black when it has none or canvas is nil, as it is
// for CanvasGradient::addColorStop (ParseCanvasColorString /
// ParseColorOrCurrentColor, modules/canvas/canvas2d @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) parseCanvasColor(canvas *html.Node, s string) (css.Color, bool) {
	if strings.EqualFold(strings.TrimSpace(s), "currentcolor") {
		if style := ctx.layoutStyles[canvas]; style != nil {
			return style.GetColor(), true
		}
		return css.Color{A: 1}, true
	}
	return css.ParseColor(s)
}

// bitmap returns the canvas's bitmap, allocating it (transparent black) on
// first draw; nil for an empty canvas.
func (c *canvasRenderingContext2D) bitmap() *image.NRGBA {
	if c.canvas.CanvasBitmap == nil {
		w, h := c.canvas.CanvasSize()
		if w == 0 || h == 0 {
			return nil
		}
		c.canvas.CanvasBitmap = image.NewNRGBA(image.Rect(0, 0, w, h))
	}
	return c.canvas.CanvasBitmap
}

// fillRect mirrors Canvas2DRecorderContext::fillRect
// (canvas_2d_recorder_context.cc:1743; :1707-1760 at a9f50e52): a rect with a non-finite
// value draws nothing (ValidateRectForCanvas), a negative size extends the
// other way (AdjustRectForCanvas), and the rect fills with fillStyle,
// source-over.
func (c *canvasRenderingContext2D) fillRect(x, y, w, h float64) {
	r, ok := normalizedCanvasRect(x, y, w, h)
	if !ok {
		return
	}
	bm := c.bitmap()
	if bm == nil {
		return
	}
	if g := c.fillStyle.gradient; g != nil {
		graphics.FillRectGradient(bm, r, g.gradient)
		return
	}
	if p := c.fillStyle.pattern; p != nil {
		graphics.FillRectPattern(bm, r, p.pattern, p.transform)
		return
	}
	graphics.FillRect(bm, r, canvasNRGBA(c.fillStyle.color))
}

// canvasNRGBA is c as a canvas bitmap pixel.
func canvasNRGBA(c css.Color) color.NRGBA {
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: eightBitAlpha(c)}
}

// drawImage mirrors Canvas2DRecorderContext::drawImage
// (canvas_2d_recorder_context.cc:2012-2300): drawImage(image, dx, dy) draws
// the whole image at its natural size, (image, dx, dy, dw, dh) scales it to
// the destination, and the nine-argument form draws a source rect. The
// source rect is clipped to the image and the destination rect clipped in
// proportion (ClipRectsToImageRect); images are smoothed (the default
// imageSmoothingEnabled). An image that has not loaded draws nothing.
func (c *canvasRenderingContext2D) drawImage(ctx *domContext, call goja.FunctionCall) {
	// WebIDL overload resolution: drawImage takes 3, 5 or 9 arguments and
	// ignores those after the ninth.
	context := failedToExecute("drawImage", canvasRenderingContext2DInterface)
	requireArgumentCount(ctx.vm, context, call.Arguments, 3)
	switch len(call.Arguments) {
	case 4, 6, 7, 8:
		throwTypeError(ctx.vm, context+"Overload resolution failed.")
	}
	source := toCanvasImageSource(ctx, context, call.Argument(0))
	bm := c.bitmap()
	if bm == nil {
		return
	}
	// The default object size of an image with no natural size is the
	// canvas's (Canvas2DRecorderContext::drawImage passes
	// gfx::SizeF(Width(), Height())).
	src, _ := canvasImageSource(ctx, c.canvas, source, geometry.SizeF{Width: float64(bm.Rect.Dx()), Height: float64(bm.Rect.Dy())})
	if src == nil {
		return
	}
	iw, ih := float64(src.Bounds().Dx()), float64(src.Bounds().Dy())
	arg := func(i int) float64 { return call.Argument(i).ToFloat() }
	var sx, sy, sw, sh, dx, dy, dw, dh float64
	switch len(call.Arguments) {
	case 3:
		sx, sy, sw, sh, dx, dy, dw, dh = 0, 0, iw, ih, arg(1), arg(2), iw, ih
	case 5:
		sx, sy, sw, sh, dx, dy, dw, dh = 0, 0, iw, ih, arg(1), arg(2), arg(3), arg(4)
	default:
		sx, sy, sw, sh, dx, dy, dw, dh = arg(1), arg(2), arg(3), arg(4), arg(5), arg(6), arg(7), arg(8)
	}
	srcRect, ok1 := normalizedCanvasRect(sx, sy, sw, sh)
	dstRect, ok2 := normalizedCanvasRect(dx, dy, dw, dh)
	if !ok1 || !ok2 {
		return
	}
	srcRect, dstRect = clipRectsToImageRect(srcRect, dstRect, iw, ih)
	// A canvas drawn onto itself draws a snapshot of its bitmap
	// (HTMLCanvasElement::GetSourceImageForCanvas snapshots the resource),
	// not the pixels being written.
	if src == image.Image(bm) {
		src = &image.NRGBA{Pix: append([]uint8(nil), bm.Pix...), Stride: bm.Stride, Rect: bm.Rect}
	}
	graphics.DrawImageRect(bm, src, srcRect, dstRect, true)
}

// sourceImageStatus is Blink's SourceImageStatus (core/html/canvas/
// canvas_image_source.h:41 @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), what
// CanvasImageSource::GetSourceImageForCanvas reports beside the image,
// without the states louis14 has no source for.
type sourceImageStatus uint8

const (
	normalSourceImageStatus sourceImageStatus = iota
	// undecodableSourceImageStatus: an image element with a broken image.
	undecodableSourceImageStatus
	// zeroSizeImageSourceStatus: an image element of no width or height.
	zeroSizeImageSourceStatus
	// incompleteSourceImageStatus: an image element with no source media.
	incompleteSourceImageStatus
	invalidSourceImageStatus
)

// canvasSource is a CanvasImageSource louis14 has: an element, a <canvas>, an
// image element (isImageElement) or an HTML <video>, or the image of a
// CSSImageValue.
type canvasSource struct {
	element  *html.Node
	cssImage *cssURLImageValue
}

// toCanvasImageSource converts v, the image argument of the method context
// names, to its CanvasImageSource, and throws TypeError for any other value
// (V8UnionCSSImageValueOr...::Create in the bindings, then
// ToCanvasImageSource, modules/canvas/canvas2d/canvas_image_source_util.cc:28
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func toCanvasImageSource(ctx *domContext, context string, v goja.Value) canvasSource {
	if value := ctx.cssImageValueType.toImpl(v); value != nil {
		return canvasSource{cssImage: value.image}
	}
	element := ctx.unwrapNode(v)
	if !element.HasHTMLTagName("canvas") && !isImageElement(element) && !element.HasHTMLTagName("video") {
		throwTypeError(ctx.vm, context+"The provided value is not of type '(CSSImageValue or HTMLCanvasElement or HTMLImageElement or HTMLVideoElement or ImageBitmap or OffscreenCanvas or SVGImageElement or VideoFrame)'.")
	}
	return canvasSource{element: element}
}

// canvasImageSource returns the pixels of a CanvasImageSource drawn into
// canvas and the source's status: the image of an <img> or an SVG <image>
// (isImageElement), once its request has ended with one
// (ImageLoader::ImageComplete and an image without error), another
// <canvas>'s bitmap, or the image of a CSSImageValue. The image is nil when
// there is nothing to draw: a status that is not normal, a canvas nothing was
// drawn on, or an SVG image in an engine with no painter. An element
// whose image is an SVG document is that document drawn at its concrete
// object size under defaultObjectSize
// (ImageElementBase::GetSourceImageForCanvas, core/html/canvas/
// image_element_base.cc:51 @ feb46ee808abee961e9321277b70b55697d3f8ad, :55 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; Engine.SetSVGImageForCanvas).
// In louis14 a request that failed leaves no content, so a broken image is
// a complete loader without content for a source that is not empty.
//
// A bitmap is drawn as the image-orientation of the canvas element says,
// "because the alternative would result in complex rules depending on the
// source of the image" (Canvas2DRecorderContext::drawImage,
// modules/canvas/canvas2d/canvas_2d_recorder_context.cc:2354 @ feb46ee8,
// :2155 @ a9f50e52), and always oriented when the canvas may not read it
// (RespectImageOrientationInternal, :880 @ feb46ee8, :856 @ a9f50e52, over
// ImageElementBase::WouldTaintOrigin), which imageContent.unoriented
// already holds.
//
// The image of a CSSImageValue (CSSURLImageValue::GetSourceImageForCanvas,
// core/css/cssom/css_url_image_value.cc:39 @ feb46ee8, :37 @ a9f50e52) is
// invalid until it has loaded, and when it is broken. It is always oriented,
// one of the page's origin too: the canvas may read none of them
// (CSSStyleImageValue::WouldTaintOrigin, css_style_image_value.h:33 @
// feb46ee8 and @ a9f50e52). It gets no default object size: an SVG image
// has its natural size, and draws nothing without a width and a height
// (SVGImage::SizeWithConfig, core/svg/graphics/svg_image.cc:206 @ feb46ee8,
// :188 @ a9f50e52).
func canvasImageSource(ctx *domContext, canvas *html.Node, source canvasSource, defaultObjectSize geometry.SizeF) (image.Image, sourceImageStatus) {
	node := source.element
	switch {
	case source.cssImage != nil:
		content := source.cssImage.getImage(ctx)
		if content == nil {
			return nil, invalidSourceImageStatus
		}
		if content.svg == nil {
			return content.oriented, normalSourceImageStatus
		}
		width, height, hasWidth, hasHeight := content.svg.Sizing.NaturalSize()
		if !hasWidth || !hasHeight || width <= 0 || height <= 0 {
			return nil, normalSourceImageStatus
		}
		drawn, _ := ctx.drawSVGImageForCanvas(content.svg, geometry.SizeF{Width: width, Height: height})
		return drawn, normalSourceImageStatus
	case node.HasHTMLTagName("canvas"):
		if node.CanvasBitmap == nil {
			return nil, normalSourceImageStatus
		}
		return node.CanvasBitmap, normalSourceImageStatus
	case isImageElement(node):
		if ctx.engine == nil {
			return nil, incompleteSourceImageStatus
		}
		loader := ctx.engine.startedImageLoader(ctx, node)
		if loader == nil || !loader.imageComplete {
			return nil, incompleteSourceImageStatus
		}
		if loader.content == nil {
			if src, _ := imageSourceURL(ctx, node); src != "" {
				return nil, undecodableSourceImageStatus
			}
			return nil, incompleteSourceImageStatus
		}
		if svg := loader.content.svg; svg != nil {
			return ctx.drawSVGImageForCanvas(svg, defaultObjectSize)
		}
		if canvasRespectImageOrientation(ctx, canvas) == graphics.RespectImageOrientation {
			return loader.content.oriented, normalSourceImageStatus
		}
		return loader.content.unoriented, normalSourceImageStatus
	}
	return nil, invalidSourceImageStatus
}

// drawSVGImageForCanvas returns svg drawn at its concrete object size under
// defaultObjectSize, and the source's status: an empty size is
// zeroSizeImageSourceStatus. An engine with no painter draws no SVG image.
func (ctx *domContext) drawSVGImageForCanvas(svg *images.SVGImage, defaultObjectSize geometry.SizeF) (image.Image, sourceImageStatus) {
	draw := ctx.engine.svgImageForCanvas
	if draw == nil {
		return nil, normalSourceImageStatus
	}
	if drawn := draw(svg, defaultObjectSize); drawn != nil {
		return drawn, normalSourceImageStatus
	}
	return nil, zeroSizeImageSourceStatus
}

// canvasRespectImageOrientation mirrors HTMLCanvasElement::
// RespectImageOrientation (core/html/canvas/html_canvas_element.cc:2209 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :2046 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the image-orientation of the
// canvas's computed style, computed first for a canvas that has none. As in
// Blink a style computed before is not updated. A canvas with no layout
// object has the initial value there (LayoutObject::GetImageOrientation,
// core/layout/layout_object.cc:4465 @ feb46ee8); here so has every canvas
// without a computed style of the last layout, one in a display: none
// subtree included.
func canvasRespectImageOrientation(ctx *domContext, canvas *html.Node) graphics.RespectImageOrientationEnum {
	if ctx.layoutStyles[canvas] == nil {
		ctx.updateStyleAndLayoutTree()
	}
	if style := ctx.layoutStyles[canvas]; style != nil {
		return style.ImageOrientation()
	}
	return graphics.RespectImageOrientation
}

// normalizedCanvasRect is a canvas rect with non-finite values rejected
// (ValidateRectForCanvas) and a negative width / height made positive by
// moving the origin (AdjustRectForCanvas / NormalizeRect).
func normalizedCanvasRect(x, y, w, h float64) (geometry.RectF, bool) {
	for _, v := range [4]float64{x, y, w, h} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return geometry.RectF{}, false
		}
	}
	if w < 0 {
		x, w = x+w, -w
	}
	if h < 0 {
		y, h = y+h, -h
	}
	return geometry.NewRectF(x, y, w, h), true
}

// clipRectsToImageRect clips srcRect to the image's bounds and shrinks
// dstRect by the same proportions (ClipRectsToImageRect,
// canvas_2d_recorder_context.cc).
func clipRectsToImageRect(srcRect, dstRect geometry.RectF, iw, ih float64) (geometry.RectF, geometry.RectF) {
	if srcRect.Width() == 0 || srcRect.Height() == 0 {
		return srcRect, geometry.RectF{}
	}
	sx, sy := dstRect.Width()/srcRect.Width(), dstRect.Height()/srcRect.Height()
	x0, y0 := max(srcRect.X(), 0), max(srcRect.Y(), 0)
	x1, y1 := min(srcRect.X()+srcRect.Width(), iw), min(srcRect.Y()+srcRect.Height(), ih)
	if x1 <= x0 || y1 <= y0 {
		return geometry.RectF{}, geometry.RectF{}
	}
	clipped := geometry.NewRectF(x0, y0, x1-x0, y1-y0)
	dst := geometry.NewRectF(
		dstRect.X()+(x0-srcRect.X())*sx, dstRect.Y()+(y0-srcRect.Y())*sy,
		(x1-x0)*sx, (y1-y0)*sy)
	return clipped, dst
}

// serializeCanvasColor serializes a fillStyle color as the canvas API does
// (Color::SerializeAsCanvasColor, platform/graphics/color.cc:1062 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1010 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): #rrggbb when opaque, else as CSS.
func serializeCanvasColor(c css.Color) string {
	if eightBitAlpha(c) == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return serializeCSSColor(c)
}
