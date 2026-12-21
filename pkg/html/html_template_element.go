package html

// IsHTMLTemplateElement reports whether n is an HTML <template> element
// (IsA<HTMLTemplateElement>, core/html/html_template_element.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) IsHTMLTemplateElement() bool {
	return n.HasHTMLTagName("template")
}

// TemplateContent returns the template contents of n, a <template>: a
// document fragment that is in no tree, so nothing in it is styled, loaded
// or found by a walk of the document. nil for any other node. Mirrors
// HTMLTemplateElement::content (core/html/html_template_element.cc:72-81 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which makes it when first asked
// for, too; its inert template document is not modelled.
func (n *Node) TemplateContent() *Node {
	if !n.IsHTMLTemplateElement() {
		return nil
	}
	if n.templateContent == nil {
		n.setTemplateContent(&Node{Type: DocumentFragmentNode})
	}
	return n.templateContent
}

// IsTemplateContent reports whether n is the contents of a <template>
// (DocumentFragment::IsTemplateContent).
func (n *Node) IsTemplateContent() bool { return n.templateHost != nil }

// setTemplateContent makes content the template contents of n.
func (n *Node) setTemplateContent(content *Node) {
	content.templateHost = n
	n.templateContent = content
}

// ContainsIncludingHostElements reports whether n is other or an ancestor of
// it, a shadow root's parent being its host and that of template contents
// their <template>. Mirrors Node::ContainsIncludingHostElements
// (core/dom/node.cc:1870-1883 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) ContainsIncludingHostElements(other *Node) bool {
	for other != nil {
		if other == n {
			return true
		}
		if other.templateHost != nil {
			other = other.templateHost
		} else {
			other = other.ParentOrShadowHostNode()
		}
	}
	return false
}

// ContentContainer is the node whose children the markup inside n makes, in
// innerHTML and in a serialization of n: its TemplateContent for a
// <template>, n itself for any other node. Mirrors the template step of
// Element::SetInnerHTMLInternal (core/dom/element.cc:9524-9526 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and of the HTML fragment
// serialization algorithm (HTML 13.3).
func (n *Node) ContentContainer() *Node {
	if content := n.TemplateContent(); content != nil {
		return content
	}
	return n
}
