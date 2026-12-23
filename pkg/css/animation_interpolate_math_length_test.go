package css

import (
	"fmt"
	"math"
	"testing"

	"louis14/pkg/html"
)

// LOU-865: a <length-percentage> endpoint that is a math function with no
// px + % form keeps its expression while it is interpolated, so its
// percentages are taken of the real percentage base at layout. Mirrors Blink
// InterpolableLength (core/animation/interpolable_length.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): MaybeConvertCSSValue (:58),
// MaybeMergeSingles (:274), Interpolate (:651; :644 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and CreateLength (:449; :442),
// and LengthPropertyFunctions::GetValueRange
// (core/animation/length_property_functions.cc:12-51 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

// assertUsedLength checks the used value of the <length-percentage> value
// against percentBase, resolved as layout resolves a property.
func assertUsedLength(t *testing.T, label, value string, base *Style, percentBase, want float64) {
	t.Helper()
	got, ok := computeLengthOrPercentage(value, base.cssToLengthConversionDataWithPercentBase(percentBase, true))
	if !ok {
		t.Fatalf("%s = %q does not resolve against %vpx", label, value, percentBase)
	}
	if !approxEq(got, want) {
		t.Errorf("%s = %q, used %vpx against %vpx, want %vpx", label, value, got, percentBase, want)
	}
}

// The endpoints of WPT css-values/min-max-percentage-length-interpolation, in
// its 200px container.
func TestKeyframeMathLength_WPTEndpoints(t *testing.T) {
	progress := [4]float64{0, 0.25, 0.5, 1}
	cases := []struct {
		prop, from, to string
		want           [4]float64 // used value at each progress
	}{
		{"width", "min(50px, 30%)", "max(75%, 100px)", [4]float64{50, 75, 100, 150}},
		{"height", "min(75%, 160px)", "max(50px, 20%)", [4]float64{150, 125, 100, 50}},
	}
	base := viewportBase()
	for _, c := range cases {
		for i, want := range c.want {
			got := sampleKeyframes(t, c.prop, c.from, c.to, progress[i], base)
			assertUsedLength(t, fmt.Sprintf("%s @%v", c.prop, progress[i]), got, base, 200, want)
		}
	}
}

// The percentage stays a percentage: another percentage base gives another
// used value.
func TestKeyframeMathLength_PercentBaseIsTakenAtLayout(t *testing.T) {
	base := viewportBase()
	got := sampleKeyframes(t, "width", "min(50px, 30%)", "max(75%, 100px)", 0.5, base)
	assertUsedLength(t, "width", got, base, 100, 65)
	assertUsedLength(t, "width", got, base, 1000, 400)
}

func TestKeyframeMathLength_AgainstOtherForms(t *testing.T) {
	cases := []struct {
		name, from, to string
		want           float64 // at half progress, against 200px
	}{
		{"max against px", "max(50%, 10px)", "20px", 60},
		{"min against percent", "min(50px, 30%)", "10%", 35},
		{"max against calc", "max(10px, 50%)", "calc(20% + 10px)", 75},
		{"clamp", "clamp(10px, 50%, 80px)", "0px", 40},
		{"nested", "min(max(10%, 30px), calc(max(5%, 1px) * 4))", "50px", 40},
		{"unitless zero", "0", "max(10px, 50%)", 50},
		{"negative argument after a comma", "min(50%, -1em)", "20px", 2},
	}
	base := viewportBase()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := sampleKeyframes(t, "width", c.from, c.to, 0.5, base)
			assertUsedLength(t, c.name, got, base, 200, c.want)
		})
	}
}

// A length of 1000000px or more stays readable inside the expression.
func TestKeyframeMathLength_LargeLengths(t *testing.T) {
	cases := []struct {
		from string
		want float64 // half way to 10px, against 200px
	}{
		{"max(10%, 999999px)", 500004.5},
		{"max(10%, 1000000px)", 500005},
		{"min(100%, 9999999px)", 105},
		{"max(10%, 100000em)", 800005}, // 1600000px at 16px
	}
	base := viewportBase()
	for _, c := range cases {
		t.Run(c.from, func(t *testing.T) {
			got := sampleKeyframes(t, "width", c.from, "10px", 0.5, base)
			assertUsedLength(t, "width", got, base, 200, c.want)
		})
	}
}

