package js

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/network/cors"
	"louis14/pkg/weborigin"
	"maps"
	"strings"
	"testing"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func pngDataURL(t *testing.T, w, h int) string {
	t.Helper()
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes(t, w, h))
}

// runImageScript runs script in a document with a <div id="log">, and
// returns the log's text: the order the script and image handlers ran in.
func runImageScript(t *testing.T, engine *Engine, script string) string {
	t.Helper()
	return runMarkupScript(t, engine, "", script)
}

// runMarkupScript is runImageScript for a document whose body also holds
// markup.
func runMarkupScript(t *testing.T, engine *Engine, markup, script string) string {
	t.Helper()
	return runLoggingScript(t, engine, parseHTML(t, logMarkup+markup), script)
}

// logMarkup is the element a logging script (runLoggingScript) writes to.
const logMarkup = `<div id="log"></div>`

// logFunction defines log(s), which such a script writes there with.
const logFunction = `function log(s) { document.getElementById("log").textContent += s + ";"; }
`

// runLoggingScript runs script in doc, whose markup begins with logMarkup,
// and returns what the script logged.
func runLoggingScript(t *testing.T, engine *Engine, doc *html.Document, script string) string {
	t.Helper()
	doc.Scripts = append(doc.Scripts, logFunction+script)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	return getTextContent(doc.Root.ElementByID("log"))
}

// new Image(width, height) is an <img> not created by the parser whose
// width/height content attributes are set (HTMLImageElement::
// CreateForJSConstructor, core/html/html_image_element.cc:149-165 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestImageConstructor(t *testing.T) {
	got := runImageScript(t, New(), `
		var a = new Image();
		log(a.tagName + "," + a.getAttribute("width") + "," + a.parentNode);
		var b = new Image(12);
		log(b.getAttribute("width") + "," + b.getAttribute("height"));
		var c = new Image(12, 7);
		log(c.getAttribute("width") + "," + c.getAttribute("height"));
	`)
	if want := "IMG,null,null;12,null;12,7;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// The load event is dispatched asynchronously after the image loads
