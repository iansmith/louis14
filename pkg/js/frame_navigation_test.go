package js

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/layout"
)

// The scripts of a document that comes into a frame after the page has loaded
// run, and its load event is followed by the one of the frame's owner
// (LocalDOMWindow::DispatchLoadEvent, core/frame/local_dom_window.cc:2308-2340
// @ feb46ee808abee961e9321277b70b55697d3f8ad): in a frame whose srcdoc script
// set, in one that script inserted, and in one inside another's new document.
func TestFrameSrcdocSet(t *testing.T) {
	if err := runChrome159Page(t, "frame_srcdoc_set"); err != nil {
		t.Error(err)
	}
}

// A srcdoc attribute with no text is one all the same: the frame shows an empty
// document and not that of its src until the attribute is removed
// (HTMLFrameElementBase::ParseAttribute,
// core/html/html_frame_element_base.cc:107-133 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestFrameSrcdocEmpty(t *testing.T) {
	if err := runChrome159Page(t, "frame_srcdoc_empty"); err != nil {
		t.Error(err)
	}
}

// A URL set on the Location of a frame's window navigates the frame
// (Location::SetLocation, core/frame/location.cc:274 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the script that set it goes on
// in the old document, whose load ends there, and the new one stays in the
// frame whatever the attributes of the owner say, until one of them is set.
func TestFrameNavigates(t *testing.T) {
	if err := runChrome159Page(t, "frame_navigates"); err != nil {
		t.Error(err)
	}
}

// The page's load event waits for a frame that navigates while it loads.
func TestFrameNavigatesWhileLoading(t *testing.T) {
	if err := runChrome159Page(t, "frame_navigates_while_loading"); err != nil {
		t.Error(err)
	}
}

// The same for one that navigates in its own load event, whose owner has the
// load event of each document at once.
func TestFrameNavigatesInLoad(t *testing.T) {
	if err := runChrome159Page(t, "frame_navigates_in_load"); err != nil {
		t.Error(err)
	}
}

// A navigation replaces the one the frame waits for, whether script set the
// window's location or the owner's src, and ends with the frame.
func TestFrameNavigationReplaced(t *testing.T) {
	if err := runChrome159Page(t, "frame_navigation_replaced"); err != nil {
		t.Error(err)
	}
}

// The owner's src that takes the place of a navigation loads though the frame
// shows it: that document's load may have ended with the navigation.
func TestFrameSourceSetAgain(t *testing.T) {
	if err := runChrome159Page(t, "frame_source_set_again"); err != nil {
		t.Error(err)
	}
}

// An about:blank document that script navigated a frame to has for its
// fallback base URL the base URL its initiator had then
// (Document::FallbackBaseURL, core/dom/document.cc:5196-5203, and
// FrameLoadRequest::FrameLoadRequest, core/loader/frame_load_request.cc:111-115,
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestFrameBlankBaseURL(t *testing.T) {
	if err := runChrome159Page(t, "frame_blank_base_url"); err != nil {
		t.Error(err)
	}
}

// The URL of a frame's document, and the base URL a relative <base> gives it,
// are absolute, also when the frame's src was fetched as the relative URL it
// is.
func TestFrameLocationHref(t *testing.T) {
	runChrome159PageWithAndWithoutBaseURL(t, "frame_location_href")
}

// The base URL of a document that the page itself gave a frame.
func TestFrameBaseURLFromPage(t *testing.T) {
	runChrome159PageWithAndWithoutBaseURL(t, "frame_base_url_from_page")
}

func runChrome159PageWithAndWithoutBaseURL(t *testing.T, name string) {
	t.Helper()
	for title, baseURL := range map[string]string{"page with base URL": scenarioDocumentURL, "page without": ""} {
		t.Run(title, func(t *testing.T) {
			if err := runChrome159PageAt(t, name, baseURL); err != nil {
				t.Error(err)
			}
		})
	}
}

// A frame that is taken out and put back while its document waits to load, and
// one that is moved into another document while a navigation does.
func TestFramePutBackOrMoved(t *testing.T) {
	if err := runChrome159Page(t, "frame_put_back_or_moved"); err != nil {
		t.Error(err)
	}
}

// A frame whose source did not load, inserted again where it names another.
func TestFrameFailedSource(t *testing.T) {
	if err := runChrome159Page(t, "frame_failed_source"); err != nil {
		t.Error(err)
	}
}

// A page that adds a hundred frames one after the other, each when the one
// before it has loaded, is not taken for one that loads without end
// (maxFrameLoadCost).
func TestFrameNavigation_ManySiblingsLoad(t *testing.T) {
	const frames = 100
	doc := parseHTML(t, fmt.Sprintf(`<!DOCTYPE html><html class="reftest-wait"><body><script>
function add(n) {
	if (n > %d) {
		document.documentElement.classList.remove("reftest-wait");
		return;
	}
	const frame = document.createElement("iframe");
	frame.srcdoc = "<script>parent.document.body.setAttribute('data-ran', " + n + ")<\/script>";
	frame.onload = () => add(n + 1);
	document.body.append(frame);
}
onload = () => add(1);</script>`, frames))
	if err := executeWithFrames(New(), doc, nil); err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, doc, "data-ran", strconv.Itoa(frames))
}

