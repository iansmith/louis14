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
