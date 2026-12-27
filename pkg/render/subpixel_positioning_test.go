package render

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"mazarin/textshape"

	"louis14/pkg/css"
	"louis14/pkg/text"
)

// setSubpixelPositioning sets text.SubpixelPositioning for the rest of the
// test.
func setSubpixelPositioning(t *testing.T, on bool) {
	t.Helper()
	before := text.SubpixelPositioning()
	t.Cleanup(func() { text.SetSubpixelPositioning(before) })
	text.SetSubpixelPositioning(on)
}

// inBothSettings runs test with subpixel positioning and without it.
func inBothSettings(t *testing.T, test func(t *testing.T, on bool)) {
	t.Helper()
	for _, on := range []bool{true, false} {
		t.Run(fmt.Sprintf("subpixel positioning %v", on), func(t *testing.T) {
			setSubpixelPositioning(t, on)
			test(t, on)
		})
	}
}

// serifAt is the style of serif20 at a font size.
func serifAt(size string) map[string]string {
	return map[string]string{"font-family": "serif", "font-size": size}
}

// A text is as wide as layout made it however it is painted, in both settings:
// from the glyphs of layout's shape result, and as a string that is shaped
// again. Without subpixel positioning the string's glyphs are where those of
// the result are, all at whole pixels from the text's start; the rasterizer,
// which does not round, draws only strings with it.
func TestDrawTextRuns_AdvancesAsLayoutDoes(t *testing.T) {
	const x, y = 10.25, 30
	for _, size := range []string{"13.3px", "16px", "20.4px", "20.6px"} {
		for _, content := range []string{"AVATAR To", "AVA人人To"} {
			t.Run(size+" "+content, func(t *testing.T) {
				inBothSettings(t, func(t *testing.T, on bool) {
					r, rec, _ := recordingRenderer(t)
					layer := shapedTextLayer(r, serifAt(size), content)
					result := layer.Box.TextShapeResult
					fontID, in := r.fontIDForLayer(layer), layer.featureInputs()
					if width := r.measureTextStr(content, fontID, in); width != result.Width {
						t.Errorf("paint measures %v, want layout's width %v", width, result.Width)
					}
					if whole := result.Width == math.Trunc(result.Width); whole == on {
						t.Errorf("layout's width is %v", result.Width)
					}
					want := wantGlyphRuns(r, layer, x, y)
					drawWholeResult(r, layer, x, y)
					if !reflect.DeepEqual(rec.glyphRuns, want) {
						t.Errorf("the shape result is drawn as %+v, want %+v", rec.glyphRuns, want)
					}
					rec.glyphRuns = nil
					r.drawTextRuns(r.dc, content, fontID, x, y, in)
					if on {
						if len(rec.strings) != len(result.Runs) || len(rec.glyphRuns) != 0 {
							t.Errorf("the string is drawn as strings %q and glyphs %+v, want a string for each font", rec.strings, rec.glyphRuns)
						}
						return
					}
					if len(rec.strings) != 0 || !reflect.DeepEqual(rec.glyphRuns, want) {
						t.Errorf("the string is drawn as strings %q and glyphs %+v, want %+v", rec.strings, rec.glyphRuns, want)
					}
				})
			})
		}
	}
}

// One renderer follows the setting from one text to the next.
func TestMeasureTextStr_SubpixelPositioningBothWays(t *testing.T) {
	r, _, _ := recordingRenderer(t)
	for _, on := range []bool{true, false, true, false, true} {
		setSubpixelPositioning(t, on)
		layer := shapedTextLayer(r, serifAt("16px"), "World")
		want := 39.609375
		if !on {
			want = 39
		}
		if got := r.measureTextStr("World", r.fontIDForLayer(layer), layer.featureInputs()); got != want {
			t.Errorf("subpixel positioning %v: the text is %v wide, want %v", on, got, want)
		}
	}
}

