package render

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/layout"
)

// background-size components are <length-percentage [0,∞]> values: calc()
// and the other math functions included (LOU-864, LOU-813;
// ConsumeBackgroundSize, core/css/properties/css_parsing_utils.cc:5182 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A math result below zero is
// zero (CalculationValue::Evaluate, platform/geometry/calculation_value.cc:
// 49-51 @ feb46ee808abee961e9321277b70b55697d3f8ad) before an auto side is
// resolved from the ratio (CalculateFillTileSize, core/paint/
// background_image_geometry.cc:406 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

// sizeTestStyleFor cascades an element with decl at an 800x600 viewport.
func sizeTestStyleFor(t *testing.T, decl string) *css.Style {
	t.Helper()
	doc, err := html.Parse(`<div id="d" style="font-size: 20px; background-image: url(a.png); ` + decl + `"></div>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	return css.ApplyStylesToDocument(doc, 800, 600)[doc.Root.ElementByID("d")]
}

func sizeTestLayers(s *css.Style) []*css.FillLayer {
	var out []*css.FillLayer
	for l := s.GetBackgroundLayers(); l != nil; l = l.Next {
		out = append(out, l)
	}
	return out
}

func TestBackgroundSizeTileSize(t *testing.T) {
	image := layout.MakeFixedNaturalSizingInfo(geometry.SizeF{Width: 32, Height: 32})
	gradient := layout.NaturalSizingInfoNone()
	area := sz(200, 50)

	cases := []struct {
		name, size string
		info       layout.NaturalSizingInfo
		want       geometry.PhysicalSize
	}{
		// calc-background-size-1.html #one and #two.
		{"px plus percent", "calc(50px + 50%) calc(100% - 30px)", image, sz(150, 20)},
		{"negative second value", "calc(50px + 50%) calc(10px - 50%)", image, sz(150, 0)},
		{"calc of px", "calc(10px + 5px) calc(40px - 20px)", image, sz(15, 20)},
		{"calc of percent", "calc(25% + 25%) calc(50% + 10%)", image, sz(100, 30)},
		{"negative calc", "calc(-10px) calc(-10%)", image, sz(0, 0)},
		{"negative height before ratio", "auto calc(10px - 50%)", image, sz(1, 0)},
		{"max and min", "max(10px, 20px) min(50%, 30px)", image, sz(20, 25)},
		{"clamp with vw and percent", "clamp(1px, 2vw, 30px) clamp(10px, 50%, 40px)", image, sz(16, 25)},
		{"min and max with viewport units", "min(50%, 5vw) max(1vh, 10%)", image, sz(40, 6)},
		{"one value keeps the ratio", "calc(10px + 10%)", image, sz(30, 30)},
		{"one value without a ratio", "calc(10px + 10%)", gradient, sz(30, 50)},
		{"em", "calc(1em + 1px) 1em", image, sz(21, 20)},
		{"gradient calc", "calc(50px + 50%) calc(100% - 30px)", gradient, sz(150, 20)},
		{"cover", "Cover", image, sz(200, 200)},
		{"contain", "CONTAIN", image, sz(50, 50)},
		{"auto", "auto auto", image, sz(32, 32)},
		{"zero in other spellings", "0.0 +0", image, sz(0, 0)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := sizeTestStyleFor(t, "background-size: "+c.size)
			layers := sizeTestLayers(s)
			if len(layers) != 1 {
				t.Fatalf("got %d layers", len(layers))
			}
			if got := calcTile(t, layers[0], c.info, area); got != c.want {
				t.Errorf("layer tile for %q = %v, want %v", c.size, got, c.want)
			}
			// GetBackgroundSize, the other reader of the property.
			if got := calcTile(t, &css.FillLayer{Size: s.GetBackgroundSize()}, c.info, area); got != c.want {
				t.Errorf("GetBackgroundSize tile for %q = %v, want %v", c.size, got, c.want)
			}
		})
	}
}

func TestBackgroundSizeTileSizeLayersAndVar(t *testing.T) {
	image := layout.MakeFixedNaturalSizingInfo(geometry.SizeF{Width: 32, Height: 32})
	cases := []struct {
		name, decl string
		want       []geometry.PhysicalSize
	}{
		{"several layers", "background-image: url(a.png), url(b.png); background-size: calc(10px + 5px) 20px, calc(50% - 10px) auto",
			[]geometry.PhysicalSize{sz(15, 20), sz(90, 90)}},
		// `auto` is a size a layer specifies (CSSToStyleMap::MapFillSize,
		// core/css/resolver/css_to_style_map.cc:155 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so no other layer's
		// replaces it.
		{"auto item first", "background-image: url(a.png), url(b.png); background-size: auto, 10px",
			[]geometry.PhysicalSize{sz(32, 32), sz(10, 10)}},
		{"auto item last", "background-image: url(a.png), url(b.png); background-size: 10px, auto",
			[]geometry.PhysicalSize{sz(10, 10), sz(32, 32)}},
		{"size on the second shorthand layer", "background: url(a.png), url(b.png) 0 0 / 10px",
			[]geometry.PhysicalSize{sz(32, 32), sz(10, 10)}},
		// LOU-813: a size from var() in the shorthand.
		{"var zero", "--z: 0; background: url(a.png) no-repeat 0 0 / var(--z)",
			[]geometry.PhysicalSize{sz(0, 1)}},
		{"var list and calc layer", "--z: 10px 20px; background: url(a.png) 0 0 / var(--z), url(b.png) 0 0 / calc(1em + 2px) auto",
			[]geometry.PhysicalSize{sz(10, 20), sz(22, 22)}},
		{"var inside calc", "--z: 50%; background-size: var(--z) calc(var(--z) + 1px)",
			[]geometry.PhysicalSize{sz(100, 26)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			layers := sizeTestLayers(sizeTestStyleFor(t, c.decl))
			if len(layers) != len(c.want) {
				t.Fatalf("got %d layers, want %d", len(layers), len(c.want))
			}
			for i, l := range layers {
				if got := calcTile(t, l, image, sz(200, 50)); got != c.want[i] {
					t.Errorf("layer %d tile = %v, want %v", i, got, c.want[i])
				}
			}
		})
	}
}
