package js

import (
	"runtime"
	"testing"
	"unicode/utf8"
	"weak"

	"louis14/pkg/html"
)

func TestClassListAdd(t *testing.T) {
	doc := parseHTML(t, `<div id="el" class="a"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.getElementById("el");
		el.classList.add("b", "c");
		if (el.className !== "a b c") throw new Error("className: " + el.className);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestClassListAddNoDuplicate(t *testing.T) {
	doc := parseHTML(t, `<div id="el" class="a b"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.getElementById("el");
		el.classList.add("a");
		if (el.className !== "a b") throw new Error("should not duplicate: " + el.className);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestClassListRemove(t *testing.T) {
	doc := parseHTML(t, `<div id="el" class="a b c"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.getElementById("el");
		el.classList.remove("b");
		if (el.className !== "a c") throw new Error("className: " + el.className);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestClassListToggle(t *testing.T) {
	doc := parseHTML(t, `<div id="el" class="a"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.getElementById("el");
		var result1 = el.classList.toggle("b");
		if (!result1) throw new Error("toggle add should return true");
		if (el.className !== "a b") throw new Error("after add: " + el.className);

		var result2 = el.classList.toggle("a");
		if (result2) throw new Error("toggle remove should return false");
		if (el.className !== "b") throw new Error("after remove: " + el.className);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestClassListToggleForce(t *testing.T) {
	doc := parseHTML(t, `<div id="el" class="a"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.getElementById("el");
		el.classList.toggle("a", true);
		if (el.className !== "a") throw new Error("force true should keep: " + el.className);

		el.classList.toggle("b", false);
		if (el.className !== "a") throw new Error("force false should not add: " + el.className);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestClassListContains(t *testing.T) {
	doc := parseHTML(t, `<div id="el" class="a b"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.getElementById("el");
		if (!el.classList.contains("a")) throw new Error("should contain a");
		if (!el.classList.contains("b")) throw new Error("should contain b");
		if (el.classList.contains("c")) throw new Error("should not contain c");
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestClassListReplace(t *testing.T) {
	doc := parseHTML(t, `<div id="el" class="a b c"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.getElementById("el");
		var result = el.classList.replace("b", "x");
		if (!result) throw new Error("replace should return true");
		if (el.className !== "a x c") throw new Error("className: " + el.className);

		var result2 = el.classList.replace("nonexistent", "y");
		if (result2) throw new Error("replace of nonexistent should return false");
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestClassListLength(t *testing.T) {
	doc := parseHTML(t, `<div id="el" class="a b c"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.getElementById("el");
		if (el.classList.length !== 3) throw new Error("length: " + el.classList.length);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestElementRemove(t *testing.T) {
	doc := parseHTML(t, `<div id="parent"><span id="child">text</span></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var child = document.getElementById("child");
		child.remove();
		var parent = document.getElementById("parent");
		if (parent.children.length !== 0) throw new Error("parent should be empty");
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestAppendMultiple(t *testing.T) {
	doc := parseHTML(t, `<div id="parent"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var parent = document.getElementById("parent");
		var a = document.createElement("span");
		var b = document.createElement("em");
		parent.append(a, b, "text");
		if (parent.children.length !== 2) throw new Error("children: " + parent.children.length);
		if (parent.textContent !== "text") throw new Error("text: " + parent.textContent);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestPrepend(t *testing.T) {
	doc := parseHTML(t, `<div id="parent"><span>existing</span></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var parent = document.getElementById("parent");
		var newEl = document.createElement("em");
		parent.prepend(newEl);
		if (parent.children[0].tagName !== "EM") throw new Error("first child: " + parent.children[0].tagName);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestReplaceChildren(t *testing.T) {
	doc := parseHTML(t, `<div id="parent"><span>a</span><span>b</span></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var parent = document.getElementById("parent");
		var p = document.createElement("p");
		parent.replaceChildren(p, "text");
		if (parent.children.length !== 1) throw new Error("children: " + parent.children.length);
		if (parent.children[0].tagName !== "P") throw new Error("child: " + parent.children[0].tagName);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestBeforeAfter(t *testing.T) {
	doc := parseHTML(t, `<div id="parent"><span id="ref">ref</span></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var ref = document.getElementById("ref");
		var before = document.createElement("em");
		ref.before(before);
		var after = document.createElement("strong");
		ref.after(after);

		var parent = document.getElementById("parent");
		if (parent.children.length !== 3) throw new Error("children: " + parent.children.length);
		if (parent.children[0].tagName !== "EM") throw new Error("first: " + parent.children[0].tagName);
		if (parent.children[1].tagName !== "SPAN") throw new Error("second: " + parent.children[1].tagName);
		if (parent.children[2].tagName !== "STRONG") throw new Error("third: " + parent.children[2].tagName);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestReplaceWith(t *testing.T) {
	doc := parseHTML(t, `<div id="parent"><span id="old">old</span></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var old = document.getElementById("old");
		var replacement = document.createElement("em");
		old.replaceWith(replacement);

		var parent = document.getElementById("parent");
		if (parent.children.length !== 1) throw new Error("children: " + parent.children.length);
		if (parent.children[0].tagName !== "EM") throw new Error("child: " + parent.children[0].tagName);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

// The DOMTokenList interface is the binding generated from its IDL
// (pkg/js/bindings): what the WPT files in testdata/wpt do not ask of it.
func TestDOMTokenListInterface(t *testing.T) {
	for _, tc := range []struct{ name, script string }{
		{"an interface object that script cannot construct", `
			is(typeof DOMTokenList, "function");
			throws(TypeError, function() { new DOMTokenList() });
			is(list instanceof DOMTokenList, true);
			is(Object.getPrototypeOf(list), DOMTokenList.prototype)`},
		{"the members are the prototype's", `
			is(list.add, DOMTokenList.prototype.add);
			is(Object.keys(list).join(), "0,1");
			throws(TypeError, function() { DOMTokenList.prototype.add.call({}, "x") });
			throws(TypeError, function() { DOMTokenList.prototype.length })`},
		{"[SameObject]", `
			is(el.classList, list);
			is(document.createElement("p").classList === list, false);
			list.note = 1; is(el.classList.note, 1)`},
		{"[PutForwards=value]", `
			el.classList = " x  y x "; is(el.className, " x  y x "); is(list.length, 2);
			throws(TypeError, function() { el.classList = Symbol() })`},
		// An undefined force is one not given, and null is false.
		{"toggle's optional force", `
			is(list.toggle("a", undefined), false); is(el.className, "b");
			is(list.toggle("a", undefined), true); is(el.className, "b a");
			is(list.toggle("a", null), false); is(el.className, "b");
			is(list.toggle("a", null), false); is(el.className, "b");
			is(list.toggle("a", 1), true); is(el.className, "b a")`},
		{"the arguments an operation requires", `
			throws(TypeError, function() { list.contains() });
			throws(TypeError, function() { list.item() });
			throws(TypeError, function() { list.toggle() });
			throws(TypeError, function() { list.replace("a") });
			list.add(); is(el.className, "a b")`},
		{"an exception is a DOMException", `
			try { list.add("c", "") } catch (e) {
				is(e instanceof DOMException, true); is(e.name, "SyntaxError"); is(e.code, 12);
				is(e.message, "Failed to execute 'add' on 'DOMTokenList': The token provided must not be empty.")
			}
			try { list.toggle("c d") } catch (e) {
				is(e.name, "InvalidCharacterError"); is(e.code, 5);
				is(e.message, "Failed to execute 'toggle' on 'DOMTokenList': The token provided ('c d') contains HTML space characters, which are not valid in tokens.")
			}
			is(el.className, "a b")`},
		{"the indices are read-only", `
			list[0] = "z"; is(list[0], "a"); is(2 in list, false); is(1 in list, true)`},
		// U+00A0 and U+3000 are spaces of Unicode's and not of HTML's.
		{"only HTML spaces separate tokens", `
			el.className = "a\u00a0b\u3000c"; is(list.length, 1); is(list.contains("a\u00a0b\u3000c"), true)`},
		{"a structured clone refuses it by name", `
			try { window.postMessage(list, "*"); throw new Error("cloned") } catch (e) { is(e.name, "DataCloneError"); is(e.message.includes("DOMTokenList object"), true) }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := parseHTML(t, `<div id="el" class="a b"></div>`)
			doc.Scripts = append(doc.Scripts, `
				var el = document.getElementById("el"), list = el.classList;
				function is(got, want) { if (got !== want) throw new Error("got " + String(got) + ", want " + String(want)); }
				function throws(type, f) { try { f() } catch (e) { is(e instanceof type, true); return } throw new Error("did not throw: " + f); }
				`+tc.script)
			if err := New().Execute(doc); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// An engine that goes on to another document does not keep the ones it has
// left, though their scripts read classList: a token list and its wrapper are
// the element's, and are collected with it.
func TestClassListDoesNotKeepDocument(t *testing.T) {
	const documents = 10
	engine := New()
	var left []weak.Pointer[html.Document]
	for range documents {
		doc := parseHTML(t, `<div id="el" class="a"></div>`)
		doc.Scripts = append(doc.Scripts, `document.getElementById("el").classList.note = document`)
		if err := engine.Execute(doc); err != nil {
			t.Fatal(err)
		}
		left = append(left, weak.Make(doc))
	}
	runtime.GC()
	runtime.GC() // what a finalizer or a cleanup held in the first
	alive := 0
	for _, doc := range left {
		if doc.Value() != nil {
			alive++
		}
	}
	// The engine has the last one, and may still have the one before it.
	if alive > 2 {
		t.Errorf("%d of %d documents are alive, want at most 2", alive, documents)
	}
	runtime.KeepAlive(engine)
}

// A DOMTokenList gives the DOM, whose strings are UTF-8, the tokens of script
// with U+FFFD for a surrogate that is not half of a pair, and compares them so.
func TestDOMTokenListSurrogates(t *testing.T) {
	doc := parseHTML(t, `<div id="log"></div><p id="p"></p>`)
	got := runLoggingScript(t, New(), doc, `
		var p = document.querySelector("p"), list = p.classList;
		list.add("a\ud800", "b\udc00");
		log(list.contains("a\ud800") + "," + list.length + "," + (p.className === "a\ufffd b\ufffd"));
		list.add("a\ufffd");
		log(list.length);
		log(list.replace("a\ud800", "c\ud800") + "," + (p.className === "c\ufffd b\ufffd"));
		list.remove("b\udc00");
		log(p.className === "c\ufffd");
		log(list.toggle("c\ud800") + "," + list.toggle("d\ud800") + "," + (p.className === "d\ufffd"));
		list.value = "e\ud800";
		log(p.className === "e\ufffd");
		try { list.add("x \ud800"); } catch (e) { log(e.message.includes("'x \ud800'")); }
	`)
	if want := "true,2,true;2;true,true;true;false,true,true;true;true;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	if class, _ := doc.Root.ElementByID("p").GetAttribute("class"); !utf8.ValidString(class) {
		t.Errorf("class = %q, not UTF-8", class)
	}
}
