package text

import (
	"testing"

	"louis14/pkg/css"
)

// sizeAdjustFace registers Ahem under a @font-face rule with the given
// size-adjust descriptor (and any further descriptors) and returns the
// face's path.
func sizeAdjustFace(t *testing.T, fr *FontRegistry, descriptors string) string {
	t.Helper()
	ss, err := css.ParseStylesheet(`@font-face { font-family: custom-font; src: url(ahem.ttf); `+descriptors+` }`, nil)
	if err != nil || len(ss.FontFaces) != 1 {
		t.Fatalf("ParseStylesheet: %v, %d faces", err, len(ss.FontFaces))
	}
	return mustRegister(t, fr, ss.FontFaces[0], "ahem.ttf", selectionFetcher(t))
}

// TestFontFaceSizeAdjust: the size-adjust descriptor of @font-face scales
// the size the face is instantiated at, so its glyph advances and every
// metric read from it (ascent, descent, line spacing, x-height) scale with
// it. Mirrors CSSFontFace::GetFontData applying
// FontDescription::SizeAdjustedFontDescription before the font is made
// (core/css/css_font_face.cc:141-145, platform/fonts/font_description.cc:
// 292-306 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Ahem's glyphs are 1em
// squares, with ascent 0.8em, descent 0.2em and x-height 0.8em.
func TestFontFaceSizeAdjust(t *testing.T) {
	fr := NewFontRegistry()
	for _, tc := range []struct {
		descriptors string
		wantEm      float64 // the size the face is instantiated at for 20px
	}{
		{"", 20},
		{"size-adjust: 100%;", 20},
		{"size-adjust: 50%;", 10},
		{"size-adjust: 150%;", 30},
		// Negative: the descriptor is invalid and dropped.
		{"size-adjust: -50%;", 20},
	} {
		path := sizeAdjustFace(t, fr, tc.descriptors)
		if w, _ := MeasureText("0", 20, path, nil); w.Float64() != tc.wantEm {
			t.Errorf("%q: advance of \"0\" at 20px = %v, want %v", tc.descriptors, w.Float64(), tc.wantEm)
		}
		if got, want := FontAscentFromFont(20, path, fr), 0.8*tc.wantEm; got != want {
			t.Errorf("%q: ascent = %v, want %v", tc.descriptors, got, want)
		}
		if got, want := FontDescentFromFont(20, path, fr), 0.2*tc.wantEm; got != want {
			t.Errorf("%q: descent = %v, want %v", tc.descriptors, got, want)
		}
		if got := FontHeightFromFont(20, path, fr); got != tc.wantEm {
			t.Errorf("%q: line spacing = %v, want %v", tc.descriptors, got, tc.wantEm)
		}
		if got, want := FontXHeightFromFont(20, path), 0.8*tc.wantEm; got != want {
			t.Errorf("%q: x-height = %v, want %v", tc.descriptors, got, want)
		}
	}
}

// TestFontFaceSizeAdjustScalesMetricOverrides: ascent-, descent- and
// line-gap-override are fractions of the size the face is instantiated at,
// the size-adjusted one: SimpleFontData::PlatformInit multiplies them by
// platform_data_->size() (platform/fonts/simple_font_data.cc:169-170 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which CSSFontFace::GetFontData
// made from the size-adjusted description.
func TestFontFaceSizeAdjustScalesMetricOverrides(t *testing.T) {
	fr := NewFontRegistry()
	path := sizeAdjustFace(t, fr, "size-adjust: 50%; ascent-override: 100%; descent-override: 50%; line-gap-override: 20%;")
	if got := FontAscentFromFont(20, path, fr); got != 10 {
		t.Errorf("ascent = %v, want 10 (100%% of 10px)", got)
	}
	if got := FontDescentFromFont(20, path, fr); got != 5 {
		t.Errorf("descent = %v, want 5 (50%% of 10px)", got)
	}
	if got := FontHeightFromFont(20, path, fr); got != 17 {
		t.Errorf("line spacing = %v, want 17 (10 + 5 + 2)", got)
	}
}

// TestFontSizeAdjustPreemptsSizeAdjustDescriptor: for a style with a
// font-size-adjust other than none, a face's size-adjust descriptor has no
// effect: the face is instantiated at the style's (font-size-adjusted) size.
// Mirrors FontDescription::SizeAdjustedFontDescription returning the
// description as it is when HasSizeAdjust() (platform/fonts/
// font_description.cc:297-298 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFontSizeAdjustPreemptsSizeAdjustDescriptor(t *testing.T) {
	fc := DefaultFontConfig()
	fc.Registry = NewFontRegistry()
	sizeAdjustFace(t, fc.Registry, "size-adjust: 150%; ascent-override: 50%;")
	pathFor := func(fc FontConfig) string {
		return fc.FontPathForCovering("custom-font", weightOf(400), false, false, true, css.FontSynthesisStyleAuto, 'A')
	}
	for _, tc := range []struct {
		hasSizeAdjust           bool
		wantAdvance, wantAscent float64
	}{
		{false, 30, 15},
		{true, 20, 10},
	} {
		adjust := css.FontSizeAdjust{None: !tc.hasSizeAdjust, Value: 0.5}
		// 12.5px is the adjusted size the face, Ahem, gives a 20px style, so it
		// is the face's own too.
		path := pathFor(fc.WithFontSizeAdjust(adjust, 20, 12.5, css.FontOrientationHorizontal))
		if w, _ := MeasureText("A", 20, path, nil); w.Float64() != tc.wantAdvance {
			t.Errorf("font-size-adjust %t: advance of \"A\" at 20px = %v, want %v", tc.hasSizeAdjust, w.Float64(), tc.wantAdvance)
		}
		// The face's other descriptors stay.
		if got := FontAscentFromFont(20, path, fc.Registry); got != tc.wantAscent {
			t.Errorf("font-size-adjust %t: ascent = %v, want %v", tc.hasSizeAdjust, got, tc.wantAscent)
		}
	}
}
