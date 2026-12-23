package css

import (
	"math"
	"reflect"
	"testing"

	"louis14/pkg/html"
)

// Phase 0 red tests for LOU-241 (transform interpolation) and LOU-242
// (viewport-unit / percent length interpolation) in the animation keyframe
// sampling path. The contract under test is ResolveKeyframeStyle: a
// two-keyframe effect sampled mid-segment must return the interpolated value,
// not a discrete endpoint.
//
// Transform semantics mirror Blink TransformOperations::Blend
// (platform/transforms/transform_operations.cc:179) and MatchingPrefixLength
// identity padding (:124) @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
// Length semantics mirror Blink InterpolableLength::MaybeConvertCSSValue /
// Interpolate (core/animation/interpolable_length.cc:58, :651) @ same SHA:
// a (pixels, percent) component pair blended componentwise, with viewport
// units resolved to pixels at conversion time.

// sampleKeyframes builds a from/to effect for one property and samples it at
// the given progress with a linear timing function.
func sampleKeyframes(t *testing.T, prop, from, to string, progress float64, base *Style) string {
	t.Helper()
	eff := BuildKeyframeEffect([]KeyframeRule{
		{Stop: "from", Declarations: map[string]string{prop: from}},
		{Stop: "to", Declarations: map[string]string{prop: to}},
	}, nil)
	out := ResolveKeyframeStyle(eff, progress, base)
	v, ok := out[prop]
	if !ok {
		t.Fatalf("ResolveKeyframeStyle returned no value for %q (from=%q to=%q progress=%v)", prop, from, to, progress)
	}
	return v
}

// assertTransformsEqual compares two transform value strings by their parsed
// operation lists so tests are robust to serialization choices.
func assertTransformsEqual(t *testing.T, got, want string) {
	t.Helper()
	gotOps := CreateTransformOperations(got, initialConversionData())
	wantOps := CreateTransformOperations(want, initialConversionData())
	if !reflect.DeepEqual(gotOps, wantOps) {
		t.Errorf("transform mismatch:\n  got  %q -> %#v\n  want %q -> %#v", got, gotOps, want, wantOps)
	}
}

// --- LOU-241: transform interpolation ---------------------------------------

func TestKeyframeTransform_TranslateXPxLerp(t *testing.T) {
	got := sampleKeyframes(t, "transform", "translateX(0px)", "translateX(1000px)", 0.5, nil)
	assertTransformsEqual(t, got, "translateX(500px)")
}

func TestKeyframeTransform_MatchingMultiOpList(t *testing.T) {
	got := sampleKeyframes(t, "transform", "translateX(0px) scale(1)", "translateX(100px) scale(3)", 0.5, nil)
	assertTransformsEqual(t, got, "translateX(50px) scale(2)")
}

func TestKeyframeTransform_IdentityPaddingForShorterList(t *testing.T) {
	// css-transforms §interpolation-of-transforms: when the shorter list is a
	// matching prefix of the longer, it is padded with identity operations.
	got := sampleKeyframes(t, "transform", "translateX(0px)", "translateX(100px) scale(3)", 0.5, nil)
	assertTransformsEqual(t, got, "translateX(50px) scale(2)")
}

func TestKeyframeTransform_NoneEndpointIsIdentityList(t *testing.T) {
	got := sampleKeyframes(t, "transform", "none", "translateX(100px)", 0.5, nil)
	assertTransformsEqual(t, got, "translateX(50px)")
}

func TestKeyframeTransform_PercentTranslateLerp(t *testing.T) {
	got := sampleKeyframes(t, "transform", "translateX(0%)", "translateX(50%)", 0.5, nil)
	assertTransformsEqual(t, got, "translateX(25%)")
}

