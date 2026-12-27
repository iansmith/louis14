package render

import (
	"bytes"
	"image"
	"os"
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/layout"
	"louis14/pkg/text"
	"mazarin/textshape"
)

// TestShapingFeatures_UprightVertical: an upright character of a vertical
// line is drawn with the shaper's vertical default, vert, ahead of every
// feature of the face and the style, so either may override it: the order
// HarfBuzz builds for the top-to-bottom buffer layout shaped
// (go-text/typesetting v0.3.4 harfbuzz/ot_shape.go:259-277). The layer's
// horizontal inputs are unchanged, and the list is built once, not for each
// character the paint loop draws.
func TestShapingFeatures_UprightVertical(t *testing.T) {
	for _, tc := range []struct {
		name       string
		style      map[string]string
		horizontal []textshape.FontFeature
	}{
		{"no features", map[string]string{"font-family": "LOU465-Plain"}, nil},
		{
			"font-feature-settings",
			map[string]string{"font-family": "LOU465-Plain", "font-feature-settings": `"vert" 2`},
			[]textshape.FontFeature{feature("vert", 2)},
		},
		{
			"@font-face descriptor",
			map[string]string{"font-family": "LOU465-FFS", "font-feature-settings": `"liga" 0`},
			[]textshape.FontFeature{feature("vert", 0), feature("onum", 1), feature("liga", 0)},
		},
	} {
		// A renderer for each case: opening the descriptor face changes
		// how shapeFeatures resolves every later list.
		r := descriptorTestRenderer(t, `"vert" 0, "onum" 1`)
		layer := layerWithStyle(tc.style)
		fontID := r.fontIDForLayer(layer)
		if fontID < 0 {
			t.Fatalf("%s: the font did not open", tc.name)
		}
		want := append([]textshape.FontFeature{feature("vert", 1)}, tc.horizontal...)
		if got := r.shapeFeatures(fontID, layer.uprightVerticalFeatureInputs()); !slices.Equal(got, want) {
			t.Errorf("%s: upright vertical features = %v, want %v", tc.name, got, want)
		}
		if got := r.shapeFeatures(fontID, layer.featureInputs()); !slices.Equal(got, tc.horizontal) {
			t.Errorf("%s: horizontal features = %v, want %v", tc.name, got, tc.horizontal)
		}
		if allocs := testing.AllocsPerRun(100, func() {
			r.shapeFeatures(fontID, layer.uprightVerticalFeatureInputs())
		}); allocs != 0 {
			t.Errorf("%s: shapeFeatures allocates %v times per call for upright vertical text, want 0", tc.name, allocs)
		}
	}
}

// paintUpright paints the fragment text s, of bidiLevel, upright in a
// vertical line, in the font file that fetch reads, with the
// font-feature-settings value settings ("" for none), and returns the pixels.
func paintUpright(t *testing.T, file string, fetch text.FontFetcher, s, settings string, bidiLevel int) []byte {
	t.Helper()
	const size = 64
	target := image.NewRGBA(image.Rect(0, 0, 4*size, 6*size))
	r := NewRendererForImage(target)
	useFacesFrom(r, fetch, faceOf(css.FontFaceRule{Family: "LOU1231"}, file))
	t.Cleanup(r.closeTempFonts)
	style := css.NewStyle()
	for k, v := range map[string]string{
		"font-family": "LOU1231", "font-size": "64px", "writing-mode": "vertical-rl", "text-orientation": "upright",
	} {
		style.Properties[k] = v
	}
	if settings != "" {
		style.Properties["font-feature-settings"] = settings
	}
	layer := newPaintLayer(&layout.Box{
		Style: style, Text: s, X: 8, Y: 8, Width: 2 * size, Height: 5 * size, IsVerticalText: true, BidiLevel: bidiLevel,
	})
	r.drawTextSegment(layer, textProperOnly, spaceSkipWidths{})
	return target.Pix
}

// paintUprightFancy is paintUpright in WPT's FontWithFancyFeatures.otf.
func paintUprightFancy(t *testing.T, s, settings string) []byte {
	t.Helper()
	return paintUpright(t, "FontWithFancyFeatures.otf", func(url string) ([]byte, error) {
		return os.ReadFile("../visualtest/testdata/wpt-css3/css-fonts/support/fonts/" + url)
	}, s, settings, 0)
}

