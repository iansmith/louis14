package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// TestSVGDocumentRootFillsTheView pins the size of a stand-alone SVG
// document's root: the view's, from svg.css's
// `svg:root { width: 100%; height: 100% }` (core/css/svg.css:56-59 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whatever its viewBox, so the
// view gets no scrollbar; a root with its own width and height keeps them.
// Chrome 157 (800x600): a `viewBox="0 0 100 100"` root is 800x600 with no
// scrollbar; `width="1000" height="1000"` scrolls both ways.
func TestSVGDocumentRootFillsTheView(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	tests := []struct {
		name, attrs           string
		wantWidth, wantHeight float64
	}{
		{"square viewBox", `viewBox="0 0 100 100"`, 800, 600},
		{"no viewBox", ``, 800, 600},
		{"sized", `viewBox="0 0 100 100" width="1000" height="1000"`, 1000, 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := html.ParseSVGDocument(`<svg xmlns="http://www.w3.org/2000/svg" ` + tt.attrs + `><rect width="100" height="100" fill="green"/></svg>`)
			if err != nil {
				t.Fatal(err)
			}
			engine := NewLayoutEngine(800, 600)
			root := engine.Layout(doc)[0]
			if root.Width != tt.wantWidth || root.Height != tt.wantHeight {
				t.Errorf("root is %vx%v, want %vx%v", root.Width, root.Height, tt.wantWidth, tt.wantHeight)
			}
			wantScrollbars := PhysicalEdges{}
			if tt.wantWidth > 800 {
				wantScrollbars = PhysicalEdges{Right: sb, Bottom: sb}
			}
			if got := root.LayoutNode.LayoutView().ComputeScrollbars(ExcludeScrollbarGutter); got != wantScrollbars {
				t.Errorf("view scrollbars %+v, want %+v", got, wantScrollbars)
			}
		})
	}
}
