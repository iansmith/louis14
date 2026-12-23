package css

import (
	"fmt"
	"reflect"
	"testing"

	"louis14/pkg/html"
)

// LOU-865: a width or height endpoint that is min(), max() or clamp() with a
// percentage keeps its expression while it is interpolated, so its percentages
// are taken of the real percentage base at layout. Mirrors Blink
// InterpolableLength (core/animation/interpolable_length.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): MaybeConvertCSSValue (:58),
// MaybeMergeSingles (:274), Interpolate (:651) and CreateLength (:449).
//
// No other property keeps one: its readers have not all been shown to read it.
// Those blend as they did at 3f282ce9.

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

// The two readers of a width or height: ResolveLengthPercentage, which takes
// percentages of the containing block, and GetLength, which has none to take
// them of and estimates from the viewport. GetLength reads the number it read
// at 3f282ce9, where the blend was those pixels (the estimated column). So past
// an endpoint the value is held, as it was there: an extrapolated expression
// would estimate to another number.
func TestKeyframeMathLength_SizeReaders(t *testing.T) {
	cases := []struct {
		from, to  string
		progress  float64
		used      float64 // against 200px
		estimated float64 // at the 800x600 viewport
	}{
		{"min(50%, 300px)", "100px", 0.25, 100, 250},
		{"min(50%, 300px)", "100px", 0.5, 100, 200},
		{"min(50%, 300px)", "100px", 0.75, 100, 150},
		{"100px", "max(10%, 200px)", 0.25, 125, 125},
		{"100px", "max(10%, 200px)", 0.75, 175, 175},
		{"min(10%, 300px)", "100px", 0.25, 40, 85},
		{"min(10%, 300px)", "100px", 0.75, 80, 95},
		{"clamp(10px, 50%, 80px)", "0px", 0.5, 40, 40},
		{"min(50%, 300px)", "100px", -0.25, 100, 300},
		{"min(50%, 300px)", "100px", 1.25, 100, 100},
		{"max(10%, 200px)", "10px", 1.25, 10, 10},
		// Zero pixels beside the percentage, as in a box collapsing to 0.
		{"0px", "min(100%, 600px)", 0.5, 100, 300},
		{"min(50%, 300px)", "0px", 0.5, 50, 150},
		{"min(10%, 20%)", "0px", 0.25, 15, 60},
	}
	for _, prop := range []string{"width", "height"} {
		for _, c := range cases {
			s := viewportBase()
			s.Set(prop, interpolateValue(prop, c.from, c.to, c.progress, s))
			label := fmt.Sprintf("%s -> %s @%v = %q", c.from, c.to, c.progress, s.Properties[prop])
			if got, ok := s.ResolveLengthPercentage(prop, 200); !ok || !approxEq(got, c.used) {
				t.Errorf("%s %s: used %v (%v), want %v", prop, label, got, ok, c.used)
			}
			wantLength(t, label, s, prop, c.estimated)
		}
	}
}

// A calc() of px and % stays discrete, so a table row, which reads a
// percentage or a length (Blink's row block size handles IsPercent and IsFixed
// only, core/layout/table/table_layout_utils.cc:307-311 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), reads what it read before.
func TestKeyframeMathLength_TableRowCalc(t *testing.T) {
	for _, c := range []struct{ progress, want float64 }{{0.25, 0}, {0.75, 30}} {
		s := viewportBase()
		s.Set("height", sampleKeyframes(t, "height", "calc(50% + 20px)", "30px", c.progress, s))
		if _, ok := s.GetPercentage("height"); ok {
			t.Errorf("@%v: %q reads as a percentage", c.progress, s.Properties["height"])
		}
		if got, ok := s.GetLength("height"); ok != (c.want != 0) || got != c.want {
			t.Errorf("@%v: %q reads %v (%v), want %v", c.progress, s.Properties["height"], got, ok, c.want)
		}
	}
}

