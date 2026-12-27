package js

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// loadedStyleImages returns, for each image the styles of e's document have
// requested and that has loaded, the ids of the elements that did, by URL.
func loadedStyleImages(e *Engine) map[string]string {
	images := make(map[string]string)
	for url, image := range e.styleImages[e.doc] {
		if !image.loaded {
			continue
		}
		var ids []string
		for element := range image.elements {
			id, _ := element.GetAttribute("id")
			ids = append(ids, id)
		}
		slices.Sort(ids)
		images[url] = strings.Join(ids, " ")
	}
	return images
}

// frameImageChildURL is the document of the frame in executeFrameImagePage's
// page, in a directory next to the page's.
const frameImageChildURL = testOrigin + "/sub/child.html"

// executeFrameImagePage runs a page whose style has two images, /dir/own.png
// and /shared.png, and whose frame embeds child, for 50 ms after the load. It
// checks the images the page's styles loaded, and returns the engines the page
// and the frame had 10 ms after the load.
func executeFrameImagePage(t *testing.T, child string) (page, frame *Engine) {
	t.Helper()
	doc := parseHTMLAt(t, testPageURL, `<!DOCTYPE html><html class="reftest-wait"><body>
<div id="page-own" style="background-image: url(own.png)"></div>
<div id="page-shared" style="background-image: url(/shared.png)"></div>
<iframe id="frame" src="/sub/child.html"></iframe>
<script>
setTimeout(noteEngines, 10);
setTimeout(() => document.documentElement.classList.remove("reftest-wait"), 50);
</script>`)
	first, newEngine := firstLayout(doc, map[string]string{frameImageChildURL: child})
	page = New()
	var engines []*Engine
	if err := page.vm.Set("noteEngines", func() { engines = page.engines }); err != nil {
		t.Fatal(err)
	}
	if _, err := page.ExecuteWithLayout(doc, first, newEngine); err != nil {
		t.Error(err)
	}
	if len(engines) != 2 {
		t.Fatalf("the page had %d engines, want its own and the frame's", len(engines))
	}
	expectStyleImages(t, "the page", page, map[string]string{
		testOrigin + "/dir/own.png": "page-own",
		testOrigin + "/shared.png":  "page-shared",
	})
	return page, engines[1]
}

// expectStyleImages compares the images the styles of e's document loaded
// (loadedStyleImages), the document called name.
func expectStyleImages(t *testing.T, name string, e *Engine, want map[string]string) {
	t.Helper()
	if got := loadedStyleImages(e); !maps.Equal(got, want) {
		t.Errorf("the images the styles of %s loaded = %v, want %v", name, got, want)
	}
}

// Each document requests the images of its own styles: the frame's are the
// frame's, completed against its base URL, also one the page has too, and
// not those of an element that is not rendered. A style that script changes
// later requests its image in the update that follows. The document whose
// ResourceFetcher requests a style's image is the element's
// (ElementStyleResources::LoadPendingImages, core/css/resolver/
// element_style_resources.cc:463 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :413 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestChildFrame_LoadsItsOwnStyleImages(t *testing.T) {
	page, frame := executeFrameImagePage(t, `<!DOCTYPE html>
<div id="relative" style="background-image: url(relative.png)"></div>
<div id="shared" style="background-image: url(/shared.png)"></div>
<div style="display: none"><div id="hidden" style="background-image: url(hidden.png)"></div></div>
<div id="late"></div>
<script>setTimeout(() => {
	const late = document.getElementById("late");
	late.style.backgroundImage = "url(late.png)";
	late.offsetWidth;
}, 20);</script>`)
	expectStyleImages(t, "the frame", frame, map[string]string{
		testOrigin + "/sub/relative.png": "relative",
		testOrigin + "/shared.png":       "shared",
		testOrigin + "/sub/late.png":     "late",
	})
	if key := testOrigin + "/shared.png"; page.styleImages[page.doc][key] == frame.styleImages[frame.doc][key] {
		t.Error("the page and the frame share one entry for the image both have")
	}
}

// A frame that is gone requests no image, for itself or through the page.
func TestChildFrame_RemovedFrameLoadsNoStyleImages(t *testing.T) {
	_, frame := executeFrameImagePage(t, `<!DOCTYPE html>
<div id="before" style="background-image: url(before.png)"></div>
<div id="after"></div>
<script>setTimeout(() => {
	const pageBody = parent.document.body, after = document.getElementById("after");
	frameElement.remove();
	after.style.backgroundImage = "url(after.png)";
	pageBody.offsetWidth;
}, 20);</script>`)
	expectStyleImages(t, "the removed frame", frame, map[string]string{testOrigin + "/sub/before.png": "before"})
}
