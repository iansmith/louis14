package js

import "testing"

// runDatasetScript runs script against markup and fails on a thrown error.
func runDatasetScript(t *testing.T, markup, script string) {
	t.Helper()
	doc := parseHTML(t, markup)
	engine := New()
	doc.Scripts = append(doc.Scripts, script)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

// DatasetDOMStringMap::item / Contains: a property name matches the data-*
// attribute whose name converts to it, and a missing one is undefined.
func TestDatasetItemAndContains(t *testing.T) {
	runDatasetScript(t, `<div id="el" data-insert="after" data-text=" " data-foo-bar="x" data-a-1="n"></div>`, `
		var d = document.getElementById("el").dataset;
		if (typeof d !== "object") throw new Error("typeof dataset: " + typeof d);
		if (d.insert !== "after") throw new Error("insert: " + d.insert);
		if (d.text !== " ") throw new Error("text: " + JSON.stringify(d.text));
		if (d.fooBar !== "x") throw new Error("fooBar: " + d.fooBar);
		if (d["a-1"] !== "n") throw new Error("a-1: " + d["a-1"]);
		if (d.missing !== undefined) throw new Error("missing: " + d.missing);
		if (!("text" in d)) throw new Error("'text' in dataset is false");
		if (!("fooBar" in d)) throw new Error("'fooBar' in dataset is false");
		if ("foo-bar" in d) throw new Error("'foo-bar' in dataset is true");
		if ("tag" in d) throw new Error("'tag' in dataset is true");
	`)
}

// DatasetDOMStringMap::GetNames: one name per data-* attribute, converted
// by ConvertAttributeNameToPropertyName ("-" + lowercase letter becomes the
// uppercase letter; any other "-" stays).
func TestDatasetGetNames(t *testing.T) {
	runDatasetScript(t, `<div id="el" class="c" data-b-c="1" data-a="2" data-d-9="3" data-="4"></div>`, `
		var names = Object.keys(document.getElementById("el").dataset).sort().join("|");
		if (names !== "|a|bC|d-9") throw new Error("names: " + names);
	`)
}

// DatasetDOMStringMap::SetItem writes the attribute named by
// ConvertPropertyNameToAttributeName, and throws SyntaxError for a name
// with "-" followed by a lowercase ASCII letter.
func TestDatasetSetItem(t *testing.T) {
	runDatasetScript(t, `<div id="el"></div>`, `
		var el = document.getElementById("el");
		el.dataset.fooBar = "v";
		if (el.getAttribute("data-foo-bar") !== "v") throw new Error("data-foo-bar: " + el.getAttribute("data-foo-bar"));
		el.dataset.n = 7;
		if (el.getAttribute("data-n") !== "7") throw new Error("data-n: " + el.getAttribute("data-n"));
		el.setAttribute("data-late", "l");
		if (el.dataset.late !== "l") throw new Error("late: " + el.dataset.late);
		var name = "";
		try { el.dataset["foo-bar"] = "bad"; } catch (e) { name = e.name; }
		if (name !== "SyntaxError") throw new Error("exception name: " + name);
		if (el.hasAttribute("data-foo-bar") !== true || el.getAttribute("data-foo-bar") !== "v") throw new Error("attribute changed by the invalid set");
	`)
}

// DatasetDOMStringMap::DeleteItem removes the attribute.
func TestDatasetDeleteItem(t *testing.T) {
	runDatasetScript(t, `<div id="el" data-foo-bar="x" data-keep="k"></div>`, `
		var el = document.getElementById("el");
		delete el.dataset.fooBar;
		if (el.hasAttribute("data-foo-bar")) throw new Error("data-foo-bar still present");
		if (el.dataset.fooBar !== undefined) throw new Error("fooBar: " + el.dataset.fooBar);
		if (el.dataset.keep !== "k") throw new Error("keep: " + el.dataset.keep);
	`)
}

// The WPT css-ruby dynamic-insertion support script reads its instructions
// from dataset (support/ruby-dynamic-insertion.js).
func TestDatasetDrivesInsertion(t *testing.T) {
	runDatasetScript(t, `<p id="p">a<span id="s" data-insert="after" data-tag="b" data-text=" "></span><i></i>b</p>`, `
		var e = document.getElementById("s");
		var textnode, elem;
		if ("text" in e.dataset) textnode = document.createTextNode(e.dataset.text);
		if ("tag" in e.dataset) { elem = document.createElement(e.dataset.tag); if (textnode) elem.appendChild(textnode); }
		e.parentNode.insertBefore(elem ? elem : textnode, e.nextSibling);
		var p = document.getElementById("p");
		if (p.childNodes.length !== 5) throw new Error("childNodes: " + p.childNodes.length);
		if (p.childNodes[2].tagName !== "B") throw new Error("inserted: " + p.childNodes[2].tagName);
		if (p.childNodes[2].textContent !== " ") throw new Error("inserted text: " + JSON.stringify(p.childNodes[2].textContent));
	`)
}
