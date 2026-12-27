package js

import "louis14/pkg/css"

// The computed values of the scroll snap properties (ScrollSnapType,
// ScrollSnapAlign, ScrollMarginTop, ScrollPaddingTop and their siblings'
// CSSValueFromComputedStyleInternal, core/css/properties/longhands/
// longhands_custom.cc:9218-9440, and ComputedStyleUtils::ValuesForSidesShorthand
// and ValuesForInlineBlockShorthand for the shorthands @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func init() {
	cssValueFromComputedStyle["scroll-snap-type"] = initialCSSValue("scroll-snap-type", "none")
	cssValueFromComputedStyle["scroll-snap-align"] = initialCSSValue("scroll-snap-align", "none")
	cssValueFromComputedStyle["scroll-snap-stop"] = initialCSSValue("scroll-snap-stop", "normal")
	for _, family := range []struct {
		property, initial string
		valueRange        css.CSSPrimitiveValueRange
	}{
		{"scroll-margin", "0px", css.ValueRangeAll},
		{"scroll-padding", "auto", css.ValueRangeNonNegative},
	} {
		for _, side := range []string{"-top", "-right", "-bottom", "-left"} {
			property := family.property + side
			cssValueFromComputedStyle[property] = lengthPercentageCSSValue(property, family.initial, family.valueRange)
		}
		for _, side := range []string{"-block-start", "-block-end", "-inline-start", "-inline-end"} {
			property := family.property + side
			cssValueFromComputedStyle[property] = func(s *css.Style) string {
				return computedCSSValue(s, s.PhysicalLonghand(property))
			}
		}
		for _, sides := range []string{"", "-block", "-inline"} {
			property := family.property + sides
			cssValueFromComputedStyle[property] = func(s *css.Style) string {
				return css.SerializeShorthand(property, func(longhand string) string { return computedCSSValue(s, longhand) })
			}
		}
	}
}
