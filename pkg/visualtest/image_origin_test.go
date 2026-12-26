package visualtest

import (
	"bytes"
	"encoding/base64"
	"fmt"
	stdhtml "html"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The tests in this file render pages of the corpus directory
// imageOriginBase, whose URL is on the top origin http://web-platform.test:8000.
const (
	imageOriginBase = "testdata/wpt-css3/css-images/image-orientation"
	imageOriginPath = "/css/css-images/image-orientation/"
	// exifImage is stored 100x50 and drawn 50x100 under its EXIF orientation.
	exifImage = "support/exif-orientation-6-ru.jpg"
	exifPath  = imageOriginPath + exifImage

	topOrigin       = "http://web-platform.test:8000"
	otherPortOrigin = "http://web-platform.test:8001"
	otherPortImage  = otherPortOrigin + exifPath
)

// allowOrigin is the query that makes wptserve answer with an
// Access-Control-Allow-Origin header.
func allowOrigin(value string) string {
	return "?pipe=header(Access-Control-Allow-Origin," + value + ")"
}

const allowCredentials = "|header(Access-Control-Allow-Credentials,true)"

// imageOriginOutcome is how an image whose element has
// image-orientation: none is drawn.
type imageOriginOutcome int

const (
	drawnAsStored imageOriginOutcome = iota // CORS-same-origin: the property holds
	drawnOriented                           // cross-origin: the orientation is forced
	drawnBroken                             // the CORS check failed
)

// imageOriginRequests are image URLs a page on topOrigin asks for without a
// crossorigin attribute. The outcomes they are compared with are drawn from
// the relative URL.
func imageOriginRequests(t *testing.T) []imageOriginRequest {
	data, err := os.ReadFile(filepath.Join(imageOriginBase, exifImage))
	if err != nil {
		t.Fatal(err)
	}
	return []imageOriginRequest{
		{"same host and port", topOrigin + exifPath, "", drawnAsStored},
		{"data URL", "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data), "", drawnAsStored},
		{"other port", otherPortImage, "", drawnOriented},
		{"default port", "http://web-platform.test" + exifPath, "", drawnOriented},
		{"other scheme", "https://web-platform.test:8443" + exifPath, "", drawnOriented},
		{"subdomain", "http://www.web-platform.test:8000" + exifPath, "", drawnOriented},
		// The host get_host_info() names REMOTE_HOST.
		{"www1 subdomain", "http://www1.web-platform.test:8000" + exifPath, "", drawnOriented},
		{"www2 subdomain of the other host", "http://www2.not-web-platform.test:8000" + exifPath, "", drawnOriented},
		{"other host", "http://not-web-platform.test:8000" + exifPath, "", drawnOriented},
		{"scheme-relative other host", "//not-web-platform.test:8000" + exifPath, "", drawnOriented},
		// The header does not matter to a request that is not a CORS one.
		{"other port that allows any origin", otherPortImage + allowOrigin("*"), "", drawnOriented},
	}
}

type imageOriginRequest struct {
	name, url string
	// crossorigin is the attribute as written in the tag, with a leading space.
	crossorigin string
	want        imageOriginOutcome
}

// crossOriginAttributeRequests are the CORS requests a crossorigin attribute
// makes.
func crossOriginAttributeRequests() []imageOriginRequest {
	const (
		anonymous      = ` crossorigin="anonymous"`
		useCredentials = ` crossorigin="use-credentials"`
	)
	return []imageOriginRequest{
		{"anonymous, same origin", exifImage, anonymous, drawnAsStored},
		{"use-credentials, same origin", exifImage, useCredentials, drawnAsStored},
		{"anonymous, no header", otherPortImage, anonymous, drawnBroken},
		{"anonymous, any origin", otherPortImage + allowOrigin("*"), anonymous, drawnAsStored},
		{"anonymous, exact origin", otherPortImage + allowOrigin(topOrigin), anonymous, drawnAsStored},
		{"anonymous, another origin", otherPortImage + allowOrigin(otherPortOrigin), anonymous, drawnBroken},
		{"no value, any origin", otherPortImage + allowOrigin("*"), ` crossorigin`, drawnAsStored},
		{"unknown value, any origin", otherPortImage + allowOrigin("*"), ` crossorigin="x"`, drawnAsStored},
		{"use-credentials, any origin", otherPortImage + allowOrigin("*"), useCredentials, drawnBroken},
		{"use-credentials, any origin and credentials", otherPortImage + allowOrigin("*") + allowCredentials, useCredentials, drawnBroken},
		{"use-credentials, exact origin", otherPortImage + allowOrigin(topOrigin), useCredentials, drawnBroken},
		{"use-credentials, exact origin and credentials", otherPortImage + allowOrigin(topOrigin) + allowCredentials, useCredentials, drawnAsStored},
		{"use-credentials in capitals, any origin", otherPortImage + allowOrigin("*"), ` crossorigin="USE-CREDENTIALS"`, drawnBroken},
	}
}

// imageOriginPage renders the body of a page in imageOriginBase.
func imageOriginPage(t *testing.T, body string) *image.RGBA {
	t.Helper()
	return renderRGBASize(t, `<!doctype html><style>body{margin:0}</style>`+body, imageOriginBase, 260, 260)
}

// samePixels reports whether two pictures of one size are the same.
func samePixels(a, b *image.RGBA) bool { return bytes.Equal(a.Pix, b.Pix) }

// checkImageOrigin renders markup (URL, crossorigin attribute, orientation)
// for each request, with image-orientation none and from-image, and compares
// it with the same markup over the same-origin image. The size the element
// takes is part of the comparison: the markup gives each image a border or
// a neighbour that shows it.
func checkImageOrigin(t *testing.T, requests []imageOriginRequest, markup func(url, crossorigin, orientation string) string) {
	t.Helper()
	page := func(url, crossorigin, orientation string) *image.RGBA {
		return imageOriginPage(t, markup(url, crossorigin, orientation))
	}
	outcomes := []struct {
		name string
		img  *image.RGBA
	}{
		drawnAsStored: {"the stored image", page(exifImage, "", "none")},
		drawnOriented: {"the oriented image", page(exifImage, "", "from-image")},
		drawnBroken:   {"a broken image", page("support/no-such-image.jpg", "", "none")},
	}
	for i := range outcomes {
		for j := range i {
			if samePixels(outcomes[i].img, outcomes[j].img) {
				t.Fatalf("the markup does not tell %s from %s", outcomes[i].name, outcomes[j].name)
			}
		}
	}
	for _, r := range requests {
		if !samePixels(page(r.url, r.crossorigin, "none"), outcomes[r.want].img) {
			t.Errorf("%s, image-orientation: none: not drawn as %s", r.name, outcomes[r.want].name)
		}
		fromImage := r.want
		if fromImage == drawnAsStored {
			fromImage = drawnOriented
		}
		if !samePixels(page(r.url, r.crossorigin, "from-image"), outcomes[fromImage].img) {
			t.Errorf("%s, image-orientation: from-image: not drawn as %s", r.name, outcomes[fromImage].name)
		}
	}
}

// A cross-origin image is drawn, and takes its natural size, under its own
// orientation whatever image-orientation says, so that the property tells a
// page nothing about the image's metadata: ImageResourceContent::
// ForceOrientationIfNecessary (core/loader/resource/
// image_resource_content.cc:348 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :347 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for an <img> and
// StyleImage::ForceOrientationIfNecessary (core/style/style_image.cc:11 @
// both) for a CSS image.
func TestImageOrigin_ForcesOrientation(t *testing.T) {
	t.Run("img", func(t *testing.T) {
		checkImageOrigin(t, append(imageOriginRequests(t), crossOriginAttributeRequests()...), func(url, crossorigin, orientation string) string {
			return `<img src="` + url + `"` + crossorigin + ` style="image-orientation:` + orientation + `; border:3px solid blue">`
		})
	})
	t.Run("background-image", func(t *testing.T) {
		checkImageOrigin(t, imageOriginRequests(t), func(url, _, orientation string) string {
			return `<div style="width:200px;height:200px;background:url('` + url + `') no-repeat;image-orientation:` + orientation + `"></div>`
		})
	})
	t.Run("border-image", func(t *testing.T) {
		checkImageOrigin(t, imageOriginRequests(t), func(url, _, orientation string) string {
			return `<div style="width:160px;height:160px;border:20px solid blue;border-image:url('` + url + `') 20 fill repeat;image-orientation:` + orientation + `"></div>`
		})
	})
	t.Run("svg image", func(t *testing.T) {
		checkImageOrigin(t, append(imageOriginRequests(t), crossOriginAttributeRequests()...), func(url, crossorigin, orientation string) string {
			return `<svg width="200" height="200" style="display:block"><image href="` + url + `"` + crossorigin + ` style="image-orientation:` + orientation + `"/></svg>`
		})
	})
}

// drawImage draws an image a canvas may not read under the image's own
// orientation, and any other under the canvas's image-orientation
// (Canvas2DRecorderContext::RespectImageOrientationInternal,
// modules/canvas/canvas2d/canvas_2d_recorder_context.cc:880 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :856 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, with
// ImageElementBase::WouldTaintOrigin, core/html/canvas/
// image_element_base.cc:94 @ feb46ee8, :98 @ a9f50e52, and
// HTMLCanvasElement::RespectImageOrientation, core/html/canvas/
// html_canvas_element.cc:2209 @ feb46ee8). The image is the one its element
// asked for: an <img>'s, or an SVG <image>'s (SVGImageElement is an
// ImageElementBase, core/svg/svg_image_element.h:39 @ feb46ee8). An image
// that failed to load draws nothing.
func TestImageOrigin_CanvasDrawImage(t *testing.T) {
	const canvas = `<canvas id="c" width="120" height="120" style="display:block;image-orientation:%s"></canvas><script>
onload = () => { try { document.getElementById("c").getContext("2d").drawImage(document.getElementById("i"), 10, 10); } catch (e) {} };
</script>`
	requests := append(imageOriginRequests(t), crossOriginAttributeRequests()...)
	t.Run("img", func(t *testing.T) {
		checkImageOrigin(t, requests, func(url, crossorigin, orientation string) string {
			return `<img id="i" src="` + url + `"` + crossorigin + ` style="display:none">` + fmt.Sprintf(canvas, orientation)
		})
	})
	t.Run("svg image", func(t *testing.T) {
		checkImageOrigin(t, requests, func(url, crossorigin, orientation string) string {
			return `<svg width="120" height="120" style="display:block"><image id="i" href="` + url + `"` + crossorigin + `/></svg>` + fmt.Sprintf(canvas, orientation)
		})
	})
}

// An image the document has already loaded is complete as soon as an element
// asks for it, so script draws it in the task that set src; one it has not
// loaded draws nothing there (ImageLoader::ShouldLoadImmediately and the
// branch of ImageLoader::UpdateFromElement that takes it,
// core/loader/image_loader.cc:732,671 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :752,692 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; an image that is not complete is
// no source, ImageElementBase::GetSourceImageForCanvas, core/html/canvas/
// image_element_base.cc:51 @ feb46ee8, :55 @ a9f50e52). The URL of the image
// not yet loaded carries a per-run nonce: the image cache is process-global.
func TestCanvasDrawImage_LoadedImageInTheSameTask(t *testing.T) {
	const loaded = exifImage
	other := "support/exif-orientation-3-lr.jpg?unloaded=" + strconv.FormatInt(time.Now().UnixNano(), 36)
	page := func(script string) *image.RGBA {
		return imageOriginPage(t, `<canvas id="a" width="120" height="120"></canvas><canvas id="b" width="120" height="120"></canvas>
<script>
function draw(canvas, img) { document.getElementById(canvas).getContext("2d").drawImage(img, img.width * 0.1, 0, 20, 20, 0, 0, 120, 120); }
const first = new Image();
first.src = "`+loaded+`";
`+script+`</script>`)
	}
	got := page(`onload = () => {
  for (const [canvas, src] of [["a", "` + loaded + `"], ["b", "` + other + `"]]) {
    const img = new Image();
    img.src = src;
    draw(canvas, img);
  }
};`)
	if !samePixels(got, page(`first.onload = () => draw("a", first);`)) {
		t.Error("want the loaded image drawn and the other not")
	}
	if samePixels(got, page("")) {
		t.Error("nothing was drawn")
	}
}

// The list of available images holds an image by its absolute URL, the one
// script reads back from img.src, so an SVG <image> given that URL is
// complete in the same task although the <img> named the image by a relative
// URL (ImageLoader::ImageSourceToKURL completes the URL before
// ShouldLoadImmediately asks the memory cache, core/loader/
// image_loader.cc:705, :732 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :725, :752 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// SVGImageElement::ImageSourceURL, core/svg/svg_image_element.cc:172 @ both).
// It is what image-orientation-none-cross-origin-svg.html does.
func TestCanvasDrawImage_SVGImageOfALoadedImagesURLInTheSameTask(t *testing.T) {
	page := func(script string) *image.RGBA {
		return imageOriginPage(t, `<img id="i" src="`+exifImage+`" style="display:none"><canvas id="c" width="120" height="120"></canvas>
<script>
const img = document.getElementById("i");
function draw(source) { document.getElementById("c").getContext("2d").drawImage(source, 0, 0); }
onload = () => {`+script+`};
</script>`)
	}
	got := page(`
  const image = document.createElementNS("http://www.w3.org/2000/svg", "image");
  image.setAttribute("href", img.src);
  draw(image);`)
	if !samePixels(got, page(`draw(img);`)) {
		t.Error("want the SVG <image> drawn as the <img> of the same URL is")
	}
	if samePixels(got, page("")) {
		t.Error("nothing was drawn")
	}
}

// An SVG image has no orientation to force: only a bitmap is
// (ImageResourceContent::ForceOrientationIfNecessary asks IsBitmapImage,
// core/loader/resource/image_resource_content.cc:350 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :349 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestImageOrigin_SVGImageIsNotForced(t *testing.T) {
	const svg = "support/svg-with-image-rotated.svg"
	page := func(url string) *image.RGBA {
		return imageOriginPage(t, `<img src="`+url+`" style="image-orientation:none;border:3px solid blue">`)
	}
	if !samePixels(page(svg), page(otherPortOrigin+imageOriginPath+svg)) {
		t.Error("a cross-origin SVG image is not drawn as the same-origin one")
	}
}

// Requests for one URL that differ in mode do not share a resource
// (Resource::CanReuse, platform/loader/fetch/resource.cc:891 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :829 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whichever comes first.
func TestImageOrigin_RequestsOfOneURLAreSeparate(t *testing.T) {
	page := func(url, firstAttrs, secondAttrs string) *image.RGBA {
		img := func(attrs string) string {
			return `<img src="` + url + `"` + attrs + ` style="display:block;border:3px solid blue">`
		}
		return imageOriginPage(t, `<style>img{image-orientation:none}.o{image-orientation:from-image}</style>`+img(firstAttrs)+img(secondAttrs))
	}
	const (
		anonymous = ` crossorigin="anonymous"`
		oriented  = ` class="o"`
	)
	// The unused parameter keeps the two orders' URLs apart.
	url := otherPortImage + allowOrigin("*") + "&order="
	if !samePixels(page(url+"cors-first", anonymous, ""), page(exifImage, "", oriented)) {
		t.Error("CORS request first: want the CORS image as stored and the other oriented")
	}
	if !samePixels(page(url+"cors-last", "", anonymous), page(exifImage, oriented, "")) {
		t.Error("CORS request last: want the CORS image as stored and the other oriented")
	}
}

// An image's request is made by its own document: in a frame, the frame's
// origin decides which images are cross-origin. A srcdoc document has its
// container's origin.
func TestImageOrigin_FrameDocument(t *testing.T) {
	corpus := filepath.Join(t.TempDir(), "wpt-css3")
	base := filepath.Join(corpus, "css-x")
	jpg, err := os.ReadFile(filepath.Join(imageOriginBase, exifImage))
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(base, "x.jpg"), string(jpg))

	const (
		style = `<!doctype html><style>body{margin:0}img{display:block;image-orientation:none}.o{image-orientation:from-image}iframe{display:block;border:0;width:200px;height:220px}</style>`
		path  = "/css/css-x/"
	)
	// Each frame shows its own relative image, then the image of an origin.
	contentTop := style + `<img src="x.jpg"><img src="` + topOrigin + path + `x.jpg">`
	contentOther := style + `<img src="x.jpg"><img src="` + otherPortOrigin + path + `x.jpg">`
	writeTestFile(t, filepath.Join(base, "top.html"), contentTop)
	writeTestFile(t, filepath.Join(base, "other.html"), contentOther)

	otherPortPath := strings.TrimPrefix(otherPortOrigin, "http:") + path
	render := func(body string) *image.RGBA { return renderRGBASize(t, style+body, base, 200, 220) }
	stored := render(`<img src="x.jpg"><img src="x.jpg">`)
	secondOriented := render(`<img src="x.jpg"><img src="x.jpg" class="o">`)
	for _, tc := range []struct {
		name, frame string
		want        *image.RGBA
	}{
		{"cross-origin frame, image of its container's origin", `src="` + otherPortOrigin + path + `top.html"`, secondOriented},
		{"cross-origin frame, image of its own origin", `src="` + otherPortOrigin + path + `other.html"`, stored},
		// A URL without a scheme has the scheme of its container's.
		{"scheme-relative cross-origin frame, image of its container's origin", `src="` + otherPortPath + `top.html"`, secondOriented},
		{"scheme-relative cross-origin frame, image of its own origin", `src="` + otherPortPath + `other.html"`, stored},
		{"same-origin frame, same-origin image", `src="top.html"`, stored},
		{"same-origin frame, cross-origin image", `src="other.html"`, secondOriented},
		{"srcdoc frame, same-origin image", `srcdoc="` + stdhtml.EscapeString(contentTop) + `"`, stored},
		{"srcdoc frame, cross-origin image", `srcdoc="` + stdhtml.EscapeString(contentOther) + `"`, secondOriented},
	} {
		if !samePixels(render(`<iframe `+tc.frame+`></iframe>`), tc.want) {
			t.Errorf("%s: wrong orientation", tc.name)
		}
	}
}

