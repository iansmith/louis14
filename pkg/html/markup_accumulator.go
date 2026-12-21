package html

import (
	"maps"
	"strconv"
	"strings"
)

// Namespace URIs of the attribute prefixes the parser's "adjust foreign
// attributes" step binds (xlink_names and xml_names kNamespaceURI).
const (
	XLinkNamespaceURI = "http://www.w3.org/1999/xlink"
	xmlNamespaceURI   = "http://www.w3.org/XML/1998/namespace"
)

// xmlnsAttribute is the attribute that declares an element's default
// namespace, and the prefix of the ones that declare a prefix (g_xmlns_atom).
const xmlnsAttribute = "xmlns"

// SerializeXML returns the XML serialization of this node and its
// descendants: XMLSerializer.serializeToString. Mirrors
// MarkupAccumulator::SerializeNodes with SerializationType::kXml
// (core/editing/serializers/markup_accumulator.cc:698-788 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which implements
// https://w3c.github.io/DOM-Parsing/#xml-serializing-an-element-node.
//
// What html.Node does not model shapes the port: an element has no prefix
// (the prefixed-element branches of AppendStartTagOpen are absent), an
// attribute is a name in a map (attributes are written in name order, and
// a namespaced attribute is recognised by its `xlink:`, `xml:` or `xmlns:`
// name on a foreign element, as the parser's "adjust foreign attributes"
// step names them), and names are stored in lower case (SVG and MathML
// names get their case back from the parser's adjustment tables). Comments,
// doctypes, CDATA sections and processing instructions are not nodes here.
func (n *Node) SerializeXML() string {
	a := markupAccumulator{}
	// The xml prefix is always bound (NamespaceContext's constructor adds
	// it, markup_accumulator.cc:91-95).
	a.serializeNodeWithNamespaces(n, "", map[string]string{"xml": xmlNamespaceURI})
	return a.markup.String()
}

// markupAccumulator is the state of one XML serialization: Blink's
// MarkupAccumulator with its MarkupFormatter.
type markupAccumulator struct {
	markup strings.Builder
	// prefixIndex numbers the prefixes GeneratePrefix makes.
	prefixIndex int
}

