package svg

import "louis14/pkg/css"

// ParseSVGLengthList parses value as an SVG list of lengths, such as the x,
// y, dx and dy attributes of the text positioning elements, and resolves
// each length to user units as svgLengthValue does.
//
// Mirrors SVGLengthList::SetValueAsString (core/svg/svg_length_list.cc:39-73
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): tokens run up to a space or
// a comma and are separated by spaces and at most one comma. The first
// token is taken from the start of value with nothing skipped, and the scan
// stops, keeping what it has, at an empty token: a leading space or comma
// gives an empty list. A token that is not a length makes the whole list
// empty.
func ParseSVGLengthList(value string, mode SVGLengthMode, ctx SVGLengthContext, style *css.Style) []float64 {
	var list []float64
	for value != "" {
		token := tokenUntilSVGSpaceOrDelimiter(value)
		if token == "" {
			break
		}
		length, ok := svgLengthValue(token, mode, ctx, style)
		if !ok {
			return nil
		}
		list = append(list, length)
		value = skipOptionalSVGSpacesOrDelimiter(value[len(token):])
	}
	return list
}

// tokenUntilSVGSpaceOrDelimiter returns the start of s up to a space or a
// comma. Mirrors TokenUntilSvgSpaceOrDelimiter with the ',' delimiter
// (core/svg/svg_parser_utilities.cc:209-220 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func tokenUntilSVGSpaceOrDelimiter(s string) string {
	i := 0
	for i < len(s) && s[i] != ',' && !isSVGSpace(s[i]) {
		i++
	}
	return s[:i]
}
