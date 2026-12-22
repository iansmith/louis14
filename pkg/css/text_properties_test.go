package css

import (
	"fmt"
	"reflect"
	"testing"
)

// The CSS text properties parse and compute as Blink does. The values are
// those of WPT css/css-text/parsing/*; where WPT and Blink differ (Chrome
// fails the subtest), Blink wins. Blink's parsers are the ParseSingleValue
// methods of core/css/properties/longhands/longhands_custom.cc and the
// Consume* helpers of core/css/properties/css_parsing_utils.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// textPropertyStyle cascades one element declaring `property: declared` at
// font-size 40px and returns its style.
func textPropertyStyle(t *testing.T, property, declared string) *Style {
	t.Helper()
	styles := cascadeHTML(t, fmt.Sprintf(
		`<div id="t" style='font-size: 40px; %s: %s'>x</div>`, property, declared), nil)
	return styleByID(t, styles, "t")
}

// textPropertyValid maps each property to its accepted values, declared to
// computed.
var textPropertyValid = map[string][][2]string{
	"white-space-collapse": {
		{"collapse", "collapse"}, {"preserve", "preserve"},
		{"preserve-breaks", "preserve-breaks"}, {"Break-Spaces", "break-spaces"},
	},
	"text-wrap-mode": {{"wrap", "wrap"}, {"NOWRAP", "nowrap"}},
	"text-wrap-style": {
		{"auto", "auto"}, {"balance", "balance"}, {"stable", "stable"},
		{"pretty", "pretty"},
	},
	"text-justify": {
		{"auto", "auto"}, {"none", "none"}, {"inter-word", "inter-word"},
		{"inter-character", "inter-character"}, {"Inter-Word", "inter-word"},
		// The legacy keyword (TextJustify::ParseSingleValue).
		{"distribute", "inter-character"},
	},
	"text-indent": {
		{"10px", "10px"}, {"20%", "20%"}, {"-30px", "-30px"}, {"-40%", "-40%"},
		{"10px hanging", "10px hanging"}, {"20% each-line", "20% each-line"},
		{"hanging 1em", "40px hanging"}, {"each-line 10px", "10px each-line"},
		{"hanging 20% each-line", "20% hanging each-line"},
		{"calc(10px - 0.5em)", "-10px"},
		{"each-line hanging calc(10px + 0.5em)", "30px hanging each-line"},
		{"10px HANGING", "10px hanging"},
		{"calc(1 * 10px) each-line", "10px each-line"},
	},
	"hyphenate-character": {
		{"auto", "auto"}, {`"="`, `"="`}, {`"/-/"`, `"/-/"`},
		{`"\1400"`, "\"᐀\""}, {`""`, `""`},
	},
	"hyphenate-limit-chars": {
		{"auto", "auto"}, {"auto auto", "auto"}, {"auto auto auto", "auto"},
		{"5", "5"}, {"5 2", "5 2"}, {"5 2 3", "5 2 3"},
		{"5 2 calc(3.1)", "5 2 3"}, {"auto 2", "auto 2"}, {"auto auto 2", "auto auto 2"},
		// HyphenateLimitChars::CSSValueFromComputedStyleInternal leaves out
		// only an auto third value; WPT expects otherwise and Chrome fails it.
		{"auto 2 2", "auto 2 2"}, {"auto 2 auto", "auto 2"}, {"5 auto auto", "5"},
	},
	"tab-size": {
		{"0", "0"}, {"2.5", "2.5"}, {"0px", "0px"}, {"10px", "10px"},
		{"calc(10px + 0.5em)", "30px"}, {"calc(10px - 0.5em)", "0px"},
		{"calc(2 + 3)", "5"}, {"calc(2 - 3)", "0"},
	},
	"text-autospace": {
		{"normal", "normal"}, {"no-autospace", "no-autospace"}, {"Normal", "normal"},
	},
	"text-spacing-trim": {
		{"normal", "normal"}, {"space-all", "space-all"},
		{"space-first", "space-first"}, {"trim-start", "trim-start"},
	},
	"text-fit": {
		{"none", "none"}, {"grow", "grow"}, {"shrink", "shrink"},
		{"grow consistent", "grow"}, {"grow per-line", "grow per-line"},
		{"grow per-line-all", "grow per-line-all"},
		{"grow per-line 132%", "grow per-line 132%"},
		{"grow consistent 300%", "grow 300%"}, {"shrink per-line 4%", "shrink per-line 4%"},
		{"shrink consistent 50%", "shrink 50%"}, {"grow calc(100% + 20%)", "grow 120%"},
	},
	"font-language-override": {
		{"normal", "normal"}, {`"TRK"`, `"TRK"`},
		// ParseFontLanguageOverrideString strips trailing spaces.
		{`"SRB "`, `"SRB"`},
	},
	"font-variation-settings": {
		{"normal", "normal"}, {`"wght" 400`, `"wght" 400`},
		// ConvertFontVariationSettings keeps the last of a tag and sorts by
		// tag.
		{`"wght" 400, "wdth" 50`, `"wdth" 50, "wght" 400`},
		{`"wght" 400, "wght" 700`, `"wght" 700`},
		{`"wght" -1.5, "XHGT" calc(2 * 3)`, `"XHGT" 6, "wght" -1.5`},
	},
}