// serializeNodeWithNamespaces serializes node, whose parent's default
// namespace is contextNamespace and whose in-scope prefixes map to the
// namespaces in prefixes (MarkupAccumulator::SerializeNodesWithNamespaces
// over a NamespaceContext, markup_accumulator.cc:698-782).
func (a *markupAccumulator) serializeNodeWithNamespaces(node *Node, contextNamespace string, prefixes map[string]string) {
	switch node.Type {
	case TextNode:
		// kEntityMaskInPcdata (MarkupFormatter::EntityMaskForText,
		// markup_formatter.cc:394-397).
		a.markup.WriteString(escapeHTML(node.Text))
		return
	case PseudoElementNode:
		return
	case DocumentFragmentNode, ShadowRootNode:
		a.serializeChildren(node, contextNamespace, prefixes)
		return
	}
	if node.isDocumentNode() {
		a.serializeChildren(node, contextNamespace, prefixes)
		return
	}

	// NamespaceContext::RecordNamespaceInformation (markup_accumulator.cc:
	// 106-127): the element's xmlns:prefix attributes are in scope for it
	// and its subtree, and its xmlns attribute is its local default
	// namespace.
	foreign := node.namespaceURI != ""
	localDefaultNamespace, hasLocalDefaultNamespace := node.Attributes[xmlnsAttribute]
	names := sortedAttributeNames(node)
	if foreign {
		// Only a foreign element's attributes are in a namespace, so only
		// it binds prefixes: its own, and those its attributes need.
		prefixes = maps.Clone(prefixes)
		for _, name := range names {
			if prefix, ok := strings.CutPrefix(name, xmlnsAttribute+":"); ok {
				prefixes[prefix] = node.Attributes[name]
			}
		}
	}

	// MarkupAccumulator::AppendStartTagOpen (markup_accumulator.cc:286-405)
	// for an element with no prefix.
	ns := node.NamespaceURI()
	name := xmlLocalName(node)
	a.markup.WriteByte('<')
	a.markup.WriteString(name)
	ignoreNamespaceDefinitionAttribute := false
	if contextNamespace == ns {
		ignoreNamespaceDefinitionAttribute = hasLocalDefaultNamespace
	} else {
		contextNamespace = ns
		if !hasLocalDefaultNamespace || localDefaultNamespace != ns {
			ignoreNamespaceDefinitionAttribute = true
			a.appendAttribute(xmlnsAttribute, ns)
		}
	}

	// MarkupAccumulator::AppendElement's attribute loop (:258-274) and
	// AppendAttributeAsXmlWithNamespace (:421-471).
	for _, attr := range names {
		value := node.Attributes[attr]
		if attr == xmlnsAttribute {
			// Drop xmlns= only if it's inconsistent with the element's
			// namespace, and only where it is a declaration: the parser
			// puts a foreign element's xmlns in the XMLNS namespace and
			// leaves an HTML element's in none (MatchesDefaultNsDeclaration
			// by kNamespaceUri, markup_accumulator.cc:67-84 @ a9f50e52).
			if ignoreNamespaceDefinitionAttribute && foreign && value != ns {
				continue
			}
			a.appendAttribute(attr, value)
			continue
		}
		prefix, local, namespace := foreignAttributeName(node, attr)
		if namespace != "" && prefixes[prefix] != namespace {
			// ShouldAddNamespaceAttribute: the prefix is not bound to the
			// attribute's namespace. A prefix bound to another namespace
			// is replaced by a generated one.
			if _, bound := prefixes[prefix]; bound {
				prefix = a.generatePrefix(prefixes)
			}
			prefixes[prefix] = namespace
			a.appendAttribute(xmlnsAttribute+":"+prefix, namespace)
			attr = prefix + ":" + local
		} else if namespace == "" {
			attr = xmlAttributeLocalName(node, attr)
		}
		a.appendAttribute(attr, value)
	}

	// MarkupFormatter::AppendStartTagClose and ShouldSelfClose
	// (markup_formatter.cc:358-366, :435-444): an element with no children
	// self-closes, unless it is an HTML element that takes an end tag.
	if len(node.ContentContainer().Children) == 0 {
		switch {
		case foreign:
			a.markup.WriteString("/>")
		case isVoidElement(node.TagName):
			// XHTML 1.0 <-> HTML compatibility.
			a.markup.WriteString(" />")
		default:
			a.markup.WriteString("></" + name + ">")
		}
		return
	}
	a.markup.WriteByte('>')
	a.serializeChildren(node, contextNamespace, prefixes)
	a.markup.WriteString("</" + name + ">")
}

func (a *markupAccumulator) serializeChildren(node *Node, contextNamespace string, prefixes map[string]string) {
	for _, child := range node.ContentContainer().Children {
		a.serializeNodeWithNamespaces(child, contextNamespace, prefixes)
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

// generatePrefix returns a prefix no namespace in scope is bound to: ns1,
// ns2, … (MarkupAccumulator::GeneratePrefix, markup_accumulator.cc:584-599).
func (a *markupAccumulator) generatePrefix(prefixes map[string]string) string {
	for {
		a.prefixIndex++
		prefix := "ns" + strconv.Itoa(a.prefixIndex)
		if _, bound := prefixes[prefix]; !bound {
			return prefix
		}
	}
}

// foreignAttributeName splits an attribute of element that the parser's
// "adjust foreign attributes" step puts in a namespace into its prefix,
// local name and namespace (HTML §13.2.6.5; AdjustForeignAttributes,
// core/html/parser/html_tree_builder.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Any other attribute, and every
// attribute of an HTML element, is in no namespace; so is an xmlns:
// declaration here, which is written as it stands.
func foreignAttributeName(element *Node, name string) (prefix, local, namespace string) {
	if element.namespaceURI == "" {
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
	return element.TagName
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
