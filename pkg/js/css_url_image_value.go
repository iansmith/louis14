package js

import (
	"louis14/pkg/css"
	"louis14/pkg/html"
)

// This file ports Blink's CSSURLImageValue (core/css/cssom/
// css_url_image_value.h and .cc), the CSSImageValue of a url() and the one
// louis14 has. Its lines are at feb46ee808abee961e9321277b70b55697d3f8ad,
// then at a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// cssURLImageValue is the image of a url() of a computed value.
type cssURLImageValue struct {
	// url is the URL as computed, absolute.
	url string
	// document is the element's: the one whose styles requested the image,
	// also when the script is of a document that embeds it.
	document *html.Document
	// inlineOwner is the element whose own style attribute has the url(),
	// nil for one of a style rule or inherited. In Blink the image is cached
	// in the CSSImageValue the parser made (CSSImageValue::CacheImage,
	// core/css/css_image_value.cc:159, :113): that of a rule is shared by
	// the elements the rule matches, that of a style attribute is the
	// element's alone.
	inlineOwner *html.Node
}

// newCSSURLImageValue returns the image of url, an item of property's
// computed value in the style of node.
func (ctx *domContext) newCSSURLImageValue(node *html.Node, property, url string) *cssURLImageValue {
	value := &cssURLImageValue{url: url, document: ctx.documentOf(node)}
	if attr, hasStyle := node.GetAttribute("style"); hasStyle {
		inline := css.ParseInlineStyle(attr, css.NewParserContextFromDocument(value.document))
		if own := cascadedValue(inline, property); own != "" && own == cascadedValue(ctx.layoutStyles[node], property) {
			value.inlineOwner = node
		}
	}
	return value
}

// getImage returns the image the style loaded, nil when no rendered
// element's style has requested it (IsCachePending), it still loads, or it
// is broken: CSSURLImageValue::GetImage (:47, :45).
func (v *cssURLImageValue) getImage(ctx *domContext) *imageContent {
	if ctx.engine == nil {
		return nil
	}
	image := ctx.engine.styleImages[v.document][styleImageKey(v.url)]
	if image == nil || v.inlineOwner != nil && !image.elements[v.inlineOwner] {
		return nil
	}
	return image.loadedContent()
}
