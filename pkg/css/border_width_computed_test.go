package css

import "testing"

// A border-*-width computes to whole pixels: under 1px up to 1px, anything
// else down, after the length is computed as a float
// (StyleBuilderConverter::ConvertBorderWidth → ClampLineWidth,
// core/css/resolver/style_builder_converter.cc:1965-1998 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1964-1997 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). WPT css-backgrounds
// background-position-subpixel-at-border.tentative.
func TestBorderWidth_ComputedIsWholePixels(t *testing.T) {
	for _, c := range []struct {
		width string
		want  float64
	}{
		{"0", 0},
		{"0.3px", 1},
		{"1px", 1},
		{"1.25px", 1},
		{"1.99px", 1},
		{"2.5px", 2},
		{"thin", 1},
		{"medium", 3},
		{"thick", 5},
		{"0.25em", 2},                      // 2.5px at the 10px font size
		{"calc(1px + 0.5px)", 1},           // a math function is rounded as a whole
		{"calc(0.5px - 1px)", 0},           // and clamped to its range first
		{"calc(infinity * 1px)", 33554431}, // LayoutUnit::Max().ToInt()
		{"calc(0px * infinity)", 0},        // NaN is censored to zero
	} {
		styles := cascadeHTML(t, `<style>#d { font-size: 10px; border: solid; border-width: `+c.width+` }</style><div id="d"></div>`, nil)
		d := styleByID(t, styles, "d")
		for _, side := range physicalSides {
			property := "border-" + side + "-width"
			if got, ok := d.GetLength(property); !ok || got != c.want {
				t.Errorf("border-width: %s: computed %s = %q, want %vpx", c.width, property, d.Properties[property], c.want)
			}
		}
	}
}

// ComputeLength<float> narrows before ClampLineWidth floors, so 0.29em at
// 100px (28.999999999999996 in float64) is 29px, for border and outline
// widths alike (ConvertBorderWidth converts both).
func TestBorderWidth_ComputedAsFloat(t *testing.T) {
	styles := cascadeHTML(t, `<style>#d { font-size: 100px; border: 0.29em solid; outline: 0.29em solid }</style><div id="d"></div>`, nil)
	d := styleByID(t, styles, "d")
	if got := d.GetBorderWidth().Top; got != 29 {
		t.Errorf("border-width: 0.29em at 100px = %v, want 29", got)
	}
	if got := d.GetOutlineWidth(); got != 29 {
		t.Errorf("outline-width: 0.29em at 100px = %v, want 29", got)
	}
}

// inherit takes the parent's computed width, which is already whole pixels and
// absolute, and does not depend on the parent's border style
// (BorderTopWidth::ApplyInherit sets ParentStyle()->SpecifiedBorderTopWidth(),
// core/css/properties/longhands/longhands_custom.cc:2039-2048 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestBorderWidth_InheritsComputed(t *testing.T) {
	styles := cascadeHTML(t, `<style>
		#px { border: 1.25px solid } #em { font-size: 10px; border: 0.25em solid }
		#unstyled { border-width: 5.5px }
		.child { font-size: 40px; border-width: inherit; border-style: solid }</style>
		<div id="px"><div id="a" class="child"></div></div>
		<div id="em"><div id="b" class="child"></div></div>
		<div id="unstyled"><div id="c" class="child"></div></div>`, nil)
	for id, want := range map[string]float64{"a": 1, "b": 2, "c": 5} {
		if got := styleByID(t, styles, id).GetBorderWidth().Top; got != want {
			t.Errorf("#%s inherited border-top-width = %v, want %v", id, got, want)
		}
	}
}

// Layout gives a style the ::first-line font without running the cascade again
// (pkg/layout's mergeFirstLineStyle): the element's own em width is of the
// font the style then has, as a whole number of pixels.
func TestBorderWidth_FollowsAReplacedFont(t *testing.T) {
	styles := cascadeHTML(t, `<style>#d { font-size: 10px; border: 0.25em solid }</style><div id="d"></div>`, nil)
	merged := styleByID(t, styles, "d").Clone()
	merged.Properties["font-size"] = "30px"
	merged.UpdateFont(nil)
	if got := merged.GetBorderWidth().Top; got != 7 {
		t.Errorf("0.25em in a replaced 30px font = %v, want 7", got)
	}
}

// An interpolated border width is converted as a declared one is:
// CSSLengthInterpolationType::ApplyStandardPropertyValue applies it through
// StyleBuilder::ApplyProperty, the border widths having no Length setter
// (core/animation/css_length_interpolation_type.cc:240-292,
// length_property_functions.cc:522-688 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Each animation is paused half way
// through.
func TestBorderWidth_AnimatedComputedIsWholePixels(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		want     float64
	}{
		{"1px", "4px", 2},
		{"0px", "1px", 1},
		{"0.1em", "0.4em", 2},
	} {
		doc := cascadeHTML(t, `<style>
@keyframes w { from { border-top-width: `+tc.from+`; } to { border-top-width: `+tc.to+`; } }
#a { font-size: 10px; border-style: solid; animation: w 10s linear -5s paused; }
</style><div id="a"></div>`, nil)
		if got := lengthOf(t, styleByID(t, doc, "a"), "border-top-width"); got != tc.want {
			t.Errorf("%s to %s: border-top-width = %v, want %v", tc.from, tc.to, got, tc.want)
		}
	}
}
