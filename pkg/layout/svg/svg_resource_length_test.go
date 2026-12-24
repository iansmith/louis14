package svg

import (
	"math"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// The length attributes of gradients, patterns, masks and filters are
// SVGLength, resolved against the element's own style and, for a
// percentage, later against the viewport or the unit bounding box
// (LOU-1426).

// resourceLengthStyle is a 20px element in an 800x600 viewport whose font
// has a 10px "0", an 8px x-height, a 14px cap-height, an 18px ideograph and
// a 24px line-height.
func resourceLengthStyle(ElementAdapter) *css.Style {
	style := css.NewStyle()
	style.Set("font-size", "20px")
	style.SetZeroWidth(10)
	style.XHeight = 8
	style.CapHeight = 14
	style.LhSize = 24
	style.IcWidth, style.HasIdeographicInlineSize = 18, true
	style.ViewportWidth, style.ViewportHeight = 800, 600
	return style
}

// resourceLength is one length attribute of a built resource and the axis
// it resolves along.
type resourceLength struct {
	name   string
	axis   SVGLengthMode
	length SVGGradientLength
}

// resourceLengthOwners builds each resource with every length attribute it
// owns set to the same value.
var resourceLengthOwners = []struct {
	name  string
	build func(value string, styles StyleResolver) []resourceLength
}{
	{"linearGradient", func(v string, styles StyleResolver) []resourceLength {
		g := NewSVGLinearGradient(lengthElement("lineargradient", v, "x1", "y1", "x2", "y2"), styles)
		return []resourceLength{
			{"x1", LengthModeWidth, g.X1}, {"y1", LengthModeHeight, g.Y1},
			{"x2", LengthModeWidth, g.X2}, {"y2", LengthModeHeight, g.Y2},
		}
	}},
	{"radialGradient", func(v string, styles StyleResolver) []resourceLength {
		g := NewSVGRadialGradient(lengthElement("radialgradient", v, "cx", "cy", "r", "fx", "fy", "fr"), styles)
		return []resourceLength{
			{"cx", LengthModeWidth, g.Cx}, {"cy", LengthModeHeight, g.Cy}, {"r", LengthModeOther, g.R},
			{"fx", LengthModeWidth, g.Fx}, {"fy", LengthModeHeight, g.Fy}, {"fr", LengthModeOther, g.Fr},
		}
	}},
	{"pattern", func(v string, styles StyleResolver) []resourceLength {
		p := NewSVGPattern(regionElement("pattern", v), SVGLengthContext{}, styles)
		return regionLengths(p.TileX, p.TileY, p.TileWidth, p.TileHeight)
	}},
	{"mask", func(v string, styles StyleResolver) []resourceLength {
		m := NewSVGResourceMasker(regionElement("mask", v), SVGLengthContext{}, styles)
		return regionLengths(m.X, m.Y, m.Width, m.Height)
	}},
	{"filter", func(v string, styles StyleResolver) []resourceLength {
		f := NewSVGResourceFilter(regionElement("filter", v), SVGLengthContext{}, styles)
		return regionLengths(f.X, f.Y, f.Width, f.Height)
	}},
}

// regionElement and regionLengths are the x, y, width and height that
// patterns, masks and filters share.
func regionElement(tag, value string) *fakeAdapter {
	return lengthElement(tag, value, "x", "y", "width", "height")
}

func regionLengths(x, y, width, height SVGGradientLength) []resourceLength {
	return []resourceLength{
		{"x", LengthModeWidth, x}, {"y", LengthModeHeight, y},
		{"width", LengthModeWidth, width}, {"height", LengthModeHeight, height},
	}
}

func lengthElement(tag, value string, attrs ...string) *fakeAdapter {
	e := svgElement(tag, map[string]string{})
	for _, a := range attrs {
		e.attrs[a] = value
	}
	return e
}

// missingLength is the default the tests hand ResolveAgainst: what comes
// back for an attribute with no usable value.
const missingLength = -7

// fixed is a length that is the same on every basis.
func fixed(v float64) func(float64) float64 { return func(float64) float64 { return v } }

// percentPlus is percent% of the basis plus px.
func percentPlus(percent, px float64) func(float64) float64 {
	return func(basis float64) float64 { return basis*percent/100 + px }
}

// TestResourceLengths covers one case per unit family. want gives the used
// value for a percentage basis: the viewport dimension in userSpaceOnUse, 1
// in objectBoundingBox (ObjectBoundingBoxUnitToUserUnits,
// core/layout/svg/layout_svg_resource_container.cc:46-63 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestResourceLengths(t *testing.T) {
	cases := []struct {
		value string
		want  func(basis float64) float64
	}{
		// Numbers, px and the absolute units.
		{"30", fixed(30)},
		{"-10", fixed(-10)},
		{"30px", fixed(30)},
		{"2.54cm", fixed(96)},
		{"25.4mm", fixed(96)},
		{"101.6Q", fixed(96)},
		{"1in", fixed(96)},
		{"72pt", fixed(96)},
		{"6pc", fixed(96)},
		// Font-relative units read the element's font and its metrics.
		{"2em", fixed(40)},
		{".5em", fixed(10)},
		{"2ex", fixed(16)},
		{"3ch", fixed(30)},
		{"2ic", fixed(36)},
		{"2cap", fixed(28)},
		{"2lh", fixed(48)},
		{"2rem", fixed(32)},
		// The root forms. A style built outside the cascade has its own
		// font stand for the root's.
		{"2rex", fixed(16)},
		{"3rch", fixed(30)},
		{"2ric", fixed(36)},
		{"2rcap", fixed(28)},
		{"calc(10% + 1rch)", percentPlus(10, 10)},
		// Viewport units.
		{"10vw", fixed(80)},
		{"10vh", fixed(60)},
		{"10vmin", fixed(60)},
		{"10vmax", fixed(80)},
		{"10svw", fixed(80)},
		{"10dvh", fixed(60)},
		// Upper case, scientific notation and surrounding white space.
		{"2EM", fixed(40)},
		{"1IN", fixed(96)},
		{"1e2", fixed(100)},
		{"1E+2px", fixed(100)},
		{"1e1em", fixed(200)},
		{" \t30px\n", fixed(30)},
		// Percentages and math functions.
		{"25%", percentPlus(25, 0)},
		{"-5%", percentPlus(-5, 0)},
		{"calc(25% + 0.25px)", percentPlus(25, 0.25)},
		{"CALC(25% + 1PX)", percentPlus(25, 1)},
		{"calc(10% + 1em)", percentPlus(10, 20)},
		{"calc(10% * 2)", percentPlus(20, 0)},
		{"calc(2em)", fixed(40)},
		{"calc(1rem + 1vw)", fixed(24)},
		{"calc(5)", fixed(5)},
		// The end of the value closes an open function (CSS Syntax 3,
		// "consume a function").
		{"calc(1px", fixed(1)},
		// CSS number syntax, an exponent or a `+` sign, and a function left
		// open at the end, where the value is mixed with a percentage or a
		// font-relative unit.
		{"calc(25% + 1e1px)", percentPlus(25, 10)},
		{"calc(+25% + 1px)", percentPlus(25, 1)},
		{"calc(1e1px + 1em)", fixed(30)},
		{"calc(1em * 1e1)", fixed(200)},
		{"calc(+2em)", fixed(40)},
		{"calc(2em", fixed(40)},
		{"calc(10% + 1em", percentPlus(10, 20)},
		{"calc(1em /* one */ + 2PX)", fixed(22)},
		// Nested parentheses and functions.
		{"calc((1em + 2px) * 2)", fixed(44)},
		{"calc(min(1em, 100px) + 10px)", fixed(30)},
		{"max(calc(1em), 50px)", fixed(50)},
		{"calc((10% + 1em) * 2)", percentPlus(20, 40)},
		{"calc((1em + 2px", fixed(22)},
		{"min(50%, 20px)", func(b float64) float64 { return math.Min(b/2, 20) }},
		{"max(10%, 2em)", func(b float64) float64 { return math.Max(b/10, 40) }},
		{"clamp(10px, 50%, 40px)", func(b float64) float64 { return math.Min(math.Max(b/2, 10), 40) }},
	}
	for _, owner := range resourceLengthOwners {
		t.Run(owner.name, func(t *testing.T) {
			for _, tc := range cases {
				for _, l := range owner.build(tc.value, resourceLengthStyle) {
					wantResourceLength(t, tc.value, l, tc.want)
				}
			}
		})
	}
}

