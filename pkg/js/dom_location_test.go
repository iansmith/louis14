package js

import "testing"

// TestLocationHashGetSet covers window.location.hash being both readable
// and writable, including the round-trip of a pre-encoded `:~:text=`
// fragment directive string (LOU-349's target-text tests assign exactly
// this form, e.g. `window.location.hash = "#:~:text=match%20me"`, and the
// 14 target tests never read .hash back — but the WHATWG Location
// interface's `hash` IDL attribute is a plain getter/setter pair, so this
// asserts the round-trip independent of any one test's usage).
func TestLocationHashGetSet(t *testing.T) {
	doc := parseHTML(t, `<p>match me</p>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		window.location.hash = "#:~:text=match%20me";
		window.__readBack = window.location.hash;
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	got := engine.vm.Get("__readBack").String()
	want := "#:~:text=match%20me"
	if got != want {
		t.Errorf("location.hash readback = %q, want %q", got, want)
	}
}

// TestLocationHrefFragmentOnlyGetSet covers window.location.href being
// settable to a fragment-only string (`#:~:text=...`) — confirmed via grep
// that none of the 14 LOU-349 target tests assign a full absolute URL, only
// a bare fragment, so general URL parsing/resolution is out of scope (see
// dom_location.go's file doc comment).
func TestLocationHrefFragmentOnlyGetSet(t *testing.T) {
	doc := parseHTML(t, `<p>Example</p>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		location.href = "#:~:text=Example";
		window.__readBack = location.hash;
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	got := engine.vm.Get("__readBack").String()
	want := "#:~:text=Example"
	if got != want {
		t.Errorf("location.hash after href assignment = %q, want %q", got, want)
	}
}

// TestLocationHashAssignmentTriggersFragmentDirectiveHook asserts that
// assigning EITHER location.hash or location.href synchronously invokes the
// fragment-directive matching hook (Checkpoint 2/3's consumer) when the new
// fragment contains a `:~:text=` directive. None of the 14 target tests
// depend on when the navigation happens, so a direct synchronous call into
// the hook on assignment is correct and sufficient.
func TestLocationHashAssignmentTriggersFragmentDirectiveHook(t *testing.T) {
	doc := parseHTML(t, `<p>match me</p>`)
	engine := New()
	var gotFragments []string
	engine.OnFragmentDirective = func(directive string) {
		gotFragments = append(gotFragments, directive)
	}
	doc.Scripts = append(doc.Scripts, `
		window.location.hash = "#:~:text=match%20me";
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	if len(gotFragments) != 1 {
		t.Fatalf("OnFragmentDirective called %d times, want 1 (got %v)", len(gotFragments), gotFragments)
	}
	if want := "text=match%20me"; gotFragments[0] != want {
		t.Errorf("directive passed to hook = %q, want %q", gotFragments[0], want)
	}
}

// TestLocationHashAssignmentResolvesTargetTextRanges is the Checkpoint 3
// end-to-end verification for target-text-001.html's exact shape: setting
// window.location.hash to a `:~:text=` directive must populate
// doc.TargetTextRanges with a Range covering the matched text node.
func TestLocationHashAssignmentResolvesTargetTextRanges(t *testing.T) {
	doc := parseHTML(t, `<p class="ahem">match me</p>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		window.location.hash = "#:~:text=match%20me";
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.TargetTextRanges) != 1 {
		t.Fatalf("doc.TargetTextRanges has %d entries, want 1", len(doc.TargetTextRanges))
	}
	p := getElementsByTagName(doc.Root, "p")[0]
	textNode := p.Children[0]
	rng := doc.TargetTextRanges[0]
	if rng.StartContainer != textNode || rng.StartOffset != 0 {
		t.Errorf("start = (%v, %d), want (text node, 0)", rng.StartContainer, rng.StartOffset)
	}
	if rng.EndContainer != textNode || rng.EndOffset != len("match me") {
		t.Errorf("end = (%v, %d), want (text node, %d)", rng.EndContainer, rng.EndOffset, len("match me"))
	}
}

// TestLocationHashAssignmentWithoutDirectiveDoesNotFireHook asserts a plain
// (non-`:~:`) hash assignment does NOT invoke the fragment-directive hook —
// only a `:~:` marker present in the new fragment should trigger matching.
func TestLocationHashAssignmentWithoutDirectiveDoesNotFireHook(t *testing.T) {
	doc := parseHTML(t, `<p id="x">hi</p>`)
	engine := New()
	fired := false
	engine.OnFragmentDirective = func(directive string) {
		fired = true
	}
	doc.Scripts = append(doc.Scripts, `
		window.location.hash = "#x";
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	if fired {
		t.Error("OnFragmentDirective fired for a plain (non-:~:) hash assignment")
	}
}

// location's attributes are the parts of the document's URL (Location::href
// to Location::hash over Location::Url, core/frame/location.cc:85-153 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which read them with the
// functions of UrlUtilsReadOnly, core/url/url_utils_read_only.cc:35-74 @
// feb46ee8; DOMURLUtilsReadOnly, core/url/dom_url_utils_read_only.cc:34-68 @
// a9f50e52), and a fragment set from script is part of href.
func TestLocationIsTheDocumentURL(t *testing.T) {
	const pageURL = testOrigin + "/css/a/b.html?x=1#frag"
	got := runScriptAt(t, New(), pageURL, "", `
		log([location.href, location.origin, location.protocol, location.host, location.hostname, location.port,
			location.pathname, location.search, location.hash, String(location), document.location === location].join(" "));
		location.hash = "other";
		log(location.href + " " + location.hash);
	`)
	want := pageURL + " " + testOrigin + " http: web-platform.test:8000 web-platform.test 8000 /css/a/b.html ?x=1 #frag " + pageURL + " true;" +
		testOrigin + "/css/a/b.html?x=1#other #other;"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// The same attributes as Chrome 159 reads them in a document loaded from a
// file: URL.
func TestLocationMatchesChrome159(t *testing.T) { runChrome159Scenario(t, "location") }

// window.location and document.location are [PutForwards=href,
// LegacyUnforgeable] (core/frame/window.idl:43 @ feb46ee8 and @ a9f50e52;
// core/dom/document.idl:94 @ feb46ee8, :98 @ a9f50e52): setting either sets
// location.href, and neither can be deleted or redefined.
func TestLocationPutForwardsMatchesChrome159(t *testing.T) {
	runChrome159Scenario(t, "location_put_forwards")
}

// Setting location.href to the document's URL navigates within the document
// only when the URL has a fragment (FrameLoader::
// ShouldPerformFragmentNavigation, core/loader/frame_loader.cc:1645 @
// feb46ee8, :1593 @ a9f50e52): without one the frame starts a load, and
// location reads as before.
func TestLocationSameURLMatchesChrome159(t *testing.T) {
	runChrome159Scenario(t, "location_same_url")
}

// TestLocationOfAnEnginesSecondDocument covers the window's location
// accessor, which script cannot redefine and so is defined once on the
// global object an engine's documents share: it is the Location of the
// document the engine runs now.
func TestLocationOfAnEnginesSecondDocument(t *testing.T) {
	engine := New()
	for _, url := range []string{"http://first.test/a", "http://second.test/b"} {
		doc := parseHTMLAt(t, url, `<p>x</p>`)
		doc.Scripts = append(doc.Scripts, `
			location = "#f";
			window.__readBack = [location.href, document.location.href, location === document.location].join();
		`)
		if err := engine.Execute(doc); err != nil {
			t.Fatal(err)
		}
		got := engine.vm.Get("__readBack").String()
		if want := url + "#f," + url + "#f,true"; got != want {
			t.Errorf("document %s: location = %q, want %q", url, got, want)
		}
	}
}
