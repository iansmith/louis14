package render_test

import (
	"errors"
	"image"
	"image/color"
	"testing"

	"louis14/pkg/render"
	"louis14/std/net"
)

// renderMasked renders body, in which a .m is a 50px green box, with a
// fetcher that has one image: mask.png, whose left half is opaque.
func renderMasked(t *testing.T, body string) *image.RGBA {
	t.Helper()
	mask, _, err := net.DecodeDataURL(render.SplitPNGDataURI(t, 50, 50, color.RGBA{0, 0, 0, 255}, color.RGBA{}))
	if err != nil {
		t.Fatal(err)
	}
	return render.RenderPage(t, maskPageStyle+body, 60, 60, render.WithImageFetcher(func(uri string) ([]byte, error) {
		switch uri {
		case "mask.png":
			return mask, nil
		case "broken.png":
			return []byte("not an image"), nil
		}
		return nil, errors.New("404: " + uri)
	}))
}

const maskPageStyle = `<!DOCTYPE html><style>body{margin:0} .m{width:50px;height:50px;background:green}</style>`

// leftHalfMask is a <mask> with the given id that shows the left half of a
// box.
func leftHalfMask(id string) string {
	return `<svg width="0" height="0" style="position:absolute"><mask id="` + id + `" maskContentUnits="objectBoundingBox"><rect width=".5" height="1" fill="white"/></mask></svg>`
}

// A mask image that does not load, whatever the reason, is a transparent one,
// so a box does not show: a failed image paints nothing (`image->CanRender()`,
// core/paint/box_painter_base.cc:675, :1350 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :681, :1366 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; StyleFetchedImage::CanRender,
// core/style/style_fetched_image.cc:108, :107), and neither does a reference
// to no <mask> (SVGMaskPainter::PaintSVGMaskLayer,
// core/paint/svg_mask_painter.cc:282-286, :281-285).
func TestMaskImage_FailedLoad(t *testing.T) {
	for _, tc := range []struct {
		name, mask  string
		left, right color.RGBA
	}{
		{"loaded", "url(mask.png)", canvasGreen, white},
		{"space around the URL", "url( 'mask.png' )", canvasGreen, white},
		{"missing", "url(missing.png)", white, white},
		{"not an image", "url(broken.png)", white, white},
		{"no such <mask>", "url(#missing)", white, white},
	} {
		img := renderMasked(t, `<div class="m" style="mask-image:`+tc.mask+`"></div>`)
		wantPixel(t, img, 10, 25, tc.left, tc.name)
		wantPixel(t, img, 40, 25, tc.right, tc.name)
	}
	img := renderMasked(t, `<div><template shadowrootmode="open"><style>.m{width:50px;height:50px;background:green}</style>`+
		`<div class="m" style="mask-image:url(missing.png#x)"></div></template></div>`)
	wantPixel(t, img, 25, 25, white, "missing, in a shadow tree")
}

// The id of a <mask> is one of the masked element's own tree, whichever tree
// the style sheet with the reference is in: a shadow tree's rule for its host
// or for a slotted child does not find the shadow tree's <mask> (measured in
// Chrome 159).
func TestMaskImage_ReferenceFromShadowTreeRule(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		left       color.RGBA
	}{
		{":host, <mask> in the shadow tree", `<div class="m"><template shadowrootmode="open">` +
			`<style>:host{mask-image:url(#half)}</style>` + leftHalfMask("half") + `</template></div>`, white},
		{"::slotted(), <mask> in the shadow tree", `<div><template shadowrootmode="open">` +
			`<style>::slotted(.m){mask-image:url(#half)}</style>` + leftHalfMask("half") +
			`<slot></slot></template><div class="m"></div></div>`, white},
		{":host, <mask> in the document", leftHalfMask("half") + `<div class="m"><template shadowrootmode="open">` +
			`<style>:host{mask-image:url(#half)}</style></template></div>`, canvasGreen},
	} {
		img := renderMasked(t, tc.body)
		wantPixel(t, img, 10, 25, tc.left, tc.name)
		wantPixel(t, img, 40, 25, white, tc.name)
	}
}

// Without an image fetcher a mask image is not requested, so it has not
// failed, and louis14 paints the box unmasked. Blink has no such state: a
// mask image that is still loading hides the box. A data: URL needs no
// fetcher, so a bad one has failed.
func TestMaskImage_NoImageFetcher(t *testing.T) {
	for _, tc := range []struct {
		name, mask string
		want       color.RGBA
	}{
		{"nothing requested", "url(mask.png)", canvasGreen},
		{"no such <mask>, which needs no request", "url(#missing)", white},
		{"a data: URL that is not an image", "url(data:image/png;base64,AAAA)", white},
	} {
		img := render.RenderPage(t, maskPageStyle+`<div class="m" style="mask-image:`+tc.mask+`"></div>`, 60, 60)
		wantPixel(t, img, 25, 25, tc.want, tc.name)
	}
}

