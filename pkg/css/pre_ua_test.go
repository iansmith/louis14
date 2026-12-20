package css

import "testing"

// Blink's html.css styles the four preformatted blocks with one rule
// (html/resources/html.css:1543-1549 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	pre, xmp, plaintext, listing {
//	    display: block;
//	    font-family: monospace;
//	    white-space: pre;
//	    margin-block: 1__qem;
//	    margin-inline: 0;
//	}
//
// The em is the element's own: an author font-size of 25px makes each block
// margin 25px, on the left and right sides when the element is vertical.
// The element is left open at the end of the document: <plaintext> has no
// end tag (HTML §13.2.5.5).
func TestPreformattedUserAgentStyle(t *testing.T) {
	for _, tag := range []string{"pre", "xmp", "plaintext", "listing"} {
		for _, tc := range []struct {
			writingMode string
			block       [2]string
			inline      [2]string
		}{
			{"horizontal-tb", [2]string{"margin-top", "margin-bottom"}, [2]string{"margin-left", "margin-right"}},
			{"vertical-rl", [2]string{"margin-right", "margin-left"}, [2]string{"margin-top", "margin-bottom"}},
		} {
			st := styleByID(t, cascadeHTML(t, `<style>#t { font-size: 25px; writing-mode: `+tc.writingMode+` }</style><`+tag+` id="t">x`, nil), "t")
			family, _ := st.Get("font-family")
			ws, _ := st.Get("white-space")
			if st.GetDisplay() != DisplayBlock || family != "monospace" || ws != "pre" {
				t.Errorf("<%s> %s: display %q font-family %q white-space %q, want block monospace pre", tag, tc.writingMode, st.GetDisplay(), family, ws)
			}
			for _, side := range tc.block {
				if v, ok := st.GetLength(side); !ok || v != 25 {
					t.Errorf("<%s> %s: %s = %v (set %v), want 25", tag, tc.writingMode, side, v, ok)
				}
			}
			for _, side := range tc.inline {
				if v, _ := st.GetLength(side); v != 0 {
					t.Errorf("<%s> %s: %s = %v, want 0", tag, tc.writingMode, side, v)
				}
			}
		}
	}
}
