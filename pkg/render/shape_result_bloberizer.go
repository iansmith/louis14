package render

import (
	"mazarin/textshape"

	"louis14/pkg/text"
)

// blobRun is the glyphs of one font that a shapeResultBloberizer made of a
// stretch of a shape result, each with its position from the text's origin.
type blobRun struct {
	fontPath  string
	glyphs    []uint32
	positions []textshape.Point
}

// shapeResultBloberizer turns the glyphs of a shape result into blobRuns.
type shapeResultBloberizer struct {
	runs    []blobRun
	advance float64
}

// fillGlyphs returns the bloberizer of the glyphs of view whose characters
// are in [from, to).
func fillGlyphs(view *text.ShapeResultView, from, to int) *shapeResultBloberizer {
	return &shapeResultBloberizer{}
}

// blobs returns the runs the bloberizer made.
func (b *shapeResultBloberizer) blobs() []blobRun { return b.runs }

// drawShapeResult draws on dc the glyphs of view whose characters are in
// [from, to), with the origin of view's text at (x, y), in the fonts of
// layer's text.
func (r *Renderer) drawShapeResult(dc textshape.DrawContext, view *text.ShapeResultView, from, to int, x, y float64, layer *PaintLayer) {
}
