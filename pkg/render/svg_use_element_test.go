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

// A <symbol> is drawn only through a <use>, in a viewport of its own with the
// width and height of the <use> (SVGSymbolElement::CreateLayoutObject,
// core/svg/svg_symbol_element.cc:40-45; TransferUseWidthAndHeightIfNeeded,
// core/svg/svg_use_element.cc:151-184, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSVGUse_Symbol(t *testing.T) {
	const symbol = `<symbol id="s" viewBox="0 0 10 10"><rect class="r" width="5" height="50"/></symbol>`
	for _, c := range []struct {
		name, body string
		in, out    [2]int
	}{
		{"where it is written", symbol + `<rect class="r" x="100" width="20" height="20"/>`, [2]int{110, 10}, [2]int{2, 2}},
		{"in a <g>", `<g>` + symbol + `</g><rect class="r" x="100" width="20" height="20"/>`, [2]int{110, 10}, [2]int{2, 2}},
		{"scaled to the size of the <use>", symbol + `<use href="#s" x="20" width="40" height="40"/>`, [2]int{35, 35}, [2]int{45, 10}},
		{"clipped to its viewport", symbol + `<use href="#s" x="20" width="40" height="40"/>`, [2]int{25, 5}, [2]int{25, 45}},
		{"its own size", `<symbol id="s" viewBox="0 0 10 10" width="20" height="20"><rect class="r" width="10" height="10"/></symbol><use href="#s"/>`, [2]int{15, 15}, [2]int{25, 5}},
		{"in a nested <use>", symbol + `<defs><use id="n" href="#s" width="40" height="40"/></defs><use href="#n" x="60"/>`, [2]int{75, 35}, [2]int{5, 5}},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := renderUsePage(t, c.body)
			wantPixel(t, img, c.in[0], c.in[1], canvasGreen, "inside")
			wantPixel(t, img, c.out[0], c.out[1], canvasWhite, "outside")
		})
	}
}

// The width and height of a <use> replace those of the <svg> it copies.
func TestSVGUse_SizeOfSVG(t *testing.T) {
	img := renderUsePage(t, `<defs><svg id="s" width="10" height="10"><rect class="r" width="100" height="100"/></svg></defs><use href="#s" width="50"/>`)
	wantPixel(t, img, 45, 5, canvasGreen, "50px wide")
	wantPixel(t, img, 45, 15, canvasWhite, "10px high")
}

// A <use> in a <clipPath> clips with the shape it references directly
// (SVGUseElement::ToClipPath and VisibleTargetGraphicsElementForClipping,
// core/svg/svg_use_element.cc:524-560 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSVGUse_InClipPath(t *testing.T) {
	const defs = `<defs><circle id="c" cx="20" cy="20" r="20"/><g id="g"><rect width="40" height="40"/></g>
<clipPath id="k"><use href="#c" x="40"/></clipPath><clipPath id="k2"><use href="#c"/><use href="#g" x="60"/></clipPath>
<clipPath id="indirect"><use href="#g"/></clipPath></defs>`
	img := renderUsePage(t, defs+`<rect class="r" width="120" height="120" clip-path="url(#k)"/>`)
	wantPixel(t, img, 60, 20, canvasGreen, "the center of the circle")
	wantPixel(t, img, 43, 3, canvasWhite, "the corner of the circle's box")
	wantPixel(t, img, 20, 20, canvasWhite, "where the circle is without x")
	img = renderUsePage(t, defs+`<rect class="r" width="120" height="120" clip-path="url(#k2)"/>`)
	wantPixel(t, img, 80, 20, canvasWhite, "a <use> of a <g> adds nothing")
	img = renderUsePage(t, defs+`<rect class="r" width="120" height="120" clip-path="url(#indirect)"/>`)
	wantPixel(t, img, 20, 20, canvasWhite, "a <use> of a <g> alone clips everything away")
}
