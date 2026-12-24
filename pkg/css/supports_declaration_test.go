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
		{"background-color", "myenv(test)", false},
		{"background-image", "ENV(x)", true},
		{"position", "env(x)", true},
		// Colors the declaration parser keeps unchecked.
		{"outline-color", "rainbow", false},
		{"outline-color", "green", true},
		{"outline-color", "-webkit-focus-ring-color", true},
		{"Text-Decoration-Color", "rainbow", false},
		{"text-decoration-color", "currentcolor", true},
		{"text-emphasis-color", "rainbow", false},
		{"accent-color", "rainbow", false},
		{"accent-color", "auto", true},
		{"accent-color", "green", true},
		// A shorthand none of whose longhands parse is unsupported.
		{"border-color", "rainbow", false},
		{"border-color", "green red", true},
		// Other values the declaration parser drops.
		{"background-image", "rainbow", false},
		{"background-image", "linear-gradient(red, blue)", true},
		{"column-count", "-1", false},
		{"column-count", "2", true},
		// A shorthand whose value is only initial values is still kept.
		{"columns", "auto", true},
		{"columns", "auto auto", true},
		{"columns", "2", true},
		{"columns", "normal", false},
		{"width", "10px", true},
		{"margin", "0", true},
		{"font-variant-emoji", "emoji", true},
	} {
		if got := isSupportedDeclaration(tt.property, tt.value); got != tt.want {
			t.Errorf("@supports (%s: %s) = %v, want %v", tt.property, tt.value, got, tt.want)
		}
	}
}

// The declaration parser keeps a CSS-wide keyword for every property
// @supports knows; one it kept nothing for would never be supported.
func TestSupportsDeclaration_ParserKeepsEveryKnownProperty(t *testing.T) {
	for property := range supportedCSSProperties {
		if len(parseDeclarations(property+":inherit").Declarations) == 0 {
			t.Errorf("parseDeclarations(%s: inherit) kept nothing", property)
		}
	}
}

// columns sets both longhands, an omitted one to its initial value auto
// (Columns::ParseShorthand, core/css/properties/shorthands/
// shorthands_custom.cc:1941-1994 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestColumnsShorthand_SetsBothLonghands(t *testing.T) {
	for _, tt := range []struct{ value, width, count string }{
		{"auto", "auto", "auto"},
		{"auto auto", "auto", "auto"},
		{"2", "auto", "2"},
		{"10em", "10em", "auto"},
		{"10em 2", "10em", "2"},
		{"auto 3 / 100px", "auto", "3"},
	} {
		d := parseDeclarations("columns:" + tt.value).Declarations
		if d["column-width"] != tt.width || d["column-count"] != tt.count {
			t.Errorf("columns: %s = width %q count %q, want %q %q", tt.value, d["column-width"], d["column-count"], tt.width, tt.count)
		}
	}
}
