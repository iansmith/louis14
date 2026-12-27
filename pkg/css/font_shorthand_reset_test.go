package css

import "testing"

// The longhands `font` cannot give a value are reset to their initial one,
// inherited or cascaded before it (ConsumeFont, core/css/properties/
// shorthands/shorthands_custom.cc:3190-3224 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3310-3344 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestFontShorthandResetsTheLonghandsItCannotSet(t *testing.T) {
	longhands := []struct{ property, set, initial string }{
		{"font-size-adjust", "0.5", "none"},
		{"font-kerning", "none", "auto"},
		{"font-optical-sizing", "none", "auto"},
		{"font-feature-settings", `"kern" 0`, "normal"},
		{"font-variation-settings", `"wght" 700`, "normal"},
		{"font-language-override", `"SRB"`, "normal"},
	}
	declarations := ""
	for _, lh := range longhands {
		declarations += lh.property + ": " + lh.set + "; "
	}
	for _, tc := range []struct {
		name, child string
		kept        string // a longhand declared after the shorthand
		invalid     bool
	}{
		{name: "literal", child: "font: 16px serif"},
		{name: "system font", child: "font: caption"},
		{name: "var()", child: "--f: 16px serif; font: var(--f)"},
		{name: "over a declaration before it", child: declarations + "font: 16px serif"},
		{name: "a later longhand", child: "font: 16px serif; font-kerning: none", kept: "font-kerning"},
		{name: "invalid", child: "font: 16px", invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := `<style>#p { ` + declarations + `} #c { ` + tc.child + ` }</style><div id="p"><div id="c"></div></div>`
			style := styleByID(t, cascadeHTML(t, src, nil), "c")
			for _, lh := range longhands {
				want := lh.initial
				if tc.invalid || lh.property == tc.kept {
					want = lh.set
				}
				if got, _ := style.Get(lh.property); got != want {
					t.Errorf("%s = %q, want %q", lh.property, got, want)
				}
			}
		})
	}
}

// The style, weight, stretch and line-height a font value does not name are
// their initial values, inherited or cascaded before it, and a system font is
// all of those at the default size (ConsumeFont, core/css/properties/
// shorthands/shorthands_custom.cc:3157-3235 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3277-3355 @
// feb46ee808abee961e9321277b70b55697d3f8ad; the pending system font value in
// core/css/resolver/style_builder_converter.cc:947-949, :1119-1120 and
// :1168-1169 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestFontShorthandResetsWhatItDoesNotName(t *testing.T) {
	for _, tc := range []struct {
		name, child string
		size        float64
	}{
		{"literal", "font: 20px serif", 20},
		{"var()", "--f: 20px serif; font: var(--f)", 20},
		{"over declarations before it", "font-style: italic; font-weight: bold; font: 20px serif", 20},
		{"system font", "font: caption", 16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := `<style>#p { font: italic bold condensed 30px/3 serif } #c { ` + tc.child + ` }</style>
				<div id="p"><div id="c"></div></div>`
			style := styleByID(t, cascadeHTML(t, src, nil), "c")
			wantFontSize(t, "#c", style, tc.size)
			if got := style.GetFontStyle(); got != FontStyleNormal {
				t.Errorf("font-style = %q, want normal", got)
			}
			if got := style.GetFontWeight(); got != FontWeightNormal {
				t.Errorf("font-weight = %q, want normal", got)
			}
			for _, property := range []string{"font-stretch", "line-height"} {
				if got, _ := style.Get(property); got != "normal" {
					t.Errorf("%s = %q, want normal", property, got)
				}
			}
		})
	}
}

// An animation leaves no CSS-wide keyword in the computed style where the
// element has no underlying value: a keyframe's `font` holds `initial` for
// the longhands its value cannot set.
func TestKeyframeFontShorthandComputesTheInitialValues(t *testing.T) {
	for _, frame := range []string{"font: 16px serif", "font-kerning: initial; font-size-adjust: initial"} {
		src := `<style>@keyframes k { from, to { ` + frame + ` } } #t { animation: k 100s paused }</style><div id="t"></div>`
		style := styleByID(t, cascadeHTML(t, src, nil), "t")
		for property, want := range map[string]string{"font-kerning": "auto", "font-size-adjust": "none"} {
			if got, _ := style.Get(property); got != want {
				t.Errorf("%s: %s = %q, want %q", frame, property, got, want)
			}
		}
	}
}
