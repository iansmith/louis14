package html

import "slices"

// The XML side of element creation, mirroring Blink's XMLDocumentParser
// (core/xml/parser/xml_document_parser.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 has no XML tree builder,
// so Parser calls these in XML mode.

// startElementNs names node, whose TagName is still the qualified name of its
// start tag, from the namespace declarations on it and on the open elements:
// its local name, prefix and namespace. A name whose prefix is not declared
// stays whole, in no namespace (XMLDocumentParser::StartElementNs,
// xml_document_parser.cc:1070 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :1124 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (p *Parser) startElementNs(node *Node) {
	node.xmlnsDeclarations = true
	prefix, local := SplitQualifiedName(node.TagName)
	uri := p.lookupNamespaceURI(node, prefix)
	if prefix != "" && uri == "" {
		prefix, local = "", node.TagName
	}
	node.prefix, node.TagName = prefix, local
	node.SetNamespaceURI(uri)
	p.recordAttributeNamespaces(node)
}

// lookupNamespaceURI returns the namespace that prefix, "" for the default
// namespace, is declared as in the scope of node, a child of the current
// node; "" when it is none.
func (p *Parser) lookupNamespaceURI(node *Node, prefix string) string {
	if prefix == "xml" {
		return xmlNamespaceURI
	}
	declaration := xmlnsDeclarationName(prefix)
	if uri, ok := node.Attributes[declaration]; ok {
		return uri
	}
	for _, open := range slices.Backward(p.stack) {
		if uri, ok := open.Attributes[declaration]; ok {
			return uri
		}
	}
	return ""
}

// isElementNamed reports whether node, just made for a start tag, is the
// element tag: one of HTML's, or of SVG's too when svg. An HTML document's
// tree builder goes by the tag name alone; an XML element's name includes its
// namespace.
func (p *Parser) isElementNamed(node *Node, tag string, svg bool) bool {
	if node.TagName != tag {
		return false
	}
	ns := node.NamespaceURI()
	return !p.isXML || ns == XHTMLNamespaceURI || svg && ns == SVGNamespaceURI
}
