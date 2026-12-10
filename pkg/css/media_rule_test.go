package css

import "testing"

// mediaRuleApplies reports whether a style rule inside the @media rule that
// starts with atRule (the at-keyword and the prelude) applies to a document
// in the 800x600 viewport cascadeHTML styles for.
func mediaRuleApplies(t *testing.T, atRule string) bool {
	t.Helper()
	styles := cascadeHTML(t, `<style>:root { font-size: 100px } #t { color: red } `+atRule+` { #t { color: green } }</style><p id="t">x</p>`, nil)
	return colorOf(t, styles, "t") == "green"
}

// TestMediaRule pins which @media rules apply, as Blink's MediaQueryParser
// and MediaQueryEvaluator decide it
// (third_party/blink/renderer/core/css/parser/media_query_parser.cc,
// core/css/media_query_evaluator.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), for a screen with an 800x600
// viewport, a device pixel ratio of 1, 8 bits per colour component, a
// mouse, and scripting enabled.
func TestMediaRule(t *testing.T) {
	cases := []struct {
		name   string
		atRule string
		want   bool
	}{
		// Media query lists (MediaQueryParser::ParseImpl, ConsumeQuery).
		{"empty prelude", "@media", true},
		{"all", "@media all", true},
		{"screen", "@media screen", true},
		{"print", "@media print", false},
		{"not print", "@media not print", true},
		{"not all", "@media not all", false},
		{"only screen", "@media only screen", true},
		{"second query matches", "@media print, screen", true},
		{"an invalid query is not all", "@media (unknown) (color), screen", true},
		{"trailing comma", "@media print,", false},
		{"a restrictor needs a type", "@media only (color)", false},
		{"and is no media type", "@media and", false},
		{"layer is no media type", "@media layer", false},
		{"type and nothing", "@media screen and", false},
		{"type and condition", "@media screen and (color)", true},
		{"type and a condition with or", "@media screen and (color) or (monochrome)", false},
		{"type and a nested or", "@media screen and ((color) or (monochrome))", true},
		{"condition with or", "@media (monochrome) or (color)", true},
		{"mixed and / or", "@media (color) and (color) or (color)", false},
		{"not condition", "@media not (monochrome)", true},
		{"not before and", "@media not (monochrome) and (color)", false},

		// Keywords and names are ASCII case-insensitive; mq-case-insensitive-001.
		{"upper-case keywords", "@media ONLY screen AND (min-width:0)", true},
		{"upper-case not", "@media NOT screen", false},
		{"mixed-case rule", "@MeDIa aLL and (Height) and (mIN-Width:0cM) and (orienTAtion:LandScape)", true},
		{"mixed-case rule, portrait", "@MeDIa All and (heiGHt) and (Min-widtH:0MM) and (Orientation:porTrait)", false},
		{"dotted capital I is not i", "@media all and (heİght)", false},
		{"dotted capital I is not i, negated", "@media not (heİght)", false},
		{"escaped at-keyword", `@\6d edia (min-width: 0)`, true},
		{"at-keyword with an escaped tab", `@media\9 screen`, false},

		// <general-enclosed> is unknown, and unknown is not true; negation-002.
		{"unknown feature", "@media (unknown)", false},
		{"not unknown", "@media not (unknown)", false},
		{"unknown or true", "@media (unknown) or (color)", true},
		{"unknown and true", "@media (unknown) and (color)", false},
		{"nested conditions", "@media ((color) and (color))", true},
		{"not without parentheses in a nested and", "@media (not (monochrome) and (color))", false},
		{"not without parentheses in a nested and, negated", "@media not (not (monochrome) and (color))", false},
		{"not without parentheses in a nested or", "@media (not (monochrome) or (color))", false},
		{"not after a nested and", "@media ((color) and not (monochrome))", false},
		{"not after a nested or", "@media ((color) or not (monochrome))", false},
		{"function is general-enclosed", "@media foo(bar)", false},

		// Lengths (MediaQueryExpValue::Consume, WidthMediaFeatureEval).
		{"width", "@media (width: 800px)", true},
		{"width boolean", "@media (width)", true},
		{"min-width", "@media (min-width: 800px)", true},
		{"min-width above", "@media (min-width: 801px)", false},
		{"max-width below", "@media (max-width: 799px)", false},
		{"unitless zero", "@media (min-width: 0)", true},
		{"unitless non-zero", "@media (min-width: 1)", false},
		{"unitless non-zero, negated", "@media not (min-width: 1)", false},
		{"min- needs a value", "@media (min-width)", false},
		{"a length for a colour depth", "@media (color: 8px)", false},
		{"ex is of the initial font", "@media (min-width: 1ex)", true},
		{"em is of the initial font", "@media (width: 50em)", true},
		{"rem is of the initial font", "@media (width: 50rem)", true},
		{"vw", "@media (width: 100vw)", true},
		{"calc length", "@media (width: calc(700px + 100px))", true},
		{"calc mixing units", "@media (width: calc(25em + 400px))", true},
		{"calc of a number for a length", "@media (width: calc(400 + 400))", false},
		{"device-width", "@media (device-width: 800px)", true},
		{"max-device-height below", "@media (max-device-height: 599px)", false},

		// Range syntax (MediaQueryParser::ConsumeFeature).
		{"name op value", "@media (width >= 800px)", true},
		{"name < value", "@media (width < 800px)", false},
		{"value op name", "@media (800px = width)", true},
		{"value < name", "@media (799px < width)", true},
		{"value < name <= value", "@media (400px < width <= 800px)", true},
		{"value > name > value", "@media (900px > width > 800px)", false},
		{"mixed directions", "@media (400px < width > 300px)", false},
		{"split operator", "@media (width > = 100px)", false},
		{"min- has no range form", "@media (min-width >= 100px)", false},
		{"junk before the operator", "@media (100px solid > width)", false},
		{"non-range feature", "@media (orientation = landscape)", false},

		// A negative value is false, or true for > and >=;
		// mq-negative-range-001 and -002.
		{"min-width negative", "@media (min-width: -100px)", true},
		{"min-height negative", "@media (min-height: -100px)", true},
		{"min-color negative", "@media (min-color: -10)", true},
		{"min-color-index negative", "@media (min-color-index: -10)", true},
		{"min-monochrome negative", "@media (min-monochrome: -10)", true},
		{"min-device-width negative", "@media (min-device-width: -100px)", true},
		{"min-device-height negative", "@media (min-device-height: -100px)", true},
		{"width negative", "@media (width: -100px)", false},
		{"max-width negative", "@media (max-width: -100px)", false},
		{"not max-width negative", "@media not (max-width: -100px)", true},
		{"not max-color negative", "@media not (max-color: -10)", true},
		{"not max-monochrome negative", "@media not (max-monochrome: -10)", true},
		{"not max-device-height negative", "@media not (max-device-height: -100px)", true},
		{"width > negative", "@media (width > -100px)", true},

		// Resolution (EvalResolution); mq-calc-resolution.
		{"resolution boolean", "@media (resolution)", true},
		{"resolution is the device pixel ratio", "@media (resolution: 1dppx)", true},
		{"resolution in x", "@media (resolution: 1x)", true},
		{"resolution in dpi", "@media (resolution: 96dpi)", true},
		{"resolution above", "@media (resolution: 2dppx)", false},
		{"min-resolution above", "@media (min-resolution: 2dppx)", false},
		{"max-resolution above", "@media (max-resolution: 2dppx)", true},
		{"resolution calc", "@media (resolution >= calc(2x - 96dpi))", true},
		{"resolution calc above", "@media (resolution >= calc(3x - 96dpi))", false},
		{"resolution negative", "@media (min-resolution: -1dppx)", false},
		{"a percentage in a resolution calc", "@media (resolution >= calc(sign(50%) * 1dpi))", false},
		{"a percentage in a resolution calc, negated", "@media not (resolution >= calc(sign(50%) * 1dpi))", false},
		{"a number for a resolution", "@media (resolution: 1)", false},
		{"device pixel ratio", "@media (-webkit-device-pixel-ratio: 1)", true},
		{"device pixel ratio above", "@media (-webkit-min-device-pixel-ratio: 1.5)", false},

		// Aspect ratio.
		{"aspect-ratio", "@media (aspect-ratio: 4/3)", true},
		{"aspect-ratio spaced", "@media (aspect-ratio: 8 / 6)", true},
		{"aspect-ratio single number", "@media (min-aspect-ratio: 1)", true},
		{"aspect-ratio above", "@media (min-aspect-ratio: 16/9)", false},
		{"aspect-ratio 0/0 is 1/0", "@media (max-aspect-ratio: 0/0)", true},
		{"aspect-ratio negative", "@media (aspect-ratio: -4/3)", false},
		{"aspect-ratio negative, negated", "@media not (aspect-ratio: -4/3)", false},
		{"aspect-ratio range", "@media (aspect-ratio > 1/1)", true},
		{"device-aspect-ratio", "@media (device-aspect-ratio: 4/3)", true},

		// Colour.
		{"color boolean", "@media (color)", true},
		{"color depth", "@media (color: 8)", true},
		{"color depth below", "@media (color: 4)", false},
		{"min-color above", "@media (min-color: 9)", false},
		{"a non-integer colour depth", "@media (color: 8.5)", false},
		{"color calc", "@media (color: calc(4 + 4))", true},
		{"color-index boolean", "@media (color-index)", false},
		{"color-index 0", "@media (color-index: 0)", true},
		{"monochrome boolean", "@media (monochrome)", false},
		{"monochrome 0", "@media (monochrome: 0)", true},
		{"color-gamut srgb", "@media (color-gamut: srgb)", true},
		{"color-gamut p3", "@media (color-gamut: p3)", false},
		{"not color-gamut p3", "@media not (color-gamut: p3)", true},
		{"dynamic-range standard", "@media (dynamic-range: standard)", true},
		{"dynamic-range high", "@media (dynamic-range: high)", false},
		{"dynamic-range has no boolean form", "@media (dynamic-range)", false},

		// grid.
		{"grid boolean", "@media (grid)", false},
		{"grid 0", "@media (grid: 0)", true},
		{"grid 1", "@media (grid: 1)", false},
		{"grid 2", "@media (grid: 2)", false},
		{"not grid 2", "@media not (grid: 2)", false},

		// Identifier-valued features.
		{"orientation landscape", "@media (orientation: landscape)", true},
		{"orientation portrait", "@media (orientation: portrait)", false},
		{"orientation boolean", "@media (orientation)", true},
		{"orientation bad value", "@media not (orientation: sideways)", false},
		{"pointer fine", "@media (pointer: fine)", true},
		{"pointer coarse", "@media (pointer: coarse)", false},
		{"any-pointer none", "@media (any-pointer: none)", false},
		{"hover", "@media (hover: hover)", true},
		{"hover none", "@media (hover: none)", false},
		{"any-hover boolean", "@media (any-hover)", true},
		{"display-mode browser", "@media (display-mode: browser)", true},
		{"display-mode fullscreen", "@media (display-mode: fullscreen)", false},
		{"prefers-color-scheme light", "@media (prefers-color-scheme: light)", true},
		{"prefers-color-scheme dark", "@media (prefers-color-scheme: dark)", false},
		{"prefers-color-scheme boolean", "@media (prefers-color-scheme)", true},
		{"prefers-reduced-motion no-preference", "@media (prefers-reduced-motion: no-preference)", true},
		{"prefers-reduced-motion reduce", "@media (prefers-reduced-motion: reduce)", false},
		{"prefers-reduced-motion boolean", "@media (prefers-reduced-motion)", false},
		{"prefers-contrast no-preference", "@media (prefers-contrast: no-preference)", true},
		{"prefers-contrast boolean", "@media (prefers-contrast)", false},
		{"prefers-reduced-transparency boolean", "@media (prefers-reduced-transparency)", false},
		{"forced-colors none", "@media (forced-colors: none)", true},
		{"forced-colors active", "@media (forced-colors: active)", false},
		{"scripting boolean", "@media (scripting)", true},
		{"scripting enabled", "@media (scripting: enabled)", true},
		{"scripting none", "@media (scripting: none)", false},
		{"update boolean", "@media (update)", true},
		{"update fast", "@media (update: fast)", true},
		{"update none", "@media (update: none)", false},
		{"overflow-block scroll", "@media (overflow-block: scroll)", true},
		{"overflow-block paged", "@media (overflow-block: paged)", false},
		{"overflow-block bad value", "@media (overflow-block: optional-paged)", false},
		{"overflow-inline scroll", "@media (overflow-inline: scroll)", true},
		{"overflow-inline none", "@media (overflow-inline: none)", false},
		{"scan is for tv", "@media (scan: progressive)", false},
		{"3d transforms", "@media (-webkit-transform-3d)", true},
		{"a container feature in @media", "@media not (inline-size > 0px)", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mediaRuleApplies(t, c.atRule); got != c.want {
				t.Errorf("%s { ... } applies = %v, want %v", c.atRule, got, c.want)
			}
		})
	}
}

