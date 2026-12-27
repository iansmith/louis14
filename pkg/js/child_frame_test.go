package js

import (
	"fmt"
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/layout"
	stdnet "louis14/std/net"
)

// firstLayout runs doc's first layout pass as a render pipeline does before
// it runs the scripts, loading the documents of its frames from frames, by
// their URLs without the query, or from their data: URLs. It returns the pass's engine and the function
// that makes the engine of each later pass, the two ExecuteWithLayout takes.
func firstLayout(doc *html.Document, frames map[string]string) (first *layout.LayoutEngine, newEngine func() *layout.LayoutEngine) {
	newEngine = func() *layout.LayoutEngine {
		le := layout.NewLayoutEngine(800, 600)
		le.SetDocumentFetcher(func(uri string) (string, string, error) {
			if stdnet.IsDataURL(uri) {
				content, mediaType, err := stdnet.DecodeDataURL(uri)
				return string(content), mediaType, err
			}
			uri, _, _ = strings.Cut(uri, "?")
			content, ok := frames[uri]
			if !ok {
				return "", "", fmt.Errorf("no document %q", uri)
			}
			return content, "", nil
		})
		return le
	}
	first = newEngine()
	first.Layout(doc)
	return first, newEngine
}

// executeWithFrames runs doc in engine, whose frames embed the documents
// frames has (firstLayout), and returns Execute's error.
func executeWithFrames(engine *Engine, doc *html.Document, frames map[string]string) error {
	first, newEngine := firstLayout(doc, frames)
	_, err := engine.ExecuteWithLayout(doc, first, newEngine)
	return err
}

// runPageWithFrames runs page, whose frames embed the documents frames has
// by URL (firstLayout), and returns the page's document and the boxes of the
// last layout pass.
func runPageWithFrames(t *testing.T, page string, frames map[string]string) (*html.Document, map[*html.Node]*layout.Box) {
	t.Helper()
	doc := parseHTML(t, page)
	first, newEngine := firstLayout(doc, frames)
	last := first
	if !HasScriptWork(doc) {
		t.Error("HasScriptWork is false for a page with script in it or in a frame")
	}
	_, err := New().ExecuteWithLayout(doc, first, func() *layout.LayoutEngine {
		last = newEngine()
		return last
	})
	if err != nil {
		t.Fatal(err)
	}
	return doc, last.NodeBoxes()
}

func frameDocument(t *testing.T, doc *html.Document, id string) *html.Document {
	t.Helper()
	owner := doc.Root.ElementByID(id)
	if owner == nil || owner.NestedDocument == nil {
		t.Fatalf("#%s has no content document", id)
	}
	return owner.NestedDocument
}

// A child frame's document runs its own scripts, in its own global scope:
// each LocalFrame has its own LocalDOMWindow and Document, and its own V8
// context with that window as the global object
// (LocalWindowProxy::CreateContext, bindings/core/v8/local_window_proxy.cc:312-346 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A page with no script of its
// own still runs its frames'.
func TestChildFrame_ScriptsRunInOwnGlobalScope(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html>
<script>var shared = "parent"; var parentOnly = 1;</script>
<body onload="if (shared !== 'parent') throw new Error('the frame changed a global of the page: ' + shared);
              if (typeof childOnly !== 'undefined') throw new Error('the page sees a global of the frame');
              document.body.setAttribute('data-loaded', '1');">
<div id="outer"></div>
<iframe id="frame" src="child.html"></iframe>`, map[string]string{"child.html": `<!DOCTYPE html>
<body><div id="inner"></div>
<script>
if (typeof parentOnly !== "undefined") throw new Error("the frame sees a global of the page");
if (typeof shared !== "undefined") throw new Error("the frame sees a global of the page: shared");
var shared = "child"; var childOnly = 1;
if (window.document !== document) throw new Error("window.document is not the frame's document");
if (document.getElementById("inner") === null) throw new Error("the frame's document is not its own");
if (document.getElementById("outer") !== null) throw new Error("the frame's document is the page's");
if (typeof inner === "undefined") throw new Error("no named access to the frame's elements");
if (typeof outer !== "undefined") throw new Error("named access to the page's elements");
document.body.setAttribute("data-ran", "1");
</script>`})
	if got := bodyAttr(t, frameDocument(t, doc, "frame"), "data-ran"); got != "1" {
		t.Errorf("the frame's script did not run: data-ran = %q", got)
	}
	if got := bodyAttr(t, doc, "data-loaded"); got != "1" {
		t.Errorf("the page's load handler did not run: data-loaded = %q", got)
	}
}

func TestChildFrame_ScriptsRunForPageWithoutScript(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html><iframe id="frame" src="child.html"></iframe>`,
		map[string]string{"child.html": `<!DOCTYPE html><body><script>document.body.setAttribute("data-ran", "1");</script>`})
	if got := bodyAttr(t, frameDocument(t, doc, "frame"), "data-ran"); got != "1" {
		t.Errorf("the frame's script did not run: data-ran = %q", got)
	}
}

