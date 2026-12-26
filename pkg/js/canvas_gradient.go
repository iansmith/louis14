package js

import (
	"fmt"
	"math"

	"louis14/pkg/geometry"
	"louis14/pkg/graphics"

	"github.com/dop251/goja"
)

// This file ports Blink's CanvasGradient (modules/canvas/canvas2d/
// canvas_gradient.cc) and Canvas2DRecorderContext::createLinearGradient, at
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159), with the lines at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b where they differ. Radial and
// conic gradients are not implemented.

// canvasGradient is a CanvasGradient: its JS object and the
// graphics.Gradient its stops go into.
type canvasGradient struct {
	object   *goja.Object
	gradient *graphics.Gradient
}

// canvasGradientSlot keys a CanvasGradient object's own canvasGradient.
// Unlike in Chrome, Object.getOwnPropertySymbols lists it; a Go-side map from
// object to gradient would keep every gradient alive as long as the document.
var canvasGradientSlot = goja.NewSymbol("CanvasGradient")

// toCanvasGradient returns the CanvasGradient v is, or nil.
func toCanvasGradient(v goja.Value) *canvasGradient {
	o, ok := v.(*goja.Object)
	if !ok {
		return nil
	}
	slot := o.GetSymbol(canvasGradientSlot)
	if slot == nil {
		return nil
	}
	// An object that only inherits the slot is not a CanvasGradient.
	if g, ok := slot.Export().(*canvasGradient); ok && g.object == o {
		return g
	}
	return nil
}

// createLinearGradient mirrors Canvas2DRecorderContext::createLinearGradient
// (canvas_2d_recorder_context.cc:2406-2423; :2357 at a9f50e52). Its IDL
// arguments are `double` (canvas_2d_recorder_context.idl:45), so the
// bindings throw for a non-finite one and Blink's null return for it is not
// reachable from script. The points clamp to float.
func (ctx *domContext) createLinearGradient(call goja.FunctionCall) goja.Value {
	const method, iface = "createLinearGradient", canvasRenderingContext2DInterface
	ctx.requireArguments(call, method, iface, 4)
	var v [4]float64
	for i := range v {
		f := ctx.finiteDouble(call.Argument(i), method, iface)
		v[i] = float64(float32(max(-math.MaxFloat32, min(f, math.MaxFloat32))))
	}
	obj := ctx.vm.NewObject()
	g := &canvasGradient{object: obj, gradient: graphics.CreateLinearGradient(
		geometry.PointF{X: v[0], Y: v[1]}, geometry.PointF{X: v[2], Y: v[3]})}
	_ = obj.DefineDataPropertySymbol(canvasGradientSlot, ctx.vm.ToValue(g), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
	_ = obj.Set("addColorStop", ctx.addColorStop)
	return obj
}

// addColorStop mirrors CanvasGradient::addColorStop (canvas_gradient.cc:
// 138-159; :137-158 at a9f50e52, which formats the offset in its message
// differently). The color parses with no canvas element, so currentcolor is
// opaque black (ParseCanvasColorString, canvas_style.cc:111-125). The stop
// goes to the gradient the method is called on, which must be one.
func (ctx *domContext) addColorStop(call goja.FunctionCall) goja.Value {
	const method, iface = "addColorStop", "CanvasGradient"
	g := toCanvasGradient(call.This)
	if g == nil {
		panic(ctx.vm.NewTypeError(fmt.Sprintf("Failed to execute '%s' on '%s': Illegal invocation", method, iface)))
	}
	ctx.requireArguments(call, method, iface, 2)
	offset := ctx.finiteDouble(call.Argument(0), method, iface)
	s := call.Argument(1).String()
	if !(offset >= 0 && offset <= 1) {
		ctx.throwNamedError("IndexSizeError", fmt.Sprintf("Failed to execute '%s' on '%s': The provided value (%.6g) is outside the range (0.0, 1.0).", method, iface, offset))
	}
	c, ok := ctx.parseCanvasColor(nil, s)
	if !ok {
		ctx.throwNamedError("SyntaxError", fmt.Sprintf("Failed to execute '%s' on '%s': The value provided ('%s') could not be parsed as a color.", method, iface, s))
	}
	g.gradient.AddColorStop(offset, canvasNRGBA(c))
	return goja.Undefined()
}

// requireArguments throws the bindings' TypeError when call has fewer than n
// arguments.
func (ctx *domContext) requireArguments(call goja.FunctionCall, method, iface string, n int) {
	if got := len(call.Arguments); got < n {
		panic(ctx.vm.NewTypeError(fmt.Sprintf("Failed to execute '%s' on '%s': %d arguments required, but only %d present.", method, iface, n, got)))
	}
}

// finiteDouble converts v as the bindings convert an IDL `double`: a
// non-finite value throws TypeError.
func (ctx *domContext) finiteDouble(v goja.Value, method, iface string) float64 {
	f := v.ToFloat()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		panic(ctx.vm.NewTypeError(fmt.Sprintf("Failed to execute '%s' on '%s': The provided double value is non-finite.", method, iface)))
	}
	return f
}