var textPropertyInvalid = map[string][]string{
	"white-space-collapse": {
		"auto", "none", "collapse preserve", "preserve preserve-breaks",
		"delicious collapse", "5px",
	},
	"text-wrap-mode":  {"auto", "normal", "none", "balance", "pretty", "stable", "wrap nowrap"},
	"text-wrap-style": {"normal", "none", "wrap", "nowrap", "balance stable"},
	"text-justify":    {"normal", "auto none", "inter-character inter-word", "10px"},
	"text-indent": {
		"auto", "hanging", "each-line", "10", "10px hanging 20px",
		"hanging 20% hanging", "each-line each-line", "10px 20px",
	},
	"hyphenate-character": {
		"normal", "manual", "none", "auto auto", `"-" "="`, "1400", "U+1400",
	},
	"hyphenate-limit-chars": {
		"normal", "1 normal", "none", "1 none", "1.2", "1 1.2", "1 2 1.2",
		"1 2 3 4", "0", "-1", "1px",
	},
	"tab-size": {"-10px", "-20", "30%", "calc(40% + 50px)", "4 4", "auto"},
	"text-autospace": {
		"auto", "ideograph-alpha", "insert", "replace", "normal no-autospace", "none",
	},
	"text-spacing-trim": {
		"auto", "trim-both", "trim-all", "none", "allow-end", "trim-auto",
		"normal space-all",
	},
	"text-fit": {
		"larger", "smaller", "stretch per-line", "grow 150% consistent",
		"consistent 100%", "grow consistent 1.0", "grow -10%",
	},
	"font-language-override": {
		"TRK", `""`, `"    "`, `"abcde"`, `"ü"`, `normal "TRK"`, "none",
	},
	"font-variation-settings": {
		"wght 400", `"wgh" 400`, `"wghtx" 400`, `"wght"`, `"wght" 400px`,
		`"wght" 400 "wdth" 50`, `"wght" 400,`, "none", `"wgü" 1`,
	},
}

func TestTextPropertyValues(t *testing.T) {
	for property, values := range textPropertyValid {
		for _, v := range values {
			t.Run(property+": "+v[0], func(t *testing.T) {
				if got, _ := textPropertyStyle(t, property, v[0]).Get(property); got != v[1] {
					t.Errorf("computed %q, want %q", got, v[1])
				}
			})
		}
	}
}

func TestTextPropertyInvalidValues(t *testing.T) {
	for property, values := range textPropertyInvalid {
		sample := textPropertyCases[property]
		for _, v := range values {
			t.Run(property+": "+v, func(t *testing.T) {
				// The invalid declaration is dropped, so the valid one before
				// it stands.
				st := textPropertyStyle(t, property, sample.declared+"; "+property+": "+v)
				checkTextProperty(t, st, property, sample.want)
			})
		}
	}
}

