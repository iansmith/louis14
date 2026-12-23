package html

import (
	"slices"
	"strconv"
	"strings"
)

// Namespace URIs of the attribute prefixes the parser's "adjust foreign
// attributes" step binds (xlink_names and xml_names kNamespaceURI), and of
// namespace declarations (xmlns_names kNamespaceURI).
const (
	XLinkNamespaceURI = "http://www.w3.org/1999/xlink"
	xmlNamespaceURI   = "http://www.w3.org/XML/1998/namespace"
	xmlnsNamespaceURI = "http://www.w3.org/2000/xmlns/"
)

// xmlnsAttribute is the attribute that declares an element's default
// namespace, and the prefix of the ones that declare a prefix (g_xmlns_atom).
const xmlnsAttribute = "xmlns"

// xmlnsDeclarationName is the name of the attribute that declares prefix, ""
// for the default namespace.
func xmlnsDeclarationName(prefix string) string {
	if prefix == "" {
		return xmlnsAttribute
	}
	return joinQualifiedName(xmlnsAttribute, prefix)
}

// SerializeXML returns the XML serialization of this node and its
// descendants: XMLSerializer.serializeToString. Mirrors
// MarkupAccumulator::SerializeNodes with SerializationType::kXml
// (core/editing/serializers/markup_accumulator.cc:698-788 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which implements
// https://w3c.github.io/DOM-Parsing/#xml-serializing-an-element-node.
//
// What html.Node does not model shapes the port: an attribute is a name in a
// map (attributes are written in name order; a namespaced attribute is
// recognised by its `xlink:` or `xml:` name on an element not parsed as
// HTML, as the parser's "adjust foreign attributes" step names them, and an
// `xmlns:` one is a declaration there), and names are stored in lower case
// (SVG and MathML names get their case back from the parser's adjustment
// tables). Comments, doctypes, CDATA sections and processing instructions are
// not nodes here.
func (n *Node) SerializeXML() string {
	a := markupAccumulator{}
	// The xml prefix is always bound (NamespaceContext's constructor adds
	// it, markup_accumulator.cc:91-95).
	a.serializeNodeWithNamespaces(n, namespaceContext{bindings: []namespaceBinding{{"xml", xmlNamespaceURI}}})
	return a.markup.String()
}

// markupAccumulator is the state of one XML serialization: Blink's
// MarkupAccumulator with its MarkupFormatter.
type markupAccumulator struct {
	markup strings.Builder
	// prefixIndex numbers the prefixes GeneratePrefix makes.
	prefixIndex int
}

// namespaceContext is what is in scope of the node being serialized
// (MarkupAccumulator::NamespaceContext, markup_accumulator.cc:89-172 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :91-174 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A child gets a copy
// (PushNamespaces).
type namespaceContext struct {
	// contextNamespace is the default namespace, "" for none.
	contextNamespace string
	// bindings are the prefixes in the order they were bound, a later
	// binding of a prefix replacing an earlier one.
	bindings []namespaceBinding
}

type namespaceBinding struct{ prefix, namespace string }

// add binds prefix (NamespaceContext::Add). The bindings are clipped, so the
// context this one was copied from is left alone.
func (c *namespaceContext) add(prefix, namespace string) {
	c.bindings = append(slices.Clip(c.bindings), namespaceBinding{prefix, namespace})
}

// lookup returns the namespace prefix is bound to, and whether it is bound
// (LookupNamespaceUri).
func (c *namespaceContext) lookup(prefix string) (string, bool) {
	for _, b := range slices.Backward(c.bindings) {
		if b.prefix == prefix {
			return b.namespace, true
		}
	}
	return "", false
}

// preferredPrefix returns the prefix to write for namespace, preferred if it
// can be, or "" when one has to be generated
// (MarkupAccumulator::RetrievePreferredPrefixString,
// markup_accumulator.cc:530-572 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :534-576 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *namespaceContext) preferredPrefix(namespace, preferred string) string {
	current, bound := c.lookup(preferred)
	if preferred != "" && bound && current == namespace {
		return preferred
	}
	for _, b := range slices.Backward(c.bindings) {
		if b.namespace != namespace {
			continue
		}
		if now, _ := c.lookup(b.prefix); now == namespace {
			return b.prefix
		}
	}
	if !bound {
		return preferred
	}
	return ""
}