// A frame nested in a frame runs its scripts too, including through a
// document that has none.
func TestChildFrame_NestedFrameScriptsRun(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html><iframe id="frame" src="middle.html"></iframe>`, map[string]string{
		"middle.html": `<!DOCTYPE html><iframe id="inner" src="leaf.html"></iframe>`,
		"leaf.html":   `<!DOCTYPE html><body><script>document.body.setAttribute("data-ran", "1");</script>`,
	})
	leaf := frameDocument(t, frameDocument(t, doc, "frame"), "inner")
	if got := bodyAttr(t, leaf, "data-ran"); got != "1" {
		t.Errorf("the nested frame's script did not run: data-ran = %q", got)
	}
}

// A document completes, and its window's load event is dispatched, only
// once its child frames have loaded (Document::ShouldComplete →
// AllDescendantsAreComplete, core/dom/document.cc:4313-4333; the load event
// from CheckCompletedInternal, :4357-4379 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the frame's load event comes
// before the page's.
func TestChildFrame_LoadsBeforeParentLoadEvent(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html>
<body onload="var child = document.getElementById('frame').contentDocument;
              document.body.setAttribute('data-child-state', child.body.getAttribute('data-state'));">
<iframe id="frame" src="child.html"></iframe>`, map[string]string{"child.html": `<!DOCTYPE html>
<body><script>
document.body.setAttribute("data-state", "parsing");
window.addEventListener("load", function () {
  document.body.setAttribute("data-state", "loaded " + document.readyState);
});
</script>`})
	if got, want := bodyAttr(t, doc, "data-child-state"), "loaded complete"; got != want {
		t.Errorf("at the page's load event the frame was %q, want %q", got, want)
	}
}

// Whether the case of a class name counts depends on the document searched, not
// on the one of the script that asks. What Chrome 159 answers.
func TestChildFrame_ClassNameCaseIsOfTheDocumentSearched(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<body onload="var child = document.getElementById('frame').contentDocument;
document.body.setAttribute('data-found', [document, child, child.body].map(function(root) { return root.getElementsByClassName('A').length }).join())">
<p class="a"></p><iframe id="frame" src="child.html"></iframe></body>`,
		map[string]string{"child.html": `<!DOCTYPE html><p class="a"></p>`})
	if got, want := bodyAttr(t, doc, "data-found"), "1,0,0"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// frameScrollChild is a frame document 1000px square with a box at
// (300, 300); script is its script. pkg/layout's frame_view_scroll_test.go
// has the same page and frame.
func frameScrollChild(script string) map[string]string {
	return map[string]string{"child.html": `<!DOCTYPE html>
<style>html { scrollbar-width: none; } body { margin: 0; }</style>
<div id="target" style="position: absolute; left: 300px; top: 300px; width: 10px; height: 10px"></div>
<div style="width: 1000px; height: 1000px"></div>
<script>` + script + `</script>`}
}

const frameScrollPage = `<!DOCTYPE html><body style="margin: 0">
<iframe id="frame" src="child.html" style="position: absolute; left: 20px; top: 30px; border: 0; width: 50px; height: 50px"></iframe>`

// window.scrollTo in a frame's document scrolls that frame's view
// (LocalDOMWindow::scrollTo scrolls its own frame's
// LocalFrameView::LayoutViewport, core/frame/local_dom_window.cc:2030-2063 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), clamped to its scroll range,
// and the last layout pass paints the frame scrolled.
func TestChildFrame_WindowScrollToScrollsFrameView(t *testing.T) {
	doc, boxes := runPageWithFrames(t, frameScrollPage, frameScrollChild(`
window.scrollTo(5000, 5000);
if (window.scrollX !== 950 || window.scrollY !== 950) throw new Error("clamped scroll: " + window.scrollX + "," + window.scrollY);
if (document.documentElement.scrollTop !== 950) throw new Error("scrollingElement.scrollTop: " + document.documentElement.scrollTop);
window.scrollTo(300, 300);
if (window.scrollX !== 300 || window.scrollY !== 300) throw new Error("scroll: " + window.scrollX + "," + window.scrollY);
if (window.innerWidth !== 50 || window.innerHeight !== 50) throw new Error("inner size: " + window.innerWidth + "x" + window.innerHeight);`))
	frame := doc.Root.ElementByID("frame")
	nested := frameDocument(t, doc, "frame")
	if want := (html.ScrollOffset{X: 300, Y: 300}); nested.Root.ScrollOffset != want {
		t.Errorf("the frame view's scroll offset = %+v, want %+v", nested.Root.ScrollOffset, want)
	}
	if doc.Root.ScrollOffset != (html.ScrollOffset{}) {
		t.Errorf("the frame's scrollTo scrolled the page: %+v", doc.Root.ScrollOffset)
	}
	frameBox, target := boxes[frame], boxes[nested.Root.ElementByID("target")]
	if frameBox == nil || target == nil {
		t.Fatal("no box for the frame or its #target")
	}
	if target.X != frameBox.X || target.Y != frameBox.Y {
		t.Errorf("#target at (%v, %v), want the frame's origin (%v, %v)", target.X, target.Y, frameBox.X, frameBox.Y)
	}
}

// contentWindow has the frame window's scrolling: the page scrolls the
// frame's view through it (window.idl:134-143 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, on the content frame's
// LocalDOMWindow).
func TestChildFrame_ContentWindowScrollsFrameView(t *testing.T) {
	doc, _ := runPageWithFrames(t, frameScrollPage+`<script>
onload = function () {
  var win = document.getElementById("frame").contentWindow;
  win.scrollTo(100, 200);
  if (win.scrollX !== 100 || win.scrollY !== 200 || win.pageYOffset !== 200) throw new Error("scrollTo: " + win.scrollX + "," + win.scrollY);
  win.scrollBy(10, -50);
  if (win.scrollX !== 110 || win.scrollY !== 150) throw new Error("scrollBy: " + win.scrollX + "," + win.scrollY);
  win.scroll({top: 7});
  if (win.scrollX !== 110 || win.scrollY !== 7) throw new Error("scroll: " + win.scrollX + "," + win.scrollY);
  if (window.scrollX !== 0 || window.scrollY !== 0) throw new Error("the page scrolled");
};</script>`, frameScrollChild(""))
	if got, want := frameDocument(t, doc, "frame").Root.ScrollOffset, (html.ScrollOffset{X: 110, Y: 7}); got != want {
		t.Errorf("the frame view's scroll offset = %+v, want %+v", got, want)
	}
}

// A frame document's external scripts are fetched and run in order with
// its inline ones, against the frame document's base.
func TestChildFrame_ExternalScriptsRun(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html><iframe id="frame" src="sub/child.html"></iframe>`, map[string]string{
		"sub/child.html": `<!DOCTYPE html><body><script src="lib.js"></script><script>document.body.setAttribute("data-ran", libValue());</script>`,
		"sub/lib.js":     `function libValue() { return "1"; }`,
	})
	if got := bodyAttr(t, frameDocument(t, doc, "frame"), "data-ran"); got != "1" {
		t.Errorf("the frame's scripts did not run with its external script: data-ran = %q", got)
	}
}

