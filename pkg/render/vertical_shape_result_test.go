package render

import (
	"bytes"
	"image"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"mazarin/textshape"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/layout"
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
	box.Text, box.X, box.Y, box.Width, box.Height = s, boxLeft, boxTop, boxRight-boxLeft, boxBottom-boxTop
	box.IsVerticalText = true
	box.IsSidewaysLR = sideways && style["writing-mode"] == "sideways-lr"
	box.IsSidewaysRL = sideways && !box.IsSidewaysLR
	layer := newPaintLayer(box)
	if sideways {
		box.TextShapeResult = r.fontOfLayer(layer).Shape(s, nil, layer.FontSize, layer.FontFeatures)
	} else {
		box.TextShapeResult = r.fontOfLayer(layer).ShapeUprightVertical(s, layer.FontSize, layer.FontFeatures)
	}
	applyLayerSpacing(layer)
	return layer
}

// mixedTextLayer is a verticalTextLayer whose one fragment has upright and
// sideways characters, as an ellipsis' may.
func mixedTextLayer(r *Renderer, props map[string]string, s string) *PaintLayer {
	layer := verticalTextLayer(r, props, true, s)
	layer.Box.TextShapeResult = text.NewHarfBuzzShaper(s).Shape(r.fontOfLayer(layer), text.FontDescription{
		Size: layer.FontSize, Features: layer.FontFeatures, Orientation: css.FontOrientationVerticalMixed}, geometry.DirectionLTR, 0, len(s))
	applyLayerSpacing(layer)
	return layer
}