func TestKeyframeTransform_MismatchedListsFallDiscrete(t *testing.T) {
	// Mismatched function lists without matrix decomposition fall back to the
	// discrete endpoints, mirroring Blink's matrix-interpolation failure path
	// (transform_operations.cc:210-212: progress < 0.5 ? from : to).
	gotLow := sampleKeyframes(t, "transform", "rotate(0deg)", "translateX(100px)", 0.25, nil)
	assertTransformsEqual(t, gotLow, "rotate(0deg)")
	gotHigh := sampleKeyframes(t, "transform", "rotate(0deg)", "translateX(100px)", 0.75, nil)
	assertTransformsEqual(t, gotHigh, "translateX(100px)")
}

// --- LOU-242: length interpolation with viewport units and percentages ------

func viewportBase() *Style {
	s := NewStyle()
	s.ViewportWidth = 800
	s.ViewportHeight = 600
	return s
}

func TestKeyframeLength_VhResolvesAgainstBaseViewport(t *testing.T) {
	got := sampleKeyframes(t, "height", "0px", "200vh", 0.5, viewportBase())
	if got != "600px" { // 200vh = 1200px at 600px viewport height; midpoint 600px
		t.Errorf("height 0px->200vh @0.5 = %q, want \"600px\"", got)
	}
}

func TestKeyframeLength_VwResolvesAgainstBaseViewport(t *testing.T) {
	got := sampleKeyframes(t, "width", "0px", "200vw", 0.5, viewportBase())
	if got != "800px" { // 200vw = 1600px at 800px viewport width; midpoint 800px
		t.Errorf("width 0px->200vw @0.5 = %q, want \"800px\"", got)
	}
}

func TestKeyframeLength_PurePercentLerp(t *testing.T) {
	got := sampleKeyframes(t, "width", "0%", "50%", 0.5, viewportBase())
	if got != "25%" {
		t.Errorf("width 0%%->50%% @0.5 = %q, want \"25%%\"", got)
	}
}

func TestKeyframeLength_ZeroPercentToVwIsPurePixels(t *testing.T) {
	// (0px, 0%) -> (1600px, 0%): percent components are both zero, so the
	// result collapses to a pure pixel length.
	got := sampleKeyframes(t, "width", "0%", "200vw", 0.5, viewportBase())
	if got != "800px" {
		t.Errorf("width 0%%->200vw @0.5 = %q, want \"800px\"", got)
	}
}

func TestKeyframeLength_MixedPxPercentEmitsCalc(t *testing.T) {
	// (100px, 0%) -> (0px, 50%) at 0.5 -> (50px, 25%), emitted as calc().
	// Mirrors InterpolableLength's pixels+percent component blend.
	got := sampleKeyframes(t, "width", "100px", "50%", 0.5, viewportBase())
	if got != "calc(50px + 25%)" {
		t.Errorf("width 100px->50%% @0.5 = %q, want \"calc(50px + 25%%)\"", got)
	}
}

func TestKeyframeLength_NilBaseViewportUnitStaysDiscrete(t *testing.T) {
	// Without a base style there is no viewport to resolve vh against; the
	// value falls back to discrete interpolation, which flips at the midpoint
	// (Blink FlipPrimitiveInterpolation, primitive_interpolation.h:142
	// @ 4883d11f: fraction < 0.5 -> start, else end).
	gotLow := sampleKeyframes(t, "height", "0px", "200vh", 0.25, nil)
	if gotLow != "0px" {
		t.Errorf("height 0px->200vh @0.25 with nil base = %q, want \"0px\"", gotLow)
	}
	gotHigh := sampleKeyframes(t, "height", "0px", "200vh", 0.75, nil)
	if gotHigh != "200vh" {
		t.Errorf("height 0px->200vh @0.75 with nil base = %q, want \"200vh\"", gotHigh)
	}
}

func TestKeyframeBareNumber_OpacityStillLerps(t *testing.T) {
	// Regression guard: widening the length branch must not capture bare
	// numbers (parseLengthFullWithCh rejects unitless non-zero values).
	got := sampleKeyframes(t, "opacity", "0", "1", 0.5, nil)
	if got != "0.5" {
		t.Errorf("opacity 0->1 @0.5 = %q, want \"0.5\"", got)
	}
}

