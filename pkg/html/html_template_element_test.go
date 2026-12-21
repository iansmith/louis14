package html

import "testing"

// What is inside a <template> is in its content fragment, not among its
// children, and in no tree (HTMLTemplateElement::content,
// core/html/html_template_element.cc:72-81 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTemplateContent(t *testing.T) {
	const markup = `<template id="t"><style>p{}</style><p id="in">a</p><template><b>b</b></template></template>`
	doc, err := Parse(`<!DOCTYPE html><body id=body>` + markup + `<script>run</script><template><script>inert</script></template>`)
	if err != nil {
		t.Fatal(err)
	}
	template := doc.Root.ElementByID("t")
	const want = `template#t({style('p{}') p#in('a') template({b('b')})})`
	if got := treeText(template); got != want {
		t.Errorf("parsed as %s\nwant %s", got, want)
	}
	if len(template.Children) != 0 {
		t.Errorf("the template has %d children", len(template.Children))
	}
	if doc.Root.ElementByID("in") != nil {
		t.Error("getElementById finds an element in a template")
	}
	if len(doc.Stylesheets) != 0 {
		t.Error("a <style> in a template has an active sheet")
	}
	if len(doc.Scripts) != 1 || doc.Scripts[0] != "run" {
		t.Errorf("scripts to run: %q", doc.Scripts)
	}
	if got := template.SerializeOuter(); got != markup {
		t.Errorf("outerHTML %s\nwant %s", got, markup)
	}
	if got := treeText(template.CloneNode(true)); got != want {
		t.Errorf("cloned as %s\nwant %s", got, want)
	}
	if got := treeText(template.CloneNode(false)); got != "template#t" {
		t.Errorf("shallow clone %s", got)
	}
	nodes, err := ParseFragment(`<template><i></i></template>`)
	if err != nil {
		t.Fatal(err)
	}
	if got := treeText(nodes[0]); got != "template({i})" {
		t.Errorf("in a fragment %s", got)
	}
}
