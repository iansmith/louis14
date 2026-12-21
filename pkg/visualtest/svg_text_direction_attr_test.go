package visualtest

import (
	"bytes"
	"testing"
)

// TestSVGText_DirectionAttrAnchorsLikeDeclaration (LOU-1269): direction is
// a presentation attribute (SVGElement::CssPropertyIdForSVGAttributeName,
// core/svg/svg_element.cc:340 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// so <text direction="rtl"> is anchored as style="direction: rtl" anchors
// it: text-anchor=end puts the chunk's left edge at x, text-anchor=start
// its right edge (SvgTextLayoutAlgorithm::ApplyAnchoring,
// core/layout/svg/svg_text_layout_algorithm.cc:572-580 @ a9f50e52).
func TestSVGText_DirectionAttrAnchorsLikeDeclaration(t *testing.T) {
	attribute := renderRGBA(t, ahemSVGDoc(`<text x="200" y="30" direction="rtl" text-anchor="end">AB</text>
<text x="200" y="70" direction="RTL" text-anchor="start">AB</text>`), ahemSVGBase)
	declared := renderRGBA(t, ahemSVGDoc(`<text x="200" y="30" style="direction: rtl" text-anchor="end">AB</text>
<text x="200" y="70" style="direction: rtl" text-anchor="start">AB</text>`), ahemSVGBase)
	ltr := renderRGBA(t, ahemSVGDoc(`<text x="200" y="30" text-anchor="end">AB</text>
<text x="200" y="70" text-anchor="start">AB</text>`), ahemSVGBase)
	// In Ahem at 20px "AB" is 40px wide: the rtl end-anchored chunk
	// starts at x, the rtl start-anchored one ends there.
	plain := renderRGBA(t, ahemSVGDoc(`<text x="200" y="30">AB</text><text x="160" y="70">AB</text>`), ahemSVGBase)

	if bytes.Equal(declared.Pix, ltr.Pix) {
		t.Fatal("sanity: direction: rtl does not move the anchored text; the test cannot observe direction")
	}
	if !bytes.Equal(declared.Pix, plain.Pix) {
		t.Error("style=\"direction: rtl\" does not anchor end on the left and start on the right")
	}
	if !bytes.Equal(attribute.Pix, declared.Pix) {
		t.Error("direction=\"rtl\" does not anchor the text as style=\"direction: rtl\" does")
	}
}
