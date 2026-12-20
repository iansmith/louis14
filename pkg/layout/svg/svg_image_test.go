package svg

import (
	"image"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/images"
)

// fakeImageResource is a LayoutImageResource with a natural width and
// height (0 for none) and a natural ratio.
type fakeImageResource struct {
	natural, ratio geometry.SizeF
	errorOccurred  bool
}

func (f fakeImageResource) ErrorOccurred() bool         { return f.errorOccurred }
func (f fakeImageResource) AspectRatio() geometry.SizeF { return f.ratio }
func (f fakeImageResource) ConcreteObjectSize(def geometry.SizeF) geometry.SizeF {
	if f.natural.IsEmpty() {
		return def
	}
	return f.natural
}
func (f fakeImageResource) Image() (image.Image, *images.SVGImage) { return nil, nil }

// LayoutSVGImage::CalculateObjectSize (core/layout/svg/layout_svg_image.cc:
// 95-138 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a width or height
// that is auto (or negative) comes from the image's natural dimensions.
func TestSVGImage_CalculateObjectSize(t *testing.T) {
	natural := fakeImageResource{natural: geometry.SizeF{Width: 40, Height: 20}, ratio: geometry.SizeF{Width: 40, Height: 20}}
	noRatio := fakeImageResource{natural: geometry.SizeF{Width: 40, Height: 20}}
	none := fakeImageResource{}
	size := func(w, h float64) geometry.SizeF { return geometry.SizeF{Width: w, Height: h} }
	for _, tc := range []struct {
		name     string
		attrs    map[string]string
		resource LayoutImageResource
		want     geometry.SizeF
	}{
		{"both set", map[string]string{"width": "10", "height": "30"}, natural, size(10, 30)},
		{"both auto", nil, natural, size(40, 20)},
		{"both auto, no natural size", nil, none, size(300, 150)},
		{"auto height follows the ratio", map[string]string{"width": "80"}, natural, size(80, 40)},
		{"auto width follows the ratio", map[string]string{"height": "30"}, natural, size(60, 30)},
		{"auto height, no ratio", map[string]string{"width": "80"}, noRatio, size(80, 20)},
		{"auto width, no ratio", map[string]string{"height": "30"}, noRatio, size(40, 30)},
		{"an auto attribute is auto", map[string]string{"width": "auto", "height": "30"}, natural, size(60, 30)},
		{"negative width is auto", map[string]string{"width": "-5", "height": "30"}, natural, size(60, 30)},
		{"broken image keeps the style size", map[string]string{"width": "80"}, fakeImageResource{errorOccurred: true}, size(80, 0)},
		{"no resource keeps the style size", map[string]string{"height": "30"}, nil, size(0, 30)},
	} {
		attrs := map[string]string{"href": "a.png", "x": "5", "y": "7"}
		for k, v := range tc.attrs {
			attrs[k] = v
		}
		img := NewSVGImage(&fakeAdapter{tag: "image", attrs: attrs}, nil, NewSVGLengthContext(size(200, 100)))
		img.UpdateSVGLayout(SVGLayoutInfo{ImageResources: func(string, *css.Style) LayoutImageResource { return tc.resource }})
		if got, want := img.ObjectBoundingBox(), geometry.NewRectF(5, 7, tc.want.Width, tc.want.Height); got != want {
			t.Errorf("%s: box = %v, want %v", tc.name, got, want)
		}
	}

	// An element with no href has no image: the loader is not asked.
	img := NewSVGImage(&fakeAdapter{tag: "image"}, nil, NewSVGLengthContext(size(200, 100)))
	img.UpdateSVGLayout(SVGLayoutInfo{ImageResources: func(string, *css.Style) LayoutImageResource {
		t.Error("the loader was asked for an element with no href")
		return natural
	}})
	if got := img.ObjectBoundingBox(); !got.IsEmpty() {
		t.Errorf("no image: box = %v, want empty", got)
	}
}
