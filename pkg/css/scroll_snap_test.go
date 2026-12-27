package css

import "testing"

// The declaration parser drops what the scroll snap properties do not take,
// in a style sheet as in @supports, so an earlier valid declaration stays
// (ScrollSnapType, ScrollSnapAlign and ScrollMarginTop::ParseSingleValue,
// core/css/properties/longhands/longhands_custom.cc:9399, :9358 and :9305;
// css_parsing_utils::ConsumeScrollPadding, css_parsing_utils.cc:8926 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestScrollSnapDeclarations(t *testing.T) {
	for _, tt := range []struct{ decl, prop, want string }{
		{"scroll-snap-type: x mandatory; scroll-snap-type: mandatory", "scroll-snap-type", "x mandatory"},
		{"scroll-snap-type: x; scroll-snap-type: both", "scroll-snap-type", "both"},
		{"scroll-snap-align: start end; scroll-snap-align: left", "scroll-snap-align", "start end"},
		{"scroll-snap-stop: always; scroll-snap-stop: before", "scroll-snap-stop", "always"},
		{"scroll-padding-left: 5%; scroll-padding-left: -5%", "scroll-padding-left", "5%"},
		{"scroll-margin-left: -5px; scroll-margin-left: 5%", "scroll-margin-left", "-5px"},
		{"scroll-margin: 5px 6px; scroll-margin: 5px auto", "scroll-margin-left", "6px"},
		{"scroll-padding: 5px auto; scroll-padding: 1px 2px 3px 4px 5px", "scroll-padding-left", "auto"},
	} {
		if got := parseDeclarations(tt.decl).Declarations[tt.prop]; got != tt.want {
			t.Errorf("%s: %s = %q, want %q", tt.decl, tt.prop, got, tt.want)
		}
	}
	for _, tt := range []struct {
		property, value string
		want            bool
	}{
		{"scroll-snap-type", "inline proximity", true},
		{"scroll-snap-type", "none mandatory", false},
		{"scroll-snap-align", "none center", true},
		{"scroll-snap-align", "start start start", false},
		{"scroll-snap-stop", "always", true},
		{"scroll-snap-stop", "none", false},
		{"scroll-margin-block", "1px -2em", true},
		{"scroll-margin-block", "1px 2px 3px", false},
		{"scroll-padding-inline", "auto 5%", true},
		{"scroll-padding-inline", "-1px", false},
	} {
		if got := isSupportedDeclaration(tt.property, tt.value); got != tt.want {
			t.Errorf("@supports (%s: %s) = %v, want %v", tt.property, tt.value, got, tt.want)
		}
	}
}
