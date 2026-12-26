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
// feb46ee808abee961e9321277b70b55697d3f8ad). louis14 has none of the three
// interfaces named here: such a value is a CSSStyleValue with the same text.
func TestComputedStyleMapValues(t *testing.T) {
	runChrome159Scenario(t, "computed_style_map_values",
		"CSSUnitValue(", "CSSStyleValue(",
		"CSSPositionValue(", "CSSStyleValue(",
		"CSSTransformValue(", "CSSStyleValue(")
}

// The names Chrome 159 has a property, an alias or a descriptor for.
func TestComputedStyleMapNames(t *testing.T) { runChrome159Scenario(t, "computed_style_map_names") }

// A property declared under an alias has its value under both names, in
// getComputedStyle and in the map.
func TestComputedStyleAliases(t *testing.T) { runChrome159Scenario(t, "computed_style_aliases") }
