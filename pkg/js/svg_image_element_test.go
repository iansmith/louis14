package js

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// An SVG <image> requests the image its href names, or without one its
// xlink:href, when the attribute or the state of crossorigin changes, and
// gets load or error as an <img> does (SVGImageElement::SvgAttributeChanged,
// ::ParseAttribute and ::ImageSourceURL, core/svg/svg_image_element.cc:121,
// :134, :172; SVGImageLoader::DispatchLoadEvent, core/svg/
// svg_image_loader.cc:30; all @ feb46ee808abee961e9321277b70b55697d3f8ad and
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The entries are what Chrome
// 159 logs for this page, in no order across elements: href wins over
// xlink:href whichever is good, and an image with its href taken away again
// gets no event.
func TestSVGImageLoadAndErrorEvents(t *testing.T) {
	png := pngDataURL(t, 3, 2)
	const broken = "data:image/png;base64,AAAA"
	got := runMarkupScript(t, New(), `<svg>
		<image id="parsed" href="`+png+`"></image>
		<image id="xlink" xlink:href="`+png+`"></image>
		<image id="href-wins" href="`+png+`" xlink:href="`+broken+`"></image>
		<image id="broken-href-wins" xlink:href="`+png+`" href="`+broken+`"></image>
	</svg>`, fmt.Sprintf(`
		const png = %q, broken = %q;
		function watch(name, image) {
			image.addEventListener("load", e => log(name + " load bubbles=" + e.bubbles + " target=" + (e.target === image)));
			image.addEventListener("error", e => log(name + " error bubbles=" + e.bubbles));
			return image;
		}
		function make(name) { return watch(name, document.createElementNS("http://www.w3.org/2000/svg", "image")); }
		for (const id of ["parsed", "xlink", "href-wins", "broken-href-wins"]) watch(id, document.getElementById(id));
		make("href").setAttribute("href", png);
		make("empty").setAttribute("href", "");
		make("broken").setAttribute("href", broken);
		const twice = make("twice"); twice.setAttribute("href", png); twice.setAttribute("href", png);
		const removed = make("removed"); removed.setAttribute("href", png); removed.removeAttribute("href");
		const cors = make("crossorigin"); cors.setAttribute("href", png); cors.setAttribute("crossorigin", "anonymous");
		log("script end");
	`, png, broken))
	entries := strings.Split(strings.TrimSuffix(got, ";"), ";")
	if entries[0] != "script end" {
		t.Errorf("first entry = %q: an image's event is dispatched after the script that set its href", entries[0])
	}
	want := []string{
		"broken error bubbles=false",
		"broken-href-wins error bubbles=false",
		"crossorigin load bubbles=false target=true",
		"empty error bubbles=false",
		"href load bubbles=false target=true",
		"href-wins load bubbles=false target=true",
		"parsed load bubbles=false target=true",
		"script end",
		"twice load bubbles=false target=true",
		"xlink load bubbles=false target=true",
	}
	slices.Sort(entries)
	if !slices.Equal(entries, want) {
		t.Errorf("log =\n%s\nChrome 159 has\n%s", strings.Join(entries, "\n"), strings.Join(want, "\n"))
	}
}
