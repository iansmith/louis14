package js

import (
	"louis14/pkg/geometry"
	"louis14/pkg/graphics"

	"github.com/dop251/goja"
)

// This file ports Blink's CanvasPattern (modules/canvas/canvas2d/
// canvas_pattern.idl, canvas_pattern.h and canvas_pattern.cc) and
// Canvas2DRecorderContext::createPattern, at
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159). The lines cited in
// canvas_pattern.cc are the same at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, where the constructor takes no
// RespectImageOrientationEnum (graphics.ImagePattern).

const canvasPatternInterface = "CanvasPattern"

// canvasPattern is a CanvasPattern: its wrapper, the pattern
// (CanvasPattern::pattern_) and the transform setTransform gave it
// (pattern_transform_), the identity until then.
type canvasPattern struct {
	object    *goja.Object
	pattern   *graphics.ImagePattern
	transform geometry.AffineTransform
}

// registerCanvasPattern defines the CanvasPattern interface
// (canvas_pattern.idl), which has no constructor. It runs after
// registerDOMMatrixReadOnly: setTransform reads its argument as
// DOMMatrixReadOnly.fromMatrix2D does.
func registerCanvasPattern(ctx *domContext) {
	vm := ctx.vm
	info := newWrapperTypeInfo[canvasPattern](vm, canvasPatternInterface, 0, nil)
	ctx.canvasPatternType = info
	// CanvasPattern::setTransform (canvas_pattern.cc:77), with
	// DOMMatrixReadOnly::GetAffineTransform (core/geometry/
	// dom_matrix_read_only.cc:452).
	info.method("setTransform", 0, func(p *canvasPattern, call goja.FunctionCall) goja.Value {
		m := domMatrixFromMatrix2D(vm, failedToExecute("setTransform", canvasPatternInterface), call.Argument(0))
		p.transform = geometry.AffineTransformFromTransform(m.matrix)
		return goja.Undefined()
	})
}

// parseRepetitionType mirrors CanvasPattern::ParseRepetitionType
// (canvas_pattern.cc:45): the axes a repetition names, with "" for repeat;
// ok is false for any other string, for which Blink throws SyntaxError.
func parseRepetitionType(repetition string) (mode graphics.RepeatMode, ok bool) {
	switch repetition {
	case "", "repeat":
		return graphics.RepeatModeXY, true
	case "no-repeat":
		return graphics.RepeatModeNone, true
	case "repeat-x":
		return graphics.RepeatModeX, true
	case "repeat-y":
		return graphics.RepeatModeY, true
	}
	return graphics.RepeatModeNone, false
}

// createPattern mirrors Canvas2DRecorderContext::createPattern
// (canvas_2d_recorder_context.cc:2480 and :2494; canvas_2d_recorder_context.idl:47,
// `CanvasPattern? createPattern(CanvasImageSource image,
// [LegacyNullToEmptyString] DOMString repetitionType)`), in the order Chrome
// 159 reports each failure (testdata/chrome159/canvas_pattern.txt): the
// arguments convert, then a canvas of no size throws (ToCanvasImageSource,
// canvas_image_source_util.cc:38), then the repetition parses, then the
// source's status decides: an image with no request, one still loading and
// one of no size give null, a broken one throws.
//
// The tile is the source as drawImage would draw it into this canvas
// (canvasImageSource: the same image-orientation rule, and an SVG image at
// its concrete object size in the canvas's), copied, so that later changes
// to a source canvas do not show (graphics.ImagePattern).
func (c *canvasRenderingContext2D) createPattern(ctx *domContext, call goja.FunctionCall) goja.Value {
	vm := ctx.vm
	context := failedToExecute("createPattern", canvasRenderingContext2DInterface)
	requireArgumentCount(vm, context, call.Arguments, 2)
	source := ctx.unwrapNode(call.Argument(0))
	isCanvas := source.HasHTMLTagName("canvas")
	if !isCanvas && !isImageElement(source) && !source.HasHTMLTagName("video") {
		throwTypeError(vm, context+"The provided value is not of type '(CSSImageValue or HTMLCanvasElement or HTMLImageElement or HTMLVideoElement or ImageBitmap or OffscreenCanvas or SVGImageElement or VideoFrame)'.")
	}
	repetition := ""
	if v := call.Argument(1); !goja.IsNull(v) {
		repetition = toUSVString(vm, context, v)
	}
	if isCanvas {
		if w, h := source.CanvasSize(); w == 0 || h == 0 {
			ctx.throwNamedError("InvalidStateError", context+"The image argument is a canvas element with a width or height of 0.")
		}
	}
	repeatMode, ok := parseRepetitionType(repetition)
	if !ok {
		ctx.throwNamedError("SyntaxError", context+"The provided type ('"+repetition+"') is not one of 'repeat', 'no-repeat', 'repeat-x', or 'repeat-y'.")
	}
	w, h := c.canvas.CanvasSize()
	tile, status := canvasImageSource(ctx, c.canvas, source, geometry.SizeF{Width: float64(w), Height: float64(h)})
	switch status {
	case normalSourceImageStatus, invalidSourceImageStatus:
		// Invalid is a <video>, which has no frame in louis14
		// (HTMLVideoElement::GetSourceImageForCanvas, core/html/media/
		// html_video_element.cc:1004): Blink makes a pattern of an empty
		// image, which draws nothing.
	case undecodableSourceImageStatus:
		ctx.throwNamedError("InvalidStateError", context+"Source image is in the 'broken' state.")
	default:
		return goja.Null()
	}
	p := &canvasPattern{pattern: graphics.CreateImagePattern(tile, repeatMode), transform: geometry.Identity()}
	p.object = ctx.canvasPatternType.wrap(p)
	return p.object
}
