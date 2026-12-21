package js

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// The initial font-family reads as the standard font, whatever the content
// language (FontBuilder::StandardFontFamily,
// third_party/blink/renderer/core/css/resolver/font_builder.cc:61-76 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestComputedStyle_FontFamily(t *testing.T) {
	doc, err := html.Parse(`<div id=t lang=ja>x</div><p id=a style="font-family: Arial, serif">x</p>`)
	if err != nil {
		t.Fatal(err)
	}
	styles := css.ApplyStylesToDocument(doc, 800, 600)
	for id, want := range map[string]string{"t": `"Times New Roman"`, "a": "Arial, serif"} {
		c := &computedStyleAccessor{node: doc.Root.ElementByID(id), ctx: &domContext{layoutStyles: styles}}
		if got := c.resolve("font-family"); got != want {
			t.Errorf("#%s: font-family resolved to %s, want %s", id, got, want)
		}
	}
}