// serializeNodeWithNamespaces serializes node in context, its parent's
// (MarkupAccumulator::SerializeNodesWithNamespaces,
// markup_accumulator.cc:698-763 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :703-768 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (a *markupAccumulator) serializeNodeWithNamespaces(node *Node, context namespaceContext) {
	switch node.Type {
	case TextNode:
		// kEntityMaskInPcdata (MarkupFormatter::EntityMaskForText,
		// markup_formatter.cc:394-397).
		a.markup.WriteString(escapeHTML(node.Text))
		return
	case PseudoElementNode:
		return
	case DocumentFragmentNode, ShadowRootNode:
		a.serializeChildren(node, context)
		return
	}
	if node.isDocumentNode() {
		a.serializeChildren(node, context)
		return
	}

	attrs := sortedAttributeNames(node)
	name, ignoreNamespaceDefinitionAttribute := a.appendStartTagOpen(node, attrs, &context)

	// MarkupAccumulator::AppendElement's attribute loop (:258-274) and
	// AppendAttributeAsXmlWithNamespace (:421-471).
	for _, attr := range attrs {
		value := node.Attributes[attr]
		if attr == xmlnsAttribute {
			// Drop xmlns= only if it's inconsistent with the element's
			// namespace, and only where it is a declaration: the parsers
			// put a foreign or XML element's xmlns in the XMLNS namespace
			// and leave an HTML element's in none
			// (MatchesDefaultNsDeclaration by kNamespaceUri,
			// markup_accumulator.cc:67-84 @ a9f50e52).
			if ignoreNamespaceDefinitionAttribute && node.declaresNamespaces() && value != node.NamespaceURI() {
				continue
			}
			a.appendAttribute(attr, value)
			continue
		}
		prefix, local, namespace := foreignAttributeName(node, attr)
		if namespace == "" {
			a.appendAttribute(xmlAttributeLocalName(node, attr), value)
			continue
		}
		candidate := context.preferredPrefix(namespace, prefix)
		if candidate == "" {
			candidate = a.generatePrefix(&context, namespace)
			a.appendAttribute(xmlnsDeclarationName(candidate), namespace)
		} else if _, bound := context.lookup(candidate); !bound {
			// ShouldAddNamespaceAttribute and AppendNamespace: a prefix not
			// yet bound is declared here.
			context.add(candidate, namespace)
			a.appendAttribute(xmlnsDeclarationName(candidate), namespace)
		}
		a.appendAttribute(joinQualifiedName(candidate, local), value)
	}

	// MarkupFormatter::AppendStartTagClose and ShouldSelfClose
	// (markup_formatter.cc:358-366, :435-444): an element with no children
	// self-closes, unless it is an HTML element that takes an end tag.
	if len(node.ContentContainer().Children) == 0 {
		switch {
		case node.NamespaceURI() != XHTMLNamespaceURI:
			a.markup.WriteString("/>")
			return
		case isVoidElement(node.TagName):
			// XHTML 1.0 <-> HTML compatibility.
			a.markup.WriteString(" />")
			return
		}
	}
	a.markup.WriteByte('>')
	a.serializeChildren(node, context)
	a.markup.WriteString("</" + name + ">")
}

// declaresNamespaces reports whether the element's xmlns and xmlns:*
// attributes are namespace declarations: the XML parser's elements and
// foreign ones.
func (n *Node) declaresNamespaces() bool {
	return n.xmlnsDeclarations || n.namespaceURI != ""
}

// appendStartTagOpen writes element's `<name`, with the xmlns attribute it
// needs, and updates context for the element's attributes and children. It
// returns the name written, for the end tag, and whether an xmlns attribute
// of the element's own that disagrees with its namespace is to be dropped
// (MarkupAccumulator::AppendStartTagOpen, markup_accumulator.cc:286-405 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :289 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (a *markupAccumulator) appendStartTagOpen(element *Node, attrs []string, context *namespaceContext) (name string, ignoreNamespaceDefinitionAttribute bool) {
	// RecordNamespaceInformation (:116-134 @ a9f50e52, :118-136 @ feb46ee8):
	// the element's xmlns:prefix declarations are in scope for it and its subtree, and its xmlns
	// attribute is its local default namespace.
	if element.declaresNamespaces() {
		for _, attr := range attrs {
			if prefix, ok := strings.CutPrefix(attr, xmlnsAttribute+":"); ok {
				context.add(prefix, element.Attributes[attr])
			}
		}
	}
	localDefault, hasLocalDefault := element.Attributes[xmlnsAttribute]

	open := func(prefix string) string {
		name := joinQualifiedName(prefix, xmlLocalName(element))
		a.markup.WriteByte('<')
		a.markup.WriteString(name)
		return name
	}
	// InheritLocalDefaultNamespace: the context namespace is changed to the
	// declared default, rather than the element's own namespace.
	inheritLocalDefault := func() {
		if hasLocalDefault {
			context.contextNamespace = localDefault
		}
	}

	ns := element.NamespaceURI()
	// The context namespace gives the element its namespace: the prefix, if
	// any, is dropped.
	if context.contextNamespace == ns {
		return open(""), hasLocalDefault
	}

	prefix := element.prefix
	if ns != "" && (prefix != "" || !hasLocalDefault || ns != localDefault) {
		if candidate := context.preferredPrefix(ns, prefix); candidate != "" {
			if _, bound := context.lookup(candidate); bound {
				name = open(candidate)
				if localDefault != xmlNamespaceURI {
					inheritLocalDefault()
				}
				return name, false
			}
		}
	}

	if prefix != "" {
		if _, taken := element.Attributes[xmlnsDeclarationName(prefix)]; taken {
			prefix = a.generatePrefix(context, ns)
		} else {
			context.add(prefix, ns)
		}
		name = open(prefix)
		a.appendAttribute(xmlnsDeclarationName(prefix), ns)
		inheritLocalDefault()
		return name, false
	}

	context.contextNamespace = ns
	name = open("")
	ignoreNamespaceDefinitionAttribute = !hasLocalDefault || localDefault != ns
	if ignoreNamespaceDefinitionAttribute {
		a.appendAttribute(xmlnsAttribute, ns)
	}
	return name, ignoreNamespaceDefinitionAttribute
}

