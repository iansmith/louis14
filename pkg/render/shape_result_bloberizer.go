package render

import (
	"mazarin/textshape"

	"louis14/pkg/text"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/ @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// blobRun is the glyphs of one font that a shapeResultBloberizer made of a
// stretch of a shape result, each with its position from the text's origin.
// It is a run of an SkTextBlob in Blink
// (ShapeResultBloberizer::CommitPendingRun,
// shaping/shape_result_bloberizer.cc:186-247), and one DrawGlyphs call here.
type blobRun struct {
	fontPath  string
	glyphs    []uint32
	positions []textshape.Point
}

// shapeResultBloberizer turns the glyphs of a shape result into blobRuns
// (ShapeResultBloberizer, shaping/shape_result_bloberizer.h:33).
//
// Blink keeps the run it is adding to apart (pending_glyphs_ and
// pending_offsets_) until the font changes, since Skia needs the size of a
// run to allocate it. Here the pending run is the last of runs.
type shapeResultBloberizer struct {
	runs []blobRun // blobs_
	// pendingHorizontal says whether the glyphs of the pending run advance
	// along x. It stands for pending_canvas_rotation_, which a run of
	// pkg/text does not export; PR 3 of S3 replaces it with the rotation.
	pendingHorizontal bool
	advance           float64 // advance_
}

// add appends a glyph at position to the pending run, and starts a new run
// when the glyph's font or direction of advance is not the pending run's
// (ShapeResultBloberizer::Add, shaping/shape_result_bloberizer.h:135-165).
//
// A run of pkg/text names its font by path alone, so that is what is
// compared; S9 gives the run a size, which joins the comparison. Blink also
// moves an upright glyph to the central baseline here
// (pending_vertical_baseline_x_offset_, :148-153); no fragment drawn from its
// shape result is upright before PR 3 of S3.
func (b *shapeResultBloberizer) add(glyph uint32, run *text.ShapeResultRun, isHorizontal bool, position textshape.Point) {
	if n := len(b.runs); n == 0 || b.runs[n-1].fontPath != run.FontPath || b.pendingHorizontal != isHorizontal {
		b.runs = append(b.runs, blobRun{fontPath: run.FontPath})
		b.pendingHorizontal = isHorizontal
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
// layer's text. It is Font::DrawText (font.cc:98-118): fill a bloberizer, then
// draw its blobs (DrawTextBlobs, shaping/shape_result_bloberizer.cc:641-695),
// one DrawGlyphs call for each.
//
// Each run's font is opened at layer's font size: a run of pkg/text has a
// font path and no size, and openFont gives the size the string path draws
// at. S9 moves the size to the run. A font drawn slanted
// (text.SyntheticItalic) is drawn under the skew drawTextRuns draws it under;
// in Blink the skew is the SkFont's.
func (r *Renderer) drawShapeResult(dc textshape.DrawContext, view *text.ShapeResultView, from, to int, x, y float64, layer *PaintLayer) {
	for _, run := range fillGlyphs(view, from, to).blobs() {
		fontID := r.openFont(run.fontPath, layer.FontSize)
		if fontID < 0 {
			// shapeResultToDraw gives no view with such a run.
			continue
		}
		for i := range run.positions {
			run.positions[i].X += x
			run.positions[i].Y += y
		}
		skewX := syntheticItalicSkewXOfFace(run.fontPath, layer)
		if skewX != 0 {
			dc.Push()
			slantAboutBaseline(dc, skewX, y)
		}
		dc.DrawGlyphs(fontID, run.glyphs, run.positions)
		if skewX != 0 {
			dc.Pop()
		}
	}
}
