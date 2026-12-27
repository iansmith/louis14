package text

import (
	"os"
	"slices"
	"testing"

	"louis14/pkg/geometry/layoutunit"
	"mazarin/textshape"
)

// fancyFeaturesFont registers WPT's FontWithFancyFeatures.otf (css-fonts/
// font-default-04) and returns a Font of it and its path. Glyph 1, "A", is
// a check mark; "Å" (glyph 66) and "人" (glyph 127) are crosses. Its vert
// feature substitutes glyph 1 for "Å", and for "人" as the feature's second
// alternate.
func fancyFeaturesFont(t *testing.T) (*Font, string) {
	t.Helper()
	fr := NewFontRegistry()
	path := registerTestFace(t, fr, "LOU1231-Fancy", "FontWithFancyFeatures.otf", func(url string) ([]byte, error) {
		return os.ReadFile("../visualtest/testdata/wpt-css3/css-fonts/support/fonts/" + url)
	})
	f := configWithRegistry(fr).NewFontForPath(path)
	if got, want := glyphIDs(f.Shape("Å人", nil, 64, nil)), []uint32{fancyARingGlyph, fancyIdeographGlyph}; !slices.Equal(got, want) {
		t.Fatalf("test premise: horizontal glyphs of Å人 = %v, want %v", got, want)
	}
	return f, path
}

const (
	fancyCheckGlyph     = 1
	fancyARingGlyph     = 66
	fancyIdeographGlyph = 127
)

func glyphIDs(r *ShapeResult) []uint32 {
	var ids []uint32
	for _, run := range r.Runs {
		for _, g := range run.Glyphs {
			ids = append(ids, g.Glyph)
		}
	}
	return ids
}

// uprightVerticalFeatureCases are font-default-04's cases, the glyphs a
// top-to-bottom buffer of "Å人" shapes to: HarfBuzz enables vert for a
// vertical buffer before it adds the caller's features, so the author's
// value of vert replaces the default (go-text/typesetting v0.3.4 harfbuzz/ot_shape.go:259-277,
// the port of hb-ot-shape.cc's collect_features).
var uprightVerticalFeatureCases = []struct {
	name     string
	features []textshape.FontFeature
	want     []uint32
}{
	{"no features", nil, []uint32{fancyCheckGlyph, fancyIdeographGlyph}},
	{"vert 1", []textshape.FontFeature{ff("vert", 1)}, []uint32{fancyCheckGlyph, fancyIdeographGlyph}},
	{"vert 2", []textshape.FontFeature{ff("vert", 2)}, []uint32{fancyARingGlyph, fancyCheckGlyph}},
	{"vert 0", []textshape.FontFeature{ff("vert", 0)}, []uint32{fancyARingGlyph, fancyIdeographGlyph}},
	{"vert 0 after another feature", []textshape.FontFeature{ff("liga", 0), ff("vert", 0)}, []uint32{fancyARingGlyph, fancyIdeographGlyph}},
}