// The background of a selected line break is as wide as a space of the text.
func TestWidenForSoftLineBreak_WidthOfASpace(t *testing.T) {
	inBothSettings(t, func(t *testing.T, on bool) {
		r, _, _ := recordingRenderer(t)
		layer := shapedTextLayer(r, serifAt("17px"), " ")
		p := &highlightPainter{r: r, layer: layer, fontID: r.fontIDForLayer(layer)}
		want := layer.Box.TextShapeResult.Width
		if whole := want == math.Trunc(want); whole == on {
			t.Errorf("a space is %v wide in layout", want)
		}
		if _, extent := p.widenForSoftLineBreak(0, 0); extent != want {
			t.Errorf("the line break is %v wide, want %v", extent, want)
		}
	})
}

// Without subpixel positioning the clusters of an upright text are drawn where
// the glyphs of its shape result are, which HarfBuzz centers on the central
// baseline by a whole number of pixels.
func TestDrawUprightClusters_WholePixels(t *testing.T) {
	setSubpixelPositioning(t, false)
	for _, size := range []string{"16px", "17px", "20.4px", "20.6px"} {
		t.Run(size, func(t *testing.T) {
			r, rec, _ := recordingRenderer(t)
			layer := verticalTextLayer(r, map[string]string{"font-size": size, "writing-mode": "vertical-rl", "text-orientation": "upright"}, false, "aWix人")
			const x, y = 40, 8
			drawWholeResult(r, layer, x, y)
			want := slices.Clone(rec.placed)
			rec.placed = nil
			content := layer.Box.Text
			r.drawUprightClusters(r.dc, layer, uprightVerticalClusters(layer, content, r.fontOfLayer(layer)), r.fontIDForLayer(layer), x, y, textshape.Point{})
			if len(want) != 5 || len(rec.placed) != 5 {
				t.Fatalf("%d glyphs from the shape result and %d from strings %q, want 5", len(want), len(rec.placed), rec.strings)
			}
			for i, got := range rec.placed {
				if got.glyph != want[i].glyph || !near(got.at, want[i].at) {
					t.Errorf("glyph %d: %+v, want %+v", i, got, want[i])
				}
			}
		})
	}
}

// What the font's positioning moves an upright glyph by counts once, where the
// features of the @font-face rule, which layout does not shape with, make paint
// draw strings: halt moves the horizontal form of an opening bracket half an em
// to the left.
func TestDrawUprightClusters_PositionedOnce(t *testing.T) {
	setSubpixelPositioning(t, false)
	const x, y = 60, 8
	for _, size := range []string{"20px", "20.6px"} {
		r, rec, _ := recordingRenderer(t)
		useFacesFrom(r, repoFontFetcher, faceOf(css.FontFaceRule{Family: "LOU662-Halt", FeatureSettings: `"halt" 1, "vert" 0`}, halvingFont))
		layer := verticalTextLayer(r, map[string]string{"font-family": "LOU662-Halt", "font-size": size, "writing-mode": "vertical-rl", "text-orientation": "upright"}, false, "（")
		content := layer.Box.Text
		plain := layer.Box.TextShapeResult.Runs[0].Glyphs[0].OffsetX
		halt := []textshape.FontFeature{{Tag: [4]byte{'h', 'a', 'l', 't'}, Value: 1}, {Tag: [4]byte{'v', 'e', 'r', 't'}, Value: 0}}
		layer.Box.TextShapeResult = r.fontOfLayer(layer).ShapeUprightVertical(content, layer.FontSize, halt)
		if moved := layer.Box.TextShapeResult.Runs[0].Glyphs[0].OffsetX - plain; moved > -10 {
			t.Fatalf("test premise: at %s halt moves the glyph by %v", size, moved)
		}
		drawWholeResult(r, layer, x, y)
		r.drawUprightClusters(r.dc, layer, uprightVerticalClusters(layer, content, r.fontOfLayer(layer)), r.fontIDForLayer(layer), x, y, textshape.Point{})
		if len(rec.placed) != 2 {
			t.Fatalf("%d glyphs drawn, want one from the shape result and one from the string", len(rec.placed))
		}
		if want, got := rec.placed[0], rec.placed[1]; got.glyph != want.glyph || got.at.X != want.at.X {
			t.Errorf("%s: the string's glyph is %+v, want %+v", size, got, want)
		}
	}
}

