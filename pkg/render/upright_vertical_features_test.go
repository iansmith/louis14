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

// paintUprightFancy paints s upright in a vertical line, in WPT's
// FontWithFancyFeatures.otf with the font-feature-settings value settings
// ("" for none), and returns the pixels.
func paintUprightFancy(t *testing.T, s, settings string) []byte {
	t.Helper()
	const size = 64
	target := image.NewRGBA(image.Rect(0, 0, size+16, size+16))
	r := NewRendererForImage(target)
	src := []css.FontFaceSrcValue{{URL: css.CSSURIValue{Data: css.URLData{Relative: "FontWithFancyFeatures.otf", Absolute: "FontWithFancyFeatures.otf"}}}}
	r.SetFonts(text.DefaultFontConfig().WithUserFontFaces([]css.FontFaceRule{
		{Family: "LOU1231-Fancy", Src: src, Weight: "normal", Style: "normal"},
	}, func(url string) ([]byte, error) {
		return os.ReadFile("../visualtest/testdata/wpt-css3/css-fonts/support/fonts/" + url)
	}))
	t.Cleanup(r.closeTempFonts)
	style := css.NewStyle()
	for k, v := range map[string]string{
		"font-family": "LOU1231-Fancy", "font-size": "64px", "writing-mode": "vertical-rl", "text-orientation": "upright",
	} {
		style.Properties[k] = v
	}
	if settings != "" {
		style.Properties["font-feature-settings"] = settings
	}
	layer := newPaintLayer(&layout.Box{Style: style, Text: s, X: 8, Y: 8, Width: size, Height: size, IsVerticalText: true})
	r.drawTextSegment(layer, textProperOnly)
	return target.Pix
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
