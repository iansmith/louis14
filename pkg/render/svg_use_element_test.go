package render_test

import (
	"image"
	"testing"

	"louis14/pkg/render"
)

// A <use> paints a copy of the element it references (SVGUseElement and
// LayoutSVGTransformableContainer::UpdateLocalTransform, core/layout/svg/
// layout_svg_transformable_container.cc:76-97 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

func renderUsePage(t *testing.T, body string) *image.RGBA {
	t.Helper()
	return render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}.r{fill:green}</style>
<svg width="120" height="120"><defs><rect id="r" class="r" width="20" height="20"/></defs>`+body+`</svg>`, 120, 120)
}

func TestSVGUse_Paints(t *testing.T) {
	for _, c := range []struct {
		name, use string
		in, out   [2]int
	}{
		{"in place", `<use href="#r"/>`, [2]int{10, 10}, [2]int{30, 10}},
		{"x and y", `<use href="#r" x="40" y="30"/>`, [2]int{50, 40}, [2]int{10, 10}},
		{"percentages", `<use href="#r" x="50%" y="25%"/>`, [2]int{70, 40}, [2]int{10, 10}},
		{"position in CSS", `<use href="#r" x="1" style="x: 40px"/>`, [2]int{50, 10}, [2]int{10, 10}},
		{"inside the transform attribute", `<use href="#r" x="20" transform="scale(2)"/>`, [2]int{70, 30}, [2]int{30, 10}},
		{"inside a CSS transform", `<use href="#r" x="20" style="transform: scale(2)"/>`, [2]int{70, 30}, [2]int{30, 10}},
		{"a percentage of its box", `<use href="#r" x="40" style="transform-box: fill-box; transform: translateX(200%)"/>`, [2]int{90, 10}, [2]int{50, 10}},
		{"display: contents", `<use href="#r" x="40" style="display: contents"/>`, [2]int{10, 10}, [2]int{50, 10}},
		{"nested", `<defs><use id="n" href="#r" x="40"/></defs><use href="#n" y="40"/>`, [2]int{50, 50}, [2]int{50, 10}},
		{"an <svg>", `<defs><svg id="s" width="10" height="10"><rect class="r" width="50" height="50"/></svg></defs><use href="#s" x="40"/>`, [2]int{45, 5}, [2]int{55, 5}},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := renderUsePage(t, c.use)
			wantPixel(t, img, c.in[0], c.in[1], canvasGreen, "the copy")
			wantPixel(t, img, c.out[0], c.out[1], canvasWhite, "outside the copy")
		})
	}
}

func TestSVGUse_PaintsNothing(t *testing.T) {
	for name, body := range map[string]string{
		"display: none": `<use href="#r" style="display: none"/>`,
		"in defs":       `<defs><use href="#r"/></defs>`,
		"its children":  `<use><rect class="r" width="20" height="20"/></use>`,
	} {
		t.Run(name, func(t *testing.T) {
			wantPixel(t, renderUsePage(t, body), 10, 10, canvasWhite, "nothing is painted")
		})
	}
}

// A <use> counts toward the bounding box of its parent where it paints: the
// group's box is 80px wide.
func TestSVGUse_BoxPropagatesToGroup(t *testing.T) {
	img := renderUsePage(t, `<g style="transform-box: fill-box; transform: translateX(50%)"><rect width="10" height="20" class="r"/><use href="#r" x="60"/></g>`)
	wantPixel(t, img, 45, 10, canvasGreen, "the group moved by 40px")
	wantPixel(t, img, 35, 10, canvasWhite, "left of the group")
}