// A failed CORS check is a failed load: the element gets an error event, and
// a load event when the check passes.
func TestImageOrigin_CORSFailureIsAnErrorEvent(t *testing.T) {
	page := func(script string) *image.RGBA {
		return imageOriginPage(t, `<div id="d" style="width:50px;height:50px"></div><script>
const colors = {load: 'green', error: 'red'};
function show(type) { document.getElementById('d').style.backgroundColor = colors[type]; }
`+script+`</script>`)
	}
	for _, tc := range []struct{ name, url, want string }{
		{"no header", otherPortImage, "error"},
		{"any origin", otherPortImage + allowOrigin("*"), "load"},
	} {
		got := page(`const img = document.createElement('img');
img.onload = () => show('load');
img.onerror = () => show('error');
img.setAttribute('crossorigin', 'anonymous');
img.setAttribute('src', '` + tc.url + `');`)
		if !samePixels(got, page(`show('`+tc.want+`');`)) {
			t.Errorf("%s: want its %s event", tc.name, tc.want)
		}
	}
}

// A mask image is always an anonymous CORS request
// (ElementStyleResources::LoadMaskSource and LoadPendingImages,
// core/css/resolver/element_style_resources.cc:436, :541 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :387, :498 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so one that no header allows
// does not load, and the element does not show
// (pkg/render's TestMaskImage_FailedLoad).
func TestImageOrigin_MaskImageIsACORSRequest(t *testing.T) {
	base := filepath.Join(t.TempDir(), "wpt-css3", "css-x")
	// The left half is opaque, the right half transparent.
	mask := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	draw.Draw(mask, image.Rect(0, 0, 20, 40), image.Black, image.Point{}, draw.Src)
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	saveTestImage(t, mask, filepath.Join(base, "mask.png"))

	render := func(body string) *image.RGBA {
		return renderRGBASize(t, `<!doctype html><style>body{margin:0}</style>`+body, base, 100, 100)
	}
	left := render(`<div style="width:50px;height:100px;background:green"></div>`)
	const other = otherPortOrigin + "/css/css-x/mask.png"
	for _, tc := range []struct {
		name, url string
		want      *image.RGBA
	}{
		{"same origin", "mask.png", left},
		{"other port that allows any origin", other + allowOrigin("*"), left},
		{"other port, no header", other, render("")},
	} {
		if !samePixels(render(`<div style="width:100px;height:100px;background:green;mask-image:url('`+tc.url+`')"></div>`), tc.want) {
			t.Errorf("%s: wrong mask", tc.name)
		}
	}
}