// What the URL set on a frame's Location is completed against, and which URLs
// lead to another document.
func TestFrameLocation(t *testing.T) {
	if err := runChrome159Page(t, "frame_location"); err != nil {
		t.Error(err)
	}
}

// Which frames a script may navigate: its own, one whose document, or one
// around that, has the script's origin, and the page's to a URL of the page's
// origin. For any other the script gets an error, and nothing comes of the
// Location of a removed frame. Chrome had the page from http://a.test, and the
// same files under two other host names.
func TestFrameCanNavigate(t *testing.T) {
	const pageURL = "http://a.test/frame_can_navigate.html"
	hosts := []string{"http://a.test/", "http://b.test/", "http://c.test/"}
	if err := runChrome159PageWithFrames(t, "frame_can_navigate", pageURL, pageURL, hosts); err != nil {
		t.Error(err)
	}
}

// To which URLs a frame of another origin may send the page: those of the
// page's origin, or of its registrable domain and scheme. Each line of the log
// is the page's URL, whose query is the URL the frame sends it to, and what came
// of it. In Chrome that URL has no content, so that the page stays.
func TestFrameNavigatesPage(t *testing.T) {
	const name = "frame_navigates_page"
	markup := readChrome159File(t, name+".html")
	frames := map[string]string{"http://b.test/frame_can_navigate/actor.html": readChrome159File(t, "frame_can_navigate/actor.html")}
	for line := range strings.Lines(readChrome159File(t, name+".txt")) {
		pageURL, want, _ := strings.Cut(strings.TrimSpace(line), ";")
		doc := parseHTMLAt(t, pageURL, markup)
		if err := executeWithFrames(New(), doc, frames); err != nil {
			t.Error(err)
		}
		if got := getTextContent(doc.Root.ElementByID("log")); got != want {
			t.Errorf("%s: %q, Chrome 159 has %q", pageURL, got, want)
		}
	}
}

// A data: document and the srcdoc and about:blank documents in it have one
// opaque origin, and another data: document, of the same URL too, has another.
func TestFrameOpaqueOrigin(t *testing.T) {
	if err := runChrome159Page(t, "frame_opaque_origin"); err != nil {
		t.Error(err)
	}
}

// Documents of file: URLs may navigate each other's frames.
func TestFrameNavigatesSibling(t *testing.T) {
	runChrome159PageWithAndWithoutBaseURL(t, "frame_navigates_sibling")
}

// A frame that navigates in every document it gets neither hangs the page nor
// holds its load event for ever.
func TestFrameNavigation_EndlessFrameDoesNotHoldPage(t *testing.T) {
	for name, child := range map[string]string{
		"while parsing": `<script>location = "child.html?" + Math.random();</script>`,
		"on load":       `<script>onload = () => { location = "child.html?" + Math.random(); };</script>`,
		"in a timer":    `<script>setTimeout(() => { location = "child.html?" + Math.random(); }, 0);</script>`,
	} {
		t.Run(name, func(t *testing.T) {
			doc, frame, err := executePageWithFrame(t, New(), waitingPage("100"), child)
			if err != nil {
				t.Fatal(err)
			}
			expectBodyAttr(t, doc, "data-done", "100")
			if frameDocument(t, doc, "frame") == frame {
				t.Error("the frame did not navigate")
			}
		})
	}
}

// A document that puts itself into a frame of its own, and so on for ever,
// ends (maxFrameLoadCost).
func TestFrameNavigation_EndlessNestingEnds(t *testing.T) {
	const nest = `<body><script>(function nest() {
var frame = document.createElement("iframe");
frame.srcdoc = "<body><script>(" + nest + ")()<\/script>";
document.body.appendChild(frame);
})()</script>`
	doc, frame, err := executePageWithFrame(t, New(), waitingPage("100"), nest)
	if err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, doc, "data-done", "100")
	depth := 0
	for frame != nil {
		depth++
		var next *html.Document
		frame.ForEachFrameOwner(func(owner *html.Node) { next = owner.NestedDocument })
		frame = next
	}
	// 100 frames in each other are what Chrome 159 loads in two seconds.
	if depth < 100 || depth > 150 {
		t.Errorf("the page has %d frames in each other, want more than 100 and an end", depth)
	}
}