// A relative unit inside an endpoint is the element's, as in Blink's computed
// value: it is resolved against base when the endpoint is converted.
func TestKeyframeMathLength_RelativeUnitResolvesAgainstElement(t *testing.T) {
	base := viewportBase()
	base.Set("font-size", "20px")
	got := sampleKeyframes(t, "width", "max(2em, 10%)", "0px", 0.5, base)
	// Another font size no longer reaches the value.
	other := viewportBase()
	other.Set("font-size", "40px")
	assertUsedLength(t, "width", got, other, 200, 20)
	assertUsedLength(t, "width", got, other, 1000, 50)
}

// An expression with a px + % form is blended per unit (Blink's
// AccumulateLengthArray).
func TestKeyframeMathLength_LinearCalcBlendsPerUnit(t *testing.T) {
	cases := []struct{ name, from, to, want string }{
		{"sum", "calc(10px + 20%)", "calc(30px + 40%)", "calc(20px + 30%)"},
		{"difference", "calc(100% - 20px)", "0px", "calc(-10px + 50%)"},
		{"product", "calc((10% + 4px) * 2)", "0px", "calc(4px + 10%)"},
		{"comparison of lengths only", "calc(max(2em, 30px) + 20%)", "0px", "calc(20px + 10%)"},
		// A percentage component of zero leaves pure pixels, as
		// TestKeyframeLength_ZeroPercentToVwIsPurePixels has it.
		{"zero percent component is dropped", "0%", "100px", "50px"},
	}
	base := viewportBase()
	base.Set("font-size", "20px")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := sampleKeyframes(t, "margin-left", c.from, c.to, 0.5, base); got != c.want {
				t.Errorf("%s -> %s = %q, want %q", c.from, c.to, got, c.want)
			}
		})
	}
}

// An interpolated expression is an endpoint in turn: a transition interrupted
// part way starts from it.
func TestKeyframeMathLength_ResultInterpolatesAgain(t *testing.T) {
	base := viewportBase()
	half := sampleKeyframes(t, "width", "min(50px, 30%)", "max(75%, 100px)", 0.5, base)
	got := sampleKeyframes(t, "width", half, "10px", 0.5, base)
	assertUsedLength(t, "width", got, base, 200, 55)
}

func TestKeyframeMathLength_NilBase(t *testing.T) {
	got := sampleKeyframes(t, "width", "min(50px, 30%)", "10px", 0.5, nil)
	assertUsedLength(t, "width", got, viewportBase(), 200, 30)
	// An em needs a style to resolve against: discrete.
	const from = "max(2em, 10%)"
	if got := sampleKeyframes(t, "width", from, "10px", 0.25, nil); got != from {
		t.Errorf("width = %q, want the discrete from value %q", got, from)
	}
}

// A timing function that leaves [0, 1] extrapolates a length; the property's
// range applies to the result.
func TestKeyframeMathLength_Overshoot(t *testing.T) {
	cases := []struct {
		name, prop, from, to string
		t, want              float64 // against 200px
	}{
		{"px past the end", "width", "10px", "110px", 1.25, 135},
		{"px below zero on width", "width", "10px", "110px", -0.25, 0},
		{"px below zero on margin", "margin-left", "10px", "110px", -0.25, -15},
		{"percent below zero on padding", "padding-left", "10%", "50%", -0.5, 0},
		{"px and percent below zero on width", "width", "10px", "50%", -0.5, 0},
		{"expression past the end", "width", "min(50px, 30%)", "max(75%, 100px)", 1.25, 175},
		{"expression below zero on width", "width", "min(50px, 30%)", "max(75%, 100px)", -0.75, 0},
		{"expression below zero on margin", "margin-left", "min(50px, 30%)", "max(75%, 100px)", -0.75, -25},
	}
	base := viewportBase()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := interpolateValue(c.prop, c.from, c.to, c.t, base)
			assertUsedLength(t, c.name, got, base, 200, c.want)
		})
	}
}

// A length with a percentage endpoint and no pixels is a percentage, at zero
// too (InterpolableLength::CreateLength, interpolable_length.cc:500-501 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a percentage max-height of an
// auto-height parent is ignored, where 0px would collapse the box.
func TestKeyframeMathLength_ZeroStaysAPercentage(t *testing.T) {
	cases := []struct {
		prop, from, to string
		t              float64
	}{
		{"max-height", "10%", "50%", -0.5},
		{"height", "0%", "50%", -0.5},
		{"min-height", "calc(5% + 5%)", "50%", -0.5},
		{"flex-basis", "0%", "100px", -0.5},
		{"margin-left", "10%", "20%", -1},
		// css_font_stretch_interpolation_type.cc:98-106 and
		// css_image_slice_interpolation_type.cc:300-302.
		{"font-stretch", "50%", "200%", -0.5},
		{"border-image-slice", "10%", "20%", -2},
	}
	base := viewportBase()
	for _, c := range cases {
		if got := interpolateValue(c.prop, c.from, c.to, c.t, base); got != "0%" {
			t.Errorf("%s %s -> %s @%v = %q, want \"0%%\"", c.prop, c.from, c.to, c.t, got)
		}
	}
}

