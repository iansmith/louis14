package js

import (
	"image"
	"image/color"
	"slices"
	"testing"
)

// runCanvasScript runs script, after checkAndThrowsScript and with ctx the 2D
// context of a 100×2 canvas c, and returns the canvas's bitmap.
func runCanvasScript(t *testing.T, script string) *image.NRGBA {
	t.Helper()
	doc := parseHTML(t, `<canvas width="100" height="2"></canvas>`)
	doc.Scripts = append(doc.Scripts, checkAndThrowsScript+`
		var c = document.querySelector("canvas"), ctx = c.getContext("2d");
		// horizontal is a gradient along the canvas with the given [offset, color] stops.
		function horizontal(stops) {
			var g = ctx.createLinearGradient(0, 0, 100, 0);
			stops.forEach(function(s) { g.addColorStop(s[0], s[1]); });
			return g;
		}
		function fill(style) { ctx.fillStyle = style; ctx.fillRect(0, 0, 100, 2); }
	`+script)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	return findElement(doc.Root, "canvas").CanvasBitmap
}

func checkPixels(t *testing.T, bitmap *image.NRGBA, want map[int]color.NRGBA) {
	t.Helper()
	if bitmap == nil {
		t.Fatal("the canvas is clear")
	}
	for x, c := range want {
		if got := bitmap.NRGBAAt(x, 1); got != c {
			t.Errorf("pixel %d: got %v, want %v", x, got, c)
		}
	}
}

// A linear gradient is sampled at pixel centres; fillStyle returns the
// gradient object.
func TestCanvasLinearGradient(t *testing.T) {
	bitmap := runCanvasScript(t, `
		var g = horizontal([[0, "red"], [1, "black"]]);
		fill(g);
		check(ctx.fillStyle, g, "fillStyle");
	`)
	checkPixels(t, bitmap, map[int]color.NRGBA{
		0:  {R: 254, A: 255},
		50: {R: 126, A: 255},
		99: {R: 1, A: 255},
	})
}

// Gradient sorts its stops, keeping the order of equal offsets, and pads with
// the first and last colour.
func TestCanvasGradientStops(t *testing.T) {
	bitmap := runCanvasScript(t, `
		fill(horizontal([[0.75, "blue"], [0.25, "red"], [0.5, "lime"], [0.5, "white"]]));
	`)
	checkPixels(t, bitmap, map[int]color.NRGBA{
		10: {R: 255, A: 255},
		49: {R: 5, G: 250, A: 255},
		50: {R: 250, G: 250, B: 255, A: 255},
		90: {B: 255, A: 255},
	})
}

// Canvas gradients interpolate unpremultiplied colours.
func TestCanvasGradientUnpremultiplied(t *testing.T) {
	bitmap := runCanvasScript(t, `fill(horizontal([[0, "rgba(255, 0, 0, 1)"], [1, "rgba(0, 0, 255, 0)"]]));`)
	checkPixels(t, bitmap, map[int]color.NRGBA{50: {R: 126, B: 129, A: 126}})
}

// A gradient with no stops is transparent, and a zero-length one paints
// nothing.
func TestCanvasGradientPaintsNothing(t *testing.T) {
	bitmap := runCanvasScript(t, `
		fill("lime");
		fill(horizontal([]));
		var zeroLength = ctx.createLinearGradient(40, 0, 40, 0);
		zeroLength.addColorStop(0, "red");
		fill(zeroLength);
	`)
	checkPixels(t, bitmap, map[int]color.NRGBA{0: {G: 255, A: 255}, 40: {G: 255, A: 255}, 99: {G: 255, A: 255}})
}

// A gradient too short for Skia to interpolate, but not of zero length, is
// its last colour everywhere.
func TestCanvasGradientNearlyZeroLength(t *testing.T) {
	bitmap := runCanvasScript(t, `
		var g = ctx.createLinearGradient(50, 0, 50.00001, 0);
		g.addColorStop(1, "blue");
		g.addColorStop(0, "red");
		fill(g);
	`)
	checkPixels(t, bitmap, map[int]color.NRGBA{0: {B: 255, A: 255}, 99: {B: 255, A: 255}})
}

// addColorStop and createLinearGradient throw for bad arguments.
func TestCanvasGradientErrors(t *testing.T) {
	bitmap := runCanvasScript(t, `
		var g = horizontal([]);
		throws(function() { g.addColorStop(-0.1, "red"); }, "IndexSizeError", "offset below 0");
		throws(function() { g.addColorStop(1.1, "red"); }, "IndexSizeError", "offset above 1");
		throws(function() { g.addColorStop(0, "nope"); }, "SyntaxError", "bad color");
		throws(function() { g.addColorStop(NaN, "red"); }, "TypeError", "non-finite offset");
		throws(function() { g.addColorStop(0); }, "TypeError", "one argument");
		throws(function() { ctx.createLinearGradient(0, 0, Infinity, 0); }, "TypeError", "non-finite point");
		throws(function() { ctx.createLinearGradient(0, 0); }, "TypeError", "two arguments");
		g.addColorStop(0, " currentcolor ");
		fill(g);
	`)
	checkPixels(t, bitmap, map[int]color.NRGBA{0: {A: 255}, 99: {A: 255}})
}

// addColorStop adds to the gradient it is called on, and only to a gradient.
func TestCanvasGradientAddColorStopThis(t *testing.T) {
	bitmap := runCanvasScript(t, `
		var a = horizontal([]), b = horizontal([]);
		a.addColorStop.call(b, 0, "red");
		throws(function() { a.addColorStop.call({}, 0, "red"); }, "TypeError", "called on a plain object");
		fill("lime");
		fill(b);
	`)
	checkPixels(t, bitmap, map[int]color.NRGBA{0: {R: 255, A: 255}})
}

// A colour string replaces a gradient fillStyle, one that does not parse
// leaves it, and resetting the context restores black.
func TestCanvasFillStyleGradient(t *testing.T) {
	bitmap := runCanvasScript(t, `
		var g = horizontal([[0, "red"]]);
		ctx.fillStyle = g;
		ctx.fillStyle = "nope";
		check(ctx.fillStyle, g, "after a bad color");
		ctx.fillStyle = {};
		check(ctx.fillStyle, g, "after an object");
		ctx.fillStyle = "lime";
		check(ctx.fillStyle, "#00ff00", "after a color");
		ctx.fillStyle = Object.create(g);
		check(ctx.fillStyle, "#00ff00", "after an object inheriting from a gradient");
		ctx.fillStyle = g;
		c.width = c.width;
		check(ctx.fillStyle, "#000000", "after setting width");
		fill(g);
		ctx.reset();
		check(ctx.fillStyle, "#000000", "after reset");
	`)
	if bitmap != nil && slices.ContainsFunc(bitmap.Pix, func(b byte) bool { return b != 0 }) {
		t.Error("reset did not clear the canvas")
	}
}
