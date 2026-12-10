package css

import "testing"

// TestMediaQueryEvaluatorMediaValues evaluates queries against media values
// other than the default screen's: MediaQueryEvaluator reads every feature
// from its MediaValues (media_query_evaluator.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestMediaQueryEvaluatorMediaValues(t *testing.T) {
	type change func(*MediaValues)
	cases := []struct {
		name   string
		change change
		query  string
		want   KleeneValue
	}{
		{"dark scheme", func(v *MediaValues) { v.PreferredColorScheme = PreferredColorSchemeDark }, "(prefers-color-scheme: dark)", KleeneTrue},
		{"dark scheme is not light", func(v *MediaValues) { v.PreferredColorScheme = PreferredColorSchemeDark }, "(prefers-color-scheme: light)", KleeneFalse},
		{"light scheme by default", nil, "(prefers-color-scheme: light)", KleeneTrue},

		{"print type", func(v *MediaValues) { v.MediaType = "print" }, "print", KleeneTrue},
		{"print is not screen", func(v *MediaValues) { v.MediaType = "print" }, "screen", KleeneFalse},
		{"print resolution is 300dpi", func(v *MediaValues) { v.MediaType = "print" }, "(resolution: 300dpi)", KleeneTrue},
		{"print cannot scroll", func(v *MediaValues) { v.MediaType = "print" }, "(overflow-block: paged)", KleeneTrue},
		{"print does not update", func(v *MediaValues) { v.MediaType = "print" }, "(update: none)", KleeneTrue},
		{"tv scans", func(v *MediaValues) { v.MediaType = "tv" }, "(scan: progressive)", KleeneTrue},
		{"tv does not interlace", func(v *MediaValues) { v.MediaType = "tv" }, "(scan: interlace)", KleeneFalse},
		{"resolution of no screen", func(v *MediaValues) { v.MediaType = "speech" }, "(resolution)", KleeneFalse},

		{"device pixel ratio 2", func(v *MediaValues) { v.DevicePixelRatio = 2 }, "(resolution: 2dppx)", KleeneTrue},
		{"device pixel ratio 2 in dpi", func(v *MediaValues) { v.DevicePixelRatio = 2 }, "(min-resolution: 192dpi)", KleeneTrue},
		{"device pixel ratio 2 is not 1", func(v *MediaValues) { v.DevicePixelRatio = 2 }, "(-webkit-device-pixel-ratio: 1)", KleeneFalse},
		{"dpcm compares to two decimals", func(v *MediaValues) { v.DevicePixelRatio = 1 }, "(resolution: 37.8dpcm)", KleeneTrue},
		{"dpcm above", func(v *MediaValues) { v.DevicePixelRatio = 1 }, "(resolution: 40dpcm)", KleeneFalse},

		{"monochrome device", func(v *MediaValues) { v.ColorBitsPerComponent, v.MonochromeBitsPerComponent = 0, 8 }, "(monochrome)", KleeneTrue},
		{"monochrome device has no colour", func(v *MediaValues) { v.ColorBitsPerComponent, v.MonochromeBitsPerComponent = 0, 8 }, "(color)", KleeneFalse},
		{"monochrome depth", func(v *MediaValues) { v.MonochromeBitsPerComponent = 8 }, "(min-monochrome: 2)", KleeneTrue},

		{"touch screen", func(v *MediaValues) {
			v.PrimaryPointerType, v.AvailablePointerTypes = PointerCoarseType, int(PointerCoarseType)
		}, "(pointer: coarse)", KleeneTrue},
		{"touch screen has no fine pointer", func(v *MediaValues) {
			v.PrimaryPointerType, v.AvailablePointerTypes = PointerCoarseType, int(PointerCoarseType)
		}, "(any-pointer: fine)", KleeneFalse},
		{"touch screen with a mouse", func(v *MediaValues) {
			v.PrimaryPointerType, v.AvailablePointerTypes = PointerCoarseType, int(PointerCoarseType|PointerFineType)
		}, "(any-pointer: fine)", KleeneTrue},
		{"no pointer", func(v *MediaValues) { v.PrimaryPointerType, v.AvailablePointerTypes = PointerNone, int(PointerNone) }, "(pointer)", KleeneFalse},
		{"no pointer, any-pointer", func(v *MediaValues) { v.PrimaryPointerType, v.AvailablePointerTypes = PointerNone, int(PointerNone) }, "(any-pointer: none)", KleeneTrue},
		{"no hover", func(v *MediaValues) { v.PrimaryHoverType, v.AvailableHoverTypes = HoverNone, int(HoverNone) }, "(hover: none)", KleeneTrue},
		{"no hover, boolean", func(v *MediaValues) { v.PrimaryHoverType, v.AvailableHoverTypes = HoverNone, int(HoverNone) }, "(any-hover)", KleeneFalse},

		{"wide gamut", func(v *MediaValues) { v.ColorGamut = ColorSpaceGamutP3 }, "(color-gamut: p3)", KleeneTrue},
		{"wide gamut is not rec2020", func(v *MediaValues) { v.ColorGamut = ColorSpaceGamutP3 }, "(color-gamut: rec2020)", KleeneFalse},
		{"rec2020 covers srgb", func(v *MediaValues) { v.ColorGamut = ColorSpaceGamutBT2020 }, "(color-gamut: srgb)", KleeneTrue},
		{"hdr", func(v *MediaValues) { v.DeviceSupportsHDR = true }, "(dynamic-range: high)", KleeneTrue},

		{"more contrast", func(v *MediaValues) { v.PreferredContrast = PreferredContrastMore }, "(prefers-contrast: more)", KleeneTrue},
		{"more contrast, boolean", func(v *MediaValues) { v.PreferredContrast = PreferredContrastMore }, "(prefers-contrast)", KleeneTrue},
		{"reduced motion", func(v *MediaValues) { v.PrefersReducedMotion = true }, "(prefers-reduced-motion: reduce)", KleeneTrue},
		{"reduced motion is a preference", func(v *MediaValues) { v.PrefersReducedMotion = true }, "(prefers-reduced-motion: no-preference)", KleeneFalse},
		{"reduced transparency", func(v *MediaValues) { v.PrefersReducedTransparency = true }, "(prefers-reduced-transparency)", KleeneTrue},
		{"forced colors", func(v *MediaValues) { v.ForcedColors = ForcedColorsActive }, "(forced-colors: active)", KleeneTrue},
		{"forced colors, boolean", func(v *MediaValues) { v.ForcedColors = ForcedColorsActive }, "(forced-colors)", KleeneTrue},

		{"no scripting", func(v *MediaValues) { v.Scripting = ScriptingNone }, "(scripting: none)", KleeneTrue},
		{"no scripting, boolean", func(v *MediaValues) { v.Scripting = ScriptingNone }, "(scripting)", KleeneFalse},
		{"slow display", func(v *MediaValues) { v.OutputDeviceUpdateAbility = OutputDeviceUpdateAbilitySlowType }, "(update: slow)", KleeneTrue},
		{"standalone", func(v *MediaValues) { v.DisplayMode = "standalone" }, "(display-mode: standalone)", KleeneTrue},
		{"standalone is not browser", func(v *MediaValues) { v.DisplayMode = "standalone" }, "(display-mode: browser)", KleeneFalse},
		{"no 3d", func(v *MediaValues) { v.ThreeDEnabled = false }, "(-webkit-transform-3d)", KleeneFalse},
		{"no 3d, value", func(v *MediaValues) { v.ThreeDEnabled = false }, "(-webkit-transform-3d: 0)", KleeneTrue},
		{"folded", func(v *MediaValues) { v.DevicePosture = DevicePostureFolded }, "(device-posture: folded)", KleeneTrue},
		{"continuous by default", nil, "(device-posture: continuous)", KleeneTrue},
		{"two segments", func(v *MediaValues) { v.HorizontalViewportSegments = 2 }, "(horizontal-viewport-segments: 2)", KleeneTrue},
		{"one segment by default", nil, "(vertical-viewport-segments: 1)", KleeneTrue},

		// Quirks mode takes a unitless number as a length (ComputeLength).
		{"unitless length in quirks mode", func(v *MediaValues) { v.StrictMode = false }, "(min-width: 0)", KleeneTrue},

		{"device size apart from the viewport", func(v *MediaValues) { v.DeviceWidth, v.DeviceHeight = 1920, 1080 }, "(device-width: 1920px) and (width: 800px)", KleeneTrue},
		{"device aspect ratio", func(v *MediaValues) { v.DeviceWidth, v.DeviceHeight = 1920, 1080 }, "(device-aspect-ratio: 16/9)", KleeneTrue},

		// Without a viewport the features that need one are unknown.
		{"width without a viewport", func(v *MediaValues) { v.HasViewport = false }, "(min-width: 100px)", KleeneUnknown},
		{"not width without a viewport", func(v *MediaValues) { v.HasViewport = false }, "not (min-width: 100px)", KleeneUnknown},
		{"orientation without a viewport", func(v *MediaValues) { v.HasViewport = false }, "(orientation: landscape)", KleeneUnknown},
		{"aspect-ratio without a viewport", func(v *MediaValues) { v.HasViewport = false }, "(aspect-ratio: 4/3)", KleeneUnknown},
		{"colour without a viewport", func(v *MediaValues) { v.HasViewport = false }, "(color)", KleeneTrue},
		{"unknown or true without a viewport", func(v *MediaValues) { v.HasViewport = false }, "(width) or (color)", KleeneTrue},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			values := NewMediaValues(800, 600)
			if c.change != nil {
				c.change(values)
			}
			queries := ParseMediaQuerySet(c.query).QueryVector()
			if len(queries) != 1 {
				t.Fatalf("%q is %d queries, want 1", c.query, len(queries))
			}
			if got := NewMediaQueryEvaluator(values).EvalQuery(queries[0]); got != c.want {
				t.Errorf("%q evaluates to %v, want %v", c.query, got, c.want)
			}
		})
	}
}