func (a *markupAccumulator) serializeChildren(node *Node, context namespaceContext) {
	for _, child := range node.ContentContainer().Children {
		a.serializeNodeWithNamespaces(child, context)
	}
}

// appendAttribute writes ` name="value"` (MarkupFormatter::AppendAttribute,
// markup_formatter.cc:253-267), the value with kEntityMaskInAttributeValue:
// the HTML attribute escapes plus tab, line feed and carriage return
// (markup_formatter.h:58-60).
func (a *markupAccumulator) appendAttribute(name, value string) {
	a.markup.WriteByte(' ')
	a.markup.WriteString(name)
	a.markup.WriteString(`="`)
	a.markup.WriteString(xmlAttributeValueReplacer.Replace(escapeAttr(value)))
	a.markup.WriteByte('"')
}

var xmlAttributeValueReplacer = strings.NewReplacer("\t", "&#9;", "\n", "&#10;", "\r", "&#13;")

// generatePrefix binds to namespace a prefix not yet bound in context, ns1,
// ns2, …, and returns it (MarkupAccumulator::GeneratePrefix,
// markup_accumulator.cc:584-599 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :588-602 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (a *markupAccumulator) generatePrefix(context *namespaceContext, namespace string) string {
	for {
		a.prefixIndex++
		prefix := "ns" + strconv.Itoa(a.prefixIndex)
		if _, bound := context.lookup(prefix); !bound {
			context.add(prefix, namespace)
			return prefix
		}
	}
}

// foreignAttributeName splits an attribute of element that the parser's
// "adjust foreign attributes" step puts in a namespace into its prefix,
// local name and namespace (HTML §13.2.6.5; AdjustForeignAttributes,
// core/html/parser/html_tree_builder.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Any other attribute, and every
// attribute of an HTML element the HTML parser or a script made, is in no
// namespace; so is an xmlns: declaration here, which is written as it stands.
func foreignAttributeName(element *Node, name string) (prefix, local, namespace string) {
	if !element.declaresNamespaces() {
		return "", name, ""
	}
	prefix, local, ok := strings.Cut(name, ":")
	if !ok {
		return "", name, ""
	}
	switch prefix {
	case "xlink":
		switch local {
		case "actuate", "arcrole", "href", "role", "show", "title", "type":
			return prefix, local, XLinkNamespaceURI
		}
	case "xml":
		switch local {
		case "lang", "space":
			return prefix, local, xmlNamespaceURI
		}
	}
	return "", name, ""
}

// xmlLocalName is element's local name as the parser created it: an SVG
// element's name has the case of the "adjust SVG tag name" table.
func xmlLocalName(element *Node) string {
	if element.namespaceURI == SVGNamespaceURI {
		if name, ok := svgTagNameCase[element.TagName]; ok {
			return name
		}
	}
	return element.LocalName()
}

// xmlAttributeLocalName is the name of element's attribute attr as the
// parser created it: "adjust SVG attributes" and "adjust MathML attributes".
func xmlAttributeLocalName(element *Node, attr string) string {
	switch element.namespaceURI {
	case SVGNamespaceURI:
		if name, ok := svgAttributeNameCase[attr]; ok {
			return name
		}
	case MathMLNamespaceURI:
		if attr == "definitionurl" {
			return "definitionURL"
		}
	}
	return attr
}

