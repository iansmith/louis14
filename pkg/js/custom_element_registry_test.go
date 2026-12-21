package js

import "testing"

// define upgrades the elements of the name that are in the document, in
// shadow-including tree order, and those inserted or created later
// (CustomElementRegistry::DefineInternal, core/html/custom/
// custom_element_registry.cc:141-262; CustomElementDefinition::Upgrade,
// custom_element_definition.cc:202-259 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCustomElementUpgrade(t *testing.T) {
	const markup = `<x-a id="1"><x-a id="2"></x-a></x-a><div><template shadowrootmode="open"><x-a id="3"></x-a></template></div>` +
		`<x-a id="4"></x-a><template id="t"><x-a id="5"></x-a></template><div id="to"></div>`
	const define = `
		class A extends HTMLElement {
			constructor() { super(); this.made = "m" + this.id; log(this.made); }
			hello() { return "hello " + this.id; }
		}
		var to = document.getElementById("to");
	`
	for _, tc := range []struct{ name, script, want string }{
		{"in the document", `customElements.define("x-a", A);
			var one = document.getElementById("1"); log(one.hello() + "," + one.made + "," + one.tagName + "," + (one instanceof A))`,
			"m1;m2;m3;m4;hello 1,m1,X-A,true;"},
		{"inserted", `document.querySelectorAll("x-a").forEach(function(e) { e.remove(); }); customElements.define("x-a", A);
			log("defined"); var copy = document.getElementById("t").content.cloneNode(true); log("cloned"); to.appendChild(copy); log(to.firstChild.hello())`,
			"m3;defined;cloned;m5;hello 5;"},
		{"innerHTML", `customElements.define("x-b", A); to.innerHTML = '<p><x-b id="6"></x-b></p>'`, "m6;"},
		{"moved", `customElements.define("x-b", A); to.innerHTML = '<x-b id="6"></x-b>'; to.append(to.firstChild)`, "m6;"},
		{"imported", `customElements.define("x-b", A); var d = document.createElement("div"); d.innerHTML = '<x-b id="6"></x-b>'; log("-");
			document.importNode(d, true)`, "-;m6;"},
		{"created", `customElements.define("x-b", A); var b = document.createElement("x-b"); log(b.hello() + "," + b.tagName);
			var c = new A(); log(c.tagName + "," + c.parentNode); to.appendChild(b)`, "m;hello ,X-B;m;X-B,null;"},
		{"created in a namespace", `customElements.define("x-b", A);
			log(document.createElementNS("http://www.w3.org/1999/xhtml", "x-b").hello()); log(typeof document.createElementNS("http://www.w3.org/2000/svg", "x-b").hello)`,
			"m;hello ;undefined;"},
		{"cloned", `customElements.define("x-b", A); to.innerHTML = '<x-b id="6"></x-b>'; log(to.firstChild.cloneNode(true).hello());
			log(typeof document.getElementById("t").content.cloneNode(true).firstChild.hello)`, "m6;m6;hello 6;undefined;"},
		{"cloned from a template", `customElements.define("x-b", A); var t = document.createElement("template"); t.innerHTML = '<p><x-b id="6"></x-b></p>';
			var p = t.content.firstChild, copy = p.cloneNode(true).cloneNode(true); log("-"); p.remove(); p.cloneNode(true); log("-");
			p.firstChild.remove(); to.append(copy); log("-"); copy.remove(); copy.cloneNode(true)`, "-;-;m6;-;m6;"},
		{"replacing", `customElements.define("x-b", class extends HTMLElement { constructor() { super(); log(this.parentNode.childNodes.length); } });
			var d = document.createElement("div"); to.innerHTML = "<i></i>"; document.getElementById("1").remove();
			var t = document.createElement("template"); t.innerHTML = "<x-b></x-b><x-b></x-b>";
			to.firstChild.replaceWith(t.content.firstChild); to.replaceChild(t.content.firstChild, to.firstChild)`, "1;1;"},
		{"several at once", `customElements.define("x-b", class extends HTMLElement { constructor() { super(); log(this.id); if (this.nextSibling) this.nextSibling.remove(); } });
			var t = document.createElement("template"); t.innerHTML = '<x-b id="6"></x-b><x-b id="7"></x-b>'; to.append(t.content)`, "6;7;"},
		{"properties", `customElements.define("x-b", class extends HTMLElement {
				constructor() { super(); this.value = 5; this.data = [1]; this.name = "n"; this.type = "t"; this.content = {}; }
				get src() { return "src"; } set poster(v) { log("poster " + v); } });
			var b = document.createElement("x-b"); b.poster = 1;
			log([b.value, b.data.length, b.name, b.type, typeof b.content, b.src].join());
			b.zeta = b.alpha = 1; delete b.zeta; b.zeta = 1; log(Object.keys(b).slice(-2).join()); b.foo = 1; log(["foo" in b, b.hasOwnProperty("foo"), Object.keys(b).indexOf("foo") >= 0, delete b.foo, "foo" in b, b.foo].join())`,
			"poster 1;5,1,n,t,object,src;alpha,zeta;true,true,true,true,false,;"},
		{"a nested definition", `class B extends HTMLElement { constructor() { super(); this.attachShadow({mode: "open"}).innerHTML = '<x-c id="7"></x-c>'; log("b"); } }
			to.innerHTML = "<x-b></x-b>"; customElements.define("x-c", A); customElements.define("x-b", B)`, "m7;b;"},
		{"SVG and other elements", `to.innerHTML = '<svg><x-b id="8"></x-b></svg><x-bb id="9"></x-bb>'; customElements.define("x-b", A)`, ""},
	} {
		if got := runMarkupScript(t, New(), markup, define+tc.script); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// What define and the HTMLElement constructor throw (ThrowIfInvalidName,
// CustomElementRegistry::DefineInternal; V8HTMLConstructor::
// HtmlConstructor, bindings/core/v8/v8_html_constructor.cc:46-148 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCustomElementErrors(t *testing.T) {
	got := runMarkupScript(t, New(), ``, `
		function err(f) { try { f(); log("ok"); } catch (e) { log(e.name); } }
		class A extends HTMLElement {}
		class B extends HTMLElement {}
		err(function() { new HTMLElement(); });
		err(function() { HTMLElement(); });
		err(function() { new A(); });
		err(function() { customElements.define("nohyphen", A); });
		err(function() { customElements.define("x-A", A); });
		err(function() { customElements.define("x-a", {}); });
		err(function() { customElements.define("x-a", "A"); });
		err(function() { customElements.define("x-a"); });
		err(function() { customElements.define("x-a", A); });
		err(function() { customElements.define("x-a", B); });
		err(function() { customElements.define("x-b", A); });
		log(customElements.get("x-a") === A);
		log(customElements.get("x-b") === undefined);
	`)
	if want := "TypeError;TypeError;TypeError;SyntaxError;SyntaxError;TypeError;TypeError;TypeError;ok;NotSupportedError;NotSupportedError;true;true;"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// An exception of a constructor is reported, and the page goes on; the
// element is not upgraded again (CustomElementDefinition::Upgrade).
func TestCustomElementConstructorThrows(t *testing.T) {
	doc := parseHTML(t, `<div id="log"></div><x-a></x-a><x-a></x-a>`)
	doc.Scripts = append(doc.Scripts, `
		var log = document.getElementById("log"), n = 0;
		customElements.define("x-a", class extends HTMLElement { constructor() { super(); if (++n == 1) throw new Error("no"); } });
		document.body.append(document.querySelector("x-a"));
		customElements.define("x-b", class extends HTMLElement { constructor() { return document.createElement("p"); } });
		customElements.define("x-c", class extends HTMLElement { constructor() { super(); this.innerHTML = "<p></p>"; } });
		log.append(n + "," + document.createElement("x-b").tagName + "," + document.createElement("x-c").childNodes.length);
	`)
	if err := New().Execute(doc); err == nil {
		t.Error("the exception was not reported")
	}
	if got := getTextContent(doc.Root.ElementByID("log")); got != "2,X-B,0" {
		t.Errorf("got %q", got)
	}
}