// TestMediaQueryEvaluatorViewport evaluates the viewport-size features in
// viewports of several sizes.
func TestMediaQueryEvaluatorViewport(t *testing.T) {
	cases := []struct {
		width, height float64
		query         string
		want          KleeneValue
	}{
		{800, 600, "(orientation: landscape)", KleeneTrue},
		{600, 800, "(orientation: portrait)", KleeneTrue},
		// Square viewport is portrait.
		{600, 600, "(orientation: portrait)", KleeneTrue},
		{600, 600, "(orientation: landscape)", KleeneFalse},
		{600, 600, "(aspect-ratio: 1/1)", KleeneTrue},
		{1024, 768, "(min-width: 1024px) and (max-width: 1024px)", KleeneTrue},
		{1024, 768, "(1000px < width < 1024px)", KleeneFalse},
		{1024, 768, "(1000px < width <= 1024px)", KleeneTrue},
		{1024, 768, "(width: 64rem)", KleeneTrue},
		{1024, 768, "(height: 100vh)", KleeneTrue},
		{1024, 768, "(height: 50vw)", KleeneFalse},
		{0, 0, "(width)", KleeneFalse},
		{0, 0, "(height)", KleeneFalse},
		{0, 0, "(orientation)", KleeneTrue},
		// Lengths compare to within one layout unit (CompareDoubleValue).
		{800.01, 600, "(width: 800px)", KleeneTrue},
		{800.01, 600, "(max-width: 800px)", KleeneTrue},
		{800.01, 600, "(width < 800.01px)", KleeneFalse},
		{800.5, 600, "(width: 800px)", KleeneFalse},
	}
	for _, c := range cases {
		if got := evalMediaQueryText(t, c.query, c.width, c.height); got != c.want {
			t.Errorf("%q at %vx%v evaluates to %v, want %v", c.query, c.width, c.height, got, c.want)
		}
	}
}