// A frame whose owner no longer names the document a layout pass loaded
// into it does not run that document's scripts: the frame's document is
// then another, which loads when layout next reaches the owner.
func TestChildFrame_StaleContentDocumentScriptsDoNotRun(t *testing.T) {
	// The page's script fails the run if child.html's runs: its exception
	// is the page's (runPageWithFrames).
	for name, change := range map[string]string{
		"src changed":   `frame.src = "other.html";`,
		"src removed":   `frame.removeAttribute("src");`,
		"srcdoc set":    `frame.setAttribute("srcdoc", "<p>x</p>");`,
		"owner removed": `frame.remove();`,
	} {
		t.Run(name, func(t *testing.T) {
			runPageWithFrames(t, `<!DOCTYPE html><body><iframe id="frame" src="child.html"></iframe>
<script>var frame = document.getElementById("frame"); `+change+`</script>`, map[string]string{
				"child.html": `<!DOCTYPE html><body><script>throw new Error("the stale document's script ran");</script>`,
				"other.html": `<!DOCTYPE html><body>`,
			})
		})
	}
}

// The frame document's scrolling element, reached from the page through
// contentDocument, scrolls and reads the frame's view, as contentWindow
// does (Document::ScrollingElementNoLayout is per document,
// dom/document.cc:2051-2066 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestChildFrame_ContentDocumentScrollingElementScrollsFrameView(t *testing.T) {
	doc, _ := runPageWithFrames(t, frameScrollPage+`<script>
onload = function () {
  var frame = document.getElementById("frame"), win = frame.contentWindow, root = frame.contentDocument.documentElement;
  win.scrollTo(100, 200);
  if (root.scrollLeft !== 100 || root.scrollTop !== 200) throw new Error("scrollTop after contentWindow.scrollTo: " + root.scrollLeft + "," + root.scrollTop);
  root.scrollTop = 300;
  if (win.scrollY !== 300) throw new Error("contentWindow.scrollY after scrollTop = 300: " + win.scrollY);
  root.scrollTo(7, 9);
  if (win.scrollX !== 7 || win.scrollY !== 9) throw new Error("contentWindow after root.scrollTo: " + win.scrollX + "," + win.scrollY);
};</script>`, frameScrollChild(""))
	if got, want := frameDocument(t, doc, "frame").Root.ScrollOffset, (html.ScrollOffset{X: 7, Y: 9}); got != want {
		t.Errorf("the frame view's scroll offset = %+v, want %+v", got, want)
	}
}

// documentElement is the document's element child, whatever its name.
func TestDocumentElementOfSVGDocument(t *testing.T) {
	doc, err := html.ParseDocument(`<svg xmlns="http://www.w3.org/2000/svg"><script>
		document.documentElement.setAttribute("width", "50")</script></svg>`, "image/svg+xml", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	if got := doc.Root.Children[0].Attributes["width"]; got != "50" {
		t.Errorf("width = %q, want 50", got)
	}
}