// The other properties louis14 blends as one length that Blink keeps
// non-negative, @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b: LengthList
// (length_list_property_functions.cc:73-100), size
// (size_interpolation_functions.cc:184), border-image length box
// (css_border_image_length_box_interpolation_type.cc:403), intrinsic length
// (css_intrinsic_length_interpolation_type.cc:219) and grid track list
// (interpolable_grid_length.cc:79) types, and the border-spacing and
// border-radius shorthands, which louis14 stores as one value. Blink
// interpolates grid-auto-* discretely; louis14 blends them.
func TestKeyframeMathLength_OvershootStaysNonNegative(t *testing.T) {
	for _, prop := range []string{
		"background-size", "border-image-outset", "border-image-width",
		"border-spacing", "border-radius", "column-rule-width", "row-rule-width", "stroke-dasharray",
		"contain-intrinsic-width", "contain-intrinsic-height",
		"contain-intrinsic-inline-size", "contain-intrinsic-block-size",
		"grid-template-columns", "grid-template-rows",
		"grid-auto-columns", "grid-auto-rows",
	} {
		if got := interpolateValue(prop, "1px", "11px", -0.5, viewportBase()); got != "0px" {
			t.Errorf("%s = %q, want \"0px\"", prop, got)
		}
	}
}

// An alpha value is a number in [0, 1] to Blink
// (NumberPropertyFunctions::ClampNumber,
// core/animation/number_property_functions.cc:108-146 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 keeps a percentage of one
// as written, so it stays within 0% and 100%.
func TestKeyframeMathLength_OvershootingAlphaPercentage(t *testing.T) {
	for _, prop := range []string{"fill-opacity", "flood-opacity", "opacity", "stop-opacity", "stroke-opacity"} {
		for _, c := range []struct {
			t    float64
			want string
		}{{-0.5, "0%"}, {1.5, "100%"}} {
			if got := interpolateValue(prop, "20%", "80%", c.t, viewportBase()); got != c.want {
				t.Errorf("%s @%v = %q, want %q", prop, c.t, got, c.want)
			}
		}
	}
}

// A corner radius from 10px to 50%, on a 200x100 box: at progress p the
// horizontal radius is 10*(1-p) + 100*p and the vertical one 10*(1-p) + 50*p,
// each no less than zero.
func TestKeyframeMathLength_CornerRadius(t *testing.T) {
	cases := []struct {
		t, rx, ry float64
	}{
		{0.5, 55, 30},
		{1.25, 122.5, 60},
		{-0.5, 0, 0},
	}
	for _, c := range cases {
		style := viewportBase()
		value := interpolateValue("border-top-left-radius", "10px", "50%", c.t, style)
		style.Set("border-top-left-radius", value)
		if got := style.GetBorderRadiusCornersResolved(200, 100).TopLeft; !approxEq(got, c.rx) {
			t.Errorf("@%v: circular radius of %q = %v, want %v", c.t, value, got, c.rx)
		}
		if got := style.GetBorderRadiiResolved(200, 100)[0]; !approxEq(got.Rx, c.rx) || !approxEq(got.Ry, c.ry) {
			t.Errorf("@%v: elliptical radius of %q = %v x %v, want %v x %v", c.t, value, got.Rx, got.Ry, c.rx, c.ry)
		}
	}
}

// The overshoot reaches the value through a keyframe's timing function:
// cubic-bezier(0, -1, 1, -1) is at -0.625 half way.
func TestKeyframeMathLength_OvershootingEasing(t *testing.T) {
	eff := BuildKeyframeEffect([]KeyframeRule{
		{Stop: "from", Declarations: map[string]string{"margin-left": "10px", "animation-timing-function": "cubic-bezier(0, -1, 1, -1)"}},
		{Stop: "to", Declarations: map[string]string{"margin-left": "110px"}},
	}, nil)
	if got := ResolveKeyframeStyle(eff, 0.5, viewportBase())["margin-left"]; got != "-52.5px" {
		t.Errorf("margin-left = %q, want \"-52.5px\"", got)
	}
}