// A page that answers each load of its frame with another ends too
// (maxFrameLoadCost). The frame shows the last document it was given, whose
// scripts do not run, and its owner gets no load event for it.
func TestFrameNavigation_EndlessLoadsEnd(t *testing.T) {
	doc, _, err := executePageWithFrame(t, New(), waitingPage("100")+`<script>
var frame = document.getElementById("frame"), loads = 0;
frame.onload = () => {
	document.body.setAttribute("data-loads", ++loads);
	frame.srcdoc = "<body data-number=" + loads + "><script>document.body.setAttribute('data-ran', 'true')<\/script>";
};</script>`, "<p>child")
	if err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, doc, "data-done", "100")
	loads := bodyAttr(t, doc, "data-loads")
	// Chrome 159 loads some 250 of them in a second.
	if n := bodyAttrFloat(t, doc, "data-loads"); n < 250 || n > 500 {
		t.Errorf("the frame loaded %s documents, want more than 250 and an end", loads)
	}
	last := frameDocument(t, doc, "frame")
	expectBodyAttr(t, last, "data-number", loads)
	// Its script did not run.
	expectBodyAttr(t, last, "data-ran", "")
}

// The exception of a script in a frame that navigated is the frame's, by the
// URL it went to.
func TestFrameNavigation_ReportsException(t *testing.T) {
	doc := parseHTML(t, waitingPage("100")+`<script>
onload = () => { document.getElementById("frame").contentWindow.location = "thrower.html"; };</script>`)
	err := executeWithFrames(New(), doc, map[string]string{
		"child.html":   "<p>child",
		"thrower.html": `<script>throw new Error("thrown");</script>`,
	})
	if err == nil {
		t.Fatal("the script of the document the frame navigated to did not run")
	}
	const want = `frame "thrower.html": script 0: Error: thrown`
	if got := err.Error(); !strings.HasPrefix(got, want) {
		t.Errorf("Execute's error is %q, want %q", got, want)
	}
}

// The page itself does not navigate: louis14 renders the one document.
func TestTopLevelDocumentDoesNotNavigate(t *testing.T) {
	doc := parseHTMLAt(t, testPageURL, `<!DOCTYPE html><body><script>
location = "other.html";
onload = () => { location.href = "other.html"; document.body.setAttribute("data-url", location.href); };
</script>`)
	if err := executeWithFrames(New(), doc, map[string]string{testOrigin + "/dir/other.html": "<p>other"}); err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, doc, "data-url", testPageURL)
}

// The page points its frame at a document of another origin: it has no access to
// that one, but can point the frame elsewhere.
func TestFrameNavigation_CrossOrigin(t *testing.T) {
	const other = "http://other.test:8000/other.html"
	doc := parseHTMLAt(t, testPageURL, `<!DOCTYPE html><html class="reftest-wait">`+logMarkup+`
<iframe id="frame" src="child.html"></iframe><script>`+logFunction+`
var frame = document.getElementById("frame"), w = frame.contentWindow, loads = 0;
function href() { try { return w.location.href; } catch (e) { return e.name; } }
frame.onload = () => {
	log(href());
	if (++loads === 1) w.location = "`+other+`";
	if (loads === 2) w.location = "child.html?back";
	if (loads === 3) document.documentElement.classList.remove("reftest-wait");
};
</script>`)
	if err := executeWithFrames(New(), doc, map[string]string{testOrigin + "/dir/child.html": "<p>child", other: "<p>other"}); err != nil {
		t.Fatal(err)
	}
	const want = testOrigin + "/dir/child.html;SecurityError;" + testOrigin + "/dir/child.html?back;"
	if got := getTextContent(doc.Root.ElementByID("log")); got != want {
		t.Errorf("log\n%q, want\n%q", got, want)
	}
	if got := frameDocument(t, doc, "frame").Source.URL; got != testOrigin+"/dir/child.html?back" {
		t.Errorf("the frame shows %q", got)
	}
}

// A frame whose new source does not load asks for it in the next layout pass,
// and not in a pass of its own for each frame of the page that script changes
// something in. The pass ExecuteWithLayout makes after the scripts asks again.
func TestFrame_FailedSourceMakesNoLayoutPasses(t *testing.T) {
	doc := parseHTML(t, `<!DOCTYPE html><html class="reftest-wait"><body>
<iframe id="frame" src="child.html"></iframe><iframe src="never.html"></iframe>
<script>onload = () => {
	document.getElementById("frame").src = "missing.html";
	let frames = 0;
	requestAnimationFrame(function step() {
		document.body.setAttribute("data-frames", ++frames);
		if (frames < 5) requestAnimationFrame(step);
		else document.documentElement.classList.remove("reftest-wait");
	});
};</script>`)
	var fetched []string
	newEngine := func() *layout.LayoutEngine {
		le := layout.NewLayoutEngine(800, 600)
		le.SetDocumentFetcher(func(uri string) (string, string, error) {
			if uri == "child.html" {
				return "<p>child", "", nil
			}
			fetched = append(fetched, uri)
			return "", "", errors.New("not found")
		})
		return le
	}
	first := newEngine()
	first.Layout(doc)
	if _, err := New().ExecuteWithLayout(doc, first, newEngine); err != nil {
		t.Fatal(err)
	}
	expectBodyAttr(t, doc, "data-frames", "5")
	missing := 0
	for _, uri := range fetched {
		if uri == "missing.html" {
			missing++
		}
	}
	if missing != 2 {
		t.Errorf("missing.html was fetched %d times, want 2 (fetched %q)", missing, fetched)
	}
}