// --- LOU-432: display interpolation ------------------------------------------
//
// Expected values come from Blink CSSDisplayNonInterpolableValue::Display
// (core/animation/css_display_interpolation_type.cc:29-40 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520): with exactly one endpoint
// `none`, there is no halfway flip — none->X gives X for any fraction > 0,
// and X->none keeps X until fraction >= 1. Any other pair flips at 0.5.

func TestKeyframeDisplay_NoneEndpointHasNoMidpointFlip(t *testing.T) {
	cases := []struct {
		from, to string
		progress float64
		want     string
	}{
		{"none", "block", 0, "none"},
		{"none", "block", 0.01, "block"},
		{"none", "block", 0.25, "block"},
		{"none", "block", 0.49, "block"},
		{"none", "block", 1, "block"},
		{"block", "none", 0.5, "block"},
		{"block", "none", 0.99, "block"},
		{"block", "none", 1, "none"},
		{"block", "inline-block", 0.49, "block"},
		{"block", "inline-block", 0.5, "inline-block"},
	}
	for _, c := range cases {
		if got := sampleKeyframes(t, "display", c.from, c.to, c.progress, nil); got != c.want {
			t.Errorf("display %s->%s @%v = %q, want %q", c.from, c.to, c.progress, got, c.want)
		}
	}
}

func TestKeyframeDisplay_NonConvertibleKeywordFlipsAtMidpoint(t *testing.T) {
	// `ruby` is not one of the keywords CSSDisplayInterpolationType::
	// MaybeConvertValue accepts (css_display_interpolation_type.cc:139-169
	// @ d4ecdfed88f962439247c2ad36b8fe47805b1520), so the pair falls through
	// to CSSDefaultInterpolationType (interpolation_types_map.cc:503-504 @
	// same SHA), which flips at 0.5 even though one endpoint is none.
	if got := sampleKeyframes(t, "display", "none", "ruby", 0.25, nil); got != "none" {
		t.Errorf("display none->ruby @0.25 = %q, want \"none\"", got)
	}
	if got := sampleKeyframes(t, "display", "none", "ruby", 0.5, nil); got != "ruby" {
		t.Errorf("display none->ruby @0.5 = %q, want \"ruby\"", got)
	}
}

// --- LOU-1079: var() in a keyframe value ------------------------------------
//
// A keyframe value holding var() is resolved against the element's style each
// time the effect is sampled, so a custom property that changes while the
// animation runs changes the animated value. Mirrors Blink
// CSSInterpolationType::MaybeConvertSingleInternal
// (core/animation/css_interpolation_type.cc:259-267 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which passes an unparsed
// declaration through CSSInterpolationEnvironment::Resolve before converting
// it.

func TestKeyframeVar_ResolvesAgainstElementStyle(t *testing.T) {
	from, to := "scaleX(var(--scale)) rotate(0deg)", "scaleX(var(--scale)) rotate(180deg)"
	for _, tc := range []struct {
		scale    string
		progress float64
		want     string
	}{
		{"1", 0.5, "scaleX(1) rotate(90deg)"},
		{"-1", 0.5, "scaleX(-1) rotate(90deg)"},
		{"-1", 0, "scaleX(-1) rotate(0deg)"},
		{"-1", 1, "scaleX(-1) rotate(180deg)"},
	} {
		base := NewStyle()
		base.Set("--scale", tc.scale)
		got := sampleKeyframes(t, "transform", from, to, tc.progress, base)
		if containsVarFunction(got) {
			t.Errorf("--scale=%s progress=%v: var() left in %q", tc.scale, tc.progress, got)
			continue
		}
		assertTransformsEqual(t, got, tc.want)
	}
}

