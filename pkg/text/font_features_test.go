package text

import (
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"

	"mazarin/textshape"
)

func styleWith(props ...string) *css.Style {
	s := css.NewStyle()
	for i := 0; i+1 < len(props); i += 2 {
		s.Properties[props[i]] = props[i+1]
	}
	return s
}

// TestGetFontFeatures: the face-independent list, in FromFontDescription's
// order with font-feature-settings last. The features of font-variant-caps are
// not in it: the shaper puts them in front, font by font
// (TestSmallCapsFeatureBeforeOthers).
func TestGetFontFeatures(t *testing.T) {
	if got := GetFontFeatures(styleWith()); got != nil {
		t.Errorf("initial values: got %v, want nil (HarfBuzz defaults)", got)
	}
	if got := GetFontFeatures(nil); got != nil {
		t.Errorf("nil style: got %v, want nil", got)
	}
	got := GetFontFeatures(styleWith(
		"font-variant-caps", "small-caps",
		"font-kerning", "none",
		"font-variant-numeric", "tabular-nums",
		"font-feature-settings", `"kern" 1`,
	))
	want := []textshape.FontFeature{
		ff("kern", 0), ff("vkrn", 0),
		ff("tnum", 1), ff("kern", 1),
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestGetFontFeatures_FontVariant: each font-variant-* longhand turns on the
// features FontFeatureRange::FromFontDescription pushes for it, in that
// function's order whatever the order of the value's keywords
// (platform/fonts/shaping/font_features.cc:52-237 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). WPT css-fonts/
// font-variant-ligatures, -numeric, -east-asian, -position.
func TestGetFontFeatures_FontVariant(t *testing.T) {
	tests := []struct {
		name  string
		props []string
		want  []textshape.FontFeature
	}{
		// liga, clig and calt are on by default in HarfBuzz, dlig and hlig
		// off: only a departure from the default is pushed (:57-87).
		{"ligatures at the HarfBuzz defaults",
			[]string{"font-variant-ligatures", "common-ligatures no-discretionary-ligatures no-historical-ligatures contextual"}, nil},
		{"ligatures enabled",
			[]string{"font-variant-ligatures", "contextual historical-ligatures discretionary-ligatures common-ligatures"},
			[]textshape.FontFeature{ff("dlig", 1), ff("hlig", 1)}},
		{"ligatures disabled",
			[]string{"font-variant-ligatures", "no-contextual no-common-ligatures"},
			[]textshape.FontFeature{ff("liga", 0), ff("clig", 0), ff("calt", 0)}},
		{"ligatures none",
			[]string{"font-variant-ligatures", "none"},
			[]textshape.FontFeature{ff("liga", 0), ff("clig", 0), ff("calt", 0)}},
		// Form, width, ruby (:108-153).
		{"east-asian",
			[]string{"font-variant-east-asian", "jis78 full-width ruby"},
			[]textshape.FontFeature{ff("jp78", 1), ff("fwid", 1), ff("ruby", 1)}},
		{"east-asian proportional",
			[]string{"font-variant-east-asian", "simplified proportional-width"},
			[]textshape.FontFeature{ff("smpl", 1), ff("pwid", 1)}},
		// Figure, spacing, fraction, ordinal, slashed zero (:156-196).
		{"numeric in FromFontDescription's order",
			[]string{"font-variant-numeric", "slashed-zero ordinal stacked-fractions tabular-nums oldstyle-nums"},
			[]textshape.FontFeature{ff("onum", 1), ff("tnum", 1), ff("afrc", 1), ff("ordn", 1), ff("zero", 1)}},
		{"numeric lining proportional diagonal",
			[]string{"font-variant-numeric", "lining-nums proportional-nums diagonal-fractions"},
			[]textshape.FontFeature{ff("lnum", 1), ff("pnum", 1), ff("frac", 1)}},
		// font-variant-position comes after font-feature-settings (:228-237).
		{"position sub", []string{"font-variant-position", "sub"}, []textshape.FontFeature{ff("subs", 1)}},
		{"position super", []string{"font-variant-position", "super"}, []textshape.FontFeature{ff("sups", 1)}},
		{"position normal", []string{"font-variant-position", "normal"}, nil},
		{"position after font-feature-settings",
			[]string{"font-variant-position", "sub", "font-feature-settings", `"subs" 0`, "font-variant-numeric", "ordinal"},
			[]textshape.FontFeature{ff("ordn", 1), ff("subs", 0), ff("subs", 1)}},
	}
	for _, tt := range tests {
		if got := GetFontFeatures(styleWith(tt.props...)); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestGetFontFeatures_LetterSpacing: letter-spacing other than 0 turns every
// ligature off, whatever font-variant-ligatures asks for, and
// font-feature-settings still comes after it (FontFeatureRange::
// FromFontDescription, platform/fonts/shaping/font_features.cc:52-87 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestGetFontFeatures_LetterSpacing(t *testing.T) {
	off := []textshape.FontFeature{ff("liga", 0), ff("clig", 0), ff("calt", 0)}
	for _, tt := range []struct {
		name  string
		props []string
		want  []textshape.FontFeature
	}{
		{"wide", []string{"letter-spacing", "3px"}, off},
		{"narrow", []string{"letter-spacing", "-2px"}, off},
		{"none", []string{"letter-spacing", "0px"}, nil},
		{"normal", []string{"letter-spacing", "normal"}, nil},
		{"with the ligatures on",
			[]string{"letter-spacing", "3px", "font-variant-ligatures", "common-ligatures discretionary-ligatures historical-ligatures contextual"}, off},
		{"with the ligatures off", []string{"letter-spacing", "3px", "font-variant-ligatures", "none"}, off},
		{"with font-feature-settings",
			[]string{"letter-spacing", "3px", "font-feature-settings", `"liga" 1`}, append(slices.Clone(off), ff("liga", 1))},
	} {
		if got := GetFontFeatures(styleWith(tt.props...)); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestGetFontFeatures_FontVariantCascade: the font-variant-* longhands
// inherit, font-variant-position included (css_properties.json5:1835-1851 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the font-variant shorthand
// resets the ones its value omits, so `normal` and `none` on a child undo
// the parent's features (FontVariant::ParseShorthand, core/css/properties/
// shorthands/shorthands_custom.cc:3307-3445 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). WPT css-fonts/font-variant-01,
// font-variant-02.
func TestGetFontFeatures_FontVariantCascade(t *testing.T) {
	doc, err := html.Parse(`<style>
.outer {
  font-variant-ligatures: discretionary-ligatures historical-ligatures;
  font-variant-numeric: oldstyle-nums;
  font-variant-caps: small-caps;
  font-variant-east-asian: jis90;
  font-variant-position: sub;
}
#normal { font-variant: normal }
#none { font-variant: none }
#super { font-variant: super }
#invalid { font-variant: super sub }
#var { --v: all-small-caps super; font-variant: var(--v) }
#varcase { --n: Tabular-Nums; --p: Super; font-variant: normal; font-variant-numeric: var(--n); font-variant-position: var(--p) }
#font { font: 12px serif }
#fontcaps { font: small-caps 12px serif }
#fontinvalid { font: bold 12px }
#fontsystem { font: menu }
</style><p class="outer"><span id="inherits"></span><span id="normal"></span><span id="none"></span><span id="super"></span><span id="invalid"></span><span id="var"></span><span id="varcase"></span><span id="font"></span><span id="fontcaps"></span><span id="fontinvalid"></span><span id="fontsystem"></span></p>`)
	if err != nil {
		t.Fatal(err)
	}
	outer := []textshape.FontFeature{ff("dlig", 1), ff("hlig", 1), ff("jp90", 1), ff("onum", 1), ff("subs", 1)}
	want := map[string][]textshape.FontFeature{
		"inherits": outer,
		"normal":   nil,
		"none":     {ff("liga", 0), ff("clig", 0), ff("calt", 0)},
		"super":    {ff("sups", 1)},
		"invalid":  outer,
		"var":      {ff("sups", 1)},
		// A longhand's var() value is not parsed again once substituted.
		"varcase": {ff("tnum", 1), ff("sups", 1)},
		// font resets every font-variant longhand (ConsumeFont,
		// core/css/properties/shorthands/shorthands_custom.cc:3163-3229 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		"font":     nil,
		"fontcaps": nil,
		// A font value without a family is invalid and resets nothing.
		"fontinvalid": outer,
		// A system font resets them too (ConsumeSystemFont, :3081-3092;
		// a pending system font value is normal for each longhand).
		"fontsystem": nil,
	}
	wantCaps := map[string]FontVariantCaps{ // the others are normal
		"inherits":    FontVariantCapsSmallCaps,
		"invalid":     FontVariantCapsSmallCaps,
		"var":         FontVariantCapsAllSmallCaps,
		"fontcaps":    FontVariantCapsSmallCaps,
		"fontinvalid": FontVariantCapsSmallCaps,
	}
	seen := 0
	for node, style := range css.ApplyStylesToDocument(doc, 800, 600) {
		id, _ := node.GetAttribute("id")
		w, ok := want[id]
		if !ok {
			continue
		}
		seen++
		if got := GetFontFeatures(style); !slices.Equal(got, w) {
			t.Errorf("#%s: got %v, want %v", id, got, w)
		}
		if got := fontVariantCapsOf(style); got != wantCaps[id] {
			t.Errorf("#%s: font-variant-caps %v, want %v", id, got, wantCaps[id])
		}
	}
	if seen != len(want) {
		t.Fatalf("styled %d of the %d spans", seen, len(want))
	}
}

// TestMeasureText_FeaturesShapeAndKeyTheCache: features reach the shaper
// and are part of the measure cache key, so a kern-off measurement of a
// kerning pair is not served the cached kerned width (or vice versa).
func TestMeasureText_FeaturesShapeAndKeyTheCache(t *testing.T) {
	path := DefaultFontConfig().Regular
	kernOff := []textshape.FontFeature{ff("kern", 0)}
	a := measureWidth("A", 40, path, nil)
	v := measureWidth("V", 40, path, nil)
	kerned := measureWidth("AV", 40, path, nil)
	if kerned >= a+v {
		t.Fatalf("precondition: AV kerned %v, want < A+V %v", kerned, a+v)
	}
	if got := measureWidth("AV", 40, path, kernOff); got != a+v {
		t.Errorf("AV with kern=0: %v, want A+V %v", got, a+v)
	}
	if got := measureWidth("AV", 40, path, nil); got != kerned {
		t.Errorf("AV with no features after a kern=0 measurement: %v, want kerned %v", got, kerned)
	}
	cum, ok := shapeAdvancesFloat("AV", 40, path, kernOff)
	if !ok || cum[2] != a+v {
		t.Errorf("shapeAdvancesFloat(AV, kern=0) = %v ok=%v, want end %v", cum, ok, a+v)
	}
	cum, ok = shapeAdvancesMixedFloat("AV", []DirectionRun{{Start: 0, End: 2}}, 40, path, kernOff)
	if !ok || cum[2] != a+v {
		t.Errorf("shapeAdvancesMixedFloat(AV, kern=0) = %v ok=%v, want end %v", cum, ok, a+v)
	}
}