// An <feImage> makes a no-cors request of its document, whatever its
// crossorigin attribute (SVGFEImageElement::FetchImageResource,
// core/svg/svg_fe_image_element.cc:76 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a cross-origin image is
// drawn under its own orientation (FEImage::CreateImageFilter,
// core/svg/graphics/filters/svg_fe_image.cc:278 @ both), in a CSS filter and
// in an SVG element's.
func TestImageOrigin_FilterImageIsOriented(t *testing.T) {
	want := imageOriginPage(t, `<img src="`+exifImage+`" style="display:block">`)
	for _, filtered := range []string{
		`<div style="width:50px;height:100px;filter:url(#f)"></div>`,
		`<svg width="50" height="100" style="display:block"><rect width="50" height="100" filter="url(#f)"/></svg>`,
	} {
		for _, crossorigin := range []string{"", ` crossorigin="anonymous"`} {
			got := imageOriginPage(t, `<svg width="0" height="0" style="position:absolute">`+
				`<filter id="f" x="0" y="0" width="1" height="1" color-interpolation-filters="sRGB"><feImage href="`+otherPortImage+`?feimage"`+crossorigin+`/></filter></svg>`+filtered)
			if !samePixels(got, want) {
				t.Errorf("%s: a cross-origin <feImage%s> is not drawn oriented", filtered, crossorigin)
			}
		}
	}
}

// The image of an <feImage> and an <img> with one URL are one request: the
// <img> is still drawn as a cross-origin one after it.
func TestImageOrigin_ImageAfterFilterImageIsOriented(t *testing.T) {
	const url = otherPortImage + "?after-feimage"
	page := func(src string) *image.RGBA {
		return imageOriginPage(t, `<img src="`+src+`" style="image-orientation:none">`)
	}
	imageOriginPage(t, `<svg width="100" height="100"><filter id="f"><feImage href="`+url+`"/></filter><rect width="100" height="100" filter="url(#f)"/></svg>`)
	if !samePixels(page(url), page(otherPortImage)) {
		t.Error("the image of an <img> is not oriented after an <feImage> with its URL")
	}
}
