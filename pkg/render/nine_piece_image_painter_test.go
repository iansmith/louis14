package render

// LOU-1327: a border-image source is sized against the border image area
// (the default object size) by StyleImage::ImageSize and drawn at that size,
// which is also what border-image-slice counts in. Mirrors
// NinePieceImagePainter::Paint (core/paint/nine_piece_image_painter.cc:
// 184-243 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

import (
	"image/color"
	"testing"
)

// borderImageSVG is a blue image with a lime side×side square at its origin,
// in user units: the square's extent in the top-left corner piece shows how
// many image units that piece was sliced from. root holds the root element's
// sizing attributes.
func borderImageSVG(root, side string) string {
	return svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" ` + root + `>` +
		`<rect width="100%" height="100%" fill="blue"/>` +
		`<rect width="` + side + `" height="` + side + `" fill="lime"/></svg>`)
}

// borderImagePage is a 100x100 div at the page origin with a 50px border,
// carrying extra declarations.
func borderImagePage(extra string) string {
	return `<!DOCTYPE html><body style="margin:0">
<div style="width:100px; height:100px; border:50px solid red; ` + extra + `"></div>`
}

func TestBorderImage_SourceSizedByDefaultObjectSize(t *testing.T) {
	var (
		lime = color.RGBA{0, 255, 0, 255}
		blue = color.RGBA{0, 0, 255, 255}
		red  = color.RGBA{255, 0, 0, 255}
	)
	type borderImageCase struct {
		name, extra string
		probes      []ringProbe
	}
	// keepsBorder is a source that cannot render: the box border paints.
	keepsBorder := func(name, src string) borderImageCase {
		return borderImageCase{name, `border-image: url(` + src + `) 40`,
			[]ringProbe{{10, 10, red, "corner"}}}
	}
	// drawsBlue is a source that fills the corner piece with the SVG's blue.
	drawsBlue := func(name, svg string) borderImageCase {
		return borderImageCase{name, `border-image: url(` + svgDataURI(svg) + `) 40`,
			[]ringProbe{{10, 10, blue, "corner"}}}
	}
	// entityKeepsBorder is a source whose rect is painted through a DTD
	// entity, which neither pkg/html nor the raster loader expands, so the
	// box border paints. Chrome draws it: a known divergence until SVG
	// images are decoded as XML.
	entityKeepsBorder := func(name, paint string) borderImageCase {
		return keepsBorder(name, svgDataURI(`<!DOCTYPE svg [<!ENTITY c "blue">]>`+
			`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10">`+
			`<rect width="10" height="10" `+paint+`/></svg>`))
	}
	cases := []borderImageCase{
		{
			// Image 200x200; the square is 10% of it, 20 units, and 40
			// units fill the 50px corner, so the square ends at 25.
			"no natural size or ratio, number slice",
			`border-image: url(` + borderImageSVG("", "10%") + `) 40`,
			[]ringProbe{{22, 22, lime, "inside the square"}, {28, 28, blue, "past the square"}},
		},
		{
			// 25% of 200 is 50 image units: the square ends at 20.
			"no natural size or ratio, percentage slice",
			`border-image: url(` + borderImageSVG("", "20") + `) 25%`,
			[]ringProbe{{17, 17, lime, "inside the square"}, {23, 23, blue, "past the square"}},
		},
		{
			// A 1:1 ratio contained in the 200x100 area: a 100x100 image,
			// whose 2x2 viewBox square is 20 image units.
			"viewBox ratio only",
			`height: 0; border-image: url(` + borderImageSVG(`viewBox="0 0 10 10"`, "2") + `) 40`,
			[]ringProbe{{22, 22, lime, "inside the square"}, {28, 28, blue, "past the square"}},
		},
		{
			// The same ratio and square, written with commas and a negative
			// origin.
			"viewBox with commas and a negative origin",
			`height: 0; border-image: url(` + svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="-5,-5,10,10">`+
				`<rect x="-5" y="-5" width="10" height="10" fill="blue"/>`+
				`<rect x="-5" y="-5" width="2" height="2" fill="lime"/></svg>`) + `) 40`,
			[]ringProbe{{22, 22, lime, "inside the square"}, {28, 28, blue, "past the square"}},
		},
		{
			// Natural 96x48: 50% slices 48x24.
			"natural size in inches",
			`border-image: url(` + borderImageSVG(`width="1in" height="0.5in"`, "20") + `) 50%`,
			[]ringProbe{{15, 35, lime, "inside the square"}, {25, 35, blue, "past the square across"}},
		},
		{
			// The 4000px raster cap takes one factor for both axes, so a
			// repeated edge tile keeps the image's proportions: the top edge
			// (40 units tall, scaled to 50px) shows the 40-unit square at
			// the image's middle 50px wide, centred.
			"capped raster keeps the aspect ratio",
			`border-image: url(` + svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" width="10000" height="100">`+
				`<rect width="100%" height="100%" fill="blue"/>`+
				`<rect x="4980" width="40" height="40" fill="lime"/></svg>`) + `) 40 repeat`,
			[]ringProbe{
				{80, 25, lime, "inside the square"}, {120, 25, lime, "inside the square"},
				{70, 25, blue, "left of the square"}, {130, 25, blue, "right of the square"},
			},
		},
		{
			// A prefix for the SVG namespace that no element uses, as
			// Inkscape writes, leaves the document to the SVG image path: a
			// 100x100 image, as "viewBox ratio only".
			"unused SVG namespace prefix",
			`height: 0; border-image: url(` + borderImageSVG(`xmlns:svg="http://www.w3.org/2000/svg" viewBox="0 0 10 10"`, "2") + `) 40`,
			[]ringProbe{{22, 22, lime, "inside the square"}, {28, 28, blue, "past the square"}},
		},
		{
			// 80 wide, the default height 200 tall: 50% slices 40x100.
			"width only",
			`border-image: url(` + borderImageSVG(`width="80"`, "20") + `) 50%`,
			[]ringProbe{
				{22, 7, lime, "inside the square"}, {28, 7, blue, "past the square across"},
				{22, 13, blue, "past the square down"},
			},
		},
		{
			// The default width 200 by 60 tall: 50% slices 100x30.
			"height only",
			`border-image: url(` + borderImageSVG(`height="60"`, "20") + `) 50%`,
			[]ringProbe{
				{7, 30, lime, "inside the square"}, {13, 30, blue, "past the square across"},
				{7, 36, blue, "past the square down"},
			},
		},
		{
			// Natural 100x50 whatever the area: 50% slices 50x25.
			"both natural dimensions",
			`border-image: url(` + borderImageSVG(`width="100" height="50"`, "20") + `) 50%`,
			[]ringProbe{{17, 37, lime, "inside the square"}, {23, 37, blue, "past the square across"}},
		},
		{
			// The area includes the 10px outsets, so it is 220x220 and 25%
			// is 55: the square ends 18px into the corner, which starts at
			// (10, 10).
			"outsets are part of the default object size",
			`margin: 20px; border-image: url(` + borderImageSVG("", "20") + `) 25% / 50px / 10px`,
			[]ringProbe{{26, 26, lime, "inside the square"}, {29, 29, blue, "past the square"}},
		},
		{
			// A zero natural size is a valid image that draws nothing; the
			// border is not painted in its place.
			"zero natural size paints nothing",
			`border-image: url(` + borderImageSVG(`width="0" height="0"`, "20") + `) 40`,
			[]ringProbe{{10, 10, opWhite, "corner"}, {100, 10, opWhite, "top edge"}},
		},
		keepsBorder("unfetchable source keeps the border", "no-such-image.svg"),
		// A document the raster loader cannot decode cannot render
		// (StyleFetchedImage::CanRender,
		// core/style/style_fetched_image.cc:107-109 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		keepsBorder("mismatched tags keep the border",
			svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg"><g></rect></svg>`)),
		keepsBorder("truncated document keeps the border",
			svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg"><rect`)),
		keepsBorder("text after the root keeps the border",
			svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg"/>junk`)),
		drawsBlue("prolog, doctype and comment are part of an SVG document",
			`<?xml version="1.0" encoding="iso-8859-1"?>`+
				`<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">`+
				"<!-- caf\xe9 -->\n"+
				`<svg xmlns="http://www.w3.org/2000/svg"><rect width="100%" height="100%" fill="blue"/></svg>`+"\n"),
		// louis14's SVG image path does not yet draw this one (pkg/html keeps
		// a name's prefix), so it keeps the raster loader's drawing.
		drawsBlue("prefixed element names are still drawn",
			`<svg:svg xmlns:svg="http://www.w3.org/2000/svg" width="10" height="10">`+
				`<svg:rect width="10" height="10" fill="blue"/></svg:svg>`),
		// pkg/html keeps a name's prefix, so the SVG image path draws such a
		// child as nothing: the raster loader's drawing is kept.
		drawsBlue("prefixed child element names are still drawn",
			`<svg xmlns="http://www.w3.org/2000/svg" xmlns:s="http://www.w3.org/2000/svg" width="10" height="10">`+
				`<s:rect width="10" height="10" fill="blue"/></svg>`),
		{
			// The raster loader bounds its 16384x16 drawing to 8192x8; the
			// slice still counts in the natural size, so 4 is the lime square.
			// The <s:> prefix keeps the raster loader's drawing
			// (svgKeepsRasterDrawing).
			"bounded raster drawing keeps the slice units",
			`border-image: url(` + svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:s="http://www.w3.org/2000/svg" width="16384" height="16">`+
				`<s:rect width="16384" height="16" fill="blue"/><s:rect width="4" height="4" fill="lime"/></svg>`) + `) 4`,
			[]ringProbe{{37, 37, lime, "inside the square"}},
		},
		{
			// A zero natural side is not a unit to count slices in.
			"bounded raster drawing with a zero natural side",
			`border-image: url(` + svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:s="http://www.w3.org/2000/svg" width="20000" height="0">`+
				`<s:rect width="20000" height="150" fill="blue"/></svg>`) + `) 4`,
			[]ringProbe{{25, 25, blue, "corner"}},
		},
		entityKeepsBorder("entity in a paint attribute keeps the border", `fill="&c;"`),
		entityKeepsBorder("entity in a style attribute keeps the border", `style="fill:&c;"`),
		{
			// A generated image takes the default object size: 25% of the
			// 200px height is the 50px corner, all inside the first stop.
			"gradient is sized to the area",
			`border-image: linear-gradient(lime 0 25%, blue 0) 25%`,
			[]ringProbe{{25, 25, lime, "top-left corner"}, {25, 175, blue, "bottom-left corner"}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			img := RenderPage(t, borderImagePage(c.extra), 300, 300)
			for _, p := range c.probes {
				opPixel(t, img, p.x, p.y, p.want, p.why)
			}
		})
	}
}
