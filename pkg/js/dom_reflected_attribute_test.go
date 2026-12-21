package js

import "testing"

// name is a reflected attribute of the HTML interfaces whose IDL has
// `[CEReactions, Reflect] attribute DOMString name`, and content of
// HTMLMetaElement (core/html/html_meta_element.idl:25-27,
// forms/html_input_element.idl:59 and the others under core/html @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An element without the member
// keeps a property of that name as script's own.
func TestNameAndContentAreReflected(t *testing.T) {
	const markup = `<input id="i" name="g"><meta id="m" name="n" content="c"><div id="d" name="dn" content="dc"></div><template id="t"></template>`
	for _, tc := range []struct{ name, script, want string }{
		{"the parsed attribute", `var i = document.getElementById("i"); log(i.name + "," + ("name" in i));
			i.name = "h"; log(i.getAttribute("name") + "," + i.name)`, "g,true;h,h;"},
		{"every interface with name", `var tags = ["a", "button", "details", "embed", "fieldset", "form", "frame", "iframe", "img", "map",
				"object", "output", "param", "select", "slot", "textarea"], bad = [];
			tags.forEach(function(tag) {
				var e = document.createElement(tag), empty = e.name;
				e.name = "x";
				if (empty !== "" || e.getAttribute("name") !== "x" || e.name !== "x" || !("name" in e)) bad.push(tag);
			});
			log(bad.join())`, ";"},
		{"content of meta", `var m = document.getElementById("m"); log(m.name + "," + m.content + "," + ("content" in m));
			m.content = "z"; m.name = "o"; log(m.getAttribute("content") + "," + m.content + "," + m.getAttribute("name"));
			var n = document.createElement("meta"); log(n.content === "")`, "n,c,true;z,z,o;true;"},
		{"an element without the members", `var d = document.getElementById("d"); log(d.name + "," + d.content + "," + ("name" in d) + "," + ("content" in d));
			d.name = "q"; d.content = "r"; log(d.name + "," + d.content + "," + d.getAttribute("name") + "," + d.getAttribute("content"))`,
			"undefined,undefined,false,false;q,r,dn,dc;"},
		{"a node that is not an HTML element", `var g = document.createElementNS("http://www.w3.org/2000/svg", "g"), text = document.createTextNode("t");
			g.name = 1; g.content = 2; text.name = 3; text.content = 4;
			log([g.name, g.content, g.hasAttribute("name"), g.hasAttribute("content"), text.name, text.content].join())`, "1,2,false,false,3,4;"},
		{"content of template", `var t = document.getElementById("t"); t.content = "z";
			log(t.content.nodeType + "," + t.hasAttribute("content"))`, "11,false;"},
	} {
		if got := runMarkupScript(t, New(), markup, tc.script); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
