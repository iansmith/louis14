package svg

// ParseSVGNumberList parses value as an SVG list of numbers, such as the
// rotate attribute of the text positioning elements: numbers separated by
// spaces and at most one comma. Anything that is not a number makes the
// whole list empty. Mirrors SVGNumberList::SetValueAsString
// (core/svg/svg_number_list.cc:34-60 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ParseSVGNumberList(value string) []float64 {
	var list []float64
	for value != "" {
		number, rest, ok := ParseNumber(value)
		if !ok {
			return nil
		}
		list = append(list, number)
		value = rest
	}
	return list
}
