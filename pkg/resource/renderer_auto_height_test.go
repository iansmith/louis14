package resource

import (
	"image/color"
	"testing"
)

// PR #602 review, finding 2: RenderAutoHeight lays the page out in a tall
// viewport and paints into a target as tall as the content. The viewport's
// horizontal scrollbar is at the bottom of that tall viewport, not of the
// target, so no content row is clipped for it.
func TestRenderAutoHeight_ViewportScrollbarDoesNotClipContent(t *testing.T) {
	const page = `<!doctype html><html style="margin:0;overflow-x:scroll;background:blue"><body style="margin:0"><div style="height:100px;background:lime"></div></body></html>`
	img, err := NewLouis14Renderer(nil).RenderAutoHeight(page, 200)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Dy(); got != 100 {
		t.Fatalf("image is %d tall, want 100", got)
	}
	lime := color.RGBA{0, 255, 0, 255}
	for _, y := range []int{0, 50, 82, 83, 99} {
		if c := img.RGBAAt(100, y); c != lime {
			t.Errorf("row %d is %v, want the content's lime", y, c)
		}
	}
}
