package render

import (
	"fmt"
	"image"
	"testing"
)

// svg40 is a 40×40 SVG document with the given content.
func svg40(content string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40">` + content + `</svg>`
}

// schemeSVG is an SVG image that is red where dark is preferred and green
// where light is: (prefers-color-scheme: dark) in its sheet asks for the
// scheme of the element that uses the image.
var schemeSVG = svg40(`<style>rect{fill:rgb(0,128,0)} @media (prefers-color-scheme: dark){rect{fill:rgb(255,0,0)}}</style>` +
	`<rect width="40" height="40"/>`)

// wantScheme checks that img has the light green or the dark red at (10, y).
func wantScheme(t *testing.T, img *image.RGBA, y int, dark bool, why string) {
	t.Helper()
	if dark {
		wantRGB(t, img, 10, y, 255, 0, 0, why+": drawn for the dark scheme")
	} else {
		wantRGB(t, img, 10, y, 0, 128, 0, why+": drawn for the light scheme")
	}
}

// Each use of an SVG image draws it with the colour scheme its style resolves
// for embedding (StyleEngine::ResolveColorSchemeForEmbedding,
// core/css/style_engine.cc:4802 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// SVGImageForContainer's constructor, core/svg/graphics/
// svg_image_for_container.cc:130-138 @ the same).
func TestSVGImage_ColorSchemeOfTheUsingElement(t *testing.T) {
	uri := svgDataURI(schemeSVG)
	for _, use := range []struct{ name, markup string }{
		{"img", `<img src="` + uri + `" style="display:block">`},
		{"background", `<div style="width:40px;height:40px;background:url(` + uri + `)"></div>`},
		{"border-image", `<div style="width:0;height:0;border:20px solid;border-image:url(` + uri + `) 20 fill"></div>`},
		{"svg image element", `<svg width="40" height="40" style="display:block"><image width="40" height="40" href="` + uri + `"/></svg>`},
		{"generated content", `<style>div::before{content:url(` + uri + `);display:block}</style><div></div>`},
		{"image in an SVG image", `<img style="display:block" src="` + svgDataURI(svg40(`<image width="40" height="40" href="`+uri+`"/>`)) + `">`},
	} {
		for scheme, dark := range map[string]bool{"light": false, "dark": true, "light dark": false, "normal": false} {
			wantScheme(t, RenderPage(t, fmt.Sprintf(`<!DOCTYPE html><body style="margin:0"><div style="color-scheme:%s">%s</div>`, scheme, use.markup), 200, 200), 10, dark, use.name+" in color-scheme: "+scheme)
		}
		wantScheme(t, RenderPage(t, `<!DOCTYPE html><meta name="color-scheme" content="dark"><body style="margin:0">`+use.markup, 200, 200), 10, true, use.name+" in a page with a dark meta")
	}
}

// One SVG image used by a light and a dark element at one size is drawn for
// each.
func TestSVGImage_OneImageInBothColorSchemes(t *testing.T) {
	use := `<img src="` + svgDataURI(schemeSVG) + `" style="display:block; color-scheme:%s">`
	img := RenderPage(t, `<!DOCTYPE html><body style="margin:0">`+fmt.Sprintf(use, "light")+fmt.Sprintf(use, "dark")+fmt.Sprintf(use, "light"), 200, 200)
	wantScheme(t, img, 10, false, "first, light")
	wantScheme(t, img, 50, true, "second, dark")
	wantScheme(t, img, 90, false, "third, light")
}

// Everything in the image's document that asks for the preferred scheme gets
// the using element's: a sheet's media attribute, @import conditions, nested
// @media, and the used scheme of a `light dark` root.
func TestSVGImage_ColorSchemeInTheImageDocument(t *testing.T) {
	const red = `rect{fill:rgb(255,0,0)}`
	for name, content := range map[string]string{
		"style media attribute": `<style media="(prefers-color-scheme: dark)">` + red + `</style>`,
		"@import":               `<style>@import url("data:text/css,rect%7Bfill:rgb(255,0,0)%7D") (prefers-color-scheme: dark);</style>`,
		"nested @media":         `<style>@media all{@media (prefers-color-scheme: dark){` + red + `}}</style>`,
		"not light":             `<style>@media not (prefers-color-scheme: light){` + red + `}</style>`,
		"light-dark()":          `<style>svg{color-scheme:light dark} rect{fill:light-dark(rgb(0,128,0), rgb(255,0,0))}</style>`,
	} {
		uri := svgDataURI(svg40(`<style>rect{fill:rgb(0,128,0)}</style>` + content + `<rect width="40" height="40"/>`))
		for scheme, dark := range map[string]bool{"light": false, "dark": true} {
			wantScheme(t, RenderPage(t, `<!DOCTYPE html><body style="margin:0"><img style="display:block; color-scheme:`+scheme+`" src="`+uri+`">`, 200, 200), 10, dark, name+", "+scheme)
		}
	}
}

// An SVG image that is a mask is drawn with the masked element's colour
// scheme: the dark mask here is empty, so the element does not show.
func TestSVGImage_ColorSchemeOfAMask(t *testing.T) {
	uri := svgDataURI(svg40(`<style>@media (prefers-color-scheme: dark){rect{fill:none}}</style><rect width="40" height="40"/>`))
	img := RenderPage(t, `<!DOCTYPE html><style>div{width:40px;height:40px;background:blue;mask-image:url(`+uri+`)}</style>`+
		`<body style="margin:0"><div style="color-scheme:light"></div><div style="color-scheme:dark"></div>`, 200, 200)
	wantRGB(t, img, 10, 10, 0, 0, 255, "the light mask shows the element")
	wantRGB(t, img, 10, 50, 255, 255, 255, "the dark mask hides the element")
}

// An SVG image loads an @import of a data: URL that is a style sheet: its
// media type says so (CSSStyleSheetResource::CanUseSheet, core/loader/
// resource/css_style_sheet_resource.cc:219-223 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and its data ends before the
// URL's fragment. Each expectation is Chrome 159's drawing.
func TestSVGImage_ImportOfADataURL(t *testing.T) {
	for sheet, loads := range map[string]bool{
		"data:text/css,rect%7Bfill:red%7D":                           true,
		"data:TEXT/CSS;charset=utf-8,rect%7Bfill:red%7D":             true,
		"data:text/css;charset=utf-8;base64,cmVjdHtmaWxsOnJlZH0=":    true,
		"data:application/x-unknown-content-type,rect%7Bfill:red%7D": true,
		"data:text/css,rect{fill:red}#fragment":                      true,
		"data:text/css,rect{fill:#f00}":                              false,
		"data:text/plain,rect%7Bfill:red%7D":                         false,
		"data:text/html,rect%7Bfill:red%7D":                          false,
		"data:,rect%7Bfill:red%7D":                                   false,
		"data:foo,rect%7Bfill:red%7D":                                false,
	} {
		uri := svgDataURI(svg40(`<style>@import url("` + sheet + `");</style><rect width="40" height="40"/>`))
		red := uint8(0)
		if loads {
			red = 255
		}
		wantRGB(t, RenderPage(t, `<!DOCTYPE html><body style="margin:0"><img style="display:block" src="`+uri+`">`, 200, 200), 10, 10, red, 0, 0, sheet)
	}
}
