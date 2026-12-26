package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// The HTML content of a <foreignObject> is laid out as a block of the size of
// its x, y, width and height, and painted in the SVG content's order and
// coordinate system (LayoutSVGForeignObject, core/layout/svg/
// layout_svg_foreign_object.cc:96-177; SVGRootPainter and
// SVGContainerPainter, core/paint/svg_root_painter.cc:83-92 and
// svg_container_painter.cc:137-146 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The pixels are Chrome 159's.
func TestSVGForeignObject_Paint(t *testing.T) {
	w, g, b, y := canvasWhite, canvasGreen, gutterTestBlue, gutterTestYellow
	type px struct {
		x, y int
		want color.RGBA
	}
	for _, tc := range []struct {
		name, css, html string
		pixels          []px
	}{
		{"viewBox scale", "",
			`<svg width=200 height=200 viewBox="0 0 100 100"><foreignObject x=10 y=20 width=50 height=40><div class=g style="width:30px;height:30px"></div></foreignObject></svg>`,
			[]px{{22, 42, g}, {78, 98, g}, {18, 60, w}, {82, 60, w}, {50, 38, w}, {50, 102, w}}},
		{"transforms of the ancestors", "",
			`<svg width=300 height=200><g transform="translate(20 30) scale(2)"><g transform="rotate(90 20 20)"><foreignObject x=10 y=5 width=50 height=20><div class=g style="width:30px;height:10px"></div></foreignObject></g></g></svg>`,
			[]px{{72, 52, g}, {88, 108, g}, {68, 80, w}, {92, 80, w}, {80, 48, w}, {80, 112, w}}},
		{"own transform", "",
			`<svg width=200 height=200><foreignObject x=50 y=50 width=50 height=50 style="transform:rotate(90deg);transform-box:fill-box;transform-origin:0 0"><div class=g style="height:20px"></div></foreignObject></svg>`,
			[]px{{32, 52, g}, {48, 98, g}, {28, 75, w}, {52, 75, w}, {40, 48, w}}},
		{"overflow is clipped", "",
			`<svg width=200 height=200 viewBox="0 0 50 50"><foreignObject x=5 y=5 width=20 height=20><div class=g style="width:100px;height:100px"></div></foreignObject></svg>`,
			[]px{{22, 22, g}, {98, 98, g}, {102, 50, w}, {50, 102, w}}},
		{"overflow:visible", "foreignObject{overflow:visible}",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=50 height=50><div class=g style="width:100px;height:100px"></div></foreignObject></svg>`,
			[]px{{22, 22, g}, {118, 118, g}, {122, 50, w}}},
		{"border and padding are in the size, margin is ignored", "foreignObject{background:green;border:5px solid blue;padding:7px;margin:9px}",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=80 height=80></foreignObject></svg>`,
			[]px{{22, 22, b}, {97, 97, b}, {27, 27, g}, {92, 92, g}, {18, 50, w}, {102, 50, w}}},
		{"the svg's border and padding", "svg{border:5px solid blue;padding:10px;margin:7px}",
			`<svg width=100 height=100><foreignObject x=10 y=10 width=50 height=50><div class=g style="height:50px"></div></foreignObject></svg>`,
			[]px{{33, 33, g}, {80, 80, g}, {30, 50, w}, {84, 50, w}}},
		{"min and max sizes are ignored", "foreignObject{min-width:80px;max-height:20px;background:green}",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=50 height=50></foreignObject></svg>`,
			[]px{{68, 68, g}, {72, 30, w}, {30, 72, w}}},
		{"negative and missing sizes", "foreignObject{overflow:visible}",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=-10><div class=g style="width:50px;height:50px"></div></foreignObject></svg>`,
			[]px{{22, 22, g}, {68, 68, g}, {72, 50, w}, {15, 15, w}}},
		{"display:inline is a block", "foreignObject{display:inline;background:blue}",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=80 height=80><div class=g style="width:50%;height:50%"></div></foreignObject></svg>`,
			[]px{{22, 22, g}, {58, 58, g}, {62, 62, b}, {98, 98, b}, {102, 50, w}}},
		{"display:flex is a block", "foreignObject{display:flex;background:blue;justify-content:flex-end}",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=80 height=80><div class=g style="width:50%;height:50%"></div></foreignObject></svg>`,
			[]px{{22, 22, g}, {58, 58, g}, {62, 30, b}}},
		{"writing-mode", "foreignObject{writing-mode:vertical-rl;background:blue}",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=100 height=60><div class=g style="inline-size:30px;block-size:20px"></div></foreignObject></svg>`,
			[]px{{102, 22, g}, {118, 48, g}, {98, 30, b}, {110, 52, b}, {110, 82, w}}},
		{"nested svg", "",
			`<svg width=200 height=200><svg x=20 y=20 width=100 height=100 viewBox="0 0 50 50"><foreignObject x=5 y=5 width="50%" height="100%"><div class=g style="height:100%"></div></foreignObject></svg></svg>`,
			[]px{{32, 32, g}, {78, 118, g}, {82, 50, w}, {50, 122, w}, {28, 50, w}}},
		{"contains absolutely positioned content", "",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=100 height=100><div class=g style="position:absolute;right:0;bottom:0;width:30px;height:30px"></div></foreignObject></svg>`,
			[]px{{92, 92, g}, {118, 118, g}, {88, 100, w}, {122, 100, w}}},
		{"contains fixed positioned content", "",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=100 height=100><div class=b style="position:fixed;left:10px;top:50%;width:30px;height:30px"></div></foreignObject></svg>`,
			[]px{{32, 72, b}, {58, 98, b}, {28, 80, w}, {50, 68, w}}},
		{"paint order", "",
			`<svg width=200 height=200><rect width=100 height=100 fill="red"/><foreignObject width=100 height=100><div class=g style="height:100px;position:relative;z-index:5"></div></foreignObject><rect x=50 y=50 width=100 height=100 fill="blue"/></svg>`,
			[]px{{10, 10, g}, {48, 90, g}, {60, 60, b}, {140, 140, b}}},
		{"position and z-index are ignored", "",
			`<svg width=200 height=200><foreignObject width=80 height=80 style="position:relative;z-index:5;left:30px"><div class=g style="height:80px"></div></foreignObject><rect x=40 y=40 width=80 height=80 fill="blue"/></svg><div style="position:absolute;top:0;left:0;width:20px;height:20px;background:yellow"></div>`,
			[]px{{10, 10, y}, {30, 30, g}, {60, 60, b}, {90, 20, w}}},
		{"opacity", "",
			`<svg width=200 height=200><rect width=100 height=100 fill="blue"/><foreignObject x=20 y=20 width=50 height=50 opacity=0><div class=g style="height:50px"></div></foreignObject><g opacity=0.999><foreignObject x=100 y=100 width=50 height=50><div class=g style="height:50px"></div></foreignObject></g></svg>`,
			[]px{{40, 40, b}, {125, 125, g}, {98, 125, w}, {152, 125, w}}},
		{"clip-path", "",
			`<svg width=200 height=200 viewBox="0 0 100 100"><clipPath id=c><rect x=10 y=10 width=20 height=20 /></clipPath><foreignObject x=10 y=10 width=50 height=50 clip-path="url(#c)"><div class=g style="height:50px"></div></foreignObject><foreignObject x=50 y=50 width=40 height=40 style="clip-path:inset(10px)"><div class=g style="height:50px"></div></foreignObject></svg>`,
			[]px{{22, 22, g}, {58, 58, g}, {62, 40, w}, {122, 122, g}, {158, 158, g}, {118, 140, w}, {162, 140, w}}},
		{"mask", "",
			`<svg width=200 height=200 viewBox="0 0 100 100"><mask id=m maskUnits=userSpaceOnUse x=0 y=0 width=100 height=100><rect x=10 y=10 width=20 height=20 fill="white"/></mask><foreignObject x=10 y=10 width=50 height=50 mask="url(#m)"><div class=g style="height:50px"></div></foreignObject><foreignObject x=60 y=60 width=30 height=30 mask="url(#none)"><div class=g style="height:50px"></div></foreignObject></svg>`,
			[]px{{23, 23, g}, {57, 57, g}, {63, 40, w}, {123, 123, g}, {177, 177, g}, {183, 150, w}}},
		{"mask of a hidden element with visible content", "",
			`<svg width=200 height=200><mask id=m maskUnits=userSpaceOnUse x=0 y=0 width=100 height=100><rect width=40 height=40 fill="white"/></mask><foreignObject x=10 y=10 width=50 height=50 mask="url(#m)" visibility=hidden><div class=g style="height:50px;visibility:visible"></div></foreignObject></svg>`,
			[]px{{12, 12, g}, {38, 38, g}, {42, 20, w}, {20, 42, w}}},
		{"filter", "",
			`<svg width=200 height=200 viewBox="0 0 100 100"><filter id=f><feOffset dx=10 dy=5 /></filter><g transform="translate(10 10)"><foreignObject width=30 height=30 filter="url(#f)"><div class=g style="height:30px"></div></foreignObject></g><g filter="url(#f)"><foreignObject x=60 y=60 width=20 height=20><div class=b style="height:30px"></div></foreignObject></g></svg>`,
			[]px{{43, 33, g}, {83, 83, g}, {37, 50, w}, {60, 27, w}, {89, 50, w}, {60, 89, w}, {143, 133, b}, {160, 160, b}, {137, 140, w}, {150, 127, w}}},
		{"backdrop-filter", "",
			`<svg width=200 height=200 viewBox="0 0 100 100"><rect width=100 height=100 fill="yellow"/><g transform="translate(10 10)"><foreignObject width=30 height=30 style="backdrop-filter:invert(1)"></foreignObject></g><g transform="translate(50 50) rotate(45)"><foreignObject width=20 height=20 style="backdrop-filter:invert(1)"></foreignObject></g></svg>`,
			[]px{{22, 22, b}, {77, 77, b}, {18, 50, y}, {82, 50, y}, {100, 105, b}, {100, 150, b}, {80, 128, b}, {80, 108, y}, {120, 108, y}}},
		{"visible content of hidden elements", "",
			`<svg width=200 height=200><foreignObject x=0 y=0 width=50 height=50 visibility=hidden><div class=g style="height:25px;visibility:visible"></div></foreignObject><g visibility=hidden><foreignObject x=60 y=0 width=50 height=50><div class=g style="height:25px;visibility:visible"></div></foreignObject></g></svg>`,
			[]px{{25, 12, g}, {25, 30, w}, {85, 12, g}, {85, 30, w}}},
		{"in hidden containers", "",
			`<svg width=200 height=200><defs><foreignObject width=50 height=50><div class=g style="height:50px"></div></foreignObject></defs><mask id=m><foreignObject width=50 height=50><div style="height:50px;background:white"></div></foreignObject></mask><clipPath id=c><foreignObject width=50 height=50><div style="height:50px;background:white"></div></foreignObject></clipPath><rect x=60 width=50 height=50 mask="url(#m)" fill="blue"/><rect width=50 height=50 clip-path="url(#c)" fill="blue"/><rect x=120 width=50 height=50 fill="blue"/></svg>`,
			[]px{{25, 25, w}, {85, 25, w}, {140, 25, b}}},
		{"not in the copy of a use", "",
			`<svg width=200 height=200><g id=gg><rect width=20 height=20 fill="blue"/><foreignObject x=20 width=50 height=50><div class=g style="height:50px"></div></foreignObject></g><use href="#gg" y=80 /></svg>`,
			[]px{{10, 10, b}, {40, 25, g}, {10, 90, b}, {40, 100, w}}},
		{"svg in the content", "",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=100 height=100><svg width=60 height=60 style="background:blue"><rect x=10 y=10 width=20 height=20 fill="green"/><foreignObject x=30 y=30 width=20 height=20><div style="background:yellow;height:20px"></div></foreignObject></svg></foreignObject></svg>`,
			[]px{{22, 22, b}, {32, 32, g}, {48, 48, g}, {52, 52, y}, {68, 68, y}, {72, 72, b}, {82, 50, w}, {12, 12, w}}},
		{"transform-origin of an svg in the content", "",
			`<svg width=200 height=200><foreignObject x=20 y=20 width=100 height=100><svg width=60 height=30 style="background:blue;transform:rotate(90deg)"></svg></foreignObject></svg>`,
			[]px{{37, 22, b}, {63, 63, b}, {33, 40, w}, {67, 40, w}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}.g{background:green}.b{background:blue}`+tc.css+`</style><body>`+tc.html, 300, 220)
			for _, p := range tc.pixels {
				wantPixel(t, img, p.x, p.y, p.want, "Chrome's color")
			}
		})
	}
}
