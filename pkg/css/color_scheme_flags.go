package css

import (
	"strings"

	xbidi "golang.org/x/text/unicode/bidi"

	"louis14/pkg/html"
)

// ColorSchemeFlags is blink::ColorSchemeFlags (core/css/color_scheme_flags.h:
// 12-20 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the colour schemes a
// color-scheme value names, one bit for each known one and one for `only`.
type ColorSchemeFlags uint8

const (
	ColorSchemeFlagDark ColorSchemeFlags = 1 << iota
	ColorSchemeFlagLight
	ColorSchemeFlagOnly

	// ColorSchemeFlagNormal is a value that names no known scheme.
	ColorSchemeFlagNormal ColorSchemeFlags = 0
)

// parseColorScheme parses the whole of value as color-scheme:
//
//	normal | [ light | dark | <custom-ident> ]+ && only?
//
// schemes is the value's idents as they serialize, `only` last, nil for
// `normal`; flags is what StyleBuilderConverter::ExtractColorSchemes
// (core/css/resolver/style_builder_converter.cc:3846-3879 @
// feb46ee808abee961e9321277b70b55697d3f8ad) takes from them. Mirrors
// ColorScheme::ParseSingleValue (core/css/properties/longhands/
// longhands_custom.cc:2676-2723 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// whose caller rejects a value with anything left after it.
func parseColorScheme(value string) (schemes []string, flags ColorSchemeFlags, ok bool) {
	stream := NewCSSParserTokenStream(value)
	stream.ConsumeWhitespace()
schemes:
	for !stream.AtEnd() && isCustomIdent(stream.Peek()) {
		keyword := asciiToLower(stream.Peek().Value())
		ident := consumeComponentText(stream)
		switch keyword {
		case "normal":
			// On its own only.
			return nil, ColorSchemeFlagNormal, len(schemes) == 0 && flags == 0 && stream.AtEnd()
		case "only":
			if flags&ColorSchemeFlagOnly != 0 {
				return nil, ColorSchemeFlagNormal, false
			}
			flags |= ColorSchemeFlagOnly
			if len(schemes) > 0 {
				break schemes // the list ends with it
			}
			continue
		case "dark":
			flags |= ColorSchemeFlagDark
			ident = keyword
		case "light":
			flags |= ColorSchemeFlagLight
			ident = keyword
		}
		schemes = append(schemes, ident)
	}
	if len(schemes) == 0 || !stream.AtEnd() {
		return nil, ColorSchemeFlagNormal, false
	}
	if flags&ColorSchemeFlagOnly != 0 {
		schemes = append(schemes, "only")
	}
	return schemes, flags, true
}

// parseColorSchemeDeclaration parses value as color-scheme and returns it
// serialized (ColorScheme::CSSValueFromComputedStyleInternal,
// longhands_custom.cc:2725-2738 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func parseColorSchemeDeclaration(value string) (string, bool) {
	schemes, _, ok := parseColorScheme(value)
	if ok && schemes == nil {
		return "normal", true
	}
	return strings.Join(schemes, " "), ok
}

// documentColorSchemes is what a document's style engine gives the used colour
// scheme of its elements. The zero value is a document without a
// <meta name=color-scheme> on a page that prefers light.
type documentColorSchemes struct {
	// page is StyleEngine::GetPageColorSchemes: the schemes of the
	// <meta name=color-scheme>.
	page ColorSchemeFlags
	// prefersDark is whether StyleEngine::GetPreferredColorScheme is kDark.
	prefersDark bool
}

// colorSchemesOfDocument reads doc's. Mirrors Document::ColorSchemeMetaChanged
// (core/dom/document.cc:8439-8456 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// which Blink runs when a <meta> changes, and StyleEngine::SetPageColorSchemes
// (core/css/style_engine.cc:4699-4724 @ the same).
func colorSchemesOfDocument(doc *html.Document) documentColorSchemes {
	page, _ := metaColorSchemes(doc.Root)
	return documentColorSchemes{page: page, prefersDark: doc.PrefersDarkColorScheme}
}

// metaColorSchemes returns the schemes of the first <meta name=color-scheme>
// in n's tree whose content parses.
func metaColorSchemes(n *html.Node) (ColorSchemeFlags, bool) {
	if n.HasHTMLTagName("meta") {
		if name, _ := n.GetAttribute("name"); asciiToLower(name) == "color-scheme" {
			content, _ := n.GetAttribute("content")
			if _, flags, ok := parseColorScheme(strings.TrimFunc(content, isSpaceOrNewline)); ok {
				return flags, true
			}
		}
	}
	for _, c := range n.Children {
		if flags, ok := metaColorSchemes(c); ok {
			return flags, true
		}
	}
	return ColorSchemeFlagNormal, false
}

// isSpaceOrNewline is WTF::IsSpaceOrNewline, which String::StripWhiteSpace
// strips by: ASCII white space, U+000B with it, and the characters of bidi
// class WS, so no U+00A0.
func isSpaceOrNewline(r rune) bool {
	if r <= 0x7F {
		return r == ' ' || r >= '\t' && r <= '\r'
	}
	properties, _ := xbidi.LookupRune(r)
	return properties.Class() == xbidi.WS
}

// colorSchemeFlags is the flags of the style's color-scheme: the page's
// schemes for `normal` (ApplyColorSchemeValue, longhands_custom.cc:2746-2773 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *Style) colorSchemeFlags() ColorSchemeFlags {
	if value, ok := s.Get("color-scheme"); ok {
		if schemes, flags, ok := parseColorScheme(value); ok && schemes != nil {
			return flags
		}
	}
	return s.documentColorSchemes.page
}

// UsedColorSchemeDark reports whether the used colour scheme is dark: the
// element supports dark, and the page prefers it or the element does not
// support light. Mirrors ComputedStyleBuilder::SetUsedColorScheme
// (core/style/computed_style.cc:3305 @
// feb46ee808abee961e9321277b70b55697d3f8ad) without forced darkening, which
// louis14 does not have.
func (s *Style) UsedColorSchemeDark() bool {
	return s.documentColorSchemes.usedDark(s.colorSchemeFlags())
}

// usedDark is UsedColorSchemeDark of an element with the given flags.
func (d documentColorSchemes) usedDark(flags ColorSchemeFlags) bool {
	return flags&ColorSchemeFlagDark != 0 && (d.prefersDark || flags&ColorSchemeFlagLight == 0)
}

// ResolveColorSchemeForEmbedding returns the colour scheme that a document
// the element embeds, its SVG image say, prefers: the element's used one, or
// the one its own document prefers when its color-scheme names none. A nil
// style is of a box without an element and prefers light. Mirrors
// StyleEngine::ResolveColorSchemeForEmbedding (core/css/style_engine.cc:4802 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *Style) ResolveColorSchemeForEmbedding() PreferredColorScheme {
	if s == nil {
		return PreferredColorSchemeLight
	}
	dark := s.documentColorSchemes.prefersDark
	if flags := s.colorSchemeFlags(); flags != ColorSchemeFlagNormal {
		dark = s.documentColorSchemes.usedDark(flags)
	}
	if dark {
		return PreferredColorSchemeDark
	}
	return PreferredColorSchemeLight
}