// Every output below, and every answer of the transition gate, is the one of
// merge-base 3f282ce9 for the same endpoints and progress.
func TestKeyframeMathLength_AsAtMergeBase(t *testing.T) {
	offList := []string{
		"margin-left", "padding-left", "min-width", "max-height", "flex-basis",
		"stroke-width", "stroke-dashoffset", "stroke-dasharray",
		"background-size", "grid-template-columns", "--x",
	}
	sizes := []string{"width", "height"}
	all := append(append([]string{}, sizes...), offList...)
	progress := [4]float64{-0.25, 0.25, 0.75, 1.25}
	cases := []struct {
		props    []string
		from, to string
		want     [4]string
		gate     bool
	}{
		{offList, "10px", "110px", [4]string{"10px", "35px", "85px", "110px"}, true},
		{offList, "10%", "50%", [4]string{"10%", "20%", "40%", "50%"}, true},
		{all, "10px", "50%", [4]string{"10px", "calc(7.5px + 12.5%)", "calc(2.5px + 37.5%)", "50%"}, true},
		{all, "calc(50% + 20px)", "30px", [4]string{"calc(50% + 20px)", "calc(50% + 20px)", "30px", "30px"}, false},
		{all, "calc(10px + 20%)", "calc(30px + 40%)", [4]string{"calc(10px + 20%)", "calc(10px + 20%)", "calc(30px + 40%)", "calc(30px + 40%)"}, false},
		{all, "max(10px, 50%)", "calc(20% + 10px)", [4]string{"max(10px, 50%)", "max(10px, 50%)", "calc(20% + 10px)", "calc(20% + 10px)"}, false},
		{offList, "min(50%, 300px)", "100px", [4]string{"min(50%, 300px)", "250px", "150px", "100px"}, true},
		{offList, "100px", "max(10%, 200px)", [4]string{"100px", "125px", "175px", "max(10%, 200px)"}, true},
		{offList, "min(10%, 20%)", "30px", [4]string{"min(10%, 20%)", "67.5px", "42.5px", "30px"}, true},
		{offList, "min(10%, 20%)", "0px", [4]string{"min(10%, 20%)", "60px", "20px", "0px"}, true},
	}
	base := viewportBase()
	for _, c := range cases {
		for _, prop := range c.props {
			for i, want := range c.want {
				if got := interpolateValue(prop, c.from, c.to, progress[i], base); got != want {
					t.Errorf("%s %s -> %s @%v = %q, want %q", prop, c.from, c.to, progress[i], got, want)
				}
			}
			if got := transitionValuesInterpolable(prop, c.from, c.to, base); got != c.gate {
				t.Errorf("gate %s %s -> %s = %v, want %v", prop, c.from, c.to, got, c.gate)
			}
		}
	}
	// The gate refuses a keyword, also one the blend reads as a length
	// (letter-spacing normal is 0).
	for _, c := range []struct{ prop, from, to, quarter string }{
		{"letter-spacing", "normal", "10px", "2.5px"},
		{"word-spacing", "normal", "max(10%, 5px)", "20px"},
		{"width", "auto", "10px", "auto"},
		{"margin-left", "auto", "max(10%, 5px)", "auto"},
	} {
		if transitionValuesInterpolable(c.prop, c.from, c.to, base) {
			t.Errorf("gate %s %s -> %s = true, want false", c.prop, c.from, c.to)
		}
		if got := interpolateValue(c.prop, c.from, c.to, 0.25, base); got != c.quarter {
			t.Errorf("%s %s -> %s @0.25 = %q, want %q", c.prop, c.from, c.to, got, c.quarter)
		}
	}
}

// The one output for a property other than width and height that differs from
// 3f282ce9: a calc() around nested comparisons did not parse there, so it was discrete. It parses now,
// authored or blended.
func TestKeyframeMathLength_NestedComparisonInCalcParses(t *testing.T) {
	got := interpolateValue("margin-left", "calc(min(10px, max(1px, 2px)) + 1px)", "100px", 0.25, viewportBase())
	if got != "27.25px" {
		t.Errorf("margin-left = %q, want \"27.25px\"", got)
	}
}