// wantResourceLength checks the used value of l in both unit systems.
func wantResourceLength(t *testing.T, value string, l resourceLength, want func(float64) float64) {
	t.Helper()
	for _, u := range []struct {
		name  string
		units SVGUnitType
		basis float64
	}{
		{"userSpaceOnUse", SVGUnitUserSpaceOnUse, testLengthContext.percentageBasis(l.axis)},
		{"objectBoundingBox", SVGUnitObjectBoundingBox, 1},
	} {
		got := l.length.ResolveAgainst(u.units, l.axis, testLengthContext, missingLength)
		if w := want(u.basis); math.Abs(got-w) > 1e-6 {
			t.Errorf("%s=%q in %s: %v, want %v", l.name, value, u.name, got, w)
		}
	}
}

// An invalid value leaves the attribute at its initial value, and the
// attribute still counts as specified (SVGAnimatedPropertyBase::
// UpdateBaseValueFromAttribute, core/svg/properties/svg_animated_property.h:
// 157-183 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). So an invalid fx or
// fy is 50%, not cx or cy; every other attribute resolves to the caller's
// default, which is its initial value.
func TestResourceLengths_Invalid(t *testing.T) {
	for _, owner := range resourceLengthOwners {
		t.Run(owner.name, func(t *testing.T) {
			for _, value := range []string{
				"", "foo", "10 px", "1e", "10foo", "10deg", "30px 40px", "5,", "calc(1px + 1)", "min()",
				"30px)", "calc(1em))", "var(--x)",
			} {
				for _, l := range owner.build(value, resourceLengthStyle) {
					want := fixed(missingLength)
					if l.name == "fx" || l.name == "fy" {
						want = percentPlus(50, 0)
					}
					wantResourceLength(t, value, l, want)
				}
			}
		})
	}
}

