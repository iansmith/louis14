package js

import "testing"

// checkAndThrowsScript defines check(got, want, what), which fails the test
// when got is not want, and throws(fn, name, what), which fails it when fn
// does not throw an error of that name.
const checkAndThrowsScript = `
		function check(got, want, what) {
			if (got !== want) throw new Error(what + ": got " + String(got) + ", want " + String(want));
		}
		function throws(fn, name, what) {
			try { fn(); } catch (e) { check(e.name, name, what); return; }
			throw new Error(what + ": nothing thrown");
		}`

// runShadowScript runs script on a page with a #host holding a <b
// slot="s">, some text and an <i>, after checkAndThrowsScript.
func runShadowScript(t *testing.T, script string) {
	t.Helper()
	runDatasetScript(t, `<div id="host"><b id="b" slot="s">b</b>text<i id="i">i</i></div><div id="other"></div>`, checkAndThrowsScript+`
		var host = document.getElementById("host"), other = document.getElementById("other");
		var b = document.getElementById("b"), i = document.getElementById("i"), text = b.nextSibling;
	`+script)
}

// Element.attachShadow (Element::attachShadow, core/dom/element.cc:7585-7675
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; ShadowRootInit,
// core/dom/shadow_root_init.idl).
func TestAttachShadow(t *testing.T) {
	runShadowScript(t, `
		check(host.shadowRoot, null, "shadowRoot before");
		throws(() => host.attachShadow(), "TypeError", "no argument");
		throws(() => host.attachShadow({}), "TypeError", "no mode");
		throws(() => host.attachShadow({mode: "user-agent"}), "TypeError", "invalid mode");
		throws(() => host.attachShadow({mode: "open", slotAssignment: "x"}), "TypeError", "invalid slotAssignment");
		throws(() => i.attachShadow({mode: "open"}), "NotSupportedError", "<i>");
		var root = host.attachShadow({mode: "open"});
		check(host.shadowRoot, root, "shadowRoot");
		throws(() => host.attachShadow({mode: "open"}), "NotSupportedError", "second root");
		var closedRoot = other.attachShadow({mode: "closed", delegatesFocus: true, slotAssignment: "manual", serializable: true, clonable: true});
		check(other.shadowRoot, null, "closed shadowRoot");
		check(closedRoot.mode, "closed", "closed mode");
		for (const name of ["delegatesFocus", "serializable", "clonable"]) {
			check(root[name], false, "default " + name);
			check(closedRoot[name], true, name);
		}
		check(root.slotAssignment, "named", "default slotAssignment");
		check(closedRoot.slotAssignment, "manual", "slotAssignment");
		check("attachShadow" in host, true, "in an element");
		check("attachShadow" in text, false, "in a text node");
	`)
}

// ShadowRoot is a DocumentFragment with a host (core/dom/shadow_root.idl).
func TestShadowRootMembers(t *testing.T) {
	runShadowScript(t, `
		var root = host.attachShadow({mode: "open"});
		check(root.host, host, "host");
		check(root.mode, "open", "mode");
		check(root.nodeType, 11, "nodeType");
		check(root.nodeName, "#document-fragment", "nodeName");
		check(root.parentNode, null, "parentNode");
		check(root.tagName, undefined, "tagName");
		check(root.getAttribute, undefined, "getAttribute");
		check(root.outerHTML, undefined, "outerHTML");
		check(host.host, undefined, "host of an element");
		root.innerHTML = "<p id='p' class='c'>x</p>y";
		check(root.innerHTML, '<p class="c" id="p">x</p>y', "innerHTML");
		var p = root.firstChild;
		check(root.getElementById("p"), p, "getElementById");
		check(root.getElementById("b"), null, "getElementById of a light child");
		check(root.getElementById("none"), null, "getElementById of nothing");
		check(document.getElementById("p"), null, "document.getElementById");
		check(root.querySelector(".c"), p, "querySelector");
		check(document.querySelector(".c"), null, "document.querySelector");
		check(p.parentNode, root, "parentNode of a child");
		check(p.parentElement, null, "parentElement of a child");
		check(root.childNodes.length, 2, "childNodes");
		check(host.childNodes.length, 3, "childNodes of the host");
		check(root.appendChild(i), i, "appendChild");
		check(i.parentNode, root, "parentNode after appendChild");
		check("host" in root, true, "in a shadow root");
		check("host" in host, false, "in an element");
		throws(() => root.cloneNode(true), "NotSupportedError", "cloneNode");
	`)
}

