package js

import (
	"errors"
	"testing"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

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

// A member of the class of a custom element, or of a class it extends, hides
// the built-in member of that name: the built-in ones are on
// HTMLElement.prototype and its prototypes, behind the class's own
// (V8HTMLConstructor::HtmlConstructor sets the wrapper's prototype to
// new.target's, bindings/core/v8/v8_html_constructor.cc:150-170 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCustomElementClassOverridesBuiltInMembers(t *testing.T) {
	const markup = `<x-o id="parsed"></x-o><div id="plain"></div>`
	const define = `
		class Base extends HTMLElement {
			focus() { log("focus " + this.tagName); return 7; }
			get id() { return "mine"; }
			set className(v) { log("class " + v); }
		}
		class Derived extends Base {
			blur() { log("blur"); }
			get textContent() { return "text"; }
			set textContent(v) { log("text " + v); }
		}
		customElements.define("x-o", Derived);
		var el = document.createElement("x-o");
	`
	for _, tc := range []struct{ name, script, want string }{
		{"methods", `log(el.focus()); el.blur(); document.getElementById("parsed").focus()`, "focus X-O;7;blur;focus X-O;"},
		{"accessors", `el.setAttribute("id", "attr"); log(el.id); el.id = "set"; log(el.getAttribute("id"));
			el.className = "k"; log(el.getAttribute("class") + "," + el.className);
			el.textContent = "t"; log(el.textContent + "," + el.childNodes.length)`,
			"mine;attr;class k;null,undefined;text t;text,0;"},
		{"own properties", `log(el.hasOwnProperty("focus") + "," + ("focus" in el)); el.focus = 5; log(el.focus + "," + el.hasOwnProperty("focus"));
			delete el.focus; log(el.focus())`, "false,true;5,true;focus X-O;7;"},
		{"the other members", `el.setAttribute("a", "1"); log(el.getAttribute("a") + "," + el.tagName);
			var plain = document.getElementById("plain"); plain.focus(); plain.id = "p2"; log(plain.id)`, "1,X-O;p2;"},
		{"super", `customElements.define("x-s", class extends HTMLElement {
				setAttribute(n, v) { log("set " + n); super.setAttribute(n, v + "!"); }
				get id() { return super.id + "?"; }
				get tagName() { return super.tagName.toLowerCase(); }
				hello() { return typeof super.hello + "," + typeof super.value; } });
			var s = document.createElement("x-s"); s.setAttribute("id", "i");
			log([s.getAttribute("id"), s.id, s.tagName, s.hello(), typeof HTMLElement.prototype.setAttribute, s instanceof HTMLElement].join())`,
			"set id;i!,i!?,x-s,undefined,undefined,undefined,true;"},
		{"not the members of Object.prototype", `Object.prototype.getAttribute = function() { return "object"; };
			el.setAttribute("a", "1"); log(el.getAttribute("a"))`, "1;"},
		{"a prototype changed later", `Base.prototype.remove = function() { log("remove"); }; el.remove();
			delete Base.prototype.focus; el.focus(); log("built-in")`, "remove;built-in;"},
	} {
		if got := runMarkupScript(t, New(), markup, define+tc.script); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// An element whose constructor never reached HTMLElement's has no class
// prototype: a member of Object.prototype does not hide a built-in one.
func TestFailedCustomElementKeepsBuiltInMembers(t *testing.T) {
	doc := parseHTML(t, `<div id="log"></div>`)
	doc.Scripts = append(doc.Scripts, `
		Object.prototype.getAttribute = function() { return "object"; };
		customElements.define("x-f", class extends HTMLElement { constructor() { return document.createElement("p"); } });
		var f = document.createElement("x-f"); f.setAttribute("a", "1");
		document.getElementById("log").append(f.tagName + "," + f.getAttribute("a"));
	`)
	if err := New().Execute(doc); err == nil {
		t.Error("the exception was not reported")
	}
	if got := getTextContent(doc.Root.ElementByID("log")); got != "X-F,1" {
		t.Errorf("got %q", got)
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

// A constructor that calls itself without end is one that throws: it is
// reported, and the script that made the element goes on, as in Chrome 159.
func TestCustomElementConstructorOverflowsTheStack(t *testing.T) {
	doc := parseHTML(t, `<div id="log"></div><x-a></x-a>`)
	doc.Scripts = append(doc.Scripts, `
		var log = document.getElementById("log");
		Promise.resolve().then(function () { log.append(",job"); });
		customElements.define("x-a", class extends HTMLElement { constructor() { super(); (function f() { return f() + 1; })(); } });
		log.append(document.createElement("x-a").tagName);
	`)
	err := New().Execute(doc)
	var overflow *goja.StackOverflowError
	if !errors.As(err, &overflow) {
		t.Errorf("Execute error = %v, want a stack overflow", err)
	}
	if got := getTextContent(doc.Root.ElementByID("log")); got != "X-A,job" {
		t.Errorf("got %q", got)
	}
}

// Range.surroundContents is [CEReactions] (core/dom/range.idl:48 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a newParent it upgrades is
// constructed when the whole method is done, with the contents in it and the
// range around it. A call that is not inside that scope, a constructor's own
// appendChild included, still upgrades before it returns.
func TestCustomElementReactionsSurroundContents(t *testing.T) {
	const markup = `<div id="to"><i></i><b></b></div>`
	const setup = `
		var to = document.getElementById("to"), range = document.createRange();
		range.setStart(to, 0); range.setEnd(to, 2);
		var wrapper = document.createElement("x-w"), inner = document.createElement("x-i"), late = document.createElement("x-i");
		customElements.define("x-i", class extends HTMLElement { constructor() { super(); log("inner"); } });
	`
	for _, tc := range []struct{ name, script, want string }{
		{"surroundContents", `customElements.define("x-w", class extends HTMLElement { constructor() { super();
				log([this.childNodes.length, this.parentNode.id, range.startContainer.id, range.startOffset, range.endOffset].join()); } });
			range.surroundContents(wrapper); log("returned")`, "2,to,to,0,1;returned;"},
		{"a constructor's appendChild", `customElements.define("x-w", class extends HTMLElement { constructor() { super(); this.appendChild(inner); log("appended"); } });
			range.surroundContents(wrapper); log("returned")`, "inner;appended;returned;"},
		{"appendChild and insertBefore", `to.appendChild(inner); log("appended"); to.insertBefore(late, inner); log("inserted")`, "inner;appended;inner;inserted;"},
		{"after surroundContents throws", `try { range.surroundContents(document); } catch (e) { log(e.name); }
			to.appendChild(inner); log("appended")`, "InvalidNodeTypeError;inner;appended;"},
	} {
		if got := runMarkupScript(t, New(), markup, setup+tc.script); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A scope runs the reactions it holds when its operation throws too
// (~CEReactionsScope, core/html/custom/ce_reactions_scope.cc:32-40 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). No script can make
// surroundContents throw with an upgrade waiting: with an element as
// newParent, nothing fails after its insertion. So the operation here is one
// of the test's own.
func TestCEReactionsScopeRunsReactionsOnThrow(t *testing.T) {
	engine := New()
	engine.vm.Set("insertAndThrow", func(call goja.FunctionCall) goja.Value {
		ctx := engine.ctx
		defer ctx.customElements.openCEReactionsScope().close()
		ctx.insertNodesBefore(ctx.unwrapNode(call.Argument(0)), []*html.Node{ctx.unwrapNode(call.Argument(1))}, nil)
		engine.vm.RunString(`log("inserted")`)
		ctx.throwNamedError("HierarchyRequestError", "thrown after the insertion")
		return nil
	})
	got := runMarkupScript(t, engine, `<div id="to"></div>`, `
		var to = document.getElementById("to"), wrapper = document.createElement("x-w");
		customElements.define("x-w", class extends HTMLElement { constructor() { super(); log("made in " + this.parentNode.id); } });
		try { insertAndThrow(to, wrapper); } catch (e) { log(e.name); }
	`)
	if want := "inserted;made in to;HierarchyRequestError;"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
