package visualtest

import (
	"bytes"
	"path/filepath"
	"testing"
)

// ahemSVGBase is a document next to the Ahem font the WPT tests load, the
// base renderRGBA resolves ahemSVGDoc's font against.
var ahemSVGBase = filepath.Join("testdata", "wpt-css3", "css-display", "display-contents-svg-elements.html")

// ahemSVGDoc is a document holding a 400x200 <svg> of content, set in Ahem
// at 20px: every glyph is a 20px square.
func ahemSVGDoc(content string) string {
	return `<!DOCTYPE html><style>body { margin: 0; } svg { font: 20px/1 Ahem; }</style>
<svg width="400" height="200">` + content + `</svg>`
}

// TestSVGText_TSpanChildrenRenderLikePlainText (LOU-1242): a <text> with
// <tspan> children draws what the same runs draw as <text> elements of
// their own, each at the position SvgTextLayoutAlgorithm gives it and in
// its own style (core/layout/svg/svg_text_layout_algorithm.cc:36-89 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//   - A display:contents <tspan> has no layout object: its dx and its
//     opacity do not apply, its text takes its inherited fill
//     (core/dom/layout_tree_builder.cc:151-163 and :187-190 @ a9f50e52),
//     as css-display/display-contents-svg-elements tests.
//   - An x on a <tspan> moves the text, and the text after the <tspan>
//     follows it. In Ahem at 20px every glyph is a 20px square.
//   - White space collapses across the text nodes.
func TestSVGText_TSpanChildrenRenderLikePlainText(t *testing.T) {
	const tspans = `<text x="10" y="30"><tspan dx="2000" style="display:contents;opacity:0;fill:green">A</tspan></text>
<text y="70">a<tspan x="100" fill="blue">b</tspan>c</text>
<text x="10" y="110">
  <tspan> p </tspan>
  <tspan fill="green">q</tspan>
</text>
<text x="10" y="150" dx="5">x<tspan dy="20">y</tspan></text>`
	const plain = `<text x="10" y="30" fill="green">A</text>
<text y="70">a</text><text x="100" y="70" fill="blue">b</text><text x="120" y="70">c</text>
<text x="10" y="110">p</text><text x="50" y="110" fill="green">q</text>
<text x="15" y="150">x</text><text x="35" y="170">y</text>`

	withTSpans := renderRGBA(t, ahemSVGDoc(tspans), ahemSVGBase)
	asPlainText := renderRGBA(t, ahemSVGDoc(plain), ahemSVGBase)
	empty := renderRGBA(t, ahemSVGDoc(""), ahemSVGBase)

	if bytes.Equal(asPlainText.Pix, empty.Pix) {
		t.Fatal("sanity: the plain <text> elements draw nothing; the test cannot observe text")
	}
	if !bytes.Equal(withTSpans.Pix, asPlainText.Pix) {
		differing := 0
		for i := 0; i < len(withTSpans.Pix); i += 4 {
			if !bytes.Equal(withTSpans.Pix[i:i+4], asPlainText.Pix[i:i+4]) {
				differing++
			}
		}
		t.Errorf("<text> with <tspan> children does not render like the same runs as plain <text> elements: %d pixels differ", differing)
	}
}
