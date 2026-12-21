package js

import "testing"

// template.content is a DocumentFragment, and innerHTML sets and gets it
// (HTMLTemplateElement::content, core/html/html_template_element.cc:72-81;
// Element::SetInnerHTMLInternal, core/dom/element.cc:9522-9527 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTemplateContent(t *testing.T) {
	doc := parseHTML(t, `<div id="log"></div><div id="host"></div><template id="t"><p>a</p><b>b</b></template>`)
	doc.Scripts = append(doc.Scripts, `
		var out = [];
		var t = document.getElementById("t"), host = document.getElementById("host");
		out.push(t.childNodes.length, t.content.nodeType, t.content.childNodes.length, t.content === t.content);
		out.push(t.innerHTML, host.content === undefined, "content" in host);
		host.append(t.content.cloneNode(true));
		out.push(host.innerHTML, t.content.childNodes.length);
		t.innerHTML = "<i>c</i>";
		out.push(t.childNodes.length, t.content.firstChild.nodeName);
		host.textContent = "";
		host.appendChild(t.content);
		out.push(host.innerHTML, t.content.childNodes.length);
		document.getElementById("log").textContent = out.join("|");
	`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	want := `0|11|2|true|<p>a</p><b>b</b>|true|false|<p>a</p><b>b</b>|2|0|I|<i>c</i>|0`
	if got := getTextContent(doc.Root.ElementByID("log")); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// A <template> holds its contents as a host holds its shadow tree, so it
// cannot go into them (ContainerNode::EnsurePreInsertionValidity and
// IsHostIncludingInclusiveAncestorOfThis, core/dom/container_node.cc:213-238,
// Node::ContainsIncludingHostElements, core/dom/node.cc:1870-1883), a
// clone's contents included; document.importNode clones
// (core/dom/document.cc:1678-1718). All @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestTemplateContentHostAndImport(t *testing.T) {
	doc := parseHTML(t, `<div id="log"></div><div id="host"></div>`+
		`<div id="outer"><template id="t"><p><i></i></p></template></div>`)
	doc.Scripts = append(doc.Scripts, `
		var out = [];
		var host = document.getElementById("host"), outer = document.getElementById("outer");
		function insert(parent, child) {
			try { parent.appendChild(child); return "ok"; } catch (e) { return e.name; }
		}
		var t = document.getElementById("t"), copy = t.cloneNode(true);
		out.push(insert(t.content, t), insert(t.content.firstChild, outer), insert(copy.content, copy));
		out.push(insert(t.content, document.createElement("b")), t.innerHTML);
		out.push(Object.keys(t).indexOf("content") >= 0, Object.keys(host).indexOf("content") >= 0);

		out.push(document.importNode(t.content).childNodes.length);
		host.appendChild(document.importNode(t.content, true));
		out.push(host.childNodes.length, t.content.childNodes.length);
		var root = outer.attachShadow({mode: "open"});
		try { document.importNode(root, true); } catch (e) { out.push(e.name); }
		try { document.importNode(null); } catch (e) { out.push(e.name); }
		document.getElementById("log").textContent = out.join("|");
	`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	want := `HierarchyRequestError|HierarchyRequestError|HierarchyRequestError|ok|` +
		`<p><i></i></p><b></b>|true|false|0|2|2|NotSupportedError|TypeError`
	if got := getTextContent(doc.Root.ElementByID("log")); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
