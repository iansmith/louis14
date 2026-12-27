package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
)

// LOU-516. A fixed, percentage or calc() length becomes a LayoutUnit by
// truncating its float value toward zero (MinimumValueForLength,
// platform/geometry/length_functions.h:52-60; FixedPoint(float),
// platform/geometry/layout_unit.h:127-128 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, same lines @
// feb46ee808abee961e9321277b70b55697d3f8ad), and box-sizing works on that
// value (ResolveInlineLengthInternal, core/layout/length_utils.cc:79-108 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The expected values are raw
// 1/64 px units over 64.

// definiteSpace is a horizontal space with the given definite percentage size.
func definiteSpace(inline, block float64) ConstraintSpace {
	wdm := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	return NewConstraintSpaceBuilder(wdm, wdm, true).
		SetAvailableSize(LogicalSize{InlineSize: inline, BlockSize: block}).
		SetPercentageResolutionSize(LogicalSize{InlineSize: inline, BlockSize: block}).
		Build()
}

type sizeResolver func(*css.Style, WritingDirectionMode, ConstraintSpace, FragmentGeometry) (layoutunit.LayoutUnit, bool)

// alwaysSet adapts a min-size resolver, which has no unset result.
func alwaysSet(f func(*css.Style, WritingDirectionMode, ConstraintSpace, FragmentGeometry) layoutunit.LayoutUnit) sizeResolver {
	return func(s *css.Style, wdm WritingDirectionMode, space ConstraintSpace, geom FragmentGeometry) (layoutunit.LayoutUnit, bool) {
		return f(s, wdm, space, geom), true
	}
}

func TestResolveSizes_TruncateToLayoutUnit(t *testing.T) {
	resolvers := []struct {
		prop    string
		resolve sizeResolver
	}{
		{"width", ResolveInlineSize},
		{"min-width", alwaysSet(ResolveMinInlineSize)},
		{"max-width", ResolveMaxInlineSize},
		{"height", ResolveBlockSize},
		{"min-height", alwaysSet(ResolveMinBlockSize)},
		{"max-height", ResolveMaxBlockSize},
	}
	cases := []struct {
		value string
		want  float64
	}{
		{"0.1px", 6.0 / 64},
		{"0.2px", 12.0 / 64},
		{"0.4px", 25.0 / 64},
		{"0.9px", 57.0 / 64},
		{"calc(50% - 2 * 4.009px)", 2686.0 / 64}, // css-values/calc-rounding-003
		{"calc(10% + 0.2px)", 652.0 / 64},
		{"33.33%", 2133.0 / 64},
		{"66.67%", 4266.0 / 64},
	}
	space := definiteSpace(100, 100)
	wdm := space.WritingDirection
	for _, r := range resolvers {
		for _, c := range cases {
			style := makeStyle(r.prop, c.value)
			got, ok := r.resolve(style, wdm, space, ComputeFragmentGeometry(style, wdm))
			if !ok || got.Float64() != c.want {
				t.Errorf("%s: %s = (%v, %v), want %v", r.prop, c.value, got.Float64(), ok, c.want)
			}
		}
	}
}

// Three thirds of 100px stay inside it.
func TestResolveInlineSize_ThirdsFitTheirBase(t *testing.T) {
	space := definiteSpace(100, 100)
	wdm := space.WritingDirection
	style := makeStyle("width", "33.33%")
	got, _ := ResolveInlineSize(style, wdm, space, ComputeFragmentGeometry(style, wdm))
	if sum := got.MulInt(3).Float64(); sum != 6399.0/64 {
		t.Errorf("3 × 33.33%% of 100px = %v, want %v", sum, 6399.0/64)
	}
}

func TestResolveInlineSize_PercentOfFractionalBase(t *testing.T) {
	space := definiteSpace(100.5, 100)
	wdm := space.WritingDirection
	style := makeStyle("width", "33.33%")
	got, _ := ResolveInlineSize(style, wdm, space, ComputeFragmentGeometry(style, wdm))
	// 100.5 × 33.33% = 33.49665px = 2143.78 raw units.
	if want := 2143.0 / 64; got.Float64() != want {
		t.Errorf("33.33%% of 100.5px = %v, want %v", got.Float64(), want)
	}
}