// Slots (core/html/html_slot_element.idl; Element.slot, core/dom/
// element.idl; Slottable.assignedSlot, Node::assignedSlotForBinding, which is
// null in a closed tree, core/dom/node.cc:3590-3598, @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSlotMembers(t *testing.T) {
	runShadowScript(t, `
		function same(got, want, what) {
			check(got.length, want.length, what + " length");
			for (var k = 0; k < want.length; k++) check(got[k], want[k], what + " " + k);
		}
		var root = host.attachShadow({mode: "open"});
		root.innerHTML = "<slot name=s></slot><slot><u>fallback</u></slot><slot name=none><u>fallback</u></slot>";
		var named = root.childNodes[0], rest = root.childNodes[1], none = root.childNodes[2];
		check(b.slot, "s", "slot");
		check(i.slot, "", "no slot");
		check(named.name, "s", "name");
		check(rest.name, "", "no name");
		check(b.name, undefined, "name of a <b>");
		same(named.assignedNodes(), [b], "assignedNodes");
		same(rest.assignedNodes(), [text, i], "assignedNodes of the rest");
		same(rest.assignedElements(), [i], "assignedElements");
		same(none.assignedNodes(), [], "assignedNodes of an empty slot");
		same(none.assignedNodes({flatten: true}), [none.firstChild], "flattened fallback");
		same(none.assignedElements({flatten: true}), [none.firstChild], "flattened fallback elements");
		check(b.assignedSlot, named, "assignedSlot");
		check(text.assignedSlot, rest, "assignedSlot of a text");
		check(host.assignedSlot, null, "assignedSlot of the host");
		i.slot = "s";
		check(i.getAttribute("slot"), "s", "slot attribute");
		check(i.assignedSlot, named, "assignedSlot after slot changed");
		named.name = "t";
		check(named.getAttribute("name"), "t", "name attribute");
		check(b.assignedSlot, null, "assignedSlot after name changed");
		check(root.assignedSlot, undefined, "assignedSlot of the root");

		var closedRoot = other.attachShadow({mode: "closed"});
		closedRoot.innerHTML = "<slot></slot>";
		other.appendChild(b);
		b.slot = "";
		same(closedRoot.firstChild.assignedNodes(), [b], "assignedNodes in a closed tree");
		check(b.assignedSlot, null, "assignedSlot in a closed tree");
	`)
}

// A node is not inserted into itself, nor a host into its own shadow tree
// (ContainerNode::IsHostIncludingInclusiveAncestorOfThis, core/dom/
// container_node.cc:213-238 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestPreInsertionValidity(t *testing.T) {
	runShadowScript(t, `
		var root = host.attachShadow({mode: "open"});
		root.innerHTML = "<p></p>";
		var p = root.firstChild;
		var cases = {
			"appendChild(self)": () => host.appendChild(host),
			"appendChild of an ancestor": () => b.appendChild(host),
			"appendChild of the host": () => root.appendChild(host),
			"appendChild of an ancestor of the host": () => p.appendChild(document.body),
			"insertBefore": () => root.insertBefore(host, p),
			"replaceChild": () => root.replaceChild(host, p),
			"append": () => root.append(host),
			"prepend": () => root.prepend(host),
			"before": () => p.before(host),
			"after": () => p.after(host),
			"replaceWith": () => p.replaceWith(host),
			"replaceChildren": () => root.replaceChildren(host),
			"root into itself": () => p.appendChild(root),
		};
		for (const name in cases) throws(cases[name], "HierarchyRequestError", name);
		check(root.firstChild, p, "the tree after the errors");
		check(host.parentNode, document.body, "the host after the errors");
	`)
}