// textPropertyCases gives each property its typed getter, what the getter
// returns for the initial value, and a non-initial declaration with what the
// getter returns for that.
var textPropertyCases = map[string]struct {
	get      func(*Style) any
	initial  any
	declared string
	want     any
}{
	"white-space-collapse": {
		get:      func(s *Style) any { return s.GetWhiteSpaceCollapse() },
		initial:  WhiteSpaceCollapseCollapse,
		declared: "preserve", want: WhiteSpaceCollapsePreserve,
	},
	"text-wrap-mode": {
		get:      func(s *Style) any { return s.GetTextWrapMode() },
		initial:  TextWrapModeWrap,
		declared: "nowrap", want: TextWrapModeNowrap,
	},
	"text-wrap-style": {
		get:      func(s *Style) any { return s.GetTextWrapStyle() },
		initial:  TextWrapStyleAuto,
		declared: "balance", want: TextWrapStyleBalance,
	},
	"text-justify": {
		get:      func(s *Style) any { return s.GetTextJustify() },
		initial:  TextJustifyAuto,
		declared: "inter-character", want: TextJustifyInterCharacter,
	},
	"text-indent": {
		get: func(s *Style) any {
			v, percent := s.GetTextIndent()
			return fmt.Sprint(v, percent, s.GetTextIndentFlags())
		},
		initial:  "0 false 0",
		declared: "20% hanging each-line", want: fmt.Sprint(0.2, true, TextIndentHanging|TextIndentEachLine),
	},
	"hyphenate-character": {
		get: func(s *Style) any {
			v, ok := s.GetHyphenationString()
			return fmt.Sprintf("%q %v", v, ok)
		},
		initial:  `"" false`,
		declared: `"="`, want: `"=" true`,
	},
	"hyphenate-limit-chars": {
		get: func(s *Style) any {
			v := s.GetHyphenateLimitChars()
			return [3]int{v.MinWordChars(), v.MinBeforeChars(), v.MinAfterChars()}
		},
		initial:  [3]int{},
		declared: "6 auto 3", want: [3]int{6, 0, 3},
	},
	"tab-size": {
		get: func(s *Style) any {
			v, isLength := s.GetTabSize()
			return fmt.Sprint(v, isLength)
		},
		initial:  "8 false",
		declared: "1em", want: "40 true",
	},
	"text-autospace": {
		get:      func(s *Style) any { return s.GetTextAutospace() },
		initial:  TextAutospaceNoAutospace,
		declared: "normal", want: TextAutospaceNormal,
	},
	"text-spacing-trim": {
		get:      func(s *Style) any { return s.GetTextSpacingTrim() },
		initial:  TextSpacingTrimNormal,
		declared: "trim-start", want: TextSpacingTrimTrimStart,
	},
	"text-fit": {
		get: func(s *Style) any {
			v := s.GetTextFit()
			limit, ok := v.ScaleFactorLimit()
			return fmt.Sprint(v.Type(), " ", v.Target(), " ", limit, " ", ok)
		},
		initial:  "none consistent 0 false",
		declared: "shrink per-line 50%", want: "shrink per-line 0.5 true",
	},
	"font-language-override": {
		get:      func(s *Style) any { return s.GetFontLanguageOverride() },
		initial:  "",
		declared: `"TRK"`, want: "TRK",
	},
	"font-variation-settings": {
		get:      func(s *Style) any { return s.GetFontVariationSettings() },
		initial:  []FontVariationAxis(nil),
		declared: `"wght" 700, "wdth" 50`, want: []FontVariationAxis{
			{Tag: "wdth", Value: 50}, {Tag: "wght", Value: 700}},
	},
}

func checkTextProperty(t *testing.T, s *Style, property string, want any) {
	t.Helper()
	if got := textPropertyCases[property].get(s); !reflect.DeepEqual(got, want) {
		t.Errorf("%s getter = %#v, want %#v", property, got, want)
	}
}

// Every property here is inherited, has its initial value without a
// declaration, and takes the CSS-wide keywords.
func TestTextPropertyInheritance(t *testing.T) {
	for property, sample := range textPropertyCases {
		t.Run(property, func(t *testing.T) {
			if !inheritableProperties[property] {
				t.Errorf("%s is not inherited", property)
			}
			if !isSupportedCSSProperty(property) {
				t.Errorf("%s is not a supported property", property)
			}
			styles := cascadeHTML(t, fmt.Sprintf(`<div id="bare">x</div>
				<div id="parent" style='font-size: 40px; %[1]s: %[2]s'>
				<p id="plain">x</p>
				<p id="initial" style="%[1]s: initial">x</p>
				<p id="unset" style="%[1]s: unset">x</p>
				<p id="inherit" style="%[1]s: inherit">x</p>
				<p id="revert" style="%[1]s: revert">x</p></div>`, property, sample.declared), nil)
			checkTextProperty(t, styleByID(t, styles, "bare"), property, sample.initial)
			checkTextProperty(t, styleByID(t, styles, "initial"), property, sample.initial)
			for _, id := range []string{"parent", "plain", "unset", "inherit", "revert"} {
				t.Run(id, func(t *testing.T) {
					checkTextProperty(t, styleByID(t, styles, id), property, sample.want)
				})
			}
		})
	}
}

// A value from var() is parsed at computed-value time: white space round it is
// no part of it, and one that does not parse is unset, which inherits.
func TestTextPropertiesFromVar(t *testing.T) {
	for property, sample := range textPropertyCases {
		t.Run(property, func(t *testing.T) {
			styles := cascadeHTML(t, fmt.Sprintf(`<div style='font-size: 40px; %[1]s: %[2]s'>
				<p id="bad" style="--v: bogus bogus; %[1]s: var(--v)">x</p>
				<p id="empty" style="--v:; %[1]s: var(--v)">x</p>
				<p id="missing" style="%[1]s: var(--nope)">x</p></div>
				<div id="good" style='font-size: 40px; --v:   %[2]s  ; %[1]s: var(--v)'>x</div>`,
				property, sample.declared), nil)
			for _, id := range []string{"good", "bad", "empty", "missing"} {
				t.Run(id, func(t *testing.T) {
					checkTextProperty(t, styleByID(t, styles, id), property, sample.want)
				})
			}
		})
	}
}