// (ImageLoader::DispatchPendingLoadEvent is a posted task,
// core/loader/image_loader.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// it runs after the script that set src, so a handler set after src still
// runs, and `this` is the image.
func TestImageLoadEventIsAsync(t *testing.T) {
	got := runImageScript(t, New(), fmt.Sprintf(`
		var img = new Image();
		img.src = %q;
		img.onload = function() { log("load:" + (this === img)); };
		img.onerror = function() { log("error"); };
		log("after src");
	`, pngDataURL(t, 3, 2)))
	if want := "after src;load:true;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// A resource that fails to load or decode fires error, not load; an empty
// src fires error too (ImageLoader::DoUpdateFromElement).
func TestImageErrorEvent(t *testing.T) {
	engine := New()
	engine.SetImageFetcher(images.BytesFetcher(func(uri string) ([]byte, error) { return nil, fmt.Errorf("404: %s", uri) }))
	got := runImageScript(t, engine, `
		var a = new Image();
		a.onload = function() { log("a load"); };
		a.onerror = function() { log("a error"); };
		a.src = "missing.png";
		var b = new Image();
		b.onerror = function() { log("b error"); };
		b.src = "";
	`)
	if want := "a error;b error;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// The image fetcher set on the engine serves the load, and a second src
// assignment before the event runs replaces the first load (only the
// latest request dispatches).
func TestImageLoadUsesEngineFetcher(t *testing.T) {
	data := pngBytes(t, 4, 4)
	engine := New()
	engine.SetImageFetcher(images.BytesFetcher(func(uri string) ([]byte, error) {
		if uri == "ok.png" {
			return data, nil
		}
		return nil, fmt.Errorf("404: %s", uri)
	}))
	got := runImageScript(t, engine, `
		var img = new Image();
		img.onload = function() { log("load " + img.getAttribute("src")); };
		img.onerror = function() { log("error " + img.getAttribute("src")); };
		img.src = "missing.png";
		img.src = "ok.png";
	`)
	if want := "load ok.png;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// The body onload handler that sets an image's src (the css-images *c
// tests' shape) still sees that image's load event.
func TestImageLoadFromBodyOnload(t *testing.T) {
	doc := parseHTML(t, `<body onload="go()"><div id="log"></div></body>`)
	doc.Scripts = append(doc.Scripts, fmt.Sprintf(`
		function log(s) { document.getElementById("log").textContent += s + ";"; }
		function go() {
			var img = new Image();
			img.onload = function() { log("load"); };
			img.src = %q;
			log("onload");
		}
	`, pngDataURL(t, 2, 2)))
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	if got, want := getTextContent(doc.Root.ElementByID("log")), "onload;load;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// A parsed <img> whose load handler a script sets gets its load event after
// that script, and before the window load event, which waits for the
// document's images (Document load-event delay).
func TestImageParsedLoadBeforeWindowLoad(t *testing.T) {
	doc := parseHTML(t, fmt.Sprintf(`<div id="log"></div><img id="i" src=%q>`, pngDataURL(t, 2, 2)))
	doc.Scripts = append(doc.Scripts, `
		function log(s) { document.getElementById("log").textContent += s + ";"; }
		document.getElementById("i").onload = function() { log("img load"); };
		window.onload = function() { log("window load"); };
		log("script");
	`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	if got, want := getTextContent(doc.Root.ElementByID("log")), "script;img load;window load;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// new Image(w, h) converts its arguments with WebIDL ToUint32 (unsigned
// long): non-finite → 0, truncate, modulo 2^32 (#355 review); a value above
// 0x7fffffff is then written as 0, as in Chrome 159
// (TestImageUnsignedAttributesMatchChrome159).
func TestImageConstructorToUint32(t *testing.T) {
	got := runImageScript(t, New(), `
		var a = new Image(Infinity, NaN);
		log(a.getAttribute("width") + "," + a.getAttribute("height"));
		var b = new Image(-1, 4294967297.9);
		log(b.getAttribute("width") + "," + b.getAttribute("height"));
	`)
	if want := "0,0;0,1;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Removing src makes a null source: no error event of its own, the pending
// load event is canceled, and an error event already queued by the previous
// request still fires (ImageLoader::DoUpdateFromElement,
// core/loader/image_loader.cc:585-628 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) (#355 review).
func TestImageRemoveSrc(t *testing.T) {
	engine := New()
	engine.SetImageFetcher(images.BytesFetcher(func(uri string) ([]byte, error) { return nil, fmt.Errorf("404: %s", uri) }))
	got := runImageScript(t, engine, fmt.Sprintf(`
		var ok = new Image();
		ok.onload = function() { log("ok load"); };
		ok.onerror = function() { log("ok error"); };
		ok.src = %q;
		ok.removeAttribute("src");
		var bad = new Image();
		bad.onload = function() { log("bad load"); };
		bad.onerror = function() { log("bad error"); };
		bad.src = "missing.png";
		bad.removeAttribute("src");
	`, pngDataURL(t, 2, 2)))
	if want := "bad error;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// An <img> inside <template> content is inert: its load never starts
// (#355 review).
func TestImageInTemplateIsInert(t *testing.T) {
	doc := parseHTML(t, fmt.Sprintf(`<div id="log"></div><template><img src=%q></template>`, pngDataURL(t, 2, 2)))
	doc.Scripts = append(doc.Scripts, `
		function log(s) { document.getElementById("log").textContent += s + ";"; }
		var t = document.getElementsByTagName("template")[0];
		var img = t.getElementsByTagName("img")[0] || t.firstChild;
		if (img) img.onload = function() { log("template img load"); };
		log("script");
	`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	if got, want := getTextContent(doc.Root.ElementByID("log")), "script;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Non-img load handlers fire in the order they were set, not in map
// order (#355 review).
func TestElementLoadHandlersInRegistrationOrder(t *testing.T) {
	var want string
	script := ""
	for i := 0; i < 12; i++ {
		script += fmt.Sprintf(`document.createElement("iframe").onload = function() { log("%d"); };`+"\n", i)
		want += fmt.Sprintf("%d;", i)
	}
	for run := 0; run < 5; run++ {
		if got := runImageScript(t, New(), script); got != want {
			t.Fatalf("run %d: log = %q, want %q", run, got, want)
		}
	}
}

// corsRefusingFetcher answers every request but an anonymous CORS one with
// data, and keeps the requests it was asked, each once.
type corsRefusingFetcher struct {
	data     []byte
	requests map[images.ImageRequest]bool
}

func (f corsRefusingFetcher) CreateRequest(url string) images.ImageRequest {
	return images.NewImageRequest(url)
}

func (f corsRefusingFetcher) Fetch(request images.ImageRequest) (images.ImageResponse, error) {
	f.requests[request] = true
	if request.Mode == cors.RequestModeCors && request.Credentials != cors.CredentialsModeInclude {
		return images.ImageResponse{}, fmt.Errorf("refused: %s", request.URL)
	}
	return images.ImageResponse{Data: f.data}, nil
}

// An image is requested again when the state of its crossorigin attribute
// changes, and not when another value gives the same state
// (HTMLImageElement::ParseAttribute, core/html/html_image_element.cc:399-416
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :378-395 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestImageCrossOriginChangeRestartsRequest(t *testing.T) {
	const setAnonymous = `img.setAttribute("crossorigin", "")`
	for i, tc := range []struct {
		name   string
		parsed bool // the image is in the markup, not made by script
		// before runs before src is set, now after it in the same script,
		// and later when the first load or error event has fired.
		before, now, later string
		want               string
		// requests is how many differ, 0 for not checked: when a load starts,
		// within the script or after it, decides.
		requests int
	}{
		{name: "set after src", later: setAnonymous, want: "load;error;", requests: 2},
		{name: "set after src, by property", later: `img.crossOrigin = "anonymous"`, want: "load;error;", requests: 2},
		{name: "removed after src", before: setAnonymous, later: `img.removeAttribute("crossorigin")`, want: "error;load;", requests: 2},
		{name: "removed after src, by property", before: `img.crossOrigin = ""`, later: `img.crossOrigin = null`, want: "error;load;", requests: 2},
		{name: "another state", before: setAnonymous, later: `img.setAttribute("crossorigin", "use-credentials")`, want: "error;load;", requests: 2},
		{name: "other spellings of the same state", before: setAnonymous,
			later: `img.setAttribute("crossorigin", "anonymous"); img.setAttribute("crossorigin", "bogus"); img.crossOrigin = "Anonymous"`, want: "error;", requests: 1},
		{name: "set before src", before: setAnonymous, want: "error;", requests: 1},
		{name: "set before src, by property", before: `img.crossOrigin = "anonymous"`, want: "error;", requests: 1},
		{name: "set right after src", now: setAnonymous, want: "error;"},
		{name: "parsed image", parsed: true, now: setAnonymous, want: "error;"},
		{name: "parsed image, after its load", parsed: true, later: setAnonymous, want: "load;error;", requests: 2},
	} {
		url := fmt.Sprintf("http://a.test/crossorigin-change-%d.png", i)
		fetcher := corsRefusingFetcher{pngBytes(t, 2, 2), map[images.ImageRequest]bool{}}
		engine := New()
		engine.SetImageFetcher(fetcher)
		markup, img, setSrc := "", "new Image()", fmt.Sprintf("img.src = %q", url)
		if tc.parsed {
			markup, img, setSrc = fmt.Sprintf(`<img id="i" src=%q>`, url), `document.getElementById("i")`, ""
		}
		got := runMarkupScript(t, engine, markup, fmt.Sprintf(`
			var img = %s, first = true;
			img.onload = img.onerror = function(event) {
				log(event.type);
				if (first) { first = false; %s }
			};
			%s;
			%s;
			%s;
		`, img, tc.later, tc.before, setSrc, tc.now))
		if got != tc.want {
			t.Errorf("%s: log = %q, want %q", tc.name, got, tc.want)
		}
		if tc.requests != 0 && len(fetcher.requests) != tc.requests {
			t.Errorf("%s: %d requests, want %d", tc.name, len(fetcher.requests), tc.requests)
		}
	}
}

// An image whose src the page's script sets is requested by the document it
// is in: its URL is completed against that document's base URL and the
// request comes from that document's origin, for an image in a frame as for
// the page's (ImageLoader::ImageSourceToKURL and ConfigureRequest take the
// element's document, core/loader/image_loader.cc:705,:338 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :725,:337 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestImageIsRequestedByItsOwnDocument(t *testing.T) {
	const pageURL, frameURL = "http://page.test/", "http://frame.test/sub/"
	page := parseHTMLAt(t, pageURL, `<iframe id="f" src="`+frameURL+`child.html"></iframe><script>
		document.getElementById("f").contentDocument.getElementById("i").src = "frame.png";
		new Image().src = "page.png";
	</script>`)
	fetcher := corsRefusingFetcher{requests: map[images.ImageRequest]bool{}}
	first, newEngine := firstLayout(page, map[string]string{frameURL + "child.html": `<img id="i">`})
	engine := New()
	engine.SetImageFetcher(fetcher)
	if _, err := engine.ExecuteWithLayout(page, first, newEngine); err != nil {
		t.Fatal(err)
	}
	want := map[images.ImageRequest]bool{
		{URL: frameURL + "frame.png", RequestorOrigin: weborigin.Create(frameURL)}: true,
		{URL: pageURL + "page.png", RequestorOrigin: weborigin.Create(pageURL)}:    true,
	}
	if !maps.Equal(fetcher.requests, want) {
		t.Errorf("requests %+v, want %+v", fetcher.requests, want)
	}
}

// The images of a frame's document are available by the URL img.src gives, also
// in a page with a URL but no base URL, whose frames are fetched by relative
// ones.
func TestImageAvailableInAFrameOfAPageWithoutBaseURL(t *testing.T) {
	page := parseHTMLAt(t, testPageURL, `<iframe id="frame" src="sub/child.html"></iframe>`)
	page.BaseDir = ""
	engine := New()
	engine.SetImageFetcher(images.BytesFetcher(func(uri string) ([]byte, error) {
		if strings.TrimPrefix(uri, testOrigin+"/dir/") != "sub/x.png" {
			return nil, fmt.Errorf("404: %s", uri)
		}
		return pngBytes(t, 4, 4), nil
	}))
	if err := executeWithFrames(engine, page, map[string]string{"sub/child.html": framePrologue + `<script>
		const first = new Image();
		first.onload = () => {
			const again = new Image();
			again.src = first.src;
			note(again.src + " " + again.complete);
		};
		first.src = "x.png";
	</script>`}); err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, frameDocument(t, page, "frame"), "data-log", testOrigin+"/dir/sub/x.png true;")
}

// crossOrigin reflects the crossorigin attribute, limited to known values
// (HTMLImageElement.crossOrigin, core/html/html_image_element.idl:35 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestImageCrossOriginProperty(t *testing.T) {
	got := runImageScript(t, New(), `
		var img = new Image();
		function state() { log(JSON.stringify(img.crossOrigin) + " " + JSON.stringify(img.getAttribute("crossorigin"))); }
		state();
		for (var value of ["", "anonymous", "bogus", "use-credentials", "USE-Credentials"]) {
			img.setAttribute("crossorigin", value);
			state();
		}
		for (var value of ["", "Bogus", "use-CREDENTIALS", null, "anonymous", undefined, 1]) {
			img.crossOrigin = value;
			state();
		}
		var div = document.createElement("div");
		log(("crossOrigin" in img) + " " + ("crossOrigin" in div) + " " + div.crossOrigin);
		div.crossOrigin = "own";
		log(div.crossOrigin + " " + div.getAttribute("crossorigin"));
	`)
	want := `null null;` +
		`"anonymous" "";"anonymous" "anonymous";"anonymous" "bogus";"use-credentials" "use-credentials";"use-credentials" "USE-Credentials";` +
		`"anonymous" "";"anonymous" "Bogus";"use-credentials" "use-CREDENTIALS";null null;"anonymous" "anonymous";null null;"anonymous" "1";` +
		`true false undefined;own null;`
	if got != want {
		t.Errorf("log = %q,\nwant  %q", got, want)
	}
}

// width, height, naturalWidth, naturalHeight and complete, and src as a URL,
// answer as in Chrome 159: HTMLImageElement::width and height
// (core/html/html_image_element.cc:739,760 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :632,653 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) are the layout box's size, and
// without a box the attribute or else the natural size; naturalWidth and
// naturalHeight (:794,798 @ feb46ee8, :689,693 @ a9f50e52) are
// ImageLoader::DensityCorrectedNaturalSize (core/loader/image_loader.cc:925 @
// feb46ee8); complete (:965 @ feb46ee8, :843 @ a9f50e52) is the loader's
// ImageComplete. src reflects the attribute as a URL
// (core/html/html_image_element.idl:32 @ both; Element::GetURLAttribute,
// core/dom/element.cc:12001 @ feb46ee8, :11480 @ a9f50e52): completed
// against the document's base URL, "" when absent, the stripped value when
// the URL is not valid.
//
// An image the document has already loaded is complete as soon as its src is
// set, and its load event still comes in a later task
// (ImageLoader::UpdateFromElement takes the ShouldLoadImmediately path,
// core/loader/image_loader.cc:671,732 @ feb46ee8, :692,752 @ a9f50e52).
func TestImageMatchesChrome159(t *testing.T) { runChrome159Scenario(t, "image") }

// src is completed against the base URL of the element's document.
func TestImageSrcIsAnAbsoluteURL(t *testing.T) {
	const pageURL = testPageURL + "?q"
	got := runScriptAt(t, New(), pageURL, `<img id="i" src="support/x.png">`, `
		var img = document.getElementById("i");
		log(img.src + " " + img.getAttribute("src"));
		for (var value of ["", "/root.png", "//other.test/x.png", "?other", "#f", "https://[bad"]) {
			img.setAttribute("src", value);
			log(img.src);
		}
	`)
	want := testOrigin + "/dir/support/x.png support/x.png;" +
		pageURL + ";" +
		testOrigin + "/root.png;" +
		"http://other.test/x.png;" +
		testPageURL + "?other;" +
		pageURL + "#f;" +
		"https://[bad;"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// width and height of an <img>, and the arguments of Image(), reflect as an
// IDL unsigned long limited to 0x7fffffff: a larger value is written as the
// default, 0, and a <canvas> writes its own defaults
// (Element::SetUnsignedIntegralAttribute, core/dom/element.cc:12057 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :11536 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, from HTMLImageElement::setWidth
// and setHeight, core/html/html_image_element.cc:931, :927 @ feb46ee8, :809,
// :805 @ a9f50e52).
func TestImageUnsignedAttributesMatchChrome159(t *testing.T) {
	runChrome159Scenario(t, "image_unsigned_attributes")
}

// A clone of an image element and an image element the fragment parser made
// request their image when they get their attributes, connected or not, so
// they fire load or error with nothing asking for their state first
// (Element::CloneAttributesFrom and ParserSetAttributes notify each
// attribute, core/dom/element.cc:12752, :4250 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :12221, :4166 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; HTMLImageElement::ParseAttribute,
// core/html/html_image_element.cc:337 @ feb46ee8, :323 @ a9f50e52). In a
// document that is not active, as a <template>'s contents, nothing is
// requested (ImageLoader::UpdateFromElement, core/loader/image_loader.cc:627
// @ feb46ee8, :648 @ a9f50e52).
func TestImageCloneMatchesChrome159(t *testing.T) { runChrome159Scenario(t, "image_clone") }

// A document starts with nothing of the document the engine ran before it
// (as its event loop does, TestExecuteStartsWithNothingOfThePreviousDocument):
// no image loader, no available image (an image the earlier document loaded
// is not complete at once) and no blob: URL, which a document's destruction
// revokes (PublicURLManager::ContextDestroyed,
// core/fileapi/public_url_manager.cc:259 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :227 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestExecuteStartsWithoutTheLastDocumentsImagesOrBlobURLs(t *testing.T) {
	engine := New()
	// %s is an expression for the blob: URL to fetch.
	script := fmt.Sprintf(`
		var img = new Image();
		img.src = %q;
		log("complete:" + img.complete);
		img.onload = function() {
			var again = new Image();
			again.src = img.src;
			log("available:" + again.complete);
			fetch(%%s).then(function() { log("fetched"); }, function(e) { log(e.name); });
		};
	`, pngDataURL(t, 2, 2))
	first := parseHTMLAt(t, scenarioDocumentURL, logMarkup)
	got := strings.Split(runLoggingScript(t, engine, first,
		`var url = URL.createObjectURL(new Blob(["x"])); log(url);`+fmt.Sprintf(script, "url")), ";")
	if len(got) != 5 || !strings.HasPrefix(got[0], "blob:") ||
		strings.Join(got[1:], ";") != "complete:false;available:true;fetched;" {
		t.Fatalf("first document: log = %q", got)
	}
	blobURL := fmt.Sprintf("%q", got[0])
	if got, want := runScriptAt(t, engine, scenarioDocumentURL, "", fmt.Sprintf(script, blobURL)),
		"complete:false;available:true;TypeError;"; got != want {
		t.Errorf("second document: log = %q, want %q", got, want)
	}
	for node := range engine.imageLoaders {
		if node.GetDocument() == first {
			t.Errorf("the engine keeps the image loader of an element of the first document")
		}
	}
}

// An <img> loads the blob a blob: URL names, a blob that is no image is a
// failed load, and a revoked URL loads no more, not even from the images the
// document has already loaded: URLFileAPI::revokeObjectURL
// (core/fileapi/url_file_api.cc:48 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :40 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) removes the URL from the memory
// cache before PublicURLManager::Revoke
// (core/fileapi/public_url_manager.cc:212 @ feb46ee8, :180 @ a9f50e52).
func TestImageLoadsABlobURL(t *testing.T) { runChrome159Scenario(t, "object_url_image") }
