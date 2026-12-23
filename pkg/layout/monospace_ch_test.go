package layout

import "testing"

// 1ch of a 20px monospace font is 12px, the advance of "0" in a 0.6em wide
// font: what Chrome 159 makes of it on Linux (LOU-1315).
func TestMonospaceChAt20px(t *testing.T) {
	root := layoutRootTestHTML(t, `<!doctype html><div id="d" style="font: 20px monospace; width: 1ch; height: 1px"></div>`)
	d := findBoxByID(root, "d")
	if d == nil {
		t.Fatal("#d not found")
	}
	if d.Width != 12 {
		t.Errorf("width of 1ch in 20px monospace = %v, want 12", d.Width)
	}
}