// A math function still resolves when the percentage basis is 0.
func TestResourceLengths_ZeroPercentageBasis(t *testing.T) {
	g := NewSVGLinearGradient(lengthElement("lineargradient", "max(10px, 50%)", "x1"), resourceLengthStyle)
	got := g.X1.ResolveAgainst(SVGUnitUserSpaceOnUse, LengthModeWidth,
		NewSVGLengthContext(geometry.SizeF{}), missingLength)
	if got != 10 {
		t.Errorf("max(10px, 50%%) of 0 = %v, want 10", got)
	}
}

// A filter of a tree with no style resolver, such as one in an external
// document, still reads its own font-size attribute, and has no viewport for
// a viewport unit.
func TestResourceLengths_FilterWithoutStyles(t *testing.T) {
	f := NewSVGResourceFilter(svgElement("filter",
		map[string]string{"font-size": "10px", "width": "2em", "height": "50vh"}),
		SVGLengthContext{}, nil)
	got := f.Width.ResolveAgainst(SVGUnitUserSpaceOnUse, LengthModeWidth, testLengthContext, missingLength)
	if got != 20 {
		t.Errorf("width=2em at font-size=10px = %v, want 20", got)
	}
	got = f.Height.ResolveAgainst(SVGUnitUserSpaceOnUse, LengthModeHeight, testLengthContext, missingLength)
	if got != 0 {
		t.Errorf("height=50vh with no viewport = %v, want 0", got)
	}
}