// ResolveTextIndent and ResolveTextIndentIntrinsic answer for the first
// formatted line, the only one the layout engine indents: hanging leaves it
// alone, each-line does not (ShouldApplyTextIndent, core/layout/inline/
// line_breaker.cc:45-55 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :46-56 @
// feb46ee808abee961e9321277b70b55697d3f8ad). ResolveTextIndentLength is the
// length, for the lines that do take it.
func TestTextIndentBesideKeywords(t *testing.T) {
	type resolved struct{ length, intrinsicLength, firstLine, intrinsic float64 }
	for declared, want := range map[string]resolved{
		"1em":                     {40, 40, 40, 40},
		"1em each-line":           {40, 40, 40, 40},
		"20% each-line":           {40, 0, 40, 0},
		"3ch hanging":             {60, 60, 0, 0},
		"each-line 1em hanging":   {40, 40, 0, 0},
		"calc(20% + 1em) hanging": {80, 40, 0, 0},
	} {
		t.Run(declared, func(t *testing.T) {
			s := textPropertyStyle(t, "text-indent", declared)
			got := resolved{
				s.ResolveTextIndentLength(200, false),
				s.ResolveTextIndentLength(0, true),
				s.ResolveTextIndent(200),
				s.ResolveTextIndentIntrinsic(),
			}
			if got != want {
				t.Errorf("resolved = %+v, want %+v", got, want)
			}
		})
	}
}

// A declared value with sibling-index() serializes in the property's order.
func TestTextIndentWithSiblingIndexIsDeclaredInOrder(t *testing.T) {
	const declared = "hanging calc(sibling-index() * 10px)"
	want := "calc(sibling-index() * 10px) hanging"
	if got, _ := parseDeclaredLonghand("text-indent", declared); got != want {
		t.Errorf("text-indent: %s is declared as %q, want %q", declared, got, want)
	}
}

// An env() or a tree-counting function is valid wherever the value it stands
// for is, so the declaration is checked with what it gives and is kept. A
// value they cannot make valid is still dropped, leaving the inherited one.
func TestTextPropertiesWithSubstitutedFunctions(t *testing.T) {
	for declared, want := range map[string]struct{ property, computed string }{
		"text-indent: env(x, 10px)":                         {"text-indent", "10px"},
		"tab-size: env(x, 4)":                               {"tab-size", "4"},
		"white-space: env(x, pre)":                          {"white-space", "pre"},
		"text-wrap: env(x, balance)":                        {"text-wrap-style", "balance"},
		"--v: 6; tab-size: env(x, var(--v))":                {"tab-size", "6"},
		"tab-size: env(x, bogus)":                           {"tab-size", "3"},
		"text-indent: calc(sibling-index() * 10px)":         {"text-indent", "20px"},
		"text-indent: calc(sibling-index() * 10px) hanging": {"text-indent", "20px hanging"},
		"tab-size: sibling-count()":                         {"tab-size", "2"},
		// The computed value is in the property's order, not the
		// declared one.
		"text-indent: hanging calc(sibling-index() * 10px)":                {"text-indent", "20px hanging"},
		"text-indent: each-line calc(sibling-index() * 1px) hanging":       {"text-indent", "2px hanging each-line"},
		"--i: hanging calc(sibling-index() * 10px); text-indent: var(--i)": {"text-indent", "20px hanging"},
		"--w: 5px; text-indent: calc(var(--w) * sibling-index())":          {"text-indent", "10px"},
		"text-indent: sibling-index()":                                     {"text-indent", "7px"},
		"text-indent: calc(sibling-index() * 10px) bogus":                  {"text-indent", "7px"},
		// Only a tree-counting function itself defers to the integer.
		"text-indent: calc(sibling-inedx() * 10px)": {"text-indent", "7px"},
		"text-indent: url('sibling-a.png')":         {"text-indent", "7px"},
	} {
		t.Run(declared, func(t *testing.T) {
			styles := cascadeHTML(t, fmt.Sprintf(
				`<div style="text-indent: 7px; tab-size: 3"><p></p><p id="t" style="%s">x</p></div>`, declared), nil)
			s := styleByID(t, styles, "t")
			if got, _ := s.Get(want.property); got != want.computed {
				t.Errorf("%s = %q, want %q", want.property, got, want.computed)
			}
		})
	}
}