// A nested @media applies only when every enclosing @media does.
func TestMediaRuleNested(t *testing.T) {
	cases := []struct {
		name string
		css  string
		want bool
	}{
		{"both match", "@media screen { @media (color) { #t { color: green } } }", true},
		{"outer does not match", "@media print { @media (color) { #t { color: green } } }", false},
		{"inner does not match", "@media screen { @media (monochrome) { #t { color: green } } }", false},
		{"outer list, second query matches", "@media print, screen { @media (color), (monochrome) { #t { color: green } } }", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			styles := cascadeHTML(t, `<style>#t { color: red } `+c.css+`</style><p id="t">x</p>`, nil)
			if got := colorOf(t, styles, "t") == "green"; got != c.want {
				t.Errorf("%s applies = %v, want %v", c.css, got, c.want)
			}
		})
	}
}

// TestMediaRuleMathFunctions pins @media rules whose feature value is a
// math function, as Blink evaluates the CSSMathExpressionNode tree
// (third_party/blink/renderer/core/css/css_math_expression_node.cc,
// CSSMathExpressionOperation::EvaluateOperator @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): 800x600 viewport, device
// pixel ratio 1, 8 bits per colour component.
func TestMediaRuleMathFunctions(t *testing.T) {
	cases := []struct {
		name   string
		atRule string
		want   bool
	}{
		// Number-typed comparison and sign-related functions.
		{"max of numbers", "@media (color: max(8, 1))", true},
		{"min of numbers", "@media (color: min(8, 9))", true},
		{"clamp of numbers", "@media (color: clamp(1, 8, 9))", true},
		{"clamp of numbers, upper bound wins", "@media (color: clamp(1, 20, 8))", true},
		{"max of numbers, no match", "@media (color: max(8, 9))", false},
		{"max as a pixel ratio, too high", "@media (-webkit-min-device-pixel-ratio: max(2, 3))", false},
		{"min as a pixel ratio", "@media (-webkit-min-device-pixel-ratio: min(1, 3))", true},
		{"abs of a number, too high", "@media (min-color: abs(-9))", false},
		{"abs of a number", "@media (min-color: abs(-8))", true},
		{"abs inside calc, too wide", "@media (min-width: calc(abs(-900) * 1px))", false},
		{"abs inside calc", "@media (min-width: calc(abs(-800) * 1px))", true},
		{"sign inside calc", "@media (width: calc(sign(-3) * -800px))", true},
		{"sign of numbers", "@media (min-color: calc(sign(5) * 9))", false},
		// (width: <number>) is valid only for 0; sign(-3) is -1, so the
		// feature is a <general-enclosed>, which is unknown.
		{"sign as a width is not a length", "@media (width: sign(-3))", false},
		{"sign as a width is not a length, negated", "@media not (width: sign(-3))", false},
		{"sign of zero as a width", "@media (min-width: sign(0))", true},

		// A number token is clamped to the float range
		// (CSSParserToken::CSSParserToken, css_parser_token.cc:32-46).
		{"huge literal min-width", "@media (min-width: 1e999px)", false},
		{"huge calc min-width", "@media (min-width: calc(1e999px))", false},
		{"huge calc max-width", "@media (max-width: calc(1e999px))", true},
		{"huge calc number", "@media (min-color: calc(1e999))", false},
		{"huge negative calc min-width", "@media (min-width: calc(-1e999px + 1px))", true},

		// The calc keywords (CSSMathExpressionNodeParser::ParseValue).
		{"infinity max-width", "@media (max-width: calc(infinity * 1px))", true},
		{"infinity min-width", "@media (min-width: calc(infinity * 1px))", false},
		{"-infinity min-width", "@media (min-width: calc(-infinity * 1px))", true},
		{"infinity, upper case", "@media (max-width: calc(INFINITY * 1px))", true},
		// NaN is censored to zero (CSSMathFunctionValue::ClampToPermittedRange).
		{"NaN min-width", "@media (min-width: calc(NaN * 1px))", true},
		{"NaN width", "@media (width: calc(nan * 1px))", false},
		// pi + 5 rounds to 8.
		{"pi", "@media (color: calc(pi + 5))", true},
		{"e", "@media (color: calc(e + 5))", true},

		// An invalid calculation inside sign() is no value.
		{"sign of length squared", "@media (min-width: calc(sign(1px * 1px) * 1px))", false},
		{"sign of length squared, negated", "@media not (min-width: calc(sign(1px * 1px) * 1px))", false},
		{"sign of length plus number", "@media (color: sign(1px + 1))", false},
		{"sign of length plus number, negated", "@media not (color: sign(1px + 1))", false},
		{"abs of length plus number, negated", "@media not (min-width: abs(1px + 1))", false},

		// Container query length units resolve against the viewport outside
		// a container.
		{"cqmin", "@media (height: 100cqmin)", true},
		{"cqmin is not the width", "@media (width: 100cqmin)", false},
		{"cqmax", "@media (width: 100cqmax)", true},
		{"cqmax is not the height", "@media (height: 100cqmax)", false},
		{"cqmax inside calc", "@media (width: calc(50cqmax + 400px))", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mediaRuleApplies(t, c.atRule); got != c.want {
				t.Errorf("%s { ... } applies = %v, want %v", c.atRule, got, c.want)
			}
		})
	}
}

// A math function whose value needs a percentage basis (a sub-expression
// mixing a length and a percentage) cannot be a media feature value: there
// is no layout to resolve it against. no Blink analog: Blink DCHECKs that
// the expression has a canonical value
// (CSSMathFunctionValue::ComputeValueInCanonicalUnit,
// css_math_function_value.cc:126-135 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 makes the feature a
// <general-enclosed>, which is unknown, rather than give it a made-up value.
func TestMediaRuleMathFunctionNeedingLayout(t *testing.T) {
	for _, text := range []string{
		"(color: sign(1px + 50%))",
		"(min-width: calc(sign(1px + 50%) * 1px))",
		"(min-color: abs(sign(1px + 50%)))",
	} {
		if got := evalMediaQueryText(t, text, 800, 600); got != KleeneUnknown {
			t.Errorf("%s = %v, want unknown", text, got)
		}
	}
}
