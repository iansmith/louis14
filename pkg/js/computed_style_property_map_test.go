package js

import "testing"

// Element.computedStyleMap() as Chrome 159 has it (core/css/cssom/
// computed_style_property_map.cc:24-134 and
// style_property_map_read_only_main_thread.cc:80-161 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the interface objects, the
// property names each method takes and the errors for the others, the order
// and the kind of the iterators, CSSKeywordValue, and what the map holds
// after the style, the display or the document of its element changed.
func TestComputedStyleMap(t *testing.T) { runChrome159Scenario(t, "computed_style_map") }

// The values of computedStyleMap(): for each property how many there are,
// the interface of each and its text (StyleValueFactory::
// CssValueToStyleValueVector, core/css/cssom/style_value_factory.cc:451 and
// CreateStyleValueWithPropertyInternal, :77 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestComputedStyleMapValues(t *testing.T) {
	runChrome159Scenario(t, "computed_style_map_values", missingStyleValues...)
}

// missingStyleValues replaces the interfaces louis14 does not have: such a
// value is a CSSStyleValue with the same text.
var missingStyleValues = []string{
	"CSSUnitValue(", "CSSStyleValue(",
	"CSSMathMax(", "CSSStyleValue(",
	"CSSMathMin(", "CSSStyleValue(",
	"CSSMathSum(", "CSSStyleValue(",
	"CSSPositionValue(", "CSSStyleValue(",
	"CSSTransformValue(", "CSSStyleValue(",
	"CSSUnparsedValue(", "CSSStyleValue(",
}

// The names Chrome 159 has a property, an alias or a descriptor for.
func TestComputedStyleMapNames(t *testing.T) { runChrome159Scenario(t, "computed_style_map_names") }

// A property declared under an alias has its value under both names, in
// getComputedStyle and in the map.
func TestComputedStyleAliases(t *testing.T) { runChrome159Scenario(t, "computed_style_aliases") }

// The computed values computedStyleMap() and getComputedStyle give for a
// declared one: lengths, colours, background-position, background-repeat,
// keywords and image-set(). The URL of a string in image-set() stays as
// declared, package css resolves only that of a url(), and so do a
// background-position with a min() that depends on the percentage and an
// infinite percentage.
func TestComputedStyleComputedValues(t *testing.T) {
	missing := append([]string{
		`url("BASE/a.png") 2dppx type`, `url("a.png") 2dppx type`,
		"(min(10%, 5px) 0px)", "(min(10%, 5px) 0)",
		"3.40282e+38%", "calc(infinity * 1%)",
	}, missingStyleValues...)
	runChrome159Scenario(t, "computed_style_computed_values", missing...)
}
