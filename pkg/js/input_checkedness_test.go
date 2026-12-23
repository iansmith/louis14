package js

import "testing"

// checkednessHelpers reads checkedness after checkAndThrowsScript.
const checkednessHelpers = checkAndThrowsScript + `
	function $(id) { return document.getElementById(id); }
	// bits is "1" for each of the ids whose element passes on, "0" for each
	// that does not.
	function bits(ids, on) {
		return ids.split(" ").map(function(id) { return on($(id)) ? "1" : "0"; }).join("");
	}
	function matching(ids, selector) {
		return bits(ids, function(el) { return el.matches(selector); });
	}
	// states checks which of the ids are checked, by the property and by
	// :checked.
	function states(what, ids, want) {
		check(bits(ids, function(el) { return el.checked; }), want, what + " checked");
		check(matching(ids, ":checked"), want, what + " :checked");
	}
`

func runCheckednessScript(t *testing.T, markup, script string) {
	t.Helper()
	runDatasetScript(t, markup, checkednessHelpers+script)
}

// `checked` is the element's checkedness, not an attribute: setting it does
// not write one, and once set the attribute no longer moves it.
func TestInputCheckedSetByScript(t *testing.T) {
	runCheckednessScript(t, `<div id="d"><input id="c" type="checkbox"></div>`, `
		var c = $("c");
		check("checked" in c, true, "'checked' in input");
		states("at first", "c", "0");
		c.checked = true;
		states("set", "c", "1");
		check(c.getAttribute("checked"), null, "attribute");
		check(c.defaultChecked, false, "defaultChecked");
		check($("d").matches(":has(input:checked)"), true, ":has");
		c.setAttribute("checked", "");
		c.removeAttribute("checked");
		states("after the attribute came and went", "c", "1");
		c.checked = 0;
		states("cleared", "c", "0");
		c.setAttribute("checked", "");
		states("attribute added while dirty", "c", "0");

		var d = $("d");
		check(d.checked, undefined, "div.checked");
		check("checked" in d, false, "'checked' in div");
		d.checked = 5;
		check(d.checked, 5, "div expando");
	`)
}

// Until script sets it, checkedness follows the checked attribute, which
// defaultChecked reflects.
func TestInputCheckedFollowsAttribute(t *testing.T) {
	runCheckednessScript(t, `<input id="c" type="checkbox" checked>`, `
		var c = $("c");
		states("parsed", "c", "1");
		check(c.defaultChecked, true, "defaultChecked");
		c.removeAttribute("checked");
		states("attribute removed", "c", "0");
		c.defaultChecked = true;
		check(c.getAttribute("checked"), "", "attribute");
		states("defaultChecked set", "c", "1");
		c.defaultChecked = false;
		check(c.hasAttribute("checked"), false, "attribute removed");
		states("defaultChecked cleared", "c", "0");
	`)
}

// The last checked radio of a group wins at parse time; a group is one form
// owner's (or none's) radios of one non-empty name, case-sensitively.
func TestRadioGroupsAtParseTime(t *testing.T) {
	runCheckednessScript(t, `
		<input id="a" type="radio" name="n" checked>
		<input id="b" type="radio" name="n" checked>
		<form><input id="c" type="radio" name="n" checked></form>
		<form id="f"></form>
		<input id="d" type="radio" name="n" form="f" checked>
		<input id="e" type="radio" checked>
		<input id="g" type="radio" checked>
		<input id="h" type="radio" name="N" checked>
		<input id="i" type="checkbox" name="n" checked>
	`, `
		states("parsed", "a b c d e g h i", "01111111");
		// The unchecked one is dirty: its attribute does not check it again.
		$("a").setAttribute("checked", "checked");
		states("attribute set again", "a b", "01");
	`)
}

func TestRadioGroupsUnderScript(t *testing.T) {
	runCheckednessScript(t, `
		<input id="a" type="radio" name="n" checked>
		<input id="b" type="radio" name="n">
		<input id="c" type="radio" name="n">
		<input id="o" type="radio" name="other" checked>
		<form><input id="p" type="radio" name="n" checked></form>
	`, `
		$("b").checked = true;
		states("checked set", "a b o p", "0111");
		$("c").setAttribute("checked", "");
		states("attribute added", "a b c o p", "00111");
		$("c").checked = false;
		states("checked cleared", "a b c", "000");
	`)
}

