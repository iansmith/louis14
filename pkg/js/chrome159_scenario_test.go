package js

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/weborigin"
)

// parseHTMLAt is parseHTML for a document loaded from pageURL: its URL and
// its base URL are pageURL, and its origin that URL's.
func parseHTMLAt(t *testing.T, pageURL, markup string) *html.Document {
	t.Helper()
	return parseHTMLWithBaseURL(t, pageURL, pageURL, markup)
}

// parseHTMLWithBaseURL is parseHTMLAt for a document whose fallback base URL
// is baseURL: "" is that of a page whose loader gives it only a URL.
func parseHTMLWithBaseURL(t *testing.T, pageURL, baseURL, markup string) *html.Document {
	t.Helper()
	doc, err := html.ParseDocumentWithBaseURL(markup, "", baseURL, nil, nil)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	doc.Source = html.FrameSource{URL: pageURL}
	doc.CommitSecurityOrigin(weborigin.SecurityOrigin{})
	return doc
}

// runScriptAt is runMarkupScript for a document loaded from pageURL
// (parseHTMLAt).
func runScriptAt(t *testing.T, engine *Engine, pageURL, markup, script string) string {
	t.Helper()
	doc := parseHTMLAt(t, pageURL, logMarkup+markup)
	return runLoggingScript(t, engine, doc, script)
}

// testOrigin is the origin of the pages the tests load over HTTP (the WPT
// server's), and testPageURL one such page.
const (
	testOrigin  = "http://web-platform.test:8000"
	testPageURL = testOrigin + "/dir/page.html"
)

// scenarioDocumentURL is the URL of the document a Chrome 159 scenario runs
// in, and scenarioBaseURL that of its directory: Chrome wrote the logs for a
// page loaded from a file: URL, whose origin serializes as "file://".
const (
	scenarioBaseURL     = "file:///scenario/"
	scenarioDocumentURL = scenarioBaseURL + "page.html"
)

// setTestLayout has engine lay doc out in an 800x600 viewport, and returns
// the function that does.
func setTestLayout(engine *Engine, doc *html.Document) func() *layout.LayoutEngine {
	layoutPass := func() *layout.LayoutEngine {
		le := layout.NewLayoutEngine(800, 600)
		le.Layout(doc)
		return le
	}
	engine.setLayoutPasses(layoutPass(), layoutPass)
	return layoutPass
}

// readChrome159File reads testdata/chrome159/<name>.
func readChrome159File(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "chrome159", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// runChrome159Scenario runs testdata/chrome159/<name>.js and compares its
// log with the one Chrome 159 wrote for it, <name>.txt, entry by entry. The
// document is laid out in an 800x600 viewport, for the scripts that read a
// box.
//
// Pairs of missing are strings of Chrome's log and what louis14 has in their
// place, for what it is known to lack.
func runChrome159Scenario(t *testing.T, name string, missing ...string) {
	t.Helper()
	doc := parseHTMLAt(t, scenarioDocumentURL, logMarkup)
	engine := New()
	setTestLayout(engine, doc)
	compareWithChrome159(t, engine, doc, name, missing...)
}

// compareWithChrome159 is runChrome159Scenario in a document and an engine
// the caller made.
func compareWithChrome159(t *testing.T, engine *Engine, doc *html.Document, name string, missing ...string) {
	t.Helper()
	compareLogs(t, runLoggingScript(t, engine, doc, readChrome159File(t, name+".js")), name, missing...)
}

// runChrome159Page runs testdata/chrome159/<name>.html, a page whose scripts
// and frames log into its #log, with layout, compares that log with Chrome
// 159's (compareLogs) and returns Execute's error. The documents its frames
// load by URL are the files under testdata/chrome159/<name>/, if there are any.
// missing is runChrome159Scenario's.
func runChrome159Page(t *testing.T, name string, missing ...string) error {
	t.Helper()
	return runChrome159PageAt(t, name, scenarioDocumentURL, missing...)
}

// runChrome159PageAt is runChrome159Page with baseURL for the page's base URL.
// "" is what the WPT runner gives a page, which has a URL all the same: the src
// of a frame is then fetched as the relative URL it is.
func runChrome159PageAt(t *testing.T, name, baseURL string, missing ...string) error {
	t.Helper()
	frameBaseURLs := []string{scenarioBaseURL}
	if baseURL == "" {
		frameBaseURLs = append(frameBaseURLs, "")
	}
	return runChrome159PageWithFrames(t, name, scenarioDocumentURL, baseURL, frameBaseURLs, missing...)
}

// runChrome159PageWithFrames is runChrome159PageAt for a page loaded from
// pageURL, whose frames find testdata/chrome159/ at each of frameBaseURLs.
func runChrome159PageWithFrames(t *testing.T, name, pageURL, baseURL string, frameBaseURLs []string, missing ...string) error {
	t.Helper()
	doc := parseHTMLWithBaseURL(t, pageURL, baseURL, readChrome159File(t, name+".html"))
	frames := make(map[string]string)
	files := os.DirFS(filepath.Join("testdata", "chrome159"))
	if err := fs.WalkDir(files, name, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			content := readChrome159File(t, path)
			for _, frameBaseURL := range frameBaseURLs {
				frames[frameBaseURL+path] = content
			}
		}
		return err
	}); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	err := executeWithFrames(New(), doc, frames)
	compareLogs(t, getTextContent(doc.Root.ElementByID("log")), name, missing...)
	return err
}

// compareLogs compares log, entry by entry, with <name>.txt, the log Chrome
// 159 wrote. missing is runChrome159Scenario's.
func compareLogs(t *testing.T, log, name string, missing ...string) {
	t.Helper()
	got := strings.Split(log, ";")
	recorded := strings.TrimRight(readChrome159File(t, name+".txt"), "\n")
	want := strings.Split(strings.NewReplacer(missing...).Replace(recorded), ";")
	for i := 0; i < len(got) || i < len(want); i++ {
		var g, w string
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
		}
		if g != w {
			t.Errorf("%s: log entry %d = %q, Chrome 159 has %q", name, i, g, w)
		}
	}
}
