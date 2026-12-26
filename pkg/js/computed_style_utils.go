package js

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"louis14/pkg/css"
)

// This file ports the part of Blink's ComputedStyleUtils (core/css/properties/
// computed_style_utils.cc) that serializes a computed value: louis14's cascade
// has the declared text of most values, and getComputedStyle and
// computedStyleMap() give the text of the value it computes to. In citations
// feb46ee8 is feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159) and
// a9f50e52 is a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// customIdentKeywords has, for each property that takes names an author chose,
// whose case is kept, the keywords it takes besides. Properties whose names
// are dashed (--name) need no entry, and font-family has a serializer of its
// own.
var customIdentKeywords = map[string]map[string]bool{
	"animation":             propertySet("none"),
	"animation-name":        propertySet("none"),
	"container":             propertySet("none"),
	"container-name":        propertySet("none"),
	"counter-increment":     propertySet("none"),
	"counter-reset":         propertySet("none"),
	"counter-set":           propertySet("none"),
	"grid":                  propertySet("none"),
	"grid-area":             propertySet("auto span"),
	"grid-column":           propertySet("auto span"),
	"grid-column-end":       propertySet("auto span"),
	"grid-column-start":     propertySet("auto span"),
	"grid-row":              propertySet("auto span"),
	"grid-row-end":          propertySet("auto span"),
	"grid-row-start":        propertySet("auto span"),
	"grid-template":         propertySet("none"),
	"grid-template-areas":   propertySet("none"),
	"grid-template-columns": propertySet("none"),
	"grid-template-rows":    propertySet("none"),
	"list-style":            propertySet("none"),
	"list-style-type":       propertySet("none"),
	"page":                  propertySet("auto"),
	"transition":            propertySet("all none"),
	"transition-property":   propertySet("all none"),
	"view-transition-class": propertySet("none"),
	"view-transition-group": propertySet("contain nearest normal"),
	"view-transition-name":  propertySet("auto match-element none"),
	"will-change":           propertySet("auto contents scroll-position"),
}

// keywordCSSText returns property's value in lower case where it is made of
// keywords only, and as it is otherwise. Blink has no text to convert: the
// parser makes a CSSValueID of a keyword (CssValueKeywordID, core/css/
// parser/css_parser_idioms.cc), which serializes as its name.
func keywordCSSText(property, value string) string {
	if keywords, ok := customIdentKeywords[property]; ok {
		items := css.SplitTopLevelCommas(value)
		for i, item := range items {
			names := componentValues(item)
			for j, name := range names {
				if lower := strings.ToLower(name); keywords[lower] {
					names[j] = lower
				}
			}
			items[i] = strings.Join(names, " ")
		}
		return strings.Join(items, ", ")
	}
	hasOther := strings.Contains(value, "--") || strings.ContainsFunc(value, func(r rune) bool {
		return !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || strings.ContainsRune("-, /", r))
	})
	if hasOther {
		return value
	}
	return strings.ToLower(value)
}

// formatNumber mirrors FormatNumber: six significant digits
// (core/css/css_numeric_literal_value.cc:192 @ feb46ee8).
func formatNumber(v float64) string {
	if v == 0 {
		return "0" // a negative zero too
	}
	return strconv.FormatFloat(v, 'g', 6, 64)
}

// formatPx formats a pixel length.
func formatPx(v float64) string { return formatNumber(v) + "px" }

// fixedLengthCSSText serializes a computed length of px pixels, which has the
// bounds of ClampToCSSLengthRange (core/css/css_primitive_value.cc:51 @
// feb46ee8, :50 @ a9f50e52): INT_MAX and INT_MIN in LayoutUnits, less 2px.
func fixedLengthCSSText(px float64) string {
	const minValueForCSSLength, maxValueForCSSLength = math.MinInt32/64 + 2, math.MaxInt32/64 - 2
	if math.IsNaN(px) {
		px = 0
	}
	return formatPx(min(max(px, minValueForCSSLength), maxValueForCSSLength))
}