// A radio joins its group when it is inserted, renamed, retyped or given
// another form owner, and a checked one takes the group.
func TestRadioGroupsOnInsertionAndChange(t *testing.T) {
	runCheckednessScript(t, `<div id="d"><input id="a" type="radio" name="n" checked></div><form id="f"></form>`, `
		var d = $("d");
		function radio(id, name) {
			var r = document.createElement("input");
			r.id = id;
			r.setAttribute("type", "radio");
			r.setAttribute("name", name);
			r.setAttribute("checked", "");
			return r;
		}

		var b = radio("b", "n");
		check(b.checked, true, "before insertion");
		states("not yet inserted", "a", "1");
		d.appendChild(b);
		states("appended", "a b", "01");

		d.insertBefore(radio("c", "n"), $("a"));
		states("inserted first", "a b c", "001");

		var box = document.createElement("div");
		box.innerHTML = '<input id="e" type="radio" name="n" checked><input id="g" type="radio" name="n" checked>';
		check(box.firstChild.checked && box.lastChild.checked, true, "a detached subtree has no group");
		d.appendChild(box);
		states("appended subtree", "c e g", "001");

		var host = document.createElement("div");
		d.appendChild(host);
		host.innerHTML = '<input id="h" type="radio" name="n" checked><input id="i" type="radio" name="n" checked>';
		states("innerHTML", "g h i", "001");

		var j = radio("j", "m");
		d.appendChild(j);
		states("another name", "i j", "11");
		j.name = "n";
		states("renamed", "i j", "01");

		var k = radio("k", "n");
		k.type = "text";
		d.appendChild(k);
		states("a text input", "j", "1");
		k.type = "radio";
		states("retyped", "j k", "01");

		var l = radio("l", "n");
		l.setAttribute("form", "f");
		d.appendChild(l);
		states("another form's", "k l", "11");
		l.removeAttribute("form");
		states("back to no form", "k l", "01");

		// A radio in no group (detached, with no form) that script checks
		// unchecks only the first checked one of its name.
		var loose = document.createElement("div");
		loose.innerHTML = '<input type="radio" name="z" checked><input type="radio" name="z" checked><input type="radio" name="z">';
		loose.lastChild.checked = true;
		check(Array.prototype.map.call(loose.children, function(r) { return r.checked ? "1" : "0"; }).join(""), "011", "no group");
	`)
}

// cloneNode copies the checkedness and whether script has set it.
func TestCloneNodeCopiesCheckedness(t *testing.T) {
	runCheckednessScript(t, `<input id="c" type="checkbox"><input id="p" type="checkbox" checked>`, `
		var c = $("c");
		c.checked = true;
		var clone = c.cloneNode(false);
		check(clone.checked, true, "clone");
		check(clone.defaultChecked, false, "clone defaultChecked");
		clone.setAttribute("checked", "");
		clone.removeAttribute("checked");
		check(clone.checked, true, "clone is dirty");

		var plain = $("p").cloneNode(false);
		check(plain.checked, true, "plain clone");
		plain.removeAttribute("checked");
		check(plain.checked, false, "plain clone follows its attribute");
	`)
}

// :indeterminate is a checkbox's flag, a radio whose group has none checked,
// or a progress with no value; an indeterminate checkbox is not :checked.
func TestIndeterminate(t *testing.T) {
	runCheckednessScript(t, `
		<input id="c" type="checkbox" checked>
		<input id="a" type="radio" name="n">
		<input id="b" type="radio" name="n">
		<input id="lone" type="radio">
		<progress id="p"></progress>
		<progress id="q" value="0.5"></progress>
		<input id="t">
	`, `
		var c = $("c");
		check(c.indeterminate, false, "indeterminate at first");
		check(matching("c a b lone p q t", ":indeterminate"), "0111100", "at first");
		c.indeterminate = true;
		check(c.indeterminate, true, "indeterminate");
		check(matching("c", ":indeterminate"), "1", "set");
		check(c.checked, true, "checked stays");
		check(c.matches(":checked"), false, "not :checked");
		c.indeterminate = false;
		check(c.matches(":checked"), true, ":checked again");
		$("b").checked = true;
		check(matching("a b lone", ":indeterminate"), "001", "one of the group checked");
	`)
}