// mapped is p under matrices, the last one applied first.
func mapped(matrices [][6]float64, p textshape.Point) textshape.Point {
	for _, m := range slices.Backward(matrices) {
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

// near reports whether two points are the same but for float64 rounding.
func near(a, b textshape.Point) bool {
	return math.Abs(a.X-b.X) <= 1e-9 && math.Abs(a.Y-b.Y) <= 1e-9
}

// The box of verticalTextLayer.
const boxLeft, boxTop, boxRight, boxBottom = 40.25, 8.5, 40.25 + 24, 8.5 + 60

// clockwiseGlyphAt and uprightGlyphAt are where the glyph drawn after the
// advance is on the page in text that runs down: ascent is the primary font's,
// central the distance of the central baseline of the glyph's font from its
// alphabetic one.
func clockwiseGlyphAt(g text.ShapeResultGlyph, advance, ascent, _ float64) textshape.Point {
	return textshape.Point{X: boxRight - ascent - g.OffsetY, Y: boxTop + advance + g.OffsetX}
}

func uprightGlyphAt(g text.ShapeResultGlyph, advance, ascent, central float64) textshape.Point {
	return textshape.Point{X: boxRight - ascent + central + g.OffsetX, Y: boxTop + advance + g.OffsetY}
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
	for _, tt := range []struct {
		name     string
		style    map[string]string
		sideways bool
		// at is as clockwiseGlyphAt is.
		at func(g text.ShapeResultGlyph, advance, ascent, central float64) textshape.Point
	}{
		{"sideways-rl", map[string]string{"writing-mode": "sideways-rl"}, true, clockwiseGlyphAt},
		{"sideways-lr", map[string]string{"writing-mode": "sideways-lr"}, true,
			func(g text.ShapeResultGlyph, advance, ascent, _ float64) textshape.Point {
				return textshape.Point{X: boxLeft + ascent + g.OffsetY, Y: boxBottom - advance - g.OffsetX}
			}},
		{"vertical-rl, sideways run", map[string]string{"writing-mode": "vertical-rl"}, true, clockwiseGlyphAt},
		{"vertical-lr, text-orientation: sideways", map[string]string{"writing-mode": "vertical-lr", "text-orientation": "sideways"}, true, clockwiseGlyphAt},
		{"upright", map[string]string{"writing-mode": "vertical-rl", "text-orientation": "upright"}, false, uprightGlyphAt},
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
					got, want := mapped(rec.matrices, rec.glyphRuns[i].positions[j]), tt.at(g, advance, ascent, (a-d)/2)
					if !near(got, want) {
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

// An ellipsis is one fragment whatever its characters' orientation is, so a
// run of upright glyphs is also painted on the canvas turned for the sideways
// ones, which is turned back for it (DrawTextBlobs, platform/fonts/shaping/
// shape_result_bloberizer.cc:641-695 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestDrawTextSegment_UprightRunOfSidewaysFragment(t *testing.T) {
	r, rec, _ := recordingRenderer(t)
	layer := mixedTextLayer(r, map[string]string{"writing-mode": "vertical-rl"}, twoFonts)
	result := layer.Box.TextShapeResult
	r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
	if len(result.Runs) != 2 || len(rec.glyphRuns) != 2 || len(rec.matrices) != 2 {
		t.Fatalf("%d runs in %d DrawGlyphs calls under %d matrices, want 2 of each", len(result.Runs), len(rec.glyphRuns), len(rec.matrices))
	}
	ascent, _ := roundedMetrics(r, r.fontPathForLayer(layer), layer.FontSize)
	a, d := roundedMetrics(r, result.Runs[1].FontPath, layer.FontSize)
	var advance float64
	for i, run := range result.Runs {
		for j, g := range run.Glyphs {
			got := mapped(rec.matrices[:i+1], rec.glyphRuns[i].positions[j])
			want := clockwiseGlyphAt(g, advance, ascent, 0)
			if i == 1 {
				want = uprightGlyphAt(g, advance, ascent, (a-d)/2)
			}
			if !near(got, want) {
				t.Errorf("run %d, glyph %d is at %v, want %v", i, j, got, want)
			}
			advance += g.Advance
		}
	}
	if n := r.popUnderflows(); n != 0 {
		t.Errorf("%d pops without a push", n)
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
	first := mapped(rec.matrices, rec.glyphRuns[0].positions[0])
	for i, p := range rec.glyphRuns[0].positions {
		if got, want := mapped(rec.matrices, p), (textshape.Point{X: first.X, Y: first.Y + 20*float64(i)}); !near(got, want) {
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
			layer.AppliedTextDecorations = []css.AppliedTextDecoration{blueUnderline(layer.Box.Style, 1)}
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

// blueUnderline is an underline of style's box, blue with the given opacity.
func blueUnderline(style *css.Style, alpha float64) css.AppliedTextDecoration {
	return css.AppliedTextDecoration{Lines: css.TextDecorationLineUnderline,
		Color: css.Color{B: 255, A: alpha}, HasColor: true, SourceStyle: style}
}

// The underline of sideways text is one box of pixels across the line, and
// the underlines of two fragments that touch between two pixel rows make one
// line: neither a seam nor a row painted twice. Where a fragment starts along
// the line does not move its lines across it: Blink rounds the box's physical
// top (ComputePhysicalBoxGeometry, core/paint/text_fragment_painter.cc:92-99 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and its advances are whole, which
// louis14's are only without subpixel positioning (text.SetSubpixelPositioning).
func TestDrawTextSegment_SidewaysUnderlinesOfTouchingFragments(t *testing.T) {
	const top, joint, bottom = 8, 30.5, 68
	for _, style := range []map[string]string{
		{"writing-mode": "sideways-rl"},
		{"writing-mode": "sideways-lr"},
		{"writing-mode": "vertical-lr", "text-orientation": "sideways"},
	} {
		t.Run(style["writing-mode"], func(t *testing.T) {
			r, _, target := recordingRenderer(t)
			fragments := [][2]float64{{top, joint}, {joint, bottom}}
			if style["writing-mode"] == "sideways-lr" { // the line starts at the bottom
				slices.Reverse(fragments)
			}
			offset := 0.0
			for i, f := range fragments {
				length := f[1] - f[0]
				layer := verticalTextLayer(r, style, true, " ")
				layer.Box.X, layer.Box.Y, layer.Box.Height = 40, f[0], length
				td := blueUnderline(layer.Box.Style, 0.5)
				td.HasDecoratingBox, td.DecoratingBoxWidth = true, bottom-top
				td.IsFirstFragment, td.IsLastFragment = i == 0, i == 1
				td.JoinedAtLeft, td.JoinedAtRight = i == 1, i == 0
				td.DecoratingBoxOffsetX = -offset
				offset += length
				layer.AppliedTextDecorations = []css.AppliedTextDecoration{td}
				r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
			}
			for y := range target.Rect.Dy() {
				for x := range target.Rect.Dx() {
					got := target.RGBAAt(x, y).A
					inLine := target.RGBAAt(x, top).A > 0 && y >= top && y < bottom
					if inLine && (got < 127 || got > 128) || !inLine && got != 0 {
						t.Fatalf("opacity %d/255 at (%d, %d), want half in the line and 0 beside it", got, x, y)
					}
				}
			}
			if !slices.ContainsFunc(target.Pix, func(p uint8) bool { return p != 0 }) {
				t.Error("no underline is drawn")
			}
		})
	}
}

// The emphasis marks of sideways text sit on a whole pixel column where the
// text's box does: Blink offsets their baseline from the text's, a whole
// distance from the box, by a whole number (TextPainter::SetEmphasisMark,
// core/paint/text_painter.cc:510-550 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whatever the ascent of the mark.
func TestDrawTextSegment_SidewaysEmphasisMarkBaseline(t *testing.T) {
	for _, tt := range []struct {
		mode string
		over bool
	}{{"sideways-rl", true}, {"sideways-rl", false}, {"sideways-lr", true}, {"sideways-lr", false}} {
		r, rec, _ := recordingRenderer(t)
		layer := verticalTextLayer(r, map[string]string{"writing-mode": tt.mode, "font-size": "21px"}, true, "a")
		layer.Box.X = 40
		layer.TextEmphasisMark, layer.TextEmphasisOver = "x", tt.over
		ascent, _ := layout.EmphasisMarkAscentAndDescent(r.fontOfLayer(layer), "x", layer.FontSize)
		if ascent == math.Trunc(ascent) {
			t.Fatalf("the mark's ascent is %v, want a fraction", ascent)
		}
		r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
		if len(rec.strings) != 1 || len(rec.matrices) != 2 {
			t.Fatalf("%s: strings %q under %d matrices, want one mark on its own canvas", tt.mode, rec.strings, len(rec.matrices))
		}
		if x := mapped(rec.matrices[1:], rec.origins[0]).X; math.Abs(x-math.Round(x)) > 1e-9 {
			t.Errorf("%s, over %v: the mark's baseline is at x = %v, want a whole pixel", tt.mode, tt.over, x)
		}
	}
}

// A mark is drawn over each character whatever its advance is: that of a
// combining mark (text-emphasis: "\0301") is 0.
func TestDrawTextSegment_SidewaysEmphasisMarkWithoutAdvance(t *testing.T) {
	r, rec, _ := recordingRenderer(t)
	layer := verticalTextLayer(r, map[string]string{"writing-mode": "vertical-rl"}, true, "ab")
	layer.TextEmphasisMark, layer.TextEmphasisOver = "\u0301", true
	r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
	if want := []string{"\u0301", "\u0301"}; !slices.Equal(rec.strings, want) {
		t.Errorf("strings drawn: %q, want %q", rec.strings, want)
	}
}

// The marks of emphasized text are shaped with the font of the text, small caps
// included, and are as large as all marks (FontFallbackList::
// GetOrCreateEmphasisMarkShape, font_fallback_list.cc:286-300, and
// ShapeResult::EmphasisMarkGlyphData, shape_result.cc:1081-1093 @
// feb46ee808abee961e9321277b70b55697d3f8ad): they are painted as the capital is
// without small caps, by Chrome 159 too. In whole pixels too, where a mark's
// advance is rounded at the size of the mark and not at that of the text.
func TestDrawTextSegment_SmallCapsEmphasisMark(t *testing.T) {
	const upright, sideways = "upright", "mixed"
	for _, tt := range []struct{ orientation, mark, capital string }{
		{"", "a", "A"},
		{"", "ß", "S"}, // of its two capitals the first
		{upright, "a", "A"},
		{sideways, "a", "A"},
	} {
		paint := func(caps, mark, size string) *image.RGBA {
			style := map[string]string{"font-family": "serif", "font-size": size, "font-variant-caps": caps, "color": "transparent"}
			r, _, target := recordingRenderer(t)
			var layer *PaintLayer
			if tt.orientation == "" {
				layer = shapedTextLayer(r, style, "1 2")
			} else {
				style["writing-mode"], style["text-orientation"] = "vertical-rl", tt.orientation
				layer = verticalTextLayer(r, style, tt.orientation == sideways, "1 2")
			}
			layer.Box.X, layer.Box.Y = 40, 40
			layer.TextEmphasisMark, layer.TextEmphasisOver, layer.TextEmphasisColor = mark, true, css.Color{A: 1}
			r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
			return target
		}
		if small, capital := paint("normal", strings.ToLower(tt.capital), "80px"), paint("normal", tt.capital, "80px"); bytes.Equal(small.Pix, capital.Pix) {
			t.Errorf("%s: %q is painted as its small letter is", tt.orientation, tt.capital)
		}
		for _, subpixel := range []bool{true, false} {
			for _, size := range []string{"80px", "35px", "32px", "27px", "22px", "20px", "17px"} {
				restore := text.SetSubpixelPositioning(subpixel)
				got, want := paint("small-caps", tt.mark, size), paint("normal", tt.capital, size)
				restore()
				if !bytes.Equal(got.Pix, want.Pix) {
					t.Errorf("%s, subpixel positioning %v, %s: the mark %q in small caps is not painted as %q is", tt.orientation, subpixel, size, tt.mark, tt.capital)
				}
			}
		}
	}
}