// lengthPercentageCSSText mirrors ZoomAdjustedPixelValueForLength
// (computed_style_utils.cc:141 @ feb46ee8, :131 @ a9f50e52) for value in the
// style s: a length in px, a percentage, or the sum of the two. ok is false
// for a value that is none of these, a min(), max() or clamp() that depends
// on the percentage included.
func lengthPercentageCSSText(s *css.Style, value string) (text string, ok bool) {
	value = strings.ToLower(value)
	if percent, ok := css.ParsePercentage(value); ok {
		return formatNumber(percent) + "%", true
	}
	if !strings.Contains(value, "%") {
		px, ok := s.GetLengthForVal(value)
		return fixedLengthCSSText(px), ok
	}
	width := s.Clone() // a style whose width, any <length-percentage>, is value
	width.Properties["width"] = value
	return pixelsAndPercentCSSText(func(extent float64) (float64, bool) { return width.ResolveLengthPercentage("width", extent) })
}

// pixelsAndPercentCSSText serializes the PixelsAndPercent whose value for an
// extent valueForExtent returns. ok is false when the value is not the sum of
// a length and a share of the extent.
func pixelsAndPercentCSSText(valueForExtent func(extent float64) (float64, bool)) (text string, ok bool) {
	at100, ok := valueForExtent(100)
	if !ok {
		return "", false
	}
	at200, _ := valueForExtent(200)
	percent := at200 - at100
	pixels := at100 - percent
	for _, extent := range []float64{-1e6, 1e6} {
		if v, _ := valueForExtent(extent); math.Abs(pixels+percent*extent/100-v) > 1e-3 {
			return "", false
		}
	}
	// The subtractions leave a rest where the declared sum has none.
	percent, pixels = roundToRest(percent), roundToRest(pixels)
	switch {
	case pixels == 0:
		return formatNumber(percent) + "%", true
	case pixels < 0:
		return fmt.Sprintf("calc(%s%% - %s)", formatNumber(percent), formatPx(-pixels)), true
	}
	return fmt.Sprintf("calc(%s%% + %s)", formatNumber(percent), formatPx(pixels)), true
}

// roundToRest drops what is below the precision of pixelsAndPercentCSSText.
func roundToRest(v float64) float64 { return math.Round(v*1e9) / 1e9 }

// lengthPercentageCSSValue serializes a property that takes a
// <length-percentage> or a keyword, whose initial value is initial.
func lengthPercentageCSSValue(property, initial string) func(*css.Style) string {
	keyword := initialCSSValue(property, initial)
	return func(s *css.Style) string {
		value := keyword(s)
		if text, ok := lengthPercentageCSSText(s, value); ok {
			return text
		}
		return value
	}
}

// colorCSSValue serializes a property that takes a <color>, "" when unset
// (LOU-669).
func colorCSSValue(property string) func(*css.Style) string {
	return func(s *css.Style) string { return colorCSSText(s, cascadedValue(s, property)) }
}

// colorCSSText mirrors CurrentColorOrValidColor (computed_style_utils.cc:213 @
// feb46ee8, :203 @ a9f50e52): currentcolor is the value of color, and an sRGB
// color that css.Color holds exactly is rgb() or rgba(). A color of another
// space, one made of other colors and one with a missing component stay as
// declared, in lower case.
func colorCSSText(s *css.Style, value string) string {
	lower := strings.ToLower(value)
	if lower == "currentcolor" {
		if current := cascadedValue(s, "color"); current != "" && !strings.EqualFold(current, lower) {
			return colorCSSText(s, current)
		}
		return serializeCSSColor(s.GetColor())
	}
	if name, arguments, isFunction := strings.Cut(lower, "("); isFunction {
		switch name {
		case "rgb", "rgba", "hsl", "hsla", "hwb", "contrast-color":
			if strings.Contains(arguments, "from") || strings.Contains(arguments, "none") {
				return lower
			}
		default:
			return lower
		}
	}
	if color, ok := s.ResolvedColor(value); ok {
		return serializeCSSColor(color)
	}
	return lower // auto, or unset
}

