package render

import (
	"image"
	"testing"
)

// TestEffectCanUseCurrentClipAsOutputClip — an effect loses its output clip
// only when an absolute or fixed descendant's containing block is outside the
// clip the effect's box paints under
// (FragmentPaintPropertyTreeBuilder::EffectCanUseCurrentClipAsOutputClip,
// core/paint/paint_property_tree_builder.cc:1998-2033 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1856-1892 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Painting leaves no clip applied
// either way.
func TestEffectCanUseCurrentClipAsOutputClip(t *testing.T) {
	for _, tc := range []struct {
		name, clipStyle, effectStyle, child string
		want                                bool
	}{
		{"no child", "overflow:hidden", "opacity:.5", ``, true},
		{"absolute child escapes", "overflow:hidden", "opacity:.5", `<p style="position:absolute">x</p>`, false},
		{"fixed child escapes", "overflow:hidden", "opacity:.5", `<p style="position:fixed">x</p>`, false},
		{"nested absolute child escapes", "overflow:hidden", "opacity:.5", `<div><p style="position:absolute">x</p></div>`, false},
		{"effect box contains the child", "overflow:hidden", "opacity:.5;position:relative", `<p style="position:absolute">x</p>`, true},
		{"clip box contains the child", "overflow:hidden;position:relative", "opacity:.5", `<p style="position:absolute">x</p>`, true},
		{"no clip", "", "opacity:.5", `<p style="position:absolute">x</p>`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := layoutAndBuildPaintTree(t, `<!DOCTYPE html><body style="margin:0">`+
				`<div style="width:50px;height:50px;`+tc.clipStyle+`">`+
				`<div id="e" style="width:80px;height:80px;`+tc.effectStyle+`">`+tc.child+`</div></div>`)
			r := NewRendererForImage(image.NewRGBA(image.Rect(0, 0, 100, 100)))
			r.clipTree = newClipTreeBuilder(root)
			layer := layerWithID(t, root, "e")
			if got := r.effectCanUseCurrentClipAsOutputClip(layer); got != tc.want {
				t.Errorf("effectCanUseCurrentClipAsOutputClip = %v, want %v", got, tc.want)
			}
			r.paintLayer(root)
			if len(r.clipStack) != 0 {
				t.Errorf("%d clips applied after paint, want 0", len(r.clipStack))
			}
			for b, n := range r.clipTree.contents {
				if n != nil && n.applied != 0 {
					t.Errorf("clip of %p still counts %d entries", b, n.applied)
				}
			}
		})
	}
}

// TestNeedsEffect — a group with opacity, a blend mode or isolation needs an
// effect; one that paints through its mask does not, as its MaskClip clips all
// its contents, out-of-flow ones included.
func TestNeedsEffect(t *testing.T) {
	for _, tc := range []struct {
		style, child string
		want         bool
	}{
		{"opacity:1;position:relative;z-index:0", ``, false},
		{"opacity:.5", ``, true},
		{"mix-blend-mode:lighten", ``, true},
		{"position:relative;z-index:0", `<p style="mix-blend-mode:lighten">x</p>`, true},
		{"opacity:.5;mask-image:linear-gradient(black,black)", ``, false},
	} {
		root, _ := layoutAndBuildPaintTree(t, `<!DOCTYPE html><div id="e" style="`+tc.style+`">`+tc.child+`</div>`)
		r := NewRendererForImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
		if got := r.needsEffect(layerWithID(t, root, "e")); got != tc.want {
			t.Errorf("needsEffect(%q, %q) = %v, want %v", tc.style, tc.child, got, tc.want)
		}
	}
}
