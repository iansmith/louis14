package layout

import "testing"

// Blink's html.css gives pre, xmp, plaintext and listing
// `margin-block: 1__qem` (html/resources/html.css:1543-1549 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The em resolves against the
// element's own computed font-size, so an author `font: 25px/1` makes the
// margin 25px. Mirrors the reference page of WPT
// css-multicol/multicol-list-item-002.
// The element is left open at the end of the document: <plaintext> has no
// end tag (HTML §13.2.5.5).
func TestPreformattedBlockMargin(t *testing.T) {
	for _, tag := range []string{"pre", "xmp", "plaintext", "listing"} {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><style>#a { font: 25px/1 serif; }</style><body style="margin:0">`+
			`<div id=c style="display:flow-root; width:400px"><`+tag+` id=a>x`, nil)
		a, c := findBox(fl.root, byID("a")), findBox(fl.root, byID("c"))
		if a == nil || c == nil {
			t.Fatalf("<%s>: missing boxes: %s in %s", tag, boxDims(a), boxDims(c))
		}
		if a.X != 0 || a.Y != 25 || a.Height != 25 {
			t.Errorf("<%s>: %s, want 25px tall at (0,25)", tag, boxDims(a))
		}
		if c.Height != 75 {
			t.Errorf("<%s>: container %s, want 75px tall (25px margin each side)", tag, boxDims(c))
		}
	}
}
