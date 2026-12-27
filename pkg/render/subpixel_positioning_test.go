package render

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	"mazarin/textshape"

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