// An element of Element's members written on a shadow root is not the
// shadow root's: the assignment leaves the tree alone.
func TestShadowRootIgnoresElementSetters(t *testing.T) {
	runShadowScript(t, `
		var root = host.attachShadow({mode: "open"});
		root.innerHTML = "<p></p>";
		for (const name of ["innerText", "outerHTML", "id", "className"]) {
			try { root[name] = "x"; } catch (e) {}
			check(root.innerHTML, "<p></p>", "innerHTML after setting " + name);
			check(root[name], undefined, name);
		}
		root.textContent = "t";
		check(root.innerHTML, "t", "innerHTML after setting textContent");
	`)
}

// The focused element is the host's for the scopes outside the host's
// shadow tree (TreeScope::AdjustedFocusedElement, core/dom/tree_scope.cc:
// 675-711 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestActiveElementIsRetargeted(t *testing.T) {
	runShadowScript(t, `
		var root = host.attachShadow({mode: "closed"});
		root.innerHTML = "<input>";
		check(root.activeElement, null, "root.activeElement before");
		root.firstChild.focus();
		check(document.activeElement, host, "document.activeElement");
		check(root.activeElement, root.firstChild, "root.activeElement");
	`)
}

// The slots of a host that is in no document have their nodes too.
func TestFlattenedAssignedNodesOfDetachedHost(t *testing.T) {
	runShadowScript(t, `
		var outer = document.createElement("div");
		var light = document.createElement("b");
		outer.appendChild(light);
		var outerRoot = outer.attachShadow({mode: "open"});
		outerRoot.innerHTML = "<div><slot></slot></div>";
		var innerRoot = outerRoot.firstChild.attachShadow({mode: "open"});
		innerRoot.innerHTML = "<slot></slot>";
		var nodes = innerRoot.firstChild.assignedNodes({flatten: true});
		check(nodes.length, 1, "assigned nodes");
		check(nodes[0], light, "assigned node");
	`)
}

// Inserting a shadow root moves its children, which are removed from the
// shadow tree first (CollectChildrenAndRemoveFromOldParent,
// core/dom/container_node.cc:168-184 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the focused one is blurred.
func TestInsertingShadowRootRunsRemovalSteps(t *testing.T) {
	runShadowScript(t, `
		var root = host.attachShadow({mode: "open"});
		root.innerHTML = "<input>";
		root.firstChild.focus();
		other.appendChild(root);
		check(other.innerHTML, "<input>", "moved children");
		check(document.activeElement, document.body, "document.activeElement");
	`)
}

// Images and handler attributes of a shadow tree work as in the document.
func TestImageLoadInShadowTree(t *testing.T) {
	const src = "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"
	doc := parseHTML(t, `<body><div id="host"></div></body>`)
	doc.Scripts = append(doc.Scripts, `
		var host = document.getElementById("host"), loads = "";
		host.attachShadow({mode: "open", clonable: true}).innerHTML = '<img onload="loads += this.id" id="a" src="`+src+`">';
		var clone = host.cloneNode(true);
		clone.shadowRoot.firstChild.id = "b";
		document.body.appendChild(clone);
		window.addEventListener("load", () => host.setAttribute("loads", loads));
	`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	if got := doc.Root.ElementByID("host").Attributes["loads"]; got != "ab" {
		t.Errorf("images loaded before the window's load event: %q, want %q", got, "ab")
	}
}

// DocumentFragment has getElementById (core/dom/non_element_parent_node.idl).
func TestDocumentFragmentGetElementByID(t *testing.T) {
	runShadowScript(t, `
		var fragment = document.createDocumentFragment();
		fragment.append(b);
		check(fragment.getElementById("b"), b, "getElementById");
		check(fragment.getElementById(""), null, "getElementById of the empty id");
	`)
}

// A <style> in a shadow tree has its sheet (LinkStyle.sheet), which is not
// one of the document's (TreeScope::StyleSheets, core/dom/tree_scope.cc:
// 737-742 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestStyleSheetOfShadowTree(t *testing.T) {
	runShadowScript(t, `
		var root = host.attachShadow({mode: "open"});
		root.innerHTML = "<style>p { color: red }</style>";
		check(document.styleSheets.length, 0, "document.styleSheets");
		check(root.firstChild.sheet.cssRules.length, 1, "rules of the shadow tree's sheet");
		host.remove();
		check(root.firstChild.sheet, null, "sheet while the host is in no document");
	`)
}
