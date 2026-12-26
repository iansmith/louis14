package js

import (
	"slices"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// This file ports the part of Blink's StyleValueFactory (core/css/cssom/
// style_value_factory.cc @ feb46ee808abee961e9321277b70b55697d3f8ad) that
// makes typed values of a computed value. louis14 has the text of a computed
// value and no CSSValue, so the type of each item is read from its tokens,
// and css_property_names.go has the properties without typed values.

// hasKeywordStyleValue reports whether the keyword is a value of property
// that is a CSSKeywordValue.
func hasKeywordStyleValue(property, keyword string) bool {
	switch {
	case colorProperties[property]:
		return strings.EqualFold(keyword, "currentcolor") ||
			keyword == "auto" && (property == "accent-color" || property == "caret-color")
	case property == "will-change":
		return keyword == "auto"
	}
	return true
}

// cssValueToStyleValueVector mirrors StyleValueFactory::
// CssValueToStyleValueVector (style_value_factory.cc:451) for property's
// computed value text in the style of node: a value of a repeated property is
// one typed value per item, any other one value, and a value with an item
// that has no type is one CSSStyleValue for the whole of it.
func (ctx *domContext) cssValueToStyleValueVector(node *html.Node, property, text string) []*cssStyleValue {
	unsupported := []*cssStyleValue{{cssText: text}}
	if cssPropertyKinds[property] != typedLonghand {
		return unsupported
	}
	items := []string{text}
	if repeatedProperties[property] {
		items = css.SplitTopLevelCommas(text)
	} else if spaceSeparatedProperties[property] && !strings.Contains(text, "(") {
		items = strings.Fields(text)
	}
	values := make([]*cssStyleValue, 0, len(items))
	for _, item := range items {
		value := ctx.createStyleValueWithProperty(node, property, item)
		if value == nil {
			return unsupported
		}
		values = append(values, value)
	}
	return values
}

// createStyleValueWithProperty mirrors CreateStyleValueWithProperty
// (style_value_factory.cc:299): the typed value of one item of property's
// computed value, nil when it has none. A number, a percentage and a length
// have one in Blink, a CSSUnitValue.
func (ctx *domContext) createStyleValueWithProperty(node *html.Node, property, text string) *cssStyleValue {
	if url, rest, ok := css.ConsumeURL(text); ok {
		if rest != "" || !slices.Contains(imageProperties, property) {
			return nil
		}
		return &cssStyleValue{valueType: urlImageStyleValue, cssText: text, image: ctx.newCSSURLImageValue(node, property, url)}
	}
	if property == "background-size" {
		text = strings.TrimSuffix(text, " auto") // a width with its auto height (:100)
	}
	if css.IsMathFunction(text) {
		return &cssStyleValue{cssText: text}
	}
	stream := css.NewCSSParserTokenStream(text)
	token := stream.ConsumeIncludingWhitespace()
	if !stream.AtEnd() {
		return nil
	}
	switch token.GetType() {
	case css.IdentToken:
		if hasKeywordStyleValue(property, token.Value()) {
			return newCSSKeywordValue(ctx.vm.ToValue(token.Value()).(goja.String))
		}
	case css.NumberToken, css.PercentageToken, css.DimensionToken:
		return &cssStyleValue{cssText: text}
	}
	return nil
}
