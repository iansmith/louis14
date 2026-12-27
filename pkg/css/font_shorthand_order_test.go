package css

import "testing"

// The style, variant, weight and stretch of a font value come in any order, in
// any case, and a value with one of them twice, or one out of its range, sets
// nothing (ConsumeFont, core/css/properties/shorthands/shorthands_custom.cc:
// 3214-3279 @ feb46ee808abee961e9321277b70b55697d3f8ad, :3094-3159 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The wanted values are Chrome
// 159's.
func TestFontShorthandTakesItsOptionalValuesInAnyOrder(t *testing.T) {
	type font struct {
		style           string
		weight, stretch float64
		caps            string
		size            float64
	}
	// What the parent has, and an invalid declaration leaves.
	inherited := font{"italic", 900, 100, "normal", 30}
	for _, tc := range []struct {
		value string
		want  font
	}{
		{"bold italic 20px serif", font{"italic", 700, 100, "normal", 20}},
		{"BOLD 20px serif", font{"normal", 700, 100, "normal", 20}},
		{"550 20px serif", font{"normal", 550, 100, "normal", 20}},
		{"1 20px serif", font{"normal", 1, 100, "normal", 20}},
		{"calc(100 + 200) 20px serif", font{"normal", 300, 100, "normal", 20}},
		{"lighter oblique 20px serif", font{"oblique", 700, 100, "normal", 20}},
		{"oblique 10deg 20px serif", font{"oblique 10deg", 400, 100, "normal", 20}},
		{"condensed italic 20px serif", font{"italic", 400, 75, "normal", 20}},
		{"Italic Small-Caps 20px serif", font{"italic", 400, 100, "small-caps", 20}},
		{"small-caps bold italic condensed 20px serif", font{"italic", 700, 75, "small-caps", 20}},
		{"normal normal 20px serif", font{"normal", 400, 100, "normal", 20}},
		{"normal normal normal normal 20px serif", font{"normal", 400, 100, "normal", 20}},
		{"semi-expanded 100 LARGE/2 serif", font{"normal", 100, 112.5, "normal", 18}},
		{"italic LARGER serif", font{"italic", 400, 100, "normal", 36}},
		{"italic normal bold 20px serif", font{"italic", 700, 100, "normal", 20}},
		{"NORMAL Condensed OBLIQUE 20px serif", font{"oblique", 400, 75, "normal", 20}},
		{"bold condensed small-caps 20px serif", font{"normal", 700, 75, "small-caps", 20}},
		{"oblique 0deg 20px serif", font{"normal", 400, 100, "normal", 20}},

		{"normal normal normal normal normal 20px serif", inherited},
		{"italic italic 20px serif", inherited},
		{"bold bold 20px serif", inherited},
		{"italic oblique 20px serif", inherited},
		{"bold 300 20px serif", inherited},
		{"condensed expanded 20px serif", inherited},
		{"small-caps small-caps 20px serif", inherited},
		{"normal small-caps bold italic condensed 20px serif", inherited},
		{"10deg oblique 20px serif", inherited},
		{"oblique 100deg 20px serif", inherited},
		{"1001 20px serif", inherited},
		{"foo 20px serif", inherited},
	} {
		t.Run(tc.value, func(t *testing.T) {
			src := `<style>#p { font: italic 900 30px serif } #c { font: ` + tc.value + ` }</style><div id="p"><div id="c"></div></div>`
			style := styleByID(t, cascadeHTML(t, src, nil), "c")
			wantFontSize(t, "#c", style, tc.want.size)
			request := style.GetFontSelectionRequest()
			if got := request.Weight.Float64(); got != tc.want.weight {
				t.Errorf("font-weight = %v, want %v", got, tc.want.weight)
			}
			if got := request.Width.Float64(); got != tc.want.stretch {
				t.Errorf("font-stretch = %v%%, want %v%%", got, tc.want.stretch)
			}
			wantProperty(t, style, "font-style", tc.want.style)
			if got := style.GetFontVariantCaps(); got != tc.want.caps {
				t.Errorf("font-variant-caps = %q, want %q", got, tc.want.caps)
			}
		})
	}
}
