// XMLSerializer writes an attribute by its namespace (MarkupAccumulator::
// AppendAttributeAsXmlWithNamespace, core/editing/serializers/
// markup_accumulator.cc:425-475 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// Attributes are set in name order: louis14 keeps no other one.
var SVG = "http://www.w3.org/2000/svg", XL = "http://www.w3.org/1999/xlink", XML = "http://www.w3.org/XML/1998/namespace", XMLNS = "http://www.w3.org/2000/xmlns/";

function show(name, e) {
  log(name + ": " + new XMLSerializer().serializeToString(e));
}

function el(tag, namespace, attribute, value) {
  var e = document.createElement(tag);
  e.setAttributeNS(namespace, attribute, value);
  return e;
}

function use(namespace, attribute) {
  var e = document.createElementNS(SVG, "use");
  e.setAttributeNS(namespace, attribute, "#a");
  return e;
}

show("xlink without a prefix", use(XL, "href"));
show("xlink with its prefix", use(XL, "xlink:href"));
show("xlink with another prefix", use(XL, "xl:href"));
var plain = document.createElementNS(SVG, "use");
plain.setAttribute("xlink:href", "#a");
show("xlink name in no namespace", plain);

var parent = el("div", "urn:x", "p:a", "1");
show("prefix to declare", parent);
parent.appendChild(el("b", "urn:x", "p:b", "2"));
show("prefix declared above", parent);
show("no prefix", el("div", "urn:x", "a", "1"));
show("xml", el("div", XML, "lang", "en"));

var declared = el("div", XMLNS, "xmlns:q", "urn:q");
declared.setAttributeNS("urn:q", "z:b", "2");
show("declaration attribute", declared);
var undeclared = document.createElement("div");
undeclared.setAttribute("xmlns:q", "urn:q");
undeclared.setAttributeNS("urn:q", "z:b", "2");
show("xmlns name in no namespace", undeclared);
