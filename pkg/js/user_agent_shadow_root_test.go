package js

import (
	"testing"

	"louis14/pkg/html"
)

// Script does not see a user-agent shadow root: Element.shadowRoot is
// Element::OpenShadowRoot (core/dom/element.cc:7829-7836 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), null unless the root is open.
// The root's tree is not among the host's children either, and an author's
// root on another element is not affected.
func TestUserAgentShadowRootIsHiddenFromScript(t *testing.T) {
	doc := parseHTML(t, `<img id="img"><div id="div"><b>light</b></div><div id="other"></div>`)
	for _, id := range []string{"img", "div"} {
		root := doc.EnsureUserAgentShadowRoot(doc.Root.ElementByID(id), html.SlotAssignmentModeNamed)
		if root == nil {
			t.Fatalf("EnsureUserAgentShadowRoot(%s) returned nil", id)
		}
		inside := &html.Node{Type: html.ElementNode, TagName: "span", Attributes: map[string]string{"id": "inside-" + id}}
		root.RootNode().AddChild(inside)
	}
	doc.Scripts = append(doc.Scripts, checkAndThrowsScript+`
		var img = document.getElementById("img"), div = document.getElementById("div"), other = document.getElementById("other");
		check(img.shadowRoot, null, "img.shadowRoot");
		check(div.shadowRoot, null, "div.shadowRoot");
		check(img.childNodes.length, 0, "img.childNodes.length");
		check(img.firstChild, null, "img.firstChild");
		check(div.childNodes.length, 1, "div.childNodes.length");
		check(img.outerHTML, '<img id="img">', "img.outerHTML");
		check(div.innerHTML, "<b>light</b>", "div.innerHTML");
		check(div.textContent, "light", "div.textContent");
		check(document.getElementById("inside-img"), null, "getElementById in <img>");
		check(document.getElementById("inside-div"), null, "getElementById in <div>");
		check(document.querySelector("span"), null, "querySelector");
		check(document.getElementsByTagName("span").length, 0, "getElementsByTagName");
		check(img.cloneNode(true).shadowRoot, null, "clone's shadowRoot");
		throws(() => img.attachShadow({mode: "open"}), "NotSupportedError", "attachShadow on <img>");
		throws(() => div.attachShadow({mode: "open"}), "NotSupportedError", "attachShadow on a host with a user-agent root");
		var root = other.attachShadow({mode: "open"});
		check(other.shadowRoot, root, "author shadowRoot");
		check(root.host, other, "author root's host");
	`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	if root := doc.Root.ElementByID("div").GetShadowRoot(); root == nil || !root.IsUserAgent() {
		t.Error("the <div> lost its user-agent shadow root")
	}
}