// serializeCSSColor mirrors Color::SerializeLegacyColorAsCSSColor
// (platform/graphics/color.cc:1070 @ feb46ee8, :1018 @ a9f50e52): the alpha
// has two digits where they give the same 8-bit alpha, else three.
func serializeCSSColor(c css.Color) string {
	if c.A >= 1 {
		return fmt.Sprintf("rgb(%d, %d, %d)", c.R, c.G, c.B)
	}
	alpha := math.Round((max(c.A, 0) + 1e-07) * 255)
	rounded := math.Round(alpha*100/255) / 100
	if math.Round(rounded*255) != alpha {
		rounded = math.Round(alpha*1000/255) / 1000
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %s)", c.R, c.G, c.B, formatNumber(rounded))
}

// layersCSSValue serializes a property with a list of values, each by
// layerCSSText, whose initial value is initial.
func layersCSSValue(property, initial string, layerCSSText func(s *css.Style, layer string) string) func(*css.Style) string {
	return func(s *css.Style) string {
		value := cascadedValue(s, property)
		if value == "" {
			return initial
		}
		layers := css.SplitTopLevelCommas(value)
		for i, layer := range layers {
			layers[i] = layerCSSText(s, layer)
		}
		return strings.Join(layers, ", ")
	}
}

// sizeCSSText mirrors ValueForFillSize (computed_style_utils.cc:266 @
// feb46ee8; :256 @ a9f50e52 drops the auto height): lengths, which are not
// negative, and a width with its height.
func sizeCSSText(s *css.Style, size string) string {
	parts := componentValues(strings.ToLower(size))
	for i, part := range parts {
		text, ok := lengthPercentageCSSText(s, part)
		switch {
		case !ok: // a keyword, or a math function that stays as declared
		case strings.HasPrefix(text, "-") && strings.HasSuffix(text, "%"):
			parts[i] = "0%"
		case strings.HasPrefix(text, "-"):
			parts[i] = "0px"
		default:
			parts[i] = text
		}
	}
	switch text := strings.Join(parts, " "); text {
	case "auto auto":
		return "auto"
	case "auto", "cover", "contain":
		return text
	default:
		if len(parts) == 1 {
			return text + " auto"
		}
		return text
	}
}

// positionCSSText mirrors CreatePositionListForLayer
// (computed_style_utils.cc:303 @ feb46ee8, :288 @ a9f50e52): the offsets from
// the left and the top edge. A position with a min(), max() or clamp() that
// depends on the percentage stays as declared.
func positionCSSText(s *css.Style, position string) string {
	// A css.Length of zero is 0px as well as 0%, so a zero length becomes one
	// that roundToRest drops.
	parts := componentValues(position)
	for i, part := range parts {
		if px, isLength := s.GetLengthForVal(part); isLength && px == 0 {
			parts[i] = "0.000000000001px"
		}
	}
	fill := mapFillPosition(s, strings.Join(parts, " "))
	x, y := fill.PositionX, fill.PositionY
	if fill.BackgroundXOrigin == css.BackgroundEdgeOriginRight {
		x = x.SubtractFromOneHundredPercent()
	}
	if fill.BackgroundYOrigin == css.BackgroundEdgeOriginBottom {
		y = y.SubtractFromOneHundredPercent()
	}
	xText, xOK := offsetCSSText(x)
	yText, yOK := offsetCSSText(y)
	if !xOK || !yOK {
		return position
	}
	return xText + " " + yText
}

// mapFillPosition returns the fill layer with position, a value of
// background-position for one layer, in the style s.
func mapFillPosition(s *css.Style, position string) css.FillLayer {
	var fill css.FillLayer
	layer := s.Clone()
	layer.Properties["background-position"] = position
	layer.MapFillPosition(&fill)
	return fill
}