// The parser's form element pointer gives a form owner that is no ancestor,
// as in a table or after a misnested </div>. It lasts until script parts the
// two or sets the form attribute.
func TestRadioGroupsOfParserAssociatedForms(t *testing.T) {
	runCheckednessScript(t, `
		<table id="t">
			<form><tr><td><input id="a" type="radio" name="n" checked></td></tr></form>
			<form><tr><td><input id="b" type="radio" name="n" checked></td></tr></form>
		</table>
		<input id="x" type="radio" name="n">
		<div><form></div><input id="c" type="radio" name="m" checked></form>
		<input id="d" type="radio" name="m" checked>
		<div><form id="f"></div><input id="e" type="radio" name="k" checked></form>
		<input id="y" type="radio" name="k">
		<input id="u" type="radio" name="p" checked>
		<table><form id="g"><tr><td><input id="v" type="radio" name="p" checked></td></tr></form></table>
		<div id="w"><form></div><input id="r" type="radio" name="q" checked></form>
		<input id="s" type="radio" name="q" checked>
	`, `
		states("parsed", "a b c d u v r s", "11111111");
		// An input left behind by its form joins the group of those with none.
		$("g").remove();
		states("form removed", "u v", "01");
		$("w").innerHTML = "";
		states("form removed with innerHTML", "r s", "10");
		// The table takes its forms and their radios with it.
		document.body.appendChild($("t"));
		$("x").checked = true;
		states("table moved", "a b x", "111");
		document.body.appendChild($("a"));
		states("radio moved out", "a b x", "110");
		$("c").setAttribute("form", "nope");
		$("c").removeAttribute("form");
		states("form attribute came and went", "c d", "10");
		const f = $("f");
		f.remove();
		document.body.appendChild(f);
		$("y").checked = true;
		states("form moved alone", "e y", "01");
	`)
}

// Like any template, one that declares a shadow root leaves the parser's form
// element pointer alone.
func TestParserFormPointerIgnoresShadowRootTemplates(t *testing.T) {
	runCheckednessScript(t, `
		<div><template shadowrootmode="open"><form></template></div>
		<table><form><tr><td><input id="a" type="radio" name="n" checked></td></tr></form></table>
		<input id="b" type="radio" name="n" checked>
		<table><form><tr><td>
			<div><template shadowrootmode="open"></form></template></div>
			<input id="c" type="radio" name="m" checked>
		</td></tr></form></table>
		<input id="d" type="radio" name="m" checked>
	`, `
		states("parsed", "a b c d", "1111");
	`)
}

// A </form> that closes an SVG or MathML element of that name is none of the
// HTML form's business.
func TestParserFormPointerIgnoresForeignFormEndTags(t *testing.T) {
	runCheckednessScript(t, `
		<table><form><tr><td>
			<svg><form></form></svg>
			<input id="a" type="radio" name="n" checked>
		</td></tr></form></table>
		<input id="b" type="radio" name="n" checked>
		<table><form><tr><td>
			<math><form></form></math>
			<input id="c" type="radio" name="m" checked>
		</td></tr></form></table>
		<input id="d" type="radio" name="m" checked>
	`, `
		states("parsed", "a b c d", "1111");
	`)
}

// progress.value reflects to the value attribute, so setting it ends
// :indeterminate.
func TestProgressValueEndsIndeterminate(t *testing.T) {
	runCheckednessScript(t, `<progress id="p"></progress>`, `
		var p = $("p");
		throws(function() { p.value = "x"; }, "TypeError", "not a number");
		throws(function() { p.value = Infinity; }, "TypeError", "not finite");
		check(p.matches(":indeterminate"), true, "at first");
		p.value = 0.5;
		check(p.getAttribute("value"), "0.5", "attribute");
		check(p.matches(":indeterminate"), false, "value set");
		p.value = -1;
		check(p.getAttribute("value"), "0", "negative");
	`)
}
