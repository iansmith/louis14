package css

import "testing"

// @supports runs the declaration parser on its declaration and is true only
// when the parser keeps a property (CSSParserImpl::ConsumeSupportsDeclaration,
// core/css/parser/css_parser_impl.cc:623-635 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). WPT css-supports-005/009/010/016
// need `(color: rainbow)` unsupported.
func TestSupportsDeclaration_ValueIsParsed(t *testing.T) {
	for _, tt := range []struct {
		property, value string
		want            bool
	}{
		{"color", "rainbow", false},
		{"color", "green", true},
		{"COLOR", "Green", true},
		{"color", "currentcolor", true},
		{"color", "CanvasText", true},
		{"color", "rgb(0 128 0 / 50%)", true},
		{"color", "color-mix(in srgb, red, blue)", true},
		{"color", "light-dark(green, red)", true},
		{"color", "inherit", true},
		{"color", "revert-layer", true},
		{"color", "var(--c)", true},
		{"color", "green green", false},
		{"background-color", "rainbow", false},
		{"background-color", "transparent", true},
		{"background-color", "env(test)", true},
		{"position", "sticky", true},
		{"position", "bogus", false},
		{"border-top-color", "rainbow", false},
		{"border-left-color", "var(--c, rainbow)", true},
		// A shorthand is supported when its longhands parse.
		{"border-color", "rainbow", false},
		{"border-color", "green red", true},
		{"background-image", "rainbow", false},
		{"background-image", "linear-gradient(red, blue)", true},
		{"column-count", "-1", false},
		{"column-count", "2", true},
		{"width", "10px", true},
		{"margin", "0", true},
	} {
		if got := isSupportedDeclaration(tt.property, tt.value); got != tt.want {
			t.Errorf("@supports (%s: %s) = %v, want %v", tt.property, tt.value, got, tt.want)
		}
	}
}

// Every property @supports knows takes a CSS-wide keyword: the declaration
// parser must keep it, or @supports would call a supported property
// unsupported.
func TestSupportsDeclaration_EveryKnownPropertyTakesInherit(t *testing.T) {
	for property := range supportedCSSProperties {
		if !isSupportedDeclaration(property, "inherit") {
			t.Errorf("@supports (%s: inherit) = false, want true", property)
		}
	}
}
