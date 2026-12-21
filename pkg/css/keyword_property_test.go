package css

import "testing"

// TestKeywordPropertyValues checks keyword properties drop a value outside
// their keyword list, as CSSParserFastPaths::IsValidKeywordPropertyAndValue
// does (core/css/parser/css_parser_fast_paths.cc:1142; caret-shape at
// :1191-1194, vector-effect at :1449-1451 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so an earlier
// valid declaration stays (LOU-906).
func TestKeywordPropertyValues(t *testing.T) {
	for _, tt := range []struct{ decl, prop, want string }{
		{"caret-shape: block", "caret-shape", "block"},
		{"caret-shape: BAR", "caret-shape", "bar"},
		{"caret-shape: underscore", "caret-shape", "underscore"},
		{"caret-shape: auto", "caret-shape", "auto"},
		{"caret-shape: block; caret-shape: foo", "caret-shape", "block"},
		{"caret-shape: block; caret-shape: 10px", "caret-shape", "block"},
		{"caret-shape: block; caret-shape: bar block", "caret-shape", "block"},
		{"caret-shape: block; caret-shape: inherit", "caret-shape", "inherit"},
		{"caret-shape: block; caret-shape: var(--s)", "caret-shape", "var(--s)"},
		{"vector-effect: NON-SCALING-STROKE", "vector-effect", "non-scaling-stroke"},
		{"vector-effect: none", "vector-effect", "none"},
		{"vector-effect: non-scaling-stroke; vector-effect: non-scaling-size", "vector-effect", "non-scaling-stroke"},
	} {
		if got := parseDeclarations(tt.decl).Declarations[tt.prop]; got != tt.want {
			t.Errorf("%s: %s = %q, want %q", tt.decl, tt.prop, got, tt.want)
		}
	}
}

// @supports checks a keyword property's value as the parser does: a
// declaration the parser drops is not supported (CSSParserImpl::
// ConsumeSupportsDeclaration, core/css/parser/css_parser_impl.cc:623 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestKeywordPropertyValues_Supports(t *testing.T) {
	for _, tt := range []struct {
		property, value string
		want            bool
	}{
		{"vector-effect", "non-scaling-stroke", true},
		{"vector-effect", "NONE", true},
		{"Vector-Effect", "none", true},
		{"vector-effect", "inherit", true},
		{"vector-effect", "non-scaling-size", false},
		{"vector-effect", "none none", false},
	} {
		if got := isSupportedDeclaration(tt.property, tt.value); got != tt.want {
			t.Errorf("@supports (%s: %s) = %v, want %v", tt.property, tt.value, got, tt.want)
		}
	}
}

// GetTextAnchor is the computed text-anchor, start when the property is
// not set (css_properties.json5:6162-6171 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestGetTextAnchor(t *testing.T) {
	for decl, want := range map[string]ETextAnchor{
		"":                                      TextAnchorStart,
		"text-anchor: start":                    TextAnchorStart,
		"text-anchor: MIDDLE":                   TextAnchorMiddle,
		"text-anchor: end":                      TextAnchorEnd,
		"text-anchor: end; text-anchor: center": TextAnchorEnd,
	} {
		if got := ParseInlineStyle(decl, nil).GetTextAnchor(); got != want {
			t.Errorf("%q: GetTextAnchor() = %v, want %v", decl, got, want)
		}
	}
}