// offsetCSSText serializes an offset of a position. ok is
// pixelsAndPercentCSSText's.
func offsetCSSText(offset css.Length) (text string, ok bool) {
	if !offset.IsCalculated() && offset.Percent == 0 && offset.Fixed != 0 {
		return fixedLengthCSSText(roundToRest(offset.Fixed)), true
	}
	return pixelsAndPercentCSSText(func(extent float64) (float64, bool) { return offset.ValueForLength(extent), true })
}

// repeatCSSText mirrors CSSRepeatStyleValue::CustomCSSText
// (core/css/css_repeat_style_value.cc:37 @ feb46ee8).
func repeatCSSText(_ *css.Style, repeat string) string {
	switch r := css.ExpandRepeatShorthand(repeat); {
	case r.X == r.Y:
		return string(r.X)
	case r.X == css.BackgroundRepeatRepeat && r.Y == css.BackgroundRepeatNoRepeat:
		return "repeat-x"
	case r.X == css.BackgroundRepeatNoRepeat && r.Y == css.BackgroundRepeatRepeat:
		return "repeat-y"
	default:
		return string(r.X) + " " + string(r.Y)
	}
}

// imageCSSText serializes one image of a list, with what follows it: a url()
// with its URL quoted (SerializeURI, core/css/css_markup.cc:214 @ feb46ee8,
// :212 @ a9f50e52), an image-set() by its options.
func imageCSSText(property, image string) string {
	if url, rest, ok := css.ConsumeURL(image); ok {
		return strings.TrimRight(serializeURI(url)+" "+keywordCSSText(property, rest), " ")
	}
	name, arguments, _ := strings.Cut(image, "(")
	if name = strings.ToLower(name); name != "image-set" && name != "-webkit-image-set" {
		return keywordCSSText(property, image)
	}
	options := css.SplitTopLevelCommas(strings.TrimSuffix(arguments, ")"))
	for i, option := range options {
		text, ok := imageSetOptionCSSText(option)
		if !ok {
			return image
		}
		options[i] = text
	}
	return "image-set(" + strings.Join(options, ", ") + ")"
}

// imageSetOptionCSSText mirrors CSSImageSetOptionValue::CustomCSSText
// (core/css/css_image_set_option_value.cc:56 at both revisions): the image,
// the resolution, 1dppx unless declared, and the type. ok is false for an
// option it does not know. A string has the URL as declared: package css
// resolves the URL of a url() only.
func imageSetOptionCSSText(option string) (text string, ok bool) {
	resolution, mimeType := 1.0, ""
	for i, part := range componentValues(option) {
		stream := css.NewCSSParserTokenStream(part)
		token := stream.Peek()
		switch {
		case i == 0 && token.GetType() == css.StringToken:
			text = serializeURI(token.Value())
		case i == 0:
			text = imageCSSText("", part)
		case token.GetType() == css.FunctionToken && strings.EqualFold(token.Value(), "type"):
			css.NewBlockGuard(stream)
			stream.ConsumeWhitespace()
			mimeType = " type(" + serializeCSSString(stream.Peek().Value()) + ")"
		default:
			value := css.ConsumeResolution(stream)
			if value == nil {
				return "", false
			}
			if resolution, ok = value.GetValueIfKnown(); !ok {
				return "", false
			}
		}
	}
	return text + " " + formatNumber(resolution) + "dppx" + mimeType, text != ""
}

// componentValues returns the text of each component value of value: a
// function with its arguments is one.
func componentValues(value string) []string {
	var parts []string
	stream := css.NewCSSParserTokenStream(value)
	for stream.ConsumeWhitespace(); !stream.AtEnd(); stream.ConsumeWhitespace() {
		start := stream.LookAheadOffset()
		if stream.Peek().GetBlockType() == css.BlockStart {
			css.NewBlockGuard(stream).Close()
		} else {
			stream.Consume()
		}
		parts = append(parts, stream.StringRangeAt(start, stream.Offset()-start))
	}
	return parts
}
