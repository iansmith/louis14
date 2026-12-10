package css

import "testing"

// evalMediaQueryText is the value the media query list text has in a
// viewport of the given size: the one query's value, or true for the empty
// list. A list of several queries fails the test.
func evalMediaQueryText(t *testing.T, text string, viewportWidth, viewportHeight float64) KleeneValue {
	t.Helper()
	queries := ParseMediaQuerySet(text).QueryVector()
	switch len(queries) {
	case 0:
		return KleeneTrue
	case 1:
		return NewMediaQueryEvaluator(NewMediaValues(viewportWidth, viewportHeight)).EvalQuery(queries[0])
	}
	t.Fatalf("%q is %d media queries, want one", text, len(queries))
	return KleeneUnknown
}

// TestParseMediaQuerySet is the parser's accept / reject table: each input
// with the serialization of what MediaQueryParser::ParseMediaQuerySet makes
// of it (media_query_parser.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An invalid query serializes
// as "not all"; a block that is no media feature is kept as
// <general-enclosed> and serializes as it was written.
func TestParseMediaQuerySet(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		// Lists.
		{"", ""},
		{"   ", ""},
		{"all", "all"},
		{"screen", "screen"},
		{"SCREEN", "screen"},
		{"screen, print", "screen, print"},
		{"screen,print,", "screen, print, not all"},
		{",", "not all, not all"},
		{"screen junk, print", "not all, print"},
		{"(color) junk, print", "not all, print"},
		{"screen and (color), not print", "screen and (color), not print"},
		{"a (b, c) d, screen", "not all, screen"},

		// Restrictors and types.
		{"not screen", "not screen"},
		{"only screen", "only screen"},
		{"ONLY screen AND (COLOR)", "only screen and (color)"},
		{"not all and (color)", "not all and (color)"},
		{"unknown", "unknown"},
		{"not", "not all"},
		{"only", "not all"},
		{"and", "not all"},
		{"or", "not all"},
		{"layer", "not all"},
		{"not and", "not all"},
		{"only (color)", "not all"},
		{"screen and", "not all"},
		{"screen and screen", "not all"},
		{"screen (color)", "not all"},
		{"screen or (color)", "not all"},
		{"screen and (color) or (color)", "not all"},
		{"screen and not (color)", "screen and not (color)"},
		{"screen and ((color) or (monochrome))", "screen and ((color) or (monochrome))"},
		{"all and (color)", "(color)"},

		// Conditions.
		{"(color)", "(color)"},
		{"not (color)", "not (color)"},
		{"(color) and (width)", "(color) and (width)"},
		{"(color) and (width) and (height)", "(color) and (width) and (height)"},
		{"(color) or (width) or (height)", "(color) or (width) or (height)"},
		{"(color) and (width) or (height)", "not all"},
		{"(color) or (width) and (height)", "not all"},
		{"not (color) and (width)", "not all"},
		{"(color) and not (width)", "not all"},
		// Blink does not require the whitespace before `and`; after it, a
		// `(` would make a function token.
		{"(color)and (width)", "(color) and (width)"},
		{"(color) and(width)", "not all"},
		{"((color))", "((color))"},
		{"(not (color))", "(not (color))"},
		{"((color) and (width))", "((color) and (width))"},
		{"( (color) or (width) )", "((color) or (width))"},
		{"(not (color) and (width))", "(not (color) and (width))"},

		// <general-enclosed>.
		{"(unknown)", "(unknown)"},
		{"(unknown: 1)", "(unknown: 1)"},
		{"( anything [at] {all} )", "( anything [at] {all} )"},
		{"()", "()"},
		{"foo(bar)", "foo(bar)"},
		{"(color) and foo(bar)", "(color) and foo(bar)"},
		{"(a ] b)", "not all"},
		{`("unterminated` + "\n)", "not all"},

		// <mf-boolean>.
		{"(WIDTH)", "(width)"},
		{"( width )", "(width)"},
		{"(min-width)", "(min-width)"},
		{"(dynamic-range)", "(dynamic-range)"},
		{"(inline-size)", "(inline-size)"},
		{"(--custom)", "(--custom)"},

		// <mf-plain>.
		{"(width:100px)", "(width: 100px)"},
		{"(min-width : 100PX)", "(min-width: 100px)"},
		{"(width: 0)", "(width: 0)"},
		{"(width: 1)", "(width: 1)"},
		{"(width: 100px 200px)", "(width: 100px 200px)"},
		{"(width: calc(1px + 2px))", "(width: calc(1px + 2px))"},
		{"(width: calc(1px + 2))", "(width: calc(1px + 2))"},
		{"(width: calc(1px+2px))", "(width: calc(1px+2px))"},
		{"(color: 8)", "(color: 8)"},
		{"(color: 8.0)", "(color: 8.0)"},
		{"(min-color: calc(4 + 4))", "(min-color: calc(4 + 4))"},
		{"(grid: 0)", "(grid: 0)"},
		{"(grid: 2)", "(grid: 2)"},
		{"(resolution: 2DPPX)", "(resolution: 2dppx)"},
		{"(resolution: 2x)", "(resolution: 2x)"},
		{"(resolution: -2dppx)", "(resolution: -2dppx)"},
		{"(resolution: 2)", "(resolution: 2)"},
		{"(-webkit-device-pixel-ratio: 1.5)", "(-webkit-device-pixel-ratio: 1.5)"},
		{"(orientation: PORTRAIT)", "(orientation: portrait)"},
		{"(orientation: sideways)", "(orientation: sideways)"},
		{"(orientation: 1)", "(orientation: 1)"},
		{"(aspect-ratio: 16/9)", "(aspect-ratio: 16 / 9)"},
		{"(aspect-ratio: 16 / 9)", "(aspect-ratio: 16 / 9)"},
		{"(aspect-ratio: 2)", "(aspect-ratio: 2 / 1)"},
		{"(aspect-ratio: 0/0)", "(aspect-ratio: 1 / 0)"},
		{"(aspect-ratio: -1/2)", "(aspect-ratio: -1/2)"},
		{"(aspect-ratio: 1/-2)", "(aspect-ratio: 1/-2)"},
		{"(aspect-ratio: 1/)", "(aspect-ratio: 1/)"},
		{"(prefers-color-scheme: dark)", "(prefers-color-scheme: dark)"},
		{"(inverted-colors: none)", "(inverted-colors: none)"},

		// <mf-range>.
		{"(width>=100px)", "(width >= 100px)"},
		{"(width > 100px)", "(width > 100px)"},
		{"(width = 100px)", "(width = 100px)"},
		{"(width < 100px)", "(width < 100px)"},
		{"(width <= 100px)", "(width <= 100px)"},
		{"(width < = 100px)", "(width < = 100px)"},
		{"(100px<width)", "(100px < width)"},
		{"(100px = width)", "(100px = width)"},
		{"(100px < width <= 200px)", "(100px < width <= 200px)"},
		{"(200px >= width > 100px)", "(200px >= width > 100px)"},
		{"(100px < width > 200px)", "(100px < width > 200px)"},
		{"(100px = width = 200px)", "(100px = width = 200px)"},
		{"(100px < width < 200px junk)", "(100px < width < 200px junk)"},
		{"(100px junk < width)", "(100px junk < width)"},
		{"(min-width >= 100px)", "(min-width >= 100px)"},
		{"(orientation > portrait)", "(orientation > portrait)"},
		{"(1/2 < aspect-ratio <= 2/1)", "(1 / 2 < aspect-ratio <= 2 / 1)"},
		{"(resolution >= calc(2x - 96dpi))", "(resolution >= calc(2dppx - 1dppx))"},
		{"(color > 2)", "(color > 2)"},
	}
	for _, c := range cases {
		if got := ParseMediaQuerySet(c.input).MediaText(); got != c.want {
			t.Errorf("ParseMediaQuerySet(%q) = %q, want %q", c.input, got, c.want)
		}
	}
}