// TestDrawUprightVerticalText_DrawsTheVertGlyph (css-fonts/font-default-04):
// the upright paint loop draws the glyph the top-to-bottom shape chose. In
// FontWithFancyFeatures.otf "A" is a check mark and "Å" and "人" are
// crosses; vert substitutes the check mark for "Å", and for "人" as its
// second alternate. Blink paints the glyphs of the shape result layout
// made, shaped top to bottom (HarfBuzzDirection, platform/fonts/shaping/
// harfbuzz_shaper.cc:250-260 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDrawUprightVerticalText_DrawsTheVertGlyph(t *testing.T) {
	check := paintUprightFancy(t, "A", "")
	cross := paintUprightFancy(t, "B", "")
	if bytes.Equal(check, cross) || bytes.Equal(check, make([]byte, len(check))) {
		t.Fatal("test premise: A and B paint two different glyphs")
	}
	for _, tc := range []struct {
		text, settings string
		want           []byte
		wantName       string
	}{
		{"Å", "", check, "the check mark"},
		{"Å", `"vert" 1`, check, "the check mark"},
		{"Å", `"vert" 0`, cross, "the cross"},
		{"Å", `"vert" 2`, cross, "the cross"},
		{"人", "", cross, "the cross"},
		{"人", `"vert" 2`, check, "the check mark"},
		{"人", `"vert" 0`, cross, "the cross"},
	} {
		if got := paintUprightFancy(t, tc.text, tc.settings); !bytes.Equal(got, tc.want) {
			t.Errorf("upright %q with font-feature-settings %q does not paint %s", tc.text, tc.settings, tc.wantName)
		}
	}
}

// TestDrawUprightVerticalText_DrawsEachClusterOnce: the upright paint loop
// draws a cluster of the top-to-bottom shape in one cell, not one cell for
// each of its characters: Blink paints the glyphs of the shape result
// (ShapeResultBloberizer::FillGlyphsNG, platform/fonts/shaping/
// shape_result_bloberizer.cc:520-560 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). "ffi" with an author ligature
// feature is the one glyph of U+FB03 in Noto Serif, and a letter with its
// combining mark is the glyph of the precomposed letter.
func TestDrawUprightVerticalText_DrawsEachClusterOnce(t *testing.T) {
	paint := func(s, settings string) []byte {
		return paintUpright(t, "NotoSerif-Regular.ttf", repoFontFetcher, s, settings, 0)
	}
	for _, tc := range []struct{ name, text, settings, same string }{
		{"author ligature", "ffi", `"liga" 1`, "\uFB03"},
		{"combining mark", "e\u0301", "", "\u00E9"},
	} {
		// A second character follows the cluster, in the next cell.
		want := paint(tc.same+"x", tc.settings)
		if bytes.Equal(want, paint(tc.same, tc.settings)) {
			t.Fatalf("%s: test premise: %+q paints the same with and without an x after it", tc.name, tc.same)
		}
		if got := paint(tc.text+"x", tc.settings); !bytes.Equal(got, want) {
			t.Errorf("%s: upright %+q does not paint as %+q does", tc.name, tc.text+"x", tc.same+"x")
		}
	}
}

// The parts of a fragment that is cut inside a cluster, as a highlight cuts it,
// have cells for all of their characters.
func TestUprightVerticalClusters_PartsOfACluster(t *testing.T) {
	for _, tc := range []struct{ name, text, settings string }{
		{"author ligature", "xffix", `"liga" 1`},
		{"combining mark", "xe\u0301x", "normal"},
	} {
		r, _, _ := recordingRenderer(t)
		useFace(r, css.FontFaceRule{Family: "LOU1577"}, "NotoSerif-Regular.ttf")
		layer := uprightTextLayer(r, map[string]string{
			"font-family": "LOU1577", "font-size": "40px", "writing-mode": "vertical-rl", "text-orientation": "upright",
			"font-feature-settings": tc.settings,
		}, tc.text)
		font := r.fontOfLayer(layer)
		if n := len(layer.Box.TextShapeResult.Clusters()); n != 3 {
			t.Fatalf("%s: %d clusters, want 3", tc.name, n)
		}
		for cut := range tc.text {
			for _, part := range []PaintLayer{layer.textPart(0, cut), layer.textPart(cut, len(tc.text))} {
				var got string
				for _, c := range uprightVerticalClusters(&part, part.Box.Text, font) {
					got += c.text
				}
				if got != part.Box.Text {
					t.Errorf("%s: the part %+q has cells for %+q", tc.name, part.Box.Text, got)
				}
			}
		}
	}
}

// TestDrawUprightVerticalText_RightToLeftClusters: a right-to-left
// fragment is drawn in visual order, and its clusters are those of its text's
// logical order, the order layout shaped it in: a combining mark belongs to
// the letter before it in the text, which follows it down the line. Logical
// "ae", U+0301, "b" right to left reads b, é, a down the line. Blink shapes
// the logical text bottom to top (RangeContext::HarfBuzzDirection's
// HB_DIRECTION_REVERSE, platform/fonts/shaping/harfbuzz_shaper.cc:250-260 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDrawUprightVerticalText_RightToLeftClusters(t *testing.T) {
	paint := func(s string, bidiLevel int) []byte {
		return paintUpright(t, "NotoSerif-Regular.ttf", repoFontFetcher, s, "", bidiLevel)
	}
	const logical, same = "ae\u0301b", "b\u00E9a"
	want := paint(same, 0)
	if bytes.Equal(want, paint("bea", 0)) {
		t.Fatal("test premise: the accent of U+00E9 is painted")
	}
	if got := paint(logical, 1); !bytes.Equal(got, want) {
		t.Errorf("right-to-left %+q does not paint as %+q does top to bottom", logical, same)
	}
}