// Readers that take no math function read the same number as at 3f282ce9.
func TestKeyframeMathLength_ReadersWithoutMathFunctions(t *testing.T) {
	readers := []struct {
		prop string
		read func(*Style) any
	}{
		{"stroke-width", func(s *Style) any { return s.GetStrokeWidth() }},
		{"stroke-dashoffset", func(s *Style) any { return s.GetStrokeDashOffset() }},
		{"stroke-dasharray", func(s *Style) any { return s.GetStrokeDashArray() }},
		{"background-size", func(s *Style) any { return s.GetBackgroundSize() }},
		{"grid-template-columns", func(s *Style) any { return s.GetGridTemplateColumns() }},
	}
	cases := []struct {
		from, to  string
		progress  float64
		mergeBase string
	}{
		{"calc(50% + 20px)", "30px", 0.25, "calc(50% + 20px)"},
		{"calc(50% + 20px)", "30px", 0.75, "30px"},
		{"10px", "50%", -0.25, "10px"},
		{"10px", "50%", 1.25, "50%"},
		{"max(10%, 200px)", "8px", 0.5, "104px"},
	}
	for _, r := range readers {
		for _, c := range cases {
			want := viewportBase()
			want.Set(r.prop, c.mergeBase)
			got := viewportBase()
			got.Set(r.prop, sampleKeyframes(t, r.prop, c.from, c.to, c.progress, got))
			if !reflect.DeepEqual(r.read(got), r.read(want)) {
				t.Errorf("%s %s -> %s @%v: %q reads %v, want %v", r.prop, c.from, c.to, c.progress, got.Properties[r.prop], r.read(got), r.read(want))
			}
		}
	}
}

// A container query reads an animated width as it read the pixels 3f282ce9
// made of it, and estimates a static one as GetLength does. Blink queries the
// container's laid-out size.
func TestContainerQueryMathWidth(t *testing.T) {
	const blend = `@keyframes g { from { width: min(50%, 300px) } to { width: 100px } }
		#c { container-type: inline-size; animation: g 1s linear -0.5s paused }`
	cases := []struct {
		name, container, query string
		matches                bool
	}{
		{"animated min-width", blend, "(min-width: 200px)", true},
		{"animated max-width", blend, "(max-width: 200px)", true},
		{"animated wider", blend, "(min-width: 201px)", false},
		{"animated narrower", blend, "(max-width: 199px)", false},
		{"static min-width", `#c { container-type: inline-size; width: min(50%, 300px) }`, "(min-width: 300px)", true},
		{"static max-width", `#c { container-type: inline-size; width: min(50%, 300px) }`, "(max-width: 300px)", true},
		{"plain percentage is not estimated", `#c { container-type: inline-size; width: 50% }`, "(max-width: 0px)", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			styles := cascadeHTML(t, `<style>`+c.container+`
				@container `+c.query+` { #t { color: green } }
				</style><div id=c><p id=t>x</p></div>`, nil)
			if got := colorOf(t, styles, "t") == "green"; got != c.matches {
				t.Errorf("%s matches = %v, want %v", c.query, got, c.matches)
			}
		})
	}
}

