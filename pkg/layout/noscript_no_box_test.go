package layout

import "testing"

// TestNoscriptHasNoBox pins that a <noscript> is not rendered: scripting is
// on, so the element gets no layout object (HTMLNoScriptElement::
// LayoutObjectIsNeeded, core/html/html_no_script_element.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the file is not in louis14's
// Blink cache) and its text, the markup between its tags, is not painted.
// Chrome 157: `<p>a<noscript><img src=x></noscript>b</p>` reads "ab" and
// the noscript's client rect is empty.
func TestNoscriptHasNoBox(t *testing.T) {
	root := layoutRootTestHTML(t, `<!doctype html><p>a<noscript><img src=x></noscript>b</p>`)
	var walk func(b *Box)
	walk = func(b *Box) {
		if b.Node != nil && b.Node.TagName == "noscript" {
			t.Errorf("noscript has a box: %vx%v", b.Width, b.Height)
		}
		for _, c := range b.Children {
			walk(c)
		}
	}
	walk(root)
}
