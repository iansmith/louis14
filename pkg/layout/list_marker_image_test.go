package layout

// Tests for the list-style-image marker box, Blink's LayoutListMarkerImage
// (core/layout/list/layout_list_marker_image.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an image with no natural size
// is sized by the default sizing algorithm against a default object size of
// (ascent/2 x ascent/2) (GetNaturalDimensions, :34-47; DefaultSize, :22-32),
// and a gradient is such an image (WPT css-lists/list-style-image-gradients).

import (
	"testing"

	"louis14/pkg/geometry"
	"louis14/pkg/text"
)

// buildImageMarker builds <ul><li>text</li></ul> whose li has the given
// list-style-image and a 20px font, and returns the marker's image node.
func buildImageMarker(t *testing.T, listStyleImage string) *LayoutInputNode {
	t.Helper()
	li := buildSingleListItem(t, "list-item", "list-style-image", listStyleImage, "font-size", "20px")
	marker := li.MarkerNode()
	if marker == nil {
		t.Fatalf("list-style-image: %s generates no marker", listStyleImage)
	}
	children := marker.Children()
	if len(children) == 0 || !children[0].IsListMarkerImage() {
		t.Fatalf("list-style-image: %s: the marker's first child is not a list marker image", listStyleImage)
	}
	return children[0]
}

// wantDefaultSizedMarkerImage checks that image's natural size is half the
// ascent of its 20px primary font, squared.
func wantDefaultSizedMarkerImage(t *testing.T, image *LayoutInputNode) {
	t.Helper()
	ctx := testContext()
	ascent := text.FontAscentFromFont(20, resolveFontPath(image.Style(), ctx.FontConfig), nil)
	if ascent < 10 || ascent > 20 {
		t.Fatalf("ascent of the 20px test font = %v", ascent)
	}
	got := getNaturalDimensions(ctx, image)
	want := MakeFixedNaturalSizingInfo(geometry.SizeF{Width: ascent / 2, Height: ascent / 2})
	if got != want {
		t.Errorf("natural dimensions = %+v, want %+v (ascent/2 x ascent/2)", got, want)
	}
}

// A gradient list-style-image generates an image marker of the default
// object size. That it paints the gradient is the reftest's to show.
func TestListStyleImageGradientIsDefaultSizedMarkerImage(t *testing.T) {
	for _, gradient := range []string{
		"linear-gradient(blue, blue)",
		"repeating-linear-gradient(blue, blue 2px, blue 4px)",
		"radial-gradient(blue, blue)",
		"repeating-radial-gradient(blue, blue .2em, blue .4em)",
		"conic-gradient(blue, blue)",
	} {
		wantDefaultSizedMarkerImage(t, buildImageMarker(t, gradient))
	}
}

// A gradient the gradient parser rejects is no image: it generates no marker
// box to leave blank.
func TestListStyleImageMalformedGradientIsNoMarkerImage(t *testing.T) {
	li := buildSingleListItem(t, "list-item", "list-style-image", "linear-gradient(90degree, blue, blue)")
	if marker := li.MarkerNode(); marker != nil {
		t.Errorf("a malformed gradient generates a marker with %d children", len(marker.Children()))
	}
}

// A url() image with no natural size (an SVG with no width, height or
// viewBox) takes the default object size, not the 300x150 of a replaced
// element.
func TestListStyleImageWithoutNaturalSizeIsDefaultSized(t *testing.T) {
	image := buildImageMarker(t, `url("data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' style='background: blue'></svg>")`)
	wantDefaultSizedMarkerImage(t, image)
}

// A ::marker content: url() image is a plain LayoutImage, not a
// LayoutListMarkerImage, so with no natural size it keeps a replaced
// element's 300x150: the default object size is LayoutListMarkerImage's alone.
func TestMarkerContentImageWithoutNaturalSizeIsNotDefaultSized(t *testing.T) {
	fl := layoutFallbackHTML(t, `<!DOCTYPE html><style>li::marker { content: url("data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg'></svg>") }</style><ul><li>text</li></ul>`, nil)
	var find func(b *Box) *Box
	find = func(b *Box) *Box {
		if b.Node != nil && b.Node.TagName == "img" {
			return b
		}
		for _, c := range b.Children {
			if found := find(c); found != nil {
				return found
			}
		}
		return nil
	}
	img := find(fl.root)
	if img == nil {
		t.Fatal("no image box in the marker")
	}
	if img.Width != 300 || img.Height != 150 {
		t.Errorf("content image is %vx%v, want 300x150", img.Width, img.Height)
	}
}