// A keyword endpoint is still discrete.
func TestKeyframeMathLength_DiscreteAndOtherTypes(t *testing.T) {
	base := viewportBase()
	cases := []struct {
		prop, from, to string
		t              float64
		want           string
	}{
		{"width", "auto", "max(10px, 50%)", 0.25, "auto"},
		{"width", "auto", "max(10px, 50%)", 0.75, "max(10px, 50%)"},
		{"width", "min(50px, 30%)", "auto", 0.25, "min(50px, 30%)"},
		{"width", "auto", "10px", -0.25, "auto"},
		{"width", "auto", "10px", 1.25, "10px"},
		{"color", "red", "blue", -0.25, "red"},
	}
	for _, c := range cases {
		if got := interpolateValue(c.prop, c.from, c.to, c.t, base); got != c.want {
			t.Errorf("%s %s -> %s @%v = %q, want %q", c.prop, c.from, c.to, c.t, got, c.want)
		}
	}
}

func TestTransitionMathLength(t *testing.T) {
	mk := func(width string) *Style {
		s := viewportBase()
		s.Properties["width"] = width
		return s
	}
	n := &html.Node{Type: html.ElementNode, TagName: "div"}
	after := mk("max(75%, 100px)")
	after.Properties["transition"] = "width 100s linear -50s"
	styles := map[*html.Node]*Style{n: after}
	updateTransitionsFrom(documentOf(n), styles, map[*html.Node]*Style{n: mk("min(50px, 30%)")})
	got := styles[n].Properties["width"]
	assertUsedLength(t, "width", got, styles[n], 200, 100)
}

// The readers of these properties take no math function, so a blended
// comparison with a percentage reaches them as pixels.
func TestKeyframeMathLength_ReadersWithoutMathFunctions(t *testing.T) {
	const want = 104 // half way from 200px, which 10% does not exceed here, to 8px
	readers := []struct {
		prop string
		read func(*Style) float64
	}{
		{"stroke-width", (*Style).GetStrokeWidth},
		{"stroke-dashoffset", (*Style).GetStrokeDashOffset},
		{"stroke-dasharray", func(s *Style) float64 {
			if dashes := s.GetStrokeDashArray(); len(dashes) == 1 {
				return dashes[0]
			}
			return 0
		}},
		{"background-size", func(s *Style) float64 { return s.GetBackgroundSize().Width }},
	}
	for _, r := range readers {
		s := viewportBase()
		s.Set(r.prop, sampleKeyframes(t, r.prop, "max(10%, 200px)", "8px", 0.5, s))
		if got := r.read(s); got != want {
			t.Errorf("%s: %q reads as %v, want %v", r.prop, s.Properties[r.prop], got, want)
		}
	}
}

// An infinite term saturates, as CSSValueClampingUtils::ClampLength makes it
// (core/css/css_value_clamping_utils.cc:14-20 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the blend is still a length.
func TestKeyframeMathLength_InfiniteTerm(t *testing.T) {
	huge := func(v float64) bool { return v > math.MaxFloat32/4 && v <= math.MaxFloat32 }
	cases := []struct {
		from string
		ok   func(interpolableLength) bool
	}{
		{"calc(infinity * 1px)", func(l interpolableLength) bool { return huge(l.px) && l.pct == 0 }},
		{"calc(infinity * 1px + 10%)", func(l interpolableLength) bool { return huge(l.px) && l.pct == 5 }},
		{"calc(infinity * 1% + 10px)", func(l interpolableLength) bool { return l.px == 55 && huge(l.pct) }},
	}
	base := viewportBase()
	for _, c := range cases {
		got := sampleKeyframes(t, "width", c.from, "100px", 0.5, base)
		if length, ok := maybeConvertLength(got, base); !ok || !c.ok(length) {
			t.Errorf("%s blended to %q, want the infinite term saturated", c.from, got)
		}
	}
}

// A blend writes the expression inside a calc(). A comparison louis14 cannot
// read there converts to pixels, or is discrete where it has no pixels.
func TestKeyframeMathLength_TextUnreadableInABlend(t *testing.T) {
	base := viewportBase()
	// Each is 100px at the 800px viewport; 80px a quarter of the way to 20px.
	for _, from := range []string{"min(50%, 1e2px)", "min(5e1%, 100px)"} {
		got := sampleKeyframes(t, "width", from, "20px", 0.25, base)
		assertUsedLength(t, from, got, base, 200, 80)
	}
	// These record a limit of the text evaluator: once it reads them, they
	// blend as Blink blends them and belong in the loop above.
	for _, from := range []string{"min(50%, pi * 10px)", "calc(min(50%, 1e2px))"} {
		for progress, want := range map[float64]string{0.25: from, 0.75: "20px"} {
			if got := sampleKeyframes(t, "width", from, "20px", progress, base); got != want {
				t.Errorf("%s @%v = %q, want %q", from, progress, got, want)
			}
		}
	}
}