// The float32 conversion absorbs float64 noise: 8.2em at 50px is
// 409.99999999999994 in float64 and 410 in Blink's float.
func TestResolveInlineSize_FontRelativeNoise(t *testing.T) {
	space := definiteSpace(800, 600)
	wdm := space.WritingDirection
	style := makeStyle("font-size", "50px", "width", "8.2em")
	got, _ := ResolveInlineSize(style, wdm, space, ComputeFragmentGeometry(style, wdm))
	if got.Float64() != 410 {
		t.Errorf("8.2em at 50px = %v, want 410", got.Float64())
	}
}

// The declared length is truncated before box-sizing takes the padding,
// itself truncated, out of it.
func TestResolveInlineSize_BorderBoxTruncatesFirst(t *testing.T) {
	space := definiteSpace(800, 600)
	wdm := space.WritingDirection
	style := makeStyle("box-sizing", "border-box", "width", "100.01px",
		"padding-left", "0.2px", "padding-right", "0.2px")
	geom := ComputeFragmentGeometry(style, wdm, 800)
	if got, want := geom.InlineBorderPadding(), 24.0/64; got != want {
		t.Errorf("padding 0.2px each side = %v, want %v", got, want)
	}
	got, _ := ResolveInlineSize(style, wdm, space, geom)
	if want := (6400.0 - 24) / 64; got.Float64() != want {
		t.Errorf("border-box 100.01px content = %v, want %v", got.Float64(), want)
	}
}

func TestResolveMarginsAndPadding_TruncateTowardZero(t *testing.T) {
	wdm := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	cases := []struct {
		value       string
		wantMargin  float64
		wantPadding float64
	}{
		{"4.009px", 4, 4},
		{"0.2px", 12.0 / 64, 12.0 / 64},
		{"-0.2px", -12.0 / 64, 0},
		{"-4.009px", -4, 0},
		{"66.67%", 4266.0 / 64, 4266.0 / 64},
		{"-66.67%", -4266.0 / 64, 0},
		{"calc(10% + 0.2px)", 652.0 / 64, 652.0 / 64},
	}
	for _, c := range cases {
		margin := ResolveMargins(makeStyle("margin-left", c.value), wdm, 100)
		if margin.InlineStart != c.wantMargin {
			t.Errorf("margin %s = %v, want %v", c.value, margin.InlineStart, c.wantMargin)
		}
		padding := ComputePadding(nil, makeStyle("padding-left", c.value), wdm, 100)
		if padding.InlineStart != c.wantPadding {
			t.Errorf("padding %s = %v, want %v", c.value, padding.InlineStart, c.wantPadding)
		}
	}
	// With no percentage base the lengths truncate just the same.
	if got := ComputePadding(nil, makeStyle("padding-left", "0.2px"), wdm).InlineStart; got != 12.0/64 {
		t.Errorf("padding 0.2px without a base = %v, want %v", got, 12.0/64)
	}
}

// The argument of a track's fit-content() is a length like any other. Each
// width is Chrome 159's.
func TestFitContentTrack_TruncatesArgument(t *testing.T) {
	const float = `<div style="float:left;width:40px;height:5px"></div>`
	for track, want := range map[string]float64{
		"fit-content(0.2px)":              12.0 / 64,
		"fit-content(66.67px)":            4266.0 / 64,
		"fit-content(calc(10px + 0.2px))": 652.0 / 64,
		"fit-content(90px)":               80, // the max-content size
	} {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><body><div style="display:grid;width:100px;grid-template-columns:`+track+`">`+
			`<div id=d style="overflow:hidden">`+float+float+`</div></div></body>`, nil)
		if d := findBox(fl.root, byID("d")); d == nil || d.Width != want {
			t.Errorf("%s: %s, want %v wide", track, boxDims(d), want)
		}
	}
}

// A length past LayoutUnit's range saturates (ClampRawValue,
// platform/geometry/layout_unit.h:98-100 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestResolveInlineSize_HugeLengthSaturates(t *testing.T) {
	space := definiteSpace(800, 600)
	wdm := space.WritingDirection
	for _, value := range []string{"1e12px", "calc(infinity * 1px)"} {
		style := makeStyle("width", value)
		got, ok := ResolveInlineSize(style, wdm, space, ComputeFragmentGeometry(style, wdm))
		if !ok || got != layoutunit.MaxValue {
			t.Errorf("width %s = (%v, %v), want %v", value, got.Float64(), ok, layoutunit.MaxValue.Float64())
		}
	}
}