// Upright vertical text is shaped top to bottom with the style's features:
// the shaper's own vert applies, and the author's font-feature-settings
// value of vert overrides it. Blink adds no vert itself: ShapeRange sets
// the buffer direction (HarfBuzzDirection, platform/fonts/shaping/
// harfbuzz_shaper.cc:250-260; hb_buffer_set_direction, :341) and hands the
// description's features to hb_shape_full (:324-352), all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestShapeUprightVerticalAppliesFeatures(t *testing.T) {
	f, _ := fancyFeaturesFont(t)
	for _, tc := range uprightVerticalFeatureCases {
		if got := glyphIDs(f.ShapeUprightVertical("Å人", 64, tc.features)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: upright glyphs of Å人 = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Paint draws an upright character as a string shaped left to right with
// UprightVerticalFeatures of the style's features: the glyphs are those of
// the top-to-bottom shape layout measured. This shapes in the text's own
// script, where mazarin's draw shapes every string as Latin; pkg/render's
// TestDrawUprightVerticalText_DrawsTheVertGlyph checks the painted glyph.
func TestUprightVerticalFeaturesSelectTopToBottomGlyphs(t *testing.T) {
	f, _ := fancyFeaturesFont(t)
	for _, tc := range uprightVerticalFeatureCases {
		for _, s := range []string{"Å", "人", "A"} {
			want := glyphIDs(f.ShapeUprightVertical(s, 64, tc.features))
			if got := glyphIDs(f.Shape(s, nil, 64, UprightVerticalFeatures(tc.features))); !slices.Equal(got, want) {
				t.Errorf("%s: %q drawn with UprightVerticalFeatures is glyph %v, want the upright shape's %v", tc.name, s, got, want)
			}
		}
	}
}

// UprightVerticalFeatures leaves the caller's list alone: a paint layer's
// feature lists are shared by every text it draws.
func TestUprightVerticalFeaturesDoesNotAliasInput(t *testing.T) {
	features := append(make([]textshape.FontFeature, 0, 4), ff("liga", 0))
	got := UprightVerticalFeatures(features)
	if want := []textshape.FontFeature{ff("vert", 1), ff("liga", 0)}; !slices.Equal(got, want) {
		t.Errorf("UprightVerticalFeatures = %v, want %v", got, want)
	}
	if features[0] != ff("liga", 0) {
		t.Errorf("input list changed: %v", features)
	}
}

// The upright measurements are those of the upright shape with the same
// features. The font cannot tell a dropped feature list apart here: it has
// no vmtx, so every glyph advances by the height fallback.
func TestUprightVerticalMeasurementsAgreeWithShape(t *testing.T) {
	f, path := fancyFeaturesFont(t)
	features := []textshape.FontFeature{ff("vert", 2)}
	shaped := f.ShapeUprightVertical("Å人", 64, features)
	advances := f.UprightVerticalAdvances("Å人", 64, features)
	var sum float64
	for _, a := range advances {
		sum += a
	}
	if len(advances) != 2 || sum != shaped.Width {
		t.Errorf("Font.UprightVerticalAdvances = %v, want two advances that sum to %v", advances, shaped.Width)
	}
	if got := UprightVerticalAdvances("Å人", 64, path, features); !slices.Equal(got, advances) {
		t.Errorf("UprightVerticalAdvances = %v, want %v", got, advances)
	}
	if got, want := f.MeasureTextVertical("Å人", 64, features), layoutunit.FromFloat64Ceil(sum); got != want {
		t.Errorf("MeasureTextVertical = %v, want %v", got, want)
	}
}

// notoSerifUpright returns a Font of the bundled Noto Serif and the upright
// advance of each of its glyphs at size: it has no vmtx.
func notoSerifUpright(t *testing.T, size float64) (*Font, float64) {
	t.Helper()
	serif := bundled("NotoSerif-Regular.ttf")
	h := UprightVerticalAdvances("f", size, serif, nil)[0]
	if h <= 0 {
		t.Fatalf("test premise: Noto Serif's upright advance = %v, want > 0", h)
	}
	return DefaultFontConfig().NewFontForPath(serif), h
}

// ascentFallback is the vertical origin of every glyph of a font without
// vertical metrics: the font's rounded ascent (ascentDescentWithHacks).
func ascentFallback(fontPath string, size float64) float64 {
	ascent, _ := ascentDescentWithHacks(typefaceForPath(fontPath), size)
	return ascent
}

// A cluster of a shape result is the characters its glyphs stand for
// together, with the glyphs' advance (ShapeResult::ForEachGraphemeClusters,
// platform/fonts/shaping/shape_result.cc:872-955 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An author ligature feature
// makes one cluster of "ffi" in Noto Serif, where the top-to-bottom shape
// has no ligatures of its own, and a base letter and its combining mark are
// one cluster.
func TestShapeResultClusters_UprightVertical(t *testing.T) {
	const size = 20
	f, h := notoSerifUpright(t, size)
	// Noto Serif has no vhea: every glyph's vertical origin is its ascent.
	serif := bundled("NotoSerif-Regular.ttf")
	o := ascentFallback(serif, size)
	liga := []textshape.FontFeature{ff("liga", 1)}
	cell := func(start, end int) ShapeResultCluster {
		return ShapeResultCluster{Start: start, End: end, Advance: h, OffsetY: o, FontPath: serif}
	}
	for _, tc := range []struct {
		name, text string
		features   []textshape.FontFeature
		want       []ShapeResultCluster
	}{
		{"empty", "", nil, nil},
		{"no features", "ffi", nil, []ShapeResultCluster{cell(0, 1), cell(1, 2), cell(2, 3)}},
		{"liga 1", "ffi", liga, []ShapeResultCluster{cell(0, 3)}},
		{"liga 1, then a letter", "ffix", liga, []ShapeResultCluster{cell(0, 3), cell(3, 4)}},
		{"combining mark", "e\u0301x", nil, []ShapeResultCluster{cell(0, 3), cell(3, 4)}},
	} {
		if got := f.ShapeUprightVertical(tc.text, size, tc.features).Clusters(); !slices.Equal(got, tc.want) {
			t.Errorf("%s: clusters of %q = %v, want %v", tc.name, tc.text, got, tc.want)
		}
	}
}

// The clusters are in the text's order whatever the run's direction.
func TestShapeResultClusters_RightToLeft(t *testing.T) {
	serif := bundled("LiberationSerif-Regular.ttf")
	f := DefaultFontConfig().NewFontForPath(serif)
	const size, alef, bet = 20, "\u05D0", "\u05D1"
	rtl := func(s string) *ShapeResult {
		return f.Shape(s, []DirectionRun{{Start: 0, End: len(s), RTL: true}}, size, nil)
	}
	a, b := rtl(alef).Width, rtl(bet).Width
	if a <= 0 || b <= 0 || a == b {
		t.Fatalf("test premise: alef and bet advance by %v and %v, want two different advances", a, b)
	}
	if got, want := rtl(alef+bet).Clusters(), []ShapeResultCluster{{Start: 0, End: 2, Advance: a, FontPath: serif}, {Start: 2, End: 4, Advance: b, FontPath: serif}}; !slices.Equal(got, want) {
		t.Errorf("clusters = %v, want %v", got, want)
	}
}

// The upright width is that of the shape with the features, and each
// feature list has its own cached width: "ffi" is three advances, and one
// with an author ligature feature.
func TestMeasureTextVerticalTakesFeatures(t *testing.T) {
	const size = 20
	f, advance := notoSerifUpright(t, size)
	h := layoutunit.FromFloat64Ceil(advance)
	if got, want := f.MeasureTextVertical("ffi", size, nil), h.Add(h).Add(h); got != want {
		t.Errorf("MeasureTextVertical(ffi) = %v, want %v", got, want)
	}
	if got := f.MeasureTextVertical("ffi", size, []textshape.FontFeature{ff("liga", 1)}); got != h {
		t.Errorf("MeasureTextVertical(ffi, liga 1) = %v, want %v", got, h)
	}
}
