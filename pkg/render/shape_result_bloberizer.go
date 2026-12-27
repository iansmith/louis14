package render

import (
	"mazarin/textshape"

	"louis14/pkg/layout"
	"louis14/pkg/text"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/ @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// blobRun is the glyphs of one font that a shapeResultBloberizer made of a
// stretch of a shape result, each with its position from the text's origin.
// isHorizontal says whether the glyphs advance along x. It stands for the
// blob's canvas rotation, which a run of pkg/text does not export: upright
// glyphs do not advance along x (kRotateCanvasUpright), and the others do,
// sideways ones included, since the canvas of sideways text is turned.
// It is a run of an SkTextBlob in Blink
// (ShapeResultBloberizer::CommitPendingRun,
// shaping/shape_result_bloberizer.cc:186-247), and one DrawGlyphs call here.
type blobRun struct {
	fontPath     string
	glyphs       []uint32
	positions    []textshape.Point
	isHorizontal bool
}

// shapeResultBloberizer turns the glyphs of a shape result into blobRuns
// (ShapeResultBloberizer, shaping/shape_result_bloberizer.h:33).
//
// Blink keeps the run it is adding to apart (pending_glyphs_ and
// pending_offsets_) until the font changes, since Skia needs the size of a
// run to allocate it. Here the pending run is the last of runs.
type shapeResultBloberizer struct {
	runs    []blobRun // blobs_
	advance float64   // advance_
}

// add appends a glyph at position to the pending run, and starts a new run
// when the glyph's font or direction of advance is not the pending run's
// (ShapeResultBloberizer::Add, shaping/shape_result_bloberizer.h:135-165).
//
// A run of pkg/text names its font by path alone, so that is what is
// compared; S9 gives the run a size, which joins the comparison. Blink also
// moves an upright glyph to the central baseline here
// (pending_vertical_baseline_x_offset_, :148-153), for which it needs the
// metrics of the run's font: drawShapeResult does it, where the font is open.
func (b *shapeResultBloberizer) add(glyph uint32, run *text.ShapeResultRun, isHorizontal bool, position textshape.Point) {
	if n := len(b.runs); n == 0 || b.runs[n-1].fontPath != run.FontPath || b.runs[n-1].isHorizontal != isHorizontal {
		b.runs = append(b.runs, blobRun{fontPath: run.FontPath, isHorizontal: isHorizontal})
	}
	pending := &b.runs[len(b.runs)-1]
	pending.glyphs = append(pending.glyphs, glyph)
	pending.positions = append(pending.positions, position)
}

// fillGlyphs returns the bloberizer of the glyphs of view whose characters
// are in [from, to): ShapeResultBloberizer::FillGlyphs and the constructor it
// calls (shaping/shape_result_bloberizer.h:39-48, .cc:550-591). A glyph's
// position is its offset, plus the advance before it along the line
// (AddGlyphToBloberizer, .cc:314-334).
//
// Blink's fast path (CanUseFastPath, .cc:621-629,
// AddFastHorizontalGlyphToBloberizer, .cc:336-351) makes the same runs with
// an x alone for each glyph; a textshape.Point has a y anyway, so there is
// one path.
func fillGlyphs(view *text.ShapeResultView, from, to int) *shapeResultBloberizer {
	b := &shapeResultBloberizer{}
	b.advance = view.ForEachGlyphInRange(0, from, to, func(_ int, glyph uint32, offsetX, offsetY, totalAdvance float64, isHorizontal bool, run *text.ShapeResultRun) {
		position := textshape.Point{X: offsetX, Y: offsetY}
		if isHorizontal {
			position.X += totalAdvance
		} else {
			position.Y += totalAdvance
		}
		b.add(glyph, run, isHorizontal, position)
	})
	return b
}

// blobs returns the runs the bloberizer made
// (ShapeResultBloberizer::Blobs, shaping/shape_result_bloberizer.cc:257-264).
func (b *shapeResultBloberizer) blobs() []blobRun { return b.runs }

// drawShapeResult draws on dc the glyphs of view whose characters are in
// [from, to), with the origin of view's text at (x, y), in the fonts of
// layer's text. offset, a shadow's, moves each glyph in the space it is drawn
// in (drawFragmentText). It is Font::DrawText (font.cc:98-118): fill a
// bloberizer, then draw its blobs (DrawTextBlobs,
// shaping/shape_result_bloberizer.cc:641-695), one DrawGlyphs call for each.
//
// Each run's font is opened at layer's font size: a run of pkg/text has a
// font path and no size, and openFont gives the size the string path draws
// at. S9 moves the size to the run. A font drawn slanted
// (text.SyntheticItalic) is drawn under the skew drawTextRuns draws it under;
// in Blink the skew is the SkFont's.
//
// On the turned canvas of sideways text (concatRelativeToPhysical) a run of
// upright glyphs, as the text-overflow string of a sideways fragment may
// have, is drawn turned back a quarter about (x, y), as DrawTextBlobs draws a
// kRotateCanvasUpright blob (:655-671).
func (r *Renderer) drawShapeResult(dc textshape.DrawContext, view *text.ShapeResultView, from, to int, x, y float64, offset textshape.Point, layer *PaintLayer) {
	for _, run := range fillGlyphs(view, from, to).blobs() {
		fontID := r.openFont(run.fontPath, layer.FontSize)
		if fontID < 0 {
			// shapeResultToDraw gives no view with such a run.
			continue
		}
		dx, dy := x+offset.X, y+offset.Y
		if !run.isHorizontal {
			dx += verticalBaselineXOffset(run.fontPath, layer.FontSize, r.fonts.Registry)
		}
		// The canvas is slanted about the baseline dy, so a glyph off that
		// baseline is moved back by what the slant moves its origin.
		skewX := syntheticItalicSkewXOfFace(run.fontPath, layer)
		for i := range run.positions {
			p := &run.positions[i]
			p.X += dx - skewX*p.Y
			p.Y += dy
		}
		dc.Push()
		if !run.isHorizontal && layer.isSideways() {
			// A quarter turn counterclockwise about (x, y).
			dc.MultiplyMatrix(0, -1, 1, 0, x-y, x+y)
		}
		if skewX != 0 {
			slantAboutBaseline(dc, skewX, dy)
		}
		dc.DrawGlyphs(fontID, run.glyphs, run.positions)
		dc.Pop()
	}
}

// verticalBaselineXOffset is how far right of the alphabetic baseline of the
// line the central baseline of an upright glyph of a font lies: the font's
// ascent less its ascent on the central baseline, of the integers Blink rounds
// ascent and descent to (pending_vertical_baseline_x_offset_,
// platform/fonts/shaping/shape_result_bloberizer.h:99-103;
// FontMetrics::AscentDescentWithHacks, font_metrics.cc:117-118 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). reg holds the font's
// ascent-override and descent-override; nil is the font without them.
func verticalBaselineXOffset(fontPath string, size float64, reg *text.FontRegistry) float64 {
	ascent, descent := layout.FixedAscentAndDescent(size, fontPath, reg, false)
	return (ascent - descent) / 2
}
