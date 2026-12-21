package svg

import "louis14/pkg/css"

// svgLengthValue resolves token, one SVG <length>, to user units: a
// percentage against the viewport of ctx along mode, a font-relative unit
// against style. False when token is not a length.
//
// Mirrors SVGLength::SetValueAsString, which parses the string as the CSS x
// property in SVG attribute mode, where a number needs no unit, and
// SVGLength::Value, which converts it with SVGLengthContext::
// ConvertValueToUserUnits: a number is user units, a percentage is of the
// viewport dimension of mode, every other unit and a math function go
// through the element's style (core/svg/svg_length.cc:163-175,218-278,
// core/svg/svg_length_context.cc:163-210 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: the clamp to the
// CSS length range (svg_length_context.cc:212-221) and a var() reference
// (svg_length.cc:234-261).
//
// no Blink analog: a nil style, which only a tree built with no style
// resolver has, stands for the initial style; Blink always has the
// element's.
func svgLengthValue(token string, mode SVGLengthMode, ctx SVGLengthContext, style *css.Style) (float64, bool) {
	if style == nil {
		style = css.NewStyle()
	}
	if css.IsMathFunction(token) {
		return style.EvalMathWithBase(token, ctx.percentageBasis(mode))
	}
	number, unit, ok := parseNumberAllowLeadingWhitespace(token)
	switch {
	case !ok:
		return 0, false
	case unit == "":
		return number, true
	case unit == "%":
		return number * ctx.percentageBasis(mode) / 100, true
	}
	return style.GetLengthForVal(token)
}
