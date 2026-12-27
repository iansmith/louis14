package css

import (
	"cmp"
	"strings"
	"testing"
)

// sizingLonghands are the longhands of ConsumeWidthOrHeight and
// ConsumeMaxWidthOrHeight (core/css/properties/css_parsing_utils.cc:8898 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var sizingLonghands = strings.Fields(`width height min-width min-height max-width max-height
	inline-size block-size min-inline-size min-block-size max-inline-size max-block-size`)

// A sizing longhand takes the keywords of ValidWidthOrHeightKeyword
// (css_parsing_utils.cc:8273 @ feb46ee808abee961e9321277b70b55697d3f8ad) and
// no other, nor fit-content() with an argument: such a declaration is dropped
// and an earlier one stays. The specified and the computed values are Chrome
// 159's.
func TestSizingKeywords(t *testing.T) {
	for _, tc := range []struct{ value, specified, computed string }{
		{"stretch", "stretch", "stretch"},
		{"STRETCH", "stretch", "stretch"},
		{"fit-content", "fit-content", "fit-content"},
		{"min-content", "min-content", "min-content"},
		{"max-content", "max-content", "max-content"},
		{"-webkit-fill-available", "-webkit-fill-available", "stretch"},
		{"-webkit-fit-content", "-webkit-fit-content", "fit-content"},
		{"-webkit-min-content", "-webkit-min-content", "min-content"},
		{"-webkit-max-content", "-webkit-max-content", "max-content"},
		{"100%", "100%", "100%"},
		{"calc(10% + 2px)", "calc(10% + 2px)", "calc(10% + 2px)"},
		{"-moz-available", "", "33px"},
		{"-moz-fit-content", "", "33px"},
		{"-moz-min-content", "", "33px"},
		{"-moz-max-content", "", "33px"},
		{"-webkit-stretch", "", "33px"},
		{"intrinsic", "", "33px"},
		{"min-intrinsic", "", "33px"},
		{"content", "", "33px"},
		{"foo", "", "33px"},
		{"stretch stretch", "", "33px"},
		{"-5px", "", "33px"},
		{"fit-content(50px)", "", "33px"},
		{"fit-content(50%)", "", "33px"},
		{"fit-content(0.2px)", "", "33px"},
		{"fit-content(66.67%)", "", "33px"},
		{"fit-content(calc(10% + 0.2px))", "", "33px"},
		{"fit-content(calc(10% + 2ch))", "", "33px"},
		{"fit-content(max(50%, 2ch))", "", "33px"},
	} {
		for _, property := range sizingLonghands {
			checkSizingValue(t, property, tc.value, tc.specified, tc.computed)
		}
	}
	for _, property := range sizingLonghands {
		auto, none := "auto", ""
		if strings.HasPrefix(property, "max-") {
			auto, none = "", "none"
		}
		for value, specified := range map[string]string{"auto": auto, "none": none} {
			checkSizingValue(t, property, value, specified, cmp.Or(specified, "33px"))
		}
	}
}

// flex-basis has its own list, without the prefixed keywords
// (FlexBasis::ParseSingleValue, core/css/properties/longhands/
// longhands_custom.cc:4386-4404 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestFlexBasisKeywords(t *testing.T) {
	for _, value := range strings.Fields("auto content min-content max-content fit-content stretch 50%") {
		checkSizingValue(t, "flex-basis", value, value, value)
	}
	for _, value := range strings.Fields(`-webkit-fill-available -webkit-fit-content -webkit-min-content -webkit-max-content
		-moz-available -moz-fit-content -webkit-stretch none foo fit-content(50px) -5px`) {
		checkSizingValue(t, "flex-basis", value, "", "33px")
		// flex: none is the shorthand's own keyword.
		if parsed := parseDeclarations("flex: " + value); value != "none" && len(parsed.Order) != 0 {
			t.Errorf("flex: %s declares %v, want nothing", value, parsed.Declarations)
		}
	}
	if got := styleOfSoleDiv(t, `<div style="flex: stretch"></div>`).Properties["flex-basis"]; got != "stretch" {
		t.Errorf("flex: stretch has flex-basis %q, want stretch", got)
	}
}

// checkSizingValue checks the text of property set to value, "" for an invalid
// one, and what property computes to when 33px was declared before it.
func checkSizingValue(t *testing.T, property, value, specified, computed string) {
	t.Helper()
	if got, ok := SpecifiedValue(property, value); got != specified || ok != (specified != "") {
		t.Errorf("%s: %s is specified as %q, %v, want %q", property, value, got, ok, specified)
	}
	if got := evaluateSupportsCondition("("+property+": "+value+")", nil); got != (specified != "") {
		t.Errorf("@supports (%s: %s) is %v", property, value, got)
	}
	style := styleOfSoleDiv(t, `<div style="`+property+`: 33px; `+property+`: `+value+`"></div>`)
	if got := style.Properties[cmp.Or(style.PhysicalLonghand(property), property)]; got != computed {
		t.Errorf("%s: 33px; %s: %s computes to %q, want %q", property, property, value, got, computed)
	}
}

// What a var() gives is parsed as a declared value is, and an invalid one
// unsets the property: the earlier declaration has lost to it by then.
func TestSizingKeywordThroughVar(t *testing.T) {
	for value, want := range map[string]string{
		"stretch":                "stretch",
		"-webkit-fill-available": "stretch",
		"-moz-available":         "",
		"fit-content(50px)":      "",
	} {
		for _, property := range []string{"width", "max-height", "min-inline-size"} {
			style := styleOfSoleDiv(t, `<div style="--v: `+value+`; `+property+`: 33px; `+property+`: var(--v)"></div>`)
			if got := style.Properties[cmp.Or(style.PhysicalLonghand(property), property)]; got != want {
				t.Errorf("%s: var(--v) with %s computes to %q, want %q", property, value, got, want)
			}
		}
	}
}

// A keyframe's value is computed like a declared one.
func TestSizingKeywordInKeyframe(t *testing.T) {
	for value, want := range map[string]string{"-webkit-fill-available": "stretch", "stretch": "stretch", "-moz-available": "33px"} {
		style := styleOfSoleDiv(t, `<style>@keyframes k { from, to { width: `+value+` } }
			div { width: 33px; animation: k 10s -5s linear }</style><div></div>`)
		if got := style.Properties["width"]; got != want {
			t.Errorf("a keyframe with width: %s gives %q, want %q", value, got, want)
		}
	}
}

// fit-content() with an argument stays a track size.
func TestFitContentFunctionIsATrackSize(t *testing.T) {
	for _, property := range []string{"grid-template-columns", "grid-template-rows", "grid-auto-columns", "grid-auto-rows"} {
		if got, ok := SpecifiedValue(property, "fit-content(50px)"); !ok || got != "fit-content(50px)" {
			t.Errorf("%s: fit-content(50px) is specified as %q, %v", property, got, ok)
		}
	}
}
