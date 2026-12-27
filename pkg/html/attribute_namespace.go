package html

import "strings"

// Blink keeps an attribute's namespace in its QualifiedName (Attribute,
// core/dom/attribute.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Node.Attributes is keyed by the qualified name alone, so an element cannot
// have two attributes of one qualified name in different namespaces.

// AttributeNamespace returns the namespace of the attribute name, "" for
// none.
func (n *Node) AttributeNamespace(name string) string {
	if namespace, ok := n.attributeNamespaces[name]; ok {
		return namespace
	}
	return n.defaultAttributeNamespace(name)
}

// defaultAttributeNamespace is the namespace of the attribute name when
// neither the XML parser nor a script recorded one: the one the HTML tree
// builder puts it in on an SVG or MathML element (foreignAttributeName), and
// the XMLNS namespace for a namespace declaration, which of an HTML
// document's foreign element is xmlns or xmlns:xlink alone.
func (n *Node) defaultAttributeNamespace(name string) string {
	switch {
	case !n.declaresNamespaces():
		return ""
	case name == xmlnsAttribute, name == xmlnsAttribute+":xlink",
		n.xmlnsDeclarations && strings.HasPrefix(name, xmlnsAttribute+":"):
		return xmlnsNamespaceURI
	}
	_, _, namespace := foreignAttributeName(n, name)
	return namespace
}

// SetAttributeNamespace sets the namespace of the attribute name, "" for
// none.
func (n *Node) SetAttributeNamespace(name, namespace string) {
	if namespace == n.defaultAttributeNamespace(name) {
		delete(n.attributeNamespaces, name)
		return
	}
	if n.attributeNamespaces == nil {
		n.attributeNamespaces = make(map[string]string)
	}
	n.attributeNamespaces[name] = namespace
}

// AttributeNameNS returns the qualified name of the attribute that has the
// local name in namespace, "" for none; an attribute's prefix does not count
// (Attribute::Matches, core/dom/attribute.h:105 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The local name of an attribute
// in no namespace is its whole name.
func (n *Node) AttributeNameNS(namespace, localName string) (string, bool) {
	if namespace == "" {
		if _, ok := n.Attributes[localName]; ok && n.AttributeNamespace(localName) == "" {
			return localName, true
		}
		return "", false
	}
	for name := range n.Attributes {
		if _, local := SplitQualifiedName(name); local == localName && n.AttributeNamespace(name) == namespace {
			return name, true
		}
	}
	return "", false
}

// RemoveAttribute removes the attribute name and its namespace.
func (n *Node) RemoveAttribute(name string) {
	delete(n.Attributes, name)
	delete(n.attributeNamespaces, name)
}

// recordAttributeNamespaces gives each prefixed attribute of node, a child of
// the current node, the namespace its prefix is declared as, which the
// attribute keeps wherever the element goes (XMLDocumentParser::
// StartElementNs, core/xml/parser/xml_document_parser.cc:1124 @
// feb46ee808abee961e9321277b70b55697d3f8ad). One whose prefix is not
// declared stays in no namespace.
func (p *Parser) recordAttributeNamespaces(node *Node) {
	for name := range node.Attributes {
		if prefix, _ := SplitQualifiedName(name); prefix != "" && prefix != xmlnsAttribute {
			if namespace := p.lookupNamespaceURI(node, prefix); namespace != "" {
				node.SetAttributeNamespace(name, namespace)
			}
		}
	}
}