func TestKeyframeMathLength_AgainstOtherForms(t *testing.T) {
	cases := []struct {
		name, from, to string
		want           float64 // at half progress, against 200px
	}{
		{"max against px", "max(50%, 10px)", "20px", 60},
		{"min against percent", "min(50px, 30%)", "10%", 35},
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

// An interpolated expression is an endpoint in turn: a transition interrupted
// part way starts from it.
func TestKeyframeMathLength_ResultInterpolatesAgain(t *testing.T) {
	base := viewportBase()
	half := sampleKeyframes(t, "width", "min(50px, 30%)", "max(75%, 100px)", 0.5, base)
	got := sampleKeyframes(t, "width", half, "10px", 0.5, base)
	assertUsedLength(t, "width", got, base, 200, 55)
}

// With no style to resolve a comparison against it is discrete.
func TestKeyframeMathLength_NilBase(t *testing.T) {
	for _, from := range []string{"min(50px, 30%)", "max(2em, 10%)"} {
		if got := sampleKeyframes(t, "width", from, "10px", 0.25, nil); got != from {
			t.Errorf("width = %q, want the discrete from value %q", got, from)
		}
	}
}

// A timing function that leaves [0, 1] extrapolates a px or % width or height,
// which stays non-negative (core/animation/length_property_functions.cc:12-51 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It holds the endpoint of a
// comparison, unlike Blink, which extrapolates the expression: GetLength's
// estimate of one would not be the number read at 3f282ce9.
func TestKeyframeMathLength_Overshoot(t *testing.T) {
	cases := []struct {
		name, from, to string
		t, want        float64 // against 200px
	}{
		{"px past the end", "10px", "110px", 1.25, 135},
		{"px below zero", "10px", "110px", -0.25, 0},
		{"percent past the end", "10%", "50%", 1.25, 120},
		{"expression past the end", "min(50px, 30%)", "max(75%, 100px)", 1.25, 150},
		{"expression below zero", "min(50px, 30%)", "max(75%, 100px)", -0.75, 50},
	}
	base := viewportBase()
	for _, c := range cases {
		for _, prop := range []string{"width", "height"} {
			got := interpolateValue(prop, c.from, c.to, c.t, base)
			assertUsedLength(t, prop+" "+c.name, got, base, 200, c.want)
		}
	}
	// A percentage stays a percentage at zero: a percentage height of an
	// auto-height parent is ignored, where 0px would collapse the box
	// (interpolable_length.cc:500-501 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if got := interpolateValue("height", "0%", "50%", -0.5, base); got != "0%" {
		t.Errorf("height 0%% -> 50%% @-0.5 = %q, want \"0%%\"", got)
	}
}

// The overshoot reaches the value through a keyframe's timing function:
// cubic-bezier(0, -1, 1, -1) is at -0.625 half way.
func TestKeyframeMathLength_OvershootingEasing(t *testing.T) {
	eff := BuildKeyframeEffect([]KeyframeRule{
		{Stop: "from", Declarations: map[string]string{"height": "110px", "animation-timing-function": "cubic-bezier(0, -1, 1, -1)"}},
		{Stop: "to", Declarations: map[string]string{"height": "10px"}},
	}, nil)
	if got := ResolveKeyframeStyle(eff, 0.5, viewportBase())["height"]; got != "172.5px" {
		t.Errorf("height = %q, want \"172.5px\"", got)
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

// A blend writes the expression inside a calc(). An exponent stays readable
// there; a comparison louis14 cannot read at all is discrete.
func TestKeyframeMathLength_TextUnreadableInABlend(t *testing.T) {
	base := viewportBase()
	// Each is 100px in a 200px block, so 80px a quarter of the way to 20px.
	for _, from := range []string{"min(50%, 1e2px)", "min(5e1%, 100px)", "min(50%, 1e1em)"} {
		got := sampleKeyframes(t, "width", from, "20px", 0.25, base)
		assertUsedLength(t, from, got, base, 200, 80)
	}
	// Once the text evaluator reads pi, this value belongs in the loop above.
	const unread = "min(50%, pi * 10px)"
	for _, c := range []struct {
		progress float64
		want     string
	}{{0.25, unread}, {0.75, "20px"}} {
		if got := sampleKeyframes(t, "width", unread, "20px", c.progress, base); got != c.want {
			t.Errorf("%s @%v = %q, want %q", unread, c.progress, got, c.want)
		}
	}
}
