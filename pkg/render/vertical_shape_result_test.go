package render

import (
	"maps"
	"math"
	"testing"

	"mazarin/textshape"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/text"
)

// verticalTextLayer is the paint layer of a text fragment s in a line 24px
// wide with the style of serif20 and props, and the shape result layout gives
// the fragment: upright top to bottom, or as horizontal text where it is
// sideways.
func verticalTextLayer(r *Renderer, props map[string]string, sideways bool, s string) *PaintLayer {
	style := maps.Clone(serif20)
	maps.Copy(style, props)
	box := layerWithStyle(style).Box
	box.Text, box.X, box.Y, box.Width, box.Height = s, 40.25, 8.5, 24, 60
	box.IsVerticalText = true
	box.IsSidewaysLR = sideways && style["writing-mode"] == "sideways-lr"
	box.IsSidewaysRL = sideways && !box.IsSidewaysLR
	layer := newPaintLayer(box)
	if sideways {
		box.TextShapeResult = r.fontOfLayer(layer).Shape(s, nil, layer.FontSize, layer.FontFeatures)
	} else {
		box.TextShapeResult = r.fontOfLayer(layer).ShapeUprightVertical(s, layer.FontSize, layer.FontFeatures)
	}
	return layer
}

// mapped is p under the matrices of rec, the last one applied first.
func (dc *recordingDrawContext) mapped(p textshape.Point) textshape.Point {
	for i := len(dc.matrices) - 1; i >= 0; i-- {
		m := dc.matrices[i]
		q := geometry.NewAffineTransform(m[0], m[1], m[2], m[3], m[4], m[5]).MapPoint(geometry.PointF{X: p.X, Y: p.Y})
		p = textshape.Point{X: q.X, Y: q.Y}
	}
	return p
}

// roundedMetrics are the ascent and descent Blink has for a font: integers
// (FontMetrics::AscentDescentWithHacks, platform/fonts/font_metrics.cc:117-118
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func roundedMetrics(r *Renderer, fontPath string, size float64) (ascent, descent float64) {
	m := r.dc.GetFontMetrics(r.openFont(fontPath, size))
	return math.Round(float64(m.Ascent) / 64), math.Round(float64(m.Descent) / 64)
}

// Vertical text is painted from the shape result layout made, and its string
// is not shaped again. The text's origin is the box's line-over edge plus the
// primary font's ascent (TextFragmentPainter::Paint, core/paint/
// text_fragment_painter.cc:369-379, :516-522 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Sideways glyphs run along the
// turned baseline from there. An upright glyph runs down the box, right of the
// baseline by what its own font's central baseline is
// (ShapeResultBloberizer::Add, platform/fonts/shaping/
// shape_result_bloberizer.h:135-165 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestDrawTextSegment_VerticalTextDrawsItsShapeResult(t *testing.T) {
	const right, top, bottom = 40.25 + 24, 8.5, 8.5 + 60
	clockwise := func(g text.ShapeResultGlyph, advance, ascent, _ float64) textshape.Point {
		return textshape.Point{X: right - ascent - g.OffsetY, Y: top + advance + g.OffsetX}
	}
	for _, tt := range []struct {
		name     string
		style    map[string]string
		sideways bool
		// at is where the glyph drawn after the advance is on the page: ascent
		// is the primary font's, central the distance of the central baseline
		// of the glyph's font from its alphabetic one.
		at func(g text.ShapeResultGlyph, advance, ascent, central float64) textshape.Point
	}{
		{"sideways-rl", map[string]string{"writing-mode": "sideways-rl"}, true, clockwise},
		{"sideways-lr", map[string]string{"writing-mode": "sideways-lr"}, true,
			func(g text.ShapeResultGlyph, advance, ascent, _ float64) textshape.Point {
				return textshape.Point{X: 40.25 + ascent + g.OffsetY, Y: bottom - advance - g.OffsetX}
			}},
		{"vertical-rl, sideways run", map[string]string{"writing-mode": "vertical-rl"}, true, clockwise},
		{"vertical-lr, text-orientation: sideways", map[string]string{"writing-mode": "vertical-lr", "text-orientation": "sideways"}, true, clockwise},
		{"upright", map[string]string{"writing-mode": "vertical-rl", "text-orientation": "upright"}, false,
			func(g text.ShapeResultGlyph, advance, ascent, central float64) textshape.Point {
				return textshape.Point{X: right - ascent + central + g.OffsetX, Y: top + advance + g.OffsetY}
			}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, rec, _ := recordingRenderer(t)
			layer := verticalTextLayer(r, tt.style, tt.sideways, twoFonts)
			runs := layer.Box.TextShapeResult.Runs
			if len(runs) != 2 || runs[0].FontPath == runs[1].FontPath {
				t.Fatalf("%q is shaped in %d runs, want two fonts", twoFonts, len(runs))
			}
			r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
			if len(rec.strings) != 0 {
				t.Errorf("strings drawn: %q, want none", rec.strings)
			}
			if len(rec.glyphRuns) != len(runs) {
				t.Fatalf("%d DrawGlyphs calls, want one for each of the %d fonts", len(rec.glyphRuns), len(runs))
			}
			ascent, _ := roundedMetrics(r, r.fontPathForLayer(layer), layer.FontSize)
			var advance float64
			for i, run := range runs {
				a, d := roundedMetrics(r, run.FontPath, layer.FontSize)
				for j, g := range run.Glyphs {
					got, want := rec.mapped(rec.glyphRuns[i].positions[j]), tt.at(g, advance, ascent, (a-d)/2)
					if math.Abs(got.X-want.X) > 1e-9 || math.Abs(got.Y-want.Y) > 1e-9 {
						t.Errorf("run %d, glyph %d is at %v, want %v", i, j, got, want)
					}
					advance += g.Advance
				}
			}
			if n := r.popUnderflows(); n != 0 {
				t.Errorf("%d pops without a push", n)
			}
		})
	}
}

