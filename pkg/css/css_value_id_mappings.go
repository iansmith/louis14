package css

import "strings"

// legacyKeywordComputedValues are the keywords whose computed value is
// another keyword, by property: the SVG 1.1 writing-mode keywords and the
// prefixed unicode-bidi ones (CssValueIDToPlatformEnum<WritingMode> and
// <UnicodeBidi>, core/css/css_value_id_mappings.h:123-138 and :29-41 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var legacyKeywordComputedValues = map[string]map[string]string{
	"writing-mode": {
		"lr": "horizontal-tb", "lr-tb": "horizontal-tb", "rl": "horizontal-tb", "rl-tb": "horizontal-tb",
		"tb": "vertical-rl", "tb-rl": "vertical-rl",
	},
	"unicode-bidi": {
		"-webkit-isolate": "isolate", "-webkit-isolate-override": "isolate-override", "-webkit-plaintext": "plaintext",
	},
}

// computeLegacyKeywords replaces each cascaded keyword of
// legacyKeywordComputedValues in s with its computed value. The keyword is
// read after var() substitution, which does not lower-case it.
func computeLegacyKeywords(s *Style) {
	for property, computed := range legacyKeywordComputedValues {
		value, _ := s.Get(property)
		if kw, ok := computed[asciiToLower(strings.Trim(value, cssWhitespace))]; ok {
			s.Properties[property] = kw
		}
	}
}
