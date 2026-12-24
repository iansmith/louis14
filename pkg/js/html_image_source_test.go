package js

import (
	"fmt"
	"louis14/pkg/images"
	"testing"

	"louis14/std/net"
)

// An <img>'s request follows its srcset and parent <picture>: it fires load
// for the selected candidate, currentSrc names it, and a change of src,
// srcset, sizes or a <source>'s srcset, sizes, media or type selects again
// (HTMLImageElement::ParseAttribute, HTMLSourceElement::ParseAttribute).
func TestImageSourceSelectionFromScript(t *testing.T) {
	// b is fetched rather than inlined: a data: candidate denser than the one
	// sizes picks costs no download and would replace it.
	a, b := pngDataURL(t, 1, 1), "lou1213-b.png"
	data, _, err := net.DecodeDataURL(pngDataURL(t, 2, 2))
	if err != nil {
		t.Fatal(err)
	}
	engine := New()
	engine.SetImageFetcher(images.BytesFetcher(func(uri string) ([]byte, error) {
		if uri == b {
			return data, nil
		}
		if net.IsDataURL(uri) {
			body, _, err := net.DecodeDataURL(uri)
			return body, err
		}
		return nil, fmt.Errorf("404: %s", uri)
	}))
	got := runMarkupScript(t, engine, `<picture><source id="s" srcset="`+a+`"><img id="p"></picture>`, `
var a = "`+a+`", b = "`+b+`";
function name(u) { return u === a ? "a" : u === b ? "b" : JSON.stringify(u); }
var p = document.getElementById("p"), s = document.getElementById("s");
var img = new Image();
img.onload = function () { log("srcset load " + name(img.currentSrc)); };
img.srcset = a + " 1x";
log("srcset " + name(img.currentSrc) + " src " + JSON.stringify(img.src) + " " + name(img.srcset.split(" ")[0]));
var w = new Image();
w.sizes = "100px";
w.setAttribute("srcset", a + " 100w, " + b + " 200w");
log("width " + name(w.currentSrc) + " sizes " + w.sizes);
w.sizes = "200px";
log("resized " + name(w.currentSrc));
log("picture " + name(p.currentSrc));
s.srcset = b;
log("source srcset " + name(p.currentSrc));
s.media = "(min-width: 100000px)";
log("source media " + name(p.currentSrc));
s.removeAttribute("media");
s.type = "image/nope";
log("source type " + name(p.currentSrc));
s.removeAttribute("type");
log("restored " + name(p.currentSrc));
`)
	const want = `srcset a src "" a;width a sizes 100px;resized b;picture a;source srcset b;source media "";source type "";restored b;srcset load a;`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// A parsed image that only <source srcset> names loads.
func TestParsedPictureImageLoads(t *testing.T) {
	got := runMarkupScript(t, New(), `<picture><source srcset="`+pngDataURL(t, 1, 1)+`"><img id="p"></picture>`, `
var p = document.getElementById("p");
p.onload = function () { log("load"); };
p.onerror = function () { log("error"); };
`)
	if got != "load;" {
		t.Errorf("log = %q, want load;", got)
	}
}

// SVGStyleElement reflects media too, although HTMLSourceElement's media is
// the HTML element's alone.
func TestSVGStyleMediaReflects(t *testing.T) {
	got := runMarkupScript(t, New(), `<svg><style id="s" media="screen"></style></svg>`, `
var s = document.getElementById("s");
log("media" in s);
log(s.media);
s.media = "print";
log(s.getAttribute("media"));
`)
	if got != "true;screen;print;" {
		t.Errorf("log = %q, want true;screen;print;", got)
	}
}
