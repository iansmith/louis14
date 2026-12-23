package layout

import (
	"testing"

	"louis14/pkg/css"
)

// blendKeyframes is the value of prop at progress between from and to, as an
// animation gives it under an 800x600 viewport.
func blendKeyframes(prop, from, to string, progress float64) string {
	base := css.NewStyle()
	base.ViewportWidth, base.ViewportHeight = 800, 600
	effect := css.BuildKeyframeEffect([]css.KeyframeRule{
		{Stop: "from", Declarations: map[string]string{prop: from}},
		{Stop: "to", Declarations: map[string]string{prop: to}},
	}, nil)
	return css.ResolveKeyframeStyle(effect, progress, base)[prop]
}

// A grid item's block size that is a math function with a percentage is
// resolved against its grid area once the rows are sized, as a plain
// percentage is: Blink lays every item out against that area
// (GridLayoutAlgorithm::CreateConstraintSpace,
// core/layout/grid/grid_layout_algorithm.cc:1395 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1442 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and Length::HasPercent looks
// inside a calculation (platform/geometry/length.cc:290-295 @ a9f50e522,
// :337-342 @ feb46ee808). LOU-865.
func TestGridItemMathPercentBlockSize(t *testing.T) {
	cases := []struct {
		name, container, prop, value string
	}{
		{"animated height", "width:400px", "height", blendKeyframes("height", "min(50%, 100px)", "100px", 0.5)},
		{"animated width, vertical", "height:400px;writing-mode:vertical-rl", "width", blendKeyframes("width", "min(50%, 100px)", "100px", 0.5)},
		{"static height", "width:400px", "height", "min(50%, 300px)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="display:grid;grid-template-rows:200px;`+c.container+
				`"><div id="t" style="`+c.prop+`:`+c.value+`"></div></div>`)
			item := findBoxByID(root, "t")
			if item == nil {
				t.Fatal("missing #t")
			}
			got := item.Height
			if c.prop == "width" {
				got = item.Width
			}
			if got != 100 {
				t.Errorf("%s: %q gives %v, want 100", c.prop, c.value, got)
			}
		})
	}
}
