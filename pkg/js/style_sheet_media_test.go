package js

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// HTMLStyleElement.media and HTMLLinkElement.media reflect the media
// content attribute (`[CEReactions, Reflect] attribute DOMString media`,
// third_party/blink/renderer/core/html/html_style_element.idl,
// html_link_element.idl @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and
// the element's sheet is active by the new value at the next style update.
// Mirrors WPT css-cascade/layer-media-toggle.html.
func TestStyleSheetOwnerMediaReflects(t *testing.T) {
	for _, src := range []string{
		`<style>#t { color: red }</style><style id="s" media="print">#t { color: green }</style><p id="t">x</p>`,
		`<style>#t { color: red }</style><link id="s" rel="stylesheet" media="print" href="data:text/css,%23t%7Bcolor%3Agreen%7D"><p id="t">x</p>`,
	} {
		doc := parseHTML(t, src)
		color := func() string {
			for node, style := range css.ApplyStylesToDocument(doc, 800, 600) {
				if id, _ := node.GetAttribute("id"); id == "t" {
					c, _ := style.Get("color")
					return c
				}
			}
			t.Fatal("no #t")
			return ""
		}
		if got := color(); got != "red" {
			t.Fatalf("before the script: color %q, want red", got)
		}

		engine := New()
		doc.Scripts = append(doc.Scripts, `
			var s = document.getElementById('s');
			window.__before = s.media;
			s.media = 'all';
			window.__after = s.media;
			window.__attribute = s.getAttribute('media');
			window.__absent = document.getElementById('t').media === undefined;
		`)
		if err := engine.Execute(doc); err != nil {
			t.Fatal(err)
		}
		if got := engine.vm.Get("__before").String(); got != "print" {
			t.Errorf("media before = %q, want print", got)
		}
		if got := engine.vm.Get("__after").String(); got != "all" {
			t.Errorf("media after = %q, want all", got)
		}
		if got := engine.vm.Get("__attribute").String(); got != "all" {
			t.Errorf("media attribute after = %q, want all", got)
		}
		if !engine.vm.Get("__absent").ToBoolean() {
			t.Errorf("a <p> has a media property; only style and link elements reflect it")
		}
		var owner *html.Node
		var find func(n *html.Node)
		find = func(n *html.Node) {
			if id, _ := n.GetAttribute("id"); id == "s" {
				owner = n
			}
			for _, c := range n.Children {
				find(c)
			}
		}
		find(doc.Root)
		if got, _ := owner.GetAttribute("media"); got != "all" {
			t.Errorf("content attribute = %q, want all", got)
		}
		if got := color(); got != "green" {
			t.Errorf("after media = 'all': color %q, want green", got)
		}
	}
}