// Masks louis14 does not support leave the box as it is; they must not hide
// it like one that failed to load. Blink masks the box in every row, so a row
// is to be replaced when its support lands: lists and the longer shorthand
// (LOU-798), and an id in the element's own shadow tree, which for a
// pseudo-element is its originating element's.
func TestMaskImage_UnsupportedValuesDoNotMask(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"two layers", `<div class="m" style="mask-image:url(mask.png),url(mask.png)"></div>`},
		{"two layers, one missing", `<div class="m" style="mask-image:url(mask.png),url(missing.png)"></div>`},
		{"shorthand with a repeat", `<div class="m" style="mask:url(mask.png) no-repeat"></div>`},
		{"a <mask> in the element's shadow tree", `<div><template shadowrootmode="open">` +
			`<style>.m{width:50px;height:50px;background:green;mask-image:url(#half)}</style>` +
			leftHalfMask("half") +
			`<div class="m"></div></template></div>`},
		{"a <mask> in the shadow tree a ::scroll-button()'s scroller is at the top of", `<div><template shadowrootmode="open">` +
			`<style>.s{width:50px;height:10px;overflow:auto} .s::scroll-button(down){content:"";position:absolute;` +
			`left:0;top:0;width:50px;height:50px;border:0;background:green;mask-image:url(#half)}</style>` +
			leftHalfMask("half") +
			`<div class="s"><div style="height:100px"></div></div></template></div>`},
	} {
		img := renderMasked(t, tc.body)
		for _, x := range []int{10, 40} {
			wantPixel(t, img, x, 25, canvasGreen, tc.name+": masked, by a value louis14 does not support")
		}
	}
}

// An SVG mask image is drawn as an SVG document, as a background is, so one
// that only the engine's own SVG painting reads is not a failed image.
func TestMaskImage_SVGImage(t *testing.T) {
	for _, attrs := range []string{
		`fill='black'`,
		`fill='currentColor'`,
		`fill='rgba(0,0,0,1)'`,
		`fill='black' opacity='100%'`,
		`fill='black' transform='rotate(0deg)'`,
	} {
		mask := `url("data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 50 50'><path ` + attrs + ` d='M0 0h25v50H0z'/></svg>")`
		img := render.RenderPage(t, maskPageStyle+`<style>.m{mask-image:`+mask+`}</style><div class="m"></div>`, 60, 60)
		wantPixel(t, img, 10, 25, canvasGreen, attrs+": masked in")
		wantPixel(t, img, 40, 25, white, attrs+": masked out")
	}
}

// An SVG mask image that draws nothing is a transparent mask, so the box does
// not show (measured in Chrome 159).
func TestMaskImage_SVGImageThatDrawsNothing(t *testing.T) {
	for name, doc := range map[string]string{
		"no content":   `<svg xmlns='http://www.w3.org/2000/svg' width='50' height='50'/>`,
		"no namespace": `<svg width='50' height='50'><rect width='50' height='50'/></svg>`,
		"zero width":   `<svg xmlns='http://www.w3.org/2000/svg' width='0' height='50'><rect width='50' height='50'/></svg>`,
	} {
		img := render.RenderPage(t, maskPageStyle+`<style>.m{mask-image:url("data:image/svg+xml,`+doc+`")}</style><div class="m"></div>`, 60, 60)
		wantPixel(t, img, 25, 25, white, name)
	}
}

// A <mask> reference is any spelling of a url() with a fragment, which is
// percent-decoded (CSSImageValue::NormalizedFragmentIdentifier,
// core/css/css_image_value.cc:269 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :189 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestMaskImage_MaskReferenceSpellings(t *testing.T) {
	for _, tc := range []struct{ id, mask string }{
		{"m", `url(#m)`},
		{"m", `URL(#m)`},
		{"m", `url( '#m' )`},
		{"m", `url(#m), url(#n)`},
		{"a.b", `url(#a\.b)`},
		{"a,b", `url('#a,b')`},
		{"a b", `url(#a%20b)`},
		{"a)b", `url('#a)b')`},
		{"100%", `url('#100%')`},
		{"a b%", `url('#a%20b%')`},
	} {
		img := renderMasked(t, leftHalfMask(tc.id)+
			`<style>.m{mask-image:`+tc.mask+`}</style><div class="m"></div>`)
		wantPixel(t, img, 10, 25, canvasGreen, tc.mask+": masked in")
		wantPixel(t, img, 40, 25, white, tc.mask+": masked out")
	}
}