// Upright glyphs in a font drawn slanted lean each about its own origin: the
// slant is the font's in Blink, so the letters below the first are not moved
// sideways by it.
func TestDrawTextSegment_UprightSyntheticItalicStaysInItsColumn(t *testing.T) {
	r, rec, _ := recordingRenderer(t)
	layer := verticalTextLayer(r, map[string]string{"font-family": "Ahem", "font-style": "italic",
		"writing-mode": "vertical-rl", "text-orientation": "upright"}, false, "XXX")
	r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
	if len(rec.matrices) != 1 || rec.matrices[0][2] != text.SyntheticItalicSkewX {
		t.Fatalf("the text is drawn under the matrices %v, want one skew", rec.matrices)
	}
	if len(rec.glyphRuns) != 1 || len(rec.glyphRuns[0].positions) != 3 {
		t.Fatalf("DrawGlyphs calls = %+v, want one of three glyphs", rec.glyphRuns)
	}
	first := rec.mapped(rec.glyphRuns[0].positions[0])
	for i, p := range rec.glyphRuns[0].positions {
		if got, want := rec.mapped(p), (textshape.Point{X: first.X, Y: first.Y + 20*float64(i)}); math.Abs(got.X-want.X) > 1e-9 || math.Abs(got.Y-want.Y) > 1e-9 {
			t.Errorf("glyph %d is at %v, want %v", i, got, want)
		}
	}
}

// The decorations of vertical text drawn from its shape result are as long as
// the fragment, which layout sized from that result: the string shaped again
// on its own may be another length, as a letter of a joined script is
// (TextDecorationInfo's width_ is the fragment's inline size, core/paint/
// text_decoration_info.cc:125-145 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDrawTextSegment_VerticalDecorationIsAsLongAsTheFragment(t *testing.T) {
	for _, tt := range []struct {
		name     string
		style    map[string]string
		sideways bool
	}{
		{"sideways run", map[string]string{"writing-mode": "vertical-rl"}, true},
		{"upright", map[string]string{"writing-mode": "vertical-rl", "text-orientation": "upright"}, false},
		{"sideways-lr", map[string]string{"writing-mode": "sideways-lr"}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _, target := recordingRenderer(t)
			layer := verticalTextLayer(r, tt.style, tt.sideways, "x")
			layer.AppliedTextDecorations = []css.AppliedTextDecoration{{Lines: css.TextDecorationLineUnderline,
				Color: css.Color{B: 255, A: 1}, HasColor: true, SourceStyle: layer.Box.Style}}
			// Layout's inline size, not the 10 or 20px of one letter.
			layer.Box.Y, layer.Box.Height = 8, 60
			r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
			first, last := -1, -1
			for y := range target.Rect.Dy() {
				for x := range target.Rect.Dx() {
					if target.RGBAAt(x, y).B > 0 { // the letter is black
						if first < 0 {
							first = y
						}
						last = y
					}
				}
			}
			if first != 8 || last != 67 {
				t.Errorf("the underline is on rows %d to %d, want 8 to 67", first, last)
			}
		})
	}
}