// TestParseMediaQuerySetNodes checks the shape of what is parsed where the
// serialization does not show it: a feature against <general-enclosed>.
func TestParseMediaQuerySetNodes(t *testing.T) {
	cases := []struct {
		input   string
		feature bool
	}{
		{"(width)", true},
		{"(width: 100px)", true},
		{"(100px < width)", true},
		{"(min-width)", false},
		{"(dynamic-range)", false},
		{"(inline-size)", false},
		{"(--custom)", false},
		{"(width: 1)", false},
		{"(width: calc(1px + 2))", false},
		{"(color: 8.0)", false},
		{"(grid: 2)", false},
		{"(resolution: -2dppx)", false},
		{"(resolution: 2)", false},
		{"(orientation: sideways)", false},
		{"(aspect-ratio: -1/2)", false},
		{"(aspect-ratio: 1/-2)", false},
		{"(inverted-colors: none)", false},
		{"(width < = 100px)", false},
		{"(100px < width > 200px)", false},
		{"(100px = width = 200px)", false},
		{"(min-width >= 100px)", false},
	}
	for _, c := range cases {
		queries := ParseMediaQuerySet(c.input).QueryVector()
		if len(queries) != 1 {
			t.Errorf("%q: %d queries, want 1", c.input, len(queries))
			continue
		}
		node := queries[0].ExpNode()
		if nested, ok := node.(*ConditionalExpNodeNested); ok {
			// A feature is the content of a parenthesized block.
			node = nested.operand
		}
		_, isFeature := node.(*MediaQueryFeatureExpNode)
		_, isUnknown := node.(*ConditionalExpNodeUnknown)
		if isFeature != c.feature || isUnknown == c.feature {
			t.Errorf("%q: node is %T, want feature = %v", c.input, node, c.feature)
		}
	}
}
