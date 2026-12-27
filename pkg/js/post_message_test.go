package js

import (
	"slices"
	"testing"

	"louis14/pkg/weborigin"
)

// What postMessage throws, for its target origin and for what cannot be
// cloned. louis14 names every HTML element HTMLElement, where Chrome names its
// own interface.
func TestPostMessageErrors(t *testing.T) {
	runChrome159Scenario(t, "post_message_errors", "HTMLDivElement object", "HTMLElement object")
}

// The clone each kind of value arrives as.
func TestPostMessageClone(t *testing.T) { runChrome159Scenario(t, "post_message_clone") }

// What an object is made of, not the prototype or class string script gave
// it, decides whether it is cloned; and a property gone by its turn is left
// out of the clone. louis14 has no WeakRef.
func TestPostMessageCloneBrands(t *testing.T) { runChrome159Scenario(t, "post_message_clone_brands") }

// The clone of a DOMException is one, with its name, message and code.
func TestPostMessageDOMException(t *testing.T) {
	runChrome159Scenario(t, "post_message_dom_exception")
}

// The strings of a clone are UTF-16, those of a DOMException too (LOU-1623).
func TestPostMessageSurrogates(t *testing.T) { runChrome159Scenario(t, "post_message_surrogates") }

// The array buffers a message takes along, and those it cannot.
func TestPostMessageTransfer(t *testing.T) { runChrome159Scenario(t, "post_message_transfer") }

// MessageEvent: its constructor, the event postMessage dispatches at the
// window, window.onmessage.
func TestMessageEvent(t *testing.T) {
	runChrome159Scenario(t, "message_event", slices.Concat([]string{
		"Failed to construct 'MessageEvent': Failed to read the 'source' property from 'MessageEventInit': Failed to convert value to 'EventTarget'.", "the value is not an object",
	}, eventBindingMessages)...)
}

// The source of a script's MessageEvent is a window: another EventTarget is
// refused, and an object that only looks like one is none.
func TestMessageEventSource(t *testing.T) { runChrome159Scenario(t, "message_event_source") }

// A message reaches a window whose origin is the target origin only, and
// tells the origin of the window that sent it, "null" for one that has none
// to tell (LocalDOMWindow::DispatchMessageEventWithOriginCheck,
// core/frame/local_dom_window.cc:1377-1400 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1376-1399 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; MessageEvent::originForBindings).
func TestPostMessage_Origins(t *testing.T) {
	const script = `
		addEventListener("message", e => log(e.data + " " + e.origin));
		postMessage("any", "*");
		postMessage("own", "/");
		postMessage("same", "http://web-platform.test:8000");
		postMessage("path", "http://web-platform.test:8000/other/page.html");
		postMessage("port", "http://web-platform.test:8001");
		postMessage("scheme", "https://web-platform.test:8000");
		log(origin);`
	if got, want := runScriptAt(t, New(), testPageURL, "", script),
		testOrigin+";any "+testOrigin+";own "+testOrigin+";same "+testOrigin+";path "+testOrigin+";"; got != want {
		t.Errorf("a page loaded over HTTP logged\n%q, want\n%q", got, want)
	}
	// A document with no URL has no origin louis14 knows.
	if got, want := runScriptAt(t, New(), "", "", script), "null;any null;own null;"; got != want {
		t.Errorf("a page with no URL logged %q, want %q", got, want)
	}
}

// A frame from another origin gets the messages sent to its origin only, and
// frameElement is null in it (LocalDOMWindow::frameElement,
// core/frame/local_dom_window.cc:1505 @
// feb46ee808abee961e9321277b70b55697d3f8ad, with [CheckSecurity=ReturnValue]
// in window.idl).
func TestPostMessage_CrossOriginFrame(t *testing.T) {
	const frameOrigin = "http://other.test:8000"
	doc := parseHTMLAt(t, testPageURL, logMarkup+`<iframe id="frame" src="`+frameOrigin+`/frame.html"></iframe>
		<script>`+logFunction+`
		addEventListener("message", e => log(e.origin + " " + (e.source === window[0]) + " " + e.data));
		onload = function () {
			var w = document.getElementById("frame").contentWindow;
			w.postMessage("to any", "*");
			w.postMessage("to the page's origin", "/");
			w.postMessage("to the frame's origin", "`+frameOrigin+`");
		};
		</script>`)
	first, newEngine := firstLayout(doc, map[string]string{frameOrigin + "/frame.html": `<!DOCTYPE html><script>
		addEventListener("message", e => {
			e.source.postMessage("frame got " + e.data + " from " + e.origin, e.origin);
			e.source.postMessage("NO", origin);
		});
		parent.postMessage("frameElement " + frameElement, "*");
		</script>`})
	if got := frameDocument(t, doc, "frame").SecurityOrigin(); !got.IsSameOriginWith(weborigin.Create(frameOrigin)) {
		t.Fatalf("the frame's origin is %s", got.ToString())
	}
	if _, err := New().ExecuteWithLayout(doc, first, newEngine); err != nil {
		t.Fatal(err)
	}
	want := frameOrigin + " true frameElement null;" +
		frameOrigin + " true frame got to any from " + testOrigin + ";" +
		frameOrigin + " true frame got to the frame's origin from " + testOrigin + ";"
	if got := getTextContent(doc.Root.ElementByID("log")); got != want {
		t.Errorf("log\n%q, want\n%q", got, want)
	}
}

// Messages posted for ever do not stop the page's time: its timers still
// come due. Blink's virtual time lets delayed tasks through once immediate
// ones have starved them (AutoAdvancingVirtualTimeDomain::DidProcessTask,
// platform/scheduler/common/auto_advancing_virtual_time_domain.cc:119-130 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestPostMessage_EndlessExchangeDoesNotStopTime(t *testing.T) {
	doc, _, err := executePageWithFrame(t, New(), waitingPage("50")+`<script>
var exchanged = 0;
addEventListener("message", e => { exchanged++; e.source.postMessage("ping", "*"); });
onload = () => window[0].postMessage("ping", "*");
</script>`, `<!DOCTYPE html><script>addEventListener("message", e => e.source.postMessage("pong", "*"));</script>`)
	if err != nil {
		t.Fatal(err)
	}
	if got := bodyAttr(t, doc, "data-done"); got == "" {
		t.Error("the page's 50 ms timer did not run")
	}
}
