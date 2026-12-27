package layout

import (
	"math"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// The default size of a text control. Line numbers are @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// fontFamiliesWithInvalidCharWidth are the font families whose average
// character width is not to be used (kFontFamiliesWithInvalidCharWidth,
// core/layout/forms/layout_text_control.cc:95-130).
var fontFamiliesWithInvalidCharWidth = map[string]bool{
	"American Typewriter": true,
	"Arial Hebrew":        true,
	"Chalkboard":          true,
	"Cochin":              true,
	"Corsiva Hebrew":      true,
	"Courier":             true,
	"Euphemia UCAS":       true,
	"Geneva":              true,
	"Gill Sans":           true,
	"Hei":                 true,
	"Helvetica":           true,
	"Hoefler Text":        true,
	"InaiMathi":           true,
	"Kai":                 true,
	"Lucida Grande":       true,
	"Marker Felt":         true,
	"Monaco":              true,
	"Mshtakan":            true,
	"New Peninim MT":      true,
	"Osaka":               true,
	"Raanana":             true,
	"STHeiti":             true,
	"Symbol":              true,
	"Times":               true,
	"Apple Braille":       true,
	"Apple LiGothic":      true,
	"Apple LiSung":        true,
	"Apple Symbols":       true,
	"AppleGothic":         true,
	"AppleMyungjo":        true,
	"#GungSeo":            true,
	"#HeadLineA":          true,
	"#PCMyungjo":          true,
	"#PilGi":              true,
}

// hasValidAvgCharWidth reports whether the average character width of style's
// primary font, which has widths, is to be used. It is not in a font where it
// is that of the full-width characters, nor in a family known to have a wrong
// one. Mirrors layout_text_control::HasValidAvgCharWidth
// (layout_text_control.cc:137-169).
func hasValidAvgCharWidth(style *css.Style, widths text.CharWidths) bool {
	if widths.Avg > widths.Zero*1.7 {
		return false
	}
	family, _ := style.Get("font-family")
	families := text.ParseFontFamilyList(family)
	return len(families) > 0 && families[0] != "" && !fontFamiliesWithInvalidCharWidth[families[0]]
}

// textFieldIntrinsicInlineSize is the content inline-size of the text field
// input, whose box has style: room for as many characters as its size attribute
// says, and what the font's widest character has more than an average one.
// Without a valid average (hasValidAvgCharWidth) it is as many times the width
// of "0". Mirrors TextFieldIntrinsicInlineSize (core/layout/layout_box.cc:
// 185-226) and layout_text_control::GetAvgCharWidth (layout_text_control.cc:
// 171-190). Not ported: the spin button of a number field, and its width by
// its min, max and step (NumberInputType::GetSizeWithDecoration).
func textFieldIntrinsicInlineSize(input *html.Node, style *css.Style, fonts text.FontConfig) float64 {
	const defaultSize = 20
	factor := float32(defaultSize)
	if html.InputTypeName(input) != "number" {
		value, _ := input.GetAttribute("size")
		if size, ok := html.ParseHTMLNonNegativeInteger(value); ok && size > 0 {
			factor = float32(size)
		}
	}
	font := newStyleFont(style, fonts)
	widths := font.font.CharWidths(font.description)
	if !hasValidAvgCharWidth(style, widths) {
		return math.Ceil(float64(float32(font.shape("0", 0).Width) * factor))
	}
	avg := float32(max(widths.Avg, math.Floor(widths.Avg+0.5)))
	return math.Ceil(float64(avg*factor + max(0, float32(widths.Max)-avg)))
}

// textFieldIntrinsicBlockSize is the content block-size of a text field: the
// line height of its inner editor. Mirrors TextFieldIntrinsicBlockSize
// (core/layout/layout_box.cc:259-268).
func textFieldIntrinsicBlockSize(node *LayoutInputNode) float64 {
	style := node.Style()
	if children := node.Children(); len(children) > 0 {
		style = children[0].Style()
	}
	return style.GetLineHeight()
}
