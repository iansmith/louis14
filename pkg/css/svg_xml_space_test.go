package css

import (
	"testing"

	"louis14/pkg/html"
)

// xml:space on an SVG text content element is a presentation attribute:
// "preserve" is white-space: pre and any other value nowrap
// (SVGTextContentElement::CollectStyleForPresentationAttribute,
// core/svg/svg_text_content_element.cc:276-303 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestXMLSpaceOnSVGText(t *testing.T) {
	doc, err := html.Parse(`<style>.css { white-space: pre-line }</style><svg>
		<text id="preserve" xml:space="preserve"><tspan id="inherits">a</tspan><tspan id="default" xml:space="default">b</tspan></text>
		<text id="css" class="css" xml:space="preserve">c</text><text id="none">d</text><g id="g" xml:space="preserve"/></svg>
		<text id="html" xml:space="preserve">e</text>`)
	if err != nil {
		t.Fatal(err)
	}
	styles := ApplyStylesToDocument(doc, 800, 600)
	for id, want := range map[string]WhiteSpace{
		"preserve": WhiteSpacePre, "inherits": WhiteSpacePre, "default": WhiteSpaceNowrap,
		"css": WhiteSpacePreLine, "none": WhiteSpaceNormal, "g": WhiteSpaceNormal,
		// Not an SVG element.
		"html": WhiteSpaceNormal,
	} {
		if got := styles[doc.Root.ElementByID(id)].GetWhiteSpace(); got != want {
			t.Errorf("#%s: white-space is %q, want %q", id, got, want)
		}
	}
}
