package css

import "testing"

// TestScrollbarGutter_InvalidDeclarationIsDropped pins that a
// scrollbar-gutter declaration is validated when it is parsed:
// `auto | stable && both-edges?` (ScrollbarGutter::ParseSingleValue,
// core/css/properties/longhands/longhands_custom.cc:8938-8977 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An invalid declaration is
// dropped, so an earlier valid one in the block still applies; reading the
// invalid value as auto would turn the gutter off instead.
func TestScrollbarGutter_InvalidDeclarationIsDropped(t *testing.T) {
	const bothEdges = ScrollbarGutterStable | ScrollbarGutterBothEdges
	for _, tc := range []struct {
		name, decls string
		want        ScrollbarGutter
	}{
		{"auto", "scrollbar-gutter: auto", ScrollbarGutterAuto},
		{"stable", "scrollbar-gutter: stable", ScrollbarGutterStable},
		{"stable both-edges", "scrollbar-gutter: stable both-edges", bothEdges},
		{"both-edges stable", "scrollbar-gutter: both-edges stable", bothEdges},
		{"keywords are ASCII case-insensitive", "scrollbar-gutter: STABLE Both-Edges", bothEdges},
		{"a later valid declaration wins", "scrollbar-gutter: stable both-edges; scrollbar-gutter: stable", ScrollbarGutterStable},
		{"a later auto wins", "scrollbar-gutter: stable; scrollbar-gutter: auto", ScrollbarGutterAuto},
		{"an unknown keyword after stable", "scrollbar-gutter: stable; scrollbar-gutter: stable force", ScrollbarGutterStable},
		{"both-edges alone", "scrollbar-gutter: stable; scrollbar-gutter: both-edges", ScrollbarGutterStable},
		{"stable twice", "scrollbar-gutter: stable both-edges; scrollbar-gutter: stable stable", bothEdges},
		{"both-edges twice", "scrollbar-gutter: stable; scrollbar-gutter: stable both-edges both-edges", ScrollbarGutterStable},
		{"auto with stable", "scrollbar-gutter: stable; scrollbar-gutter: auto stable", ScrollbarGutterStable},
		{"a length", "scrollbar-gutter: stable both-edges; scrollbar-gutter: 10px", bothEdges},
		{"an invalid declaration alone leaves the initial value", "scrollbar-gutter: both-edges", ScrollbarGutterAuto},
		{"inherit is kept for the cascade", "scrollbar-gutter: stable; scrollbar-gutter: inherit", ScrollbarGutterAuto},
	} {
		t.Run(tc.name, func(t *testing.T) {
			style := ParseInlineStyle(tc.decls, nil)
			if got := style.ScrollbarGutter(); got != tc.want {
				v, _ := style.Get("scrollbar-gutter")
				t.Errorf("%q: ScrollbarGutter() = %#x (declared %q), want %#x", tc.decls, got, v, tc.want)
			}
		})
	}
}
