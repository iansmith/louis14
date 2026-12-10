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

// PR #602 review round 2, findings 1 and 3: RenderAutoHeight's 10000px
// viewport height is a placeholder, not a viewport. A page taller than it
// is painted to its end, and no vertical auto scrollbar is judged against
// it: the target is as tall as the content, so nothing scrolls vertically.
func TestRenderAutoHeight_TallerThanThePlaceholderViewport(t *testing.T) {
	lime := color.RGBA{0, 255, 0, 255}
	tests := []struct {
		name, css string
	}{
		{"no overflow property", ""},
		{"root overflow-x hidden", "html { overflow-x: hidden }"},
		{"body overflow auto", "body { overflow: auto }"},
		{"root overflow auto", "html { overflow: auto }"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page := `<!doctype html><style>html, body { margin: 0 } ` + tt.css + `</style><div style="height:12000px;background:lime"></div>`
			img, err := NewLouis14Renderer(nil).RenderAutoHeight(page, 200)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.Bounds().Dy(); got != 12000 {
				t.Fatalf("image is %d tall, want 12000", got)
			}
			for _, pt := range [][2]int{{100, 50}, {195, 50}, {100, 11990}, {195, 11990}} {
				if c := img.RGBAAt(pt[0], pt[1]); c != lime {
					t.Errorf("pixel (%d, %d) is %v, want the content's lime", pt[0], pt[1], c)
				}
			}
		})
	}
}

// PR #602 review round 2, finding 1: the view's painter works in the
// target, which can be wider than the viewport layout used (a meta viewport
// width); content past the layout viewport's width is painted, and the
// canvas covers the whole target.
func TestRenderAutoHeight_TargetWiderThanTheMetaViewport(t *testing.T) {
	const page = `<!doctype html><html style="margin:0;background:blue"><head><meta name="viewport" content="width=100"></head><body style="margin:0"><div style="width:180px;height:50px;background:lime"></div></body></html>`
	img, err := NewLouis14Renderer(nil).RenderAutoHeight(page, 200)
	if err != nil {
		t.Fatal(err)
	}
	lime, blue := color.RGBA{0, 255, 0, 255}, color.RGBA{0, 0, 255, 255}
	for x, want := range map[int]color.RGBA{50: lime, 150: lime, 190: blue} {
		if c := img.RGBAAt(x, 25); c != want {
			t.Errorf("pixel (%d, 25) is %v, want %v", x, c, want)
		}
	}
}