// TestMediaQueryEvaluatorEvalSet covers Eval(const MediaQuerySet&): an
// empty list is true, and a list is true when one of its queries is;
// unknown is not true.
func TestMediaQueryEvaluatorEvalSet(t *testing.T) {
	cases := []struct {
		list string
		want bool
	}{
		{"", true},
		{"all", true},
		{"not all", false},
		{"print, screen", true},
		{"print, (monochrome)", false},
		{"(unknown)", false},
		{"not (unknown)", false},
		{"(unknown), screen", true},
		{"junk junk, (color)", true},
		{"junk junk", false},
	}
	evaluator := NewMediaQueryEvaluator(NewMediaValues(800, 600))
	for _, c := range cases {
		if got := evaluator.Eval(ParseMediaQuerySet(c.list)); got != c.want {
			t.Errorf("Eval(%q) = %v, want %v", c.list, got, c.want)
		}
	}
}

// TestMediaQuerySetMayMatch covers mediaQuerySetMayMatch: what is known
// about a media query list before there is a viewport.
func TestMediaQuerySetMayMatch(t *testing.T) {
	cases := []struct {
		list string
		want bool
	}{
		{"", true},
		{"all", true},
		{"screen", true},
		{"not all", false},
		{"not screen", false},
		{"print", false},
		{"not print", true},
		{"tty", false},
		{"junk junk", false},
		{"not all, screen", true},
		{"(min-width: 100000px)", true},
		{"screen and (min-width: 100000px)", true},
		{"not screen and (min-width: 100px)", true},
		{"print and (color)", false},
		{"not print and (monochrome)", true},
	}
	for _, c := range cases {
		if got := mediaQuerySetMayMatch(ParseMediaQuerySet(c.list)); got != c.want {
			t.Errorf("mediaQuerySetMayMatch(%q) = %v, want %v", c.list, got, c.want)
		}
	}
}