// svgTagNameCase is the parser's SVG element name adjustment (HTML
// §13.2.6.5 "any other start tag" in foreign content; Blink builds it from
// svg_names in AdjustSVGTagNameCase, html_tree_builder.cc). The tokenizer
// lower-cases every name and Node.TagName keeps that form.
var svgTagNameCase = map[string]string{
	"altglyph":            "altGlyph",
	"altglyphdef":         "altGlyphDef",
	"altglyphitem":        "altGlyphItem",
	"animatecolor":        "animateColor",
	"animatemotion":       "animateMotion",
	"animatetransform":    "animateTransform",
	"clippath":            "clipPath",
	"feblend":             "feBlend",
	"fecolormatrix":       "feColorMatrix",
	"fecomponenttransfer": "feComponentTransfer",
	"fecomposite":         "feComposite",
	"feconvolvematrix":    "feConvolveMatrix",
	"fediffuselighting":   "feDiffuseLighting",
	"fedisplacementmap":   "feDisplacementMap",
	"fedistantlight":      "feDistantLight",
	"fedropshadow":        "feDropShadow",
	"feflood":             "feFlood",
	"fefunca":             "feFuncA",
	"fefuncb":             "feFuncB",
	"fefuncg":             "feFuncG",
	"fefuncr":             "feFuncR",
	"fegaussianblur":      "feGaussianBlur",
	"feimage":             "feImage",
	"femerge":             "feMerge",
	"femergenode":         "feMergeNode",
	"femorphology":        "feMorphology",
	"feoffset":            "feOffset",
	"fepointlight":        "fePointLight",
	"fespecularlighting":  "feSpecularLighting",
	"fespotlight":         "feSpotLight",
	"fetile":              "feTile",
	"feturbulence":        "feTurbulence",
	"foreignobject":       "foreignObject",
	"glyphref":            "glyphRef",
	"lineargradient":      "linearGradient",
	"radialgradient":      "radialGradient",
	"textpath":            "textPath",
}

// svgAttributeNameCase is the parser's "adjust SVG attributes" table (HTML
// §13.2.6.5; AdjustSVGAttributes, html_tree_builder.cc).
var svgAttributeNameCase = map[string]string{
	"attributename":       "attributeName",
	"attributetype":       "attributeType",
	"basefrequency":       "baseFrequency",
	"baseprofile":         "baseProfile",
	"calcmode":            "calcMode",
	"clippathunits":       "clipPathUnits",
	"diffuseconstant":     "diffuseConstant",
	"edgemode":            "edgeMode",
	"filterunits":         "filterUnits",
	"glyphref":            "glyphRef",
	"gradienttransform":   "gradientTransform",
	"gradientunits":       "gradientUnits",
	"kernelmatrix":        "kernelMatrix",
	"kernelunitlength":    "kernelUnitLength",
	"keypoints":           "keyPoints",
	"keysplines":          "keySplines",
	"keytimes":            "keyTimes",
	"lengthadjust":        "lengthAdjust",
	"limitingconeangle":   "limitingConeAngle",
	"markerheight":        "markerHeight",
	"markerunits":         "markerUnits",
	"markerwidth":         "markerWidth",
	"maskcontentunits":    "maskContentUnits",
	"maskunits":           "maskUnits",
	"numoctaves":          "numOctaves",
	"pathlength":          "pathLength",
	"patterncontentunits": "patternContentUnits",
	"patterntransform":    "patternTransform",
	"patternunits":        "patternUnits",
	"pointsatx":           "pointsAtX",
	"pointsaty":           "pointsAtY",
	"pointsatz":           "pointsAtZ",
	"preservealpha":       "preserveAlpha",
	"preserveaspectratio": "preserveAspectRatio",
	"primitiveunits":      "primitiveUnits",
	"refx":                "refX",
	"refy":                "refY",
	"repeatcount":         "repeatCount",
	"repeatdur":           "repeatDur",
	"requiredextensions":  "requiredExtensions",
	"requiredfeatures":    "requiredFeatures",
	"specularconstant":    "specularConstant",
	"specularexponent":    "specularExponent",
	"spreadmethod":        "spreadMethod",
	"startoffset":         "startOffset",
	"stddeviation":        "stdDeviation",
	"stitchtiles":         "stitchTiles",
	"surfacescale":        "surfaceScale",
	"systemlanguage":      "systemLanguage",
	"tablevalues":         "tableValues",
	"targetx":             "targetX",
	"targety":             "targetY",
	"textlength":          "textLength",
	"viewbox":             "viewBox",
	"viewtarget":          "viewTarget",
	"xchannelselector":    "xChannelSelector",
	"ychannelselector":    "yChannelSelector",
	"zoomandpan":          "zoomAndPan",
}