// A var() with no value and no fallback makes the keyframe value invalid at
// computed-value time; it then behaves as `unset` (StyleCascade::Resolve
// returns CSSUnsetValue for it), not as the underlying value: the
// cascade computes opacity to 1.
func TestKeyframeVar_InvalidAtComputedValueTimeIsUnset(t *testing.T) {
	base := NewStyle()
	base.Set("opacity", "0.25")
	got := sampleKeyframes(t, "opacity", "var(--missing)", "var(--missing)", 0.5, base)
	if got != "unset" {
		t.Errorf("opacity = %q, want unset", got)
	}
}

// A keyframe's var() reads the element's custom properties, inherited ones
// included, in the style pass that samples the animation
// (CSSInterpolationType::MaybeConvertSingleInternal,
// core/animation/css_interpolation_type.cc:259-267 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCSSAnimationKeyframeVarReadsInheritedCustomProperty(t *testing.T) {
	doc, err := html.Parse(`<html><style>
@keyframes spin {
  0% { transform: scaleX(var(--scale)) rotate(0deg); }
  100% { transform: scaleX(var(--scale)) rotate(180deg); }
}
html { --scale: 1; }
html.tweaked { --scale: -1; }
div { animation: spin 1000000s cubic-bezier(0, 1, 1, 0) -500000s; }
</style><body><div></div></body></html>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	target := timelineTarget(t, doc)
	var root *html.Node
	for n := target; n != nil; n = n.Parent {
		if n.Type == html.ElementNode && n.TagName == "html" {
			root = n
		}
	}
	if root == nil {
		t.Fatal("no <html> element")
	}
	s := ApplyStylesToDocument(doc, 800, 600)[target]
	got, _ := s.Get("transform")
	assertTransformsEqual(t, got, "scaleX(1) rotate(90deg)")

	root.Attributes["class"] = "tweaked"
	s = ApplyStylesToDocument(doc, 800, 600)[target]
	got, _ = s.Get("transform")
	assertTransformsEqual(t, got, "scaleX(-1) rotate(90deg)")
}

// styleOfSoleDiv parses src and returns the style of its one <div>.
func styleOfSoleDiv(t *testing.T, src string) *Style {
	t.Helper()
	doc, err := html.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return ApplyStylesToDocument(doc, 800, 600)[timelineTarget(t, doc)]
}

// A keyframe that animates a custom property and reads it through var() sees
// the animated value: the custom property's interpolation is applied before
// the var() in an animated standard property is substituted. Mirrors Blink
// StyleCascade::ResolveVarInto, which runs LookupAndApply on the referenced
// custom property, whose winning cascade entry is the interpolation
// (StyleCascade::LookupAndApplyInterpolation;
// core/css/resolver/style_cascade.cc:1737-1800, :940-969, :999-1022 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCSSAnimationKeyframeVarReadsAnimatedCustomProperty(t *testing.T) {
	s := styleOfSoleDiv(t, `<style>
@keyframes k { from, to { --c: rgb(0, 0, 255); color: var(--c); } }
div { --c: rgb(255, 0, 0); color: black; animation: k 10s -5s linear; }
</style><div></div>`)
	if got, want := s.GetColor(), (Color{R: 0, G: 0, B: 255, A: 1}); got != want {
		t.Errorf("color = %+v, want %+v (the animated --c)", got, want)
	}

	// With no underlying --a the reference still resolves: the keyframe's
	// own --a is in the cascade.
	s = styleOfSoleDiv(t, `<style>
@keyframes k { from, to { --a: 10px; width: var(--a); } }
div { width: 50px; animation: k 10s -5s linear; }
</style><div></div>`)
	if got, _ := s.Get("width"); got != "10px" {
		t.Errorf("width = %q, want 10px (the animated --a)", got)
	}

	// The reference reaches the animated property through a second animated
	// custom property, whatever the order they are applied in.
	s = styleOfSoleDiv(t, `<style>
@keyframes k { from, to { --a: var(--b); --b: 30px; width: var(--a); } }
div { --b: 5px; width: 50px; animation: k 10s -5s linear; }
</style><div></div>`)
	if got, _ := s.Get("width"); got != "30px" {
		t.Errorf("width = %q, want 30px (--a reads the animated --b)", got)
	}

	// An author !important custom property outranks the animation, and
	// var() reads the winner.
	s = styleOfSoleDiv(t, `<style>
@keyframes k { from, to { --a: 10px; width: var(--a); } }
div { --a: 70px !important; width: 50px; animation: k 10s -5s linear; }
</style><div></div>`)
	if got, _ := s.Get("width"); got != "70px" {
		t.Errorf("width = %q, want 70px (the !important --a)", got)
	}
}

// A var() whose custom properties form a cycle is invalid at computed-value
// time, so the keyframe value is `unset`, not the literal var() text
// (StyleCascade::ResolveVarInto's CascadeResolver::DetectCycle,
// style_cascade.cc:1789-1797 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestKeyframeVar_CycleIsUnset(t *testing.T) {
	base := NewStyle()
	base.Set("--a", "var(--b)")
	base.Set("--b", "var(--a)")
	base.Set("opacity", "0.25")
	got := sampleKeyframes(t, "opacity", "var(--a)", "var(--a)", 0.5, base)
	if got != "unset" {
		t.Errorf("opacity = %q, want unset", got)
	}
}

// --- LOU-594: the scale property in a keyframe ------------------------------

// assertScaleEqual checks that the scale value computes to (x, y, z).
func assertScaleEqual(t *testing.T, value string, x, y, z float64) {
	t.Helper()
	s := NewStyle()
	s.Set("scale", value)
	op := s.Scale()
	if op == nil {
		t.Errorf("scale: %s computes to none, want (%v, %v, %v)", value, x, y, z)
		return
	}
	if op.X != x || op.Y != y || op.Z != z {
		t.Errorf("scale: %s = (%v, %v, %v), want (%v, %v, %v)", value, op.X, op.Y, op.Z, x, y, z)
	}
}

// A scale factor may be a math function: StyleBuilderConverter::ConvertScale
// reads each one with CSSPrimitiveValue::ComputeNumber, which evaluates a
// math function and divides a percentage by 100
// (core/css/resolver/style_builder_converter.cc:3402-3426 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// core/css/css_primitive_value.cc:377-384 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestConvertScale_MathFunctionFactor(t *testing.T) {
	for _, tc := range []struct {
		scale   string
		x, y, z float64
	}{
		{"calc(3)", 3, 3, 1},
		{"calc(1 + 1) calc(0.5 * 3)", 2, 1.5, 1},
		{"calc(50% * 3)", 1.5, 1.5, 1},
		{"2 3 calc(2 * 2)", 2, 3, 4},
	} {
		assertScaleEqual(t, tc.scale, tc.x, tc.y, tc.z)
	}
	// A length is not a scale factor.
	s := NewStyle()
	s.Set("scale", "calc(3px)")
	if op := s.Scale(); op != nil {
		t.Errorf("scale: calc(3px) = %+v, want none", op)
	}
	assertTransformsEqual(t, "scale(calc(3))", "scale(3)")
	// A value with no factor is not a scale value.
	if op := convertScale(nil, calcContext{}); op != nil {
		t.Errorf("convertScale of no factor = %+v, want nil", op)
	}
}

// scale interpolates as three numbers, `none` taking the identity (1, 1, 1)
// when the other endpoint has a value. Mirrors CSSScaleInterpolationType::
// MaybeConvertValue and MaybeMergeSingles
// (core/animation/css_scale_interpolation_type.cc:194-241, :259-276 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestKeyframeScale_InterpolatesAsThreeNumbers(t *testing.T) {
	assertScaleEqual(t, sampleKeyframes(t, "scale", "none", "3", 0.5, nil), 2, 2, 1)
	assertScaleEqual(t, sampleKeyframes(t, "scale", "3", "none", 0.25, nil), 2.5, 2.5, 1)
	assertScaleEqual(t, sampleKeyframes(t, "scale", "1 2", "3 4 5", 0.5, nil), 2, 3, 3)
	assertScaleEqual(t, sampleKeyframes(t, "scale", "1", "calc(3)", 0.5, nil), 2, 2, 1)
	assertScaleEqual(t, sampleKeyframes(t, "scale", "100%", "300%", 0.5, nil), 2, 2, 1)
	if got := sampleKeyframes(t, "scale", "none", "none", 0.5, nil); got != "none" {
		t.Errorf("scale none->none = %q, want none", got)
	}
	// InterpolableNumber::Interpolate is from * (1 - progress) + to * progress
	// (core/animation/interpolable_value.cc:105-115 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which stays finite between
	// two factors clamped to the largest double.
	assertScaleEqual(t, sampleKeyframes(t, "scale", "calc(-1 / 0)", "calc(1 / 0)", 0.5, nil), 0, 0, 1)
}

// A keyframe that does not declare an animated property is a neutral
// keyframe: it takes the underlying value, which is the property's initial
// value when the element's style does not set the property. Mirrors
// CSSInterpolationType::MaybeConvertSingleInternal returning
// MaybeConvertNeutral for a keyframe with no value, over the underlying value
// CSSInterpolationType::MaybeConvertUnderlyingValue reads from the base
// ComputedStyle (core/animation/css_interpolation_type.cc:251-252, :414-419 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCSSAnimationNeutralKeyframeIsInitialValue(t *testing.T) {
	// css-transforms/scale-animation-with-var-001.html.
	s := styleOfSoleDiv(t, `<style>
@keyframes k { to { scale: var(--scale-to); } }
div { --percentage: 3; --scale-to: calc(var(--percentage)); animation: k linear 2s -1s paused; }
</style><div></div>`)
	got, _ := s.Get("scale")
	assertScaleEqual(t, got, 2, 2, 1)

	s = styleOfSoleDiv(t, `<style>
@keyframes k { 50% { scale: 3 5; } }
div { animation: k linear 2s -0.5s paused; }
</style><div></div>`)
	got, _ = s.Get("scale")
	assertScaleEqual(t, got, 2, 3, 1)

	s = styleOfSoleDiv(t, `<style>
@keyframes k { to { opacity: 0; } }
div { animation: k linear 2s -0.5s paused; }
</style><div></div>`)
	if got := opacityOf(t, s); got != 0.75 {
		t.Errorf("opacity = %v, want 0.75 (from the initial 1)", got)
	}

	s = styleOfSoleDiv(t, `<style>
@keyframes k { to { transform: translateX(100px); } }
div { animation: k linear 2s -1s paused; }
</style><div></div>`)
	got, _ = s.Get("transform")
	assertTransformsEqual(t, got, "translateX(50px)")

	// A declared underlying value still wins over the initial value.
	s = styleOfSoleDiv(t, `<style>
@keyframes k { to { scale: 4; } }
div { scale: 2; animation: k linear 2s -1s paused; }
</style><div></div>`)
	got, _ = s.Get("scale")
	assertScaleEqual(t, got, 3, 3, 1)
}

// Every scale function reads its factors with ComputeNumber: scaleZ() and
// scale3d() take a math function and a percentage like scale()
// (core/css/resolver/transform_builder.cc:137-176 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the grammar is
// ConsumeNumberOrPercent / ConsumeNumbersOrPercents,
// core/css/properties/css_parsing_utils.cc:9486-9549 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCreateTransformOperation_ScaleZAndScale3dMathFunctionFactor(t *testing.T) {
	assertTransformsEqual(t, "scaleZ(calc(2))", "scaleZ(2)")
	assertTransformsEqual(t, "scaleZ(50%)", "scaleZ(0.5)")
	assertTransformsEqual(t, "scale3d(calc(2), 50%, calc(1 + 2))", "scale3d(2, 0.5, 3)")
}

// A factor's math function resolves its relative lengths against the element
// (ComputeNumber takes the CSSToLengthConversionData), and its result is
// clamped to a finite double (CSSMathFunctionValue::ComputeNumber,
// core/css/css_math_function_value.cc:99-114 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestConvertScale_MathFunctionFactorResolvesLengthsAndClamps(t *testing.T) {
	s := NewStyle()
	s.Set("font-size", "32px")
	s.Set("scale", "calc(sign(1em - 20px))")
	if op := s.Scale(); op == nil || op.X != 1 {
		t.Errorf("scale: calc(sign(1em - 20px)) at 32px = %+v, want x = 1", op)
	}
	assertScaleEqual(t, "calc(1 / 0)", math.MaxFloat64, math.MaxFloat64, 1)
}

// A property's keyframes are the keyframes that declare it; a neutral
// keyframe is added only at offset 0 or 1, when the property's first or last
// keyframe is not there. A keyframe between them that does not declare the
// property is not one of its keyframes. Mirrors
// KeyframeEffectModelBase::EnsureKeyframeGroups and
// PropertySpecificKeyframeGroup::AddSyntheticKeyframeIfRequired
// (core/animation/keyframe_effect_model.cc:509-553, :846-865 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCSSAnimationKeyframeWithoutPropertyIsNotNeutral(t *testing.T) {
	s := styleOfSoleDiv(t, `<style>
@keyframes k { from { opacity: 0; } 50% { color: red; } to { opacity: 0; } }
div { animation: k linear 2s -1s paused; }
</style><div></div>`)
	if got := opacityOf(t, s); got != 0 {
		t.Errorf("opacity = %v, want 0 (the 50%% keyframe does not declare opacity)", got)
	}

	s = styleOfSoleDiv(t, `<style>
@keyframes k { from { opacity: 0; } 50% { color: red; } to { opacity: 1; } }
div { opacity: 0.9; animation: k linear 2s -0.5s paused; }
</style><div></div>`)
	if got := opacityOf(t, s); got != 0.25 {
		t.Errorf("opacity = %v, want 0.25 (0 to 1, not through the underlying 0.9)", got)
	}
}

// A keyword at one end of an interpolation is the value it stands for.
func TestKeyframeCSSWideKeywordsInterpolate(t *testing.T) {
	for _, tc := range []struct{ prop, from, to, want string }{
		{"margin-left", "inherit", "10px", "15px"},
		{"margin-left", "revert-layer", "10px", "7px"},
		{"opacity", "initial", "0", "0.5"},
		{"letter-spacing", "unset", "10px", "15px"},
		{"letter-spacing", "initial", "10px", "5px"},
	} {
		s := styleOfSoleDiv(t, `<style>
@keyframes k { from { `+tc.prop+`: `+tc.from+` } to { `+tc.prop+`: `+tc.to+` } }
body { margin-left: 20px; letter-spacing: 20px }
div { margin-left: 4px; letter-spacing: 4px; opacity: 0.25; animation: k 100s linear -50s }
</style><body><div></div></body>`)
		if got, _ := s.Get(tc.prop); got != tc.want {
			t.Errorf("%s from %s to %s at half: %q, want %q", tc.prop, tc.from, tc.to, got, tc.want)
		}
	}
}

// A script's keyframes keep a border-radius of several values whole: what
// Element.animate() writes back is a declaration of border-radius.
func TestScriptKeyframesKeepBorderRadius(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		progress float64
		want     string
	}{
		{"10px 20px", "10px 20px", 0, "10px 20px"},
		{"10px / 20px", "10px / 20px", 0.5, "10px / 20px"},
		{"0px", "10px", 0.5, "5px"},
	} {
		if got := sampleKeyframes(t, "border-radius", tc.from, tc.to, tc.progress, nil); got != tc.want {
			t.Errorf("from %q to %q at %g: %q, want %q", tc.from, tc.to, tc.progress, got, tc.want)
		}
	}
}