// A cluster whose string starts with another glyph than its shape result, as a
// vowel sign that goes before its consonant does, is centered on the central
// baseline by a whole number of pixels too, half a pixel going to the left as in
// a shape result.
func TestUprightClusterX_ReorderedClusterWholePixels(t *testing.T) {
	setSubpixelPositioning(t, false)
	fontPath := filepath.Join("..", "..", "fonts", "NotoSansDevanagari-Regular.ttf")
	const cluster = "\u0915\u093f"
	odd := 0
	for size := 16.0; size < 24; size++ {
		r, _, _ := recordingRenderer(t)
		if _, ok := text.UprightVerticalOffsetX(cluster, fontPath, size, nil); ok {
			t.Fatalf("test premise: at %vpx the string and the shape result start alike", size)
		}
		fontID := r.openFont(fontPath, size)
		width := r.measureTextStr(cluster, fontID, fontFeatureInputs{})
		if math.Mod(width, 2) == 1 {
			odd++
		}
		x := r.uprightClusterX(cluster, fontPath, nil, fontID, size, fontFeatureInputs{})
		if got, want := x-verticalBaselineXOffset(fontPath, size, nil), -math.Ceil(width/2); got != want {
			t.Errorf("%vpx: a cluster %v wide starts at %v, want %v", size, width, got, want)
		}
	}
	if odd == 0 {
		t.Fatal("test premise: no cluster is an odd number of pixels wide")
	}
}

// Text in a font that font-size-adjust sizes has the advances of its own size
// when the renderer has opened the same font at that size in whole pixels for
// other text, which gives the two one font ID.
func TestFontSizeAdjustFallbackFont_WholePixelsOfItsSize(t *testing.T) {
	setSubpixelPositioning(t, false)
	const size, content = 50, "AVAVAVAVAV"
	r, layers, fonts := fontFacePage(t, fmt.Sprintf(`<!DOCTYPE html><style>
@font-face { font-family: LOU662-Adjust; src: url(ahem-ex-500.otf); unicode-range: U+20; }
</style><div style="font: %vpx LOU662-Adjust, serif; font-size-adjust: 0.25">%s</div>`, size, content))
	serif, layer := serifFont(fonts), layers[content]
	ownSize := sizeForXHeight(serif, size, 0.25)
	if wide := serif.Shape(content, nil, math.Round(ownSize), nil).Width; wide == layer.Box.Width {
		t.Fatalf("test premise: the text is %v wide at %vpx and at the size rounded", wide, ownSize)
	}
	r.openFont(serif.PrimaryFontPath(), math.Round(ownSize))
	if got, want := paintedWidth(r, layer, content), layer.Box.Width; got != want {
		t.Errorf("the text is painted %v wide, want layout's %v", got, want)
	}
}

// unshapingLayout is a TextLayout that cannot shape.
type unshapingLayout struct{ textshape.TextLayout }

func (unshapingLayout) ShapeText(textshape.ShapingParams) (textshape.ShapedRun, error) {
	return textshape.ShapedRun{}, errors.New("no shaping")
}

// A string that cannot be shaped is left to the rasterizer, as with subpixel
// positioning: it does not disappear.
func TestDrawTextRuns_StringThatDoesNotShape(t *testing.T) {
	inBothSettings(t, func(t *testing.T, on bool) {
		r, rec, _ := recordingRenderer(t)
		layer := shapedTextLayer(r, serifAt("16px"), "World")
		fontID, in := r.fontIDForLayer(layer), layer.featureInputs()
		want := r.dc.MeasureText("World", fontID)
		shared := text.SharedTextLayout()
		defer text.SetTextLayout(shared)
		text.SetTextLayout(unshapingLayout{shared})
		r.drawTextRuns(r.dc, "World", fontID, 10, 30, in)
		if !slices.Equal(rec.strings, []string{"World"}) {
			t.Errorf("drawn as strings %q and glyphs %+v, want one string", rec.strings, rec.glyphRuns)
		}
		if got := r.measureTextStr("World", fontID, in); got != want {
			t.Errorf("the text is %v wide, want %v", got, want)
		}
	})
}
